package asterviz

import (
	"math"
	"testing"
)

func TestResolveSceneProjection_ExtendedFamiliesBCEG(t *testing.T) {
	cases := []struct {
		name   string
		sc     *InteractiveScene
		family VisualFamily
	}{
		{"multi_component", NewMultiComponentGalleryScene(), VisualMultiComponent},
		{"serial_ladder", NewDilutionLadderGalleryScene(), VisualDilutionLadder},
		{"plate_space", NewPlateGalleryScene(), VisualPlateSpace},
		{"standard_curve", NewStandardCurveGalleryScene(), VisualStandardCurve},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dec := ResolveSceneProjection(tc.sc, 960, "", UserProjectionPrefs{}, 1, 0, true)
			if dec.Family != tc.family {
				t.Fatalf("expected %q, got %q", tc.family, dec.Family)
			}
		})
	}
}

func TestBuildMultiComponentProjection_DeterministicAndPatchState(t *testing.T) {
	sc := NewMultiComponentGalleryScene()
	d := BuildMultiComponentProjection(sc)
	if len(d.Items) != 4 || d.TotalVolText != "5.00 mL" {
		t.Fatalf("expected 4 items and 5.00 mL, got %d and %q", len(d.Items), d.TotalVolText)
	}
	if !d.Items[2].IsTrace || d.Items[2].PctText != "0.50%" {
		t.Fatalf("expected trace Triton X-100 0.50%%, got %+v", d.Items[2])
	}
	if err := sc.PatchState("multi_total_vol", 10.0); err != nil {
		t.Fatalf("PatchState multi_total_vol: %v", err)
	}
	d2 := BuildMultiComponentProjection(sc)
	if d2.TotalVolText != "10.00 mL" || d2.Items[0].VolumeText != "1.00 mL" {
		t.Fatalf("expected 10.00 mL and 1.00 mL 10x PBS, got %+v", d2)
	}
}

func TestBuildDilutionLadderProjection_DeterministicAndPatchState(t *testing.T) {
	sc := NewDilutionLadderGalleryScene()
	d := BuildDilutionLadderProjection(sc)
	if len(d.Steps) != 6 || d.Steps[0].ConcText != "100.0 μM" || d.Steps[5].ConcText != "3.12 μM" {
		t.Fatalf("unexpected 2x 6-step ladder: %+v", d.Steps)
	}
	if err := sc.PatchState("fold_factor", "10"); err != nil {
		t.Fatalf("PatchState fold_factor: %v", err)
	}
	d2 := BuildDilutionLadderProjection(sc)
	if d2.FoldFactor != 10 || d2.Steps[1].ConcText != "10.0 μM" {
		t.Fatalf("expected 10x ladder step 2 = 10.0 μM, got %+v", d2.Steps[1])
	}
}

func TestBuildPlateProjection_SelectionDoesNotMutateCounts(t *testing.T) {
	sc := NewPlateGalleryScene()
	d := BuildPlateProjection(sc)
	if d.OccupiedWells != 16 || d.TotalWells != 96 || d.Replicates != 4 {
		t.Fatalf("expected 16/96 wells with 4 reps, got %d/%d (%d reps)", d.OccupiedWells, d.TotalWells, d.Replicates)
	}
	if err := sc.PatchState("selected_well", "B2"); err != nil {
		t.Fatalf("PatchState selected_well: %v", err)
	}
	dSel := BuildPlateProjection(sc)
	if dSel.SelectedWell != "B2" || dSel.OccupiedWells != 16 {
		t.Fatalf("expected B2 selected without mutating 16 wells, got %+v", dSel.SelectedSummary)
	}
	if err := sc.PatchState("plate_replicates", 6); err != nil {
		t.Fatalf("PatchState plate_replicates: %v", err)
	}
	d2 := BuildPlateProjection(sc)
	if d2.OccupiedWells != 24 {
		t.Fatalf("expected 24 occupied wells for 6 reps, got %d", d2.OccupiedWells)
	}
}

func TestBuildStandardCurveProjection_OLSandPatchState(t *testing.T) {
	sc := NewStandardCurveGalleryScene()
	d := BuildStandardCurveProjection(sc)
	if d.R2 < 0.999 {
		t.Fatalf("expected R2 >= 0.999, got %.6f", d.R2)
	}
	if math.Abs(d.UnknownConc-439.0) > 15.0 {
		t.Fatalf("expected unknown conc near ~439 ug/mL for OD 0.48, got %.2f", d.UnknownConc)
	}
	if err := sc.PatchState("unknown_od", 0.785); err != nil {
		t.Fatalf("PatchState unknown_od: %v", err)
	}
	d2 := BuildStandardCurveProjection(sc)
	if math.Abs(d2.UnknownConc-750.0) > 10.0 {
		t.Fatalf("expected unknown conc near 750 ug/mL for OD 0.785, got %.2f", d2.UnknownConc)
	}
}
