package mermaid

import (
	"strconv"
	"strings"
)

type gitCommitKind uint8

const (
	gitCommitNormal gitCommitKind = iota
	gitCommitHighlight
	gitCommitReverse
	gitCommitMerge
)

type gitCommit struct {
	id         string
	tag        string
	branchIdx  int
	parentIdx  int // primary parent commit (-1 if root)
	mergeFrom  int // secondary parent commit (-1 if not merge)
	kind       gitCommitKind
	col        int
}

type gitBranch struct {
	name      string
	headIdx   int
	firstCol  int
	lastCol   int
}

func compileGitGraph(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	branches := []gitBranch{{name: "main", headIdx: -1, firstCol: -1, lastCol: -1}}
	branchMap := map[string]int{"main": 0}
	curBranch := 0

	var (
		commits   []gitCommit
		commitMap = make(map[string]int, 16)
		diags     []Diagnostic
	)

	addCommit := func(id, tag string, kind gitCommitKind, mergeFrom int) {
		if len(commits) >= opt.MaxNodes {
			return
		}
		if id == "" {
			id = "c" + strconv.Itoa(len(commits)+1)
		}
		col := len(commits)
		parent := branches[curBranch].headIdx
		idx := len(commits)
		commits = append(commits, gitCommit{
			id:        id,
			tag:       tag,
			branchIdx: curBranch,
			parentIdx: parent,
			mergeFrom: mergeFrom,
			kind:      kind,
			col:       col,
		})
		commitMap[id] = idx
		branches[curBranch].headIdx = idx
		if branches[curBranch].firstCol < 0 {
			branches[curBranch].firstCol = col
		}
		branches[curBranch].lastCol = col
	}

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		low := strings.ToLower(s)

		switch {
		case low == "commit" || strings.HasPrefix(low, "commit "):
			id := extractGitAttr(s, "id:")
			tag := extractGitAttr(s, "tag:")
			typ := strings.ToUpper(extractGitAttr(s, "type:"))
			kind := gitCommitNormal
			if typ == "HIGHLIGHT" {
				kind = gitCommitHighlight
			} else if typ == "REVERSE" {
				kind = gitCommitReverse
			}
			addCommit(id, tag, kind, -1)

		case strings.HasPrefix(low, "branch "):
			name := strings.Fields(s[len("branch "):])[0]
			name = strings.Trim(name, "\"")
			if name != "" {
				if idx, ok := branchMap[name]; ok {
					curBranch = idx
				} else {
					idx := len(branches)
					branches = append(branches, gitBranch{
						name:     name,
						headIdx:  branches[curBranch].headIdx,
						firstCol: -1,
						lastCol:  -1,
					})
					branchMap[name] = idx
					curBranch = idx
				}
			}

		case strings.HasPrefix(low, "checkout ") || strings.HasPrefix(low, "switch "):
			rest := strings.TrimSpace(s[strings.IndexByte(s, ' ')+1:])
			name := strings.Trim(strings.Fields(rest)[0], "\"")
			if idx, ok := branchMap[name]; ok {
				curBranch = idx
			} else {
				diags = append(diags, Diagnostic{
					Line: ln.num, Severity: DiagWarning,
					Message: "gitGraph 中未找到分支：" + name,
				})
			}

		case strings.HasPrefix(low, "merge "):
			rest := strings.TrimSpace(s[len("merge "):])
			name := strings.Trim(strings.Fields(rest)[0], "\"")
			tag := extractGitAttr(s, "tag:")
			id := extractGitAttr(s, "id:")
			if srcIdx, ok := branchMap[name]; ok {
				addCommit(id, tag, gitCommitMerge, branches[srcIdx].headIdx)
			}

		case strings.HasPrefix(low, "cherry-pick "):
			id := extractGitAttr(s, "id:")
			tag := extractGitAttr(s, "tag:")
			if id != "" {
				addCommit(id+"'", tag, gitCommitNormal, -1)
			}
		}
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(commits) == 0 {
		return &SceneGraph{
			Kind: DiagramGitGraph, Title: title,
			Width: pad*2 + 180, Height: pad*2 + 60,
			Diagnostics: diags,
		}
	}

	// Measure left branch pill column width
	pillColW := float32(84)
	for _, br := range branches {
		bw, _ := opt.Measure(br.name, fontSize-1, true)
		if bw+28 > pillColW {
			pillColW = bw + 28
		}
	}

	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	laneGap := float32(46)
	colGap := float32(62)

	startX := pad + pillColW + 24
	startY := pad + titleH + 28

	laneY := func(b int) float32 {
		return startY + float32(b)*laneGap
	}
	commitPt := func(idx int) Point {
		c := commits[idx]
		return Point{X: startX + float32(c.col)*colGap, Y: laneY(c.branchIdx)}
	}

	sceneW := startX + float32(len(commits)-1)*colGap + 48 + pad
	sceneH := startY + float32(len(branches)-1)*laneGap + 44 + pad

	sg := &SceneGraph{
		Kind:        DiagramGitGraph,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, len(commits)),
		NodeBounds:  make([]NodeHitBox, len(commits)),
		Primitives:  make([]Primitive, 0, len(commits)*4+len(branches)*3),
		Diagnostics: diags,
	}

	if title != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: sceneW * 0.5, Y: pad + 8, Text: title, Lines: []string{title},
			FontSize: fontSize + 2, LineHeight: (fontSize + 2) * 1.35,
			Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}

	// Branch rails & left branch pills
	for bi, br := range branches {
		y := laneY(bi)
		role := SeriesRole(bi)
		bw, _ := opt.Measure(br.name, fontSize-1, true)
		pw := max32(52, bw+20)
		ph := float32(22)
		px := pad + pillColW - pw
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimStadium, Layer: 3, NodeIndex: -1, EdgeIndex: -1,
				X: px, Y: y - ph*0.5, W: pw, H: ph, Rx: ph * 0.5, Ry: ph * 0.5,
				Fill: role, Stroke: RoleNone,
			},
			Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
				X: px + pw*0.5, Y: y, Text: br.name, Lines: []string{br.name},
				FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3, Bold: true,
				Align: AlignCenter, Baseline: BaselineMiddle, Fill: RolePrimaryText,
			},
			// Subtle dashed lane guide
			Primitive{
				Kind: PrimLine, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
				X: pad + pillColW + 6, Y: y, X2: sceneW - pad, Y2: y,
				Stroke: RoleGridLine, StrokeWidth: 1.0, LineStyle: LineDashed,
			},
		)
	}

	// Commit connections (primary parent + merge parent)
	connectCommit := func(fromIdx, toIdx int, role ColorRole) {
		p0 := commitPt(fromIdx)
		p3 := commitPt(toIdx)
		edgeIdx := len(sg.Edges)
		if p0.Y == p3.Y {
			sg.Edges = append(sg.Edges, Edge{
				From: commits[fromIdx].id, To: commits[toIdx].id,
				FromIndex: fromIdx, ToIndex: toIdx, Style: LineSolid,
				Points: []Point{p0, p3},
			})
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: p0.X, Y: p0.Y, X2: p3.X, Y2: p3.Y,
				Stroke: role, StrokeWidth: 2.2,
			})
		} else {
			dx := (p3.X - p0.X) * 0.55
			pts := []Point{p0, {X: p0.X + dx, Y: p0.Y}, {X: p3.X - dx, Y: p3.Y}, p3}
			sg.Edges = append(sg.Edges, Edge{
				From: commits[fromIdx].id, To: commits[toIdx].id,
				FromIndex: fromIdx, ToIndex: toIdx, Style: LineSolid,
				Points: pts, IsBezier: true,
			})
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimCubicBezier, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				Points: pts, Fill: RoleNone, Stroke: role, StrokeWidth: 2.2,
			})
		}
	}

	for i, c := range commits {
		if c.parentIdx >= 0 {
			connectCommit(c.parentIdx, i, SeriesRole(c.branchIdx))
		}
		if c.mergeFrom >= 0 {
			connectCommit(c.mergeFrom, i, SeriesRole(commits[c.mergeFrom].branchIdx))
		}
	}

	// Commit nodes + ID labels + tag pills
	for i, c := range commits {
		pt := commitPt(i)
		role := SeriesRole(c.branchIdx)
		r := float32(7.5)
		b := Rect{X: pt.X - r, Y: pt.Y - r, W: r * 2, H: r * 2}
		sg.Nodes[i] = Node{ID: c.id, Label: c.id, Shape: ShapeCircle, Bounds: b, Fill: role}
		sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: c.id, Label: c.id, Bounds: b}

		switch c.kind {
		case gitCommitHighlight:
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimRect, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.id,
				X: pt.X - r, Y: pt.Y - r, W: r * 2, H: r * 2, Rx: 3, Ry: 3,
				Fill: role, Stroke: RoleCanvas, StrokeWidth: 1.8,
			})
		case gitCommitReverse:
			sg.Primitives = append(sg.Primitives,
				Primitive{
					Kind: PrimCircle, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.id,
					X: pt.X, Y: pt.Y, Rx: r, Ry: r, Fill: RoleSurface, Stroke: role, StrokeWidth: 2.0,
				},
				Primitive{
					Kind: PrimLine, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.id,
					X: pt.X - 4, Y: pt.Y - 4, X2: pt.X + 4, Y2: pt.Y + 4, Stroke: role, StrokeWidth: 1.6,
				},
				Primitive{
					Kind: PrimLine, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.id,
					X: pt.X - 4, Y: pt.Y + 4, X2: pt.X + 4, Y2: pt.Y - 4, Stroke: role, StrokeWidth: 1.6,
				},
			)
		case gitCommitMerge:
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimCircle, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.id,
				X: pt.X, Y: pt.Y, Rx: r + 1.5, Ry: r + 1.5, DoubleRing: true,
				Fill: RoleSurface, Stroke: role, StrokeWidth: 2.0,
			})
		default:
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimCircle, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.id,
				X: pt.X, Y: pt.Y, Rx: r, Ry: r,
				Fill: role, Stroke: RoleCanvas, StrokeWidth: 1.8,
			})
		}

		// Commit ID below dot
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: c.id,
			X: pt.X, Y: pt.Y + 18, Text: c.id, Lines: []string{c.id},
			FontSize: fontSize - 2, LineHeight: (fontSize - 2) * 1.3, Monospace: true,
			Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})

		// Optional tag badge above dot
		if c.tag != "" {
			tw, _ := opt.Measure(c.tag, fontSize-2, true)
			tagW := max32(34, tw+14)
			tagH := float32(18)
			sg.Primitives = append(sg.Primitives,
				Primitive{
					Kind: PrimRect, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: c.id,
					X: pt.X - tagW*0.5, Y: pt.Y - r - tagH - 6, W: tagW, H: tagH, Rx: 4, Ry: 4,
					Fill: RoleNoteFill, Stroke: RoleNoteBorder, StrokeWidth: 1.0,
				},
				Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: c.id,
					X: pt.X, Y: pt.Y - r - tagH*0.5 - 6, Text: c.tag, Lines: []string{c.tag},
					FontSize: fontSize - 2.5, LineHeight: (fontSize - 2.5) * 1.25, Bold: true,
					Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
				},
			)
		}
	}

	sg.EdgeLinks = buildAdjacency(len(commits), sg.Edges)
	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

func extractGitAttr(s, key string) string {
	low := strings.ToLower(s)
	idx := strings.Index(low, strings.ToLower(key))
	if idx < 0 {
		return ""
	}
	rest := strings.TrimSpace(s[idx+len(key):])
	if rest == "" {
		return ""
	}
	if rest[0] == '"' {
		if end := strings.IndexByte(rest[1:], '"'); end >= 0 {
			return SanitizeLabel(rest[1 : 1+end])
		}
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return ""
	}
	return SanitizeLabel(fields[0])
}
