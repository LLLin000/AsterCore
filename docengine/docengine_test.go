package docengine

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
)

func sampleDecision4Doc() string {
	return `---
asterml: "2.1"
id: exp-decision-4
title: Drug X Serial Dilution
---

` + "```asterlab" + `
kind: param_table
id: drug_params
schema: 1
rows:
  - key: top_conc
    label: Drug X Top Conc
    value: 100
    unit: uM
  - key: well_vol
    label: Well Volume
    value: 100
    unit: uL
` + "```" + `

` + "```asterlab" + `
kind: group_table
id: gt_main
schema: 1
rows:
  - id: tx_grad
    name: Gradient
    role: treatment
  - id: vehicle
    name: Vehicle
    role: control
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p_dose
schema: 1
format: 96
groups:
  vehicle: [A7, A8, A9]
roles:
  A7: blank
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc_grad_prep
schema: 1
mode: serial_dilution
title: Drug X Gradient Prep
inputs:
  target_ref:
    container_id: p_dose
    scope: specific_groups
    group_ids: [tx_grad]
  top_conc: "@param.top_conc"
  conc_unit: uM
  dilution_factor: 2
  steps_count: 6
  target_step_volume_ul: "@param.well_vol"
  dead_volume_ul: 20
  replicates: 1
  mode: minimal_waste
` + "```" + `
`
}

func TestDecision4EndToEndPinSurvivesParametricEditAndUnpinRestores(t *testing.T) {
	eng, err := New(sampleDecision4Doc())
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	if eng.Rev() != 1 {
		t.Fatalf("initial Rev = %d, want 1", eng.Rev())
	}

	// Step 1: MatrixBrush drops serial_dilution FillOp across A1..A6 (100 uM / 2).
	res1, err := eng.ApplyTx(TxRequest{
		ExpectRev: 1,
		Author:    "human",
		Mode:      "design",
		Commands: []TxCommand{
			ApplyPlateFillOpCmd{
				PlateID: "p_dose",
				Op: asterdoc.FillOp{
					ID:      "op_grad_a1_a6",
					Kind:    "serial_dilution",
					Wells:   []string{"A1:A6"},
					GroupID: "tx_grad",
					Layer:   "concentration",
					TopRef:  "$param.top_conc",
					Factor:  2,
					Unit:    "uM",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Step 1 ApplyTx failed: %v", err)
	}
	if res1.Rev != 2 || !res1.Applied {
		t.Fatalf("unexpected Step 1 result: %+v", res1)
	}
	wantStep1 := map[string]string{
		"A1": "100 uM", "A2": "50 uM", "A3": "25 uM", "A4": "12.5 uM", "A5": "6.25 uM", "A6": "3.125 uM",
	}
	for well, want := range wantStep1 {
		p := res1.Snapshot.Provenance[provKey("p_dose", well, "concentration")]
		if p.EffectiveVal != want || p.SourceKind != "derived" {
			t.Fatalf("Step 1 %s provenance = %+v, want %q derived", well, p, want)
		}
	}
	doc1, err := asterdoc.Parse(eng.Source())
	if err != nil {
		t.Fatalf("re-parse after Step 1 failed: %v", err)
	}
	p1, _ := doc1.PlateByID("p_dose")
	if p1.CacheMeta == nil || !strings.HasPrefix(p1.CacheMeta.SolverDigest, "sha256:") {
		t.Fatalf("expected inline CacheMeta.SolverDigest, got %+v", p1.CacheMeta)
	}
	digest1 := p1.CacheMeta.SolverDigest

	// Step 2: Human pins A4 = 15 uM.
	res2, err := eng.ApplyTx(TxRequest{
		ExpectRev: 2,
		Author:    "human",
		Mode:      "design",
		Commands: []TxCommand{
			SetCellOverrideCmd{
				PlateID: "p_dose",
				Well:    "A4",
				Layer:   "concentration",
				Value:   "15 uM",
				Pin:     true,
				Reason:  "Match IC50 literature point",
			},
		},
	})
	if err != nil {
		t.Fatalf("Step 2 pin failed: %v", err)
	}
	a4Prov := res2.Snapshot.Provenance[provKey("p_dose", "A4", "concentration")]
	if a4Prov.EffectiveVal != "15 uM" || !a4Prov.Pinned || !a4Prov.DivergesFrom || a4Prov.RuleValue != "12.5 uM" {
		t.Fatalf("Step 2 A4 provenance mismatch: %+v", a4Prov)
	}

	// Step 3: Change top_conc to 50 uM -> A1,A2,A3,A5,A6 update; A4 stays 15 uM with DivergesFrom=true!
	res3, err := eng.ApplyTx(TxRequest{
		ExpectRev: 3,
		Author:    "human",
		Mode:      "design",
		Commands: []TxCommand{
			SetRuleParamCmd{
				ModuleID: "drug_params",
				Key:      "top_conc",
				Value:    asterdoc.QuantityVal{Value: 50, Unit: "uM"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Step 3 top_conc edit failed: %v", err)
	}
	wantStep3 := map[string]string{
		"A1": "50 uM", "A2": "25 uM", "A3": "12.5 uM", "A4": "15 uM", "A5": "3.125 uM", "A6": "1.5625 uM",
	}
	for well, want := range wantStep3 {
		p := res3.Snapshot.Provenance[provKey("p_dose", well, "concentration")]
		if p.EffectiveVal != want {
			t.Fatalf("Step 3 %s = %q, want %q (prov=%+v)", well, p.EffectiveVal, want, p)
		}
	}
	a4After := res3.Snapshot.Provenance[provKey("p_dose", "A4", "concentration")]
	if !a4After.Pinned || !a4After.DivergesFrom || a4After.RuleValue != "6.25 uM" {
		t.Fatalf("Step 3 A4 pin/divergence mismatch: %+v", a4After)
	}
	doc3, _ := asterdoc.Parse(eng.Source())
	p3, _ := doc3.PlateByID("p_dose")
	if p3.CacheMeta == nil || p3.CacheMeta.SolverDigest == digest1 {
		t.Fatalf("expected CacheMeta.SolverDigest to update after top_conc change")
	}
	if p3.Layers["concentration"]["A4"] != "15 uM" || p3.Layers["concentration"]["A5"] != "3.125 uM" {
		t.Fatalf("inline materialized layers mismatch: %+v", p3.Layers["concentration"])
	}
	// Calculator output updated synchronously.
	sdOut, ok := res3.Snapshot.SolverOuts[calcNodeID("calc_grad_prep")].(scimath.SerialDilutionResult)
	if !ok || !sdOut.Valid || math.Abs(sdOut.Steps[0].Concentration-50) > 1e-9 {
		t.Fatalf("calculator serial_dilution not synced to top_conc=50: %+v", res3.Snapshot.SolverOuts[calcNodeID("calc_grad_prep")])
	}

	// Step 4: Unpin A4 restores rule value 6.25 uM!
	res4, err := eng.ApplyTx(TxRequest{
		ExpectRev: res3.Rev,
		Author:    "human",
		Mode:      "design",
		Commands: []TxCommand{
			UnpinOverrideCmd{PlateID: "p_dose", Well: "A4", Layer: "concentration"},
		},
	})
	if err != nil {
		t.Fatalf("Step 4 unpin failed: %v", err)
	}
	a4Restored := res4.Snapshot.Provenance[provKey("p_dose", "A4", "concentration")]
	if a4Restored.EffectiveVal != "6.25 uM" || a4Restored.Pinned || a4Restored.DivergesFrom {
		t.Fatalf("Step 4 A4 unpin mismatch: %+v", a4Restored)
	}
}

func TestAsymmetricPinPolicyHumanSkipsAgentAborts(t *testing.T) {
	if DefaultPinPolicy("agent") != PolicyAbortOnPinned {
		t.Fatalf("agent default policy must be PolicyAbortOnPinned")
	}
	if DefaultPinPolicy("human") != PolicySkipPinned || DefaultPinPolicy("system") != PolicySkipPinned {
		t.Fatalf("human/system default policy must be PolicySkipPinned")
	}

	eng, err := New(sampleDecision4Doc())
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	_, err = eng.ApplyTx(TxRequest{
		ExpectRev: 1,
		Author:    "human",
		Commands: []TxCommand{
			SetCellOverrideCmd{PlateID: "p_dose", Well: "A4", Layer: "concentration", Value: "15 uM", Pin: true},
		},
	})
	if err != nil {
		t.Fatalf("pin A4 failed: %v", err)
	}

	fillCmd := ApplyPlateFillOpCmd{
		PlateID: "p_dose",
		Op: asterdoc.FillOp{
			ID:     "op_bulk",
			Kind:   "serial_dilution",
			Wells:  []string{"A1:A6"},
			Layer:  "concentration",
			TopRef: "$param.top_conc",
			Factor: 2,
			Unit:   "uM",
		},
	}

	// Agent default (PolicyAbortOnPinned) MUST reject atomically with ErrPinnedWellConflict["A4"].
	_, err = eng.ApplyTx(TxRequest{
		ExpectRev: eng.Rev(),
		Author:    "agent",
		Commands:  []TxCommand{fillCmd},
	})
	var pinErr *ErrPinnedWellConflict
	if !errors.As(err, &pinErr) || !reflect.DeepEqual(pinErr.Wells, []string{"A4"}) {
		t.Fatalf("expected ErrPinnedWellConflict([A4]), got %v", err)
	}

	// Human default (PolicySkipPinned) succeeds, skips A4, records SkippedPinned, and preserves A4=15 uM!
	hRes, err := eng.ApplyTx(TxRequest{
		ExpectRev: eng.Rev(),
		Author:    "human",
		Commands:  []TxCommand{fillCmd},
	})
	if err != nil {
		t.Fatalf("human SkipPinned failed: %v", err)
	}
	if !reflect.DeepEqual(hRes.SkippedPinned, []string{"A4"}) {
		t.Fatalf("SkippedPinned = %v, want [A4]", hRes.SkippedPinned)
	}
	if got := hRes.Snapshot.Provenance[provKey("p_dose", "A4", "concentration")].EffectiveVal; got != "15 uM" {
		t.Fatalf("A4 overwritten: got %q, want 15 uM", got)
	}
}

func TestExcludedAndBlankWellsSkippedBySerialDilution(t *testing.T) {
	src := `---
asterml: "2.1"
title: Skip Blank Excluded
---
` + "```asterlab" + `
kind: group_table
id: gt_skip
schema: 1
rows:
  - id: g1
    name: G1
    role: treatment
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p1
schema: 1
format: 12
groups:
  g1: [A1, A2, A3, A4]
roles:
  A2: blank
excluded_wells: [A3]
fill_ops:
  - id: op1
    kind: serial_dilution
    wells: [A1, A2, A3, A4]
    layer: concentration
    top_val:
      value: 100
      unit: uM
    factor: 2
    unit: uM
` + "```" + `
`
	eng, err := New(src)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	snap := eng.Snapshot()
	if got := snap.Provenance[provKey("p1", "A1", "concentration")].EffectiveVal; got != "100 uM" {
		t.Fatalf("A1 = %q, want 100 uM", got)
	}
	if got := snap.Provenance[provKey("p1", "A4", "concentration")].EffectiveVal; got != "50 uM" {
		t.Fatalf("A4 = %q, want 50 uM (skipping blank A2 and excluded A3)", got)
	}
	if _, exists := snap.Provenance[provKey("p1", "A2", "concentration")]; exists {
		t.Fatalf("blank well A2 should not receive concentration fill")
	}
	if _, exists := snap.Provenance[provKey("p1", "A3", "concentration")]; exists {
		t.Fatalf("excluded well A3 should not receive concentration fill")
	}
}

func TestDragSessionCoalescingUndoAndCancel(t *testing.T) {
	eng, err := New(sampleDecision4Doc())
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	_, err = eng.ApplyTx(TxRequest{
		Author: "human",
		Commands: []TxCommand{
			ApplyPlateFillOpCmd{
				PlateID: "p_dose",
				Op: asterdoc.FillOp{
					ID: "op_grad", Kind: "serial_dilution", Wells: []string{"A1:A6"},
					Layer: "concentration", TopRef: "$param.top_conc", Factor: 2, Unit: "uM",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("setup fill op failed: %v", err)
	}
	baseRev := eng.Rev()
	baseUndo := eng.UndoCount()

	ds, err := eng.BeginDrag("param:top_conc", baseRev)
	if err != nil {
		t.Fatalf("BeginDrag failed: %v", err)
	}
	var lastSnap *EvalSnapshot
	for i := 1; i <= 60; i++ {
		lastSnap, err = ds.Preview(SetRuleParamCmd{
			ModuleID: "drug_params",
			Key:      "top_conc",
			Value:    asterdoc.QuantityVal{Value: float64(100 - i), Unit: "uM"},
		})
		if err != nil {
			t.Fatalf("Preview #%d failed: %v", i, err)
		}
		if !lastSnap.Ephemeral || eng.Rev() != baseRev || eng.UndoCount() != baseUndo {
			t.Fatalf("Preview #%d violated ephemeral contract: ephem=%v rev=%d undo=%d", i, lastSnap.Ephemeral, eng.Rev(), eng.UndoCount())
		}
	}
	if got := lastSnap.Provenance[provKey("p_dose", "A1", "concentration")].EffectiveVal; got != "40 uM" {
		t.Fatalf("final preview A1 = %q, want 40 uM", got)
	}

	commitRes, err := ds.Commit("human", "design")
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if commitRes.Rev != baseRev+1 || eng.UndoCount() != baseUndo+1 {
		t.Fatalf("expected exactly 1 commit & 1 undo entry: rev=%d undo=%d", commitRes.Rev, eng.UndoCount())
	}

	// Undo reverts the entire 60-frame drag in one step.
	undoRes, err := eng.Undo()
	if err != nil || !undoRes.Applied {
		t.Fatalf("Undo failed: %+v err=%v", undoRes, err)
	}
	if got := undoRes.Snapshot.Provenance[provKey("p_dose", "A1", "concentration")].EffectiveVal; got != "100 uM" {
		t.Fatalf("after Undo A1 = %q, want 100 uM", got)
	}

	// Cancel leaves Rev and Undo stack completely untouched.
	revBeforeCancel := eng.Rev()
	undoBeforeCancel := eng.UndoCount()
	ds2, err := eng.BeginDrag("param:top_conc", revBeforeCancel)
	if err != nil {
		t.Fatalf("BeginDrag #2 failed: %v", err)
	}
	if _, err := ds2.Preview(SetRuleParamCmd{ModuleID: "drug_params", Key: "top_conc", Value: asterdoc.QuantityVal{Value: 12, Unit: "uM"}}); err != nil {
		t.Fatalf("Preview cancel failed: %v", err)
	}
	ds2.Cancel()
	if eng.Rev() != revBeforeCancel || eng.UndoCount() != undoBeforeCancel {
		t.Fatalf("Cancel mutated rev/undo")
	}
}

func TestExpectRevAndSealedDesignAndRecordActualParam(t *testing.T) {
	eng, err := New(sampleDecision4Doc())
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	_, err = eng.ApplyTx(TxRequest{
		ExpectRev: 99,
		Author:    "agent",
		Commands: []TxCommand{
			SetRuleParamCmd{ModuleID: "drug_params", Key: "top_conc", Value: asterdoc.QuantityVal{Value: 10, Unit: "uM"}},
		},
	})
	var revErr *ErrRevConflict
	if !errors.As(err, &revErr) || revErr.ExpectRev != 99 || revErr.ActualRev != 1 {
		t.Fatalf("expected ErrRevConflict(99, 1), got %v", err)
	}

	// Stratum-3 sealed document blocks Design edits, allows RecordActualParamCmd.
	sealedSrc := `---
asterml: "2.1"
id: sealed-run-1
title: Sealed Experiment
seal:
  design_sha256: "abc123def456"
  frozen_at: "2026-12-22T09:00:00Z"
---

` + "```asterlab" + `
kind: param_table
id: drug_params
schema: 1
rows:
  - key: top_conc
    label: Top Conc
    value: 100
    unit: uM
` + "```" + `

` + "```asterlab-exec" + `
schema: 1
run_id: run-1
status: running
` + "```" + `
`
	sEng, err := New(sealedSrc)
	if err != nil {
		t.Fatalf("New sealed failed: %v", err)
	}
	if !sEng.IsSealed() {
		t.Fatal("expected IsSealed() == true")
	}
	_, err = sEng.ApplyTx(TxRequest{
		Author: "human",
		Mode:   "design",
		Commands: []TxCommand{
			SetRuleParamCmd{ModuleID: "drug_params", Key: "top_conc", Value: asterdoc.QuantityVal{Value: 50, Unit: "uM"}},
		},
	})
	var sealErr *ErrSealedDesign
	if !errors.As(err, &sealErr) {
		t.Fatalf("expected ErrSealedDesign, got %v", err)
	}

	actRes, err := sEng.ApplyTx(TxRequest{
		Author: "human",
		Mode:   "run",
		Commands: []TxCommand{
			RecordActualParamCmd{ModuleID: "drug_params", Key: "top_conc", Actual: asterdoc.QuantityVal{Value: 98.5, Unit: "uM"}},
		},
	})
	if err != nil || !actRes.Applied {
		t.Fatalf("RecordActualParamCmd on sealed doc failed: %+v err=%v", actRes, err)
	}
	if got := actRes.Snapshot.Derived["param.top_conc"]; got != 98.5 {
		t.Fatalf("actual param.top_conc = %v, want 98.5", got)
	}
}

func TestDryRunAndScopeConflictAndModeLabShield(t *testing.T) {
	src := `---
asterml: "2.1"
title: Scope & DryRun
---

` + "```asterlab" + `
kind: param_table
id: p_tbl
schema: 1
rows:
  - key: top_conc
    value: 100
    unit: uM
` + "```" + `

` + "```asterlab" + `
kind: group_table
id: gt_scope
schema: 1
rows:
  - id: g1
    name: G1
    role: treatment
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p1
schema: 1
format: 12
groups:
  g1: [A1, A2, A3]
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: c1
schema: 1
mode: ratio_dilution
inputs:
  ratio_denom: 10
  final_volume: 500
` + "```" + `
`
	eng, err := New(src)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	// DryRun does not bump Rev or push Undo.
	dry, err := eng.ApplyTx(TxRequest{
		DryRun: true,
		Author: "agent",
		Commands: []TxCommand{
			SetRuleParamCmd{ModuleID: "p_tbl", Key: "top_conc", Value: asterdoc.QuantityVal{Value: 25, Unit: "uM"}},
		},
	})
	if err != nil || !dry.DryRun || dry.Applied || eng.Rev() != 1 || eng.UndoCount() != 0 {
		t.Fatalf("DryRun violated contract: %+v err=%v rev=%d undo=%d", dry, err, eng.Rev(), eng.UndoCount())
	}
	// ModeLabShield blocks edit commands in run mode.
	_, err = eng.ApplyTx(TxRequest{
		Mode:   "run",
		Author: "human",
		Commands: []TxCommand{
			SetRuleParamCmd{ModuleID: "p_tbl", Key: "top_conc", Value: asterdoc.QuantityVal{Value: 50, Unit: "uM"}},
		},
	})
	var modeErr *ErrModeLabShield
	if !errors.As(err, &modeErr) {
		t.Fatalf("expected ErrModeLabShield, got %v", err)
	}
	// SCOPE_CONFLICT when binding target_ref over explicit final_volume without ClearExplicitVolume.
	_, err = eng.ApplyTx(TxRequest{
		Author: "agent",
		Commands: []TxCommand{
			RebindTargetScopeCmd{
				CalcID: "c1",
				Ref: asterdoc.OperationTargetRef{
					ContainerID: "p1",
					Scope:       asterdoc.ScopeSpecificGroups,
					GroupIDs:    []string{"g1"},
				},
			},
		},
	})
	var scopeErr *ErrScopeConflict
	if !errors.As(err, &scopeErr) {
		t.Fatalf("expected ErrScopeConflict, got %v", err)
	}
}

func BenchmarkDragSessionPreview(b *testing.B) {
	eng, err := New(sampleDecision4Doc())
	if err != nil {
		b.Fatalf("New failed: %v", err)
	}
	_, err = eng.ApplyTx(TxRequest{
		Author: "human",
		Commands: []TxCommand{
			ApplyPlateFillOpCmd{
				PlateID: "p_dose",
				Op: asterdoc.FillOp{
					ID:      "op_grad_full",
					Kind:    "serial_dilution",
					Wells:   []string{"A1:H12"},
					GroupID: "tx_grad",
					Layer:   "concentration",
					TopRef:  "$param.top_conc",
					Factor:  1.5,
					Unit:    "uM",
				},
			},
		},
	})
	if err != nil {
		b.Fatalf("setup 96-well fill op failed: %v", err)
	}
	ds, err := eng.BeginDrag("param:top_conc", eng.Rev())
	if err != nil {
		b.Fatalf("BeginDrag failed: %v", err)
	}
	defer ds.Cancel()

	b.ResetTimer()
	start := time.Now()
	for i := 0; i < b.N; i++ {
		val := 10.0 + float64(i%90)
		if _, err := ds.Preview(SetRuleParamCmd{
			ModuleID: "drug_params",
			Key:      "top_conc",
			Value:    asterdoc.QuantityVal{Value: val, Unit: "uM"},
		}); err != nil {
			b.Fatalf("Preview failed: %v", err)
		}
	}
	elapsed := time.Since(start)
	if b.N > 0 && elapsed/time.Duration(b.N) >= 4*time.Millisecond {
		b.Fatalf("average preview %v exceeded 4ms budget", elapsed/time.Duration(b.N))
	}
	_ = fmt.Sprintf("%v", elapsed)
}
