//go:build !ios && !android && !js

package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/nsgo-dev/game/pkg/editor/internal/acp"
)

// ACPAgentRunner runs an Agent Client Protocol agent over JSON-RPC on stdio.
type ACPAgentRunner struct {
	// Definitions optionally replaces the built-in table, which is useful for
	// tests and for user-level agents.yaml loading.
	Definitions []AgentDefinition
	// Command starts an agent. Nil uses exec.CommandContext.
	Command func(context.Context, string, ...string) *exec.Cmd
	// stderrLog, when set, tees the agent process's stderr into a diagnostics stream.
	stderrLog io.Writer
}

type acpBootstrapError struct{ err error }

func (e *acpBootstrapError) Error() string { return e.err.Error() }
func (e *acpBootstrapError) Unwrap() error { return e.err }

// Run sends req to the first agent of the runner's definitions (the built-in ones when Definitions is empty) that speaks the Agent Client Protocol and reports its progress to emit. An agent that fails to start is retried with its fallback arguments and then the next ACP definition; any other error ends the turn.
func (r *ACPAgentRunner) Run(ctx context.Context, req AgentRequest, emit func(AgentEvent)) error {
	defs := r.Definitions
	if len(defs) == 0 {
		defs = BuiltinAgentDefinitions()
	}
	var last error
	for _, def := range defs {
		if def.Adapter != AgentAdapterACP {
			continue
		}
		argsSets := append([][]string{def.ACPArgs}, def.ACPFallbacks...)
		for _, args := range argsSets {
			err := r.runDefinition(ctx, def, args, req, emit)
			if err == nil {
				return nil
			}
			last = err
			var bootstrap *acpBootstrapError
			if !errors.As(err, &bootstrap) {
				return err
			}
		}
	}
	if last != nil {
		return last
	}
	return errors.New("agent runner: no ACP agent configured")
}

func (r *ACPAgentRunner) runDefinition(ctx context.Context, def AgentDefinition, args []string, req AgentRequest, emit func(AgentEvent)) error {
	command := r.Command
	if command == nil {
		command = exec.CommandContext
	}
	cmd := command(ctx, def.Binary, args...)
	if req.ProjectRoot != "" {
		cmd.Dir = req.ProjectRoot
	}
	if cmd.Env == nil {
		cmd.Env = enrichedAgentEnv(os.Environ(), def.Binary)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return &acpBootstrapError{fmt.Errorf("acp: stdout pipe: %w", err)}
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return &acpBootstrapError{fmt.Errorf("acp: stdin pipe: %w", err)}
	}
	stderr := &cappedBuffer{limit: maxCLISstderrBytes}
	cmd.Stderr = teeWriter(stderr, r.stderrLog)
	if err := cmd.Start(); err != nil {
		return &acpBootstrapError{fmt.Errorf("acp: start %s: %w", def.Binary, err)}
	}
	defer func() { _ = stdin.Close(); _ = cmd.Wait() }()
	client := acp.New(stdout, stdin)
	onNotification := r.notificationHandler(client, req, emit)
	initialize := map[string]any{"protocolVersion": 1, "clientInfo": map[string]any{"name": "nsgo-game-editor", "version": "1"}, "clientCapabilities": map[string]any{}}
	if _, err := client.Initialize(ctx, initialize, onNotification); err != nil {
		return &acpBootstrapError{err}
	}
	sessionParams := map[string]any{"cwd": req.ProjectRoot, "mcpServers": acpMCPServers(req.MCPServers)}
	var sessionResult json.RawMessage
	if req.SessionID != "" {
		// A resumed session gets the same working directory and MCP servers as a new one; the agent does not keep them.
		resumeParams := map[string]any{"sessionId": req.SessionID, "cwd": req.ProjectRoot, "mcpServers": sessionParams["mcpServers"]}
		sessionResult, err = client.SessionResume(ctx, resumeParams, onNotification)
	} else {
		sessionResult, err = client.SessionNew(ctx, sessionParams, onNotification)
	}
	if err != nil {
		return &acpBootstrapError{err}
	}
	var session struct {
		SessionID string `json:"sessionId"`
	}
	_ = json.Unmarshal(sessionResult, &session)
	if session.SessionID == "" {
		// A session/resume result carries no sessionId: the turn continues the one it asked for.
		session.SessionID = req.SessionID
	}
	if session.SessionID != "" {
		emit(AgentEvent{Kind: AgentEventSession, SessionID: session.SessionID})
	}
	if req.Model != "" {
		params := map[string]any{"sessionId": session.SessionID, "configId": def.ModelFlag, "value": req.Model}
		if _, err := client.SessionSetConfigOption(ctx, params, onNotification); err != nil {
			return err
		}
	}
	cancelDone := make(chan struct{})
	defer close(cancelDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = client.Cancel(context.Background(), map[string]any{"sessionId": session.SessionID})
		case <-cancelDone:
		}
	}()
	promptParams := map[string]any{"sessionId": session.SessionID, "prompt": []map[string]any{{"type": "text", "text": RenderAgentModelInput(req).FullPrompt}}}
	result, err := client.Prompt(ctx, promptParams, onNotification)
	if err != nil {
		return err
	}
	var done struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(result, &done)
	if done.StopReason != "" && done.StopReason != "end_turn" && done.StopReason != "completed" {
		emit(AgentEvent{Kind: AgentEventMessage, Text: fmt.Sprintf("Agent stopped (%s). Continue to resume this turn.", done.StopReason)})
	}
	emit(AgentEvent{Kind: AgentEventDone})
	return nil
}

func (r *ACPAgentRunner) notificationHandler(client *acp.Client, req AgentRequest, emit func(AgentEvent)) func(acp.Notification) error {
	return func(n acp.Notification) error {
		if n.Method == "session/request_permission" {
			var permission acp.PermissionRequest
			if err := json.Unmarshal(n.Params, &permission); err != nil {
				return err
			}
			option, err := acp.ChoosePermission(permission, editorMCPServerName)
			if err != nil {
				return err
			}
			if n.ID == nil {
				return errors.New("acp: permission request has no id")
			}
			return client.Respond(*n.ID, map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": option}}, nil)
		}
		if n.Method != "session/update" {
			return nil
		}
		var update struct {
			SessionUpdate string          `json:"sessionUpdate"`
			Content       json.RawMessage `json:"content"`
			Text          string          `json:"text"`
			ToolCallID    string          `json:"toolCallId"`
			Title         string          `json:"title"`
			Name          string          `json:"name"`
			InputTokens   int             `json:"inputTokens"`
			OutputTokens  int             `json:"outputTokens"`
			Plan          []struct {
				Title string `json:"title"`
			} `json:"plan"`
		}
		if err := json.Unmarshal(n.Params, &update); err != nil {
			return err
		}
		switch update.SessionUpdate {
		case "agent_message_chunk", "agent_thought_chunk":
			text := update.Text
			if text == "" && len(update.Content) > 0 {
				var part struct {
					Text string `json:"text"`
				}
				_ = json.Unmarshal(update.Content, &part)
				text = part.Text
			}
			if text != "" {
				emit(AgentEvent{Kind: AgentEventMessage, Text: text})
			}
		case "plan":
			steps := make([]string, 0, len(update.Plan))
			for _, item := range update.Plan {
				steps = append(steps, item.Title)
			}
			emit(AgentEvent{Kind: AgentEventStep, StepStatus: AgentStepPending, PlannedSteps: steps})
		case "tool_call", "tool_call_update":
			emit(AgentEvent{Kind: AgentEventStep, StepID: update.ToolCallID, StepTitle: update.Title, ToolName: update.Name, StepStatus: AgentStepRunning})
		case "usage_update":
			emit(AgentEvent{Kind: AgentEventUsage, InputTokens: update.InputTokens, OutputTokens: update.OutputTokens})
		case "session_info_update":
			if update.Title != "" {
				emit(AgentEvent{Kind: AgentEventMessage, Text: update.Title})
			}
		}
		return nil
	}
}

func acpMCPServers(servers []AgentMCPServer) []map[string]any {
	cmd, args := EditorMCPServerCommand()
	out := []map[string]any{{"name": editorMCPServerName, "command": cmd, "args": args}}
	seen := map[string]bool{editorMCPServerName: true}
	for _, server := range servers {
		if seen[server.Name] || !server.IsEnabled() || strings.TrimSpace(server.Command) == "" || !validLocalAgentServerName(server.Name) {
			continue
		}
		seen[server.Name] = true
		out = append(out, map[string]any{"name": server.Name, "command": server.Command, "args": server.Args})
	}
	return out
}
