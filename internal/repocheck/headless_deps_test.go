package repocheck_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// headlessPackages are the importable packages a headless build, such as a dedicated server (docs/en/gameserver.md), links. None of them may depend on NSGo, the platform and windowing layer. Add a package here when another package gets the same headless guarantee. The patterns are relative to the repository root, where TestMain runs the tests.
var headlessPackages = []string{
	"./internal/savefile",
	"./pkg/online/gameserver/...",
	"./pkg/online/admin",
	"./pkg/online/antiaddiction/...",
	"./pkg/online/liveops/analytics",
	"./pkg/online/liveops/crashreport",
	"./pkg/online/liveops/schedule",
	"./pkg/online/storeverify/...",
	"./pkg/cues",
	"./pkg/datatable",
	"./pkg/jsonschema",
	"./pkg/spatial/index",
}

// TestHeadlessPackagesDoNotDependOnNSGo fails when a headless package pulls NSGo back in, for example through an import of tooling/hotreload.
func TestHeadlessPackagesDoNotDependOnNSGo(t *testing.T) {
	for _, pattern := range headlessPackages {
		out, err := exec.Command("go", "list", "-deps", pattern).CombinedOutput()
		if err != nil {
			t.Fatalf("go list -deps %s: %v\n%s", pattern, err, out)
		}
		var deps []string
		for line := range strings.Lines(string(out)) {
			line = strings.TrimSpace(line)
			if line == "github.com/nsgo-dev/nsgo" || strings.HasPrefix(line, "github.com/nsgo-dev/nsgo/") {
				deps = append(deps, line)
			}
		}
		if len(deps) > 0 {
			t.Errorf("%s must not depend on NSGo, but pulls in: %s", pattern, strings.Join(deps, ", "))
		}
	}
}

// TestRuntimePackagesDoNotDependOnExcelize verifies that github.com/xuri/excelize/v2 stays
// scoped to the CLI import helper (internal/gamecli/internal/datatablexlsx) and is never
// linked by games, pkg/datatable, or pkg/editor.
func TestRuntimePackagesDoNotDependOnExcelize(t *testing.T) {
	for _, pattern := range []string{"./pkg/datatable/...", "./pkg/editor/..."} {
		cmd := exec.Command("go", "list", "-deps", pattern)
		cmd.Env = append(os.Environ(), "GOFLAGS=")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go list -deps %s: %v\n%s", pattern, err, out)
		}
		var deps []string
		for line := range strings.Lines(string(out)) {
			line = strings.TrimSpace(line)
			if strings.Contains(line, "github.com/xuri/excelize") {
				deps = append(deps, line)
			}
		}
		if len(deps) > 0 {
			t.Errorf("%s must not depend on excelize, but pulls in: %s", pattern, strings.Join(deps, ", "))
		}
	}
}
