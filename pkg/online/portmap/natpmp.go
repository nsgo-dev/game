//go:build !js

package portmap

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/netip"
	"sync"
	"time"
)

const (
	natpmpVersion        = 0
	natpmpOpcodeExternal = 0
	natpmpOpcodeUDP      = 1
	natpmpOpcodeTCP      = 2
	natpmpResponseFlag   = 0x80

	natpmpResultSuccess        = 0
	natpmpResultUnsuppVersion  = 1
	natpmpResultNotAuthorized  = 2
	natpmpResultNetworkFailure = 3
	natpmpResultOutOfResources = 4
	natpmpResultUnsuppOpcode   = 5
	natpmpMinRespLen           = 8 // RFC 6886 §3.5 error response length
	natpmpExternalRespLen      = 12
	natpmpMapReqLen            = 12
	natpmpMapRespLen           = 16
)

func (p *nativeProvider) openNATPMP(ctx context.Context, gateway netip.Addr, req Request) (*managedMapping, error) {
	gwIP := gateway.Unmap()
	if !gwIP.Is4() {
		// NAT-PMP (RFC 6886) is IPv4-only.
		return nil, ErrNoGateway
	}
	gwAddr := netip.AddrPortFrom(gwIP, p.cfg.natpmpPort)

	extIP, err := natpmpExternalAddr(ctx, gwAddr)
	if err != nil {
		return nil, err
	}
	if !extIP.IsValid() || extIP.IsUnspecified() {
		return nil, ErrNoGateway
	}
	if !isPublicExternalAddr(extIP) {
		return nil, fmt.Errorf("%w: nat-pmp external address %s", ErrDoubleNAT, extIP)
	}

	reqSecs := lifetimeSeconds(req.Lifetime)
	resp, err := natpmpMapExchange(ctx, gwAddr, req.Protocol, req.InternalPort, req.ExternalPort, reqSecs)
	if err != nil {
		return nil, err
	}
	if resp.externalPort == 0 || resp.lifetime == 0 {
		return nil, ErrRefused
	}

	var stateMu sync.Mutex
	curExt := netip.AddrPortFrom(extIP, resp.externalPort)

	renewFn := func(rctx context.Context) (renewResult, error) {
		stateMu.Lock()
		prev := curExt
		stateMu.Unlock()

		newIP, err := natpmpExternalAddr(rctx, gwAddr)
		if err != nil {
			return renewResult{}, err
		}
		if !isPublicExternalAddr(newIP) {
			return renewResult{}, fmt.Errorf("%w: nat-pmp external address %s", ErrDoubleNAT, newIP)
		}

		r, err := natpmpMapExchange(rctx, gwAddr, req.Protocol, req.InternalPort, prev.Port(), reqSecs)
		if err != nil {
			return renewResult{}, err
		}
		if r.externalPort == 0 || r.lifetime == 0 {
			return renewResult{}, ErrRefused
		}
		nextExt := netip.AddrPortFrom(newIP, r.externalPort)
		stateMu.Lock()
		curExt = nextExt
		stateMu.Unlock()
		return renewResult{
			external: nextExt,
			lifetime: time.Duration(r.lifetime) * time.Second,
		}, nil
	}

	closeFn := func(cctx context.Context) error {
		// RFC 6886 §3.4: deletion sends suggested external port = 0 and lifetime = 0.
		_, err := natpmpMapExchange(cctx, gwAddr, req.Protocol, req.InternalPort, 0, 0)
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

type natpmpMapResponse struct {
	externalPort uint16
	lifetime     uint32
}

func natpmpOpcode(proto Protocol) byte {
	if proto == TCP {
		return natpmpOpcodeTCP
	}
	return natpmpOpcodeUDP
}

func classifyNATPMPResult(code uint16) error {
	switch code {
	case natpmpResultUnsuppVersion, natpmpResultUnsuppOpcode:
		return fmt.Errorf("%w: nat-pmp result code %d", ErrNoGateway, code)
	case natpmpResultNotAuthorized, natpmpResultOutOfResources:
		return fmt.Errorf("%w: nat-pmp result code %d", ErrRefused, code)
	case natpmpResultNetworkFailure:
		return fmt.Errorf("%w: nat-pmp network failure", ErrNoGateway)
	default:
		return fmt.Errorf("portmap: nat-pmp error code %d", code)
	}
}

func natpmpExternalAddr(ctx context.Context, gwAddr netip.AddrPort) (netip.Addr, error) {
	reqPkt := []byte{natpmpVersion, natpmpOpcodeExternal}
	var out netip.Addr
	err := udpExchange(ctx, gwAddr, reqPkt, func(resp []byte) (bool, error) {
		if len(resp) < natpmpMinRespLen {
			return false, nil
		}
		if resp[0] != natpmpVersion || resp[1] != natpmpResponseFlag|natpmpOpcodeExternal {
			return false, nil
		}
		code := binary.BigEndian.Uint16(resp[2:4])
		if code != natpmpResultSuccess {
			return true, classifyNATPMPResult(code)
		}
		if len(resp) < natpmpExternalRespLen {
			return false, nil
		}
		out = netip.AddrFrom4([4]byte{resp[8], resp[9], resp[10], resp[11]})
		return true, nil
	})
	return out, err
}

func natpmpMapExchange(ctx context.Context, gwAddr netip.AddrPort, proto Protocol, internalPort, externalPort uint16, lifetimeSecs uint32) (natpmpMapResponse, error) {
	opcode := natpmpOpcode(proto)
	reqPkt := make([]byte, natpmpMapReqLen)
	reqPkt[0] = natpmpVersion
	reqPkt[1] = opcode
	binary.BigEndian.PutUint16(reqPkt[4:6], internalPort)
	binary.BigEndian.PutUint16(reqPkt[6:8], externalPort)
	binary.BigEndian.PutUint32(reqPkt[8:12], lifetimeSecs)

	var out natpmpMapResponse
	err := udpExchange(ctx, gwAddr, reqPkt, func(resp []byte) (bool, error) {
		if len(resp) < natpmpMinRespLen {
			return false, nil
		}
		if resp[0] != natpmpVersion {
			return false, nil
		}
		code := binary.BigEndian.Uint16(resp[2:4])
		// RFC 6886 §3.5: error responses may be 8 bytes and UNSUPP_VERSION may carry opcode 128.
		if resp[1] != natpmpResponseFlag|opcode {
			if code == natpmpResultUnsuppVersion && resp[1] == natpmpResponseFlag {
				return true, classifyNATPMPResult(code)
			}
			return false, nil
		}
		if code != natpmpResultSuccess {
			return true, classifyNATPMPResult(code)
		}
		if len(resp) < natpmpMapRespLen {
			return false, nil
		}
		respInternal := binary.BigEndian.Uint16(resp[8:10])
		if respInternal != internalPort {
			return false, nil
		}
		out = natpmpMapResponse{
			externalPort: binary.BigEndian.Uint16(resp[10:12]),
			lifetime:     binary.BigEndian.Uint32(resp[12:16]),
		}
		return true, nil
	})
	return out, err
}
