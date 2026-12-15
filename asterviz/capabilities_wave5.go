package asterviz

import (
	"fmt"
	"strings"
)

// Wave5CapabilityRegistrations returns Track A Wave 5 complex/longitudinal scientific capability metadata.
func Wave5CapabilityRegistrations() []ComponentCapabilityRegistration {
	return []ComponentCapabilityRegistration{
		{
			ID:          "design.factorial_matrix",
			Component:   "SC-08",
			Version:     1,
			Description: "Build multi-factor condition combination matrices (e.g. Genotype x Treatment) with Cartesian expansion, condition-level cell order randomization, and biological n tracking (no auto-confounded batch blocks).",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "data_table@1/factorial_matrix",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"factorial", "DOE", "2x2", "randomization", "blocking", "多因素", "因子设计", "SC-08"},
		},
		{
			ID:          "workflow.dag_subflow",
			Component:   "SC-18",
			Version:     1,
			Description: "Model fork-join multi-branch experiment DAGs inside subflow@1 with Kahn topological ordering, critical-path runtime estimation, and hard-blocking cycle detection.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "subflow@1/workflow_dag",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"DAG", "fork", "join", "branch", "topological", "并行分支", "工作流图", "SC-18"},
		},
		{
			ID:          "labware.aliquot_transfer",
			Component:   "SC-19",
			Version:     1,
			Description: "Plan 1->N sample split and aliquot transfers preserving dead volume, cumulative multi-row volume conservation blocking, destination uniqueness, and parent sample linkage.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "data_table@1/aliquot_transfer",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"aliquot", "1->N", "split", "transfer", "volume conservation", "分装", "液体转移", "SC-19"},
		},
		{
			ID:          "qc.troubleshooting_gate",
			Component:   "SC-20",
			Version:     1,
			Description: "Define conditional If/Else troubleshooting QC gates inside checklist@1 with explicit DependentOperationIDs targeting, per-gate abort propagation, and recovery.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "checklist@1/qc_gate",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"QC gate", "If Else", "troubleshooting", "abort", "质控门控", "止损", "SC-20"},
		},
		{
			ID:          "schedule.multiday_calendar",
			Component:   "SC-22",
			Version:     1,
			Description: "Schedule longitudinal anchor-relative multi-day campaigns (D0..D14+) with ±1d event rescheduling and deterministic downstream dependency cascading while preserving frozen Planned baseline.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "timer@1/schedule_calendar",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"multi-day", "calendar", "D0", "cascade shift", "跨天日程", "长期随访", "SC-22"},
		},
		{
			ID:          "analysis.group_compare",
			Component:   "SC-27",
			Version:     1,
			Description: "Run biological-unit ΔCt-scale hypothesis tests (Welch t, paired t, Mann-Whitney U normal approx, one-way ANOVA) with ΔΔCt fold change back-transformation, efficiency assumption disclosure, pseudo-replication guard, and display-mask blinding (BlindRedactedView for redacted reads).",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "data_table@1/group_compare",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"ddCt", "DeltaCt", "Welch t", "ANOVA", "Mann-Whitney", "blinding", "统计比较", "解盲", "SC-27"},
		},
	}
}

// Wave5CapabilityRegistrationsYAML formats Wave5CapabilityRegistrations as YAML blocks.
func Wave5CapabilityRegistrationsYAML() string {
	var b strings.Builder
	for i, r := range Wave5CapabilityRegistrations() {
		if i > 0 {
			b.WriteString("\n---\n")
		}
		fmt.Fprintf(&b, "id: %s\n", r.ID)
		fmt.Fprintf(&b, "component: %s\n", r.Component)
		fmt.Fprintf(&b, "version: %d\n", r.Version)
		fmt.Fprintf(&b, "description: %s\n", r.Description)
		b.WriteString("operations:\n")
		for _, op := range r.Operations {
			fmt.Fprintf(&b, "  - %s\n", op)
		}
		fmt.Fprintf(&b, "schema_ref: %s\n", r.SchemaRef)
		b.WriteString("supports:\n")
		for _, sp := range r.Supports {
			fmt.Fprintf(&b, "  - %s\n", sp)
		}
		b.WriteString("search_terms:\n")
		for _, st := range r.SearchTerms {
			fmt.Fprintf(&b, "  - %s\n", st)
		}
	}
	return b.String()
}
