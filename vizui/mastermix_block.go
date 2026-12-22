package vizui

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MasterMixState drives SC-12 ordered multi-reagent Master Mix planning and step reordering.
type MasterMixState struct {
	ID       string
	Model    asterdoc.MasterMixBlockModel
	Doc      *asterdoc.Document
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
}

func (st *MasterMixState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *MasterMixState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

// RenderMasterMixBlock renders SC-12 inside a surface container.
func RenderMasterMixBlock(tok tokens.Tokens, st *MasterMixState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderMasterMixContent(tok, st, mobile)
	})
}

// RenderMasterMixContent renders SC-12 configuration pills, conservation summary, and ordered pipetting rows.
func RenderMasterMixContent(tok tokens.Tokens, st *MasterMixState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		plan, resolvedWells := asterdoc.EvalMasterMixBlock(st.Doc, st.Model)

		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				title := st.Model.Title
				if title == "" {
					title = "Master Mix 配制清单"
				}
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				if len(resolvedWells) > 0 {
					wave1StatusBadge(tok, fmt.Sprintf("联动 %s · %d 孔", st.Model.TargetRef.ContainerID, len(resolvedWells)), "success")
				}
			})
			ui.Text(fmt.Sprintf("%d 反应 · %.1f µL/反应 · +%.0f%%", plan.ReactionCount, plan.ReactionVolUL, plan.OveragePct)).
				Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("单管母液分装").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Text(fmt.Sprintf("%.2f µL/孔", plan.MasterMixPerWellUL)).
					ContentTransition(motion.NumericRoll()).
					Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
				ui.Text(fmt.Sprintf("总 %.1f µL", plan.MasterMixTotalUL)).
					Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			})
		})

		if !st.ReadOnly {
			activeOv := fmt.Sprintf("%.0f", st.Model.OveragePct)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1SegmentedSwitcher(tok, "mm-ov:"+st.ID, "mm-ov-pill:"+st.ID, activeOv, []wave1SegmentOption{
					{Key: "5", Label: "+5% 余量"},
					{Key: "10", Label: "+10% 余量"},
					{Key: "15", Label: "+15% 余量"},
				}, func(k string) {
					switch k {
					case "5":
						st.Model.OveragePct = 5
					case "10":
						st.Model.OveragePct = 10
					case "15":
						st.Model.OveragePct = 15
					}
					st.touch(true)
				})
				if st.Model.SourceMode != "bound" {
					wave1PillKey(tok, "mm-n-inc:"+st.ID, "反应数 +4", false, func() {
						st.Model.ReactionCount += 4
						st.touch(true)
					})
				}
			})
		}

		if plan.BlockingErr != "" {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Danger.Alpha(0.10)),
				s.BorderWidth(0),
			).Children(func() {
				ui.Text("体积守恒阻断：" + plan.BlockingErr).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.DangerText))
			})
		} else if plan.LowVolumeWarn {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Warning.Alpha(0.08)),
				s.BorderWidth(0),
			).Children(func() {
				ui.Text("微体积警示：部分组分总加样量 < 2.0 µL，建议先预稀释工作液或提高反应数/余量比例").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.WarningText))
			})
		}

		if len(plan.Rows) > 0 && plan.ReactionVolUL > 0 {
			pal := tokens.CategoricalPalette(tok.Dark)
			segs := make([]geo.RatioSegment, 0, len(plan.Rows))
			for idx, r := range plan.Rows {
				if r.PerRxnUL <= 0 {
					continue
				}
				col := tok.BorderStrong
				if !r.ExcludeFromMasterMix && len(pal) > 0 {
					col = pal[idx%len(pal)]
				} else if !r.ExcludeFromMasterMix {
					col = tok.InfoText
				}
				segs = append(segs, geo.RatioSegment{
					Fraction: float32(r.PerRxnUL / plan.ReactionVolUL),
					Color:    col,
					Label:    r.Name,
				})
			}
			var barOpts []geo.RatioOption
			barOpts = append(barOpts, geo.WithRatioHeight(float32(tok.Spacing8)), geo.WithRatioLabel("Master Mix 组分比例"))
			if plan.OveragePct > 0 {
				barOpts = append(barOpts, geo.WithOverfill(float32(plan.OveragePct/100.0)))
			}
			geo.RatioBar(tok, segs, barOpts...)
		}

		// Preserved user StepOrder table with balanced 3-column alignment
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.PanelRadius)),
			s.Background(tok.Elevated),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Children(func() {
			if !mobile {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing12)),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Background(tok.RecessedWell.Alpha(0.45)),
				).Children(func() {
					ui.Text("组分名称").Style(
						s.Grow(3), s.MinWidth(0),
						s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted),
					)
					ui.Row().Style(s.Width(210), s.NoShrink(true), s.Justify(s.End)).Children(func() {
						ui.Text("单反应 · 总量").Style(
							s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted),
						)
					})
					ui.Row().Style(s.Grow(2), s.MinWidth(0)).Children(func() {
						ui.Text("备注").Style(
							s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted),
						)
					})
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			}

			for idx, r := range plan.Rows {
				i := idx
				row := r
				bg := s.Transparent
				if row.ExcludeFromMasterMix {
					bg = tok.RecessedWell.Alpha(0.55)
				} else if row.LowVolumeWarn {
					bg = tok.Warning.Alpha(0.06)
				}

				if mobile {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Gap(float32(tok.Spacing4)),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Background(bg),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(fmt.Sprintf("%d. %s", i+1, row.Name)).Style(
								s.Grow(1), s.MinWidth(0),
								s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text),
							)
							ui.Text(fmt.Sprintf("单反应 %.2f µL", row.PerRxnUL)).ContentTransition(motion.NumericRoll()).Style(
								s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted),
							)
							if row.ExcludeFromMasterMix {
								wave1StatusBadge(tok, "单孔单独加入", "neutral")
							} else {
								tone := "info"
								if row.LowVolumeWarn {
									tone = "warning"
								}
								wave1StatusBadge(tok, fmt.Sprintf("总量 %.2f µL", row.TotalUL), tone)
							}
						})
						if row.Note != "" || (!st.ReadOnly && len(st.Model.Components) > 1) {
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								if row.Note != "" {
									ui.Text(row.Note).Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								} else {
									ui.Spacer()
								}
								if !st.ReadOnly && len(st.Model.Components) > 1 {
									if i > 0 {
										wave1PillKey(tok, fmt.Sprintf("mm-up:%s:%d", st.ID, i), "↑", false, func() {
											swapMasterMixComponents(&st.Model.Components, row.ID, -1)
											st.touch(true)
										})
									}
									if i < len(plan.Rows)-1 {
										wave1PillKey(tok, fmt.Sprintf("mm-dn:%s:%d", st.ID, i), "↓", false, func() {
											swapMasterMixComponents(&st.Model.Components, row.ID, 1)
											st.touch(true)
										})
									}
								}
							})
						}
					})
				} else {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Gap(float32(tok.Spacing12)),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Background(bg),
						wave1InteractiveMicro(tok.SelectedRow),
					).Children(func() {
						// Column 1: 组分名称 (Grow 3)
						ui.Text(fmt.Sprintf("%d. %s", i+1, row.Name)).Style(
							s.Grow(3),
							s.MinWidth(0),
							s.FontSize(float32(tok.TextData)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
						// Column 2: 单反应 · 总量 (right-aligned tnum)
						ui.Row().Style(
							s.Width(210),
							s.NoShrink(true),
							s.Align(s.Center),
							s.Justify(s.End),
							s.Gap(float32(tok.Spacing8)),
						).Children(func() {
							ui.Text(fmt.Sprintf("单反应 %.2f µL", row.PerRxnUL)).ContentTransition(motion.NumericRoll()).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontFeatures("tnum"),
								s.TextColor(tok.TextMuted),
								s.SingleLine(true),
							)
							if row.ExcludeFromMasterMix {
								wave1StatusBadge(tok, "单孔单独加入", "neutral")
							} else {
								tone := "info"
								if row.LowVolumeWarn {
									tone = "warning"
								}
								wave1StatusBadge(tok, fmt.Sprintf("总量 %.2f µL", row.TotalUL), tone)
							}
						})
						// Column 3: 备注 + optional reorder controls
						ui.Row().Style(
							s.Grow(2),
							s.MinWidth(0),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(float32(tok.Spacing4)),
						).Children(func() {
							if row.Note != "" {
								ui.Text(row.Note).Style(
									s.Grow(1),
									s.MinWidth(0),
									s.FontSize(float32(tok.TextMeta)),
									s.TextColor(tok.TextMuted),
								)
							} else {
								ui.Spacer()
							}
							if !st.ReadOnly && len(st.Model.Components) > 1 {
								ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
									if i > 0 {
										wave1PillKey(tok, fmt.Sprintf("mm-up:%s:%d", st.ID, i), "↑", false, func() {
											swapMasterMixComponents(&st.Model.Components, row.ID, -1)
											st.touch(true)
										})
									}
									if i < len(plan.Rows)-1 {
										wave1PillKey(tok, fmt.Sprintf("mm-dn:%s:%d", st.ID, i), "↓", false, func() {
											swapMasterMixComponents(&st.Model.Components, row.ID, 1)
											st.touch(true)
										})
									}
								})
							}
						})
					})
				}
				if i < len(plan.Rows)-1 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				}
			}
		})
	})
}

func swapMasterMixComponents(comps *[]scimath.MasterMixComponent, id string, delta int) {
	if comps == nil {
		return
	}
	arr := *comps
	pos := -1
	for i := range arr {
		if arr[i].StepOrder <= 0 {
			arr[i].StepOrder = i + 1
		}
		if strings.TrimSpace(arr[i].ID) == strings.TrimSpace(id) {
			pos = i
		}
	}
	if pos < 0 {
		return
	}
	target := pos + delta
	if target < 0 || target >= len(arr) {
		return
	}
	arr[pos], arr[target] = arr[target], arr[pos]
	for i := range arr {
		arr[i].StepOrder = i + 1
	}
	*comps = arr
}
