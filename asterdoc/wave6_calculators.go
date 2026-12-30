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
	rpmOut, rcfOut := m.RPM, m.RCF
	if ev.Valid {
		rpmOut, rcfOut = ev.RPM, ev.RCF
	}
	inMap := map[string]any{
		"calc_preset":   "centrifuge",
		"conv_mode":     firstNonEmpty(m.Mode, "rcf_to_rpm"),
		"rotor_name":    m.RotorName,
		"r_mm":          m.RadiusMM,
		"rpm":           rpmOut,
		"rcf":           rcfOut,
		"max_rotor_rpm": m.MaxRotorRPM,
		"max_rotor_rcf": m.MaxRotorRCF,
		"duration_min":  m.DurationMin,
		"temp_c":        m.TempC,
	}
	return map[string]any{
		"kind":        "calculator",
		"id":          id,
		"schema":      1,
		"title":       firstNonEmpty(m.Title, "离心转速与离心力换算"),
		"mode":        "formula",
		"formula":     "0.00001118 * (r_mm / 10) * rpm * rpm",
		"result_unit": "1",
		"inputs":      inMap,
	}
}

func ParseCentrifugeFromCalculator(data map[string]any) (CentrifugeModel, bool) {
	if !IsCentrifugeCalculator(data) {
		return CentrifugeModel{}, false
	}
	inMap, _ := data["inputs"].(map[string]any)
	rMM, _ := numericValue(inMap["r_mm"])
	rpm, _ := numericValue(inMap["rpm"])
	rcf, _ := numericValue(inMap["rcf"])
	maxRPM, _ := numericValue(inMap["max_rotor_rpm"])
	maxRCF, _ := numericValue(inMap["max_rotor_rcf"])
	durMin, _ := numericValue(inMap["duration_min"])
	tempC, _ := numericValue(inMap["temp_c"])
	return CentrifugeModel{
		ID:          textValue(data, "id"),
		Title:       firstNonEmpty(textValue(data, "title"), "离心转速与离心力换算"),
		Mode:        firstNonEmpty(textValue(inMap, "conv_mode"), "rcf_to_rpm"),
		RotorName:   textValue(inMap, "rotor_name"),
		RadiusMM:    rMM,
		RPM:         rpm,
		RCF:         rcf,
		MaxRotorRPM: maxRPM,
		MaxRotorRCF: maxRCF,
		DurationMin: durMin,
		TempC:       tempC,
	}, true
}

// MolarityModel represents SC-16 persisted via calculator@1 (`mode: "formula"`, `inputs.calc_preset: "molarity"`).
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
	concMMOut, massMGOut, pctOut, concMGMLOut := m.MolarityMM, m.MassMG, m.PercentWV, m.ConcMGPerML
	if ev.Valid {
		concMMOut, massMGOut, pctOut, concMGMLOut = ev.MolarityMM, ev.MassMG, ev.PercentWV, ev.ConcMGPerML
	}
	inMap := map[string]any{
		"calc_preset": "molarity",
		"conv_mode":   firstNonEmpty(m.Mode, "mass_from_molarity"),
		"solute_name": m.SoluteName,
		"mw":          m.MWGPerMol,
		"conc_mm":     concMMOut,
		"vol_ml":      m.VolumeML,
		"mass_mg":     massMGOut,
		"percent_wv":  pctOut,
	}
	if concMGMLOut != 0 {
		inMap["conc_mg_ml"] = concMGMLOut
	}
	if m.PurityPct != 0 {
		inMap["purity_pct"] = m.PurityPct
	}
	if m.SaltFactor != 0 {
		inMap["salt_factor"] = m.SaltFactor
	}
	if m.DensityGPerML != 0 {
		inMap["density_g_ml"] = m.DensityGPerML
	}
	return map[string]any{
		"kind":        "calculator",
		"id":          id,
		"schema":      1,
		"title":       firstNonEmpty(m.Title, "摩尔与质量体积配液计算"),
		"mode":        "formula",
		"formula":     "conc_mm * vol_ml * mw * 0.001",
		"result_unit": "mg",
		"inputs":      inMap,
	}
}

func ParseMolarityFromCalculator(data map[string]any) (MolarityModel, bool) {
	if !IsMolarityCalculator(data) {
		return MolarityModel{}, false
	}
	inMap, _ := data["inputs"].(map[string]any)
	mw, _ := numericValue(inMap["mw"])
	mm, _ := numericValue(inMap["conc_mm"])
	vol, _ := numericValue(inMap["vol_ml"])
	mg, _ := numericValue(inMap["mass_mg"])
	pct, _ := numericValue(inMap["percent_wv"])
	concMGML, _ := numericValue(inMap["conc_mg_ml"])
	purity, _ := numericValue(inMap["purity_pct"])
	salt, _ := numericValue(inMap["salt_factor"])
	density, _ := numericValue(inMap["density_g_ml"])
	return MolarityModel{
		ID:            textValue(data, "id"),
		Title:         firstNonEmpty(textValue(data, "title"), "摩尔与质量体积配液计算"),
		Mode:          firstNonEmpty(textValue(inMap, "conv_mode"), "mass_from_molarity"),
		SoluteName:    textValue(inMap, "solute_name"),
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
	cols := []map[string]any{
		{"key": "item_id", "label": "物料 ID", "value_kind": "text"},
		{"key": "name", "label": "试剂/耗材名称", "value_kind": "text"},
		{"key": "pantry_uri", "label": "库存索引", "value_kind": "text"},
		{"key": "required_qty", "label": "需求总量", "value_kind": "number", "min": 0},
		{"key": "available_stock", "label": "现有库存", "value_kind": "number", "min": 0},
		{"key": "unit", "label": "单位", "value_kind": "text"},
	}
	rows := make([]any, 0, len(m.Items))
	for _, it := range m.Items {
		rows = append(rows, map[string]any{
			"item_id":         it.ID,
			"name":            it.Name,
			"pantry_uri":      it.PantryURI,
			"required_qty":    it.RequiredQty,
			"available_stock": it.AvailableStock,
			"unit":            it.Unit,
			"critical":        it.Critical,
			"verified_lot":    it.VerifiedLot,
			"confirmed":       it.Confirmed,
		})
	}
	return map[string]any{
		"kind":      "data_table",
		"id":        id,
		"schema":    1,
		"title":     firstNonEmpty(m.Title, "试剂与耗材预算校验"),
		"schema_id": "reagent_budget",
		"columns":   cols,
		"rows":      rows,
	}
}

func ParseReagentBudget(data map[string]any) (ReagentBudgetModel, bool) {
	if !IsReagentBudgetModule(data) {
		return ReagentBudgetModel{}, false
	}
	out := ReagentBudgetModel{ID: textValue(data, "id"), Title: firstNonEmpty(textValue(data, "title"), "试剂与耗材预算校验")}
	for _, rm := range mapSlice(data["rows"]) {
		req, _ := numericValue(rm["required_qty"])
		avail, _ := numericValue(rm["available_stock"])
		crit, _ := rm["critical"].(bool)
		conf, _ := rm["confirmed"].(bool)
		out.Items = append(out.Items, ReagentBudgetItem{
			ID:             textValue(rm, "item_id"),
			Name:           textValue(rm, "name"),
			PantryURI:      textValue(rm, "pantry_uri"),
			RequiredQty:    req,
			AvailableStock: avail,
			Unit:           textValue(rm, "unit"),
			Critical:       crit,
			VerifiedLot:    textValue(rm, "verified_lot"),
			Confirmed:      conf,
		})
	}
	return out, true
}
