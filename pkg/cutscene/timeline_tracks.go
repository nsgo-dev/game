package cutscene

import (
	"cmp"
	"fmt"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/particles"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	controlParticleStep           = time.Second / 60
	maxControlParticleSimSteps    = 3600 // cap deterministic Seek/Update replay at 60s of 60Hz ticks
	maxControlParticleSimDuration = maxControlParticleSimSteps * controlParticleStep
	maxTotalNestedCutscenes       = 256 // cap total nested cutscene instances across diamond DAGs
)

type nestingState struct {
	depth       int
	visited     map[string]bool
	chain       []string
	totalNested *int
}

type objectSnapshot struct {
	x, y, posZ         float32
	originX, originY   float32
	rotation           float32
	rotX, rotY, rotZ   float32
	scaleX             *float32
	scaleY             *float32
	scaleZ             *float32
	flipX, flipY       bool
	alpha              *float32
	effAlpha           float32
	spriteFrame        string
	hasSprite          bool
	components         map[string]map[string]any
	touchedByAnimation bool
	touchedByActivate  bool
}

type animClipRuntime struct {
	trackIdx int
	clipIdx  int
	target   string
	clip     Clip
	anim     *resource.Animation
}

type nestedCutsceneRuntime struct {
	trackIdx int
	clipIdx  int
	clip     Clip
	player   *TimelinePlayer
}

// particleControlRuntime is one control clip playing a particle definition: a 2D particles clip sets emitter, a particles3d clip sets emitter3D and leaves emitter nil.
type particleControlRuntime struct {
	trackIdx  int
	clipIdx   int
	target    string
	clip      Clip
	emitter   *particles.Emitter
	emitter3D *particles.Emitter3D
	// offset3D is the particles3d clip's offset in the target's local space (world space without a target), and rot3D the definition's own rotation, applied inside the target's.
	offset3D     math3d.Vec3
	rot3D        math3d.Quat
	simTime      time.Duration
	hasRemainder bool
	active       bool
}

func (pc *particleControlRuntime) reset() {
	if pc.emitter3D != nil {
		pc.emitter3D.Reset()
	} else {
		pc.emitter.Reset()
	}
	pc.simTime = 0
	pc.hasRemainder = false
}

func (pc *particleControlRuntime) update(dt time.Duration) {
	if pc.emitter3D != nil {
		pc.emitter3D.Update(dt)
	} else {
		pc.emitter.Update(dt)
	}
}

type customClipRuntime struct {
	trackIdx int
	clipIdx  int
	clip     Clip
	eval     TrackEvaluator
	active   bool
}

type pendingSignal struct {
	at       time.Duration
	order    int
	player   *TimelinePlayer
	trackIdx int
	markIdx  int
	marker   Marker
}

func cloneFloat32PtrCopy(p *float32) *float32 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func ptrFloat32(v float32) *float32 {
	return &v
}

func snapshotObjectDoc(o *sceneformat.ObjectDoc) *objectSnapshot {
	snap := &objectSnapshot{
		x:        o.X,
		y:        o.Y,
		posZ:     o.PosZ,
		originX:  o.OriginX,
		originY:  o.OriginY,
		rotation: o.Rotation,
		rotX:     o.RotX,
		rotY:     o.RotY,
		rotZ:     o.RotZ,
		scaleX:   cloneFloat32PtrCopy(o.ScaleX),
		scaleY:   cloneFloat32PtrCopy(o.ScaleY),
		scaleZ:   cloneFloat32PtrCopy(o.ScaleZ),
		flipX:    o.FlipX,
		flipY:    o.FlipY,
		alpha:    cloneFloat32PtrCopy(o.Alpha),
		effAlpha: o.EffectiveAlpha(),
	}
	if o.Sprite != nil {
		snap.hasSprite = true
		snap.spriteFrame = o.Sprite.Frame
	}
	return snap
}

func (p *TimelinePlayer) snapshotComponentField(id, comp, field string) {
	o := p.docObjects[id]
	snap := p.initObjects[id]
	if o == nil || snap == nil || o.Components == nil {
		return
	}
	raw, ok := o.Components[comp]
	if !ok {
		return
	}
	cm, ok := raw.(map[string]any)
	if !ok {
		return
	}
	val, exists := cm[field]
	if !exists {
		return
	}
	if snap.components == nil {
		snap.components = make(map[string]map[string]any)
	}
	if snap.components[comp] == nil {
		snap.components[comp] = make(map[string]any)
	}
	if _, saved := snap.components[comp][field]; !saved {
		snap.components[comp][field] = val
	}
}

func (p *TimelinePlayer) restoreObjectSnapshot(id string) {
	o := p.docObjects[id]
	snap := p.initObjects[id]
	if o == nil || snap == nil {
		return
	}
	o.X = snap.x
	o.Y = snap.y
	o.PosZ = snap.posZ
	o.OriginX = snap.originX
	o.OriginY = snap.originY
	o.Rotation = snap.rotation
	o.RotX = snap.rotX
	o.RotY = snap.rotY
	o.RotZ = snap.rotZ
	o.ScaleX = cloneFloat32PtrCopy(snap.scaleX)
	o.ScaleY = cloneFloat32PtrCopy(snap.scaleY)
	o.ScaleZ = cloneFloat32PtrCopy(snap.scaleZ)
	o.FlipX = snap.flipX
	o.FlipY = snap.flipY
	o.Alpha = cloneFloat32PtrCopy(snap.alpha)
	if snap.hasSprite && o.Sprite != nil {
		o.Sprite.Frame = snap.spriteFrame
	}
	for comp, fields := range snap.components {
		if cm, ok := o.Components[comp].(map[string]any); ok {
			for k, v := range fields {
				cm[k] = v
			}
		}
	}
	if bo := p.builtObjects[id]; bo != nil {
		bo.Sync()
	}
}

func validateRelativeAssetPath(relPath string) (string, error) {
	if strings.Contains(relPath, `\`) {
		return "", fmt.Errorf("invalid asset path %q: must use '/' separators", relPath)
	}
	if strings.HasPrefix(relPath, "/") || slices.Contains(strings.Split(relPath, "/"), "..") {
		return "", fmt.Errorf("invalid asset path %q: must be a relative path without '..' traversal", relPath)
	}
	cleaned := path.Clean(relPath)
	if !fs.ValidPath(cleaned) || cleaned == "." {
		return "", fmt.Errorf("invalid asset path %q: must be a valid relative path", relPath)
	}
	return cleaned, nil
}

func (p *TimelinePlayer) loadAnimationResource(relPath string) (*resource.Animation, error) {
	cleanPath, err := validateRelativeAssetPath(relPath)
	if err != nil {
		return nil, fmt.Errorf("load animation %q: %w", relPath, err)
	}
	if cached, ok := p.animCache[cleanPath]; ok {
		return cached, nil
	}
	var anim *resource.Animation
	if p.target.LoadAnimation != nil {
		anim, err = p.target.LoadAnimation(cleanPath)
	} else if p.target.FS != nil {
		data, rerr := fs.ReadFile(p.target.FS, cleanPath)
		if rerr != nil {
			return nil, fmt.Errorf("read animation %q: %w", relPath, rerr)
		}
		anim, err = resource.ParseAs[*resource.Animation](data)
	} else {
		return nil, fmt.Errorf("load animation %q: configure TimelineTarget.LoadAnimation or FS", relPath)
	}
	if err != nil {
		return nil, fmt.Errorf("load animation %q: %w", relPath, err)
	}
	if anim == nil {
		return nil, fmt.Errorf("load animation %q: loader returned nil animation", relPath)
	}
	if err := anim.Validate(); err != nil {
		return nil, fmt.Errorf("validate animation %q: %w", relPath, err)
	}
	p.animCache[cleanPath] = anim
	return anim, nil
}

func (p *TimelinePlayer) loadNestedCutscene(relPath string) (Cutscene, error) {
	cleanPath, err := validateRelativeAssetPath(relPath)
	if err != nil {
		return Cutscene{}, fmt.Errorf("load nested cutscene %q: %w", relPath, err)
	}
	if p.target.LoadCutscene != nil {
		c, err := p.target.LoadCutscene(cleanPath)
		if err != nil {
			return Cutscene{}, fmt.Errorf("load nested cutscene %q: %w", relPath, err)
		}
		return c, nil
	}
	if p.target.FS != nil {
		data, err := fs.ReadFile(p.target.FS, cleanPath)
		if err != nil {
			return Cutscene{}, fmt.Errorf("read nested cutscene %q: %w", relPath, err)
		}
		c, err := Parse(data)
		if err != nil {
			return Cutscene{}, fmt.Errorf("parse nested cutscene %q: %w", relPath, err)
		}
		return c, nil
	}
	return Cutscene{}, fmt.Errorf("load nested cutscene %q: configure TimelineTarget.LoadCutscene or FS", relPath)
}

func (p *TimelinePlayer) loadParticleConfig(relPath string) (particles.Config, error) {
	cleanPath, err := validateRelativeAssetPath(relPath)
	if err != nil {
		return particles.Config{}, fmt.Errorf("load particles %q: %w", relPath, err)
	}
	if p.target.LoadParticles != nil {
		cfg, err := p.target.LoadParticles(cleanPath)
		if err != nil {
			return particles.Config{}, fmt.Errorf("load particles %q: %w", relPath, err)
		}
		return cfg, nil
	}
	if p.target.FS != nil {
		data, err := fs.ReadFile(p.target.FS, cleanPath)
		if err != nil {
			return particles.Config{}, fmt.Errorf("read particles %q: %w", relPath, err)
		}
		cfg, err := particles.UnmarshalConfigYAML(data)
		if err != nil {
			return particles.Config{}, fmt.Errorf("parse particles %q: %w", relPath, err)
		}
		return cfg, nil
	}
	return particles.Config{}, fmt.Errorf("load particles %q: configure TimelineTarget.LoadParticles or FS", relPath)
}

func (p *TimelinePlayer) loadParticleConfig3D(relPath string) (particles.Emitter3DConfig, error) {
	cleanPath, err := validateRelativeAssetPath(relPath)
	if err != nil {
		return particles.Emitter3DConfig{}, fmt.Errorf("load particles3d %q: %w", relPath, err)
	}
	if p.target.LoadParticles3D != nil {
		cfg, err := p.target.LoadParticles3D(cleanPath)
		if err != nil {
			return particles.Emitter3DConfig{}, fmt.Errorf("load particles3d %q: %w", relPath, err)
		}
		return cfg, nil
	}
	if p.target.FS != nil {
		data, err := fs.ReadFile(p.target.FS, cleanPath)
		if err != nil {
			return particles.Emitter3DConfig{}, fmt.Errorf("read particles3d %q: %w", relPath, err)
		}
		cfg, err := particles.UnmarshalConfig3DYAML(data)
		if err != nil {
			return particles.Emitter3DConfig{}, fmt.Errorf("parse particles3d %q: %w", relPath, err)
		}
		return cfg, nil
	}
	return particles.Emitter3DConfig{}, fmt.Errorf("load particles3d %q: configure TimelineTarget.LoadParticles3D or FS", relPath)
}

func cleanNestedPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return path.Clean(strings.ReplaceAll(p, `\`, "/"))
}

func (p *TimelinePlayer) initExtendedTracks(hasScene bool, nesting *nestingState) error {
	p.animCache = make(map[string]*resource.Animation)
	p.activationActive = make(map[string]bool)
	p.activationTracks = make(map[string]*Track)
	p.markerFired = make([][]bool, len(p.c.Tracks))

	for ti := range p.c.Tracks {
		tr := &p.c.Tracks[ti]
		switch tr.Kind {
		case TrackSignal:
			p.markerFired[ti] = make([]bool, len(tr.Markers))

		case TrackActivation:
			if p.mode3D {
				p.trackObject3D(tr.Target)
			}
			if hasScene && p.docObjects[tr.Target] == nil {
				return timelineFieldError(loaderr.Path("tracks", ti, "target"), fmt.Sprintf("cutscene: track %d: scene has no activation target %q", ti, tr.Target))
			}
			p.activationTracks[tr.Target] = tr
			p.activationOrder = append(p.activationOrder, tr.Target)
			if snap := p.initObjects[tr.Target]; snap != nil {
				snap.touchedByActivate = true
			}
			p.activationActive[tr.Target] = p.initActivationActive(tr.Target)

		case TrackAnimation:
			if p.mode3D {
				p.trackObject3D(tr.Target)
			}
			if hasScene && p.docObjects[tr.Target] == nil {
				return timelineFieldError(loaderr.Path("tracks", ti, "target"), fmt.Sprintf("cutscene: track %d: scene has no animation target %q", ti, tr.Target))
			}
			if snap := p.initObjects[tr.Target]; snap != nil {
				snap.touchedByAnimation = true
			}
			for ci := range tr.Clips {
				cl := tr.Clips[ci]
				anim, err := p.loadAnimationResource(cl.Animation)
				if err != nil {
					return timelineFieldErrorWrap(loaderr.Path("tracks", ti, "clips", ci, "animation"), fmt.Sprintf("cutscene: track %d clip %d: %v", ti, ci, err), err)
				}
				for ai := range anim.Tracks {
					atr := &anim.Tracks[ai]
					objID := atr.Target
					if objID == "" {
						objID = tr.Target
					}
					if p.mode3D {
						p.trackObject3D(objID)
					}
					if hasScene && p.docObjects[objID] == nil {
						return timelineFieldError(loaderr.Path("tracks", ti, "clips", ci, "animation"), fmt.Sprintf("cutscene: track %d clip %d: animation %q targets missing scene object %q", ti, ci, cl.Animation, objID))
					}
					if snap := p.initObjects[objID]; snap != nil {
						snap.touchedByAnimation = true
					}
					if comp, field, isComp := strings.Cut(atr.Property, "."); isComp && atr.Property != "sprite.frame" {
						p.snapshotComponentField(objID, comp, field)
					}
				}
				p.animClips = append(p.animClips, animClipRuntime{
					trackIdx: ti,
					clipIdx:  ci,
					target:   tr.Target,
					clip:     cl,
					anim:     anim,
				})
			}

		case TrackControl:
			if tr.Target != "" && hasScene && p.docObjects[tr.Target] == nil {
				return timelineFieldError(loaderr.Path("tracks", ti, "target"), fmt.Sprintf("cutscene: track %d: scene has no control target %q", ti, tr.Target))
			}
			for ci := range tr.Clips {
				cl := tr.Clips[ci]
				if cl.Cutscene != "" {
					norm, perr := validateRelativeAssetPath(cl.Cutscene)
					if perr != nil {
						return timelineFieldErrorWrap(loaderr.Path("tracks", ti, "clips", ci, "cutscene"), fmt.Sprintf("cutscene: track %d clip %d: %v", ti, ci, perr), perr)
					}
					if nesting.visited[norm] {
						chain := append(slices.Clone(nesting.chain), norm)
						return timelineFieldError(loaderr.Path("tracks", ti, "clips", ci, "cutscene"), fmt.Sprintf("cutscene: track %d clip %d: nested cutscene cycle detected (%s)", ti, ci, strings.Join(chain, " -> ")))
					}
					if nesting.depth+1 > MaxNestingDepth {
						return timelineFieldError(loaderr.Path("tracks", ti, "clips", ci, "cutscene"), fmt.Sprintf("cutscene: track %d clip %d: nested cutscene %q exceeds maximum depth %d", ti, ci, cl.Cutscene, MaxNestingDepth))
					}
					if nesting.totalNested != nil {
						*nesting.totalNested++
						if *nesting.totalNested > maxTotalNestedCutscenes {
							return timelineFieldError(loaderr.Path("tracks", ti, "clips", ci, "cutscene"), fmt.Sprintf("cutscene: track %d clip %d: nested cutscene %q exceeds maximum total nested instances (%d)", ti, ci, cl.Cutscene, maxTotalNestedCutscenes))
						}
					}
					nestedDoc, err := p.loadNestedCutscene(cl.Cutscene)
					if err != nil {
						return timelineFieldErrorWrap(loaderr.Path("tracks", ti, "clips", ci, "cutscene"), fmt.Sprintf("cutscene: track %d clip %d: %v", ti, ci, err), err)
					}
					if nestedDoc.EffectiveKind() != KindTimeline {
						return timelineFieldError(loaderr.Path("tracks", ti, "clips", ci, "cutscene"), fmt.Sprintf("cutscene: track %d clip %d: nested cutscene %q must be a timeline cutscene", ti, ci, cl.Cutscene))
					}
					childTarget := p.target
					childTarget.CutscenePath = norm
					childTarget.OnDone = nil
					childTarget.OnDialogue = nil
					childNesting := &nestingState{
						depth:       nesting.depth + 1,
						visited:     make(map[string]bool, len(nesting.visited)+1),
						chain:       append(slices.Clone(nesting.chain), norm),
						totalNested: nesting.totalNested,
					}
					for k, v := range nesting.visited {
						childNesting.visited[k] = v
					}
					childNesting.visited[norm] = true
					childPlayer, err := newTimelinePlayer(nestedDoc, childTarget, childNesting)
					if err != nil {
						return timelineFieldErrorWrap(loaderr.Path("tracks", ti, "clips", ci, "cutscene"), fmt.Sprintf("cutscene: track %d clip %d (%s): %v", ti, ci, cl.Cutscene, err), err)
					}
					p.nestedCutscenes = append(p.nestedCutscenes, nestedCutsceneRuntime{
						trackIdx: ti,
						clipIdx:  ci,
						clip:     cl,
						player:   childPlayer,
					})
					continue
				}
				if cl.Particles != "" {
					effTarget := cl.Target
					if effTarget == "" {
						effTarget = tr.Target
					}
					if effTarget != "" && hasScene && p.docObjects[effTarget] == nil {
						return timelineFieldError(loaderr.Path("tracks", ti, "clips", ci, "target"), fmt.Sprintf("cutscene: track %d clip %d: scene has no particle target %q", ti, ci, effTarget))
					}
					cfg, err := p.loadParticleConfig(cl.Particles)
					if err != nil {
						return timelineFieldErrorWrap(loaderr.Path("tracks", ti, "clips", ci, "particles"), fmt.Sprintf("cutscene: track %d clip %d: %v", ti, ci, err), err)
					}
					if cfg.Seed == 0 {
						cfg.Seed = 1
					}
					em := particles.NewEmitter(cfg)
					if effTarget != "" {
						if bo := p.builtObjects[effTarget]; bo != nil && bo.Atlas != nil && em.Atlas == nil {
							em.Atlas = bo.Atlas
						}
					}
					p.controlParticles = append(p.controlParticles, &particleControlRuntime{
						trackIdx: ti,
						clipIdx:  ci,
						target:   effTarget,
						clip:     cl,
						emitter:  em,
					})
				}
				if cl.Particles3D != "" {
					effTarget := cl.Target
					if effTarget == "" {
						effTarget = tr.Target
					}
					if effTarget != "" && hasScene && p.nodes3D[effTarget] == nil && p.docObjects[effTarget] == nil {
						return timelineFieldError(loaderr.Path("tracks", ti, "clips", ci, "target"), fmt.Sprintf("cutscene: track %d clip %d: scene has no particle target %q", ti, ci, effTarget))
					}
					cfg, err := p.loadParticleConfig3D(cl.Particles3D)
					if err != nil {
						return timelineFieldErrorWrap(loaderr.Path("tracks", ti, "clips", ci, "particles3d"), fmt.Sprintf("cutscene: track %d clip %d: %v", ti, ci, err), err)
					}
					if cfg.Seed == 0 {
						cfg.Seed = 1
					}
					// The timeline replays the emitter on the CPU whatever the definition's simulation asks for, since Seek needs bit-for-bit replay.
					rot := cfg.Rotation
					if rot == (math3d.Quat{}) {
						rot = math3d.QuatIdentity()
					}
					var offset math3d.Vec3
					if cl.Offset != nil {
						offset = math3d.Vec3{X: cl.Offset[0], Y: cl.Offset[1], Z: cl.Offset[2]}
					}
					p.controlParticles = append(p.controlParticles, &particleControlRuntime{
						trackIdx:  ti,
						clipIdx:   ci,
						target:    effTarget,
						clip:      cl,
						emitter3D: particles.NewEmitter3D(cfg),
						offset3D:  offset,
						rot3D:     rot,
					})
				}
			}

		default:
			if !IsBuiltinTrackKind(tr.Kind) {
				spec, ok := LookupTrackKind(tr.Kind)
				if !ok {
					return timelineFieldError(loaderr.Path("tracks", ti, "kind"), fmt.Sprintf("cutscene: track %d: track kind %q is not registered", ti, tr.Kind))
				}
				if tr.Target != "" && hasScene && p.docObjects[tr.Target] == nil {
					return timelineFieldError(loaderr.Path("tracks", ti, "target"), fmt.Sprintf("cutscene: track %d (%s): scene has no target %q", ti, tr.Kind, tr.Target))
				}
				for ci := range tr.Clips {
					cl := tr.Clips[ci]
					ev, err := spec.New(TrackClipContext{
						Track:  *tr,
						Clip:   cloneClipForFactory(cl),
						Target: &p.target,
					})
					customPath := loaderr.Path("tracks", ti, "clips", ci, "custom")
					if err != nil {
						// Like checkCustomClip at load time, a *loaderr.Error from the factory names a field under custom.
						field := customPath
						if le, ok := loaderr.As(err); ok && le.Field != "" {
							field = loaderr.Join(customPath, le.Field)
						}
						return timelineFieldErrorWrap(field, fmt.Sprintf("cutscene: track %d clip %d (%s): %v", ti, ci, tr.Kind, err), err)
					}
					if ev == nil {
						return timelineFieldError(customPath, fmt.Sprintf("cutscene: track %d clip %d (%s): factory returned nil evaluator", ti, ci, tr.Kind))
					}
					p.customClips = append(p.customClips, &customClipRuntime{
						trackIdx: ti,
						clipIdx:  ci,
						clip:     cl,
						eval:     ev,
					})
				}
			}
		}
	}

	// Record deterministic restore order for objects touched by animation or activation tracks.
	for id, snap := range p.initObjects {
		if snap.touchedByAnimation || snap.touchedByActivate {
			p.touchedOrder = append(p.touchedOrder, id)
		}
	}
	slices.Sort(p.touchedOrder)
	return nil
}

// initActivationActive reports whether activation target id is active before the timeline touches it: its scene3d.Node's visibility in 3D mode, otherwise whether its object's effective alpha is above zero.
func (p *TimelinePlayer) initActivationActive(id string) bool {
	if v, ok := p.initVisible3D[id]; ok {
		return v
	}
	if snap := p.initObjects[id]; snap != nil {
		return snap.effAlpha > 0
	}
	return true
}

// ObjectActive reports whether target is currently active on an activation track, and whether an activation track controls target.
func (p *TimelinePlayer) ObjectActive(target string) (active bool, ok bool) {
	if _, tracked := p.activationTracks[target]; !tracked {
		return false, false
	}
	return p.activationActive[target], true
}

// ActiveParticleEmitters returns the live particle emitters currently active on control tracks (including active nested cutscenes).
func (p *TimelinePlayer) ActiveParticleEmitters() []*particles.Emitter {
	var out []*particles.Emitter
	p.appendActiveParticleEmitters(&out)
	return out
}

func (p *TimelinePlayer) appendActiveParticleEmitters(out *[]*particles.Emitter) {
	for _, pc := range p.controlParticles {
		if pc.active && pc.emitter != nil {
			*out = append(*out, pc.emitter)
		}
	}
	for i := range p.nestedCutscenes {
		nc := &p.nestedCutscenes[i]
		start := time.Duration(nc.clip.Start)
		dur := time.Duration(nc.clip.Duration)
		end := start + dur
		if p.elapsed >= start && (p.elapsed < end || (p.elapsed == p.length && end == p.length)) {
			nc.player.appendActiveParticleEmitters(out)
		}
	}
}

// ActiveParticleEmitters3D returns the live 3D particle emitters currently active on particles3d control clips (including active nested cutscenes), positioned in world space.
func (p *TimelinePlayer) ActiveParticleEmitters3D() []*particles.Emitter3D {
	var out []*particles.Emitter3D
	p.appendActiveParticleEmitters3D(&out)
	return out
}

func (p *TimelinePlayer) appendActiveParticleEmitters3D(out *[]*particles.Emitter3D) {
	for _, pc := range p.controlParticles {
		if pc.active && pc.emitter3D != nil {
			*out = append(*out, pc.emitter3D)
		}
	}
	for i := range p.nestedCutscenes {
		nc := &p.nestedCutscenes[i]
		start := time.Duration(nc.clip.Start)
		end := start + time.Duration(nc.clip.Duration)
		if p.elapsed >= start && (p.elapsed < end || (p.elapsed == p.length && end == p.length)) {
			nc.player.appendActiveParticleEmitters3D(out)
		}
	}
}

// notifyControlParticles reports a control particle clip becoming active or inactive to OnControlParticles or OnControlParticles3D.
func (p *TimelinePlayer) notifyControlParticles(pc *particleControlRuntime, active bool) {
	if pc.emitter3D != nil {
		if p.target.OnControlParticles3D != nil {
			p.target.OnControlParticles3D(pc.clip, pc.emitter3D, active)
		}
		return
	}
	if p.target.OnControlParticles != nil {
		p.target.OnControlParticles(pc.clip, pc.emitter, active)
	}
}

// placeControlParticles3D puts a particles3d emitter at its target's world transform composed with the clip offset, or at the offset in world space without a target.
func (p *TimelinePlayer) placeControlParticles3D(pc *particleControlRuntime) {
	if pc.target == "" {
		pc.emitter3D.Position = pc.offset3D
		pc.emitter3D.Rotation = pc.rot3D
		return
	}
	var world math3d.Transform
	if n := p.nodes3D[pc.target]; n != nil {
		world = n.WorldTransform()
	} else {
		world = p.docWorldTransform3D(pc.target)
	}
	pc.emitter3D.Position = world.TransformPoint(pc.offset3D)
	pc.emitter3D.Rotation = world.Rot.Mul(pc.rot3D)
}

// DrawParticles draws every active control-track particle emitter (including emitters inside active nested cutscenes) into d.
func (p *TimelinePlayer) DrawParticles(d *core.Drawing) {
	if d == nil {
		return
	}
	for _, em := range p.ActiveParticleEmitters() {
		em.Draw(d)
	}
}

func clipBlendWeight(local, dur, easeIn, easeOut time.Duration, easing Easing) float64 {
	if dur <= 0 {
		return 1
	}
	w := 1.0
	if easeIn > 0 && local < easeIn {
		wIn := easing.At(float64(local) / float64(easeIn))
		if wIn < w {
			w = wIn
		}
	}
	if easeOut > 0 {
		rem := dur - local
		if rem < easeOut {
			wOut := easing.At(float64(rem) / float64(easeOut))
			if wOut < w {
				w = wOut
			}
		}
	}
	if w < 0 {
		return 0
	}
	if w > 1 {
		return 1
	}
	return w
}

func (p *TimelinePlayer) evalAnimations(at time.Duration) map[string]bool {
	if len(p.animClips) == 0 {
		return nil
	}
	alphaWritten := make(map[string]bool)
	dirty := make(map[string]bool)
	// In 3D mode the transform properties written to an object are also copied onto its scene3d.Node after every clip has blended.
	var nodeChannels map[string]uint8
	if p.mode3D {
		nodeChannels = make(map[string]uint8)
	}
	for i := range p.animClips {
		ac := &p.animClips[i]
		start := time.Duration(ac.clip.Start)
		dur := time.Duration(ac.clip.Duration)
		end := start + dur
		if at < start {
			continue
		}
		var (
			local  time.Duration
			weight float64
		)
		active := at >= start && (at < end || (at == p.length && end == p.length))
		if active {
			local = at - start
			weight = clipBlendWeight(local, dur, time.Duration(ac.clip.EaseIn), time.Duration(ac.clip.EaseOut), ac.clip.Easing)
		} else if ac.clip.Hold && ac.clip.EaseOut == 0 {
			local = dur
			weight = 1
		} else {
			continue
		}
		if weight <= 0 {
			continue
		}
		tSec := float32(local.Seconds())
		ac.anim.Sample(tSec, func(target, property string, value float32) {
			id := target
			if id == "" {
				id = ac.target
			}
			if p.applyAnimNumeric(id, property, float64(value), weight) {
				dirty[id] = true
				if nodeChannels != nil {
					nodeChannels[id] |= animNodeChannel(property)
				}
				if property == "alpha" {
					alphaWritten[id] = true
				}
			}
		})
		if weight >= 0.5 {
			ac.anim.SampleFrames(tSec, func(target, property, frame string) {
				id := target
				if id == "" {
					id = ac.target
				}
				if p.applyAnimFrame(id, property, frame) {
					dirty[id] = true
				}
			})
		}
	}
	for id := range dirty {
		if o := p.docObjects[id]; o != nil && !p.mode3D {
			p.curActors[id] = vec2{x: o.X, y: o.Y}
		}
		if bo := p.builtObjects[id]; bo != nil {
			bo.Sync()
		}
	}
	for id, channels := range nodeChannels {
		p.writeAnimNode3D(id, channels)
	}
	return alphaWritten
}

func blendFloat32(base float32, target float64, weight float64) float32 {
	if weight >= 1 {
		return float32(target)
	}
	return float32(float64(base) + (target-float64(base))*weight)
}

func (p *TimelinePlayer) applyAnimNumeric(id, property string, val, weight float64) bool {
	o := p.docObjects[id]
	if o == nil {
		return false
	}
	switch property {
	case "x":
		o.X = blendFloat32(o.X, val, weight)
	case "y":
		o.Y = blendFloat32(o.Y, val, weight)
	case "posZ":
		o.PosZ = blendFloat32(o.PosZ, val, weight)
	case "originX":
		o.OriginX = blendFloat32(o.OriginX, val, weight)
	case "originY":
		o.OriginY = blendFloat32(o.OriginY, val, weight)
	case "rotation":
		o.Rotation = blendFloat32(o.Rotation, val, weight)
	case "rotX":
		o.RotX = blendFloat32(o.RotX, val, weight)
	case "rotY":
		o.RotY = blendFloat32(o.RotY, val, weight)
	case "rotZ":
		o.RotZ = blendFloat32(o.RotZ, val, weight)
	case "scaleX":
		v := blendFloat32(o.EffectiveScaleX(), val, weight)
		o.ScaleX = &v
	case "scaleY":
		v := blendFloat32(o.EffectiveScaleY(), val, weight)
		o.ScaleY = &v
	case "scaleZ":
		v := blendFloat32(o.EffectiveScaleZ(), val, weight)
		o.ScaleZ = &v
	case "alpha":
		v := blendFloat32(o.EffectiveAlpha(), val, weight)
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		o.Alpha = &v
	case "flipX":
		if weight >= 0.5 {
			o.FlipX = val >= 0.5
		}
	case "flipY":
		if weight >= 0.5 {
			o.FlipY = val >= 0.5
		}
	default:
		comp, field, isComp := strings.Cut(property, ".")
		if !isComp || o.Components == nil {
			return false
		}
		cm, ok := o.Components[comp].(map[string]any)
		if !ok {
			return false
		}
		cur, exists := cm[field]
		if !exists {
			return false
		}
		switch c := cur.(type) {
		case float64:
			cm[field] = c + (val-c)*weight
		case float32:
			cm[field] = float32(float64(c) + (val-float64(c))*weight)
		case int:
			cm[field] = int(math.Round(float64(c) + (val-float64(c))*weight))
		case int64:
			cm[field] = int64(math.Round(float64(c) + (val-float64(c))*weight))
		case bool:
			if weight >= 0.5 {
				cm[field] = val >= 0.5
			}
		default:
			return false
		}
		return true
	}
	return true
}

func (p *TimelinePlayer) applyAnimFrame(id, property, frame string) bool {
	if property != "sprite.frame" {
		return false
	}
	o := p.docObjects[id]
	if o == nil || o.Sprite == nil {
		return false
	}
	o.Sprite.Frame = frame
	return true
}

func (p *TimelinePlayer) evalActivations(at time.Duration, notify bool, alphaWritten map[string]bool) {
	gen := p.gen
	for _, id := range p.activationOrder {
		tr := p.activationTracks[id]
		active := false
		for ci := range tr.Clips {
			cl := &tr.Clips[ci]
			start := time.Duration(cl.Start)
			end := start + time.Duration(cl.Duration)
			if at < start {
				break
			}
			if at >= start && (at < end || (at == p.length && end == p.length)) {
				active = true
				break
			}
		}
		if o := p.docObjects[id]; o != nil {
			if !active {
				o.Alpha = ptrFloat32(0)
			} else if !alphaWritten[id] {
				if snap := p.initObjects[id]; snap != nil && snap.effAlpha > 0 {
					o.Alpha = cloneFloat32PtrCopy(snap.alpha)
				} else {
					o.Alpha = ptrFloat32(1)
				}
			}
			if bo := p.builtObjects[id]; bo != nil {
				bo.Sync()
			}
		}
		if n := p.nodes3D[id]; n != nil {
			n.Visible = active
		}
		if prev := p.activationActive[id]; prev != active {
			p.activationActive[id] = active
			if notify && p.target.OnActivation != nil {
				p.target.OnActivation(id, active)
				if p.gen != gen {
					return
				}
			}
		}
	}
}

func (p *TimelinePlayer) evalControlParticles(at time.Duration, notify bool) {
	gen := p.gen
	for _, pc := range p.controlParticles {
		start := time.Duration(pc.clip.Start)
		dur := time.Duration(pc.clip.Duration)
		end := start + dur
		active := at >= start && (at < end || (at == p.length && end == p.length))
		if !active {
			if pc.active {
				pc.reset()
				pc.active = false
				if notify {
					p.notifyControlParticles(pc, false)
					if p.gen != gen {
						return
					}
				}
			}
			continue
		}
		if pc.emitter3D != nil {
			p.placeControlParticles3D(pc)
		} else {
			px, py := pc.clip.OffsetX, pc.clip.OffsetY
			if pc.target != "" {
				if o := p.docObjects[pc.target]; o != nil {
					px += o.X
					py += o.Y
				}
			}
			pc.emitter.X = px
			pc.emitter.Y = py
		}

		simTarget := min(at-start, maxControlParticleSimDuration)
		if !pc.active || simTarget < pc.simTime || (pc.hasRemainder && simTarget > pc.simTime) {
			pc.reset()
		}
		for pc.simTime+controlParticleStep <= simTarget {
			pc.update(controlParticleStep)
			pc.simTime += controlParticleStep
		}
		if rem := simTarget - pc.simTime; rem > 0 {
			pc.update(rem)
			pc.simTime = simTarget
			pc.hasRemainder = true
		}
		if !pc.active {
			pc.active = true
			if notify {
				p.notifyControlParticles(pc, true)
				if p.gen != gen {
					return
				}
			}
		}
	}
}

func (p *TimelinePlayer) seekNestedCutscenes(at time.Duration) {
	gen := p.gen
	for i := range p.nestedCutscenes {
		nc := &p.nestedCutscenes[i]
		start := time.Duration(nc.clip.Start)
		dur := time.Duration(nc.clip.Duration)
		end := start + dur
		if at >= start && (at < end || (at == p.length && end == p.length)) {
			local := min(at-start, nc.player.length)
			nc.player.Seek(local)
			if p.gen != gen {
				return
			}
			continue
		}
		if at < start {
			// A seek before the control clip must remove any pose left by a
			// previous seek inside the clip. Reset restores the nested player's
			// initial snapshots, including 2D and 3D track state.
			nc.player.Reset()
			if p.gen != gen {
				return
			}
			continue
		}
		// Seeking after the clip still needs to evaluate the nested player's
		// final pose before stopping it. Otherwise the last in-window pose
		// remains visible until another operation resets the child.
		nc.player.Seek(min(dur, nc.player.length))
		if p.gen != gen {
			return
		}
		nc.player.stopAllMusic(0)
		nc.player.stopAllNestedMusic(0)
		nc.player.playing = false
	}
}

func (p *TimelinePlayer) stepNestedCutscenes(prev, cur time.Duration, firstStep bool) {
	gen := p.gen
	for i := range p.nestedCutscenes {
		nc := &p.nestedCutscenes[i]
		start := time.Duration(nc.clip.Start)
		dur := time.Duration(nc.clip.Duration)
		end := start + dur
		ch := nc.player

		if cur < start {
			if ch.playing {
				ch.stopAllMusic(0)
				ch.stopAllNestedMusic(0)
				ch.playing = false
			}
			continue
		}

		entering := (firstStep && prev == 0 && start == 0) || (prev < start && cur >= start)
		inSpan := prev < end
		if entering || inSpan {
			var localPrev time.Duration
			if entering {
				ch.playing = true
				ch.started = true
				ch.done = false
				ch.elapsed = 0
				ch.steppedOnce = false
				localPrev = 0
			} else {
				ch.playing = true
				localPrev = min(max(prev-start, 0), ch.length)
			}
			localCur := min(min(cur-start, dur), ch.length)
			if entering || localCur > localPrev {
				ch.stepRange(localPrev, localCur, entering)
				if p.gen != gen {
					return
				}
			}
		}

		if cur >= end && ch.playing {
			ch.stopAllMusic(0)
			ch.stopAllNestedMusic(0)
			ch.playing = false
		}
	}
}

func (p *TimelinePlayer) stepRange(prev, cur time.Duration, firstStep bool) {
	gen := p.gen
	p.elapsed = cur
	p.steppedOnce = true
	p.applyPose(cur, true, false)
	if p.gen != gen {
		return
	}
	p.stepNestedCutscenes(prev, cur, firstStep)
	if p.gen != gen {
		return
	}
	p.syncDialogue(cur, false)
	p.fireAudio(prev, cur, firstStep)
}

func (p *TimelinePlayer) evalCustomTracks(at time.Duration) {
	gen := p.gen
	for _, cc := range p.customClips {
		start := time.Duration(cc.clip.Start)
		dur := time.Duration(cc.clip.Duration)
		end := start + dur
		active := at >= start && (at < end || (at == p.length && end == p.length))
		if active {
			local := at - start
			weight := clipBlendWeight(local, dur, time.Duration(cc.clip.EaseIn), time.Duration(cc.clip.EaseOut), cc.clip.Easing)
			cc.active = true
			cc.eval.Evaluate(local, weight)
			if p.gen != gen {
				return
			}
			continue
		}
		if at >= end && cc.clip.Hold && cc.clip.EaseOut == 0 {
			cc.active = true
			cc.eval.Evaluate(dur, 1)
			if p.gen != gen {
				return
			}
			continue
		}
		if cc.active {
			cc.active = false
			if r, ok := cc.eval.(TrackResetter); ok {
				r.Reset()
				if p.gen != gen {
					return
				}
			}
		}
	}
}

func (p *TimelinePlayer) resetExtendedTracks() {
	for ti := range p.markerFired {
		clear(p.markerFired[ti])
	}
	for _, cc := range p.customClips {
		if cc.active {
			cc.active = false
			if r, ok := cc.eval.(TrackResetter); ok {
				r.Reset()
			}
		}
	}
	for _, pc := range p.controlParticles {
		wasActive := pc.active
		pc.reset()
		pc.active = false
		if wasActive {
			p.notifyControlParticles(pc, false)
		}
	}
	for i := range p.nestedCutscenes {
		p.nestedCutscenes[i].player.Reset()
	}
	for _, id := range p.touchedOrder {
		p.restoreObjectSnapshot(id)
	}
	for _, id := range p.activationOrder {
		initActive := p.initActivationActive(id)
		if n := p.nodes3D[id]; n != nil {
			n.Visible = initActive
		}
		if prev := p.activationActive[id]; prev != initActive {
			p.activationActive[id] = initActive
			if p.target.OnActivation != nil {
				p.target.OnActivation(id, initActive)
			}
		}
	}
}

func (p *TimelinePlayer) collectStepSignals(prev, cur time.Duration, firstStep bool, offset time.Duration, out *[]pendingSignal, nextOrder *int) {
	for ti := range p.c.Tracks {
		tr := &p.c.Tracks[ti]
		if tr.Kind != TrackSignal {
			continue
		}
		for mi := range tr.Markers {
			if p.markerFired[ti][mi] {
				continue
			}
			m := tr.Markers[mi]
			at := time.Duration(m.At)
			if (firstStep && prev == 0 && at == 0) || (at > prev && at <= cur) {
				*out = append(*out, pendingSignal{
					at:       offset + at,
					order:    *nextOrder,
					player:   p,
					trackIdx: ti,
					markIdx:  mi,
					marker:   m,
				})
				*nextOrder++
			}
		}
	}
	for i := range p.nestedCutscenes {
		nc := &p.nestedCutscenes[i]
		start := time.Duration(nc.clip.Start)
		dur := time.Duration(nc.clip.Duration)
		end := start + dur
		if cur < start {
			continue
		}
		entering := (firstStep && prev == 0 && start == 0) || (prev < start && cur >= start)
		inSpan := prev < end
		if !entering && !inSpan {
			continue
		}
		var localPrev time.Duration
		if !entering {
			localPrev = min(max(prev-start, 0), nc.player.length)
		}
		localCur := min(min(cur-start, dur), nc.player.length)
		if entering || localCur > localPrev {
			nc.player.collectStepSignals(localPrev, localCur, entering, offset+start, out, nextOrder)
		}
	}
}

func (p *TimelinePlayer) fireSignals(prev, cur time.Duration, firstStep bool) {
	gen := p.gen
	var due []pendingSignal
	order := 0
	p.collectStepSignals(prev, cur, firstStep, 0, &due, &order)
	if len(due) == 0 {
		return
	}
	slices.SortStableFunc(due, func(a, b pendingSignal) int {
		if c := cmp.Compare(a.at, b.at); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})
	for _, s := range due {
		if p.gen != gen || p.done || !p.playing {
			return
		}
		if s.player.markerFired[s.trackIdx][s.markIdx] {
			continue
		}
		s.player.markerFired[s.trackIdx][s.markIdx] = true
		if p.target.OnSignal != nil {
			p.target.OnSignal(s.marker.Name, cloneAnyMap(s.marker.Args))
		}
	}
}

func (p *TimelinePlayer) collectSkipSignals(offset time.Duration, maxDur time.Duration, out *[]pendingSignal, nextOrder *int) {
	for ti := range p.c.Tracks {
		tr := &p.c.Tracks[ti]
		if tr.Kind != TrackSignal {
			continue
		}
		for mi := range tr.Markers {
			if p.markerFired[ti][mi] {
				continue
			}
			m := tr.Markers[mi]
			if m.OnSkip != SkipFire {
				continue
			}
			at := time.Duration(m.At)
			if maxDur >= 0 && at > maxDur {
				continue
			}
			*out = append(*out, pendingSignal{
				at:       offset + at,
				order:    *nextOrder,
				player:   p,
				trackIdx: ti,
				markIdx:  mi,
				marker:   m,
			})
			*nextOrder++
		}
	}
	for i := range p.nestedCutscenes {
		nc := &p.nestedCutscenes[i]
		start := time.Duration(nc.clip.Start)
		dur := time.Duration(nc.clip.Duration)
		if maxDur >= 0 && start > maxDur {
			continue
		}
		childMax := dur
		if maxDur >= 0 && start+childMax > maxDur {
			childMax = maxDur - start
		}
		nc.player.collectSkipSignals(offset+start, childMax, out, nextOrder)
	}
}

func (p *TimelinePlayer) fireSkipSignals() {
	gen := p.gen
	var due []pendingSignal
	order := 0
	p.collectSkipSignals(0, p.length, &due, &order)
	if len(due) == 0 {
		return
	}
	slices.SortStableFunc(due, func(a, b pendingSignal) int {
		if c := cmp.Compare(a.at, b.at); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})
	for _, s := range due {
		if p.gen != gen {
			return
		}
		if s.player.markerFired[s.trackIdx][s.markIdx] {
			continue
		}
		s.player.markerFired[s.trackIdx][s.markIdx] = true
		if p.target.OnSignal != nil {
			p.target.OnSignal(s.marker.Name, cloneAnyMap(s.marker.Args))
		}
	}
}

func (p *TimelinePlayer) stopAllNestedMusic(fadeOut time.Duration) {
	for i := range p.nestedCutscenes {
		ch := p.nestedCutscenes[i].player
		ch.stopAllMusic(fadeOut)
		ch.stopAllNestedMusic(fadeOut)
		ch.playing = false
	}
}
