package asterviz

import (
	"strings"
	"testing"
)

func TestAdviseContainersWorkingHeadroomExcludesFullNominal(t *testing.T) {
	// 1.5 mL liquid must NEVER pick a nominal 1.5 mL tube (100% fill violates 70-80% headroom).
	cands := AdviseContainers(ContainerRequest{
		VolumeML:  1.5,
		Operation: OpCentrifuge,
	})
	if len(cands) == 0 {
		t.Fatalf("expected non-empty candidates for 1.5 mL centrifuge")
	}
	for _, c := range cands {
		if c.PartID == "ep_1_5ml" {
			t.Fatalf("1.5 mL liquid must never pick nominal 1.5 mL tube ep_1_5ml, got %+v", c)
		}
		if c.FillFraction > 0.80 {
			t.Fatalf("candidate %s fill %.2f exceeds 80%% headroom cap", c.PartID, c.FillFraction)
		}
		if c.Disclaimer != ContainerAdvisorDisclaimer {
			t.Fatalf("expected mandatory disclaimer %q, got %q", ContainerAdvisorDisclaimer, c.Disclaimer)
		}
	}
	if cands[0].NominalML < 2.0 {
		t.Fatalf("expected top candidate nominal >= 2.0 mL, got %+v", cands[0])
	}
}

func TestAdviseContainersOperationFiltering(t *testing.T) {
	volCands := AdviseContainers(ContainerRequest{
		VolumeML:  500,
		Operation: OpVolumetric,
	})
	if len(volCands) == 0 {
		t.Fatalf("expected volumetric candidates for 500 mL")
	}
	if volCands[0].PartID != "volumetric_flask_500ml" {
		t.Fatalf("expected volumetric_flask_500ml first for volumetric 500 mL, got %+v", volCands[0])
	}

	cultCands := AdviseContainers(ContainerRequest{
		VolumeML:  150,
		Operation: OpCulture,
	})
	if len(cultCands) == 0 || cultCands[0].PartID != "erlenmeyer_250ml" {
		t.Fatalf("expected erlenmeyer_250ml for 150 mL culture, got %+v", cultCands)
	}
}

func TestAdviseContainersInventoryFilter(t *testing.T) {
	// Tier 3: inventory filter prioritizes in-stock parts, and RequireInStock filters strictly.
	cands := AdviseContainers(ContainerRequest{
		VolumeML:         10,
		Operation:        OpMix,
		AvailablePartIDs: []string{"falcon_50ml"},
	})
	if len(cands) == 0 {
		t.Fatalf("expected candidates with inventory hint")
	}
	if cands[0].PartID != "falcon_50ml" || !cands[0].InStock {
		t.Fatalf("expected in-stock falcon_50ml ranked first, got %+v", cands[0])
	}

	strict := AdviseContainers(ContainerRequest{
		VolumeML:         10,
		Operation:        OpMix,
		AvailablePartIDs: []string{"falcon_50ml"},
		RequireInStock:   true,
	})
	if len(strict) != 1 || strict[0].PartID != "falcon_50ml" {
		t.Fatalf("expected only in-stock falcon_50ml when RequireInStock=true, got %+v", strict)
	}
}

func TestAdviseContainers14vs16MLUpdatesCandidates(t *testing.T) {
	c14 := AdviseContainers(ContainerRequest{VolumeML: 14, Operation: OpMix})
	c16 := AdviseContainers(ContainerRequest{VolumeML: 16, Operation: OpMix})
	if len(c14) == 0 || len(c16) == 0 {
		t.Fatalf("expected candidates for 14 mL and 16 mL")
	}
	// 14 mL > 15*0.78 (11.7 mL), so 15 mL falcon is excluded for both, or if 10 mL vs 12 mL:
	// Verify FillFraction updates deterministically between 14 mL and 16 mL.
	if c14[0].FillFraction == c16[0].FillFraction {
		t.Fatalf("expected fill fraction to update from 14 mL to 16 mL")
	}
}

func TestAdviseRecommendationsStructuredMetadata(t *testing.T) {
	recs := AdviseRecommendations(ContainerRequest{
		VolumeML:         10,
		Operation:        OpMix,
		AvailablePartIDs: []string{"falcon_50ml"},
	})
	if len(recs) < 2 {
		t.Fatalf("expected at least 2 recommendations, got %d", len(recs))
	}
	top := recs[0]
	if top.State != ContainerSuggested || top.Confirmed {
		t.Fatalf("expected suggested unconfirmed state, got %+v", top)
	}
	if top.ContainerID != "falcon_50ml" || top.WorkingVolume != 10 || top.NominalVolume != 50 {
		t.Fatalf("unexpected top recommendation fields: %+v", top)
	}
	if len(top.Reasons) == 0 {
		t.Fatalf("expected structured Reasons on recommendation")
	}
	foundHeuristic := false
	for _, r := range top.Reasons {
		if strings.Contains(r, "70-80%") {
			foundHeuristic = true
			break
		}
	}
	if !foundHeuristic {
		t.Fatalf("expected 70-80%% screening heuristic documented in Reasons, got %v", top.Reasons)
	}
	// Second item is not in AvailablePartIDs and should carry an out-of-stock warning.
	if len(recs[1].Warnings) == 0 {
		t.Fatalf("expected out-of-stock warning on non-inventory recommendation, got %+v", recs[1])
	}
}

func TestReconcileContainerSelectionPreservesSelectedAndActual(t *testing.T) {
	// 1. Suggested container updates freely when upstream volume changes (10 mL -> 40 mL).
	initial := AdviseRecommendations(ContainerRequest{VolumeML: 10, Operation: OpMix})
	if len(initial) == 0 {
		t.Fatalf("expected initial recommendations for 10 mL")
	}
	suggested := initial[0]
	if suggested.State != ContainerSuggested {
		t.Fatalf("expected ContainerSuggested, got %q", suggested.State)
	}
	recalc40 := AdviseRecommendations(ContainerRequest{VolumeML: 40, Operation: OpMix})
	if len(recalc40) == 0 || recalc40[0].ContainerID == suggested.ContainerID {
		t.Fatalf("expected 40 mL to advise a larger container than %s, got %+v", suggested.ContainerID, recalc40)
	}
	updatedSuggested := ReconcileContainerSelection(&suggested, recalc40)
	if updatedSuggested.ContainerID != recalc40[0].ContainerID || updatedSuggested.State != ContainerSuggested {
		t.Fatalf("expected suggested container to update to %s, got %+v", recalc40[0].ContainerID, updatedSuggested)
	}

	// 2. ContainerSelected MUST survive upstream volume recalculation untouched.
	selected := ContainerRecommendation{
		ContainerID:   "falcon_15ml",
		Name:          "15 mL 离心管",
		NominalVolume: 15.0,
		WorkingVolume: 10.0,
		Operation:     OpMix,
		State:         ContainerSelected,
		Reasons:       []string{"实验员在方案阶段指定 15 mL 管"},
		Confirmed:     false,
	}
	// Within capacity (11 mL <= 15 mL * 0.78 = 11.7 mL): untouched with zero warnings.
	recalc11 := AdviseRecommendations(ContainerRequest{VolumeML: 11, Operation: OpMix})
	gotSel11 := ReconcileContainerSelection(&selected, recalc11)
	if gotSel11.ContainerID != "falcon_15ml" || gotSel11.NominalVolume != 15.0 || gotSel11.State != ContainerSelected {
		t.Fatalf("selected container overwritten on 11 mL recalc: %+v", gotSel11)
	}
	if len(gotSel11.Warnings) != 0 {
		t.Fatalf("expected zero warnings when 11 mL stays within screening headroom, got %v", gotSel11.Warnings)
	}

	// Exceeding nominal capacity (40 mL > 15 mL): container stays locked, warning added.
	gotSel40 := ReconcileContainerSelection(&selected, recalc40)
	if gotSel40.ContainerID != "falcon_15ml" || gotSel40.NominalVolume != 15.0 || gotSel40.State != ContainerSelected {
		t.Fatalf("selected container overwritten on 40 mL recalc: %+v", gotSel40)
	}
	if len(gotSel40.Warnings) == 0 {
		t.Fatalf("expected non-destructive overflow warning when 40 mL exceeds 15 mL selected container")
	}

	// 3. ContainerActual MUST survive upstream volume recalculation untouched.
	actual := ContainerRecommendation{
		ContainerID:   "ep_1_5ml",
		Name:          "1.5 mL 离心管",
		NominalVolume: 1.5,
		WorkingVolume: 1.0,
		Operation:     OpCentrifuge,
		State:         ContainerActual,
		Reasons:       []string{"实际执行扫码确认管型"},
		Confirmed:     true,
	}
	recalc15 := AdviseRecommendations(ContainerRequest{VolumeML: 1.5, Operation: OpCentrifuge})
	gotAct := ReconcileContainerSelection(&actual, recalc15)
	if gotAct.ContainerID != "ep_1_5ml" || gotAct.NominalVolume != 1.5 || gotAct.State != ContainerActual || !gotAct.Confirmed {
		t.Fatalf("actual container overwritten on upstream volume edit: %+v", gotAct)
	}
	if len(gotAct.Warnings) == 0 {
		t.Fatalf("expected screening headroom warning when 1.5 mL fills 100%% of actual 1.5 mL tube")
	}
}
