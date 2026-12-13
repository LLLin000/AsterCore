package asterviz

import (
	"math"
	"strings"
	"testing"
)

func TestV23_RatioUnitConversionAndIllegalDilutionRejected(t *testing.T) {
	// 1. Valid unit conversion: 1920 uL -> 1.92 mL
	scOK, err := ComposeInteractiveScene("uL-ratio", []byte(`{
  "id": "uL-ratio",
  "title": "Micro Prep",
  "state": [
    {"id": "v_ul", "label": "Total", "type": "quantity", "value": 1920, "unit": "uL"},
    {"id": "r", "label": "Ratio", "type": "number", "value": 200}
  ],
  "root": "r1",
  "components": [{"id": "r1", "type": "ratio_bar", "bindings": {"total": "$state.v_ul", "ratio": "$state.r"}}]
}`))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	d, err := ResolveRatioProjection(scOK, scOK.Spec.Components[0])
	if err != nil {
		t.Fatalf("expected 1920 uL -> 1.92 mL to succeed, got %v", err)
	}
	if math.Abs(d.TargetVolML-1.92) > 1e-6 || d.StockVolText != "9.6 μL" {
		t.Fatalf("expected 1.92 mL / 9.6 uL, got %+v", d)
	}

	// 2. Non-volume unit ("mg") must fail explicitly
	scBadUnit, _ := ComposeInteractiveScene("bad-unit", []byte(`{
  "id": "bad-unit",
  "state": [{"id": "v_mg", "label": "Mass", "type": "quantity", "value": 50, "unit": "mg"}, {"id": "r", "label": "R", "type": "number", "value": 10}],
  "root": "r1",
  "components": [{"id": "r1", "type": "ratio_bar", "bindings": {"total": "$state.v_mg", "ratio": "$state.r"}}]
}`))
	if _, err := ResolveRatioProjection(scBadUnit, scBadUnit.Spec.Components[0]); err == nil || !strings.Contains(err.Error(), "incompatible unit") {
		t.Fatalf("expected incompatible unit error for mg, got %v", err)
	}

	// 3. Stock > total must fail explicitly (never clamp diluent to 0)
	scOver, _ := ComposeInteractiveScene("over-stock", []byte(`{
  "id": "over-stock",
  "state": [{"id": "tot", "label": "Total", "type": "quantity", "value": 1.0, "unit": "mL"}, {"id": "stk", "label": "Stock", "type": "quantity", "value": 1500, "unit": "uL"}],
  "root": "r1",
  "components": [{"id": "r1", "type": "ratio_bar", "bindings": {"total": "$state.tot", "stock": "$state.stk"}}]
}`))
	if _, err := ResolveRatioProjection(scOver, scOver.Spec.Components[0]); err == nil || !strings.Contains(err.Error(), "exceeds total volume") {
		t.Fatalf("expected stock > total error, got %v", err)
	}

	// 4. Ratio <= 1:1 must fail explicitly
	scBadRatio, _ := ComposeInteractiveScene("bad-ratio", []byte(`{
  "id": "bad-ratio",
  "state": [{"id": "tot", "label": "Total", "type": "quantity", "value": 2.0, "unit": "mL"}, {"id": "r", "label": "R", "type": "number", "value": 0.5}],
  "root": "r1",
  "components": [{"id": "r1", "type": "ratio_bar", "bindings": {"total": "$state.tot", "ratio": "$state.r"}}]
}`))
	if _, err := ResolveRatioProjection(scBadRatio, scBadRatio.Spec.Components[0]); err == nil {
		t.Fatal("expected error for ratio <= 1:1")
	}

	// 5. Multi-constraint failure detection
	scMultiC, err := ComposeInteractiveScene("multi-c", []byte(`{
  "id": "multi-c",
  "state": [{"id": "tot", "label": "Total", "type": "quantity", "value": 4.0, "unit": "mL"}, {"id": "r", "label": "R", "type": "number", "value": 10}],
  "constraints": [
    {"id": "c1", "label": "Fits 5 mL tube", "expr": "tot <= 5 mL"},
    {"id": "c2", "label": "Fits 2 mL tube", "expr": "tot <= 2 mL"}
  ],
  "root": "r1",
  "components": [{"id": "r1", "type": "ratio_bar", "bindings": {"total": "$state.tot", "ratio": "$state.r"}}]
}`))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene multi-c: %v", err)
	}
	dmc, err := ResolveRatioProjection(scMultiC, scMultiC.Spec.Components[0])
	if err != nil {
		t.Fatalf("ResolveRatioProjection multi-c: %v", err)
	}
	if len(dmc.Constraints) != 2 || dmc.AllConstraintsOK {
		t.Fatalf("expected 2 constraints with AllConstraintsOK=false, got %+v", dmc.Constraints)
	}
}

func TestV23_MultiComponentConservationAndStandardCurveHonesty(t *testing.T) {
	// Sum = 0.60 != 1.0 -> must reject
	scBadSum, _ := ComposeInteractiveScene("bad-sum", []byte(`{
  "id": "bad-sum",
  "data": {"parts": [{"name": "A", "fraction": 0.4}, {"name": "B", "fraction": 0.2}]},
  "state": [{"id": "tot", "label": "Tot", "type": "quantity", "value": 5, "unit": "mL"}],
  "root": "mc",
  "components": [{"id": "mc", "type": "multi_component", "data_ref": "$data.parts", "bindings": {"total": "$state.tot"}}]
}`))
	if _, err := ResolveMultiComponentProjection(scBadSum, scBadSum.Spec.Components[0]); err == nil || !strings.Contains(err.Error(), "sum to") {
		t.Fatalf("expected fraction conservation error, got %v", err)
	}

	// Negative fraction -> must reject (never clamp to 0)
	scNeg, _ := ComposeInteractiveScene("neg-frac", []byte(`{
  "id": "neg-frac",
  "data": {"parts": [{"name": "A", "fraction": -0.1}, {"name": "B", "fraction": 1.1}]},
  "state": [{"id": "tot", "label": "Tot", "type": "quantity", "value": 5, "unit": "mL"}],
  "root": "mc",
  "components": [{"id": "mc", "type": "multi_component", "data_ref": "$data.parts", "bindings": {"total": "$state.tot"}}]
}`))
	if _, err := ResolveMultiComponentProjection(scNeg, scNeg.Spec.Components[0]); err == nil {
		t.Fatal("expected error for negative component fraction")
	}

	// Standard curve below blank (signal 0.01 < intercept 0.05) -> negative conc preserved, OutOfRange flagged!
	scCurve, _ := ComposeInteractiveScene("neg-curve", []byte(`{
  "id": "neg-curve",
  "data": {"pts": [{"conc": 0, "signal": 0.05}, {"conc": 100, "signal": 1.05}]},
  "state": [{"id": "obs", "label": "OD", "type": "number", "value": 0.01}],
  "root": "sc",
  "components": [{"id": "sc", "type": "standard_curve", "data_ref": "$data.pts", "bindings": {"unknown": "$state.obs"}, "props": {"x_unit": "μg/mL"}}]
}`))
	cd, err := ResolveStandardCurveProjection(scCurve, scCurve.Spec.Components[0])
	if err != nil {
		t.Fatalf("ResolveStandardCurveProjection: %v", err)
	}
	if cd.UnknownConc >= 0 || !cd.OutOfRange || cd.RangeWarning == "" {
		t.Fatalf("expected preserved negative UnknownConc + OutOfRange warning, got %+v", cd)
	}
}

func TestV23_GeometryAnchorsAndUndoRedo(t *testing.T) {
	sc, err := ComposeInteractiveScene("geom-test", []byte(`{
  "id": "geom-test",
  "data": {
    "shapes": [
      {"id": "layer_a", "kind": "rect", "x": 0.2, "y": 0.3, "w": 0.4, "h": 0.1, "tone": 0},
      {"id": "ann_a", "kind": "leader", "anchor_id": "layer_a", "target_anchor": "right", "x2": 0.8, "y2": 0.25, "label": "Hydrogel 120 μm"}
    ]
  },
  "root": "sheet",
  "components": [
    {"id": "sheet", "type": "manuscript", "children": ["g1"]},
    {"id": "g1", "type": "overlay", "data_ref": "$data.shapes"}
  ]
}`))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	gd, err := ResolveGeometryCanvas(sc, sc.Spec.Components[1])
	if err != nil {
		t.Fatalf("ResolveGeometryCanvas: %v", err)
	}
	if pt, ok := gd.Anchors["layer_a.right"]; !ok || math.Abs(pt[0]-0.6) > 1e-6 || math.Abs(pt[1]-0.35) > 1e-6 {
		t.Fatalf("expected layer_a.right anchor at (0.6, 0.35), got %v (ok=%v)", pt, ok)
	}

	// Undo/Redo round-trip
	if err := sc.AddComponent("sheet", ComponentDecl{ID: "p1", Type: "prose", Label: "Step A"}, -1); err != nil {
		t.Fatalf("AddComponent: %v", err)
	}
	if !sc.CanUndo() || len(sc.Spec.Components) != 3 {
		t.Fatalf("expected 3 components + CanUndo=true, got %d", len(sc.Spec.Components))
	}
	if err := sc.UndoEdit(); err != nil {
		t.Fatalf("UndoEdit: %v", err)
	}
	if len(sc.Spec.Components) != 2 || !sc.CanRedo() {
		t.Fatalf("expected 2 components after undo + CanRedo=true, got %d", len(sc.Spec.Components))
	}
	if err := sc.RedoEdit(); err != nil {
		t.Fatalf("RedoEdit: %v", err)
	}
	if len(sc.Spec.Components) != 3 {
		t.Fatalf("expected 3 components after redo, got %d", len(sc.Spec.Components))
	}
}
