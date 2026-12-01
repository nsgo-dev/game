// Package portmap is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package portmap defines the gateway port-mapping contract used by player-hosted servers. Native protocol providers implement Provider, installed with SetProvider, without coupling games to UPnP, NAT-PMP or PCP wire details.
package portmap

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"
)

// Protocol is the transport protocol of a mapped port.
type Protocol uint8

const (
	// UDP maps a UDP port.
	UDP Protocol = iota
	// TCP maps a TCP port.
	TCP
)

var (
	// ErrUnsupported reports that no provider is installed for this target.
	ErrUnsupported = errors.New("portmap: unsupported on this target")
	// ErrNoGateway reports that no gateway answered the provider's protocol.
	ErrNoGateway = errors.New("portmap: no gateway found")
	// ErrRefused reports that the gateway answered but refused the mapping.
	ErrRefused = errors.New("portmap: gateway refused mapping")
	// ErrDoubleNAT reports that the gateway's external address is itself private, so a mapping would not be reachable from the internet.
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

// Provider opens mappings with one gateway protocol, such as UPnP, NAT-PMP or PCP.
type Provider interface {
	Open(context.Context, Request) (Mapping, error)
}

var (
	providerMu      sync.RWMutex
	defaultProvider Provider = unsupportedProvider{}
)

// SetProvider makes p the provider Open uses on this target; nil restores the default, which returns ErrUnsupported. It is safe to call while other goroutines call Open.
func SetProvider(p Provider) {
	if p == nil {
		p = unsupportedProvider{}
	}
	providerMu.Lock()
	defaultProvider = p
	providerMu.Unlock()
}

// Open validates req and asks the provider set with SetProvider to map it. Without a provider it returns ErrUnsupported.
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

type unsupportedProvider struct{}

func (unsupportedProvider) Open(context.Context, Request) (Mapping, error) {
	return nil, ErrUnsupported
}
