package asterdoc

import (
	"fmt"
	"sort"
	"strings"
)

// ScheduleEvent represents one anchor-relative day event inside a multi-day campaign (SC-22).
type ScheduleEvent struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	DayOffset         int    `json:"dayOffset"`                   // Relative to Anchor e.g. D0=0, D3=3, D7=7
	TimeOfDay         string `json:"timeOfDay,omitempty"`         // e.g. "09:00"
	DurationMin       int    `json:"durationMin,omitempty"`       // Window visit/procedure duration
	RecurrenceDays    int    `json:"recurrenceDays,omitempty"`    // e.g. 2 for Q2D
	EventKind         string `json:"eventKind,omitempty"`         // "dosing" | "sampling" | "imaging" | "endpoint" | "wait" | "incubation"
	Action            string `json:"action,omitempty"`            // "active" | "wait"
	DependsOn         string `json:"dependsOn,omitempty"`         // Upstream event ID
	CascadeDownstream bool   `json:"cascadeDownstream,omitempty"` // Shifts when upstream event shifts
	Status            string `json:"status,omitempty"`            // "planned" | "done" | "shifted" | "skipped"
}

// ScheduleCalendarIssue warns on negative/out-of-order dependent events.
type ScheduleCalendarIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	Blocking bool   `json:"blocking,omitempty"`
	EventID  string `json:"eventID,omitempty"`
	Message  string `json:"message"`
}

// ScheduleCalendarModel is the canonical SC-22 payload persisted via timer@1
// (`mode: "window"`, `schedule_window: "schedule_calendar"`).
type ScheduleCalendarModel struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Anchor     string          `json:"anchor"` // e.g. "D0 (造模/给药基准日)"
	TotalDays  int             `json:"totalDays"`
	Events     []ScheduleEvent `json:"events"`
	ShiftLog   []string        `json:"shiftLog,omitempty"`
}

// ScheduleCalendarEval summarizes campaign span, completed vs planned events, and dependency order checks.
type ScheduleCalendarEval struct {
	SpanDays     int                     `json:"spanDays"`
	MinDay       int                     `json:"minDay"`
	MaxDay       int                     `json:"maxDay"`
	DoneCount    int                     `json:"doneCount"`
	ShiftedCount int                     `json:"shiftedCount"`
	Issues       []ScheduleCalendarIssue `json:"issues,omitempty"`
}

// IsScheduleCalendarTimer reports whether a timer@1 payload encodes an SC-22 multi-day schedule.
func IsScheduleCalendarTimer(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "timer" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(textValue(data, "schedule_window")), "schedule_calendar")
}

// BlankScheduleCalendarModel builds an unshifted anchor-relative multi-day timeline template.
func BlankScheduleCalendarModel() ScheduleCalendarModel {
	return DefaultScheduleCalendarModel()
}

// DefaultScheduleCalendarModel builds a 14-day longitudinal dosing/imaging/endpoint schedule anchored at D0.
func DefaultScheduleCalendarModel() ScheduleCalendarModel {
	return ScheduleCalendarModel{
		ID:        "timer-schedule-cal",
		Title:     "跨天纵向实验日程 (D0–D14)",
		Anchor:    "D0",
		TotalDays: 14,
		Events: []ScheduleEvent{
			{ID: "ev-d0", Name: "D0 造模与基准给药", DayOffset: 0, TimeOfDay: "09:00", DurationMin: 60, EventKind: "dosing", Status: "planned"},
			{ID: "ev-d3", Name: "D3 中期给药 / 采血 QC", DayOffset: 3, TimeOfDay: "09:30", DurationMin: 45, EventKind: "sampling", DependsOn: "ev-d0", CascadeDownstream: true, Status: "planned"},
			{ID: "ev-d7", Name: "D7 活体成像评估", DayOffset: 7, TimeOfDay: "14:00", DurationMin: 90, EventKind: "imaging", DependsOn: "ev-d3", CascadeDownstream: true, Status: "planned"},
			{ID: "ev-d14", Name: "D14 终点取材 (WB / qPCR)", DayOffset: 14, TimeOfDay: "10:00", DurationMin: 120, EventKind: "endpoint", DependsOn: "ev-d7", CascadeDownstream: true, Status: "planned"},
		},
	}
}

// ShiftEventDay shifts eventID by deltaDays (e.g. +1 or -1) and deterministically cascades
// to every transitive dependent event with CascadeDownstream=true. Returns affected event IDs in order.
func ShiftEventDay(m *ScheduleCalendarModel, eventID string, deltaDays int) ([]string, error) {
	if m == nil {
		return nil, fmt.Errorf("schedule: nil model")
	}
	if deltaDays == 0 {
		return nil, nil
	}
	idxByID := map[string]int{}
	children := map[string][]int{}
	for i, ev := range m.Events {
		idxByID[ev.ID] = i
		if ev.DependsOn != "" {
			children[ev.DependsOn] = append(children[ev.DependsOn], i)
		}
	}
	startIdx, ok := idxByID[eventID]
	if !ok {
		return nil, fmt.Errorf("schedule: event %q not found", eventID)
	}
	affected := []string{}
	seen := map[int]bool{startIdx: true}
	queue := []int{startIdx}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		m.Events[cur].DayOffset += deltaDays
		if m.Events[cur].DayOffset < 0 {
			m.Events[cur].DayOffset = 0
		}
		if m.Events[cur].Status == "" || m.Events[cur].Status == "planned" {
			m.Events[cur].Status = "shifted"
		}
		affected = append(affected, m.Events[cur].ID)
		for _, chIdx := range children[m.Events[cur].ID] {
			if seen[chIdx] || !m.Events[chIdx].CascadeDownstream {
				continue
			}
			seen[chIdx] = true
			queue = append(queue, chIdx)
		}
	}
	maxDay := m.TotalDays
	for _, ev := range m.Events {
		if ev.DayOffset > maxDay {
			maxDay = ev.DayOffset
		}
	}
	m.TotalDays = maxDay
	sign := "+"
	if deltaDays < 0 {
		sign = ""
	}
	m.ShiftLog = append(m.ShiftLog, fmt.Sprintf("%s 顺延 %s%dd -> 联动 %d 项 (%s)", eventID, sign, deltaDays, len(affected), strings.Join(affected, ", ")))
	return affected, nil
}

// EvaluateScheduleCalendar verifies dependency ordering and summarizes campaign horizon.
func EvaluateScheduleCalendar(m ScheduleCalendarModel) ScheduleCalendarEval {
	eval := ScheduleCalendarEval{}
	if len(m.Events) == 0 {
		eval.Issues = append(eval.Issues, ScheduleCalendarIssue{
			Code: "empty_schedule", Severity: "error", Blocking: true,
			Message: "跨天实验日程至少需要 1 个事件节点。",
		})
		return eval
	}
	byID := map[string]ScheduleEvent{}
	eval.MinDay = m.Events[0].DayOffset
	eval.MaxDay = m.Events[0].DayOffset
	for _, ev := range m.Events {
		byID[ev.ID] = ev
		if ev.DayOffset < eval.MinDay {
			eval.MinDay = ev.DayOffset
		}
		if ev.DayOffset > eval.MaxDay {
			eval.MaxDay = ev.DayOffset
		}
		if ev.Status == "done" {
			eval.DoneCount++
		}
		if ev.Status == "shifted" {
			eval.ShiftedCount++
		}
	}
	eval.SpanDays = eval.MaxDay - eval.MinDay
	for _, ev := range m.Events {
		if ev.DependsOn != "" {
			if parent, ok := byID[ev.DependsOn]; ok && ev.DayOffset < parent.DayOffset {
				eval.Issues = append(eval.Issues, ScheduleCalendarIssue{
					Code: "dependency_inversion", Severity: "error", Blocking: true, EventID: ev.ID,
					Message: fmt.Sprintf("事件 %s (D%d) 早于前置事件 %s (D%d)。", ev.ID, ev.DayOffset, parent.ID, parent.DayOffset),
				})
			}
		}
	}
	return eval
}

// ToBlockMap serializes ScheduleCalendarModel into a valid timer@1 (`mode: "window"`) map.
func (m ScheduleCalendarModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "timer-schedule-cal")
	title := firstNonEmpty(strings.TrimSpace(m.Title), "跨天纵向实验日程")
	anchor := firstNonEmpty(strings.TrimSpace(m.Anchor), "D0")
	totalDays := m.TotalDays
	if totalDays < 1 {
		totalDays = 14
	}
	events := append([]ScheduleEvent{}, m.Events...)
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].DayOffset != events[j].DayOffset {
			return events[i].DayOffset < events[j].DayOffset
		}
		return events[i].ID < events[j].ID
	})
	phases := make([]any, 0, len(events))
	for _, ev := range events {
		durMin := ev.DurationMin
		if durMin <= 0 {
			durMin = 30
		}
		ph := map[string]any{
			"name":               ev.Name,
			"duration":           map[string]any{"value": durMin, "unit": "min"},
			"event_id":           ev.ID,
			"day_offset":         ev.DayOffset,
			"time_of_day":        ev.TimeOfDay,
			"recurrence_days":    ev.RecurrenceDays,
			"event_kind":         firstNonEmpty(ev.EventKind, "dosing"),
			"depends_on":         ev.DependsOn,
			"cascade_downstream": ev.CascadeDownstream,
			"status":             firstNonEmpty(ev.Status, "planned"),
		}
		if strings.TrimSpace(ev.Action) != "" {
			ph["action"] = strings.TrimSpace(ev.Action)
		}
		phases = append(phases, ph)
	}
	return map[string]any{
		"kind":            "timer",
		"id":              id,
		"schema":          1,
		"title":           title,
		"mode":            "window",
		"anchor":          anchor,
		"offset":          map[string]any{"value": totalDays, "unit": "d"},
		"schedule_window": "schedule_calendar",
		"phases":          phases,
		"status":          "idle",
	}
}

// ParseScheduleCalendarFromTimer parses a timer@1 map into ScheduleCalendarModel.
func ParseScheduleCalendarFromTimer(data map[string]any) (ScheduleCalendarModel, bool) {
	if !IsScheduleCalendarTimer(data) {
		return ScheduleCalendarModel{}, false
	}
	totalDays := 14
	if dv, du, err := quantityParts(data["offset"]); err == nil {
		if strings.EqualFold(du, "d") && dv >= 1 {
			totalDays = int(dv)
		} else if strings.EqualFold(du, "h") && dv >= 24 {
			totalDays = int(dv / 24)
		}
	}
	out := ScheduleCalendarModel{
		ID:        textValue(data, "id"),
		Title:     firstNonEmpty(textValue(data, "title"), "跨天纵向实验日程"),
		Anchor:    firstNonEmpty(textValue(data, "anchor"), "D0"),
		TotalDays: totalDays,
	}
	for i, pm := range mapSlice(data["phases"]) {
		dayOff := 0
		if v, ok := numericValue(pm["day_offset"]); ok {
			dayOff = int(v)
		}
		recDays := 0
		if v, ok := numericValue(pm["recurrence_days"]); ok {
			recDays = int(v)
		}
		durMin := 30
		if mins, err := quantityIn(pm["duration"], "min"); err == nil && mins > 0 {
			durMin = int(mins + 0.5)
		}
		cascade, _ := pm["cascade_downstream"].(bool)
		evID := firstNonEmpty(textValue(pm, "event_id"), fmt.Sprintf("ev-%d", i+1))
		out.Events = append(out.Events, ScheduleEvent{
			ID:                evID,
			Name:              textValue(pm, "name"),
			DayOffset:         dayOff,
			TimeOfDay:         textValue(pm, "time_of_day"),
			DurationMin:       durMin,
			RecurrenceDays:    recDays,
			EventKind:         firstNonEmpty(textValue(pm, "event_kind"), "dosing"),
			Action:            textValue(pm, "action"),
			DependsOn:         textValue(pm, "depends_on"),
			CascadeDownstream: cascade,
			Status:            firstNonEmpty(textValue(pm, "status"), "planned"),
		})
	}
	return out, true
}
