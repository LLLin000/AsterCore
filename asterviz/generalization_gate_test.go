package asterviz

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestGeneralizationGate_Unseen5ComponentRandomizedIDs(t *testing.T) {
	spec := `{
  "id": "unseen-lysis-x91",
  "title": "Custom RIPA Lysis Mix",
  "data": {
    "d_m72": [
      {"id": "p1", "name": "TRIS-HCl pH 7.4", "stock": "1 M → 50 mM", "fraction": 0.05, "tone": 0},
      {"id": "p2", "name": "NaCl", "stock": "5 M → 150 mM", "fraction": 0.03, "tone": 1},
      {"id": "p3", "name": "EDTA", "stock": "0.5 M → 1 mM", "fraction": 0.002, "tone": 2},
      {"id": "p4", "name": "NP-40", "stock": "10% → 1%", "fraction": 0.10, "tone": 0},
      {"id": "p5", "name": "Glycerol + H2O", "stock": "Balance", "fraction": 0.818, "tone": 3, "solvent": true}
    ]
  },
  "state": [
    {"id": "v_x91", "label": "Total", "type": "quantity", "value": 10.0, "unit": "mL", "min": 2.0, "max": 50.0, "step": 2.0}
  ],
  "root": "mc_root",
  "components": [
    {
      "id": "mc_root",
      "type": "multi_component",
      "data_ref": "$data.d_m72",
      "bindings": {"total": "$state.v_x91"}
    }
  ]
}`
	sc, err := ComposeInteractiveScene("unseen-lysis-x91", []byte(spec))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	dec := ResolveComponentProjection(sc.Spec.Components[0], 960, UserProjectionPrefs{}, 1, 0)
	if dec.Family != VisualMultiComponent {
		t.Fatalf("expected VisualMultiComponent from explicit comp.Type, got %q", dec.Family)
	}
	data, err := ResolveMultiComponentProjection(sc, sc.Spec.Components[0])
	if err != nil {
		t.Fatalf("ResolveMultiComponentProjection: %v", err)
	}
	if len(data.Items) != 5 {
		t.Fatalf("expected 5 unseen components, got %d", len(data.Items))
	}
	for _, it := range data.Items {
		if strings.Contains(it.Name, "PBS") || strings.Contains(it.Name, "BSA") || strings.Contains(it.Name, "Triton") {
			t.Fatalf("hardcoded reagent leaked into unseen buffer: %+v", it)
		}
	}
	if !data.Items[2].IsTrace || data.Items[2].VolumeText != "20.0 μL" {
		t.Fatalf("expected EDTA 0.20%% trace = 20.0 μL, got %+v", data.Items[2])
	}
}

func TestGeneralizationGate_IrregularClinicalPlate(t *testing.T) {
	spec := `{
  "id": "unseen-clinical-plate",
  "title": "Patient Serum ELISA",
  "data": {
    "wells": [
      {"well": "A1", "group": "Cohort A", "sample": "PT-042", "tone": 0},
      {"well": "A2", "group": "Cohort A", "sample": "PT-042", "tone": 0},
      {"well": "A3", "group": "Cohort A", "sample": "PT-042", "tone": 0},
      {"well": "B1", "group": "Cohort B", "sample": "PT-089", "tone": 2},
      {"well": "B2", "group": "Cohort B", "sample": "PT-089", "tone": 2},
      {"well": "B3", "group": "Cohort B", "sample": "PT-089", "tone": 2},
      {"well": "B4", "group": "Cohort B", "sample": "PT-089", "tone": 2},
      {"well": "B5", "group": "Cohort B", "sample": "PT-089", "tone": 2},
      {"well": "H11", "group": "Blank", "sample": "BLK-1", "tone": 1},
      {"well": "H12", "group": "Blank", "sample": "BLK-2", "tone": 1}
    ]
  },
  "state": [
    {"id": "w_pick", "label": "Well", "type": "selection", "value": "B4", "ephemeral": true}
  ],
  "root": "p_root",
  "components": [
    {
      "id": "p_root",
      "type": "plate",
      "data_ref": "$data.wells",
      "bindings": {"selected_well": "$state.w_pick"}
    }
  ]
}`
	sc, err := ComposeInteractiveScene("unseen-clinical-plate", []byte(spec))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	data, err := ResolvePlateProjection(sc, sc.Spec.Components[0])
	if err != nil {
		t.Fatalf("ResolvePlateProjection: %v", err)
	}
	if data.OccupiedWells != 10 || len(data.Groups) != 3 {
		t.Fatalf("expected 10 irregular wells across 3 groups, got %d wells / %d groups", data.OccupiedWells, len(data.Groups))
	}
	if data.SelectedSummary != "Selected B4 · PT-089 · Cohort B" {
		t.Fatalf("unexpected irregular well summary: %q", data.SelectedSummary)
	}
	for _, g := range data.Groups {
		if g.Label == "Ctrl" || g.Label == "Low" || g.Label == "Mid" || g.Label == "High" {
			t.Fatalf("hardcoded group leaked: %+v", g)
		}
	}
}

func TestGeneralizationGate_UserSuppliedFluorescenceCurve(t *testing.T) {
	spec := `{
  "id": "unseen-rfu-curve",
  "title": "Cytokine Fluorescence Assay",
  "data": {
    "pts": [
      {"conc": 0.1, "signal": 120},
      {"conc": 1.0, "signal": 210},
      {"conc": 10.0, "signal": 1100},
      {"conc": 50.0, "signal": 4850},
      {"conc": 100.0, "signal": 9400}
    ]
  },
  "state": [
    {"id": "rfu_obs", "label": "Sample RFU", "type": "number", "value": 2950, "min": 100, "max": 9500, "step": 250}
  ],
  "root": "c_root",
  "components": [
    {
      "id": "c_root",
      "type": "standard_curve",
      "data_ref": "$data.pts",
      "bindings": {"unknown": "$state.rfu_obs"},
      "props": {"x_label": "Cytokine (ng/mL)", "y_label": "RFU", "x_unit": "ng/mL"}
    }
  ]
}`
	sc, err := ComposeInteractiveScene("unseen-rfu-curve", []byte(spec))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	data, err := ResolveStandardCurveProjection(sc, sc.Spec.Components[0])
	if err != nil {
		t.Fatalf("ResolveStandardCurveProjection: %v", err)
	}
	if data.R2 < 0.999 || math.Abs(data.UnknownConc-30.3) > 1.5 {
		t.Fatalf("expected real RFU OLS fit (~30.3 ng/mL, R2>=0.999), got conc=%.2f r2=%.5f", data.UnknownConc, data.R2)
	}
}

func TestGeneralizationGate_MissingDataHonesty(t *testing.T) {
	emptyScene, _ := ComposeInteractiveScene("empty", []byte(`{"id":"empty","title":"Empty"}`))
	if _, err := ResolveRatioProjection(emptyScene, ComponentDecl{Type: "ratio_bar"}); err == nil {
		t.Fatal("expected error for missing ratio_bar bindings")
	}
	if _, err := ResolveMultiComponentProjection(emptyScene, ComponentDecl{Type: "multi_component"}); err == nil {
		t.Fatal("expected error for missing multi_component data_ref")
	}
	if _, err := ResolvePlateProjection(emptyScene, ComponentDecl{Type: "plate"}); err == nil {
		t.Fatal("expected error for missing plate data")
	}
	if _, err := ResolveStandardCurveProjection(emptyScene, ComponentDecl{Type: "standard_curve"}); err == nil {
		t.Fatal("expected error for missing standard_curve points")
	}
	if _, err := ResolveTimelineProjection(emptyScene, ComponentDecl{Type: "timeline"}); err == nil {
		t.Fatal("expected error for missing timeline data_ref")
	}
}

func TestGeneralizationGate_HumanTreeEditingAndTimelineMath(t *testing.T) {
	sc := NewDilutionGalleryScene()
	// Wrap root in a column so we can add, move, rebind, and snapshot round-trip.
	sc.Spec.Components = append(sc.Spec.Components, ComponentDecl{
		ID:       "doc_root",
		Type:     "manuscript",
		Children: []string{"ratio_root"},
	})
	sc.Spec.Root = "doc_root"

	if err := sc.AddComponent("doc_root", ComponentDecl{ID: "note_1", Type: "prose", Label: "Keep cold"}, 0); err != nil {
		t.Fatalf("AddComponent: %v", err)
	}
	if err := sc.SetComponentPresentation("ratio_root", DensityCompact, AbstractionAbstract, WidthIntrinsic); err != nil {
		t.Fatalf("SetComponentPresentation: %v", err)
	}
	if err := sc.MoveComponent("note_1", "doc_root", 1); err != nil {
		t.Fatalf("MoveComponent: %v", err)
	}
	if err := sc.RebindComponent("ratio_root", map[string]string{"total": "$state.target_vol", "ratio": "$state.ratio_denom"}, ""); err != nil {
		t.Fatalf("RebindComponent: %v", err)
	}

	raw, err := sc.SnapshotJSON()
	if err != nil {
		t.Fatalf("SnapshotJSON: %v", err)
	}
	var snapCheck map[string]any
	if err := json.Unmarshal(raw, &snapCheck); err != nil || snapCheck["data"] == nil {
		t.Fatalf("expected data field preserved in SnapshotJSON, got %s", string(raw))
	}

	if err := sc.RemoveComponent("note_1"); err != nil {
		t.Fatalf("RemoveComponent: %v", err)
	}

	// Exact timeline arithmetic: 60 + 720 + 90 = 870 min = 14.5 h total
	tl := DefaultStainingTimeline()
	if tl.TotalMinutes != 870 || tl.TotalDurationText != "14.5 h total" {
		t.Fatalf("expected exact 870 min / 14.5 h total, got %.0f / %q", tl.TotalMinutes, tl.TotalDurationText)
	}
}
