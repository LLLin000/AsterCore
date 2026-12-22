package asterdoc

import (
	"reflect"
	"testing"
)

func TestEdgePBSNotConflatedWithAnalyticalBlank(t *testing.T) {
	plan := ComputePlateLayout(PlateLayoutSpec{
		Format: 12,
		Groups: []PlateLayoutGroupSpec{
			{ID: "ctrl", Name: "Control", Role: "control", Replicates: 3},
			{ID: "drug", Name: "Drug", Role: "treatment", Replicates: 6},
		},
		EdgeBlank: true,
	})
	if len(plan.Plates) != 1 {
		t.Fatalf("expected 1 plate, got %d", len(plan.Plates))
	}
	pl := plan.Plates[0]
	if pl.SampleWells != 9 {
		t.Fatalf("expected 9 sample wells, got %d", pl.SampleWells)
	}
	if pl.BlankWells != 0 {
		t.Fatalf("edge_pbs MUST NOT be counted as analytical BlankWells, got %d", pl.BlankWells)
	}
	if pl.EdgePBSWells != 3 {
		t.Fatalf("expected 3 EdgePBSWells (A4,B4,C4), got %d", pl.EdgePBSWells)
	}
	for _, bw := range []string{"A4", "B4", "C4"} {
		if pl.Roles[bw] != "edge_pbs" {
			t.Fatalf("expected role edge_pbs for perimeter well %s, got %q", bw, pl.Roles[bw])
		}
	}

	// Verify SciGraph excludes edge_pbs from SampleWells AND does NOT count it as BlankWells.
	src := `---
title: Edge PBS Separation Test
---
` + "```asterlab" + `
id: gt-1
kind: group_table
schema: 1
rows:
  - {id: ctrl, name: Control, role: control}
  - {id: drug, name: Drug, role: treatment}
  - {id: edge_pbs, name: Edge PBS, role: other}
  - {id: blk, name: Assay Blank, role: blank}
` + "```" + `
` + "```asterlab" + `
id: p-1
kind: plate
schema: 1
format: 12
groups:
  ctrl: [A1, A2, A3]
  drug: [B1, B2, B3]
  blk: [C1, C2]
  edge_pbs: [A4, B4, C4]
roles:
  C1: blank
  C2: blank
  A4: edge_pbs
  B4: edge_pbs
  C4: edge_pbs
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	g := BuildSciGraph(doc)
	if len(g.Containers) != 1 {
		t.Fatalf("expected 1 container, got %d", len(g.Containers))
	}
	sc := g.Containers[0]
	if sc.SampleWells != 6 || sc.BlankWells != 2 || sc.EdgePBSWells != 3 || sc.TotalWells != 11 {
		t.Fatalf("expected sample=6 blank=2 edge_pbs=3 total=11, got sample=%d blank=%d edge_pbs=%d total=%d",
			sc.SampleWells, sc.BlankWells, sc.EdgePBSWells, sc.TotalWells)
	}
	if got, ok := g.ResolvePlateGroupWellsCount("p-1", []string{"edge_pbs"}); !ok || got != 0 {
		t.Fatalf("edge_pbs group must have 0 active sample wells, got %d (ok=%v)", got, ok)
	}
}

func TestRandomizePlateLayout_DeterministicAndPreservesLockedWells(t *testing.T) {
	p := &Plate{
		Kind:   "plate",
		ID:     "p-rand",
		Schema: 1,
		Format: 12,
		Groups: map[string][]string{
			"g1":       {"A1", "A2", "A3"},
			"g2":       {"B1", "B2", "B3"},
			"g3":       {"C1", "C2", "C3"},
			"edge_pbs": {"A4", "B4", "C4"},
		},
		Roles: map[string]string{
			"A1": "vehicle", "A2": "vehicle", "A3": "vehicle",
			"B1": "sample", "B2": "sample", "B3": "sample",
			"C1": "sample", "C2": "sample", "C3": "sample",
			"A4": "edge_pbs", "B4": "edge_pbs", "C4": "edge_pbs",
		},
		Samples: map[string]string{
			"A1": "CTRL-1", "A2": "CTRL-2", "A3": "CTRL-3",
			"B1": "DRUG-1", "B2": "DRUG-2", "B3": "DRUG-3",
			"C1": "HIGH-1", "C2": "HIGH-2", "C3": "HIGH-3",
		},
		Replicates: map[string]int{
			"A1": 1, "A2": 2, "A3": 3,
			"B1": 1, "B2": 2, "B3": 3,
			"C1": 1, "C2": 2, "C3": 3,
		},
		PinnedWells: []string{"A1"},
	}

	// Deterministic same-seed reproduction for CRD
	r1, err := RandomizePlateLayout(p, 42, "crd")
	if err != nil {
		t.Fatal(err)
	}
	r2, err := RandomizePlateLayout(p, 42, "crd")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("same seed must produce identical layout:\nr1=%+v\nr2=%+v", r1, r2)
	}

	// Pinned well A1 and edge_pbs wells A4/B4/C4 must stay untouched in place.
	if r1.Samples["A1"] != "CTRL-1" || r1.Roles["A1"] != "vehicle" || r1.Replicates["A1"] != 1 {
		t.Fatalf("pinned well A1 mutated: sample=%q role=%q rep=%d", r1.Samples["A1"], r1.Roles["A1"], r1.Replicates["A1"])
	}
	if g := r1.WellGroups()["A1"]; g != "g1" {
		t.Fatalf("pinned well A1 moved to group %q", g)
	}
	for _, ew := range []string{"A4", "B4", "C4"} {
		if r1.Roles[ew] != "edge_pbs" || r1.WellGroups()[ew] != "edge_pbs" {
			t.Fatalf("edge_pbs well %s mutated: role=%q group=%q", ew, r1.Roles[ew], r1.WellGroups()[ew])
		}
	}

	// Payload consistency check: every moved sample keeps its original group & replicate mapping.
	origMeta := map[string]struct {
		group string
		role  string
		rep   int
	}{}
	for w, s := range p.Samples {
		origMeta[s] = struct {
			group string
			role  string
			rep   int
		}{p.WellGroups()[w], p.Roles[w], p.Replicates[w]}
	}
	if len(r1.Samples) != len(p.Samples) {
		t.Fatalf("sample count changed: got %d want %d", len(r1.Samples), len(p.Samples))
	}
	for w, s := range r1.Samples {
		om := origMeta[s]
		if r1.WellGroups()[w] != om.group || r1.Roles[w] != om.role || r1.Replicates[w] != om.rep {
			t.Fatalf("well %s sample %s metadata mismatch: got (%s,%s,%d) want (%s,%s,%d)",
				w, s, r1.WellGroups()[w], r1.Roles[w], r1.Replicates[w], om.group, om.role, om.rep)
		}
	}

	// RCBD row balance (without pinned wells so every row has identical capacity = 3)
	pUnpinned := &Plate{
		Kind:       "plate",
		ID:         "p-rcbd",
		Schema:     1,
		Format:     12,
		Groups:     map[string][]string{"g1": {"A1", "A2", "A3"}, "g2": {"B1", "B2", "B3"}, "g3": {"C1", "C2", "C3"}, "edge_pbs": {"A4", "B4", "C4"}},
		Roles:      map[string]string{"A4": "edge_pbs", "B4": "edge_pbs", "C4": "edge_pbs"},
		Samples:    map[string]string{},
		Replicates: map[string]int{},
	}
	rcbd, err := RandomizePlateLayout(pUnpinned, 7, "rcbd_row")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []string{"A", "B", "C"} {
		counts := map[string]int{}
		for _, col := range []string{"1", "2", "3"} {
			counts[rcbd.WellGroups()[row+col]]++
		}
		for _, gid := range []string{"g1", "g2", "g3"} {
			if counts[gid] != 1 {
				t.Fatalf("row %s unbalanced for %s: %+v", row, gid, counts)
			}
		}
	}

	// RCBD col balance
	rcbdCol, err := RandomizePlateLayout(pUnpinned, 7, "rcbd_col")
	if err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"1", "2", "3"} {
		counts := map[string]int{}
		for _, row := range []string{"A", "B", "C"} {
			counts[rcbdCol.WellGroups()[row+col]]++
		}
		for _, gid := range []string{"g1", "g2", "g3"} {
			if counts[gid] != 1 {
				t.Fatalf("col %s unbalanced for %s: %+v", col, gid, counts)
			}
		}
	}

	// Invalid strategy rejected
	if _, err := RandomizePlateLayout(p, 1, "latin_square"); err == nil {
		t.Fatalf("expected error for unsupported strategy")
	}
}
