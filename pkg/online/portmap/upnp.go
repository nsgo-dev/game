//go:build !js

package portmap

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/huin/goupnp"
	"github.com/huin/goupnp/dcps/internetgateway2"
	"github.com/huin/goupnp/httpu"
	"github.com/huin/goupnp/soap"
	"github.com/huin/goupnp/ssdp"
)

const (
	maxUPnPResponseBytes = 1 << 20 // 1 MiB cap for device description XML and SOAP responses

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

var (
	errUPnPResponseTooLarge = errors.New("portmap: upnp response exceeded size limit")
	errUPnPUnsafeURL        = errors.New("portmap: unsafe upnp url")
	prefixAWSIMDSv6         = netip.MustParseAddr("fd00:ec2::254")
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
	allowLoopback := len(p.cfg.igdURLs) > 0
	httpClient := newUPnPHTTPClient(allowLoopback)

	var locs []*url.URL
	if len(p.cfg.igdURLs) > 0 {
		locs = p.cfg.igdURLs
	} else {
		locs = ssdpDiscoverLocations(ctx)
	}
	if len(locs) == 0 {
		return nil
	}

	var v2, v1ip, v1ppp []igdClient
	for _, loc := range locs {
		if ctx.Err() != nil {
			break
		}
		if loc == nil || validateIGDURL(loc, allowLoopback) != nil {
			continue
		}
		root, err := fetchIGDRootDevice(ctx, httpClient, loc, allowLoopback)
		if err != nil {
			continue
		}
		c2, c1ip, c1ppp := clientsFromRootDevice(root, loc, httpClient, allowLoopback)
		v2 = append(v2, c2...)
		v1ip = append(v1ip, c1ip...)
		v1ppp = append(v1ppp, c1ppp...)
	}

	out := make([]igdClient, 0, len(v2)+len(v1ip)+len(v1ppp))
	out = append(out, v2...)
	out = append(out, v1ip...)
	out = append(out, v1ppp...)
	return out
}

func isAllowedUPnPHost(addr netip.Addr, allowLoopback bool) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if addr.IsUnspecified() || addr.IsMulticast() {
		return false
	}
	if addr.IsLoopback() {
		return allowLoopback
	}
	// Reject IPv4 link-local (169.254.0.0/16) and AWS IPv6 IMDS (fd00:ec2::254).
	if addr.Is4() && addr.IsLinkLocalUnicast() {
		return false
	}
	if addr.Is6() && addr.WithZone("") == prefixAWSIMDSv6 {
		return false
	}
	return addr.IsPrivate() || (addr.Is6() && addr.IsLinkLocalUnicast())
}

func validateIGDURL(u *url.URL, allowLoopback bool) error {
	if u == nil || u.Scheme != "http" || u.User != nil {
		return errUPnPUnsafeURL
	}
	host := u.Hostname()
	if host == "" {
		return errUPnPUnsafeURL
	}
	if p := u.Port(); p != "" {
		portNum, err := strconv.Atoi(p)
		if err != nil || portNum < 1 || portNum > 65535 {
			return errUPnPUnsafeURL
		}
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if !isAllowedUPnPHost(addr, allowLoopback) {
			return errUPnPUnsafeURL
		}
	}
	return nil
}

func newUPnPHTTPClient(allowLoopback bool) *http.Client {
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	base := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if ip, err := netip.ParseAddr(host); err == nil {
				if !isAllowedUPnPHost(ip, allowLoopback) {
					return nil, errUPnPUnsafeURL
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, ErrNoGateway
			}
			for _, ip := range ips {
				if !isAllowedUPnPHost(ip, allowLoopback) {
					return nil, errUPnPUnsafeURL
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].Unmap().String(), port))
		},
	}
	return &http.Client{
		Transport: &boundedRoundTripper{base: base, maxBytes: maxUPnPResponseBytes},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("portmap: upnp redirects not allowed")
		},
	}
}

type boundedRoundTripper struct {
	base     http.RoundTripper
	maxBytes int64
}

func (rt *boundedRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := rt.base.RoundTrip(req)
	if err != nil || resp == nil || resp.Body == nil {
		return resp, err
	}
	resp.Body = &boundedReadCloser{rc: resp.Body, remaining: rt.maxBytes}
	return resp, nil
}

type boundedReadCloser struct {
	rc        io.ReadCloser
	remaining int64
}

func (b *boundedReadCloser) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		var probe [1]byte
		n, err := b.rc.Read(probe[:])
		if n > 0 {
			return 0, errUPnPResponseTooLarge
		}
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.rc.Read(p)
	b.remaining -= int64(n)
	return n, err
}

func (b *boundedReadCloser) Close() error {
	return b.rc.Close()
}

func fetchIGDRootDevice(ctx context.Context, httpClient *http.Client, loc *url.URL, allowLoopback bool) (*goupnp.RootDevice, error) {
	if err := validateIGDURL(loc, allowLoopback); err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, loc.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("portmap: upnp description status %s", resp.Status)
	}

	root := new(goupnp.RootDevice)
	dec := xml.NewDecoder(resp.Body)
	dec.DefaultSpace = goupnp.DeviceXMLNamespace
	if err := dec.Decode(root); err != nil {
		return nil, err
	}

	urlBase := loc
	if root.URLBaseStr != "" {
		parsedBase, err := url.Parse(strings.TrimSpace(root.URLBaseStr))
		if err != nil {
			return nil, err
		}
		resolvedBase := loc.ResolveReference(parsedBase)
		if err := validateIGDURL(resolvedBase, allowLoopback); err != nil {
			return nil, err
		}
		if !strings.EqualFold(resolvedBase.Hostname(), loc.Hostname()) {
			return nil, errUPnPUnsafeURL
		}
		urlBase = resolvedBase
	}
	root.SetURLBase(urlBase)
	return root, nil
}

func clientsFromRootDevice(root *goupnp.RootDevice, loc *url.URL, httpClient *http.Client, allowLoopback bool) (v2, v1ip, v1ppp []igdClient) {
	validEndpoint := func(sc *soap.SOAPClient) bool {
		if sc == nil {
			return false
		}
		if validateIGDURL(&sc.EndpointURL, allowLoopback) != nil {
			return false
		}
		if !strings.EqualFold(sc.EndpointURL.Hostname(), loc.Hostname()) {
			return false
		}
		sc.HTTPClient = *httpClient
		return true
	}

	if cs, err := internetgateway2.NewWANIPConnection2ClientsFromRootDevice(root, loc); err == nil {
		for _, c := range cs {
			if validEndpoint(c.SOAPClient) {
				v2 = append(v2, igdV2Client{c})
			}
		}
	}
	if cs, err := internetgateway2.NewWANIPConnection1ClientsFromRootDevice(root, loc); err == nil {
		for _, c := range cs {
			if validEndpoint(c.SOAPClient) {
				v1ip = append(v1ip, igdV1IPClient{c})
			}
		}
	}
	if cs, err := internetgateway2.NewWANPPPConnection1ClientsFromRootDevice(root, loc); err == nil {
		for _, c := range cs {
			if validEndpoint(c.SOAPClient) {
				v1ppp = append(v1ppp, igdV1PPPClient{c})
			}
		}
	}
	return v2, v1ip, v1ppp
}

type resilientHTTPUClient struct {
	inner httpu.ClientInterface
}

func (r resilientHTTPUClient) Do(req *http.Request, timeout time.Duration, numSends int) ([]*http.Response, error) {
	resps, err := r.inner.Do(req, timeout, numSends)
	if err != nil {
		return nil, nil
	}
	return resps, nil
}

func openSSDPDelegates() ([]httpu.ClientInterface, func()) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, func() {}
	}
	var delegates []httpu.ClientInterface
	var closers []io.Closer
	for _, iface := range ifaces {
		if iface.Flags&net.FlagMulticast == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil {
				continue
			}
			hc, err := httpu.NewHTTPUClientAddr(ipNet.IP.String())
			if err != nil {
				continue
			}
			closers = append(closers, hc)
			delegates = append(delegates, resilientHTTPUClient{inner: hc})
		}
	}
	cleanup := func() {
		for _, c := range closers {
			_ = c.Close()
		}
	}
	return delegates, cleanup
}

func ssdpDiscoverLocations(ctx context.Context) []*url.URL {
	mxSeconds := 1
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) >= 3*time.Second {
		mxSeconds = 2
	}

	targets := []string{
		internetgateway2.URN_WANIPConnection_2,
		internetgateway2.URN_WANIPConnection_1,
		internetgateway2.URN_WANPPPConnection_1,
	}
	results := make([][]*http.Response, len(targets))
	var wg sync.WaitGroup
	wg.Add(len(targets))
	for i, target := range targets {
		go func(idx int, st string) {
			defer wg.Done()
			delegates, cleanup := openSSDPDelegates()
			defer cleanup()
			if len(delegates) == 0 {
				return
			}
			mc := httpu.NewMultiClient(delegates)
			resps, err := ssdp.SSDPRawSearchCtx(ctx, mc, st, mxSeconds, 2)
			if err == nil {
				results[idx] = resps
			}
		}(i, target)
	}
	wg.Wait()

	seen := make(map[string]struct{})
	var locs []*url.URL
	for _, resps := range results {
		for _, resp := range resps {
			loc, err := resp.Location()
			if err != nil || validateIGDURL(loc, false) != nil {
				continue
			}
			key := loc.String()
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			locs = append(locs, loc)
		}
	}
	return locs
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
