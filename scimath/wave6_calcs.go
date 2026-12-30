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

func w6Finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// ComputeCentrifuge converts deterministically via RCF = 1.118e-5 * r_cm * RPM^2.
func ComputeCentrifuge(in CentrifugeInput) CentrifugeResult {
	if !w6Finite(in.RadiusMM) || in.RadiusMM <= 0 {
		return CentrifugeResult{Valid: false, Error: "转子半径 r (mm) 必须大于 0"}
	}
	if !w6Finite(in.MaxRotorRPM) || in.MaxRotorRPM < 0 {
		return CentrifugeResult{Valid: false, Error: "转子最大转速 RPM 不能为负或非数值"}
	}
	if !w6Finite(in.MaxRotorRCF) || in.MaxRotorRCF < 0 {
		return CentrifugeResult{Valid: false, Error: "转子最大离心力 RCF (×g) 不能为负或非数值"}
	}
	if !w6Finite(in.DurationMin) || in.DurationMin < 0 {
		return CentrifugeResult{Valid: false, Error: "离心时间不能为负或非数值"}
	}
	if !w6Finite(in.TempC) {
		return CentrifugeResult{Valid: false, Error: "离心温度必须为有效有限数值"}
	}
	if in.TempC < -20 || in.TempC > 45 {
		// Soft bench warning for implausible benchtop centrifuge temperatures.
		return CentrifugeResult{Valid: true, RadiusMM: in.RadiusMM, RadiusCM: in.RadiusMM / 10.0, DurationMin: in.DurationMin, RPM: in.RPM, RCF: in.RCF, SafetyWarn: fmt.Sprintf("离心温度 %.1f °C 超出常见台式离心机范围（-20～45 °C），请复核", in.TempC)}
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
		if !w6Finite(in.RPM) || in.RPM < 0 {
			return CentrifugeResult{Valid: false, Error: "转速 RPM 不能为负或非数值"}
		}
		res.RPM = in.RPM
		res.RCF = k * rCM * in.RPM * in.RPM
	case "rcf_to_rpm":
		if !w6Finite(in.RCF) || in.RCF < 0 {
			return CentrifugeResult{Valid: false, Error: "相对离心力 RCF (×g) 不能为负或非数值"}
		}
		res.RCF = in.RCF
		res.RPM = math.Sqrt(in.RCF / (k * rCM))
	default:
		return CentrifugeResult{Valid: false, Error: fmt.Sprintf("不支持的离心换算模式 %q", in.Mode)}
	}
	if !w6Finite(res.RPM) || !w6Finite(res.RCF) {
		return CentrifugeResult{Valid: false, Error: "离心换算结果溢出，请检查输入范围"}
	}
	var warns []string
	if in.MaxRotorRPM > 0 && res.RPM > in.MaxRotorRPM {
		warns = append(warns, fmt.Sprintf("安全警示：目标转速 %.0f RPM 超出转子上限 %.0f RPM！", res.RPM, in.MaxRotorRPM))
	}
	if in.MaxRotorRCF > 0 && res.RCF > in.MaxRotorRCF {
		warns = append(warns, fmt.Sprintf("安全警示：目标离心力 %.0f ×g 超出转子上限 %.0f ×g！", res.RCF, in.MaxRotorRCF))
	}
	res.SafetyWarn = strings.Join(warns, "；")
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
	PurityPct     float64 `json:"purityPct,omitempty"`     // 0 or 100 = 100% pure
	SaltFactor    float64 `json:"saltFactor,omitempty"`    // 0 or 1 = none; multiplies effective form MW
	DensityGPerML float64 `json:"densityGPerML,omitempty"` // when > 0, computes LiquidVolumeUL = MassMG / DensityGPerML
}

// MolarityResult returns normalized mass (mg/g), molarity (mM/M), and % w/v outputs.
type MolarityResult struct {
	Valid          bool    `json:"valid"`
	Error          string  `json:"error,omitempty"`
	MassMG         float64 `json:"massMG"`
	MassG          float64 `json:"massG"`
	LiquidVolumeUL float64 `json:"liquidVolumeUL,omitempty"`
	MolarityMM     float64 `json:"molarityMM"`
	MolarityM      float64 `json:"molarityM"`
	ConcMGPerML    float64 `json:"concMGPerML"`
	PercentWV      float64 `json:"percentWV"`
}

// ComputeMolarity computes mass <-> molarity <-> % w/v using exact stoichiometry and unit conservation.
func ComputeMolarity(in MolarityInput) MolarityResult {
	for _, f := range []float64{
		in.MWGPerMol, in.MolarityMM, in.VolumeML, in.MassMG,
		in.PercentWV, in.ConcMGPerML, in.PurityPct, in.SaltFactor, in.DensityGPerML,
	} {
		if !w6Finite(f) {
			return MolarityResult{Valid: false, Error: "输入参数必须为有效有限数值"}
		}
	}
	if in.PurityPct < 0 || in.PurityPct > 100 {
		return MolarityResult{Valid: false, Error: "纯度百分比必须在 (0, 100] 范围内"}
	}
	if in.SaltFactor < 0 {
		return MolarityResult{Valid: false, Error: "盐型系数不能为负或非数值"}
	}
	if in.DensityGPerML < 0 {
		return MolarityResult{Valid: false, Error: "密度 (g/mL) 不能为负或非数值"}
	}
	purity := 1.0
	if in.PurityPct > 0 {
		purity = in.PurityPct / 100.0
	}
	effMW := in.MWGPerMol
	if in.SaltFactor > 0 {
		effMW *= in.SaltFactor
	}
	withDensity := func(r MolarityResult) MolarityResult {
		if r.Valid && in.DensityGPerML > 0 && r.MassMG > 0 {
			r.LiquidVolumeUL = r.MassMG / in.DensityGPerML
		}
		return r
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = "mass_from_molarity"
	}
	switch mode {
	case "mass_from_molarity":
		if in.MWGPerMol <= 0 || in.VolumeML <= 0 || in.MolarityMM < 0 {
			return MolarityResult{Valid: false, Error: "分子量 (g/mol) 与配制体积 (mL) 必须大于 0"}
		}
		pureMassMG := in.MolarityMM * in.VolumeML * effMW * 1e-3
		massMG := pureMassMG / purity
		concMGML := pureMassMG / in.VolumeML
		return withDensity(MolarityResult{
			Valid:       true,
			MassMG:      massMG,
			MassG:       massMG / 1000.0,
			MolarityMM:  in.MolarityMM,
			MolarityM:   in.MolarityMM / 1000.0,
			ConcMGPerML: concMGML,
			PercentWV:   concMGML / 10.0,
		})
	case "molarity_from_mass":
		if in.MWGPerMol <= 0 || in.VolumeML <= 0 || in.MassMG < 0 {
			return MolarityResult{Valid: false, Error: "分子量 (g/mol) 与溶液体积 (mL) 必须大于 0"}
		}
		activeMassMG := in.MassMG * purity
		mm := activeMassMG / (in.VolumeML * effMW * 1e-3)
		concMGML := activeMassMG / in.VolumeML
		return withDensity(MolarityResult{
			Valid:       true,
			MassMG:      in.MassMG,
			MassG:       in.MassMG / 1000.0,
			MolarityMM:  mm,
			MolarityM:   mm / 1000.0,
			ConcMGPerML: concMGML,
			PercentWV:   concMGML / 10.0,
		})
	case "percent_wv":
		if in.VolumeML <= 0 || in.PercentWV < 0 {
			return MolarityResult{Valid: false, Error: "溶液体积 (mL) 必须大于 0 且质量体积比不能为负"}
		}
		activeMassG := (in.PercentWV / 100.0) * in.VolumeML
		activeMassMG := activeMassG * 1000.0
		massMG := activeMassMG / purity
		mm := 0.0
		if effMW > 0 {
			mm = activeMassMG / (in.VolumeML * effMW * 1e-3)
		}
		return withDensity(MolarityResult{
			Valid:       true,
			MassMG:      massMG,
			MassG:       massMG / 1000.0,
			MolarityMM:  mm,
			MolarityM:   mm / 1000.0,
			ConcMGPerML: in.PercentWV * 10.0,
			PercentWV:   in.PercentWV,
		})
	case "mgml_to_mm":
		if in.MWGPerMol <= 0 || in.ConcMGPerML < 0 {
			return MolarityResult{Valid: false, Error: "分子量 (g/mol) 必须大于 0"}
		}
		mm := (in.ConcMGPerML * 1000.0 * purity) / effMW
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
