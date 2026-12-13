package asterdoc

import (
	"os"
	"strings"
	"testing"
)

func TestInspectExperimentCompletenessAndDate(t *testing.T) {
	blank := "```asterlab\nkind: experiment\nid: exp-1\nschema: 1\ntitle: 新实验\nscheduled_date: 2026-11-20\n```\n"
	meta := InspectExperiment(blank, nil)
	if meta.Complete || meta.IncompleteReason != "待填写实验标题" {
		t.Fatalf("blank title check failed: %+v", meta)
	}
	if meta.ScheduledDate != "2026-11-20" {
		t.Fatalf("scheduled_date = %q, want 2026-11-20", meta.ScheduledDate)
	}

	noSteps := "```asterlab\nkind: experiment\nid: exp-1\nschema: 1\ntitle: CCK-8 测试\n```\n"
	meta = InspectExperiment(noSteps, nil)
	if meta.Complete || meta.IncompleteReason != "待添加实验步骤" {
		t.Fatalf("no steps check failed: %+v", meta)
	}

	emptyStep := "```asterlab\nkind: experiment\nid: exp-1\nschema: 1\ntitle: CCK-8 测试\n```\n```asterlab\nkind: step\nid: step-1\nschema: 1\ntitle: 01 细胞接种\nblocks: []\n```\n"
	meta = InspectExperiment(emptyStep, nil)
	if meta.Complete || meta.FirstGapStepID != "step-1" || !strings.Contains(meta.IncompleteReason, "待补充实验模块") {
		t.Fatalf("empty step check failed: %+v", meta)
	}

	emptyPlate := emptyStep[:strings.Index(emptyStep, "blocks:")] + "blocks:\n  - kind: plate\n    id: pl-1\n    schema: 1\n    format: 96\n    groups: {}\n```\n"
	meta = InspectExperiment(emptyPlate, nil)
	if meta.Complete || meta.IncompleteReason != "孔板尚未分配样本孔位" {
		t.Fatalf("empty plate check failed: %+v", meta)
	}

	raw, err := os.ReadFile("testdata/inhibition-zone.asterml")
	if err != nil {
		t.Fatal(err)
	}
	stamped := StampScheduledDate(string(raw), "2026-11-21T08:00:00Z")
	meta = InspectExperiment(stamped, nil)
	if !meta.Complete {
		t.Fatalf("flagship inhibition-zone should be complete, got %+v", meta)
	}
	if meta.ScheduledDate != "2026-11-21" {
		t.Fatalf("stamped scheduled_date = %q, want 2026-11-21", meta.ScheduledDate)
	}
}

func TestUnknownKeyAndCrossModuleWarningsParity(t *testing.T) {
	badYAML := "```asterlab\nkind: assay\nid: a1\nschema: 1\ntitle: 测试检测\nbogus_field: 1\n```\n"
	if _, err := Parse(badYAML); err == nil || !strings.Contains(err.Error(), "unknown field \"bogus_field\"") {
		t.Fatalf("expected unknown field error, got %v", err)
	}

	mismatchYAML := `
` + "```asterlab" + `
kind: experiment
id: exp-m
schema: 1
title: 数量校验测试
` + "```" + `
` + "```asterlab" + `
kind: group_table
id: gt-m
schema: 1
rows:
  - {id: g1, name: 对照组, role: blank, independent_n: 99}
` + "```" + `
` + "```asterlab" + `
kind: plate
id: p1
schema: 1
format: 96
groups:
  g1: [B2, B3, B4]
` + "```" + `
` + "```asterlab" + `
kind: calculator
id: c1
schema: 1
mode: group_mastermix
plate_ref: p1
sample_count: 999
volume_per_unit: {value: 100, unit: uL}
` + "```" + `
`
	doc, err := Parse(mismatchYAML)
	if err != nil {
		t.Fatalf("parse mismatchYAML: %v", err)
	}
	warns := CrossModuleWarnings(doc)
	if len(warns) != 2 {
		t.Fatalf("expected 2 cross-module warnings, got %d: %v", len(warns), warns)
	}
}

func TestDiagnoseDocumentContradictionsAndCleanCases(t *testing.T) {
	biofilmRaw := `---
id: exp-biofilm-raw
title: Biofilm assay (Contradictions)
stage: planned
---
` + "```asterlab" + `
kind: group_table
id: grp-1
schema: 1
rows:
  - {id: hama, name: HAMA, role: control, independent_n: 3, technical_repeats: 3}
  - {id: van, name: Van, role: treatment, independent_n: 3, technical_repeats: 3}
  - {id: lys, name: Lys, role: treatment, independent_n: 3, technical_repeats: 3}
  - {id: vl, name: Van + Lys, role: synergy, condition: 联合处理组, independent_n: 3, technical_repeats: 3}
` + "```" + `
#@ 样本制备 {#prep}
- 96孔板按每组 6 孔准备浸提液，同时分配至 CLSM 共聚焦玻底皿 3 皿。
` + "```asterlab" + `
kind: plate
id: plate-cv
schema: 1
format: 96
groups:
  hama: [B2, B3, B4, B5]
  van: [C2, C3, C4, C5]
  lys: [D2, D3, D4, D5]
  vl: [E2, E3, E4, E5]
` + "```" + `
` + "```asterlab" + `
kind: calculator
id: calc-dil
schema: 1
title: 各组工作液配方
mode: formula
rows:
  - {key: vol_van, label: Van 20 µg/mL 母液, value: 21.6, unit: µL}
` + "```" + `
` + "```asterlab" + `
kind: data_table
id: dt-cv
schema: 1
title: CV OD590
columns:
  - {key: group, label: 分组, value_kind: text}
  - {key: value, label: OD590, value_kind: number}
rows:
  - {group: hama, value: 0.858}
` + "```" + `
`
	docRaw, err := Parse(biofilmRaw)
	if err != nil {
		t.Fatalf("Parse biofilmRaw: %v", err)
	}
	diags := DiagnoseDocument(docRaw, nil)
	hasCodeSev := func(code string, sev DiagnosticSeverity) bool {
		for _, d := range diags {
			if d.Code == code && d.Severity == sev {
				return true
			}
		}
		return false
	}
	if !hasCodeSev("SCI-01", SeverityAdvisory) {
		t.Fatalf("expected SCI-01 Advisory for non-standard role: synergy (must not block), got %+v", diags)
	}
	for _, d := range diags {
		if d.Severity == SeverityBlocking {
			t.Fatalf("heuristic/role/prose check must NEVER emit Blocking, got %+v", d)
		}
	}
	if !hasCodeSev("SCI-01", SeverityNeedsConfirmation) {
		t.Fatalf("expected SCI-01 NeedsConfirmation for 3/4/6 tension, got %+v", diags)
	}
	if hasCodeSev("SCI-02", SeverityNeedsConfirmation) {
		t.Fatalf("prose mention of CLSM/玻底皿 must NOT emit SCI-02, got %+v", diags)
	}
	if !hasCodeSev("SCI-03", SeverityNeedsConfirmation) {
		t.Fatalf("expected SCI-03 NeedsConfirmation for missing stock concentration, got %+v", diags)
	}
	if !hasCodeSev("SCI-04", SeverityAdvisory) {
		t.Fatalf("expected SCI-04 Advisory for planned+data provenance, got %+v", diags)
	}

	// Only 100%-certain physical impossibility (target > stock) emits SeverityBlocking.
	badStock := `---
id: exp-bad-stock
title: Bad Stock
---
` + "```asterlab" + `
kind: calculator
id: calc-bad
schema: 1
mode: group_mastermix
volume_per_unit: {value: 100, unit: uL}
components: [{name: Van}]
stock: {value: 10, unit: mg/mL}
target: {value: 25, unit: mg/mL}
` + "```" + `
`
	docBadStock, err := Parse(badStock)
	if err != nil {
		t.Fatalf("Parse badStock: %v", err)
	}
	diagsBad := DiagnoseDocument(docBadStock, nil)
	foundBlk := false
	for _, d := range diagsBad {
		if d.Code == "SCI-03" && d.Severity == SeverityBlocking {
			foundBlk = true
			break
		}
	}
	if !foundBlk {
		t.Fatalf("expected SCI-03 Blocking for target > stock, got %+v", diagsBad)
	}

	wbRaw := `---
id: exp-wb-raw
title: Western Blot Raw
stage: planned
---
` + "```asterlab" + `
kind: group
id: g-wb
schema: 1
name: WB Lanes
` + "```" + `
` + "```asterlab" + `
kind: sample
id: smp-ctrl
schema: 1
sample_id: Lane 1 · Ctrl
group_ref: g-wb
amount: {value: 10, unit: uL}
` + "```" + `
` + "```asterlab" + `
kind: sample
id: smp-lps
schema: 1
sample_id: Lane 2 · LPS
group_ref: g-wb
amount: {value: 10, unit: uL}
` + "```" + `
![[wb_ctrl.png]]{sample="Lane 1 · Ctrl" aspect=wide band=1}
![[wb_lps.png]]{sample="Lane 2 · LPS" aspect=wide band=4}
` + "```asterlab" + `
kind: data_table
id: dt-wb
schema: 1
title: p-AKT / GAPDH
columns:
  - {key: sample, label: 泳道, value_kind: text}
  - {key: value, label: 比值, value_kind: number}
rows:
  - {sample: Lane 1 · Ctrl, value: 0.24}
  - {sample: Lane 2 · LPS, value: 0.94}
` + "```" + `
结论：LPS 刺激后 p-AKT 蛋白磷酸化水平较对照组显著上调。
`
	docWB, err := Parse(wbRaw)
	if err != nil {
		t.Fatalf("Parse wbRaw: %v", err)
	}
	diags = DiagnoseDocument(docWB, nil)
	if !hasCodeSev("SCI-01", SeverityAdvisory) {
		t.Fatalf("expected SCI-01 Advisory for collapsed g-wb group, got %+v", diags)
	}
	if !hasCodeSev("SCI-05", SeverityAdvisory) {
		t.Fatalf("expected SCI-05 Advisory for significance claim on single values, got %+v", diags)
	}
	if !hasCodeSev("SCI-06", SeverityAdvisory) {
		t.Fatalf("expected SCI-06 Advisory for unlinked band images, got %+v", diags)
	}
	if hasCodeSev("SCI-05", SeverityBlocking) || hasCodeSev("SCI-01", SeverityBlocking) || hasCodeSev("SCI-06", SeverityBlocking) {
		t.Fatalf("WB heuristic hints must NEVER be Blocking, got %+v", diags)
	}
}

func TestFreeformBlankNotebookZeroNags(t *testing.T) {
	freeform := `---
title: Biofilm 自由笔记
stage: planned
---

## 实验记录

今天准备采用 HAMA、Van、Lys 与联合处理组开展生物膜实验，后续使用 CLSM 玻底皿与结晶紫定量观察，最终比较是否具有明显清除效果。
`
	doc, err := Parse(freeform)
	if err != nil {
		t.Fatalf("Parse freeform: %v", err)
	}
	diags := DiagnoseDocument(doc, nil)
	if len(diags) != 0 {
		t.Fatalf("expected 0 diagnostics on freeform Markdown note, got %+v", diags)
	}
}
