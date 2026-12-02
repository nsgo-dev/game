// Package portmap is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package portmap opens and renews router port mappings for player-hosted servers.
// On native targets, the default provider tries PCP (RFC 6887), NAT-PMP (RFC 6886), and UPnP IGD v2/v1 in order, checks that the gateway's external address is publicly routable (reporting ErrDoubleNAT for private or CGNAT addresses), renews the mapping in the background until Close, and removes it on Close or CloseAll.
// On web targets (js), the default provider returns ErrUnsupported. Callers can override the provider with SetProvider for tests or custom gateways.
package portmap

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"time"
)

// DefaultTimeout is the overall discovery and mapping timeout applied by the default native provider when the caller's context has no deadline.
const DefaultTimeout = 5 * time.Second

// Protocol is the transport protocol of a mapped port.
type Protocol uint8

const (
	// UDP maps a UDP port.
	UDP Protocol = iota
	// TCP maps a TCP port.
	TCP
)

// String returns "UDP" or "TCP" for valid protocols.
func (p Protocol) String() string {
	switch p {
	case UDP:
		return "UDP"
	case TCP:
		return "TCP"
	default:
		return fmt.Sprintf("Protocol(%d)", p)
	}
}

var (
	// ErrUnsupported reports that port mapping is unsupported on this target.
	ErrUnsupported = errors.New("portmap: unsupported on this target")
	// ErrNoGateway reports that no gateway answered any supported protocol.
	ErrNoGateway = errors.New("portmap: no gateway found")
	// ErrRefused reports that the gateway answered but refused the mapping.
	ErrRefused = errors.New("portmap: gateway refused mapping")
	// ErrDoubleNAT reports that the gateway's external address is private or carrier-grade NAT, so a mapping would not be reachable from the internet.
	ErrDoubleNAT = errors.New("portmap: gateway external address is private")
)

// Request asks the gateway to forward ExternalPort (0 lets the gateway choose) to InternalPort on this host for Protocol, for Lifetime, under a description the router shows.
type Request struct {
	Protocol     Protocol
	InternalPort uint16
	ExternalPort uint16
	Description  string
	Lifetime     time.Duration
}

// Validate reports an error unless the internal port is non-zero, the protocol is UDP or TCP and the lifetime is positive.
func (r Request) Validate() error {
	if r.InternalPort == 0 {
		return errors.New("portmap: internal port must be non-zero")
	}
	if r.Protocol != UDP && r.Protocol != TCP {
		return errors.New("portmap: unknown protocol")
	}
	if r.Lifetime <= 0 {
		return errors.New("portmap: lifetime must be positive")
	}
	return nil
}

// Mapping is a port the gateway forwards: its public address, protocol and internal port. Renew extends it by its lifetime and Close removes it.
type Mapping interface {
	External() netip.AddrPort
	Protocol() Protocol
	InternalPort() uint16
	Renew(context.Context) error
	Close() error
}

// Provider opens mappings with one or more gateway protocols, such as PCP, NAT-PMP or UPnP IGD.
type Provider interface {
	Open(context.Context, Request) (Mapping, error)
}

var (
	providerMu      sync.RWMutex
	defaultProvider Provider = defaultTargetProvider()
)

// SetProvider makes p the provider Open uses on this target; nil restores the target's default provider (native PCP/NAT-PMP/UPnP on non-js targets, ErrUnsupported on js). It is safe to call while other goroutines call Open.
func SetProvider(p Provider) {
	if p == nil {
		p = defaultTargetProvider()
	}
	providerMu.Lock()
	defaultProvider = p
	providerMu.Unlock()
}

// Open validates req and asks the active provider to map it. On native targets the default provider tries PCP, NAT-PMP, and UPnP IGD v2/v1 and renews the mapping in the background until Close; on js it returns ErrUnsupported.
func Open(ctx context.Context, req Request) (Mapping, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	providerMu.RLock()
	p := defaultProvider
	providerMu.RUnlock()
	return p.Open(ctx, req)
}

// CloseAll removes every active mapping opened by the built-in native provider in this process. Call it from a graceful shutdown hook; on js it is a no-op.
func CloseAll() error {
	return closeAllActive()
}

type unsupportedProvider struct{}

func (unsupportedProvider) Open(context.Context, Request) (Mapping, error) {
	return nil, ErrUnsupported
}

var (
	prefixCGNAT      = netip.MustParsePrefix("100.64.0.0/10") // RFC 6598 Shared Address Space (CGNAT)
	prefixThisNet    = netip.MustParsePrefix("0.0.0.0/8")     // RFC 1122 "This network"
	prefixIETFProto  = netip.MustParsePrefix("192.0.0.0/24")  // RFC 6890 IETF Protocol Assignments (incl. DS-Lite)
	prefixBenchmark  = netip.MustParsePrefix("198.18.0.0/15") // RFC 2544 Benchmarking
	prefixReservedV4 = netip.MustParsePrefix("240.0.0.0/4")   // RFC 1112 Reserved / Limited Broadcast
)

// isPublicExternalAddr reports whether addr is a globally routable external address suitable for inbound internet connections. Private (RFC 1918 / ULA), carrier-grade NAT (100.64.0.0/10), loopback, link-local, multicast, unspecified, and reserved addresses return false.
func isPublicExternalAddr(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	if addr.Is4() {
		if prefixCGNAT.Contains(addr) ||
			prefixThisNet.Contains(addr) ||
			prefixIETFProto.Contains(addr) ||
			prefixBenchmark.Contains(addr) ||
			prefixReservedV4.Contains(addr) {
			return false
		}
	}
	return true
}
