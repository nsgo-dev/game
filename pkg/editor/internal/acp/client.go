// Package acp implements the JSON-RPC-over-stdio core of the Agent Client Protocol. It deliberately exposes protocol values without depending on the editor, so probes and runners can share one transport implementation.
package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
)

// Client is one side of an ACP connection: it sends requests and notifications to an agent and reads the agent's responses, notifications and requests.
//
// One Call runs at a time and is the only reader of the connection. Writes (requests, responses to the agent's requests and notifications such as session/cancel) take their own lock, so a notification can be sent while a Call waits for its response, as session/cancel is sent during session/prompt.
type Client struct {
	r *bufio.Reader
	w io.Writer
	// callMu serializes Call, which owns reading and next.
	callMu sync.Mutex
	// writeMu serializes whole-line writes to w.
	writeMu sync.Mutex
	next    uint64
	// pending is the read started by an earlier Call whose context ended before the line arrived; the next Call takes its line instead of starting a second reader on r.
	pending chan readResult
}

type readResult struct {
	line []byte
	err  error
}

// New returns a client that reads the agent's messages from r and writes its own to w.
func New(r io.Reader, w io.Writer) *Client { return &Client{r: bufio.NewReader(r), w: w, next: 1} }

// Request is a JSON-RPC request the client sends.
type Request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      uint64 `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// Response is a JSON-RPC response to one of the client's requests.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError is a JSON-RPC error object.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// CodeMethodNotFound is the JSON-RPC error code for a method the receiver does not implement.
const CodeMethodNotFound = -32601

// Notification is a message the agent sent while a Call waited: a notification when ID is empty, or a request the client must answer with Respond when ID is set. JSON-RPC allows a number or a string as an ID, so ID keeps the agent's bytes.
type Notification struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// IsRequest reports whether n is a request that expects a response.
func (n Notification) IsRequest() bool { return len(n.ID) > 0 && !bytes.Equal(n.ID, []byte("null")) }

// Call sends one request and reads until its response. Notifications and requests received before the response are passed to onNotification in arrival order; a request is answered with a method-not-found error when onNotification is nil.
func (c *Client) Call(ctx context.Context, method string, params any, onNotification func(Notification) error) (json.RawMessage, error) {
	c.callMu.Lock()
	defer c.callMu.Unlock()
	if c.r == nil || c.w == nil {
		return nil, errors.New("acp: nil transport")
	}
	id := c.next
	c.next++
	if err := c.writeJSON(Request{JSONRPC: "2.0", ID: id, Method: method, Params: params}); err != nil {
		return nil, fmt.Errorf("acp: write %s: %w", method, err)
	}
	for {
		line, err := c.readLine(ctx)
		if err != nil {
			return nil, err
		}
		if len(line) == 0 {
			continue
		}
		var envelope struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(line, &envelope); err != nil {
			return nil, fmt.Errorf("acp: decode message: %w", err)
		}
		if envelope.Method != "" {
			n := Notification{JSONRPC: "2.0", ID: envelope.ID, Method: envelope.Method, Params: envelope.Params}
			if onNotification == nil {
				if n.IsRequest() {
					if err := c.Respond(n.ID, nil, &RPCError{Code: CodeMethodNotFound, Message: "method not found: " + n.Method}); err != nil {
						return nil, err
					}
				}
				continue
			}
			if err := onNotification(n); err != nil {
				return nil, err
			}
			continue
		}
		var got uint64
		if json.Unmarshal(envelope.ID, &got) != nil || got != id {
			continue
		}
		var response Response
		if err := json.Unmarshal(line, &response); err != nil {
			return nil, fmt.Errorf("acp: decode response: %w", err)
		}
		if response.Error != nil {
			return nil, fmt.Errorf("acp: %s: %s (%d)", method, response.Error.Message, response.Error.Code)
		}
		return response.Result, nil
	}
}

// Respond answers a request the agent sent, received by the notification callback, with result or with rpcErr when it is set.
func (c *Client) Respond(id json.RawMessage, result any, rpcErr *RPCError) error {
	if len(id) == 0 {
		return errors.New("acp: respond: request has no id")
	}
	msg := struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Result  any             `json:"result,omitempty"`
		Error   *RPCError       `json:"error,omitempty"`
	}{"2.0", id, result, rpcErr}
	if rpcErr == nil && result == nil {
		msg.Result = struct{}{}
	}
	return c.writeJSON(msg)
}

// Notify sends a notification. It does not wait for a Call in progress, so session/cancel reaches the agent while session/prompt waits for its response.
func (c *Client) Notify(method string, params any) error {
	return c.writeJSON(struct {
		JSONRPC string `json:"jsonrpc"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{"2.0", method, params})
}

// writeJSON writes v as one line.
func (c *Client) writeJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.w.Write(append(b, '\n'))
	return err
}

// readLine returns the next line, or ctx's error when ctx ends first. A read that ctx interrupted stays pending for the next call, so the connection never has two readers.
func (c *Client) readLine(ctx context.Context) ([]byte, error) {
	if c.pending == nil {
		ch := make(chan readResult, 1)
		go func() {
			b, err := c.r.ReadBytes('\n')
			ch <- readResult{b, err}
		}()
		c.pending = ch
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-c.pending:
		c.pending = nil
		if result.err != nil && (len(result.line) == 0 || !errors.Is(result.err, io.EOF)) {
			return nil, fmt.Errorf("acp: read: %w", result.err)
		}
		return bytes.TrimSpace(result.line), nil
	}
}

// Initialize sends initialize.
func (c *Client) Initialize(ctx context.Context, params any, on func(Notification) error) (json.RawMessage, error) {
	return c.Call(ctx, "initialize", params, on)
}

// SessionNew sends session/new.
func (c *Client) SessionNew(ctx context.Context, params any, on func(Notification) error) (json.RawMessage, error) {
	return c.Call(ctx, "session/new", params, on)
}

// SessionLoad sends session/load, which agents answer after replaying the session's history as session/update notifications.
func (c *Client) SessionLoad(ctx context.Context, params any, on func(Notification) error) (json.RawMessage, error) {
	return c.Call(ctx, "session/load", params, on)
}

// SessionResume sends session/resume, which continues a session without replaying it.
func (c *Client) SessionResume(ctx context.Context, params any, on func(Notification) error) (json.RawMessage, error) {
	return c.Call(ctx, "session/resume", params, on)
}

// SessionSetConfigOption sends session/set_config_option.
func (c *Client) SessionSetConfigOption(ctx context.Context, params any, on func(Notification) error) (json.RawMessage, error) {
	return c.Call(ctx, "session/set_config_option", params, on)
}

// SessionSetModel sends session/set_model, the older way to pick a model that agents such as Gemini CLI still implement in place of a model config option.
func (c *Client) SessionSetModel(ctx context.Context, params any, on func(Notification) error) (json.RawMessage, error) {
	return c.Call(ctx, "session/set_model", params, on)
}

// Prompt sends session/prompt.
func (c *Client) Prompt(ctx context.Context, params any, on func(Notification) error) (json.RawMessage, error) {
	return c.Call(ctx, "session/prompt", params, on)
}

// Cancel sends the session/cancel notification for the session params names. The agent then ends the prompt in progress with the cancelled stop reason.
func (c *Client) Cancel(params any) error {
	return c.Notify("session/cancel", params)
}

// PermissionOption is one of the choices an agent offers in session/request_permission.
type PermissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name,omitempty"`
	Kind     string `json:"kind"`
}

// ToolCallUpdate is the tool call a permission request is about. Title is display text; Name, when the agent sends it, is the tool's programmatic name; Kind is one of ACP's tool kinds (read, edit, delete, move, search, execute, think, fetch, switch_mode, other).
type ToolCallUpdate struct {
	ToolCallID string          `json:"toolCallId"`
	Title      string          `json:"title,omitempty"`
	Name       string          `json:"name,omitempty"`
	Kind       string          `json:"kind,omitempty"`
	Meta       json.RawMessage `json:"_meta,omitempty"`
}

// PermissionRequest is the params of session/request_permission.
type PermissionRequest struct {
	SessionID string             `json:"sessionId"`
	ToolCall  ToolCallUpdate     `json:"toolCall"`
	Options   []PermissionOption `json:"options"`
}

// deniedToolKinds are the tool kinds that change files or run commands; ChoosePermission rejects them whatever tool asks.
var deniedToolKinds = []string{"edit", "delete", "move", "execute"}

// ChoosePermission enforces editor policy for an ACP permission request. A call to a tool of the editorServer MCP server (see IsServerTool) whose kind is not edit, delete, move or execute gets the agent's allow_once option. Every other request gets reject_once, and a request without the option it needs fails closed with an error.
func ChoosePermission(req PermissionRequest, editorServer string) (string, error) {
	if !slices.Contains(deniedToolKinds, req.ToolCall.Kind) && IsServerTool(req.ToolCall, editorServer) {
		for _, option := range req.Options {
			if option.Kind == "allow_once" {
				return option.OptionID, nil
			}
		}
	}
	for _, option := range req.Options {
		if option.Kind == "reject_once" {
			return option.OptionID, nil
		}
	}
	return "", fmt.Errorf("acp: permission request for %q has no safe option", describeToolCall(req.ToolCall))
}

// IsServerTool reports whether call is a call to a tool of the MCP server named server, as the agent identifies it. ACP has no field for the server, so it accepts the identifications agents send:
//   - Gemini CLI's toolCall._meta["gemini-cli"].mcp.server_name;
//   - a programmatic Name of the form mcp__<server>__<tool> (Claude Code and Codex), <server>_<tool> (OpenCode) or <server>/<tool>.
//
// Title is display text an agent may compose from anything, so it never counts.
func IsServerTool(call ToolCallUpdate, server string) bool {
	if server == "" {
		return false
	}
	if len(call.Meta) > 0 {
		var meta struct {
			Gemini struct {
				MCP struct {
					ServerName string `json:"server_name"`
				} `json:"mcp"`
			} `json:"gemini-cli"`
		}
		if json.Unmarshal(call.Meta, &meta) == nil && meta.Gemini.MCP.ServerName == server {
			return true
		}
	}
	for _, prefix := range []string{"mcp__" + server + "__", server + "_", server + "/"} {
		if rest, ok := strings.CutPrefix(call.Name, prefix); ok && rest != "" {
			return true
		}
	}
	return false
}

func describeToolCall(call ToolCallUpdate) string {
	switch {
	case call.Name != "":
		return call.Name
	case call.Title != "":
		return call.Title
	default:
		return call.ToolCallID
	}
}
