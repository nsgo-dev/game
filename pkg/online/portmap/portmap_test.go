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
	SetProvider(nil)
	if _, err := Open(context.Background(), Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("default Open err = %v, want ErrUnsupported", err)
	}
}

func TestSetProviderWhileOpening(t *testing.T) {
	t.Cleanup(func() { SetProvider(nil) })
	req := Request{Protocol: UDP, InternalPort: 7777, Lifetime: time.Hour}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			SetProvider(fakeProvider{mapping: &fakeMapping{}})
			SetProvider(nil)
		}
	}()
	for range 200 {
		if _, err := Open(context.Background(), req); err != nil && !errors.Is(err, ErrUnsupported) {
			t.Fatalf("Open = %v", err)
		}
	}
	<-done
}

type fakeProvider struct{ mapping Mapping }

func (p fakeProvider) Open(context.Context, Request) (Mapping, error) { return p.mapping, nil }

type fakeMapping struct{ addr netip.AddrPort }

func (m *fakeMapping) External() netip.AddrPort  { return m.addr }
func (*fakeMapping) Protocol() Protocol          { return UDP }
func (*fakeMapping) InternalPort() uint16        { return 7777 }
func (*fakeMapping) Renew(context.Context) error { return nil }
func (*fakeMapping) Close() error                { return nil }
