package scimath

import (
	"fmt"
	"math"
)

// SerialDilutionInput describes a uniform geometric serial dilution.
// Step 1 (TopConc) is made by diluting a stock of TopConc*DilutionFactor
// by DilutionFactor, so every step transfers TotalMix/DilutionFactor
// from the previous (or stock) concentration.
type SerialDilutionInput struct {
	TopConc            float64
	ConcUnit           string
	DilutionFactor     float64
	Steps              int
	IncludeZero        bool
	TargetStepVolumeUL float64
	DeadVolumeUL       float64
	Replicates         int
	Mode               string // "" | "minimal_waste" | "equal_volume_discard"
	TargetWells        []string
	StockConc          float64 `json:"stockConc,omitempty"` // Optional real stock concentration (same unit as TopConc); when > 0 overrides TopConc*DilutionFactor for solvent carryover.
	StockSolvent       string  `json:"stockSolvent,omitempty"`
	StockSolventPct    float64 `json:"stockSolventPct,omitempty"`
	DiluentSolventPct  float64 `json:"diluentSolventPct,omitempty"`
	MaxSolventPct      float64 `json:"maxSolventPct,omitempty"`
}

// SerialDilutionStep is one tube/well level.
type SerialDilutionStep struct {
	Index               int
	Label               string
	Concentration       float64
	Unit                string
	TransferInUL        float64
	DiluentUL           float64
	TotalMixUL          float64
	RetainedUL          float64
	AvailableForAssayUL float64
	DeadVolumeUL        float64
	TransferOutUL       float64
	DiscardUL           float64
	MicroPipetteWarn    bool
	MappedWells         []string
	FinalSolventPct     float64 `json:"finalSolventPct,omitempty"`
}

// SerialDilutionResult is the reverse-calculated plan.
type SerialDilutionResult struct {
	Steps                 []SerialDilutionStep
	Mode                  string
	InitialStockNeededUL  float64
	InitialStockDiluentUL float64
	TotalDiluentUL        float64
	TotalDiscardUL        float64
	Warnings              []string
	Valid                 bool
	ErrorMsg              string
	SolventDriftWarn      bool `json:"solventDriftWarn,omitempty"`
}

func sdFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// ComputeSerialDilution computes step-by-step volume-conserving transfers so every active step
// retains at least AvailableForAssayUL + DeadVolumeUL.
// Modes:
//   - "minimal_waste" (default): reverse-calculates from last active step with 0 terminal discard.
//   - "equal_volume_discard": every active step prepares retained*DF/(DF-1), transfers retained/(DF-1),
//     and discards the excess transfer volume on the final active step so all retained volumes are equal.
func ComputeSerialDilution(in SerialDilutionInput) SerialDilutionResult {
	fail := func(msg string) SerialDilutionResult {
		return SerialDilutionResult{Valid: false, ErrorMsg: msg}
	}
	for _, f := range []struct {
		name string
		v    float64
	}{{"TopConc", in.TopConc}, {"DilutionFactor", in.DilutionFactor},
		{"TargetStepVolumeUL", in.TargetStepVolumeUL}, {"DeadVolumeUL", in.DeadVolumeUL},
		{"StockConc", in.StockConc}, {"StockSolventPct", in.StockSolventPct},
		{"DiluentSolventPct", in.DiluentSolventPct}, {"MaxSolventPct", in.MaxSolventPct}} {
		if !sdFinite(f.v) {
			return fail(fmt.Sprintf("%s must be finite, got %v", f.name, f.v))
		}
	}
	switch {
	case in.TopConc <= 0:
		return fail(fmt.Sprintf("TopConc must be > 0, got %v", in.TopConc))
	case in.StockConc < 0:
		return fail(fmt.Sprintf("StockConc must be >= 0, got %v", in.StockConc))
	case in.StockConc > 0 && in.StockConc < in.TopConc:
		return fail(fmt.Sprintf("StockConc (%v) must be >= TopConc (%v)", in.StockConc, in.TopConc))
	case in.DilutionFactor <= 1:
		return fail(fmt.Sprintf("DilutionFactor must be > 1, got %v", in.DilutionFactor))
	case in.Steps < 2:
		return fail(fmt.Sprintf("Steps must be >= 2, got %d", in.Steps))
	case in.TargetStepVolumeUL <= 0:
		return fail(fmt.Sprintf("TargetStepVolumeUL must be > 0, got %v", in.TargetStepVolumeUL))
	case in.DeadVolumeUL < 0:
		return fail(fmt.Sprintf("DeadVolumeUL must be >= 0, got %v", in.DeadVolumeUL))
	case in.Replicates < 1:
		return fail(fmt.Sprintf("Replicates must be >= 1, got %d", in.Replicates))
	}
	mode := in.Mode
	if mode == "" {
		mode = "minimal_waste"
	}
	if mode != "minimal_waste" && mode != "equal_volume_discard" {
		return fail(fmt.Sprintf("unsupported serial dilution mode %q", mode))
	}
	availAssay := in.TargetStepVolumeUL * float64(in.Replicates)
	retained := availAssay + in.DeadVolumeUL
	n := in.Steps
	transferIn := make([]float64, n)
	transferOut := make([]float64, n)
	discard := make([]float64, n)
	total := make([]float64, n)
	if mode == "equal_volume_discard" {
		stepTransfer := retained / (in.DilutionFactor - 1.0)
		stepTotal := retained + stepTransfer
		for i := 0; i < n; i++ {
			total[i] = stepTotal
			transferIn[i] = stepTransfer
			if i < n-1 {
				transferOut[i] = stepTransfer
			} else {
				discard[i] = stepTransfer
			}
		}
	} else {
		for i := n - 1; i >= 0; i-- {
			total[i] = retained + transferOut[i]
			transferIn[i] = total[i] / in.DilutionFactor
			if i > 0 {
				transferOut[i-1] = transferIn[i]
			}
		}
	}
	// When an explicit real stock concentration is supplied, compute Step 1 dilution
	// from C1*V1 = C2*V2 instead of assuming StockConc == TopConc * DilutionFactor.
	if in.StockConc > 0 {
		transferIn[0] = total[0] * (in.TopConc / in.StockConc)
	}
	res := SerialDilutionResult{Valid: true, Mode: mode}
	wellIdx := 0
	assignWells := func() []string {
		var wells []string
		for r := 0; r < in.Replicates && wellIdx < len(in.TargetWells); r++ {
			wells = append(wells, in.TargetWells[wellIdx])
			wellIdx++
		}
		return wells
	}
	for i := 0; i < n; i++ {
		conc := in.TopConc / math.Pow(in.DilutionFactor, float64(i))
		st := SerialDilutionStep{
			Index: i, Label: fmt.Sprintf("S%d", i+1), Concentration: conc, Unit: in.ConcUnit,
			TransferInUL: transferIn[i], DiluentUL: total[i] - transferIn[i],
			TotalMixUL: total[i], RetainedUL: retained, AvailableForAssayUL: availAssay,
			DeadVolumeUL: in.DeadVolumeUL, TransferOutUL: transferOut[i], DiscardUL: discard[i],
			MicroPipetteWarn: transferIn[i] > 0 && transferIn[i] < 2.0,
			MappedWells:      assignWells(),
		}
		if st.MicroPipetteWarn {
			res.Warnings = append(res.Warnings, fmt.Sprintf("step %s: TransferInUL %.4g uL < 2 uL (micro-pipette precision warning)", st.Label, st.TransferInUL))
		}
		res.Steps = append(res.Steps, st)
		res.TotalDiluentUL += st.DiluentUL
		res.TotalDiscardUL += st.DiscardUL
	}
	res.InitialStockNeededUL = transferIn[0]
	res.InitialStockDiluentUL = total[0] - transferIn[0]
	if in.IncludeZero {
		zero := SerialDilutionStep{
			Index: n, Label: "0 (blank)", Concentration: 0, Unit: in.ConcUnit,
			TransferInUL: 0, DiluentUL: retained, TotalMixUL: retained,
			RetainedUL: retained, AvailableForAssayUL: availAssay, DeadVolumeUL: in.DeadVolumeUL,
			TransferOutUL: 0, DiscardUL: 0, MappedWells: assignWells(),
		}
		res.Steps = append(res.Steps, zero)
		res.TotalDiluentUL += retained
	}
	if in.StockSolventPct > 0 {
		stockConc := in.TopConc * in.DilutionFactor
		if in.StockConc > 0 {
			stockConc = in.StockConc
		}
		sc := ComputeSolventCarryover(
			stockConc,
			in.TopConc,
			in.DilutionFactor,
			in.Steps,
			in.StockSolventPct,
			in.DiluentSolventPct,
			in.MaxSolventPct,
		)
		if sc.Active {
			for i := 0; i < len(sc.Steps) && i < n; i++ {
				res.Steps[i].FinalSolventPct = sc.Steps[i].FinalSolventPct
			}
			if in.IncludeZero && len(res.Steps) > n {
				res.Steps[n].FinalSolventPct = in.DiluentSolventPct
			}
			res.SolventDriftWarn = sc.SolventDriftDetected
			res.Warnings = append(res.Warnings, sc.Warnings...)
		}
	}
	if len(in.TargetWells) > 0 && wellIdx < len(in.TargetWells) {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d TargetWells unused: more wells supplied than steps*Replicates", len(in.TargetWells)-wellIdx))
	}
	return res
}
