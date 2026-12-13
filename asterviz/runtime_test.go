package asterviz

import (
	"fmt"
	"strings"
	"testing"
)

func interactiveTestJSON() []byte {
	le := string(rune(60)) + "="
	return []byte(fmt.Sprintf(`{
  "version": "asterviz/v1",
  "id": "interactive_demo",
  "title": "Interactive Prep",
  "precision": "proportional",
  "groups": ["prep"],
  "nodes": [
    {"id": "total_node", "kind": "readout", "primitive": "distribution", "role": "primary", "label": "Total prep", "bind": "total_prep", "unit": "mL", "value_label": "0 mL"}
  ],
  "inputs": [
    {"id": "replicates", "label": "Replicates", "value": 4, "unit": "", "min": 1, "max": 10, "step": 1},
    {"id": "vol_per_well", "label": "Per well", "value": 100, "unit": "uL"}
  ],
  "derived": [
    {"id": "total_prep", "label": "Total prep", "expr": "replicates * vol_per_well * (1 + 20%%)", "unit": "mL"}
  ],
  "constraints": [
    {"id": "fits_vial", "label": "Fits vial", "expr": "total_prep %s 0.5 mL", "severity": "warning"}
  ]
}`, le))
}

func TestComposeInteractiveScene(t *testing.T) {
	s, err := ComposeInteractiveScene("interactive_demo", interactiveTestJSON())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Derived) != 1 || s.Derived[0].Formatted != "0.48 mL" {
		t.Fatalf("derived %+v", s.Derived)
	}
	if len(s.Nodes) != 1 || s.Nodes[0].ValueLabel != "0.48 mL" {
		t.Fatalf("nodes %+v", s.Nodes)
	}
	if len(s.Warnings) != 0 {
		t.Fatalf("warnings %v", s.Warnings)
	}
}
func TestPatchInputInteractive(t *testing.T) {
	s, err := ComposeInteractiveScene("interactive_demo", interactiveTestJSON())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PatchInput("replicates", 5); err != nil {
		t.Fatal(err)
	}
	if s.Derived[0].Formatted != "0.6 mL" {
		t.Fatalf("derived %q", s.Derived[0].Formatted)
	}
	if len(s.Warnings) == 0 {
		t.Fatal("expected warning after exceeding constraint")
	}
	if s.Nodes[0].ValueLabel != "0.6 mL" {
		t.Fatalf("node %q", s.Nodes[0].ValueLabel)
	}
	if err := s.PatchInput("missing", 1); err == nil {
		t.Fatal("expected not-found error")
	}
}
func TestCompileToAsterMLPreservesExprAndValue(t *testing.T) {
	s, err := ComposeInteractiveScene("interactive_demo", interactiveTestJSON())
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.CompileToAsterML()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "replicates * vol_per_well * (1 + 20%)") {
		t.Fatalf("expr missing:\n%s", out)
	}
	if !strings.Contains(out, "0.48 mL") {
		t.Fatalf("value missing:\n%s", out)
	}
	snap, err := s.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(snap), "astercore/asterviz") {
		t.Fatalf("snapshot missing engine:\n%s", snap)
	}
}
func TestComposeInvalidFormula(t *testing.T) {
	bad := []byte(`{"id":"bad_scene","title":"Bad","inputs":[{"id":"x","label":"X","value":1,"unit":"mL"}],"derived":[{"id":"y","label":"Y","expr":"x + 5 mg","unit":"mL"}]}`)
	if _, err := ComposeInteractiveScene("bad_scene", bad); err == nil {
		t.Fatal("expected dimensional mismatch error")
	}
	bad2 := []byte(`{"id":"bad_scene","title":"Bad","derived":[{"id":"y","label":"Y","expr":"nosuch + 1","unit":""}]}`)
	if _, err := ComposeInteractiveScene("bad_scene", bad2); err == nil {
		t.Fatal("expected invalid formula error")
	}
}

func TestInteractiveSceneLosslessRoundTrip(t *testing.T) {
	richJSON := []byte(`{
		"id": "rich_if_prep",
		"title": "IF Master Mix",
		"precision": "calibrated",
		"summary_note": "4 groups with 20% overage",
		"groups": ["Ctrl", "Treat"],
		"inputs": [
			{"id": "replicates", "label": "Replicates", "value": 3, "unit": "", "min": 1, "max": 24, "step": 1},
			{"id": "vol", "label": "Well Vol", "value": 100, "unit": "uL", "min": 10, "max": 500, "step": 10}
		],
		"derived": [
			{"id": "total_prep", "label": "Total Prep", "expr": "2 * replicates * vol * 1.2", "display_unit": "mL"}
		],
		"constraints": [
			{"id": "cap", "label": "Fits 2 mL Tube", "expr": "total_prep <= 2 mL", "severity": "warning"}
		],
		"nodes": [
			{"id": "tube1", "kind": "vessel", "primitive": "container", "part_id": "falcon_15ml", "role": "primary", "label": "Master Mix", "bind": "total_prep", "fill_frac": 0.4},
			{"id": "pip1", "kind": "pipette", "role": "secondary", "label": "P1000"}
		],
		"transfers": [
			{"id": "tr1", "from_node": "tube1", "from_anchor": "mouth", "to_node": "pip1", "to_anchor": "tip", "label": "Aspirate", "unit": "mL", "progress": 0.5}
		],
		"annotations": [
			{"id": "ann1", "target_node": "tube1", "anchor": "right_wall", "text": "Keep on ice", "priority": 1}
		]
	}`)

	sc, err := ComposeInteractiveScene("rich_if_prep", richJSON)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	if err := sc.PatchInput("replicates", 5); err != nil {
		t.Fatalf("PatchInput: %v", err)
	}
	aml, err := sc.CompileToAsterML()
	if err != nil {
		t.Fatalf("CompileToAsterML: %v", err)
	}
	restored, err := ParseInteractiveSceneFromAsterML(aml)
	if err != nil {
		t.Fatalf("ParseInteractiveSceneFromAsterML: %v\naml:\n%s", err, aml)
	}
	if restored.Inputs["replicates"].Min != 1 || restored.Inputs["replicates"].Max != 24 || restored.Inputs["replicates"].Step != 1 {
		t.Fatalf("lost input min/max/step: %+v", restored.Inputs["replicates"])
	}
	if restored.Derived[0].Formatted != "1.2 mL" {
		t.Fatalf("restored derived=%q, want 1.2 mL", restored.Derived[0].Formatted)
	}
	if len(restored.Nodes) != 2 || restored.Nodes[0].FillFrac != 0.4 || restored.Nodes[0].PartID != "falcon_15ml" {
		t.Fatalf("lost node metadata: %+v", restored.Nodes)
	}
	if len(restored.Spec.Transfers) != 1 || restored.Spec.Transfers[0].Progress != 0.5 {
		t.Fatalf("lost transfers: %+v", restored.Spec.Transfers)
	}
	if len(restored.Spec.Annotations) != 1 || restored.Spec.Annotations[0].Text != "Keep on ice" {
		t.Fatalf("lost annotations: %+v", restored.Spec.Annotations)
	}
	if err := restored.PatchInput("replicates", 6); err != nil {
		t.Fatalf("PatchInput restored: %v", err)
	}
	if restored.Derived[0].Formatted != "1.44 mL" {
		t.Fatalf("patched restored derived=%q, want 1.44 mL", restored.Derived[0].Formatted)
	}
}
