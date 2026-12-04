//go:build !windows

package editormcp_test

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

// browserSysProcAttr starts the browser as usual: outside Windows it shuts its own processes down when it is stopped.
func browserSysProcAttr() *syscall.SysProcAttr {
	return nil
}

// browserTree is a headless browser's process. Outside Windows, removing a directory does not wait for the files open in it, and the browser's other processes exit when it does, so the browser alone is ended.
type browserTree struct {
	p *os.Process
}

func trackBrowserTree(p *os.Process) (*browserTree, error) {
	return &browserTree{p: p}, nil
}

// end kills the browser.
func (b *browserTree) end(t testing.TB) {
	t.Helper()
	if err := b.p.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("end headless browser: %v", err)
	}
}

func (b *browserTree) close() {}
