package vizui

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ProjectionRenderOpts configures shared Editorial projection rendering across
// Gallery comparisons and Manuscript embedding.
type ProjectionRenderOpts struct {
	EmbeddedInManuscript bool
	ShowDensityTag       bool
}

func editorialSteelColors(tok tokens.Tokens) (mid, deep, mist s.Color) {
	mid = toStyleColor(asterviz.EditorialSteelBlue)
	deep = toStyleColor(asterviz.EditorialSteelDeep)
	mist = toStyleColor(asterviz.EditorialSteelMist)
	if tok.Dark {
		deep = toStyleColor(asterviz.EditorialSteelLight)
		mist = tok.Elevated
	}
	return mid, deep, mist
}

func editorialPassColor(tok tokens.Tokens) s.Color {
	return tok.Success
}

func ratioDenomFromOption(opt string) string {
	opt = strings.TrimSpace(opt)
	if idx := strings.Index(opt, ":"); idx >= 0 {
		return strings.TrimSpace(opt[idx+1:])
	}
	return opt
}

// RenderRatioProjection renders a single-step dilution / reagent prep object across
// all 4 semantic density levels (Micro / Compact / Body / Operate) using a quantitative
// RatioBar-first Editorial visual language (no dominating container tubes).
func RenderRatioProjection(
	tok tokens.Tokens,
	st *SceneCardState,
	data asterviz.RatioProjectionData,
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
			renderRatioMicro(tok, data)
		case asterviz.DensityCompact:
			renderRatioCompact(tok, data, mobile)
		case asterviz.DensityBody:
			renderRatioBody(tok, data, mobile)
		case asterviz.DensityOperate:
			renderRatioOperate(tok, st, data, mobile)
		}
	})
}

func drawProportionalRatioTrack(p *ui.Painter, r ui.Rect, tok tokens.Tokens, frac float64, barH float32) {
	mid, _, mist := editorialSteelColors(tok)
	track := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: barH}
	rad := float32(4)
	if barH <= 8 {
		rad = 3
	}
	p.Fill(track, mist, rad)
	p.Border(track, tok.BorderSubtle, 1, rad)

	if frac <= 0 {
		return
	}
	w := float32(frac) * r.W
	if w < 3 {
		w = 3
	}
	if w > r.W {
		w = r.W
	}
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: barH}, mid, rad)
}

// Micro · Inline (24–36 pt): [1:200] [====ratio bar====] [9.6 μL → 1.92 mL]
func renderRatioMicro(tok tokens.Tokens, data asterviz.RatioProjectionData) {
	var frac float64
	if len(data.Segments) > 0 {
		frac = data.Segments[0].Fraction
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(28),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		ui.Text(data.RatioLabel).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.TextColor(tok.TextMuted),
		)
		ui.Box().Style(s.Grow(1), s.MinWidth(48), s.Height(6)).Draw(func(p *ui.Painter, r ui.Rect) {
			drawProportionalRatioTrack(p, r, tok, frac, 6)
		})
		ui.Text(fmt.Sprintf("%s → %s", data.StockVolText, data.TargetVolText)).Style(
			s.FontSize(float32(tok.TextData)),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.TextColor(tok.Text),
		)
	})
}

// Compact · Small (64–96 pt): Header + 10px RatioBar + 2-part summary line
func renderRatioCompact(tok tokens.Tokens, data asterviz.RatioProjectionData, mobile bool) {
	mid, _, _ := editorialSteelColors(tok)
	var frac float64
	if len(data.Segments) > 0 {
		frac = data.Segments[0].Fraction
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(data.RatioLabel).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		})

		ui.Box().Style(s.Width(s.Fill), s.Height(10)).Draw(func(p *ui.Painter, r ui.Rect) {
			drawProportionalRatioTrack(p, r, tok, frac, 10)
		})

		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(mobile),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Box().Style(
					s.Width(6),
					s.Height(6),
					s.Radius(float32(tok.PillRadius)),
					s.Background(mid),
				)
				ui.Text(fmt.Sprintf("Ab stock %s", data.StockVolText)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
			ui.Spacer()
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(fmt.Sprintf("Diluent %s", data.DiluentVolText)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
				ui.Text(data.TargetVolText).Style(
					s.FontSize(float32(tok.TextBody)),
					s.FontWeight(s.Bold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
		})
	})
}

func renderRatioBarWithIntegratedLeader(tok tokens.Tokens, data asterviz.RatioProjectionData, barH float32, note string) {
	mid, deep, _ := editorialSteelColors(tok)
	var frac float64
	pctText := "0.50%"
	diluentPctText := "99.50%"
	if len(data.Segments) >= 2 {
		frac = data.Segments[0].Fraction
		pctText = data.Segments[0].PctText
		diluentPctText = data.Segments[1].PctText
	}
	leftLabel := fmt.Sprintf("%s Ab stock", pctText)
	if note != "" {
		leftLabel = fmt.Sprintf("%s · %s", pctText, note)
	}
	rightLabel := fmt.Sprintf("%s Diluent", diluentPctText)

	totalH := barH + 28
	ui.Box().Style(s.Width(s.Fill), s.Height(totalH)).Draw(func(p *ui.Painter, r ui.Rect) {
		drawProportionalRatioTrack(p, r, tok, frac, barH)

		// Integrated L-shaped hairline leader directly from the trace segment
		anchorX := r.X + 1.5
		barBottom := r.Y + barH
		leaderY := barBottom + 14
		leader := (&ui.Path{}).
			MoveTo(anchorX, barBottom).
			LineTo(anchorX, leaderY).
			LineTo(anchorX+20, leaderY)
		p.StrokePath(leader, 1.2, mid.Alpha(0.75))

		p.Text(
			p.ShapeText(leftLabel, s.FontSize(float32(tok.TextMeta)), 0),
			anchorX+24,
			barBottom+7,
			deep,
		)

		rightShape := p.ShapeText(rightLabel, s.FontSize(float32(tok.TextMeta)), 0)
		rw := float32(rightShape.Width)
		if r.X+r.W-rw > anchorX+160 {
			p.Text(rightShape, r.X+r.W-rw, barBottom+7, tok.TextMuted)
		}
	})
}

// Body · Medium (140–200 pt): Manuscript primary figure, paired KPIs or fused equation + integrated L-leader bar
func renderRatioBody(tok tokens.Tokens, data asterviz.RatioProjectionData, mobile bool) {
	_, deep, _ := editorialSteelColors(tok)
	passCol := editorialPassColor(tok)

	if data.LayoutStyle == "fused" {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
			if data.Kicker != "" {
				ui.Text(data.Kicker).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.TextMuted),
				)
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(data.Title).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(s.Bold),
					s.TextColor(tok.Text),
				)
				ui.Spacer()
				ui.Text(data.RatioLabel).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})

			renderRatioBarWithIntegratedLeader(tok, data, 18, "")

			// Single-source fused equation row: Stock + Diluent = Working solution
			if mobile {
				midCol, _, _ := editorialSteelColors(tok)
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(data.StockVolText).Style(
								s.FontSize(float32(tok.TextSection)),
								s.FontWeight(s.Bold),
								s.FontFeatures("tnum"),
								s.TextColor(deep),
							)
							ui.Text(data.StockLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
						ui.Spacer()
						ui.Text("+").Style(s.FontSize(float32(tok.TextSection)), s.TextColor(tok.TextMuted))
						ui.Spacer()
						ui.Column().Style(s.Align(s.End), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(data.DiluentVolText).Style(
								s.FontSize(float32(tok.TextSection)),
								s.FontWeight(s.Bold),
								s.FontFeatures("tnum"),
								s.TextColor(tok.Text),
							)
							ui.Text(data.DiluentLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
					})
					// Converging bracket arrow: Stock + Diluent -> Working solution
					ui.Box().Style(s.Width(s.Fill), s.Height(18)).Draw(func(p *ui.Painter, r ui.Rect) {
						xL := r.X + 24
						xR := r.X + r.W - 24
						cx := r.X + r.W*0.5
						p.StrokePath((&ui.Path{}).MoveTo(xL, r.Y+2).LineTo(xL, r.Y+8).LineTo(xR, r.Y+8).LineTo(xR, r.Y+2), 1.1, tok.BorderStrong)
						p.StrokePath((&ui.Path{}).MoveTo(cx, r.Y+8).LineTo(cx, r.Y+16), 1.2, midCol)
						p.StrokePath((&ui.Path{}).MoveTo(cx-4, r.Y+12).LineTo(cx, r.Y+16).LineTo(cx+4, r.Y+12), 1.2, midCol)
					})
					ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(data.TotalLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Text(data.TargetVolText).Style(
							s.FontSize(float32(tok.TextSection)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
					})
				})
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
					ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(data.StockVolText).Style(
							s.FontSize(float32(tok.TextSection)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(deep),
						)
						ui.Text(data.StockLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
					ui.Text("+").Style(s.FontSize(float32(tok.TextSection)), s.TextColor(tok.TextMuted))
					ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(data.DiluentVolText).Style(
							s.FontSize(float32(tok.TextSection)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
						ui.Text(data.DiluentLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
					ui.Text("=").Style(s.FontSize(float32(tok.TextSection)), s.TextColor(tok.TextMuted))
					ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(data.TargetVolText).Style(
							s.FontSize(float32(tok.TextSection)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
						ui.Text(data.TotalLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
				})
			}

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(data.FormulaShort).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
				ui.Spacer()
				rightMeta := "Volumetric composition"
				rightCol := tok.TextMuted
				if data.HasConstraint {
					rightMeta = "✓ " + data.ConstraintText
					rightCol = passCol
					if !data.AllConstraintsOK {
						rightMeta = "! " + data.ConstraintText
						rightCol = tok.Danger
					}
				}
				ui.Text(rightMeta).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(rightCol))
			})
		})
		return
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Text(fmt.Sprintf("%s · %s", data.Title, data.RatioLabel)).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.TextColor(tok.TextMuted),
		)

		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(mobile),
			s.Gap(float32(tok.Spacing24)),
		).Children(func() {
			ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("母液").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Text(data.StockVolText).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(deep),
				)
			})
			ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("目标总量").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Text(data.TargetVolText).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
		})

		renderRatioBarWithIntegratedLeader(tok, data, 18, "")

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.StockVolText).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(data.DiluentVolText).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
			)
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.FormulaShort).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
			ui.Spacer()
			if data.ConstraintText != "" {
				col := passCol
				prefix := "✓ "
				if !data.ConstraintOK {
					col = tok.Danger
					prefix = "! "
				}
				ui.Text(prefix+data.ConstraintText).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.TextColor(col),
				)
			}
		})
	})
}

// Operate · Large: Interactive RatioBar workbench (0 LLM calls) with ratio pills,
// volume slider/stepper, integrated hairline leader, and precision readouts.
func renderRatioOperate(tok tokens.Tokens, st *SceneCardState, data asterviz.RatioProjectionData, mobile bool) {
	mid, deep, _ := editorialSteelColors(tok)
	passCol := editorialPassColor(tok)
	ratioState := data.RatioStateID
	if ratioState == "" {
		ratioState = "ratio_denom"
	}
	volState := data.TargetVolState
	if volState == "" {
		volState = "target_vol"
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		// Header: Title + clickable ratio pills
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(mobile),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextSection)),
				s.FontWeight(s.Bold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				for _, opt := range data.RatioOptions {
					raw := opt
					denom := ratioDenomFromOption(raw)
					disp := "1:" + denom
					active := strings.EqualFold(disp, data.RatioLabel)
					bg := tok.Elevated
					bd := tok.BorderSubtle
					fg := tok.TextMuted
					if active {
						bg = mid.Alpha(0.14)
						bd = mid
						fg = deep
					}
					btn := ui.ButtonBase().Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(bd),
					)
					btn.Label(disp)
					if st != nil {
						btn.OnClick(func() {
							st.applyStatePatch(ratioState, denom)
						})
					}
					btn.Children(func() {
						ui.Text(disp).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(fg),
						)
					})
				}
			})
		})

		// Interactive target volume row + proportional slider track
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("Target volume").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
				)
				ui.Spacer()
				renderStepperChip(tok, "Decrease Target Volume", "-", func() {
					if st == nil {
						return
					}
					next := math.Max(data.MinVolML, math.Round((data.TargetVolML-data.StepVolML)*100)/100)
					st.applyStatePatch(volState, next)
				})
				ui.Text(data.TargetVolText).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Bold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				renderStepperChip(tok, "Increase Target Volume", "+", func() {
					if st == nil {
						return
					}
					next := math.Min(data.MaxVolML, math.Round((data.TargetVolML+data.StepVolML)*100)/100)
					st.applyStatePatch(volState, next)
				})
			})

			// Hairline interactive slider track
			span := data.MaxVolML - data.MinVolML
			if span <= 0 {
				span = 1
			}
			posFrac := (data.TargetVolML - data.MinVolML) / span
			if posFrac < 0 {
				posFrac = 0
			}
			if posFrac > 1 {
				posFrac = 1
			}
			var sliderRect ui.Rect
			slider := ui.Box().Style(s.Width(s.Fill), s.Height(16)).Draw(func(p *ui.Painter, r ui.Rect) {
				sliderRect = r
				cy := r.Y + r.H*0.5
				p.Fill(ui.Rect{X: r.X, Y: cy - 1.5, W: r.W, H: 3}, tok.BorderSubtle, 1.5)
				knobX := r.X + float32(posFrac)*r.W
				p.Fill(ui.Rect{X: r.X, Y: cy - 1.5, W: knobX - r.X, H: 3}, mid, 1.5)
				p.Fill(ui.Rect{X: knobX - 5, Y: cy - 5, W: 10, H: 10}, tok.Surface, 5)
				p.Border(ui.Rect{X: knobX - 5, Y: cy - 5, W: 10, H: 10}, mid, 1.5, 5)
			})
			if st != nil {
				slider.OnPointer(func(ev ui.PointerEvent) {
					if (ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove) && ev.Button == 0 && sliderRect.W > 0 {
						f := float64(ev.X-sliderRect.X) / float64(sliderRect.W)
						if f < 0 {
							f = 0
						}
						if f > 1 {
							f = 1
						}
						val := math.Round((data.MinVolML+f*span)*100) / 100
						st.applyStatePatch(volState, val)
					}
				})
			}
		})

		note := ""
		if len(data.Segments) > 0 && data.Segments[0].IsTrace {
			note = data.Segments[0].NonProportionalNote
		}
		renderRatioBarWithIntegratedLeader(tok, data, 22, note)

		// Two prominent quantitative readout columns
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(mobile),
			s.Gap(float32(tok.Spacing24)),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(140), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("母液").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Text(fmt.Sprintf("%.2f μL", data.StockVolUL)).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(deep),
				)
				ui.Text("Stock aliquot").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(140), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("稀释液").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Text(fmt.Sprintf("%.2f μL", data.DiluentVolUL)).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				ui.Text("Buffer volume").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
		})

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			statusCol := passCol
			prefix := "✓ "
			if !data.ConstraintOK {
				statusCol = tok.Danger
				prefix = "! "
			}
			ui.Text(fmt.Sprintf("%sTotal %s · %s", prefix, data.TargetVolText, data.ConstraintText)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(statusCol),
			)
			ui.Spacer()
			ui.Text(data.FormulaLaw).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		})
	})
}

func renderStepperChip(tok tokens.Tokens, label, glyph string, onClick func()) {
	btn := ui.ButtonBase().Style(
		s.Width(24),
		s.Height(24),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	btn.Label(label)
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		ui.Text(glyph).Style(
			s.FontSize(float32(tok.TextData)),
			s.FontWeight(s.Semibold),
			s.TextColor(tok.Text),
		)
	})
}
