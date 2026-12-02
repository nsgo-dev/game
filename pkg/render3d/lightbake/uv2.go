package lightbake

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

// ChartRect is the packed integer pixel rectangle of one UV2 chart in an atlas or object UV2 grid.
type ChartRect struct {
	X, Y, W, H int
}

// UV2Chart describes one planar-projected, non-overlapping chart produced by [UnwrapMesh].
type UV2Chart struct {
	// Triangles holds the 0-based triangle indices belonging to this chart.
	Triangles []int
	// Rect is the packed pixel rectangle inside the object's unwrapped UV2 grid (Width x Height).
	Rect ChartRect
	// Normal is the area-weighted average world-space normal of the chart.
	Normal math3d.Vec3
}

// UnwrapResult holds the generated UV2 coordinates and packed chart layout for one mesh.
type UnwrapResult struct {
	// UV2 holds the normalized [0, 1] UV2 coordinates. When PerCorner is false, len(UV2) == len(mesh.Positions);
	// when PerCorner is true (chart seams split shared indexed vertices), len(UV2) == triCount*3.
	UV2 []math3d.Vec2
	// PerCorner reports whether UV2 is stored per triangle corner rather than per original mesh vertex.
	PerCorner bool
	// Charts lists every non-overlapping chart with its packed pixel rectangle.
	Charts []UV2Chart
	// Width and Height are the pixel dimensions of the object's packed UV2 grid.
	Width, Height int
}

const (
	// chartNormalCosThreshold groups adjacent faces within 45 degrees of the chart's seed normal.
	chartNormalCosThreshold = 0.70710678
	// minChartTexels guarantees every non-degenerate chart receives at least a 2x2 texel block.
	minChartTexels = 2
)

type posQuantKey struct {
	x, y, z int64
}

func quantizePos(p math3d.Vec3) posQuantKey {
	const scale = 1e4
	return posQuantKey{
		x: int64(math.Round(float64(p.X) * scale)),
		y: int64(math.Round(float64(p.Y) * scale)),
		z: int64(math.Round(float64(p.Z) * scale)),
	}
}

type edgeQuantKey struct {
	a, b posQuantKey
}

func makeEdgeKey(a, b posQuantKey) edgeQuantKey {
	if lessPosKey(b, a) {
		a, b = b, a
	}
	return edgeQuantKey{a: a, b: b}
}

func lessPosKey(a, b posQuantKey) bool {
	if a.x != b.x {
		return a.x < b.x
	}
	if a.y != b.y {
		return a.y < b.y
	}
	return a.z < b.z
}

type uvTri2D struct {
	a, b, c    math3d.Vec2
	minX, minY float32
	maxX, maxY float32
}

func makeUVTri2D(a, b, c math3d.Vec2) uvTri2D {
	return uvTri2D{
		a:    a,
		b:    b,
		c:    c,
		minX: min(a.X, min(b.X, c.X)),
		minY: min(a.Y, min(b.Y, c.Y)),
		maxX: max(a.X, max(b.X, c.X)),
		maxY: max(a.Y, max(b.Y, c.Y)),
	}
}

// signedArea2D returns twice the signed area of triangle (a, b, c).
func signedArea2D(a, b, c math3d.Vec2) float32 {
	return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)
}

// trianglesOverlap2D tests whether two strictly-interior 2D triangles overlap using the Separating Axis Theorem.
// Shared edges and shared vertices do NOT count as overlap (strict interior intersection only).
func trianglesOverlap2D(t1, t2 uvTri2D) bool {
	const eps float32 = 1e-5
	if t1.maxX <= t2.minX+eps || t2.maxX <= t1.minX+eps || t1.maxY <= t2.minY+eps || t2.maxY <= t1.minY+eps {
		return false
	}
	p1 := [3]math3d.Vec2{t1.a, t1.b, t1.c}
	p2 := [3]math3d.Vec2{t2.a, t2.b, t2.c}
	separated := func(polyA, polyB [3]math3d.Vec2) bool {
		for i := range 3 {
			e := polyA[(i+1)%3].Sub(polyA[i])
			axis := math3d.Vec2{X: -e.Y, Y: e.X}
			alen := float32(math.Hypot(float64(axis.X), float64(axis.Y)))
			if alen < 1e-8 {
				continue
			}
			axis = math3d.Vec2{X: axis.X / alen, Y: axis.Y / alen}
			minA, maxA := float32(math.Inf(1)), float32(math.Inf(-1))
			minB, maxB := float32(math.Inf(1)), float32(math.Inf(-1))
			for k := range 3 {
				da := polyA[k].X*axis.X + polyA[k].Y*axis.Y
				if da < minA {
					minA = da
				}
				if da > maxA {
					maxA = da
				}
				db := polyB[k].X*axis.X + polyB[k].Y*axis.Y
				if db < minB {
					minB = db
				}
				if db > maxB {
					maxB = db
				}
			}
			if maxA <= minB+eps || maxB <= minA+eps {
				return true
			}
		}
		return false
	}
	return !separated(p1, p2) && !separated(p2, p1)
}

// orthonormalBasis builds a deterministic right-handed orthonormal tangent frame (T, B) perpendicular to unit normal n.
func orthonormalBasis(n math3d.Vec3) (t, b math3d.Vec3) {
	if nl := n.Len(); nl > 1e-8 {
		n = n.Scale(1 / nl)
	} else {
		n = math3d.Vec3{Y: 1}
	}
	var up math3d.Vec3
	if math.Abs(float64(n.Y)) < 0.9 {
		up = math3d.Vec3{Y: 1}
	} else {
		up = math3d.Vec3{X: 1}
	}
	t = up.Cross(n)
	if tl := t.Len(); tl > 1e-8 {
		t = t.Scale(1 / tl)
	} else {
		t = math3d.Vec3{X: 1}
	}
	b = n.Cross(t)
	return t, b
}

// UnwrapMesh segments m into non-overlapping planar-projected UV2 charts (in world scale using world)
// and packs them deterministically with at least padding empty texels between every pair of charts
// and around the grid borders, fitting within maxSize x maxSize texels.
func UnwrapMesh(m render3d.Mesh, world math3d.Mat4, texelsPerUnit float32, padding int, maxSize int) (UnwrapResult, error) {
	if err := m.Validate(); err != nil {
		return UnwrapResult{}, fmt.Errorf("lightbake: unwrap invalid mesh: %w", err)
	}
	if !isFinite32(texelsPerUnit) {
		return UnwrapResult{}, fmt.Errorf("lightbake: unwrap texelsPerUnit %v must be finite", texelsPerUnit)
	}
	if texelsPerUnit <= 0 {
		texelsPerUnit = 8
	}
	if padding < 0 {
		padding = 0
	}
	if maxSize < 8 {
		maxSize = 512
	}
	if maxSize > 16384 {
		maxSize = 16384
	}
	if world == (math3d.Mat4{}) {
		world = math3d.Mat4Identity()
	}

	triCount := len(m.Positions) / 3
	if len(m.Indices) > 0 {
		triCount = len(m.Indices) / 3
	}
	triIdx := func(t, k int) uint32 {
		if len(m.Indices) > 0 {
			return m.Indices[t*3+k]
		}
		return uint32(t*3 + k)
	}

	// Transform vertex positions to world space so texel density matches true world surface area.
	worldPos := make([]math3d.Vec3, len(m.Positions))
	quantPos := make([]posQuantKey, len(m.Positions))
	for i, p := range m.Positions {
		wp := world.TransformPoint(p)
		if !isFinite32(wp.X) || !isFinite32(wp.Y) || !isFinite32(wp.Z) {
			return UnwrapResult{}, fmt.Errorf("lightbake: unwrap vertex %d transformed to non-finite world position %v", i, wp)
		}
		worldPos[i] = wp
		quantPos[i] = quantizePos(wp)
	}

	faceNormals := make([]math3d.Vec3, triCount)
	faceAreas := make([]float32, triCount)
	edgeMap := make(map[edgeQuantKey][]int, triCount*3)
	for t := range triCount {
		i0, i1, i2 := triIdx(t, 0), triIdx(t, 1), triIdx(t, 2)
		p0, p1, p2 := worldPos[i0], worldPos[i1], worldPos[i2]
		cross := p1.Sub(p0).Cross(p2.Sub(p0))
		area2 := cross.Len()
		faceAreas[t] = 0.5 * area2
		if area2 > 1e-10 {
			faceNormals[t] = cross.Scale(1 / area2)
		} else {
			faceNormals[t] = math3d.Vec3{Y: 1}
		}
		q0, q1, q2 := quantPos[i0], quantPos[i1], quantPos[i2]
		e0 := makeEdgeKey(q0, q1)
		e1 := makeEdgeKey(q1, q2)
		e2 := makeEdgeKey(q2, q0)
		edgeMap[e0] = append(edgeMap[e0], t)
		edgeMap[e1] = append(edgeMap[e1], t)
		edgeMap[e2] = append(edgeMap[e2], t)
	}

	// Build deterministic adjacency list per triangle.
	adj := make([][]int, triCount)
	for t := range triCount {
		i0, i1, i2 := triIdx(t, 0), triIdx(t, 1), triIdx(t, 2)
		q0, q1, q2 := quantPos[i0], quantPos[i1], quantPos[i2]
		edges := [3]edgeQuantKey{makeEdgeKey(q0, q1), makeEdgeKey(q1, q2), makeEdgeKey(q2, q0)}
		var nbrs []int
		for _, ek := range edges {
			for _, other := range edgeMap[ek] {
				if other != t && !slices.Contains(nbrs, other) {
					nbrs = append(nbrs, other)
				}
			}
		}
		slices.Sort(nbrs)
		adj[t] = nbrs
	}

	type rawChart struct {
		tris   []int
		normal math3d.Vec3
		tAxis  math3d.Vec3
		bAxis  math3d.Vec3
		minU   float32
		minV   float32
		maxU   float32
		maxV   float32
	}

	visited := make([]bool, triCount)
	var rawCharts []rawChart
	queue := make([]int, 0, 64)

	for seed := range triCount {
		if visited[seed] {
			continue
		}
		seedN := faceNormals[seed]
		tAxis, bAxis := orthonormalBasis(seedN)
		projTri := func(t int) (uvTri2D, float32) {
			p0 := worldPos[triIdx(t, 0)]
			p1 := worldPos[triIdx(t, 1)]
			p2 := worldPos[triIdx(t, 2)]
			a := math3d.Vec2{X: p0.Dot(tAxis), Y: p0.Dot(bAxis)}
			b := math3d.Vec2{X: p1.Dot(tAxis), Y: p1.Dot(bAxis)}
			c := math3d.Vec2{X: p2.Dot(tAxis), Y: p2.Dot(bAxis)}
			return makeUVTri2D(a, b, c), signedArea2D(a, b, c)
		}

		visited[seed] = true
		seedUV, seedArea2D := projTri(seed)
		if seedArea2D < 0 {
			// Flip B axis so seed triangle has positive 2D winding.
			bAxis = bAxis.Scale(-1)
			seedUV, _ = projTri(seed)
		}
		placedUVs := []uvTri2D{seedUV}
		chartTris := []int{seed}
		nSum := seedN.Scale(max(faceAreas[seed], 1e-6))

		queue = append(queue[:0], seed)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, nb := range adj[cur] {
				if visited[nb] {
					continue
				}
				if faceNormals[nb].Dot(seedN) < chartNormalCosThreshold {
					continue
				}
				uvTri, area2 := projTri(nb)
				if area2 <= 1e-7 {
					continue
				}
				overlaps := false
				for _, prev := range placedUVs {
					if trianglesOverlap2D(uvTri, prev) {
						overlaps = true
						break
					}
				}
				if overlaps {
					continue
				}
				visited[nb] = true
				chartTris = append(chartTris, nb)
				placedUVs = append(placedUVs, uvTri)
				nSum = nSum.Add(faceNormals[nb].Scale(max(faceAreas[nb], 1e-6)))
				queue = append(queue, nb)
			}
		}

		minU, minV := float32(math.Inf(1)), float32(math.Inf(1))
		maxU, maxV := float32(math.Inf(-1)), float32(math.Inf(-1))
		for _, ut := range placedUVs {
			minU = min(minU, ut.minX)
			minV = min(minV, ut.minY)
			maxU = max(maxU, ut.maxX)
			maxV = max(maxV, ut.maxY)
		}
		avgN := nSum
		if nl := avgN.Len(); nl > 1e-8 {
			avgN = avgN.Scale(1 / nl)
		} else {
			avgN = seedN
		}
		rawCharts = append(rawCharts, rawChart{
			tris:   chartTris,
			normal: avgN,
			tAxis:  tAxis,
			bAxis:  bAxis,
			minU:   minU,
			minV:   minV,
			maxU:   maxU,
			maxV:   maxV,
		})
	}

	// Compute desired pixel rectangles for each chart and pack into the smallest fitting grid <= maxSize.
	chartWWorld := make([]float32, len(rawCharts))
	chartHWorld := make([]float32, len(rawCharts))
	for i, c := range rawCharts {
		chartWWorld[i] = max(c.maxU-c.minU, 1e-4)
		chartHWorld[i] = max(c.maxV-c.minV, 1e-4)
	}

	packAtScale := func(scale float32, limit int) ([]ChartRect, int, int, bool) {
		items := make([]packItem, len(rawCharts))
		for i := range rawCharts {
			pw := max(minChartTexels, int(math.Ceil(float64(chartWWorld[i]*texelsPerUnit*scale))))
			ph := max(minChartTexels, int(math.Ceil(float64(chartHWorld[i]*texelsPerUnit*scale))))
			if pw > limit-2*padding || ph > limit-2*padding {
				return nil, 0, 0, false
			}
			items[i] = packItem{id: i, w: pw, h: ph}
		}
		return packRectsSkyline(items, padding, limit)
	}

	rects, gridW, gridH, ok := packAtScale(1.0, maxSize)
	if !ok {
		// Binary search the largest uniform scale in (0, 1) that fits within maxSize with full padding.
		lo, hi := float32(0.0), float32(1.0)
		var bestRects []ChartRect
		bestW, bestH := maxSize, maxSize
		for range 18 {
			mid := 0.5 * (lo + hi)
			if r, gw, gh, fits := packAtScale(mid, maxSize); fits {
				bestRects, bestW, bestH = r, gw, gh
				lo = mid
			} else {
				hi = mid
			}
		}
		if bestRects == nil {
			// Last resort: clamp every chart to minChartTexels and grow grid if needed to preserve padding.
			items := make([]packItem, len(rawCharts))
			for i := range rawCharts {
				items[i] = packItem{id: i, w: minChartTexels, h: minChartTexels}
			}
			needLim := maxSize
			const maxFallbackGrid = 16384
			for {
				if r, gw, gh, fits := packRectsSkyline(items, padding, needLim); fits {
					bestRects, bestW, bestH = r, gw, gh
					break
				}
				if needLim >= maxFallbackGrid {
					return UnwrapResult{}, fmt.Errorf("lightbake: unwrap could not pack %d charts with padding %d within %dx%d", len(rawCharts), padding, maxFallbackGrid, maxFallbackGrid)
				}
				needLim = min(needLim*2, maxFallbackGrid)
			}
		}
		rects, gridW, gridH = bestRects, bestW, bestH
	}

	// Project each triangle corner into normalized [0, 1] UV2 space inside its chart's packed pixel rect.
	cornerUV2 := make([]math3d.Vec2, triCount*3)
	outCharts := make([]UV2Chart, len(rawCharts))
	invW := 1.0 / float32(gridW)
	invH := 1.0 / float32(gridH)

	for ci, c := range rawCharts {
		rc := rects[ci]
		outCharts[ci] = UV2Chart{
			Triangles: c.tris,
			Rect:      rc,
			Normal:    c.normal,
		}
		spanU := max(c.maxU-c.minU, 1e-6)
		spanV := max(c.maxV-c.minV, 1e-6)
		// Map chart interior to [rc.X + 0.5, rc.X + rc.W - 0.5] when rc.W >= 2 so bilinear samples stay inside the chart.
		insetX := float32(0.5)
		insetY := float32(0.5)
		usableW := float32(rc.W) - 1.0
		usableH := float32(rc.H) - 1.0
		if usableW <= 0 {
			insetX = 0
			usableW = float32(rc.W)
		}
		if usableH <= 0 {
			insetY = 0
			usableH = float32(rc.H)
		}
		for _, t := range c.tris {
			for k := range 3 {
				vi := triIdx(t, k)
				wp := worldPos[vi]
				lu := (wp.Dot(c.tAxis) - c.minU) / spanU
				lv := (wp.Dot(c.bAxis) - c.minV) / spanV
				px := float32(rc.X) + insetX + lu*usableW
				py := float32(rc.Y) + insetY + lv*usableH
				cornerUV2[t*3+k] = math3d.Vec2{X: px * invW, Y: py * invH}
			}
		}
	}

	// Determine whether original indexed vertices have unique UV2s (no seam splits required).
	if len(m.Indices) == 0 {
		return UnwrapResult{
			UV2:       cornerUV2,
			PerCorner: false,
			Charts:    outCharts,
			Width:     gridW,
			Height:    gridH,
		}, nil
	}
	perVert := make([]math3d.Vec2, len(m.Positions))
	seenVert := make([]bool, len(m.Positions))
	needsSplit := false
	for ci, vi := range m.Indices {
		uv := cornerUV2[ci]
		if !seenVert[vi] {
			perVert[vi] = uv
			seenVert[vi] = true
			continue
		}
		dx := math.Abs(float64(perVert[vi].X - uv.X))
		dy := math.Abs(float64(perVert[vi].Y - uv.Y))
		if dx > 1e-5 || dy > 1e-5 {
			needsSplit = true
			break
		}
	}
	if !needsSplit {
		return UnwrapResult{
			UV2:       perVert,
			PerCorner: false,
			Charts:    outCharts,
			Width:     gridW,
			Height:    gridH,
		}, nil
	}
	return UnwrapResult{
		UV2:       cornerUV2,
		PerCorner: true,
		Charts:    outCharts,
		Width:     gridW,
		Height:    gridH,
	}, nil
}

type packItem struct {
	id int
	w  int
	h  int
}

// packRectsSkyline deterministically packs items into an atlas up to maxSize x maxSize with at least
// padding empty texels between every pair of rects and around all four atlas edges.
func packRectsSkyline(items []packItem, padding, maxSize int) ([]ChartRect, int, int, bool) {
	if len(items) == 0 {
		return nil, max(8, padding*2+2), max(8, padding*2+2), true
	}
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b packItem) int {
		if c := cmp.Compare(max(b.h, b.w), max(a.h, a.w)); c != 0 {
			return c
		}
		if c := cmp.Compare(b.w*b.h, a.w*a.h); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	})

	// Estimate minimal square side length from total padded area and try growing powers of 2 / multiples up to maxSize.
	totalArea := 0
	maxDim := 0
	for _, it := range sorted {
		totalArea += (it.w + padding) * (it.h + padding)
		maxDim = max(maxDim, max(it.w+2*padding, it.h+2*padding))
	}
	if maxDim > maxSize {
		return nil, 0, 0, false
	}
	side := max(maxDim, int(math.Ceil(math.Sqrt(float64(totalArea))))+padding)
	// Round up to a neat multiple of 8, capped at maxSize.
	side = min(maxSize, ((side+7)/8)*8)

	for {
		if rects, usedW, usedH, ok := trySkyline(sorted, len(items), padding, side, side); ok {
			return rects, usedW, usedH, true
		}
		if side >= maxSize {
			return nil, 0, 0, false
		}
		next := side + max(side/4, 16)
		if next > maxSize {
			next = maxSize
		}
		side = next
	}
}

type skylineNode struct {
	x, y, w int
}

// trySkyline packs sorted items into a bin of width x height reserving at least padding empty texels
// around the outer border and between any two rects.
func trySkyline(sorted []packItem, n, padding, binW, binH int) ([]ChartRect, int, int, bool) {
	// Usable inner region is [padding, binW-padding) x [padding, binH-padding).
	// Each item reserves (w + padding) x (h + padding) inside [padding, binW) x [padding, binH),
	// so every rect [x, x+w) x [y, y+h) has >= padding empty texels to its right/bottom AND to every neighbor.
	innerW := binW - padding
	innerH := binH - padding
	if innerW <= 0 || innerH <= 0 {
		return nil, 0, 0, false
	}
	sky := []skylineNode{{x: padding, y: padding, w: innerW - padding}}
	if sky[0].w <= 0 {
		return nil, 0, 0, false
	}
	rects := make([]ChartRect, n)
	maxUsedX := padding
	maxUsedY := padding

	for _, it := range sorted {
		rw := it.w + padding
		rh := it.h + padding
		bestY := math.MaxInt
		bestX := math.MaxInt
		bestIdx := -1
		for i := range sky {
			if sky[i].x+it.w > binW-padding {
				continue
			}
			// Find max y across skyline segments spanning [sky[i].x, sky[i].x + rw).
			spanEnd := min(binW, sky[i].x+rw)
			y := sky[i].y
			curX := sky[i].x
			valid := true
			for j := i; j < len(sky) && curX < spanEnd; j++ {
				if sky[j].y > y {
					y = sky[j].y
				}
				curX = sky[j].x + sky[j].w
			}
			if curX < sky[i].x+it.w {
				valid = false
			}
			if !valid || y+it.h > binH-padding {
				continue
			}
			if y < bestY || (y == bestY && sky[i].x < bestX) {
				bestY = y
				bestX = sky[i].x
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			return nil, 0, 0, false
		}
		rects[it.id] = ChartRect{X: bestX, Y: bestY, W: it.w, H: it.h}
		maxUsedX = max(maxUsedX, bestX+it.w+padding)
		maxUsedY = max(maxUsedY, bestY+it.h+padding)

		// Update skyline for [bestX, min(binW, bestX+rw)) to height bestY+rh.
		newEnd := min(binW, bestX+rw)
		newNode := skylineNode{x: bestX, y: bestY + rh, w: newEnd - bestX}
		// Insert newNode at bestIdx and trim/remove overlapped nodes.
		sky = slices.Insert(sky, bestIdx, newNode)
		for i := bestIdx + 1; i < len(sky); {
			prevEnd := sky[i-1].x + sky[i-1].w
			if sky[i].x < prevEnd {
				shrink := prevEnd - sky[i].x
				sky[i].x += shrink
				sky[i].w -= shrink
				if sky[i].w <= 0 {
					sky = slices.Delete(sky, i, i+1)
					continue
				}
				break
			}
			break
		}
		// Merge adjacent skyline nodes with equal height.
		for i := 0; i+1 < len(sky); {
			if sky[i].y == sky[i+1].y {
				sky[i].w += sky[i+1].w
				sky = slices.Delete(sky, i+1, i+2)
			} else {
				i++
			}
		}
	}
	return rects, max(maxUsedX, 8), max(maxUsedY, 8), true
}

// ObjectAtlasPlacement records where one object's UV2 block landed inside a shared lightmap atlas.
type ObjectAtlasPlacement struct {
	AtlasIndex int
	Rect       ChartRect
	Scale      [2]float32
	Offset     [2]float32
}

// packObjectsIntoAtlases packs multiple object UV2 grids into one or more atlasSize x atlasSize atlases,
// returning each object's atlas index, pixel rect, and normalized (Scale, Offset) transform.
func packObjectsIntoAtlases(sizes [][2]int, atlasSize, padding int) ([]ObjectAtlasPlacement, int) {
	if len(sizes) == 0 {
		return nil, 0
	}
	maxInner := max(minChartTexels, atlasSize-2*padding)
	items := make([]packItem, len(sizes))
	for i, sz := range sizes {
		w, h := max(minChartTexels, sz[0]), max(minChartTexels, sz[1])
		if w > maxInner || h > maxInner {
			s := min(float64(maxInner)/float64(w), float64(maxInner)/float64(h))
			w = max(minChartTexels, int(math.Floor(float64(w)*s)))
			h = max(minChartTexels, int(math.Floor(float64(h)*s)))
		}
		items[i] = packItem{id: i, w: w, h: h}
	}
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b packItem) int {
		if c := cmp.Compare(max(b.h, b.w), max(a.h, a.w)); c != 0 {
			return c
		}
		if c := cmp.Compare(b.w*b.h, a.w*a.h); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	})

	placements := make([]ObjectAtlasPlacement, len(sizes))
	remaining := sorted
	atlasIdx := 0
	invAtlas := 1.0 / float32(atlasSize)

	for len(remaining) > 0 {
		// Greedily pack as many remaining items as fit into atlasIdx.
		var placed []packItem
		var nextRem []packItem
		var bestRects []ChartRect
		for _, it := range remaining {
			cand := append(slices.Clone(placed), it)
			// Re-index ids locally for trySkyline.
			localItems := make([]packItem, len(cand))
			for k, c := range cand {
				localItems[k] = packItem{id: k, w: c.w, h: c.h}
			}
			if r, _, _, ok := trySkyline(localItems, len(localItems), padding, atlasSize, atlasSize); ok {
				placed = cand
				bestRects = r
			} else {
				nextRem = append(nextRem, it)
			}
		}
		if len(placed) == 0 {
			// Should never happen because items are clamped to maxInner, but guard against infinite loop.
			it := remaining[0]
			rc := ChartRect{X: padding, Y: padding, W: min(it.w, maxInner), H: min(it.h, maxInner)}
			placements[it.id] = ObjectAtlasPlacement{
				AtlasIndex: atlasIdx,
				Rect:       rc,
				Scale:      [2]float32{float32(rc.W) * invAtlas, float32(rc.H) * invAtlas},
				Offset:     [2]float32{float32(rc.X) * invAtlas, float32(rc.Y) * invAtlas},
			}
			remaining = remaining[1:]
			atlasIdx++
			continue
		}
		for k, it := range placed {
			rc := bestRects[k]
			placements[it.id] = ObjectAtlasPlacement{
				AtlasIndex: atlasIdx,
				Rect:       rc,
				Scale:      [2]float32{float32(rc.W) * invAtlas, float32(rc.H) * invAtlas},
				Offset:     [2]float32{float32(rc.X) * invAtlas, float32(rc.Y) * invAtlas},
			}
		}
		remaining = nextRem
		atlasIdx++
	}
	return placements, atlasIdx
}
