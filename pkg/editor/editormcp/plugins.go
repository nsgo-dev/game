package editormcp

import (
	"context"
	"fmt"
	"slices"

	"github.com/nsgo-dev/game/pkg/editor"
)

func mapAgentAction(a editor.AgentAction) Action {
	switch a {
	case editor.AgentRead:
		return ActionRead
	case editor.AgentEdit:
		return ActionEdit
	case editor.AgentCreate:
		return ActionCreate
	case editor.AgentDelete:
		return ActionDelete
	case editor.AgentRun:
		return ActionRun
	case editor.AgentCode:
		return ActionCode
	default:
		return ""
	}
}

func (s *Server) pluginMCPTool(pluginName string, pt editor.AgentTool) Tool {
	act := mapAgentAction(pt.Action)
	run := pt.Run
	return Tool{
		Name:        pt.Name,
		Title:       pt.Title,
		Description: pt.Description,
		InputSchema: slices.Clone(pt.InputSchema),
		Action:      act,
		DefaultOff:  act == ActionDelete,
		Destructive: act == ActionDelete,
		Handler: func(ctx context.Context, c *Call) (*Result, error) {
			var (
				res editor.AgentResult
				err error
			)
			if cerr := c.Editor(ctx, func(ed *editor.Editor) error {
				if ed == nil || !ed.PluginEnabled(pluginName) {
					return fmt.Errorf("editormcp: plugin %q is not enabled", pluginName)
				}
				res, err = run(ed, slices.Clone(c.Args))
				return err
			}); cerr != nil {
				return nil, cerr
			}
			return &Result{
				Text:       res.Text,
				Structured: res.Structured,
				PNG:        slices.Clone(res.PNG),
				Audio:      slices.Clone(res.Audio),
				AudioMIME:  res.AudioMIME,
			}, nil
		},
	}
}

// syncInitialPluginTools registers MCP tools for every plugin already active when New runs.
// Caller invokes syncTools afterwards.
func (s *Server) syncInitialPluginTools() {
	if s == nil || s.ed == nil {
		return
	}
	for _, name := range s.ed.ActivePlugins() {
		s.registerPluginTools(name)
	}
}

// onPluginLifecycle runs on the editor goroutine when a plugin turns on or off.
func (s *Server) onPluginLifecycle(name string, enabled bool) {
	if s == nil || s.isClosed() {
		return
	}
	if enabled {
		s.enablePluginTools(name)
		return
	}
	s.disablePluginTools(name)
}

func (s *Server) registerPluginTools(pluginName string) []Tool {
	if s == nil || s.ed == nil || pluginName == "" {
		return nil
	}
	pts := s.ed.PluginAgentTools(pluginName)
	if len(pts) == 0 {
		return nil
	}
	var (
		addedNames []string
		addedTools []Tool
	)
	for _, pt := range pts {
		t := s.pluginMCPTool(pluginName, pt)
		if err := s.registerTool(t); err != nil {
			continue
		}
		// Read back the normalized tool (with defaulted InputSchema).
		s.mu.Lock()
		stored := s.tools[t.Name]
		s.mu.Unlock()
		addedNames = append(addedNames, stored.Name)
		addedTools = append(addedTools, stored)
	}
	if len(addedNames) > 0 {
		s.mu.Lock()
		s.pluginTools[pluginName] = addedNames
		s.mu.Unlock()
	}
	return addedTools
}

func (s *Server) enablePluginTools(pluginName string) {
	s.mu.Lock()
	_, already := s.pluginTools[pluginName]
	s.mu.Unlock()
	if already {
		s.disablePluginTools(pluginName)
	}
	addedTools := s.registerPluginTools(pluginName)
	if len(addedTools) == 0 {
		return
	}
	s.syncTools(true)
	if s.autoScope != nil && !s.autoScope.Disposed() {
		_ = s.registerPluginAutomation(pluginName, addedTools)
	}
}

func (s *Server) disablePluginTools(pluginName string) {
	s.disposePluginAutomation(pluginName)
	s.mu.Lock()
	names := s.pluginTools[pluginName]
	delete(s.pluginTools, pluginName)
	for _, name := range names {
		delete(s.tools, name)
	}
	s.mu.Unlock()
	if len(names) == 0 {
		return
	}
	s.syncTools(true)
}
