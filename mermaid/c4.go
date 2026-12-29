package mermaid

import (
	"strings"
)

// compileC4 compiles C4Context / C4Container / C4Component / C4Dynamic diagrams
// onto the Sugiyama layered engine with clean C4 boundaries and typed relationships.
func compileC4(kind DiagramKind, lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		nodes     []graphNodeInput
		nodeMap   = make(map[string]int, 16)
		edges     []graphEdgeInput
		subgraphs []graphSubgraphInput
		sgStack   []int
		diags     []Diagnostic
		degraded  bool
	)

	curSG := func() int {
		if len(sgStack) == 0 {
			return -1
		}
		return sgStack[len(sgStack)-1]
	}

	addEntity := func(id, label, tech string, shape NodeShape) int {
		if id == "" {
			return -1
		}
		if idx, ok := nodeMap[id]; ok {
			return idx
		}
		if len(nodes) >= opt.MaxNodes {
			degraded = true
			return -1
		}
		fullLbl := label
		if fullLbl == "" {
			fullLbl = id
		}
		if tech != "" {
			fullLbl += "\n[" + tech + "]"
		}
		nw, nh := measureFlowNode(fullLbl, shape, opt.FontSize-0.5, opt.Measure)
		idx := len(nodes)
		nodes = append(nodes, graphNodeInput{
			ID: id, Label: fullLbl, Shape: shape,
			Width: max32(116, nw), Height: max32(52, nh),
			SubgraphIdx: curSG(), Fill: RoleSurface, Stroke: RoleBorder, TextRole: RoleText,
		})
		nodeMap[id] = idx
		return idx
	}

	for li := 1; li < len(lines); li++ {
		s := lines[li].trim
		if s == "" {
			continue
		}
		if s == "}" {
			if len(sgStack) > 0 {
				sgStack = sgStack[:len(sgStack)-1]
			}
			continue
		}
		if hasPrefixFoldASCII(s, "title ") {
			title = SanitizeLabel(s[len("title "):])
			continue
		}

		// Parse call syntax: `Keyword(arg1, arg2, ...)`
		lp := strings.IndexByte(s, '(')
		if lp <= 0 {
			continue
		}
		kw := trimASCII(s[:lp])
		rp := strings.LastIndexByte(s, ')')
		if rp <= lp {
			continue
		}
		args := parseCSVRecord(s[lp+1 : rp])
		lowKW := strings.ToLower(kw)

		if strings.Contains(lowKW, "boundary") {
			if len(sgStack) < opt.MaxDepth && len(args) >= 2 {
				idx := len(subgraphs)
				subgraphs = append(subgraphs, graphSubgraphInput{
					ID: args[0], Label: SanitizeLabel(args[1]), ParentIdx: curSG(), Depth: len(sgStack),
				})
				sgStack = append(sgStack, idx)
			}
			continue
		}

		if strings.HasPrefix(lowKW, "rel") || lowKW == "birel" {
			if len(args) >= 2 && len(edges) < opt.MaxEdges {
				u := addEntity(args[0], args[0], "", ShapeRounded)
				v := addEntity(args[1], args[1], "", ShapeRounded)
				lbl := ""
				if len(args) >= 3 {
					lbl = SanitizeLabel(args[2])
				}
				aStart := ArrowNone
				if lowKW == "birel" {
					aStart = ArrowFilled
				}
				if u >= 0 && v >= 0 {
					edges = append(edges, graphEdgeInput{
						From: u, To: v, Label: lbl, Style: LineSolid, ArrowStart: aStart, ArrowEnd: ArrowFilled,
					})
				}
			}
			continue
		}

		// Person / System / Container / Component entities
		if len(args) >= 2 {
			shape := ShapeRounded
			if strings.Contains(lowKW, "db") {
				shape = ShapeCylinder
			} else if strings.Contains(lowKW, "person") {
				shape = ShapeStadium
			}
			tech := ""
			if len(args) >= 3 && !strings.Contains(lowKW, "person") {
				tech = SanitizeLabel(args[2])
			}
			addEntity(args[0], SanitizeLabel(args[1]), tech, shape)
		}
	}

	effDir, flipped := applyAutoDirection(DirTD, opt)
	cfg := graphLayoutConfig{
		Direction: effDir, RankSep: 62, NodeSep: 38,
		SubgraphPad: 20, SubgraphHead: 30,
		Padding: opt.Padding, FontSize: opt.FontSize, Measure: opt.Measure,
	}
	res := layoutSugiyama(nodes, edges, subgraphs, cfg)
	sg := buildGraphSceneGraph(kind, title, nodes, edges, subgraphs, res, cfg, diags)
	sg.EffectiveDirection = effDir
	sg.AutoFlipped = flipped
	sg.Degraded = degraded
	return sg
}
