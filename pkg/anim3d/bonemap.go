package anim3d

import (
	"bytes"
	"errors"
	"io"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/internal/yamlzero"
	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// fixBoneMap is the fix a bone map load error gets when no more specific one applies.
const fixBoneMap = "write the bone map as YAML with type: boneMap, version: 1, a profile and bones mapping roles to the model's bone names"

// HumanoidBones names the standard humanoid profile.
var HumanoidBones = []string{"Hips", "Spine", "Chest", "Neck", "Head", "LeftUpperArm", "LeftLowerArm", "LeftHand", "RightUpperArm", "RightLowerArm", "RightHand", "LeftUpperLeg", "LeftLowerLeg", "LeftFoot", "RightUpperLeg", "RightLowerLeg", "RightFoot"}

// BoneMap maps the bones of a humanoid profile, by role name such as "Hips" or "LeftHand", to the bone names of one model's rig, so animations authored for the profile drive the model. It is a YAML file of type boneMap and version 1.
type BoneMap struct {
	Type    string            `yaml:"type"`
	Version int               `yaml:"version"`
	Profile string            `yaml:"profile"`
	Bones   map[string]string `yaml:"bones"`
}

// Validate reports an error unless the map has type boneMap and version 1 and every role and bone name is non-empty. Its errors are *loaderr.Error values naming the field at fault.
func (m BoneMap) Validate() error {
	if m.Type != "boneMap" {
		return loaderr.Errorf("type", "set type: boneMap", "anim3d: bone map requires type boneMap and version 1")
	}
	if m.Version != 1 {
		return loaderr.Errorf("version", "set version: 1", "anim3d: bone map requires type boneMap and version 1")
	}
	roles := make([]string, 0, len(m.Bones))
	for k := range m.Bones {
		roles = append(roles, k)
	}
	sort.Strings(roles)
	for _, k := range roles {
		if strings.TrimSpace(k) == "" || strings.TrimSpace(m.Bones[k]) == "" {
			return loaderr.Errorf(loaderr.Path("bones", k), "name both the role and the model's bone", "anim3d: bone map contains an empty name")
		}
	}
	return nil
}

// EncodeBoneMap validates m and writes it as canonical YAML with two-space indentation.
func EncodeBoneMap(m BoneMap) ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	if err := e.Encode(yamlzero.Clean(m)); err != nil {
		return nil, err
	}
	return b.Bytes(), e.Close()
}

// DecodeBoneMap reads a bone map from YAML, refusing unknown fields and a second document, and validates it. Its errors are *loaderr.Error values with the line and field at fault.
func DecodeBoneMap(data []byte) (BoneMap, error) {
	m, err := decodeBoneMap(data)
	if err != nil {
		return m, loaderr.Locate(err, "", data, fixBoneMap)
	}
	return m, nil
}

func decodeBoneMap(data []byte) (BoneMap, error) {
	var m BoneMap
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(&m); err != nil {
		if errors.Is(err, io.EOF) {
			return m, loaderr.Errorf("", fixBoneMap, "anim3d: empty bone map")
		}
		return m, err
	}
	var extra yaml.Node
	if err := d.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return m, err
		}
		return m, &loaderr.Error{Line: extra.Line, Column: extra.Column, Problem: "anim3d: unexpected second YAML document", Fix: "keep one YAML document in the bone map"}
	}
	return m, m.Validate()
}

// GuessBoneMap proposes a humanoid map from common suffixes and reports missing targets.
func GuessBoneMap(names []string) (BoneMap, []string) {
	m := BoneMap{Type: "boneMap", Version: 1, Profile: "humanoid", Bones: map[string]string{}}
	for _, role := range HumanoidBones {
		for _, n := range names {
			norm := strings.ToLower(strings.NewReplacer(":", "", "_", "", "-", "", " ", "").Replace(n))
			want := strings.ToLower(role)
			if strings.Contains(norm, want) || strings.Contains(norm, strings.ToLower(strings.TrimPrefix(role, "Left"))) && strings.Contains(strings.ToLower(role), "left") {
				m.Bones[role] = n
				break
			}
		}
	}
	var missing []string
	for _, r := range HumanoidBones {
		if m.Bones[r] == "" {
			missing = append(missing, r)
		}
	}
	sort.Strings(missing)
	return m, missing
}
