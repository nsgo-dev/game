package sceneformat

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ObjectChangeKind identifies how an object changed between two scenes.
type ObjectChangeKind uint8

const (
	// ObjectAdded is an object only the second scene has.
	ObjectAdded ObjectChangeKind = iota
	// ObjectRemoved is an object only the first scene has.
	ObjectRemoved
	// ObjectChanged is an object both scenes have with different contents, its children included.
	ObjectChanged
)

// ObjectChange is a stable object-level scene diff entry.
type ObjectChange struct {
	// ID is the object's stable ID.
	ID string
	// Kind says whether the object was added, removed or changed.
	Kind ObjectChangeKind
	// Before is a copy of the object in the first scene, or nil when it was added.
	Before *ObjectDoc
	// After is a copy of the object in the second scene, or nil when it was removed.
	After *ObjectDoc
}

// DiffObjects compares the objects of two scenes by ID, nested children included, without modifying either. It returns the removed and changed objects in the first scene's document order, followed by the added objects in the second scene's document order, so the same two scenes always give the same list. A parent whose children changed is reported as changed too, because its Children differ. A nil scene has no objects.
func DiffObjects(before, after *SceneDoc) []ObjectChange {
	left, leftOrder := flattenObjects(before)
	right, rightOrder := flattenObjects(after)
	var out []ObjectChange
	for _, id := range leftOrder {
		obj := left[id]
		if next, ok := right[id]; !ok {
			copy := obj
			out = append(out, ObjectChange{ID: id, Kind: ObjectRemoved, Before: &copy})
		} else if !reflect.DeepEqual(obj, next) {
			b, a := obj, next
			out = append(out, ObjectChange{ID: id, Kind: ObjectChanged, Before: &b, After: &a})
		}
	}
	for _, id := range rightOrder {
		obj := right[id]
		if _, ok := left[id]; !ok {
			copy := obj
			out = append(out, ObjectChange{ID: id, Kind: ObjectAdded, After: &copy})
		}
	}
	return out
}

func flattenObjects(doc *SceneDoc) (map[string]ObjectDoc, []string) {
	out := map[string]ObjectDoc{}
	if doc == nil {
		return out, nil
	}
	var order []string
	for _, layer := range doc.Layers {
		WalkObjects(layer.Objects, func(o, _ *ObjectDoc) bool {
			if _, exists := out[o.ID]; !exists {
				order = append(order, o.ID)
			}
			out[o.ID] = *o
			return true
		})
	}
	return out, order
}

// SceneDiff groups scene changes by kind for callers that prefer categorized results.
type SceneDiff struct {
	// Added lists the objects only the new scene has, in its document order.
	Added []ObjectChange
	// Removed lists the objects only the old scene has, in its document order.
	Removed []ObjectChange
	// Changed lists the objects whose contents differ, in the old scene's document order.
	Changed []ObjectChange
}

// DiffScenes compares two scenes as DiffObjects does and groups the changes by kind, for hot-reload integrations that inspect a saved scene before applying it.
func DiffScenes(oldDoc, newDoc *SceneDoc) SceneDiff {
	var diff SceneDiff
	for _, change := range DiffObjects(oldDoc, newDoc) {
		switch change.Kind {
		case ObjectAdded:
			diff.Added = append(diff.Added, change)
		case ObjectRemoved:
			diff.Removed = append(diff.Removed, change)
		case ObjectChanged:
			diff.Changed = append(diff.Changed, change)
		}
	}
	return diff
}

// FieldChange is one field of a scene document or of one of its objects whose value differs between two scenes.
type FieldChange struct {
	// Path names the field as it is written in YAML: nested mapping keys are joined by ".", and an entry of a sequence whose entries are mappings or sequences is named by its 0-based index in brackets, such as "x", "components.health.max" or "connections[0].event".
	Path string `json:"path"`
	// Before is the field's value in the first scene in compact YAML form, or nil when the field is absent. A null value is the string "null".
	Before *string `json:"before,omitempty"`
	// After is the field's value in the second scene in compact YAML form, or nil when the field is absent.
	After *string `json:"after,omitempty"`
}

// ObjectDetail is one object a scene added, removed or changed, with the fields that changed and where it sits.
type ObjectDetail struct {
	// ID is the object's stable ID.
	ID string
	// Kind says whether the object was added, removed or changed.
	Kind ObjectChangeKind
	// Name is the object's display name, its Name when it has one and its ID otherwise.
	Name string
	// Layer is the name of the layer the object is in in the second scene, or in the first scene when the object was removed.
	Layer string
	// OldLayer is the name of the layer the object was in in the first scene, or "" when the object was added.
	OldLayer string
	// Parent is the ID of the object's parent in the second scene, or "" when it is a top-level object or was removed.
	Parent string
	// OldParent is the ID of the object's parent in the first scene, or "" when it was a top-level object or was added.
	OldParent string
	// Fields are the object's changed fields in FieldChange order: the "layer" and "parent" moves first, then the object's YAML fields. It is nil for added and removed objects, whose contents appear in Before and After.
	Fields []FieldChange
	// Before is a copy of the object in the first scene, or nil when it was added.
	Before *ObjectDoc
	// After is a copy of the object in the second scene, or nil when it was removed.
	After *ObjectDoc
}

// DiffObjectDetails compares two scenes object by object by stable ID, nested children included, and describes every change with its layer, parent and changed fields. It returns the removed and changed objects in the first scene's document order, followed by the added objects in the second scene's document order, so the same two scenes always give the same list. A child's own change is reported on the child, not on its parent. Two scenes that differ only in the order of objects within a layer report no change, since objects are compared by ID. A nil scene has no objects.
func DiffObjectDetails(before, after *SceneDoc) []ObjectDetail {
	left, leftOrder := flattenDetailedObjects(before)
	right, rightOrder := flattenDetailedObjects(after)
	var out []ObjectDetail
	for _, id := range leftOrder {
		old := left[id]
		now, existsRight := right[id]
		if !existsRight {
			o := old.obj.Clone()
			out = append(out, ObjectDetail{
				ID:        id,
				Kind:      ObjectRemoved,
				Name:      objectDisplayName(nil, old.obj, id),
				Layer:     old.layer,
				OldLayer:  old.layer,
				OldParent: old.parent,
				Before:    &o,
			})
			continue
		}
		fields := objectFieldChanges(old, now)
		if len(fields) == 0 {
			continue
		}
		o, n := old.obj.Clone(), now.obj.Clone()
		out = append(out, ObjectDetail{
			ID:        id,
			Kind:      ObjectChanged,
			Name:      objectDisplayName(old.obj, now.obj, id),
			Layer:     now.layer,
			OldLayer:  old.layer,
			Parent:    now.parent,
			OldParent: old.parent,
			Fields:    fields,
			Before:    &o,
			After:     &n,
		})
	}
	for _, id := range rightOrder {
		if _, existsLeft := left[id]; existsLeft {
			continue
		}
		o := right[id].obj.Clone()
		out = append(out, ObjectDetail{
			ID:     id,
			Kind:   ObjectAdded,
			Name:   objectDisplayName(nil, right[id].obj, id),
			Layer:  right[id].layer,
			Parent: right[id].parent,
			After:  &o,
		})
	}
	return out
}

// DiffSceneFields compares the scene-level fields of two scenes, such as name, size, camera, environment, inheritance, overrides, layerOverrides, tilemaps and connections, and reports the changed ones. Layers and their objects are not included: DiffObjectDetails compares objects, and a layer's own settings are not compared. It returns removed and changed fields in the first scene's document order, followed by added fields in the second scene's.
func DiffSceneFields(before, after *SceneDoc) []FieldChange {
	left, errLeft := sceneFieldsYAML(before)
	right, errRight := sceneFieldsYAML(after)
	if errLeft != nil || errRight != nil {
		return []FieldChange{{Path: "scene"}}
	}
	changes, err := DiffYAMLFields(left, right)
	if err != nil {
		return []FieldChange{{Path: "scene"}}
	}
	return changes
}

// DiffYAMLFields compares the leaf values of two YAML documents by their paths and reports the changed ones, for documents that use the scene format's YAML conventions without being a SceneDoc, such as the prefab files named *.prefab.yaml. Paths name nested mapping keys joined by "." and the entries of sequences of mappings or sequences by their 0-based index in brackets, and values are written in compact YAML form. It returns removed and changed leaves in the first document's order, followed by added leaves in the second document's order. Either document may be nil, which has no leaves. It returns an error when a document is not one valid YAML document.
func DiffYAMLFields(before, after []byte) ([]FieldChange, error) {
	left, err := collectYAMLLeaves(before)
	if err != nil {
		return nil, fmt.Errorf("sceneformat: diff YAML: %w", err)
	}
	right, err := collectYAMLLeaves(after)
	if err != nil {
		return nil, fmt.Errorf("sceneformat: diff YAML: %w", err)
	}
	return diffYAMLLeaves(left, right), nil
}

type detailedObject struct {
	layer  string
	parent string
	obj    *ObjectDoc
}

// flattenDetailedObjects indexes the objects of doc by ID and returns them in document order, recording each one's layer and parent ID.
func flattenDetailedObjects(doc *SceneDoc) (map[string]detailedObject, []string) {
	out := map[string]detailedObject{}
	if doc == nil {
		return out, nil
	}
	var order []string
	var walk func(layer, parent string, objs []ObjectDoc)
	walk = func(layer, parent string, objs []ObjectDoc) {
		for i := range objs {
			o := &objs[i]
			if o.ID != "" {
				if _, exists := out[o.ID]; !exists {
					order = append(order, o.ID)
				}
				out[o.ID] = detailedObject{layer: layer, parent: parent, obj: o}
			}
			walk(layer, o.ID, o.Children)
		}
	}
	for i := range doc.Layers {
		walk(doc.Layers[i].Name, "", doc.Layers[i].Objects)
	}
	return out, order
}

// objectFieldChanges returns the "layer" and "parent" moves of old to now and then the object's changed YAML fields, or nil when the object is the same.
func objectFieldChanges(old, now detailedObject) []FieldChange {
	var fields []FieldChange
	if old.layer != now.layer {
		fields = append(fields, FieldChange{Path: "layer", Before: stringPtr(old.layer), After: stringPtr(now.layer)})
	}
	if old.parent != now.parent {
		fields = append(fields, FieldChange{Path: "parent", Before: stringPtr(diffRootName(old.parent)), After: stringPtr(diffRootName(now.parent))})
	}
	beforeObj, afterObj := old.obj.Clone(), now.obj.Clone()
	beforeObj.Children, afterObj.Children = nil, nil
	before, beforeErr := yaml.Marshal(&beforeObj)
	after, afterErr := yaml.Marshal(&afterObj)
	if beforeErr != nil || afterErr != nil {
		return append(fields, FieldChange{Path: "object"})
	}
	beforeLeaves, err := collectYAMLLeaves(before)
	if err != nil {
		return append(fields, FieldChange{Path: "object"})
	}
	afterLeaves, err := collectYAMLLeaves(after)
	if err != nil {
		return append(fields, FieldChange{Path: "object"})
	}
	return append(fields, diffYAMLLeaves(beforeLeaves, afterLeaves)...)
}

// sceneFieldsYAML serializes the scene-level fields of doc, leaving out its layers and their objects.
func sceneFieldsYAML(doc *SceneDoc) ([]byte, error) {
	if doc == nil {
		return nil, nil
	}
	c := *doc
	c.Layers = nil
	return yaml.Marshal(&c)
}

// diffRootName names a top-level object's missing parent as "root" in a field change.
func diffRootName(id string) string {
	if id == "" {
		return "root"
	}
	return id
}

func objectDisplayName(before, after *ObjectDoc, id string) string {
	if after != nil && after.Name != "" {
		return after.Name
	}
	if before != nil && before.Name != "" {
		return before.Name
	}
	return id
}

func stringPtr(s string) *string { return &s }

// yamlLeaf is one scalar or sequence value of a YAML document with the path it is written at.
type yamlLeaf struct {
	path  string
	value string
}

// collectYAMLLeaves returns every leaf of data, a YAML document, in document order. Mapping values that are mappings are walked into with their keys, and so are sequences whose entries are mappings or sequences; any other value is one leaf whose compact form is its display value.
func collectYAMLLeaves(data []byte) ([]yamlLeaf, error) {
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, nil
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	var out []yamlLeaf
	var walk func(n *yaml.Node, prefix string)
	walk = func(n *yaml.Node, prefix string) {
		n = resolveYAMLNode(n)
		if n == nil {
			return
		}
		switch n.Kind {
		case yaml.DocumentNode:
			for _, c := range n.Content {
				walk(c, prefix)
			}
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				key := resolveYAMLNode(n.Content[i])
				if key == nil {
					continue
				}
				path := key.Value
				if prefix != "" {
					path = prefix + "." + key.Value
				}
				value := resolveYAMLNode(n.Content[i+1])
				if value != nil && (value.Kind == yaml.MappingNode || sequenceMappings(value)) {
					walk(value, path)
					continue
				}
				out = append(out, yamlLeaf{path: path, value: yamlNodeDisplay(value)})
			}
		case yaml.SequenceNode:
			for i, c := range n.Content {
				walk(c, fmt.Sprintf("%s[%d]", prefix, i))
			}
		default:
			out = append(out, yamlLeaf{path: prefix, value: yamlNodeDisplay(n)})
		}
	}
	walk(&root, "")
	return out, nil
}

// sequenceMappings reports whether n is a sequence whose entries are all mappings or sequences, which is walked by index rather than shown as one value.
func sequenceMappings(n *yaml.Node) bool {
	if n == nil || n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
		return false
	}
	for _, c := range n.Content {
		c = resolveYAMLNode(c)
		if c == nil || (c.Kind != yaml.MappingNode && c.Kind != yaml.SequenceNode) {
			return false
		}
	}
	return true
}

// resolveYAMLNode follows aliases until it finds the node they name, or returns nil for a nil or cyclic alias.
func resolveYAMLNode(n *yaml.Node) *yaml.Node {
	for depth := 0; n != nil && n.Kind == yaml.AliasNode; depth++ {
		if depth > 64 {
			return nil
		}
		n = n.Alias
	}
	return n
}

// yamlNodeDisplay formats n as one deterministic line: a scalar's value, a sequence as [a, b], and a mapping as {k: v}. Values that need quoting to stay one line are quoted as Go strings.
func yamlNodeDisplay(n *yaml.Node) string {
	n = resolveYAMLNode(n)
	if n == nil {
		return "null"
	}
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return "null"
		}
		return yamlScalarText(n.Value)
	case yaml.SequenceNode:
		parts := make([]string, len(n.Content))
		for i, c := range n.Content {
			parts[i] = yamlNodeDisplay(c)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case yaml.MappingNode:
		parts := make([]string, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := resolveYAMLNode(n.Content[i])
			if key == nil {
				continue
			}
			parts = append(parts, yamlScalarText(key.Value)+": "+yamlNodeDisplay(n.Content[i+1]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		return ""
	}
}

// yamlScalarText returns s as one line, quoting it when it is empty or holds characters that would break the line.
func yamlScalarText(s string) string {
	if s == "" || strings.ContainsAny(s, "\n\r\t") {
		return strconv.Quote(s)
	}
	return s
}

// diffYAMLLeaves compares two documents' leaves by path, returning the removed and changed leaves in before order and then the added leaves in after order.
func diffYAMLLeaves(before, after []yamlLeaf) []FieldChange {
	afterByPath := make(map[string]string, len(after))
	for _, l := range after {
		afterByPath[l.path] = l.value
	}
	beforeByPath := make(map[string]bool, len(before))
	var out []FieldChange
	for _, l := range before {
		beforeByPath[l.path] = true
		next, exists := afterByPath[l.path]
		switch {
		case !exists:
			out = append(out, FieldChange{Path: l.path, Before: stringPtr(l.value)})
		case next != l.value:
			out = append(out, FieldChange{Path: l.path, Before: stringPtr(l.value), After: stringPtr(next)})
		}
	}
	for _, l := range after {
		if !beforeByPath[l.path] {
			out = append(out, FieldChange{Path: l.path, After: stringPtr(l.value)})
		}
	}
	return out
}
