package asterdoc

import (
	"fmt"
	"strings"
)

// StackLayer represents one horizontal material/tissue/gradient stratum in SC-29.
type StackLayer struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	Material           string  `json:"material,omitempty"`
	IsSubstrate        bool    `json:"isSubstrate,omitempty"`
	PlannedThicknessUM float64 `json:"plannedThicknessUM"`
	ActualThicknessUM  float64 `json:"actualThicknessUM,omitempty"`
	Confirmed          bool    `json:"confirmed,omitempty"`
}

// MultilayerStackModel is SC-29 persisted via data_table@1 (`schema_id: "multilayer_stack"`).
type MultilayerStackModel struct {
	ID                 string       `json:"id"`
	Title              string       `json:"title"`
	StackMode          string       `json:"stackMode"` // "coating" | "tissue" | "gradient"
	MaxFunctionalSumUM float64      `json:"maxFunctionalSumUM"`
	Layers             []StackLayer `json:"layers,omitempty"`
}

type MultilayerStackEval struct {
	TotalThicknessUM      float64 `json:"totalThicknessUM"`
	FunctionalThicknessUM float64 `json:"functionalThicknessUM"`
	ExceedsConstraint     bool    `json:"exceedsConstraint"`
	ConfirmedLayers       int     `json:"confirmedLayers"`
	WarningMessage        string  `json:"warningMessage,omitempty"`
}

func IsMultilayerStackModule(data map[string]any) bool {
	if data == nil {
		return false
	}
	if textValue(data, "kind") != "" && textValue(data, "kind") != "data_table" {
		return false
	}
	return strings.EqualFold(textValue(data, "schema_id"), "multilayer_stack")
}

func BlankMultilayerStackModel() MultilayerStackModel {
	return MultilayerStackModel{
		ID:                 "table-stack",
		Title:              "多层结构截面规划",
		StackMode:          "coating",
		MaxFunctionalSumUM: 500,
		Layers: []StackLayer{
			{ID: "layer-sub", Name: "刚性基底层", Material: "Glass / Silicon", IsSubstrate: true, PlannedThicknessUM: 1000},
		},
	}
}

func EvaluateMultilayerStack(m MultilayerStackModel) MultilayerStackEval {
	ev := MultilayerStackEval{}
	for _, l := range m.Layers {
		if l.PlannedThicknessUM <= 0 {
			ev.ExceedsConstraint = true
			ev.WarningMessage = fmt.Sprintf("层 %q 计划厚度须大于 0 µm", l.Name)
		}
		if l.ActualThicknessUM < 0 {
			ev.ExceedsConstraint = true
			ev.WarningMessage = fmt.Sprintf("层 %q 实测厚度不能为负", l.Name)
		}
		ev.TotalThicknessUM += l.PlannedThicknessUM
		if !l.IsSubstrate {
			ev.FunctionalThicknessUM += l.PlannedThicknessUM
		}
		if l.Confirmed {
			ev.ConfirmedLayers++
		}
	}
	if m.MaxFunctionalSumUM > 0 && ev.FunctionalThicknessUM > m.MaxFunctionalSumUM+1e-6 {
		ev.ExceedsConstraint = true
		ev.WarningMessage = fmt.Sprintf("功能层总厚 %.1f µm 超出约束上限 %.1f µm", ev.FunctionalThicknessUM, m.MaxFunctionalSumUM)
	}
	return ev
}

func (m MultilayerStackModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "table-stack")
	cols := []map[string]any{
		{"key": "layer_id", "label": "层 ID", "value_kind": "text"},
		{"key": "name", "label": "层名称", "value_kind": "text"},
		{"key": "material", "label": "材料/组分", "value_kind": "text"},
		{"key": "planned_um", "label": "计划厚度", "value_kind": "number", "unit": "um", "min": 0},
	}
	rows := make([]any, 0, len(m.Layers)+1)
	rows = append(rows, map[string]any{
		"_meta":                 "stack_config",
		"stack_mode":            firstNonEmpty(m.StackMode, "coating"),
		"max_functional_sum_um": m.MaxFunctionalSumUM,
	})
	for _, l := range m.Layers {
		rows = append(rows, map[string]any{
			"layer_id":     l.ID,
			"name":         l.Name,
			"material":     l.Material,
			"is_substrate": l.IsSubstrate,
			"planned_um":   l.PlannedThicknessUM,
			"actual_um":    l.ActualThicknessUM,
			"confirmed":    l.Confirmed,
		})
	}
	return map[string]any{
		"kind":      "data_table",
		"id":        id,
		"schema":    1,
		"title":     firstNonEmpty(m.Title, "多层结构截面规划"),
		"schema_id": "multilayer_stack",
		"columns":   cols,
		"rows":      rows,
	}
}

func ParseMultilayerStack(data map[string]any) (MultilayerStackModel, bool) {
	if !IsMultilayerStackModule(data) {
		return MultilayerStackModel{}, false
	}
	out := MultilayerStackModel{ID: textValue(data, "id"), Title: firstNonEmpty(textValue(data, "title"), "多层结构截面规划"), StackMode: "coating", MaxFunctionalSumUM: 500}
	for _, rm := range mapSlice(data["rows"]) {
		if textValue(rm, "_meta") == "stack_config" {
			out.StackMode = firstNonEmpty(textValue(rm, "stack_mode"), "coating")
			if v, ok := numericValue(rm["max_functional_sum_um"]); ok && v >= 0 {
				out.MaxFunctionalSumUM = v
			}
			continue
		}
		isSub, _ := rm["is_substrate"].(bool)
		conf, _ := rm["confirmed"].(bool)
		pUM, _ := numericValue(rm["planned_um"])
		aUM, _ := numericValue(rm["actual_um"])
		out.Layers = append(out.Layers, StackLayer{
			ID:                 textValue(rm, "layer_id"),
			Name:               textValue(rm, "name"),
			Material:           textValue(rm, "material"),
			IsSubstrate:        isSub,
			PlannedThicknessUM: pUM,
			ActualThicknessUM:  aUM,
			Confirmed:          conf,
		})
	}
	return out, true
}

// QuantShape is one calibrated physical geometry item on an SC-31 1:1 physical canvas.
type QuantShape struct {
	ID         string  `json:"id"`
	Label      string  `json:"label"`
	ShapeKind  string  `json:"shapeKind"` // "circle" | "rect" | "caliper_line"
	XMM        float64 `json:"xMM"`
	YMM        float64 `json:"yMM"`
	DiameterMM float64 `json:"diameterMM,omitempty"`
	MeasuredMM float64 `json:"measuredMM,omitempty"`
	Confirmed  bool    `json:"confirmed,omitempty"`
}

// QuantCanvasModel is SC-31 persisted via attachment@1 (`scope: "step_evidence"`, `media_hint: "quantitative_canvas"`).
type QuantCanvasModel struct {
	ID              string       `json:"id"`
	Title           string       `json:"title"`
	CanvasWidthMM   float64      `json:"canvasWidthMM"`
	CanvasHeightMM  float64      `json:"canvasHeightMM"`
	Unit            string       `json:"unit"` // "mm" | "um"
	PixelCalibrated bool         `json:"pixelCalibrated"`
	PxPerMM         float64      `json:"pxPerMM,omitempty"`
	Shapes          []QuantShape `json:"shapes,omitempty"`
}

type QuantCanvasEval struct {
	BlockingIssue   string `json:"blockingIssue,omitempty"`
	ConfirmedShapes int    `json:"confirmedShapes"`
	OutOfBounds     bool   `json:"outOfBounds"`
}

func IsQuantCanvasAttachment(data map[string]any) bool {
	if data == nil {
		return false
	}
	if textValue(data, "kind") != "" && textValue(data, "kind") != "attachment" {
		return false
	}
	return strings.EqualFold(textValue(data, "media_hint"), "quantitative_canvas")
}

func BlankQuantCanvasModel() QuantCanvasModel {
	return QuantCanvasModel{
		ID:             "att-quant-canvas",
		Title:          "定量二维物理标尺画布",
		CanvasWidthMM:  90,
		CanvasHeightMM: 90,
		Unit:           "mm",
	}
}

func EvaluateQuantCanvas(m QuantCanvasModel) QuantCanvasEval {
	ev := QuantCanvasEval{}
	var issues []string
	for _, sh := range m.Shapes {
		if sh.Confirmed {
			ev.ConfirmedShapes++
		}
		if sh.XMM+sh.DiameterMM > m.CanvasWidthMM+1e-6 || sh.YMM+sh.DiameterMM > m.CanvasHeightMM+1e-6 || sh.XMM < 0 || sh.YMM < 0 {
			ev.OutOfBounds = true
			issues = append(issues, fmt.Sprintf("几何对象 %s 超出 %.0f×%.0f %s 物理边界", sh.Label, m.CanvasWidthMM, m.CanvasHeightMM, m.Unit))
		}
		if sh.MeasuredMM > 0 && (!m.PixelCalibrated || m.PxPerMM <= 0) {
			issues = append(issues, "未完成像素比例尺校定，请先标定比例尺后再输出物理尺寸")
		}
	}
	if len(issues) > 0 {
		ev.BlockingIssue = strings.Join(issues, "；")
	}
	return ev
}

func (m QuantCanvasModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "att-quant-canvas")
	files := []any{
		map[string]any{
			"kind":             "quant_canvas_meta",
			"name":             m.Title,
			"width_mm":         m.CanvasWidthMM,
			"height_mm":        m.CanvasHeightMM,
			"unit":             firstNonEmpty(m.Unit, "mm"),
			"pixel_calibrated": m.PixelCalibrated,
			"px_per_mm":        m.PxPerMM,
		},
	}
	for _, sh := range m.Shapes {
		files = append(files, map[string]any{
			"kind":        "quant_shape",
			"id":          sh.ID,
			"name":        sh.Label,
			"shape_kind":  firstNonEmpty(sh.ShapeKind, "circle"),
			"x_mm":        sh.XMM,
			"y_mm":        sh.YMM,
			"diameter_mm": sh.DiameterMM,
			"measured_mm": sh.MeasuredMM,
			"confirmed":   sh.Confirmed,
		})
	}
	return map[string]any{
		"kind":       "attachment",
		"id":         id,
		"schema":     1,
		"title":      firstNonEmpty(m.Title, "定量二维物理标尺画布"),
		"scope":      "step_evidence",
		"media_hint": "quantitative_canvas",
		"files":      files,
	}
}

func ParseQuantCanvasFromAttachment(data map[string]any) (QuantCanvasModel, bool) {
	if !IsQuantCanvasAttachment(data) {
		return QuantCanvasModel{}, false
	}
	out := QuantCanvasModel{ID: textValue(data, "id"), Title: firstNonEmpty(textValue(data, "title"), "定量二维物理标尺画布"), CanvasWidthMM: 90, CanvasHeightMM: 90, Unit: "mm"}
	for _, fm := range mapSlice(data["files"]) {
		if textValue(fm, "kind") == "quant_canvas_meta" {
			if w, ok := numericValue(fm["width_mm"]); ok && w > 0 {
				out.CanvasWidthMM = w
			}
			if h, ok := numericValue(fm["height_mm"]); ok && h > 0 {
				out.CanvasHeightMM = h
			}
			out.Unit = firstNonEmpty(textValue(fm, "unit"), "mm")
			out.PixelCalibrated, _ = fm["pixel_calibrated"].(bool)
			out.PxPerMM, _ = numericValue(fm["px_per_mm"])
			continue
		}
		if textValue(fm, "kind") == "quant_shape" {
			x, _ := numericValue(fm["x_mm"])
			y, _ := numericValue(fm["y_mm"])
			d, _ := numericValue(fm["diameter_mm"])
			ms, _ := numericValue(fm["measured_mm"])
			conf, _ := fm["confirmed"].(bool)
			out.Shapes = append(out.Shapes, QuantShape{
				ID: textValue(fm, "id"), Label: textValue(fm, "name"), ShapeKind: firstNonEmpty(textValue(fm, "shape_kind"), "circle"),
				XMM: x, YMM: y, DiameterMM: d, MeasuredMM: ms, Confirmed: conf,
			})
		}
	}
	return out, true
}

// SchematicFigureModel represents SC-33 conceptual schematic persisted in figure@1 (non-quantitative only).
type SchematicFigureModel struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Caption string `json:"caption"`
	SVG     string `json:"svg"`
}

const SchematicNonQuantitativeBanner = "Schematic · 概念示意（非定量事实源）"

func IsSchematicFigure(data map[string]any) bool {
	if data == nil {
		return false
	}
	if textValue(data, "kind") != "" && textValue(data, "kind") != "figure" {
		return false
	}
	if strings.EqualFold(textValue(data, "role"), "conceptual_schematic") {
		return true
	}
	if nq, ok := data["non_quantitative"].(bool); ok && nq {
		return true
	}
	// Never hijack a real photographic figure (with src/path) merely because its caption contains "Schematic".
	if strings.TrimSpace(textValue(data, "src")) != "" || strings.TrimSpace(textValue(data, "path")) != "" {
		return false
	}
	return strings.Contains(textValue(data, "caption"), "概念示意") || strings.Contains(textValue(data, "caption"), "Schematic")
}

func BlankSchematicFigureModel() SchematicFigureModel {
	return SchematicFigureModel{
		ID:      "fig-schematic",
		Title:   "机制通路与器皿概念示意图",
		Caption: SchematicNonQuantitativeBanner,
		SVG:     `<svg viewBox="0 0 360 120" xmlns="http://www.w3.org/2000/svg"><rect x="24" y="34" width="90" height="44" rx="8" fill="none" stroke="currentColor"/><line x1="114" y1="56" x2="226" y2="56" stroke="currentColor"/><rect x="226" y="34" width="106" height="44" rx="8" fill="none" stroke="currentColor"/></svg>`,
	}
}

func (m SchematicFigureModel) ToBlockMap(blockID string) map[string]any {
	capTxt := strings.TrimSpace(m.Caption)
	if !strings.Contains(capTxt, SchematicNonQuantitativeBanner) {
		capTxt = SchematicNonQuantitativeBanner
	}
	svg := strings.TrimSpace(m.SVG)
	if !strings.Contains(svg, "<svg") {
		svg = BlankSchematicFigureModel().SVG
	}
	return map[string]any{
		"kind":    "figure",
		"id":      firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "fig-schematic"),
		"schema":  1,
		"title":   firstNonEmpty(m.Title, "机制通路与概念示意图"),
		"caption": capTxt,
		"svg":     svg,
	}
}
