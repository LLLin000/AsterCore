package asterdoc

import (
	"math"
	"testing"
)

func TestWave6Calculators_RoundTripAndPreserveOnInvalid(t *testing.T) {
	// CentrifugeModel: MaxRotorRCF and TempC survive round-trip.
	cent := CentrifugeModel{
		ID:          "calc-cent-1",
		Title:       "高速离心换算",
		Mode:        "rcf_to_rpm",
		RotorName:   "FA-45-24-11",
		RadiusMM:    85,
		RCF:         12000,
		MaxRotorRPM: 15000,
		MaxRotorRCF: 21300,
		DurationMin: 10,
		TempC:       -4,
	}
	centMap := cent.ToBlockMap("calc-cent-1")
	parsedCent, ok := ParseCentrifugeFromCalculator(centMap)
	if !ok {
		t.Fatalf("ParseCentrifugeFromCalculator failed")
	}
	if parsedCent.MaxRotorRCF != 21300 || parsedCent.TempC != -4 || parsedCent.MaxRotorRPM != 15000 {
		t.Fatalf("Centrifuge round-trip lost fields: %+v", parsedCent)
	}
	if parsedCent.RPM <= 0 {
		t.Fatalf("expected computed RPM > 0, got %v", parsedCent.RPM)
	}

	// CentrifugeModel: invalid input (RadiusMM == 0) must NOT zero user RPM / RCF.
	badCent := cent
	badCent.RadiusMM = 0
	badCent.RPM = 7777
	badCent.RCF = 8888
	badCentParsed, ok := ParseCentrifugeFromCalculator(badCent.ToBlockMap("calc-cent-bad"))
	if !ok {
		t.Fatalf("ParseCentrifugeFromCalculator failed for invalid input")
	}
	if badCentParsed.RPM != 7777 || badCentParsed.RCF != 8888 {
		t.Fatalf("ToBlockMap overwrote user inputs on invalid centrifuge: rpm=%v rcf=%v", badCentParsed.RPM, badCentParsed.RCF)
	}

	// MolarityModel: ConcMGPerML, PurityPct, SaltFactor, DensityGPerML survive round-trip.
	mol := MolarityModel{
		ID:            "calc-mol-1",
		Title:         "抗体摩尔浓度",
		Mode:          "mgml_to_mm",
		SoluteName:    "DrugX HCl",
		MWGPerMol:     400,
		ConcMGPerML:   2.5,
		VolumeML:      10,
		PurityPct:     95,
		SaltFactor:    1.15,
		DensityGPerML: 1.05,
	}
	parsedMol, ok := ParseMolarityFromCalculator(mol.ToBlockMap("calc-mol-1"))
	if !ok {
		t.Fatalf("ParseMolarityFromCalculator failed")
	}
	if parsedMol.ConcMGPerML != 2.5 || parsedMol.PurityPct != 95 || parsedMol.SaltFactor != 1.15 || parsedMol.DensityGPerML != 1.05 {
		t.Fatalf("Molarity round-trip lost advanced fields: %+v", parsedMol)
	}
	wantMM := (2.5 * 1000.0 * 0.95) / (400.0 * 1.15)
	if math.Abs(parsedMol.MolarityMM-wantMM) > 1e-6 {
		t.Fatalf("Molarity mgml_to_mm mismatch: got %v want %v", parsedMol.MolarityMM, wantMM)
	}

	// MolarityModel: invalid input (MW == 0) must NOT zero user MolarityMM / MassMG / PercentWV / ConcMGPerML.
	badMol := MolarityModel{
		ID:          "calc-mol-bad",
		Mode:        "mass_from_molarity",
		MWGPerMol:   0,
		MolarityMM:  123,
		VolumeML:    50,
		MassMG:      456,
		PercentWV:   7.5,
		ConcMGPerML: 75,
	}
	badMolParsed, ok := ParseMolarityFromCalculator(badMol.ToBlockMap("calc-mol-bad"))
	if !ok {
		t.Fatalf("ParseMolarityFromCalculator failed for invalid input")
	}
	if badMolParsed.MolarityMM != 123 || badMolParsed.MassMG != 456 || badMolParsed.PercentWV != 7.5 || badMolParsed.ConcMGPerML != 75 {
		t.Fatalf("ToBlockMap overwrote user inputs on invalid molarity: %+v", badMolParsed)
	}
}
