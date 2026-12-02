package portmap

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"
)

func TestRequestValidation(t *testing.T) {
	valid := Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := UDP.String(); got != "UDP" {
		t.Fatalf("UDP.String() = %q, want UDP", got)
	}
	if got := TCP.String(); got != "TCP" {
		t.Fatalf("TCP.String() = %q, want TCP", got)
	}
	if got := Protocol(9).String(); got != "Protocol(9)" {
		t.Fatalf("Protocol(9).String() = %q, want Protocol(9)", got)
	}
	for _, req := range []Request{{}, {Protocol: 9, InternalPort: 1, Lifetime: time.Hour}, {Protocol: UDP, InternalPort: 1}, {Protocol: UDP, Lifetime: time.Hour}} {
		if err := req.Validate(); err == nil {
			t.Fatalf("Validate(%+v) accepted", req)
		}
	}
}

func TestOpenDelegatesToProvider(t *testing.T) {
	t.Cleanup(func() { SetProvider(nil) })
	expected := &fakeMapping{addr: netip.MustParseAddrPort("203.0.113.7:7777")}
	SetProvider(fakeProvider{mapping: expected})
	got, err := Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	if err != nil || got != expected {
		t.Fatalf("Open = %v, %v", got, err)
	}

	// Restoring nil resets to the target default provider.
	SetProvider(nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = Open(ctx, Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour})
	if !errors.Is(err, context.Canceled) && !errors.Is(err, ErrUnsupported) {
		t.Fatalf("default Open with canceled ctx = %v, want context.Canceled or ErrUnsupported", err)
	}
}

func TestSetProviderWhileOpening(t *testing.T) {
	t.Cleanup(func() { SetProvider(nil) })
	req := Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}
	SetProvider(unsupportedProvider{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			SetProvider(fakeProvider{mapping: &fakeMapping{}})
			SetProvider(unsupportedProvider{})
		}
	}()
	for range 200 {
		if _, err := Open(context.Background(), req); err != nil && !errors.Is(err, ErrUnsupported) {
			t.Fatalf("Open = %v", err)
		}
	}
	<-done
}

func TestIsPublicExternalAddr(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{"203.0.113.7", true},
		{"198.51.100.42", true},
		{"8.8.8.8", true},
		{"100.63.255.255", true},
		{"100.128.0.1", true},
		{"::ffff:203.0.113.7", true},
		{"2001:db8::1", true},
		{"2606:4700:4700::1111", true},

		// RFC 1918 private
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"172.31.255.254", false},
		{"192.168.1.1", false},
		{"::ffff:192.168.1.1", false},
		// RFC 6598 CGNAT
		{"100.64.0.1", false},
		{"100.100.20.30", false},
		{"100.127.255.254", false},
		{"::ffff:100.64.0.1", false},
		// Special / non-routable
		{"0.0.0.0", false},
		{"0.1.2.3", false},
		{"127.0.0.1", false},
		{"169.254.1.1", false},
		{"192.0.0.1", false},
		{"198.18.0.1", false},
		{"224.0.0.1", false},
		{"240.0.0.1", false},
		{"255.255.255.255", false},
		{"::", false},
		{"::1", false},
		{"fc00::1", false},
		{"fd12:3456::1", false},
		{"fe80::1", false},
		{"fe80::1%eth0", false},
		{"2001:db8::1%eth0", false},
		{"ff02::1", false},
	}
	for _, tc := range tests {
		addr := netip.MustParseAddr(tc.addr)
		if got := isPublicExternalAddr(addr); got != tc.want {
			t.Errorf("isPublicExternalAddr(%s) = %v, want %v", tc.addr, got, tc.want)
		}
	}
	if isPublicExternalAddr(netip.Addr{}) {
		t.Error("isPublicExternalAddr(invalid) = true, want false")
	}
}

type fakeProvider struct{ mapping Mapping }

func (p fakeProvider) Open(context.Context, Request) (Mapping, error) { return p.mapping, nil }

type fakeMapping struct{ addr netip.AddrPort }

func (m *fakeMapping) External() netip.AddrPort  { return m.addr }
func (*fakeMapping) Protocol() Protocol          { return UDP }
func (*fakeMapping) InternalPort() uint16        { return 7777 }
func (*fakeMapping) Renew(context.Context) error { return nil }
func (*fakeMapping) Close() error                { return nil }
