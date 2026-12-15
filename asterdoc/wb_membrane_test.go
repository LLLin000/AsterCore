package asterdoc

import "testing"

func TestWBMembrane_CutCollisionHostConflictAndRoundTrip(t *testing.T) {
	m := DefaultWBMembraneModel()
	if len(m.Strips) != 2 {
		t.Fatalf("expected 2 strips from 75 kDa cut, got %d", len(m.Strips))
	}
	issues := ValidateWBMembrane(m)
	if len(issues) != 0 {
		t.Fatalf("default WB membrane should have 0 issues (COL1A1=Rabbit + Vinculin=Mouse in strip1; GAPDH=Rabbit in strip2), got %+v", issues)
	}

	// 1. Cut proximity < 5 kDa from GAPDH (37 kDa) -> emits risk warning with log dRf margin (non-blocking)
	badCut := DefaultWBMembraneModel()
	badCut.CutLines = append(badCut.CutLines, WBCutLine{ID: "cut-bad", CutKDa: 39.5, Label: "39.5 kDa"})
	AssignTargetsToStrips(&badCut)
	issuesBadCut := ValidateWBMembrane(badCut)
	if blk, ok := HasBlockingWBMembraneIssue(issuesBadCut); ok {
		t.Fatalf("did not expect cut proximity warning to hard-block, got %+v", blk)
	}
	foundCutWarn := false
	for _, it := range issuesBadCut {
		if it.Code == "cut_band_collision" && it.Severity == "warning" {
			foundCutWarn = true
		}
	}
	if !foundCutWarn {
		t.Fatalf("expected cut_band_collision warning with dRf hint, got %+v", issuesBadCut)
	}

	// 1b. Gel -> Membrane provenance inherits exact gel Marker Rf (70 kDa = 0.40) and flags extrapolated ranges
	gel := DefaultGelLanesModel("sds_page")
	linkedWB := NewWBMembraneFromGel("plate-gel", gel)
	if linkedWB.GelRef != "plate-gel" || linkedWB.CalibrationSource != "planned_from_gel" {
		t.Fatalf("expected Gel provenance linkage, got %+v", linkedWB)
	}
	if !linkedWB.Strips[0].Extrapolated || !linkedWB.Strips[1].Extrapolated {
		t.Fatalf("expected strips extending to 10/250 kDa beyond 15-180 kDa marker to mark Extrapolated, got %+v", linkedWB.Strips)
	}

	// 2. Same strip same host conflict (remove 75 kDa cut so COL1A1 Rabbit & GAPDH Rabbit share 1 strip)
	clash := DefaultWBMembraneModel()
	clash.CutLines = nil
	AssignTargetsToStrips(&clash)
	issuesClash := ValidateWBMembrane(clash)
	foundHostConflict := false
	for _, it := range issuesClash {
		if it.Code == "same_strip_host_conflict" {
			foundHostConflict = true
		}
	}
	if !foundHostConflict {
		t.Fatalf("expected same_strip_host_conflict when Rabbit COL1A1 and Rabbit GAPDH share strip, got %+v", issuesClash)
	}

	// 3. Axis unit must be kDa (bp or mm rejected)
	badUnit := DefaultWBMembraneModel()
	badUnit.AxisUnit = "bp"
	if blk, ok := HasBlockingWBMembraneIssue(ValidateWBMembrane(badUnit)); !ok || blk.Code != "invalid_axis_unit" {
		t.Fatalf("expected invalid_axis_unit blocking error for bp, got %+v", blk)
	}

	// 4. Round-trip through AsterML Parse
	data := SerializeWBMembraneToAttachment("attachment-wb", "WB 裁膜", m)
	src := "---\nasterml: \"2.1\"\nid: exp-wb\ntitle: WB\nstage: planned\n---\n\n```asterlab\n" + mustYAML(t, data) + "```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse WB attachment failed: %v\n%s", err, src)
	}
	parsed, ok := ParseWBMembraneFromAttachment(doc.Modules[0].Data)
	if !ok || len(parsed.Strips) != 2 || len(parsed.Targets) != 3 {
		t.Fatalf("ParseWBMembraneFromAttachment mismatch: ok=%v parsed=%+v", ok, parsed)
	}
}
