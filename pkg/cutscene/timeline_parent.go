package cutscene

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// parentTrackRuntime is one "parent" track as the player evaluates it. resolved reports that the target and every clip's parent have a scene3d node or a scene object to read and write; a player built without a scene leaves it false and the track does nothing.
type parentTrackRuntime struct {
	track    *Track
	resolved bool
}

// parentClipKey names clip clip of p.parentTracks[track].
type parentClipKey struct{ track, clip int }

// parentMatrix is a memoized matrix; ok is false when it could not be computed (a singular parent), and the clip then leaves its target to the other tracks.
type parentMatrix struct {
	m  math3d.Mat4
	ok bool
}

// parentPass memoizes, for one applyPose, each parent clip's offset (the target's world matrix in its parent's space) and the world matrix a held clip released its target at.
type parentPass struct {
	offsets  map[parentClipKey]parentMatrix
	releases map[parentClipKey]parentMatrix
}

// initParentTrack checks parent track ti against the scene when there is one (the target and every clip's parent exist, no parent is the target or below it, and each parent's world matrix decomposes in the space of the target's authored parent) and records it for evalParentTracks in file order.
func (p *TimelinePlayer) initParentTrack(ti int, tr *Track, hasScene3D bool) error {
	resolved := true
	if !p.hasTransform3D(tr.Target) {
		if hasScene3D {
			return timelineFieldError(loaderr.Path("tracks", ti, "target"), fmt.Sprintf("cutscene: track %d (parent): 3D scene has no object %q", ti, tr.Target))
		}
		resolved = false
	}
	for ci := range tr.Clips {
		cl := &tr.Clips[ci]
		field := loaderr.Path("tracks", ti, "clips", ci, "parent")
		if !p.hasTransform3D(cl.Parent) {
			if hasScene3D {
				return timelineFieldError(field, fmt.Sprintf("cutscene: track %d clip %d (%s): 3D scene has no parent %q", ti, ci, clipLabelForErr(cl, ci), cl.Parent))
			}
			resolved = false
			continue
		}
		if !resolved {
			continue
		}
		if p.isSelfOrDescendant3D(cl.Parent, tr.Target) {
			return timelineFieldError(field, fmt.Sprintf("cutscene: track %d clip %d (%s): parent %q is the object %q or below it", ti, ci, clipLabelForErr(cl, ci), cl.Parent, tr.Target))
		}
		inv, ok := p.parentWorldMatrix3D(tr.Target).Inverse()
		if ok {
			_, _, _, ok = inv.Mul(p.worldMatrix3D(cl.Parent)).Decompose()
		}
		if !ok {
			return timelineFieldError(field, fmt.Sprintf("cutscene: track %d clip %d (%s): the world matrix of parent %q cannot be expressed as a position, rotation and scale under the parent of %q", ti, ci, clipLabelForErr(cl, ci), cl.Parent, tr.Target))
		}
	}
	p.parentTracks = append(p.parentTracks, parentTrackRuntime{track: tr, resolved: resolved})
	return nil
}

// restoreParentTargets puts every parent track's target back to its transform at construction, so each pass places it from the pose the other tracks give at that time and not from the previous frame's placement.
func (p *TimelinePlayer) restoreParentTargets() {
	for i := range p.parentTracks {
		rt := &p.parentTracks[i]
		if !rt.resolved {
			continue
		}
		id := rt.track.Target
		if n := p.nodes3D[id]; n != nil {
			if initTr, ok := p.initNodes3D[id]; ok {
				n.Local = initTr
			}
		}
		if o := p.docObjects[id]; o != nil {
			if initD, ok := p.initDoc3D[id]; ok {
				initD.restore(o)
			}
		}
	}
}

// parentClipAt returns the clip among the first limit clips of tr that places its target at at: the clip active at at, or the latest clip before at when it holds. Clips are sorted and never overlap, so only the latest clip starting at or before at can apply.
func (p *TimelinePlayer) parentClipAt(tr *Track, at time.Duration, limit int) (ci int, held, ok bool) {
	for ci = limit - 1; ci >= 0; ci-- {
		cl := &tr.Clips[ci]
		start := time.Duration(cl.Start)
		if at < start {
			continue
		}
		end := start + time.Duration(cl.Duration)
		if at < end || (at == p.length && end == p.length) {
			return ci, false, true
		}
		return ci, true, cl.Hold
	}
	return 0, false, false
}

// prepareParentPass computes, before applyPose restores and evaluates the scene at at, every offset and release pose the parent tracks need at at. Computing one evaluates the scene at another time (a clip's start or end), so it cannot run in the middle of the pass that is being drawn.
func (p *TimelinePlayer) prepareParentPass(at time.Duration) {
	if len(p.parentTracks) == 0 {
		return
	}
	p.parentMemo = &parentPass{
		offsets:  make(map[parentClipKey]parentMatrix),
		releases: make(map[parentClipKey]parentMatrix),
	}
	p.ensureParentNeeds(at, len(p.parentTracks), 0)
}

// ensureParentNeeds memoizes what evalParentTracks(at, upto, clipLimit) reads: for each parent track before upto, and the first clipLimit clips of track upto, the offset of the clip active at at or the release pose of the clip held at at.
func (p *TimelinePlayer) ensureParentNeeds(at time.Duration, upto, clipLimit int) {
	for ri := 0; ri <= upto && ri < len(p.parentTracks); ri++ {
		rt := &p.parentTracks[ri]
		if !rt.resolved {
			continue
		}
		limit := len(rt.track.Clips)
		if ri == upto {
			limit = clipLimit
		}
		ci, held, ok := p.parentClipAt(rt.track, at, limit)
		if !ok {
			continue
		}
		if held {
			p.ensureParentRelease(ri, ci)
		} else {
			p.ensureParentOffset(ri, ci)
		}
	}
}

// ensureParentOffset memoizes clip ci of parent track ri's offset: pos and euler with keepWorld: false, otherwise the target's world matrix in its parent's space at the clip's start, evaluated from the scene and the tracks before this clip so Seek gives the same pose as stepping. Each recursion names an earlier track or an earlier clip of the same track, so it ends.
func (p *TimelinePlayer) ensureParentOffset(ri, ci int) {
	key := parentClipKey{ri, ci}
	if _, ok := p.parentMemo.offsets[key]; ok {
		return
	}
	tr := p.parentTracks[ri].track
	cl := &tr.Clips[ci]
	if cl.KeepWorld != nil && !*cl.KeepWorld {
		local := math3d.Transform{Pos: vec3Opt(cl.Pos), Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
		if cl.Euler != nil {
			local.Rot = sceneRotDegToQuat(*cl.Euler)
		}
		p.parentMemo.offsets[key] = parentMatrix{m: local.ToMat4(), ok: true}
		return
	}
	start := time.Duration(cl.Start)
	p.ensureParentNeeds(start, ri, ci)
	p.evalParentProbe(start, ri, ci)
	inv, ok := p.worldMatrix3D(cl.Parent).Inverse()
	p.parentMemo.offsets[key] = parentMatrix{m: inv.Mul(p.worldMatrix3D(tr.Target)), ok: ok}
}

// ensureParentRelease memoizes the world matrix clip ci of parent track ri leaves its target at: the parent's world matrix at the clip's end times the clip's offset.
func (p *TimelinePlayer) ensureParentRelease(ri, ci int) {
	key := parentClipKey{ri, ci}
	if _, ok := p.parentMemo.releases[key]; ok {
		return
	}
	p.ensureParentOffset(ri, ci)
	off := p.parentMemo.offsets[key]
	if !off.ok {
		p.parentMemo.releases[key] = parentMatrix{}
		return
	}
	cl := &p.parentTracks[ri].track.Clips[ci]
	end := time.Duration(cl.Start) + time.Duration(cl.Duration)
	p.ensureParentNeeds(end, ri, 0)
	p.evalParentProbe(end, ri, 0)
	p.parentMemo.releases[key] = parentMatrix{m: p.worldMatrix3D(cl.Parent).Mul(off.m), ok: true}
}

// evalParentProbe poses the scene's transforms at at as applyPose would up to the parent tracks, without callbacks, then evaluates the parent tracks before upto and the first clipLimit clips of track upto. applyPose restores and evaluates everything again afterwards, so the probe leaves nothing behind.
func (p *TimelinePlayer) evalParentProbe(at time.Duration, upto, clipLimit int) {
	p.restorePose3D()
	for _, id := range p.actorOrder {
		pose, _, _ := p.evalActor3D(id, at)
		p.writeActor3D(id, pose)
	}
	p.evalAnimations(at)
	p.evalParentTracks(at, upto, clipLimit)
}

// evalParentTracks places the target of each parent track before upto, and of track upto by its first clipLimit clips, in file order, so a track sees the objects earlier tracks placed. During a clip the target's world matrix is its parent's current world matrix times the clip's offset; after a clip with hold it stays at the world matrix it was released at until the track's next clip; otherwise the track leaves it alone.
func (p *TimelinePlayer) evalParentTracks(at time.Duration, upto, clipLimit int) {
	for ri := 0; ri <= upto && ri < len(p.parentTracks); ri++ {
		rt := &p.parentTracks[ri]
		if !rt.resolved {
			continue
		}
		limit := len(rt.track.Clips)
		if ri == upto {
			limit = clipLimit
		}
		ci, held, ok := p.parentClipAt(rt.track, at, limit)
		if !ok {
			continue
		}
		key := parentClipKey{ri, ci}
		var world math3d.Mat4
		if held {
			rel := p.parentMemo.releases[key]
			if !rel.ok {
				continue
			}
			world = rel.m
		} else {
			off := p.parentMemo.offsets[key]
			if !off.ok {
				continue
			}
			world = p.worldMatrix3D(rt.track.Clips[ci].Parent).Mul(off.m)
		}
		p.placeWorld3D(rt.track.Target, world)
	}
}

// placeWorld3D writes id's local transform, in the space of its authored parent, so its world matrix becomes world, on its scene3d node and its scene object. When the parent is singular or the local transform would need shear, which a Transform cannot hold, it leaves id unchanged.
func (p *TimelinePlayer) placeWorld3D(id string, world math3d.Mat4) {
	inv, ok := p.parentWorldMatrix3D(id).Inverse()
	if !ok {
		return
	}
	pos, rot, scale, ok := inv.Mul(world).Decompose()
	if !ok {
		return
	}
	if n := p.nodes3D[id]; n != nil {
		n.Local = math3d.Transform{Pos: pos, Rot: rot, Scale: scale}
	}
	if o := p.docObjects[id]; o != nil {
		o.X, o.Y, o.PosZ = pos.X, pos.Y, pos.Z
		o.RotX, o.RotY, o.RotZ = sceneRotFromQuat(rot)
		// Keep the authored pointer, and so an omitted scale, when the scale did not change.
		if !nearScale(o.EffectiveScaleX(), scale.X) {
			sx := scale.X
			o.ScaleX = &sx
		}
		if !nearScale(o.EffectiveScaleY(), scale.Y) {
			sy := scale.Y
			o.ScaleY = &sy
		}
		if !nearScale(o.EffectiveScaleZ(), scale.Z) {
			sz := scale.Z
			o.ScaleZ = &sz
		}
	}
}

// nearScale reports whether a and b are the same scale within float32 rounding.
func nearScale(a, b float32) bool {
	return math.Abs(float64(a-b)) <= 1e-5*math.Max(1, math.Abs(float64(a)))
}
