package lightbake

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"runtime"
	"slices"

	"github.com/nsgo-dev/game/pkg/render3d"
)

// AtlasFormat selects the image format written for baked lightmap atlases.
type AtlasFormat string

const (
	// AtlasRGBM encodes HDR irradiance into standard 8-bit PNG files using render3d.LightmapRGBM.
	AtlasRGBM AtlasFormat = "rgbm"
	// AtlasHDR encodes linear HDR irradiance into Radiance RGBE (.hdr) files.
	AtlasHDR AtlasFormat = "hdr"
)

// DenoiseMode selects the post-trace noise filter applied before texel dilation.
type DenoiseMode string

const (
	// DenoiseATrous applies an edge-stopping à-trous wavelet filter guided by chart ID, normal, and world position.
	DenoiseATrous DenoiseMode = "atrous"
	// DenoiseBilateral applies a single-scale edge-stopping bilateral filter guided by chart ID, normal, and world position.
	DenoiseBilateral DenoiseMode = "bilateral"
	// DenoiseNone skips denoising and writes raw path-traced irradiance.
	DenoiseNone DenoiseMode = "none"
)

// Options configures lightmap UV2 unwrapping, path tracing, post-processing, and light probe baking.
type Options struct {
	// Resolution is the width and height in texels of each baked lightmap atlas (default 512).
	Resolution int
	// TexelsPerUnit sets the baseline lightmap texel density per world unit, multiplied by each object's texelScale (default 8).
	TexelsPerUnit float32
	// Padding is the minimum empty texel gutter preserved between UV2 charts and atlas borders (default 2).
	Padding int
	// Samples is the number of Monte Carlo path-tracing samples per covered texel (default 64).
	Samples int
	// Bounces is the number of indirect light bounces (N >= 1; default 2). Set DirectOnly to skip indirect bounces.
	Bounces int
	// DirectOnly skips indirect bounces when true, baking direct static light only.
	DirectOnly bool
	// AORadius is the ray distance for optional extra ambient occlusion darkening; 0 disables extra AO modulation.
	AORadius float32
	// AOStrength blends extra ambient occlusion into indirect lighting in [0, 1].
	AOStrength float32
	// AOSamples is the number of hemisphere AO rays per texel when AORadius > 0 and AOStrength > 0 (default 16).
	AOSamples int
	// Directional bakes companion L1 SH dominant-direction PNG atlases alongside irradiance atlases.
	Directional bool
	// Format selects AtlasRGBM (default, .png) or AtlasHDR (.hdr).
	Format AtlasFormat
	// RGBMMaxRange sets the HDR peak scale for AtlasRGBM (default render3d.DefaultRGBMMaxRange = 8).
	RGBMMaxRange float32
	// Denoise selects DenoiseATrous (default), DenoiseBilateral, or DenoiseNone.
	Denoise DenoiseMode
	// DenoiseIterations sets the number of à-trous wavelet passes (default 3).
	DenoiseIterations int
	// Dilation sets the number of 8-neighbor texel dilation passes across chart seams (default 4).
	Dilation int
	// Seed is the deterministic per-texel RNG seed (default 1).
	Seed uint64
	// Workers sets the parallel worker goroutine count; <= 0 uses runtime.GOMAXPROCS(0).
	Workers int
	// ForceUnwrap regenerates UV2 charts even for meshes that already carry TEXCOORD_1.
	ForceUnwrap bool
	// GenerateProbeGrid bakes a LightProbeGrid covering static scene bounds for dynamic objects when true (default true in DefaultOptions).
	GenerateProbeGrid bool
	// ProbeCounts sets the [nx, ny, nz] lattice dimensions of an auto-generated LightProbeGrid (default [4, 2, 4]).
	ProbeCounts [3]int
	// ProbeSamples sets the number of rays integrated per light probe (default 128).
	ProbeSamples int
	// SidecarPath overrides the default output path (<scene>.lightmaps.yaml) for BakeScene.
	SidecarPath string
}

// DefaultOptions returns balanced defaults for baking a scene's lightmaps and probes.
func DefaultOptions() Options {
	return Options{
		Resolution:        512,
		TexelsPerUnit:     8,
		Padding:           2,
		Samples:           64,
		Bounces:           2,
		AOSamples:         16,
		Format:            AtlasRGBM,
		RGBMMaxRange:      render3d.DefaultRGBMMaxRange,
		Denoise:           DenoiseATrous,
		DenoiseIterations: 3,
		Dilation:          4,
		Seed:              1,
		GenerateProbeGrid: true,
		ProbeCounts:       [3]int{4, 2, 4},
		ProbeSamples:      128,
	}
}

func (o Options) normalized() (Options, error) {
	if o.Resolution == 0 {
		o.Resolution = 512
	}
	if o.Resolution < 8 || o.Resolution > 4096 {
		return o, fmt.Errorf("lightbake: resolution %d must be in [8, 4096]", o.Resolution)
	}
	if o.TexelsPerUnit == 0 {
		o.TexelsPerUnit = 8
	}
	if o.TexelsPerUnit <= 0 {
		return o, fmt.Errorf("lightbake: texelsPerUnit %v must be positive", o.TexelsPerUnit)
	}
	if o.Padding < 0 {
		return o, fmt.Errorf("lightbake: padding %d must be non-negative", o.Padding)
	}
	if o.Padding == 0 {
		o.Padding = 2
	}
	if o.Padding*2 >= o.Resolution {
		return o, fmt.Errorf("lightbake: padding %d is too large for resolution %d", o.Padding, o.Resolution)
	}
	if o.Samples == 0 {
		o.Samples = 64
	}
	if o.Samples < 1 {
		return o, fmt.Errorf("lightbake: samples %d must be positive", o.Samples)
	}
	if !o.DirectOnly && o.Bounces == 0 {
		o.Bounces = 2
	}
	if o.Bounces < 0 {
		return o, fmt.Errorf("lightbake: bounces %d must be non-negative", o.Bounces)
	}
	if o.DirectOnly {
		o.Bounces = 0
	}
	if o.AORadius < 0 || o.AOStrength < 0 || o.AOStrength > 1 {
		return o, fmt.Errorf("lightbake: invalid AO settings radius=%v strength=%v", o.AORadius, o.AOStrength)
	}
	if o.AOSamples == 0 {
		o.AOSamples = 16
	}
	if o.Format == "" {
		o.Format = AtlasRGBM
	}
	if o.Format != AtlasRGBM && o.Format != AtlasHDR {
		return o, fmt.Errorf("lightbake: unknown atlas format %q (want rgbm or hdr)", o.Format)
	}
	if o.RGBMMaxRange == 0 {
		o.RGBMMaxRange = render3d.DefaultRGBMMaxRange
	}
	if o.RGBMMaxRange <= 0 {
		return o, fmt.Errorf("lightbake: rgbmMaxRange %v must be positive", o.RGBMMaxRange)
	}
	if o.Denoise == "" {
		o.Denoise = DenoiseATrous
	}
	if o.Denoise != DenoiseATrous && o.Denoise != DenoiseBilateral && o.Denoise != DenoiseNone {
		return o, fmt.Errorf("lightbake: unknown denoise mode %q (want atrous, bilateral, or none)", o.Denoise)
	}
	if o.DenoiseIterations == 0 {
		o.DenoiseIterations = 3
	}
	if o.Dilation < 0 {
		return o, fmt.Errorf("lightbake: dilation %d must be non-negative", o.Dilation)
	}
	if o.Seed == 0 {
		o.Seed = 1
	}
	if o.Workers <= 0 {
		o.Workers = max(1, runtime.GOMAXPROCS(0))
	}
	if o.ProbeCounts == ([3]int{}) {
		o.ProbeCounts = [3]int{4, 2, 4}
	}
	if o.ProbeCounts[0] < 1 || o.ProbeCounts[1] < 1 || o.ProbeCounts[2] < 1 {
		return o, fmt.Errorf("lightbake: probeCounts %v must all be positive", o.ProbeCounts)
	}
	if o.ProbeSamples == 0 {
		o.ProbeSamples = 128
	}
	if o.ProbeSamples < 1 {
		return o, fmt.Errorf("lightbake: probeSamples %d must be positive", o.ProbeSamples)
	}
	return o, nil
}

// Stats summarizes the work performed by one lightmap bake.
type Stats struct {
	Atlases         int
	Objects         int
	StaticTriangles int
	CoveredTexels   int
	Probes          int
}

// BakeResult holds the encoded files and metadata produced by [BakeScene].
type BakeResult struct {
	// SidecarPath is the slash-separated project path of the written *.lightmaps.yaml sidecar.
	SidecarPath string
	// Sidecar is the validated sidecar document.
	Sidecar *render3d.LightmapSidecarDoc
	// ProbeGrid is the baked light probe grid for dynamic objects, or nil if none was baked.
	ProbeGrid *render3d.LightProbeGrid
	// Files maps every output project-relative slash path (sidecar YAML, atlas PNG/HDR, optional directional PNG, optional UV2 .bin, optional .probes.yaml) to its deterministic byte contents.
	Files map[string][]byte
	// Stats reports counts of baked atlases, objects, triangles, texels, and probes.
	Stats Stats
}

// WriteToRoot atomically writes every file in r.Files inside root in sorted path order.
func (r *BakeResult) WriteToRoot(root *os.Root) error {
	if r == nil || root == nil {
		return errors.New("lightbake: nil BakeResult or os.Root")
	}
	paths := make([]string, 0, len(r.Files))
	for p := range r.Files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, rel := range paths {
		if err := writeRootFileAtomic(root, rel, r.Files[rel], 0o644); err != nil {
			return fmt.Errorf("lightbake: write %s: %w", rel, err)
		}
	}
	return nil
}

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
