package scimath

import (
	"fmt"
	"math"
)

// SolventCarryoverStep records the exact final solvent percentage at one serial dilution step.
type SolventCarryoverStep struct {
	StepIndex       int     `json:"step_index"`
	Conc            float64 `json:"conc"`
	FinalSolventPct float64 `json:"final_solvent_pct"`
}

// SolventCarryoverResult summarizes deterministic solvent/DMSO carryover across a serial dilution.
type SolventCarryoverResult struct {
	Active               bool                   `json:"active"`
	TopFinalPct          float64                `json:"top_final_pct,omitempty"`
	Steps                []SolventCarryoverStep `json:"steps,omitempty"`
	ConstantSolvent      bool                   `json:"constant_solvent,omitempty"`
	SolventDriftDetected bool                   `json:"solvent_drift_detected,omitempty"`
	ExceedsTolerance     bool                   `json:"exceeds_tolerance,omitempty"`
	Warnings             []string               `json:"warnings,omitempty"`
}

// ComputeSolventCarryover deterministically calculates final solvent concentration at every step
// of a geometric serial dilution. If stockSolventPct <= 0, it returns an inactive empty result
// without guessing any solvent or tolerance.
// maxAllowedPct is strictly opt-in: only checked when maxAllowedPct > 0.
func ComputeSolventCarryover(stockConc, topConc, dilutionFactor float64, steps int, stockSolventPct, diluentSolventPct float64, maxAllowedPct float64) SolventCarryoverResult {
	if stockSolventPct <= 0 || !sdFinite(stockSolventPct) {
		return SolventCarryoverResult{}
	}
	if !sdFinite(stockConc) || !sdFinite(topConc) || !sdFinite(dilutionFactor) ||
		!sdFinite(diluentSolventPct) || !sdFinite(maxAllowedPct) ||
		stockConc <= 0 || topConc <= 0 || dilutionFactor <= 1 || steps < 1 {
		return SolventCarryoverResult{}
	}

	topFinalPct := stockSolventPct * (topConc / stockConc)
	res := SolventCarryoverResult{
		Active:      true,
		TopFinalPct: topFinalPct,
		Steps:       make([]SolventCarryoverStep, 0, steps),
	}

	const tol = 1e-6
	if math.Abs(diluentSolventPct-topFinalPct) <= tol {
		res.ConstantSolvent = true
	} else {
		res.SolventDriftDetected = true
		res.Warnings = append(res.Warnings, "稀释液未匹配母液溶剂比例，各浓度梯度溶剂终浓度递减，可能引入溶剂混杂效应")
	}

	maxObserved := 0.0
	for i := 0; i < steps; i++ {
		scale := math.Pow(dilutionFactor, float64(i))
		conc := topConc / scale
		var pct float64
		if res.ConstantSolvent {
			pct = topFinalPct
		} else {
			pct = diluentSolventPct + (topFinalPct-diluentSolventPct)/scale
		}
		if pct > maxObserved {
			maxObserved = pct
		}
		res.Steps = append(res.Steps, SolventCarryoverStep{
			StepIndex:       i,
			Conc:            conc,
			FinalSolventPct: pct,
		})
	}

	if maxAllowedPct > 0 && maxObserved > maxAllowedPct {
		res.ExceedsTolerance = true
		res.Warnings = append(res.Warnings, fmt.Sprintf("最高溶剂终浓度 %.4g%% 超过显式设定上限 %.4g%%", maxObserved, maxAllowedPct))
	}

	return res
}
