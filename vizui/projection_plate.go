package vizui

import (
	"fmt"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func plateGroupColor(tok tokens.Tokens, toneIdx int) s.Color {
	pal := tokens.CategoricalPalette(tok.Dark)
	switch toneIdx % 4 {
	case 0: // Ctrl: neutral slate
		return tok.TextMuted
	case 1: // Low: soft steel mist
		return toStyleColor(asterviz.EditorialSteelLight)
	case 2: // Mid: steel blue
		return toStyleColor(asterviz.EditorialSteelBlue)
	default: // High: deep steel / emerald
		if tok.Dark && len(pal) > 1 {
			return pal[1]
		}
		return toStyleColor(asterviz.EditorialSteelDeep)
	}
}

// RenderPlateProjection renders a 96-well plate layout across all 4 semantic densities.
func RenderPlateProjection(
	tok tokens.Tokens,
	st *SceneCardState,
	data asterviz.PlateProjectionData,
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
			renderPlateMicro(tok, data)
		case asterviz.DensityCompact:
			renderPlateCompact(tok, data, mobile)
		case asterviz.DensityBody:
			renderPlateGridCore(tok, nil, data, mobile, false)
		case asterviz.DensityOperate:
			renderPlateOperate(tok, st, data, mobile)
		}
	})
}

func renderPlateMicro(tok tokens.Tokens, data asterviz.PlateProjectionData) {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(28), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		for _, g := range data.Groups {
			col := plateGroupColor(tok, g.ToneIndex)
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(col))
		}
		ui.Text(data.Title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		ui.Spacer()
		ui.Text(fmt.Sprintf("%d / %d wells · %d groups", data.OccupiedWells, data.TotalWells, len(data.Groups))).Style(
			s.FontSize(float32(tok.TextData)),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.TextColor(tok.Text),
		)
	})
}

func renderPlateCompact(tok tokens.Tokens, data asterviz.PlateProjectionData, mobile bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(fmt.Sprintf("%d/%d wells", data.OccupiedWells, data.TotalWells)).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Bold),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
			)
		})

		ui.Row().Style(s.Width(s.Fill), s.Wrap(mobile), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			wells := data.Wells
			ui.Box().Style(s.Width(104), s.Height(64), s.Radius(tok.InnerControlRadius(tok.Spacing4)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Draw(func(p *ui.Painter, r ui.Rect) {
				pad := float32(6)
				cellW := (r.W - pad*2) / 12
				cellH := (r.H - pad*2) / 8
				rad := float32(2.2)
				for _, w := range wells {
					cx := r.X + pad + (float32(w.Col)+0.5)*cellW
					cy := r.Y + pad + (float32(w.Row)+0.5)*cellH
					wr := ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}
					if w.Occupied {
						p.Fill(wr, plateGroupColor(tok, w.ToneIndex), rad)
					} else {
						p.Border(wr, tok.BorderSubtle, 0.8, rad)
					}
				}
			})

			ui.Row().Style(s.Grow(1), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
				for _, g := range data.Groups {
					grp := g
					col := plateGroupColor(tok, grp.ToneIndex)
					ui.Row().Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.Elevated),
						s.BorderWidth(1),
						s.BorderColor(tok.BorderSubtle),
						s.Align(s.Center),
						s.Gap(float32(tok.Spacing4)),
					).Children(func() {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(float32(tok.PillRadius)), s.Background(col))
						ui.Text(fmt.Sprintf("%s %d", grp.Label, grp.Count)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
					})
				}
			})
		})
	})
}

func renderPlateGridCore(
	tok tokens.Tokens,
	st *SceneCardState,
	data asterviz.PlateProjectionData,
	mobile bool,
	interactive bool,
) {
	gridH := float32(220)
	if mobile {
		gridH = 180
	}
	wells := data.Wells
	selWell := data.SelectedWell
	var gridRect ui.Rect
	const padL, padT, padR, padB float32 = 22, 18, 6, 6

	boxStyle := []s.Attr{
		s.Width(s.Fill),
		s.Height(gridH),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	}
	if !mobile {
		boxStyle = append(boxStyle, s.MaxWidth(420))
	}
	canvas := ui.Box().Style(boxStyle...).Draw(func(p *ui.Painter, r ui.Rect) {
		gridRect = r
		innerW := r.W - padL - padR
		innerH := r.H - padT - padB
		if innerW <= 0 || innerH <= 0 {
			return
		}
		cellW := innerW / 12
		cellH := innerH / 8
		wellR := cellW * 0.34
		if cellH*0.34 < wellR {
			wellR = cellH * 0.34
		}
		if wellR < 4 {
			wellR = 4
		}

		// Column headers 1..12
		for c := 0; c < 12; c++ {
			lbl := fmt.Sprintf("%d", c+1)
			ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
			cx := r.X + padL + (float32(c)+0.5)*cellW - float32(ts.Width)*0.5
			p.Text(ts, cx, r.Y+3, tok.TextMuted)
		}
		// Row headers A..H
		rowLetters := "ABCDEFGH"
		for rw := 0; rw < 8; rw++ {
			lbl := string(rowLetters[rw])
			ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
			cy := r.Y + padT + (float32(rw)+0.5)*cellH - float32(ts.Height)*0.5
			p.Text(ts, r.X+6, cy, tok.TextMuted)
		}

		for _, w := range wells {
			cx := r.X + padL + (float32(w.Col)+0.5)*cellW
			cy := r.Y + padT + (float32(w.Row)+0.5)*cellH
			wr := ui.Rect{X: cx - wellR, Y: cy - wellR, W: wellR * 2, H: wellR * 2}
			if w.Occupied {
				p.Fill(wr, plateGroupColor(tok, w.ToneIndex), wellR)
			} else {
				emptyRing := tok.BorderSubtle
				if tok.Dark {
					emptyRing = tok.BorderStrong
				}
				p.Fill(wr, tok.Surface, wellR)
				p.Border(wr, emptyRing, 1, wellR)
			}
			if interactive && w.Label == selWell {
				halo := ui.Rect{X: wr.X - 2.5, Y: wr.Y - 2.5, W: wr.W + 5, H: wr.H + 5}
				p.Border(halo, tok.Text, 1.6, wellR+2.5)
			}
		}
	})

	if interactive && st != nil {
		selState := data.SelectionStateID
		if selState == "" {
			selState = "selected_well"
		}
		canvas.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress || ev.Button != 0 || gridRect.W <= 0 {
				return
			}
			innerW := gridRect.W - padL - padR
			innerH := gridRect.H - padT - padB
			col := int((ev.X - (gridRect.X + padL)) / (innerW / 12))
			row := int((ev.Y - (gridRect.Y + padT)) / (innerH / 8))
			if row >= 0 && row < 8 && col >= 0 && col < 12 {
				lbl := fmt.Sprintf("%c%d", "ABCDEFGH"[row], col+1)
				st.applyStatePatch(selState, lbl)
			}
		})
	}

	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
		for _, g := range data.Groups {
			grp := g
			col := plateGroupColor(tok, grp.ToneIndex)
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(col))
				ui.Text(fmt.Sprintf("%s (%d)", grp.Label, grp.Count)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
			geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(11), geo.WithStatusLabel("有效"))
			ui.Text("有效").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
			geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(11), geo.WithStatusLabel("空孔"))
			ui.Text("空孔").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
		})
		ui.Spacer()
		ui.Text(fmt.Sprintf("%d / %d wells", data.OccupiedWells, data.TotalWells)).Style(
			s.FontSize(float32(tok.TextData)),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.TextColor(tok.Text),
		)
	})
}

func renderPlateOperate(tok tokens.Tokens, st *SceneCardState, data asterviz.PlateProjectionData, mobile bool) {
	repState := data.RepsStateID
	if repState == "" {
		repState = "plate_replicates"
	}
	selState := data.SelectionStateID
	if selState == "" {
		selState = "selected_well"
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextSection)),
				s.FontWeight(s.Bold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			if data.HasReplicates {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("Replicates").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					renderStepperChip(tok, "Decrease Plate Reps", "-", func() {
						if st == nil {
							return
						}
						next := data.Replicates - 1
						if next < data.MinReps {
							next = data.MinReps
						}
						st.applyStatePatch(repState, next)
					})
					ui.Text(fmt.Sprintf("%d", data.Replicates)).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Bold),
						s.FontFeatures("tnum"),
						s.TextColor(tok.Text),
					)
					renderStepperChip(tok, "Increase Plate Reps", "+", func() {
						if st == nil {
							return
						}
						next := data.Replicates + 1
						if next > data.MaxReps {
							next = data.MaxReps
						}
						st.applyStatePatch(repState, next)
					})
				})
			}
		})

		renderPlateGridCore(tok, st, data, mobile, true)

		if data.SelectedSummary != "" || st != nil {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(data.SelectedSummary).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
				ui.Spacer()
				b2Btn := ui.ButtonBase().Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.Elevated),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
				)
				b2Btn.Label("Select B2")
				if st != nil {
					b2Btn.OnClick(func() {
						st.applyStatePatch(selState, "B2")
					})
				}
				b2Btn.Children(func() {
					ui.Text("Inspect B2").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
				})
			})
		}
	})
}

// RenderPlateGalleryComparison renders all 4 densities for Family E in Gallery.
func RenderPlateGalleryComparison(tok tokens.Tokens, st *SceneCardState, mobile bool) ui.Element {
	pad := float32(tok.Spacing24)
	if mobile {
		pad = float32(tok.Spacing12)
	}
	renderBody := func() {
		data := asterviz.BuildPlateProjection(st.Scene)
		renderSliceSection(tok, "Micro · Inline", "28–36 pt", func() {
			RenderPlateProjection(tok, st, data, asterviz.DensityMicro, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Small · Compact", "64–92 pt", func() {
			RenderPlateProjection(tok, st, data, asterviz.DensityCompact, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Medium · Body", "8×12 well matrix", func() {
			RenderPlateProjection(tok, st, data, asterviz.DensityBody, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Large · Operate", "Interactive plate workbench", func() {
			RenderPlateProjection(tok, st, data, asterviz.DensityOperate, mobile, ProjectionRenderOpts{})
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
