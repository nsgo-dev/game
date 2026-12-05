package scenemodel

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

// Normal maps on Renderer's lit path (#3213). A part whose material has a NormalTexture and whose mesh has UVs gets one tangent per vertex at Build; Renderer uploads them as a second vertex buffer and draws the part with a pipeline variant that binds the normal map next to the base color and perturbs the shading normal with the interpolated tangent frame. The frame comes from vertex data only, never from dpdx/dpdy: on NSGo's software GPU derivatives are always zero. Parts without a normal map keep their meshes, pipelines and bind groups exactly as before.

// normalMapPipelineBit is set in the render3d.DrawItem PipelineID of a part Renderer draws with its normal map; the bits below it are DrawPipeline's and mirroredPipeline.
const normalMapPipelineBit uint32 = 8

// normalMapTangentLocation is the shader @location of the tangent attribute in the normal-mapped pipelines' second vertex buffer.
const normalMapTangentLocation = 3

// normalMapTangentStride is the byte size of one tangent, a vec4 whose W is the handedness.
const normalMapTangentStride = 16

// normalMapParamsSize is the byte size of the normal-mapped material uniform: the normal scale in X, the rest reserved.
const normalMapParamsSize = 16

// withNormalMapTangents returns m with the tangents mat's normal map is shaded with, and whether it has them: tangents as written when there is one per position (a glTF primitive's TANGENT), generated from m's positions, normals and UVs otherwise. m comes back as it is when mat has no normal map or m has no UVs; that part draws unperturbed.
func withNormalMapTangents(m render3d.Mesh, mat *Material, written []math3d.Vec4) (render3d.Mesh, bool, error) {
	if mat.NormalTexture == nil || len(m.UVs) == 0 || len(m.UVs) != len(m.Positions) {
		return m, false, nil
	}
	if len(written) == len(m.Positions) && len(m.Normals) == len(m.Positions) {
		m.Tangents = written
		return m, true, nil
	}
	m.Tangents = nil
	if err := m.GenerateTangents(); err != nil {
		return render3d.Mesh{}, false, err
	}
	// GenerateTangents points the bitangent, cross(normal, tangent) * W, along increasing V. glTF and the primitive shapes run V down the image, while a normal map's green channel points up it, as glTF's TANGENT does, so flip the handedness.
	for i := range m.Tangents {
		m.Tangents[i].W = -m.Tangents[i].W
	}
	return m, true, nil
}

// drawsNormalMap reports whether Renderer draws p with its material's normal map: it has one, at a scale other than 0, and p's mesh has tangents.
func drawsNormalMap(p *Part) bool {
	return p.Material.NormalTexture != nil && p.Material.NormalScale != 0 && len(p.Mesh.Tangents) > 0 && len(p.Mesh.Tangents) == len(p.Mesh.Positions)
}

// partPipeline is the render3d.DrawItem PipelineID Renderer gives p: DrawPipeline of its material, with normalMapPipelineBit when it draws its normal map.
func partPipeline(p *Part) uint32 {
	id := DrawPipeline(p.Material)
	if drawsNormalMap(p) {
		id |= normalMapPipelineBit
	}
	return id
}

// normalMapWGSLEdits turn the lit scene shader into its normal-mapped variant. Each old string must occur in the source.
var normalMapWGSLEdits = []struct{ old, new string }{
	{
		"@group(3) @binding(1) var base_samp: sampler;\n",
		`@group(3) @binding(1) var base_samp: sampler;

struct NormalMapParams {
	params: vec4<f32>, // x=normal scale
}

@group(3) @binding(2) var normal_tex: texture_2d<f32>;
@group(3) @binding(3) var normal_samp: sampler;
@group(3) @binding(4) var<uniform> normal_map: NormalMapParams;
`,
	},
	{
		"\t@location(2) uv: vec2<f32>,\n}\n\nstruct VertexOut {",
		"\t@location(2) uv: vec2<f32>,\n\t@location(3) tangent: vec4<f32>,\n}\n\nstruct VertexOut {",
	},
	{
		"\t@location(2) uv: vec2<f32>,\n}\n\n@vertex",
		"\t@location(2) uv: vec2<f32>,\n\t@location(3) world_tangent: vec4<f32>,\n}\n\n@vertex",
	},
	{
		"\tout.world_normal = (pbr_draw.normal_matrix * vec4<f32>(in.normal, 0.0)).xyz;\n",
		`	out.world_normal = (pbr_draw.normal_matrix * vec4<f32>(in.normal, 0.0)).xyz;
	// The tangent follows U and the bitangent V of the UVs the map is sampled at: a negative uv_transform scale on U reverses the tangent, and one on either axis flips the bitangent. A model matrix with a negative determinant (a mirrored part) flips cross(N, T) against the transformed bitangent, so it flips the handedness too.
	let u_sign = select(1.0, -1.0, pbr_draw.uv_transform.x < 0.0);
	let v_sign = select(1.0, -1.0, pbr_draw.uv_transform.y < 0.0);
	let m0 = pbr_draw.model[0].xyz;
	let m1 = pbr_draw.model[1].xyz;
	let m2 = pbr_draw.model[2].xyz;
	let det_sign = select(1.0, -1.0, dot(cross(m0, m1), m2) < 0.0);
	out.world_tangent = vec4<f32>((pbr_draw.model * vec4<f32>(in.tangent.xyz * u_sign, 0.0)).xyz, in.tangent.w * u_sign * v_sign * det_sign);
`,
	},
	{
		"\tlet texel = textureSample(base_tex, base_samp, in.uv);\n",
		"\tlet texel = textureSample(base_tex, base_samp, in.uv);\n\tlet normal_texel = textureSample(normal_tex, normal_samp, in.uv);\n",
	},
	{
		`	var n = normalize(in.world_normal);
	if (pbr_draw.pbr_params.w > 0.5 && !front_facing) {
		n = -n;
	}
`,
		`	// Tangent frame from the vertex tangent, not from derivatives, which the software GPU does not have.
	var n = normalize(in.world_normal);
	var t = in.world_tangent.xyz - n * dot(n, in.world_tangent.xyz);
	if (dot(t, t) > 1e-12) {
		t = normalize(t);
		var b = cross(n, t) * select(1.0, -1.0, in.world_tangent.w < 0.0);
		if (pbr_draw.pbr_params.w > 0.5 && !front_facing) {
			n = -n;
			t = -t;
			b = -b;
		}
		let tn = vec3<f32>((normal_texel.xy * 2.0 - 1.0) * normal_map.params.x, normal_texel.z * 2.0 - 1.0);
		n = normalize(t * tn.x + b * tn.y + n * tn.z);
	} else if (pbr_draw.pbr_params.w > 0.5 && !front_facing) {
		n = -n;
	}
`,
	},
}

// normalMappedWGSL returns the normal-mapped variant of the lit scene shader src.
func normalMappedWGSL(src string) (string, error) {
	for _, e := range normalMapWGSLEdits {
		if !strings.Contains(src, e.old) {
			return "", fmt.Errorf("scenemodel: normal-mapped shader: the lit shader has no %q", e.old)
		}
		src = strings.Replace(src, e.old, e.new, 1)
	}
	return src, nil
}

// normalMapTangentLayout is the second vertex buffer of the normal-mapped pipelines: one tangent per vertex.
func normalMapTangentLayout() gpu.VertexBufferLayout {
	return gpu.VertexBufferLayout{
		Stride:     normalMapTangentStride,
		StepMode:   gpu.StepVertex,
		Attributes: []gpu.VertexAttribute{{Format: gpu.VertexFloat32x4, Offset: 0, Location: normalMapTangentLocation}},
	}
}

// createNormalMapLayout creates the BaseColorGroup layout of the normal-mapped pipelines: the base color texture and sampler, the normal map and its sampler, and the normal map uniform.
func (r *Renderer) createNormalMapLayout(label string) error {
	var err error
	r.normalTexLayout, err = r.dev.CreateBindGroupLayoutDesc(nil, gpu.BindGroupLayoutDesc{
		Label: label + ".normalmap",
		Entries: []gpu.BindGroupLayoutEntry{
			{Binding: 0, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
			{Binding: 1, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
			{Binding: 2, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
			{Binding: 3, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
			{Binding: 4, Visibility: gpu.StageFragment, Type: gpu.BindingUniform},
		},
	})
	if err != nil {
		return fmt.Errorf("scenemodel: normal map layout: %w", err)
	}
	return nil
}

// createNormalMapPipeline creates the normal-mapped variant of the lit pipeline desc, whose shader module was compiled from src, as r.normalPipes[id].
func (r *Renderer) createNormalMapPipeline(desc gpu.PipelineDesc, src string, id int) error {
	nsrc, err := normalMappedWGSL(src)
	if err != nil {
		return err
	}
	mod, err := gpu.CompileWGSL(nsrc)
	if err != nil {
		return fmt.Errorf("scenemodel: compile normal-mapped shader: %w", err)
	}
	desc.Label += ".normalmap"
	desc.Layouts = append(desc.Layouts[:BaseColorGroup:BaseColorGroup], r.normalTexLayout)
	desc.Vertex.Module = mod
	desc.Fragment.Module = mod
	desc.VertexBuffers = []gpu.VertexBufferLayout{render3d.MeshVertexLayout(), normalMapTangentLayout()}
	pipe, err := r.dev.CreatePipeline(nil, desc)
	if err != nil {
		return fmt.Errorf("scenemodel: normal-mapped pipeline %d: %w", id, err)
	}
	r.normalPipes[id] = pipe
	return nil
}

// uploadTangents creates the tangent vertex buffer of the mesh in slot when m has tangents, and returns nil when it has none.
func (r *Renderer) uploadTangents(slot uint32, m render3d.Mesh) (*gpu.Buffer, error) {
	if len(m.Tangents) == 0 || len(m.Tangents) != len(m.Positions) {
		return nil, nil
	}
	data := make([]byte, len(m.Tangents)*normalMapTangentStride)
	for i, t := range m.Tangents {
		o := i * normalMapTangentStride
		binary.LittleEndian.PutUint32(data[o:], math.Float32bits(t.X))
		binary.LittleEndian.PutUint32(data[o+4:], math.Float32bits(t.Y))
		binary.LittleEndian.PutUint32(data[o+8:], math.Float32bits(t.Z))
		binary.LittleEndian.PutUint32(data[o+12:], math.Float32bits(t.W))
	}
	buf, err := r.dev.CreateBuffer(nil, gpu.BufferDesc{
		Label:    fmt.Sprintf("%s.mesh.%d tangents", r.label, slot),
		Size:     uint64(len(data)),
		Usage:    gpu.UsageVertex | gpu.UsageCopyDst,
		Data:     data,
		Retained: r.opts.Retained,
	})
	if err != nil {
		return nil, err
	}
	r.residentBufferBytes += buf.Size()
	return buf, nil
}

// releaseTangents closes sm's tangent buffer.
func (r *Renderer) releaseTangents(sm *sharedMesh) {
	if sm.tangents == nil {
		return
	}
	r.residentBufferBytes -= min(r.residentBufferBytes, sm.tangents.Size())
	_ = sm.tangents.Close()
	sm.tangents = nil
}

// materialNormalMap is what a sharedMaterial drawn with its normal map holds besides its base color group: the linear normal map texture, its sampler, the normal scale uniform and the normal-mapped BaseColorGroup.
type materialNormalMap struct {
	tex     *render3d.GPUTexture
	sampler *sharedSampler
	params  *gpu.Buffer
	group   *gpu.BindGroup
}

// acquireNormalMap uploads mat's normal map as linear data with its sampler and scale, or returns nil when Renderer does not draw mat's normal map.
func (r *Renderer) acquireNormalMap(obj string, mat *Material) (*materialNormalMap, error) {
	t := mat.NormalTexture
	if t == nil || mat.NormalScale == 0 {
		return nil, nil
	}
	nm := &materialNormalMap{}
	var err error
	if nm.sampler, err = r.acquireSampler(t.Sampler); err != nil {
		return nil, fmt.Errorf("scenemodel: object %q normal map %s sampler: %w", obj, t.Name, err)
	}
	if nm.tex, err = r.uploadTextureSync(r.label+" normal "+t.Name, t, false); err != nil {
		r.releaseNormalMap(nm)
		return nil, fmt.Errorf("scenemodel: object %q normal map %s: %w", obj, t.Name, err)
	}
	r.residentTextureBytes += nm.tex.ByteSize()
	var params [normalMapParamsSize]byte
	binary.LittleEndian.PutUint32(params[0:], math.Float32bits(mat.NormalScale))
	if nm.params, err = r.dev.CreateBuffer(nil, gpu.BufferDesc{
		Label:    r.label + ".normalmap " + t.Name,
		Size:     normalMapParamsSize,
		Usage:    gpu.UsageUniform | gpu.UsageCopyDst,
		Data:     params[:],
		Retained: r.opts.Retained,
	}); err != nil {
		r.releaseNormalMap(nm)
		return nil, fmt.Errorf("scenemodel: object %q normal map %s uniform: %w", obj, t.Name, err)
	}
	r.residentBufferBytes += normalMapParamsSize
	return nm, nil
}

// bindNormalMap creates nm's normal-mapped BaseColorGroup over the base color texture tex and sampler samp the material's plain group binds. It does nothing for a nil nm.
func (r *Renderer) bindNormalMap(nm *materialNormalMap, tex *render3d.GPUTexture, samp *render3d.GPUSampler) error {
	if nm == nil {
		return nil
	}
	bg, err := r.dev.CreateBindGroupDesc(nil, gpu.BindGroupDesc{
		Label:  r.label + ".normalmap",
		Layout: r.normalTexLayout,
		Entries: []gpu.BindGroupEntry{
			{Binding: 0, Texture: tex.Texture()},
			{Binding: 1, Sampler: samp.Sampler()},
			{Binding: 2, Texture: nm.tex.Texture()},
			{Binding: 3, Sampler: nm.sampler.gpu.Sampler()},
			{Binding: 4, Buffer: nm.params, Size: normalMapParamsSize},
		},
	})
	if err != nil {
		return err
	}
	nm.group = bg
	return nil
}

// releaseNormalMap closes what acquireNormalMap and bindNormalMap made for nm. It does nothing for a nil nm.
func (r *Renderer) releaseNormalMap(nm *materialNormalMap) {
	if nm == nil {
		return
	}
	if nm.group != nil {
		_ = nm.group.Close()
		nm.group = nil
	}
	if nm.params != nil {
		r.residentBufferBytes -= min(r.residentBufferBytes, normalMapParamsSize)
		_ = nm.params.Close()
		nm.params = nil
	}
	if nm.tex != nil {
		r.residentTextureBytes -= min(r.residentTextureBytes, nm.tex.ByteSize())
		_ = nm.tex.Close()
		nm.tex = nil
	}
	if nm.sampler != nil {
		r.releaseSampler(nm.sampler)
		nm.sampler = nil
	}
}
