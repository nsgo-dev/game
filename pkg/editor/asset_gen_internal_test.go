package editor

import (
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestEvaluateTextureCandidateReportsTiling(t *testing.T) {
	tile := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			v := uint8(((x%7)*31 + (y%7)*17) % 256)
			tile.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	seamed := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			v := uint8(0)
			if x >= 4 {
				v = 255
			}
			seamed.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	brief := DefaultAssetStyleBrief()
	bg := brief.Backgrounds[0]
	for _, tc := range []struct {
		name   string
		kind   AssetGeneratorKind
		pixels *image.RGBA
		pass   bool
	}{
		{"tileable texture", AssetGenTextures, tile, true},
		{"seamed texture", AssetGenTextures, seamed, false},
		{"image is not checked for tiling", AssetGenImages, seamed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cand := GeneratedCandidate{ID: "A", Width: 8, Height: 8, Pixels: tc.pixels}
			req := AssetGenerationRequest{Kind: tc.kind}
			evaluateImageCandidate(&cand, &req, brief, bg)
			var tiling *AssetStyleCheck
			for i := range cand.Checks {
				if cand.Checks[i].Title == "Tiles seamlessly" {
					tiling = &cand.Checks[i]
				}
			}
			if tc.kind != AssetGenTextures {
				if tiling != nil {
					t.Fatalf("%s candidate got a tiling check: %+v", tc.kind, *tiling)
				}
				return
			}
			if tiling == nil {
				t.Fatal("texture candidate has no Tiles seamlessly check")
			}
			if tiling.Pass != tc.pass {
				t.Fatalf("check pass = %v, want %v (%+v)", tiling.Pass, tc.pass, *tiling)
			}
			if !strings.Contains(tiling.Detail, "limit") {
				t.Fatalf("detail does not state the limit: %q", tiling.Detail)
			}
		})
	}
}

func TestParseUntrustedMCPGeneratorResultCapsBeforeDecode(t *testing.T) {
	// 1. Oversized base64 string containing invalid base64 chars MUST be rejected by length check BEFORE DecodeString.
	hugeInvalidB64 := strings.Repeat("!", base64.StdEncoding.EncodedLen(maxGeneratedImageBytes)+8)
	raw, _ := json.Marshal(map[string]any{
		"candidates": []map[string]any{{"mimeType": "image/png", "data": hugeInvalidB64}},
	})
	_, err := parseUntrustedMCPGeneratorResult(&sdkmcp.CallToolResult{
		Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: string(raw)}},
	}, AssetGenImages)
	if err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatalf("oversized base64 err = %v, want pre-decode exceeds limit error", err)
	}

	// 2. Total decoded payload across ImageContent blocks exceeding 64 MiB is rejected.
	chunk := make([]byte, maxGeneratedImageBytes)
	blocks := make([]sdkmcp.Content, 5) // 5 * 16 MiB = 80 MiB > 64 MiB
	for i := range blocks {
		blocks[i] = &sdkmcp.ImageContent{MIMEType: "image/png", Data: chunk}
	}
	_, err = parseUntrustedMCPGeneratorResult(&sdkmcp.CallToolResult{Content: blocks}, AssetGenImages)
	if err == nil || !strings.Contains(err.Error(), "total payload") {
		t.Fatalf("total payload cap err = %v, want total payload error", err)
	}

	// 3. NaN / Inf / negative ElapsedSeconds never panic or overflow.
	for _, badElapsed := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -42} {
		res, err := parseUntrustedMCPGeneratorResult(&sdkmcp.CallToolResult{
			StructuredContent: map[string]any{
				"elapsedSeconds": badElapsed,
			},
			Content: []sdkmcp.Content{
				&sdkmcp.ImageContent{MIMEType: "image/png", Data: []byte{1, 2, 3, 4}},
			},
		}, AssetGenImages)
		if err != nil {
			t.Fatalf("elapsed=%v unexpected err: %v", badElapsed, err)
		}
		if res.Elapsed != 0 {
			t.Fatalf("elapsed=%v produced Duration=%v, want 0", badElapsed, res.Elapsed)
		}
	}
}

func TestParseUntrustedMCPGeneratorResultReadsRemoteTask(t *testing.T) {
	res, err := parseUntrustedMCPGeneratorResult(&sdkmcp.CallToolResult{
		StructuredContent: map[string]any{
			"remote_task": "provider-task-7",
			"candidates":  []map[string]any{{"mimeType": "image/png", "data": "aW1hZ2U="}},
		},
	}, AssetGenImages)
	if err != nil {
		t.Fatal(err)
	}
	if res.RemoteTask != "provider-task-7" {
		t.Fatalf("remote task = %q", res.RemoteTask)
	}
}
