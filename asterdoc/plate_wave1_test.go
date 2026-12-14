package asterdoc

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/scimath"
)

func TestW1Golden_DeterministicSuite(t *testing.T) {
	const bioN, techReplicates = 3, 2
	groups := make([]PlateLayoutGroupSpec, 4)
	units, seededWellCount := 0, 0
	for i := range groups {
		groups[i] = PlateLayoutGroupSpec{ID: fmt.Sprintf("group-%d", i+1), Role: "treatment", Replicates: bioN * techReplicates}
		units += bioN
		seededWellCount += groups[i].Replicates
	}
	if units != 12 {
		t.Fatalf("assertion 1: independent units = %d, want 12", units)
	}

	pins := []PlateWellState{
		{Well: "B2", GroupID: "blank", Role: "blank", Pinned: true},
		{Well: "B3", GroupID: "blank", Role: "blank", Pinned: true},
		{Well: "B4", GroupID: "blank", Role: "blank", Pinned: true},
	}
	layout, _ := ComputeProtectedPlateLayout(ProtectedPlateSpec{Format: 96, Groups: groups, Direction: LayoutRowMajor, EdgeBlank: true, PinnedWells: pins})
	if seededWellCount != 24 || layout.SampleWells != 24 {
		t.Fatalf("assertion 2: seeded wells = %d (layout %d), want 24", seededWellCount, layout.SampleWells)
	}
	if layout.BlankWells != 3 {
		t.Fatalf("assertion 3: blank wells = %d, want 3", layout.BlankWells)
	}
	totalOccupied := layout.SampleWells + layout.BlankWells
	if totalOccupied != 27 {
		t.Fatalf("assertion 4: occupied wells = %d, want 27", totalOccupied)
	}
	for _, w := range layout.Groups["blank"] {
		if w != "B2" && w != "B3" && w != "B4" {
			t.Fatalf("blank group includes unexpected well %s", w)
		}
	}

	// Assertions 5-8: design values are usable before a count; Run fills stock/media.
	design := scimath.ComputeCellSeeding(scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, TargetWellCount: seededWellCount, OveragePct: 10})
	if design.Readiness != scimath.OpReadinessDraftWaitingCount || design.TotalCellsNeeded != 132000 || design.TotalSuspensionUL != 2640 || design.StockSuspensionUL != nil || design.MediaVolumeUL != nil {
		t.Fatalf("assertions 5-6: unexpected Design result: %+v", design)
	}
	if design.Readiness == scimath.OpReadinessInvalidInput {
		t.Fatalf("Design without a count must remain valid to start Run: %+v", design)
	}
	for _, tc := range []struct {
		counts   []int
		dilution float64
	}{
		{[]int{100, 100, 100, 100}, 1},
		{[]int{50, 50, 50, 50}, 2},
	} {
		count := scimath.CountCells(scimath.CellCountInput{SquareCounts: tc.counts, DilutionFactor: tc.dilution})
		if !count.HasCount || math.Abs(count.ViableCellsPerML-1e6) > 1e-9 {
			t.Fatalf("both hemocytometer paths must yield 1e6 cells/mL: %+v", count)
		}
		stock := count.ViableCellsPerML
		run := scimath.ComputeCellSeeding(scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, TargetWellCount: seededWellCount, OveragePct: 10, ActualStockCellsPerML: &stock})
		if run.Readiness != scimath.OpReadinessReady || run.StockSuspensionUL == nil || run.MediaVolumeUL == nil || math.Abs(*run.StockSuspensionUL-132) > 1e-9 || math.Abs(*run.MediaVolumeUL-2508) > 1e-9 {
			t.Fatalf("assertions 7-8: unexpected Run result: %+v", run)
		}
	}

	states := make([]PlateWellState, 0, totalOccupied)
	for gid, ws := range layout.Groups {
		role := "treatment"
		if gid == "blank" {
			role = "blank"
		}
		for _, w := range ws {
			states = append(states, PlateWellState{Well: w, GroupID: gid, Role: role})
		}
	}
	detectionWells, err := ResolveOperationTargetWells(states, OperationTargetRef{ContainerID: "plate-01", OperationID: "detection-01", Scope: ScopeAllOccupiedWells})
	if err != nil || len(detectionWells) != 27 {
		t.Fatalf("all_occupied_wells must resolve 27 wells, got %d, err=%v", len(detectionWells), err)
	}
	dilution := scimath.ComputeRatioDilution(scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: len(detectionWells), OveragePct: 10})
	if !dilution.Valid || math.Abs(dilution.TotalVolumeUL-2970) > 1e-9 || math.Abs(dilution.StockVolumeUL-297) > 1e-9 || math.Abs(dilution.DiluentVolumeUL-2673) > 1e-9 {
		t.Fatalf("assertions 9-11: unexpected detection result: %+v", dilution)
	}

	// Manual layout protection: expanding beyond usable capacity reports the unmet wells.
	expanded := make([]PlateLayoutGroupSpec, 1)
	expanded[0] = PlateLayoutGroupSpec{ID: "expanded", Role: "treatment", Replicates: 58}
	_, preview := ComputeProtectedPlateLayout(ProtectedPlateSpec{Format: 96, Groups: expanded, Direction: LayoutRowMajor, EdgeBlank: true, PinnedWells: pins})
	if !preview.HasConflict || preview.UnplacedByGroup["expanded"] != 1 || len(preview.PreservedPinned) != 3 {
		t.Fatalf("expected capacity conflict with all pins preserved: %+v", preview)
	}
	for i, want := range []string{"B2", "B3", "B4"} {
		if preview.PreservedPinned[i].Well != want || !preview.PreservedPinned[i].Pinned {
			t.Fatalf("pinned coordinate changed: %+v", preview.PreservedPinned)
		}
	}
}

func TestProtectedPlateLayout_NoDoubleAllocationForPinnedGroupWells(t *testing.T) {
	// Scenario: Ctrl plans 6 wells (bio_n=2 * tech=3), DrugA plans 6, DrugB plans 6 (18 total).
	// User already pinned 2 Ctrl wells (B2, B3) and 3 Blank wells (H10..H12).
	// Protected Auto-Fill MUST assign only 4 more Ctrl wells (total Ctrl = 6, NOT 8).
	pins := []PlateWellState{
		{Well: "B2", GroupID: "ctrl", Role: "control", Pinned: true},
		{Well: "B3", GroupID: "ctrl", Role: "control", Pinned: true},
		{Well: "H10", GroupID: "blank", Role: "blank", Pinned: true},
		{Well: "H11", GroupID: "blank", Role: "blank", Pinned: true},
		{Well: "H12", GroupID: "blank", Role: "blank", Pinned: true},
	}
	prev := []PlateWellState{
		{Well: "B2", GroupID: "ctrl", Role: "control", Pinned: true},
		{Well: "B3", GroupID: "ctrl", Role: "control", Pinned: true},
		{Well: "C2", GroupID: "old_grp", Role: "treatment", Pinned: false},
		{Well: "D2", GroupID: "drug_a", Role: "treatment", Pinned: false},
		{Well: "H10", GroupID: "blank", Role: "blank", Pinned: true},
		{Well: "H11", GroupID: "blank", Role: "blank", Pinned: true},
		{Well: "H12", GroupID: "blank", Role: "blank", Pinned: true},
	}
	groups := []PlateLayoutGroupSpec{
		{ID: "ctrl", Role: "control", Replicates: 6},
		{ID: "drug_a", Role: "treatment", Replicates: 6},
		{ID: "drug_b", Role: "treatment", Replicates: 6},
	}
	res, diff := ComputeProtectedPlateLayout(ProtectedPlateSpec{
		Format:        96,
		Groups:        groups,
		Direction:     LayoutRowMajor,
		EdgeBlank:     true,
		PinnedWells:   pins,
		PreviousWells: prev,
	})
	if diff.HasConflict {
		t.Fatalf("unexpected conflict: %+v", diff)
	}
	if got := len(res.Groups["ctrl"]); got != 6 {
		t.Fatalf("ctrl total wells = %d (%v), want 6 (2 pinned + 4 auto)", got, res.Groups["ctrl"])
	}
	if got := len(diff.AutoAssigned["ctrl"]); got != 4 {
		t.Fatalf("ctrl auto-assigned = %d, want 4", got)
	}
	if res.SampleWells != 18 || res.BlankWells != 3 {
		t.Fatalf("sample=%d blank=%d, want 18 sample and 3 blank", res.SampleWells, res.BlankWells)
	}
	if len(diff.Added) == 0 || len(diff.Moved) == 0 || len(diff.Preserved) != 5 {
		t.Fatalf("expected non-empty Added/Moved and 5 Preserved in diff, got added=%d removed=%d moved=%d preserved=%d",
			len(diff.Added), len(diff.Removed), len(diff.Moved), len(diff.Preserved))
	}

	// Over-pinned group: 4 pinned wells for a group needing 3 -> auto-assign 0 and report conflict.
	overPins := []PlateWellState{
		{Well: "B2", GroupID: "ctrl", Role: "control", Pinned: true},
		{Well: "B3", GroupID: "ctrl", Role: "control", Pinned: true},
		{Well: "B4", GroupID: "ctrl", Role: "control", Pinned: true},
		{Well: "B5", GroupID: "ctrl", Role: "control", Pinned: true},
	}
	_, overDiff := ComputeProtectedPlateLayout(ProtectedPlateSpec{
		Format:      96,
		Groups:      []PlateLayoutGroupSpec{{ID: "ctrl", Role: "control", Replicates: 3}},
		PinnedWells: overPins,
	})
	if !overDiff.HasConflict || overDiff.OverPinnedByGroup["ctrl"] != 1 || len(overDiff.AutoAssigned["ctrl"]) != 0 {
		t.Fatalf("expected OverPinnedByGroup=1 and 0 auto-assigned, got %+v", overDiff)
	}
}

func TestResolveOperationTargetInContext_AndParametricMatrix(t *testing.T) {
	ctx := PlateOperationContext{
		Containers: map[string][]PlateWellState{
			"plate-main": {
				{Well: "B2", GroupID: "ctrl", Role: "control"},
				{Well: "B3", GroupID: "ctrl", Role: "control"},
				{Well: "B4", GroupID: "drug1", Role: "treatment"},
				{Well: "B5", GroupID: "drug1", Role: "treatment"},
				{Well: "H11", GroupID: "blank", Role: "blank"},
			},
		},
		Operations: map[string]PlateOperationDef{
			"seed-op": {
				OperationID:   "seed-op",
				ContainerID:   "plate-main",
				DefaultScope:  ScopeCellSeededWells,
				SeededWells:   []string{"B2", "B3", "B4"},
				ExcludedWells: []string{"B3"},
			},
		},
	}
	// Unknown container / operation rejected
	if _, err := ResolveOperationTargetInContext(ctx, OperationTargetRef{ContainerID: "missing", Scope: ScopeCellSeededWells}); err == nil {
		t.Fatalf("expected error for unknown container")
	}
	if _, err := ResolveOperationTargetInContext(ctx, OperationTargetRef{ContainerID: "plate-main", OperationID: "missing-op", Scope: ScopeCellSeededWells}); err == nil {
		t.Fatalf("expected error for unknown operation")
	}
	emptyOpsCtx := PlateOperationContext{Containers: ctx.Containers}
	if _, err := ResolveOperationTargetInContext(emptyOpsCtx, OperationTargetRef{ContainerID: "plate-main", OperationID: "seed-op", Scope: ScopeCellSeededWells}); err == nil {
		t.Fatalf("expected error when OperationID is set on empty Operations registry")
	}
	// Valid operation resolves explicit SeededWells minus ExcludedWells -> B2, B4 (not B5!)
	got, err := ResolveOperationTargetInContext(ctx, OperationTargetRef{ContainerID: "plate-main", OperationID: "seed-op"})
	if err != nil || len(got) != 2 || got[0] != "B2" || got[1] != "B4" {
		t.Fatalf("expected [B2 B4], got %v, err=%v", got, err)
	}
	// Parametric layout sweep across 2..5 groups, bio_n 1..3, tech 1..3
	for numGroups := 2; numGroups <= 5; numGroups++ {
		for bioN := 1; bioN <= 3; bioN++ {
			for tech := 1; tech <= 3; tech++ {
				var gSpecs []PlateLayoutGroupSpec
				for i := 0; i < numGroups; i++ {
					role := "treatment"
					if i == 0 {
						role = "control"
					}
					gSpecs = append(gSpecs, PlateLayoutGroupSpec{ID: fmt.Sprintf("g%d", i+1), Role: role, Replicates: bioN * tech})
				}
				layout, diff := ComputeProtectedPlateLayout(ProtectedPlateSpec{Format: 96, Groups: gSpecs, EdgeBlank: true})
				want := numGroups * bioN * tech
				if diff.HasConflict || layout.SampleWells != want {
					t.Fatalf("sweep (%d,%d,%d) sample=%d want=%d conflict=%v", numGroups, bioN, tech, layout.SampleWells, want, diff.HasConflict)
				}
			}
		}
	}
}

func TestDiagnosePlateSampleUnitIdentityAndCrossPlateLinkage(t *testing.T) {
	// Reproduce exact w1_step3_design.asterml broken sample-identity mapping:
	// Control is declared 2x3, yet Plate 1 saved g-1 (2 wells), g-1-1 (3 wells), g-1-2 (1 well),
	// and Plate 2 Drug A (2x3) saved raw Group ID g-2 across 6 wells.
	brokenSrc := `---
title: Broken Sample Identity Reproduction
---

` + "```asterlab" + `
kind: group_table
id: blk-grp
schema: 1
rows:
  - id: g-1
    name: Control
    role: control
    independent_n: 2
    technical_repeats: 3
  - id: g-2
    name: Drug A
    role: treatment
    independent_n: 2
    technical_repeats: 3
` + "```" + `

` + "```asterlab" + `
kind: plate
id: blk-plate
schema: 1
format: 96
groups:
  g-1: [B2, B3, B4, B5, B6, B7]
samples:
  B2: g-1
  B3: g-1
  B4: g-1-1
  B5: g-1-1
  B6: g-1-1
  B7: g-1-2
replicates:
  B2: 1
  B3: 2
  B4: 1
  B5: 2
  B6: 3
  B7: 1
pinned_wells: [B2, B3]
` + "```" + `

` + "```asterlab" + `
kind: plate
id: blk-plate-2
schema: 1
format: 96
groups:
  g-2: [B2, B3, B4, B5, B6, B7]
samples:
  B2: g-2
  B3: g-2
  B4: g-2
  B5: g-2
  B6: g-2
  B7: g-2
replicates:
  B2: 1
  B3: 2
  B4: 3
  B5: 4
  B6: 5
  B7: 6
` + "```" + `
`
	brokenDoc, err := Parse(brokenSrc)
	if err != nil {
		t.Fatal(err)
	}
	diags := DiagnoseDocument(brokenDoc, nil)
	hasCode := func(code string) bool {
		for _, d := range diags {
			if d.Code == code {
				return true
			}
		}
		return false
	}
	for _, want := range []string{"SCI-UNIT-01", "SCI-UNIT-02", "SCI-UNIT-03"} {
		if !hasCode(want) {
			t.Fatalf("expected diagnostic %s for broken w1_step3 sample identity, got %+v", want, diags)
		}
	}

	// Clean multi-plate design with shared biological units and explicit sample_linkage produces 0 SCI-UNIT-* diagnostics.
	cleanSrc := `---
title: Clean Two-Plate Repeated Measurement
---

` + "```asterlab" + `
kind: group_table
id: blk-grp
schema: 1
rows:
  - id: g-1
    name: Control
    role: control
    independent_n: 2
    technical_repeats: 3
  - id: g-2
    name: Drug A
    role: treatment
    independent_n: 2
    technical_repeats: 3
` + "```" + `

` + "```asterlab" + `
kind: plate
id: blk-plate
schema: 1
format: 96
sample_linkage: shared_units
groups:
  g-1: [B2, B3, B4, B5, B6, B7]
  g-2: [B8, B9, B10, B11, C2, C3]
samples:
  B2: g-1-1
  B3: g-1-1
  B4: g-1-1
  B5: g-1-2
  B6: g-1-2
  B7: g-1-2
  B8: g-2-1
  B9: g-2-1
  B10: g-2-1
  B11: g-2-2
  C2: g-2-2
  C3: g-2-2
replicates:
  B2: 1
  B3: 2
  B4: 3
  B5: 1
  B6: 2
  B7: 3
  B8: 1
  B9: 2
  B10: 3
  B11: 1
  C2: 2
  C3: 3
pinned_wells: [B2, B3]
` + "```" + `

` + "```asterlab" + `
kind: plate
id: blk-plate-2
schema: 1
format: 96
sample_linkage: shared_units
groups:
  g-2: [B2, B3, B4, B5, B6, B7]
samples:
  B2: g-2-1
  B3: g-2-1
  B4: g-2-1
  B5: g-2-2
  B6: g-2-2
  B7: g-2-2
replicates:
  B2: 1
  B3: 2
  B4: 3
  B5: 1
  B6: 2
  B7: 3
` + "```" + `
`
	cleanDoc, err := Parse(cleanSrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range DiagnoseDocument(cleanDoc, nil) {
		if strings.HasPrefix(d.Code, "SCI-UNIT-") {
			t.Fatalf("unexpected sample-unit diagnostic on clean 2-plate design: %+v", d)
		}
	}
}
