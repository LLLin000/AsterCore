package asterdoc

import (
	"strings"
	"testing"
)

func TestXC007_LayoutWorkflowDAGUsesSharedSugiyamaKernel(t *testing.T) {
	m := DefaultWorkflowDAGModel()
	layout, err := LayoutWorkflowDAG(m, "LR")
	if err != nil {
		t.Fatalf("LayoutWorkflowDAG failed: %v", err)
	}
	if !layout.UsedMermaidKernel || layout.HasCycle {
		t.Fatalf("expected mermaid Sugiyama kernel without cycle, got %+v", layout)
	}
	if layout.Width <= 0 || layout.Height <= 0 || len(layout.Nodes) != len(m.Nodes) || len(layout.Edges) != 4 {
		t.Fatalf("unexpected layout geometry: w=%v h=%v nodes=%d edges=%d", layout.Width, layout.Height, len(layout.Nodes), len(layout.Edges))
	}
	// Critical path: n-split(20) -> n-branch-wb(120) -> n-join(30) = 170 min.
	if layout.CriticalPathMin != 170 {
		t.Fatalf("expected criticalPathMin=170, got %v", layout.CriticalPathMin)
	}
	critMap := make(map[string]bool)
	for _, id := range layout.CriticalNodeIDs {
		critMap[id] = true
	}
	if !critMap["n-split"] || !critMap["n-branch-wb"] || !critMap["n-join"] || critMap["n-branch-qpcr"] {
		t.Fatalf("unexpected critical path nodes: %v", layout.CriticalNodeIDs)
	}
	for _, e := range layout.Edges {
		if len(e.Points) < 4 {
			t.Fatalf("expected cubic Bezier points from Sugiyama kernel for edge %s->%s, got %d", e.FromID, e.ToID, len(e.Points))
		}
	}
}

func TestXC007_PreviewAndConfirmPromoteMermaidZeroGuessingAndFailClosed(t *testing.T) {
	src := `flowchart LR
    A["样本裂解"] --> B["分支 WB"]
    A --> C["分支 qPCR"]
    B & C --> D["关联分析"]`

	prev, err := PreviewPromoteMermaidToWorkflowDAG(src)
	if err != nil {
		t.Fatalf("PreviewPromoteMermaidToWorkflowDAG failed: %v", err)
	}
	if !prev.CanConfirm || !prev.RequiresUserConfirmation || len(prev.DetectedCycles) != 0 {
		t.Fatalf("unexpected preview flags: %+v", prev)
	}
	if prev.SourceNodeCount != 4 || prev.SourceEdgeCount != 4 {
		t.Fatalf("expected 4 nodes & 4 edges, got nodes=%d edges=%d", prev.SourceNodeCount, prev.SourceEdgeCount)
	}
	// Zero silent guessing: every duration_min must be 0 and disclosed in MissingFields.
	if len(prev.MissingFields) != 4 {
		t.Fatalf("expected 4 missing duration_min fields, got %v", prev.MissingFields)
	}
	for _, n := range prev.CandidateDAG.Nodes {
		if n.DurationMin != 0 || n.TransferRef != "" {
			t.Fatalf("guessed unstated parameter on node %+v", n)
		}
	}

	// Unconfirmed promotion MUST fail closed.
	if _, err := ConfirmPromoteMermaidToWorkflowDAG(prev, false, PromoteConfirmOptions{}); err == nil {
		t.Fatalf("expected unconfirmed promotion to fail closed")
	}

	// Confirmed promotion applies explicit user durations.
	dag, err := ConfirmPromoteMermaidToWorkflowDAG(prev, true, PromoteConfirmOptions{
		BlockID:       "wf-promoted",
		NodeDurations: map[string]float64{"A": 15, "B": 120, "C": 90, "D": 25},
	})
	if err != nil {
		t.Fatalf("ConfirmPromoteMermaidToWorkflowDAG failed: %v", err)
	}
	if dag.ID != "wf-promoted" || EvaluateWorkflowDAG(dag).CriticalPathMin != 160 {
		t.Fatalf("unexpected confirmed DAG: %+v", dag)
	}

	// Cycle MUST be detected and block confirmation.
	cyclicSrc := `flowchart TD
    X[Step X] --> Y[Step Y]
    Y --> X`
	cycPrev, err := PreviewPromoteMermaidToWorkflowDAG(cyclicSrc)
	if err != nil {
		t.Fatalf("expected cyclic flowchart to return preview with cycle block, got err=%v", err)
	}
	if cycPrev.CanConfirm || len(cycPrev.DetectedCycles) == 0 {
		t.Fatalf("expected cycle block in preview: %+v", cycPrev)
	}
	if _, err := ConfirmPromoteMermaidToWorkflowDAG(cycPrev, true, PromoteConfirmOptions{}); err == nil {
		t.Fatalf("expected cyclic promotion confirm to fail closed")
	}

	// Fail-closed unsupported syntax cases.
	badInputs := []struct {
		name string
		src  string
	}{
		{"empty", "   "},
		{"non-flowchart", "sequenceDiagram\nA->>B: hello"},
		{"xychart-beta", "xychart-beta\nline [1,2,3]"},
		{"undirected edge", "flowchart LR\nA --- B"},
		{"bidirectional edge", "flowchart LR\nA <--> B"},
		{"click directive", "flowchart LR\nA --> B\nclick A call evil()"},
		{"unclosed subgraph", "flowchart LR\nsubgraph s1\nA --> B"},
		{"unrecognized line", "flowchart LR\nA --> B\n??? garbage ???"},
	}
	for _, tc := range badInputs {
		if _, err := PreviewPromoteMermaidToWorkflowDAG(tc.src); err == nil {
			t.Errorf("case %s: expected fail-closed error, got nil", tc.name)
		}
	}

	// Export header check.
	exported := ExportWorkflowDAGToMermaid(dag)
	if !strings.HasPrefix(exported, "%% exported-from: workflow_dag:wf-promoted\nflowchart LR\n") {
		t.Fatalf("unexpected exported mermaid header:\n%s", exported)
	}
}
