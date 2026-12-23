package asterdoc

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// StepObservation represents one in-situ researcher observation or deviation note
// recorded inside a step's scope (`> [!obs] ...` or `> [!dev] ...`).
type StepObservation struct {
	StepID    string `json:"stepId"`
	StepTitle string `json:"stepTitle"`
	Timestamp string `json:"timestamp,omitempty"`
	Kind      string `json:"kind"` // "observation" | "deviation"
	Content   string `json:"content"`
	Line      int    `json:"line"`
}

// ProjectedTimer captures one timer@1 instance normalized with `@param` resolution
// and instance-lock semantics.
type ProjectedTimer struct {
	StepID      string     `json:"stepId"`
	StepTitle   string     `json:"stepTitle"`
	TimerID     string     `json:"timerId"`
	Title       string     `json:"title"`
	Mode        string     `json:"mode"`
	Status      string     `json:"status"`
	PlannedSec  int        `json:"plannedSec"`
	ElapsedSec  int        `json:"elapsedSec"`
	StartedAt   string     `json:"startedAt,omitempty"`
	CompletedAt string     `json:"completedAt,omitempty"`
	Anchor      string     `json:"anchor,omitempty"`
	ParamRef    string     `json:"paramRef,omitempty"`
	Locked      bool       `json:"locked,omitempty"`
	ActionKind  ActionKind `json:"actionKind,omitempty"`
}

// ScheduledStep is the unified deterministic projection of a step across
// PlannedAt, ActualAt, ForecastAt, ActionKind, TimeConstraint, and StepStatus.
type ScheduledStep struct {
	StepID          string             `json:"stepId"`
	Number          string             `json:"number"`
	Title           string             `json:"title"`
	Anchor          string             `json:"anchor,omitempty"`
	ActionKind      ActionKind         `json:"actionKind"`
	TimeConstraint  TimeConstraintKind `json:"timeConstraint"`
	Status          StepStatus         `json:"status"`
	PlannedAt       time.Time          `json:"plannedAt,omitempty"`
	WindowEnd       time.Time          `json:"windowEnd,omitempty"`
	ActualAt        time.Time          `json:"actualAt,omitempty"`
	CompletedAt     time.Time          `json:"completedAt,omitempty"`
	ForecastAt      time.Time          `json:"forecastAt,omitempty"`
	DayOffset       *int               `json:"dayOffset,omitempty"`
	DurationSec     int                `json:"durationSec,omitempty"`
	HandsOnSec      int                `json:"handsOnSec,omitempty"`
	DependsOnAnchor string             `json:"dependsOnAnchor,omitempty"`
	DependsOnParam  string             `json:"dependsOnParam,omitempty"`
	ChecksDone       int                `json:"checksDone"`
	ChecksTotal      int                `json:"checksTotal"`
	HasRunningTimer  bool               `json:"hasRunningTimer,omitempty"`
	RunningTimerID   string             `json:"runningTimerId,omitempty"`
	CyclicDependency bool               `json:"cyclicDependency,omitempty"`
	Observations     []StepObservation  `json:"observations,omitempty"`
}

// ScheduleProjection is the complete reactive schedule & execution summary for one `.asterml` document.
type ScheduleProjection struct {
	ScheduledDate        string            `json:"scheduledDate,omitempty"`
	StartTime            string            `json:"startTime,omitempty"`
	Stage                string            `json:"stage,omitempty"`
	PlanSnapshot         string            `json:"planSnapshot,omitempty"`
	PlannedStart         time.Time         `json:"plannedStart,omitempty"`
	ActualStart          time.Time         `json:"actualStart,omitempty"`
	HasExplicitStartTime bool              `json:"hasExplicitStartTime,omitempty"`
	HandsOnSec           int               `json:"handsOnSec"`
	TotalSpanSec         int               `json:"totalSpanSec"`
	Steps                []ScheduledStep   `json:"steps,omitempty"`
	ActiveTimers         []ProjectedTimer  `json:"activeTimers,omitempty"`
	Observations         []StepObservation `json:"observations,omitempty"`
}

var (
	reObsCalloutLine = regexp.MustCompile(`(?i)^>\s*\[!(obs|dev|observation|deviation)\]\s*(.*)$`)
	reDurToken       = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)?)\s*(d|day|days|h|hr|hrs|hour|hours|m|min|mins|s|sec|secs)$`)
)

// EffectiveTime returns ActualAt when recorded, else ForecastAt when derived, else PlannedAt.
func EffectiveTime(st ScheduledStep) time.Time {
	if !st.ActualAt.IsZero() {
		return st.ActualAt
	}
	if !st.ForecastAt.IsZero() {
		return st.ForecastAt
	}
	return st.PlannedAt
}

// ProjectSchedule deterministically derives PlannedAt / ActualAt / ForecastAt,
// orthogonal step dimensions, active timers, and in-situ observations from a single `.asterml`.
func ProjectSchedule(doc *Document, graph *SciGraph, now time.Time) ScheduleProjection {
	if doc == nil {
		return ScheduleProjection{}
	}
	if graph == nil {
		graph = BuildSciGraph(doc)
	}
	if now.IsZero() {
		now = time.Now()
	}
	loc := now.Location()

	fm, _, _ := ScanFrontmatter(doc.Source)
	stage := strings.TrimSpace(fm.Stage)
	if stage == "" {
		stage = "planned"
	}
	proj := ScheduleProjection{
		ScheduledDate: fm.ScheduledDate,
		StartTime:     fm.StartTime,
		Stage:         stage,
		PlanSnapshot:  fm.PlanSnapshot,
	}
	if fm.ScheduledDate != "" {
		if d, err := time.ParseInLocation("2006-01-02", fm.ScheduledDate, loc); err == nil {
			hh, mm := 9, 0
			if fm.StartTime != "" {
				if parsedHH, parsedMM, ok := parseHHMM(fm.StartTime); ok {
					hh, mm = parsedHH, parsedMM
					proj.HasExplicitStartTime = true
				}
			}
			proj.PlannedStart = time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, loc)
		}
	}

	budget := ComputeBudgetSummary(doc)
	proj.HandsOnSec = budget.HandsOnSec
	proj.TotalSpanSec = budget.TotalSpanSec

	return projectScheduleWithBase(doc, graph, proj, loc)
}

// PreviewReschedule re-projects the schedule under a candidate planned date/time WITHOUT
// mutating doc.Source and WITHOUT shifting any already-recorded ActualAt timestamps.
func PreviewReschedule(doc *Document, graph *SciGraph, newDateYMD, newStartHHMM string, now time.Time) ScheduleProjection {
	if doc == nil {
		return ScheduleProjection{}
	}
	if graph == nil {
		graph = BuildSciGraph(doc)
	}
	if now.IsZero() {
		now = time.Now()
	}
	loc := now.Location()
	fm, _, _ := ScanFrontmatter(doc.Source)
	stage := strings.TrimSpace(fm.Stage)
	if stage == "" {
		stage = "planned"
	}
	normDate := NormalizeDateYMD(newDateYMD)
	if normDate == "" {
		normDate = fm.ScheduledDate
	}
	normTime := NormalizeStartTimeHHMM(newStartHHMM)
	if normTime == "" {
		normTime = fm.StartTime
	}
	proj := ScheduleProjection{
		ScheduledDate: normDate,
		StartTime:     normTime,
		Stage:         stage,
		PlanSnapshot:  fm.PlanSnapshot,
	}
	if normDate != "" {
		if d, err := time.ParseInLocation("2006-01-02", normDate, loc); err == nil {
			hh, mm := 9, 0
			if normTime != "" {
				if parsedHH, parsedMM, ok := parseHHMM(normTime); ok {
					hh, mm = parsedHH, parsedMM
					proj.HasExplicitStartTime = true
				}
			}
			proj.PlannedStart = time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, loc)
		}
	}
	budget := ComputeBudgetSummary(doc)
	proj.HandsOnSec = budget.HandsOnSec
	proj.TotalSpanSec = budget.TotalSpanSec
	return projectScheduleWithBase(doc, graph, proj, loc)
}

func projectScheduleWithBase(doc *Document, graph *SciGraph, proj ScheduleProjection, loc *time.Location) ScheduleProjection {
	if graph == nil || graph.Steps == nil {
		return proj
	}

	type timerEntry struct {
		stepID string
		data   map[string]any
		id     string
	}
	var allTimers []timerEntry
	timersByStep := map[string][]timerEntry{}
	addTimer := func(stepID, id string, data map[string]any) {
		if IsScheduleCalendarTimer(data) {
			return
		}
		te := timerEntry{stepID: stepID, data: data, id: id}
		allTimers = append(allTimers, te)
		timersByStep[stepID] = append(timersByStep[stepID], te)
	}

	for _, m := range doc.Modules {
		switch m.Kind {
		case "timer":
			ownerID := ""
			if sn := StepOwnerAtOffset(graph.Steps, m.Start); sn != nil {
				ownerID = sn.ID
			}
			addTimer(ownerID, m.ID, m.Data)
		case "step":
			for _, bm := range mapSlice(m.Data["blocks"]) {
				if textValue(bm, "kind") == "timer" {
					addTimer(m.ID, textValue(bm, "id"), bm)
				}
			}
		}
	}

	stepTitleByID := map[string]string{}
	for _, sn := range graph.Steps.Flat {
		stepTitleByID[sn.ID] = sn.Title
	}
	for _, te := range allTimers {
		st := strings.ToLower(strings.TrimSpace(textValue(te.data, "status")))
		if st == "running" || st == "paused" {
			handsOn, span, _, pRef, locked := resolveTimerBudget(doc, te.data)
			planned := span
			if planned <= 0 {
				planned = handsOn
			}
			ak := ActionActive
			if strings.EqualFold(textValue(te.data, "action"), "wait") {
				ak = ActionWait
			}
			for _, sn := range graph.Steps.Flat {
				if sn.ID == te.stepID && sn.ActionKind == ActionWait {
					ak = ActionWait
					break
				}
			}
			proj.ActiveTimers = append(proj.ActiveTimers, ProjectedTimer{
				StepID:      te.stepID,
				StepTitle:   stepTitleByID[te.stepID],
				TimerID:     te.id,
				Title:       firstNonEmpty(textValue(te.data, "title"), "计时器"),
				Mode:        firstNonEmpty(textValue(te.data, "mode"), "countdown"),
				Status:      st,
				PlannedSec:  planned,
				ElapsedSec:  int(numOrZero(te.data["elapsed_sec"])),
				StartedAt:   textValue(te.data, "started_at"),
				CompletedAt: textValue(te.data, "completed_at"),
				Anchor:      textValue(te.data, "anchor"),
				ParamRef:    pRef,
				Locked:      locked,
				ActionKind:  ak,
			})
		}
	}

	// Build anchor planned & actual lookup maps
	anchorPlanned := map[string]time.Time{}
	anchorActual := map[string]time.Time{}
	anchorForecast := map[string]time.Time{}
	for _, anc := range graph.Anchors {
		if !anc.RecordedAt.IsZero() {
			anchorActual[anc.ID] = anc.RecordedAt.In(loc)
			anchorForecast[anc.ID] = anc.RecordedAt.In(loc)
			if proj.ActualStart.IsZero() || anc.RecordedAt.In(loc).Before(proj.ActualStart) {
				proj.ActualStart = anc.RecordedAt.In(loc)
			}
		}
	}
	for i, sn := range graph.Steps.Flat {
		if sn.Anchor != "" && !proj.PlannedStart.IsZero() {
			baseDay := proj.PlannedStart
			if sn.DayOffset != nil {
				baseDay = proj.PlannedStart.AddDate(0, 0, *sn.DayOffset)
			}
			if sn.FixedTimeHHMM != "" {
				if hh, mm, ok := parseHHMM(sn.FixedTimeHHMM); ok {
					anchorPlanned[sn.Anchor] = time.Date(baseDay.Year(), baseDay.Month(), baseDay.Day(), hh, mm, 0, 0, loc)
				}
			} else if sn.DayOffset != nil {
				anchorPlanned[sn.Anchor] = baseDay
			} else if i == 0 || strings.EqualFold(sn.Anchor, "t0") {
				anchorPlanned[sn.Anchor] = proj.PlannedStart
			}
		}
	}
	if !proj.PlannedStart.IsZero() && anchorPlanned["t0"].IsZero() {
		anchorPlanned["t0"] = proj.PlannedStart
	}

	// Pass 1: Collect per-step timers, observations, orthogonal ActionKind/Status, and fixed/relative specs.
	type stepRelSpec struct {
		anchor      string
		depAnchor   string
		offSec      int
		hasRelative bool
		stepActual  time.Time
	}
	relSpecs := make([]stepRelSpec, len(graph.Steps.Flat))
	stepAnchorDep := map[string]string{}

	for i, sn := range graph.Steps.Flat {
		obs := parseStepObservations(doc.Source, sn)
		proj.Observations = append(proj.Observations, obs...)

		stepTimers := timersByStep[sn.ID]
		stepMeta := parseStepExtraMeta(doc, sn, loc)
		var stepActual time.Time
		var latestTimerCompleted time.Time
		var hasRunningTimer bool
		var runningTimerID string
		var handsOnSum, spanSum int
		var winTimerRefAnchor string
		var winTimerOffSec int
		var winTimerParam string
		var hasWinTimer bool
		var hasActiveTimer bool
		var hasExplicitWaitTimer bool

		for _, te := range stepTimers {
			tStatus := strings.ToLower(strings.TrimSpace(textValue(te.data, "status")))
			if tStatus == "running" {
				hasRunningTimer = true
				if runningTimerID == "" {
					runningTimerID = te.id
				}
			}
			if tsStr := firstNonEmpty(textValue(te.data, "started_at"), textValue(te.data, "completed_at")); tsStr != "" {
				if parsed, err := time.Parse(time.RFC3339, tsStr); err == nil {
					localTS := parsed.In(loc)
					if stepActual.IsZero() || localTS.Before(stepActual) {
						stepActual = localTS
					}
				}
			}
			if compStr := textValue(te.data, "completed_at"); compStr != "" {
				if parsed, err := time.Parse(time.RFC3339, compStr); err == nil {
					localTS := parsed.In(loc)
					if latestTimerCompleted.IsZero() || localTS.After(latestTimerCompleted) {
						latestTimerCompleted = localTS
					}
				}
			}
			h, sp, _, pRef, _ := resolveTimerBudget(doc, te.data)
			isWaitTimer := strings.EqualFold(textValue(te.data, "action"), "wait")
			if isWaitTimer {
				hasExplicitWaitTimer = true
			}
			if strings.EqualFold(textValue(te.data, "mode"), "window") {
				hasWinTimer = true
				winTimerRefAnchor = firstNonEmpty(textValue(te.data, "anchor"), "t0")
				winTimerOffSec = sp
				winTimerParam = pRef
			} else {
				handsOnSum += h
				spanSum += sp
				if !isWaitTimer {
					hasActiveTimer = true
				}
				if pRef != "" && winTimerParam == "" {
					winTimerParam = pRef
				}
			}
		}
		stepDurationSec := spanSum
		if !hasActiveTimer && !hasExplicitWaitTimer && hasWinTimer {
			stepDurationSec = winTimerOffSec
		}
		if !stepMeta.explicitActual.IsZero() && (stepActual.IsZero() || stepMeta.explicitActual.Before(stepActual)) {
			stepActual = stepMeta.explicitActual
		}
		if stepActual.IsZero() && sn.Anchor != "" && !anchorActual[sn.Anchor].IsZero() {
			stepActual = anchorActual[sn.Anchor]
		}
		if !stepActual.IsZero() {
			if proj.ActualStart.IsZero() || stepActual.Before(proj.ActualStart) {
				proj.ActualStart = stepActual
			}
			if sn.Anchor != "" && anchorActual[sn.Anchor].IsZero() {
				anchorActual[sn.Anchor] = stepActual
			}
			if sn.Anchor != "" && anchorForecast[sn.Anchor].IsZero() {
				anchorForecast[sn.Anchor] = stepActual
			}
		}

		// Orthogonal ActionKind (P1-05: window != passive wait; passive wait timers do NOT mark step active)
		ak := sn.ActionKind
		if ak == ActionUnspecified {
			hasActionItems := sn.OwnChecksTotal > 0
			if !hasActionItems {
				for _, it := range sn.Items {
					if it.Kind == "action" {
						hasActionItems = true
						break
					}
				}
			}
			if sn.WindowSpec != "" || hasActionItems || hasActiveTimer {
				ak = ActionActive
			} else if hasExplicitWaitTimer {
				ak = ActionWait
			}
		}

		// Orthogonal StepStatus (timer expiry NEVER auto-completes a step!)
		stStatus := sn.Status
		if stStatus == "" && stepMeta.explicitStatus != "" {
			stStatus = stepMeta.explicitStatus
		}
		if stStatus == "" || stStatus == StepPending {
			if sn.ChecksDone > 0 || hasRunningTimer || !stepActual.IsZero() {
				stStatus = StepInProgress
			} else {
				stStatus = StepPending
			}
		}
		var stepCompletedAt time.Time
		if stStatus == StepCompleted {
			if !stepMeta.explicitCompleted.IsZero() {
				stepCompletedAt = stepMeta.explicitCompleted
			} else if !latestTimerCompleted.IsZero() {
				stepCompletedAt = latestTimerCompleted
			}
		}

		// TimeConstraint + fixed/window PlannedAt + relative dependency capture
		tc := TimeUnscheduled
		var plannedAt, windowEnd time.Time
		var depAnchor, depParam string
		var offSec int
		var hasRel bool
		if winTimerParam != "" {
			depParam = winTimerParam
		}

		baseStart := proj.PlannedStart
		if !stepMeta.explicitDate.IsZero() {
			hh, mm := 9, 0
			if proj.HasExplicitStartTime && !proj.PlannedStart.IsZero() {
				hh, mm = proj.PlannedStart.Hour(), proj.PlannedStart.Minute()
			}
			baseStart = time.Date(stepMeta.explicitDate.Year(), stepMeta.explicitDate.Month(), stepMeta.explicitDate.Day(), hh, mm, 0, 0, loc)
		}

		switch {
		case !stepMeta.explicitAtTime.IsZero():
			tc = TimeFixed
			plannedAt = stepMeta.explicitAtTime
		case sn.DayOffset != nil && !proj.PlannedStart.IsZero():
			d := proj.PlannedStart.AddDate(0, 0, *sn.DayOffset)
			if sn.WindowSpec != "" {
				if sT, eT, ok := parseWindowHHMMRange(d, sn.WindowSpec, loc); ok {
					tc = TimeWindow
					plannedAt = sT
					windowEnd = eT
					break
				}
			}
			hh, mm := proj.PlannedStart.Hour(), proj.PlannedStart.Minute()
			tc = TimeRelative
			if sn.FixedTimeHHMM != "" {
				if ph, pm, ok := parseHHMM(sn.FixedTimeHHMM); ok {
					hh, mm = ph, pm
					tc = TimeFixed
				}
			}
			plannedAt = time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, loc)
		case sn.WindowSpec != "" && !baseStart.IsZero():
			if sT, eT, ok := parseWindowHHMMRange(baseStart, sn.WindowSpec, loc); ok {
				tc = TimeWindow
				plannedAt = sT
				windowEnd = eT
			}
		case sn.FixedTimeHHMM != "" && !baseStart.IsZero():
			if hh, mm, ok := parseHHMM(sn.FixedTimeHHMM); ok {
				tc = TimeFixed
				plannedAt = time.Date(baseStart.Year(), baseStart.Month(), baseStart.Day(), hh, mm, 0, 0, loc)
			}
		case sn.RelativeAfter != "":
			if refA, oSec, pKey, ok := parseRelativeAfterSpec(doc, sn.RelativeAfter); ok {
				tc = TimeRelative
				depAnchor = refA
				offSec = oSec
				hasRel = true
				if pKey != "" {
					depParam = pKey
				}
			}
		case hasWinTimer:
			tc = TimeRelative
			depAnchor = winTimerRefAnchor
			offSec = winTimerOffSec
			hasRel = true
		case !stepMeta.explicitDate.IsZero():
			tc = TimeUnscheduled
			plannedAt = time.Date(stepMeta.explicitDate.Year(), stepMeta.explicitDate.Month(), stepMeta.explicitDate.Day(), 9, 0, 0, 0, loc)
		case (i == 0 || strings.EqualFold(sn.Anchor, "t0")) && !proj.PlannedStart.IsZero():
			plannedAt = proj.PlannedStart
			if proj.HasExplicitStartTime {
				tc = TimeFixed
			} else {
				tc = TimeUnscheduled
			}
		}

		if sn.Anchor != "" && !plannedAt.IsZero() && anchorPlanned[sn.Anchor].IsZero() {
			anchorPlanned[sn.Anchor] = plannedAt
		}
		if sn.Anchor != "" && hasRel && depAnchor != "" {
			stepAnchorDep[sn.Anchor] = depAnchor
		}
		relSpecs[i] = stepRelSpec{
			anchor:      sn.Anchor,
			depAnchor:   depAnchor,
			offSec:      offSec,
			hasRelative: hasRel,
			stepActual:  stepActual,
		}

		proj.Steps = append(proj.Steps, ScheduledStep{
			StepID:          sn.ID,
			Number:          sn.Number,
			Title:           sn.Title,
			Anchor:          sn.Anchor,
			ActionKind:      ak,
			TimeConstraint:  tc,
			Status:          stStatus,
			PlannedAt:       plannedAt,
			WindowEnd:       windowEnd,
			ActualAt:        stepActual,
			CompletedAt:     stepCompletedAt,
			DayOffset:       sn.DayOffset,
			DurationSec:     stepDurationSec,
			HandsOnSec:      handsOnSum,
			DependsOnAnchor: depAnchor,
			DependsOnParam:  depParam,
			ChecksDone:      sn.ChecksDone,
			ChecksTotal:     sn.ChecksTotal,
			HasRunningTimer: hasRunningTimer,
			RunningTimerID:  runningTimerID,
			Observations:    obs,
		})
	}

	// Pass 2: Detect cycles in stepAnchor -> depAnchor graph (P1-06)
	cyclicAnchors := map[string]bool{}
	for a := range stepAnchorDep {
		seen := map[string]bool{}
		cur := a
		for cur != "" {
			if seen[cur] {
				cyclicAnchors[a] = true
				break
			}
			seen[cur] = true
			cur = stepAnchorDep[cur]
		}
	}
	for i := range proj.Steps {
		rs := relSpecs[i]
		if rs.hasRelative && ((rs.anchor != "" && cyclicAnchors[rs.anchor]) || (rs.depAnchor != "" && cyclicAnchors[rs.depAnchor])) {
			proj.Steps[i].CyclicDependency = true
		}
	}

	// Pass 3: Bounded fixed-point propagation for multi-hop, forward-ref, and transitive ForecastAt.
	for iter := 0; iter < len(proj.Steps)+2; iter++ {
		changed := false
		for i := range proj.Steps {
			st := &proj.Steps[i]
			rs := relSpecs[i]
			if !rs.hasRelative || st.CyclicDependency || rs.depAnchor == "" {
				continue
			}
			if st.PlannedAt.IsZero() {
				if baseP := anchorPlanned[rs.depAnchor]; !baseP.IsZero() {
					st.PlannedAt = baseP.Add(time.Duration(rs.offSec) * time.Second)
					changed = true
					if rs.anchor != "" && anchorPlanned[rs.anchor].IsZero() {
						anchorPlanned[rs.anchor] = st.PlannedAt
					}
				}
			}
			if rs.stepActual.IsZero() && st.Status != StepCompleted && st.Status != StepSkipped {
				baseF := anchorActual[rs.depAnchor]
				if baseF.IsZero() {
					baseF = anchorForecast[rs.depAnchor]
				}
				if !baseF.IsZero() {
					cand := baseF.Add(time.Duration(rs.offSec) * time.Second)
					if !cand.Equal(st.ForecastAt) {
						st.ForecastAt = cand
						changed = true
						if rs.anchor != "" && anchorActual[rs.anchor].IsZero() {
							anchorForecast[rs.anchor] = cand
						}
					}
				}
			}
		}
		if !changed {
			break
		}
	}

	// Pass 4: Project explicit SC-22 schedule_calendar timer events (and recurrences) into proj.Steps.
	if !proj.PlannedStart.IsZero() {
		flat, _ := flattenModules(doc.Modules)
		for _, m := range flat {
			if m.Kind != "timer" || !IsScheduleCalendarTimer(m.Data) {
				continue
			}
			cal, ok := ParseScheduleCalendarFromTimer(m.Data)
			if !ok {
				continue
			}
			for _, ev := range cal.Events {
				stepDays := []int{ev.DayOffset}
				if ev.RecurrenceDays > 0 && cal.TotalDays > ev.DayOffset {
					for d := ev.DayOffset + ev.RecurrenceDays; d <= cal.TotalDays; d += ev.RecurrenceDays {
						stepDays = append(stepDays, d)
					}
				}
				stStatus := StepPending
				switch strings.ToLower(strings.TrimSpace(ev.Status)) {
				case "done", "completed":
					stStatus = StepCompleted
				case "skipped":
					stStatus = StepSkipped
				}
				durSec := ev.DurationMin * 60
				if durSec < 0 {
					durSec = 0
				}
				for idx, d := range stepDays {
					dd := d
					evDate := proj.PlannedStart.AddDate(0, 0, dd)
					hh, mm := proj.PlannedStart.Hour(), proj.PlannedStart.Minute()
					if ev.TimeOfDay != "" {
						if ph, pm, ok := parseHHMM(ev.TimeOfDay); ok {
							hh, mm = ph, pm
						}
					}
					plannedAt := time.Date(evDate.Year(), evDate.Month(), evDate.Day(), hh, mm, 0, 0, loc)
					stepID := m.ID + ":" + ev.ID
					title := ev.Name
					if idx > 0 {
						stepID = fmt.Sprintf("%s:%s:d%d", m.ID, ev.ID, dd)
						prefix := fmt.Sprintf("D%d", dd)
						trimmedName := strings.TrimSpace(ev.Name)
						if !strings.HasPrefix(strings.ToUpper(trimmedName), prefix) {
							title = fmt.Sprintf("%s · %s", prefix, trimmedName)
						}
					}
					isEvWait := strings.EqualFold(ev.Action, "wait") ||
						strings.EqualFold(ev.EventKind, "wait") ||
						strings.EqualFold(ev.EventKind, "incubation")
					evAction := ActionActive
					evHandsOn := durSec
					if isEvWait {
						evAction = ActionWait
						evHandsOn = 0
					}
					proj.Steps = append(proj.Steps, ScheduledStep{
						StepID:         stepID,
						Number:         fmt.Sprintf("D%d", dd),
						Title:          title,
						ActionKind:     evAction,
						TimeConstraint: TimeRelative,
						Status:         stStatus,
						PlannedAt:      plannedAt,
						DayOffset:      &dd,
						DurationSec:    durSec,
						HandsOnSec:     evHandsOn,
					})
				}
			}
		}
	}
	return proj
}

// SelectResumeStep chooses the deterministic human-actionable resume step for
// "继续运行" (`OpenExperimentIntent`), never letting a passive wait timer preempt
// an actionable step that needs human attention today.
func SelectResumeStep(proj ScheduleProjection, now time.Time) *ScheduledStep {
	if len(proj.Steps) == 0 {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	loc := now.Location()
	endOfToday := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, loc)

	// 1. Due or overdue human-actionable step (preferring in_progress over pending)
	var firstDuePending *ScheduledStep
	for i := range proj.Steps {
		st := &proj.Steps[i]
		if st.Status == StepCompleted || st.Status == StepSkipped || st.ActionKind == ActionWait {
			continue
		}
		eff := EffectiveTime(*st)
		if !eff.IsZero() && !eff.After(endOfToday) {
			if st.Status == StepInProgress {
				return st
			}
			if firstDuePending == nil {
				firstDuePending = st
			}
		}
	}
	if firstDuePending != nil {
		return firstDuePending
	}

	// 2. Any in-progress human-actionable step
	for i := range proj.Steps {
		st := &proj.Steps[i]
		if st.Status == StepInProgress && st.ActionKind != ActionWait {
			return st
		}
	}

	// 3. First pending human-actionable step
	for i := range proj.Steps {
		st := &proj.Steps[i]
		if st.Status == StepPending && st.ActionKind != ActionWait {
			return st
		}
	}

	// 4. Fallback: running passive wait step if nothing human-actionable remains
	for i := range proj.Steps {
		st := &proj.Steps[i]
		if st.Status != StepCompleted && st.Status != StepSkipped && st.HasRunningTimer {
			return st
		}
	}
	return nil
}

func parseStepObservations(src string, sn *StepNode) []StepObservation {
	if sn == nil || sn.LineStart < 0 || sn.ScopeEnd <= sn.LineStart || sn.ScopeEnd > len(src) {
		return nil
	}
	scope := src[sn.LineStart:sn.ScopeEnd]
	baseLine := 1 + strings.Count(src[:sn.LineStart], "\n")
	lines := strings.Split(strings.ReplaceAll(scope, "\r\n", "\n"), "\n")
	var out []StepObservation
	for idx, ln := range lines {
		m := reObsCalloutLine.FindStringSubmatch(strings.TrimSpace(ln))
		if m == nil {
			continue
		}
		rawKind := strings.ToLower(strings.TrimSpace(m[1]))
		kind := "observation"
		if rawKind == "dev" || rawKind == "deviation" {
			kind = "deviation"
		}
		body := strings.TrimSpace(m[2])
		ts := ""
		if sepIdx := strings.Index(body, "·"); sepIdx > 0 {
			candTS := strings.TrimSpace(body[:sepIdx])
			if strings.Contains(candTS, ":") {
				ts = candTS
				body = strings.TrimSpace(body[sepIdx+len("·"):])
			}
		}
		if body == "" {
			continue
		}
		out = append(out, StepObservation{
			StepID:    sn.ID,
			StepTitle: sn.Title,
			Timestamp: ts,
			Kind:      kind,
			Content:   body,
			Line:      baseLine + idx,
		})
	}
	return out
}

type stepExtraMeta struct {
	explicitActual    time.Time
	explicitCompleted time.Time
	explicitDate      time.Time
	explicitAtTime    time.Time
	explicitStatus    StepStatus
}

func parseStepExtraMeta(doc *Document, sn *StepNode, loc *time.Location) stepExtraMeta {
	var out stepExtraMeta
	if doc == nil || sn == nil {
		return out
	}
	if sn.SourceKind == "module" {
		for _, m := range doc.Modules {
			if m.Kind == "step" && m.ID == sn.ID {
				switch strings.ToLower(strings.TrimSpace(textValue(m.Data, "status"))) {
				case "completed", "done":
					out.explicitStatus = StepCompleted
				case "in_progress":
					out.explicitStatus = StepInProgress
				case "skipped":
					out.explicitStatus = StepSkipped
				case "pending":
					out.explicitStatus = StepPending
				}
				if ts, ok := parseFlexibleTime(firstNonEmpty(textValue(m.Data, "actual_at"), textValue(m.Data, "started_at")), loc); ok {
					out.explicitActual = ts
				}
				if ts, ok := parseFlexibleTime(textValue(m.Data, "completed_at"), loc); ok {
					out.explicitCompleted = ts
				}
				if d, ok := parseDateOnlyYMD(firstNonEmpty(textValue(m.Data, "scheduled_date"), textValue(m.Data, "date")), loc); ok {
					out.explicitDate = d
				}
				if ts, ok := parseFlexibleTime(firstNonEmpty(textValue(m.Data, "planned_at"), textValue(m.Data, "scheduled_at")), loc); ok {
					out.explicitAtTime = ts
				}
				break
			}
		}
		return out
	}
	if sn.SourceKind != "heading" || sn.LineStart < 0 || sn.LineEnd > len(doc.Source) || sn.LineEnd <= sn.LineStart {
		return out
	}
	hs, ok := ParseHeadingStepLine(doc.Source[sn.LineStart:sn.LineEnd])
	if !ok || hs.AttrStart < 0 || hs.AttrEnd <= hs.AttrStart+1 {
		return out
	}
	attrContent := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(hs.RawAttr, "{"), "}"))
	for _, tok := range strings.Fields(attrContent) {
		eq := strings.IndexByte(tok, '=')
		if eq <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(tok[:eq]))
		v := strings.TrimSpace(tok[eq+1:])
		switch k {
		case "actual_at", "started_at":
			if ts, ok := parseFlexibleTime(v, loc); ok {
				out.explicitActual = ts
			}
		case "completed_at":
			if ts, ok := parseFlexibleTime(v, loc); ok {
				out.explicitCompleted = ts
			}
		case "date", "scheduled_date":
			if d, ok := parseDateOnlyYMD(v, loc); ok {
				out.explicitDate = d
			}
		case "at":
			if ts, ok := parseFlexibleTime(v, loc); ok {
				out.explicitAtTime = ts
			} else if d, ok := parseDateOnlyYMD(v, loc); ok && out.explicitDate.IsZero() {
				out.explicitDate = d
			}
		}
	}
	return out
}

func parseFlexibleTime(raw string, loc *time.Location) (time.Time, bool) {
	s := strings.TrimSpace(strings.Trim(raw, `"'`))
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.In(loc), true
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func parseDateOnlyYMD(raw string, loc *time.Location) (time.Time, bool) {
	norm := NormalizeDateYMD(strings.Trim(strings.TrimSpace(raw), `"'`))
	if norm == "" {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", norm, loc)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func parseHHMM(raw string) (hh, mm int, ok bool) {
	norm := NormalizeStartTimeHHMM(raw)
	if norm == "" {
		return 0, 0, false
	}
	parts := strings.Split(norm, ":")
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return h, m, true
}

func parseWindowHHMMRange(baseDate time.Time, spec string, loc *time.Location) (start, end time.Time, ok bool) {
	parts := strings.Split(strings.TrimSpace(spec), "-")
	if len(parts) != 2 {
		return time.Time{}, time.Time{}, false
	}
	sh, sm, ok1 := parseHHMM(parts[0])
	eh, em, ok2 := parseHHMM(parts[1])
	if !ok1 || !ok2 {
		return time.Time{}, time.Time{}, false
	}
	s := time.Date(baseDate.Year(), baseDate.Month(), baseDate.Day(), sh, sm, 0, 0, loc)
	e := time.Date(baseDate.Year(), baseDate.Month(), baseDate.Day(), eh, em, 0, 0, loc)
	if e.Before(s) {
		e = e.AddDate(0, 0, 1)
	}
	return s, e, true
}

func parseRelativeAfterSpec(doc *Document, raw string) (refAnchor string, offSec int, paramKey string, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0, "", false
	}
	refAnchor = "t0"
	durExpr := s
	if strings.HasPrefix(s, "+") {
		durExpr = strings.TrimSpace(s[1:])
	} else if idx := strings.IndexByte(s, '+'); idx >= 0 {
		left := strings.TrimSpace(strings.TrimPrefix(s[:idx], "#"))
		if left != "" {
			refAnchor = left
		}
		durExpr = strings.TrimSpace(s[idx+1:])
	}
	if strings.HasPrefix(durExpr, "@param.") {
		sec, pKey, resolved := resolveParamTimeSeconds(doc, durExpr, durExpr)
		if !resolved {
			return refAnchor, 0, pKey, false
		}
		return refAnchor, sec, pKey, true
	}
	sec, parsed := parseDurationTokenSec(durExpr)
	if !parsed {
		return "", 0, "", false
	}
	return refAnchor, sec, "", true
}

func parseDurationTokenSec(expr string) (int, bool) {
	m := reDurToken.FindStringSubmatch(strings.TrimSpace(expr))
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v < 0 {
		return 0, false
	}
	unit := strings.ToLower(m[2])
	switch unit {
	case "d", "day", "days":
		return int(v*86400 + 0.5), true
	case "h", "hr", "hrs", "hour", "hours":
		return int(v*3600 + 0.5), true
	case "m", "min", "mins":
		return int(v*60 + 0.5), true
	case "s", "sec", "secs":
		return int(v + 0.5), true
	}
	return 0, false
}

// FormatForecastSummary returns a concise human-readable time label for UI/test inspection.
func FormatForecastSummary(st ScheduledStep) string {
	eff := EffectiveTime(st)
	if eff.IsZero() {
		return "待安排"
	}
	if !st.ActualAt.IsZero() {
		return fmt.Sprintf("实际 %s", eff.Format("01-02 15:04"))
	}
	if !st.ForecastAt.IsZero() {
		return fmt.Sprintf("预计 %s", eff.Format("01-02 15:04"))
	}
	return fmt.Sprintf("计划 %s", eff.Format("01-02 15:04"))
}

// PlanSnapshotState distinguishes unfrozen experiments, missing/corrupt snapshots, and locked baselines.
type PlanSnapshotState string

const (
	PlanSnapshotUnfrozen PlanSnapshotState = "unfrozen"
	PlanSnapshotMissing  PlanSnapshotState = "missing"
	PlanSnapshotLocked   PlanSnapshotState = "locked"
)

// ReviewStepComparison aligns one step across the frozen original plan and actual execution.
type ReviewStepComparison struct {
	StepID             string
	Number             string
	Title              string
	OriginalTitle      string
	Renamed            bool
	HasOriginal        bool
	AddedAfterFreeze   bool
	DeletedFromCurrent bool
	Status             StepStatus
	OriginalPlannedAt  time.Time
	CurrentPlannedAt   time.Time
	ActualAt           time.Time
	ForecastAt         time.Time
	ChecksDone         int
	ChecksTotal        int
	Observations       []StepObservation
}

// PlanVsActualReview is the strict comparison between a frozen pre-execution plan_snapshot
// and the current execution state (P0-03: never substitutes current plan for missing baseline).
type PlanVsActualReview struct {
	SnapshotState        PlanSnapshotState
	OriginalPlannedStart time.Time
	CurrentPlannedStart  time.Time
	ActualStart          time.Time
	ActualProj           ScheduleProjection
	Steps                []ReviewStepComparison
}

// BuildPlanVsActualReview builds a strict Plan-vs-Actual comparison without silently falling
// back to the current document's plan when the frozen snapshot is missing or unfrozen.
func BuildPlanVsActualReview(actualDoc, pinnedPlanDoc *Document, planSnapshotHash string, now time.Time) PlanVsActualReview {
	actualProj := ProjectSchedule(actualDoc, nil, now)
	rev := PlanVsActualReview{
		SnapshotState:       PlanSnapshotUnfrozen,
		CurrentPlannedStart: actualProj.PlannedStart,
		ActualStart:         actualProj.ActualStart,
		ActualProj:          actualProj,
	}
	if strings.TrimSpace(planSnapshotHash) != "" {
		if pinnedPlanDoc == nil {
			rev.SnapshotState = PlanSnapshotMissing
		} else {
			rev.SnapshotState = PlanSnapshotLocked
		}
	}

	planByStep := map[string]ScheduledStep{}
	var planOrder []ScheduledStep
	if rev.SnapshotState == PlanSnapshotLocked {
		planProj := ProjectSchedule(pinnedPlanDoc, nil, now)
		rev.OriginalPlannedStart = planProj.PlannedStart
		planOrder = planProj.Steps
		for _, ps := range planProj.Steps {
			planByStep[ps.StepID] = ps
		}
	}

	seenInActual := map[string]bool{}
	for _, st := range actualProj.Steps {
		seenInActual[st.StepID] = true
		comp := ReviewStepComparison{
			StepID:           st.StepID,
			Number:           st.Number,
			Title:            st.Title,
			Status:           st.Status,
			CurrentPlannedAt: st.PlannedAt,
			ActualAt:         st.ActualAt,
			ForecastAt:       st.ForecastAt,
			ChecksDone:       st.ChecksDone,
			ChecksTotal:      st.ChecksTotal,
			Observations:     st.Observations,
		}
		if rev.SnapshotState == PlanSnapshotLocked {
			if ps, ok := planByStep[st.StepID]; ok {
				comp.HasOriginal = true
				comp.OriginalTitle = ps.Title
				comp.OriginalPlannedAt = ps.PlannedAt
				if strings.TrimSpace(ps.Title) != "" && strings.TrimSpace(ps.Title) != strings.TrimSpace(st.Title) {
					comp.Renamed = true
				}
			} else {
				comp.AddedAfterFreeze = true
			}
		}
		rev.Steps = append(rev.Steps, comp)
	}

	if rev.SnapshotState == PlanSnapshotLocked {
		for _, ps := range planOrder {
			if seenInActual[ps.StepID] {
				continue
			}
			rev.Steps = append(rev.Steps, ReviewStepComparison{
				StepID:             ps.StepID,
				Number:             ps.Number,
				Title:              ps.Title,
				OriginalTitle:      ps.Title,
				HasOriginal:        true,
				DeletedFromCurrent: true,
				OriginalPlannedAt:  ps.PlannedAt,
			})
		}
	}
	return rev
}
