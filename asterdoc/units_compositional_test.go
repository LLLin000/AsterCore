package asterdoc

import (
	"math"
	"strings"
	"testing"
)

func TestCompositionalUnitsRecognized(t *testing.T) {
	cases := []struct {
		symbol  string
		wantDim string
	}{
		{"uA/cm2", "current_density"},
		{"µA/cm²", "current_density"},
		{"nmol/min/mg", "comp:M^-1*T^-1*N^1"},
		{"kJ/mol", "comp:M^1*L^2*T^-2*N^-1"},
		{"mS/cm", "comp:M^-1*L^-3*T^3*I^2"},
		{"N/mm2", "pressure"},
		{"cells/cm2", "comp:L^-2*cells^1"},
		{"ug/kg", "dimensionless"},
		{"mL/h", "flow_rate"},
		{"M-1*cm-1", "molar_extinction"},
		{"M⁻¹·cm⁻¹", "molar_extinction"},
		{"mV/dec", "tafel_slope"},
		{"V/dec", "tafel_slope"},
		{"kohm/cm", "comp:M^1*L^1*T^-3*I^-2"},
		{"dL", "volume"},
		{"ppb", "dimensionless"},
	}
	for _, tc := range cases {
		spec, ok := unitFor(tc.symbol)
		if !ok {
			t.Errorf("unitFor(%q) = not ok, want dim %q", tc.symbol, tc.wantDim)
			continue
		}
		if spec.Dimension != tc.wantDim {
			t.Errorf("unitFor(%q).Dimension = %q, want %q", tc.symbol, spec.Dimension, tc.wantDim)
		}
		if spec.Factor <= 0 || math.IsNaN(spec.Factor) || math.IsInf(spec.Factor, 0) {
			t.Errorf("unitFor(%q).Factor = %v, want finite positive", tc.symbol, spec.Factor)
		}
	}
}

func TestCompositionalUnitConversions(t *testing.T) {
	cases := []struct {
		val    float64
		from   string
		to     string
		want   float64
		relTol float64
	}{
		{1000, "uA/cm2", "mA/cm2", 1, 1e-9},
		{1, "mA/cm2", "uA/cm2", 1000, 1e-9},
		{1000, "µA/cm²", "mA/cm2", 1, 1e-9},
		{60, "uL/min", "mL/h", 3.6, 1e-9},
		{60, "uL*min^-1", "mL/h", 3.6, 1e-9},
		{1000, "ug/kg", "mg/kg", 1, 1e-9},
		{1000, "nmol/min/mg", "umol/min/mg", 1, 1e-9},
		{1000, "nmol/min/mg", "umol/min/g", 1000, 1e-9},
		{1, "kJ/mol", "J/mol", 1000, 1e-9},
		{1, "mS/cm", "S/m", 0.1, 1e-9},
		{1, "N/mm2", "MPa", 1, 1e-9},
		{1, "N/mm2", "bar", 10, 1e-9},
		{1000, "mV/dec", "V/dec", 1, 1e-9},
		{1, "M-1*cm-1", "L/mol/cm", 1, 1e-9},
		{1, "cells/cm2", "cells/m2", 10000, 1e-9},
		{1000, "ppb", "ppm", 1, 1e-9},
		{10, "dL", "L", 1, 1e-9},
		{1, "cm3", "mL", 1, 1e-9},
	}
	for _, tc := range cases {
		got, err := quantityIn(map[string]any{"value": tc.val, "unit": tc.from}, tc.to)
		if err != nil {
			t.Errorf("quantityIn(%g %s -> %s) unexpected error: %v", tc.val, tc.from, tc.to, err)
			continue
		}
		if math.Abs(got-tc.want) > math.Abs(tc.want)*tc.relTol {
			t.Errorf("quantityIn(%g %s -> %s) = %.12g, want %.12g", tc.val, tc.from, tc.to, got, tc.want)
		}
	}
}

func TestCompositionalUnitsRejectInvalidAndCrossDimension(t *testing.T) {
	crossDim := []struct {
		from string
		to   string
	}{
		{"uA/cm2", "mg/mL"},
		{"N/mm2", "mS/cm"},
		{"cells/cm2", "CFU/cm2"},
		{"nmol/min/mg", "kJ/mol"},
		{"mV/dec", "mV/s"},
		{"1", "%"}, // Preserve existing dimensionless vs fraction boundary.
	}
	for _, tc := range crossDim {
		if _, err := quantityIn(map[string]any{"value": 1, "unit": tc.from}, tc.to); err == nil {
			t.Errorf("expected cross-dimension error for %s -> %s", tc.from, tc.to)
		}
	}

	garbage := []string{
		"",
		"banana",
		"foobar",
		"xyz123",
		"123abc",
		"12",
		"m//s",
		"m/*s",
		"/s",
		"m/",
		"m^",
		"m^1.5",
		"m-",
		"m9999",
		"m^0",
		"kcells",
		"mmin",
		"mpH",
	}
	for _, sym := range garbage {
		if spec, ok := unitFor(sym); ok {
			t.Errorf("unitFor(%q) unexpectedly accepted as %+v", sym, spec)
		}
		if _, err := quantityIn(map[string]any{"value": 1, "unit": sym}, "s"); err == nil {
			t.Errorf("quantityIn(%q -> s) unexpectedly succeeded", sym)
		}
	}
}

func TestCompositionalValidateQuantityAndFactorParity(t *testing.T) {
	if err := validateQuantity(map[string]any{"value": 5, "unit": "dL"}, "volume"); err != nil {
		t.Errorf("validateQuantity(5 dL, volume) failed: %v", err)
	}
	if err := validateQuantity(map[string]any{"value": 5, "unit": "uA/cm2"}, "current_density"); err != nil {
		t.Errorf("validateQuantity(5 uA/cm2, current_density) failed: %v", err)
	}
	if err := validateQuantity(map[string]any{"value": 5, "unit": "uA/cm2"}, "volume"); err == nil {
		t.Errorf("validateQuantity(5 uA/cm2, volume) should fail")
	}

	// unitFor factors for composed units in named dimensions must align with spec/units.json.
	ua, _ := unitFor("uA/cm2")
	ma, _ := unitFor("mA/cm2")
	if math.Abs(ua.Factor/ma.Factor-1e-3) > 1e-12 {
		t.Errorf("uA/cm2 factor / mA/cm2 factor = %g, want 0.001", ua.Factor/ma.Factor)
	}
	mlh, _ := unitFor("mL/h")
	ulm, _ := unitFor("uL/min")
	if math.Abs((60*ulm.Factor/mlh.Factor)-3.6) > 1e-9 {
		t.Errorf("60 uL/min -> mL/h via unitFor factors = %g, want 3.6", 60*ulm.Factor/mlh.Factor)
	}
}

func TestDisplayUnitComposedFormatting(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		// Existing registered units preserved.
		{"Cel", "°C"},
		{"mF/cm2", "mF/cm²"},
		{"1/s", "s⁻¹"},
		{"M-1*cm-1", "M⁻¹·cm⁻¹"},
		{"ohm", "Ω"},
		{"xg", "×g"},
		// Novel composed units auto-formatted.
		{"uA/cm2", "μA/cm²"},
		{"µA/cm2", "μA/cm²"},
		{"ug/kg", "μg/kg"},
		{"kohm/cm", "kΩ/cm"},
		{"Cel/h", "°C/h"},
		{"1/h", "h⁻¹"},
		{"um3", "μm³"},
		{"N/mm2", "N/mm²"},
		{"cells/cm2", "cells/cm²"},
		{"mS/cm", "mS/cm"},
		{"uM*s-1", "μM·s⁻¹"},
		// Non-composed symbols pass through unchanged.
		{"banana", "banana"},
		{"rpm", "rpm"},
		{"ratio", "ratio"},
	}
	for _, tc := range cases {
		if got := DisplayUnit(tc.in); got != tc.want {
			t.Errorf("DisplayUnit(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSelfDescribingLabelsAndXYCurveDataTable(t *testing.T) {
	assay := map[string]any{
		"kind":           "assay",
		"id":             "assay-lsv",
		"schema":         1,
		"title":          "LSV 极化测试",
		"endpoint":       "eta_10",
		"endpoint_label": "过电位 @ 10 mA/cm²",
		"unit":           "mV",
	}
	if err := specValidatorFor("assay", 1)(assay); err != nil {
		t.Fatalf("assay with endpoint_label rejected: %v", err)
	}

	readout := map[string]any{
		"kind":           "readout",
		"id":             "ro-eis",
		"schema":         1,
		"schema_id":      "eis_nyquist",
		"endpoint":       "r_ct",
		"endpoint_label": "电荷转移电阻",
		"value_kind":     "numeric",
		"unit":           "ohm",
	}
	if err := specValidatorFor("readout", 1)(readout); err != nil {
		t.Fatalf("readout with endpoint_label rejected: %v", err)
	}

	material := map[string]any{
		"kind":          "material",
		"id":            "mat-cat",
		"schema":        1,
		"name":          "IrO2",
		"role":          "catalyst",
		"role_label":    "OER 电催化剂",
		"source":        "lab_imported",
		"concentration": map[string]any{"value": 500, "unit": "ug/kg"},
	}
	if err := specValidatorFor("material", 1)(material); err != nil {
		t.Fatalf("material with role_label and ug/kg rejected: %v", err)
	}

	instr := map[string]any{
		"kind":        "instrument_profile",
		"id":          "inst-echem",
		"schema":      1,
		"class":       "potentiostat",
		"class_label": "电化学工作站",
		"capabilities": []any{
			map[string]any{"name": "LSV"},
		},
		"source": "built_in",
	}
	if err := specValidatorFor("instrument_profile", 1)(instr); err != nil {
		t.Fatalf("instrument_profile with class_label rejected: %v", err)
	}

	dt := map[string]any{
		"kind":   "data_table",
		"id":     "dt-tafel",
		"schema": 1,
		"title":  "Tafel 极化曲线",
		"layout": "xy_curve",
		"curve_config": map[string]any{
			"x_col":     "j",
			"y_cols":    []any{"eta"},
			"group_col": "catalyst",
			"x_scale":   "log10",
			"y_scale":   "linear",
			"ref_lines": []any{map[string]any{"axis": "x", "value": 10, "label": "10 mA/cm²"}},
		},
		"columns": []any{
			map[string]any{"key": "catalyst", "label": "催化剂", "value_kind": "categorical"},
			map[string]any{"key": "j", "label": "电流密度", "value_kind": "number", "unit": "uA/cm2"},
			map[string]any{"key": "eta", "label": "过电位", "value_kind": "number", "unit": "mV"},
		},
		"rows": []any{
			map[string]any{"catalyst": "IrO2", "j": 10000, "eta": 280},
		},
	}
	if err := specValidatorFor("data_table", 1)(dt); err != nil {
		t.Fatalf("data_table with layout=xy_curve and curve_config rejected: %v", err)
	}

	badDT := map[string]any{
		"kind":   "data_table",
		"id":     "dt-bad-layout",
		"schema": 1,
		"layout": "unknown_layout",
		"columns": []any{
			map[string]any{"key": "x", "label": "X", "value_kind": "number"},
		},
	}
	if err := specValidatorFor("data_table", 1)(badDT); err == nil || !strings.Contains(err.Error(), "xy_curve") {
		t.Fatalf("expected invalid layout error mentioning xy_curve, got: %v", err)
	}
}
