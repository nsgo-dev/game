package assetcheck

import (
	"fmt"
	"io/fs"
	"path"
	"strconv"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/l10n"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
)

type l10nIndex struct {
	tables int
	keys   map[string]bool
}

type sceneObjInfo struct {
	hasCamera bool
	hasPath3D bool
}

type sceneCutsceneInfo struct {
	version int
	is3D    bool
	objects map[string]sceneObjInfo
}

func cutsceneClipName(cl *cutscene.Clip, ci int) string {
	if cl.ID != "" {
		return cl.ID
	}
	if cl.Label != "" {
		return cl.Label
	}
	return fmt.Sprintf("#%d", ci)
}

// checkCutscene checks the cutscene file at p: that cutscene.Parse accepts it, that its referenced video/audio files and scene file exist, that its actor, camera, useCamera and Path3D object IDs exist and match the scene's 2D/3D kind, and that its dialogue line IDs exist in the project's localization string tables.
func (c *checker) checkCutscene(p string) {
	c.report.Cutscenes++
	data, ok := c.readFile(p)
	if !ok {
		return
	}
	doc, err := cutscene.Parse(data)
	if err != nil {
		c.yamlError(p, data, err)
		return
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		c.yamlError(p, data, err)
		return
	}
	lines := yamlLineCount(data)
	lineAt := func(steps ...string) int { return min(yamlLine(&root, steps), lines) }
	proj := c.projectRoot(path.Dir(p))

	if doc.EffectiveKind() == cutscene.KindVideo {
		if doc.Source != "" && !hasScheme(doc.Source) {
			c.fileRef(p, lineAt("source"), proj, doc.Source, "cutscene source")
		}
		return
	}

	var sInfo *sceneCutsceneInfo
	if doc.Scene != "" {
		if scenePath, ok := c.fileRef(p, lineAt("scene"), proj, doc.Scene, "cutscene scene"); ok {
			sInfo = c.loadSceneCutsceneInfo(scenePath, proj)
		}
	}

	checkClipDim := func(tIdx, cIdx string, cl *cutscene.Clip, ci int) {
		if sInfo == nil {
			return
		}
		clipName := cutsceneClipName(cl, ci)
		if cl.Action.Is3DOnly() {
			if sInfo.version < 4 {
				c.problem(p, lineAt("tracks", tIdx, "clips", cIdx, "action"), "cutscene clip %q: 3D action %q requires a version 4+ 3D scene, but %q is version %d", clipName, cl.Action, doc.Scene, sInfo.version)
			} else if !sInfo.is3D {
				c.problem(p, lineAt("tracks", tIdx, "clips", cIdx, "action"), "cutscene clip %q: 3D action %q cannot run in 2D scene %q", clipName, cl.Action, doc.Scene)
			}
		} else if cl.Action.Is2DOnly() && sInfo.is3D {
			c.problem(p, lineAt("tracks", tIdx, "clips", cIdx, "action"), "cutscene clip %q: 2D action %q cannot run in 3D scene %q", clipName, cl.Action, doc.Scene)
		}
	}

	var loc *l10nIndex
	for ti := range doc.Tracks {
		tr := &doc.Tracks[ti]
		tIdx := strconv.Itoa(ti)
		switch tr.Kind {
		case cutscene.TrackActor:
			if sInfo != nil {
				if _, ok := sInfo.objects[tr.Target]; !ok {
					c.problem(p, lineAt("tracks", tIdx, "target"), "cutscene actor target %q: scene %q has no object %q", tr.Target, doc.Scene, tr.Target)
				}
			}
			for ci := range tr.Clips {
				cl := &tr.Clips[ci]
				cIdx := strconv.Itoa(ci)
				checkClipDim(tIdx, cIdx, cl, ci)
				if cl.Path != "" && sInfo != nil {
					clipName := cutsceneClipName(cl, ci)
					obj, exists := sInfo.objects[cl.Path]
					if !exists {
						c.problem(p, lineAt("tracks", tIdx, "clips", cIdx, "path"), "cutscene clip %q: path %q: scene %q has no object %q", clipName, cl.Path, doc.Scene, cl.Path)
					} else if !obj.hasPath3D {
						c.problem(p, lineAt("tracks", tIdx, "clips", cIdx, "path"), "cutscene clip %q: path %q in scene %q is not a Path3D object", clipName, cl.Path, doc.Scene)
					}
				}
			}
		case cutscene.TrackCamera:
			for ci := range tr.Clips {
				cl := &tr.Clips[ci]
				cIdx := strconv.Itoa(ci)
				checkClipDim(tIdx, cIdx, cl, ci)
				if cl.Target != "" && sInfo != nil {
					obj, exists := sInfo.objects[cl.Target]
					if !exists {
						c.problem(p, lineAt("tracks", tIdx, "clips", cIdx, "target"), "cutscene camera target %q: scene %q has no object %q", cl.Target, doc.Scene, cl.Target)
					} else if cl.Action == cutscene.ActionUseCamera && !obj.hasCamera {
						c.problem(p, lineAt("tracks", tIdx, "clips", cIdx, "target"), "cutscene clip %q: useCamera target %q in scene %q is not a 3D camera object", cutsceneClipName(cl, ci), cl.Target, doc.Scene)
					}
				}
				if cl.Path != "" && sInfo != nil {
					clipName := cutsceneClipName(cl, ci)
					obj, exists := sInfo.objects[cl.Path]
					if !exists {
						c.problem(p, lineAt("tracks", tIdx, "clips", cIdx, "path"), "cutscene clip %q: path %q: scene %q has no object %q", clipName, cl.Path, doc.Scene, cl.Path)
					} else if !obj.hasPath3D {
						c.problem(p, lineAt("tracks", tIdx, "clips", cIdx, "path"), "cutscene clip %q: path %q in scene %q is not a Path3D object", clipName, cl.Path, doc.Scene)
					}
				}
			}
		case cutscene.TrackDialogue:
			if loc == nil {
				loc = c.l10nForProject(proj)
			}
			for ci := range tr.Clips {
				cl := &tr.Clips[ci]
				if !loc.keys[cl.Line] {
					line := lineAt("tracks", tIdx, "clips", strconv.Itoa(ci), "line")
					if loc.tables == 0 {
						c.problem(p, line, "dialogue line %q: no localization tables found in project", cl.Line)
					} else {
						c.problem(p, line, "dialogue line %q: not found in localization tables", cl.Line)
					}
				}
			}
		case cutscene.TrackSound, cutscene.TrackMusic:
			for ci := range tr.Clips {
				cl := &tr.Clips[ci]
				if !hasScheme(cl.Source) {
					c.fileRef(p, lineAt("tracks", tIdx, "clips", strconv.Itoa(ci), "source"), proj, cl.Source, "cutscene audio")
				}
			}
		}
	}
}

// loadSceneCutsceneInfo returns version, 2D/3D kind and object metadata for the scene at scenePath (resolving inherited and instanced scenes), or nil if the scene does not parse or resolve (which checkScene reports on the scene itself).
func (c *checker) loadSceneCutsceneInfo(scenePath, proj string) *sceneCutsceneInfo {
	if info, ok := c.sceneInfo[scenePath]; ok {
		return info
	}
	data, err := fs.ReadFile(c.fsys, scenePath)
	if err != nil {
		c.sceneInfo[scenePath] = nil
		return nil
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		c.sceneInfo[scenePath] = nil
		return nil
	}
	if doc.RefersToScenes() {
		projectFS := c.fsys
		if proj != "." {
			sub, err := fs.Sub(c.fsys, proj)
			if err != nil {
				c.sceneInfo[scenePath] = nil
				return nil
			}
			projectFS = sub
		}
		resolved, err := sceneformat.Resolve(doc, &sceneFiles{fsys: projectFS})
		if err != nil {
			c.sceneInfo[scenePath] = nil
			return nil
		}
		doc = resolved
	}
	objs := make(map[string]sceneObjInfo)
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			objs[o.ID] = sceneObjInfo{
				hasCamera: o.Camera != nil,
				hasPath3D: o.Path3D != nil,
			}
			return true
		})
	}
	info := &sceneCutsceneInfo{
		version: doc.Version,
		is3D:    cutscene.SceneIs3D(doc),
		objects: objs,
	}
	c.sceneInfo[scenePath] = info
	return info
}

// l10nForProject discovers and caches all YAML localization string tables (l10n.ParseYAML) under project root proj.
func (c *checker) l10nForProject(proj string) *l10nIndex {
	if idx, ok := c.l10nByRoot[proj]; ok {
		return idx
	}
	idx := &l10nIndex{keys: make(map[string]bool)}
	c.l10nByRoot[proj] = idx
	for _, p := range c.otherYAMLs {
		if c.projectRoot(path.Dir(p)) != proj {
			continue
		}
		data, err := fs.ReadFile(c.fsys, p)
		if err != nil {
			continue
		}
		if !looksLikeL10nStringTable(data) {
			continue
		}
		tbl, err := l10n.ParseYAML(data)
		if err != nil {
			continue
		}
		idx.tables++
		for k := range tbl.Strings {
			idx.keys[k] = true
		}
		for k := range tbl.Plurals {
			idx.keys[k] = true
		}
	}
	return idx
}

func looksLikeL10nStringTable(data []byte) bool {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return false
	}
	m := root.Content[0]
	if m.Kind != yaml.MappingNode {
		return false
	}
	hasVersion, hasLocale := false, false
	for i := 0; i+1 < len(m.Content); i += 2 {
		switch m.Content[i].Value {
		case "version":
			hasVersion = true
		case "locale":
			hasLocale = true
		}
	}
	return hasVersion && hasLocale
}
