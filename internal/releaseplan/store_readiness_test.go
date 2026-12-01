package releaseplan

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/placeholder"
	"github.com/nsgo-dev/game/pkg/project"
)

func TestCheckStoreReadinessWarnsOnDefaultTitleAndMissingMedia(t *testing.T) {
	dir := t.TempDir()
	proj := &project.File{
		Version: 1,
		Name:    "Starter Game",
		ID:      "dev.example.starter",
	}

	items := CheckStoreReadiness("", dir, proj)
	title := itemByID(t, items, ReadinessIDStoreTitle)
	if title.Status != ReadinessWarn || !strings.Contains(title.Detail, "Starter Game") {
		t.Fatalf("store_title = %+v, want warn naming Starter Game", title)
	}
	media := itemByID(t, items, ReadinessIDStoreMedia)
	if media.Status != ReadinessWarn || !media.AgentCanHandle || media.ActionLabel != "Capture store media" {
		t.Fatalf("store_media = %+v, want agent-handleable warn", media)
	}

	// origin.keep: [name] suppresses the default title warning.
	projKeep := &project.File{
		Version: 1,
		Name:    "Starter Game",
		ID:      "dev.example.starter",
		Origin:  &project.Origin{Kind: "template", Keep: []string{"name"}},
	}
	for _, it := range CheckStoreReadiness("", dir, projKeep) {
		if it.ID == ReadinessIDStoreTitle {
			t.Fatalf("expected origin.keep=[name] to suppress store_title warning, got %+v", it)
		}
	}
}

func TestCheckStoreReadinessCapturePlanMissingMismatchAndPlaceholder(t *testing.T) {
	dir := t.TempDir()
	proj := &project.File{
		Version: 1,
		Name:    "Starlight Drift",
		ID:      "dev.example.starlight",
	}

	plan := `version: 1
shots:
  - name: title
    scene: scenes/title.scene.yaml
    output: title
    sizes:
      - width: 16
        height: 16
`
	if err := os.MkdirAll(filepath.Join(dir, "store"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "store", "capture.yaml"), []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scenes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scenes", "title.scene.yaml"), []byte("version: 1\nname: Title\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Missing media file -> warning.
	items := CheckStoreReadiness("ios", dir, proj)
	media := itemByID(t, items, ReadinessIDStoreMedia)
	if media.Status != ReadinessWarn || !strings.Contains(media.Detail, "title-16x16.png") {
		t.Fatalf("missing media = %+v, want warn naming title-16x16.png", media)
	}

	// 2. Wrong dimensions -> warning.
	writeTestPNG(t, filepath.Join(dir, "store", "media", "title-16x16.png"), 32, 16)
	items = CheckStoreReadiness("ios", dir, proj)
	media = itemByID(t, items, ReadinessIDStoreMedia)
	if media.Status != ReadinessWarn || !strings.Contains(media.Detail, "32x16") {
		t.Fatalf("wrong size = %+v, want warn naming 32x16", media)
	}

	// 3. Valid PNG at exact target size -> no warnings!
	writeTestPNG(t, filepath.Join(dir, "store", "media", "title-16x16.png"), 16, 16)
	if got := CheckStoreReadiness("ios", dir, proj); len(got) != 0 {
		t.Fatalf("complete capture plan got warnings %+v, want none", got)
	}

	// 4. Placeholder PNG copied from pkg/placeholder -> warning.
	var placeholderPNG []byte
	var placeholderW, placeholderH int
	_ = fs.WalkDir(placeholder.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(name, ".png") || len(placeholderPNG) > 0 {
			return nil
		}
		b, readErr := fs.ReadFile(placeholder.FS(), name)
		if readErr == nil {
			placeholderPNG = b
		}
		return nil
	})
	if len(placeholderPNG) > 0 {
		placeholderPlan := `version: 1
shots:
  - name: placeholder_shot
    scene: scenes/title.scene.yaml
    output: placeholder_shot
    sizes:
      - width: 16
        height: 16
`
		_ = placeholderW
		_ = placeholderH
		if err := os.WriteFile(filepath.Join(dir, "store", "capture.yaml"), []byte(placeholderPlan), 0o644); err != nil {
			t.Fatal(err)
		}
		writeTestPNG(t, filepath.Join(dir, "store", "media", "placeholder_shot-16x16.png"), 16, 16)
		items = CheckStoreReadiness("ios", dir, proj)
		media = itemByID(t, items, ReadinessIDStoreMedia)
		if media.Status != ReadinessWarn || !strings.Contains(media.Detail, "placeholder") {
			t.Fatalf("placeholder media = %+v, want warn mentioning placeholder", media)
		}
	}
}

func TestCheckStoreReadinessListingMediaMissingAndPlanMismatch(t *testing.T) {
	dir := t.TempDir()
	proj := &project.File{Version: 1, Name: "Starlight Drift", ID: "dev.example.starlight"}

	if err := os.MkdirAll(filepath.Join(dir, "store", "en-US"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "store", "listing.yaml"), []byte("version: 1\ndefault_locale: en-US\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	localeListing := `version: 1
title: Starlight Drift
app_store:
  screenshots:
    APP_IPHONE_67:
      - screenshots/iphone-1.png
`
	if err := os.WriteFile(filepath.Join(dir, "store", "en-US", "listing.yaml"), []byte(localeListing), 0o644); err != nil {
		t.Fatal(err)
	}

	items := CheckStoreReadiness("ios", dir, proj)
	media := itemByID(t, items, ReadinessIDStoreMedia)
	if media.Status != ReadinessWarn || !strings.Contains(media.Detail, "screenshots/iphone-1.png") {
		t.Fatalf("missing listing screenshot = %+v", media)
	}

	// EvaluateReadiness also surfaces the listing warning and default title warning.
	projDefault := &project.File{Version: 1, Name: "Platformer Game", ID: "dev.example.starlight"}
	evalItems := EvaluateReadiness("ios", dir, projDefault)
	if got := itemByID(t, evalItems, ReadinessIDStoreTitle); got.Status != ReadinessWarn {
		t.Fatalf("EvaluateReadiness store_title = %+v, want warn", got)
	}
	if got := itemByID(t, evalItems, ReadinessIDStoreMedia); got.Status != ReadinessWarn {
		t.Fatalf("EvaluateReadiness store_media = %+v, want warn", got)
	}

	// Write the screenshot -> iOS listing check clears.
	writeTestPNG(t, filepath.Join(dir, "store", "en-US", "screenshots", "iphone-1.png"), 1290, 2796)
	if got := CheckStoreReadiness("ios", dir, proj); len(got) != 0 {
		t.Fatalf("valid listing got warnings %+v, want none", got)
	}
}
