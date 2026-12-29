package mermaid

import (
	"math"
	"strconv"
	"strings"
	"time"
)

type ganttTask struct {
	id        string
	name      string
	section   string
	secIdx    int
	done      bool
	active    bool
	crit      bool
	milestone bool
	afterID   string
	start     time.Time
	end       time.Time
	hasStart  bool
	duration  time.Duration
}

func compileGantt(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		tasks     []ganttTask
		taskByID  = make(map[string]int, 16)
		sections  []string
		curSec    = ""
		curSecIdx = -1
		diags     []Diagnostic
	)

	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	lastEnd := baseTime
	hasAnchor := false

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim
		low := strings.ToLower(s)

		if strings.HasPrefix(low, "title ") {
			title = SanitizeLabel(s[len("title "):])
			continue
		}
		if strings.HasPrefix(low, "dateformat ") || strings.HasPrefix(low, "axisformat ") ||
			strings.HasPrefix(low, "excludes ") || strings.HasPrefix(low, "todaymarker") ||
			strings.HasPrefix(low, "tickinterval ") || strings.HasPrefix(low, "weekday ") {
			continue
		}
		if strings.HasPrefix(low, "section ") {
			curSec = SanitizeLabel(s[len("section "):])
			curSecIdx = len(sections)
			sections = append(sections, curSec)
			continue
		}

		// Task line: Name : [tags], [id], [start/after], [dur/end]
		colon := strings.IndexByte(s, ':')
		if colon <= 0 {
			continue
		}
		if len(tasks) >= opt.MaxNodes {
			continue
		}
		name := SanitizeLabel(s[:colon])
		meta := strings.Split(s[colon+1:], ",")
		t := ganttTask{
			name:     name,
			section:  curSec,
			secIdx:   curSecIdx,
			duration: 24 * time.Hour,
		}

		var positional []string
		for _, tok := range meta {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			lt := strings.ToLower(tok)
			switch lt {
			case "done":
				t.done = true
			case "active":
				t.active = true
			case "crit":
				t.crit = true
			case "milestone":
				t.milestone = true
				t.duration = 0
			default:
				positional = append(positional, tok)
			}
		}

		// Classify positional tokens: id, after <id>, date, duration
		for _, tok := range positional {
			lt := strings.ToLower(tok)
			if strings.HasPrefix(lt, "after ") {
				// Take first referenced task id if multiple
				refs := strings.Fields(tok[len("after "):])
				if len(refs) > 0 {
					t.afterID = refs[0]
				}
				continue
			}
			if dt, ok := parseGanttDate(tok); ok {
				if !t.hasStart {
					t.start = dt
					t.hasStart = true
					if !hasAnchor {
						baseTime = dt
						hasAnchor = true
					}
				} else {
					if dt.After(t.start) {
						t.end = dt
						t.duration = dt.Sub(t.start)
					}
				}
				continue
			}
			if dur, ok := parseGanttDuration(tok); ok {
				t.duration = dur
				continue
			}
			if t.id == "" {
				t.id = tok
			}
		}

		// Resolve start time
		if !t.hasStart {
			if t.afterID != "" {
				if refIdx, ok := taskByID[t.afterID]; ok {
					t.start = tasks[refIdx].end
					t.hasStart = true
				}
			}
			if !t.hasStart {
				t.start = lastEnd
				t.hasStart = true
			}
		}
		if t.end.IsZero() {
			if t.milestone {
				t.end = t.start
			} else {
				if t.duration <= 0 {
					t.duration = 24 * time.Hour
				}
				t.end = t.start.Add(t.duration)
			}
		}
		lastEnd = t.end

		idx := len(tasks)
		tasks = append(tasks, t)
		if t.id != "" {
			taskByID[t.id] = idx
		}
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(tasks) == 0 {
		return &SceneGraph{
			Kind: DiagramGantt, Title: title,
			Width: pad*2 + 200, Height: pad*2 + 60,
			Diagnostics: diags,
		}
	}

	minT := tasks[0].start
	maxT := tasks[0].end
	for _, t := range tasks {
		if t.start.Before(minT) {
			minT = t.start
		}
		if t.end.After(maxT) {
			maxT = t.end
		}
	}
	if !maxT.After(minT) {
		maxT = minT.Add(24 * time.Hour)
	}
	totalSpan := maxT.Sub(minT)

	// Measure left label column width
	labelColW := float32(120)
	for _, t := range tasks {
		w, _ := opt.Measure(t.name, fontSize-0.5, false)
		if w+24 > labelColW {
			labelColW = w + 24
		}
	}
	for _, sec := range sections {
		w, _ := opt.Measure(sec, fontSize-1, true)
		if w+24 > labelColW {
			labelColW = w + 24
		}
	}
	if labelColW > 240 {
		labelColW = 240
	}

	chartW := float32(480)
	if opt.MaxWidth > 0 && opt.MaxWidth-labelColW-pad*2 > 220 {
		chartW = min32(680, opt.MaxWidth-labelColW-pad*2)
	}

	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	axisH := float32(28)
	rowH := float32(30)
	secHeaderH := float32(24)

	// Compute Y positions for section headers and task rows
	curY := pad + titleH + axisH
	type secBand struct {
		name string
		y    float32
	}
	var secBands []secBand
	taskY := make([]float32, len(tasks))
	prevSec := -2
	for i, t := range tasks {
		if t.secIdx >= 0 && t.secIdx != prevSec {
			secBands = append(secBands, secBand{name: t.section, y: curY})
			curY += secHeaderH
			prevSec = t.secIdx
		}
		taskY[i] = curY
		curY += rowH
	}

	chartX := pad + labelColW
	chartTop := pad + titleH + axisH
	chartBot := curY + 6
	sceneW := chartX + chartW + pad + 12
	sceneH := chartBot + pad

	sg := &SceneGraph{
		Kind:        DiagramGantt,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, len(tasks)),
		NodeBounds:  make([]NodeHitBox, len(tasks)),
		Primitives:  make([]Primitive, 0, len(tasks)*4+20),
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

	// Timeline vertical gridlines & date/hour axis ticks (5 ticks)
	numTicks := 5
	for ti := 0; ti <= numTicks; ti++ {
		frac := float32(ti) / float32(numTicks)
		gx := chartX + frac*chartW
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
			X: gx, Y: chartTop - 4, X2: gx, Y2: chartBot,
			Stroke: RoleGridLine, StrokeWidth: 1.0, LineStyle: LineDashed,
		})
		tickTime := minT.Add(time.Duration(float64(totalSpan) * float64(frac)))
		var lbl string
		if totalSpan <= 48*time.Hour {
			lbl = tickTime.Format("01-02 15:04")
		} else {
			lbl = tickTime.Format("01-02")
		}
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: gx, Y: pad + titleH + 10, Text: lbl, Lines: []string{lbl},
			FontSize: fontSize - 2, LineHeight: (fontSize - 2) * 1.3,
			Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}

	// Horizontal axis header baseline
	sg.Primitives = append(sg.Primitives, Primitive{
		Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
		X: pad, Y: chartTop, X2: chartX + chartW, Y2: chartTop,
		Stroke: RoleBorder, StrokeWidth: 1.1,
	})

	// Section header subtle bands
	for _, sb := range secBands {
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimRect, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
				X: pad, Y: sb.y, W: labelColW + chartW, H: secHeaderH - 2, Rx: 4, Ry: 4,
				Fill: RoleSubgraphFill, Stroke: RoleNone,
			},
			Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
				X: pad + 8, Y: sb.y + (secHeaderH-2)*0.5, Text: sb.name, Lines: []string{sb.name},
				FontSize: fontSize - 1, LineHeight: (fontSize - 1) * 1.3,
				Bold: true, Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleTextMuted,
			},
		)
	}

	// Render tasks
	for i, t := range tasks {
		y := taskY[i]
		cy := y + rowH*0.5

		// Subtle alternating horizontal hairline
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
			X: pad, Y: y + rowH, X2: chartX + chartW, Y2: y + rowH,
			Stroke: RoleGridLine, StrokeWidth: 0.7,
		})

		// Task name on left
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: t.name,
			X: pad + 10, Y: cy, Text: t.name, Lines: []string{t.name},
			FontSize: fontSize - 0.5, LineHeight: (fontSize - 0.5) * 1.3,
			Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleText,
		})

		x0 := chartX + float32(float64(t.start.Sub(minT))/float64(totalSpan))*chartW
		x1 := chartX + float32(float64(t.end.Sub(minT))/float64(totalSpan))*chartW

		fillRole := RoleSeries0
		if t.secIdx >= 0 {
			fillRole = SeriesRole(t.secIdx)
		}
		if t.done {
			fillRole = RoleSuccess
		}
		if t.active {
			fillRole = RolePrimary
		}
		if t.crit {
			fillRole = RoleDanger
		}

		if t.milestone {
			r := float32(7)
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimPolygon, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: t.name,
				Points: []Point{
					{X: x0, Y: cy - r},
					{X: x0 + r, Y: cy},
					{X: x0, Y: cy + r},
					{X: x0 - r, Y: cy},
				},
				Fill: fillRole, Stroke: RoleCanvas, StrokeWidth: 1.4,
			})
			b := Rect{X: x0 - r, Y: cy - r, W: r * 2, H: r * 2}
			sg.Nodes[i] = Node{ID: t.id, Label: t.name, Shape: ShapeDiamond, Bounds: b, Fill: fillRole}
			sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: t.id, Label: t.name, Bounds: b}
		} else {
			barH := float32(18)
			barW := max32(10, x1-x0)
			by := cy - barH*0.5
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimRect, Layer: 3, NodeIndex: i, EdgeIndex: -1, NodeID: t.name,
				X: x0, Y: by, W: barW, H: barH, Rx: 5, Ry: 5,
				Fill: fillRole, Stroke: RoleNone,
			})
			b := Rect{X: x0, Y: by, W: barW, H: barH}
			sg.Nodes[i] = Node{ID: t.id, Label: t.name, Shape: ShapeRect, Bounds: b, Fill: fillRole}
			sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: t.id, Label: t.name, Bounds: b}
		}
	}

	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

func parseGanttDate(s string) (time.Time, bool) {
	layouts := []string{
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"2006-01-02",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func parseGanttDuration(s string) (time.Duration, bool) {
	if len(s) < 2 {
		return 0, false
	}
	unit := s[len(s)-1]
	numStr := s[:len(s)-1]
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil || val < 0 || math.IsNaN(val) {
		return 0, false
	}
	switch unit {
	case 'd', 'D':
		return time.Duration(val * float64(24*time.Hour)), true
	case 'h', 'H':
		return time.Duration(val * float64(time.Hour)), true
	case 'm':
		return time.Duration(val * float64(time.Minute)), true
	case 'w', 'W':
		return time.Duration(val * float64(7*24*time.Hour)), true
	case 'M':
		return time.Duration(val * float64(30*24*time.Hour)), true
	default:
		return 0, false
	}
}
