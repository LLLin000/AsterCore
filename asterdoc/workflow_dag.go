package asterdoc

import (
	"fmt"
	"strings"
)

// DAGNode represents one step node inside an SC-18 workflow fork/join graph.
type DAGNode struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	NodeKind    string   `json:"nodeKind"` // "start" | "fork" | "branch" | "join" | "terminal"
	BranchID    string   `json:"branchID,omitempty"`
	ParentIDs   []string `json:"parentIDs,omitempty"`
	DurationMin float64  `json:"durationMin,omitempty"`
	TransferRef string   `json:"transferRef,omitempty"`
	Status      string   `json:"status,omitempty"` // "pending" | "active" | "done" | "skipped"
}

// WorkflowDAGIssue reports cycle detection (hard-block), dangling edges, or orphan branches.
type WorkflowDAGIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	Blocking bool   `json:"blocking,omitempty"`
	NodeID   string `json:"nodeID,omitempty"`
	Message  string `json:"message"`
}

// WorkflowDAGModel is the canonical SC-18 payload stored inside subflow@1.
type WorkflowDAGModel struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Collapsed bool      `json:"collapsed,omitempty"`
	Nodes     []DAGNode `json:"nodes"`
}

// WorkflowDAGEval holds topological execution order, critical-path duration, and diagnostics.
type WorkflowDAGEval struct {
	HasCycle        bool               `json:"hasCycle"`
	TopoOrder       []string           `json:"topoOrder,omitempty"`
	CriticalPathMin float64            `json:"criticalPathMin"`
	BranchCount     int                `json:"branchCount"`
	DoneCount       int                `json:"doneCount"`
	Issues          []WorkflowDAGIssue `json:"issues,omitempty"`
}

// IsWorkflowDAGSubflow reports whether a subflow@1 map encodes an SC-18 DAG workflow.
func IsWorkflowDAGSubflow(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "subflow" {
		return false
	}
	for _, it := range mapSlice(data["items"]) {
		if textValue(it, "node_kind") != "" || textValue(it, "branch_id") != "" {
			return true
		}
		if _, ok := it["parent_ids"]; ok {
			return true
		}
	}
	return false
}

// BlankWorkflowDAGModel builds a valid fork -> branch -> join workflow referencing an explicit transfer module if present.
func BlankWorkflowDAGModel(transferRef string) WorkflowDAGModel {
	ref := strings.TrimSpace(transferRef)
	return WorkflowDAGModel{
		ID:    "subflow-dag",
		Title: "多分支并行实验流程拓扑 (DAG)",
		Nodes: []DAGNode{
			{ID: "n-split", Title: "样本前处理与分流", NodeKind: "fork", BranchID: "main", DurationMin: 20, Status: "pending"},
			{ID: "n-branch-wb", Title: "分支 A：蛋白定量与 WB", NodeKind: "branch", BranchID: "Branch-A", ParentIDs: []string{"n-split"}, DurationMin: 120, TransferRef: ref, Status: "pending"},
			{ID: "n-branch-qpcr", Title: "分支 B：RNA 提取与 qPCR", NodeKind: "branch", BranchID: "Branch-B", ParentIDs: []string{"n-split"}, DurationMin: 95, TransferRef: ref, Status: "pending"},
			{ID: "n-join", Title: "汇合节点：多指标关联分析", NodeKind: "join", BranchID: "main", ParentIDs: []string{"n-branch-wb", "n-branch-qpcr"}, DurationMin: 30, Status: "pending"},
		},
	}
}

// DefaultWorkflowDAGModel builds a valid fork -> Branch A (WB) / Branch B (qPCR) -> Join integrative workflow.
func DefaultWorkflowDAGModel() WorkflowDAGModel {
	return WorkflowDAGModel{
		ID:    "subflow-dag",
		Title: "多分支并行实验流程拓扑 (DAG)",
		Nodes: []DAGNode{
			{ID: "n-split", Title: "样本裂解与分流", NodeKind: "fork", BranchID: "main", DurationMin: 20, Status: "pending"},
			{ID: "n-branch-wb", Title: "分支 A：蛋白定量与 WB", NodeKind: "branch", BranchID: "Branch-A", ParentIDs: []string{"n-split"}, DurationMin: 120, TransferRef: "table-aliquot", Status: "pending"},
			{ID: "n-branch-qpcr", Title: "分支 B：RNA 提取与 qPCR", NodeKind: "branch", BranchID: "Branch-B", ParentIDs: []string{"n-split"}, DurationMin: 95, TransferRef: "table-aliquot", Status: "pending"},
			{ID: "n-join", Title: "汇合节点：多组学关联分析", NodeKind: "join", BranchID: "main", ParentIDs: []string{"n-branch-wb", "n-branch-qpcr"}, DurationMin: 30, Status: "pending"},
		},
	}
}

// EvaluateWorkflowDAG runs Kahn topological sort, detects cycles as hard-blocks, and calculates critical path.
func EvaluateWorkflowDAG(m WorkflowDAGModel) WorkflowDAGEval {
	eval := WorkflowDAGEval{}
	if len(m.Nodes) == 0 {
		eval.Issues = append(eval.Issues, WorkflowDAGIssue{
			Code: "empty_dag", Severity: "error", Blocking: true,
			Message: "流程拓扑至少需要 1 个节点。",
		})
		return eval
	}
	byID := make(map[string]DAGNode, len(m.Nodes))
	inDeg := make(map[string]int, len(m.Nodes))
	children := make(map[string][]string, len(m.Nodes))
	branches := map[string]bool{}
	for _, n := range m.Nodes {
		if n.ID == "" {
			eval.Issues = append(eval.Issues, WorkflowDAGIssue{
				Code: "missing_node_id", Severity: "error", Blocking: true,
				Message: "DAG 节点存在空 ID。",
			})
			continue
		}
		if _, dup := byID[n.ID]; dup {
			eval.Issues = append(eval.Issues, WorkflowDAGIssue{
				Code: "duplicate_node_id", Severity: "error", Blocking: true, NodeID: n.ID,
				Message: fmt.Sprintf("DAG 节点 ID 重复：%q。", n.ID),
			})
			continue
		}
		byID[n.ID] = n
		inDeg[n.ID] = 0
		if n.BranchID != "" && n.BranchID != "main" {
			branches[n.BranchID] = true
		}
		if n.Status == "done" {
			eval.DoneCount++
		}
	}
	eval.BranchCount = len(branches)

	for _, n := range m.Nodes {
		for _, pid := range n.ParentIDs {
			if pid == n.ID {
				eval.HasCycle = true
				eval.Issues = append(eval.Issues, WorkflowDAGIssue{
					Code: "self_cycle", Severity: "error", Blocking: true, NodeID: n.ID,
					Message: fmt.Sprintf("检测到自环依赖：%s -> %s（硬阻断）。", n.ID, n.ID),
				})
				continue
			}
			if _, ok := byID[pid]; !ok {
				eval.Issues = append(eval.Issues, WorkflowDAGIssue{
					Code: "missing_parent", Severity: "error", Blocking: true, NodeID: n.ID,
					Message: fmt.Sprintf("节点 %s 引用了不存在的前置节点 %q。", n.ID, pid),
				})
				continue
			}
			children[pid] = append(children[pid], n.ID)
			inDeg[n.ID]++
		}
	}

	queue := []string{}
	for _, n := range m.Nodes {
		if inDeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	earliestEnd := make(map[string]float64, len(m.Nodes))
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		eval.TopoOrder = append(eval.TopoOrder, cur)
		node := byID[cur]
		maxParentEnd := 0.0
		for _, pid := range node.ParentIDs {
			if earliestEnd[pid] > maxParentEnd {
				maxParentEnd = earliestEnd[pid]
			}
		}
		dur := node.DurationMin
		if dur < 0 {
			dur = 0
		}
		earliestEnd[cur] = maxParentEnd + dur
		if earliestEnd[cur] > eval.CriticalPathMin {
			eval.CriticalPathMin = earliestEnd[cur]
		}
		for _, ch := range children[cur] {
			inDeg[ch]--
			if inDeg[ch] == 0 {
				queue = append(queue, ch)
			}
		}
	}
	if len(eval.TopoOrder) < len(byID) {
		eval.HasCycle = true
		eval.Issues = append(eval.Issues, WorkflowDAGIssue{
			Code: "dag_cycle_detected", Severity: "error", Blocking: true,
			Message: fmt.Sprintf("流程拓扑存在有向环路（Cycle）：%d/%d 节点无法进入合法拓扑序，禁止启动执行。", len(byID)-len(eval.TopoOrder), len(byID)),
		})
	}
	return eval
}

// ToBlockMap serializes WorkflowDAGModel into a valid subflow@1 map.
func (m WorkflowDAGModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "subflow-dag")
	title := firstNonEmpty(strings.TrimSpace(m.Title), "多分支并行实验流程拓扑")
	items := make([]any, 0, len(m.Nodes))
	for _, n := range m.Nodes {
		pids := make([]any, 0, len(n.ParentIDs))
		for _, p := range n.ParentIDs {
			pids = append(pids, p)
		}
		item := map[string]any{
			"id":           n.ID,
			"title":        n.Title,
			"node_kind":    firstNonEmpty(n.NodeKind, "branch"),
			"branch_id":    n.BranchID,
			"parent_ids":   pids,
			"duration_min": n.DurationMin,
			"status":       firstNonEmpty(n.Status, "pending"),
		}
		if n.TransferRef != "" {
			item["transfer_ref"] = n.TransferRef
		}
		items = append(items, item)
	}
	return map[string]any{
		"kind":      "subflow",
		"id":        id,
		"schema":    1,
		"title":     title,
		"collapsed": m.Collapsed,
		"items":     items,
	}
}

// ParseWorkflowDAGFromSubflow parses a subflow@1 map into WorkflowDAGModel.
func ParseWorkflowDAGFromSubflow(data map[string]any) (WorkflowDAGModel, bool) {
	if !IsWorkflowDAGSubflow(data) {
		return WorkflowDAGModel{}, false
	}
	collapsed, _ := data["collapsed"].(bool)
	out := WorkflowDAGModel{
		ID:        textValue(data, "id"),
		Title:     firstNonEmpty(textValue(data, "title"), "多分支并行实验流程拓扑"),
		Collapsed: collapsed,
	}
	for _, it := range mapSlice(data["items"]) {
		dur := 0.0
		if v, ok := numericValue(it["duration_min"]); ok {
			dur = v
		}
		out.Nodes = append(out.Nodes, DAGNode{
			ID:          textValue(it, "id"),
			Title:       textValue(it, "title"),
			NodeKind:    firstNonEmpty(textValue(it, "node_kind"), "branch"),
			BranchID:    textValue(it, "branch_id"),
			ParentIDs:   stringList(it, "parent_ids"),
			DurationMin: dur,
			TransferRef: textValue(it, "transfer_ref"),
			Status:      firstNonEmpty(textValue(it, "status"), "pending"),
		})
	}
	return out, true
}
