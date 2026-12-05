package scenemodel

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math"
	"slices"

	"github.com/nsgo-dev/game/internal/glbchunk"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/gpu"
)

// ExportOptions configures ExportGLB.
type ExportOptions struct {
	// IncludeHidden also exports the nodes that are not EffectiveVisible or not EffectiveEnabled, with their subtrees. By default they are skipped, as AppendDrawItems skips them. glTF has no visibility flag, so an included hidden node is visible in the exported file.
	IncludeHidden bool
}

// ExportReport lists what ExportGLB could not write.
type ExportReport struct {
	// Omitted holds one line per item left out of the file, in the order the export met them, such as `material 1: normal texture "models/crate.glb image 1"` or `terrain "hills"`.
	Omitted []string
}

// ExportGLB writes the scene b holds as a binary glTF 2.0 (.glb) file to w, and reports what it left out.
//
// Nodes: every scene3d node under b's layer nodes (and, for a Built from BuildObject or BuildPrefab, under its root object nodes) becomes a glTF node, in the scene3d tree's child order, which is document order for the nodes Build made. A node keeps its name (the layer name, the object ID or the model node name), its parent and children, and its current Local transform as translation, rotation and scale, so exporting after a cutscene's TimelinePlayer.Seek writes the posed scene. The layer and root object nodes are the roots of the file's one scene; the transform of the parent b was built under is not written. Nodes that are not EffectiveVisible or EffectiveEnabled are skipped with their subtrees unless ExportOptions.IncludeHidden is set.
//
// Geometry: a node that draws one of b.Drawables gets a glTF mesh with one triangle primitive per Part, with POSITION, NORMAL, TANGENT, TEXCOORD_0, TEXCOORD_1 and COLOR_0 for the attributes the part's render3d.Mesh has, and its indices. Parts that share a MeshID share their accessors, and nodes whose parts have the same MeshIDs and MaterialIDs share one glTF mesh, so instanced models and grid map tiles are written once. Only LOD level 0 is written.
//
// Materials: one glTF material per MaterialID with the base color, metallic, roughness and emissive factors (an emissive above 1 through KHR_materials_emissive_strength), the alpha mode and cutoff, and double-sidedness. A base color texture with a decoded Image is embedded as PNG with its sampler, and a non-identity UVTransform is written as KHR_texture_transform on it. KTX2 textures, the metallic-roughness, normal, occlusion and emissive maps, coarser LOD levels, lightmaps and terrains are not written; each is listed in the returned ExportReport. Lights, cameras, skins and animations are not exported.
//
// The output is deterministic: the same scene gives byte-identical files.
func ExportGLB(b *Built, w io.Writer, opts ExportOptions) (ExportReport, error) {
	if b == nil {
		return ExportReport{}, errors.New("scenemodel: ExportGLB: nil Built")
	}
	e := &glbExporter{
		opts:      opts,
		drawables: make(map[*scene3d.Node]*Drawable, len(b.Drawables)),
		nodeIndex: make(map[*scene3d.Node]int),
		prims:     make(map[uint32]glbPrimitiveData),
		meshes:    make(map[string]int),
		materials: make(map[uint32]int),
		images:    make(map[*Texture]int),
		samplers:  make(map[glbSampler]int),
		reported:  make(map[string]bool),
		extUsed:   make(map[string]bool),
	}
	for _, d := range b.Drawables {
		e.drawables[d.Node] = d
	}
	var roots []int
	for _, n := range exportRoots(&b.Nodes3D) {
		i, ok, err := e.node(n)
		if err != nil {
			return ExportReport{}, err
		}
		if ok {
			roots = append(roots, i)
		}
	}
	for _, t := range b.TerrainList {
		if e.exported(t.Node) {
			e.omit(fmt.Sprintf("terrain %q", t.Object))
		}
	}

	doc := glbDocument{
		Asset:       glbAsset{Version: "2.0", Generator: "nsgo-dev/game scenemodel"},
		Nodes:       e.nodes,
		Meshes:      e.gltfMeshes,
		Materials:   e.gltfMaterials,
		Textures:    e.textures,
		Images:      e.gltfImages,
		Samplers:    e.gltfSamplers,
		Accessors:   e.accessors,
		BufferViews: e.bufferViews,
	}
	if len(roots) > 0 {
		// glTF requires at least one node in scenes[].nodes, so an export with nothing to write has no scene at all.
		scene := 0
		doc.Scene = &scene
		doc.Scenes = []glbScene{{Nodes: roots}}
	}
	if e.bin.Len() > 0 {
		doc.Buffers = []glbBuffer{{ByteLength: e.bin.Len()}}
	}
	for ext := range e.extUsed {
		doc.ExtensionsUsed = append(doc.ExtensionsUsed, ext)
	}
	slices.Sort(doc.ExtensionsUsed)
	jsonDoc, err := json.Marshal(doc)
	if err != nil {
		return ExportReport{}, fmt.Errorf("scenemodel: ExportGLB: %w", err)
	}
	out, err := glbchunk.Encode(jsonDoc, e.bin.Bytes())
	if err != nil {
		return ExportReport{}, fmt.Errorf("scenemodel: ExportGLB: %w", err)
	}
	if _, err := w.Write(out); err != nil {
		return ExportReport{}, err
	}
	return ExportReport{Omitted: e.omitted}, nil
}

// exportRoots returns the nodes of nodes that have no layer or object node above them: the layer nodes for a Built from Build, the root object nodes for one from BuildObject or BuildPrefab. They are ordered by their position among their parent's children, which is document order, and by name when they have different parents.
func exportRoots(nodes *sceneformat.Nodes3D) []*scene3d.Node {
	own := make(map[*scene3d.Node]bool, len(nodes.Layers)+len(nodes.Objects))
	for _, n := range nodes.Layers {
		own[n] = true
	}
	for _, n := range nodes.Objects {
		own[n] = true
	}
	var roots []*scene3d.Node
	for n := range own {
		if !own[n.Parent()] {
			roots = append(roots, n)
		}
	}
	childIndex := func(n *scene3d.Node) int {
		if p := n.Parent(); p != nil {
			return slices.Index(p.Children(), n)
		}
		return -1
	}
	slices.SortFunc(roots, func(a, b *scene3d.Node) int {
		if c := childIndex(a) - childIndex(b); c != 0 {
			return c
		}
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
	return roots
}

type glbExporter struct {
	opts      ExportOptions
	drawables map[*scene3d.Node]*Drawable

	bin           bytes.Buffer
	nodes         []glbNode
	nodeIndex     map[*scene3d.Node]int
	gltfMeshes    []glbMesh
	gltfMaterials []glbMaterial
	textures      []glbTexture
	gltfImages    []glbImage
	gltfSamplers  []glbSampler
	accessors     []glbAccessor
	bufferViews   []glbBufferView

	// prims maps a MeshID to its written accessors, meshes a parts signature to its glTF mesh, materials a MaterialID to its glTF material, images a texture to its glTF texture, and samplers a sampler to its index.
	prims     map[uint32]glbPrimitiveData
	meshes    map[string]int
	materials map[uint32]int
	images    map[*Texture]int
	samplers  map[glbSampler]int

	omitted  []string
	reported map[string]bool
	extUsed  map[string]bool
}

// node writes n and its subtree depth first and returns n's glTF node index, or false when n is hidden and skipped.
func (e *glbExporter) node(n *scene3d.Node) (int, bool, error) {
	if !e.opts.IncludeHidden && (!n.EffectiveVisible() || !n.EffectiveEnabled()) {
		return 0, false, nil
	}
	idx := len(e.nodes)
	e.nodes = append(e.nodes, glbNode{Name: n.Name})
	e.nodeIndex[n] = idx
	setTRS(&e.nodes[idx], n.Local)
	if d := e.drawables[n]; d != nil && len(d.Parts) > 0 {
		m, err := e.mesh(d)
		if err != nil {
			return 0, false, fmt.Errorf("scenemodel: ExportGLB: object %q node %q: %w", d.Object, n.Name, err)
		}
		e.nodes[idx].Mesh = &m
	}
	var children []int
	for _, c := range n.Children() {
		ci, ok, err := e.node(c)
		if err != nil {
			return 0, false, err
		}
		if ok {
			children = append(children, ci)
		}
	}
	e.nodes[idx].Children = children
	return idx, true, nil
}

// exported reports whether n was written as a glTF node.
func (e *glbExporter) exported(n *scene3d.Node) bool {
	_, ok := e.nodeIndex[n]
	return ok
}

func (e *glbExporter) omit(what string) {
	if !e.reported[what] {
		e.reported[what] = true
		e.omitted = append(e.omitted, what)
	}
}

// setTRS writes t into n, leaving out the parts equal to glTF's defaults. The rotation is normalized, since glTF requires a unit quaternion.
func setTRS(n *glbNode, t math3d.Transform) {
	if t.Pos != (math3d.Vec3{}) {
		n.Translation = &[3]float32{t.Pos.X, t.Pos.Y, t.Pos.Z}
	}
	q := t.Rot
	if l := float32(math.Sqrt(float64(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W))); l > 0 && l != 1 {
		q = math3d.Quat{X: q.X / l, Y: q.Y / l, Z: q.Z / l, W: q.W / l}
	} else if l == 0 {
		q = math3d.Quat{W: 1}
	}
	if q != (math3d.Quat{W: 1}) {
		n.Rotation = &[4]float32{q.X, q.Y, q.Z, q.W}
	}
	if t.Scale != (math3d.Vec3{X: 1, Y: 1, Z: 1}) {
		n.Scale = &[3]float32{t.Scale.X, t.Scale.Y, t.Scale.Z}
	}
}

// mesh returns the glTF mesh of d's parts, writing it the first time a node draws those parts.
func (e *glbExporter) mesh(d *Drawable) (int, error) {
	key := make([]byte, 0, len(d.Parts)*8)
	for _, p := range d.Parts {
		key = binary.LittleEndian.AppendUint32(key, p.MeshID)
		key = binary.LittleEndian.AppendUint32(key, p.MaterialID)
	}
	if i, ok := e.meshes[string(key)]; ok {
		return i, nil
	}
	var m glbMesh
	for _, p := range d.Parts {
		data, err := e.primitive(p)
		if err != nil {
			return 0, err
		}
		mat, err := e.material(p)
		if err != nil {
			return 0, err
		}
		m.Primitives = append(m.Primitives, glbPrimitive{Attributes: data.attributes, Indices: data.indices, Material: mat})
	}
	i := len(e.gltfMeshes)
	e.gltfMeshes = append(e.gltfMeshes, m)
	e.meshes[string(key)] = i
	return i, nil
}

// glbPrimitiveData is the accessors written for one MeshID.
type glbPrimitiveData struct {
	attributes map[string]int
	indices    *int
}

const (
	glbArrayBuffer        = 34962
	glbElementArrayBuffer = 34963
	glbFloat              = 5126
	glbUnsignedShort      = 5123
	glbUnsignedInt        = 5125
)

// primitive writes the accessors of p's mesh, once per MeshID.
func (e *glbExporter) primitive(p Part) (glbPrimitiveData, error) {
	if data, ok := e.prims[p.MeshID]; ok {
		return data, nil
	}
	if len(p.LODs) > 1 {
		e.omit(fmt.Sprintf("mesh %d: %d coarser LOD levels", p.MeshID, len(p.LODs)-1))
	}
	if p.Lightmap != nil {
		e.omit(fmt.Sprintf("mesh %d: lightmap", p.MeshID))
	}
	m := p.Mesh
	if err := m.Validate(); err != nil {
		return glbPrimitiveData{}, fmt.Errorf("mesh %d: %w", p.MeshID, err)
	}
	data := glbPrimitiveData{attributes: make(map[string]int)}

	minP, maxP := m.Positions[0], m.Positions[0]
	pos := make([]float32, 0, len(m.Positions)*3)
	for _, v := range m.Positions {
		minP, maxP = minP.Min(v), maxP.Max(v)
		pos = append(pos, v.X, v.Y, v.Z)
	}
	data.attributes["POSITION"] = e.floatAccessor(pos, len(m.Positions), "VEC3", []float32{minP.X, minP.Y, minP.Z}, []float32{maxP.X, maxP.Y, maxP.Z})
	if len(m.Normals) > 0 {
		v := make([]float32, 0, len(m.Normals)*3)
		for _, n := range m.Normals {
			v = append(v, n.X, n.Y, n.Z)
		}
		data.attributes["NORMAL"] = e.floatAccessor(v, len(m.Normals), "VEC3", nil, nil)
	}
	if len(m.Tangents) > 0 {
		v := make([]float32, 0, len(m.Tangents)*4)
		for _, t := range m.Tangents {
			v = append(v, t.X, t.Y, t.Z, t.W)
		}
		data.attributes["TANGENT"] = e.floatAccessor(v, len(m.Tangents), "VEC4", nil, nil)
	}
	if len(m.UVs) > 0 {
		data.attributes["TEXCOORD_0"] = e.floatAccessor(vec2s(m.UVs), len(m.UVs), "VEC2", nil, nil)
	}
	if len(m.UV2s) > 0 {
		data.attributes["TEXCOORD_1"] = e.floatAccessor(vec2s(m.UV2s), len(m.UV2s), "VEC2", nil, nil)
	}
	if len(m.Colors) > 0 {
		// render3d.Mesh colors are sRGB 0xRRGGBBAA; glTF's COLOR_0 is linear.
		v := make([]float32, 0, len(m.Colors)*4)
		for _, c := range m.Colors {
			u := uint32(c)
			v = append(v,
				render3d.SRGBToLinearChannel(float32(u>>24&0xff)/255),
				render3d.SRGBToLinearChannel(float32(u>>16&0xff)/255),
				render3d.SRGBToLinearChannel(float32(u>>8&0xff)/255),
				float32(u&0xff)/255)
		}
		data.attributes["COLOR_0"] = e.floatAccessor(v, len(m.Colors), "VEC4", nil, nil)
	}
	if len(m.Indices) > 0 {
		var buf []byte
		comp := glbUnsignedInt
		// uint16 when every index fits below the primitive restart value 0xFFFF, which glTF forbids as an index.
		if len(m.Positions) <= math.MaxUint16 {
			comp = glbUnsignedShort
			buf = make([]byte, 0, len(m.Indices)*2)
			for _, i := range m.Indices {
				buf = binary.LittleEndian.AppendUint16(buf, uint16(i))
			}
		} else {
			buf = make([]byte, 0, len(m.Indices)*4)
			for _, i := range m.Indices {
				buf = binary.LittleEndian.AppendUint32(buf, i)
			}
		}
		acc := len(e.accessors)
		e.accessors = append(e.accessors, glbAccessor{BufferView: e.bufferView(buf, glbElementArrayBuffer), ComponentType: comp, Count: len(m.Indices), Type: "SCALAR"})
		data.indices = &acc
	}
	e.prims[p.MeshID] = data
	return data, nil
}

func vec2s(vs []math3d.Vec2) []float32 {
	out := make([]float32, 0, len(vs)*2)
	for _, v := range vs {
		out = append(out, v.X, v.Y)
	}
	return out
}

func (e *glbExporter) floatAccessor(values []float32, count int, typ string, minV, maxV []float32) int {
	buf := make([]byte, 0, len(values)*4)
	for _, f := range values {
		buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(f))
	}
	i := len(e.accessors)
	e.accessors = append(e.accessors, glbAccessor{BufferView: e.bufferView(buf, glbArrayBuffer), ComponentType: glbFloat, Count: count, Type: typ, Min: minV, Max: maxV})
	return i
}

// bufferView appends data to the BIN chunk at a 4-byte aligned offset and returns its buffer view.
func (e *glbExporter) bufferView(data []byte, target int) int {
	for e.bin.Len()%4 != 0 {
		e.bin.WriteByte(0)
	}
	i := len(e.bufferViews)
	e.bufferViews = append(e.bufferViews, glbBufferView{ByteOffset: e.bin.Len(), ByteLength: len(data), Target: target})
	e.bin.Write(data)
	return i
}

// material returns the glTF material of p's MaterialID, writing it the first time a part uses it.
func (e *glbExporter) material(p Part) (int, error) {
	if i, ok := e.materials[p.MaterialID]; ok {
		return i, nil
	}
	m := p.Material
	gm := glbMaterial{PBR: glbPBR{
		BaseColorFactor: [4]float32{m.BaseColor.X, m.BaseColor.Y, m.BaseColor.Z, m.BaseColor.W},
		MetallicFactor:  m.Metallic,
		RoughnessFactor: m.Roughness,
	}, DoubleSided: m.DoubleSided}
	if m.Emissive != (math3d.Vec3{}) {
		strength := max(m.Emissive.X, m.Emissive.Y, m.Emissive.Z)
		factor := [3]float32{m.Emissive.X, m.Emissive.Y, m.Emissive.Z}
		if strength > 1 {
			// glTF's emissiveFactor is limited to [0, 1]; the rest goes in KHR_materials_emissive_strength.
			factor = [3]float32{m.Emissive.X / strength, m.Emissive.Y / strength, m.Emissive.Z / strength}
			gm.Extensions = &glbMaterialExtensions{EmissiveStrength: &glbEmissiveStrength{EmissiveStrength: strength}}
			e.extUsed["KHR_materials_emissive_strength"] = true
		}
		gm.EmissiveFactor = &factor
	}
	switch m.AlphaMode {
	case render3d.AlphaMask:
		gm.AlphaMode = string(gltf.AlphaMask)
		cutoff := m.AlphaCutoff
		gm.AlphaCutoff = &cutoff
	case render3d.AlphaBlend:
		gm.AlphaMode = string(gltf.AlphaBlend)
	}
	i := len(e.gltfMaterials)
	if t := m.BaseColorTexture; t != nil {
		if t.Image == nil {
			e.omit(fmt.Sprintf("material %d: base color texture %q (KTX2)", i, t.Name))
		} else {
			ti, err := e.texture(t)
			if err != nil {
				return 0, fmt.Errorf("material %d: base color texture %q: %w", i, t.Name, err)
			}
			info := &glbTextureInfo{Index: ti}
			if uv := m.UVTransform.Normalized(); uv != render3d.IdentityUVTransform() {
				info.Extensions = &glbTextureInfoExtensions{Transform: &glbTextureTransform{Offset: uv.Offset, Scale: uv.Scale}}
				e.extUsed["KHR_texture_transform"] = true
			}
			gm.PBR.BaseColorTexture = info
		}
	}
	for _, other := range []struct {
		name string
		tex  *Texture
	}{
		{"metallic-roughness texture", m.MetallicRoughnessTexture},
		{"normal texture", m.NormalTexture},
		{"occlusion texture", m.OcclusionTexture},
		{"emissive texture", m.EmissiveTexture},
	} {
		if other.tex != nil {
			e.omit(fmt.Sprintf("material %d: %s %q", i, other.name, other.tex.Name))
		}
	}
	e.gltfMaterials = append(e.gltfMaterials, gm)
	e.materials[p.MaterialID] = i
	return i, nil
}

// texture returns the glTF texture of t, embedding its image as PNG the first time a material uses it.
func (e *glbExporter) texture(t *Texture) (int, error) {
	if i, ok := e.images[t]; ok {
		return i, nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, t.Image); err != nil {
		return 0, err
	}
	img := len(e.gltfImages)
	e.gltfImages = append(e.gltfImages, glbImage{BufferView: e.bufferView(buf.Bytes(), 0), MimeType: "image/png"})
	s := gltfSamplerOf(t.Sampler, t.Mipmaps)
	si, ok := e.samplers[s]
	if !ok {
		si = len(e.gltfSamplers)
		e.gltfSamplers = append(e.gltfSamplers, s)
		e.samplers[s] = si
	}
	i := len(e.textures)
	e.textures = append(e.textures, glbTexture{Sampler: si, Source: img})
	e.images[t] = i
	return i, nil
}

// gltfSamplerOf is the inverse of render3d.SamplerOptionsFromGLTF.
func gltfSamplerOf(o render3d.SamplerOptions, mipmaps bool) glbSampler {
	filter := func(f gpu.FilterMode) gltf.FilterMode {
		if f == gpu.FilterNearest {
			return gltf.FilterNearest
		}
		return gltf.FilterLinear
	}
	minFilter := filter(o.MinFilter)
	if mipmaps {
		switch {
		case o.MinFilter == gpu.FilterNearest && o.MipmapFilter == gpu.FilterNearest:
			minFilter = gltf.FilterNearestMipmapNearest
		case o.MinFilter == gpu.FilterNearest:
			minFilter = gltf.FilterNearestMipmapLinear
		case o.MipmapFilter == gpu.FilterNearest:
			minFilter = gltf.FilterLinearMipmapNearest
		default:
			minFilter = gltf.FilterLinearMipmapLinear
		}
	}
	wrap := func(a gpu.AddressMode) gltf.WrapMode {
		switch a {
		case gpu.AddressClampToEdge:
			return gltf.WrapClampToEdge
		case gpu.AddressMirrorRepeat:
			return gltf.WrapMirroredRepeat
		}
		return gltf.WrapRepeat
	}
	return glbSampler{MagFilter: filter(o.MagFilter), MinFilter: minFilter, WrapS: wrap(o.AddressU), WrapT: wrap(o.AddressV)}
}

// The glTF JSON types ExportGLB writes. Struct fields keep the key order fixed, and attribute maps are written with sorted keys by encoding/json.
type (
	glbDocument struct {
		Asset          glbAsset        `json:"asset"`
		ExtensionsUsed []string        `json:"extensionsUsed,omitempty"`
		Scene          *int            `json:"scene,omitempty"`
		Scenes         []glbScene      `json:"scenes,omitempty"`
		Nodes          []glbNode       `json:"nodes,omitempty"`
		Meshes         []glbMesh       `json:"meshes,omitempty"`
		Materials      []glbMaterial   `json:"materials,omitempty"`
		Textures       []glbTexture    `json:"textures,omitempty"`
		Images         []glbImage      `json:"images,omitempty"`
		Samplers       []glbSampler    `json:"samplers,omitempty"`
		Accessors      []glbAccessor   `json:"accessors,omitempty"`
		BufferViews    []glbBufferView `json:"bufferViews,omitempty"`
		Buffers        []glbBuffer     `json:"buffers,omitempty"`
	}
	glbAsset struct {
		Version   string `json:"version"`
		Generator string `json:"generator"`
	}
	glbScene struct {
		Nodes []int `json:"nodes"`
	}
	glbNode struct {
		Name        string      `json:"name,omitempty"`
		Children    []int       `json:"children,omitempty"`
		Mesh        *int        `json:"mesh,omitempty"`
		Translation *[3]float32 `json:"translation,omitempty"`
		Rotation    *[4]float32 `json:"rotation,omitempty"`
		Scale       *[3]float32 `json:"scale,omitempty"`
	}
	glbMesh struct {
		Primitives []glbPrimitive `json:"primitives"`
	}
	glbPrimitive struct {
		Attributes map[string]int `json:"attributes"`
		Indices    *int           `json:"indices,omitempty"`
		Material   int            `json:"material"`
	}
	glbMaterial struct {
		PBR            glbPBR                 `json:"pbrMetallicRoughness"`
		EmissiveFactor *[3]float32            `json:"emissiveFactor,omitempty"`
		AlphaMode      string                 `json:"alphaMode,omitempty"`
		AlphaCutoff    *float32               `json:"alphaCutoff,omitempty"`
		DoubleSided    bool                   `json:"doubleSided,omitempty"`
		Extensions     *glbMaterialExtensions `json:"extensions,omitempty"`
	}
	glbPBR struct {
		BaseColorFactor  [4]float32      `json:"baseColorFactor"`
		BaseColorTexture *glbTextureInfo `json:"baseColorTexture,omitempty"`
		MetallicFactor   float32         `json:"metallicFactor"`
		RoughnessFactor  float32         `json:"roughnessFactor"`
	}
	glbMaterialExtensions struct {
		EmissiveStrength *glbEmissiveStrength `json:"KHR_materials_emissive_strength,omitempty"`
	}
	glbEmissiveStrength struct {
		EmissiveStrength float32 `json:"emissiveStrength"`
	}
	glbTextureInfo struct {
		Index      int                       `json:"index"`
		Extensions *glbTextureInfoExtensions `json:"extensions,omitempty"`
	}
	glbTextureInfoExtensions struct {
		Transform *glbTextureTransform `json:"KHR_texture_transform,omitempty"`
	}
	glbTextureTransform struct {
		Offset [2]float32 `json:"offset"`
		Scale  [2]float32 `json:"scale"`
	}
	glbTexture struct {
		Sampler int `json:"sampler"`
		Source  int `json:"source"`
	}
	glbImage struct {
		BufferView int    `json:"bufferView"`
		MimeType   string `json:"mimeType"`
	}
	glbSampler struct {
		MagFilter gltf.FilterMode `json:"magFilter"`
		MinFilter gltf.FilterMode `json:"minFilter"`
		WrapS     gltf.WrapMode   `json:"wrapS"`
		WrapT     gltf.WrapMode   `json:"wrapT"`
	}
	glbAccessor struct {
		BufferView    int       `json:"bufferView"`
		ComponentType int       `json:"componentType"`
		Count         int       `json:"count"`
		Type          string    `json:"type"`
		Min           []float32 `json:"min,omitempty"`
		Max           []float32 `json:"max,omitempty"`
	}
	glbBufferView struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
		Target     int `json:"target,omitempty"`
	}
	glbBuffer struct {
		ByteLength int `json:"byteLength"`
	}
)
