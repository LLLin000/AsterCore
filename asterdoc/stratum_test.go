package asterdoc

import (
	"math"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/scimath"
	"gopkg.in/yaml.v3"
)

func TestPlateStratumRoundTripAndNormalization(t *testing.T) {
	src := `---
asterml: "2.1"
title: Stratum RoundTrip
---

` + "```asterlab" + `
kind: group_table
id: gt_dose
schema: 1
rows:
  - id: tx_grad
    name: Gradient
    role: treatment
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p_dose
schema: 1
format: 96
groups:
  tx_grad: [a1, a2, a3, a4, a5, a6]
pinned_wells: [a4, " A4 ", a2]
fill_ops:
  - id: op_grad_1
    kind: serial_dilution
    wells: ["a1", "a6"]
    group_id: tx_grad
    layer: concentration
    top_ref: $param.top_conc
    top_val:
      value: 100
      unit: uM
    factor: 2
    unit: uM
overrides:
  - well: a4
    layer: concentration
    value: "15 uM"
    pinned: true
    reason: Match IC50 literature point
    author: human
    supersedes_op: op_grad_1
  - well: a4
    layer: concentration
    value: "16 uM"
    pinned: true
    reason: Updated manual value
    author: human
    supersedes_op: op_grad_1
cache_meta:
  engine_version: docengine/v2
  solver_digest: sha256:9f2a1c8b
  dirty: false
layers:
  concentration:
    A1: "100 uM"
    A4: "16 uM"
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	p, ok := doc.PlateByID("p_dose")
	if !ok {
		t.Fatal("plate p_dose not found")
	}
	if len(p.PinnedWells) != 2 || p.PinnedWells[0] != "A4" || p.PinnedWells[1] != "A2" {
		t.Fatalf("expected normalized deduplicated PinnedWells [A4 A2], got %v", p.PinnedWells)
	}
	if len(p.FillOps) != 1 || p.FillOps[0].ID != "op_grad_1" || !p.FillOps[0].IsEnabled() {
		t.Fatalf("unexpected FillOps: %+v", p.FillOps)
	}
	if p.FillOps[0].Wells[0] != "A1" || p.FillOps[0].Wells[1] != "A6" {
		t.Fatalf("expected uppercased FillOp wells, got %v", p.FillOps[0].Wells)
	}
	if len(p.Overrides) != 1 || p.Overrides[0].Well != "A4" || p.Overrides[0].Value != "16 uM" {
		t.Fatalf("expected deduplicated latest Override A4=16 uM, got %+v", p.Overrides)
	}
	if p.CacheMeta == nil || p.CacheMeta.EngineVersion != "docengine/v2" || p.CacheMeta.SolverDigest != "sha256:9f2a1c8b" {
		t.Fatalf("unexpected CacheMeta: %+v", p.CacheMeta)
	}

	raw, err := yaml.Marshal(p)
	if err != nil {
		t.Fatalf("yaml.Marshal failed: %v", err)
	}
	var p2 Plate
	if err := yaml.Unmarshal(raw, &p2); err != nil {
		t.Fatalf("yaml.Unmarshal failed: %v", err)
	}
	if len(p2.FillOps) != 1 || len(p2.Overrides) != 1 || p2.CacheMeta == nil {
		t.Fatalf("round-trip lost Stratum fields: %+v", p2)
	}

	// UpdatePlate must preserve PinnedWells, FillOps, Overrides, CacheMeta.
	updatedSrc, err := doc.UpdatePlate("p_dose", map[string][]string{
		"tx_grad": {"A1", "A2", "A3", "A5", "A6"},
	})
	if err != nil {
		t.Fatalf("UpdatePlate failed: %v", err)
	}
	doc2, err := Parse(updatedSrc)
	if err != nil {
		t.Fatalf("re-parse after UpdatePlate failed: %v", err)
	}
	p3, _ := doc2.PlateByID("p_dose")
	if len(p3.PinnedWells) != 2 || len(p3.FillOps) != 1 || len(p3.Overrides) != 1 || p3.CacheMeta == nil {
		t.Fatalf("UpdatePlate dropped Stratum/Pin fields: pinned=%v fill_ops=%d overrides=%d cache=%v",
			p3.PinnedWells, len(p3.FillOps), len(p3.Overrides), p3.CacheMeta)
	}
}

func TestLegacyPlateWithoutStratumFieldsParsesCleanly(t *testing.T) {
	src := `---
asterml: "2.1"
title: Legacy Plate
---

` + "```asterlab" + `
kind: group_table
id: gt_legacy
schema: 1
rows:
  - id: ctrl
    name: Control
    role: control
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p_legacy
schema: 1
format: 12
groups:
  ctrl: [A1, A2, A3]
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	p, ok := doc.PlateByID("p_legacy")
	if !ok {
		t.Fatal("plate not found")
	}
	if len(p.FillOps) != 0 || len(p.Overrides) != 0 || p.CacheMeta != nil || len(p.PinnedWells) != 0 {
		t.Fatalf("expected nil/empty Stratum fields on legacy plate, got %+v", p)
	}
}

func TestSciGraphKahnDAGReverseOrderAndNestedSteps(t *testing.T) {
	// Calculator B appears ABOVE calculator A in the document, and calculator A is nested inside step@1.blocks[]!
	src := `---
asterml: "2.1"
title: Reverse Order DAG
---

` + "```asterlab" + `
kind: calculator
id: calc_b
schema: 1
title: Downstream B
mode: formula
rows:
  - key: upstream_v
    label: From A
    value: "@calc.calc_a.total"
    unit: uL
  - key: doubled
    label: Doubled
    formula: "upstream_v * 2"
    unit: uL
` + "```" + `

` + "```asterlab" + `
kind: step
id: step_1
schema: 1
title: Nested Step
execution: executable
blocks:
  - kind: calculator
    id: calc_a
    schema: 1
    title: Upstream A (nested)
    mode: formula
    rows:
      - key: base
        label: Base
        value: 50
        unit: uL
      - key: total
        label: Total
        formula: "base + 10"
        unit: uL
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	g := BuildSciGraph(doc)
	if len(g.CalcCycleErrors) != 0 {
		t.Fatalf("unexpected cycle errors: %v", g.CalcCycleErrors)
	}
	found := false
	for _, co := range g.CalcOutputs {
		if co.ModuleID == "calc_b" && co.Key == "doubled" {
			if math.Abs(co.Amount-120) > 1e-6 {
				t.Fatalf("calc_b.doubled = %v, want 120", co.Amount)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("calc_b.doubled missing from CalcOutputs: %+v", g.CalcOutputs)
	}
}

func TestSciGraphKahnDAGDetectsCycle(t *testing.T) {
	src := `---
asterml: "2.1"
title: Cycle DAG
---

` + "```asterlab" + `
kind: calculator
id: calc_a
schema: 1
title: A
mode: formula
rows:
  - key: x
    label: X
    value: "@calc.calc_b.y"
    unit: uL
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc_b
schema: 1
title: B
mode: formula
rows:
  - key: y
    label: Y
    value: "@calc.calc_a.x"
    unit: uL
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	g := BuildSciGraph(doc)
	if len(g.CalcCycleErrors) == 0 {
		t.Fatalf("expected cycle error in CalcCycleErrors, got none")
	}
	if !strings.Contains(g.CalcCycleErrors[0], "->") {
		t.Fatalf("expected cycle path arrow in %q", g.CalcCycleErrors[0])
	}
}

func TestSerialDilutionUnifiedWithSciMath(t *testing.T) {
	data := map[string]any{
		"kind": "calculator",
		"id":   "calc_sd",
		"mode": "serial_dilution",
		"inputs": map[string]any{
			"top_conc":              100.0,
			"conc_unit":             "uM",
			"dilution_factor":       2.0,
			"steps_count":           4,
			"target_step_volume_ul": 100.0,
			"dead_volume_ul":        20.0,
			"replicates":            1,
			"mode":                  "minimal_waste",
		},
	}
	res := EvalCalculatorWithActuals(nil, data, nil)
	if res.Err != nil {
		t.Fatalf("EvalCalculatorWithActuals failed: %v", res.Err)
	}
	want := scimath.ComputeSerialDilution(scimath.SerialDilutionInput{
		TopConc:            100,
		ConcUnit:           "uM",
		DilutionFactor:     2,
		Steps:              4,
		TargetStepVolumeUL: 100,
		DeadVolumeUL:       20,
		Replicates:         1,
		Mode:               "minimal_waste",
	})
	if len(res.Rows) != len(want.Steps) {
		t.Fatalf("rows len = %d, want %d", len(res.Rows), len(want.Steps))
	}
	for i, st := range want.Steps {
		if math.Abs(res.Rows[i].Amount-round4(st.TransferInUL)) > 1e-6 {
			t.Fatalf("step %d TransferInUL = %v, want %v", i, res.Rows[i].Amount, round4(st.TransferInUL))
		}
	}
}

func TestCalcContextVarsMatchSciGraphBlankAndExcluded(t *testing.T) {
	src := `---
asterml: "2.1"
title: Well Count Parity
---

` + "```asterlab" + `
kind: group_table
id: gt_p1
schema: 1
rows:
  - id: tx
    name: Treatment
    role: treatment
  - id: blk
    name: Blank
    role: control
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p1
schema: 1
format: 12
groups:
  tx: [A1, A2, A3, A4]
  blk: [B1, B2]
roles:
  B1: blank
  B2: blank
excluded_wells: [A4]
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	vars, _, _ := collectCalcContextVarsWithUnits(doc, nil)
	if vars["plate_wells"] != 5 {
		t.Fatalf("plate_wells = %v, want 5 (excluded A4 skipped)", vars["plate_wells"])
	}
	if vars["plate_sample_wells"] != 3 {
		t.Fatalf("plate_sample_wells = %v, want 3", vars["plate_sample_wells"])
	}
	if vars["group_tx_wells"] != 3 {
		t.Fatalf("group_tx_wells = %v, want 3 (excluded A4)", vars["group_tx_wells"])
	}
	if vars["group_blk_wells"] != 0 {
		t.Fatalf("group_blk_wells = %v, want 0 (blank role wells excluded)", vars["group_blk_wells"])
	}
}

func TestRelayoutRespectsPinnedWells(t *testing.T) {
	src := `---
asterml: "2.1"
title: Pin Protection
---

` + "```asterlab" + `
kind: group_table
id: gt_pin
schema: 1
rows:
  - id: g1
    name: G1
    role: treatment
  - id: g2
    name: G2
    role: treatment
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p1
schema: 1
format: 12
groups:
  g1: [A1, A2, A3]
  g2: [B1, B2, B3]
roles:
  B2: positive_control
pinned_wells: [b2]
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	p, _ := doc.PlateByID("p1")
	patch, diff, err := RelayoutExistingPlateWithDiff(doc, p, LayoutRowMajor, false)
	if err != nil {
		t.Fatalf("RelayoutExistingPlateWithDiff failed: %v", err)
	}
	if diff == nil {
		t.Fatal("expected non-nil LayoutDiffPreview")
	}
	roles, _ := patch["roles"].(map[string]string)
	if roles["B2"] != "positive_control" {
		t.Fatalf("pinned well B2 role not preserved: %v", roles)
	}
	groups, _ := patch["groups"].(map[string][]string)
	foundB2 := false
	for _, w := range groups["g2"] {
		if w == "B2" {
			foundB2 = true
		}
	}
	if !foundB2 {
		t.Fatalf("pinned well B2 moved out of g2: %v", groups)
	}
	// Verify PreservePinnedAndAssignSampleIDs keeps custom pinned sample/rep untouched.
	pCopy := *p
	pCopy.Samples = map[string]string{"B2": "custom-pinned-sample"}
	pCopy.Replicates = map[string]int{"B2": 9}
	samples, reps := PreservePinnedAndAssignSampleIDs(&pCopy, doc.GroupList(), groups)
	if samples["B2"] != "custom-pinned-sample" || reps["B2"] != 9 {
		t.Fatalf("pinned well B2 sample/rep not preserved: sample=%q rep=%d", samples["B2"], reps["B2"])
	}
}

func TestPlateGroupWellsReactiveReference(t *testing.T) {
	src := `---
asterml: "2.1"
title: Group Wells Reactive Ref
---

` + "```asterlab" + `
kind: group_table
id: gt_1
schema: 1
rows:
  - id: tx_low
    name: Low
    role: treatment
  - id: tx_high
    name: High
    role: treatment
  - id: ctrl
    name: Control
    role: control
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p_dose
schema: 1
format: 12
groups:
  tx_low: [A1, A2, A3]
  tx_high: [A4, B1, B2]
  ctrl: [B3, B4]
roles:
  B2: blank
excluded_wells: [A3]
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc_sub
schema: 1
mode: formula
title: Subset Prep
rows:
  - key: n_wells
    label: Target Wells
    value: "@plate.p_dose.group_wells(tx_high, tx_low)"
    unit: wells
  - key: total_ul
    label: Total Volume
    formula: "n_wells * 100"
    unit: uL
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	g := BuildSciGraph(doc)
	cnt, ok := g.ResolvePlateGroupWellsCount("p_dose", []string{"tx_low", "tx_high"})
	if !ok || cnt != 4 {
		t.Fatalf("ResolvePlateGroupWellsCount = (%d, %v), want (4, true)", cnt, ok)
	}
	var gotTotal float64
	found := false
	for _, co := range g.CalcOutputs {
		if co.ModuleID == "calc_sub" && co.Key == "total_ul" {
			gotTotal = co.Amount
			found = true
		}
	}
	if !found || gotTotal != 400 {
		t.Fatalf("calc_sub.total_ul = (%v, found=%v), want (400, true)", gotTotal, found)
	}
}
