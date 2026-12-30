package asterdoc

import (
	"math"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/scimath"
)

func TestMinimalAgentSchema_CentrifugeAndMolarity(t *testing.T) {
	// 1) Minimal centrifuge: NO formula, NO result_unit, NO calc_preset, NO redundant rpm output
	src := `---
asterml: "2.1"
id: exp-min-cm
title: Minimal CM
stage: planned
---

` + "```asterlab\n" + `id: cent-min-1
kind: calculator
schema: 1
mode: centrifuge
rotor: f45
rcf: 12000
temp_c: 4
duration_min: 15
` + "```\n\n```asterlab\n" + `id: mol-min-1
kind: calculator
schema: 1
mode: molarity
solute: NaCl
vol_ml: 500
conc_mm: 150
` + "```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse minimal centrifuge/molarity failed: %v", err)
	}
	if len(doc.Modules) != 2 {
		t.Fatalf("expected 2 modules, got %d", len(doc.Modules))
	}

	cm, ok := ParseCentrifugeFromCalculator(doc.Modules[0].Data)
	if !ok {
		t.Fatalf("expected centrifuge module detected")
	}
	if cm.RadiusMM != 85 || cm.MaxRotorRPM != 15000 || cm.MaxRotorRCF != 21300 {
		t.Fatalf("rotor preset f45 not expanded: %+v", cm)
	}
	if math.Round(cm.RPM) != 11237 {
		t.Fatalf("expected computed RPM 11237, got %.2f", cm.RPM)
	}
	evalC := EvalCalculator(doc, doc.Modules[0].Data)
	if evalC.Err != nil || !strings.Contains(evalC.Summary, "11237 RPM") {
		t.Fatalf("EvalCalculator centrifuge failed: %+v", evalC)
	}

	// Verify ToBlockMap omits boilerplate & derived rpm
	cmMap := cm.ToBlockMap("cent-min-1")
	for _, forbidden := range []string{"formula", "result_unit", "rpm", "inputs"} {
		if _, exists := cmMap[forbidden]; exists {
			t.Fatalf("minimal centrifuge ToBlockMap should omit %q: %+v", forbidden, cmMap)
		}
	}

	// Conflicting rpm+rcf without conv_mode must fail closed (D-XC13-3)
	badCent := `---
asterml: "2.1"
id: exp-bad-cent
title: Bad Cent
stage: planned
---

` + "```asterlab\n" + `id: cent-bad
kind: calculator
schema: 1
mode: centrifuge
rotor: f45
rpm: 3000
rcf: 12000
` + "```\n"
	if _, err := Parse(badCent); err == nil || !strings.Contains(err.Error(), "conflicting rpm=") {
		t.Fatalf("expected conflicting rpm/rcf error, got %v", err)
	}

	// 2) Minimal molarity
	mm, ok := ParseMolarityFromCalculator(doc.Modules[1].Data)
	if !ok {
		t.Fatalf("expected molarity module detected")
	}
	if mm.MWGPerMol != 58.44 || mm.Mode != "mass_from_molarity" {
		t.Fatalf("solute preset/mode mismatch: %+v", mm)
	}
	wantMG := 58.44 * 0.15 * 0.5 * 1000.0 // 4383 mg
	if math.Abs(mm.MassMG-wantMG) > 1e-2 {
		t.Fatalf("expected MassMG=%.2f, got %.2f", wantMG, mm.MassMG)
	}
	evalM := EvalCalculator(doc, doc.Modules[1].Data)
	if evalM.Err != nil || !strings.Contains(evalM.Summary, "4.383 g") {
		t.Fatalf("EvalCalculator molarity failed: %+v", evalM)
	}
	mmMap := mm.ToBlockMap("mol-min-1")
	for _, forbidden := range []string{"formula", "result_unit", "mass_mg", "percent_wv", "conc_mg_ml", "inputs"} {
		if _, exists := mmMap[forbidden]; exists {
			t.Fatalf("minimal molarity ToBlockMap should omit %q: %+v", forbidden, mmMap)
		}
	}

	// Conflicting conc_mm + mass_mg without conv_mode must fail closed
	badMol := `---
asterml: "2.1"
id: exp-bad-mol
title: Bad Mol
stage: planned
---

` + "```asterlab\n" + `id: mol-bad
kind: calculator
schema: 1
mode: molarity
solute: NaCl
vol_ml: 500
conc_mm: 150
mass_mg: 99999
` + "```\n"
	if _, err := Parse(badMol); err == nil || !strings.Contains(err.Error(), "conflicting targets") {
		t.Fatalf("expected conflicting molarity targets error, got %v", err)
	}
}

func TestMinimalAgentSchema_MasterMixInferModeAndConflict(t *testing.T) {
	// Minimal Master Mix: no inputs:, no sample_count/volume_per_unit/excess_ratio, no comp_mode/id/step_order, ASCII unit aliases
	src := `---
asterml: "2.1"
id: exp-min-mm
title: Min MM
stage: planned
---

` + "```asterlab\n" + `id: mm-min-1
kind: calculator
schema: 1
mode: group_mastermix
reaction_count: 16
reaction_vol_ul: 20
overage_pct: 10
components:
  - {name: 2X SYBR Mix, stock: 2, target: 1, unit: X}
  - {name: Forward Primer, stock: 10, stock_unit: uM, target: 400, unit: nM}
  - {name: ROX, target: 2, unit: "%"}
  - {name: RNase-free Water, role: water}
  - {name: cDNA Template, target: 2, unit: uL, exclude_from_mastermix: true}
` + "```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse minimal Master Mix failed: %v", err)
	}
	parsed, ok := ParseMasterMixFromCalculator(doc, doc.Modules[0].Data)
	if !ok {
		t.Fatalf("expected IsWave4MasterMixCalculator true")
	}
	if parsed.Components[0].Mode != scimath.MasterMixModeConc ||
		parsed.Components[1].Mode != scimath.MasterMixModeConc ||
		parsed.Components[1].StockUnit != "µM" ||
		parsed.Components[2].Mode != scimath.MasterMixModePercent ||
		parsed.Components[2].StockPct != 100 ||
		parsed.Components[3].Mode != scimath.MasterMixModeBalanceWater ||
		parsed.Components[4].Mode != scimath.MasterMixModeFixedVol {
		t.Fatalf("mode/unit inference mismatch: %+v", parsed.Components)
	}
	plan, _ := EvalMasterMixBlock(doc, parsed)
	if plan.BlockingErr != "" {
		t.Fatalf("unexpected blocking err: %s", plan.BlockingErr)
	}
	// Serialized canonical output omits dual-track mirrors
	ser := SerializeMasterMixToCalculator("mm-min-1", "MM", parsed)
	for _, forbidden := range []string{"sample_count", "volume_per_unit", "excess_ratio"} {
		if _, exists := ser[forbidden]; exists {
			t.Fatalf("canonical MasterMix serialization should omit %q: %+v", forbidden, ser)
		}
	}

	// Dual-track contradiction must fail closed (D-XC13-3)
	conflictSrc := `---
asterml: "2.1"
id: exp-mm-conflict
title: Conflict MM
stage: planned
---

` + "```asterlab\n" + `id: mm-conflict
kind: calculator
schema: 1
mode: group_mastermix
sample_count: 48
inputs:
  reaction_count: 24
  reaction_vol_ul: 20
components:
  - {name: Water, role: water}
` + "```\n"
	if _, err := Parse(conflictSrc); err == nil || !strings.Contains(err.Error(), "conflicting dual-track fields") {
		t.Fatalf("expected conflicting dual-track error, got %v", err)
	}
}

func TestMinimalAgentSchema_DefaultColumnsBudgetAndAliquot(t *testing.T) {
	// Zero columns: boilerplate for built-in schema_id, zero dest_count/dest_ids_text duplication
	src := `---
asterml: "2.1"
id: exp-min-tables
title: Min Tables
stage: planned
---

` + "```asterlab\n" + `id: bud-min-1
kind: data_table
schema: 1
schema_id: reagent_budget
rows:
  - {name: PBS, required_qty: 50, unit: mL, available_stock: 0.25, stock_unit: L}
  - {name: Trypsin-EDTA, required_qty: 20, unit: mL, available_stock: 8, critical: true}
` + "```\n\n```asterlab\n" + `id: aliq-min-1
kind: data_table
schema: 1
schema_id: aliquot_transfer
rows:
  - {source_id: Lysate-WT-1, stock_vol_ul: 300, dead_vol_ul: 15, aliquot_vol_ul: 80, dest_ids: [WT-A, WT-B, WT-C]}
` + "```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse minimal budget/aliquot without columns failed: %v", err)
	}
	if len(mapSlice(doc.Modules[0].Data["columns"])) == 0 || len(mapSlice(doc.Modules[1].Data["columns"])) == 0 {
		t.Fatalf("expected default columns auto-populated on parse")
	}
	if rm := InspectExperiment(src, nil); !rm.Complete && strings.Contains(rm.IncompleteReason, "表格模块字段待完善") {
		t.Fatalf("readiness should accept built-in schema_id tables without raw columns: %+v", rm)
	}

	// Generic data_table WITHOUT columns must still fail
	genericBad := `---
asterml: "2.1"
id: exp-bad-dt
title: Bad DT
stage: planned
---

` + "```asterlab\n" + `id: dt-generic
kind: data_table
schema: 1
rows:
  - {a: 1}
` + "```\n"
	if _, err := Parse(genericBad); err == nil || !strings.Contains(err.Error(), "at least one column") {
		t.Fatalf("expected generic data_table without columns to fail, got %v", err)
	}

	// Aliquot dest_count mismatch must fail closed
	badAliq := `---
asterml: "2.1"
id: exp-bad-aliq
title: Bad Aliq
stage: planned
---

` + "```asterlab\n" + `id: aliq-bad
kind: data_table
schema: 1
schema_id: aliquot_transfer
rows:
  - {source_id: S1, stock_vol_ul: 300, dead_vol_ul: 15, aliquot_vol_ul: 80, dest_count: 5, dest_ids: [A, B, C]}
` + "```\n"
	if _, err := Parse(badAliq); err == nil || !strings.Contains(err.Error(), "dest_count=") {
		t.Fatalf("expected aliquot dest_count conflict error, got %v", err)
	}

	// ToBlockMap emits minimal map (no columns, no dest_count, no dest_ids_text)
	aliq, ok := ParseAliquotTransfer(doc.Modules[1].Data)
	if !ok || len(aliq.Rows[0].DestIDs) != 3 {
		t.Fatalf("ParseAliquotTransfer mismatch: %+v", aliq)
	}
	aliqMap := aliq.ToBlockMap("aliq-min-1")
	if _, hasCols := aliqMap["columns"]; hasCols {
		t.Fatalf("minimal aliquot ToBlockMap should omit columns")
	}
	row0 := mapSlice(aliqMap["rows"])[0]
	for _, dup := range []string{"dest_count", "dest_ids_text"} {
		if _, exists := row0[dup]; exists {
			t.Fatalf("minimal aliquot row should omit %q: %+v", dup, row0)
		}
	}
}

func TestReagentBudget_StockUnitRoundTrip(t *testing.T) {
	m := ReagentBudgetModel{
		ID:    "bud-su",
		Title: "跨单位预算",
		Items: []ReagentBudgetItem{
			{ID: "i1", Name: "PBS", RequiredQty: 50, Unit: "mL", AvailableStock: 0.25, StockUnit: "L"},
			{ID: "i2", Name: "Trypsin", RequiredQty: 20, Unit: "mL", AvailableStock: 8, StockUnit: "mL", Critical: true},
		},
	}
	bmap := m.ToBlockMap("bud-su")
	if _, hasCols := bmap["columns"]; hasCols {
		t.Fatalf("minimal reagent_budget ToBlockMap should omit columns")
	}
	doc := roundTripModuleThroughAsterML(t, bmap)
	parsed, ok := ParseReagentBudget(doc.Modules[0].Data)
	if !ok {
		t.Fatalf("ParseReagentBudget failed")
	}
	if parsed.Items[0].StockUnit != "L" {
		t.Fatalf("stock_unit lost on round-trip: %+v", parsed.Items[0])
	}
	ev := EvaluateReagentBudget(parsed)
	// PBS 50 mL <= 0.25 L (250 mL) -> OK; Trypsin 20 mL > 8 mL -> 1 shortage (critical block)
	if ev.ShortageCount != 1 || len(ev.Blocks) != 1 {
		t.Fatalf("unexpected cross-unit budget eval: %+v", ev)
	}
}

func TestLegacyRoundTrip_AllEightCalcBlocks(t *testing.T) {
	// Verify legacy formula+calc_preset centrifuge/molarity and legacy dual-track matching Master Mix still parse cleanly.
	src := `---
asterml: "2.1"
id: exp-legacy-compat
title: Legacy Compat
stage: planned
---

` + "```asterlab\n" + `id: cent-legacy
kind: calculator
schema: 1
mode: formula
formula: "0.00001118 * (r_mm / 10) * rpm * rpm"
result_unit: "1"
inputs:
  calc_preset: centrifuge
  conv_mode: rcf_to_rpm
  r_mm: 85
  rcf: 12000
  rpm: 11237
` + "```\n\n```asterlab\n" + `id: mol-legacy
kind: calculator
schema: 1
mode: formula
formula: "conc_mm * vol_ml * mw * 0.001"
result_unit: "mg"
inputs:
  calc_preset: molarity
  conv_mode: mass_from_molarity
  solute_name: NaCl
  mw: 58.44
  conc_mm: 150
  vol_ml: 500
  mass_mg: 4383
` + "```\n\n```asterlab\n" + `id: mm-legacy
kind: calculator
schema: 1
mode: group_mastermix
sample_count: 16
volume_per_unit: {value: 20, unit: uL}
excess_ratio: 0.1
inputs:
  reaction_count: 16
  reaction_vol_ul: 20
  overage_pct: 10
components:
  - {id: c1, name: Water, step_order: 1, comp_mode: balance_water}
` + "```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("legacy compatibility parse failed: %v", err)
	}
	if _, ok := ParseCentrifugeFromCalculator(doc.Modules[0].Data); !ok {
		t.Fatalf("legacy centrifuge not recognized")
	}
	if _, ok := ParseMolarityFromCalculator(doc.Modules[1].Data); !ok {
		t.Fatalf("legacy molarity not recognized")
	}
	if _, ok := ParseMasterMixFromCalculator(doc, doc.Modules[2].Data); !ok {
		t.Fatalf("legacy mastermix not recognized")
	}
}

func TestMinimalAgentSchema_AllFiveSiblingDataTables(t *testing.T) {
	// 1) Fresh defensive copies across all 7 built-in data_table schema_ids
	allSchemaIDs := []string{
		"reagent_budget",
		"aliquot_transfer",
		"allocation_matrix",
		"factorial_matrix",
		"randomization_blinding",
		"group_compare",
		"multilayer_stack",
	}
	for _, sid := range allSchemaIDs {
		first := DefaultColumnsForSchemaID(sid)
		if len(first) == 0 {
			t.Fatalf("expected non-empty default columns for %q", sid)
		}
		firstMap := first[0].(map[string]any)
		origKey := firstMap["key"].(string)
		firstMap["key"] = "mutated_key"
		for _, raw := range first {
			cm := raw.(map[string]any)
			if opts, ok := cm["options"].([]any); ok && len(opts) > 0 {
				opts[0] = "MUTATED_OPTION"
			}
		}
		first[0] = map[string]any{"key": "replaced"}
		second := DefaultColumnsForSchemaID(sid)
		if second[0].(map[string]any)["key"] != origKey {
			t.Fatalf("DefaultColumnsForSchemaID(%q) did not return fresh defensive copy", sid)
		}
		for _, raw := range second {
			cm := raw.(map[string]any)
			if opts, ok := cm["options"].([]any); ok && len(opts) > 0 && opts[0] == "MUTATED_OPTION" {
				t.Fatalf("DefaultColumnsForSchemaID(%q) leaked mutated options slice", sid)
			}
		}
	}

	// 2) Minimal YAML without columns for all 5 schema_ids + step referencing them so InspectExperiment returns Complete=true
	src := `---
asterml: "2.1"
id: exp-min-5tables
title: Minimal Five Tables
stage: planned
---

` + "```asterlab\n" + `id: step-1
kind: step
schema: 1
title: 执行五类内置表格
block_refs: [alloc-min, fac-min, rnd-min, gc-min, stack-min]
` + "```\n\n```asterlab\n" + `id: alloc-min
kind: data_table
schema: 1
schema_id: allocation_matrix
rows:
  - {sample_id: S01, group: Control, role: sample, assay_col1: "1", assay_ocn: "0"}
  - {sample_id: Ctrl-COL1, group: 阴性对照, role: negative_control, control_kind: no_primary, assay_col1: "1"}
` + "```\n\n```asterlab\n" + `id: fac-min
kind: data_table
schema: 1
schema_id: factorial_matrix
rows:
  - {_meta: factorial_axes, seed: 7, randomization_scope: cell_order_only, factors: [{name: Genotype, levels: [WT, KO]}, {name: Drug, levels: [Vehicle, DrugX]}]}
  - {cell_id: cell-1, group_label: "WT + Vehicle", role: control, independent_n: 3, tech_replicates: 2, random_order: 1, factor_values: {Genotype: WT, Drug: Vehicle}}
  - {cell_id: cell-2, group_label: "KO + DrugX", role: treatment, independent_n: 0, tech_replicates: 1, random_order: 2, factor_values: {Genotype: KO, Drug: DrugX}}
` + "```\n\n```asterlab\n" + `id: rnd-min
kind: data_table
schema: 1
schema_id: randomization_blinding
rows:
  - {_meta: randomization_config, seed: 101, arms: [Vehicle, DrugX], block_size: 4, blinded: true, seal_sha256: "deadbeef"}
  - {unit_id: U1, stratum: Male, block_id: Male-B1, blind_code: BND-01, arm_sealed: true}
  - {unit_id: U2, stratum: Male, block_id: Male-B1, blind_code: BND-02, arm_sealed: true}
` + "```\n\n```asterlab\n" + `id: gc-min
kind: data_table
schema: 1
schema_id: group_compare
rows:
  - {_meta: group_compare_config, compare_mode: group_metric, test_kind: welch_t, control_group: Control, metric_unit: ug/mL, blinded: false}
  - {group: Control, sample_id: C1, value: 10.0}
  - {group: DrugX, sample_id: D1, value: 15.0}
` + "```\n\n```asterlab\n" + `id: stack-min
kind: data_table
schema: 1
schema_id: multilayer_stack
rows:
  - {_meta: stack_config, stack_mode: coating, max_functional_sum_um: 0}
  - {layer_id: l-sub, name: Substrate, material: Silicon, is_substrate: true, planned_um: 500}
  - {layer_id: l-top, name: Film, material: PEG, is_substrate: false, planned_um: 25}
` + "```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse minimal 5 sibling tables failed: %v", err)
	}
	for _, id := range []string{"alloc-min", "fac-min", "rnd-min", "gc-min", "stack-min"} {
		mod := findModuleByID(doc, id)
		if mod == nil {
			t.Fatalf("missing module %s", id)
		}
		if len(mapSlice(mod.Data["columns"])) == 0 {
			t.Fatalf("expected default columns auto-populated on %s", id)
		}
	}
	rm := InspectExperiment(src, nil)
	if !rm.Complete {
		t.Fatalf("expected InspectExperiment Complete=true for minimal 5 tables without columns, got %+v", rm)
	}

	// Verify deterministic fallback assay discovery includes unassigned assay_ocn (0) in sorted order
	allocMin, err := ParseAllocationMatrix(findModuleByID(doc, "alloc-min").Data)
	if err != nil {
		t.Fatalf("ParseAllocationMatrix(alloc-min): %v", err)
	}
	if len(allocMin.Assays) != 2 || allocMin.Assays[0].Key != "assay_col1" || allocMin.Assays[1].Key != "assay_ocn" {
		t.Fatalf("expected deterministic assays [assay_col1, assay_ocn], got %+v", allocMin.Assays)
	}
	// Verify SCI-002.5: independent_n: 0 is preserved (not silently overwritten to 1)
	facMin, ok := ParseFactorialMatrix(findModuleByID(doc, "fac-min").Data)
	if !ok || facMin.Cells[1].IndependentN != 0 {
		t.Fatalf("expected independent_n=0 preserved, got %+v", facMin.Cells)
	}
	// Verify unit alias normalization on group_compare metric_unit
	gcMin, ok := ParseGroupCompare(findModuleByID(doc, "gc-min").Data)
	if !ok || gcMin.MetricUnit != "µg/mL" {
		t.Fatalf("expected metric_unit normalized to µg/mL, got %q", gcMin.MetricUnit)
	}
	// Verify SCI-002.5: max_functional_sum_um: 0 is preserved (not silently overwritten to 500)
	stackMin, ok := ParseMultilayerStack(findModuleByID(doc, "stack-min").Data)
	if !ok || stackMin.MaxFunctionalSumUM != 0 {
		t.Fatalf("expected max_functional_sum_um=0 preserved, got %+v", stackMin)
	}

	// 3) Verify canonical Serialize* / ToBlockMap omit "columns" (and redundant factor_1/factor_2) and round-trip cleanly
	allocModel := AllocationMatrixModel{
		Title: "双标 IF",
		Assays: []AllocationAssayTarget{
			{Key: "assay_col1", Label: "COL1", ControlEnabled: true, ControlLabel: "Ctrl-COL1"},
			{Key: "assay_unused", Label: "Anti-OCN"},
		},
		Samples: []AllocationSampleRow{
			{SampleID: "S01", Group: "Ctrl", Role: "sample", Assignments: map[string]bool{"assay_col1": true}},
		},
		Controls: []AllocationControlRow{
			{ControlID: "Ctrl-COL1", Label: "Ctrl-COL1", ControlKind: "no_primary", AssayKey: "assay_col1", Role: "negative_control"},
		},
	}
	allocMap := SerializeAllocationMatrix("alloc-rt", "双标 IF", allocModel)
	if _, hasCols := allocMap["columns"]; hasCols {
		t.Fatalf("SerializeAllocationMatrix should omit columns: %+v", allocMap)
	}
	allocDoc := roundTripModuleThroughAsterML(t, allocMap)
	allocRT, err := ParseAllocationMatrix(allocDoc.Modules[0].Data)
	if err != nil {
		t.Fatalf("ParseAllocationMatrix round-trip: %v", err)
	}
	if len(allocRT.Assays) != 2 || allocRT.Assays[0].Label != "COL1" || allocRT.Assays[1].Label != "Anti-OCN" {
		t.Fatalf("allocation assay labels/unassigned assay lost on round-trip: %+v", allocRT.Assays)
	}
	if audit := AuditAllocationMatrix(allocRT); audit.IndependentSampleCount != 1 || audit.ControlCount != 1 {
		t.Fatalf("allocation audit mismatch after round-trip: %+v", audit)
	}

	facMap := DefaultFactorialMatrixModel().ToBlockMap("fac-rt")
	if _, hasCols := facMap["columns"]; hasCols {
		t.Fatalf("FactorialMatrixModel.ToBlockMap should omit columns")
	}
	for _, rm := range mapSlice(facMap["rows"]) {
		for _, dup := range []string{"factor_1", "factor_2"} {
			if _, exists := rm[dup]; exists {
				t.Fatalf("factorial row should omit redundant mirror %q: %+v", dup, rm)
			}
		}
	}
	facDoc := roundTripModuleThroughAsterML(t, facMap)
	if facRT, ok := ParseFactorialMatrix(facDoc.Modules[0].Data); !ok || len(facRT.Cells) != 4 || facRT.Cells[0].FactorValues["Genotype"] != "WT" {
		t.Fatalf("FactorialMatrix round-trip failed: ok=%v %+v", ok, facRT)
	}

	rnd := BlankRandomizationModel()
	if err := PermutedBlockRandomize(&rnd, []string{"U1", "U2", "U3", "U4"}, nil); err != nil {
		t.Fatalf("PermutedBlockRandomize: %v", err)
	}
	rndMap := rnd.ToBlockMap("rnd-rt")
	if _, hasCols := rndMap["columns"]; hasCols {
		t.Fatalf("RandomizationModel.ToBlockMap should omit columns")
	}
	rndDoc := roundTripModuleThroughAsterML(t, rndMap)
	if rndRT, ok := ParseRandomization(rndDoc.Modules[0].Data); !ok || !rndRT.Blinded || len(rndRT.Assignments) != 4 {
		t.Fatalf("Randomization round-trip failed: ok=%v %+v", ok, rndRT)
	}

	gcDef := DefaultGroupCompareModel()
	gcMap := gcDef.ToBlockMap("gc-rt")
	if _, hasCols := gcMap["columns"]; hasCols {
		t.Fatalf("GroupCompareModel.ToBlockMap should omit columns")
	}
	gcDoc := roundTripModuleThroughAsterML(t, gcMap)
	if gcRT, ok := ParseGroupCompare(gcDoc.Modules[0].Data); !ok || len(gcRT.Rows) != len(gcDef.Rows) {
		t.Fatalf("GroupCompare round-trip failed: ok=%v len=%d want=%d", ok, len(gcRT.Rows), len(gcDef.Rows))
	}

	stackMap := BlankMultilayerStackModel().ToBlockMap("stack-rt")
	if _, hasCols := stackMap["columns"]; hasCols {
		t.Fatalf("MultilayerStackModel.ToBlockMap should omit columns")
	}
	stackDoc := roundTripModuleThroughAsterML(t, stackMap)
	if stackRT, ok := ParseMultilayerStack(stackDoc.Modules[0].Data); !ok || len(stackRT.Layers) != 1 {
		t.Fatalf("MultilayerStack round-trip failed: ok=%v %+v", ok, stackRT)
	}

	// 4) Legacy YAML WITH explicit columns still parses cleanly for all 5 schema_ids
	legacySrc := `---
asterml: "2.1"
id: exp-legacy-5tables
title: Legacy Five Tables
stage: planned
---

` + "```asterlab\n" + `id: alloc-leg
kind: data_table
schema: 1
schema_id: allocation_matrix
columns:
  - {key: sample_id, label: 样本 ID, value_kind: text}
  - {key: group, label: 分组, value_kind: text}
  - {key: role, label: 角色, value_kind: categorical}
  - {key: assay_col1, label: COL1, value_kind: categorical}
rows:
  - {sample_id: S01, group: Ctrl, role: sample, assay_col1: "1"}
` + "```\n\n```asterlab\n" + `id: fac-leg
kind: data_table
schema: 1
schema_id: factorial_matrix
columns:
  - {key: cell_id, label: 条件 ID, value_kind: text}
  - {key: factor_1, label: Genotype, value_kind: text}
rows:
  - {_meta: factorial_axes, seed: 42, factors: [{name: Genotype, levels: [WT, KO]}]}
  - {cell_id: c1, group_label: WT, role: control, independent_n: 3, tech_replicates: 1, factor_values: {Genotype: WT}, factor_1: WT}
` + "```\n\n```asterlab\n" + `id: rnd-leg
kind: data_table
schema: 1
schema_id: randomization_blinding
columns:
  - {key: unit_id, label: 独立实验单位, value_kind: text}
  - {key: arm, label: 分组, value_kind: text}
rows:
  - {_meta: randomization_config, seed: 101, arms: [A, B], block_size: 2, blinded: true}
  - {unit_id: U1, stratum: All, block_id: All-B1, arm: A, blind_code: BND-01}
` + "```\n\n```asterlab\n" + `id: gc-leg
kind: data_table
schema: 1
schema_id: group_compare
columns:
  - {key: group, label: 组别, value_kind: text}
  - {key: value, label: 实测值, value_kind: number}
rows:
  - {_meta: group_compare_config, compare_mode: group_metric, test_kind: welch_t, control_group: A}
  - {group: A, sample_id: S1, value: 1.0}
` + "```\n\n```asterlab\n" + `id: stack-leg
kind: data_table
schema: 1
schema_id: multilayer_stack
columns:
  - {key: layer_id, label: 层 ID, value_kind: text}
  - {key: planned_um, label: 计划厚度, value_kind: number, unit: um}
rows:
  - {_meta: stack_config, stack_mode: coating, max_functional_sum_um: 500}
  - {layer_id: l1, name: Base, planned_um: 100}
` + "```\n"
	if _, err := Parse(legacySrc); err != nil {
		t.Fatalf("legacy 5 tables with explicit columns failed to parse: %v", err)
	}

	// 5) Fail-closed contradiction checks (D-XC13-3)
	badFac := `---
title: Bad Fac
---

` + "```asterlab\n" + `id: fac-bad
kind: data_table
schema: 1
schema_id: factorial_matrix
rows:
  - {_meta: factorial_axes, seed: 42, factors: [{name: Genotype, levels: [WT, KO]}]}
  - {cell_id: c1, factor_values: {Genotype: WT}, factor_1: KO}
` + "```\n"
	if _, err := Parse(badFac); err == nil || !strings.Contains(err.Error(), "conflicts with factor_values") {
		t.Fatalf("expected factorial mirror conflict error, got %v", err)
	}

	badRnd := `---
title: Bad Rnd
---

` + "```asterlab\n" + `id: rnd-bad
kind: data_table
schema: 1
schema_id: randomization_blinding
rows:
  - {_meta: randomization_config, seed: 101, arms: [Vehicle, DrugX], block_size: 2, blinded: true}
  - {unit_id: U1, blind_code: BND-01, arm_sealed: true, arm: DrugX}
` + "```\n"
	if _, err := Parse(badRnd); err == nil || !strings.Contains(err.Error(), "arm_sealed=true conflicts") {
		t.Fatalf("expected randomization arm_sealed conflict error, got %v", err)
	}

	// 6) Generic data_table without schema_id and without columns must still fail
	genericNoSchema := `---
title: Generic No Schema
---

` + "```asterlab\n" + `id: dt-no-schema
kind: data_table
schema: 1
rows:
  - {x: 1}
` + "```\n"
	if _, err := Parse(genericNoSchema); err == nil || !strings.Contains(err.Error(), "at least one column") {
		t.Fatalf("expected generic data_table without schema_id/columns to fail, got %v", err)
	}
}
