package analysis

import (
	"math"
	"testing"
)

func drApprox(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s got %v want %v tol %v", name, got, want, tol)
	}
}

func TestDoseResponseIC50RecoveryAndSummary(t *testing.T) {
	gen := func(d float64) float64 { return 5 + (105-5)/(1+math.Pow(d/3, 1.2)) }
	var pts []DosePoint
	for _, d := range []float64{0.1, 0.3, 1, 3, 10, 30, 100} {
		pts = append(pts,
			DosePoint{Dose: d, Response: gen(d), Group: "drug", Replicate: 1},
			DosePoint{Dose: d, Response: gen(d), Group: "drug", Replicate: 2})
	}
	// Excluded / other-group noise must not affect summary.
	pts = append(pts, DosePoint{Dose: 3, Response: 9999, Group: "drug", Excluded: true})
	pts = append(pts, DosePoint{Dose: 3, Response: 0, Group: "other"})
	r := AnalyzeDoseResponse(pts, "drug")
	if !r.Converged || r.IC50 == nil {
		t.Fatalf("not converged %+v", r)
	}
	drApprox(t, "IC50", *r.IC50, 3, 1e-2)
	drApprox(t, "Top", r.Top, 105, 1e-1)
	drApprox(t, "Bottom", r.Bottom, 5, 1e-1)
	if len(r.Summary) != 7 {
		t.Fatalf("summary len %d", len(r.Summary))
	}
	for _, s := range r.Summary {
		if s.N != 2 || s.FittedResponse == nil {
			t.Fatalf("summary %+v", s)
		}
		drApprox(t, "fitted", *s.FittedResponse, gen(s.Dose), 1e-1)
	}
}

func TestDoseResponseFlatAndInsufficientNeverFabricate(t *testing.T) {
	var flat []DosePoint
	for _, d := range []float64{0.1, 1, 10, 100} {
		flat = append(flat, DosePoint{Dose: d, Response: 50, Group: "g"})
	}
	r := AnalyzeDoseResponse(flat, "g")
	if r.Converged || r.IC50 != nil || r.ConvergenceError == "" {
		t.Fatalf("flat must not fabricate: %+v", r)
	}
	if len(r.Summary) != 4 {
		t.Fatalf("flat summary still aggregated: %+v", r.Summary)
	}
	// Only 3 distinct positive doses, however dynamic.
	gen := func(d float64) float64 { return 5 + 100/(1+math.Pow(d/3, 1.2)) }
	var few []DosePoint
	for _, d := range []float64{0.1, 3, 100} {
		few = append(few, DosePoint{Dose: d, Response: gen(d), Group: "g"})
	}
	r2 := AnalyzeDoseResponse(few, "g")
	if r2.Converged || r2.IC50 != nil || r2.ConvergenceError == "" {
		t.Fatalf("insufficient %+v", r2)
	}
}

func TestDoseResponseSummaryExactSDSEM(t *testing.T) {
	pts := []DosePoint{
		{Dose: 1, Response: 10, Group: "g"}, {Dose: 1, Response: 20, Group: "g"}, {Dose: 1, Response: 30, Group: "g"},
		{Dose: 1, Response: 999, Group: "g", Excluded: true},
		{Dose: math.NaN(), Response: 1, Group: "g"},
	}
	r := AnalyzeDoseResponse(pts, "g")
	if len(r.Summary) != 1 {
		t.Fatalf("summary %+v", r.Summary)
	}
	s := r.Summary[0]
	if s.N != 3 {
		t.Fatalf("N %d", s.N)
	}
	drApprox(t, "mean", s.Mean, 20, 1e-12)
	drApprox(t, "sd", s.SD, 10, 1e-12)
	drApprox(t, "sem", s.SEM, 10/math.Sqrt(3), 1e-12)
}

func TestAggregateTimeSeriesExactAndSorted(t *testing.T) {
	pts := []TimeSeriesPoint{
		{Group: "B", Time: 0, TimeUnit: "min", Value: 1},
		{Group: "A", Time: 10, TimeUnit: "min", Value: 6},
		{Group: "A", Time: 10, TimeUnit: "min", Value: 2},
		{Group: "A", Time: 10, TimeUnit: "min", Value: 4},
		{Group: "A", Time: 0, TimeUnit: "min", Value: 5},
		{Group: "A", Time: 10, TimeUnit: "min", Value: 999, Excluded: true},
		{Group: "A", Time: 10, TimeUnit: "min", Value: math.Inf(1)},
	}
	out := AggregateTimeSeries(pts)
	if len(out) != 3 {
		t.Fatalf("out %+v", out)
	}
	if out[0].Group != "A" || out[0].Time != 0 || out[1].Group != "A" || out[1].Time != 10 || out[2].Group != "B" {
		t.Fatalf("order %+v", out)
	}
	if out[1].N != 3 {
		t.Fatalf("N %+v", out[1])
	}
	drApprox(t, "mean", out[1].Mean, 4, 1e-12)
	drApprox(t, "sd", out[1].SD, 2, 1e-12)
	drApprox(t, "sem", out[1].SEM, 2/math.Sqrt(3), 1e-12)
	drApprox(t, "singleton sd", out[0].SD, 0, 1e-12)
	drApprox(t, "singleton sem", out[0].SEM, 0, 1e-12)
}

func TestDoseResponseKnown4PLAndOutOfRangeIdentifiability(t *testing.T) {
	// Known 4PL: Bottom=5, Top=100, IC50=25, Hill=1.2 across [0.5 .. 1000]
	gen := func(d float64) float64 { return 5 + (100-5)/(1+math.Pow(d/25.0, 1.2)) }
	var pts []DosePoint
	for _, d := range []float64{0.5, 2, 10, 25, 100, 500, 1000} {
		pts = append(pts,
			DosePoint{Dose: d, Response: gen(d), Group: "test", Replicate: 1},
			DosePoint{Dose: d, Response: gen(d), Group: "test", Replicate: 2},
		)
	}
	res := AnalyzeDoseResponse(pts, "test")
	if !res.Converged || res.IC50 == nil {
		t.Fatalf("expected convergence, got %+v", res)
	}
	if math.Abs(*res.IC50-25.0)/25.0 > 0.01 {
		t.Fatalf("expected IC50 within 1%% of 25.0, got %.6f", *res.IC50)
	}
	if res.R2 < 0.9999 || len(res.Residuals) != 14 {
		t.Fatalf("expected R2>0.9999 and 14 residuals, got R2=%.6f len=%d", res.R2, len(res.Residuals))
	}
	for i, rr := range res.Residuals {
		if math.Abs(rr) > 1e-2 {
			t.Fatalf("residual[%d] too large: %v", i, rr)
		}
	}

	// Out-of-range IC50 (true IC50=0.01 far below min tested dose 10, yet >20% drop across [10..1000]) must fail identifiability guard
	outGen := func(d float64) float64 { return 5 + (100-5)/(1+math.Pow(d/0.01, 0.5)) }
	var oobPts []DosePoint
	for _, d := range []float64{0.5, 5, 50, 500} {
		oobPts = append(oobPts, DosePoint{Dose: d, Response: outGen(d), Group: "oob"})
	}
	oob := AnalyzeDoseResponse(oobPts, "oob")
	if oob.Converged || oob.IC50 != nil {
		t.Fatalf("expected out-of-range unidentifiable IC50 rejection, got %+v", oob)
	}
	if !oob.ExtrapolatedIC50 || !oob.AmbiguousFit || oob.IC50Type != "relative" {
		t.Fatalf("expected ExtrapolatedIC50 & AmbiguousFit flags with IC50Type=relative, got %+v", oob)
	}
}

func TestDoseResponseCurveSamplesAndHonestyFlags(t *testing.T) {
	// Well-sampled 4PL -> 100 log-spaced CurveSamples, IC50Type="relative", no ambiguity flags.
	gen := func(d float64) float64 { return 5 + (105-5)/(1+math.Pow(d/3, 1.2)) }
	var pts []DosePoint
	for _, d := range []float64{0.03, 0.1, 0.3, 1, 3, 10, 30, 100, 300} {
		pts = append(pts, DosePoint{Dose: d, Response: gen(d), Group: "g"})
	}
	r := AnalyzeDoseResponse(pts, "g")
	if !r.Converged || r.IC50Type != "relative" {
		t.Fatalf("expected converged relative IC50, got %+v", r)
	}
	if len(r.CurveSamples) != 100 {
		t.Fatalf("expected 100 CurveSamples, got %d", len(r.CurveSamples))
	}
	if r.IncompletePlateau || r.AmbiguousFit || r.ExtrapolatedIC50 {
		t.Fatalf("unexpected honesty flags on clean curve: %+v", r)
	}
	r0 := r.CurveSamples[1].X / r.CurveSamples[0].X
	rLast := r.CurveSamples[99].X / r.CurveSamples[98].X
	drApprox(t, "log spacing ratio", r0, rLast, 1e-9)

	// Truncated range -> IncompletePlateau flagged.
	truncGen := func(d float64) float64 { return 0 + 100/(1+math.Pow(d/5, 1.0)) }
	var truncPts []DosePoint
	for _, d := range []float64{1, 2, 5, 10, 20} {
		truncPts = append(truncPts, DosePoint{Dose: d, Response: truncGen(d), Group: "g"})
	}
	tr := AnalyzeDoseResponse(truncPts, "g")
	if !tr.Converged {
		t.Fatalf("expected truncated 4PL convergence, got %+v", tr)
	}
	if !tr.IncompletePlateau {
		t.Fatalf("expected IncompletePlateau=true on truncated curve, got %+v", tr)
	}

	// Steep Hill slope (> 5) -> AmbiguousFit flagged.
	steepGen := func(d float64) float64 { return 5 + 95/(1+math.Pow(d/10, 6.5)) }
	var steepPts []DosePoint
	for _, d := range []float64{1, 5, 8, 10, 12, 20, 100} {
		steepPts = append(steepPts, DosePoint{Dose: d, Response: steepGen(d), Group: "g"})
	}
	sr := AnalyzeDoseResponse(steepPts, "g")
	if !sr.Converged || !sr.AmbiguousFit {
		t.Fatalf("expected AmbiguousFit=true for HillSlope>5, got %+v", sr)
	}
}
