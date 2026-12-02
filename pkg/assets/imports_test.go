//go:build !js

package assets_test

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestCoreDoesNotImportNetHTTPOrTLS guarantees that games importing pkg/assets
// for bundled or local resources do not transitively link net/http, crypto/tls,
// or net (remote HTTP loading and DLC live in pkg/assets/remote).
func TestCoreDoesNotImportNetHTTPOrTLS(t *testing.T) {
	forbidden := []string{"net/http", "crypto/tls", "net"}

	targets := []struct {
		name string
		env  []string
	}{
		{name: "native"},
		{name: "js/wasm", env: []string{"GOOS=js", "GOARCH=wasm"}},
	}

	baseEnv := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GOFLAGS=") || strings.HasPrefix(kv, "GOOS=") || strings.HasPrefix(kv, "GOARCH=") {
			continue
		}
		baseEnv = append(baseEnv, kv)
	}
	baseEnv = append(baseEnv, "GOFLAGS=")

	for _, tc := range targets {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("go", "list", "-deps", ".")
			cmd.Env = append(slices.Clone(baseEnv), tc.env...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("go list -deps . (%s): %v\n%s", tc.name, err, out)
			}
			// NSGo's core already brings some of these on some targets (on windows, nsgo/core imports golang.org/x/sys/windows, which imports net), and every NSGo app has those whether or not it uses pkg/assets. Only a forbidden package that pkg/assets adds beyond nsgo/core counts.
			coreCmd := exec.Command("go", "list", "-deps", "github.com/nsgo-dev/nsgo/core")
			coreCmd.Env = cmd.Env
			coreOut, err := coreCmd.CombinedOutput()
			if err != nil {
				t.Fatalf("go list -deps github.com/nsgo-dev/nsgo/core (%s): %v\n%s", tc.name, err, coreOut)
			}
			fromCore := map[string]bool{}
			for line := range strings.Lines(string(coreOut)) {
				fromCore[strings.TrimSpace(line)] = true
			}
			var found []string
			for line := range strings.Lines(string(out)) {
				dep := strings.TrimSpace(line)
				if slices.Contains(forbidden, dep) && !fromCore[dep] {
					found = append(found, dep)
				}
			}
			if len(found) > 0 {
				t.Fatalf("pkg/assets (%s) must not transitively import %v, but imports: %v", tc.name, forbidden, found)
			}
		})
	}
}
