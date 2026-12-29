package mermaid

import (
	"strconv"
	"strings"
)

type timelinePeriod struct {
	label  string
	secIdx int
	events []string
}

func compileTimeline(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		periods []timelinePeriod
		secIdx  = 0
		diags   []Diagnostic
	)

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		low := strings.ToLower(s)

		if strings.HasPrefix(low, "title ") {
			title = SanitizeLabel(s[len("title "):])
			continue
		}
		if strings.HasPrefix(low, "section ") {
			if len(periods) > 0 {
				secIdx++
			}
			continue
		}

		// Continuation event line starting with `:`
		if strings.HasPrefix(s, ":") {
			if len(periods) > 0 {
				ev := SanitizeLabel(strings.TrimSpace(s[1:]))
				if ev != "" {
					periods[len(periods)-1].events = append(periods[len(periods)-1].events, ev)
				}
			}
			continue
		}

		if len(periods) >= opt.MaxNodes {
			continue
		}

		parts := strings.Split(s, ":")
		periodLbl := SanitizeLabel(parts[0])
		if periodLbl == "" {
			continue
		}
		var evs []string
		for k := 1; k < len(parts); k++ {
			ev := SanitizeLabel(parts[k])
			if ev != "" {
				evs = append(evs, ev)
			}
		}
		periods = append(periods, timelinePeriod{
			label:  periodLbl,
			secIdx: secIdx,
			events: evs,
		})
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(periods) == 0 {
		return &SceneGraph{
			Kind: DiagramTimeline, Title: title,
			Width: pad*2 + 180, Height: pad*2 + 60,
			Diagnostics: diags,
		}
	}

	colW := float32(156)
	colGap := float32(22)
	titleH := float32(0)
	if title != "" {
		titleH = 30
	}

	// Measure per-column widths and max stacked event height
	colWidths := make([]float32, len(periods))
	colEventHeights := make([][]float32, len(periods))
	maxStackH := float32(0)
	for i, p := range periods {
		cw := colW
		pw, _ := opt.Measure(p.label, fontSize, true)
		cw = max32(cw, pw+24)
		ehs := make([]float32, len(p.events))
		stackH := float32(0)
		for k, ev := range p.events {
			wrapped := WrapText(ev, cw-20, fontSize-1, false, opt.Measure)
			h := float32(len(wrapped))*(fontSize-1)*1.38 + 16
			ehs[k] = max32(32, h)
			if k > 0 {
				stackH += 10
			}
			stackH += ehs[k]
		}
		colWidths[i] = cw
		colEventHeights[i] = ehs
		if stackH > maxStackH {
			maxStackH = stackH
		}
	}

	periodBoxH := float32(34)
	axisY := pad + titleH + periodBoxH + 22
	eventsTopY := axisY + 24

	curX := pad
	colCenterX := make([]float32, len(periods))
	for i := range periods {
		colCenterX[i] = curX + colWidths[i]*0.5
		curX += colWidths[i]
		if i+1 < len(periods) {
			curX += colGap
		}
	}

	sceneW := curX + pad
	sceneH := eventsTopY + maxStackH + pad

	sg := &SceneGraph{
		Kind:        DiagramTimeline,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, 0, len(periods)*2),
		NodeBounds:  make([]NodeHitBox, 0, len(periods)*2),
		Primitives:  make([]Primitive, 0, len(periods)*8),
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

	// Horizontal timeline rail with right arrowhead
	railX0 := colCenterX[0]
	railX1 := colCenterX[len(periods)-1] + 22
	if railX1 > sceneW-pad*0.5 {
		railX1 = sceneW - pad*0.5
	}
	sg.Primitives = append(sg.Primitives, Primitive{
		Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
		X: railX0, Y: axisY, X2: railX1, Y2: axisY,
		Stroke: RoleBorder, StrokeWidth: 2.0,
	})
	appendArrowhead(&sg.Primitives, Point{X: railX1, Y: axisY}, 1, 0, ArrowFilled, -1, RoleBorder, "")

	for i, p := range periods {
		cx := colCenterX[i]
		cw := colWidths[i]
		role := SeriesRole(p.secIdx)

		// Period pill above rail
		pb := Rect{X: cx - cw*0.5, Y: pad + titleH, W: cw, H: periodBoxH}
		nodeIdx := len(sg.Nodes)
		pid := "period_" + strconv.Itoa(i)
		sg.Nodes = append(sg.Nodes, Node{ID: pid, Label: p.label, Shape: ShapeRounded, Bounds: pb, Fill: role})
		sg.NodeBounds = append(sg.NodeBounds, NodeHitBox{NodeIndex: nodeIdx, ID: pid, Label: p.label, Bounds: pb})

		emitNodeShape(&sg.Primitives, nodeIdx, pid, pb, ShapeRounded, p.label, fontSize, true, role, role, RolePrimaryText, "", "", "", opt.Measure)

		// Stem down to rail + rail dot
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: -1,
				X: cx, Y: pb.Y + pb.H, X2: cx, Y2: axisY,
				Stroke: role, StrokeWidth: 1.5,
			},
			Primitive{
				Kind: PrimCircle, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: pid,
				X: cx, Y: axisY, Rx: 5.5, Ry: 5.5,
				Fill: RoleSurface, Stroke: role, StrokeWidth: 2.2,
			},
		)

		// Stacked event cards below rail
		ey := eventsTopY
		if len(p.events) > 0 {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
				X: cx, Y: axisY + 5.5, X2: cx, Y2: ey,
				Stroke: RoleBorder, StrokeWidth: 1.2, LineStyle: LineDashed,
			})
		}
		for k, ev := range p.events {
			eh := colEventHeights[i][k]
			eb := Rect{X: cx - cw*0.5, Y: ey, W: cw, H: eh}
			evIdx := len(sg.Nodes)
			eid := "ev_" + strconv.Itoa(i) + "_" + strconv.Itoa(k)
			wrapped := strings.Join(WrapText(ev, cw-20, fontSize-1, false, opt.Measure), "\n")
			sg.Nodes = append(sg.Nodes, Node{ID: eid, Label: ev, Shape: ShapeRect, Bounds: eb, Fill: RoleSurface, Stroke: RoleBorder})
			sg.NodeBounds = append(sg.NodeBounds, NodeHitBox{NodeIndex: evIdx, ID: eid, Label: ev, Bounds: eb})
			emitNodeShape(&sg.Primitives, evIdx, eid, eb, ShapeRect, wrapped, fontSize-1, false, RoleSurface, RoleBorder, RoleText, "", "", "", opt.Measure)
			ey += eh + 10
		}
	}

	sortPrimitivesByLayer(sg.Primitives)
	return sg
}
