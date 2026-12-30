package analysis

import (
	"math"
	"strings"
	"testing"
)

func TestCompareGroups_ControlGroupRequiredNoFallback(t *testing.T) {
	rows := []DeltaCtInput{
		{Group: "Control", SampleID: "C1", Gene: "COL1A1", Ct: 25},
		{Group: "Control", SampleID: "C1", Gene: "GAPDH", IsReference: true, Ct: 20},
		{Group: "Drug", SampleID: "D1", Gene: "COL1A1", Ct: 23},
		{Group: "Drug", SampleID: "D1", Gene: "GAPDH", IsReference: true, Ct: 20},
	}
	if _, err := ComputeDeltaDeltaCt(rows, "GAPDH", "", false); err == nil || !strings.Contains(err.Error(), "control_group") {
		t.Fatalf("expected explicit error when ControlGroup is empty, got %v", err)
	}
}

func TestCompareGroups_PairIDAntiPseudoreplicationAndWilcoxon(t *testing.T) {
	// 1. Conflicting PairID on same (Group, SampleID) must be rejected.
	if _, err := CompareGroups([]GroupMeasurement{
		{Group: "Pre", SampleID: "S1", PairID: "P1", Value: 10},
		{Group: "Pre", SampleID: "S1", PairID: "P2", Value: 11},
		{Group: "Post", SampleID: "S2", PairID: "P1", Value: 15},
		{Group: "Post", SampleID: "S3", PairID: "P2", Value: 16},
	}, GroupCompareOptions{TestKind: "paired_t"}); err == nil || !strings.Contains(err.Error(), "conflicting PairID") {
		t.Fatalf("expected conflicting PairID error, got %v", err)
	}

	// 2. Wilcoxon signed-rank on 6 paired differences (all strictly negative: Pre < Post) -> W=0, p < 0.05.
	paired := []GroupMeasurement{
		{Group: "Pre", SampleID: "A1", PairID: "P1", Value: 10},
		{Group: "Pre", SampleID: "A2", PairID: "P2", Value: 12},
		{Group: "Pre", SampleID: "A3", PairID: "P3", Value: 14},
		{Group: "Pre", SampleID: "A4", PairID: "P4", Value: 16},
		{Group: "Pre", SampleID: "A5", PairID: "P5", Value: 18},
		{Group: "Pre", SampleID: "A6", PairID: "P6", Value: 20},
		{Group: "Post", SampleID: "B1", PairID: "P1", Value: 15},
		{Group: "Post", SampleID: "B2", PairID: "P2", Value: 18},
		{Group: "Post", SampleID: "B3", PairID: "P3", Value: 19},
		{Group: "Post", SampleID: "B4", PairID: "P4", Value: 22},
		{Group: "Post", SampleID: "B5", PairID: "P5", Value: 24},
		{Group: "Post", SampleID: "B6", PairID: "P6", Value: 27},
		// Unmatched single sample must be flagged, not silently hidden.
		{Group: "Post", SampleID: "B7", PairID: "P7", Value: 30},
	}
	resW, err := CompareGroups(paired, GroupCompareOptions{TestKind: "wilcoxon_signed_rank"})
	if err != nil {
		t.Fatalf("wilcoxon_signed_rank failed: %v", err)
	}
	if !resW.Estimable || resW.Statistic != 0 || !resW.Significant05 {
		t.Fatalf("expected W=0 significant Wilcoxon result, got %+v", resW)
	}
	if len(resW.UnmatchedPairIDs) != 1 || resW.UnmatchedPairIDs[0] != "P7" || !strings.Contains(resW.PairingWarn, "P7") {
		t.Fatalf("expected unmatched pair P7 warning, got unmatched=%v warn=%q", resW.UnmatchedPairIDs, resW.PairingWarn)
	}

	// 3. Unequal technical replicates inside a single SampleID must be averaged per unit BEFORE pairing.
	unequal := []GroupMeasurement{
		// Pre P1 has 3 tech reps for S1 (mean = 10), Post P1 has 1 rep for T1 (val = 15) -> diff = -5
		{Group: "Pre", SampleID: "S1", PairID: "P1", Value: 9},
		{Group: "Pre", SampleID: "S1", PairID: "P1", Value: 10},
		{Group: "Pre", SampleID: "S1", PairID: "P1", Value: 11},
		{Group: "Post", SampleID: "T1", PairID: "P1", Value: 15},
		// Pre P2 has S2a (mean = 10, 3 reps) and S2b (mean = 20, 1 rep): unit-equal mean is (10+20)/2 = 15!
		// Raw row average would be (10*3 + 20)/4 = 12.5 (pseudoreplication weighting bug).
		{Group: "Pre", SampleID: "S2a", PairID: "P2", Value: 10},
		{Group: "Pre", SampleID: "S2a", PairID: "P2", Value: 10},
		{Group: "Pre", SampleID: "S2a", PairID: "P2", Value: 10},
		{Group: "Pre", SampleID: "S2b", PairID: "P2", Value: 20},
		{Group: "Post", SampleID: "T2", PairID: "P2", Value: 15}, // unit-equal diff = 15 - 15 = 0
		{Group: "Pre", SampleID: "S3", PairID: "P3", Value: 10},
		{Group: "Post", SampleID: "T3", PairID: "P3", Value: 15}, // diff = -5
	}
	pr, err := CompareGroups(unequal, GroupCompareOptions{TestKind: "paired_t"})
	if err != nil {
		t.Fatalf("paired_t unequal tech reps failed: %v", err)
	}
	// Diffs should be [-5, 0, -5] -> mean = -10/3, var = 25/3, SE = sqrt(25/9) = 5/3 -> t = -2.0 exact!
	if math.Abs(pr.Statistic-(-2.0)) > 1e-6 {
		t.Fatalf("expected unit-averaged paired t=-2.0 (anti-pseudoreplication), got t=%f", pr.Statistic)
	}

	// 4. All-zero paired differences -> Estimable=false (never NaN crash or p=0).
	zeros := []GroupMeasurement{
		{Group: "Pre", SampleID: "Z1", PairID: "P1", Value: 5},
		{Group: "Pre", SampleID: "Z2", PairID: "P2", Value: 7},
		{Group: "Post", SampleID: "Z3", PairID: "P1", Value: 5},
		{Group: "Post", SampleID: "Z4", PairID: "P2", Value: 7},
	}
	zw, err := CompareGroups(zeros, GroupCompareOptions{TestKind: "wilcoxon_signed_rank"})
	if err != nil || zw.Estimable || !math.IsNaN(zw.PValue) {
		t.Fatalf("expected inestimable Wilcoxon on zero diffs, got err=%v res=%+v", err, zw)
	}
}

func TestStandardCurve_ResidualsAlignedWithExcludedOutlier(t *testing.T) {
	// True 4PL curve: Bottom=0.1, Top=2.1, EC50=50, HillSlope=-1.0 (increasing).
	pts := []StandardPoint{
		{Concentration: 1, Signal: predict4PL(2.1, 0.1, 50, 1, 1)},
		{Concentration: 10, Signal: predict4PL(2.1, 0.1, 50, 1, 10)},
		{Concentration: 50, Signal: predict4PL(2.1, 0.1, 50, 1, 50)},
		{Concentration: 200, Signal: predict4PL(2.1, 0.1, 50, 1, 200)},
		{Concentration: 500, Signal: 9.99, Excluded: true}, // giant excluded outlier
		{Concentration: 1000, Signal: predict4PL(2.1, 0.1, 50, 1, 1000)},
	}
	fit := FitStandardCurve(pts, StandardCurve4PL)
	if !fit.Converged {
		t.Fatalf("expected 4PL convergence, got %q", fit.ErrorMsg)
	}
	// Existing Residuals contract remains included-only (5 items).
	if len(fit.Residuals) != 5 {
		t.Fatalf("expected 5 included-only residuals, got %d", len(fit.Residuals))
	}
	aligned := fit.ResidualsAligned(pts)
	if len(aligned) != len(pts) {
		t.Fatalf("expected %d aligned residuals, got %d", len(pts), len(aligned))
	}
	// Excluded point at index 4 must reflect true y_obs - y_hat (> 7.5).
	wantOutlierRes := 9.99 - fit.Predict(500)
	if math.Abs(aligned[4]-wantOutlierRes) > 1e-9 || aligned[4] < 7.5 {
		t.Fatalf("expected aligned outlier residual %.4f, got %.4f", wantOutlierRes, aligned[4])
	}
	// Included point at index 5 must match fit.Residuals[4].
	if math.Abs(aligned[5]-fit.Residuals[4]) > 1e-9 {
		t.Fatalf("expected aligned[5]=fit.Residuals[4], got %.9f vs %.9f", aligned[5], fit.Residuals[4])
	}
}
