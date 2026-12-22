package vizui

import (
	"fmt"
	"math"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// GroupCompareState drives SC-27 biological-unit ΔΔCt & statistical test visualization + unblinding.
type GroupCompareState struct {
	ID        string
	Model     asterdoc.GroupCompareModel
	ReadOnly  bool
	Rev       *ui.Signal[uint64]
	OnChange  func()
	OnUnblind func()
}

func (st *GroupCompareState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *GroupCompareState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

// RenderGroupCompareBlock renders SC-27 inside a clean surface card.
func RenderGroupCompareBlock(tok tokens.Tokens, st *GroupCompareState, mobile bool) ui.Element {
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
		RenderGroupCompareContent(tok, st, mobile)
	})
}

// RenderGroupCompareContent renders unit-level group summary cards, p-values, blinding shield, and unblind trigger.
func RenderGroupCompareContent(tok tokens.Tokens, st *GroupCompareState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		eval := asterdoc.EvaluateGroupCompare(st.Model)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "独立样本统计比较与 ΔΔCt 定量"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			if st.Model.Blinded {
				wave1StatusBadge(tok, "盲态显示遮罩 (Display Mask)", "accent")
			} else {
				wave1StatusBadge(tok, "已审计解盲 ✓", "success")
			}
			if eval.DeltaDeltaCt != nil {
				wave1StatusBadge(tok, fmt.Sprintf("检验尺度 %s · %s", eval.DeltaDeltaCt.TestScale, eval.DeltaDeltaCt.EfficiencyAssumption), "neutral")
			}
			if eval.Comparison != nil {
				cmp := eval.Comparison
				if !cmp.Estimable {
					wave1StatusBadge(tok, fmt.Sprintf("%s · 不可估计 (%s)", cmp.TestLabel, cmp.InestimableReason), "warning")
				} else {
					pTxt := fmt.Sprintf("%s · %s=%.2f · p=%.4f", cmp.TestLabel, cmp.StatisticName, cmp.Statistic, cmp.PValue)
					if math.IsNaN(cmp.PValue) {
						pTxt = cmp.TestLabel + " · p=NaN"
					}
					pTone := "neutral"
					if cmp.Significant05 {
						pTone = "success"
					}
					wave1StatusBadge(tok, pTxt, pTone)
				}
				wave1StatusBadge(tok, fmt.Sprintf("独立单位 n=%d (原始 %d 测点)", cmp.TotalBiologicalUnits, cmp.TotalRawMeasurements), "neutral")
			}
		})

		if !st.ReadOnly {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				for _, tk := range []struct {
					k   string
					lbl string
				}{
					{"welch_t", "Welch t"},
					{"mann_whitney", "Mann-Whitney U"},
					{"paired_t", "Paired t"},
					{"one_way_anova", "One-way ANOVA"},
				} {
					tOpt := tk
					wave1PillKey(tok, fmt.Sprintf("gc-test:%s:%s", st.ID, tOpt.k), tOpt.lbl, st.Model.TestKind == tOpt.k, func() {
						st.Model.TestKind = tOpt.k
						st.touch(true)
					})
				}
				if st.Model.Blinded {
					wave1PillKey(tok, "gc-unblind:"+st.ID, "记录原因并解盲", false, func() {
						if st.OnUnblind != nil {
							st.OnUnblind()
							return
						}
						_ = asterdoc.UnblindGroupCompare(&st.Model, "Researcher", "主指标分析完成解盲", "")
						st.touch(true)
					})
				}
			})
		}

		if eval.PseudoReplicationWarn != "" {
			wave1StatusBadge(tok, eval.PseudoReplicationWarn, "warning")
		}
		if eval.Error != "" {
			wave1StatusBadge(tok, eval.Error, "danger")
		}

		if len(st.Model.Rows) == 0 {
			ui.Text("暂无实测数据行 — 请录入或导入 Ct / 分组测量结果").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		} else {
			ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Padding(float32(tok.Spacing8)),
			s.Gap(float32(tok.Spacing4)),
		).Children(func() {
			if eval.DeltaDeltaCt != nil {
				dd := eval.DeltaDeltaCt
				for idx, g := range dd.Groups {
					if idx > 0 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
						if st.Model.Blinded {
							geo.StatusGlyph(tok, geo.StatusLocked, geo.WithStatusSize(12), geo.WithStatusLabel("盲态遮罩"))
						} else {
							geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(12), geo.WithStatusLabel("已解盲"))
						}
						ui.Text(g.DisplayGroup).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						if g.UnitN > 0 {
							perUnit := g.TechMeasureN / g.UnitN
							if perUnit < 1 {
								perUnit = 1
							}
							geo.DotMatrix(tok, g.UnitN, perUnit, geo.WithMaxClusters(6), geo.WithMaxPerCluster(4), geo.WithDotLabel(fmt.Sprintf("%d×%d", g.UnitN, perUnit)))
						}
						wave1StatusBadge(tok, fmt.Sprintf("Unit n=%d (复孔 %d)", g.UnitN, g.TechMeasureN), "neutral")
						ui.Text(fmt.Sprintf("ΔCt %.2f · Fold %.2f× ± %.2f", g.MeanDeltaCt, g.MeanFoldChange, g.FoldChangeSD)).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Accent))
					})
				}
			} else if eval.Comparison != nil {
				for idx, g := range eval.Comparison.Groups {
					if idx > 0 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
						if st.Model.Blinded {
							geo.StatusGlyph(tok, geo.StatusLocked, geo.WithStatusSize(12), geo.WithStatusLabel("盲态遮罩"))
						} else {
							geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(12), geo.WithStatusLabel("已解盲"))
						}
						ui.Text(g.DisplayGroup).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						if g.UnitN > 0 {
							perUnit := g.MeasurementN / g.UnitN
							if perUnit < 1 {
								perUnit = 1
							}
							geo.DotMatrix(tok, g.UnitN, perUnit, geo.WithMaxClusters(6), geo.WithMaxPerCluster(4), geo.WithDotLabel(fmt.Sprintf("%d×%d", g.UnitN, perUnit)))
						}
						wave1StatusBadge(tok, fmt.Sprintf("Unit n=%d (原始 %d)", g.UnitN, g.MeasurementN), "neutral")
						ui.Text(fmt.Sprintf("均值 %.3f ± %.3f (中位 %.3f)", g.Mean, g.SD, g.Median)).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Accent))
					})
				}
			}
		})
		}
	})
}
