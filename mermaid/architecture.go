package mermaid

import (
	"strings"
)

// compileArchitecture compiles `architecture-beta` diagrams using Sugiyama layout
// with group containers (`group id(icon)[Label]`), services (`service id(icon)[Label] in grp`),
// and port-hinted connections (`A:R -- L:B`).
func compileArchitecture(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		nodes     []graphNodeInput
		nodeMap   = make(map[string]int, 16)
		edges     []graphEdgeInput
		subgraphs []graphSubgraphInput
		sgMap     = make(map[string]int, 8)
		diags     []Diagnostic
		degraded  bool
	)

	ensureGroup := func(id, label, parentID string) int {
		if idx, ok := sgMap[id]; ok {
			return idx
		}
		parentIdx := -1
		if parentID != "" {
			if p, ok := sgMap[parentID]; ok {
				parentIdx = p
			}
		}
		idx := len(subgraphs)
		subgraphs = append(subgraphs, graphSubgraphInput{ID: id, Label: label, ParentIdx: parentIdx, Depth: 0})
		sgMap[id] = idx
		return idx
	}

	ensureService := func(id, label, groupID string) int {
		if idx, ok := nodeMap[id]; ok {
			return idx
		}
		if len(nodes) >= opt.MaxNodes {
			degraded = true
			return -1
		}
		sgIdx := -1
		if groupID != "" {
			if g, ok := sgMap[groupID]; ok {
				sgIdx = g
			}
		}
		if label == "" {
			label = id
		}
		nw, nh := measureFlowNode(label, ShapeRounded, opt.FontSize, opt.Measure)
		idx := len(nodes)
		nodes = append(nodes, graphNodeInput{
			ID: id, Label: label, Shape: ShapeRounded,
			Width: max32(96, nw), Height: max32(44, nh),
			SubgraphIdx: sgIdx, Fill: RoleSurface, Stroke: RoleBorder, TextRole: RoleText,
		})
		nodeMap[id] = idx
		return idx
	}

	for li := 1; li < len(lines); li++ {
		s := lines[li].trim
		switch {
		case hasPrefixFoldASCII(s, "title "):
			title = SanitizeLabel(s[len("title "):])
		case hasPrefixFoldASCII(s, "group "):
			id, lbl, parent := parseArchDecl(s[len("group "):])
			if id != "" {
				ensureGroup(id, lbl, parent)
			}
		case hasPrefixFoldASCII(s, "service "), hasPrefixFoldASCII(s, "junction "):
			rest := s[strings.IndexByte(s, ' ')+1:]
			id, lbl, grp := parseArchDecl(rest)
			if id != "" {
				ensureService(id, lbl, grp)
			}
		default:
			// Connection: `svcA:R -- L:svcB` or `svcA:R --> L:svcB`
			sep := "--"
			aEnd := ArrowNone
			if strings.Contains(s, "-->") {
				sep = "-->"
				aEnd = ArrowFilled
			} else if !strings.Contains(s, "--") {
				continue
			}
			parts := strings.SplitN(s, sep, 2)
			uID := stripArchPort(parts[0])
			vID := stripArchPort(parts[1])
			if uID != "" && vID != "" && len(edges) < opt.MaxEdges {
				u := ensureService(uID, uID, "")
				v := ensureService(vID, vID, "")
				if u >= 0 && v >= 0 {
					edges = append(edges, graphEdgeInput{From: u, To: v, Style: LineSolid, ArrowEnd: aEnd})
				}
			}
		}
	}

	effDir, flipped := applyAutoDirection(DirLR, opt)
	cfg := graphLayoutConfig{
		Direction: effDir, RankSep: 64, NodeSep: 36,
		SubgraphPad: 18, SubgraphHead: 28,
		Padding: opt.Padding, FontSize: opt.FontSize, Measure: opt.Measure,
	}
	res := layoutSugiyama(nodes, edges, subgraphs, cfg)
	sg := buildGraphSceneGraph(DiagramArchitecture, title, nodes, edges, subgraphs, res, cfg, diags)
	sg.EffectiveDirection = effDir
	sg.AutoFlipped = flipped
	sg.Degraded = degraded
	return sg
}

func parseArchDecl(rest string) (id, label, inGroup string) {
	// Optional trailing `in group_id`
	s := trimASCII(rest)
	for i := len(s) - 4; i >= 0; i-- {
		if s[i] == ' ' && hasPrefixFoldASCII(s[i:], " in ") {
			inGroup = trimASCII(s[i+4:])
			s = trimASCII(s[:i])
			break
		}
	}
	// Strip optional `(icon)` before `[Label]`
	if lp := strings.IndexByte(s, '('); lp > 0 {
		if rp := strings.IndexByte(s[lp:], ')'); rp > 0 {
			s = s[:lp] + s[lp+rp+1:]
		}
	}
	id, label = parseIDAndLabel(s)
	return id, label, inGroup
}

func stripArchPort(tok string) string {
	s := trimASCII(tok)
	// Handle `L:id`, `id:R`, `L:id:R`
	for _, p := range strings.Split(s, ":") {
		p = trimASCII(p)
		if p != "" && p != "L" && p != "R" && p != "T" && p != "B" {
			return p
		}
	}
	return ""
}
