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
		if !count.HasCount || !closeTo(count.ViableCellsPerML, 1e6) || count.ViabilityPct != nil {
			t.Fatalf("unexpected count result: %+v", count)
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

func TestRatioDilution(t *testing.T) {
	r := ComputeRatioDilution(RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: 27, OveragePct: 10})
	if !r.Valid || !closeTo(r.TotalVolumeUL, 2970) || !closeTo(r.StockVolumeUL, 297) || !closeTo(r.DiluentVolumeUL, 2673) {
		t.Fatalf("unexpected ratio result: %+v", r)
	}
	bad := ComputeRatioDilution(RatioDilutionInput{RatioDenom: .5, VolumePerTargetUL: 100, TargetCount: 1})
	if bad.Valid || bad.ErrorMsg == "" || bad.DiluentVolumeUL >= 0 {
		t.Fatalf("impossible dilution was clamped/accepted: %+v", bad)
	}
}
