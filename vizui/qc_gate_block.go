package vizui

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// QCGateState drives SC-20 troubleshooting If/Else QC gates and abort flags.
type QCGateState struct {
	ID          string
	Model       asterdoc.QCGateModel
	OpLabels    map[string]string // optional map from dependent operation ID -> Chinese title
	ReadOnly    bool
	ShowDetails bool // SCI-005.5 P3 collapsible details drawer
	Rev         *ui.Signal[uint64]
	OnChange    func()
}

// SetGateOutcome updates a gate rule's outcome safely (guarded by ReadOnly and valid enum values).
func (st *QCGateState) SetGateOutcome(gateIdx int, outcome string) bool {
	if st == nil || st.ReadOnly || gateIdx < 0 || gateIdx >= len(st.Model.Gates) {
		return false
	}
	norm := strings.ToLower(strings.TrimSpace(outcome))
	switch norm {
	case "pending", "pass", "fail":
	default:
		return false
	}
	st.Model.Gates[gateIdx].Outcome = norm
	st.touch(true)
	return true
}

func (st *QCGateState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *QCGateState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

// RenderQCGateBlock renders SC-20 inside a clean surface card.
func RenderQCGateBlock(tok tokens.Tokens, st *QCGateState, mobile bool) ui.Element {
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
		RenderQCGateContent(tok, st, mobile)
	})
}

// RenderQCGateContent renders If/Else decision rules, Pass/Fail switches, and abort alerts.
func RenderQCGateContent(tok tokens.Tokens, st *QCGateState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		eval := asterdoc.EvaluateQCGates(st.Model)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "实验质控决策树 (QC 门控)"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			tally := fmt.Sprintf("%d/%d 通过", eval.PassedCount, eval.TotalGates)
			if eval.FailedCount > 0 || eval.PendingCount > 0 {
				tally = fmt.Sprintf("%d/%d · 失败 %d · 待判 %d", eval.PassedCount, eval.TotalGates, eval.FailedCount, eval.PendingCount)
			}
			ui.Text(tally).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
			)
			ui.Spacer()
			if eval.HasAbortTriggered {
				wave1StatusBadge(tok, "下游终止标志已触发 (ABORT)", "danger")
			} else if eval.PassedCount == eval.TotalGates && eval.TotalGates > 0 {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("全部 QC 放行"))
					ui.Text("全部 QC 放行 ✓").Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Success),
						s.SingleLine(true),
					)
				})
			}
			wave1DetailsToggle(tok, "qc-details:"+st.ID, st.ShowDetails, "分支说明", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured KPI strip
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "已通过", fmt.Sprintf("%d/%d", eval.PassedCount, eval.TotalGates), true) },
			func() { wave1KPIItem(tok, "未通过", fmt.Sprintf("%d", eval.FailedCount), false) },
			func() { wave1KPIItem(tok, "待判定", fmt.Sprintf("%d", eval.PendingCount), false) },
		)

		if len(st.Model.Gates) > 0 {
			nodes := make([]geo.StepRailNode, 0, len(st.Model.Gates))
			for _, g := range st.Model.Gates {
				state := geo.StatusPlanned
				switch strings.ToLower(strings.TrimSpace(g.Outcome)) {
				case "pass":
					state = geo.StatusDone
				case "fail":
					state = geo.StatusDanger
				case "warn", "warning", "blocked":
					state = geo.StatusBlocked
				default:
					state = geo.StatusPlanned
				}
				meta := "待判定"
				switch strings.ToLower(strings.TrimSpace(g.Outcome)) {
				case "pass":
					meta = "已放行"
				case "fail":
					if g.AbortOnFail {
						meta = "ABORT"
					} else {
						meta = "未通过"
					}
				case "warn", "warning", "blocked":
					meta = "受阻"
				}
				nodes = append(nodes, geo.StepRailNode{
					Label: g.Label,
					Meta:  meta,
					State: state,
				})
			}
			geo.StepRail(
				tok,
				nodes,
				geo.WithStepAxis(geo.AxisHorizontal),
				geo.WithSignalDoneNodes(),
				geo.WithStepRailLabel("QC 门控决策链"),
			)
		}

		if eval.HasAbortTriggered {
			wave1StatusBadge(tok, "止损终止："+eval.AbortedSummary, "danger")
		}

		wave1BenchTable(tok, func() {
			wave1BenchTableHeader(tok, []wave1BenchCol{
				{Label: "质控门控", Grow: 2, Tier: "p1"},
				{Label: "判定 / 操作", Grow: 2, End: true, Tier: "p2"},
			})
			for idx := range st.Model.Gates {
				gIdx := idx
				g := st.Model.Gates[gIdx]
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						wave1P1Text(tok, g.Label)
						outTone, outTxt := "neutral", "待判定"
						switch g.Outcome {
						case "pass":
							outTone, outTxt = "success", "放行 ✓"
						case "fail":
							outTone, outTxt = "danger", "未通过 ✗"
						}
						wave1StatusBadge(tok, outTxt, outTone)
						if g.AbortOnFail {
							wave1StatusBadge(tok, "失败终止下游", "warning")
						}
						if len(g.DependentOperationIDs) > 0 {
							var depNames []string
							for _, opID := range g.DependentOperationIDs {
								if st.OpLabels != nil {
									if lbl := strings.TrimSpace(st.OpLabels[opID]); lbl != "" {
										depNames = append(depNames, lbl)
									}
								}
							}
							if len(depNames) == len(g.DependentOperationIDs) {
								wave1StatusBadge(tok, "作用域："+strings.Join(depNames, "、"), "neutral")
							} else {
								wave1StatusBadge(tok, fmt.Sprintf("已绑定 %d 项下游操作", len(g.DependentOperationIDs)), "neutral")
							}
						}
						ui.Spacer()
						if !st.ReadOnly {
							wave1PillKey(tok, fmt.Sprintf("qc-pass:%s:%s", st.ID, g.ID), "判定通过", g.Outcome == "pass", func() {
								st.SetGateOutcome(gIdx, "pass")
							})
							wave1PillKey(tok, fmt.Sprintf("qc-fail:%s:%s", st.ID, g.ID), "判定失败", g.Outcome == "fail", func() {
								st.SetGateOutcome(gIdx, "fail")
							})
						}
					})
					wave1P2Text(tok, "判定条件："+g.Condition)
					if st.ShowDetails {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing12))).Children(func() {
							ui.Text("通过 → "+g.PassAction).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Success))
							ui.Text("未通过 → "+g.FailAction).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Danger))
						})
					}
				})
			}
		})
	})
}
