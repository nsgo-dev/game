package lights2d

import (
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	// MaxGPUNormalLights is the maximum number of point/spot lights evaluated
	// per draw in the GPU normal-map Kage shader.
	MaxGPUNormalLights = 32
	// MaxGPUDirectionalLights is the maximum number of directional lights
	// evaluated per draw in the GPU normal-map Kage shader.
	MaxGPUDirectionalLights = 4
)

// normalMapKageSource is the Kage fragment shader that shades a diffuse sprite
// (image0) using a tangent-space normal map (image1) against up to
// MaxGPUNormalLights point/spot lights and MaxGPUDirectionalLights directional
// lights in a single GPU pass.
const normalMapKageSource = `package main

var Ambient vec4
var SpritePos vec2
var DefaultLightZ float
var LightCount float
var DirLightCount float
var HasNormalMap float
var LightPosRadiusHeight [32]vec4
var LightColorScale [32]vec4
var LightConeFalloffBlend [32]vec4
var DirLightDirBlend [4]vec4
var DirLightColorScale [4]vec4

func wrapAngle(a float) float {
	return a - 6.2831853*floor((a+3.14159265)/6.2831853)
}

func Fragment(dst vec4, pos vec2) vec4 {
	diff := image0At(dst.xy)
	if diff.a <= 0.0 {
		return vec4(0.0)
	}

	n := vec3(0.0, 0.0, 1.0)
	if HasNormalMap > 0.5 {
		ns := image1At(dst.xy)
		if ns.a > 0.001 {
			raw := ns.rgb / ns.a
			nv := raw*2.0 - vec3(1.0)
			nLen := length(nv)
			if nLen > 0.0001 {
				n = nv / nLen
			}
		}
	}

	worldPos := SpritePos + pos
	lit := Ambient.rgb * Ambient.a

	for i := 0; i < 32; i++ {
		if float(i) >= LightCount {
			break
		}
		prh := LightPosRadiusHeight[i]
		cs := LightColorScale[i]
		cfb := LightConeFalloffBlend[i]

		radius := prh.z
		if radius <= 0.0 || cs.a <= 0.0 {
			continue
		}
		dxy := prh.xy - worldPos
		distSq := dot(dxy, dxy)
		if distSq >= radius*radius {
			continue
		}
		dist := sqrt(distSq)
		t := clamp(1.0-dist/radius, 0.0, 1.0)
		atten := pow(t, cfb.z)

		spread := cfb.y
		if spread > 0.0 && spread < 6.2831853 && dist > 0.0001 {
			halfSpread := spread * 0.5
			ang := atan2(-dxy.y, -dxy.x)
			angDiff := abs(wrapAngle(ang - cfb.x))
			if angDiff >= halfSpread {
				continue
			}
			u := clamp(angDiff/halfSpread, 0.0, 1.0)
			atten = atten * (1.0 - u*u*(3.0-2.0*u))
		}

		lz := prh.w
		if lz <= 0.0 {
			lz = DefaultLightZ
		}
		lVec := vec3(dxy.x, dxy.y, lz)
		lLen := length(lVec)
		ndotl := n.z
		if lLen > 0.0001 {
			ndotl = dot(n, lVec) / lLen
		}
		if ndotl <= 0.0 {
			continue
		}

		contrib := cs.a * atten * ndotl
		blend := cfb.w
		if blend > 1.5 {
			m := clamp(contrib, 0.0, 1.0)
			lit = mix(lit, cs.rgb, m)
		} else if blend > 0.5 {
			lit = max(vec3(0.0), lit-cs.rgb*contrib)
		} else {
			lit = lit + cs.rgb*contrib
		}
	}

	for j := 0; j < 4; j++ {
		if float(j) >= DirLightCount {
			break
		}
		db := DirLightDirBlend[j]
		cs := DirLightColorScale[j]
		if cs.a <= 0.0 {
			continue
		}
		ndotl := dot(n, db.xyz)
		if ndotl <= 0.0 {
			continue
		}
		contrib := cs.a * ndotl
		blend := db.w
		if blend > 1.5 {
			m := clamp(contrib, 0.0, 1.0)
			lit = mix(lit, cs.rgb, m)
		} else if blend > 0.5 {
			lit = max(vec3(0.0), lit-cs.rgb*contrib)
		} else {
			lit = lit + cs.rgb*contrib
		}
	}

	lit = max(lit, vec3(0.0))
	rgb := min(diff.rgb*lit, vec3(diff.a))
	return vec4(rgb, diff.a)
}
`

var (
	normalShaderOnce sync.Once
	normalShaderProg *core.ShaderProgram
	normalShaderErr  error

	flatNormalOnce sync.Once
	flatNormalSrc  core.ImageSource
)

// NormalMapShader returns the compiled Kage ShaderProgram that shades
// normal-mapped 2D sprites against up to MaxGPUNormalLights point/spot lights
// and MaxGPUDirectionalLights directional lights on the GPU.
//
// The program is compiled once on first use. On builds where shaders are
// unavailable (such as nsgo_noshader), NormalMapShader returns (nil, err)
// matching errors.ErrUnsupported, and callers fall back to CPU ShadeNormalMap.
func NormalMapShader() (*core.ShaderProgram, error) {
	normalShaderOnce.Do(func() {
		normalShaderProg, normalShaderErr = core.CompileShader(normalMapKageSource)
	})
	return normalShaderProg, normalShaderErr
}

func defaultFlatNormalSource() core.ImageSource {
	flatNormalOnce.Do(func() {
		img := image.NewRGBA(image.Rect(0, 0, 1, 1))
		img.SetRGBA(0, 0, color.RGBA{R: 128, G: 128, B: 255, A: 255})
		flatNormalSrc = core.ImageSource{
			Pixels:  img,
			Version: 1,
			Size:    core.Size{Width: 1, Height: 1},
		}
	})
	return flatNormalSrc
}

type normalShaderUniformBufs struct {
	posRadiusHeight  [MaxGPUNormalLights * 4]float32
	colorScale       [MaxGPUNormalLights * 4]float32
	coneFalloffBlend [MaxGPUNormalLights * 4]float32
	dirDirBlend      [MaxGPUDirectionalLights * 4]float32
	dirColorScale    [MaxGPUDirectionalLights * 4]float32
	uniforms         core.Uniforms
}

func (b *normalShaderUniformBufs) ensureMap() core.Uniforms {
	if b.uniforms == nil {
		b.uniforms = make(core.Uniforms, 11)
	}
	return b.uniforms
}

type gpuNormalSpriteCache struct {
	diffuseSrc    *image.NRGBA
	diffusePixels *image.RGBA
	diffuseVer    uint64

	normalSrc    *image.NRGBA
	normalPixels *image.RGBA
	normalVer    uint64

	dirty bool
}

// NormalMapPaint returns a core.ShaderPaint ready for Drawing.SetShader that
// shades a sprite covering [spriteX, spriteX+spriteW] x [spriteY, spriteY+spriteH]
// using normalMap (empty uses a flat forward normal) against active lights and
// directional lights matching itemMask.
//
// Pass itemMask == 0 to match all lights, or a specific 32-bit layer/object
// light mask. It returns (core.ShaderPaint{}, false) when GPU shaders are
// unavailable.
func (s *Scene) NormalMapPaint(normalMap core.ImageSource, spriteX, spriteY, spriteW, spriteH, lightZ float32, itemMask uint32) (core.ShaderPaint, bool) {
	var bufs normalShaderUniformBufs
	return s.normalMapPaintInto(&bufs, normalMap, spriteX, spriteY, spriteW, spriteH, lightZ, itemMask)
}

func (s *Scene) normalMapPaintInto(bufs *normalShaderUniformBufs, normalMap core.ImageSource, spriteX, spriteY, spriteW, spriteH, lightZ float32, itemMask uint32) (core.ShaderPaint, bool) {
	prog, err := NormalMapShader()
	if err != nil || prog == nil {
		return core.ShaderPaint{}, false
	}
	if !isFinite32(spriteX) || !isFinite32(spriteY) {
		return core.ShaderPaint{}, false
	}

	if itemMask == 0 {
		itemMask = ^uint32(0)
	}
	if !isFinite32(lightZ) || lightZ <= 0 {
		lightZ = defaultLightZ
	}

	var ambient core.Color
	lightCount := 0
	dirCount := 0

	cullByBounds := isFinite32(spriteW) && isFinite32(spriteH) && spriteW > 0 && spriteH > 0
	sx0, sy0 := float64(spriteX), float64(spriteY)
	var sx1, sy1 float64
	if cullByBounds {
		sx1, sy1 = sx0+float64(spriteW), sy0+float64(spriteH)
	}

	if s != nil {
		ambient = s.Ambient
		for _, l := range s.Lights {
			if lightCount >= MaxGPUNormalLights {
				break
			}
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
			if cullByBounds {
				lx, ly, r := float64(l.X), float64(l.Y), float64(l.Radius)
				if lx+r < sx0 || lx-r > sx1 || ly+r < sy0 || ly-r > sy1 {
					continue
				}
			}
			base := lightCount * 4
			bufs.posRadiusHeight[base+0] = l.X
			bufs.posRadiusHeight[base+1] = l.Y
			bufs.posRadiusHeight[base+2] = l.Radius
			if isFinite32(l.Height) && l.Height > 0 {
				bufs.posRadiusHeight[base+3] = l.Height
			} else {
				bufs.posRadiusHeight[base+3] = 0
			}

			bufs.colorScale[base+0] = float32(lr)
			bufs.colorScale[base+1] = float32(lg)
			bufs.colorScale[base+2] = float32(lb)
			bufs.colorScale[base+3] = float32(la * float64(l.Intensity))

			if l.isSpotlight() {
				bufs.coneFalloffBlend[base+0] = l.ConeAngle
				bufs.coneFalloffBlend[base+1] = l.ConeSpread
			} else {
				bufs.coneFalloffBlend[base+0] = 0
				bufs.coneFalloffBlend[base+1] = 0
			}
			bufs.coneFalloffBlend[base+2] = float32(l.effectiveFalloff())
			bufs.coneFalloffBlend[base+3] = float32(l.Blend)
			lightCount++
		}

		for _, dl := range s.DirectionalLights {
			if dirCount >= MaxGPUDirectionalLights {
				break
			}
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
			base := dirCount * 4
			bufs.dirDirBlend[base+0] = float32(lx)
			bufs.dirDirBlend[base+1] = float32(ly)
			bufs.dirDirBlend[base+2] = float32(lz)
			bufs.dirDirBlend[base+3] = float32(dl.Blend)

			bufs.dirColorScale[base+0] = float32(lr)
			bufs.dirColorScale[base+1] = float32(lg)
			bufs.dirColorScale[base+2] = float32(lb)
			bufs.dirColorScale[base+3] = float32(la * float64(dl.Energy))
			dirCount++
		}
	}

	hasNormal := float32(0)
	img1 := defaultFlatNormalSource()
	if !normalMap.Empty() {
		hasNormal = 1
		img1 = normalMap
	}

	u := bufs.ensureMap()
	u["Ambient"] = ambient
	u["SpritePos"] = []float32{spriteX, spriteY}
	u["DefaultLightZ"] = lightZ
	u["LightCount"] = float32(lightCount)
	u["DirLightCount"] = float32(dirCount)
	u["HasNormalMap"] = hasNormal
	u["LightPosRadiusHeight"] = bufs.posRadiusHeight[:lightCount*4]
	u["LightColorScale"] = bufs.colorScale[:lightCount*4]
	u["LightConeFalloffBlend"] = bufs.coneFalloffBlend[:lightCount*4]
	u["DirLightDirBlend"] = bufs.dirDirBlend[:dirCount*4]
	u["DirLightColorScale"] = bufs.dirColorScale[:dirCount*4]

	return prog.Paint(u, img1), true
}

func (ns *NormalSprite) ensureGPUTextures() (diffuseSrc, normalSrc core.ImageSource, w, h float32, ok bool) {
	if ns == nil || ns.Diffuse == nil {
		return core.ImageSource{}, core.ImageSource{}, 0, 0, false
	}
	rect := ns.Diffuse.Bounds()
	iw, ih := rect.Dx(), rect.Dy()
	if iw <= 0 || ih <= 0 {
		return core.ImageSource{}, core.ImageSource{}, 0, 0, false
	}

	c := &ns.gpuCache
	rgbaRect := image.Rect(0, 0, iw, ih)
	if c.dirty || c.diffuseSrc != ns.Diffuse || c.diffusePixels == nil || c.diffusePixels.Rect != rgbaRect {
		if c.diffusePixels == nil || c.diffusePixels.Rect != rgbaRect {
			c.diffusePixels = image.NewRGBA(rgbaRect)
		}
		nrgbaToPremultipliedRGBA(c.diffusePixels, ns.Diffuse)
		c.diffuseSrc = ns.Diffuse
		c.diffuseVer++
	}
	diffuseSrc = core.ImageSource{
		Pixels:  c.diffusePixels,
		Version: c.diffuseVer,
		Size:    core.Size{Width: core.Points(iw), Height: core.Points(ih)},
	}

	if ns.NormalMap != nil && !ns.NormalMap.Bounds().Empty() {
		nr := ns.NormalMap.Bounds()
		nw, nh := nr.Dx(), nr.Dy()
		nRect := image.Rect(0, 0, nw, nh)
		if c.dirty || c.normalSrc != ns.NormalMap || c.normalPixels == nil || c.normalPixels.Rect != nRect {
			if c.normalPixels == nil || c.normalPixels.Rect != nRect {
				c.normalPixels = image.NewRGBA(nRect)
			}
			nrgbaToPremultipliedRGBA(c.normalPixels, ns.NormalMap)
			c.normalSrc = ns.NormalMap
			c.normalVer++
		}
		normalSrc = core.ImageSource{
			Pixels:  c.normalPixels,
			Version: c.normalVer,
			Size:    core.Size{Width: core.Points(nw), Height: core.Points(nh)},
		}
	} else {
		c.normalSrc = nil
	}
	c.dirty = false
	return diffuseSrc, normalSrc, float32(iw), float32(ih), true
}

func (ns *NormalSprite) drawGPU(d *core.Drawing, scene *Scene) bool {
	diffSrc, normSrc, w, h, ok := ns.ensureGPUTextures()
	if !ok {
		return false
	}
	paint, ok := scene.normalMapPaintInto(&ns.gpuBufs, normSrc, ns.X, ns.Y, w, h, ns.LightZ, ns.effectiveItemMask())
	if !ok {
		return false
	}
	d.SetShader(paint)
	d.DrawImage(diffSrc, ns.X, ns.Y)
	d.ClearShader()
	return true
}
