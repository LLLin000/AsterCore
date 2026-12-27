package asterviz

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ComponentCapability describes a single AsterViz component or documented alias.
type ComponentCapability struct {
	Name             string         `json:"name"`
	Type             string         `json:"type"`
	Category         string         `json:"category"`
	Layer            string         `json:"layer"`
	Description      string         `json:"description"`
	RequiredProps    []string       `json:"required_props,omitempty"`
	OptionalProps    []string       `json:"optional_props,omitempty"`
	Bindings         []string       `json:"bindings,omitempty"`
	SupportsChildren bool           `json:"supports_children"`
	SupportsDataRef  bool           `json:"supports_data_ref"`
	Example          map[string]any `json:"example,omitempty"`
}

// CapabilityCatalog is the legacy manifest of 69 generative AsterViz scene primitives.
//
// Deprecated: Per AsterCore/docs/asterviz-next-rfc.md (AsterViz v3), LLM-authored
// JSON scene composition is retired from the AsterNous tool surface. Use native
// .md scientific blocks (```asterlab) and AsterCore/vizui/chatfence instead.
type CapabilityCatalog struct {
	Version            string                `json:"version"`
	Actions            []string              `json:"actions"`
	StateTypes         []string              `json:"state_types"`
	Densities          []string              `json:"densities"`
	Abstractions       []string              `json:"abstractions"`
	Compositions       []string              `json:"compositions"`
	WidthModes         []string              `json:"width_modes"`
	GeometryKinds      []string              `json:"geometry_kinds"`
	GeometryScaleModes []string              `json:"geometry_scale_modes"`
	Components         []ComponentCapability `json:"components"`
}

var validComponentTypes = []string{
	// Composition / Editorial (L3/L4)
	"manuscript", "column", "row", "flow_inline", "grid", "wrap",
	"sequence", "parallel", "series", "alignment", "facet", "aside",
	"figure", "overlay", "canvas", "repeat", "heading", "prose",
	"caption", "formula", "divider", "margin_note", "group_strip",
	// Visual Projections (L2)
	"ratio_bar", "multi_component", "ladder", "allocation_matrix",
	"plate", "plate_grid", "plate_heatmap", "serial_dilution", "standard_curve", "dose_response", "data_table", "chart", "timeline",
	// Wave 3-6 Scientific Components (23 missing; allocation_matrix listed above)
	"slide_rack", "proportional_timeline", "image_compare",
	"gel_lanes", "wb_membrane_cut", "thermocycler", "group_mastermix",
	"factorial_matrix", "workflow_dag", "aliquot_transfer", "qc_gate", "schedule_calendar", "group_compare",
	"cryo_box", "culture_dish", "animal_cage", "randomization_blinding", "centrifuge_calc", "molarity_calc", "reagent_budget", "multilayer_stack", "quantitative_canvas", "conceptual_schematic",
	// Primitives & Controls (L1)
	"vessel", "pipette", "dish", "slide",
	"number_input", "segmented", "checkbox", "chip_select", "readout", "badge",
}

var validComponentTypeSet = func() map[string]bool {
	m := make(map[string]bool, len(validComponentTypes))
	for _, t := range validComponentTypes {
		m[t] = true
	}
	return m
}()

// BuiltinCapabilityCatalog returns the authoritative AsterViz capability catalog
// enumerating every real component handled in vizui/component_tree.go plus documented aliases.
func BuiltinCapabilityCatalog() CapabilityCatalog {
	return CapabilityCatalog{
		Version: "asterviz/v2",
		Actions: []string{"compose", "edit", "set_state", "undo", "redo", "export", "catalog", "schema"},
		StateTypes: []string{
			string(StateNumber), string(StateQuantity), string(StateBool),
			string(StateEnum), string(StateSelection), string(StateCollection),
		},
		Densities: []string{
			string(DensityMicro), string(DensityCompact), string(DensityBody), string(DensityOperate),
		},
		Abstractions: []string{
			string(AbstractionAbstract), string(AbstractionSchematic), string(AbstractionPhysical),
		},
		Compositions: []string{
			string(CompInline), string(CompAside), string(CompFigure),
			string(CompSeries), string(CompMargin), string(CompAlignedPanels),
		},
		WidthModes: []string{
			string(WidthIntrinsic), string(WidthFill), string(WidthSpan),
		},
		GeometryKinds: []string{
			"rect", "circle", "ellipse", "polygon", "line", "arrow", "polyline", "text", "scale_bar", "leader",
		},
		GeometryScaleModes: []string{
			"normalized", "proportional", "quantitative",
		},
		Components: []ComponentCapability{
			// --- L3/L4 Composition & Editorial ---
			{
				Name: "manuscript", Type: "manuscript", Category: "composition", Layer: "L4",
				Description:   "Top-level publication-style vertical manuscript container with generous editorial spacing.",
				OptionalProps: []string{"max_width"}, SupportsChildren: true,
				Example: map[string]any{"id": "root", "type": "manuscript", "children": []string{"hdr", "fig1"}},
			},
			{
				Name: "column", Type: "column", Category: "composition", Layer: "L3",
				Description:   "Vertical stack container for composing child blocks.",
				OptionalProps: []string{"max_width"}, SupportsChildren: true,
				Example: map[string]any{"id": "col1", "type": "column", "children": []string{"a", "b"}},
			},
			{
				Name: "row", Type: "row", Category: "composition", Layer: "L3",
				Description:   "Horizontal flex row container (wraps automatically on mobile).",
				OptionalProps: []string{"max_width"}, SupportsChildren: true,
				Example: map[string]any{"id": "row1", "type": "row", "children": []string{"left", "right"}},
			},
			{
				Name: "flow_inline", Type: "flow_inline", Category: "composition", Layer: "L3",
				Description:      "Inline horizontal flow container for badges, readouts, and compact controls.",
				SupportsChildren: true,
				Example:          map[string]any{"id": "flow1", "type": "flow_inline", "children": []string{"b1", "r1"}},
			},
			{
				Name: "grid", Type: "grid", Category: "composition", Layer: "L3",
				Description:   "Multi-column equal-width grid container controlled by columns.",
				OptionalProps: []string{"columns", "max_width"}, SupportsChildren: true,
				Example: map[string]any{"id": "g1", "type": "grid", "columns": 2, "children": []string{"c1", "c2"}},
			},
			{
				Name: "wrap", Type: "wrap", Category: "composition", Layer: "L3",
				Description:      "Wrapping horizontal flow container for variable-length chip or card sets.",
				SupportsChildren: true,
				Example:          map[string]any{"id": "w1", "type": "wrap", "children": []string{"t1", "t2"}},
			},
			{
				Name: "sequence", Type: "sequence", Category: "composition", Layer: "L3",
				Description:   "Ordered step-by-step sequence container with step connectors.",
				OptionalProps: []string{"label", "kicker"}, SupportsChildren: true,
				Example: map[string]any{"id": "seq1", "type": "sequence", "label": "Workflow", "children": []string{"s1", "s2"}},
			},
			{
				Name: "parallel", Type: "parallel", Category: "composition", Layer: "L3",
				Description:   "Side-by-side parallel branches container for concurrent experimental arms.",
				OptionalProps: []string{"label"}, SupportsChildren: true,
				Example: map[string]any{"id": "par1", "type": "parallel", "children": []string{"arm_a", "arm_b"}},
			},
			{
				Name: "series", Type: "series", Category: "composition", Layer: "L3",
				Description:   "Linked series container for related panels or timepoints.",
				OptionalProps: []string{"label"}, SupportsChildren: true,
				Example: map[string]any{"id": "ser1", "type": "series", "children": []string{"p1", "p2"}},
			},
			{
				Name: "alignment", Type: "alignment", Category: "composition", Layer: "L4",
				Description:   "Cross-panel aligned comparison container.",
				OptionalProps: []string{"label"}, SupportsChildren: true,
				Example: map[string]any{"id": "aln1", "type": "alignment", "children": []string{"p1", "p2"}},
			},
			{
				Name: "facet", Type: "facet", Category: "composition", Layer: "L4",
				Description:   "Small-multiples facet container grouping panels by a shared dimension.",
				OptionalProps: []string{"label", "columns"}, SupportsChildren: true,
				Example: map[string]any{"id": "fac1", "type": "facet", "columns": 2, "children": []string{"f1", "f2"}},
			},
			{
				Name: "aside", Type: "aside", Category: "editorial", Layer: "L4",
				Description:   "Secondary editorial callout or supporting sidebar block.",
				OptionalProps: []string{"label", "kicker"}, SupportsChildren: true,
				Example: map[string]any{"id": "as1", "type": "aside", "kicker": "Note", "children": []string{"p1"}},
			},
			{
				Name: "figure", Type: "figure", Category: "editorial", Layer: "L4",
				Description:   "Numbered figure frame with kicker, title label, body children, and caption.",
				OptionalProps: []string{"label", "kicker", "caption", "max_width"}, SupportsChildren: true,
				Example: map[string]any{"id": "fig1", "type": "figure", "kicker": "FIG 1", "label": "Dilution", "caption": "10x to 1x", "children": []string{"rb1"}},
			},
			{
				Name: "overlay", Type: "overlay", Category: "geometry", Layer: "L3",
				Description:      "Declarative 2D geometry overlay with normalized [0..1] or quantitative physical coordinates.",
				OptionalProps:    []string{"shapes", "aspect_ratio", "scale_mode", "physical_width", "physical_height", "physical_unit"},
				SupportsChildren: true, SupportsDataRef: true,
				Example: map[string]any{"id": "ov1", "type": "overlay", "props": map[string]any{"shapes": []any{map[string]any{"kind": "rect", "x": 0.1, "y": 0.1, "w": 0.8, "h": 0.8}}}},
			},
			{
				Name: "canvas", Type: "canvas", Category: "geometry", Layer: "L3",
				Description:      "Declarative 2D geometry canvas supporting whitelisted shapes, anchors, scale bars, and quantitative scaling.",
				OptionalProps:    []string{"shapes", "aspect_ratio", "scale_mode", "physical_width", "physical_height", "physical_unit"},
				SupportsChildren: true, SupportsDataRef: true,
				Example: map[string]any{"id": "cv1", "type": "canvas", "label": "Chamber", "props": map[string]any{"aspect_ratio": 1.6, "shapes": []any{map[string]any{"id": "box", "kind": "rect", "x": 0.1, "y": 0.2, "w": 0.8, "h": 0.6}}}},
			},
			{
				Name: "repeat", Type: "repeat", Category: "composition", Layer: "L3",
				Description:   "Iterates over a collection or sequence (`from` / `as`) and stamps `template` per item.",
				RequiredProps: []string{"from", "template"}, OptionalProps: []string{"as", "layout", "columns"},
				SupportsDataRef: true,
				Example:         map[string]any{"id": "rep1", "type": "repeat", "from": "$data.groups", "as": "g", "template": map[string]any{"type": "badge", "bindings": map[string]string{"label": "$g.name"}}},
			},
			{
				Name: "heading", Type: "heading", Category: "editorial", Layer: "L4",
				Description:   "Section heading with optional kicker.",
				RequiredProps: []string{"label"}, OptionalProps: []string{"kicker", "role"},
				Example: map[string]any{"id": "h1", "type": "heading", "kicker": "SECTION 1", "label": "Preparation"},
			},
			{
				Name: "prose", Type: "prose", Category: "editorial", Layer: "L4",
				Description:   "Editorial prose paragraph supporting inline state/derived bindings.",
				RequiredProps: []string{"label"}, OptionalProps: []string{"text"}, Bindings: []string{"text", "label"},
				Example: map[string]any{"id": "pr1", "type": "prose", "label": "Mix stock and buffer gently."},
			},
			{
				Name: "caption", Type: "caption", Category: "editorial", Layer: "L4",
				Description:   "Muted figure or table caption line.",
				RequiredProps: []string{"label"},
				Example:       map[string]any{"id": "cap1", "type": "caption", "label": "All volumes in mL."},
			},
			{
				Name: "formula", Type: "formula", Category: "editorial", Layer: "L4",
				Description:   "Tabular-numeral scientific formula or equation line.",
				RequiredProps: []string{"label"},
				Example:       map[string]any{"id": "fm1", "type": "formula", "label": "C1 * V1 = C2 * V2"},
			},
			{
				Name: "divider", Type: "divider", Category: "editorial", Layer: "L4",
				Description: "1px subtle horizontal hairline divider.",
				Example:     map[string]any{"id": "div1", "type": "divider"},
			},
			{
				Name: "margin_note", Type: "margin_note", Category: "editorial", Layer: "L4",
				Description:   "Compact margin annotation for caveats or references.",
				RequiredProps: []string{"label"}, OptionalProps: []string{"kicker"},
				Example: map[string]any{"id": "mn1", "type": "margin_note", "label": "Store at 4 C."},
			},
			{
				Name: "group_strip", Type: "group_strip", Category: "editorial", Layer: "L3",
				Description:   "Horizontal strip of experimental group chips bound to groups or state.",
				OptionalProps: []string{"label"}, Bindings: []string{"selected", "groups"}, SupportsDataRef: true,
				Example: map[string]any{"id": "gs1", "type": "group_strip", "label": "Cohorts"},
			},

			// --- L2 Visual Projections ---
			{
				Name: "ratio_bar", Type: "ratio_bar", Category: "projection", Layer: "L2",
				Description:   "Proportional stacked bar comparing parts of a whole (e.g., stock vs solvent).",
				OptionalProps: []string{"label", "unit"}, Bindings: []string{"part", "total", "value"}, SupportsDataRef: true,
				Example: map[string]any{"id": "rb1", "type": "ratio_bar", "label": "Mix Ratio", "bindings": map[string]string{"part": "$inputs.stock_ml", "total": "$inputs.total_ml"}},
			},
			{
				Name: "multi_component", Type: "multi_component", Category: "projection", Layer: "L2",
				Description:   "Multi-component formulation breakdown with proportional segments and table.",
				OptionalProps: []string{"label", "unit"}, Bindings: []string{"total", "items"}, SupportsDataRef: true,
				Example: map[string]any{"id": "mc1", "type": "multi_component", "label": "Master Mix", "data_ref": "$data.components"},
			},
			{
				Name: "ladder", Type: "ladder", Category: "projection", Layer: "L2",
				Description:   "Serial dilution or concentration ladder projection.",
				OptionalProps: []string{"label", "scale_mode", "steps"}, Bindings: []string{"start", "factor", "steps"}, SupportsDataRef: true,
				Example: map[string]any{"id": "lad1", "type": "ladder", "label": "2-fold Serial Dilution", "data_ref": "$data.steps"},
			},
			{
				Name: "allocation_matrix", Type: "allocation_matrix", Category: "projection", Layer: "L2",
				Description:   "Group-by-condition allocation matrix for experimental design and dosing.",
				OptionalProps: []string{"label"}, SupportsDataRef: true,
				Example: map[string]any{"id": "am1", "type": "allocation_matrix", "label": "Treatment Matrix", "data_ref": "$data.matrix"},
			},
			{
				Name: "plate", Type: "plate", Category: "projection", Layer: "L2",
				Description:   "Multi-well plate layout projection (24/48/96/384-well) with group assignments.",
				OptionalProps: []string{"label", "rows", "cols", "format"}, Bindings: []string{"selected_well", "active_group"}, SupportsDataRef: true,
				Example: map[string]any{"id": "pl1", "type": "plate", "label": "96-Well Assay", "data_ref": "$data.plate"},
			},
			{
				Name: "plate_grid", Type: "plate_grid", Category: "projection", Layer: "L2",
				Description:   "Compact plate grid projection with well-level state or data_ref.",
				OptionalProps: []string{"label", "rows", "cols"}, Bindings: []string{"selected_well"}, SupportsDataRef: true,
				Example: map[string]any{"id": "pg1", "type": "plate_grid", "label": "Plate Map", "data_ref": "$data.plate"},
			},
			{
				Name: "standard_curve", Type: "standard_curve", Category: "projection", Layer: "L2",
				Description:   "Calibrated standard curve plot with standards, fit, and unknown sample readout.",
				RequiredProps: []string{"points"}, OptionalProps: []string{"label", "x_label", "y_label", "log_x", "model", "lloq", "uloq"}, Bindings: []string{"unknown_y", "unknown_x", "model", "included_points"}, SupportsDataRef: true,
				Example: map[string]any{"id": "sc1", "type": "standard_curve", "label": "BCA Standard Curve", "data_ref": "$data.curve"},
			},
			{
				Name: "plate_heatmap", Type: "plate_heatmap", Category: "projection", Layer: "L2",
				Description:   "Interactive 4-state plate heatmap (ok/missing/overflow/excluded) with heatmap/group layers and well inspector.",
				RequiredProps: []string{"format", "metric"}, OptionalProps: []string{"label", "unit", "layer_mode", "selected_well"}, Bindings: []string{"selected_well", "toggle_exclude"}, SupportsDataRef: true,
				Example: map[string]any{"id": "ph1", "type": "plate_heatmap", "label": "CCK-8 Readout", "format": 96, "metric": "od450", "unit": "OD", "data_ref": "$data.plate_readout"},
			},
			{
				Name: "serial_dilution", Type: "serial_dilution", Category: "calculator", Layer: "L2",
				Description:   "Interactive serial dilution ladder with deterministic transfer/diluent/retained volumes and micro-volume warnings.",
				RequiredProps: []string{"top_conc", "dilution_factor", "steps"}, OptionalProps: []string{"label", "conc_unit", "step_volume_ul", "dead_volume_ul", "include_zero", "density"}, Bindings: []string{"top_conc", "dilution_factor", "steps"}, SupportsDataRef: true,
				Example: map[string]any{"id": "sd1", "type": "serial_dilution", "label": "Serial Dilution", "top_conc": 1000, "conc_unit": "ng/mL", "dilution_factor": 3, "steps": 6, "step_volume_ul": 90},
			},
			{
				Name: "dose_response", Type: "dose_response", Category: "projection", Layer: "L2",
				Description:   "Dose-response or kinetic multi-arm dashboard with mean±SD error bars, fitted curves, IC50/R2 summary and non-convergence guard.",
				RequiredProps: []string{"arms"}, OptionalProps: []string{"label", "mode", "x_label", "y_label"}, Bindings: []string{"mode"}, SupportsDataRef: true,
				Example: map[string]any{"id": "dr1", "type": "dose_response", "label": "Dose Response", "mode": "dose_response", "x_label": "Conc (µM)", "y_label": "Viability %", "data_ref": "$data.dose_response"},
			},
			{
				Name: "data_table", Type: "data_table", Category: "projection", Layer: "L2",
				Description:   "Structured data table component for tabular readouts with explicit state badges.",
				RequiredProps: []string{"columns"}, OptionalProps: []string{"label", "rows"}, Bindings: []string{"selected_row"}, SupportsDataRef: true,
				Example: map[string]any{"id": "dt1", "type": "data_table", "label": "Readouts", "columns": []string{"sample", "value", "status"}, "data_ref": "$data.table"},
			},
			{
				Name: "chart", Type: "chart", Category: "projection", Layer: "L2",
				Description:   "General scientific chart projection (curve/series via data_ref or declarative mark).",
				OptionalProps: []string{"label", "x_label", "y_label"}, SupportsDataRef: true,
				Example: map[string]any{"id": "ch1", "type": "chart", "label": "Growth Curve", "data_ref": "$data.series"},
			},
			{
				Name: "timeline", Type: "timeline", Category: "projection", Layer: "L2",
				Description:   "Proportional or ordered experimental timeline strip.",
				OptionalProps: []string{"label", "scale_mode"}, SupportsDataRef: true,
				Example: map[string]any{"id": "tl1", "type": "timeline", "label": "Assay Schedule", "scale_mode": "proportional", "data_ref": "$data.steps"},
			},

			// --- L1 Primitives & Controls ---
			{
				Name: "vessel", Type: "vessel", Category: "primitive", Layer: "L1",
				Description:   "BioArt laboratory vessel (tube, bottle, flask) with proportional liquid fill.",
				OptionalProps: []string{"label", "part_id", "unit", "capacity"}, Bindings: []string{"fill", "volume", "label"},
				Example: map[string]any{"id": "v1", "type": "vessel", "part_id": "falcon_50ml", "label": "PBS 1x", "bindings": map[string]string{"volume": "$inputs.total_ml"}},
			},
			{
				Name: "pipette", Type: "pipette", Category: "primitive", Layer: "L1",
				Description:   "BioArt micropipette primitive with tip fill indicator.",
				OptionalProps: []string{"label", "part_id", "unit"}, Bindings: []string{"volume", "fill"},
				Example: map[string]any{"id": "pip1", "type": "pipette", "label": "Stock Transfer", "bindings": map[string]string{"volume": "$inputs.pipette_ul"}},
			},
			{
				Name: "dish", Type: "dish", Category: "primitive", Layer: "L1",
				Description:   "Cell culture dish schematic primitive.",
				OptionalProps: []string{"label", "diameter_mm", "confluency"},
				Example:       map[string]any{"id": "d1", "type": "dish", "label": "10 cm Dish"},
			},
			{
				Name: "slide", Type: "slide", Category: "control", Layer: "L1",
				Description:   "Compact selectable chip/slide tile bound to state.",
				OptionalProps: []string{"label", "value"}, Bindings: []string{"value", "selected"},
				Example: map[string]any{"id": "sl1", "type": "slide", "label": "4x", "bindings": map[string]string{"selected": "$state.objective"}},
			},
			{
				Name: "number_input", Type: "number_input", Category: "control", Layer: "L1",
				Description:   "Interactive numeric stepper/input bound to an input or numeric state.",
				RequiredProps: []string{"label"}, OptionalProps: []string{"unit", "min", "max", "step"}, Bindings: []string{"value"},
				Example: map[string]any{"id": "ni1", "type": "number_input", "label": "Stock Volume", "bindings": map[string]string{"value": "$inputs.stock_ml"}},
			},
			{
				Name: "segmented", Type: "segmented", Category: "control", Layer: "L1",
				Description:   "Segmented toggle control bound to an enum state.",
				OptionalProps: []string{"label", "options"}, Bindings: []string{"value"},
				Example: map[string]any{"id": "seg1", "type": "segmented", "label": "View", "bindings": map[string]string{"value": "$state.mode"}},
			},
			{
				Name: "checkbox", Type: "checkbox", Category: "control", Layer: "L1",
				Description:   "Boolean checkbox control bound to a bool state.",
				RequiredProps: []string{"label"}, Bindings: []string{"value", "checked"},
				Example: map[string]any{"id": "cb1", "type": "checkbox", "label": "Include Blank", "bindings": map[string]string{"value": "$state.include_blank"}},
			},
			{
				Name: "chip_select", Type: "chip_select", Category: "control", Layer: "L1",
				Description:   "Selectable chip group bound to enum or selection state.",
				OptionalProps: []string{"label", "options"}, Bindings: []string{"value"},
				Example: map[string]any{"id": "cs1", "type": "chip_select", "label": "Reagent", "bindings": map[string]string{"value": "$state.reagent"}},
			},
			{
				Name: "readout", Type: "readout", Category: "primitive", Layer: "L1",
				Description:   "Tabular-numeral value readout bound to derived, input, or state.",
				RequiredProps: []string{"label"}, OptionalProps: []string{"unit"}, Bindings: []string{"value"},
				Example: map[string]any{"id": "ro1", "type": "readout", "label": "Final Conc", "bindings": map[string]string{"value": "$derived.final_conc"}},
			},
			{
				Name: "badge", Type: "badge", Category: "primitive", Layer: "L1",
				Description:   "Compact status or metadata pill.",
				RequiredProps: []string{"label"}, OptionalProps: []string{"tone"}, Bindings: []string{"label", "value"},
				Example: map[string]any{"id": "bd1", "type": "badge", "label": "1X Ready"},
			},

			// --- Documented Aliases ---
			{
				Name: "calculator", Type: "calculator", Category: "alias", Layer: "L2",
				Description:   "Documented module alias; compose with multi_component, ratio_bar, or allocation_matrix plus number_input/readout controls.",
				OptionalProps: []string{"label", "unit"}, SupportsDataRef: true,
				Example: map[string]any{"id": "mc1", "type": "multi_component", "label": "Solution Recipe", "data_ref": "$data.components"},
			},
			{
				Name: "group_table", Type: "group_table", Category: "alias", Layer: "L2",
				Description:   "Documented module alias; compose with plate, allocation_matrix, or group_strip.",
				OptionalProps: []string{"label"}, SupportsDataRef: true,
				Example: map[string]any{"id": "am1", "type": "allocation_matrix", "label": "Experimental Groups", "data_ref": "$data.matrix"},
			},
		},
	}
}

// CapabilityCatalogJSON marshals BuiltinCapabilityCatalog() to indented JSON.
func CapabilityCatalogJSON() ([]byte, error) {
	return json.MarshalIndent(BuiltinCapabilityCatalog(), "", "  ")
}

// ComponentSchemaJSON returns the JSON capability entry for a named component or alias.
func ComponentSchemaJSON(name string) ([]byte, error) {
	target := strings.ToLower(strings.TrimSpace(name))
	if target == "" {
		return nil, fmt.Errorf("component name is required")
	}
	cat := BuiltinCapabilityCatalog()
	for _, c := range cat.Components {
		if strings.ToLower(c.Name) == target || strings.ToLower(c.Type) == target {
			return json.MarshalIndent(c, "", "  ")
		}
	}
	return nil, fmt.Errorf("unknown component %q", name)
}

// InteractiveSceneJSONSchema returns a strict-tool-calling-compatible JSON Schema
// (Draft 2020-12 / OpenAI / Anthropic / Gemini compatible, with no $defs cycles)
// covering all InteractiveSceneSpec fields.
func InteractiveSceneJSONSchema() map[string]any {
	stringArray := map[string]any{
		"type":  "array",
		"items": map[string]any{"type": "string"},
	}

	shapeSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":            map[string]any{"type": "string"},
			"kind":          map[string]any{"type": "string", "enum": []string{"rect", "circle", "ellipse", "polygon", "line", "arrow", "polyline", "text", "scale_bar", "leader"}},
			"x":             map[string]any{"type": "number"},
			"y":             map[string]any{"type": "number"},
			"w":             map[string]any{"type": "number"},
			"h":             map[string]any{"type": "number"},
			"x2":            map[string]any{"type": "number"},
			"y2":            map[string]any{"type": "number"},
			"r":             map[string]any{"type": "number"},
			"points":        map[string]any{"type": "array", "items": map[string]any{"type": "array", "items": map[string]any{"type": "number"}}},
			"label":         map[string]any{"type": "string"},
			"tone":          map[string]any{"type": "integer"},
			"fill_alpha":    map[string]any{"type": "number"},
			"stroke_width":  map[string]any{"type": "number"},
			"dashed":        map[string]any{"type": "boolean"},
			"anchor_id":     map[string]any{"type": "string"},
			"target_anchor": map[string]any{"type": "string", "enum": []string{"center", "top", "bottom", "left", "right"}},
		},
		"required": []string{"kind"},
	}

	propsSchema := map[string]any{
		"type":                 "object",
		"additionalProperties": true,
		"properties": map[string]any{
			"shapes":          map[string]any{"type": "array", "items": shapeSchema},
			"scale_mode":      map[string]any{"type": "string", "enum": []string{"normalized", "proportional", "quantitative"}},
			"physical_width":  map[string]any{"type": "number"},
			"physical_height": map[string]any{"type": "number"},
			"physical_unit":   map[string]any{"type": "string"},
			"aspect_ratio":    map[string]any{"type": "number"},
		},
	}

	bindingsSchema := map[string]any{
		"type":                 "object",
		"additionalProperties": map[string]any{"type": "string"},
	}

	templateSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":          map[string]any{"type": "string"},
			"type":        map[string]any{"type": "string", "enum": append([]string(nil), validComponentTypes...)},
			"role":        map[string]any{"type": "string", "enum": []string{"primary", "secondary", "supporting", "detail", "context"}},
			"density":     map[string]any{"type": "string", "enum": []string{"micro", "compact", "body", "operate"}},
			"abstraction": map[string]any{"type": "string", "enum": []string{"abstract", "schematic", "physical"}},
			"width_mode":  map[string]any{"type": "string", "enum": []string{"intrinsic", "fill", "span"}},
			"label":       map[string]any{"type": "string"},
			"caption":     map[string]any{"type": "string"},
			"data_ref":    map[string]any{"type": "string"},
			"part_id":     map[string]any{"type": "string"},
			"bindings":    bindingsSchema,
			"props":       propsSchema,
		},
		"required": []string{"type"},
	}

	componentSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":          map[string]any{"type": "string"},
			"type":        map[string]any{"type": "string", "enum": append([]string(nil), validComponentTypes...)},
			"relation":    map[string]any{"type": "string", "enum": []string{"sequence", "parallel", "association", "alignment"}},
			"role":        map[string]any{"type": "string", "enum": []string{"primary", "secondary", "supporting", "detail", "context"}},
			"density":     map[string]any{"type": "string", "enum": []string{"micro", "compact", "body", "operate"}},
			"abstraction": map[string]any{"type": "string", "enum": []string{"abstract", "schematic", "physical"}},
			"composition": map[string]any{"type": "string", "enum": []string{"inline", "aside", "figure", "series", "margin", "aligned_panels"}},
			"width_mode":  map[string]any{"type": "string", "enum": []string{"intrinsic", "fill", "span"}},
			"max_width":   map[string]any{"type": "number"},
			"columns":     map[string]any{"type": "integer"},
			"label":       map[string]any{"type": "string"},
			"kicker":      map[string]any{"type": "string"},
			"caption":     map[string]any{"type": "string"},
			"scale_mode":  map[string]any{"type": "string", "enum": []string{"order", "proportional", "normalized", "quantitative"}},
			"data_ref":    map[string]any{"type": "string"},
			"part_id":     map[string]any{"type": "string"},
			"children":    stringArray,
			"from":        map[string]any{"type": "string"},
			"as":          map[string]any{"type": "string"},
			"layout":      map[string]any{"type": "string"},
			"template":    templateSchema,
			"bindings":    bindingsSchema,
			"props":       propsSchema,
			"on_click": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"set_state": map[string]any{"type": "string"},
					"value":     map[string]any{"type": "string"},
				},
			},
		},
		"required": []string{"id", "type"},
	}

	return map[string]any{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"title":       "InteractiveSceneSpec",
		"description": "Authoritative declarative schema for an AsterViz InteractiveScene.",
		"type":        "object",
		"properties": map[string]any{
			"id":       map[string]any{"type": "string"},
			"title":    map[string]any{"type": "string"},
			"subtitle": map[string]any{"type": "string"},
			"size":     map[string]any{"type": "string", "enum": []string{"inline", "small", "medium", "large"}},
			"groups":   stringArray,
			"inputs": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":    map[string]any{"type": "string"},
						"label": map[string]any{"type": "string"},
						"value": map[string]any{"type": "number"},
						"unit":  map[string]any{"type": "string"},
						"min":   map[string]any{"type": "number"},
						"max":   map[string]any{"type": "number"},
						"step":  map[string]any{"type": "number"},
					},
					"required": []string{"id", "label", "value"},
				},
			},
			"state": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":        map[string]any{"type": "string"},
						"label":     map[string]any{"type": "string"},
						"type":      map[string]any{"type": "string", "enum": []string{"number", "quantity", "bool", "enum", "selection", "collection"}},
						"value":     map[string]any{},
						"unit":      map[string]any{"type": "string"},
						"min":       map[string]any{"type": "number"},
						"max":       map[string]any{"type": "number"},
						"step":      map[string]any{"type": "number"},
						"options":   stringArray,
						"items":     stringArray,
						"ephemeral": map[string]any{"type": "boolean"},
					},
					"required": []string{"id", "type", "value"},
				},
			},
			"data": map[string]any{
				"type":                 "object",
				"additionalProperties": true,
			},
			"derived": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":           map[string]any{"type": "string"},
						"label":        map[string]any{"type": "string"},
						"kind":         map[string]any{"type": "string"},
						"expr":         map[string]any{"type": "string"},
						"prefix":       map[string]any{"type": "string"},
						"count":        map[string]any{"type": "string"},
						"unit":         map[string]any{"type": "string"},
						"display_unit": map[string]any{"type": "string"},
					},
					"required": []string{"id", "label"},
				},
			},
			"constraints": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":       map[string]any{"type": "string"},
						"label":    map[string]any{"type": "string"},
						"expr":     map[string]any{"type": "string"},
						"severity": map[string]any{"type": "string"},
					},
					"required": []string{"id", "label", "expr"},
				},
			},
			"root": map[string]any{"type": "string"},
			"components": map[string]any{
				"type":  "array",
				"items": componentSchema,
			},
			"nodes": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":          map[string]any{"type": "string"},
						"kind":        map[string]any{"type": "string", "enum": []string{"vessel", "pipette", "readout", "chart"}},
						"primitive":   map[string]any{"type": "string"},
						"part_id":     map[string]any{"type": "string"},
						"role":        map[string]any{"type": "string", "enum": []string{"primary", "secondary", "supporting", "context"}},
						"precision":   map[string]any{"type": "string", "enum": []string{"illustrative", "proportional", "calibrated"}},
						"label":       map[string]any{"type": "string"},
						"sublabel":    map[string]any{"type": "string"},
						"value_label": map[string]any{"type": "string"},
						"fill_frac":   map[string]any{"type": "number"},
						"palette":     map[string]any{"type": "string"},
						"bind":        map[string]any{"type": "string"},
						"bindings":    bindingsSchema,
						"visible":     map[string]any{"type": "boolean"},
						"unit":        map[string]any{"type": "string"},
					},
					"required": []string{"id", "kind", "role", "label"},
				},
			},
			"transfers": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":          map[string]any{"type": "string"},
						"from_node":   map[string]any{"type": "string"},
						"from_anchor": map[string]any{"type": "string"},
						"to_node":     map[string]any{"type": "string"},
						"to_anchor":   map[string]any{"type": "string"},
						"label":       map[string]any{"type": "string"},
						"unit":        map[string]any{"type": "string"},
						"progress":    map[string]any{"type": "number"},
					},
					"required": []string{"id", "from_node", "from_anchor", "to_node", "to_anchor", "label"},
				},
			},
			"annotations": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":          map[string]any{"type": "string"},
						"target_node": map[string]any{"type": "string"},
						"anchor":      map[string]any{"type": "string"},
						"text":        map[string]any{"type": "string"},
						"priority":    map[string]any{"type": "integer"},
					},
					"required": []string{"id", "target_node", "anchor", "text"},
				},
			},
		},
	}
}

// InteractiveSceneSchemaJSON marshals InteractiveSceneJSONSchema() to indented JSON.
func InteractiveSceneSchemaJSON() ([]byte, error) {
	return json.MarshalIndent(InteractiveSceneJSONSchema(), "", "  ")
}

// ValidateSceneSpecStrict validates raw InteractiveSceneSpec JSON and returns
// actionable diagnostics (empty slice when valid).
func ValidateSceneSpecStrict(specJSON []byte) []string {
	var spec InteractiveSceneSpec
	if err := json.Unmarshal(specJSON, &spec); err != nil {
		return []string{fmt.Sprintf("malformed JSON: %v", err)}
	}

	var diags []string
	compByID := make(map[string]ComponentDecl, len(spec.Components))
	for _, c := range spec.Components {
		if c.ID != "" {
			compByID[c.ID] = c
		}
	}

	if spec.Root != "" {
		if _, ok := compByID[spec.Root]; !ok {
			diags = append(diags, fmt.Sprintf("root component %q not found in components", spec.Root))
		}
	}

	knownRefIDs := make(map[string]bool, len(spec.Inputs)+len(spec.State)+len(spec.Derived))
	for _, in := range spec.Inputs {
		knownRefIDs[in.ID] = true
	}
	for _, st := range spec.State {
		knownRefIDs[st.ID] = true
	}
	for _, d := range spec.Derived {
		knownRefIDs[d.ID] = true
	}

	sortedValid := append([]string(nil), validComponentTypes...)
	sort.Strings(sortedValid)
	validList := strings.Join(sortedValid, ", ")

	for idx, comp := range spec.Components {
		labelID := comp.ID
		if labelID == "" {
			labelID = fmt.Sprintf("#%d", idx)
		}

		// 1. Component type check
		if !validComponentTypeSet[comp.Type] {
			diags = append(diags, fmt.Sprintf("component %q has unsupported type %q (valid types: %s)", labelID, comp.Type, validList))
		}

		// 2. Dangling children references
		for _, childID := range comp.Children {
			if _, ok := compByID[childID]; !ok {
				diags = append(diags, fmt.Sprintf("component %q references missing child %q", labelID, childID))
			}
		}

		// 3. data_ref existence check
		if ref := strings.TrimSpace(comp.DataRef); ref != "" {
			switch {
			case strings.HasPrefix(ref, "$state."), strings.HasPrefix(ref, "$inputs."), strings.HasPrefix(ref, "$derived."):
				// Reactive binding ref, not top-level data.
			case strings.HasPrefix(ref, "$data."):
				path := strings.TrimPrefix(ref, "$data.")
				if _, ok := resolveDataPath(spec.Data, path); !ok {
					diags = append(diags, fmt.Sprintf("component %q data_ref %q points to missing key in data", labelID, comp.DataRef))
				}
			case strings.HasPrefix(ref, "data."):
				path := strings.TrimPrefix(ref, "data.")
				_, ok1 := resolveDataPath(spec.Data, path)
				_, ok2 := resolveDataPath(spec.Data, ref)
				if !ok1 && !ok2 {
					diags = append(diags, fmt.Sprintf("component %q data_ref %q points to missing key in data", labelID, comp.DataRef))
				}
			default:
				if len(spec.Data) > 0 && !knownRefIDs[ref] {
					if _, ok := resolveDataPath(spec.Data, ref); !ok {
						diags = append(diags, fmt.Sprintf("component %q data_ref %q points to missing key in data", labelID, comp.DataRef))
					}
				}
			}
		}

		// 4. canvas / overlay geometry checks
		if comp.Type == "canvas" || comp.Type == "overlay" {
			scaleMode := strings.ToLower(strings.TrimSpace(comp.ScaleMode))
			if scaleMode == "" && comp.Props != nil {
				if sm, ok := comp.Props["scale_mode"].(string); ok {
					scaleMode = strings.ToLower(strings.TrimSpace(sm))
				}
			}
			if scaleMode == "quantitative" {
				pw, okW := catalogPositiveFloat(comp.Props, "physical_width")
				ph, okH := catalogPositiveFloat(comp.Props, "physical_height")
				if !okW || !okH || pw <= 0 || ph <= 0 {
					diags = append(diags, fmt.Sprintf("component %q (%s) with scale_mode=\"quantitative\" requires positive physical_width and physical_height in props", labelID, comp.Type))
				}
			}

			var rawShapes []any
			if comp.Props != nil {
				if s, ok := comp.Props["shapes"].([]any); ok {
					rawShapes = s
				}
			}
			if len(rawShapes) == 0 && comp.DataRef != "" {
				path := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(comp.DataRef), "$data."), "data.")
				if raw, ok := resolveDataPath(spec.Data, path); ok {
					if s, sok := raw.([]any); sok {
						rawShapes = s
					}
				}
			}
			for si, item := range rawShapes {
				m, mok := item.(map[string]any)
				if !mok {
					continue
				}
				kind := strings.ToLower(strings.TrimSpace(fmt.Sprint(m["kind"])))
				if !allowedGeometryKinds[kind] {
					diags = append(diags, fmt.Sprintf("component %q (%s) shape[%d] has unsupported kind %q (allowed: rect|circle|ellipse|polygon|line|arrow|polyline|text|scale_bar|leader)", labelID, comp.Type, si, kind))
				}
			}
		}
	}

	return diags
}

// ValidateComposedScene validates a composed InteractiveScene against the real
// production resolvers and returns actionable diagnostics (empty when valid).
func ValidateComposedScene(sc *InteractiveScene) []string {
	if sc == nil {
		return []string{"scene is nil"}
	}
	var diags []string
	for idx, c := range sc.Spec.Components {
		labelID := c.ID
		if labelID == "" {
			labelID = fmt.Sprintf("#%d", idx)
		}
		switch c.Type {
		case "ratio_bar":
			if len(c.Children) == 0 {
				if _, err := ResolveRatioProjection(sc, c); err != nil {
					diags = append(diags, fmt.Sprintf("component %q (ratio_bar): %v; hint: provide bindings.total and bindings.ratio (or child segments with fraction)", labelID, err))
				}
			}
		case "multi_component":
			if _, err := ResolveMultiComponentProjection(sc, c); err != nil {
				diags = append(diags, fmt.Sprintf("component %q (multi_component): %v", labelID, err))
			}
		case "standard_curve":
			if _, err := ResolveStandardCurveProjection(sc, c); err != nil {
				diags = append(diags, fmt.Sprintf("component %q (standard_curve): %v; hint: set data_ref to a data key containing >=2 [{x,y}] calibration points", labelID, err))
			}
		case "allocation_matrix":
			if _, err := ResolveAllocationProjection(sc, c); err != nil {
				diags = append(diags, fmt.Sprintf("component %q (allocation_matrix): %v", labelID, err))
			}
		case "plate":
			if _, err := ResolvePlateProjection(sc, c); err != nil {
				diags = append(diags, fmt.Sprintf("component %q (plate): %v", labelID, err))
			}
		case "timeline":
			if strings.TrimSpace(c.DataRef) != "" {
				if _, err := ResolveTimelineProjection(sc, c); err != nil {
					diags = append(diags, fmt.Sprintf("component %q (timeline): %v", labelID, err))
				}
			}
		case "canvas", "overlay":
			if _, err := ResolveGeometryCanvas(sc, c); err != nil {
				diags = append(diags, fmt.Sprintf("component %q (%s): %v", labelID, c.Type, err))
			}
		case "readout":
			if ref := strings.TrimSpace(c.Bindings["value"]); ref != "" {
				id := ref
				for _, prefix := range []string{"$state.", "$inputs.", "$input.", "$derived.", "$data."} {
					if strings.HasPrefix(id, prefix) {
						id = strings.TrimPrefix(id, prefix)
						break
					}
				}
				found := false
				if _, ok := sc.Inputs[id]; ok {
					found = true
				} else if _, ok := sc.State[id]; ok {
					found = true
				} else {
					for _, d := range sc.Derived {
						if d.ID == id {
							found = true
							break
						}
					}
				}
				if !found {
					if _, ok := resolveDataPath(sc.Spec.Data, id); ok {
						found = true
					}
				}
				if !found {
					diags = append(diags, fmt.Sprintf("component %q (readout): bindings.value %q not found in inputs, state, derived, or data", labelID, ref))
				}
			}
		}
	}
	return diags
}

func catalogPositiveFloat(props map[string]any, key string) (float64, bool) {
	if props == nil {
		return 0, false
	}
	v, ok := props[key]
	if !ok {
		return 0, false
	}
	f, fok := parseAnyFloat(v)
	return f, fok && f > 0
}
