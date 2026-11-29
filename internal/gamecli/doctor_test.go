package gamecli

import (
	"fmt"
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
