package analysis

import (
	"math"
	"strings"
	"testing"
)

func TestDeltaDeltaCt_UnitAggregationAndBlinding(t *testing.T) {
	// 3 Control units x 3 technical reps, 3 Treated units x 3 technical reps
	// Control: Target Ct ~ 25.0, GAPDH ~ 20.0 -> ΔCt = 5.0
	// Treated: Target Ct ~ 23.0, GAPDH ~ 20.0 -> ΔCt = 3.0 -> ΔΔCt = -2.0 -> 2^-(-2) = 4.0x
	rows := []DeltaCtInput{}
	ctrlTarget := []float64{25.0, 25.1, 24.9}
	trtTarget := []float64{23.0, 23.1, 22.9}
	for i, base := range ctrlTarget {
		smp := "Ctrl-" + string(rune('1'+i))
		for rep := 0; rep < 3; rep++ {
			offset := float64(rep-1) * 0.05
			rows = append(rows,
				DeltaCtInput{Group: "Control", SampleID: smp, Gene: "COL1A1", Ct: base + offset},
				DeltaCtInput{Group: "Control", SampleID: smp, Gene: "GAPDH", Ct: 20.0 + offset, IsReference: true},
			)
		}
	}
	for i, base := range trtTarget {
		smp := "Model-" + string(rune('1'+i))
		for rep := 0; rep < 3; rep++ {
			offset := float64(rep-1) * 0.05
			rows = append(rows,
				DeltaCtInput{Group: "Model", SampleID: smp, Gene: "COL1A1", Ct: base + offset},
				DeltaCtInput{Group: "Model", SampleID: smp, Gene: "GAPDH", Ct: 20.0 + offset, IsReference: true},
			)
		}
	}

	res, err := ComputeDeltaDeltaCt(rows, "GAPDH", "Control", true)
	if err != nil {
		t.Fatalf("ComputeDeltaDeltaCt failed: %v", err)
	}
	if len(res.Units) != 6 {
		t.Fatalf("expected 6 aggregated biological units, got %d", len(res.Units))
	}
	if res.StatsComparison == nil || res.StatsComparison.TotalBiologicalUnits != 6 {
		t.Fatalf("expected StatsComparison with 6 units, got %+v", res.StatsComparison)
	}
	if !res.Blinded || res.ControlDisplayGroup != "Blind-A" {
		t.Fatalf("expected blinded control Blind-A, got blinded=%v ctrl=%q", res.Blinded, res.ControlDisplayGroup)
	}
	for _, g := range res.Groups {
		if g.Group == "Model" {
			if g.UnitN != 3 || g.TechMeasureN != 9 {
				t.Fatalf("expected Model UnitN=3, TechMeasureN=9, got %+v", g)
			}
			if math.Abs(g.MeanFoldChange-4.0) > 0.05 {
				t.Fatalf("expected ~4.0 fold change, got %f", g.MeanFoldChange)
			}
		}
	}
	if res.StatsComparison.PValue >= 0.01 {
		t.Fatalf("expected significant p < 0.01, got %f", res.StatsComparison.PValue)
	}
}

func TestCompareGroups_TestsAndPseudoReplicationWarning(t *testing.T) {
	// Pseudo-replication test: 2 biological units per group x 4 technical reps = 16 rows
	meas := []GroupMeasurement{}
	for i := 0; i < 2; i++ {
		for rep := 0; rep < 4; rep++ {
			meas = append(meas, GroupMeasurement{Group: "A", SampleID: "A" + string(rune('1'+i)), Value: 10.0 + float64(i)*0.2 + float64(rep)*0.02})
			meas = append(meas, GroupMeasurement{Group: "B", SampleID: "B" + string(rune('1'+i)), Value: 15.0 + float64(i)*0.2 + float64(rep)*0.02})
		}
	}
	pooled, err := CompareGroups(meas, GroupCompareOptions{TestKind: "welch_t", TreatTechnicalAsN: true})
	if err != nil {
		t.Fatalf("pooled CompareGroups: %v", err)
	}
	if !strings.Contains(pooled.PseudoReplicationWarn, "Pseudo-replication") {
		t.Fatalf("expected pseudo-replication warning, got %q", pooled.PseudoReplicationWarn)
	}

	// Paired t-test
	paired := []GroupMeasurement{
		{Group: "Pre", SampleID: "P1", PairID: "P1", Value: 10},
		{Group: "Pre", SampleID: "P2", PairID: "P2", Value: 12},
		{Group: "Pre", SampleID: "P3", PairID: "P3", Value: 14},
		{Group: "Pre", SampleID: "P4", PairID: "P4", Value: 16},
		{Group: "Post", SampleID: "P1b", PairID: "P1", Value: 15},
		{Group: "Post", SampleID: "P2b", PairID: "P2", Value: 17},
		{Group: "Post", SampleID: "P3b", PairID: "P3", Value: 19},
		{Group: "Post", SampleID: "P4b", PairID: "P4", Value: 21},
	}
	pr, err := CompareGroups(paired, GroupCompareOptions{TestKind: "paired_t"})
	if err != nil || !pr.Significant05 {
		t.Fatalf("paired_t failed: err=%v p=%v", err, pr.PValue)
	}

	// Mann-Whitney U (non-overlapping groups, n=5 vs n=5 -> U=0, p < 0.05)
	mwIn := []GroupMeasurement{
		{Group: "Ctrl", SampleID: "C1", Value: 10}, {Group: "Ctrl", SampleID: "C2", Value: 11}, {Group: "Ctrl", SampleID: "C3", Value: 12}, {Group: "Ctrl", SampleID: "C4", Value: 13}, {Group: "Ctrl", SampleID: "C5", Value: 14},
		{Group: "Drug", SampleID: "D1", Value: 20}, {Group: "Drug", SampleID: "D2", Value: 21}, {Group: "Drug", SampleID: "D3", Value: 22}, {Group: "Drug", SampleID: "D4", Value: 23}, {Group: "Drug", SampleID: "D5", Value: 24},
	}
	mw, err := CompareGroups(mwIn, GroupCompareOptions{TestKind: "mann_whitney"})
	if err != nil || mw.Statistic != 0 || !mw.Significant05 {
		t.Fatalf("mann_whitney failed: err=%v U=%v p=%v", err, mw.Statistic, mw.PValue)
	}

	// One-way ANOVA (3 groups)
	anovaMeas := []GroupMeasurement{
		{Group: "Ctrl", SampleID: "C1", Value: 1.0},
		{Group: "Ctrl", SampleID: "C2", Value: 1.1},
		{Group: "Ctrl", SampleID: "C3", Value: 0.9},
		{Group: "Low", SampleID: "L1", Value: 2.0},
		{Group: "Low", SampleID: "L2", Value: 2.1},
		{Group: "Low", SampleID: "L3", Value: 1.9},
		{Group: "High", SampleID: "H1", Value: 4.0},
		{Group: "High", SampleID: "H2", Value: 4.1},
		{Group: "High", SampleID: "H3", Value: 3.9},
	}
	ar, err := CompareGroups(anovaMeas, GroupCompareOptions{TestKind: "one_way_anova"})
	if err != nil || !ar.Significant05 || ar.DF1 != 2 || ar.DF2 != 6 {
		t.Fatalf("one_way_anova failed: err=%v res=%+v", err, ar)
	}
}
