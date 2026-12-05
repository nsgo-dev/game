package gltf

import (
	"strings"
	"testing"
)

func TestLoadKHRLightsPunctual(t *testing.T) {
	data := []byte(`{"asset":{"version":"2.0"},"extensionsRequired":["KHR_lights_punctual"],"extensions":{"KHR_lights_punctual":{"lights":[{"name":"sun","type":"directional"},{"type":"point","color":[0.2,0.4,0.8],"intensity":3,"range":5},{"type":"spot","spot":{"innerConeAngle":0.1,"outerConeAngle":0.6}}]}},"nodes":[{"name":"lamp","extensions":{"KHR_lights_punctual":{"light":2}}}]}`)
	doc, err := Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lights) != 3 || doc.Lights[0].Color != [3]float32{1, 1, 1} || doc.Lights[0].Intensity != 1 {
		t.Fatalf("lights = %#v", doc.Lights)
	}
	if doc.Lights[2].OuterCone == 0.0 || doc.Nodes[0].Light != 2 {
		t.Fatalf("spot/node = %#v, %d", doc.Lights[2], doc.Nodes[0].Light)
	}
}

func TestLoadKHRLightsPunctualValidation(t *testing.T) {
	tests := []struct {
		name, light, want string
	}{
		{"bad type", `{"type":"area"}`, "type"},
		{"negative intensity", `{"type":"point","intensity":-1}`, "intensity"},
		{"bad cone", `{"type":"spot","spot":{"innerConeAngle":1,"outerConeAngle":0.5}}`, "spot"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(`{"asset":{"version":"2.0"},"extensions":{"KHR_lights_punctual":{"lights":[` + tc.light + `]}}}`)
			_, err := Load(data, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v, want path containing %q", err, tc.want)
			}
		})
	}
}

func TestLoadKHRLightsPunctualRejectsNodeIndex(t *testing.T) {
	data := []byte(`{"asset":{"version":"2.0"},"extensions":{"KHR_lights_punctual":{"lights":[{"type":"point"}]}},"nodes":[{"extensions":{"KHR_lights_punctual":{"light":1}}}]}`)
	_, err := Load(data, nil)
	if err == nil || !strings.Contains(err.Error(), "nodes[0]") {
		t.Fatalf("Load error = %v, want nodes[0] path", err)
	}
}
