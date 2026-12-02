//go:build !js

package portmap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"
	"github.com/huin/goupnp/soap"
)

const (
	upnpErrInvalidAction            = 401
	upnpErrActionFailed             = 501
	upnpErrNotImplemented           = 602
	upnpErrActionNotAuthorized      = 606
	upnpErrConflictInMappingEntry   = 718
	upnpErrSamePortValuesRequired   = 724
	upnpErrOnlyPermanentLeases      = 725
	upnpErrRemoteHostOnlyWildcard   = 726
	upnpErrExternalPortOnlyWildcard = 727
	upnpErrNoPortMapsAvailable      = 728
	upnpErrConflictWithOtherMech    = 729
)

type igdClient interface {
	location() *url.URL
	GetExternalIPAddressCtx(ctx context.Context) (string, error)
	AddPortMappingCtx(ctx context.Context, remoteHost string, extPort uint16, proto string, intPort uint16, intClient string, enabled bool, desc string, leaseDuration uint32) error
	DeletePortMappingCtx(ctx context.Context, remoteHost string, extPort uint16, proto string) error
	addAnyPortMapping(ctx context.Context, remoteHost string, extPort uint16, proto string, intPort uint16, intClient string, enabled bool, desc string, leaseDuration uint32) (uint16, bool, error)
}

type igdV2Client struct {
	*internetgateway2.WANIPConnection2
}

func (c igdV2Client) location() *url.URL { return c.Location }
func (c igdV2Client) addAnyPortMapping(ctx context.Context, remoteHost string, extPort uint16, proto string, intPort uint16, intClient string, enabled bool, desc string, leaseDuration uint32) (uint16, bool, error) {
	port, err := c.AddAnyPortMappingCtx(ctx, remoteHost, extPort, proto, intPort, intClient, enabled, desc, leaseDuration)
	return port, true, err
}

type igdV1IPClient struct {
	*internetgateway2.WANIPConnection1
}

func (c igdV1IPClient) location() *url.URL { return c.Location }
func (c igdV1IPClient) addAnyPortMapping(context.Context, string, uint16, string, uint16, string, bool, string, uint32) (uint16, bool, error) {
	return 0, false, nil
}

type igdV1PPPClient struct {
	*internetgateway2.WANPPPConnection1
}

func (c igdV1PPPClient) location() *url.URL { return c.Location }
func (c igdV1PPPClient) addAnyPortMapping(context.Context, string, uint16, string, uint16, string, bool, string, uint32) (uint16, bool, error) {
	return 0, false, nil
}

func (p *nativeProvider) openUPnP(ctx context.Context, req Request) (*managedMapping, error) {
	clients := p.discoverIGDClients(ctx)
	if len(clients) == 0 {
		return nil, ErrNoGateway
	}

	protoStr := req.Protocol.String()
	reqSecs := lifetimeSeconds(req.Lifetime)

	var (
		doubleNATErr error
		refusedErr   error
	)

	for _, client := range clients {
		if ctx.Err() != nil {
			break
		}

		extIP, err := upnpExternalIP(ctx, client)
		if err != nil {
			if errors.Is(err, ErrDoubleNAT) {
				if doubleNATErr == nil {
					doubleNATErr = err
				}
				continue
			}
			if errors.Is(err, ErrRefused) && refusedErr == nil {
				refusedErr = err
			}
			continue
		}

		localIP, err := p.localAddrForURL(ctx, client.location())
		if err != nil {
			continue
		}

		extPort, grantedSecs, err := upnpAddMapping(ctx, client, req, protoStr, localIP.String(), reqSecs)
		if err != nil {
			if errors.Is(err, ErrRefused) && refusedErr == nil {
				refusedErr = err
			}
			continue
		}
		if extPort == 0 {
			continue
		}

		curExt := netip.AddrPortFrom(extIP, extPort)
		var stateMu sync.Mutex

		renewFn := func(rctx context.Context) (renewResult, error) {
			newIP, err := upnpExternalIP(rctx, client)
			if err != nil {
				return renewResult{}, err
			}
			stateMu.Lock()
			port := curExt.Port()
			lease := grantedSecs
			stateMu.Unlock()

			if err := client.AddPortMappingCtx(rctx, "", port, protoStr, req.InternalPort, localIP.String(), true, req.Description, lease); err != nil {
				return renewResult{}, classifyUPnPError(err)
			}
			nextExt := netip.AddrPortFrom(newIP, port)
			stateMu.Lock()
			curExt = nextExt
			stateMu.Unlock()
			return renewResult{
				external: nextExt,
				lifetime: time.Duration(lease) * time.Second,
			}, nil
		}

		closeFn := func(cctx context.Context) error {
			stateMu.Lock()
			port := curExt.Port()
			stateMu.Unlock()
			return client.DeletePortMappingCtx(cctx, "", port, protoStr)
		}

		return newManagedMapping(
			req.Protocol,
			req.InternalPort,
			curExt,
			time.Duration(grantedSecs)*time.Second,
			p.cfg.renewIntervalOverride,
			p.cfg.closeTimeout,
			renewFn,
			closeFn,
		), nil
	}

	if doubleNATErr != nil {
		return nil, doubleNATErr
	}
	if refusedErr != nil {
		return nil, refusedErr
	}
	return nil, ErrNoGateway
}

func (p *nativeProvider) discoverIGDClients(ctx context.Context) []igdClient {
	if len(p.cfg.igdURLs) > 0 {
		var v2, v1ip, v1ppp []igdClient
		for _, u := range p.cfg.igdURLs {
			if u == nil {
				continue
			}
			if cs, err := internetgateway2.NewWANIPConnection2ClientsByURLCtx(ctx, u); err == nil {
				for _, c := range cs {
					v2 = append(v2, igdV2Client{c})
				}
			}
			if cs, err := internetgateway2.NewWANIPConnection1ClientsByURLCtx(ctx, u); err == nil {
				for _, c := range cs {
					v1ip = append(v1ip, igdV1IPClient{c})
				}
			}
			if cs, err := internetgateway2.NewWANPPPConnection1ClientsByURLCtx(ctx, u); err == nil {
				for _, c := range cs {
					v1ppp = append(v1ppp, igdV1PPPClient{c})
				}
			}
		}
		out := make([]igdClient, 0, len(v2)+len(v1ip)+len(v1ppp))
		out = append(out, v2...)
		out = append(out, v1ip...)
		out = append(out, v1ppp...)
		return out
	}

	// Run SSDP discovery for IGD v2, IGD v1 IP, and IGD v1 PPP concurrently,
	// then return clients in v2 -> v1 IP -> v1 PPP priority order.
	var (
		wg    sync.WaitGroup
		v2    []igdClient
		v1ip  []igdClient
		v1ppp []igdClient
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		if cs, _, err := internetgateway2.NewWANIPConnection2ClientsCtx(ctx); err == nil {
			for _, c := range cs {
				v2 = append(v2, igdV2Client{c})
			}
		}
	}()
	go func() {
		defer wg.Done()
		if cs, _, err := internetgateway2.NewWANIPConnection1ClientsCtx(ctx); err == nil {
			for _, c := range cs {
				v1ip = append(v1ip, igdV1IPClient{c})
			}
		}
	}()
	go func() {
		defer wg.Done()
		if cs, _, err := internetgateway2.NewWANPPPConnection1ClientsCtx(ctx); err == nil {
			for _, c := range cs {
				v1ppp = append(v1ppp, igdV1PPPClient{c})
			}
		}
	}()
	wg.Wait()

	out := make([]igdClient, 0, len(v2)+len(v1ip)+len(v1ppp))
	out = append(out, v2...)
	out = append(out, v1ip...)
	out = append(out, v1ppp...)
	return out
}

func (p *nativeProvider) localAddrForURL(ctx context.Context, loc *url.URL) (netip.Addr, error) {
	if loc == nil {
		return netip.Addr{}, ErrNoGateway
	}
	host := loc.Hostname()
	if host == "" {
		return netip.Addr{}, ErrNoGateway
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return p.cfg.localAddr(addr)
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil || len(ips) == 0 {
		return netip.Addr{}, ErrNoGateway
	}
	return p.cfg.localAddr(ips[0])
}

func upnpExternalIP(ctx context.Context, client igdClient) (netip.Addr, error) {
	ipStr, err := client.GetExternalIPAddressCtx(ctx)
	if err != nil {
		return netip.Addr{}, classifyUPnPError(err)
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil || !addr.IsValid() || addr.IsUnspecified() {
		return netip.Addr{}, ErrNoGateway
	}
	addr = addr.Unmap()
	if !isPublicExternalAddr(addr) {
		return netip.Addr{}, fmt.Errorf("%w: upnp external address %s", ErrDoubleNAT, addr)
	}
	return addr, nil
}

func upnpAddMapping(ctx context.Context, client igdClient, req Request, protoStr, internalClient string, leaseSecs uint32) (uint16, uint32, error) {
	wantPort := req.ExternalPort
	if wantPort == 0 {
		wantPort = req.InternalPort
		if port, supported, err := client.addAnyPortMapping(ctx, "", wantPort, protoStr, req.InternalPort, internalClient, true, req.Description, leaseSecs); supported {
			switch {
			case err == nil && port != 0:
				return port, leaseSecs, nil
			case err == nil:
				// Gateway reported port 0 from AddAnyPortMapping; fall through to AddPortMapping.
			case isUPnPErrorCode(err, upnpErrOnlyPermanentLeases):
				retryPort, _, retryErr := client.addAnyPortMapping(ctx, "", wantPort, protoStr, req.InternalPort, internalClient, true, req.Description, 0)
				if retryErr == nil && retryPort != 0 {
					return retryPort, 0, nil
				}
				if retryErr != nil {
					return 0, 0, classifyUPnPError(retryErr)
				}
				return 0, 0, ErrRefused
			case isUPnPErrorCode(err, upnpErrInvalidAction) || isUPnPErrorCode(err, upnpErrNotImplemented):
				// Device does not implement AddAnyPortMapping; fall through to AddPortMapping.
			default:
				return 0, 0, classifyUPnPError(err)
			}
		}
	}

	err := client.AddPortMappingCtx(ctx, "", wantPort, protoStr, req.InternalPort, internalClient, true, req.Description, leaseSecs)
	if err == nil {
		return wantPort, leaseSecs, nil
	}
	if isUPnPErrorCode(err, upnpErrOnlyPermanentLeases) {
		if retryErr := client.AddPortMappingCtx(ctx, "", wantPort, protoStr, req.InternalPort, internalClient, true, req.Description, 0); retryErr == nil {
			return wantPort, 0, nil
		} else {
			return 0, 0, classifyUPnPError(retryErr)
		}
	}
	return 0, 0, classifyUPnPError(err)
}

func isUPnPErrorCode(err error, code int) bool {
	var fault *soap.SOAPFaultError
	if errors.As(err, &fault) {
		return fault.Detail.UPnPError.Errorcode == code
	}
	return false
}

func classifyUPnPError(err error) error {
	if err == nil {
		return nil
	}
	var fault *soap.SOAPFaultError
	if errors.As(err, &fault) {
		code := fault.Detail.UPnPError.Errorcode
		desc := strings.TrimSpace(fault.Detail.UPnPError.ErrorDescription)
		switch code {
		case upnpErrActionFailed,
			upnpErrActionNotAuthorized,
			upnpErrConflictInMappingEntry,
			upnpErrSamePortValuesRequired,
			upnpErrOnlyPermanentLeases,
			upnpErrRemoteHostOnlyWildcard,
			upnpErrExternalPortOnlyWildcard,
			upnpErrNoPortMapsAvailable,
			upnpErrConflictWithOtherMech:
			if desc != "" {
				return fmt.Errorf("%w: upnp soap error %d (%s)", ErrRefused, code, desc)
			}
			return fmt.Errorf("%w: upnp soap error %d", ErrRefused, code)
		}
	}
	return err
}
