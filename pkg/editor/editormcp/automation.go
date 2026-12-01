package editormcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/nsgo-dev/nsgo/automation"
	"github.com/nsgo-dev/nsgo/core"
)

// AutomationResult is what a tool registered by RegisterAutomation returns to nsgo mcp: app tools return JSON, so a PNG comes as base64 text (nsgo-dev/nsgo#2343).
type AutomationResult struct {
	// Text is the tool's text for the agent.
	Text string `json:"text,omitempty"`
	// Structured is the tool's structured result, or absent.
	Structured any `json:"structured,omitempty"`
	// PNGBase64 is the tool's PNG in base64, or empty.
	PNGBase64 string `json:"pngBase64,omitempty"`
	// AudioBase64 is the tool's audio in base64, or empty.
	AudioBase64 string `json:"audioBase64,omitempty"`
	// SaveWarning is set while the editor's automatic saving is failing, so the agent does not build on edits not on disk.
	SaveWarning *SaveWarning `json:"saveWarning,omitempty"`
}

// RegisterAutomation registers the server's tools with github.com/nsgo-dev/nsgo/automation on cx, so that nsgo mcp offers them too while the editor runs under go tool nsgo dev -automation or go tool nsgo test, beside the tools that drive its windows. Plugin-contributed tools are registered on a per-plugin child scope (core.Scope.Child) that is created when a plugin turns on and disposed when it turns off, keeping nsgo mcp in sync with active plugins. cx must be a scope on the editor's goroutine, the one Options.Run hands functions to; all tools are unregistered when cx is cleaned up. App tools run synchronously on that goroutine (nsgo-dev/nsgo#2342), so each call runs there from start to end: game_check holds the editor until the check ends. In ordinary and release builds automation registers nothing, and the server's own endpoint (Open) is how agents reach the editor.
func (s *Server) RegisterAutomation(cx *core.Scope) error {
	if s == nil || cx == nil {
		return nil
	}
	if s.isClosed() {
		return errors.New("editormcp: the editor's server is closed")
	}
	s.disposeAllPluginAutomation()
	s.autoScope = cx
	if s.autoPluginScopes == nil {
		s.autoPluginScopes = map[string]*core.Scope{}
	}
	cx.Run(func() {
		cx.Cleanup(func() {
			if s.autoScope == cx {
				s.autoScope = nil
				s.autoPluginScopes = nil
			}
		})
	})

	s.mu.Lock()
	pluginToolSet := map[string]bool{}
	pluginNames := slices.Sorted(maps.Keys(s.pluginTools))
	byPlugin := make(map[string][]Tool, len(pluginNames))
	for _, pname := range pluginNames {
		for _, tname := range s.pluginTools[pname] {
			pluginToolSet[tname] = true
			if t, ok := s.tools[tname]; ok {
				byPlugin[pname] = append(byPlugin[pname], t)
			}
		}
	}
	s.mu.Unlock()

	for _, t := range s.Tools() {
		if pluginToolSet[t.Name] {
			continue
		}
		if err := s.registerAutomationTool(cx, t); err != nil {
			return err
		}
	}
	for _, pname := range pluginNames {
		if err := s.registerPluginAutomation(pname, byPlugin[pname]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) registerAutomationTool(cx *core.Scope, t Tool) error {
	var err error
	cx.Run(func() {
		err = automation.Register(cx, automation.Tool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				res, err := s.call(ctx, t, args, true)
				if err != nil {
					var edit *EditError
					if errors.As(err, &edit) {
						return nil, edit
					}
					var perm *PermissionError
					if errors.As(err, &perm) {
						return nil, perm
					}
					return nil, err
				}
				out := AutomationResult{Text: res.Text, Structured: res.Structured, SaveWarning: res.SaveWarning}
				if res.PNG != nil {
					out.PNGBase64 = base64.StdEncoding.EncodeToString(res.PNG)
				}
				if res.Audio != nil {
					out.AudioBase64 = base64.StdEncoding.EncodeToString(res.Audio)
				}
				return out, nil
			},
		})
	})
	return err
}

func (s *Server) registerPluginAutomation(pluginName string, tools []Tool) error {
	if s == nil || s.autoScope == nil || s.autoScope.Disposed() || len(tools) == 0 {
		return nil
	}
	s.disposePluginAutomation(pluginName)
	var child *core.Scope
	s.autoScope.Run(func() {
		child = s.autoScope.Child()
	})
	if child == nil {
		return nil
	}
	if s.autoPluginScopes == nil {
		s.autoPluginScopes = map[string]*core.Scope{}
	}
	s.autoPluginScopes[pluginName] = child
	for _, t := range tools {
		if err := s.registerAutomationTool(child, t); err != nil {
			delete(s.autoPluginScopes, pluginName)
			child.Dispose()
			return err
		}
	}
	return nil
}

func (s *Server) disposePluginAutomation(pluginName string) {
	if s == nil || len(s.autoPluginScopes) == 0 {
		return
	}
	child, ok := s.autoPluginScopes[pluginName]
	if !ok {
		return
	}
	delete(s.autoPluginScopes, pluginName)
	if child != nil && !child.Disposed() {
		child.Dispose()
	}
}

func (s *Server) disposeAllPluginAutomation() {
	if s == nil || len(s.autoPluginScopes) == 0 {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(s.autoPluginScopes)) {
		s.disposePluginAutomation(name)
	}
}
