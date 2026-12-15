package analysis

import (
	"math"
	"strings"
	"testing"
)

func TestDeltaDeltaCt_UnitAggregationScalesAndBlinding(t *testing.T) {
	// Identical 24-row dataset independently verified via Python SciPy:
	// Control ΔCt = 4.8, 5.0, 5.2 (Mean=5.00, SD=0.20)
	// DrugX   ΔCt = 2.8, 3.0, 3.2 (Mean=3.00, SD=0.20)
	// ΔΔCt = -2.00, FoldChange = 4.00x
	// ΔCt scale Welch t = 12.2474, p = 0.000255
	// FoldChange scale Welch t = -9.113, p = 0.008064
	rows := []DeltaCtInput{}
	ctrlTarget := []float64{24.8, 25.0, 25.2}
	trtTarget := []float64{22.8, 23.0, 23.2}
	for i, base := range ctrlTarget {
		smp := "Ctrl-U" + string(rune('1'+i))
		for rep := 0; rep < 2; rep++ {
			offset := float64(rep)*0.08 - 0.04
			rows = append(rows,
				DeltaCtInput{Group: "Control", SampleID: smp, Gene: "COL1A1", Ct: base + offset},
				DeltaCtInput{Group: "Control", SampleID: smp, Gene: "GAPDH", Ct: 20.0 + offset, IsReference: true},
			)
		}
	}
	for i, base := range trtTarget {
		smp := "DrugX-U" + string(rune('1'+i))
		for rep := 0; rep < 2; rep++ {
			offset := float64(rep)*0.08 - 0.04
			rows = append(rows,
				DeltaCtInput{Group: "DrugX", SampleID: smp, Gene: "COL1A1", Ct: base + offset},
				DeltaCtInput{Group: "DrugX", SampleID: smp, Gene: "GAPDH", Ct: 20.0 + offset, IsReference: true},
			)
		}
	}

	// Default test scale must be delta_ct
	resDeltaCt, err := ComputeDeltaDeltaCt(rows, "GAPDH", "Control", true)
	if err != nil {
		t.Fatalf("ComputeDeltaDeltaCt failed: %v", err)
	}
	if resDeltaCt.TestScale != "delta_ct" || resDeltaCt.StatsComparison == nil || !resDeltaCt.StatsComparison.Estimable {
		t.Fatalf("expected estimable delta_ct test, got %+v", resDeltaCt)
	}
	if math.Abs(resDeltaCt.StatsComparison.Statistic-12.2474487) > 0.01 || math.Abs(resDeltaCt.StatsComparison.PValue-0.000255) > 0.0001 {
		t.Fatalf("expected SciPy delta_ct Welch t=12.2474 p=0.000255, got t=%f p=%f", resDeltaCt.StatsComparison.Statistic, resDeltaCt.StatsComparison.PValue)
	}
	if !resDeltaCt.Blinded || resDeltaCt.ControlDisplayGroup != "Blind-A" {
		t.Fatalf("expected blinded control Blind-A, got blinded=%v ctrl=%q", resDeltaCt.Blinded, resDeltaCt.ControlDisplayGroup)
	}

	// Explicit TestKind forwarding on qPCR (Mann-Whitney U)
	resMW, err := ComputeDeltaDeltaCtWithOptions(rows, DeltaDeltaCtOptions{
		ReferenceGene: "GAPDH",
		ControlGroup:  "Control",
		TestKind:      "mann_whitney",
		TestScale:     "delta_ct",
	})
	if err != nil || resMW.StatsComparison == nil || resMW.StatsComparison.TestKind != "mann_whitney" {
		t.Fatalf("expected forwarded mann_whitney on qPCR, got err=%v cmp=%+v", err, resMW.StatsComparison)
	}

	// Fold-change scale matches t=-9.113, p=0.008064
	resFC, err := ComputeDeltaDeltaCtWithOptions(rows, DeltaDeltaCtOptions{
		ReferenceGene: "GAPDH",
		ControlGroup:  "Control",
		TestKind:      "welch_t",
		TestScale:     "fold_change",
	})
	if err != nil || resFC.StatsComparison == nil {
		t.Fatalf("fold_change scale failed: %v", err)
	}
	if math.Abs(resFC.StatsComparison.Statistic-(-9.113)) > 0.05 || math.Abs(resFC.StatsComparison.PValue-0.008064) > 0.0005 {
		t.Fatalf("expected fold_change Welch t=-9.113 p=0.008064, got t=%f p=%f", resFC.StatsComparison.Statistic, resFC.StatsComparison.PValue)
	}

	// Multi-target gene pooling guard
	multiGene := append([]DeltaCtInput{}, rows...)
	multiGene = append(multiGene, DeltaCtInput{Group: "Control", SampleID: "Ctrl-U1", Gene: "FN1", Ct: 22.0})
	if _, err := ComputeDeltaDeltaCt(multiGene, "GAPDH", "Control", false); err == nil || !strings.Contains(err.Error(), "multiple target genes") {
		t.Fatalf("expected multi-target gene guard error, got %v", err)
	}
}

func TestCompareGroups_StatisticalBoundariesAndGuards(t *testing.T) {
	// 1. Reject missing SampleID (no synthetic row-1 fallback)
	if _, err := CompareGroups([]GroupMeasurement{
		{Group: "A", SampleID: "S1", Value: 1},
		{Group: "B", SampleID: "", Value: 2},
	}, GroupCompareOptions{TestKind: "welch_t"}); err == nil || !strings.Contains(err.Error(), "missing SampleID") {
		t.Fatalf("expected missing SampleID error, got %v", err)
	}

	// 2. Welch with UnitN < 2 must mark Estimable=false and PValue=NaN (never p=1)
	inest, err := CompareGroups([]GroupMeasurement{
		{Group: "A", SampleID: "S1", Value: 1.0},
		{Group: "B", SampleID: "S2", Value: 2.0},
		{Group: "B", SampleID: "S3", Value: 2.2},
	}, GroupCompareOptions{TestKind: "welch_t"})
	if err != nil {
		t.Fatalf("unexpected error on single-unit group: %v", err)
	}
	if inest.Estimable || !math.IsNaN(inest.PValue) || inest.Significant05 {
		t.Fatalf("expected Estimable=false and NaN p-value when n=1, got %+v", inest)
	}

	// 3. paired_t rejects missing PairID (no array-order fallback)
	if _, err := CompareGroups([]GroupMeasurement{
		{Group: "Pre", SampleID: "P1", Value: 10},
		{Group: "Pre", SampleID: "P2", Value: 12},
		{Group: "Post", SampleID: "P3", Value: 15},
		{Group: "Post", SampleID: "P4", Value: 17},
	}, GroupCompareOptions{TestKind: "paired_t"}); err == nil || !strings.Contains(err.Error(), "PairID") {
		t.Fatalf("expected paired_t missing PairID error, got %v", err)
	}

	// 4. Valid Paired t-test, Mann-Whitney U, and One-way ANOVA
	paired := []GroupMeasurement{
		{Group: "Pre", SampleID: "P1", PairID: "P1", Value: 10},
		{Group: "Pre", SampleID: "P2", PairID: "P2", Value: 12},
		{Group: "Pre", SampleID: "P3", PairID: "P3", Value: 14},
		{Group: "Pre", SampleID: "P4", PairID: "P4", Value: 16},
		{Group: "Post", SampleID: "P1b", PairID: "P1", Value: 15.1},
		{Group: "Post", SampleID: "P2b", PairID: "P2", Value: 17.4},
		{Group: "Post", SampleID: "P3b", PairID: "P3", Value: 18.8},
		{Group: "Post", SampleID: "P4b", PairID: "P4", Value: 21.5},
	}
	pr, err := CompareGroups(paired, GroupCompareOptions{TestKind: "paired_t"})
	if err != nil || !pr.Estimable || !pr.Significant05 {
		t.Fatalf("paired_t failed: err=%v res=%+v", err, pr)
	}

	mwIn := []GroupMeasurement{
		{Group: "Ctrl", SampleID: "C1", Value: 10}, {Group: "Ctrl", SampleID: "C2", Value: 11}, {Group: "Ctrl", SampleID: "C3", Value: 12}, {Group: "Ctrl", SampleID: "C4", Value: 13}, {Group: "Ctrl", SampleID: "C5", Value: 14},
		{Group: "Drug", SampleID: "D1", Value: 20}, {Group: "Drug", SampleID: "D2", Value: 21}, {Group: "Drug", SampleID: "D3", Value: 22}, {Group: "Drug", SampleID: "D4", Value: 23}, {Group: "Drug", SampleID: "D5", Value: 24},
	}
	mw, err := CompareGroups(mwIn, GroupCompareOptions{TestKind: "mann_whitney"})
	if err != nil || mw.Statistic != 0 || !mw.Significant05 || !strings.Contains(mw.TestLabel, "normal approx") {
		t.Fatalf("mann_whitney failed: err=%v res=%+v", err, mw)
	}

	anovaMeas := []GroupMeasurement{
		{Group: "Ctrl", SampleID: "C1", Value: 1.0}, {Group: "Ctrl", SampleID: "C2", Value: 1.1}, {Group: "Ctrl", SampleID: "C3", Value: 0.9},
		{Group: "Low", SampleID: "L1", Value: 2.0}, {Group: "Low", SampleID: "L2", Value: 2.1}, {Group: "Low", SampleID: "L3", Value: 1.9},
		{Group: "High", SampleID: "H1", Value: 4.0}, {Group: "High", SampleID: "H2", Value: 4.1}, {Group: "High", SampleID: "H3", Value: 3.9},
	}
	ar, err := CompareGroups(anovaMeas, GroupCompareOptions{TestKind: "one_way_anova"})
	if err != nil || !ar.Estimable || !ar.Significant05 || ar.DF1 != 2 || ar.DF2 != 6 {
		t.Fatalf("one_way_anova failed: err=%v res=%+v", err, ar)
	}
}
