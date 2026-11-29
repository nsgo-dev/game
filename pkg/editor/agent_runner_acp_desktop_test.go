//go:build !ios && !android && !js

package editor

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestACPAgentRunnerMapsSessionEventsAndUsesFallback(t *testing.T) {
	if os.Getenv("NSGO_FAKE_ACP") == "1" {
		fakeACPAgent()
		return
	}
	var events []AgentEvent
	testBinary, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	runner := &ACPAgentRunner{
		Definitions: []AgentDefinition{{ID: "fake", Label: "Fake", Binary: testBinary, Adapter: AgentAdapterACP}},
		Command: func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
			cmd := exec.CommandContext(ctx, testBinary, "-test.run=TestACPAgentRunnerMapsSessionEventsAndUsesFallback")
			cmd.Env = append(os.Environ(), "NSGO_FAKE_ACP=1")
			return cmd
		},
	}
	runner.Definitions[0].ACPFallbacks = [][]string{{"--fallback"}}
	err = runner.Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "hello", Model: "fast"}, func(ev AgentEvent) { events = append(events, ev) })
	if err != nil {
		t.Fatal(err)
	}
	var sawMessage, sawPlan, sawUsage bool
	for _, ev := range events {
		sawMessage = sawMessage || ev.Kind == AgentEventMessage && strings.Contains(ev.Text, "hello from ACP")
		sawPlan = sawPlan || len(ev.PlannedSteps) == 1 && ev.PlannedSteps[0] == "Inspect scene"
		sawUsage = sawUsage || ev.Kind == AgentEventUsage && ev.InputTokens == 3 && ev.OutputTokens == 5
	}
	if !sawMessage || !sawPlan || !sawUsage {
		t.Fatalf("events = %+v", events)
	}

	// A stored session resumes with the working directory and MCP servers, and the prompt continues that session.
	events = nil
	err = runner.Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "again", SessionID: "stored-session"}, func(ev AgentEvent) { events = append(events, ev) })
	if err != nil {
		t.Fatal(err)
	}
	sawMessage = false
	for _, ev := range events {
		sawMessage = sawMessage || ev.Kind == AgentEventMessage && strings.Contains(ev.Text, "hello from ACP")
	}
	if !sawMessage {
		t.Fatalf("resumed events = %+v", events)
	}
}

func fakeACPAgent() {
	if os.Getenv("NSGO_FAKE_ACP") != "1" {
		return
	}
	scanner := bufio.NewScanner(os.Stdin)
	write := func(v any) { b, _ := json.Marshal(v); _, _ = os.Stdout.Write(append(b, '\n')) }
	resumed := ""
	for scanner.Scan() {
		var req struct {
			ID     uint64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &req) != nil {
			continue
		}
		switch req.Method {
		case "initialize":
			if !strings.Contains(string(req.Params), `"clientCapabilities":{}`) {
				os.Exit(3)
			}
			write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"protocolVersion": 1}})
		case "session/new":
			write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"sessionId": "fake-session"}})
		case "session/resume":
			var params struct {
				SessionID  string           `json:"sessionId"`
				Cwd        string           `json:"cwd"`
				MCPServers []map[string]any `json:"mcpServers"`
			}
			if json.Unmarshal(req.Params, &params) != nil || params.SessionID != "stored-session" || params.Cwd == "" || len(params.MCPServers) == 0 {
				os.Exit(5)
			}
			resumed = params.SessionID
			write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{}})
		case "session/set_config_option":
			write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{}})
		case "session/prompt":
			var params struct {
				SessionID string `json:"sessionId"`
			}
			if json.Unmarshal(req.Params, &params) != nil || (params.SessionID != "fake-session" && (resumed == "" || params.SessionID != resumed)) {
				os.Exit(6)
			}
			// The editor must answer a permission request with ACP's selected outcome and the option it chose.
			write(map[string]any{"jsonrpc": "2.0", "id": 99, "method": "session/request_permission", "params": map[string]any{"toolName": "shell/run", "options": []map[string]string{{"optionId": "deny", "kind": "reject_once"}}}})
			if !scanner.Scan() {
				os.Exit(7)
			}
			var answer struct {
				ID     uint64 `json:"id"`
				Result struct {
					Outcome struct {
						Outcome  string `json:"outcome"`
						OptionID string `json:"optionId"`
					} `json:"outcome"`
				} `json:"result"`
			}
			if json.Unmarshal(scanner.Bytes(), &answer) != nil || answer.ID != 99 || answer.Result.Outcome.Outcome != "selected" || answer.Result.Outcome.OptionID != "deny" {
				os.Exit(8)
			}
			write(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionUpdate": "agent_message_chunk", "text": "hello from ACP"}})
			write(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionUpdate": "plan", "plan": []map[string]string{{"title": "Inspect scene"}}}})
			write(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionUpdate": "usage_update", "inputTokens": 3, "outputTokens": 5}})
			write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"stopReason": "end_turn"}})
		default:
			write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{}})
		}
	}
}
