package asterdoc

import (
	"fmt"
	"math"
	"strings"
)

// CalcStructureKind classifies the scientific structure of a calculator@1 module
// for downstream visual projection without duplicating any evaluation logic.
type CalcStructureKind string

const (
	CalcStructureSingleValue    CalcStructureKind = "single_value"
	CalcStructureDilution       CalcStructureKind = "dilution"
	CalcStructureMultiComponent CalcStructureKind = "multi_component"
	CalcStructureSerialDilution CalcStructureKind = "serial_dilution"
	CalcStructureMultiGroup     CalcStructureKind = "multi_group"
	CalcStructureStandardCurve  CalcStructureKind = "standard_curve"
	CalcStructureFormulaTable   CalcStructureKind = "formula_table"
)

// CalcComponentPart represents one component or reagent part in a mixture/dilution projection.
type CalcComponentPart struct {
	Label    string
	VolumeML float64
	Ratio    float64
	Unit     string
	Note     string
}

// CalcLadderStep represents one dilution step in a serial_dilution ladder projection.
type CalcLadderStep struct {
	StepLabel    string
	ConcText     string
	TransferText string
	TotalText    string
	Ratio        float64
}

// CalcProjectionData is the single-authority projection input compiled strictly from
// EvalCalculatorWithActuals for downstream AsterViz / Manuscript renderers.
type CalcProjectionData struct {
	ModuleID        string
	Title           string
	Mode            string
	Structure       CalcStructureKind
	Summary         string
	TargetVolumeML  float64
	StockConcX      float64
	TargetConcX     float64
	StockVolumeML   float64
	SolventVolumeML float64
	Components      []CalcComponentPart
	Steps           []CalcLadderStep
	Rows            []CalcRow
	UsedActuals     []string
	Err             error
}

// BuildCalcProjectionData builds CalcProjectionData strictly backed by the authoritative
// EvalCalculatorWithActuals evaluator. It never re-implements dilution or formula math.
func BuildCalcProjectionData(doc *Document, mod *Module, actuals *CalcActualContext) CalcProjectionData {
	if mod == nil || mod.Data == nil {
		return CalcProjectionData{
			Structure: CalcStructureSingleValue,
			Err:       fmt.Errorf("calculator module is nil"),
		}
	}

	res := EvalCalculatorWithActuals(doc, mod.Data, actuals)
	out := CalcProjectionData{
		ModuleID:    mod.ID,
		Title:       firstNonEmpty(textValue(mod.Data, "title"), mod.ID, "计算器"),
		Mode:        res.Mode,
		Summary:     res.Summary,
		Rows:        res.Rows,
		UsedActuals: res.UsedActuals,
		Err:         res.Err,
	}

	hasRowsTable := len(mapSlice(mod.Data["rows"])) > 0
	if hasRowsTable {
		if res.Mode == "standard_curve" {
			out.Structure = CalcStructureStandardCurve
			return out
		}
		if conserved, ok := tryBuildConservedSolutionFromRows(mod, res, out); ok {
			return conserved
		}
		out.Structure = CalcStructureFormulaTable
		return out
	}

	switch res.Mode {
	case "dilution":
		out.Structure = CalcStructureDilution
		if res.Err != nil {
			return out
		}
		if sv, su, err := quantityParts(mod.Data["stock"]); err == nil {
			if stockRef := textValue(mod.Data, "stock_ref"); stockRef != "" {
				stockKey := strings.TrimPrefix(strings.TrimPrefix(stockRef, "@actual."), "@param.")
				if actuals != nil {
					if av, ok := actuals.Params[stockKey]; ok && av > 0 {
						sv = av
						if au := actuals.ParamUnits[stockKey]; au != "" {
							su = au
						}
					}
				} else if pv, pu, ok := docPlannedParamFloat(doc, stockKey); ok && pv > 0 {
					sv = pv
					if pu != "" {
						su = pu
					}
				}
			}
			_ = su
			out.StockConcX = sv
		}
		if tv, _, err := quantityParts(mod.Data["target"]); err == nil {
			out.TargetConcX = tv
		}
		// Consume authoritative volumes from EvalCalculatorWithActuals rows:
		// Row 0 = Stock Volume (V1), Row 1 = Diluent Volume, Row 2 = Target Total Volume (V2).
		if len(res.Rows) >= 3 {
			if v, ok := volumeToML(res.Rows[0].Amount, res.Rows[0].Unit); ok {
				out.StockVolumeML = round4(v)
			}
			if v, ok := volumeToML(res.Rows[1].Amount, res.Rows[1].Unit); ok {
				out.SolventVolumeML = round4(v)
			}
			if v, ok := volumeToML(res.Rows[2].Amount, res.Rows[2].Unit); ok {
				out.TargetVolumeML = round4(v)
			}
			if out.TargetVolumeML > 0 {
				out.Components = []CalcComponentPart{
					{
						Label:    res.Rows[0].Label,
						VolumeML: out.StockVolumeML,
						Ratio:    round4(out.StockVolumeML / out.TargetVolumeML),
						Unit:     res.Rows[0].Unit,
						Note:     res.Rows[0].Note,
					},
					{
						Label:    res.Rows[1].Label,
						VolumeML: out.SolventVolumeML,
						Ratio:    round4(out.SolventVolumeML / out.TargetVolumeML),
						Unit:     res.Rows[1].Unit,
						Note:     res.Rows[1].Note,
					},
				}
			}
		}

	case "group_mastermix":
		comps := mapSlice(mod.Data["components"])
		if len(comps) > 0 {
			out.Structure = CalcStructureMultiComponent
		} else if len(res.Rows) > 1 {
			out.Structure = CalcStructureMultiGroup
		} else {
			out.Structure = CalcStructureSingleValue
		}
		if res.Err != nil {
			return out
		}
		// EvalCalculatorWithActuals emits group rows first, followed by len(comps) component rows.
		groupRowCount := len(res.Rows) - len(comps)
		if groupRowCount < 0 {
			groupRowCount = 0
		}
		var totalML float64
		for i := 0; i < groupRowCount; i++ {
			if v, ok := volumeToML(res.Rows[i].Amount, res.Rows[i].Unit); ok {
				totalML += v
			}
		}
		out.TargetVolumeML = round4(totalML)

		partStart := groupRowCount
		if len(comps) == 0 {
			partStart = 0
		}
		for i := partStart; i < len(res.Rows); i++ {
			r := res.Rows[i]
			volML, isVol := volumeToML(r.Amount, r.Unit)
			ratio := 0.0
			if isVol && out.TargetVolumeML > 0 {
				ratio = round4(volML / out.TargetVolumeML)
			}
			out.Components = append(out.Components, CalcComponentPart{
				Label:    r.Label,
				VolumeML: round4(volML),
				Ratio:    ratio,
				Unit:     r.Unit,
				Note:     r.Note,
			})
		}

	case "serial_dilution":
		out.Structure = CalcStructureSerialDilution
		if res.Err != nil {
			return out
		}
		df, _ := numericValue(mod.Data["dilution_factor"])
		for i, r := range res.Rows {
			concText := ""
			if start := strings.Index(r.Label, "("); start >= 0 {
				if end := strings.Index(r.Label[start:], ")"); end > 1 {
					concText = r.Label[start+1 : start+end]
				}
			}
			ratio := 0.0
			if df > 1 {
				ratio = 1.0 / math.Pow(df, float64(i+1))
			}
			totalText := r.Note
			if df > 1 && r.Amount > 0 {
				if vML, ok := volumeToML(r.Amount*df, r.Unit); ok && out.TargetVolumeML == 0 {
					out.TargetVolumeML = round4(vML)
				}
				totalText = fmt.Sprintf("%s %s (%s)", formatNumber(round4(r.Amount*df)), DisplayUnit(r.Unit), r.Note)
			}
			out.Steps = append(out.Steps, CalcLadderStep{
				StepLabel:    r.Label,
				ConcText:     concText,
				TransferText: fmt.Sprintf("%s %s", formatNumber(r.Amount), DisplayUnit(r.Unit)),
				TotalText:    totalText,
				Ratio:        ratio,
			})
		}

	case "sample_normalize":
		if len(res.Rows) > 1 {
			out.Structure = CalcStructureMultiGroup
		} else {
			out.Structure = CalcStructureSingleValue
		}

	case "standard_curve":
		out.Structure = CalcStructureStandardCurve

	case "formula":
		out.Structure = CalcStructureSingleValue

	default:
		out.Structure = CalcStructureSingleValue
	}

	return out
}

func tryBuildConservedSolutionFromRows(mod *Module, res CalcResult, base CalcProjectionData) (CalcProjectionData, bool) {
	if res.Err != nil || mod == nil || mod.Data == nil {
		return base, false
	}
	rawRows := mapSlice(mod.Data["rows"])
	if len(rawRows) == 0 || len(rawRows) != len(res.Rows) {
		return base, false
	}

	type volEntry struct {
		row   CalcRow
		volML float64
	}
	var (
		hasTotal   bool
		totalEntry volEntry
		hasSolvent bool
		solvEntry  volEntry
		stocks     []volEntry
	)

	for i, rm := range rawRows {
		r := res.Rows[i]
		rowKind := strings.ToLower(strings.TrimSpace(textValue(rm, "kind")))
		key := strings.ToLower(strings.TrimSpace(textValue(rm, "key")))
		volML, isVol := volumeToML(r.Amount, r.Unit)
		if !isVol {
			if rowKind == "input" {
				continue
			}
			return base, false
		}
		if volML < 0 {
			return base, false
		}

		switch {
		case isTotalVolumeRow(key, r.Label):
			if hasTotal || volML <= 0 {
				return base, false
			}
			hasTotal = true
			totalEntry = volEntry{row: r, volML: volML}
		case isSolventVolumeRow(key, r.Label):
			if hasSolvent {
				return base, false
			}
			hasSolvent = true
			solvEntry = volEntry{row: r, volML: volML}
		case rowKind == "input":
			continue
		default:
			if volML <= 0 {
				return base, false
			}
			stocks = append(stocks, volEntry{row: r, volML: volML})
		}
	}

	if !hasTotal || !hasSolvent || len(stocks) == 0 || totalEntry.volML <= 0 {
		return base, false
	}

	var stockSumML float64
	for _, st := range stocks {
		stockSumML += st.volML
	}
	tol := math.Max(1e-4, 1e-3*totalEntry.volML)
	if math.Abs((solvEntry.volML+stockSumML)-totalEntry.volML) > tol {
		return base, false
	}

	out := base
	out.TargetVolumeML = round4(totalEntry.volML)
	out.SolventVolumeML = round4(solvEntry.volML)
	if len(stocks) == 1 {
		out.Structure = CalcStructureDilution
		out.StockVolumeML = round4(stocks[0].volML)
	} else {
		out.Structure = CalcStructureMultiComponent
	}
	for _, st := range stocks {
		out.Components = append(out.Components, CalcComponentPart{
			Label:    st.row.Label,
			VolumeML: round4(st.volML),
			Ratio:    round4(st.volML / totalEntry.volML),
			Unit:     st.row.Unit,
			Note:     st.row.Note,
		})
	}
	out.Components = append(out.Components, CalcComponentPart{
		Label:    solvEntry.row.Label,
		VolumeML: round4(solvEntry.volML),
		Ratio:    round4(solvEntry.volML / totalEntry.volML),
		Unit:     solvEntry.row.Unit,
		Note:     solvEntry.row.Note,
	})
	return out, true
}

func isTotalVolumeRow(key, label string) bool {
	switch key {
	case "v_tot", "v_total", "total_vol", "v2", "v_2", "final_volume":
		return true
	}
	return strings.Contains(label, "总体积") ||
		strings.Contains(label, "终体积") ||
		strings.Contains(label, "目标总体积") ||
		strings.Contains(label, "总需求")
}

func isSolventVolumeRow(key, label string) bool {
	switch key {
	case "solvent", "v_solvent", "diluent", "v_diluent", "v_solv", "v_buf", "v_buffer", "v_h2o", "v_water", "v_medium":
		return true
	}
	return strings.Contains(label, "稀释液") ||
		strings.Contains(label, "溶剂") ||
		strings.Contains(label, "补液") ||
		strings.Contains(label, "补足")
}

func volumeToML(val float64, unit string) (float64, bool) {
	dim, _, known := UnitDimension(unit)
	if !known || dim != "volume" {
		return 0, false
	}
	out, ok, same := ConvertScientificUnit(val, unit, "mL")
	if !ok || !same {
		return 0, false
	}
	return out, true
}
