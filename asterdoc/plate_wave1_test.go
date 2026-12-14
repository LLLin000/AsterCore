package asterdoc

import (
	"fmt"
	"math"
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
