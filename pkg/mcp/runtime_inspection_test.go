//go:build !release

package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/nsgo-dev/game/pkg/mcp"
	"github.com/nsgo-dev/game/pkg/mcp/mcp3d"
	"github.com/nsgo-dev/game/pkg/mcp/mcpui"
)

type inspectionProvider struct {
	nodes     []mcp3d.Node
	ui        mcpui.Snapshot
	activated string
}

func (p *inspectionProvider) Nodes() []mcp3d.Node { return p.nodes }
func (p *inspectionProvider) Camera() mcp3d.Camera {
	return mcp3d.Camera{Projection: "perspective", FOV: 60}
}
func (p *inspectionProvider) Raycast(origin, direction mcp3d.Vec3) (mcp3d.Hit, bool) {
	if origin.X == 0 && direction.Z == 1 {
		return mcp3d.Hit{NodePath: "world/player", Distance: 2}, true
	}
	return mcp3d.Hit{}, false
}
func (p *inspectionProvider) Snapshot() mcpui.Snapshot { return p.ui }
func (p *inspectionProvider) Activate(path string, _ mcpui.Action) error {
	p.activated = path
	return nil
}

func TestRuntimeInspectionTools(t *testing.T) {
	p := &inspectionProvider{
		nodes: []mcp3d.Node{{Path: "world/player", Name: "Player"}},
		ui:    mcpui.Snapshot{Widgets: []mcpui.Widget{{Path: "menu/play", Label: "Play", Enabled: true}}},
	}
	b := mcp.New(mcp.Config{ThreeD: p, UI: p})
	ctx := context.Background()
	for _, name := range []string{mcp.Tool3DNodesList, mcp.Tool3DNodeInspect, mcp.Tool3DCamera, mcp.Tool3DRaycast, mcp.ToolUITree, mcp.ToolUIActivate} {
		found := false
		for _, tool := range b.Tools() {
			if tool.Name == name {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("Tools missing %s", name)
		}
	}
	var node struct {
		Path string `json:"path"`
	}
	raw, err := b.CallTool(ctx, mcp.Tool3DNodeInspect, json.RawMessage(`{"path":"world/player"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &node); err != nil || node.Path != "world/player" {
		t.Fatalf("node = %s, err=%v", raw, err)
	}
	raw, err = b.CallTool(ctx, mcp.Tool3DRaycast, json.RawMessage(`{"origin":{"x":0,"y":0,"z":0},"direction":{"x":0,"y":0,"z":1}}`))
	if err != nil || !json.Valid(raw) {
		t.Fatalf("raycast = %s, err=%v", raw, err)
	}
	if _, err := b.CallTool(ctx, mcp.ToolUIActivate, json.RawMessage(`{"target":"Play","action":{"kind":"press"}}`)); err != nil {
		t.Fatal(err)
	}
	if p.activated != "menu/play" {
		t.Fatalf("activated %q", p.activated)
	}
	if _, err := b.CallTool(ctx, mcp.ToolUIActivate, json.RawMessage(`{"target":"Missing","action":{"kind":"press"}}`)); !errors.Is(err, mcpui.ErrNotFound) {
		t.Fatalf("missing activation err=%v", err)
	}
	for _, bad := range []struct{ tool, args string }{
		{mcp.Tool3DNodeInspect, `{"path":"world/player"} {"path":"world/other"}`},
		{mcp.Tool3DNodeInspect, `{"path":"world/player"} x`},
		{mcp.Tool3DRaycast, `{"origin":{"x":0,"y":0,"z":0,"w":1},"direction":{"x":0,"y":0,"z":1}}`},
		{mcp.ToolUITree, `{"depth":1}`},
	} {
		if _, err := b.CallTool(ctx, bad.tool, json.RawMessage(bad.args)); err == nil {
			t.Errorf("%s accepted %s", bad.tool, bad.args)
		}
	}
	if _, err := b.CallTool(ctx, mcp.ToolUITree, nil); err != nil {
		t.Errorf("%s without arguments: %v", mcp.ToolUITree, err)
	}
}
