package analysis

import (
	"math"
	"testing"
)

func TestComputeAssayQC_GradesAndMetrics(t *testing.T) {
	// Excellent window: pos ~ 100 (100, 102, 98), neg ~ 10 (10, 11, 9)
	res, err := ComputeAssayQC([]float64{100, 102, 98}, []float64{10, 11, 9})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.PosN != 3 || res.NegN != 3 {
		t.Fatalf("counts mismatch: %+v", res)
	}
	if res.ZPrimeGrade != "excellent" {
		t.Fatalf("expected excellent grade, got %q (Z'=%v)", res.ZPrimeGrade, res.ZPrime)
	}
	wantPosSD := 2.0
	wantNegSD := 1.0
	wantZ := 1.0 - 3.0*(wantPosSD+wantNegSD)/90.0
	scApprox(t, "Z'", res.ZPrime, wantZ, 1e-9)
	if res.SignalToBackground == nil {
		t.Fatalf("expected S/B non-nil")
	}
	scApprox(t, "S/B", *res.SignalToBackground, 10.0, 1e-9)
	if res.SignalToNoise == nil {
		t.Fatalf("expected S/N non-nil")
	}
	scApprox(t, "S/N", *res.SignalToNoise, 90.0, 1e-9)
	scApprox(t, "SSMD", res.SSMD, 90.0/math.Sqrt(5.0), 1e-9)
	if len(res.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %+v", res.Warnings)
	}

	// Marginal window: Z' between 0 and 0.5
	marg, err := ComputeAssayQC([]float64{90, 100, 110}, []float64{10, 15, 20})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// posSD=10, negSD=5, diff=85 -> Z' = 1 - 45/85 = 0.4706
	if marg.ZPrimeGrade != "marginal" {
		t.Fatalf("expected marginal grade, got %q (Z'=%v)", marg.ZPrimeGrade, marg.ZPrime)
	}

	// Unusable window: Z' <= 0
	bad, err := ComputeAssayQC([]float64{40, 60, 80}, []float64{10, 30, 50})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if bad.ZPrimeGrade != "unusable" || bad.ZPrime > 0 {
		t.Fatalf("expected unusable grade, got %+v", bad)
	}
}

func TestComputeAssayQC_EdgeCasesAndValidation(t *testing.T) {
	// Fewer than 2 replicates -> error
	if _, err := ComputeAssayQC([]float64{100}, []float64{10, 12}); err == nil {
		t.Fatalf("expected error for pos n<2")
	}
	if _, err := ComputeAssayQC([]float64{100, 102}, []float64{10}); err == nil {
		t.Fatalf("expected error for neg n<2")
	}
	// Zero separation -> error
	if _, err := ComputeAssayQC([]float64{9, 11}, []float64{8, 12}); err == nil {
		t.Fatalf("expected error for zero separation")
	}
	// Non-finite input -> error
	if _, err := ComputeAssayQC([]float64{100, math.NaN()}, []float64{10, 11}); err == nil {
		t.Fatalf("expected error for NaN")
	}
	// n == 2 warns, negative lower mean omits S/B, zero lower SD omits S/N
	res, err := ComputeAssayQC([]float64{100, 104}, []float64{-2, -2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SignalToBackground != nil {
		t.Fatalf("expected nil S/B for non-positive denominator, got %v", *res.SignalToBackground)
	}
	if res.SignalToNoise != nil {
		t.Fatalf("expected nil S/N for zero lower SD, got %v", *res.SignalToNoise)
	}
	if len(res.Warnings) < 3 {
		t.Fatalf("expected warnings for n<3, S/B, S/N; got %+v", res.Warnings)
	}
}
