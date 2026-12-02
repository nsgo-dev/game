package sceneformat

import (
	"slices"
	"strings"
)

// Strings returns a pointer to a copy of v for optional YAML string-slice fields such as ObjectOverride.Groups.
// Calling Strings() with no arguments returns a pointer to a non-nil empty slice so an override explicitly clears inherited groups.
func Strings(v ...string) *[]string {
	if len(v) == 0 {
		empty := []string{}
		return &empty
	}
	cp := slices.Clone(v)
	return &cp
}

// ValidGroupName reports whether name is a valid scene object group name:
// non-empty, starting with an ASCII letter (A-Z, a-z) or underscore (_),
// followed by ASCII letters, digits (0-9), underscores (_), or hyphens (-).
func ValidGroupName(name string) bool {
	if len(name) == 0 {
		return false
	}
	c0 := name[0]
	if !((c0 >= 'a' && c0 <= 'z') || (c0 >= 'A' && c0 <= 'Z') || c0 == '_') {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// canonicalGroupList returns a new sorted, deduplicated slice of group names, or nil if in is empty.
func canonicalGroupList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}

func cloneStringSlicePtr(in *[]string) *[]string {
	if in == nil {
		return nil
	}
	if len(*in) == 0 {
		empty := []string{}
		return &empty
	}
	cp := slices.Clone(*in)
	return &cp
}

func canonicalGroups(doc *SceneDoc) *SceneDoc {
	out := *doc
	out.Overrides = canonicalGroupOverrides(doc.Overrides)
	if doc.Layers != nil {
		out.Layers = make([]LayerDoc, len(doc.Layers))
		for i, l := range doc.Layers {
			l.Objects = canonicalGroupObjects(l.Objects)
			out.Layers[i] = l
		}
	}
	return &out
}

func canonicalGroupObjects(objs []ObjectDoc) []ObjectDoc {
	if objs == nil {
		return nil
	}
	out := make([]ObjectDoc, len(objs))
	for i := range objs {
		o := objs[i]
		if len(o.Groups) > 0 {
			o.Groups = canonicalGroupList(o.Groups)
		} else {
			o.Groups = nil
		}
		o.Overrides = canonicalGroupOverrides(o.Overrides)
		o.Children = canonicalGroupObjects(o.Children)
		out[i] = o
	}
	return out
}

func canonicalGroupOverrides(ovs map[string]ObjectOverride) map[string]ObjectOverride {
	if ovs == nil {
		return nil
	}
	out := make(map[string]ObjectOverride, len(ovs))
	for k, ov := range ovs {
		if ov.Groups != nil {
			if len(*ov.Groups) == 0 {
				empty := []string{}
				ov.Groups = &empty
			} else {
				norm := canonicalGroupList(*ov.Groups)
				ov.Groups = &norm
			}
		}
		out[k] = ov
	}
	return out
}

func (s *BuiltScene) addObjectGroups(bo *BuiltObject) {
	if s == nil || bo == nil || bo.Doc == nil || len(bo.Doc.Groups) == 0 {
		return
	}
	if s.groups == nil {
		s.groups = make(map[string][]*BuiltObject)
	}
	for _, g := range bo.Doc.Groups {
		if g == "" {
			continue
		}
		list := s.groups[g]
		if len(list) > 0 && list[len(list)-1] == bo {
			continue
		}
		s.groups[g] = append(list, bo)
	}
}

func (s *BuiltScene) removeObjectGroups(bo *BuiltObject) {
	if s == nil || bo == nil || bo.Doc == nil || len(bo.Doc.Groups) == 0 || len(s.groups) == 0 {
		return
	}
	for _, g := range bo.Doc.Groups {
		if list, ok := s.groups[g]; ok && len(list) > 0 {
			s.groups[g] = removeBuiltObjectCompact(list, bo)
		}
	}
}

// InGroup returns all live built objects in s that belong to group, in deterministic build order
// (layer draw order and depth-first document order, with runtime-instanced objects appended in instantiation order).
//
// When no member of group is pending deferred free, InGroup reads the scene's per-group index
// directly and performs zero heap allocations. Callers must not modify the returned slice.
func (s *BuiltScene) InGroup(group string) []*BuiltObject {
	if s == nil || group == "" || len(s.groups) == 0 {
		return nil
	}
	list := s.groups[group]
	if len(list) == 0 {
		return nil
	}
	if len(s.pendingFrees) == 0 {
		return list[:len(list):len(list)]
	}
	hasDead := false
	for _, bo := range list {
		if bo == nil || bo.isDead() {
			hasDead = true
			break
		}
	}
	if !hasDead {
		return list[:len(list):len(list)]
	}
	out := make([]*BuiltObject, 0, len(list)-1)
	for _, bo := range list {
		if bo != nil && !bo.isDead() {
			out = append(out, bo)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out[:len(out):len(out)]
}

// Find resolves a slash-separated path relative to o (such as "body/sprite" or "Body/Sprite")
// and returns the matching live descendant (or ancestor via "..", or o itself via "."),
// or nil if no live object matches.
//
// Each path segment matches direct children in priority order: exact ID, local ID suffix
// after the last '/' (so instanced children such as "enemy_1/body" match "body"), then
// display Name (Doc.Name). Find performs zero heap allocations.
func (o *BuiltObject) Find(path string) *BuiltObject {
	if o == nil || o.isDead() || path == "" {
		return nil
	}
	cur := o
	rest := path
	for {
		var seg string
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			seg = rest[:i]
			rest = rest[i+1:]
			if seg == "" || rest == "" {
				return nil
			}
		} else {
			seg = rest
			rest = ""
		}
		switch seg {
		case ".":
			// stay on cur
		case "..":
			cur = cur.Parent
			if cur == nil || cur.isDead() {
				return nil
			}
		default:
			cur = findChildSegment(cur, seg)
			if cur == nil {
				return nil
			}
		}
		if rest == "" {
			return cur
		}
	}
}

func findChildSegment(parent *BuiltObject, seg string) *BuiltObject {
	var byLocal, byName *BuiltObject
	for _, c := range parent.Children {
		if c == nil || c.isDead() {
			continue
		}
		if c.ID == seg {
			return c
		}
		if byLocal == nil && localObjectID(c.ID) == seg {
			byLocal = c
		}
		if byName == nil && c.Doc != nil && c.Doc.Name == seg {
			byName = c
		}
	}
	if byLocal != nil {
		return byLocal
	}
	return byName
}

func localObjectID(id string) string {
	if i := strings.LastIndexByte(id, '/'); i >= 0 {
		return id[i+1:]
	}
	return id
}
