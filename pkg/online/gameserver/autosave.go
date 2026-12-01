package gameserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
	"golang.org/x/text/unicode/norm"

	"github.com/nsgo-dev/game/internal/savefile"
)

// DefaultAutosaveInterval is how long a dirty key waits before Autosave
// snapshots and writes it when Autosave.Every is zero or negative.
const DefaultAutosaveInterval = 30 * time.Second

var (
	errAutosaveNoStore    = errors.New("gameserver: autosave has no Store")
	errAutosaveNoSnapshot = errors.New("gameserver: autosave has no Snapshot function")
	errAutosaveAborted    = errors.New("gameserver: autosave snapshot aborted")
	errFileStoreEmptyDir  = errors.New("gameserver: file store requires a non-empty directory")
	errFileStoreInvalid   = errors.New("gameserver: invalid snapshot key")
	errFileStoreNotText   = errors.New("gameserver: snapshot must be valid YAML or JSON text")
)

// Store persists named world snapshots for Autosave.
type Store interface {
	// Write stores data under key, honoring ctx when possible.
	Write(ctx context.Context, key string, data []byte) error
	// Read loads the stored snapshot for key, or an error wrapping os.ErrNotExist when absent.
	Read(ctx context.Context, key string) ([]byte, error)
}

// Autosave performs write-behind persistence of a persistent world without
// stalling Match.Update on disk or database I/O.
//
// Call MarkDirty from Update whenever a key's state changes, and Attach to the
// Match that owns that state. At each Every interval, due dirty keys are
// snapshotted on the match goroutine between ticks and written on a background
// goroutine. Multiple MarkDirty calls for the same key coalesce into one
// snapshot, and a newer snapshot supersedes an unwritten older one. A failed
// write keeps the key dirty and retries with exponential backoff so the latest
// snapshot wins. Call Flush from Match.OnStop or during a graceful drain to
// snapshot and persist all dirty state before exit.
type Autosave struct {
	// Every is how long a dirty key waits before it is snapshotted and written.
	// DefaultAutosaveInterval (30s) when zero or negative.
	Every time.Duration
	// Store persists encoded snapshots, such as FileStore(dir) or a custom store.
	Store Store
	// Snapshot encodes the current state for key as YAML or JSON text. It runs
	// on the attached match's goroutine between ticks, or on the caller's
	// goroutine during Flush once the match is no longer ticking.
	Snapshot func(key string) ([]byte, error)
	// OnError, when set, receives snapshot and write failures. Write failures
	// are reported from the background writer goroutine without holding locks.
	OnError func(key string, err error)

	now func() time.Time // defaults to time.Now; overridden in internal tests

	// snapMu serializes snapshotAndQueue calls so concurrent Flushes wait for
	// an in-progress Snapshot to enqueue its write and never invoke Snapshot
	// concurrently. Lock order: snapMu -> mu (never mu -> snapMu).
	snapMu sync.Mutex

	mu             sync.Mutex
	match          *Match
	keys           map[string]*autosaveKey
	nextDue        time.Time
	nextSeq        uint64
	pending        map[string]*pendingWrite
	queue          []string
	inFlight       map[string]uint64
	writerRunning  bool
	flushReqs      []*flushSnapshotReq
	waiters        []*flushWaiter
	pendingFlushes int
	lastDone       map[string]writeOutcome
}

type writeOutcome struct {
	seq uint64
	err error
}

type autosaveKey struct {
	dirty    bool
	dueAt    time.Time
	retryAt  time.Time
	failures int
}

type pendingWrite struct {
	data []byte
	seq  uint64
	ctx  context.Context
}

type flushSnapshotReq struct {
	ctx     context.Context
	done    chan struct{}
	aborted bool
	targets map[string]uint64
	errs    []error
}

type flushWaiter struct {
	targets map[string]uint64
	errs    []error
	done    chan struct{}
}

func (a *Autosave) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a *Autosave) interval() time.Duration {
	if a.Every > 0 {
		return a.Every
	}
	return DefaultAutosaveInterval
}

func (a *Autosave) ensureKeyLocked(key string) *autosaveKey {
	if a.keys == nil {
		a.keys = make(map[string]*autosaveKey)
	}
	ks := a.keys[key]
	if ks == nil {
		ks = &autosaveKey{}
		a.keys[key] = ks
	}
	return ks
}

func (a *Autosave) recomputeNextDueLocked() {
	var earliest time.Time
	for _, ks := range a.keys {
		if !ks.dirty {
			continue
		}
		if earliest.IsZero() || ks.dueAt.Before(earliest) {
			earliest = ks.dueAt
		}
	}
	a.nextDue = earliest
}

func (a *Autosave) backoff(failures int) time.Duration {
	interval := a.interval()
	base := interval
	if base > time.Second {
		base = time.Second
	}
	if base <= 0 {
		base = time.Millisecond
	}
	maxDelay := interval * 16
	if interval >= time.Second && maxDelay < 5*time.Minute {
		maxDelay = 5 * time.Minute
	}
	d := base
	for i := 1; i < failures && d < maxDelay; i++ {
		if d > maxDelay/2 {
			d = maxDelay
			break
		}
		d *= 2
	}
	if d > maxDelay {
		d = maxDelay
	}
	return d
}

// MarkDirty records that key's state changed and needs to be snapshotted and
// persisted. It is cheap, safe for concurrent use, and coalesces repeated
// calls for the same key.
func (a *Autosave) MarkDirty(key string) {
	if a == nil || key == "" {
		return
	}
	now := a.clock()
	a.mu.Lock()
	ks := a.ensureKeyLocked(key)
	if !ks.dirty {
		ks.dirty = true
		due := now.Add(a.interval())
		if !ks.retryAt.IsZero() && ks.retryAt.After(due) {
			due = ks.retryAt
		}
		ks.dueAt = due
		if a.nextDue.IsZero() || due.Before(a.nextDue) {
			a.nextDue = due
		}
	}
	a.mu.Unlock()
}

// Attach connects a to m so due dirty keys are snapshotted on m's goroutine
// between ticks and written on a background goroutine. Calling Attach more
// than once with the same match is a no-op.
func (a *Autosave) Attach(m *Match) {
	if a == nil || m == nil {
		return
	}
	a.mu.Lock()
	a.match = m
	a.mu.Unlock()
	m.attachAutosave(a)
}

// Flush snapshots every currently dirty key (ignoring Every and retry backoff)
// and waits until those snapshots and any already-queued or in-flight writes
// finish or ctx ends. While the attached match is ticking, snapshots are taken
// on the match goroutine between ticks; once the match has stopped (such as
// inside Match.OnStop) or when unattached, Flush snapshots directly. Do not
// call Flush from inside Match.Update.
func (a *Autosave) Flush(ctx context.Context) error {
	if a == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	a.mu.Lock()
	m := a.match
	a.pendingFlushes++
	a.mu.Unlock()
	trackingFlush := true
	releaseFlushTrackingLocked := func() {
		if !trackingFlush {
			return
		}
		trackingFlush = false
		a.pendingFlushes--
		if a.pendingFlushes == 0 {
			a.lastDone = nil
		}
	}
	defer func() {
		if trackingFlush {
			a.mu.Lock()
			releaseFlushTrackingLocked()
			a.mu.Unlock()
		}
	}()

	var targets map[string]uint64
	var errs []error

	if m != nil {
		if tickDone := m.tickingChannel(); tickDone != nil {
			req := &flushSnapshotReq{
				ctx:  ctx,
				done: make(chan struct{}),
			}
			a.mu.Lock()
			a.flushReqs = append(a.flushReqs, req)
			a.mu.Unlock()
			m.wakeAutosave()

			select {
			case <-req.done:
				if req.aborted {
					return errAutosaveAborted
				}
				targets, errs = req.targets, req.errs
			case <-tickDone:
				select {
				case <-req.done:
					if req.aborted {
						return errAutosaveAborted
					}
					targets, errs = req.targets, req.errs
				default:
					a.cancelFlushReq(req)
					if err := ctx.Err(); err != nil {
						return err
					}
					targets, errs = a.snapshotAndQueue(true, ctx)
				}
			case <-ctx.Done():
				a.cancelFlushReq(req)
				return ctx.Err()
			}
		} else {
			targets, errs = a.snapshotAndQueue(true, ctx)
		}
	} else {
		targets, errs = a.snapshotAndQueue(true, ctx)
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if len(targets) == 0 {
		return errors.Join(errs...)
	}

	waiter := &flushWaiter{
		targets: targets,
		errs:    errs,
		done:    make(chan struct{}),
	}
	a.mu.Lock()
	// Collect outcomes for targets that already finished between snapshotAndQueue and waiter registration.
	for key, wantSeq := range waiter.targets {
		if out, ok := a.lastDone[key]; ok && out.seq >= wantSeq {
			delete(waiter.targets, key)
			if out.err != nil {
				waiter.errs = append(waiter.errs, fmt.Errorf("gameserver: write %q: %w", key, out.err))
			}
		}
	}
	releaseFlushTrackingLocked()
	if len(waiter.targets) == 0 {
		close(waiter.done)
	} else {
		a.waiters = append(a.waiters, waiter)
	}
	a.mu.Unlock()

	select {
	case <-waiter.done:
		return errors.Join(waiter.errs...)
	case <-ctx.Done():
		a.removeFlushWaiter(waiter)
		return ctx.Err()
	}
}

func (a *Autosave) cancelFlushReq(req *flushSnapshotReq) {
	a.mu.Lock()
	for i, r := range a.flushReqs {
		if r == req {
			a.flushReqs = slices.Delete(a.flushReqs, i, i+1)
			break
		}
	}
	a.mu.Unlock()
}

func (a *Autosave) removeFlushWaiter(waiter *flushWaiter) {
	a.mu.Lock()
	for i, w := range a.waiters {
		if w == waiter {
			a.waiters = slices.Delete(a.waiters, i, i+1)
			break
		}
	}
	a.mu.Unlock()
}

// stepMatch runs on the match goroutine between ticks.
func (a *Autosave) stepMatch(flushOnly bool) {
	a.mu.Lock()
	reqs := a.flushReqs
	a.flushReqs = nil
	if len(reqs) == 0 {
		if flushOnly || a.nextDue.IsZero() || a.clock().Before(a.nextDue) {
			a.mu.Unlock()
			return
		}
		a.mu.Unlock()
		_, _ = a.snapshotAndQueue(false, nil)
		return
	}
	a.mu.Unlock()

	completed := false
	defer func() {
		if !completed {
			for _, req := range reqs {
				req.aborted = true
				close(req.done)
			}
		}
	}()

	var writeCtx context.Context
	if len(reqs) == 1 {
		writeCtx = reqs[0].ctx
	}
	targets, errs := a.snapshotAndQueue(true, writeCtx)
	for _, req := range reqs {
		copiedTargets := make(map[string]uint64, len(targets))
		for k, v := range targets {
			copiedTargets[k] = v
		}
		req.targets = copiedTargets
		if len(errs) > 0 {
			req.errs = append([]error(nil), errs...)
		}
		close(req.done)
	}
	completed = true
}

// snapshotAndQueue snapshots either all dirty keys (all=true, for Flush) or
// only due dirty keys (all=false, for periodic autosave) and queues them for
// background writing. When all is true, it returns the target sequence numbers
// for every dirty, pending, or in-flight key plus any immediate snapshot errors.
func (a *Autosave) snapshotAndQueue(all bool, flushCtx context.Context) (map[string]uint64, []error) {
	type snapshotErr struct {
		key string
		err error
	}
	var (
		targets  map[string]uint64
		errs     []error
		onError  func(string, error)
		reported []snapshotErr
	)

	func() {
		a.snapMu.Lock()
		defer a.snapMu.Unlock()

		now := a.clock()
		a.mu.Lock()
		var keys []string
		for key, ks := range a.keys {
			if !ks.dirty {
				continue
			}
			if all || !now.Before(ks.dueAt) {
				keys = append(keys, key)
				ks.dirty = false
			}
		}
		if len(keys) > 0 || !all {
			a.recomputeNextDueLocked()
		}
		snapshotFn := a.Snapshot
		onError = a.OnError

		if all {
			targets = make(map[string]uint64, len(keys)+len(a.pending)+len(a.inFlight))
			for k, seq := range a.inFlight {
				targets[k] = seq
			}
			for k, pw := range a.pending {
				targets[k] = pw.seq
				if pw.ctx != nil && pw.ctx != flushCtx {
					if pw.ctx.Err() != nil {
						pw.ctx = flushCtx
					} else {
						pw.ctx = nil
					}
				}
			}
		}
		a.mu.Unlock()

		if len(keys) == 0 {
			return
		}
		slices.Sort(keys)

		for _, key := range keys {
			var data []byte
			var err error
			if snapshotFn == nil {
				err = errAutosaveNoSnapshot
			} else {
				data, err = snapshotFn(key)
			}
			if err != nil {
				a.mu.Lock()
				ks := a.ensureKeyLocked(key)
				ks.dirty = true
				ks.failures++
				delay := a.backoff(ks.failures)
				ks.retryAt = a.clock().Add(delay)
				ks.dueAt = ks.retryAt
				a.recomputeNextDueLocked()
				a.mu.Unlock()
				reported = append(reported, snapshotErr{key: key, err: err})
				if all {
					errs = append(errs, fmt.Errorf("gameserver: snapshot %q: %w", key, err))
				}
				continue
			}

			cloned := bytes.Clone(data)
			a.mu.Lock()
			a.nextSeq++
			seq := a.nextSeq
			if all {
				targets[key] = seq
			}
			a.enqueueWriteLocked(key, cloned, seq, flushCtx)
			a.mu.Unlock()
		}
	}()

	if onError != nil {
		for _, se := range reported {
			onError(se.key, se.err)
		}
	}
	return targets, errs
}

func (a *Autosave) enqueueWriteLocked(key string, data []byte, seq uint64, flushCtx context.Context) {
	if a.pending == nil {
		a.pending = make(map[string]*pendingWrite)
	}
	if existing, ok := a.pending[key]; ok {
		existing.data = data
		existing.seq = seq
		// Keep a flush context only if it is the sole live flush waiting on this key.
		if flushCtx == nil {
			existing.ctx = nil
		} else if existing.ctx != nil && existing.ctx != flushCtx {
			if existing.ctx.Err() != nil {
				existing.ctx = flushCtx
			} else {
				existing.ctx = nil
			}
		}
	} else {
		a.pending[key] = &pendingWrite{data: data, seq: seq, ctx: flushCtx}
		a.queue = append(a.queue, key)
	}
	if !a.writerRunning {
		a.writerRunning = true
		go a.runWriter()
	}
}

func (a *Autosave) runWriter() {
	for {
		a.mu.Lock()
		if len(a.queue) == 0 {
			a.queue = nil
			a.writerRunning = false
			a.mu.Unlock()
			return
		}
		key := a.queue[0]
		a.queue[0] = ""
		a.queue = a.queue[1:]
		pw := a.pending[key]
		delete(a.pending, key)
		if a.inFlight == nil {
			a.inFlight = make(map[string]uint64)
		}
		a.inFlight[key] = pw.seq
		store := a.Store
		onError := a.OnError
		writeCtx := pw.ctx
		if writeCtx == nil {
			writeCtx = context.Background()
		}
		a.mu.Unlock()

		var err error
		if store == nil {
			err = errAutosaveNoStore
		} else {
			err = store.Write(writeCtx, key, pw.data)
		}

		a.mu.Lock()
		delete(a.inFlight, key)
		if a.pendingFlushes > 0 {
			if a.lastDone == nil {
				a.lastDone = make(map[string]writeOutcome)
			}
			a.lastDone[key] = writeOutcome{seq: pw.seq, err: err}
		}
		if err == nil {
			if ks := a.keys[key]; ks != nil {
				ks.failures = 0
				ks.retryAt = time.Time{}
				if !ks.dirty && a.pending[key] == nil {
					delete(a.keys, key)
				}
			}
			a.notifyWaitersLocked(key, pw.seq, nil)
		} else {
			if a.pending[key] == nil {
				ks := a.ensureKeyLocked(key)
				ks.dirty = true
				ks.failures++
				delay := a.backoff(ks.failures)
				ks.retryAt = a.clock().Add(delay)
				ks.dueAt = ks.retryAt
				a.recomputeNextDueLocked()
			}
			a.notifyWaitersLocked(key, pw.seq, err)
		}
		a.mu.Unlock()

		if err != nil && onError != nil {
			onError(key, err)
		}
	}
}

func (a *Autosave) notifyWaitersLocked(key string, seq uint64, err error) {
	if len(a.waiters) == 0 {
		return
	}
	kept := a.waiters[:0]
	for _, w := range a.waiters {
		if wantSeq, ok := w.targets[key]; ok && seq >= wantSeq {
			delete(w.targets, key)
			if err != nil {
				w.errs = append(w.errs, fmt.Errorf("gameserver: write %q: %w", key, err))
			}
		}
		if len(w.targets) == 0 {
			close(w.done)
		} else {
			kept = append(kept, w)
		}
	}
	for i := len(kept); i < len(a.waiters); i++ {
		a.waiters[i] = nil
	}
	a.waiters = kept
}

// Match hook helpers for Autosave.

func (m *Match) attachAutosave(a *Autosave) {
	m.autosaveMu.Lock()
	defer m.autosaveMu.Unlock()
	if m.autosaveWake == nil {
		m.autosaveWake = make(chan struct{}, 1)
	}
	if slices.Contains(m.autosaves, a) {
		return
	}
	m.autosaves = append(m.autosaves, a)
}

func (m *Match) attachedAutosaves() []*Autosave {
	m.autosaveMu.Lock()
	defer m.autosaveMu.Unlock()
	if len(m.autosaves) == 0 {
		return nil
	}
	out := make([]*Autosave, len(m.autosaves))
	copy(out, m.autosaves)
	return out
}

func (m *Match) startAutosaveTicking() chan struct{} {
	m.autosaveMu.Lock()
	defer m.autosaveMu.Unlock()
	if m.autosaveWake == nil {
		m.autosaveWake = make(chan struct{}, 1)
	}
	m.ticking = true
	m.tickDone = make(chan struct{})
	return m.autosaveWake
}

func (m *Match) stopAutosaveTicking() {
	m.autosaveMu.Lock()
	defer m.autosaveMu.Unlock()
	if !m.ticking {
		return
	}
	m.ticking = false
	close(m.tickDone)
}

func (m *Match) tickingChannel() chan struct{} {
	m.autosaveMu.Lock()
	defer m.autosaveMu.Unlock()
	if !m.ticking {
		return nil
	}
	return m.tickDone
}

func (m *Match) wakeAutosave() {
	m.autosaveMu.Lock()
	wake := m.autosaveWake
	m.autosaveMu.Unlock()
	if wake == nil {
		return
	}
	select {
	case wake <- struct{}{}:
	default:
	}
}

// FileStore returns a Store that writes each key as a plain-text YAML or JSON
// file in dir using the same atomic staging, backup (.bak), directory sync,
// and stale temporary-file cleanup mechanics as pkg/save.
//
// Write refuses empty, binary, or syntactically invalid YAML/JSON snapshots
// without touching existing files. Read falls back to <key>.bak when the
// primary file is absent, unreadable, or corrupt.
func FileStore(dir string) Store {
	return &fileStore{dir: dir}
}

type fileStore struct {
	dir       string
	sweepOnce sync.Once
	mu        sync.Mutex
}

func (f *fileStore) primaryPath(key string) string { return filepath.Join(f.dir, key) }
func (f *fileStore) backupPath(key string) string  { return filepath.Join(f.dir, key+".bak") }

func validateFileStoreKey(key string) error {
	if err := savefile.ValidateName(key); err != nil {
		return fmt.Errorf("%w: %q", errFileStoreInvalid, key)
	}
	lower := strings.ToLower(key)
	if strings.HasSuffix(lower, ".bak") || strings.HasSuffix(lower, ".tmp") {
		return fmt.Errorf("%w: %q uses reserved suffix", errFileStoreInvalid, key)
	}
	return nil
}

func (f *fileStore) caseCollision(key string) (string, bool) {
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return "", false
	}
	normKey := norm.NFC.String(key)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".save-") && strings.HasSuffix(name, ".tmp") {
			continue
		}
		base := strings.TrimSuffix(name, ".bak")
		if base != key && strings.EqualFold(norm.NFC.String(base), normKey) {
			return base, true
		}
	}
	return "", false
}

func validateSnapshotText(data []byte) error {
	if len(bytes.TrimSpace(data)) == 0 {
		return fmt.Errorf("%w: empty snapshot", errFileStoreNotText)
	}
	if !utf8.Valid(data) {
		return fmt.Errorf("%w: invalid UTF-8", errFileStoreNotText)
	}
	for _, b := range data {
		if (b < 0x20 && b != '\t' && b != '\n' && b != '\r') || b == 0x7f {
			return fmt.Errorf("%w: contains binary control byte 0x%02x", errFileStoreNotText, b)
		}
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	docs := 0
	for {
		var node yaml.Node
		err := dec.Decode(&node)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %w", errFileStoreNotText, err)
		}
		docs++
	}
	if docs == 0 {
		return fmt.Errorf("%w: empty YAML document", errFileStoreNotText)
	}
	return nil
}

func isValidSnapshotText(data []byte) bool {
	return validateSnapshotText(data) == nil
}

func (f *fileStore) Write(ctx context.Context, key string, data []byte) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if f.dir == "" {
		return errFileStoreEmptyDir
	}
	if err := validateFileStoreKey(key); err != nil {
		return err
	}
	if err := validateSnapshotText(data); err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if existing, collides := f.caseCollision(key); collides {
		return fmt.Errorf("%w: %q collides with existing key %q on a case-insensitive file system", errFileStoreInvalid, key, existing)
	}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return fmt.Errorf("gameserver: create store directory %q: %w", f.dir, err)
	}
	f.sweepOnce.Do(func() { savefile.SweepStaleTemps(f.dir) })

	if err := savefile.WriteWithBackup(f.dir, f.primaryPath(key), f.backupPath(key), data, isValidSnapshotText); err != nil {
		return fmt.Errorf("gameserver: write snapshot %q: %w", key, err)
	}
	return nil
}

func (f *fileStore) Read(ctx context.Context, key string) ([]byte, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if f.dir == "" {
		return nil, errFileStoreEmptyDir
	}
	if err := validateFileStoreKey(key); err != nil {
		return nil, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(f.primaryPath(key))
	if err == nil && isValidSnapshotText(data) {
		return data, nil
	}
	bak, bakErr := os.ReadFile(f.backupPath(key))
	if bakErr == nil && isValidSnapshotText(bak) {
		return bak, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		if errors.Is(bakErr, os.ErrNotExist) {
			return nil, fmt.Errorf("gameserver: read snapshot %q: %w", key, os.ErrNotExist)
		}
		if bakErr != nil {
			return nil, fmt.Errorf("gameserver: read backup snapshot %q: %w", key, bakErr)
		}
		return nil, fmt.Errorf("gameserver: read backup snapshot %q: %w", key, validateSnapshotText(bak))
	}
	if err != nil {
		return nil, fmt.Errorf("gameserver: read snapshot %q: %w", key, err)
	}
	return nil, fmt.Errorf("gameserver: read snapshot %q: %w", key, validateSnapshotText(data))
}
