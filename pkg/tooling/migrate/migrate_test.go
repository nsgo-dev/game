package migrate_test

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/tooling/migrate"
	"go.yaml.in/yaml/v3"
)

// identity is a Canonical function that accepts any document.
func identity(data []byte) ([]byte, error) { return data, nil }

func matchSuffix(s string) func(string) bool {
	return func(name string) bool { return strings.HasSuffix(name, s) }
}

func TestRegisterRefusesInvalidFormats(t *testing.T) {
	valid := migrate.Format{Name: "thing", Match: matchSuffix(".thing.yaml"), Current: 3, Steps: []migrate.Step{{From: 2, To: 3}, {From: 1, To: 2}}, Canonical: identity}
	for _, tc := range []struct {
		name string
		edit func(*migrate.Format)
		want string
	}{
		{"no name", func(f *migrate.Format) { f.Name = "" }, "no name"},
		{"no match", func(f *migrate.Format) { f.Match = nil }, "needs Match"},
		{"no canonical", func(f *migrate.Format) { f.Canonical = nil }, "needs Match and Canonical"},
		{"current below 1", func(f *migrate.Format) { f.Current = 0; f.Steps = nil }, "current version 0"},
		{"backward step", func(f *migrate.Format) { f.Steps = []migrate.Step{{From: 3, To: 3}} }, "from version 3 to 3"},
		{"gap", func(f *migrate.Format) {
			f.Steps = []migrate.Step{{From: 1, To: 2}}
			f.Steps = append(f.Steps, migrate.Step{From: 4, To: 5})
			f.Current = 5
		}, "followed by one from version 4"},
		{"short of current", func(f *migrate.Format) { f.Current = 4 }, "not at its current version 4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := valid
			f.Steps = slices.Clone(valid.Steps)
			tc.edit(&f)
			_, err := migrate.NewRegistry(f)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("NewRegistry error = %v, want one containing %q", err, tc.want)
			}
		})
	}

	r, err := migrate.NewRegistry(valid)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Register(valid); err == nil || !strings.Contains(err.Error(), "registered twice") {
		t.Fatalf("second Register error = %v", err)
	}
	got, ok := r.Lookup("thing")
	if !ok || got.MinVersion() != 1 || got.Steps[0].From != 1 {
		t.Fatalf("Lookup = %+v, %v; want steps sorted from version 1", got, ok)
	}
}

func TestMigrateAppliesStepsInOrderAndStopsAtTarget(t *testing.T) {
	var applied []string
	step := func(label string) func(*migrate.File) error {
		return func(f *migrate.File) error {
			applied = append(applied, label)
			if v := f.Get("version"); v.Value != label[:1] {
				t.Errorf("step %s saw version %s", label, v.Value)
			}
			if label == "1-2" {
				f.Set("renamed", f.Get("old"))
				f.Delete("old")
			}
			return nil
		}
	}
	r, err := migrate.NewRegistry(migrate.Format{
		Name:      "thing",
		Match:     matchSuffix(".thing.yaml"),
		Current:   3,
		Steps:     []migrate.Step{{From: 1, To: 2, Apply: step("1-2")}, {From: 2, To: 3, Apply: step("2-3")}},
		Canonical: identity,
	})
	if err != nil {
		t.Fatal(err)
	}

	res, err := r.Migrate("a.thing.yaml", []byte("version: 1\nold: x\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "version: 3\nrenamed: x\n"; string(res.Data) != want || !res.Changed || res.From != 1 || res.To != 3 || res.Format != "thing" {
		t.Fatalf("Migrate = %+v (%q), want %q from 1 to 3", res, res.Data, want)
	}
	if !slices.Equal(applied, []string{"1-2", "2-3"}) {
		t.Fatalf("applied %v", applied)
	}

	applied = nil
	res, err = r.Migrate("a.thing.yaml", []byte("version: 1\nold: x\n"), map[string]int{"thing": 2})
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Data) != "version: 2\nrenamed: x\n" || res.To != 2 || !slices.Equal(applied, []string{"1-2"}) {
		t.Fatalf("Migrate to 2 = %q to %d, applied %v", res.Data, res.To, applied)
	}

	// At or above the target, the file is returned as read, comments and all.
	const current = "# kept\nversion: 3\nrenamed: x\n"
	res, err = r.Migrate("a.thing.yaml", []byte(current), map[string]int{"thing": 2})
	if err != nil || res.Changed || string(res.Data) != current || res.From != 3 || res.To != 3 {
		t.Fatalf("Migrate current = %+v, %v", res, err)
	}

	for _, tc := range []struct{ data, want string }{
		{"version: 4\n", "newer than this engine's version 3"},
		{"version: 0\n", "can no longer be upgraded"},
		{"old: x\n", "no version field"},
		{"version: \"1\"\n", "not an integer"},
		{"version: 1\n---\nversion: 1\n", "more than one YAML document"},
		{"- version: 1\n", "not a YAML mapping"},
		{"", "empty file"},
	} {
		if _, err := r.Migrate("a.thing.yaml", []byte(tc.data), nil); err == nil || !strings.Contains(err.Error(), tc.want) || !strings.HasPrefix(err.Error(), "a.thing.yaml: ") {
			t.Errorf("Migrate(%q) error = %v, want one naming the file and containing %q", tc.data, err, tc.want)
		}
	}
	if _, err := r.Migrate("a.other.yaml", []byte("version: 1\n"), nil); err == nil || !strings.Contains(err.Error(), "no registered format") {
		t.Errorf("unmatched Migrate error = %v", err)
	}
}

func TestMigrateReportsStepAndCanonicalErrors(t *testing.T) {
	boom := errors.New("boom")
	r, err := migrate.NewRegistry(migrate.Format{
		Name: "thing", Match: matchSuffix(".thing.yaml"), Current: 2,
		Steps:     []migrate.Step{{From: 1, To: 2, Apply: func(*migrate.File) error { return boom }}},
		Canonical: identity,
	}, migrate.Format{
		Name: "strict", Match: matchSuffix(".strict.yaml"), Current: 2,
		Steps:     []migrate.Step{{From: 1, To: 2}},
		Canonical: func([]byte) ([]byte, error) { return nil, boom },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Migrate("a.thing.yaml", []byte("version: 1\n"), nil); !errors.Is(err, boom) || !strings.Contains(err.Error(), "thing version 1 to 2") {
		t.Errorf("step error = %v", err)
	}
	if _, err := r.Migrate("a.strict.yaml", []byte("version: 1\n"), nil); !errors.Is(err, boom) || !strings.Contains(err.Error(), "after upgrading from version 1") {
		t.Errorf("canonical error = %v", err)
	}
}

func TestCheckTargets(t *testing.T) {
	r, err := migrate.Builtin(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.CheckTargets(map[string]int{"scene": 3, "cutscene": 1}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		targets map[string]int
		want    string
	}{
		{map[string]int{"sceen": 3}, `unknown format "sceen" (known: project, scene, cutscene)`},
		{map[string]int{"scene": 9}, `format "scene" cannot be upgraded to version 9 (versions 1 to 4)`},
	} {
		if err := r.CheckTargets(tc.targets); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("CheckTargets(%v) = %v, want %q", tc.targets, err, tc.want)
		}
	}
}

// TestBuiltinReachesCurrentVersions fails when a format package raises its current version without a step here to reach it.
func TestBuiltinReachesCurrentVersions(t *testing.T) {
	r, err := migrate.Builtin(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, current := range map[string]int{"project": project.CurrentVersion, "scene": sceneformat.CurrentVersion, "cutscene": cutscene.CurrentVersion} {
		f, ok := r.Lookup(name)
		if !ok || f.Current != current || f.MinVersion() != 1 {
			t.Errorf("format %q = current %d from %d, want current %d from 1", name, f.Current, f.MinVersion(), current)
		}
	}
	if f, _ := r.Lookup("scene"); f.MinVersion() != sceneformat.MinVersion {
		t.Errorf("scene steps start at %d, sceneformat reads from %d", f.MinVersion(), sceneformat.MinVersion)
	}
	if f, _ := r.Lookup("cutscene"); f.MinVersion() != cutscene.MinVersion {
		t.Errorf("cutscene steps start at %d, cutscene reads from %d", f.MinVersion(), cutscene.MinVersion)
	}
}

const (
	sceneV1 = `# yaml-language-server: $schema=https://nsgo.games/schemas/scene.v1.json
version: 1
name: Hall
layers:
  - name: props
    objects:
      - id: button
        x: 40
        components:
          button: {}
`
	sceneV2 = `version: 2
name: Room
layers:
  - name: props
    objects:
      - id: door
        scene: scenes/hall.scene.yaml
`
	sceneV3 = `version: 3
name: Sky
layers:
  - name: far
    parallaxX: 0.5
    repeatX: true
    repeatWidth: 640
`
	sceneV4 = `# yaml-language-server: $schema=https://nsgo.games/schemas/scene.v4.json
version: 4
name: Done
`
	cutsceneV1 = `version: 1
source: asset:cutscenes/intro.mp4
skippable: true
skipAfter: 1.5s
fit: cover
`
	projectV1 = `version: 1
name: Ward
id: dev.example.ward
appVersion: 0.1.0
window:
  width: 960
  height: 540
editor:
  plugins: [healthkit, local-ui]
`
)

func fixture() fstest.MapFS {
	return fstest.MapFS{
		"game.yaml":                     {Data: []byte(projectV1)},
		"scenes/hall.scene.yaml":        {Data: []byte(sceneV1)},
		"scenes/room.scene.yml":         {Data: []byte(sceneV2)},
		"scenes/sky.scene.yaml":         {Data: []byte(sceneV3)},
		"scenes/done.scene.yaml":        {Data: []byte(sceneV4)},
		"cutscenes/intro.cutscene.yaml": {Data: []byte(cutsceneV1)},
		"notes.yaml":                    {Data: []byte("version: 1\n")},
		"testdata/old.scene.yaml":       {Data: []byte("version: 0\n")},
		".cache/old.scene.yaml":         {Data: []byte("version: 0\n")},
		"_scratch/game.yaml":            {Data: []byte("version: 0\n")},
		"addons/inner/game.yaml":        {Data: []byte("version: 2\nname: Inner\nid: dev.example.inner\nappVersion: 1.0.0\nwindow: {width: 640, height: 360}\n")},
	}
}

func resolver(t *testing.T) migrate.ResolvePlugin {
	return func(name, plugin string) (string, error) {
		if name != "game.yaml" {
			t.Errorf("resolve called for %q", name)
		}
		if plugin == "healthkit" {
			return "example.com/healthkit", nil
		}
		return "example.com/ward", nil
	}
}

func TestPlanUpgradesFixtureProjectIdempotently(t *testing.T) {
	r, err := migrate.Builtin(resolver(t))
	if err != nil {
		t.Fatal(err)
	}
	fsys := fixture()
	results, err := r.Plan(fsys, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, res := range results {
		got = append(got, res.Name+" "+res.Format+" "+strconv.Itoa(res.From)+"->"+strconv.Itoa(res.To)+" "+map[bool]string{true: "changed", false: "same"}[res.Changed])
	}
	want := []string{
		"addons/inner/game.yaml project 2->2 same",
		"cutscenes/intro.cutscene.yaml cutscene 1->2 changed",
		"game.yaml project 1->2 changed",
		"scenes/done.scene.yaml scene 4->4 same",
		"scenes/hall.scene.yaml scene 1->4 changed",
		"scenes/room.scene.yml scene 2->4 changed",
		"scenes/sky.scene.yaml scene 3->4 changed",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Plan:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// byName holds the migrated files; files left as they were keep their authors' layout and are not canonical.
	byName := map[string][]byte{}
	for _, res := range results {
		if !res.Changed {
			continue
		}
		byName[res.Name] = res.Data
		fsys[res.Name] = &fstest.MapFile{Data: res.Data}
	}
	if s := string(byName["scenes/hall.scene.yaml"]); !strings.HasPrefix(s, sceneformat.SchemaCommentV4+"\nversion: 4\n") || !strings.Contains(s, "id: button") {
		t.Errorf("migrated hall scene:\n%s", s)
	}
	if s := string(byName["cutscenes/intro.cutscene.yaml"]); !strings.HasPrefix(s, cutscene.SchemaCommentV2+"\nversion: 2\n") || !strings.Contains(s, "source: asset:cutscenes/intro.mp4") {
		t.Errorf("migrated cutscene:\n%s", s)
	}
	p, err := project.Parse(byName["game.yaml"])
	if err != nil {
		t.Fatal(err)
	}
	if want := []project.Plugin{{Name: "healthkit", Module: "example.com/healthkit"}, {Name: "local-ui", Module: "example.com/ward"}}; !reflect.DeepEqual(p.Plugins, want) || strings.Contains(string(byName["game.yaml"]), "editor") {
		t.Errorf("migrated game.yaml plugins = %+v:\n%s", p.Plugins, byName["game.yaml"])
	}

	// A round trip through each format's parser and encoder changes nothing after migrating.
	for name, data := range byName {
		f, _ := r.Match(name)
		again, err := f.Canonical(data)
		if err != nil || string(again) != string(data) {
			t.Errorf("%s does not round-trip (%v):\n%s\nwant:\n%s", name, err, again, data)
		}
	}

	// A second run changes nothing.
	results, err = r.Plan(fsys, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range results {
		if res.Changed || string(res.Data) != string(fsys[res.Name].Data) {
			t.Errorf("second run changed %s", res.Name)
		}
	}
}

func TestPlanPinsTargetsAndCollectsEveryFailure(t *testing.T) {
	r, err := migrate.Builtin(resolver(t))
	if err != nil {
		t.Fatal(err)
	}
	results, err := r.Plan(fixture(), map[string]int{"scene": 3, "cutscene": 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range results {
		switch res.Name {
		case "scenes/hall.scene.yaml", "scenes/room.scene.yml":
			if !res.Changed || res.To != 3 {
				t.Errorf("%s: %+v, want upgraded to 3", res.Name, res)
			}
			if !strings.HasPrefix(string(res.Data), sceneformat.SchemaCommentV3+"\nversion: 3\n") {
				t.Errorf("%s:\n%s", res.Name, res.Data)
			}
		case "scenes/sky.scene.yaml", "scenes/done.scene.yaml", "cutscenes/intro.cutscene.yaml":
			if res.Changed {
				t.Errorf("%s changed though at or above its target", res.Name)
			}
		}
	}

	fsys := fixture()
	fsys["scenes/broken.scene.yaml"] = &fstest.MapFile{Data: []byte("version: 1\nlayers: 3\n")}
	fsys["cutscenes/future.cutscene.yaml"] = &fstest.MapFile{Data: []byte("version: 9\n")}
	fsys["scenes/current.scene.yaml"] = &fstest.MapFile{Data: []byte("version: 4\nlayers: 3\n")}
	results, err = r.Plan(fsys, nil)
	if err == nil {
		t.Fatal("Plan succeeded with broken files")
	}
	for _, want := range []string{"scenes/broken.scene.yaml: scene version 4 after upgrading from version 1", "cutscenes/future.cutscene.yaml: cutscene version 9 is newer", "scenes/current.scene.yaml: scene version 4: "} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Plan error %q does not contain %q", err, want)
		}
	}
	if len(results) != 7 {
		t.Errorf("Plan returned %d results beside the failures, want 7", len(results))
	}

	if _, err := r.Plan(fixture(), map[string]int{"scene": 7}); err == nil {
		t.Error("Plan accepted an unreachable target")
	}
}

func TestFileHelpers(t *testing.T) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte("a: 1\nb: 2\n"), &doc); err != nil {
		t.Fatal(err)
	}
	f := &migrate.File{Root: doc.Content[0]}
	f.Delete("a")
	f.Delete("missing")
	f.Set("b", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "3"})
	f.Set("c", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"})
	out, err := yaml.Marshal(f.Root)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "b: 3\nc: x\n" || f.Get("a") != nil {
		t.Fatalf("got %q", out)
	}
}
