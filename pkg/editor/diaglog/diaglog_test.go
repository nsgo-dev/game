package diaglog

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRedactorMasks(t *testing.T) {
	r := Redactor{Secrets: []string{"stored-agent-key-123"}}
	cases := []struct {
		name     string
		redactor Redactor
		in       string
		leaked   []string
		want     string
	}{
		{name: "macOS home", redactor: Redactor{Home: "/Users/ana"}, in: "open /Users/ana/notes.txt", leaked: []string{"/Users/ana", "ana"}, want: "open <home>/notes.txt"},
		{name: "Linux home", redactor: Redactor{Home: "/home/ana/"}, in: "cd /home/ana/games", leaked: []string{"/home/ana"}, want: "cd <home>/games"},
		{name: "Windows home", redactor: Redactor{Home: `C:\Users\ana`}, in: `C:\Users\ana\game and C:/Users/ana/game and C:\\Users\\ana\\game`, leaked: []string{"Users"}, want: `<home>\game and <home>/game and <home>\\game`},
		{name: "project inside home", redactor: Redactor{Home: "/Users/ana", Project: "/Users/ana/games/secret-quest"}, in: "built /Users/ana/games/secret-quest/main.go", leaked: []string{"secret-quest"}, want: "built <project>/main.go"},
		{name: "data dir", redactor: Redactor{Home: "/Users/ana", Data: "/Users/ana/Library/Caches/nsgo-game-editor"}, in: "/Users/ana/Library/Caches/nsgo-game-editor/logs", want: "<data>/logs"},
		{name: "bearer token", in: "sent Bearer eyJhbGciOi.payload.sig", leaked: []string{"eyJhbGciOi"}, want: "sent Bearer <redacted>"},
		{name: "authorization header", in: "Authorization: Basic dXNlcjpwYXNz", leaked: []string{"dXNlcjpwYXNz"}, want: "Authorization: <redacted>"},
		{name: "cookie header", in: "Cookie: session=abc123; theme=dark", leaked: []string{"abc123"}, want: "Cookie: <redacted>"},
		{name: "PEM key", in: "key -----BEGIN RSA PRIVATE KEY-----\nMIIEow\n-----END RSA PRIVATE KEY----- end", leaked: []string{"MIIEow"}, want: "key <redacted-private-key> end"},
		{name: "env variable", in: "OPENAI_API_KEY=sk_live_value GITHUB_TOKEN=abc DB_PASSWORD=hunter2 PATH=/bin", leaked: []string{"sk_live_value", "abc", "hunter2"}, want: "OPENAI_API_KEY=<redacted> GITHUB_TOKEN=<redacted> DB_PASSWORD=<redacted> PATH=/bin"},
		{name: "API key prefix", in: "using sk-ant-api03-abcdefghijklmnopqrstuvwxyz", leaked: []string{"abcdefghijklmnop"}, want: "using <redacted-key>"},
		{name: "URL", in: "GET https://user:pw@api.example.com/v1/items?token=abc#frag done", leaked: []string{"token=abc", "/v1/items", "user:pw"}, want: "GET https://api.example.com done"},
		{name: "email", in: "signed in as ana.lee@example.org", leaked: []string{"ana.lee"}, want: "signed in as <redacted-email>"},
		{name: "stored agent key", redactor: r, in: "key stored-agent-key-123 rejected", leaked: []string{"stored-agent-key-123"}, want: "key <redacted> rejected"},
		{name: "ordinary text", in: "Built 12 assets in 340ms; scene level_01 saved.", want: "Built 12 assets in 340ms; scene level_01 saved."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.redactor.Redact(tc.in)
			if got != tc.want {
				t.Fatalf("Redact(%q) = %q, want %q", tc.in, got, tc.want)
			}
			for _, leak := range tc.leaked {
				if strings.Contains(got, leak) {
					t.Fatalf("Redact(%q) = %q still contains %q", tc.in, got, leak)
				}
			}
			if again := tc.redactor.Redact(got); again != got {
				t.Fatalf("Redact is not idempotent: %q then %q", got, again)
			}
		})
	}
}

func readRecords(t *testing.T, path string) []record {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []record
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if line == "" {
			continue
		}
		var r record
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("%s: line %q is not a whole JSON record: %v", path, line, err)
		}
		out = append(out, r)
	}
	return out
}

func TestWriterRotatesWithinLimits(t *testing.T) {
	dir := t.TempDir()
	const maxBytes, maxFiles = 512, 3
	w, err := NewWriter(dir, "build", Redactor{}, maxBytes, maxFiles)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		if err := w.WriteLine(fmt.Sprintf("line %03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "build.log*"))
	if len(files) != maxFiles {
		t.Fatalf("files = %v, want %d", files, maxFiles)
	}
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		if st.Size() > maxBytes {
			t.Fatalf("%s is %d bytes, over %d", f, st.Size(), maxBytes)
		}
	}
	current := readRecords(t, filepath.Join(dir, "build.log"))
	if last := current[len(current)-1].Msg; last != "line 199" {
		t.Fatalf("newest record = %q, want line 199", last)
	}
	older := readRecords(t, filepath.Join(dir, "build.log.1"))
	if first := current[0].Msg; older[len(older)-1].Msg >= first {
		t.Fatalf("build.log.1 ends at %q, not before build.log's %q", older[len(older)-1].Msg, first)
	}
}

func TestWriterAppendsAcrossRuns(t *testing.T) {
	dir := t.TempDir()
	for _, msg := range []string{"first run", "second run"} {
		w, err := NewWriter(dir, "editor", Redactor{}, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.WriteLine(msg); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
	got := readRecords(t, filepath.Join(dir, "editor.log"))
	if len(got) != 2 || got[0].Msg != "first run" || got[1].Msg != "second run" || got[0].Stream != "editor" {
		t.Fatalf("records = %+v", got)
	}
}

func TestWriterCapsLongLines(t *testing.T) {
	dir := t.TempDir()
	w, err := NewWriter(dir, "agent", Redactor{}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	huge := strings.Repeat("é", 1<<19) // 1 MiB of two-byte runes
	if err := w.WriteLine(huge); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, strings.Repeat("x", 1<<20)+"\nafter\n"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got := readRecords(t, filepath.Join(dir, "agent.log"))
	if len(got) != 3 {
		t.Fatalf("got %d records, want 3", len(got))
	}
	for _, r := range got[:2] {
		if len(r.Msg) > MaxLineBytes+len(TruncatedMark) || !strings.HasSuffix(r.Msg, TruncatedMark) {
			t.Fatalf("record of %d bytes was not cut at %d", len(r.Msg), MaxLineBytes)
		}
	}
	if got[2].Msg != "after" {
		t.Fatalf("line after the long one = %q", got[2].Msg)
	}
}

func TestWriterSplitsChildOutput(t *testing.T) {
	dir := t.TempDir()
	w, err := NewWriter(dir, "game", Redactor{}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, chunk := range []string{"hel", "lo\r\nwor", "ld\n", "tail"} {
		if _, err := w.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got := readRecords(t, filepath.Join(dir, "game.log"))
	var msgs []string
	for _, r := range got {
		msgs = append(msgs, r.Msg)
	}
	if strings.Join(msgs, "|") != "hello|world|tail" {
		t.Fatalf("lines = %q", msgs)
	}
}

func TestWriterConcurrentWholeLines(t *testing.T) {
	dir := t.TempDir()
	w, err := NewWriter(dir, "mcp", Redactor{}, 4096, 50)
	if err != nil {
		t.Fatal(err)
	}
	const goroutines, perG = 8, 100
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for j := 0; j < perG; j++ {
				if _, err := fmt.Fprintf(w, "writer %d line %d %s\n", g, j, strings.Repeat("z", 40)); err != nil {
					t.Error(err)
				}
			}
		}(g)
	}
	wg.Wait()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "mcp.log*"))
	total := 0
	for _, f := range files {
		for _, r := range readRecords(t, f) {
			if !strings.HasPrefix(r.Msg, "writer ") || !strings.HasSuffix(r.Msg, strings.Repeat("z", 40)) {
				t.Fatalf("partial line %q", r.Msg)
			}
			total++
		}
	}
	if total != goroutines*perG {
		t.Fatalf("kept %d lines, want %d", total, goroutines*perG)
	}
}

func TestExportRedactsAndListsEntries(t *testing.T) {
	dir := t.TempDir()
	// A file an older writer left unredacted must still come out redacted.
	if err := os.WriteFile(filepath.Join(dir, "agent.log.1"), []byte(`{"msg":"token sk-ant-api03-abcdefghijklmnopqrstuvwxyz at /Users/ana/game"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not a log"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := NewWriter(dir, "agent", Redactor{}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.WriteLine("Bearer abc.def at /Users/ana/game"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	redactor := Redactor{Home: "/Users/ana"}
	if err := Export(dir, &buf, Manifest{Version: ManifestVersion, OS: "darwin", Arch: "arm64"}, redactor); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var manifest Manifest
	for _, f := range z.File {
		names = append(names, f.Name)
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, leak := range []string{"/Users/ana", "abcdefghijklmnop", "abc.def"} {
			if strings.Contains(string(b), leak) {
				t.Fatalf("%s leaks %q:\n%s", f.Name, leak, b)
			}
		}
		if f.Name == ManifestName {
			if manifest, err = ParseManifest(b); err != nil {
				t.Fatal(err)
			}
		}
	}
	if strings.Join(names, ",") != "manifest.yaml,agent.log,agent.log.1" {
		t.Fatalf("zip entries = %v", names)
	}
	if len(manifest.Entries) != 2 || manifest.Entries[0].Name != "agent.log" || manifest.Entries[1].Name != "agent.log.1" || manifest.Entries[0].Size == 0 {
		t.Fatalf("manifest entries = %+v", manifest.Entries)
	}
}

func TestExportMissingDir(t *testing.T) {
	var buf bytes.Buffer
	if err := Export(filepath.Join(t.TempDir(), "none"), &buf, Manifest{Version: ManifestVersion}, Redactor{}); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != 1 || z.File[0].Name != ManifestName {
		t.Fatalf("zip entries = %v", z.File)
	}
}

func TestIsLogFile(t *testing.T) {
	for name, want := range map[string]bool{"editor.log": true, "editor.log.2": true, "editor.log.x": false, ".log": false, "editor.zip": false, "editor.logs": false} {
		if got := isLogFile(name); got != want {
			t.Errorf("isLogFile(%q) = %v, want %v", name, got, want)
		}
	}
}
