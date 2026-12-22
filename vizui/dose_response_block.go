package vizui

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type DoseSummarySpec struct {
	XLabel  string
	XVal    float64
	N       int
	Mean    float64
	SD      float64
	SEM     float64
	FittedY *float64
}

type DoseResponseArm struct {
	GroupName      string
	ColorIdx       int
	Converged      bool
	ConvergenceErr string
	IC50Text       string
	R2             float64
	Points         []DoseSummarySpec
}

type DoseResponseBlockState struct {
	Title         string
	Mode          string // "dose_response" | "kinetic"
	XLabel        string
	YLabel        string
	Arms          []DoseResponseArm
	ReadOnly            bool
	Compact             bool
	Expanded            *ui.Signal[bool]
	DebugMode           bool
	HideHeaderToggle    bool
	ReplaceCompactBadge bool
	CompactHeaderExtra  func()
	CompactFooter       func()
	Rev           *ui.Signal[uint64]
	OnToggleMode  func(string)
}

func (st *DoseResponseBlockState) ensure() {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.Expanded == nil {
		st.Expanded = ui.NewSignal(false)
	}
	if st.Mode == "" {
		st.Mode = "dose_response"
	}
}

func (st *DoseResponseBlockState) HasNonConverged() bool {
	if st == nil || st.Mode != "dose_response" {
		return false
	}
	for _, a := range st.Arms {
		if !a.Converged {
			return true
		}
	}
	return false
}

func doseArmColor(tok tokens.Tokens, idx int) s.Color {
	pal := tokens.CategoricalPalette(tok.Dark)
	if len(pal) == 0 {
		return tok.Accent
	}
	i := idx % len(pal)
	if i < 0 {
		i = -i
	}
	return pal[i]
}

func RenderDoseResponseBlock(tok tokens.Tokens, st *DoseResponseBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	st.ensure()
	if st.Compact {
		return renderDoseResponseCompact(tok, st, mobile)
	}
	isDose := st.Mode != "kinetic"

	// bounds
	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, a := range st.Arms {
		for _, p := range a.Points {
			minX = math.Min(minX, p.XVal)
			maxX = math.Max(maxX, p.XVal)
			lo := p.Mean - p.SD
			hi := p.Mean + p.SD
			if p.FittedY != nil {
				lo = math.Min(lo, *p.FittedY)
				hi = math.Max(hi, *p.FittedY)
			}
			minY = math.Min(minY, lo)
			maxY = math.Max(maxY, hi)
		}
	}
	if math.IsInf(minX, 1) {
		minX, maxX, minY, maxY = 0, 1, 0, 1
	}
	if maxX <= minX {
		maxX = minX + 1
	}
	if maxY <= minY {
		maxY = minY + 1
	}
	minX -= (maxX - minX) * 0.06
	maxX += (maxX - minX) * 0.06
	minY -= (maxY - minY) * 0.12
	maxY += (maxY - minY) * 0.12

	return ui.Column().Key("w2-dose-response").Style(
		s.Width(s.Fill), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface),
		s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		wave1Show(st.Rev, func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				title := stripDebugTags(st.Title, st.DebugMode)
				if title == "" {
					if isDose {
						title = "剂量–反应"
					} else {
						title = "动力学曲线"
					}
				}
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				ui.Spacer()
				activeMode := "dose_response"
				if !isDose {
					activeMode = "kinetic"
				}
				wave1SegmentedSwitcher(tok, "w2-dose:mode", "w2-dose-mode-pill", activeMode, []wave1SegmentOption{
					{Key: "dose_response", Label: "剂量–反应"},
					{Key: "kinetic", Label: "动力学"},
				}, func(next string) {
					st.Mode = next
					if st.OnToggleMode != nil {
						st.OnToggleMode(next)
					}
					bumpRev(st.Rev)
				})
			})

			if len(st.Arms) == 0 {
				ui.Text("尚未录入剂量数据或绑定 Run 读数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				return
			}

			if st.HasNonConverged() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Warning.Alpha(0.10)), s.BorderWidth(0)).Children(func() {
					geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(12), geo.WithStatusLabel("拟合未收敛"))
					ui.Text("拟合未收敛 · 暂不输出 IC50").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.WarningText))
					for _, a := range st.Arms {
						if !a.Converged && a.ConvergenceErr != "" {
							ui.Text(fmt.Sprintf("%s：%s", a.GroupName, a.ConvergenceErr)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
						}
					}
				})
			}

			// Chart
			plotH := float32(tok.Spacing48) * 3
			if mobile {
				plotH = float32(tok.Spacing48)*2 + float32(tok.Spacing24)
			}
			ui.Box().Style(s.Width(s.Fill), s.Height(plotH), s.Radius(tok.InnerPanelRadius(tok.Spacing4)), s.Background(tok.RecessedWell), s.BorderWidth(0)).Draw(func(p *ui.Painter, r ui.Rect) {
				padL := float32(tok.Spacing48)
				padR := float32(tok.Spacing16)
				padT := float32(tok.Spacing12)
				padB := float32(tok.Spacing24)
				pw := r.W - padL - padR
				ph := r.H - padT - padB
				if pw <= 20 || ph <= 20 {
					return
				}
				toX := func(x float64) float32 { return r.X + padL + float32((x-minX)/(maxX-minX))*pw }
				toY := func(y float64) float32 { return r.Y + padT + ph - float32((y-minY)/(maxY-minY))*ph }
				for k := 0; k <= 4; k++ {
					yt := minY + (maxY-minY)*float64(k)/4
					yy := toY(yt)
					p.StrokePath((&ui.Path{}).MoveTo(r.X+padL, yy).LineTo(r.X+padL+pw, yy), 1, tok.BorderSubtle.Alpha(0.6))
					ts := p.ShapeText(formatAxisTick(yt), s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(ts, r.X+padL-float32(ts.Width)-float32(tok.Spacing4), yy-float32(ts.Height)*0.5, tok.TextMuted)
				}
				for k := 0; k <= 4; k++ {
					xt := minX + (maxX-minX)*float64(k)/4
					xx := toX(xt)
					ts := p.ShapeText(formatAxisTick(xt), s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(ts, xx-float32(ts.Width)*0.5, r.Y+padT+ph+float32(tok.Spacing4), tok.TextMuted)
				}
				p.StrokePath((&ui.Path{}).MoveTo(r.X+padL, r.Y+padT).LineTo(r.X+padL, r.Y+padT+ph).LineTo(r.X+padL+pw, r.Y+padT+ph), 1.2, tok.BorderStrong)
				// fitted lines first (under points)
				for _, a := range st.Arms {
					col := doseArmColor(tok, a.ColorIdx)
					path := &ui.Path{}
					started := false
					for _, pt := range a.Points {
						if pt.FittedY == nil {
							started = false
							continue
						}
						x, y := toX(pt.XVal), toY(*pt.FittedY)
						if !started {
							path.MoveTo(x, y)
							started = true
						} else {
							path.LineTo(x, y)
						}
					}
					if started {
						p.StrokePath(path, 1.8, col)
					}
				}
				// mean ± SD error bars
				capHalf := float32(tok.Spacing4)
				for _, a := range st.Arms {
					col := doseArmColor(tok, a.ColorIdx)
					for _, pt := range a.Points {
						cx := toX(pt.XVal)
						yMean := toY(pt.Mean)
						yLo := toY(pt.Mean - pt.SD)
						yHi := toY(pt.Mean + pt.SD)
						p.StrokePath((&ui.Path{}).MoveTo(cx, yHi).LineTo(cx, yLo), 1.5, col)
						p.StrokePath((&ui.Path{}).MoveTo(cx-capHalf, yHi).LineTo(cx+capHalf, yHi), 1.5, col)
						p.StrokePath((&ui.Path{}).MoveTo(cx-capHalf, yLo).LineTo(cx+capHalf, yLo), 1.5, col)
						if !a.Converged && isDose {
							// hollow marker signals untrusted fit arm
							p.Border(ui.Rect{X: cx - float32(tok.Spacing4), Y: yMean - float32(tok.Spacing4), W: float32(tok.Spacing8), H: float32(tok.Spacing8)}, col, 1.5, float32(tok.Spacing4))
							p.Fill(ui.Rect{X: cx - float32(tok.Spacing4)*0.5, Y: yMean - float32(tok.Spacing4)*0.5, W: float32(tok.Spacing4), H: float32(tok.Spacing4)}, tok.Surface, float32(tok.Spacing4)*0.5)
						} else {
							p.Fill(ui.Rect{X: cx - float32(tok.Spacing4), Y: yMean - float32(tok.Spacing4), W: float32(tok.Spacing8), H: float32(tok.Spacing8)}, col, float32(tok.Spacing4))
							p.Border(ui.Rect{X: cx - float32(tok.Spacing4), Y: yMean - float32(tok.Spacing4), W: float32(tok.Spacing8), H: float32(tok.Spacing8)}, tok.Surface, 1, float32(tok.Spacing4))
						}
					}
				}
			})

			// axis labels + legend
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				xl := st.XLabel
				if xl == "" {
					xl = "浓度"
				}
				yl := st.YLabel
				if yl == "" {
					yl = "响应"
				}
				ui.Text(fmt.Sprintf("%s →", xl)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
				ui.Text(fmt.Sprintf("↑ %s（均值 ± SD）", yl)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
				ui.Spacer()
				for _, a := range st.Arms {
					col := doseArmColor(tok, a.ColorIdx)
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.Radius(float32(tok.PillRadius)), s.Background(col))
						ui.Text(a.GroupName).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text), s.SingleLine(true))
					})
				}
			})

			// Summary table with aligned columns and hairline dividers
			if len(st.Arms) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					// header
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Style(s.Grow(2), s.MinWidth(96)).Children(func() {
							ui.Text("组别").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
						})
						ui.Row().Style(s.Width(112), s.Justify(s.End), s.NoShrink(true)).Children(func() {
							if isDose {
								ui.Text("IC50").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
							} else {
								ui.Text("终点").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
							}
						})
						ui.Row().Style(s.Width(96), s.Justify(s.End), s.NoShrink(true)).Children(func() {
							ui.Text("R²").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
						})
						ui.Row().Style(s.Width(80), s.Justify(s.End), s.NoShrink(true)).Children(func() {
							ui.Text("状态").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
						})
					})
					for _, a := range st.Arms {
						arm := a
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
						ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Row().Style(s.Grow(2), s.MinWidth(96), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Box().Style(s.Width(float32(tok.Spacing8)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.PillRadius)), s.Background(doseArmColor(tok, arm.ColorIdx)), s.NoShrink(true))
									ui.Text(arm.GroupName).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
									if len(arm.Points) > 0 && arm.Points[0].N > 0 {
										ui.Text(fmt.Sprintf("n=%d", arm.Points[0].N)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
									}
								})
								ic50 := arm.IC50Text
								if isDose && !arm.Converged {
									ic50 = "未收敛"
								}
								if strings.TrimSpace(ic50) == "" {
									ic50 = "—"
								}
								ui.Row().Style(s.Width(112), s.Justify(s.End), s.NoShrink(true)).Children(func() {
									if isDose {
										ui.Text(fmt.Sprintf("IC50 %s", ic50)).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
									} else {
										ui.Text(ic50).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
									}
								})
								ui.Row().Style(s.Width(96), s.Justify(s.End), s.NoShrink(true)).Children(func() {
									ui.Text(fmt.Sprintf("%.4f", arm.R2)).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
								})
								ui.Row().Style(s.Width(80), s.Justify(s.End), s.NoShrink(true)).Children(func() {
									if isDose && !arm.Converged {
										wave1StatusBadge(tok, "未收敛", "warning")
									} else if arm.Converged {
										wave1StatusBadge(tok, "已收敛", "success")
									} else {
										wave1StatusBadge(tok, "—", "draft")
									}
								})
							})
							// per-point SEM detail line (compact)
							if !mobile {
								parts := []string{}
								for _, pt := range arm.Points {
									lbl := pt.XLabel
									if lbl == "" {
										lbl = formatFloatCleanZero(pt.XVal)
									}
									parts = append(parts, fmt.Sprintf("%s: %s±%s (SEM %s)", lbl, formatFloatCleanZero(pt.Mean), formatFloatCleanZero(pt.SD), formatFloatCleanZero(pt.SEM)))
								}
								if len(parts) > 0 {
									ui.Text(strings.Join(parts, " · ")).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
								}
							}
						})
					}
				})
			}
		})
	})
}

func renderDoseResponseCompact(tok tokens.Tokens, st *DoseResponseBlockState, mobile bool) ui.Element {
	headerFn := func() compactZoomHeader {
		isDose := st.Mode != "kinetic"
		title := st.Title
		if title == "" {
			if isDose {
				title = "剂量–反应"
			} else {
				title = "动力学曲线"
			}
		}
		xl := st.XLabel
		if xl == "" {
			xl = "浓度"
		}
		yl := st.YLabel
		if yl == "" {
			yl = "响应"
		}
		sub := fmt.Sprintf("%d 个分组 · %s → %s", len(st.Arms), xl, yl)
		badgeLbl, badgeTone := "待绑定数据", "draft"
		if len(st.Arms) > 0 {
			if st.HasNonConverged() {
				badgeLbl, badgeTone = "部分未收敛", "warning"
			} else {
				badgeLbl, badgeTone = "已收敛", "success"
			}
		}
		return compactZoomHeader{
			Title:               title,
			Subtitle:            sub,
			BadgeLabel:          badgeLbl,
			BadgeTone:           badgeTone,
			HideHeaderToggle:    st.HideHeaderToggle,
			ReplaceCompactBadge: st.ReplaceCompactBadge,
			CompactHeaderExtra:  st.CompactHeaderExtra,
		}
	}

	return renderCompactZoomCard(
		tok,
		"w2-dose-compact",
		st.Rev,
		headerFn,
		st.Expanded,
		st.ReadOnly,
		func() bool { return st.DebugMode },
		func() {
			wave1Show(st.Rev, func() {
				isDose := st.Mode != "kinetic"
				if len(st.Arms) == 0 {
					ui.Text("尚未录入剂量数据或绑定 Run 读数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					return
				}
				if st.HasNonConverged() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Warning.Alpha(0.10)), s.BorderWidth(0)).Children(func() {
						geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(12), geo.WithStatusLabel("拟合未收敛"))
						ui.Text("拟合未收敛 · 暂不输出 IC50").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.WarningText))
					})
				}
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
					s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
					s.Background(tok.RecessedWell),
					s.BorderWidth(0),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					for idx, a := range st.Arms {
						arm := a
						col := doseArmColor(tok, arm.ColorIdx)
						ic50 := arm.IC50Text
						if isDose && !arm.Converged {
							ic50 = "未收敛"
						}
						if strings.TrimSpace(ic50) == "" {
							ic50 = "—"
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Box().Style(s.Width(float32(tok.Spacing8)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.PillRadius)), s.Background(col), s.NoShrink(true))
								ui.Text(arm.GroupName).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
								if isDose {
									ui.Text("IC50 " + ic50).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
								} else {
									ui.Text(ic50).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
								}
								ui.Spacer()
								ui.Text(fmt.Sprintf("R² = %.3f", arm.R2)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
							})
							r2Frac := arm.R2
							if r2Frac < 0 {
								r2Frac = 0
							}
							if r2Frac > 1 {
								r2Frac = 1
							}
							if isDose && !arm.Converged {
								renderCompactProportionalBar(tok, float32(tok.Spacing8)*0.75, compactBarSegment{Frac: r2Frac, Color: tok.Warning})
							} else {
								renderCompactProportionalBar(tok, float32(tok.Spacing8)*0.75, compactBarSegment{Frac: r2Frac, Color: col})
							}
						})
						if idx < len(st.Arms)-1 {
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
						}
					}
				})
			})
		},
		func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("曲线模式").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				activeMode := "dose_response"
				if st.Mode == "kinetic" {
					activeMode = "kinetic"
				}
				wave1SegmentedSwitcher(tok, "w2-dose-compact:mode", "w2-dose-compact-mode-pill", activeMode, []wave1SegmentOption{
					{Key: "dose_response", Label: "剂量–反应"},
					{Key: "kinetic", Label: "动力学"},
				}, func(next string) {
					st.Mode = next
					if st.OnToggleMode != nil {
						st.OnToggleMode(next)
					}
					bumpRev(st.Rev)
				})
			})
			_ = mobile
		},
		st.CompactFooter,
	)
}
