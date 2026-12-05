//go:build !windows

package editormcp_test

import (
	"errors"
	"os"
)

// browserTree is a headless browser's process. Outside Windows, removing a directory does not wait for the files open in it, so the browser alone is ended.
type browserTree struct {
	p *os.Process
}

func trackBrowserTree(p *os.Process) (*browserTree, error) {
	return &browserTree{p: p}, nil
}

// end kills the browser.
func (b *browserTree) end() error {
	if err := b.p.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

func (b *browserTree) close() {}
