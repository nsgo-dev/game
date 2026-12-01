package modelclient_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/game/internal/modelclient"
)

func TestResolveEndpointAndModelsURL(t *testing.T) {
	cases := []struct {
		raw       string
		format    string
		wantEP    string
		wantModel string
	}{
		{"https://api.anthropic.com", modelclient.FormatAnthropic, "https://api.anthropic.com/v1/messages", "https://api.anthropic.com/v1/models"},
		{"https://api.anthropic.com/v1", modelclient.FormatAnthropic, "https://api.anthropic.com/v1/messages", "https://api.anthropic.com/v1/models"},
		{"https://api.anthropic.com/v1/messages", modelclient.FormatAnthropic, "https://api.anthropic.com/v1/messages", "https://api.anthropic.com/v1/models"},
		{"http://127.0.0.1:11434/v1", modelclient.FormatOpenAI, "http://127.0.0.1:11434/v1/chat/completions", "http://127.0.0.1:11434/v1/models"},
		{"http://localhost:8080", modelclient.FormatOpenAI, "http://localhost:8080/v1/chat/completions", "http://localhost:8080/v1/models"},
		{"https://openrouter.ai/api/v1", modelclient.FormatOpenAI, "https://openrouter.ai/api/v1/chat/completions", "https://openrouter.ai/api/v1/models"},
		{"https://gateway.example/v1/chat/completions", modelclient.FormatOpenAI, "https://gateway.example/v1/chat/completions", "https://gateway.example/v1/models"},
	}
	for _, tc := range cases {
		gotEP, err := modelclient.ResolveEndpoint(tc.raw, tc.format)
		if err != nil {
			t.Fatalf("ResolveEndpoint(%q, %q): %v", tc.raw, tc.format, err)
		}
		if gotEP != tc.wantEP {
			t.Errorf("ResolveEndpoint(%q, %q) = %q, want %q", tc.raw, tc.format, gotEP, tc.wantEP)
		}
		gotModels, err := modelclient.ResolveModelsURL(tc.raw, tc.format)
		if err != nil {
			t.Fatalf("ResolveModelsURL(%q, %q): %v", tc.raw, tc.format, err)
		}
		if gotModels != tc.wantModel {
			t.Errorf("ResolveModelsURL(%q, %q) = %q, want %q", tc.raw, tc.format, gotModels, tc.wantModel)
		}
	}
}

func TestValidateEndpointRejectsInsecure(t *testing.T) {
	for _, bad := range []string{
		"",
		"http://models.example/v1",
		"ftp://models.example/v1",
		"https://user:pass@models.example/v1",
		"https:///v1",
	} {
		if _, err := modelclient.ValidateEndpoint(bad); !errors.Is(err, modelclient.ErrEndpointInsecure) {
			t.Errorf("ValidateEndpoint(%q) err = %v, want ErrEndpointInsecure", bad, err)
		}
	}
	if !modelclient.IsLoopbackEndpoint("http://127.0.0.1:11434/v1") {
		t.Fatal("expected 127.0.0.1 to be loopback")
	}
	if !modelclient.IsLoopbackEndpoint("http://localhost:8080/v1") {
		t.Fatal("expected localhost to be loopback")
	}
	if !modelclient.IsLoopbackEndpoint("http://[::1]:8080/v1") {
		t.Fatal("expected ::1 to be loopback")
	}
	if modelclient.IsLoopbackEndpoint("https://api.anthropic.com/v1/messages") {
		t.Fatal("expected api.anthropic.com not to be loopback")
	}
}

func TestClientDoOpenAIAnthropicListModelsAndRetry(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer test-key" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{
					{"id": "qwen2.5-coder:7b"},
					{"id": "llama3.2:3b"},
					{"id": "qwen2.5-coder:7b"},
				},
			})
		case "/v1/chat/completions":
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"type": "server_error", "message": "busy"}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{map[string]any{
					"finish_reason": "stop",
					"message":       map[string]any{"role": "assistant", "content": "hi"},
				}},
				"usage": map[string]int{"prompt_tokens": 5, "completion_tokens": 2},
			})
		case "/v1/messages":
			if r.Header.Get("x-api-key") != "ant-key" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":          "msg_1",
				"model":       "claude-test",
				"stop_reason": "end_turn",
				"content":     []map[string]any{{"type": "text", "text": "hello"}},
				"usage":       map[string]int{"input_tokens": 4, "output_tokens": 3},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &modelclient.Client{HTTPClient: srv.Client()}

	models, err := client.ListModels(context.Background(), modelclient.FormatOpenAI, srv.URL+"/v1", "test-key")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	wantModels := []string{"llama3.2:3b", "qwen2.5-coder:7b"}
	if !slices.Equal(models, wantModels) {
		t.Fatalf("models = %v, want %v", models, wantModels)
	}

	ep, err := modelclient.ResolveEndpoint(srv.URL+"/v1", modelclient.FormatOpenAI)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := modelclient.DoWithRetry(context.Background(), 2, time.Millisecond, func(ctx context.Context) (*modelclient.OpenAIResponse, error) {
		return client.DoOpenAI(ctx, ep, "test-key", modelclient.OpenAIRequest{
			Model:    "llama3.2:3b",
			Messages: []modelclient.OpenAIMessage{{Role: "user", Content: "ping"}},
		})
	})
	if err != nil {
		t.Fatalf("DoWithRetry OpenAI: %v", err)
	}
	if attempts.Load() != 2 || len(resp.Choices) != 1 || resp.Choices[0].Message.Content != "hi" {
		t.Fatalf("unexpected OpenAI response: attempts=%d resp=%+v", attempts.Load(), resp)
	}

	antEP, err := modelclient.ResolveEndpoint(srv.URL, modelclient.FormatAnthropic)
	if err != nil {
		t.Fatal(err)
	}
	antResp, err := client.DoAnthropic(context.Background(), antEP, "ant-key", modelclient.AnthropicRequest{
		Model:     "claude-test",
		MaxTokens: 16,
		Messages:  []modelclient.AnthropicMessage{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("DoAnthropic: %v", err)
	}
	if len(antResp.Content) != 1 || antResp.Content[0].Text != "hello" {
		t.Fatalf("unexpected Anthropic response: %+v", antResp)
	}
}
