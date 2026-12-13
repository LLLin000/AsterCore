package asterviz

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestRC1_CatalogAndSchemaCoverage(t *testing.T) {
	cat := BuiltinCapabilityCatalog()
	if len(cat.Components) < 35 {
		t.Fatalf("expected >= 35 components in catalog, got %d", len(cat.Components))
	}
	schema := InteractiveSceneJSONSchema()
	props, _ := schema["properties"].(map[string]any)
	for _, key := range []string{"id", "title", "inputs", "state", "data", "derived", "constraints", "root", "components"} {
		if _, ok := props[key]; !ok {
			t.Fatalf("InteractiveSceneJSONSchema missing top-level property %q", key)
		}
	}
	compSchema, _ := props["components"].(map[string]any)
	items, _ := compSchema["items"].(map[string]any)
	cProps, _ := items["properties"].(map[string]any)
	for _, key := range []string{"density", "abstraction", "composition", "data_ref", "bindings", "props", "scale_mode"} {
		if _, ok := cProps[key]; !ok {
			t.Fatalf("component schema missing %q", key)
		}
	}

	if diags := ValidateSceneSpecStrict([]byte(`{"id":"bad","root":"missing","components":[{"id":"c1","type":"unknown_widget"}]}`)); len(diags) < 2 {
		t.Fatalf("expected >= 2 strict diagnostics, got %v", diags)
	}
	if diags := ValidateSceneSpecStrict([]byte(`{"id":"badq","root":"c1","components":[{"id":"c1","type":"canvas","scale_mode":"quantitative","props":{"shapes":[{"kind":"circle","x":10,"y":10,"r":5}]}}]}`)); len(diags) == 0 {
		t.Fatalf("expected diagnostic for quantitative canvas missing physical dimensions")
	}
}

func TestRC1_QuantitativeScaleAndAnchorConsistency(t *testing.T) {
	spec := map[string]any{
		"id":    "zone-quant",
		"title": "Inhibition Zone Quantitative",
		"state": []map[string]any{
			{"id": "zone_diam", "label": "Zone Diameter", "type": "quantity", "value": 22, "unit": "mm"},
		},
		"root": "c1",
		"components": []map[string]any{
			{
				"id":         "c1",
				"type":       "canvas",
				"scale_mode": "quantitative",
				"props": map[string]any{
					"physical_width":  60.0,
					"physical_height": 40.0,
					"physical_unit":   "mm",
					"aspect_ratio":    1.5,
					"shapes": []map[string]any{
						{
							"id":       "halo",
							"kind":     "circle",
							"x":        30.0,
							"y":        20.0,
							"bindings": map[string]string{"r": "zone_diam / 2"},
							"label":    "Zone {{zone_diam}}",
						},
						{
							"id":           "bar",
							"kind":         "scale_bar",
							"x":            5.0,
							"y":            35.0,
							"scale_length": 10.0,
							"label":        "10 mm",
						},
					},
				},
			},
		},
	}
	raw, _ := json.Marshal(spec)
	sc, err := ComposeInteractiveScene("zone-quant", raw)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	data, err := ResolveGeometryCanvas(sc, sc.Spec.Components[0])
	if err != nil {
		t.Fatalf("ResolveGeometryCanvas: %v", err)
	}
	if data.ScaleMode != "quantitative" {
		t.Fatalf("ScaleMode = %q, want quantitative", data.ScaleMode)
	}
	if !strings.Contains(data.Shapes[0].Label, "22") {
		t.Fatalf("expected interpolated label with 22, got %q", data.Shapes[0].Label)
	}

	// Non-square 420x260 canvas: 22 mm diameter / 10 mm scale bar MUST equal 2.2
	vp := data.Viewport(420, 260)
	circle := data.Shapes[0]
	bar := data.Shapes[1]
	diamPx := vp.RadiusPx(circle.R) * 2.0
	barPx := vp.WidthPx(bar.ScaleLength)
	if barPx <= 0 || math.Abs((diamPx/barPx)-2.2) > 1e-6 {
		t.Fatalf("quantitative scale ratio mismatch: diamPx=%v barPx=%v ratio=%v", diamPx, barPx, diamPx/barPx)
	}
	cx, cy := vp.ToPixel(circle.X, circle.Y)
	rad := vp.RadiusPx(circle.R)
	ax, ay, ok := vp.ShapeAnchorPixel(circle, "right")
	if !ok || math.Abs(ax-(cx+rad)) > 1e-6 || math.Abs(ay-cy) > 1e-6 {
		t.Fatalf("quantitative right anchor (%v,%v) != (%v,%v)", ax, ay, cx+rad, cy)
	}

	// Schematic mode on non-square 420x200 canvas: circle anchor must match RadiusPx exactly
	schem := GeometryCanvasData{ScaleMode: "schematic"}
	svp := schem.Viewport(420, 200)
	scirc := GeometryShape{ID: "c", Kind: "circle", X: 0.5, Y: 0.5, R: 0.2}
	scx, scy := svp.ToPixel(scirc.X, scirc.Y)
	srad := svp.RadiusPx(scirc.R)
	sax, say, ok := svp.ShapeAnchorPixel(scirc, "right")
	if !ok || math.Abs(sax-(scx+srad)) > 1e-6 || math.Abs(say-scy) > 1e-6 {
		t.Fatalf("schematic right anchor (%v,%v) != (%v,%v)", sax, say, scx+srad, scy)
	}
}

func TestRC1_LiveGeometryBinding_DataRoundTrip_And_NestedTreeEdit(t *testing.T) {
	spec := map[string]any{
		"id":    "multilayer-live",
		"title": "Multilayer Hydrogel",
		"state": []map[string]any{
			{"id": "gelma_um", "label": "GelMA", "type": "quantity", "value": 120, "unit": "um"},
		},
		"data": map[string]any{
			"shapes": []map[string]any{
				{
					"id":       "gelma",
					"kind":     "rect",
					"x":        0.1,
					"y":        0.1,
					"w":        0.6,
					"bindings": map[string]string{"h": "gelma_um / 500"},
					"label":    "GelMA {{gelma_um}}",
				},
			},
		},
		"root": "root_col",
		"components": []map[string]any{
			{"id": "root_col", "type": "column", "children": []string{"fig"}},
			{"id": "fig", "type": "figure", "children": []string{"c1"}},
			{"id": "c1", "type": "canvas", "data_ref": "shapes"},
		},
	}
	raw, _ := json.Marshal(spec)
	sc, err := ComposeInteractiveScene("multilayer-live", raw)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}

	if err := sc.PatchState("gelma_um", 200); err != nil {
		t.Fatalf("PatchState: %v", err)
	}
	data, err := ResolveGeometryCanvas(sc, sc.Spec.Components[2])
	if err != nil {
		t.Fatalf("ResolveGeometryCanvas: %v", err)
	}
	if math.Abs(data.Shapes[0].H-0.4) > 1e-6 {
		t.Fatalf("expected bound H=0.4 after PatchState(200), got %v", data.Shapes[0].H)
	}
	if !strings.Contains(data.Shapes[0].Label, "200") {
		t.Fatalf("expected updated label with 200, got %q", data.Shapes[0].Label)
	}

	// Lossless Data round-trip through AsterML
	aml, err := sc.CompileToAsterML()
	if err != nil {
		t.Fatalf("CompileToAsterML: %v", err)
	}
	restored, err := ParseInteractiveSceneFromAsterML(aml)
	if err != nil {
		t.Fatalf("ParseInteractiveSceneFromAsterML: %v\n%s", err, aml)
	}
	if _, ok := restored.Spec.Data["shapes"]; !ok {
		t.Fatalf("expected Data['shapes'] preserved after AsterML round-trip:\n%s", aml)
	}

	// Nested ParentOf + UpdateComponent + Undo/Redo
	pid, idx, cnt, ok := sc.ParentOf("c1")
	if !ok || pid != "fig" || idx != 0 || cnt != 1 {
		t.Fatalf("ParentOf(c1) = (%q, %d, %d, %v), want (fig, 0, 1, true)", pid, idx, cnt, ok)
	}
	if err := sc.UpdateComponent("c1", func(c *ComponentDecl) { c.Label = "Edited Layer Canvas" }); err != nil {
		t.Fatalf("UpdateComponent: %v", err)
	}
	if sc.Spec.Components[2].Label != "Edited Layer Canvas" {
		t.Fatalf("UpdateComponent did not apply")
	}
	if err := sc.UndoEdit(); err != nil || sc.Spec.Components[2].Label != "" {
		t.Fatalf("UndoEdit failed: err=%v label=%q", err, sc.Spec.Components[2].Label)
	}
	if err := sc.RedoEdit(); err != nil || sc.Spec.Components[2].Label != "Edited Layer Canvas" {
		t.Fatalf("RedoEdit failed: err=%v label=%q", err, sc.Spec.Components[2].Label)
	}
}

func TestValidateComposedScene(t *testing.T) {
	// 1. Missing ratio_bar "total" binding
	badRatioSpec := []byte(`{
		"id": "bad-ratio",
		"state": [{"id": "frac", "label": "Frac", "type": "number", "value": 0.25}],
		"root": "rb1",
		"components": [
			{"id": "rb1", "type": "ratio_bar", "bindings": {"ratio": "$state.frac"}}
		]
	}`)
	scRatio, err := ComposeInteractiveScene("bad-ratio", badRatioSpec)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene bad-ratio: %v", err)
	}
	diags := ValidateComposedScene(scRatio)
	if len(diags) == 0 || !strings.Contains(diags[0], "ratio_bar") || !strings.Contains(diags[0], "bindings.total") {
		t.Fatalf("expected ratio_bar diagnostic with hint, got %v", diags)
	}

	// 2. Missing standard_curve points
	badCurveSpec := []byte(`{
		"id": "bad-curve",
		"data": {"pts": [{"x": 1.0, "y": 2.0}]},
		"root": "sc1",
		"components": [
			{"id": "sc1", "type": "standard_curve", "data_ref": "$data.pts"}
		]
	}`)
	scCurve, err := ComposeInteractiveScene("bad-curve", badCurveSpec)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene bad-curve: %v", err)
	}
	diags = ValidateComposedScene(scCurve)
	if len(diags) == 0 || !strings.Contains(diags[0], "standard_curve") || !strings.Contains(diags[0], "calibration points") {
		t.Fatalf("expected standard_curve diagnostic with hint, got %v", diags)
	}

	// 3. Missing readout binding
	badReadoutSpec := []byte(`{
		"id": "bad-readout",
		"state": [{"id": "vol", "label": "Volume", "type": "quantity", "value": 10}],
		"root": "ro1",
		"components": [
			{"id": "ro1", "type": "readout", "bindings": {"value": "$derived.missing_val"}}
		]
	}`)
	scReadout, err := ComposeInteractiveScene("bad-readout", badReadoutSpec)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene bad-readout: %v", err)
	}
	diags = ValidateComposedScene(scReadout)
	if len(diags) == 0 || !strings.Contains(diags[0], "readout") || !strings.Contains(diags[0], "missing_val") {
		t.Fatalf("expected readout diagnostic, got %v", diags)
	}

	// 4. Valid composed scene passes with zero diagnostics
	validSpec := []byte(`{
		"id": "valid-composed",
		"inputs": [{"id": "total_vol", "label": "Total", "value": 100, "unit": "mL"}],
		"state": [{"id": "ratio_f", "label": "Ratio", "type": "number", "value": 10}],
		"derived": [{"id": "d_part", "label": "Part", "expr": "total_vol / ratio_f", "unit": "mL"}],
		"data": {
			"curve": [{"conc": 0, "signal": 0.05}, {"conc": 50, "signal": 0.55}, {"conc": 100, "signal": 1.05}],
			"shapes": [{"id": "r1", "kind": "rect", "x": 0.1, "y": 0.1, "w": 0.5, "h": 0.5}]
		},
		"root": "col",
		"components": [
			{"id": "col", "type": "column", "children": ["rb", "sc", "ro", "cv"]},
			{"id": "rb", "type": "ratio_bar", "bindings": {"total": "$inputs.total_vol", "ratio": "$state.ratio_f"}},
			{"id": "sc", "type": "standard_curve", "data_ref": "$data.curve"},
			{"id": "ro", "type": "readout", "bindings": {"value": "$derived.d_part"}},
			{"id": "cv", "type": "canvas", "data_ref": "shapes"}
		]
	}`)
	scValid, err := ComposeInteractiveScene("valid-composed", validSpec)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene valid-composed: %v", err)
	}
	if diags := ValidateComposedScene(scValid); len(diags) != 0 {
		t.Fatalf("expected 0 diagnostics for valid scene, got %v", diags)
	}
}
