//go:build windows

package portmap

import (
	"context"
	"encoding/binary"
	"math"
	"net/netip"
	"syscall"
	"unsafe"
)

var (
	iphlpapiDLL       = syscall.NewLazyDLL("iphlpapi.dll")
	procGetIpFwdTable = iphlpapiDLL.NewProc("GetIpForwardTable")
)

const (
	windowsErrorInsufficientBuffer = 122
	mibIPForwardRowSize            = 56 // sizeof(MIB_IPFORWARDROW): 14 x uint32
)

func discoverDefaultGateway(ctx context.Context) (netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return netip.Addr{}, err
	}
	var size uint32
	r1, _, _ := procGetIpFwdTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if r1 != windowsErrorInsufficientBuffer || size < 4 {
		return netip.Addr{}, ErrNoGateway
	}
	buf := make([]byte, size)
	r1, _, _ = procGetIpFwdTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if r1 != 0 || int(size) < 4 {
		return netip.Addr{}, ErrNoGateway
	}
	return parseWindowsIPForwardTable(buf[:size])
}

func parseWindowsIPForwardTable(buf []byte) (netip.Addr, error) {
	if len(buf) < 4 {
		return netip.Addr{}, ErrNoGateway
	}
	numEntries := int(binary.LittleEndian.Uint32(buf[0:4]))
	var (
		bestAddr   netip.Addr
		bestMetric = uint32(math.MaxUint32)
		found      bool
	)
	for i := range numEntries {
		off := 4 + i*mibIPForwardRowSize
		if off+mibIPForwardRowSize > len(buf) {
			break
		}
		row := buf[off : off+mibIPForwardRowSize]
		dest := binary.LittleEndian.Uint32(row[0:4])
		mask := binary.LittleEndian.Uint32(row[4:8])
		if dest != 0 || mask != 0 {
			continue
		}
		// dwForwardNextHop is at offset 12 (4 bytes in network byte order).
		gw := netip.AddrFrom4([4]byte{row[12], row[13], row[14], row[15]})
		if gw.IsUnspecified() || gw.IsLoopback() {
			continue
		}
		// dwForwardMetric1 is at offset 36.
		metric := binary.LittleEndian.Uint32(row[36:40])
		if !found || metric < bestMetric {
			bestAddr = gw
			bestMetric = metric
			found = true
		}
	}
	if !found {
		return netip.Addr{}, ErrNoGateway
	}
	return bestAddr, nil
}
