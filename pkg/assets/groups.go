package assets

import (
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

const assetGroupsVersion = 1

// GroupsSchemaURL is where the JSON Schema of version 1 asset group manifests is published.
const GroupsSchemaURL = "https://nsgo.games/schemas/assets-groups.v1.json"

// GroupsSchemaComment is the first line EncodeGroups writes so YAML editors can validate manifests.
const GroupsSchemaComment = "# yaml-language-server: $schema=" + GroupsSchemaURL

// GroupsFile is the versioned manifest of asset groups and their labels.
type GroupsFile struct {
	Version int              `yaml:"version" schema:"required"`
	Groups  []AssetGroupSpec `yaml:"groups" schema:"required,minItems=1"`
}

// AssetGroupSpec names one group and its relative include and exclude globs.
type AssetGroupSpec struct {
	Name    string   `yaml:"name" schema:"required,minLength=1"`
	Include []string `yaml:"include,omitempty,flow" schema:"required,minItems=1"`
	Exclude []string `yaml:"exclude,omitempty,flow"`
	Labels  []string `yaml:"labels,omitempty,flow"`
}

// ParseGroups decodes and validates a version 1 asset groups manifest.
func ParseGroups(data []byte) (*GroupsFile, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", "write version: 1 and at least one group", "assets: empty groups manifest")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f GroupsFile
	if err := dec.Decode(&f); err != nil {
		return nil, loaderr.Locate(fmt.Errorf("assets: decode groups: %w", err), "", data, "write a version 1 asset groups manifest")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, loaderr.Errorf("", "keep one YAML document in the groups manifest", "assets: unexpected trailing YAML document")
		}
		return nil, loaderr.Locate(fmt.Errorf("assets: decode groups: %w", err), "", data, "keep one YAML document in the groups manifest")
	}
	if err := validateGroups(&f); err != nil {
		return nil, loaderr.Locate(err, "", data, "write a valid asset groups manifest")
	}
	return &f, nil
}

// EncodeGroups validates f and writes deterministic two-space YAML.
func EncodeGroups(f *GroupsFile) ([]byte, error) {
	if err := validateGroups(f); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(f); err != nil {
		_ = enc.Close()
		return nil, fmt.Errorf("assets: encode groups: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("assets: encode groups: %w", err)
	}
	return buf.Bytes(), nil
}

func validateGroups(f *GroupsFile) error {
	if f == nil {
		return loaderr.Errorf("", "write a groups manifest", "assets: nil groups manifest")
	}
	if f.Version != assetGroupsVersion {
		return loaderr.Errorf("version", "set version to 1", "assets: unsupported groups version %d", f.Version)
	}
	if len(f.Groups) == 0 {
		return loaderr.Errorf("groups", "add at least one group", "assets: groups manifest has no groups")
	}
	seen := make(map[string]bool, len(f.Groups))
	for i := range f.Groups {
		g := &f.Groups[i]
		base := loaderr.Path("groups", i)
		if strings.TrimSpace(g.Name) == "" {
			return loaderr.Errorf(loaderr.Join(base, "name"), "give the group a non-empty name", "assets: group has no name")
		}
		if seen[g.Name] {
			return loaderr.Errorf(loaderr.Join(base, "name"), "give each group a unique name", "assets: duplicate group %q", g.Name)
		}
		seen[g.Name] = true
		if len(g.Include) == 0 {
			return loaderr.Errorf(loaderr.Join(base, "include"), "add at least one include glob", "assets: group %q has no include globs", g.Name)
		}
		for _, field := range []struct {
			name string
			list []string
		}{{"include", g.Include}, {"exclude", g.Exclude}} {
			for j, pattern := range field.list {
				p := loaderr.Join(loaderr.Join(base, field.name), j)
				clean := path.Clean(pattern)
				if pattern == "" || path.IsAbs(pattern) || clean == ".." || strings.HasPrefix(clean, "../") {
					return loaderr.Errorf(p, "use a non-empty relative asset glob", "assets: group %q has invalid %s glob %q", g.Name, field.name, pattern)
				}
				if _, err := path.Match(pattern, "asset"); err != nil {
					return loaderr.Errorf(p, "write a valid path glob", "assets: group %q has malformed glob %q: %v", g.Name, pattern, err)
				}
			}
		}
		labels := make(map[string]bool, len(g.Labels))
		for j, label := range g.Labels {
			p := loaderr.Join(loaderr.Join(base, "labels"), j)
			if strings.TrimSpace(label) == "" {
				return loaderr.Errorf(p, "write a non-empty label", "assets: group %q has an empty label", g.Name)
			}
			if labels[label] {
				return loaderr.Errorf(p, "list each label once", "assets: group %q repeats label %q", g.Name, label)
			}
			labels[label] = true
		}
	}
	return nil
}
