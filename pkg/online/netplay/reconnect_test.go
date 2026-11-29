package netplay

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestReconnectSupervisor(t *testing.T) {
	s := &ReconnectSupervisor{MaxAttempts: 3, BaseDelay: time.Nanosecond}
	n := 0
	e := s.Run(context.Background(), func(context.Context) error {
		n++
		if n < 2 {
			return context.Canceled
		}
		return nil
	})
	if e != nil || s.State != StateConnected || s.Attempts != 2 {
		t.Fatal(e, s)
	}
}

func TestReconnectSupervisorRejectsNilConnect(t *testing.T) {
	var s ReconnectSupervisor
	if err := s.Run(context.Background(), nil); !errors.Is(err, ErrReconnectNil) {
		t.Fatalf("Run(nil) = %v, want ErrReconnectNil", err)
	}
}

func TestReconnectSupervisorReturnsLastErrorAndRestartsCount(t *testing.T) {
	errDial := errors.New("dial refused")
	s := &ReconnectSupervisor{MaxAttempts: 2, BaseDelay: time.Nanosecond}
	calls := 0
	fail := func(context.Context) error { calls++; return errDial }
	if err := s.Run(context.Background(), fail); !errors.Is(err, errDial) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run = %v, want the last connect error", err)
	}
	if s.State != StateFailed || s.Attempts != 2 || calls != 2 {
		t.Fatalf("after exhaustion: state=%v attempts=%d calls=%d", s.State, s.Attempts, calls)
	}
	// A later Run gets its full budget again instead of returning without calling connect.
	if err := s.Run(context.Background(), fail); !errors.Is(err, errDial) || calls != 4 {
		t.Fatalf("second Run = %v after %d calls, want 4 calls", err, calls)
	}
}

func TestReconnectSupervisorStopsOnCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := &ReconnectSupervisor{MaxAttempts: 3, BaseDelay: time.Nanosecond}
	called := false
	if err := s.Run(ctx, func(context.Context) error { called = true; return nil }); !errors.Is(err, context.Canceled) || called || s.State != StateFailed {
		t.Fatalf("Run on canceled ctx = %v called=%v state=%v", err, called, s.State)
	}
}
