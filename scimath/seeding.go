package scimath

import (
	"fmt"
	"math"
	"strings"
)

// CellCountInput is a hemocytometer count. ChamberVolumeML defaults to 1e-4
// (one large square) when zero; MinViabilityWarnPct defaults to 90 when <= 0.
type CellCountInput struct {
	SquareCounts        []int
	DeadCounts          []int
	DilutionFactor      float64
	ChamberVolumeML     float64
	MinViabilityWarnPct float64
}

type CellCountResult struct {
	HasCount          bool
	MeanLivePerSquare float64
	ViableCellsPerML  float64
	TotalCellsPerML   *float64
	ViabilityPct      *float64
	LowViabilityWarn  bool
	Warnings          []string
}

func meanInts(xs []int) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0
	for _, x := range xs {
		s += x
	}
	return float64(s) / float64(len(xs))
}

// CountCells computes viable/total concentration. ViabilityPct and TotalCellsPerML
// stay nil when DeadCounts is omitted (unknown != viable/0%), and ViabilityPct
// stays nil when total observed cells == 0 (0/0 indeterminate != 0%).
func CountCells(in CellCountInput) CellCountResult {
	vol := in.ChamberVolumeML
	if vol == 0 {
		vol = 1e-4
	}
	threshold := in.MinViabilityWarnPct
	if threshold <= 0 {
		threshold = 90
	}
	df := in.DilutionFactor
	if df == 0 {
		df = 1
	}
	var r CellCountResult
	warn := func(m string) { r.Warnings = append(r.Warnings, m) }

	valid := len(in.SquareCounts) > 0
	if !valid {
		warn("no live square counts provided")
	}
	if len(in.DeadCounts) > 0 && len(in.DeadCounts) != len(in.SquareCounts) {
		warn(fmt.Sprintf("dead counts length (%d) must match live square counts length (%d)", len(in.DeadCounts), len(in.SquareCounts)))
		valid = false
	}
	if df <= 0 || math.IsNaN(df) || math.IsInf(df, 0) {
		warn("dilution factor must be > 0")
		valid = false
	}
	if vol <= 0 || math.IsNaN(vol) || math.IsInf(vol, 0) {
		warn("chamber volume must be > 0")
		valid = false
	}
	if math.IsNaN(in.MinViabilityWarnPct) || math.IsInf(in.MinViabilityWarnPct, 0) {
		warn("viability warning threshold must be finite")
		valid = false
	}
	for _, c := range in.SquareCounts {
		if c < 0 {
			warn("negative square count")
			valid = false
		}
	}
	for _, c := range in.DeadCounts {
		if c < 0 {
			warn("negative dead count")
			valid = false
		}
	}
	if !valid {
		return r
	}
	factor := (1 / vol) * df
	r.HasCount = true
	r.MeanLivePerSquare = meanInts(in.SquareCounts)
	r.ViableCellsPerML = r.MeanLivePerSquare * factor
	if len(in.DeadCounts) > 0 {
		meanDead := meanInts(in.DeadCounts)
		totalConc := (r.MeanLivePerSquare + meanDead) * factor
		r.TotalCellsPerML = &totalConc
		liveTotal := float64(0)
		for _, c := range in.SquareCounts {
			liveTotal += float64(c)
		}
		deadTotal := float64(0)
		for _, c := range in.DeadCounts {
			deadTotal += float64(c)
		}
		if liveTotal+deadTotal == 0 {
			warn("no cells observed; viability is undefined")
		} else {
			pct := liveTotal / (liveTotal + deadTotal) * 100
			r.ViabilityPct = &pct
			if pct < threshold {
				r.LowViabilityWarn = true
				warn(fmt.Sprintf("viability %.2f%% below %.2f%% threshold", pct, threshold))
			}
		}
	}
	return r
}

// OpReadiness is operation-scoped: nil stock in Design is a valid draft, not 0.
type OpReadiness string

const (
	OpReadinessDraftWaitingCount        OpReadiness = "draft_waiting_count"
	OpReadinessReady                    OpReadiness = "ready"
	OpReadinessInvalidTooDilute         OpReadiness = "invalid_too_dilute"
	OpReadinessInvalidInsufficientStock OpReadiness = "invalid_insufficient_stock"
	OpReadinessInvalidInput             OpReadiness = "invalid_input"
)

type CellSeedingInput struct {
	TargetCellsPerWell     float64
	VolumePerWellUL        float64
	TargetWellCount        int
	OveragePct             float64
	ActualStockCellsPerML  *float64
	AvailableStockVolumeUL *float64
	MinPipetteWarnUL       float64
}

type CellSeedingResult struct {
	Readiness               OpReadiness
	Multiplier              float64
	TotalCellsNeeded        float64
	TotalSuspensionUL       float64
	StockSuspensionUL       *float64
	MediaVolumeUL           *float64
	InsufficientStockVolume bool
	MicroPipetteWarn        bool
	Warnings                []string
	ErrorMsg                string
}

func finiteNonNeg(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 }

// ComputeCellSeeding plans seeding. Stock/media volumes are only set once
// ActualStockCellsPerML is known and positive (and not too dilute or insufficient).
func ComputeCellSeeding(in CellSeedingInput) CellSeedingResult {
	r := CellSeedingResult{Multiplier: 1 + in.OveragePct/100}
	if in.TargetWellCount > 0 && finiteNonNeg(in.TargetCellsPerWell) && finiteNonNeg(in.VolumePerWellUL) && finiteNonNeg(in.OveragePct) {
		r.TotalCellsNeeded = in.TargetCellsPerWell * float64(in.TargetWellCount) * r.Multiplier
		r.TotalSuspensionUL = in.VolumePerWellUL * float64(in.TargetWellCount) * r.Multiplier
	}
	invalid := func(msg string) CellSeedingResult {
		r.Readiness = OpReadinessInvalidInput
		r.ErrorMsg = msg
		return r
	}
	if !finiteNonNeg(in.TargetCellsPerWell) || in.TargetCellsPerWell <= 0 {
		return invalid("target cells per well must be > 0")
	}
	if !finiteNonNeg(in.VolumePerWellUL) || in.VolumePerWellUL <= 0 {
		return invalid("volume per well must be > 0")
	}
	if in.TargetWellCount <= 0 {
		return invalid("target well count must be > 0")
	}
	if !finiteNonNeg(in.OveragePct) {
		return invalid("overage percent must be >= 0")
	}
	minPipette := in.MinPipetteWarnUL
	if minPipette <= 0 {
		minPipette = 0.5
	}
	if math.IsNaN(minPipette) || math.IsInf(minPipette, 0) {
		return invalid("min pipette threshold must be finite")
	}
	if in.AvailableStockVolumeUL != nil && !finiteNonNeg(*in.AvailableStockVolumeUL) {
		return invalid("available stock volume must be >= 0")
	}
	if in.ActualStockCellsPerML == nil {
		r.Readiness = OpReadinessDraftWaitingCount
		return r
	}
	stock := *in.ActualStockCellsPerML
	if !finiteNonNeg(stock) || stock <= 0 {
		return invalid("actual stock cells/mL must be > 0 when provided")
	}
	// cells / (cells/mL) = mL; *1000 -> uL
	stockUL := r.TotalCellsNeeded / stock * 1000
	r.StockSuspensionUL = &stockUL
	if stockUL > r.TotalSuspensionUL {
		r.Readiness = OpReadinessInvalidTooDilute
		r.ErrorMsg = fmt.Sprintf("stock too dilute: need %.3f uL stock but total suspension is only %.3f uL; concentrate stock or reduce target", stockUL, r.TotalSuspensionUL)
		return r
	}
	if in.AvailableStockVolumeUL != nil && stockUL > *in.AvailableStockVolumeUL {
		r.InsufficientStockVolume = true
		r.Readiness = OpReadinessInvalidInsufficientStock
		r.ErrorMsg = fmt.Sprintf("insufficient stock volume: need %.3f uL stock but only %.3f uL available", stockUL, *in.AvailableStockVolumeUL)
		return r
	}
	if stockUL > 0 && stockUL < minPipette {
		r.MicroPipetteWarn = true
		r.Warnings = append(r.Warnings, fmt.Sprintf("stock suspension volume %.3f uL is below %.3f uL pipette threshold", stockUL, minPipette))
	}
	media := r.TotalSuspensionUL - stockUL
	r.MediaVolumeUL = &media
	r.Readiness = OpReadinessReady
	return r
}

type RatioDilutionInput struct {
	RatioDenom        float64
	VolumePerTargetUL float64
	TargetCount       int
	OveragePct        float64
	Mode              string
	MinPipetteWarnUL  float64
}

type RatioDilutionResult struct {
	Valid            bool
	TotalVolumeUL    float64
	StockVolumeUL    float64
	DiluentVolumeUL  float64
	MicroPipetteWarn bool
	ErrorMsg         string
}

// ComputeRatioDilution: simple_dilution 1:N dilution. Never clamps negative
// diluent to 0; RatioDenom < 1 is impossible (target > stock).
func ComputeRatioDilution(in RatioDilutionInput) RatioDilutionResult {
	r := RatioDilutionResult{Valid: true}
	mode := strings.TrimSpace(in.Mode)
	if mode != "" && mode != "simple_dilution" {
		r.Valid = false
		r.ErrorMsg = fmt.Sprintf("unsupported dilution mode %q", in.Mode)
		return r
	}
	mult := 1 + in.OveragePct/100
	if in.TargetCount > 0 && finiteNonNeg(in.VolumePerTargetUL) && finiteNonNeg(in.OveragePct) {
		r.TotalVolumeUL = in.VolumePerTargetUL * float64(in.TargetCount) * mult
	}
	invalid := func(msg string) RatioDilutionResult {
		r.Valid = false
		r.ErrorMsg = msg
		return r
	}
	if !finiteNonNeg(in.VolumePerTargetUL) || in.VolumePerTargetUL <= 0 {
		return invalid("volume per target must be > 0")
	}
	if in.TargetCount <= 0 {
		return invalid("target count must be > 0")
	}
	if !finiteNonNeg(in.OveragePct) {
		return invalid("overage percent must be >= 0")
	}
	if math.IsNaN(in.RatioDenom) || math.IsInf(in.RatioDenom, 0) || in.RatioDenom <= 0 {
		return invalid("ratio denominator must be > 0")
	}
	minPipette := in.MinPipetteWarnUL
	if minPipette <= 0 {
		minPipette = 0.5
	}
	if math.IsNaN(minPipette) || math.IsInf(minPipette, 0) {
		return invalid("min pipette threshold must be finite")
	}
	r.StockVolumeUL = r.TotalVolumeUL / in.RatioDenom
	r.DiluentVolumeUL = r.TotalVolumeUL - r.StockVolumeUL
	r.MicroPipetteWarn = r.StockVolumeUL > 0 && r.StockVolumeUL < minPipette
	if in.RatioDenom < 1 {
		return invalid(fmt.Sprintf("ratio 1:%v is impossible: denominator < 1 means target concentration exceeds stock", in.RatioDenom))
	}
	return r
}
