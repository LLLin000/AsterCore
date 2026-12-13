package asterviz

import "testing"

func TestResolveProjectionVolumeStability14To16ML(t *testing.T) {
	baseReq := ProjectionRequest{
		ObjectID:      "calc_pbs_1",
		ModuleKind:    "calculator",
		Structure:     StructSingleDilution,
		ViewportWidth: 1280,
		VolumeML:      14.0,
		Operation:     OpMix,
	}
	d14 := ResolveProjection(baseReq, UserProjectionPrefs{})

	req16 := baseReq
	req16.VolumeML = 16.0
	d16 := ResolveProjection(req16, UserProjectionPrefs{})

	if d14.Family != VisualRatioBar || d16.Family != VisualRatioBar {
		t.Fatalf("expected VisualRatioBar for both 14 mL and 16 mL, got %q and %q", d14.Family, d16.Family)
	}
	if d14.Family != d16.Family || d14.Density != d16.Density {
		t.Fatalf("expected identical VisualFamily & Density across 14 mL -> 16 mL")
	}
	if len(d14.ContainerCandidates) == 0 || len(d16.ContainerCandidates) == 0 {
		t.Fatalf("expected ContainerAdvisor candidates for 14 mL and 16 mL")
	}
	if d14.ContainerCandidates[0].FillFraction == d16.ContainerCandidates[0].FillFraction {
		t.Fatalf("expected ContainerAdvisor candidate fill fraction to update from 14 mL to 16 mL")
	}
}

func TestResolveProjectionUserPreferencesOverrideDefaults(t *testing.T) {
	req := ProjectionRequest{
		ObjectID:      "calc_1",
		ModuleKind:    "calculator",
		Structure:     StructSingleDilution,
		ViewportWidth: 1280,
	}
	prefs := UserProjectionPrefs{
		PinnedFamily:  map[string]VisualFamily{"calc_1": VisualFormulaTable},
		PinnedDensity: map[string]DensityLevel{"calc_1": DensityCompact},
	}
	d := ResolveProjection(req, prefs)
	if !d.OverriddenByUser {
		t.Fatalf("expected OverriddenByUser=true")
	}
	if d.Family != VisualFormulaTable {
		t.Fatalf("expected user pinned VisualFormulaTable, got %q", d.Family)
	}
	if d.Density != DensityCompact {
		t.Fatalf("expected user pinned DensityCompact, got %q", d.Density)
	}

	// Global DefaultFamily/DefaultDensity applies when object is not pinned.
	reqOther := req
	reqOther.ObjectID = "calc_2"
	globalPrefs := UserProjectionPrefs{
		DefaultFamily:  VisualInlineReadout,
		DefaultDensity: DensityBody,
	}
	d2 := ResolveProjection(reqOther, globalPrefs)
	if !d2.OverriddenByUser || d2.Family != VisualInlineReadout || d2.Density != DensityBody {
		t.Fatalf("expected global user prefs to override defaults, got %+v", d2)
	}
}

func TestResolveProjectionViewportAndStructureMatrix(t *testing.T) {
	cases := []struct {
		name       string
		req        ProjectionRequest
		wantDens   DensityLevel
		wantFamily VisualFamily
	}{
		{
			name:       "micro_viewport_forces_inline",
			req:        ProjectionRequest{Structure: StructMultiComponent, ViewportWidth: 320},
			wantDens:   DensityMicro,
			wantFamily: VisualInlineReadout,
		},
		{
			name:       "mobile_compact_multi_component",
			req:        ProjectionRequest{Structure: StructMultiComponent, ViewportWidth: 402},
			wantDens:   DensityCompact,
			wantFamily: VisualMultiComponent,
		},
		{
			name:       "tablet_body_serial_dilution",
			req:        ProjectionRequest{Structure: StructSerialDilution, ViewportWidth: 800},
			wantDens:   DensityBody,
			wantFamily: VisualDilutionLadder,
		},
		{
			name:       "desktop_operate_plate_matrix",
			req:        ProjectionRequest{ModuleKind: "plate", ViewportWidth: 1360},
			wantDens:   DensityOperate,
			wantFamily: VisualAlignedMatrix,
		},
		{
			name:       "desktop_standard_curve",
			req:        ProjectionRequest{HasCurveData: true, ViewportWidth: 1360},
			wantDens:   DensityOperate,
			wantFamily: VisualStandardCurve,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := ResolveProjection(tc.req, UserProjectionPrefs{})
			if d.Density != tc.wantDens || d.Family != tc.wantFamily {
				t.Fatalf("got (%q, %q), want (%q, %q)", d.Density, d.Family, tc.wantDens, tc.wantFamily)
			}
		})
	}
}

func TestResolveVisualBudgetFiveCalculatorsAndUserPin(t *testing.T) {
	reqs := make([]ProjectionRequest, 5)
	for i := range reqs {
		reqs[i] = ProjectionRequest{
			ObjectID:         "calc_" + string(rune('1'+i)),
			ModuleKind:       "calculator",
			Structure:        StructSingleDilution,
			ViewportWidth:    1280,
			RequestedDensity: DensityBody,
		}
	}

	decisions := ResolveVisualBudget(reqs, UserProjectionPrefs{})
	if len(decisions) != 5 {
		t.Fatalf("expected 5 decisions, got %d", len(decisions))
	}
	if decisions[0].Density != DensityBody {
		t.Fatalf("expected primary slot 0 to remain DensityBody, got %q", decisions[0].Density)
	}
	if decisions[1].Density != DensityCompact {
		t.Fatalf("expected secondary slot 1 to demote to DensityCompact, got %q", decisions[1].Density)
	}
	for i := 2; i < 5; i++ {
		if decisions[i].Density != DensityMicro {
			t.Fatalf("expected crowded slot %d to demote to DensityMicro, got %q", i, decisions[i].Density)
		}
		if decisions[i].Family != VisualInlineReadout {
			t.Fatalf("expected micro slot %d to use VisualInlineReadout, got %q", i, decisions[i].Family)
		}
	}

	// Explicit IsPrimaryObjective on slot 2 shifts full body budget to slot 2 only.
	reqs[2].IsPrimaryObjective = true
	decisionsPrimary2 := ResolveVisualBudget(reqs, UserProjectionPrefs{})
	bodyCount := 0
	for i, d := range decisionsPrimary2 {
		if d.Density == DensityBody {
			bodyCount++
			if i != 2 {
				t.Fatalf("expected only slot 2 to receive DensityBody, but slot %d also got %q", i, d.Density)
			}
		}
	}
	if bodyCount != 1 {
		t.Fatalf("expected exactly 1 DensityBody slot, got %d", bodyCount)
	}

	// User explicitly pinned density on calc_4 overrides budget demotion.
	prefs := UserProjectionPrefs{
		PinnedDensity: map[string]DensityLevel{
			"calc_4": DensityBody,
		},
	}
	decisionsPinned := ResolveVisualBudget(reqs, prefs)
	if decisionsPinned[3].Density != DensityBody {
		t.Fatalf("expected user-pinned calc_4 to keep DensityBody, got %q", decisionsPinned[3].Density)
	}
	if decisionsPinned[4].Density != DensityMicro {
		t.Fatalf("expected unpinned calc_5 to still demote to DensityMicro, got %q", decisionsPinned[4].Density)
	}
}

func TestResolveProjectionDirectStepRankDemotion(t *testing.T) {
	secondary := ProjectionRequest{
		ObjectID:         "calc_sec",
		ModuleKind:       "calculator",
		Structure:        StructMultiComponent,
		ViewportWidth:    1280,
		RequestedDensity: DensityBody,
		BudgetSlotCount:  3,
		StepModuleRank:   1,
	}
	d := ResolveProjection(secondary, UserProjectionPrefs{})
	if d.Density != DensityCompact {
		t.Fatalf("expected direct ResolveProjection demotion to DensityCompact, got %q", d.Density)
	}

	// Primary objective flag exempts even if StepModuleRank > 0.
	secondary.IsPrimaryObjective = true
	dPrim := ResolveProjection(secondary, UserProjectionPrefs{})
	if dPrim.Density != DensityBody {
		t.Fatalf("expected IsPrimaryObjective=true to preserve DensityBody, got %q", dPrim.Density)
	}
}
