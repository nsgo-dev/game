package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestCallStreamsNotificationsAndResult(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	client := New(clientConn, clientConn)
	go func() {
		line, _ := bufio.NewReader(serverConn).ReadString('\n')
		if strings.Contains(line, `"method":"initialize"`) {
			_, _ = fmt.Fprint(serverConn, `{"jsonrpc":"2.0","method":"session/update","params":{"text":"hi"}}
{"jsonrpc":"2.0","id":1,"result":{"ok":true}}
`)
		}
	}()
	var got string
	result, err := client.Initialize(context.Background(), map[string]any{"clientName": "test"}, func(n Notification) error { got = n.Method; return nil })
	if err != nil || got != "session/update" || string(result) != `{"ok":true}` {
		t.Fatalf("result=%s notification=%q err=%v", result, got, err)
	}
}

// session/cancel is a notification the client sends while session/prompt waits for its response; the agent answers the prompt only after it reads the cancel, so a client that cannot write during a Call never sees the response.
func TestCancelIsSentWhilePromptWaits(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	client := New(clientConn, clientConn)
	promptRead := make(chan struct{})
	go func() {
		r := bufio.NewReader(serverConn)
		line, _ := r.ReadString('\n')
		if !strings.Contains(line, `"method":"session/prompt"`) {
			return
		}
		close(promptRead)
		line, _ = r.ReadString('\n')
		if strings.Contains(line, `"method":"session/cancel"`) {
			_, _ = fmt.Fprint(serverConn, `{"jsonrpc":"2.0","id":1,"result":{"stopReason":"cancelled"}}`+"\n")
		}
	}()
	type outcome struct {
		result json.RawMessage
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := client.Prompt(context.Background(), map[string]any{"sessionId": "s"}, nil)
		done <- outcome{result, err}
	}()
	<-promptRead
	sent := make(chan error, 1)
	go func() { sent <- client.Cancel(map[string]any{"sessionId": "s"}) }()
	select {
	case err := <-sent:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("session/cancel blocked while session/prompt waited for its response")
	}
	select {
	case got := <-done:
		if got.err != nil || !strings.Contains(string(got.result), `"cancelled"`) {
			t.Fatalf("prompt = %s, %v", got.result, got.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("prompt response never arrived")
	}
}

// JSON-RPC IDs may be strings; the client answers an agent's request with the ID it sent, and answers a request nobody handles with method-not-found so the agent does not wait forever.
func TestRespondKeepsRequestIDAndRefusesUnknownRequests(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	client := New(clientConn, clientConn)
	answers := make(chan string, 2)
	go func() {
		r := bufio.NewReader(serverConn)
		if _, err := r.ReadString('\n'); err != nil {
			return
		}
		_, _ = fmt.Fprint(serverConn, `{"jsonrpc":"2.0","id":"perm-1","method":"fs/read_text_file","params":{}}`+"\n")
		line, _ := r.ReadString('\n')
		answers <- line
		_, _ = fmt.Fprint(serverConn, `{"jsonrpc":"2.0","id":1,"result":{}}`+"\n")
	}()
	if _, err := client.Call(context.Background(), "session/new", map[string]any{}, nil); err != nil {
		t.Fatal(err)
	}
	line := <-answers
	if !strings.Contains(line, `"id":"perm-1"`) || !strings.Contains(line, fmt.Sprint(CodeMethodNotFound)) {
		t.Fatalf("answer = %s", line)
	}
}

func TestChoosePermissionFailsClosed(t *testing.T) {
	const editor = "nsgo-game-editor"
	allowOrReject := []PermissionOption{{OptionID: "yes", Name: "Allow once", Kind: "allow_once"}, {OptionID: "no", Name: "Reject", Kind: "reject_once"}}
	for _, tc := range []struct {
		name string
		call ToolCallUpdate
		want string
	}{
		{"gemini mcp meta", ToolCallUpdate{ToolCallID: "1", Title: `{"op":"x"}`, Kind: "other", Meta: json.RawMessage(`{"gemini-cli":{"mcp":{"server_name":"nsgo-game-editor","tool_name":"scene_edit"}}}`)}, "yes"},
		{"claude name", ToolCallUpdate{ToolCallID: "2", Name: "mcp__nsgo-game-editor__scene_edit", Kind: "other"}, "yes"},
		{"opencode name", ToolCallUpdate{ToolCallID: "3", Name: "nsgo-game-editor_scene_edit"}, "yes"},
		{"other server", ToolCallUpdate{ToolCallID: "4", Name: "mcp__nsgo-game__game_click", Kind: "other"}, "no"},
		{"other gemini server", ToolCallUpdate{ToolCallID: "5", Kind: "other", Meta: json.RawMessage(`{"gemini-cli":{"mcp":{"server_name":"nsgo-game","tool_name":"x"}}}`)}, "no"},
		{"title is not identity", ToolCallUpdate{ToolCallID: "6", Title: "mcp__nsgo-game-editor__scene_edit", Kind: "other"}, "no"},
		{"server name alone", ToolCallUpdate{ToolCallID: "7", Name: "nsgo-game-editor_"}, "no"},
		{"edit kind", ToolCallUpdate{ToolCallID: "8", Name: "mcp__nsgo-game-editor__scene_edit", Kind: "edit"}, "no"},
		{"delete kind", ToolCallUpdate{ToolCallID: "9", Name: "write_file", Kind: "delete"}, "no"},
		{"move kind", ToolCallUpdate{ToolCallID: "10", Name: "mv", Kind: "move"}, "no"},
		{"execute kind", ToolCallUpdate{ToolCallID: "11", Name: "bash", Kind: "execute"}, "no"},
	} {
		got, err := ChoosePermission(PermissionRequest{SessionID: "s", ToolCall: tc.call, Options: allowOrReject}, editor)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
	if _, err := ChoosePermission(PermissionRequest{ToolCall: ToolCallUpdate{ToolCallID: "x", Name: "bash", Kind: "execute"}, Options: []PermissionOption{{OptionID: "yes", Kind: "allow_once"}, {OptionID: "always", Kind: "allow_always"}}}, editor); err == nil {
		t.Fatal("a request without reject_once was allowed")
	}
	if _, err := ChoosePermission(PermissionRequest{ToolCall: ToolCallUpdate{ToolCallID: "x", Name: "mcp__nsgo-game-editor__scene_edit"}, Options: []PermissionOption{{OptionID: "always", Kind: "allow_always"}}}, editor); err == nil {
		t.Fatal("an editor tool was allowed for good instead of once")
	}
}

// The params of a real session/request_permission carry the tool under toolCall, not a top-level toolName.
func TestPermissionRequestDecodesACPShape(t *testing.T) {
	raw := `{"sessionId":"s","toolCall":{"toolCallId":"c1","title":"scene_edit","name":"mcp__nsgo-game-editor__scene_edit","kind":"other","status":"pending"},"options":[{"optionId":"once","name":"Allow once","kind":"allow_once"},{"optionId":"reject","name":"Reject","kind":"reject_once"}]}`
	var req PermissionRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	if got, err := ChoosePermission(req, "nsgo-game-editor"); err != nil || got != "once" {
		t.Fatalf("got %q, %v", got, err)
	}
}
