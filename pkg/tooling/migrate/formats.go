package migrate

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
)

// ResolvePlugin returns the Go module path of the plugin a version 1 game.yaml names under editor.plugins; name is the game.yaml's name as passed to Registry.Migrate.
type ResolvePlugin func(name, plugin string) (string, error)

// Builtin returns a registry of the engine's formats that `game migrate` upgrades: Project, Scene and Cutscene. resolve is passed to Project.
func Builtin(resolve ResolvePlugin) (*Registry, error) {
	return NewRegistry(Project(resolve), Scene(), Cutscene())
}

func hasSuffix(name string, suffixes ...string) bool {
	lower := strings.ToLower(name)
	for _, s := range suffixes {
		if strings.HasSuffix(lower, s) {
			return true
		}
	}
	return false
}

// Scene is the scene file format of package sceneformat, in files named *.scene.yaml or *.scene.yml. Each version from 2 to 4 only added fields, so its steps change nothing but the version.
func Scene() Format {
	return Format{
		Name:    "scene",
		Match:   func(name string) bool { return hasSuffix(name, ".scene.yaml", ".scene.yml") },
		Current: sceneformat.CurrentVersion,
		Steps:   []Step{{From: 1, To: 2}, {From: 2, To: 3}, {From: 3, To: 4}},
		Canonical: func(data []byte) ([]byte, error) {
			doc, err := sceneformat.Parse(data)
			if err != nil {
				return nil, err
			}
			return sceneformat.Encode(doc)
		},
	}
}

// Cutscene is the cutscene file format of package cutscene, in files named *.cutscene.yaml or *.cutscene.yml. Version 2 only added timeline cutscenes, so a version 1 video cutscene changes nothing but its version.
func Cutscene() Format {
	return Format{
		Name:    "cutscene",
		Match:   func(name string) bool { return hasSuffix(name, ".cutscene.yaml", ".cutscene.yml") },
		Current: cutscene.CurrentVersion,
		Steps:   []Step{{From: 1, To: 2}},
		Canonical: func(data []byte) ([]byte, error) {
			c, err := cutscene.Parse(data)
			if err != nil {
				return nil, err
			}
			return cutscene.Encode(c)
		},
	}
}

// Project is the project file format of package project, in files named game.yaml. Its step from version 1 to 2 removes the editor section and lists each plugin named under editor.plugins in a top-level plugins list with the module resolve returns for it.
func Project(resolve ResolvePlugin) Format {
	return Format{
		Name:    "project",
		Match:   func(name string) bool { return path.Base(name) == project.FileName },
		Current: project.CurrentVersion,
		Steps: []Step{{From: 1, To: 2, Apply: func(f *File) error {
			return projectVersion1To2(f, resolve)
		}}},
		Canonical: func(data []byte) ([]byte, error) {
			p, err := project.Parse(data)
			if err != nil {
				return nil, err
			}
			return project.Encode(p)
		},
	}
}

func projectVersion1To2(f *File, resolve ResolvePlugin) error {
	if f.Get("plugins") != nil {
		return errors.New("game.yaml version 1 must not declare top-level plugins")
	}
	var plugins []string
	if ed := f.Get("editor"); ed != nil {
		if ed.Tag != "!!null" {
			var buf bytes.Buffer
			enc := yaml.NewEncoder(&buf)
			if err := enc.Encode(ed); err != nil {
				return fmt.Errorf("editor section: %w", err)
			}
			if err := enc.Close(); err != nil {
				return fmt.Errorf("editor section: %w", err)
			}
			var v1 project.EditorVersion1
			dec := yaml.NewDecoder(&buf)
			dec.KnownFields(true)
			if err := dec.Decode(&v1); err != nil {
				return fmt.Errorf("editor section: %w", err)
			}
			plugins = v1.Plugins
		}
		f.Delete("editor")
	}
	if len(plugins) == 0 {
		return nil
	}
	if resolve == nil {
		return errors.New("editor.plugins needs a plugin module resolver")
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, name := range plugins {
		mod, err := resolve(f.Name, name)
		if err != nil {
			return fmt.Errorf("resolve module for plugin %q: %w", name, err)
		}
		seq.Content = append(seq.Content, &yaml.Node{
			Kind: yaml.MappingNode,
			Tag:  "!!map",
			Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Tag: "!!str", Value: "name"},
				{Kind: yaml.ScalarNode, Tag: "!!str", Value: name},
				{Kind: yaml.ScalarNode, Tag: "!!str", Value: "module"},
				{Kind: yaml.ScalarNode, Tag: "!!str", Value: mod},
			},
		})
	}
	f.Set("plugins", seq)
	return nil
}
