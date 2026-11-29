package resource

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo/core"
)

// ShaderParams holds typed values passed to a custom material shader. Maps are keyed by the shader uniform name.
type ShaderParams struct {
	Scalars  map[string]float32    `yaml:"float,omitempty"`
	Vec2     map[string][2]float32 `yaml:"vec2,omitempty"`
	Vec3     map[string][3]float32 `yaml:"vec3,omitempty"`
	Vec4     map[string][4]float32 `yaml:"vec4,omitempty"`
	Colors   map[string]string     `yaml:"color,omitempty"`
	Textures map[string]string     `yaml:"texture,omitempty"`
}

// TextureMap names an optional image map and its scalar control.
type TextureMap struct {
	Texture  string   `yaml:"texture"`
	Scale    *float32 `yaml:"scale,omitempty"`
	Strength *float32 `yaml:"strength,omitempty"`
}

// AlphaSettings controls alpha interpretation for a 3D material.
type AlphaSettings struct {
	Mode   string   `yaml:"mode,omitempty"`
	Cutoff *float32 `yaml:"cutoff,omitempty"`
}

// DepthSettings controls depth testing and writes.
type DepthSettings struct {
	Write string `yaml:"write,omitempty"`
	Test  *bool  `yaml:"test,omitempty"`
}

// UVSettings controls texture coordinate scale, offset and triplanar sampling.
type UVSettings struct {
	Scale     [2]float32 `yaml:"scale,omitempty"`
	Offset    [2]float32 `yaml:"offset,omitempty"`
	Triplanar bool       `yaml:"triplanar,omitempty"`
}

// IsZero reports whether u sets nothing, so a material without UV settings writes no uv block. yaml.v3's omitempty never omits arrays such as Scale and Offset by itself.
func (u UVSettings) IsZero() bool { return u == UVSettings{} }

// ToonSettings contains the optional toon shading controls.
type ToonSettings struct {
	Bands float32 `yaml:"bands,omitempty"`
	Rim   float32 `yaml:"rim,omitempty"`
}

// Material describes how a surface draws: its color and texture, how opaque it is and how it blends with what is beneath. 2D sprites use Opacity and Blend; 3D renderers also read the PBR fields.
type Material struct {
	Header `yaml:",inline"`
	// Name is an optional human-readable name.
	Name string `yaml:"name,omitempty"`
	// BaseColor is a CSS color parsed with core.ParseColor; empty is opaque white.
	BaseColor string `yaml:"baseColor,omitempty"`
	// Texture is an optional slash-separated path to the surface's image, relative to the project root.
	Texture string `yaml:"texture,omitempty"`
	// Opacity multiplies the alpha of everything drawn with the material, from 0 to 1; nil is 1.
	Opacity *float32 `yaml:"opacity,omitempty"`
	// Blend is how the surface mixes with what is beneath (see BlendModes); empty is "sourceOver".
	Blend string `yaml:"blend,omitempty"`
	// Metallic is the PBR metalness from 0 to 1.
	Metallic float32 `yaml:"metallic,omitempty"`
	// Roughness is the PBR roughness from 0 to 1; nil is 1.
	Roughness *float32 `yaml:"roughness,omitempty"`
	// Emissive is an optional CSS color the surface gives off; empty is none.
	Emissive string `yaml:"emissive,omitempty"`
	// DoubleSided draws a 3D surface's back faces too.
	DoubleSided bool `yaml:"doubleSided,omitempty"`
	// Unlit draws a 3D surface in its base color without lighting.
	Unlit bool `yaml:"unlit,omitempty"`
	// Shader names a custom WGSL or Kage shader resource.
	Shader string `yaml:"shader,omitempty"`
	// Params contains typed values for Shader uniforms.
	Params ShaderParams `yaml:"params,omitempty"`
	// NormalMap is an optional tangent-space normal map.
	NormalMap *TextureMap `yaml:"normalMap,omitempty"`
	// ORMMap is an optional occlusion-roughness-metallic map.
	ORMMap string `yaml:"ormMap,omitempty"`
	// MetallicMap and RoughnessMap are optional separate scalar maps.
	MetallicMap  string `yaml:"metallicMap,omitempty"`
	RoughnessMap string `yaml:"roughnessMap,omitempty"`
	// EmissiveMap is an optional emission map and strength.
	EmissiveMap *TextureMap `yaml:"emissiveMap,omitempty"`
	// Alpha selects opaque, cutout, hash or blend alpha handling.
	Alpha AlphaSettings `yaml:"alpha,omitempty"`
	// Cull selects back, front or no face culling.
	Cull string `yaml:"cull,omitempty"`
	// Depth controls depth writes and testing.
	Depth DepthSettings `yaml:"depth,omitempty"`
	// UV controls scale, offset and triplanar projection.
	UV UVSettings `yaml:"uv,omitempty"`
	// Filter and Repeat control texture sampling.
	Filter string `yaml:"filter,omitempty"`
	Repeat *bool  `yaml:"repeat,omitempty"`
	// VertexColors multiplies vertex colors into the base color.
	VertexColors bool `yaml:"vertexColors,omitempty"`
	// Shading selects pbr, unlit or toon shading.
	Shading string       `yaml:"shading,omitempty"`
	Toon    ToonSettings `yaml:"toon,omitempty"`
}

var blendModes = map[string]core.CompositeOp{
	"sourceOver":      core.CompositeSourceOver,
	"sourceIn":        core.CompositeSourceIn,
	"sourceOut":       core.CompositeSourceOut,
	"sourceAtop":      core.CompositeSourceAtop,
	"destinationOver": core.CompositeDestinationOver,
	"destinationIn":   core.CompositeDestinationIn,
	"destinationOut":  core.CompositeDestinationOut,
	"destinationAtop": core.CompositeDestinationAtop,
	"lighter":         core.CompositeLighter,
	"copy":            core.CompositeCopy,
	"xor":             core.CompositeXor,
	"multiply":        core.CompositeMultiply,
	"screen":          core.CompositeScreen,
	"overlay":         core.CompositeOverlay,
	"darken":          core.CompositeDarken,
	"lighten":         core.CompositeLighten,
	"colorDodge":      core.CompositeColorDodge,
	"colorBurn":       core.CompositeColorBurn,
	"hardLight":       core.CompositeHardLight,
	"softLight":       core.CompositeSoftLight,
	"difference":      core.CompositeDifference,
	"exclusion":       core.CompositeExclusion,
	"hue":             core.CompositeHue,
	"saturation":      core.CompositeSaturation,
	"color":           core.CompositeColor,
	"luminosity":      core.CompositeLuminosity,
}

// BlendModes returns the names Material.Blend accepts, sorted: the canvas composite operations in camel case, such as "sourceOver", "multiply" and "lighter".
func BlendModes() []string {
	names := make([]string, 0, len(blendModes))
	for name := range blendModes {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Kind returns KindMaterial.
func (m *Material) Kind() Kind { return KindMaterial }

// Validate checks the header, colors, ranges and blend mode.
func (m *Material) Validate() error {
	if m == nil {
		return loaderr.Errorf("", "pass a non-nil *resource.Material to Validate", "resource: nil material")
	}
	if err := m.Header.validate(KindMaterial); err != nil {
		return err
	}
	if m.Shader != "" {
		if !fs.ValidPath(m.Shader) || m.Shader == "." || filepath.Ext(m.Shader) != ".wgsl" && filepath.Ext(m.Shader) != ".kage" {
			return loaderr.Errorf("shader", "set shader to a project-relative .wgsl or .kage path", "resource: material shader %q is invalid", m.Shader)
		}
		if m.Texture != "" || m.Unlit || m.Metallic != 0 || m.Roughness != nil {
			return loaderr.Errorf("shader", "remove PBR fields when shader is set", "resource: material shader cannot be combined with built-in PBR fields")
		}
	}
	if m.BaseColor != "" {
		if _, err := core.ParseColor(m.BaseColor); err != nil {
			return loaderr.Errorf("baseColor", "set baseColor to a valid CSS color such as #ffffff or rgba(255, 255, 255, 1)", "resource: material baseColor %q: %w", m.BaseColor, err)
		}
	}
	if m.Emissive != "" {
		if _, err := core.ParseColor(m.Emissive); err != nil {
			return loaderr.Errorf("emissive", "set emissive to a valid CSS color such as #ff4400", "resource: material emissive %q: %w", m.Emissive, err)
		}
	}
	if m.Texture != "" && (!fs.ValidPath(m.Texture) || m.Texture == ".") {
		return loaderr.Errorf("texture", "set texture to a slash-separated path relative to the project root", "resource: material texture %q must be a slash-separated path relative to the project root", m.Texture)
	}
	if m.Opacity != nil {
		if err := checkUnit("opacity", "material opacity", *m.Opacity); err != nil {
			return err
		}
	}
	if m.Blend != "" {
		if _, ok := blendModes[m.Blend]; !ok {
			return loaderr.Errorf("blend", "set blend to a known blend mode such as sourceOver, multiply, screen, or lighter", "resource: material blend %q is not one of %v", m.Blend, BlendModes())
		}
	}
	if err := checkUnit("metallic", "material metallic", m.Metallic); err != nil {
		return err
	}
	if m.Roughness != nil {
		if err := checkUnit("roughness", "material roughness", *m.Roughness); err != nil {
			return err
		}
	}
	for name, path := range m.Params.Textures {
		if strings.TrimSpace(name) == "" || !fs.ValidPath(path) || path == "." {
			return loaderr.Errorf("params.texture", "set each texture parameter to a project-relative path", "resource: material shader texture parameter %q has invalid path %q", name, path)
		}
	}
	for name, c := range m.Params.Colors {
		if _, err := core.ParseColor(c); err != nil {
			return loaderr.Errorf("params.color."+name, "set a valid CSS color", "resource: material shader color parameter %q: %w", name, err)
		}
	}
	for field, path := range map[string]string{"ormMap": m.ORMMap, "metallicMap": m.MetallicMap, "roughnessMap": m.RoughnessMap} {
		if path != "" && (!fs.ValidPath(path) || path == ".") {
			return loaderr.Errorf(field, "set a slash-separated texture path relative to the project root", "resource: material %s %q must be a slash-separated path", field, path)
		}
	}
	if m.NormalMap != nil {
		if err := validateTextureMap("normalMap", m.NormalMap); err != nil {
			return err
		}
	}
	if m.EmissiveMap != nil {
		if err := validateTextureMap("emissiveMap", m.EmissiveMap); err != nil {
			return err
		}
	}
	if m.Alpha.Mode != "" && !contains([]string{"opaque", "cutout", "hash", "blend"}, m.Alpha.Mode) {
		return loaderr.Errorf("alpha.mode", "set alpha mode to opaque, cutout, hash or blend", "resource: material alpha mode %q is unknown", m.Alpha.Mode)
	}
	if m.Alpha.Cutoff != nil {
		if err := checkUnit("alpha.cutoff", "material alpha cutoff", *m.Alpha.Cutoff); err != nil {
			return err
		}
	}
	if m.Cull != "" && !contains([]string{"back", "front", "none"}, m.Cull) {
		return loaderr.Errorf("cull", "set cull to back, front or none", "resource: material cull %q is unknown", m.Cull)
	}
	if m.Depth.Write != "" && !contains([]string{"auto", "on", "off"}, m.Depth.Write) {
		return loaderr.Errorf("depth.write", "set depth.write to auto, on or off", "resource: material depth write %q is unknown", m.Depth.Write)
	}
	if m.Filter != "" && !contains([]string{"nearest", "linear", "nearestMipmap", "linearMipmap"}, m.Filter) {
		return loaderr.Errorf("filter", "set filter to nearest, linear, nearestMipmap or linearMipmap", "resource: material filter %q is unknown", m.Filter)
	}
	if m.Shading != "" && !contains([]string{"pbr", "unlit", "toon"}, m.Shading) {
		return loaderr.Errorf("shading", "set shading to pbr, unlit or toon", "resource: material shading %q is unknown", m.Shading)
	}
	if m.Toon.Bands < 0 || m.Toon.Rim < 0 || m.Toon.Rim > 1 {
		return fmt.Errorf("resource: material toon controls are out of range")
	}
	return nil
}

// Color returns the parsed base color, opaque white when BaseColor is empty or invalid.
func (m *Material) Color() core.Color {
	if m == nil || m.BaseColor == "" {
		return core.RGB(0xffffff)
	}
	c, err := core.ParseColor(m.BaseColor)
	if err != nil {
		return core.RGB(0xffffff)
	}
	return c
}

// EmissiveColor returns the parsed emissive color and whether the material has one.
func (m *Material) EmissiveColor() (core.Color, bool) {
	if m == nil || m.Emissive == "" {
		return 0, false
	}
	c, err := core.ParseColor(m.Emissive)
	if err != nil {
		return 0, false
	}
	return c, true
}

// EffectiveOpacity returns Opacity, 1 when it is nil.
func (m *Material) EffectiveOpacity() float32 {
	if m == nil || m.Opacity == nil {
		return 1
	}
	return *m.Opacity
}

// EffectiveRoughness returns Roughness, 1 when it is nil.
func (m *Material) EffectiveRoughness() float32 {
	if m == nil || m.Roughness == nil {
		return 1
	}
	return *m.Roughness
}

// BlendOp returns the composite operation Blend names, core.CompositeSourceOver when it is empty or unknown.
func (m *Material) BlendOp() core.CompositeOp {
	if m == nil {
		return core.CompositeSourceOver
	}
	if op, ok := blendModes[m.Blend]; ok {
		return op
	}
	return core.CompositeSourceOver
}

func contains(values []string, value string) bool { return slices.Contains(values, value) }

func validateTextureMap(field string, m *TextureMap) error {
	if m.Texture == "" || !fs.ValidPath(m.Texture) || m.Texture == "." {
		return loaderr.Errorf(field+".texture", "set a slash-separated texture path relative to the project root", "resource: material %s texture %q is invalid", field, m.Texture)
	}
	if m.Scale != nil && *m.Scale < 0 {
		return fmt.Errorf("resource: material %s scale must be non-negative", field)
	}
	if m.Strength != nil && *m.Strength < 0 {
		return fmt.Errorf("resource: material %s strength must be non-negative", field)
	}
	return nil
}
