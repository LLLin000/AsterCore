package asterdoc

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
)

// RotorPresetSpec defines a built-in centrifuge rotor specification shared
// across parser inference and UI defaults (AGT-001 / AGT-004).
type RotorPresetSpec struct {
	Key    string
	Name   string
	Radius float64
	MaxRPM float64
	MaxRCF float64
}

// SolutePresetSpec defines a built-in reagent solute preset for molarity
// calculations (AGT-001 / AGT-004).
type SolutePresetSpec struct {
	Key     string
	Name    string
	MW      float64
	Density float64
}

var builtinRotorPresets = []RotorPresetSpec{
	{Key: "f45", Name: "F45-24-11 (24孔微量转子)", Radius: 85, MaxRPM: 15000, MaxRCF: 21300},
	{Key: "a462", Name: "A-4-62 (水平吊篮转子)", Radius: 180, MaxRPM: 4000, MaxRCF: 3220},
	{Key: "fa45", Name: "FA-45-30-11 (高速角转子)", Radius: 95, MaxRPM: 14000, MaxRCF: 20800},
	{Key: "a2mtp", Name: "A-2-MTP (96孔板水平转子)", Radius: 146, MaxRPM: 4000, MaxRCF: 2250},
}

var builtinSolutePresets = []SolutePresetSpec{
	{Key: "nacl", Name: "NaCl", MW: 58.44},
	{Key: "tris", Name: "Tris", MW: 121.14},
	{Key: "bsa", Name: "BSA", MW: 66430},
	{Key: "etoh", Name: "EtOH", MW: 46.07, Density: 0.789},
}

// LookupCentrifugeRotorPreset resolves a rotor key or name prefix case-insensitively.
func LookupCentrifugeRotorPreset(key string) (RotorPresetSpec, bool) {
	norm := strings.ToLower(strings.TrimSpace(key))
	if norm == "" {
		return RotorPresetSpec{}, false
	}
	for _, p := range builtinRotorPresets {
		pNameLow := strings.ToLower(p.Name)
		if norm == p.Key || norm == pNameLow || strings.HasPrefix(pNameLow, norm) {
			return p, true
		}
	}
	return RotorPresetSpec{}, false
}

// LookupMolaritySolutePreset resolves a common solute key or name case-insensitively.
func LookupMolaritySolutePreset(key string) (SolutePresetSpec, bool) {
	norm := strings.ToLower(strings.TrimSpace(key))
	if norm == "" {
		return SolutePresetSpec{}, false
	}
	for _, p := range builtinSolutePresets {
		if norm == p.Key || norm == strings.ToLower(p.Name) {
			return p, true
		}
	}
	return SolutePresetSpec{}, false
}

// NormalizeUnitAlias converts ASCII/Greek equivalent unit spellings to the
// canonical micro-sign form used across scimath/asterdoc/vizui (AGT-004).
func NormalizeUnitAlias(u string) string {
	u = strings.TrimSpace(u)
	switch u {
	case "uM", "μM":
		return "µM"
	case "ug/mL", "μg/mL":
		return "µg/mL"
	case "U/uL", "U/μL":
		return "U/µL"
	case "uL", "μL":
		return "µL"
	default:
		return u
	}
}

// DefaultColumnsForSchemaID returns a fresh copy of the canonical columns list
// for built-in data_table schema_id values so minimal YAML need not repeat
// boilerplate column definitions (AGT-001).
func DefaultColumnsForSchemaID(schemaID string) []any {
	switch strings.ToLower(strings.TrimSpace(schemaID)) {
	case "reagent_budget":
		return []any{
			map[string]any{"key": "item_id", "label": "物料 ID", "value_kind": "text"},
			map[string]any{"key": "name", "label": "试剂/耗材名称", "value_kind": "text"},
			map[string]any{"key": "pantry_uri", "label": "库存索引", "value_kind": "text"},
			map[string]any{"key": "required_qty", "label": "需求总量", "value_kind": "number", "min": 0},
			map[string]any{"key": "available_stock", "label": "现有库存", "value_kind": "number", "min": 0},
			map[string]any{"key": "unit", "label": "单位", "value_kind": "text"},
			map[string]any{"key": "stock_unit", "label": "库存单位", "value_kind": "text"},
		}
	case "aliquot_transfer":
		return []any{
			map[string]any{"key": "row_id", "label": "转移 ID", "value_kind": "text"},
			map[string]any{"key": "source_id", "label": "来源管", "value_kind": "text"},
			map[string]any{"key": "sample_id", "label": "样本 ID", "value_kind": "text"},
			map[string]any{"key": "stock_vol_ul", "label": "母液体积", "value_kind": "number", "unit": "uL", "min": 0},
			map[string]any{"key": "dead_vol_ul", "label": "死体积", "value_kind": "number", "unit": "uL", "min": 0},
			map[string]any{"key": "aliquot_vol_ul", "label": "单管分装", "value_kind": "number", "unit": "uL", "min": 0},
			map[string]any{"key": "dest_count", "label": "分装管数", "value_kind": "number", "min": 1},
			map[string]any{"key": "dest_ids_text", "label": "目标分装管", "value_kind": "text"},
			map[string]any{"key": "target_branch", "label": "下游去向", "value_kind": "text"},
		}
	case "allocation_matrix":
		return []any{
			map[string]any{"key": "sample_id", "label": "样本 ID", "value_kind": "text"},
			map[string]any{"key": "group", "label": "分组", "value_kind": "text"},
			map[string]any{"key": "role", "label": "角色", "value_kind": "categorical", "options": []any{"sample", "negative_control", "positive_control", "blank"}},
		}
	case "factorial_matrix":
		return []any{
			map[string]any{"key": "cell_id", "label": "条件 ID", "value_kind": "text"},
			map[string]any{"key": "group_label", "label": "条件组合", "value_kind": "text"},
			map[string]any{"key": "role", "label": "角色", "value_kind": "categorical", "options": []any{"control", "treatment", "positive_control", "blank"}},
			map[string]any{"key": "independent_n", "label": "独立样本 n", "value_kind": "number", "min": 0},
			map[string]any{"key": "tech_replicates", "label": "技术复孔", "value_kind": "number", "min": 1},
			map[string]any{"key": "block_id", "label": "区组", "value_kind": "text"},
			map[string]any{"key": "random_order", "label": "随机序", "value_kind": "number", "min": 0},
		}
	case "randomization_blinding":
		return []any{
			map[string]any{"key": "unit_id", "label": "独立实验单位", "value_kind": "text"},
			map[string]any{"key": "stratum", "label": "分层", "value_kind": "text"},
			map[string]any{"key": "block_id", "label": "区组", "value_kind": "text"},
			map[string]any{"key": "arm", "label": "分组", "value_kind": "text"},
			map[string]any{"key": "blind_code", "label": "盲码", "value_kind": "text"},
		}
	case "group_compare":
		return []any{
			map[string]any{"key": "group", "label": "组别", "value_kind": "text"},
			map[string]any{"key": "sample_id", "label": "独立样本 ID", "value_kind": "text"},
			map[string]any{"key": "pair_id", "label": "配对 ID", "value_kind": "text"},
			map[string]any{"key": "gene", "label": "基因/指标", "value_kind": "text"},
			map[string]any{"key": "tech_rep", "label": "技术复孔", "value_kind": "text"},
			map[string]any{"key": "value", "label": "实测值", "value_kind": "number"},
		}
	case "multilayer_stack":
		return []any{
			map[string]any{"key": "layer_id", "label": "层 ID", "value_kind": "text"},
			map[string]any{"key": "name", "label": "层名称", "value_kind": "text"},
			map[string]any{"key": "material", "label": "材料/组分", "value_kind": "text"},
			map[string]any{"key": "planned_um", "label": "计划厚度", "value_kind": "number", "unit": "um", "min": 0},
		}
	default:
		return nil
	}
}

// ValidateMasterMixDualTrack fails closed with an actionable field-path error
// whenever legacy top-level fields and inputs.* / canonical top-level fields
// both appear with contradicting values (AGT-003 / D-XC13-3).
func ValidateMasterMixDualTrack(data map[string]any) error {
	if data == nil {
		return nil
	}
	inMap, _ := data["inputs"].(map[string]any)
	checkFloat := func(nameA string, valA float64, hasA bool, nameB string, valB float64, hasB bool) error {
		if !hasA || !hasB {
			return nil
		}
		if math.Abs(valA-valB) > 1e-6 {
			return fmt.Errorf("conflicting dual-track fields: %s=%v vs %s=%v (keep only one canonical key)", nameA, valA, nameB, valB)
		}
		return nil
	}

	sc, hasSC := numericValue(data["sample_count"])
	rcTop, hasRCTop := numericValue(data["reaction_count"])
	rcIn, hasRCIn := numericValue(inMap["reaction_count"])
	if err := checkFloat("sample_count", sc, hasSC, "reaction_count", rcTop, hasRCTop); err != nil {
		return err
	}
	if err := checkFloat("sample_count", sc, hasSC, "inputs.reaction_count", rcIn, hasRCIn); err != nil {
		return err
	}
	if err := checkFloat("reaction_count", rcTop, hasRCTop, "inputs.reaction_count", rcIn, hasRCIn); err != nil {
		return err
	}

	var vpuUL float64
	var hasVPU bool
	if vpu, ok := data["volume_per_unit"].(map[string]any); ok {
		if qv, qok := numericValue(vpu["value"]); qok {
			u := strings.ToLower(strings.TrimSpace(NormalizeUnitAlias(textValue(vpu, "unit"))))
			switch u {
			case "", "ul", "µl":
				vpuUL, hasVPU = qv, true
			case "ml":
				vpuUL, hasVPU = qv*1000, true
			default:
				if conv, okConv, same := scimath.Convert(qv, textValue(vpu, "unit"), "uL"); okConv && same {
					vpuUL, hasVPU = conv, true
				}
			}
		}
	}
	rvTop, hasRVTop := numericValue(data["reaction_vol_ul"])
	rvIn, hasRVIn := numericValue(inMap["reaction_vol_ul"])
	if err := checkFloat("volume_per_unit", vpuUL, hasVPU, "reaction_vol_ul", rvTop, hasRVTop); err != nil {
		return err
	}
	if err := checkFloat("volume_per_unit", vpuUL, hasVPU, "inputs.reaction_vol_ul", rvIn, hasRVIn); err != nil {
		return err
	}
	if err := checkFloat("reaction_vol_ul", rvTop, hasRVTop, "inputs.reaction_vol_ul", rvIn, hasRVIn); err != nil {
		return err
	}

	ex, hasEx := numericValue(data["excess_ratio"])
	opTop, hasOPTop := numericValue(data["overage_pct"])
	opIn, hasOPIn := numericValue(inMap["overage_pct"])
	if err := checkFloat("excess_ratio*100", ex*100.0, hasEx, "overage_pct", opTop, hasOPTop); err != nil {
		return err
	}
	if err := checkFloat("excess_ratio*100", ex*100.0, hasEx, "inputs.overage_pct", opIn, hasOPIn); err != nil {
		return err
	}
	if err := checkFloat("overage_pct", opTop, hasOPTop, "inputs.overage_pct", opIn, hasOPIn); err != nil {
		return err
	}
	return nil
}

// InferMasterMixComponentMode resolves comp_mode deterministically from explicit
// comp_mode, shorthand unit/role, or populated fields (AGT-002).
func InferMasterMixComponentMode(cm map[string]any) (scimath.MasterMixComponentMode, error) {
	if explicit := strings.TrimSpace(textValue(cm, "comp_mode")); explicit != "" {
		switch scimath.MasterMixComponentMode(explicit) {
		case scimath.MasterMixModeConc, scimath.MasterMixModePercent, scimath.MasterMixModeFixedVol, scimath.MasterMixModeBalanceWater:
			return scimath.MasterMixComponentMode(explicit), nil
		default:
			return "", fmt.Errorf("invalid comp_mode %q (valid: concentration | percent | fixed_vol | balance_water)", explicit)
		}
	}
	role := strings.ToLower(strings.TrimSpace(textValue(cm, "role")))
	rawUnit := NormalizeUnitAlias(firstNonEmpty(textValue(cm, "unit"), textValue(cm, "final_unit"), textValue(cm, "conc_unit")))
	unitLow := strings.ToLower(rawUnit)
	if role == "water" || unitLow == "balance" || unitLow == "balance_water" {
		return scimath.MasterMixModeBalanceWater, nil
	}
	_, hasPerRxn := numericValue(cm["per_rxn_ul"])
	_, hasTargetPct := numericValue(cm["target_percent"])
	_, hasStockConc := numericValue(cm["stock_conc"])
	_, hasFinalConc := numericValue(cm["final_conc"])
	_, hasStock := numericValue(cm["stock"])
	_, hasTarget := numericValue(cm["target"])

	if unitLow == "%" || (hasTargetPct && !hasStockConc && !hasFinalConc && !hasPerRxn) {
		return scimath.MasterMixModePercent, nil
	}
	if rawUnit == "µL" || unitLow == "ul" || (hasPerRxn && !hasStockConc && !hasFinalConc && !hasTargetPct) {
		return scimath.MasterMixModeFixedVol, nil
	}
	if hasStockConc || hasFinalConc || hasStock || hasTarget || rawUnit != "" {
		switch rawUnit {
		case "X", "x", "M", "mM", "µM", "nM", "mg/mL", "µg/mL", "ng/mL", "U/µL", "U/mL":
			return scimath.MasterMixModeConc, nil
		default:
			if hasStockConc || hasFinalConc || hasStock || hasTarget {
				return scimath.MasterMixModeConc, nil
			}
			return "", fmt.Errorf("cannot infer comp_mode for component %q with unit %q", textValue(cm, "name"), rawUnit)
		}
	}
	nameLow := strings.ToLower(strings.TrimSpace(textValue(cm, "name")))
	if strings.Contains(nameLow, "water") || strings.Contains(nameLow, "h2o") || strings.Contains(nameLow, "补水") || strings.Contains(nameLow, "无菌水") {
		return scimath.MasterMixModeBalanceWater, nil
	}
	return scimath.MasterMixModeFixedVol, nil
}

// ValidateAliquotDestConsistency ensures dest_count (when supplied) matches len(dest_ids) (AGT-003 / D-XC13-3).
func ValidateAliquotDestConsistency(data map[string]any) error {
	for i, rm := range mapSlice(data["rows"]) {
		dests := stringList(rm, "dest_ids")
		if len(dests) == 0 {
			continue
		}
		if dc, hasDC := numericValue(rm["dest_count"]); hasDC && int(math.Round(dc)) != len(dests) {
			rowLabel := firstNonEmpty(textValue(rm, "row_id"), textValue(rm, "source_id"), fmt.Sprintf("rows[%d]", i))
			return fmt.Errorf("aliquot_transfer %s: dest_count=%v conflicts with len(dest_ids)=%d (omit dest_count; backend derives it from dest_ids)", rowLabel, dc, len(dests))
		}
	}
	return nil
}

// ValidateFactorialConsistency rejects contradictory factor_<i> mirrors when
// canonical factor_values are also supplied (AGT-003 / D-XC13-3).
func ValidateFactorialConsistency(data map[string]any) error {
	rows := mapSlice(data["rows"])
	var factorNames []string
	seen := map[string]bool{}
	for _, rm := range rows {
		if textValue(rm, "_meta") != "factorial_axes" {
			continue
		}
		for _, fm := range mapSlice(rm["factors"]) {
			name := strings.TrimSpace(textValue(fm, "name"))
			if name != "" && !seen[name] {
				seen[name] = true
				factorNames = append(factorNames, name)
			}
		}
	}
	if len(factorNames) == 0 {
		return nil
	}
	for i, rm := range rows {
		if textValue(rm, "_meta") == "factorial_axes" {
			continue
		}
		fvMap, ok := rm["factor_values"].(map[string]any)
		if !ok {
			continue
		}
		cellLabel := firstNonEmpty(textValue(rm, "cell_id"), textValue(rm, "group_label"), fmt.Sprintf("rows[%d]", i))
		for fi, fname := range factorNames {
			mirrorKey := fmt.Sprintf("factor_%d", fi+1)
			mirrorRaw, hasMirror := rm[mirrorKey]
			if !hasMirror || mirrorRaw == nil {
				continue
			}
			fvRaw, hasFV := fvMap[fname]
			if !hasFV || fvRaw == nil {
				continue
			}
			mirrorVal := strings.TrimSpace(fmt.Sprint(mirrorRaw))
			fvVal := strings.TrimSpace(fmt.Sprint(fvRaw))
			if mirrorVal != fvVal {
				return fmt.Errorf("factorial_matrix %s: %s=%q conflicts with factor_values[%q]=%q (omit %s; factor_values is canonical)", cellLabel, mirrorKey, mirrorVal, fname, fvVal, mirrorKey)
			}
		}
	}
	return nil
}

// ValidateRandomizationConsistency rejects rows that mark arm_sealed: true while
// also embedding a plaintext treatment arm label (AGT-003 / D-XC13-3).
func ValidateRandomizationConsistency(data map[string]any) error {
	for i, rm := range mapSlice(data["rows"]) {
		if textValue(rm, "_meta") == "randomization_config" {
			continue
		}
		armSealed, _ := rm["arm_sealed"].(bool)
		if !armSealed {
			continue
		}
		arm := strings.TrimSpace(textValue(rm, "arm"))
		if arm != "" && arm != "sealed" && arm != "[BLINDED]" {
			unitLabel := firstNonEmpty(textValue(rm, "unit_id"), textValue(rm, "blind_code"), fmt.Sprintf("rows[%d]", i))
			return fmt.Errorf("randomization_blinding %s: arm_sealed=true conflicts with plaintext arm=%q (remove arm when sealed)", unitLabel, arm)
		}
	}
	return nil
}

// ValidateCentrifugeInputs rejects contradictory rpm+rcf when conv_mode is omitted (D-XC13-3).
func ValidateCentrifugeInputs(data map[string]any) error {
	inMap, _ := data["inputs"].(map[string]any)
	pickNum := func(k string) (float64, bool) {
		if v, ok := numericValue(data[k]); ok {
			return v, true
		}
		return numericValue(inMap[k])
	}
	pickStr := func(k string) string {
		if s := strings.TrimSpace(textValue(data, k)); s != "" {
			return s
		}
		return strings.TrimSpace(textValue(inMap, k))
	}
	rpm, hasRPM := pickNum("rpm")
	rcf, hasRCF := pickNum("rcf")
	rMM, hasR := pickNum("r_mm")
	rotorPresetKey := pickStr("rotor")
	if (!hasR || rMM <= 0) && rotorPresetKey != "" {
		if p, ok := LookupCentrifugeRotorPreset(rotorPresetKey); ok {
			rMM, hasR = p.Radius, true
		} else if !hasR {
			return fmt.Errorf("calculator centrifuge unknown rotor preset %q (supply r_mm explicitly or use: f45 | a462 | fa45 | a2mtp)", rotorPresetKey)
		}
	}
	if hasR && (!isFiniteNum(rMM) || rMM < 0) {
		return fmt.Errorf("calculator centrifuge r_mm must be >= 0")
	}
	if hasRPM && (!isFiniteNum(rpm) || rpm < 0) {
		return fmt.Errorf("calculator centrifuge rpm must be >= 0")
	}
	if hasRCF && (!isFiniteNum(rcf) || rcf < 0) {
		return fmt.Errorf("calculator centrifuge rcf must be >= 0")
	}
	if dur, hasDur := pickNum("duration_min"); hasDur && (!isFiniteNum(dur) || dur < 0) {
		return fmt.Errorf("calculator centrifuge duration_min must be >= 0")
	}
	explicitMode := pickStr("conv_mode")
	if explicitMode == "" && hasRPM && hasRCF && rpm > 0 && rcf > 0 && hasR && rMM > 0 {
		ev := scimath.ComputeCentrifuge(scimath.CentrifugeInput{Mode: "rpm_to_rcf", RadiusMM: rMM, RPM: rpm})
		if ev.Valid && ev.RCF > 0 && math.Abs(ev.RCF-rcf)/ev.RCF > 0.01 {
			return fmt.Errorf("calculator centrifuge conflicting rpm=%v (implies %.0f ×g) vs rcf=%v at r_mm=%v (provide only one independent input)", rpm, ev.RCF, rcf, rMM)
		}
	}
	return nil
}

// ValidateMolarityInputs validates minimal molarity inputs and rejects contradictory
// multiple independent targets when conv_mode is omitted (D-XC13-3).
func ValidateMolarityInputs(data map[string]any) error {
	inMap, _ := data["inputs"].(map[string]any)
	pickNum := func(k string) (float64, bool) {
		if v, ok := numericValue(data[k]); ok {
			return v, true
		}
		return numericValue(inMap[k])
	}
	pickStr := func(k string) string {
		if s := strings.TrimSpace(textValue(data, k)); s != "" {
			return s
		}
		return strings.TrimSpace(textValue(inMap, k))
	}
	mw, hasMW := pickNum("mw")
	solutePresetKey := pickStr("solute")
	if (!hasMW || mw <= 0) && solutePresetKey != "" {
		if p, ok := LookupMolaritySolutePreset(solutePresetKey); ok {
			mw, hasMW = p.MW, true
		}
	}
	if hasMW && (!isFiniteNum(mw) || mw < 0) {
		return fmt.Errorf("calculator molarity mw must be >= 0")
	}
	vol, hasVol := pickNum("vol_ml")
	if hasVol && (!isFiniteNum(vol) || vol < 0) {
		return fmt.Errorf("calculator molarity vol_ml must be >= 0")
	}
	concMM, hasConc := pickNum("conc_mm")
	massMG, hasMass := pickNum("mass_mg")
	pctWV, hasPct := pickNum("percent_wv")
	mgML, hasMGML := pickNum("conc_mg_ml")
	explicitMode := pickStr("conv_mode")
	if explicitMode == "" && hasMW && mw > 0 && hasVol && vol > 0 {
		purity, _ := pickNum("purity_pct")
		salt, _ := pickNum("salt_factor")
		density, _ := pickNum("density_g_ml")
		active := 0
		if hasConc && concMM > 0 {
			active++
		}
		if hasMass && massMG > 0 {
			active++
		}
		if hasPct && pctWV > 0 {
			active++
		}
		if hasMGML && mgML > 0 {
			active++
		}
		if active >= 2 {
			// Use first populated field as reference and verify others agree within 1%.
			var ref scimath.MolarityResult
			switch {
			case hasConc && concMM > 0:
				ref = scimath.ComputeMolarity(scimath.MolarityInput{Mode: "mass_from_molarity", MWGPerMol: mw, MolarityMM: concMM, VolumeML: vol, PurityPct: purity, SaltFactor: salt, DensityGPerML: density})
			case hasMass && massMG > 0:
				ref = scimath.ComputeMolarity(scimath.MolarityInput{Mode: "molarity_from_mass", MWGPerMol: mw, MassMG: massMG, VolumeML: vol, PurityPct: purity, SaltFactor: salt, DensityGPerML: density})
			case hasPct && pctWV > 0:
				ref = scimath.ComputeMolarity(scimath.MolarityInput{Mode: "percent_wv", MWGPerMol: mw, PercentWV: pctWV, VolumeML: vol, PurityPct: purity, SaltFactor: salt, DensityGPerML: density})
			}
			if ref.Valid {
				if hasConc && concMM > 0 && ref.MolarityMM > 0 && math.Abs(ref.MolarityMM-concMM)/ref.MolarityMM > 0.01 {
					return fmt.Errorf("calculator molarity conflicting targets: conc_mm=%v vs implied %.3f mM (provide only one target field)", concMM, ref.MolarityMM)
				}
				if hasMass && massMG > 0 && ref.MassMG > 0 && math.Abs(ref.MassMG-massMG)/ref.MassMG > 0.01 {
					return fmt.Errorf("calculator molarity conflicting targets: mass_mg=%v vs implied %.3f mg (provide only one target field)", massMG, ref.MassMG)
				}
				if hasPct && pctWV > 0 && ref.PercentWV > 0 && math.Abs(ref.PercentWV-pctWV)/ref.PercentWV > 0.01 {
					return fmt.Errorf("calculator molarity conflicting targets: percent_wv=%v vs implied %.4f%% (provide only one target field)", pctWV, ref.PercentWV)
				}
				if hasMGML && mgML > 0 && ref.ConcMGPerML > 0 && math.Abs(ref.ConcMGPerML-mgML)/ref.ConcMGPerML > 0.01 {
					return fmt.Errorf("calculator molarity conflicting targets: conc_mg_ml=%v vs implied %.4f mg/mL (provide only one target field)", mgML, ref.ConcMGPerML)
				}
			}
		}
	}
	return nil
}
