package editor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// BuildHookPhase names when a plugin's build hook runs around a release build.
type BuildHookPhase string

const (
	// BuildHookBefore runs a plugin's BuildHooks.Before before Go is compiled.
	BuildHookBefore BuildHookPhase = "before"
	// BuildHookAfter runs a plugin's BuildHooks.After once the packages are built (after the Measure step on the Build and Release screen, after the credits file in game release).
	BuildHookAfter BuildHookPhase = "after"
)

// String returns the phase's canonical name.
func (p BuildHookPhase) String() string { return string(p) }

// Valid reports whether p is BuildHookBefore or BuildHookAfter.
func (p BuildHookPhase) Valid() bool { return p == BuildHookBefore || p == BuildHookAfter }

// BuildHooks are a plugin's code run around a release build, by the editor's Build and Release screen and by game release through the project's editor command (editorcmd's -build-hook mode). They live in the editor binary, so build-time code never ships in the game. Hooks run in plugins: order, only for plugins that are on, and receive no *Editor: they run off the editor goroutine and must not call the editor. A hook writes files only through BuildInfo.WriteFile, and an error fails the build, naming the plugin (BuildHookError).
type BuildHooks struct {
	// Before runs before Go is compiled, for each platform preset the build makes, such as to generate data or validate content.
	Before func(ctx context.Context, b BuildInfo) error
	// After runs once the packages are built, with the entries of b.OutputDir (BuildArtifact), such as to strip debug assets or post-process exports.
	After func(ctx context.Context, b BuildInfo, artifacts []BuildArtifact) error
}

// has reports whether h sets phase's hook.
func (h BuildHooks) has(phase BuildHookPhase) bool {
	switch phase {
	case BuildHookBefore:
		return h.Before != nil
	case BuildHookAfter:
		return h.After != nil
	}
	return false
}

// BuildInfo describes the build a plugin's BuildHooks run around.
type BuildInfo struct {
	// ProjectDir is the project's absolute directory, which holds game.yaml.
	ProjectDir string
	// Platform is the export preset's platform, such as "ios", or empty for one build of several platforms.
	Platform string
	// Targets are the nsgo build targets of the build.
	Targets []string
	// OutputDir is the absolute directory the packages are written to.
	OutputDir string
	// Channel is the distribution channel (direct, store, steam or none), or empty for nsgo's default.
	Channel string
	// DryRun reports that nothing is built: hooks should only check and report, and WriteFile writes nothing.
	DryRun bool
}

var (
	// ErrBuildHookPath is returned by BuildInfo.WriteFile for a path outside both the project and the output directory.
	ErrBuildHookPath = errors.New("editor: build hooks write only under the project or the output directory")
	// ErrBuildHookBinary is returned by BuildInfo.WriteFile for data that is neither text (UTF-8 without NUL bytes) nor a media file by its extension.
	ErrBuildHookBinary = errors.New("editor: build hooks write only text or media files")
)

// WriteFile writes data to name, a path relative to ProjectDir or an absolute one, creating its directories, as a build hook's only way to write a file. It refuses a path outside both ProjectDir and OutputDir, symbolic links included (ErrBuildHookPath), and data that is neither text, valid UTF-8 without NUL bytes, nor a media file by its extension, such as .png, .ogg or .ttf (ErrBuildHookBinary), as every file a person reads in this repository's formats is text. In a dry run it checks the same and writes nothing.
func (b BuildInfo) WriteFile(name string, data []byte) error {
	target, err := b.hookPath(name)
	if err != nil {
		return err
	}
	if !isBuildHookMedia(target) && (!utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0) {
		return fmt.Errorf("%w: %s", ErrBuildHookBinary, name)
	}
	if b.DryRun {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0o644)
}

// hookPath returns name as an absolute path inside ProjectDir or OutputDir, after following symbolic links of the directories that already exist.
func (b BuildInfo) hookPath(name string) (string, error) {
	if name == "" || b.ProjectDir == "" {
		return "", fmt.Errorf("%w: %q", ErrBuildHookPath, name)
	}
	target := name
	if !filepath.IsAbs(target) {
		target = filepath.Join(b.ProjectDir, target)
	}
	target = filepath.Clean(target)
	resolved := resolveExisting(target)
	for _, root := range []string{b.ProjectDir, b.OutputDir} {
		if root == "" {
			continue
		}
		root = resolveExisting(filepath.Clean(root))
		if rel, err := filepath.Rel(root, resolved); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return target, nil
		}
	}
	return "", fmt.Errorf("%w: %s", ErrBuildHookPath, name)
}

// resolveExisting follows the symbolic links of p's longest existing prefix and appends the rest of p unchanged.
func resolveExisting(p string) string {
	rest := ""
	for cur := p; ; {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// isBuildHookMedia reports whether name's extension is a media format that is binary by nature: images and compressed textures, audio, video, fonts and model buffers.
func isBuildHookMedia(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".avif", ".ico", ".icns", ".hdr", ".exr",
		".ktx2", ".dds", ".basis",
		".wav", ".ogg", ".opus", ".mp3", ".flac", ".m4a", ".aac", ".caf",
		".mp4", ".webm",
		".ttf", ".otf", ".woff", ".woff2",
		".glb", ".bin":
		return true
	}
	return false
}

// BuildArtifact is one entry of the output directory once the packages are built, as BuildHooks.After receives it.
type BuildArtifact struct {
	// Path is the entry's absolute path.
	Path string
	// Dir reports whether the entry is a directory, such as a target's unpacked app.
	Dir bool
}

// buildArtifacts lists the entries directly inside dir, sorted by name; a missing dir has none.
func buildArtifacts(dir string) ([]BuildArtifact, error) {
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]BuildArtifact, len(entries))
	for i, e := range entries {
		out[i] = BuildArtifact{Path: filepath.Join(dir, e.Name()), Dir: e.IsDir()}
	}
	return out, nil
}

// BuildHookError reports a plugin's build hook that failed.
type BuildHookError struct {
	// Plugin is the plugin's name.
	Plugin string
	// Phase is the hook that failed.
	Phase BuildHookPhase
	// Err is what the hook returned.
	Err error
}

// Error names the plugin, the phase and what the hook returned.
func (e *BuildHookError) Error() string {
	return fmt.Sprintf("plugin %s: build hook %s: %v", e.Plugin, e.Phase, e.Err)
}

// Unwrap returns what the hook returned, so errors.Is and errors.As see through a BuildHookError.
func (e *BuildHookError) Unwrap() error { return e.Err }

// pluginBuildHooks are a plugin's BuildHooks, captured on the editor goroutine for a build that runs on another.
type pluginBuildHooks struct {
	plugin string
	hooks  BuildHooks
}

// activeBuildHooks returns the BuildHooks of the plugins that are on and set at least one hook, in plugins: order.
func (e *Editor) activeBuildHooks() []pluginBuildHooks {
	var out []pluginBuildHooks
	for _, p := range e.activePlugins() {
		if p.BuildHooks.Before != nil || p.BuildHooks.After != nil {
			out = append(out, pluginBuildHooks{plugin: p.Name, hooks: p.BuildHooks})
		}
	}
	return out
}

// buildHookNames returns the names of the plugins in hooks that set phase's hook, in order.
func buildHookNames(hooks []pluginBuildHooks, phase BuildHookPhase) []string {
	var names []string
	for _, h := range hooks {
		if h.hooks.has(phase) {
			names = append(names, h.plugin)
		}
	}
	return names
}

// BuildHookPlugins returns the names of the plugins that are on and set phase's build hook, in plugins: order: those RunBuildHooks runs.
func (e *Editor) BuildHookPlugins(phase BuildHookPhase) []string {
	if e == nil {
		return nil
	}
	return buildHookNames(e.activeBuildHooks(), phase)
}

// RunBuildHooks runs phase's build hook of every plugin that is on, in plugins: order, around the build info describes, and returns the names of the plugins whose hooks ran. BuildHookAfter hooks receive the entries of info.OutputDir. It stops at the first hook that fails, returning a *BuildHookError naming its plugin, and at ctx's cancellation. The hooks run on the calling goroutine, so call it on an editor that is not shown, as editorcmd's -build-hook mode does; the Build and Release screen runs them on its build goroutine instead, off the editor goroutine.
func (e *Editor) RunBuildHooks(ctx context.Context, phase BuildHookPhase, info BuildInfo) ([]string, error) {
	if !phase.Valid() {
		return nil, fmt.Errorf("editor: unknown build hook phase %q", phase)
	}
	if e == nil {
		return nil, nil
	}
	return runBuildHooks(ctx, e.activeBuildHooks(), phase, info, nil)
}

// runBuildHooks runs phase's hook of each of hooks in order with a copy of info, calling started with each plugin's name before its hook runs, and returns the names of those that ran.
func runBuildHooks(ctx context.Context, hooks []pluginBuildHooks, phase BuildHookPhase, info BuildInfo, started func(plugin string)) ([]string, error) {
	var artifacts []BuildArtifact
	if phase == BuildHookAfter && len(buildHookNames(hooks, phase)) > 0 {
		var err error
		if artifacts, err = buildArtifacts(info.OutputDir); err != nil {
			return nil, fmt.Errorf("editor: build hooks %s: list artifacts: %w", phase, err)
		}
	}
	var ran []string
	for _, h := range hooks {
		if !h.hooks.has(phase) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return ran, err
		}
		if started != nil {
			started(h.plugin)
		}
		b := info
		b.Targets = slices.Clone(info.Targets)
		var err error
		if phase == BuildHookBefore {
			err = h.hooks.Before(ctx, b)
		} else {
			err = h.hooks.After(ctx, b, slices.Clone(artifacts))
		}
		ran = append(ran, h.plugin)
		if err != nil {
			return ran, &BuildHookError{Plugin: h.plugin, Phase: phase, Err: err}
		}
	}
	return ran, nil
}

// pluginStepPhase returns the hook phase a plugin build step runs, and false for a built-in step.
func pluginStepPhase(id BuildStepID) (BuildHookPhase, bool) {
	switch id {
	case BuildStepPluginsBefore:
		return BuildHookBefore, true
	case BuildStepPluginsAfter:
		return BuildHookAfter, true
	}
	return "", false
}
