package mermaid

import (
	"strconv"
	"strings"
)

type journeyTask struct {
	section string
	secIdx  int
	name    string
	score   float64 // 1..5
	actors  []string
}

// compileJourney compiles `journey` experience/protocol satisfaction diagrams.
func compileJourney(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		tasks    []journeyTask
		sections []string
		curSec   = ""
		curIdx   = 0
		diags    []Diagnostic
		degraded bool
	)

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		switch {
		case hasPrefixFoldASCII(s, "title "):
			title = SanitizeLabel(s[len("title "):])
		case hasPrefixFoldASCII(s, "section "):
			curSec = SanitizeLabel(s[len("section "):])
			curIdx = len(sections)
			sections = append(sections, curSec)
		default:
			colon := strings.IndexByte(s, ':')
			if colon <= 0 {
				continue
			}
			if len(tasks) >= opt.MaxNodes {
				degraded = true
				continue
			}
			name := SanitizeLabel(s[:colon])
			parts := strings.Split(s[colon+1:], ":")
			score := 3.0
			if len(parts) >= 1 {
				if v, err := strconv.ParseFloat(trimASCII(parts[0]), 64); err == nil {
					if v < 1 {
						v = 1
					} else if v > 5 {
						v = 5
					}
					score = v
				}
			}
			var actors []string
			if len(parts) >= 2 {
				for _, a := range strings.Split(parts[1], ",") {
					if t := SanitizeLabel(a); t != "" {
						actors = append(actors, t)
					}
				}
			}
			tasks = append(tasks, journeyTask{section: curSec, secIdx: curIdx, name: name, score: score, actors: actors})
		}
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(tasks) == 0 {
		return &SceneGraph{
			Kind: DiagramJourney, Title: title,
			Width: pad*2 + 220, Height: pad*2 + 80,
			Diagnostics: diags, Degraded: degraded,
		}
	}

	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	colW := float32(118)
	colGap := float32(14)
	secBandH := float32(28)
	cardH := float32(42)
	trackH := float32(120)

	topSecY := pad + titleH + 6
	cardY := topSecY + secBandH + 10
	trackTopY := cardY + cardH + 20
	trackBotY := trackTopY + trackH
	sceneW := pad*2 + float32(len(tasks))*colW + float32(len(tasks)-1)*colGap
	sceneH := trackBotY + pad + 12

	sg := &SceneGraph{
		Kind:        DiagramJourney,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, len(tasks)),
		NodeBounds:  make([]NodeHitBox, len(tasks)),
		Primitives:  make([]Primitive, 0, len(tasks)*6+8),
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

	// Score guide lines (1..5)
	for s := 1; s <= 5; s++ {
		gy := trackBotY - float32(s-1)/4*trackH
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
				X: pad, Y: gy, X2: sceneW - pad, Y2: gy,
				Stroke: RoleGridLine, StrokeWidth: 0.9, LineStyle: LineDashed,
			},
			Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
				X: pad - 8, Y: gy, Text: strconv.Itoa(s),
				FontSize: fontSize - 2.5, LineHeight: (fontSize - 2.5) * 1.2,
				Align: AlignRight, Baseline: BaselineMiddle, Fill: RoleTextMuted,
			},
		)
	}

	// Section bands
	for i := 0; i < len(tasks); {
		j := i + 1
		for j < len(tasks) && tasks[j].secIdx == tasks[i].secIdx && tasks[j].section == tasks[i].section {
			j++
		}
		if tasks[i].section != "" {
			x0 := pad + float32(i)*(colW+colGap)
			x1 := pad + float32(j-1)*(colW+colGap) + colW
			role := SeriesRole(tasks[i].secIdx)
			sg.Primitives = append(sg.Primitives,
				Primitive{
					Kind: PrimRect, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
					X: x0, Y: topSecY, W: x1 - x0, H: secBandH, Rx: 6, Ry: 6,
					Fill: role, Stroke: RoleNone, Opacity: 0.85,
				},
				Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
					X: (x0 + x1) * 0.5, Y: topSecY + secBandH*0.5, Text: tasks[i].section,
					FontSize: fontSize - 1, LineHeight: (fontSize - 1) * 1.3,
					Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RolePrimaryText,
				},
			)
		}
		i = j
	}

	// Score curve polyline & task cards
	pts := make([]Point, len(tasks))
	for i, tk := range tasks {
		x := pad + float32(i)*(colW+colGap)
		cx := x + colW*0.5
		cy := trackBotY - float32(tk.score-1)/4*trackH
		pts[i] = Point{X: cx, Y: cy}

		card := Rect{X: x, Y: cardY, W: colW, H: cardH}
		wrapped := strings.Join(WrapText(tk.name, colW-14, fontSize-1.5, false, opt.Measure), "\n")
		role := SeriesRole(tk.secIdx)
		sg.Nodes[i] = Node{ID: "j_" + strconv.Itoa(i), Label: tk.name, Shape: ShapeRounded, Bounds: card, Fill: RoleSurface, Stroke: role}
		sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: sg.Nodes[i].ID, Label: tk.name, Bounds: card}
		emitNodeShape(&sg.Primitives, i, sg.Nodes[i].ID, card, ShapeRounded, wrapped, fontSize-1.5, false, RoleSurface, RoleBorder, RoleText, "", "", "", opt.Measure)

		dotColor := RoleSuccess
		if tk.score < 2.5 {
			dotColor = RoleDanger
		} else if tk.score < 3.5 {
			dotColor = RoleWarning
		}
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
				X: cx, Y: cardY + cardH, X2: cx, Y2: cy, Stroke: RoleBorder, StrokeWidth: 1.0, LineStyle: LineDotted,
			},
			Primitive{
				Kind: PrimCircle, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: sg.Nodes[i].ID,
				X: cx, Y: cy, Rx: 7, Ry: 7, Fill: dotColor, Stroke: RoleCanvas, StrokeWidth: 1.6,
			},
		)
	}
	if len(pts) >= 2 {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimPolyline, Layer: 2, NodeIndex: -1, EdgeIndex: -1,
			Points: pts, Fill: RoleNone, Stroke: RolePrimary, StrokeWidth: 2.0,
		})
	}

	sortPrimitivesByLayer(sg.Primitives)
	return sg
}
