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
	TargetWells        []string
}

// SerialDilutionStep is one tube/well level.
type SerialDilutionStep struct {
	Index            int
	Label            string
	Concentration    float64
	Unit             string
	TransferInUL     float64
	DiluentUL        float64
	TotalMixUL       float64
	RetainedUL       float64
	TransferOutUL    float64
	MicroPipetteWarn bool
	MappedWells      []string
}

// SerialDilutionResult is the reverse-calculated plan.
type SerialDilutionResult struct {
	Steps                 []SerialDilutionStep
	InitialStockNeededUL  float64
	InitialStockDiluentUL float64
	TotalDiluentUL        float64
	Warnings              []string
	Valid                 bool
	ErrorMsg              string
}

func sdFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// ComputeSerialDilution reverse-calculates transfers from the last
// active step backward so every active step retains at least
// TargetStepVolumeUL*Replicates + DeadVolumeUL.
func ComputeSerialDilution(in SerialDilutionInput) SerialDilutionResult {
	fail := func(msg string) SerialDilutionResult {
		return SerialDilutionResult{Valid: false, ErrorMsg: msg}
	}
	for _, f := range []struct {
		name string
		v    float64
	}{{"TopConc", in.TopConc}, {"DilutionFactor", in.DilutionFactor},
		{"TargetStepVolumeUL", in.TargetStepVolumeUL}, {"DeadVolumeUL", in.DeadVolumeUL}} {
		if !sdFinite(f.v) {
			return fail(fmt.Sprintf("%s must be finite, got %v", f.name, f.v))
		}
	}
	switch {
	case in.TopConc <= 0:
		return fail(fmt.Sprintf("TopConc must be > 0, got %v", in.TopConc))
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
	retained := in.TargetStepVolumeUL*float64(in.Replicates) + in.DeadVolumeUL
	n := in.Steps
	// Reverse pass: transferOut[n-1]=0; total[i]=retained+transferOut[i];
	// transferIn[i]=total[i]/DF (step 0 draws from stock at TopConc*DF);
	// transferOut[i-1]=transferIn[i].
	transferIn := make([]float64, n)
	transferOut := make([]float64, n)
	total := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		total[i] = retained + transferOut[i]
		transferIn[i] = total[i] / in.DilutionFactor
		if i > 0 {
			transferOut[i-1] = transferIn[i]
		}
	}
	res := SerialDilutionResult{Valid: true}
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
			TotalMixUL: total[i], RetainedUL: retained, TransferOutUL: transferOut[i],
			MicroPipetteWarn: transferIn[i] > 0 && transferIn[i] < 2.0,
			MappedWells:      assignWells(),
		}
		if st.MicroPipetteWarn {
			res.Warnings = append(res.Warnings, fmt.Sprintf("step %s: TransferInUL %.4g uL < 2 uL (micro-pipette precision warning)", st.Label, st.TransferInUL))
		}
		res.Steps = append(res.Steps, st)
		res.TotalDiluentUL += st.DiluentUL
	}
	res.InitialStockNeededUL = transferIn[0]
	res.InitialStockDiluentUL = total[0] - transferIn[0]
	if in.IncludeZero {
		zero := SerialDilutionStep{
			Index: n, Label: "0 (blank)", Concentration: 0, Unit: in.ConcUnit,
			TransferInUL: 0, DiluentUL: retained, TotalMixUL: retained,
			RetainedUL: retained, TransferOutUL: 0, MappedWells: assignWells(),
		}
		res.Steps = append(res.Steps, zero)
		res.TotalDiluentUL += retained
	}
	if len(in.TargetWells) > 0 && wellIdx < len(in.TargetWells) {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d TargetWells unused: more wells supplied than steps*Replicates", len(in.TargetWells)-wellIdx))
	}
	return res
}
