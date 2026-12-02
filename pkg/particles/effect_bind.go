package particles

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo/core"
	"go.yaml.in/yaml/v3"
)

// EffectBinding writes an effect parameter into one field of an emitter, with an optional scale.
type EffectBinding struct {
	// Field is the field's path within the emitter's inline config, such as "rate" or "sizeCurve[1].value"; for the emitter's placement it is "offsetX", "offsetY" or "offsetZ".
	Field string
	// Param is the declared parameter that drives the field.
	Param string
	// Scale multiplies the parameter before it is written; 1 leaves it as it is. It applies to float and int fields; color fields take no scale.
	Scale float64
	// Kind is the field's type: EffectParamFloat, EffectParamInt or EffectParamColor; the parameter must have the same type.
	Kind EffectParamType
}

// bindSpec describes the fields of one mapping in an inline emitter config that may be bound to a parameter.
type bindSpec struct {
	// kind is the field's parameter type when this spec is a bindable scalar field, empty otherwise.
	kind EffectParamType
	// fields are the mapping's bindable scalar fields and composite children.
	fields map[string]*bindSpec
	// items describes each element of a sequence field such as bursts or a curve.
	items *bindSpec
}

func bindScalar(kind EffectParamType) *bindSpec { return &bindSpec{kind: kind} }

func bindGroup(children map[string]*bindSpec) *bindSpec { return &bindSpec{fields: children} }

func bindList(item *bindSpec) *bindSpec { return &bindSpec{items: item} }

// scalarSpec returns a spec whose fields are all scalar fields of kind.
func scalarSpec(kind EffectParamType, names ...string) *bindSpec {
	s := &bindSpec{fields: make(map[string]*bindSpec, len(names))}
	for _, name := range names {
		s.fields[name] = bindScalar(kind)
	}
	return s
}

func addScalars(s *bindSpec, kind EffectParamType, names ...string) {
	for _, name := range names {
		s.fields[name] = bindScalar(kind)
	}
}

var (
	// floatCurveBindSpec binds t and value of a float curve stop.
	floatCurveBindSpec = bindList(scalarSpec(EffectParamFloat, "t", "value"))
	// colorCurveBindSpec binds t (float) and color of a color curve stop.
	colorCurveBindSpec = bindList(bindGroup(map[string]*bindSpec{
		"t":     bindScalar(EffectParamFloat),
		"color": bindScalar(EffectParamColor),
	}))
	// configBindSpec is the 2D inline emitter config's bindable fields.
	configBindSpec = buildConfigBindSpec()
	// config3DBindSpec is the 3D inline emitter config's bindable fields.
	config3DBindSpec = buildConfig3DBindSpec()
)

func buildConfigBindSpec() *bindSpec {
	root := scalarSpec(EffectParamFloat,
		"x", "y", "rotation", "rate",
		"speedMin", "speedMax", "angleMin", "angleMax",
		"gravityX", "gravityY", "dampingMin", "dampingMax",
		"radialAccelMin", "radialAccelMax", "tangentialAccelMin", "tangentialAccelMax",
		"initialRotationMin", "initialRotationMax", "rotationSpeedMin", "rotationSpeedMax",
	)
	addScalars(root, EffectParamInt, "maxParticles", "z")
	sub := scalarSpec(EffectParamInt, "burstCount")
	addScalars(sub, EffectParamFloat, "inheritVelocity")
	sub.fields["config"] = root
	trail := scalarSpec(EffectParamFloat, "lifetime", "minDistance", "width")
	addScalars(trail, EffectParamInt, "maxPoints")
	trail.fields["color"] = bindScalar(EffectParamColor)
	trail.fields["widthCurve"] = floatCurveBindSpec
	trail.fields["colorGradient"] = colorCurveBindSpec
	burst := scalarSpec(EffectParamInt, "count", "cycles")
	collision := scalarSpec(EffectParamFloat, "bounce", "friction", "radius")
	root.fields["shape"] = scalarSpec(EffectParamFloat, "radius", "width", "height")
	root.fields["bursts"] = bindList(burst)
	root.fields["collision"] = collision
	root.fields["trail"] = trail
	root.fields["sizeCurve"] = floatCurveBindSpec
	root.fields["alphaCurve"] = floatCurveBindSpec
	root.fields["rotationCurve"] = floatCurveBindSpec
	root.fields["colorCurve"] = colorCurveBindSpec
	root.fields["subEmitters"] = bindList(sub)
	return root
}

func buildConfig3DBindSpec() *bindSpec {
	root := scalarSpec(EffectParamFloat,
		"rate", "speedMin", "speedMax", "spread", "drag", "stretchFactor",
		"sizeMin", "sizeMax", "initialRotationMin", "initialRotationMax",
		"rotationSpeedMin", "rotationSpeedMax",
	)
	addScalars(root, EffectParamInt, "maxParticles", "fallbackMaxParticles")
	root.fields["color"] = bindScalar(EffectParamColor)
	vec3 := scalarSpec(EffectParamFloat, "x", "y", "z")
	root.fields["position"] = vec3
	root.fields["direction"] = vec3
	root.fields["up"] = vec3
	root.fields["axis"] = vec3
	root.fields["gravity"] = vec3
	root.fields["rotation"] = scalarSpec(EffectParamFloat, "x", "y", "z", "w")
	root.fields["shape"] = scalarSpec(EffectParamFloat, "radius", "angle", "width", "height", "depth")
	root.fields["sizeCurve"] = floatCurveBindSpec
	root.fields["alphaCurve"] = floatCurveBindSpec
	root.fields["rotationCurve"] = floatCurveBindSpec
	root.fields["colorCurve"] = colorCurveBindSpec
	return root
}

// substituteEffectBindings replaces every {param: ...} value in the effect's emitter mappings with the parameter's default and records the binding, so the emitter document types decode the resolved file. It reports the bindings of the 2D and 3D emitters by index.
func substituteEffectBindings(root *yaml.Node, params map[string]EffectParam) (twoD, threeD [][]EffectBinding, err error) {
	doc := root
	if doc.Kind == yaml.DocumentNode {
		if len(doc.Content) == 0 {
			return nil, nil, nil
		}
		doc = doc.Content[0]
	}
	if doc.Kind != yaml.MappingNode {
		return nil, nil, nil
	}
	for i := 0; i+1 < len(doc.Content); i += 2 {
		switch doc.Content[i].Value {
		case "emitters":
			twoD, err = substituteEmitterList(doc.Content[i+1], configBindSpec, params, "", "emitters")
		case "emitters3d":
			threeD, err = substituteEmitterList(doc.Content[i+1], config3DBindSpec, params, "3d", "emitters3d")
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return twoD, threeD, nil
}

// substituteEmitterList rewrites the bindings of one emitters sequence. offsets is "3d" for 3D emitters, whose placements also bind offsetZ; listKey names the sequence for error fields.
func substituteEmitterList(list *yaml.Node, spec *bindSpec, params map[string]EffectParam, offsets, listKey string) ([][]EffectBinding, error) {
	if list.Kind != yaml.SequenceNode {
		return nil, nil
	}
	out := make([][]EffectBinding, len(list.Content))
	for i, em := range list.Content {
		if em.Kind != yaml.MappingNode {
			continue
		}
		var bindings []EffectBinding
		var err error
		bindings, err = substituteEmitterMapping(em, spec, params, offsets, listKey+"["+strconv.Itoa(i)+"]")
		if err != nil {
			return nil, err
		}
		out[i] = bindings
	}
	return out, nil
}

func substituteEmitterMapping(em *yaml.Node, spec *bindSpec, params map[string]EffectParam, offsets, at string) ([]EffectBinding, error) {
	var bindings []EffectBinding
	for i := 0; i+1 < len(em.Content); i += 2 {
		key, val := em.Content[i].Value, em.Content[i+1]
		switch {
		case key == "config" && val.Kind == yaml.MappingNode:
			b, err := substituteMapping(val, spec, params, "", at+".config")
			if err != nil {
				return nil, err
			}
			bindings = append(bindings, b...)
		case isOffsetKey(key, offsets) && val.Kind == yaml.MappingNode:
			b, err := bindingFromNode(val, params, key, EffectParamFloat, at+"."+key)
			if err != nil {
				return nil, err
			}
			def, err := bindingDefaultNode(b.Param, params, EffectParamFloat, val)
			if err != nil {
				return nil, err
			}
			*val = *def
			bindings = append(bindings, b)
		}
	}
	return bindings, nil
}

func isOffsetKey(key, offsets string) bool {
	switch key {
	case "offsetX", "offsetY":
		return true
	case "offsetZ":
		return offsets == "3d"
	}
	return false
}

// substituteMapping rewrites the bindings under one mapping whose spec is s and returns the bindings it recorded. field is the binding path assembled so far, and at is the mapping's path for error fields.
func substituteMapping(m *yaml.Node, s *bindSpec, params map[string]EffectParam, field, at string) ([]EffectBinding, error) {
	var out []EffectBinding
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i].Value, m.Content[i+1]
		fs, ok := s.fields[key]
		if !ok {
			continue
		}
		childAt := at + "." + key
		childField := key
		if field != "" {
			childField = field + "." + key
		}
		if fs.kind != "" {
			if val.Kind != yaml.MappingNode {
				continue
			}
			b, err := bindingFromNode(val, params, childField, fs.kind, childAt)
			if err != nil {
				return nil, err
			}
			def, err := bindingDefaultNode(b.Param, params, fs.kind, val)
			if err != nil {
				return nil, err
			}
			*val = *def
			out = append(out, b)
			continue
		}
		switch {
		case fs.items != nil && val.Kind == yaml.SequenceNode:
			for j, item := range val.Content {
				if item.Kind != yaml.MappingNode {
					continue
				}
				itemField := childField + "[" + strconv.Itoa(j) + "]"
				itemAt := childAt + "[" + strconv.Itoa(j) + "]"
				b, err := substituteMapping(item, fs.items, params, itemField, itemAt)
				if err != nil {
					return nil, err
				}
				out = append(out, b...)
			}
		case fs.items == nil && val.Kind == yaml.MappingNode:
			b, err := substituteMapping(val, fs, params, childField, childAt)
			if err != nil {
				return nil, err
			}
			out = append(out, b...)
		}
	}
	return out, nil
}

// bindingFromNode reads one {param: name, scale: k} mapping bound to a field of kind, at the field path at.
func bindingFromNode(n *yaml.Node, params map[string]EffectParam, field string, kind EffectParamType, at string) (EffectBinding, error) {
	b := EffectBinding{Field: field, Kind: kind, Scale: 1}
	var haveParam, haveScale bool
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i].Value, n.Content[i+1]
		switch key {
		case "param":
			if haveParam {
				return EffectBinding{}, nodeError(val, "write param once", "particles: duplicate param in a binding")
			}
			haveParam = true
			if val.Kind != yaml.ScalarNode || val.Tag == "!!null" || val.Value == "" {
				return EffectBinding{}, nodeError(val, "write a declared parameter's name, such as {param: speed}", "particles: a binding's param must be a parameter name")
			}
			b.Param = val.Value
		case "scale":
			if haveScale {
				return EffectBinding{}, nodeError(val, "write scale once", "particles: duplicate scale in a binding")
			}
			haveScale = true
			if kind == EffectParamColor {
				return EffectBinding{}, nodeError(val, "a color binding takes no scale; remove it", "particles: color fields cannot be scaled")
			}
			if err := val.Decode(&b.Scale); err != nil || math.IsNaN(b.Scale) || math.IsInf(b.Scale, 0) {
				return EffectBinding{}, nodeError(val, "write a finite number such as 0.5", "particles: a binding's scale must be a finite number")
			}
		default:
			return EffectBinding{}, nodeError(val, "write {param: name} or {param: name, scale: k}", "particles: unknown binding key %q", key)
		}
	}
	if !haveParam {
		return EffectBinding{}, nodeError(n, "write {param: name} or {param: name, scale: k}", "particles: a binding needs a param")
	}
	p, ok := params[b.Param]
	if !ok {
		return EffectBinding{}, &loaderr.Error{Field: at, Problem: fmt.Sprintf("particles: unknown param %q", b.Param), Fix: fmt.Sprintf("declare %q under params or bind another name", b.Param)}
	}
	if p.Type != kind {
		return EffectBinding{}, &loaderr.Error{Field: at, Problem: fmt.Sprintf("particles: param %q is %s and cannot drive a %s field", b.Param, p.Type, kind), Fix: fmt.Sprintf("bind %q to a %s field or declare it as %s", b.Param, p.Type, kind)}
	}
	return b, nil
}

func cutIndex(part string) (name string, index int, ok bool) {
	if !strings.HasSuffix(part, "]") {
		return part, 0, false
	}
	open := strings.IndexByte(part, '[')
	if open < 0 {
		return part, 0, false
	}
	n, err := strconv.Atoi(part[open+1 : len(part)-1])
	if err != nil {
		return part, 0, false
	}
	return part[:open], n, true
}

// bindingDefaultNode returns the scalar node that replaces a binding with the parameter's default, of the field's kind.
func bindingDefaultNode(name string, params map[string]EffectParam, kind EffectParamType, at *yaml.Node) (*yaml.Node, error) {
	p := params[name]
	switch kind {
	case EffectParamFloat:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: formatFloat(p.Float), Line: at.Line, Column: at.Column}, nil
	case EffectParamInt:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(p.Int), Line: at.Line, Column: at.Column}, nil
	default:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.DoubleQuotedStyle, Value: docColor(p.Color).hex(), Line: at.Line, Column: at.Column}, nil
	}
}

func formatFloat(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// bindingNode returns the flow mapping a binding is written as: {param: name} or {param: name, scale: k}.
func bindingNode(b EffectBinding) *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	n.Content = append(n.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "param"},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: b.Param},
	)
	if b.Scale != 1 {
		scale := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: formatFloat(b.Scale)}
		if b.Scale == math.Trunc(b.Scale) && math.Abs(b.Scale) < 1e15 {
			scale.Tag = "!!int"
			scale.Value = strconv.FormatInt(int64(b.Scale), 10)
		}
		n.Content = append(n.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "scale"},
			scale,
		)
	}
	return n
}

// replaceNodeValue sets the value at path in the document tree to repl, creating no keys: the marshalled document must already carry the field.
func replaceNodeValue(n *yaml.Node, path []any, repl *yaml.Node) error {
	if n.Kind == yaml.DocumentNode {
		if len(n.Content) == 0 {
			return fmt.Errorf("particles: effect document is empty")
		}
		return replaceNodeValue(n.Content[0], path, repl)
	}
	if len(path) == 0 {
		return fmt.Errorf("particles: effect binding path is empty")
	}
	switch step := path[0].(type) {
	case string:
		if n.Kind != yaml.MappingNode {
			return fmt.Errorf("particles: effect binding path %v reaches a non-mapping", path)
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == step {
				if len(path) == 1 {
					n.Content[i+1] = repl
					return nil
				}
				return replaceNodeValue(n.Content[i+1], path[1:], repl)
			}
		}
	case int:
		if n.Kind != yaml.SequenceNode || step < 0 || step >= len(n.Content) {
			return fmt.Errorf("particles: effect binding path %v reaches a missing sequence item", path)
		}
		if len(path) == 1 {
			n.Content[step] = repl
			return nil
		}
		return replaceNodeValue(n.Content[step], path[1:], repl)
	}
	return fmt.Errorf("particles: effect binding path %v names no field", path)
}

// isOffsetField reports whether a binding drives an emitter's placement rather than an inline config field.
func isOffsetField(field string) bool {
	return field == "offsetX" || field == "offsetY" || field == "offsetZ"
}

type fieldPathPart struct {
	name     string
	index    int
	hasIndex bool
}

func parseFieldPath(field string) ([]fieldPathPart, error) {
	parts := strings.Split(field, ".")
	if field == "" || len(parts) == 0 {
		return nil, fmt.Errorf("particles: empty binding field")
	}
	out := make([]fieldPathPart, len(parts))
	for i, part := range parts {
		name, index, ok := cutIndex(part)
		if name == "" {
			return nil, fmt.Errorf("particles: invalid binding field %q", field)
		}
		out[i] = fieldPathPart{name: name, index: index, hasIndex: ok}
	}
	return out, nil
}

// checkBindingField reports whether field is a bindable path of kind in the emitter's schema tree root.
func checkBindingField(root *bindSpec, field string, kind EffectParamType) error {
	if isOffsetField(field) {
		if kind != EffectParamFloat {
			return fmt.Errorf("particles: placement field %q needs a float param", field)
		}
		return nil
	}
	parts, err := parseFieldPath(field)
	if err != nil {
		return err
	}
	s := root
	for i, part := range parts {
		f, ok := s.fields[part.name]
		if !ok {
			return fmt.Errorf("particles: %q is not a numeric or color field that can bind a param", field)
		}
		if part.hasIndex {
			if f.items == nil {
				return fmt.Errorf("particles: %q is not a sequence", field)
			}
			s = f.items
			continue
		}
		if f.kind != "" && i != len(parts)-1 {
			return fmt.Errorf("particles: %q names a scalar with a field after it", field)
		}
		s = f
	}
	if s.kind == "" {
		return fmt.Errorf("particles: %q is not a numeric or color field that can bind a param", field)
	}
	if s.kind != kind {
		return fmt.Errorf("particles: %q is a %s field, not %s", field, s.kind, kind)
	}
	return nil
}

// applyBindingValue writes one parameter value into cfg, the emitter's inline config (or the emitted document's resolved config).
func applyBindingValue(cfg *Config, b EffectBinding, p EffectParam) error {
	switch b.Kind {
	case EffectParamFloat:
		return setPathValue(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			switch v.Kind() {
			case reflect.Float32, reflect.Float64:
				v.SetFloat(p.Float * b.Scale)
				return nil
			}
			return fmt.Errorf("particles: %q does not hold a float", b.Field)
		})
	case EffectParamInt:
		n := int(math.Round(float64(p.Int) * b.Scale))
		return setPathValue(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			if v.Kind() != reflect.Int {
				return fmt.Errorf("particles: %q does not hold an int", b.Field)
			}
			v.SetInt(int64(n))
			return nil
		})
	default:
		return setPathValue(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			if v.Type() != reflect.TypeOf(core.Color(0)) {
				return fmt.Errorf("particles: %q does not hold a color", b.Field)
			}
			v.SetUint(uint64(p.Color))
			return nil
		})
	}
}

// setPathValue walks a Config value to the field path and calls set on it. Shapes are rewritten through their kind because their sizes are unexported.
func setPathValue(root reflect.Value, field string, set func(reflect.Value) error) error {
	parts, err := parseFieldPath(field)
	if err != nil {
		return err
	}
	if root.Kind() == reflect.Pointer {
		if root.IsNil() {
			return fmt.Errorf("particles: %q reaches a nil %s", field, root.Type().Elem())
		}
		root = root.Elem()
	}
	if root.Kind() == reflect.Struct && root.Type() == reflect.TypeOf(Config{}) {
		if cfg, ok := root.Addr().Interface().(*Config); ok {
			if name, ok := splitShapePath(parts); ok {
				return setShapeSize(cfg, name, set)
			}
		}
	}
	return setStructPathValue(root, parts, field, set)
}

// setPathValue3D walks an Emitter3DConfig value to the field path and calls set on it, rewriting its shape through its kind as setPathValue does for 2D.
func setPathValue3D(root reflect.Value, field string, set func(reflect.Value) error) error {
	parts, err := parseFieldPath(field)
	if err != nil {
		return err
	}
	if root.Kind() == reflect.Pointer {
		if root.IsNil() {
			return fmt.Errorf("particles: %q reaches a nil %s", field, root.Type().Elem())
		}
		root = root.Elem()
	}
	if root.Kind() == reflect.Struct && root.Type() == reflect.TypeOf(Emitter3DConfig{}) {
		if cfg, ok := root.Addr().Interface().(*Emitter3DConfig); ok {
			if name, ok := splitShape3DPath(parts); ok {
				return setShape3DSize(cfg, name, set)
			}
		}
	}
	return setStructPathValue(root, parts, field, set)
}

func setStructPathValue(root reflect.Value, parts []fieldPathPart, field string, set func(reflect.Value) error) error {
	cur := root
	for i, part := range parts {
		if cur.Kind() == reflect.Pointer {
			if cur.IsNil() {
				return fmt.Errorf("particles: %q reaches a nil %s", field, cur.Type().Elem())
			}
			cur = cur.Elem()
		}
		if cur.Kind() != reflect.Struct {
			return fmt.Errorf("particles: %q reaches %s, not a struct", field, cur.Kind())
		}
		fv, ok := structField(cur, part.name)
		if !ok {
			return fmt.Errorf("particles: %q names no field %q", field, part.name)
		}
		if part.hasIndex {
			if fv.Kind() != reflect.Slice || part.index < 0 || part.index >= fv.Len() {
				return fmt.Errorf("particles: %q names no item %d of %q", field, part.index, part.name)
			}
			fv = fv.Index(part.index)
		}
		if i == len(parts)-1 {
			return set(fv)
		}
		cur = fv
	}
	return fmt.Errorf("particles: %q names no field", field)
}

func structField(v reflect.Value, name string) (reflect.Value, bool) {
	t := v.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		if strings.EqualFold(f.Name, name) {
			return v.Field(i), true
		}
	}
	return reflect.Value{}, false
}

func splitShapePath(parts []fieldPathPart) (name string, ok bool) {
	if len(parts) != 2 || parts[0].name != "shape" || parts[0].hasIndex || parts[1].hasIndex {
		return "", false
	}
	switch parts[1].name {
	case "radius", "width", "height":
		return parts[1].name, true
	}
	return "", false
}

// setShapeSize replaces one size of cfg's shape, keeping the shape's kind: a bound radius on a ring stays a ring, so saving the effect keeps its file and playback samples the same geometry. Validation refuses a size the kind does not take.
func setShapeSize(cfg *Config, name string, set func(reflect.Value) error) error {
	sh := cfg.Shape
	v := reflect.New(reflect.TypeOf(float32(0))).Elem()
	switch name {
	case "radius":
		v.SetFloat(float64(sh.Radius()))
	case "width":
		v.SetFloat(float64(sh.Width()))
	case "height":
		v.SetFloat(float64(sh.Height()))
	}
	if err := set(v); err != nil {
		return err
	}
	switch name {
	case "radius":
		sh.radius = float32(v.Float())
	case "width":
		sh.width = float32(v.Float())
	case "height":
		sh.height = float32(v.Float())
	}
	cfg.Shape = sh
	return nil
}

// shapeAtBinding2D returns the shape a shape-size binding writes and the size's name. It understands "shape.radius" and its nested form "subEmitters[i].config.shape.radius", and reports false for any other binding.
func shapeAtBinding2D(cfg *Config, field string) (Shape, string, bool) {
	parts, err := parseFieldPath(field)
	if err != nil || len(parts) < 2 {
		return Shape{}, "", false
	}
	size, parent := parts[len(parts)-1], parts[len(parts)-2]
	if size.hasIndex || parent.name != "shape" || parent.hasIndex {
		return Shape{}, "", false
	}
	switch size.name {
	case "radius", "width", "height":
	default:
		return Shape{}, "", false
	}
	prefix := len(parts) - 2
	if prefix%2 != 0 {
		return Shape{}, "", false
	}
	cur := cfg
	for i := 0; i < prefix; i += 2 {
		if parts[i].name != "subEmitters" || !parts[i].hasIndex || parts[i+1].name != "config" || parts[i+1].hasIndex {
			return Shape{}, "", false
		}
		if parts[i].index < 0 || parts[i].index >= len(cur.SubEmitters) {
			return Shape{}, "", false
		}
		cur = &cur.SubEmitters[parts[i].index].Config
	}
	return cur.Shape, size.name, true
}

// shapeAtBinding3D returns the shape a shape-size binding writes and the size's name, for a 3D emitter's "shape.radius", "shape.angle", "shape.width", "shape.height" or "shape.depth".
func shapeAtBinding3D(cfg *Emitter3DConfig, field string) (Shape3D, string, bool) {
	parts, err := parseFieldPath(field)
	if err != nil || len(parts) != 2 || parts[0].name != "shape" || parts[0].hasIndex || parts[1].hasIndex {
		return Shape3D{}, "", false
	}
	switch parts[1].name {
	case "radius", "angle", "width", "height", "depth":
	default:
		return Shape3D{}, "", false
	}
	return cfg.Shape, parts[1].name, true
}

// shapeTakesSize2D reports whether a 2D shape kind takes size.
func shapeTakesSize2D(kind, size string) bool {
	switch size {
	case "radius":
		return kind == "circle" || kind == "ring"
	default:
		return kind == "rect"
	}
}

// shapeTakesSize3D reports whether a 3D shape kind takes size.
func shapeTakesSize3D(kind, size string) bool {
	switch size {
	case "radius":
		return kind == "sphere" || kind == "hemisphere" || kind == "cone" || kind == "ring"
	case "angle":
		return kind == "cone"
	default:
		return kind == "box"
	}
}

// validateShapeBindings2D refuses a binding that writes a shape size the emitter's declared shape kind does not take, which would otherwise change the kind on save or write a size playback ignores.
func validateShapeBindings2D(at string, bindings []EffectBinding, cfg *Config) error {
	for _, b := range bindings {
		sh, size, ok := shapeAtBinding2D(cfg, b.Field)
		if !ok || shapeTakesSize2D(sh.Kind(), size) {
			continue
		}
		bAt := loaderr.Join(at, bindingPathSteps(b.Field)...)
		return loaderr.Errorf(bAt, "bind a size the emitter's shape kind takes, or change the shape kind", "particles: a %s shape takes no %s", sh.Kind(), size)
	}
	return nil
}

// validateShapeBindings3D does for a 3D emitter config what validateShapeBindings2D does for a 2D one.
func validateShapeBindings3D(at string, bindings []EffectBinding, cfg *Emitter3DConfig) error {
	for _, b := range bindings {
		sh, size, ok := shapeAtBinding3D(cfg, b.Field)
		if !ok || shapeTakesSize3D(sh.String(), size) {
			continue
		}
		bAt := loaderr.Join(at, bindingPathSteps(b.Field)...)
		return loaderr.Errorf(bAt, "bind a size the emitter's shape kind takes, or change the shape kind", "particles: a %s shape takes no %s", sh.String(), size)
	}
	return nil
}

// placeholderBindingValue writes a nonzero value of the binding's kind so the marshalled document carries the field, which replaceNodeValue then swaps for the binding.
func placeholderBindingValue(cfg *Config, b EffectBinding) error {
	switch b.Kind {
	case EffectParamFloat:
		return setPathValue(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			v.SetFloat(1)
			return nil
		})
	case EffectParamInt:
		return setPathValue(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			v.SetInt(1)
			return nil
		})
	default:
		return setPathValue(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			v.SetUint(0xffffffff)
			return nil
		})
	}
}

// placeholderBindings writes a nonzero value into every bound config field of a 2D emitter, skipping the placement offsets.
func placeholderBindings(cfg *Config, bindings []EffectBinding) error {
	for _, b := range bindings {
		if isOffsetField(b.Field) {
			continue
		}
		if err := placeholderBindingValue(cfg, b); err != nil {
			return err
		}
	}
	return nil
}

// placeholderBindings3D does for a 3D emitter config what placeholderBindings does for a 2D one.
func placeholderBindings3D(cfg *Emitter3DConfig, bindings []EffectBinding) error {
	for _, b := range bindings {
		if isOffsetField(b.Field) {
			continue
		}
		if err := placeholderBindingValue3D(cfg, b); err != nil {
			return err
		}
	}
	return nil
}

func placeholderBindingValue3D(cfg *Emitter3DConfig, b EffectBinding) error {
	switch b.Kind {
	case EffectParamFloat:
		return setPathValue3D(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			v.SetFloat(1)
			return nil
		})
	case EffectParamInt:
		return setPathValue3D(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			v.SetInt(1)
			return nil
		})
	default:
		return setPathValue3D(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			v.SetUint(0xffffffff)
			return nil
		})
	}
}

// applyBindingValue3D writes one parameter value into a 3D emitter's inline config.
func applyBindingValue3D(cfg *Emitter3DConfig, b EffectBinding, p EffectParam) error {
	switch b.Kind {
	case EffectParamFloat:
		return setPathValue3D(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			switch v.Kind() {
			case reflect.Float32, reflect.Float64:
				v.SetFloat(p.Float * b.Scale)
				return nil
			}
			return fmt.Errorf("particles: %q does not hold a float", b.Field)
		})
	case EffectParamInt:
		n := int(math.Round(float64(p.Int) * b.Scale))
		return setPathValue3D(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			if v.Kind() != reflect.Int {
				return fmt.Errorf("particles: %q does not hold an int", b.Field)
			}
			v.SetInt(int64(n))
			return nil
		})
	default:
		return setPathValue3D(reflect.ValueOf(cfg), b.Field, func(v reflect.Value) error {
			if v.Type() != reflect.TypeOf(core.Color(0)) {
				return fmt.Errorf("particles: %q does not hold a color", b.Field)
			}
			v.SetUint(uint64(p.Color))
			return nil
		})
	}
}

func splitShape3DPath(parts []fieldPathPart) (name string, ok bool) {
	if len(parts) != 2 || parts[0].name != "shape" || parts[0].hasIndex || parts[1].hasIndex {
		return "", false
	}
	switch parts[1].name {
	case "radius", "angle", "width", "height", "depth":
		return parts[1].name, true
	}
	return "", false
}

func setShape3DSize(cfg *Emitter3DConfig, name string, set func(reflect.Value) error) error {
	sh := cfg.Shape
	v := reflect.New(reflect.TypeOf(float32(0))).Elem()
	switch name {
	case "radius":
		v.SetFloat(float64(sh.radius))
	case "angle":
		v.SetFloat(float64(sh.angle))
	case "width":
		v.SetFloat(float64(sh.width))
	case "height":
		v.SetFloat(float64(sh.height))
	case "depth":
		v.SetFloat(float64(sh.depth))
	}
	if err := set(v); err != nil {
		return err
	}
	switch name {
	case "radius":
		sh.radius = float32(v.Float())
	case "angle":
		sh.angle = float32(v.Float())
	case "width":
		sh.width = float32(v.Float())
	case "height":
		sh.height = float32(v.Float())
	case "depth":
		sh.depth = float32(v.Float())
	}
	cfg.Shape = sh
	return nil
}
