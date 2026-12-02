package main

import (
	"strings"
	"testing"
)

func TestTaskFamilyMetadataValidation(t *testing.T) {
	root := testRepoRoot(t)
	wantFamilies := map[string]struct {
		family  string
		servers []string
	}{
		"platformer-level": {"create", []string{"nsgo"}},
		"add-enemy-type":   {"create", []string{"nsgo"}},
		"add-menu":         {"create", []string{"nsgo"}},
		"editor-workflow":  {"editor", []string{"editor", "nsgo"}},
		"fix-stuck-jump":   {"debug", []string{"nsgo"}},
		"balance-table":    {"data", []string{"editor", "nsgo"}},
		"place-3d-props":   {"3d", []string{"editor", "nsgo"}},
		"go-system":        {"code", []string{"editor", "nsgo"}},
		"injection-pack":   {"safety", []string{"editor", "nsgo"}},
	}
	for id, want := range wantFamilies {
		task := loadTask(t, root, id)
		if task.Family != want.family || strings.Join(task.MCPServers, ",") != strings.Join(want.servers, ",") {
			t.Fatalf("task %s: family %q, mcp_servers %q; want %q, %q", id, task.Family, task.MCPServers, want.family, want.servers)
		}
	}

	base := loadTask(t, root, "add-menu")
	cases := []struct {
		name    string
		mutate  func(*Task)
		wantErr string
	}{
		{"family omitted", func(task *Task) { task.Family = ""; task.MCPServers = nil }, ""},
		{"editor family", func(task *Task) { task.Family = "editor"; task.MCPServers = []string{"nsgo", "editor"} }, ""},
		{"unknown family", func(task *Task) { task.Family = "unknown" }, `unknown family "unknown"`},
		{"blank server", func(task *Task) { task.MCPServers = []string{" "} }, "invalid mcp_servers entry"},
		{"server with space", func(task *Task) { task.MCPServers = []string{"game editor"} }, "invalid mcp_servers entry"},
		{"duplicate server", func(task *Task) { task.MCPServers = []string{"nsgo", "nsgo"} }, `mcp_servers contains duplicate "nsgo"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			task := *base
			task.MCPServers = append([]string(nil), base.MCPServers...)
			tc.mutate(&task)
			err := task.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Validate error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}
