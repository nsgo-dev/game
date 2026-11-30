package assets

import (
	"errors"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/project"
)

func TestLayoutDeterministicAndCaps(t *testing.T) {
	d := &project.AssetDelivery{Main: []string{"boot"}, Subpackages: map[string][]string{"chapter": {"level"}}, Remote: []string{"music"}, Caps: &project.AssetCaps{Main: 10, Total: 20}}
	r, err := Layout(d, []Group{{Name: "music", Files: []File{{Path: "music.ogg", Bytes: 30}}}, {Name: "level", Files: []File{{Path: "z.bin", Bytes: 4}, {Path: "a.bin", Bytes: 5}}}, {Name: "boot", Files: []File{{Path: "boot.bin", Bytes: 8}}}})
	var capErr *CapExceededError
	if !errors.As(err, &capErr) || len(r.Violations) != 1 || r.Main.Bytes != 8 || r.Subpackages[0].Files[0].Path != "a.bin" {
		t.Fatalf("report = %+v, err=%v", r, err)
	}
	if r.TotalBytes != 47 {
		t.Fatalf("total = %d, want 47", r.TotalBytes)
	}
}

func TestLayoutUnmentionedGroupsStayInMain(t *testing.T) {
	r, err := Layout(nil, []Group{{Name: "b", Files: []File{{Path: "b", Bytes: 2}}}, {Name: "a", Files: []File{{Path: "a", Bytes: 1}}}})
	if err != nil || r.Main.Name != "main" || r.Main.Bytes != 3 || r.Main.Files[0].Path != "a" {
		t.Fatalf("report = %+v, err=%v", r, err)
	}
}

func TestLayoutSortsFilesAcrossGroupsAndKeepsInputs(t *testing.T) {
	ui := []File{{Path: "z.png", Bytes: 1}, {Path: "b.png", Bytes: 1}}
	r, err := Layout(nil, []Group{{Name: "ui", Files: ui}, {Name: "boot", Files: []File{{Path: "y.bin", Bytes: 1}}}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range r.Main.Files {
		got = append(got, f.Path)
	}
	if want := []string{"b.png", "y.bin", "z.png"}; !slices.Equal(got, want) {
		t.Fatalf("main files = %v, want %v", got, want)
	}
	if ui[0].Path != "z.png" {
		t.Fatalf("Layout reordered the caller's files: %v", ui)
	}
}

func TestLayoutRefusesSubpackageNamedMain(t *testing.T) {
	d := &project.AssetDelivery{Subpackages: map[string][]string{"main": {"level"}}}
	if _, err := Layout(d, []Group{{Name: "level", Files: []File{{Path: "a", Bytes: 1}}}}); err == nil {
		t.Fatal("a subpackage named main was merged into the main package")
	}
}
