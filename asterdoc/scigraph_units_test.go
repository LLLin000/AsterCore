package asterdoc

import (
	"strings"
	"testing"
)

func TestBiologicalUnitsVsTechnicalWells(t *testing.T) {
	// Without explicit samples or bio_replicates mapping, biological units must NOT be fabricated by slicing wells.
	srcUnmapped := `---
asterml: "2.1"
title: BiologicalUnit vs TechWells (Unmapped)
---

` + "```asterlab" + `
id: gt-bio
kind: group_table
schema: 1
title: 分组设计
rows:
  - id: g_ctrl
    name: 对照组
    role: control
    independent_n: 3
    technical_repeats: 4
  - id: g_treat
    name: 给药组
    role: treatment
    independent_n: 3
    technical_repeats: 4
` + "```" + `

` + "```asterlab" + `
id: plate-bio
kind: plate
schema: 1
format: 48
groups:
  g_ctrl: [A1, A2, A3, A4, B1, B2, B3, B4, C1, C2, C3, C4]
  g_treat: [D1, D2, D3, D4, D5, D6, E1, E2, E3, E4, E5, E6, F1]
roles:
  F1: blank
` + "```" + `
`
	docUnmapped, err := Parse(srcUnmapped)
	if err != nil {
		t.Fatalf("Parse unmapped error: %v", err)
	}
	gUnmapped := BuildSciGraph(docUnmapped)
	if gUnmapped.ExperimentalUnitIndependence != "unknown" || gUnmapped.IndependentNKnown || gUnmapped.IndependentN != 0 {
		t.Fatalf("expected unknown/false/0 when samples & bio_replicates are omitted, got (%q, %v, %d)",
			gUnmapped.ExperimentalUnitIndependence, gUnmapped.IndependentNKnown, gUnmapped.IndependentN)
	}
	for _, bu := range gUnmapped.BiologicalUnits {
		if bu.ExperimentalUnitIndependence != "unknown" || bu.IndependentNKnown || bu.BioRepIndex != 0 {
			t.Fatalf("expected unfabricated unknown BiologicalUnit placeholder, got %+v", bu)
		}
	}

	// With explicit samples mapping, biological units group accurately and exclude blank wells.
	src := `---
asterml: "2.1"
title: BiologicalUnit vs TechWells
---

` + "```asterlab" + `
id: gt-bio
kind: group_table
schema: 1
title: 分组设计
rows:
  - id: g_ctrl
    name: 对照组
    role: control
    independent_n: 3
    technical_repeats: 4
  - id: g_treat
    name: 给药组
    role: treatment
    independent_n: 3
    technical_repeats: 4
` + "```" + `

` + "```asterlab" + `
id: plate-bio
kind: plate
schema: 1
format: 48
groups:
  g_ctrl: [A1, A2, A3, A4, B1, B2, B3, B4, C1, C2, C3, C4]
  g_treat: [D1, D2, D3, D4, D5, D6, E1, E2, E3, E4, E5, E6, F1]
samples:
  A1: C1
  A2: C1
  A3: C1
  A4: C1
  B1: C2
  B2: C2
  B3: C2
  B4: C2
  C1: C3
  C2: C3
  C3: C3
  C4: C3
  D1: T1
  D2: T1
  D3: T1
  D4: T1
  D5: T2
  D6: T2
  E1: T2
  E2: T2
  E3: T3
  E4: T3
  E5: T3
  E6: T3
roles:
  F1: blank
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	g := BuildSciGraph(doc)
	if g == nil {
		t.Fatal("BuildSciGraph returned nil")
	}

	ctrlBios := make([]BiologicalUnit, 0)
	treatBios := make([]BiologicalUnit, 0)
	for _, bu := range g.BiologicalUnits {
		switch bu.GroupID {
		case "g_ctrl":
			ctrlBios = append(ctrlBios, bu)
		case "g_treat":
			treatBios = append(treatBios, bu)
		}
	}

	if len(ctrlBios) != 3 {
		t.Fatalf("expected 3 BiologicalUnits for g_ctrl (n=3), got %d", len(ctrlBios))
	}
	if len(treatBios) != 3 {
		t.Fatalf("expected 3 BiologicalUnits for g_treat (n=3), got %d", len(treatBios))
	}

	for i, bu := range ctrlBios {
		if bu.BioRepIndex != i+1 {
			t.Errorf("ctrl bio unit %d: BioRepIndex=%d, want %d", i, bu.BioRepIndex, i+1)
		}
		if len(bu.TechWells) != 4 {
			t.Fatalf("ctrl bio unit %d: len(TechWells)=%d, want 4 (%v)", i, len(bu.TechWells), bu.TechWells)
		}
		for tIdx, tw := range bu.TechWells {
			if !strings.HasPrefix(tw, "plate-bio:") {
				t.Errorf("TechWell %q missing plateID:wellID prefix", tw)
			}
			wellID := strings.TrimPrefix(tw, "plate-bio:")
			u, ok := g.UnitForWell("plate-bio", wellID)
			if !ok {
				t.Fatalf("UnitForWell(plate-bio, %s) not found", wellID)
			}
			if u.BiologicalUnitID != bu.ID {
				t.Errorf("well %s BiologicalUnitID=%q, want %q", wellID, u.BiologicalUnitID, bu.ID)
			}
			if u.TechRepIndex != tIdx+1 {
				t.Errorf("well %s TechRepIndex=%d, want %d", wellID, u.TechRepIndex, tIdx+1)
			}
			if u.RepIndex != i*4+tIdx+1 {
				t.Errorf("well %s backward-compat RepIndex=%d, want %d", wellID, u.RepIndex, i*4+tIdx+1)
			}
		}
	}

	// Blank well F1 must not belong to any BiologicalUnit.
	blankUnit, ok := g.UnitForWell("plate-bio", "F1")
	if !ok {
		t.Fatal("UnitForWell(plate-bio, F1) not found")
	}
	if !blankUnit.Blank || blankUnit.BiologicalUnitID != "" || blankUnit.TechRepIndex != 0 {
		t.Errorf("blank well F1 should not be assigned to a BiologicalUnit: %+v", blankUnit)
	}
}

func TestDistinctContainersSharingGroupIDRemainDistinct(t *testing.T) {
	src := `---
asterml: "2.1"
title: Multi-container shared group
---

` + "```asterlab" + `
id: gt-shared
kind: group_table
schema: 1
title: 分组
rows:
  - id: g_shared
    name: 共享处理组
    role: treatment
    independent_n: 3
    technical_repeats: 4
` + "```" + `

` + "```asterlab" + `
id: plate-1
kind: plate
schema: 1
format: 12
groups:
  g_shared: [A1, A2, A3, A4, B1, B2]
samples:
  A1: S1
  A2: S1
  A3: S2
  A4: S2
  B1: S3
  B2: S3
` + "```" + `

` + "```asterlab" + `
id: plate-2
kind: plate
schema: 1
format: 12
groups:
  g_shared: [A1, A2, A3, A4, B1, B2]
samples:
  A1: S1
  A2: S1
  A3: S2
  A4: S2
  B1: S3
  B2: S3
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	g := BuildSciGraph(doc)
	if len(g.Containers) != 2 {
		t.Fatalf("expected 2 distinct containers, got %d", len(g.Containers))
	}
	if g.Containers[0].ID != "plate-1" || g.Containers[1].ID != "plate-2" {
		t.Fatalf("container IDs = [%s, %s], want [plate-1, plate-2]", g.Containers[0].ID, g.Containers[1].ID)
	}
	if g.Containers[0].SampleWells != 6 || g.Containers[1].SampleWells != 6 {
		t.Fatalf("container SampleWells = [%d, %d], want [6, 6]", g.Containers[0].SampleWells, g.Containers[1].SampleWells)
	}

	u1, ok1 := g.UnitForWell("plate-1", "A1")
	u2, ok2 := g.UnitForWell("plate-2", "A1")
	if !ok1 || !ok2 {
		t.Fatalf("expected both plate-1:A1 and plate-2:A1 units to exist")
	}
	if u1.PlateID == u2.PlateID {
		t.Fatalf("distinct containers collapsed into same PlateID %q", u1.PlateID)
	}

	var sharedBios []BiologicalUnit
	for _, bu := range g.BiologicalUnits {
		if bu.GroupID == "g_shared" {
			sharedBios = append(sharedBios, bu)
		}
	}
	if len(sharedBios) != 3 {
		t.Fatalf("expected 3 BiologicalUnits for g_shared across 2 plates, got %d", len(sharedBios))
	}
	totalTech := 0
	for _, bu := range sharedBios {
		totalTech += len(bu.TechWells)
		if len(bu.TechWells) != 4 {
			t.Errorf("bio unit %s has %d tech wells, want 4", bu.ID, len(bu.TechWells))
		}
	}
	if totalTech != 12 {
		t.Errorf("total tech wells = %d, want 12", totalTech)
	}
}

func TestExperimentalUnitIndependence_UnknownMultiSliceAndUnassigned(t *testing.T) {
	t.Run("multi_slice_without_randomization_or_independent_n", func(t *testing.T) {
		src := `---
asterml: "2.1"
title: Ambiguous Multi-Slice Histology
---

` + "```asterlab" + `
id: exp-slice
kind: experiment
schema: 1
title: 组织切片成像
experimental_unit: tissue_slice
` + "```" + `

` + "```asterlab" + `
id: gt-slice
kind: group_table
schema: 1
rows:
  - id: g_treat
    name: 处理组
    role: treatment
    technical_repeats: 4
` + "```" + `

` + "```asterlab" + `
id: plate-slice
kind: plate
schema: 1
format: 12
groups:
  g_treat: [A1, A2, A3, A4]
samples:
  A1: Mouse1-slice1
  A2: Mouse1-slice2
  A3: Mouse1-slice3
  A4: Mouse1-slice4
` + "```" + `
`
		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		g := BuildSciGraph(doc)
		if g.ExperimentalUnitIndependence != "unknown" {
			t.Errorf("SciGraph.ExperimentalUnitIndependence = %q, want %q", g.ExperimentalUnitIndependence, "unknown")
		}
		if g.IndependentN != 0 || g.IndependentNKnown || g.IndependentNPtr() != nil {
			t.Errorf("SciGraph unknown sample count leaked as numeric: n=%d known=%v ptr=%v", g.IndependentN, g.IndependentNKnown, g.IndependentNPtr())
		}
		if g.FormatSampleN() == "n = 0" || !strings.Contains(g.FormatSampleN(), "待确认") {
			t.Errorf("SciGraph.FormatSampleN() = %q, must report 待确认 rather than n=0", g.FormatSampleN())
		}
		if g.UnitStatus != "unknown" {
			t.Errorf("SciGraph.UnitStatus = %q, want %q", g.UnitStatus, "unknown")
		}
		if len(g.BiologicalUnits) != 1 {
			t.Fatalf("expected 1 unconfirmed BiologicalUnit placeholder (NOT 4 slices equated to n=4), got %d", len(g.BiologicalUnits))
		}
		bu := g.BiologicalUnits[0]
		if bu.ExperimentalUnitIndependence != "unknown" || bu.IndependentN != 0 || bu.IndependentNKnown || bu.IndependentNPtr() != nil || bu.UnitStatus != "unknown" || bu.BioRepIndex != 0 {
			t.Errorf("unexpected BiologicalUnit for ambiguous multi-slice: %+v", bu)
		}
		if len(bu.TechWells) != 4 {
			t.Errorf("expected 4 TechWells preserved on unconfirmed unit, got %d", len(bu.TechWells))
		}
		for _, w := range []string{"A1", "A2", "A3", "A4"} {
			u, ok := g.UnitForWell("plate-slice", w)
			if !ok {
				t.Fatalf("UnitForWell(%s) missing", w)
			}
			if u.BiologicalUnitID != "" || u.TechRepIndex != 0 {
				t.Errorf("well %s should not have confirmed BiologicalUnitID when unknown: %+v", w, u)
			}
		}
	})

	t.Run("unassigned_grouping_level", func(t *testing.T) {
		src := `---
asterml: "2.1"
title: Unassigned Grouping Level
---

` + "```asterlab" + `
id: gt-unassigned
kind: group_table
schema: 1
rows:
  - id: unassigned_pool
    name: 未指定独立单位分组
    role: treatment
` + "```" + `

` + "```asterlab" + `
id: plate-unassigned
kind: plate
schema: 1
format: 12
groups:
  unassigned_pool: [A1, A2, A3]
samples:
  A1: Slice-1
  A2: Slice-2
  A3: Slice-3
` + "```" + `
`
		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		g := BuildSciGraph(doc)
		if g.ExperimentalUnitIndependence != "unknown" || g.IndependentN != 0 || g.UnitStatus != "unknown" {
			t.Errorf("expected unknown/0 for unassigned grouping, got (%q, %d, %q)",
				g.ExperimentalUnitIndependence, g.IndependentN, g.UnitStatus)
		}
		if len(g.BiologicalUnits) != 1 || g.BiologicalUnits[0].IndependentN != 0 || g.BiologicalUnits[0].ExperimentalUnitIndependence != "unknown" {
			t.Errorf("expected 1 unconfirmed unassigned BiologicalUnit, got %+v", g.BiologicalUnits)
		}
	})

	t.Run("same_subject_conflict_marks_unknown", func(t *testing.T) {
		src := `---
asterml: "2.1"
title: Same Subject Pseudoreplication Conflict
---

` + "```asterlab" + `
id: gt-conflict
kind: group_table
schema: 1
rows:
  - id: g_ctrl
    name: 对照组
    role: control
    independent_n: 4
` + "```" + `

` + "```asterlab" + `
id: plate-conflict
kind: plate
schema: 1
format: 12
groups:
  g_ctrl: [A1, A2, A3, A4]
samples:
  A1: Mouse-1
  A2: Mouse-1
  A3: Mouse-2
  A4: Mouse-2
` + "```" + `
`
		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		g := BuildSciGraph(doc)
		if g.ExperimentalUnitIndependence != "unknown" || g.IndependentN != 0 || g.UnitStatus != "unknown" {
			t.Errorf("expected unknown/0 when 2 subjects conflict with independent_n=4, got (%q, %d, %q)",
				g.ExperimentalUnitIndependence, g.IndependentN, g.UnitStatus)
		}
	})
}

func TestExperimentalUnitIndependence_ConfirmedAndInferred(t *testing.T) {
	t.Run("confirmed_with_experiment_unit_randomization_and_independent_n", func(t *testing.T) {
		src := `---
asterml: "2.1"
title: Confirmed Mouse Study
---

` + "```asterlab" + `
id: exp-mouse
kind: experiment
schema: 1
title: 小鼠分组对照
experimental_unit: mouse
randomization: 随机数字表法分组
` + "```" + `

` + "```asterlab" + `
id: gt-mouse
kind: group_table
schema: 1
rows:
  - id: g_ctrl
    name: 对照组
    role: control
    independent_n: 3
    technical_repeats: 2
` + "```" + `

` + "```asterlab" + `
id: plate-mouse
kind: plate
schema: 1
format: 12
groups:
  g_ctrl: [A1, A2, A3, A4, B1, B2]
samples:
  A1: Mouse-1
  A2: Mouse-1
  A3: Mouse-2
  A4: Mouse-2
  B1: Mouse-3
  B2: Mouse-3
` + "```" + `
`
		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		g := BuildSciGraph(doc)
		if g.ExperimentalUnitIndependence != "confirmed" || g.IndependentN != 3 || g.UnitStatus != "confirmed" {
			t.Fatalf("expected confirmed/3, got (%q, %d, %q)",
				g.ExperimentalUnitIndependence, g.IndependentN, g.UnitStatus)
		}
		if len(g.BiologicalUnits) != 3 {
			t.Fatalf("expected 3 BiologicalUnits, got %d", len(g.BiologicalUnits))
		}
		for _, bu := range g.BiologicalUnits {
			if bu.ExperimentalUnitIndependence != "confirmed" || bu.IndependentN != 3 || bu.UnitStatus != "confirmed" {
				t.Errorf("unexpected BiologicalUnit metadata: %+v", bu)
			}
			if len(bu.TechWells) != 2 {
				t.Errorf("expected 2 TechWells per mouse, got %v", bu.TechWells)
			}
		}
	})

	t.Run("unknown_when_no_samples_or_bio_replicates_mapping", func(t *testing.T) {
		src := `---
asterml: "2.1"
title: Unmapped Group Independent N
---

` + "```asterlab" + `
id: gt-inf
kind: group_table
schema: 1
rows:
  - id: g_ctrl
    name: 对照组
    role: control
    independent_n: 3
` + "```" + `

` + "```asterlab" + `
id: plate-inf
kind: plate
schema: 1
format: 12
groups:
  g_ctrl: [A1, A2, A3, A4, B1, B2]
` + "```" + `
`
		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		g := BuildSciGraph(doc)
		if g.ExperimentalUnitIndependence != "unknown" || g.IndependentN != 0 || g.IndependentNKnown || g.UnitStatus != "unknown" {
			t.Fatalf("expected unknown/0/false/unknown without samples/bio_replicates, got (%q, %d, %v, %q)",
				g.ExperimentalUnitIndependence, g.IndependentN, g.IndependentNKnown, g.UnitStatus)
		}
		if len(g.BiologicalUnits) != 1 || g.BiologicalUnits[0].ID != "g_ctrl:unknown" {
			t.Fatalf("expected 1 unfabricated unknown BiologicalUnit, got %+v", g.BiologicalUnits)
		}
		if g.BiologicalUnits[0].ExperimentalUnitIndependence != "unknown" || g.BiologicalUnits[0].IndependentNKnown {
			t.Fatalf("unexpected BiologicalUnit: %+v", g.BiologicalUnits[0])
		}
	})

	t.Run("inferred_from_bio_replicates_and_randomization", func(t *testing.T) {
		src := `---
asterml: "2.1"
title: Inferred BioReplicates
---

` + "```asterlab" + `
id: exp-br
kind: experiment
schema: 1
title: 动物组织测定
experimental_unit: mouse
randomization: block
` + "```" + `

` + "```asterlab" + `
id: gt-br
kind: group_table
schema: 1
rows:
  - id: g_treat
    name: 给药组
    role: treatment
` + "```" + `

` + "```asterlab" + `
id: plate-br
kind: plate
schema: 1
format: 12
groups:
  g_treat: [A1, A2, A3, A4]
layers:
  bio_replicate:
    A1: 1
    A2: 1
    A3: 2
    A4: 2
` + "```" + `
`
		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		g := BuildSciGraph(doc)
		if g.ExperimentalUnitIndependence != "inferred" || g.IndependentN != 2 || g.UnitStatus != "inferred" {
			t.Fatalf("expected inferred/2, got (%q, %d, %q)",
				g.ExperimentalUnitIndependence, g.IndependentN, g.UnitStatus)
		}
		if len(g.BiologicalUnits) != 2 {
			t.Fatalf("expected 2 BiologicalUnits, got %d", len(g.BiologicalUnits))
		}
	})
}
