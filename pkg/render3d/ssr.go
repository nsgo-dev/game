package render3d

import (
	"fmt"
	"sync"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

const (
	postMinSSRSteps    = 4
	postMaxSSRSteps    = 128
	postMaxSSRBinSteps = 8
	postSSRUniformSize = 64 + 64 + 16 + 16 + 16 // 176 bytes
)

const postSSRWGSL = postFullscreenVertexWGSL + `
struct SSRUniform {
	proj: mat4x4<f32>,
	inv_proj: mat4x4<f32>,
	params0: vec4<f32>, // x=max_steps, y=binary_steps, z=stride, w=max_distance
	params1: vec4<f32>, // x=depth_tolerance, y=fade_in, z=fade_out, w=roughness_cutoff
	params2: vec4<f32>, // x=1/w, y=1/h, z=intensity, w=has_normal_tex
}

@group(0) @binding(0) var<uniform> u: SSRUniform;
@group(0) @binding(1) var scene_tex: texture_2d<f32>;
@group(0) @binding(2) var depth_tex: texture_depth_2d;
@group(0) @binding(3) var normal_tex: texture_2d<f32>;
@group(0) @binding(4) var color_samp: sampler;
@group(0) @binding(5) var depth_samp: sampler;

fn ssr_view_pos(uv: vec2<f32>, d: f32) -> vec3<f32> {
	let ndc = vec4<f32>(uv.x * 2.0 - 1.0, 1.0 - uv.y * 2.0, d, 1.0);
	let vh = u.inv_proj * ndc;
	var w = vh.w;
	if (abs(w) < 1e-6) {
		w = 1.0;
	}
	return vh.xyz / w;
}

@fragment
fn fs_ssr(in: PostVertexOut) -> @location(0) vec4<f32> {
	let base = textureSampleLevel(scene_tex, color_samp, in.uv, 0.0);
	let intensity = u.params2.z;
	if (!(intensity > 0.0)) {
		return base;
	}
	let dC = textureSampleLevel(depth_tex, depth_samp, in.uv, 0);
	if (!(dC < 0.9999)) {
		return base;
	}

	let pC = ssr_view_pos(in.uv, dC);
	let v_len2 = dot(pC, pC);
	if (!(v_len2 > 1e-12)) {
		return base;
	}
	let v_dir = normalize(pC);

	let roughness_cutoff = u.params1.w;
	var n = vec3<f32>(0.0, 0.0, 1.0);
	var roughness_fade: f32 = 1.0;

	if (u.params2.w > 0.5) {
		let ns = textureSampleLevel(normal_tex, color_samp, in.uv, 0.0);
		let roughness = clamp(ns.a, 0.0, 1.0);
		if (roughness >= roughness_cutoff) {
			return base;
		}
		let raw_n = ns.rgb * 2.0 - vec3<f32>(1.0, 1.0, 1.0);
		if (dot(raw_n, raw_n) > 1e-10) {
			n = normalize(raw_n);
		}
		let r_start = roughness_cutoff * 0.5;
		roughness_fade = 1.0 - smoothstep(r_start, max(roughness_cutoff, r_start + 0.0001), roughness);
	} else {
		let tx = u.params2.x;
		let ty = u.params2.y;
		let uvR = vec2<f32>(min(in.uv.x + tx, 1.0), in.uv.y);
		let uvL = vec2<f32>(max(in.uv.x - tx, 0.0), in.uv.y);
		let uvU = vec2<f32>(in.uv.x, max(in.uv.y - ty, 0.0));
		let uvD = vec2<f32>(in.uv.x, min(in.uv.y + ty, 1.0));

		let pR = ssr_view_pos(uvR, textureSampleLevel(depth_tex, depth_samp, uvR, 0));
		let pL = ssr_view_pos(uvL, textureSampleLevel(depth_tex, depth_samp, uvL, 0));
		let pU = ssr_view_pos(uvU, textureSampleLevel(depth_tex, depth_samp, uvU, 0));
		let pD = ssr_view_pos(uvD, textureSampleLevel(depth_tex, depth_samp, uvD, 0));

		var dx = pR - pC;
		if (abs(pC.z - pL.z) < abs(pR.z - pC.z)) {
			dx = pC - pL;
		}
		var dy = pU - pC;
		if (abs(pC.z - pD.z) < abs(pU.z - pC.z)) {
			dy = pC - pD;
		}
		let cross_n = cross(dx, dy);
		if (dot(cross_n, cross_n) > 1e-12) {
			n = normalize(cross_n);
		}
	}

	// Ensure normal faces toward the camera (opposite to view vector v_dir).
	if (dot(n, v_dir) > 0.0) {
		n = -n;
	}

	let r_dir = normalize(reflect(v_dir, n));
	if (r_dir.z >= 0.5) {
		return base;
	}
	let dir_fade = 1.0 - smoothstep(0.0, 0.5, r_dir.z);

	let max_steps = i32(u.params0.x + 0.5);
	let bin_steps = i32(u.params0.y + 0.5);
	let max_dist = u.params0.w;
	let depth_tol = u.params1.x;

	let ray_origin = pC + n * max(depth_tol * 0.35, 0.025);
	var step_len = max(u.params0.z, 0.02);
	var prev_t: f32 = 0.0;
	var t: f32 = step_len;

	var hit = false;
	var hit_uv = vec2<f32>(0.0, 0.0);
	var hit_t: f32 = 0.0;

	for (var i: i32 = 0; i < 128; i = i + 1) {
		if (i >= max_steps || t > max_dist) {
			break;
		}
		let spos = ray_origin + r_dir * t;
		let clip = u.proj * vec4<f32>(spos, 1.0);
		if (!(clip.w > 0.0001)) {
			break;
		}
		let ndc = clip.xyz / clip.w;
		let suv = vec2<f32>(ndc.x * 0.5 + 0.5, 0.5 - ndc.y * 0.5);
		if (suv.x < 0.0 || suv.x > 1.0 || suv.y < 0.0 || suv.y > 1.0) {
			break;
		}
		let sd = textureSampleLevel(depth_tex, depth_samp, suv, 0);
		if (sd < 0.9999) {
			let scene_pos = ssr_view_pos(suv, sd);
			let diff = scene_pos.z - spos.z;
			let bracket_tol = max(depth_tol * 2.0, step_len * 1.75);
			if (diff >= 0.0 && diff <= bracket_tol) {
				var lo = prev_t;
				var hi = t;
				var best_uv = suv;
				var best_t = t;
				var best_diff = diff;
				for (var b: i32 = 0; b < 8; b = b + 1) {
					if (b >= bin_steps) {
						break;
					}
					let mid = 0.5 * (lo + hi);
					let mpos = ray_origin + r_dir * mid;
					let mclip = u.proj * vec4<f32>(mpos, 1.0);
					if (!(mclip.w > 0.0001)) {
						lo = mid;
						continue;
					}
					let mndc = mclip.xyz / mclip.w;
					let muv = vec2<f32>(mndc.x * 0.5 + 0.5, 0.5 - mndc.y * 0.5);
					if (muv.x < 0.0 || muv.x > 1.0 || muv.y < 0.0 || muv.y > 1.0) {
						hi = mid;
						continue;
					}
					let md = textureSampleLevel(depth_tex, depth_samp, muv, 0);
					if (md < 0.9999) {
						let mscene = ssr_view_pos(muv, md);
						let mdiff = mscene.z - mpos.z;
						if (mdiff >= 0.0) {
							hi = mid;
							best_uv = muv;
							best_t = mid;
							best_diff = mdiff;
						} else {
							lo = mid;
						}
					} else {
						lo = mid;
					}
				}
				if (best_diff >= 0.0 && best_diff <= max(depth_tol * 2.0, 0.05)) {
					hit = true;
					hit_uv = best_uv;
					hit_t = best_t;
					break;
				}
			}
		}
		prev_t = t;
		t = t + step_len;
		step_len = step_len * 1.05;
	}

	if (!hit) {
		return base;
	}

	let dist_norm = clamp(hit_t / max(max_dist, 0.0001), 0.0, 1.0);
	var in_fade: f32 = 1.0;
	let fade_in = u.params1.y;
	if (fade_in > 0.0) {
		in_fade = smoothstep(0.0, max(fade_in * 0.25, 0.0001), dist_norm);
	}
	let fade_out = u.params1.z;
	let dist_fade_start = 1.0 - clamp(fade_out * 0.5, 0.05, 0.9);
	let dist_fade = 1.0 - smoothstep(dist_fade_start, 1.0, dist_norm);

	let edge_margin = clamp(fade_out * 0.25, 0.02, 0.45);
	let edge_x = smoothstep(0.0, edge_margin, hit_uv.x) * (1.0 - smoothstep(1.0 - edge_margin, 1.0, hit_uv.x));
	let edge_y = smoothstep(0.0, edge_margin, hit_uv.y) * (1.0 - smoothstep(1.0 - edge_margin, 1.0, hit_uv.y));
	let edge_fade = edge_x * edge_y;

	let ndotv = clamp(dot(n, -v_dir), 0.0, 1.0);
	let om = 1.0 - ndotv;
	let om2 = om * om;
	let fresnel = 0.04 + 0.96 * om2 * om2;
	let refl_weight = 0.25 + 0.75 * fresnel;

	let w = clamp(intensity * refl_weight * roughness_fade * in_fade * dist_fade * edge_fade * dir_fade, 0.0, 1.0);
	let refl = textureSampleLevel(scene_tex, color_samp, hit_uv, 0.0).rgb;
	return vec4<f32>(mix(base.rgb, refl, w), base.a);
}
`

type ssrShaderCache struct {
	once sync.Once
	err  error
	mod  *gpu.ShaderModule
}

var ssrShaders ssrShaderCache

func getSSRShader() (*gpu.ShaderModule, error) {
	ssrShaders.once.Do(func() {
		m, err := gpu.CompileShader(gpu.ShaderDesc{
			Label:  "render3d.post.ssr",
			Source: postSSRWGSL,
		})
		if err != nil {
			ssrShaders.err = fmt.Errorf("render3d: compile render3d.post.ssr shader: %w", err)
			return
		}
		ssrShaders.mod = m
	})
	if ssrShaders.err != nil {
		return nil, ssrShaders.err
	}
	return ssrShaders.mod, nil
}

// SSRConfig tunes view-space screen-space reflections (SSR) over a 3D scene's color and depth buffers (#1389).
type SSRConfig struct {
	// MaxSteps is the maximum number of primary ray-march steps per pixel in [4, 128]. 0 defaults to 32.
	MaxSteps int
	// BinarySteps is the number of binary-search refinement steps performed after a depth crossing in [0, 8]. 0 defaults to 5.
	BinarySteps int
	// Stride is the initial view-space march step in world units (>= 0). 0 defaults to 0.25.
	Stride float32
	// MaxDistance is the maximum view-space ray length in world units (>= 0). 0 defaults to 12.0.
	MaxDistance float32
	// DepthTolerance is the thickness behind a depth-buffer surface within which a ray hit is accepted (>= 0). 0 defaults to 0.15.
	DepthTolerance float32
	// FadeIn controls how reflections ramp in near the ray origin (>= 0). Default: 0.05.
	FadeIn float32
	// FadeOut controls ray-end and screen-edge attenuation (>= 0). Default: 0.2.
	FadeOut float32
	// RoughnessCutoff is the maximum roughness in [0, 1] that receives SSR when an optional normal+roughness target is supplied (0 defaults to 0.5).
	RoughnessCutoff float32
	// Intensity scales the blended reflection strength in [0, 1]. 0 disables reflection blending cleanly. Default: 0.65.
	Intensity float32
	// Near and Far are fallback perspective clip planes used only when ProjMatrix is zero (matching [SSAOConfig]).
	Near float32
	Far  float32
	// ProjMatrix is the camera's [0, 1] NDC depth projection matrix (e.g. cam.ProjMatrix()). Refresh it via [SSRPass.SetConfig] or [PostStack3D.SetCamera] whenever the camera projection changes.
	ProjMatrix math3d.Mat4
	// InvProjMatrix optionally supplies ProjMatrix.Inverse(); when zero, it is computed from ProjMatrix.
	InvProjMatrix math3d.Mat4
}

// DefaultSSRConfig returns balanced defaults for 3D screen-space reflections.
func DefaultSSRConfig() SSRConfig {
	return SSRConfig{
		MaxSteps:        32,
		BinarySteps:     5,
		Stride:          0.25,
		MaxDistance:     12.0,
		DepthTolerance:  0.15,
		FadeIn:          0.05,
		FadeOut:         0.2,
		RoughnessCutoff: 0.5,
		Intensity:       0.65,
		Near:            0.1,
		Far:             100.0,
	}
}

// SSRConfigFromCamera initializes an [SSRConfig] using cam's projection matrix and clip planes combined with [DefaultSSRConfig] quality settings.
func SSRConfigFromCamera(cam *scene3d.Camera) SSRConfig {
	cfg := DefaultSSRConfig()
	if cam != nil {
		cfg.ProjMatrix = cam.ProjMatrix()
		if near, far, ortho := postClipPlanes(cfg.ProjMatrix); !ortho {
			cfg.Near, cfg.Far = near, far
		}
	}
	return cfg
}

// Validate checks that every field of c is finite and within its valid range. Every error wraps [ErrInvalidPostProcess].
func (c SSRConfig) Validate() error {
	if c.MaxSteps != 0 && (c.MaxSteps < postMinSSRSteps || c.MaxSteps > postMaxSSRSteps) {
		return fmt.Errorf("%w: ssr MaxSteps %d must be 0 or in [%d, %d]", ErrInvalidPostProcess, c.MaxSteps, postMinSSRSteps, postMaxSSRSteps)
	}
	if c.BinarySteps < 0 || c.BinarySteps > postMaxSSRBinSteps {
		return fmt.Errorf("%w: ssr BinarySteps %d must be in [0, %d]", ErrInvalidPostProcess, c.BinarySteps, postMaxSSRBinSteps)
	}
	if !finite(c.Stride) || c.Stride < 0 {
		return fmt.Errorf("%w: ssr Stride %v must be finite and >= 0", ErrInvalidPostProcess, c.Stride)
	}
	if !finite(c.MaxDistance) || c.MaxDistance < 0 {
		return fmt.Errorf("%w: ssr MaxDistance %v must be finite and >= 0", ErrInvalidPostProcess, c.MaxDistance)
	}
	if !finite(c.DepthTolerance) || c.DepthTolerance < 0 {
		return fmt.Errorf("%w: ssr DepthTolerance %v must be finite and >= 0", ErrInvalidPostProcess, c.DepthTolerance)
	}
	if !finite(c.FadeIn) || c.FadeIn < 0 {
		return fmt.Errorf("%w: ssr FadeIn %v must be finite and >= 0", ErrInvalidPostProcess, c.FadeIn)
	}
	if !finite(c.FadeOut) || c.FadeOut < 0 {
		return fmt.Errorf("%w: ssr FadeOut %v must be finite and >= 0", ErrInvalidPostProcess, c.FadeOut)
	}
	if !finite(c.RoughnessCutoff) || c.RoughnessCutoff < 0 || c.RoughnessCutoff > 1 {
		return fmt.Errorf("%w: ssr RoughnessCutoff %v must be finite and in [0, 1]", ErrInvalidPostProcess, c.RoughnessCutoff)
	}
	if !finite(c.Intensity) || c.Intensity < 0 || c.Intensity > 1 {
		return fmt.Errorf("%w: ssr Intensity %v must be finite and in [0, 1]", ErrInvalidPostProcess, c.Intensity)
	}
	if c.ProjMatrix != (math3d.Mat4{}) {
		for _, f := range c.ProjMatrix {
			if !finite(f) {
				return fmt.Errorf("%w: ssr ProjMatrix contains non-finite value", ErrInvalidPostProcess)
			}
		}
		if c.InvProjMatrix == (math3d.Mat4{}) {
			inv, ok := c.ProjMatrix.Inverse()
			if !ok {
				return fmt.Errorf("%w: ssr ProjMatrix is singular", ErrInvalidPostProcess)
			}
			for _, f := range inv {
				if !finite(f) {
					return fmt.Errorf("%w: ssr ProjMatrix inverse contains non-finite value", ErrInvalidPostProcess)
				}
			}
		}
	} else {
		if !finite(c.Near) || !finite(c.Far) || c.Near <= 0 || c.Far <= c.Near {
			return fmt.Errorf("%w: ssr requires invertible ProjMatrix or 0 < Near < Far (got Near=%v, Far=%v)", ErrInvalidPostProcess, c.Near, c.Far)
		}
	}
	if c.InvProjMatrix != (math3d.Mat4{}) {
		for _, f := range c.InvProjMatrix {
			if !finite(f) {
				return fmt.Errorf("%w: ssr InvProjMatrix contains non-finite value", ErrInvalidPostProcess)
			}
		}
	}
	return nil
}

func (c SSRConfig) normalized() SSRConfig {
	if c.MaxSteps == 0 {
		c.MaxSteps = 32
	}
	if c.BinarySteps == 0 {
		c.BinarySteps = 5
	}
	if c.Stride == 0 {
		c.Stride = 0.25
	}
	if c.MaxDistance == 0 {
		c.MaxDistance = 12.0
	}
	if c.DepthTolerance == 0 {
		c.DepthTolerance = 0.15
	}
	if c.RoughnessCutoff == 0 {
		c.RoughnessCutoff = 0.5
	}
	return c
}

func (c SSRConfig) resolveMatrices(w, h uint32) (proj, invProj math3d.Mat4) {
	if c.ProjMatrix != (math3d.Mat4{}) {
		proj = c.ProjMatrix
	} else {
		aspect := float32(w) / float32(max(h, 1))
		proj = math3d.Perspective(math3d.DegToRad(60), aspect, c.Near, c.Far)
	}
	if c.InvProjMatrix != (math3d.Mat4{}) {
		invProj = c.InvProjMatrix
	} else if inv, ok := proj.Inverse(); ok {
		invProj = inv
	}
	return proj, invProj
}

// SSRPassOptions configures [NewSSRPass].
type SSRPassOptions struct {
	Label        string
	Width        uint32
	Height       uint32
	ColorFormat  gpu.TextureFormat // intermediate color format: RGBA16Float (default) or 8-bit RGBA/BGRA
	OutputFormat gpu.TextureFormat // swapchain/output format; defaults to dev.SurfaceFormat() or FormatRGBA8Unorm
	Retained     bool
	Config       SSRConfig
}

// SSRPass executes fragment-only view-space screen-space reflections against a scene's color and depth buffers (with an optional view-space normal and roughness texture) and falls back cleanly to the scene color / IBL probes on ray misses or surfaces exceeding RoughnessCutoff (#1389).
type SSRPass struct {
	cx           *core.Scope
	label        string
	width        uint32
	height       uint32
	colorFormat  gpu.TextureFormat
	outputFormat gpu.TextureFormat
	retained     bool
	cfg          SSRConfig

	vb             *gpu.Buffer
	linearSamp     *gpu.Sampler
	nearestSamp    *gpu.Sampler
	uniBuf         *gpu.Buffer
	fallbackNormal *gpu.Texture
	layout         *gpu.BindGroupLayout
	pipe           *gpu.Pipeline
	outPipe        *gpu.Pipeline // nil when outputFormat == colorFormat

	cachedSrc    *gpu.Texture
	cachedDepth  *gpu.Texture
	cachedNormal *gpu.Texture
	cachedBG     *gpu.BindGroup

	passLabel       string
	colorAtt        [1]gpu.ColorAttachment
	scratch         [postSSRUniformSize]byte
	lastUniform     [postSSRUniformSize]byte
	lastDev         *gpu.Device
	lastEpoch       uint32
	uniformUploaded bool
	closed          bool
}

// NewSSRPass creates a scope-owned [SSRPass] on dev.
func NewSSRPass(cx *core.Scope, dev *gpu.Device, opts SSRPassOptions) (*SSRPass, error) {
	if err := postValidateSize(opts.Width, opts.Height); err != nil {
		return nil, err
	}
	cfg := opts.Config
	if cfg == (SSRConfig{}) {
		cfg = DefaultSSRConfig()
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	colorFmt, err := postResolveColorFormat(opts.ColorFormat)
	if err != nil {
		return nil, err
	}
	outFmt, err := postResolveOutputFormat(dev, opts.OutputFormat)
	if err != nil {
		return nil, err
	}
	if dev == nil {
		return nil, gpu.Error{Code: gpu.ErrDeviceLost, Message: "render3d: nil device"}
	}
	mod, err := getSSRShader()
	if err != nil {
		return nil, err
	}

	label := opts.Label
	if label == "" {
		label = "render3d.ssr"
	}

	p := &SSRPass{
		cx:           cx,
		label:        label,
		passLabel:    label + ".ssr",
		width:        opts.Width,
		height:       opts.Height,
		colorFormat:  colorFmt,
		outputFormat: outFmt,
		retained:     opts.Retained,
		cfg:          cfg.normalized(),
	}

	if p.vb, err = createPostFullscreenVB(cx, dev, opts.Retained); err != nil {
		_ = p.Close()
		return nil, err
	}
	if p.linearSamp, err = dev.CreateSampler(cx, gpu.SamplerDesc{
		Label:     label + ".linear",
		MinFilter: gpu.FilterLinear,
		MagFilter: gpu.FilterLinear,
		AddressU:  gpu.AddressClampToEdge,
		AddressV:  gpu.AddressClampToEdge,
		Retained:  opts.Retained,
	}); err != nil {
		_ = p.Close()
		return nil, err
	}
	if p.nearestSamp, err = dev.CreateSampler(cx, gpu.SamplerDesc{
		Label:     label + ".nearest",
		MinFilter: gpu.FilterNearest,
		MagFilter: gpu.FilterNearest,
		AddressU:  gpu.AddressClampToEdge,
		AddressV:  gpu.AddressClampToEdge,
		Retained:  opts.Retained,
	}); err != nil {
		_ = p.Close()
		return nil, err
	}
	if p.uniBuf, err = dev.CreateBuffer(cx, gpu.BufferDesc{
		Label:    label + ".uni",
		Size:     postSSRUniformSize,
		Usage:    gpu.UsageUniform | gpu.UsageCopyDst,
		Retained: opts.Retained,
	}); err != nil {
		_ = p.Close()
		return nil, err
	}
	if p.fallbackNormal, err = dev.CreateTexture(cx, gpu.TextureDesc{
		Label:     label + ".fallback.normal",
		Width:     1,
		Height:    1,
		MipLevels: 1,
		Format:    gpu.FormatRGBA8Unorm,
		Usage:     gpu.TextureSampled | gpu.TextureCopyDst,
		Retained:  opts.Retained,
	}); err != nil {
		_ = p.Close()
		return nil, err
	}
	// Encoded view-space normal (0, 0, 1) with roughness 0.
	fallbackPix := [4]byte{128, 128, 255, 0}
	dev.WriteTextureMip(p.fallbackNormal, 0, 0, fallbackPix[:], 4)

	if err := p.buildPipelines(dev, mod); err != nil {
		_ = p.Close()
		return nil, err
	}
	return p, nil
}

func (p *SSRPass) buildPipelines(dev *gpu.Device, mod *gpu.ShaderModule) error {
	layout, err := dev.CreateBindGroupLayoutDesc(p.cx, gpu.BindGroupLayoutDesc{
		Label: p.label + ".layout",
		Entries: []gpu.BindGroupLayoutEntry{
			{Binding: 0, Visibility: gpu.StageFragment, Type: gpu.BindingUniform},
			{Binding: 1, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
			{Binding: 2, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
			{Binding: 3, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
			{Binding: 4, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
			{Binding: 5, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
		},
	})
	if err != nil {
		return err
	}
	pipe, err := createPostPipeline(p.cx, dev, p.label+".pipe", mod, "fs_ssr", layout, p.colorFormat)
	if err != nil {
		_ = layout.Close()
		return err
	}
	var outPipe *gpu.Pipeline
	if p.outputFormat != p.colorFormat {
		outPipe, err = createPostPipeline(p.cx, dev, p.label+".pipe.out", mod, "fs_ssr", layout, p.outputFormat)
		if err != nil {
			_ = postCloseAll(pipe, layout)
			return err
		}
	}
	_ = postCloseAll(p.cachedBG, p.pipe, p.outPipe, p.layout)
	p.layout = layout
	p.pipe = pipe
	p.outPipe = outPipe
	p.cachedSrc = nil
	p.cachedDepth = nil
	p.cachedNormal = nil
	p.cachedBG = nil
	return nil
}

// Config returns the active [SSRConfig].
func (p *SSRPass) Config() SSRConfig {
	if p == nil {
		return SSRConfig{}
	}
	return p.cfg
}

// SetConfig validates and updates the pass's [SSRConfig].
func (p *SSRPass) SetConfig(cfg SSRConfig) error {
	if p == nil || p.closed {
		return fmt.Errorf("%w: ssr pass is not valid", ErrInvalidPostProcess)
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	p.cfg = cfg.normalized()
	return nil
}

// Width returns the pass width in pixels.
func (p *SSRPass) Width() uint32 {
	if p == nil {
		return 0
	}
	return p.width
}

// Height returns the pass height in pixels.
func (p *SSRPass) Height() uint32 {
	if p == nil {
		return 0
	}
	return p.height
}

// Valid reports whether p's GPU resources are open and live.
func (p *SSRPass) Valid() bool {
	return p != nil && !p.closed &&
		p.vb.Valid() && p.linearSamp.Valid() && p.nearestSamp.Valid() &&
		p.uniBuf.Valid() && p.fallbackNormal.Valid() &&
		p.pipe.Valid() && (p.outPipe == nil || p.outPipe.Valid())
}

func (p *SSRPass) ensureLive(dev *gpu.Device) error {
	if p == nil || p.closed {
		return fmt.Errorf("%w: ssr pass is not valid", ErrInvalidPostProcess)
	}
	if p.Valid() {
		return nil
	}
	if !p.retained || !p.vb.Valid() || !p.linearSamp.Valid() || !p.nearestSamp.Valid() || !p.uniBuf.Valid() || !p.fallbackNormal.Valid() {
		return fmt.Errorf("%w: ssr pass is not valid", ErrInvalidPostProcess)
	}
	mod, err := getSSRShader()
	if err != nil {
		return err
	}
	if !p.pipe.Valid() || (p.outPipe != nil && !p.outPipe.Valid()) {
		return p.buildPipelines(dev, mod)
	}
	return nil
}

// Resize updates the pass dimensions used for depth-derived normal reconstruction and input validation.
func (p *SSRPass) Resize(dev *gpu.Device, width, height uint32) error {
	if p == nil || p.closed {
		return fmt.Errorf("%w: ssr pass is not valid", ErrInvalidPostProcess)
	}
	if err := postValidateSize(width, height); err != nil {
		return err
	}
	if dev == nil {
		return gpu.Error{Code: gpu.ErrDeviceLost, Message: "render3d: nil device"}
	}
	p.width, p.height = width, height
	_ = postCloseAll(p.cachedBG)
	p.cachedSrc = nil
	p.cachedDepth = nil
	p.cachedNormal = nil
	p.cachedBG = nil
	return nil
}

// Apply evaluates screen-space reflections reconstructing view-space normals from depthTex, writing the composited image into dstColor (or the swapchain when dstColor is nil).
func (p *SSRPass) Apply(dev *gpu.Device, rec RenderPassRecorder, srcColor, depthTex, dstColor *gpu.Texture) error {
	return p.ApplyWithNormals(dev, rec, srcColor, depthTex, nil, dstColor)
}

// ApplyWithNormals evaluates screen-space reflections using optional normalRoughnessTex (view-space normal encoded as rgb*0.5+0.5 and linear roughness in alpha); when normalRoughnessTex is nil, normals are reconstructed from depthTex.
func (p *SSRPass) ApplyWithNormals(dev *gpu.Device, rec RenderPassRecorder, srcColor, depthTex, normalRoughnessTex, dstColor *gpu.Texture) error {
	if dev == nil {
		return gpu.Error{Code: gpu.ErrDeviceLost, Message: "render3d: nil device"}
	}
	if err := p.ensureLive(dev); err != nil {
		return err
	}
	if rec == nil {
		return fmt.Errorf("%w: nil render pass recorder", ErrInvalidPostProcess)
	}
	if srcColor == nil || !srcColor.Valid() {
		return fmt.Errorf("%w: invalid source color texture", ErrInvalidPostProcess)
	}
	if depthTex == nil || !depthTex.Valid() {
		return fmt.Errorf("%w: invalid depth texture", ErrInvalidPostProcess)
	}
	if normalRoughnessTex != nil && !normalRoughnessTex.Valid() {
		return fmt.Errorf("%w: invalid normal/roughness texture", ErrInvalidPostProcess)
	}
	if dstColor != nil && !dstColor.Valid() {
		return fmt.Errorf("%w: invalid destination texture", ErrInvalidPostProcess)
	}
	if err := postCheckInputs(p.width, p.height, srcColor, depthTex, dstColor); err != nil {
		return err
	}
	if normalRoughnessTex != nil {
		if d := normalRoughnessTex.Desc(); d.Width != p.width || d.Height != p.height {
			return fmt.Errorf("%w: normal/roughness texture is %dx%d, pass is %dx%d", ErrInvalidPostProcess, d.Width, d.Height, p.width, p.height)
		}
		if dstColor != nil && dstColor == normalRoughnessTex {
			return fmt.Errorf("%w: destination texture is also an input", ErrInvalidPostProcess)
		}
	}
	dstFmt, err := postDestFormat(dstColor, p.colorFormat, p.outputFormat)
	if err != nil {
		return err
	}
	return p.applyTo(dev, rec, srcColor, depthTex, normalRoughnessTex, dstColor, dstFmt)
}

func (p *SSRPass) applyTo(dev *gpu.Device, rec RenderPassRecorder, srcColor, depthTex, normalRoughnessTex, dstColor *gpu.Texture, dstFmt gpu.TextureFormat) error {
	proj, invProj := p.cfg.resolveMatrices(p.width, p.height)
	bindNormal := p.fallbackNormal
	var hasNormal float32
	if normalRoughnessTex != nil && normalRoughnessTex.Valid() {
		bindNormal = normalRoughnessTex
		hasNormal = 1.0
	}

	buf := p.scratch[:]
	postPutMat4(buf, 0, proj)
	postPutMat4(buf, 64, invProj)
	postPutFloat32(buf, 128, float32(p.cfg.MaxSteps))
	postPutFloat32(buf, 132, float32(p.cfg.BinarySteps))
	postPutFloat32(buf, 136, p.cfg.Stride)
	postPutFloat32(buf, 140, p.cfg.MaxDistance)
	postPutFloat32(buf, 144, p.cfg.DepthTolerance)
	postPutFloat32(buf, 148, p.cfg.FadeIn)
	postPutFloat32(buf, 152, p.cfg.FadeOut)
	postPutFloat32(buf, 156, p.cfg.RoughnessCutoff)
	postPutFloat32(buf, 160, 1.0/float32(p.width))
	postPutFloat32(buf, 164, 1.0/float32(p.height))
	postPutFloat32(buf, 168, p.cfg.Intensity)
	postPutFloat32(buf, 172, hasNormal)
	epoch := dev.Epoch()
	if !p.uniformUploaded || p.lastDev != dev || p.lastEpoch != epoch || p.lastUniform != p.scratch {
		dev.WriteBuffer(p.uniBuf, 0, buf)
		p.lastUniform = p.scratch
		p.lastDev = dev
		p.lastEpoch = epoch
		p.uniformUploaded = true
	}

	if p.cachedSrc != srcColor || p.cachedDepth != depthTex || p.cachedNormal != bindNormal || !p.cachedBG.Valid() {
		bg, err := dev.CreateBindGroupDesc(p.cx, gpu.BindGroupDesc{
			Label:  p.label + ".bg",
			Layout: p.layout,
			Entries: []gpu.BindGroupEntry{
				{Binding: 0, Buffer: p.uniBuf, Size: postSSRUniformSize},
				{Binding: 1, Texture: srcColor},
				{Binding: 2, Texture: depthTex},
				{Binding: 3, Texture: bindNormal},
				{Binding: 4, Sampler: p.linearSamp},
				{Binding: 5, Sampler: p.nearestSamp},
			},
		})
		if err != nil {
			return err
		}
		_ = postCloseAll(p.cachedBG)
		p.cachedSrc = srcColor
		p.cachedDepth = depthTex
		p.cachedNormal = bindNormal
		p.cachedBG = bg
	}

	pipe := postPickPipeline(dstFmt, p.colorFormat, p.pipe, p.outPipe)
	drawPostFullscreenScratch(rec, p.passLabel, dstColor, pipe, p.cachedBG, p.vb, &p.colorAtt)
	return nil
}

// Close releases all GPU resources owned by p. It is safe to call on a nil receiver or more than once.
func (p *SSRPass) Close() error {
	if p == nil || p.closed {
		return nil
	}
	p.closed = true
	p.cachedSrc = nil
	p.cachedDepth = nil
	p.cachedNormal = nil
	return postCloseAll(
		p.cachedBG,
		p.fallbackNormal,
		p.pipe, p.outPipe, p.layout,
		p.uniBuf, p.linearSamp, p.nearestSamp, p.vb,
	)
}
