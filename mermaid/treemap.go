package mermaid

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

type tmNode struct {
	label    string
	indent   int
	value    float64
	children []*tmNode
	colorIdx int
}

// compileTreemap compiles `treemap-beta` hierarchical proportion charts using
// slice-and-dice recursive subdivision with crisp porcelain frames.
func compileTreemap(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		roots    []*tmNode
		stack    []*tmNode
		count    int
		diags    []Diagnostic
		degraded bool
	)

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
		if count >= opt.MaxNodes {
			degraded = true
			continue
		}
		indent := countIndent(ln.raw)
		label := s
		val := 0.0
		if colon := strings.LastIndexByte(s, ':'); colon > 0 {
			numStr := trimASCII(s[colon+1:])
			if v, err := strconv.ParseFloat(numStr, 64); err == nil && v >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0) {
				label = s[:colon]
				val = v
			}
		}
		label = SanitizeLabel(label)
		if label == "" {
			continue
		}
		nd := &tmNode{label: label, indent: indent, value: val}
		count++
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			nd.colorIdx = len(roots)
			roots = append(roots, nd)
		} else {
			parent := stack[len(stack)-1]
			nd.colorIdx = parent.colorIdx
			parent.children = append(parent.children, nd)
		}
		stack = append(stack, nd)
	}

	var sumNode func(n *tmNode) float64
	sumNode = func(n *tmNode) float64 {
		if len(n.children) == 0 {
			return n.value
		}
		s := 0.0
		for _, ch := range n.children {
			s += sumNode(ch)
		}
		n.value = s
		return s
	}
	total := 0.0
	for _, r := range roots {
		total += sumNode(r)
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(roots) == 0 || total <= 0 {
		return &SceneGraph{
			Kind: DiagramTreemap, Title: title,
			Width: pad*2 + 220, Height: pad*2 + 80,
			Diagnostics: diags, Degraded: degraded,
		}
	}

	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	chartW := float32(520)
	if opt.ContainerWidth > 0 && opt.ContainerWidth-pad*2 > 220 {
		chartW = min32(680, opt.ContainerWidth-pad*2)
	}
	chartH := float32(300)
	sceneW := chartW + pad*2
	sceneH := chartH + titleH + pad*2

	sg := &SceneGraph{
		Kind:        DiagramTreemap,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Primitives:  make([]Primitive, 0, count*3+2),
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

	var layoutRect func(list []*tmNode, area Rect, depth int)
	layoutRect = func(list []*tmNode, area Rect, depth int) {
		if len(list) == 0 || area.W < 4 || area.H < 4 {
			return
		}
		sorted := make([]*tmNode, len(list))
		copy(sorted, list)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].value > sorted[j].value })

		sum := 0.0
		for _, n := range sorted {
			sum += n.value
		}
		if sum <= 0 {
			return
		}
		horiz := area.W >= area.H
		pos := float32(0)
		for idx, n := range sorted {
			frac := float32(n.value / sum)
			var cell Rect
			if horiz {
				w := area.W * frac
				if idx == len(sorted)-1 {
					w = area.W - pos
				}
				cell = Rect{X: area.X + pos, Y: area.Y, W: max32(0, w-2), H: area.H}
				pos += w
			} else {
				h := area.H * frac
				if idx == len(sorted)-1 {
					h = area.H - pos
				}
				cell = Rect{X: area.X, Y: area.Y + pos, W: area.W, H: max32(0, h-2)}
				pos += h
			}
			role := SeriesRole(n.colorIdx)
			if len(n.children) > 0 && depth < opt.MaxDepth {
				sg.Primitives = append(sg.Primitives, Primitive{
					Kind: PrimRect, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
					X: cell.X, Y: cell.Y, W: cell.W, H: cell.H, Rx: 8, Ry: 8,
					Fill: RoleSubgraphFill, Stroke: RoleBorder, StrokeWidth: 1.1,
				})
				headH := float32(22)
				if cell.W > 40 && cell.H > 30 {
					sg.Primitives = append(sg.Primitives, Primitive{
						Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
						X: cell.X + 8, Y: cell.Y + 12, Text: n.label,
						FontSize: fontSize - 2, LineHeight: (fontSize - 2) * 1.25,
						Bold: true, Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleTextMuted,
					})
					inner := Rect{X: cell.X + 4, Y: cell.Y + headH, W: max32(0, cell.W-8), H: max32(0, cell.H-headH-4)}
					layoutRect(n.children, inner, depth+1)
				}
			} else {
				nodeIdx := len(sg.Nodes)
				sg.Nodes = append(sg.Nodes, Node{ID: n.label, Label: n.label, Shape: ShapeRect, Bounds: cell, Fill: role})
				sg.NodeBounds = append(sg.NodeBounds, NodeHitBox{NodeIndex: nodeIdx, ID: n.label, Label: n.label, Bounds: cell})
				sg.Primitives = append(sg.Primitives, Primitive{
					Kind: PrimRect, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: n.label,
					X: cell.X, Y: cell.Y, W: cell.W, H: cell.H, Rx: 6, Ry: 6,
					Fill: role, Stroke: RoleCanvas, StrokeWidth: 1.5, Opacity: 0.9,
				})
				if cell.W > 42 && cell.H > 22 {
					txt := n.label
					if cell.H > 40 {
						txt = n.label + "\n" + formatCompactFloat(n.value)
					}
					lines, _, _, lh := MeasureMultiline(txt, fontSize-1.5, true, opt.Measure)
					sg.Primitives = append(sg.Primitives, Primitive{
						Kind: PrimText, Layer: 4, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: n.label,
						X: cell.X + cell.W*0.5, Y: cell.Y + cell.H*0.5,
						Text: txt, Lines: lines, FontSize: fontSize - 1.5, LineHeight: lh,
						Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RolePrimaryText,
					})
				}
			}
		}
	}

	layoutRect(roots, Rect{X: pad, Y: pad + titleH, W: chartW, H: chartH}, 0)
	sortPrimitivesByLayer(sg.Primitives)
	return sg
}
