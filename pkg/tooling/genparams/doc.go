// Package genparams is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package genparams maps an MCP generator tool's advertised JSON Schema onto a canonical generation parameter vocabulary, validates a canonical request against it before any paid call, and emits the wire arguments the tool's schema names.
//
// A generator server connected through Generated Assets advertises its generation tool's parameters in `tools/list`. This package resolves each schema property onto one canonical key through a built-in alias table plus the generator entry's own `params` overrides, so a game drives every generator through the same names while each server still receives its own wire spelling. A tool whose schema is absent or empty maps to nothing, which the editor treats as the legacy private argument set.
//
// Canonical keys describe what a value means, never which provider carries it: the same `aspectRatio` means the same thing whether the server spells it `aspect_ratio` or nests it under `options`. Values are validated against the constraints the schema declares (type, enum, minimum, maximum, required) before the editor calls the tool, so an out-of-range value is refused with the canonical key and the allowed range instead of failing a paid call.
package genparams

import "slices"

// Canonical parameter keys. A key names a value's meaning across every
// generator server; the wire spelling is each tool's own.
const (
	// KeyPrompt is the text the generator renders or speaks.
	KeyPrompt = "prompt"
	// KeyNegativePrompt is text the generator avoids.
	KeyNegativePrompt = "negativePrompt"
	// KeySeed is the random seed the generator starts from.
	KeySeed = "seed"
	// KeyCount is how many candidates one request produces.
	KeyCount = "count"
	// KeyWidth is the output width in pixels.
	KeyWidth = "width"
	// KeyHeight is the output height in pixels.
	KeyHeight = "height"
	// KeyAspectRatio is the output aspect ratio as a "W:H" string (for example "16:9").
	KeyAspectRatio = "aspectRatio"
	// KeyBackground selects opaque or transparent output ("opaque", "transparent").
	KeyBackground = "background"
	// KeyReferenceImages lists the references the generator conditions on.
	KeyReferenceImages = "referenceImages"
	// KeyDuration is how long a generated sound or animation plays, in seconds.
	KeyDuration = "duration"
	// KeyLoop is whether the output loops.
	KeyLoop = "loop"
	// KeyVoice is the voice identifier a speech generator speaks with.
	KeyVoice = "voice"
	// KeyInstrumental is whether a music generator omits vocals.
	KeyInstrumental = "instrumental"
	// KeyFrameCount is how many frames an animation clip contains.
	KeyFrameCount = "frameCount"
	// KeyFaceLimit is how many faces a 3D model may carry.
	KeyFaceLimit = "faceLimit"
	// KeyRequestID is the stable idempotency key for a generation request.
	KeyRequestID = "requestId"
)

// ValueKind classifies a canonical parameter's Go value.
type ValueKind int

// The value kinds canonical parameters carry. KindList and KindInt64 cover the
// reference list and the seed; the rest map onto JSON numbers, strings and
// booleans.
const (
	KindString ValueKind = iota
	KindBool
	KindInt
	KindFloat
	KindInt64
	KindList
)

// Param is one schema property resolved onto a canonical key.
type Param struct {
	// Key is the canonical key, one of the Key* constants.
	Key string
	// WireKey is the schema property the server expects, either resolved from
	// the alias table or named by the generator entry's params override. A
	// dotted path ("size.width") targets a property nested one object deep.
	WireKey string
	// Kind is the canonical value's kind.
	Kind ValueKind
	// Enum lists the string values the schema allows, when it declares them.
	Enum []string
	// NumberEnum lists the numeric values the schema allows for an integer or number parameter, when it declares them (a duration of 5 or 10 seconds, for example).
	NumberEnum []float64
	// Min and Max bound numeric values the schema allows; nil leaves that side
	// unbounded.
	Min *float64
	Max *float64
	// Required reports whether the schema lists the property as required.
	Required bool
}

// Map is a tool's schema resolved onto canonical keys. The zero Map is the
// legacy private argument set: the editor sends its historical arguments and
// validates nothing.
type Map struct {
	params     map[string]*Param
	wireToProp map[string]string
}

// Param returns the canonical key's resolved parameter.
func (m *Map) Param(key string) (*Param, bool) {
	if m == nil {
		return nil, false
	}
	p, ok := m.params[key]
	return p, ok
}

// CanonicalKeys lists the mapped canonical keys in sorted order.
func (m *Map) CanonicalKeys() []string {
	if m == nil {
		return nil
	}
	keys := make([]string, 0, len(m.params))
	for k := range m.params {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Declares reports whether the schema declares the named property, so a caller
// may pass the tool a private argument outside the canonical vocabulary (the
// target path, the asset kind, a model name) when the schema names it.
func (m *Map) Declares(wireKey string) bool {
	if m == nil {
		return false
	}
	_, ok := m.wireToProp[wireKey]
	return ok
}
