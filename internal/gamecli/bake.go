package gamecli

import (
	"flag"
	"fmt"
	"os"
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

func defineBake(a *app, fs *flag.FlagSet) func() error {
	inArg := inFlag(fs, "", "project directory from which the scene's paths start (defaults to the nearest directory at or above the working directory holding game.yaml, nsgo.yaml or go.mod)")
	outArg := outFlag(fs, "", "output .glb `file` to write (defaults to <object>.glb beside the scene)")

	return func() error {
		if fs.NArg() == 0 {
			return usagef("expected one of %s", strings.Join(bakeVerbs, ", "))
		}
		verb, args := fs.Arg(0), fs.Args()[1:]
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
		if _, err := projectPath(dir, scenePath); err != nil {
			return err
		}
		data, err := os.ReadFile(scenePath)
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

		fsys := os.DirFS(dir)
		resolved := doc
		if doc.RefersToScenes() {
			resolved, err = sceneformat.Resolve(doc, sceneformat.FSScenes{FS: fsys})
			if err != nil {
				return fmt.Errorf("%s: %w", scenePath, err)
			}
		}

		outPath := strings.TrimSpace(*outArg)
		if outPath == "" {
			outPath = filepath.Join(filepath.Dir(scenePath), objectID+".glb")
		}
		relModel, err := projectPath(dir, outPath)
		if err != nil {
			return err
		}
		if !strings.HasSuffix(strings.ToLower(relModel), ".glb") {
			return usagef("-out %q must end with .glb", outPath)
		}

		glb, tris, err := scenemodel.BakeCSG(resolved, objectID, scenemodel.NewAssets(fsys))
		if err != nil {
			return fmt.Errorf("%s: %w", scenePath, err)
		}

		if d := filepath.Dir(outPath); d != "." {
			if err := os.MkdirAll(d, 0o755); err != nil {
				return err
			}
		}
		if err := os.WriteFile(outPath, glb, 0o644); err != nil {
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
		if err := os.WriteFile(scenePath, encoded, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "%s: %d triangles; updated %s\n", outPath, tris, scenePath)
		return nil
	}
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
