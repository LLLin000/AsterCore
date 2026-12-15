package asterdoc

import (
	"testing"
)

func buildTest17SampleAllocation() AllocationMatrixModel {
	m := AllocationMatrixModel{
		Title: "17 例样本双指标 IF 分配",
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
		m.Samples = append(m.Samples, AllocationSampleRow{
			SampleID: fmtSampleID(i),
			Group:    grp,
			Role:     "sample",
			Assignments: map[string]bool{
				"assay_col1": true,
				"assay_ocn":  true,
			},
		})
	}
	m.Controls = []AllocationControlRow{
		{ControlID: "Ctrl-COL1", Label: "Ctrl-COL1", ControlKind: "no_primary", AssayKey: "assay_col1", Role: "negative_control"},
		{ControlID: "Ctrl-OCN", Label: "Ctrl-OCN", ControlKind: "no_primary", AssayKey: "assay_ocn", Role: "negative_control"},
	}
	return m
}

func TestSlideRack34vs36AndOperationTargetRef(t *testing.T) {
	alloc := buildTest17SampleAllocation()
	rack := GenerateSlideRackFromAllocation(alloc, 2, "independent")
	counts := ComputeSlideRackCounts(rack)

	if counts.OriginalSampleCount != 17 {
		t.Fatalf("OriginalSampleCount = %d, want 17", counts.OriginalSampleCount)
	}
	if counts.SectionCount != 36 {
		t.Fatalf("SectionCount = %d, want 36", counts.SectionCount)
	}
	if counts.PhysicalSlideCount != 20 {
		// 17 COL1 (2/slide -> 9 slides) + 17 OCN (2/slide -> 9 slides) + 2 control slides = 20 slides
		t.Fatalf("PhysicalSlideCount = %d, want 20", counts.PhysicalSlideCount)
	}
	if counts.TotalPrimaryRegions != 34 {
		t.Fatalf("TotalPrimaryRegions = %d, want 34", counts.TotalPrimaryRegions)
	}
	if counts.TotalSecondaryRegions != 36 {
		t.Fatalf("TotalSecondaryRegions = %d, want 36", counts.TotalSecondaryRegions)
	}
	if counts.PrimaryRegionsByPanel["COL1"] != 17 || counts.SecondaryRegionsByPanel["COL1"] != 18 {
		t.Fatalf("COL1 counts mismatch: primary=%d secondary=%d", counts.PrimaryRegionsByPanel["COL1"], counts.SecondaryRegionsByPanel["COL1"])
	}

	plate := BuildPlateFromSlideRack("rack-if", "IF 染色架", rack)
	if err := validatePlate(*plate); err != nil {
		t.Fatalf("BuildPlateFromSlideRack failed validatePlate: %v", err)
	}
	if !IsSlideRackPlate(plate) {
		t.Fatal("expected IsSlideRackPlate=true")
	}
	parsed, ok := ParseSlideRackFromPlate(plate)
	if !ok || len(parsed.Regions) != 36 {
		t.Fatalf("ParseSlideRackFromPlate ok=%v len=%d", ok, len(parsed.Regions))
	}

	// Build PlateWellState slice including Layers and test OperationTargetRef resolution
	var wells []PlateWellState
	for _, r := range parsed.Regions {
		wells = append(wells, PlateWellState{
			Well:    r.SlotID,
			GroupID: r.GroupID,
			Role:    r.Role,
			Layers: map[string]string{
				"stain_panel": plate.Layers["stain_panel"][r.SlotID],
				"slide_id":    r.SlideID,
			},
		})
	}
	ctx := PlateOperationContext{
		Containers: map[string][]PlateWellState{"rack-if": wells},
		Operations: map[string]PlateOperationDef{
			"op-primary-all": {OperationID: "op-primary-all", ContainerID: "rack-if", DefaultScope: ScopeExcludeNegativeControls},
			"op-sec-all":     {OperationID: "op-sec-all", ContainerID: "rack-if", DefaultScope: ScopeAllActiveRegions},
		},
	}

	primAll, err := ResolveOperationTargetInContext(ctx, OperationTargetRef{OperationID: "op-primary-all"})
	if err != nil || len(primAll) != 34 {
		t.Fatalf("primary all = %d (err=%v), want 34", len(primAll), err)
	}
	secAll, err := ResolveOperationTargetInContext(ctx, OperationTargetRef{OperationID: "op-sec-all"})
	if err != nil || len(secAll) != 36 {
		t.Fatalf("secondary all = %d (err=%v), want 36", len(secAll), err)
	}
	primCOL1, err := ResolveOperationTargetInContext(ctx, OperationTargetRef{
		OperationID: "op-primary-all",
		LayerFilter: map[string]string{"stain_panel": "COL1"},
	})
	if err != nil || len(primCOL1) != 17 {
		t.Fatalf("primary COL1 = %d (err=%v), want 17", len(primCOL1), err)
	}
	secOCN, err := ResolveOperationTargetInContext(ctx, OperationTargetRef{
		OperationID: "op-sec-all",
		LayerFilter: map[string]string{"stain_panel": "OCN"},
	})
	if err != nil || len(secOCN) != 18 {
		t.Fatalf("secondary OCN = %d (err=%v), want 18", len(secOCN), err)
	}
}

func TestSlideRackSharedRegionAndHostConflict(t *testing.T) {
	m := SlideRackModel{
		Title: "同区双标冲突校验",
		Panels: []StainPanelSpec{
			{ID: "COL1", Label: "COL1", PrimaryHost: "Rabbit"},
			{ID: "RUNX2", Label: "RUNX2", PrimaryHost: "Rabbit"},
		},
		Regions: []StainingRegionSpec{
			{
				SlotID:     "1",
				SlideID:    "Slide-01",
				RackSlot:   "R1-01",
				RegionMode: "shared",
				SampleID:   "S01",
				SectionIDs: []string{"S01-sec1", "S01-sec2"},
				PanelIDs:   []string{"COL1", "RUNX2"},
				Role:       "sample",
			},
		},
	}
	counts := ComputeSlideRackCounts(m)
	if counts.OriginalSampleCount != 1 || counts.SectionCount != 2 || counts.PhysicalSlideCount != 1 || counts.StainingRegionCount != 1 {
		t.Fatalf("unexpected shared-region 6-level counts: %+v", counts)
	}
	diags := ValidateSlideRack(m)
	hasHost := false
	hasCtrl := false
	for _, d := range diags {
		if d.Code == "SCI-SLIDE-HOST-CONFLICT" {
			hasHost = true
		}
		if d.Code == "SCI-SLIDE-NO-CTRL" {
			hasCtrl = true
		}
	}
	if !hasHost || !hasCtrl {
		t.Fatalf("expected both SCI-SLIDE-HOST-CONFLICT and SCI-SLIDE-NO-CTRL, got %+v", diags)
	}
}
