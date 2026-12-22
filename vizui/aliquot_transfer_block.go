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

// AliquotTransferState drives SC-19 1->N aliquot mapping and volume conservation validation.
type AliquotTransferState struct {
	ID       string
	Model    asterdoc.AliquotTransferModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
}

func (st *AliquotTransferState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *AliquotTransferState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

// RenderAliquotTransferBlock renders SC-19 inside a surface container.
func RenderAliquotTransferBlock(tok tokens.Tokens, st *AliquotTransferState, mobile bool) ui.Element {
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
		RenderAliquotTransferContent(tok, st, mobile)
	})
}

// RenderAliquotTransferContent renders source -> destination 1->N rows, residual budgets, and volume-overflow blocks.
func RenderAliquotTransferContent(tok tokens.Tokens, st *AliquotTransferState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		eval := asterdoc.EvaluateAliquotTransfer(st.Model)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "1→N 样本分装与液体转移映射"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("%d 来源 → %d 分装管", len(st.Model.Rows), eval.TotalAliquots), "accent")
			wave1StatusBadge(tok, fmt.Sprintf("分装 %.0f + 死体积 %.0f / 母液 %.0f µL (余 %.0f µL)", eval.TotalDispensedUL, eval.TotalDeadUL, eval.TotalStockUL, eval.TotalRemainingUL), "neutral")
			blocked := false
			for _, iss := range eval.Issues {
				if iss.Blocking {
					blocked = true
					break
				}
			}
			if blocked {
				wave1StatusBadge(tok, "体积超支阻断", "danger")
			} else {
				wave1StatusBadge(tok, "体积守恒 ✓", "success")
			}
		})

		if eval.TotalStockUL > 0 {
			dispFrac := float32(eval.TotalDispensedUL / eval.TotalStockUL)
			deadFrac := float32(eval.TotalDeadUL / eval.TotalStockUL)
			remFrac := float32(eval.TotalRemainingUL / eval.TotalStockUL)
			dispCol := tok.InfoText
			if eval.TotalRemainingUL < 0 {
				dispCol = tok.Danger
			}
			var segs []geo.RatioSegment
			if dispFrac > 0 {
				segs = append(segs, geo.RatioSegment{Fraction: dispFrac, Color: dispCol, Label: "分装"})
			}
			if remFrac > 0 {
				segs = append(segs, geo.RatioSegment{Fraction: remFrac, Color: tok.Success.Alpha(0.28), Label: "余量"})
			}
			barOpts := []geo.RatioOption{
				geo.WithRatioHeight(float32(tok.Spacing8)),
				geo.WithRatioLabel("分装体积预算"),
			}
			if deadFrac > 0 {
				barOpts = append(barOpts, geo.WithOverfill(deadFrac))
			}
			geo.RatioBar(tok, segs, barOpts...)
		}

		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Padding(float32(tok.Spacing8)),
			s.Gap(float32(tok.Spacing4)),
		).Children(func() {
			for idx := range st.Model.Rows {
				rIdx := idx
				r := st.Model.Rows[rIdx]
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
				rem := r.StockVolUL - float64(len(r.DestIDs))*r.AliquotVolUL - r.DeadVolUL
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
					ui.Text(r.SourceID).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					wave1StatusBadge(tok, fmt.Sprintf("%.0f µL → %d×%.0f µL (+%.0f死)", r.StockVolUL, len(r.DestIDs), r.AliquotVolUL, r.DeadVolUL), "neutral")
					remTone := "success"
					dispCol := tok.InfoText
					if rem < 0 {
						remTone = "danger"
						dispCol = tok.Danger
					} else if rem < 10 {
						remTone = "warning"
						dispCol = tok.Warning
					}
					if r.StockVolUL > 0 {
						rDispFrac := float32((float64(len(r.DestIDs)) * r.AliquotVolUL) / r.StockVolUL)
						rDeadFrac := float32(r.DeadVolUL / r.StockVolUL)
						rOpts := []geo.RatioOption{
							geo.WithRatioWidth(float32(tok.Spacing48) + float32(tok.Spacing24)),
							geo.WithRatioHeight(float32(tok.Spacing8) * 0.75),
							geo.WithRatioLabel(r.SourceID + " 分装占比"),
						}
						if rDeadFrac > 0 {
							rOpts = append(rOpts, geo.WithOverfill(rDeadFrac))
						}
						geo.RatioBar(tok, []geo.RatioSegment{
							{Fraction: rDispFrac, Color: dispCol, Label: "分装"},
						}, rOpts...)
					}
					wave1StatusBadge(tok, fmt.Sprintf("余 %.0f µL", rem), remTone)
					ui.Text("→ " + strings.Join(r.DestIDs, ", ")).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					if !st.ReadOnly {
						wave1PillKey(tok, fmt.Sprintf("aliq-plus:%s:%d", st.ID, rIdx), fmt.Sprintf("%s +10µL", r.ID), false, func() {
							st.Model.Rows[rIdx].AliquotVolUL += 10
							st.touch(true)
						})
						wave1PillKey(tok, fmt.Sprintf("aliq-minus:%s:%d", st.ID, rIdx), fmt.Sprintf("%s -10µL", r.ID), false, func() {
							if st.Model.Rows[rIdx].AliquotVolUL > 10 {
								st.Model.Rows[rIdx].AliquotVolUL -= 10
								st.touch(true)
							}
						})
					}
				})
			}
		})

		for _, iss := range eval.Issues {
			tone := "warning"
			if iss.Blocking {
				tone = "danger"
			}
			wave1StatusBadge(tok, iss.Message, tone)
		}
	})
}
