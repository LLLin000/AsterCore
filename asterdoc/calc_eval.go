package asterdoc

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/LLLin000/AsterCore/analysis"
	"github.com/LLLin000/AsterCore/scimath"
)

// ValidateFormulaExpr validates arithmetic or LaTeX math syntax (+ - * /, \frac, \sqrt, powers, variables).
func ValidateFormulaExpr(expr string) error {
	return scimath.Validate(expr)
}

// EvalFormula evaluates an arithmetic or LaTeX math formula with provided scalar variables.
func EvalFormula(expr string, vars map[string]float64) (float64, error) {
	return scimath.Eval(expr, vars)
}

// CalcSampleInput supplies one upstream measured sample concentration (or scalar sample fact).
type CalcSampleInput struct {
	SampleID string
	Value    float64
	Unit     string
	Endpoint string
}

// CalcActualContext feeds Run-stage measured parameters and upstream sample measurements into calculator@1.
type CalcActualContext struct {
	Params     map[string]float64
	ParamUnits map[string]string
	Samples    []CalcSampleInput
}

// CalcRow is one computed line item from EvalCalculator.
type CalcRow struct {
	Label  string
	Amount float64
	Unit   string
	Note   string
}

// CalcResult holds the deterministic preview of a calculator@1 module.
type CalcResult struct {
	Mode        string
	Summary     string
	Rows        []CalcRow
	UsedActuals []string
	Err         error
}

// EvalCalculator computes deterministic preview quantities for calculator@1 across all 5 modes.
func EvalCalculator(doc *Document, data map[string]any) CalcResult {
	return EvalCalculatorWithActuals(doc, data, nil)
}

func docPlannedParamFloat(doc *Document, key string) (float64, string, bool) {
	if doc == nil || strings.TrimSpace(key) == "" {
		return 0, "", false
	}
	flat, _ := flattenModules(doc.Modules)
	for _, m := range flat {
		if m.Kind != "param_table" {
			continue
		}
		rows, _ := m.Data["rows"].([]any)
		for _, raw := range rows {
			rm, _ := raw.(map[string]any)
			if strings.EqualFold(textValue(rm, "key"), key) || strings.EqualFold(textValue(rm, "label"), key) {
				if n, ok := numericValue(rm["value"]); ok {
					return n, textValue(rm, "unit"), true
				}
			}
		}
	}
	return 0, "", false
}

func massToNg(val float64, unit string) (float64, bool) {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "", "ng":
		return val, true
	case "ug", "µg", "μg":
		return val * 1000.0, true
	case "mg":
		return val * 1e6, true
	default:
		return 0, false
	}
}

func massConcToNgPerUL(val float64, unit string) (float64, bool) {
	u := strings.ReplaceAll(strings.TrimSpace(unit), "μ", "µ")
	switch strings.ToLower(u) {
	case "", "ng/ul", "ng/µl", "ug/ml", "µg/ml":
		return val, true
	case "mg/ml":
		return val * 1000.0, true
	case "pg/ul", "pg/µl", "ng/ml":
		return val * 0.001, true
	default:
		return 0, false
	}
}

func volumeToUL(val float64, unit string) (float64, string, bool) {
	u := strings.ReplaceAll(strings.TrimSpace(unit), "μ", "µ")
	switch strings.ToLower(u) {
	case "", "ul", "µl":
		return val, "uL", true
	case "ml":
		return val * 1000.0, "uL", true
	case "l":
		return val * 1e6, "uL", true
	default:
		return 0, unit, false
	}
}

// UnitDimension classifies a scientific unit via internal/scimath.
func UnitDimension(unit string) (dim string, scale float64, known bool) {
	d, s, k := scimath.DimensionOf(unit)
	return string(d), s, k
}

// ConvertScientificUnit converts val between compatible physical units via internal/scimath.
func ConvertScientificUnit(val float64, fromUnit, toUnit string) (out float64, ok bool, sameDim bool) {
	return scimath.Convert(val, fromUnit, toUnit)
}

func collectCalcContextVars(doc *Document, actuals *CalcActualContext) (map[string]float64, []string) {
	vars, _, used := collectCalcContextVarsWithUnits(doc, actuals)
	return vars, used
}

func collectCalcContextVarsWithUnits(doc *Document, actuals *CalcActualContext) (map[string]float64, map[string]string, []string) {
	vars := map[string]float64{}
	varUnits := map[string]string{}
	var usedActuals []string
	if doc != nil {
		if g := BuildSciGraph(doc); g != nil {
			for k, v := range g.ParamVars {
				vars[k] = v
			}
			for k, u := range g.ParamUnits {
				varUnits[k] = u
			}
			populatePlateVarsFromSciGraph(g, vars, varUnits)
			// Inject upstream single-document calculator outputs (`@calc.<id>.<key>`) WITH their physical units!
			for _, co := range g.CalcOutputs {
				varKey := "calc_" + sanitizeCalcVar(co.ModuleID) + "_" + sanitizeCalcVar(co.Key)
				vars[varKey] = co.Amount
				if co.Unit != "" {
					varUnits[varKey] = co.Unit
				}
			}
		}
	}
	if actuals != nil {
		for k, v := range actuals.Params {
			vars[k] = v
			vars["param_"+k] = v
			usedActuals = append(usedActuals, fmt.Sprintf("%s=%s", k, formatNumber(v)))
		}
	}
	sort.Strings(usedActuals)
	return vars, varUnits, usedActuals
}

func calcStringSlice(raw any) []string {
	var out []string
	switch v := raw.(type) {
	case []string:
		return append(out, v...)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func sanitizeCalcVar(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func expandCalcFormulaRefs(expr string) string {
	out := strings.ReplaceAll(expr, "@plate.all_sample_wells", "plate_all_sample_wells")
	out = strings.ReplaceAll(out, "@plate.sample_wells", "plate_sample_wells")
	out = strings.ReplaceAll(out, "@plate.blank_wells", "plate_blank_wells")
	out = strings.ReplaceAll(out, "@plate.wells", "plate_wells")
	// Scoped multi-group references: @plate.<id>.group_wells(g1,g2)
	if strings.Contains(out, ".group_wells(") {
		out = rePlateGroupWellsRef.ReplaceAllStringFunc(out, func(match string) string {
			sub := rePlateGroupWellsRef.FindStringSubmatch(match)
			if len(sub) < 3 {
				return match
			}
			parts := strings.Split(sub[2], ",")
			var groups []string
			for _, p := range parts {
				if tg := strings.TrimSpace(p); tg != "" {
					groups = append(groups, tg)
				}
			}
			if len(groups) == 0 {
				return match
			}
			return plateGroupWellsVarKey(sub[1], groups)
		})
	}
	// Scoped multi-plate references: @plate.<id>.sample_wells / @plate.<id>.wells / @plate.<id>.blank_wells
	for {
		idx := strings.Index(out, "@plate.")
		if idx < 0 {
			break
		}
		rest := out[idx+len("@plate."):]
		dot := strings.IndexByte(rest, '.')
		if dot <= 0 {
			break
		}
		pid := sanitizeCalcVar(rest[:dot])
		after := rest[dot+1:]
		matched := false
		for _, suffix := range []string{"sample_wells", "blank_wells", "wells"} {
			if strings.HasPrefix(after, suffix) {
				out = out[:idx] + "plate_" + pid + "_" + suffix + after[len(suffix):]
				matched = true
				break
			}
		}
		if !matched {
			break
		}
	}
	for {
		idx := strings.Index(out, "@group.")
		if idx < 0 {
			break
		}
		rest := out[idx+len("@group."):]
		end := strings.Index(rest, ".wells")
		if end < 0 {
			break
		}
		gid := sanitizeCalcVar(rest[:end])
		out = out[:idx] + "group_" + gid + "_wells" + rest[end+len(".wells"):]
	}
	for {
		idx := strings.Index(out, "@calc.")
		if idx < 0 {
			break
		}
		rest := out[idx+len("@calc."):]
		dot := strings.IndexByte(rest, '.')
		if dot <= 0 {
			break
		}
		modID := sanitizeCalcVar(rest[:dot])
		after := rest[dot+1:]
		end := 0
		for end < len(after) && (unicode.IsLetter(rune(after[end])) || unicode.IsDigit(rune(after[end])) || after[end] == '_') {
			end++
		}
		if end == 0 {
			break
		}
		rowKey := sanitizeCalcVar(after[:end])
		out = out[:idx] + "calc_" + modID + "_" + rowKey + after[end:]
	}
	for {
		idx := strings.Index(out, "@param.")
		if idx < 0 {
			break
		}
		rest := out[idx+len("@param."):]
		end := 0
		for end < len(rest) && (unicode.IsLetter(rune(rest[end])) || unicode.IsDigit(rune(rest[end])) || rest[end] == '_') {
			end++
		}
		if end == 0 {
			break
		}
		out = out[:idx] + "param_" + rest[:end] + rest[end:]
	}
	return out
}

func evalCalculatorRows(doc *Document, data map[string]any, actuals *CalcActualContext) (CalcResult, bool) {
	rows := mapSlice(data["rows"])
	if len(rows) == 0 {
		return CalcResult{}, false
	}
	res := CalcResult{Mode: firstNonEmpty(textValue(data, "mode"), "formula")}
	vars, varUnits, usedActuals := collectCalcContextVarsWithUnits(doc, actuals)
	res.UsedActuals = usedActuals

	var lastSummary string
	for _, rm := range rows {
		key := strings.TrimSpace(textValue(rm, "key"))
		label := firstNonEmpty(textValue(rm, "label"), key, "条目")
		unit := textValue(rm, "unit")
		note := textValue(rm, "note")
		formula := strings.TrimSpace(textValue(rm, "formula"))
		if formula == "" {
			valStr := strings.TrimSpace(fmt.Sprintf("%v", rm["value"]))
			var val float64
			var ok bool
			rowNote := firstNonEmpty(note, "参数")
			if strings.HasPrefix(valStr, "@") {
				if doc != nil {
					resolveDynamicPlateGroupRefs(BuildSciGraph(doc), valStr, vars, varUnits)
				}
				expanded := expandCalcFormulaRefs(valStr)
				if v, exists := vars[expanded]; exists {
					fromU := varUnits[expanded]
					if fromU != "" && unit != "" {
						conv, convOK, sameDim := ConvertScientificUnit(v, fromU, unit)
						if !convOK || !sameDim {
							res.Err = fmt.Errorf("量纲不兼容：%s 引用 %s（%s），无法直接换算到目标单位 %s", label, valStr, fromU, unit)
							return res, true
						}
						if !strings.EqualFold(strings.ReplaceAll(strings.ReplaceAll(fromU, "µ", "u"), "μ", "u"),
							strings.ReplaceAll(strings.ReplaceAll(unit, "µ", "u"), "μ", "u")) {
							rowNote = fmt.Sprintf("联动 %s (%s %s → %s %s)", valStr, formatNumber(round4(v)), fromU, formatNumber(round4(conv)), unit)
						}
						v = conv
					}
					val, ok = v, true
				} else if strings.HasPrefix(valStr, "@plate.") {
					res.Err = fmt.Errorf("%s：孔板尚未分配任何实验孔位，请先在孔板中框选分组", label)
					return res, true
				}
			}
			if !ok {
				val, ok = numericValue(rm["value"])
			}
			if ok && key != "" {
				vars[key] = val
			}
			if ok {
				res.Rows = append(res.Rows, CalcRow{
					Label:  label,
					Amount: round4(val),
					Unit:   unit,
					Note:   rowNote,
				})
			}
			continue
		}
		if doc != nil {
			resolveDynamicPlateGroupRefs(BuildSciGraph(doc), formula, vars, varUnits)
		}
		expanded := expandCalcFormulaRefs(formula)
		val, err := EvalFormula(expanded, vars)
		if err != nil {
			res.Err = fmt.Errorf("%s: %w", label, err)
			return res, true
		}
		if key != "" {
			vars[key] = val
		}
		res.Rows = append(res.Rows, CalcRow{
			Label:  label,
			Amount: round4(val),
			Unit:   unit,
			Note:   firstNonEmpty(note, formula),
		})
		lastSummary = fmt.Sprintf("%s: %s", label, formatNumber(round4(val)))
		if unit != "" {
			lastSummary += " " + unit
		}
	}
	res.Summary = lastSummary
	return res, true
}

// EvalCalculatorWithActuals computes calculator@1 quantities, substituting live Run
// measured parameters and upstream sample concentrations when supplied via actuals.
func EvalCalculatorWithActuals(doc *Document, data map[string]any, actuals *CalcActualContext) CalcResult {
	mode := textValue(data, "mode")
	res := CalcResult{Mode: mode}
	if rowRes, used := evalCalculatorRows(doc, data, actuals); used {
		return rowRes
	}
	switch mode {
	case "dilution":
		sv, su, err := quantityParts(data["stock"])
		if err != nil {
			res.Err = err
			return res
		}
		if stockRef := textValue(data, "stock_ref"); stockRef != "" {
			stockKey := strings.TrimPrefix(strings.TrimPrefix(stockRef, "@actual."), "@param.")
			if actuals != nil {
				if av, ok := actuals.Params[stockKey]; ok && av > 0 {
					sv = av
					if au := actuals.ParamUnits[stockKey]; au != "" {
						su = au
					}
					res.UsedActuals = append(res.UsedActuals, fmt.Sprintf("%s=%s %s", stockKey, formatNumber(sv), su))
				}
			} else if pv, pu, ok := docPlannedParamFloat(doc, stockKey); ok && pv > 0 {
				sv = pv
				if pu != "" {
					su = pu
				}
			}
		}
		tv, tu, err := quantityParts(data["target"])
		if err != nil {
			res.Err = err
			return res
		}
		fv, fu, err := quantityParts(data["final_volume"])
		if err != nil {
			res.Err = err
			return res
		}
		ss, ok1 := unitFor(su)
		ts, ok2 := unitFor(tu)
		_, ok3 := unitFor(fu)
		if !ok1 || !ok2 || !ok3 || ss.Dimension != ts.Dimension {
			res.Err = fmt.Errorf("dilution quantities have incompatible units")
			return res
		}
		if sv <= 0 || tv <= 0 || fv <= 0 {
			res.Err = fmt.Errorf("dilution quantities must be positive")
			return res
		}
		if tv*ts.Factor > sv*ss.Factor {
			res.Err = fmt.Errorf("target concentration exceeds stock concentration")
			return res
		}
		stockVol := (tv * ts.Factor / (sv * ss.Factor)) * fv
		diluentVol := fv - stockVol
		res.Summary = fmt.Sprintf("%s %s 母液 + %s %s 稀释液", formatNumber(round4(stockVol)), fu, formatNumber(round4(diluentVol)), fu)
		res.Rows = []CalcRow{
			{Label: "母液体积 (V1)", Amount: round4(stockVol), Unit: fu, Note: fmt.Sprintf("从 %s %s 稀释至 %s %s", formatNumber(sv), su, formatNumber(tv), tu)},
			{Label: "稀释液体积", Amount: round4(diluentVol), Unit: fu, Note: "补足至目标终体积"},
			{Label: "目标总体积 (V2)", Amount: round4(fv), Unit: fu, Note: "C1·V1 = C2·V2"},
		}
		return res

	case "group_mastermix":
		if IsWave4MasterMixCalculator(data) {
			if mm, ok := ParseMasterMixFromCalculator(doc, data); ok {
				plan, _ := EvalMasterMixBlock(doc, mm)
				if plan.BlockingErr != "" {
					res.Err = fmt.Errorf("%s", plan.BlockingErr)
					return res
				}
				for _, row := range plan.Rows {
					note := strings.TrimSpace(row.Note)
					if row.ExcludeFromMasterMix && !strings.Contains(note, "不入预混") {
						if note != "" {
							note += " · "
						}
						note += "单孔直加（不入预混管）"
					} else if row.Mode == scimath.MasterMixModeBalanceWater && !strings.Contains(note, "补") {
						if note != "" {
							note += " · "
						}
						note += "补水至总体积"
					}
					if row.LowVolumeWarn && !strings.Contains(note, "<2") {
						if note != "" {
							note += " · "
						}
						note += "微体积警报(小于2uL)"
					}
					res.Rows = append(res.Rows, CalcRow{
						Label:  row.Name,
						Amount: round4(row.TotalUL),
						Unit:   "uL",
						Note:   note,
					})
				}
				res.Summary = fmt.Sprintf("共 %d 反应 · 单反应 %s uL · 含 %s%% 余量 · 预混管总计 %s uL",
					plan.ReactionCount, formatNumber(round4(plan.ReactionVolUL)), formatNumber(round4(plan.OveragePct)), formatNumber(round4(plan.MasterMixTotalUL)))
				return res
			}
		}
		vpuVal, vpuUnit, err := quantityParts(data["volume_per_unit"])
		if err != nil || vpuVal <= 0 {
			res.Err = fmt.Errorf("group_mastermix needs positive volume_per_unit")
			return res
		}
		vpuSpec, ok := unitFor(vpuUnit)
		if !ok || vpuSpec.Dimension != "volume" {
			res.Err = fmt.Errorf("volume_per_unit must use volume unit")
			return res
		}
		excess, _ := numericValue(data["excess_ratio"])
		if excess < 0 {
			excess = 0
		}
		groupCounts := map[string]int{}
		groupOrder := []string{}
		if ref := firstNonEmpty(textValue(data, "plate_ref"), textValue(data, "container_ref")); ref != "" {
			if doc == nil {
				res.Err = fmt.Errorf("未找到关联孔板 %q", ref)
				return res
			}
			p, found := doc.PlateByID(ref)
			if !found {
				res.Err = fmt.Errorf("未找到关联孔板 %q", ref)
				return res
			}
			for _, g := range p.GroupNames() {
				n := len(p.Groups[g])
				if n > 0 {
					groupCounts[g] = n
					groupOrder = append(groupOrder, g)
				}
			}
		}
		if len(groupOrder) == 0 {
			sc, okSC := numericValue(data["sample_count"])
			if !okSC || sc < 1 {
				sc = 1
			}
			groupOrder = []string{"总体系"}
			groupCounts["总体系"] = int(sc)
		}
		totalUnits := 0
		lblMap := PlateGroupLabelMap(doc)
		for _, g := range groupOrder {
			totalUnits += groupCounts[g]
			groupVol := float64(groupCounts[g]) * vpuVal * (1 + excess)
			gLabel := strings.TrimSpace(lblMap[g])
			if gLabel == "" {
				gLabel = g
			}
			res.Rows = append(res.Rows, CalcRow{
				Label:  fmt.Sprintf("%s 体系 (%d 孔/份)", gLabel, groupCounts[g]),
				Amount: round4(groupVol),
				Unit:   vpuUnit,
				Note:   fmt.Sprintf("含 %d%% 余量", int(math.Round(excess*100))),
			})
		}
		totalVol := float64(totalUnits) * vpuVal * (1 + excess)
		if comps, ok := data["components"].([]any); ok {
			for _, raw := range comps {
				cm, _ := raw.(map[string]any)
				cname := textValue(cm, "name")
				if cname == "" {
					continue
				}
				if ratio, hasR := numericValue(cm["ratio"]); hasR && ratio > 0 {
					res.Rows = append(res.Rows, CalcRow{
						Label:  cname,
						Amount: round4(totalVol * ratio),
						Unit:   vpuUnit,
						Note:   fmt.Sprintf("配比系数 %s", formatNumber(ratio)),
					})
				} else if targetPct, hasTP := numericValue(cm["target_percent"]); hasTP {
					stockPct, _ := numericValue(cm["stock_percent"])
					if stockPct > 0 {
						vol := totalVol * (targetPct / stockPct)
						res.Rows = append(res.Rows, CalcRow{
							Label:  cname,
							Amount: round4(vol),
							Unit:   vpuUnit,
							Note:   fmt.Sprintf("%s%% → %s%%", formatNumber(stockPct), formatNumber(targetPct)),
						})
					} else {
						massMg := (totalVol * vpuSpec.Factor * 1000.0) * (targetPct * 10.0) // mg/mL = 10*% w/v
						res.Rows = append(res.Rows, CalcRow{
							Label:  cname,
							Amount: round4(massMg),
							Unit:   "mg",
							Note:   fmt.Sprintf("终浓度 %s%% w/v", formatNumber(targetPct)),
						})
					}
				} else if qv, qu, qerr := quantityParts(cm["volume_per_unit"]); qerr == nil && qv > 0 {
					res.Rows = append(res.Rows, CalcRow{
						Label:  cname,
						Amount: round4(qv * float64(totalUnits) * (1 + excess)),
						Unit:   qu,
						Note:   fmt.Sprintf("单份 %s %s", formatNumber(qv), qu),
					})
				} else {
					note := textValue(cm, "note")
					if note == "" {
						note = "按分组浓度配置"
					}
					res.Rows = append(res.Rows, CalcRow{
						Label:  cname,
						Amount: round4(totalVol),
						Unit:   vpuUnit,
						Note:   note,
					})
				}
			}
		}
		res.Summary = fmt.Sprintf("共 %d 份 · 含 %d%% 余量 · 总配液 %s %s", totalUnits, int(math.Round(excess*100)), formatNumber(round4(totalVol)), vpuUnit)
		return res

	case "serial_dilution":
		df, ok1 := numericValue(data["dilution_factor"])
		steps, ok2 := numericValue(data["steps_count"])
		inMapSD := calcInputsMap(data)
		if !ok1 {
			df, ok1 = numericValue(inMapSD["dilution_factor"])
		}
		if !ok2 {
			steps, ok2 = numericValue(inMapSD["steps_count"])
			if !ok2 {
				steps, ok2 = numericValue(inMapSD["step_count"])
			}
		}
		if !ok1 || df <= 1 || !ok2 || steps < 1 {
			res.Err = fmt.Errorf("serial_dilution needs dilution_factor > 1 and steps_count >= 1")
			return res
		}
		sdMode := strings.TrimSpace(textValue(data, "serial_mode"))
		if rawIn, hasNested := data["inputs"].(map[string]any); hasNested && rawIn != nil {
			sdMode = strings.TrimSpace(firstNonEmpty(textValue(rawIn, "mode"), sdMode))
		}
		if topConc, hasTop := numericValue(inMapSD["top_conc"]); hasTop {
			stepVolUL := numOrDefault(inMapSD["target_step_volume_ul"], numOrDefault(inMapSD["step_volume_ul"], 200))
			deadVolUL := numOrDefault(inMapSD["dead_volume_ul"], 0)
			reps := int(numOrDefault(inMapSD["replicates"], 1))
			if reps < 1 {
				reps = 1
			}
			if int(steps) == 1 {
				ratRes := scimath.ComputeRatioDilution(scimath.RatioDilutionInput{
					RatioDenom:        df,
					VolumePerTargetUL: stepVolUL + deadVolUL,
					TargetCount:       reps,
					OveragePct:        0,
					Mode:              "simple_dilution",
				})
				if !ratRes.Valid {
					res.Err = fmt.Errorf("%s", ratRes.ErrorMsg)
					return res
				}
				res.Rows = append(res.Rows, CalcRow{
					Label:  fmt.Sprintf("S1 %s %s", formatNumber(round4(topConc)), textValue(inMapSD, "conc_unit")),
					Amount: round4(ratRes.StockVolumeUL),
					Unit:   "uL",
					Note:   fmt.Sprintf("转移 %s uL + 稀释液 %s uL", formatNumber(round4(ratRes.StockVolumeUL)), formatNumber(round4(ratRes.DiluentVolumeUL))),
				})
				res.Summary = fmt.Sprintf("1 级系列稀释 · 顶浓度 %s %s", formatNumber(topConc), textValue(inMapSD, "conc_unit"))
				return res
			}
			sdRes := scimath.ComputeSerialDilution(scimath.SerialDilutionInput{
				TopConc:            topConc,
				ConcUnit:           textValue(inMapSD, "conc_unit"),
				DilutionFactor:     df,
				Steps:              int(steps),
				IncludeZero:        boolValue(inMapSD, "include_zero"),
				TargetStepVolumeUL: stepVolUL,
				DeadVolumeUL:       deadVolUL,
				Replicates:         reps,
				Mode:               sdMode,
				TargetWells:        calcStringSlice(inMapSD["target_wells"]),
				StockConc:          numOrDefault(inMapSD["stock_conc"], 0),
				StockSolvent:       textValue(inMapSD, "stock_solvent"),
				StockSolventPct:    numOrDefault(inMapSD["stock_solvent_pct"], 0),
				DiluentSolventPct:  numOrDefault(inMapSD["diluent_solvent_pct"], 0),
				MaxSolventPct:      numOrDefault(inMapSD["max_solvent_pct"], 0),
			})
			if !sdRes.Valid {
				res.Err = fmt.Errorf("%s", sdRes.ErrorMsg)
				return res
			}
			for _, st := range sdRes.Steps {
				note := fmt.Sprintf("转移 %s uL + 稀释液 %s uL", formatNumber(round4(st.TransferInUL)), formatNumber(round4(st.DiluentUL)))
				if st.MicroPipetteWarn {
					note += " · 微体积警报(小于2uL)"
				}
				if st.FinalSolventPct > 0 {
					note += fmt.Sprintf(" · 溶剂 %s%%", formatNumber(round4(st.FinalSolventPct)))
				}
				res.Rows = append(res.Rows, CalcRow{
					Label:  fmt.Sprintf("%s %s %s", st.Label, formatNumber(round4(st.Concentration)), st.Unit),
					Amount: round4(st.TransferInUL),
					Unit:   "uL",
					Note:   note,
				})
			}
			res.Summary = fmt.Sprintf("%d 级系列稀释 · 顶浓度 %s %s", len(sdRes.Steps), formatNumber(topConc), textValue(inMapSD, "conc_unit"))
			return res
		}
		// Legacy ratio-ladder mode (volume_per_unit without explicit top_conc):
		// still evaluated strictly through scimath.ComputeSerialDilution (zero duplicate math).
		transferVal, transferUnit, qerr := quantityParts(data["volume_per_unit"])
		if qerr != nil || transferVal <= 0 {
			transferVal, transferUnit = 100, "uL"
		}
		transferUL := transferVal
		if conv, okConv, sameDim := ConvertScientificUnit(transferVal, transferUnit, "uL"); okConv && sameDim {
			transferUL = conv
		}
		if sdMode == "" {
			sdMode = "equal_volume_discard"
		}
		targetStepUL := transferUL * (df - 1)
		if int(steps) == 1 {
			ratRes := scimath.ComputeRatioDilution(scimath.RatioDilutionInput{
				RatioDenom:        df,
				VolumePerTargetUL: transferUL * df,
				TargetCount:       1,
				OveragePct:        0,
				Mode:              "simple_dilution",
			})
			if !ratRes.Valid {
				res.Err = fmt.Errorf("%s", ratRes.ErrorMsg)
				return res
			}
			txOut, dilOut := ratRes.StockVolumeUL, ratRes.DiluentVolumeUL
			if conv, okConv, sameDim := ConvertScientificUnit(txOut, "uL", transferUnit); okConv && sameDim {
				txOut = conv
			}
			if conv, okConv, sameDim := ConvertScientificUnit(dilOut, "uL", transferUnit); okConv && sameDim {
				dilOut = conv
			}
			res.Rows = append(res.Rows, CalcRow{
				Label:  fmt.Sprintf("第 1 级 (1:%s)", formatSciCompactText(df)),
				Amount: round4(txOut),
				Unit:   transferUnit,
				Note:   fmt.Sprintf("吸取 %s %s + 稀释液 %s %s", formatSciCompactText(round4(txOut)), DisplayUnit(transferUnit), formatSciCompactText(round4(dilOut)), DisplayUnit(transferUnit)),
			})
			res.Summary = fmt.Sprintf("1 级 %s 倍梯度稀释（总稀释至 1:%s）", formatNumber(df), formatSciCompactText(df))
			return res
		}
		sdRes := scimath.ComputeSerialDilution(scimath.SerialDilutionInput{
			TopConc:            1.0 / df,
			ConcUnit:           "ratio",
			DilutionFactor:     df,
			Steps:              int(steps),
			IncludeZero:        false,
			TargetStepVolumeUL: targetStepUL,
			DeadVolumeUL:       0,
			Replicates:         1,
			Mode:               sdMode,
		})
		if !sdRes.Valid {
			res.Err = fmt.Errorf("%s", sdRes.ErrorMsg)
			return res
		}
		factor := 1.0
		for _, st := range sdRes.Steps {
			factor *= df
			txOut, dilOut := st.TransferInUL, st.DiluentUL
			if conv, okConv, sameDim := ConvertScientificUnit(txOut, "uL", transferUnit); okConv && sameDim {
				txOut = conv
			}
			if conv, okConv, sameDim := ConvertScientificUnit(dilOut, "uL", transferUnit); okConv && sameDim {
				dilOut = conv
			}
			note := fmt.Sprintf("吸取 %s %s + 稀释液 %s %s", formatSciCompactText(round4(txOut)), DisplayUnit(transferUnit), formatSciCompactText(round4(dilOut)), DisplayUnit(transferUnit))
			if st.MicroPipetteWarn {
				note += " · 微体积警报(小于2uL)"
			}
			res.Rows = append(res.Rows, CalcRow{
				Label:  fmt.Sprintf("第 %d 级 (1:%s)", st.Index+1, formatSciCompactText(factor)),
				Amount: round4(txOut),
				Unit:   transferUnit,
				Note:   note,
			})
		}
		res.Summary = fmt.Sprintf("%d 级 %s 倍梯度稀释（总稀释至 1:%s）", int(steps), formatNumber(df), formatSciCompactText(factor))
		return res

	case "standard_curve":
		inMapSC := calcInputsMap(data)
		ptsSC := parseStandardPoints(inMapSC)
		if len(ptsSC) == 0 {
			res.Summary = "尚未录入标准点或绑定 Run 读数"
			return res
		}
		modelSC := normalizeStdModel(firstNonEmpty(textValue(inMapSC, "model"), "ols"))
		fitSC := analysis.FitStandardCurve(ptsSC, modelSC)
		if !fitSC.Converged {
			res.Err = fmt.Errorf("standard_curve 未收敛: %s", fitSC.ErrorMsg)
			return res
		}
		res.Summary = fmt.Sprintf("标准曲线 %s · R² %s · LLOQ %s · ULOQ %s %s", string(modelSC), formatNumber(round4(fitSC.R2)), formatNumber(round4(fitSC.LLOQ)), formatNumber(round4(fitSC.ULOQ)), textValue(inMapSC, "x_unit"))
		for _, u := range analysis.BackCalculateUnknowns(fitSC, parseUnknownInputs(inMapSC)) {
			conc := 0.0
			if u.UndilutedConc != nil {
				conc = *u.UndilutedConc
			}
			res.Rows = append(res.Rows, CalcRow{Label: firstNonEmpty(u.SampleID, "未知样"), Amount: round4(conc), Unit: textValue(inMapSC, "x_unit"), Note: "量程标志 " + u.RangeFlag})
		}
		return res

	case "dose_response":
		inMapDR := calcInputsMap(data)
		curveMode := firstNonEmpty(textValue(inMapDR, "curve_mode"), "dose_response")
		if curveMode == "kinetic" {
			var tsPts []analysis.TimeSeriesPoint
			for _, arm := range mapSlice(inMapDR["arms"]) {
				gname := firstNonEmpty(textValue(arm, "group_name"), textValue(arm, "group"), "组")
				for _, praw := range mapSlice(arm["points"]) {
					xv, yv, ok := pointXY(praw)
					if ok {
						tsPts = append(tsPts, analysis.TimeSeriesPoint{Group: gname, Time: xv, TimeUnit: textValue(praw, "time_unit"), Value: yv, Excluded: boolValue(praw, "excluded")})
					}
				}
			}
			summaryTS := analysis.AggregateTimeSeries(tsPts)
			res.Summary = fmt.Sprintf("动力学聚合 %d 个时间点", len(summaryTS))
			for _, sp := range summaryTS {
				res.Rows = append(res.Rows, CalcRow{Label: fmt.Sprintf("%s @ %s", sp.Group, formatNumber(sp.Time)), Amount: round4(sp.Mean), Unit: textValue(inMapDR, "y_label"), Note: fmt.Sprintf("n=%d SEM %s", sp.N, formatNumber(round4(sp.SEM)))})
			}
			return res
		}
		for _, arm := range mapSlice(inMapDR["arms"]) {
			gname := firstNonEmpty(textValue(arm, "group_name"), textValue(arm, "group"))
			var dpts []analysis.DosePoint
			for _, praw := range mapSlice(arm["points"]) {
				xv, yv, ok := pointXY(praw)
				if ok {
					dpts = append(dpts, analysis.DosePoint{Dose: xv, Response: yv, Group: gname, Excluded: boolValue(praw, "excluded")})
				}
			}
			drRes := analysis.AnalyzeDoseResponse(dpts, gname)
			if !drRes.Converged {
				res.Rows = append(res.Rows, CalcRow{Label: gname, Amount: 0, Unit: "", Note: "未收敛: " + drRes.ConvergenceError})
				continue
			}
			ic50 := 0.0
			if drRes.IC50 != nil {
				ic50 = *drRes.IC50
			}
			res.Rows = append(res.Rows, CalcRow{Label: gname + " IC50", Amount: round4(ic50), Unit: textValue(inMapDR, "x_label"), Note: fmt.Sprintf("R² %s", formatNumber(round4(drRes.R2)))})
		}
		if len(res.Rows) > 0 {
			res.Summary = fmt.Sprintf("剂量响应 %d 臂", len(res.Rows))
		} else {
			res.Summary = "尚未录入剂量数据或绑定 Run 读数"
		}
		return res

	case "sample_normalize":
		rxnVal, rxnUnit, rxnErr := quantityParts(data["volume_per_unit"])
		if rxnErr != nil || rxnVal <= 0 {
			rxnVal, rxnUnit, rxnErr = quantityParts(data["final_volume"])
		}
		var targetMassNg float64
		hasTargetMass := false
		if tmVal, tmUnit, tmErr := quantityParts(data["target_mass"]); tmErr == nil && tmVal > 0 {
			if ng, ok := massToNg(tmVal, tmUnit); ok {
				targetMassNg = ng
				hasTargetMass = true
			}
		} else if tmNum, ok := numericValue(data["target_mass_ng"]); ok && tmNum > 0 {
			targetMassNg = tmNum
			hasTargetMass = true
		}

		// Collect live upstream sample measurements first, otherwise fall back to authored sample rows.
		var samples []CalcSampleInput
		fromActual := false
		wantedEndpoint := strings.TrimSpace(textValue(data, "upstream_endpoint"))
		if actuals != nil && len(actuals.Samples) > 0 {
			for _, s := range actuals.Samples {
				if wantedEndpoint != "" && s.Endpoint != "" && !strings.EqualFold(s.Endpoint, wantedEndpoint) {
					continue
				}
				if s.Value > 0 {
					samples = append(samples, s)
				}
			}
			if len(samples) > 0 {
				fromActual = true
			}
		}
		if len(samples) == 0 {
			for _, rm := range mapSlice(data["samples"]) {
				sid := firstNonEmpty(textValue(rm, "sample_id"), textValue(rm, "name"))
				if sid == "" {
					continue
				}
				val, ok := numericValue(rm["concentration"])
				unit := textValue(rm, "unit")
				if !ok {
					if qv, qu, qerr := quantityParts(rm["concentration"]); qerr == nil {
						val, unit, ok = qv, qu, true
					}
				}
				if ok && val > 0 {
					samples = append(samples, CalcSampleInput{SampleID: sid, Value: val, Unit: unit})
				}
			}
		}
		if len(samples) > 0 && rxnErr == nil && rxnVal > 0 {
			rxnUL, normUnit, okV := volumeToUL(rxnVal, rxnUnit)
			if !okV {
				res.Err = fmt.Errorf("sample_normalize volume unit %q is invalid", rxnUnit)
				return res
			}
			if !hasTargetMass {
				targetMassNg = 500
			}
			insufficientCount := 0
			for _, s := range samples {
				concNgPerUL, okC := massConcToNgPerUL(s.Value, s.Unit)
				if !okC || concNgPerUL <= 0 {
					res.Rows = append(res.Rows, CalcRow{
						Label: s.SampleID, Amount: 0, Unit: normUnit,
						Note: fmt.Sprintf("实测 %s %s 单位暂不支持换算", formatNumber(s.Value), s.Unit),
					})
					continue
				}
				reqUL := targetMassNg / concNgPerUL
				sampleUL := reqUL
				diluentUL := rxnUL - sampleUL
				note := fmt.Sprintf("实测 %s %s · 补稀释液 %s %s", formatNumber(s.Value), firstNonEmpty(s.Unit, "ng/uL"), formatNumber(round4(diluentUL)), normUnit)
				if reqUL > rxnUL {
					insufficientCount++
					sampleUL = rxnUL
					note = fmt.Sprintf("实测 %s %s · 需 %s %s（浓度偏低，超出单孔反应体积上限）",
						formatNumber(s.Value), firstNonEmpty(s.Unit, "ng/uL"), formatNumber(round4(reqUL)), normUnit)
				}
				res.Rows = append(res.Rows, CalcRow{
					Label: s.SampleID + " 加样量", Amount: round4(sampleUL), Unit: normUnit, Note: note,
				})
				if fromActual {
					res.UsedActuals = append(res.UsedActuals, fmt.Sprintf("%s=%s %s", s.SampleID, formatNumber(s.Value), firstNonEmpty(s.Unit, "ng/uL")))
				}
			}
			res.Summary = fmt.Sprintf("%d 个样本归一化至 %s ng / %s %s（偏低 %d 项）",
				len(samples), formatNumber(round4(targetMassNg)), formatNumber(round4(rxnUL)), normUnit, insufficientCount)
			return res
		}

		count, _ := numericValue(data["sample_count"])
		if count < 1 {
			count = 1
		}
		excess, _ := numericValue(data["excess_ratio"])
		if excess < 0 {
			excess = 0
		}
		if rxnErr == nil && rxnVal > 0 {
			tot := count * rxnVal * (1 + excess)
			res.Summary = fmt.Sprintf("%d 个样本 · 单样 %s %s · 总配液 %s %s", int(count), formatNumber(rxnVal), rxnUnit, formatNumber(round4(tot)), rxnUnit)
			res.Rows = []CalcRow{
				{Label: "单样反应体积", Amount: round4(rxnVal), Unit: rxnUnit, Note: fmt.Sprintf("样本数 %d", int(count))},
				{Label: "含余量总体系", Amount: round4(tot), Unit: rxnUnit, Note: fmt.Sprintf("含 %d%% 余量", int(math.Round(excess*100)))},
			}
			return res
		}
		res.Summary = fmt.Sprintf("归一化 %d 个样本至目标浓度", int(count))
		return res

	case "centrifuge":
		cm, ok := ParseCentrifugeFromCalculator(data)
		if !ok {
			res.Err = fmt.Errorf("invalid centrifuge calculator")
			return res
		}
		ev := scimath.ComputeCentrifuge(scimath.CentrifugeInput{
			Mode: cm.Mode, RadiusMM: cm.RadiusMM, RPM: cm.RPM, RCF: cm.RCF,
			MaxRotorRPM: cm.MaxRotorRPM, MaxRotorRCF: cm.MaxRotorRCF,
			DurationMin: cm.DurationMin, TempC: cm.TempC,
		})
		if !ev.Valid {
			res.Err = fmt.Errorf("%s", firstNonEmpty(ev.Error, "centrifuge parameters invalid"))
			return res
		}
		res.Summary = fmt.Sprintf("%.0f RPM · %.0f ×g (r=%.0f mm)", math.Round(ev.RPM), math.Round(ev.RCF), cm.RadiusMM)
		res.Rows = []CalcRow{
			{Label: "转速", Amount: round4(math.Round(ev.RPM)), Unit: "RPM"},
			{Label: "相对离心力", Amount: round4(math.Round(ev.RCF)), Unit: "×g"},
		}
		return res

	case "molarity":
		mm, ok := ParseMolarityFromCalculator(data)
		if !ok {
			res.Err = fmt.Errorf("invalid molarity calculator")
			return res
		}
		ev := scimath.ComputeMolarity(scimath.MolarityInput{
			Mode: mm.Mode, SoluteName: mm.SoluteName, MWGPerMol: mm.MWGPerMol,
			MolarityMM: mm.MolarityMM, VolumeML: mm.VolumeML, MassMG: mm.MassMG,
			PercentWV: mm.PercentWV, ConcMGPerML: mm.ConcMGPerML,
			PurityPct: mm.PurityPct, SaltFactor: mm.SaltFactor, DensityGPerML: mm.DensityGPerML,
		})
		if !ev.Valid {
			res.Err = fmt.Errorf("%s", firstNonEmpty(ev.Error, "molarity parameters invalid"))
			return res
		}
		res.Summary = fmt.Sprintf("%s · %.2f mM · %.3f g", firstNonEmpty(mm.SoluteName, "溶质"), ev.MolarityMM, ev.MassMG/1000.0)
		res.Rows = []CalcRow{
			{Label: "摩尔浓度", Amount: round4(ev.MolarityMM), Unit: "mM"},
			{Label: "实称质量", Amount: round4(ev.MassMG), Unit: "mg"},
			{Label: "质量体积比", Amount: round4(ev.PercentWV), Unit: "% w/v"},
			{Label: "质量浓度", Amount: round4(ev.ConcMGPerML), Unit: "mg/mL"},
		}
		return res

	case "formula":
		expr := textValue(data, "formula")
		if err := ValidateFormulaExpr(expr); err != nil {
			res.Err = err
			return res
		}
		vars := map[string]float64{}
		keys := []string{}
		if rawIn, ok := data["inputs"].(map[string]any); ok {
			for k, v := range rawIn {
				switch tv := v.(type) {
				case string:
					refKey := strings.TrimSpace(tv)
					if strings.HasPrefix(refKey, "@actual.") || strings.HasPrefix(refKey, "@param.") {
						refKey = strings.TrimPrefix(strings.TrimPrefix(refKey, "@actual."), "@param.")
						if actuals != nil {
							if av, found := actuals.Params[refKey]; found {
								vars[k] = av
								keys = append(keys, k)
								res.UsedActuals = append(res.UsedActuals, fmt.Sprintf("%s=%s", k, formatNumber(av)))
								continue
							}
						}
						if pv, _, found := docPlannedParamFloat(doc, refKey); found {
							vars[k] = pv
							keys = append(keys, k)
						}
					}
				default:
					if num, numOK := numericValue(v); numOK {
						vars[k] = num
						keys = append(keys, k)
					} else if qv, _, qerr := quantityParts(v); qerr == nil {
						vars[k] = qv
						keys = append(keys, k)
					} else if m, ok := v.(map[string]any); ok {
						if num, numOK := numericValue(m["value"]); numOK {
							vars[k] = num
							keys = append(keys, k)
						}
					}
				}
			}
		}
		if actuals != nil {
			for _, varName := range scimath.ExtractVars(expr) {
				if _, already := vars[varName]; already {
					continue
				}
				if av, ok := actuals.Params[varName]; ok {
					vars[varName] = av
					keys = append(keys, varName)
					res.UsedActuals = append(res.UsedActuals, fmt.Sprintf("%s=%s", varName, formatNumber(av)))
				}
			}
		}
		sort.Strings(keys)
		sort.Strings(res.UsedActuals)
		if len(vars) == 0 {
			res.Summary = fmt.Sprintf("公式：%s（Run 时代入实测值）", expr)
			return res
		}
		val, err := EvalFormula(expr, vars)
		if err != nil {
			res.Err = err
			return res
		}
		resUnit := textValue(data, "unit")
		res.Summary = fmt.Sprintf("%s = %s", expr, formatNumber(round4(val)))
		if resUnit != "" {
			res.Summary += " " + resUnit
		}
		res.Rows = []CalcRow{{Label: "计算结果", Amount: round4(val), Unit: resUnit, Note: expr}}
		return res

	case "seeding":
		in, err := buildWave1CellSeedingInputs(doc, data, actuals)
		if err != nil {
			res.Err = err
			return res
		}
		cntRes := scimath.CountCells(in.Count)
		if cntRes.HasCount && in.Seed.ActualStockCellsPerML == nil {
			v := cntRes.ViableCellsPerML
			in.Seed.ActualStockCellsPerML = &v
		}
		seedRes := scimath.ComputeCellSeeding(in.Seed)
		if seedRes.Readiness == scimath.OpReadinessInvalidTooDilute ||
			seedRes.Readiness == scimath.OpReadinessInvalidInsufficientStock ||
			seedRes.Readiness == scimath.OpReadinessInvalidInput {
			res.Err = fmt.Errorf("%s", seedRes.ErrorMsg)
			return res
		}
		res.Rows = []CalcRow{
			{Label: "需总细胞数", Amount: round4(seedRes.TotalCellsNeeded), Unit: "cells"},
			{Label: "总混悬液体积", Amount: round4(seedRes.TotalSuspensionUL), Unit: "uL"},
		}
		if seedRes.StockSuspensionUL != nil && seedRes.MediaVolumeUL != nil {
			res.Rows = append(res.Rows,
				CalcRow{Label: "细胞悬液", Amount: round4(*seedRes.StockSuspensionUL), Unit: "uL"},
				CalcRow{Label: "培养基", Amount: round4(*seedRes.MediaVolumeUL), Unit: "uL"},
			)
		}
		if seedRes.Readiness == scimath.OpReadinessDraftWaitingCount {
			res.Summary = fmt.Sprintf("待实测计数 · %d 孔共需 %s 细胞", in.Seed.TargetWellCount, formatNumber(round4(seedRes.TotalCellsNeeded)))
		} else {
			res.Summary = fmt.Sprintf("%d 孔接种 · 取悬液 %s uL + 培养基 %s uL",
				in.Seed.TargetWellCount, formatNumber(round4(*seedRes.StockSuspensionUL)), formatNumber(round4(*seedRes.MediaVolumeUL)))
		}
		return res

	case "ratio_dilution":
		in, err := buildWave1RatioInput(doc, data)
		if err != nil {
			res.Err = err
			return res
		}
		ratRes := scimath.ComputeRatioDilution(in)
		if !ratRes.Valid {
			res.Err = fmt.Errorf("%s", ratRes.ErrorMsg)
			return res
		}
		res.Rows = []CalcRow{
			{Label: "取母液体积", Amount: round4(ratRes.StockVolumeUL), Unit: "uL"},
			{Label: "稀释液体积", Amount: round4(ratRes.DiluentVolumeUL), Unit: "uL"},
			{Label: "工作液总体积", Amount: round4(ratRes.TotalVolumeUL), Unit: "uL"},
		}
		res.Summary = fmt.Sprintf("1:%s · %d 孔 · 母液 %s uL + 稀释液 %s uL",
			formatNumber(in.RatioDenom), in.TargetCount, formatNumber(round4(ratRes.StockVolumeUL)), formatNumber(round4(ratRes.DiluentVolumeUL)))
		return res
	}
	res.Err = fmt.Errorf("unsupported calculator mode %q", mode)
	return res
}

// Wave1SeedingInputs groups cell count and seeding solver inputs for a seeding calculator.
type Wave1SeedingInputs struct {
	Count scimath.CellCountInput
	Seed  scimath.CellSeedingInput
}

func boolValue(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	b, _ := m[key].(bool)
	return b
}

func normalizeStdModel(s string) analysis.StandardCurveModel {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "wls_1x", "wls_1_x":
		return analysis.StandardCurveWLS1X
	case "wls_1x2", "wls_1_x2":
		return analysis.StandardCurveWLS1X2
	case "4pl":
		return analysis.StandardCurve4PL
	default:
		return analysis.StandardCurveModel(strings.ToLower(strings.TrimSpace(s)))
	}
}

func pointXY(pm map[string]any) (float64, float64, bool) {
	x, xok := numericValue(pm["x"])
	if !xok {
		x, xok = numericValue(pm["concentration"])
	}
	if !xok {
		x, xok = numericValue(pm["conc"])
	}
	if !xok {
		x, xok = numericValue(pm["dose"])
	}
	y, yok := numericValue(pm["y"])
	if !yok {
		y, yok = numericValue(pm["signal"])
	}
	if !yok {
		y, yok = numericValue(pm["response"])
	}
	if !yok {
		y, yok = numericValue(pm["value"])
	}
	return x, y, xok && yok
}

func parseStandardPoints(inMap map[string]any) []analysis.StandardPoint {
	var out []analysis.StandardPoint
	for _, praw := range mapSlice(inMap["points"]) {
		x, y, ok := pointXY(praw)
		if !ok {
			continue
		}
		excl := boolValue(praw, "excluded")
		if boolValue(praw, "include") {
			excl = false
		}
		if _, hasInc := praw["included"]; hasInc {
			excl = !boolValue(praw, "included") || excl
		}
		out = append(out, analysis.StandardPoint{Concentration: x, Signal: y, Excluded: excl})
	}
	return out
}

func parseUnknownInputs(inMap map[string]any) []analysis.UnknownSampleInput {
	var out []analysis.UnknownSampleInput
	for _, um := range mapSlice(inMap["unknowns"]) {
		sig, _ := numericValue(um["signal"])
		df, _ := numericValue(um["dilution_factor"])
		out = append(out, analysis.UnknownSampleInput{SampleID: firstNonEmpty(textValue(um, "sample_id"), textValue(um, "label"), textValue(um, "id")), Signal: sig, DilutionFactor: df})
	}
	return out
}

func calcInputsMap(data map[string]any) map[string]any {
	if m, ok := data["inputs"].(map[string]any); ok && m != nil {
		return m
	}
	return data
}

// BuildDocPlateOperationContext builds the authoritative container and operation registries
// for ResolveOperationTargetInContext across all plates and container-bound operations in doc.
func BuildDocPlateOperationContext(doc *Document) PlateOperationContext {
	ctx := PlateOperationContext{
		Containers: map[string][]PlateWellState{},
		Operations: map[string]PlateOperationDef{},
	}
	if doc == nil {
		return ctx
	}
	platesByID := map[string]*Plate{}
	flat, _ := flattenModules(doc.Modules)
	for _, m := range flat {
		if m.Kind == "plate" && m.Plate != nil {
			platesByID[m.ID] = m.Plate
			ctx.Containers[m.ID] = PlateToCoreWellStates(m.Plate)
		}
	}
	for _, m := range flat {
		if m.Kind == "plate" || m.Kind == "group_table" {
			continue
		}
		inMap := calcInputsMap(m.Data)
		plateID := firstNonEmpty(
			textValue(m.Data, "plate_ref"),
			textValue(m.Data, "container_ref"),
			textValue(inMap, "plate_ref"),
			textValue(inMap, "container_ref"),
		)
		opID := firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"))
		mode := strings.ToLower(strings.TrimSpace(textValue(m.Data, "mode")))
		isCalcOp := m.Kind == "calculator" && (mode == "seeding" || mode == "ratio_dilution" || mode == "group_mastermix" || mode == "serial_dilution" || mode == "dilution_ladder" || mode == "cell_seeding")
		if plateID == "" && opID == "" && !isCalcOp {
			continue
		}
		defScope := OperationTargetScope(firstNonEmpty(textValue(inMap, "target_scope"), textValue(m.Data, "target_scope")))
		if defScope == "" {
			if mode == "seeding" || mode == "cell_seeding" {
				defScope = ScopeCellSeededWells
			} else {
				defScope = ScopeAllOccupiedWells
			}
		}
		groupIDs := calcStringSlice(inMap["group_ids"])
		if len(groupIDs) == 0 {
			groupIDs = calcStringSlice(m.Data["group_ids"])
		}
		var excluded []string
		if p := platesByID[plateID]; p != nil && len(p.ExcludedWells) > 0 {
			excluded = append([]string(nil), p.ExcludedWells...)
		}
		regID := firstNonEmpty(opID, m.ID)
		if regID == "" {
			continue
		}
		def := PlateOperationDef{
			OperationID:   regID,
			ContainerID:   plateID,
			DefaultScope:  defScope,
			GroupIDs:      groupIDs,
			ExcludedWells: excluded,
		}
		ctx.Operations[regID] = def
		if m.ID != "" && m.ID != regID {
			if _, exists := ctx.Operations[m.ID]; !exists {
				modDef := def
				modDef.OperationID = m.ID
				ctx.Operations[m.ID] = modDef
			}
		}
	}
	return ctx
}

func resolveCalcTargetStrictInContext(doc *Document, opCtx *PlateOperationContext, data map[string]any, defaultScope OperationTargetScope) (int, []string, OperationTargetRef, string, error) {
	inMap := calcInputsMap(data)
	plateID := firstNonEmpty(
		textValue(data, "plate_ref"),
		textValue(data, "container_ref"),
		textValue(inMap, "plate_ref"),
		textValue(inMap, "container_ref"),
	)
	opID := firstNonEmpty(textValue(data, "operation_id"), textValue(inMap, "operation_id"))
	scopeStr := firstNonEmpty(textValue(inMap, "target_scope"), textValue(data, "target_scope"))
	scope := defaultScope
	if scopeStr != "" {
		scope = OperationTargetScope(scopeStr)
	}
	groupIDs := calcStringSlice(inMap["group_ids"])
	if len(groupIDs) == 0 {
		groupIDs = calcStringSlice(data["group_ids"])
	}
	explicitWells := calcStringSlice(inMap["explicit_wells"])
	if len(explicitWells) == 0 {
		explicitWells = calcStringSlice(data["explicit_wells"])
	}
	excludeRoles := calcStringSlice(inMap["exclude_roles"])
	if len(excludeRoles) == 0 {
		excludeRoles = calcStringSlice(data["exclude_roles"])
	}
	layerFilter := map[string]string{}
	for _, srcMap := range []map[string]any{data, inMap} {
		if rawLF, ok := srcMap["layer_filter"].(map[string]any); ok {
			for k, v := range rawLF {
				ks := strings.TrimSpace(k)
				vs := strings.TrimSpace(fmt.Sprint(v))
				if ks != "" && vs != "" && vs != "<nil>" {
					layerFilter[ks] = vs
				}
			}
		}
	}
	if len(layerFilter) == 0 {
		layerFilter = nil
	}
	ref := OperationTargetRef{
		ContainerID:   plateID,
		OperationID:   opID,
		Scope:         scope,
		GroupIDs:      groupIDs,
		ExplicitWells: explicitWells,
		LayerFilter:   layerFilter,
		ExcludeRoles:  excludeRoles,
	}

	sourceMode := strings.ToLower(strings.TrimSpace(firstNonEmpty(textValue(inMap, "source_mode"), textValue(data, "source_mode"))))
	manualRaw, hasManual := inMap["target_well_count"]
	if !hasManual {
		manualRaw, hasManual = inMap["target_count"]
	}
	if !hasManual {
		manualRaw, hasManual = data["target_well_count"]
	}
	if sourceMode == "" {
		if plateID == "" && hasManual {
			sourceMode = "manual"
		} else {
			sourceMode = "bound"
		}
	}

	if sourceMode == "manual" {
		n, ok := numericValue(manualRaw)
		if !ok || math.Trunc(n) != n || int(n) <= 0 {
			return 0, nil, ref, sourceMode, fmt.Errorf("独立手动模式需要大于 0 的整数目标孔数")
		}
		return int(n), nil, ref, sourceMode, nil
	}

	if plateID == "" && opID == "" {
		return 0, nil, ref, sourceMode, fmt.Errorf("未绑定目标容器：请选择关联孔板或切换为独立手动模式")
	}
	if doc == nil {
		return 0, nil, ref, sourceMode, fmt.Errorf("缺少文档上下文，无法解析关联孔板 %q", plateID)
	}
	if scope == "" {
		return 0, nil, ref, sourceMode, fmt.Errorf("未指定目标作用域 target_scope")
	}
	ctx := opCtx
	if ctx == nil {
		built := BuildDocPlateOperationContext(doc)
		ctx = &built
	}
	wells, err := ResolveOperationTargetInContext(*ctx, ref)
	if err != nil {
		return 0, nil, ref, sourceMode, fmt.Errorf("目标容器解析失败：%w", err)
	}
	if len(wells) == 0 {
		return 0, nil, ref, sourceMode, fmt.Errorf("关联孔板 %q 中无符合目标作用域 (%s) 的孔位", plateID, scope)
	}
	return len(wells), wells, ref, sourceMode, nil
}

func strictIntSliceFromAny(raw any, fieldName string) ([]int, error) {
	if raw == nil {
		return nil, nil
	}
	switch typed := raw.(type) {
	case []int:
		out := make([]int, 0, len(typed))
		for _, v := range typed {
			if v < 0 {
				return nil, fmt.Errorf("%s 必须为非负整数", fieldName)
			}
			out = append(out, v)
		}
		return out, nil
	case []any:
		out := make([]int, 0, len(typed))
		for _, item := range typed {
			n, ok := numericValue(item)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < 0 {
				return nil, fmt.Errorf("%s 必须为非负整数", fieldName)
			}
			out = append(out, int(n))
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%s 格式无效，必须为整数数组", fieldName)
	}
}

func numOrDefault(raw any, def float64) float64 {
	if v, ok := numericValue(raw); ok {
		return v
	}
	return def
}

func optionalStrictFloat(m map[string]any, key string, def float64, minExclusive bool, minVal float64, errMsg string) (float64, error) {
	raw, exists := m[key]
	if !exists || raw == nil {
		return def, nil
	}
	if s, ok := raw.(string); ok && strings.TrimSpace(s) == "" {
		return def, nil
	}
	v, ok := numericValue(raw)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s", errMsg)
	}
	if (minExclusive && v <= minVal) || (!minExclusive && v < minVal) {
		return 0, fmt.Errorf("%s", errMsg)
	}
	return v, nil
}

func hasOptionalValue(m map[string]any, key string) bool {
	raw, exists := m[key]
	if !exists || raw == nil {
		return false
	}
	if s, ok := raw.(string); ok && strings.TrimSpace(s) == "" {
		return false
	}
	return true
}

func optionalStrictFloatPct(m map[string]any, key string, def float64, errMsg string) (float64, error) {
	if !hasOptionalValue(m, key) {
		return def, nil
	}
	v, ok := numericValue(m[key])
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) || !(v >= 0) || v > 100 {
		return 0, fmt.Errorf("%s", errMsg)
	}
	return v, nil
}

func optionalStrictFloatPtr(m map[string]any, key string, errMsg string) (*float64, error) {
	if !hasOptionalValue(m, key) {
		return nil, nil
	}
	v, ok := numericValue(m[key])
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) || !(v >= 0) {
		return nil, fmt.Errorf("%s", errMsg)
	}
	return &v, nil
}

// RunCellCountOverride carries Run-stage bench measurements that override Design defaults.
type RunCellCountOverride struct {
	SquareCounts           []int
	DeadCounts             []int
	DilutionFactor         *float64
	AvailableStockVolumeUL *float64
}

func buildWave1CellSeedingInputs(doc *Document, data map[string]any, actuals *CalcActualContext) (Wave1SeedingInputs, error) {
	in, _, err := BuildWave1CellSeedingInputsForContext(doc, BuildDocPlateOperationContext(doc), data, actuals, nil)
	return in, err
}

func BuildWave1CellSeedingInputsForContext(doc *Document, opCtx PlateOperationContext, data map[string]any, actuals *CalcActualContext, runOverride *RunCellCountOverride) (Wave1SeedingInputs, []string, error) {
	inMap := calcInputsMap(data)
	sqCounts, err := strictIntSliceFromAny(inMap["square_counts"], "活细胞计数")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	deadCounts, err := strictIntSliceFromAny(inMap["dead_counts"], "死细胞计数")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	dil, err := optionalStrictFloat(inMap, "dilution_factor", 1.0, true, 0, "稀释倍数必须大于 0")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	targetCells, err := optionalStrictFloat(inMap, "target_cells_per_well", 5000, true, 0, "每孔目标细胞数必须大于 0")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	volPerWell, err := optionalStrictFloat(inMap, "volume_per_well_ul", 100, true, 0, "单孔接种体积必须大于 0")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	overagePct, err := optionalStrictFloat(inMap, "overage_pct", 10, false, 0, "配制余量百分比不能为负")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	chamberML, err := optionalStrictFloat(inMap, "chamber_volume_ml", 0, true, 0, "计数腔体积必须大于 0")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	viabilityWarn, err := optionalStrictFloatPct(inMap, "min_viability_warn_pct", 0, "最低活率提示阈值必须在 0 到 100 之间")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	minPipette, err := optionalStrictFloat(inMap, "min_pipette_warn_ul", 0, false, 0, "最小移液提示量不能为负")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	availDesign, err := optionalStrictFloatPtr(inMap, "available_stock_volume_ul", "可用原液体积不能为负")
	if err != nil {
		return Wave1SeedingInputs{}, nil, err
	}
	var availOverride *float64
	if runOverride != nil {
		if runOverride.SquareCounts != nil {
			for _, c := range runOverride.SquareCounts {
				if c < 0 {
					return Wave1SeedingInputs{}, nil, fmt.Errorf("活细胞计数必须为非负整数")
				}
			}
			sqCounts = append([]int(nil), runOverride.SquareCounts...)
		}
		if runOverride.DeadCounts != nil {
			for _, c := range runOverride.DeadCounts {
				if c < 0 {
					return Wave1SeedingInputs{}, nil, fmt.Errorf("死细胞计数必须为非负整数")
				}
			}
			deadCounts = append([]int(nil), runOverride.DeadCounts...)
		}
		if runOverride.DilutionFactor != nil {
			d := *runOverride.DilutionFactor
			if math.IsNaN(d) || math.IsInf(d, 0) || !(d > 0) {
				return Wave1SeedingInputs{}, nil, fmt.Errorf("稀释倍数必须大于 0")
			}
			dil = d
		}
		if runOverride.AvailableStockVolumeUL != nil {
			v := *runOverride.AvailableStockVolumeUL
			if math.IsNaN(v) || math.IsInf(v, 0) || !(v >= 0) {
				return Wave1SeedingInputs{}, nil, fmt.Errorf("可用原液体积不能为负")
			}
			availOverride = &v
		}
	}
	countIn := scimath.CellCountInput{
		SquareCounts:        sqCounts,
		DeadCounts:          deadCounts,
		DilutionFactor:      dil,
		ChamberVolumeML:     chamberML,
		MinViabilityWarnPct: viabilityWarn,
	}
	var actualStock *float64
	if hasOptionalValue(inMap, "actual_stock_cells_per_ml") {
		v, aErr := optionalStrictFloat(inMap, "actual_stock_cells_per_ml", 0, true, 0, "实测原液浓度必须大于 0")
		if aErr != nil {
			return Wave1SeedingInputs{}, nil, aErr
		}
		actualStock = &v
	} else if actuals != nil {
		if av, ok := actuals.Params["stock_cells_per_ml"]; ok && av > 0 {
			actualStock = &av
		}
	}
	availVol := availDesign
	if availOverride != nil {
		availVol = availOverride
	}
	targetCount, resolvedWells, _, _, targetErr := resolveCalcTargetStrictInContext(doc, &opCtx, data, ScopeCellSeededWells)
	if targetErr != nil {
		return Wave1SeedingInputs{Count: countIn}, nil, targetErr
	}
	seedIn := scimath.CellSeedingInput{
		TargetCellsPerWell:     targetCells,
		VolumePerWellUL:        volPerWell,
		TargetWellCount:        targetCount,
		OveragePct:             overagePct,
		ActualStockCellsPerML:  actualStock,
		AvailableStockVolumeUL: availVol,
		MinPipetteWarnUL:       minPipette,
	}
	return Wave1SeedingInputs{Count: countIn, Seed: seedIn}, resolvedWells, nil
}

func buildWave1RatioInput(doc *Document, data map[string]any) (scimath.RatioDilutionInput, error) {
	in, _, err := BuildWave1RatioInputForContext(doc, BuildDocPlateOperationContext(doc), data)
	return in, err
}

func BuildWave1RatioInputForContext(doc *Document, opCtx PlateOperationContext, data map[string]any) (scimath.RatioDilutionInput, []string, error) {
	inMap := calcInputsMap(data)
	ratioDenom, err := optionalStrictFloat(inMap, "ratio_denom", 10, false, 1, "稀释比例分母须大于等于 1")
	if err != nil {
		return scimath.RatioDilutionInput{}, nil, err
	}
	volPerTarget, err := optionalStrictFloat(inMap, "volume_per_target_ul", 100, true, 0, "单孔配液用量必须大于 0")
	if err != nil {
		return scimath.RatioDilutionInput{}, nil, err
	}
	overagePct, err := optionalStrictFloat(inMap, "overage_pct", 10, false, 0, "配制余量百分比不能为负")
	if err != nil {
		return scimath.RatioDilutionInput{}, nil, err
	}
	minPipette, err := optionalStrictFloat(inMap, "min_pipette_warn_ul", 0, false, 0, "最小移液提示量不能为负")
	if err != nil {
		return scimath.RatioDilutionInput{}, nil, err
	}
	targetCount, resolvedWells, _, _, targetErr := resolveCalcTargetStrictInContext(doc, &opCtx, data, ScopeAllOccupiedWells)
	if targetErr != nil {
		return scimath.RatioDilutionInput{}, nil, targetErr
	}
	return scimath.RatioDilutionInput{
		RatioDenom:        ratioDenom,
		VolumePerTargetUL: volPerTarget,
		TargetCount:       targetCount,
		OveragePct:        overagePct,
		Mode:              "simple_dilution",
		MinPipetteWarnUL:  minPipette,
	}, resolvedWells, nil
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func isFiniteNum(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
