package analysis

import (
	"fmt"
	"math"
)

// AssayQCResult summarizes assay window quality using Zhang's Z'-factor,
// signal-to-background (S/B), signal-to-noise (S/N), and SSMD.
type AssayQCResult struct {
	ZPrime             float64  `json:"z_prime"`
	ZPrimeGrade        string   `json:"z_prime_grade"` // "excellent" | "marginal" | "unusable"
	SignalToBackground *float64 `json:"signal_to_background,omitempty"`
	SignalToNoise      *float64 `json:"signal_to_noise,omitempty"`
	SSMD               float64  `json:"ssmd"`
	PosN               int      `json:"pos_n"`
	NegN               int      `json:"neg_n"`
	PosMean            float64  `json:"pos_mean"`
	PosSD              float64  `json:"pos_sd"`
	NegMean            float64  `json:"neg_mean"`
	NegSD              float64  `json:"neg_sd"`
	Warnings           []string `json:"warnings,omitempty"`
}

// ComputeAssayQC evaluates assay window QC metrics from explicit positive and negative control replicates.
// No values are imputed or guessed: requires len >= 2 per control group, all finite values, and |mean_p - mean_n| > 0.
func ComputeAssayQC(posVals, negVals []float64) (AssayQCResult, error) {
	if len(posVals) < 2 || len(negVals) < 2 {
		return AssayQCResult{}, fmt.Errorf("assay QC requires >= 2 positive and >= 2 negative control values (got pos=%d, neg=%d)", len(posVals), len(negVals))
	}
	for i, v := range posVals {
		if !scFinite(v) {
			return AssayQCResult{}, fmt.Errorf("assay QC: non-finite positive control value at index %d", i)
		}
	}
	for i, v := range negVals {
		if !scFinite(v) {
			return AssayQCResult{}, fmt.Errorf("assay QC: non-finite negative control value at index %d", i)
		}
	}

	posMean := mean(posVals)
	posSD := sampleSD(posVals)
	negMean := mean(negVals)
	negSD := sampleSD(negVals)
	diff := math.Abs(posMean - negMean)
	if diff == 0 || !scFinite(diff) {
		return AssayQCResult{}, fmt.Errorf("assay QC: zero separation between positive and negative controls (|mean_p - mean_n| == 0)")
	}

	zPrime := 1.0 - 3.0*(posSD+negSD)/diff
	grade := "unusable"
	switch {
	case zPrime >= 0.5:
		grade = "excellent"
	case zPrime > 0:
		grade = "marginal"
	}

	res := AssayQCResult{
		ZPrime:      zPrime,
		ZPrimeGrade: grade,
		PosN:        len(posVals),
		NegN:        len(negVals),
		PosMean:     posMean,
		PosSD:       posSD,
		NegMean:     negMean,
		NegSD:       negSD,
	}

	if len(posVals) < 3 || len(negVals) < 3 {
		res.Warnings = append(res.Warnings, "control replicate count n < 3; Z' estimate may be unstable")
	}

	hi := math.Max(posMean, negMean)
	lo := math.Min(posMean, negMean)
	if lo > 0 {
		sb := hi / lo
		res.SignalToBackground = &sb
	} else {
		res.Warnings = append(res.Warnings, "lower control mean <= 0; S/B omitted")
	}

	sLow := negSD
	if posMean < negMean {
		sLow = posSD
	}
	if sLow > 0 {
		sn := diff / sLow
		res.SignalToNoise = &sn
	} else {
		res.Warnings = append(res.Warnings, "lower control SD == 0; S/N omitted")
	}

	pooledSD := math.Sqrt(posSD*posSD + negSD*negSD)
	if pooledSD > 0 {
		res.SSMD = (posMean - negMean) / pooledSD
	} else {
		res.Warnings = append(res.Warnings, "zero pooled SD; SSMD undefined (set to 0)")
	}

	return res, nil
}
