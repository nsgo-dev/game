package tween

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// DefaultBezierBakeInterval is the default target arc-length spacing (in points)
// between lookup-table samples when baking a BezierPath.
const DefaultBezierBakeInterval float32 = 5

const (
	minBezierBakeInterval    = 1e-3
	minBezierSubPerSeg       = 16
	maxBezierSubPerSeg       = 256
	maxBezierPathPoints      = 65536
	maxBezierTotalLUTSamples = 131072
	maxBezierEvenPoints      = 65536
)

// BezierPoint is one anchor point on a BezierPath with relative cubic control handles.
// In controls the curve approaching Pos from the previous anchor; Out controls the curve
// leaving Pos toward the next anchor. Both In and Out are offsets relative to Pos.
type BezierPoint struct {
	Pos core.Point
	In  core.Point
	Out core.Point
}

type bezierPathSeg struct {
	p0, p1, p2, p3 vec2
	minX, minY     float64
	maxX, maxY     float64
	startDist      float64
	length         float64
	lutStart       int
	lutCount       int
}

func (s *bezierPathSeg) eval(u float64) vec2 {
	if u <= 0 {
		return s.p0
	}
	if u >= 1 {
		return s.p3
	}
	om := 1 - u
	om2 := om * om
	u2 := u * u
	return vec2{
		x: om2*om*s.p0.x + 3*om2*u*s.p1.x + 3*om*u2*s.p2.x + u2*u*s.p3.x,
		y: om2*om*s.p0.y + 3*om2*u*s.p1.y + 3*om*u2*s.p2.y + u2*u*s.p3.y,
	}
}

func (s *bezierPathSeg) deriv(u float64) vec2 {
	om := 1 - u
	return vec2{
		x: 3*om*om*(s.p1.x-s.p0.x) + 6*om*u*(s.p2.x-s.p1.x) + 3*u*u*(s.p3.x-s.p2.x),
		y: 3*om*om*(s.p1.y-s.p0.y) + 6*om*u*(s.p2.y-s.p1.y) + 3*u*u*(s.p3.y-s.p2.y),
	}
}

func (s *bezierPathSeg) secondDeriv(u float64) vec2 {
	om := 1 - u
	return vec2{
		x: 6*om*(s.p2.x-2*s.p1.x+s.p0.x) + 6*u*(s.p3.x-2*s.p2.x+s.p1.x),
		y: 6*om*(s.p2.y-2*s.p1.y+s.p0.y) + 6*u*(s.p3.y-2*s.p2.y+s.p1.y),
	}
}

func (s *bezierPathSeg) speed(u float64) float64 {
	return s.deriv(u).len()
}

func (s *bezierPathSeg) arcIntegral(a, b float64) float64 {
	if b <= a {
		return 0
	}
	mid := 0.5 * (a + b)
	half := 0.5 * (b - a)
	var sum float64
	for i := range gl5Nodes {
		sum += gl5Weights[i] * s.speed(mid+half*gl5Nodes[i])
	}
	return half * sum
}

func (s *bezierPathSeg) tangent(u float64) (vec2, bool) {
	if v, ok := s.deriv(u).unit(); ok {
		return v, true
	}
	if u <= 0 {
		if v, ok := s.p2.sub(s.p0).unit(); ok {
			return v, true
		}
		if v, ok := s.p3.sub(s.p0).unit(); ok {
			return v, true
		}
	}
	if u >= 1 {
		if v, ok := s.p3.sub(s.p1).unit(); ok {
			return v, true
		}
		if v, ok := s.p3.sub(s.p0).unit(); ok {
			return v, true
		}
	}
	const eps = 1e-4
	if u+eps <= 1 {
		if v, ok := s.deriv(u + eps).unit(); ok {
			return v, true
		}
	}
	if u-eps >= 0 {
		if v, ok := s.deriv(u - eps).unit(); ok {
			return v, true
		}
	}
	if v, ok := s.p3.sub(s.p0).unit(); ok {
		return v, true
	}
	return vec2{}, false
}

func (s *bezierPathSeg) aabbDist2(q vec2) float64 {
	var dx, dy float64
	if q.x < s.minX {
		dx = s.minX - q.x
	} else if q.x > s.maxX {
		dx = q.x - s.maxX
	}
	if q.y < s.minY {
		dy = s.minY - q.y
	} else if q.y > s.maxY {
		dy = q.y - s.maxY
	}
	return dx*dx + dy*dy
}

func (v vec2) len2() float64 {
	return v.x*v.x + v.y*v.y
}

func sanitizeCoord(v core.Points) core.Points {
	f := float64(v)
	if math.IsNaN(f) || math.IsInf(f, 0) || f == 0 {
		return 0
	}
	return v
}

func sanitizePoint(p core.Point) core.Point {
	return core.Point{X: sanitizeCoord(p.X), Y: sanitizeCoord(p.Y)}
}

func sanitizeBezierPoint(bp BezierPoint) BezierPoint {
	return BezierPoint{
		Pos: sanitizePoint(bp.Pos),
		In:  sanitizePoint(bp.In),
		Out: sanitizePoint(bp.Out),
	}
}

func sanitizeFloat32(v float32) float32 {
	f := float64(v)
	if math.IsNaN(f) || math.IsInf(f, 0) || f == 0 {
		return 0
	}
	return v
}

// BezierPath is an immutable multi-segment cubic Bézier curve whose anchor points carry
// relative In and Out control handles. It implements Curve with baked arc-length
// parameterization across all segments, closest-point and closest-distance queries,
// and even-spacing tessellation.
type BezierPath struct {
	points       []BezierPoint
	segments     []bezierPathSeg
	lutCum       []float64
	total        float64
	bakeInterval float32
	closed       bool
}

// NewBezierPath builds a multi-segment cubic Bézier path through points using
// DefaultBezierBakeInterval. When closed is true and len(points) >= 2, an explicit
// closing cubic segment connects the last point back to the first using points[last].Out
// and points[0].In. Non-finite coordinates are sanitized to 0 and inputs above the
// safety cap are truncated.
func NewBezierPath(points []BezierPoint, closed bool) *BezierPath {
	return NewBezierPathWithInterval(points, closed, DefaultBezierBakeInterval)
}

// NewBezierPathWithInterval builds a BezierPath with a custom arc-length LUT bake interval
// in points. Non-positive or non-finite intervals fall back to DefaultBezierBakeInterval.
func NewBezierPathWithInterval(points []BezierPoint, closed bool, bakeInterval float32) *BezierPath {
	bi := float64(bakeInterval)
	if math.IsNaN(bi) || math.IsInf(bi, 0) || bi <= 0 {
		bi = float64(DefaultBezierBakeInterval)
	}
	if bi < minBezierBakeInterval {
		bi = minBezierBakeInterval
	}

	n := len(points)
	if n > maxBezierPathPoints {
		n = maxBezierPathPoints
	}

	p := &BezierPath{
		bakeInterval: float32(bi),
		closed:       closed,
	}
	if n == 0 {
		return p
	}

	pts := make([]BezierPoint, n)
	for i := range n {
		pts[i] = sanitizeBezierPoint(points[i])
	}
	p.points = pts

	if n < 2 {
		return p
	}

	nSeg := n - 1
	if closed {
		nSeg = n
	}

	segs := make([]bezierPathSeg, nSeg)
	totalEntries := 0
	for i := range nSeg {
		j := i + 1
		if j == n {
			j = 0
		}
		a := pts[i]
		b := pts[j]
		p0 := vec2FromPoint(a.Pos)
		p1 := p0.add(vec2FromPoint(a.Out))
		p3 := vec2FromPoint(b.Pos)
		p2 := p3.add(vec2FromPoint(b.In))

		minX := min(min(p0.x, p1.x), min(p2.x, p3.x))
		maxX := max(max(p0.x, p1.x), max(p2.x, p3.x))
		minY := min(min(p0.y, p1.y), min(p2.y, p3.y))
		maxY := max(max(p0.y, p1.y), max(p2.y, p3.y))

		polyLen := p1.sub(p0).len() + p2.sub(p1).len() + p3.sub(p2).len()
		lutCount := 1
		if polyLen > 1e-12 {
			est := math.Ceil(polyLen / bi)
			if est < minBezierSubPerSeg {
				lutCount = minBezierSubPerSeg
			} else if est > maxBezierSubPerSeg {
				lutCount = maxBezierSubPerSeg
			} else {
				lutCount = int(est)
			}
		}

		segs[i] = bezierPathSeg{
			p0:       p0,
			p1:       p1,
			p2:       p2,
			p3:       p3,
			minX:     minX,
			minY:     minY,
			maxX:     maxX,
			maxY:     maxY,
			lutCount: lutCount,
		}
		totalEntries += lutCount + 1
	}

	if totalEntries > maxBezierTotalLUTSamples {
		// Scale per-segment LUT resolution proportionally so total memory stays strictly bounded.
		availIntervals := max(nSeg, maxBezierTotalLUTSamples-nSeg)
		curIntervals := totalEntries - nSeg
		totalEntries = 0
		for i := range segs {
			scaled := (segs[i].lutCount * availIntervals) / curIntervals
			if scaled < 1 {
				scaled = 1
			}
			segs[i].lutCount = scaled
			totalEntries += scaled + 1
		}
	}

	lutCum := make([]float64, totalEntries)
	offset := 0
	var running float64
	for i := range segs {
		s := &segs[i]
		s.startDist = running
		s.lutStart = offset
		invN := 1.0 / float64(s.lutCount)
		for k := range s.lutCount {
			a := float64(k) * invN
			b := float64(k+1) * invN
			lutCum[offset+k+1] = lutCum[offset+k] + s.arcIntegral(a, b)
		}
		s.length = lutCum[offset+s.lutCount]
		running += s.length
		offset += s.lutCount + 1
	}

	p.segments = segs
	p.lutCum = lutCum
	p.total = running
	return p
}

// Points returns a copy of the path's sanitized control points.
func (p *BezierPath) Points() []BezierPoint {
	if p == nil || len(p.points) == 0 {
		return nil
	}
	out := make([]BezierPoint, len(p.points))
	copy(out, p.points)
	return out
}

// PointCount returns the number of anchor points in the path without allocating.
func (p *BezierPath) PointCount() int {
	if p == nil {
		return 0
	}
	return len(p.points)
}

// BakeInterval returns the bake interval (in points) used to construct the path's arc-length LUT.
func (p *BezierPath) BakeInterval() float32 {
	if p == nil {
		return 0
	}
	return p.bakeInterval
}

// Closed reports whether the path forms a closed loop.
func (p *BezierPath) Closed() bool {
	if p == nil {
		return false
	}
	return p.closed
}

// Length returns the total baked arc length of the path across all segments.
func (p *BezierPath) Length() float32 {
	if p == nil {
		return 0
	}
	return float32(p.total)
}

func (p *BezierPath) locateParam(t float64) (seg int, u float64) {
	m := len(p.segments)
	if m == 0 || t <= 0 {
		return 0, 0
	}
	if t >= 1 {
		return m - 1, 1
	}
	scaled := t * float64(m)
	seg = int(scaled)
	if seg >= m {
		return m - 1, 1
	}
	return seg, scaled - float64(seg)
}

func (p *BezierPath) locateDistance(dist float64) (seg int, u float64) {
	m := len(p.segments)
	if m == 0 || p.total <= 0 {
		return 0, 0
	}
	if math.IsNaN(dist) || dist <= 0 {
		for i := range m {
			if p.segments[i].length > 0 {
				return i, 0
			}
		}
		return 0, 0
	}
	if dist >= p.total {
		for i := m - 1; i >= 0; i-- {
			if p.segments[i].length > 0 {
				return i, 1
			}
		}
		return m - 1, 1
	}

	lo, hi := 0, m
	for lo+1 < hi {
		mid := int(uint(lo+hi) >> 1)
		if p.segments[mid].startDist <= dist {
			lo = mid
		} else {
			hi = mid
		}
	}
	if p.segments[lo].length <= 0 {
		for off := 1; off < m; off++ {
			if lo+off < m && p.segments[lo+off].length > 0 {
				return lo + off, 0
			}
			if lo-off >= 0 && p.segments[lo-off].length > 0 {
				return lo - off, 1
			}
		}
		return lo, 0
	}

	s := &p.segments[lo]
	localDist := dist - s.startDist
	if localDist <= 0 {
		return lo, 0
	}
	if localDist >= s.length {
		return lo, 1
	}

	lut := p.lutCum[s.lutStart : s.lutStart+s.lutCount+1]
	bLo, bHi := 0, s.lutCount
	for bLo+1 < bHi {
		mid := int(uint(bLo+bHi) >> 1)
		if lut[mid] <= localDist {
			bLo = mid
		} else {
			bHi = mid
		}
	}

	invN := 1.0 / float64(s.lutCount)
	uLo := float64(bLo) * invN
	uHi := float64(bLo+1) * invN
	bucketLen := lut[bLo+1] - lut[bLo]
	if bucketLen <= 0 {
		return lo, uLo
	}
	target := localDist - lut[bLo]
	u = uLo + (target/bucketLen)*(uHi-uLo)

	a, b := uLo, uHi
	tol := 1e-9 * s.length
	for range 6 {
		arc := s.arcIntegral(uLo, u)
		err := arc - target
		if math.Abs(err) <= tol {
			break
		}
		if err < 0 {
			a = u
		} else {
			b = u
		}
		if b-a <= 1e-12 {
			u = 0.5 * (a + b)
			break
		}
		sp := s.speed(u)
		next := u
		if sp > 1e-12 {
			next = u - err/sp
		}
		if sp <= 1e-12 || next <= a || next >= b {
			u = 0.5 * (a + b)
		} else {
			u = next
		}
	}
	return lo, u
}

func (p *BezierPath) distanceAtSegU(seg int, u float64) float64 {
	if len(p.segments) == 0 || seg < 0 || seg >= len(p.segments) {
		return 0
	}
	s := &p.segments[seg]
	if u <= 0 || s.length <= 0 {
		return s.startDist
	}
	if u >= 1 {
		return s.startDist + s.length
	}
	scaled := u * float64(s.lutCount)
	bucket := int(scaled)
	if bucket >= s.lutCount {
		return s.startDist + s.length
	}
	uLo := float64(bucket) / float64(s.lutCount)
	dist := s.startDist + p.lutCum[s.lutStart+bucket] + s.arcIntegral(uLo, u)
	if dist < 0 {
		return 0
	}
	if dist > p.total {
		return p.total
	}
	return dist
}

func (p *BezierPath) tangentAtSegU(seg int, u float64) core.Point {
	m := len(p.segments)
	if m == 0 {
		return core.Point{}
	}
	if v, ok := p.segments[seg].tangent(u); ok {
		return v.point()
	}
	for off := 1; off < m; off++ {
		if seg+off < m {
			if v, ok := p.segments[seg+off].tangent(0); ok {
				return v.point()
			}
		}
		if seg-off >= 0 {
			if v, ok := p.segments[seg-off].tangent(1); ok {
				return v.point()
			}
		}
	}
	return core.Point{}
}

// Point evaluates the path at normalized parameter t in [0, 1] (clamped), distributed
// uniformly across segments.
func (p *BezierPath) Point(t float32) core.Point {
	if p == nil || len(p.points) == 0 {
		return core.Point{}
	}
	if len(p.segments) == 0 {
		return p.points[0].Pos
	}
	u := clamp01f32(t)
	if u <= 0 {
		return p.points[0].Pos
	}
	if u >= 1 {
		if p.closed {
			return p.points[0].Pos
		}
		return p.points[len(p.points)-1].Pos
	}
	seg, localU := p.locateParam(u)
	return p.segments[seg].eval(localU).point()
}

// Tangent returns the unit-length tangent vector at normalized parameter t in [0, 1],
// or the zero point if the path is degenerate (zero length).
func (p *BezierPath) Tangent(t float32) core.Point {
	if p == nil || len(p.segments) == 0 {
		return core.Point{}
	}
	seg, localU := p.locateParam(clamp01f32(t))
	return p.tangentAtSegU(seg, localU)
}

// Normal returns the unit-length right-hand normal (-ty, tx) perpendicular to Tangent(t)
// in 2D screen coordinates (X right, Y down), or the zero point if the path is degenerate.
func (p *BezierPath) Normal(t float32) core.Point {
	return rightNormal(p.Tangent(t))
}

// PointAtDistance returns the point at arc-length distance dist along the path
// (clamped to [0, Length()]).
func (p *BezierPath) PointAtDistance(dist float32) core.Point {
	if p == nil || len(p.points) == 0 {
		return core.Point{}
	}
	if len(p.segments) == 0 || p.total <= 0 {
		return p.points[0].Pos
	}
	d := float64(dist)
	if math.IsNaN(d) || d <= 0 {
		return p.points[0].Pos
	}
	if d >= p.total {
		if p.closed {
			return p.points[0].Pos
		}
		return p.points[len(p.points)-1].Pos
	}
	seg, u := p.locateDistance(d)
	return p.segments[seg].eval(u).point()
}

// TangentAtDistance returns the unit-length tangent vector at arc-length distance dist
// along the path (clamped to [0, Length()]).
func (p *BezierPath) TangentAtDistance(dist float32) core.Point {
	if p == nil || len(p.segments) == 0 || p.total <= 0 {
		return core.Point{}
	}
	seg, u := p.locateDistance(float64(dist))
	return p.tangentAtSegU(seg, u)
}

// NormalAtDistance returns the unit-length right-hand normal (-ty, tx) perpendicular to
// TangentAtDistance(dist), or the zero point if the path is degenerate.
func (p *BezierPath) NormalAtDistance(dist float32) core.Point {
	return rightNormal(p.TangentAtDistance(dist))
}

func rightNormal(tan core.Point) core.Point {
	if tan.X == 0 && tan.Y == 0 {
		return core.Point{}
	}
	nx := -tan.Y
	if nx == 0 {
		nx = 0
	}
	ny := tan.X
	if ny == 0 {
		ny = 0
	}
	return core.Point{X: nx, Y: ny}
}

func refineClosestOnSegment(s *bezierPathSeg, q vec2, a, b, startU float64) (float64, vec2, float64) {
	u := startU
	bestU := u
	bestPt := s.eval(u)
	bestD2 := bestPt.sub(q).len2()

	converged := false
	for range 8 {
		pt := s.eval(u)
		diff := pt.sub(q)
		d2 := diff.len2()
		if d2 == 0 {
			return u, pt, 0
		}
		if d2 < bestD2 {
			bestU, bestPt, bestD2 = u, pt, d2
		}
		b1 := s.deriv(u)
		b2 := s.secondDeriv(u)
		f := diff.x*b1.x + diff.y*b1.y
		fp := b1.x*b1.x + b1.y*b1.y + diff.x*b2.x + diff.y*b2.y
		if fp <= 1e-12 {
			break
		}
		step := f / fp
		if math.Abs(step) <= 1e-12 {
			converged = true
			break
		}
		next := u - step
		if next < a {
			next = a
		} else if next > b {
			next = b
		}
		nextPt := s.eval(next)
		nextD2 := nextPt.sub(q).len2()
		if nextD2 < bestD2 {
			bestU, bestPt, bestD2 = next, nextPt, nextD2
		} else if math.Abs(next-u) <= 1e-12 {
			converged = true
			break
		} else {
			break
		}
		if math.Abs(next-u) <= 1e-12 {
			converged = true
			break
		}
		u = next
	}

	if !converged {
		// Golden-section search guarantees convergence on cusps, inflection points, and boundaries.
		const invPhi = 0.6180339887498949
		const invPhi2 = 0.3819660112501051
		lo, hi := a, b
		h := hi - lo
		c := lo + invPhi2*h
		d := lo + invPhi*h
		fc := s.eval(c).sub(q).len2()
		fd := s.eval(d).sub(q).len2()
		for range 32 {
			if h <= 1e-12 {
				break
			}
			if fc <= fd {
				hi = d
				d = c
				fd = fc
				h = invPhi * h
				c = lo + invPhi2*h
				fc = s.eval(c).sub(q).len2()
			} else {
				lo = c
				c = d
				fc = fd
				h = invPhi * h
				d = lo + invPhi*h
				fd = s.eval(d).sub(q).len2()
			}
		}
		mid := 0.5 * (lo + hi)
		midPt := s.eval(mid)
		midD2 := midPt.sub(q).len2()
		if midD2 < bestD2 {
			bestU, bestPt, bestD2 = mid, midPt, midD2
		}
	}

	return bestU, bestPt, bestD2
}

func closestOnSegment(s *bezierPathSeg, q vec2) (float64, vec2, float64) {
	if s.length <= 0 {
		return 0, s.p0, s.p0.sub(q).len2()
	}

	const coarseSteps = 24
	const invSteps = 1.0 / float64(coarseSteps)
	var d2s [coarseSteps + 1]float64
	for k := 0; k <= coarseSteps; k++ {
		d2s[k] = s.eval(float64(k) * invSteps).sub(q).len2()
	}

	bestU := 0.0
	bestPt := s.p0
	bestD2 := d2s[0]
	if d2s[coarseSteps] < bestD2 {
		bestU = 1.0
		bestPt = s.p3
		bestD2 = d2s[coarseSteps]
	}

	for k := 0; k <= coarseSteps; k++ {
		var isMin bool
		var a, b float64
		switch k {
		case 0:
			isMin = d2s[0] <= d2s[1]
			a, b = 0, invSteps
		case coarseSteps:
			isMin = d2s[coarseSteps] <= d2s[coarseSteps-1]
			a, b = float64(coarseSteps-1)*invSteps, 1
		default:
			isMin = d2s[k] <= d2s[k-1] && d2s[k] <= d2s[k+1]
			a, b = float64(k-1)*invSteps, float64(k+1)*invSteps
		}
		if !isMin {
			continue
		}
		u, pt, d2 := refineClosestOnSegment(s, q, a, b, float64(k)*invSteps)
		if d2 < bestD2 {
			bestU, bestPt, bestD2 = u, pt, d2
		}
	}
	return bestU, bestPt, bestD2
}

func (p *BezierPath) closest(pt core.Point) (seg int, u float64, pos core.Point, ok bool) {
	if p == nil || len(p.points) == 0 {
		return 0, 0, core.Point{}, false
	}
	qx, qy := float64(pt.X), float64(pt.Y)
	if math.IsNaN(qx) || math.IsInf(qx, 0) || math.IsNaN(qy) || math.IsInf(qy, 0) {
		return 0, 0, p.points[0].Pos, false
	}
	if len(p.segments) == 0 || p.total <= 0 {
		return 0, 0, p.points[0].Pos, true
	}

	q := vec2{x: qx, y: qy}
	bestSeg := 0
	bestU := 0.0
	bestPt := p.segments[0].p0
	bestD2 := math.Inf(1)

	for i := range p.segments {
		s := &p.segments[i]
		if i > 0 && s.aabbDist2(q) >= bestD2 {
			continue
		}
		candU, candPt, candD2 := closestOnSegment(s, q)
		if candD2 < bestD2 {
			bestSeg, bestU, bestPt, bestD2 = i, candU, candPt, candD2
		}
	}
	return bestSeg, bestU, bestPt.point(), true
}

// ClosestDistance returns the arc-length distance (offset) in [0, Length()] of the
// point on the path closest to pt. Ties are broken deterministically in favor of the
// smaller arc-length distance. Returns 0 for empty, degenerate, or non-finite inputs.
func (p *BezierPath) ClosestDistance(pt core.Point) float32 {
	seg, u, _, ok := p.closest(pt)
	if !ok || len(p.segments) == 0 || p.total <= 0 {
		return 0
	}
	return float32(p.distanceAtSegU(seg, u))
}

// ClosestPoint returns the point on the path closest to pt. Ties are broken
// deterministically in favor of the smaller arc-length distance.
func (p *BezierPath) ClosestPoint(pt core.Point) core.Point {
	_, _, pos, _ := p.closest(pt)
	return pos
}

// EvenPoints tessellates the path into points spaced evenly by arc length, with
// adjacent arc-length gaps at most spacing. For an open path the returned slice
// starts at PointAtDistance(0) and ends at PointAtDistance(Length()). For a closed
// path the seam point is not duplicated at the end, so wrapping from the last point
// back to the first has the same arc-length gap.
//
// Returns nil when the path is empty or spacing is non-positive or non-finite.
func (p *BezierPath) EvenPoints(spacing float32) []core.Point {
	if p == nil || len(p.points) == 0 {
		return nil
	}
	step := float64(spacing)
	if math.IsNaN(step) || math.IsInf(step, 0) || step <= 0 {
		return nil
	}
	if p.total <= 0 {
		return []core.Point{p.points[0].Pos}
	}

	ratio := p.total / step
	var intervals int
	if ratio >= float64(maxBezierEvenPoints-1) {
		intervals = maxBezierEvenPoints - 1
	} else {
		intervals = int(math.Ceil(ratio - 1e-9))
		if intervals < 1 {
			intervals = 1
		}
	}

	if p.closed {
		out := make([]core.Point, intervals)
		ds := p.total / float64(intervals)
		out[0] = p.points[0].Pos
		for i := 1; i < intervals; i++ {
			seg, u := p.locateDistance(float64(i) * ds)
			out[i] = p.segments[seg].eval(u).point()
		}
		return out
	}

	out := make([]core.Point, intervals+1)
	ds := p.total / float64(intervals)
	out[0] = p.points[0].Pos
	for i := 1; i < intervals; i++ {
		seg, u := p.locateDistance(float64(i) * ds)
		out[i] = p.segments[seg].eval(u).point()
	}
	out[intervals] = p.points[len(p.points)-1].Pos
	return out
}
