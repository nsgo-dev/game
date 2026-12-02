//go:build (darwin && !ios) || (linux && !android)

package eos

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
)

type nativeLibrary struct {
	handle uintptr
}

func libraryCandidates(explicit string) []string {
	if explicit != "" {
		return []string{explicit}
	}
	var out []string
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	switch runtime.GOOS {
	case "darwin":
		const libName = "libEOSSDK-Mac-Shipping.dylib"
		if exeDir != "" {
			out = append(out,
				filepath.Join(exeDir, libName),
				filepath.Join(exeDir, "..", "Frameworks", libName),
			)
		}
		out = append(out, libName)
	default: // linux
		const libName = "libEOSSDK-Linux-Shipping.so"
		if exeDir != "" {
			out = append(out,
				filepath.Join(exeDir, libName),
				filepath.Join(exeDir, "lib64", libName),
			)
		}
		out = append(out, libName)
	}
	return out
}

func openNativeLibrary(path string) (*nativeLibrary, error) {
	handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	return &nativeLibrary{handle: handle}, nil
}

func (l *nativeLibrary) sym(name string) (uintptr, error) {
	if l == nil || l.handle == 0 {
		return 0, fmt.Errorf("eos library not loaded")
	}
	return purego.Dlsym(l.handle, name)
}

func (l *nativeLibrary) close() error {
	if l == nil || l.handle == 0 {
		return nil
	}
	h := l.handle
	l.handle = 0
	return purego.Dlclose(h)
}
