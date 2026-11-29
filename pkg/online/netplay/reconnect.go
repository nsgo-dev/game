package netplay

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

// ErrReconnectNil reports a supervisor run without a connection function.
var ErrReconnectNil = errors.New("netplay: nil reconnect function")

// ReconnectState reports the supervisor's current connection phase.
type ReconnectState uint8

const (
	// StateConnected reports that connect succeeded.
	StateConnected ReconnectState = iota
	// StateReconnecting reports that another attempt will follow a backoff.
	StateReconnecting
	// StateFailed reports that retries ended or the context was canceled.
	StateFailed
)

// ReconnectSupervisor retries a connection function with bounded exponential backoff according to MaxAttempts and BaseDelay. Run blocks, so call it from its own goroutine to keep the game loop stepping; State and Attempts are written by Run without synchronization, so read them only after Run returns.
type ReconnectSupervisor struct {
	// MaxAttempts is the number of calls to connect, five when zero or negative.
	MaxAttempts int
	// BaseDelay is the initial backoff, 250 milliseconds when zero or negative.
	BaseDelay time.Duration
	// State is the latest connection phase.
	State ReconnectState
	// Attempts is the number of completed attempts.
	Attempts int
}

// Run calls connect until it succeeds, the context ends or MaxAttempts calls have failed, waiting a capped exponential backoff with jitter between failures. Each Run counts attempts from zero. It returns nil after a successful connect, ctx.Err() when the context ends first, and the last connect error, wrapped, when every attempt failed.
func (s *ReconnectSupervisor) Run(ctx context.Context, connect func(context.Context) error) error {
	if s == nil || connect == nil {
		if connect == nil {
			return ErrReconnectNil
		}
		return context.Canceled
	}
	if s.MaxAttempts <= 0 {
		s.MaxAttempts = 5
	}
	if s.BaseDelay <= 0 {
		s.BaseDelay = 250 * time.Millisecond
	}
	s.Attempts = 0
	var last error
	for s.Attempts < s.MaxAttempts {
		if err := ctx.Err(); err != nil {
			s.State = StateFailed
			return err
		}
		s.Attempts++
		if last = connect(ctx); last == nil {
			s.State = StateConnected
			return nil
		}
		if s.Attempts >= s.MaxAttempts {
			break
		}
		s.State = StateReconnecting
		d := s.BaseDelay * time.Duration(1<<minInt(s.Attempts-1, 5))
		d += time.Duration(rand.Float64() * float64(s.BaseDelay))
		timer := time.NewTimer(d)
		select {
		case <-ctx.Done():
			timer.Stop()
			s.State = StateFailed
			return ctx.Err()
		case <-timer.C:
		}
	}
	s.State = StateFailed
	return fmt.Errorf("netplay: reconnect gave up after %d attempts: %w", s.Attempts, last)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
