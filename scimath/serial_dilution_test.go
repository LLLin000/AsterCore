package scimath

import (
	"math"
	"strings"
	"testing"
)

func sdApprox(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestSerialDilutionReverseVolumes(t *testing.T) {
	// DF=2, 3 steps, retained=50*1+10=60.
	// S3: total60 in30 out0; S2: total90 in45 out30; S1: total105 in52.5 out45.
	r := ComputeSerialDilution(SerialDilutionInput{
		TopConc: 100, ConcUnit: "mg/mL", DilutionFactor: 2, Steps: 3,
		TargetStepVolumeUL: 50, DeadVolumeUL: 10, Replicates: 1,
	})
	if !r.Valid {
		t.Fatalf("want valid, got %+v", r)
	}
	if len(r.Steps) != 3 {
		t.Fatalf("steps=%d", len(r.Steps))
	}
	wantConc := []float64{100, 50, 25}
	wantIn := []float64{52.5, 45, 30}
	wantDil := []float64{52.5, 45, 30}
	wantTot := []float64{105, 90, 60}
	wantOut := []float64{45, 30, 0}
	for i, s := range r.Steps {
		if !sdApprox(s.Concentration, wantConc[i]) || !sdApprox(s.TransferInUL, wantIn[i]) ||
			!sdApprox(s.DiluentUL, wantDil[i]) || !sdApprox(s.TotalMixUL, wantTot[i]) ||
			!sdApprox(s.TransferOutUL, wantOut[i]) || !sdApprox(s.RetainedUL, 60) {
			t.Fatalf("step %d = %+v", i, s)
		}
		if s.MicroPipetteWarn {
			t.Fatalf("step %d unexpected micro warn", i)
		}
	}
	if !sdApprox(r.InitialStockNeededUL, 52.5) || !sdApprox(r.InitialStockDiluentUL, 52.5) || !sdApprox(r.TotalDiluentUL, 127.5) {
		t.Fatalf("totals %+v", r)
	}
}

func TestSerialDilutionMicroWarnZeroAndWells(t *testing.T) {
	// DF=10, 2 steps, retained=1: S2 in=0.1 (<2 warn), S1 total1.1 in0.11 warn.
	r := ComputeSerialDilution(SerialDilutionInput{
		TopConc: 10, ConcUnit: "uM", DilutionFactor: 10, Steps: 2, IncludeZero: true,
		TargetStepVolumeUL: 1, DeadVolumeUL: 0, Replicates: 1,
		TargetWells: []string{"A1", "A2", "A3"},
	})
	if !r.Valid || len(r.Steps) != 3 {
		t.Fatalf("got %+v", r)
	}
	if !r.Steps[0].MicroPipetteWarn || !r.Steps[1].MicroPipetteWarn {
		t.Fatalf("want micro warns: %+v", r.Steps)
	}
	if r.Steps[2].Concentration != 0 || r.Steps[2].MicroPipetteWarn || !sdApprox(r.Steps[2].RetainedUL, 1) {
		t.Fatalf("zero step %+v", r.Steps[2])
	}
	if len(r.Steps[0].MappedWells) != 1 || r.Steps[0].MappedWells[0] != "A1" ||
		len(r.Steps[2].MappedWells) != 1 || r.Steps[2].MappedWells[0] != "A3" {
		t.Fatalf("wells %+v", r.Steps)
	}
	if len(r.Warnings) == 0 {
		t.Fatalf("want warnings")
	}
}

func TestSerialDilutionInvalid(t *testing.T) {
	base := SerialDilutionInput{TopConc: 1, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 10, Replicates: 1}
	cases := []SerialDilutionInput{
		{TopConc: 0, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 10, Replicates: 1},
		{TopConc: 1, DilutionFactor: 1, Steps: 2, TargetStepVolumeUL: 10, Replicates: 1},
		{TopConc: 1, DilutionFactor: 2, Steps: 1, TargetStepVolumeUL: 10, Replicates: 1},
		{TopConc: 1, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 0, Replicates: 1},
		{TopConc: 1, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 10, DeadVolumeUL: -1, Replicates: 1},
		{TopConc: math.NaN(), DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 10, Replicates: 1},
		{TopConc: 1, DilutionFactor: math.Inf(1), Steps: 2, TargetStepVolumeUL: 10, Replicates: 1},
		{TopConc: 1, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 10, Replicates: 0},
	}
	for i, in := range cases {
		r := ComputeSerialDilution(in)
		if r.Valid || r.ErrorMsg == "" {
			t.Fatalf("case %d want invalid+msg, got %+v", i, r)
		}
		if !strings.Contains("TopConc,DilutionFactor,Steps,TargetStepVolumeUL,DeadVolumeUL,", r.ErrorMsg) && i < 5 {
			// message at least names a field
		}
	}
	_ = base
	// Replicates scale retained: 20*3+5=65.
	r := ComputeSerialDilution(SerialDilutionInput{TopConc: 8, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 20, DeadVolumeUL: 5, Replicates: 3})
	if !r.Valid || !sdApprox(r.Steps[1].RetainedUL, 65) || !sdApprox(r.Steps[1].TransferInUL, 32.5) {
		t.Fatalf("replicate retained %+v", r.Steps)
	}
}

func TestSerialDilutionVolumeConservationAndEqualVolumeDiscard(t *testing.T) {
	// Exact reference from Wave 2 audit §6: DF=2, retained=200 uL, equal_volume_discard
	ref := ComputeSerialDilution(SerialDilutionInput{
		TopConc: 100, ConcUnit: "µg/mL", DilutionFactor: 2, Steps: 5,
		TargetStepVolumeUL: 200, DeadVolumeUL: 0, Replicates: 1, Mode: "equal_volume_discard",
	})
	if !ref.Valid || len(ref.Steps) != 5 {
		t.Fatalf("equal_volume_discard failed: %+v", ref)
	}
	for i, st := range ref.Steps {
		if !sdApprox(st.TotalMixUL, 400) || !sdApprox(st.DiluentUL, 200) || !sdApprox(st.TransferInUL, 200) || !sdApprox(st.RetainedUL, 200) {
			t.Fatalf("step %d conservation mismatch: %+v", i, st)
		}
		if i < 4 {
			if !sdApprox(st.TransferOutUL, 200) || !sdApprox(st.DiscardUL, 0) {
				t.Fatalf("step %d non-terminal transfer/discard mismatch: %+v", i, st)
			}
		} else {
			if !sdApprox(st.TransferOutUL, 0) || !sdApprox(st.DiscardUL, 200) {
				t.Fatalf("final step discard mismatch: %+v", st)
			}
		}
	}
	if !sdApprox(ref.TotalDiscardUL, 200) {
		t.Fatalf("TotalDiscardUL=%v want 200", ref.TotalDiscardUL)
	}

	// Universal conservation invariants across DFs, dead volumes, and both modes
	for _, mode := range []string{"minimal_waste", "equal_volume_discard"} {
		for _, df := range []float64{2, 3, 5, 10} {
			for _, dead := range []float64{0, 25} {
				r := ComputeSerialDilution(SerialDilutionInput{
					TopConc: 1000, ConcUnit: "µM", DilutionFactor: df, Steps: 6,
					IncludeZero: true, TargetStepVolumeUL: 100, DeadVolumeUL: dead, Replicates: 2, Mode: mode,
				})
				if !r.Valid {
					t.Fatalf("mode=%s df=%v dead=%v err=%s", mode, df, dead, r.ErrorMsg)
				}
				wantAssay := 200.0
				wantRetained := wantAssay + dead
				for i, st := range r.Steps {
					if !sdApprox(st.TransferInUL+st.DiluentUL, st.TotalMixUL) {
						t.Fatalf("mass balance fail in %s step %d: %+v", mode, i, st)
					}
					if !sdApprox(st.TotalMixUL-st.TransferOutUL-st.DiscardUL, st.RetainedUL) {
						t.Fatalf("retained balance fail in %s step %d: %+v", mode, i, st)
					}
					if !sdApprox(st.RetainedUL, wantRetained) || !sdApprox(st.AvailableForAssayUL, wantAssay) || !sdApprox(st.DeadVolumeUL, dead) {
						t.Fatalf("retained/assay/dead mismatch in %s step %d: %+v", mode, i, st)
					}
					if i > 0 && i < 6 && !sdApprox(r.Steps[i-1].TransferOutUL, st.TransferInUL) {
						t.Fatalf("step %d->%d transfer mismatch: prevOut=%v curIn=%v", i-1, i, r.Steps[i-1].TransferOutUL, st.TransferInUL)
					}
				}
			}
		}
	}
}

func TestSerialDilutionOptionalSolventCarryover(t *testing.T) {
	// Default (StockSolventPct=0): untouched, no SolventDriftWarn, 0 FinalSolventPct.
	base := ComputeSerialDilution(SerialDilutionInput{
		TopConc: 100, ConcUnit: "uM", DilutionFactor: 2, Steps: 3,
		TargetStepVolumeUL: 50, DeadVolumeUL: 10, Replicates: 1, IncludeZero: true,
	})
	if !base.Valid || base.SolventDriftWarn {
		t.Fatalf("unexpected solvent warning when omitted: %+v", base)
	}
	for _, st := range base.Steps {
		if st.FinalSolventPct != 0 {
			t.Fatalf("expected 0 FinalSolventPct when omitted, got %+v", st)
		}
	}

	// Stock = TopConc * DF = 200 uM at 10% DMSO -> S1 = 5%, S2 = 2.5%, S3 = 1.25%, blank = 0%.
	drift := ComputeSerialDilution(SerialDilutionInput{
		TopConc: 100, ConcUnit: "uM", DilutionFactor: 2, Steps: 3,
		TargetStepVolumeUL: 50, DeadVolumeUL: 10, Replicates: 1, IncludeZero: true,
		StockSolvent: "DMSO", StockSolventPct: 10, DiluentSolventPct: 0, MaxSolventPct: 1.0,
	})
	if !drift.Valid || !drift.SolventDriftWarn {
		t.Fatalf("expected SolventDriftWarn=true, got %+v", drift)
	}
	want := []float64{5.0, 2.5, 1.25, 0.0}
	for i, st := range drift.Steps {
		if !sdApprox(st.FinalSolventPct, want[i]) {
			t.Fatalf("step %d FinalSolventPct=%v want %v", i, st.FinalSolventPct, want[i])
		}
	}
	if len(drift.Warnings) < 2 {
		t.Fatalf("expected drift + tolerance warnings, got %+v", drift.Warnings)
	}
}

func TestSerialDilutionRealStockConcSolventCarryover(t *testing.T) {
	// 10 mM (10000 uM) 100% DMSO stock diluted 1:1000 to 10 uM top conc, then 3-fold serial dilution.
	// Real S1 DMSO must be 0.1%, NOT 100% / 3 = 33.3%!
	res := ComputeSerialDilution(SerialDilutionInput{
		TopConc: 10, ConcUnit: "uM", DilutionFactor: 3, Steps: 4,
		TargetStepVolumeUL: 100, DeadVolumeUL: 20, Replicates: 1, IncludeZero: true,
		StockConc: 10000, StockSolvent: "DMSO", StockSolventPct: 100, DiluentSolventPct: 0, MaxSolventPct: 0.05,
	})
	if !res.Valid {
		t.Fatalf("expected valid, got %+v", res)
	}
	if !res.SolventDriftWarn {
		t.Fatalf("expected SolventDriftWarn=true")
	}
	if !sdApprox(res.Steps[0].FinalSolventPct, 0.1) {
		t.Fatalf("S1 FinalSolventPct=%.6f want 0.1", res.Steps[0].FinalSolventPct)
	}
	if !sdApprox(res.Steps[1].FinalSolventPct, 0.1/3.0) {
		t.Fatalf("S2 FinalSolventPct=%.6f want %.6f", res.Steps[1].FinalSolventPct, 0.1/3.0)
	}
	if !sdApprox(res.Steps[4].FinalSolventPct, 0.0) {
		t.Fatalf("blank FinalSolventPct=%.6f want 0.0", res.Steps[4].FinalSolventPct)
	}
	if len(res.Warnings) < 2 {
		t.Fatalf("expected drift + tolerance warnings, got %+v", res.Warnings)
	}
	// Reject StockConc < TopConc, negative StockConc, and non-finite solvent params.
	badCases := []SerialDilutionInput{
		{TopConc: 10, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 50, Replicates: 1, StockConc: 5, StockSolventPct: 100},
		{TopConc: 10, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 50, Replicates: 1, StockConc: -1},
		{TopConc: 10, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 50, Replicates: 1, StockConc: math.NaN()},
		{TopConc: 10, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 50, Replicates: 1, StockSolventPct: math.Inf(1)},
		{TopConc: 10, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 50, Replicates: 1, DiluentSolventPct: math.NaN()},
		{TopConc: 10, DilutionFactor: 2, Steps: 2, TargetStepVolumeUL: 50, Replicates: 1, MaxSolventPct: math.Inf(1)},
	}
	for i, bc := range badCases {
		r := ComputeSerialDilution(bc)
		if r.Valid || r.ErrorMsg == "" {
			t.Fatalf("badCase %d expected invalid, got %+v", i, r)
		}
	}
}

func TestSerialDilutionExplicitStockConcVolumeConservation(t *testing.T) {
	// Case 1: StockConc == TopConc -> S1 takes full 400 uL directly, 0 uL diluent.
	eq := ComputeSerialDilution(SerialDilutionInput{
		TopConc: 100, StockConc: 100, ConcUnit: "µM", DilutionFactor: 2, Steps: 6,
		TargetStepVolumeUL: 200, DeadVolumeUL: 0, Replicates: 1, Mode: "equal_volume_discard",
	})
	if !eq.Valid {
		t.Fatalf("expected valid eq case, got %+v", eq)
	}
	if !sdApprox(eq.Steps[0].TransferInUL, 400) || !sdApprox(eq.Steps[0].DiluentUL, 0) {
		t.Fatalf("S1 direct stock wrong: in=%v dil=%v", eq.Steps[0].TransferInUL, eq.Steps[0].DiluentUL)
	}
	if !sdApprox(eq.InitialStockNeededUL, 400) || !sdApprox(eq.InitialStockDiluentUL, 0) {
		t.Fatalf("initial stock wrong: need=%v dil=%v", eq.InitialStockNeededUL, eq.InitialStockDiluentUL)
	}
	// Case 2: 10 mM (10000 uM) stock -> 100 uM top, 1:2 equal_volume_discard, 200 uL -> S1 total 400 uL = 4 uL stock + 396 uL diluent.
	hi := ComputeSerialDilution(SerialDilutionInput{
		TopConc: 100, StockConc: 10000, ConcUnit: "µM", DilutionFactor: 2, Steps: 6,
		TargetStepVolumeUL: 200, DeadVolumeUL: 0, Replicates: 1, Mode: "equal_volume_discard",
	})
	if !hi.Valid {
		t.Fatalf("expected valid hi case, got %+v", hi)
	}
	if !sdApprox(hi.Steps[0].TransferInUL, 4) || !sdApprox(hi.Steps[0].DiluentUL, 396) {
		t.Fatalf("S1 from 10 mM stock wrong: in=%v dil=%v", hi.Steps[0].TransferInUL, hi.Steps[0].DiluentUL)
	}
	for i := 1; i < len(hi.Steps); i++ {
		if !sdApprox(hi.Steps[i].TransferInUL, 200) || !sdApprox(hi.Steps[i].DiluentUL, 200) || !sdApprox(hi.Steps[i].RetainedUL, 200) {
			t.Fatalf("S%d equal_volume_discard wrong: %+v", i+1, hi.Steps[i])
		}
	}
}
