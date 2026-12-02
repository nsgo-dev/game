//go:build darwin || freebsd || openbsd || netbsd

package portmap

import (
	"context"
	"net/netip"
	"syscall"

	"golang.org/x/net/route"
)

func discoverDefaultGateway(ctx context.Context) (netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return netip.Addr{}, err
	}
	rib, err := route.FetchRIB(syscall.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return netip.Addr{}, ErrNoGateway
	}
	msgs, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return netip.Addr{}, ErrNoGateway
	}
	for _, msg := range msgs {
		rm, ok := msg.(*route.RouteMessage)
		if !ok {
			continue
		}
		if rm.Flags&(syscall.RTF_UP|syscall.RTF_GATEWAY) != (syscall.RTF_UP | syscall.RTF_GATEWAY) {
			continue
		}
		if rm.Flags&(syscall.RTF_HOST|syscall.RTF_REJECT|syscall.RTF_BLACKHOLE) != 0 {
			continue
		}
		if len(rm.Addrs) < 2 {
			continue
		}
		dst, ok := rm.Addrs[0].(*route.Inet4Addr)
		if !ok || dst.IP != [4]byte{} {
			continue
		}
		// Ensure it is a /0 default route rather than a /32 host route for 0.0.0.0.
		if len(rm.Addrs) > 2 && rm.Addrs[2] != nil {
			if mask, ok := rm.Addrs[2].(*route.Inet4Addr); ok && mask.IP != [4]byte{} {
				continue
			}
		}
		gw, ok := rm.Addrs[1].(*route.Inet4Addr)
		if !ok {
			continue
		}
		addr := netip.AddrFrom4(gw.IP)
		if addr.IsValid() && !addr.IsUnspecified() && !addr.IsLoopback() {
			return addr, nil
		}
	}
	return netip.Addr{}, ErrNoGateway
}
