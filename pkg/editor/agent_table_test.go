package editor

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAgentDefinitionsRoundTripAndStrictDecode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agents.yaml")
	agents := []AgentDefinition{
		{ID: "zeta", Label: "Zeta", Binary: "zeta", Adapter: AgentAdapterACP, ACPArgs: []string{"acp"}},
		{ID: "alpha", Label: "Alpha", Binary: "alpha", Adapter: AgentAdapterACP, ACPArgs: []string{"--acp"}, ACPFallbacks: [][]string{{"--legacy"}}},
	}
	if err := SaveAgentDefinitions(path, agents); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadAgentDefinitions(path)
	if err != nil {
		t.Fatal(err)
	}
	// The rows keep their order: it is the order the composer tries them in.
	if len(got) != 2 || got[0].ID != "zeta" || got[1].ID != "alpha" {
		t.Fatalf("rows = %+v", got)
	}
	if err := SaveAgentDefinitions(path, got); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(path)
	if !bytes.Equal(first, second) {
		t.Fatalf("round trip changed file:\n%s\n%s", first, second)
	}
	for name, doc := range map[string]string{
		"unknown field":     "version: 1\nagents:\n  - id: x\n    label: X\n    bin: x\n    adapter: acp\n    acp_args: [acp]\n    unknown: true\n",
		"missing version":   "agents: []\n",
		"future version":    "version: 2\nagents: []\n",
		"acp without args":  "version: 1\nagents:\n  - id: x\n    label: X\n    bin: x\n    adapter: acp\n",
		"duplicate id":      "version: 1\nagents:\n  - {id: x, label: X, bin: x, adapter: claude}\n  - {id: x, label: Y, bin: y, adapter: codex}\n",
		"flag as binary":    "version: 1\nagents:\n  - {id: x, label: X, bin: --x, adapter: claude}\n",
		"native with acp":   "version: 1\nagents:\n  - {id: x, label: X, bin: x, adapter: claude, acp_args: [acp]}\n",
		"second document":   "version: 1\nagents: []\n---\nversion: 1\n",
		"bad model flag":    "version: 1\nagents:\n  - {id: x, label: X, bin: x, adapter: acp, acp_args: [acp], model_flag: model}\n",
		"empty fallback":    "version: 1\nagents:\n  - {id: x, label: X, bin: x, adapter: acp, acp_args: [acp], acp_fallbacks: [[]]}\n",
		"uppercase id":      "version: 1\nagents:\n  - {id: X, label: X, bin: x, adapter: claude}\n",
		"duplicate mapping": "version: 1\nversion: 1\nagents: []\n",
	} {
		if _, err := LoadAgentDefinitions(writeAgentTable(t, doc)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// Every built-in ACP row starts the agent as an ACP server; a row without acp_args would start an interactive agent that never answers initialize.
func TestBuiltinAgentDefinitionsAreValid(t *testing.T) {
	defs := BuiltinAgentDefinitions()
	if _, err := EncodeAgentDefinitions(&AgentDefinitionsFile{Version: AgentDefinitionsVersion, Agents: defs}); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"gemini": {"--acp"}, "opencode": {"acp"}, "kimi": {"acp"}}
	for _, def := range defs {
		if def.Adapter != AgentAdapterACP {
			continue
		}
		if !slices.Equal(def.ACPArgs, want[def.ID]) {
			t.Errorf("%s acp_args = %v, want %v", def.ID, def.ACPArgs, want[def.ID])
		}
	}
	// OpenCode does not ask before it edits files or runs commands, so only its row waits to be named.
	for _, def := range defs {
		if def.ExplicitOnly != (def.ID == "opencode") {
			t.Errorf("%s explicit_only = %v", def.ID, def.ExplicitOnly)
		}
	}
}

func TestUserAgentDefinitionsMergeWithBuiltins(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	defs, err := UserAgentDefinitions()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(defs, BuiltinAgentDefinitions(), func(a, b AgentDefinition) bool { return a.ID == b.ID }) {
		t.Fatalf("without agents.yaml = %+v", defs)
	}
	path, err := DefaultAgentDefinitionsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveAgentDefinitions(path, []AgentDefinition{
		{ID: "goose", Label: "Goose", Binary: "goose", Adapter: AgentAdapterACP, ACPArgs: []string{"acp"}},
		{ID: "gemini", Label: "Gemini", Binary: "/opt/gemini", Adapter: AgentAdapterACP, ACPArgs: []string{"--acp"}},
	}); err != nil {
		t.Fatal(err)
	}
	defs, err = UserAgentDefinitions()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, def := range defs {
		ids = append(ids, def.ID)
	}
	if !slices.Equal(ids, []string{"goose", "gemini", "claude", "codex", "opencode", "kimi"}) || defs[1].Binary != "/opt/gemini" {
		t.Fatalf("merged = %v (%+v)", ids, defs)
	}
	if err := os.WriteFile(path, []byte("version: 1\nagents:\n  - id: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := UserAgentDefinitions(); err == nil {
		t.Fatal("an invalid agents.yaml was ignored")
	}
}

// The person's agents.yaml names the programs the composer starts, so no agent may write it; a game's own agents.yaml elsewhere is ordinary project data.
func TestAgentDefinitionsFileIsYouOnly(t *testing.T) {
	if dom, ok := MatchYouOnlyPath("/home/you/.config/nsgo-game/agents.yaml"); !ok || dom != YouOnlyModels {
		t.Fatalf("user agents.yaml = %q, %v", dom, ok)
	}
	if _, ok := MatchYouOnlyPath("data/agents.yaml"); ok {
		t.Fatal("a project's data/agents.yaml was treated as You-only")
	}
}

func writeAgentTable(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agents.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
