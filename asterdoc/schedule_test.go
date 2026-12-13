package asterdoc

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestParamReactiveTimerAndStartedInstanceLock(t *testing.T) {
	src := `---
asterml: "2.1"
title: 参数联动计时测试
scheduled_date: "2026-12-07"
start_time: "09:00"
---

` + "```asterlab\n" +
		"kind: param_table\nid: pt1\nschema: 1\nrows:\n  - key: wait_h\n    label: 平衡时间\n    value: 24\n    unit: h\n  - key: mix_min\n    label: 混匀时间\n    value: 15\n    unit: min\n```\n\n" +
		"#@ 样本准备 {#t0}\n- [ ] 准备样本\n\n" +
		"#@ 未启动平衡 {wait}\n" +
		"```asterlab\n" +
		"kind: timer\nid: tm_unstarted\nschema: 1\nmode: window\nanchor: t0\noffset: \"@param.wait_h\"\nstatus: idle\n```\n\n" +
		"#@ 已启动混匀\n" +
		"```asterlab\n" +
		"kind: timer\nid: tm_started\nschema: 1\nmode: countdown\nduration:\n  value: 15\n  unit: min\n  ref: \"@param.mix_min\"\nstatus: running\nstarted_at: \"2026-12-07T09:10:00+08:00\"\n```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 7, 9, 30, 0, 0, loc)
	proj := ProjectSchedule(doc, nil, now)

	// Unstarted window timer reflects 24h; started timer reflects locked 15m (900s)
	if proj.Steps[1].DurationSec != 24*3600 {
		t.Fatalf("expected unstarted wait step DurationSec=86400, got %d", proj.Steps[1].DurationSec)
	}
	if proj.Steps[1].PlannedAt.Day() != 8 || proj.Steps[1].PlannedAt.Hour() != 9 {
		t.Fatalf("expected unstarted wait PlannedAt 2026-12-08 09:00, got %v", proj.Steps[1].PlannedAt)
	}
	if proj.Steps[2].DurationSec != 15*60 {
		t.Fatalf("expected started step DurationSec=900, got %d", proj.Steps[2].DurationSec)
	}

	// Mutate param_table: wait_h 24 -> 48, mix_min 15 -> 30
	mutated := strings.ReplaceAll(src, "value: 24", "value: 48")
	mutated = strings.ReplaceAll(mutated, "value: 15\n    unit: min", "value: 30\n    unit: min")
	doc2, err := Parse(mutated)
	if err != nil {
		t.Fatalf("Parse mutated failed: %v", err)
	}
	proj2 := ProjectSchedule(doc2, nil, now)

	// Unstarted timer & dependent schedule MUST update to 48h (Dec 9 09:00)
	if proj2.Steps[1].DurationSec != 48*3600 {
		t.Fatalf("expected unstarted timer to update to 48h (172800s), got %d", proj2.Steps[1].DurationSec)
	}
	if proj2.Steps[1].PlannedAt.Day() != 9 || proj2.Steps[1].PlannedAt.Hour() != 9 {
		t.Fatalf("expected unstarted PlannedAt 2026-12-09 09:00, got %v", proj2.Steps[1].PlannedAt)
	}
	// Already-started timer MUST stay locked at 15 min (900s), NOT jump to 30 min!
	if proj2.Steps[2].DurationSec != 15*60 {
		t.Fatalf("started timer instance was silently mutated! got %ds, want 900s", proj2.Steps[2].DurationSec)
	}
}

func TestForecastPropagationPreservesPlannedAt(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	// Planned Monday 09:00; T0 actually started Monday 11:00 (2h late).
	src := `---
asterml: "2.1"
title: 跨天延迟预测测试
scheduled_date: "2026-12-07"
start_time: "09:00"
---

#@ 样本准备 {#t0}
- [x] 样本制备完成
` + "```asterlab\n" +
		"kind: timer\nid: tm_prep\nschema: 1\nmode: countdown\nanchor: t0\nduration:\n  value: 10\n  unit: min\nstatus: completed\nstarted_at: \"2026-12-07T11:00:00+08:00\"\ncompleted_at: \"2026-12-07T11:10:00+08:00\"\n```\n\n" +
		"#@ 材料平衡 {wait after=t0+24h}\n" +
		"静置平衡 24 h。\n\n" +
		"#@ 仪器检测 {after=t0+24h}\n" +
		"- [ ] 上机检测\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, loc)
	proj := ProjectSchedule(doc, nil, now)

	detect := proj.Steps[2]
	if detect.PlannedAt.Day() != 8 || detect.PlannedAt.Hour() != 9 {
		t.Fatalf("PlannedAt must stay original Tuesday 09:00, got %v", detect.PlannedAt)
	}
	if detect.ForecastAt.Day() != 8 || detect.ForecastAt.Hour() != 11 {
		t.Fatalf("ForecastAt must shift +2h to Tuesday 11:00, got %v", detect.ForecastAt)
	}
}

func TestTimerExpiryDoesNotAutoCompleteStep(t *testing.T) {
	src := `---
asterml: "2.1"
title: 计时到期不自动完成步骤
scheduled_date: "2026-12-07"
---

#@ 孵育步骤
` + "```asterlab\n" +
		"kind: timer\nid: tm1\nschema: 1\nmode: countdown\nduration:\n  value: 5\n  unit: min\nstatus: completed\nstarted_at: \"2026-12-07T09:00:00+08:00\"\ncompleted_at: \"2026-12-07T09:05:00+08:00\"\n```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	proj := ProjectSchedule(doc, nil, time.Now())
	if len(proj.Steps) != 1 {
		t.Fatalf("expected 1 step, got %d", len(proj.Steps))
	}
	if proj.Steps[0].Status == StepCompleted {
		t.Fatalf("expired/completed timer must NEVER auto-complete step status")
	}
	if proj.Steps[0].Status != StepInProgress {
		t.Fatalf("expected step status in_progress after timer ran, got %q", proj.Steps[0].Status)
	}
}

func TestPureTextStepScheduleAndCompletion(t *testing.T) {
	src := `---
asterml: "2.1"
title: 纯文字步骤测试
scheduled_date: "2026-12-07"
start_time: "14:00"
---

#@ 整理实验数据 {window=14:00-16:00}

整理本次测量结果，检查原始文件。
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 7, 14, 15, 0, 0, loc)
	proj := ProjectSchedule(doc, nil, now)
	st := proj.Steps[0]
	if st.ActionKind != ActionActive {
		t.Fatalf("window step with prose should be ActionActive, got %q", st.ActionKind)
	}
	if st.TimeConstraint != TimeWindow || st.PlannedAt.Hour() != 14 || st.WindowEnd.Hour() != 16 {
		t.Fatalf("expected TimeWindow 14:00-16:00, got %+v", st)
	}
	if st.Status != StepPending {
		t.Fatalf("expected initial pending status, got %q", st.Status)
	}

	updated, err := SetStepStatusInSource(src, st.StepID, StepCompleted)
	if err != nil {
		t.Fatalf("SetStepStatusInSource failed: %v", err)
	}
	doc2, _ := Parse(updated)
	proj2 := ProjectSchedule(doc2, nil, now)
	if proj2.Steps[0].Status != StepCompleted {
		t.Fatalf("expected StepCompleted after SetStepStatusInSource, got %q\nsrc:\n%s", proj2.Steps[0].Status, updated)
	}
}

func TestSelectResumeStepHumanFirstAndPreviewReschedule(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	src := `---
asterml: "2.1"
title: 人工优先落点与改期预览
scheduled_date: "2026-12-07"
start_time: "09:00"
---

#@ 准备 {#t0}
- [x] 准备完毕
` + "```asterlab\n" +
		"kind: timer\nid: tm_done\nschema: 1\nmode: countdown\nduration:\n  value: 5\n  unit: min\nstatus: completed\nstarted_at: \"2026-12-07T09:05:00+08:00\"\n```\n\n" +
		"#@ 长周期平衡 {wait after=t0+48h}\n" +
		"```asterlab\n" +
		"kind: timer\nid: tm_wait\nschema: 1\nmode: window\nanchor: t0\noffset:\n  value: 48\n  unit: h\nstatus: running\nstarted_at: \"2026-12-07T09:10:00+08:00\"\n```\n\n" +
		"#@ 今日仪器检测 {at=14:00}\n" +
		"- [ ] 今日必须人工检测\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 13, 50, 0, 0, loc)
	proj := ProjectSchedule(doc, nil, now)

	// Mark step 1 explicitly completed so step 2 (running wait) vs step 3 (due human action) compete.
	src2, _ := SetStepStatusInSource(src, proj.Steps[0].StepID, StepCompleted)
	doc2, _ := Parse(src2)
	proj2 := ProjectSchedule(doc2, nil, now)

	resume := SelectResumeStep(proj2, now)
	if resume == nil || resume.Title != "今日仪器检测" {
		t.Fatalf("SelectResumeStep should prioritize human-actionable step over passive running wait timer, got %+v", resume)
	}

	// PreviewReschedule to 2026-12-08 10:00: step 3 shifts, step 1 ActualAt stays Dec 7 09:05!
	prev := PreviewReschedule(doc2, nil, "2026-12-08", "10:00", now)
	if prev.Steps[0].ActualAt.Day() != 7 || prev.Steps[0].ActualAt.Hour() != 9 {
		t.Fatalf("PreviewReschedule must NOT alter already-recorded ActualAt, got %v", prev.Steps[0].ActualAt)
	}
	if prev.Steps[2].PlannedAt.Day() != 8 || prev.Steps[2].PlannedAt.Hour() != 14 {
		t.Fatalf("expected step 3 PlannedAt date to shift to Dec 8 14:00, got %v", prev.Steps[2].PlannedAt)
	}
}

func BenchmarkSciGraphAndProjectSchedule(b *testing.B) {
	makeDoc := func(nSteps int) string {
		var sb strings.Builder
		sb.WriteString("---\nasterml: \"2.1\"\ntitle: Benchmark\nscheduled_date: \"2026-12-07\"\nstart_time: \"09:00\"\n---\n\n")
		sb.WriteString("```asterlab\nkind: param_table\nid: pt1\nschema: 1\nrows:\n  - key: wait_h\n    label: 等待\n    value: 24\n    unit: h\n```\n\n")
		for i := 1; i <= nSteps; i++ {
			if i == 1 {
				sb.WriteString("#@ 步骤 1 {#t0}\n- [ ] 操作 1\n\n")
			} else {
				sb.WriteString(fmt.Sprintf("#@ 步骤 %d {after=t0+%dh}\n- [ ] 操作 %d\n> [!obs] 10:00 · 记录 %d\n\n", i, i, i, i))
			}
		}
		return sb.String()
	}

	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	for _, n := range []int{2, 4, 12} {
		src := makeDoc(n)
		b.Run(fmt.Sprintf("steps_%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				doc, err := Parse(src)
				if err != nil {
					b.Fatal(err)
				}
				g := BuildSciGraph(doc)
				_ = ProjectSchedule(doc, g, now)
			}
		})
	}
}

func TestAppendStepObservationInSourcePreservesProse(t *testing.T) {
	src := "---\nasterml: \"2.1\"\ntitle: 观察测试\n---\n\n#@ 步骤一\n- [ ] 原始操作 A\n\n#@ 步骤二\n纯文字操作说明。\n"
	ts := time.Date(2026, 12, 7, 10, 42, 0, 0, time.Local)
	s1, err := AppendStepObservationInSource(src, "step-1", "observation", "溶液轻微浑浊", ts)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := AppendStepObservationInSource(s1, "step-2", "deviation", "温度偏高 0.5°C", ts.Add(15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s2, "- [ ] 原始操作 A") || !strings.Contains(s2, "纯文字操作说明。") {
		t.Fatalf("original prose/checklist modified:\n%s", s2)
	}
	doc, err := Parse(s2)
	if err != nil {
		t.Fatal(err)
	}
	proj := ProjectSchedule(doc, nil, ts)
	if len(proj.Observations) != 2 {
		t.Fatalf("expected 2 observations, got %+v", proj.Observations)
	}
	if proj.Observations[0].StepID != "step-1" || proj.Observations[0].Kind != "observation" || proj.Observations[0].Content != "溶液轻微浑浊" {
		t.Fatalf("obs[0] mismatch: %+v", proj.Observations[0])
	}
	if proj.Observations[1].StepID != "step-2" || proj.Observations[1].Kind != "deviation" || proj.Observations[1].Content != "温度偏高 0.5°C" {
		t.Fatalf("obs[1] mismatch: %+v", proj.Observations[1])
	}
}

func TestWindowTimerNotMisclassifiedAsPassiveWait(t *testing.T) {
	src := `---
asterml: "2.1"
title: 窗口与等待正交测试
scheduled_date: "2026-12-03"
start_time: "09:00"
---

#@ 孵育后检测 {#step_win window=14:00-16:00}
` + "```asterlab\n" + `id: tm-win
kind: timer
schema: 1
mode: window
title: 检测窗口
anchor: t0
offset:
  value: 5
  unit: h
status: running
started_at: "2026-12-03T09:00:00Z"
` + "```\n\n" + `#@ 静置平衡 {#step_wait wait}
` + "```asterlab\n" + `id: tm-wait
kind: timer
schema: 1
mode: countdown
title: 静置 1h
duration:
  value: 1
  unit: h
status: running
started_at: "2026-12-03T09:00:00Z"
` + "```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	proj := ProjectSchedule(doc, nil, time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local))
	if proj.Steps[0].ActionKind != ActionActive || proj.Steps[0].TimeConstraint != TimeWindow {
		t.Fatalf("expected window step to be ActionActive+TimeWindow, got %+v", proj.Steps[0])
	}
	if proj.Steps[1].ActionKind != ActionWait {
		t.Fatalf("expected explicit wait step to be ActionWait, got %+v", proj.Steps[1])
	}
	if len(proj.ActiveTimers) != 2 || proj.ActiveTimers[0].ActionKind != ActionActive || proj.ActiveTimers[1].ActionKind != ActionWait {
		t.Fatalf("expected window timer ActionActive and wait timer ActionWait, got %+v", proj.ActiveTimers)
	}
}

func TestMultiHopForwardRefTransitiveForecastAndCycleSafety(t *testing.T) {
	src := `---
asterml: "2.1"
title: 多级依赖与环检测测试
scheduled_date: "2026-12-03"
start_time: "08:00"
---

#@ 前向引用步骤 {#step_fwd after=mid+2h}
- [ ] 需要等待 mid 之后 2h

#@ 中继步骤 {#mid after=t0+1h}
` + "```asterlab\n" + `id: tm-mid
kind: timer
schema: 1
mode: countdown
title: 中继
duration:
  value: 30
  unit: min
started_at: "2026-12-03T01:30:00Z"
` + "```\n\n" + `#@ 首步 {#t0}
- [ ] 初始操作

#@ 环路 A {#cyc_a after=cyc_b+1h}
#@ 环路 B {#cyc_b after=cyc_a+1h}
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	proj := ProjectSchedule(doc, nil, time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local))
	if proj.Steps[0].PlannedAt.Hour() != 11 {
		t.Fatalf("expected forward-ref step PlannedAt at 11:00 (08:00+1h+2h), got %v", proj.Steps[0].PlannedAt)
	}
	expectedForecast := proj.Steps[1].ActualAt.Add(2 * time.Hour)
	if !proj.Steps[0].ForecastAt.Equal(expectedForecast) {
		t.Fatalf("expected transitive ForecastAt=%v, got %v", expectedForecast, proj.Steps[0].ForecastAt)
	}
	if !proj.Steps[3].CyclicDependency || !proj.Steps[4].CyclicDependency {
		t.Fatalf("expected cyclic steps to be flagged CyclicDependency=true, got %+v / %+v", proj.Steps[3], proj.Steps[4])
	}
}

func TestRealTimerLifecycleStartPauseParamMutateResumeComplete(t *testing.T) {
	src := `---
asterml: "2.1"
title: Timer 生命周期测试
scheduled_date: "2026-12-03"
start_time: "09:00"
---

` + "```asterlab\n" + `id: p-blk
kind: param_table
schema: 1
rows:
  - key: mix_min
    label: 混匀时间
    value: 30
    unit: min
` + "```\n\n" + `#@ 混匀与静置 {#step_mix}
- [ ] 准备混匀

` + "```asterlab\n" + `id: tm-mix
kind: timer
schema: 1
mode: countdown
title: 混匀计时
duration:
  value: 10
  unit: min
  ref: "@param.mix_min"
` + "```\n"

	t0 := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	s1, err := ApplyTimerActionInSource(src, "step_mix", "tm-mix", "start", t0)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	s2, err := ApplyTimerActionInSource(s1, "step_mix", "tm-mix", "pause", t0.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("pause: %v", err)
	}
	// Mutate @param.mix_min from 30 -> 60 after timer already started+paused
	s3 := strings.Replace(s2, "value: 30", "value: 60", 1)
	s4, err := ApplyTimerActionInSource(s3, "step_mix", "tm-mix", "start", t0.Add(6*time.Minute))
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	doc4, err := Parse(s4)
	if err != nil {
		t.Fatal(err)
	}
	proj4 := ProjectSchedule(doc4, nil, t0.Add(7*time.Minute))
	if len(proj4.ActiveTimers) != 1 || proj4.ActiveTimers[0].PlannedSec != 1800 || !proj4.ActiveTimers[0].Locked || proj4.ActiveTimers[0].ElapsedSec != 300 {
		t.Fatalf("expected started/paused/resumed timer locked to 1800s with elapsed=300s, got %+v", proj4.ActiveTimers)
	}

	s5, err := ApplyTimerActionInSource(s4, "step_mix", "tm-mix", "complete", t0.Add(31*time.Minute))
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	doc5, _ := Parse(s5)
	proj5 := ProjectSchedule(doc5, nil, t0.Add(31*time.Minute))
	if proj5.Steps[0].Status == StepCompleted {
		t.Fatalf("timer completion must NEVER auto-complete owning step")
	}
}

func TestBuildPlanVsActualReviewDistinguishesMissingRenamedAddedDeleted(t *testing.T) {
	origSrc := `---
asterml: "2.1"
title: 计划对照测试
scheduled_date: "2026-12-03"
start_time: "09:00"
---

#@ 原步骤一 {#s1}
- [ ] A

#@ 被删除的步骤 {#s2 after=t0+2h}
- [ ] B
`
	curSrc := `---
asterml: "2.1"
title: 计划对照测试
scheduled_date: "2026-12-04"
start_time: "10:00"
stage: "in_progress"
plan_snapshot: "deadbeef"
---

#@ 改名后的步骤一 {#s1}
- [x] A

#@ 执行中新增步骤 {#s3}
- [ ] C
`
	origDoc, _ := Parse(origSrc)
	curDoc, _ := Parse(curSrc)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.Local)

	// 1. Missing snapshot -> NEVER falls back to current plan
	missRev := BuildPlanVsActualReview(curDoc, nil, "deadbeef", now)
	if missRev.SnapshotState != PlanSnapshotMissing || !missRev.OriginalPlannedStart.IsZero() {
		t.Fatalf("expected PlanSnapshotMissing with zero OriginalPlannedStart, got %+v", missRev)
	}

	// 2. Locked snapshot -> tracks renamed, added, deleted steps accurately
	lockedRev := BuildPlanVsActualReview(curDoc, origDoc, "deadbeef", now)
	if lockedRev.SnapshotState != PlanSnapshotLocked || lockedRev.OriginalPlannedStart.Day() != 3 || lockedRev.CurrentPlannedStart.Day() != 4 {
		t.Fatalf("expected locked baseline 12-03 vs current 12-04, got %+v", lockedRev)
	}
	if len(lockedRev.Steps) != 3 {
		t.Fatalf("expected 3 comparison rows (renamed + added + deleted), got %+v", lockedRev.Steps)
	}
	if !lockedRev.Steps[0].Renamed || lockedRev.Steps[0].OriginalTitle != "原步骤一" {
		t.Fatalf("expected s1 flagged Renamed, got %+v", lockedRev.Steps[0])
	}
	if !lockedRev.Steps[1].AddedAfterFreeze {
		t.Fatalf("expected s3 flagged AddedAfterFreeze, got %+v", lockedRev.Steps[1])
	}
	if !lockedRev.Steps[2].DeletedFromCurrent || lockedRev.Steps[2].StepID != "s2" {
		t.Fatalf("expected s2 flagged DeletedFromCurrent, got %+v", lockedRev.Steps[2])
	}
}

func TestPrepareRepeatExperimentStripsAllExecutionArtifacts(t *testing.T) {
	completedSrc := `---
asterml: "2.1"
title: 已完成实验
scheduled_date: "2026-12-01"
stage: "completed"
plan_snapshot: "abc123"
---

#@ 步骤一 {#s1 status=completed}
- [x] 勾选操作

> [!obs] 12-01 10:00 · 现场观察应被清除

` + "```asterlab\n" + `id: tm-1
kind: timer
schema: 1
mode: countdown
status: completed
started_at: "2026-12-01T09:00:00Z"
completed_at: "2026-12-01T09:30:00Z"
elapsed_sec: 1800
duration:
  value: 30
  unit: min
` + "```\n\n" + "```asterlab\n" + `id: dt-1
kind: data_table
schema: 1
title: 读数表
columns:
  - key: val
    label: 值
    value_kind: number
rows:
  - val: 1.23
` + "```\n"

	rep, err := PrepareRepeatExperiment(completedSrc, "重复实验 2", "2026-12-10", "2026/orig")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rep, "plan_snapshot") || strings.Contains(rep, "现场观察应被清除") || strings.Contains(rep, "- [x]") || strings.Contains(rep, "status=completed") || strings.Contains(rep, "1.23") {
		t.Fatalf("repeat experiment leaked execution artifacts:\n%s", rep)
	}
	fm, _, _ := ScanFrontmatter(rep)
	if fm.Stage != "planned" || fm.ScheduledDate != "2026-12-10" || fm.RepeatOf != "2026/orig" {
		t.Fatalf("unexpected repeat frontmatter: %+v", fm)
	}
	doc, err := Parse(rep)
	if err != nil {
		t.Fatal(err)
	}
	proj := ProjectSchedule(doc, nil, time.Now())
	if len(proj.Observations) != 0 || len(proj.ActiveTimers) != 0 || proj.Steps[0].Status != StepPending {
		t.Fatalf("expected clean pending projection after repeat, got %+v", proj)
	}
}

func TestProjectScheduleDistinguishesCompletedActualPlannedAndUntimedDateOnly(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, loc)

	// 1. Untimed date-only step (scheduled_date without start_time) stays TimeUnscheduled.
	untimedSrc := "---\nasterml: \"2.1\"\ntitle: 无时刻日期实验\nscheduled_date: \"2026-12-07\"\n---\n\n#@ 细胞传代 {#s1}\n- [ ] 传代\n"
	untimedDoc, err := Parse(untimedSrc)
	if err != nil {
		t.Fatal(err)
	}
	untimedProj := ProjectSchedule(untimedDoc, nil, now)
	if untimedProj.Steps[0].TimeConstraint != TimeUnscheduled {
		t.Fatalf("expected untimed date-only step TimeConstraint=TimeUnscheduled, got %q", untimedProj.Steps[0].TimeConstraint)
	}

	// 2. CompletedAt vs ActualAt (started) vs PlannedAt are tracked distinctly.
	multiDaySrc := "---\nasterml: \"2.1\"\ntitle: 跨天执行完成\nscheduled_date: \"2026-12-05\"\nstart_time: \"09:00\"\n---\n\n" +
		"#@ 过夜孵育 {#s1 status=completed actual_at=2026-12-06T10:00:00+08:00 completed_at=2026-12-07T14:30:00+08:00}\n" +
		"- [x] 完成\n\n" +
		"#@ 未完计时步骤 {#s2}\n" +
		"```asterlab\nkind: timer\nid: tm2\nschema: 1\nmode: countdown\nstatus: completed\nduration:\n  value: 10\n  unit: min\nstarted_at: \"2026-12-06T11:00:00+08:00\"\ncompleted_at: \"2026-12-06T11:10:00+08:00\"\n```\n"
	multiDoc, err := Parse(multiDaySrc)
	if err != nil {
		t.Fatal(err)
	}
	multiProj := ProjectSchedule(multiDoc, nil, now)
	s1 := multiProj.Steps[0]
	if s1.PlannedAt.Day() != 5 || s1.ActualAt.Day() != 6 || s1.CompletedAt.Day() != 7 {
		t.Fatalf("expected PlannedAt=Dec5, ActualAt=Dec6, CompletedAt=Dec7, got planned=%v actual=%v completed=%v",
			s1.PlannedAt, s1.ActualAt, s1.CompletedAt)
	}
	s2 := multiProj.Steps[1]
	if s2.Status != StepInProgress || !s2.CompletedAt.IsZero() {
		t.Fatalf("timer completion must not set step CompletedAt when step status != completed: status=%q completedAt=%v",
			s2.Status, s2.CompletedAt)
	}
}
