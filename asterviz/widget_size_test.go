package asterviz

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWidgetSizeMappingAndNodeProjection(t *testing.T) {
	if SizeInline.ToDensity() != DensityMicro || SizeSmall.ToDensity() != DensityCompact ||
		SizeMedium.ToDensity() != DensityBody || SizeLarge.ToDensity() != DensityOperate {
		t.Fatal("WidgetSize -> DensityLevel mapping mismatch")
	}
	if WidgetSizeFromDensity(DensityMicro) != SizeInline || WidgetSizeFromDensity(DensityCompact) != SizeSmall ||
		WidgetSizeFromDensity(DensityBody) != SizeMedium || WidgetSizeFromDensity(DensityOperate) != SizeLarge {
		t.Fatal("DensityLevel -> WidgetSize mapping mismatch")
	}
	if NormalizeWidgetSize("LARGE") != SizeLarge || NormalizeWidgetSize("unknown") != SizeMedium {
		t.Fatal("NormalizeWidgetSize mismatch")
	}

	visFalse := false
	nodes := []DeclarativeNode{
		{ID: "p1", Kind: "vessel", Role: "primary", Label: "P1"},
		{ID: "p2", Kind: "vessel", Role: "primary", Label: "P2"},
		{ID: "p3", Kind: "vessel", Role: "primary", Label: "P3"},
		{ID: "s1", Kind: "readout", Role: "secondary", Label: "S1"},
		{ID: "d1", Kind: "chart", Role: "supporting", Label: "D1"},
		{ID: "hidden", Kind: "readout", Role: "primary", Label: "Hidden", Visible: &visFalse},
	}

	if got := ProjectNodesForSize(nodes, SizeInline); len(got) != 2 || got[0].ID != "p1" || got[1].ID != "p2" {
		t.Fatalf("inline projection = %+v", got)
	}
	if got := ProjectNodesForSize(nodes, SizeSmall); len(got) != 3 {
		t.Fatalf("small projection len = %d, want 3", len(got))
	}
	if got := ProjectNodesForSize(nodes, SizeMedium); len(got) != 4 {
		t.Fatalf("medium projection len = %d, want 4", len(got))
	}
	if got := ProjectNodesForSize(nodes, SizeLarge); len(got) != 5 {
		t.Fatalf("large projection len = %d, want 5 (hidden filtered)", len(got))
	}
}

func TestAtomicPatchRollback_GenericBindings_AndSnapshotRoundTrip(t *testing.T) {
	spec := `{
  "id": "unify-test",
  "title": "Unify Test",
  "size": "small",
  "inputs": [
    {"id": "vol", "label": "Volume", "value": 2, "unit": "mL", "min": 1, "max": 10, "step": 1}
  ],
  "derived": [
    {"id": "total", "label": "Total", "expr": "vol * 2", "unit": "mL"}
  ],
  "constraints": [
    {"id": "cap", "label": "Under 15 mL", "expr": "total <= 15 mL", "severity": "warning"}
  ],
  "nodes": [
    {
      "id": "tube",
      "kind": "vessel",
      "part_id": "falcon_15ml",
      "role": "primary",
      "label": "Master Mix",
      "bind": "total",
      "bindings": {
        "fill_frac": "total / 15 mL",
        "visible": "total > 0 mL",
        "sublabel": "total"
      }
    }
  ],
  "transfers": [
    {"id": "t1", "from_node": "tube", "from_anchor": "mouth", "to_node": "tube", "to_anchor": "bottom", "label": "4 mL"}
  ],
  "annotations": [
    {"id": "a1", "target_node": "tube", "anchor": "mouth", "text": "Keep on ice"}
  ]
}`
	sc, err := ComposeInteractiveScene("unify-test", []byte(spec))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	if sc.Revision != 1 || sc.Spec.WidgetSize != SizeSmall {
		t.Fatalf("unexpected rev=%d size=%s", sc.Revision, sc.Spec.WidgetSize)
	}
	if sc.Nodes[0].Visible == nil || !*sc.Nodes[0].Visible {
		t.Fatal("expected visible=true from binding")
	}
	if sc.Nodes[0].FillFrac < 0.25 || sc.Nodes[0].FillFrac > 0.28 {
		t.Fatalf("expected fill_frac ~0.267, got %v", sc.Nodes[0].FillFrac)
	}

	// Inject an invalid derived expression and ensure PatchInput rolls back atomically.
	sc.Spec.Derived = append(sc.Spec.Derived, DerivedDecl{ID: "bad", Label: "Bad", Expr: "vol + 5 mg"})
	if err := sc.PatchInput("vol", 5); err == nil {
		t.Fatal("expected PatchInput to fail on bad derived expr")
	}
	if sc.Inputs["vol"].Value != 2 || sc.Revision != 1 || len(sc.Derived) != 1 {
		t.Fatalf("expected atomic rollback on failed PatchInput, got val=%v rev=%d derived=%d",
			sc.Inputs["vol"].Value, sc.Revision, len(sc.Derived))
	}

	// Remove bad derived, patch valid input, and verify SnapshotJSON recomposes losslessly.
	sc.Spec.Derived = sc.Spec.Derived[:1]
	if err := sc.PatchInput("vol", 5); err != nil {
		t.Fatalf("valid PatchInput: %v", err)
	}
	if sc.Revision != 2 {
		t.Fatalf("expected Revision=2, got %d", sc.Revision)
	}
	snap, err := sc.SnapshotJSON()
	if err != nil {
		t.Fatalf("SnapshotJSON: %v", err)
	}
	var snapCheck map[string]any
	if err := json.Unmarshal(snap, &snapCheck); err != nil {
		t.Fatal(err)
	}
	recomposed, err := ComposeInteractiveScene("unify-test", snap)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene from SnapshotJSON: %v", err)
	}
	if recomposed.Inputs["vol"].Value != 5 || recomposed.Derived[0].Formatted != "10 mL" || len(recomposed.Spec.Transfers) != 1 {
		t.Fatalf("recomposed mismatch: %+v", recomposed)
	}

	// CompileToAsterML round-trip preserves size & bindings
	aml, err := sc.CompileToAsterML()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(aml, `size: "small"`) || !strings.Contains(aml, "fill_frac:") {
		t.Fatalf("CompileToAsterML missing size/bindings:\n%s", aml)
	}
	round, err := ParseInteractiveSceneFromAsterML(aml)
	if err != nil {
		t.Fatalf("ParseInteractiveSceneFromAsterML: %v", err)
	}
	if round.Spec.WidgetSize != SizeSmall || round.Nodes[0].Bindings["fill_frac"] == "" {
		t.Fatalf("round-trip lost size or bindings: %+v", round.Spec)
	}

	// ToSceneSpec + BuildSceneRuntime produces asymmetric layout bounds & annotations
	specRuntime := sc.ToSceneSpec(SizeMedium)
	rt := BuildSceneRuntime(specRuntime, Rect{X: 0, Y: 0, W: 560, H: 220}, false)
	if len(rt.NodeBounds) == 0 || len(rt.ResolvedAnnotations) != 1 || len(rt.Spec.Transfers) != 1 {
		t.Fatalf("unexpected BuildSceneRuntime output: bounds=%d anns=%d transfers=%d",
			len(rt.NodeBounds), len(rt.ResolvedAnnotations), len(rt.Spec.Transfers))
	}
}
