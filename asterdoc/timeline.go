package asterdoc

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// TimelineInterval represents one proportional step/phase on the SC-21 timeline.
type TimelineInterval struct {
	ID                  string   `json:"id"`
	Label               string   `json:"label"`
	Lane                string   `json:"lane,omitempty"`
	ActionKind          string   `json:"actionKind,omitempty"` // "hands_on" | "wait"
	OffsetMin           float64  `json:"offsetMin"`
	DurationMin         float64  `json:"durationMin"`
	WindowMinMin        float64  `json:"windowMinMin,omitempty"`
	WindowMaxMin        float64  `json:"windowMaxMin,omitempty"`
	Status              string   `json:"status,omitempty"` // "idle" | "running" | "paused" | "completed"
	StartedAt           string   `json:"startedAt,omitempty"`
	CompletedAt         string   `json:"completedAt,omitempty"`
	ActualMin           *float64 `json:"actualMin,omitempty"`
	AccumulatedSec      int      `json:"accumulatedSec,omitempty"`
	Note                string   `json:"note,omitempty"`
	StartFrac           float64  `json:"startFrac,omitempty"`
	EndFrac             float64  `json:"endFrac,omitempty"`
	WidthFrac           float64  `json:"widthFrac,omitempty"`
	NeedsExternalLabel  bool     `json:"needsExternalLabel,omitempty"`
	LiveElapsedSec      int      `json:"liveElapsedSec,omitempty"`
	OvertimeMin         float64  `json:"overtimeMin,omitempty"`
	WindowStatus        string   `json:"windowStatus,omitempty"` // "within_window" | "under_min" | "overtime"
	NightWarning        bool     `json:"nightWarning,omitempty"`
}

// NightWindowStartMin / NightWindowEndMin define the default overnight warning band
// (22:00–07:00) for hands-on (active) tasks. Passive "wait" spans never warn.
const (
	NightWindowStartMin = 22 * 60
	NightWindowEndMin   = 7 * 60
)

// IsNightWorkMinute reports whether minute-of-day falls inside the night-work band (22:00–07:00).
func IsNightWorkMinute(minOfDay int) bool {
	m := ((minOfDay % 1440) + 1440) % 1440
	return m >= NightWindowStartMin || m < NightWindowEndMin
}

// IntervalHasNightWorkWarning reports whether a timeline interval should raise a night-work
// warning. ONLY hands-on/active tasks overlapping night hours (22:00–07:00) warn; passive
// "wait" intervals (e.g. overnight 4°C fixation or incubation) always return false.
func IntervalHasNightWorkWarning(actionKind string, startOffsetMin, durationMin float64, baseStart time.Time) bool {
	if strings.EqualFold(strings.TrimSpace(actionKind), "wait") || durationMin <= 0 || baseStart.IsZero() {
		return false
	}
	startT := baseStart.Add(time.Duration(startOffsetMin * float64(time.Minute)))
	endT := startT.Add(time.Duration(durationMin * float64(time.Minute)))
	startMinOfDay := startT.Hour()*60 + startT.Minute()
	endMinOfDay := endT.Hour()*60 + endT.Minute()
	if IsNightWorkMinute(startMinOfDay) {
		return true
	}
	if durationMin >= 1440 {
		return true
	}
	// Check interior / end crossing into night window (e.g. 21:30–22:30 or 18:00–08:00).
	if endT.After(startT) {
		if IsNightWorkMinute(endMinOfDay - 1) {
			return true
		}
		// Walk day-level night starts between startT and endT (bounded).
		d := time.Date(startT.Year(), startT.Month(), startT.Day(), NightWindowStartMin/60, NightWindowStartMin%60, 0, 0, startT.Location())
		if d.Before(startT) {
			d = d.AddDate(0, 0, 1)
		}
		if d.Before(endT) {
			return true
		}
	}
	return false
}

// TimelineCrossDayMark marks a midnight day boundary crossed by the timeline.
type TimelineCrossDayMark struct {
	DayIndex  int     `json:"dayIndex"`
	OffsetMin float64 `json:"offsetMin"`
	Frac      float64 `json:"frac"`
	Label     string  `json:"label"`
}

// TimelineDiagnostic reports invalid durations, window inversions, or overtime alerts.
type TimelineDiagnostic struct {
	Code       string `json:"code"`
	Severity   string `json:"severity"` // "error" | "warning" | "info"
	IntervalID string `json:"intervalID,omitempty"`
	Message    string `json:"message"`
}

// ProportionalTimelineModel is the canonical SC-21 proportional interval timeline model.
type ProportionalTimelineModel struct {
	Title           string                 `json:"title"`
	BaseStartRFC333 string                 `json:"baseStartRFC3339,omitempty"`
	Intervals       []TimelineInterval     `json:"intervals,omitempty"`
	Lanes           []string               `json:"lanes,omitempty"`
	TotalSpanMin    float64                `json:"totalSpanMin"`
	HandsOnMin      float64                `json:"handsOnMin"`
	WaitMin         float64                `json:"waitMin"`
	ActualTotalMin  float64                `json:"actualTotalMin,omitempty"`
	HasOvertime       bool                   `json:"hasOvertime,omitempty"`
	NightWarningCount int                    `json:"nightWarningCount,omitempty"`
	CrossDayMarks     []TimelineCrossDayMark `json:"crossDayMarks,omitempty"`
	Diagnostics       []TimelineDiagnostic   `json:"diagnostics,omitempty"`
}

// IsProportionalTimelineTimer reports whether a timer@1 module encodes an SC-21 proportional timeline.
func IsProportionalTimelineTimer(data map[string]any) bool {
	if data == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(textValue(data, "schedule_window")), "proportional_timeline") {
		return true
	}
	if !strings.EqualFold(strings.TrimSpace(textValue(data, "mode")), "cycle") {
		return false
	}
	for _, ph := range mapSlice(data["phases"]) {
		if _, hasOff := ph["offset_min"]; hasOff {
			return true
		}
		if strings.TrimSpace(textValue(ph, "lane")) != "" {
			return true
		}
	}
	return false
}

// RecoverLiveElapsedSec computes true elapsed seconds across accumulated time and an active started_at timestamp.
func RecoverLiveElapsedSec(status string, startedAt string, accumulatedSec int, now time.Time) int {
	elapsed := accumulatedSec
	if elapsed < 0 {
		elapsed = 0
	}
	if strings.EqualFold(strings.TrimSpace(status), "running") && strings.TrimSpace(startedAt) != "" {
		if t0, err := time.Parse(time.RFC3339, strings.TrimSpace(startedAt)); err == nil {
			if now.IsZero() {
				now = time.Now()
			}
			if delta := int(now.Sub(t0).Seconds()); delta > 0 {
				elapsed += delta
			}
		}
	}
	return elapsed
}

func durationMinFromMap(m map[string]any) float64 {
	if m == nil {
		return 0
	}
	if v, ok := numericValue(m["duration_min"]); ok && v > 0 {
		return v
	}
	if dm, ok := m["duration"].(map[string]any); ok {
		if v, ok2 := numericValue(dm["value"]); ok2 && v > 0 {
			switch strings.ToLower(strings.TrimSpace(textValue(dm, "unit"))) {
			case "h", "hr", "hrs", "hour", "hours":
				return v * 60.0
			case "d", "day", "days":
				return v * 1440.0
			case "s", "sec", "secs":
				return v / 60.0
			default:
				return v
			}
		}
	}
	return 0
}

// ParseProportionalTimelineFromTimer parses a timer@1 (`mode: cycle`) into ProportionalTimelineModel.
func ParseProportionalTimelineFromTimer(data map[string]any, now time.Time) ProportionalTimelineModel {
	m := ProportionalTimelineModel{
		Title:           firstNonEmpty(textValue(data, "title"), "实验比例时间线"),
		BaseStartRFC333: textValue(data, "started_at"),
	}
	var cursorMin float64
	for idx, ph := range mapSlice(data["phases"]) {
		if m.BaseStartRFC333 == "" {
			if bs := textValue(ph, "base_start"); bs != "" {
				m.BaseStartRFC333 = bs
			}
		}
		durMin := durationMinFromMap(ph)
		offMin := cursorMin
		hasOff := false
		if v, ok := numericValue(ph["offset_min"]); ok {
			offMin = v
			hasOff = true
		}
		lane := firstNonEmpty(textValue(ph, "lane"), "主流程")
		ak := strings.ToLower(strings.TrimSpace(textValue(ph, "action")))
		if ak != "wait" {
			ak = "hands_on"
		}
		winMin, _ := numericValue(ph["window_min_min"])
		winMax, _ := numericValue(ph["window_max_min"])
		var actualPtr *float64
		if av, ok := numericValue(ph["actual_min"]); ok && av >= 0 {
			v := av
			actualPtr = &v
		}
		accSec := int(numOrZero(ph["elapsed_sec"]))
		iv := TimelineInterval{
			ID:             firstNonEmpty(textValue(ph, "id"), fmt.Sprintf("iv-%d", idx+1)),
			Label:          firstNonEmpty(textValue(ph, "name"), fmt.Sprintf("阶段 %d", idx+1)),
			Lane:           lane,
			ActionKind:     ak,
			OffsetMin:      offMin,
			DurationMin:    durMin,
			WindowMinMin:   winMin,
			WindowMaxMin:   winMax,
			Status:         firstNonEmpty(strings.ToLower(strings.TrimSpace(textValue(ph, "status"))), "idle"),
			StartedAt:      textValue(ph, "started_at"),
			CompletedAt:    textValue(ph, "completed_at"),
			ActualMin:      actualPtr,
			AccumulatedSec: accSec,
			Note:           textValue(ph, "note"),
		}
		m.Intervals = append(m.Intervals, iv)
		if !hasOff || offMin+durMin > cursorMin {
			cursorMin = offMin + durMin
		}
	}
	ComputeTimelineMetrics(&m, now)
	return m
}

// SerializeProportionalTimelineToTimer serializes ProportionalTimelineModel into a spec-valid timer@1 map.
func SerializeProportionalTimelineToTimer(id, title string, m ProportionalTimelineModel) map[string]any {
	if strings.TrimSpace(title) == "" {
		title = firstNonEmpty(m.Title, "实验比例时间线")
	}
	phases := make([]any, 0, len(m.Intervals))
	for i, iv := range m.Intervals {
		durVal := iv.DurationMin
		durUnit := "min"
		if durVal >= 60 && math.Mod(durVal, 60) < 1e-6 {
			durVal = durVal / 60.0
			durUnit = "h"
		}
		if durVal <= 0 {
			durVal = 1
		}
		ph := map[string]any{
			"id":         firstNonEmpty(iv.ID, fmt.Sprintf("iv-%d", i+1)),
			"name":       firstNonEmpty(iv.Label, fmt.Sprintf("阶段 %d", i+1)),
			"duration":   map[string]any{"value": durVal, "unit": durUnit},
			"lane":       firstNonEmpty(iv.Lane, "主流程"),
			"action":     firstNonEmpty(iv.ActionKind, "hands_on"),
			"offset_min": iv.OffsetMin,
		}
		if i == 0 && strings.TrimSpace(m.BaseStartRFC333) != "" {
			ph["base_start"] = strings.TrimSpace(m.BaseStartRFC333)
		}
		if iv.WindowMinMin > 0 {
			ph["window_min_min"] = iv.WindowMinMin
		}
		if iv.WindowMaxMin > 0 {
			ph["window_max_min"] = iv.WindowMaxMin
		}
		if iv.Status != "" && iv.Status != "idle" {
			ph["status"] = iv.Status
		}
		if iv.StartedAt != "" {
			ph["started_at"] = iv.StartedAt
		}
		if iv.CompletedAt != "" {
			ph["completed_at"] = iv.CompletedAt
		}
		if iv.ActualMin != nil {
			ph["actual_min"] = *iv.ActualMin
		}
		if iv.AccumulatedSec > 0 {
			ph["elapsed_sec"] = iv.AccumulatedSec
		}
		if iv.Note != "" {
			ph["note"] = iv.Note
		}
		phases = append(phases, ph)
	}
	if len(phases) == 0 {
		phases = append(phases, map[string]any{
			"id":         "iv-1",
			"name":       "孵育",
			"duration":   map[string]any{"value": 60, "unit": "min"},
			"lane":       "主流程",
			"action":     "wait",
			"offset_min": 0,
		})
	}
	out := map[string]any{
		"kind":            "timer",
		"id":              id,
		"schema":          1,
		"title":           title,
		"mode":            "cycle",
		"rounds":          1,
		"schedule_window": "proportional_timeline",
		"phases":          phases,
	}
	if strings.TrimSpace(m.BaseStartRFC333) != "" {
		out["started_at"] = strings.TrimSpace(m.BaseStartRFC333)
	}
	return out
}

// BuildProportionalTimelineFromDoc projects all scheduled steps or proportional timer@1 modules
// in doc via ProjectSchedule into a unified ProportionalTimelineModel.
func BuildProportionalTimelineFromDoc(doc *Document, now time.Time) ProportionalTimelineModel {
	if doc == nil {
		return ProportionalTimelineModel{}
	}
	for _, m := range doc.Modules {
		if m.Kind == "timer" && IsProportionalTimelineTimer(m.Data) {
			return ParseProportionalTimelineFromTimer(m.Data, now)
		}
	}
	graph := BuildSciGraph(doc)
	proj := ProjectSchedule(doc, graph, now)
	out := ProportionalTimelineModel{
		Title: firstNonEmpty(graph.TitleOrDefault(), "实验时间分布"),
	}
	if !proj.PlannedStart.IsZero() {
		out.BaseStartRFC333 = proj.PlannedStart.Format(time.RFC3339)
	}
	baseT := proj.PlannedStart
	if baseT.IsZero() {
		baseT = now
	}
	cursorMin := 0.0
	for _, st := range proj.Steps {
		durMin := float64(st.DurationSec) / 60.0
		if durMin <= 0 {
			continue
		}
		offMin := cursorMin
		if !st.PlannedAt.IsZero() && !baseT.IsZero() {
			if d := st.PlannedAt.Sub(baseT).Minutes(); d >= 0 {
				offMin = d
			}
		}
		ak := "hands_on"
		if st.ActionKind == ActionWait || (st.HandsOnSec == 0 && st.DurationSec > 0) {
			ak = "wait"
		}
		out.Intervals = append(out.Intervals, TimelineInterval{
			ID:          st.StepID,
			Label:       st.Title,
			Lane:        "主流程",
			ActionKind:  ak,
			OffsetMin:   offMin,
			DurationMin: durMin,
			Status:      string(st.Status),
		})
		if offMin+durMin > cursorMin {
			cursorMin = offMin + durMin
		}
	}
	ComputeTimelineMetrics(&out, now)
	return out
}

func (g *SciGraph) TitleOrDefault() string {
	if g == nil {
		return ""
	}
	fm, _, _ := ScanFrontmatter(g.Source)
	return fm.Title
}

// ComputeTimelineMetrics deterministically calculates proportional coordinates, hands-on vs wait totals,
// cross-day midnight boundaries, short-step external callouts, live elapsed time, and overtime alerts.
func ComputeTimelineMetrics(m *ProportionalTimelineModel, now time.Time) {
	if m == nil {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	m.HandsOnMin = 0
	m.WaitMin = 0
	m.TotalSpanMin = 0
	m.ActualTotalMin = 0
	m.HasOvertime = false
	m.NightWarningCount = 0
	m.CrossDayMarks = nil
	m.Diagnostics = nil
	var baseStart time.Time
	if strings.TrimSpace(m.BaseStartRFC333) != "" {
		if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(m.BaseStartRFC333)); err == nil {
			baseStart = parsed
		}
	}

	laneSeen := map[string]bool{}
	m.Lanes = nil
	for i := range m.Intervals {
		iv := &m.Intervals[i]
		if strings.TrimSpace(iv.Lane) == "" {
			iv.Lane = "主流程"
		}
		if !laneSeen[iv.Lane] {
			laneSeen[iv.Lane] = true
			m.Lanes = append(m.Lanes, iv.Lane)
		}
		if iv.DurationMin <= 0 {
			m.Diagnostics = append(m.Diagnostics, TimelineDiagnostic{
				Code:       "TIME-NON-POSITIVE",
				Severity:   "error",
				IntervalID: iv.ID,
				Message:    fmt.Sprintf("步骤 %s 计划时长必须大于 0", iv.Label),
			})
		}
		if iv.OffsetMin < 0 {
			m.Diagnostics = append(m.Diagnostics, TimelineDiagnostic{
				Code:       "TIME-NEG-OFFSET",
				Severity:   "error",
				IntervalID: iv.ID,
				Message:    fmt.Sprintf("步骤 %s 起始偏移不能为负", iv.Label),
			})
		}
		if iv.WindowMaxMin > 0 && iv.WindowMinMin > iv.WindowMaxMin {
			m.Diagnostics = append(m.Diagnostics, TimelineDiagnostic{
				Code:       "TIME-WINDOW-INVERTED",
				Severity:   "error",
				IntervalID: iv.ID,
				Message:    fmt.Sprintf("步骤 %s 时间窗下限 (%.0f min) 大于上限 (%.0f min)", iv.Label, iv.WindowMinMin, iv.WindowMaxMin),
			})
		}

		if strings.EqualFold(iv.ActionKind, "wait") {
			m.WaitMin += math.Max(0, iv.DurationMin)
		} else {
			m.HandsOnMin += math.Max(0, iv.DurationMin)
		}

		endMin := math.Max(0, iv.OffsetMin) + math.Max(0, iv.DurationMin)
		if endMin > m.TotalSpanMin {
			m.TotalSpanMin = endMin
		}

		iv.LiveElapsedSec = RecoverLiveElapsedSec(iv.Status, iv.StartedAt, iv.AccumulatedSec, now)
		effActualMin := 0.0
		if iv.ActualMin != nil {
			effActualMin = *iv.ActualMin
			iv.LiveElapsedSec = int(math.Round(effActualMin * 60.0))
		} else if iv.LiveElapsedSec > 0 {
			effActualMin = float64(iv.LiveElapsedSec) / 60.0
		}
		m.ActualTotalMin += effActualMin

		// Overtime / window evaluation
		maxAllowed := iv.DurationMin
		if iv.WindowMaxMin > 0 {
			maxAllowed = iv.WindowMaxMin
		}
		iv.OvertimeMin = 0
		iv.WindowStatus = ""
		if effActualMin > 0 {
			if maxAllowed > 0 && effActualMin > maxAllowed+0.05 {
				iv.OvertimeMin = effActualMin - maxAllowed
				iv.WindowStatus = "overtime"
				m.HasOvertime = true
				m.Diagnostics = append(m.Diagnostics, TimelineDiagnostic{
					Code:       "TIME-OVERTIME",
					Severity:   "warning",
					IntervalID: iv.ID,
					Message:    fmt.Sprintf("步骤 %s 实际耗时 %s 超出计划/窗口上限 %s（超时 +%s）", iv.Label, FormatCompactMin(effActualMin), FormatCompactMin(maxAllowed), FormatCompactMin(iv.OvertimeMin)),
				})
			} else if iv.WindowMinMin > 0 && effActualMin < iv.WindowMinMin-0.05 && iv.Status == "completed" {
				iv.WindowStatus = "under_min"
				m.Diagnostics = append(m.Diagnostics, TimelineDiagnostic{
					Code:       "TIME-UNDER-MIN",
					Severity:   "warning",
					IntervalID: iv.ID,
					Message:    fmt.Sprintf("步骤 %s 实际耗时 %s 低于最低要求 %s", iv.Label, FormatCompactMin(effActualMin), FormatCompactMin(iv.WindowMinMin)),
				})
			} else {
				iv.WindowStatus = "within_window"
			}
		}
	}

	if m.TotalSpanMin <= 0 {
		return
	}

	for i := range m.Intervals {
		iv := &m.Intervals[i]
		start := math.Max(0, iv.OffsetMin)
		dur := math.Max(0, iv.DurationMin)
		iv.StartFrac = start / m.TotalSpanMin
		iv.WidthFrac = dur / m.TotalSpanMin
		iv.EndFrac = (start + dur) / m.TotalSpanMin
		iv.NeedsExternalLabel = iv.WidthFrac < 0.09
		iv.NightWarning = IntervalHasNightWorkWarning(iv.ActionKind, start, dur, baseStart)
		if iv.NightWarning {
			m.NightWarningCount++
		}
	}

	// Detect midnight boundaries if BaseStartRFC333 is provided
	if strings.TrimSpace(m.BaseStartRFC333) != "" {
		if baseT, err := time.Parse(time.RFC3339, strings.TrimSpace(m.BaseStartRFC333)); err == nil {
			endT := baseT.Add(time.Duration(m.TotalSpanMin * float64(time.Minute)))
			curMidnight := time.Date(baseT.Year(), baseT.Month(), baseT.Day()+1, 0, 0, 0, 0, baseT.Location())
			dayIdx := 2
			for !curMidnight.After(endT) {
				offMin := curMidnight.Sub(baseT).Minutes()
				if offMin > 0 && offMin < m.TotalSpanMin {
					m.CrossDayMarks = append(m.CrossDayMarks, TimelineCrossDayMark{
						DayIndex:  dayIdx,
						OffsetMin: offMin,
						Frac:      offMin / m.TotalSpanMin,
						Label:     fmt.Sprintf("次日 00:00 (Day %d)", dayIdx),
					})
				}
				curMidnight = curMidnight.AddDate(0, 0, 1)
				dayIdx++
			}
		}
	}
	sort.Slice(m.CrossDayMarks, func(i, j int) bool {
		return m.CrossDayMarks[i].OffsetMin < m.CrossDayMarks[j].OffsetMin
	})
}

// FormatCompactMin formats minute quantities cleanly for proportional timeline ticks and badges.
func FormatCompactMin(mins float64) string {
	if mins <= 0 {
		return "0 min"
	}
	if mins < 120 {
		if math.Abs(mins-math.Round(mins)) < 0.05 {
			return fmt.Sprintf("%.0f min", math.Round(mins))
		}
		return fmt.Sprintf("%.1f min", mins)
	}
	hrs := mins / 60.0
	if math.Abs(hrs-math.Round(hrs)) < 0.05 {
		return fmt.Sprintf("%.0f h", math.Round(hrs))
	}
	return fmt.Sprintf("%.1f h", hrs)
}
