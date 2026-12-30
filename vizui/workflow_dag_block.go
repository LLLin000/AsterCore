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
	ID          string
	Model       asterdoc.WorkflowDAGModel
	ReadOnly    bool
	ShowDetails bool // SCI-005.5 P3 collapsible details drawer
	Rev         *ui.Signal[uint64]
	OnChange    func()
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

func localizedDAGNodeKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "start":
		return "起点"
	case "fork":
		return "分流"
	case "branch":
		return "分支"
	case "join":
		return "汇合"
	case "terminal", "end":
		return "终点"
	default:
		return "步骤"
	}
}

func localizedDAGNodeStatus(status string) (label string, tone string) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "done":
		return "已完成", "success"
	case "active", "running", "in_progress":
		return "进行中", "accent"
	case "skipped":
		return "已跳过", "neutral"
	default:
		return "待执行", "neutral"
	}
}

// ToggleNodeDone toggles a DAG node between pending and done.
// Refuses mutation when st.ReadOnly is true or when the DAG contains a cycle (G-005E-3).
func (st *WorkflowDAGState) ToggleNodeDone(nodeIdx int) bool {
	if st == nil || st.ReadOnly || nodeIdx < 0 || nodeIdx >= len(st.Model.Nodes) {
		return false
	}
	eval := asterdoc.EvaluateWorkflowDAG(st.Model)
	if eval.HasCycle {
		return false
	}
	if st.Model.Nodes[nodeIdx].Status == "done" {
		st.Model.Nodes[nodeIdx].Status = "pending"
	} else {
		st.Model.Nodes[nodeIdx].Status = "done"
	}
	st.touch(true)
	return true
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
			ui.Spacer()
			wave1DetailsToggle(tok, "dag-details:"+st.ID, st.ShowDetails, "执行顺序", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured KPI strip
		cycleState := "无环"
		if eval.HasCycle {
			cycleState = "含环阻断"
		}
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "关键路径", fmt.Sprintf("%.0f min", eval.CriticalPathMin), true) },
			func() { wave1KPIItem(tok, "节点 / 分支", fmt.Sprintf("%d / %d", len(st.Model.Nodes), eval.BranchCount), false) },
			func() { wave1KPIItem(tok, "拓扑校验", cycleState, false) },
		)

		nodeByID := map[string]asterdoc.DAGNode{}
		for _, n := range st.Model.Nodes {
			nodeByID[n.ID] = n
		}
		nodeTitle := func(nid string) string {
			if n, ok := nodeByID[nid]; ok && strings.TrimSpace(n.Title) != "" {
				return n.Title
			}
			return "未知节点"
		}

		if st.ShowDetails && !eval.HasCycle && len(eval.TopoOrder) > 0 {
			orderedTitles := make([]string, 0, len(eval.TopoOrder))
			for _, nid := range eval.TopoOrder {
				orderedTitles = append(orderedTitles, nodeTitle(nid))
			}
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, "执行顺序："+strings.Join(orderedTitles, " → "))
			})
		}

		if len(st.Model.Nodes) > 0 {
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
				isActive := n.Status == "active" || n.Status == "running" || n.Status == "in_progress"
				nodeState := geo.StatusPlanned
				var prog float32
				if eval.HasCycle {
					nodeState = geo.StatusDanger
				} else if n.Status == "done" {
					nodeState = geo.StatusDone
					prog = 1.0
				} else if isActive {
					nodeState = geo.StatusActive
					prog = 0.5
				}
				railNodes = append(railNodes, geo.StepRailNode{
					Label:    n.Title,
					Meta:     fmt.Sprintf("%.0f min", n.DurationMin),
					State:    nodeState,
					Progress: prog,
					Active:   isActive,
				})
			}
			geo.StepRail(tok, railNodes, geo.WithStepAxis(geo.AxisHorizontal), geo.WithSignalDoneNodes(), geo.WithStepRailLabel("流程拓扑进度"))
		}

		wave1BenchTable(tok, func() {
			wave1BenchTableHeader(tok, []wave1BenchCol{
				{Label: "节点 / 类型", Grow: 2, Tier: "p1"},
				{Label: "耗时 / 状态", Grow: 2, End: true, Tier: "p2"},
			})
			for idx := range st.Model.Nodes {
				nodeIdx := idx
				n := st.Model.Nodes[nodeIdx]
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12))).Children(func() {
					kindTone := "neutral"
					switch n.NodeKind {
					case "fork":
						kindTone = "accent"
					case "join":
						kindTone = "success"
					}
					wave1StatusBadge(tok, localizedDAGNodeKind(n.NodeKind), kindTone)
					wave1P1Text(tok, n.Title)
					if n.BranchID != "" && n.BranchID != "main" {
						wave1StatusBadge(tok, n.BranchID, "neutral")
					}
					if st.ShowDetails && len(n.ParentIDs) > 0 {
						pTitles := make([]string, 0, len(n.ParentIDs))
						for _, pid := range n.ParentIDs {
							pTitles = append(pTitles, nodeTitle(pid))
						}
						wave1P2Text(tok, "前置："+strings.Join(pTitles, "、"))
					}
					ui.Spacer()
					wave1P2Text(tok, fmt.Sprintf("%.0f min", n.DurationMin))
					stLabel, stTone := localizedDAGNodeStatus(n.Status)
					wave1StatusBadge(tok, stLabel, stTone)
					if !st.ReadOnly && !eval.HasCycle {
						btnLbl := fmt.Sprintf("完成「%s」", n.Title)
						if n.Status == "done" {
							btnLbl = fmt.Sprintf("已完成「%s」 ✓", n.Title)
						}
						wave1PillKey(tok, fmt.Sprintf("dag-toggle:%s:%s", st.ID, n.ID), btnLbl, n.Status == "done", func() {
							st.ToggleNodeDone(nodeIdx)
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
