package vizui

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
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
					if rem < 0 {
						remTone = "danger"
					} else if rem < 10 {
						remTone = "warning"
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
