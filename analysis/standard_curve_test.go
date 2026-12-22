package analysis

import (
	"math"
	"testing"
)

func scApprox(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %v want %v (tol %v)", name, got, want, tol)
	}
}

func TestStandardCurveOLSExactAndWLSWeights(t *testing.T) {
	// Exact line y=2+3x.
	pts := []StandardPoint{{0, 2, false}, {1, 5, false}, {2, 8, false}, {4, 14, false}}
	fit := FitStandardCurve(pts, StandardCurveOLS)
	if !fit.Converged {
		t.Fatalf("not converged: %+v", fit)
	}
	scApprox(t, "slope", fit.Slope, 3, 1e-9)
	scApprox(t, "intercept", fit.Intercept, 2, 1e-9)
	scApprox(t, "R2", fit.R2, 1, 1e-9)
	scApprox(t, "RMSE", fit.RMSE, 0, 1e-9)
	if len(fit.Residuals) != 4 || len(fit.BackCalculated) != 4 {
		t.Fatalf("align %+v", fit)
	}
	// Hand weights: points (1,1),(2,2),(3,4).
	hand := []StandardPoint{{1, 1, false}, {2, 2, false}, {3, 4, false}}
	ols := FitStandardCurve(hand, StandardCurveOLS)
	scApprox(t, "ols slope", ols.Slope, 1.5, 1e-9)
	scApprox(t, "ols intercept", ols.Intercept, -2.0/3.0, 1e-9)
	w1 := FitStandardCurve(hand, StandardCurveWLS1X)
	scApprox(t, "wls1/x slope", w1.Slope, 17.0/12.0, 1e-9)
	scApprox(t, "wls1/x intercept", w1.Intercept, -0.5, 1e-9)
	w2 := FitStandardCurve(hand, StandardCurveWLS1X2)
	scApprox(t, "wls1/x2 slope", w2.Slope, 35.0/26.0, 1e-9)
	// Zero/negative x excluded from weighted fit, not a crash.
	withZero := append([]StandardPoint{{0, 99, false}}, hand...)
	wz := FitStandardCurve(withZero, StandardCurveWLS1X)
	if !wz.Converged {
		t.Fatalf("wls zero guard %+v", wz)
	}
	scApprox(t, "wls zero-excluded slope", wz.Slope, 17.0/12.0, 1e-9)
}

func TestStandardCurve4PLRecovery(t *testing.T) {
	gen := func(x float64) float64 {
		return 10 + (110-10)/(1+math.Pow(x/5, 1.5))
	}
	var pts []StandardPoint
	for _, x := range []float64{0.1, 0.5, 1, 5, 10, 50} {
		pts = append(pts, StandardPoint{Concentration: x, Signal: gen(x)})
	}
	fit := FitStandardCurve(pts, StandardCurve4PL)
	if !fit.Converged {
		t.Fatalf("4PL not converged: %+v", fit)
	}
	scApprox(t, "EC50", fit.EC50, 5, 1e-3)
	scApprox(t, "Hill", fit.HillSlope, 1.5, 1e-3)
	scApprox(t, "Top", fit.Top, 110, 1e-2)
	scApprox(t, "Bottom", fit.Bottom, 10, 1e-2)
	scApprox(t, "LLOQ", fit.LLOQ, 0.1, 1e-9)
	scApprox(t, "ULOQ", fit.ULOQ, 50, 1e-9)
	// Unknown at true conc 2, DF=4.
	unk := BackCalculateUnknowns(fit, []UnknownSampleInput{{SampleID: "u", Signal: gen(2), DilutionFactor: 4}})
	if len(unk) != 1 || unk[0].UndilutedConc == nil {
		t.Fatalf("unk %+v", unk)
	}
	scApprox(t, "undiluted", *unk[0].UndilutedConc, 2, 1e-3)
	scApprox(t, "stock", *unk[0].StockConc, 8, 1e-2)
	if unk[0].RangeFlag != "ok" {
		t.Fatalf("flag %q", unk[0].RangeFlag)
	}
	// Beyond asymptotes (Top=110, Bottom=10).
	bad := BackCalculateUnknowns(fit, []UnknownSampleInput{
		{SampleID: "hi", Signal: 1000, DilutionFactor: 1},
		{SampleID: "lo", Signal: -5, DilutionFactor: 1},
	})
	if bad[0].RangeFlag != "out_of_domain" || bad[0].UndilutedConc != nil ||
		bad[1].RangeFlag != "out_of_domain" || bad[1].UndilutedConc != nil {
		t.Fatalf("asymptote flags %+v", bad)
	}
}

func TestStandardCurveUnknownFlagsLinear(t *testing.T) {
	pts := []StandardPoint{{1, 5, false}, {2, 8, false}, {4, 14, false}} // y=2+3x, LLOQ1 ULOQ4
	fit := FitStandardCurve(pts, StandardCurveOLS)
	out := BackCalculateUnknowns(fit, []UnknownSampleInput{
		{SampleID: "low", Signal: 3.5, DilutionFactor: 2}, // conc 0.5 < LLOQ
		{SampleID: "high", Signal: 32, DilutionFactor: 0}, // conc 10 > ULOQ, DF0->1
		{SampleID: "ok", Signal: 8, DilutionFactor: 3},    // conc 2
		{SampleID: "negdf", Signal: 8, DilutionFactor: -1},
	})
	if out[0].RangeFlag != "<LLOQ" || out[1].RangeFlag != ">ULOQ" || out[2].RangeFlag != "ok" {
		t.Fatalf("flags %+v", out)
	}
	scApprox(t, "low stock", *out[0].StockConc, 1.0, 1e-9)
	if out[1].DilutionFactor != 1 {
		t.Fatalf("DF0 default got %v", out[1].DilutionFactor)
	}
	scApprox(t, "ok stock", *out[2].StockConc, 6, 1e-9)
	if out[3].RangeFlag != "out_of_domain" || out[3].UndilutedConc != nil {
		t.Fatalf("negdf %+v", out[3])
	}
	// Not-converged fit propagates.
	bad := BackCalculateUnknowns(StandardCurveFitResult{}, []UnknownSampleInput{{SampleID: "x", Signal: 1}})
	if bad[0].RangeFlag != "not_converged" {
		t.Fatalf("not_converged %+v", bad)
	}
}

func TestStandardCurveDegenerate(t *testing.T) {
	if f := FitStandardCurve([]StandardPoint{{1, 2, false}}, StandardCurveOLS); f.Converged || f.ErrorMsg == "" {
		t.Fatalf("single point %+v", f)
	}
	if f := FitStandardCurve([]StandardPoint{{1, 5, false}, {2, 5, false}, {3, 5, false}}, StandardCurveOLS); f.Converged || f.ErrorMsg == "" {
		t.Fatalf("constant %+v", f)
	}
	if f := FitStandardCurve([]StandardPoint{{1, 1, false}, {2, 2, false}, {4, 3, false}}, StandardCurve4PL); f.Converged || f.ErrorMsg == "" {
		t.Fatalf("4PL <4 distinct %+v", f)
	}
	if f := FitStandardCurve([]StandardPoint{{1, 1, false}}, "bogus"); f.Converged || f.ErrorMsg == "" {
		t.Fatalf("bogus %+v", f)
	}
	// All excluded.
	if f := FitStandardCurve([]StandardPoint{{1, 1, true}, {2, 2, true}}, StandardCurveOLS); f.Converged {
		t.Fatalf("excluded %+v", f)
	}
}

func TestStandardCurveNoAcceptedRangeRejectsFallback(t *testing.T) {
	// Strongly distorted non-linear points: OLS converges (positive slope) but ZERO standards recover within 80-120%.
	// (y = [10, 10, 100]: linear fit gives slope ~1.05, intercept -8; bc(10)=17.1 (+71%), bc(20)=17.1 (-14% wait adjust))
	pts := []StandardPoint{
		{Concentration: 1, Signal: 100},
		{Concentration: 2, Signal: 10},
		{Concentration: 10, Signal: 10},
		{Concentration: 11, Signal: 101},
	}
	fit := FitStandardCurve(pts, StandardCurveOLS)
	if !fit.Converged {
		t.Fatalf("expected OLS convergence even on distorted standards, got %+v", fit)
	}
	if fit.HasAcceptedRange || fit.AcceptedPointCount != 0 || fit.AcceptedMin != 0 || fit.AcceptedMax != 0 || fit.LLOQ != 0 || fit.ULOQ != 0 {
		t.Fatalf("must NOT fabricate accepted range when 0 standards pass recovery, got %+v", fit)
	}
	if fit.CalibrationMin != 1 || fit.CalibrationMax != 11 {
		t.Fatalf("expected CalibrationMin=1 CalibrationMax=11, got [%.2f, %.2f]", fit.CalibrationMin, fit.CalibrationMax)
	}
	out := BackCalculateUnknowns(fit, []UnknownSampleInput{{SampleID: "u1", Signal: 80, DilutionFactor: 2}})
	if len(out) != 1 || out[0].RangeFlag != "no_accepted_range" || out[0].UndilutedConc != nil || out[0].StockConc != nil {
		t.Fatalf("expected no_accepted_range with nil concentrations, got %+v", out)
	}
}

func TestStandardCurveSamplesReplicateCVAndAmbiguousFlags(t *testing.T) {
	// OLS with duplicate standards -> 80 linear-spaced CurveSamples + exact ReplicateCVs.
	pts := []StandardPoint{
		{Concentration: 0, Signal: 2},
		{Concentration: 0, Signal: 2},
		{Concentration: 10, Signal: 20},
		{Concentration: 10, Signal: 24},
		{Concentration: 20, Signal: 42},
	}
	ols := FitStandardCurve(pts, StandardCurveOLS)
	if !ols.Converged {
		t.Fatalf("ols failed: %+v", ols)
	}
	if len(ols.CurveSamples) != 80 {
		t.Fatalf("expected 80 OLS CurveSamples, got %d", len(ols.CurveSamples))
	}
	scApprox(t, "ols sample[0].X", ols.CurveSamples[0].X, 0, 1e-9)
	scApprox(t, "ols sample[79].X", ols.CurveSamples[79].X, 20, 1e-9)
	// Linear spacing check
	d0 := ols.CurveSamples[1].X - ols.CurveSamples[0].X
	dLast := ols.CurveSamples[79].X - ols.CurveSamples[78].X
	scApprox(t, "ols linear spacing", d0, dLast, 1e-9)
	if len(ols.ReplicateCVs) != 2 {
		t.Fatalf("expected 2 ReplicateCVs entries, got %+v", ols.ReplicateCVs)
	}
	scApprox(t, "cv@10 mean", ols.ReplicateCVs[1].Mean, 22, 1e-9)
	scApprox(t, "cv@10 sd", ols.ReplicateCVs[1].SD, math.Sqrt(8), 1e-9)
	scApprox(t, "cv@10 pct", ols.ReplicateCVs[1].CVPct, math.Sqrt(8)/22*100, 1e-9)

	// 4PL -> 80 log-spaced CurveSamples; well-constrained curve is NOT ambiguous.
	gen := func(x float64) float64 { return 10 + (110-10)/(1+math.Pow(x/5, 1.5)) }
	var p4 []StandardPoint
	for _, x := range []float64{0.1, 0.5, 1, 5, 10, 50} {
		p4 = append(p4, StandardPoint{Concentration: x, Signal: gen(x)})
	}
	fit4 := FitStandardCurve(p4, StandardCurve4PL)
	if !fit4.Converged || fit4.AmbiguousFit {
		t.Fatalf("expected clean 4PL fit, got Ambiguous=%v warnings=%+v err=%s", fit4.AmbiguousFit, fit4.FitWarnings, fit4.ErrorMsg)
	}
	if len(fit4.CurveSamples) != 80 {
		t.Fatalf("expected 80 4PL CurveSamples, got %d", len(fit4.CurveSamples))
	}
	r0 := fit4.CurveSamples[1].X / fit4.CurveSamples[0].X
	rLast := fit4.CurveSamples[79].X / fit4.CurveSamples[78].X
	scApprox(t, "4pl log spacing ratio", r0, rLast, 1e-9)

	// 4PL with EC50 outside calibration range -> AmbiguousFit + FitWarnings.
	oobGen := func(x float64) float64 { return 5 + (100-5)/(1+math.Pow(x/0.01, 0.5)) }
	var oob []StandardPoint
	for _, x := range []float64{1, 10, 100, 1000} {
		oob = append(oob, StandardPoint{Concentration: x, Signal: oobGen(x)})
	}
	fitOOB := FitStandardCurve(oob, StandardCurve4PL)
	if fitOOB.Converged && (!fitOOB.AmbiguousFit || len(fitOOB.FitWarnings) == 0) {
		t.Fatalf("expected AmbiguousFit & FitWarnings for out-of-range EC50, got %+v", fitOOB)
	}
}
