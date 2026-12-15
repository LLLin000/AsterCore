package asterviz

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuiltinCapabilityCatalogAndJSON(t *testing.T) {
	cat := BuiltinCapabilityCatalog()
	if cat.Version == "" {
		t.Fatal("expected non-empty catalog version")
	}
	if len(cat.Components) < 42 {
		t.Fatalf("expected at least 42 components + aliases, got %d", len(cat.Components))
	}

	raw, err := CapabilityCatalogJSON()
	if err != nil {
		t.Fatalf("CapabilityCatalogJSON: %v", err)
	}
	if !json.Valid(raw) {
		t.Fatal("CapabilityCatalogJSON produced invalid JSON")
	}

	for _, name := range []string{"manuscript", "canvas", "overlay", "ratio_bar", "vessel", "calculator", "group_table", "plate_heatmap", "serial_dilution", "standard_curve", "dose_response", "data_table"} {
		b, err := ComponentSchemaJSON(name)
		if err != nil {
			t.Fatalf("ComponentSchemaJSON(%q): %v", name, err)
		}
		if !json.Valid(b) {
			t.Fatalf("ComponentSchemaJSON(%q) produced invalid JSON", name)
		}
	}
	if _, err := ComponentSchemaJSON("does_not_exist"); err == nil {
		t.Fatal("expected error for unknown component")
	}

	regs := Wave3CapabilityRegistrations()
	if len(regs) != 4 {
		t.Fatalf("expected 4 Wave 3 capability registrations, got %d", len(regs))
	}
	wantRefs := map[string]string{
		"sample.assay_mapping":            "data_table@1/allocation_matrix",
		"labware.slide_rack":              "plate@1/rack_1d",
		"schedule.proportional_timeline":  "timer@1/proportional_timeline",
		"imaging.multi_condition_compare": "attachment@1/image_compare",
	}
	for _, r := range regs {
		if wantRefs[r.ID] != r.SchemaRef {
			t.Fatalf("capability %s schema_ref = %q, want %q", r.ID, r.SchemaRef, wantRefs[r.ID])
		}
		if len(r.Supports) != 3 {
			t.Fatalf("capability %s must support design/reading/run, got %v", r.ID, r.Supports)
		}
	}
	if !strings.Contains(Wave3CapabilityRegistrationsYAML(), "id: sample.assay_mapping") {
		t.Fatal("Wave3CapabilityRegistrationsYAML missing sample.assay_mapping")
	}

	regs4 := Wave4CapabilityRegistrations()
	if len(regs4) != 4 {
		t.Fatalf("expected 4 Wave 4 capability registrations, got %d", len(regs4))
	}
	wantRefs4 := map[string]string{
		"labware.gel_lanes":        "plate@1/gel_lanes",
		"imaging.wb_membrane_cut":  "attachment@1/wb_membrane_cut",
		"schedule.thermocycler":    "timer@1/thermocycler",
		"reagent.group_mastermix":  "calculator@1/group_mastermix",
	}
	for _, r := range regs4 {
		if wantRefs4[r.ID] != r.SchemaRef {
			t.Fatalf("Wave 4 capability %s schema_ref = %q, want %q", r.ID, r.SchemaRef, wantRefs4[r.ID])
		}
		if len(r.Supports) != 3 {
			t.Fatalf("Wave 4 capability %s must support design/reading/run, got %v", r.ID, r.Supports)
		}
	}
	if !strings.Contains(Wave4CapabilityRegistrationsYAML(), "id: schedule.thermocycler") {
		t.Fatal("Wave4CapabilityRegistrationsYAML missing schedule.thermocycler")
	}

	regs5 := Wave5CapabilityRegistrations()
	if len(regs5) != 6 {
		t.Fatalf("expected 6 Wave 5 capability registrations, got %d", len(regs5))
	}
	wantRefs5 := map[string]string{
		"design.factorial_matrix":    "data_table@1/factorial_matrix",
		"workflow.dag_subflow":       "subflow@1/workflow_dag",
		"labware.aliquot_transfer":   "data_table@1/aliquot_transfer",
		"qc.troubleshooting_gate":    "checklist@1/qc_gate",
		"schedule.multiday_calendar": "timer@1/schedule_calendar",
		"analysis.group_compare":     "data_table@1/group_compare",
	}
	for _, r := range regs5 {
		if wantRefs5[r.ID] != r.SchemaRef {
			t.Fatalf("Wave 5 capability %s schema_ref = %q, want %q", r.ID, r.SchemaRef, wantRefs5[r.ID])
		}
		if len(r.Supports) != 3 {
			t.Fatalf("Wave 5 capability %s must support design/reading/run, got %v", r.ID, r.Supports)
		}
	}
	if !strings.Contains(Wave5CapabilityRegistrationsYAML(), "id: analysis.group_compare") {
		t.Fatal("Wave5CapabilityRegistrationsYAML missing analysis.group_compare")
	}

	regs6 := Wave6CapabilityRegistrations()
	if len(regs6) != 10 {
		t.Fatalf("expected 10 Wave 6 capability registrations, got %d", len(regs6))
	}
	if !strings.Contains(Wave6CapabilityRegistrationsYAML(), "id: diagram.conceptual_schematic") {
		t.Fatal("Wave6CapabilityRegistrationsYAML missing diagram.conceptual_schematic")
	}
}

func TestInteractiveSceneSchemaJSON(t *testing.T) {
	schema := InteractiveSceneJSONSchema()
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatal("schema missing top-level properties")
	}
	for _, field := range []string{
		"id", "title", "subtitle", "size", "groups", "inputs", "state",
		"data", "derived", "constraints", "root", "components",
		"nodes", "transfers", "annotations",
	} {
		if _, exists := props[field]; !exists {
			t.Errorf("schema missing InteractiveSceneSpec field %q", field)
		}
	}

	b, err := InteractiveSceneSchemaJSON()
	if err != nil {
		t.Fatalf("InteractiveSceneSchemaJSON: %v", err)
	}
	if strings.Contains(string(b), `"$defs"`) || strings.Contains(string(b), `"$ref"`) {
		t.Fatal("schema must not contain $defs or $ref cycles")
	}
}

func TestValidateSceneSpecStrict(t *testing.T) {
	if diags := ValidateSceneSpecStrict([]byte(`{bad json`)); len(diags) == 0 {
		t.Fatal("expected diagnostic for malformed JSON")
	}

	badSpec := `{
		"id": "s1",
		"root": "missing_root",
		"data": {"steps": [{"label": "A", "duration": 10}]},
		"components": [
			{"id": "c1", "type": "column", "children": ["ghost"]},
			{"id": "c2", "type": "bogus_widget"},
			{"id": "c3", "type": "canvas", "props": {"scale_mode": "quantitative", "shapes": [{"kind": "hypercube"}]}},
			{"id": "c4", "type": "timeline", "data_ref": "$data.nonexistent"}
		]
	}`
	diags := ValidateSceneSpecStrict([]byte(badSpec))
	joined := strings.Join(diags, "\n")
	for _, want := range []string{
		"missing_root",
		"ghost",
		"bogus_widget",
		"quantitative",
		"hypercube",
		"$data.nonexistent",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected diagnostic containing %q, got:\n%s", want, joined)
		}
	}

	goodSpec := `{
		"id": "s2",
		"root": "root_col",
		"data": {"steps": [{"label": "Incubate", "duration": 30}]},
		"components": [
			{"id": "root_col", "type": "column", "children": ["tl1", "cv1"]},
			{"id": "tl1", "type": "timeline", "data_ref": "$data.steps"},
			{"id": "cv1", "type": "canvas", "props": {"scale_mode": "quantitative", "physical_width": 10, "physical_height": 5, "physical_unit": "mm", "shapes": [{"kind": "rect", "x": 0.1, "y": 0.1, "w": 0.8, "h": 0.8}]}}
		]
	}`
	if diags := ValidateSceneSpecStrict([]byte(goodSpec)); len(diags) != 0 {
		t.Fatalf("expected 0 diagnostics for valid spec, got: %v", diags)
	}
}

func TestRuntimeDataRoundTripAndNodesIgnoreData(t *testing.T) {
	specJSON := []byte(`{
		"id": "geom-rt",
		"title": "Geometry + Nodes",
		"data": {
			"curve": [{"x": 0, "y": 0.1}, {"x": 10, "y": 0.9}]
		},
		"nodes": [
			{"id": "v1", "kind": "vessel", "role": "primary", "label": "Tube", "fill_frac": 0.5}
		],
		"root": "r1",
		"components": [
			{"id": "r1", "type": "standard_curve", "data_ref": "$data.curve"}
		]
	}`)
	sc, err := ComposeInteractiveScene("geom-rt", specJSON)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	aml, err := sc.CompileToAsterML()
	if err != nil {
		t.Fatalf("CompileToAsterML: %v", err)
	}
	if !strings.Contains(aml, "data:") {
		t.Fatalf("expected compiled AsterML to contain data:, got:\n%s", aml)
	}
	restored, err := ParseInteractiveSceneFromAsterML(aml)
	if err != nil {
		t.Fatalf("ParseInteractiveSceneFromAsterML: %v", err)
	}
	if len(restored.Spec.Data) == 0 {
		t.Fatal("expected restored scene to preserve Spec.Data")
	}
	if _, ok := restored.Spec.Data["curve"]; !ok {
		t.Fatal("expected restored Spec.Data to contain curve key")
	}
}

func TestUpdateComponentAndParentOf(t *testing.T) {
	specJSON := []byte(`{
		"id": "edit-test",
		"root": "root",
		"components": [
			{"id": "root", "type": "column", "children": ["a", "b"]},
			{"id": "a", "type": "badge", "label": "Alpha"},
			{"id": "b", "type": "badge", "label": "Beta"}
		]
	}`)
	sc, err := ComposeInteractiveScene("edit-test", specJSON)
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}

	pid, idx, sibs, ok := sc.ParentOf("b")
	if !ok || pid != "root" || idx != 1 || sibs != 2 {
		t.Fatalf("ParentOf(b) = (%q, %d, %d, %v), want (root, 1, 2, true)", pid, idx, sibs, ok)
	}
	if _, _, _, ok := sc.ParentOf("root"); ok {
		t.Fatal("expected ParentOf(root) to be false")
	}

	revBefore := sc.Revision
	if err := sc.UpdateComponent("a", func(c *ComponentDecl) {
		c.Label = "Alpha Updated"
	}); err != nil {
		t.Fatalf("UpdateComponent: %v", err)
	}
	if sc.Revision != revBefore+1 {
		t.Fatalf("expected Revision %d, got %d", revBefore+1, sc.Revision)
	}
	if sc.Spec.Components[1].Label != "Alpha Updated" {
		t.Fatalf("expected updated label, got %q", sc.Spec.Components[1].Label)
	}
	if err := sc.UndoEdit(); err != nil {
		t.Fatalf("UndoEdit: %v", err)
	}
	if sc.Spec.Components[1].Label != "Alpha" {
		t.Fatalf("expected label restored to Alpha after undo, got %q", sc.Spec.Components[1].Label)
	}
}

func TestWave2CatalogEntries(t *testing.T) {
	cat := BuiltinCapabilityCatalog()
	byName := map[string]ComponentCapability{}
	for _, c := range cat.Components {
		byName[c.Name] = c
	}
	for _, name := range []string{"plate_heatmap", "serial_dilution", "standard_curve", "dose_response", "data_table"} {
		if !validComponentTypeSet[name] {
			t.Fatalf("validComponentTypes missing %q", name)
		}
		c, ok := byName[name]
		if !ok {
			t.Fatalf("catalog missing component %q", name)
		}
		if len(c.RequiredProps) == 0 || len(c.OptionalProps) == 0 || len(c.Bindings) == 0 || len(c.Example) == 0 {
			t.Fatalf("wave2 component %q incomplete: %+v", name, c)
		}
	}
}
