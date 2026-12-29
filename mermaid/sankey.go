package mermaid

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

type sankeyLink struct {
	from, to int
	value    float64
}

type sankeyNode struct {
	id     string
	layer  int
	inSum  float64
	outSum float64
	total  float64
	x, y   float32
	w, h   float32
	inOff  float32
	outOff float32
}

// compileSankey compiles `sankey-beta` CSV triples (`source,target,value`) into
// a layered Craft-grade flow ribbon diagram (ideal for CONSORT patient/sample cohorts).
func compileSankey(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		nodes    []sankeyNode
		nodeMap  = make(map[string]int, 16)
		links    []sankeyLink
		diags    []Diagnostic
		degraded bool
	)

	ensureNode := func(name string, lineNum int) int {
		if idx, ok := nodeMap[name]; ok {
			return idx
		}
		if len(nodes) >= opt.MaxNodes {
			if !degraded {
				degraded = true
				diags = append(diags, Diagnostic{
					Line: lineNum, Severity: DiagWarning,
					Message: "桑基图节点数量超过安全上限（" + strconv.Itoa(opt.MaxNodes) + "）",
				})
			}
			return -1
		}
		idx := len(nodes)
		nodes = append(nodes, sankeyNode{id: name})
		nodeMap[name] = idx
		return idx
	}

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		if s == "" {
			continue
		}
		if hasPrefixFoldASCII(s, "title ") {
			title = SanitizeLabel(s[len("title "):])
			continue
		}
		cols := parseCSVRecord(s)
		if len(cols) < 3 {
			diags = append(diags, Diagnostic{
				Line: ln.num, Severity: DiagWarning,
				Message: "桑基图数据行应为「起点,终点,数值」：" + truncateDiag(s, 40),
			})
			continue
		}
		src := SanitizeLabel(cols[0])
		dst := SanitizeLabel(cols[1])
		val, err := strconv.ParseFloat(trimASCII(cols[2]), 64)
		if src == "" || dst == "" || err != nil || val <= 0 || math.IsNaN(val) || math.IsInf(val, 0) {
			diags = append(diags, Diagnostic{
				Line: ln.num, Severity: DiagWarning,
				Message: "桑基图数值无效（需为正数）：" + cols[2],
			})
			continue
		}
		if len(links) >= opt.MaxEdges {
			degraded = true
			continue
		}
		u := ensureNode(src, ln.num)
		v := ensureNode(dst, ln.num)
		if u < 0 || v < 0 || u == v {
			continue
		}
		links = append(links, sankeyLink{from: u, to: v, value: val})
		nodes[u].outSum += val
		nodes[v].inSum += val
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(nodes) == 0 || len(links) == 0 {
		return &SceneGraph{
			Kind: DiagramSankey, Title: title,
			Width: pad*2 + 220, Height: pad*2 + 80,
			Diagnostics: diags, Degraded: degraded,
		}
	}

	for i := range nodes {
		nodes[i].total = math.Max(nodes[i].inSum, nodes[i].outSum)
	}

	// Topological longest-path layer assignment (cycle-safe bounded relaxation).
	maxLayer := 0
	for pass := 0; pass < len(nodes); pass++ {
		changed := false
		for _, lk := range links {
			if nodes[lk.from].layer+1 > nodes[lk.to].layer && nodes[lk.from].layer+1 < len(nodes) {
				nodes[lk.to].layer = nodes[lk.from].layer + 1
				if nodes[lk.to].layer > maxLayer {
					maxLayer = nodes[lk.to].layer
				}
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	layers := make([][]int, maxLayer+1)
	for i := range nodes {
		l := nodes[i].layer
		layers[l] = append(layers[l], i)
	}
	for l := range layers {
		sort.SliceStable(layers[l], func(i, j int) bool {
			return nodes[layers[l][i]].total > nodes[layers[l][j]].total
		})
	}

	// Compute vertical scale so tallest layer fills ~240px comfortably.
	const targetH float32 = 240
	const nodeGap float32 = 16
	const barW float32 = 16

	maxLayerTotal := 0.0
	maxLayerCount := 1
	for _, verts := range layers {
		sum := 0.0
		for _, vi := range verts {
			sum += nodes[vi].total
		}
		if sum > maxLayerTotal {
			maxLayerTotal = sum
		}
		if len(verts) > maxLayerCount {
			maxLayerCount = len(verts)
		}
	}
	if maxLayerTotal <= 0 {
		maxLayerTotal = 1
	}
	scale := float32(targetH) / float32(maxLayerTotal)
	// Ensure even small ribbons stay visible.
	chartH := max32(180, float32(maxLayerTotal)*scale+float32(maxLayerCount-1)*nodeGap)

	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	// Reserve side margins for outermost node labels.
	leftLabelW := float32(18)
	for _, vi := range layers[0] {
		lw, _ := opt.Measure(nodes[vi].id, fontSize-1.5, false)
		if lw+14 > leftLabelW {
			leftLabelW = lw + 14
		}
	}
	rightLabelW := float32(18)
	for _, vi := range layers[maxLayer] {
		lw, _ := opt.Measure(nodes[vi].id, fontSize-1.5, false)
		if lw+14 > rightLabelW {
			rightLabelW = lw + 14
		}
	}

	colGap := float32(148)
	if opt.ContainerWidth > 0 && maxLayer > 0 {
		avail := opt.ContainerWidth - pad*2 - leftLabelW - rightLabelW - float32(maxLayer+1)*barW
		if avail > 0 {
			colGap = clamp32(avail/float32(maxLayer), 64, 180)
		}
	}
	topY := pad + titleH + 8
	startX := pad + leftLabelW
	for l, verts := range layers {
		totalH := float32(0)
		for k, vi := range verts {
			if k > 0 {
				totalH += nodeGap
			}
			h := max32(8, float32(nodes[vi].total)*scale)
			nodes[vi].h = h
			nodes[vi].w = barW
			totalH += h
		}
		curY := topY + (chartH-totalH)*0.5
		x := startX + float32(l)*(barW+colGap)
		for _, vi := range verts {
			nodes[vi].x = x
			nodes[vi].y = curY
			curY += nodes[vi].h + nodeGap
		}
	}

	sceneW := startX + float32(maxLayer+1)*barW + float32(maxLayer)*colGap + rightLabelW + pad
	sceneH := topY + chartH + pad

	sg := &SceneGraph{
		Kind:        DiagramSankey,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, len(nodes)),
		Edges:       make([]Edge, len(links)),
		NodeBounds:  make([]NodeHitBox, len(nodes)),
		Primitives:  make([]Primitive, 0, len(links)*2+len(nodes)*2+2),
		Diagnostics: diags,
		Degraded:    degraded,
	}

	if title != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: sceneW * 0.5, Y: pad + 8, Text: title,
			FontSize: fontSize + 2, LineHeight: (fontSize + 2) * 1.35,
			Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}

	// Emit smooth filled flow ribbons as dense sampled polygons (Layer 2, translucent).
	for li, lk := range links {
		src := &nodes[lk.from]
		dst := &nodes[lk.to]
		hSrc := max32(2, float32(lk.value)/float32(src.total)*src.h)
		hDst := max32(2, float32(lk.value)/float32(dst.total)*dst.h)
		y0Top := src.y + src.outOff
		y0Bot := y0Top + hSrc
		y1Top := dst.y + dst.inOff
		y1Bot := y1Top + hDst
		src.outOff += hSrc
		dst.inOff += hDst

		x0 := src.x + src.w
		x1 := dst.x
		cx := (x0 + x1) * 0.5
		const steps = 10
		poly := make([]Point, 0, (steps+1)*2)
		for s := 0; s <= steps; s++ {
			t := float32(s) / steps
			poly = append(poly, evalCubic(Point{X: x0, Y: y0Top}, Point{X: cx, Y: y0Top}, Point{X: cx, Y: y1Top}, Point{X: x1, Y: y1Top}, t))
		}
		for s := steps; s >= 0; s-- {
			t := float32(s) / steps
			poly = append(poly, evalCubic(Point{X: x0, Y: y0Bot}, Point{X: cx, Y: y0Bot}, Point{X: cx, Y: y1Bot}, Point{X: x1, Y: y1Bot}, t))
		}
		role := SeriesRole(lk.from)
		sg.Edges[li] = Edge{
			From: src.id, To: dst.id, FromIndex: lk.from, ToIndex: lk.to,
			Label: formatCompactFloat(lk.value), Style: LineSolid,
			Points: []Point{{X: x0, Y: (y0Top + y0Bot) * 0.5}, {X: x1, Y: (y1Top + y1Bot) * 0.5}},
		}
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimPolygon, Layer: 2, NodeIndex: -1, EdgeIndex: li,
			Points: poly, Fill: role, Stroke: RoleNone, Opacity: 0.36,
		})
	}

	// Emit node bars (Layer 3) and crisp labels (Layer 4).
	for i, nd := range nodes {
		role := SeriesRole(i)
		b := Rect{X: nd.x, Y: nd.y, W: nd.w, H: nd.h}
		sg.Nodes[i] = Node{ID: nd.id, Label: nd.id, Shape: ShapeRect, Bounds: b, Fill: role}
		sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: nd.id, Label: nd.id, Bounds: b}
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimRect, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: nd.id,
			X: b.X, Y: b.Y, W: b.W, H: b.H, Rx: 4, Ry: 4,
			Fill: role, Stroke: RoleCanvas, StrokeWidth: 1.0,
		})
		lbl := nd.id + " (" + formatCompactFloat(nd.total) + ")"
		lx := nd.x + nd.w + 7
		align := AlignLeft
		if nd.layer == maxLayer {
			lx = nd.x - 7
			align = AlignRight
		} else if nd.layer == 0 {
			lx = nd.x - 7
			align = AlignRight
		}
		if nd.layer == maxLayer && maxLayer == 0 {
			lx = nd.x + nd.w + 7
			align = AlignLeft
		}
		_ = lbl
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: nd.id,
			X: lx, Y: nd.y + nd.h*0.5, Text: nd.id,
			FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
			Bold: true, Align: align, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}

	sg.EdgeLinks = buildAdjacency(len(nodes), sg.Edges)
	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

// parseCSVRecord splits a single CSV line honoring double-quoted fields.
func parseCSVRecord(s string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			if inQ && i+1 < len(s) && s[i+1] == '"' {
				cur.WriteByte('"')
				i++
			} else {
				inQ = !inQ
			}
			continue
		}
		if c == ',' && !inQ {
			out = append(out, trimASCII(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	out = append(out, trimASCII(cur.String()))
	return out
}
