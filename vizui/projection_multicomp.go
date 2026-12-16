package vizui

import (
	"fmt"
	"math"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func multiToneColor(tok tokens.Tokens, toneIdx int) s.Color {
	switch toneIdx {
	case 0: // 10x PBS: deep steel
		if tok.Dark {
			return toStyleColor(asterviz.EditorialSteelBlue)
		}
		return toStyleColor(asterviz.EditorialSteelDeep)
	case 1: // BSA 10%: sage teal / emerald
		pal := tokens.CategoricalPalette(tok.Dark)
		if len(pal) > 1 {
			return pal[1]
		}
		return tok.Success
	case 2: // Triton X-100 10%: warm amber (trace highlight)
		return toStyleColor(asterviz.EditorialWarmAmber)
	default: // ddH2O balance: soft neutral mist
		if tok.Dark {
			return tok.Elevated
		}
		return toStyleColor(asterviz.EditorialSteelMist)
	}
}

func drawMultiStackedBar(p *ui.Painter, r ui.Rect, tok tokens.Tokens, items []asterviz.MultiComponentItem, barH float32) float32 {
	track := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: barH}
	rad := float32(4)
	if barH <= 8 {
		rad = 3
	}
	p.Fill(track, tok.Elevated, rad)

	x := r.X
	traceCenterX := float32(-1)
	for i, it := range items {
		w := float32(it.Fraction) * r.W
		if it.Fraction > 0 && it.Fraction < 0.02 && w < 3 {
			w = 3
		}
		if i == len(items)-1 {
			w = (r.X + r.W) - x
		}
		if w <= 0 {
			continue
		}
		col := multiToneColor(tok, it.ToneIndex)
		p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: barH}, col, 0)
		if it.IsTrace {
			traceCenterX = x + w*0.5
		}
		x += w
	}
	p.Border(track, tok.BorderSubtle, 1, rad)
	return traceCenterX
}

// RenderMultiComponentProjection renders a multi-reagent mix across all 4 semantic densities.
func RenderMultiComponentProjection(
	tok tokens.Tokens,
	st *SceneCardState,
	data asterviz.MultiComponentProjectionData,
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
			renderMultiMicro(tok, data, mobile)
		case asterviz.DensityCompact:
			renderMultiCompact(tok, data, mobile)
		case asterviz.DensityBody:
			renderMultiBody(tok, data, mobile)
		case asterviz.DensityOperate:
			renderMultiOperate(tok, st, data, mobile)
		}
	})
}

func renderMultiMicro(tok tokens.Tokens, data asterviz.MultiComponentProjectionData, mobile bool) {
	items := data.Items
	ui.Row().Style(
		s.Width(s.Fill),
		s.MinHeight(28),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(48), s.Height(6)).Draw(func(p *ui.Painter, r ui.Rect) {
			drawMultiStackedBar(p, r, tok, items, 6)
		})
		lbl := fmt.Sprintf("%d components → %s", len(items), data.TotalVolText)
		if mobile {
			lbl = fmt.Sprintf("%d parts → %s", len(items), data.TotalVolText)
		}
		ui.Text(lbl).Style(
			s.FontSize(float32(tok.TextData)),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.TextColor(tok.Text),
		)
	})
}

func renderMultiCompact(tok tokens.Tokens, data asterviz.MultiComponentProjectionData, mobile bool) {
	items := data.Items
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(data.TotalVolText).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Bold),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
			)
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(10)).Draw(func(p *ui.Painter, r ui.Rect) {
			drawMultiStackedBar(p, r, tok, items, 10)
		})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing12))).Children(func() {
			for _, it := range items {
				item := it
				col := multiToneColor(tok, item.ToneIndex)
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(float32(tok.PillRadius)), s.Background(col))
					ui.Text(fmt.Sprintf("%s %s", item.Name, item.VolumeText)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				})
			}
		})
	})
}

func renderMultiBarWithTraceLeader(tok tokens.Tokens, items []asterviz.MultiComponentItem, barH float32) {
	amber := toStyleColor(asterviz.EditorialWarmAmber)
	var traceLabel string
	for _, it := range items {
		if it.IsTrace {
			traceLabel = fmt.Sprintf("%s %s (%s) · %s", it.Name, it.VolumeText, it.PctText, "hairline")
			break
		}
	}
	totalH := barH + 26
	ui.Box().Style(s.Width(s.Fill), s.Height(totalH)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx := drawMultiStackedBar(p, r, tok, items, barH)
		if cx >= 0 && traceLabel != "" {
			barBottom := r.Y + barH
			leaderY := barBottom + 13
			leader := (&ui.Path{}).MoveTo(cx, barBottom).LineTo(cx, leaderY).LineTo(cx+18, leaderY)
			p.StrokePath(leader, 1.2, amber.Alpha(0.85))
			p.Text(p.ShapeText(traceLabel, s.FontSize(float32(tok.TextMeta)), 0), cx+22, barBottom+6, tok.TextMuted)
		}
	})
}

func renderMultiComponentTable(tok tokens.Tokens, items []asterviz.MultiComponentItem, mobile bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		for _, it := range items {
			item := it
			col := multiToneColor(tok, item.ToneIndex)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(col))
				ui.Text(item.Name).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.Text),
				)
				if !mobile {
					ui.Text(item.StockLabel).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					)
				}
				ui.Spacer()
				ui.Text(item.VolumeText).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				ui.Box().Style(s.Width(56), s.Align(s.End)).Children(func() {
					ui.Text(item.PctText).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				})
			})
		}
	})
}

func renderMultiBody(tok tokens.Tokens, data asterviz.MultiComponentProjectionData, mobile bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(data.TotalVolText).Style(
				s.FontSize(float32(tok.TextSection)),
				s.FontWeight(s.Bold),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
			)
		})
		renderMultiBarWithTraceLeader(tok, data.Items, 18)
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
		renderMultiComponentTable(tok, data.Items, mobile)
	})
}

func renderMultiOperate(tok tokens.Tokens, st *SceneCardState, data asterviz.MultiComponentProjectionData, mobile bool) {
	totalState := data.TotalStateID
	if totalState == "" {
		totalState = "multi_total_vol"
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(mobile), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextSection)),
				s.FontWeight(s.Bold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("Total").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				renderStepperChip(tok, "Decrease Mix Volume", "-", func() {
					if st == nil {
						return
					}
					next := math.Max(data.MinVolML, data.TotalVolML-data.StepVolML)
					st.applyStatePatch(totalState, next)
				})
				ui.Text(data.TotalVolText).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Bold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				renderStepperChip(tok, "Increase Mix Volume", "+", func() {
					if st == nil {
						return
					}
					next := math.Min(data.MaxVolML, data.TotalVolML+data.StepVolML)
					st.applyStatePatch(totalState, next)
				})
			})
		})

		renderMultiBarWithTraceLeader(tok, data.Items, 20)
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
		renderMultiComponentTable(tok, data.Items, mobile)
		ui.Text(data.FormulaNote).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
		)
	})
}

// RenderMultiCompGalleryComparison renders all 4 densities for Family B in Gallery.
func RenderMultiCompGalleryComparison(tok tokens.Tokens, st *SceneCardState, mobile bool) ui.Element {
	pad := float32(tok.Spacing24)
	if mobile {
		pad = float32(tok.Spacing12)
	}
	renderBody := func() {
		data := asterviz.BuildMultiComponentProjection(st.Scene)
		renderSliceSection(tok, "Micro · Inline", "28–36 pt", func() {
			RenderMultiComponentProjection(tok, st, data, asterviz.DensityMicro, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Small · Compact", "64–96 pt", func() {
			RenderMultiComponentProjection(tok, st, data, asterviz.DensityCompact, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Medium · Body", "Stacked bar + breakdown", func() {
			RenderMultiComponentProjection(tok, st, data, asterviz.DensityBody, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Large · Operate", "Interactive mix workbench", func() {
			RenderMultiComponentProjection(tok, st, data, asterviz.DensityOperate, mobile, ProjectionRenderOpts{})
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
