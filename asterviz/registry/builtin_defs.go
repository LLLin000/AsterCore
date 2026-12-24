package registry

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/asterviz/ir"
)

func populateBuiltins(r *Registry) error {
	// 1. L1 Basic UI Primitives (18)
	for _, def := range l1PrimitiveDefs() {
		if err := r.RegisterBuiltin(def); err != nil {
			return err
		}
	}

	// 2. L2 Composable Scientific Primitives (11)
	for _, def := range l2ScientificPrimitiveDefs() {
		if err := r.RegisterBuiltin(def); err != nil {
			return err
		}
	}

	// 3. All 21 asterdoc.BuiltinRegistry() kinds (mapped by descriptor)
	for _, desc := range asterdoc.BuiltinRegistry().Descriptors() {
		def := componentDefFromAsterdocDescriptor(desc)
		if err := r.RegisterBuiltin(def); err != nil {
			return err
		}
	}

	// 4. Wave 1-2 existing kinds not already registered by asterdoc
	for _, def := range wave12ExtraDefs() {
		if _, exists := r.Get(def.ID); exists {
			continue
		}
		if err := r.RegisterBuiltin(def); err != nil {
			return err
		}
	}

	// 5. All 24 Wave 3-6 capability registrations (allocation_matrix + 23 new kinds)
	//    with canonical short IDs matching vizui/component_browser.go + dot-ID aliases.
	for _, w := range wave36Defs() {
		if err := r.RegisterBuiltin(w.def); err != nil {
			return err
		}
		if w.alias != "" {
			if err := r.RegisterAlias(w.alias, w.def.ID); err != nil {
				return err
			}
		}
	}

	// 6. Legacy InteractiveScene node-kind aliases so lifted scenes resolve cleanly
	//    against L1/L2 primitives without losing validation strictness.
	for alias, target := range map[string]string{
		"vessel":     "container",
		"tube":       "container",
		"flask":      "container",
		"beaker":     "container",
		"bottle":     "container",
		"reagent":    "container",
		"process":    "card",
		"instrument": "card",
		"readout":    "metric",
	} {
		if _, exists := r.Get(alias); !exists {
			if err := r.RegisterAlias(alias, target); err != nil {
				return err
			}
		}
	}
	return nil
}

func l1PrimitiveDefs() []*ir.ComponentDef {
	containerSlots := []ir.SlotSpec{
		{Name: "children", Label: "Children", AllowedTiers: []ir.Tier{ir.TierL1, ir.TierL2, ir.TierL3}},
	}
	defs := []*ir.ComponentDef{
		{ID: "text", Title: "Text", Category: "primitive", PropsSchema: []ir.PropSpec{{Name: "text", Type: ir.PropString, Required: true, Mutability: ir.MutabilityParamEditable}, {Name: "variant", Type: ir.PropEnum, Enum: []string{"body", "caption", "heading", "mono"}, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "row", Title: "Row", Category: "layout", Slots: containerSlots, PropsSchema: []ir.PropSpec{{Name: "gap", Type: ir.PropNumber, Mutability: ir.MutabilityPresentationEditable}, {Name: "align", Type: ir.PropEnum, Enum: []string{"start", "center", "end", "stretch"}, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "column", Title: "Column", Category: "layout", Slots: containerSlots, PropsSchema: []ir.PropSpec{{Name: "gap", Type: ir.PropNumber, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "grid", Title: "Grid", Category: "layout", Slots: containerSlots, PropsSchema: []ir.PropSpec{{Name: "columns", Type: ir.PropNumber, Mutability: ir.MutabilityPresentationEditable}, {Name: "gap", Type: ir.PropNumber, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "input", Title: "Input", Category: "control", PropsSchema: []ir.PropSpec{{Name: "label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "value", Type: ir.PropString, Mutability: ir.MutabilityParamEditable}, {Name: "unit", Type: ir.PropString, Mutability: ir.MutabilityScientificLocked}}, Bindings: []ir.BindingSpec{{Name: "value", Direction: ir.BindingInOut, Scope: ir.ScopeState, Type: "string"}}},
		{ID: "slider", Title: "Slider", Category: "control", PropsSchema: []ir.PropSpec{{Name: "label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "value", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable}, {Name: "min", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable}, {Name: "max", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable}, {Name: "step", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable}}, Bindings: []ir.BindingSpec{{Name: "value", Direction: ir.BindingInOut, Scope: ir.ScopeState, Type: "number"}}},
		{ID: "button", Title: "Button", Category: "control", PropsSchema: []ir.PropSpec{{Name: "label", Type: ir.PropString, Required: true, Mutability: ir.MutabilityPresentationEditable}, {Name: "action", Type: ir.PropString, Mutability: ir.MutabilityParamEditable}, {Name: "variant", Type: ir.PropEnum, Enum: []string{"primary", "secondary", "ghost", "danger"}, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "select", Title: "Select", Category: "control", PropsSchema: []ir.PropSpec{{Name: "label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "options", Type: ir.PropStringList, Mutability: ir.MutabilityParamEditable}, {Name: "value", Type: ir.PropString, Mutability: ir.MutabilityParamEditable}}, Bindings: []ir.BindingSpec{{Name: "value", Direction: ir.BindingInOut, Scope: ir.ScopeState, Type: "string"}}},
		{ID: "table", Title: "Table", Category: "display", PropsSchema: []ir.PropSpec{{Name: "columns", Type: ir.PropStringList, Mutability: ir.MutabilityParamEditable}, {Name: "rows", Type: ir.PropJSON, Mutability: ir.MutabilityParamEditable}}, Bindings: []ir.BindingSpec{{Name: "rows", Direction: ir.BindingIn, Scope: ir.ScopeData, Type: "json"}}},
		{ID: "svg", Title: "SVG", Category: "visual", PropsSchema: []ir.PropSpec{{Name: "src", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "alt", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}}, Constraints: []ir.ScientificConstraint{{ID: "visual-only-svg", Field: "src", Rule: "no_structured_scientific_data", Description: "SVG is decorative/schematic only; never store structured scientific data.", Severity: ir.SeverityBlocking}}},
		{ID: "chart", Title: "Chart", Category: "visual", PropsSchema: []ir.PropSpec{{Name: "title", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "x_label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "y_label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}}, Bindings: []ir.BindingSpec{{Name: "series", Direction: ir.BindingIn, Scope: ir.ScopeData, Type: "json"}}},
		{ID: "badge", Title: "Badge", Category: "display", PropsSchema: []ir.PropSpec{{Name: "text", Type: ir.PropString, Required: true, Mutability: ir.MutabilityParamEditable}, {Name: "tone", Type: ir.PropEnum, Enum: []string{"neutral", "accent", "ok", "warn", "error"}, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "divider", Title: "Divider", Category: "layout"},
		{ID: "metric", Title: "Metric", Category: "display", PropsSchema: []ir.PropSpec{{Name: "label", Type: ir.PropString, Required: true, Mutability: ir.MutabilityPresentationEditable}, {Name: "value", Type: ir.PropString, Mutability: ir.MutabilityParamEditable}, {Name: "unit", Type: ir.PropString, Mutability: ir.MutabilityScientificLocked}}, Bindings: []ir.BindingSpec{{Name: "value", Direction: ir.BindingIn, Scope: ir.ScopeDerived, Type: "quantity"}}},
		{ID: "callout", Title: "Callout", Category: "display", Slots: containerSlots, PropsSchema: []ir.PropSpec{{Name: "title", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "tone", Type: ir.PropEnum, Enum: []string{"info", "warn", "error", "ok"}, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "card", Title: "Card", Category: "layout", Slots: containerSlots, PropsSchema: []ir.PropSpec{{Name: "title", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "subtitle", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "tabs", Title: "Tabs", Category: "layout", Slots: []ir.SlotSpec{{Name: "panels", Label: "Tab Panels", AllowedTiers: []ir.Tier{ir.TierL1, ir.TierL2, ir.TierL3}}}, PropsSchema: []ir.PropSpec{{Name: "active_tab", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "labels", Type: ir.PropStringList, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "progress", Title: "Progress", Category: "display", PropsSchema: []ir.PropSpec{{Name: "value", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable}, {Name: "max", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable}, {Name: "label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}}},
	}
	for _, d := range defs {
		d.Version = 1
		d.Origin = ir.OriginBuiltin
		d.Tier = ir.TierL1
	}
	return defs
}

func l2ScientificPrimitiveDefs() []*ir.ComponentDef {
	layerSlots := []ir.SlotSpec{
		{Name: "content", Label: "Content", AllowedTiers: []ir.Tier{ir.TierL1, ir.TierL2}},
	}
	defs := []*ir.ComponentDef{
		{ID: "container", Title: "Vessel / Container", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "capacity", Type: ir.PropQuantity, Mutability: ir.MutabilityScientificLocked}, {Name: "fill_fraction", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable}}, LockedFields: []string{"capacity"}},
		{ID: "transfer", Title: "Liquid / Sample Transfer", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "from", Type: ir.PropString, Mutability: ir.MutabilityScientificLocked}, {Name: "to", Type: ir.PropString, Mutability: ir.MutabilityScientificLocked}, {Name: "volume", Type: ir.PropQuantity, Mutability: ir.MutabilityParamEditable}}, LockedFields: []string{"from", "to"}},
		{ID: "matrix", Title: "Allocation / Grid Matrix", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "rows", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable}, {Name: "cols", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable}, {Name: "cells", Type: ir.PropJSON, Mutability: ir.MutabilityParamEditable}}, Bindings: []ir.BindingSpec{{Name: "cells", Direction: ir.BindingIn, Scope: ir.ScopeData, Type: "json"}}},
		{ID: "layer", Title: "Visual Layer", Category: "scientific_primitive", Slots: layerSlots, PropsSchema: []ir.PropSpec{{Name: "name", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "visible", Type: ir.PropBool, Mutability: ir.MutabilityPresentationEditable}, {Name: "opacity", Type: ir.PropNumber, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "stat_plot", Title: "Statistical Plot", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "model", Type: ir.PropString, Mutability: ir.MutabilityParamEditable}, {Name: "show_error_bars", Type: ir.PropBool, Mutability: ir.MutabilityPresentationEditable}}, Bindings: []ir.BindingSpec{{Name: "dataset", Direction: ir.BindingIn, Scope: ir.ScopeData, Type: "json"}}},
		{ID: "spatial_annotation", Title: "Spatial Annotation", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "target_id", Type: ir.PropString, Mutability: ir.MutabilityParamEditable}, {Name: "text", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "x", Type: ir.PropNumber, Mutability: ir.MutabilityPresentationEditable}, {Name: "y", Type: ir.PropNumber, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "scale_bar", Title: "Calibrated Scale Bar", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "length", Type: ir.PropQuantity, Required: true, Mutability: ir.MutabilityScientificLocked}, {Name: "px_per_unit", Type: ir.PropNumber, Required: true, Mutability: ir.MutabilityScientificLocked}}, LockedFields: []string{"length", "px_per_unit"}},
		{ID: "axis", Title: "Coordinate Axis", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}, {Name: "unit", Type: ir.PropString, Mutability: ir.MutabilityScientificLocked}, {Name: "scale", Type: ir.PropEnum, Enum: []string{"linear", "log10"}, Mutability: ir.MutabilityParamEditable}}, LockedFields: []string{"unit"}},
		{ID: "legend", Title: "Legend", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "items", Type: ir.PropJSON, Mutability: ir.MutabilityPresentationEditable}, {Name: "position", Type: ir.PropEnum, Enum: []string{"top", "bottom", "left", "right"}, Mutability: ir.MutabilityPresentationEditable}}},
		{ID: "curve", Title: "Fitted / Calibration Curve", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "equation", Type: ir.PropString, Mutability: ir.MutabilityScientificLocked}, {Name: "r_squared", Type: ir.PropNumber, Mutability: ir.MutabilityScientificLocked}}, Bindings: []ir.BindingSpec{{Name: "points", Direction: ir.BindingIn, Scope: ir.ScopeData, Type: "json"}}, LockedFields: []string{"equation", "r_squared"}},
		{ID: "group_band", Title: "Group Band", Category: "scientific_primitive", PropsSchema: []ir.PropSpec{{Name: "group_id", Type: ir.PropString, Mutability: ir.MutabilityScientificLocked}, {Name: "label", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable}}, LockedFields: []string{"group_id"}},
	}
	for _, d := range defs {
		d.Version = 1
		d.Origin = ir.OriginBuiltin
		d.Tier = ir.TierL2
	}
	return defs
}

func asterdocKindTier(kind string) ir.Tier {
	switch kind {
	case "prose":
		return ir.TierL1
	case "checklist", "attachment", "figure", "reference", "timer":
		return ir.TierL2
	default:
		return ir.TierL3
	}
}

func mapAsterdocPortType(portType string) string {
	switch strings.ToLower(strings.TrimSpace(portType)) {
	case "bool":
		return ir.PropBool
	case "decimal", "int":
		return ir.PropNumber
	case "enum":
		return ir.PropEnum
	case "quantity":
		return ir.PropQuantity
	case "string[]":
		return ir.PropStringList
	case "list", "object", "object-list", "well-map":
		return ir.PropJSON
	default:
		return ir.PropString
	}
}

func isScientificLockedPort(kind, name string) bool {
	if asterdocKindTier(kind) != ir.TierL3 {
		return false
	}
	low := strings.ToLower(strings.TrimSpace(name))
	switch low {
	case "unit", "units", "biological_unit", "independent_n", "control", "controls", "reference", "seal", "origin", "format":
		return true
	default:
		return false
	}
}

func chinesePortLabel(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "id":
		return "标识"
	case "title":
		return "标题"
	case "name":
		return "名称"
	case "label":
		return "显示名称"
	case "kind":
		return "类型"
	case "mode":
		return "模式"
	case "format":
		return "容器规格"
	case "topology":
		return "拓扑布局"
	case "rows":
		return "数据行"
	case "columns":
		return "列定义"
	case "groups":
		return "分组"
	case "samples":
		return "样本"
	case "replicates":
		return "复孔映射"
	case "roles":
		return "孔位角色"
	case "factors":
		return "正交维度"
	case "excluded_wells":
		return "排除孔"
	case "pinned_wells":
		return "锁定孔"
	case "unit", "units":
		return "单位"
	case "result_unit":
		return "结果单位"
	case "formula":
		return "计算公式"
	case "inputs":
		return "输入参数"
	case "outputs":
		return "输出结果"
	case "items":
		return "条目列表"
	case "blocks":
		return "子块列表"
	case "duration":
		return "时长"
	case "target":
		return "目标"
	case "plate_ref":
		return "关联孔板"
	case "group_ref":
		return "关联分组"
	case "source":
		return "来源"
	case "origin":
		return "数据来源"
	case "reference":
		return "参考"
	case "control", "controls":
		return "对照"
	case "biological_unit":
		return "独立生物学单位"
	case "independent_n":
		return "独立样本量 n"
	case "schema_id":
		return "表结构类型"
	case "layout":
		return "展示视图"
	case "curve_config":
		return "曲线配置"
	case "content", "text", "body":
		return "正文内容"
	case "caption":
		return "图注"
	case "src", "path", "url":
		return "文件路径"
	case "solute_name":
		return "溶质名称"
	case "mw", "molecular_weight":
		return "分子量 (g/mol)"
	case "conc_mm":
		return "目标浓度 (mM)"
	case "vol_ml":
		return "配制体积 (mL)"
	case "mass_mg":
		return "称量质量 (mg)"
	case "percent_wv":
		return "质量体积比 (% w/v)"
	case "conv_mode":
		return "换算模式"
	case "note", "notes":
		return "备注"
	default:
		return name
	}
}

func componentDefFromAsterdocDescriptor(desc asterdoc.Descriptor) *ir.ComponentDef {
	tier := asterdocKindTier(desc.Kind)
	ver := desc.Schema
	if ver <= 0 {
		ver = 1
	}
	def := &ir.ComponentDef{
		ID:          desc.Kind,
		Version:     ver,
		Origin:      ir.OriginBuiltin,
		Tier:        tier,
		Category:    desc.Category,
		Title:       desc.Title,
		Description: desc.Description,
		Tags:        []string{fmt.Sprintf("asterdoc:%s@%d", desc.Kind, ver)},
	}
	lockedSet := map[string]bool{}
	for _, in := range desc.Inputs {
		mut := ir.MutabilityParamEditable
		locked := isScientificLockedPort(desc.Kind, in.Name)
		if locked {
			mut = ir.MutabilityScientificLocked
			lockedSet[in.Name] = true
		}
		def.PropsSchema = append(def.PropsSchema, ir.PropSpec{
			Name:        in.Name,
			Label:       chinesePortLabel(in.Name),
			Type:        mapAsterdocPortType(in.Type),
			Enum:        append([]string(nil), in.Values...),
			Required:    in.Required,
			Mutability:  mut,
			Description: in.Description,
		})
		if locked {
			def.Bindings = append(def.Bindings, ir.BindingSpec{
				Name:             in.Name,
				Direction:        ir.BindingIn,
				Scope:            ir.ScopeDoc,
				Type:             mapAsterdocPortType(in.Type),
				Required:         in.Required,
				ScientificLocked: true,
			})
		}
	}
	for _, out := range desc.Outputs {
		def.Bindings = append(def.Bindings, ir.BindingSpec{
			Name:             out.Name,
			Direction:        ir.BindingOut,
			Scope:            ir.ScopeDoc,
			Type:             mapAsterdocPortType(out.Type),
			ScientificLocked: tier == ir.TierL3,
		})
	}
	for i, rule := range desc.Rules {
		def.Constraints = append(def.Constraints, ir.ScientificConstraint{
			ID:       fmt.Sprintf("%s-rule-%d", desc.Kind, i+1),
			Rule:     rule,
			Severity: ir.SeverityBlocking,
		})
	}
	if desc.Kind == "figure" {
		def.Constraints = append(def.Constraints, ir.ScientificConstraint{
			ID:          "figure-supplementary-only",
			Field:       "data",
			Rule:        "no_structured_scientific_data",
			Description: "figure@1 is supplementary visual expression only; never store structured groups, params, or readouts.",
			Severity:    ir.SeverityBlocking,
		})
	}
	if desc.Kind == "step" || desc.Kind == "workflow" || desc.Kind == "subflow" {
		def.Slots = append(def.Slots, ir.SlotSpec{
			Name:         "blocks",
			Label:        "Blocks",
			AllowedTiers: []ir.Tier{ir.TierL1, ir.TierL2, ir.TierL3},
		})
	}
	if desc.Kind == "plate" || desc.Kind == "group_table" || desc.Kind == "calculator" || desc.Kind == "data_table" {
		def.Slots = append(def.Slots, ir.SlotSpec{
			Name:         "annotations",
			Label:        "Annotations",
			AllowedTiers: []ir.Tier{ir.TierL1, ir.TierL2},
			MaxChildren:  8,
		})
	}
	for name := range lockedSet {
		def.LockedFields = append(def.LockedFields, name)
	}
	return def
}

func wave12ExtraDefs() []*ir.ComponentDef {
	return []*ir.ComponentDef{
		{
			ID: "seeding", Version: 1, Origin: ir.OriginBuiltin, Tier: ir.TierL3,
			Category: "calculator", Title: "细胞计数与接种", Subtitle: "血球计数板实测与双区接种换算",
			Tags: []string{"wave1", "sc:SC-11"}, LockedFields: []string{"unit", "cell_count"},
			Constraints: []ir.ScientificConstraint{{ID: "seeding-volume-guard", Field: "volume", Rule: "volume > 0", Severity: ir.SeverityBlocking}},
		},
		{
			ID: "ratio_dilution", Version: 1, Origin: ir.OriginBuiltin, Tier: ir.TierL3,
			Category: "calculator", Title: "比例工作液配制", Subtitle: "1:N 比例条与工作液总量计算",
			Tags: []string{"wave1", "sc:SC-14"}, LockedFields: []string{"ratio", "unit"},
		},
		{
			ID: "step_heading", Version: 1, Origin: ir.OriginBuiltin, Tier: ir.TierL3,
			Category: "workflow", Title: "实验步骤节", Subtitle: "在笔记流中新建带编号实验步骤",
			Tags: []string{"wave1"}, Slots: []ir.SlotSpec{{Name: "blocks", Label: "Blocks", AllowedTiers: []ir.Tier{ir.TierL1, ir.TierL2, ir.TierL3}}},
		},
		{
			ID: "plate_heatmap", Version: 1, Origin: ir.OriginBuiltin, Tier: ir.TierL3,
			Category: "projection", Title: "四状态孔板热图", Subtitle: "读数热度 · 分组排布 · 缺失/溢出/排除",
			Tags: []string{"wave2", "sc:SC-25"}, LockedFields: []string{"format", "metric", "unit"},
		},
		{
			ID: "serial_dilution", Version: 1, Origin: ir.OriginBuiltin, Tier: ir.TierL3,
			Category: "calculator", Title: "系列稀释梯度", Subtitle: "移液梯度条 · 微体积警报",
			Tags: []string{"wave2", "sc:SC-13"}, LockedFields: []string{"top_conc", "dilution_factor", "conc_unit"},
		},
		{
			ID: "standard_curve", Version: 1, Origin: ir.OriginBuiltin, Tier: ir.TierL3,
			Category: "projection", Title: "标准曲线", Subtitle: "拟合模型 · 定量范围 · 未知反算",
			Tags: []string{"wave2", "sc:SC-24"}, LockedFields: []string{"points", "model", "lloq", "uloq"},
		},
		{
			ID: "dose_response", Version: 1, Origin: ir.OriginBuiltin, Tier: ir.TierL3,
			Category: "projection", Title: "剂量反应 / 动力学", Subtitle: "多臂误差棒 · IC50 汇总与收敛守卫",
			Tags: []string{"wave2", "sc:SC-26"}, LockedFields: []string{"arms", "biological_unit"},
		},
	}
}

type waveEntry struct {
	alias string
	def   *ir.ComponentDef
}

// wave36Defs enumerates all 24 Wave 3-6 capability registrations using the exact short canonical
// IDs from vizui/component_browser.go and registering their dot-ID capability aliases from
// asterviz/capabilities_wave{3,4,5,6}.go.
func wave36Defs() []waveEntry {
	makeEntry := func(id, alias, sc, schemaRef, category, title, desc string, locked []string, constraints []ir.ScientificConstraint) waveEntry {
		return waveEntry{
			alias: alias,
			def: &ir.ComponentDef{
				ID:           id,
				Version:      1,
				Origin:       ir.OriginBuiltin,
				Tier:         ir.TierL3,
				Category:     category,
				Title:        title,
				Description:  desc,
				LockedFields: locked,
				Constraints:  constraints,
				Tags:         []string{"sc:" + sc, "schema_ref:" + schemaRef, "cap:" + alias},
				Slots: []ir.SlotSpec{
					{Name: "annotations", Label: "Annotations", AllowedTiers: []ir.Tier{ir.TierL1, ir.TierL2}, MaxChildren: 8},
				},
			},
		}
	}

	return []waveEntry{
		// Wave 3 (4)
		makeEntry("allocation_matrix", "sample.assay_mapping", "SC-09", "data_table@1/allocation_matrix", "design", "样本–检测矩阵",
			"Allocate independent samples to assay targets while isolating independent negative controls.",
			[]string{"samples", "negative_controls"},
			[]ir.ScientificConstraint{{ID: "sc09-control-isolation", Field: "negative_controls", Rule: "isolate_negative_controls", Severity: ir.SeverityBlocking}}),
		makeEntry("slide_rack", "labware.slide_rack", "SC-04", "plate@1/rack_1d", "labware", "玻片与染色架",
			"Organize slides, tissue sections, staining regions, antibody panels, rack slots, and No-primary controls.",
			[]string{"rack_slots", "no_primary_control"}, nil),
		makeEntry("proportional_timeline", "schedule.proportional_timeline", "SC-21", "timer@1/proportional_timeline", "schedule", "比例时间线",
			"Render duration-proportional multi-lane protocol timelines with hands-on/wait split and Plan-vs-Actual overtime tracking.",
			[]string{"planned_duration"}, nil),
		makeEntry("image_compare", "imaging.multi_condition_compare", "SC-32", "attachment@1/image_compare", "imaging", "多条件图像对照",
			"Compare multi-condition microscopy images with calibrated physical scale bars and non-destructive ROIs.",
			[]string{"scale_bar", "exposure"}, nil),

		// Wave 4 (4)
		makeEntry("gel_lanes", "labware.gel_lanes", "SC-05", "plate@1/gel_lanes", "labware", "电泳凝胶泳道",
			"Plan electrophoresis gel lanes with non-linear log10 marker ladder calibration and well-volume overflow blocking.",
			[]string{"ladder_calibration", "max_well_volume_ul"},
			[]ir.ScientificConstraint{{ID: "sc05-no-overflow", Field: "lane_volume_ul", Rule: "lane_volume_ul <= max_well_volume_ul", Severity: ir.SeverityBlocking}}),
		makeEntry("wb_membrane_cut", "imaging.wb_membrane_cut", "SC-30", "attachment@1/wb_membrane_cut", "imaging", "WB 裁膜与条带",
			"Plan Western Blot membrane cutting on a strict log-kDa axis with band-cut collision blocking and host-species checks.",
			[]string{"kda_axis", "antibody_host"},
			[]ir.ScientificConstraint{{ID: "sc30-band-margin", Field: "cut_kda", Rule: "min_margin_kda >= 5", Severity: ir.SeverityBlocking}}),
		makeEntry("thermocycler", "schedule.thermocycler", "SC-23", "timer@1/thermocycler", "schedule", "PCR / qPCR 热循环",
			"Edit PCR / SYBR qPCR / Touchdown thermal cycler profiles with ramp-included runtime calculation and heated-lid guards.",
			[]string{"heated_lid_c", "cycles"}, nil),
		makeEntry("group_mastermix", "reagent.group_mastermix", "SC-12", "calculator@1/group_mastermix", "reagent", "Master Mix 配液",
			"Compute ordered multi-reagent Master Mix recipes preserving pipetting StepOrder and blocking volume overflow.",
			[]string{"step_order", "total_volume_ul"}, nil),

		// Wave 5 (6)
		makeEntry("factorial_matrix", "design.factorial_matrix", "SC-08", "data_table@1/factorial_matrix", "design", "多因素实验设计矩阵",
			"Build multi-factor condition combination matrices with Cartesian expansion and biological n tracking.",
			[]string{"factors", "biological_n"}, nil),
		makeEntry("workflow_dag", "workflow.dag_subflow", "SC-18", "subflow@1/workflow_dag", "workflow", "多分支流程拓扑 (DAG)",
			"Model fork-join multi-branch experiment DAGs with Kahn topological ordering and hard-blocking cycle detection.",
			[]string{"edges"},
			[]ir.ScientificConstraint{{ID: "sc18-acyclic", Field: "edges", Rule: "must_be_dag", Severity: ir.SeverityBlocking}}),
		makeEntry("aliquot_transfer", "labware.aliquot_transfer", "SC-19", "data_table@1/aliquot_transfer", "labware", "1→N 样本分装映射",
			"Plan 1->N sample split and aliquot transfers preserving dead volume and cumulative volume conservation.",
			[]string{"source_volume_ul", "dead_volume_ul"},
			[]ir.ScientificConstraint{{ID: "sc19-volume-conservation", Field: "transfers", Rule: "sum_transfers <= source_volume_ul - dead_volume_ul", Severity: ir.SeverityBlocking}}),
		makeEntry("qc_gate", "qc.troubleshooting_gate", "SC-20", "checklist@1/qc_gate", "qc", "质控决策树 (QC 门控)",
			"Define conditional If/Else troubleshooting QC gates with explicit DependentOperationIDs targeting and abort propagation.",
			[]string{"threshold", "dependent_operation_ids"}, nil),
		makeEntry("schedule_calendar", "schedule.multiday_calendar", "SC-22", "timer@1/schedule_calendar", "schedule", "跨天纵向日程表",
			"Schedule longitudinal anchor-relative multi-day campaigns preserving frozen Planned baseline.",
			[]string{"planned_baseline", "anchor_day"}, nil),
		makeEntry("group_compare", "analysis.group_compare", "SC-27", "data_table@1/group_compare", "analysis", "独立样本统计与 ΔΔCt",
			"Run biological-unit hypothesis tests with pseudo-replication guard and display-mask blinding.",
			[]string{"biological_unit", "blinding_mask"},
			[]ir.ScientificConstraint{{ID: "sc27-no-pseudoreplication", Field: "biological_unit", Rule: "aggregate_by_biological_unit", Severity: ir.SeverityBlocking}}),

		// Wave 6 (10)
		makeEntry("cryo_box", "labware.cryo_box", "SC-02", "plate@1/cryo_box", "labware", "冻存盒与样本架 (9×9)",
			"Plan 9x9 cryo storage boxes preserving parent sample linkage and passage tracking.",
			[]string{"parent_sample_id", "passage"}, nil),
		makeEntry("culture_dish", "labware.culture_dish", "SC-03", "plate@1/culture_dish", "labware", "培养皿与 Transwell 小室",
			"Manage culture dishes & Transwell inserts with physical growth area (cm2) and TEER tracking.",
			[]string{"growth_area_cm2"}, nil),
		makeEntry("animal_cage", "labware.animal_cage", "SC-06", "plate@1/animal_cage", "labware", "动物笼位与采样分配",
			"Assign animal subjects to cages enforcing ethical cage capacity limits and AnimalID unit identity.",
			[]string{"animal_id", "max_cage_capacity"},
			[]ir.ScientificConstraint{{ID: "sc06-ethical-capacity", Field: "occupants", Rule: "len(occupants) <= max_cage_capacity", Severity: ir.SeverityBlocking}}),
		makeEntry("randomization_blinding", "design.randomization_blinding", "SC-10", "data_table@1/randomization_blinding", "design", "分层区组随机与盲码",
			"Stratified permuted-block randomization across independent biological units with redacted blind code export.",
			[]string{"seed", "blind_code_map"}, nil),
		makeEntry("centrifuge_calc", "reagent.centrifuge_calc", "SC-15", "calculator@1/centrifuge", "reagent", "离心转速与 RCF 换算",
			"Bidirectional RPM <-> RCF (xg) centrifuge converter using rotor radius (mm) with max-speed safety alerts.",
			[]string{"rotor_radius_mm", "max_rpm"}, nil),
		func() waveEntry {
			e := makeEntry("molarity_calc", "reagent.molarity_calc", "SC-16", "calculator@1/molarity", "reagent", "摩尔与质量体积配液",
				"按化学计量精确换算摩尔浓度 (mM/M)、质量体积 (mg/mL) 与质量体积比 (% w/v)，支持自定义溶质名称与分子量。",
				[]string{"molecular_weight", "unit"}, nil)
			e.def.PropsSchema = []ir.PropSpec{
				{Name: "conv_mode", Label: "换算模式", Type: ir.PropEnum, Enum: []string{"mass_from_molarity", "molarity_from_mass", "percent_wv", "mgml_to_mm"}, Mutability: ir.MutabilityParamEditable, Description: "选择摩尔浓度、称量质量或百分比换算方向"},
				{Name: "solute_name", Label: "溶质名称", Type: ir.PropString, Mutability: ir.MutabilityParamEditable, Description: "自定义目标溶质名称（如缓冲盐、底物或药物）"},
				{Name: "mw", Label: "分子量 (g/mol)", Type: ir.PropNumber, Required: true, Mutability: ir.MutabilityScientificLocked, Description: "溶质摩尔质量"},
				{Name: "conc_mm", Label: "目标浓度 (mM)", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable, Description: "目标摩尔浓度"},
				{Name: "vol_ml", Label: "配制体积 (mL)", Type: ir.PropNumber, Required: true, Mutability: ir.MutabilityParamEditable, Description: "溶液总配制体积"},
				{Name: "mass_mg", Label: "称量质量 (mg)", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable, Description: "待称量或已称量溶质质量"},
				{Name: "percent_wv", Label: "质量体积比 (% w/v)", Type: ir.PropNumber, Mutability: ir.MutabilityParamEditable, Description: "g / 100 mL 百分比浓度"},
			}
			return e
		}(),
		makeEntry("reagent_budget", "reagent.budget_check", "SC-17", "data_table@1/reagent_budget", "reagent", "试剂与耗材预算校验",
			"Verify reagent and consumable demand against pantry:// inventory stock and flag critical shortages.",
			[]string{"required_qty", "stock_qty"}, nil),
		makeEntry("multilayer_stack", "structure.multilayer_stack", "SC-29", "data_table@1/multilayer_stack", "structure", "多层结构截面规划",
			"Model multilayer coating/tissue/gradient cross-sections with functional-thickness constraint checking.",
			[]string{"thickness_um"}, nil),
		makeEntry("quantitative_canvas", "imaging.quantitative_canvas", "SC-31", "attachment@1/quantitative_canvas", "imaging", "定量二维物理标尺画布",
			"Calibrated 1:1 physical 2D canvas (mm/um) blocking uncalibrated physical measurements and boundary overflows.",
			[]string{"physical_width", "physical_height", "physical_unit"},
			[]ir.ScientificConstraint{{ID: "sc31-calibrated-only", Field: "physical_unit", Rule: "require_calibration", Severity: ir.SeverityBlocking}}),
		makeEntry("conceptual_schematic", "diagram.conceptual_schematic", "SC-33", "figure@1/conceptual_schematic", "diagram", "自由概念示意图",
			"Non-quantitative vector conceptual schematic figure clearly badged as non-fact-source illustration.",
			[]string{"non_fact_source_badge"},
			[]ir.ScientificConstraint{{ID: "sc33-non-fact-source", Field: "data", Rule: "no_structured_scientific_data", Description: "Conceptual schematic is non-quantitative illustration only.", Severity: ir.SeverityBlocking}}),
	}
}
