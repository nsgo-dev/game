//go:build unix

package gameserver

import (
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
	fds, readyFD := parseInheritedEnv(9999, 4242, func(k string) string { return env[k] })
	if readyFD != 5 {
		t.Fatalf("readyFD = %d, want 5", readyFD)
	}
	if len(fds) != 2 || fds["health"] != 3 || fds["ws"] != 4 {
		t.Fatalf("fds = %v, want map[health:3 ws:4]", fds)
	}

	// Wrong PPID ignores parent handoff and falls through to systemd (matching PID).
	fds, readyFD = parseInheritedEnv(9999, 1111, func(k string) string { return env[k] })
	if readyFD != -1 {
		t.Fatalf("fallback readyFD = %d, want -1", readyFD)
	}
	if len(fds) != 1 || fds["ignored"] != 3 {
		t.Fatalf("fallback fds = %v, want map[ignored:3]", fds)
	}
}

func TestParseInheritedEnvSystemd(t *testing.T) {
	t.Run("named", func(t *testing.T) {
		env := map[string]string{
			systemdEnvPID:     "777",
			systemdEnvFDs:     "2",
			systemdEnvFDNames: "ws:health",
		}
		fds, readyFD := parseInheritedEnv(777, 1, func(k string) string { return env[k] })
		if readyFD != -1 {
			t.Fatalf("readyFD = %d, want -1", readyFD)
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
		fds, readyFD := parseInheritedEnv(777, 1, func(k string) string { return env[k] })
		if readyFD != -1 {
			t.Fatalf("readyFD = %d, want -1", readyFD)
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
		fds, readyFD := parseInheritedEnv(777, 1, func(k string) string { return env[k] })
		if readyFD != -1 || len(fds) != 0 {
			t.Fatalf("got fds=%v readyFD=%d, want empty/-1", fds, readyFD)
		}
	})

	t.Run("mismatched FDNames count ignored", func(t *testing.T) {
		env := map[string]string{
			systemdEnvPID:     "777",
			systemdEnvFDs:     "2",
			systemdEnvFDNames: "ws",
		}
		fds, readyFD := parseInheritedEnv(777, 1, func(k string) string { return env[k] })
		if readyFD != -1 || len(fds) != 0 {
			t.Fatalf("got fds=%v readyFD=%d, want empty/-1", fds, readyFD)
		}
	})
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
