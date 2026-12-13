package asterdoc

import (
	"reflect"
	"slices"
	"testing"
)

func TestBuildSciEdgesAllFourTiersAndExclusionRedLine(t *testing.T) {
	src := `---
id: exp-biofilm-02
title: Biofilm CV + CLSM 联合测定
repeat_of: exp-biofilm-01
---

## 01 分组与配液 {#t0}

` + "```asterlab" + `
kind: group_table
id: gt-biofilm
schema: 1
rows:
  - {id: g-ctrl, name: 对照组, role: control}
  - {id: g-hama, name: HAMA 处理组, role: treatment}
` + "```" + `

` + "```asterlab" + `
kind: param_table
id: pt-dose
schema: 1
rows:
  - {key: dose_vol, label: 单孔加药体积, value: 100, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-cv
schema: 1
title: 结晶紫 96 孔板
format: 96
groups:
  g-ctrl: [A1, A2]
  g-hama: [B1, B2]
samples:
  B1: S-HAMA-01
` + "```" + `

` + "```asterlab" + `
kind: plate
id: dish-clsm
schema: 1
title: CLSM 玻底皿
format: 6
groups:
  g-ctrl: [A2]
  g-hama: [A1]
samples:
  A1: S-HAMA-01
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc-mix
schema: 1
mode: formula
title: 配液总量
rows:
  - {key: n_wells, label: 有效孔数, value: "@plate.plate-cv.sample_wells", unit: 孔}
  - {key: v_well, label: 单孔体积, value: "@param.dose_vol", unit: uL}
  - {key: V_tot, label: 总配液体积, formula: "n_wells * v_well", unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc-downstream
schema: 1
mode: formula
title: 分装体积
rows:
  - {key: v_half, label: 半量, formula: "@calc.calc-mix.V_tot / 2", unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: timer
id: tm-stain
schema: 1
mode: countdown
title: 染色计时
anchor: t0
duration: {value: 15, unit: min}
` + "```" + `

## 02 图像与附件记录

![[assets/cv_b2.png]]{@plate-cv:B2 role=quant}
![[assets/clsm_a1.png]]{@dish-clsm:A1 role=confocal}
`

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	g := BuildSciGraph(doc)
	edges := BuildSciEdges(doc, g)
	if len(edges) == 0 {
		t.Fatalf("expected non-empty SciEdges")
	}

	// Determinism check: repeated BuildSciEdges calls produce identical results.
	edges2 := BuildSciEdges(doc, nil)
	if !reflect.DeepEqual(edges, edges2) {
		t.Fatalf("BuildSciEdges is not deterministic across calls")
	}

	// Verify all 4 edge tiers are present.
	hasTier := map[SciEdgeKind]bool{}
	for _, e := range edges {
		hasTier[e.Kind] = true
		if e.Kind != EdgeExactObjectRef && e.PropagatesExclusion {
			t.Fatalf("scientific red line violated: non-exact edge %+v has PropagatesExclusion=true", e)
		}
	}
	for _, want := range []SciEdgeKind{
		EdgeExactObjectRef,
		EdgeSampleLineage,
		EdgeSharedCondition,
		EdgeCalcDependency,
	} {
		if !hasTier[want] {
			t.Fatalf("expected edge kind %q to be extracted, got tiers=%+v", want, hasTier)
		}
	}

	// Verify EdgeExactObjectRef bindings.
	cvB2Rel := RelatedObjects(edges, "plate-cv:B2")
	var sawCVImg, sawSharedGroup, sawCrossContainerWell bool
	for _, e := range cvB2Rel {
		if e.Kind == EdgeExactObjectRef && e.FromID == "assets/cv_b2.png" && e.ToID == "plate-cv:B2" && e.PropagatesExclusion {
			sawCVImg = true
		}
		if e.Kind == EdgeSharedCondition && e.ToID == "g-hama" && !e.PropagatesExclusion {
			sawSharedGroup = true
		}
		if e.Kind == EdgeSharedCondition && ((e.FromID == "plate-cv:B2" && e.ToID == "dish-clsm:A1") || (e.FromID == "dish-clsm:A1" && e.ToID == "plate-cv:B2")) && e.GroupID == "g-hama" && !e.PropagatesExclusion {
			sawCrossContainerWell = true
		}
	}
	if !sawCVImg || !sawSharedGroup || !sawCrossContainerWell {
		t.Fatalf("missing expected RelatedObjects for plate-cv:B2: sawCVImg=%v sawSharedGroup=%v sawCrossContainerWell=%v, edges=%+v",
			sawCVImg, sawSharedGroup, sawCrossContainerWell, cvB2Rel)
	}

	// Verify EdgeSampleLineage (repeat_of + shared SampleID S-HAMA-01 across plate-cv:B1 and dish-clsm:A1).
	b1Rel := RelatedObjects(edges, "plate-cv:B1")
	var sawSampleNode, sawCrossPlateLineage bool
	for _, e := range b1Rel {
		if e.Kind == EdgeSampleLineage && e.ToID == "S-HAMA-01" && !e.PropagatesExclusion {
			sawSampleNode = true
		}
		if e.Kind == EdgeSampleLineage && ((e.FromID == "plate-cv:B1" && e.ToID == "dish-clsm:A1") || (e.FromID == "dish-clsm:A1" && e.ToID == "plate-cv:B1")) && !e.PropagatesExclusion {
			sawCrossPlateLineage = true
		}
	}
	if !sawSampleNode || !sawCrossPlateLineage {
		t.Fatalf("missing expected SampleLineage edges for plate-cv:B1: sawSampleNode=%v sawCrossPlateLineage=%v",
			sawSampleNode, sawCrossPlateLineage)
	}

	// Verify EdgeCalcDependency (param_table -> calc-mix -> calc-downstream, plate-cv -> calc-mix, t0 -> tm-stain).
	calcRel := RelatedObjects(edges, "calc-mix")
	var sawParamDep, sawPlateDep, sawDownstreamDep bool
	for _, e := range calcRel {
		if e.Kind == EdgeCalcDependency && e.FromID == "pt-dose" && e.ToID == "calc-mix" {
			sawParamDep = true
		}
		if e.Kind == EdgeCalcDependency && e.FromID == "plate-cv" && e.ToID == "calc-mix" {
			sawPlateDep = true
		}
		if e.Kind == EdgeCalcDependency && e.FromID == "calc-mix" && e.ToID == "calc-downstream" {
			sawDownstreamDep = true
		}
	}
	if !sawParamDep || !sawPlateDep || !sawDownstreamDep {
		t.Fatalf("missing CalcDependency edges for calc-mix: param=%v plate=%v downstream=%v",
			sawParamDep, sawPlateDep, sawDownstreamDep)
	}

	// CRITICAL SCIENTIFIC RED LINE TEST ("同源不等于同组"):
	// Excluding plate-cv:B2 must include assets/cv_b2.png (ExactObjectRef),
	// and must NEVER leak into dish-clsm:A1, assets/clsm_a1.png, dish-clsm, or g-hama.
	scope := ExclusionScope(edges, "plate-cv:B2")
	wantScope := []string{"assets/cv_b2.png", "plate-cv:B2"}
	if !reflect.DeepEqual(scope, wantScope) {
		t.Fatalf("ExclusionScope(plate-cv:B2) = %v, want %v", scope, wantScope)
	}
	for _, forbidden := range []string{"dish-clsm:A1", "assets/clsm_a1.png", "dish-clsm", "g-hama", "plate-cv:B1"} {
		if slices.Contains(scope, forbidden) {
			t.Fatalf("ExclusionScope leaked across non-exact edge to %q: scope=%v", forbidden, scope)
		}
	}

	// Also verify reverse direction: excluding assets/clsm_a1.png propagates to dish-clsm:A1,
	// but NEVER to plate-cv:B1 (shared SampleID) or plate-cv:B2 (shared group_id).
	clsmScope := ExclusionScope(edges, "assets/clsm_a1.png")
	wantCLSM := []string{"assets/clsm_a1.png", "dish-clsm:A1"}
	if !reflect.DeepEqual(clsmScope, wantCLSM) {
		t.Fatalf("ExclusionScope(assets/clsm_a1.png) = %v, want %v", clsmScope, wantCLSM)
	}
}

func TestExclusionScopeRejectsForgedSharedConditionPropagation(t *testing.T) {
	edges := []SciEdge{
		{
			Kind:                EdgeExactObjectRef,
			FromID:              "img-cv-b2.png",
			ToID:                "plate-cv:B2",
			ContainerID:         "plate-cv",
			WellID:              "B2",
			PropagatesExclusion: true,
		},
		{
			Kind:                EdgeSharedCondition,
			FromID:              "plate-cv:B2",
			ToID:                "dish-clsm:A1",
			ContainerID:         "dish-clsm",
			WellID:              "A1",
			GroupID:             "g-hama",
			PropagatesExclusion: true, // even if misconfigured, ExclusionScope must block it
		},
		{
			Kind:                EdgeSampleLineage,
			FromID:              "plate-cv:B2",
			ToID:                "plate-cv-rep:B2",
			PropagatesExclusion: true, // even if misconfigured, ExclusionScope must block it
		},
	}

	scope := ExclusionScope(edges, "plate-cv:B2")
	want := []string{"img-cv-b2.png", "plate-cv:B2"}
	if !reflect.DeepEqual(scope, want) {
		t.Fatalf("expected ExclusionScope to strictly follow EdgeExactObjectRef only, got %v", scope)
	}
}

func TestSciEdgesNilAndEmptyInputs(t *testing.T) {
	if got := BuildSciEdges(nil, nil); got != nil {
		t.Fatalf("expected nil for BuildSciEdges(nil, nil), got %v", got)
	}
	if got := RelatedObjects(nil, "plate:A1"); got != nil {
		t.Fatalf("expected nil for RelatedObjects(nil, ...), got %v", got)
	}
	if got := RelatedObjects([]SciEdge{{FromID: "a", ToID: "b"}}, ""); got != nil {
		t.Fatalf("expected nil for empty objectID, got %v", got)
	}
	if got := ExclusionScope(nil, ""); got != nil {
		t.Fatalf("expected nil for empty ExclusionScope, got %v", got)
	}
}
