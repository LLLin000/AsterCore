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
	ID       string
	Model    asterdoc.QCGateModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
		})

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
				meta := g.ID
				if g.AbortOnFail && state == geo.StatusDanger {
					meta = "ABORT"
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

		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Padding(float32(tok.Spacing8)),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			for idx := range st.Model.Gates {
				gIdx := idx
				g := st.Model.Gates[gIdx]
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(g.Label).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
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
							wave1StatusBadge(tok, "作用域 "+strings.Join(g.DependentOperationIDs, ", "), "neutral")
						}
						if !st.ReadOnly {
							wave1PillKey(tok, fmt.Sprintf("qc-pass:%s:%s", st.ID, g.ID), "判定通过 "+g.ID, g.Outcome == "pass", func() {
								st.Model.Gates[gIdx].Outcome = "pass"
								st.touch(true)
							})
							wave1PillKey(tok, fmt.Sprintf("qc-fail:%s:%s", st.ID, g.ID), "判定失败 "+g.ID, g.Outcome == "fail", func() {
								st.Model.Gates[gIdx].Outcome = "fail"
								st.touch(true)
							})
						}
					})
					ui.Text("IF 条件："+g.Condition).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing12))).Children(func() {
						ui.Text("PASS → "+g.PassAction).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Success))
						ui.Text("ELSE → "+g.FailAction).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Danger))
					})
				})
			}
		})
	})
}
