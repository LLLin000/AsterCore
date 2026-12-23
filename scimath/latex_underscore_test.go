package scimath

import (
	"math"
	"testing"
)

func TestLatexEscapedUnderscore(t *testing.T) {
	cases := []struct {
		name string
		expr string
		vars map[string]float64
		want float64
	}{
		{
			name: "V_{seed\\_tot}",
			expr: `V_{seed\_tot} \times 1.2`,
			vars: map[string]float64{"V_seed_tot": 24},
			want: 28.8,
		},
		{
			name: "V_{dye\\_well}",
			expr: `\frac{V_{dye\_well}}{1000} \times 3`,
			vars: map[string]float64{"V_dye_well": 3600},
			want: 10.8,
		},
		{
			name: "multiple escaped underscores",
			expr: `V_{seed\_tot\_ul} + V_{dye\_well\_ul}`,
			vars: map[string]float64{"V_seed_tot_ul": 100, "V_dye_well_ul": 50},
			want: 150,
		},
		{
			name: "text escaped underscore",
			expr: `V_{\text{seed\_tot}} \times 2`,
			vars: map[string]float64{"V_seed_tot": 12.5},
			want: 25,
		},
		{
			name: "top-level escaped underscore",
			expr: `seed\_tot + dye\_well`,
			vars: map[string]float64{"seed_tot": 10, "dye_well": 5},
			want: 15,
		},
		{
			name: "numeric escaped subscript",
			expr: `V_{1\_2} \times 4`,
			vars: map[string]float64{"V_1_2": 2.5},
			want: 10,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := Validate(tc.expr); err != nil {
				t.Fatalf("Validate(%q) failed: %v", tc.expr, err)
			}
			got, err := Eval(tc.expr, tc.vars)
			if err != nil {
				t.Fatalf("Eval(%q) failed: %v", tc.expr, err)
			}
			if math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("Eval(%q) = %g, want %g", tc.expr, got, tc.want)
			}
		})
	}

	vars := ExtractVars(`V_{seed\_tot} + \frac{V_{dye\_well}}{1000}`)
	if len(vars) != 2 || vars[0] != "V_seed_tot" || vars[1] != "V_dye_well" {
		t.Fatalf("ExtractVars returned %v, want [V_seed_tot V_dye_well]", vars)
	}
}
