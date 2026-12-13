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
