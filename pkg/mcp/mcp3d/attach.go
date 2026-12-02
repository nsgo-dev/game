//go:build !release

package mcp3d

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/mcp"
	"github.com/nsgo-dev/game/pkg/physics3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/game/pkg/world3d"
	"github.com/nsgo-dev/nsgo/automation"
)

const (
	defaultRaycastMaxDist = float32(1000)
	defaultViewWidth      = 640
	defaultViewHeight     = 360
)

var (
	schemaNodesList = json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"tag": {"type": "string", "description": "Filter nodes carrying this tag."},
			"name": {"type": "string", "description": "Case-insensitive substring match against node name or path."},
			"parent": {"type": "string", "description": "Filter direct children of the node with this path."},
			"visible_only": {"type": "boolean", "description": "When true, return only visible, enabled nodes."},
			"offset": {"type": "integer", "minimum": 0},
			"limit": {"type": "integer", "minimum": 1}
		}
	}`)
	schemaNodeInspect = json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"required": ["path"],
		"properties": {
			"path": {"type": "string", "description": "Unique node path returned by game3d_nodes_list."}
		}
	}`)
	schemaCamera  = json.RawMessage(`{"type":"object","additionalProperties":false}`)
	schemaRaycast = json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"x": {"type": "number", "description": "Screen-space X coordinate to unproject through the active 3D camera."},
			"y": {"type": "number", "description": "Screen-space Y coordinate to unproject through the active 3D camera."},
			"width": {"type": "number", "exclusiveMinimum": 0, "description": "Optional viewport width for screen-space raycasting."},
			"height": {"type": "number", "exclusiveMinimum": 0, "description": "Optional viewport height for screen-space raycasting."},
			"origin": {"$ref": "#/$defs/vec3", "description": "World-space ray origin."},
			"direction": {"$ref": "#/$defs/vec3", "description": "World-space ray direction."},
			"max_distance": {"type": "number", "exclusiveMinimum": 0, "description": "Maximum ray distance in world units (default 1000)."},
			"source": {"type": "string", "enum": ["all", "scene3d", "physics3d"], "description": "Which subsystem(s) to raycast (default \"all\")."},
			"layer_mask": {"type": "integer", "minimum": 0, "description": "Optional 32-bit layer bitmask for scene3d and physics3d raycasts."},
			"all": {"type": "boolean", "description": "When true, return every hit along the ray sorted nearest first."}
		},
		"$defs": {
			"vec3": {
				"type": "object",
				"additionalProperties": false,
				"required": ["x", "y", "z"],
				"properties": {
					"x": {"type": "number"},
					"y": {"type": "number"},
					"z": {"type": "number"}
				}
			}
		}
	}`)
	schemaBodiesList = json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"tag": {"type": "string", "description": "Filter bodies with this exact tag."},
			"kind": {"type": "string", "enum": ["dynamic", "static", "kinematic", "trigger"], "description": "Filter by body motion kind."},
			"sleeping": {"type": "boolean", "description": "Filter by sleep state."},
			"offset": {"type": "integer", "minimum": 0},
			"limit": {"type": "integer", "minimum": 1}
		}
	}`)
)

type binding struct {
	bridge *mcp.Bridge
	cfg    Config
}

// Attach registers the 3D scene, camera, raycast, physics, and screenshot MCP
// tools on bridge. Passing a nil bridge is a no-op returning nil.
// Call Attach on the engine goroutine alongside mcp.Attach.
func Attach(bridge *mcp.Bridge, cfg Config) error {
	if bridge == nil {
		return nil
	}
	if len(cfg.GridMaps) > 0 {
		copied := make(map[string]*world3d.GridMap, len(cfg.GridMaps))
		for k, v := range cfg.GridMaps {
			copied[k] = v
		}
		cfg.GridMaps = copied
	}
	b := &binding{bridge: bridge, cfg: cfg}
	return bridge.RegisterTools(
		automation.Tool{
			Name:        ToolNodesList,
			Description: "List nodes in the 3D scene graph with stable paths, hierarchy links, tags, transforms, bounds, sockets, and model/material summaries.",
			InputSchema: schemaNodesList,
			Handler:     b.handleNodesList,
		},
		automation.Tool{
			Name:        ToolNodeInspect,
			Description: "Inspect one 3D scene node in detail by path (local/world transform, bounds, sockets, model, material, tags, children).",
			InputSchema: schemaNodeInspect,
			Handler:     b.handleNodeInspect,
		},
		automation.Tool{
			Name:        ToolCamera,
			Description: "Read the active 3D camera pose, projection parameters, and six view frustum planes.",
			InputSchema: schemaCamera,
			Handler:     b.handleCamera,
		},
		automation.Tool{
			Name:        ToolRaycast,
			Description: "Cast a ray from a screen point (x, y) or world ray (origin, direction) through scene3d picking and physics3d.",
			InputSchema: schemaRaycast,
			Handler:     b.handleRaycast,
		},
		automation.Tool{
			Name:        ToolBodiesList,
			Description: "List 3D physics bodies with motion kind, pose, shape, velocities, sleep state, and active contacts.",
			InputSchema: schemaBodiesList,
			Handler:     b.handleBodiesList,
		},
		automation.Tool{
			Name:        ToolScreenshot,
			Description: "Capture or render the 3D scene view as a PNG with optional wireframe bounds, collider, camera frustum, grid, and axis overlays.",
			InputSchema: schemaScreenshot,
			Handler:     b.handleScreenshot,
		},
	)
}

func (b *binding) activeScene() *scene3d.Scene {
	if b.cfg.SceneFunc != nil {
		if s := b.cfg.SceneFunc(); s != nil {
			return s
		}
	}
	return b.cfg.Scene
}

func (b *binding) activeBuilt() *scenemodel.Built {
	if b.cfg.BuiltFunc != nil {
		if built := b.cfg.BuiltFunc(); built != nil {
			return built
		}
	}
	return b.cfg.Built
}

func (b *binding) activePhysics() *physics3d.World {
	if b.cfg.PhysicsFunc != nil {
		if w := b.cfg.PhysicsFunc(); w != nil {
			return w
		}
	}
	return b.cfg.Physics
}

func (b *binding) activeCamera() *scene3d.Camera {
	if b.bridge != nil && b.bridge.CameraOverrideActive() {
		if cam := b.bridge.Camera3D(); cam != nil {
			return cam
		}
	}
	if b.cfg.CameraFunc != nil {
		if c := b.cfg.CameraFunc(); c != nil {
			return c
		}
	}
	if b.cfg.Camera != nil {
		return b.cfg.Camera
	}
	if b.bridge != nil {
		if c := b.bridge.Camera3D(); c != nil {
			return c
		}
	}
	if built := b.activeBuilt(); built != nil && len(built.Cameras) > 0 && built.Cameras[0] != nil {
		vw, vh := b.viewSize()
		aspect := float32(16.0 / 9.0)
		if vw > 0 && vh > 0 {
			aspect = vw / vh
		}
		return built.Cameras[0].SceneCamera(aspect)
	}
	return nil
}

func (b *binding) viewSize() (float32, float32) {
	if b.cfg.ViewSizeFunc != nil {
		sz := b.cfg.ViewSizeFunc()
		if sz.Width > 0 && sz.Height > 0 {
			return float32(sz.Width), float32(sz.Height)
		}
	}
	if b.bridge != nil {
		sz := b.bridge.ViewSize()
		if sz.Width > 0 && sz.Height > 0 {
			return float32(sz.Width), float32(sz.Height)
		}
	}
	return defaultViewWidth, defaultViewHeight
}

func (b *binding) handleNodesList(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[struct {
		Tag         string `json:"tag"`
		Name        string `json:"name"`
		Parent      string `json:"parent"`
		VisibleOnly bool   `json:"visible_only"`
		Offset      int    `json:"offset"`
		Limit       *int   `json:"limit"`
	}](raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ToolNodesList, err)
	}
	if args.Offset < 0 {
		return nil, fmt.Errorf("%s: offset must be >= 0", ToolNodesList)
	}
	if args.Limit != nil && *args.Limit <= 0 {
		return nil, fmt.Errorf("%s: limit must be > 0", ToolNodesList)
	}

	nodes, _, ok := b.collectNodes()
	if !ok {
		return nil, fmt.Errorf("%s: no 3D scene or provider configured", ToolNodesList)
	}

	nameNeedle := strings.ToLower(strings.TrimSpace(args.Name))
	filtered := make([]Node, 0, len(nodes))
	for _, n := range nodes {
		if args.VisibleOnly && (!n.Visible || !n.Enabled) {
			continue
		}
		if args.Tag != "" && !slices.Contains(n.Tags, args.Tag) {
			continue
		}
		if args.Parent != "" && n.Parent != args.Parent {
			continue
		}
		if nameNeedle != "" &&
			!strings.Contains(strings.ToLower(n.Name), nameNeedle) &&
			!strings.Contains(strings.ToLower(n.Path), nameNeedle) {
			continue
		}
		filtered = append(filtered, n)
	}

	total := len(filtered)
	start := min(args.Offset, total)
	end := total
	if args.Limit != nil && *args.Limit < end-start {
		end = start + *args.Limit
	}
	page := filtered[start:end]
	if page == nil {
		page = []Node{}
	}
	return struct {
		Nodes    []Node `json:"nodes"`
		Total    int    `json:"total"`
		Returned int    `json:"returned"`
	}{
		Nodes:    page,
		Total:    total,
		Returned: len(page),
	}, nil
}

func (b *binding) handleNodeInspect(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[struct {
		Path string `json:"path"`
	}](raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ToolNodeInspect, err)
	}
	if args.Path == "" {
		return nil, fmt.Errorf("%s: path is required", ToolNodeInspect)
	}
	nodes, _, ok := b.collectNodes()
	if !ok {
		return nil, fmt.Errorf("%s: no 3D scene or provider configured", ToolNodeInspect)
	}
	n, err := Find(nodes, args.Path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ToolNodeInspect, err)
	}
	return n, nil
}

func (b *binding) handleCamera(_ context.Context, raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw); err != nil {
		return nil, fmt.Errorf("%s: %w", ToolCamera, err)
	}
	if cam := b.activeCamera(); cam != nil {
		safeCam, err := sanitizeCamera(cam)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ToolCamera, err)
		}
		return cameraFromScene3D(&safeCam), nil
	}
	if b.cfg.Provider != nil {
		return b.cfg.Provider.Camera(), nil
	}
	return nil, fmt.Errorf("%s: no 3D camera or provider configured", ToolCamera)
}

type raycastArgs struct {
	X           *float64 `json:"x"`
	Y           *float64 `json:"y"`
	Width       *float64 `json:"width"`
	Height      *float64 `json:"height"`
	Origin      *Vec3    `json:"origin"`
	Direction   *Vec3    `json:"direction"`
	MaxDistance *float64 `json:"max_distance"`
	Source      string   `json:"source"`
	LayerMask   *uint32  `json:"layer_mask"`
	All         bool     `json:"all"`
}

func (b *binding) handleRaycast(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[raycastArgs](raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ToolRaycast, err)
	}
	hasScreen := args.X != nil || args.Y != nil
	hasWorld := args.Origin != nil || args.Direction != nil
	if hasScreen && hasWorld {
		return nil, fmt.Errorf("%s: specify either screen coordinates (x, y) or a world ray (origin, direction), not both", ToolRaycast)
	}
	if !hasScreen && !hasWorld {
		return nil, fmt.Errorf("%s: either (x, y) or (origin, direction) is required", ToolRaycast)
	}

	source := args.Source
	if source == "" {
		source = "all"
	}
	switch source {
	case "all", "scene3d", "physics3d":
	default:
		return nil, fmt.Errorf("%s: invalid source %q (want all, scene3d, or physics3d)", ToolRaycast, source)
	}

	maxDist := defaultRaycastMaxDist
	if args.MaxDistance != nil {
		if err := validatePositiveFinite("max_distance", *args.MaxDistance); err != nil {
			return nil, fmt.Errorf("%s: %w", ToolRaycast, err)
		}
		maxDist = float32(*args.MaxDistance)
	}

	var worldRay math3d.Ray
	if hasScreen {
		if args.X == nil || args.Y == nil {
			return nil, fmt.Errorf("%s: both x and y are required for screen raycast", ToolRaycast)
		}
		if err := validateFinite("x", *args.X); err != nil {
			return nil, fmt.Errorf("%s: %w", ToolRaycast, err)
		}
		if err := validateFinite("y", *args.Y); err != nil {
			return nil, fmt.Errorf("%s: %w", ToolRaycast, err)
		}
		cam := b.activeCamera()
		if cam == nil {
			return nil, fmt.Errorf("%s: screen raycast requires a configured 3D camera", ToolRaycast)
		}
		rayCam, err := sanitizeCamera(cam)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ToolRaycast, err)
		}
		vw, vh := b.viewSize()
		if args.Width != nil {
			if err := validatePositiveFinite("width", *args.Width); err != nil {
				return nil, fmt.Errorf("%s: %w", ToolRaycast, err)
			}
			vw = float32(*args.Width)
		}
		if args.Height != nil {
			if err := validatePositiveFinite("height", *args.Height); err != nil {
				return nil, fmt.Errorf("%s: %w", ToolRaycast, err)
			}
			vh = float32(*args.Height)
		}
		if args.Width != nil || args.Height != nil || rayCam.Projection.Aspect <= 0 {
			rayCam.SetViewport(vw, vh)
		}
		worldRay = rayCam.ScreenRay(float32(*args.X), float32(*args.Y), vw, vh)
		if !isFiniteVec3(worldRay.Origin) || !isFiniteVec3(worldRay.Dir) || worldRay.Dir.LenSq() == 0 {
			return nil, fmt.Errorf("%s: degenerate screen ray from active camera", ToolRaycast)
		}
	} else {
		if args.Origin == nil || args.Direction == nil {
			return nil, fmt.Errorf("%s: both origin and direction are required for world raycast", ToolRaycast)
		}
		if err := validateVec3("origin", *args.Origin); err != nil {
			return nil, fmt.Errorf("%s: %w", ToolRaycast, err)
		}
		if err := validateVec3("direction", *args.Direction); err != nil {
			return nil, fmt.Errorf("%s: %w", ToolRaycast, err)
		}
		normDir, ok := normalizeVec3(*args.Direction)
		if !ok {
			return nil, fmt.Errorf("%s: direction must be non-zero", ToolRaycast)
		}
		worldRay = math3d.Ray{
			Origin: math3d.Vec3{X: args.Origin.X, Y: args.Origin.Y, Z: args.Origin.Z},
			Dir:    normDir,
		}
	}

	sc := b.activeScene()
	pw := b.activePhysics()
	hasGridMaps := b.hasNonNilGridMaps()
	if sc == nil && pw == nil && !hasGridMaps && b.cfg.Provider == nil {
		return nil, fmt.Errorf("%s: no 3D scene, physics world, or provider configured", ToolRaycast)
	}

	var hits []Hit
	if (source == "all" || source == "scene3d") && sc != nil {
		sc.UpdateTransforms()
		_, pathByNode, _ := b.collectNodes()
		layerMask := scene3d.LayerAll
		if args.LayerMask != nil {
			layerMask = *args.LayerMask
		}
		for _, rh := range sc.Raycast(worldRay, layerMask) {
			if !validHitDistance(rh.T, maxDist) {
				continue
			}
			h := Hit{
				Source:   "scene3d",
				Point:    vec3FromMath(rh.Point),
				Normal:   vec3FromMath(rh.Normal),
				Distance: rh.T,
			}
			if rh.Node != nil {
				h.NodePath = pathByNode[rh.Node]
				h.NodeID = rh.Node.ID()
				h.NodeName = rh.Node.Name
			}
			if rh.TriangleIndex >= 0 {
				tri := rh.TriangleIndex
				h.TriangleIndex = &tri
			}
			hits = append(hits, h)
		}
	}

	if (source == "all" || source == "scene3d") && hasGridMaps {
		for _, name := range b.sortedGridMapNames() {
			gm := b.cfg.GridMaps[name]
			if gm == nil {
				continue
			}
			gh, ok := gm.Raycast(worldRay, maxDist)
			if !ok || !validHitDistance(gh.Distance, maxDist) {
				continue
			}
			hits = append(hits, Hit{
				Source:   "world3d",
				NodePath: "gridmap/" + name,
				NodeName: name,
				Point:    vec3FromMath(gh.Point),
				Normal:   vec3FromMath(gh.Normal),
				Distance: gh.Distance,
			})
		}
	}

	if (source == "all" || source == "physics3d") && pw != nil {
		from := physics3d.Vec3{X: worldRay.Origin.X, Y: worldRay.Origin.Y, Z: worldRay.Origin.Z}
		end := worldRay.At(maxDist)
		if !isFiniteVec3(end) {
			return nil, fmt.Errorf("%s: ray endpoint overflows finite float32 range", ToolRaycast)
		}
		to := physics3d.Vec3{X: end.X, Y: end.Y, Z: end.Z}
		mask := physics3d.LayerAll
		if args.LayerMask != nil {
			mask = physics3d.LayerMask(*args.LayerMask)
		}
		for _, ph := range pw.RaycastLayer(from, to, mask) {
			if !validHitDistance(ph.Distance, maxDist) {
				continue
			}
			h := Hit{
				Source:   "physics3d",
				Point:    Vec3{X: ph.Point.X, Y: ph.Point.Y, Z: ph.Point.Z},
				Normal:   Vec3{X: ph.Normal.X, Y: ph.Normal.Y, Z: ph.Normal.Z},
				Distance: ph.Distance,
			}
			if ph.Body != nil {
				h.BodyID = ph.Body.ID
				h.BodyTag = ph.Body.Tag
			}
			hits = append(hits, h)
		}
	}

	if source == "all" && b.cfg.Provider != nil {
		if ph, ok := b.cfg.Provider.Raycast(vec3FromMath(worldRay.Origin), vec3FromMath(worldRay.Dir)); ok {
			if validHitDistance(ph.Distance, maxDist) {
				if ph.Source == "" {
					ph.Source = "provider"
				}
				hits = append(hits, ph)
			}
		}
	}

	slices.SortStableFunc(hits, func(a, b Hit) int {
		if c := cmp.Compare(a.Distance, b.Distance); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Source, b.Source); c != 0 {
			return c
		}
		if c := cmp.Compare(a.NodePath, b.NodePath); c != 0 {
			return c
		}
		return cmp.Compare(a.BodyID, b.BodyID)
	})

	if !args.All && len(hits) > 1 {
		hits = hits[:1]
	}
	var nearest *Hit
	if len(hits) > 0 {
		h := hits[0]
		nearest = &h
	}
	if hits == nil {
		hits = []Hit{}
	}
	return struct {
		Hit  *Hit  `json:"hit,omitempty"`
		Hits []Hit `json:"hits"`
		Ray  struct {
			Origin    Vec3 `json:"origin"`
			Direction Vec3 `json:"direction"`
		} `json:"ray"`
	}{
		Hit:  nearest,
		Hits: hits,
		Ray: struct {
			Origin    Vec3 `json:"origin"`
			Direction Vec3 `json:"direction"`
		}{
			Origin:    vec3FromMath(worldRay.Origin),
			Direction: vec3FromMath(worldRay.Dir),
		},
	}, nil
}

func (b *binding) handleBodiesList(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[struct {
		Tag      string `json:"tag"`
		Kind     string `json:"kind"`
		Sleeping *bool  `json:"sleeping"`
		Offset   int    `json:"offset"`
		Limit    *int   `json:"limit"`
	}](raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ToolBodiesList, err)
	}
	if args.Offset < 0 {
		return nil, fmt.Errorf("%s: offset must be >= 0", ToolBodiesList)
	}
	if args.Limit != nil && *args.Limit <= 0 {
		return nil, fmt.Errorf("%s: limit must be > 0", ToolBodiesList)
	}
	if args.Kind != "" {
		switch args.Kind {
		case "dynamic", "static", "kinematic", "trigger":
		default:
			return nil, fmt.Errorf("%s: invalid kind %q (want dynamic, static, kinematic, or trigger)", ToolBodiesList, args.Kind)
		}
	}

	pw := b.activePhysics()
	if pw == nil {
		return nil, fmt.Errorf("%s: no physics3d.World configured", ToolBodiesList)
	}

	activeContacts := pw.ActiveContacts()
	contactsByBody := make(map[int][]BodyContact)
	for _, ev := range activeContacts {
		if ev.BodyA == nil || ev.BodyB == nil {
			continue
		}
		contactsByBody[ev.BodyA.ID] = append(contactsByBody[ev.BodyA.ID], BodyContact{
			OtherBodyID:  ev.BodyB.ID,
			OtherBodyTag: ev.BodyB.Tag,
			Point:        Vec3{X: ev.Point.X, Y: ev.Point.Y, Z: ev.Point.Z},
			Normal:       Vec3{X: ev.Normal.X, Y: ev.Normal.Y, Z: ev.Normal.Z},
			Depth:        ev.Depth,
			IsTrigger:    ev.IsTrigger,
		})
		contactsByBody[ev.BodyB.ID] = append(contactsByBody[ev.BodyB.ID], BodyContact{
			OtherBodyID:  ev.BodyA.ID,
			OtherBodyTag: ev.BodyA.Tag,
			Point:        Vec3{X: ev.Point.X, Y: ev.Point.Y, Z: ev.Point.Z},
			Normal:       Vec3{X: -ev.Normal.X, Y: -ev.Normal.Y, Z: -ev.Normal.Z},
			Depth:        ev.Depth,
			IsTrigger:    ev.IsTrigger,
		})
	}

	rawBodies := pw.Bodies()
	filtered := make([]Body, 0, len(rawBodies))
	for _, body := range rawBodies {
		if body == nil {
			continue
		}
		rec := bodyFromPhysics3D(body, contactsByBody[body.ID])
		if args.Tag != "" && rec.Tag != args.Tag {
			continue
		}
		if args.Kind != "" && rec.Kind != args.Kind {
			continue
		}
		if args.Sleeping != nil && rec.Sleeping != *args.Sleeping {
			continue
		}
		filtered = append(filtered, rec)
	}
	slices.SortFunc(filtered, func(a, b Body) int {
		return cmp.Compare(a.ID, b.ID)
	})

	total := len(filtered)
	start := min(args.Offset, total)
	end := total
	if args.Limit != nil && *args.Limit < end-start {
		end = start + *args.Limit
	}
	page := filtered[start:end]
	if page == nil {
		page = []Body{}
	}
	return struct {
		Bodies         []Body `json:"bodies"`
		Total          int    `json:"total"`
		Returned       int    `json:"returned"`
		ActiveContacts int    `json:"active_contacts"`
	}{
		Bodies:         page,
		Total:          total,
		Returned:       len(page),
		ActiveContacts: len(activeContacts),
	}, nil
}

func (b *binding) hasNonNilGridMaps() bool {
	for _, gm := range b.cfg.GridMaps {
		if gm != nil {
			return true
		}
	}
	return false
}

func (b *binding) sortedGridMapNames() []string {
	if len(b.cfg.GridMaps) == 0 {
		return nil
	}
	names := make([]string, 0, len(b.cfg.GridMaps))
	for name, gm := range b.cfg.GridMaps {
		if gm != nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func (b *binding) collectNodes() ([]Node, map[*scene3d.Node]string, bool) {
	sc := b.activeScene()
	hasGridMaps := b.hasNonNilGridMaps()
	if sc == nil {
		var out []Node
		ok := false
		if b.cfg.Provider != nil {
			out = append(out, b.cfg.Provider.Nodes()...)
			ok = true
		}
		if hasGridMaps {
			out = append(out, b.gridMapNodes()...)
			ok = true
		}
		return out, nil, ok
	}
	sc.UpdateTransforms()
	built := b.activeBuilt()

	// Pre-assign unique deterministic paths for every node in pre-order.
	pathByNode := make(map[*scene3d.Node]string)
	usedPaths := make(map[string]struct{})
	var ordered []*scene3d.Node
	var visit func(n *scene3d.Node, parentPath, seg string)
	visit = func(n *scene3d.Node, parentPath, seg string) {
		if n == nil {
			return
		}
		if _, visited := pathByNode[n]; visited {
			return
		}
		full := seg
		if parentPath != "" {
			full = parentPath + "/" + seg
		}
		if _, dup := usedPaths[full]; dup {
			for suffix := 2; ; suffix++ {
				cand := fmt.Sprintf("%s#%d", full, suffix)
				if _, exists := usedPaths[cand]; !exists {
					full = cand
					break
				}
			}
		}
		usedPaths[full] = struct{}{}
		pathByNode[n] = full
		ordered = append(ordered, n)

		children := n.Children()
		counts := make(map[string]int, len(children))
		for _, ch := range children {
			if ch == nil {
				continue
			}
			name := ch.Name
			if name == "" {
				name = "node"
			}
			counts[name]++
		}
		seen := make(map[string]int, len(children))
		for _, ch := range children {
			if ch == nil {
				continue
			}
			name := ch.Name
			if name == "" {
				name = "node"
			}
			seen[name]++
			childSeg := name
			if counts[name] > 1 {
				childSeg = fmt.Sprintf("%s#%d", name, seen[name])
			}
			visit(ch, full, childSeg)
		}
	}
	if root := sc.Root(); root != nil {
		rootSeg := root.Name
		if rootSeg == "" {
			rootSeg = "root"
		}
		visit(root, "", rootSeg)
	}

	out := make([]Node, 0, len(ordered)+len(b.cfg.GridMaps))
	for _, n := range ordered {
		out = append(out, nodeFromScene3D(n, pathByNode, built))
	}
	if hasGridMaps {
		out = append(out, b.gridMapNodes()...)
	}
	return out, pathByNode, true
}

func (b *binding) gridMapNodes() []Node {
	names := b.sortedGridMapNames()
	if len(names) == 0 {
		return nil
	}
	out := make([]Node, 0, len(names))
	for _, name := range names {
		gm := b.cfg.GridMaps[name]
		if gm == nil {
			continue
		}
		box := gm.Bounds()
		hasBounds := validAABB(box)
		rec := Node{
			Path:      "gridmap/" + name,
			Name:      name,
			Kind:      "gridmap",
			Visible:   true,
			Enabled:   true,
			Scale:     Vec3{X: 1, Y: 1, Z: 1},
			HasBounds: hasBounds,
			MeshCount: gm.Count(),
		}
		if hasBounds {
			rec.BoundsMin = vec3FromMath(box.Min)
			rec.BoundsMax = vec3FromMath(box.Max)
			rec.Position = vec3FromMath(box.Center())
		}
		out = append(out, rec)
	}
	return out
}

func nodeFromScene3D(n *scene3d.Node, pathByNode map[*scene3d.Node]string, built *scenemodel.Built) Node {
	wt := n.WorldTransform()
	lt := n.Local
	wb := n.WorldBounds()
	hasBounds := validAABB(wb)

	rec := Node{
		ID:       n.ID(),
		Path:     pathByNode[n],
		Name:     n.Name,
		Kind:     "node",
		Position: vec3FromMath(wt.Pos),
		Scale:    vec3FromMath(wt.Scale),
		Visible:  n.Visible,
		Enabled:  n.Enabled,
		Layer:    n.Layer,
		Local: &Transform{
			Position: vec3FromMath(lt.Pos),
			Rotation: quatFromMath(lt.Rot),
			Scale:    vec3FromMath(lt.Scale),
		},
		World: &Transform{
			Position: vec3FromMath(wt.Pos),
			Rotation: quatFromMath(wt.Rot),
			Scale:    vec3FromMath(wt.Scale),
		},
		HasBounds: hasBounds,
	}
	if hasBounds {
		rec.BoundsMin = vec3FromMath(wb.Min)
		rec.BoundsMax = vec3FromMath(wb.Max)
	}
	if p := n.Parent(); p != nil {
		rec.Parent = pathByNode[p]
	}
	if children := n.Children(); len(children) > 0 {
		rec.Children = make([]string, 0, len(children))
		for _, ch := range children {
			rec.Children = append(rec.Children, pathByNode[ch])
		}
	}
	if len(n.Tags) > 0 {
		rec.Tags = slices.Clone(n.Tags)
	}

	if sockNames := n.SocketNames(); len(sockNames) > 0 {
		rec.Sockets = make([]Socket, 0, len(sockNames))
		for _, sName := range sockNames {
			sockNode := n.Socket(sName)
			if sockNode == nil {
				continue
			}
			s := Socket{
				Name:          sName,
				Path:          pathByNode[sockNode],
				LocalPosition: vec3FromMath(sockNode.Local.Pos),
				WorldPosition: vec3FromMath(sockNode.WorldTransform().Pos),
			}
			for _, att := range sockNode.Children() {
				s.Attached = append(s.Attached, pathByNode[att])
			}
			rec.Sockets = append(rec.Sockets, s)
		}
	}

	if obj, ok := n.UserData.(*sceneformat.ObjectDoc); ok && obj != nil {
		if obj.Model != "" {
			rec.Model = obj.Model
		} else if obj.Mesh != "" {
			rec.Model = obj.Mesh
		} else if obj.GridMap != "" {
			rec.Model = obj.GridMap
			rec.Kind = "gridmap"
		}
		if obj.Material != "" {
			rec.Material = obj.Material
		}
	}

	if drawable, ok := scene3d.AttachmentAs[*scenemodel.Drawable](n, scenemodel.AttachmentKey); ok && drawable != nil {
		rec.Kind = "mesh"
		rec.MeshCount = len(drawable.Parts)
		matIDs := make(map[uint32]struct{}, len(drawable.Parts))
		for _, part := range drawable.Parts {
			matIDs[part.MaterialID] = struct{}{}
			if len(part.Mesh.Indices) > 0 {
				rec.TriangleCount += len(part.Mesh.Indices) / 3
			} else {
				rec.TriangleCount += len(part.Mesh.Positions) / 3
			}
		}
		if len(drawable.Parts) > 0 {
			m := drawable.Parts[0].Material
			summary := &MaterialSummary{
				Name:              rec.Material,
				BaseColor:         [4]float32{m.BaseColor.X, m.BaseColor.Y, m.BaseColor.Z, m.BaseColor.W},
				Metallic:          m.Metallic,
				Roughness:         m.Roughness,
				Emissive:          vec3FromMath(m.Emissive),
				AlphaMode:         alphaModeName(m.AlphaMode),
				DoubleSided:       m.DoubleSided,
				DistinctMaterials: len(matIDs),
			}
			if m.BaseColorTexture != nil {
				summary.BaseColorTexture = m.BaseColorTexture.Name
				if rec.Material == "" {
					rec.Material = m.BaseColorTexture.Name
				}
			}
			rec.MaterialInfo = summary
		}
	}

	if built != nil {
		for _, cam := range built.Cameras {
			if cam != nil && cam.Node == n {
				rec.Kind = "camera"
				break
			}
		}
		for _, light := range built.Lights {
			if light != nil && light.Node == n {
				rec.Kind = "light"
				break
			}
		}
	}

	return rec
}

func cameraFromScene3D(cam *scene3d.Camera) Camera {
	proj := cam.Projection
	kind := "perspective"
	var fovDeg, orthoH float32
	if proj.Kind == scene3d.ProjectionOrthographic {
		kind = "orthographic"
		orthoH = proj.OrthoHeight
		if orthoH <= 0 {
			orthoH = 2
		}
	} else {
		fovRad := proj.FOVY
		if fovRad <= 0 {
			fovRad = math3d.DegToRad(60)
		}
		fovDeg = math3d.RadToDeg(fovRad)
	}
	aspect := proj.Aspect
	if aspect <= 0 {
		aspect = 1
	}
	near := proj.Near
	far := proj.Far
	if proj.Kind == scene3d.ProjectionOrthographic {
		if near == 0 && far == 0 {
			near, far = 0.1, 1000
		} else if far <= near {
			far = near + 1000
		}
	} else {
		if near <= 0 {
			near = 0.1
		}
		if far <= near {
			far = near + 1000
		}
	}

	fr := cam.Frustum()
	planeNames := [6]string{
		math3d.FrustumLeft:   "left",
		math3d.FrustumRight:  "right",
		math3d.FrustumBottom: "bottom",
		math3d.FrustumTop:    "top",
		math3d.FrustumNear:   "near",
		math3d.FrustumFar:    "far",
	}
	planes := make([]Plane, 6)
	for i, p := range fr.Planes {
		planes[i] = Plane{
			Name:     planeNames[i],
			Normal:   vec3FromMath(p.Normal),
			Distance: p.D,
		}
	}

	return Camera{
		Position:    vec3FromMath(cam.Pos),
		Forward:     vec3FromMath(cam.Forward()),
		Up:          vec3FromMath(cam.Up()),
		Right:       vec3FromMath(cam.Right()),
		Rotation:    quatFromMath(cam.Rot.Norm()),
		Projection:  kind,
		FOV:         fovDeg,
		OrthoHeight: orthoH,
		Aspect:      aspect,
		Near:        near,
		Far:         far,
		Frustum:     planes,
	}
}

func bodyFromPhysics3D(body *physics3d.Body, contacts []BodyContact) Body {
	kind := "dynamic"
	switch {
	case body.IsTrigger:
		kind = "trigger"
	case body.Static:
		kind = "static"
	case body.Kinematic:
		kind = "kinematic"
	}
	rot := body.Rot
	if rot == (physics3d.Quat{}) {
		rot = physics3d.QuatIdentity()
	}
	return Body{
		ID:              body.ID,
		Tag:             body.Tag,
		Kind:            kind,
		Position:        Vec3{X: body.Pos.X, Y: body.Pos.Y, Z: body.Pos.Z},
		Rotation:        Quat{X: rot.X, Y: rot.Y, Z: rot.Z, W: rot.W},
		Velocity:        Vec3{X: body.Vel.X, Y: body.Vel.Y, Z: body.Vel.Z},
		AngularVelocity: Vec3{X: body.AngVel.X, Y: body.AngVel.Y, Z: body.AngVel.Z},
		Mass:            body.Mass,
		Sleeping:        body.Sleeping,
		IsTrigger:       body.IsTrigger,
		Layer:           uint32(body.Layer),
		Mask:            uint32(body.Mask),
		Shape:           shapeSummary(body.Shape),
		Contacts:        contacts,
	}
}

func shapeSummary(s physics3d.Shape) BodyShape {
	switch s.Kind {
	case physics3d.ShapeBox:
		c := Vec3{X: s.Box.Center.X, Y: s.Box.Center.Y, Z: s.Box.Center.Z}
		he := Vec3{X: s.Box.HalfExtents.X, Y: s.Box.HalfExtents.Y, Z: s.Box.HalfExtents.Z}
		return BodyShape{Kind: "box", Center: &c, HalfExtents: &he}
	case physics3d.ShapeSphere:
		c := Vec3{X: s.Sphere.Center.X, Y: s.Sphere.Center.Y, Z: s.Sphere.Center.Z}
		return BodyShape{Kind: "sphere", Center: &c, Radius: s.Sphere.Radius}
	case physics3d.ShapeCapsule:
		a := Vec3{X: s.Capsule.A.X, Y: s.Capsule.A.Y, Z: s.Capsule.A.Z}
		b := Vec3{X: s.Capsule.B.X, Y: s.Capsule.B.Y, Z: s.Capsule.B.Z}
		return BodyShape{Kind: "capsule", A: &a, B: &b, Radius: s.Capsule.Radius}
	case physics3d.ShapeCylinder:
		ctr := s.Cylinder.Center()
		c := Vec3{X: ctr.X, Y: ctr.Y, Z: ctr.Z}
		a := Vec3{X: s.Cylinder.A.X, Y: s.Cylinder.A.Y, Z: s.Cylinder.A.Z}
		b := Vec3{X: s.Cylinder.B.X, Y: s.Cylinder.B.Y, Z: s.Cylinder.B.Z}
		return BodyShape{Kind: "cylinder", Center: &c, A: &a, B: &b, Radius: s.Cylinder.Radius, Height: s.Cylinder.B.Sub(s.Cylinder.A).Len()}
	case physics3d.ShapeConvexHull:
		return BodyShape{Kind: "convex_hull", VertexCount: len(s.Hull.Vertices())}
	case physics3d.ShapeCompound:
		return BodyShape{Kind: "compound", ChildCount: len(s.Children)}
	default:
		return BodyShape{Kind: "unknown"}
	}
}

func alphaModeName(mode render3d.AlphaMode) string {
	switch mode {
	case render3d.AlphaMask:
		return "mask"
	case render3d.AlphaBlend:
		return "blend"
	default:
		return "opaque"
	}
}

func vec3FromMath(v math3d.Vec3) Vec3 {
	return Vec3{X: v.X, Y: v.Y, Z: v.Z}
}

func quatFromMath(q math3d.Quat) Quat {
	return Quat{X: q.X, Y: q.Y, Z: q.Z, W: q.W}
}

func decodeArgs[T any](raw json.RawMessage) (T, error) {
	var zero T
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return zero, nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&zero); err != nil {
		return zero, fmt.Errorf("invalid arguments: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return zero, errors.New("invalid arguments: unexpected trailing data")
	}
	return zero, nil
}

func validateFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > math.MaxFloat32 {
		return fmt.Errorf("%s must be a finite number", name)
	}
	return nil
}

func validatePositiveFinite(name string, v float64) error {
	if err := validateFinite(name, v); err != nil {
		return err
	}
	if v <= 0 {
		return fmt.Errorf("%s must be positive", name)
	}
	return nil
}

func validateVec3(name string, v Vec3) error {
	if err := validateFinite(name+".x", float64(v.X)); err != nil {
		return err
	}
	if err := validateFinite(name+".y", float64(v.Y)); err != nil {
		return err
	}
	return validateFinite(name+".z", float64(v.Z))
}

func isFiniteFloat32(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

func isFiniteVec3(v math3d.Vec3) bool {
	return isFiniteFloat32(v.X) && isFiniteFloat32(v.Y) && isFiniteFloat32(v.Z)
}

func isFiniteQuat(q math3d.Quat) bool {
	return isFiniteFloat32(q.X) && isFiniteFloat32(q.Y) && isFiniteFloat32(q.Z) && isFiniteFloat32(q.W)
}

func validAABB(box math3d.AABB) bool {
	return isFiniteVec3(box.Min) && isFiniteVec3(box.Max) && !box.Empty()
}

func validHitDistance(dist, maxDist float32) bool {
	return isFiniteFloat32(dist) && dist >= 0 && dist <= maxDist
}

// normalizeVec3 normalizes a finite Vec3 in float64 with max-component scaling
// so very large (e.g. 1e38) or very small (e.g. 1e-25) vectors never overflow
// or underflow to zero in float32.
func normalizeVec3(v Vec3) (math3d.Vec3, bool) {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	scale := max(math.Abs(x), max(math.Abs(y), math.Abs(z)))
	if scale == 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return math3d.Vec3{}, false
	}
	sx, sy, sz := x/scale, y/scale, z/scale
	n := math.Sqrt(sx*sx + sy*sy + sz*sz)
	if n == 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return math3d.Vec3{}, false
	}
	out := math3d.Vec3{X: float32(sx / n), Y: float32(sy / n), Z: float32(sz / n)}
	if !isFiniteVec3(out) || out.LenSq() == 0 {
		return math3d.Vec3{}, false
	}
	return out, true
}

// sanitizeCamera validates that cam has a finite pose and replaces non-finite
// or degenerate projection/rotation parameters with safe defaults so frustum
// extraction, screen raycasts, and wireframe projection never produce NaN/Inf.
func sanitizeCamera(cam *scene3d.Camera) (scene3d.Camera, error) {
	if cam == nil {
		return scene3d.Camera{}, errors.New("no 3D camera configured")
	}
	if !isFiniteVec3(cam.Pos) {
		return scene3d.Camera{}, errors.New("active 3D camera has non-finite position")
	}
	out := *cam
	if !isFiniteQuat(out.Rot) || (out.Rot.X == 0 && out.Rot.Y == 0 && out.Rot.Z == 0 && out.Rot.W == 0) {
		out.Rot = math3d.QuatIdentity()
	} else {
		out.Rot = out.Rot.Norm()
		if !isFiniteQuat(out.Rot) {
			out.Rot = math3d.QuatIdentity()
		}
	}
	p := &out.Projection
	if !isFiniteFloat32(p.Aspect) || p.Aspect <= 0 {
		p.Aspect = 1
	}
	if p.Kind == scene3d.ProjectionOrthographic {
		if !isFiniteFloat32(p.OrthoHeight) || p.OrthoHeight <= 0 {
			p.OrthoHeight = 2
		}
		if !isFiniteFloat32(p.Near) || !isFiniteFloat32(p.Far) || (p.Near == 0 && p.Far == 0) {
			p.Near, p.Far = 0.1, 1000
		} else if p.Far <= p.Near {
			p.Far = p.Near + 1000
		}
	} else {
		if !isFiniteFloat32(p.FOVY) || p.FOVY <= 0 || p.FOVY >= math.Pi {
			p.FOVY = math3d.DegToRad(60)
		}
		if !isFiniteFloat32(p.Near) || p.Near <= 0 {
			p.Near = 0.1
		}
		if !isFiniteFloat32(p.Far) || p.Far <= p.Near {
			p.Far = p.Near + 1000
		}
	}
	return out, nil
}
