package mermaid

import (
	"math"
	"strconv"
	"strings"
)

type pieSlice struct {
	label string
	value float64
}

func compilePie(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	showData := false
	header := lines[0].trim
	lowHeader := strings.ToLower(header)
	if strings.Contains(lowHeader, "showdata") {
		showData = true
	}
	// Check inline `pie title ...`
	if idx := strings.Index(lowHeader, "title "); idx >= 0 {
		title = SanitizeLabel(header[idx+len("title "):])
	}

	var (
		slices []pieSlice
		total  float64
		diags  []Diagnostic
	)

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		low := strings.ToLower(s)
		if strings.HasPrefix(low, "title ") {
			title = SanitizeLabel(s[len("title "):])
			continue
		}
		if low == "showdata" {
			showData = true
			continue
		}
		colon := strings.LastIndexByte(s, ':')
		if colon <= 0 {
			diags = append(diags, Diagnostic{
				Line: ln.num, Severity: DiagWarning,
				Message: "饼图数据行缺少冒号分隔符：" + truncateDiag(s, 40),
			})
			continue
		}
		lbl := SanitizeLabel(s[:colon])
		valStr := strings.TrimSpace(s[colon+1:])
		v, err := strconv.ParseFloat(valStr, 64)
		if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			diags = append(diags, Diagnostic{
				Line: ln.num, Severity: DiagWarning,
				Message: "饼图数值无效（需为非负数）：" + valStr,
			})
			continue
		}
		if v == 0 {
			continue
		}
		if len(slices) >= opt.MaxNodes {
			continue
		}
		slices = append(slices, pieSlice{label: lbl, value: v})
		total += v
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(slices) == 0 || total <= 0 {
		return &SceneGraph{
			Kind: DiagramPie, Title: title,
			Width: pad*2 + 180, Height: pad*2 + 60,
			Diagnostics: diags,
		}
	}

	radius := float32(104)
	titleH := float32(0)
	if title != "" {
		titleH = 30
	}

	// Measure legend width
	legendMaxW := float32(110)
	legendTexts := make([]string, len(slices))
	for i, sl := range slices {
		pct := sl.value / total * 100
		var txt string
		if showData {
			txt = sl.label + "  " + formatCompactFloat(sl.value) + " (" + strconv.FormatFloat(pct, 'f', 1, 64) + "%)"
		} else {
			txt = sl.label + "  " + strconv.FormatFloat(pct, 'f', 1, 64) + "%"
		}
		legendTexts[i] = txt
		w, _ := opt.Measure(txt, fontSize-0.5, false)
		if w+26 > legendMaxW {
			legendMaxW = w + 26
		}
	}

	legendRowH := float32(24)
	legendTotalH := float32(len(slices)) * legendRowH
	contentH := max32(radius*2, legendTotalH)

	cx := pad + radius + 8
	cy := pad + titleH + contentH*0.5
	legendX := cx + radius + 36
	legendStartY := cy - legendTotalH*0.5 + legendRowH*0.5

	sceneW := legendX + legendMaxW + pad
	sceneH := pad*2 + titleH + contentH

	sg := &SceneGraph{
		Kind:        DiagramPie,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, len(slices)),
		NodeBounds:  make([]NodeHitBox, len(slices)),
		Primitives:  make([]Primitive, 0, len(slices)*4+2),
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

	// Draw slices starting at 12 o'clock (-pi/2) clockwise
	angle := -math.Pi / 2
	for i, sl := range slices {
		frac := sl.value / total
		sweep := frac * 2 * math.Pi
		endAngle := angle + sweep
		role := SeriesRole(i)

		if len(slices) == 1 {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimCircle, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: sl.label,
				X: cx, Y: cy, Rx: radius, Ry: radius,
				Fill: role, Stroke: RoleCanvas, StrokeWidth: 1.5,
			})
		} else {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimArc, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: sl.label,
				X: cx, Y: cy, Rx: radius, Ry: radius,
				StartAngle: float32(angle), EndAngle: float32(endAngle),
				Fill: role, Stroke: RoleCanvas, StrokeWidth: 1.8,
			})
		}

		// Percentage label inside wedge if slice >= 6%
		mid := angle + sweep*0.5
		if frac >= 0.06 {
			lr := radius * 0.64
			lx := cx + float32(math.Cos(mid))*lr
			ly := cy + float32(math.Sin(mid))*lr
			pctStr := strconv.FormatFloat(frac*100, 'f', 0, 64) + "%"
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: sl.label,
				X: lx, Y: ly, Text: pctStr, Lines: []string{pctStr},
				FontSize: fontSize - 1, LineHeight: (fontSize - 1) * 1.3,
				Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RolePrimaryText,
			})
		}

		// Legend row
		ly := legendStartY + float32(i)*legendRowH
		swatch := Rect{X: legendX, Y: ly - 6, W: 12, H: 12}
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimRect, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: sl.label,
				X: swatch.X, Y: swatch.Y, W: swatch.W, H: swatch.H, Rx: 3, Ry: 3,
				Fill: role, Stroke: RoleNone,
			},
			Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: sl.label,
				X: legendX + 20, Y: ly, Text: legendTexts[i], Lines: []string{legendTexts[i]},
				FontSize: fontSize - 0.5, LineHeight: (fontSize - 0.5) * 1.35,
				Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleText,
			},
		)

		hitBounds := Rect{X: legendX, Y: ly - legendRowH*0.5, W: legendMaxW, H: legendRowH}
		sg.Nodes[i] = Node{ID: sl.label, Label: legendTexts[i], Shape: ShapeRect, Bounds: hitBounds, Fill: role}
		sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: sl.label, Label: sl.label, Bounds: hitBounds}

		angle = endAngle
	}

	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

func formatCompactFloat(v float64) string {
	if v == math.Trunc(v) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
