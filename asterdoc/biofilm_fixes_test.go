package asterdoc

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestMicroscopyUnitsAndParamTableDisplayResilience(t *testing.T) {
	// Standard microscopy/SEM/imaging units must be recognized with exact dimensions.
	cases := []struct {
		unit string
		dim  string
	}{
		{"kV", "electric_potential"},
		{"mA", "electric_current"},
		{"W", "power"},
		{"mW", "power"},
		{"mW/cm2", "irradiance"},
		{"px", "pixels"},
		{"um/px", "comp:L^1*px^-1"},
	}
	for _, tc := range cases {
		spec, ok := unitFor(tc.unit)
		if !ok {
			t.Fatalf("unitFor(%q) not recognized", tc.unit)
		}
		if spec.Dimension != tc.dim {
			t.Fatalf("unitFor(%q).Dimension = %q, want %q", tc.unit, spec.Dimension, tc.dim)
		}
	}

	// Conversion checks for kV <-> V and W <-> mW.
	v, err := quantityIn(map[string]any{"value": 5, "unit": "kV"}, "V")
	if err != nil || math.Abs(v-5000) > 1e-9 {
		t.Fatalf("5 kV -> V = (%v, %v), want 5000", v, err)
	}
	mw, err := quantityIn(map[string]any{"value": 2, "unit": "W"}, "mW")
	if err != nil || math.Abs(mw-2000) > 1e-9 {
		t.Fatalf("2 W -> mW = (%v, %v), want 2000", mw, err)
	}

	// param_table with px, kV, and non-UCUM display units ("视野", "倍") must NOT abort Parse.
	src := `---
asterml: "2.1"
id: test-imaging-units
---
` + "```asterlab\n" + `id: pt-optics
kind: param_table
schema: 1
title: "CLSM / SEM 参数"
rows:
  - {key: eht, label: "加速电压", value: 5.0, unit: "kV"}
  - {key: laser, label: "激光功率", value: 2.5, unit: "mW"}
  - {key: res, label: "分辨率", value: 1024, unit: "px"}
  - {key: pinhole, label: "针孔", value: 1.0, unit: "AU"}
  - {key: fields, label: "视野数", value: 3, unit: "视野"}
  - {key: mag, label: "倍率", value: 63, unit: "倍"}
` + "```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed on param_table with imaging/display units: %v", err)
	}
	diags := DiagnoseDocument(doc, BuildSciGraph(doc))
	foundFields := false
	foundMag := false
	for _, d := range diags {
		if d.Code == "PARAM_DISPLAY_UNIT" && d.Severity == SeverityAdvisory {
			if strings.Contains(d.Evidence, "视野") {
				foundFields = true
			}
			if strings.Contains(d.Evidence, "倍") {
				foundMag = true
			}
		}
	}
	if !foundFields || !foundMag {
		t.Fatalf("expected PARAM_DISPLAY_UNIT advisory diagnostics for 视野 and 倍, got %+v", diags)
	}

	// Strict dimensional checks must remain enforced on typed quantities.
	if err := validateQuantity(map[string]any{"value": 3, "unit": "视野"}, "time"); err == nil {
		t.Fatal("expected validateQuantity to reject non-UCUM display unit 视野")
	}
	if err := validateQuantity(map[string]any{"value": 5, "unit": "kV"}, "volume"); err == nil {
		t.Fatal("expected validateQuantity to reject kV for volume dimension")
	}
}

func TestDataTableColumnValueKindDefault(t *testing.T) {
	validSrc := `---
asterml: "2.1"
id: test-dt-default
---
` + "```asterlab\n" + `id: dt-default-kind
kind: data_table
schema: 1
title: "省略 value_kind"
columns:
  - {key: sample_id, label: "样本 ID"}
  - {key: remark, label: "备注", value_kind: ""}
  - {key: thickness, label: "厚度", value_kind: number, unit: um}
rows:
  - {sample_id: "S1", remark: "ok", thickness: 12.5}
` + "```\n"

	doc, err := Parse(validSrc)
	if err != nil {
		t.Fatalf("expected omitted/empty value_kind to default to text, got: %v", err)
	}
	cols, _ := doc.Modules[0].Data["columns"].([]any)
	for i := 0; i < 2; i++ {
		cm, _ := cols[i].(map[string]any)
		if got := textValue(cm, "value_kind"); got != "text" {
			t.Fatalf("column %d value_kind = %q, want \"text\"", i, got)
		}
	}

	bogusSrc := strings.Replace(validSrc, `value_kind: ""`, `value_kind: bogus`, 1)
	if _, err := Parse(bogusSrc); err == nil || !strings.Contains(err.Error(), `invalid value_kind "bogus"`) {
		t.Fatalf("expected explicit bogus value_kind to be rejected, got: %v", err)
	}
}

func TestCalculatorEscapedUnderscoreIntegration(t *testing.T) {
	src := `---
asterml: "2.1"
id: test-calc-underscore
---
` + "```asterlab\n" + `id: calc-biofilm
kind: calculator
schema: 1
title: "接种与染料配制"
mode: formula
rows:
  - {key: N_total, label: "孔数", kind: input, value: 24, unit: ""}
  - {key: V_well, label: "单孔体积", kind: input, value: 1, unit: mL}
  - {key: V_seed_tot, label: "工作菌液总量", kind: formula, formula: 'N_{total} \times V_{well} \times 1.2', unit: mL}
  - {key: V_dye_well, label: "单孔染料", kind: input, value: 300, unit: uL}
  - {key: V_dye_tot, label: "染料总体积", kind: formula, formula: 'V_{seed\_tot} \times 100 + V_{dye\_well}', unit: uL}
` + "```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed on LaTeX escaped underscore calculator: %v", err)
	}
	res := EvalCalculator(doc, doc.Modules[0].Data)
	if res.Err != nil {
		t.Fatalf("EvalCalculator failed: %v", res.Err)
	}
	if len(res.Rows) != 5 {
		t.Fatalf("expected 5 rows, got %d", len(res.Rows))
	}
	if math.Abs(res.Rows[2].Amount-28.8) > 1e-6 {
		t.Fatalf("V_seed_tot = %v, want 28.8", res.Rows[2].Amount)
	}
	if math.Abs(res.Rows[4].Amount-3180) > 1e-6 {
		t.Fatalf("V_dye_tot = %v, want 3180", res.Rows[4].Amount)
	}
}

func TestParseResilientIsolatesTopLevelAndInlineErrors(t *testing.T) {
	src := `---
asterml: "2.1"
id: test-resilient
---
` + "```asterlab\n" + `id: mat-ok
kind: material
schema: 1
name: "TSB"
role: buffer
source: lab_imported
` + "```\n\n" + "```asterlab\n" + `id: mat-broken
kind: material
schema: 1
name: ""
role: reagent
source: lab_imported
` + "```\n\n" + "```asterlab\n" + `id: step-mixed
kind: step
schema: 1
title: "混合步骤"
blocks:
  - kind: prose
    id: prose-ok
    schema: 1
    body: "valid prose"
  - kind: data_table
    id: dt-bad
    schema: 1
    columns:
      - {key: x, label: "X", value_kind: bogus}
  - kind: timer
    id: tm-ok
    schema: 1
    title: "Valid Timer"
    mode: countdown
    action: active
    duration: {value: 15, unit: min}
` + "```\n\n" + "```asterlab\n" + `id: mat-ok
kind: material
schema: 1
name: "DUP"
role: reagent
source: lab_imported
` + "```\n"

	// Strict Parse must still error.
	if _, err := Parse(src); err == nil {
		t.Fatal("expected strict Parse to return error on malformed document")
	}

	// Resilient Parse must keep mat-ok + step-mixed (with prose-ok & tm-ok) and isolate 3 errors.
	doc, errs := ParseResilient(src)
	if doc == nil {
		t.Fatal("expected non-nil Document from ParseResilient")
	}
	if len(doc.BlockErrors) != len(errs) || len(errs) != 3 {
		t.Fatalf("expected 3 BlockParseErrors (mat-broken, dt-bad, dup mat-ok), got %d: %+v", len(errs), errs)
	}
	if len(doc.Modules) != 2 {
		t.Fatalf("expected 2 valid top-level modules, got %d: %+v", len(doc.Modules), doc.Modules)
	}
	if doc.Modules[0].ID != "mat-ok" || doc.Modules[1].ID != "step-mixed" {
		t.Fatalf("unexpected retained modules: %s, %s", doc.Modules[0].ID, doc.Modules[1].ID)
	}
	stepBlocks := mapSlice(doc.Modules[1].Data["blocks"])
	if len(stepBlocks) != 2 {
		t.Fatalf("expected 2 valid inline blocks retained in step-mixed, got %d", len(stepBlocks))
	}
	if textValue(stepBlocks[0], "id") != "prose-ok" || textValue(stepBlocks[1], "id") != "tm-ok" {
		t.Fatalf("unexpected retained inline blocks: %+v", stepBlocks)
	}
	if errs[0].ID != "mat-broken" || errs[0].Kind != "material" || errs[0].Line <= 0 || errs[0].End <= errs[0].Start {
		t.Fatalf("expected rich metadata on first BlockParseError, got %+v", errs[0])
	}
	if errs[1].ID != "dt-bad" || errs[1].Kind != "data_table" {
		t.Fatalf("expected inline BlockParseError for dt-bad, got %+v", errs[1])
	}

	// Unclosed trailing fence must also be isolated cleanly without losing valid preceding blocks.
	unclosedSrc := "```asterlab\nid: mat-1\nkind: material\nschema: 1\nname: OK\nrole: reagent\nsource: lab_imported\n```\n\n```asterlab\nid: mat-unclosed\nkind: material\nschema: 1\n"
	uDoc, uErrs := ParseResilient(unclosedSrc)
	if len(uDoc.Modules) != 1 || uDoc.Modules[0].ID != "mat-1" {
		t.Fatalf("expected mat-1 preserved before unclosed fence, got %+v", uDoc.Modules)
	}
	if len(uErrs) != 1 || uErrs[0].ID != "mat-unclosed" {
		t.Fatalf("expected 1 unclosed fence error, got %+v", uErrs)
	}
}

func TestBiofilmScheduleAndTimelineNightWarnings(t *testing.T) {
	src := `---
asterml: "2.1"
id: proto-biofilm-timeline-test
scheduled_date: "2026-12-23"
start_time: "09:00"
---
` + "```asterlab\n" + `id: step-03-d2-treat
kind: step
schema: 1
day_offset: 2
time_of_day: "09:00"
title: "3. Day 2 上午 · 6 h 抗菌干预"
blocks:
  - kind: timer
    id: tm-d2-treat-wait
    schema: 1
    title: "抗菌液作用窗口（6 h）"
    mode: countdown
    action: wait
    duration: {value: 6, unit: h}
  - kind: timer
    id: tm-d2-etoh-pos
    schema: 1
    title: "70% 乙醇处理（30 min）"
    mode: countdown
    action: active
    duration: {value: 30, unit: min}
` + "```\n\n" + "```asterlab\n" + `id: step-04-d2-clsm
kind: step
schema: 1
day_offset: 2
time_of_day: "15:30"
title: "4. Day 2 下午 · CLSM 染色"
blocks:
  - kind: timer
    id: tm-clsm-stain
    schema: 1
    title: "室温锡纸严密避光染色（15 min）"
    mode: countdown
    action: active
    duration: {value: 15, unit: min}
` + "```\n\n" + "```asterlab\n" + `id: step-05-d2-sem-fix
kind: step
schema: 1
day_offset: 2
time_of_day: "15:30"
title: "5. Day 2 下午 · SEM 2.5% 戊二醛过夜固定"
blocks:
  - kind: subflow
    id: sf-d2-sem-fix
    schema: 1
    title: "固定步骤"
    items:
      - {id: sf-1, title: "加戊二醛", duration: "10 min", check: true}
  - kind: timer
    id: tm-sem-fix-overnight
    schema: 1
    title: "2.5% 戊二醛 4°C 过夜固定（16 h）"
    mode: countdown
    action: wait
    duration: {value: 16, unit: h}
` + "```\n\n" + "```asterlab\n" + `id: step-06-pure-wait
kind: step
schema: 1
day_offset: 2
time_of_day: "16:00"
title: "6. 纯静置等待"
blocks:
  - kind: timer
    id: tm-pure-wait
    schema: 1
    title: "静置过夜（16 h）"
    mode: countdown
    action: wait
    duration: {value: 16, unit: h}
` + "```\n\n" + "```asterlab\n" + `id: step-07-hands-on-night
kind: step
schema: 1
day_offset: 3
time_of_day: "23:00"
action: hands_on
title: "7. 夜间人工操作"
blocks:
  - kind: timer
    id: tm-night-active
    schema: 1
    title: "夜间手动拍摄"
    mode: countdown
    action: hands_on
    duration: {value: 30, unit: min}
` + "```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local)
	proj := ProjectSchedule(doc, nil, now)
	if len(proj.Steps) != 5 {
		t.Fatalf("expected 5 projected steps, got %d", len(proj.Steps))
	}

	// Step 4 MUST honor day_offset: 2, time_of_day: "15:30" (NOT 09:30!).
	s4 := proj.Steps[1]
	if s4.StepID != "step-04-d2-clsm" || s4.PlannedAt.Day() != 25 || s4.PlannedAt.Hour() != 15 || s4.PlannedAt.Minute() != 30 {
		t.Fatalf("step-04 PlannedAt = %v, want 2026-12-25 15:30", s4.PlannedAt)
	}

	// Pure wait step (no action items, only action: wait timer) MUST be ActionWait.
	s6 := proj.Steps[3]
	if s6.ActionKind != ActionWait {
		t.Fatalf("pure wait step ActionKind = %q, want %q", s6.ActionKind, ActionWait)
	}

	// hands_on alias MUST map to ActionActive.
	s7 := proj.Steps[4]
	if s7.ActionKind != ActionActive {
		t.Fatalf("hands_on step ActionKind = %q, want %q", s7.ActionKind, ActionActive)
	}

	// Proportional timeline MUST mark both 16h overnight fixations as wait with 0 night warnings,
	// anchor step-04 at Day 2 15:30 (3270 min), and ONLY flag step-07 (23:00 active)!
	tl := BuildProportionalTimelineFromDoc(doc, now)
	if tl.NightWarningCount != 1 {
		t.Fatalf("NightWarningCount = %d, want 1 (only step-07 at 23:00); intervals=%+v", tl.NightWarningCount, tl.Intervals)
	}
	byID := map[string]TimelineInterval{}
	for _, iv := range tl.Intervals {
		byID[iv.ID] = iv
	}
	if math.Abs(byID["step-04-d2-clsm"].OffsetMin-3270) > 1e-6 {
		t.Fatalf("step-04 OffsetMin = %v, want 3270 (Day 2 15:30)", byID["step-04-d2-clsm"].OffsetMin)
	}
	if byID["step-05-d2-sem-fix"].ActionKind != "wait" || byID["step-05-d2-sem-fix"].NightWarning {
		t.Fatalf("step-05 overnight fixation should be wait with NightWarning=false, got %+v", byID["step-05-d2-sem-fix"])
	}
	if byID["step-06-pure-wait"].ActionKind != "wait" || byID["step-06-pure-wait"].NightWarning {
		t.Fatalf("step-06 pure wait should be wait with NightWarning=false, got %+v", byID["step-06-pure-wait"])
	}
	if !byID["step-07-hands-on-night"].NightWarning {
		t.Fatalf("step-07 hands-on 23:00 task must trigger NightWarning=true, got %+v", byID["step-07-hands-on-night"])
	}
}

func TestScheduleCalendarWaitEventActionKind(t *testing.T) {
	src := `---
asterml: "2.1"
id: test-cal-wait
scheduled_date: "2026-12-23"
start_time: "09:00"
---
` + "```asterlab\n" + `id: tm-cal
kind: timer
schema: 1
mode: window
anchor: D0
offset: {value: 2, unit: d}
schedule_window: schedule_calendar
phases:
  - {event_id: ev-wait, name: "过夜固定", day_offset: 0, time_of_day: "15:30", duration: {value: 960, unit: min}, event_kind: wait, action: wait, status: planned}
  - {event_id: ev-act, name: "上机拍摄", day_offset: 1, time_of_day: "10:00", duration: {value: 60, unit: min}, event_kind: endpoint, action: active, status: planned}
` + "```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	proj := ProjectSchedule(doc, nil, time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local))
	if len(proj.Steps) != 2 {
		t.Fatalf("expected 2 calendar steps, got %d", len(proj.Steps))
	}
	if proj.Steps[0].ActionKind != ActionWait || proj.Steps[0].HandsOnSec != 0 {
		t.Fatalf("calendar wait event got %+v, want ActionWait with HandsOnSec=0", proj.Steps[0])
	}
	if proj.Steps[1].ActionKind != ActionActive || proj.Steps[1].HandsOnSec != 3600 {
		t.Fatalf("calendar active event got %+v, want ActionActive with HandsOnSec=3600", proj.Steps[1])
	}
}
