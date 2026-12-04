//go:build !js

package portmap

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"time"
)

const (
	defaultPCPPort      = 5351
	defaultNATPMPPort   = 5351
	defaultCloseTimeout = 2 * time.Second
	// maxStepUDPTimeout bounds each single-hop LAN UDP protocol probe (PCP and NAT-PMP)
	// so both together consume at most 1.5s of DefaultTimeout (5s), leaving 3.5s for
	// UPnP IGD (whose SSDP search window alone takes up to 2s before HTTP/SOAP calls).
	maxStepUDPTimeout = 750 * time.Millisecond
)

func defaultTargetProvider() Provider {
	return newNativeProvider(nativeConfig{})
}

type nativeConfig struct {
	discoverGateway       func(context.Context) (netip.Addr, error)
	localAddr             func(netip.Addr) (netip.Addr, error)
	pcpPort               uint16
	natpmpPort            uint16
	igdURLs               []*url.URL
	disablePCP            bool
	disableNATPMP         bool
	disableUPnP           bool
	defaultTimeout        time.Duration
	renewIntervalOverride time.Duration
	closeTimeout          time.Duration
	// udpStepTimeout caps each PCP and NAT-PMP step; zero means maxStepUDPTimeout.
	udpStepTimeout time.Duration
}

type nativeProvider struct {
	cfg nativeConfig
}

func newNativeProvider(cfg nativeConfig) *nativeProvider {
	if cfg.discoverGateway == nil {
		cfg.discoverGateway = discoverDefaultGateway
	}
	if cfg.localAddr == nil {
		cfg.localAddr = localAddrFor
	}
	if cfg.pcpPort == 0 {
		cfg.pcpPort = defaultPCPPort
	}
	if cfg.natpmpPort == 0 {
		cfg.natpmpPort = defaultNATPMPPort
	}
	if cfg.defaultTimeout <= 0 {
		cfg.defaultTimeout = DefaultTimeout
	}
	if cfg.closeTimeout <= 0 {
		cfg.closeTimeout = defaultCloseTimeout
	}
	if cfg.udpStepTimeout <= 0 {
		cfg.udpStepTimeout = maxStepUDPTimeout
	}
	return &nativeProvider{cfg: cfg}
}

func (p *nativeProvider) Open(ctx context.Context, req Request) (Mapping, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	callerCtx := ctx
	_, callerHasDeadline := callerCtx.Deadline()
	var cancel context.CancelFunc
	if !callerHasDeadline {
		ctx, cancel = context.WithTimeout(callerCtx, p.cfg.defaultTimeout)
		defer cancel()
	}

	var refusedErr error
	recordErr := func(err error) (stop bool, final error) {
		if err == nil {
			return false, nil
		}
		if errors.Is(err, ErrDoubleNAT) {
			return true, err
		}
		if errors.Is(err, ErrRefused) && refusedErr == nil {
			refusedErr = err
		}
		return false, nil
	}

	needGateway := !p.cfg.disablePCP || !p.cfg.disableNATPMP
	var gateway netip.Addr
	var gatewayErr error
	if needGateway {
		gateway, gatewayErr = p.cfg.discoverGateway(ctx)
	}

	// 1. Try PCP (RFC 6887).
	if !p.cfg.disablePCP && gatewayErr == nil && gateway.IsValid() && ctx.Err() == nil {
		stepCtx, stepCancel := stepTimeout(ctx, remainingSteps(p.cfg, true, true), p.cfg.udpStepTimeout)
		m, err := p.openPCP(stepCtx, gateway, req)
		stepCancel()
		if err == nil {
			return m, nil
		}
		if stop, final := recordErr(err); stop {
			return nil, final
		}
	}

	// 2. Try NAT-PMP (RFC 6886).
	if !p.cfg.disableNATPMP && gatewayErr == nil && gateway.IsValid() && ctx.Err() == nil {
		stepCtx, stepCancel := stepTimeout(ctx, remainingSteps(p.cfg, false, true), p.cfg.udpStepTimeout)
		m, err := p.openNATPMP(stepCtx, gateway, req)
		stepCancel()
		if err == nil {
			return m, nil
		}
		if stop, final := recordErr(err); stop {
			return nil, final
		}
	}

	// 3. Try UPnP IGD v2 / v1.
	if !p.cfg.disableUPnP && ctx.Err() == nil {
		m, err := p.openUPnP(ctx, req)
		if err == nil {
			return m, nil
		}
		if stop, final := recordErr(err); stop {
			return nil, final
		}
	}

	if refusedErr != nil {
		return nil, refusedErr
	}
	if errors.Is(callerCtx.Err(), context.Canceled) {
		return nil, callerCtx.Err()
	}
	if errors.Is(callerCtx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("%w: %w", ErrNoGateway, context.DeadlineExceeded)
	}
	return nil, ErrNoGateway
}

func remainingSteps(cfg nativeConfig, includeNATPMP, includeUPnP bool) int {
	// Weight UPnP higher (4 units vs 1 unit per single-hop UDP probe) because
	// goupnp's SSDP search waits up to 2s before HTTP description fetch and SOAP RPCs.
	n := 1
	if includeNATPMP && !cfg.disableNATPMP {
		n++
	}
	if includeUPnP && !cfg.disableUPnP {
		n += 4
	}
	return n
}

func stepTimeout(ctx context.Context, steps int, capDuration time.Duration) (context.Context, context.CancelFunc) {
	if steps <= 1 {
		return context.WithCancel(ctx)
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return context.WithTimeout(ctx, capDuration)
	}
	rem := time.Until(deadline)
	if rem <= 0 {
		return context.WithCancel(ctx)
	}
	share := rem / time.Duration(steps)
	if capDuration > 0 && share > capDuration {
		share = capDuration
	}
	if share < 50*time.Millisecond && rem > share {
		share = min(50*time.Millisecond, rem)
	}
	return context.WithTimeout(ctx, share)
}

func lifetimeSeconds(d time.Duration) uint32 {
	if d <= 0 {
		return 0
	}
	secs := (uint64(d) + uint64(time.Second) - 1) / uint64(time.Second)
	if secs == 0 {
		secs = 1
	}
	if secs > 0xffffffff {
		secs = 0xffffffff
	}
	return uint32(secs)
}
