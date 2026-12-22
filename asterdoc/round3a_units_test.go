package asterdoc

import (
	"math"
	"testing"
)

func TestRound3AExpandedUnits(t *testing.T) {
	wantUnits := []struct {
		symbol    string
		dimension string
		factor    float64
	}{
		{"pmol", "amount", 1e-12},
		{"fmol", "amount", 1e-15},
		{"pmol/uL", "amount_concentration", 1e-6},
		{"bp", "sequence_length", 1},
		{"kb", "sequence_length", 1000},
		{"Da", "molecular_mass", 1},
		{"kDa", "molecular_mass", 1000},
		{"Cel/s", "temperature_rate", 1},
		{"Cel/min", "temperature_rate", 1.0 / 60.0},
		{"mV", "electric_potential", 0.001},
		{"mA", "electric_current", 0.001},
		{"A", "electric_current", 1},
		{"mV/s", "scan_rate", 0.001},
		{"ohm", "resistance", 1},
		{"mA/cm2", "current_density", 1},
		{"events", "count", 1},
		{"X", "dimensionless", 1},
		{"equiv", "dimensionless", 1},
		{"mL/min", "flow_rate", 1},
		{"uL/min", "flow_rate", 0.001},
		{"bar", "pressure", 1},
		{"kPa", "pressure", 0.01},
		{"Pa", "pressure", 0.00001},
		{"mm2", "area", 0.000001},
		{"g/mol", "molar_mass", 1},
		{"mg/cm2", "areal_loading", 1},
	}

	for _, tc := range wantUnits {
		def, ok := unitFor(tc.symbol)
		if !ok {
			t.Errorf("unit %q not registered", tc.symbol)
			continue
		}
		if def.Dimension != tc.dimension {
			t.Errorf("unit %q dimension = %q, want %q", tc.symbol, def.Dimension, tc.dimension)
		}
		if math.Abs(def.Factor-tc.factor) > tc.factor*1e-9 {
			t.Errorf("unit %q factor = %g, want %g", tc.symbol, def.Factor, tc.factor)
		}
	}

	// Verify conversion within newly added dimensions.
	gotC, err := quantityIn(map[string]any{"value": 60, "unit": "Cel/min"}, "Cel/s")
	if err != nil || math.Abs(gotC-1.0) > 1e-9 {
		t.Fatalf("60 Cel/min -> Cel/s = (%v, %v), want (1, nil)", gotC, err)
	}
	gotU, err := quantityIn(map[string]any{"value": 1000, "unit": "pmol"}, "nmol")
	if err != nil || math.Abs(gotU-1.0) > 1e-9 {
		t.Fatalf("1000 pmol -> nmol = (%v, %v), want (1, nil)", gotU, err)
	}
}

func TestRound3AMaterialConcentrationDimensions(t *testing.T) {
	validate := specValidatorFor("material", 1)

	validCases := []struct {
		name string
		conc map[string]any
	}{
		{"mass_concentration", map[string]any{"value": 1.0, "unit": "mg/mL"}},
		{"amount_concentration_cas9", map[string]any{"value": 40, "unit": "uM"}},
		{"amount_concentration_pmol_uL", map[string]any{"value": 100, "unit": "pmol/uL"}},
		{"dimensionless_buffer_X", map[string]any{"value": 10, "unit": "X"}},
		{"dimensionless_ratio", map[string]any{"value": 0.001, "unit": "ratio"}},
		{"fraction_percent", map[string]any{"value": 5, "unit": "%"}},
		{"enzyme_concentration", map[string]any{"value": 10000, "unit": "U/mL"}},
	}
	for _, tc := range validCases {
		data := map[string]any{
			"kind":          "material",
			"id":            "mat-" + tc.name,
			"schema":        1,
			"name":          tc.name,
			"role":          "reagent",
			"source":        "built_in",
			"concentration": tc.conc,
		}
		if err := validate(data); err != nil {
			t.Errorf("valid material %s rejected: %v", tc.name, err)
		}
	}

	invalid := map[string]any{
		"kind":          "material",
		"id":            "mat-bad",
		"schema":        1,
		"name":          "bad",
		"role":          "reagent",
		"source":        "built_in",
		"concentration": map[string]any{"value": 30, "unit": "s"},
	}
	if err := validate(invalid); err == nil {
		t.Errorf("expected time unit to be rejected for material.concentration")
	}
}

func TestRound3ATimerRampRateAndTemp(t *testing.T) {
	validate := specValidatorFor("timer", 1)
	data := map[string]any{
		"kind":   "timer",
		"id":     "timer-t7e1-anneal",
		"schema": 1,
		"mode":   "cycle",
		"rounds": 1,
		"phases": []any{
			map[string]any{
				"name":      "denature",
				"duration":  map[string]any{"value": 5, "unit": "min"},
				"temp":      map[string]any{"value": 95, "unit": "Cel"},
			},
			map[string]any{
				"name":      "slow_anneal_1",
				"duration":  map[string]any{"value": 5, "unit": "s"},
				"temp":      map[string]any{"value": 85, "unit": "Cel"},
				"ramp_rate": map[string]any{"value": -2.0, "unit": "Cel/s"},
			},
			map[string]any{
				"name":      "slow_anneal_2",
				"duration":  map[string]any{"value": 10, "unit": "min"},
				"temp":      map[string]any{"value": 25, "unit": "Cel"},
				"ramp_rate": map[string]any{"value": -0.1, "unit": "Cel/s"},
			},
		},
	}
	if err := validate(data); err != nil {
		t.Fatalf("expected valid timer with ramp_rate/temp, got: %v", err)
	}

	// Bad ramp_rate dimension should fail.
	bad := map[string]any{
		"kind":   "timer",
		"id":     "timer-bad",
		"schema": 1,
		"mode":   "cycle",
		"phases": []any{
			map[string]any{
				"name":      "bad_ramp",
				"duration":  map[string]any{"value": 10, "unit": "s"},
				"ramp_rate": map[string]any{"value": 2.0, "unit": "mL/min"},
			},
		},
	}
	if err := validate(bad); err == nil {
		t.Fatalf("expected bad ramp_rate dimension to fail")
	}
}

func TestRound3AParentRefAndBranchedDilution(t *testing.T) {
	plateDoc := map[string]any{
		"kind":       "plate",
		"id":         "plate-96-elisa",
		"schema":     1,
		"format":     96,
		"parent_ref": "plate-24-wb:A1",
		"groups":     map[string]any{"ctrl": []any{"A1", "A2"}},
	}
	if err := specValidatorFor("plate", 1)(plateDoc); err != nil {
		t.Fatalf("plate with parent_ref failed: %v", err)
	}

	dtDoc := map[string]any{
		"kind":       "data_table",
		"id":         "dt-aliquot",
		"schema":     1,
		"parent_ref": "plate-24-wb:A1",
		"columns": []any{
			map[string]any{"key": "od", "label": "OD450", "value_kind": "number", "unit": "AU"},
		},
	}
	if err := specValidatorFor("data_table", 1)(dtDoc); err != nil {
		t.Fatalf("data_table with parent_ref failed: %v", err)
	}

	calcDoc := map[string]any{
		"kind":   "calculator",
		"id":     "calc-branched",
		"schema": 1,
		"mode":   "formula",
		"rows": []any{
			map[string]any{"key": "s1", "label": "Stock", "kind": "input", "value": 100, "unit": "uM"},
			map[string]any{"key": "b1", "label": "Branch A", "kind": "branched_dilution", "source_tube": "T1", "value": 10, "unit": "uM"},
		},
	}
	if err := specValidatorFor("calculator", 1)(calcDoc); err != nil {
		t.Fatalf("calculator with branched_dilution/source_tube failed: %v", err)
	}
}
