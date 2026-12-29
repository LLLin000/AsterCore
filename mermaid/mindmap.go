package mermaid

import (
	"strconv"
	"strings"
)

type mmNode struct {
	id        string
	label     string
	shape     NodeShape
	indent    int
	parent    int
	children  []int
	branchIdx int // top-level branch color index
	side      int // +1 right, -1 left, 0 root
	w, h      float32
	subH      float32
	x, y      float32
}

func compileMindmap(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		nodes []mmNode
		stack []int // ancestor indices
		diags []Diagnostic
	)

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		trimmed := ln.trim
		if trimmed == "" || strings.HasPrefix(strings.ToLower(trimmed), "::icon(") || strings.HasPrefix(trimmed, ":::") {
			continue
		}
		if len(nodes) >= opt.MaxNodes {
			break
		}
		indent := countIndent(ln.raw)
		label, shape := parseMindmapNodeText(trimmed)
		if label == "" {
			continue
		}

		for len(stack) > 0 && nodes[stack[len(stack)-1]].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		parent := -1
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		} else if len(nodes) > 0 {
			// Attach orphan top-level lines to root so mindmap stays a single connected tree
			parent = 0
		}

		idx := len(nodes)
		nodes = append(nodes, mmNode{
			id:     "mm_" + strconv.Itoa(idx),
			label:  label,
			shape:  shape,
			indent: indent,
			parent: parent,
		})
		if parent >= 0 {
			nodes[parent].children = append(nodes[parent].children, idx)
		}
		stack = append(stack, idx)
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(nodes) == 0 {
		return &SceneGraph{
			Kind: DiagramMindmap, Title: title,
			Width: pad*2 + 120, Height: pad*2 + 60,
			Diagnostics: diags,
		}
	}

	// Measure nodes
	for i := range nodes {
		fs := fontSize
		bold := i == 0
		if i == 0 {
			fs = fontSize + 1.5
		}
		nw, nh := measureFlowNode(nodes[i].label, nodes[i].shape, fs, opt.Measure)
		if i == 0 {
			nw = max32(nw+12, 92)
			nh = max32(nh+6, 44)
		}
		nodes[i].w = nw
		nodes[i].h = nh
		_ = bold
	}

	// Partition root's children into right (+1) and left (-1) sides for balanced radial-horizontal look.
	rootChildren := nodes[0].children
	var rightRoots, leftRoots []int
	useBothSides := len(rootChildren) >= 4
	for ci, child := range rootChildren {
		side := +1
		if useBothSides && ci%2 == 1 {
			side = -1
		}
		if side > 0 {
			rightRoots = append(rightRoots, child)
		} else {
			leftRoots = append(leftRoots, child)
		}
		var mark func(idx, br, s int)
		mark = func(idx, br, s int) {
			nodes[idx].branchIdx = br
			nodes[idx].side = s
			for _, ch := range nodes[idx].children {
				mark(ch, br, s)
			}
		}
		mark(child, ci, side)
	}

	const hGap float32 = 44
	const vGap float32 = 16

	var computeSubH func(idx int) float32
	computeSubH = func(idx int) float32 {
		ch := nodes[idx].children
		if len(ch) == 0 {
			nodes[idx].subH = nodes[idx].h
			return nodes[idx].subH
		}
		total := float32(0)
		for k, c := range ch {
			if k > 0 {
				total += vGap
			}
			total += computeSubH(c)
		}
		nodes[idx].subH = max32(nodes[idx].h, total)
		return nodes[idx].subH
	}

	rightTotalH := float32(0)
	for k, c := range rightRoots {
		if k > 0 {
			rightTotalH += vGap * 1.4
		}
		rightTotalH += computeSubH(c)
	}
	leftTotalH := float32(0)
	for k, c := range leftRoots {
		if k > 0 {
			leftTotalH += vGap * 1.4
		}
		leftTotalH += computeSubH(c)
	}

	// Place root temporarily at (0, 0) center, then layout right & left subtrees.
	nodes[0].x = -nodes[0].w * 0.5
	nodes[0].y = -nodes[0].h * 0.5

	var placeSubtree func(idx int, parentEdgeX, topY float32, side int)
	placeSubtree = func(idx int, parentEdgeX, topY float32, side int) {
		nd := &nodes[idx]
		if side > 0 {
			nd.x = parentEdgeX + hGap
		} else {
			nd.x = parentEdgeX - hGap - nd.w
		}
		nd.y = topY + (nd.subH-nd.h)*0.5

		if len(nd.children) == 0 {
			return
		}
		chTotal := float32(0)
		for k, c := range nd.children {
			if k > 0 {
				chTotal += vGap
			}
			chTotal += nodes[c].subH
		}
		curY := topY + (nd.subH-chTotal)*0.5
		edgeX := nd.x + nd.w
		if side < 0 {
			edgeX = nd.x
		}
		for _, c := range nd.children {
			placeSubtree(c, edgeX, curY, side)
			curY += nodes[c].subH + vGap
		}
	}

	curRY := -rightTotalH * 0.5
	for _, c := range rightRoots {
		placeSubtree(c, nodes[0].x+nodes[0].w, curRY, +1)
		curRY += nodes[c].subH + vGap*1.4
	}
	curLY := -leftTotalH * 0.5
	for _, c := range leftRoots {
		placeSubtree(c, nodes[0].x, curLY, -1)
		curLY += nodes[c].subH + vGap*1.4
	}

	// Normalize coordinates into positive canvas space
	minX, minY := nodes[0].x, nodes[0].y
	maxX, maxY := nodes[0].x+nodes[0].w, nodes[0].y+nodes[0].h
	for _, nd := range nodes {
		if nd.x < minX {
			minX = nd.x
		}
		if nd.y < minY {
			minY = nd.y
		}
		if nd.x+nd.w > maxX {
			maxX = nd.x + nd.w
		}
		if nd.y+nd.h > maxY {
			maxY = nd.y + nd.h
		}
	}
	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	shiftX := pad - minX
	shiftY := pad + titleH - minY
	for i := range nodes {
		nodes[i].x += shiftX
		nodes[i].y += shiftY
	}
	sceneW := (maxX - minX) + pad*2
	sceneH := (maxY - minY) + pad*2 + titleH

	sg := &SceneGraph{
		Kind:        DiagramMindmap,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, len(nodes)),
		NodeBounds:  make([]NodeHitBox, len(nodes)),
		Primitives:  make([]Primitive, 0, len(nodes)*3),
		Diagnostics: diags,
	}

	if title != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: sceneW * 0.5, Y: pad + 8, Text: title, Lines: []string{title},
			FontSize: fontSize + 2, LineHeight: (fontSize + 2) * 1.35,
			Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}

	// Emit branch curves (Layer 2)
	for i := 1; i < len(nodes); i++ {
		nd := nodes[i]
		p := nodes[nd.parent]
		var p0, p3 Point
		if nd.side >= 0 {
			p0 = Point{X: p.x + p.w, Y: p.y + p.h*0.5}
			p3 = Point{X: nd.x, Y: nd.y + nd.h*0.5}
		} else {
			p0 = Point{X: p.x, Y: p.y + p.h*0.5}
			p3 = Point{X: nd.x + nd.w, Y: nd.y + nd.h*0.5}
		}
		dx := (p3.X - p0.X) * 0.5
		pts := []Point{p0, {X: p0.X + dx, Y: p0.Y}, {X: p3.X - dx, Y: p3.Y}, p3}
		edgeIdx := len(sg.Edges)
		sg.Edges = append(sg.Edges, Edge{
			From: p.id, To: nd.id, FromIndex: nd.parent, ToIndex: i,
			Style: LineSolid, Points: pts, IsBezier: true,
		})
		sw := float32(1.6)
		if nd.parent == 0 {
			sw = 2.2
		}
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimCubicBezier, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
			Points: pts, Fill: RoleNone, Stroke: SeriesRole(nd.branchIdx), StrokeWidth: sw,
		})
	}

	// Emit nodes (Layer 3/4)
	for i, nd := range nodes {
		b := Rect{X: nd.x, Y: nd.y, W: nd.w, H: nd.h}
		fill, stroke, txt := RoleSurface, SeriesRole(nd.branchIdx), RoleText
		fs := fontSize
		bold := false
		if i == 0 {
			fill, stroke, txt = RolePrimary, RolePrimary, RolePrimaryText
			fs = fontSize + 1.5
			bold = true
		} else if nd.parent == 0 {
			bold = true
		}
		sg.Nodes[i] = Node{ID: nd.id, Label: nd.label, Shape: nd.shape, Bounds: b, Fill: fill, Stroke: stroke}
		sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: nd.id, Label: nd.label, Bounds: b}
		emitNodeShape(&sg.Primitives, i, nd.id, b, nd.shape, nd.label, fs, bold, fill, stroke, txt, "", "", "", opt.Measure)
	}

	sg.EdgeLinks = buildAdjacency(len(nodes), sg.Edges)
	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

func countIndent(raw string) int {
	n := 0
	for i := 0; i < len(raw); i++ {
		if raw[i] == ' ' {
			n++
		} else if raw[i] == '\t' {
			n += 4
		} else {
			break
		}
	}
	return n
}

func parseMindmapNodeText(s string) (string, NodeShape) {
	// Strip optional leading node id before shape delimiter like `root((Center))`
	for _, spec := range []struct {
		open, close string
		shape       NodeShape
	}{
		{"((", "))", ShapeCircle},
		{"{{", "}}", ShapeHexagon},
		{"([", "])", ShapeStadium},
		{")(", "()", ShapeRounded},
		{")", "(", ShapeRounded},
		{"(", ")", ShapeRounded},
		{"[", "]", ShapeRect},
	} {
		if idx := strings.Index(s, spec.open); idx >= 0 && strings.HasSuffix(s, spec.close) && idx+len(spec.open) < len(s)-len(spec.close) {
			inner := s[idx+len(spec.open) : len(s)-len(spec.close)]
			return SanitizeLabel(inner), spec.shape
		}
	}
	return SanitizeLabel(s), ShapeRounded
}
