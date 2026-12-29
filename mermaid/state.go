package mermaid

import (
	"strconv"
	"strings"
)

type stateNodeInfo struct {
	id          string
	label       string
	descLines   []string
	shape       NodeShape
	subgraphIdx int
}

func compileState(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	dir := DirTD
	var (
		nodes     []stateNodeInfo
		nodeMap   = make(map[string]int, 16)
		edges     []graphEdgeInput
		subgraphs []graphSubgraphInput
		sgStack   []int
		diags     []Diagnostic
		degraded  bool
		startSeq  int
		endSeq    int
		noteSeq   int
	)

	curSubgraph := func() int {
		if len(sgStack) == 0 {
			return -1
		}
		return sgStack[len(sgStack)-1]
	}

	ensureState := func(id, label string, shape NodeShape, lineNum int) int {
		if idx, ok := nodeMap[id]; ok {
			if label != "" && label != id {
				nodes[idx].label = label
			}
			if shape != ShapeRounded {
				nodes[idx].shape = shape
			}
			if nodes[idx].subgraphIdx < 0 && curSubgraph() >= 0 {
				nodes[idx].subgraphIdx = curSubgraph()
			}
			return idx
		}
		if len(nodes) >= opt.MaxNodes {
			if !degraded {
				degraded = true
				diags = append(diags, Diagnostic{
					Line: lineNum, Severity: DiagWarning,
					Message: "状态数量超过安全上限（" + strconv.Itoa(opt.MaxNodes) + "）",
				})
			}
			return -1
		}
		lbl := label
		if lbl == "" && shape != ShapeStartDot && shape != ShapeEndDot && shape != ShapeBar {
			lbl = id
		}
		idx := len(nodes)
		nodes = append(nodes, stateNodeInfo{
			id:          id,
			label:       lbl,
			shape:       shape,
			subgraphIdx: curSubgraph(),
		})
		nodeMap[id] = idx
		return idx
	}

	makeStarNode := func(isStart bool, lineNum int) int {
		sg := curSubgraph()
		var key string
		if isStart {
			// Share one start dot per composite scope
			key = "__start_" + strconv.Itoa(sg)
			if idx, ok := nodeMap[key]; ok {
				return idx
			}
			startSeq++
			return ensureState(key, "", ShapeStartDot, lineNum)
		}
		key = "__end_" + strconv.Itoa(sg)
		if idx, ok := nodeMap[key]; ok {
			return idx
		}
		endSeq++
		return ensureState(key, "", ShapeEndDot, lineNum)
	}

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		low := strings.ToLower(s)

		if strings.HasPrefix(low, "direction ") {
			if len(sgStack) == 0 {
				if d, ok := parseDirectionToken(s[len("direction "):]); ok {
					dir = d
				}
			}
			continue
		}

		// Close composite state `}`
		if s == "}" {
			if len(sgStack) > 0 {
				sgStack = sgStack[:len(sgStack)-1]
			}
			continue
		}

		// Composite state start: `state "Label" as S1 {` or `state S1 {`
		if strings.HasPrefix(low, "state ") && strings.HasSuffix(s, "{") {
			if len(sgStack) >= opt.MaxDepth {
				diags = append(diags, Diagnostic{
					Line: ln.num, Severity: DiagWarning,
					Message: "复合状态嵌套超过上限（" + strconv.Itoa(opt.MaxDepth) + "）",
				})
				continue
			}
			inner := strings.TrimSpace(s[len("state ") : len(s)-1])
			id, lbl := parseStateAlias(inner)
			if id == "" {
				id = "composite_" + strconv.Itoa(len(subgraphs))
			}
			if lbl == "" {
				lbl = id
			}
			sgIdx := len(subgraphs)
			subgraphs = append(subgraphs, graphSubgraphInput{
				ID:        id,
				Label:     lbl,
				ParentIdx: curSubgraph(),
				Depth:     len(sgStack),
			})
			sgStack = append(sgStack, sgIdx)
			continue
		}

		// State stereotype: `state S1 <<choice>>` / `<<fork>>` / `<<join>>`
		if strings.HasPrefix(low, "state ") {
			rest := strings.TrimSpace(s[len("state "):])
			if strings.Contains(low, "<<choice>>") {
				id := strings.TrimSpace(strings.Split(rest, "<<")[0])
				ensureState(id, "", ShapeDiamond, ln.num)
				continue
			}
			if strings.Contains(low, "<<fork>>") || strings.Contains(low, "<<join>>") {
				id := strings.TrimSpace(strings.Split(rest, "<<")[0])
				ensureState(id, "", ShapeBar, ln.num)
				continue
			}
			// `state "Description" as S1`
			id, lbl := parseStateAlias(rest)
			if id != "" {
				ensureState(id, lbl, ShapeRounded, ln.num)
			}
			continue
		}

		// Single-line note: `note right of S1 : text` or `note left of S1 : text`
		if strings.HasPrefix(low, "note ") {
			if colon := strings.IndexByte(s, ':'); colon > 0 {
				head := strings.TrimSpace(s[len("note "):colon])
				text := SanitizeLabel(s[colon+1:])
				targetID := ""
				hl := strings.ToLower(head)
				if strings.HasPrefix(hl, "right of ") {
					targetID = strings.TrimSpace(head[len("right of "):])
				} else if strings.HasPrefix(hl, "left of ") {
					targetID = strings.TrimSpace(head[len("left of "):])
				}
				if targetID != "" && text != "" {
					noteSeq++
					nid := "__note_" + strconv.Itoa(noteSeq)
					nIdx := ensureState(nid, text, ShapeNote, ln.num)
					tIdx := ensureState(targetID, targetID, ShapeRounded, ln.num)
					if nIdx >= 0 && tIdx >= 0 {
						edges = append(edges, graphEdgeInput{
							From: tIdx, To: nIdx, Style: LineDashed, ArrowEnd: ArrowNone,
						})
					}
				}
			}
			continue
		}

		// Skip `end note` or `classDef`/`class`
		if low == "end note" || strings.HasPrefix(low, "classdef ") || strings.HasPrefix(low, "class ") || s == "--" {
			continue
		}

		// Transition: `A --> B : label` or `A -> B`
		if arrowIdx, arrowLen := findStateArrow(s); arrowIdx > 0 {
			fromRaw := strings.TrimSpace(s[:arrowIdx])
			right := strings.TrimSpace(s[arrowIdx+arrowLen:])
			toRaw := right
			edgeLbl := ""
			if colon := strings.IndexByte(right, ':'); colon >= 0 {
				toRaw = strings.TrimSpace(right[:colon])
				edgeLbl = SanitizeLabel(right[colon+1:])
			}
			var u, v int
			if fromRaw == "[*]" {
				u = makeStarNode(true, ln.num)
			} else {
				u = ensureState(fromRaw, fromRaw, ShapeRounded, ln.num)
			}
			if toRaw == "[*]" {
				v = makeStarNode(false, ln.num)
			} else {
				v = ensureState(toRaw, toRaw, ShapeRounded, ln.num)
			}
			if u >= 0 && v >= 0 && len(edges) < opt.MaxEdges {
				edges = append(edges, graphEdgeInput{
					From:     u,
					To:       v,
					Label:    edgeLbl,
					Style:    LineSolid,
					ArrowEnd: ArrowFilled,
				})
			}
			continue
		}

		// State description line: `S1 : Description`
		if colon := strings.IndexByte(s, ':'); colon > 0 {
			id := strings.TrimSpace(s[:colon])
			desc := SanitizeLabel(s[colon+1:])
			if id != "" && !strings.ContainsAny(id, " \t") {
				idx := ensureState(id, id, ShapeRounded, ln.num)
				if idx >= 0 && desc != "" {
					nodes[idx].descLines = append(nodes[idx].descLines, desc)
				}
				continue
			}
		}

		diags = append(diags, Diagnostic{
			Line: ln.num, Severity: DiagWarning,
			Message: "无法识别的状态图语句：" + truncateDiag(s, 40),
		})
	}

	gNodes := make([]graphNodeInput, len(nodes))
	for i, nd := range nodes {
		lbl := nd.label
		if len(nd.descLines) > 0 {
			lbl = nd.label + "\n" + strings.Join(nd.descLines, "\n")
		}
		var nw, nh float32
		switch nd.shape {
		case ShapeStartDot:
			nw, nh = 16, 16
		case ShapeEndDot:
			nw, nh = 22, 22
		case ShapeBar:
			if dir == DirLR || dir == DirRL {
				nw, nh = 8, 56
			} else {
				nw, nh = 68, 8
			}
		case ShapeDiamond:
			nw, nh = 30, 30
		default:
			nw, nh = measureFlowNode(lbl, nd.shape, opt.FontSize, opt.Measure)
		}
		fill, stroke := RoleSurface, RoleBorder
		if nd.shape == ShapeNote {
			fill, stroke = RoleNoteFill, RoleNoteBorder
		}
		gNodes[i] = graphNodeInput{
			ID:          nd.id,
			Label:       lbl,
			Shape:       nd.shape,
			Width:       nw,
			Height:      nh,
			SubgraphIdx: nd.subgraphIdx,
			Fill:        fill,
			Stroke:      stroke,
			TextRole:    RoleText,
		}
	}

	effDir, flipped := applyAutoDirection(dir, opt)
	cfg := graphLayoutConfig{
		Direction:    effDir,
		RankSep:      52,
		NodeSep:      34,
		SubgraphPad:  18,
		SubgraphHead: 28,
		Padding:      opt.Padding,
		FontSize:     opt.FontSize,
		Measure:      opt.Measure,
	}
	res := layoutSugiyama(gNodes, edges, subgraphs, cfg)
	sg := buildGraphSceneGraph(DiagramState, title, gNodes, edges, subgraphs, res, cfg, diags)
	sg.EffectiveDirection = effDir
	sg.AutoFlipped = flipped
	sg.Degraded = degraded
	return sg
}

func parseStateAlias(s string) (id, label string) {
	low := strings.ToLower(s)
	if idx := strings.Index(low, " as "); idx > 0 {
		label = SanitizeLabel(s[:idx])
		id = strings.TrimSpace(s[idx+4:])
		return id, label
	}
	id = strings.TrimSpace(s)
	return id, SanitizeLabel(id)
}

func findStateArrow(s string) (idx, length int) {
	if i := strings.Index(s, "-->"); i > 0 {
		return i, 3
	}
	if i := strings.Index(s, "->"); i > 0 {
		return i, 2
	}
	return -1, 0
}
