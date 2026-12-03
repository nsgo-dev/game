package gamecli

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/format"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"text/template"

	"github.com/nsgo-dev/game/internal/semver"
	"github.com/nsgo-dev/game/pkg/gameplugin"
	"github.com/nsgo-dev/game/pkg/gameplugin/manifest"
)

// pluginTemplatesFS holds the files game plugin new renders into a new Go plugin module. They sit under an underscore directory so the go command ignores them, and their .github directory is outside this repository's own workflows, which the Depot runner lint in check.yml covers.
//
//go:embed all:_templates/plugin
var pluginTemplatesFS embed.FS

// The kinds game plugin new scaffolds: both halves of a Go plugin (the default), one of them, or a script mod.
const (
	pluginKindBoth    = "both"
	pluginKindRuntime = "runtime"
	pluginKindEditor  = "editor"
	pluginKindMod     = "mod"
)

// pluginKinds are the values -kind takes, the default first.
var pluginKinds = []string{pluginKindBoth, pluginKindRuntime, pluginKindEditor, pluginKindMod}

// pluginNewOptions are what game plugin new was asked for.
type pluginNewOptions struct {
	// name is the plugin's name, which follows manifest.ValidateName.
	name string
	// module is the new module's path; empty means example.com/<name>.
	module string
	// kind is one of pluginKinds; empty means pluginKindBoth.
	kind string
	// dir is the directory the plugin is written into; empty means ./<name>.
	dir string
}

// pluginNewData is what the plugin templates render with.
type pluginNewData struct {
	// Name is the plugin's name, in plugin.yaml, game.yaml and the runtime component's key.
	Name string
	// Title is Name in title case, for labels people read.
	Title string
	// Module is the plugin's Go module path.
	Module string
	// Package is the runtime package's name and directory: Name without its dashes.
	Package string
	// EditorPackage is the editor package's name and directory: Package followed by "editor".
	EditorPackage string
	// RuntimePath and EditorPath are the import paths of the two packages, empty for a half the kind leaves out.
	RuntimePath, EditorPath string
	// Runtime and Editor report which halves the kind writes.
	Runtime, Editor bool
}

// pluginTemplateFile is one file of the plugin templates and where it goes in the new module.
type pluginTemplateFile struct {
	// src is its slash-separated path under _templates/plugin.
	src string
	// dst is its slash-separated path in the module, rendered with pluginNewData.
	dst string
	// runtime and editor report whether a kind writing that half writes the file; a file with neither is written for every Go kind.
	runtime, editor bool
}

// pluginTemplateFiles are the files of a Go plugin module besides go.mod, go.sum and plugin.yaml, which game plugin new writes from code.
var pluginTemplateFiles = []pluginTemplateFile{
	{src: "README.md.tmpl", dst: "README.md"},
	{src: "ci.yml", dst: ".github/workflows/ci.yml"},
	{src: "runtime/plugin.go.tmpl", dst: "{%.Package%}/{%.Package%}.go", runtime: true},
	{src: "runtime/plugin_test.go.tmpl", dst: "{%.Package%}/{%.Package%}_test.go", runtime: true},
	{src: "editor/plugin.go.tmpl", dst: "{%.EditorPackage%}/plugin.go", editor: true},
	{src: "editor/plugin_test.go.tmpl", dst: "{%.EditorPackage%}/plugin_test.go", editor: true},
	{src: "testdata/game.yaml.tmpl", dst: "testdata/project/game.yaml", editor: true},
	{src: "testdata/main.scene.yaml.tmpl", dst: "testdata/project/scenes/main.scene.yaml", editor: true},
}

// pluginPackageClashes are the names the templates import or declare at package level, which a plugin's package name must not shadow.
var pluginPackageClashes = []string{"core", "editor", "entities", "errors", "fmt", "gameplugin", "manifest", "math", "os", "reflect", "sceneformat", "slices", "strings", "testing"}

// pluginNameStart is what a plugin's name must start with for its packages to be named after it: a Go package name starts with a letter.
var pluginNameStart = regexp.MustCompile(`^[a-z]`)

// pluginNew scaffolds a plugin as opts describes: a Go module for the Go kinds, which it then points at this command's version of the game module with go get -tool and go mod tidy, or a script mod written as game mod new writes one.
func pluginNew(a *app, opts pluginNewOptions) error {
	if err := manifest.ValidateName(opts.name); err != nil {
		return usagef("%v", err)
	}
	kind := opts.kind
	if kind == "" {
		kind = pluginKindBoth
	}
	if !slices.Contains(pluginKinds, kind) {
		return usagef("-kind %q is not one of %s", kind, strings.Join(pluginKinds, ", "))
	}
	dir := opts.dir
	if dir == "" {
		dir = opts.name
	}
	if err := refuseNonEmptyDir(dir); err != nil {
		return err
	}
	if kind == pluginKindMod {
		if opts.module != "" {
			return usagef("-module is for the Go kinds; a script mod has no module")
		}
		return runModNew(a, modFlags{name: titleFromSlug(opts.name), id: "com.example." + opts.name, author: "Mod Author"}, []string{dir})
	}

	module := opts.module
	if module == "" {
		module = "example.com/" + opts.name
	}
	if err := manifest.ValidateModulePath(module); err != nil {
		return usagef("-module %q: %v", module, err)
	}
	data, err := pluginData(opts.name, module, kind)
	if err != nil {
		return err
	}
	version := toolVersion()
	files, err := renderPluginModule(data, version)
	if err != nil {
		return err
	}
	if err := writeProject(dir, files); err != nil {
		return err
	}
	for _, f := range files {
		if !f.dir {
			fmt.Fprintln(a.stdout, filepath.Join(dir, filepath.FromSlash(f.name)))
		}
	}
	steps := [][]string{{"get", "-tool", gameTool + "@" + version}, {"mod", "tidy"}}
	for i, args := range steps {
		if err := runGo(dir, a.stdout, a.stderr, args...); err != nil {
			rest := make([]string, len(steps)-i)
			for j, r := range steps[i:] {
				rest[j] = "go " + strings.Join(r, " ")
			}
			return fmt.Errorf("go %s in %s: %w; the plugin's files are written, so run %s there once it can succeed", strings.Join(args, " "), dir, err, strings.Join(rest, " && "))
		}
	}
	fmt.Fprintf(a.stdout, "\ncd %s && go tool nsgo test ./...\n", shellWord(dir, runtime.GOOS))
	return nil
}

// refuseNonEmptyDir returns an error when dir exists and is not an empty directory, so game plugin new never mixes its files with others.
func refuseNonEmptyDir(dir string) error {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case len(entries) > 0:
		return fmt.Errorf("%s is not empty; give game plugin new a new or empty directory", dir)
	}
	return nil
}

// pluginData returns what the templates render for a plugin called name in module, of kind, or a usage error when its packages cannot be named after it.
func pluginData(name, module, kind string) (pluginNewData, error) {
	pkg := strings.ReplaceAll(name, "-", "")
	if !pluginNameStart.MatchString(name) || token.IsKeyword(pkg) || slices.Contains(pluginPackageClashes, pkg) {
		return pluginNewData{}, usagef("plugin name %q cannot name a Go package; start it with a letter and avoid Go keywords and %s", name, strings.Join(pluginPackageClashes, ", "))
	}
	d := pluginNewData{
		Name:          name,
		Title:         titleFromSlug(name),
		Module:        module,
		Package:       pkg,
		EditorPackage: pkg + "editor",
		Runtime:       kind == pluginKindBoth || kind == pluginKindRuntime,
		Editor:        kind == pluginKindBoth || kind == pluginKindEditor,
	}
	if d.Runtime {
		d.RuntimePath = module + "/" + d.Package
	}
	if d.Editor {
		d.EditorPath = module + "/" + d.EditorPackage
	}
	return d, nil
}

// renderPluginModule returns the files of a new plugin module for data, directories before what they hold, requiring version of the game module: go.mod and go.sum from the default project template, so the module resolves the same NSGo and other modules a new game does before go get -tool moves it to version, plugin.yaml encoded from data, and the rendered templates.
func renderPluginModule(data pluginNewData, version string) ([]projectFile, error) {
	starter := projectTemplates[0].files
	goMod, err := fs.ReadFile(starter, "go.mod.tmpl")
	if err != nil {
		return nil, fmt.Errorf("template %s: %w", projectTemplates[0].name, err)
	}
	goMod, err = renderPluginText("go.mod", goMod, newData{Module: data.Module}, "{{", "}}")
	if err != nil {
		return nil, err
	}
	goSum, err := fs.ReadFile(starter, "go.sum")
	if err != nil {
		return nil, fmt.Errorf("template %s: %w", projectTemplates[0].name, err)
	}
	engine, err := pluginEngine(version, goMod)
	if err != nil {
		return nil, err
	}
	m := manifest.Manifest{
		ManifestVersion: manifest.ManifestVersion,
		Name:            data.Name,
		Module:          data.Module,
		Description:     pluginDescription(data),
		Engine:          engine,
		API:             gameplugin.APIVersion,
		Entries:         manifest.Entries{Runtime: data.RuntimePath, Editor: data.EditorPath},
		Contributes:     pluginContributes(data),
	}
	encoded, err := manifest.Encode(m)
	if err != nil {
		return nil, fmt.Errorf("plugin.yaml: %w", err)
	}
	pluginYAML := append([]byte("# yaml-language-server: $schema="+manifest.SchemaURL+"\n"), encoded...)

	files := []projectFile{
		{name: "go.mod", content: goMod},
		{name: "go.sum", content: goSum},
		{name: manifest.FileName, content: pluginYAML},
	}
	for _, f := range pluginTemplateFiles {
		if (f.runtime && !data.Runtime) || (f.editor && !data.Editor) {
			continue
		}
		src, err := fs.ReadFile(pluginTemplatesFS, "_templates/plugin/"+f.src)
		if err != nil {
			return nil, err
		}
		content := src
		if strings.HasSuffix(f.src, ".tmpl") {
			if content, err = renderPluginText(f.src, src, data, "{%", "%}"); err != nil {
				return nil, err
			}
		}
		if strings.HasSuffix(f.dst, ".go") {
			// The conditional imports leave groups unsorted for some kinds; gofmt sorts them, as go tool nsgo check expects.
			if content, err = format.Source(content); err != nil {
				return nil, fmt.Errorf("%s: %w", f.src, err)
			}
		}
		dst, err := renderPluginText(f.src+" path", []byte(f.dst), data, "{%", "%}")
		if err != nil {
			return nil, err
		}
		files = append(files, projectFile{name: string(dst), content: content})
	}
	return withParentDirs(files), nil
}

// renderPluginText renders src, called name, with data, failing on a missing key. The plugin's Go templates use {% %} as delimiters, since Go composite literals are full of {{.
func renderPluginText(name string, src []byte, data any, left, right string) ([]byte, error) {
	t, err := template.New(name).Delims(left, right).Option("missingkey=error").Parse(string(src))
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// withParentDirs returns files sorted by path with an entry for every directory that holds one, before what it holds, as writeProject wants them.
func withParentDirs(files []projectFile) []projectFile {
	seen := map[string]bool{}
	var out []projectFile
	slices.SortFunc(files, func(a, b projectFile) int { return strings.Compare(a.name, b.name) })
	for _, f := range files {
		var parents []string
		for d := path.Dir(f.name); d != "."; d = path.Dir(d) {
			parents = append(parents, d)
		}
		for _, d := range slices.Backward(parents) {
			if !seen[d] {
				seen[d] = true
				out = append(out, projectFile{name: d, dir: true})
			}
		}
		out = append(out, f)
	}
	return out
}

// gameRequirement matches the game module's requirement in a go.mod.
var gameRequirement = regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(gameModule) + `\s+(v\S+)`)

// pluginEngine returns plugin.yaml's engine constraint: the minor release series of version, the game module's version a new plugin requires, such as >=0.4.0 <0.5.0 for v0.4.2. A version that is no release, such as main for a development build, takes the series of the game module goMod requires, which the default template keeps at most a few commits behind main.
func pluginEngine(version string, goMod []byte) (string, error) {
	v, err := semver.Parse(version)
	if err != nil {
		sub := gameRequirement.FindSubmatch(goMod)
		if sub == nil {
			return "", fmt.Errorf("the default template's go.mod requires no %s", gameModule)
		}
		if v, err = semver.Parse(string(sub[1])); err != nil {
			return "", fmt.Errorf("the default template's go.mod: %w", err)
		}
	}
	return fmt.Sprintf(">=%d.%d.0 <%d.%d.0", v.Major, v.Minor, v.Major, v.Minor+1), nil
}

// pluginDescription returns plugin.yaml's description for data.
func pluginDescription(d pluginNewData) string {
	switch {
	case d.Runtime && d.Editor:
		return "The " + d.Name + " component with an editor panel and command"
	case d.Runtime:
		return "The " + d.Name + " component"
	default:
		return "An editor panel and command"
	}
}

// Names the templates register, which plugin.yaml's contributes lists and the generated tests compare with the code.
const (
	pluginPanelID       = "overview"
	pluginResetCommand  = "reset"
	pluginSnapCommand   = "snap"
	pluginAgentToolPart = "plugin."
)

// pluginContributes returns plugin.yaml's contributes for data: the component the runtime half registers and the panel, command and agent tool the editor half adds.
func pluginContributes(d pluginNewData) *manifest.Contributes {
	c := &manifest.Contributes{}
	if d.Runtime {
		c.Components = []string{d.Name}
	}
	if d.Editor {
		command := pluginSnapCommand
		if d.Runtime {
			command = pluginResetCommand
		}
		c.Editor = &manifest.EditorContributes{Panels: []string{pluginPanelID}, Commands: []string{command}}
		c.AgentTools = []string{pluginAgentToolPart + d.Name + "." + command}
	}
	return c
}
