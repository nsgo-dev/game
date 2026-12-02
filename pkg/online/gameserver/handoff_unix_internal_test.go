//go:build unix

package gameserver

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestParseInheritedEnvParentHandoff(t *testing.T) {
	env := map[string]string{
		handoffEnvPPID:    "4242",
		handoffEnvFDs:     "health,ws",
		handoffEnvReadyFD: "5",
		systemdEnvPID:     "9999",
		systemdEnvFDs:     "1",
		systemdEnvFDNames: "ignored",
	}
	fds, extra, readyFD := parseInheritedEnv(9999, 4242, func(k string) string { return env[k] })
	if readyFD != 5 {
		t.Fatalf("readyFD = %d, want 5", readyFD)
	}
	if len(extra) != 0 {
		t.Fatalf("extra = %v, want empty", extra)
	}
	if len(fds) != 2 || fds["health"] != 3 || fds["ws"] != 4 {
		t.Fatalf("fds = %v, want map[health:3 ws:4]", fds)
	}

	// Wrong PPID ignores parent handoff and falls through to systemd (matching PID).
	fds, extra, readyFD = parseInheritedEnv(9999, 1111, func(k string) string { return env[k] })
	if readyFD != -1 || len(extra) != 0 {
		t.Fatalf("fallback readyFD = %d extra = %v, want -1 / empty", readyFD, extra)
	}
	if len(fds) != 1 || fds["ignored"] != 3 {
		t.Fatalf("fallback fds = %v, want map[ignored:3]", fds)
	}
}

func TestParseInheritedEnvValidationAndExtraFDs(t *testing.T) {
	t.Run("duplicate and invalid handoff names tracked for cleanup", func(t *testing.T) {
		env := map[string]string{
			handoffEnvPPID:    "4242",
			handoffEnvFDs:     "ws,ws,bad:name,health",
			handoffEnvReadyFD: "7",
		}
		fds, extra, readyFD := parseInheritedEnv(9999, 4242, func(k string) string { return env[k] })
		if len(fds) != 2 || fds["ws"] != 3 || fds["health"] != 6 {
			t.Fatalf("fds = %v, want map[ws:3 health:6]", fds)
		}
		if !slices.Equal(extra, []int{4, 5}) {
			t.Fatalf("extra = %v, want [4 5]", extra)
		}
		if readyFD != 7 {
			t.Fatalf("readyFD = %d, want 7", readyFD)
		}
	})

	t.Run("malformed, colliding, or OOB readyFD rejected", func(t *testing.T) {
		for _, badReady := range []string{"-1", "0", "2", "3", "4", "999999", "notanint"} {
			env := map[string]string{
				handoffEnvPPID:    "4242",
				handoffEnvFDs:     "health,ws", // fds 3, 4
				handoffEnvReadyFD: badReady,
			}
			_, _, readyFD := parseInheritedEnv(9999, 4242, func(k string) string { return env[k] })
			if readyFD != -1 {
				t.Fatalf("readyFD for %q = %d, want -1", badReady, readyFD)
			}
		}
	})

	t.Run("oversized handoff FD list rejected", func(t *testing.T) {
		names := strings.Repeat("a,", maxInheritedFDs+1) + "b"
		env := map[string]string{
			handoffEnvPPID:    "4242",
			handoffEnvFDs:     names,
			handoffEnvReadyFD: "3",
		}
		fds, extra, _ := parseInheritedEnv(9999, 4242, func(k string) string { return env[k] })
		if len(fds) != 0 || len(extra) != 0 {
			t.Fatalf("oversized list produced fds=%d extra=%d, want 0/0", len(fds), len(extra))
		}
	})
}

func TestParseInheritedEnvSystemd(t *testing.T) {
	t.Run("named", func(t *testing.T) {
		env := map[string]string{
			systemdEnvPID:     "777",
			systemdEnvFDs:     "2",
			systemdEnvFDNames: "ws:health",
		}
		fds, extra, readyFD := parseInheritedEnv(777, 1, func(k string) string { return env[k] })
		if readyFD != -1 || len(extra) != 0 {
			t.Fatalf("readyFD = %d extra = %v, want -1 / empty", readyFD, extra)
		}
		if len(fds) != 2 || fds["ws"] != 3 || fds["health"] != 4 {
			t.Fatalf("fds = %v, want map[ws:3 health:4]", fds)
		}
	})

	t.Run("single unnamed", func(t *testing.T) {
		env := map[string]string{
			systemdEnvPID: "777",
			systemdEnvFDs: "1",
		}
		fds, extra, readyFD := parseInheritedEnv(777, 1, func(k string) string { return env[k] })
		if readyFD != -1 || len(extra) != 0 {
			t.Fatalf("readyFD = %d extra = %v, want -1 / empty", readyFD, extra)
		}
		if len(fds) != 1 || fds[""] != 3 {
			t.Fatalf("fds = %v, want map[:3]", fds)
		}
	})

	t.Run("wrong PID ignored", func(t *testing.T) {
		env := map[string]string{
			systemdEnvPID:     "888",
			systemdEnvFDs:     "1",
			systemdEnvFDNames: "ws",
		}
		fds, extra, readyFD := parseInheritedEnv(777, 1, func(k string) string { return env[k] })
		if readyFD != -1 || len(fds) != 0 || len(extra) != 0 {
			t.Fatalf("got fds=%v extra=%v readyFD=%d, want empty/empty/-1", fds, extra, readyFD)
		}
	})

	t.Run("mismatched FDNames count tracked in extraFDs", func(t *testing.T) {
		env := map[string]string{
			systemdEnvPID:     "777",
			systemdEnvFDs:     "2",
			systemdEnvFDNames: "ws",
		}
		fds, extra, readyFD := parseInheritedEnv(777, 1, func(k string) string { return env[k] })
		if readyFD != -1 || len(fds) != 0 || !slices.Equal(extra, []int{3, 4}) {
			t.Fatalf("got fds=%v extra=%v readyFD=%d, want empty/[3 4]/-1", fds, extra, readyFD)
		}
	})

	t.Run("duplicate and empty FDNames tracked in extraFDs", func(t *testing.T) {
		env := map[string]string{
			systemdEnvPID:     "777",
			systemdEnvFDs:     "3",
			systemdEnvFDNames: "ws::ws",
		}
		fds, extra, readyFD := parseInheritedEnv(777, 1, func(k string) string { return env[k] })
		if readyFD != -1 || len(fds) != 1 || fds["ws"] != 3 || !slices.Equal(extra, []int{4, 5}) {
			t.Fatalf("got fds=%v extra=%v readyFD=%d, want map[ws:3]/[4 5]/-1", fds, extra, readyFD)
		}
	})
}

func TestRawFDWithoutBlockingRejectsNilAndClosedFile(t *testing.T) {
	if _, err := rawFDWithoutBlocking(nil); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("rawFDWithoutBlocking(nil) err = %v, want os.ErrInvalid", err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	_ = r.Close()
	if _, err := rawFDWithoutBlocking(r); err == nil {
		t.Fatal("rawFDWithoutBlocking(closed) succeeded, want error")
	}
}

func TestWaitReadyHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitReady(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("waitReady(canceled, nil) = %v, want context.Canceled", err)
	}
	if err := waitReady(ctx, func() bool { return true }); !errors.Is(err, context.Canceled) {
		t.Fatalf("waitReady(canceled, true) = %v, want context.Canceled", err)
	}
}

func TestBuildHandoffEnvReplacesProtocolVars(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		handoffEnvPPID + "=10",
		handoffEnvFDs + "=old",
		handoffEnvReadyFD + "=9",
		systemdEnvPID + "=10",
		systemdEnvFDs + "=1",
		systemdEnvFDNames + "=old",
		"APP_FLAG=1",
	}
	got := buildHandoffEnv(base, 200, []string{"health", "ws"}, 5)
	gotMap := make(map[string]int)
	vals := make(map[string]string)
	for _, kv := range got {
		for i := range len(kv) {
			if kv[i] == '=' {
				k, v := kv[:i], kv[i+1:]
				gotMap[k]++
				vals[k] = v
				break
			}
		}
	}
	for _, stripped := range []string{systemdEnvPID, systemdEnvFDs, systemdEnvFDNames} {
		if gotMap[stripped] != 0 {
			t.Fatalf("%s was not stripped: %v", stripped, got)
		}
	}
	if vals[handoffEnvPPID] != "200" || gotMap[handoffEnvPPID] != 1 {
		t.Fatalf("PPID = %q (count=%d)", vals[handoffEnvPPID], gotMap[handoffEnvPPID])
	}
	if vals[handoffEnvFDs] != "health,ws" || gotMap[handoffEnvFDs] != 1 {
		t.Fatalf("FDs = %q (count=%d)", vals[handoffEnvFDs], gotMap[handoffEnvFDs])
	}
	if vals[handoffEnvReadyFD] != "5" || gotMap[handoffEnvReadyFD] != 1 {
		t.Fatalf("ReadyFD = %q (count=%d)", vals[handoffEnvReadyFD], gotMap[handoffEnvReadyFD])
	}
	if vals["APP_FLAG"] != "1" || vals["PATH"] != "/usr/bin" {
		t.Fatalf("non-handoff env vars altered: %v", vals)
	}
}
