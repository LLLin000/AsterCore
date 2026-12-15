package scimath

import (
	"math"
	"testing"
)

func TestEvalMasterMix_OrderConservationAndLowVol(t *testing.T) {
	in := MasterMixInput{
		ReactionCount: 10,
		ReactionVolUL: 20.0,
		OveragePct:    10.0,
		Components: []MasterMixComponent{
			{ID: "c1", Name: "RNase-free Water", Mode: MasterMixModeBalanceWater, StepOrder: 1, Role: "water"},
			{ID: "c2", Name: "2X SYBR Mix", Mode: MasterMixModeConc, StepOrder: 2, StockConc: 2, FinalConc: 1, ConcUnit: "X", Role: "reagent"},
			{ID: "c3", Name: "Forward Primer", Mode: MasterMixModeConc, StepOrder: 3, StockConc: 10, FinalConc: 400, StockUnit: "uM", FinalUnit: "nM", Role: "primer"},
			{ID: "c4", Name: "Reverse Primer", Mode: MasterMixModeFixedVol, StepOrder: 4, PerRxnUL: 0.8, Role: "primer"},
			{ID: "c5", Name: "RT Enzyme", Mode: MasterMixModeFixedVol, StepOrder: 5, PerRxnUL: 0.1, Role: "enzyme"},
			{ID: "c6", Name: "cDNA Template", Mode: MasterMixModeFixedVol, StepOrder: 6, PerRxnUL: 2.0, Role: "template", ExcludeFromMasterMix: true},
		},
	}
	plan := EvalMasterMix(in)
	if plan.BlockingErr != "" {
		t.Fatalf("unexpected blocking err: %s", plan.BlockingErr)
	}
	if plan.OverVolume {
		t.Fatalf("did not expect OverVolume")
	}
	// SYBR: 20 * 0.5 = 10.0 uL; Fwd: 20 * 0.4/10 = 0.8 uL; Rev: 0.8 uL; Enzyme: 0.1 uL; cDNA: 2.0 uL => nonBalance = 13.7 uL -> Water = 6.3 uL
	if math.Abs(plan.BalanceWaterPerRxnUL-6.3) > 1e-4 {
		t.Fatalf("expected balance water 6.3 uL, got %v", plan.BalanceWaterPerRxnUL)
	}
	// Pooled per well excludes cDNA (2.0 uL): 20 - 2 = 18.0 uL; Multiplier = 10 * 1.1 = 11 -> Total = 198.0 uL
	if math.Abs(plan.MasterMixPerWellUL-18.0) > 1e-4 || math.Abs(plan.MasterMixTotalUL-198.0) > 1e-4 {
		t.Fatalf("expected MasterMix 18 uL/well & 198 uL total, got (%v, %v)", plan.MasterMixPerWellUL, plan.MasterMixTotalUL)
	}
	// Cross-unit concentration note preserves both stock & final units (e.g. "10 uM → 400 nM")
	if plan.Rows[2].Note != "10 uM → 400 nM" {
		t.Fatalf("expected conversion note preserving stock unit, got %q", plan.Rows[2].Note)
	}
	// Enzyme pooled total = 0.1 * 11 = 1.1 uL < 2.0 -> LowVolumeWarn must trigger
	if !plan.LowVolumeWarn {
		t.Fatalf("expected LowVolumeWarn for RT Enzyme 1.1 uL < 2 uL")
	}
	// User StepOrder must be preserved strictly: c1, c2, c3, c4, c5, c6
	wantNames := []string{"RNase-free Water", "2X SYBR Mix", "Forward Primer", "Reverse Primer", "RT Enzyme", "cDNA Template"}
	for i, want := range wantNames {
		if plan.Rows[i].Name != want {
			t.Fatalf("row %d name = %q, want %q (StepOrder altered!)", i, plan.Rows[i].Name, want)
		}
	}
	if plan.Rows[5].TotalUL != 0 || !plan.Rows[5].ExcludeFromMasterMix {
		t.Fatalf("excluded template should have pooled TotalUL=0, got %+v", plan.Rows[5])
	}
}

func TestEvalMasterMix_OverVolumeBlocked(t *testing.T) {
	plan := EvalMasterMix(MasterMixInput{
		ReactionCount: 4,
		ReactionVolUL: 10.0,
		OveragePct:    10.0,
		Components: []MasterMixComponent{
			{ID: "w", Name: "Water", Mode: MasterMixModeBalanceWater, StepOrder: 1},
			{ID: "a", Name: "Mix", Mode: MasterMixModeFixedVol, StepOrder: 2, PerRxnUL: 6.0},
			{ID: "b", Name: "Sample", Mode: MasterMixModeFixedVol, StepOrder: 3, PerRxnUL: 5.0},
		},
	})
	if !plan.OverVolume || plan.BlockingErr == "" {
		t.Fatalf("expected OverVolume blocking error when 11 uL > 10 uL, got %+v", plan)
	}
}
