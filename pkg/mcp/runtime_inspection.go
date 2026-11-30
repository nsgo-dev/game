package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/game/pkg/mcp/mcp3d"
	"github.com/nsgo-dev/game/pkg/mcp/mcpui"
	"github.com/nsgo-dev/nsgo/automation"
)

// Names of the runtime inspection tools that Config.ThreeD and Config.UI back.
const (
	// Tool3DNodesList lists the nodes of the configured mcp3d.Provider's scene graph.
	Tool3DNodesList = "game3d_nodes_list"
	// Tool3DNodeInspect reads one node of the configured mcp3d.Provider by path.
	Tool3DNodeInspect = "game3d_node_inspect"
	// Tool3DCamera reads the configured mcp3d.Provider's active camera.
	Tool3DCamera = "game3d_camera"
	// Tool3DRaycast casts a ray through the configured mcp3d.Provider's scene and reports the nearest hit.
	Tool3DRaycast = "game3d_raycast"
	// ToolUITree reads the configured mcpui.Provider's widget tree.
	ToolUITree = "game_ui_tree"
	// ToolUIActivate activates a widget of the configured mcpui.Provider by path or unique label.
	ToolUIActivate = "game_ui_activate"
)

var (
	schema3DNodeInspect = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["path"],"properties":{"path":{"type":"string"}}}`)
	schema3DRaycast     = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["origin","direction"],"properties":{"origin":{"$ref":"#/$defs/vec3"},"direction":{"$ref":"#/$defs/vec3"}},"$defs":{"vec3":{"type":"object","additionalProperties":false,"required":["x","y","z"],"properties":{"x":{"type":"number"},"y":{"type":"number"},"z":{"type":"number"}}}}}`)
	schemaUIActivate    = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["target","action"],"properties":{"target":{"type":"string"},"action":{"type":"object","additionalProperties":false,"required":["kind"],"properties":{"kind":{"type":"string"},"value":{"type":"string"}}}}}`)
)

func (b *Bridge) runtimeInspectionTools() []automation.Tool {
	return []automation.Tool{
		{Name: Tool3DNodesList, Description: "List nodes in the configured 3D scene graph with paths, transforms, bounds and assets.", InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false}`), Handler: b.handle3DNodesList},
		{Name: Tool3DNodeInspect, Description: "Inspect one configured 3D scene node by path.", InputSchema: schema3DNodeInspect, Handler: b.handle3DNodeInspect},
		{Name: Tool3DCamera, Description: "Read the configured 3D camera pose and projection.", InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false}`), Handler: b.handle3DCamera},
		{Name: Tool3DRaycast, Description: "Raycast through the configured 3D scene and report the nearest hit.", InputSchema: schema3DRaycast, Handler: b.handle3DRaycast},
		{Name: ToolUITree, Description: "Read the configured game UI widget tree, including labels, bounds, focus and values.", InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false}`), Handler: b.handleUITree},
		{Name: ToolUIActivate, Description: "Activate a configured UI widget by path or unique label through its own handler.", InputSchema: schemaUIActivate, Handler: b.handleUIActivate},
	}
}

func (b *Bridge) handle3DNodesList(_ context.Context, raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw); err != nil {
		return nil, fmt.Errorf("%s: %w", Tool3DNodesList, err)
	}
	if b.cfg.ThreeD == nil {
		return nil, fmt.Errorf("%s: 3D provider is not configured", Tool3DNodesList)
	}
	return struct {
		Nodes []mcp3d.Node `json:"nodes"`
	}{Nodes: b.cfg.ThreeD.Nodes()}, nil
}

func (b *Bridge) handle3DNodeInspect(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[struct {
		Path string `json:"path"`
	}](raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Tool3DNodeInspect, err)
	}
	if b.cfg.ThreeD == nil {
		return nil, fmt.Errorf("%s: 3D provider is not configured", Tool3DNodeInspect)
	}
	n, err := mcp3d.Find(b.cfg.ThreeD.Nodes(), args.Path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Tool3DNodeInspect, err)
	}
	return n, nil
}

func (b *Bridge) handle3DCamera(_ context.Context, raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw); err != nil {
		return nil, fmt.Errorf("%s: %w", Tool3DCamera, err)
	}
	if b.cfg.ThreeD == nil {
		return nil, fmt.Errorf("%s: 3D provider is not configured", Tool3DCamera)
	}
	return b.cfg.ThreeD.Camera(), nil
}

func (b *Bridge) handle3DRaycast(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[struct {
		Origin    mcp3d.Vec3 `json:"origin"`
		Direction mcp3d.Vec3 `json:"direction"`
	}](raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Tool3DRaycast, err)
	}
	if b.cfg.ThreeD == nil {
		return nil, fmt.Errorf("%s: 3D provider is not configured", Tool3DRaycast)
	}
	hit, ok := b.cfg.ThreeD.Raycast(args.Origin, args.Direction)
	return struct {
		Hit *mcp3d.Hit `json:"hit,omitempty"`
	}{Hit: func() *mcp3d.Hit {
		if !ok {
			return nil
		}
		return &hit
	}()}, nil
}

func (b *Bridge) handleUITree(_ context.Context, raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw); err != nil {
		return nil, fmt.Errorf("%s: %w", ToolUITree, err)
	}
	if b.cfg.UI == nil {
		return nil, fmt.Errorf("%s: UI provider is not configured", ToolUITree)
	}
	return b.cfg.UI.Snapshot(), nil
}

func (b *Bridge) handleUIActivate(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[struct {
		Target string       `json:"target"`
		Action mcpui.Action `json:"action"`
	}](raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ToolUIActivate, err)
	}
	if b.cfg.UI == nil {
		return nil, fmt.Errorf("%s: UI provider is not configured", ToolUIActivate)
	}
	if err := mcpui.Activate(b.cfg.UI, args.Target, args.Action); err != nil {
		return nil, fmt.Errorf("%s: %w", ToolUIActivate, err)
	}
	return struct {
		Activated string `json:"activated"`
	}{Activated: args.Target}, nil
}
