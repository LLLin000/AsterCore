package scimath

import (
	"math"
	"strings"
	"testing"
)

func TestComputeSolventCarryover_InactiveWhenZero(t *testing.T) {
	r := ComputeSolventCarryover(10000, 100, 2, 5, 0, 0, 0.5)
	if r.Active || len(r.Steps) != 0 || r.SolventDriftDetected || r.ExceedsTolerance || len(r.Warnings) != 0 {
		t.Fatalf("expected inactive empty result when stockSolventPct<=0, got %+v", r)
	}
}

func TestComputeSolventCarryover_ConstantAndDriftAndTolerance(t *testing.T) {
	// Stock = 10000 uM in 100% DMSO, Top = 100 uM -> topFinal = 1.0% DMSO.
	// Matched diluent (1.0% DMSO): every step stays at 1.0%.
	constRes := ComputeSolventCarryover(10000, 100, 2, 4, 100, 1.0, 0)
	if !constRes.Active || !constRes.ConstantSolvent || constRes.SolventDriftDetected || constRes.ExceedsTolerance {
		t.Fatalf("expected constant solvent with no tolerance violation, got %+v", constRes)
	}
	for i, st := range constRes.Steps {
		if math.Abs(st.FinalSolventPct-1.0) > 1e-9 {
			t.Fatalf("step %d expected 1.0%%, got %v", i, st.FinalSolventPct)
		}
	}

	// Unmatched diluent (0% DMSO): geometric decay 1.0 -> 0.5 -> 0.25 -> 0.125%.
	drift := ComputeSolventCarryover(10000, 100, 2, 4, 100, 0, 0)
	if !drift.Active || !drift.SolventDriftDetected || drift.ConstantSolvent {
		t.Fatalf("expected solvent drift detected, got %+v", drift)
	}
	if drift.ExceedsTolerance {
		t.Fatalf("must NEVER guess tolerance when maxAllowedPct == 0, got %+v", drift)
	}
	wantPct := []float64{1.0, 0.5, 0.25, 0.125}
	for i, st := range drift.Steps {
		if math.Abs(st.FinalSolventPct-wantPct[i]) > 1e-9 {
			t.Fatalf("step %d got %v want %v", i, st.FinalSolventPct, wantPct[i])
		}
	}
	foundWarn := false
	for _, w := range drift.Warnings {
		if strings.Contains(w, "稀释液未匹配母液溶剂比例，各浓度梯度溶剂终浓度递减，可能引入溶剂混杂效应") {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("expected Chinese solvent drift warning, got %+v", drift.Warnings)
	}

	// Explicit maxAllowedPct = 0.5% -> exceeds tolerance!
	tolRes := ComputeSolventCarryover(10000, 100, 2, 4, 100, 0, 0.5)
	if !tolRes.ExceedsTolerance {
		t.Fatalf("expected ExceedsTolerance=true when max 1.0%% > 0.5%%, got %+v", tolRes)
	}
}
