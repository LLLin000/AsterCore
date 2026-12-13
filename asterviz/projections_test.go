package asterviz

import (
	"math"
	"testing"
)

func TestResolveSceneProjection_AndVisualBudget(t *testing.T) {
	dil := NewDilutionGalleryScene()
	alloc := NewAllocationGalleryScene()

	dDil := ResolveSceneProjection(dil, 960, "", UserProjectionPrefs{}, 1, 0, true)
	if dDil.Family != VisualRatioBar {
		t.Fatalf("expected VisualRatioBar for dilution scene, got %q", dDil.Family)
	}

	dAlloc := ResolveSceneProjection(alloc, 960, "", UserProjectionPrefs{}, 1, 0, true)
	if dAlloc.Family != VisualAlignedMatrix {
		t.Fatalf("expected VisualAlignedMatrix for allocation scene, got %q", dAlloc.Family)
	}

	// Manuscript step visual budget: primary Sample Allocation keeps Body/Operate,
	// while secondary Reagent Prep and Timing are demoted to Compact.
	reqs := []ProjectionRequest{
		{ObjectID: alloc.SceneID, Structure: StructAlignedMatrix, ViewportWidth: 960, RequestedDensity: DensityBody, IsPrimaryObjective: true},
		{ObjectID: dil.SceneID, Structure: StructSingleDilution, ViewportWidth: 960, RequestedDensity: DensityBody, IsPrimaryObjective: false},
		{ObjectID: "step-timing", Structure: StructTimeline, ViewportWidth: 960, RequestedDensity: DensityBody, IsPrimaryObjective: false},
	}
	decisions := ResolveVisualBudget(reqs, UserProjectionPrefs{})
	if len(decisions) != 3 {
		t.Fatalf("expected 3 budget decisions, got %d", len(decisions))
	}
	if decisions[0].Density != DensityBody || decisions[0].Family != VisualAlignedMatrix {
		t.Fatalf("expected primary allocation to keep Body/VisualAlignedMatrix, got %+v", decisions[0])
	}
	if decisions[1].Density != DensityCompact || decisions[1].Family != VisualRatioBar {
		t.Fatalf("expected secondary dilution to demote to Compact/VisualRatioBar, got %+v", decisions[1])
	}
	if decisions[2].Density != DensityCompact || decisions[2].Family != VisualTimeline {
		t.Fatalf("expected secondary timing to demote to Compact/VisualTimeline, got %+v", decisions[2])
	}
}

func TestBuildRatioProjection_DeterministicAndPatchState(t *testing.T) {
	sc := NewDilutionGalleryScene()
	if sc == nil {
		t.Fatal("NewDilutionGalleryScene returned nil")
	}

	r := BuildRatioProjection(sc)
	if r.RatioLabel != "1:200" || r.TargetVolText != "1.92 mL" {
		t.Fatalf("expected 1:200 and 1.92 mL, got %q and %q", r.RatioLabel, r.TargetVolText)
	}
	if r.StockVolText != "9.6 μL" || r.DiluentVolText != "1910.4 μL" {
		t.Fatalf("expected 9.6 μL and 1910.4 μL, got %q and %q", r.StockVolText, r.DiluentVolText)
	}
	if len(r.Segments) != 2 || math.Abs(r.Segments[0].Fraction-0.005) > 1e-6 || !r.Segments[0].IsTrace {
		t.Fatalf("expected trace segment 0.005 (0.50%%), got %+v", r.Segments)
	}

	if err := sc.PatchState("ratio_denom", "100"); err != nil {
		t.Fatalf("PatchState ratio_denom: %v", err)
	}
	r2 := BuildRatioProjection(sc)
	if r2.RatioLabel != "1:100" || r2.StockVolText != "19.2 μL" || r2.DiluentVolText != "1900.8 μL" {
		t.Fatalf("expected 1:100 -> 19.2 μL / 1900.8 μL, got %+v", r2)
	}

	if err := sc.PatchState("target_vol", 2.40); err != nil {
		t.Fatalf("PatchState target_vol: %v", err)
	}
	r3 := BuildRatioProjection(sc)
	if r3.TargetVolText != "2.40 mL" || r3.StockVolText != "24.0 μL" {
		t.Fatalf("expected 2.40 mL -> 24.0 μL, got %+v", r3)
	}
}

func TestBuildAllocationProjection_DeterministicAndControlInvariant(t *testing.T) {
	sc := NewAllocationGalleryScene()
	if sc == nil {
		t.Fatal("NewAllocationGalleryScene returned nil")
	}

	a := BuildAllocationProjection(sc)
	if len(a.Samples) != 6 || len(a.Markers) != 2 {
		t.Fatalf("expected 6 samples x 2 markers, got %d x %d", len(a.Samples), len(a.Markers))
	}
	if a.AssaySlides != 12 || a.ControlSlides != 2 || a.TotalSlides != 14 {
		t.Fatalf("expected Assay=12 Control=2 Total=14, got %d/%d/%d", a.AssaySlides, a.ControlSlides, a.TotalSlides)
	}
	if len(a.ControlLabels) != 2 || a.ControlLabels[0] != "Ctrl M1" || a.ControlLabels[1] != "Ctrl M2" {
		t.Fatalf("expected Ctrl M1 / Ctrl M2, got %v", a.ControlLabels)
	}

	// Selecting a sample (UI ephemeral state) must NOT change scientific slide counts.
	if err := sc.PatchState("selected_sample", "S02"); err != nil {
		t.Fatalf("PatchState selected_sample: %v", err)
	}
	aSel := BuildAllocationProjection(sc)
	if aSel.SelectedSample != "S02" || aSel.TotalSlides != 14 {
		t.Fatalf("expected S02 selected with unchanged 14 slides, got %+v", aSel)
	}

	// Toggling control per marker off -> 12 assay + 0 control = 12 slides.
	if err := sc.PatchState("include_control", false); err != nil {
		t.Fatalf("PatchState include_control: %v", err)
	}
	aNoCtrl := BuildAllocationProjection(sc)
	if aNoCtrl.AssaySlides != 12 || aNoCtrl.ControlSlides != 0 || aNoCtrl.TotalSlides != 12 {
		t.Fatalf("expected 12/0/12 without controls, got %d/%d/%d", aNoCtrl.AssaySlides, aNoCtrl.ControlSlides, aNoCtrl.TotalSlides)
	}
}
