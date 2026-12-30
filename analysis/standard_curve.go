package analysis

import (
	"fmt"
	"math"
	"sort"
)

// StandardCurveModel selects the calibration model.
type StandardCurveModel string

const (
	StandardCurveOLS    StandardCurveModel = "ols"
	StandardCurveWLS1X  StandardCurveModel = "wls_1_x"
	StandardCurveWLS1X2 StandardCurveModel = "wls_1_x2"
	StandardCurve4PL    StandardCurveModel = "4pl"
)

// StandardPoint is one calibration standard.
type StandardPoint struct {
	Concentration float64
	Signal        float64
	Excluded      bool
}

// CurveSample is one evaluated (X, Y) point along a fitted curve for smooth rendering.
type CurveSample struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// ReplicateCV summarizes technical replicates sharing the same nominal concentration.
type ReplicateCV struct {
	Conc  float64 `json:"conc"`
	N     int     `json:"n"`
	Mean  float64 `json:"mean"`
	SD    float64 `json:"sd"`
	CVPct float64 `json:"cv_pct"`
}

// StandardCurveFitResult holds a fit. Residuals, BackCalculated and
// RelativeErrorsPct are aligned with the non-excluded finite points
// used for fitting, in input order.
type StandardCurveFitResult struct {
	Model             StandardCurveModel
	Converged         bool
	ErrorMsg          string
	Slope             float64
	Intercept         float64
	Top               float64
	Bottom            float64
	EC50              float64
	HillSlope         float64
	R2                 float64
	RMSE               float64
	CalibrationMin     float64
	CalibrationMax     float64
	HasAcceptedRange   bool
	AcceptedMin        float64
	AcceptedMax        float64
	AcceptedPointCount int
	LLOQ               float64
	ULOQ               float64
	Residuals          []float64
	BackCalculated     []float64
	RelativeErrorsPct  []float64
	CurveSamples       []CurveSample
	ReplicateCVs       []ReplicateCV
	AmbiguousFit       bool
	FitWarnings        []string
}

// UnknownSampleInput is a diluted unknown to back-calculate.
type UnknownSampleInput struct {
	SampleID       string
	Signal         float64
	DilutionFactor float64
}

// UnknownSampleResult: RangeFlag is "ok", "<LLOQ", ">ULOQ",
// "out_of_domain", or "not_converged". Nil concentrations mean no
// trustworthy back-calculation.
type UnknownSampleResult struct {
	SampleID       string
	Signal         float64
	DilutionFactor float64
	UndilutedConc  *float64
	StockConc      *float64
	RangeFlag      string
}

func scFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// predict4PL evaluates Bottom + (Top-Bottom)/(1+(x/EC50)^Hill).
func predict4PL(bottom, top, ec50, hill, x float64) float64 {
	if x == 0 {
		if hill > 0 {
			return top
		}
		if hill < 0 {
			return bottom
		}
		return (bottom + top) * 0.5
	}
	return bottom + (top-bottom)/(1+math.Pow(x/ec50, hill))
}

type plParams struct{ bottom, top, ec50, hill float64 }

// fit4PLInternal fits 4PL by Levenberg-Marquardt on internal params
// [Bottom, Top, logEC50, Hill]. xs must be >=0 finite, ys finite.
func fit4PLInternal(xs, ys []float64) (plParams, bool, string) {
	distinct := map[float64]bool{}
	minY, maxY := ys[0], ys[0]
	for i, x := range xs {
		distinct[x] = true
		if ys[i] < minY {
			minY = ys[i]
		}
		if ys[i] > maxY {
			maxY = ys[i]
		}
	}
	if len(distinct) < 4 {
		return plParams{}, false, "4PL requires >= 4 distinct concentrations"
	}
	if maxY == minY {
		return plParams{}, false, "zero signal variance: cannot fit 4PL"
	}
	sorted := append([]float64(nil), xs...)
	sort.Float64s(sorted)
	pos := []float64{}
	for _, x := range sorted {
		if x > 0 {
			pos = append(pos, x)
		}
	}
	if len(pos) == 0 {
		return plParams{}, false, "4PL requires positive concentrations"
	}
	med := pos[len(pos)/2]
	// Trend by comparing mean y at lowest vs highest x third.
	// Determine direction via correlation of y with log(x) sign shortcut:
	// use y at min-x point vs max-x point (first seen).
	loX, hiX := xs[0], xs[0]
	loY, hiY := ys[0], ys[0]
	for i, x := range xs {
		if x < loX {
			loX, loY = x, ys[i]
		}
		if x > hiX {
			hiX, hiY = x, ys[i]
		}
	}
	p := []float64{minY, maxY, math.Log(med), 1}
	if hiY < loY { // decreasing: Top=maxY asymptote at low x (hill > 0)
		p[0], p[1], p[3] = minY, maxY, 1
	} else { // increasing: Bottom=minY asymptote at low x, Top=maxY at high x (hill < 0)
		p[0], p[1], p[3] = minY, maxY, -1
	}
	p, ok := lm4PL(p, xs, ys)
	if !ok {
		return plParams{}, false, "4PL did not converge"
	}
	out := plParams{bottom: p[0], top: p[1], ec50: math.Exp(p[2]), hill: p[3]}
	if !scFinite(out.ec50) || out.ec50 <= 0 || !scFinite(out.hill) || out.hill == 0 {
		return plParams{}, false, "4PL did not converge to finite EC50/HillSlope"
	}
	return out, true, ""
}

func plPred(p []float64, x float64) float64 {
	return predict4PL(p[0], p[1], math.Exp(p[2]), p[3], x)
}

func plSSE(p []float64, xs, ys []float64) float64 {
	s := 0.0
	for i, x := range xs {
		r := ys[i] - plPred(p, x)
		if math.IsNaN(r) || math.IsInf(r, 0) {
			return math.Inf(1)
		}
		s += r * r
	}
	return s
}

// lm4PL: damped Gauss-Newton with numeric Jacobian.
func lm4PL(p []float64, xs, ys []float64) ([]float64, bool) {
	lambda := 1e-3
	cur := plSSE(p, xs, ys)
	if math.IsInf(cur, 0) || math.IsNaN(cur) {
		return p, false
	}
	for iter := 0; iter < 500; iter++ {
		// Jacobian by central differences.
		jac := make([][]float64, len(xs))
		res := make([]float64, len(xs))
		for i, x := range xs {
			jac[i] = make([]float64, 4)
			res[i] = ys[i] - plPred(p, x)
		}
		for k := 0; k < 4; k++ {
			h := 1e-6 * math.Max(1, math.Abs(p[k]))
			up := append([]float64(nil), p...)
			dn := append([]float64(nil), p...)
			up[k] += h
			dn[k] -= h
			for i, x := range xs {
				jac[i][k] = (plPred(up, x) - plPred(dn, x)) / (2 * h)
			}
		}
		// Normal equations (J^T J + lambda diag) delta = J^T res.
		a := make([][]float64, 4)
		b := make([]float64, 4)
		for k := 0; k < 4; k++ {
			a[k] = make([]float64, 4)
			for j := 0; j < 4; j++ {
				s := 0.0
				for i := range xs {
					s += jac[i][k] * jac[i][j]
				}
				a[k][j] = s
			}
			s := 0.0
			for i := range xs {
				s += jac[i][k] * res[i]
			}
			b[k] = s
			a[k][k] += lambda * math.Max(a[k][k], 1e-12)
		}
		delta, ok := solveLinear(a, b)
		if !ok {
			lambda *= 10
			continue
		}
		next := make([]float64, 4)
		for k := range p {
			next[k] = p[k] + delta[k]
		}
		nSSE := plSSE(next, xs, ys)
		if nSSE < cur {
			rel := (cur - nSSE) / math.Max(cur, 1e-300)
			p, cur = next, nSSE
			lambda = math.Max(lambda/10, 1e-12)
			if rel < 1e-12 {
				return p, true
			}
		} else {
			lambda *= 10
			if lambda > 1e12 {
				// Accept if fit is essentially exact already.
				if cur <= 1e-18 {
					return p, true
				}
				break
			}
		}
	}
	// Converged if residuals are tiny relative to signal scale.
	scale := 0.0
	for _, y := range ys {
		scale += y * y
	}
	if scale > 0 && cur/scale < 1e-10 {
		return p, true
	}
	// Also accept a stable LM endpoint whose SSE stopped improving:
	// treat small gradient-equivalent via rel check on last accepted step.
	return p, cur/scale < 1e-6
}

func solveLinear(a [][]float64, b []float64) ([]float64, bool) {
	n := len(b)
	m := make([][]float64, n)
	for i := range m {
		m[i] = append(append([]float64(nil), a[i]...), b[i])
	}
	for c := 0; c < n; c++ {
		piv := c
		for r := c + 1; r < n; r++ {
			if math.Abs(m[r][c]) > math.Abs(m[piv][c]) {
				piv = r
			}
		}
		if math.Abs(m[piv][c]) < 1e-300 {
			return nil, false
		}
		m[c], m[piv] = m[piv], m[c]
		for r := 0; r < n; r++ {
			if r == c {
				continue
			}
			f := m[r][c] / m[c][c]
			for k := c; k <= n; k++ {
				m[r][k] -= f * m[c][k]
			}
		}
	}
	out := make([]float64, n)
	for i := range out {
		out[i] = m[i][n] / m[i][i]
		if !scFinite(out[i]) {
			return nil, false
		}
	}
	return out, true
}

func finalizeFit(fit *StandardCurveFitResult, xs, ys []float64, predict func(float64) float64, invert func(float64) float64) {
	meanY := 0.0
	for _, y := range ys {
		meanY += y
	}
	meanY /= float64(len(ys))
	ssRes, ssTot := 0.0, 0.0
	for i, x := range xs {
		pred := predict(x)
		r := ys[i] - pred
		fit.Residuals = append(fit.Residuals, r)
		bc := invert(ys[i])
		fit.BackCalculated = append(fit.BackCalculated, bc)
		if x != 0 && scFinite(bc) {
			fit.RelativeErrorsPct = append(fit.RelativeErrorsPct, (bc-x)/x*100)
		} else {
			fit.RelativeErrorsPct = append(fit.RelativeErrorsPct, math.NaN())
		}
		ssRes += r * r
		ssTot += (ys[i] - meanY) * (ys[i] - meanY)
	}
	if ssTot > 0 {
		fit.R2 = 1 - ssRes/ssTot
	}
	fit.RMSE = math.Sqrt(ssRes / float64(len(xs)))
	// Calibration range vs recovery-accepted calibration range (80-120% back-calculated recovery).
	// Never fabricate an accepted range when zero positive standards pass recovery.
	lo, hi, acceptedN := 0.0, 0.0, 0
	minP, maxP, hasP := 0.0, 0.0, false
	for i, x := range xs {
		if x > 0 {
			if !hasP || x < minP {
				minP = x
			}
			if !hasP || x > maxP {
				maxP = x
			}
			hasP = true
		}
		bc := fit.BackCalculated[i]
		if x > 0 && scFinite(bc) && bc >= 0.8*x && bc <= 1.2*x {
			if acceptedN == 0 || x < lo {
				lo = x
			}
			if acceptedN == 0 || x > hi {
				hi = x
			}
			acceptedN++
		}
	}
	if hasP {
		fit.CalibrationMin, fit.CalibrationMax = minP, maxP
	}
	if acceptedN > 0 {
		fit.HasAcceptedRange = true
		fit.AcceptedMin, fit.AcceptedMax = lo, hi
		fit.AcceptedPointCount = acceptedN
		fit.LLOQ, fit.ULOQ = lo, hi
	} else {
		fit.HasAcceptedRange = false
		fit.AcceptedMin, fit.AcceptedMax = 0, 0
		fit.AcceptedPointCount = 0
		fit.LLOQ, fit.ULOQ = 0, 0
	}

	// Replicate CV summary for concentrations with >= 2 included standards.
	byConc := map[float64][]float64{}
	var concs []float64
	minX, maxX := xs[0], xs[0]
	minY, maxY := ys[0], ys[0]
	for i, x := range xs {
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if ys[i] < minY {
			minY = ys[i]
		}
		if ys[i] > maxY {
			maxY = ys[i]
		}
		if _, ok := byConc[x]; !ok {
			concs = append(concs, x)
		}
		byConc[x] = append(byConc[x], ys[i])
	}
	sort.Float64s(concs)
	for _, c := range concs {
		vals := byConc[c]
		if len(vals) < 2 {
			continue
		}
		m := mean(vals)
		sd := sampleSD(vals)
		cvPct := 0.0
		if m != 0 && scFinite(sd) {
			cvPct = math.Abs(sd/m) * 100
		}
		fit.ReplicateCVs = append(fit.ReplicateCVs, ReplicateCV{
			Conc: c, N: len(vals), Mean: m, SD: sd, CVPct: cvPct,
		})
	}

	// Dense fitted curve samples (80 points: log-spaced for 4PL, linear-spaced for OLS/WLS).
	const nSamples = 80
	if fit.Model == StandardCurve4PL {
		if hasP && maxP > minP {
			fit.CurveSamples = sampleCurveLog(minP, maxP, nSamples, predict)
		}
		// Prism-grade honesty flags for 4PL curve ambiguity.
		span := math.Abs(fit.Top - fit.Bottom)
		obsSpan := maxY - minY
		maxAbsAsym := math.Max(math.Abs(fit.Top), math.Abs(fit.Bottom))
		if span <= 1e-9 || (maxAbsAsym > 0 && span < 0.05*maxAbsAsym) {
			fit.AmbiguousFit = true
			fit.FitWarnings = append(fit.FitWarnings, "4PL top/bottom span is degenerate or nearly flat; fit may be ambiguous")
		} else if obsSpan > 0 && span > 10*obsSpan {
			fit.AmbiguousFit = true
			fit.FitWarnings = append(fit.FitWarnings, fmt.Sprintf("4PL fitted span (%.4g) greatly exceeds observed signal range (%.4g); asymptotes poorly constrained", span, obsSpan))
		}
		if hasP && (fit.EC50 < minP || fit.EC50 > maxP) {
			fit.AmbiguousFit = true
			fit.FitWarnings = append(fit.FitWarnings, fmt.Sprintf("4PL EC50 (%.4g) lies outside calibration range [%.4g, %.4g]; curve fit may be ambiguous", fit.EC50, minP, maxP))
		}
		if math.Abs(fit.HillSlope) > 5 {
			fit.AmbiguousFit = true
			fit.FitWarnings = append(fit.FitWarnings, fmt.Sprintf("4PL |HillSlope| (%.4g) > 5; transition is very steep and fit may be ambiguous", math.Abs(fit.HillSlope)))
		}
	} else if maxX > minX {
		fit.CurveSamples = sampleCurveLinear(minX, maxX, nSamples, predict)
	}
}

func sampleCurveLinear(minX, maxX float64, n int, predict func(float64) float64) []CurveSample {
	if n < 2 || maxX <= minX || !scFinite(minX) || !scFinite(maxX) {
		return nil
	}
	out := make([]CurveSample, 0, n)
	step := (maxX - minX) / float64(n-1)
	for i := 0; i < n; i++ {
		x := minX + step*float64(i)
		if i == n-1 {
			x = maxX
		}
		y := predict(x)
		if scFinite(x) && scFinite(y) {
			out = append(out, CurveSample{X: x, Y: y})
		}
	}
	return out
}

func sampleCurveLog(minPosX, maxPosX float64, n int, predict func(float64) float64) []CurveSample {
	if n < 2 || minPosX <= 0 || maxPosX <= minPosX || !scFinite(minPosX) || !scFinite(maxPosX) {
		return nil
	}
	out := make([]CurveSample, 0, n)
	logMin := math.Log(minPosX)
	logMax := math.Log(maxPosX)
	step := (logMax - logMin) / float64(n-1)
	for i := 0; i < n; i++ {
		x := math.Exp(logMin + step*float64(i))
		if i == 0 {
			x = minPosX
		} else if i == n-1 {
			x = maxPosX
		}
		y := predict(x)
		if scFinite(x) && scFinite(y) {
			out = append(out, CurveSample{X: x, Y: y})
		}
	}
	return out
}

func invert4PL(fit StandardCurveFitResult, y float64) float64 {
	if fit.HillSlope == 0 || fit.EC50 <= 0 || fit.Top == fit.Bottom {
		return math.NaN()
	}
	frac := (y - fit.Bottom) / (fit.Top - fit.Bottom)
	if frac <= 0 || frac >= 1 {
		return math.NaN()
	}
	ratio := 1/frac - 1
	if ratio <= 0 {
		return math.NaN()
	}
	return fit.EC50 * math.Pow(ratio, 1/fit.HillSlope)
}

// Predict evaluates the fitted calibration model at concentration x.
// Returns NaN if the model did not converge or x is outside the model domain.
func (f StandardCurveFitResult) Predict(x float64) float64 {
	if !f.Converged || !scFinite(x) {
		return math.NaN()
	}
	switch f.Model {
	case StandardCurveOLS, StandardCurveWLS1X, StandardCurveWLS1X2:
		y := f.Slope*x + f.Intercept
		if !scFinite(y) {
			return math.NaN()
		}
		return y
	case StandardCurve4PL:
		if x < 0 || f.EC50 <= 0 || f.HillSlope == 0 {
			return math.NaN()
		}
		y := predict4PL(f.Bottom, f.Top, f.EC50, f.HillSlope, x)
		if !scFinite(y) {
			return math.NaN()
		}
		return y
	default:
		return math.NaN()
	}
}

// ResidualsAligned returns y_obs - y_hat for EVERY input point in order, including excluded
// outliers, so residual audit plots stay aligned with the full standard point list.
func (f StandardCurveFitResult) ResidualsAligned(points []StandardPoint) []float64 {
	out := make([]float64, len(points))
	for i, p := range points {
		if !f.Converged || !scFinite(p.Concentration) || !scFinite(p.Signal) {
			out[i] = math.NaN()
			continue
		}
		pred := f.Predict(p.Concentration)
		if !scFinite(pred) {
			out[i] = math.NaN()
			continue
		}
		out[i] = p.Signal - pred
	}
	return out
}

// FitStandardCurve fits OLS, weighted OLS (w=1/x or 1/x^2, x>0 only),
// or 4PL. Degenerate inputs return Converged=false with ErrorMsg.
func FitStandardCurve(points []StandardPoint, model StandardCurveModel) StandardCurveFitResult {
	fit := StandardCurveFitResult{Model: model}
	fail := func(msg string) StandardCurveFitResult {
		fit.Converged = false
		fit.ErrorMsg = msg
		return fit
	}
	var xs, ys []float64
	for _, p := range points {
		if p.Excluded || !scFinite(p.Concentration) || !scFinite(p.Signal) {
			continue
		}
		if model == StandardCurveWLS1X || model == StandardCurveWLS1X2 {
			if p.Concentration <= 0 {
				continue
			}
		}
		if model == StandardCurve4PL && p.Concentration < 0 {
			continue
		}
		xs = append(xs, p.Concentration)
		ys = append(ys, p.Signal)
	}
	if len(xs) < 2 {
		return fail(fmt.Sprintf("need >= 2 usable points for model %q, got %d", model, len(xs)))
	}
	// Zero signal variance guard.
	same := true
	for _, y := range ys[1:] {
		if y != ys[0] {
			same = false
		}
	}
	if same {
		return fail("zero signal variance: cannot fit standard curve")
	}
	switch model {
	case StandardCurveOLS, StandardCurveWLS1X, StandardCurveWLS1X2:
		w := make([]float64, len(xs))
		for i, x := range xs {
			switch model {
			case StandardCurveWLS1X:
				w[i] = 1 / x
			case StandardCurveWLS1X2:
				w[i] = 1 / (x * x)
			default:
				w[i] = 1
			}
		}
		sw, sx, sy, sxx, sxy := 0.0, 0.0, 0.0, 0.0, 0.0
		for i := range xs {
			sw += w[i]
			sx += w[i] * xs[i]
			sy += w[i] * ys[i]
			sxx += w[i] * xs[i] * xs[i]
			sxy += w[i] * xs[i] * ys[i]
		}
		den := sw*sxx - sx*sx
		if den == 0 || !scFinite(den) {
			return fail("zero concentration variance: cannot fit linear model")
		}
		fit.Slope = (sw*sxy - sx*sy) / den
		fit.Intercept = (sy - fit.Slope*sx) / sw
		if fit.Slope == 0 || !scFinite(fit.Slope) || !scFinite(fit.Intercept) {
			return fail("degenerate linear fit (zero/non-finite slope)")
		}
		fit.Converged = true
		finalizeFit(&fit, xs, ys,
			func(x float64) float64 { return fit.Intercept + fit.Slope*x },
			func(y float64) float64 { return (y - fit.Intercept) / fit.Slope })
		return fit
	case StandardCurve4PL:
		prm, ok, msg := fit4PLInternal(xs, ys)
		if !ok {
			return fail(msg)
		}
		fit.Bottom, fit.Top, fit.EC50, fit.HillSlope = prm.bottom, prm.top, prm.ec50, prm.hill
		fit.Converged = true
		finalizeFit(&fit, xs, ys,
			func(x float64) float64 { return predict4PL(prm.bottom, prm.top, prm.ec50, prm.hill, x) },
			func(y float64) float64 { return invert4PL(fit, y) })
		return fit
	default:
		return fail(fmt.Sprintf("unknown StandardCurveModel %q (want ols, wls_1_x, wls_1_x2, or 4pl)", model))
	}
}

// BackCalculateUnknowns inverts the fit for each unknown.
// DilutionFactor==0 defaults to 1; <0 or non-finite is out_of_domain.
func BackCalculateUnknowns(fit StandardCurveFitResult, unknowns []UnknownSampleInput) []UnknownSampleResult {
	out := make([]UnknownSampleResult, 0, len(unknowns))
	for _, u := range unknowns {
		df := u.DilutionFactor
		if df == 0 {
			df = 1
		}
		r := UnknownSampleResult{SampleID: u.SampleID, Signal: u.Signal, DilutionFactor: df}
		if !fit.Converged {
			r.RangeFlag = "not_converged"
			out = append(out, r)
			continue
		}
		// Reject back-calculation claims when a curve was fitted without any recovery-accepted range.
		if !fit.HasAcceptedRange && (fit.CalibrationMax > 0 || (fit.LLOQ == 0 && fit.ULOQ == 0)) {
			r.RangeFlag = "no_accepted_range"
			out = append(out, r)
			continue
		}
		if df < 0 || !scFinite(df) || !scFinite(u.Signal) {
			r.RangeFlag = "out_of_domain"
			out = append(out, r)
			continue
		}
		var conc float64
		if fit.Model == StandardCurve4PL {
			conc = invert4PL(fit, u.Signal)
			if !scFinite(conc) {
				r.RangeFlag = "out_of_domain"
				out = append(out, r)
				continue
			}
		} else {
			if fit.Slope == 0 {
				r.RangeFlag = "not_converged"
				out = append(out, r)
				continue
			}
			conc = (u.Signal - fit.Intercept) / fit.Slope
			if !scFinite(conc) {
				r.RangeFlag = "out_of_domain"
				out = append(out, r)
				continue
			}
		}
		c := conc
		s := conc * df
		r.UndilutedConc = &c
		r.StockConc = &s
		lo, hi := fit.AcceptedMin, fit.AcceptedMax
		if lo == 0 && hi == 0 {
			lo, hi = fit.LLOQ, fit.ULOQ
		}
		switch {
		case lo > 0 && conc < lo:
			r.RangeFlag = "<LLOQ"
		case hi > 0 && conc > hi:
			r.RangeFlag = ">ULOQ"
		default:
			r.RangeFlag = "ok"
		}
		out = append(out, r)
	}
	return out
}
