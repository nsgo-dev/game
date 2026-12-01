//go:build !release && !js && !wasip1

package gamedebug

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"runtime/pprof"
	"strings"
	"sync"
	"time"
)

var (
	cpuProfileMu     sync.Mutex
	cpuProfileActive bool
)

// ProfileCPU samples the current process for duration and returns a pprof profile.
func ProfileCPU(duration time.Duration) ([]byte, error) {
	if duration <= 0 {
		duration = time.Second / 10
	}
	var b bytes.Buffer
	if err := StartCPUProfile(&b); err != nil {
		return nil, err
	}
	time.Sleep(duration)
	StopCPUProfile()
	return b.Bytes(), nil
}

// StartCPUProfile starts Go CPU sampling into w until StopCPUProfile is called, for a start and stop control in an editor or MCP client. It returns ErrCPUProfileActive while another CPU profile, including one started by ProfileCPU, is running.
func StartCPUProfile(w io.Writer) error {
	if w == nil {
		return errors.New("gamedebug: nil CPU profile writer")
	}
	cpuProfileMu.Lock()
	defer cpuProfileMu.Unlock()
	if cpuProfileActive {
		return ErrCPUProfileActive
	}
	if err := pprof.StartCPUProfile(w); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "already") {
			return fmt.Errorf("%w: %v", ErrCPUProfileActive, err)
		}
		return err
	}
	cpuProfileActive = true
	return nil
}

// StopCPUProfile stops the CPU profile started by StartCPUProfile and flushes it to its writer. It does nothing when no profile is running.
func StopCPUProfile() {
	cpuProfileMu.Lock()
	defer cpuProfileMu.Unlock()
	if !cpuProfileActive {
		return
	}
	pprof.StopCPUProfile()
	cpuProfileActive = false
}
