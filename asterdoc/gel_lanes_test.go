package asterdoc

import (
	"math"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func mustYAML(t *testing.T, v any) string {
	t.Helper()
	b, err := yaml.Marshal(v)
	if err != nil {
		t.Fatalf("yaml.Marshal: %v", err)
	}
	return string(b)
}

func TestGelLanes_LogCalibrationOverflowAndUnitGuards(t *testing.T) {
	m := DefaultGelLanesModel("sds_page")
	// Non-linear log10 calibration: 100 -> 0.25, 25 -> 0.75 => midpoint in log10 is sqrt(2500)=50 kDa (Rf=0.50),
	// whereas linear physical interpolation would wrongly produce 62.5 kDa!
	marks := []GelLadderBand{
		{Size: 100, Unit: "kDa", Rf: 0.25},
		{Size: 25, Unit: "kDa", Rf: 0.75},
	}
	rf50, ok := LogRfFromSize(marks, 50)
	if !ok || math.Abs(rf50-0.50) > 1e-4 {
		t.Fatalf("expected non-linear log10 Rf(50 kDa)=0.50, got (%v, %v)", rf50, ok)
	}
	rf625, ok := LogRfFromSize(marks, 62.5)
	if !ok || math.Abs(rf625-0.50) < 0.05 {
		t.Fatalf("expected 62.5 kDa not to sit linearly at midpoint Rf=0.50, got %v", rf625)
	}

	// Overflow test: lane volume > MaxWellVolUL triggers blocking well_volume_overflow
	m.Lanes[1].LoadVolUL = 35
	issues := ValidateGelLanes(m)
	if _, blocked := HasBlockingGelLanesIssue(issues); !blocked {
		t.Fatalf("expected blocking overflow issue for 35 uL > 30 uL")
	}

	// Cross-unit mixing & mm rejection
	badMM := DefaultGelLanesModel("sds_page")
	badMM.AxisUnit = "mm"
	if _, blocked := HasBlockingGelLanesIssue(ValidateGelLanes(badMM)); !blocked {
		t.Fatalf("expected mm axis unit to be blocked")
	}
	badCross := DefaultGelLanesModel("sds_page")
	badCross.Lanes[1].ExpectedUnit = "bp"
	issuesCross := ValidateGelLanes(badCross)
	if len(issuesCross) == 0 || !issuesCross[0].Blocking || !strings.Contains(issuesCross[0].Code, "cross_unit") {
		t.Fatalf("expected kDa gel with bp target to be blocked, got %+v", issuesCross)
	}

	// Round-trip through AsterML Parse & validatePlate
	clean := DefaultGelLanesModel("sds_page")
	grp := map[string]any{
		"kind": "group_table", "id": "gt-gel", "schema": 1, "title": "实验分组",
		"rows": []any{
			map[string]any{"id": "Marker", "name": "Marker", "independent_n": 1, "role": "standard"},
			map[string]any{"id": "Control", "name": "Control", "independent_n": 2, "role": "control"},
			map[string]any{"id": "Model", "name": "Model", "independent_n": 2, "role": "treatment"},
		},
	}
	data := SerializeGelLanesToPlateData("plate-gel", "SDS-PAGE", clean)
	docSrc := "---\nasterml: \"2.1\"\nid: exp-gel-test\ntitle: Gel Test\nstage: planned\n---\n\n```asterlab\n" +
		mustYAML(t, grp) + "```\n\n```asterlab\n" + mustYAML(t, data) + "```\n"
	doc, err := Parse(docSrc)
	if err != nil {
		t.Fatalf("Parse gel_lanes AsterML failed: %v\nsrc=%s", err, docSrc)
	}
	p, ok := doc.PlateByID("plate-gel")
	if !ok {
		t.Fatalf("PlateByID(plate-gel) missing")
	}
	if p.Roles["1"] != "standard" {
		t.Fatalf("expected ladder role standard in plate.Roles, got %q", p.Roles["1"])
	}
	parsed, ok := ParseGelLanesFromPlate(p)
	if !ok || parsed.AxisUnit != "kDa" || len(parsed.Lanes) != len(clean.Lanes) || len(parsed.Lanes[1].TargetProteins) != 3 {
		t.Fatalf("ParseGelLanesFromPlate mismatch: ok=%v parsed=%+v", ok, parsed)
	}
}
