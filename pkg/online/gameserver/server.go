// Package gameserver is experimental: its API and documented formats may change in a minor release. See the API stability policy.
// runs one or more matches of a game at fixed tick rates in a plain Go process, without an NSGo app, window or core.Scope.
//
// The Update function a game gives game.Loop runs unchanged here: each match steps it with the same fixed dt, so dedicated-server code and client-side prediction share one simulation.
package gameserver

import (
	"context"
	"errors"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/nsgo-dev/game/pkg/datatable"
)

// Match is one game simulation stepped at Rate ticks per second.
type Match struct {
	// Name identifies the match in overrun reports and per-match metrics; a
	// Runner replaces an empty name with match_<index> when it starts.
	Name string
	// Rate is how many updates run a second, 60 when 0 or negative.
	Rate int
	// Update moves the match on by dt, always 1/Rate seconds. It runs on the
	// runner's goroutine and must return promptly.
	Update func(dt time.Duration)
	// OnStop runs once after the match's final tick when the context ends,
	// for notifying peers or flushing state. Optional.
	OnStop func()
	// Mailbox bounds the callbacks queued by Post and Call that have not run
	// yet, 1024 when 0 or negative.
	Mailbox int
	// PendingTimeout bounds how long Runner.Run waits for asynchronous jobs submitted through Go or Serial after the context ends. Five seconds when zero. Jobs that remain at the deadline receive context.DeadlineExceeded.
	PendingTimeout time.Duration
	// MaxPending caps asynchronous jobs submitted through Go or Serial. The default is DefaultMaxPending.
	MaxPending int
	// Data is the data table generation used for this match. Supply a snapshot
	// before starting, or let the Runner pin one from its Data set before the
	// first tick. Leave it unchanged once the match starts.
	Data *datatable.Snapshot

	mailboxMu sync.Mutex
	mailbox   []func()
	stopped   bool
	stopc     chan struct{}

	jobsMu sync.Mutex
	jobs   *jobManager
}

var (
	// ErrMailboxFull is returned by Post and Call when the match's mailbox
	// already holds Mailbox callbacks.
	ErrMailboxFull = errors.New("gameserver: match mailbox full")
	// ErrMatchStopped is returned by Post and Call once the match has stopped,
	// and by a pending Call whose callback was dropped or panicked.
	ErrMatchStopped = errors.New("gameserver: match stopped")
)

const (
	defaultMatchMailbox = 1024
	// mailboxBudget is how many queued callbacks a match runs before each
	// Update, so a burst spreads over ticks instead of overrunning one.
	mailboxBudget = 64
)

func (m *Match) mailboxCapacity() int {
	if m.Mailbox > 0 {
		return m.Mailbox
	}
	return defaultMatchMailbox
}

// stopChan returns the channel closed when the match stops. The caller holds
// mailboxMu.
func (m *Match) stopChan() chan struct{} {
	if m.stopc == nil {
		m.stopc = make(chan struct{})
	}
	return m.stopc
}

// Post queues fn to run on the match goroutine before a future Update, in
// FIFO order with other posted work. It never blocks: a full mailbox returns
// ErrMailboxFull and a stopped match ErrMatchStopped. A panic in fn follows
// the runner's OnPanic policy, like a panic in Update.
func (m *Match) Post(fn func()) error {
	if m == nil || fn == nil {
		return ErrMatchStopped
	}
	m.mailboxMu.Lock()
	defer m.mailboxMu.Unlock()
	if m.stopped {
		return ErrMatchStopped
	}
	if len(m.mailbox) >= m.mailboxCapacity() {
		return ErrMailboxFull
	}
	m.mailbox = append(m.mailbox, fn)
	return nil
}

// Call runs fn on the match goroutine and waits for its result or for ctx to
// end. It returns ErrMailboxFull or ErrMatchStopped as Post does, and
// ErrMatchStopped when the match stops before fn runs or fn panics. Calling it
// from the match's own goroutine blocks until ctx ends, since fn can only run
// after the current callback returns.
func (m *Match) Call(ctx context.Context, fn func() error) error {
	if m == nil || fn == nil {
		return ErrMatchStopped
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.mailboxMu.Lock()
	stopc := m.stopChan()
	m.mailboxMu.Unlock()
	done := make(chan error, 1)
	err := m.Post(func() {
		res := ErrMatchStopped
		defer func() { done <- res }()
		res = fn()
	})
	if err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-stopc:
		select {
		case err := <-done:
			return err
		default:
			return ErrMatchStopped
		}
	case <-ctx.Done():
		return ctx.Err()
	}
}

// MailboxLen reports how many queued callbacks have not run yet.
func (m *Match) MailboxLen() int {
	if m == nil {
		return 0
	}
	m.mailboxMu.Lock()
	defer m.mailboxMu.Unlock()
	return len(m.mailbox)
}

// nextPosted pops the oldest queued callback, or returns nil when the mailbox
// is empty.
func (m *Match) nextPosted() func() {
	m.mailboxMu.Lock()
	defer m.mailboxMu.Unlock()
	if len(m.mailbox) == 0 {
		return nil
	}
	fn := m.mailbox[0]
	m.mailbox[0] = nil
	m.mailbox = m.mailbox[1:]
	return fn
}

// stopMailbox rejects further posts, drops queued work and releases pending
// Calls.
func (m *Match) stopMailbox() {
	m.mailboxMu.Lock()
	defer m.mailboxMu.Unlock()
	if m.stopped {
		return
	}
	m.stopped = true
	m.mailbox = nil
	close(m.stopChan())
}

// Runner steps the matches in Matches concurrently, each at its own rate,
// until its context is canceled.
type Runner struct {
	// Matches are the matches to run. A nil Update is an error.
	Matches []*Match
	// Data supplies the current data table generation to every starting match
	// that has no explicit snapshot. Load it before starting the Runner.
	Data *datatable.Set
	// Health, when set, records every match tick's duration in the health's
	// nsgo_server_match_tick_seconds histogram. Wrap OnOverrun with the
	// health's OnOverrun to count overruns and missed ticks per match too.
	Health *Health
	// OnOverrun, when set, reports a tick that finished past the next tick's
	// deadline. lag is the time past the deadline and missed is how many whole
	// intervals that covers (at least 1). The runner does not catch up the
	// missed ticks: the deadline resets to one interval from when the slow
	// update returns, so a slow update slows the match instead of running a
	// burst.
	OnOverrun func(m *Match, lag time.Duration, missed int)
	// OnPanic, when set, reports a panic recovered from a match's Update, a
	// callback queued with Post or Call, or OnStop and chooses the outcome. With StopMatch (the zero value, also
	// the default when OnPanic is nil) only the panicking match ends: it
	// never ticks again, its OnStop runs once, and the runner keeps going.
	// With Crash every match stops, every OnStop runs, and Run re-panics
	// with the recovered value.
	OnPanic func(p Panic) PanicAction
}

// interval returns the match's fixed step, defaulting to 60 Hz.
func (m *Match) interval() time.Duration {
	rate := m.Rate
	if rate <= 0 {
		rate = 60
	}
	step := time.Duration(int64(time.Second) / int64(rate))
	if step <= 0 {
		return time.Nanosecond
	}
	return step
}

func (m *Match) ensureJobs() *jobManager {
	m.jobsMu.Lock()
	defer m.jobsMu.Unlock()
	if m.jobs == nil {
		m.jobs = newJobManager(m.MaxPending)
	}
	return m.jobs
}

// Run starts every match and blocks until ctx is canceled and each match has
// finished its current tick and run OnStop. It returns an error without
// starting anything when a match has no Update.
func (r *Runner) Run(ctx context.Context) error {
	if len(r.Matches) == 0 {
		return errors.New("gameserver: no matches to run")
	}
	for _, m := range r.Matches {
		if m == nil || m.Update == nil {
			return errors.New("gameserver: a match has no Update function")
		}
	}
	var data *datatable.Snapshot
	if r.Data != nil {
		data = r.Data.Current()
		if data == nil {
			return errors.New("gameserver: the data table set has not loaded")
		}
	}
	for i, m := range r.Matches {
		if m.Name == "" {
			m.Name = "match_" + strconv.Itoa(i)
		}
		if m.Data == nil {
			m.Data = data
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ps := &panicState{}
	done := make(chan struct{}, len(r.Matches))
	for _, m := range r.Matches {
		go func(m *Match) {
			defer func() {
				r.runOnStop(m, cancel, ps)
				done <- struct{}{}
			}()
			r.runMatch(ctx, m, cancel, ps)
		}(m)
	}
	for range r.Matches {
		<-done
	}
	if v := ps.crashValue(); v != nil {
		panic(v)
	}
	return nil
}

func (r *Runner) runMatch(ctx context.Context, m *Match, cancel context.CancelFunc, ps *panicState) {
	defer m.stopMailbox()
	jobs := m.ensureJobs()
	// Deferred after stopMailbox so it runs first: pending job callbacks run on this goroutine before the mailbox closes and before Run calls OnStop.
	defer jobs.wait(m.PendingTimeout, func(fn func()) {
		defer func() { _ = recover() }()
		fn()
	})
	step := m.interval()
	next := time.Now().Add(step)
	timer := time.NewTimer(step)
	defer timer.Stop()
	var tick uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}
		tick++
		jobs.drain(func(fn func()) {
			defer func() { _ = recover() }()
			fn()
		})
		if ctx.Err() != nil {
			return
		}
		start := time.Now()
		if !r.guardMailbox(m, tick, cancel, ps) {
			return
		}
		if !r.guardUpdate(m, step, tick, cancel, ps) {
			return
		}
		if r.Health != nil {
			r.Health.ObserveMatchTick(m.Name, time.Since(start))
		}
		now := time.Now()
		next = next.Add(step)
		if now.After(next) {
			if r.OnOverrun != nil {
				lag := now.Sub(next)
				missed := int(lag / step)
				if missed < 1 {
					missed = 1
				}
				r.OnOverrun(m, lag, missed)
				now = time.Now()
			}
			if ctx.Err() != nil {
				return
			}
			next = now.Add(step)
			timer.Reset(step)
			continue
		}
		if ctx.Err() != nil {
			return
		}
		timer.Reset(next.Sub(now))
	}
}

// guardUpdate runs one tick of m.Update, recovering a panic into handlePanic.
// It reports whether the match may keep ticking.
func (r *Runner) guardUpdate(m *Match, dt time.Duration, tick uint64, cancel context.CancelFunc, ps *panicState) (ok bool) {
	defer func() {
		if v := recover(); v != nil {
			r.handlePanic(m, v, tick, cancel, ps)
			ok = false
		}
	}()
	m.Update(dt)
	return true
}

// guardMailbox runs up to mailboxBudget posted callbacks before a tick's
// Update, recovering a panic into handlePanic like guardUpdate. It reports
// whether the match may keep ticking.
func (r *Runner) guardMailbox(m *Match, tick uint64, cancel context.CancelFunc, ps *panicState) (ok bool) {
	defer func() {
		if v := recover(); v != nil {
			r.handlePanic(m, v, tick, cancel, ps)
			ok = false
		}
	}()
	for range mailboxBudget {
		fn := m.nextPosted()
		if fn == nil {
			break
		}
		fn()
	}
	return true
}

// runOnStop runs m.OnStop once, recovering and reporting a panic the same way
// a panicking Update is, so a failing OnStop never kills the process.
func (r *Runner) runOnStop(m *Match, cancel context.CancelFunc, ps *panicState) {
	if m.OnStop == nil {
		return
	}
	defer func() {
		if v := recover(); v != nil {
			r.handlePanic(m, v, 0, cancel, ps)
		}
	}()
	m.OnStop()
}

// handlePanic reports a recovered panic through OnPanic and applies the chosen
// action: StopMatch ends only this match, Crash stops every match and makes
// Run re-panic once all OnStop callbacks have run.
func (r *Runner) handlePanic(m *Match, v any, tick uint64, cancel context.CancelFunc, ps *panicState) {
	action := StopMatch
	if r.OnPanic != nil {
		action = r.OnPanic(Panic{Match: m, Value: v, Stack: debug.Stack(), Tick: tick, Time: time.Now()})
	}
	if action == Crash {
		ps.set(v)
		cancel()
	}
}
