package vizui

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/tokens"
)

const (
	// WBCutMinMarginKDa is the hard physical safety margin preventing Western Blot
	// cut-lines from entering within < 5 kDa of an adjacent target protein band.
	WBCutMinMarginKDa = 5.0

	// DefaultOverfillMaxPct is the default upper bound for scrubbable overfill strips.
	DefaultOverfillMaxPct = 30.0

	// AnnealingMinTempC and AnnealingMaxTempC bound interactive PCR annealing Tm scrubbing.
	AnnealingMinTempC = 40.0
	AnnealingMaxTempC = 75.0
)

// NewVizInteractSession returns a fresh interact.SessionController for a vizui block.
func NewVizInteractSession() *interact.SessionController {
	return interact.NewSessionController()
}

func ensureInteractCtrl(ctrl **interact.SessionController) *interact.SessionController {
	if *ctrl == nil {
		*ctrl = interact.NewSessionController()
	}
	return *ctrl
}

// OverfillScrubConstraint returns the canonical Layer-2 constraint for pipetting
// overfill / dead-volume percentage scrub tracks:
// detents [0, 10, 15, 20]%, 1% base step, Shift = 0.1x precision, <= 6px wall bounce.
func OverfillScrubConstraint(locked bool) interact.Constraint {
	return interact.Constraint{
		Min:          0,
		Max:          DefaultOverfillMaxPct,
		HardMin:      0,
		HardMax:      DefaultOverfillMaxPct,
		HasHardMin:   true,
		HasHardMax:   true,
		Step:         1,
		FineScale:    interact.DefaultFineScale,
		Detents:      []float64{0, 10, 15, 20},
		DetentSnapPx: 6,
		MaxRubberPx:  interact.DefaultMaxRubberPx,
		Unit:         "%",
		Locked:       locked,
	}
}

// OverfillScrubConstraintFor expands the upper bound cleanly if an existing value
// exceeds DefaultOverfillMaxPct so the thumb never silently clips on load.
func OverfillScrubConstraintFor(currentPct float64, locked bool) interact.Constraint {
	c := OverfillScrubConstraint(locked)
	if currentPct > c.Max {
		maxV := math.Ceil(currentPct/10.0) * 10.0
		c.Max = maxV
		c.HardMax = maxV
	}
	return c
}

// WBCutConstraint builds the physical hard-stop constraint for a Western Blot cut-line.
// It enforces the < 5 kDa minimum safety margin against every adjacent target protein band
// with high-damping rubber-band resistance capped at <= 6.0 DIPs.
func WBCutConstraint(cutIdx int, currentKDa float64, targets []asterdoc.WBTargetBand, minKDa, maxKDa float64, locked bool) interact.Constraint {
	_ = cutIdx
	lo := minKDa
	hi := maxKDa
	if lo <= 0 || math.IsNaN(lo) {
		lo = 10
	}
	if hi <= lo || math.IsNaN(hi) {
		hi = 250
	}

	hardMin := lo
	hardMax := hi
	for _, tgt := range targets {
		if tgt.ExpectedKDa <= 0 || math.IsNaN(tgt.ExpectedKDa) {
			continue
		}
		if currentKDa >= tgt.ExpectedKDa {
			bound := tgt.ExpectedKDa + WBCutMinMarginKDa
			if bound > hardMin {
				hardMin = bound
			}
		} else {
			bound := tgt.ExpectedKDa - WBCutMinMarginKDa
			if bound < hardMax {
				hardMax = bound
			}
		}
	}

	effectiveLocked := locked
	blockedReason := fmt.Sprintf("< %.0f kDa 安全间距", WBCutMinMarginKDa)
	if hardMin > hardMax {
		// Adjacent target bands are closer than 2*WBCutMinMarginKDa: pin to currentKDa safely.
		hardMin = currentKDa
		hardMax = currentKDa
		effectiveLocked = true
	}

	return interact.Constraint{
		Min:           lo,
		Max:           hi,
		HardMin:       hardMin,
		HardMax:       hardMax,
		HasHardMin:    true,
		HasHardMax:    true,
		Step:          0.5,
		FineScale:     interact.DefaultFineScale,
		DetentSnapPx:  6,
		MaxRubberPx:   interact.DefaultMaxRubberPx,
		BlockedReason: blockedReason,
		Unit:          "kDa",
		Locked:        effectiveLocked,
	}
}

// WBCutReferences converts target protein bands into passive AxisReference markers
// so interact.AxisHandle can display live Micro-Caliper gap distances while dragging.
func WBCutReferences(targets []asterdoc.WBTargetBand, tok tokens.Tokens) []interact.AxisReference {
	if len(targets) == 0 {
		return nil
	}
	refs := make([]interact.AxisReference, 0, len(targets))
	for _, tgt := range targets {
		if tgt.ExpectedKDa <= 0 {
			continue
		}
		col := tok.TextMuted.Alpha(0.55)
		if tgt.IsLoadingControl {
			col = tok.InfoText.Alpha(0.55)
		}
		refs = append(refs, interact.AxisReference{
			Value: tgt.ExpectedKDa,
			Label: tgt.Protein,
			Color: col,
		})
	}
	return refs
}

// AnnealingTmConstraint returns the canonical Layer-2 constraint for PCR annealing
// temperature scrubbing: 40-75 °C, 0.5 °C step, Shift = 0.1x fine-scrub, common Tm detents.
func AnnealingTmConstraint(locked bool) interact.Constraint {
	return interact.Constraint{
		Min:          AnnealingMinTempC,
		Max:          AnnealingMaxTempC,
		HardMin:      AnnealingMinTempC,
		HardMax:      AnnealingMaxTempC,
		HasHardMin:   true,
		HasHardMax:   true,
		Step:         0.5,
		FineScale:    interact.DefaultFineScale,
		Detents:      []float64{50, 55, 58, 60, 62, 65, 68, 72},
		DetentSnapPx: 6,
		MaxRubberPx:  interact.DefaultMaxRubberPx,
		Unit:         "°C",
		Locked:       locked,
	}
}

// findAnnealingStep locates the primary interactive annealing step inside a ThermocyclerModel.
// Prefers a step inside a cycle stage named with "退火"/"anneal"; falls back to the lowest-temp cycle step.
func findAnnealingStep(m asterdoc.ThermocyclerModel) (stageIdx, stepIdx int, found bool) {
	for si, stage := range m.Stages {
		if stage.Kind != "cycle" {
			continue
		}
		for pi, sp := range stage.Steps {
			nm := strings.ToLower(sp.Name)
			if strings.Contains(sp.Name, "退火") || strings.Contains(nm, "anneal") {
				return si, pi, true
			}
		}
	}
	bestTemp := math.Inf(1)
	for si, stage := range m.Stages {
		if stage.Kind != "cycle" {
			continue
		}
		for pi, sp := range stage.Steps {
			if sp.TempC < bestTemp {
				bestTemp = sp.TempC
				stageIdx, stepIdx, found = si, pi, true
			}
		}
	}
	return stageIdx, stepIdx, found
}
