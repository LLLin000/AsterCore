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
	ID          string
	Model       asterdoc.FactorialMatrixModel
	ReadOnly    bool
	ShowDetails bool // SCI-005.5 P3 collapsible details drawer
	Rev         *ui.Signal[uint64]
	OnChange    func()
}

func localizedFactorialRole(role string) (string, string) {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "control":
		return "对照组", "accent"
	case "positive_control":
		return "阳性对照", "accent"
	case "negative_control":
		return "阴性对照", "neutral"
	case "blank":
		return "空白对照", "neutral"
	default:
		return "处理组", "neutral"
	}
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
			ui.Spacer()
			wave1DetailsToggle(tok, "fac-details:"+st.ID, st.ShowDetails, "因子明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured KPI strip
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "生物学样本", fmt.Sprintf("n=%d", sum.TotalBiologicalUnits), true) },
			func() { wave1KPIItem(tok, "复孔总槽", fmt.Sprintf("%d", sum.TotalTechnicalWells), true) },
			func() { wave1KPIItem(tok, "因素 / 条件格", fmt.Sprintf("%d / %d", sum.FactorCount, sum.CellCount), false) },
		)

		if st.ShowDetails && len(st.Model.Factors) > 0 {
			wave1AdvDrawer(tok, func() {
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

		wave1BenchTable(tok, func() {
			wave1BenchTableHeader(tok, []wave1BenchCol{
				{Label: "随机序 / 条件组", Grow: 2, Tier: "p1"},
				{Label: "独立 n / 复孔", Grow: 2, Tier: "p2"},
			})
			for idx := range st.Model.Cells {
				cellIdx := idx
				c := st.Model.Cells[cellIdx]
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12))).Children(func() {
					ui.Text(fmt.Sprintf("#%d", c.RandomOrder)).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.FontWeight(s.Semibold), s.TextColor(tok.Accent))
					wave1P1Text(tok, c.GroupLabel)
					roleLbl, roleTone := localizedFactorialRole(c.Role)
					wave1StatusBadge(tok, roleLbl, roleTone)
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
					wave1P2Text(tok, fmt.Sprintf("n=%d · 复孔×%d (%d 孔)", c.IndependentN, c.TechReplicates, c.IndependentN*c.TechReplicates))
					if st.ShowDetails && c.BlockID != "" {
						wave1P2Text(tok, c.BlockID)
					}
					if !st.ReadOnly && c.Role != "blank" {
						wave1PillKey(tok, fmt.Sprintf("fac-cell-n-minus:%s:%d", st.ID, cellIdx), "n-1", false, func() {
							if st.Model.Cells[cellIdx].IndependentN > 1 {
								st.Model.Cells[cellIdx].IndependentN--
								st.touch(true)
							}
						})
						wave1PillKey(tok, fmt.Sprintf("fac-cell-n-plus:%s:%d", st.ID, cellIdx), "n+1", false, func() {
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
