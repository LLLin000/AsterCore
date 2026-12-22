package asterdoc

import (
	"testing"
	"time"
)

func TestRound1A_CompileSciGraphFlattensNestedStepBlocks(t *testing.T) {
	src := `---
title: Nested Step Blocks SciGraph
scheduled_date: "2026-12-10"
start_time: "09:00"
---

` + "```asterlab" + `
id: step-1
kind: step
schema: 1
title: 铺板与加药
anchor: t0
blocks:
  - id: gt-nested
    kind: group_table
    schema: 1
    rows:
      - {id: ctrl, name: Control, role: control, independent_n: 3, technical_repeats: 2}
      - {id: drug, name: Drug, role: treatment, independent_n: 3, technical_repeats: 2}
  - id: p-nested
    kind: plate
    schema: 1
    format: 24
    groups:
      ctrl: [A1, A2, A3, B1, B2, B3]
      drug: [A4, A5, A6, B4, B5, B6]
    samples:
      A1: s1
      A2: s1
      A3: s2
      B1: s2
      B2: s3
      B3: s3
      A4: d1
      A5: d1
      A6: d2
      B4: d2
      B5: d3
      B6: d3
  - id: calc-nested
    kind: calculator
    schema: 1
    title: VEGF 母液稀释
    mode: formula
    rows:
      - {key: stock_conc, label: VEGF 母液, value: 100, unit: ug/mL}
  - id: dt-alloc-nested
    kind: data_table
    schema: 1
    title: 样本分配矩阵
    columns:
      - {key: sample_id, label: 样本, value_kind: text}
      - {key: assay_wb, label: WB, value_kind: categorical}
    rows:
      - {sample_id: s1, assay_wb: "yes"}
    schema_id: allocation_matrix
  - id: tm-nested
    kind: timer
    schema: 1
    title: 孵育计时
    mode: countdown
    action: wait
    duration: {value: 30, unit: min}
    status: completed
    started_at: "2026-12-10T09:15:00+08:00"
    completed_at: "2026-12-10T09:45:00+08:00"
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	g := BuildSciGraph(doc)

	// Step module must remain in g.Modules alongside flattened children.
	foundStep := false
	for _, mn := range g.Modules {
		if mn.Kind == "step" && mn.ID == "step-1" {
			foundStep = true
		}
	}
	if !foundStep {
		t.Fatalf("expected parent step module in g.Modules, got %+v", g.Modules)
	}
	if len(g.Containers) != 1 || g.Containers[0].ID != "p-nested" || g.Containers[0].SampleWells != 12 {
		t.Fatalf("expected nested plate p-nested with 12 sample wells, got %+v", g.Containers)
	}
	if len(g.Groups) != 2 {
		t.Fatalf("expected 2 nested groups, got %+v", g.Groups)
	}
	if len(g.Units) != 12 {
		t.Fatalf("expected 12 compiled SciUnits from nested plate+group_table, got %d", len(g.Units))
	}
	if len(g.Reagents) == 0 || g.Reagents[0].Name != "VEGF" {
		t.Fatalf("expected nested calculator reagent VEGF, got %+v", g.Reagents)
	}
	if len(g.Allocations) != 1 || g.Allocations[0].ModuleID != "dt-alloc-nested" {
		t.Fatalf("expected 1 nested allocation matrix, got %+v", g.Allocations)
	}
	if len(g.Anchors) != 1 || g.Anchors[0].ID != "t0" || g.Anchors[0].RecordedAt.IsZero() {
		t.Fatalf("expected nested timer to stamp step anchor t0 RecordedAt, got %+v", g.Anchors)
	}
	// Check nested module ByteOffset preserves parent step's start (> 0).
	if g.Containers[0].ByteOffset <= 0 {
		t.Fatalf("expected nested container ByteOffset > 0 from parent step, got %d", g.Containers[0].ByteOffset)
	}
}

func TestRound1A_TimerBudgetWaitAndScheduleCalendar(t *testing.T) {
	// 1. countdown with explicit action: wait -> handsOn=0, span=1800
	h, sp, open := timerBudgetSec(map[string]any{
		"kind":     "timer",
		"mode":     "countdown",
		"action":   "wait",
		"duration": map[string]any{"value": 30, "unit": "min"},
	})
	if h != 0 || sp != 1800 || open {
		t.Fatalf("countdown wait got (%d,%d,%v), want (0,1800,false)", h, sp, open)
	}

	// 2. stopwatch with explicit action: wait -> handsOn=0, span=600
	h, sp, open = timerBudgetSec(map[string]any{
		"kind":     "timer",
		"mode":     "stopwatch",
		"action":   "wait",
		"duration": map[string]any{"value": 10, "unit": "min"},
	})
	if h != 0 || sp != 600 || open {
		t.Fatalf("stopwatch wait got (%d,%d,%v), want (0,600,false)", h, sp, open)
	}

	// 3. cycle with mixed active and wait phases (2 rounds)
	h, sp, open = timerBudgetSec(map[string]any{
		"kind":   "timer",
		"mode":   "cycle",
		"rounds": 2,
		"phases": []any{
			map[string]any{"name": "操作", "action": "active", "duration": map[string]any{"value": 5, "unit": "min"}},
			map[string]any{"name": "静置", "action": "wait", "duration": map[string]any{"value": 15, "unit": "min"}},
		},
	})
	if h != 600 || sp != 2400 || open {
		t.Fatalf("cycle mixed got (%d,%d,%v), want (600,2400,false)", h, sp, open)
	}

	// 4. cycle with parent action: wait -> handsOn=0
	h, sp, open = timerBudgetSec(map[string]any{
		"kind":   "timer",
		"mode":   "cycle",
		"action": "wait",
		"rounds": 2,
		"phases": []any{
			map[string]any{"name": "静置", "duration": map[string]any{"value": 10, "unit": "min"}},
		},
	})
	if h != 0 || sp != 1200 || open {
		t.Fatalf("cycle wait got (%d,%d,%v), want (0,1200,false)", h, sp, open)
	}

	// 5. schedule_calendar sums explicit event durations for handsOn, NOT 14 days!
	cal := DefaultScheduleCalendarModel() // 60+45+90+120 = 315 min, D0..D14
	calData := cal.ToBlockMap("tm-cal")
	h, sp, open = timerBudgetSec(calData)
	wantHandsOn := (60 + 45 + 90 + 120) * 60
	wantSpan := 14*86400 + 120*60
	if h != wantHandsOn || sp != wantSpan || open {
		t.Fatalf("schedule_calendar got (%d,%d,%v), want (%d,%d,false)", h, sp, open, wantHandsOn, wantSpan)
	}

	// 5b. empty schedule_calendar events -> handsOn=0, span=TotalDays*86400
	emptyCal := map[string]any{
		"kind":            "timer",
		"mode":            "window",
		"schedule_window": "schedule_calendar",
		"offset":          map[string]any{"value": 7, "unit": "d"},
		"phases":          []any{},
	}
	h, sp, open = timerBudgetSec(emptyCal)
	if h != 0 || sp != 7*86400 || open {
		t.Fatalf("empty schedule_calendar got (%d,%d,%v), want (0,%d,false)", h, sp, open, 7*86400)
	}

	// 6. resolveTimerBudget with action: wait + @param.*
	src := `---
title: Param Wait Timer
---
` + "```asterlab\n" + `id: pt-1
kind: param_table
schema: 1
rows:
  - {key: incub_min, label: 孵育, value: 45, unit: min}
` + "```\n```asterlab\n" + `id: tm-wait
kind: timer
schema: 1
mode: countdown
action: wait
duration: "@param.incub_min"
status: idle
` + "```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	h, sp, open, pRef, locked := resolveTimerBudget(doc, doc.Modules[1].Data)
	if h != 0 || sp != 2700 || open || pRef != "incub_min" || locked {
		t.Fatalf("resolveTimerBudget wait+@param got (%d,%d,%v,%q,%v), want (0,2700,false,\"incub_min\",false)", h, sp, open, pRef, locked)
	}
	// Also verify ComputeBudgetSummary propagates it.
	budget := ComputeBudgetSummary(doc)
	if budget.HandsOnSec != 0 || budget.TotalSpanSec != 2700 {
		t.Fatalf("ComputeBudgetSummary got handsOn=%d span=%d, want 0/2700", budget.HandsOnSec, budget.TotalSpanSec)
	}
}

func TestRound1A_MultiDayProjectionMultiTimerAndScheduleCalendar(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, loc)
	src := `---
asterml: "2.1"
title: 跨天与多计时测试
scheduled_date: "2026-12-01"
start_time: "09:00"
---

#@ 双计时步骤 {#s1}
` + "```asterlab\n" + `id: tm-a
kind: timer
schema: 1
mode: countdown
action: active
duration: {value: 60, unit: min}
` + "```\n```asterlab\n" + `id: tm-b
kind: timer
schema: 1
mode: countdown
action: active
duration: {value: 75, unit: min}
` + "```\n" + `
#@ 标题偏移步骤 {#d3 day=3 at=14:30}
- [ ] 第 3 天取样

` + "```asterlab\n" + `id: step-yaml-d5
kind: step
schema: 1
title: YAML 偏移步骤
day_offset: 5
anchor: d5
time_of_day: "10:15"
action: wait
blocks:
  - id: tm-cal-1
    kind: timer
    schema: 1
    title: 纵向给药日程
    mode: window
    anchor: D0
    offset: {value: 4, unit: d}
    schedule_window: schedule_calendar
    phases:
      - name: 给药
        duration: {value: 30, unit: min}
        event_id: ev-dose
        day_offset: 0
        time_of_day: "09:00"
        recurrence_days: 2
        status: done
      - name: 终点取材
        duration: {value: 60, unit: min}
        event_id: ev-end
        day_offset: 4
        time_of_day: "16:00"
        status: skipped
` + "```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	proj := ProjectSchedule(doc, nil, now)

	// 1. Multi-timer step sums sequential non-window timers: 60m + 75m = 135m (8100s) for both DurationSec & HandsOnSec.
	s1 := proj.Steps[0]
	if s1.DurationSec != 8100 || s1.HandsOnSec != 8100 {
		t.Fatalf("multi-timer step expected dur=8100 handsOn=8100, got dur=%d handsOn=%d", s1.DurationSec, s1.HandsOnSec)
	}

	// 2. Heading day=3 at=14:30 -> Dec 4 14:30, TimeFixed, DayOffset=3.
	sD3 := proj.Steps[1]
	if sD3.DayOffset == nil || *sD3.DayOffset != 3 {
		t.Fatalf("expected heading step DayOffset=3, got %v", sD3.DayOffset)
	}
	if sD3.TimeConstraint != TimeFixed || sD3.PlannedAt.Day() != 4 || sD3.PlannedAt.Hour() != 14 || sD3.PlannedAt.Minute() != 30 {
		t.Fatalf("expected Dec 4 14:30 TimeFixed, got tc=%s planned=%v", sD3.TimeConstraint, sD3.PlannedAt)
	}

	// 3. YAML step day_offset=5, time_of_day="10:15", action: wait, and schedule_calendar must NOT add 4d to its HandsOnSec!
	sD5 := proj.Steps[2]
	if sD5.DayOffset == nil || *sD5.DayOffset != 5 {
		t.Fatalf("expected YAML step DayOffset=5, got %v", sD5.DayOffset)
	}
	if sD5.ActionKind != ActionWait || sD5.TimeConstraint != TimeFixed || sD5.PlannedAt.Day() != 6 || sD5.PlannedAt.Hour() != 10 || sD5.PlannedAt.Minute() != 15 {
		t.Fatalf("expected YAML step Dec 6 10:15 ActionWait TimeFixed, got %+v", sD5)
	}
	if sD5.HandsOnSec != 0 || sD5.DurationSec != 0 {
		t.Fatalf("schedule_calendar must NOT leak into parent step HandsOnSec/DurationSec, got handsOn=%d dur=%d", sD5.HandsOnSec, sD5.DurationSec)
	}

	// 4. schedule_calendar events projected with recurrences: D0, D2, D4 for ev-dose + D4 for ev-end = 4 steps.
	byID := map[string]ScheduledStep{}
	for _, st := range proj.Steps {
		byID[st.StepID] = st
	}
	ev0, ok0 := byID["tm-cal-1:ev-dose"]
	ev2, ok2 := byID["tm-cal-1:ev-dose:d2"]
	ev4, ok4 := byID["tm-cal-1:ev-dose:d4"]
	evEnd, okEnd := byID["tm-cal-1:ev-end"]
	if !ok0 || !ok2 || !ok4 || !okEnd {
		t.Fatalf("missing projected calendar steps: got %+v", proj.Steps[3:])
	}
	if ev0.PlannedAt.Day() != 1 || ev0.Status != StepCompleted || ev0.HandsOnSec != 1800 {
		t.Fatalf("unexpected ev0: %+v", ev0)
	}
	if ev2.PlannedAt.Day() != 3 || ev2.Title != "D2 · 给药" || ev2.DayOffset == nil || *ev2.DayOffset != 2 {
		t.Fatalf("unexpected ev2: %+v", ev2)
	}
	if ev4.PlannedAt.Day() != 5 || ev4.Title != "D4 · 给药" {
		t.Fatalf("unexpected ev4: %+v", ev4)
	}
	if evEnd.PlannedAt.Day() != 5 || evEnd.Status != StepSkipped || evEnd.PlannedAt.Hour() != 16 || evEnd.HandsOnSec != 3600 {
		t.Fatalf("unexpected evEnd: %+v", evEnd)
	}
}

func TestRound1A_MultiContainerAndEdgePBSScoping(t *testing.T) {
	src := `---
title: Multi Container and Edge PBS
---
` + "```asterlab\n" + `id: gt-mc
kind: group_table
schema: 1
rows:
  - {id: ctrl, name: Control, role: control, independent_n: 2, technical_repeats: 2}
  - {id: drug, name: Drug, role: treatment, independent_n: 2, technical_repeats: 2}
  - {id: moat, name: Edge PBS, role: edge_pbs, independent_n: 0}
  - {id: misc, name: Spacer, role: other, independent_n: 0}
` + "```\n```asterlab\n" + `id: p-wb
kind: plate
schema: 1
format: 24
sample_linkage: shared_units
groups:
  ctrl: [A1, A2, A3, A4]
  drug: [B1, B2, B3, B4]
  moat: [C1, C2]
  misc: [D1]
roles:
  C1: edge_pbs
  C2: edge_pbs
  D1: edge_pbs
samples:
  A1: c1
  A2: c1
  A3: c2
  A4: c2
  B1: d1
  B2: d1
  B3: d2
  B4: d2
` + "```\n```asterlab\n" + `id: p-elisa
kind: plate
schema: 1
format: 96
sample_linkage: shared_units
groups:
  ctrl: [A1, A2, A3, A4]
  drug: [B1, B2, B3, B4]
samples:
  A1: c1
  A2: c1
  A3: c2
  A4: c2
  B1: d1
  B2: d1
  B3: d2
  B4: d2
` + "```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	// Each container individually matches independent_n=2 * technical_repeats=2 = 4 wells!
	// Previously summing across p-wb + p-elisa produced 8 != 4 false warnings.
	if warns := CrossModuleWarnings(doc); len(warns) != 0 {
		t.Fatalf("expected 0 CrossModuleWarnings when each container matches n*tech, got %v", warns)
	}
	diags := DiagnoseDocument(doc, nil)
	for _, d := range diags {
		if d.Code == "SCI-01" || d.Code == "SCI-UNIT-01" || d.Code == "SCI-UNIT-02" || d.Code == "SCI-UNIT-04" {
			t.Fatalf("unexpected sample-unit/SCI-01 diagnostic for valid multi-container + edge_pbs doc: %+v", d)
		}
	}
}

func TestWave2_BudgetNoDoubleCount_Units_AndTechnicalControlIndependence(t *testing.T) {
	src := `---
title: Wave2 Multi-Day Organoid & Technical Control Regression
---
` + "```asterlab\n" + `id: exp-w2
kind: experiment
schema: 1
title: Wave2 Regression
experimental_unit: 独立小鼠 (n=2/组)
` + "```\n```asterlab\n" + `id: mat-std
kind: material
schema: 1
name: pNP Standard
role: standard
concentration: {value: 1, unit: mM}
source: lab_imported
` + "```\n```asterlab\n" + `id: mat-cfu
kind: material
schema: 1
name: S. aureus ATCC 25923
role: reagent
concentration: {value: 1000000, unit: "CFU/mL"}
source: lab_imported
` + "```\n```asterlab\n" + `id: gt-w2
kind: group_table
schema: 1
rows:
  - {id: g_ctrl, name: Ctrl, role: control, independent_n: 2, technical_repeats: 1}
  - {id: g_treat, name: Treat, role: treatment, independent_n: 2, technical_repeats: 1}
  - {id: g_nopri, name: No-Primary, role: negative_control, independent_n: 1, technical_repeats: 1}
` + "```\n```asterlab\n" + `id: rack-w2
kind: plate
schema: 1
format: 5
topology: rack_1d
groups:
  g_ctrl: ["1", "2"]
  g_treat: ["3", "4"]
  g_nopri: ["5"]
samples:
  "1": M-C1
  "2": M-C2
  "3": M-T1
  "4": M-T2
roles:
  "1": sample
  "2": sample
  "3": sample
  "4": sample
  "5": negative_control
` + "```\n```asterlab\n" + `id: pt-w2-units
kind: param_table
schema: 1
rows:
  - {key: area, label: Electrode Area, value: 0.196, unit: cm2}
  - {key: freq, label: EIS Start, value: 100, unit: kHz}
  - {key: load, label: Catalyst Loading, value: 2, unit: "mol%"}
  - {key: rate, label: Initial Velocity, value: 0.045, unit: "OD/min"}
  - {key: press, label: Modulus, value: 1.2, unit: MPa}
` + "```\n```asterlab\n" + `id: st-w2-cal
kind: step
schema: 1
title: Campaign Calendar
blocks:
  - id: tm-cal
    kind: timer
    schema: 1
    mode: window
    anchor: D0
    offset: {value: 10, unit: d}
    schedule_window: schedule_calendar
    phases:
      - {event_id: e0, name: D0 Embed, day_offset: 0, time_of_day: "09:00", duration: {value: 90, unit: min}, event_kind: dosing}
      - {event_id: e1, name: D0-D10 Culture Wait, day_offset: 0, time_of_day: "10:30", duration: {value: 1440, unit: min}, event_kind: wait, action: wait}
      - {event_id: e2, name: D10 Endpoint, day_offset: 10, time_of_day: "10:00", duration: {value: 60, unit: min}, event_kind: endpoint}
` + "```\n```asterlab\n" + `id: st-w2-step
kind: step
schema: 1
title: Culture Wait & Bench
blocks:
  - id: tm-bench
    kind: timer
    schema: 1
    mode: countdown
    duration: {value: 120, unit: min}
  - id: tm-wait
    kind: timer
    schema: 1
    mode: countdown
    action: wait
    duration: {value: 240, unit: h}
` + "```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// 1. Budget must NOT double-count schedule_calendar (10d + 60m = 867600s) + step timers (240h + 120m = 871200s)!
	budget := ComputeBudgetSummary(doc)
	wantHandsOn := 9000   // max(calHandsOn=90+60=150m=9000s, stepHandsOn=120m=7200s); wait event (1440m) excluded!
	wantSpan := 871200    // max(stepSpan=871200, calSpan=867600), NOT sum (1738800)!
	if budget.HandsOnSec != wantHandsOn {
		t.Fatalf("HandsOnSec = %d, want %d (must exclude wait phase & avoid double-counting)", budget.HandsOnSec, wantHandsOn)
	}
	if budget.TotalSpanSec != wantSpan {
		t.Fatalf("TotalSpanSec = %d, want %d (must use max(stepSpan, calSpan), not sum)", budget.TotalSpanSec, wantSpan)
	}

	// 2. Technical negative_control slot without sample_id must NOT wipe confirmed biological n=4 to unknown/0.
	g := BuildSciGraph(doc)
	if g.ExperimentalUnitIndependence != "confirmed" || g.IndependentN != 4 || !g.IndependentNKnown {
		t.Fatalf("SciGraph independence = %q, n=%d known=%v; want confirmed, n=4, true",
			g.ExperimentalUnitIndependence, g.IndependentN, g.IndependentNKnown)
	}

	// 3. DisplayUnit typography for new units.
	if got := DisplayUnit("mF/cm2"); got != "mF/cm²" {
		t.Fatalf("DisplayUnit(mF/cm2) = %q, want mF/cm²", got)
	}
	if got := DisplayUnit("1/s"); got != "s⁻¹" {
		t.Fatalf("DisplayUnit(1/s) = %q, want s⁻¹", got)
	}
}
