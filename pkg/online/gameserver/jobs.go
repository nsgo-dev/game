package gameserver

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sort"
	"sync"
	"time"
)

// DefaultMaxPending is the number of asynchronous jobs a match accepts when
// Match.MaxPending is zero.
const DefaultMaxPending = 256

// ErrBusy reports that a match already has its maximum number of asynchronous
// jobs pending.
var ErrBusy = errors.New("gameserver: async job queue is full")

// Queue serializes asynchronous jobs for one logical key. A job submitted to
// a Queue starts after the preceding job has completed and its callback has
// run on the match goroutine.
type Queue struct {
	jobs *jobManager
	key  string
}

// Serial returns a queue that runs jobs for key in submission order. The key
// is scoped to the match, so two matches may reuse the same key independently.
func (m *Match) Serial(key string) *Queue {
	if m == nil {
		return nil
	}
	return &Queue{jobs: m.ensureJobs(), key: key}
}

// Go runs fn in the background and invokes cb on the match goroutine before a
// later Update. Jobs submitted to the same Queue run and report in order.
func (q *Queue) Go(fn func(context.Context) error, cb func(error)) {
	if q == nil || q.jobs == nil || fn == nil {
		return
	}
	q.jobs.submit(func(ctx context.Context) (any, error) {
		return nil, fn(ctx)
	}, func(_ any, err error) {
		if cb != nil {
			cb(err)
		}
	}, q)
}

// Go runs fn in the background and invokes cb on the match goroutine before a
// later Update. A panic in fn is recovered and delivered as an error. If the
// match has MaxPending jobs already, cb runs immediately with ErrBusy.
func Go[T any](m *Match, fn func(context.Context) (T, error), cb func(T, error)) {
	if m == nil || fn == nil || cb == nil {
		return
	}
	m.ensureJobs().submit(func(ctx context.Context) (any, error) {
		return fn(ctx)
	}, func(value any, err error) {
		var zero T
		if value == nil {
			cb(zero, err)
			return
		}
		v, ok := value.(T)
		if !ok {
			cb(zero, fmt.Errorf("gameserver: async job returned %T, want %T", value, zero))
			return
		}
		cb(v, err)
	}, nil)
}

type asyncJob struct {
	id     uint64
	fn     func(context.Context) (any, error)
	cb     func(any, error)
	serial *Queue
}

type jobResult struct {
	id    uint64
	value any
	err   error
}

type jobManager struct {
	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	max     int
	nextID  uint64
	pending map[uint64]*asyncJob
	done    chan jobResult
	queues  map[string][]*asyncJob
	running map[string]bool
	accept  bool
}

func newJobManager(max int) *jobManager {
	if max <= 0 {
		max = DefaultMaxPending
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &jobManager{
		ctx:     ctx,
		cancel:  cancel,
		max:     max,
		pending: make(map[uint64]*asyncJob),
		done:    make(chan jobResult, max),
		queues:  make(map[string][]*asyncJob),
		running: make(map[string]bool),
		accept:  true,
	}
}

func (j *jobManager) submit(fn func(context.Context) (any, error), cb func(any, error), serial *Queue) {
	j.mu.Lock()
	if !j.accept || len(j.pending) >= j.max {
		j.mu.Unlock()
		if cb != nil {
			cb(nil, ErrBusy)
		}
		return
	}
	j.nextID++
	job := &asyncJob{id: j.nextID, fn: fn, cb: cb, serial: serial}
	j.pending[job.id] = job
	if serial == nil {
		j.startLocked(job)
	} else {
		j.queues[serial.key] = append(j.queues[serial.key], job)
		if !j.running[serial.key] {
			j.startSerialLocked(serial.key)
		}
	}
	j.mu.Unlock()
}

func (j *jobManager) startSerialLocked(key string) {
	queue := j.queues[key]
	if len(queue) == 0 {
		j.running[key] = false
		return
	}
	j.running[key] = true
	j.startLocked(queue[0])
}

func (j *jobManager) startLocked(job *asyncJob) {
	go func() {
		value, err := runAsyncJob(j.ctx, job.fn)
		j.done <- jobResult{id: job.id, value: value, err: err}
	}()
}

func runAsyncJob(ctx context.Context, fn func(context.Context) (any, error)) (value any, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = &PanicError{Value: v, Stack: debug.Stack()}
		}
	}()
	return fn(ctx)
}

// PanicError reports a panic recovered from an asynchronous job.
type PanicError struct {
	// Value is the recovered panic value.
	Value any
	// Stack is the goroutine stack captured at the panic.
	Stack []byte
}

// Error returns the panic value as an asynchronous job error.
func (e *PanicError) Error() string { return fmt.Sprintf("gameserver: async job panic: %v", e.Value) }

func (j *jobManager) process(result jobResult, invoke func(func())) {
	j.mu.Lock()
	job, ok := j.pending[result.id]
	if !ok {
		j.mu.Unlock()
		return
	}
	if job.serial == nil {
		delete(j.pending, job.id)
	}
	j.mu.Unlock()

	invoke(func() { job.cb(result.value, result.err) })

	if job.serial == nil {
		return
	}
	j.mu.Lock()
	delete(j.pending, job.id)
	queue := j.queues[job.serial.key]
	if len(queue) > 0 && queue[0] == job {
		queue = queue[1:]
	}
	if len(queue) == 0 {
		delete(j.queues, job.serial.key)
		j.running[job.serial.key] = false
	} else {
		j.queues[job.serial.key] = queue
		j.startLocked(queue[0])
	}
	j.mu.Unlock()
}

func (j *jobManager) drain(invoke func(func())) {
	for {
		select {
		case result := <-j.done:
			j.process(result, invoke)
		default:
			return
		}
	}
}

func (j *jobManager) pendingCount() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.pending)
}

// wait closes admission, then runs completed callbacks on the match goroutine
// until all jobs finish or timeout expires. Jobs that remain at the deadline
// get context.DeadlineExceeded callbacks and late worker results are ignored.
func (j *jobManager) wait(timeout time.Duration, invoke func(func())) {
	j.mu.Lock()
	j.accept = false
	j.mu.Unlock()
	if j.pendingCount() == 0 {
		j.cancel()
		return
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for j.pendingCount() > 0 {
		select {
		case result := <-j.done:
			j.process(result, invoke)
		case <-timer.C:
			j.timeout(invoke)
			j.cancel()
			return
		}
	}
	j.cancel()
}

func (j *jobManager) timeout(invoke func(func())) {
	j.mu.Lock()
	jobs := make([]*asyncJob, 0, len(j.pending))
	for _, job := range j.pending {
		jobs = append(jobs, job)
	}
	sort.Slice(jobs, func(a, b int) bool { return jobs[a].id < jobs[b].id })
	j.pending = make(map[uint64]*asyncJob)
	j.queues = make(map[string][]*asyncJob)
	j.running = make(map[string]bool)
	j.mu.Unlock()
	for _, job := range jobs {
		invoke(func() { job.cb(nil, context.DeadlineExceeded) })
	}
}
