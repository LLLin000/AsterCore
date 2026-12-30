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
