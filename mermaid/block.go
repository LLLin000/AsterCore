package mermaid

import (
	"strconv"
	"strings"
)

type blockCell struct {
	id      string
	label   string
	span    int
	isSpace bool
	row     int
	col     int
	nodeIdx int
}

// compileBlock compiles `block-beta` CSS-grid-like architecture block diagrams.
func compileBlock(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	cols := 0
	var (
		cells    []blockCell
		nodeMap  = make(map[string]int, 16)
		edges    []graphEdgeInput
		diags    []Diagnostic
		degraded bool
	)

	addCell := func(id, label string, span int, isSpace bool) {
		if len(cells) >= opt.MaxNodes {
			degraded = true
			return
		}
		if span < 1 {
			span = 1
		}
		c := blockCell{id: id, label: label, span: span, isSpace: isSpace, nodeIdx: -1}
		if !isSpace {
			c.nodeIdx = len(nodeMap)
			nodeMap[id] = len(cells)
		}
		cells = append(cells, c)
	}

	for li := 1; li < len(lines); li++ {
		s := lines[li].trim
		if s == "" || s == "end" {
			continue
		}
		if hasPrefixFoldASCII(s, "title ") {
			title = SanitizeLabel(s[len("title "):])
			continue
		}
		if hasPrefixFoldASCII(s, "columns ") {
			if n, err := strconv.Atoi(trimASCII(s[len("columns "):])); err == nil && n >= 1 && n <= 24 {
				cols = n
			}
			continue
		}
		if hasPrefixFoldASCII(s, "block:") {
			// Skip wrapper header gracefully, treat inner items as flat grid cells.
			continue
		}
		if strings.Contains(s, "-->") || strings.Contains(s, "---") {
			sep := "-->"
			arrowEnd := ArrowFilled
			if !strings.Contains(s, "-->") {
				sep = "---"
				arrowEnd = ArrowNone
			}
			parts := strings.SplitN(s, sep, 2)
			uName := trimASCII(parts[0])
			vName := trimASCII(parts[1])
			if u, okU := nodeMap[uName]; okU {
				if v, okV := nodeMap[vName]; okV && len(edges) < opt.MaxEdges {
					edges = append(edges, graphEdgeInput{From: u, To: v, Style: LineSolid, ArrowEnd: arrowEnd})
				}
			}
			continue
		}
		// Space-separated tokens on one row (preserving quoted labels).
		for _, tok := range splitRespectingQuotes(s) {
			tok = trimASCII(tok)
			if tok == "" {
				continue
			}
			if eqFoldASCII(tok, "space") || hasPrefixFoldASCII(tok, "space:") {
				span := 1
				if idx := strings.IndexByte(tok, ':'); idx > 0 {
					if n, err := strconv.Atoi(tok[idx+1:]); err == nil && n >= 1 {
						span = n
					}
				}
				addCell("", "", span, true)
				continue
			}
			// Optional trailing :span
			span := 1
			if colIdx := strings.LastIndexByte(tok, ':'); colIdx > 0 && !strings.Contains(tok[colIdx:], "]") && !strings.Contains(tok[colIdx:], ")") {
				if n, err := strconv.Atoi(tok[colIdx+1:]); err == nil && n >= 1 {
					span = n
					tok = tok[:colIdx]
				}
			}
			id, lbl := parseIDAndLabel(tok)
			addCell(id, lbl, span, false)
		}
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(cells) == 0 {
		return &SceneGraph{
			Kind: DiagramBlock, Title: title,
			Width: pad*2 + 220, Height: pad*2 + 80,
			Diagnostics: diags, Degraded: degraded,
		}
	}
	if cols <= 0 {
		cols = 3
		if len(cells) < 3 {
			cols = len(cells)
		}
	}

	// Place cells sequentially onto rows of width `cols`
	r, c := 0, 0
	for i := range cells {
		sp := cells[i].span
		if sp > cols {
			sp = cols
		}
		if c+sp > cols {
			r++
			c = 0
		}
		cells[i].row = r
		cells[i].col = c
		cells[i].span = sp
		c += sp
		if c >= cols {
			r++
			c = 0
		}
	}
	nRows := r
	if c > 0 {
		nRows++
	}

	cellW := float32(126)
	cellH := float32(48)
	gap := float32(16)
	titleH := float32(0)
	if title != "" {
		titleH = 28
	}

	sceneW := pad*2 + float32(cols)*cellW + float32(cols-1)*gap
	sceneH := pad*2 + titleH + float32(nRows)*cellH + float32(maxInt(0, nRows-1))*gap

	sg := &SceneGraph{
		Kind:        DiagramBlock,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Primitives:  make([]Primitive, 0, len(cells)*2+len(edges)*2+2),
		Diagnostics: diags,
		Degraded:    degraded,
	}

	cellRect := make([]Rect, len(cells))
	cellNodeIdx := make([]int, len(cells))
	for i := range cellNodeIdx {
		cellNodeIdx[i] = -1
	}

	// Layer 2: Edges between blocks
	for i, cl := range cells {
		x := pad + float32(cl.col)*(cellW+gap)
		y := pad + titleH + float32(cl.row)*(cellH+gap)
		w := float32(cl.span)*cellW + float32(cl.span-1)*gap
		cellRect[i] = Rect{X: x, Y: y, W: w, H: cellH}
	}
	for ei, e := range edges {
		a, b := cellRect[e.From], cellRect[e.To]
		p0 := clipPointToShape(a, ShapeRounded, Point{X: b.X + b.W*0.5, Y: b.Y + b.H*0.5})
		p1 := clipPointToShape(b, ShapeRounded, Point{X: a.X + a.W*0.5, Y: a.Y + a.H*0.5})
		dx := p1.X - p0.X
		dy := p1.Y - p0.Y
		d := float32(1)
		if dist := float32(sqrt64(float64(dx*dx + dy*dy))); dist > 1e-4 {
			d = dist
		}
		ux, uy := dx/d, dy/d
		sg.Edges = append(sg.Edges, Edge{
			From: cells[e.From].id, To: cells[e.To].id,
			FromIndex: e.From, ToIndex: e.To, Style: e.Style, ArrowEnd: e.ArrowEnd,
			Points: []Point{p0, p1},
		})
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: ei,
			X: p0.X, Y: p0.Y, X2: p1.X, Y2: p1.Y,
			Stroke: RoleEdge, StrokeWidth: 1.5,
		})
		if e.ArrowEnd != ArrowNone {
			appendArrowhead(&sg.Primitives, p1, ux, uy, e.ArrowEnd, ei, RoleEdge, "")
		}
	}

	// Layer 3 & 4: Block cards & labels
	for i, cl := range cells {
		if cl.isSpace {
			continue
		}
		b := cellRect[i]
		nIdx := len(sg.Nodes)
		cellNodeIdx[i] = nIdx
		sg.Nodes = append(sg.Nodes, Node{ID: cl.id, Label: cl.label, Shape: ShapeRounded, Bounds: b, Fill: RoleSurface, Stroke: RoleBorder})
		sg.NodeBounds = append(sg.NodeBounds, NodeHitBox{NodeIndex: nIdx, ID: cl.id, Label: cl.label, Bounds: b})
		emitNodeShape(&sg.Primitives, nIdx, cl.id, b, ShapeRounded, cl.label, fontSize-0.5, false, RoleSurface, RoleBorder, RoleText, "", "", "", opt.Measure)
	}
	if title != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: sceneW * 0.5, Y: pad + 8, Text: title,
			FontSize: fontSize + 2, LineHeight: (fontSize + 2) * 1.35,
			Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}

	sg.EdgeLinks = buildAdjacency(len(sg.Nodes), sg.Edges)
	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

func splitRespectingQuotes(s string) []string {
	var out []string
	start := 0
	inQ := false
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' && (i == 0 || s[i-1] != '\\') {
			inQ = !inQ
		} else if !inQ {
			switch c {
			case '[', '(', '{':
				depth++
			case ']', ')', '}':
				if depth > 0 {
					depth--
				}
			case ' ', '\t':
				if depth == 0 {
					if i > start {
						out = append(out, s[start:i])
					}
					start = i + 1
				}
			}
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func sqrt64(x float64) float64 {
	if x <= 0 {
		return 0
	}
	z := x
	for i := 0; i < 8; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}
