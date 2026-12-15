package asterdoc

import (
	"math"
	"testing"
	"time"
)

func TestProportionalTimelineRoundTripCrossDayOvertimeAndRecovery(t *testing.T) {
	base := time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC)
	runStarted := base.Add(60 * time.Minute)
	// Suppose the 12 h overnight incubation started at 17:00 UTC and we recover at 07:30 UTC next day (14.5 h elapsed)
	nowRecover := runStarted.Add(14*time.Hour + 30*time.Minute)

	model := ProportionalTimelineModel{
		Title:           "双标 IF 染色比例时间线",
		BaseStartRFC333: base.Format(time.RFC3339),
		Intervals: []TimelineInterval{
			{ID: "iv-fix", Label: "固定与通透", Lane: "前处理", ActionKind: "hands_on", OffsetMin: 0, DurationMin: 30},
			{ID: "iv-block", Label: "封闭", Lane: "主流程", ActionKind: "wait", OffsetMin: 30, DurationMin: 30},
			{ID: "iv-p1", Label: "一抗过夜孵育", Lane: "主流程", ActionKind: "wait", OffsetMin: 60, DurationMin: 720, WindowMinMin: 600, WindowMaxMin: 840, Status: "running", StartedAt: runStarted.Format(time.RFC3339), AccumulatedSec: 0},
			{ID: "iv-wash", Label: "PBS 洗片", Lane: "主流程", ActionKind: "hands_on", OffsetMin: 780, DurationMin: 15},
			{ID: "iv-sec", Label: "二抗室温避光", Lane: "并行通道", ActionKind: "wait", OffsetMin: 795, DurationMin: 60},
			{ID: "iv-dapi", Label: "DAPI 核染", Lane: "并行通道", ActionKind: "hands_on", OffsetMin: 855, DurationMin: 5},
		},
	}

	raw := SerializeProportionalTimelineToTimer("tm-if", "双标 IF 染色比例时间线", model)
	// Verify spec validation against timer@1!
	if err := specValidator("timer")(raw); err != nil {
		t.Fatalf("SerializeProportionalTimelineToTimer failed timer@1 spec validation: %v", err)
	}
	if !IsProportionalTimelineTimer(raw) {
		t.Fatal("expected IsProportionalTimelineTimer=true")
	}

	parsed := ParseProportionalTimelineFromTimer(raw, nowRecover)
	if math.Abs(parsed.TotalSpanMin-860) > 1e-6 {
		t.Fatalf("TotalSpanMin = %v, want 860", parsed.TotalSpanMin)
	}
	if math.Abs(parsed.HandsOnMin-50) > 1e-6 || math.Abs(parsed.WaitMin-810) > 1e-6 {
		t.Fatalf("HandsOnMin=%v WaitMin=%v, want 50 / 810", parsed.HandsOnMin, parsed.WaitMin)
	}
	if len(parsed.CrossDayMarks) != 1 || parsed.CrossDayMarks[0].DayIndex != 2 {
		t.Fatalf("expected 1 cross-day midnight mark (Day 2), got %+v", parsed.CrossDayMarks)
	}
	if len(parsed.Lanes) != 3 {
		t.Fatalf("expected 3 lanes, got %v", parsed.Lanes)
	}

	// Short steps (<9% width) must retain exact proportional WidthFrac AND request external callout labels!
	dapi := parsed.Intervals[5]
	if !dapi.NeedsExternalLabel || math.Abs(dapi.WidthFrac-(5.0/860.0)) > 1e-6 {
		t.Fatalf("expected DAPI NeedsExternalLabel=true and proportional WidthFrac=%v, got %+v", 5.0/860.0, dapi)
	}

	// Running timer recovery + overtime detection (14.5 h = 870 min > 840 min max window -> +30 min overtime)
	p1 := parsed.Intervals[2]
	if p1.LiveElapsedSec != 14*3600+30*60 {
		t.Fatalf("LiveElapsedSec = %d, want %d", p1.LiveElapsedSec, 14*3600+30*60)
	}
	if !parsed.HasOvertime || p1.WindowStatus != "overtime" || math.Abs(p1.OvertimeMin-30) > 0.1 {
		t.Fatalf("expected +30 min overtime alert, got HasOvertime=%v p1=%+v diags=%+v", parsed.HasOvertime, p1, parsed.Diagnostics)
	}
}
