//go:build !js && !linux && !darwin && !freebsd && !openbsd && !netbsd && !windows

package portmap

import (
	"context"
	"net/netip"
)

func discoverDefaultGateway(context.Context) (netip.Addr, error) {
	return netip.Addr{}, ErrNoGateway
}
