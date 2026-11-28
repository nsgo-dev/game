package gamedebug

import (
	"bytes"
	"runtime/pprof"
	"time"
)

// ProfileCPU samples the current process for duration and returns a pprof profile.
func ProfileCPU(duration time.Duration) ([]byte, error) {
	if duration <= 0 {
		duration = time.Second / 10
	}
	var b bytes.Buffer
	if err := pprof.StartCPUProfile(&b); err != nil {
		return nil, err
	}
	time.Sleep(duration)
	pprof.StopCPUProfile()
	return b.Bytes(), nil
}

// ProfileHeap returns the current heap profile in pprof format.
func ProfileHeap() ([]byte, error) {
	var b bytes.Buffer
	if err := pprof.Lookup("heap").WriteTo(&b, 0); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
