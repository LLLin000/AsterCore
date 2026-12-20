package ir

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func floatPtr(v float64) *float64 { return &v }

func testSampleDefs() map[string]*ComponentDef {
	return map[string]*ComponentDef{
		"column": {
			ID:      "column",
			Version: 1,
			Origin:  OriginBuiltin,
			Tier:    TierL1,
			Title:   "Column",
			PropsSchema: []PropSpec{
				{Name: "gap", Type: PropNumber, Min: floatPtr(0), Max: floatPtr(64), Mutability: MutabilityPresentationEditable},
				{Name: "label", Type: PropString, Mutability: MutabilityPresentationEditable},
			},
			Slots: []SlotSpec{
				{Name: "children", Label: "Children", AllowedTiers: []Tier{TierL1, TierL2, TierL3}, MaxChildren: 8},
			},
		},
		"plate": {
			ID:      "plate",
			Version: 1,
			Origin:  OriginBuiltin,
			Tier:    TierL3,
			Title:   "Multi-Well Plate",
			PropsSchema: []PropSpec{
				{Name: "format", Type: PropEnum, Enum: []string{"24", "48", "96", "384"}, Required: true, Mutability: MutabilityScientificLocked},
				{Name: "volume_ul", Type: PropNumber, Min: floatPtr(1), Max: floatPtr(2000), Mutability: MutabilityParamEditable},
				{Name: "dose", Type: PropQuantity, Mutability: MutabilityParamEditable},
				{Name: "show_legend", Type: PropBool, Mutability: MutabilityPresentationEditable},
			},
			Bindings: []BindingSpec{
				{Name: "selected_well", Direction: BindingInOut, Scope: ScopeState, Type: "string"},
				{Name: "groups", Direction: BindingIn, Scope: ScopeDoc, Type: "json", Required: true, ScientificLocked: true},
			},
			LockedFields: []string{"format", "groups", "biological_unit"},
			Constraints: []ScientificConstraint{
				{ID: "c-no-overflow", Field: "volume_ul", Rule: "volume_ul <= max_well_vol", Description: "Prevent well overflow", Severity: SeverityBlocking},
				{ID: "c-warn-edge", Field: "format", Rule: "warn_edge_wells", Severity: SeverityWarning},
			},
			Slots: []SlotSpec{
				{Name: "annotations", Label: "Annotations", AllowedTiers: []Tier{TierL1, TierL2}, MaxChildren: 4},
			},
		},
		"figure": {
			ID:      "figure",
			Version: 1,
			Origin:  OriginBuiltin,
			Tier:    TierL2,
			Title:   "Figure",
			PropsSchema: []PropSpec{
				{Name: "caption", Type: PropString, Mutability: MutabilityPresentationEditable},
			},
			Bindings: []BindingSpec{
				{Name: "caption", Direction: BindingIn, Scope: ScopeState, Type: "string"},
				{Name: "data", Direction: BindingInOut, Scope: ScopeDoc, Type: "json"},
			},
		},
		"conceptual_schematic": {
			ID:      "conceptual_schematic",
			Version: 1,
			Origin:  OriginBuiltin,
			Tier:    TierL3,
			Title:   "Conceptual Schematic",
			PropsSchema: []PropSpec{
				{Name: "title", Type: PropString, Mutability: MutabilityPresentationEditable},
			},
			Bindings: []BindingSpec{
				{Name: "title", Direction: BindingIn, Scope: ScopeState, Type: "string"},
				{Name: "matrix", Direction: BindingIn, Scope: ScopeData, Type: "json"},
			},
		},
		"badge": {
			ID:      "badge",
			Version: 1,
			Origin:  OriginBuiltin,
			Tier:    TierL1,
			Title:   "Badge",
			PropsSchema: []PropSpec{
				{Name: "text", Type: PropString, Required: true, Mutability: MutabilityParamEditable},
			},
		},
	}
}

func testLookup(defs map[string]*ComponentDef) DefLookupFunc {
	return func(id string) (*ComponentDef, bool) {
		d, ok := defs[id]
		return d, ok
	}
}

func TestNormalizeDensityAndMode(t *testing.T) {
	densityCases := map[string]DensityLevel{
		"micro":     DensityMicro,
		"inline":    DensityMicro,
		"compact":   DensityCompact,
		"small":     DensityCompact,
		"inspector": DensityCompact,
		"body":      DensityBody,
		"medium":    DensityBody,
		"operate":   DensityOperate,
		"large":     DensityOperate,
		"full":      DensityOperate,
		"unknown":   DensityBody,
		" SMALL ":   DensityCompact,
	}
	for raw, want := range densityCases {
		if got := NormalizeDensity(raw); got != want {
			t.Errorf("NormalizeDensity(%q) = %q, want %q", raw, got, want)
		}
	}

	modeCases := map[string]Mode{
		"design":   ModeDesign,
		"edit":     ModeDesign,
		"reading":  ModeReading,
		"run":      ModeRun,
		"lab":      ModeRun,
		"review":   ModeReview,
		"notebook": ModeNotebook,
		"protocol": ModeProtocol,
		"other":    ModeDesign,
	}
	for raw, want := range modeCases {
		if got := NormalizeMode(raw); got != want {
			t.Errorf("NormalizeMode(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestValidDocumentIRAndCanonicalJSONAndClone(t *testing.T) {
	defs := testSampleDefs()
	doc := &DocumentIR{
		SchemaVersion: SchemaVersionV1,
		ID:            "exp_01",
		Title:         "Assay Scene",
		Rev:           3,
		Root:          "root_col",
		StateDecls: []StateDecl{
			{ID: "selected_well", Label: "Selected Well", Type: StateSelection, Value: "A1", Ephemeral: true},
			{ID: "note_text", Label: "Note", Type: StateSelection, Value: "Control"},
		},
		DerivedDecls: []DerivedDecl{
			{ID: "base_vol", Expr: "100", Unit: "uL"},
			{ID: "total_vol", Expr: "$derived.base_vol * 2", Unit: "uL"},
		},
		Actions: []ActionDecl{
			{ID: "save_plate", Label: "Save", Permission: "document.edit", CmdName: "plate.update"},
		},
		Nodes: map[string]*ComponentInstance{
			"root_col": {
				ID:           "root_col",
				DefID:        "column",
				DefVersion:   1,
				Origin:       OriginBuiltin,
				Props:        map[string]any{"gap": 8, "label": "Main"},
				SlotChildren: map[string][]string{"children": {"pl1", "fig1"}},
				Layout:       LayoutOverride{Density: DensityBody, Extra: map[string]any{"z": 1, "a": 2}},
			},
			"pl1": {
				ID:         "pl1",
				DefID:      "plate",
				DefVersion: 1,
				Props:      map[string]any{"format": "96", "volume_ul": 200.0, "dose": "10 uM", "show_legend": true},
				Bindings: map[string]string{
					"selected_well": "$state.selected_well",
					"groups":        "$doc.exp_01.groups",
				},
			},
			"fig1": {
				ID:       "fig1",
				DefID:    "figure",
				Props:    map[string]any{"caption": "Schematic"},
				Bindings: map[string]string{"caption": "$state.note_text"},
			},
		},
		Metadata: map[string]any{"b": 2, "a": 1},
	}

	rep := ValidateDocumentIR(doc, testLookup(defs))
	if !rep.OK() {
		t.Fatalf("expected valid document IR, got errors: %v", rep.Error())
	}

	j1, err := doc.CanonicalJSON()
	if err != nil {
		t.Fatalf("CanonicalJSON #1: %v", err)
	}
	clone := doc.Clone()
	j2, err := clone.CanonicalJSON()
	if err != nil {
		t.Fatalf("CanonicalJSON #2: %v", err)
	}
	if !bytes.Equal(j1, j2) {
		t.Fatalf("CanonicalJSON mismatch:\n%s\nvs\n%s", j1, j2)
	}
	// Ensure clone is truly independent
	clone.Nodes["pl1"].Props["volume_ul"] = 999.0
	clone.Nodes["root_col"].SlotChildren["children"][0] = "mutated"
	if doc.Nodes["pl1"].Props["volume_ul"] == 999.0 {
		t.Fatal("Clone aliased node Props map")
	}
	if doc.Nodes["root_col"].SlotChildren["children"][0] == "mutated" {
		t.Fatal("Clone aliased node SlotChildren slice")
	}
	// Sorted key order check inside Metadata
	if !strings.Contains(string(j1), `"metadata":{"a":1,"b":2}`) {
		t.Fatalf("expected sorted metadata keys, got: %s", j1)
	}
}

func TestValidateDocumentIRRejectsBadPropsTypesBindingsAndDefs(t *testing.T) {
	defs := testSampleDefs()
	doc := &DocumentIR{
		SchemaVersion: SchemaVersionV1,
		ID:            "bad_doc",
		Root:          "root_col",
		StateDecls:    []StateDecl{{ID: "s1", Type: StateNumber, Value: 1}},
		Nodes: map[string]*ComponentInstance{
			"root_col": {
				ID:           "root_col",
				DefID:        "column",
				Props:        map[string]any{"bogus_prop": 123},
				SlotChildren: map[string][]string{"children": {"unknown_def", "bad_plate", "bad_badge"}},
			},
			"unknown_def": {
				ID:    "unknown_def",
				DefID: "does_not_exist",
			},
			"bad_plate": {
				ID:    "bad_plate",
				DefID: "plate",
				Props: map[string]any{
					"format":    "12",   // invalid enum
					"volume_ul": "200",  // string instead of number (no silent coercion!)
					"show_legend": 1,    // int instead of bool
				},
				Bindings: map[string]string{
					"selected_well": "total_ml",       // malformed bind (must NEVER be silently rewritten)
					"groups":        "$state.missing", // unresolved state ref
				},
			},
			"bad_badge": {
				ID:    "bad_badge",
				DefID: "badge",
				// missing required prop "text"
			},
		},
	}

	rep := ValidateDocumentIR(doc, testLookup(defs))
	if rep.OK() {
		t.Fatal("expected validation errors")
	}
	got := rep.Error()
	for _, code := range []string{
		"UNKNOWN_PROP",
		"UNKNOWN_DEF_ID",
		"INVALID_PROP_VALUE",
		"INVALID_BINDING",
		"UNRESOLVED_BINDING_TARGET",
		"MISSING_REQUIRED_PROP",
	} {
		if !strings.Contains(got, code) {
			t.Errorf("expected error code %s in:\n%s", code, got)
		}
	}
	// Also test out-of-range numeric value
	doc2 := &DocumentIR{
		SchemaVersion: SchemaVersionV1,
		ID:            "range_doc",
		Root:          "pl1",
		Nodes: map[string]*ComponentInstance{
			"pl1": {
				ID:    "pl1",
				DefID: "plate",
				Props: map[string]any{"format": "96", "volume_ul": 9999},
			},
		},
	}
	rep2 := ValidateDocumentIR(doc2, testLookup(defs))
	if rep2.OK() || !strings.Contains(rep2.Error(), "exceeds max") {
		t.Fatalf("expected max range error, got: %v", rep2.Error())
	}
}

func TestValidateFigureStructuredBindingForbidden(t *testing.T) {
	defs := testSampleDefs()
	doc := &DocumentIR{
		SchemaVersion: SchemaVersionV1,
		ID:            "fig_guard",
		Root:          "root_col",
		Nodes: map[string]*ComponentInstance{
			"root_col": {
				ID:           "root_col",
				DefID:        "column",
				SlotChildren: map[string][]string{"children": {"fig1", "sch1"}},
			},
			"fig1": {
				ID:    "fig1",
				DefID: "figure",
				Bindings: map[string]string{
					"data": "$doc.exp1.plate_readouts",
				},
			},
			"sch1": {
				ID:    "sch1",
				DefID: "conceptual_schematic",
				Bindings: map[string]string{
					"matrix": "$data.exp1.groups",
				},
			},
		},
	}
	rep := ValidateDocumentIR(doc, testLookup(defs))
	if rep.OK() {
		t.Fatal("expected FIGURE_STRUCTURED_BINDING_FORBIDDEN errors")
	}
	count := 0
	for _, e := range rep.Errors {
		if e.Code == "FIGURE_STRUCTURED_BINDING_FORBIDDEN" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("expected 2 FIGURE_STRUCTURED_BINDING_FORBIDDEN errors, got %d: %v", count, rep.Error())
	}
}

func TestValidateCycleDetectionSlotsAndDerived(t *testing.T) {
	defs := testSampleDefs()
	doc := &DocumentIR{
		SchemaVersion: SchemaVersionV1,
		ID:            "cycle_doc",
		Root:          "a",
		DerivedDecls: []DerivedDecl{
			{ID: "x", Expr: "$derived.y + 1"},
			{ID: "y", Expr: "$derived.z + 1"},
			{ID: "z", Expr: "x * 2"}, // mixes raw var name and $derived ref
		},
		Nodes: map[string]*ComponentInstance{
			"a": {ID: "a", DefID: "column", SlotChildren: map[string][]string{"children": {"b"}}},
			"b": {ID: "b", DefID: "column", SlotChildren: map[string][]string{"children": {"c"}}},
			"c": {ID: "c", DefID: "column", SlotChildren: map[string][]string{"children": {"a"}}},
		},
	}
	rep := ValidateDocumentIR(doc, testLookup(defs))
	if rep.OK() {
		t.Fatal("expected cycle errors")
	}
	got := rep.Error()
	if !strings.Contains(got, "SLOT_CYCLE") || !strings.Contains(got, "a -> b -> c -> a") {
		t.Errorf("expected slot cycle path a -> b -> c -> a, got: %s", got)
	}
	if !strings.Contains(got, "DERIVED_CYCLE") || !strings.Contains(got, "x -> y -> z -> x") {
		t.Errorf("expected derived cycle path x -> y -> z -> x, got: %s", got)
	}
}

func TestValidateHardCaps(t *testing.T) {
	defs := testSampleDefs()
	// MaxNodes exceeded
	nodes := make(map[string]*ComponentInstance, MaxNodes+1)
	for i := 0; i <= MaxNodes; i++ {
		id := fmt.Sprintf("n%d", i)
		nodes[id] = &ComponentInstance{ID: id, DefID: "badge", Props: map[string]any{"text": "ok"}}
	}
	rep := ValidateDocumentIR(&DocumentIR{
		SchemaVersion: SchemaVersionV1,
		ID:            "too_many",
		Root:          "n0",
		Nodes:         nodes,
	}, testLookup(defs))
	if !strings.Contains(rep.Error(), "MAX_NODES_EXCEEDED") {
		t.Fatalf("expected MAX_NODES_EXCEEDED, got: %s", rep.Error())
	}

	// MaxDepth exceeded
	deepNodes := map[string]*ComponentInstance{}
	for i := 0; i <= MaxDepth; i++ {
		id := fmt.Sprintf("d%d", i)
		inst := &ComponentInstance{ID: id, DefID: "column"}
		if i < MaxDepth {
			inst.SlotChildren = map[string][]string{"children": {fmt.Sprintf("d%d", i+1)}}
		}
		deepNodes[id] = inst
	}
	repDepth := ValidateDocumentIR(&DocumentIR{
		SchemaVersion: SchemaVersionV1,
		ID:            "too_deep",
		Root:          "d0",
		Nodes:         deepNodes,
	}, testLookup(defs))
	if !strings.Contains(repDepth.Error(), "MAX_DEPTH_EXCEEDED") {
		t.Fatalf("expected MAX_DEPTH_EXCEEDED, got: %s", repDepth.Error())
	}

	// MaxSlotsPerNode exceeded
	slots := map[string][]string{}
	for i := 0; i <= MaxSlotsPerNode; i++ {
		slots[fmt.Sprintf("s%d", i)] = nil
	}
	repSlots := ValidateDocumentIR(&DocumentIR{
		SchemaVersion: SchemaVersionV1,
		ID:            "too_many_slots",
		Root:          "c0",
		Nodes: map[string]*ComponentInstance{
			"c0": {ID: "c0", DefID: "column", SlotChildren: slots},
		},
	}, testLookup(defs))
	if !strings.Contains(repSlots.Error(), "MAX_SLOTS_EXCEEDED") {
		t.Fatalf("expected MAX_SLOTS_EXCEEDED, got: %s", repSlots.Error())
	}

	// MaxPatchOps exceeded
	ops := make([]PatchOp, MaxPatchOps+1)
	for i := range ops {
		ops[i] = PatchOp{Op: OpSetLayout, NodeID: "c0", Field: "density", Value: "compact"}
	}
	if err := ValidateBatchEnvelope(PatchBatch{Author: AuthorAgent, Ops: ops}); err == nil {
		t.Fatal("expected MaxPatchOps error")
	}
}

func TestValidatePatchOpMutabilityGuard(t *testing.T) {
	defs := testSampleDefs()
	plateDef := defs["plate"]
	figDef := defs["figure"]
	doc := &DocumentIR{
		SchemaVersion: SchemaVersionV1,
		ID:            "p_doc",
		Root:          "pl1",
		Nodes: map[string]*ComponentInstance{
			"pl1": {ID: "pl1", DefID: "plate", DefVersion: 2},
		},
	}

	// Locked prop rejected
	if err := ValidatePatchOp(PatchOp{Op: OpSetProp, NodeID: "pl1", Field: "format", Value: "384"}, doc, plateDef); err == nil {
		t.Fatal("expected error mutating scientific_locked prop 'format'")
	}
	// Locked binding rejected
	if err := ValidatePatchOp(PatchOp{Op: OpRebind, NodeID: "pl1", Field: "groups", Value: "$doc.x.other"}, doc, plateDef); err == nil {
		t.Fatal("expected error rebinding scientific_locked binding 'groups'")
	}
	// Unknown prop rejected
	if err := ValidatePatchOp(PatchOp{Op: OpSetProp, NodeID: "pl1", Field: "nonexistent", Value: 1}, doc, plateDef); err == nil {
		t.Fatal("expected error setting unknown prop")
	}
	// ParamEditable prop allowed
	if err := ValidatePatchOp(PatchOp{Op: OpSetProp, NodeID: "pl1", Field: "volume_ul", Value: 150.0}, doc, plateDef); err != nil {
		t.Fatalf("expected valid param_editable set_prop, got: %v", err)
	}
	// Presentation layout allowed
	if err := ValidatePatchOp(PatchOp{Op: OpSetLayout, NodeID: "pl1", Field: "density", Value: "compact"}, doc, plateDef); err != nil {
		t.Fatalf("expected valid set_layout density, got: %v", err)
	}
	// Undeclared slot rejected on add_node
	if err := ValidatePatchOp(PatchOp{
		Op:       OpAddNode,
		ParentID: "pl1",
		Slot:     "illegal_slot",
		Node:     &ComponentInstance{ID: "b1", DefID: "badge"},
	}, doc, plateDef); err == nil {
		t.Fatal("expected error adding node to undeclared slot")
	}
	// Disallowed type in declared slot rejected
	if err := ValidatePatchOp(PatchOp{
		Op:       OpAddNode,
		ParentID: "pl1",
		Slot:     "annotations",
		Node:     &ComponentInstance{ID: "b1", DefID: "badge"},
	}, doc, plateDef); err != nil {
		t.Fatalf("expected badge allowed in annotations slot, got: %v", err)
	}
	// Figure structured write rejected
	if err := ValidatePatchOp(PatchOp{Op: OpRebind, NodeID: "fig1", Field: "data", Value: "$doc.x.plate"}, doc, figDef); err == nil {
		t.Fatal("expected error binding figure to structured $doc data")
	}
	// Downgrade rejected
	if err := ValidatePatchOp(PatchOp{Op: OpUpgradeDef, NodeID: "pl1", DefID: "plate", DefVersion: 1}, doc, plateDef); err == nil {
		t.Fatal("expected error downgrading def version")
	}
	// Invalid binding syntax rejected
	if err := ValidatePatchOp(PatchOp{Op: OpRebind, NodeID: "pl1", Field: "selected_well", Value: "bad_ref"}, doc, plateDef); err == nil {
		t.Fatal("expected error for malformed binding syntax")
	}
}

func TestValidateCustomDefAgainstBase(t *testing.T) {
	base := testSampleDefs()["plate"]
	validCustom := base.Clone()
	validCustom.ID = "my_plate"
	validCustom.Origin = OriginCustom
	validCustom.BaseL3Ref = base.ID
	validCustom.Slots = append(validCustom.Slots, SlotSpec{Name: "custom_footer", MaxChildren: 2})

	if err := ValidateCustomDefAgainstBase(validCustom, base); err != nil {
		t.Fatalf("expected valid custom wrapper, got: %v", err)
	}

	// Dropping LockedField
	dropLock := validCustom.Clone()
	dropLock.LockedFields = []string{"format", "groups"}
	if err := ValidateCustomDefAgainstBase(dropLock, base); err == nil {
		t.Fatal("expected error when dropping LockedFields")
	}

	// Dropping ScientificConstraint
	dropConstraint := validCustom.Clone()
	dropConstraint.Constraints = dropConstraint.Constraints[:1]
	if err := ValidateCustomDefAgainstBase(dropConstraint, base); err == nil {
		t.Fatal("expected error when dropping ScientificConstraint")
	}

	// Downgrading blocking -> warning
	downgradeConstraint := validCustom.Clone()
	downgradeConstraint.Constraints[0].Severity = SeverityWarning
	if err := ValidateCustomDefAgainstBase(downgradeConstraint, base); err == nil {
		t.Fatal("expected error when downgrading blocking constraint")
	}

	// Weakening ScientificLocked prop mutability
	weakenProp := validCustom.Clone()
	weakenProp.PropsSchema[0].Mutability = MutabilityParamEditable
	if err := ValidateCustomDefAgainstBase(weakenProp, base); err == nil {
		t.Fatal("expected error when weakening scientific_locked prop")
	}

	// Dropping ScientificLocked binding
	dropBind := validCustom.Clone()
	dropBind.Bindings = dropBind.Bindings[:1]
	if err := ValidateCustomDefAgainstBase(dropBind, base); err == nil {
		t.Fatal("expected error when dropping scientific_locked binding")
	}

	// Origin must be custom or generated
	badOrigin := validCustom.Clone()
	badOrigin.Origin = OriginBuiltin
	if err := ValidateCustomDefAgainstBase(badOrigin, base); err == nil {
		t.Fatal("expected error when wrapper origin is builtin")
	}
}
