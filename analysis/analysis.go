// Package analysis contains pure projections over recorded assay cells.
package analysis

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

// CellStatus preserves the distinction between absent, invalid, and undetected data.
type CellStatus string

const (
	Raw        CellStatus = "raw"
	Missing    CellStatus = "missing"
	Invalid    CellStatus = "invalid"
	Undetected CellStatus = "undetected"
	Excluded   CellStatus = "excluded"
)

// Cell is an immutable input value. A nil Value is never interpreted as zero.
type Cell struct {
	PlateID       string
	SampleLinkage string
	Group         string
	SampleID      string
	Gene          string
	Replicate     int
	Value         *float64
	Status        CellStatus
}

// ExperimentalUnitStat holds replicate-aggregated statistics for one independent experimental unit.
type ExperimentalUnitStat struct {
	SampleID       string
	PlateID        string
	ReplicateCount int
	Mean           float64
	SD             float64
	CV             float64
	SDEstimable    bool
	CVEstimable    bool
	Values         []float64
}

// CCK8Options configures experimental-unit aggregation, blank subtraction, and cross-plate linkage.
type CCK8Options struct {
	SampleLinkage     string   // "" | "shared_units" | "independent_units"
	BlankMode         string   // "" | "none" | "already_subtracted" | "group" | "fixed_value"
	BlankGroup        string   // required when BlankMode == "group"
	BlankValue        *float64 // required when BlankMode == "fixed_value"
	NormalizationMode string   // "" | "ratio_to_control" | "blank_subtracted_viability"
}

type Provenance struct {
	BatchID string
	EventID string
}

type CCK8Group struct {
	Group            string
	N                int
	UnitN            int
	WellN            int
	Missing          int
	Invalid          int
	Undetected       int
	Excluded         int
	Mean             float64
	SD               float64
	SDEstimable      bool
	WellMean         float64
	WellSD           float64
	WellSDEstimable  bool
	CorrectedMean    *float64
	RelativeActivity float64
	Units            []ExperimentalUnitStat
}

type CCK8Result struct {
	Provenance
	ControlGroup      string
	PlateIDs          []string
	AggregationLevel  string // "experimental_unit" | "well_fallback"
	BlankMode         string
	BlankGroup        string
	BlankMean         *float64
	NormalizationMode string
	ControlMean       float64
	Groups            []CCK8Group
}

// AnalyzeCCK8 computes sample SD (n-1) and each group's mean/control-mean.
// Missing, invalid, undetected, excluded, and non-finite cells are excluded from statistics.
// When observations span 2+ distinct PlateIDs without confirmed SampleLinkage
// ("shared_units" or "independent_units"), AnalyzeCCK8 rejects unconfirmed cross-plate pooling.
func AnalyzeCCK8(cells []Cell, controlGroup string, source Provenance) (CCK8Result, error) {
	return AnalyzeCCK8WithOptions(cells, controlGroup, source)
}

// AnalyzeCCK8WithOptions computes hierarchical CCK8 statistics (well -> experimental unit -> group)
// with explicit blank correction and cross-plate linkage options.
func AnalyzeCCK8WithOptions(cells []Cell, controlGroup string, source Provenance, opts ...CCK8Options) (CCK8Result, error) {
	if source.BatchID == "" || source.EventID == "" {
		return CCK8Result{}, errors.New("source batch and event IDs are required")
	}
	if controlGroup == "" {
		return CCK8Result{}, errors.New("control group is required")
	}
	var cfg CCK8Options
	if len(opts) > 0 {
		cfg = opts[0]
	}
	linkage := cfg.SampleLinkage
	blankMode := cfg.BlankMode
	if blankMode == "" {
		blankMode = "none"
	}
	switch blankMode {
	case "none", "already_subtracted", "group", "fixed_value":
	default:
		return CCK8Result{}, fmt.Errorf("unsupported blank mode %q", blankMode)
	}
	normMode := cfg.NormalizationMode
	if normMode == "" {
		if blankMode == "group" || blankMode == "fixed_value" {
			normMode = "blank_subtracted_viability"
		} else {
			normMode = "ratio_to_control"
		}
	}

	plateSet := map[string]bool{}
	var plateIDs []string
	cellLinkageExplicit := true
	hasSampleIDs := false
	for _, c := range cells {
		if c.PlateID != "" {
			if !plateSet[c.PlateID] {
				plateSet[c.PlateID] = true
				plateIDs = append(plateIDs, c.PlateID)
			}
			if c.SampleLinkage != "shared_units" && c.SampleLinkage != "independent_units" {
				cellLinkageExplicit = false
			}
		}
		if strings.TrimSpace(c.SampleID) != "" && !(blankMode == "group" && c.Group == cfg.BlankGroup) {
			hasSampleIDs = true
		}
	}
	if len(plateIDs) >= 2 && linkage != "shared_units" && linkage != "independent_units" && !cellLinkageExplicit {
		return CCK8Result{}, errors.New("跨板样本身份未确认，禁止自动合并跨板统计")
	}

	type unitAccum struct {
		sampleID string
		plateID  string
		values   []float64
	}
	type accum struct {
		values                                 []float64
		units                                  map[string]*unitAccum
		unitOrder                              []string
		anonRawCount                           int
		missing, invalid, undetected, excluded int
	}
	groups := make(map[string]*accum)
	for _, c := range cells {
		a := groups[c.Group]
		if a == nil {
			a = &accum{units: map[string]*unitAccum{}}
			groups[c.Group] = a
		}
		switch c.Status {
		case Missing:
			a.missing++
		case Invalid:
			a.invalid++
		case Undetected:
			a.undetected++
		case Excluded:
			a.excluded++
		case Raw:
			if c.Value == nil || math.IsNaN(*c.Value) || math.IsInf(*c.Value, 0) {
				a.invalid++
				continue
			}
			v := *c.Value
			a.values = append(a.values, v)
			sid := strings.TrimSpace(c.SampleID)
			if sid == "" {
				a.anonRawCount++
				continue
			}
			ukey := sid
			if linkage == "independent_units" && c.PlateID != "" {
				ukey = c.PlateID + "|" + sid
			}
			u := a.units[ukey]
			if u == nil {
				u = &unitAccum{sampleID: sid, plateID: c.PlateID}
				a.units[ukey] = u
				a.unitOrder = append(a.unitOrder, ukey)
			}
			u.values = append(u.values, v)
		default:
			return CCK8Result{}, fmt.Errorf("unknown cell status %q", c.Status)
		}
	}
	if hasSampleIDs {
		for group, a := range groups {
			if blankMode == "group" && group == cfg.BlankGroup {
				continue
			}
			if a.anonRawCount > 0 {
				return CCK8Result{}, fmt.Errorf("部分孔位缺失样本身份 (SampleID)，禁止将匿名孔静默计为独立实验单位（分组 %q 存在 %d 个匿名孔）", group, a.anonRawCount)
			}
		}
	}

	var blankMeanPtr *float64
	switch blankMode {
	case "group":
		if cfg.BlankGroup == "" {
			return CCK8Result{}, errors.New("blank group is required when BlankMode=group")
		}
		if cfg.BlankGroup == controlGroup {
			return CCK8Result{}, errors.New("blank group cannot match control group")
		}
		ba := groups[cfg.BlankGroup]
		if ba == nil || len(ba.values) == 0 {
			return CCK8Result{}, fmt.Errorf("blank group %q has no valid measurements", cfg.BlankGroup)
		}
		bm := mean(ba.values)
		blankMeanPtr = &bm
	case "fixed_value":
		if cfg.BlankValue == nil || math.IsNaN(*cfg.BlankValue) || math.IsInf(*cfg.BlankValue, 0) {
			return CCK8Result{}, errors.New("finite BlankValue is required when BlankMode=fixed_value")
		}
		bm := *cfg.BlankValue
		blankMeanPtr = &bm
	}

	aggLevel := "experimental_unit"
	if !hasSampleIDs {
		aggLevel = "well_only_qc"
	}

	buildGroup := func(group string, a *accum) (CCK8Group, []float64) {
		wMean := mean(a.values)
		wSD := sampleSD(a.values)
		wSDEst := len(a.values) >= 2
		if !hasSampleIDs {
			return CCK8Group{
				Group:           group,
				N:               len(a.values),
				UnitN:           0,
				WellN:           len(a.values),
				Missing:         a.missing,
				Invalid:         a.invalid,
				Undetected:      a.undetected,
				Excluded:        a.excluded,
				Mean:            wMean,
				SD:              wSD,
				SDEstimable:     wSDEst,
				WellMean:        wMean,
				WellSD:          wSD,
				WellSDEstimable: wSDEst,
			}, a.values
		}
		unitMeans := make([]float64, 0, len(a.unitOrder))
		units := make([]ExperimentalUnitStat, 0, len(a.unitOrder))
		for _, k := range a.unitOrder {
			u := a.units[k]
			um := mean(u.values)
			uSDEst := len(u.values) >= 2
			usd := 0.0
			if uSDEst {
				usd = sampleSD(u.values)
			}
			cvEst := uSDEst && um != 0
			cv := 0.0
			if cvEst {
				cv = usd / math.Abs(um)
			}
			unitMeans = append(unitMeans, um)
			units = append(units, ExperimentalUnitStat{
				SampleID:       u.sampleID,
				PlateID:        u.plateID,
				ReplicateCount: len(u.values),
				Mean:           um,
				SD:             usd,
				CV:             cv,
				SDEstimable:    uSDEst,
				CVEstimable:    cvEst,
				Values:         append([]float64(nil), u.values...),
			})
		}
		gMean := mean(unitMeans)
		gSDEst := len(unitMeans) >= 2
		gSD := 0.0
		if gSDEst {
			gSD = sampleSD(unitMeans)
		}
		return CCK8Group{
			Group:           group,
			N:               len(units),
			UnitN:           len(units),
			WellN:           len(a.values),
			Missing:         a.missing,
			Invalid:         a.invalid,
			Undetected:      a.undetected,
			Excluded:        a.excluded,
			Mean:            gMean,
			SD:              gSD,
			SDEstimable:     gSDEst,
			WellMean:        wMean,
			WellSD:          wSD,
			WellSDEstimable: wSDEst,
			Units:           units,
		}, unitMeans
	}

	control := groups[controlGroup]
	if control == nil || len(control.values) == 0 {
		return CCK8Result{}, fmt.Errorf("control group %q has no valid measurements", controlGroup)
	}
	ctrlSummary, _ := buildGroup(controlGroup, control)
	controlMean := ctrlSummary.Mean
	if controlMean == 0 {
		return CCK8Result{}, errors.New("control mean is zero")
	}
	denom := controlMean
	if blankMeanPtr != nil {
		denom = controlMean - *blankMeanPtr
		if denom <= 0 {
			return CCK8Result{}, fmt.Errorf("control mean (%.4g) minus blank mean (%.4g) must be > 0", controlMean, *blankMeanPtr)
		}
	}

	result := CCK8Result{
		Provenance:        source,
		ControlGroup:      controlGroup,
		PlateIDs:          plateIDs,
		AggregationLevel:  aggLevel,
		BlankMode:         blankMode,
		BlankGroup:        cfg.BlankGroup,
		BlankMean:         blankMeanPtr,
		NormalizationMode: normMode,
		ControlMean:       controlMean,
	}
	for group, a := range groups {
		if blankMode == "group" && group == cfg.BlankGroup {
			continue
		}
		if len(a.values) == 0 {
			return CCK8Result{}, fmt.Errorf("group %q has no valid measurements", group)
		}
		g, _ := buildGroup(group, a)
		if blankMeanPtr != nil {
			corr := g.Mean - *blankMeanPtr
			g.CorrectedMean = &corr
			g.RelativeActivity = corr / denom
		} else {
			g.RelativeActivity = g.Mean / controlMean
		}
		result.Groups = append(result.Groups, g)
	}
	sortCCK8(result.Groups)
	return result, nil
}

type QPCRGroup struct {
	SampleID            string
	TargetGene          string
	TargetCq            float64
	ReferenceCq         float64
	DeltaCq             float64
	CalibratorDeltaCq   float64
	DeltaDeltaCq        float64
	FoldChange          float64
	TargetReplicates    int
	ReferenceReplicates int
	Missing             int
	Invalid             int
	Undetected          int
	Excluded            int
	Status              string // "valid" | "undetected" | "excluded" | "insufficient"
	Note                string
}

type QPCRResult struct {
	Provenance
	ReferenceGene    string
	CalibratorSample string
	Groups           []QPCRGroup
}

// AnalyzeQPCR averages valid technical replicates by sample and gene, then
// computes ΔCq=target-reference, ΔΔCq=sample-calibrator, and 2^-ΔΔCq.
func AnalyzeQPCR(cells []Cell, targetGene, referenceGene, calibratorSample string, source Provenance) (QPCRResult, error) {
	if source.BatchID == "" || source.EventID == "" {
		return QPCRResult{}, errors.New("source batch and event IDs are required")
	}
	if targetGene == "" || referenceGene == "" || targetGene == referenceGene || calibratorSample == "" {
		return QPCRResult{}, errors.New("distinct target/reference genes and a calibrator sample are required")
	}
	type key struct{ sample, gene string }
	type accum struct {
		values                                 []float64
		missing, invalid, undetected, excluded int
	}
	values := make(map[key]*accum)
	for _, c := range cells {
		k := key{c.SampleID, c.Gene}
		a := values[k]
		if a == nil {
			a = &accum{}
			values[k] = a
		}
		switch c.Status {
		case Missing:
			a.missing++
		case Invalid:
			a.invalid++
		case Undetected:
			a.undetected++
		case Excluded:
			a.excluded++
		case Raw:
			if c.Value == nil || math.IsNaN(*c.Value) || math.IsInf(*c.Value, 0) {
				a.invalid++
				continue
			}
			a.values = append(a.values, *c.Value)
		default:
			return QPCRResult{}, fmt.Errorf("unknown cell status %q", c.Status)
		}
	}
	get := func(sample, gene string) (*accum, bool) {
		a, ok := values[key{sample, gene}]
		return a, ok && len(a.values) > 0
	}
	calTarget, okT := get(calibratorSample, targetGene)
	calRef, okR := get(calibratorSample, referenceGene)
	if !okT || !okR {
		return QPCRResult{}, fmt.Errorf("calibrator %q lacks valid target or reference Cq", calibratorSample)
	}
	calDelta := mean(calTarget.values) - mean(calRef.values)
	result := QPCRResult{Provenance: source, ReferenceGene: referenceGene, CalibratorSample: calibratorSample}
	samples := make(map[string]bool)
	for k := range values {
		if k.gene == targetGene || k.gene == referenceGene {
			samples[k.sample] = true
		}
	}
	counts := func(a *accum) (int, int, int, int) {
		if a == nil {
			return 0, 0, 0, 0
		}
		return a.missing, a.invalid, a.undetected, a.excluded
	}
	for sample := range samples {
		target, hasTarget := get(sample, targetGene)
		ref, hasRef := get(sample, referenceGene)
		rawTarget := values[key{sample, targetGene}]
		rawRef := values[key{sample, referenceGene}]
		mT, iT, uT, eT := counts(rawTarget)
		mR, iR, uR, eR := counts(rawRef)

		if !hasTarget || !hasRef {
			status := "insufficient"
			var reasons []string
			if uT > 0 && !hasTarget {
				status = "undetected"
				reasons = append(reasons, fmt.Sprintf("%s undetected (%d)", targetGene, uT))
			} else if eT > 0 && !hasTarget {
				if status == "insufficient" {
					status = "excluded"
				}
				reasons = append(reasons, fmt.Sprintf("%s excluded (%d)", targetGene, eT))
			} else if !hasTarget {
				reasons = append(reasons, fmt.Sprintf("%s lacks valid Cq", targetGene))
			}
			if uR > 0 && !hasRef {
				if status == "insufficient" {
					status = "undetected"
				}
				reasons = append(reasons, fmt.Sprintf("%s undetected (%d)", referenceGene, uR))
			} else if eR > 0 && !hasRef {
				if status == "insufficient" {
					status = "excluded"
				}
				reasons = append(reasons, fmt.Sprintf("%s excluded (%d)", referenceGene, eR))
			} else if !hasRef {
				reasons = append(reasons, fmt.Sprintf("%s lacks valid Cq", referenceGene))
			}
			g := QPCRGroup{
				SampleID:          sample,
				TargetGene:        targetGene,
				CalibratorDeltaCq: calDelta,
				Missing:           mT + mR,
				Invalid:           iT + iR,
				Undetected:        uT + uR,
				Excluded:          eT + eR,
				Status:            status,
				Note:              strings.Join(reasons, "; "),
			}
			if hasTarget {
				g.TargetCq = mean(target.values)
				g.TargetReplicates = len(target.values)
			}
			if hasRef {
				g.ReferenceCq = mean(ref.values)
				g.ReferenceReplicates = len(ref.values)
			}
			result.Groups = append(result.Groups, g)
			continue
		}
		delta := mean(target.values) - mean(ref.values)
		dd := delta - calDelta
		g := QPCRGroup{
			SampleID:            sample,
			TargetGene:          targetGene,
			TargetCq:            mean(target.values),
			ReferenceCq:         mean(ref.values),
			DeltaCq:             delta,
			CalibratorDeltaCq:   calDelta,
			DeltaDeltaCq:        dd,
			FoldChange:          math.Pow(2, -dd),
			TargetReplicates:    len(target.values),
			ReferenceReplicates: len(ref.values),
			Missing:             mT + mR,
			Invalid:             iT + iR,
			Undetected:          uT + uR,
			Excluded:            eT + eR,
			Status:              "valid",
		}
		result.Groups = append(result.Groups, g)
	}
	sortQPCR(result.Groups)
	return result, nil
}

func mean(v []float64) float64 {
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}
func sampleSD(v []float64) float64 {
	if len(v) < 2 {
		return 0
	}
	m := mean(v)
	ss := 0.0
	for _, x := range v {
		d := x - m
		ss += d * d
	}
	return math.Sqrt(ss / float64(len(v)-1))
}
func sortCCK8(v []CCK8Group) {
	sort.Slice(v, func(i, j int) bool { return v[i].Group < v[j].Group })
}

func sortQPCR(v []QPCRGroup) {
	sort.Slice(v, func(i, j int) bool { return v[i].SampleID < v[j].SampleID })
}
