package mermaid

import (
	"strconv"
	"strings"
)

type kanbanCard struct {
	id    string
	title string
	meta  string
}

type kanbanColumn struct {
	id    string
	title string
	cards []kanbanCard
}

// compileKanban compiles `kanban` indentation-based multi-column boards.
func compileKanban(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		cols     []kanbanColumn
		baseInd  = -1
		nodeCnt  int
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
		if nodeCnt >= opt.MaxNodes {
			degraded = true
			continue
		}
		ind := countIndent(ln.raw)
		if baseInd < 0 || ind <= baseInd {
			if baseInd < 0 {
				baseInd = ind
			}
			id, lbl := parseIDAndLabel(s)
			cols = append(cols, kanbanColumn{id: id, title: lbl})
			nodeCnt++
		} else if len(cols) > 0 {
			meta := ""
			cardBody := s
			if idx := strings.Index(s, "@{"); idx >= 0 {
				if end := strings.IndexByte(s[idx:], '}'); end > 0 {
					meta = trimASCII(s[idx+2 : idx+end])
					cardBody = trimASCII(s[:idx])
				}
			}
			id, lbl := parseIDAndLabel(cardBody)
			cols[len(cols)-1].cards = append(cols[len(cols)-1].cards, kanbanCard{
				id: id, title: lbl, meta: meta,
			})
			nodeCnt++
		}
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(cols) == 0 {
		return &SceneGraph{
			Kind: DiagramKanban, Title: title,
			Width: pad*2 + 220, Height: pad*2 + 80,
			Diagnostics: diags, Degraded: degraded,
		}
	}

	colW := float32(176)
	colGap := float32(16)
	colPad := float32(10)
	headH := float32(32)
	cardGap := float32(8)

	// Compute max column height
	colHeights := make([]float32, len(cols))
	maxColH := float32(100)
	cardHeights := make([][]float32, len(cols))
	for ci, c := range cols {
		h := headH + colPad
		chs := make([]float32, len(c.cards))
		for ki, cd := range c.cards {
			wrapped := WrapText(cd.title, colW-colPad*2-18, fontSize-1, false, opt.Measure)
			ch := float32(len(wrapped))*(fontSize-1)*1.38 + 18
			if cd.meta != "" {
				ch += 14
			}
			chs[ki] = max32(38, ch)
			h += chs[ki] + cardGap
		}
		cardHeights[ci] = chs
		colHeights[ci] = h + colPad*0.5
		if colHeights[ci] > maxColH {
			maxColH = colHeights[ci]
		}
	}

	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	sceneW := pad*2 + float32(len(cols))*colW + float32(len(cols)-1)*colGap
	sceneH := pad*2 + titleH + maxColH

	sg := &SceneGraph{
		Kind:        DiagramKanban,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Primitives:  make([]Primitive, 0, nodeCnt*3+4),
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

	topY := pad + titleH
	for ci, c := range cols {
		x := pad + float32(ci)*(colW+colGap)
		role := SeriesRole(ci)
		sg.Subgraphs = append(sg.Subgraphs, Subgraph{
			ID: c.id, Label: c.title, Bounds: Rect{X: x, Y: topY, W: colW, H: maxColH},
		})
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimRect, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
				X: x, Y: topY, W: colW, H: maxColH, Rx: 10, Ry: 10,
				Fill: RoleSubgraphFill, Stroke: RoleBorder, StrokeWidth: 1.0,
			},
			Primitive{
				Kind: PrimRect, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
				X: x + colPad, Y: topY + 10, W: 8, H: 8, Rx: 4, Ry: 4,
				Fill: role, Stroke: RoleNone,
			},
			Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
				X: x + colPad + 14, Y: topY + 14, Text: c.title + " (" + strconv.Itoa(len(c.cards)) + ")",
				FontSize: fontSize - 1, LineHeight: (fontSize - 1) * 1.3,
				Bold: true, Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleText,
			},
		)

		cy := topY + headH + colPad
		for ki, cd := range c.cards {
			ch := cardHeights[ci][ki]
			cb := Rect{X: x + colPad, Y: cy, W: colW - colPad*2, H: ch}
			nodeIdx := len(sg.Nodes)
			sg.Nodes = append(sg.Nodes, Node{ID: cd.id, Label: cd.title, Shape: ShapeRect, Bounds: cb, Fill: RoleSurface, Stroke: RoleBorder, Subgraph: c.id})
			sg.NodeBounds = append(sg.NodeBounds, NodeHitBox{NodeIndex: nodeIdx, ID: cd.id, Label: cd.title, Bounds: cb})
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimRect, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: cd.id,
				X: cb.X, Y: cb.Y, W: cb.W, H: cb.H, Rx: 7, Ry: 7,
				Fill: RoleSurface, Stroke: RoleBorder, StrokeWidth: 1.1,
			})
			lines := WrapText(cd.title, cb.W-18, fontSize-1, false, opt.Measure)
			textY := cb.Y + cb.H*0.5
			if cd.meta != "" {
				textY -= 7
			}
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: cd.id,
				X: cb.X + 10, Y: textY, Text: cd.title, Lines: lines,
				FontSize: fontSize - 1, LineHeight: (fontSize - 1) * 1.38,
				Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleText,
			})
			if cd.meta != "" {
				sg.Primitives = append(sg.Primitives, Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: cd.id,
					X: cb.X + 10, Y: cb.Y + cb.H - 11, Text: cd.meta,
					FontSize: fontSize - 2.5, LineHeight: (fontSize - 2.5) * 1.2,
					Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleTextMuted,
				})
			}
			cy += ch + cardGap
		}
	}

	sortPrimitivesByLayer(sg.Primitives)
	return sg
}
