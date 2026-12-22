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

// WorkflowDAGState drives SC-18 fork/join DAG inspection, node progression, and cycle guards.
type WorkflowDAGState struct {
	ID       string
	Model    asterdoc.WorkflowDAGModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
}

func (st *WorkflowDAGState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *WorkflowDAGState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

// RenderWorkflowDAGBlock renders SC-18 wrapped in a clean surface panel.
func RenderWorkflowDAGBlock(tok tokens.Tokens, st *WorkflowDAGState, mobile bool) ui.Element {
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
		RenderWorkflowDAGContent(tok, st, mobile)
	})
}

// RenderWorkflowDAGContent renders DAG topology, critical path, cycle blocks, and node status toggles.
func RenderWorkflowDAGContent(tok tokens.Tokens, st *WorkflowDAGState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		eval := asterdoc.EvaluateWorkflowDAG(st.Model)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "多分支并行实验流程拓扑"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("%d 节点 · %d 并行分支", len(st.Model.Nodes), eval.BranchCount), "accent")
			wave1StatusBadge(tok, fmt.Sprintf("关键路径 %.0f min", eval.CriticalPathMin), "neutral")
			if eval.HasCycle {
				wave1StatusBadge(tok, "有向环路硬阻断", "danger")
			} else {
				wave1StatusBadge(tok, "拓扑无环 ✓", "success")
			}
		})

		if !eval.HasCycle && len(eval.TopoOrder) > 0 {
			ui.Text("拓扑序：" + strings.Join(eval.TopoOrder, " → ")).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		}

		if len(st.Model.Nodes) > 0 {
			nodeByID := map[string]asterdoc.DAGNode{}
			for _, n := range st.Model.Nodes {
				nodeByID[n.ID] = n
			}
			orderedIDs := eval.TopoOrder
			if eval.HasCycle || len(orderedIDs) == 0 {
				orderedIDs = make([]string, 0, len(st.Model.Nodes))
				for _, n := range st.Model.Nodes {
					orderedIDs = append(orderedIDs, n.ID)
				}
			}
			railNodes := make([]geo.StepRailNode, 0, len(orderedIDs))
			for _, nid := range orderedIDs {
				n, ok := nodeByID[nid]
				if !ok {
					continue
				}
				nodeState := geo.StatusPlanned
				if eval.HasCycle {
					nodeState = geo.StatusDanger
				} else if n.Status == "done" {
					nodeState = geo.StatusDone
				} else if n.Status == "running" || n.Status == "in_progress" {
					nodeState = geo.StatusActive
				}
				railNodes = append(railNodes, geo.StepRailNode{
					Label:    n.Title,
					Meta:     fmt.Sprintf("%.0f min", n.DurationMin),
					State:    nodeState,
					Progress: 0.65,
					Active:   n.Status == "running" || n.Status == "in_progress",
				})
			}
			geo.StepRail(tok, railNodes, geo.WithStepAxis(geo.AxisHorizontal), geo.WithSignalDoneNodes(), geo.WithStepRailLabel("流程拓扑进度"))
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
			for idx := range st.Model.Nodes {
				nodeIdx := idx
				n := st.Model.Nodes[nodeIdx]
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
					kindTone := "neutral"
					switch n.NodeKind {
					case "fork":
						kindTone = "accent"
					case "join":
						kindTone = "success"
					}
					wave1StatusBadge(tok, strings.ToUpper(n.NodeKind), kindTone)
					ui.Text(n.Title).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
					if n.BranchID != "" {
						wave1StatusBadge(tok, n.BranchID, "neutral")
					}
					if len(n.ParentIDs) > 0 {
						ui.Text("前置 " + strings.Join(n.ParentIDs, "+")).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					}
					ui.Text(fmt.Sprintf("%.0f min", n.DurationMin)).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
					stTone := "neutral"
					if n.Status == "done" {
						stTone = "success"
					}
					wave1StatusBadge(tok, n.Status, stTone)
					if !st.ReadOnly {
						btnLbl := fmt.Sprintf("完成节点 %s", n.ID)
						if n.Status == "done" {
							btnLbl = fmt.Sprintf("已完 %s ✓", n.ID)
						}
						wave1PillKey(tok, fmt.Sprintf("dag-toggle:%s:%s", st.ID, n.ID), btnLbl, n.Status == "done", func() {
							if st.Model.Nodes[nodeIdx].Status == "done" {
								st.Model.Nodes[nodeIdx].Status = "pending"
							} else {
								st.Model.Nodes[nodeIdx].Status = "done"
							}
							st.touch(true)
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
