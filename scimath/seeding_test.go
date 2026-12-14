package scimath

import (
	"math"
	"testing"
)

func closeTo(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCellCountAndSeeding(t *testing.T) {
	for _, tc := range []struct {
		counts   []int
		dilution float64
	}{
		{[]int{100, 100, 100, 100}, 1},
		{[]int{50, 50, 50, 50}, 2},
	} {
		count := CountCells(CellCountInput{SquareCounts: tc.counts, DilutionFactor: tc.dilution})
		if !count.HasCount || !closeTo(count.ViableCellsPerML, 1e6) || count.TotalCellsPerML != nil || count.ViabilityPct != nil {
			t.Fatalf("omitted DeadCounts must leave TotalCellsPerML and ViabilityPct nil: %+v", count)
		}
	}
	viable := 1e6
	draft := ComputeCellSeeding(CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, TargetWellCount: 24, OveragePct: 10})
	if draft.Readiness != OpReadinessDraftWaitingCount || draft.StockSuspensionUL != nil || draft.MediaVolumeUL != nil || draft.TotalCellsNeeded != 132000 || draft.TotalSuspensionUL != 2640 {
		t.Fatalf("unexpected design result: %+v", draft)
	}
	ready := ComputeCellSeeding(CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, TargetWellCount: 24, OveragePct: 10, ActualStockCellsPerML: &viable})
	if ready.Readiness != OpReadinessReady || ready.StockSuspensionUL == nil || ready.MediaVolumeUL == nil || !closeTo(*ready.StockSuspensionUL, 132) || !closeTo(*ready.MediaVolumeUL, 2508) {
		t.Fatalf("unexpected run result: %+v", ready)
	}
	tooDilute := 1e4
	bad := ComputeCellSeeding(CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, TargetWellCount: 24, OveragePct: 10, ActualStockCellsPerML: &tooDilute})
	if bad.Readiness != OpReadinessInvalidTooDilute || bad.MediaVolumeUL != nil || bad.ErrorMsg == "" {
		t.Fatalf("unexpected too-dilute result: %+v", bad)
	}
}

func TestCountCells_P0EdgeCasesAndThresholds(t *testing.T) {
	// 1. Live and dead zero counts -> ViabilityPct must remain nil (0/0 indeterminate), never 0%
	zero := CountCells(CellCountInput{
		SquareCounts:   []int{0, 0, 0, 0},
		DeadCounts:     []int{0, 0, 0, 0},
		DilutionFactor: 2,
	})
	if !zero.HasCount || zero.ViableCellsPerML != 0 || zero.TotalCellsPerML == nil || *zero.TotalCellsPerML != 0 || zero.ViabilityPct != nil || zero.LowViabilityWarn {
		t.Fatalf("0/0 cell count must keep ViabilityPct nil and not trigger LowViabilityWarn: %+v", zero)
	}

	// 2. Mismatched square lengths must fail validation cleanly
	mismatch := CountCells(CellCountInput{
		SquareCounts:   []int{40, 42, 41, 39},
		DeadCounts:     []int{4, 5},
		DilutionFactor: 2,
	})
	if mismatch.HasCount || len(mismatch.Warnings) == 0 {
		t.Fatalf("mismatched SquareCounts/DeadCounts lengths must fail: %+v", mismatch)
	}

	// 3. Configurable MinViabilityWarnPct threshold
	withDead := CellCountInput{
		SquareCounts:        []int{88, 92, 90, 90},
		DeadCounts:          []int{12, 8, 10, 10},
		DilutionFactor:      1,
		MinViabilityWarnPct: 85,
	}
	pass85 := CountCells(withDead)
	if !pass85.HasCount || pass85.ViabilityPct == nil || !closeTo(*pass85.ViabilityPct, 90) || pass85.LowViabilityWarn || pass85.TotalCellsPerML == nil || !closeTo(*pass85.TotalCellsPerML, 1e6) {
		t.Fatalf("expected 90%% viability above 85%% threshold: %+v", pass85)
	}
	withDead.MinViabilityWarnPct = 95
	warn95 := CountCells(withDead)
	if !warn95.LowViabilityWarn {
		t.Fatalf("expected LowViabilityWarn when threshold is 95%% and viability is 90%%: %+v", warn95)
	}
}

func TestCellSeeding_ParametricAndStockVolume(t *testing.T) {
	// Non-Golden densities (5e5, 1.5e6, 2e6) and custom wells
	for _, tc := range []struct {
		stock     float64
		wells     int
		target    float64
		volPerW   float64
		overage   float64
		wantStock float64
		wantMedia float64
	}{
		{5e5, 18, 5000, 100, 10, 198, 1782},
		{1.5e6, 18, 5000, 100, 10, 66, 1914},
		{2e6, 36, 10000, 200, 20, 216, 8424},
	} {
		s := tc.stock
		res := ComputeCellSeeding(CellSeedingInput{
			TargetCellsPerWell:    tc.target,
			VolumePerWellUL:       tc.volPerW,
			TargetWellCount:       tc.wells,
			OveragePct:            tc.overage,
			ActualStockCellsPerML: &s,
		})
		if res.Readiness != OpReadinessReady || res.StockSuspensionUL == nil || res.MediaVolumeUL == nil || !closeTo(*res.StockSuspensionUL, tc.wantStock) || !closeTo(*res.MediaVolumeUL, tc.wantMedia) {
			t.Fatalf("parametric seeding failed (%+v): %+v", tc, res)
		}
	}

	// Insufficient available stock volume
	stockConc := 1.5e6
	availLow := 50.0
	insuff := ComputeCellSeeding(CellSeedingInput{
		TargetCellsPerWell:     5000,
		VolumePerWellUL:        100,
		TargetWellCount:        18,
		OveragePct:             10,
		ActualStockCellsPerML:  &stockConc,
		AvailableStockVolumeUL: &availLow,
	})
	if insuff.Readiness != OpReadinessInvalidInsufficientStock || !insuff.InsufficientStockVolume || insuff.MediaVolumeUL != nil {
		t.Fatalf("expected OpReadinessInvalidInsufficientStock, got %+v", insuff)
	}

	// Custom MinPipetteWarnUL threshold
	highConc := 1e7
	lowPipette := ComputeCellSeeding(CellSeedingInput{
		TargetCellsPerWell:    2000,
		VolumePerWellUL:       100,
		TargetWellCount:       10,
		OveragePct:            0,
		ActualStockCellsPerML: &highConc, // 20,000 / 1e7 * 1000 = 2 uL
		MinPipetteWarnUL:      5,
	})
	if !lowPipette.MicroPipetteWarn || len(lowPipette.Warnings) == 0 {
		t.Fatalf("expected custom MinPipetteWarnUL warning for 2 uL < 5 uL: %+v", lowPipette)
	}
}

func TestRatioDilution(t *testing.T) {
	r := ComputeRatioDilution(RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: 27, OveragePct: 10})
	if !r.Valid || !closeTo(r.TotalVolumeUL, 2970) || !closeTo(r.StockVolumeUL, 297) || !closeTo(r.DiluentVolumeUL, 2673) {
		t.Fatalf("unexpected ratio result: %+v", r)
	}
	// Parametric 1:50 on 21 wells -> total = 2310, stock = 46.2, diluent = 2263.8
	p := ComputeRatioDilution(RatioDilutionInput{RatioDenom: 50, VolumePerTargetUL: 100, TargetCount: 21, OveragePct: 10, Mode: "simple_dilution", MinPipetteWarnUL: 50})
	if !p.Valid || !closeTo(p.TotalVolumeUL, 2310) || !closeTo(p.StockVolumeUL, 46.2) || !closeTo(p.DiluentVolumeUL, 2263.8) || !p.MicroPipetteWarn {
		t.Fatalf("unexpected parametric 1:50 result: %+v", p)
	}
	bad := ComputeRatioDilution(RatioDilutionInput{RatioDenom: .5, VolumePerTargetUL: 100, TargetCount: 1})
	if bad.Valid || bad.ErrorMsg == "" || bad.DiluentVolumeUL >= 0 {
		t.Fatalf("impossible dilution was clamped/accepted: %+v", bad)
	}
}
