package cutscene

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

// ikTrackRuntime is one "ik" track as the player solves it. resolved reports that upper, lower and end each have a scene3d node or a scene object to read and write; a player built without a scene leaves it false and the track does nothing.
type ikTrackRuntime struct {
	track    *Track
	resolved bool
}

// initIKTrack checks ik track ti against the scene when there is one (every object exists, upper, lower and end form a parent chain, and no clip's target is part of the chain or below it) and records it for evalIK in file order.
func (p *TimelinePlayer) initIKTrack(ti int, tr *Track, hasScene3D bool) error {
	joints := []struct{ field, id string }{{"upper", tr.Upper}, {"lower", tr.Lower}, {"end", tr.End}}
	resolved := true
	for _, j := range joints {
		if !p.hasTransform3D(j.id) {
			if hasScene3D {
				return fmt.Errorf("cutscene: track %d (ik): 3D scene has no %s object %q", ti, j.field, j.id)
			}
			resolved = false
		}
	}
	if resolved {
		if !p.isParent3D(tr.Lower, tr.Upper) {
			return fmt.Errorf("cutscene: track %d (ik): lower %q is not a child of upper %q", ti, tr.Lower, tr.Upper)
		}
		if !p.isParent3D(tr.End, tr.Lower) {
			return fmt.Errorf("cutscene: track %d (ik): end %q is not a child of lower %q", ti, tr.End, tr.Lower)
		}
	}
	for ci := range tr.Clips {
		cl := &tr.Clips[ci]
		if cl.Target == "" {
			continue
		}
		if !p.hasTransform3D(cl.Target) {
			if hasScene3D {
				return fmt.Errorf("cutscene: track %d clip %d (%s): 3D scene has no ik target %q", ti, ci, clipLabelForErr(cl, ci), cl.Target)
			}
			resolved = false
			continue
		}
		if resolved && p.isSelfOrDescendant3D(cl.Target, tr.Upper) {
			return fmt.Errorf("cutscene: track %d clip %d (%s): ik target %q is part of the chain it poses (at or below upper %q)", ti, ci, clipLabelForErr(cl, ci), cl.Target, tr.Upper)
		}
	}
	p.ikTracks = append(p.ikTracks, ikTrackRuntime{track: tr, resolved: resolved})
	return nil
}

// hasTransform3D reports whether id has a scene3d node or a scene object whose transform an ik track can read and write.
func (p *TimelinePlayer) hasTransform3D(id string) bool {
	return p.nodes3D[id] != nil || p.docObjects[id] != nil
}

// isParent3D reports whether parent is child's direct parent, by their scene3d nodes when both have one and by the scene document otherwise.
func (p *TimelinePlayer) isParent3D(child, parent string) bool {
	if cn, pn := p.nodes3D[child], p.nodes3D[parent]; cn != nil && pn != nil {
		return cn.Parent() == pn
	}
	if po := p.docParents[child]; po != nil {
		return po.ID == parent
	}
	return false
}

// isSelfOrDescendant3D reports whether id is ancestor or lies below it.
func (p *TimelinePlayer) isSelfOrDescendant3D(id, ancestor string) bool {
	if id == ancestor {
		return true
	}
	if n, an := p.nodes3D[id], p.nodes3D[ancestor]; n != nil && an != nil {
		return n.IsDescendantOf(an)
	}
	for po := p.docParents[id]; po != nil; po = p.docParents[po.ID] {
		if po.ID == ancestor {
			return true
		}
	}
	return false
}

// worldTransform3D returns id's current world transform, from its scene3d node when it has one and from the scene document otherwise.
func (p *TimelinePlayer) worldTransform3D(id string) math3d.Transform {
	if n := p.nodes3D[id]; n != nil {
		return n.WorldTransform()
	}
	return p.docWorldTransform3D(id)
}

// parentWorldRot3D returns the world rotation of id's parent, or identity at the root.
func (p *TimelinePlayer) parentWorldRot3D(id string) math3d.Quat {
	if n := p.nodes3D[id]; n != nil {
		if parent := n.Parent(); parent != nil {
			return parent.WorldTransform().Rot
		}
		return math3d.QuatIdentity()
	}
	if po := p.docParents[id]; po != nil {
		return p.docWorldTransform3D(po.ID).Rot
	}
	return math3d.QuatIdentity()
}

// localRot3D returns id's current local rotation.
func (p *TimelinePlayer) localRot3D(id string) math3d.Quat {
	if n := p.nodes3D[id]; n != nil {
		return n.Local.Rot
	}
	if o := p.docObjects[id]; o != nil {
		return sceneformat.ObjectLocalTransform3D(o).Rot
	}
	return math3d.QuatIdentity()
}

// writeLocalRot3D sets id's local rotation on its scene3d node and on its scene object, as writeActor3D writes both.
func (p *TimelinePlayer) writeLocalRot3D(id string, q math3d.Quat) {
	if n := p.nodes3D[id]; n != nil {
		n.Local.Rot = q
	}
	if o := p.docObjects[id]; o != nil {
		o.RotX, o.RotY, o.RotZ = sceneRotFromQuat(q)
	}
}

// restoreIKJoints puts every ik track's upper and lower back to their transforms at construction, so each applyPose solves from the pose the other tracks give at that time and not from the previous frame's solution, which keeps Seek(t) equal to stepping to t.
func (p *TimelinePlayer) restoreIKJoints() {
	for i := range p.ikTracks {
		rt := &p.ikTracks[i]
		if !rt.resolved {
			continue
		}
		for _, id := range [2]string{rt.track.Upper, rt.track.Lower} {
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
}

// evalIK solves each ik track's clip active at at, in file order, so a later track sees the chains earlier ones posed.
func (p *TimelinePlayer) evalIK(at time.Duration) {
	for i := range p.ikTracks {
		rt := &p.ikTracks[i]
		if !rt.resolved {
			continue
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
			if weight > 0 {
				p.solveIK(rt.track, cl, weight)
			}
			break
		}
	}
}

// solveIK turns tr's upper and lower so its end reaches cl's goal, bending towards cl's pole, blended over the current local rotations by weight. anim3d.SolveTwoBoneIK returns world-space delta rotations; each is moved into its joint's parent frame the way anim3d's TwoBoneIK modifier does it for skeleton joints.
func (p *TimelinePlayer) solveIK(tr *Track, cl *Clip, weight float64) {
	var goal math3d.Vec3
	if cl.TargetPos != nil {
		goal = vec3FromArr(*cl.TargetPos)
	} else {
		goal = p.worldTransform3D(cl.Target).Pos
	}
	pole := vec3Opt(cl.Pole)
	upperW := p.worldTransform3D(tr.Upper)
	lowerW := p.worldTransform3D(tr.Lower)
	endW := p.worldTransform3D(tr.End)
	_, _, upperDelta, lowerDelta := anim3d.SolveTwoBoneIK(upperW.Pos, lowerW.Pos, endW.Pos, goal, pole)

	upperParent := p.parentWorldRot3D(tr.Upper)
	upperLocal := p.localRot3D(tr.Upper)
	newUpper := upperParent.Inverse().Mul(upperDelta).Mul(upperParent).Mul(upperLocal).Norm()

	// Lower's parent is upper, whose world rotation turns by upperDelta with it.
	lowerParent := upperDelta.Mul(upperW.Rot).Norm()
	lowerLocal := p.localRot3D(tr.Lower)
	newLower := lowerParent.Inverse().Mul(lowerDelta).Mul(lowerParent).Mul(lowerLocal).Norm()

	if weight < 1 {
		newUpper = upperLocal.Slerp(newUpper, float32(weight)).Norm()
		newLower = lowerLocal.Slerp(newLower, float32(weight)).Norm()
	}
	p.writeLocalRot3D(tr.Upper, newUpper)
	p.writeLocalRot3D(tr.Lower, newLower)
}
