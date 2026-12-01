package assets

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
)

// DefaultSubpackageProgressWeight is the default fraction of a group's
// loading progress reserved for downloading its platform subpackage before
// individual assets inside the group begin loading.
const DefaultSubpackageProgressWeight = 0.5

// SubpackageProgress reports incremental download progress for a platform
// subpackage load (such as WeChat's wx.loadSubpackage onProgressUpdate).
type SubpackageProgress struct {
	// Progress is a fraction in [0, 1], used when TotalBytes <= 0.
	Progress float64
	// LoadedBytes is the number of bytes downloaded so far when reported by
	// the host.
	LoadedBytes int64
	// TotalBytes is the total byte size of the subpackage when known.
	TotalBytes int64
}

func (p SubpackageProgress) fraction() float64 {
	var f float64
	if p.TotalBytes > 0 {
		f = float64(p.LoadedBytes) / float64(p.TotalBytes)
	} else {
		f = p.Progress
	}
	if math.IsNaN(f) || f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

// SubpackageHost loads and pre-downloads platform subpackages (such as WeChat
// wx.loadSubpackage and wx.preDownloadSubpackage) off the engine goroutine.
//
// Implementations may invoke onProgress from any goroutine; Manager marshals
// progress updates back onto its core.Scope. When no SubpackageHost is
// configured (the default on desktop, mobile, and web targets), subpackage
// mappings collapse to the main package so the same game code runs everywhere.
type SubpackageHost interface {
	// LoadSubpackage downloads and activates the named subpackage, calling
	// onProgress as bytes arrive and returning nil once its assets can be read.
	// It must respect ctx cancellation.
	LoadSubpackage(ctx context.Context, name string, onProgress func(SubpackageProgress)) error
	// PreDownloadSubpackage warms the named subpackage in the background
	// without blocking gameplay (for example wx.preDownloadSubpackage).
	PreDownloadSubpackage(ctx context.Context, name string) error
}

// SubpackageOptions configures mapping named asset groups to platform
// subpackages loaded through Host.
type SubpackageOptions struct {
	// Host loads and pre-downloads named subpackages. When nil (on targets
	// without subpackages), all subpackage mappings collapse to the main
	// package: LoadGroup loads assets directly and Prefetch is a no-op.
	Host SubpackageHost
	// Subpackages maps each subpackage name to the asset groups it ships,
	// matching game.yaml's export.presets[].delivery.subpackages.
	Subpackages map[string][]string
	// ProgressWeight is the share of a group's progress bar in (0, 1)
	// reserved for loading its subpackage before its individual assets load.
	// When <= 0 or >= 1, DefaultSubpackageProgressWeight (0.5) is used.
	ProgressWeight float64
}

// WithSubpackages configures Manager to load named subpackages through
// opts.Host before loading any asset group assigned to them, folding
// subpackage download progress into Group.Progress, and to forward
// Manager.Prefetch to opts.Host.PreDownloadSubpackage.
//
// When opts.Host is nil, the mapping collapses to the main package so one
// project serves web, native, and mini-program presets unchanged.
func WithSubpackages(opts SubpackageOptions) Option {
	return func(m *Manager) {
		m.subpackages = newSubpackageLoader(opts, m.ctx)
	}
}

// SubpackageForGroup returns the active subpackage name that owns group, or
// ("", false) when group ships in the main package or when no SubpackageHost
// is configured on this target.
func (m *Manager) SubpackageForGroup(group string) (string, bool) {
	if m == nil || m.subpackages == nil || m.subpackages.host == nil || m.subpackages.initErr != nil {
		return "", false
	}
	name, ok := m.subpackages.groupToPkg[group]
	return name, ok
}

// Prefetch asks the configured SubpackageHost to pre-download the subpackage
// containing group in the background (for example wx.preDownloadSubpackage).
// It returns immediately without blocking the engine goroutine and is a no-op
// when group is in the main package, when the subpackage is already loaded or
// being pre-downloaded, or on targets without a SubpackageHost.
func (m *Manager) Prefetch(group string) {
	if m == nil || m.isDisposed() || m.subpackages == nil {
		return
	}
	m.subpackages.prefetch(group)
}

func (m *Manager) needsSubpackageLoad(group string) (string, bool) {
	if m == nil || m.subpackages == nil || m.subpackages.host == nil || m.subpackages.initErr != nil {
		return "", false
	}
	return m.subpackages.needsLoad(group)
}

type subpackageLoader struct {
	parentCtx  context.Context
	host       SubpackageHost
	weight     float64
	groupToPkg map[string]string
	initErr    error

	mu          sync.Mutex
	loaded      map[string]bool
	inFlight    map[string]*subpackageCall
	prefetching map[string]bool
}

type subpackageCall struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	err     error

	progressMu   sync.Mutex
	lastProgress float64
	nextID       uint64
	listeners    map[uint64]func(float64)
}

func newSubpackageLoader(opts SubpackageOptions, parentCtx context.Context) *subpackageLoader {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	weight := opts.ProgressWeight
	if !(weight > 0 && weight < 1) {
		weight = DefaultSubpackageProgressWeight
	}
	l := &subpackageLoader{
		parentCtx:   parentCtx,
		host:        opts.Host,
		weight:      weight,
		groupToPkg:  map[string]string{},
		loaded:      map[string]bool{},
		inFlight:    map[string]*subpackageCall{},
		prefetching: map[string]bool{},
	}
	for _, pkgName := range slices.Sorted(maps.Keys(opts.Subpackages)) {
		if strings.TrimSpace(pkgName) == "" || pkgName == "main" {
			l.initErr = fmt.Errorf("assets: subpackage name %q is empty or reserved", pkgName)
			return l
		}
		for _, g := range opts.Subpackages[pkgName] {
			if strings.TrimSpace(g) == "" {
				l.initErr = fmt.Errorf("assets: empty group name in subpackage %q", pkgName)
				return l
			}
			if prior, dup := l.groupToPkg[g]; dup {
				l.initErr = fmt.Errorf("assets: group %q appears in both subpackage %q and subpackage %q", g, prior, pkgName)
				return l
			}
			l.groupToPkg[g] = pkgName
		}
	}
	return l
}

func (l *subpackageLoader) needsLoad(group string) (string, bool) {
	pkgName, ok := l.groupToPkg[group]
	if !ok {
		return "", false
	}
	l.mu.Lock()
	already := l.loaded[pkgName]
	l.mu.Unlock()
	if already {
		return "", false
	}
	return pkgName, true
}

func (l *subpackageLoader) ensure(ctx context.Context, pkgName string, onProgress func(float64)) error {
	if l == nil || l.host == nil {
		return nil
	}
	if l.initErr != nil {
		return l.initErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	l.mu.Lock()
	if l.loaded[pkgName] {
		l.mu.Unlock()
		return nil
	}
	call, exists := l.inFlight[pkgName]
	if !exists {
		callCtx, cancel := context.WithCancel(l.parentCtx)
		call = &subpackageCall{
			done:      make(chan struct{}),
			cancel:    cancel,
			listeners: map[uint64]func(float64){},
		}
		l.inFlight[pkgName] = call
		go l.runLoad(callCtx, pkgName, call)
	}
	call.waiters++
	var listenerID uint64
	var initialProgress float64
	if onProgress != nil {
		call.progressMu.Lock()
		call.nextID++
		listenerID = call.nextID
		call.listeners[listenerID] = onProgress
		initialProgress = call.lastProgress
		call.progressMu.Unlock()
	}
	l.mu.Unlock()

	if onProgress != nil && initialProgress > 0 {
		onProgress(initialProgress)
	}

	unregister := func() {
		if listenerID == 0 {
			return
		}
		call.progressMu.Lock()
		delete(call.listeners, listenerID)
		call.progressMu.Unlock()
	}

	select {
	case <-call.done:
		unregister()
		return call.err
	case <-ctx.Done():
		unregister()
		l.mu.Lock()
		call.waiters--
		if call.waiters <= 0 && l.inFlight[pkgName] == call {
			delete(l.inFlight, pkgName)
			call.cancel()
		}
		l.mu.Unlock()
		return ctx.Err()
	}
}

func (l *subpackageLoader) runLoad(ctx context.Context, pkgName string, call *subpackageCall) {
	defer call.cancel()

	report := func(p SubpackageProgress) {
		frac := p.fraction()
		call.progressMu.Lock()
		if frac <= call.lastProgress {
			call.progressMu.Unlock()
			return
		}
		call.lastProgress = frac
		cbs := make([]func(float64), 0, len(call.listeners))
		for _, cb := range call.listeners {
			cbs = append(cbs, cb)
		}
		call.progressMu.Unlock()
		for _, cb := range cbs {
			cb(frac)
		}
	}

	err := l.host.LoadSubpackage(ctx, pkgName, report)

	l.mu.Lock()
	if err == nil {
		l.loaded[pkgName] = true
	}
	call.err = err
	if l.inFlight[pkgName] == call {
		delete(l.inFlight, pkgName)
	}
	close(call.done)
	l.mu.Unlock()
}

func (l *subpackageLoader) prefetch(group string) {
	if l == nil || l.host == nil || l.initErr != nil {
		return
	}
	pkgName, ok := l.groupToPkg[group]
	if !ok {
		return
	}
	l.mu.Lock()
	if l.loaded[pkgName] || l.prefetching[pkgName] || l.inFlight[pkgName] != nil {
		l.mu.Unlock()
		return
	}
	l.prefetching[pkgName] = true
	l.mu.Unlock()

	go func() {
		_ = l.host.PreDownloadSubpackage(l.parentCtx, pkgName)
		l.mu.Lock()
		delete(l.prefetching, pkgName)
		l.mu.Unlock()
	}()
}
