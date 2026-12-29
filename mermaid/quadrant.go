package mermaid

import (
	"math"
	"strconv"
	"strings"
)

type quadPoint struct {
	label string
	x, y  float64 // normalized [0, 1]
}

func compileQuadrant(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		xLeft, xRight string
		yBot, yTop    string
		qLabels       [4]string // 0=Q1(top-right), 1=Q2(top-left), 2=Q3(bot-left), 3=Q4(bot-right)
		points        []quadPoint
		diags         []Diagnostic
	)

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		low := strings.ToLower(s)

		switch {
		case strings.HasPrefix(low, "title "):
			title = SanitizeLabel(s[len("title "):])
		case strings.HasPrefix(low, "x-axis "):
			rest := s[len("x-axis "):]
			if arrow := strings.Index(rest, "-->"); arrow >= 0 {
				xLeft = SanitizeLabel(rest[:arrow])
				xRight = SanitizeLabel(rest[arrow+3:])
			} else {
				xLeft = SanitizeLabel(rest)
			}
		case strings.HasPrefix(low, "y-axis "):
			rest := s[len("y-axis "):]
			if arrow := strings.Index(rest, "-->"); arrow >= 0 {
				yBot = SanitizeLabel(rest[:arrow])
				yTop = SanitizeLabel(rest[arrow+3:])
			} else {
				yBot = SanitizeLabel(rest)
			}
		case strings.HasPrefix(low, "quadrant-1 "):
			qLabels[0] = SanitizeLabel(s[len("quadrant-1 "):])
		case strings.HasPrefix(low, "quadrant-2 "):
			qLabels[1] = SanitizeLabel(s[len("quadrant-2 "):])
		case strings.HasPrefix(low, "quadrant-3 "):
			qLabels[2] = SanitizeLabel(s[len("quadrant-3 "):])
		case strings.HasPrefix(low, "quadrant-4 "):
			qLabels[3] = SanitizeLabel(s[len("quadrant-4 "):])
		default:
			// Point syntax: `Label: [0.3, 0.7]`
			if colon := strings.IndexByte(s, ':'); colon > 0 {
				lbl := SanitizeLabel(s[:colon])
				coord := strings.TrimSpace(s[colon+1:])
				if lb := strings.IndexByte(coord, '['); lb >= 0 {
					if rb := strings.IndexByte(coord, ']'); rb > lb {
						vals := parseFloatList(coord[lb+1 : rb])
						if len(vals) >= 2 && len(points) < opt.MaxNodes {
							points = append(points, quadPoint{
								label: lbl,
								x:     math.Max(0, math.Min(1, vals[0])),
								y:     math.Max(0, math.Min(1, vals[1])),
							})
						}
					}
				}
			}
		}
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	leftAxis := float32(46)
	botAxis := float32(34)
	boxW := float32(420)
	boxH := float32(320)

	x0 := pad + leftAxis
	y0 := pad + titleH + 8
	midX := x0 + boxW*0.5
	midY := y0 + boxH*0.5
	sceneW := x0 + boxW + pad + 12
	sceneH := y0 + boxH + botAxis + pad

	sg := &SceneGraph{
		Kind:        DiagramQuadrant,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, len(points)),
		NodeBounds:  make([]NodeHitBox, len(points)),
		Primitives:  make([]Primitive, 0, len(points)*3+20),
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

	// 2x2 subtle quadrant panels
	quadRects := [4]Rect{
		{X: midX, Y: y0, W: boxW * 0.5, H: boxH * 0.5},       // Q1 top-right
		{X: x0, Y: y0, W: boxW * 0.5, H: boxH * 0.5},         // Q2 top-left
		{X: x0, Y: midY, W: boxW * 0.5, H: boxH * 0.5},       // Q3 bot-left
		{X: midX, Y: midY, W: boxW * 0.5, H: boxH * 0.5},     // Q4 bot-right
	}
	quadFills := [4]ColorRole{RoleSurface, RoleSubgraphFill, RoleSurface, RoleSubgraphFill}
	for qi := 0; qi < 4; qi++ {
		qr := quadRects[qi]
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimRect, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
			X: qr.X, Y: qr.Y, W: qr.W, H: qr.H,
			Fill: quadFills[qi], Stroke: RoleGridLine, StrokeWidth: 1.0,
		})
		if qLabels[qi] != "" {
			ly := qr.Y + 14
			if qi >= 2 {
				ly = qr.Y + qr.H - 14
			}
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimText, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
				X: qr.X + qr.W*0.5, Y: ly, Text: qLabels[qi], Lines: []string{qLabels[qi]},
				FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3, Bold: true,
				Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleTextMuted,
			})
		}
	}

	// Outer border + crisp center crosshair
	sg.Primitives = append(sg.Primitives,
		Primitive{Kind: PrimRect, Layer: 1, NodeIndex: -1, EdgeIndex: -1, X: x0, Y: y0, W: boxW, H: boxH, Rx: 8, Ry: 8, Fill: RoleNone, Stroke: RoleBorder, StrokeWidth: 1.3},
		Primitive{Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1, X: midX, Y: y0, X2: midX, Y2: y0 + boxH, Stroke: RoleBorder, StrokeWidth: 1.1, LineStyle: LineDashed},
		Primitive{Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1, X: x0, Y: midY, X2: x0 + boxW, Y2: midY, Stroke: RoleBorder, StrokeWidth: 1.1, LineStyle: LineDashed},
	)

	// Axis edge labels
	if xLeft != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: x0 + 6, Y: y0 + boxH + 18, Text: xLeft, Lines: []string{xLeft},
			FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
			Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}
	if xRight != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: x0 + boxW - 6, Y: y0 + boxH + 18, Text: xRight, Lines: []string{xRight},
			FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
			Align: AlignRight, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}
	if yTop != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: x0 - 8, Y: y0 + 14, Text: yTop, Lines: []string{yTop},
			FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
			Align: AlignRight, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}
	if yBot != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: x0 - 8, Y: y0 + boxH - 14, Text: yBot, Lines: []string{yBot},
			FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
			Align: AlignRight, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}

	// Plotted points
	for i, pt := range points {
		px := x0 + float32(pt.x)*boxW
		py := y0 + (1-float32(pt.y))*boxH
		role := SeriesRole(i)
		b := Rect{X: px - 6, Y: py - 6, W: 12, H: 12}
		sg.Nodes[i] = Node{ID: "qpt_" + strconv.Itoa(i), Label: pt.label, Shape: ShapeCircle, Bounds: b, Fill: role}
		sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: sg.Nodes[i].ID, Label: pt.label, Bounds: b}
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimCircle, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: pt.label,
				X: px, Y: py, Rx: 5.5, Ry: 5.5,
				Fill: role, Stroke: RoleCanvas, StrokeWidth: 1.5,
			},
			Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: pt.label,
				X: px, Y: py + 13, Text: pt.label, Lines: []string{pt.label},
				FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
				Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
			},
		)
	}

	sortPrimitivesByLayer(sg.Primitives)
	return sg
}
