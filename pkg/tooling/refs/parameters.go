package refs

import (
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// sceneParameterDeclRefs scans SceneDoc.Parameters for asset-typed defaults and object bindings.
func (p *Project) sceneParameterDeclRefs(f *File, paramsNode *yaml.Node) {
	for _, param := range items(paramsNode) {
		nameNode := field(param, "name")
		typeNode := field(param, "type")
		paramName := ""
		if nameNode != nil && nameNode.Kind == yaml.ScalarNode {
			paramName = nameNode.Value
		}
		if typeNode != nil && typeNode.Kind == yaml.ScalarNode && typeNode.Value == "asset" {
			p.ref(f, field(param, "default"), FieldParameterAsset)
		}
		for _, bind := range items(field(param, "bind")) {
			objNode := field(bind, "object")
			if objNode == nil || objNode.Kind != yaml.ScalarNode || objNode.Value == "" {
				continue
			}
			ref := ParameterBindRef{
				File:      f.Path,
				Line:      objNode.Line,
				Column:    objNode.Column,
				Parameter: paramName,
				Object:    objNode.Value,
			}
			if n := field(bind, "component"); n != nil && n.Kind == yaml.ScalarNode {
				ref.Component = n.Value
			}
			if n := field(bind, "property"); n != nil && n.Kind == yaml.ScalarNode {
				ref.Property = n.Value
			}
			if n := field(bind, "field"); n != nil && n.Kind == yaml.ScalarNode {
				ref.Field = n.Value
			}
			if s, err := yamlSpan(f.data, f.starts, objNode); err == nil {
				ref.span = s
			} else {
				ref.span = span{start: -1}
			}
			p.ParameterBinds = append(p.ParameterBinds, ref)
		}
	}
}

// scanSceneParameterValues resolves asset-typed parameter values passed on instancing objects
// (ObjectDoc.Parameters) and inheriting scenes (SceneDoc.ParameterValues) into Project.Refs.
func (p *Project) scanSceneParameterValues() {
	assetParams := make(map[string]map[string]bool)
	var collect func(scenePath string, seen map[string]bool) map[string]bool
	collect = func(scenePath string, seen map[string]bool) map[string]bool {
		if m, ok := assetParams[scenePath]; ok {
			return m
		}
		if seen[scenePath] {
			return nil
		}
		f, ok := p.files[scenePath]
		if !ok || f.Kind != KindScene || f.doc == nil {
			return nil
		}
		seen[scenePath] = true
		out := make(map[string]bool)
		if inh := field(f.doc, "inherits"); inh != nil && inh.Kind == yaml.ScalarNode && validPath(inh.Value) {
			basePath := path.Join(f.Root, inh.Value)
			for k := range collect(basePath, seen) {
				out[k] = true
			}
		}
		for _, param := range items(field(f.doc, "parameters")) {
			nameNode := field(param, "name")
			typeNode := field(param, "type")
			if nameNode == nil || nameNode.Kind != yaml.ScalarNode || nameNode.Value == "" {
				continue
			}
			if typeNode != nil && typeNode.Kind == yaml.ScalarNode && typeNode.Value == "asset" {
				out[nameNode.Value] = true
			} else {
				delete(out, nameNode.Value)
			}
		}
		assetParams[scenePath] = out
		return out
	}

	for _, f := range p.Files {
		if f.Kind != KindScene || f.doc == nil {
			continue
		}
		if inh := field(f.doc, "inherits"); inh != nil && inh.Kind == yaml.ScalarNode && validPath(inh.Value) {
			target := path.Join(f.Root, inh.Value)
			if ap := collect(target, map[string]bool{}); len(ap) > 0 {
				for _, kv := range pairs(field(f.doc, "parameterValues")) {
					if kv[0] != nil && kv[0].Kind == yaml.ScalarNode && ap[kv[0].Value] {
						p.ref(f, kv[1], FieldParameterAsset)
					}
				}
			}
		}
		for _, l := range items(field(f.doc, "layers")) {
			p.scanObjectParameterValues(f, field(l, "objects"), collect, 0)
		}
	}
}

func (p *Project) scanObjectParameterValues(f *File, objs *yaml.Node, collect func(string, map[string]bool) map[string]bool, depth int) {
	if depth > maxDepth {
		return
	}
	for _, o := range items(objs) {
		if sc := field(o, "scene"); sc != nil && sc.Kind == yaml.ScalarNode && validPath(sc.Value) {
			target := path.Join(f.Root, sc.Value)
			if ap := collect(target, map[string]bool{}); len(ap) > 0 {
				for _, kv := range pairs(field(o, "parameters")) {
					if kv[0] != nil && kv[0].Kind == yaml.ScalarNode && ap[kv[0].Value] {
						p.ref(f, kv[1], FieldParameterAsset)
					}
				}
			}
		}
		p.scanObjectParameterValues(f, field(o, "children"), collect, depth+1)
	}
}

// ParameterBindUsages returns every parameter binding in scenePath that targets objectID
// (or an instanced child prefixed by objectID+"/"), in line order.
func (p *Project) ParameterBindUsages(scenePath, objectID string) []ParameterBindRef {
	var out []ParameterBindRef
	for _, b := range p.ParameterBinds {
		if b.File == scenePath && (b.Object == objectID || strings.HasPrefix(b.Object, objectID+"/")) {
			out = append(out, b)
		}
	}
	return out
}

// BrokenParameterBinds returns every parameter binding in the scanned project whose bound
// object ID is absent from the declaring scene's local objects (excluding scenes that inherit
// a base scene or instance prefixes that may supply the object after resolution).
func (p *Project) BrokenParameterBinds() []ParameterBindRef {
	var broken []ParameterBindRef
	for _, f := range p.Files {
		if f.Kind != KindScene || f.doc == nil {
			continue
		}
		if inh := field(f.doc, "inherits"); inh != nil && inh.Kind == yaml.ScalarNode && inh.Value != "" {
			continue
		}
		objs := make(map[string]bool)
		var prefixes []string
		collectSceneObjectIDs(f.doc, objs, &prefixes)
		for _, b := range p.ParameterBinds {
			if b.File != f.Path {
				continue
			}
			if objs[b.Object] {
				continue
			}
			matchedPrefix := false
			for _, pfx := range prefixes {
				if strings.HasPrefix(b.Object, pfx) {
					matchedPrefix = true
					break
				}
			}
			if !matchedPrefix {
				broken = append(broken, b)
			}
		}
	}
	return broken
}

func collectSceneObjectIDs(doc *yaml.Node, objs map[string]bool, prefixes *[]string) {
	var walk func(node *yaml.Node, depth int)
	walk = func(node *yaml.Node, depth int) {
		if depth > maxDepth {
			return
		}
		for _, o := range items(node) {
			if id := field(o, "id"); id != nil && id.Kind == yaml.ScalarNode && id.Value != "" {
				objs[id.Value] = true
				if sc := field(o, "scene"); sc != nil && sc.Kind == yaml.ScalarNode && sc.Value != "" {
					*prefixes = append(*prefixes, id.Value+"/")
				}
			}
			walk(field(o, "children"), depth+1)
		}
	}
	for _, l := range items(field(doc, "layers")) {
		walk(field(l, "objects"), 0)
	}
}

// PlanRenameSceneObject plans renaming object fromID to toID inside scenePath, rewriting the
// object's id, every parameter binding targeting it, and any connections referencing it in place
// while preserving comments and formatting.
func PlanRenameSceneObject(fsys fs.FS, scenePath, fromID, toID string) (*Plan, error) {
	if fromID == "" || strings.TrimSpace(fromID) != fromID {
		return nil, fmt.Errorf("refs: object id %q must be non-empty without surrounding spaces", fromID)
	}
	if toID == "" || strings.TrimSpace(toID) != toID {
		return nil, fmt.Errorf("refs: object id %q must be non-empty without surrounding spaces", toID)
	}
	if fromID == toID {
		return nil, fmt.Errorf("refs: object id is already %q", toID)
	}
	p, err := Scan(fsys)
	if err != nil {
		return nil, err
	}
	f, ok := p.files[scenePath]
	if !ok || f.Kind != KindScene || f.doc == nil {
		return nil, fmt.Errorf("refs: scene %q not found", scenePath)
	}

	var idNode *yaml.Node
	instancing := false
	var walkFind func(node *yaml.Node, depth int)
	walkFind = func(node *yaml.Node, depth int) {
		if depth > maxDepth {
			return
		}
		for _, o := range items(node) {
			if id := field(o, "id"); id != nil && id.Kind == yaml.ScalarNode {
				if id.Value == fromID {
					idNode = id
					if sc := field(o, "scene"); sc != nil && sc.Kind == yaml.ScalarNode && sc.Value != "" {
						instancing = true
					}
				}
			}
			walkFind(field(o, "children"), depth+1)
		}
	}
	objs := make(map[string]bool)
	var prefixes []string
	collectSceneObjectIDs(f.doc, objs, &prefixes)
	if !objs[fromID] {
		return nil, fmt.Errorf("refs: scene %q has no object %q", scenePath, fromID)
	}
	if objs[toID] {
		return nil, fmt.Errorf("refs: scene %q already has an object %q", scenePath, toID)
	}
	for _, l := range items(field(f.doc, "layers")) {
		walkFind(field(l, "objects"), 0)
	}
	if idNode == nil {
		return nil, fmt.Errorf("refs: scene %q has no object %q", scenePath, fromID)
	}

	var fileEdits []edit
	seen := make(map[int]bool)
	addSpanEdit := func(s span, newVal string, line int, what string) error {
		if s.start < 0 {
			return fmt.Errorf("refs: %s:%d: %s is not written as a single-line scalar, so it cannot be rewritten in place", scenePath, line, what)
		}
		if seen[s.start] {
			return nil
		}
		seen[s.start] = true
		fileEdits = append(fileEdits, edit{s.start, s.end, formatValue(s.syntax, newVal)})
		return nil
	}

	if s, err := yamlSpan(f.data, f.starts, idNode); err == nil {
		if err := addSpanEdit(s, toID, idNode.Line, "object id"); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("refs: %s:%d: object id %q cannot be rewritten in place", scenePath, idNode.Line, fromID)
	}

	plan := &Plan{}
	renameTarget := func(val string) (string, bool) {
		if val == fromID {
			return toID, true
		}
		if instancing && strings.HasPrefix(val, fromID+"/") {
			return toID + val[len(fromID):], true
		}
		return val, false
	}

	for _, b := range p.ParameterBinds {
		if b.File != scenePath {
			continue
		}
		next, changed := renameTarget(b.Object)
		if !changed {
			continue
		}
		if err := addSpanEdit(b.span, next, b.Line, FieldParameterBind); err != nil {
			return nil, err
		}
		plan.UpdatedParameterBinds = append(plan.UpdatedParameterBinds, b)
	}

	for _, conn := range items(field(f.doc, "connections")) {
		for _, key := range []string{"from", "to"} {
			n := field(conn, key)
			if n == nil || n.Kind != yaml.ScalarNode {
				continue
			}
			if next, changed := renameTarget(n.Value); changed {
				if s, err := yamlSpan(f.data, f.starts, n); err == nil {
					if err := addSpanEdit(s, next, n.Line, "connection "+key); err != nil {
						return nil, err
					}
				}
			}
		}
	}

	data := applyEdits(f.data, fileEdits)
	plan.Writes = append(plan.Writes, Write{Path: scenePath, Data: data})
	slices.SortFunc(plan.UpdatedParameterBinds, func(a, b ParameterBindRef) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
	return plan, nil
}
