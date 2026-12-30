package asterdoc

import (
	"math"
	"strings"
	"testing"
)

func TestEvalCalculator_Wave4MasterMixAndSerialDilution(t *testing.T) {
	// G-005A-2: Wave 4 Master Mix must route through EvalMasterMixBlock (not output totalVol for every row).
	mm := DefaultMasterMixBlockModel()
	mmData := SerializeMasterMixToCalculator("calc-mm-w4", "qPCR Master Mix", mm)
	res := EvalCalculatorWithActuals(nil, mmData, nil)
	if res.Err != nil {
		t.Fatalf("EvalCalculatorWithActuals(wave4 mastermix) error: %v", res.Err)
	}
	if len(res.Rows) != len(mm.Components) {
		t.Fatalf("expected %d rows, got %d: %+v", len(mm.Components), len(res.Rows), res.Rows)
	}
	// Total pooled budget: 16 rxn * 1.1 overage = 17.6x multiplier
	// cDNA template (excluded from pooled master mix): TotalUL = 0 (2.00 µL/rxn in note)
	// 2X SYBR: 10 uL/rxn * 17.6 = 176 uL
	// Water (balance_water): (20 - 10 - 0.8 - 0.8 - 2) = 6.4 uL/rxn * 17.6 = 112.64 uL
	want := map[string]float64{
		"RNase-free Water":       112.64,
		"2X SYBR Master Mix":     176.0,
		"Forward Primer (10 µM)": 14.08,
		"Reverse Primer (10 µM)": 14.08,
		"cDNA Template":          0.0,
	}
	for _, r := range res.Rows {
		w, ok := want[r.Label]
		if !ok {
			t.Fatalf("unexpected row label %q", r.Label)
		}
		if math.Abs(r.Amount-w) > 1e-3 {
			t.Fatalf("row %q amount=%v want %v (note=%q)", r.Label, r.Amount, w, r.Note)
		}
		if r.Label == "cDNA Template" && (!strings.Contains(r.Note, "不入预混") || !strings.Contains(r.Note, "2.00 µL/反应")) {
			t.Fatalf("expected excluded template note with per-rxn volume, got %q", r.Note)
		}
		if r.Label == "cDNA Template" && strings.Count(r.Note, "不入预混") != 1 {
			t.Fatalf("expected non-duplicated excluded template note, got %q", r.Note)
		}
	}

	// G-005A-6: serial_dilution forwards stock_conc + solvent + mode + target_wells.
	sdData := map[string]any{
		"kind":        "calculator",
		"id":          "calc-sd",
		"mode":        "serial_dilution",
		"serial_mode": "minimal_waste",
		"inputs": map[string]any{
			"top_conc":            10.0,
			"conc_unit":           "uM",
			"dilution_factor":     3.0,
			"steps_count":         3,
			"step_volume_ul":      100.0,
			"dead_volume_ul":      20.0,
			"replicates":          1,
			"include_zero":        true,
			"stock_conc":          10000.0,
			"stock_solvent":       "DMSO",
			"stock_solvent_pct":   100.0,
			"diluent_solvent_pct": 0.0,
			"max_solvent_pct":     0.05,
			"target_wells":        []any{"A1", "A2", "A3", "A4"},
		},
	}
	sdRes := EvalCalculatorWithActuals(nil, sdData, nil)
	if sdRes.Err != nil {
		t.Fatalf("EvalCalculatorWithActuals(serial_dilution) error: %v", sdRes.Err)
	}
	if len(sdRes.Rows) != 4 {
		t.Fatalf("expected 4 rows (S1..S3 + blank), got %+v", sdRes.Rows)
	}
	if !strings.Contains(sdRes.Rows[0].Note, "溶剂 0.1%") {
		t.Fatalf("expected S1 real solvent 0.1%% in note, got %q", sdRes.Rows[0].Note)
	}

	// G-005A-14: isCalcOp includes "serial_dilution".
	doc := &Document{
		Modules: []Module{{
			Kind: "calculator",
			ID:   "calc-sd-op",
			Data: map[string]any{"kind": "calculator", "id": "calc-sd-op", "mode": "serial_dilution"},
		}},
	}
	opCtx := BuildDocPlateOperationContext(doc)
	if _, ok := opCtx.Operations["calc-sd-op"]; !ok {
		t.Fatalf("expected serial_dilution calculator to be registered in PlateOperationContext.Operations")
	}
}
