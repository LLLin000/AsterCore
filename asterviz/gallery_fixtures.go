package asterviz

// Gallery & Demo Fixtures — strictly separated from production projection resolvers.
// Every fixture supplies explicit Data, State, and Composition Tree declarations.

// NewDilutionGalleryScene creates the 1.92 mL @ 1:200 Antibody Master Mix scene
// using an explicit Composition Tree + DataRef/Bindings.
func NewDilutionGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-ab-dilution",
  "title": "Antibody master mix",
  "data": {
    "structure": "single_dilution",
    "stock_label": "Ab stock",
    "diluent_label": "Diluent",
    "total_label": "Target total"
  },
  "state": [
    {"id": "target_vol", "label": "Target volume", "type": "quantity", "value": 1.92, "unit": "mL", "min": 0.48, "max": 5.0, "step": 0.24},
    {"id": "ratio_denom", "label": "Dilution ratio", "type": "enum", "value": "200", "options": ["100", "200", "500"]}
  ],
  "derived": [
    {"id": "stock_vol", "label": "Ab stock", "expr": "target_vol / ratio_denom", "unit": "uL"},
    {"id": "diluent_vol", "label": "Diluent", "expr": "target_vol - (target_vol / ratio_denom)", "unit": "uL"}
  ],
  "constraints": [
    {"id": "tube_cap", "label": "Fits 5 mL tube", "expr": "target_vol <= 5 mL", "severity": "warning"}
  ],
  "root": "ratio_root",
  "components": [
    {
      "id": "ratio_root",
      "type": "ratio_bar",
      "label": "Antibody master mix",
      "role": "primary",
      "bindings": {
        "total": "$state.target_vol",
        "ratio": "$state.ratio_denom",
        "stock_label": "$data.stock_label",
        "diluent_label": "$data.diluent_label",
        "total_label": "$data.total_label"
      }
    }
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-ab-dilution", []byte(spec))
	return sc
}

// NewAllocationGalleryScene creates the 6 samples × 2 markers + 1 ctrl/marker scene.
func NewAllocationGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-sample-alloc",
  "title": "Sample & marker allocation",
  "data": {
    "structure": "aligned_matrix"
  },
  "state": [
    {"id": "sample_count", "label": "Samples", "type": "number", "value": 6, "min": 2, "max": 12, "step": 1},
    {"id": "marker_count", "label": "Markers", "type": "number", "value": 2, "min": 1, "max": 3, "step": 1},
    {"id": "include_control", "label": "Control per marker", "type": "bool", "value": true},
    {"id": "selected_sample", "label": "Selected sample", "type": "selection", "value": "S01", "ephemeral": true}
  ],
  "derived": [
    {"id": "assay_slides", "label": "Assay slides", "expr": "sample_count * marker_count", "unit": ""},
    {"id": "ctrl_slides", "label": "Control slides", "expr": "include_control ? marker_count : 0", "unit": ""},
    {"id": "total_slides", "label": "Total slides", "expr": "assay_slides + ctrl_slides", "unit": ""}
  ],
  "root": "alloc_root",
  "components": [
    {
      "id": "alloc_root",
      "type": "allocation_matrix",
      "label": "Sample & marker allocation",
      "role": "primary",
      "bindings": {
        "sample_count": "$state.sample_count",
        "marker_count": "$state.marker_count",
        "include_control": "$state.include_control",
        "selected_sample": "$state.selected_sample"
      }
    }
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-sample-alloc", []byte(spec))
	return sc
}

// NewMultiComponentGalleryScene creates a 4-component buffer mix fixture.
func NewMultiComponentGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-multicomp-mix",
  "title": "Blocking & permeabilization buffer",
  "data": {
    "structure": "multi_component",
    "parts": [
      {"id": "buf", "name": "10× PBS Buffer", "stock": "10× stock → 1×", "fraction": 0.10, "tone": 0},
      {"id": "bsa", "name": "BSA 10%", "stock": "10% → 0.5%", "fraction": 0.05, "tone": 1},
      {"id": "triton", "name": "Triton X-100 10%", "stock": "10% → 0.05%", "fraction": 0.005, "tone": 2},
      {"id": "water", "name": "ddH₂O", "stock": "Solvent balance", "fraction": 0.845, "tone": 3, "solvent": true}
    ]
  },
  "state": [
    {"id": "multi_total_vol", "label": "Total volume", "type": "quantity", "value": 5.0, "unit": "mL", "min": 1.0, "max": 20.0, "step": 1.0}
  ],
  "root": "multi_root",
  "components": [
    {
      "id": "multi_root",
      "type": "multi_component",
      "label": "Blocking & permeabilization buffer",
      "role": "primary",
      "data_ref": "$data.parts",
      "bindings": {"total": "$state.multi_total_vol"}
    }
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-multicomp-mix", []byte(spec))
	return sc
}

// NewDilutionLadderGalleryScene creates a 2× / 6-step serial dilution fixture.
func NewDilutionLadderGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-serial-ladder",
  "title": "Serial dilution ladder",
  "data": {
    "structure": "serial_dilution"
  },
  "state": [
    {"id": "fold_factor", "label": "Fold factor", "type": "enum", "value": "2", "options": ["2", "5", "10"]},
    {"id": "ladder_steps", "label": "Steps", "type": "number", "value": 6, "min": 4, "max": 8, "step": 1}
  ],
  "root": "ladder_root",
  "components": [
    {
      "id": "ladder_root",
      "type": "ladder",
      "label": "Serial dilution ladder",
      "role": "primary",
      "bindings": {
        "fold": "$state.fold_factor",
        "steps": "$state.ladder_steps"
      },
      "props": {
        "start_conc": 100.0,
        "unit": "μM",
        "transfer_ul": 100.0
      }
    }
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-serial-ladder", []byte(spec))
	return sc
}

// NewPlateGalleryScene creates a 96-well assay plate fixture.
func NewPlateGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-plate-96",
  "title": "96-well assay layout",
  "data": {
    "structure": "plate_space",
    "groups": ["Ctrl", "Low", "Mid", "High"]
  },
  "state": [
    {"id": "plate_replicates", "label": "Replicates / group", "type": "number", "value": 4, "min": 2, "max": 12, "step": 1},
    {"id": "selected_well", "label": "Selected well", "type": "selection", "value": "A1", "ephemeral": true}
  ],
  "root": "plate_root",
  "components": [
    {
      "id": "plate_root",
      "type": "plate",
      "label": "96-well assay layout",
      "role": "primary",
      "width_mode": "intrinsic",
      "max_width": 440,
      "bindings": {
        "groups": "$data.groups",
        "replicates": "$state.plate_replicates",
        "selected_well": "$state.selected_well"
      }
    }
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-plate-96", []byte(spec))
	return sc
}

// NewStandardCurveGalleryScene creates a BCA standard curve fixture.
func NewStandardCurveGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-std-curve",
  "title": "BCA protein standard curve",
  "data": {
    "structure": "standard_curve",
    "x_label": "Concentration (μg/mL)",
    "y_label": "OD562",
    "x_unit": "μg/mL",
    "points": [
      {"conc": 0, "signal": 0.042},
      {"conc": 125, "signal": 0.168},
      {"conc": 250, "signal": 0.295},
      {"conc": 500, "signal": 0.542},
      {"conc": 750, "signal": 0.785},
      {"conc": 1000, "signal": 1.032}
    ]
  },
  "state": [
    {"id": "unknown_od", "label": "Unknown OD562", "type": "number", "value": 0.48, "min": 0.08, "max": 1.15, "step": 0.05}
  ],
  "root": "curve_root",
  "components": [
    {
      "id": "curve_root",
      "type": "standard_curve",
      "label": "BCA protein standard curve",
      "role": "primary",
      "data_ref": "$data.points",
      "bindings": {
        "unknown": "$state.unknown_od",
        "x_label": "$data.x_label",
        "y_label": "$data.y_label",
        "x_unit": "$data.x_unit"
      }
    }
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-std-curve", []byte(spec))
	return sc
}

// DefaultStainingTimeline returns the staining timeline fixture with exact computed 14.5 h total.
func DefaultStainingTimeline() TimelineStripData {
	ms := []TimelineMilestone{
		{Label: "Blocking", DurationMin: 60, DurationText: "60 min", Note: "RT · 5% BSA", Active: true},
		{Label: "Primary Ab", DurationMin: 720, DurationText: "12 h", Note: "4 °C · humidified", Active: true},
		{Label: "Wash + 2° Ab", DurationMin: 90, DurationText: "90 min", Note: "Protect from light", Active: false},
	}
	d, _ := finalizeTimeline("Timing", "order", ms)
	return d
}
