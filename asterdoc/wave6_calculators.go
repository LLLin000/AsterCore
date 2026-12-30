package asterdoc

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
)

// CentrifugeModel represents SC-15 persisted via calculator@1 (`mode: "formula"`, `inputs.calc_preset: "centrifuge"`).
type CentrifugeModel struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Mode        string  `json:"mode"` // "rpm_to_rcf" | "rcf_to_rpm"
	RotorName   string  `json:"rotorName,omitempty"`
	RadiusMM    float64 `json:"radiusMM"`
	RPM         float64 `json:"rpm"`
	RCF         float64 `json:"rcf"`
	MaxRotorRPM float64 `json:"maxRotorRPM,omitempty"`
	MaxRotorRCF float64 `json:"maxRotorRCF,omitempty"`
	DurationMin float64 `json:"durationMin,omitempty"`
	TempC       float64 `json:"tempC,omitempty"`
}

func IsCentrifugeCalculator(data map[string]any) bool {
	if data == nil {
		return false
	}
	if textValue(data, "kind") != "" && textValue(data, "kind") != "calculator" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(textValue(data, "mode")), "centrifuge") {
		return true
	}
	inMap, _ := data["inputs"].(map[string]any)
	return strings.EqualFold(textValue(inMap, "calc_preset"), "centrifuge")
}

func BlankCentrifugeModel() CentrifugeModel {
	return CentrifugeModel{
		ID: "calc-centrifuge", Title: "离心转速与离心力换算",
		Mode: "rcf_to_rpm", RotorName: "F45-24-11 (24孔微量转子)",
		RadiusMM: 85, RCF: 12000, MaxRotorRPM: 15000, MaxRotorRCF: 21300, DurationMin: 15, TempC: 4,
	}
}

func (m CentrifugeModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "calc-centrifuge")
	ev := scimath.ComputeCentrifuge(scimath.CentrifugeInput{
		Mode: m.Mode, RadiusMM: m.RadiusMM, RPM: m.RPM, RCF: m.RCF,
		MaxRotorRPM: m.MaxRotorRPM, MaxRotorRCF: m.MaxRotorRCF,
		DurationMin: m.DurationMin, TempC: m.TempC,
	})
	convMode := strings.ToLower(strings.TrimSpace(m.Mode))
	if convMode != "rpm_to_rcf" && convMode != "rcf_to_rpm" {
		if m.RPM > 0 && m.RCF == 0 {
			convMode = "rpm_to_rcf"
		} else {
			convMode = "rcf_to_rpm"
		}
	}
	out := map[string]any{
		"kind":   "calculator",
		"id":     id,
		"schema": 1,
		"title":  firstNonEmpty(m.Title, "离心转速与离心力换算"),
		"mode":   "centrifuge",
	}
	if strings.TrimSpace(m.RotorName) != "" {
		out["rotor_name"] = m.RotorName
	}
	if m.RadiusMM != 0 {
		out["r_mm"] = m.RadiusMM
	}
	if m.MaxRotorRPM != 0 {
		out["max_rotor_rpm"] = m.MaxRotorRPM
	}
	if m.MaxRotorRCF != 0 {
		out["max_rotor_rcf"] = m.MaxRotorRCF
	}
	if m.DurationMin != 0 {
		out["duration_min"] = m.DurationMin
	}
	if m.TempC != 0 {
		out["temp_c"] = m.TempC
	}
	if ev.Valid {
		// Minimal canonical format (D-XC13-1): persist only the independent input.
		if convMode == "rpm_to_rcf" {
			out["conv_mode"] = "rpm_to_rcf"
			out["rpm"] = m.RPM
		} else {
			out["rcf"] = m.RCF
		}
	} else {
		// Invalid model (SCI-002.5): preserve all user-supplied fields verbatim.
		out["conv_mode"] = convMode
		if m.RPM != 0 {
			out["rpm"] = m.RPM
		}
		if m.RCF != 0 {
			out["rcf"] = m.RCF
		}
	}
	return out
}

func ParseCentrifugeFromCalculator(data map[string]any) (CentrifugeModel, bool) {
	if !IsCentrifugeCalculator(data) {
		return CentrifugeModel{}, false
	}
	inMap, _ := data["inputs"].(map[string]any)
	pickNum := func(k string) float64 {
		if v, ok := numericValue(data[k]); ok {
			return v
		}
		v, _ := numericValue(inMap[k])
		return v
	}
	pickStr := func(k string) string {
		if s := strings.TrimSpace(textValue(data, k)); s != "" {
			return s
		}
		return strings.TrimSpace(textValue(inMap, k))
	}
	rMM := pickNum("r_mm")
	rpm := pickNum("rpm")
	rcf := pickNum("rcf")
	maxRPM := pickNum("max_rotor_rpm")
	maxRCF := pickNum("max_rotor_rcf")
	durMin := pickNum("duration_min")
	tempC := pickNum("temp_c")
	rotorPresetKey := pickStr("rotor")
	rotorName := pickStr("rotor_name")
	if p, ok := LookupCentrifugeRotorPreset(rotorPresetKey); ok {
		if rMM <= 0 {
			rMM = p.Radius
		}
		if maxRPM <= 0 {
			maxRPM = p.MaxRPM
		}
		if maxRCF <= 0 {
			maxRCF = p.MaxRCF
		}
		if rotorName == "" {
			rotorName = p.Name
		}
	}
	convMode := strings.ToLower(pickStr("conv_mode"))
	if convMode != "rpm_to_rcf" && convMode != "rcf_to_rpm" {
		if rpm > 0 && rcf == 0 {
			convMode = "rpm_to_rcf"
		} else {
			convMode = "rcf_to_rpm"
		}
	}
	if rMM > 0 {
		ev := scimath.ComputeCentrifuge(scimath.CentrifugeInput{
			Mode: convMode, RadiusMM: rMM, RPM: rpm, RCF: rcf,
			MaxRotorRPM: maxRPM, MaxRotorRCF: maxRCF, DurationMin: durMin, TempC: tempC,
		})
		if ev.Valid {
			if convMode == "rcf_to_rpm" && rpm == 0 {
				rpm = ev.RPM
			} else if convMode == "rpm_to_rcf" && rcf == 0 {
				rcf = ev.RCF
			}
		}
	}
	return CentrifugeModel{
		ID:          textValue(data, "id"),
		Title:       firstNonEmpty(textValue(data, "title"), "离心转速与离心力换算"),
		Mode:        convMode,
		RotorName:   rotorName,
		RadiusMM:    rMM,
		RPM:         rpm,
		RCF:         rcf,
		MaxRotorRPM: maxRPM,
		MaxRotorRCF: maxRCF,
		DurationMin: durMin,
		TempC:       tempC,
	}, true
}

// MolarityModel represents SC-16 persisted via calculator@1 (`mode: "molarity"` or legacy `inputs.calc_preset: "molarity"`).
type MolarityModel struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Mode          string  `json:"mode"` // "mass_from_molarity" | "molarity_from_mass" | "percent_wv" | "mgml_to_mm"
	SoluteName    string  `json:"soluteName"`
	MWGPerMol     float64 `json:"mwGPerMol"`
	MolarityMM    float64 `json:"molarityMM"`
	VolumeML      float64 `json:"volumeML"`
	MassMG        float64 `json:"massMG,omitempty"`
	PercentWV     float64 `json:"percentWV,omitempty"`
	ConcMGPerML   float64 `json:"concMGPerML,omitempty"`
	PurityPct     float64 `json:"purityPct,omitempty"`
	SaltFactor    float64 `json:"saltFactor,omitempty"`
	DensityGPerML float64 `json:"densityGPerML,omitempty"`
}

func IsMolarityCalculator(data map[string]any) bool {
	if data == nil {
		return false
	}
	if textValue(data, "kind") != "" && textValue(data, "kind") != "calculator" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(textValue(data, "mode")), "molarity") {
		return true
	}
	inMap, _ := data["inputs"].(map[string]any)
	return strings.EqualFold(textValue(inMap, "calc_preset"), "molarity")
}

func BlankMolarityModel() MolarityModel {
	return MolarityModel{
		ID: "calc-molarity", Title: "摩尔与质量体积配液计算",
		Mode: "mass_from_molarity", SoluteName: "NaCl", MWGPerMol: 58.44, MolarityMM: 150, VolumeML: 500,
	}
}

func (m MolarityModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "calc-molarity")
	ev := scimath.ComputeMolarity(scimath.MolarityInput{
		Mode: m.Mode, SoluteName: m.SoluteName, MWGPerMol: m.MWGPerMol,
		MolarityMM: m.MolarityMM, VolumeML: m.VolumeML, MassMG: m.MassMG,
		PercentWV: m.PercentWV, ConcMGPerML: m.ConcMGPerML,
		PurityPct: m.PurityPct, SaltFactor: m.SaltFactor, DensityGPerML: m.DensityGPerML,
	})
	convMode := strings.ToLower(strings.TrimSpace(m.Mode))
	switch convMode {
	case "mass_from_molarity", "molarity_from_mass", "percent_wv", "mgml_to_mm":
	default:
		switch {
		case m.MassMG > 0 && m.MolarityMM == 0:
			convMode = "molarity_from_mass"
		case m.PercentWV > 0 && m.MolarityMM == 0:
			convMode = "percent_wv"
		case m.ConcMGPerML > 0 && m.MolarityMM == 0:
			convMode = "mgml_to_mm"
		default:
			convMode = "mass_from_molarity"
		}
	}
	out := map[string]any{
		"kind":   "calculator",
		"id":     id,
		"schema": 1,
		"title":  firstNonEmpty(m.Title, "摩尔与质量体积配液计算"),
		"mode":   "molarity",
	}
	if strings.TrimSpace(m.SoluteName) != "" {
		out["solute_name"] = m.SoluteName
	}
	if m.MWGPerMol != 0 {
		out["mw"] = m.MWGPerMol
	}
	if m.VolumeML != 0 {
		out["vol_ml"] = m.VolumeML
	}
	if m.PurityPct != 0 {
		out["purity_pct"] = m.PurityPct
	}
	if m.SaltFactor != 0 {
		out["salt_factor"] = m.SaltFactor
	}
	if m.DensityGPerML != 0 {
		out["density_g_ml"] = m.DensityGPerML
	}
	if ev.Valid {
		// Minimal canonical format (D-XC13-1): emit only the independent target input.
		switch convMode {
		case "molarity_from_mass":
			out["mass_mg"] = m.MassMG
		case "percent_wv":
			out["percent_wv"] = m.PercentWV
		case "mgml_to_mm":
			out["conc_mg_ml"] = m.ConcMGPerML
		default:
			out["conc_mm"] = m.MolarityMM
		}
	} else {
		// Invalid model (SCI-002.5): preserve all user-supplied fields verbatim.
		out["conv_mode"] = convMode
		if m.MolarityMM != 0 {
			out["conc_mm"] = m.MolarityMM
		}
		if m.MassMG != 0 {
			out["mass_mg"] = m.MassMG
		}
		if m.PercentWV != 0 {
			out["percent_wv"] = m.PercentWV
		}
		if m.ConcMGPerML != 0 {
			out["conc_mg_ml"] = m.ConcMGPerML
		}
	}
	return out
}

func ParseMolarityFromCalculator(data map[string]any) (MolarityModel, bool) {
	if !IsMolarityCalculator(data) {
		return MolarityModel{}, false
	}
	inMap, _ := data["inputs"].(map[string]any)
	pickNum := func(k string) float64 {
		if v, ok := numericValue(data[k]); ok {
			return v
		}
		v, _ := numericValue(inMap[k])
		return v
	}
	pickStr := func(k string) string {
		if s := strings.TrimSpace(textValue(data, k)); s != "" {
			return s
		}
		return strings.TrimSpace(textValue(inMap, k))
	}
	solutePresetKey := pickStr("solute")
	solute := firstNonEmpty(pickStr("solute_name"), solutePresetKey)
	mw := pickNum("mw")
	density := pickNum("density_g_ml")
	if p, ok := LookupMolaritySolutePreset(solutePresetKey); ok {
		if mw <= 0 {
			mw = p.MW
		}
		if density <= 0 && p.Density > 0 {
			density = p.Density
		}
		if solute == "" || strings.EqualFold(solute, p.Key) {
			solute = p.Name
		}
	}
	mm := pickNum("conc_mm")
	vol := pickNum("vol_ml")
	mg := pickNum("mass_mg")
	pct := pickNum("percent_wv")
	concMGML := pickNum("conc_mg_ml")
	purity := pickNum("purity_pct")
	salt := pickNum("salt_factor")
	convMode := strings.ToLower(pickStr("conv_mode"))
	switch convMode {
	case "mass_from_molarity", "molarity_from_mass", "percent_wv", "mgml_to_mm":
	default:
		switch {
		case mg > 0 && mm == 0:
			convMode = "molarity_from_mass"
		case pct > 0 && mm == 0:
			convMode = "percent_wv"
		case concMGML > 0 && mm == 0:
			convMode = "mgml_to_mm"
		default:
			convMode = "mass_from_molarity"
		}
	}
	if mw > 0 && vol > 0 {
		ev := scimath.ComputeMolarity(scimath.MolarityInput{
			Mode: convMode, SoluteName: solute, MWGPerMol: mw,
			MolarityMM: mm, VolumeML: vol, MassMG: mg,
			PercentWV: pct, ConcMGPerML: concMGML,
			PurityPct: purity, SaltFactor: salt, DensityGPerML: density,
		})
		if ev.Valid {
			if mm == 0 {
				mm = ev.MolarityMM
			}
			if mg == 0 {
				mg = ev.MassMG
			}
			if pct == 0 {
				pct = ev.PercentWV
			}
			if concMGML == 0 {
				concMGML = ev.ConcMGPerML
			}
		}
	}
	return MolarityModel{
		ID:            textValue(data, "id"),
		Title:         firstNonEmpty(textValue(data, "title"), "摩尔与质量体积配液计算"),
		Mode:          convMode,
		SoluteName:    solute,
		MWGPerMol:     mw,
		MolarityMM:    mm,
		VolumeML:      vol,
		MassMG:        mg,
		PercentWV:     pct,
		ConcMGPerML:   concMGML,
		PurityPct:     purity,
		SaltFactor:    salt,
		DensityGPerML: density,
	}, true
}

// ReagentBudgetItem tracks one reagent or consumable line linked against pantry:// stock (SC-17).
type ReagentBudgetItem struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	PantryURI      string  `json:"pantryURI"`
	RequiredQty    float64 `json:"requiredQty"`
	AvailableStock float64 `json:"availableStock"`
	Unit           string  `json:"unit"`
	StockUnit      string  `json:"stockUnit,omitempty"`
	Critical       bool    `json:"critical,omitempty"`
	VerifiedLot    string  `json:"verifiedLot,omitempty"`
	Confirmed      bool    `json:"confirmed,omitempty"`
}

// ReagentBudgetModel is SC-17 persisted via data_table@1 (`schema_id: "reagent_budget"`).
type ReagentBudgetModel struct {
	ID    string              `json:"id"`
	Title string              `json:"title"`
	Items []ReagentBudgetItem `json:"items,omitempty"`
}

// ReagentBudgetEval computes stock sufficiency and shortage flags.
type ReagentBudgetEval struct {
	TotalItems    int      `json:"totalItems"`
	ShortageCount int      `json:"shortageCount"`
	VerifiedCount int      `json:"verifiedCount"`
	Warnings      []string `json:"warnings,omitempty"`
	Blocks        []string `json:"blocks,omitempty"`
}

func IsReagentBudgetModule(data map[string]any) bool {
	if data == nil {
		return false
	}
	if textValue(data, "kind") != "" && textValue(data, "kind") != "data_table" {
		return false
	}
	return strings.EqualFold(textValue(data, "schema_id"), "reagent_budget")
}

func BlankReagentBudgetModel() ReagentBudgetModel {
	return ReagentBudgetModel{ID: "table-budget", Title: "试剂与耗材预算校验"}
}

func EvaluateReagentBudget(m ReagentBudgetModel) ReagentBudgetEval {
	ev := ReagentBudgetEval{TotalItems: len(m.Items)}
	for _, it := range m.Items {
		if it.Confirmed {
			ev.VerifiedCount++
		}
		if math.IsNaN(it.RequiredQty) || math.IsInf(it.RequiredQty, 0) || it.RequiredQty < 0 ||
			math.IsNaN(it.AvailableStock) || math.IsInf(it.AvailableStock, 0) || it.AvailableStock < 0 {
			ev.Blocks = append(ev.Blocks, fmt.Sprintf("数量无效：%s 需求与库存必须为非负有效数值", it.Name))
			continue
		}
		avail := it.AvailableStock
		stockUnit := strings.TrimSpace(it.StockUnit)
		reqUnit := strings.TrimSpace(it.Unit)
		if stockUnit != "" && reqUnit != "" && !strings.EqualFold(scimath.NormalizeUnit(stockUnit), scimath.NormalizeUnit(reqUnit)) {
			conv, ok, same := scimath.Convert(it.AvailableStock, stockUnit, reqUnit)
			if !ok || !same {
				ev.Blocks = append(ev.Blocks, fmt.Sprintf("量纲不兼容：%s 需求单位（%s）与库存单位（%s）无法换算", it.Name, reqUnit, stockUnit))
				continue
			}
			avail = conv
		}
		if it.RequiredQty > avail+1e-6 {
			ev.ShortageCount++
			msg := fmt.Sprintf("库存不足：%s 需 %.1f %s，库存余量仅 %.1f %s", it.Name, it.RequiredQty, reqUnit, avail, reqUnit)
			if it.Critical {
				ev.Blocks = append(ev.Blocks, msg)
			} else {
				ev.Warnings = append(ev.Warnings, msg)
			}
		}
	}
	return ev
}

func (m ReagentBudgetModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "table-budget")
	rows := make([]any, 0, len(m.Items))
	for i, it := range m.Items {
		row := map[string]any{
			"item_id":         firstNonEmpty(it.ID, fmt.Sprintf("item-%d", i+1)),
			"name":            it.Name,
			"required_qty":    it.RequiredQty,
			"available_stock": it.AvailableStock,
			"unit":            it.Unit,
		}
		if strings.TrimSpace(it.PantryURI) != "" {
			row["pantry_uri"] = it.PantryURI
		}
		if strings.TrimSpace(it.StockUnit) != "" {
			row["stock_unit"] = it.StockUnit
		}
		if it.Critical {
			row["critical"] = true
		}
		if strings.TrimSpace(it.VerifiedLot) != "" {
			row["verified_lot"] = it.VerifiedLot
		}
		if it.Confirmed {
			row["confirmed"] = true
		}
		rows = append(rows, row)
	}
	return map[string]any{
		"kind":      "data_table",
		"id":        id,
		"schema":    1,
		"title":     firstNonEmpty(m.Title, "试剂与耗材预算校验"),
		"schema_id": "reagent_budget",
		"rows":      rows,
	}
}

func ParseReagentBudget(data map[string]any) (ReagentBudgetModel, bool) {
	if !IsReagentBudgetModule(data) {
		return ReagentBudgetModel{}, false
	}
	out := ReagentBudgetModel{ID: textValue(data, "id"), Title: firstNonEmpty(textValue(data, "title"), "试剂与耗材预算校验")}
	for i, rm := range mapSlice(data["rows"]) {
		req, _ := numericValue(rm["required_qty"])
		avail, _ := numericValue(rm["available_stock"])
		crit, _ := rm["critical"].(bool)
		conf, _ := rm["confirmed"].(bool)
		out.Items = append(out.Items, ReagentBudgetItem{
			ID:             firstNonEmpty(textValue(rm, "item_id"), fmt.Sprintf("item-%d", i+1)),
			Name:           textValue(rm, "name"),
			PantryURI:      textValue(rm, "pantry_uri"),
			RequiredQty:    req,
			AvailableStock: avail,
			Unit:           textValue(rm, "unit"),
			StockUnit:      textValue(rm, "stock_unit"),
			Critical:       crit,
			VerifiedLot:    textValue(rm, "verified_lot"),
			Confirmed:      conf,
		})
	}
	return out, true
}
