package asterdoc

import (
	"strings"
	"testing"
	"time"
)

func TestPlainMarkdownProducesZeroSteps(t *testing.T) {
	src := `---
title: GelMA-PV 抗菌水凝胶开题笔记
date: 2026-08-01
author: 林晓
---

# GelMA-PV 抗菌水凝胶开题笔记

## 二、师姐交接关键避坑清单

- [ ] GelMA 37°C 避光水浴溶解 30 min，切忌剧烈涡旋起泡
- [ ] LAP 现配现用，405 nm 蓝光交联 25 s

## 1. 实验分组设计

| 组别 | 独立 n | 复孔 | 给药剂量 |
|---|---:|---:|---|
| PBS 对照 | 6 | 3 | 0 µg/mL |
| GPV 协同组 | 6 | 3 | 16 µg/mL |

### 1.1 细胞铺板注意点

每孔接种 5000 个 HUVEC，37°C 培养 24 h。

#### 关键参数复核

` + "```asterlab\nid: pt-1\nkind: param_table\nschema: 1\nrows:\n  - {key: temp, label: 培养温度, value: 37, unit: Cel}\n```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if len(tree.Roots) != 0 || len(tree.Flat) != 0 {
		t.Fatalf("plain Markdown headings must produce 0 steps (0%% false positives), got %d roots / %d flat: %+v",
			len(tree.Roots), len(tree.Flat), tree.Flat)
	}

	outline := ParseDocumentOutline(src, doc)
	if len(outline) != 4 {
		t.Fatalf("expected 4 plain outline headings, got %d: %+v", len(outline), outline)
	}
	for i, n := range outline {
		if n.IsStep {
			t.Fatalf("outline[%d] (%q) should be plain heading (IsStep=false), got IsStep=true", i, n.Title)
		}
	}
	if outline[0].Title != "二、师姐交接关键避坑清单" || outline[1].Title != "1. 实验分组设计" ||
		outline[2].Title != "1.1 细胞铺板注意点" || outline[3].Title != "关键参数复核" {
		t.Fatalf("unexpected outline titles: %+v", outline)
	}
	if outline[2].Depth != outline[1].Depth+1 || outline[3].Depth != outline[2].Depth+1 {
		t.Fatalf("expected nested outline depths for ## -> ### -> ####, got %d -> %d -> %d",
			outline[1].Depth, outline[2].Depth, outline[3].Depth)
	}
}

func TestStepTagComplexBodyModulesAndLosslessSegments(t *testing.T) {
	src := `---
title: HUVEC 成管实验
date: 2026-08-05
start_time: "09:00"
---

## 实验步骤

<step id="s1" day="0" date="2026-08-05" at="09:00" duration="30m" mode="hands_on" status="todo">
### 铺板与细胞接种

先检查培养箱状态，然后执行以下操作：

- [x] 胰酶消化 HUVEC
- [ ] 96 孔板边缘加 PBS

| 组别 | 细胞密度 | 体积 |
|---|---:|---:|
| 对照组 | 5000 | 100 µL |
| 实验组 | 5000 | 100 µL |

![[assets/huvec-seed.png]]

` + "```asterlab\nid: tm-seed\nkind: timer\nschema: 1\ntitle: 消化计时\nmode: countdown\nduration:\n  value: 5\n  unit: min\nstatus: running\n```" + `

</step>

<step id='s2' day=0 duration=1.5h mode=incubate>
37°C 避光孵育使其充分交联。
</step>

<step id="s3" duration="15m">### 一、快速冲洗换液</step>

` + "```markdown\n<step id=\"inside-fence\" duration=\"10m\">\n### 代码块内的示例不应被解析为步骤\n</step>\n```" + `

## 实验讨论

普通总结章节。
`

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if len(tree.Roots) != 3 || len(tree.Flat) != 3 {
		t.Fatalf("expected 3 <step> blocks (ignoring fenced example), got roots=%d flat=%d", len(tree.Roots), len(tree.Flat))
	}

	s1 := tree.Roots[0]
	if !s1.IsStepTag || s1.ID != "s1" || s1.Title != "铺板与细胞接种" || s1.Number != "1" {
		t.Fatalf("unexpected s1 identity: %+v", s1)
	}
	if s1.DayOffset == nil || *s1.DayOffset != 0 || s1.DayInherited || s1.DateYMD != "2026-08-05" {
		t.Fatalf("unexpected s1 day/date: day=%v inherited=%v date=%q", s1.DayOffset, s1.DayInherited, s1.DateYMD)
	}
	if s1.FixedTimeHHMM != "09:00" || s1.Duration != "30m" || s1.DurationMin != 30 || !s1.HasDuration {
		t.Fatalf("unexpected s1 timing: at=%q dur=%q min=%d hasDur=%v", s1.FixedTimeHHMM, s1.Duration, s1.DurationMin, s1.HasDuration)
	}
	if s1.Mode != ActionHandsOn || s1.ActionKind != ActionHandsOn || s1.Status != StepPending {
		t.Fatalf("unexpected s1 mode/status: mode=%q ak=%q status=%q", s1.Mode, s1.ActionKind, s1.Status)
	}
	if s1.ChecksDone != 1 || s1.ChecksTotal != 2 || s1.RunningTimers != 1 {
		t.Fatalf("unexpected s1 progress: checks=%d/%d running=%d", s1.ChecksDone, s1.ChecksTotal, s1.RunningTimers)
	}
	if len(s1.OwnedModuleIDs) != 1 || s1.OwnedModuleIDs[0] != "tm-seed" {
		t.Fatalf("expected s1 to own embedded tm-seed module, got %+v", s1.OwnedModuleIDs)
	}
	if gotOpen := src[s1.OpenTagStart:s1.OpenTagEnd]; !strings.HasPrefix(gotOpen, "<step ") || !strings.HasSuffix(gotOpen, ">") {
		t.Fatalf("unexpected s1 OpenTag slice: %q", gotOpen)
	}
	if gotClose := src[s1.CloseTagStart:s1.CloseTagEnd]; gotClose != "</step>" {
		t.Fatalf("unexpected s1 CloseTag slice: %q", gotClose)
	}

	s2 := tree.Roots[1]
	if !s2.IsStepTag || s2.ID != "s2" || s2.Title != "37°C 避光孵育使其充分交联。" {
		t.Fatalf("unexpected s2 fallback title: %+v", s2)
	}
	if s2.Duration != "1.5h" || s2.DurationMin != 90 || !s2.HasDuration || s2.Mode != ActionWait || s2.ActionKind != ActionWait {
		t.Fatalf("unexpected s2 duration/mode: %+v", s2)
	}

	s3 := tree.Roots[2]
	if !s3.IsStepTag || s3.ID != "s3" || s3.Title != "一、快速冲洗换液" || s3.DurationMin != 15 || !s3.HasDuration {
		t.Fatalf("unexpected single-line s3: %+v", s3)
	}

	// Verify StripLeadingStepNumber handles Chinese numbering without mangling scientific units.
	if got := StripLeadingStepNumber("一、快速冲洗换液"); got != "快速冲洗换液" {
		t.Fatalf("StripLeadingStepNumber(Chinese) = %q, want 快速冲洗换液", got)
	}
	if got := StripLeadingStepNumber("405 nm 光交联"); got != "405 nm 光交联" {
		t.Fatalf("StripLeadingStepNumber mangled unit prefix: got %q", got)
	}

	// Verify ParseDocumentOutline emits each <step> once under ## 实验步骤 without duplicating inner ###.
	outline := ParseDocumentOutline(src, doc)
	if len(outline) != 5 {
		t.Fatalf("expected 5 outline nodes (## 实验步骤 + 3 steps + ## 实验讨论), got %d: %+v", len(outline), outline)
	}
	if outline[0].IsStep || outline[0].Title != "实验步骤" {
		t.Fatalf("outline[0] mismatch: %+v", outline[0])
	}
	for _, idx := range []int{1, 2, 3} {
		if !outline[idx].IsStep || outline[idx].Depth != outline[0].Depth+1 {
			t.Fatalf("outline[%d] should be step directly under ## 实验步骤, got %+v", idx, outline[idx])
		}
	}
	if outline[3].Title != "快速冲洗换液" {
		t.Fatalf("outline[3] should strip duplicate Chinese numbering, got %q", outline[3].Title)
	}
	if outline[4].IsStep || outline[4].Title != "实验讨论" || outline[4].Depth != 0 {
		t.Fatalf("outline[4] mismatch: %+v", outline[4])
	}

	// Verify SplitDocumentSegments and SplitDocumentSegmentsExcludingLine are byte-for-byte lossless.
	_, fmEnd, _ := ScanFrontmatter(src)
	segs := SplitDocumentSegments(src, doc)
	var rebuilt strings.Builder
	rebuilt.WriteString(src[:fmEnd])
	modCount, embedCount := 0, 0
	for _, seg := range segs {
		rebuilt.WriteString(seg.Text)
		if seg.Kind == SegmentModule {
			modCount++
		}
		if seg.Kind == SegmentEmbed {
			embedCount++
		}
	}
	if rebuilt.String() != src {
		t.Fatalf("SplitDocumentSegments not byte-for-byte lossless with <step>")
	}
	if modCount != 1 || embedCount != 1 {
		t.Fatalf("expected 1 module and 1 embed inside <step>, got mod=%d embed=%d", modCount, embedCount)
	}

	// Verify AppendStepObservationInSource inserts inside <step> before </step>.
	ts := time.Date(2026, 8, 5, 9, 15, 0, 0, time.UTC)
	withObs, err := AppendStepObservationInSource(src, "s1", "obs", "细胞贴壁良好", ts)
	if err != nil {
		t.Fatalf("AppendStepObservationInSource failed: %v", err)
	}
	docObs, _ := Parse(withObs)
	projObs := ProjectSchedule(docObs, nil, ts)
	if len(projObs.Observations) != 1 || projObs.Observations[0].StepID != "s1" || projObs.Observations[0].Content != "细胞贴壁良好" {
		t.Fatalf("expected observation parsed inside <step id=s1>, got %+v\nsrc:\n%s", projObs.Observations, withObs)
	}
}

func TestStepTagSameDayInheritanceAndOverrides(t *testing.T) {
	scheduled := `---
title: 跨天纵向实验
date: 2026-08-01
start_time: "09:00"
---

<step id="s1" at="09:00" duration="30m">
### 初始铺板
</step>

<step id="s2" duration="45m">
### 换液加药
</step>

<step id="s3" day="3" at="10:00" duration="1h">
### D3 活体成像
</step>

<step id="s4" duration="2h" mode="wait">
### D3 孵育观察
</step>

<step id="s5" date="2026-08-05" at="14:00" duration="30m">
### 指定日期采样
</step>

<step id="s6" duration="20m">
### 同日后续处理
</step>
`
	doc, _ := Parse(scheduled)
	tree := ParseStepTree(scheduled, doc)
	if len(tree.Flat) != 6 {
		t.Fatalf("expected 6 steps, got %d", len(tree.Flat))
	}

	type wantDay struct {
		id        string
		day       int
		inherited bool
		dateYMD   string
	}
	wants := []wantDay{
		{"s1", 0, true, ""},
		{"s2", 0, true, ""},
		{"s3", 3, false, ""},
		{"s4", 3, true, ""},
		{"s5", 4, false, "2026-08-05"},
		{"s6", 4, true, ""},
	}
	for i, w := range wants {
		got := tree.Flat[i]
		if got.ID != w.id || got.DayOffset == nil || *got.DayOffset != w.day || got.DayInherited != w.inherited || got.DateYMD != w.dateYMD {
			t.Fatalf("step[%d] (%s): got day=%v inherited=%v date=%q, want day=%d inherited=%v date=%q",
				i, got.ID, got.DayOffset, got.DayInherited, got.DateYMD, w.day, w.inherited, w.dateYMD)
		}
	}

	// Unscheduled document (no frontmatter date): first step has nil DayOffset; after explicit day="2", next inherits 2.
	unsched := "# 无日期草稿\n\n<step id=\"u1\">\n### 准备\n</step>\n\n<step id=\"u2\" day=\"2\">\n### 复测\n</step>\n\n<step id=\"u3\">\n### 整理\n</step>\n"
	uTree := ParseStepTree(unsched, nil)
	if len(uTree.Flat) != 3 {
		t.Fatalf("expected 3 steps, got %d", len(uTree.Flat))
	}
	if uTree.Flat[0].DayOffset != nil || uTree.Flat[0].DayInherited {
		t.Fatalf("u1 expected nil DayOffset, got %v (inherited=%v)", uTree.Flat[0].DayOffset, uTree.Flat[0].DayInherited)
	}
	if uTree.Flat[1].DayOffset == nil || *uTree.Flat[1].DayOffset != 2 || uTree.Flat[1].DayInherited {
		t.Fatalf("u2 expected explicit day=2, got %+v", uTree.Flat[1])
	}
	if uTree.Flat[2].DayOffset == nil || *uTree.Flat[2].DayOffset != 2 || !uTree.Flat[2].DayInherited {
		t.Fatalf("u3 expected inherited day=2, got %+v", uTree.Flat[2])
	}
}

func TestParseDurationStringAndFormatDurationCompact(t *testing.T) {
	valid := []struct {
		raw     string
		want    time.Duration
		compact string
	}{
		{"14d", 14 * 24 * time.Hour, "14d"},
		{"2h", 2 * time.Hour, "2h"},
		{"30m", 30 * time.Minute, "30m"},
		{"1.5h", 90 * time.Minute, "1h30m"},
		{"90min", 90 * time.Minute, "1h30m"},
		{"45s", 45 * time.Second, "45s"},
		{"1h30m", 90 * time.Minute, "1h30m"},
		{"1h 30m", 90 * time.Minute, "1h30m"},
		{"2d12h", 60 * time.Hour, "60h"},
	}
	for _, tc := range valid {
		got, ok := ParseDurationString(tc.raw)
		if !ok || got != tc.want {
			t.Fatalf("ParseDurationString(%q) = (%v, %v), want (%v, true)", tc.raw, got, ok, tc.want)
		}
		comp := FormatDurationCompact(got)
		if comp != tc.compact {
			t.Fatalf("FormatDurationCompact(%v) = %q, want %q", got, comp, tc.compact)
		}
		roundTrip, ok2 := ParseDurationString(comp)
		if !ok2 || roundTrip != got {
			t.Fatalf("round-trip failed for %q -> %q -> %v (ok=%v)", tc.raw, comp, roundTrip, ok2)
		}
	}

	invalid := []string{"", "0m", "-10m", "abc", "30", "1h30", "10x"}
	for _, raw := range invalid {
		if d, ok := ParseDurationString(raw); ok {
			t.Fatalf("expected ParseDurationString(%q) to fail, got %v", raw, d)
		}
	}
	if FormatDurationCompact(0) != "" || FormatDurationCompact(-time.Minute) != "" {
		t.Fatalf("expected empty compact duration for non-positive input")
	}
}

func TestStepTagAtomicMutationsAndWrapUnwrapRoundTrip(t *testing.T) {
	orig := `---
title: 原子变更测试
date: 2026-08-01
---

## 前置说明

保留这段正文一字不改。

<step id="s1" day="0" at="09:00" duration="30m" custom="keep-me">
### 细胞接种

- [ ] 步骤内容不能动
</step>

## 尾注

尾注也必须一字不改。
`
	day2 := 2
	updated, err := UpdateStepTagAttrsInSource(orig, "s1", StepTagAttrPatch{
		SetDay:      true,
		Day:         &day2,
		SetAt:       true,
		At:          "10:30",
		SetDuration: true,
		Duration:    "45m",
		SetMode:     true,
		Mode:        ActionWait,
	})
	if err != nil {
		t.Fatalf("UpdateStepTagAttrsInSource failed: %v", err)
	}
	if !strings.Contains(updated, "保留这段正文一字不改。") ||
		!strings.Contains(updated, "- [ ] 步骤内容不能动") ||
		!strings.Contains(updated, "尾注也必须一字不改。") ||
		!strings.Contains(updated, `custom="keep-me"`) {
		t.Fatalf("UpdateStepTagAttrsInSource clobbered untouched bytes or custom attr:\n%s", updated)
	}
	tree := ParseStepTree(updated, nil)
	s1 := tree.ByID["s1"]
	if s1 == nil || s1.DayOffset == nil || *s1.DayOffset != 2 || s1.FixedTimeHHMM != "10:30" ||
		s1.Duration != "45m" || s1.DurationMin != 45 || s1.Mode != ActionWait {
		t.Fatalf("unexpected updated step: %+v\nsrc:\n%s", s1, updated)
	}

	// SetStepStatusInSource on <step>
	completedSrc, err := SetStepStatusInSource(updated, "s1", StepCompleted)
	if err != nil {
		t.Fatalf("SetStepStatusInSource failed: %v", err)
	}
	if st := ParseStepTree(completedSrc, nil).ByID["s1"]; st == nil || st.Status != StepCompleted {
		t.Fatalf("expected StepCompleted, got %+v", st)
	}

	// AppendStepBlockInSource
	day3 := 3
	appended, err := AppendStepBlockInSource(completedSrc, "终点取材", "- [ ] 4% PFA 固定", StepTagAttrs{
		ID:       "s2",
		Day:      &day3,
		At:       "14:00",
		Duration: "2h",
		Mode:     ActionHandsOn,
	})
	if err != nil {
		t.Fatalf("AppendStepBlockInSource failed: %v", err)
	}
	tree2 := ParseStepTree(appended, nil)
	if len(tree2.Flat) != 2 || tree2.ByID["s2"] == nil || tree2.ByID["s2"].Title != "终点取材" || tree2.ByID["s2"].DurationMin != 120 {
		t.Fatalf("unexpected appended step tree: %+v\nsrc:\n%s", tree2.Flat, appended)
	}

	// WrapRangeAsStepInSource + UnwrapStepInSource exact byte-for-byte round-trip
	plainDoc := "---\ntitle: 纯白纸\n---\n\n## 背景\n\n### 铺板与细胞接种\n\n- [ ] 胰酶消化\n\n## 讨论\n"
	start := strings.Index(plainDoc, "### 铺板与细胞接种")
	end := strings.Index(plainDoc, "## 讨论")
	wrapped, err := WrapRangeAsStepInSource(plainDoc, start, end, StepTagAttrs{ID: "wrap-1", Duration: "30m"})
	if err != nil {
		t.Fatalf("WrapRangeAsStepInSource failed: %v", err)
	}
	wTree := ParseStepTree(wrapped, nil)
	if len(wTree.Flat) != 1 || wTree.Flat[0].ID != "wrap-1" || wTree.Flat[0].Title != "铺板与细胞接种" || wTree.Flat[0].DurationMin != 30 {
		t.Fatalf("wrapped step parse mismatch: %+v\nsrc:\n%s", wTree.Flat, wrapped)
	}
	unwrapped, err := UnwrapStepInSource(wrapped, "wrap-1")
	if err != nil {
		t.Fatalf("UnwrapStepInSource failed: %v", err)
	}
	if unwrapped != plainDoc {
		t.Fatalf("Wrap -> Unwrap did not round-trip byte-for-byte!\ngot:\n%q\nwant:\n%q", unwrapped, plainDoc)
	}

	// ToggleHeadingRoleCommentInSource promotes plain heading section -> <step> and demotes <step> -> plain heading
	toggledOn, err := ToggleHeadingRoleCommentInSource(plainDoc, start, true)
	if err != nil {
		t.Fatalf("ToggleHeadingRoleCommentInSource(true) failed: %v", err)
	}
	tTree := ParseStepTree(toggledOn, nil)
	if len(tTree.Flat) != 1 || !tTree.Flat[0].IsStepTag || tTree.Flat[0].Title != "铺板与细胞接种" {
		t.Fatalf("ToggleHeadingRoleCommentInSource(true) expected <step>, got %+v\nsrc:\n%s", tTree.Flat, toggledOn)
	}
	innerHeadingOff := strings.Index(toggledOn, "### 铺板与细胞接种")
	toggledOff, err := ToggleHeadingRoleCommentInSource(toggledOn, innerHeadingOff, false)
	if err != nil {
		t.Fatalf("ToggleHeadingRoleCommentInSource(false) failed: %v", err)
	}
	if toggledOff != plainDoc {
		t.Fatalf("Toggle on -> off did not restore exact plain Markdown!\ngot:\n%q\nwant:\n%q", toggledOff, plainDoc)
	}
}

func TestFrontmatterSchedulePatchAndProjectSchedule(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 8, 1, 8, 0, 0, 0, loc)

	// 1. PatchFrontmatterSchedule preserves custom keys & body bytes and parses Duration/StartTime.
	raw := "---\ntitle: Q3 小鼠创面实验\nauthor: 林晓\ntags:\n  - MRSA\n  - GPV\n---\n\n# Q3 小鼠创面实验\n\n正文内容。\n"
	patched := PatchFrontmatterSchedule(raw, ScheduleFrontmatterPatch{
		SetDate:      true,
		Date:         "2026-08-01",
		SetStartTime: true,
		StartTime:    "09:00",
		SetDuration:  true,
		Duration:     "14d",
	})
	if !strings.Contains(patched, "author: 林晓") || !strings.Contains(patched, "- MRSA") || !strings.HasSuffix(patched, "\n# Q3 小鼠创面实验\n\n正文内容。\n") {
		t.Fatalf("PatchFrontmatterSchedule clobbered custom frontmatter or body:\n%s", patched)
	}
	fm, _, ok := ScanFrontmatter(patched)
	if !ok || fm.ScheduledDate != "2026-08-01" || fm.StartTime != "09:00" || fm.Duration != "14d" {
		t.Fatalf("ScanFrontmatter mismatch after PatchFrontmatterSchedule: %+v", fm)
	}

	// Clearing start_time via SetFrontmatterSchedule("-") leaves date & duration intact.
	clearedST := SetFrontmatterSchedule(patched, "", "-", "")
	fm2, _, _ := ScanFrontmatter(clearedST)
	if fm2.ScheduledDate != "2026-08-01" || fm2.StartTime != "" || fm2.Duration != "14d" {
		t.Fatalf("expected only start_time cleared, got %+v\nsrc:\n%s", fm2, clearedST)
	}

	// 2. ProjectSchedule: StartTimeSet == false when no start_time, EndDateYMD = base + 14d.
	docUntimed, _ := Parse(clearedST + `
<step id="s1" duration="30m" mode="hands_on">
### 造模给药
</step>

<step id="s2" duration="2h" mode="wait">
### 术后苏醒观察
</step>
`)
	projUntimed := ProjectSchedule(docUntimed, nil, now)
	if projUntimed.StartTimeSet || projUntimed.HasExplicitStartTime {
		t.Fatalf("expected StartTimeSet=false when no start_time")
	}
	if projUntimed.DocDuration != "14d" || projUntimed.EndDateYMD != "2026-08-15" || projUntimed.SpanDays != 15 {
		t.Fatalf("expected EndDateYMD=2026-08-15 SpanDays=15, got end=%q span=%d", projUntimed.EndDateYMD, projUntimed.SpanDays)
	}
	if projUntimed.HandsOnSec != 1800 || projUntimed.TotalSpanSec != 9000 {
		t.Fatalf("CRITICAL wait exclusion failed: got HandsOnSec=%d TotalSpanSec=%d, want 1800/9000",
			projUntimed.HandsOnSec, projUntimed.TotalSpanSec)
	}
	if projUntimed.Steps[0].AtHHMM != "" || projUntimed.Steps[0].TimeConstraint != TimeUnscheduled {
		t.Fatalf("untimed step should have empty AtHHMM and TimeUnscheduled, got %+v", projUntimed.Steps[0])
	}
	if projUntimed.Steps[1].ActionKind != ActionWait || projUntimed.Steps[1].HandsOnSec != 0 || projUntimed.Steps[1].DurationSec != 7200 {
		t.Fatalf("wait step must have ActionWait and HandsOnSec=0, got %+v", projUntimed.Steps[1])
	}

	// 3. ProjectSchedule: EndDateYMD = max(base+14d, maxStepDate) + sequential cursor + 0s milestone!
	multiDocSrc := `---
title: 多天排程与顺序推演
date: 2026-08-01
start_time: "09:00"
duration: 14d
---

<step id="s1" duration="30m" mode="hands_on">
### 备料铺板
</step>

<step id="s2" duration="2h" mode="wait">
### 37°C 孵育
</step>

<step id="s3">
### 中期拍照里程碑（无时长）
</step>

<step id="s4" duration="15m" mode="hands_on">
### 快速换液
</step>

<step id="s5" at="14:00" duration="45m" mode="hands_on">
### 下午读数
</step>

<step id="s6" duration="15m" mode="hands_on">
### 整理数据
</step>

<step id="s7" day="20" at="10:00" duration="1h" mode="hands_on">
### D20 延长终点取材
</step>
`
	multiDoc, err := Parse(multiDocSrc)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	proj := ProjectSchedule(multiDoc, nil, now)
	if !proj.StartTimeSet {
		t.Fatalf("expected StartTimeSet=true")
	}
	// max(2026-08-01 + 14d = 2026-08-15, day 20 = 2026-08-21) == 2026-08-21, SpanDays == 21
	if proj.EndDateYMD != "2026-08-21" || proj.SpanDays != 21 {
		t.Fatalf("expected EndDateYMD=2026-08-21 SpanDays=21, got end=%q span=%d", proj.EndDateYMD, proj.SpanDays)
	}
	// HandsOnSec = 30m + 15m + 45m + 15m + 60m = 165m = 9900s (wait 2h EXCLUDED!)
	if proj.HandsOnSec != 9900 {
		t.Fatalf("expected HandsOnSec=9900 (wait excluded), got %d", proj.HandsOnSec)
	}
	// TotalSpanSec = 165m + 120m = 285m = 17100s
	if proj.TotalSpanSec != 17100 {
		t.Fatalf("expected TotalSpanSec=17100, got %d", proj.TotalSpanSec)
	}

	type wantStep struct {
		id          string
		dateYMD     string
		atHHMM      string
		hasDur      bool
		durMin      int
		durSec      int
		handsOnSec  int
		actionKind  ActionKind
	}
	wantSteps := []wantStep{
		{"s1", "2026-08-01", "09:00", true, 30, 1800, 1800, ActionHandsOn},
		{"s2", "2026-08-01", "09:30", true, 120, 7200, 0, ActionWait},
		{"s3", "2026-08-01", "11:30", false, 0, 0, 0, ActionHandsOn},
		{"s4", "2026-08-01", "11:30", true, 15, 900, 900, ActionHandsOn},
		{"s5", "2026-08-01", "14:00", true, 45, 2700, 2700, ActionHandsOn},
		{"s6", "2026-08-01", "14:45", true, 15, 900, 900, ActionHandsOn},
		{"s7", "2026-08-21", "10:00", true, 60, 3600, 3600, ActionHandsOn},
	}
	if len(proj.Steps) != len(wantSteps) {
		t.Fatalf("expected %d steps, got %d", len(wantSteps), len(proj.Steps))
	}
	for i, w := range wantSteps {
		got := proj.Steps[i]
		if got.StepID != w.id || got.DateYMD != w.dateYMD || got.AtHHMM != w.atHHMM ||
			got.HasDuration != w.hasDur || got.DurationMin != w.durMin || got.DurationSec != w.durSec ||
			got.HandsOnSec != w.handsOnSec || got.ActionKind != w.actionKind {
			t.Fatalf("step[%d] (%s) mismatch:\n got: date=%q at=%q hasDur=%v min=%d sec=%d handsOn=%d ak=%q\nwant: date=%q at=%q hasDur=%v min=%d sec=%d handsOn=%d ak=%q",
				i, got.StepID,
				got.DateYMD, got.AtHHMM, got.HasDuration, got.DurationMin, got.DurationSec, got.HandsOnSec, got.ActionKind,
				w.dateYMD, w.atHHMM, w.hasDur, w.durMin, w.durSec, w.handsOnSec, w.actionKind)
		}
	}

	// 4. Single-day doc without duration or multi-day steps -> SpanDays=1, EndDateYMD=BaseDateYMD.
	singleSrc := "---\ntitle: 单日实验\ndate: 2026-08-10\n---\n\n<step id=\"only\">\n### 测 OD\n</step>\n"
	singleDoc, _ := Parse(singleSrc)
	singleProj := ProjectSchedule(singleDoc, nil, now)
	if singleProj.SpanDays != 1 || singleProj.EndDateYMD != "2026-08-10" {
		t.Fatalf("single-day doc expected SpanDays=1 EndDateYMD=2026-08-10, got span=%d end=%q", singleProj.SpanDays, singleProj.EndDateYMD)
	}
}

func TestLegacyExplicitStepConstructsRemainCompatible(t *testing.T) {
	src := `---
title: 兼容旧格式测试
date: 2026-08-01
---

## 普通背景标题（不得被猜成步骤）

## 显式注释步骤 <!-- aster:step id=c1 day_offset=1 at=09:30 action=wait -->
- [ ] 检查显影

## 独立行注释步骤
<!-- aster:step id=c2 day_offset=2 -->
- [ ] 复测

#@ 传统井号步骤 {#leg1}
- [ ] 传统操作

` + "```asterlab\nid: mod-step-1\nkind: step\nschema: 1\ntitle: 传统 YAML 步骤\nday_offset: 3\nblocks: []\n```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if len(tree.Flat) != 4 {
		t.Fatalf("expected exactly 4 legacy explicit steps (0 plain headings), got %d: %+v", len(tree.Flat), tree.Flat)
	}
	if tree.Flat[0].ID != "c1" || tree.Flat[0].HeadingSyntax != "comment" || tree.Flat[0].ActionKind != ActionWait {
		t.Fatalf("unexpected c1: %+v", tree.Flat[0])
	}
	if tree.Flat[1].ID != "c2" || tree.Flat[1].HeadingSyntax != "comment" || tree.Flat[1].DayOffset == nil || *tree.Flat[1].DayOffset != 2 {
		t.Fatalf("unexpected c2: %+v", tree.Flat[1])
	}
	if tree.Flat[2].ID != "leg1" || tree.Flat[2].HeadingSyntax != "legacy" {
		t.Fatalf("unexpected leg1: %+v", tree.Flat[2])
	}
	if tree.Flat[3].ID != "mod-step-1" || tree.Flat[3].SourceKind != "module" {
		t.Fatalf("unexpected mod-step-1: %+v", tree.Flat[3])
	}
}
