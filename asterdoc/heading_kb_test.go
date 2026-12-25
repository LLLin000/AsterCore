package asterdoc

import (
	"strings"
	"testing"
	"time"
)

func TestHeadingKBModelBudgetAndLatency(t *testing.T) {
	size := HeadingRoleModelSizeBytes()
	if size <= 0 || size >= 15*1024 {
		t.Fatalf("model size %d B out of budget (must be 1..%d B)", size, 15*1024-1)
	}

	samples := []HeadingRoleContext{
		{Heading: "细胞裂解", Level: 3, ParentHeading: "实验步骤", HasCheckbox: true, HasTimeTempDose: true, RelPos: 0.35},
		{Heading: "1. 研究背景", Level: 2, HasProsePara: true, RelPos: 0.1},
		{Heading: "Western Blot", Level: 3, ParentHeading: "Results", RelPos: 0.65},
		{Heading: "转膜", Level: 3, ParentHeading: "Procedure", HasTimeTempDose: true, RelPos: 0.5},
		{Heading: "2. 实验材料与仪器", Level: 2, HasProsePara: true, HasImageOrTable: true, RelPos: 0.2},
		{Heading: "一抗 4°C 过夜", Level: 2, HasLabBlock: true, HasTimeTempDose: true, RelPos: 0.55},
		{Heading: "Results and Discussion", Level: 2, HasProsePara: true, RelPos: 0.8},
		{Heading: "步骤 2", Level: 2, RelPos: 0.4},
	}

	const iters = 500
	start := time.Now()
	var sink float64
	for i := 0; i < iters; i++ {
		for _, sc := range samples {
			p, _ := ClassifyHeadingRole(sc)
			sink += p
		}
	}
	elapsed := time.Since(start)
	perHeadingUs := float64(elapsed.Nanoseconds()) / float64(iters*len(samples)) / 1000.0
	t.Logf("HeadingKB size=%d B (%.2f KB) | latency=%.2f µs/heading | sink=%.1f",
		size, float64(size)/1024.0, perHeadingUs, sink)
	if perHeadingUs >= 10.0 {
		t.Fatalf("expected inference latency < 10 µs/heading, got %.2f µs", perHeadingUs)
	}
}

func TestHeadingKBParentOnlyHomonymDisambiguation(t *testing.T) {
	pairs := []struct {
		heading    string
		stepParent string
		secParent  string
	}{
		{"Western Blot", "实验步骤", "实验结果"},
		{"Western Blot", "Procedure", "Results"},
		{"H&E 染色", "实验步骤", "实验结果"},
		{"ELISA Assay", "Methods", "Results"},
		{"流式细胞术", "实验步骤", "结果与讨论"},
		{"HPLC Purification", "Experimental Procedure", "Results and Discussion"},
	}

	passed := 0
	for _, pr := range pairs {
		pStep, dStep := ClassifyHeadingRole(HeadingRoleContext{
			Heading:       pr.heading,
			Level:         3,
			ParentHeading: pr.stepParent,
			RelPos:        0.45,
		})
		pSec, dSec := ClassifyHeadingRole(HeadingRoleContext{
			Heading:       pr.heading,
			Level:         3,
			ParentHeading: pr.secParent,
			RelPos:        0.45,
		})
		ok := pStep >= 0.5 && pSec < 0.5 && dStep == HeadingRoleStep && dSec == HeadingRoleSection
		if ok {
			passed++
		}
		t.Logf("homonym %-18q | stepParent=%-22q p=%.3f (%s) | secParent=%-22q p=%.3f (%s) | pass=%v",
			pr.heading, pr.stepParent, pStep, dStep, pr.secParent, pSec, dSec, ok)
	}
	if passed != len(pairs) {
		t.Fatalf("expected %d/%d pure parent-only homonym flips, got %d/%d", len(pairs), len(pairs), passed, len(pairs))
	}
}

func TestHeadingKBAdversarialHeadingSet(t *testing.T) {
	type tc struct {
		ctx  HeadingRoleContext
		want HeadingRoleDecision
	}
	cases := []tc{
		// Numbered narrative sections (must NOT become steps)
		{HeadingRoleContext{Heading: "1. 研究背景", Level: 2, HasProsePara: true, RelPos: 0.1}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "2. 实验材料与仪器", Level: 2, HasTimeTempDose: true, HasProsePara: true, RelPos: 0.18}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "3.1 结果分析", Level: 3, ParentHeading: "实验结果", HasProsePara: true, HasImageOrTable: true, RelPos: 0.72}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "4. 讨论与展望", Level: 2, HasProsePara: true, RelPos: 0.9}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "1. Introduction", Level: 2, HasProsePara: true, RelPos: 0.1}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "2. Materials and Reagents", Level: 2, HasProsePara: true, HasImageOrTable: true, RelPos: 0.2}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "3.1 Quantification Summary", Level: 3, ParentHeading: "Results", HasProsePara: true, HasImageOrTable: true, RelPos: 0.75}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "4. Discussion", Level: 2, HasProsePara: true, RelPos: 0.92}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "2.1 抗体稀释条件说明", Level: 2, HasTimeTempDose: true, HasProsePara: true, RelPos: 0.25}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "01 实验概述", Level: 2, HasProsePara: true, RelPos: 0.12}, HeadingRoleSection},

		// Container chapter headings (must NOT become executable steps)
		{HeadingRoleContext{Heading: "实验步骤", Level: 2, RelPos: 0.3}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "1.3 实验步骤", Level: 3, RelPos: 0.3}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "1.3 实验步骤（哪怕外层是三级标题，步骤仍用 #@ / ##@）", Level: 3, RelPos: 0.3}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "Procedure", Level: 2, RelPos: 0.3}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "Methods", Level: 2, RelPos: 0.3}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "实验结果", Level: 2, RelPos: 0.7}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "Results", Level: 2, RelPos: 0.7}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "2. 实验讨论与复盘", Level: 2, RelPos: 0.9}, HeadingRoleSection},

		// Edge sections
		{HeadingRoleContext{Heading: "注意事项", Level: 2, HasProsePara: true, RelPos: 0.9}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "偏离记录", Level: 2, HasProsePara: true, RelPos: 0.85}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "参考文献", Level: 2, HasProsePara: true, RelPos: 0.95}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "安全警示", Level: 2, HasProsePara: true, RelPos: 0.88}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "Troubleshooting", Level: 2, HasProsePara: true, RelPos: 0.88}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "Appendix", Level: 2, HasImageOrTable: true, HasProsePara: true, RelPos: 0.95}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "References", Level: 2, HasProsePara: true, RelPos: 0.98}, HeadingRoleSection},

		// Unnumbered & explicit steps (MUST become steps)
		{HeadingRoleContext{Heading: "细胞裂解", Level: 3, ParentHeading: "实验步骤", HasTimeTempDose: true, RelPos: 0.35}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "转膜", Level: 3, ParentHeading: "实验步骤", HasTimeTempDose: true, HasLabBlock: true, RelPos: 0.45}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "冰上封闭", Level: 3, ParentHeading: "实验步骤", HasTimeTempDose: true, RelPos: 0.5}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "一抗 4°C 过夜", Level: 3, ParentHeading: "实验步骤", HasCheckbox: true, HasTimeTempDose: true, RelPos: 0.55}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "Cell Lysis", Level: 3, ParentHeading: "Procedure", HasCheckbox: true, HasTimeTempDose: true, RelPos: 0.35}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "Wash and Block", Level: 3, ParentHeading: "Procedure", HasTimeTempDose: true, RelPos: 0.45}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "ECL Imaging", Level: 3, ParentHeading: "Procedure", HasTimeTempDose: true, RelPos: 0.6}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "双酶切体系", Level: 2, HasCheckbox: true, HasTimeTempDose: true, HasLabBlock: true, RelPos: 0.4}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "胶回收纯化", Level: 2, HasTimeTempDose: true, RelPos: 0.48}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "硅胶柱层析纯化", Level: 2, HasCheckbox: true, HasTimeTempDose: true, RelPos: 0.6}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "Proteinase K Digestion", Level: 2, HasCheckbox: true, HasTimeTempDose: true, HasLabBlock: true, RelPos: 0.38}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "Ethanol Wash", Level: 2, HasTimeTempDose: true, RelPos: 0.55}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "步骤 1", Level: 2, RelPos: 0.3}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "步骤 2", Level: 2, RelPos: 0.5}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "Step 1", Level: 2, RelPos: 0.3}, HeadingRoleStep},

		// Timeline steps vs timeline summaries
		{HeadingRoleContext{Heading: "Day 0 接种", Level: 2, HasCheckbox: true, HasTimeTempDose: true, RelPos: 0.3}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "D1 挑斑摇菌", Level: 2, HasCheckbox: true, HasTimeTempDose: true, RelPos: 0.55}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "08:30 灌胃给药", Level: 2, HasCheckbox: true, HasTimeTempDose: true, RelPos: 0.45}, HeadingRoleStep},
		{HeadingRoleContext{Heading: "D0–D7 体重变化趋势", Level: 2, HasProsePara: true, HasImageOrTable: true, RelPos: 0.78}, HeadingRoleSection},
		{HeadingRoleContext{Heading: "Day 0–14 Closure Rate", Level: 2, HasProsePara: true, HasImageOrTable: true, RelPos: 0.8}, HeadingRoleSection},
	}

	correct := 0
	for _, tc := range cases {
		p, d := ClassifyHeadingRole(tc.ctx)
		if d == tc.want {
			correct++
		} else {
			t.Errorf("misclassified %q (lvl=%d parent=%q): got %s (p=%.3f), want %s",
				tc.ctx.Heading, tc.ctx.Level, tc.ctx.ParentHeading, d, p, tc.want)
		}
	}
	acc := 100.0 * float64(correct) / float64(len(cases))
	t.Logf("Adversarial set: %d / %d exact three-zone matches (%.1f%%)", correct, len(cases), acc)
	if acc < 95.0 {
		t.Fatalf("expected >= 95%% exact three-zone accuracy, got %.1f%%", acc)
	}
}

func TestThreeTierHeadingParsingAndCompat(t *testing.T) {
	src := `# WB 检测 pAkt (Ser473) 实验记录

## 1. 研究背景
这是一段用于说明实验背景和科学假设的叙事段落，长度超过二十四个字符。

## 实验步骤

### 细胞裂解
- [ ] 加入 RIPA 裂解液，冰上 30 min

### Western Blot
- 250 mA 恒流转膜 90 min

### 显影曝光 <!-- aster:step id=ecl day_offset=1 at=09:30 action=wait optional -->
ECL 发光液显影。

### 复测校准
<!-- aster:step #recal day=2 after=ecl window=2h done -->
- 复核条带亮度

### 特殊备注 <!-- aster:section -->
- [ ] 哪怕有复选框和步骤父标题，显式 aster:section 也永不当成步骤。

### 延迟备注
<!-- aster:section -->
- 紧接下一行 aster:section 同样永不当成步骤。

## 实验结果

### Western Blot
定量灰阶分析与对照组比较结果展示如下。

## 2. 讨论与展望
总结本轮实验的关键发现与后续改进方案。
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if tree == nil || len(tree.Roots) != 4 {
		var titles []string
		if tree != nil {
			for _, n := range tree.Roots {
				titles = append(titles, n.Title+"("+n.HeadingSyntax+")")
			}
		}
		t.Fatalf("expected 4 steps (细胞裂解, Western Blot, 显影曝光, 复测校准), got %d: %v", len(titles), titles)
	}

	s1, s2, s3, s4 := tree.Roots[0], tree.Roots[1], tree.Roots[2], tree.Roots[3]
	if s1.Title != "细胞裂解" || s1.HeadingSyntax != "inferred" || s1.SourceKind != "heading" {
		t.Fatalf("unexpected step 1: %+v", s1)
	}
	if s2.Title != "Western Blot" || s2.HeadingSyntax != "inferred" {
		t.Fatalf("unexpected step 2: %+v", s2)
	}
	if s3.Title != "显影曝光" || s3.ID != "ecl" || s3.HeadingSyntax != "comment" || s3.DayOffset == nil || *s3.DayOffset != 1 || s3.FixedTimeHHMM != "09:30" || s3.ActionKind != ActionWait || !s3.Optional {
		t.Fatalf("unexpected step 3: %+v", s3)
	}
	if s4.Title != "复测校准" || s4.ID != "recal" || s4.HeadingSyntax != "comment" || s4.DayOffset == nil || *s4.DayOffset != 2 || s4.RelativeAfter != "ecl" || s4.WindowSpec != "2h" || s4.Status != StepCompleted {
		t.Fatalf("unexpected step 4: %+v", s4)
	}

	// Ensure outline strips HTML comments and skips standalone comment lines
	outline := ParseDocumentOutline(src, doc)
	for _, on := range outline {
		if strings.Contains(on.Title, "aster:") || strings.Contains(on.Title, "<!--") {
			t.Fatalf("outline leaked raw HTML comment: %+v", on)
		}
	}

	// Ensure FormatStandardHeadingStep emits clean Markdown with/without attrs
	if got := FormatStandardHeadingStep(2, "步骤 2"); got != "## 步骤 2" {
		t.Fatalf("FormatStandardHeadingStep no attrs = %q, want %q", got, "## 步骤 2")
	}
	if got := FormatStandardHeadingStep(2, "显影曝光", "day_offset=1", "at=09:00"); got != "## 显影曝光 <!-- aster:step day_offset=1 at=09:00 -->" {
		t.Fatalf("FormatStandardHeadingStep with attrs = %q", got)
	}

	// Ensure SetStepStatusInSource updates standard heading step via HTML comment (never converts to #@!)
	updated, err := SetStepStatusInSource(src, s1.ID, StepCompleted)
	if err != nil {
		t.Fatalf("SetStepStatusInSource on inferred standard step failed: %v", err)
	}
	if strings.Contains(updated, "#@") {
		t.Fatalf("SetStepStatusInSource must NOT emit legacy #@ on standard heading:\n%s", updated)
	}
	if !strings.Contains(updated, "### 细胞裂解 <!-- aster:step status=completed -->") {
		t.Fatalf("expected standard aster:step status=completed comment, got:\n%s", updated)
	}

	// Toggle heading role comment round-trip
	secStart := strings.Index(src, "### 细胞裂解")
	toggledSec, err := ToggleHeadingRoleCommentInSource(src, secStart, false)
	if err != nil {
		t.Fatalf("ToggleHeadingRoleCommentInSource(section) failed: %v", err)
	}
	if !strings.Contains(toggledSec, "### 细胞裂解 <!-- aster:section -->") {
		t.Fatalf("expected aster:section after toggle, got:\n%s", toggledSec)
	}
	treeAfterSec := ParseStepTree(toggledSec, nil)
	if len(treeAfterSec.Roots) != 3 {
		t.Fatalf("expected 3 steps after pinning 细胞裂解 as section, got %d", len(treeAfterSec.Roots))
	}
	toggledBack, err := ToggleHeadingRoleCommentInSource(toggledSec, secStart, true)
	if err != nil {
		t.Fatalf("ToggleHeadingRoleCommentInSource(step) failed: %v", err)
	}
	if !strings.Contains(toggledBack, "### 细胞裂解 <!-- aster:step -->") {
		t.Fatalf("expected aster:step after toggle back, got:\n%s", toggledBack)
	}
}

func TestLegacyHashAtAndStandardHeadingsCoexist(t *testing.T) {
	src := "# 实验方案总标题\n\n#@ 传统主步骤 {#legacy-1}\n##@ 传统子步骤\n- [x] 检查试剂\n\n## 新式步骤 <!-- aster:step day_offset=1 -->\n- 记录结果\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if len(tree.Roots) != 2 {
		t.Fatalf("expected 2 root steps (1 legacy + 1 standard), got %d: %+v", len(tree.Roots), tree.Roots)
	}
	if tree.Roots[0].ID != "legacy-1" || tree.Roots[0].HeadingSyntax != "legacy" || len(tree.Roots[0].Children) != 1 {
		t.Fatalf("unexpected legacy root: %+v", tree.Roots[0])
	}
	if tree.Roots[1].Title != "新式步骤" || tree.Roots[1].HeadingSyntax != "comment" || tree.Roots[1].DayOffset == nil || *tree.Roots[1].DayOffset != 1 {
		t.Fatalf("unexpected standard root: %+v", tree.Roots[1])
	}
}

func TestStandardHeadingHierarchyHardConstraint(t *testing.T) {
	// Case 1: ## -> ### -> #### builds a 3-level nested StepTree strictly respecting Markdown levels,
	// AND earlier ## 实验目的 chapter does NOT leak as parent of ### PBS 清洗 under ## 1. 细胞裂解!
	src1 := `# Western Blot 实验记录

## 实验目的
验证抑制剂对 p-Akt 的影响，背景文献显示该通路在 30 min 内显著响应。

## 1. 细胞裂解
- [ ] 冰上操作

### 1.1 PBS 清洗
- [ ] 4°C 预冷 PBS 轻柔润洗 2 次

### 1.2 RIPA 裂解
- [ ] 加入 200 μL RIPA 冰上裂解 20 min

#### 1.2.1 冰上超声破碎
- [ ] 超声 5 s 停 5 s 共 3 轮

## 2. 蛋白定量与变性
- [ ] BCA 测定蛋白浓度，95°C 煮沸 10 min

## 结果与讨论
本次条带清晰，内参均一，后续重复 3 次生物学重复。
`
	tree1 := ParseStepTree(src1, nil)
	if len(tree1.Roots) != 2 {
		t.Fatalf("expected 2 root steps (## 1 & ## 2), got %d: %+v", len(tree1.Roots), tree1.Roots)
	}
	r1, r2 := tree1.Roots[0], tree1.Roots[1]
	if r1.Number != "1" || r1.Level != 2 || len(r1.Children) != 2 {
		t.Fatalf("expected root 1 (level=2) with 2 children, got num=%q lvl=%d children=%d", r1.Number, r1.Level, len(r1.Children))
	}
	c11, c12 := r1.Children[0], r1.Children[1]
	if c11.Number != "1.1" || c11.Level != 3 || c11.ParentID != r1.ID {
		t.Fatalf("expected child 1.1 (level=3, parent=%s), got %+v", r1.ID, c11)
	}
	if c12.Number != "1.2" || c12.Level != 3 || len(c12.Children) != 1 {
		t.Fatalf("expected child 1.2 (level=3) with 1 level-4 grandchild, got %+v", c12)
	}
	gc := c12.Children[0]
	if gc.Number != "1.2.1" || gc.Level != 4 || gc.ParentID != c12.ID {
		t.Fatalf("expected grandchild 1.2.1 (level=4, parent=%s), got %+v", c12.ID, gc)
	}
	if r2.Number != "2" || r2.Level != 2 || r2.ParentID != "" {
		t.Fatalf("expected root 2 (level=2, no parent), got %+v", r2)
	}

	// Case 2: ## 实验步骤 container (section) -> ### step (root 1) -> #### substep (child 1.1) -> ## 结果 (closes all)
	src2 := `# qPCR 方案

## 实验步骤
按以下流程分两步执行。

### 1. RNA 逆转录
- [ ] 42°C 孵育 15 min

#### 1.1 去除基因组 DNA
- [ ] 42°C 2 min

### 2. SYBR 扩增
- [ ] 95°C 30 s 预变性

## 实验结果
所有复孔 Ct SD < 0.2。
`
	tree2 := ParseStepTree(src2, nil)
	if len(tree2.Roots) != 2 {
		t.Fatalf("case 2: expected 2 root steps (### 1 & ### 2), got %d: %+v", len(tree2.Roots), tree2.Roots)
	}
	if tree2.Roots[0].Level != 3 || len(tree2.Roots[0].Children) != 1 || tree2.Roots[0].Children[0].Number != "1.1" || tree2.Roots[0].Children[0].Level != 4 {
		t.Fatalf("case 2: expected ### 1 (level=3) -> #### 1.1 (level=4), got root=%+v children=%+v", tree2.Roots[0], tree2.Roots[0].Children)
	}
	if tree2.Roots[1].Level != 3 || tree2.Roots[1].Number != "2" {
		t.Fatalf("case 2: expected ### 2 (level=3) as root 2, got %+v", tree2.Roots[1])
	}
}

func TestStandardHeadingPlainProseBodyHierarchy(t *testing.T) {
	// Real-world pure Markdown protocol where steps have plain operational prose sentences
	// WITHOUT `- [ ]` checkboxes: all 3 levels (## -> ### -> ####) MUST classify cleanly,
	// siblings after #### pop back to ### under ##, and narrative sections (实验目的/注意事项/结果与讨论) stay excluded.
	src := `# Western Blot 蛋白免疫印迹实验

## 实验目的
验证激酶抑制剂处理后 Akt 磷酸化水平变化。

## 1. 细胞裂解

### 1.1 PBS 清洗
吸除培养基，用预冷 PBS 轻柔清洗细胞 2 次。

### 1.2 RIPA 裂解
每孔加入 150 μL 含蛋白酶与磷酸酶抑制剂的 RIPA 裂解液，冰上孵育 15 min。

#### 1.2.1 冰上超声破碎
功率 20%，超声 3 s 停 5 s，循环 5 次至液体澄清。

### 1.3 离心取上清
12000 × g 4°C 离心 15 min，将上清转移至预冷离心管。

### 注意事项
裂解全程保持冰上操作，防止蛋白降解或去磷酸化。

## 2. 蛋白定量
12000 × g 4°C 离心 15 min 取上清，使用 BCA 法测定蛋白浓度。

## 结果与讨论
本次条带清晰，内参稳定。
`
	tree := ParseStepTree(src, nil)
	if len(tree.Roots) != 2 {
		var got []string
		for _, n := range tree.Flat {
			got = append(got, n.Number+" "+n.Title)
		}
		t.Fatalf("expected 2 root steps (## 1 & ## 2), got %d roots (flat=%v)", len(tree.Roots), got)
	}
	r1, r2 := tree.Roots[0], tree.Roots[1]
	if r1.Title != "1. 细胞裂解" || r1.Level != 2 || len(r1.Children) != 3 {
		var kids []string
		for _, c := range r1.Children {
			kids = append(kids, c.Number+" "+c.Title)
		}
		t.Fatalf("expected root 1 with 3 children (1.1, 1.2, 1.3), got %q kids=%v", r1.Title, kids)
	}
	if r1.Children[0].Number != "1.1" || r1.Children[0].Level != 3 {
		t.Fatalf("unexpected child 1.1: %+v", r1.Children[0])
	}
	c12 := r1.Children[1]
	if c12.Number != "1.2" || c12.Level != 3 || len(c12.Children) != 1 {
		t.Fatalf("expected child 1.2 with 1 level-4 grandchild, got %+v", c12)
	}
	if c12.Children[0].Number != "1.2.1" || c12.Children[0].Level != 4 || c12.Children[0].ParentID != c12.ID {
		t.Fatalf("unexpected grandchild 1.2.1: %+v", c12.Children[0])
	}
	if r1.Children[2].Number != "1.3" || r1.Children[2].Level != 3 || r1.Children[2].ParentID != r1.ID {
		t.Fatalf("expected sibling 1.3 to attach to root 1 after popping #### 1.2.1, got %+v", r1.Children[2])
	}
	if r2.Title != "2. 蛋白定量" || r2.Number != "2" || r2.Level != 2 {
		t.Fatalf("unexpected root 2: %+v", r2)
	}
	for _, n := range tree.Flat {
		if strings.Contains(n.Title, "实验目的") || strings.Contains(n.Title, "注意事项") || strings.Contains(n.Title, "结果与讨论") {
			t.Fatalf("narrative section falsely promoted to step: %+v", n)
		}
	}
}
