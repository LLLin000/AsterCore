package vizui

import (
	"fmt"
	"math"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RenderTimelineStrip renders an editorial horizontal timing track (Micro / Compact / Body)
// without card boxes or heavy chrome.
func RenderTimelineStrip(
	tok tokens.Tokens,
	data asterviz.TimelineStripData,
	density asterviz.DensityLevel,
	mobile bool,
) ui.Element {
	mid, deep, _ := editorialSteelColors(tok)
	if len(data.Milestones) == 0 {
		return ui.Box()
	}

	return ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		if density == asterviz.DensityMicro {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(float32(tok.PillRadius)), s.Background(mid))
				ui.Text(data.Title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Spacer()
				ui.Text(data.TotalDurationText).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
			return
		}

		// Proportional interval bar (0 h / 1 h / 13 h / 14.5 h) vs step-order milestone track
		if data.ScaleMode == "proportional" && data.TotalMinutes > 0 {
			milestones := data.Milestones
			totalMin := data.TotalMinutes
			ui.Box().Style(s.Width(s.Fill), s.Height(56)).Draw(func(p *ui.Painter, r ui.Rect) {
				if r.W <= 20 {
					return
				}
				barY := r.Y + 4
				barH := float32(26)
				x := r.X
				var cumMin float64
				lastTickRight := r.X - 10
				drawTick := func(px float32, label string, isEnd bool) {
					p.StrokePath((&ui.Path{}).MoveTo(px, barY+barH+2).LineTo(px, barY+barH+7), 1, tok.BorderStrong)
					ts := p.ShapeText(label, s.FontSize(float32(tok.TextMeta)), 0)
					tx := px - float32(ts.Width)*0.5
					if tx < lastTickRight+6 {
						if !isEnd {
							return
						}
						tx = lastTickRight + 6
					}
					if tx+float32(ts.Width) > r.X+r.W {
						tx = r.X + r.W - float32(ts.Width)
					}
					if !isEnd && tx+float32(ts.Width) > r.X+r.W-46 {
						return
					}
					p.Text(ts, tx, barY+barH+9, tok.TextMuted)
					lastTickRight = tx + float32(ts.Width)
				}
				drawTick(r.X, "0 h", false)
				for i, m := range milestones {
					w := float32(m.DurationMin/totalMin) * r.W
					if i == len(milestones)-1 {
						w = (r.X + r.W) - x
					}
					if w < 4 {
						w = 4
					}
					col := geometryToneColor(tok, i)
					if i == 0 {
						col = toStyleColor(asterviz.EditorialSteelLight)
						if tok.Dark {
							col = tok.BorderStrong
						}
					} else if i == 1 {
						col = mid
					}
					p.Fill(ui.Rect{X: x, Y: barY, W: w - 1, H: barH}, col, 3)
					if w > 88 {
						lbl := fmt.Sprintf("%s · %s", m.Label, m.DurationText)
						ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
						if float32(ts.Width)+10 <= w {
							p.Text(ts, x+(w-float32(ts.Width))*0.5, barY+(barH-float32(ts.Height))*0.5, contrastInkOnFill(tok))
						}
					}
					cumMin += m.DurationMin
					x += w
					var tickLbl string
					if math.Abs(cumMin-math.Round(cumMin/60)*60) < 0.5 {
						tickLbl = fmt.Sprintf("%.0f h", cumMin/60)
					} else {
						tickLbl = fmt.Sprintf("%.1f h", cumMin/60)
					}
					drawTick(x, tickLbl, i == len(milestones)-1)
				}
			})

			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
				for i, m := range milestones {
					ms := m
					col := geometryToneColor(tok, i)
					if i == 0 {
						col = toStyleColor(asterviz.EditorialSteelLight)
						if tok.Dark {
							col = tok.BorderStrong
						}
					} else if i == 1 {
						col = mid
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(float32(tok.PillRadius)), s.Background(col))
						ui.Text(fmt.Sprintf("%s · %s", ms.Label, ms.DurationText)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
						)
					})
				}
				ui.Spacer()
				ui.Text(data.TotalDurationText).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
			return
		}

		// Clean horizontal timeline with milestone dots on a hairline track (order mode)
		trackH := float32(54)
		if mobile {
			trackH = 58
		}
		milestones := data.Milestones
		ui.Box().Style(s.Width(s.Fill), s.Height(trackH)).Draw(func(p *ui.Painter, r ui.Rect) {
			n := len(milestones)
			if n == 0 || r.W <= 20 {
				return
			}
			padX := float32(32)
			if mobile {
				padX = 24
			}
			if r.W <= padX*2 {
				padX = 12
			}
			yLine := r.Y + 26
			xStart := r.X + padX
			xEnd := r.X + r.W - padX

			p.StrokePath((&ui.Path{}).MoveTo(xStart, yLine).LineTo(xEnd, yLine), 1.5, tok.BorderSubtle)

			lastDurRight := r.X - 10
			lastLblRight := r.X - 10
			for i, m := range milestones {
				t := float32(0)
				if n > 1 {
					if data.ScaleMode == "proportional" {
						t = float32(m.CumulativeFrac)
					} else {
						t = float32(i) / float32(n-1)
					}
				}
				cx := xStart + t*(xEnd-xStart)

				// Active segment up to current milestone
				if i > 0 && m.Active {
					prevT := float32(i-1) / float32(n-1)
					if data.ScaleMode == "proportional" {
						prevT = float32(milestones[i-1].CumulativeFrac)
					}
					px := xStart + prevT*(xEnd-xStart)
					p.StrokePath((&ui.Path{}).MoveTo(px, yLine).LineTo(cx, yLine), 2.0, mid.Alpha(0.75))
				}

				dotR := float32(5.5)
				dotCol := mid
				if !m.Active {
					dotCol = tok.BorderStrong
				}
				p.Fill(ui.Rect{X: cx - dotR, Y: yLine - dotR, W: dotR * 2, H: dotR * 2}, dotCol, dotR)
				p.Border(ui.Rect{X: cx - dotR, Y: yLine - dotR, W: dotR * 2, H: dotR * 2}, tok.Surface, 1.5, dotR)

				// Duration above dot (collision-free)
				durShape := p.ShapeText(m.DurationText, s.FontSize(float32(tok.TextMeta)), 0)
				dx := cx - float32(durShape.Width)*0.5
				if dx < lastDurRight+6 {
					dx = lastDurRight + 6
				}
				if dx+float32(durShape.Width) > r.X+r.W {
					dx = r.X + r.W - float32(durShape.Width)
				}
				durCol := deep
				if !m.Active {
					durCol = tok.TextMuted
				}
				p.Text(durShape, dx, r.Y+4, durCol)
				lastDurRight = dx + float32(durShape.Width)

				// Milestone label below dot (collision-free)
				lblShape := p.ShapeText(m.Label, s.FontSize(float32(tok.TextMeta)), 0)
				lx := cx - float32(lblShape.Width)*0.5
				if lx < lastLblRight+6 {
					lx = lastLblRight + 6
				}
				if lx+float32(lblShape.Width) > r.X+r.W {
					lx = r.X + r.W - float32(lblShape.Width)
				}
				p.Text(lblShape, lx, yLine+11, tok.TextMuted)
				lastLblRight = lx + float32(lblShape.Width)
			}
		})

		ui.Row().Style(s.Width(s.Fill), s.Wrap(mobile), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
			scaleLbl := "Step order"
			if data.ScaleMode == "proportional" {
				scaleLbl = "Time scale · proportional"
			}
			ui.Text(scaleLbl).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
			)
			ui.Spacer()
			ui.Text(data.TotalDurationText).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
			)
		})
	})
}

// RenderEditorialTree renders ANY declarative Composition Tree scene on a calm
// Layer 4 Scientific Editorial paper sheet (zero hardcoded experiment content).
func RenderEditorialTree(tok tokens.Tokens, st *SceneCardState, mobile bool, viewportW float32) ui.Element {
	if st == nil || st.Scene == nil {
		return ui.Box()
	}
	pad := float32(tok.Spacing24)
	gap := float32(tok.Spacing16)
	if mobile {
		pad = float32(tok.Spacing16)
		gap = float32(tok.Spacing12)
	}
	renderSheet := func() {
		renderComponentTreeWithCtx(tok, st, st.Scene, asterviz.SizeMedium, mobile, viewportW)
	}
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(pad),
		s.Background(tok.Surface),
		s.Gap(gap),
	).Children(func() {
		ui.Show(func() bool { return st.Rev.Get()%2 == 0 }, renderSheet, renderSheet)
	})
}

// ResolveManuscriptStepBudget invokes asterviz.ResolveVisualBudget for a mixed-density
// manuscript step (Sample Allocation primary -> Body; Reagent Prep & Timing -> Compact).
func ResolveManuscriptStepBudget(
	dilutionSt *SceneCardState,
	allocSt *SceneCardState,
	viewportW float32,
	prefs asterviz.UserProjectionPrefs,
) []asterviz.ProjectionDecision {
	allocID := "alloc"
	if allocSt != nil && allocSt.Scene != nil {
		allocID = allocSt.Scene.SceneID
	}
	dilID := "dilution"
	if dilutionSt != nil && dilutionSt.Scene != nil {
		dilID = dilutionSt.Scene.SceneID
	}
	reqs := []asterviz.ProjectionRequest{
		{
			ObjectID:           allocID,
			ModuleKind:         "group_table",
			Structure:          asterviz.StructAlignedMatrix,
			ViewportWidth:      viewportW,
			RequestedDensity:   asterviz.DensityBody,
			IsPrimaryObjective: true,
		},
		{
			ObjectID:           dilID,
			ModuleKind:         "calculator",
			Structure:          asterviz.StructSingleDilution,
			ViewportWidth:      viewportW,
			RequestedDensity:   asterviz.DensityBody,
			IsPrimaryObjective: false,
		},
		{
			ObjectID:           "step-timing",
			ModuleKind:         "timeline",
			Structure:          asterviz.StructTimeline,
			ViewportWidth:      viewportW,
			RequestedDensity:   asterviz.DensityBody,
			IsPrimaryObjective: false,
		},
	}
	return asterviz.ResolveVisualBudget(reqs, prefs)
}

// RenderManuscriptStep renders Slice 03: a unified Layer 4 Scientific Editorial Manuscript
// step combining Inline Micro ratio, Margin note, Compact Reagent preparation, Body Sample
// allocation matrix, and Compact Timing strip on a single calm paper sheet (NO card boxes).
func RenderManuscriptStep(
	tok tokens.Tokens,
	mobile bool,
	viewportW float32,
	dilutionSt *SceneCardState,
	allocSt *SceneCardState,
	timeline asterviz.TimelineStripData,
) ui.Element {
	decisions := ResolveManuscriptStepBudget(dilutionSt, allocSt, viewportW, asterviz.UserProjectionPrefs{})
	allocDensity := decisions[0].Density
	dilDensity := decisions[1].Density
	timeDensity := decisions[2].Density

	pad := float32(tok.Spacing24)
	gap := float32(tok.Spacing16)
	if mobile {
		pad = float32(tok.Spacing16)
		gap = float32(tok.Spacing12)
	}

	renderSheet := func() {
		dilData := asterviz.BuildRatioProjection(nil)
		if dilutionSt != nil && dilutionSt.Scene != nil {
			dilData = asterviz.BuildRatioProjection(dilutionSt.Scene)
		}
		allocData := asterviz.BuildAllocationProjection(nil)
		if allocSt != nil && allocSt.Scene != nil {
			allocData = asterviz.BuildAllocationProjection(allocSt.Scene)
		}

		// Step header
		ui.Text("02 · 一抗孵育").Style(
			s.FontSize(float32(tok.TextSection)),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.TextColor(tok.Text),
		)

		// Layer 4 Aside + Margin: prose + inline Micro RatioBar on left, Margin note on right (collapses on mobile)
		proseAndMicro := func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Text("Dilute primary antibodies in blocking buffer at 1:200 and dispense 100 μL per slide. Keep working master mix on ice.").Style(
					s.FontSize(float32(tok.TextBody)),
					s.TextColor(tok.Text),
				)
				RenderRatioProjection(tok, dilutionSt, dilData, asterviz.DensityMicro, mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})
			})
		}
		marginNote := func() {
			ui.Column().Style(
				s.Padding(0, 0, 0, float32(tok.Spacing12)),
				s.Gap(float32(tok.Spacing4)),
			).Children(func() {
				ui.Text("Margin note").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.Text),
				)
				ui.Text("Validate 1:200 dilution on FFPE 4 μm sections; protect fluorophore-conjugated steps from light.").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
				)
			})
		}

		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				proseAndMicro()
				ui.Row().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
					ui.Box().Style(s.Width(2), s.Height(s.Fill), s.Background(tok.BorderSubtle))
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(marginNote)
				})
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing24))).Children(func() {
				proseAndMicro()
				ui.Row().Style(s.Width(212), s.Gap(0)).Children(func() {
					ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(tok.BorderSubtle))
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(marginNote)
				})
			})
		}

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

		// Section: Reagent preparation (budget-demoted to Compact)
		ui.Text("Reagent preparation").Style(
			s.FontSize(float32(tok.TextSection)),
			s.FontWeight(s.Bold),
			s.TextColor(tok.Text),
		)
		RenderRatioProjection(tok, dilutionSt, dilData, dilDensity, mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

		// Section: Sample allocation (primary objective -> Body)
		ui.Text("Sample allocation").Style(
			s.FontSize(float32(tok.TextSection)),
			s.FontWeight(s.Bold),
			s.TextColor(tok.Text),
		)
		RenderAllocationProjection(tok, allocSt, allocData, allocDensity, mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

		// Section: Timing (budget-demoted to Compact)
		ui.Text("Timing").Style(
			s.FontSize(float32(tok.TextSection)),
			s.FontWeight(s.Bold),
			s.TextColor(tok.Text),
		)
		RenderTimelineStrip(tok, timeline, timeDensity, mobile)
	}

	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(pad),
		s.Background(tok.Surface),
		s.Gap(gap),
	).Children(func() {
		if dilutionSt != nil && allocSt != nil {
			ui.Show(func() bool { return (dilutionSt.Rev.Get()+allocSt.Rev.Get())%2 == 0 }, renderSheet, renderSheet)
		} else {
			renderSheet()
		}
	})
}

// RenderRatioGalleryComparison renders all 4 densities (Micro / Small / Medium / Large)
// of the same dilution InteractiveScene side-by-side vertically in the Gallery.
func RenderRatioGalleryComparison(tok tokens.Tokens, st *SceneCardState, mobile bool) ui.Element {
	pad := float32(tok.Spacing24)
	if mobile {
		pad = float32(tok.Spacing12)
	}
	renderBody := func() {
		data := asterviz.BuildRatioProjection(st.Scene)
		renderSliceSection(tok, "Micro · Inline", "28–36 pt", func() {
			RenderRatioProjection(tok, st, data, asterviz.DensityMicro, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Small · Compact", "64–96 pt", func() {
			RenderRatioProjection(tok, st, data, asterviz.DensityCompact, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Medium · Body", "140–200 pt", func() {
			RenderRatioProjection(tok, st, data, asterviz.DensityBody, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Large · Operate", "Interactive workbench", func() {
			RenderRatioProjection(tok, st, data, asterviz.DensityOperate, mobile, ProjectionRenderOpts{})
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

// RenderAllocationGalleryComparison renders all 4 densities (Micro / Small / Medium / Large)
// of the same sample allocation InteractiveScene in the Gallery.
func RenderAllocationGalleryComparison(tok tokens.Tokens, st *SceneCardState, mobile bool) ui.Element {
	pad := float32(tok.Spacing24)
	if mobile {
		pad = float32(tok.Spacing12)
	}
	renderBody := func() {
		data := asterviz.BuildAllocationProjection(st.Scene)
		renderSliceSection(tok, "Micro · Inline", "28–36 pt", func() {
			RenderAllocationProjection(tok, st, data, asterviz.DensityMicro, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Small · Compact", "64–92 pt", func() {
			RenderAllocationProjection(tok, st, data, asterviz.DensityCompact, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Medium · Body", "Aligned matrix", func() {
			RenderAllocationProjection(tok, st, data, asterviz.DensityBody, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Large · Operate", "Interactive sample workbench", func() {
			RenderAllocationProjection(tok, st, data, asterviz.DensityOperate, mobile, ProjectionRenderOpts{})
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

func renderSliceSection(tok tokens.Tokens, title, hint string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(hint).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
			)
		})
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
			s.Background(tok.Surface),
			s.Radius(float32(tok.PanelRadius)),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Children(body)
	})
}
