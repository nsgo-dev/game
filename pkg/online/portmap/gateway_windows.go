//go:build windows

package portmap

import (
	"context"
	"net/netip"
	"syscall"
	"unsafe"
)

var (
	iphlpapiDLL       = syscall.NewLazyDLL("iphlpapi.dll")
	procGetIpFwdTable = iphlpapiDLL.NewProc("GetIpForwardTable")
)

const windowsErrorInsufficientBuffer = 122

func discoverDefaultGateway(ctx context.Context) (netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return netip.Addr{}, err
	}
	if err := procGetIpFwdTable.Find(); err != nil {
		return netip.Addr{}, ErrNoGateway
	}
	var size uint32
	r1, _, _ := procGetIpFwdTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if r1 != windowsErrorInsufficientBuffer || size < 4 {
		return netip.Addr{}, ErrNoGateway
	}
	// Retry briefly in case the routing table grows between sizing and read.
	for range 3 {
		if err := ctx.Err(); err != nil {
			return netip.Addr{}, err
		}
		buf := make([]byte, size)
		r1, _, _ = procGetIpFwdTable.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&size)),
			0,
		)
		if r1 == windowsErrorInsufficientBuffer && size >= 4 {
			continue
		}
		if r1 != 0 || size < 4 || uint64(size) > uint64(len(buf)) {
			return netip.Addr{}, ErrNoGateway
		}
		return parseWindowsIPForwardTable(buf[:size])
	}
	return netip.Addr{}, ErrNoGateway
}
