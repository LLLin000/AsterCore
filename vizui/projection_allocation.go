package vizui

import (
	"fmt"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type markerVisualPalette struct {
	Fill   s.Color
	Border s.Color
	Dot    s.Color
}

func resolveMarkerPalette(tok tokens.Tokens, toneIdx int) markerVisualPalette {
	pal := tokens.CategoricalPalette(tok.Dark)
	pick := func(i int, fallback s.Color) s.Color {
		if len(pal) > i {
			return pal[i]
		}
		return fallback
	}
	fillMix := float32(0.14)
	if tok.Dark {
		fillMix = 0.20
	}
	var dot s.Color
	switch toneIdx % 3 {
	case 1: // Sage teal / Emerald
		dot = pick(1, tok.Success)
	case 2: // Warm amber
		dot = pick(2, tok.Warning)
	default: // Slate blue / Cobalt
		dot = pick(0, tok.Accent)
	}
	return markerVisualPalette{
		Fill:   tok.Surface.Mix(dot, fillMix),
		Border: dot.Alpha(0.65),
		Dot:    dot,
	}
}

func drawDashedRect(p *ui.Painter, r ui.Rect, col s.Color, strokeW float32) {
	dash := float32(4)
	gap := float32(3)
	drawSegs := func(x0, y0, x1, y1 float32, horiz bool) {
		pos := float32(0)
		total := x1 - x0
		if !horiz {
			total = y1 - y0
		}
		for pos < total {
			end := pos + dash
			if end > total {
				end = total
			}
			var seg *ui.Path
			if horiz {
				seg = (&ui.Path{}).MoveTo(x0+pos, y0).LineTo(x0+end, y0)
			} else {
				seg = (&ui.Path{}).MoveTo(x0, y0+pos).LineTo(x0, y0+end)
			}
			p.StrokePath(seg, strokeW, col)
			pos += dash + gap
		}
	}
	drawSegs(r.X+2, r.Y, r.X+r.W-2, r.Y, true)
	drawSegs(r.X+2, r.Y+r.H, r.X+r.W-2, r.Y+r.H, true)
	drawSegs(r.X, r.Y+2, r.X, r.Y+r.H-2, false)
	drawSegs(r.X+r.W, r.Y+2, r.X+r.W, r.Y+r.H-2, false)
}

func drawAssaySlidePill(p *ui.Painter, r ui.Rect, pal markerVisualPalette, selected bool, tok tokens.Tokens) {
	rad := float32(tok.Spacing4) + 2
	p.Fill(r, pal.Fill, rad)
	if selected {
		p.Border(r, pal.Dot, 1.5, rad)
	}
	cy := r.Y + r.H*0.5
	dotR := float32(3.5)
	x1 := r.X + r.W*0.36
	x2 := r.X + r.W*0.64
	p.Fill(ui.Rect{X: x1 - dotR, Y: cy - dotR, W: dotR * 2, H: dotR * 2}, pal.Dot, dotR)
	p.Fill(ui.Rect{X: x2 - dotR, Y: cy - dotR, W: dotR * 2, H: dotR * 2}, pal.Dot, dotR)
}

// RenderAllocationProjection renders a sample × marker allocation matrix across
// all 4 semantic density levels (Micro / Compact / Body / Operate).
// Marker colors encode marker identity; controls live exclusively in a dedicated
// bottom row and are never duplicated on every sample row.
func RenderAllocationProjection(
	tok tokens.Tokens,
	st *SceneCardState,
	data asterviz.AllocationMatrixData,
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
			renderAllocationMicro(tok, data, mobile)
		case asterviz.DensityCompact:
			renderAllocationCompact(tok, data, mobile)
		case asterviz.DensityBody:
			renderAllocationMatrixCore(tok, nil, data, mobile, false)
		case asterviz.DensityOperate:
			renderAllocationOperate(tok, st, data, mobile)
		}
	})
}

// Micro · Inline (24–36 pt): marker dots + "6 × 2 + 2 ctrl = 14 slides"
func renderAllocationMicro(tok tokens.Tokens, data asterviz.AllocationMatrixData, mobile bool) {
	title := data.Title
	if mobile && len([]rune(title)) > 16 {
		title = "Allocation"
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.MinHeight(28),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for _, m := range data.Markers {
			pal := resolveMarkerPalette(tok, m.ToneIndex)
			ui.Box().Style(
				s.Width(8),
				s.Height(8),
				s.Radius(float32(tok.PillRadius)),
				s.Background(pal.Dot),
			)
		}
		ui.Text(title).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
		)
		ui.Spacer()
		summary := fmt.Sprintf("%d × %d", len(data.Samples), len(data.Markers))
		if data.ControlSlides > 0 {
			summary = fmt.Sprintf("%s + %d ctrl", summary, data.ControlSlides)
		}
		summary = fmt.Sprintf("%s = %d slides", summary, data.TotalSlides)
		ui.Text(summary).Style(
			s.FontSize(float32(tok.TextData)),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.TextColor(tok.Text),
		)
	})
}

// Compact · Small (64–92 pt): Marker summary strips with mini assay ticks + dashed control tick
func renderAllocationCompact(tok tokens.Tokens, data asterviz.AllocationMatrixData, mobile bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(fmt.Sprintf("%d slides", data.TotalSlides)).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
			)
		})

		stripRow := func() {
			for _, m := range data.Markers {
				mk := m
				pal := resolveMarkerPalette(tok, mk.ToneIndex)
				nSamples := len(data.Samples)
				hasCtrl := data.IncludeControlPerMarker
				ui.Row().Style(
					s.Grow(1),
					s.MinWidth(140),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Background(tok.RecessedWell),
					s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
					s.BorderWidth(0),
				).Children(func() {
					ui.Text(mk.Label).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Medium),
						s.TextColor(tok.Text),
					)
					ui.Box().Style(s.Grow(1), s.MinWidth(40), s.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
						total := nSamples
						if hasCtrl {
							total++
						}
						if total <= 0 {
							return
						}
						gap := float32(3)
						w := (r.W - gap*float32(total-1)) / float32(total)
						if w > 12 {
							w = 12
						}
						if w < 4 {
							w = 4
						}
						x := r.X
						for i := 0; i < nSamples; i++ {
							p.Fill(ui.Rect{X: x, Y: r.Y + 2, W: w, H: r.H - 4}, pal.Dot.Alpha(0.85), 2)
							x += w + gap
						}
						if hasCtrl {
							drawDashedRect(p, ui.Rect{X: x, Y: r.Y + 2, W: w, H: r.H - 4}, tok.TextMuted, 1)
						}
					})
					countTxt := fmt.Sprintf("%d", nSamples)
					if hasCtrl {
						countTxt = fmt.Sprintf("%d+1", nSamples)
					}
					ui.Text(countTxt).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				})
			}
		}

		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(stripRow)
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(stripRow)
		}
	})
}

// Shared Aligned Matrix core used by Body (read-only figure) and Operate (interactive selection)
func renderAllocationMatrixCore(
	tok tokens.Tokens,
	st *SceneCardState,
	data asterviz.AllocationMatrixData,
	mobile bool,
	interactive bool,
) {
	labelColW := float32(60)
	colGap := float32(tok.Spacing12)
	if mobile {
		labelColW = 46
		colGap = float32(tok.Spacing8)
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		// Column header row
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(colGap)).Children(func() {
			ui.Box().Style(s.Width(labelColW)).Children(func() {
				ui.Text("Sample").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
				)
			})
			for _, m := range data.Markers {
				mk := m
				colStyle := []s.Attr{s.Grow(1), s.MinWidth(0), s.Align(s.Center)}
				if !mobile {
					colStyle = append(colStyle, s.MaxWidth(168))
				}
				ui.Box().Style(colStyle...).Children(func() {
					ui.Text(mk.Label).Style(
						s.FontSize(float32(tok.TextBody)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
					)
				})
			}
		})

		// Sample rows (S01..Snn)
		for _, sampleID := range data.Samples {
			sid := sampleID
			isSel := interactive && sid == data.SelectedSample
			rowContent := func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(colGap)).Children(func() {
					ui.Box().Style(s.Width(labelColW)).Children(func() {
						col := tok.Text
						weight := s.Regular
						if isSel {
							col = toStyleColor(asterviz.EditorialSteelDeep)
							if tok.Dark {
								col = toStyleColor(asterviz.EditorialSteelLight)
							}
							weight = s.Semibold
						}
						ui.Text(sid).Style(
							s.FontSize(float32(tok.TextData)),
							s.FontWeight(weight),
							s.FontFeatures("tnum"),
							s.TextColor(col),
						)
					})
					for _, m := range data.Markers {
						pal := resolveMarkerPalette(tok, m.ToneIndex)
						slideStyle := []s.Attr{s.Grow(1), s.MinWidth(0), s.Height(24)}
						if !mobile {
							slideStyle = append(slideStyle, s.MaxWidth(168))
						}
						ui.Box().Style(slideStyle...).Draw(func(p *ui.Painter, r ui.Rect) {
							drawAssaySlidePill(p, r, pal, isSel, tok)
						})
					}
				})
			}
			if interactive && st != nil {
				selState := data.SelectionStateID
				if selState == "" {
					selState = "selected_sample"
				}
				btn := ui.ButtonBase().Style(s.Width(s.Fill))
				btn.Label("Select " + sid)
				btn.OnClick(func() {
					st.applyStatePatch(selState, sid)
				})
				btn.Children(rowContent)
			} else {
				rowContent()
			}
		}

		// Dedicated Control row separated by hairline rule
		if data.IncludeControlPerMarker && len(data.ControlLabels) > 0 {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(colGap)).Children(func() {
				ui.Box().Style(s.Width(labelColW)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(10), geo.WithStatusLabel("Control"))
						ui.Text("Control").Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
						)
					})
				})
				for i, ctrlLbl := range data.ControlLabels {
					lbl := ctrlLbl
					_ = i
					ctrlStyle := []s.Attr{s.Grow(1), s.MinWidth(0), s.Height(24)}
					if !mobile {
						ctrlStyle = append(ctrlStyle, s.MaxWidth(168))
					}
					ui.Box().Style(ctrlStyle...).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Fill(r, tok.Surface, 4)
						drawDashedRect(p, r, tok.BorderStrong, 1.1)
						ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
						tx := r.X + (r.W-float32(ts.Width))*0.5
						if tx < r.X+4 {
							tx = r.X + 4
						}
						ty := r.Y + (r.H-float32(ts.Height))*0.5
						p.Text(ts, tx, ty, tok.TextMuted)
					})
				}
			})
		}

		// Summary footer
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			summary := fmt.Sprintf("%d samples · %d markers", len(data.Samples), len(data.Markers))
			if interactive {
				summary = fmt.Sprintf("Assay %d · Control %d", data.AssaySlides, data.ControlSlides)
			}
			ui.Text(summary).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
			ui.Spacer()
			totalTxt := fmt.Sprintf("%d slides", data.TotalSlides)
			if interactive {
				totalTxt = fmt.Sprintf("Total %d slides", data.TotalSlides)
			}
			ui.Text(totalTxt).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
			)
		})
	})
}

// Operate · Large: Interactive sample × marker workbench (0 LLM calls)
func renderAllocationOperate(tok tokens.Tokens, st *SceneCardState, data asterviz.AllocationMatrixData, mobile bool) {
	mid, deep, _ := editorialSteelColors(tok)

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		// Control strip: Sample count stepper + Marker count selector + Control toggle
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing12)),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("Samples").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				renderStepperChip(tok, "Decrease Samples", "-", func() {
					if st == nil {
						return
					}
					next := len(data.Samples) - 1
					if next < data.MinSamples {
						next = data.MinSamples
					}
					st.applyStatePatch("sample_count", next)
				})
				ui.Text(fmt.Sprintf("%d", len(data.Samples))).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				renderStepperChip(tok, "Increase Samples", "+", func() {
					if st == nil {
						return
					}
					next := len(data.Samples) + 1
					if next > data.MaxSamples {
						next = data.MaxSamples
					}
					st.applyStatePatch("sample_count", next)
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("Markers").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				for k := 1; k <= 3; k++ {
					mk := k
					active := len(data.Markers) == mk
					bg := tok.Elevated
					bd := tok.BorderSubtle
					bw := float32(1)
					fg := tok.TextMuted
					if active {
						bg = mid.Alpha(0.14)
						bd = s.Transparent
						bw = 0
						fg = deep
					}
					btn := ui.ButtonBase().Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(bg),
						s.BorderWidth(bw),
						s.BorderColor(bd),
					)
					btn.Label(fmt.Sprintf("Markers %d", mk))
					if st != nil {
						btn.OnClick(func() {
							st.applyStatePatch("marker_count", mk)
						})
					}
					btn.Children(func() {
						ui.Text(fmt.Sprintf("%d", mk)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Medium),
							s.FontFeatures("tnum"),
							s.TextColor(fg),
						)
					})
				}
			})

			ctrlBg := tok.Elevated
			ctrlBd := tok.BorderSubtle
			ctrlBw := float32(1)
			ctrlFg := tok.TextMuted
			if data.IncludeControlPerMarker {
				ctrlBg = mid.Alpha(0.12)
				ctrlBd = s.Transparent
				ctrlBw = 0
				ctrlFg = deep
			}
			ctrlBtn := ui.ButtonBase().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(ctrlBg),
				s.BorderWidth(ctrlBw),
				s.BorderColor(ctrlBd),
			)
			ctrlBtn.Label("Toggle Control Slides")
			if st != nil {
				ctrlBtn.OnClick(func() {
					st.applyStatePatch("include_control", !data.IncludeControlPerMarker)
				})
			}
			ctrlBtn.Children(func() {
				lbl := "Controls: Off"
				if data.IncludeControlPerMarker {
					lbl = "Controls: 1/marker"
				}
				ui.Text(lbl).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Medium),
					s.TextColor(ctrlFg),
				)
			})
		})

		renderAllocationMatrixCore(tok, st, data, mobile, true)

		if data.SelectedSample != "" {
			ui.Text(fmt.Sprintf("Selected %s → %d assay slides across %d markers", data.SelectedSample, len(data.Markers), len(data.Markers))).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		}
	})
}
