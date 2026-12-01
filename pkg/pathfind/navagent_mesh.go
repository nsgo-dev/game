package pathfind

import "github.com/nsgo-dev/nsgo/core"

type navAgentPortal struct {
	from     NavPolyRef
	to       NavPolyRef
	left     vec2
	right    vec2
	endPos   vec2
	flags    uint32
	linkID   int
	offMesh  bool
	radius   float32
	area     NavArea
	userData any
}

// navAgentMesh is the minimal navigation surface satisfied by both NavMesh and
// TiledNavMesh so NavAgent can maintain salted NavPolyRef corridors, perform
// local repairs, slide along boundaries, and react to per-tile updates.
type navAgentMesh interface {
	isEmpty() bool
	isTiled() bool
	Revision() uint64
	tileVersion(coord NavTileCoord) uint64
	hasTile(coord NavTileCoord) bool
	validRef(ref NavPolyRef) bool
	allowsRef(ref NavPolyRef, filter NavFilter) bool
	containsRef(ref NavPolyRef, p vec2) bool
	closestPointOnRef(ref NavPolyRef, p vec2) vec2
	findPolyRef(p vec2, filter NavFilter) (NavPolyRef, bool)
	nearestPolyRef(p vec2, filter NavFilter) (NavPolyRef, vec2, bool)
	nearestPointRef(p, extent vec2, filter NavFilter) (NavPolyRef, vec2, bool)
	forEachNeighborPortal(ref NavPolyRef, fn func(navAgentPortal) bool)
	portalBetween(from, to NavPolyRef) (navAgentPortal, bool)
	raycastSurface(start, target vec2, filter NavFilter) (vec2, bool)
	findCorridorRefs(start, goal vec2, filter NavFilter, allowPartial bool) (corridor []NavPolyRef, portals []navAgentPortal, endPt vec2, partial bool, ok bool)
	finalizeAgentCorridor(start, end vec2, corridor []NavPolyRef, portals []navAgentPortal, filter NavFilter) []core.Point
	watchCorridor(tiles []NavTileCoord, fn func(NavTileChange)) NavPathWatchID
	unwatchCorridor(id NavPathWatchID)
}

func plainPolyRef(idx int) NavPolyRef {
	return NavPolyRef{Poly: int32(idx), Salt: 1}
}

// --- *NavMesh implementation of navAgentMesh ---

func (m *NavMesh) isEmpty() bool {
	return m == nil || len(m.polys) == 0
}

func (m *NavMesh) isTiled() bool { return false }

func (m *NavMesh) tileVersion(NavTileCoord) uint64 { return 0 }

func (m *NavMesh) hasTile(NavTileCoord) bool { return true }

func (m *NavMesh) validRef(ref NavPolyRef) bool {
	return m != nil && ref.Salt == 1 && ref.Poly >= 0 && int(ref.Poly) < len(m.polys)
}

func (m *NavMesh) allowsRef(ref NavPolyRef, filter NavFilter) bool {
	if !m.validRef(ref) {
		return false
	}
	p := &m.polys[ref.Poly]
	return filter.Allows(p.area, p.flags)
}

func (m *NavMesh) containsRef(ref NavPolyRef, p vec2) bool {
	if !m.validRef(ref) {
		return false
	}
	return polyContains(&m.polys[ref.Poly], p)
}

func (m *NavMesh) closestPointOnRef(ref NavPolyRef, p vec2) vec2 {
	if !m.validRef(ref) {
		return p
	}
	return closestPointInPoly(&m.polys[ref.Poly], p)
}

func (m *NavMesh) findPolyRef(p vec2, filter NavFilter) (NavPolyRef, bool) {
	if m == nil {
		return NavPolyRef{}, false
	}
	idx := m.FindPolygonWithFilter(toPoint(p), filter)
	if idx < 0 {
		return NavPolyRef{}, false
	}
	return plainPolyRef(idx), true
}

func (m *NavMesh) nearestPolyRef(p vec2, filter NavFilter) (NavPolyRef, vec2, bool) {
	if m == nil {
		return NavPolyRef{}, vec2{}, false
	}
	idx, clamped, ok := m.NearestPolygonWithFilter(toPoint(p), filter)
	if !ok {
		return NavPolyRef{}, vec2{}, false
	}
	return plainPolyRef(idx), toVec2(clamped), true
}

func (m *NavMesh) nearestPointRef(p, extent vec2, filter NavFilter) (NavPolyRef, vec2, bool) {
	if m == nil {
		return NavPolyRef{}, vec2{}, false
	}
	clamped, idx, ok := m.NearestPointWithFilter(toPoint(p), toPoint(extent), filter)
	if !ok {
		return NavPolyRef{}, vec2{}, false
	}
	return plainPolyRef(idx), toVec2(clamped), true
}

func (m *NavMesh) makeAgentPortal(p navPortal) navAgentPortal {
	ap := navAgentPortal{
		from:    plainPolyRef(p.fromPoly),
		to:      plainPolyRef(p.toPoly),
		left:    p.left,
		right:   p.right,
		endPos:  p.endPos,
		flags:   p.flags,
		linkID:  p.linkID,
		offMesh: p.offMesh,
	}
	if p.offMesh {
		ap.radius, ap.area, _, ap.userData = m.offMeshMeta(p)
	}
	return ap
}

func (m *NavMesh) forEachNeighborPortal(ref NavPolyRef, fn func(navAgentPortal) bool) {
	if !m.validRef(ref) {
		return
	}
	for _, pid := range m.polys[ref.Poly].outPortals {
		if !fn(m.makeAgentPortal(m.portals[pid])) {
			return
		}
	}
}

func (m *NavMesh) portalBetween(from, to NavPolyRef) (navAgentPortal, bool) {
	if !m.validRef(from) || !m.validRef(to) {
		return navAgentPortal{}, false
	}
	for _, pid := range m.polys[from.Poly].outPortals {
		p := m.portals[pid]
		if !p.offMesh && p.toPoly == int(to.Poly) {
			return m.makeAgentPortal(p), true
		}
	}
	return navAgentPortal{}, false
}

func (m *NavMesh) raycastSurface(start, target vec2, filter NavFilter) (vec2, bool) {
	if m == nil {
		return start, true
	}
	hit, blocked := m.RaycastWithFilter(toPoint(start), toPoint(target), filter)
	return toVec2(hit.Point), blocked
}

func (m *NavMesh) findCorridorRefs(start, goal vec2, filter NavFilter, _ bool) ([]NavPolyRef, []navAgentPortal, vec2, bool, bool) {
	if m == nil {
		return nil, nil, vec2{}, false, false
	}
	polys, portalIDs, ok := m.findCorridorWithFilter(start, goal, filter)
	if !ok {
		return nil, nil, vec2{}, false, false
	}
	corridor := make([]NavPolyRef, len(polys))
	for i, idx := range polys {
		corridor[i] = plainPolyRef(idx)
	}
	portals := make([]navAgentPortal, len(portalIDs))
	for i, pid := range portalIDs {
		portals[i] = m.makeAgentPortal(m.portals[pid])
	}
	return corridor, portals, goal, false, true
}

func (m *NavMesh) finalizeAgentCorridor(start, end vec2, _ []NavPolyRef, portals []navAgentPortal, _ NavFilter) []core.Point {
	return finalizeAgentPortals2D(start, end, portals)
}

func (m *NavMesh) watchCorridor([]NavTileCoord, func(NavTileChange)) NavPathWatchID { return 0 }

func (m *NavMesh) unwatchCorridor(NavPathWatchID) {}

// --- *TiledNavMesh implementation of navAgentMesh ---

func (tm *TiledNavMesh) isEmpty() bool {
	return tm == nil || tm.polyCount == 0
}

func (tm *TiledNavMesh) isTiled() bool { return true }

func (tm *TiledNavMesh) tileVersion(coord NavTileCoord) uint64 { return tm.TileVersion(coord) }

func (tm *TiledNavMesh) hasTile(coord NavTileCoord) bool { return tm.HasTile(coord) }

func (tm *TiledNavMesh) validRef(ref NavPolyRef) bool {
	_, p := tm.resolveRef(ref)
	return p != nil
}

func (tm *TiledNavMesh) allowsRef(ref NavPolyRef, filter NavFilter) bool {
	_, p := tm.resolveRef(ref)
	return p != nil && filter.Allows(p.area, p.flags)
}

func (tm *TiledNavMesh) containsRef(ref NavPolyRef, p vec2) bool {
	_, poly := tm.resolveRef(ref)
	return poly != nil && polyContains(poly, p)
}

func (tm *TiledNavMesh) closestPointOnRef(ref NavPolyRef, p vec2) vec2 {
	_, poly := tm.resolveRef(ref)
	if poly == nil {
		return p
	}
	return closestPointInPoly(poly, p)
}

func (tm *TiledNavMesh) findPolyRef(p vec2, filter NavFilter) (NavPolyRef, bool) {
	if tm == nil {
		return NavPolyRef{}, false
	}
	return tm.FindPolygonWithFilter(toPoint(p), filter)
}

func (tm *TiledNavMesh) nearestPolyRef(p vec2, filter NavFilter) (NavPolyRef, vec2, bool) {
	if tm == nil {
		return NavPolyRef{}, vec2{}, false
	}
	ref, clamped, ok := tm.NearestPolygonWithFilter(toPoint(p), filter)
	if !ok {
		return NavPolyRef{}, vec2{}, false
	}
	return ref, toVec2(clamped), true
}

func (tm *TiledNavMesh) nearestPointRef(p, extent vec2, filter NavFilter) (NavPolyRef, vec2, bool) {
	if tm == nil {
		return NavPolyRef{}, vec2{}, false
	}
	clamped, ref, ok := tm.NearestPointWithFilter(toPoint(p), toPoint(extent), filter)
	if !ok {
		return NavPolyRef{}, vec2{}, false
	}
	return ref, toVec2(clamped), true
}

func (tm *TiledNavMesh) makeAgentPortal(from NavPolyRef, tp tiledPortal2D) (navAgentPortal, bool) {
	if tp.toSlot < 0 || int(tp.toSlot) >= len(tm.slots) {
		return navAgentPortal{}, false
	}
	dst := tm.slots[tp.toSlot]
	if dst == nil || tp.toPoly < 0 || int(tp.toPoly) >= len(dst.polys) {
		return navAgentPortal{}, false
	}
	ap := navAgentPortal{
		from:    from,
		to:      NavPolyRef{Tile: dst.coord, Poly: tp.toPoly, Salt: dst.salt},
		left:    tp.left,
		right:   tp.right,
		endPos:  tp.endPos,
		flags:   tp.flags,
		linkID:  tp.linkID,
		offMesh: tp.offMesh,
	}
	if tp.offMesh {
		ap.radius, ap.area, _, ap.userData = tm.offMeshMeta(tp)
	}
	return ap, true
}

func (tm *TiledNavMesh) forEachNeighborPortal(ref NavPolyRef, fn func(navAgentPortal) bool) {
	slot, poly := tm.resolveRef(ref)
	if poly == nil {
		return
	}
	for _, pid := range poly.outPortals {
		if ap, ok := tm.makeAgentPortal(ref, slot.portals[pid]); ok {
			if !fn(ap) {
				return
			}
		}
	}
}

func (tm *TiledNavMesh) portalBetween(from, to NavPolyRef) (navAgentPortal, bool) {
	slot, poly := tm.resolveRef(from)
	if poly == nil {
		return navAgentPortal{}, false
	}
	for _, pid := range poly.outPortals {
		tp := slot.portals[pid]
		if tp.offMesh {
			continue
		}
		if ap, ok := tm.makeAgentPortal(from, tp); ok && ap.to == to {
			return ap, true
		}
	}
	return navAgentPortal{}, false
}

func (tm *TiledNavMesh) raycastSurface(start, target vec2, filter NavFilter) (vec2, bool) {
	if tm == nil {
		return start, true
	}
	hit, blocked := tm.RaycastWithFilter(toPoint(start), toPoint(target), filter)
	return toVec2(hit.Point), blocked
}

func (tm *TiledNavMesh) findCorridorRefs(start, goal vec2, filter NavFilter, allowPartial bool) ([]NavPolyRef, []navAgentPortal, vec2, bool, bool) {
	if tm == nil {
		return nil, nil, vec2{}, false, false
	}
	res, chain, endPt := tm.findPathRaw(toPoint(start), toPoint(goal), filter, PathOptions{AllowPartial: allowPartial}, false)
	if !res.Found || len(res.Corridor) == 0 {
		return nil, nil, vec2{}, false, false
	}
	portals := make([]navAgentPortal, len(chain))
	for i, tp := range chain {
		ap, ok := tm.makeAgentPortal(res.Corridor[i], tp)
		if !ok {
			return nil, nil, vec2{}, false, false
		}
		portals[i] = ap
	}
	return res.Corridor, portals, endPt, res.Partial, true
}

func (tm *TiledNavMesh) finalizeAgentCorridor(start, end vec2, corridor []NavPolyRef, portals []navAgentPortal, filter NavFilter) []core.Point {
	hasOffMesh := false
	for _, p := range portals {
		if p.offMesh {
			hasOffMesh = true
			break
		}
	}
	if !hasOffMesh {
		tight, _ := tm.tightenTiledPath2D(stringPullAgent2D(start, end, portals), corridor, filter)
		return tight
	}
	var pts []core.Point
	segStart := start
	segBegin := 0
	for i, p := range portals {
		if !p.offMesh {
			continue
		}
		segPts, _ := tm.tightenTiledPath2D(stringPullAgent2D(segStart, p.left, portals[segBegin:i]), corridor[segBegin:i+1], filter)
		for _, pt := range segPts {
			if len(pts) == 0 || !vequal(toVec2(pts[len(pts)-1]), toVec2(pt)) {
				pts = append(pts, pt)
			}
		}
		linkStartPt := toPoint(p.left)
		if len(pts) == 0 || !vequal(toVec2(pts[len(pts)-1]), p.left) {
			pts = append(pts, linkStartPt)
		} else {
			pts[len(pts)-1] = linkStartPt
		}
		pts = append(pts, toPoint(p.endPos))
		segStart = p.endPos
		segBegin = i + 1
	}
	tailPts, _ := tm.tightenTiledPath2D(stringPullAgent2D(segStart, end, portals[segBegin:]), corridor[segBegin:], filter)
	for _, pt := range tailPts {
		if len(pts) == 0 || !vequal(toVec2(pts[len(pts)-1]), toVec2(pt)) {
			pts = append(pts, pt)
		}
	}
	return pts
}

func (tm *TiledNavMesh) watchCorridor(tiles []NavTileCoord, fn func(NavTileChange)) NavPathWatchID {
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

// --- Shared zero-allocation 2D funnel helpers over []navAgentPortal ---

// nextAgentFunnelCorner returns the first visible funnel corner from pos along portals toward goal
// without allocating. isGoal is true when the returned corner is goal with straight line of sight.
// offMeshIdx is the index into portals if the returned corner is an off-mesh link entry, or -1.
func nextAgentFunnelCorner(pos, goal vec2, portals []navAgentPortal) (corner vec2, isGoal bool, offMeshIdx int) {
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

	total := segLen + 2
	const cornerEpsSq = 1e-6 // 1e-3 world units
	portalApex := pos
	portalLeft := pos
	portalRight := pos
	apexIndex := 0
	leftIndex := 0
	rightIndex := 0

	for i := 1; i < total; i++ {
		var left, right vec2
		if i <= segLen {
			left = portals[i-1].left
			right = portals[i-1].right
		} else {
			left = endPt
			right = endPt
		}

		if triArea2(portalApex, portalRight, right) >= 0 {
			if vequal(portalApex, portalRight) || vequal(portalApex, portalLeft) || triArea2(portalApex, portalLeft, right) < 0 {
				portalRight = right
				rightIndex = i
			} else {
				if distSq(pos, portalLeft) > cornerEpsSq {
					return portalLeft, false, -1
				}
				portalApex = portalLeft
				apexIndex = leftIndex
				portalLeft = portalApex
				portalRight = portalApex
				leftIndex = apexIndex
				rightIndex = apexIndex
				i = apexIndex
				continue
			}
		}

		if triArea2(portalApex, portalLeft, left) <= 0 {
			if vequal(portalApex, portalLeft) || vequal(portalApex, portalRight) || triArea2(portalApex, portalRight, left) > 0 {
				portalLeft = left
				leftIndex = i
			} else {
				if distSq(pos, portalRight) > cornerEpsSq {
					return portalRight, false, -1
				}
				portalApex = portalRight
				apexIndex = rightIndex
				portalLeft = portalApex
				portalRight = portalApex
				leftIndex = apexIndex
				rightIndex = apexIndex
				i = apexIndex
				continue
			}
		}
	}

	return endPt, endIsGoal, endOffMesh
}

func stringPullAgent2D(start, goal vec2, chain []navAgentPortal) []core.Point {
	if len(chain) == 0 {
		if vequal(start, goal) {
			return []core.Point{toPoint(start)}
		}
		return []core.Point{toPoint(start), toPoint(goal)}
	}
	total := len(chain) + 2
	pts := []vec2{start}
	portalApex := start
	portalLeft := start
	portalRight := start
	apexIndex := 0
	leftIndex := 0
	rightIndex := 0

	for i := 1; i < total; i++ {
		var left, right vec2
		if i <= len(chain) {
			left = chain[i-1].left
			right = chain[i-1].right
		} else {
			left = goal
			right = goal
		}

		if triArea2(portalApex, portalRight, right) >= 0 {
			if vequal(portalApex, portalRight) || vequal(portalApex, portalLeft) || triArea2(portalApex, portalLeft, right) < 0 {
				portalRight = right
				rightIndex = i
			} else {
				if !vequal(pts[len(pts)-1], portalLeft) {
					pts = append(pts, portalLeft)
				}
				portalApex = portalLeft
				apexIndex = leftIndex
				portalLeft = portalApex
				portalRight = portalApex
				leftIndex = apexIndex
				rightIndex = apexIndex
				i = apexIndex
				continue
			}
		}

		if triArea2(portalApex, portalLeft, left) <= 0 {
			if vequal(portalApex, portalLeft) || vequal(portalApex, portalRight) || triArea2(portalApex, portalRight, left) > 0 {
				portalLeft = left
				leftIndex = i
			} else {
				if !vequal(pts[len(pts)-1], portalRight) {
					pts = append(pts, portalRight)
				}
				portalApex = portalRight
				apexIndex = rightIndex
				portalLeft = portalApex
				portalRight = portalApex
				leftIndex = apexIndex
				rightIndex = apexIndex
				i = apexIndex
				continue
			}
		}
	}

	if !vequal(pts[len(pts)-1], goal) {
		pts = append(pts, goal)
	}
	pts = simplifyCollinear(pts)
	out := make([]core.Point, len(pts))
	for i, v := range pts {
		out[i] = toPoint(v)
	}
	return out
}

func finalizeAgentPortals2D(start, end vec2, portals []navAgentPortal) []core.Point {
	hasOffMesh := false
	for _, p := range portals {
		if p.offMesh {
			hasOffMesh = true
			break
		}
	}
	if !hasOffMesh {
		return stringPullAgent2D(start, end, portals)
	}
	var out []core.Point
	segStart := start
	segBegin := 0
	for i, p := range portals {
		if !p.offMesh {
			continue
		}
		seg := stringPullAgent2D(segStart, p.left, portals[segBegin:i])
		for _, pt := range seg {
			if len(out) == 0 || !vequal(toVec2(out[len(out)-1]), toVec2(pt)) {
				out = append(out, pt)
			}
		}
		linkStartPt := toPoint(p.left)
		if len(out) == 0 || !vequal(toVec2(out[len(out)-1]), p.left) {
			out = append(out, linkStartPt)
		} else {
			out[len(out)-1] = linkStartPt
		}
		out = append(out, toPoint(p.endPos))
		segStart = p.endPos
		segBegin = i + 1
	}
	tail := stringPullAgent2D(segStart, end, portals[segBegin:])
	for _, pt := range tail {
		if len(out) == 0 || !vequal(toVec2(out[len(out)-1]), toVec2(pt)) {
			out = append(out, pt)
		}
	}
	return out
}
