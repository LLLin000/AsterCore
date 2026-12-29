package mermaid

import (
	"math"
	"strconv"
	"strings"
)

type xySeries struct {
	isLine bool
	values []float64
}

func compileXYChart(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		xTitle     string
		yTitle     string
		xCats      []string
		xMin, xMax float64
		hasXRange  bool
		yMin, yMax float64
		hasYRange  bool
		series     []xySeries
		diags      []Diagnostic
		degraded   bool
		totalPts   int
	)
	warnCap := func(lineNum int) {
		if !degraded {
			degraded = true
			diags = append(diags, Diagnostic{
				Line:     lineNum,
				Severity: DiagWarning,
				Message:  "折线/柱状图数据点超过安全上限（" + strconv.Itoa(opt.MaxNodes) + "），超出部分已省略",
			})
		}
	}

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		low := strings.ToLower(s)

		if strings.HasPrefix(low, "title ") {
			title = SanitizeLabel(s[len("title "):])
			continue
		}
		if strings.HasPrefix(low, "x-axis ") {
			rest := strings.TrimSpace(s[len("x-axis "):])
			if lb := strings.IndexByte(rest, '['); lb >= 0 {
				if rb := strings.LastIndexByte(rest, ']'); rb > lb {
					if lb > 0 {
						xTitle = SanitizeLabel(rest[:lb])
					}
					cats := parseStringList(rest[lb+1 : rb])
					if len(cats) > opt.MaxNodes {
						cats = cats[:opt.MaxNodes]
						warnCap(ln.num)
					}
					xCats = cats
				}
			} else if arrow := strings.Index(rest, "-->"); arrow > 0 {
				xTitle, xMin, xMax, hasXRange = parseAxisRange(rest)
			} else {
				xTitle = SanitizeLabel(rest)
			}
			continue
		}
		if strings.HasPrefix(low, "y-axis ") {
			rest := strings.TrimSpace(s[len("y-axis "):])
			if strings.Contains(rest, "-->") {
				yTitle, yMin, yMax, hasYRange = parseAxisRange(rest)
			} else {
				yTitle = SanitizeLabel(rest)
			}
			continue
		}
		if strings.HasPrefix(low, "bar ") || strings.HasPrefix(low, "line ") {
			isLine := strings.HasPrefix(low, "line ")
			if lb := strings.IndexByte(s, '['); lb >= 0 {
				if rb := strings.LastIndexByte(s, ']'); rb > lb {
					rem := opt.MaxNodes - totalPts
					if rem <= 0 {
						warnCap(ln.num)
						continue
					}
					vals := parseFloatList(s[lb+1 : rb])
					if len(vals) > rem {
						vals = vals[:rem]
						warnCap(ln.num)
					}
					if len(vals) > 0 {
						series = append(series, xySeries{isLine: isLine, values: vals})
						totalPts += len(vals)
					}
				}
			}
			continue
		}
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	nPoints := len(xCats)
	for _, ser := range series {
		if len(ser.values) > nPoints {
			nPoints = len(ser.values)
		}
	}
	if nPoints > opt.MaxNodes {
		nPoints = opt.MaxNodes
		warnCap(lines[0].num)
	}
	if nPoints == 0 {
		return &SceneGraph{
			Kind: DiagramXYChart, Title: title,
			Width: pad*2 + 240, Height: pad*2 + 120,
			Diagnostics: diags,
			Degraded:    degraded,
		}
	}

	// Determine Y domain cleanly
	dataMin, dataMax := math.Inf(1), math.Inf(-1)
	for _, ser := range series {
		for _, v := range ser.values {
			if v < dataMin {
				dataMin = v
			}
			if v > dataMax {
				dataMax = v
			}
		}
	}
	if !hasYRange {
		if math.IsInf(dataMin, 1) {
			yMin, yMax = 0, 100
		} else {
			yMin = math.Min(0, dataMin)
			yMax = dataMax
			if yMax <= yMin {
				yMax = yMin + 10
			}
			// Nice ceiling headroom
			span := yMax - yMin
			step := niceNum(span/5, true)
			yMin = math.Floor(yMin/step) * step
			yMax = math.Ceil(yMax/step) * step
		}
	}
	if yMax <= yMin {
		yMax = yMin + 1
	}

	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	leftAxisW := float32(58)
	if yTitle != "" {
		leftAxisW += 18
	}
	bottomAxisH := float32(34)
	if xTitle != "" {
		bottomAxisH += 20
	}

	plotW := max32(360, float32(nPoints)*56)
	if plotW > 600 {
		plotW = 600
	}
	if opt.MaxWidth > 0 && opt.MaxWidth-leftAxisW-pad*2 > 220 {
		plotW = min32(plotW, opt.MaxWidth-leftAxisW-pad*2)
	}
	plotH := float32(230)

	plotX := pad + leftAxisW
	plotY := pad + titleH + 8
	sceneW := plotX + plotW + pad + 12
	sceneH := plotY + plotH + bottomAxisH + pad

	sg := &SceneGraph{
		Kind:        DiagramXYChart,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Primitives:  make([]Primitive, 0, nPoints*4+32),
		Diagnostics: diags,
		Degraded:    degraded,
	}

	if title != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: sceneW * 0.5, Y: pad + 8, Text: title, Lines: []string{title},
			FontSize: fontSize + 2, LineHeight: (fontSize + 2) * 1.35,
			Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}

	// Horizontal gridlines & Y ticks (5 intervals)
	numTicks := 5
	for ti := 0; ti <= numTicks; ti++ {
		frac := float64(ti) / float64(numTicks)
		val := yMin + frac*(yMax-yMin)
		gy := plotY + plotH - float32(frac)*plotH
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
			X: plotX, Y: gy, X2: plotX + plotW, Y2: gy,
			Stroke: RoleGridLine, StrokeWidth: 1.0, LineStyle: LineDashed,
		})
		lbl := formatCompactFloat(math.Round(val*100) / 100)
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: plotX - 8, Y: gy, Text: lbl, Lines: []string{lbl},
			FontSize: fontSize - 2, LineHeight: (fontSize - 2) * 1.3,
			Align: AlignRight, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}

	// Axes lines
	sg.Primitives = append(sg.Primitives,
		Primitive{Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: -1, X: plotX, Y: plotY, X2: plotX, Y2: plotY + plotH, Stroke: RoleBorder, StrokeWidth: 1.3},
		Primitive{Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: -1, X: plotX, Y: plotY + plotH, X2: plotX + plotW, Y2: plotY + plotH, Stroke: RoleBorder, StrokeWidth: 1.3},
	)

	// X labels
	slotW := plotW / float32(nPoints)
	for i := 0; i < nPoints; i++ {
		cx := plotX + (float32(i)+0.5)*slotW
		var xLbl string
		if i < len(xCats) {
			xLbl = xCats[i]
		} else if hasXRange && nPoints > 1 {
			xv := xMin + float64(i)/float64(nPoints-1)*(xMax-xMin)
			xLbl = formatCompactFloat(math.Round(xv*100) / 100)
		} else {
			xLbl = strconv.Itoa(i + 1)
		}
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: cx, Y: plotY + plotH + 15, Text: xLbl, Lines: []string{xLbl},
			FontSize: fontSize - 2, LineHeight: (fontSize - 2) * 1.3,
			Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}

	if xTitle != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: plotX + plotW*0.5, Y: plotY + plotH + 36, Text: xTitle, Lines: []string{xTitle},
			FontSize: fontSize - 1, LineHeight: (fontSize - 1) * 1.3, Bold: true,
			Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}
	if yTitle != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: pad + 4, Y: plotY - 2, Text: yTitle, Lines: []string{yTitle},
			FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3, Bold: true,
			Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}

	valToY := func(v float64) float32 {
		t := clamp32(float32((v-yMin)/(yMax-yMin)), 0, 1)
		return plotY + plotH - t*plotH
	}
	zeroY := valToY(math.Max(yMin, math.Min(yMax, 0)))

	// Count bar series for side-by-side grouping
	barSeriesCount := 0
	for _, ser := range series {
		if !ser.isLine {
			barSeriesCount++
		}
	}

	barOrdinal := 0
	for si, ser := range series {
		role := SeriesRole(si)
		if !ser.isLine {
			groupW := slotW * 0.66
			bw := groupW / float32(maxInt(1, barSeriesCount))
			for i, v := range ser.values {
				if i >= nPoints {
					break
				}
				cx := plotX + (float32(i)+0.5)*slotW
				bx := cx - groupW*0.5 + float32(barOrdinal)*bw + 1
				vy := valToY(v)
				top := min32(vy, zeroY)
				bh := max32(2, abs32(zeroY-vy))
				r := Rect{X: bx, Y: top, W: max32(4, bw-2), H: bh}
				nodeIdx := len(sg.Nodes)
				sg.Nodes = append(sg.Nodes, Node{
					ID: "bar_" + strconv.Itoa(si) + "_" + strconv.Itoa(i),
					Label: formatCompactFloat(v), Shape: ShapeRect, Bounds: r, Fill: role,
				})
				sg.NodeBounds = append(sg.NodeBounds, NodeHitBox{NodeIndex: nodeIdx, ID: sg.Nodes[nodeIdx].ID, Label: formatCompactFloat(v), Bounds: r})
				sg.Primitives = append(sg.Primitives, Primitive{
					Kind: PrimRect, Layer: 2, NodeIndex: nodeIdx, EdgeIndex: -1,
					X: r.X, Y: r.Y, W: r.W, H: r.H, Rx: 4, Ry: 4,
					Fill: role, Stroke: RoleNone, Opacity: 0.88,
				})
			}
			barOrdinal++
		} else {
			pts := make([]Point, 0, len(ser.values))
			for i, v := range ser.values {
				if i >= nPoints {
					break
				}
				cx := plotX + (float32(i)+0.5)*slotW
				pts = append(pts, Point{X: cx, Y: valToY(v)})
			}
			if len(pts) >= 2 {
				sg.Primitives = append(sg.Primitives, Primitive{
					Kind: PrimPolyline, Layer: 3, NodeIndex: -1, EdgeIndex: si,
					Points: pts, Fill: RoleNone, Stroke: role, StrokeWidth: 2.2,
				})
			}
			for i, pt := range pts {
				nodeIdx := len(sg.Nodes)
				b := Rect{X: pt.X - 5, Y: pt.Y - 5, W: 10, H: 10}
				sg.Nodes = append(sg.Nodes, Node{
					ID: "pt_" + strconv.Itoa(si) + "_" + strconv.Itoa(i),
					Label: formatCompactFloat(ser.values[i]), Shape: ShapeCircle, Bounds: b, Fill: role,
				})
				sg.NodeBounds = append(sg.NodeBounds, NodeHitBox{NodeIndex: nodeIdx, ID: sg.Nodes[nodeIdx].ID, Label: formatCompactFloat(ser.values[i]), Bounds: b})
				sg.Primitives = append(sg.Primitives, Primitive{
					Kind: PrimCircle, Layer: 4, NodeIndex: nodeIdx, EdgeIndex: -1,
					X: pt.X, Y: pt.Y, Rx: 4, Ry: 4,
					Fill: RoleSurface, Stroke: role, StrokeWidth: 2.0,
				})
			}
		}
	}

	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

func parseStringList(s string) []string {
	var out []string
	for _, tok := range strings.Split(s, ",") {
		v := SanitizeLabel(tok)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func parseFloatList(s string) []float64 {
	var out []float64
	for _, tok := range strings.Split(s, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(tok), 64)
		if err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			out = append(out, v)
		}
	}
	return out
}

func parseAxisRange(rest string) (title string, minV, maxV float64, ok bool) {
	arrow := strings.Index(rest, "-->")
	if arrow < 0 {
		return "", 0, 0, false
	}
	left := strings.TrimSpace(rest[:arrow])
	right := strings.TrimSpace(rest[arrow+3:])
	maxV, errMax := strconv.ParseFloat(right, 64)
	if errMax != nil {
		return "", 0, 0, false
	}
	// Left may be `"Title" 0` or `0`
	fields := strings.Fields(left)
	if len(fields) == 0 {
		return "", 0, 0, false
	}
	minV, errMin := strconv.ParseFloat(fields[len(fields)-1], 64)
	if errMin != nil {
		return "", 0, 0, false
	}
	if len(fields) > 1 {
		lastIdx := strings.LastIndex(left, fields[len(fields)-1])
		title = SanitizeLabel(left[:lastIdx])
	}
	return title, minV, maxV, true
}

func niceNum(rangeVal float64, round bool) float64 {
	if rangeVal <= 0 {
		return 1
	}
	exp := math.Floor(math.Log10(rangeVal))
	frac := rangeVal / math.Pow(10, exp)
	var nice float64
	if round {
		switch {
		case frac < 1.5:
			nice = 1
		case frac < 3:
			nice = 2
		case frac < 7:
			nice = 5
		default:
			nice = 10
		}
	} else {
		switch {
		case frac <= 1:
			nice = 1
		case frac <= 2:
			nice = 2
		case frac <= 5:
			nice = 5
		default:
			nice = 10
		}
	}
	return nice * math.Pow(10, exp)
}
