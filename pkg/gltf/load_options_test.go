package gltf_test

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

func minimalTriangleGLTF() []byte {
	var raw []byte
	for _, f := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0} {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(f))
	}
	b64 := base64.StdEncoding.EncodeToString(raw)
	doc := fmt.Sprintf(`{
  "asset": {"version": "2.0"},
  "buffers": [{"byteLength": %d, "uri": "data:application/octet-stream;base64,%s"}],
  "bufferViews": [{"buffer": 0, "byteOffset": 0, "byteLength": %d}],
  "accessors": [{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}],
  "meshes": [{"primitives": [{"attributes": {"POSITION": 0}}]}]
}`, len(raw), b64, len(raw))
	return []byte(doc)
}

func TestLoadWithOptionsMaxDecodedBytes(t *testing.T) {
	data := minimalTriangleGLTF()

	// Tight limit smaller than the 36-byte position buffer should reject the load.
	if _, err := gltf.LoadWithOptions(data, nil, gltf.LoadOptions{MaxDecodedBytes: 16}); err == nil {
		t.Fatal("expected error when decoded bytes exceed MaxDecodedBytes")
	} else if !strings.Contains(err.Error(), "limit") {
		t.Fatalf("unexpected error: %v", err)
	}

	// Generous limit should succeed and decode all 3 positions.
	doc, err := gltf.LoadWithOptions(data, nil, gltf.LoadOptions{MaxDecodedBytes: 4096})
	if err != nil {
		t.Fatalf("LoadWithOptions: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 || len(doc.Meshes[0].Primitives[0].Positions) != 3 {
		t.Fatalf("unexpected decoded mesh: %+v", doc.Meshes)
	}
}
