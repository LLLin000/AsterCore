package asterdoc

import (
	"testing"
)

func TestAllocationMatrixRoundTripAndAudit(t *testing.T) {
	model := AllocationMatrixModel{
		Title:     "骨组织双标 IF 样本分配",
		SourceRef: "grp-1",
		Assays: []AllocationAssayTarget{
			{Key: "assay_col1", Label: "COL1", ControlEnabled: true, ControlLabel: "Ctrl-COL1"},
			{Key: "assay_ocn", Label: "OCN", ControlEnabled: true, ControlLabel: "Ctrl-OCN"},
		},
	}
	for i := 1; i <= 17; i++ {
		grp := "Control"
		if i > 8 {
			grp = "Treatment"
		}
		model.Samples = append(model.Samples, AllocationSampleRow{
			SampleID: fmtSampleID(i),
			Group:    grp,
			Role:     "sample",
			Assignments: map[string]bool{
				"assay_col1": true,
				"assay_ocn":  true,
			},
			AliquotUL:   50,
			AvailableUL: 200,
		})
	}
	model.Controls = []AllocationControlRow{
		{ControlID: "Ctrl-COL1", Label: "Ctrl-COL1", ControlKind: "no_primary", AssayKey: "assay_col1", Role: "negative_control"},
		{ControlID: "Ctrl-OCN", Label: "Ctrl-OCN", ControlKind: "no_primary", AssayKey: "assay_ocn", Role: "negative_control"},
	}

	raw := SerializeAllocationMatrix("alloc-if", "骨组织双标 IF 样本分配", model)
	if !IsAllocationMatrixModule(raw) {
		t.Fatal("expected IsAllocationMatrixModule=true")
	}
	parsed, err := ParseAllocationMatrix(raw)
	if err != nil {
		t.Fatalf("ParseAllocationMatrix: %v", err)
	}
	audit := AuditAllocationMatrix(parsed)
	if audit.IndependentSampleCount != 17 {
		t.Fatalf("IndependentSampleCount = %d, want 17 (controls must not inflate n)", audit.IndependentSampleCount)
	}
	if audit.AssayUnitCount != 34 {
		t.Fatalf("AssayUnitCount = %d, want 34", audit.AssayUnitCount)
	}
	if audit.ControlCount != 2 {
		t.Fatalf("ControlCount = %d, want 2", audit.ControlCount)
	}
	if audit.TotalUnitCount != 36 {
		t.Fatalf("TotalUnitCount = %d, want 36", audit.TotalUnitCount)
	}
	if audit.PerAssaySampleCount["assay_col1"] != 17 || audit.PerAssayControlCount["assay_col1"] != 1 {
		t.Fatalf("unexpected COL1 counts: samples=%d ctrl=%d", audit.PerAssaySampleCount["assay_col1"], audit.PerAssayControlCount["assay_col1"])
	}
	if len(audit.Diagnostics) != 0 {
		t.Fatalf("expected 0 diagnostics for valid matrix, got %+v", audit.Diagnostics)
	}
}

func TestAllocationMatrixControlPollutionAndDuplicateGuard(t *testing.T) {
	model := AllocationMatrixModel{
		Title: "异常审计测试",
		Assays: []AllocationAssayTarget{
			{Key: "assay_col1", Label: "COL1", ControlEnabled: false},
			{Key: "assay_ocn", Label: "OCN", ControlEnabled: false},
		},
		Samples: []AllocationSampleRow{
			{SampleID: "S01", Role: "sample", Assignments: map[string]bool{"assay_col1": true}, AliquotUL: 80, AvailableUL: 100},
			{SampleID: "S01", Role: "sample", Assignments: map[string]bool{"assay_ocn": true}, AliquotUL: 80, AvailableUL: 100},
			{SampleID: "Ctrl-No-Primary", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}, AliquotUL: 80, AvailableUL: 100},
		},
	}
	audit := AuditAllocationMatrix(model)
	if audit.IndependentSampleCount != 2 {
		t.Fatalf("expected unique sample count 2 (excluding duplicate S01), got %d", audit.IndependentSampleCount)
	}
	codes := map[string]bool{}
	for _, d := range audit.Diagnostics {
		codes[d.Code] = true
	}
	for _, want := range []string{"SCI-ALLOC-DUP-SAMPLE", "SCI-ALLOC-CTRL-POLLUTION", "SCI-ALLOC-NO-CTRL", "SCI-ALLOC-LOW-VOL"} {
		if !codes[want] {
			t.Fatalf("expected diagnostic %s, got %+v", want, audit.Diagnostics)
		}
	}
}

func TestSciGraphCollectsAllocationMatrix(t *testing.T) {
	src := "---\ntitle: SC-09 SciGraph\n---\n\n" +
		"```asterlab\nkind: data_table\nid: dt-alloc\nschema: 1\ntitle: 样本检测矩阵\nschema_id: allocation_matrix\n" +
		"columns:\n  - {key: sample_id, label: 样本 ID, value_kind: text}\n  - {key: group, label: 分组, value_kind: text}\n  - {key: role, label: 角色, value_kind: categorical}\n  - {key: assay_col1, label: COL1, value_kind: categorical}\n" +
		"rows:\n  - {sample_id: S01, group: Ctrl, role: sample, assay_col1: \"1\"}\n  - {sample_id: S02, group: Treat, role: sample, assay_col1: \"1\"}\n  - {sample_id: Ctrl-COL1, group: 阴性对照, role: negative_control, control_kind: no_primary, assay_col1: \"1\"}\n```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	g := BuildSciGraph(doc)
	if len(g.Allocations) != 1 {
		t.Fatalf("expected 1 SciAllocationMatrix, got %d", len(g.Allocations))
	}
	if g.Allocations[0].Audit.IndependentSampleCount != 2 || g.Allocations[0].Audit.ControlCount != 1 {
		t.Fatalf("unexpected SciGraph allocation audit: %+v", g.Allocations[0].Audit)
	}
}

func fmtSampleID(i int) string {
	if i < 10 {
		return "S0" + string(rune('0'+i))
	}
	return "S" + string(rune('0'+i/10)) + string(rune('0'+i%10))
}
