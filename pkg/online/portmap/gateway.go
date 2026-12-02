//go:build !js

package portmap

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// localAddrFor returns the local IP address the OS selects to reach target.
// Dialing UDP does not transmit packets on the wire.
func localAddrFor(target netip.Addr) (netip.Addr, error) {
	if !target.IsValid() {
		return netip.Addr{}, ErrNoGateway
	}
	target = target.Unmap()
	network := "udp4"
	if target.Is6() {
		network = "udp6"
	}
	conn, err := net.DialUDP(network, nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(target, defaultPCPPort)))
	if err != nil {
		return netip.Addr{}, err
	}
	defer conn.Close()
	ua, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return netip.Addr{}, fmt.Errorf("portmap: unexpected local addr type %T", conn.LocalAddr())
	}
	addr := ua.AddrPort().Addr().Unmap()
	if !addr.IsValid() {
		return netip.Addr{}, ErrNoGateway
	}
	return addr, nil
}

// parseProcNetRoute extracts the lowest-metric default IPv4 gateway from a Linux /proc/net/route table.
// /proc/net/route encodes 32-bit IPv4 addresses in host byte order.
func parseProcNetRoute(r io.Reader, byteOrder binary.ByteOrder) (netip.Addr, error) {
	const (
		rtfUp      = 0x0001
		rtfGateway = 0x0002
	)
	sc := bufio.NewScanner(r)
	// Skip header line.
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return netip.Addr{}, err
		}
		return netip.Addr{}, ErrNoGateway
	}

	var (
		bestAddr   netip.Addr
		bestMetric = uint64(math.MaxUint64)
		found      bool
	)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		// Iface Destination Gateway Flags RefCnt Use Metric Mask MTU Window IRTT
		if len(fields) < 8 {
			continue
		}
		if fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		if err != nil || flags&(rtfUp|rtfGateway) != (rtfUp|rtfGateway) {
			continue
		}
		metric, err := strconv.ParseUint(fields[6], 10, 64)
		if err != nil {
			continue
		}
		gw, ok := parseHexIPv4(fields[2], byteOrder)
		if !ok || gw.IsUnspecified() || gw.IsLoopback() {
			continue
		}
		if !found || metric < bestMetric {
			bestAddr = gw
			bestMetric = metric
			found = true
		}
	}
	if err := sc.Err(); err != nil {
		return netip.Addr{}, err
	}
	if !found {
		return netip.Addr{}, ErrNoGateway
	}
	return bestAddr, nil
}

func parseHexIPv4(s string, byteOrder binary.ByteOrder) (netip.Addr, bool) {
	if len(s) != 8 {
		return netip.Addr{}, false
	}
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) != 4 {
		return netip.Addr{}, false
	}
	// /proc/net/route prints the 32-bit in_addr as %08X in host byte order.
	// Parsing the hex string as a big-endian uint32 recovers that host uint32 value,
	// and writing it with host byte order recovers the 4 network-order IPv4 bytes.
	v := binary.BigEndian.Uint32(raw)
	var ip [4]byte
	byteOrder.PutUint32(ip[:], v)
	return netip.AddrFrom4(ip), true
}
