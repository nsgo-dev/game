package text

import "github.com/nsgo-dev/nsgo/core"

// TextEffects describes style effects shared by bitmap, platform and rich text paths.
// Rendering backends may support a subset of effects while preserving this value: today only SDF drawing renders one, the outline (SDFOptions.Effects.Outline and OutlineColor, used when SDFOptions.Outline is 0); Options, PlatformStyle and the other fields are carried for backends that do not draw them yet.
type TextEffects struct {
	// Outline is the width of an outline around each glyph, in ems; 0 draws none.
	Outline float32
	// OutlineColor is the outline's color; 0 draws no outline.
	OutlineColor core.Color
	// Shadow is the offset of a drop shadow from the text, in points.
	Shadow core.Point
	// ShadowColor is the drop shadow's color; 0 draws no shadow.
	ShadowColor core.Color
	// ShadowBlur is the drop shadow's blur radius, in points.
	ShadowBlur float32
	// Underline draws a line under the text.
	Underline bool
	// Strike draws a line through the text.
	Strike bool
}
