package gameserver

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"
)

// ErrUpgradeUnsupported is returned by Handoff.Upgrade on platforms that do not
// support passing listening file descriptors across exec (such as Windows and
// WebAssembly).
var ErrUpgradeUnsupported = errors.New("gameserver: graceful upgrade is unsupported on this platform")

// ErrUpgradeInProgress is returned when Upgrade is called while another Upgrade
// on the same Handoff is still waiting for its child process.
var ErrUpgradeInProgress = errors.New("gameserver: graceful upgrade already in progress")

const (
	handoffEnvPPID    = "NSGO_HANDOFF_PPID"
	handoffEnvFDs     = "NSGO_HANDOFF_FDS"
	handoffEnvReadyFD = "NSGO_HANDOFF_READY_FD"

	systemdEnvPID     = "LISTEN_PID"
	systemdEnvFDs     = "LISTEN_FDS"
	systemdEnvFDNames = "LISTEN_FDNAMES"

	firstInheritedFD = 3
	maxInheritedFDs  = 1024
	handoffReadyMsg  = "ready\n"
	readyPollStep    = 5 * time.Millisecond
)

// Handoff coordinates zero-downtime dedicated server restarts on Unix by
// passing open TCP or Unix listeners to a newly started replacement process and
// waiting until that child reports ready.
//
// At startup a server calls Inherited(name) for each listener before falling
// back to net.Listen, starts accepting traffic, and calls SignalReady so its
// parent knows it may stop accepting and drain its active rooms. On SIGUSR2
// (or another operator trigger) the parent calls Upgrade; if the replacement
// exits early or fails to signal ready before ctx ends, Upgrade returns an
// error and leaves the parent's listeners untouched and serving.
//
// UDP sockets are not handed off: two processes reading one datagram socket
// split packets at random. For UDP restarts, start the replacement on a fresh
// port and send new rooms there.
type Handoff struct {
	// Listeners maps logical names (such as "ws" or "health") to open
	// listeners passed to the replacement process. Each listener must implement
	// File() (*os.File, error), as *net.TCPListener and *net.UnixListener do.
	// Names must be non-empty and must not contain ',', ':', '=', '\r', or '\n'.
	Listeners map[string]net.Listener

	// Ready reports whether the current process is ready to serve traffic.
	// SignalReady waits for Ready (when non-nil) to return true before
	// notifying the parent process.
	Ready func() bool

	// Executable, when non-empty, overrides os.Executable() as the binary
	// executed by Upgrade.
	Executable string

	// Args, when non-nil, overrides os.Args[1:] passed to the replacement
	// process.
	Args []string

	// Env, when non-nil, overrides os.Environ() as the base environment passed
	// to the replacement process. Handoff protocol variables are always set by
	// Upgrade, replacing any inherited values.
	Env []string

	// Dir, when non-empty, sets the working directory of the replacement
	// process.
	Dir string

	mu        sync.Mutex
	upgrading bool
}

func waitReady(ctx context.Context, ready func() bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if ready == nil || ready() {
		return nil
	}
	ticker := time.NewTicker(readyPollStep)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if ready() {
				return nil
			}
		}
	}
}

func validHandoffName(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		switch name[i] {
		case ',', ':', '=', '\r', '\n', 0:
			return false
		}
	}
	return true
}
