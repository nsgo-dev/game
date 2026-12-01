//go:build !(js && wasm)

package entities

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

const parWebSerialOnly = false

const maxParRunnerFreeList = 16

func maxParWorkers() int {
	return max(64, runtime.GOMAXPROCS(0)*2)
}

func resolveParWorkers(requested int) int {
	if requested <= 0 {
		requested = runtime.GOMAXPROCS(0)
	}
	if requested < 1 {
		return 1
	}
	return min(requested, maxParWorkers())
}

type parRunner interface {
	runChunk(chunkIdx int)
}

type parJob struct {
	runner     parRunner
	numChunks  int32
	nextChunk  atomic.Int32
	remaining  atomic.Int32
	panicked   atomic.Bool
	done       chan struct{}
	workers    []*parWorker
	panicMu    sync.Mutex
	panicVal   any
	panicChunk int32
	hasPanic   bool
}

func (j *parJob) work() {
	for {
		if j.panicked.Load() {
			return
		}
		chunk := j.nextChunk.Add(1) - 1
		if chunk >= j.numChunks {
			return
		}
		j.runChunkSafe(chunk)
	}
}

func (j *parJob) runChunkSafe(chunk int32) {
	defer func() {
		if r := recover(); r != nil {
			j.recordPanic(chunk, r)
		}
	}()
	j.runner.runChunk(int(chunk))
}

func (j *parJob) recordPanic(chunk int32, val any) {
	j.panicked.Store(true)
	j.panicMu.Lock()
	if !j.hasPanic || chunk < j.panicChunk {
		j.hasPanic = true
		j.panicChunk = chunk
		j.panicVal = val
	}
	j.panicMu.Unlock()
}

type parWorker struct {
	jobCh chan *parJob
}

type parPool struct {
	mu       sync.Mutex
	idle     []*parWorker
	freeJobs []*parJob
	spawned  int
}

var globalParPool parPool

func (p *parPool) acquireJob(wantHelpers int) *parJob {
	maxHelpers := maxParWorkers() - 1
	var job *parJob

	p.mu.Lock()
	if n := len(p.freeJobs); n > 0 {
		job = p.freeJobs[n-1]
		p.freeJobs[n-1] = nil
		p.freeJobs = p.freeJobs[:n-1]
	}
	if job == nil {
		job = &parJob{
			done:    make(chan struct{}, 1),
			workers: make([]*parWorker, 0, max(wantHelpers, 8)),
		}
	} else {
		job.workers = job.workers[:0]
	}

	for len(job.workers) < wantHelpers && len(p.idle) > 0 {
		last := len(p.idle) - 1
		w := p.idle[last]
		p.idle[last] = nil
		p.idle = p.idle[:last]
		job.workers = append(job.workers, w)
	}

	need := wantHelpers - len(job.workers)
	canSpawn := 0
	if need > 0 && p.spawned < maxHelpers {
		canSpawn = min(need, maxHelpers-p.spawned)
		p.spawned += canSpawn
		if cap(p.idle) < p.spawned {
			grown := make([]*parWorker, len(p.idle), p.spawned)
			copy(grown, p.idle)
			p.idle = grown
		}
	}
	p.mu.Unlock()

	for i := 0; i < canSpawn; i++ {
		w := &parWorker{jobCh: make(chan *parJob, 1)}
		go p.runWorker(w)
		job.workers = append(job.workers, w)
	}
	return job
}

func (p *parPool) releaseWorker(w *parWorker) {
	p.mu.Lock()
	p.idle = append(p.idle, w)
	p.mu.Unlock()
}

func (p *parPool) releaseJob(job *parJob) {
	job.runner = nil
	job.panicVal = nil
	job.hasPanic = false
	clear(job.workers)
	job.workers = job.workers[:0]

	limit := maxParWorkers()
	p.mu.Lock()
	if len(p.freeJobs) < limit {
		if cap(p.freeJobs) < limit && len(p.freeJobs) == cap(p.freeJobs) {
			nextCap := min(limit, max(4, cap(p.freeJobs)*2))
			grown := make([]*parJob, len(p.freeJobs), nextCap)
			copy(grown, p.freeJobs)
			p.freeJobs = grown
		}
		p.freeJobs = append(p.freeJobs, job)
	}
	p.mu.Unlock()
}

func (p *parPool) runWorker(w *parWorker) {
	for job := range w.jobCh {
		p.execWorkerJob(w, job)
	}
}

func (p *parPool) execWorkerJob(w *parWorker, job *parJob) {
	completed := false
	defer func() {
		if completed {
			return
		}
		// Only reachable if a callback invoked runtime.Goexit() (such as testing.T.FailNow).
		// Drop this terminating goroutine from spawned instead of returning it to idle, stop
		// remaining chunk claims, and signal completion so the caller never deadlocks.
		job.panicked.Store(true)
		p.mu.Lock()
		p.spawned--
		p.mu.Unlock()
		if job.remaining.Add(-1) == 0 {
			job.done <- struct{}{}
		}
	}()
	job.work()
	// Return to the idle pool before signaling completion so the caller's
	// next parallel query sees every worker immediately available.
	p.releaseWorker(w)
	completed = true
	if job.remaining.Add(-1) == 0 {
		job.done <- struct{}{}
	}
}

func parDispatch(workers, numChunks int, runner parRunner) {
	wantHelpers := min(workers, numChunks) - 1
	job := globalParPool.acquireJob(wantHelpers)
	job.runner = runner
	job.numChunks = int32(numChunks)
	job.nextChunk.Store(0)
	job.panicked.Store(false)
	job.hasPanic = false
	job.panicVal = nil
	job.panicChunk = math.MaxInt32

	helpers := len(job.workers)
	job.remaining.Store(int32(helpers + 1))
	for i := 0; i < helpers; i++ {
		job.workers[i].jobCh <- job
	}

	callerDone := false
	defer func() {
		if !callerDone {
			// Caller unwound via runtime.Goexit(); wait for all helpers before returning
			// so outer defers never race with in-flight workers over runner or depth counters.
			job.panicked.Store(true)
			if job.remaining.Add(-1) != 0 {
				<-job.done
			}
			globalParPool.releaseJob(job)
		}
	}()

	job.work()
	if job.remaining.Add(-1) != 0 {
		<-job.done
	}
	callerDone = true

	hasPanic := job.hasPanic
	panicVal := job.panicVal
	globalParPool.releaseJob(job)
	if hasPanic {
		panic(panicVal)
	}
}

type parFreeList[T any] struct {
	mu    sync.Mutex
	items []*T
}

var parRunnerPools sync.Map

func getParFreeList[T any]() *parFreeList[T] {
	k := typeKeyOf[T]()
	if v, ok := parRunnerPools.Load(k); ok {
		return v.(*parFreeList[T])
	}
	fl := &parFreeList[T]{items: make([]*T, 0, 4)}
	actual, _ := parRunnerPools.LoadOrStore(k, fl)
	return actual.(*parFreeList[T])
}

func acquireParRunner[T any]() (*parFreeList[T], *T) {
	fl := getParFreeList[T]()
	fl.mu.Lock()
	if n := len(fl.items); n > 0 {
		item := fl.items[n-1]
		fl.items[n-1] = nil
		fl.items = fl.items[:n-1]
		fl.mu.Unlock()
		return fl, item
	}
	fl.mu.Unlock()
	return fl, new(T)
}

func releaseParRunner[T any](fl *parFreeList[T], item *T) {
	fl.mu.Lock()
	if len(fl.items) < maxParRunnerFreeList {
		fl.items = append(fl.items, item)
	}
	fl.mu.Unlock()
}
