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
