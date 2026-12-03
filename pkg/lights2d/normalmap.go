package lights2d

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultLightZ            = 32
	defaultDirectionalHeight = 0.5
)

// ShadeNormalMap computes tangent-space normal-mapped lighting for diffuse
// using normalMap, placing the sprite's top-left corner at (spriteX, spriteY).
//
// Normal vectors are decoded from normalMap RGB channels as
// (nx, ny, nz) = (2*R - 1, 2*G - 1, 2*B - 1) and normalized. Each pixel's
// diffuse RGB is modulated by ambient combined with every light's color,
// intensity, blend mode, attenuation, and max(0, N·L), where L points from the
// pixel toward (light.X, light.Y, effectiveHeight). Alpha is preserved from
// diffuse.
//
// If diffuse is nil, ShadeNormalMap returns nil. If normalMap is nil, a flat
// forward-facing normal (0, 0, 1) is used.
func ShadeNormalMap(diffuse, normalMap *image.NRGBA, spriteX, spriteY float32, ambient core.Color, lights []*Light, lightZ float32) *image.NRGBA {
	return ShadeNormalMapWithOccluders(diffuse, normalMap, spriteX, spriteY, ambient, lights, lightZ, nil)
}

// ShadeNormalMapWithOccluders behaves like ShadeNormalMap and also tests
// line-of-sight shadow occlusion against occluders for lights with CastShadows
// enabled.
func ShadeNormalMapWithOccluders(diffuse, normalMap *image.NRGBA, spriteX, spriteY float32, ambient core.Color, lights []*Light, lightZ float32, occluders []Occluder) *image.NRGBA {
	if diffuse == nil {
		return nil
	}
	out := image.NewNRGBA(diffuse.Bounds())
	shadeNormalMapInto(out, diffuse, normalMap, spriteX, spriteY, ambient, lights, nil, lightZ, occluders, ^uint32(0))
	return out
}

// ShadeNormalMap shades diffuse using normalMap with the scene's Ambient,
// Lights, DirectionalLights, and Occluders, leaving occluders out when
// DisableShadows is set.
func (s *Scene) ShadeNormalMap(diffuse, normalMap *image.NRGBA, spriteX, spriteY, lightZ float32) *image.NRGBA {
	return s.ShadeNormalMapMask(diffuse, normalMap, spriteX, spriteY, lightZ, ^uint32(0))
}

// ShadeNormalMapMask shades diffuse using normalMap against lights and
// directional lights matching itemMask. An itemMask of 0 returns an unlit copy
// of diffuse.
func (s *Scene) ShadeNormalMapMask(diffuse, normalMap *image.NRGBA, spriteX, spriteY, lightZ float32, itemMask uint32) *image.NRGBA {
	if diffuse == nil {
		return nil
	}
	out := image.NewNRGBA(diffuse.Bounds())
	if itemMask == 0 {
		copy(out.Pix, diffuse.Pix)
		return out
	}
	if s == nil {
		shadeNormalMapInto(out, diffuse, normalMap, spriteX, spriteY, 0, nil, nil, lightZ, nil, itemMask)
		return out
	}
	shadeNormalMapInto(out, diffuse, normalMap, spriteX, spriteY, s.Ambient, s.Lights, s.DirectionalLights, lightZ, s.shadowOccluders(), itemMask)
	return out
}

type activeNormalLight struct {
	light   *Light
	lr, lg  float64
	lb      float64
	scale   float64
	lz      float64
	occSegs []seg64
}

type activeNormalDirLight struct {
	dl         *DirectionalLight
	lr, lg, lb float64
	scale      float64
	lx, ly, lz float64
	dx, dy     float64
	occSegs    []seg64
}

func shadeNormalMapInto(dst, diffuse, normalMap *image.NRGBA, spriteX, spriteY float32, ambient core.Color, lights []*Light, dirLights []*DirectionalLight, lightZ float32, occluders []Occluder, itemMask uint32) {
	rect := diffuse.Bounds()
	w, h := rect.Dx(), rect.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	if itemMask == 0 {
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			dRow := (y - rect.Min.Y) * diffuse.Stride
			oRow := (y - dst.Rect.Min.Y) * dst.Stride
			copy(dst.Pix[oRow:oRow+w*4], diffuse.Pix[dRow:dRow+w*4])
		}
		return
	}

	if !isFinite32(spriteX) || !isFinite32(spriteY) {
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			dRow := (y - rect.Min.Y) * diffuse.Stride
			oRow := (y - dst.Rect.Min.Y) * dst.Stride
			copy(dst.Pix[oRow:oRow+w*4], diffuse.Pix[dRow:dRow+w*4])
		}
		return
	}
	if !isFinite32(lightZ) || lightZ <= 0 {
		lightZ = defaultLightZ
	}

	ar, ag, ab, aa := ambient.Components()
	ambR, ambG, ambB := ar*aa, ag*aa, ab*aa

	sx0, sy0 := float64(spriteX), float64(spriteY)
	sx1, sy1 := sx0+float64(w), sy0+float64(h)

	active := make([]activeNormalLight, 0, len(lights))
	for _, l := range lights {
		if l == nil || !l.Enabled || !isFinite32(l.X) || !isFinite32(l.Y) ||
			!isFinite32(l.Radius) || !isFinite32(l.Intensity) || l.Radius <= 0 || l.Intensity <= 0 {
			continue
		}
		if !itemMatchesMask(itemMask, l.ItemMask) {
			continue
		}
		lr, lg, lb, la := l.Color.Components()
		if la <= 0 {
			continue
		}
		lx, ly, r := float64(l.X), float64(l.Y), float64(l.Radius)
		if lx+r < sx0 || lx-r > sx1 || ly+r < sy0 || ly-r > sy1 {
			continue
		}
		lz := float64(lightZ)
		if isFinite32(l.Height) && l.Height > 0 {
			lz = float64(l.Height)
		}
		al := activeNormalLight{
			light: l,
			lr:    lr,
			lg:    lg,
			lb:    lb,
			scale: la * float64(l.Intensity),
			lz:    lz,
		}
		if l.CastShadows && len(occluders) > 0 {
			maskSegs := appendOccluderSegmentsForMask(nil, occluders, l.ShadowMask)
			if len(maskSegs) > 0 {
				var pad float64
				if isFinite32(l.ShadowSoftness) && l.ShadowSoftness > 0 {
					pad = float64(l.ShadowSoftness)
				}
				bMinX := math.Min(lx-pad, sx0)
				bMaxX := math.Max(lx+pad, sx1)
				bMinY := math.Min(ly-pad, sy0)
				bMaxY := math.Max(ly+pad, sy1)
				for _, seg := range maskSegs {
					if seg.maxX < bMinX || seg.minX > bMaxX || seg.maxY < bMinY || seg.minY > bMaxY {
						continue
					}
					al.occSegs = append(al.occSegs, seg)
				}
			}
		}
		active = append(active, al)
	}

	activeDirs := make([]activeNormalDirLight, 0, len(dirLights))
	for _, dl := range dirLights {
		if dl == nil || dl.Disabled || !isFinite32(dl.Energy) || dl.Energy <= 0 || !isFinite32(dl.Angle) {
			continue
		}
		if !itemMatchesMask(itemMask, dl.ItemMask) {
			continue
		}
		lr, lg, lb, la := dl.Color.Components()
		if la <= 0 {
			continue
		}
		sinA, cosA := math.Sincos(float64(dl.Angle))
		hz := float64(dl.Height)
		if !isFinite64(hz) || hz <= 0 {
			hz = defaultDirectionalHeight
		}
		lx, ly, lz := -cosA, -sinA, hz
		lLen := math.Sqrt(lx*lx + ly*ly + lz*lz)
		if lLen > 1e-6 {
			inv := 1.0 / lLen
			lx *= inv
			ly *= inv
			lz *= inv
		}
		ad := activeNormalDirLight{
			dl:    dl,
			lr:    lr,
			lg:    lg,
			lb:    lb,
			scale: la * float64(dl.Energy),
			lx:    lx,
			ly:    ly,
			lz:    lz,
			dx:    cosA,
			dy:    sinA,
		}
		if dl.CastShadows && len(occluders) > 0 {
			ad.occSegs = appendOccluderSegmentsForMask(nil, occluders, dl.ShadowMask)
		}
		activeDirs = append(activeDirs, ad)
	}

	var nmRect image.Rectangle
	if normalMap != nil {
		nmRect = normalMap.Bounds()
	}

	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		py := spriteY + float32(y-rect.Min.Y) + 0.5
		py64 := float64(py)
		dRow := (y - rect.Min.Y) * diffuse.Stride
		oRow := (y - dst.Rect.Min.Y) * dst.Stride

		for x := rect.Min.X; x < rect.Max.X; x++ {
			di := dRow + (x-rect.Min.X)*4
			oi := oRow + (x-dst.Rect.Min.X)*4

			da := diffuse.Pix[di+3]
			if da == 0 {
				dst.Pix[oi+0] = 0
				dst.Pix[oi+1] = 0
				dst.Pix[oi+2] = 0
				dst.Pix[oi+3] = 0
				continue
			}

			// Decode tangent-space normal (2*C - 1), defaulting to (0, 0, 1).
			nx, ny, nz := 0.0, 0.0, 1.0
			if normalMap != nil && x >= nmRect.Min.X && x < nmRect.Max.X && y >= nmRect.Min.Y && y < nmRect.Max.Y {
				ni := normalMap.PixOffset(x, y)
				nx = float64(normalMap.Pix[ni+0])*(2.0/255.0) - 1.0
				ny = float64(normalMap.Pix[ni+1])*(2.0/255.0) - 1.0
				nz = float64(normalMap.Pix[ni+2])*(2.0/255.0) - 1.0
				nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nLen > 1e-6 {
					inv := 1.0 / nLen
					nx *= inv
					ny *= inv
					nz *= inv
				} else {
					nx, ny, nz = 0, 0, 1
				}
			}

			px := spriteX + float32(x-rect.Min.X) + 0.5
			px64 := float64(px)

			tr, tg, tb := ambR, ambG, ambB
			for _, al := range active {
				atten := float64(al.light.AttenuationAt(px, py))
				if atten <= 0 {
					continue
				}
				vis := 1.0
				if len(al.occSegs) > 0 {
					samples := softPointSampleCount(al.light.ShadowSoftness)
					origins := softPointOffsets(al.light.X, al.light.Y, al.light.ShadowSoftness)
					hits := 0
					for i := range samples {
						if visibleSegments(float64(origins[i].X), float64(origins[i].Y), px64, py64, al.occSegs) {
							hits++
						}
					}
					vis = float64(hits) / float64(samples)
					if vis <= 0 {
						continue
					}
				}
				lx := float64(al.light.X) - px64
				ly := float64(al.light.Y) - py64
				lLen := math.Sqrt(lx*lx + ly*ly + al.lz*al.lz)
				var ndotl float64
				if lLen > 1e-6 {
					ndotl = (nx*lx + ny*ly + nz*al.lz) / lLen
				} else {
					ndotl = nz
				}
				if ndotl <= 0 {
					continue
				}
				contrib := al.scale * atten * ndotl * vis
				switch al.light.Blend {
				case BlendSubtract:
					tr = max(0, tr-al.lr*contrib)
					tg = max(0, tg-al.lg*contrib)
					tb = max(0, tb-al.lb*contrib)
				case BlendMix:
					m := clamp01(contrib)
					tr = tr*(1-m) + al.lr*m
					tg = tg*(1-m) + al.lg*m
					tb = tb*(1-m) + al.lb*m
				default:
					tr += al.lr * contrib
					tg += al.lg * contrib
					tb += al.lb * contrib
				}
			}

			for _, ad := range activeDirs {
				ndotl := nx*ad.lx + ny*ad.ly + nz*ad.lz
				if ndotl <= 0 {
					continue
				}
				vis := 1.0
				if len(ad.occSegs) > 0 {
					maxDist := float64(ad.dl.MaxDistance)
					if !isFinite64(maxDist) {
						maxDist = 0
					}
					angles, count := softDirectionalAngles(ad.dl.Angle, ad.dl.ShadowSoftness)
					hits := 0
					for i := range count {
						sinA, cosA := math.Sincos(angles[i])
						if directionalVisible(px64, py64, cosA, sinA, maxDist, ad.occSegs) {
							hits++
						}
					}
					vis = float64(hits) / float64(count)
					if vis <= 0 {
						continue
					}
				}
				contrib := ad.scale * ndotl * vis
				switch ad.dl.Blend {
				case BlendSubtract:
					tr = max(0, tr-ad.lr*contrib)
					tg = max(0, tg-ad.lg*contrib)
					tb = max(0, tb-ad.lb*contrib)
				case BlendMix:
					m := clamp01(contrib)
					tr = tr*(1-m) + ad.lr*m
					tg = tg*(1-m) + ad.lg*m
					tb = tb*(1-m) + ad.lb*m
				default:
					tr += ad.lr * contrib
					tg += ad.lg * contrib
					tb += ad.lb * contrib
				}
			}

			dst.Pix[oi+0] = clampByte(float64(diffuse.Pix[di+0]) * tr)
			dst.Pix[oi+1] = clampByte(float64(diffuse.Pix[di+1]) * tg)
			dst.Pix[oi+2] = clampByte(float64(diffuse.Pix[di+2]) * tb)
			dst.Pix[oi+3] = da
		}
	}
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func nrgbaToPremultipliedRGBA(dst *image.RGBA, src *image.NRGBA) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	for y := range h {
		sRow := y * src.Stride
		dRow := y * dst.Stride
		for x := range w {
			si := sRow + x*4
			di := dRow + x*4
			a := src.Pix[si+3]
			switch a {
			case 0:
				dst.Pix[di+0] = 0
				dst.Pix[di+1] = 0
				dst.Pix[di+2] = 0
				dst.Pix[di+3] = 0
			case 255:
				dst.Pix[di+0] = src.Pix[si+0]
				dst.Pix[di+1] = src.Pix[si+1]
				dst.Pix[di+2] = src.Pix[si+2]
				dst.Pix[di+3] = 255
			default:
				a16 := uint16(a)
				dst.Pix[di+0] = uint8((uint16(src.Pix[si+0])*a16 + 127) / 255)
				dst.Pix[di+1] = uint8((uint16(src.Pix[si+1])*a16 + 127) / 255)
				dst.Pix[di+2] = uint8((uint16(src.Pix[si+2])*a16 + 127) / 255)
				dst.Pix[di+3] = a
			}
		}
	}
}

type normalSpriteKey struct {
	diffuse       *image.NRGBA
	normalMap     *image.NRGBA
	x, y, lightZ  float32
	lightMask     uint32
	ambient       core.Color
	lightCount    int
	dirLightCount int
	occluderCount int
	hash          uint64
}

// NormalSprite shades a diffuse/normal-map sprite pair against a lighting Scene.
//
// Draw uses the GPU Kage normal-map shader (NormalMapShader) against up to
// MaxGPUNormalLights point/spot lights and MaxGPUDirectionalLights directional
// lights when shaders are available and PreferCPU is false, uploading Diffuse
// and NormalMap pixels only when they change. Where shaders are unavailable or
// PreferCPU is true (or when calling ImageSource directly), it falls back to
// cached CPU ShadeNormalMap shading.
type NormalSprite struct {
	// Diffuse is the unlit straight-alpha sprite image.
	Diffuse *image.NRGBA
	// NormalMap is the tangent-space normal map matching Diffuse.
	NormalMap *image.NRGBA
	// X and Y are the sprite's top-left position in world coordinates.
	X, Y float32
	// LightZ is the default elevation of 2D lights above the sprite plane when a
	// light's Height is <= 0. NewNormalSprite initializes it to 32.
	LightZ float32
	// LightMask is a 32-bit bitmask matched against Light.ItemMask and
	// DirectionalLight.ItemMask. Zero matches every light.
	LightMask uint32
	// PreferCPU forces Draw to use the cached CPU ShadeNormalMap path even when
	// GPU Kage shaders are available.
	PreferCPU bool

	shaded   *image.NRGBA
	pixels   *image.RGBA
	version  uint64
	lastKey  normalSpriteKey
	valid    bool
	gpuCache gpuNormalSpriteCache
	gpuBufs  normalShaderUniformBufs
}

// NewNormalSprite returns a NormalSprite with a default LightZ of 32.
func NewNormalSprite(diffuse, normalMap *image.NRGBA) *NormalSprite {
	return &NormalSprite{
		Diffuse:   diffuse,
		NormalMap: normalMap,
		LightZ:    defaultLightZ,
	}
}

func (ns *NormalSprite) effectiveItemMask() uint32 {
	if ns == nil || ns.LightMask == 0 {
		return ^uint32(0)
	}
	return ns.LightMask
}

// Invalidate marks both the cached CPU shaded image and uploaded GPU source
// textures stale so the next ImageSource or Draw call recomputes/re-uploads
// them. Call this after mutating Diffuse or NormalMap pixels in place.
func (ns *NormalSprite) Invalidate() {
	if ns != nil {
		ns.valid = false
		ns.gpuCache.dirty = true
	}
}

// Shaded returns the most recently computed straight-alpha CPU shaded image, or
// nil if ImageSource has not been called yet.
func (ns *NormalSprite) Shaded() *image.NRGBA {
	if ns == nil {
		return nil
	}
	return ns.shaded
}

// ImageSource returns a core.ImageSource backed by premultiplied Pixels shaded
// on the CPU by scene. Repeated calls with unchanged inputs return the cached
// ImageSource with the same Version and perform no re-shading.
func (ns *NormalSprite) ImageSource(scene *Scene) core.ImageSource {
	if ns == nil || ns.Diffuse == nil {
		return core.ImageSource{}
	}
	rect := ns.Diffuse.Bounds()
	w, h := rect.Dx(), rect.Dy()
	if w <= 0 || h <= 0 {
		return core.ImageSource{}
	}

	key := ns.cacheKey(scene)
	if !ns.valid || ns.lastKey != key {
		if ns.shaded == nil || ns.shaded.Rect != rect {
			ns.shaded = image.NewNRGBA(rect)
		}
		rgbaRect := image.Rect(0, 0, w, h)
		if ns.pixels == nil || ns.pixels.Rect != rgbaRect {
			ns.pixels = image.NewRGBA(rgbaRect)
		}
		var ambient core.Color
		var lights []*Light
		var dirLights []*DirectionalLight
		var occluders []Occluder
		if scene != nil {
			ambient = scene.Ambient
			lights = scene.Lights
			dirLights = scene.DirectionalLights
			occluders = scene.shadowOccluders()
		}
		shadeNormalMapInto(ns.shaded, ns.Diffuse, ns.NormalMap, ns.X, ns.Y, ambient, lights, dirLights, ns.LightZ, occluders, ns.effectiveItemMask())
		nrgbaToPremultipliedRGBA(ns.pixels, ns.shaded)
		ns.version++
		ns.lastKey = key
		ns.valid = true
	}

	return core.ImageSource{
		Pixels:  ns.pixels,
		Version: ns.version,
		Size:    core.Size{Width: core.Points(w), Height: core.Points(h)},
	}
}

// Draw shades and draws the sprite into d at (ns.X, ns.Y). When GPU shaders are available, PreferCPU is false, and no shadow-casting light could be blocked by the scene's occluders, Draw runs the Kage normal-map shader on the GPU via Drawing.SetShader; otherwise it uses the CPU ImageSource path, which raycasts per-pixel shadows against Occluders (the shader does not test occluders).
func (ns *NormalSprite) Draw(d *core.Drawing, scene *Scene) {
	if ns == nil || d == nil {
		return
	}
	if !ns.PreferCPU && !scene.needsCPUShadows(ns.effectiveItemMask()) && ns.drawGPU(d, scene) {
		return
	}
	src := ns.ImageSource(scene)
	if src.Empty() {
		return
	}
	d.DrawImage(src, ns.X, ns.Y)
}

// needsCPUShadows reports whether an enabled shadow-casting light or directional light reaching itemMask could be blocked by s's occluders, which only the CPU shading path tests.
func (s *Scene) needsCPUShadows(itemMask uint32) bool {
	if s == nil || len(s.shadowOccluders()) == 0 {
		return false
	}
	for _, l := range s.Lights {
		if l != nil && l.Enabled && l.CastShadows && itemMatchesMask(itemMask, l.ItemMask) {
			return true
		}
	}
	for _, dl := range s.DirectionalLights {
		if dl != nil && !dl.Disabled && dl.CastShadows && itemMatchesMask(itemMask, dl.ItemMask) {
			return true
		}
	}
	return false
}

func (ns *NormalSprite) cacheKey(scene *Scene) normalSpriteKey {
	const (
		fnvOffset = 14695981039346656037
		fnvPrime  = 1099511628211
	)
	h := uint64(fnvOffset)
	mix32 := func(v uint32) {
		h ^= uint64(v)
		h *= fnvPrime
	}
	mixF32 := func(v float32) {
		// Normalize -0 to +0 so keys match identically.
		if v == 0 {
			v = 0
		}
		mix32(math.Float32bits(v))
	}
	mixBool := func(b bool) {
		if b {
			mix32(1)
		} else {
			mix32(0)
		}
	}

	r := ns.Diffuse.Bounds()
	mix32(uint32(r.Min.X))
	mix32(uint32(r.Min.Y))
	mix32(uint32(r.Max.X))
	mix32(uint32(r.Max.Y))
	if ns.NormalMap != nil {
		nr := ns.NormalMap.Bounds()
		mix32(uint32(nr.Min.X))
		mix32(uint32(nr.Min.Y))
		mix32(uint32(nr.Max.X))
		mix32(uint32(nr.Max.Y))
	}

	key := normalSpriteKey{
		diffuse:   ns.Diffuse,
		normalMap: ns.NormalMap,
		x:         ns.X,
		y:         ns.Y,
		lightZ:    ns.LightZ,
		lightMask: ns.LightMask,
	}
	if scene != nil {
		key.ambient = scene.Ambient
		key.lightCount = len(scene.Lights)
		key.dirLightCount = len(scene.DirectionalLights)
		key.occluderCount = len(scene.shadowOccluders())
		mix32(uint32(scene.Ambient))
		for _, l := range scene.Lights {
			if l == nil {
				mix32(0)
				continue
			}
			mix32(1)
			mixF32(l.X)
			mixF32(l.Y)
			mixF32(l.Radius)
			mix32(uint32(l.Color))
			mixF32(l.Intensity)
			mixF32(l.Falloff)
			mixF32(l.ConeAngle)
			mixF32(l.ConeSpread)
			mixBool(l.CastShadows)
			mixBool(l.Enabled)
			mix32(uint32(l.Blend))
			mixF32(l.ShadowSoftness)
			mixF32(l.Height)
			mix32(l.ItemMask)
			mix32(l.ShadowMask)
		}
		for _, dl := range scene.DirectionalLights {
			if dl == nil {
				mix32(0)
				continue
			}
			mix32(1)
			mixF32(dl.Angle)
			mix32(uint32(dl.Color))
			mixF32(dl.Energy)
			mixF32(dl.MaxDistance)
			mix32(uint32(dl.Blend))
			mixBool(dl.CastShadows)
			mixF32(dl.ShadowSoftness)
			mixF32(dl.Height)
			mix32(dl.ItemMask)
			mix32(dl.ShadowMask)
			mixBool(dl.Disabled)
		}
		for _, occ := range scene.shadowOccluders() {
			mix32(occ.LightMask)
			mix32(uint32(len(occ.Vertices)))
			for _, pt := range occ.Vertices {
				mixF32(float32(pt.X))
				mixF32(float32(pt.Y))
			}
			mix32(uint32(len(occ.Segments)))
			for _, seg := range occ.Segments {
				mixF32(float32(seg.A.X))
				mixF32(float32(seg.A.Y))
				mixF32(float32(seg.B.X))
				mixF32(float32(seg.B.Y))
			}
		}
	}
	key.hash = h
	return key
}
