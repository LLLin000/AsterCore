package mermaid

import "sort"

// graphNodeInput feeds the generic Sugiyama layered layout engine.
type graphNodeInput struct {
	ID           string
	Label        string
	Shape        NodeShape
	Width        float32
	Height       float32
	SubgraphIdx  int // -1 if top-level
	Fill         ColorRole
	Stroke       ColorRole
	TextRole     ColorRole
	CustomFill   string
	CustomStroke string
	CustomText   string
	Bold         bool
}

// graphEdgeInput feeds the generic Sugiyama layered layout engine.
type graphEdgeInput struct {
	From         int
	To           int
	Label        string
	Style        LineStyle
	ArrowStart   ArrowType
	ArrowEnd     ArrowType
	CustomStroke string
}

// graphSubgraphInput describes a hierarchical grouping container.
type graphSubgraphInput struct {
	ID        string
	Label     string
	ParentIdx int // -1 if root
	Depth     int
}

// graphLayoutConfig tunes spacing for flowchart / state / class / ER diagrams.
type graphLayoutConfig struct {
	Direction    Direction
	RankSep      float32 // distance between consecutive layers
	NodeSep      float32 // distance between sibling nodes in same layer
	SubgraphPad  float32 // inner padding inside subgraph boxes
	SubgraphHead float32 // top header height reserved for subgraph label
	Padding      float32 // outer canvas padding
	FontSize     float32
	Measure      TextMeasurer
}

// layoutSugiyama executes a full, high-speed Sugiyama layered graph layout:
//  1. Cycle removal (DFS back-edge reversal while preserving logical direction)
//  2. Topological longest-path layering + source-tightening
//  3. Dummy vertex insertion for multi-layer spanning edges
//  4. Crossing minimization (alternating barycenter sweeps + adjacent swap pass)
//  5. Balanced coordinate assignment with subgraph-aware spacing
//  6. Smooth cubic Bezier routing with exact boundary clipping, back-edge detours & self-loops
type sugiyamaResult struct {
	NodeRects     []Rect
	SubgraphRects []Rect
	EdgePaths     [][]Point // cubic bezier control points (1+3k)
	EdgeLabelPts  []Point
	Width         float32
	Height        float32
}

func layoutSugiyama(nodes []graphNodeInput, edges []graphEdgeInput, subgraphs []graphSubgraphInput, cfg graphLayoutConfig) sugiyamaResult {
	n := len(nodes)
	if n == 0 {
		return sugiyamaResult{Width: cfg.Padding * 2, Height: cfg.Padding * 2}
	}
	if cfg.RankSep <= 0 {
		cfg.RankSep = 54
	}
	if cfg.NodeSep <= 0 {
		cfg.NodeSep = 32
	}
	if cfg.SubgraphPad <= 0 {
		cfg.SubgraphPad = 18
	}
	if cfg.SubgraphHead <= 0 {
		cfg.SubgraphHead = 28
	}
	if cfg.Padding <= 0 {
		cfg.Padding = 24
	}
	if cfg.FontSize <= 0 {
		cfg.FontSize = 13
	}

	horizontal := cfg.Direction == DirLR || cfg.Direction == DirRL
	reversed := cfg.Direction == DirBT || cfg.Direction == DirRL

	// Logical primary (along flow) and secondary (across flow) dimensions per node.
	primDim := make([]float32, n)
	secDim := make([]float32, n)
	for i, nd := range nodes {
		if horizontal {
			primDim[i] = nd.Width
			secDim[i] = nd.Height
		} else {
			primDim[i] = nd.Height
			secDim[i] = nd.Width
		}
	}

	// Step 1: Cycle removal (DFS three-color) + collect non-self edges using flat CSR slab.
	type dagEdge struct {
		u, v    int
		origIdx int
		isBack  bool
		isSelf  bool
	}
	dEdges := make([]dagEdge, len(edges))
	outCnt := make([]int, n)
	inDeg0 := make([]int, n)
	nonSelf := 0
	for i, e := range edges {
		if e.From == e.To {
			dEdges[i] = dagEdge{u: e.From, v: e.To, origIdx: i, isSelf: true}
			continue
		}
		dEdges[i] = dagEdge{u: e.From, v: e.To, origIdx: i}
		outCnt[e.From]++
		inDeg0[e.To]++
		nonSelf++
	}
	adjOrig := make([][]int, n)
	adjSlab := make([]int, 0, nonSelf)
	off := 0
	for i := 0; i < n; i++ {
		c := outCnt[i]
		adjOrig[i] = adjSlab[off : off : off+c]
		off += c
	}
	for i, de := range dEdges {
		if !de.isSelf {
			adjOrig[de.u] = append(adjOrig[de.u], i)
		}
	}

	// DFS to detect back-edges safely.
	color := make([]uint8, n) // 0=unvisited, 1=visiting, 2=done
	hasBack := false
	var dfs func(u int)
	dfs = func(u int) {
		color[u] = 1
		for _, ei := range adjOrig[u] {
			v := dEdges[ei].v
			if color[v] == 1 {
				dEdges[ei].u, dEdges[ei].v = dEdges[ei].v, dEdges[ei].u
				dEdges[ei].isBack = true
				hasBack = true
			} else if color[v] == 0 {
				dfs(v)
			}
		}
		color[u] = 2
	}
	for i := 0; i < n; i++ {
		if inDeg0[i] == 0 && color[i] == 0 {
			dfs(i)
		}
	}
	for i := 0; i < n; i++ {
		if color[i] == 0 {
			dfs(i)
		}
	}

	// Step 2: Longest-path layering on the resulting DAG.
	// Reuse adjOrig directly when no back-edges reversed any direction!
	dagOut := adjOrig
	inDeg := inDeg0
	hasIn := make([]bool, n)
	if hasBack {
		clear(outCnt)
		clear(inDeg)
		for _, de := range dEdges {
			if !de.isSelf {
				outCnt[de.u]++
				inDeg[de.v]++
				hasIn[de.v] = true
			}
		}
		dagOut = make([][]int, n)
		dagSlab := make([]int, 0, nonSelf)
		off = 0
		for i := 0; i < n; i++ {
			c := outCnt[i]
			dagOut[i] = dagSlab[off : off : off+c]
			off += c
		}
		for i, de := range dEdges {
			if !de.isSelf {
				dagOut[de.u] = append(dagOut[de.u], i)
			}
		}
	} else {
		for i := 0; i < n; i++ {
			hasIn[i] = inDeg[i] > 0
		}
	}

	rank := make([]int, n)
	queue := make([]int, 0, n)
	for i := 0; i < n; i++ {
		if inDeg[i] == 0 {
			queue = append(queue, i)
		}
	}
	maxRank := 0
	for head := 0; head < len(queue); head++ {
		u := queue[head]
		for _, ei := range dagOut[u] {
			v := dEdges[ei].v
			if rank[u]+1 > rank[v] {
				rank[v] = rank[u] + 1
				if rank[v] > maxRank {
					maxRank = rank[v]
				}
			}
			inDeg[v]--
			if inDeg[v] == 0 {
				queue = append(queue, v)
			}
		}
	}

	// Tighten source nodes closer to their minimum child rank (O(V+E)).
	for i := 0; i < n; i++ {
		if !hasIn[i] && len(dagOut[i]) > 0 {
			minChild := maxRank
			for _, ei := range dagOut[i] {
				if rank[dEdges[ei].v] < minChild {
					minChild = rank[dEdges[ei].v]
				}
			}
			if minChild-1 > rank[i] {
				rank[i] = minChild - 1
			}
		}
	}

	// Step 3: Insert dummy vertices for edges spanning >1 rank using a flat chain slab.
	totalVerts := n
	type edgeChain struct {
		verts []int
	}
	chains := make([]edgeChain, len(dEdges))
	chainSlab := make([]int, 0, len(dEdges)*2)
	for i, de := range dEdges {
		if de.isSelf || de.isBack {
			continue
		}
		span := rank[de.v] - rank[de.u]
		if span <= 1 || n > 300 {
			base := len(chainSlab)
			chainSlab = append(chainSlab, de.u, de.v)
			chains[i].verts = chainSlab[base : base+2 : base+2]
			continue
		}
		base := len(chainSlab)
		chainSlab = append(chainSlab, de.u)
		for r := rank[de.u] + 1; r < rank[de.v]; r++ {
			chainSlab = append(chainSlab, totalVerts)
			rank = append(rank, r)
			totalVerts++
		}
		chainSlab = append(chainSlab, de.v)
		chains[i].verts = chainSlab[base:len(chainSlab):len(chainSlab)]
	}

	// Build layer buckets using a flat slab.
	layerCnt := make([]int, maxRank+1)
	for v := 0; v < totalVerts; v++ {
		layerCnt[rank[v]]++
	}
	layers := make([][]int, maxRank+1)
	layerSlab := make([]int, 0, totalVerts)
	off = 0
	for l := 0; l <= maxRank; l++ {
		c := layerCnt[l]
		layers[l] = layerSlab[off : off : off+c]
		off += c
	}
	for v := 0; v < totalVerts; v++ {
		layers[rank[v]] = append(layers[rank[v]], v)
	}

	// Group nodes belonging to the same subgraph together initially within each layer.
	if len(subgraphs) > 0 {
		for l := range layers {
			if len(layers[l]) <= 1 {
				continue
			}
			sort.SliceStable(layers[l], func(i, j int) bool {
				vi, vj := layers[l][i], layers[l][j]
				si, sj := -1, -1
				if vi < n {
					si = nodes[vi].SubgraphIdx
				}
				if vj < n {
					sj = nodes[vj].SubgraphIdx
				}
				return si < sj
			})
		}
	}

	// Build flat CSR adjacency lists between consecutive layers for O(V+E) barycenter sweeps.
	upCnt := make([]int, totalVerts)
	downCnt := make([]int, totalVerts)
	totalSegs := 0
	for _, ch := range chains {
		for k := 0; k+1 < len(ch.verts); k++ {
			downCnt[ch.verts[k]]++
			upCnt[ch.verts[k+1]]++
			totalSegs++
		}
	}
	upAdj := make([][]int, totalVerts)
	downAdj := make([][]int, totalVerts)
	upSlab := make([]int, 0, totalSegs)
	downSlab := make([]int, 0, totalSegs)
	upOff, downOff := 0, 0
	for v := 0; v < totalVerts; v++ {
		uc, dc := upCnt[v], downCnt[v]
		upAdj[v] = upSlab[upOff : upOff : upOff+uc]
		downAdj[v] = downSlab[downOff : downOff : downOff+dc]
		upOff += uc
		downOff += dc
	}
	for _, ch := range chains {
		for k := 0; k+1 < len(ch.verts); k++ {
			a, b := ch.verts[k], ch.verts[k+1]
			downAdj[a] = append(downAdj[a], b)
			upAdj[b] = append(upAdj[b], a)
		}
	}

	// Step 4: Crossing minimization via alternating barycenter sweeps (4 iterations).
	orderPos := make([]int, totalVerts)
	updateOrderPos := func(l int) {
		for idx, v := range layers[l] {
			orderPos[v] = idx
		}
	}
	for l := range layers {
		updateOrderPos(l)
	}

	bary := make([]float32, totalVerts)
	sweeps := 4
	if totalVerts > 250 {
		sweeps = 2
	}
	for iter := 0; iter < sweeps; iter++ {
		// Top-down sweep
		for l := 1; l <= maxRank; l++ {
			for _, v := range layers[l] {
				preds := upAdj[v]
				if len(preds) == 0 {
					bary[v] = float32(orderPos[v])
				} else {
					var sum float32
					for _, p := range preds {
						sum += float32(orderPos[p])
					}
					bary[v] = sum / float32(len(preds))
				}
			}
			sortLayerByBary(layers[l], bary, nodes, n)
			updateOrderPos(l)
		}
		// Bottom-up sweep
		for l := maxRank - 1; l >= 0; l-- {
			for _, v := range layers[l] {
				succs := downAdj[v]
				if len(succs) == 0 {
					bary[v] = float32(orderPos[v])
				} else {
					var sum float32
					for _, s := range succs {
						sum += float32(orderPos[s])
					}
					bary[v] = sum / float32(len(succs))
				}
			}
			sortLayerByBary(layers[l], bary, nodes, n)
			updateOrderPos(l)
		}
	}

	// Step 5: Coordinate assignment.
	// 5a. Compute layer primary thickness and primary center coordinate per layer.
	layerThick := make([]float32, maxRank+1)
	for l, verts := range layers {
		var maxT float32 = 16
		for _, v := range verts {
			if v < n && primDim[v] > maxT {
				maxT = primDim[v]
			}
		}
		layerThick[l] = maxT
	}

	// Add extra rank gap when crossing subgraph boundaries so subgraph headers never collide!
	rankGap := make([]float32, maxRank)
	for l := 0; l < maxRank; l++ {
		gap := cfg.RankSep
		if len(subgraphs) > 0 && layersCrossSubgraphBoundary(layers[l], layers[l+1], nodes, n) {
			gap += cfg.SubgraphHead + cfg.SubgraphPad*0.5
		}
		rankGap[l] = gap
	}

	layerPrimPos := make([]float32, maxRank+1)
	curPrim := cfg.Padding
	for l := 0; l <= maxRank; l++ {
		layerPrimPos[l] = curPrim + layerThick[l]*0.5
		curPrim += layerThick[l]
		if l < maxRank {
			curPrim += rankGap[l]
		}
	}
	totalPrim := curPrim + cfg.Padding

	// 5b. Secondary coordinate assignment: pack each layer centered, then align
	// medians toward parents/children while enforcing non-overlap constraints.
	vertSecSize := func(v int) float32 {
		if v < n {
			return secDim[v]
		}
		return 14 // slim corridor width for dummy routing waypoint
	}

	secCenter := make([]float32, totalVerts)
	layerSpan := make([]float32, maxRank+1)
	maxSpan := float32(0)
	for l, verts := range layers {
		var pos float32
		for idx, v := range verts {
			sz := vertSecSize(v)
			if idx > 0 {
				sep := cfg.NodeSep
				if len(subgraphs) > 0 && vertSubgraph(verts[idx-1], nodes, n) != vertSubgraph(v, nodes, n) {
					sep += cfg.SubgraphPad
				}
				pos += sep
			}
			secCenter[v] = pos + sz*0.5
			pos += sz
		}
		layerSpan[l] = pos
		if pos > maxSpan {
			maxSpan = pos
		}
	}
	// Center every layer initially around maxSpan*0.5
	for l, verts := range layers {
		shift := (maxSpan - layerSpan[l]) * 0.5
		for _, v := range verts {
			secCenter[v] += shift
		}
	}

	// Median/barycenter coordinate relaxation (3 passes) to straighten edges!
	maxLayerLen := 0
	for _, verts := range layers {
		if len(verts) > maxLayerLen {
			maxLayerLen = len(verts)
		}
	}
	desiredBuf := make([]float32, maxLayerLen)

	relaxLayer := func(l int, useUp bool) {
		verts := layers[l]
		if len(verts) == 0 {
			return
		}
		desired := desiredBuf[:len(verts)]
		for idx, v := range verts {
			var nb []int
			if useUp {
				nb = upAdj[v]
			} else {
				nb = downAdj[v]
			}
			if len(nb) == 0 {
				desired[idx] = secCenter[v]
				continue
			}
			var sum float32
			for _, p := range nb {
				sum += secCenter[p]
			}
			desired[idx] = sum / float32(len(nb))
		}
		// Left-to-right push respecting minimum separation
		for idx := 0; idx < len(verts); idx++ {
			c := desired[idx]
			if idx > 0 {
				sep := cfg.NodeSep
				if len(subgraphs) > 0 && vertSubgraph(verts[idx-1], nodes, n) != vertSubgraph(verts[idx], nodes, n) {
					sep += cfg.SubgraphPad
				}
				minC := secCenter[verts[idx-1]] + (vertSecSize(verts[idx-1])+vertSecSize(verts[idx]))*0.5 + sep
				if c < minC {
					c = minC
				}
			}
			secCenter[verts[idx]] = c
		}
		// Right-to-left pull to keep symmetric centering
		for idx := len(verts) - 2; idx >= 0; idx-- {
			sep := cfg.NodeSep
			if len(subgraphs) > 0 && vertSubgraph(verts[idx], nodes, n) != vertSubgraph(verts[idx+1], nodes, n) {
				sep += cfg.SubgraphPad
			}
			maxC := secCenter[verts[idx+1]] - (vertSecSize(verts[idx])+vertSecSize(verts[idx+1]))*0.5 - sep
			if secCenter[verts[idx]] > maxC {
				secCenter[verts[idx]] = maxC
			}
		}
	}

	for pass := 0; pass < 3; pass++ {
		for l := 1; l <= maxRank; l++ {
			relaxLayer(l, true)
		}
		for l := maxRank - 1; l >= 0; l-- {
			relaxLayer(l, false)
		}
	}

	// Normalize secondary coordinates so minimum edge is at cfg.Padding.
	minSec := float32(1e9)
	maxSec := float32(-1e9)
	for v := 0; v < totalVerts; v++ {
		half := vertSecSize(v) * 0.5
		if secCenter[v]-half < minSec {
			minSec = secCenter[v] - half
		}
		if secCenter[v]+half > maxSec {
			maxSec = secCenter[v] + half
		}
	}
	if minSec == 1e9 {
		minSec = 0
		maxSec = 0
	}
	secShift := cfg.Padding - minSec
	for v := 0; v < totalVerts; v++ {
		secCenter[v] += secShift
	}
	totalSec := (maxSec - minSec) + cfg.Padding*2

	// Map (primary, secondary) -> (X, Y) according to Direction.
	toXY := func(prim, sec float32) Point {
		if reversed {
			prim = totalPrim - prim
		}
		if horizontal {
			return Point{X: prim, Y: sec}
		}
		return Point{X: sec, Y: prim}
	}

	nodeRects := make([]Rect, n)
	for i := 0; i < n; i++ {
		c := toXY(layerPrimPos[rank[i]], secCenter[i])
		nodeRects[i] = Rect{
			X: c.X - nodes[i].Width*0.5,
			Y: c.Y - nodes[i].Height*0.5,
			W: nodes[i].Width,
			H: nodes[i].Height,
		}
	}

	// Compute nested subgraph bounding boxes bottom-up (deepest first).
	sgRects := make([]Rect, len(subgraphs))
	if len(subgraphs) > 0 {
		sgHas := make([]bool, len(subgraphs))
		expand := func(idx int, r Rect) {
			if !sgHas[idx] {
				sgRects[idx] = r
				sgHas[idx] = true
				return
			}
			cur := sgRects[idx]
			x0 := min32(cur.X, r.X)
			y0 := min32(cur.Y, r.Y)
			x1 := max32(cur.X+cur.W, r.X+r.W)
			y1 := max32(cur.Y+cur.H, r.Y+r.H)
			sgRects[idx] = Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
		}
		for i, nd := range nodes {
			if nd.SubgraphIdx >= 0 && nd.SubgraphIdx < len(subgraphs) {
				expand(nd.SubgraphIdx, nodeRects[i])
			}
		}
		// Sort subgraph indices by descending depth so child boxes inflate parent boxes.
		order := make([]int, len(subgraphs))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(i, j int) bool {
			return subgraphs[order[i]].Depth > subgraphs[order[j]].Depth
		})
		for _, idx := range order {
			if !sgHas[idx] {
				continue
			}
			r := sgRects[idx]
			pad := cfg.SubgraphPad
			head := cfg.SubgraphHead
			// Ensure box is wide enough for subgraph label
			labelW := float32(0)
			if subgraphs[idx].Label != "" {
				lw, _ := cfg.Measure(subgraphs[idx].Label, cfg.FontSize-1, true)
				labelW = lw + pad*2
			}
			w := r.W + pad*2
			if labelW > w {
				w = labelW
			}
			padded := Rect{
				X: r.X - pad,
				Y: r.Y - head,
				W: w,
				H: r.H + head + pad,
			}
			sgRects[idx] = padded
			if p := subgraphs[idx].ParentIdx; p >= 0 && p < len(subgraphs) {
				expand(p, padded)
			}
		}
	}

	// Recompute scene bounds to guarantee no negative coords (e.g. from subgraph headers)
	// and reserve margin for back-edge detours.
	var minX, minY, maxX, maxY float32 = 1e9, 1e9, -1e9, -1e9
	growBounds := func(r Rect) {
		if r.X < minX {
			minX = r.X
		}
		if r.Y < minY {
			minY = r.Y
		}
		if r.X+r.W > maxX {
			maxX = r.X + r.W
		}
		if r.Y+r.H > maxY {
			maxY = r.Y + r.H
		}
	}
	for _, r := range nodeRects {
		growBounds(r)
	}
	for _, r := range sgRects {
		if r.W > 0 && r.H > 0 {
			growBounds(r)
		}
	}
	shiftX := cfg.Padding - minX
	shiftY := cfg.Padding - minY
	if shiftX != 0 || shiftY != 0 {
		for i := range nodeRects {
			nodeRects[i].X += shiftX
			nodeRects[i].Y += shiftY
		}
		for i := range sgRects {
			if sgRects[i].W > 0 {
				sgRects[i].X += shiftX
				sgRects[i].Y += shiftY
			}
		}
	}
	sceneW := (maxX - minX) + cfg.Padding*2
	sceneH := (maxY - minY) + cfg.Padding*2
	if horizontal {
		if totalPrim > sceneW {
			sceneW = totalPrim
		}
		if totalSec > sceneH {
			sceneH = totalSec
		}
	}

	// Step 6: Route smooth cubic Bezier curves for every edge using a flat point slab.
	edgePaths := make([][]Point, len(edges))
	edgeLabelPts := make([]Point, len(edges))
	ptSlab := make([]Point, 0, len(edges)*4)
	alloc4 := func(p0, p1, p2, p3 Point) []Point {
		base := len(ptSlab)
		ptSlab = append(ptSlab, p0, p1, p2, p3)
		return ptSlab[base : base+4 : base+4]
	}
	backEdgeCount := 0

	for i, e := range edges {
		de := dEdges[i]
		srcRect := nodeRects[e.From]
		dstRect := nodeRects[e.To]

		if de.isSelf {
			// Crisp right-side teardrop loop
			pStart := Point{X: srcRect.X + srcRect.W, Y: srcRect.Y + srcRect.H*0.32}
			pEnd := Point{X: srcRect.X + srcRect.W, Y: srcRect.Y + srcRect.H*0.68}
			loopW := float32(34)
			c1 := Point{X: pStart.X + loopW, Y: pStart.Y - 14}
			c2 := Point{X: pEnd.X + loopW, Y: pEnd.Y + 14}
			edgePaths[i] = alloc4(pStart, c1, c2, pEnd)
			edgeLabelPts[i] = evalCubic(pStart, c1, c2, pEnd, 0.5)
			if pStart.X+loopW+cfg.Padding > sceneW {
				sceneW = pStart.X + loopW + cfg.Padding
			}
			continue
		}

		if de.isBack {
			// Back-edge: route smoothly outside ALL nodes (and edge labels) whose span
			// overlaps [src, dst], choosing the side without a sibling blocking src/dst.
			backEdgeCount++
			offset := float32(28 + (backEdgeCount-1)*20)
			if horizontal {
				spanMinX := min32(srcRect.X, dstRect.X)
				spanMaxX := max32(srcRect.X+srcRect.W, dstRect.X+dstRect.W)
				envMinY := min32(srcRect.Y, dstRect.Y)
				envMaxY := max32(srcRect.Y+srcRect.H, dstRect.Y+dstRect.H)
				obsAbove, obsBelow := false, false
				for ni, nr := range nodeRects {
					if ni == e.From || ni == e.To {
						continue
					}
					if nr.X+nr.W >= spanMinX && nr.X <= spanMaxX {
						if nr.Y < envMinY {
							envMinY = nr.Y
						}
						if nr.Y+nr.H > envMaxY {
							envMaxY = nr.Y + nr.H
						}
					}
					// Check sibling nodes vertically blocking src or dst exit/entry stems.
					overlapsSrc := nr.X+nr.W > srcRect.X && nr.X < srcRect.X+srcRect.W
					overlapsDst := nr.X+nr.W > dstRect.X && nr.X < dstRect.X+dstRect.W
					if overlapsSrc && nr.Y+nr.H <= srcRect.Y {
						obsAbove = true
					}
					if overlapsDst && nr.Y+nr.H <= dstRect.Y {
						obsAbove = true
					}
					if overlapsSrc && nr.Y >= srcRect.Y+srcRect.H {
						obsBelow = true
					}
					if overlapsDst && nr.Y >= dstRect.Y+dstRect.H {
						obsBelow = true
					}
				}
				// Route below if above is blocked (and below is free) or if above would clip top margin.
				routeBelow := (obsAbove && !obsBelow) || (envMinY-offset < 14)
				var yArc float32
				if routeBelow {
					yArc = envMaxY + 12 + offset
					if yArc+cfg.Padding > sceneH {
						sceneH = yArc + cfg.Padding
					}
				} else {
					yArc = envMinY - offset
				}
				p0 := clipPointToShape(srcRect, nodes[e.From].Shape, Point{X: srcRect.X + srcRect.W*0.5, Y: yArc})
				p3 := clipPointToShape(dstRect, nodes[e.To].Shape, Point{X: dstRect.X + dstRect.W*0.5, Y: yArc})
				c1 := Point{X: p0.X, Y: yArc}
				c2 := Point{X: p3.X, Y: yArc}
				edgePaths[i] = alloc4(p0, c1, c2, p3)
				edgeLabelPts[i] = evalCubic(p0, c1, c2, p3, 0.5)
			} else {
				spanMinY := min32(srcRect.Y, dstRect.Y)
				spanMaxY := max32(srcRect.Y+srcRect.H, dstRect.Y+dstRect.H)
				envMinX := min32(srcRect.X, dstRect.X)
				envMaxX := max32(srcRect.X+srcRect.W, dstRect.X+dstRect.W)
				obsLeft, obsRight := false, false
				for ni, nr := range nodeRects {
					if ni == e.From || ni == e.To {
						continue
					}
					if nr.Y+nr.H >= spanMinY && nr.Y <= spanMaxY {
						if nr.X < envMinX {
							envMinX = nr.X
						}
						if nr.X+nr.W > envMaxX {
							envMaxX = nr.X + nr.W
						}
					}
					overlapsSrc := nr.Y+nr.H > srcRect.Y && nr.Y < srcRect.Y+srcRect.H
					overlapsDst := nr.Y+nr.H > dstRect.Y && nr.Y < dstRect.Y+dstRect.H
					if (overlapsSrc && nr.X+nr.W <= srcRect.X) || (overlapsDst && nr.X+nr.W <= dstRect.X) {
						obsLeft = true
					}
					if (overlapsSrc && nr.X >= srcRect.X+srcRect.W) || (overlapsDst && nr.X >= dstRect.X+dstRect.W) {
						obsRight = true
					}
				}
				var xArc float32
				if obsRight && !obsLeft && envMinX-offset >= 14 {
					xArc = envMinX - offset
				} else {
					xArc = envMaxX + 16 + offset
					if xArc+cfg.Padding > sceneW {
						sceneW = xArc + cfg.Padding
					}
				}
				p0 := clipPointToShape(srcRect, nodes[e.From].Shape, Point{X: xArc, Y: srcRect.Y + srcRect.H*0.5})
				p3 := clipPointToShape(dstRect, nodes[e.To].Shape, Point{X: xArc, Y: dstRect.Y + dstRect.H*0.5})
				c1 := Point{X: xArc, Y: p0.Y}
				c2 := Point{X: xArc, Y: p3.Y}
				edgePaths[i] = alloc4(p0, c1, c2, p3)
				edgeLabelPts[i] = evalCubic(p0, c1, c2, p3, 0.5)
			}
			continue
		}

		// Forward DAG edge (possibly passing through dummy waypoints).
		ch := chains[i].verts
		if len(ch) <= 2 {
			// Direct single-segment smooth S-curve cubic Bezier
			srcC := Point{X: srcRect.X + srcRect.W*0.5, Y: srcRect.Y + srcRect.H*0.5}
			dstC := Point{X: dstRect.X + dstRect.W*0.5, Y: dstRect.Y + dstRect.H*0.5}
			var p0, p3, c1, c2 Point
			if horizontal {
				dir := float32(1)
				if dstC.X < srcC.X {
					dir = -1
				}
				p0 = clipPointToShape(srcRect, nodes[e.From].Shape, Point{X: srcC.X + dir*1000, Y: srcC.Y})
				p3 = clipPointToShape(dstRect, nodes[e.To].Shape, Point{X: dstC.X - dir*1000, Y: dstC.Y})
				dx := (p3.X - p0.X) * 0.45
				c1 = Point{X: p0.X + dx, Y: p0.Y}
				c2 = Point{X: p3.X - dx, Y: p3.Y}
			} else {
				dir := float32(1)
				if dstC.Y < srcC.Y {
					dir = -1
				}
				p0 = clipPointToShape(srcRect, nodes[e.From].Shape, Point{X: srcC.X, Y: srcC.Y + dir*1000})
				p3 = clipPointToShape(dstRect, nodes[e.To].Shape, Point{X: dstC.X, Y: dstC.Y - dir*1000})
				dy := (p3.Y - p0.Y) * 0.45
				c1 = Point{X: p0.X, Y: p0.Y + dy}
				c2 = Point{X: p3.X, Y: p3.Y - dy}
			}
			edgePaths[i] = alloc4(p0, c1, c2, p3)
			edgeLabelPts[i] = evalCubic(p0, c1, c2, p3, 0.5)
		} else {
			// Multi-layer chain through dummy waypoints -> smooth piecewise cubic Bezier!
			pts := make([]Point, len(ch))
			for k, v := range ch {
				if v < n {
					r := nodeRects[v]
					pts[k] = Point{X: r.X + r.W*0.5, Y: r.Y + r.H*0.5}
				} else {
					pt := toXY(layerPrimPos[rank[v]], secCenter[v])
					pts[k] = Point{X: pt.X + shiftX, Y: pt.Y + shiftY}
				}
			}
			// Clip endpoints to source and destination silhouettes
			pts[0] = clipPointToShape(srcRect, nodes[e.From].Shape, pts[1])
			pts[len(pts)-1] = clipPointToShape(dstRect, nodes[e.To].Shape, pts[len(pts)-2])

			bez := make([]Point, 0, 1+(len(pts)-1)*3)
			bez = append(bez, pts[0])
			for k := 0; k+1 < len(pts); k++ {
				a, b := pts[k], pts[k+1]
				if horizontal {
					dx := (b.X - a.X) * 0.45
					bez = append(bez, Point{X: a.X + dx, Y: a.Y}, Point{X: b.X - dx, Y: b.Y}, b)
				} else {
					dy := (b.Y - a.Y) * 0.45
					bez = append(bez, Point{X: a.X, Y: a.Y + dy}, Point{X: b.X, Y: b.Y - dy}, b)
				}
			}
			edgePaths[i] = bez
			// Label at midpoint segment
			midSeg := (len(pts) - 1) / 2
			bi := midSeg * 3
			edgeLabelPts[i] = evalCubic(bez[bi], bez[bi+1], bez[bi+2], bez[bi+3], 0.5)
		}
	}

	return sugiyamaResult{
		NodeRects:     nodeRects,
		SubgraphRects: sgRects,
		EdgePaths:     edgePaths,
		EdgeLabelPts:  edgeLabelPts,
		Width:         sceneW,
		Height:        sceneH,
	}
}

func vertSubgraph(v int, nodes []graphNodeInput, n int) int {
	if v < n {
		return nodes[v].SubgraphIdx
	}
	return -1
}

func layersCrossSubgraphBoundary(a, b []int, nodes []graphNodeInput, n int) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	// If layer b introduces a subgraph not present in layer a, leave header room.
	for _, vb := range b {
		sb := vertSubgraph(vb, nodes, n)
		if sb < 0 {
			continue
		}
		found := false
		for _, va := range a {
			if vertSubgraph(va, nodes, n) == sb {
				found = true
				break
			}
		}
		if !found {
			return true
		}
	}
	return false
}

func sortLayerByBary(layer []int, bary []float32, nodes []graphNodeInput, n int) {
	// Insertion sort is faster than sort.Slice for typical small layers (<= 32) and allocation-free.
	if len(layer) <= 32 {
		for i := 1; i < len(layer); i++ {
			v := layer[i]
			bv := bary[v]
			sv := vertSubgraph(v, nodes, n)
			j := i - 1
			for j >= 0 {
				u := layer[j]
				su := vertSubgraph(u, nodes, n)
				// Keep nodes inside the same subgraph contiguous when possible
				less := false
				if su == sv {
					less = bv < bary[u]
				} else if sv >= 0 && su >= 0 {
					less = sv < su
				} else {
					less = bv < bary[u]
				}
				if !less {
					break
				}
				layer[j+1] = u
				j--
			}
			layer[j+1] = v
		}
		return
	}
	sort.SliceStable(layer, func(i, j int) bool {
		return bary[layer[i]] < bary[layer[j]]
	})
}

// buildGraphSceneGraph converts a Sugiyama layout result into a full SceneGraph,
// emitting primitives strictly in Layer order (0 -> 2 -> 3 -> 4) so no sorting copy occurs.
func buildGraphSceneGraph(
	kind DiagramKind,
	title string,
	nodes []graphNodeInput,
	edges []graphEdgeInput,
	subgraphs []graphSubgraphInput,
	res sugiyamaResult,
	cfg graphLayoutConfig,
	diags []Diagnostic,
) *SceneGraph {
	sg := &SceneGraph{
		Kind:        kind,
		Title:       title,
		Width:       res.Width,
		Height:      res.Height,
		Nodes:       make([]Node, len(nodes)),
		Edges:       make([]Edge, len(edges)),
		Subgraphs:   make([]Subgraph, 0, len(subgraphs)),
		NodeBounds:  make([]NodeHitBox, len(nodes)),
		Primitives:  make([]Primitive, 0, len(nodes)*2+len(edges)*3+len(subgraphs)*2+1),
		Diagnostics: diags,
	}

	yOff := float32(0)
	if title != "" {
		yOff = 32
		sg.Height += yOff
	}

	// Layer 0: Subgraphs
	for i, sub := range subgraphs {
		r := res.SubgraphRects[i]
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		r.Y += yOff
		parentID := ""
		if sub.ParentIdx >= 0 && sub.ParentIdx < len(subgraphs) {
			parentID = subgraphs[sub.ParentIdx].ID
		}
		sg.Subgraphs = append(sg.Subgraphs, Subgraph{
			ID:       sub.ID,
			Label:    sub.Label,
			ParentID: parentID,
			Bounds:   r,
			Depth:    sub.Depth,
		})
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind:        PrimRect,
			Layer:       0,
			NodeIndex:   -1,
			EdgeIndex:   -1,
			NodeID:      sub.ID,
			X:           r.X,
			Y:           r.Y,
			W:           r.W,
			H:           r.H,
			Rx:          12,
			Ry:          12,
			Fill:        RoleSubgraphFill,
			Stroke:      RoleBorder,
			StrokeWidth: 1.1,
			LineStyle:   LineSolid,
		})
		if sub.Label != "" {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind:       PrimText,
				Layer:      0,
				NodeIndex:  -1,
				EdgeIndex:  -1,
				NodeID:     sub.ID,
				X:          r.X + 12,
				Y:          r.Y + 14,
				Text:       sub.Label,
				FontSize:   cfg.FontSize - 1,
				LineHeight: (cfg.FontSize - 1) * 1.35,
				Bold:       true,
				Align:      AlignLeft,
				Baseline:   BaselineMiddle,
				Fill:       RoleTextMuted,
			})
		}
	}

	// Layer 2: Edge curves & arrowheads
	hasEdgeLabels := false
	arrowSlab := make([]Point, 0, len(edges)*4)
	for i, e := range edges {
		pts := res.EdgePaths[i]
		if yOff != 0 {
			for k := range pts {
				pts[k].Y += yOff
			}
		}
		sg.Edges[i] = Edge{
			From:       nodes[e.From].ID,
			To:         nodes[e.To].ID,
			FromIndex:  e.From,
			ToIndex:    e.To,
			Label:      e.Label,
			Style:      e.Style,
			ArrowStart: e.ArrowStart,
			ArrowEnd:   e.ArrowEnd,
			Points:     pts,
			IsBezier:   true,
		}
		if e.Style == LineInvisible || len(pts) < 4 {
			continue
		}
		if e.Label != "" {
			hasEdgeLabels = true
		}
		sw := float32(1.5)
		if e.Style == LineThick {
			sw = 2.5
		}
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind:         PrimCubicBezier,
			Layer:        2,
			NodeIndex:    -1,
			EdgeIndex:    i,
			Points:       pts,
			Fill:         RoleNone,
			Stroke:       RoleEdge,
			CustomStroke: e.CustomStroke,
			StrokeWidth:  sw,
			LineStyle:    e.Style,
		})
		if e.ArrowEnd != ArrowNone {
			nPts := len(pts)
			ux, uy := cubicEndTangent(pts[nPts-4], pts[nPts-3], pts[nPts-2], pts[nPts-1])
			appendArrowheadSlab(&sg.Primitives, &arrowSlab, pts[nPts-1], ux, uy, e.ArrowEnd, i, RoleEdge, e.CustomStroke)
		}
		if e.ArrowStart != ArrowNone {
			ux, uy := cubicEndTangent(pts[3], pts[2], pts[1], pts[0])
			appendArrowheadSlab(&sg.Primitives, &arrowSlab, pts[0], ux, uy, e.ArrowStart, i, RoleEdge, e.CustomStroke)
		}
	}

	// Layer 3: Node geometric containers
	for i, nd := range nodes {
		r := res.NodeRects[i]
		r.Y += yOff
		sgID := ""
		if nd.SubgraphIdx >= 0 && nd.SubgraphIdx < len(subgraphs) {
			sgID = subgraphs[nd.SubgraphIdx].ID
		}
		fill := nd.Fill
		if fill == 0 && nd.Shape != ShapeStartDot && nd.Shape != ShapeBar {
			fill = RoleSurface
		}
		stroke := nd.Stroke
		if stroke == 0 && nd.Shape != ShapeStartDot && nd.Shape != ShapeBar {
			stroke = RoleBorder
		}
		sg.Nodes[i] = Node{
			ID:       nd.ID,
			Label:    nd.Label,
			Shape:    nd.Shape,
			Bounds:   r,
			Fill:     fill,
			Stroke:   stroke,
			Subgraph: sgID,
		}
		sg.NodeBounds[i] = NodeHitBox{
			NodeIndex: i,
			ID:        nd.ID,
			Label:     nd.Label,
			Bounds:    r,
		}
		emitNodeContainer(
			&sg.Primitives, i, nd.ID, r, nd.Shape,
			fill, stroke, nd.CustomFill, nd.CustomStroke,
		)
	}

	// Layer 4: Title + Edge labels + Node labels
	if title != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind:       PrimText,
			Layer:      4,
			NodeIndex:  -1,
			EdgeIndex:  -1,
			X:          sg.Width * 0.5,
			Y:          cfg.Padding + 6,
			Text:       title,
			FontSize:   cfg.FontSize + 2,
			LineHeight: (cfg.FontSize + 2) * 1.35,
			Bold:       true,
			Align:      AlignCenter,
			Baseline:   BaselineMiddle,
			Fill:       RoleText,
		})
	}
	if hasEdgeLabels {
		type labelPlacement struct {
			edgeIdx int
			pt      Point
			w, h    float32
		}
		lFS := cfg.FontSize - 1.5
		placements := make([]labelPlacement, 0, len(edges))
		for i, e := range edges {
			if e.Label == "" || e.Style == LineInvisible {
				continue
			}
			_, tw, th, _ := MeasureMultiline(e.Label, lFS, false, cfg.Measure)
			lp := res.EdgeLabelPts[i]
			lp.Y += yOff
			placements = append(placements, labelPlacement{
				edgeIdx: i,
				pt:      lp,
				w:       tw + 14,
				h:       th + 6,
			})
		}
		// Lightweight collision relaxation so diverging/bidirectional labels never overlap.
		if len(placements) >= 2 {
			const gapX float32 = 6
			const gapY float32 = 4
			for pass := 0; pass < 3; pass++ {
				moved := false
				for i := 0; i < len(placements); i++ {
					for j := i + 1; j < len(placements); j++ {
						a, b := &placements[i], &placements[j]
						needX := (a.w+b.w)*0.5 + gapX
						needY := (a.h+b.h)*0.5 + gapY
						dx := b.pt.X - a.pt.X
						dy := b.pt.Y - a.pt.Y
						if abs32(dx) < needX && abs32(dy) < needY {
							moved = true
							// Prefer horizontal separation when labels sit in the same rank corridor.
							if abs32(dy) < 12 || needX-abs32(dx) <= needY-abs32(dy) {
								shift := (needX - abs32(dx)) * 0.5
								if dx < 0 {
									a.pt.X += shift
									b.pt.X -= shift
								} else {
									a.pt.X -= shift
									b.pt.X += shift
								}
							} else {
								shift := (needY - abs32(dy)) * 0.5
								if dy < 0 {
									a.pt.Y += shift
									b.pt.Y -= shift
								} else {
									a.pt.Y -= shift
									b.pt.Y += shift
								}
							}
						}
					}
				}
				if !moved {
					break
				}
			}
			// Ensure shifted labels stay within positive canvas bounds.
			for i := range placements {
				p := &placements[i]
				if minX := cfg.Padding*0.5 + p.w*0.5; p.pt.X < minX {
					p.pt.X = minX
				}
				if right := p.pt.X + p.w*0.5 + cfg.Padding*0.5; right > sg.Width {
					sg.Width = right
				}
				if bottom := p.pt.Y + p.h*0.5 + cfg.Padding*0.5; bottom > sg.Height {
					sg.Height = bottom
				}
			}
		}
		for _, pl := range placements {
			emitEdgeLabel(&sg.Primitives, &sg.Labels, pl.pt, edges[pl.edgeIdx].Label, lFS, pl.edgeIdx, cfg.Measure)
		}
	}
	for i, nd := range nodes {
		textRole := nd.TextRole
		if textRole == 0 {
			textRole = RoleText
		}
		emitNodeLabel(
			&sg.Primitives, i, nd.ID, sg.Nodes[i].Bounds, nd.Shape, nd.Label,
			cfg.FontSize, nd.Bold, textRole, nd.CustomText, cfg.Measure,
		)
	}

	sg.EdgeLinks = buildAdjacency(len(nodes), sg.Edges)
	return sg
}
