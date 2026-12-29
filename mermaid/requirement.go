package mermaid

import (
	"strings"
)

type reqNode struct {
	name    string
	kind    string
	details []string
}

// compileRequirement compiles `requirementDiagram` specification and traceability diagrams.
func compileRequirement(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		reqs     []reqNode
		reqMap   = make(map[string]int, 12)
		edges    []graphEdgeInput
		inBlock  = -1
		diags    []Diagnostic
		degraded bool
	)

	ensureReq := func(name, kind string) int {
		name = trimASCII(name)
		if name == "" {
			return -1
		}
		if idx, ok := reqMap[name]; ok {
			if kind != "" && reqs[idx].kind == "" {
				reqs[idx].kind = kind
			}
			return idx
		}
		if len(reqs) >= opt.MaxNodes {
			degraded = true
			return -1
		}
		idx := len(reqs)
		reqs = append(reqs, reqNode{name: name, kind: kind})
		reqMap[name] = idx
		return idx
	}

	for li := 1; li < len(lines); li++ {
		s := lines[li].trim
		if s == "" {
			continue
		}
		if inBlock >= 0 {
			if s == "}" {
				inBlock = -1
				continue
			}
			if colon := strings.IndexByte(s, ':'); colon > 0 {
				reqs[inBlock].details = append(reqs[inBlock].details, SanitizeLabel(s))
			}
			continue
		}
		if hasPrefixFoldASCII(s, "title ") {
			title = SanitizeLabel(s[len("title "):])
			continue
		}
		if strings.HasSuffix(s, "{") {
			head := trimASCII(s[:len(s)-1])
			f := strings.Fields(head)
			if len(f) >= 2 {
				inBlock = ensureReq(strings.Join(f[1:], " "), f[0])
			}
			continue
		}
		// Relation: `A - satisfies -> B` or `A <- verifies - B`
		if strings.Contains(s, "->") && strings.Contains(s, "-") {
			arrow := strings.Index(s, "->")
			left := trimASCII(s[:arrow])
			right := trimASCII(s[arrow+2:])
			if dash := strings.IndexByte(left, '-'); dash > 0 {
				src := trimASCII(left[:dash])
				rel := trimASCII(left[dash+1:])
				u := ensureReq(src, "")
				v := ensureReq(right, "")
				if u >= 0 && v >= 0 && len(edges) < opt.MaxEdges {
					edges = append(edges, graphEdgeInput{
						From: u, To: v, Label: rel, Style: LineDashed, ArrowEnd: ArrowFilled,
					})
				}
			}
		}
	}

	gNodes := make([]graphNodeInput, len(reqs))
	for i, rn := range reqs {
		lbl := rn.name
		if rn.kind != "" {
			lbl = "<<" + rn.kind + ">>\n" + rn.name
		}
		for _, d := range rn.details {
			lbl += "\n" + d
		}
		nw, nh := measureFlowNode(lbl, ShapeRect, opt.FontSize-1, opt.Measure)
		gNodes[i] = graphNodeInput{
			ID: rn.name, Label: lbl, Shape: ShapeRect,
			Width: max32(120, nw), Height: max32(48, nh),
			SubgraphIdx: -1, Fill: RoleSurface, Stroke: RoleBorder, TextRole: RoleText,
		}
	}

	effDir, flipped := applyAutoDirection(DirTD, opt)
	cfg := graphLayoutConfig{
		Direction: effDir, RankSep: 58, NodeSep: 38,
		Padding: opt.Padding, FontSize: opt.FontSize, Measure: opt.Measure,
	}
	res := layoutSugiyama(gNodes, edges, nil, cfg)
	sg := buildGraphSceneGraph(DiagramRequirement, title, gNodes, edges, nil, res, cfg, diags)
	sg.EffectiveDirection = effDir
	sg.AutoFlipped = flipped
	sg.Degraded = degraded
	return sg
}
