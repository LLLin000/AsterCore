package analysis

import (
	"fmt"
	"math"
	"sort"
)

// DosePoint is one replicate observation.
type DosePoint struct {
	Dose      float64
	Response  float64
	Group     string
	Replicate int
	Excluded  bool
}

// DoseResponseSummaryPoint aggregates replicates at one dose.
type DoseResponseSummaryPoint struct {
	Dose           float64
	N              int
	Mean           float64
	SD             float64
	SEM            float64
	FittedResponse *float64
}

// DoseResponseResult holds aggregate + 4PL fit (never fabricated).
type DoseResponseResult struct {
	Group             string
	Converged         bool
	ConvergenceError  string
	IC50              *float64
	IC50Type          string // "relative"
	ExtrapolatedIC50  bool
	IncompletePlateau bool
	AmbiguousFit      bool
	Bottom            float64
	Top               float64
	HillSlope         float64
	R2                float64
	MinDose           float64
	MaxDose           float64
	Residuals         []float64
	Summary           []DoseResponseSummaryPoint
	CurveSamples      []CurveSample
	Warnings          []string
}

// TimeSeriesPoint is one kinetic observation.
type TimeSeriesPoint struct {
	Group    string
	Time     float64
	TimeUnit string
	Value    float64
	Excluded bool
}

// TimeSeriesSummaryPoint aggregates replicates at one (Group, Time).
type TimeSeriesSummaryPoint struct {
	Group    string
	Time     float64
	TimeUnit string
	N        int
	Mean     float64
	SD       float64
	SEM      float64
}

func drSEM(sd float64, n int) float64 {
	if n < 2 {
		return 0
	}
	return sd / math.Sqrt(float64(n))
}

// AnalyzeDoseResponse aggregates replicates per dose and fits 4PL
// only with >=4 distinct positive doses and a >=20% dynamic range
// (range of dose means relative to largest absolute dose mean).
// Otherwise Converged=false, IC50=nil, ConvergenceError set.
func AnalyzeDoseResponse(points []DosePoint, group string) DoseResponseResult {
	res := DoseResponseResult{Group: group, IC50Type: "relative"}
	byDose := map[float64][]float64{}
	var doses []float64
	var fitX, fitY []float64
	for _, p := range points {
		if group != "" && p.Group != "" && p.Group != group {
			continue
		}
		if p.Excluded || !scFinite(p.Dose) || !scFinite(p.Response) {
			continue
		}
		if _, ok := byDose[p.Dose]; !ok {
			doses = append(doses, p.Dose)
		}
		byDose[p.Dose] = append(byDose[p.Dose], p.Response)
		if p.Dose > 0 {
			fitX = append(fitX, p.Dose)
			fitY = append(fitY, p.Response)
		}
	}
	sort.Float64s(doses)
	for _, d := range doses {
		vals := byDose[d]
		sd := sampleSD(vals)
		res.Summary = append(res.Summary, DoseResponseSummaryPoint{
			Dose: d, N: len(vals), Mean: mean(vals), SD: sd, SEM: drSEM(sd, len(vals)),
		})
	}
	fail := func(msg string) DoseResponseResult {
		res.Converged = false
		res.IC50 = nil
		res.ConvergenceError = msg
		res.Warnings = append(res.Warnings, msg)
		return res
	}
	distinctPos := 0
	maxAbsMean := 0.0
	minMean, maxMean := math.Inf(1), math.Inf(-1)
	minPosDose, maxPosDose := math.Inf(1), 0.0
	for _, s := range res.Summary {
		if s.Dose > 0 {
			distinctPos++
			if s.Dose < minPosDose {
				minPosDose = s.Dose
			}
			if s.Dose > maxPosDose {
				maxPosDose = s.Dose
			}
		}
		if math.Abs(s.Mean) > maxAbsMean {
			maxAbsMean = math.Abs(s.Mean)
		}
		if s.Mean < minMean {
			minMean = s.Mean
		}
		if s.Mean > maxMean {
			maxMean = s.Mean
		}
	}
	if distinctPos > 0 {
		res.MinDose = minPosDose
		res.MaxDose = maxPosDose
	}
	if distinctPos < 4 {
		return fail(fmt.Sprintf("insufficient doses: need >= 4 distinct positive doses, got %d", distinctPos))
	}
	if len(res.Summary) == 0 || maxAbsMean == 0 || (maxMean-minMean) < 0.20*maxAbsMean {
		return fail("flat/constant response: dynamic range < 20% of largest mean, IC50 not estimable")
	}
	prm, ok, msg := fit4PLInternal(fitX, fitY)
	if !ok {
		return fail(msg)
	}
	if prm.ec50 < minPosDose || prm.ec50 > maxPosDose {
		res.ExtrapolatedIC50 = true
		res.AmbiguousFit = true
		return fail(fmt.Sprintf("IC50 (%.4g) outside tested dose range [%.4g, %.4g]: not reliably identifiable", prm.ec50, minPosDose, maxPosDose))
	}
	res.Converged = true
	res.Bottom, res.Top, res.HillSlope = prm.bottom, prm.top, prm.hill
	ic50 := prm.ec50
	res.IC50 = &ic50
	// Dense log-spaced curve samples (100 points across [minPosDose, maxPosDose]).
	res.CurveSamples = sampleCurveLog(minPosDose, maxPosDose, 100, func(x float64) float64 {
		return predict4PL(prm.bottom, prm.top, prm.ec50, prm.hill, x)
	})
	// Prism-grade honesty flags: incomplete plateau and ambiguous fit checks.
	span := math.Abs(prm.top - prm.bottom)
	obsSpan := maxMean - minMean
	maxAbsAsym := math.Max(math.Abs(prm.top), math.Abs(prm.bottom))
	var lowPosMean, highPosMean float64
	gotLowPos := false
	for _, s := range res.Summary {
		if s.Dose <= 0 {
			continue
		}
		if !gotLowPos {
			lowPosMean = s.Mean
			gotLowPos = true
		}
		highPosMean = s.Mean
	}
	if span > 0 && gotLowPos {
		lowAsym, highAsym := prm.top, prm.bottom
		if prm.hill < 0 {
			lowAsym, highAsym = prm.bottom, prm.top
		}
		lowGap := math.Abs(lowPosMean-lowAsym) / span
		highGap := math.Abs(highPosMean-highAsym) / span
		if lowGap > 0.15 || highGap > 0.15 {
			res.IncompletePlateau = true
			res.Warnings = append(res.Warnings, fmt.Sprintf("incomplete plateau: lowest-dose gap %.1f%% / highest-dose gap %.1f%% from fitted asymptotes (>15%%)", lowGap*100, highGap*100))
		}
	}
	if math.Abs(prm.hill) > 5 {
		res.AmbiguousFit = true
		res.Warnings = append(res.Warnings, fmt.Sprintf("ambiguous fit: |HillSlope| (%.4g) > 5 indicates overly steep transition", math.Abs(prm.hill)))
	}
	if span <= 1e-9 || (maxAbsAsym > 0 && span < 0.05*maxAbsAsym) {
		res.AmbiguousFit = true
		res.Warnings = append(res.Warnings, "ambiguous fit: flat or degenerate Top/Bottom span")
	} else if obsSpan > 0 && span > 10*obsSpan {
		res.AmbiguousFit = true
		res.Warnings = append(res.Warnings, fmt.Sprintf("ambiguous fit: fitted span (%.4g) greatly exceeds observed range (%.4g)", span, obsSpan))
	}
	// R2 and residuals on individual points + fitted responses on summary.
	meanY := mean(fitY)
	ssRes, ssTot := 0.0, 0.0
	res.Residuals = make([]float64, len(fitX))
	for i, x := range fitX {
		r := fitY[i] - predict4PL(prm.bottom, prm.top, prm.ec50, prm.hill, x)
		res.Residuals[i] = r
		ssRes += r * r
		ssTot += (fitY[i] - meanY) * (fitY[i] - meanY)
	}
	if ssTot > 0 {
		res.R2 = 1 - ssRes/ssTot
	}
	for i := range res.Summary {
		fr := predict4PL(prm.bottom, prm.top, prm.ec50, prm.hill, res.Summary[i].Dose)
		res.Summary[i].FittedResponse = &fr
	}
	return res
}

// AggregateTimeSeries groups by (Group, Time, TimeUnit), sorts by
// (Group, Time, TimeUnit), and computes exact Mean/SD/SEM.
func AggregateTimeSeries(points []TimeSeriesPoint) []TimeSeriesSummaryPoint {
	type key struct {
		group, unit string
		time        float64
	}
	byKey := map[key][]float64{}
	var keys []key
	for _, p := range points {
		if p.Excluded || !scFinite(p.Time) || !scFinite(p.Value) {
			continue
		}
		k := key{group: p.Group, unit: p.TimeUnit, time: p.Time}
		if _, ok := byKey[k]; !ok {
			keys = append(keys, k)
		}
		byKey[k] = append(byKey[k], p.Value)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].group != keys[j].group {
			return keys[i].group < keys[j].group
		}
		if keys[i].time != keys[j].time {
			return keys[i].time < keys[j].time
		}
		return keys[i].unit < keys[j].unit
	})
	out := make([]TimeSeriesSummaryPoint, 0, len(keys))
	for _, k := range keys {
		vals := byKey[k]
		sd := sampleSD(vals)
		out = append(out, TimeSeriesSummaryPoint{
			Group: k.group, Time: k.time, TimeUnit: k.unit,
			N: len(vals), Mean: mean(vals), SD: sd, SEM: drSEM(sd, len(vals)),
		})
	}
	return out
}
