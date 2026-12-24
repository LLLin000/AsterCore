package astercmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
	"gopkg.in/yaml.v3"
)

func plateStructToMap(p *asterdoc.Plate) map[string]any {
	if p == nil {
		return nil
	}
	raw, err := yaml.Marshal(p)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := yaml.Unmarshal(raw, &out); err != nil {
		return nil
	}
	if norm, ok := normalizeMapYAML(out).(map[string]any); ok {
		if _, hasGroups := norm["groups"]; !hasGroups || norm["groups"] == nil {
			norm["groups"] = map[string]any{}
		}
		return norm
	}
	return out
}

func normalizeMapYAML(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		cp := make(map[string]any, len(tv))
		for k, val := range tv {
			cp[k] = normalizeMapYAML(val)
		}
		return cp
	case map[any]any:
		cp := make(map[string]any, len(tv))
		for k, val := range tv {
			cp[fmt.Sprint(k)] = normalizeMapYAML(val)
		}
		return cp
	case []any:
		cp := make([]any, len(tv))
		for i, val := range tv {
			cp[i] = normalizeMapYAML(val)
		}
		return cp
	default:
		return v
	}
}

func flattenDocModules(doc *asterdoc.Document) []asterdoc.Module {
	if doc == nil {
		return nil
	}
	flat := make([]asterdoc.Module, 0, len(doc.Modules))
	for _, m := range doc.Modules {
		flat = append(flat, m)
		if m.Kind == "step" {
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					bm, _ := raw.(map[string]any)
					if bm == nil {
						continue
					}
					var pl *asterdoc.Plate
					if fmt.Sprint(bm["kind"]) == "plate" {
						if p, ok := doc.PlateByID(fmt.Sprint(bm["id"])); ok {
							pl = p
						}
					}
					flat = append(flat, asterdoc.Module{
						Kind:  fmt.Sprint(bm["kind"]),
						ID:    fmt.Sprint(bm["id"]),
						Plate: pl,
						Data:  bm,
					})
				}
			}
		}
	}
	return flat
}

func latestPlateIDInDoc(doc *asterdoc.Document) string {
	var id string
	for _, m := range flattenDocModules(doc) {
		if m.Kind == "plate" && strings.TrimSpace(m.ID) != "" {
			id = m.ID
		}
	}
	return id
}

func defaultExtendedCalculatorPreset(doc *asterdoc.Document, stepID, preset string) map[string]any {
	prefix := firstNonEmptyStr(strings.TrimSpace(stepID), "calc")
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "serial_dilution":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-calc")
		return map[string]any{
			"kind":   "calculator",
			"id":     id,
			"schema": 1,
			"title":  "连续梯度稀释",
			"mode":   "serial_dilution",
			"inputs": map[string]any{
				"top_conc":        100.0,
				"conc_unit":       "µM",
				"dilution_factor": 2.0,
				"steps_count":     6,
				"step_volume_ul":  200.0,
				"dead_volume_ul":  20.0,
				"include_zero":    true,
			},
		}
	case "standard_curve":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-calc")
		return map[string]any{
			"kind":   "calculator",
			"id":     id,
			"schema": 1,
			"title":  "标准曲线拟合与反算",
			"mode":   "standard_curve",
			"inputs": map[string]any{
				"model":       "ols",
				"metric":      "",
				"x_unit":      "µg/mL",
				"source_mode": "manual",
				"points":      []any{},
				"unknowns":    []any{},
			},
		}
	case "dose_response":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-calc")
		return map[string]any{
			"kind":   "calculator",
			"id":     id,
			"schema": 1,
			"title":  "剂量响应 / IC50 曲线",
			"mode":   "dose_response",
			"inputs": map[string]any{
				"curve_mode": "dose_response",
				"x_label":    "浓度",
				"y_label":    "响应",
				"arms":       []any{},
			},
		}
	case "ratio_dilution":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-calc")
		plateRef := latestPlateIDInDoc(doc)
		inputs := map[string]any{
			"ratio_denom":          10,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
			"target_scope":         "all_occupied_wells",
			"stock_label":          "工作母液",
			"diluent_label":        "完全培养基",
		}
		out := map[string]any{
			"kind":   "calculator",
			"id":     id,
			"schema": 1,
			"title":  "工作液比例配制",
			"mode":   "ratio_dilution",
			"inputs": inputs,
		}
		if plateRef != "" {
			inputs["source_mode"] = "bound"
			out["plate_ref"] = plateRef
		} else {
			inputs["source_mode"] = "manual"
			inputs["target_well_count"] = 12
		}
		return out
	case "seeding":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-calc")
		plateRef := latestPlateIDInDoc(doc)
		inputs := map[string]any{
			"target_cells_per_well": 5000,
			"volume_per_well_ul":    100,
			"overage_pct":           10,
			"dilution_factor":       1,
			"target_scope":          "cell_seeded_wells",
		}
		out := map[string]any{
			"kind":   "calculator",
			"id":     id,
			"schema": 1,
			"title":  "细胞计数与接种",
			"mode":   "seeding",
			"inputs": inputs,
		}
		if plateRef != "" {
			inputs["source_mode"] = "bound"
			out["plate_ref"] = plateRef
		} else {
			inputs["source_mode"] = "manual"
			inputs["target_well_count"] = 12
		}
		return out
	default:
		blk := asterdoc.DefaultCalculatorPreset(doc, prefix, preset)
		blk["id"] = asterdoc.EnsureUniqueBlockID(doc, prefix+"-calc")
		return blk
	}
}

func defaultWave3Preset(doc *asterdoc.Document, stepID, preset string) map[string]any {
	prefix := firstNonEmptyStr(strings.TrimSpace(stepID), "w3")
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "allocation_matrix":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-alloc")
		return asterdoc.SerializeAllocationMatrix(id, "样本–检测分配矩阵", asterdoc.AllocationMatrixModel{
			Title: "样本–检测分配矩阵",
			Assays: []asterdoc.AllocationAssayTarget{
				{Key: "assay_col1", Label: "COL1", ControlEnabled: true, ControlLabel: "Ctrl-COL1 (No-1°)"},
				{Key: "assay_ocn", Label: "OCN", ControlEnabled: true, ControlLabel: "Ctrl-OCN (No-1°)"},
			},
			Samples: []asterdoc.AllocationSampleRow{
				{SampleID: "S01", Group: "Control", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
				{SampleID: "S02", Group: "Control", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
				{SampleID: "S03", Group: "Model", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
			},
		})
	case "slide_rack":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-rack")
		alloc := asterdoc.AllocationMatrixModel{
			Title: "样本–检测分配矩阵",
			Assays: []asterdoc.AllocationAssayTarget{
				{Key: "assay_col1", Label: "COL1", ControlEnabled: true, ControlLabel: "Ctrl-COL1 (No-1°)"},
				{Key: "assay_ocn", Label: "OCN", ControlEnabled: true, ControlLabel: "Ctrl-OCN (No-1°)"},
			},
			Samples: []asterdoc.AllocationSampleRow{
				{SampleID: "S01", Group: "Control", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
				{SampleID: "S02", Group: "Model", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
			},
		}
		rack := asterdoc.GenerateSlideRackFromAllocation(alloc, 1, "independent")
		rack.DefaultVolumePerRegionUL = 100
		p := asterdoc.BuildPlateFromSlideRack(id, "玻片与染色架布局", rack)
		if m := plateStructToMap(p); m != nil {
			return m
		}
		return CleanStarterBlock(doc, stepID, "plate", 12, 0)
	case "proportional_timeline":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-timeline")
		return asterdoc.SerializeProportionalTimelineToTimer(id, "染色与孵育时间分布", asterdoc.ProportionalTimelineModel{
			Title:           "染色与孵育时间分布",
			BaseStartRFC333: time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local).Format(time.RFC3339),
			Intervals: []asterdoc.TimelineInterval{
				{ID: "iv-1", Label: "脱蜡复水与抗原修复", Lane: "主流程", ActionKind: "hands_on", OffsetMin: 0, DurationMin: 30, WindowMinMin: 20, WindowMaxMin: 40},
				{ID: "iv-2", Label: "血清封闭", Lane: "主流程", ActionKind: "wait", OffsetMin: 30, DurationMin: 60, WindowMinMin: 45, WindowMaxMin: 75},
				{ID: "iv-3", Label: "一抗 4℃ 过夜孵育", Lane: "主流程", ActionKind: "wait", OffsetMin: 90, DurationMin: 720, WindowMinMin: 600, WindowMaxMin: 840},
				{ID: "iv-4", Label: "二抗避光孵育与封片", Lane: "主流程", ActionKind: "wait", OffsetMin: 810, DurationMin: 60, WindowMinMin: 50, WindowMaxMin: 75},
			},
		})
	case "image_compare":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-imgcmp")
		return asterdoc.SerializeImageCompareToAttachment(id, "多条件显微图像对照", asterdoc.ImageCompareModel{
			Title:             "多条件显微图像对照",
			RowDimension:      "condition",
			ColDimension:      "channel",
			Conditions:        []string{"Control", "Model", "No-1° Ctrl"},
			Channels:          []string{"DAPI", "COL1", "OCN"},
			DefaultScaleBarUm: 50,
			Slots: []asterdoc.ImagePanelSlot{
				{SlotID: "slot-1", Condition: "Control", Channel: "DAPI", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-2", Condition: "Control", Channel: "COL1", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-3", Condition: "Control", Channel: "OCN", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-4", Condition: "Model", Channel: "DAPI", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-5", Condition: "Model", Channel: "COL1", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-6", Condition: "Model", Channel: "OCN", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
			},
		})
	}
	return CleanStarterBlock(doc, stepID, "prose", 12, 0)
}

func defaultWave4Preset(doc *asterdoc.Document, stepID, preset string) map[string]any {
	prefix := firstNonEmptyStr(strings.TrimSpace(stepID), "w4")
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "gel_lanes":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-gel")
		gel := asterdoc.DefaultGelLanesModel("sds_page")
		p := asterdoc.BuildPlateFromGelLanes(id, "SDS-PAGE 凝胶泳道规划", gel)
		if m := plateStructToMap(p); m != nil {
			return m
		}
		return CleanStarterBlock(doc, stepID, "plate", 12, 0)
	case "wb_membrane_cut":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-wb")
		var wb asterdoc.WBMembraneModel
		linked := false
		for _, m := range flattenDocModules(doc) {
			if m.Kind == "plate" && m.Plate != nil && asterdoc.IsGelLanesPlate(m.Plate) {
				if gel, ok := asterdoc.ParseGelLanesFromPlate(m.Plate); ok {
					wb = asterdoc.NewWBMembraneFromGel(m.ID, gel)
					linked = true
					break
				}
			}
		}
		if !linked {
			wb = asterdoc.DefaultWBMembraneModel()
		}
		return asterdoc.SerializeWBMembraneToAttachment(id, "Western Blot 裁膜与条带校准", wb)
	case "thermocycler":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-thermocycler")
		tc := asterdoc.DefaultThermocyclerModel("rt_qpcr_sybr")
		tc.ID = id
		return asterdoc.SerializeThermocyclerToTimer(id, "SYBR Green qPCR 热循环程序", tc)
	case "group_mastermix":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-mastermix")
		mm := asterdoc.DefaultMasterMixBlockModel()
		return asterdoc.SerializeMasterMixToCalculator(id, "qPCR Master Mix 配制清单", mm)
	}
	return CleanStarterBlock(doc, stepID, "prose", 12, 0)
}

func defaultWave5Preset(doc *asterdoc.Document, stepID, preset string) map[string]any {
	prefix := firstNonEmptyStr(strings.TrimSpace(stepID), "w5")
	findFirstModuleID := func(match func(asterdoc.Module) bool) string {
		for _, m := range flattenDocModules(doc) {
			if match(m) && m.ID != "" {
				return m.ID
			}
		}
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "factorial_matrix":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-factorial")
		m := asterdoc.BlankFactorialMatrixModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "workflow_dag":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-dag")
		aliqID := findFirstModuleID(func(mod asterdoc.Module) bool {
			return mod.Kind == "data_table" && asterdoc.IsAliquotTransferModule(mod.Data)
		})
		m := asterdoc.BlankWorkflowDAGModel(aliqID)
		m.ID = id
		return m.ToBlockMap(id)
	case "aliquot_transfer":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-aliquot")
		facID := findFirstModuleID(func(mod asterdoc.Module) bool {
			return mod.Kind == "data_table" && asterdoc.IsFactorialMatrixModule(mod.Data)
		})
		m := asterdoc.BlankAliquotTransferModel(facID)
		m.ID = id
		return m.ToBlockMap(id)
	case "qc_gate":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-qcgate")
		cmpID := findFirstModuleID(func(mod asterdoc.Module) bool {
			return mod.Kind == "data_table" && asterdoc.IsGroupCompareModule(mod.Data)
		})
		deps := map[string][]string{}
		if cmpID != "" {
			deps["qc-rna-purity"] = []string{cmpID}
		}
		m := asterdoc.BlankQCGateModel(deps)
		m.ID = id
		return m.ToBlockMap(id)
	case "schedule_calendar":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-schedule")
		m := asterdoc.BlankScheduleCalendarModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "group_compare":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-compare")
		facID := findFirstModuleID(func(mod asterdoc.Module) bool {
			return mod.Kind == "data_table" && asterdoc.IsFactorialMatrixModule(mod.Data)
		})
		m := asterdoc.BlankGroupCompareModel(facID)
		m.ID = id
		return m.ToBlockMap(id)
	}
	return CleanStarterBlock(doc, stepID, "prose", 12, 0)
}

func defaultWave6Preset(doc *asterdoc.Document, stepID, preset string) map[string]any {
	prefix := firstNonEmptyStr(strings.TrimSpace(stepID), "w6")
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "cryo_box":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-cryo")
		p := asterdoc.BuildPlateFromCryoBox(id, asterdoc.BlankCryoBoxModel())
		if m := plateStructToMap(p); m != nil {
			return m
		}
		return CleanStarterBlock(doc, stepID, "plate", 12, 0)
	case "culture_dish":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-dish")
		p := asterdoc.BuildPlateFromCultureDish(id, asterdoc.BlankCultureDishModel())
		if m := plateStructToMap(p); m != nil {
			return m
		}
		return CleanStarterBlock(doc, stepID, "plate", 12, 0)
	case "animal_cage":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-cage")
		p := asterdoc.BuildPlateFromAnimalCage(id, asterdoc.BlankAnimalCageModel())
		if m := plateStructToMap(p); m != nil {
			return m
		}
		return CleanStarterBlock(doc, stepID, "plate", 12, 0)
	case "randomization_blinding":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-rnd")
		m := asterdoc.BlankRandomizationModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "centrifuge_calc":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-cent")
		m := asterdoc.BlankCentrifugeModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "molarity_calc":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-mol")
		m := asterdoc.BlankMolarityModel()
		m.ID = id
		m.Title = "摩尔与质量体积配液计算"
		m.SoluteName = "目标溶质"
		m.MWGPerMol = 100
		return m.ToBlockMap(id)
	case "reagent_budget":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-budget")
		m := asterdoc.BlankReagentBudgetModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "multilayer_stack":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-stack")
		m := asterdoc.BlankMultilayerStackModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "quantitative_canvas":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-quant")
		m := asterdoc.BlankQuantCanvasModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "conceptual_schematic":
		id := asterdoc.EnsureUniqueBlockID(doc, prefix+"-schematic")
		m := asterdoc.BlankSchematicFigureModel()
		m.ID = id
		return m.ToBlockMap(id)
	}
	return CleanStarterBlock(doc, stepID, "prose", 12, 0)
}
