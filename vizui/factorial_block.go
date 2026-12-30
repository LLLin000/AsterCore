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

// FactorialMatrixState drives SC-08 factorial combination planning, biological n edits, and randomization.
type FactorialMatrixState struct {
	ID       string
	Model    asterdoc.FactorialMatrixModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
}

func (st *FactorialMatrixState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *FactorialMatrixState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

// RenderFactorialMatrixBlock renders SC-08 wrapped in a clean surface panel.
func RenderFactorialMatrixBlock(tok tokens.Tokens, st *FactorialMatrixState, mobile bool) ui.Element {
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
		RenderFactorialMatrixContent(tok, st, mobile)
	})
}

// RenderFactorialMatrixContent renders factor axes, cell grid, and balance/n diagnostics.
func RenderFactorialMatrixContent(tok tokens.Tokens, st *FactorialMatrixState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		sum := asterdoc.EvaluateFactorialMatrix(st.Model)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "多因素实验设计矩阵"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("%d 因素 · %d 条件格", sum.FactorCount, sum.CellCount), "accent")
			wave1StatusBadge(tok, fmt.Sprintf("生物学 n=%d · 复孔槽 %d", sum.TotalBiologicalUnits, sum.TotalTechnicalWells), "neutral")
			balTxt, balTone := "各组 n 均衡 (条件序随机)", "success"
			if !sum.Balanced {
				balTxt, balTone = "非均衡组合", "warning"
			}
			wave1StatusBadge(tok, balTxt, balTone)
			if st.Model.DesignOnly {
				wave1StatusBadge(tok, "纯设计参考", "neutral")
			}
		})

		if len(st.Model.Factors) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				for _, f := range st.Model.Factors {
					wave1StatusBadge(tok, fmt.Sprintf("%s: %s", f.Name, strings.Join(f.Levels, " / ")), "neutral")
				}
			})
		}

		if !st.ReadOnly {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1PillKey(tok, "fac-rerand:"+st.ID, "重排随机序 (Seed+1)", false, func() {
					st.Model.Seed++
					asterdoc.AssignFactorialRandomOrder(&st.Model)
					st.touch(true)
				})
				wave1PillKey(tok, "fac-all-n-up:"+st.ID, "全组 n+1", false, func() {
					for i := range st.Model.Cells {
						if st.Model.Cells[i].Role == "blank" {
							continue
						}
						st.Model.Cells[i].IndependentN++
					}
					st.touch(true)
				})
				wave1PillKey(tok, "fac-all-n-down:"+st.ID, "全组 n-1", false, func() {
					for i := range st.Model.Cells {
						if st.Model.Cells[i].Role == "blank" {
							continue
						}
						if st.Model.Cells[i].IndependentN > 1 {
							st.Model.Cells[i].IndependentN--
						}
					}
					st.touch(true)
				})
			})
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
			for idx := range st.Model.Cells {
				cellIdx := idx
				c := st.Model.Cells[cellIdx]
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
					ui.Text(fmt.Sprintf("#%d", c.RandomOrder)).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.FontWeight(s.Semibold), s.TextColor(tok.Accent))
					ui.Text(c.GroupLabel).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
					roleTone := "neutral"
					if c.Role == "control" {
						roleTone = "accent"
					}
					wave1StatusBadge(tok, c.Role, roleTone)
					if c.IndependentN > 0 {
						dotRole := geo.DotTreatment
						if c.Role == "control" {
							dotRole = geo.DotControl
						} else if c.IndependentN == 1 && c.TechReplicates >= 4 {
							dotRole = geo.DotWarn
						}
						geo.DotMatrix(tok, c.IndependentN, max(1, c.TechReplicates),
							geo.WithRole(dotRole),
							geo.WithMaxClusters(6),
							geo.WithMaxPerCluster(4),
							geo.WithDotLabel(fmt.Sprintf("%d×%d", c.IndependentN, max(1, c.TechReplicates))),
						)
					}
					wave1StatusBadge(tok, fmt.Sprintf("n=%d · rep×%d (%d 孔)", c.IndependentN, c.TechReplicates, c.IndependentN*c.TechReplicates), "neutral")
					if c.BlockID != "" {
						ui.Text(c.BlockID).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					}
					if !st.ReadOnly {
						wave1PillKey(tok, fmt.Sprintf("fac-cell-n-minus:%s:%d", st.ID, cellIdx), fmt.Sprintf("%s n-1", c.ID), false, func() {
							if st.Model.Cells[cellIdx].IndependentN > 1 {
								st.Model.Cells[cellIdx].IndependentN--
								st.touch(true)
							}
						})
						wave1PillKey(tok, fmt.Sprintf("fac-cell-n-plus:%s:%d", st.ID, cellIdx), fmt.Sprintf("%s n+1", c.ID), false, func() {
							st.Model.Cells[cellIdx].IndependentN++
							st.touch(true)
						})
					}
				})
			}
		})

		for _, iss := range sum.Issues {
			tone := "warning"
			if iss.Blocking {
				tone = "danger"
			}
			wave1StatusBadge(tok, iss.Message, tone)
		}
	})
}
