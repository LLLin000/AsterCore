package vizui

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func defaultAuditActor() string {
	for _, env := range []string{"ASTERLAB_ACTOR", "USERNAME", "USER"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v
		}
	}
	return "local-user"
}

// GroupCompareState drives SC-27 biological-unit ΔΔCt & statistical test visualization + unblinding.
type GroupCompareState struct {
	ID             string
	Model          asterdoc.GroupCompareModel
	ReadOnly       bool
	Rev            *ui.Signal[uint64]
	UnblindActor   *ui.Signal[string]
	UnblindReason  *ui.Signal[string]
	UnblindErr     *ui.Signal[string]
	OnChange       func()
	OnUnblind      func()
	OnUnblindAudit func(actor, reason string)
}

func (st *GroupCompareState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.UnblindActor == nil {
		st.UnblindActor = ui.NewSignal("")
	}
	if st.UnblindReason == nil {
		st.UnblindReason = ui.NewSignal("")
	}
	if st.UnblindErr == nil {
		st.UnblindErr = ui.NewSignal("")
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
	submitUnblind := func() {
		reason := strings.TrimSpace(st.UnblindReason.Peek())
		if reason == "" {
			st.UnblindErr.Set("解盲必须填写审计原因 (Reason)")
			return
		}
		actor := strings.TrimSpace(st.UnblindActor.Peek())
		if actor == "" {
			actor = defaultAuditActor()
		}
		st.UnblindErr.Set("")
		if st.OnUnblindAudit != nil {
			st.OnUnblindAudit(actor, reason)
			st.touch(true)
			return
		}
		if st.OnUnblind != nil {
			st.OnUnblind()
			return
		}
		if err := asterdoc.UnblindGroupCompare(&st.Model, actor, reason, time.Now().In(time.Local).Format(time.RFC3339)); err != nil {
			st.UnblindErr.Set(err.Error())
			return
		}
		st.touch(true)
	}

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
					{"wilcoxon_signed_rank", "Wilcoxon 配对"},
					{"one_way_anova", "One-way ANOVA"},
				} {
					tOpt := tk
					wave1PillKey(tok, fmt.Sprintf("gc-test:%s:%s", st.ID, tOpt.k), tOpt.lbl, st.Model.TestKind == tOpt.k, func() {
						st.Model.TestKind = tOpt.k
						st.touch(true)
					})
				}
			})
		}
	})

	// Keep unblind inputs outside wave1Show(rev) so test-kind switches or validation updates never unmount focused inputs.
	ui.Show(func() bool {
		_ = rev.Get()
		return !st.ReadOnly && st.Model.Blinded
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1CompactInputWith("gc-unblind-actor:"+st.ID, st.UnblindActor, "操作人", float32(tok.Spacing48)*2, tok, wave1InputOpts{
					OnCommit: func(string) { trimDraftOnCommit(st.UnblindActor) },
				})
				wave1CompactInputWith("gc-unblind-reason:"+st.ID, st.UnblindReason, "解盲原因（必填）", float32(tok.Spacing48)*3, tok, wave1InputOpts{
					OnChange: func(v string) {
						if strings.TrimSpace(v) != "" && st.UnblindErr.Peek() != "" {
							st.UnblindErr.Set("")
						}
					},
					OnCommit: func(string) { trimDraftOnCommit(st.UnblindReason) },
				})
				wave1PillKey(tok, "gc-unblind:"+st.ID, "记录原因并解盲", false, submitUnblind)
			})
			ui.Dynamic(func() {
				if errMsg := st.UnblindErr.Get(); errMsg != "" {
					wave1StatusBadge(tok, errMsg, "danger")
				}
			})
		})
	})

	wave1Show(rev, func() {
		eval := asterdoc.EvaluateGroupCompare(st.Model)

		if len(st.Model.UnblindAudit) > 0 {
			latest := st.Model.UnblindAudit[len(st.Model.UnblindAudit)-1]
			actor := latest.Operator
			if actor == "" {
				actor = "—"
			}
			auditTxt := fmt.Sprintf("解盲审计：%s · %s", actor, latest.Reason)
			if strings.TrimSpace(latest.UnblindedAt) != "" {
				auditTxt += " · " + latest.UnblindedAt
			}
			ui.Text(auditTxt).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
		}

		if eval.PseudoReplicationWarn != "" {
			wave1StatusBadge(tok, eval.PseudoReplicationWarn, "warning")
		}
		if eval.PairingWarn != "" {
			wave1StatusBadge(tok, eval.PairingWarn, "warning")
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
