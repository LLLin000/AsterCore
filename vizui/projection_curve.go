package vizui

import (
	"fmt"
	"math"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RenderStandardCurveProjection renders a calibration standard curve across all 4 densities.
func RenderStandardCurveProjection(
	tok tokens.Tokens,
	st *SceneCardState,
	data asterviz.StandardCurveProjectionData,
	density asterviz.DensityLevel,
	mobile bool,
	opts ProjectionRenderOpts,
) ui.Element {
	if !asterviz.IsValidDensity(density) {
		density = asterviz.DensityBody
	}
	return ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		switch density {
		case asterviz.DensityMicro:
			renderCurveMicro(tok, data)
		case asterviz.DensityCompact:
			renderCurveCompact(tok, data)
		case asterviz.DensityBody:
			renderCurveBody(tok, data, mobile)
		case asterviz.DensityOperate:
			renderCurveOperate(tok, st, data, mobile)
		}
	})
}

func renderCurveMicro(tok tokens.Tokens, data asterviz.StandardCurveProjectionData) {
	mid, _, _ := editorialSteelColors(tok)
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(28), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Box().Style(s.Width(32), s.Height(16)).Draw(func(p *ui.Painter, r ui.Rect) {
			path := (&ui.Path{}).MoveTo(r.X+2, r.Y+r.H-3).LineTo(r.X+r.W-2, r.Y+3)
			p.StrokePath(path, 1.6, mid)
			p.Fill(ui.Rect{X: r.X + r.W*0.46, Y: r.Y + r.H*0.44, W: 4, H: 4}, toStyleColor(asterviz.EditorialWarmAmber), 2)
		})
		ui.Text(fmt.Sprintf("R² = %.3f", data.R2)).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.TextColor(tok.TextMuted),
		)
		ui.Spacer()
		ui.Text(fmt.Sprintf("OD %.2f → %s", data.UnknownSignal, data.UnknownText)).Style(
			s.FontSize(float32(tok.TextData)),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.TextColor(tok.Text),
		)
	})
}

func curveAxisBounds(data asterviz.StandardCurveProjectionData) (minX, maxX, minY, maxY float64) {
	if len(data.Points) == 0 {
		return 0, 1, 0, 1
	}
	minX, maxX = data.Points[0].Conc, data.Points[0].Conc
	minY, maxY = data.Points[0].Signal, data.Points[0].Signal
	for _, pt := range data.Points {
		if pt.Conc < minX {
			minX = pt.Conc
		}
		if pt.Conc > maxX {
			maxX = pt.Conc
		}
		if pt.Signal < minY {
			minY = pt.Signal
		}
		if pt.Signal > maxY {
			maxY = pt.Signal
		}
	}
	if data.HasUnknown {
		if data.UnknownConc > maxX {
			maxX = data.UnknownConc
		}
		if data.UnknownSignal > maxY {
			maxY = data.UnknownSignal
		}
	}
	if minX > 0 {
		minX = 0
	}
	if minY > 0 {
		minY = 0
	}
	if maxX <= minX {
		maxX = minX + 1
	}
	if maxY <= minY {
		maxY = minY + 1
	}
	maxX = maxX * 1.06
	maxY = maxY * 1.12
	return minX, maxX, minY, maxY
}

func renderCurveCompact(tok tokens.Tokens, data asterviz.StandardCurveProjectionData) {
	mid, _, _ := editorialSteelColors(tok)
	amber := toStyleColor(asterviz.EditorialWarmAmber)
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(fmt.Sprintf("R² = %.4f", data.R2)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			pts := data.Points
			minX, maxX, minY, maxY := curveAxisBounds(data)
			ui.Box().Style(s.Grow(1), s.MinWidth(100), s.Height(36)).Draw(func(p *ui.Painter, r ui.Rect) {
				toX := func(x float64) float32 { return r.X + 4 + float32((x-minX)/(maxX-minX))*(r.W-8) }
				toY := func(y float64) float32 { return r.Y + r.H - 4 - float32((y-minY)/(maxY-minY))*(r.H-8) }
				p.StrokePath((&ui.Path{}).MoveTo(toX(minX), toY(data.Slope*minX+data.Intercept)).LineTo(toX(maxX), toY(data.Slope*maxX+data.Intercept)), 1.5, mid)
				for _, pt := range pts {
					p.Fill(ui.Rect{X: toX(pt.Conc) - 2, Y: toY(pt.Signal) - 2, W: 4, H: 4}, mid, 2)
				}
				if data.HasUnknown {
					p.Fill(ui.Rect{X: toX(data.UnknownConc) - 3, Y: toY(data.UnknownSignal) - 3, W: 6, H: 6}, amber, 3)
				}
			})
			ui.Column().Style(s.Align(s.End), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text(data.UnknownText).Style(
					s.FontSize(float32(tok.TextBody)),
					s.FontWeight(s.Bold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				ui.Text(fmt.Sprintf("at OD %.2f", data.UnknownSignal)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
		})
	})
}

func formatAxisTick(v float64) string {
	av := math.Abs(v)
	switch {
	case av >= 1000:
		k := v / 1000.0
		if math.Abs(k-math.Round(k)) < 0.05 {
			return fmt.Sprintf("%.0fk", math.Round(k))
		}
		return fmt.Sprintf("%.1fk", k)
	case av >= 10:
		return fmt.Sprintf("%.0f", v)
	case av == 0:
		return "0"
	default:
		return fmt.Sprintf("%.2g", v)
	}
}

func renderCurvePlotCanvas(tok tokens.Tokens, data asterviz.StandardCurveProjectionData, plotH float32) {
	mid, deep, _ := editorialSteelColors(tok)
	amber := toStyleColor(asterviz.EditorialWarmAmber)
	pts := data.Points
	minX, maxX, minY, maxY := curveAxisBounds(data)

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(plotH),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		padL, padR, padT, padB := float32(48), float32(16), float32(14), float32(26)
		pw := r.W - padL - padR
		ph := r.H - padT - padB
		if pw <= 20 || ph <= 20 {
			return
		}
		toX := func(x float64) float32 { return r.X + padL + float32((x-minX)/(maxX-minX))*pw }
		toY := func(y float64) float32 { return r.Y + padT + ph - float32((y-minY)/(maxY-minY))*ph }

		// Dynamic Gridlines + Y ticks (4 steps, human-readable)
		for k := 1; k <= 4; k++ {
			yTick := minY + (maxY-minY)*float64(k)/4.5
			yy := toY(yTick)
			p.StrokePath((&ui.Path{}).MoveTo(r.X+padL, yy).LineTo(r.X+padL+pw, yy), 1, tok.BorderSubtle.Alpha(0.6))
			ts := p.ShapeText(formatAxisTick(yTick), s.FontSize(float32(tok.TextMeta)), 0)
			p.Text(ts, r.X+padL-float32(ts.Width)-6, yy-float32(ts.Height)*0.5, tok.TextMuted)
		}
		// Dynamic X ticks (5 ticks)
		for k := 0; k <= 4; k++ {
			xTick := minX + (maxX/1.06-minX)*float64(k)/4.0
			xx := toX(xTick)
			ts := p.ShapeText(formatAxisTick(xTick), s.FontSize(float32(tok.TextMeta)), 0)
			p.Text(ts, xx-float32(ts.Width)*0.5, r.Y+padT+ph+5, tok.TextMuted)
		}

		// Axes
		axPath := (&ui.Path{}).
			MoveTo(r.X+padL, r.Y+padT).
			LineTo(r.X+padL, r.Y+padT+ph).
			LineTo(r.X+padL+pw, r.Y+padT+ph)
		p.StrokePath(axPath, 1.2, tok.BorderStrong)

		// OLS Regression line across actual data span
		xEnd := maxX / 1.06
		p.StrokePath((&ui.Path{}).MoveTo(toX(minX), toY(data.Slope*minX+data.Intercept)).LineTo(toX(xEnd), toY(data.Slope*xEnd+data.Intercept)), 1.8, mid)

		// Dashed crosshair for Unknown sample
		if data.HasUnknown {
			ux := toX(data.UnknownConc)
			uy := toY(data.UnknownSignal)
			drawDashedSegment(p, r.X+padL, uy, ux, uy, amber, 1.2)
			drawDashedSegment(p, ux, uy, ux, r.Y+padT+ph, amber, 1.2)
			p.Fill(ui.Rect{X: ux - 4.5, Y: uy - 4.5, W: 9, H: 9}, amber, 4.5)
			p.Border(ui.Rect{X: ux - 4.5, Y: uy - 4.5, W: 9, H: 9}, tok.Surface, 1.5, 4.5)
		}

		// Standard scatter points
		for _, pt := range pts {
			cx, cy := toX(pt.Conc), toY(pt.Signal)
			p.Fill(ui.Rect{X: cx - 3.5, Y: cy - 3.5, W: 7, H: 7}, deep, 3.5)
		}
	})
}

func drawDashedSegment(p *ui.Painter, x0, y0, x1, y1 float32, col s.Color, strokeW float32) {
	dx := x1 - x0
	dy := y1 - y0
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist <= 0 {
		return
	}
	ux, uy := dx/dist, dy/dist
	const dash, gap float32 = 4, 3
	for pos := float32(0); pos < dist; pos += dash + gap {
		end := pos + dash
		if end > dist {
			end = dist
		}
		seg := (&ui.Path{}).MoveTo(x0+ux*pos, y0+uy*pos).LineTo(x0+ux*end, y0+uy*end)
		p.StrokePath(seg, strokeW, col)
	}
}

func renderCurveCalibrationGauge(tok tokens.Tokens, data asterviz.StandardCurveProjectionData) {
	if !data.HasUnknown || len(data.Points) < 2 {
		return
	}
	lloq := data.Points[0].Conc
	uloq := data.Points[0].Conc
	for _, pt := range data.Points[1:] {
		if pt.Conc < lloq {
			lloq = pt.Conc
		}
		if pt.Conc > uloq {
			uloq = pt.Conc
		}
	}
	if uloq <= lloq {
		return
	}
	flag := geo.RangeIn
	if data.OutOfRange {
		if data.UnknownConc < lloq {
			flag = geo.RangeBelow
		} else {
			flag = geo.RangeAbove
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(fmt.Sprintf("LLOQ %s", formatAxisTick(lloq))).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
			ui.Box().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48))).Children(func() {
				geo.RangeGauge(tok, float32(data.UnknownConc), float32(lloq), float32(uloq),
					geo.WithOutOfRangeState(flag),
					geo.WithRangeLabel("Calibration Range"),
				)
			})
			ui.Text(fmt.Sprintf("ULOQ %s", formatAxisTick(uloq))).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		})
	})
}

func renderCurveBody(tok tokens.Tokens, data asterviz.StandardCurveProjectionData, mobile bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(mobile), s.Align(s.Center)).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(fmt.Sprintf("%s · R² = %.4f", data.EquationText, data.R2)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		})
		renderCurvePlotCanvas(tok, data, 152)
		renderCurveCalibrationGauge(tok, data)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(mobile), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(fmt.Sprintf("%s vs %s", data.YLabel, data.XLabel)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
			)
			ui.Spacer()
			if data.HasUnknown {
				col := tok.Text
				txt := fmt.Sprintf("%s %g → %s", data.YLabel, data.UnknownSignal, data.UnknownText)
				if data.OutOfRange {
					col = toStyleColor(asterviz.EditorialWarmAmber)
					txt = fmt.Sprintf("%s (%s)", txt, data.RangeWarning)
				}
				ui.Text(txt).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Bold),
					s.FontFeatures("tnum"),
					s.TextColor(col),
				)
			}
		})
	})
}

func renderCurveOperate(tok tokens.Tokens, st *SceneCardState, data asterviz.StandardCurveProjectionData, mobile bool) {
	_, deep, _ := editorialSteelColors(tok)
	unkState := data.UnknownStateID
	if unkState == "" {
		unkState = "unknown_od"
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextSection)),
				s.FontWeight(s.Bold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			if data.HasUnknown {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("Unknown "+data.YLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					renderStepperChip(tok, "Decrease Unknown OD", "-", func() {
						if st == nil {
							return
						}
						next := math.Max(data.MinSignal, math.Round((data.UnknownSignal-data.StepSignal)*100)/100)
						st.applyStatePatch(unkState, next)
					})
					ui.Text(fmt.Sprintf("%.2f", data.UnknownSignal)).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Bold),
						s.FontFeatures("tnum"),
						s.TextColor(tok.Text),
					)
					renderStepperChip(tok, "Increase Unknown OD", "+", func() {
						if st == nil {
							return
						}
						next := math.Min(data.MaxSignal, math.Round((data.UnknownSignal+data.StepSignal)*100)/100)
						st.applyStatePatch(unkState, next)
					})
				})
			}
		})

		renderCurvePlotCanvas(tok, data, 164)
		renderCurveCalibrationGauge(tok, data)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(mobile), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("反算浓度").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Text(data.UnknownText).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(deep),
				)
			})
			ui.Spacer()
			ui.Column().Style(s.Align(s.End), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text(data.EquationText).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
				ui.Text(fmt.Sprintf("R² = %.4f · 6 standards", data.R2)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
		})
	})
}

// RenderCurveGalleryComparison renders all 4 densities for Family G in Gallery.
func RenderCurveGalleryComparison(tok tokens.Tokens, st *SceneCardState, mobile bool) ui.Element {
	pad := float32(tok.Spacing24)
	if mobile {
		pad = float32(tok.Spacing12)
	}
	renderBody := func() {
		data := asterviz.BuildStandardCurveProjection(st.Scene)
		renderSliceSection(tok, "Micro · Inline", "28–36 pt", func() {
			RenderStandardCurveProjection(tok, st, data, asterviz.DensityMicro, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Small · Compact", "64–96 pt", func() {
			RenderStandardCurveProjection(tok, st, data, asterviz.DensityCompact, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Medium · Body", "OLS XY curve + crosshair", func() {
			RenderStandardCurveProjection(tok, st, data, asterviz.DensityBody, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Large · Operate", "Interactive standard curve", func() {
			RenderStandardCurveProjection(tok, st, data, asterviz.DensityOperate, mobile, ProjectionRenderOpts{})
		})
	}
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(pad),
		s.Background(tok.Canvas),
		s.Gap(float32(tok.Spacing16)),
	).Children(func() {
		ui.Show(func() bool { return st.Rev.Get()%2 == 0 }, renderBody, renderBody)
	})
}
