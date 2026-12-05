package cutscene

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// copyTrackRuntime is a copy track the player evaluates: the track, its index in the cutscene (for the file-ordered pass shared with aim tracks), whether its objects resolved, and the channels any of its clips writes, which restoreCopyTracks resets every frame.
type copyTrackRuntime struct {
	track    *Track
	index    int
	resolved bool
	location bool
	rotation bool
	scale    bool
}

// copyAxes reports which of x, y and z a copy clip channel lists.
func copyAxes(axes string) [3]bool {
	return [3]bool{strings.ContainsRune(axes, 'x'), strings.ContainsRune(axes, 'y'), strings.ContainsRune(axes, 'z')}
}

// initCopyTrack checks copy track ti against the scene when there is one (the constrained object and every clip's source exist, and no source is the object or below it) and records it for the aim and copy pass in file order.
func (p *TimelinePlayer) initCopyTrack(ti int, tr *Track, hasScene3D bool) error {
	rt := copyTrackRuntime{track: tr, index: ti, resolved: true}
	if !p.hasTransform3D(tr.Target) {
		if hasScene3D {
			return timelineFieldError(loaderr.Path("tracks", ti, "target"), fmt.Sprintf("cutscene: track %d (copy): 3D scene has no object %q", ti, tr.Target))
		}
		rt.resolved = false
	}
	for ci := range tr.Clips {
		cl := &tr.Clips[ci]
		rt.location = rt.location || cl.Location != ""
		rt.rotation = rt.rotation || cl.Rotation != ""
		rt.scale = rt.scale || cl.Scale != ""
		if !p.hasTransform3D(cl.Target) {
			if hasScene3D {
				return timelineFieldError(loaderr.Path("tracks", ti, "clips", ci, "target"), fmt.Sprintf("cutscene: track %d clip %d (%s): 3D scene has no copy source %q", ti, ci, clipLabelForErr(cl, ci), cl.Target))
			}
			rt.resolved = false
			continue
		}
		if rt.resolved && p.isSelfOrDescendant3D(cl.Target, tr.Target) {
			return timelineFieldError(loaderr.Path("tracks", ti, "clips", ci, "target"), fmt.Sprintf("cutscene: track %d clip %d (%s): copy source %q is the object %q or below it", ti, ci, clipLabelForErr(cl, ci), cl.Target, tr.Target))
		}
	}
	p.copyTracks = append(p.copyTracks, rt)
	return nil
}

// restoreCopyTracks puts the channels each copy track writes on its object back to their values at construction, so every applyPose copies over the pose the other tracks give at that time and not over the previous frame's result, which keeps Seek(t) equal to stepping to t. Channels no clip of the track writes are left alone.
func (p *TimelinePlayer) restoreCopyTracks() {
	for i := range p.copyTracks {
		rt := &p.copyTracks[i]
		if !rt.resolved {
			continue
		}
		id := rt.track.Target
		if n := p.nodes3D[id]; n != nil {
			if initTr, ok := p.initNodes3D[id]; ok {
				if rt.location {
					n.Local.Pos = initTr.Pos
				}
				if rt.rotation {
					n.Local.Rot = initTr.Rot
				}
				if rt.scale {
					n.Local.Scale = initTr.Scale
				}
			}
		}
		if o := p.docObjects[id]; o != nil {
			if initD, ok := p.initDoc3D[id]; ok {
				if rt.location {
					o.X, o.Y, o.PosZ = initD.x, initD.y, initD.z
				}
				if rt.rotation {
					o.RotX, o.RotY, o.RotZ = initD.rotX, initD.rotY, initD.rotZ
				}
				if rt.scale {
					o.ScaleX, o.ScaleY, o.ScaleZ = initD.scaleX, initD.scaleY, initD.scaleZ
				}
			}
		}
	}
}

// evalAimAndCopy evaluates aim and copy tracks in one pass in file order, so a copy track sees an object an earlier aim track turned, and an aim track sees an object an earlier copy track moved.
func (p *TimelinePlayer) evalAimAndCopy(at time.Duration) {
	ai, ci := 0, 0
	for ai < len(p.aimTracks) || ci < len(p.copyTracks) {
		if ci == len(p.copyTracks) || (ai < len(p.aimTracks) && p.aimTracks[ai].index < p.copyTracks[ci].index) {
			p.evalAimTrack(&p.aimTracks[ai], at)
			ai++
			continue
		}
		p.evalCopyTrack(&p.copyTracks[ci], at)
		ci++
	}
}

// evalCopyTrack applies the copy clip of rt active at at, if any, weighted by its influence times its ease weight.
func (p *TimelinePlayer) evalCopyTrack(rt *copyTrackRuntime, at time.Duration) {
	if !rt.resolved {
		return
	}
	for ci := range rt.track.Clips {
		cl := &rt.track.Clips[ci]
		start := time.Duration(cl.Start)
		dur := time.Duration(cl.Duration)
		end := start + dur
		if at < start {
			break
		}
		if at >= end && (at != p.length || end != p.length) {
			continue
		}
		weight := clipBlendWeight(at-start, dur, time.Duration(cl.EaseIn), time.Duration(cl.EaseOut), cl.Easing)
		if cl.Influence != nil {
			weight *= float64(*cl.Influence)
		}
		if weight > 0 {
			p.solveCopy(rt.track.Target, cl, float32(weight))
		}
		break
	}
}

// solveCopy copies the listed channels of cl's source's world transform onto id, written into id's parent space and blended from id's current local transform by weight.
//
// Location is taken from the translation of the world matrices the scene is drawn with and mapped through the inverse parent world matrix, so it is exact under any parent chain. Rotation and scale need the world matrices of the source, the object and its parent to decompose into translation, rotation and scale; a sheared one (a non-uniformly scaled ancestor under a rotated child) skips those channels for the frame rather than write a wrong pose.
func (p *TimelinePlayer) solveCopy(id string, cl *Clip, weight float32) {
	parent := p.parentWorldMatrix3D(id)
	parentInv, ok := parent.Inverse()
	if !ok {
		return
	}
	add := cl.Mix == "add"
	srcWorld := p.worldMatrix3D(cl.Target)
	ownWorld := p.worldMatrix3D(id)
	local := p.localTransform3D(id)

	if cl.Location != "" {
		axes := copyAxes(cl.Location)
		src := srcWorld.TransformPoint(math3d.Vec3Zero())
		pos := ownWorld.TransformPoint(math3d.Vec3Zero())
		off := vec3Opt(cl.Offset)
		pick := func(i int, own, s, o float32) float32 {
			if !axes[i] {
				return own
			}
			if add {
				return own + s + o
			}
			return s + o
		}
		want := math3d.Vec3{X: pick(0, pos.X, src.X, off.X), Y: pick(1, pos.Y, src.Y, off.Y), Z: pick(2, pos.Z, src.Z, off.Z)}
		lp := parentInv.TransformPoint(want)
		p.writeLocalPos3D(id, local.Pos.Lerp(lp, weight))
	}

	if cl.Rotation == "" && cl.Scale == "" {
		return
	}
	_, srcRot, srcScale, okSrc := srcWorld.Decompose()
	_, ownRot, ownScale, okOwn := ownWorld.Decompose()
	if !okSrc || !okOwn {
		return
	}
	rot := ownRot
	if cl.Rotation != "" {
		rot = copyRotation(ownRot, srcRot, copyAxes(cl.Rotation), add)
	}
	scale := ownScale
	if cl.Scale != "" {
		axes := copyAxes(cl.Scale)
		pick := func(i int, own, s float32) float32 {
			if !axes[i] {
				return own
			}
			if add {
				return own * s
			}
			return s
		}
		scale = math3d.Vec3{X: pick(0, ownScale.X, srcScale.X), Y: pick(1, ownScale.Y, srcScale.Y), Z: pick(2, ownScale.Z, srcScale.Z)}
	}
	want := math3d.Transform{Rot: rot, Scale: scale}.ToMat4()
	_, lr, ls, ok := parentInv.Mul(want).Decompose()
	if !ok {
		return
	}
	if cl.Rotation != "" {
		p.writeLocalRot3D(id, local.Rot.Slerp(lr, weight).Norm())
	}
	if cl.Scale != "" {
		p.writeLocalScale3D(id, local.Scale.Lerp(ls, weight))
	}
}

// copyRotation returns the world rotation a copy clip gives an object whose world rotation is own, from a source whose world rotation is src. All three axes copy the full rotation as a quaternion (with add, src applied after own); a subset replaces, or with add sums, only the listed components of the scene's rotX/rotY/rotZ decomposition of both.
func copyRotation(own, src math3d.Quat, axes [3]bool, add bool) math3d.Quat {
	if axes[0] && axes[1] && axes[2] {
		if add {
			return src.Mul(own).Norm()
		}
		return src.Norm()
	}
	e := sceneEuler(own)
	for i, s := range sceneEuler(src) {
		if !axes[i] {
			continue
		}
		if add {
			e[i] += s
		} else {
			e[i] = s
		}
	}
	return sceneRotRadToQuat(e)
}

// sceneEuler decomposes q into the scene's rotX, rotY and rotZ in radians. Every rotation has two such decompositions, (x, y, z) and (x+π, π-y, z+π); sceneRotFromQuat keeps y within ±π/2, which writes a pure turn of more than 90° about Y as a half turn about X and Z plus a smaller Y. A copy of only some axes needs the decomposition a person would write, so sceneEuler returns the one whose X and Z turns are smaller.
func sceneEuler(q math3d.Quat) [3]float32 {
	x, y, z := sceneRotFromQuat(q)
	wrap := func(a float64) float64 { return math.Remainder(a, 2*math.Pi) }
	ax, ay, az := wrap(float64(x)+math.Pi), wrap(math.Pi-float64(y)), wrap(float64(z)+math.Pi)
	if math.Abs(ax)+math.Abs(az) < math.Abs(float64(x))+math.Abs(float64(z))-1e-6 {
		return [3]float32{float32(ax), float32(ay), float32(az)}
	}
	return [3]float32{x, y, z}
}

// sceneRotRadToQuat converts rotX, rotY and rotZ in radians to a rotation the way sceneformat.ObjectLocalTransform3D reads them (the quaternion Rz * Ry * Rx).
func sceneRotRadToQuat(e [3]float32) math3d.Quat {
	rx := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, e[0])
	ry := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, e[1])
	rz := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, e[2])
	return rz.Mul(ry).Mul(rx)
}

// writeLocalPos3D sets id's local position on its scene3d node and on its scene object, as writeActor3D writes both.
func (p *TimelinePlayer) writeLocalPos3D(id string, v math3d.Vec3) {
	if n := p.nodes3D[id]; n != nil {
		n.Local.Pos = v
	}
	if o := p.docObjects[id]; o != nil {
		o.X, o.Y, o.PosZ = v.X, v.Y, v.Z
	}
}

// writeLocalScale3D sets id's local scale on its scene3d node and on its scene object, as writeActor3D writes both.
func (p *TimelinePlayer) writeLocalScale3D(id string, s math3d.Vec3) {
	if n := p.nodes3D[id]; n != nil {
		n.Local.Scale = s
	}
	if o := p.docObjects[id]; o != nil {
		sx, sy, sz := s.X, s.Y, s.Z
		o.ScaleX, o.ScaleY, o.ScaleZ = &sx, &sy, &sz
	}
}
