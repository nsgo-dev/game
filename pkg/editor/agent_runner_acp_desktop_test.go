//go:build !ios && !android && !js

package editor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestACPFakeAgentProcess is the fake ACP agent the tests below start as a child process; run directly it does nothing.
func TestACPFakeAgentProcess(t *testing.T) {
	if os.Getenv("NSGO_FAKE_ACP") != "1" {
		return
	}
	os.Exit(runFakeACPAgent())
}

// fakeACP describes one fake agent the tests start.
type fakeACP struct {
	t    *testing.T
	log  string
	mode string
}

func newFakeACP(t *testing.T, mode string) *fakeACP {
	return &fakeACP{t: t, log: filepath.Join(t.TempDir(), "acp.log"), mode: mode}
}

func (f *fakeACP) command() func(context.Context, string, ...string) *exec.Cmd {
	testBinary, err := filepath.Abs(os.Args[0])
	if err != nil {
		f.t.Fatal(err)
	}
	return func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, testBinary, append([]string{"-test.run=^TestACPFakeAgentProcess$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "NSGO_FAKE_ACP=1", "NSGO_FAKE_ACP_LOG="+f.log, "NSGO_FAKE_ACP_MODE="+f.mode)
		return cmd
	}
}

func (f *fakeACP) runner(def AgentDefinition) *ACPAgentRunner {
	if def.ID == "" {
		def = AgentDefinition{ID: "fake", Label: "Fake", Binary: "fake-acp", Adapter: AgentAdapterACP, ACPArgs: []string{"acp"}}
	}
	return &ACPAgentRunner{Definitions: []AgentDefinition{def}, Command: f.command()}
}

// messages returns the method and params of every message the fake agent received, in order, across launches; a launch is logged as "launch" with its arguments.
func (f *fakeACP) messages() []fakeACPLogLine {
	data, err := os.ReadFile(f.log)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []fakeACPLogLine
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var l fakeACPLogLine
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			f.t.Fatalf("log line %q: %v", line, err)
		}
		out = append(out, l)
	}
	return out
}

func (f *fakeACP) methods() []string {
	var out []string
	for _, l := range f.messages() {
		out = append(out, l.Method)
	}
	return out
}

func (f *fakeACP) params(method string) json.RawMessage {
	for _, l := range f.messages() {
		if l.Method == method {
			return l.Params
		}
	}
	f.t.Fatalf("agent never received %s; got %v", method, f.methods())
	return nil
}

type fakeACPLogLine struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
	Args   []string        `json:"args,omitempty"`
}

func collectEvents(events *[]AgentEvent) func(AgentEvent) {
	return func(ev AgentEvent) { *events = append(*events, ev) }
}

func messageText(events []AgentEvent) string {
	var b strings.Builder
	for _, ev := range events {
		if ev.Kind == AgentEventMessage && ev.Text != "" {
			b.WriteString(ev.Text)
			b.WriteString("|")
		}
	}
	return b.String()
}

func TestACPAgentRunnerNewSessionMapsUpdatesAndAnswersPermissions(t *testing.T) {
	fake := newFakeACP(t, "")
	enabled, disabled := true, false
	req := AgentRequest{
		ProjectRoot: t.TempDir(),
		Prompt:      "hello",
		Model:       "fast",
		MCPServers: []AgentMCPServer{
			{Name: "nsgo-game", Command: "go", Args: []string{"tool", "nsgo", "mcp"}, Enabled: &enabled},
			{Name: "off", Command: "off-server", Enabled: &disabled},
			{Name: "no-args", Command: "plain"},
		},
	}
	var events []AgentEvent
	if err := fake.runner(AgentDefinition{}).Run(context.Background(), req, collectEvents(&events)); err != nil {
		t.Fatal(err)
	}

	// initialize declares no fs or terminal capability.
	var init struct {
		ProtocolVersion    int            `json:"protocolVersion"`
		ClientCapabilities map[string]any `json:"clientCapabilities"`
	}
	if err := json.Unmarshal(fake.params("initialize"), &init); err != nil || init.ProtocolVersion != 1 || init.ClientCapabilities["fs"] != nil || init.ClientCapabilities["terminal"] != nil {
		t.Fatalf("initialize = %s", fake.params("initialize"))
	}
	// session/new carries the editor's server and the enabled Settings › Tools servers, each with ACP's required args and env arrays.
	var session struct {
		Cwd        string `json:"cwd"`
		MCPServers []struct {
			Name    string            `json:"name"`
			Command string            `json:"command"`
			Args    *[]string         `json:"args"`
			Env     *[]map[string]any `json:"env"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(fake.params("session/new"), &session); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range session.MCPServers {
		names = append(names, s.Name)
		if s.Args == nil || s.Env == nil {
			t.Errorf("server %s lacks args or env: %s", s.Name, fake.params("session/new"))
		}
	}
	if !slices.Equal(names, []string{editorMCPServerName, "nsgo-game", "no-args"}) || !filepath.IsAbs(session.Cwd) {
		t.Fatalf("session/new = %s", fake.params("session/new"))
	}
	// The model goes through the session's model config option because the agent offers it.
	if got := string(fake.params("session/set_config_option")); !strings.Contains(got, `"configId":"model"`) || !strings.Contains(got, `"value":"fast"`) {
		t.Fatalf("set_config_option = %s", got)
	}
	// Permission answers: the editor's own tool is allowed once; the edit is rejected.
	var answers []string
	for _, l := range fake.messages() {
		if l.Method == "permission_answer" {
			answers = append(answers, string(l.Params))
		}
	}
	if len(answers) != 2 || !strings.Contains(answers[0], `"optionId":"once"`) || !strings.Contains(answers[1], `"optionId":"reject"`) || !strings.Contains(answers[0], `"outcome":"selected"`) {
		t.Fatalf("permission answers = %v", answers)
	}

	var sawSession, sawPlan, sawUsage, sawToolDone, sawDenied, sawDone bool
	for _, ev := range events {
		switch {
		case ev.Kind == AgentEventSession:
			sawSession = ev.SessionID == "fake-session"
		case len(ev.PlannedSteps) > 0:
			sawPlan = slices.Equal(ev.PlannedSteps, []string{"Inspect scene", "Place enemy"}) && ev.Kind != AgentEventStep
		case ev.Kind == AgentEventUsage:
			sawUsage = ev.InputTokens == 3 && ev.OutputTokens == 5
		case ev.Kind == AgentEventStep && ev.StepID == "call-1" && ev.StepStatus == AgentStepDone:
			sawToolDone = true
		case ev.Kind == AgentEventStep && ev.StepID == "call-2" && ev.StepStatus == AgentStepDenied:
			sawDenied = true
		case ev.Kind == AgentEventDone:
			sawDone = true
		}
	}
	// Message chunks join into one message, and thoughts stay out of it.
	if got := messageText(events); got != "hello from ACP|" {
		t.Fatalf("messages = %q", got)
	}
	if !sawSession || !sawPlan || !sawUsage || !sawToolDone || !sawDenied || !sawDone {
		t.Fatalf("session=%v plan=%v usage=%v toolDone=%v denied=%v done=%v events=%+v", sawSession, sawPlan, sawUsage, sawToolDone, sawDenied, sawDone, events)
	}
}

func TestACPAgentRunnerResumesWhenAdvertised(t *testing.T) {
	fake := newFakeACP(t, "resume")
	var events []AgentEvent
	err := fake.runner(AgentDefinition{}).Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "again", SessionID: "stored-session"}, collectEvents(&events))
	if err != nil {
		t.Fatal(err)
	}
	methods := fake.methods()
	if !slices.Contains(methods, "session/resume") || slices.Contains(methods, "session/new") {
		t.Fatalf("methods = %v", methods)
	}
	var params struct {
		SessionID  string `json:"sessionId"`
		Cwd        string `json:"cwd"`
		MCPServers []any  `json:"mcpServers"`
	}
	if err := json.Unmarshal(fake.params("session/resume"), &params); err != nil || params.SessionID != "stored-session" || params.Cwd == "" || len(params.MCPServers) == 0 {
		t.Fatalf("session/resume = %s", fake.params("session/resume"))
	}
	if !strings.Contains(messageText(events), "hello from ACP") {
		t.Fatalf("events = %+v", events)
	}
}

func TestACPAgentRunnerLoadsWithoutReplayingHistory(t *testing.T) {
	fake := newFakeACP(t, "load")
	var events []AgentEvent
	if err := fake.runner(AgentDefinition{}).Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "again", SessionID: "stored-session"}, collectEvents(&events)); err != nil {
		t.Fatal(err)
	}
	if methods := fake.methods(); !slices.Contains(methods, "session/load") || slices.Contains(methods, "session/new") {
		t.Fatalf("methods = %v", methods)
	}
	if got := messageText(events); strings.Contains(got, "old history") || !strings.Contains(got, "hello from ACP") {
		t.Fatalf("messages = %q", got)
	}
}

func TestACPAgentRunnerStartsNewSessionWhenResumeIsNotAdvertised(t *testing.T) {
	fake := newFakeACP(t, "noresume")
	var events []AgentEvent
	if err := fake.runner(AgentDefinition{}).Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "again", SessionID: "stored-session"}, collectEvents(&events)); err != nil {
		t.Fatal(err)
	}
	if methods := fake.methods(); slices.Contains(methods, "session/resume") || slices.Contains(methods, "session/load") || !slices.Contains(methods, "session/new") {
		t.Fatalf("methods = %v", methods)
	}
	if events[0].Kind != AgentEventSession || events[0].SessionID != "fake-session" {
		t.Fatalf("events = %+v", events)
	}
}

func TestACPAgentRunnerMapsNonFinalStopReasons(t *testing.T) {
	for _, reason := range []string{"max_tokens", "max_turn_requests", "cancelled"} {
		t.Run(reason, func(t *testing.T) {
			fake := newFakeACP(t, "stop:"+reason)
			var events []AgentEvent
			if err := fake.runner(AgentDefinition{}).Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "go"}, collectEvents(&events)); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(messageText(events), "Continue to resume") || events[len(events)-1].Kind != AgentEventDone {
				t.Fatalf("events = %+v", events)
			}
		})
	}
}

// Cancelling the turn sends session/cancel while session/prompt is in flight, and the agent's cancelled answer ends the turn well before the grace period.
func TestACPAgentRunnerCancelSendsSessionCancel(t *testing.T) {
	fake := newFakeACP(t, "cancel")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := time.Now()
	err := fake.runner(AgentDefinition{}).Run(ctx, AgentRequest{ProjectRoot: t.TempDir(), Prompt: "long"}, func(ev AgentEvent) {
		if ev.Kind == AgentEventStep && ev.StepID == "busy" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed >= acpCancelGrace {
		t.Fatalf("cancel took %v, the agent never saw session/cancel", elapsed)
	}
	if got := string(fake.params("session/cancel")); !strings.Contains(got, `"sessionId":"fake-session"`) {
		t.Fatalf("session/cancel = %s", got)
	}
	if !slices.Contains(fake.methods(), "cancel_answered") {
		t.Fatalf("methods = %v", fake.methods())
	}
}

func TestACPAgentRunnerFailsClosedWithoutRejectOption(t *testing.T) {
	fake := newFakeACP(t, "noreject")
	err := fake.runner(AgentDefinition{}).Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "go"}, func(AgentEvent) {})
	if err == nil || !strings.Contains(err.Error(), "no safe option") {
		t.Fatalf("err = %v", err)
	}
}

func TestACPAgentRunnerRetriesFallbacksOnlyBeforePrompt(t *testing.T) {
	def := AgentDefinition{ID: "fake", Label: "Fake", Binary: "fake-acp", Adapter: AgentAdapterACP, ACPArgs: []string{"--broken"}, ACPFallbacks: [][]string{{"acp"}}}
	fake := newFakeACP(t, "")
	if err := fake.runner(def).Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "go"}, func(AgentEvent) {}); err != nil {
		t.Fatal(err)
	}
	var launches [][]string
	for _, l := range fake.messages() {
		if l.Method == "launch" {
			launches = append(launches, l.Args)
		}
	}
	if len(launches) != 2 || !slices.Equal(launches[0], []string{"--broken"}) || !slices.Equal(launches[1], []string{"acp"}) {
		t.Fatalf("launches = %v", launches)
	}

	// A failure after the prompt was sent is not retried, so the turn is never sent twice.
	def.ACPArgs = []string{"acp"}
	def.ACPFallbacks = [][]string{{"--other"}}
	fake = newFakeACP(t, "prompterror")
	if err := fake.runner(def).Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "go"}, func(AgentEvent) {}); err == nil {
		t.Fatal("prompt error was not returned")
	}
	if n := strings.Count(strings.Join(fake.methods(), " "), "session/prompt"); n != 1 {
		t.Fatalf("session/prompt sent %d times: %v", n, fake.methods())
	}
}

// The composer's runner picks the agent table row the request names, or the first installed row, and runs acp rows over ACP.
func TestLocalAgentRunnerRoutesByAgentTable(t *testing.T) {
	fake := newFakeACP(t, "")
	acpRow := AgentDefinition{ID: "fake", Label: "Fake", Binary: "fake-acp", Adapter: AgentAdapterACP, ACPArgs: []string{"acp"}}
	table := []AgentDefinition{{ID: "claude", Label: "Claude Code", Binary: "claude-not-installed", Adapter: AgentAdapterClaude}, acpRow}
	runner := &localAgentRunner{
		definitions: func() ([]AgentDefinition, error) { return table, nil },
		resolve:     func(name string) (string, bool) { return name, name == "fake-acp" },
		acpCommand:  fake.command(),
	}
	for _, kind := range []ExternalAgentKind{"fake", ExternalAgentAuto} {
		var events []AgentEvent
		if err := runner.Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "hi", AgentKind: kind}, collectEvents(&events)); err != nil {
			t.Fatalf("kind %q: %v", kind, err)
		}
		if !strings.Contains(messageText(events), "hello from ACP") {
			t.Fatalf("kind %q: events = %+v", kind, events)
		}
	}
	if err := runner.Run(context.Background(), AgentRequest{AgentKind: "missing"}, func(AgentEvent) {}); err == nil || !strings.Contains(err.Error(), `"missing"`) {
		t.Fatalf("unknown agent err = %v", err)
	}
	runner.resolve = func(string) (string, bool) { return "", false }
	if err := runner.Run(context.Background(), AgentRequest{}, func(AgentEvent) {}); err == nil || !strings.Contains(err.Error(), "fake-acp") {
		t.Fatalf("nothing installed err = %v", err)
	}
}

// OpenCode's default permissions let it edit files and run commands without asking, so the composer never starts it as the first installed agent: only a request that names it, or a row the person wrote, runs it.
func TestLocalAgentRunnerRunsOpenCodeOnlyWhenNamed(t *testing.T) {
	fake := newFakeACP(t, "")
	var launched []string
	command := func(ctx context.Context, bin string, args ...string) *exec.Cmd {
		launched = append(launched, bin)
		return fake.command()(ctx, bin, args...)
	}
	installed := map[string]bool{"opencode": true}
	runner := &localAgentRunner{
		definitions: func() ([]AgentDefinition, error) { return BuiltinAgentDefinitions(), nil },
		resolve:     func(name string) (string, bool) { return name, installed[name] },
		acpCommand:  command,
	}

	// Installed alone, OpenCode is not chosen, and the error says why.
	err := runner.Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "hi"}, func(AgentEvent) {})
	if err == nil || !strings.Contains(err.Error(), "OpenCode is installed but runs only when you name it") {
		t.Fatalf("auto with only OpenCode installed: err = %v", err)
	}
	if len(launched) != 0 {
		t.Fatalf("auto launched %v", launched)
	}

	// Kimi Code comes after OpenCode in the table and is still chosen on its own.
	installed["kimi"] = true
	var events []AgentEvent
	if err := runner.Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "hi"}, collectEvents(&events)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(launched, []string{"kimi"}) || !strings.Contains(messageText(events), "hello from ACP") {
		t.Fatalf("auto with Kimi Code and OpenCode installed launched %v, events %+v", launched, events)
	}

	// A request that names OpenCode, as its MCP client name does, runs it.
	launched = nil
	events = nil
	kind := DetectExternalAgentKind("opencode")
	if err := runner.Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "hi", AgentKind: kind}, collectEvents(&events)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(launched, []string{"opencode"}) || !strings.Contains(messageText(events), "hello from ACP") {
		t.Fatalf("named OpenCode launched %v, events %+v", launched, events)
	}

	// A row the person wrote in agents.yaml is their choice and runs as the first installed agent.
	delete(installed, "kimi")
	launched = nil
	runner.definitions = func() ([]AgentDefinition, error) {
		return MergeAgentDefinitions([]AgentDefinition{{ID: "opencode", Label: "OpenCode", Binary: "opencode", Adapter: AgentAdapterACP, ACPArgs: []string{"acp"}}}), nil
	}
	if err := runner.Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "hi"}, func(AgentEvent) {}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(launched, []string{"opencode"}) {
		t.Fatalf("person's OpenCode row launched %v", launched)
	}
}

// Without Definitions, ACPAgentRunner tries the built-in ACP rows in order but passes over the ExplicitOnly ones.
func TestACPAgentRunnerSkipsExplicitOnlyBuiltins(t *testing.T) {
	var launched []string
	missing := filepath.Join(t.TempDir(), "missing")
	runner := &ACPAgentRunner{Command: func(ctx context.Context, bin string, _ ...string) *exec.Cmd {
		launched = append(launched, bin)
		return exec.CommandContext(ctx, missing)
	}}
	if err := runner.Run(context.Background(), AgentRequest{ProjectRoot: t.TempDir(), Prompt: "hi"}, func(AgentEvent) {}); err == nil {
		t.Fatal("no agent started, but Run succeeded")
	}
	if slices.Contains(launched, "opencode") || !slices.Contains(launched, "gemini") || !slices.Contains(launched, "kimi") {
		t.Fatalf("launched %v", launched)
	}
}

func TestDetectExternalAgentKindUsesAgentTable(t *testing.T) {
	for name, want := range map[string]ExternalAgentKind{
		"claude-code":           ExternalAgentClaudeCode,
		"codex-mcp-client":      ExternalAgentCodex,
		"gemini-cli-mcp-client": "gemini",
		"opencode":              "opencode",
		"Kimi Code CLI":         "kimi",
		"cursor":                ExternalAgentAuto,
		"":                      ExternalAgentAuto,
	} {
		if got := DetectExternalAgentKind(name); got != want {
			t.Errorf("DetectExternalAgentKind(%q) = %q, want %q", name, got, want)
		}
	}
}

// runFakeACPAgent speaks ACP on stdio the way Gemini CLI, OpenCode and Kimi Code do, logging what it receives to NSGO_FAKE_ACP_LOG. NSGO_FAKE_ACP_MODE picks the scenario.
func runFakeACPAgent() int {
	mode := os.Getenv("NSGO_FAKE_ACP_MODE")
	logFile, err := os.OpenFile(os.Getenv("NSGO_FAKE_ACP_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 10
	}
	defer logFile.Close()
	logLine := func(l fakeACPLogLine) { b, _ := json.Marshal(l); _, _ = logFile.Write(append(b, '\n')) }
	var args []string
	if i := slices.Index(os.Args, "--"); i >= 0 {
		args = os.Args[i+1:]
	}
	logLine(fakeACPLogLine{Method: "launch", Args: args})
	if slices.Contains(args, "--broken") {
		fmt.Fprintln(os.Stderr, "unknown argument: --broken")
		return 2
	}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	write := func(v any) { b, _ := json.Marshal(v); _, _ = os.Stdout.Write(append(b, '\n')) }
	type message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
	}
	read := func() (message, bool) {
		for in.Scan() {
			var m message
			if json.Unmarshal(in.Bytes(), &m) == nil {
				return m, true
			}
		}
		return message{}, false
	}
	respond := func(id json.RawMessage, result any) {
		write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
	sessionID := "fake-session"
	update := func(u map[string]any) {
		write(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": sessionID, "update": u}})
	}
	continued := func(params json.RawMessage) {
		var p struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(params, &p)
		sessionID = p.SessionID
	}
	ask := func(id int, call map[string]any, options []map[string]string) bool {
		write(map[string]any{"jsonrpc": "2.0", "id": id, "method": "session/request_permission", "params": map[string]any{"sessionId": "fake-session", "toolCall": call, "options": options}})
		answer, ok := read()
		if !ok {
			return false
		}
		logLine(fakeACPLogLine{Method: "permission_answer", Params: answer.Result})
		return true
	}
	offered := []map[string]string{{"optionId": "once", "name": "Allow once", "kind": "allow_once"}, {"optionId": "always", "name": "Always allow", "kind": "allow_always"}, {"optionId": "reject", "name": "Reject", "kind": "reject_once"}}
	for {
		m, ok := read()
		if !ok {
			return 0
		}
		logLine(fakeACPLogLine{Method: m.Method, Params: m.Params})
		switch m.Method {
		case "initialize":
			caps := map[string]any{"loadSession": false}
			switch mode {
			case "resume":
				caps["sessionCapabilities"] = map[string]any{"resume": map[string]any{}}
			case "load":
				caps["loadSession"] = true
			}
			respond(m.ID, map[string]any{"protocolVersion": 1, "agentCapabilities": caps, "authMethods": []any{}})
		case "session/new":
			respond(m.ID, map[string]any{"sessionId": "fake-session", "configOptions": []map[string]any{{"id": "model", "name": "Model", "category": "model", "type": "select", "currentValue": "slow", "options": []map[string]string{{"value": "slow", "name": "Slow"}, {"value": "fast", "name": "Fast"}}}}})
		case "session/resume":
			continued(m.Params)
			respond(m.ID, map[string]any{})
		case "session/load":
			continued(m.Params)
			update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "old history"}})
			respond(m.ID, nil)
		case "session/set_config_option":
			respond(m.ID, map[string]any{"configOptions": []any{}})
		case "session/prompt":
			switch {
			case mode == "noreject":
				ask(90, map[string]any{"toolCallId": "x", "title": "Run", "kind": "execute"}, []map[string]string{{"optionId": "once", "name": "Allow once", "kind": "allow_once"}})
				return 0
			case mode == "prompterror":
				write(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32603, "message": "model overloaded"}})
				continue
			case mode == "cancel":
				update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "busy", "title": "Thinking", "kind": "think", "status": "in_progress"})
				next, ok := read()
				if !ok {
					return 0
				}
				logLine(fakeACPLogLine{Method: next.Method, Params: next.Params})
				if next.Method == "session/cancel" {
					respond(m.ID, map[string]any{"stopReason": "cancelled"})
					logLine(fakeACPLogLine{Method: "cancel_answered"})
				}
				continue
			case strings.HasPrefix(mode, "stop:"):
				respond(m.ID, map[string]any{"stopReason": strings.TrimPrefix(mode, "stop:")})
				continue
			}
			if mode == "" {
				if !ask(91, map[string]any{"toolCallId": "call-1", "title": "scene_edit", "name": "mcp__nsgo-game-editor__scene_edit", "kind": "other", "status": "pending"}, offered) {
					return 7
				}
				if !ask(92, map[string]any{"toolCallId": "call-2", "title": "Edit main.go", "name": "edit", "kind": "edit", "status": "pending"}, offered) {
					return 7
				}
			}
			update(map[string]any{"sessionUpdate": "agent_thought_chunk", "content": map[string]any{"type": "text", "text": "secret reasoning"}})
			update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "hello "}})
			update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "from ACP"}})
			update(map[string]any{"sessionUpdate": "plan", "entries": []map[string]string{{"content": "Inspect scene", "priority": "high", "status": "in_progress"}, {"content": "Place enemy", "priority": "medium", "status": "pending"}}})
			update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "call-1", "title": "scene_edit", "kind": "other", "status": "in_progress"})
			update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "call-1", "status": "completed"})
			update(map[string]any{"sessionUpdate": "usage_update", "used": 900, "size": 200000})
			respond(m.ID, map[string]any{"stopReason": "end_turn", "usage": map[string]int{"inputTokens": 3, "outputTokens": 5, "totalTokens": 8}})
		default:
			if len(m.ID) > 0 {
				respond(m.ID, map[string]any{})
			}
		}
	}
}
