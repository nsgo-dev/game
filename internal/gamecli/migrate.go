package gamecli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/gameplugin/manifest"
	"github.com/nsgo-dev/game/pkg/project"
	"go.yaml.in/yaml/v3"
)

// migrateCommand upgrades a version 1 game.yaml to version 2, moving editor.plugins into top-level plugins:.
var migrateCommand = &command{
	name:        "migrate",
	args:        "[dir | game.yaml]",
	summary:     "Upgrade a version 1 game.yaml to version 2, moving editor.plugins into top-level plugins:",
	define:      defineMigrate,
	prepareArgs: hoistFlags(map[string]bool{"check": false, "dry-run": false, "in": true}),
	complete: map[string]completion{
		"": filePaths,
	},
}

func defineMigrate(a *app, fs *flag.FlagSet) func() error {
	inArg := inFlag(fs, "", "project directory or game.yaml path (alternative to the positional argument; defaults to the current directory)")
	check := fs.Bool("check", false, "exit 1 if game.yaml needs migration without modifying it")
	dryRun := fs.Bool("dry-run", false, "print whether a version 1 game.yaml would be migrated without modifying it")

	return func() error {
		if *check && *dryRun {
			return usagef("-check and -dry-run cannot be combined")
		}
		target := strings.TrimSpace(*inArg)
		switch {
		case target != "" && fs.NArg() > 0:
			return usagef("specify either -in or a positional path, not both")
		case fs.NArg() > 1:
			return usagef("expected at most one project directory or game.yaml path, got %d", fs.NArg())
		case fs.NArg() == 1:
			target = fs.Arg(0)
		case target == "":
			target = "."
		}
		mode := migrateWrite
		switch {
		case *check:
			mode = migrateCheck
		case *dryRun:
			mode = migrateDryRun
		}
		changed, filePath, err := migrateGameYAML(a, target, mode)
		if err != nil {
			return err
		}
		if changed && mode == migrateDryRun {
			fmt.Fprintf(a.stdout, "would migrate %s to version %d\n", filePath, project.CurrentVersion)
		} else if changed {
			fmt.Fprintf(a.stdout, "migrated %s to version %d\n", filePath, project.CurrentVersion)
		} else if !*check {
			fmt.Fprintf(a.stdout, "%s is already at version %d\n", filePath, project.CurrentVersion)
		}
		return nil
	}
}

// hoistFlags moves recognized flags written after positional arguments (such as `game plugin sync -check` or `game migrate dir -check`) in front of them so flag.FlagSet parses them cleanly. Unknown flags and anything after `--` are left in place.
func hoistFlags(takesValue map[string]bool) func([]string) []string {
	return func(args []string) []string {
		var flags, rest []string
		for i := 0; i < len(args); i++ {
			arg := args[i]
			if arg == "--" {
				rest = append(rest, args[i:]...)
				break
			}
			if !strings.HasPrefix(arg, "-") || arg == "-" {
				rest = append(rest, arg)
				continue
			}
			trimmed := strings.TrimLeft(arg, "-")
			name, _, hasEq := strings.Cut(trimmed, "=")
			needsVal, ok := takesValue[name]
			if !ok {
				rest = append(rest, arg)
				continue
			}
			flags = append(flags, arg)
			if needsVal && !hasEq && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		}
		return append(flags, rest...)
	}
}

// migrateMode selects whether migrateGameYAML writes the upgraded file, fails on a version 1 file, or only reports that it would change.
type migrateMode int

const (
	migrateWrite migrateMode = iota
	migrateCheck
	migrateDryRun
)

// migrateGameYAML upgrades target (a project directory or game.yaml file) from version 1 to version 2.
// When already at version 2 and valid, it is a no-op and returns changed=false.
// In migrateCheck mode a version 1 file is never modified and an error is returned; in migrateDryRun mode it is never modified and changed=true is returned.
func migrateGameYAML(a *app, target string, mode migrateMode) (bool, string, error) {
	filePath := target
	dir := filepath.Dir(target)
	info, err := os.Stat(target)
	if err != nil {
		return false, "", err
	}
	if info.IsDir() {
		dir = target
		filePath = filepath.Join(target, project.FileName)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return false, filePath, err
	}
	out, changed, err := migrateGameYAMLBytes(data, func(pluginName string) (string, error) {
		return resolveMigratedPluginModule(a, dir, pluginName)
	})
	if err != nil {
		return false, filePath, err
	}
	if !changed {
		return false, filePath, nil
	}
	switch mode {
	case migrateDryRun:
		return true, filePath, nil
	case migrateCheck:
		return true, filePath, fmt.Errorf("%s is version 1 and needs migration to version %d (run 'game migrate')", filePath, project.CurrentVersion)
	}
	if err := replaceFile(filePath, out); err != nil {
		return false, filePath, err
	}
	return true, filePath, nil
}

// migrateGameYAMLBytes migrates a v1 game.yaml document to canonical v2 YAML.
// If data is already a valid v2 game.yaml, it returns (data, false, nil).
func migrateGameYAMLBytes(data []byte, resolveModule func(pluginName string) (string, error)) ([]byte, bool, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, false, errors.New("empty game.yaml")
	}
	// Reject trailing YAML documents before inspecting the first document.
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, false, fmt.Errorf("decode game.yaml: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, false, errors.New("unexpected trailing YAML document in game.yaml")
		}
		return nil, false, fmt.Errorf("decode game.yaml: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, false, errors.New("game.yaml must be a YAML mapping")
	}
	root := doc.Content[0]

	versionIdx := -1
	editorIdx := -1
	pluginsIdx := -1
	for i := 0; i+1 < len(root.Content); i += 2 {
		switch root.Content[i].Value {
		case "version":
			versionIdx = i
		case "editor":
			editorIdx = i
		case "plugins":
			pluginsIdx = i
		}
	}
	if versionIdx < 0 {
		_, err := project.Parse(data)
		return nil, false, err
	}
	verNode := root.Content[versionIdx+1]
	if verNode.Kind == yaml.ScalarNode && verNode.ShortTag() == "!!int" && verNode.Value == "2" {
		if _, err := project.Parse(data); err != nil {
			return nil, false, err
		}
		return data, false, nil
	}
	if verNode.Kind != yaml.ScalarNode || verNode.ShortTag() != "!!int" || verNode.Value != "1" {
		_, err := project.Parse(data)
		return nil, false, err
	}
	if pluginsIdx >= 0 {
		return nil, false, errors.New("game.yaml version 1 must not declare top-level plugins")
	}

	var editorPlugins []string
	if editorIdx >= 0 {
		edVal := root.Content[editorIdx+1]
		if edVal.Tag != "!!null" {
			var edBuf bytes.Buffer
			enc := yaml.NewEncoder(&edBuf)
			if err := enc.Encode(edVal); err != nil {
				return nil, false, fmt.Errorf("editor section: %w", err)
			}
			_ = enc.Close()
			type v1Editor struct {
				Plugins []string `yaml:"plugins"`
			}
			var ed v1Editor
			edDec := yaml.NewDecoder(bytes.NewReader(edBuf.Bytes()))
			edDec.KnownFields(true)
			if err := edDec.Decode(&ed); err != nil {
				return nil, false, fmt.Errorf("editor section: %w", err)
			}
			editorPlugins = ed.Plugins
		}
		// Drop the removed editor section from the root mapping.
		root.Content = append(root.Content[:editorIdx], root.Content[editorIdx+2:]...)
		if versionIdx > editorIdx {
			versionIdx -= 2
		}
	}

	// Upgrade version scalar to 2.
	root.Content[versionIdx+1].Value = "2"

	if len(editorPlugins) > 0 {
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, name := range editorPlugins {
			mod, err := resolveModule(name)
			if err != nil {
				return nil, false, fmt.Errorf("resolve module for plugin %q: %w", name, err)
			}
			entry := &yaml.Node{
				Kind: yaml.MappingNode,
				Tag:  "!!map",
				Content: []*yaml.Node{
					{Kind: yaml.ScalarNode, Tag: "!!str", Value: "name"},
					{Kind: yaml.ScalarNode, Tag: "!!str", Value: name},
					{Kind: yaml.ScalarNode, Tag: "!!str", Value: "module"},
					{Kind: yaml.ScalarNode, Tag: "!!str", Value: mod},
				},
			}
			seq.Content = append(seq.Content, entry)
		}
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "plugins"},
			seq,
		)
	}

	var transformed bytes.Buffer
	enc := yaml.NewEncoder(&transformed)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, false, fmt.Errorf("encode migrated game.yaml: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, false, fmt.Errorf("encode migrated game.yaml: %w", err)
	}

	f, err := project.Parse(transformed.Bytes())
	if err != nil {
		return nil, false, err
	}
	out, err := project.Encode(f)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// goModule matches the JSON objects emitted by `go list -m -json all`.
type goModule struct {
	Path    string    `json:"Path"`
	Version string    `json:"Version"`
	Main    bool      `json:"Main"`
	Dir     string    `json:"Dir"`
	Replace *goModule `json:"Replace"`
}

func (m goModule) effectiveDir() string {
	if m.Dir != "" {
		return m.Dir
	}
	if m.Replace != nil && m.Replace.Dir != "" {
		return m.Replace.Dir
	}
	return ""
}

func (m goModule) effectiveVersion() string {
	if m.Main {
		return "(local)"
	}
	if m.Replace != nil {
		if m.Replace.Version == "" {
			return "(devel)"
		}
		return m.Replace.Version
	}
	return m.Version
}

// readGoModPath parses the `module` directive from dir/go.mod, returning "" if absent.
func readGoModPath(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				return strings.Trim(fields[0], `"`)
			}
		}
	}
	return ""
}

// listGoModules runs `go list -m -json all` in dir and decodes every module entry.
func listGoModules(a *app, dir string) ([]goModule, error) {
	var stdout, stderr bytes.Buffer
	if err := a.goRun(dir, []string{"list", "-m", "-json", "all"}, &stdout, &stderr); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("go list -m -json all: %w: %s", err, msg)
		}
		return nil, fmt.Errorf("go list -m -json all: %w", err)
	}
	dec := json.NewDecoder(&stdout)
	var mods []goModule
	for {
		var m goModule
		err := dec.Decode(&m)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse go list -m -json output: %w", err)
		}
		mods = append(mods, m)
	}
	return mods, nil
}

// resolveMigratedPluginModule finds the Go module path for a v1 editor.plugins name:
// first by checking plugin.yaml in every imported module from go.mod, then falling back
// to the project's own module path (hand-wired plugin).
func resolveMigratedPluginModule(a *app, dir, pluginName string) (string, error) {
	mainMod := readGoModPath(dir)
	absDir, _ := filepath.Abs(dir)
	if mods, err := listGoModules(a, dir); err == nil {
		if mainMod == "" {
			for _, mod := range mods {
				if mod.Main && absDir != "" && sameCleanPath(mod.effectiveDir(), absDir) {
					mainMod = mod.Path
					break
				}
			}
			if mainMod == "" {
				for _, mod := range mods {
					if mod.Main {
						mainMod = mod.Path
						break
					}
				}
			}
		}
		for _, mod := range mods {
			if mod.Path == mainMod {
				continue
			}
			modDir := mod.effectiveDir()
			if modDir == "" {
				continue
			}
			m, err := manifest.ParseFS(os.DirFS(modDir), ".")
			if err != nil {
				continue
			}
			if m.Name == pluginName {
				return m.Module, nil
			}
		}
	}
	if mainMod == "" {
		return "", fmt.Errorf("no go.mod found in %s to determine module path for hand-wired plugin %q", dir, pluginName)
	}
	return mainMod, nil
}

func sameCleanPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
