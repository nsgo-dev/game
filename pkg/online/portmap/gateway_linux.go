//go:build linux

package portmap

import (
	"context"
	"encoding/binary"
	"net/netip"
	"os"
)

func discoverDefaultGateway(ctx context.Context) (netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return netip.Addr{}, err
	}
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return netip.Addr{}, ErrNoGateway
	}
	defer f.Close()
	return parseProcNetRoute(f, binary.NativeEndian)
}
