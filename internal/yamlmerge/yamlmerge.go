package yamlmerge

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ConflictKind classifies a three-way YAML merge conflict, matching sceneformat.ConflictKind values.
type ConflictKind string

const (
	// ConflictField means both branches changed the same field to different values.
	ConflictField ConflictKind = "field"
	// ConflictDeleteModify means one branch deleted an entry or item while the other modified it.
	ConflictDeleteModify ConflictKind = "delete-modify"
	// ConflictAddAdd means both branches added the same key or item identity with different values.
	ConflictAddAdd ConflictKind = "add-add"
	// ConflictValidation means the combined document failed the format's post-merge validator.
	ConflictValidation ConflictKind = "validation"
)

// ValueKind identifies the kind of a parsed YAML node in the ordered Value AST.
type ValueKind int

const (
	KindNull ValueKind = iota
	KindScalar
	KindMap
	KindSeq
)

// MapEntry is one key-value pair in an ordered YAML mapping.
type MapEntry struct {
	Key   string
	Value *Value
}

// Value is a cloneable, order-preserving YAML AST value used for deterministic three-way merging.
type Value struct {
	Kind    ValueKind
	Tag     string
	Scalar  string
	Style   yaml.Style
	Entries []MapEntry
	Items   []*Value
}

// PathStep addresses one child inside a Value tree, either by mapping key or by keyed sequence identity.
type PathStep struct {
	MapKey    string
	KeyFields []string
	ItemKey   string
}

// MergedItem records one document field, map entry, or keyed list item merged cleanly by identity.
type MergedItem struct {
	Scope  string
	Target string
	Label  string
	Side   string
	Action string
}

// Conflict describes one unresolved three-way merge conflict.
type Conflict struct {
	Kind      ConflictKind
	Scope     string
	Target    string
	ItemName  string
	ItemKind  string
	Field     string
	Message   string
	Base      any
	Ours      any
	Theirs    any
	ItemPath  []PathStep
	FieldPath []PathStep
}

// GroupKey returns the deterministic grouping key used to group conflicts on the same item together.
func (c Conflict) GroupKey() string {
	if c.Target != "" {
		return c.Scope + ":" + c.Target
	}
	if c.Scope == "document" && c.Field != "" {
		return "document:" + c.Field
	}
	return c.Scope
}

// Summary returns a concise one-line diagnostic description of c.
func (c Conflict) Summary() string {
	var b strings.Builder
	b.WriteString(c.Scope)
	if c.Target != "" {
		b.WriteByte(' ')
		b.WriteString(c.Target)
	}
	if c.Field != "" {
		b.WriteByte('.')
		b.WriteString(c.Field)
	}
	if c.Message != "" {
		return fmt.Sprintf("%s (%s): %s", b.String(), c.Kind, c.Message)
	}
	return fmt.Sprintf("%s (%s)", b.String(), c.Kind)
}

// Result is the outcome of a keyed three-way YAML merge.
type Result struct {
	FormatName string
	Format     *Format
	BaseTree   *Value
	OursTree   *Value
	TheirsTree *Value
	MergedTree *Value
	Encoded    []byte
	Merged     []MergedItem
	Conflicts  []Conflict
}

// HasConflicts reports whether the merge encountered any unresolved conflicts.
func (r *Result) HasConflicts() bool {
	return r != nil && len(r.Conflicts) > 0
}

// ResolutionKind selects how one conflict group is resolved interactively.
type ResolutionKind string

const (
	ResolveMine   ResolutionKind = "mine"
	ResolveTheirs ResolutionKind = "theirs"
	ResolveDelete ResolutionKind = "delete"
	ResolveCustom ResolutionKind = "custom"
	ResolveFields ResolutionKind = "fields"
)

// Resolution describes how to resolve one conflict group when calling Resolve.
type Resolution struct {
	Kind       ResolutionKind
	Custom     *Value
	FieldSides map[string]ResolutionKind
}

// Merge performs a keyed three-way merge of baseData, oursData, and theirsData using the best
// registered Format matching relPath and document contents (or generic keyed YAML rules when
// no specialized format matches). Empty baseData represents an add/add merge.
func Merge(baseData, oursData, theirsData []byte, relPath string) (*Result, error) {
	return MergeWithFormat(baseData, oursData, theirsData, relPath, nil)
}

// MergeWithFormat performs a keyed three-way merge using an explicit Format when non-nil,
// or matching one from the registry otherwise.
func MergeWithFormat(baseData, oursData, theirsData []byte, relPath string, format *Format) (*Result, error) {
	var baseVal *Value
	hasBase := len(bytes.TrimSpace(baseData)) > 0
	if hasBase {
		var err error
		baseVal, err = ParseDocumentValue(baseData)
		if err != nil {
			return nil, fmt.Errorf("yamlmerge: parse base: %w", err)
		}
	}
	oursVal, err := ParseDocumentValue(oursData)
	if err != nil {
		return nil, fmt.Errorf("yamlmerge: parse ours: %w", err)
	}
	theirsVal, err := ParseDocumentValue(theirsData)
	if err != nil {
		return nil, fmt.Errorf("yamlmerge: parse theirs: %w", err)
	}

	if format == nil {
		var roots []map[string]any
		if oursMap, ok := oursVal.ToPlain().(map[string]any); ok {
			roots = append(roots, oursMap)
		}
		if theirsMap, ok := theirsVal.ToPlain().(map[string]any); ok {
			roots = append(roots, theirsMap)
		}
		if baseVal != nil {
			if baseMap, ok := baseVal.ToPlain().(map[string]any); ok {
				roots = append(roots, baseMap)
			}
		}
		format = Match(relPath, roots...)
	}

	if baseVal == nil {
		baseVal = &Value{Kind: KindMap}
	}

	formatName := "yaml"
	versionField := "version"
	if format != nil {
		formatName = format.Name
		if format.VersionField != "" {
			versionField = format.VersionField
		}
	}

	m := &merger{
		hasBase:      hasBase,
		format:       format,
		formatName:   formatName,
		versionField: versionField,
	}

	mergedTree := m.mergeRootMapping(baseVal, oursVal, theirsVal)
	encoded, err := EncodeValue(mergedTree)
	if err != nil {
		return nil, fmt.Errorf("yamlmerge: encode merged document: %w", err)
	}

	if len(m.conflicts) == 0 && format != nil && format.Canonicalize != nil {
		canon, cerr := format.Canonicalize(encoded)
		if cerr != nil {
			m.conflicts = append(m.conflicts, Conflict{
				Kind:     ConflictValidation,
				Scope:    "document",
				ItemName: formatName,
				ItemKind: formatName,
				Message:  cerr.Error(),
			})
		} else {
			encoded = canon
		}
	}

	sortMerged(m.merged)
	sortConflicts(m.conflicts)

	res := &Result{
		FormatName: formatName,
		Format:     format,
		BaseTree:   baseVal.Clone(),
		OursTree:   oursVal.Clone(),
		TheirsTree: theirsVal.Clone(),
		MergedTree: mergedTree,
		Merged:     m.merged,
		Conflicts:  m.conflicts,
	}
	if !res.HasConflicts() {
		res.Encoded = encoded
	}
	return res, nil
}

// ParseDocumentValue parses a single YAML document whose root must be a mapping.
func ParseDocumentValue(data []byte) (*Value, error) {
	v, err := ParseValue(data)
	if err != nil {
		return nil, err
	}
	if v == nil || v.Kind != KindMap {
		return nil, errors.New("root YAML value must be a mapping")
	}
	return v, nil
}

// ParseValue decodes a single YAML document into an ordered Value AST, refusing trailing documents.
func ParseValue(data []byte) (*Value, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("empty YAML document")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("unexpected trailing YAML document")
		}
		return nil, err
	}
	budget := maxYAMLNodes
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		return nodeToValue(doc.Content[0], 0, &budget)
	}
	return nodeToValue(&doc, 0, &budget)
}

const maxYAMLNodes = 200_000

func derefAlias(n *yaml.Node, depth int, remaining *int) (*yaml.Node, error) {
	for n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		depth++
		if depth > 128 {
			return nil, errors.New("YAML nesting exceeds maximum depth")
		}
		*remaining--
		if *remaining < 0 {
			return nil, errors.New("YAML document exceeds maximum expanded node limit")
		}
		n = n.Alias
	}
	return n, nil
}

func nodeToValue(n *yaml.Node, depth int, remaining *int) (*Value, error) {
	if depth > 128 {
		return nil, errors.New("YAML nesting exceeds maximum depth")
	}
	*remaining--
	if *remaining < 0 {
		return nil, errors.New("YAML document exceeds maximum expanded node limit")
	}
	if n == nil {
		return &Value{Kind: KindNull, Tag: "!!null"}, nil
	}
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		return nodeToValue(n.Alias, depth+1, remaining)
	}
	switch n.Kind {
	case yaml.MappingNode:
		entries := make([]MapEntry, 0, len(n.Content)/2)
		seen := make(map[string]bool, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			kNode, err := derefAlias(n.Content[i], depth, remaining)
			if err != nil {
				return nil, err
			}
			vNode := n.Content[i+1]
			if kNode == nil || kNode.Kind != yaml.ScalarNode {
				return nil, errors.New("YAML mapping keys must be scalars")
			}
			if kNode.Tag == "!!merge" {
				return nil, errors.New("YAML merge keys (<<) are not supported")
			}
			key := kNode.Value
			if seen[key] {
				return nil, fmt.Errorf("duplicate mapping key %q", key)
			}
			seen[key] = true
			val, err := nodeToValue(vNode, depth+1, remaining)
			if err != nil {
				return nil, err
			}
			entries = append(entries, MapEntry{Key: key, Value: val})
		}
		return &Value{Kind: KindMap, Entries: entries}, nil
	case yaml.SequenceNode:
		items := make([]*Value, 0, len(n.Content))
		for _, child := range n.Content {
			val, err := nodeToValue(child, depth+1, remaining)
			if err != nil {
				return nil, err
			}
			items = append(items, val)
		}
		return &Value{Kind: KindSeq, Items: items, Style: n.Style & yaml.FlowStyle}, nil
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return &Value{Kind: KindNull, Tag: "!!null"}, nil
		}
		return &Value{
			Kind:   KindScalar,
			Tag:    n.Tag,
			Scalar: n.Value,
			Style:  n.Style,
		}, nil
	default:
		return &Value{Kind: KindNull, Tag: "!!null"}, nil
	}
}

// EncodeValue encodes v deterministically as 2-space indented YAML.
func EncodeValue(v *Value) ([]byte, error) {
	node := valueToNode(v)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(node); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func valueToNode(v *Value) *yaml.Node {
	if v == nil || v.Kind == KindNull {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	}
	switch v.Kind {
	case KindScalar:
		tag := v.Tag
		if tag == "" {
			tag = "!!str"
		}
		style := v.Style
		// Preserve quoting only when needed or explicitly quoted strings.
		if tag != "!!str" {
			style = 0
		}
		return &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   tag,
			Value: v.Scalar,
			Style: style,
		}
	case KindMap:
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if len(v.Entries) == 0 {
			n.Style = yaml.FlowStyle
			return n
		}
		n.Content = make([]*yaml.Node, 0, len(v.Entries)*2)
		for _, e := range v.Entries {
			kn := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: e.Key}
			n.Content = append(n.Content, kn, valueToNode(e.Value))
		}
		return n
	case KindSeq:
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		if len(v.Items) == 0 {
			n.Style = yaml.FlowStyle
			return n
		}
		if v.Style&yaml.FlowStyle != 0 && allSimpleScalars(v.Items) {
			n.Style = yaml.FlowStyle
		}
		n.Content = make([]*yaml.Node, 0, len(v.Items))
		for _, item := range v.Items {
			n.Content = append(n.Content, valueToNode(item))
		}
		return n
	default:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	}
}

func allSimpleScalars(items []*Value) bool {
	if len(items) > 8 {
		return false
	}
	for _, it := range items {
		if it == nil || it.Kind != KindScalar || strings.ContainsRune(it.Scalar, '\n') {
			return false
		}
	}
	return true
}

// Clone returns a deep copy of v.
func (v *Value) Clone() *Value {
	if v == nil {
		return nil
	}
	cp := &Value{
		Kind:   v.Kind,
		Tag:    v.Tag,
		Scalar: v.Scalar,
		Style:  v.Style,
	}
	if len(v.Entries) > 0 {
		cp.Entries = make([]MapEntry, len(v.Entries))
		for i, e := range v.Entries {
			cp.Entries[i] = MapEntry{Key: e.Key, Value: e.Value.Clone()}
		}
	}
	if len(v.Items) > 0 {
		cp.Items = make([]*Value, len(v.Items))
		for i, it := range v.Items {
			cp.Items[i] = it.Clone()
		}
	}
	return cp
}

// Get returns the value for key in a mapping Value.
func (v *Value) Get(key string) (*Value, bool) {
	if v == nil || v.Kind != KindMap {
		return nil, false
	}
	for _, e := range v.Entries {
		if e.Key == key {
			return e.Value, true
		}
	}
	return nil, false
}

// Set updates or inserts key in a mapping Value.
func (v *Value) Set(key string, val *Value) {
	if v == nil || v.Kind != KindMap {
		return
	}
	for i := range v.Entries {
		if v.Entries[i].Key == key {
			v.Entries[i].Value = val
			return
		}
	}
	v.Entries = append(v.Entries, MapEntry{Key: key, Value: val})
}

// Delete removes key from a mapping Value.
func (v *Value) Delete(key string) {
	if v == nil || v.Kind != KindMap {
		return
	}
	v.Entries = slices.DeleteFunc(v.Entries, func(e MapEntry) bool { return e.Key == key })
}

// ToPlain converts v into plain Go values (nil, bool, int, float64, string, []any, map[string]any)
// suitable for sceneformat.ConflictDoc serialization.
func (v *Value) ToPlain() any {
	if v == nil || v.Kind == KindNull {
		return nil
	}
	switch v.Kind {
	case KindScalar:
		switch v.Tag {
		case "!!bool":
			if b, err := strconv.ParseBool(v.Scalar); err == nil {
				return b
			}
		case "!!int":
			if i, err := strconv.ParseInt(v.Scalar, 0, 64); err == nil {
				return int(i)
			}
		case "!!float":
			if f, err := strconv.ParseFloat(v.Scalar, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				return f
			}
		}
		return v.Scalar
	case KindMap:
		out := make(map[string]any, len(v.Entries))
		for _, e := range v.Entries {
			out[e.Key] = e.Value.ToPlain()
		}
		return out
	case KindSeq:
		out := make([]any, len(v.Items))
		for i, it := range v.Items {
			out[i] = it.ToPlain()
		}
		return out
	default:
		return nil
	}
}

// Equal reports whether a and b represent semantically equal YAML values (map key order ignored).
func Equal(a, b *Value) bool {
	if a == nil || a.Kind == KindNull {
		return b == nil || b.Kind == KindNull
	}
	if b == nil || b.Kind == KindNull {
		return false
	}
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case KindScalar:
		if a.Tag == b.Tag && a.Scalar == b.Scalar {
			return true
		}
		if a.Tag == "!!bool" && b.Tag == "!!bool" {
			ba, ea := strconv.ParseBool(a.Scalar)
			bb, eb := strconv.ParseBool(b.Scalar)
			if ea == nil && eb == nil {
				return ba == bb
			}
		}
		if a.Tag == "!!int" && b.Tag == "!!int" {
			ia, ea := strconv.ParseInt(a.Scalar, 0, 64)
			ib, eb := strconv.ParseInt(b.Scalar, 0, 64)
			if ea == nil && eb == nil {
				return ia == ib
			}
		}
		// Compare integer/float numbers numerically when both are numeric tags.
		if (a.Tag == "!!int" || a.Tag == "!!float") && (b.Tag == "!!int" || b.Tag == "!!float") {
			fa, ea := parseYAMLNumber(a.Tag, a.Scalar)
			fb, eb := parseYAMLNumber(b.Tag, b.Scalar)
			if ea == nil && eb == nil {
				if math.IsNaN(fa) && math.IsNaN(fb) {
					return true
				}
				return fa == fb
			}
		}
		return false
	case KindSeq:
		if len(a.Items) != len(b.Items) {
			return false
		}
		for i := range a.Items {
			if !Equal(a.Items[i], b.Items[i]) {
				return false
			}
		}
		return true
	case KindMap:
		if len(a.Entries) != len(b.Entries) {
			return false
		}
		for _, e := range a.Entries {
			bv, ok := b.Get(e.Key)
			if !ok || !Equal(e.Value, bv) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func parseYAMLNumber(tag, s string) (float64, error) {
	if tag == "!!int" {
		if i, err := strconv.ParseInt(s, 0, 64); err == nil {
			return float64(i), nil
		}
	}
	return strconv.ParseFloat(s, 64)
}

// --- Three-way merger ---

type merger struct {
	hasBase      bool
	format       *Format
	formatName   string
	versionField string
	merged       []MergedItem
	conflicts    []Conflict
}

type mergeCtx struct {
	scope       string // "document", "entry", or "item"
	target      string // e.g., "components.patrol", "rows[sword]", "nodes[hearts]"
	itemName    string // short display name, e.g., "patrol", "sword", "hearts"
	itemKind    string // e.g., "component", "row", "node"
	fieldPrefix string // field path relative to the item/entry
	yamlPath    string // dot-separated schema path from root (for ListKeySpec & MapItemPaths matching)
	itemPath    []PathStep
	curPath     []PathStep
}

func (c mergeCtx) withField(k string) mergeCtx {
	next := c
	if next.fieldPrefix == "" {
		next.fieldPrefix = k
	} else {
		next.fieldPrefix += "." + k
	}
	if next.yamlPath == "" {
		next.yamlPath = k
	} else {
		next.yamlPath += "." + k
	}
	next.curPath = append(slices.Clone(c.curPath), PathStep{MapKey: k})
	return next
}

func (m *merger) addMerged(scope, target, label, side, action string) {
	m.merged = append(m.merged, MergedItem{
		Scope:  scope,
		Target: target,
		Label:  label,
		Side:   side,
		Action: action,
	})
}

func (m *merger) addConflict(c Conflict) {
	if !m.hasBase && c.Kind == ConflictField && c.Base == nil {
		c.Kind = ConflictAddAdd
	}
	m.conflicts = append(m.conflicts, c)
}

func (m *merger) isMapItemPath(yamlPath string) bool {
	if m.format == nil {
		return false
	}
	for _, p := range m.format.MapItemPaths {
		if matchFieldPath(p, yamlPath) {
			return true
		}
	}
	return false
}

func (m *merger) findListSpec(yamlPath string) (ListKeySpec, bool) {
	if m.format != nil {
		for _, spec := range m.format.Lists {
			if matchFieldPath(spec.Path, yamlPath) {
				return spec, true
			}
		}
	}
	return ListKeySpec{}, false
}

func (m *merger) mergeRootMapping(base, ours, theirs *Value) *Value {
	ctx := mergeCtx{
		scope:    "document",
		itemName: m.formatName,
		itemKind: m.formatName,
	}
	return m.mergeMapping(ctx, base, ours, theirs, true)
}

func (m *merger) mergeMapping(ctx mergeCtx, base, ours, theirs *Value, isRoot bool) *Value {
	keys := unionMapKeys(base, ours, theirs)
	out := &Value{Kind: KindMap, Entries: make([]MapEntry, 0, len(keys))}
	isNamedMap := !isRoot && m.isMapItemPath(ctx.yamlPath)

	for _, k := range keys {
		bv, hasB := base.Get(k)
		ov, hasO := ours.Get(k)
		tv, hasT := theirs.Get(k)

		// Monotonic schema version merge at root.
		if isRoot && k == m.versionField {
			if vNode, ok := mergeVersionScalar(bv, hasB, ov, hasO, tv, hasT); ok {
				out.Entries = append(out.Entries, MapEntry{Key: k, Value: vNode})
				continue
			}
		}

		childCtx := ctx.withField(k)
		if isNamedMap {
			target := ctx.yamlPath + "." + k
			if ctx.target != "" {
				target = ctx.target + "." + k
			}
			childCtx = mergeCtx{
				scope:       "entry",
				target:      target,
				itemName:    k,
				itemKind:    mapItemKindLabel(ctx.yamlPath),
				fieldPrefix: "",
				yamlPath:    ctx.yamlPath + "." + k,
				itemPath:    append(slices.Clone(ctx.curPath), PathStep{MapKey: k}),
				curPath:     append(slices.Clone(ctx.curPath), PathStep{MapKey: k}),
			}
		}

		switch {
		case !hasB && hasO && !hasT:
			out.Entries = append(out.Entries, MapEntry{Key: k, Value: ov.Clone()})
			if isNamedMap {
				m.addMerged("entry", childCtx.target, childCtx.itemKind, "ours", "added")
			} else if isRoot {
				m.addMerged("document", k, m.formatName, "ours", "added")
			}

		case !hasB && !hasO && hasT:
			out.Entries = append(out.Entries, MapEntry{Key: k, Value: tv.Clone()})
			if isNamedMap {
				m.addMerged("entry", childCtx.target, childCtx.itemKind, "theirs", "added")
			} else if isRoot {
				m.addMerged("document", k, m.formatName, "theirs", "added")
			}

		case !hasB && hasO && hasT:
			if Equal(ov, tv) {
				out.Entries = append(out.Entries, MapEntry{Key: k, Value: ov.Clone()})
				if isNamedMap {
					m.addMerged("entry", childCtx.target, childCtx.itemKind, "both", "added")
				}
			} else if ov.Kind == KindMap && tv.Kind == KindMap {
				mergedChild := m.mergeMapping(childCtx, &Value{Kind: KindMap}, ov, tv, false)
				out.Entries = append(out.Entries, MapEntry{Key: k, Value: mergedChild})
			} else if ov.Kind == KindSeq && tv.Kind == KindSeq {
				if mergedSeq, ok := m.tryMergeKeyedSeq(childCtx, &Value{Kind: KindSeq}, ov, tv); ok {
					out.Entries = append(out.Entries, MapEntry{Key: k, Value: mergedSeq})
				} else {
					m.emitConflict(childCtx, ConflictAddAdd, nil, ov, tv, "")
					out.Entries = append(out.Entries, MapEntry{Key: k, Value: ov.Clone()})
				}
			} else {
				m.emitConflict(childCtx, ConflictAddAdd, nil, ov, tv, "")
				out.Entries = append(out.Entries, MapEntry{Key: k, Value: ov.Clone()})
			}

		case hasB && !hasO && !hasT:
			// Deleted on both sides.

		case hasB && !hasO && hasT:
			if Equal(bv, tv) {
				if isNamedMap {
					m.addMerged("entry", childCtx.target, childCtx.itemKind, "ours", "deleted")
				} else if isRoot {
					m.addMerged("document", k, m.formatName, "ours", "deleted")
				}
			} else {
				m.emitConflict(childCtx, ConflictDeleteModify, bv, nil, tv, "deleted on ours, modified on theirs")
			}

		case hasB && hasO && !hasT:
			if Equal(bv, ov) {
				if isNamedMap {
					m.addMerged("entry", childCtx.target, childCtx.itemKind, "theirs", "deleted")
				} else if isRoot {
					m.addMerged("document", k, m.formatName, "theirs", "deleted")
				}
			} else {
				m.emitConflict(childCtx, ConflictDeleteModify, bv, ov, nil, "modified on ours, deleted on theirs")
				out.Entries = append(out.Entries, MapEntry{Key: k, Value: ov.Clone()})
			}

		case hasB && hasO && hasT:
			switch {
			case Equal(ov, tv):
				out.Entries = append(out.Entries, MapEntry{Key: k, Value: ov.Clone()})
				if !Equal(ov, bv) && isNamedMap {
					m.addMerged("entry", childCtx.target, childCtx.itemKind, "both", "changed")
				}
			case Equal(ov, bv):
				out.Entries = append(out.Entries, MapEntry{Key: k, Value: tv.Clone()})
				if isNamedMap {
					m.addMerged("entry", childCtx.target, childCtx.itemKind, "theirs", "changed")
				} else if isRoot && tv.Kind != KindMap && tv.Kind != KindSeq {
					m.addMerged("document", k, m.formatName, "theirs", "changed")
				}
			case Equal(tv, bv):
				out.Entries = append(out.Entries, MapEntry{Key: k, Value: ov.Clone()})
				if isNamedMap {
					m.addMerged("entry", childCtx.target, childCtx.itemKind, "ours", "changed")
				} else if isRoot && ov.Kind != KindMap && ov.Kind != KindSeq {
					m.addMerged("document", k, m.formatName, "ours", "changed")
				}
			default:
				// Both sides modified k differently.
				if ov.Kind == KindMap && tv.Kind == KindMap {
					bMap := bv
					if bMap == nil || bMap.Kind != KindMap {
						bMap = &Value{Kind: KindMap}
					}
					beforeConflicts := len(m.conflicts)
					mergedChild := m.mergeMapping(childCtx, bMap, ov, tv, false)
					out.Entries = append(out.Entries, MapEntry{Key: k, Value: mergedChild})
					if isNamedMap && len(m.conflicts) == beforeConflicts {
						m.addMerged("entry", childCtx.target, childCtx.itemKind, "both", "changed")
					}
				} else if ov.Kind == KindSeq && tv.Kind == KindSeq {
					bSeq := bv
					if bSeq == nil || bSeq.Kind != KindSeq {
						bSeq = &Value{Kind: KindSeq}
					}
					if mergedSeq, ok := m.tryMergeKeyedSeq(childCtx, bSeq, ov, tv); ok {
						out.Entries = append(out.Entries, MapEntry{Key: k, Value: mergedSeq})
					} else {
						m.emitConflict(childCtx, ConflictField, bv, ov, tv, "")
						out.Entries = append(out.Entries, MapEntry{Key: k, Value: ov.Clone()})
					}
				} else {
					m.emitConflict(childCtx, ConflictField, bv, ov, tv, "")
					out.Entries = append(out.Entries, MapEntry{Key: k, Value: ov.Clone()})
				}
			}
		}
	}
	return out
}

func (m *merger) emitConflict(ctx mergeCtx, kind ConflictKind, baseVal, oursVal, theirsVal *Value, msg string) {
	var bPlain, oPlain, tPlain any
	if m.hasBase && baseVal != nil {
		bPlain = baseVal.ToPlain()
	}
	if oursVal != nil {
		oPlain = oursVal.ToPlain()
	}
	if theirsVal != nil {
		tPlain = theirsVal.ToPlain()
	}
	itemPath := slices.Clone(ctx.itemPath)
	if len(itemPath) == 0 {
		itemPath = slices.Clone(ctx.curPath)
	}
	itemName := ctx.itemName
	if ctx.scope == "document" && ctx.fieldPrefix != "" {
		itemName = ctx.fieldPrefix
	}
	m.addConflict(Conflict{
		Kind:      kind,
		Scope:     ctx.scope,
		Target:    ctx.target,
		ItemName:  itemName,
		ItemKind:  ctx.itemKind,
		Field:     ctx.fieldPrefix,
		Message:   msg,
		Base:      bPlain,
		Ours:      oPlain,
		Theirs:    tPlain,
		ItemPath:  itemPath,
		FieldPath: slices.Clone(ctx.curPath),
	})
}

func (m *merger) tryMergeKeyedSeq(ctx mergeCtx, base, ours, theirs *Value) (*Value, bool) {
	spec, hasSpec := m.findListSpec(ctx.yamlPath)
	var keyFields []string
	var label string
	var sortItems bool

	if hasSpec {
		label = spec.Label
		sortItems = spec.Sort
		candidates := make([][]string, 0, 1+len(spec.AltFields))
		if len(spec.Fields) > 0 {
			candidates = append(candidates, spec.Fields)
		}
		candidates = append(candidates, spec.AltFields...)
		for _, cand := range candidates {
			if canKeySequences(cand, base, ours, theirs) {
				keyFields = cand
				break
			}
		}
		if len(keyFields) == 0 {
			return nil, false
		}
	} else {
		// Generic keyed list fallback: auto-detect unique scalar id/name/key/type on lists of mappings.
		for _, cand := range [][]string{{"id"}, {"name"}, {"key"}, {"type"}} {
			if canKeySequences(cand, base, ours, theirs) {
				keyFields = cand
				label = singularListLabel(ctx.yamlPath)
				break
			}
		}
		if len(keyFields) == 0 {
			return nil, false
		}
	}
	if label == "" {
		label = singularListLabel(ctx.yamlPath)
	}

	bMap, _ := indexSequenceByKey(base, keyFields)
	oMap, oOrder := indexSequenceByKey(ours, keyFields)
	tMap, tOrder := indexSequenceByKey(theirs, keyFields)

	// Merge each item by identity key.
	allKeys := mergeKeyOrder(oOrder, tOrder, sortItems)
	out := &Value{Kind: KindSeq, Items: make([]*Value, 0, len(allKeys))}

	for _, key := range allKeys {
		bv, hasB := bMap[key]
		ov, hasO := oMap[key]
		tv, hasT := tMap[key]

		itemTarget := formatItemTarget(ctx.target, ctx.fieldPrefix, ctx.yamlPath, key)
		step := PathStep{KeyFields: slices.Clone(keyFields), ItemKey: key}
		itemPath := append(slices.Clone(ctx.curPath), step)
		itemCtx := mergeCtx{
			scope:       "item",
			target:      itemTarget,
			itemName:    key,
			itemKind:    label,
			fieldPrefix: "",
			yamlPath:    ctx.yamlPath + ".*",
			itemPath:    itemPath,
			curPath:     itemPath,
		}

		switch {
		case !hasB && hasO && !hasT:
			out.Items = append(out.Items, ov.Clone())
			m.addMerged("item", itemTarget, label, "ours", "added")

		case !hasB && !hasO && hasT:
			out.Items = append(out.Items, tv.Clone())
			m.addMerged("item", itemTarget, label, "theirs", "added")

		case !hasB && hasO && hasT:
			if Equal(ov, tv) {
				out.Items = append(out.Items, ov.Clone())
				m.addMerged("item", itemTarget, label, "both", "added")
			} else {
				m.emitConflict(itemCtx, ConflictAddAdd, nil, ov, tv, "both sides added this item differently")
				out.Items = append(out.Items, ov.Clone())
			}

		case hasB && !hasO && !hasT:
			// Deleted on both sides.

		case hasB && !hasO && hasT:
			if Equal(bv, tv) {
				m.addMerged("item", itemTarget, label, "ours", "deleted")
			} else {
				m.emitConflict(itemCtx, ConflictDeleteModify, bv, nil, tv, "deleted on ours, modified on theirs")
			}

		case hasB && hasO && !hasT:
			if Equal(bv, ov) {
				m.addMerged("item", itemTarget, label, "theirs", "deleted")
			} else {
				m.emitConflict(itemCtx, ConflictDeleteModify, bv, ov, nil, "modified on ours, deleted on theirs")
				out.Items = append(out.Items, ov.Clone())
			}

		case hasB && hasO && hasT:
			switch {
			case Equal(ov, tv):
				out.Items = append(out.Items, ov.Clone())
				if !Equal(ov, bv) {
					m.addMerged("item", itemTarget, label, "both", "changed")
				}
			case Equal(ov, bv):
				out.Items = append(out.Items, tv.Clone())
				m.addMerged("item", itemTarget, label, "theirs", "changed")
			case Equal(tv, bv):
				out.Items = append(out.Items, ov.Clone())
				m.addMerged("item", itemTarget, label, "ours", "changed")
			default:
				beforeConflicts := len(m.conflicts)
				mergedItem := m.mergeMapping(itemCtx, bv, ov, tv, false)
				out.Items = append(out.Items, mergedItem)
				if len(m.conflicts) == beforeConflicts {
					m.addMerged("item", itemTarget, label, "both", "changed")
				}
			}
		}
	}

	return out, true
}

func formatItemTarget(parentTarget, fieldPrefix, yamlPath, key string) string {
	listName := fieldPrefix
	if listName == "" {
		listName = yamlPath
	}
	if parentTarget != "" {
		return parentTarget + "." + listName + "[" + key + "]"
	}
	return listName + "[" + key + "]"
}

func singularListLabel(yamlPath string) string {
	seg := yamlPath
	if idx := strings.LastIndexByte(seg, '.'); idx >= 0 {
		seg = seg[idx+1:]
	}
	switch seg {
	case "rows":
		return "row"
	case "nodes", "children":
		return "node"
	case "components":
		return "component"
	case "states":
		return "state"
	case "transitions":
		return "transition"
	case "parameters":
		return "parameter"
	case "tracks":
		return "track"
	case "clips":
		return "clip"
	case "tiles":
		return "tile"
	case "layers", "physicsLayers", "navigationLayers":
		return "layer"
	case "objects":
		return "object"
	case "scenes":
		return "scene"
	case "resources":
		return "resource"
	case "presets":
		return "preset"
	case "packs":
		return "pack"
	case "buses":
		return "bus"
	case "actions":
		return "action"
	case "axes":
		return "axis"
	default:
		if strings.HasSuffix(seg, "s") && len(seg) > 1 {
			return seg[:len(seg)-1]
		}
		return "item"
	}
}

func mapItemKindLabel(yamlPath string) string {
	seg := yamlPath
	if idx := strings.LastIndexByte(seg, '.'); idx >= 0 {
		seg = seg[idx+1:]
	}
	switch seg {
	case "components":
		return "component"
	case "strings":
		return "string"
	case "plurals":
		return "plural"
	case "animations":
		return "animation"
	case "uniforms":
		return "uniform"
	default:
		return "entry"
	}
}

func canKeySequences(fields []string, seqs ...*Value) bool {
	if len(fields) == 0 {
		return false
	}
	totalItems := 0
	for _, seq := range seqs {
		if seq == nil {
			continue
		}
		if seq.Kind != KindSeq {
			return false
		}
		seen := make(map[string]bool, len(seq.Items))
		for _, item := range seq.Items {
			totalItems++
			key, ok := extractItemKey(item, fields)
			if !ok || seen[key] {
				return false
			}
			seen[key] = true
		}
	}
	return totalItems > 0
}

func extractItemKey(item *Value, fields []string) (string, bool) {
	if item == nil || item.Kind != KindMap {
		return "", false
	}
	if len(fields) == 1 {
		v, ok := item.Get(fields[0])
		if !ok || v == nil || v.Kind != KindScalar || v.Scalar == "" {
			return "", false
		}
		return v.Scalar, true
	}
	parts := make([]string, len(fields))
	nonEmpty := false
	for i, f := range fields {
		v, ok := item.Get(f)
		if !ok || v == nil || v.Kind == KindNull {
			continue
		}
		if v.Kind != KindScalar {
			return "", false
		}
		parts[i] = v.Scalar
		if v.Scalar != "" {
			nonEmpty = true
		}
	}
	if !nonEmpty {
		return "", false
	}
	return strings.Join(parts, "|"), true
}

func indexSequenceByKey(seq *Value, fields []string) (map[string]*Value, []string) {
	if seq == nil || seq.Kind != KindSeq {
		return nil, nil
	}
	m := make(map[string]*Value, len(seq.Items))
	order := make([]string, 0, len(seq.Items))
	for _, item := range seq.Items {
		if key, ok := extractItemKey(item, fields); ok {
			m[key] = item
			order = append(order, key)
		}
	}
	return m, order
}

func mergeKeyOrder(oursOrder, theirsOrder []string, sortKeys bool) []string {
	seen := make(map[string]bool, len(oursOrder)+len(theirsOrder))
	out := make([]string, 0, len(oursOrder)+len(theirsOrder))
	for _, k := range oursOrder {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	// Insert keys present only in theirs right after their nearest surviving predecessor from theirs,
	// or at the end in theirs's order when none precedes them.
	for i, k := range theirsOrder {
		if seen[k] {
			continue
		}
		seen[k] = true
		insertAt := len(out)
		for p := i - 1; p >= 0; p-- {
			if idx := slices.Index(out, theirsOrder[p]); idx >= 0 {
				insertAt = idx + 1
				break
			}
		}
		out = slices.Insert(out, insertAt, k)
	}
	if sortKeys {
		sortKeysDeterministically(out)
	}
	return out
}

func sortKeysDeterministically(keys []string) {
	allInt := len(keys) > 0
	for _, k := range keys {
		if _, err := strconv.Atoi(k); err != nil {
			allInt = false
			break
		}
	}
	if allInt {
		slices.SortFunc(keys, func(a, b string) int {
			ia, _ := strconv.Atoi(a)
			ib, _ := strconv.Atoi(b)
			return cmp.Compare(ia, ib)
		})
		return
	}
	slices.Sort(keys)
}

func unionMapKeys(base, ours, theirs *Value) []string {
	seen := make(map[string]bool)
	var out []string
	addFrom := func(v *Value) {
		if v == nil || v.Kind != KindMap {
			return
		}
		for _, e := range v.Entries {
			if !seen[e.Key] {
				seen[e.Key] = true
				out = append(out, e.Key)
			}
		}
	}
	addFrom(ours)
	// New keys only on theirs or base are appended in deterministic sorted order.
	var extra []string
	collectExtra := func(v *Value) {
		if v == nil || v.Kind != KindMap {
			return
		}
		for _, e := range v.Entries {
			if !seen[e.Key] {
				seen[e.Key] = true
				extra = append(extra, e.Key)
			}
		}
	}
	collectExtra(theirs)
	collectExtra(base)
	slices.Sort(extra)
	out = append(out, extra...)
	return out
}

func mergeVersionScalar(bv *Value, hasB bool, ov *Value, hasO bool, tv *Value, hasT bool) (*Value, bool) {
	parseInt := func(v *Value, ok bool) (int, bool) {
		if !ok || v == nil || v.Kind != KindScalar || v.Tag != "!!int" {
			return 0, false
		}
		n, err := strconv.Atoi(v.Scalar)
		return n, err == nil
	}
	oi, ook := parseInt(ov, hasO)
	ti, tok := parseInt(tv, hasT)
	if !ook || !tok {
		return nil, false
	}
	bi := 0
	if hasB {
		if n, bok := parseInt(bv, true); bok {
			bi = n
		}
	}
	best := max(bi, oi, ti)
	return &Value{Kind: KindScalar, Tag: "!!int", Scalar: strconv.Itoa(best)}, true
}

func sortMerged(items []MergedItem) {
	slices.SortFunc(items, func(a, b MergedItem) int {
		return cmp.Or(
			cmp.Compare(a.Scope, b.Scope),
			cmp.Compare(a.Target, b.Target),
			cmp.Compare(a.Action, b.Action),
			cmp.Compare(a.Side, b.Side),
		)
	})
}

func sortConflicts(conflicts []Conflict) {
	slices.SortFunc(conflicts, func(a, b Conflict) int {
		return cmp.Or(
			cmp.Compare(a.Scope, b.Scope),
			cmp.Compare(a.Target, b.Target),
			cmp.Compare(a.Field, b.Field),
			cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(a.Message, b.Message),
		)
	})
}

// --- Tree lookup & interactive resolution ---

// LookupPath walks steps inside root and returns the matching Value, if present.
func LookupPath(root *Value, steps []PathStep) (*Value, bool) {
	cur := root
	for _, s := range steps {
		if cur == nil {
			return nil, false
		}
		if len(s.KeyFields) > 0 {
			if cur.Kind != KindSeq {
				return nil, false
			}
			var found *Value
			for _, it := range cur.Items {
				if k, ok := extractItemKey(it, s.KeyFields); ok && k == s.ItemKey {
					found = it
					break
				}
			}
			if found == nil {
				return nil, false
			}
			cur = found
			continue
		}
		next, ok := cur.Get(s.MapKey)
		if !ok {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

// Resolve applies per-group resolutions (keyed by Conflict.GroupKey) onto a clone of res.MergedTree
// and encodes the resulting YAML document. When canonicalize is true and res.Format.Canonicalize is
// non-nil, the encoded output is validated and canonicalized through the format's encoder.
func Resolve(res *Result, resolutions map[string]Resolution, canonicalize bool) ([]byte, error) {
	if res == nil || res.MergedTree == nil {
		return nil, errors.New("yamlmerge: nil merge result")
	}
	doc := res.MergedTree.Clone()

	// Group conflicts by GroupKey in deterministic order.
	var groupOrder []string
	groups := make(map[string][]Conflict)
	for _, c := range res.Conflicts {
		gk := c.GroupKey()
		if _, ok := groups[gk]; !ok {
			groupOrder = append(groupOrder, gk)
		}
		groups[gk] = append(groups[gk], c)
	}

	for _, gk := range groupOrder {
		r, ok := resolutions[gk]
		if !ok {
			continue
		}
		cs := groups[gk]
		if len(cs) == 0 {
			continue
		}
		itemPath := cs[0].ItemPath
		if len(itemPath) == 0 {
			switch r.Kind {
			case ResolveMine:
				doc = res.OursTree.Clone()
			case ResolveTheirs:
				doc = res.TheirsTree.Clone()
			case ResolveCustom:
				if r.Custom == nil || r.Custom.Kind != KindMap {
					return nil, errors.New("yamlmerge: custom document resolution must be a mapping")
				}
				doc = r.Custom.Clone()
			case ResolveDelete:
				return nil, errors.New("yamlmerge: cannot delete root document")
			}
			continue
		}
		switch r.Kind {
		case ResolveMine:
			if v, ok := LookupPath(res.OursTree, itemPath); ok {
				setOrInsertPath(doc, itemPath, v.Clone())
			} else {
				deletePath(doc, itemPath)
			}
		case ResolveTheirs:
			if v, ok := LookupPath(res.TheirsTree, itemPath); ok {
				setOrInsertPath(doc, itemPath, v.Clone())
			} else {
				deletePath(doc, itemPath)
			}
		case ResolveDelete:
			deletePath(doc, itemPath)
		case ResolveCustom:
			if r.Custom == nil || r.Custom.Kind == KindNull {
				deletePath(doc, itemPath)
			} else {
				setOrInsertPath(doc, itemPath, r.Custom.Clone())
			}
		case ResolveFields:
			// Apply per-field side choices on top of MergedTree (preserving all non-conflicting fields from BOTH sides).
			for _, c := range cs {
				side := r.FieldSides[c.Field]
				if side == "" {
					side = ResolveMine
				}
				srcTree := res.OursTree
				if side == ResolveTheirs {
					srcTree = res.TheirsTree
				}
				if v, ok := LookupPath(srcTree, c.FieldPath); ok {
					setOrInsertPath(doc, c.FieldPath, v.Clone())
				} else {
					deletePath(doc, c.FieldPath)
				}
			}
		}
	}

	encoded, err := EncodeValue(doc)
	if err != nil {
		return nil, fmt.Errorf("yamlmerge: encode resolved document: %w", err)
	}
	if canonicalize && res.Format != nil && res.Format.Canonicalize != nil {
		canon, cerr := res.Format.Canonicalize(encoded)
		if cerr != nil {
			return nil, cerr
		}
		return canon, nil
	}
	return encoded, nil
}

func setOrInsertPath(root *Value, steps []PathStep, val *Value) {
	if root == nil || len(steps) == 0 {
		return
	}
	parent := root
	for i := 0; i < len(steps)-1; i++ {
		s := steps[i]
		if len(s.KeyFields) > 0 {
			if parent.Kind != KindSeq {
				return
			}
			var found *Value
			for _, it := range parent.Items {
				if k, ok := extractItemKey(it, s.KeyFields); ok && k == s.ItemKey {
					found = it
					break
				}
			}
			if found == nil {
				return
			}
			parent = found
			continue
		}
		next, ok := parent.Get(s.MapKey)
		if !ok {
			// Create missing intermediate map when needed (e.g. restoring an entry into a newly added map).
			next = &Value{Kind: KindMap}
			parent.Set(s.MapKey, next)
		}
		parent = next
	}
	last := steps[len(steps)-1]
	if len(last.KeyFields) > 0 {
		if parent.Kind != KindSeq {
			return
		}
		for i, it := range parent.Items {
			if k, ok := extractItemKey(it, last.KeyFields); ok && k == last.ItemKey {
				parent.Items[i] = val
				return
			}
		}
		parent.Items = append(parent.Items, val)
		return
	}
	if parent.Kind == KindMap {
		parent.Set(last.MapKey, val)
	}
}

func deletePath(root *Value, steps []PathStep) {
	if root == nil || len(steps) == 0 {
		return
	}
	parent, ok := LookupPath(root, steps[:len(steps)-1])
	if !ok || parent == nil {
		return
	}
	last := steps[len(steps)-1]
	if len(last.KeyFields) > 0 {
		if parent.Kind != KindSeq {
			return
		}
		parent.Items = slices.DeleteFunc(parent.Items, func(it *Value) bool {
			k, ok := extractItemKey(it, last.KeyFields)
			return ok && k == last.ItemKey
		})
		return
	}
	if parent.Kind == KindMap {
		parent.Delete(last.MapKey)
	}
}
