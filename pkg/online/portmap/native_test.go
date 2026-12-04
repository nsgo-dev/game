//go:build !js

package portmap

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// --- Fake PCP UDP server ---

type pcpCall struct {
	nonce        [pcpNonceLen]byte
	proto        byte
	internalPort uint16
	externalPort uint16
	lifetime     uint32
}

type fakePCPServer struct {
	conn *net.UDPConn
	port uint16

	mu            sync.Mutex
	calls         []pcpCall
	resultCode    byte
	externalIP    netip.Addr
	assignedPort  uint16
	grantedSecs   uint32
	speakNATPMP   bool
	sendStrayOnce bool
	onCall        func(call pcpCall) (resultCode byte, extIP netip.Addr, extPort uint16, lifetime uint32)
}

func startFakePCPServer(t *testing.T, extIP netip.Addr, configure func(*fakePCPServer)) *fakePCPServer {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	s := &fakePCPServer{
		conn:        conn,
		port:        uint16(conn.LocalAddr().(*net.UDPAddr).Port),
		externalIP:  extIP,
		grantedSecs: 3600,
	}
	if configure != nil {
		configure(s)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1280)
		for {
			n, raddr, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n < pcpMapPacketLen || buf[0] != pcpVersion || buf[1] != pcpOpcodeMap {
				continue
			}
			var call pcpCall
			call.lifetime = binary.BigEndian.Uint32(buf[4:8])
			copy(call.nonce[:], buf[24:36])
			call.proto = buf[36]
			call.internalPort = binary.BigEndian.Uint16(buf[40:42])
			call.externalPort = binary.BigEndian.Uint16(buf[42:44])

			s.mu.Lock()
			s.calls = append(s.calls, call)
			speakNATPMP := s.speakNATPMP
			sendStray := s.sendStrayOnce
			if sendStray {
				s.sendStrayOnce = false
			}
			resCode := s.resultCode
			ip := s.externalIP
			extPort := s.assignedPort
			if extPort == 0 {
				if call.externalPort != 0 {
					extPort = call.externalPort
				} else {
					extPort = call.internalPort + 1000
				}
			}
			granted := s.grantedSecs
			if call.lifetime == 0 {
				granted = 0
				extPort = 0
			}
			cb := s.onCall
			s.mu.Unlock()

			if cb != nil {
				resCode, ip, extPort, granted = cb(call)
			}

			if sendStray {
				// Send a bogus packet with wrong nonce first; client must ignore it.
				stray := make([]byte, pcpMapPacketLen)
				stray[0] = pcpVersion
				stray[1] = pcpResponseFlag | pcpOpcodeMap
				stray[24] = call.nonce[0] ^ 0xff
				_, _ = conn.WriteToUDP(stray, raddr)
			}

			if speakNATPMP {
				// Respond with NAT-PMP version 0 UNSUPP_VERSION (RFC 6887 §9).
				resp := make([]byte, pcpHeaderLen)
				resp[0] = 0
				resp[1] = pcpResponseFlag | pcpOpcodeMap
				resp[3] = pcpResultUnsuppVersion
				_, _ = conn.WriteToUDP(resp, raddr)
				continue
			}

			resp := make([]byte, pcpMapPacketLen)
			resp[0] = pcpVersion
			resp[1] = pcpResponseFlag | pcpOpcodeMap
			resp[3] = resCode
			binary.BigEndian.PutUint32(resp[4:8], granted)
			binary.BigEndian.PutUint32(resp[8:12], 42) // epoch
			copy(resp[24:36], call.nonce[:])
			resp[36] = call.proto
			binary.BigEndian.PutUint16(resp[40:42], call.internalPort)
			binary.BigEndian.PutUint16(resp[42:44], extPort)
			ip16 := ip.Unmap().As16()
			copy(resp[44:60], ip16[:])
			_, _ = conn.WriteToUDP(resp, raddr)
		}
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		<-done
	})
	return s
}

func (s *fakePCPServer) snapshotCalls() []pcpCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]pcpCall, len(s.calls))
	copy(out, s.calls)
	return out
}

// --- Fake NAT-PMP UDP server ---

type natpmpCall struct {
	opcode       byte
	internalPort uint16
	externalPort uint16
	lifetime     uint32
}

type fakeNATPMPServer struct {
	conn *net.UDPConn
	port uint16

	mu                  sync.Mutex
	calls               []natpmpCall
	extResult           uint16
	mapResult           uint16
	externalIP          netip.Addr
	assignedPort        uint16
	grantedSecs         uint32
	respondPCPv0        bool // if true, reply to PCP v2 packets with NAT-PMP v0 UNSUPP_VERSION
	shortErrorResponses bool // if true, emit RFC 6886 §3.5 8-byte error packets
}

func startFakeNATPMPServer(t *testing.T, extIP netip.Addr, configure func(*fakeNATPMPServer)) *fakeNATPMPServer {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeNATPMPServer{
		conn:        conn,
		port:        uint16(conn.LocalAddr().(*net.UDPAddr).Port),
		externalIP:  extIP,
		grantedSecs: 3600,
	}
	if configure != nil {
		configure(s)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1280)
		for {
			n, raddr, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n < 2 {
				continue
			}
			s.mu.Lock()
			if buf[0] == pcpVersion && s.respondPCPv0 {
				shortErr := s.shortErrorResponses
				s.mu.Unlock()
				if shortErr {
					// RFC 6886 §3.5 8-byte NAT-PMP version-0 UNSUPP_VERSION response.
					resp := make([]byte, natpmpMinRespLen)
					resp[0] = 0
					resp[1] = natpmpResponseFlag
					binary.BigEndian.PutUint16(resp[2:4], natpmpResultUnsuppVersion)
					binary.BigEndian.PutUint32(resp[4:8], 100)
					_, _ = conn.WriteToUDP(resp, raddr)
				} else {
					resp := make([]byte, pcpHeaderLen)
					resp[0] = 0
					resp[1] = pcpResponseFlag | (buf[1] & 0x7f)
					resp[3] = pcpResultUnsuppVersion
					_, _ = conn.WriteToUDP(resp, raddr)
				}
				continue
			}
			if buf[0] != natpmpVersion {
				s.mu.Unlock()
				continue
			}
			opcode := buf[1]
			switch opcode {
			case natpmpOpcodeExternal:
				s.calls = append(s.calls, natpmpCall{opcode: opcode})
				res := s.extResult
				ip4 := s.externalIP.As4()
				shortErr := s.shortErrorResponses
				s.mu.Unlock()

				if res != natpmpResultSuccess && shortErr {
					resp := make([]byte, natpmpMinRespLen)
					resp[0] = natpmpVersion
					resp[1] = natpmpResponseFlag | natpmpOpcodeExternal
					binary.BigEndian.PutUint16(resp[2:4], res)
					binary.BigEndian.PutUint32(resp[4:8], 100)
					_, _ = conn.WriteToUDP(resp, raddr)
					continue
				}
				resp := make([]byte, natpmpExternalRespLen)
				resp[0] = natpmpVersion
				resp[1] = natpmpResponseFlag | natpmpOpcodeExternal
				binary.BigEndian.PutUint16(resp[2:4], res)
				binary.BigEndian.PutUint32(resp[4:8], 100)
				copy(resp[8:12], ip4[:])
				_, _ = conn.WriteToUDP(resp, raddr)

			case natpmpOpcodeUDP, natpmpOpcodeTCP:
				if n < natpmpMapReqLen {
					s.mu.Unlock()
					continue
				}
				call := natpmpCall{
					opcode:       opcode,
					internalPort: binary.BigEndian.Uint16(buf[4:6]),
					externalPort: binary.BigEndian.Uint16(buf[6:8]),
					lifetime:     binary.BigEndian.Uint32(buf[8:12]),
				}
				s.calls = append(s.calls, call)
				res := s.mapResult
				extPort := s.assignedPort
				if extPort == 0 {
					if call.externalPort != 0 {
						extPort = call.externalPort
					} else {
						extPort = call.internalPort + 2000
					}
				}
				granted := s.grantedSecs
				if call.lifetime == 0 {
					granted = 0
					extPort = 0
				}
				shortErr := s.shortErrorResponses
				s.mu.Unlock()

				if res != natpmpResultSuccess && shortErr {
					resp := make([]byte, natpmpMinRespLen)
					resp[0] = natpmpVersion
					resp[1] = natpmpResponseFlag | opcode
					binary.BigEndian.PutUint16(resp[2:4], res)
					binary.BigEndian.PutUint32(resp[4:8], 100)
					_, _ = conn.WriteToUDP(resp, raddr)
					continue
				}

				resp := make([]byte, natpmpMapRespLen)
				resp[0] = natpmpVersion
				resp[1] = natpmpResponseFlag | opcode
				binary.BigEndian.PutUint16(resp[2:4], res)
				binary.BigEndian.PutUint32(resp[4:8], 100)
				binary.BigEndian.PutUint16(resp[8:10], call.internalPort)
				binary.BigEndian.PutUint16(resp[10:12], extPort)
				binary.BigEndian.PutUint32(resp[12:16], granted)
				_, _ = conn.WriteToUDP(resp, raddr)
			default:
				s.mu.Unlock()
			}
		}
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		<-done
	})
	return s
}

func (s *fakeNATPMPServer) snapshotCalls() []natpmpCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]natpmpCall, len(s.calls))
	copy(out, s.calls)
	return out
}

// --- Fake UPnP IGD HTTP server ---

type fakeIGDServer struct {
	srv *httptest.Server
	url *url.URL

	mu                  sync.Mutex
	serviceType         string
	externalIP          string
	reservedPort        uint16
	soapErrCode         int
	soapErrDesc         string
	onlyPermanentLeases bool
	addAnyReturnsZero   bool
	actions             []string
	leases              []uint32
	deletedPorts        []uint16
}

func startFakeIGDServer(t *testing.T, serviceType, externalIP string, configure func(*fakeIGDServer)) *fakeIGDServer {
	t.Helper()
	f := &fakeIGDServer{
		serviceType: serviceType,
		externalIP:  externalIP,
	}
	if configure != nil {
		configure(f)
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	u, err := url.Parse(f.srv.URL + "/rootDesc.xml")
	if err != nil {
		t.Fatal(err)
	}
	f.url = u
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIGDServer) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/rootDesc.xml" {
		f.mu.Lock()
		svc := f.serviceType
		f.mu.Unlock()
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
  <specVersion><major>1</major><minor>0</minor></specVersion>
  <device>
    <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:2</deviceType>
    <friendlyName>Fake Router</friendlyName>
    <deviceList>
      <device>
        <deviceType>urn:schemas-upnp-org:device:WANDevice:2</deviceType>
        <deviceList>
          <device>
            <deviceType>urn:schemas-upnp-org:device:WANConnectionDevice:2</deviceType>
            <serviceList>
              <service>
                <serviceType>%s</serviceType>
                <serviceId>urn:upnp-org:serviceId:WANIPConn1</serviceId>
                <controlURL>/ctl/IPConn</controlURL>
                <eventSubURL>/evt/IPConn</eventSubURL>
                <SCPDURL>/scpd.xml</SCPDURL>
              </service>
            </serviceList>
          </device>
        </deviceList>
      </device>
    </deviceList>
  </device>
</root>`, svc)
		return
	}

	if r.URL.Path == "/ctl/IPConn" {
		bodyBytes, _ := io.ReadAll(r.Body)
		body := string(bodyBytes)
		soapAction := strings.Trim(r.Header.Get("SOAPACTION"), `"`)
		action := soapAction
		if idx := strings.LastIndex(soapAction, "#"); idx >= 0 {
			action = soapAction[idx+1:]
		}

		f.mu.Lock()
		f.actions = append(f.actions, action)
		extIP := f.externalIP
		resPort := f.reservedPort
		errCode := f.soapErrCode
		errDesc := f.soapErrDesc
		onlyPerm := f.onlyPermanentLeases
		addAnyZero := f.addAnyReturnsZero
		svc := f.serviceType
		f.mu.Unlock()

		writeFault := func(code int, desc string) {
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = fmt.Fprintf(w, `<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
  <s:Body>
    <s:Fault>
      <faultcode>s:Client</faultcode>
      <faultstring>UPnPError</faultstring>
      <detail>
        <UPnPError xmlns="urn:schemas-upnp-org:control-1-0">
          <errorCode>%d</errorCode>
          <errorDescription>%s</errorDescription>
        </UPnPError>
      </detail>
    </s:Fault>
  </s:Body>
</s:Envelope>`, code, desc)
		}

		switch action {
		case "GetExternalIPAddress":
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = fmt.Fprintf(w, `<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/">
  <s:Body>
    <u:GetExternalIPAddressResponse xmlns:u="%s">
      <NewExternalIPAddress>%s</NewExternalIPAddress>
    </u:GetExternalIPAddressResponse>
  </s:Body>
</s:Envelope>`, svc, extIP)

		case "AddAnyPortMapping":
			if errCode != 0 {
				writeFault(errCode, errDesc)
				return
			}
			lease := extractXMLUint32(body, "NewLeaseDuration")
			f.mu.Lock()
			f.leases = append(f.leases, lease)
			f.mu.Unlock()
			if onlyPerm && lease != 0 {
				writeFault(upnpErrOnlyPermanentLeases, "OnlyPermanentLeasesSupported")
				return
			}
			if addAnyZero {
				resPort = 0
			} else if resPort == 0 {
				resPort = uint16(extractXMLUint32(body, "NewExternalPort"))
			}
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = fmt.Fprintf(w, `<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/">
  <s:Body>
    <u:AddAnyPortMappingResponse xmlns:u="%s">
      <NewReservedPort>%d</NewReservedPort>
    </u:AddAnyPortMappingResponse>
  </s:Body>
</s:Envelope>`, svc, resPort)

		case "AddPortMapping":
			if errCode != 0 {
				writeFault(errCode, errDesc)
				return
			}
			lease := extractXMLUint32(body, "NewLeaseDuration")
			f.mu.Lock()
			f.leases = append(f.leases, lease)
			f.mu.Unlock()
			if onlyPerm && lease != 0 {
				writeFault(upnpErrOnlyPermanentLeases, "OnlyPermanentLeasesSupported")
				return
			}
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = fmt.Fprintf(w, `<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/">
  <s:Body>
    <u:AddPortMappingResponse xmlns:u="%s"></u:AddPortMappingResponse>
  </s:Body>
</s:Envelope>`, svc)

		case "DeletePortMapping":
			port := uint16(extractXMLUint32(body, "NewExternalPort"))
			f.mu.Lock()
			f.deletedPorts = append(f.deletedPorts, port)
			f.mu.Unlock()
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = fmt.Fprintf(w, `<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/">
  <s:Body>
    <u:DeletePortMappingResponse xmlns:u="%s"></u:DeletePortMappingResponse>
  </s:Body>
</s:Envelope>`, svc)
		default:
			writeFault(401, "Invalid Action")
		}
		return
	}
	http.NotFound(w, r)
}

func extractXMLUint32(xmlBody, tag string) uint32 {
	openTag := "<" + tag + ">"
	closeTag := "</" + tag + ">"
	i := strings.Index(xmlBody, openTag)
	if i < 0 {
		return 0
	}
	rest := xmlBody[i+len(openTag):]
	j := strings.Index(rest, closeTag)
	if j < 0 {
		return 0
	}
	var v uint32
	_, _ = fmt.Sscanf(strings.TrimSpace(rest[:j]), "%d", &v)
	return v
}

func (f *fakeIGDServer) snapshotActions() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.actions))
	copy(out, f.actions)
	return out
}

func loopbackGateway(context.Context) (netip.Addr, error) {
	return netip.MustParseAddr("127.0.0.1"), nil
}

func loopbackLocal(netip.Addr) (netip.Addr, error) {
	return netip.MustParseAddr("127.0.0.1"), nil
}

// --- PCP tests ---

func TestPCPMapRenewAndClose(t *testing.T) {
	srv := startFakePCPServer(t, netip.MustParseAddr("203.0.113.7"), func(s *fakePCPServer) {
		s.assignedPort = 47777
		s.sendStrayOnce = true
	})

	p := newNativeProvider(nativeConfig{
		discoverGateway:       loopbackGateway,
		localAddr:             loopbackLocal,
		pcpPort:               srv.port,
		disableNATPMP:         true,
		disableUPnP:           true,
		renewIntervalOverride: 30 * time.Millisecond,
	})

	m, err := p.Open(context.Background(), Request{
		Protocol:     UDP,
		InternalPort: 7777,
		Description:  "My Game host",
		Lifetime:     time.Hour,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.7:47777"); got != want {
		t.Fatalf("External() = %v, want %v", got, want)
	}
	if m.Protocol() != UDP || m.InternalPort() != 7777 {
		t.Fatalf("Protocol/InternalPort = %v/%d", m.Protocol(), m.InternalPort())
	}

	// Wait for at least one automatic background renewal.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(srv.snapshotCalls()) >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := len(srv.snapshotCalls()); n < 2 {
		t.Fatalf("expected background renewal call, got %d total calls", n)
	}

	// Explicit Renew with updated external IP from gateway.
	srv.mu.Lock()
	srv.externalIP = netip.MustParseAddr("203.0.113.99")
	srv.mu.Unlock()
	if err := m.Renew(context.Background()); err != nil {
		t.Fatalf("Renew: %v", err)
	}
	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.99:47777"); got != want {
		t.Fatalf("External() after Renew = %v, want %v", got, want)
	}

	// Close deletes the mapping with lifetime=0 and the same nonce, and is idempotent.
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if err := m.Renew(context.Background()); err == nil {
		t.Fatal("Renew after Close succeeded, want error")
	}

	calls := srv.snapshotCalls()
	firstNonce := calls[0].nonce
	var deleteCount int
	for _, c := range calls {
		if c.nonce != firstNonce {
			t.Fatalf("nonce changed across lifecycle: %x vs %x", c.nonce, firstNonce)
		}
		if c.proto != ianaProtoUDP || c.internalPort != 7777 {
			t.Fatalf("unexpected call %+v", c)
		}
		if c.lifetime == 0 {
			deleteCount++
		}
	}
	if deleteCount != 1 {
		t.Fatalf("deleteCount = %d, want 1", deleteCount)
	}
}

func TestPCPRefused(t *testing.T) {
	srv := startFakePCPServer(t, netip.MustParseAddr("203.0.113.7"), func(s *fakePCPServer) {
		s.resultCode = pcpResultNotAuthorized
	})

	p := newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		pcpPort:         srv.port,
		disableNATPMP:   true,
		disableUPnP:     true,
	})
	_, err := p.Open(context.Background(), Request{Protocol: TCP, InternalPort: 8080, Lifetime: time.Hour})
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("Open err = %v, want ErrRefused", err)
	}
}

func TestPCPDoubleNATCleansUpMapping(t *testing.T) {
	srv := startFakePCPServer(t, netip.MustParseAddr("100.64.12.34"), func(s *fakePCPServer) {
		s.assignedPort = 47777
	})

	p := newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		pcpPort:         srv.port,
		disableNATPMP:   true,
		disableUPnP:     true,
	})
	_, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	if !errors.Is(err, ErrDoubleNAT) {
		t.Fatalf("Open err = %v, want ErrDoubleNAT", err)
	}
	calls := srv.snapshotCalls()
	if len(calls) != 2 || calls[1].lifetime != 0 || calls[0].nonce != calls[1].nonce {
		t.Fatalf("expected map + cleanup delete with same nonce, got %+v", calls)
	}
}

// --- NAT-PMP tests ---

func TestNATPMPMapRenewAndClose(t *testing.T) {
	srv := startFakeNATPMPServer(t, netip.MustParseAddr("203.0.113.10"), func(s *fakeNATPMPServer) {
		s.assignedPort = 37777
	})

	p := newNativeProvider(nativeConfig{
		discoverGateway:       loopbackGateway,
		localAddr:             loopbackLocal,
		natpmpPort:            srv.port,
		disablePCP:            true,
		disableUPnP:           true,
		renewIntervalOverride: 30 * time.Millisecond,
	})

	m, err := p.Open(context.Background(), Request{
		Protocol:     TCP,
		InternalPort: 7777,
		Lifetime:     time.Hour,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.10:37777"); got != want {
		t.Fatalf("External() = %v, want %v", got, want)
	}
	if m.Protocol() != TCP {
		t.Fatalf("Protocol() = %v, want TCP", m.Protocol())
	}

	// Wait for background renewal (initial external+map = 2 calls, first renew adds 2 more).
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(srv.snapshotCalls()) >= 4 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := len(srv.snapshotCalls()); n < 4 {
		t.Fatalf("expected background renewal, got %d calls", n)
	}

	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	calls := srv.snapshotCalls()
	last := calls[len(calls)-1]
	if last.opcode != natpmpOpcodeTCP || last.externalPort != 0 || last.lifetime != 0 || last.internalPort != 7777 {
		t.Fatalf("unexpected delete call: %+v", last)
	}
}

func TestNATPMPRefused(t *testing.T) {
	srv := startFakeNATPMPServer(t, netip.MustParseAddr("203.0.113.10"), func(s *fakeNATPMPServer) {
		s.mapResult = natpmpResultNotAuthorized
	})

	p := newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		natpmpPort:      srv.port,
		disablePCP:      true,
		disableUPnP:     true,
	})
	_, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("Open err = %v, want ErrRefused", err)
	}
}

func TestNATPMPDoubleNATSkipsMapRequest(t *testing.T) {
	srv := startFakeNATPMPServer(t, netip.MustParseAddr("192.168.100.2"), nil)

	p := newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		natpmpPort:      srv.port,
		disablePCP:      true,
		disableUPnP:     true,
	})
	_, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	if !errors.Is(err, ErrDoubleNAT) {
		t.Fatalf("Open err = %v, want ErrDoubleNAT", err)
	}
	calls := srv.snapshotCalls()
	if len(calls) != 1 || calls[0].opcode != natpmpOpcodeExternal {
		t.Fatalf("expected only external-addr query before ErrDoubleNAT, got %+v", calls)
	}
}

// --- UPnP IGD v2 / v1 tests ---

func TestUPnPIGDv2MapRenewAndClose(t *testing.T) {
	igd := startFakeIGDServer(t, "urn:schemas-upnp-org:service:WANIPConnection:2", "203.0.113.55", func(f *fakeIGDServer) {
		f.reservedPort = 51234
	})

	p := newNativeProvider(nativeConfig{
		localAddr:             loopbackLocal,
		igdURLs:               []*url.URL{igd.url},
		disablePCP:            true,
		disableNATPMP:         true,
		renewIntervalOverride: 30 * time.Millisecond,
	})

	m, err := p.Open(context.Background(), Request{
		Protocol:     UDP,
		InternalPort: 7777,
		Description:  "NSGo Host",
		Lifetime:     time.Hour,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.55:51234"); got != want {
		t.Fatalf("External() = %v, want %v", got, want)
	}

	// Wait for background renewal to invoke AddPortMapping.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if containsString(igd.snapshotActions(), "AddPortMapping") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !containsString(igd.snapshotActions(), "AddAnyPortMapping") {
		t.Fatalf("expected AddAnyPortMapping for IGD v2 with ExternalPort=0, actions=%v", igd.snapshotActions())
	}
	if !containsString(igd.snapshotActions(), "AddPortMapping") {
		t.Fatalf("expected AddPortMapping during renewal, actions=%v", igd.snapshotActions())
	}

	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	igd.mu.Lock()
	deleted := append([]uint16(nil), igd.deletedPorts...)
	igd.mu.Unlock()
	if len(deleted) != 1 || deleted[0] != 51234 {
		t.Fatalf("deletedPorts = %v, want [51234]", deleted)
	}
}

func TestUPnPIGDv1PermanentLeaseFallback(t *testing.T) {
	igd := startFakeIGDServer(t, "urn:schemas-upnp-org:service:WANIPConnection:1", "203.0.113.66", func(f *fakeIGDServer) {
		f.onlyPermanentLeases = true
	})

	p := newNativeProvider(nativeConfig{
		localAddr:     loopbackLocal,
		igdURLs:       []*url.URL{igd.url},
		disablePCP:    true,
		disableNATPMP: true,
	})
	m, err := p.Open(context.Background(), Request{
		Protocol:     UDP,
		InternalPort: 7777,
		Lifetime:     time.Hour,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer m.Close()

	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.66:7777"); got != want {
		t.Fatalf("External() = %v, want %v", got, want)
	}
	igd.mu.Lock()
	leases := append([]uint32(nil), igd.leases...)
	igd.mu.Unlock()
	if len(leases) != 2 || leases[0] != 3600 || leases[1] != 0 {
		t.Fatalf("leases = %v, want [3600 0]", leases)
	}
}

func TestUPnPIGDv1PPPMapping(t *testing.T) {
	igd := startFakeIGDServer(t, "urn:schemas-upnp-org:service:WANPPPConnection:1", "203.0.113.77", nil)

	p := newNativeProvider(nativeConfig{
		localAddr:     loopbackLocal,
		igdURLs:       []*url.URL{igd.url},
		disablePCP:    true,
		disableNATPMP: true,
	})
	m, err := p.Open(context.Background(), Request{
		Protocol:     TCP,
		InternalPort: 9000,
		ExternalPort: 9001,
		Lifetime:     time.Hour,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.77:9001"); got != want {
		t.Fatalf("External() = %v, want %v", got, want)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestUPnPIGDRefusedAndDoubleNAT(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		igd := startFakeIGDServer(t, "urn:schemas-upnp-org:service:WANIPConnection:1", "203.0.113.55", func(f *fakeIGDServer) {
			f.soapErrCode = upnpErrConflictInMappingEntry
			f.soapErrDesc = "ConflictInMappingEntry"
		})

		p := newNativeProvider(nativeConfig{
			localAddr:     loopbackLocal,
			igdURLs:       []*url.URL{igd.url},
			disablePCP:    true,
			disableNATPMP: true,
		})
		_, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
		if !errors.Is(err, ErrRefused) {
			t.Fatalf("Open err = %v, want ErrRefused", err)
		}
	})

	t.Run("double_nat", func(t *testing.T) {
		igd := startFakeIGDServer(t, "urn:schemas-upnp-org:service:WANIPConnection:2", "100.64.8.9", nil)

		p := newNativeProvider(nativeConfig{
			localAddr:     loopbackLocal,
			igdURLs:       []*url.URL{igd.url},
			disablePCP:    true,
			disableNATPMP: true,
		})
		_, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
		if !errors.Is(err, ErrDoubleNAT) {
			t.Fatalf("Open err = %v, want ErrDoubleNAT", err)
		}
		actions := igd.snapshotActions()
		if len(actions) != 1 || actions[0] != "GetExternalIPAddress" {
			t.Fatalf("expected only GetExternalIPAddress before ErrDoubleNAT, got %v", actions)
		}
	})
}

// --- Fallback order, timeouts, concurrency, and CloseAll ---

func TestFallbackOrderPCPToNATPMP(t *testing.T) {
	// Single UDP port speaking NAT-PMP (answers PCP v2 requests with v0 UNSUPP_VERSION).
	natpmp := startFakeNATPMPServer(t, netip.MustParseAddr("203.0.113.21"), func(s *fakeNATPMPServer) {
		s.respondPCPv0 = true
		s.assignedPort = 31234
	})

	p := newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		pcpPort:         natpmp.port,
		natpmpPort:      natpmp.port,
		disableUPnP:     true,
	})
	m, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer m.Close()

	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.21:31234"); got != want {
		t.Fatalf("External() = %v, want %v", got, want)
	}
}

func TestFallbackOrderPCPRefusedToUPnP(t *testing.T) {
	pcp := startFakePCPServer(t, netip.MustParseAddr("203.0.113.30"), func(s *fakePCPServer) {
		s.resultCode = pcpResultNotAuthorized
	})

	// Blackhole UDP socket for NAT-PMP (never replies).
	blackhole, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer blackhole.Close()

	igd := startFakeIGDServer(t, "urn:schemas-upnp-org:service:WANIPConnection:1", "203.0.113.31", nil)

	p := newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		pcpPort:         pcp.port,
		natpmpPort:      uint16(blackhole.LocalAddr().(*net.UDPAddr).Port),
		igdURLs:         []*url.URL{igd.url},
		// The production DefaultTimeout, not a shorter one: the silent NAT-PMP step waits out its share, and UPnP's three HTTP round trips need the rest. A 600ms budget left UPnP about 480ms, which a loaded race-enabled run could miss.
	})

	m, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer m.Close()

	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.31:7777"); got != want {
		t.Fatalf("External() = %v, want %v", got, want)
	}
}

func TestTimeoutReturnsErrNoGateway(t *testing.T) {
	blackhole, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer blackhole.Close()
	bhPort := uint16(blackhole.LocalAddr().(*net.UDPAddr).Port)

	p := newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		pcpPort:         bhPort,
		natpmpPort:      bhPort,
		disableUPnP:     true,
		defaultTimeout:  200 * time.Millisecond,
	})

	start := time.Now()
	_, err = p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	elapsed := time.Since(start)
	if !errors.Is(err, ErrNoGateway) {
		t.Fatalf("Open err = %v, want ErrNoGateway", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("Open took %v, expected bounded timeout near 200ms", elapsed)
	}
}

func TestRefusedPrecedenceOverNoGateway(t *testing.T) {
	pcp := startFakePCPServer(t, netip.MustParseAddr("203.0.113.30"), func(s *fakePCPServer) {
		s.resultCode = pcpResultNotAuthorized
	})

	p := newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		pcpPort:         pcp.port,
		disableNATPMP:   true,
		igdURLs:         []*url.URL{},
		disableUPnP:     true,
	})
	_, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("Open err = %v, want ErrRefused", err)
	}
}

func TestConcurrentRenewAndCloseRaceFree(t *testing.T) {
	var deleteCalls atomic.Int32
	srv := startFakePCPServer(t, netip.MustParseAddr("203.0.113.88"), func(s *fakePCPServer) {
		s.onCall = func(call pcpCall) (byte, netip.Addr, uint16, uint32) {
			if call.lifetime == 0 {
				deleteCalls.Add(1)
				return pcpResultSuccess, netip.MustParseAddr("203.0.113.88"), 0, 0
			}
			return pcpResultSuccess, netip.MustParseAddr("203.0.113.88"), 48888, 60
		}
	})

	p := newNativeProvider(nativeConfig{
		discoverGateway:       loopbackGateway,
		localAddr:             loopbackLocal,
		pcpPort:               srv.port,
		disableNATPMP:         true,
		disableUPnP:           true,
		renewIntervalOverride: 10 * time.Millisecond,
	})

	m, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Minute})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				_ = m.External()
				_ = m.Renew(context.Background())
			}
		}()
	}
	time.Sleep(30 * time.Millisecond)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.Close()
		}()
	}
	wg.Wait()

	if got := deleteCalls.Load(); got != 1 {
		t.Fatalf("deleteCalls = %d, want 1", got)
	}
}

func TestCloseAllRemovesActiveMappings(t *testing.T) {
	t.Cleanup(func() { SetProvider(nil) })

	srv := startFakePCPServer(t, netip.MustParseAddr("203.0.113.90"), nil)
	SetProvider(newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		pcpPort:         srv.port,
		disableNATPMP:   true,
		disableUPnP:     true,
	}))

	m1, err := Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	if err != nil {
		t.Fatalf("Open 1: %v", err)
	}
	m2, err := Open(context.Background(), Request{Protocol: TCP, InternalPort: 7778, Lifetime: time.Hour})
	if err != nil {
		t.Fatalf("Open 2: %v", err)
	}
	_ = m1
	_ = m2

	if err := CloseAll(); err != nil {
		t.Fatalf("CloseAll: %v", err)
	}

	var deletes int
	for _, c := range srv.snapshotCalls() {
		if c.lifetime == 0 {
			deletes++
		}
	}
	if deletes != 2 {
		t.Fatalf("deletes = %d, want 2", deletes)
	}
}

func TestParseProcNetRoute(t *testing.T) {
	// Little-endian host order: 192.168.1.1 = 0x0101A8C0, 10.0.0.1 = 0x0100000A, reject 10.0.0.2 = 0x0200000A.
	table := strings.Join([]string{
		"Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT",
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\t600\t00000000\t0\t0\t0",
		"eth1\t00000000\t0200000A\t0203\t0\t0\t5\t00000000\t0\t0\t0",
		"wlan0\t00000000\t0100000A\t0003\t0\t0\t100\t00000000\t0\t0\t0",
		"lo\t00000000\t0100007F\t0003\t0\t0\t1\t00000000\t0\t0\t0",
		"eth0\t0001A8C0\t00000000\t0001\t0\t0\t0\t00FFFFFF\t0\t0\t0",
	}, "\n")

	gw, err := parseProcNetRoute(bytes.NewBufferString(table), binary.LittleEndian)
	if err != nil {
		t.Fatalf("parseProcNetRoute: %v", err)
	}
	if want := netip.MustParseAddr("10.0.0.1"); gw != want {
		t.Fatalf("gateway = %v, want %v", gw, want)
	}

	// Big-endian host order: 192.168.1.1 = C0A80101.
	beTable := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\n" +
		"eth0\t00000000\tC0A80101\t0003\t0\t0\t10\t00000000\n"
	gwBE, err := parseProcNetRoute(bytes.NewBufferString(beTable), binary.BigEndian)
	if err != nil {
		t.Fatalf("parseProcNetRoute BE: %v", err)
	}
	if want := netip.MustParseAddr("192.168.1.1"); gwBE != want {
		t.Fatalf("gateway BE = %v, want %v", gwBE, want)
	}

	if _, err := parseProcNetRoute(bytes.NewBufferString("Iface\tDestination\n"), binary.LittleEndian); !errors.Is(err, ErrNoGateway) {
		t.Fatalf("empty route table err = %v, want ErrNoGateway", err)
	}
}

func TestFallbackOrderPCPToNATPMPShortV0Error(t *testing.T) {
	// RFC 6886 §3.5: real NAT-PMP gateways reply to PCP v2 with an 8-byte v0 UNSUPP_VERSION packet.
	natpmp := startFakeNATPMPServer(t, netip.MustParseAddr("203.0.113.22"), func(s *fakeNATPMPServer) {
		s.respondPCPv0 = true
		s.shortErrorResponses = true
		s.assignedPort = 32345
	})

	p := newNativeProvider(nativeConfig{
		discoverGateway: loopbackGateway,
		localAddr:       loopbackLocal,
		pcpPort:         natpmp.port,
		natpmpPort:      natpmp.port,
		disableUPnP:     true,
		// A client that ignored the v0 reply would wait out the whole PCP step, so make that step a minute: a fast fallback then finishes far below it however loaded the machine is.
		udpStepTimeout: time.Minute,
		defaultTimeout: 2 * time.Minute,
	})
	start := time.Now()
	m, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer m.Close()

	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.22:32345"); got != want {
		t.Fatalf("External() = %v, want %v", got, want)
	}
	// Must fail fast instead of waiting out the PCP step timeout.
	if elapsed >= 30*time.Second {
		t.Fatalf("fallback from 8-byte v0 response took %v, want it before the 1m PCP step timeout", elapsed)
	}
}

func TestNATPMPShortErrorResponses(t *testing.T) {
	t.Run("external_refused_8bytes", func(t *testing.T) {
		srv := startFakeNATPMPServer(t, netip.MustParseAddr("203.0.113.10"), func(s *fakeNATPMPServer) {
			s.extResult = natpmpResultNotAuthorized
			s.shortErrorResponses = true
		})
		p := newNativeProvider(nativeConfig{
			discoverGateway: loopbackGateway,
			localAddr:       loopbackLocal,
			natpmpPort:      srv.port,
			disablePCP:      true,
			disableUPnP:     true,
		})
		// ErrRefused can only come from parsing the 8-byte reply: a client that ignored it would retransmit until the deadline and return ErrNoGateway.
		_, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
		if !errors.Is(err, ErrRefused) {
			t.Fatalf("Open err = %v, want ErrRefused", err)
		}
	})

	t.Run("map_refused_8bytes", func(t *testing.T) {
		srv := startFakeNATPMPServer(t, netip.MustParseAddr("203.0.113.10"), func(s *fakeNATPMPServer) {
			s.mapResult = natpmpResultOutOfResources
			s.shortErrorResponses = true
		})
		p := newNativeProvider(nativeConfig{
			discoverGateway: loopbackGateway,
			localAddr:       loopbackLocal,
			natpmpPort:      srv.port,
			disablePCP:      true,
			disableUPnP:     true,
		})
		_, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
		if !errors.Is(err, ErrRefused) {
			t.Fatalf("Open err = %v, want ErrRefused", err)
		}
	})
}

func TestPCPAndNATPMPRejectZeroLifetimeOrZeroPort(t *testing.T) {
	t.Run("pcp_zero_lifetime_on_open", func(t *testing.T) {
		srv := startFakePCPServer(t, netip.MustParseAddr("203.0.113.7"), func(s *fakePCPServer) {
			s.assignedPort = 47777
			s.grantedSecs = 0
		})
		p := newNativeProvider(nativeConfig{
			discoverGateway: loopbackGateway,
			localAddr:       loopbackLocal,
			pcpPort:         srv.port,
			disableNATPMP:   true,
			disableUPnP:     true,
		})
		if _, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}); !errors.Is(err, ErrRefused) {
			t.Fatalf("Open err = %v, want ErrRefused", err)
		}
	})

	t.Run("pcp_zero_port_on_renew", func(t *testing.T) {
		var calls atomic.Int32
		srv := startFakePCPServer(t, netip.MustParseAddr("203.0.113.7"), func(s *fakePCPServer) {
			s.onCall = func(call pcpCall) (byte, netip.Addr, uint16, uint32) {
				if call.lifetime == 0 {
					return pcpResultSuccess, netip.MustParseAddr("203.0.113.7"), 0, 0
				}
				if calls.Add(1) == 1 {
					return pcpResultSuccess, netip.MustParseAddr("203.0.113.7"), 47777, 3600
				}
				return pcpResultSuccess, netip.MustParseAddr("203.0.113.7"), 0, 3600
			}
		})
		p := newNativeProvider(nativeConfig{
			discoverGateway: loopbackGateway,
			localAddr:       loopbackLocal,
			pcpPort:         srv.port,
			disableNATPMP:   true,
			disableUPnP:     true,
		})
		m, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer m.Close()
		if err := m.Renew(context.Background()); !errors.Is(err, ErrRefused) {
			t.Fatalf("Renew err = %v, want ErrRefused", err)
		}
		if got, want := m.External(), netip.MustParseAddrPort("203.0.113.7:47777"); got != want {
			t.Fatalf("External() mutated on failed renew: got %v, want %v", got, want)
		}
	})

	t.Run("natpmp_zero_lifetime_on_open", func(t *testing.T) {
		srv := startFakeNATPMPServer(t, netip.MustParseAddr("203.0.113.10"), func(s *fakeNATPMPServer) {
			s.assignedPort = 37777
			s.grantedSecs = 0
		})
		p := newNativeProvider(nativeConfig{
			discoverGateway: loopbackGateway,
			localAddr:       loopbackLocal,
			natpmpPort:      srv.port,
			disablePCP:      true,
			disableUPnP:     true,
		})
		if _, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}); !errors.Is(err, ErrRefused) {
			t.Fatalf("Open err = %v, want ErrRefused", err)
		}
	})
}

func TestUPnPAddAnyPortMappingZeroPortFallsBackToAddPortMapping(t *testing.T) {
	igd := startFakeIGDServer(t, "urn:schemas-upnp-org:service:WANIPConnection:2", "203.0.113.55", func(f *fakeIGDServer) {
		f.addAnyReturnsZero = true
	})
	p := newNativeProvider(nativeConfig{
		localAddr:     loopbackLocal,
		igdURLs:       []*url.URL{igd.url},
		disablePCP:    true,
		disableNATPMP: true,
	})
	m, err := p.Open(context.Background(), Request{
		Protocol:     UDP,
		InternalPort: 7777,
		Lifetime:     time.Hour,
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer m.Close()

	if got, want := m.External(), netip.MustParseAddrPort("203.0.113.55:7777"); got != want {
		t.Fatalf("External() = %v, want %v", got, want)
	}
	actions := igd.snapshotActions()
	if !containsString(actions, "AddAnyPortMapping") || !containsString(actions, "AddPortMapping") {
		t.Fatalf("expected AddAnyPortMapping fallback to AddPortMapping, got %v", actions)
	}
}

func TestUDPExchangeImmediateCancel(t *testing.T) {
	blackhole, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer blackhole.Close()
	bhPort := uint16(blackhole.LocalAddr().(*net.UDPAddr).Port)

	// With an hour between retransmissions, only cancellation closing the socket can end the read, so the result does not depend on how fast the machine is.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- udpExchangeRetry(ctx, netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), bhPort), []byte{0, 0}, time.Hour, func([]byte) (bool, error) {
			return false, nil
		})
	}()

	// Cancel once the request is on the wire, while the exchange waits for a reply.
	if _, _, err := blackhole.ReadFromUDP(make([]byte, 16)); err != nil {
		t.Fatalf("read request: %v", err)
	}
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("udpExchange err = %v, want context.Canceled", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("udpExchange did not unblock on cancel")
	}
}

func TestStepTimeoutBudgetReservesTimeForUPnP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout)
	defer cancel()

	cfg := nativeConfig{}
	pcpCtx, pcpCancel := stepTimeout(ctx, remainingSteps(cfg, true, true), maxStepUDPTimeout)
	defer pcpCancel()
	pcpDL, _ := pcpCtx.Deadline()
	pcpBudget := time.Until(pcpDL)

	natCtx, natCancel := stepTimeout(ctx, remainingSteps(cfg, false, true), maxStepUDPTimeout)
	defer natCancel()
	natDL, _ := natCtx.Deadline()
	natBudget := time.Until(natDL)

	// PCP + NAT-PMP together must leave > 2.5s for UPnP IGD (2s SSDP + HTTP/SOAP).
	if remainingForUPnP := DefaultTimeout - pcpBudget - natBudget; remainingForUPnP < 3*time.Second {
		t.Fatalf("UPnP budget = %v (pcp=%v, natpmp=%v), want >= 3s", remainingForUPnP, pcpBudget, natBudget)
	}
}

func TestParseWindowsIPForwardTable(t *testing.T) {
	buildRow := func(dest, mask [4]byte, nextHop [4]byte, routeType, metric uint32) []byte {
		row := make([]byte, mibIPForwardRowSize)
		copy(row[0:4], dest[:])
		copy(row[4:8], mask[:])
		copy(row[12:16], nextHop[:])
		binary.LittleEndian.PutUint32(row[20:24], routeType)
		binary.LittleEndian.PutUint32(row[36:40], metric)
		return row
	}

	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint32(5))
	// Non-default route (ignored).
	buf.Write(buildRow([4]byte{192, 168, 1, 0}, [4]byte{255, 255, 255, 0}, [4]byte{192, 168, 1, 1}, 4, 1))
	// Invalid default route with lowest metric (must be skipped).
	buf.Write(buildRow([4]byte{}, [4]byte{}, [4]byte{10, 0, 0, 254}, windowsRouteTypeInvalid, 1))
	// Loopback default route (must be skipped).
	buf.Write(buildRow([4]byte{}, [4]byte{}, [4]byte{127, 0, 0, 1}, 4, 2))
	// Valid default route with higher metric.
	buf.Write(buildRow([4]byte{}, [4]byte{}, [4]byte{192, 168, 1, 1}, 4, 50))
	// Valid default route with lower metric (must win).
	buf.Write(buildRow([4]byte{}, [4]byte{}, [4]byte{10, 0, 0, 1}, 4, 20))

	gw, err := parseWindowsIPForwardTable(buf.Bytes())
	if err != nil {
		t.Fatalf("parseWindowsIPForwardTable: %v", err)
	}
	if want := netip.MustParseAddr("10.0.0.1"); gw != want {
		t.Fatalf("gateway = %v, want %v", gw, want)
	}

	// Malformed header claiming more entries than bytes available must not panic.
	var hugeCount [4]byte
	binary.LittleEndian.PutUint32(hugeCount[:], 0xffffffff)
	if _, err := parseWindowsIPForwardTable(hugeCount[:]); !errors.Is(err, ErrNoGateway) {
		t.Fatalf("oversized count err = %v, want ErrNoGateway", err)
	}
}

func TestUPnPRejectsUnsafeLocationsAndPivots(t *testing.T) {
	urlCases := []struct {
		raw           string
		allowLoopback bool
		wantOK        bool
	}{
		{"http://192.168.1.1:5000/rootDesc.xml", false, true},
		{"http://10.0.0.1/desc.xml", false, true},
		{"http://[fe80::1%25en0]:5000/desc.xml", false, true},
		{"http://127.0.0.1:5000/desc.xml", false, false},
		{"http://127.0.0.1:5000/desc.xml", true, true},
		{"http://[::1]:5000/desc.xml", false, false},
		{"http://169.254.169.254/latest/meta-data/", false, false},
		{"http://169.254.169.254/latest/meta-data/", true, false},
		{"http://[fd00:ec2::254]/latest/meta-data/", false, false},
		{"http://8.8.8.8/desc.xml", false, false},
		{"http://8.8.8.8/desc.xml", true, false},
		{"https://192.168.1.1/desc.xml", false, false},
		{"file:///etc/passwd", false, false},
		{"http://user@192.168.1.1/desc.xml", false, false},
	}
	for _, tc := range urlCases {
		u, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatalf("parse %q: %v", tc.raw, err)
		}
		got := validateIGDURL(u, tc.allowLoopback) == nil
		if got != tc.wantOK {
			t.Errorf("validateIGDURL(%q, allowLoopback=%v) = %v, want %v", tc.raw, tc.allowLoopback, got, tc.wantOK)
		}
	}

	t.Run("rejects_urlbase_pivot", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = io.WriteString(w, `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
  <URLBase>http://169.254.169.254/</URLBase>
  <device>
    <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:2</deviceType>
    <serviceList>
      <service>
        <serviceType>urn:schemas-upnp-org:service:WANIPConnection:2</serviceType>
        <controlURL>/ctl/IPConn</controlURL>
      </service>
    </serviceList>
  </device>
</root>`)
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL + "/rootDesc.xml")
		p := newNativeProvider(nativeConfig{
			localAddr:     loopbackLocal,
			igdURLs:       []*url.URL{u},
			disablePCP:    true,
			disableNATPMP: true,
		})
		if _, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}); !errors.Is(err, ErrNoGateway) {
			t.Fatalf("Open err = %v, want ErrNoGateway", err)
		}
	})

	t.Run("rejects_controlurl_pivot", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = io.WriteString(w, `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
  <device>
    <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
    <serviceList>
      <service>
        <serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType>
        <controlURL>http://169.254.169.254/latest/meta-data/</controlURL>
      </service>
    </serviceList>
  </device>
</root>`)
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL + "/rootDesc.xml")
		p := newNativeProvider(nativeConfig{
			localAddr:     loopbackLocal,
			igdURLs:       []*url.URL{u},
			disablePCP:    true,
			disableNATPMP: true,
		})
		if _, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}); !errors.Is(err, ErrNoGateway) {
			t.Fatalf("Open err = %v, want ErrNoGateway", err)
		}
	})

	t.Run("rejects_http_redirect", func(t *testing.T) {
		target := startFakeIGDServer(t, "urn:schemas-upnp-org:service:WANIPConnection:1", "203.0.113.55", nil)
		redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.url.String(), http.StatusFound)
		}))
		defer redir.Close()
		u, _ := url.Parse(redir.URL + "/rootDesc.xml")
		p := newNativeProvider(nativeConfig{
			localAddr:     loopbackLocal,
			igdURLs:       []*url.URL{u},
			disablePCP:    true,
			disableNATPMP: true,
		})
		if _, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}); !errors.Is(err, ErrNoGateway) {
			t.Fatalf("Open err = %v, want ErrNoGateway", err)
		}
	})
}

func TestUPnPRejectsOversizedXMLAndSOAPResponses(t *testing.T) {
	t.Run("oversized_root_desc", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = io.WriteString(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device><friendlyName>`)
			_, _ = w.Write(bytes.Repeat([]byte("A"), maxUPnPResponseBytes+1024))
			_, _ = io.WriteString(w, `</friendlyName></device></root>`)
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL + "/rootDesc.xml")
		p := newNativeProvider(nativeConfig{
			localAddr:     loopbackLocal,
			igdURLs:       []*url.URL{u},
			disablePCP:    true,
			disableNATPMP: true,
		})
		if _, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}); !errors.Is(err, ErrNoGateway) {
			t.Fatalf("Open err = %v, want ErrNoGateway", err)
		}
	})

	t.Run("oversized_soap_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/rootDesc.xml" {
				w.Header().Set("Content-Type", "text/xml; charset=utf-8")
				_, _ = io.WriteString(w, `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
  <device>
    <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
    <serviceList>
      <service>
        <serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType>
        <controlURL>/ctl/IPConn</controlURL>
      </service>
    </serviceList>
  </device>
</root>`)
				return
			}
			w.Header().Set("Content-Type", "text/xml; charset=utf-8")
			_, _ = io.WriteString(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetExternalIPAddressResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"><NewExternalIPAddress>`)
			_, _ = w.Write(bytes.Repeat([]byte("1"), maxUPnPResponseBytes+1024))
			_, _ = io.WriteString(w, `</NewExternalIPAddress></u:GetExternalIPAddressResponse></s:Body></s:Envelope>`)
		}))
		defer srv.Close()
		u, _ := url.Parse(srv.URL + "/rootDesc.xml")
		p := newNativeProvider(nativeConfig{
			localAddr:     loopbackLocal,
			igdURLs:       []*url.URL{u},
			disablePCP:    true,
			disableNATPMP: true,
		})
		if _, err := p.Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}); !errors.Is(err, ErrNoGateway) {
			t.Fatalf("Open err = %v, want ErrNoGateway", err)
		}
	})
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
