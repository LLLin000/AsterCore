package mermaid

import (
	"strconv"
	"strings"
)

type erAttr struct {
	typ  string
	name string
	key  string // PK, FK, UK
}

type erEntity struct {
	name  string
	attrs []erAttr
}

func compileER(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		entities  []erEntity
		entMap    = make(map[string]int, 12)
		edges     []graphEdgeInput
		diags     []Diagnostic
		curEntity = -1
		degraded  bool
	)

	ensureEntity := func(name string, lineNum int) int {
		name = strings.TrimSpace(strings.Trim(name, "\""))
		if name == "" {
			return -1
		}
		if idx, ok := entMap[name]; ok {
			return idx
		}
		if len(entities) >= opt.MaxNodes {
			if !degraded {
				degraded = true
				diags = append(diags, Diagnostic{
					Line: lineNum, Severity: DiagWarning,
					Message: "ER 图实体数量超过安全上限（" + strconv.Itoa(opt.MaxNodes) + "）",
				})
			}
			return -1
		}
		idx := len(entities)
		entities = append(entities, erEntity{name: name})
		entMap[name] = idx
		return idx
	}

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim

		if curEntity >= 0 {
			if s == "}" {
				curEntity = -1
				continue
			}
			fields := strings.Fields(s)
			if len(fields) >= 2 {
				attr := erAttr{typ: fields[0], name: fields[1]}
				if len(fields) >= 3 && !strings.HasPrefix(fields[2], "\"") {
					attr.key = strings.TrimRight(fields[2], ",")
				}
				entities[curEntity].attrs = append(entities[curEntity].attrs, attr)
			}
			continue
		}

		// Entity block: `USER {`
		if strings.HasSuffix(s, "{") && !strings.Contains(s, "--") && !strings.Contains(s, "..") {
			name := strings.TrimSpace(s[:len(s)-1])
			idx := ensureEntity(name, ln.num)
			if idx >= 0 {
				curEntity = idx
			}
			continue
		}

		// Relationship line: `CUSTOMER ||--o{ ORDER : places`
		if from, to, style, aStart, aEnd, lbl, ok := parseERRelation(s); ok {
			u := ensureEntity(from, ln.num)
			v := ensureEntity(to, ln.num)
			if u >= 0 && v >= 0 && len(edges) < opt.MaxEdges {
				edges = append(edges, graphEdgeInput{
					From: u, To: v, Label: lbl, Style: style, ArrowStart: aStart, ArrowEnd: aEnd,
				})
			}
			continue
		}
	}

	fontSize := opt.FontSize
	rowFS := fontSize - 1.5
	rowH := rowFS * 1.55
	gNodes := make([]graphNodeInput, len(entities))
	for i, ent := range entities {
		maxW, _ := opt.Measure(ent.name, fontSize, true)
		for _, a := range ent.attrs {
			line := a.typ + "  " + a.name
			if a.key != "" {
				line += "  " + a.key
			}
			aw, _ := opt.Measure(line, rowFS, false)
			if aw > maxW {
				maxW = aw
			}
		}
		w := max32(124, maxW+28)
		h := float32(34)
		if len(ent.attrs) > 0 {
			h += float32(len(ent.attrs))*rowH + 10
		}
		gNodes[i] = graphNodeInput{
			ID:          ent.name,
			Label:       ent.name,
			Shape:       ShapeRect,
			Width:       w,
			Height:      h,
			SubgraphIdx: -1,
			Fill:        RoleSurface,
			Stroke:      RoleBorder,
			TextRole:    RoleText,
		}
	}

	effDir, flipped := applyAutoDirection(DirLR, opt)
	cfg := graphLayoutConfig{
		Direction: effDir,
		RankSep:   72,
		NodeSep:   40,
		Padding:   opt.Padding,
		FontSize:  fontSize,
		Measure:   opt.Measure,
	}
	res := layoutSugiyama(gNodes, edges, nil, cfg)

	sg := &SceneGraph{
		Kind:               DiagramER,
		Title:              title,
		Width:              res.Width,
		Height:             res.Height,
		EffectiveDirection: effDir,
		AutoFlipped:        flipped,
		Nodes:              make([]Node, len(entities)),
		Edges:              make([]Edge, len(edges)),
		NodeBounds:         make([]NodeHitBox, len(entities)),
		Primitives:         make([]Primitive, 0, len(entities)*6+len(edges)*4),
		Diagnostics:        diags,
		Degraded:           degraded,
	}

	for i, e := range edges {
		pts := res.EdgePaths[i]
		sg.Edges[i] = Edge{
			From: entities[e.From].name, To: entities[e.To].name,
			FromIndex: e.From, ToIndex: e.To, Label: e.Label,
			Style: e.Style, ArrowStart: e.ArrowStart, ArrowEnd: e.ArrowEnd,
			Points: pts, IsBezier: true,
		}
		if len(pts) < 4 {
			continue
		}
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimCubicBezier, Layer: 2, NodeIndex: -1, EdgeIndex: i,
			Points: pts, Fill: RoleNone, Stroke: RoleEdge, StrokeWidth: 1.5, LineStyle: e.Style,
		})
		if e.ArrowEnd != ArrowNone {
			nPts := len(pts)
			ux, uy := cubicEndTangent(pts[nPts-4], pts[nPts-3], pts[nPts-2], pts[nPts-1])
			appendArrowhead(&sg.Primitives, pts[nPts-1], ux, uy, e.ArrowEnd, i, RoleEdge, "")
		}
		if e.ArrowStart != ArrowNone {
			ux, uy := cubicEndTangent(pts[3], pts[2], pts[1], pts[0])
			appendArrowhead(&sg.Primitives, pts[0], ux, uy, e.ArrowStart, i, RoleEdge, "")
		}
		if e.Label != "" {
			emitEdgeLabel(&sg.Primitives, &sg.Labels, res.EdgeLabelPts[i], e.Label, fontSize-1.5, i, opt.Measure)
		}
	}

	for i, ent := range entities {
		r := res.NodeRects[i]
		sg.Nodes[i] = Node{ID: ent.name, Label: ent.name, Shape: ShapeRect, Bounds: r, Fill: RoleSurface, Stroke: RoleBorder}
		sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: ent.name, Label: ent.name, Bounds: r}

		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimRect, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: ent.name,
				X: r.X, Y: r.Y, W: r.W, H: r.H, Rx: 8, Ry: 8,
				Fill: RoleSurface, Stroke: RoleBorder, StrokeWidth: 1.4,
			},
			Primitive{
				Kind: PrimRect, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: ent.name,
				X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: 33, Rx: 7, Ry: 7,
				Fill: RoleSubgraphFill, Stroke: RoleNone,
			},
			Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: ent.name,
				X: r.X + r.W*0.5, Y: r.Y + 17, Text: ent.name, Lines: []string{ent.name},
				FontSize: fontSize, LineHeight: fontSize * 1.35, Bold: true,
				Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
			},
		)

		if len(ent.attrs) > 0 {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimLine, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: ent.name,
				X: r.X, Y: r.Y + 34, X2: r.X + r.W, Y2: r.Y + 34, Stroke: RoleBorder, StrokeWidth: 1.0,
			})
			curY := r.Y + 39
			for _, a := range ent.attrs {
				cy := curY + rowH*0.5
				sg.Primitives = append(sg.Primitives,
					Primitive{
						Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: ent.name,
						X: r.X + 10, Y: cy, Text: a.typ, Lines: []string{a.typ},
						FontSize: rowFS, LineHeight: rowH, Monospace: true,
						Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleTextMuted,
					},
					Primitive{
						Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: ent.name,
						X: r.X + r.W*0.5, Y: cy, Text: a.name, Lines: []string{a.name},
						FontSize: rowFS, LineHeight: rowH,
						Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
					},
				)
				if a.key != "" {
					sg.Primitives = append(sg.Primitives, Primitive{
						Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: ent.name,
						X: r.X + r.W - 10, Y: cy, Text: a.key, Lines: []string{a.key},
						FontSize: rowFS - 0.5, LineHeight: rowH, Bold: true,
						Align: AlignRight, Baseline: BaselineMiddle, Fill: RolePrimary,
					})
				}
				curY += rowH
			}
		}
	}

	sg.EdgeLinks = buildAdjacency(len(entities), sg.Edges)
	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

func parseERRelation(s string) (from, to string, style LineStyle, aStart, aEnd ArrowType, label string, ok bool) {
	head := s
	if colon := strings.IndexByte(s, ':'); colon >= 0 {
		head = s[:colon]
		label = SanitizeLabel(s[colon+1:])
	}
	// Find `--` or `..` connector core
	var coreIdx int
	style = LineSolid
	if idx := strings.Index(head, "--"); idx > 0 {
		coreIdx = idx
	} else if idx := strings.Index(head, ".."); idx > 0 {
		coreIdx = idx
		style = LineDashed
	} else {
		return "", "", LineSolid, ArrowNone, ArrowNone, "", false
	}

	leftPart := strings.TrimSpace(head[:coreIdx])
	rightPart := strings.TrimSpace(head[coreIdx+2:])
	if len(leftPart) < 2 || len(rightPart) < 2 {
		return "", "", LineSolid, ArrowNone, ArrowNone, "", false
	}

	// Extract 2-char cardinality symbols adjacent to `--` / `..`
	lSym := leftPart[len(leftPart)-2:]
	rSym := rightPart[:2]
	aStart, okL := parseERCard(lSym)
	aEnd, okR := parseERCard(rSym)
	if !okL || !okR {
		return "", "", LineSolid, ArrowNone, ArrowNone, "", false
	}
	from = strings.TrimSpace(leftPart[:len(leftPart)-2])
	to = strings.TrimSpace(rightPart[2:])
	if from == "" || to == "" {
		return "", "", LineSolid, ArrowNone, ArrowNone, "", false
	}
	return from, to, style, aStart, aEnd, label, true
}

func parseERCard(sym string) (ArrowType, bool) {
	switch sym {
	case "||":
		return ArrowCrowOne, true
	case "|o", "o|":
		return ArrowCrowZeroOne, true
	case "}|", "|{":
		return ArrowCrowMany, true
	case "}o", "o{":
		return ArrowCrowZeroMany, true
	default:
		return ArrowNone, false
	}
}
