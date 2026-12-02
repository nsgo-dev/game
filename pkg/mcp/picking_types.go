package mcp

// Vec3 is a 3D coordinate or vector in JSON tool arguments and results.
type Vec3 struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
	Z float32 `json:"z"`
}

// Tool names for viewport entity picking and detached debug camera override.
const (
	// ToolEntityAt maps a window/viewport point into the running game and returns hit entities topmost first.
	ToolEntityAt = "game_entity_at"
	// ToolCameraOverride enables, updates, or disables a detached debug camera override for 2D or 3D rendering without mutating game state.
	ToolCameraOverride = "game_camera_override"
)

// PickHit identifies an entity selected at a running-game viewport point.
type PickHit struct {
	Ref       string   `json:"ref,omitempty"`
	ObjectRef string   `json:"object_ref,omitempty"`
	Layer     string   `json:"layer,omitempty"`
	Distance  float32  `json:"distance"`
	Name      string   `json:"name,omitempty"`
	Kind      string   `json:"kind,omitempty"`
	Space     string   `json:"space,omitempty"`
	PointX    *float32 `json:"point_x,omitempty"`
	PointY    *float32 `json:"point_y,omitempty"`
	PointZ    *float32 `json:"point_z,omitempty"`
}

// PickPointFunc resolves a viewport point to ordered hits, topmost first.
type PickPointFunc func(x, y float32, all bool) []PickHit

// SortPickHits orders hits by nearest distance while preserving stable order for ties.
func SortPickHits(hits []PickHit) {
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].Distance < hits[j-1].Distance; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
}

// EntityAtResult is the JSON result of game_entity_at.
type EntityAtResult struct {
	Space      string    `json:"space"`
	ViewX      float32   `json:"view_x"`
	ViewY      float32   `json:"view_y"`
	GameX      float32   `json:"game_x"`
	GameY      float32   `json:"game_y"`
	WorldX     *float32  `json:"world_x,omitempty"`
	WorldY     *float32  `json:"world_y,omitempty"`
	InViewport bool      `json:"in_viewport"`
	Hit        *PickHit  `json:"hit,omitempty"`
	Hits       []PickHit `json:"hits"`
}

// CameraOverrideResult is the JSON result of game_camera_override.
type CameraOverrideResult struct {
	Enabled  bool     `json:"enabled"`
	Mode     string   `json:"mode,omitempty"`
	X        *float32 `json:"x,omitempty"`
	Y        *float32 `json:"y,omitempty"`
	Zoom     *float32 `json:"zoom,omitempty"`
	Rotation *float32 `json:"rotation,omitempty"`
	Width    *float32 `json:"width,omitempty"`
	Height   *float32 `json:"height,omitempty"`
	Position *Vec3    `json:"position,omitempty"`
	Yaw      *float32 `json:"yaw,omitempty"`
	Pitch    *float32 `json:"pitch,omitempty"`
	FOV      *float32 `json:"fov,omitempty"`
}
