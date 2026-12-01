package gamecli

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

var bakeVerbs = []string{"csg"}

// bakeCommand bakes scene-authored procedural geometry (such as CSG blockouts) into static asset files and updates the scene.
var bakeCommand = &command{
	name:    "bake",
	args:    "csg <scene.yaml> <object>",
	summary: "Bake a scene CSG subtree into a .glb model and replace the CSG subtree with a model object",
	define:  defineBake,
	complete: map[string]completion{
		"": oneOf(bakeVerbs...),
	},
}

func defineBake(a *app, fsFlags *flag.FlagSet) func() error {
	inArg := inFlag(fsFlags, "", "project directory from which the scene's paths start (defaults to the nearest directory at or above the working directory holding game.yaml, nsgo.yaml or go.mod)")
	outArg := outFlag(fsFlags, "", "output .glb `file` to write (defaults to <object>.glb beside the scene)")

	return func() error {
		if fsFlags.NArg() == 0 {
			return usagef("expected one of %s", strings.Join(bakeVerbs, ", "))
		}
		verb, args := fsFlags.Arg(0), fsFlags.Args()[1:]
		if !slices.Contains(bakeVerbs, verb) {
			return usagef("unknown verb %q; use %s", verb, strings.Join(bakeVerbs, ", "))
		}
		for _, arg := range args {
			if strings.HasPrefix(arg, "-") {
				return usagef("%s after %s: flags go before the verb, as in game bake -out out.glb %s", arg, verb, verb)
			}
		}
		if len(args) != 2 {
			return usagef("bake csg requires <scene.yaml> <object>, got %d arguments", len(args))
		}
		scenePath, objectID := args[0], args[1]

		dir, err := projectDir(*inArg)
		if err != nil {
			return err
		}
		relScene, err := projectPath(dir, scenePath)
		if err != nil {
			return err
		}
		if !fs.ValidPath(relScene) {
			return fmt.Errorf("invalid scene path %q", scenePath)
		}

		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()

		data, err := root.ReadFile(relScene)
		if err != nil {
			return err
		}
		doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: scenePath})
		if err != nil {
			return err
		}
		target := findSceneObject(doc, objectID)
		if target == nil {
			return fmt.Errorf("%s: object %q not found", scenePath, objectID)
		}
		if target.CSG == nil {
			return fmt.Errorf("%s: object %q has no csg block", scenePath, objectID)
		}

		fsys := root.FS()
		resolved := doc
		if doc.RefersToScenes() {
			resolved, err = sceneformat.Resolve(doc, sceneformat.FSScenes{FS: fsys})
			if err != nil {
				return fmt.Errorf("%s: %w", scenePath, err)
			}
		}

		outPath := strings.TrimSpace(*outArg)
		var relModel string
		if outPath == "" {
			if objectID == "" || objectID == "." || objectID == ".." || strings.ContainsAny(objectID, "/\\") {
				return usagef("object ID %q cannot be used as a default .glb file name; pass -out", objectID)
			}
			relModel = path.Join(path.Dir(relScene), objectID+".glb")
			outPath = filepath.Join(filepath.Dir(scenePath), objectID+".glb")
		} else {
			relModel, err = projectPath(dir, outPath)
			if err != nil {
				return err
			}
		}
		if !fs.ValidPath(relModel) {
			return fmt.Errorf("invalid output path %q", outPath)
		}
		if !strings.HasSuffix(strings.ToLower(relModel), ".glb") {
			return usagef("-out %q must end with .glb", outPath)
		}

		glb, tris, err := scenemodel.BakeCSG(resolved, objectID, scenemodel.NewAssets(fsys))
		if err != nil {
			return fmt.Errorf("%s: %w", scenePath, err)
		}

		if err := writeRootFileAtomic(root, relModel, glb, 0o644); err != nil {
			return err
		}

		// Replace the CSG subtree with a model: reference, preserving any non-CSG children.
		target.CSG = nil
		target.Model = relModel
		target.Children = stripCSGChildren(target.Children)

		encoded, err := sceneformat.Encode(doc)
		if err != nil {
			return fmt.Errorf("%s: encode baked scene: %w", scenePath, err)
		}
		scenePerm := os.FileMode(0o644)
		if info, statErr := root.Stat(relScene); statErr == nil {
			scenePerm = info.Mode().Perm()
		}
		if err := writeRootFileAtomic(root, relScene, encoded, scenePerm); err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "%s: %d triangles; updated %s\n", outPath, tris, scenePath)
		return nil
	}
}

// writeRootFileAtomic writes data to rel inside root via a sibling temporary
// file and atomic rename, ensuring parent directories exist within root.
func writeRootFileAtomic(root *os.Root, rel string, data []byte, perm os.FileMode) (err error) {
	if !fs.ValidPath(rel) {
		return fmt.Errorf("invalid project path %q", rel)
	}
	dir := path.Dir(rel)
	if dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	tmpRel := path.Join(dir, "."+path.Base(rel)+".tmp-"+hex.EncodeToString(suffix[:]))
	f, err := root.OpenFile(tmpRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, root.Remove(tmpRel))
		}
	}()
	_, werr := f.Write(data)
	if cerr := f.Close(); werr != nil || cerr != nil {
		return errors.Join(werr, cerr)
	}
	return root.Rename(tmpRel, rel)
}

func findSceneObject(doc *sceneformat.SceneDoc, id string) *sceneformat.ObjectDoc {
	var found *sceneformat.ObjectDoc
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if o.ID == id {
				found = o
				return false
			}
			return true
		})
		if found != nil {
			return found
		}
	}
	return nil
}

func stripCSGChildren(children []sceneformat.ObjectDoc) []sceneformat.ObjectDoc {
	var kept []sceneformat.ObjectDoc
	for _, ch := range children {
		if ch.CSG != nil {
			continue
		}
		kept = append(kept, ch)
	}
	return kept
}
