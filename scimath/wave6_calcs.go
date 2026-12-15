package scimath

import (
	"fmt"
	"math"
	"strings"
)

// CentrifugeInput configures SC-15 bidirectional RPM <-> RCF (×g) conversion using rotor radius in mm.
type CentrifugeInput struct {
	Mode         string  `json:"mode"` // "rpm_to_rcf" | "rcf_to_rpm"
	RadiusMM     float64 `json:"radiusMM"`
	RPM          float64 `json:"rpm,omitempty"`
	RCF          float64 `json:"rcf,omitempty"`
	MaxRotorRPM  float64 `json:"maxRotorRPM,omitempty"`
	MaxRotorRCF  float64 `json:"maxRotorRCF,omitempty"`
	DurationMin  float64 `json:"durationMin,omitempty"`
	TempC        float64 `json:"tempC,omitempty"`
}

// CentrifugeResult holds exact g-force / speed outputs and safety limit diagnostics.
type CentrifugeResult struct {
	Valid       bool    `json:"valid"`
	Error       string  `json:"error,omitempty"`
	SafetyWarn  string  `json:"safetyWarn,omitempty"`
	RadiusMM    float64 `json:"radiusMM"`
	RadiusCM    float64 `json:"radiusCM"`
	RPM         float64 `json:"rpm"`
	RCF         float64 `json:"rcf"`
	DurationMin float64 `json:"durationMin,omitempty"`
}

// ComputeCentrifuge converts deterministically via RCF = 1.118e-5 * r_cm * RPM^2.
func ComputeCentrifuge(in CentrifugeInput) CentrifugeResult {
	if math.IsNaN(in.RadiusMM) || math.IsInf(in.RadiusMM, 0) || in.RadiusMM <= 0 {
		return CentrifugeResult{Valid: false, Error: "转子半径 r (mm) 必须大于 0"}
	}
	rCM := in.RadiusMM / 10.0
	const k = 1.118e-5
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = "rpm_to_rcf"
	}
	res := CentrifugeResult{
		Valid:       true,
		RadiusMM:    in.RadiusMM,
		RadiusCM:    rCM,
		DurationMin: in.DurationMin,
	}
	switch mode {
	case "rpm_to_rcf":
		if math.IsNaN(in.RPM) || math.IsInf(in.RPM, 0) || in.RPM < 0 {
			return CentrifugeResult{Valid: false, Error: "转速 RPM 不能为负或非数值"}
		}
		res.RPM = in.RPM
		res.RCF = k * rCM * in.RPM * in.RPM
	case "rcf_to_rpm":
		if math.IsNaN(in.RCF) || math.IsInf(in.RCF, 0) || in.RCF < 0 {
			return CentrifugeResult{Valid: false, Error: "相对离心力 RCF (×g) 不能为负或非数值"}
		}
		res.RCF = in.RCF
		res.RPM = math.Sqrt(in.RCF / (k * rCM))
	default:
		return CentrifugeResult{Valid: false, Error: fmt.Sprintf("不支持的离心换算模式 %q", in.Mode)}
	}
	if in.MaxRotorRPM > 0 && res.RPM > in.MaxRotorRPM {
		res.SafetyWarn = fmt.Sprintf("安全警示：目标转速 %.0f RPM 超出转子上限 %.0f RPM！", res.RPM, in.MaxRotorRPM)
	} else if in.MaxRotorRCF > 0 && res.RCF > in.MaxRotorRCF {
		res.SafetyWarn = fmt.Sprintf("安全警示：目标离心力 %.0f ×g 超出转子上限 %.0f ×g！", res.RCF, in.MaxRotorRCF)
	}
	return res
}

// MolarityInput configures SC-16 molarity / mass-volume / w/v% deterministic solution prep.
type MolarityInput struct {
	Mode          string  `json:"mode"` // "mass_from_molarity" | "molarity_from_mass" | "percent_wv" | "mgml_to_mm"
	SoluteName    string  `json:"soluteName,omitempty"`
	MWGPerMol     float64 `json:"mwGPerMol"`
	MolarityMM    float64 `json:"molarityMM,omitempty"`
	VolumeML      float64 `json:"volumeML,omitempty"`
	MassMG        float64 `json:"massMG,omitempty"`
	PercentWV     float64 `json:"percentWV,omitempty"`
	ConcMGPerML   float64 `json:"concMGPerML,omitempty"`
}

// MolarityResult returns normalized mass (mg/g), molarity (mM/M), and % w/v outputs.
type MolarityResult struct {
	Valid       bool    `json:"valid"`
	Error       string  `json:"error,omitempty"`
	MassMG      float64 `json:"massMG"`
	MassG       float64 `json:"massG"`
	MolarityMM  float64 `json:"molarityMM"`
	MolarityM   float64 `json:"molarityM"`
	ConcMGPerML float64 `json:"concMGPerML"`
	PercentWV   float64 `json:"percentWV"`
}

// ComputeMolarity computes mass <-> molarity <-> % w/v using exact stoichiometry and unit conservation.
func ComputeMolarity(in MolarityInput) MolarityResult {
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = "mass_from_molarity"
	}
	switch mode {
	case "mass_from_molarity":
		if in.MWGPerMol <= 0 || in.VolumeML <= 0 || in.MolarityMM < 0 {
			return MolarityResult{Valid: false, Error: "分子量 (g/mol) 与配制体积 (mL) 必须大于 0"}
		}
		massMG := in.MolarityMM * in.VolumeML * in.MWGPerMol * 1e-3
		concMGML := massMG / in.VolumeML
		return MolarityResult{
			Valid:       true,
			MassMG:      massMG,
			MassG:       massMG / 1000.0,
			MolarityMM:  in.MolarityMM,
			MolarityM:   in.MolarityMM / 1000.0,
			ConcMGPerML: concMGML,
			PercentWV:   concMGML / 10.0,
		}
	case "molarity_from_mass":
		if in.MWGPerMol <= 0 || in.VolumeML <= 0 || in.MassMG < 0 {
			return MolarityResult{Valid: false, Error: "分子量 (g/mol) 与溶液体积 (mL) 必须大于 0"}
		}
		mm := in.MassMG / (in.VolumeML * in.MWGPerMol * 1e-3)
		concMGML := in.MassMG / in.VolumeML
		return MolarityResult{
			Valid:       true,
			MassMG:      in.MassMG,
			MassG:       in.MassMG / 1000.0,
			MolarityMM:  mm,
			MolarityM:   mm / 1000.0,
			ConcMGPerML: concMGML,
			PercentWV:   concMGML / 10.0,
		}
	case "percent_wv":
		if in.VolumeML <= 0 || in.PercentWV < 0 {
			return MolarityResult{Valid: false, Error: "溶液体积 (mL) 必须大于 0 且质量体积比不能为负"}
		}
		massG := (in.PercentWV / 100.0) * in.VolumeML
		massMG := massG * 1000.0
		mm := 0.0
		if in.MWGPerMol > 0 {
			mm = massMG / (in.VolumeML * in.MWGPerMol * 1e-3)
		}
		return MolarityResult{
			Valid:       true,
			MassMG:      massMG,
			MassG:       massG,
			MolarityMM:  mm,
			MolarityM:   mm / 1000.0,
			ConcMGPerML: in.PercentWV * 10.0,
			PercentWV:   in.PercentWV,
		}
	case "mgml_to_mm":
		if in.MWGPerMol <= 0 || in.ConcMGPerML < 0 {
			return MolarityResult{Valid: false, Error: "分子量 (g/mol) 必须大于 0"}
		}
		mm := (in.ConcMGPerML * 1000.0) / in.MWGPerMol
		return MolarityResult{
			Valid:       true,
			MolarityMM:  mm,
			MolarityM:   mm / 1000.0,
			ConcMGPerML: in.ConcMGPerML,
			PercentWV:   in.ConcMGPerML / 10.0,
		}
	default:
		return MolarityResult{Valid: false, Error: fmt.Sprintf("不支持的摩尔配液模式 %q", in.Mode)}
	}
}
