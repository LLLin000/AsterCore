package runtime

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/LLLin000/AsterCore/docengine"
)

func floatPtr(v float64) *float64 { return &v }
func uint64Ptr(v uint64) *uint64 { return &v }

func makeSampleRuntimeDoc() *ir.DocumentIR {
	return &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "exp-demo-01",
		Title:         "Demo Experiment",
		Rev:           1,
		Root:          "root",
		Nodes: map[string]*ir.ComponentInstance{
			"root": {
				ID:         "root",
				DefID:      "column",
				DefVersion: 1,
				Origin:     ir.OriginBuiltin,
				SlotChildren: map[string][]string{
					"children": {"vol_slider", "fig_note", "vessel_1"},
				},
			},
			"vol_slider": {
				ID:         "vol_slider",
				DefID:      "slider",
				DefVersion: 1,
				Origin:     ir.OriginBuiltin,
				Title:      "Volume",
				Props: map[string]any{
					"label": "Working Volume",
					"value": float64(100),
					"min":   float64(10),
					"max":   float64(1000),
				},
				Bindings: map[string]string{
					"value": "$state.volume_ul",
				},
				Layout: ir.LayoutOverride{
					Density:   ir.DensityCompact,
					WidthMode: "narrow",
					ColSpan:   4,
					Order:     2,
					Collapsed: false,
					Extra:     map[string]any{"pinned": true, "human_note": "keep-me"},
				},
			},
			"fig_note": {
				ID:         "fig_note",
				DefID:      "figure",
				DefVersion: 1,
				Origin:     ir.OriginBuiltin,
				Title:      "Schematic",
				Props: map[string]any{
					"kind":   "figure",
					"id":     "fig_note",
					"schema": float64(1),
				},
			},
			"vessel_1": {
				ID:         "vessel_1",
				DefID:      "container",
				DefVersion: 1,
				Origin:     ir.OriginBuiltin,
				Props: map[string]any{
					"label":         "Tube A",
					"fill_fraction": float64(0.5),
				},
				Layout: ir.LayoutOverride{
					Density: ir.DensityBody,
					ColSpan: 6,
				},
			},
		},
		StateDecls: []ir.StateDecl{
			{ID: "volume_ul", Label: "Volume", Type: ir.StateNumber, Value: float64(100), Unit: "uL", Min: floatPtr(0), Max: floatPtr(5000)},
			{ID: "replicates", Label: "Replicates", Type: ir.StateNumber, Value: float64(3)},
			{ID: "hover_well", Label: "Hover Well", Type: ir.StateSelection, Value: "A1", Ephemeral: true},
		},
		DerivedDecls: []ir.DerivedDecl{
			{ID: "total_ul", Label: "Total Volume", Expr: "$state.volume_ul * $state.replicates", Unit: "uL"},
			{ID: "with_buffer_ul", Label: "With 10% Overage", Expr: "$derived.total_ul * 1.1", Unit: "uL"},
			{ID: "plate_total", Label: "Plate Total", Expr: "$doc.plate_1.well_count * $state.volume_ul", Unit: "uL"},
		},
	}
}

func makeSampleResolver() DocResolver {
	return MapDocResolver{
		"plate_1": {
			"well_count": float64(96),
			"title":      "96-Well Assay",
		},
	}
}

// 1. AI set_prop leaves unrelated human LayoutOverride byte-identical.
func TestAISetPropPreservesLayoutOverrideByteIdentical(t *testing.T) {
	rt, err := NewRuntime(makeSampleRuntimeDoc(), registry.DefaultRegistry(), makeSampleResolver())
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}

	beforeLayout, err := json.Marshal(rt.Doc.Nodes["vol_slider"].Layout)
	if err != nil {
		t.Fatalf("marshal before layout: %v", err)
	}

	rev := rt.Rev()
	_, err = rt.ApplyBatch(ir.PatchBatch{
		ExpectRev: &rev,
		Author:    ir.AuthorAgent,
		Ops: []ir.PatchOp{
			{Op: ir.OpSetProp, NodeID: "vol_slider", Field: "label", Value: "AI Updated Volume"},
			{Op: ir.OpSetProp, NodeID: "vol_slider", Field: "value", Value: float64(250)},
		},
	})
	if err != nil {
		t.Fatalf("ApplyBatch: %v", err)
	}

	afterLayout, err := json.Marshal(rt.Doc.Nodes["vol_slider"].Layout)
	if err != nil {
		t.Fatalf("marshal after layout: %v", err)
	}
	if !bytes.Equal(beforeLayout, afterLayout) {
		t.Fatalf("human LayoutOverride mutated!\nbefore: %s\nafter:  %s", beforeLayout, afterLayout)
	}
	if got := rt.Doc.Nodes["vol_slider"].Props["label"]; got != "AI Updated Volume" {
		t.Fatalf("expected updated label, got %v", got)
	}
	if rt.Rev() != rev+1 {
		t.Fatalf("expected rev %d, got %d", rev+1, rt.Rev())
	}
}

// 2. Undo/Redo restores both IR and non-ephemeral state AND recomputes derived values.
func TestUndoRedoRestoresIRStateAndDerived(t *testing.T) {
	rt, err := NewRuntime(makeSampleRuntimeDoc(), registry.DefaultRegistry(), makeSampleResolver())
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}

	if got := rt.Derived["total_ul"]; got != float64(300) {
		t.Fatalf("initial total_ul = %v, want 300", got)
	}
	if got := rt.Derived["with_buffer_ul"]; got != float64(330) {
		t.Fatalf("initial with_buffer_ul = %v, want 330", got)
	}
	if got := rt.Derived["plate_total"]; got != float64(9600) {
		t.Fatalf("initial plate_total = %v, want 9600", got)
	}

	// Step A: AI edits prop on node.
	rev := rt.Rev()
	if _, err := rt.ApplyBatch(ir.PatchBatch{
		ExpectRev: &rev,
		Author:    ir.AuthorAgent,
		Ops: []ir.PatchOp{
			{Op: ir.OpSetProp, NodeID: "vol_slider", Field: "label", Value: "Renamed"},
		},
	}); err != nil {
		t.Fatalf("set_prop: %v", err)
	}

	// Step B: PatchStateValue goes through undo/redo history and recomputes derived.
	if _, err := rt.PatchStateValue("volume_ul", float64(200), ir.AuthorHuman); err != nil {
		t.Fatalf("PatchStateValue: %v", err)
	}
	if got := rt.State["volume_ul"]; got != float64(200) {
		t.Fatalf("state volume_ul = %v, want 200", got)
	}
	if got := rt.Derived["total_ul"]; got != float64(600) {
		t.Fatalf("derived total_ul = %v, want 600", got)
	}
	if got := rt.Derived["plate_total"]; got != float64(19200) {
		t.Fatalf("derived plate_total = %v, want 19200", got)
	}

	// Undo state patch -> state & derived revert.
	ok, err := rt.Undo()
	if err != nil || !ok {
		t.Fatalf("Undo #1: ok=%v err=%v", ok, err)
	}
	if got := rt.State["volume_ul"]; got != float64(100) {
		t.Fatalf("after undo volume_ul = %v, want 100", got)
	}
	if got := rt.Derived["total_ul"]; got != float64(300) {
		t.Fatalf("after undo total_ul = %v, want 300", got)
	}
	if got := rt.Doc.Nodes["vol_slider"].Props["label"]; got != "Renamed" {
		t.Fatalf("label should still be Renamed after undo #1, got %v", got)
	}

	// Undo IR patch -> prop reverts.
	ok, err = rt.Undo()
	if err != nil || !ok {
		t.Fatalf("Undo #2: ok=%v err=%v", ok, err)
	}
	if got := rt.Doc.Nodes["vol_slider"].Props["label"]; got != "Working Volume" {
		t.Fatalf("after undo #2 label = %v, want Working Volume", got)
	}

	// Redo both -> IR, state, and derived restored cleanly.
	if ok, err = rt.Redo(); err != nil || !ok {
		t.Fatalf("Redo #1: ok=%v err=%v", ok, err)
	}
	if ok, err = rt.Redo(); err != nil || !ok {
		t.Fatalf("Redo #2: ok=%v err=%v", ok, err)
	}
	if got := rt.Doc.Nodes["vol_slider"].Props["label"]; got != "Renamed" {
		t.Fatalf("after redo label = %v, want Renamed", got)
	}
	if got := rt.State["volume_ul"]; got != float64(200) {
		t.Fatalf("after redo volume_ul = %v, want 200", got)
	}
	if got := rt.Derived["total_ul"]; got != float64(600) {
		t.Fatalf("after redo total_ul = %v, want 600", got)
	}
}

// 3. Stale ExpectRev rejects patch cleanly without partial mutation.
func TestStaleExpectRevRejectedNoPartialMutation(t *testing.T) {
	rt, err := NewRuntime(makeSampleRuntimeDoc(), registry.DefaultRegistry(), makeSampleResolver())
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}

	staleRev := uint64(0)
	_, err = rt.ApplyBatch(ir.PatchBatch{
		ExpectRev: &staleRev,
		Author:    ir.AuthorAgent,
		Ops: []ir.PatchOp{
			{Op: ir.OpSetProp, NodeID: "vol_slider", Field: "label", Value: "Should Not Apply"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "revision conflict") {
		t.Fatalf("expected revision conflict error, got %v", err)
	}
	if got := rt.Doc.Nodes["vol_slider"].Props["label"]; got != "Working Volume" {
		t.Fatalf("partial mutation occurred: %v", got)
	}
	if rt.Rev() != 1 || rt.CanUndo() {
		t.Fatalf("rev or undo stack changed on rejected batch: rev=%d canUndo=%v", rt.Rev(), rt.CanUndo())
	}
}

// 4. ScientificLocked field patch is hard rejected.
func TestScientificLockedFieldHardRejected(t *testing.T) {
	rt, err := NewRuntime(makeSampleRuntimeDoc(), registry.DefaultRegistry(), makeSampleResolver())
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}

	rev := rt.Rev()
	_, err = rt.ApplyBatch(ir.PatchBatch{
		ExpectRev: &rev,
		Author:    ir.AuthorAgent,
		Ops: []ir.PatchOp{
			{Op: ir.OpSetProp, NodeID: "vessel_1", Field: "capacity", Value: "999mL"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "scientific_locked") {
		t.Fatalf("expected scientific_locked rejection, got %v", err)
	}
	if rt.Rev() != rev {
		t.Fatalf("rev bumped on rejected locked mutation: %d != %d", rt.Rev(), rev)
	}
}

// 5. Ephemeral:true state is stripped by CompileToAsterML and StripEphemeralState.
func TestEphemeralStateStripped(t *testing.T) {
	doc := makeSampleRuntimeDoc()
	doc.Nodes["vol_slider"].LocalState = map[string]any{
		"hover_well": "B2",
		"keep_flag":  true,
	}
	doc.Nodes["vol_slider"].Bindings["ephem_ref"] = "$state.hover_well"

	stripped := StripEphemeralState(doc)
	for _, sd := range stripped.StateDecls {
		if sd.ID == "hover_well" || sd.Ephemeral {
			t.Fatalf("ephemeral state %q survived StripEphemeralState", sd.ID)
		}
	}
	if _, exists := stripped.Nodes["vol_slider"].LocalState["hover_well"]; exists {
		t.Fatalf("ephemeral LocalState key hover_well survived")
	}
	if got := stripped.Nodes["vol_slider"].LocalState["keep_flag"]; got != true {
		t.Fatalf("non-ephemeral LocalState key lost: %v", got)
	}
	if _, exists := stripped.Nodes["vol_slider"].Bindings["ephem_ref"]; exists {
		t.Fatalf("dangling ephemeral binding survived")
	}
	// Original doc must remain untouched.
	if len(doc.StateDecls) != 3 {
		t.Fatalf("StripEphemeralState mutated original doc")
	}

	compiled, err := CompileToAsterML(doc)
	if err != nil {
		t.Fatalf("CompileToAsterML: %v", err)
	}
	if strings.Contains(compiled, "hover_well") || strings.Contains(compiled, `"ephemeral": true`) {
		t.Fatalf("ephemeral state leaked into compiled AsterML:\n%s", compiled)
	}
}

// 6. CompileToAsterML <-> LiftFromAsterML round-trips cleanly (IR-fenced and native module lift).
func TestCompileLiftRoundTrip(t *testing.T) {
	doc := makeSampleRuntimeDoc()
	compiled, err := CompileToAsterML(doc)
	if err != nil {
		t.Fatalf("CompileToAsterML: %v", err)
	}

	lifted, err := LiftFromAsterML(compiled, nil)
	if err != nil {
		t.Fatalf("LiftFromAsterML (fenced IR): %v", err)
	}
	expected := StripEphemeralState(doc)
	wantJSON, err := expected.CanonicalJSON()
	if err != nil {
		t.Fatalf("want canonical: %v", err)
	}
	gotJSON, err := lifted.CanonicalJSON()
	if err != nil {
		t.Fatalf("got canonical: %v", err)
	}
	if !bytes.Equal(wantJSON, gotJSON) {
		t.Fatalf("round-trip mismatch:\nwant: %s\ngot:  %s", wantJSON, gotJSON)
	}

	// Also verify native asterdoc.Module lift (no asterviz_ir fence).
	nativeSrc := `---
asterml: "2.1"
id: "native-demo"
title: "Native Plate Demo"
---

` + "```asterlab\n" + `kind: group_table
id: grp-main
schema: 1
title: Study Groups
rows:
  - id: ctrl
    name: Control
    role: control
` + "```\n\n```asterlab\n" + `kind: plate
id: plate-main
schema: 1
title: Main 96 Plate
format: 96
groups:
  ctrl: [A1, A2]
` + "```\n\n```asterlab\n" + `kind: step
id: step-seed
schema: 1
title: Cell Seeding
blocks:
  - kind: prose
    id: step-seed-note
    schema: 1
    body: Seed cells evenly.
` + "```\n"

	parsed, err := asterdoc.Parse(nativeSrc)
	if err != nil {
		t.Fatalf("asterdoc.Parse: %v", err)
	}
	liftedNative, err := LiftFromAsterML(nativeSrc, parsed)
	if err != nil {
		t.Fatalf("LiftFromAsterML (native): %v", err)
	}
	if liftedNative.ID != "native-demo" {
		t.Fatalf("native doc id = %q, want native-demo", liftedNative.ID)
	}
	if _, ok := liftedNative.Nodes["plate-main"]; !ok {
		t.Fatalf("expected lifted plate-main node")
	}
	stepNode, ok := liftedNative.Nodes["step-seed"]
	if !ok {
		t.Fatalf("expected lifted step-seed node")
	}
	if len(stepNode.SlotChildren["blocks"]) != 1 || stepNode.SlotChildren["blocks"][0] != "step-seed-note" {
		t.Fatalf("unexpected step-seed blocks: %v", stepNode.SlotChildren["blocks"])
	}
}

// 7. Cycle in derived expressions rejected with exact cycle path.
func TestDerivedCycleRejectedWithExactPath(t *testing.T) {
	doc := makeSampleRuntimeDoc()
	doc.DerivedDecls = []ir.DerivedDecl{
		{ID: "alpha", Expr: "$derived.beta + 1"},
		{ID: "beta", Expr: "$derived.gamma + 1"},
		{ID: "gamma", Expr: "$derived.alpha + 1"},
	}

	order, cycle, err := TopologicalOrderDerived(doc.DerivedDecls)
	if err == nil {
		t.Fatalf("expected cycle error, got order=%v", order)
	}
	if len(cycle) != 4 || cycle[0] != cycle[len(cycle)-1] {
		t.Fatalf("expected closed cycle path of length 4, got %v", cycle)
	}
	path := strings.Join(cycle, " -> ")
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error %q missing exact cycle path %q", err.Error(), path)
	}

	if _, err := NewRuntime(doc, registry.DefaultRegistry(), nil); err == nil {
		t.Fatalf("NewRuntime must reject cyclic derived declarations")
	}
}

// 8. Unknown binding target rejected (zero silent rewrite).
func TestUnknownBindingTargetRejected(t *testing.T) {
	rt, err := NewRuntime(makeSampleRuntimeDoc(), registry.DefaultRegistry(), makeSampleResolver())
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}

	rev := rt.Rev()
	_, err = rt.ApplyBatch(ir.PatchBatch{
		ExpectRev: &rev,
		Author:    ir.AuthorAgent,
		Ops: []ir.PatchOp{
			{Op: ir.OpRebind, NodeID: "vol_slider", Field: "value", Value: "$state.nonexistent_var"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "nonexistent_var") {
		t.Fatalf("expected unresolved binding target error for nonexistent_var, got %v", err)
	}
	if got := rt.Doc.Nodes["vol_slider"].Bindings["value"]; got != "$state.volume_ul" {
		t.Fatalf("binding mutated on failed patch: %q", got)
	}

	// Also verify figure@1 structured scientific binding is hard rejected.
	_, err = rt.ApplyBatch(ir.PatchBatch{
		ExpectRev: &rev,
		Author:    ir.AuthorAgent,
		Ops: []ir.PatchOp{
			{Op: ir.OpRebind, NodeID: "fig_note", Field: "plate_groups", Value: "$doc.plate_1.groups"},
		},
	})
	if err == nil {
		t.Fatalf("expected figure structured binding rejection")
	}
}

// Bonus: DocResolver read-only safety, UpgradeInstanceDef, SnapshotJSON, ValidateActionPermission.
func TestDocAdapterReadOnlyAndUpgradeAndActionPermissions(t *testing.T) {
	src := `---
asterml: "2.1"
id: "sealed-exp"
title: "Sealed Run"
seal:
  design_sha256: "abc123"
  execution_sha256: "def456"
---

` + "```asterlab\n" + `kind: group_table
id: g1
schema: 1
title: Assay Groups
rows:
  - id: ctrl
    name: Control
    role: control
` + "```\n\n```asterlab\n" + `kind: plate
id: p1
schema: 1
title: Assay Plate
format: 96
groups:
  ctrl: [A1, A2, A3]
` + "```\n\n```asterlab-exec\n" + `schema: 1
run_id: run-1
status: completed
checks:
  c1: done
` + "```\n"

	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("asterdoc.Parse: %v", err)
	}
	env, err := asterdoc.ParseEnvelope(src)
	if err != nil {
		t.Fatalf("asterdoc.ParseEnvelope: %v", err)
	}
	graph := asterdoc.BuildSciGraph(doc)
	adapter := NewAsterDocAdapter(doc, graph, env)

	if !adapter.IsSealed() {
		t.Fatalf("expected adapter.IsSealed() == true")
	}
	if err := adapter.WriteDoc("p1", "format", 384); !errors.Is(err, ErrDocReadOnly) {
		t.Fatalf("expected ErrDocReadOnly, got %v", err)
	}
	if err := adapter.WriteDoc("ledger", "status", "tampered"); !errors.Is(err, ErrDocReadOnly) {
		t.Fatalf("expected ErrDocReadOnly for ledger, got %v", err)
	}
	if status, ok := adapter.ResolveDoc("ledger", "status"); !ok || status != "completed" {
		t.Fatalf("ResolveDoc(ledger, status) = (%v, %v)", status, ok)
	}
	if wells, ok := adapter.ResolveDoc("p1", "total_wells"); !ok || wells != 3 {
		t.Fatalf("ResolveDoc(p1, total_wells) = (%v, %v)", wells, ok)
	}
	if capWells, ok := adapter.ResolveDoc("p1", "well_count"); !ok || capWells != 96 {
		t.Fatalf("ResolveDoc(p1, well_count) = (%v, %v)", capWells, ok)
	}

	// UpgradeInstanceDef preserves Layout and locked fields.
	customReg := registry.NewRegistry()
	baseDef := &ir.ComponentDef{
		ID:           "my_assay",
		Version:      1,
		Origin:       ir.OriginCustom,
		Tier:         ir.TierL3,
		Title:        "My Assay v1",
		LockedFields: []string{"unit"},
		PropsSchema: []ir.PropSpec{
			{Name: "unit", Type: ir.PropString, Mutability: ir.MutabilityScientificLocked},
			{Name: "note", Type: ir.PropString, Mutability: ir.MutabilityParamEditable},
		},
	}
	v2Def := baseDef.Clone()
	v2Def.Version = 2
	v2Def.Title = "My Assay v2"
	v2Def.PropsSchema = append(v2Def.PropsSchema, ir.PropSpec{Name: "tag", Type: ir.PropString, Mutability: ir.MutabilityPresentationEditable})
	if err := customReg.RegisterCustom(baseDef); err != nil {
		t.Fatalf("RegisterCustom v1: %v", err)
	}
	if err := customReg.RegisterCustom(v2Def); err != nil {
		t.Fatalf("RegisterCustom v2: %v", err)
	}
	upDoc := &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "upgrade-test",
		Rev:           1,
		Root:          "n1",
		Nodes: map[string]*ir.ComponentInstance{
			"n1": {
				ID:         "n1",
				DefID:      "my_assay",
				DefVersion: 1,
				Origin:     ir.OriginCustom,
				Props:      map[string]any{"unit": "uL", "note": "keep"},
				Layout:     ir.LayoutOverride{Density: ir.DensityOperate, ColSpan: 12},
			},
		},
	}
	rt, err := NewRuntime(upDoc, customReg, nil)
	if err != nil {
		t.Fatalf("NewRuntime upgrade: %v", err)
	}
	beforeLayout, _ := json.Marshal(rt.Doc.Nodes["n1"].Layout)
	if _, err := rt.UpgradeInstanceDef("n1", 2, ir.AuthorHuman); err != nil {
		t.Fatalf("UpgradeInstanceDef: %v", err)
	}
	if rt.Doc.Nodes["n1"].DefVersion != 2 {
		t.Fatalf("expected v2, got v%d", rt.Doc.Nodes["n1"].DefVersion)
	}
	afterLayout, _ := json.Marshal(rt.Doc.Nodes["n1"].Layout)
	if !bytes.Equal(beforeLayout, afterLayout) {
		t.Fatalf("UpgradeInstanceDef altered Layout: %s vs %s", beforeLayout, afterLayout)
	}

	// SnapshotJSON includes rev and locked_fields hints.
	snapBytes, err := rt.SnapshotJSON()
	if err != nil {
		t.Fatalf("SnapshotJSON: %v", err)
	}
	var snapDoc ir.DocumentIR
	if err := json.Unmarshal(snapBytes, &snapDoc); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if snapDoc.Rev != rt.Rev() {
		t.Fatalf("snapshot rev = %d, want %d", snapDoc.Rev, rt.Rev())
	}
	if _, ok := snapDoc.Metadata["locked_fields"]; !ok {
		t.Fatalf("expected metadata.locked_fields in snapshot: %s", snapBytes)
	}

	// ValidateActionPermission checks astercmd registry and lab/read_only permissions.
	if err := ValidateActionPermission(ir.ActionDecl{ID: "a1", CmdName: "doc.append_note", Permission: asterdoc.PermRunReadout}); err != nil {
		t.Fatalf("expected doc.append_note allowed in run.readout: %v", err)
	}
	if err := ValidateActionPermission(ir.ActionDecl{ID: "a2", CmdName: "plate.create", Permission: asterdoc.PermRunReadout}); err == nil {
		t.Fatalf("expected plate.create blocked in run.readout")
	}
	if err := ValidateActionPermission(ir.ActionDecl{ID: "a3", CmdName: "does.not.exist", Permission: asterdoc.PermDocumentEdit}); err == nil {
		t.Fatalf("expected unknown command rejected")
	}
	if err := ValidateActionPermission(ir.ActionDecl{ID: "a4", CmdName: "doc.append_note", Permission: "read_only"}); err == nil {
		t.Fatalf("expected mutating command rejected under read_only")
	}
}

func TestLiveDocAdapterReadWriteAndUndo(t *testing.T) {
	src := `---
asterml: "2.1"
title: Live Adapter Test
---

` + "```asterlab" + `
kind: param_table
id: drug_params
schema: 1
rows:
  - key: top_conc
    value: 100
    unit: uM
` + "```" + `

` + "```asterlab" + `
kind: group_table
id: gt_live
schema: 1
rows:
  - id: tx_low
    name: Low
    role: treatment
  - id: tx_high
    name: High
    role: treatment
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p_dose
schema: 1
format: 12
groups:
  tx_low: [A1, A2]
  tx_high: [A3, A4]
roles:
  A4: blank
fill_ops:
  - id: op1
    kind: serial_dilution
    wells: [A1, A2, A3]
    layer: concentration
    top_ref: $param.top_conc
    factor: 2
    unit: uM
` + "```" + `
`
	eng, err := docengine.New(src)
	if err != nil {
		t.Fatalf("docengine.New: %v", err)
	}
	adapter := NewLiveDocAdapter(eng)

	// Live scope_count(<g1,g2>) excludes blank A4.
	if cnt, ok := adapter.ResolveDoc("p_dose", "scope_count(tx_low,tx_high)"); !ok || cnt != 3 {
		t.Fatalf("scope_count = (%v, %v), want (3, true)", cnt, ok)
	}
	// Live param read.
	if v, ok := adapter.ResolveDoc("param", "top_conc"); !ok || v != float64(100) {
		t.Fatalf("param top_conc = (%v, %v), want (100, true)", v, ok)
	}
	// Live provenance read.
	if p, ok := adapter.ResolveDoc("p_dose", "provenance.A2.concentration"); !ok || p.(asterdoc.CellProvenance).EffectiveVal != "50 uM" {
		t.Fatalf("provenance.A2.concentration = (%+v, %v), want 50 uM", p, ok)
	}
	// Live WriteDoc routes through DocEngine.ApplyTx!
	if err := adapter.WriteDoc("param", "top_conc", 50); err != nil {
		t.Fatalf("live WriteDoc param failed: %v", err)
	}
	if v, ok := adapter.ResolveDoc("param", "top_conc"); !ok || v != float64(50) {
		t.Fatalf("after WriteDoc param top_conc = (%v, %v), want (50, true)", v, ok)
	}
	if p, ok := adapter.ResolveDoc("p_dose", "provenance.A2.concentration"); !ok || p.(asterdoc.CellProvenance).EffectiveVal != "25 uM" {
		t.Fatalf("after WriteDoc provenance.A2.concentration = (%+v, %v), want 25 uM", p, ok)
	}
	// Undo reverts live adapter view cleanly!
	if _, err := eng.Undo(); err != nil {
		t.Fatalf("eng.Undo: %v", err)
	}
	if v, ok := adapter.ResolveDoc("param", "top_conc"); !ok || v != float64(100) {
		t.Fatalf("after Undo param top_conc = (%v, %v), want (100, true)", v, ok)
	}
	// Ledger remains immutable even with live DocEngine.
	if err := adapter.WriteDoc("ledger", "status", "hacked"); !errors.Is(err, ErrDocReadOnly) {
		t.Fatalf("expected ErrDocReadOnly for ledger, got %v", err)
	}
}
