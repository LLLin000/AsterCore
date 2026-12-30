package scimath

import (
	"math"
	"strings"
	"testing"
)

func TestComputeCentrifuge_BidirectionalAndSafety(t *testing.T) {
	// r = 100 mm = 10 cm, RPM = 10000 -> RCF = 1.118e-5 * 10 * 1e8 = 11180 x g
	res := ComputeCentrifuge(CentrifugeInput{Mode: "rpm_to_rcf", RadiusMM: 100, RPM: 10000, MaxRotorRPM: 15000})
	if !res.Valid || math.Abs(res.RCF-11180) > 0.1 || res.SafetyWarn != "" {
		t.Fatalf("rpm_to_rcf mismatch: %+v", res)
	}
	inv := ComputeCentrifuge(CentrifugeInput{Mode: "rcf_to_rpm", RadiusMM: 100, RCF: 11180})
	if !inv.Valid || math.Abs(inv.RPM-10000) > 0.1 {
		t.Fatalf("rcf_to_rpm mismatch: %+v", inv)
	}
	over := ComputeCentrifuge(CentrifugeInput{Mode: "rpm_to_rcf", RadiusMM: 100, RPM: 16000, MaxRotorRPM: 14000})
	if !over.Valid || !strings.Contains(over.SafetyWarn, "安全警示") {
		t.Fatalf("expected max RPM safety warning, got %+v", over)
	}
	bad := ComputeCentrifuge(CentrifugeInput{Mode: "rpm_to_rcf", RadiusMM: 0, RPM: 5000})
	if bad.Valid {
		t.Fatalf("expected invalid radius rejection")
	}
}

func TestComputeMolarity_Stoichiometry(t *testing.T) {
	// NaCl MW=58.44, 150 mM in 500 mL -> 150 * 500 * 58.44 * 1e-3 = 4383 mg = 4.383 g
	res := ComputeMolarity(MolarityInput{Mode: "mass_from_molarity", MWGPerMol: 58.44, MolarityMM: 150, VolumeML: 500})
	if !res.Valid || math.Abs(res.MassMG-4383.0) > 0.01 || math.Abs(res.MassG-4.383) > 0.0001 {
		t.Fatalf("mass_from_molarity mismatch: %+v", res)
	}
	inv := ComputeMolarity(MolarityInput{Mode: "molarity_from_mass", MWGPerMol: 58.44, MassMG: 4383.0, VolumeML: 500})
	if !inv.Valid || math.Abs(inv.MolarityMM-150.0) > 0.01 {
		t.Fatalf("molarity_from_mass mismatch: %+v", inv)
	}
	pct := ComputeMolarity(MolarityInput{Mode: "percent_wv", MWGPerMol: 100, PercentWV: 5, VolumeML: 200})
	if !pct.Valid || math.Abs(pct.MassG-10.0) > 0.001 || math.Abs(pct.ConcMGPerML-50.0) > 0.001 {
		t.Fatalf("percent_wv mismatch: %+v", pct)
	}
	// Optional purity (95%), salt factor (1.2), and density (1.1 g/mL):
	// effMW = 100 * 1.2 = 120; pureMass = 10 * 50 * 120 * 1e-3 = 60 mg; weighed = 60 / 0.95; volUL = weighed / 1.1.
	adj := ComputeMolarity(MolarityInput{
		Mode: "mass_from_molarity", MWGPerMol: 100, MolarityMM: 10, VolumeML: 50,
		PurityPct: 95, SaltFactor: 1.2, DensityGPerML: 1.1,
	})
	wantMass := 60.0 / 0.95
	wantVol := wantMass / 1.1
	if !adj.Valid || math.Abs(adj.MassMG-wantMass) > 1e-6 || math.Abs(adj.LiquidVolumeUL-wantVol) > 1e-6 {
		t.Fatalf("purity/salt/density mismatch: got mass=%v vol=%v want mass=%v vol=%v", adj.MassMG, adj.LiquidVolumeUL, wantMass, wantVol)
	}
	// Backward compatibility when DensityGPerML == 0
	if res.LiquidVolumeUL != 0 {
		t.Fatalf("expected 0 LiquidVolumeUL when density omitted, got %v", res.LiquidVolumeUL)
	}
}

func TestComputeCentrifuge_BothLimitsAndNonFinite(t *testing.T) {
	// r = 100 mm = 10 cm, RPM = 16000 -> RCF = 1.118e-5 * 10 * 2.56e8 = 28620.8 x g
	both := ComputeCentrifuge(CentrifugeInput{
		Mode: "rpm_to_rcf", RadiusMM: 100, RPM: 16000,
		MaxRotorRPM: 14000, MaxRotorRCF: 20000, TempC: -20,
	})
	if !both.Valid {
		t.Fatalf("expected valid (with warning), got %+v", both)
	}
	if !strings.Contains(both.SafetyWarn, "RPM") || !strings.Contains(both.SafetyWarn, "×g") {
		t.Fatalf("expected BOTH RPM and RCF violations reported, got %q", both.SafetyWarn)
	}
	// Negative TempC is allowed; NaN/Inf on any field rejected.
	badInputs := []CentrifugeInput{
		{Mode: "rpm_to_rcf", RadiusMM: math.NaN(), RPM: 1000},
		{Mode: "rpm_to_rcf", RadiusMM: 100, RPM: math.Inf(1)},
		{Mode: "rcf_to_rpm", RadiusMM: 100, RCF: math.NaN()},
		{Mode: "rpm_to_rcf", RadiusMM: 100, RPM: 1000, MaxRotorRPM: math.NaN()},
		{Mode: "rpm_to_rcf", RadiusMM: 100, RPM: 1000, MaxRotorRCF: math.Inf(1)},
		{Mode: "rpm_to_rcf", RadiusMM: 100, RPM: 1000, DurationMin: -1},
		{Mode: "rpm_to_rcf", RadiusMM: 100, RPM: 1000, TempC: math.NaN()},
		{Mode: "rpm_to_rcf", RadiusMM: 100, RPM: 1000, MaxRotorRPM: -100},
		{Mode: "rpm_to_rcf", RadiusMM: 100, RPM: 1000, MaxRotorRCF: -100},
	}
	for i, bi := range badInputs {
		if r := ComputeCentrifuge(bi); r.Valid {
			t.Fatalf("badInput %d expected invalid, got %+v", i, r)
		}
	}
}

func TestComputeMolarity_AllInputsNonFiniteRejected(t *testing.T) {
	badInputs := []MolarityInput{
		{Mode: "mass_from_molarity", MWGPerMol: math.NaN(), MolarityMM: 10, VolumeML: 50},
		{Mode: "mass_from_molarity", MWGPerMol: 100, MolarityMM: math.Inf(1), VolumeML: 50},
		{Mode: "mass_from_molarity", MWGPerMol: 100, MolarityMM: 10, VolumeML: math.NaN()},
		{Mode: "molarity_from_mass", MWGPerMol: 100, MassMG: math.Inf(-1), VolumeML: 50},
		{Mode: "percent_wv", MWGPerMol: 100, PercentWV: math.NaN(), VolumeML: 50},
		{Mode: "mgml_to_mm", MWGPerMol: 100, ConcMGPerML: math.Inf(1)},
		{Mode: "mass_from_molarity", MWGPerMol: 100, MolarityMM: 10, VolumeML: 50, PurityPct: math.NaN()},
		{Mode: "mass_from_molarity", MWGPerMol: 100, MolarityMM: 10, VolumeML: 50, SaltFactor: math.Inf(1)},
		{Mode: "mass_from_molarity", MWGPerMol: 100, MolarityMM: 10, VolumeML: 50, DensityGPerML: math.NaN()},
	}
	for i, bi := range badInputs {
		if r := ComputeMolarity(bi); r.Valid {
			t.Fatalf("badInput %d expected invalid, got %+v", i, r)
		}
	}
}
