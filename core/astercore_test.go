package core

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
)

func TestAssessDocumentGradedDiagnostics(t *testing.T) {
	badSrc := `---
title: ""
status: "draft"
---

` + "```" + `asterlab
id: step-1
kind: step
schema: 1
title: 稀释与分组
blocks:
  - id: blk-grp
    kind: group_table
    schema: 1
    rows:
      - id: grp-treated
        name: Treated
        role: treatment
        independent_n: 0
  - id: blk-calc
    kind: calculator
    schema: 1
    mode: dilution
    stock:
      value: 10
      unit: mM
    target:
      value: 25
      unit: mM
    final_volume:
      value: 5
      unit: mL
    rows:
      - key: c1
        value: 10
      - key: c2
        value: 25
` + "```" + `
`
	doc, err := asterdoc.Parse(badSrc)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rep := AssessDocument(doc, nil)
	if rep.Ready {
		t.Fatalf("expected Ready=false when blocking issues exist")
	}
	if rep.Blocking == 0 || rep.Confirm == 0 {
		t.Fatalf("expected blocking + needs_confirmation diagnostics, got %+v", rep)
	}
	hasCode := func(code string) bool {
		for _, d := range rep.Diagnostics {
			if d.Code == code {
				return true
			}
		}
		return false
	}
	for _, want := range []string{"TARGET_EXCEEDS_STOCK", "ARRIVE_MISSING_N", "UNSCHEDULED_DATE"} {
		if !hasCode(want) {
			t.Fatalf("expected diagnostic %s, got %+v", want, rep.Diagnostics)
		}
	}
	if hasCode("NO_CONTROL_GROUP") {
		t.Fatalf("single-treatment-group doc should NOT emit NO_CONTROL_GROUP, got %+v", rep.Diagnostics)
	}
	if hasCode("NO_GROUPS") {
		t.Fatalf("must NOT emit NO_GROUPS, got %+v", rep.Diagnostics)
	}
}

func TestAnalyzeDocumentCCK8AndQPCR(t *testing.T) {
	cck8Src := `---
title: "CCK-8 细胞活力"
date: "2026-11-20"
---

` + "```" + `asterlab
id: step-1
kind: step
schema: 1
title: 分组与读板
blocks:
  - id: blk-grp
    kind: group_table
    schema: 1
    rows:
      - id: grp-ctrl
        name: Control
        role: control
        independent_n: 3
      - id: grp-treated
        name: Treated
        role: treatment
        independent_n: 3
  - id: blk-dt
    kind: data_table
    schema: 1
    title: "OD450"
    columns:
      - key: well
        label: 孔位
        value_kind: text
      - key: group
        label: 分组
        value_kind: text
      - key: value
        label: OD450
        value_kind: number
    rows:
      - well: A1
        group: Control
        value: 1.00
      - well: A2
        group: Control
        value: 1.00
      - well: B1
        group: Treated
        value: 0.50
      - well: B2
        group: Treated
        value: 0.50
` + "```" + `
`
	doc, err := asterdoc.Parse(cck8Src)
	if err != nil {
		t.Fatalf("Parse CCK8: %v", err)
	}
	sums := AnalyzeDocument(doc, "cck8-doc")
	if len(sums) != 1 || sums[0].Kind != "cck8" || sums[0].CCK8 == nil {
		t.Fatalf("expected 1 cck8 summary, got %+v", sums)
	}

	qpcrSrc := `---
title: "RT-qPCR 相对定量"
date: "2026-11-20"
---

` + "```" + `asterlab
id: step-1
kind: step
schema: 1
title: Ct 读数
blocks:
  - id: blk-grp
    kind: group_table
    schema: 1
    rows:
      - id: grp-ctrl
        name: Ctrl
        role: control
        independent_n: 3
      - id: grp-drug
        name: Drug
        role: treatment
        independent_n: 3
  - id: blk-dt
    kind: data_table
    schema: 1
    title: "qPCR Cq"
    columns:
      - key: sample
        label: 样本
        value_kind: text
      - key: group
        label: 分组
        value_kind: text
      - key: gene
        label: 基因
        value_kind: text
      - key: value
        label: Cq
        value_kind: number
    rows:
      - sample: Ctrl
        group: Ctrl
        gene: GAPDH
        value: 18.0
      - sample: Ctrl
        group: Ctrl
        gene: TP53
        value: 22.0
      - sample: Drug
        group: Drug
        gene: GAPDH
        value: 18.0
      - sample: Drug
        group: Drug
        gene: TP53
        value: 20.0
` + "```" + `
`
	qDoc, err := asterdoc.Parse(qpcrSrc)
	if err != nil {
		t.Fatalf("Parse qPCR: %v", err)
	}
	qSums := AnalyzeDocument(qDoc, "qpcr-doc")
	if len(qSums) != 1 || qSums[0].Kind != "qpcr" || qSums[0].QPCR == nil {
		t.Fatalf("expected 1 qpcr summary, got %+v", qSums)
	}
}

func TestV020AnalyzeDocumentSciUnitMultiPlateBlankAndExcluded(t *testing.T) {
	src := `---
title: "SciUnit 统计闭环测试（多板 + Blank 本底 + 异常孔剔除 + 生/技重复区分）"
date: "2026-11-22"
---

` + "```asterlab" + `
id: gt-main
kind: group_table
schema: 1
rows:
  - id: g_ctrl
    name: Control
    role: control
    independent_n: 2
  - id: g_drug
    name: Drug
    role: treatment
    independent_n: 2
  - id: g_blank
    name: Blank
    role: control
    independent_n: 1
` + "```" + `

` + "```asterlab" + `
id: plate-1
kind: plate
schema: 1
format: 12
groups:
  g_ctrl: [A1, A2]
  g_drug: [B1, B2, B3]
  g_blank: [C1, C2]
roles:
  C1: blank
  C2: blank
excluded_wells: [B2]
samples:
  A1: Mouse-1
  A2: Mouse-2
  B1: Mouse-3
  B3: Mouse-3
` + "```" + `

` + "```asterlab" + `
id: dt-plate1
kind: data_table
schema: 1
title: "板1 荧光读数"
container_ref: plate-1
columns:
  - key: well
    label: 孔位
    value_kind: text
  - key: value
    label: Intensity
    value_kind: number
rows:
  - well: A1
    value: 110
  - well: A2
    value: 110
  - well: B1
    value: 60
  - well: B2
    value: 9999
  - well: B3
    value: 60
  - well: C1
    value: 10
  - well: C2
    value: 10
` + "```" + `
`
	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	sums := AnalyzeDocument(doc, "sciunit-stat")
	if len(sums) != 1 {
		t.Fatalf("expected 1 summary, got %+v", sums)
	}
	s := sums[0]
	if s.PlateID != "plate-1" {
		t.Fatalf("expected PlateID=plate-1, got %q", s.PlateID)
	}
	if s.ExcludedN != 1 {
		t.Fatalf("expected ExcludedN=1 (B2 excluded), got %d", s.ExcludedN)
	}
	if s.BlankN != 2 || s.BlankMean == nil || *s.BlankMean != 10 {
		t.Fatalf("expected BlankN=2 BlankMean=10, got BlankN=%d BlankMean=%v", s.BlankN, s.BlankMean)
	}
	// General fluorescence intensity table MUST remain descriptive (NOT misclassified as CCK-8 viability!)
	// while still excluding B2=9999, computing BlankMean=10, and separating TechReplicates=2 vs BioSamples=1!
	if s.Kind != "descriptive" {
		t.Fatalf("expected descriptive summary for fluorescence intensity table, got %+v", s)
	}
	for _, g := range s.Groups {
		if g.Group == "Drug" {
			if g.TechReplicates != 2 || g.BioSamples != 1 {
				t.Fatalf("expected Drug TechReplicates=2 BioSamples=1, got %+v", g)
			}
			if g.BlankCorrMean == nil || *g.BlankCorrMean != 50 {
				t.Fatalf("expected Drug BlankCorrMean = 60 - 10 = 50, got %v", g.BlankCorrMean)
			}
		}
	}

	// Explicit CCK-8 / OD450 table DOES trigger relative viability analysis with B2=9999 excluded!
	cckSrc := strings.Replace(src, `"板1 荧光读数"`, `"板1 CCK-8 OD450 读数"`, 1)
	cckDoc, err := asterdoc.Parse(cckSrc)
	if err != nil {
		t.Fatal(err)
	}
	cSums := AnalyzeDocument(cckDoc, "sciunit-cck8")
	if len(cSums) != 1 || cSums[0].Kind != "cck8" || cSums[0].CCK8 == nil {
		t.Fatalf("expected cck8 summary for explicit CCK-8 OD450 table, got %+v", cSums)
	}
	for _, g := range cSums[0].CCK8.Groups {
		if g.Group == "Drug" && (g.N != 1 || g.UnitN != 1 || g.WellN != 2) {
			t.Fatalf("expected Drug UnitN=1 (Mouse-3) WellN=2 after excluding B2=9999, got %+v", g)
		}
	}
}

func TestAnalyzeDocumentDeterministicAndSkipsUnfilledCFUParams(t *testing.T) {
	unfilledSrc := `---
title: "CFU 计划态无读数"
date: "2026-11-24"
---

` + "```" + `asterlab
id: dt-cfu
kind: data_table
schema: 1
title: "菌落计数表"
columns:
  - key: sample_id
    label: 样本
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: dilution_factor
    label: 稀释因子
    value_kind: number
  - key: plated_ml
    label: 涂布体积
    value_kind: number
  - key: colonies
    label: 实测菌落数
    value_kind: number
rows:
  - sample_id: C-10e-4-R1
    group: Control
    dilution_factor: 0.0001
    plated_ml: 0.1
    colonies: ""
  - sample_id: C-10e-5-R1
    group: Control
    dilution_factor: 0.00001
    plated_ml: 0.1
    colonies: ""
` + "```" + `
`
	docUnfilled, err := asterdoc.Parse(unfilledSrc)
	if err != nil {
		t.Fatalf("Parse unfilled: %v", err)
	}
	if got := AnalyzeDocument(docUnfilled, "cfu-unfilled"); len(got) != 0 {
		t.Fatalf("expected 0 summaries when only dilution_factor/plated_ml are filled, got %+v", got)
	}

	filledSrc := strings.Replace(unfilledSrc, `    colonies: ""`, `    colonies: 120`, 1)
	filledDoc, err := asterdoc.Parse(filledSrc)
	if err != nil {
		t.Fatalf("Parse filled: %v", err)
	}
	for iter := 0; iter < 25; iter++ {
		got := AnalyzeDocument(filledDoc, "cfu-filled")
		if len(got) != 1 || len(got[0].Groups) != 1 || got[0].Groups[0].Mean != 120 {
			t.Fatalf("iter %d: expected stable Mean=120 from colonies column, got %+v", iter, got)
		}
	}
}

func TestFreeformMarkdownNoteIsReady(t *testing.T) {
	freeform := `---
title: "Biofilm 随手记"
stage: planned
---

今天接种金黄色葡萄球菌，设置 HAMA、Van、Lys 与联合组，后续用 CLSM 观察生物膜。
`
	doc, err := asterdoc.Parse(freeform)
	if err != nil {
		t.Fatalf("Parse freeform: %v", err)
	}
	rep := AssessDocument(doc, nil)
	if !rep.Ready || rep.Blocking != 0 || rep.Confirm != 0 {
		t.Fatalf("freeform Markdown note must be Ready with 0 Blocking/Confirm, got %+v", rep)
	}
}

func TestAssessDocumentCollapsesMissingNAndSkipsBlankRoleWells(t *testing.T) {
	src := `---
title: "Grouped Diagnostic Test"
date: "2026-12-22"
---

` + "```asterlab" + `
id: gt-8
kind: group_table
schema: 1
title: 八组实验设计
rows:
  - {id: t1, name: T1, role: treatment, independent_n: 0}
  - {id: t2, name: T2, role: treatment, independent_n: 0}
  - {id: t3, name: T3, role: treatment, independent_n: 0}
  - {id: t4, name: T4, role: treatment, independent_n: 0}
  - {id: t5, name: T5, role: treatment, independent_n: 0}
  - {id: t6, name: T6, role: treatment, independent_n: 0}
  - {id: t7, name: T7, role: treatment, independent_n: 0}
  - {id: edge_pbs, name: Edge PBS, role: other, independent_n: 0}
` + "```" + `

` + "```asterlab" + `
id: p-1
kind: plate
schema: 1
format: 12
groups:
  edge_pbs: [A4, B4, C4]
roles:
  A4: blank
  B4: blank
  C4: blank
` + "```" + `
`
	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rep := AssessDocument(doc, nil)
	var missingN []Diagnostic
	hasNoCtrl := false
	for _, d := range rep.Diagnostics {
		if d.Code == "ARRIVE_MISSING_N" {
			missingN = append(missingN, d)
		}
		if d.Code == "NO_CONTROL_GROUP" {
			hasNoCtrl = true
		}
	}
	if len(missingN) != 1 {
		t.Fatalf("expected 1 collapsed ARRIVE_MISSING_N diagnostic, got %d: %+v", len(missingN), missingN)
	}
	if !strings.Contains(missingN[0].Message, "7 个实验组") {
		t.Fatalf("expected 7 missing treatment groups (excluding blank-mapped edge_pbs), got %q", missingN[0].Message)
	}
	if !hasNoCtrl {
		t.Fatalf("expected NO_CONTROL_GROUP when group_table declares >=2 treatment groups and no control, got %+v", rep.Diagnostics)
	}
}

func TestAssessDocumentNoGroupsNotRequiredForPrepProtocol(t *testing.T) {
	src := `---
title: "缓冲液配制方案"
date: "2026-12-22"
---

` + "```asterlab" + `
id: step-prep
kind: step
schema: 1
title: 配制 PBS
blocks: []
` + "```" + `
`
	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rep := AssessDocument(doc, nil)
	for _, d := range rep.Diagnostics {
		if d.Code == "NO_GROUPS" {
			t.Fatalf("preparative protocol without group_table must NOT emit NO_GROUPS: %+v", rep.Diagnostics)
		}
	}
	if !rep.Ready {
		t.Fatalf("expected Ready=true for preparative protocol, got %+v", rep)
	}
}

func TestAnalyzeDocumentMultiPlateUnlinkedDataTableDoesNotGuessPlateZero(t *testing.T) {
	src := `---
title: "Multi-plate Unlinked DT"
date: "2026-12-22"
---

` + "```asterlab" + `
id: gt-mp
kind: group_table
schema: 1
rows:
  - {id: g_p1, name: G_P1, role: treatment}
  - {id: g_p2, name: G_P2, role: treatment}
` + "```" + `

` + "```asterlab" + `
id: plate-1
kind: plate
schema: 1
format: 12
groups:
  g_p1: [A1]
excluded_wells: [A1]
` + "```" + `

` + "```asterlab" + `
id: plate-2
kind: plate
schema: 1
format: 12
groups:
  g_p2: [B1]
` + "```" + `

` + "```asterlab" + `
id: dt-unlinked
kind: data_table
schema: 1
title: "未绑定孔板读数"
columns:
  - {key: well, label: 孔位, value_kind: text}
  - {key: group, label: 分组, value_kind: text}
  - {key: value, label: Value, value_kind: number}
rows:
  - {well: A1, group: ExplicitGroup, value: 42}
` + "```" + `
`
	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	sums := AnalyzeDocument(doc, "mp-unlinked")
	if len(sums) != 1 {
		t.Fatalf("expected 1 summary, got %+v", sums)
	}
	if sums[0].PlateID != "" {
		t.Fatalf("multi-plate unlinked data_table must NOT default to plate-1, got PlateID=%q", sums[0].PlateID)
	}
	if sums[0].ExcludedN != 0 {
		t.Fatalf("multi-plate unlinked data_table must NOT inherit plate-1 excluded_wells, got ExcludedN=%d", sums[0].ExcludedN)
	}
}
