package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckBuildCatchesAMissingOrChangedBuild(t *testing.T) {
	files := map[string][]byte{
		"index.html":                []byte("<!doctype html>"),
		"app.0123456789.wasm.gz":    {0x1f, 0x8b, 0x08},
		"assets/nsgo.0123456789.js": []byte("start()"),
	}
	write := func(t *testing.T, files map[string][]byte) string {
		t.Helper()
		dir := t.TempDir()
		for name, data := range files {
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	recorded := builtLines(files)
	if err := checkBuild(write(t, files), recorded); err != nil {
		t.Fatalf("the recorded build: %v", err)
	}

	without := func(name string) map[string][]byte {
		out := map[string][]byte{}
		for k, v := range files {
			if k != name {
				out[k] = v
			}
		}
		return out
	}
	edited := without("")
	edited["assets/nsgo.0123456789.js"] = []byte("start(); evil()")
	extra := without("")
	extra["stray.txt"] = []byte("x")
	for _, c := range []struct {
		name, dir, want string
	}{
		{"no build at all", filepath.Join(t.TempDir(), "dist"), "go generate"},
		{"no page", write(t, without("index.html")), "index.html"},
		{"no module", write(t, without("app.0123456789.wasm.gz")), "WebAssembly"},
		{"a file edited by hand", write(t, edited), "nsgo.0123456789.js"},
		{"a file more", write(t, extra), "stray.txt"},
	} {
		err := checkBuild(c.dir, recorded)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error naming %q", c.name, err, c.want)
		}
	}
	// A build recorded without its files' lines, as a dist.inputs edited by hand would be, does not pass either.
	if err := checkBuild(write(t, files), nil); err == nil {
		t.Error("a dist.inputs without built lines passed")
	}
}

func TestSplitBuiltSeparatesTheBuildFromTheSources(t *testing.T) {
	data := "# header\ngo 1.27\nfile a.go 00\nbuilt index.html 11\nbuilt m.wasm.gz 22\n"
	sources, built := splitBuilt([]byte(data))
	if string(sources) != "# header\ngo 1.27\nfile a.go 00\n" || string(built) != "built index.html 11\nbuilt m.wasm.gz 22\n" {
		t.Fatalf("split = %q, %q", sources, built)
	}
}
