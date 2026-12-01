package physics3d

import (
	"runtime"
	"sync"
)

type manifoldSpan3D struct {
	start, end int
}

type islandSpan3D struct {
	spanStart, spanEnd   int
	jointStart, jointEnd int
}

// parallelSolverScratch3D holds reusable buffers for partitioning active 3D
// contacts and joints into independent islands and solving them concurrently
// with bit-identical results to single-worker execution.
type parallelSolverScratch3D struct {
	spans        []manifoldSpan3D
	spanRoots    []int
	jointRoots   []int
	rootToIsland []int
	spanCounts   []int
	jointCounts  []int
	spanPool     []manifoldSpan3D
	jointPool    []int
	islands      []islandSpan3D
	wg           *sync.WaitGroup
	contacts     []solverContact
	iters        int
	dtSec        float32
}

// solveManifoldGroupVelocity solves one contiguous manifold group
// contacts[start:end] for velocity iteration iter, matching the sequential
// solver's exact operation order.
func solveManifoldGroupVelocity(contacts []solverContact, start, end, iter int) {
	count := end - start
	if count >= 2 && count <= maxManifoldPoints && solveManifoldBlockNormal(contacts[start:end]) {
		if iter%2 == 0 {
			for i := start; i < end; i++ {
				solveSingleFriction(&contacts[i])
			}
		} else {
			for i := end - 1; i >= start; i-- {
				solveSingleFriction(&contacts[i])
			}
		}
	} else if iter%2 == 0 {
		for i := start; i < end; i++ {
			solveSingleNormal(&contacts[i])
		}
		for i := start; i < end; i++ {
			solveSingleFriction(&contacts[i])
		}
	} else {
		for i := end - 1; i >= start; i-- {
			solveSingleNormal(&contacts[i])
		}
		for i := end - 1; i >= start; i-- {
			solveSingleFriction(&contacts[i])
		}
	}
}

func solveSingleNormal(c *solverContact) {
	invA, invIA := activeInvMass(c.a), activeInvInertia(c.a)
	var invB, invIB float32
	if c.b != nil {
		invB, invIB = activeInvMass(c.b), activeInvInertia(c.b)
	}
	_, hasTA := activeWorldInvInertia(c.a)
	_, hasTB := activeWorldInvInertia(c.b)
	if invA+invB+invIA+invIB == 0 && !hasTA && !hasTB {
		return
	}
	var kn float32
	if hasTA || hasTB {
		kn = contactEffectiveMassBodies(c.a, c.rA, c.b, c.rB, c.normal)
	} else {
		kn = contactEffectiveMass(invA, invIA, c.rA, invB, invIB, c.rB, c.normal)
	}
	if kn <= 0 {
		return
	}
	rv := pointVel(c.a, c.rA).Sub(pointVel(c.b, c.rB))
	vn := rv.Dot(c.normal)
	dj := -(vn - c.bias) / kn
	newJ := c.normalImpulse + dj
	if newJ < 0 {
		newJ = 0
	}
	appliedJ := newJ - c.normalImpulse
	c.normalImpulse = newJ
	if appliedJ != 0 {
		impN := c.normal.Scale(appliedJ)
		applyContactImpulse(c.a, c.rA, impN)
		applyContactImpulse(c.b, c.rB, impN.Neg())
	}
}

func solveSingleFriction(c *solverContact) {
	if c.friction <= 0 || c.normalImpulse <= 0 {
		return
	}
	invA, invIA := activeInvMass(c.a), activeInvInertia(c.a)
	var invB, invIB float32
	if c.b != nil {
		invB, invIB = activeInvMass(c.b), activeInvInertia(c.b)
	}
	_, hasTA := activeWorldInvInertia(c.a)
	_, hasTB := activeWorldInvInertia(c.b)
	if invA+invB+invIA+invIB == 0 && !hasTA && !hasTB {
		return
	}
	rv := pointVel(c.a, c.rA).Sub(pointVel(c.b, c.rB))
	vt := rv.Sub(c.normal.Scale(rv.Dot(c.normal)))
	vtLen := vt.Len()
	if vtLen <= 1e-9 {
		return
	}
	tdir := vt.Scale(1 / vtLen)
	var kt float32
	if hasTA || hasTB {
		kt = contactEffectiveMassBodies(c.a, c.rA, c.b, c.rB, tdir)
	} else {
		kt = contactEffectiveMass(invA, invIA, c.rA, invB, invIB, c.rB, tdir)
	}
	if kt <= 0 {
		return
	}
	newT := c.tangentImpulse.Add(tdir.Scale(-vtLen / kt))
	newT = newT.Sub(c.normal.Scale(newT.Dot(c.normal)))
	maxF := c.friction * c.normalImpulse
	if tLen := newT.Len(); tLen > maxF && tLen > 0 {
		newT = newT.Scale(maxF / tLen)
	}
	appliedT := newT.Sub(c.tangentImpulse)
	c.tangentImpulse = newT
	applyContactImpulse(c.a, c.rA, appliedT)
	applyContactImpulse(c.b, c.rB, appliedT.Neg())
}

// solveManifoldGroupPosition applies one non-linear Gauss-Seidel positional
// and angular correction step to contacts[start:end].
func solveManifoldGroupPosition(contacts []solverContact, start, end int) {
	first := &contacts[start]
	invA := activeInvMass(first.a)
	invTA := activeWorldInvInertiaMatrix(first.a)
	invB := float32(0)
	var invTB SymMat3
	if first.b != nil {
		invB = activeInvMass(first.b)
		invTB = activeWorldInvInertiaMatrix(first.b)
	}
	if invA+invB == 0 && invTA.IsZero() && invTB.IsZero() {
		return
	}

	if first.hasPlane {
		var activeN [maxManifoldPoints]Vec3
		var activeRA, activeRB [maxManifoldPoints]Vec3
		var activeRHS [maxManifoldPoints]float64
		active := 0
		comA := first.a.WorldCenterOfMass()
		var comB Vec3
		if first.b != nil {
			comB = first.b.WorldCenterOfMass()
		}
		for i := start; i < end && active < maxManifoldPoints; i++ {
			c := &contacts[i]
			if !c.hasPlane {
				continue
			}
			n, depth, pt := c.currentPlane()
			if depth <= positionSlop {
				continue
			}
			activeN[active] = n
			activeRA[active] = pt.Sub(comA)
			if c.b != nil {
				activeRB[active] = pt.Sub(comB)
			}
			activeRHS[active] = float64(min(float32((depth-positionSlop)*manifoldPositionPercent), maxPositionCorrection))
			active++
		}
		if active > 0 {
			var lam [maxManifoldPoints]float64
			solved := false
			if active == 1 {
				k := float64(invA) + float64(invB) + float64(invTA.QuadForm(activeRA[0].Cross(activeN[0]))) + float64(invTB.QuadForm(activeRB[0].Cross(activeN[0])))
				if k > 1e-12 {
					lam[0] = activeRHS[0] / k
					solved = true
				}
			} else {
				solved = solveBlockLCP(active, invA, invTA, invB, invTB, activeN[:active], activeRA[:active], activeRB[:active], activeRHS[:active], nil, lam[:active])
			}
			var linA, angA, linB, angB Vec3
			if solved {
				for k := range active {
					imp := activeN[k].Scale(float32(lam[k]))
					linA = linA.Add(imp.Scale(invA))
					if !invTA.IsZero() {
						angA = angA.Add(invTA.MulVec(activeRA[k].Cross(imp)))
					}
					if first.b != nil {
						linB = linB.Sub(imp.Scale(invB))
						if !invTB.IsZero() {
							angB = angB.Sub(invTB.MulVec(activeRB[k].Cross(imp)))
						}
					}
				}
			} else {
				scale := 1 / float32(active)
				for k := range active {
					effK := float32(float32(invA+invB)+invTA.QuadForm(activeRA[k].Cross(activeN[k]))) + invTB.QuadForm(activeRB[k].Cross(activeN[k]))
					if effK <= 1e-12 {
						continue
					}
					imp := activeN[k].Scale(float32(activeRHS[k]) * scale / effK)
					linA = linA.Add(imp.Scale(invA))
					if !invTA.IsZero() {
						angA = angA.Add(invTA.MulVec(activeRA[k].Cross(imp)))
					}
					if first.b != nil {
						linB = linB.Sub(imp.Scale(invB))
						if !invTB.IsZero() {
							angB = angB.Sub(invTB.MulVec(activeRB[k].Cross(imp)))
						}
					}
				}
			}
			if invA > 0 || !invTA.IsZero() {
				applyBodyPositionCorrection(first.a, linA, angA)
			}
			if first.b != nil && (invB > 0 || !invTB.IsZero()) {
				applyBodyPositionCorrection(first.b, linB, angB)
			}
		}
		return
	}

	invSum := invA + invB
	if invSum > 0 {
		cur := first.current()
		if cur.Hit && cur.Depth > positionSlop {
			corr := (cur.Depth - positionSlop) * positionPercent / invSum
			if invA > 0 {
				first.a.Pos = first.a.Pos.Add(cur.Normal.Scale(corr * invA))
			}
			if invB > 0 {
				first.b.Pos = first.b.Pos.Sub(cur.Normal.Scale(corr * invB))
			}
		}
	}
}

func (w *World) dynamicIslandBody(b *Body) bool {
	return w.inWorld(b) && b.awakeDynamic()
}

func (w *World) buildSolverIslands3D(contacts []solverContact) int {
	if w.Workers <= 1 || runtime.GOARCH == "wasm" || (len(contacts) == 0 && len(w.joints) == 0) {
		return 0
	}
	w.stampBodies()
	parent := w.resetIslandParent()
	ps := &w.parallel

	spans := ps.spans[:0]
	for start := 0; start < len(contacts); {
		end := manifoldGroupEnd(contacts, start)
		spans = append(spans, manifoldSpan3D{start: start, end: end})
		c := &contacts[start]
		if w.dynamicIslandBody(c.a) && w.dynamicIslandBody(c.b) {
			ra := islandFindRoot(parent, c.a.islandIdx)
			rb := islandFindRoot(parent, c.b.islandIdx)
			if ra < rb {
				parent[rb] = ra
			} else if rb < ra {
				parent[ra] = rb
			}
		}
		start = end
	}
	ps.spans = spans

	for _, j := range w.joints {
		if j == nil {
			continue
		}
		a, b := j.Bodies()
		if w.dynamicIslandBody(a) && w.dynamicIslandBody(b) {
			ra := islandFindRoot(parent, a.islandIdx)
			rb := islandFindRoot(parent, b.islandIdx)
			if ra < rb {
				parent[rb] = ra
			} else if rb < ra {
				parent[ra] = rb
			}
		}
	}

	nBodies := len(w.bodies)
	rootToIsl := ps.rootToIsland
	if cap(rootToIsl) < nBodies {
		rootToIsl = make([]int, nBodies)
	} else {
		rootToIsl = rootToIsl[:nBodies]
	}
	for i := range rootToIsl {
		rootToIsl[i] = -1
	}

	spanRoots := ps.spanRoots
	if cap(spanRoots) < len(spans) {
		spanRoots = make([]int, len(spans))
	} else {
		spanRoots = spanRoots[:len(spans)]
	}
	numIslands := 0
	for si, sp := range spans {
		c := &contacts[sp.start]
		r := -1
		if w.dynamicIslandBody(c.a) {
			r = islandFindRoot(parent, c.a.islandIdx)
		} else if w.dynamicIslandBody(c.b) {
			r = islandFindRoot(parent, c.b.islandIdx)
		}
		if r >= 0 {
			if rootToIsl[r] < 0 {
				rootToIsl[r] = numIslands
				numIslands++
			}
			spanRoots[si] = rootToIsl[r]
		} else {
			spanRoots[si] = -1
		}
	}

	jointRoots := ps.jointRoots
	if cap(jointRoots) < len(w.joints) {
		jointRoots = make([]int, len(w.joints))
	} else {
		jointRoots = jointRoots[:len(w.joints)]
	}
	for ji, j := range w.joints {
		if j == nil {
			jointRoots[ji] = -1
			continue
		}
		a, b := j.Bodies()
		r := -1
		if w.dynamicIslandBody(a) {
			r = islandFindRoot(parent, a.islandIdx)
		} else if w.dynamicIslandBody(b) {
			r = islandFindRoot(parent, b.islandIdx)
		}
		if r >= 0 {
			if rootToIsl[r] < 0 {
				rootToIsl[r] = numIslands
				numIslands++
			}
			jointRoots[ji] = rootToIsl[r]
		} else {
			jointRoots[ji] = -1
		}
	}

	ps.rootToIsland = rootToIsl
	ps.spanRoots = spanRoots
	ps.jointRoots = jointRoots
	if numIslands <= 1 {
		return numIslands
	}

	spanCounts := ps.spanCounts
	if cap(spanCounts) < numIslands {
		spanCounts = make([]int, numIslands)
	} else {
		spanCounts = spanCounts[:numIslands]
		clear(spanCounts)
	}
	jointCounts := ps.jointCounts
	if cap(jointCounts) < numIslands {
		jointCounts = make([]int, numIslands)
	} else {
		jointCounts = jointCounts[:numIslands]
		clear(jointCounts)
	}

	totalSpans := 0
	for _, isl := range spanRoots {
		if isl >= 0 {
			spanCounts[isl]++
			totalSpans++
		}
	}
	totalJoints := 0
	for _, isl := range jointRoots {
		if isl >= 0 {
			jointCounts[isl]++
			totalJoints++
		}
	}

	if cap(ps.islands) < numIslands {
		ps.islands = make([]islandSpan3D, numIslands)
	} else {
		ps.islands = ps.islands[:numIslands]
	}
	sOff, jOff := 0, 0
	for k := range numIslands {
		ps.islands[k] = islandSpan3D{
			spanStart:  sOff,
			spanEnd:    sOff,
			jointStart: jOff,
			jointEnd:   jOff,
		}
		sOff += spanCounts[k]
		jOff += jointCounts[k]
	}

	if cap(ps.spanPool) < totalSpans {
		ps.spanPool = make([]manifoldSpan3D, totalSpans)
	} else {
		ps.spanPool = ps.spanPool[:totalSpans]
	}
	if cap(ps.jointPool) < totalJoints {
		ps.jointPool = make([]int, totalJoints)
	} else {
		ps.jointPool = ps.jointPool[:totalJoints]
	}

	for si, isl := range spanRoots {
		if isl < 0 {
			continue
		}
		is := &ps.islands[isl]
		ps.spanPool[is.spanEnd] = spans[si]
		is.spanEnd++
	}
	for ji, isl := range jointRoots {
		if isl < 0 {
			continue
		}
		is := &ps.islands[isl]
		ps.jointPool[is.jointEnd] = ji
		is.jointEnd++
	}

	ps.spanCounts = spanCounts
	ps.jointCounts = jointCounts
	return numIslands
}

func (w *World) runVelocityIslandRange(lo, hi int, done bool) {
	if done {
		defer w.parallel.wg.Done()
	}
	ps := &w.parallel
	contacts := ps.contacts
	iters := ps.iters
	dtSec := ps.dtSec
	for k := lo; k < hi; k++ {
		isl := &ps.islands[k]
		spans := ps.spanPool[isl.spanStart:isl.spanEnd]
		joints := ps.jointPool[isl.jointStart:isl.jointEnd]
		for iter := range iters {
			for _, sp := range spans {
				solveManifoldGroupVelocity(contacts, sp.start, sp.end, iter)
			}
			for _, ji := range joints {
				w.joints[ji].SolveVelocity(dtSec)
			}
		}
	}
}

func (w *World) runPositionIslandRange(lo, hi int, done bool) {
	if done {
		defer w.parallel.wg.Done()
	}
	ps := &w.parallel
	contacts := ps.contacts
	iters := ps.iters
	dtSec := ps.dtSec
	for k := lo; k < hi; k++ {
		isl := &ps.islands[k]
		spans := ps.spanPool[isl.spanStart:isl.spanEnd]
		joints := ps.jointPool[isl.jointStart:isl.jointEnd]
		for range iters {
			for _, sp := range spans {
				solveManifoldGroupPosition(contacts, sp.start, sp.end)
			}
			for _, ji := range joints {
				w.joints[ji].SolvePosition(dtSec)
			}
		}
	}
}

func (w *World) dispatchIslands3D(numIslands int, velocity bool) {
	ps := &w.parallel
	if ps.wg == nil {
		ps.wg = new(sync.WaitGroup)
	}
	maxWorkers := max(64, runtime.GOMAXPROCS(0)*2)
	numWorkers := min(w.Workers, min(numIslands, maxWorkers))
	// Partition islands into contiguous balanced ranges so adjacent bodies in
	// memory stay on the same worker and avoid cross-core cache-line sharing.
	totalWeight := 0
	for k := range numIslands {
		is := &ps.islands[k]
		totalWeight += max(1, (is.spanEnd-is.spanStart)+(is.jointEnd-is.jointStart))
	}
	start := 0
	for wid := range numWorkers {
		end := numIslands
		if wid < numWorkers-1 {
			remWorkers := numWorkers - wid
			target := max(1, totalWeight/remWorkers)
			acc := 0
			end = start
			for end < numIslands-(remWorkers-1) && acc < target {
				is := &ps.islands[end]
				acc += max(1, (is.spanEnd-is.spanStart)+(is.jointEnd-is.jointStart))
				end++
			}
			totalWeight -= acc
		}
		lo, hi := start, end
		start = end
		if wid == numWorkers-1 {
			if velocity {
				w.runVelocityIslandRange(lo, hi, false)
			} else {
				w.runPositionIslandRange(lo, hi, false)
			}
		} else {
			ps.wg.Add(1)
			if velocity {
				go w.runVelocityIslandRange(lo, hi, true)
			} else {
				go w.runPositionIslandRange(lo, hi, true)
			}
		}
	}
	ps.wg.Wait()
}

func (w *World) solveVelocityParallel(numIslands int, contacts []solverContact, iters int, dtSec float32) {
	w.parallel.contacts = contacts
	w.parallel.iters = iters
	w.parallel.dtSec = dtSec
	w.dispatchIslands3D(numIslands, true)
	w.parallel.contacts = nil
}

func (w *World) solvePositionParallel(numIslands int, contacts []solverContact, iters int, dtSec float32) {
	w.parallel.contacts = contacts
	w.parallel.iters = iters
	w.parallel.dtSec = dtSec
	w.dispatchIslands3D(numIslands, false)
	w.parallel.contacts = nil
}
