package gamecli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
)

type versionModule struct {
	Name     string `json:"name"`
	Module   string `json:"module"`
	Version  string `json:"version"`
	Revision string `json:"revision,omitempty"`
	Dirty    bool   `json:"dirty,omitempty"`
}

type versionReport struct {
	Modules []versionModule `json:"modules"`
	Go      string          `json:"go"`
	OS      string          `json:"os"`
	Arch    string          `json:"arch"`
}

var versionCommand = &command{
	name:    "version",
	args:    "",
	summary: "Show the game and Go versions",
	define: func(a *app, fs *flag.FlagSet) func() error {
		jsonOutput := fs.Bool("json", false, "write machine-readable JSON")
		return func() error {
			if fs.NArg() != 0 {
				return usagef("expected no arguments, got %d", fs.NArg())
			}
			var info *debug.BuildInfo
			if a.readBuildInfo != nil {
				info, _ = a.readBuildInfo()
			} else {
				info, _ = debug.ReadBuildInfo()
			}
			report := makeVersionReport(info)
			if *jsonOutput {
				data, err := json.MarshalIndent(report, "", "  ")
				if err != nil {
					return err
				}
				_, err = fmt.Fprintln(a.stdout, string(data))
				return err
			}
			writeVersionText(a.stdout, report)
			return nil
		}
	},
}

func makeVersionReport(info *debug.BuildInfo) versionReport {
	report := versionReport{Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH}
	if info != nil {
		if info.GoVersion != "" {
			report.Go = info.GoVersion
		}
	}
	if game, ok := findBuildModule(info, gameModule); ok {
		report.Modules = append(report.Modules, moduleVersion("game", gameModule, game, info))
	}
	if nsgo, ok := findBuildModule(info, "github.com/nsgo-dev/nsgo"); ok {
		report.Modules = append(report.Modules, moduleVersion("nsgo", "github.com/nsgo-dev/nsgo", nsgo, info))
	}
	return report
}

// findBuildModule returns the module path names in info: the main module when game runs as one (go run …@version, go install, a checkout), otherwise the dependency, as in a project's go tool game, where the main module is the project. For the game module it also accepts a main module whose cmd/game is the binary, a fork built under its own module path.
func findBuildModule(info *debug.BuildInfo, path string) (debug.Module, bool) {
	if info == nil {
		return debug.Module{}, false
	}
	if info.Main.Path == path {
		return info.Main, true
	}
	for _, dep := range info.Deps {
		if dep != nil && dep.Path == path {
			return *dep, true
		}
	}
	if path == gameModule && info.Main.Path != "" && info.Path == info.Main.Path+"/cmd/game" {
		return info.Main, true
	}
	return debug.Module{}, false
}

// moduleVersion describes module as the version command prints it. The build's VCS revision and modified flag describe the main module's checkout only, so they are attached to module only when it is info.Main.
func moduleVersion(name, path string, module debug.Module, info *debug.BuildInfo) versionModule {
	version := module.Version
	if version == "" || version == "(devel)" {
		version = "(devel)"
	}
	if module.Replace != nil {
		version = "(devel)"
	}
	result := versionModule{Name: name, Module: path, Version: version}
	if module.Path != info.Main.Path {
		return result
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			result.Revision = setting.Value
		case "vcs.modified":
			result.Dirty = setting.Value == "true"
		}
	}
	return result
}

func writeVersionText(w io.Writer, report versionReport) {
	for _, module := range report.Modules {
		fmt.Fprintf(w, "%s %s (%s)", module.Name, module.Version, module.Module)
		if module.Revision != "" {
			fmt.Fprintf(w, " revision %s", module.Revision)
		}
		if module.Dirty {
			fmt.Fprint(w, " +dirty")
		}
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "go %s %s/%s\n", report.Go, report.OS, report.Arch)
}
