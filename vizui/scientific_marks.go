package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var markSteelBlue = toStyleColor(asterviz.EditorialSteelBlue)

func markMetaFontSize(tok tokens.Tokens) float32 {
	if tok.TextMeta >= 11 {
		return float32(tok.TextMeta)
	}
	return 11
}

func markCompactFontSize(tok tokens.Tokens) float32 {
	sz := tok.TextMeta - 2
	if sz < 11 {
		return 11
	}
	return float32(sz)
}

func markText(p *ui.Painter, txt string, x, y, size float32, c s.Color) {
	if txt != "" {
		p.Text(p.ShapeText(txt, s.FontSize(size), 0), x, y, c)
	}
}

func markTextCentered(p *ui.Painter, txt string, cx, cy, size float32, c s.Color) {
	if txt == "" {
		return
	}
	l := p.ShapeText(txt, s.FontSize(size), 0)
	p.Text(l, cx-l.Width/2, cy-size*0.42, c)
}

func markTextRight(p *ui.Painter, txt string, x, y, size float32, c s.Color) {
	if txt == "" {
		return
	}
	l := p.ShapeText(txt, s.FontSize(size), 0)
	p.Text(l, x-l.Width, y, c)
}

func markRectPath(r ui.Rect, rad float32) *ui.Path {
	if rad > r.W/2 {
		rad = r.W / 2
	}
	if rad > r.H/2 {
		rad = r.H / 2
	}
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	p := &ui.Path{}
	p.MoveTo(x0+rad, y0)
	p.LineTo(x1-rad, y0).QuadTo(x1, y0, x1, y0+rad)
	p.LineTo(x1, y1-rad).QuadTo(x1, y1, x1-rad, y1)
	p.LineTo(x0+rad, y1).QuadTo(x0, y1, x0, y1-rad)
	p.LineTo(x0, y0+rad).QuadTo(x0, y0, x0+rad, y0)
	return p.Close()
}

func markCurve(p *ui.Painter, x0, y0, x1, y1 float32, dashed bool, width float32, c s.Color) {
	path := &ui.Path{}
	path.MoveTo(x0, y0)
	midX := x0 + (x1-x0)*0.5
	path.CubeTo(midX, y0, midX, y1, x1, y1)
	if dashed {
		path.Dash(0, 6, 4)
	}
	p.StrokePath(path, width, c)
}

func markPseudo(a, b int) float64 {
	x := math.Sin(float64(a*37+b*91+17)) * 43758.5453
	return x - math.Floor(x)
}

func markTruncate(txt string, n int) string {
	r := []rune(txt)
	if len(r) > n {
		if n > 3 {
			return string(r[:n-1]) + "."
		}
		return string(r[:n])
	}
	return txt
}

func markDerivedNum(sc *asterviz.InteractiveScene, id string) (float64, bool) {
	if sc == nil {
		return 0, false
	}
	for _, d := range sc.Derived {
		if d.ID == id {
			return d.Value, true
		}
	}
	return 0, false
}

func markNum(sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl, keys ...string) (float64, bool) {
	if sc == nil {
		return 0, false
	}
	for _, k := range keys {
		v := bindingValue(comp, k)
		if v == "" {
			continue
		}
		if f, ok := toFloatLocal(resolveRef(sc, v)); ok {
			return f, true
		}
		if f, ok := markDerivedNum(sc, refID(v)); ok {
			return f, true
		}
		if f, ok := toFloatLocal(formatBoundValue(sc, v)); ok {
			return f, true
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

func markStateNum(sc *asterviz.InteractiveScene, id string) (float64, bool) {
	if sc == nil {
		return 0, false
	}
	if d, ok := sc.State[id]; ok {
		if f, ok2 := toFloatLocal(d.Value); ok2 {
			return f, true
		}
	}
	if in, ok := sc.Inputs[id]; ok {
		return in.Value, true
	}
	return 0, false
}

func markContains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func markSamples(sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl) []string {
	if sc == nil {
		return nil
	}
	for _, k := range []string{"samples", "from", "items"} {
		if v := bindingValue(comp, k); v != "" {
			if seq := resolveSeq(sc, v); len(seq) > 0 {
				return seq
			}
		}
	}
	if comp.From != "" {
		if seq := resolveSeq(sc, comp.From); len(seq) > 0 {
			return seq
		}
	}
	for _, d := range sc.Derived {
		if d.ID == "samples" && len(d.Items) > 0 {
			return d.Items
		}
	}
	for _, d := range sc.Derived {
		if len(d.Items) > 0 {
			return d.Items
		}
	}
	for _, d := range sc.Spec.State {
		if len(d.Items) > 0 {
			return d.Items
		}
	}
	countF, ok := markNum(sc, comp, "sample_count", "count")
	if !ok {
		countF, ok = markStateNum(sc, "sample_count")
	}
	if !ok {
		countF = 6
	}
	prefix := "S"
	for _, d := range sc.Spec.Derived {
		if d.Prefix != "" {
			prefix = d.Prefix
		}
	}
	n := int(math.Max(1, math.Min(48, countF)))
	out := make([]string, 0, n)
	for i := 0; i != n; i++ {
		out = append(out, fmt.Sprintf("%s%02d", prefix, i+1))
	}
	return out
}

func markSelectedSample(sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl, samples []string) string {
	if len(samples) == 0 {
		return ""
	}
	if sc != nil {
		for _, k := range []string{"selected_sample", "selected", "sample"} {
			v := bindingValue(comp, k)
			if v == "" {
				continue
			}
			if markContains(samples, v) {
				return v
			}
			if f := formatBoundValue(sc, v); markContains(samples, f) {
				return f
			}
		}
		if d, ok := sc.State["selected_sample"]; ok {
			if f := fmt.Sprint(d.Value); markContains(samples, f) {
				return f
			}
		}
	}
	return samples[0]
}

func markSelectedStateID(sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl) string {
	for _, k := range []string{"selected_sample", "selected", "sample"} {
		if v := bindingValue(comp, k); strings.HasPrefix(v, "$") {
			return refID(v)
		}
	}
	if comp.OnClick != nil && comp.OnClick.SetState != "" {
		return refID(comp.OnClick.SetState)
	}
	if sc != nil {
		if _, ok := sc.State["selected_sample"]; ok {
			return "selected_sample"
		}
	}
	return "selected_sample"
}

func markMarkerCount(sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl) int {
	if f, ok := markNum(sc, comp, "marker_count", "markers", "markerCount"); ok && f > 0 {
		return int(math.Max(1, math.Min(6, f)))
	}
	if f, ok := markStateNum(sc, "marker_count"); ok && f > 0 {
		return int(math.Max(1, math.Min(6, f)))
	}
	return 2
}

func markTitle(tok tokens.Tokens, title, sub string) {
	ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
		if title != "" {
			ui.Text(title).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
		}
		if sub != "" {
			ui.Text(sub).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
		}
	})
}

func markPanel(tok tokens.Tokens, height float32, draw func(p *ui.Painter, r ui.Rect)) {
	ui.Box().Style(
		s.Width(s.Fill), s.Height(height),
		s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated),
		s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
	).Draw(draw)
}

func renderSlideAllocationCanvas(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl) {
	if sc == nil {
		return
	}
	samples := markSamples(sc, comp)
	selected := markSelectedSample(sc, comp, samples)
	markers := markMarkerCount(sc, comp)
	assayF, hasAssay := markDerivedNum(sc, "assay_slides")
	controlF, hasControl := markDerivedNum(sc, "control_slides")
	totalF, hasTotal := markDerivedNum(sc, "total_slides")
	if !hasAssay {
		assayF = float64(len(samples) * markers)
	}
	if !hasControl {
		addCtrl := true
		if d, ok := sc.State["add_control"]; ok {
			if b, isBool := d.Value.(bool); isBool {
				addCtrl = b
			}
		}
		if addCtrl {
			controlF = float64(markers)
		}
	}
	if !hasTotal {
		totalF = assayF + controlF
	}
	hasControlSlides := controlF > 0
	selIdx := 0
	for i, smp := range samples {
		if smp == selected {
			selIdx = i
		}
	}
	maxRows := 8
	start := 0
	if len(samples) > maxRows {
		start = selIdx - 3
		hi := len(samples) - maxRows
		if start > hi {
			start = hi
		}
		if 0 > start {
			start = 0
		}
	}
	end := start + maxRows
	if end > len(samples) {
		end = len(samples)
	}
	visible := samples[start:end]
	palette := tokens.CategoricalPalette(tok.Dark)
	title := firstNonEmpty(comp.Label, "Sample to slide allocation")
	sub := fmt.Sprintf("Assay %g - Control %g - Total %g", assayF, controlF, totalF)
	canvasH := float32(len(visible))*34 + 54
	stateID := markSelectedStateID(sc, comp)
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		markTitle(tok, title, sub)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing4))).Children(func() {
			for _, smp := range samples {
				smpCopy := smp
				tileButton(tok, smpCopy, smpCopy == selected, func() {
					if st != nil {
						st.applyStatePatch(stateID, smpCopy)
					}
				})
			}
		})
		markPanel(tok, canvasH, func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, tok.Elevated, 8)
			p.StrokePath(markRectPath(r, 8), 1, tok.BorderSubtle)
			markText(p, "Selected "+selected, r.X+12, r.Y+18, markCompactFontSize(tok), tok.TextMuted)
			pad := float32(12)
			top := r.Y + 28
			availH := r.H - 28 - 22
			rowH := float32(28)
			if len(visible) > 0 {
				rowH = availH / float32(len(visible))
			}
			sampleColW := float32(48)
			gap := float32(8)
			nCols := markers
			if hasControlSlides {
				nCols++
			}
			availW := r.W - pad*2 - sampleColW - gap
			slideW := (availW - float32(nCols-1)*gap) / float32(nCols)
			if slideW > 92 {
				slideW = 92
			}
			if 30 > slideW {
				slideW = 30
			}
			slidesX0 := r.X + pad + sampleColW + gap
			for vi := 0; vi != len(visible); vi++ {
				smp := visible[vi]
				isSel := smp == selected
				rowY := top + float32(vi)*rowH
				rowCy := rowY + rowH*0.5
				fromX := r.X + pad + sampleColW
				for m := 0; m != markers; m++ {
					sx := slidesX0 + float32(m)*(slideW+gap)
					w := float32(0.9)
					col := palette[m%len(palette)].Alpha(0.45)
					if isSel {
						w = 2
						col = palette[m%len(palette)]
					}
					markCurve(p, fromX, rowCy, sx, rowCy, false, w, col)
				}
				if hasControlSlides {
					cx0 := slidesX0 + float32(markers)*(slideW+gap)
					w := float32(0.9)
					col := markSteelBlue.Alpha(0.5)
					if isSel {
						w = 1.8
						col = markSteelBlue
					}
					markCurve(p, fromX, rowCy, cx0, rowCy, true, w, col)
				}
			}
			for vi := 0; vi != len(visible); vi++ {
				smp := visible[vi]
				sIdx := start + vi
				isSel := smp == selected
				rowY := top + float32(vi)*rowH
				rowCy := rowY + rowH*0.5
				rectH := rowH * 0.82
				if rectH > 30 {
					rectH = 30
				}
				for m := 0; m != markers; m++ {
					sx := slidesX0 + float32(m)*(slideW+gap)
					rect := ui.Rect{X: sx, Y: rowCy - rectH/2, W: slideW, H: rectH}
					fill := tok.Surface.Mix(palette[m%len(palette)], 0.06)
					p.Fill(rect, fill, 6)
					bw := float32(1.1)
					bc := tok.BorderStrong
					if isSel {
						bw = 1.6
						bc = markSteelBlue
					}
					p.StrokePath(markRectPath(rect, 6), bw, bc)
					for k := 0; k != 3; k++ {
						fx := float32(0.24 + 0.52*markPseudo(sIdx*10+m, k+1))
						fy := float32(0.26 + 0.34*markPseudo(sIdx*7+m, k+5))
						rad := slideW * 0.11 * float32(0.7+markPseudo(sIdx*3+m, k+9))
						if rad > 10 {
							rad = 10
						}
						ccx := rect.X + rect.W*fx
						ccy := rect.Y + rect.H*fy
						p.FillPath(markCirclePath(ccx, ccy, rad), palette[m%len(palette)].Alpha(0.55))
						p.StrokePath(markCirclePath(ccx, ccy, rad), 0.8, palette[m%len(palette)].Alpha(0.85))
					}
					markTextCentered(p, fmt.Sprintf("M%d", m+1), rect.X+rect.W/2, rect.Y+rect.H-10, markCompactFontSize(tok), tok.TextMuted)
				}
				if hasControlSlides {
					sx := slidesX0 + float32(markers)*(slideW+gap)
					rect := ui.Rect{X: sx, Y: rowCy - rectH/2, W: slideW, H: rectH}
					p.Fill(rect, tok.Surface.Mix(markSteelBlue, 0.05), 6)
					p.StrokeDashed(rect, markSteelBlue, 6, 1.4)
					ccx := rect.X + rect.W*0.5
					ccy := rect.Y + rect.H*0.42
					p.FillPath(markCirclePath(ccx, ccy, rect.W*0.14), markSteelBlue.Alpha(0.35))
					p.StrokePath(markCirclePath(ccx, ccy, rect.W*0.14), 1, markSteelBlue.Alpha(0.8))
					markTextCentered(p, "Ctrl", rect.X+rect.W/2, rect.Y+rect.H-10, markCompactFontSize(tok), tok.TextMuted)
				}
				nodeCol := palette[sIdx%len(palette)]
				if isSel {
					nodeCol = markSteelBlue
				}
				ncx := r.X + pad + sampleColW/2
				p.FillPath(markCirclePath(ncx, rowCy, 15), nodeCol)
				if isSel {
					p.StrokePath(markCirclePath(ncx, rowCy, 18), 1.6, markSteelBlue)
				}
				markTextCentered(p, smp, ncx, rowCy, markCompactFontSize(tok), contrastInkOnFill(tok))
			}
			markText(p, sub, r.X+12, r.Y+r.H-12, markCompactFontSize(tok), tok.TextMuted)
		})
	})
}

func renderPlateGridMark(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene) {
	count := 96
	if f, ok := markNum(sc, comp, "count", "value", "wells"); ok && f > 0 {
		count = int(f)
	} else if comp.From != "" {
		if seq := resolveSeq(sc, comp.From); len(seq) > 0 {
			count = len(seq)
		}
	} else if v := bindingValue(comp, "from"); v != "" {
		if seq := resolveSeq(sc, v); len(seq) > 0 {
			count = len(seq)
		}
	}
	if count > 384 {
		count = 384
	}
	cols := comp.Columns
	if cols == 0 {
		cols = 12
	}
	if cols > 24 {
		cols = 24
	}
	if 1 > cols {
		cols = 1
	}
	rows := (count + cols - 1) / cols
	palette := tokens.CategoricalPalette(tok.Dark)
	title := firstNonEmpty(comp.Label, "Plate grid")
	sub := fmt.Sprintf("%d wells - %d x %d", count, cols, rows)
	cellNom := float32(26)
	canvasH := float32(rows)*cellNom + 40
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		markTitle(tok, title, sub)
		markPanel(tok, canvasH, func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, tok.Elevated, 8)
			p.StrokePath(markRectPath(r, 8), 1, tok.BorderSubtle)
			availW := r.W - 44
			cell := availW / float32(cols)
			if cell > cellNom {
				cell = cellNom
			}
			if 14 > cell {
				cell = 14
			}
			x0 := r.X + 30
			y0 := r.Y + 22
			for c := 0; c != cols; c++ {
				markTextCentered(p, strconv.Itoa(c+1), x0+cell*(float32(c)+0.5), y0-4, markCompactFontSize(tok), tok.TextMuted)
			}
			for row := 0; row != rows; row++ {
				markTextCentered(p, string(rune('A'+row)), r.X+16, y0+cell*(float32(row)+0.5), markCompactFontSize(tok), tok.TextMuted)
			}
			wellR := cell * 0.36
			for idx := 0; idx != count; idx++ {
				row := idx / cols
				col := idx % cols
				cx := x0 + cell*(float32(col)+0.5)
				cy := y0 + cell*(float32(row)+0.5)
				alpha := float32(0.25 + 0.55*markPseudo(idx, col+3))
				p.FillPath(markCirclePath(cx, cy, wellR), palette[col%len(palette)].Alpha(alpha))
				p.StrokePath(markCirclePath(cx, cy, wellR), 1, tok.BorderStrong)
				p.FillPath(markCirclePath(cx-wellR*0.3, cy-wellR*0.3, wellR*0.28), tok.SpecularRim)
			}
			markText(p, sub, r.X+12, r.Y+r.H-12, markCompactFontSize(tok), tok.TextMuted)
		})
	})
}

type markPoint struct {
	label string
	value float64
}

func renderDeclarativeChartMark(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene) {
	points := []markPoint{}
	if sc != nil {
		for _, k := range []string{"values", "value", "from", "series"} {
			v := bindingValue(comp, k)
			if v == "" {
				continue
			}
			for i, item := range resolveSeq(sc, v) {
				if f, err := strconv.ParseFloat(strings.TrimSpace(item), 64); err == nil {
					points = append(points, markPoint{label: strconv.Itoa(i + 1), value: f})
				}
			}
			if len(points) > 0 {
				break
			}
		}
	}
	if len(points) == 0 && sc != nil {
		for _, d := range sc.Derived {
			if len(d.Items) == 0 {
				points = append(points, markPoint{label: firstNonEmpty(d.Label, d.ID), value: d.Value})
			}
		}
	}
	if len(points) == 0 && sc != nil {
		for _, d := range sc.Spec.State {
			if d.Type == asterviz.StateNumber || d.Type == asterviz.StateQuantity {
				if f, ok := toFloatLocal(d.Value); ok {
					points = append(points, markPoint{label: firstNonEmpty(d.Label, d.ID), value: f})
				}
			}
		}
	}
	if len(points) == 0 && sc != nil {
		for _, in := range sc.Spec.Inputs {
			points = append(points, markPoint{label: firstNonEmpty(in.Label, in.ID), value: in.Value})
		}
	}
	if len(points) > 12 {
		points = points[:12]
	}
	kindStr := strings.ToLower(firstNonEmpty(bindingValue(comp, "kind"), bindingValue(comp, "chart_kind"), comp.Layout, comp.Type))
	isLine := strings.Contains(kindStr, "line") || strings.Contains(kindStr, "scatter")
	palette := tokens.CategoricalPalette(tok.Dark)
	title := firstNonEmpty(comp.Label, "Chart")
	unit := ""
	if sc != nil {
		if v := bindingValue(comp, "unit", "y_unit"); v != "" && !strings.HasPrefix(v, "$") {
			unit = v
		}
	}
	sub := title
	if unit != "" {
		sub = title + " (" + unit + ")"
	}
	maxV := float64(0)
	for _, pt := range points {
		if pt.value > maxV {
			maxV = pt.value
		}
	}
	if maxV == 0 {
		maxV = 1
	}
	canvasH := float32(196)
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		markTitle(tok, title, sub)
		markPanel(tok, canvasH, func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, tok.Elevated, 8)
			p.StrokePath(markRectPath(r, 8), 1, tok.BorderSubtle)
			if len(points) == 0 {
				markTextCentered(p, "No data", r.X+r.W/2, r.Y+r.H/2, markCompactFontSize(tok), tok.TextMuted)
				return
			}
			left := r.X + 42
			right := r.X + r.W - 12
			top := r.Y + 16
			bottom := r.Y + r.H - 28
			plotW := right - left
			plotH := bottom - top
			scaleMax := maxV * 1.12
			for gi := 0; gi != 5; gi++ {
				frac := float32(gi) / 4
				gy := bottom - frac*plotH
				p.Line(left, gy, right, gy, 0.8, tok.BorderSubtle)
				markTextRight(p, strconv.FormatFloat(scaleMax*float64(frac), 'g', -1, 64), left-4, gy-5, markCompactFontSize(tok), tok.TextMuted)
			}
			p.Line(left, bottom, right, bottom, 1.4, tok.BorderStrong)
			p.Line(left, top, left, bottom, 1.4, tok.BorderStrong)
			slot := plotW / float32(len(points))
			if isLine {
				pts := make([][2]float32, 0, len(points))
				for i, pt := range points {
					cx := left + slot*(float32(i)+0.5)
					cy := bottom - float32(pt.value/scaleMax)*plotH
					pts = append(pts, [2]float32{cx, cy})
				}
				if len(pts) > 1 {
					p.StrokePolyline(pts, 2.2, markSteelBlue)
				}
				for i, pt := range points {
					cx := left + slot*(float32(i)+0.5)
					cy := bottom - float32(pt.value/scaleMax)*plotH
					p.FillPath(markCirclePath(cx, cy, 4), palette[i%len(palette)])
					p.StrokePath(markCirclePath(cx, cy, 4), 1.4, tok.Surface)
					markTextCentered(p, strconv.FormatFloat(pt.value, 'g', -1, 64), cx, cy-11, markCompactFontSize(tok), tok.Text)
					markTextCentered(p, markTruncate(pt.label, 10), cx, bottom+14, markCompactFontSize(tok), tok.TextMuted)
				}
			} else {
				for i, pt := range points {
					cx := left + slot*(float32(i)+0.5)
					h := float32(pt.value/scaleMax) * plotH
					bw := slot * 0.6
					if bw > 44 {
						bw = 44
					}
					rect := ui.Rect{X: cx - bw/2, Y: bottom - h, W: bw, H: h}
					p.Fill(rect, palette[i%len(palette)], 4)
					markTextCentered(p, strconv.FormatFloat(pt.value, 'g', -1, 64), cx, rect.Y-8, markCompactFontSize(tok), tok.Text)
					markTextCentered(p, markTruncate(pt.label, 10), cx, bottom+14, markCompactFontSize(tok), tok.TextMuted)
				}
			}
			if unit != "" {
				markText(p, unit, left, top-6, markCompactFontSize(tok), tok.TextMuted)
			}
		})
	})
}

func renderTimelineMark(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene) {
	lanes := []string{}
	if sc != nil {
		for _, k := range []string{"lanes", "from", "items", "value"} {
			v := bindingValue(comp, k)
			if v == "" {
				continue
			}
			if seq := resolveSeq(sc, v); len(seq) > 0 {
				lanes = seq
				break
			}
			if d, ok := sc.State[refID(v)]; ok {
				if len(d.Items) > 0 {
					lanes = d.Items
					break
				}
				if len(d.Options) > 0 {
					lanes = d.Options
					break
				}
			}
		}
	}
	if len(lanes) == 0 && sc != nil && len(sc.Spec.Groups) > 0 {
		lanes = sc.Spec.Groups
	}
	if len(lanes) == 0 && sc != nil {
		for _, d := range sc.Derived {
			if len(d.Items) == 0 {
				lanes = append(lanes, firstNonEmpty(d.Label, d.ID))
			}
		}
	}
	if len(lanes) == 0 {
		lanes = []string{"Preparation", "Assay", "Analysis"}
	}
	if len(lanes) > 6 {
		lanes = lanes[:6]
	}
	palette := tokens.CategoricalPalette(tok.Dark)
	title := firstNonEmpty(comp.Label, "Timeline")
	unit := "0-100"
	if v := bindingValue(comp, "unit", "axis"); v != "" && !strings.HasPrefix(v, "$") {
		unit = v
	}
	sub := fmt.Sprintf("%d lanes - %s", len(lanes), unit)
	canvasH := float32(len(lanes))*36 + 52
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		markTitle(tok, title, sub)
		markPanel(tok, canvasH, func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, tok.Elevated, 8)
			p.StrokePath(markRectPath(r, 8), 1, tok.BorderSubtle)
			x0 := r.X + 92
			x1 := r.X + r.W - 14
			top := r.Y + 26
			for qi := 0; qi != 5; qi++ {
				frac := float32(qi) / 4
				gx := x0 + frac*(x1-x0)
				p.Line(gx, top-6, gx, r.Y+r.H-22, 0.8, tok.BorderSubtle)
				markTextCentered(p, strconv.Itoa(qi*25), gx, top-14, markCompactFontSize(tok), tok.TextMuted)
			}
			for li, lane := range lanes {
				rowY := top + float32(li)*36
				cy := rowY + 11
				markText(p, markTruncate(lane, 12), r.X+10, cy-5, markCompactFontSize(tok), tok.Text)
				track := ui.Rect{X: x0, Y: cy - 9, W: x1 - x0, H: 18}
				p.Fill(track, tok.Surface, 9)
				p.StrokePath(markRectPath(track, 9), 0.9, tok.BorderSubtle)
				for seg := 0; seg != 2; seg++ {
					sFrac := 0.05 + 0.5*markPseudo(li, seg*2+1)
					if seg == 1 {
						sFrac = 0.55 + 0.32*markPseudo(li, seg*3+2)
					}
					eFrac := sFrac + 0.16 + 0.2*markPseudo(li, seg+7)
					if eFrac > 0.97 {
						eFrac = 0.97
					}
					sx := x0 + float32(sFrac)*(x1-x0)
					ex := x0 + float32(eFrac)*(x1-x0)
					segRect := ui.Rect{X: sx, Y: cy - 7, W: ex - sx, H: 14}
					col := palette[li%len(palette)]
					if seg == 1 {
						col = markSteelBlue
					}
					p.Fill(segRect, col.Alpha(0.85), 7)
					p.FillPath(markCirclePath(sx, cy, 4), tok.Surface)
					p.StrokePath(markCirclePath(sx, cy, 4), 1.6, col)
					p.FillPath(markCirclePath(ex, cy, 4), tok.Surface)
					p.StrokePath(markCirclePath(ex, cy, 4), 1.6, col)
					if segRect.W > 64 {
						markText(p, fmt.Sprintf("Step %d", seg+1), sx+7, cy-5, markCompactFontSize(tok), contrastInkOnFill(tok))
					}
				}
				markTextRight(p, fmt.Sprintf("%d%%", 20+int(60*markPseudo(li, 21))), x1, cy+13, markCompactFontSize(tok), tok.TextMuted)
			}
			markText(p, sub, r.X+12, r.Y+r.H-12, markCompactFontSize(tok), tok.TextMuted)
		})
	})
}

func markCirclePath(cx, cy, r float32) *ui.Path {
	const k = 0.55228475
	kr := r * k
	return (&ui.Path{}).
		MoveTo(cx, cy-r).
		CubeTo(cx+kr, cy-r, cx+r, cy-kr, cx+r, cy).
		CubeTo(cx+r, cy+kr, cx+kr, cy+r, cx, cy+r).
		CubeTo(cx-kr, cy+r, cx-r, cy+kr, cx-r, cy).
		CubeTo(cx-r, cy-kr, cx-kr, cy-r, cx, cy-r).
		Close()
}
