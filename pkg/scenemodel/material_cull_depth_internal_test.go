package scenemodel

import (
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/gpu"
)

func TestPipelineStateDecodesCullAndDepth(t *testing.T) {
	for _, tc := range []struct {
		id      int
		cull    gpu.CullMode
		write   bool
		compare gpu.CompareFunc
	}{
		{0, gpu.CullBack, true, gpu.CompareLess},
		{1, gpu.CullNone, true, gpu.CompareLess},
		{2, gpu.CullBack, false, gpu.CompareLess},
		{3, gpu.CullNone, false, gpu.CompareLess},
		{mirroredPipeline, gpu.CullBack, true, gpu.CompareLess},
		{cullFrontPipeline | 1, gpu.CullFront, true, gpu.CompareLess},
		{depthWriteFlippedPipeline, gpu.CullBack, false, gpu.CompareLess},
		{depthWriteFlippedPipeline | 2, gpu.CullBack, true, gpu.CompareLess},
		{noDepthTestPipeline, gpu.CullBack, true, gpu.CompareAlways},
		{noDepthTestPipeline | 2, gpu.CullBack, false, gpu.CompareAlways},
	} {
		cull, depth := pipelineState(tc.id, gpu.FormatDepth24Plus)
		if cull != tc.cull || depth.DepthWrite != tc.write || depth.DepthCompare != tc.compare || depth.Format != gpu.FormatDepth24Plus {
			t.Errorf("pipelineState(%d) = %v, %+v; want cull %v, write %v, compare %v", tc.id, cull, *depth, tc.cull, tc.write, tc.compare)
		}
	}
}

// TestCullDepthPipelinesAreMadeOnFirstUse checks that NewRenderer makes only pipeline group 0, that a part whose material turns depth testing off gets its group's pipelines on the first Prepare, and that SetShading makes that group for the new shading too.
func TestCullDepthPipelinesAreMadeOnFirstUse(t *testing.T) {
	fsys := fstest.MapFS{
		"materials/xray.material.yaml": {Data: []byte("type: material\nversion: 1\nname: XRay\ndepth: {test: false}\n")},
	}
	doc, err := sceneformat.Parse([]byte(`version: 4
layers:
  - name: level
    objects:
      - id: cam
        posZ: 6
        camera:
          current: true
      - id: plain
        mesh: box
      - id: xray
        x: 1
        mesh: box
        material: materials/xray.material.yaml
`))
	if err != nil {
		t.Fatal(err)
	}
	built, err := Build(doc, scene3d.NewScene().Root(), NewAssets(fsys))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	sr := gpu.NewSoftwareRenderer(64, 48, gpu.FormatDepth24Plus)
	t.Cleanup(sr.Close)
	r, err := NewRenderer(nil, sr.Device(), built, RendererOptions{})
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	for id := 4; id < pipelineIDs; id++ {
		if r.pipes[ShadingLit][id] != nil {
			t.Fatalf("NewRenderer made pipeline %d before any part used it", id)
		}
	}

	ids := preparedPipelines(t, r, built)
	if ids["plain"] != 0 || ids["xray"] != noDepthTestPipeline {
		t.Fatalf("pipelines = %v, want plain on 0 and xray on %d", ids, noDepthTestPipeline)
	}
	for id := 0; id < pipelineIDs; id++ {
		made := r.pipes[ShadingLit][id] != nil
		if want := pipelineGroup(id) == 0 || pipelineGroup(id) == pipelineGroup(noDepthTestPipeline); made != want {
			t.Errorf("lit pipeline %d made = %v, want %v", id, made, want)
		}
	}
	if err := r.SetShading(ShadingUnlit); err != nil {
		t.Fatalf("SetShading(ShadingUnlit): %v", err)
	}
	if r.pipes[ShadingUnlit][noDepthTestPipeline] == nil {
		t.Fatal("SetShading(ShadingUnlit) left the last plan's depth-test-off part without an unlit pipeline")
	}
}
