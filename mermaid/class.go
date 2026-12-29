package mermaid

import (
	"strconv"
	"strings"
)

type classEntity struct {
	name       string
	stereotype string
	fields     []string
	methods    []string
}

func compileClass(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	dir := DirTD
	var (
		classes   []classEntity
		classMap  = make(map[string]int, 12)
		edges     []graphEdgeInput
		diags     []Diagnostic
		curClass  = -1
		degraded  bool
	)

	ensureClass := func(name string, lineNum int) int {
		name = strings.TrimSpace(name)
		if name == "" {
			return -1
		}
		if idx, ok := classMap[name]; ok {
			return idx
		}
		if len(classes) >= opt.MaxNodes {
			if !degraded {
				degraded = true
				diags = append(diags, Diagnostic{
					Line: lineNum, Severity: DiagWarning,
					Message: "类图实体超过安全上限（" + strconv.Itoa(opt.MaxNodes) + "）",
				})
			}
			return -1
		}
		idx := len(classes)
		classes = append(classes, classEntity{name: name})
		classMap[name] = idx
		return idx
	}

	addMember := func(idx int, raw string) {
		m := strings.TrimSpace(raw)
		if m == "" {
			return
		}
		if strings.HasPrefix(m, "<<") && strings.HasSuffix(m, ">>") {
			classes[idx].stereotype = m
			return
		}
		if strings.ContainsRune(m, '(') {
			classes[idx].methods = append(classes[idx].methods, m)
		} else {
			classes[idx].fields = append(classes[idx].fields, m)
		}
	}

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		low := strings.ToLower(s)

		if curClass >= 0 {
			if s == "}" {
				curClass = -1
				continue
			}
			addMember(curClass, s)
			continue
		}

		if strings.HasPrefix(low, "direction ") {
			if d, ok := parseDirectionToken(s[len("direction "):]); ok {
				dir = d
			}
			continue
		}
		if strings.HasPrefix(low, "namespace ") || s == "}" || strings.HasPrefix(low, "note ") || strings.HasPrefix(low, "style ") || strings.HasPrefix(low, "classdef ") {
			continue
		}

		// `class Name {` or `class Name`
		if strings.HasPrefix(low, "class ") {
			rest := strings.TrimSpace(s[len("class "):])
			openBrace := strings.HasSuffix(rest, "{")
			if openBrace {
				rest = strings.TrimSpace(rest[:len(rest)-1])
			}
			// Optional `~T~` generic or `["Label"]`
			name := strings.Fields(rest)[0]
			idx := ensureClass(name, ln.num)
			if openBrace && idx >= 0 {
				curClass = idx
			}
			continue
		}

		// Relationship line: `A <|-- B : label`
		if from, to, style, aStart, aEnd, lbl, ok := parseClassRelation(s); ok {
			u := ensureClass(from, ln.num)
			v := ensureClass(to, ln.num)
			if u >= 0 && v >= 0 && len(edges) < opt.MaxEdges {
				edges = append(edges, graphEdgeInput{
					From: u, To: v, Label: lbl, Style: style, ArrowStart: aStart, ArrowEnd: aEnd,
				})
			}
			continue
		}

		// Inline member: `ClassName : +int age`
		if colon := strings.IndexByte(s, ':'); colon > 0 {
			name := strings.TrimSpace(s[:colon])
			member := strings.TrimSpace(s[colon+1:])
			if !strings.ContainsAny(name, " \t") {
				idx := ensureClass(name, ln.num)
				if idx >= 0 {
					addMember(idx, member)
				}
				continue
			}
		}
	}

	// Measure 3-compartment UML cards
	fontSize := opt.FontSize
	memberFS := fontSize - 1.5
	lineH := memberFS * 1.42
	gNodes := make([]graphNodeInput, len(classes))
	for i, c := range classes {
		maxW, _ := opt.Measure(c.name, fontSize, true)
		if c.stereotype != "" {
			sw, _ := opt.Measure(c.stereotype, memberFS, false)
			maxW = max32(maxW, sw)
		}
		for _, f := range c.fields {
			fw, _ := opt.Measure(f, memberFS, false)
			maxW = max32(maxW, fw)
		}
		for _, m := range c.methods {
			mw, _ := opt.Measure(m, memberFS, false)
			maxW = max32(maxW, mw)
		}
		w := max32(116, maxW+28)
		headH := float32(34)
		if c.stereotype != "" {
			headH = 46
		}
		bodyH := float32(0)
		if len(c.fields) > 0 {
			bodyH += float32(len(c.fields))*lineH + 12
		}
		if len(c.methods) > 0 {
			bodyH += float32(len(c.methods))*lineH + 12
		}
		gNodes[i] = graphNodeInput{
			ID:          c.name,
			Label:       c.name,
			Shape:       ShapeRect,
			Width:       w,
			Height:      headH + bodyH,
			SubgraphIdx: -1,
			Fill:        RoleSurface,
			Stroke:      RoleBorder,
			TextRole:    RoleText,
		}
	}

	effDir, flipped := applyAutoDirection(dir, opt)
	cfg := graphLayoutConfig{
		Direction: effDir,
		RankSep:   60,
		NodeSep:   38,
		Padding:   opt.Padding,
		FontSize:  fontSize,
		Measure:   opt.Measure,
	}
	res := layoutSugiyama(gNodes, edges, nil, cfg)

	// Build SceneGraph with custom 3-compartment UML card rendering
	sg := &SceneGraph{
		Kind:               DiagramClass,
		Title:              title,
		Width:              res.Width,
		Height:             res.Height,
		EffectiveDirection: effDir,
		AutoFlipped:        flipped,
		Nodes:              make([]Node, len(classes)),
		Edges:              make([]Edge, len(edges)),
		NodeBounds:         make([]NodeHitBox, len(classes)),
		Primitives:         make([]Primitive, 0, len(classes)*6+len(edges)*3),
		Diagnostics:        diags,
		Degraded:           degraded,
	}

	// Emit edges
	for i, e := range edges {
		pts := res.EdgePaths[i]
		sg.Edges[i] = Edge{
			From: classes[e.From].name, To: classes[e.To].name,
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

	// Emit 3-compartment class cards
	for i, c := range classes {
		r := res.NodeRects[i]
		sg.Nodes[i] = Node{ID: c.name, Label: c.name, Shape: ShapeRect, Bounds: r, Fill: RoleSurface, Stroke: RoleBorder}
		sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: c.name, Label: c.name, Bounds: r}

		// Card shell
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimRect, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.name,
			X: r.X, Y: r.Y, W: r.W, H: r.H, Rx: 8, Ry: 8,
			Fill: RoleSurface, Stroke: RoleBorder, StrokeWidth: 1.4,
		})

		headH := float32(34)
		if c.stereotype != "" {
			headH = 46
		}
		// Subtle tinted header strip
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimRect, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.name,
			X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: headH - 1, Rx: 7, Ry: 7,
			Fill: RoleSubgraphFill, Stroke: RoleNone,
		})
		if c.stereotype != "" {
			sg.Primitives = append(sg.Primitives,
				Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: c.name,
					X: r.X + r.W*0.5, Y: r.Y + 14, Text: c.stereotype, Lines: []string{c.stereotype},
					FontSize: memberFS - 0.5, LineHeight: lineH, Italic: true,
					Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleTextMuted,
				},
				Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: c.name,
					X: r.X + r.W*0.5, Y: r.Y + 31, Text: c.name, Lines: []string{c.name},
					FontSize: fontSize, LineHeight: fontSize * 1.35, Bold: true,
					Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
				},
			)
		} else {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: c.name,
				X: r.X + r.W*0.5, Y: r.Y + headH*0.5, Text: c.name, Lines: []string{c.name},
				FontSize: fontSize, LineHeight: fontSize * 1.35, Bold: true,
				Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
			})
		}

		curY := r.Y + headH
		if len(c.fields) > 0 {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimLine, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.name,
				X: r.X, Y: curY, X2: r.X + r.W, Y2: curY, Stroke: RoleBorder, StrokeWidth: 1.0,
			})
			curY += 6
			for _, f := range c.fields {
				sg.Primitives = append(sg.Primitives, Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: c.name,
					X: r.X + 12, Y: curY + lineH*0.5, Text: f, Lines: []string{f},
					FontSize: memberFS, LineHeight: lineH, Monospace: true,
					Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleText,
				})
				curY += lineH
			}
			curY += 6
		}
		if len(c.methods) > 0 {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimLine, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.name,
				X: r.X, Y: curY, X2: r.X + r.W, Y2: curY, Stroke: RoleBorder, StrokeWidth: 1.0,
			})
			curY += 6
			for _, m := range c.methods {
				sg.Primitives = append(sg.Primitives, Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: c.name,
					X: r.X + 12, Y: curY + lineH*0.5, Text: m, Lines: []string{m},
					FontSize: memberFS, LineHeight: lineH, Monospace: true,
					Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleText,
				})
				curY += lineH
			}
		}
	}

	sg.EdgeLinks = buildAdjacency(len(classes), sg.Edges)
	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

type classRelOp struct {
	op         string
	style      LineStyle
	arrowStart ArrowType
	arrowEnd   ArrowType
}

var classRelOps = []classRelOp{
	{"<|--", LineSolid, ArrowHollowTriangle, ArrowNone},
	{"--|>", LineSolid, ArrowNone, ArrowHollowTriangle},
	{"<|..", LineDashed, ArrowHollowTriangle, ArrowNone},
	{"..|>", LineDashed, ArrowNone, ArrowHollowTriangle},
	{"*--", LineSolid, ArrowFilledDiamond, ArrowNone},
	{"--*", LineSolid, ArrowNone, ArrowFilledDiamond},
	{"o--", LineSolid, ArrowHollowDiamond, ArrowNone},
	{"--o", LineSolid, ArrowNone, ArrowHollowDiamond},
	{"-->", LineSolid, ArrowNone, ArrowOpen},
	{"<--", LineSolid, ArrowOpen, ArrowNone},
	{"..>", LineDashed, ArrowNone, ArrowOpen},
	{"<..", LineDashed, ArrowOpen, ArrowNone},
	{"--", LineSolid, ArrowNone, ArrowNone},
	{"..", LineDashed, ArrowNone, ArrowNone},
}

func parseClassRelation(s string) (from, to string, style LineStyle, aStart, aEnd ArrowType, label string, ok bool) {
	head := s
	if colon := strings.IndexByte(s, ':'); colon >= 0 {
		head = s[:colon]
		label = SanitizeLabel(s[colon+1:])
	}
	for _, spec := range classRelOps {
		idx := strings.Index(head, spec.op)
		if idx <= 0 {
			continue
		}
		left := stripQuotedCardinality(strings.TrimSpace(head[:idx]))
		right := stripQuotedCardinality(strings.TrimSpace(head[idx+len(spec.op):]))
		if left == "" || right == "" || strings.ContainsAny(left, " \t") || strings.ContainsAny(right, " \t") {
			continue
		}
		return left, right, spec.style, spec.arrowStart, spec.arrowEnd, label, true
	}
	return "", "", LineSolid, ArrowNone, ArrowNone, "", false
}

// stripQuotedCardinality strips optional `"1"` / `"*"` multiplicity tokens adjacent to class relation ops.
func stripQuotedCardinality(s string) string {
	// Remove leading or trailing quoted string
	if strings.HasPrefix(s, "\"") {
		if end := strings.IndexByte(s[1:], '"'); end >= 0 {
			s = strings.TrimSpace(s[end+2:])
		}
	}
	if strings.HasSuffix(s, "\"") {
		if start := strings.LastIndexByte(s[:len(s)-1], '"'); start >= 0 {
			s = strings.TrimSpace(s[:start])
		}
	}
	return strings.TrimSpace(s)
}
