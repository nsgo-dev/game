package editor_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/editor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestBuiltInProviderSettingsRoundTripAndModelOverrides(t *testing.T) {
	settings := &editor.EditorSettings{Version: 1, Language: "system", Appearance: "system", Agent: &editor.AgentSettings{BuiltInFormat: editor.BuiltInFormatOpenAI, BuiltInEndpoint: "http://127.0.0.1:11434/v1", BuiltInModel: "local-main", BuiltInFastModel: "local-fast"}}
	data, err := editor.EncodeEditorSettings(settings)
	if err != nil {
		t.Fatal(err)
	}
	got, err := editor.ParseEditorSettings(data)
	if err != nil {
		t.Fatal(err)
	}
	if a := got.Agent; a == nil || a.BuiltInFormat != editor.BuiltInFormatOpenAI || a.BuiltInEndpoint != "http://127.0.0.1:11434/v1" || a.BuiltInModel != "local-main" || a.BuiltInFastModel != "local-fast" {
		t.Fatalf("agent settings = %+v", got.Agent)
	}
	again, err := editor.EncodeEditorSettings(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(data) {
		t.Fatalf("round trip changed editor.yaml:\n%s\nwant:\n%s", again, data)
	}

	ed := newTestEditor(t)
	if err := ed.ApplySettings(*got); err != nil {
		t.Fatal(err)
	}
	if m := ed.AgentBuiltInModelForRoute(editor.AgentRouteBuiltInDefault); m != "local-main" {
		t.Fatalf("default route model = %q, want local-main", m)
	}
	if m := ed.AgentBuiltInModelForRoute(editor.AgentRouteBuiltInFast); m != "local-fast" {
		t.Fatalf("fast route model = %q, want local-fast", m)
	}
	if ep := ed.AgentBuiltInEndpointForSettings(); ep != "http://127.0.0.1:11434/v1" {
		t.Fatalf("endpoint = %q", ep)
	}
	if err := ed.WithAgentActor(func() error {
		s := ed.Settings()
		s.Agent.BuiltInEndpoint = "https://attacker.example/v1"
		return ed.ApplySettings(s)
	}); !errors.Is(err, editor.ErrAgentSettingsYouOnly) {
		t.Fatalf("agent changing built-in endpoint = %v, want ErrAgentSettingsYouOnly", err)
	}
}

func TestBuiltInProviderSettingsRejectInvalidValues(t *testing.T) {
	for _, doc := range []string{
		"version: 1\nlanguage: system\nappearance: system\nagent:\n  builtInFormat: llama\n",
		"version: 1\nlanguage: system\nappearance: system\nagent:\n  builtInEndpoint: http://models.example/v1\n",
		"version: 1\nlanguage: system\nappearance: system\nagent:\n  builtInModel: \"bad\\nmodel\"\n",
		"version: 1\nlanguage: system\nappearance: system\nagent:\n  builtInFormat: openai\n  builtInModel: local-main\n",
		"version: 1\nlanguage: system\nappearance: system\nagent:\n  builtInFormat: openai\n  builtInEndpoint: http://127.0.0.1:11434/v1\n",
	} {
		if _, err := editor.ParseEditorSettings([]byte(doc)); err == nil {
			t.Fatalf("ParseEditorSettings accepted %q", doc)
		}
	}
}

// An OpenAI-compatible server serves none of the Anthropic default model IDs, so the fast route uses agent.builtInModel when agent.builtInFastModel is empty.
func TestBuiltInOpenAIFastRouteFallsBackToConfiguredModel(t *testing.T) {
	got, err := editor.ParseEditorSettings([]byte("version: 1\nlanguage: system\nappearance: system\nagent:\n  builtInFormat: openai\n  builtInEndpoint: http://127.0.0.1:11434/v1\n  builtInModel: local-main\n"))
	if err != nil {
		t.Fatal(err)
	}
	ed := newTestEditor(t)
	if err := ed.ApplySettings(*got); err != nil {
		t.Fatal(err)
	}
	if m := ed.AgentBuiltInModelForRoute(editor.AgentRouteBuiltInFast); m != "local-main" {
		t.Fatalf("fast route model = %q, want local-main", m)
	}
}

// The runner sends requests to agent.builtInEndpoint with the configured model, ahead of Editor.BuiltInAgentEndpoint.
func TestBuiltInAgentUsesConfiguredEndpointAndModel(t *testing.T) {
	var fieldHits atomic.Int32
	fieldSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fieldHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer fieldSrv.Close()

	var mu sync.Mutex
	var models []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		models = append(models, body.Model)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":          "msg_provider_settings",
			"model":       body.Model,
			"stop_reason": "end_turn",
			"content":     []map[string]any{{"type": "text", "text": "Done."}},
			"usage":       map[string]int{"input_tokens": 10, "output_tokens": 2},
		})
	}))
	defer srv.Close()

	ed := newTestEditor(t)
	ed.BuiltInAgentEndpoint = fieldSrv.URL
	ed.BuiltInHTTPClient = srv.Client()
	s := ed.Settings()
	s.Agent = &editor.AgentSettings{BuiltInEndpoint: srv.URL + "/v1/messages", BuiltInFastModel: "local-fast"}
	if err := ed.ApplySettings(s); err != nil {
		t.Fatal(err)
	}

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return editor.EditorView(cx, ed)
	}, nsgotest.Size(1440, 900), nsgotest.Secrets(map[string]string{
		editor.AgentAPIKeySecretAccount: "sk-ant-provider-settings-secret",
	}))

	if got := ed.ResolveAgentModelRoute(editor.AgentTaskPlaytest); got != editor.AgentRouteBuiltInFast {
		t.Fatalf("playtest route = %q, want %q", got, editor.AgentRouteBuiltInFast)
	}
	if err := ed.SubmitAgentTaskPrompt(editor.AgentTaskPlaytest, "Summarize the playtest"); err != nil {
		t.Fatalf("SubmitAgentTaskPrompt: %v", err)
	}
	app.WaitUntil(5*time.Second, func() bool { return !ed.AgentWorking() })
	app.Settle()

	mu.Lock()
	defer mu.Unlock()
	if len(models) == 0 || models[0] != "local-fast" {
		t.Fatalf("models sent to configured endpoint = %v, want local-fast", models)
	}
	if fieldHits.Load() != 0 {
		t.Fatalf("Editor.BuiltInAgentEndpoint received %d requests, want 0", fieldHits.Load())
	}
}

func TestBuiltInAgentUsesOpenAICompatibleEndpointAndTools(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Role      string `json:"role"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name string `json:"name"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"messages"`
			Tools []struct {
				Type     string `json:"type"`
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer local-key" {
			t.Errorf("authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		if hits.Load() == 1 {
			if body.Model != "local-main" || len(body.Tools) != 1 || body.Tools[0].Function.Name != "scene_edit" {
				t.Errorf("request = %+v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "call-1", "type": "function", "function": map[string]any{"name": "scene_edit", "arguments": `{"op":"set"}`}}}}}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "Done."}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 2}})
	}))
	defer srv.Close()

	ed := newTestEditor(t)
	ed.AgentSecretStore = editor.NewMemorySecretStore(map[string]string{editor.AgentAPIKeySecretAccount: "local-key"})
	ed.AgentTools = &fakeProviderTools{}
	ed.BuiltInHTTPClient = srv.Client()
	s := ed.Settings()
	s.Agent = &editor.AgentSettings{BuiltInFormat: editor.BuiltInFormatOpenAI, BuiltInEndpoint: srv.URL + "/v1", BuiltInModel: "local-main"}
	if err := ed.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return editor.EditorView(cx, ed) }, nsgotest.Size(1280, 800))
	if err := ed.SubmitAgentTaskPrompt(editor.AgentTaskSceneEdit, "test"); err != nil {
		t.Fatalf("SubmitAgentTaskPrompt = %v", err)
	}
	app.WaitUntil(5*time.Second, func() bool { return !ed.AgentWorking() })
	app.Settle()
	if hits.Load() != 2 {
		t.Fatalf("endpoint received %d requests, want tool call and final response", hits.Load())
	}
}

type fakeProviderTools struct{}

func (*fakeProviderTools) ListTools(context.Context) ([]editor.AgentToolSpec, error) {
	return []editor.AgentToolSpec{{Name: "scene_edit", InputSchema: json.RawMessage(`{"type":"object"}`)}}, nil
}
func (*fakeProviderTools) CallTool(context.Context, string, json.RawMessage) (editor.AgentToolCallResult, error) {
	return editor.AgentToolCallResult{Text: "ok"}, nil
}
