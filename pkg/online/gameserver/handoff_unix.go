//go:build unix

package gameserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type listenerFiler interface {
	File() (*os.File, error)
}

type inheritedState struct {
	inited    bool
	listeners map[string]int
	extraFDs  []int
	readyFD   int
}

var (
	inheritedMu sync.Mutex
	inherited   = inheritedState{readyFD: -1}
)

// parseInheritedEnv resolves inherited listener descriptors, any unclaimed
// inherited descriptors that still need FD_CLOEXEC/close hygiene, and an
// optional ready-signal descriptor from either the parent Handoff protocol
// (NSGO_HANDOFF_PPID / NSGO_HANDOFF_FDS / NSGO_HANDOFF_READY_FD) or systemd
// socket activation (LISTEN_PID / LISTEN_FDS / LISTEN_FDNAMES).
func parseInheritedEnv(pid, ppid int, getenv func(string) string) (listeners map[string]int, extraFDs []int, readyFD int) {
	readyFD = -1

	if rawPPID := getenv(handoffEnvPPID); rawPPID != "" {
		if wantPPID, err := strconv.Atoi(rawPPID); err == nil && wantPPID > 0 && wantPPID == ppid {
			listeners = make(map[string]int)
			numListenerFDs := 0
			if rawFDs := getenv(handoffEnvFDs); rawFDs != "" {
				names := strings.Split(rawFDs, ",")
				if len(names) <= maxInheritedFDs {
					numListenerFDs = len(names)
					for i, name := range names {
						fd := firstInheritedFD + i
						if !validHandoffName(name) {
							extraFDs = append(extraFDs, fd)
							continue
						}
						if _, exists := listeners[name]; !exists {
							listeners[name] = fd
						} else {
							extraFDs = append(extraFDs, fd)
						}
					}
				}
			}
			if rawReady := getenv(handoffEnvReadyFD); rawReady != "" {
				if fd, err := strconv.Atoi(rawReady); err == nil &&
					fd >= firstInheritedFD+numListenerFDs &&
					fd <= firstInheritedFD+maxInheritedFDs {
					readyFD = fd
				}
			}
			return listeners, extraFDs, readyFD
		}
	}

	if rawPID := getenv(systemdEnvPID); rawPID != "" {
		if wantPID, err := strconv.Atoi(rawPID); err == nil && wantPID > 0 && wantPID == pid {
			n, err := strconv.Atoi(getenv(systemdEnvFDs))
			if err != nil || n <= 0 || n > maxInheritedFDs {
				return nil, nil, -1
			}
			listeners = make(map[string]int, n)
			rawNames := getenv(systemdEnvFDNames)
			if rawNames != "" {
				parts := strings.Split(rawNames, ":")
				if len(parts) == n {
					for i, name := range parts {
						fd := firstInheritedFD + i
						if name == "" {
							extraFDs = append(extraFDs, fd)
							continue
						}
						if _, exists := listeners[name]; !exists {
							listeners[name] = fd
						} else {
							extraFDs = append(extraFDs, fd)
						}
					}
				} else {
					for i := range n {
						extraFDs = append(extraFDs, firstInheritedFD+i)
					}
				}
			} else if n == 1 {
				listeners[""] = firstInheritedFD
			} else {
				for i := range n {
					extraFDs = append(extraFDs, firstInheritedFD+i)
				}
			}
			return listeners, extraFDs, -1
		}
	}

	return nil, nil, -1
}

func initInheritedLocked() {
	if inherited.inited {
		return
	}
	inherited.inited = true
	fds, extraFDs, readyFD := parseInheritedEnv(os.Getpid(), os.Getppid(), os.Getenv)
	for _, fd := range fds {
		syscall.CloseOnExec(fd)
	}
	for _, fd := range extraFDs {
		syscall.CloseOnExec(fd)
	}
	if readyFD >= 0 {
		syscall.CloseOnExec(readyFD)
	}
	inherited.listeners = fds
	inherited.extraFDs = extraFDs
	inherited.readyFD = readyFD

	_ = os.Unsetenv(handoffEnvPPID)
	_ = os.Unsetenv(handoffEnvFDs)
	_ = os.Unsetenv(handoffEnvReadyFD)
	_ = os.Unsetenv(systemdEnvPID)
	_ = os.Unsetenv(systemdEnvFDs)
	_ = os.Unsetenv(systemdEnvFDNames)
}

// Inherited returns a listener passed to this process by a parent Handoff.Upgrade
// or by systemd socket activation (LISTEN_PID / LISTEN_FDS / LISTEN_FDNAMES).
//
// Each named listener can be claimed at most once; subsequent calls for the
// same name return (nil, false). For an unnamed single systemd socket
// (LISTEN_FDS=1 with empty LISTEN_FDNAMES), pass name "". Inherited sets
// FD_CLOEXEC on every inherited descriptor so they do not leak into unrelated
// child processes.
func Inherited(name string) (net.Listener, bool) {
	inheritedMu.Lock()
	initInheritedLocked()
	fd, ok := inherited.listeners[name]
	if ok {
		delete(inherited.listeners, name)
	}
	inheritedMu.Unlock()
	if !ok {
		return nil, false
	}

	f := os.NewFile(uintptr(fd), "inherited:"+name)
	ln, err := net.FileListener(f)
	_ = f.Close()
	if err != nil {
		return nil, false
	}
	return ln, true
}

// SignalReady waits for h.Ready (when non-nil) to report true, closes any
// unclaimed inherited listener descriptors so they do not leak, and notifies
// the parent process over the handoff ready pipe that this process is serving.
//
// On a cold start, under systemd socket activation, or on repeated calls,
// SignalReady returns nil after waiting for h.Ready and closing unclaimed
// descriptors.
func (h *Handoff) SignalReady(ctx context.Context) error {
	var readyFn func() bool
	if h != nil {
		readyFn = h.Ready
	}
	if err := waitReady(ctx, readyFn); err != nil {
		return err
	}

	inheritedMu.Lock()
	initInheritedLocked()
	var unclaimed []int
	for name, fd := range inherited.listeners {
		unclaimed = append(unclaimed, fd)
		delete(inherited.listeners, name)
	}
	unclaimed = append(unclaimed, inherited.extraFDs...)
	inherited.extraFDs = nil
	readyFD := inherited.readyFD
	inherited.readyFD = -1
	inheritedMu.Unlock()

	for _, fd := range unclaimed {
		_ = syscall.Close(fd)
	}
	if readyFD < 0 {
		return nil
	}

	f := os.NewFile(uintptr(readyFD), "handoff-ready")
	_, writeErr := io.WriteString(f, handoffReadyMsg)
	closeErr := f.Close()
	if writeErr != nil {
		return fmt.Errorf("gameserver: write handoff ready signal: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("gameserver: close handoff ready pipe: %w", closeErr)
	}
	return nil
}

// Upgrade starts a replacement process inheriting the file descriptors of
// h.Listeners and waits until the child signals ready via SignalReady.
//
// If the child exits before signaling ready or ctx expires first, Upgrade
// cleans up the failed child and returns an error while leaving all listeners
// in h.Listeners open and serving in the parent process.
func (h *Handoff) Upgrade(ctx context.Context) error {
	if h == nil || len(h.Listeners) == 0 {
		return errors.New("gameserver: handoff has no listeners")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	h.mu.Lock()
	if h.upgrading {
		h.mu.Unlock()
		return ErrUpgradeInProgress
	}
	h.upgrading = true
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		h.upgrading = false
		h.mu.Unlock()
	}()

	names := make([]string, 0, len(h.Listeners))
	for name := range h.Listeners {
		if !validHandoffName(name) {
			return fmt.Errorf("gameserver: invalid handoff listener name %q", name)
		}
		names = append(names, name)
	}
	slices.Sort(names)

	exe := h.Executable
	if exe == "" {
		var err error
		exe, err = os.Executable()
		if err != nil {
			return fmt.Errorf("gameserver: resolve executable: %w", err)
		}
	} else if !strings.Contains(exe, string(os.PathSeparator)) {
		var err error
		exe, err = exec.LookPath(exe)
		if err != nil {
			return fmt.Errorf("gameserver: resolve executable %q: %w", h.Executable, err)
		}
	}
	args := h.Args
	if args == nil {
		args = os.Args[1:]
	}
	if h.Dir != "" {
		if _, err := os.Stat(h.Dir); err != nil {
			return fmt.Errorf("gameserver: handoff working directory %q: %w", h.Dir, err)
		}
	}

	dupFiles := make([]*os.File, 0, len(names))
	var unixListeners []*net.UnixListener
	closeDupFiles := func() {
		for _, f := range dupFiles {
			_ = f.Close()
		}
	}
	for _, name := range names {
		ln := h.Listeners[name]
		if ln == nil {
			closeDupFiles()
			return fmt.Errorf("gameserver: handoff listener %q is nil", name)
		}
		filer, ok := ln.(listenerFiler)
		if !ok {
			closeDupFiles()
			return fmt.Errorf("gameserver: handoff listener %q (%T) does not support File()", name, ln)
		}
		f, err := filer.File()
		if err != nil {
			closeDupFiles()
			return fmt.Errorf("gameserver: duplicate handoff listener %q: %w", name, err)
		}
		dupFiles = append(dupFiles, f)
		if ul, ok := ln.(*net.UnixListener); ok {
			unixListeners = append(unixListeners, ul)
		}
	}

	readyR, readyW, err := os.Pipe()
	if err != nil {
		closeDupFiles()
		return fmt.Errorf("gameserver: create handoff ready pipe: %w", err)
	}

	// Pass descriptors through syscall.StartProcess with rawFDWithoutBlocking
	// rather than exec.Cmd.ExtraFiles: os.StartProcess calls (*os.File).Fd() on
	// every ExtraFile, which clears O_NONBLOCK on the shared open file
	// description and can deadlock an active Accept/Close on the parent's
	// listener.
	childFDs := make([]uintptr, 0, firstInheritedFD+len(dupFiles)+1)
	for _, std := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		fd, ferr := rawFDWithoutBlocking(std)
		if ferr != nil {
			_ = readyR.Close()
			_ = readyW.Close()
			closeDupFiles()
			return fmt.Errorf("gameserver: inspect stdio descriptor: %w", ferr)
		}
		childFDs = append(childFDs, fd)
	}
	for _, f := range dupFiles {
		fd, ferr := rawFDWithoutBlocking(f)
		if ferr != nil {
			_ = readyR.Close()
			_ = readyW.Close()
			closeDupFiles()
			return fmt.Errorf("gameserver: inspect listener descriptor: %w", ferr)
		}
		childFDs = append(childFDs, fd)
	}
	readyWFD, err := rawFDWithoutBlocking(readyW)
	if err != nil {
		_ = readyR.Close()
		_ = readyW.Close()
		closeDupFiles()
		return fmt.Errorf("gameserver: inspect ready pipe descriptor: %w", err)
	}
	childFDs = append(childFDs, readyWFD)

	baseEnv := h.Env
	if baseEnv == nil {
		baseEnv = os.Environ()
	}
	env := buildHandoffEnv(baseEnv, os.Getpid(), names, firstInheritedFD+len(names))

	argv := make([]string, 0, 1+len(args))
	argv = append(argv, exe)
	argv = append(argv, args...)

	pid, _, startErr := syscall.StartProcess(exe, argv, &syscall.ProcAttr{
		Dir:   h.Dir,
		Env:   env,
		Files: childFDs,
	})
	runtime.KeepAlive(dupFiles)
	runtime.KeepAlive(readyW)
	_ = readyW.Close()
	closeDupFiles()
	if startErr != nil {
		_ = readyR.Close()
		return fmt.Errorf("gameserver: start handoff child: %w", startErr)
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		_ = readyR.Close()
		_ = syscall.Kill(pid, syscall.SIGKILL)
		var ws syscall.WaitStatus
		_, _ = syscall.Wait4(pid, &ws, 0, nil)
		return fmt.Errorf("gameserver: track handoff child %d: %w", pid, err)
	}

	type readyResult struct {
		msg string
		err error
	}
	readyCh := make(chan readyResult, 1)
	go func() {
		var buf [len(handoffReadyMsg)]byte
		n, rerr := io.ReadFull(readyR, buf[:])
		readyCh <- readyResult{msg: string(buf[:n]), err: rerr}
	}()

	waitCh := make(chan error, 1)
	go func() {
		state, werr := proc.Wait()
		if werr != nil {
			waitCh <- werr
			return
		}
		if !state.Success() {
			waitCh <- &exec.ExitError{ProcessState: state}
			return
		}
		waitCh <- nil
	}()

	select {
	case res := <-readyCh:
		_ = readyR.Close()
		if res.err == nil && res.msg == handoffReadyMsg {
			// The replacement now owns the shared Unix socket path; prevent the
			// parent's Close from unlinking it out from under the child.
			for _, ul := range unixListeners {
				ul.SetUnlinkOnClose(false)
			}
			return nil
		}
		// Child closed the ready pipe without sending the ready token.
		killTimer := time.NewTimer(2 * time.Second)
		defer killTimer.Stop()
		select {
		case werr := <-waitCh:
			if werr != nil {
				return fmt.Errorf("gameserver: handoff child exited before ready: %w", werr)
			}
			return errors.New("gameserver: handoff child exited before signaling ready")
		case <-ctx.Done():
			_ = proc.Kill()
			<-waitCh
			return fmt.Errorf("gameserver: handoff child did not signal ready: %w", ctx.Err())
		case <-killTimer.C:
			_ = proc.Kill()
			werr := <-waitCh
			if werr != nil {
				return fmt.Errorf("gameserver: handoff child closed ready pipe without signaling ready: %w", werr)
			}
			return errors.New("gameserver: handoff child closed ready pipe without signaling ready")
		}
	case <-ctx.Done():
		_ = readyR.Close()
		_ = proc.Kill()
		<-waitCh
		<-readyCh
		return fmt.Errorf("gameserver: handoff child not ready: %w", ctx.Err())
	}
}

// rawFDWithoutBlocking returns f's raw file descriptor without clearing
// O_NONBLOCK on the underlying open file description.
func rawFDWithoutBlocking(f *os.File) (uintptr, error) {
	if f == nil {
		return 0, os.ErrInvalid
	}
	sc, err := f.SyscallConn()
	if err != nil {
		return 0, err
	}
	var raw uintptr
	if err := sc.Control(func(fd uintptr) {
		raw = fd
	}); err != nil {
		return 0, err
	}
	return raw, nil
}

func buildHandoffEnv(base []string, ppid int, names []string, readyFD int) []string {
	out := make([]string, 0, len(base)+3)
	for _, entry := range base {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case handoffEnvPPID, handoffEnvFDs, handoffEnvReadyFD, systemdEnvPID, systemdEnvFDs, systemdEnvFDNames:
			continue
		}
		out = append(out, entry)
	}
	out = append(out,
		handoffEnvPPID+"="+strconv.Itoa(ppid),
		handoffEnvFDs+"="+strings.Join(names, ","),
		handoffEnvReadyFD+"="+strconv.Itoa(readyFD),
	)
	return out
}
