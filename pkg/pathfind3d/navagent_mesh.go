package pathfind3d

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/pathfind"
	"github.com/nsgo-dev/game/pkg/world3d"
)

type navAgentPortal struct {
	from     NavPolyRef
	to       NavPolyRef
	left     math3d.Vec3
	right    math3d.Vec3
	endPos   math3d.Vec3
	flags    uint32
	linkID   int
	offMesh  bool
	radius   float32
	area     NavArea
	userData any
}

// navAgentMesh is the minimal 3D navigation surface satisfied by both NavMesh and
// TiledNavMesh so NavAgent can maintain salted NavPolyRef corridors, track exact 3D
// surface elevation, perform local repairs, slide along boundaries, and react to per-tile updates.
type navAgentMesh interface {
	isEmpty() bool
	isTiled() bool
	Revision() uint64
	tileVersion(coord world3d.ChunkCoord) uint64
	hasTile(coord world3d.ChunkCoord) bool
	validRef(ref NavPolyRef) bool
	allowsRef(ref NavPolyRef, filter NavFilter) bool
	containsRefXZ(ref NavPolyRef, x, z float32) bool
	containsRef3D(ref NavPolyRef, p math3d.Vec3) bool
	heightAtRef(ref NavPolyRef, x, z, fallbackY float32) float32
	closestPointOnRef(ref NavPolyRef, p math3d.Vec3) math3d.Vec3
	findPolyRef(p math3d.Vec3, filter NavFilter) (NavPolyRef, bool)
	nearestPolyRef(p math3d.Vec3, filter NavFilter) (NavPolyRef, math3d.Vec3, bool)
	nearestPointRef(p, extent math3d.Vec3, filter NavFilter) (NavPolyRef, math3d.Vec3, bool)
	verticalTol() float32
	forEachNeighborPortal(ref NavPolyRef, fn func(navAgentPortal) bool)
	portalBetween(from, to NavPolyRef) (navAgentPortal, bool)
	raycastSurface(start, target math3d.Vec3, filter NavFilter) (math3d.Vec3, bool)
	findCorridorRefs(start, goal math3d.Vec3, filter NavFilter, allowPartial bool) (corridor []NavPolyRef, portals []navAgentPortal, endPt math3d.Vec3, partial bool, ok bool)
	finalizeAgentCorridor(start, end math3d.Vec3, corridor []NavPolyRef, portals []navAgentPortal, filter NavFilter) []math3d.Vec3
	watchCorridor(tiles []world3d.ChunkCoord, fn func(NavTileChange)) NavPathWatchID
	unwatchCorridor(id NavPathWatchID)
}

func plainPolyRef(idx int) NavPolyRef {
	return NavPolyRef{Poly: int32(idx), Salt: 1}
}

// --- *NavMesh implementation of navAgentMesh ---

func (nm *NavMesh) isEmpty() bool {
	return nm == nil || len(nm.Polys) == 0
}

func (nm *NavMesh) isTiled() bool { return false }

func (nm *NavMesh) tileVersion(world3d.ChunkCoord) uint64 { return 0 }

func (nm *NavMesh) hasTile(world3d.ChunkCoord) bool { return true }

func (nm *NavMesh) verticalTol() float32 {
	if nm != nil && nm.VerticalTolerance > 0 {
		return nm.VerticalTolerance
	}
	return defaultVerticalTolerance
}

func (nm *NavMesh) validRef(ref NavPolyRef) bool {
	return nm != nil && ref.Salt == 1 && ref.Poly >= 0 && int(ref.Poly) < len(nm.Polys)
}

func (nm *NavMesh) allowsRef(ref NavPolyRef, filter NavFilter) bool {
	if !nm.validRef(ref) {
		return false
	}
	p := &nm.Polys[ref.Poly]
	return filter.Allows(p.Area, p.Flags)
}

func (nm *NavMesh) containsRefXZ(ref NavPolyRef, x, z float32) bool {
	if !nm.validRef(ref) {
		return false
	}
	return nm.Polys[ref.Poly].ContainsXZ(x, z)
}

func (nm *NavMesh) containsRef3D(ref NavPolyRef, p math3d.Vec3) bool {
	if !nm.validRef(ref) {
		return false
	}
	poly := &nm.Polys[ref.Poly]
	if !poly.ContainsXZ(p.X, p.Z) {
		return false
	}
	dy := float32(math.Abs(float64(p.Y - poly.HeightAt(p.X, p.Z))))
	return dy <= nm.verticalTol()
}

func (nm *NavMesh) heightAtRef(ref NavPolyRef, x, z, fallbackY float32) float32 {
	if !nm.validRef(ref) {
		return fallbackY
	}
	return nm.Polys[ref.Poly].HeightAt(x, z)
}

func (nm *NavMesh) closestPointOnRef(ref NavPolyRef, p math3d.Vec3) math3d.Vec3 {
	if !nm.validRef(ref) {
		return p
	}
	return closestPointOnNavPoly(&nm.Polys[ref.Poly], p)
}

func (nm *NavMesh) findPolyRef(p math3d.Vec3, filter NavFilter) (NavPolyRef, bool) {
	if nm == nil {
		return NavPolyRef{}, false
	}
	idx, ok := nm.FindPolygonWithFilter(p, filter)
	if !ok {
		return NavPolyRef{}, false
	}
	return plainPolyRef(idx), true
}

func (nm *NavMesh) nearestPolyRef(p math3d.Vec3, filter NavFilter) (NavPolyRef, math3d.Vec3, bool) {
	if nm == nil {
		return NavPolyRef{}, math3d.Vec3{}, false
	}
	idx, clamped, ok := nm.NearestPolygonWithFilter(p, filter)
	if !ok {
		return NavPolyRef{}, math3d.Vec3{}, false
	}
	return plainPolyRef(idx), clamped, true
}

func (nm *NavMesh) nearestPointRef(p, extent math3d.Vec3, filter NavFilter) (NavPolyRef, math3d.Vec3, bool) {
	if nm == nil {
		return NavPolyRef{}, math3d.Vec3{}, false
	}
	clamped, idx, ok := nm.NearestPointWithFilter(p, extent, filter)
	if !ok {
		return NavPolyRef{}, math3d.Vec3{}, false
	}
	return plainPolyRef(idx), clamped, true
}

func (nm *NavMesh) makeAgentPortal(fromIdx int, link NavLink) navAgentPortal {
	ap := navAgentPortal{
		from:    plainPolyRef(fromIdx),
		to:      plainPolyRef(link.Neighbor),
		left:    link.Left,
		right:   link.Right,
		endPos:  link.End,
		flags:   link.Flags,
		linkID:  link.LinkID,
		offMesh: link.OffMesh,
	}
	if link.OffMesh {
		ap.radius, ap.area, _, ap.userData = nm.offMeshMeta(link)
	}
	return ap
}

func (nm *NavMesh) forEachNeighborPortal(ref NavPolyRef, fn func(navAgentPortal) bool) {
	if !nm.validRef(ref) {
		return
	}
	fromIdx := int(ref.Poly)
	for _, link := range nm.Polys[fromIdx].Links {
		if !fn(nm.makeAgentPortal(fromIdx, link)) {
			return
		}
	}
}

func (nm *NavMesh) portalBetween(from, to NavPolyRef) (navAgentPortal, bool) {
	if !nm.validRef(from) || !nm.validRef(to) {
		return navAgentPortal{}, false
	}
	fromIdx := int(from.Poly)
	toIdx := int(to.Poly)
	for _, link := range nm.Polys[fromIdx].Links {
		if !link.OffMesh && link.Neighbor == toIdx {
			return nm.makeAgentPortal(fromIdx, link), true
		}
	}
	return navAgentPortal{}, false
}

func (nm *NavMesh) raycastSurface(start, target math3d.Vec3, filter NavFilter) (math3d.Vec3, bool) {
	if nm == nil {
		return start, true
	}
	hit, blocked := nm.RaycastWithFilter(start, target, filter)
	return hit.Point, blocked
}

func (nm *NavMesh) findCorridorRefs(start, goal math3d.Vec3, filter NavFilter, _ bool) ([]NavPolyRef, []navAgentPortal, math3d.Vec3, bool, bool) {
	if nm == nil {
		return nil, nil, math3d.Vec3{}, false, false
	}
	polys, links, ok := nm.findCorridorWithFilter(start, goal, filter)
	if !ok {
		return nil, nil, math3d.Vec3{}, false, false
	}
	corridor := make([]NavPolyRef, len(polys))
	for i, idx := range polys {
		corridor[i] = plainPolyRef(idx)
	}
	portals := make([]navAgentPortal, len(links))
	for i, link := range links {
		portals[i] = nm.makeAgentPortal(polys[i], link)
	}
	endPt := goal
	endPt.Y = nm.Polys[polys[len(polys)-1]].HeightAt(goal.X, goal.Z)
	return corridor, portals, endPt, false, true
}

func (nm *NavMesh) finalizeAgentCorridor(start, end math3d.Vec3, corridor []NavPolyRef, portals []navAgentPortal, _ NavFilter) []math3d.Vec3 {
	polys := make([]int, len(corridor))
	for i, ref := range corridor {
		polys[i] = int(ref.Poly)
	}
	links := make([]NavLink, len(portals))
	for i, p := range portals {
		links[i] = NavLink{
			Neighbor: int(p.to.Poly),
			Left:     p.left,
			Right:    p.right,
			End:      p.endPos,
			Flags:    p.flags,
			LinkID:   p.linkID,
			OffMesh:  p.offMesh,
		}
	}
	path, _ := nm.smoothCorridorWithLinks(polys, links, start, end)
	return path
}

func (nm *NavMesh) watchCorridor([]world3d.ChunkCoord, func(NavTileChange)) NavPathWatchID { return 0 }

func (nm *NavMesh) unwatchCorridor(NavPathWatchID) {}

// --- *TiledNavMesh implementation of navAgentMesh ---

func (tm *TiledNavMesh) isEmpty() bool {
	return tm == nil || tm.polyCount == 0
}

func (tm *TiledNavMesh) isTiled() bool { return true }

func (tm *TiledNavMesh) tileVersion(coord world3d.ChunkCoord) uint64 { return tm.TileVersion(coord) }

func (tm *TiledNavMesh) hasTile(coord world3d.ChunkCoord) bool { return tm.HasTile(coord) }

func (tm *TiledNavMesh) validRef(ref NavPolyRef) bool {
	_, p := tm.resolveRef(ref)
	return p != nil
}

func (tm *TiledNavMesh) allowsRef(ref NavPolyRef, filter NavFilter) bool {
	_, p := tm.resolveRef(ref)
	return p != nil && filter.Allows(p.Area, p.Flags)
}

func (tm *TiledNavMesh) containsRefXZ(ref NavPolyRef, x, z float32) bool {
	_, p := tm.resolveRef(ref)
	return p != nil && p.ContainsXZ(x, z)
}

func (tm *TiledNavMesh) containsRef3D(ref NavPolyRef, p math3d.Vec3) bool {
	_, poly := tm.resolveRef(ref)
	if poly == nil || !poly.ContainsXZ(p.X, p.Z) {
		return false
	}
	dy := float32(math.Abs(float64(p.Y - poly.HeightAt(p.X, p.Z))))
	return dy <= tm.verticalTol()
}

func (tm *TiledNavMesh) heightAtRef(ref NavPolyRef, x, z, fallbackY float32) float32 {
	_, poly := tm.resolveRef(ref)
	if poly == nil {
		return fallbackY
	}
	return poly.HeightAt(x, z)
}

func (tm *TiledNavMesh) closestPointOnRef(ref NavPolyRef, p math3d.Vec3) math3d.Vec3 {
	_, poly := tm.resolveRef(ref)
	if poly == nil {
		return p
	}
	return closestPointOnNavPoly(poly, p)
}

func (tm *TiledNavMesh) findPolyRef(p math3d.Vec3, filter NavFilter) (NavPolyRef, bool) {
	if tm == nil {
		return NavPolyRef{}, false
	}
	return tm.FindPolygonWithFilter(p, filter)
}

func (tm *TiledNavMesh) nearestPolyRef(p math3d.Vec3, filter NavFilter) (NavPolyRef, math3d.Vec3, bool) {
	if tm == nil {
		return NavPolyRef{}, math3d.Vec3{}, false
	}
	return tm.NearestPolygonWithFilter(p, filter)
}

func (tm *TiledNavMesh) nearestPointRef(p, extent math3d.Vec3, filter NavFilter) (NavPolyRef, math3d.Vec3, bool) {
	if tm == nil {
		return NavPolyRef{}, math3d.Vec3{}, false
	}
	clamped, ref, ok := tm.NearestPointWithFilter(p, extent, filter)
	if !ok {
		return NavPolyRef{}, math3d.Vec3{}, false
	}
	return ref, clamped, true
}

func (tm *TiledNavMesh) makeAgentPortal(from NavPolyRef, tl tiledLink3D) (navAgentPortal, bool) {
	if tl.toSlot < 0 || int(tl.toSlot) >= len(tm.slots) {
		return navAgentPortal{}, false
	}
	dst := tm.slots[tl.toSlot]
	if dst == nil || tl.toPoly < 0 || int(tl.toPoly) >= len(dst.polys) {
		return navAgentPortal{}, false
	}
	return navAgentPortal{
		from:  from,
		to:    NavPolyRef{Tile: dst.coord, Poly: tl.toPoly, Salt: dst.salt},
		left:  tl.left,
		right: tl.right,
	}, true
}

func (tm *TiledNavMesh) forEachNeighborPortal(ref NavPolyRef, fn func(navAgentPortal) bool) {
	slot, poly := tm.resolveRef(ref)
	if poly == nil || int(ref.Poly) >= len(slot.polyLinks) {
		return
	}
	for _, lid := range slot.polyLinks[ref.Poly] {
		if ap, ok := tm.makeAgentPortal(ref, slot.links[lid]); ok {
			if !fn(ap) {
				return
			}
		}
	}
}

func (tm *TiledNavMesh) portalBetween(from, to NavPolyRef) (navAgentPortal, bool) {
	slot, poly := tm.resolveRef(from)
	if poly == nil || int(from.Poly) >= len(slot.polyLinks) {
		return navAgentPortal{}, false
	}
	for _, lid := range slot.polyLinks[from.Poly] {
		if ap, ok := tm.makeAgentPortal(from, slot.links[lid]); ok && ap.to == to {
			return ap, true
		}
	}
	return navAgentPortal{}, false
}

func (tm *TiledNavMesh) raycastSurface(start, target math3d.Vec3, filter NavFilter) (math3d.Vec3, bool) {
	if tm == nil {
		return start, true
	}
	hit, blocked := tm.RaycastWithFilter(start, target, filter)
	return hit.Point, blocked
}

func (tm *TiledNavMesh) findCorridorRefs(start, goal math3d.Vec3, filter NavFilter, allowPartial bool) ([]NavPolyRef, []navAgentPortal, math3d.Vec3, bool, bool) {
	if tm == nil {
		return nil, nil, math3d.Vec3{}, false, false
	}
	res, chain, endPt := tm.findPathRaw(start, goal, filter, pathfind.PathOptions{AllowPartial: allowPartial}, false)
	if !res.Found || len(res.Corridor) == 0 {
		return nil, nil, math3d.Vec3{}, false, false
	}
	portals := make([]navAgentPortal, len(chain))
	for i, tl := range chain {
		ap, ok := tm.makeAgentPortal(res.Corridor[i], tl)
		if !ok {
			return nil, nil, math3d.Vec3{}, false, false
		}
		portals[i] = ap
	}
	return res.Corridor, portals, endPt, res.Partial, true
}

func (tm *TiledNavMesh) finalizeAgentCorridor(start, end math3d.Vec3, corridor []NavPolyRef, portals []navAgentPortal, filter NavFilter) []math3d.Vec3 {
	polyPtrs := make([]*NavPoly, len(corridor))
	for i, ref := range corridor {
		_, p := tm.resolveRef(ref)
		if p == nil {
			return nil
		}
		polyPtrs[i] = p
	}
	chain := make([]tiledLink3D, len(portals))
	for i, p := range portals {
		chain[i] = tiledLink3D{
			left:  p.left,
			right: p.right,
		}
	}
	tight, _ := tm.tightenTiledPath3D(smoothCorridorTiled3D(polyPtrs, chain, start, end), corridor, polyPtrs, filter)
	return tight
}

func (tm *TiledNavMesh) watchCorridor(tiles []world3d.ChunkCoord, fn func(NavTileChange)) NavPathWatchID {
	if tm == nil {
		return 0
	}
	return tm.WatchPath(tiles, fn)
}

func (tm *TiledNavMesh) unwatchCorridor(id NavPathWatchID) {
	if tm != nil && id != 0 {
		tm.UnwatchPath(id)
	}
}

// --- Shared zero-allocation 3D XZ-funnel helper over []navAgentPortal ---

// nextAgentFunnelCorner returns the first visible XZ funnel corner from pos along portals toward
// goal without allocating. isGoal is true when the returned corner is goal with straight line of sight.
// offMeshIdx is the index into portals if the returned corner is an off-mesh link entry, or -1.
func nextAgentFunnelCorner(pos, goal math3d.Vec3, portals []navAgentPortal) (corner math3d.Vec3, isGoal bool, offMeshIdx int) {
	if len(portals) == 0 {
		return goal, true, -1
	}
	if portals[0].offMesh {
		return portals[0].left, false, 0
	}

	endPt := goal
	endIsGoal := true
	endOffMesh := -1
	segLen := len(portals)
	for i := range portals {
		if portals[i].offMesh {
			endPt = portals[i].left
			endIsGoal = false
			endOffMesh = i
			segLen = i
			break
		}
	}

	m := segLen + 2
	const cornerEpsSq float32 = 1e-6 // 1e-3 world units on XZ
	portalApex := pos
	leftPt := pos
	rightPt := pos
	apexIdx, leftIdx, rightIdx := 0, 0, 0

	for i := 1; i < m; i++ {
		var left, right math3d.Vec3
		if i <= segLen {
			left = portals[i-1].left
			right = portals[i-1].right
		} else {
			left = endPt
			right = endPt
		}

		if triArea2(portalApex, rightPt, right) <= 0 {
			if sameXZ(portalApex, rightPt) || sameXZ(portalApex, leftPt) || triArea2(portalApex, leftPt, right) > 0 {
				rightPt = right
				rightIdx = i
			} else {
				if distXZSq(pos, leftPt) > cornerEpsSq {
					return leftPt, false, -1
				}
				portalApex = leftPt
				apexIdx = leftIdx
				leftPt = portalApex
				rightPt = portalApex
				leftIdx = apexIdx
				rightIdx = apexIdx
				i = apexIdx
				continue
			}
		}

		if triArea2(portalApex, leftPt, left) >= 0 {
			if sameXZ(portalApex, leftPt) || sameXZ(portalApex, rightPt) || triArea2(portalApex, rightPt, left) < 0 {
				leftPt = left
				leftIdx = i
			} else {
				if distXZSq(pos, rightPt) > cornerEpsSq {
					return rightPt, false, -1
				}
				portalApex = rightPt
				apexIdx = rightIdx
				leftPt = portalApex
				rightPt = portalApex
				leftIdx = apexIdx
				rightIdx = apexIdx
				i = apexIdx
				continue
			}
		}
	}

	return endPt, endIsGoal, endOffMesh
}
