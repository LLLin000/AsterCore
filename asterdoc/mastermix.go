package asterdoc

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
)

// MasterMixBlockModel is the canonical SC-12 document model backed by
// calculator@1 (`mode: "group_mastermix"`).
type MasterMixBlockModel struct {
	Title         string                         `json:"title"`
	PresetName    string                         `json:"presetName,omitempty"`
	TargetRef     OperationTargetRef             `json:"targetRef"`
	SourceMode    string                         `json:"sourceMode"` // "bound" | "manual"
	ReactionCount int                            `json:"reactionCount"`
	ReactionVolUL float64                        `json:"reactionVolUL"`
	OveragePct    float64                        `json:"overagePct"`
	Components    []scimath.MasterMixComponent   `json:"components"`
}

// IsWave4MasterMixCalculator reports whether a calculator@1 payload carries structured SC-12
// Master Mix step_order / comp_mode / reaction_vol_ul metadata (leaving legacy huvec-tube/rt-qpcr formats untouched).
func IsWave4MasterMixCalculator(data map[string]any) bool {
	if data == nil {
		return false
	}
	if strings.TrimSpace(textValue(data, "kind")) != "" && textValue(data, "kind") != "calculator" {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(textValue(data, "mode")), "group_mastermix") {
		return false
	}
	if inMap, ok := data["inputs"].(map[string]any); ok {
		if _, hasRV := numericValue(inMap["reaction_vol_ul"]); hasRV {
			return true
		}
		if strings.TrimSpace(textValue(inMap, "preset_name")) != "" {
			return true
		}
	}
	for _, cm := range mapSlice(data["components"]) {
		if _, hasOrd := numericValue(cm["step_order"]); hasOrd {
			return true
		}
		if strings.TrimSpace(textValue(cm, "comp_mode")) != "" {
			return true
		}
	}
	return false
}

// DefaultMasterMixBlockModel builds an illustrative 20 µL SYBR qPCR Master Mix in user pipetting order.
func DefaultMasterMixBlockModel() MasterMixBlockModel {
	return MasterMixBlockModel{
		Title:         "qPCR Master Mix 配制清单",
		PresetName:    "qPCR SYBR 20 µL",
		SourceMode:    "manual",
		ReactionCount: 16,
		ReactionVolUL: 20.0,
		OveragePct:    10.0,
		Components: []scimath.MasterMixComponent{
			{ID: "mm-1", Name: "RNase-free Water", Mode: scimath.MasterMixModeBalanceWater, StepOrder: 1, Role: "water"},
			{ID: "mm-2", Name: "2X SYBR Master Mix", Mode: scimath.MasterMixModeConc, StepOrder: 2, StockConc: 2, FinalConc: 1, ConcUnit: "X", Role: "reagent"},
			{ID: "mm-3", Name: "Forward Primer (10 µM)", Mode: scimath.MasterMixModeConc, StepOrder: 3, StockConc: 10, FinalConc: 400, StockUnit: "uM", FinalUnit: "nM", Role: "primer"},
			{ID: "mm-4", Name: "Reverse Primer (10 µM)", Mode: scimath.MasterMixModeConc, StepOrder: 4, StockConc: 10, FinalConc: 400, StockUnit: "uM", FinalUnit: "nM", Role: "primer"},
			{ID: "mm-5", Name: "cDNA Template", Mode: scimath.MasterMixModeFixedVol, StepOrder: 5, PerRxnUL: 2.0, Role: "template", ExcludeFromMasterMix: true},
		},
	}
}

// ParseMasterMixFromCalculator parses a calculator@1 YAML map into MasterMixBlockModel and resolves
// bound plate/rack targets when doc is provided.
func ParseMasterMixFromCalculator(doc *Document, data map[string]any) (MasterMixBlockModel, bool) {
	if !IsWave4MasterMixCalculator(data) {
		return MasterMixBlockModel{}, false
	}
	inMap, _ := data["inputs"].(map[string]any)
	m := MasterMixBlockModel{
		Title:         firstNonEmpty(textValue(data, "title"), "Master Mix 配制清单"),
		PresetName:    textValue(inMap, "preset_name"),
		TargetRef:     parseOperationTargetRefFromCalc(data),
		SourceMode:    firstNonEmpty(textValue(inMap, "source_mode"), "manual"),
		ReactionCount: 8,
		ReactionVolUL: 20.0,
		OveragePct:    10.0,
	}
	if m.TargetRef.ContainerID != "" && textValue(inMap, "source_mode") == "" {
		m.SourceMode = "bound"
	}
	if rv, ok := numericValue(inMap["reaction_vol_ul"]); ok && rv > 0 {
		m.ReactionVolUL = rv
	} else if vpu, ok2 := data["volume_per_unit"].(map[string]any); ok2 {
		if qv, qok := numericValue(vpu["value"]); qok && qv > 0 {
			m.ReactionVolUL = qv
		}
	}
	if op, ok := numericValue(inMap["overage_pct"]); ok && op >= 0 {
		m.OveragePct = op
	} else if ex, ok2 := numericValue(data["excess_ratio"]); ok2 && ex >= 0 {
		m.OveragePct = ex * 100.0
	}
	if rc, ok := numericValue(inMap["reaction_count"]); ok && rc >= 1 {
		m.ReactionCount = int(rc)
	} else if sc, ok2 := numericValue(data["sample_count"]); ok2 && sc >= 1 {
		m.ReactionCount = int(sc)
	}
	if doc != nil && m.SourceMode == "bound" && m.TargetRef.ContainerID != "" {
		if p, found := doc.PlateByID(m.TargetRef.ContainerID); found {
			effRef := effectiveMasterMixTargetRef(p, m.TargetRef)
			if wells, werr := ResolveOperationTargetWells(PlateWellStatesFromPlate(p), effRef); werr == nil && len(wells) > 0 {
				m.ReactionCount = len(wells)
			}
		}
	}

	for idx, cm := range mapSlice(data["components"]) {
		compMode := scimath.MasterMixComponentMode(firstNonEmpty(textValue(cm, "comp_mode"), string(scimath.MasterMixModeFixedVol)))
		stepOrd := idx + 1
		if so, ok := numericValue(cm["step_order"]); ok && so >= 1 {
			stepOrd = int(so)
		}
		perRxn, _ := numericValue(cm["per_rxn_ul"])
		stockConc, _ := numericValue(cm["stock_conc"])
		finalConc, _ := numericValue(cm["final_conc"])
		stockPct, _ := numericValue(cm["stock_percent"])
		targetPct, _ := numericValue(cm["target_percent"])
		excl, _ := cm["exclude_from_mastermix"].(bool)
		m.Components = append(m.Components, scimath.MasterMixComponent{
			ID:                   firstNonEmpty(textValue(cm, "id"), fmt.Sprintf("mm-%d", idx+1)),
			Name:                 textValue(cm, "name"),
			Mode:                 compMode,
			StepOrder:            stepOrd,
			PerRxnUL:             perRxn,
			StockConc:            stockConc,
			FinalConc:            finalConc,
			ConcUnit:             textValue(cm, "conc_unit"),
			StockUnit:            textValue(cm, "stock_unit"),
			FinalUnit:            textValue(cm, "final_unit"),
			StockPct:             stockPct,
			TargetPct:            targetPct,
			Role:                 textValue(cm, "role"),
			ExcludeFromMasterMix: excl,
			Note:                 textValue(cm, "note"),
		})
	}
	return m, true
}

// EvalMasterMixBlock computes the deterministic MasterMixPlan for a document model.
func EvalMasterMixBlock(doc *Document, m MasterMixBlockModel) (scimath.MasterMixPlan, []string) {
	rc := m.ReactionCount
	var resolvedWells []string
	if doc != nil && m.SourceMode == "bound" && m.TargetRef.ContainerID != "" {
		if p, found := doc.PlateByID(m.TargetRef.ContainerID); found {
			effRef := effectiveMasterMixTargetRef(p, m.TargetRef)
			if wells, werr := ResolveOperationTargetWells(PlateWellStatesFromPlate(p), effRef); werr == nil {
				resolvedWells = wells
				if len(wells) > 0 {
					rc = len(wells)
				}
			}
		}
	}
	plan := scimath.EvalMasterMix(scimath.MasterMixInput{
		ReactionCount: rc,
		ReactionVolUL: m.ReactionVolUL,
		OveragePct:    m.OveragePct,
		Components:    m.Components,
	})
	return plan, resolvedWells
}

// SerializeMasterMixToCalculator encodes MasterMixBlockModel into a calculator@1 map
// satisfying spec.go's calculator-fields + modules.json schema rules.
func SerializeMasterMixToCalculator(id, title string, m MasterMixBlockModel) map[string]any {
	if strings.TrimSpace(id) == "" {
		id = "calc-mastermix"
	}
	if strings.TrimSpace(title) == "" {
		title = firstNonEmpty(m.Title, "Master Mix 配制清单")
	}
	inMap := map[string]any{
		"source_mode":     firstNonEmpty(m.SourceMode, "manual"),
		"reaction_count":  m.ReactionCount,
		"reaction_vol_ul": m.ReactionVolUL,
		"overage_pct":     m.OveragePct,
	}
	if m.PresetName != "" {
		inMap["preset_name"] = m.PresetName
	}
	if m.TargetRef.Scope != "" {
		inMap["target_scope"] = string(m.TargetRef.Scope)
	}
	if len(m.TargetRef.LayerFilter) > 0 {
		inMap["layer_filter"] = m.TargetRef.LayerFilter
	}
	if len(m.TargetRef.GroupIDs) > 0 {
		inMap["group_ids"] = m.TargetRef.GroupIDs
	}
	if len(m.TargetRef.ExcludeRoles) > 0 {
		inMap["exclude_roles"] = m.TargetRef.ExcludeRoles
	}

	var comps []any
	for idx, c := range m.Components {
		ord := c.StepOrder
		if ord <= 0 {
			ord = idx + 1
		}
		cm := map[string]any{
			"id":                     firstNonEmpty(c.ID, fmt.Sprintf("mm-%d", idx+1)),
			"name":                   c.Name,
			"step_order":             ord,
			"comp_mode":              string(c.Mode),
			"per_rxn_ul":             c.PerRxnUL,
			"exclude_from_mastermix": c.ExcludeFromMasterMix,
		}
		if c.StockConc > 0 {
			cm["stock_conc"] = c.StockConc
		}
		if c.FinalConc > 0 {
			cm["final_conc"] = c.FinalConc
		}
		if c.ConcUnit != "" {
			cm["conc_unit"] = c.ConcUnit
		}
		if c.StockUnit != "" {
			cm["stock_unit"] = c.StockUnit
		}
		if c.FinalUnit != "" {
			cm["final_unit"] = c.FinalUnit
		}
		if c.StockPct > 0 {
			cm["stock_percent"] = c.StockPct
		}
		if c.TargetPct > 0 {
			cm["target_percent"] = c.TargetPct
		}
		if c.Role != "" {
			cm["role"] = c.Role
		}
		if c.Note != "" {
			cm["note"] = c.Note
		}
		comps = append(comps, cm)
	}

	out := map[string]any{
		"kind":            "calculator",
		"id":              id,
		"schema":          1,
		"title":           title,
		"mode":            "group_mastermix",
		"sample_count":    m.ReactionCount,
		"volume_per_unit": map[string]any{"value": m.ReactionVolUL, "unit": "uL"},
		"excess_ratio":    m.OveragePct / 100.0,
		"components":      comps,
		"inputs":          inMap,
	}
	if m.TargetRef.ContainerID != "" && m.SourceMode == "bound" {
		out["plate_ref"] = m.TargetRef.ContainerID
	}
	return out
}

// PlateWellStatesFromPlate extracts PlateWellState slices from a Plate for ResolveOperationTargetWells.
func PlateWellStatesFromPlate(p *Plate) []PlateWellState {
	if p == nil {
		return nil
	}
	wg := p.WellGroups()
	wellSet := map[string]bool{}
	for w := range wg {
		wellSet[w] = true
	}
	for w := range p.Roles {
		wellSet[w] = true
	}
	for w := range p.Samples {
		wellSet[w] = true
	}
	keys := keysFromMap(wellSet)
	out := make([]PlateWellState, 0, len(keys))
	for _, w := range keys {
		out = append(out, PlateWellState{
			Well:    w,
			GroupID: wg[w],
			Role:    p.Roles[w],
			Layers:  p.WellFactors(w),
		})
	}
	return out
}

func parseOperationTargetRefFromCalc(data map[string]any) OperationTargetRef {
	inMap, _ := data["inputs"].(map[string]any)
	ref := OperationTargetRef{
		ContainerID:   firstNonEmpty(textValue(data, "plate_ref"), textValue(data, "container_ref")),
		OperationID:   textValue(inMap, "operation_id"),
		Scope:         OperationTargetScope(textValue(inMap, "target_scope")),
		GroupIDs:      wbStringSlice(inMap["group_ids"]),
		ExplicitWells: wbStringSlice(inMap["explicit_wells"]),
		ExcludeRoles:  wbStringSlice(inMap["exclude_roles"]),
	}
	if lfRaw, ok := inMap["layer_filter"].(map[string]any); ok && len(lfRaw) > 0 {
		ref.LayerFilter = map[string]string{}
		for k, v := range lfRaw {
			if sv, ok2 := v.(string); ok2 && strings.TrimSpace(sv) != "" {
				ref.LayerFilter[k] = sv
			}
		}
	}
	if ref.Scope == "" && ref.ContainerID != "" {
		ref.Scope = ScopeAllOccupiedWells
	}
	return ref
}

func effectiveMasterMixTargetRef(p *Plate, ref OperationTargetRef) OperationTargetRef {
	if p == nil || !IsGelLanesPlate(p) || ref.Scope != ScopeExcludeNegativeControls {
		return ref
	}
	for _, ex := range ref.ExcludeRoles {
		if strings.EqualFold(strings.TrimSpace(ex), "standard") {
			return ref
		}
	}
	out := ref
	out.ExcludeRoles = append(append([]string(nil), ref.ExcludeRoles...), "standard")
	return out
}
