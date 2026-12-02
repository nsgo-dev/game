//go:build !js

package portmap

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"
)

var (
	activeMu       sync.Mutex
	activeMappings = map[*managedMapping]struct{}{}
)

func registerActive(m *managedMapping) {
	activeMu.Lock()
	activeMappings[m] = struct{}{}
	activeMu.Unlock()
}

func unregisterActive(m *managedMapping) {
	activeMu.Lock()
	delete(activeMappings, m)
	activeMu.Unlock()
}

func closeAllActive() error {
	activeMu.Lock()
	list := make([]*managedMapping, 0, len(activeMappings))
	for m := range activeMappings {
		list = append(list, m)
	}
	activeMu.Unlock()

	if len(list) == 0 {
		return nil
	}

	errs := make([]error, len(list))
	var wg sync.WaitGroup
	wg.Add(len(list))
	for i, m := range list {
		go func(idx int, mm *managedMapping) {
			defer wg.Done()
			errs[idx] = mm.Close()
		}(i, m)
	}
	wg.Wait()
	return errors.Join(errs...)
}

type renewResult struct {
	external netip.AddrPort
	lifetime time.Duration
}

type managedMapping struct {
	protocol     Protocol
	internalPort uint16

	renewFn func(context.Context) (renewResult, error)
	closeFn func(context.Context) error

	renewOverride time.Duration
	closeTimeout  time.Duration

	mu       sync.Mutex
	external netip.AddrPort
	lifetime time.Duration
	closing  bool
	closed   bool
	closeErr error

	// opMu serializes gateway RPCs (Renew and Close deletion) so Close never races with an in-flight Renew.
	opMu sync.Mutex

	bgCancel context.CancelFunc
	doneCh   chan struct{}
}

func newManagedMapping(
	protocol Protocol,
	internalPort uint16,
	external netip.AddrPort,
	lifetime time.Duration,
	renewOverride time.Duration,
	closeTimeout time.Duration,
	renewFn func(context.Context) (renewResult, error),
	closeFn func(context.Context) error,
) *managedMapping {
	if closeTimeout <= 0 {
		closeTimeout = defaultCloseTimeout
	}
	bgCtx, bgCancel := context.WithCancel(context.Background())
	m := &managedMapping{
		protocol:      protocol,
		internalPort:  internalPort,
		renewFn:       renewFn,
		closeFn:       closeFn,
		renewOverride: renewOverride,
		closeTimeout:  closeTimeout,
		external:      external,
		lifetime:      lifetime,
		bgCancel:      bgCancel,
		doneCh:        make(chan struct{}),
	}
	registerActive(m)
	go m.renewLoop(bgCtx)
	return m
}

func (m *managedMapping) External() netip.AddrPort {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.external
}

func (m *managedMapping) Protocol() Protocol {
	return m.protocol
}

func (m *managedMapping) InternalPort() uint16 {
	return m.internalPort
}

func (m *managedMapping) Renew(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	if m.closing || m.closed {
		m.mu.Unlock()
		return net.ErrClosed
	}
	m.mu.Unlock()

	return m.doRenewLocked(ctx)
}

func (m *managedMapping) doRenewLocked(ctx context.Context) error {
	if m.renewFn == nil {
		return nil
	}
	res, err := m.renewFn(ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	if res.external.IsValid() {
		m.external = res.external
	}
	if res.lifetime > 0 {
		m.lifetime = res.lifetime
	}
	m.mu.Unlock()
	return nil
}

func (m *managedMapping) Close() error {
	m.mu.Lock()
	m.closing = true
	cancel := m.bgCancel
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	<-m.doneCh

	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	if m.closed {
		err := m.closeErr
		m.mu.Unlock()
		return err
	}
	m.closed = true
	m.mu.Unlock()

	unregisterActive(m)

	var err error
	if m.closeFn != nil {
		ctx, cancelClose := context.WithTimeout(context.Background(), m.closeTimeout)
		err = m.closeFn(ctx)
		cancelClose()
	}

	m.mu.Lock()
	m.closeErr = err
	m.mu.Unlock()
	return err
}

func (m *managedMapping) nextRenewInterval() time.Duration {
	if m.renewOverride > 0 {
		return m.renewOverride
	}
	m.mu.Lock()
	lt := m.lifetime
	m.mu.Unlock()
	if lt <= 0 {
		return 0 // permanent lease (e.g. UPnP IGD v1 fallback with lease 0)
	}
	interval := lt / 2
	if interval < 10*time.Millisecond {
		interval = 10 * time.Millisecond
	}
	return interval
}

func (m *managedMapping) renewLoop(ctx context.Context) {
	defer close(m.doneCh)

	interval := m.nextRenewInterval()
	if interval <= 0 {
		<-ctx.Done()
		return
	}

	timer := time.NewTimer(interval)
	defer timer.Stop()

	var retryBackoff time.Duration
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}

		// Run one renewal attempt bounded by DefaultTimeout (and canceled immediately on Close).
		renewCtx, cancel := context.WithTimeout(ctx, DefaultTimeout)
		err := m.renewIfOpen(renewCtx)
		cancel()

		if ctx.Err() != nil {
			return
		}

		base := m.nextRenewInterval()
		if base <= 0 {
			<-ctx.Done()
			return
		}

		var wait time.Duration
		if err != nil {
			if retryBackoff <= 0 {
				retryBackoff = min(time.Second, max(10*time.Millisecond, base/4))
			} else {
				retryBackoff = min(retryBackoff*2, base)
			}
			wait = retryBackoff
		} else {
			retryBackoff = 0
			wait = base
		}
		timer.Reset(wait)
	}
}

func (m *managedMapping) renewIfOpen(ctx context.Context) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	if m.closing || m.closed {
		m.mu.Unlock()
		return net.ErrClosed
	}
	m.mu.Unlock()

	return m.doRenewLocked(ctx)
}
