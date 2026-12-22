package asterdoc

import (
	"strings"
	"testing"
)

func TestSciGraphCompilesBlankExcludedSampleWellsAndZones(t *testing.T) {
	src := `---
asterml: "2.1"
title: HUVEC 测试
---

## 1.1 实验设计
- **研究体系**：DMEM + 10% FBS + 10 ng/mL VEGF（稀释比 1/1000）
- **单一自变量**：GelMA 浓度（3%、5%、7% w/v），固定溶剂 0.25% (w/v) LAP
- **容器与复孔**：1 块 12 孔板（3×4），9 孔实验组（每组 3 技术复孔），第 4 列加无菌 PBS 防边缘蒸发

` + "```asterlab" + `
id: gt-huvec
kind: group_table
schema: 1
title: 实验分组
rows:
  - id: g1
    name: 3% GelMA
    role: treatment
    technical_repeats: 3
  - id: g2
    name: 5% GelMA
    role: treatment
    technical_repeats: 3
  - id: g3
    name: 7% GelMA
    role: treatment
    technical_repeats: 3
  - id: g_pbs
    name: PBS 边缘空白
    role: control
    technical_repeats: 3
` + "```" + `

` + "```asterlab" + `
id: plate-huvec
kind: plate
schema: 1
title: 12 孔板
format: 12
groups:
  g1: [A1, A2, A3]
  g2: [B1, B2, B3]
  g3: [C1, C2, C3]
  g_pbs: [A4, B4, C4]
roles:
  A4: blank
  B4: blank
  C4: blank
` + "```" + `

` + "```asterlab" + `
id: calc-vegf
kind: calculator
schema: 1
title: VEGF 稀释配制
mode: formula
rows:
  - key: C_1
    label: VEGF 母液浓度
    kind: input
    value: 100
    unit: ug/mL
  - key: C_2
    label: 目标工作浓度
    kind: input
    value: 0.05
    unit: ug/mL
  - key: V_2
    label: 配制终体积
    kind: input
    value: 5000
    unit: uL
  - key: V_1
    label: 取母液
    kind: formula
    formula: '\frac{C_{2} \times V_{2}}{C_{1}}'
    unit: uL
` + "```" + `

## 1.2 实验步骤

#@ 热循环溶解 {#t0}
- 开始 3 轮冷热交替水浴与冰浴循环
- 将 VEGF 母液稀释至 50 ng/mL 工作液

## 2. 实验讨论
- 上次 37°C 孵育 30 min 后凝胶回缩
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	g := BuildSciGraph(doc)
	if len(g.Containers) != 1 {
		t.Fatalf("expected 1 container, got %d", len(g.Containers))
	}
	pl := g.Containers[0]
	if pl.TotalWells != 12 || pl.SampleWells != 9 || pl.BlankWells != 3 {
		t.Fatalf("expected 12 total / 9 sample / 3 blank wells, got %+v", pl)
	}

	// Verify structural zone gating
	ctxMeta := g.ContextAt(strings.Index(src, "研究体系"))
	if ctxMeta.Zone != ZoneMetadata || ctxMeta.AllowedForNL() {
		t.Fatalf("expected ZoneMetadata blocked for 研究体系, got %+v", ctxMeta)
	}
	ctxVar := g.ContextAt(strings.Index(src, "单一自变量"))
	if ctxVar.Zone != ZoneMetadata || ctxVar.AllowedForNL() {
		t.Fatalf("expected ZoneMetadata blocked for 单一自变量, got %+v", ctxVar)
	}
	ctxPlateBullet := g.ContextAt(strings.Index(src, "容器与复孔"))
	if ctxPlateBullet.Zone != ZoneDesignPlan || !ctxPlateBullet.AllowsKind("plate_group") || ctxPlateBullet.AllowsKind("timer") {
		t.Fatalf("expected ZoneDesignPlan allowing plate_group only (not timer), got %+v", ctxPlateBullet)
	}
	ctxStepHead := g.ContextAt(strings.Index(src, "#@ 热循环溶解"))
	if ctxStepHead.Zone != ZoneHeading || ctxStepHead.AllowedForNL() {
		t.Fatalf("expected ZoneHeading blocked for step title, got %+v", ctxStepHead)
	}
	ctxStepBody := g.ContextAt(strings.Index(src, "将 VEGF 母液稀释至 50 ng/mL"))
	if ctxStepBody.Zone != ZoneStepBody || !ctxStepBody.AllowedForNL() {
		t.Fatalf("expected ZoneStepBody allowed, got %+v", ctxStepBody)
	}
	if ctxStepBody.StepTitle != "热循环溶解" {
		t.Fatalf("expected StepTitle=热循环溶解, got %q", ctxStepBody.StepTitle)
	}
	if !strings.Contains(ctxStepBody.PrevLine, "冷热交替") {
		t.Fatalf("expected PrevLine to capture preceding step sentence, got %q", ctxStepBody.PrevLine)
	}
	if ctxStepBody.ActivePlate == nil || ctxStepBody.ActivePlate.SampleWells != 9 {
		t.Fatalf("expected upstream ActivePlate with 9 SampleWells, got %+v", ctxStepBody.ActivePlate)
	}
	reag := ctxStepBody.LookupReagent("VEGF")
	if reag == nil || reag.StockVal != 100 || reag.StockUnit != "ug/mL" {
		t.Fatalf("expected upstream VEGF stock 100 ug/mL inherited from calc-vegf, got %+v", reag)
	}
	ctxReview := g.ContextAt(strings.Index(src, "上次 37°C 孵育"))
	if ctxReview.Zone != ZoneReview || ctxReview.AllowedForNL() {
		t.Fatalf("expected ZoneReview blocked in 讨论 section, got %+v", ctxReview)
	}
	summary := g.CompactSummary(strings.Index(src, "将 VEGF 母液稀释至 50 ng/mL"))
	if !strings.Contains(summary, "实验9孔") || !strings.Contains(summary, "VEGF(母液100ug/mL)") {
		t.Fatalf("unexpected compact summary: %s", summary)
	}

	// Verify reactive @plate.sample_wells evaluates to 9 (excluding 3 PBS blank wells),
	// while backward-compatible @plate.wells evaluates to 12.
	mmData := DefaultCalculatorPreset(doc, "s1", "mastermix")
	res := EvalCalculatorWithActuals(doc, mmData, nil)
	if res.Err != nil {
		t.Fatalf("mastermix preset eval failed: %v", res.Err)
	}
	// 9 sample wells * 200 uL * 1.15 = 2070 uL
	if len(res.Rows) == 0 || res.Rows[len(res.Rows)-1].Amount < 2069 || res.Rows[len(res.Rows)-1].Amount > 2071 {
		t.Fatalf("expected @plate.sample_wells=9 -> 2070 uL, got %+v", res.Rows)
	}

	// Verify all 9 curated universal calculator presets evaluate cleanly with zero errors
	for _, pr := range CalculatorFormulaPresets() {
		blk := DefaultCalculatorPreset(doc, "s1", pr.ID)
		r := EvalCalculatorWithActuals(doc, blk, nil)
		if r.Err != nil {
			t.Fatalf("calculator preset %q eval error: %v", pr.ID, r.Err)
		}
		if err := specValidator("calculator")(blk); err != nil {
			t.Fatalf("calculator preset %q failed spec validation: %v", pr.ID, err)
		}
	}

}

func TestBackendHardeningPrinciple2(t *testing.T) {
	t.Run("multi_plate_no_silent_fallback_to_plate_zero", func(t *testing.T) {
		src := `---
asterml: "2.1"
title: Multi-Plate Strict Addressing
---

` + "```asterlab" + `
id: gt-mp
kind: group_table
schema: 1
rows:
  - {id: g1, name: G1, role: treatment}
` + "```" + `

` + "```asterlab" + `
id: plate-1
kind: plate
schema: 1
format: 12
groups:
  g1: [A1, A2]
` + "```" + `

` + "```asterlab" + `
id: plate-2
kind: plate
schema: 1
format: 12
groups:
  g1: [B1, B2]
` + "```" + `

` + "```asterlab" + `
id: calc-unqual
kind: calculator
schema: 1
mode: formula
rows:
  - {key: n, label: Unqualified, value: "@plate.sample_wells", unit: 孔}
` + "```" + `
`
		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		g := BuildSciGraph(doc)
		if g.SinglePlate() != nil {
			t.Fatalf("expected SinglePlate() == nil for 2-plate doc, got %+v", g.SinglePlate())
		}
		if g.ContainerByID("") != nil {
			t.Fatalf("expected ContainerByID(\"\") == nil for 2-plate doc, got %+v", g.ContainerByID(""))
		}
		if c := g.ContainerByID("plate-2"); c == nil || c.ID != "plate-2" {
			t.Fatalf("expected ContainerByID(\"plate-2\") to return plate-2, got %+v", c)
		}
		if _, ok := g.UnitForWell("", "A1"); ok {
			t.Fatalf("expected UnitForWell(\"\", \"A1\") == false for 2-plate doc")
		}
		if _, ok := g.UnitForWell("plate-2", "A1"); ok {
			t.Fatalf("expected UnitForWell(\"plate-2\", \"A1\") == false (must not fall back to plate-1)")
		}
		if u, ok := g.UnitForWell("plate-2", "B1"); !ok || u.PlateID != "plate-2" {
			t.Fatalf("expected UnitForWell(\"plate-2\", \"B1\") == plate-2:B1, got (%+v, %v)", u, ok)
		}
		vars := map[string]float64{}
		units := map[string]string{}
		populatePlateVarsFromSciGraph(g, vars, units)
		for _, forbidden := range []string{"plate_sample_wells", "plate_blank_wells", "plate_wells", "n_wells", "group_g1_wells"} {
			if _, exists := vars[forbidden]; exists {
				t.Fatalf("multi-plate doc must NOT populate unqualified var %q, got vars=%+v", forbidden, vars)
			}
		}
		if vars["plate_plate_1_sample_wells"] != 2 || vars["plate_plate_2_sample_wells"] != 2 {
			t.Fatalf("expected qualified plate vars = 2, got %+v", vars)
		}
		edges := BuildSciEdges(doc, g)
		for _, e := range edges {
			if e.Kind == EdgeCalcDependency && e.ToID == "calc-unqual" && e.Label == "@plate.sample_wells" {
				t.Fatalf("multi-plate doc must NOT bind unqualified @plate.sample_wells edge to plate #0: %+v", e)
			}
		}
	})

	t.Run("group_mastermix_missing_plate_ref_errors", func(t *testing.T) {
		doc, err := Parse("```asterlab\nid: gt-a\nkind: group_table\nschema: 1\nrows:\n  - {id: g1, name: G1, role: treatment}\n```\n```asterlab\nid: plate-a\nkind: plate\nschema: 1\nformat: 12\ngroups:\n  g1: [A1, A2]\n```\n")
		if err != nil {
			t.Fatal(err)
		}
		res := EvalCalculatorWithActuals(doc, map[string]any{
			"mode":            "group_mastermix",
			"plate_ref":       "plate-missing",
			"volume_per_unit": map[string]any{"value": 100.0, "unit": "uL"},
		}, nil)
		if res.Err == nil || !strings.Contains(res.Err.Error(), "plate-missing") {
			t.Fatalf("expected error mentioning missing plate_ref, got %+v", res)
		}
	})

	t.Run("pbs_vehicle_not_misclassified_as_blank", func(t *testing.T) {
		plan := ComputePlateLayout(PlateLayoutSpec{
			Format: 12,
			Groups: []PlateLayoutGroupSpec{
				{ID: "pbs-vehicle", Name: "PBS Vehicle", Role: "control", Replicates: 3},
				{ID: "blank-vector-ctrl", Name: "Blank Vector Ctrl", Role: "control", Replicates: 3},
				{ID: "drug", Name: "Drug", Role: "treatment", Replicates: 3},
			},
		})
		if plan.TotalSamples != 9 || len(plan.Plates) != 1 || plan.Plates[0].BlankWells != 0 {
			t.Fatalf("pbs-vehicle / blank-vector-ctrl must NOT be misclassified as blank: %+v", plan)
		}
		if len(plan.Plates[0].Groups["pbs-vehicle"]) != 3 || len(plan.Plates[0].Groups["blank-vector-ctrl"]) != 3 {
			t.Fatalf("expected 3 sample wells each, got %+v", plan.Plates[0].Groups)
		}
	})

	t.Run("plate_has_recorded_data_multi_plate_unlinked_dt", func(t *testing.T) {
		src := `---
title: Two Plates Unlinked DT
---
` + "```asterlab" + `
id: gt-u
kind: group_table
schema: 1
rows:
  - {id: g1, name: G1, role: treatment}
` + "```" + `
` + "```asterlab" + `
id: p1
kind: plate
schema: 1
format: 12
groups: {g1: [A1]}
` + "```" + `
` + "```asterlab" + `
id: p2
kind: plate
schema: 1
format: 12
groups: {g1: [B1]}
` + "```" + `
` + "```asterlab" + `
id: dt-unlinked
kind: data_table
schema: 1
title: Unlinked
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: value, label: Value, value_kind: number}
rows:
  - {well: A1, value: 1.0}
` + "```" + `
`
		doc, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		p1, _ := doc.PlateByID("p1")
		if has, reason := PlateHasRecordedData(doc, p1); has {
			t.Fatalf("unlinked data_table in 2-plate doc must NOT falsely lock p1, got %q", reason)
		}
	})

	t.Run("set_inline_relation_ambiguous_basename_rejected", func(t *testing.T) {
		src := "![[dir1/img.png]]\n![[dir2/img.png]]\n"
		if _, err := SetInlineRelationByAsset(src, "img.png", InlineRelation{Timepoint: "1h"}); err == nil {
			t.Fatalf("expected error on ambiguous basename matching 2 assets")
		}
		next, err := SetInlineRelationByAsset(src, "dir2/img.png", InlineRelation{Timepoint: "1h"})
		if err != nil {
			t.Fatalf("exact normalized path should succeed: %v", err)
		}
		if !strings.Contains(next, "![[dir2/img.png]]{1h}") || strings.Contains(next, "![[dir1/img.png]]{1h}") {
			t.Fatalf("unexpected mutation: %s", next)
		}
	})

	t.Run("prose_well_count_requires_per_group_qualifier", func(t *testing.T) {
		src := `---
title: Pilot Prose Test
---
` + "```asterlab" + `
id: gt-1
kind: group_table
schema: 1
rows:
  - {id: g1, name: G1, role: control, independent_n: 3, technical_repeats: 1}
` + "```" + `
` + "```asterlab" + `
id: p1
kind: plate
schema: 1
format: 12
groups:
  g1: [A1, A2, A3]
` + "```" + `
本步骤先取 2 孔做预实验，共 6 孔准备缓冲液。
`
		doc, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range DiagnoseDocument(doc, nil) {
			if d.Code == "SCI-01" && d.Severity == SeverityNeedsConfirmation {
				t.Fatalf("free prose without 每组/单组 must NOT trigger false SCI-01 conflict: %+v", d)
			}
		}
	})
}
