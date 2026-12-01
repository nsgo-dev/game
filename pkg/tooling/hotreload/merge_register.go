package hotreload

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:     "shader_material",
		Priority: 15,
		Patterns: []string{"*.material.yaml", "*.material.yml"},
		MatchContent: func(root map[string]any) bool {
			if _, hasType := root["type"]; hasType {
				return false
			}
			_, hasShader := root["shader"]
			return hasShader
		},
		MapItemPaths: []string{"uniforms", "textures"},
		Canonicalize: func(data []byte) ([]byte, error) {
			m, err := ParseMaterial(data)
			if err != nil {
				return nil, err
			}
			return EncodeMaterial(m)
		},
	})
}
