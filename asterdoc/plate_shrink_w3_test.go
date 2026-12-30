package asterdoc

import (
	"strings"
	"testing"
)

func TestPlateShrinkImpact_EmptyAndPureEdgePBSDoNotBlock(t *testing.T) {
	p := &Plate{
		ID:       "pl-empty",
		Title:    "96 孔板",
		Format:   96,
		Rows:     8,
		Columns:  12,
		Topology: "plate",
		Roles: map[string]string{
			"A1":  "edge_pbs",
			"A12": "edge_pbs",
			"H1":  "edge_pbs",
			"H12": "edge_pbs",
		},
		Layers: map[string]map[string]string{
			"防蒸发": {"H12": "PBS"},
		},
	}

	im := ComputePlateShrinkImpact(p, 4, 6) // 96 -> 24
	if !im.IsShrink {
		t.Fatal("expected IsShrink=true for 96->24")
	}
	if im.RequiresConfirmation() {
		t.Fatalf("pure edge_pbs OOB wells must not require confirmation, got %+v", im)
	}
	if len(im.EdgePBSWells) != 3 {
		t.Fatalf("expected 3 OOB pure edge_pbs wells (A12,H1,H12), got %v", im.EdgePBSWells)
	}
	if len(im.AffectedWells) != 0 {
		t.Fatalf("expected 0 AffectedWells, got %v", im.AffectedWells)
	}
}

func TestPlateShrinkImpact_DetectsAssignedPinnedExcludedSamplesAndBlank(t *testing.T) {
	p := &Plate{
		ID:       "pl-occupied",
		Title:    "96 孔板",
		Format:   96,
		Rows:     8,
		Columns:  12,
		Topology: "plate",
		Groups: map[string][]string{
			"g-ctrl":  {"B2", "E1", "E2"},
			"g-treat": {"F5", "H12"},
		},
		Samples: map[string]string{
			"B2": "Ctrl-1",
			"E1": "Ctrl-2",
		},
		Roles: map[string]string{
			"G8": "blank",
		},
		PinnedWells:   []string{"B2", "E2"},
		ExcludedWells: []string{"F5"},
	}

	im := ComputePlateShrinkImpact(p, 4, 6) // 96 -> 24 (A1-D6 kept)
	if !im.IsShrink || !im.RequiresConfirmation() {
		t.Fatalf("expected shrink confirmation required, got %+v", im)
	}
	if im.RangeSummary != "E1–H12" {
		t.Fatalf("expected RangeSummary E1–H12, got %q (affected=%v)", im.RangeSummary, im.AffectedWells)
	}
	if len(im.AffectedWells) != 5 {
		t.Fatalf("expected 5 affected wells (E1,E2,F5,G8,H12), got %v", im.AffectedWells)
	}
	if len(im.PinnedWells) != 1 || im.PinnedWells[0] != "E2" {
		t.Fatalf("expected OOB PinnedWells=[E2], got %v", im.PinnedWells)
	}
	if len(im.ExcludedWells) != 1 || im.ExcludedWells[0] != "F5" {
		t.Fatalf("expected OOB ExcludedWells=[F5], got %v", im.ExcludedWells)
	}
	if len(im.SampleWells) != 1 || im.SampleWells[0] != "E1" {
		t.Fatalf("expected OOB SampleWells=[E1], got %v", im.SampleWells)
	}
	if !strings.Contains(im.Summary, "E1–H12") || !strings.Contains(im.Summary, "共 5 孔") {
		t.Fatalf("unexpected Summary: %q", im.Summary)
	}
	if !strings.Contains(im.Summary, "分组") || !strings.Contains(im.Summary, "样本") || !strings.Contains(im.Summary, "锁定") || !strings.Contains(im.Summary, "异常标记") {
		t.Fatalf("expected categories in Summary, got %q", im.Summary)
	}

	// Expanding 96 -> 384 must not be treated as shrink and must affect 0 wells.
	expand := ComputePlateShrinkImpact(p, 16, 24)
	if expand.IsShrink || expand.RequiresConfirmation() {
		t.Fatalf("expected expand 96->384 to require no confirmation, got %+v", expand)
	}
}

func TestPlateShrinkImpactInDoc_DetectsDataTableReadings(t *testing.T) {
	src := "# Test Plate\n\n" +
		"```asterlab\n" +
		"kind: group_table\n" +
		"id: gt-1\n" +
		"schema: 1\n" +
		"title: 分组表\n" +
		"rows:\n" +
		"  - id: g1\n" +
		"    name: 对照组\n" +
		"    n: 1\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: plate\n" +
		"id: pl-1\n" +
		"schema: 1\n" +
		"title: 96 孔板\n" +
		"format: 96\n" +
		"rows: 8\n" +
		"columns: 12\n" +
		"groups:\n" +
		"  g1: [B2]\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: data_table\n" +
		"id: dt-1\n" +
		"schema: 1\n" +
		"title: OD450 读数\n" +
		"container_ref: pl-1\n" +
		"columns:\n" +
		"  - key: well\n" +
		"    label: 孔位\n" +
		"    type: text\n" +
		"  - key: od450\n" +
		"    label: OD450\n" +
		"    type: number\n" +
		"rows:\n" +
		"  - well: B2\n" +
		"    od450: 1.23\n" +
		"  - well: H12\n" +
		"    od450: 0.45\n" +
		"```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	pl, ok := doc.PlateByID("pl-1")
	if !ok || pl == nil {
		t.Fatal("plate pl-1 not found")
	}

	im := ComputePlateShrinkImpactInDoc(doc, pl, 4, 6)
	if !im.HasRecordedData {
		t.Fatalf("expected HasRecordedData=true, got %+v", im)
	}
	if !im.RequiresConfirmation() {
		t.Fatalf("expected confirmation required for OOB data_table reading H12, got %+v", im)
	}
	if len(im.DataWells) != 1 || im.DataWells[0] != "H12" {
		t.Fatalf("expected DataWells=[H12], got %v", im.DataWells)
	}
	if !strings.Contains(im.Summary, "读数") || !strings.Contains(im.Summary, "H12") {
		t.Fatalf("expected Summary mentioning 读数 and H12, got %q", im.Summary)
	}
}
