package gamecli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorValidProject(t *testing.T) {
	old := doctorGoList
	doctorGoList = func(_, _ string) (string, error) { return "v0.3.4", nil }
	t.Cleanup(func() { doctorGoList = old })
	dir := filepath.Join("testdata", "doctor", "valid")
	got := doctor(dir)
	if len(got) != 0 {
		t.Fatalf("findings=%+v", got)
	}
}

func TestDoctorJSONCleanProjectIsEmptyArray(t *testing.T) {
	old := doctorGoList
	doctorGoList = func(_, _ string) (string, error) { return "v0.3.4", nil }
	t.Cleanup(func() { doctorGoList = old })

	a, stdout, stderr := newTestApp(t)
	dir := filepath.Join("testdata", "doctor", "valid")
	if code := run([]string{"doctor", "-json", dir}, a); code != 0 {
		t.Fatalf("doctor -json exit %d (stderr: %s)", code, stderr)
	}
	if got := stdout.String(); got != "[]\n" {
		t.Fatalf("doctor -json output = %q, want %q", got, "[]\n")
	}
}

func TestDoctorJSONFindingsAreSingleArray(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module [broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, stdout, stderr := newTestApp(t)
	if code := run([]string{"doctor", "-json", dir}, a); code != 1 {
		t.Fatalf("doctor -json exit %d, want 1 (stderr: %s)", code, stderr)
	}
	if got := stdout.String(); !strings.HasPrefix(got, "[\n") || strings.Contains(got, "doctor: no problems") {
		t.Fatalf("doctor -json output = %q, want one JSON array", got)
	}
}

func TestDoctorReportsModuleAndDefaultID(t *testing.T) {
	old := doctorGoList
	doctorGoList = func(_, module string) (string, error) {
		if module == "github.com/nsgo-dev/game" {
			return "", fmt.Errorf("checksum database: version unavailable")
		}
		return "v0.3.4", nil
	}
	t.Cleanup(func() { doctorGoList = old })
	got := doctor(filepath.Join("testdata", "doctor", "unresolvable"))
	text := ""
	for _, f := range got {
		text += f.Message
	}
	for _, want := range []string{"game tool is not declared", "nsgo tool is not declared", "game module cannot be resolved: checksum database", "default dev.nsgo ID"} {
		if !strings.Contains(text, want) {
			t.Errorf("findings=%+v missing %q", got, want)
		}
	}
}

func TestDoctorReportsMalformedGoMod(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module [broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := doctor(dir)
	if len(got) != 1 || !strings.Contains(got[0].Message, "cannot parse module file") {
		t.Fatalf("findings=%+v", got)
	}
}

func TestDoctorDoesNotTreatReplaceAsRequirement(t *testing.T) {
	dir := t.TempDir()
	mod := "module example.com/replace-only\n\ngo 1.27.3\n\nreplace github.com/nsgo-dev/game => ../game\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	got := doctor(dir)
	var required bool
	for _, finding := range got {
		if finding.Message == "the game module is not required" {
			required = true
		}
	}
	if !required {
		t.Fatalf("findings=%+v", got)
	}
}
