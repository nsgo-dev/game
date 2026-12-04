//go:build !js

package portmap

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"
)

const (
	pcpVersion      = 2
	pcpOpcodeMap    = 1
	pcpResponseFlag = 0x80
	pcpHeaderLen    = 24
	pcpMapLen       = 36
	pcpMapPacketLen = pcpHeaderLen + pcpMapLen // 60 bytes
	pcpNonceLen     = 12

	pcpResultSuccess               = 0
	pcpResultUnsuppVersion         = 1
	pcpResultNotAuthorized         = 2
	pcpResultMalformedRequest      = 3
	pcpResultUnsuppOpcode          = 4
	pcpResultUnsuppOption          = 5
	pcpResultMalformedOption       = 6
	pcpResultNetworkFailure        = 7
	pcpResultNoResources           = 8
	pcpResultUnsuppProtocol        = 9
	pcpResultUserExQuota           = 10
	pcpResultCannotProvideExternal = 11
	pcpResultAddressMismatch       = 12
	pcpResultExcessiveRemotePeers  = 13

	ianaProtoTCP = 6
	ianaProtoUDP = 17
)

var (
	pcpAnyIPv4 = [16]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 0, 0, 0, 0}
)

func (p *nativeProvider) openPCP(ctx context.Context, gateway netip.Addr, req Request) (*managedMapping, error) {
	localIP, err := p.cfg.localAddr(gateway)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoGateway, err)
	}

	var nonce [pcpNonceLen]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, fmt.Errorf("portmap: generate pcp nonce: %w", err)
	}

	gwAddr := netip.AddrPortFrom(gateway.Unmap(), p.cfg.pcpPort)
	ianaProto := pcpProtocolNumber(req.Protocol)
	reqSecs := lifetimeSeconds(req.Lifetime)

	suggestedIP := pcpAnyIPv4
	if gateway.Unmap().Is6() {
		suggestedIP = [16]byte{}
	}

	resp, err := pcpMapExchange(ctx, gwAddr, localIP, nonce, ianaProto, req.InternalPort, req.ExternalPort, suggestedIP, reqSecs)
	if err != nil {
		return nil, err
	}

	if resp.externalIP.IsUnspecified() || !resp.externalIP.IsValid() || resp.externalPort == 0 {
		return nil, ErrNoGateway
	}
	if resp.lifetime == 0 {
		return nil, ErrRefused
	}
	if !isPublicExternalAddr(resp.externalIP) {
		// Remove the useless mapping before reporting Double NAT.
		delCtx, cancel := context.WithTimeout(context.Background(), p.cfg.closeTimeout)
		_, _ = pcpMapExchange(delCtx, gwAddr, localIP, nonce, ianaProto, req.InternalPort, 0, suggestedIP, 0)
		cancel()
		return nil, fmt.Errorf("%w: pcp external address %s", ErrDoubleNAT, resp.externalIP)
	}

	var stateMu sync.Mutex
	curExt := netip.AddrPortFrom(resp.externalIP, resp.externalPort)

	renewFn := func(rctx context.Context) (renewResult, error) {
		stateMu.Lock()
		prev := curExt
		stateMu.Unlock()

		r, err := pcpMapExchange(rctx, gwAddr, localIP, nonce, ianaProto, req.InternalPort, prev.Port(), prev.Addr().As16(), reqSecs)
		if err != nil {
			return renewResult{}, err
		}
		if r.externalPort == 0 || r.lifetime == 0 {
			return renewResult{}, ErrRefused
		}
		if !isPublicExternalAddr(r.externalIP) {
			return renewResult{}, fmt.Errorf("%w: pcp external address %s", ErrDoubleNAT, r.externalIP)
		}
		nextExt := netip.AddrPortFrom(r.externalIP, r.externalPort)
		stateMu.Lock()
		curExt = nextExt
		stateMu.Unlock()
		return renewResult{
			external: nextExt,
			lifetime: time.Duration(r.lifetime) * time.Second,
		}, nil
	}

	closeFn := func(cctx context.Context) error {
		_, err := pcpMapExchange(cctx, gwAddr, localIP, nonce, ianaProto, req.InternalPort, 0, suggestedIP, 0)
		return err
	}

	granted := time.Duration(resp.lifetime) * time.Second
	return newManagedMapping(
		req.Protocol,
		req.InternalPort,
		curExt,
		granted,
		p.cfg.renewIntervalOverride,
		p.cfg.closeTimeout,
		renewFn,
		closeFn,
	), nil
}

type pcpMapResponse struct {
	lifetime     uint32
	externalPort uint16
	externalIP   netip.Addr
}

func pcpProtocolNumber(proto Protocol) byte {
	if proto == TCP {
		return ianaProtoTCP
	}
	return ianaProtoUDP
}

func encodePCPMapRequest(localIP netip.Addr, nonce [pcpNonceLen]byte, ianaProto byte, internalPort, externalPort uint16, suggestedIP [16]byte, lifetimeSecs uint32) []byte {
	pkt := make([]byte, pcpMapPacketLen)
	pkt[0] = pcpVersion
	pkt[1] = pcpOpcodeMap
	// pkt[2:4] reserved = 0
	binary.BigEndian.PutUint32(pkt[4:8], lifetimeSecs)
	ip16 := localIP.Unmap().As16()
	copy(pkt[8:24], ip16[:])

	// MAP opcode payload
	copy(pkt[24:36], nonce[:])
	pkt[36] = ianaProto
	// pkt[37:40] reserved = 0
	binary.BigEndian.PutUint16(pkt[40:42], internalPort)
	binary.BigEndian.PutUint16(pkt[42:44], externalPort)
	copy(pkt[44:60], suggestedIP[:])
	return pkt
}

func decodePCPMapResponse(pkt []byte, expectedNonce [pcpNonceLen]byte, expectedProto byte, expectedInternal uint16) (pcpMapResponse, bool, error) {
	// RFC 6886 §3.5 / RFC 6887 §9: a NAT-PMP-only gateway replies to PCP v2 with
	// an 8-byte (or 24-byte) version-0 UNSUPP_VERSION response. Detect this before
	// requiring the 24-byte PCP header so fallback to NAT-PMP fails fast.
	if len(pkt) >= 8 && pkt[0] == 0 && pkt[1]&pcpResponseFlag != 0 {
		return pcpMapResponse{}, true, fmt.Errorf("%w: gateway spoke nat-pmp instead of pcp", ErrNoGateway)
	}
	if len(pkt) < pcpHeaderLen || len(pkt)%4 != 0 {
		return pcpMapResponse{}, false, nil
	}
	if pkt[0] != pcpVersion {
		return pcpMapResponse{}, false, nil
	}
	if pkt[1]&pcpResponseFlag == 0 {
		return pcpMapResponse{}, false, nil
	}
	opcode := pkt[1] &^ pcpResponseFlag
	resultCode := pkt[3]

	// RFC 6887 §8.3: error responses for unsupported version/opcode may contain only the 24-byte header.
	if resultCode != pcpResultSuccess {
		if resultCode != pcpResultUnsuppVersion && resultCode != pcpResultUnsuppOpcode {
			if opcode != pcpOpcodeMap {
				return pcpMapResponse{}, false, nil
			}
			if len(pkt) >= pcpHeaderLen+pcpNonceLen && !bytes.Equal(pkt[24:36], expectedNonce[:]) {
				return pcpMapResponse{}, false, nil
			}
		}
		return pcpMapResponse{}, true, classifyPCPResult(resultCode)
	}

	if opcode != pcpOpcodeMap || len(pkt) < pcpMapPacketLen {
		return pcpMapResponse{}, false, nil
	}
	if !bytes.Equal(pkt[24:36], expectedNonce[:]) {
		return pcpMapResponse{}, false, nil
	}
	if pkt[36] != expectedProto {
		return pcpMapResponse{}, false, nil
	}
	internalPort := binary.BigEndian.Uint16(pkt[40:42])
	if internalPort != expectedInternal {
		return pcpMapResponse{}, false, nil
	}

	lifetime := binary.BigEndian.Uint32(pkt[4:8])
	extPort := binary.BigEndian.Uint16(pkt[42:44])
	var ext16 [16]byte
	copy(ext16[:], pkt[44:60])
	extIP := netip.AddrFrom16(ext16).Unmap()

	return pcpMapResponse{
		lifetime:     lifetime,
		externalPort: extPort,
		externalIP:   extIP,
	}, true, nil
}

func classifyPCPResult(code byte) error {
	switch code {
	case pcpResultUnsuppVersion, pcpResultUnsuppOpcode, pcpResultUnsuppOption:
		return fmt.Errorf("%w: pcp result code %d", ErrNoGateway, code)
	case pcpResultNotAuthorized,
		pcpResultNoResources,
		pcpResultUnsuppProtocol,
		pcpResultUserExQuota,
		pcpResultCannotProvideExternal,
		pcpResultAddressMismatch,
		pcpResultExcessiveRemotePeers:
		return fmt.Errorf("%w: pcp result code %d", ErrRefused, code)
	default:
		return fmt.Errorf("portmap: pcp error code %d", code)
	}
}

func pcpMapExchange(ctx context.Context, dst netip.AddrPort, localIP netip.Addr, nonce [pcpNonceLen]byte, ianaProto byte, internalPort, externalPort uint16, suggestedIP [16]byte, lifetimeSecs uint32) (pcpMapResponse, error) {
	reqPkt := encodePCPMapRequest(localIP, nonce, ianaProto, internalPort, externalPort, suggestedIP, lifetimeSecs)
	var out pcpMapResponse
	err := udpExchange(ctx, dst, reqPkt, func(resp []byte) (bool, error) {
		r, matched, err := decodePCPMapResponse(resp, nonce, ianaProto, internalPort)
		if !matched {
			return false, nil
		}
		if err != nil {
			return true, err
		}
		out = r
		return true, nil
	})
	return out, err
}

func udpExchange(ctx context.Context, dst netip.AddrPort, payload []byte, handle func([]byte) (bool, error)) error {
	return udpExchangeRetry(ctx, dst, payload, udpInitialRetryWait, handle)
}

// udpInitialRetryWait is the first retransmission interval of a PCP or NAT-PMP exchange, NAT-PMP's 250ms (RFC 6886 §3.1); it doubles up to 2s.
const udpInitialRetryWait = 250 * time.Millisecond

func udpExchangeRetry(ctx context.Context, dst netip.AddrPort, payload []byte, retryWait time.Duration, handle func([]byte) (bool, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	network := "udp4"
	if dst.Addr().Is6() {
		network = "udp6"
	}
	conn, err := net.DialUDP(network, nil, net.UDPAddrFromAddrPort(dst))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoGateway, err)
	}
	var closeOnce sync.Once
	closeConn := func() {
		closeOnce.Do(func() {
			_ = conn.Close()
		})
	}
	defer closeConn()

	// Closing conn on ctx cancellation permanently unblocks Read/Write/SetReadDeadline
	// with no race window where SetReadDeadline could overwrite a cancellation deadline.
	stopCancel := context.AfterFunc(ctx, closeConn)
	defer stopCancel()

	buf := make([]byte, 1280)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := conn.Write(payload); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%w: %w", ErrNoGateway, err)
		}

		attemptDeadline := time.Now().Add(retryWait)
		atCtxDeadline := false
		if dl, ok := ctx.Deadline(); ok && !dl.After(attemptDeadline) {
			attemptDeadline = dl
			atCtxDeadline = true
		}

		for {
			if err := conn.SetReadDeadline(attemptDeadline); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return err
			}
			n, err := conn.Read(buf)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				var netErr net.Error
				if errors.As(err, &netErr) && netErr.Timeout() {
					if atCtxDeadline {
						if ctx.Err() != nil {
							return ctx.Err()
						}
						return context.DeadlineExceeded
					}
					break // retransmit
				}
				// E.g. ICMP port unreachable (connection refused): gateway does not listen on this UDP port.
				return fmt.Errorf("%w: %w", ErrNoGateway, err)
			}

			matched, herr := handle(buf[:n])
			if herr != nil {
				return herr
			}
			if matched {
				return nil
			}
		}

		retryWait *= 2
		if retryWait > 2*time.Second {
			retryWait = 2 * time.Second
		}
	}
}
