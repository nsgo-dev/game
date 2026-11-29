package genparams

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// aliases maps a schema property's normalized name onto the canonical key it
// carries. Normalization lowercases the name and drops every character that is
// not a letter or digit, so "negative_prompt", "negativePrompt" and
// "Negative-Prompt" all resolve to KeyNegativePrompt. Ambiguous shorthand
// stays out: a property the table does not name stays unmapped unless the
// generator entry's params override names it.
var aliases = map[string]string{
	"requestid":  KeyRequestID,
	"request_id": KeyRequestID,
	// prompt
	"prompt":         KeyPrompt,
	"positiveprompt": KeyPrompt,

	// negativePrompt
	"negativeprompt": KeyNegativePrompt,
	"negprompt":      KeyNegativePrompt,

	// seed
	"seed":       KeySeed,
	"randomseed": KeySeed,

	// count
	"count":      KeyCount,
	"numimages":  KeyCount,
	"numoutputs": KeyCount,
	"numsamples": KeyCount,
	"nums":       KeyCount,
	"samples":    KeyCount,
	"batchsize":  KeyCount,
	"variations": KeyCount,
	"n":          KeyCount,

	// width / height
	"width":       KeyWidth,
	"imagewidth":  KeyWidth,
	"height":      KeyHeight,
	"imageheight": KeyHeight,

	// aspectRatio
	"aspectratio": KeyAspectRatio,
	"ratio":       KeyAspectRatio,

	// background
	"background":     KeyBackground,
	"backgroundmode": KeyBackground,
	"transparency":   KeyBackground,
	"transparent":    KeyBackground,

	// referenceImages
	"references":      KeyReferenceImages,
	"referenceimages": KeyReferenceImages,
	"referenceimage":  KeyReferenceImages,
	"imagereferences": KeyReferenceImages,
	"referenceassets": KeyReferenceImages,

	// duration
	"duration":        KeyDuration,
	"durationseconds": KeyDuration,
	"seconds":         KeyDuration,
	"length":          KeyDuration,

	// loop
	"loop":    KeyLoop,
	"looping": KeyLoop,
	"isloop":  KeyLoop,

	// voice
	"voice":   KeyVoice,
	"voiceid": KeyVoice,
	"speaker": KeyVoice,

	// instrumental
	"instrumental":   KeyInstrumental,
	"isinstrumental": KeyInstrumental,

	// frameCount
	"framecount": KeyFrameCount,
	"frames":     KeyFrameCount,

	// faceLimit
	"facelimit": KeyFaceLimit,
	"maxfaces":  KeyFaceLimit,
	"facecount": KeyFaceLimit,
}

// sizeKeys are the property names a nested size object carries width and
// height under.
var sizeKeys = map[string]string{
	"width":  KeyWidth,
	"height": KeyHeight,
}

// schemaProp is one property decoded from a tool's JSON Schema.
type schemaProp struct {
	wireKey  string
	required bool
	schema   map[string]any
}

// MapSchema resolves a generation tool's JSON Schema onto canonical keys. The
// overrides name canonical keys the built-in alias table does not cover or
// spell differently, as canonical key to wire key; a dotted wire key targets a
// property nested one object deep. The returned Map holds every property the
// schema declares (including ones left unmapped, through Declares), so the
// caller can pass a tool its private arguments.
func MapSchema(schema json.RawMessage, overrides map[string]string) (*Map, error) {
	if len(schema) == 0 {
		return &Map{}, nil
	}
	var doc struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(schema, &doc); err != nil {
		return nil, fmt.Errorf("genparams: decode tool schema: %w", err)
	}
	if len(doc.Properties) == 0 {
		return &Map{}, nil
	}
	required := make(map[string]bool, len(doc.Required))
	for _, name := range doc.Required {
		required[name] = true
	}
	props := make([]schemaProp, 0, len(doc.Properties))
	for wire, raw := range doc.Properties {
		var prop map[string]any
		if err := json.Unmarshal(raw, &prop); err != nil {
			return nil, fmt.Errorf("genparams: decode schema property %q: %w", wire, err)
		}
		props = append(props, schemaProp{wireKey: wire, required: required[wire], schema: prop})
	}
	slices.SortFunc(props, func(a, b schemaProp) int { return strings.Compare(a.wireKey, b.wireKey) })
	return buildMap(props, overrides)
}

func buildMap(props []schemaProp, overrides map[string]string) (*Map, error) {
	m := &Map{params: make(map[string]*Param), wireToProp: make(map[string]string)}
	// Overrides first: they win over the alias table and may name any
	// canonical key.
	byWire := make(map[string]schemaProp, len(props))
	for _, p := range props {
		byWire[p.wireKey] = p
	}
	claimed := make(map[string]bool) // wire keys claimed by a canonical key
	for canonical, wire := range overrides {
		if !validKey(canonical) {
			return nil, fmt.Errorf("genparams: unknown canonical key %q in params override", canonical)
		}
		// A dotted wire key targets a property nested one object deep; its
		// constraints come from the nested property's own schema.
		p, ok := byWire[wire]
		var sub map[string]any
		if !ok {
			head, _, dotted := strings.Cut(wire, ".")
			if !dotted {
				return nil, fmt.Errorf("genparams: params override maps %q to %q but the schema declares no such property", canonical, wire)
			}
			parent, ok := byWire[head]
			if !ok {
				return nil, fmt.Errorf("genparams: params override maps %q to %q but the schema declares no such property", canonical, wire)
			}
			sub = nestedProperty(parent.schema, strings.SplitN(wire, ".", 2)[1])
			if sub == nil {
				return nil, fmt.Errorf("genparams: params override maps %q to %q but the schema declares no such property", canonical, wire)
			}
			p = schemaProp{wireKey: wire, schema: sub}
			claimed[head] = true
		} else {
			claimed[wire] = true
		}
		param, err := paramFor(canonical, p)
		if err != nil {
			return nil, err
		}
		m.params[canonical] = param
	}
	// A size property ("imageSize": an object with width and height) maps two
	// canonical keys onto one nested property.
	for _, p := range props {
		if claimed[p.wireKey] {
			continue
		}
		if _, ok := sizeObjectKeys(p.schema); ok && isSizeName(p.wireKey) {
			// The nested width and height properties carry their own
			// schemas; bounds come from those, not from the object's.
			for _, key := range []string{KeyWidth, KeyHeight} {
				param := &Param{Key: key, WireKey: p.wireKey + "." + key, Kind: KindInt}
				if sub := nestedProperty(p.schema, key); sub != nil {
					param.Min = numberBound(sub, "minimum")
					param.Max = numberBound(sub, "maximum")
				}
				m.params[key] = param
				claimed[p.wireKey] = true
			}
			continue
		}
		canonical, ok := aliases[normalizeName(p.wireKey)]
		if !ok || canonical == "*" {
			continue
		}
		if _, exists := m.params[canonical]; exists {
			continue
		}
		param, err := paramFor(canonical, p)
		if err != nil {
			return nil, err
		}
		m.params[canonical] = param
		claimed[p.wireKey] = true
	}
	for _, p := range props {
		m.wireToProp[p.wireKey] = p.wireKey
	}
	return m, nil
}

// Emit builds the wire arguments for a canonical request. The values map is
// keyed by canonical key; a required parameter the map lacks, and any value
// that fails its schema constraints, is an error and nothing is emitted. The
// emitted map is fresh: nested size objects are built along dotted wire paths
// without touching the caller's maps.
func (m *Map) Emit(values map[string]any) (map[string]any, error) {
	if m == nil {
		return nil, fmt.Errorf("genparams: no schema mapping")
	}
	// Required canonical keys must be present; optional ones may be absent.
	for _, p := range m.params {
		if _, ok := values[p.Key]; !ok && p.Required {
			return nil, fmt.Errorf("genparams: %s: the tool requires this parameter", p.Key)
		}
	}
	out := make(map[string]any)
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, key := range keys {
		value := values[key]
		if value == nil {
			continue
		}
		p, ok := m.params[key]
		if !ok {
			return nil, fmt.Errorf("genparams: %s: the tool's schema does not declare this parameter", key)
		}
		wire, err := p.Validate(value)
		if err != nil {
			return nil, err
		}
		if err := emitAt(out, p.WireKey, wire); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// emitAt sets wire at the dotted path inside out, building the nested objects
// along the way and refusing a path that walks through a non-object.
func emitAt(out map[string]any, path string, wire any) error {
	parts := strings.Split(path, ".")
	cur := out
	for _, part := range parts[:len(parts)-1] {
		next, ok := cur[part].(map[string]any)
		if !ok {
			if _, exists := cur[part]; exists {
				return fmt.Errorf("genparams: wire path %q walks through a non-object", path)
			}
			next = make(map[string]any)
			cur[part] = next
		}
		cur = next
	}
	last := parts[len(parts)-1]
	if _, exists := cur[last]; exists {
		return fmt.Errorf("genparams: wire path %q is claimed twice", path)
	}
	cur[last] = wire
	return nil
}

func paramFor(canonical string, p schemaProp) (*Param, error) {
	// The schema's own declared type wins over the canonical default: a
	// server may spell background as a boolean flag or duration as an
	// integer, and the request is then validated in those terms.
	kind, ok := schemaKind(p.schema)
	if !ok {
		kind, ok = canonicalKind(canonical)
	}
	if !ok {
		return nil, fmt.Errorf("genparams: unknown canonical key %q", canonical)
	}
	param := &Param{Key: canonical, WireKey: p.wireKey, Kind: kind, Required: p.required}
	switch kind {
	case KindString:
		if enums, ok := p.schema["enum"].([]any); ok {
			for _, v := range enums {
				if s, is := v.(string); is {
					param.Enum = append(param.Enum, s)
				}
			}
		}
	case KindInt, KindInt64, KindFloat:
		param.Min = numberBound(p.schema, "minimum")
		param.Max = numberBound(p.schema, "maximum")
		if enums, ok := p.schema["enum"].([]any); ok {
			for _, v := range enums {
				if n, is := v.(float64); is {
					param.NumberEnum = append(param.NumberEnum, n)
				}
			}
		}
	}
	return param, nil
}

// schemaKind maps a schema property's declared JSON type onto a canonical
// value kind, false when the property declares no recognized type.
func schemaKind(schema map[string]any) (ValueKind, bool) {
	t, ok := schema["type"].(string)
	if !ok {
		return 0, false
	}
	switch t {
	case "string":
		return KindString, true
	case "boolean":
		return KindBool, true
	case "integer":
		return KindInt, true
	case "number":
		return KindFloat, true
	case "array":
		return KindList, true
	}
	return 0, false
}

func canonicalKind(canonical string) (ValueKind, bool) {
	switch canonical {
	case KeyPrompt, KeyNegativePrompt, KeyAspectRatio, KeyBackground, KeyVoice, KeyRequestID:
		return KindString, true
	case KeyLoop, KeyInstrumental:
		return KindBool, true
	case KeySeed:
		return KindInt64, true
	case KeyCount, KeyWidth, KeyHeight, KeyFrameCount, KeyFaceLimit:
		return KindInt, true
	case KeyDuration:
		return KindFloat, true
	case KeyReferenceImages:
		return KindList, true
	}
	return 0, false
}

func validKey(canonical string) bool {
	_, ok := canonicalKind(canonical)
	return ok
}

// ValidateOverrideKey reports whether a generator entry's params override may
// name the canonical key, so configuration is refused before a server
// connects. The wire key it points at is checked against the schema later.
func ValidateOverrideKey(canonical string) error {
	if !validKey(canonical) {
		return fmt.Errorf("genparams: unknown canonical key %q", canonical)
	}
	return nil
}

func numberBound(schema map[string]any, name string) *float64 {
	v, ok := schema[name].(float64)
	if !ok {
		return nil
	}
	return &v
}

// nestedProperty returns the schema of the named property inside an object
// schema's properties, nil when the schema is not an object declaring it.
func nestedProperty(schema map[string]any, name string) map[string]any {
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		return nil
	}
	sub, _ := props[name].(map[string]any)
	return sub
}

// sizeObjectKeys reports whether the schema property is an object whose own
// properties carry a width and a height, and the canonical keys they map to.
func sizeObjectKeys(schema map[string]any) (map[string]string, bool) {
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		return nil, false
	}
	keys := make(map[string]string, 2)
	for name, raw := range props {
		sub, is := raw.(map[string]any)
		if !is {
			continue
		}
		canon, is := sizeKeys[normalizeName(name)]
		if !is {
			continue
		}
		if t, is := sub["type"].(string); is && (t == "number" || t == "integer") {
			keys[name] = canon
		}
	}
	if _, w := keys["width"]; !w {
		return nil, false
	}
	if _, h := keys["height"]; !h {
		return nil, false
	}
	return keys, true
}

func isSizeName(wireKey string) bool {
	switch normalizeName(wireKey) {
	case "size", "imagesize", "resolution":
		return true
	}
	return false
}

func mustMarshal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// normalizeName lowercases s and drops every character that is not a letter or
// a digit, so snake_case, camelCase and kebab-case spellings of one name
// collide onto the same string.
func normalizeName(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// Validate checks a canonical request value against the parameter's schema
// constraints and returns the wire value to send. It reports the canonical key
// and the constraint in every error, and never mentions the wire key: the
// caller chose the value in canonical terms.
func (p *Param) Validate(value any) (any, error) {
	switch p.Kind {
	case KindString:
		s, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("genparams: %s: want a string", p.Key)
		}
		if len(p.Enum) > 0 && !slices.Contains(p.Enum, s) {
			return nil, fmt.Errorf("genparams: %s: %q is not one of %s", p.Key, s, strings.Join(p.Enum, ", "))
		}
		return s, nil
	case KindBool:
		b, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("genparams: %s: want true or false", p.Key)
		}
		return b, nil
	case KindInt, KindInt64:
		n, err := toFloat(value)
		if err != nil {
			return nil, fmt.Errorf("genparams: %s: want a whole number", p.Key)
		}
		if n != float64(int64(n)) {
			return nil, fmt.Errorf("genparams: %s: %v is not a whole number", p.Key, n)
		}
		if err := p.checkRange(n); err != nil {
			return nil, err
		}
		if p.Kind == KindInt64 {
			return int64(n), nil
		}
		return int(n), nil
	case KindFloat:
		n, err := toFloat(value)
		if err != nil {
			return nil, fmt.Errorf("genparams: %s: want a number", p.Key)
		}
		if err := p.checkRange(n); err != nil {
			return nil, err
		}
		return n, nil
	case KindList:
		list, ok := value.([]string)
		if !ok {
			return nil, fmt.Errorf("genparams: %s: want a list of references", p.Key)
		}
		return list, nil
	}
	return value, nil
}

func (p *Param) checkRange(n float64) error {
	if len(p.NumberEnum) > 0 && !slices.Contains(p.NumberEnum, n) {
		allowed := make([]string, len(p.NumberEnum))
		for i, v := range p.NumberEnum {
			allowed[i] = trimFloat(v)
		}
		return fmt.Errorf("genparams: %s: %v is not one of %s", p.Key, trimFloat(n), strings.Join(allowed, ", "))
	}
	if p.Min != nil && n < *p.Min {
		return fmt.Errorf("genparams: %s: %v is below the minimum %v", p.Key, n, trimFloat(*p.Min))
	}
	if p.Max != nil && n > *p.Max {
		return fmt.Errorf("genparams: %s: %v is above the maximum %v", p.Key, n, trimFloat(*p.Max))
	}
	return nil
}

func toFloat(value any) (float64, error) {
	switch v := value.(type) {
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	}
	return 0, fmt.Errorf("genparams: unsupported number type %T", value)
}

func trimFloat(f float64) string {
	if f == float64(int64(f)) {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}
