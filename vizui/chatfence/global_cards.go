package chatfence

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderGlobalCardHeaderActions renders domain-specific quiet action buttons in
// the figure header bar for AsterLab's Phase 2 global control domain cards.
func renderGlobalCardHeaderActions(tok tokens.Tokens, parsed ParsedAsterLabFence, cfg Config) {
	kind := strings.ToLower(strings.TrimSpace(parsed.Kind))
	switch kind {
	case "schedule_calendar", "timeline", "schedule", "calendar_agenda", "calendar":
		target := firstNonEmptyStr(strField(parsed.Data, "source_uri"), "calendar://upcoming")
		renderQuietHeaderBtn(tok, lucide.Calendar(), "打开日历", false, func() {
			dispatchCardAction(cfg, "ui.open", target, nil)
		})

	case "datasheet", "antibody", "reagent_card":
		catNo := firstNonEmptyStr(
			strField(parsed.Data, "catalog_no"),
			strField(parsed.Data, "catalog"),
			strField(parsed.Data, "cat_no"),
			strField(parsed.Data, "sku"),
		)
		refURI := strField(parsed.Data, "source_uri")
		if refURI == "" {
			if catNo != "" {
				refURI = "reagent://" + catNo
			} else if parsed.Title != "" {
				refURI = "reagent://" + parsed.Title
			} else {
				refURI = "reagent://unknown"
			}
		}
		params := map[string]any{"from_reagent": refURI}
		if name := firstNonEmptyStr(strField(parsed.Data, "title"), strField(parsed.Data, "name")); name != "" {
			params["name"] = sanitizeDisplayText(name)
		}
		if catNo != "" {
			params["catalog_no"] = catNo
		}
		if brand := firstNonEmptyStr(strField(parsed.Data, "brand"), strField(parsed.Data, "vendor"), strField(parsed.Data, "manufacturer")); brand != "" {
			params["vendor"] = brand
		}
		renderQuietHeaderBtn(tok, lucide.PackagePlus(), "收入储藏室", false, func() {
			dispatchCardAction(cfg, "ui.prefill_new", "pantry://items", params)
		})

	case "vivarium", "animal_cohort", "vivarium_select":
		cages := parseVivariumCages(parsed.Data)
		codes := make([]string, 0, len(cages))
		for _, c := range cages {
			if c.Code != "" {
				codes = append(codes, c.Code)
			}
		}
		selectURI := strField(parsed.Data, "source_uri")
		if selectURI == "" {
			if len(codes) > 0 {
				selectURI = "vivarium://cages/" + strings.Join(codes, ",")
			} else {
				selectURI = "vivarium://cages"
			}
		}
		var selectParams map[string]any
		if len(codes) > 0 {
			selectParams = map[string]any{"cages": codes}
		}
		renderQuietHeaderBtn(tok, lucide.Crosshair(), "高亮选中", false, func() {
			dispatchCardAction(cfg, "ui.select", selectURI, selectParams)
		})
		renderQuietHeaderBtn(tok, lucide.ExternalLink(), "打开动物房", false, func() {
			dispatchCardAction(cfg, "ui.open", "vivarium://cages", nil)
		})

	case "timer_plan":
		target := firstNonEmptyStr(strField(parsed.Data, "source_uri"), "timer://bench")
		params := buildTimerStartParams(parsed)
		renderQuietHeaderBtn(tok, lucide.Play(), "启动计时器", false, func() {
			dispatchCardAction(cfg, "timer.start", target, params)
		})

	case "krt_table":
		target := firstNonEmptyStr(strField(parsed.Data, "source_uri"), "krt://rows")
		renderQuietHeaderBtn(tok, lucide.ExternalLink(), "打开 KRT", false, func() {
			dispatchCardAction(cfg, "ui.open", target, nil)
		})
	}
}

// =============================================================================
// A1. Multi-Day Protocol Timeline Card (schedule_calendar / timeline / schedule)
// =============================================================================

type timelineEvent struct {
	DayOffset int
	HasDay    bool
	DayBadge  string
	Date      string
	Time      string
	Title     string
	Duration  string
	StepType  string
	State     geo.StatusState
	StateText string
	URI       string
}

func parseTimelineEvents(data map[string]any) []timelineEvent {
	raw := mapSliceField(data, "events", "steps", "milestones", "nodes")
	if len(raw) == 0 {
		return nil
	}
	out := make([]timelineEvent, 0, len(raw))
	for idx, item := range raw {
		dayOffset, hasDay := parseDayOffset(item)
		if !hasDay {
			dayOffset = idx
		}
		dayBadge := strField(item, "day_label")
		if dayBadge == "" {
			dayBadge = fmt.Sprintf("D%d", dayOffset)
		}
		title := sanitizeDisplayText(firstNonEmptyStr(
			strField(item, "title"),
			strField(item, "label"),
			strField(item, "name"),
		))
		if title == "" {
			title = fmt.Sprintf("第 %d 天节点", dayOffset)
		}
		dur := strField(item, "duration")
		if dur == "" {
			if mins := floatField(item, "duration_min", 0); mins > 0 {
				dur = formatMinutesZH(mins)
			}
		}
		st, stText := mapTimelineStatus(firstNonEmptyStr(strField(item, "status"), strField(item, "state")))
		stepType := localizeStepTypeZH(firstNonEmptyStr(
			strField(item, "type"),
			strField(item, "step_type"),
			strField(item, "category"),
		))
		out = append(out, timelineEvent{
			DayOffset: dayOffset,
			HasDay:    hasDay,
			DayBadge:  dayBadge,
			Date:      strField(item, "date"),
			Time:      firstNonEmptyStr(strField(item, "time"), strField(item, "start_time")),
			Title:     title,
			Duration:  dur,
			StepType:  stepType,
			State:     st,
			StateText: stText,
			URI:       firstNonEmptyStr(strField(item, "uri"), strField(item, "source_uri")),
		})
	}
	return out
}

func renderTimelineCard(tok tokens.Tokens, parsed ParsedAsterLabFence, cfg Config) bool {
	events := parseTimelineEvents(parsed.Data)
	if len(events) == 0 {
		return false
	}

	anchor := firstNonEmptyStr(strField(parsed.Data, "anchor_date"), strField(parsed.Data, "start_date"))
	minDay, maxDay := events[0].DayOffset, events[0].DayOffset
	hasShifted := false
	for _, ev := range events {
		if ev.DayOffset < minDay {
			minDay = ev.DayOffset
		}
		if ev.DayOffset > maxDay {
			maxDay = ev.DayOffset
		}
		if ev.State == geo.StatusOverdue || ev.State == geo.StatusBlocked {
			hasShifted = true
		}
	}
	spanDays := maxDay - minDay + 1
	if spanDays < 1 {
		spanDays = 1
	}

	// Build up to 8 horizontal StepRail nodes (merging same-day events if needed).
	nodes := buildTimelineRailNodes(events, 8)
	fallbackURI := firstNonEmptyStr(strField(parsed.Data, "source_uri"), "calendar://upcoming")

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		// Top anchor & span metadata pill bar.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
				if anchor != "" {
					renderTonePill(tok, "起始日 "+anchor, tok.Fill1, tok.Text, true)
				}
				spanLabel := fmt.Sprintf("跨度 D%d–D%d · 共 %d 天 · %d 个节点", minDay, maxDay, spanDays, len(events))
				renderTonePill(tok, spanLabel, tok.Fill1.Alpha(0.65), tok.TextMuted, false)
			})
			if hasShifted {
				renderTonePill(tok, "含顺延节点", tok.WarningBg, tok.WarningText, false)
			}
		})

		// Geometric horizontal StepRail.
		ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12), float32(tok.Spacing8)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Fill1.Alpha(0.38)),
			s.BorderWidth(1),
			s.BorderColor(tok.Line1),
		).Children(func() {
			geo.StepRail(
				tok,
				nodes,
				geo.WithStepAxis(geo.AxisHorizontal),
				geo.WithSignalDoneNodes(),
				geo.WithStepRailLabel("多天实验节点标尺"),
			)
		})

		// Compact chronological schedule rows inside a single hairline-divided container.
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.BorderWidth(1),
			s.BorderColor(tok.Line1),
			s.Overflow(s.Clip),
		).Children(func() {
			for i, ev := range events {
				ev := ev
				if i > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
				}
				rowBg := s.Transparent
				if ev.State == geo.StatusActive {
					rowBg = tok.Fill1.Alpha(0.45)
				} else if ev.State == geo.StatusOverdue || ev.State == geo.StatusBlocked {
					rowBg = tok.WarningBg.Alpha(0.55)
				}
				destURI := firstNonEmptyStr(ev.URI, fallbackURI)
				ui.ButtonBase().
					Label(ev.DayBadge + " " + ev.Title).
					Style(
						s.Direction(s.Horizontal),
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Background(rowBg),
						s.BorderWidth(0),
						s.Hover(s.Background(tok.ElementHover)),
						s.Cursor(s.CursorPointer),
						s.Gap(float32(tok.Spacing8)),
					).
					Children(func() {
						// Day offset badge.
						badgeBg := tok.Fill1
						badgeFg := tok.TextMuted
						if ev.State == geo.StatusActive {
							badgeBg = tok.Accent
							badgeFg = tok.AccentText
						} else if ev.State == geo.StatusOverdue || ev.State == geo.StatusBlocked {
							badgeBg = tok.WarningBg
							badgeFg = tok.WarningText
						}
						ui.Box().Style(
							s.MinWidth(34),
							s.Padding(tok.Space(0.5), float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(badgeBg),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.NoShrink(true),
						).Children(func() {
							ui.Text(ev.DayBadge).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontWeight(s.Semibold),
								s.FontFeatures("tnum"),
								s.TextColor(badgeFg),
								s.SingleLine(true),
							)
						})

						// Optional time slot.
						if ev.Time != "" {
							ui.Text(ev.Time).Style(
								s.Width(44),
								s.NoShrink(true),
								s.FontSize(float32(tok.TextMeta)),
								s.FontFeatures("tnum"),
								s.TextColor(tok.TextMuted),
								s.SingleLine(true),
							)
						}

						// Event title.
						titleWeight := s.Regular
						if ev.State == geo.StatusActive {
							titleWeight = s.Semibold
						}
						ui.Text(ev.Title).Style(
							s.FontSize(float32(tok.TextData)),
							s.FontWeight(titleWeight),
							s.TextColor(tok.Text),
							s.Grow(1),
							s.MinWidth(0),
							s.SingleLine(true),
							s.Ellipsis("…"),
						)

						// Duration text.
						if ev.Duration != "" {
							ui.Text(ev.Duration).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontFeatures("tnum"),
								s.TextColor(tok.TextMuted),
								s.NoShrink(true),
								s.SingleLine(true),
							)
						}

						// Step type calm tag.
						if ev.StepType != "" {
							renderTonePill(tok, ev.StepType, tok.Fill1.Alpha(0.75), tok.TextMuted, false)
						}

						// Status glyph + quiet status word.
						ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
							geo.StatusGlyph(tok, ev.State, geo.WithStatusSize(12), geo.WithSignalDone(), geo.WithStatusLabel(ev.StateText))
							stCol := tok.TextMuted
							if ev.State == geo.StatusActive {
								stCol = tok.Text
							} else if ev.State == geo.StatusOverdue || ev.State == geo.StatusBlocked {
								stCol = tok.WarningText
							} else if ev.State == geo.StatusDone {
								stCol = tok.SuccessText
							}
							ui.Text(ev.StateText).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.TextColor(stCol),
								s.SingleLine(true),
							)
						})
					}).
					OnClick(func() {
						dispatchCardAction(cfg, "ui.open", destURI, nil)
					})
			}
		})
	})
	return true
}

func buildTimelineRailNodes(events []timelineEvent, maxNodes int) []geo.StepRailNode {
	if len(events) == 0 {
		return nil
	}
	if len(events) <= maxNodes {
		nodes := make([]geo.StepRailNode, 0, len(events))
		for _, ev := range events {
			meta := firstNonEmptyStr(ev.Date, ev.Time, ev.Duration)
			shortTitle := truncateRunes(ev.Title, 8)
			label := ev.DayBadge
			if shortTitle != "" {
				label = ev.DayBadge + " · " + shortTitle
			}
			nodes = append(nodes, geo.StepRailNode{
				Index:  ev.DayBadge,
				Label:  label,
				Meta:   meta,
				State:  ev.State,
				Active: ev.State == geo.StatusActive,
			})
		}
		return nodes
	}
	// Group by day badge if there are more than maxNodes events.
	var order []string
	grouped := make(map[string][]timelineEvent)
	for _, ev := range events {
		if _, exists := grouped[ev.DayBadge]; !exists {
			order = append(order, ev.DayBadge)
		}
		grouped[ev.DayBadge] = append(grouped[ev.DayBadge], ev)
	}
	if len(order) > maxNodes {
		order = order[:maxNodes]
	}
	nodes := make([]geo.StepRailNode, 0, len(order))
	for _, key := range order {
		list := grouped[key]
		st := list[0].State
		for _, ev := range list {
			if ev.State == geo.StatusActive {
				st = geo.StatusActive
				break
			}
			if ev.State == geo.StatusOverdue || ev.State == geo.StatusBlocked {
				st = ev.State
			}
		}
		meta := fmt.Sprintf("%d 项", len(list))
		if list[0].Date != "" {
			meta = list[0].Date
		}
		nodes = append(nodes, geo.StepRailNode{
			Index:  key,
			Label:  key,
			Meta:   meta,
			State:  st,
			Active: st == geo.StatusActive,
		})
	}
	return nodes
}

// =============================================================================
// A2. Calendar Agenda Projection Card (calendar_agenda / calendar)
// =============================================================================

type agendaEvent struct {
	Date        string
	Weekday     string
	Title       string
	StartHour   float64
	EndHour     float64
	Domain      string
	Overlap     bool
	OverlapNote string
	URI         string
}

type agendaDayGroup struct {
	Date    string
	Weekday string
	Events  []agendaEvent
}

func parseAgendaDays(data map[string]any) ([]agendaDayGroup, int) {
	var flat []agendaEvent

	// Support pre-grouped `days: [{date, weekday, events: [...]}]`
	if dayMaps := mapSliceField(data, "days"); len(dayMaps) > 0 {
		for _, dm := range dayMaps {
			d := strField(dm, "date")
			wd := firstNonEmptyStr(strField(dm, "weekday"), strField(dm, "day_label"), chineseWeekday(d))
			for _, em := range mapSliceField(dm, "events", "items") {
				ev := parseSingleAgendaEvent(em, d, wd)
				if ev.Title != "" {
					flat = append(flat, ev)
				}
			}
		}
	}

	// Support flat `events: [...]`
	if len(flat) == 0 {
		for _, em := range mapSliceField(data, "events", "items", "agenda") {
			ev := parseSingleAgendaEvent(em, strField(em, "date"), "")
			if ev.Title != "" {
				flat = append(flat, ev)
			}
		}
	}

	if len(flat) == 0 {
		return nil, 0
	}

	order := make([]string, 0)
	byDate := make(map[string]*agendaDayGroup)
	for _, ev := range flat {
		key := ev.Date
		if key == "" {
			key = "未定日期"
		}
		grp, ok := byDate[key]
		if !ok {
			grp = &agendaDayGroup{
				Date:    key,
				Weekday: firstNonEmptyStr(ev.Weekday, chineseWeekday(key)),
			}
			byDate[key] = grp
			order = append(order, key)
		}
		grp.Events = append(grp.Events, ev)
	}

	// Auto-detect overlaps within each day in addition to explicit overlap:true flags.
	overlapCount := 0
	groups := make([]agendaDayGroup, 0, len(order))
	for _, key := range order {
		grp := byDate[key]
		for i := range grp.Events {
			for j := i + 1; j < len(grp.Events); j++ {
				a, b := &grp.Events[i], &grp.Events[j]
				if a.EndHour > b.StartHour && b.EndHour > a.StartHour {
					a.Overlap = true
					b.Overlap = true
				}
			}
		}
		for _, ev := range grp.Events {
			if ev.Overlap {
				overlapCount++
			}
		}
		groups = append(groups, *grp)
	}
	return groups, overlapCount
}

func parseSingleAgendaEvent(em map[string]any, defaultDate, defaultWeekday string) agendaEvent {
	d := firstNonEmptyStr(strField(em, "date"), defaultDate)
	wd := firstNonEmptyStr(strField(em, "weekday"), strField(em, "day_label"), defaultWeekday, chineseWeekday(d))
	sh := parseHourValue(em, "start_hour", "start_time", 9.0)
	eh := parseHourValue(em, "end_hour", "end_time", sh+1.0)
	if eh <= sh {
		eh = sh + 0.5
	}
	return agendaEvent{
		Date:        d,
		Weekday:     wd,
		Title:       sanitizeDisplayText(firstNonEmptyStr(strField(em, "title"), strField(em, "label"), strField(em, "name"))),
		StartHour:   sh,
		EndHour:     eh,
		Domain:      localizeCalendarDomainZH(firstNonEmptyStr(strField(em, "domain"), strField(em, "category"), strField(em, "type"))),
		Overlap:     boolField(em, "overlap", false) || boolField(em, "conflict", false),
		OverlapNote: sanitizeDisplayText(firstNonEmptyStr(strField(em, "overlap_note"), strField(em, "conflict_note"), strField(em, "note"))),
		URI:         firstNonEmptyStr(strField(em, "uri"), strField(em, "source_uri")),
	}
}

func renderCalendarAgendaCard(tok tokens.Tokens, parsed ParsedAsterLabFence, cfg Config) bool {
	// If this is a day_offset multi-day plan tagged as "calendar", route to timeline.
	if evs := mapSliceField(parsed.Data, "events"); len(evs) > 0 {
		hasDatedHours := false
		for _, e := range evs {
			if strField(e, "date") != "" || floatField(e, "start_hour", -1) >= 0 || strField(e, "start_time") != "" {
				hasDatedHours = true
				break
			}
		}
		if !hasDatedHours {
			return renderTimelineCard(tok, parsed, cfg)
		}
	}

	groups, overlapEvents := parseAgendaDays(parsed.Data)
	if len(groups) == 0 {
		return false
	}

	winStart := floatField(parsed.Data, "window_start_hour", 8.0)
	winEnd := floatField(parsed.Data, "window_end_hour", 22.0)
	if winEnd <= winStart {
		winStart, winEnd = 8.0, 22.0
	}
	fallbackURI := firstNonEmptyStr(strField(parsed.Data, "source_uri"), "calendar://upcoming")

	totalEvents := 0
	for _, g := range groups {
		totalEvents += len(g.Events)
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		// Top circadian window header & conflict notice.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
				windowLbl := fmt.Sprintf("昼夜视窗 %s–%s", formatHourHM(winStart), formatHourHM(winEnd))
				renderTonePill(tok, windowLbl, tok.Fill1, tok.Text, true)
				renderTonePill(tok, fmt.Sprintf("%d 天 · %d 项日程", len(groups), totalEvents), tok.Fill1.Alpha(0.65), tok.TextMuted, false)
			})
			if overlapEvents > 0 {
				renderTonePill(tok, fmt.Sprintf("时段重叠（%d 项）", overlapEvents), tok.WarningBg, tok.WarningText, false)
			}
		})

		// Grouped dates with 08:00–22:00 proportional circadian band + clickable rows.
		for _, grp := range groups {
			grp := grp
			ui.Column().Style(
				s.Width(s.Fill),
				s.Radius(float32(tok.ControlRadius)),
				s.BorderWidth(1),
				s.BorderColor(tok.Line1),
				s.Overflow(s.Clip),
			).Children(func() {
				// Date header + circadian overview ruler.
				dateLabel := grp.Date
				if grp.Weekday != "" {
					dateLabel = grp.Date + " · " + grp.Weekday
				}
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Background(tok.Fill1.Alpha(0.45)),
					s.Gap(float32(tok.Spacing4)),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(float32(tok.Spacing8)),
					).Children(func() {
						ui.Text(dateLabel).Style(
							s.FontSize(float32(tok.TextData)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
							s.SingleLine(true),
						)
						ui.Text(fmt.Sprintf("%d 项", len(grp.Events))).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
							s.SingleLine(true),
						)
					})
					renderDayCircadianOverviewBar(tok, grp.Events, winStart, winEnd)
				})

				// Clickable event rows.
				for _, ev := range grp.Events {
					ev := ev
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
					rowBg := s.Transparent
					if ev.Overlap {
						rowBg = tok.WarningBg
					}
					destURI := firstNonEmptyStr(ev.URI, fallbackURI)
					ui.ButtonBase().
						Label(ev.Title).
						Style(
							s.Direction(s.Horizontal),
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
							s.Background(rowBg),
							s.BorderWidth(0),
							s.Hover(s.Background(tok.ElementHover)),
							s.Cursor(s.CursorPointer),
							s.Gap(float32(tok.Spacing8)),
						).
						Children(func() {
							// Time window text.
							timeRange := fmt.Sprintf("%s–%s", formatHourHM(ev.StartHour), formatHourHM(ev.EndHour))
							ui.Text(timeRange).Style(
								s.Width(86),
								s.NoShrink(true),
								s.FontSize(float32(tok.TextMeta)),
								s.FontWeight(s.Medium),
								s.FontFeatures("tnum"),
								s.TextColor(tok.TextMuted),
								s.SingleLine(true),
							)

							// Title + optional overlap annotation.
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.MinWidth(0)).Children(func() {
									ui.Text(ev.Title).Style(
										s.FontSize(float32(tok.TextData)),
										s.FontWeight(s.Medium),
										s.TextColor(tok.Text),
										s.MinWidth(0),
										s.SingleLine(true),
										s.Ellipsis("…"),
									)
									if ev.Overlap {
										renderTonePill(tok, "重叠", tok.Surface.Alpha(0.75), tok.WarningText, false)
									}
								})
								if ev.OverlapNote != "" {
									noteCol := tok.TextMuted
									if ev.Overlap {
										noteCol = tok.WarningText
									}
									ui.Text(ev.OverlapNote).Style(
										s.FontSize(float32(tok.TextMeta)),
										s.TextColor(noteCol),
										s.SingleLine(true),
										s.Ellipsis("…"),
									)
								}
							})

							// Inline proportional 08:00–22:00 mini circadian bar.
							renderInlineCircadianBar(tok, ev.StartHour, ev.EndHour, winStart, winEnd, ev.Overlap)

							// Domain badge (实验 / 动物房 / 试剂).
							renderTonePill(tok, ev.Domain, tok.Surface, tok.TextMuted, true)
						}).
						OnClick(func() {
							dispatchCardAction(cfg, "ui.open", destURI, nil)
						})
				}
			})
		}
	})
	return true
}

func renderDayCircadianOverviewBar(tok tokens.Tokens, events []agendaEvent, winStart, winEnd float64) {
	span := winEnd - winStart
	if span <= 0 {
		span = 14
	}
	evs := make([]agendaEvent, len(events))
	copy(evs, events)

	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		// GPU circadian band showing evening tint + event spans + overlap tint.
		ui.Box().Style(s.Width(s.Fill), s.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			trackR := ui.Rect{X: r.X, Y: r.Y + 2, W: r.W, H: r.H - 4}
			p.Fill(trackR, tok.Fill2.Alpha(0.75), float32(tok.PillRadius))

			// Evening zone (>= 18:00) subtle cool twilight wash.
			if winEnd > 18 && winStart < 18 {
				evStart := float32((18.0 - winStart) / span)
				ex := trackR.X + trackR.W*evStart
				p.Fill(ui.Rect{X: ex, Y: trackR.Y, W: trackR.X + trackR.W - ex, H: trackR.H}, tok.Fill3.Alpha(0.65), float32(tok.PillRadius))
			}

			// Subtle 2-hour grid ticks (10, 12, 14, 16, 18, 20).
			for h := math.Ceil(winStart/2)*2 + 2; h < winEnd; h += 2 {
				fx := float32((h - winStart) / span)
				tx := trackR.X + trackR.W*fx
				p.Line(tx, trackR.Y, tx, trackR.Y+trackR.H, 1, tok.Line1)
			}

			// Event spans.
			for _, ev := range evs {
				sFrac := clampFrac((ev.StartHour - winStart) / span)
				eFrac := clampFrac((ev.EndHour - winStart) / span)
				if eFrac <= sFrac {
					continue
				}
				bx := trackR.X + trackR.W*sFrac
				bw := trackR.W * (eFrac - sFrac)
				if bw < 6 {
					bw = 6
				}
				fillCol := tok.Accent.Alpha(0.78)
				if ev.Overlap {
					fillCol = tok.Warning
				} else if ev.Domain == "动物房" {
					fillCol = tok.InfoText.Alpha(0.75)
				} else if ev.Domain == "试剂" {
					fillCol = tok.TextMuted.Alpha(0.72)
				}
				p.Fill(ui.Rect{X: bx, Y: trackR.Y + 1, W: bw, H: trackR.H - 2}, fillCol, float32(tok.PillRadius))
			}
		})

		// Circadian hour ticks row (08:00, 12:00, 16:00, 20:00, 22:00).
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			for _, h := range []float64{winStart, winStart + span*0.285, winStart + span*0.57, winStart + span*0.857, winEnd} {
				ui.Text(formatHourHM(math.Round(h))).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextPlaceholder),
					s.SingleLine(true),
				)
			}
		})
	})
}

func renderInlineCircadianBar(tok tokens.Tokens, startH, endH, winStart, winEnd float64, overlap bool) {
	span := winEnd - winStart
	if span <= 0 {
		span = 14
	}
	sFrac := clampFrac((startH - winStart) / span)
	eFrac := clampFrac((endH - winStart) / span)
	ui.Box().Style(s.Width(112), s.Height(10), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, tok.Fill2, float32(tok.PillRadius))
		// Midday & evening subtle tick marks (12:00, 18:00).
		for _, mark := range []float64{12, 18} {
			if mark > winStart && mark < winEnd {
				mx := r.X + r.W*float32((mark-winStart)/span)
				p.Line(mx, r.Y+1, mx, r.Y+r.H-1, 1, tok.Line1)
			}
		}
		if eFrac > sFrac {
			bx := r.X + r.W*sFrac
			bw := r.W * (eFrac - sFrac)
			if bw < 6 {
				bw = 6
			}
			col := tok.Text.Alpha(0.76)
			if overlap {
				col = tok.Warning
			}
			p.Fill(ui.Rect{X: bx, Y: r.Y + 1, W: bw, H: r.H - 2}, col, float32(tok.PillRadius))
		}
	})
}

// =============================================================================
// B1. Editorial Lab Note / Datasheet Card (datasheet / antibody / reagent_card)
// =============================================================================

type appDilution struct {
	App   string
	Ratio string
}

func renderDatasheetCard(tok tokens.Tokens, parsed ParsedAsterLabFence, cfg Config) bool {
	d := parsed.Data
	if len(d) == 0 {
		return false
	}

	brand := firstNonEmptyStr(strField(d, "brand"), strField(d, "vendor"), strField(d, "manufacturer"), strField(d, "supplier"))
	catNo := firstNonEmptyStr(strField(d, "catalog_no"), strField(d, "catalog"), strField(d, "cat_no"), strField(d, "sku"))
	rrid := strField(d, "rrid")
	if rrid != "" && !strings.HasPrefix(strings.ToUpper(rrid), "RRID:") {
		rrid = "RRID: " + rrid
	}
	clone := localizeClonalityZH(firstNonEmptyStr(strField(d, "clone"), strField(d, "clonality")))
	storage := firstNonEmptyStr(strField(d, "storage"), strField(d, "storage_temp"))

	host := localizeSpeciesZH(strField(d, "host"))
	reactivity := localizeSpeciesListZH(firstNonEmptyStr(strField(d, "reactivity"), strField(d, "species_reactivity")))
	hostReact := joinNonEmpty(" · ", host, reactivity)
	mw := firstNonEmptyStr(strField(d, "mw"), strField(d, "molecular_weight"), strField(d, "predicted_mw"))
	size := firstNonEmptyStr(strField(d, "size"), strField(d, "pack_size"), strField(d, "spec"))
	conc := firstNonEmptyStr(strField(d, "concentration"), strField(d, "conc"))
	specConc := joinNonEmpty(" · ", size, conc)
	lot := firstNonEmptyStr(strField(d, "lot"), strField(d, "batch"), strField(d, "lot_no"))
	catLot := joinNonEmpty(" · ", catNo, lot)

	dilutions := parseApplicationDilutions(d)
	notes := parseBenchNotes(d)
	productURL := firstNonEmptyStr(strField(d, "source_url"), strField(d, "product_url"), strField(d, "url"))

	// If nothing datasheet-specific is present, fall back cleanly to KV grid.
	if brand == "" && catNo == "" && rrid == "" && len(dilutions) == 0 && len(notes) == 0 {
		return false
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		// 1. Top Metadata Pill Row (Brand·CatNo, RRID, Clone, Storage).
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			if brandCat := joinNonEmpty(" · ", brand, catNo); brandCat != "" {
				renderTonePill(tok, brandCat, tok.Fill1, tok.Text, true)
			}
			if rrid != "" {
				renderTonePill(tok, rrid, tok.Fill1.Alpha(0.75), tok.TextMuted, true)
			}
			if clone != "" {
				renderTonePill(tok, clone, tok.Fill1.Alpha(0.65), tok.TextMuted, true)
			}
			if storage != "" {
				renderTonePill(tok, "保存 "+storage, tok.Fill1.Alpha(0.65), tok.TextMuted, true)
			}
		})

		// 2. Compact 2-Row KPI Spec Strip (2x2 clean hairline grid).
		specRows := [][2][2]string{
			{
				{"宿主 / 反应性", firstNonEmptyStr(hostReact, "—")},
				{"预测分子量", firstNonEmptyStr(mw, "—")},
			},
			{
				{"规格 / 浓度", firstNonEmptyStr(specConc, "—")},
				{"货号 / 批次", firstNonEmptyStr(catLot, "—")},
			},
		}
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Fill1.Alpha(0.45)),
			s.BorderWidth(1),
			s.BorderColor(tok.Line1),
			s.Overflow(s.Clip),
		).Children(func() {
			for rIdx, pair := range specRows {
				if rIdx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
				}
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Gap(float32(tok.Spacing16)),
				).Children(func() {
					for _, cell := range pair {
						ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(cell[0]).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.TextColor(tok.TextMuted),
								s.SingleLine(true),
							)
							ui.Text(cell[1]).Style(
								s.FontSize(float32(tok.TextData)),
								s.FontWeight(s.Medium),
								s.FontFeatures("tnum"),
								s.TextColor(tok.Text),
								s.SingleLine(true),
								s.Ellipsis("…"),
							)
						})
					}
				})
			}
		})

		// 3. Applications Dilution Pill Strip (IF 1:200 · WB 1:1000 · IHC 1:500).
		if len(dilutions) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("推荐稀释比例").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Medium),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
					for _, item := range dilutions {
						ui.Row().Style(
							s.Align(s.Center),
							s.Gap(float32(tok.Spacing8)),
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Surface),
							s.BorderWidth(1),
							s.BorderColor(tok.Line2),
						).Children(func() {
							ui.Text(item.App).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontWeight(s.Medium),
								s.TextColor(tok.TextMuted),
								s.SingleLine(true),
							)
							if item.Ratio != "" {
								ui.Box().Style(s.Width(1), s.Height(10), s.Background(tok.Line2))
								ui.Text(item.Ratio).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontWeight(s.Semibold),
									s.FontFeatures("tnum"),
									s.TextColor(tok.Text),
									s.SingleLine(true),
								)
							}
						})
					}
				})
			})
		}

		// 4. Paper Note Box (bench notes + optional clickable product_url chip).
		if len(notes) > 0 || productURL != "" {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Fill1.Alpha(0.4)),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Overflow(s.Clip),
			).Children(func() {
				// Subtle editorial left rail.
				ui.Box().Style(s.Width(3), s.Height(s.Fill), s.Background(tok.Line3), s.NoShrink(true))
				ui.Column().Style(
					s.Grow(1),
					s.MinWidth(0),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Gap(float32(tok.Spacing4)),
				).Children(func() {
					ui.Text("实验台速记").Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
					)
					for _, note := range notes {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text("•").Style(
								s.FontSize(float32(tok.TextData)),
								s.TextColor(tok.TextPlaceholder),
								s.NoShrink(true),
							)
							ui.Text(note).Style(
								s.FontSize(float32(tok.TextData)),
								s.TextColor(tok.Text),
								s.Grow(1),
								s.MinWidth(0),
							)
						})
					}
					if productURL != "" {
						urlDest := productURL
						ui.Row().Style(s.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
							ui.ButtonBase().
								Label("查看原始说明书").
								Style(
									s.Direction(s.Horizontal),
									s.Align(s.Center),
									s.Gap(float32(tok.Spacing4)),
									s.Padding(tok.Space(0.5), float32(tok.Spacing8)),
									s.Radius(float32(tok.PillRadius)),
									s.Background(tok.Surface),
									s.BorderWidth(1),
									s.BorderColor(tok.Line2),
									s.Hover(s.Background(tok.ElementHover)),
									s.Cursor(s.CursorPointer),
								).
								Children(func() {
									components.IconBoxSized(lucide.ExternalLink(), tok.IconSm, tok.TextMuted)
									ui.Text("原始说明书 · " + compactURLHost(urlDest)).Style(
										s.FontSize(float32(tok.TextMeta)),
										s.TextColor(tok.TextMuted),
										s.SingleLine(true),
									)
								}).
								OnClick(func() {
									dispatchCardAction(cfg, "ui.open", urlDest, nil)
								})
						})
					}
				})
			})
		}
	})
	return true
}

func parseApplicationDilutions(d map[string]any) []appDilution {
	var out []appDilution
	for _, key := range []string{"applications", "dilutions"} {
		v, ok := d[key]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				ratio := strings.TrimSpace(anyToString(x[k]))
				out = append(out, appDilution{App: strings.TrimSpace(k), Ratio: ratio})
			}
		case []any:
			for _, elem := range x {
				switch e := elem.(type) {
				case string:
					parts := strings.Fields(strings.TrimSpace(e))
					if len(parts) >= 2 {
						out = append(out, appDilution{App: parts[0], Ratio: strings.Join(parts[1:], " ")})
					} else if len(parts) == 1 {
						out = append(out, appDilution{App: parts[0]})
					}
				case map[string]any:
					app := firstNonEmptyStr(strField(e, "app"), strField(e, "application"), strField(e, "method"), strField(e, "name"))
					ratio := firstNonEmptyStr(strField(e, "dilution"), strField(e, "ratio"), strField(e, "conc"))
					if app != "" {
						out = append(out, appDilution{App: app, Ratio: ratio})
					}
				}
			}
		}
		if len(out) > 0 {
			break
		}
	}
	return out
}

func parseBenchNotes(d map[string]any) []string {
	var notes []string
	if v := strField(d, "antigen_retrieval"); v != "" {
		notes = append(notes, "抗原修复："+sanitizeDisplayText(v))
	}
	if v := strField(d, "blocking"); v != "" {
		notes = append(notes, "封闭液："+sanitizeDisplayText(v))
	}
	if v := firstNonEmptyStr(strField(d, "caution"), strField(d, "precautions")); v != "" {
		notes = append(notes, "注意事项："+sanitizeDisplayText(v))
	}
	for _, key := range []string{"notes", "bench_notes", "tips"} {
		raw, ok := d[key]
		if !ok || raw == nil {
			continue
		}
		switch x := raw.(type) {
		case string:
			if t := sanitizeDisplayText(x); t != "" {
				notes = append(notes, t)
			}
		case []any:
			for _, item := range x {
				switch it := item.(type) {
				case string:
					if t := sanitizeDisplayText(it); t != "" {
						notes = append(notes, t)
					}
				case map[string]any:
					lbl := sanitizeDisplayText(firstNonEmptyStr(strField(it, "label"), strField(it, "title")))
					txt := sanitizeDisplayText(firstNonEmptyStr(strField(it, "text"), strField(it, "value"), strField(it, "note")))
					if lbl != "" && txt != "" {
						notes = append(notes, lbl+"："+txt)
					} else if txt != "" {
						notes = append(notes, txt)
					}
				}
			}
		}
	}
	return notes
}

// =============================================================================
// B2. Protocol Design Brief Card (protocol_brief / design_note)
// =============================================================================

type briefSection struct {
	Title string
	Items []string
}

func renderProtocolBriefCard(tok tokens.Tokens, parsed ParsedAsterLabFence, _ Config) bool {
	d := parsed.Data
	if len(d) == 0 {
		return false
	}
	objective := sanitizeDisplayText(firstNonEmptyStr(
		strField(d, "objective"),
		strField(d, "summary"),
		strField(d, "goal"),
	))
	tags := strSliceField(d, "tags", "badges")
	var sections []briefSection
	for _, sm := range mapSliceField(d, "sections", "blocks") {
		secTitle := sanitizeDisplayText(firstNonEmptyStr(strField(sm, "title"), strField(sm, "heading"), strField(sm, "name")))
		items := strSliceField(sm, "items", "points", "bullets")
		if len(items) == 0 {
			if body := sanitizeDisplayText(firstNonEmptyStr(strField(sm, "content"), strField(sm, "text"))); body != "" {
				items = []string{body}
			}
		}
		if secTitle != "" || len(items) > 0 {
			sections = append(sections, briefSection{Title: secTitle, Items: items})
		}
	}
	if objective == "" && len(sections) == 0 {
		return false
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		if objective != "" || len(tags) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				if objective != "" {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Gap(float32(tok.Spacing8)),
						s.Align(s.Stretch),
					).Children(func() {
						ui.Box().Style(s.Width(3), s.Radius(float32(tok.PillRadius)), s.Background(tok.Line3), s.NoShrink(true))
						ui.Text(objective).Style(
							s.FontSize(float32(tok.TextBody)),
							s.TextColor(tok.Text),
							s.Grow(1),
							s.MinWidth(0),
						)
					})
				}
				if len(tags) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
						for _, tg := range tags {
							renderTonePill(tok, sanitizeDisplayText(tg), tok.Fill1, tok.TextMuted, true)
						}
					})
				}
			})
		}

		if len(sections) > 0 {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Fill1.Alpha(0.35)),
				s.BorderWidth(1),
				s.BorderColor(tok.Line1),
				s.Overflow(s.Clip),
			).Children(func() {
				for idx, sec := range sections {
					if idx > 0 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
					}
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Gap(float32(tok.Spacing4)),
					).Children(func() {
						if sec.Title != "" {
							ui.Text(sec.Title).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontWeight(s.Semibold),
								s.TextColor(tok.TextMuted),
								s.SingleLine(true),
							)
						}
						for _, item := range sec.Items {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Text("•").Style(
									s.FontSize(float32(tok.TextData)),
									s.TextColor(tok.TextPlaceholder),
									s.NoShrink(true),
								)
								ui.Text(sanitizeDisplayText(item)).Style(
									s.FontSize(float32(tok.TextData)),
									s.TextColor(tok.Text),
									s.Grow(1),
									s.MinWidth(0),
								)
							})
						}
					})
				}
			})
		}
	})
	return true
}

// =============================================================================
// C. Vivarium Animal Screening Cohort Card (vivarium / animal_cohort / vivarium_select)
// =============================================================================

type vivariumCage struct {
	Code        string
	Species     string
	Room        string
	RackPos     string
	Strain      string
	Genotype    string
	AgeWk       string
	WeightG     string
	MaleCount   int
	FemaleCount int
	TotalCount  int
	Capacity    int
	URI         string
}

func parseVivariumCages(data map[string]any) []vivariumCage {
	raw := mapSliceField(data, "cages", "items", "results")
	if len(raw) == 0 {
		return nil
	}
	defaultStrain := strField(data, "strain")
	defaultSpecies := localizeSpeciesZH(firstNonEmptyStr(strField(data, "species"), "mouse"))
	out := make([]vivariumCage, 0, len(raw))
	for _, cm := range raw {
		code := firstNonEmptyStr(strField(cm, "cage_code"), strField(cm, "code"), strField(cm, "id"))
		species := localizeSpeciesZH(firstNonEmptyStr(strField(cm, "species"), defaultSpecies))
		if species == "" {
			species = "小鼠"
		}
		room := strField(cm, "room")
		rack := firstNonEmptyStr(strField(cm, "rack_pos"), strField(cm, "rack"), strField(cm, "position"))
		strain := firstNonEmptyStr(strField(cm, "strain"), defaultStrain)
		genotype := strField(cm, "genotype")

		ageStr := strings.TrimSpace(anyToString(cm["age_wk"]))
		if ageStr == "" {
			ageStr = strings.TrimSpace(anyToString(cm["age_weeks"]))
		}
		if ageStr != "" && !strings.Contains(ageStr, "周") {
			ageStr += " 周"
		}
		wtStr := strings.TrimSpace(anyToString(cm["weight_g"]))
		if wtStr == "" {
			wtStr = strings.TrimSpace(anyToString(cm["weight"]))
		}
		if wtStr != "" && !strings.Contains(strings.ToLower(wtStr), "g") {
			wtStr += " g"
		}

		males := intField(cm, "male_count", intField(cm, "males", 0))
		females := intField(cm, "female_count", intField(cm, "females", 0))
		total := males + females
		if total == 0 {
			total = intField(cm, "count", intField(cm, "animal_count", 0))
			if total > 0 {
				sex := strings.ToLower(firstNonEmptyStr(strField(cm, "sex"), strField(data, "sex")))
				if strings.Contains(sex, "f") || strings.Contains(sex, "雌") {
					females = total
				} else {
					males = total
				}
			}
		}
		capVal := intField(cm, "capacity", 5)
		if capVal < total {
			capVal = total
		}
		if capVal <= 0 {
			capVal = 5
		}
		uri := strField(cm, "uri")
		if uri == "" && code != "" {
			uri = "vivarium://cage/" + code
		}
		out = append(out, vivariumCage{
			Code:        code,
			Species:     species,
			Room:        room,
			RackPos:     rack,
			Strain:      strain,
			Genotype:    genotype,
			AgeWk:       ageStr,
			WeightG:     wtStr,
			MaleCount:   males,
			FemaleCount: females,
			TotalCount:  total,
			Capacity:    capVal,
			URI:         uri,
		})
	}
	return out
}

func renderVivariumCohortCard(tok tokens.Tokens, parsed ParsedAsterLabFence, cfg Config) bool {
	cages := parseVivariumCages(parsed.Data)
	if len(cages) == 0 {
		return false
	}
	d := parsed.Data

	// Build filter chips from filter_tags or structured filter keys.
	filterChips := strSliceField(d, "filter_tags", "filters")
	if len(filterChips) == 0 {
		if st := strField(d, "strain"); st != "" {
			filterChips = append(filterChips, st)
		}
		if sx := localizeSexZH(strField(d, "sex")); sx != "" {
			filterChips = append(filterChips, sx)
		}
		if age := strings.TrimSpace(anyToString(d["age_wk"])); age != "" {
			if !strings.Contains(age, "周") {
				age += " 周龄"
			}
			filterChips = append(filterChips, age)
		}
		if gr := strField(d, "grade"); gr != "" {
			filterChips = append(filterChips, gr)
		}
	}

	totalAnimals := 0
	for _, c := range cages {
		totalAnimals += c.TotalCount
	}
	if explicit := intField(d, "total_animals", intField(d, "total_count", 0)); explicit > 0 {
		totalAnimals = explicit
	}
	totalCages := len(cages)
	if explicit := intField(d, "total_cages", 0); explicit > 0 {
		totalCages = explicit
	}

	complianceText, complianceWarn := formatVivariumCompliance(d)

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		// 1. Top Filter & Summary Bar.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Fill1.Alpha(0.55)),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			// Left filter chips.
			ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				for _, chip := range filterChips {
					renderTonePill(tok, sanitizeDisplayText(chip), tok.Surface, tok.TextMuted, true)
				}
			})

			// Right total KPI + compliance pill.
			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(fmt.Sprintf("%d 只 · %d 笼", totalAnimals, totalCages)).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
					s.SingleLine(true),
				)
				if complianceText != "" {
					if complianceWarn {
						renderTonePill(tok, complianceText, tok.WarningBg, tok.WarningText, false)
					} else {
						renderTonePill(tok, complianceText, tok.SuccessBg, tok.SuccessText, false)
					}
				}
			})
		})

		// 2. Per-Cage Geometric Mini-Cards (single bordered list with hairline dividers).
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.BorderWidth(1),
			s.BorderColor(tok.Line1),
			s.Overflow(s.Clip),
		).Children(func() {
			for idx, cage := range cages {
				cage := cage
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
				}
				rowBg := s.Transparent
				if idx%2 == 1 {
					rowBg = tok.Fill1.Alpha(0.22)
				}
				destURI := firstNonEmptyStr(cage.URI, "vivarium://cages")
				ui.ButtonBase().
					Label(cage.Code + " " + cage.Strain).
					Style(
						s.Direction(s.Horizontal),
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Background(rowBg),
						s.BorderWidth(0),
						s.Hover(s.Background(tok.ElementHover)),
						s.Cursor(s.CursorPointer),
						s.Gap(float32(tok.Spacing12)),
					).
					Children(func() {
						// Left column: species, cage code, room/rack, strain/genotype, age/weight.
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.MinWidth(0)).Children(func() {
								renderTonePill(tok, cage.Species, tok.Fill1, tok.TextMuted, false)
								ui.Text(cage.Code).Style(
									s.FontSize(float32(tok.TextData)),
									s.FontWeight(s.Semibold),
									s.FontFeatures("tnum"),
									s.TextColor(tok.Text),
									s.SingleLine(true),
								)
								if loc := joinNonEmpty(" · ", cage.Room, cage.RackPos); loc != "" {
									ui.Text(loc).Style(
										s.FontSize(float32(tok.TextMeta)),
										s.FontFeatures("tnum"),
										s.TextColor(tok.TextMuted),
										s.SingleLine(true),
									)
								}
							})
							metaParts := joinNonEmpty(" · ",
								joinNonEmpty(" · ", cage.Strain, cage.Genotype),
								joinNonEmpty(" · ", cage.AgeWk, cage.WeightG),
							)
							if metaParts != "" {
								ui.Text(metaParts).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontFeatures("tnum"),
									s.TextColor(tok.TextMuted),
									s.SingleLine(true),
									s.Ellipsis("…"),
								)
							}
						})

						// Right column: individual animal geometric dot array + concise count badge.
						ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.NoShrink(true)).Children(func() {
							renderAnimalDotArray(tok, cage.MaleCount, cage.FemaleCount, cage.Capacity)
							ui.Box().Style(
								s.MinWidth(48),
								s.Padding(tok.Space(0.5), float32(tok.Spacing8)),
								s.Radius(float32(tok.ControlRadius)),
								s.Background(tok.Fill1.Alpha(0.75)),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.NoShrink(true),
							).Children(func() {
								ui.Text(formatCageSexBadge(cage.MaleCount, cage.FemaleCount)).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontWeight(s.Semibold),
									s.FontFeatures("tnum"),
									s.TextColor(tok.Text),
									s.SingleLine(true),
								)
							})
						})
					}).
					OnClick(func() {
						dispatchCardAction(cfg, "ui.open", destURI, map[string]any{"cage_code": cage.Code})
					})
			}
		})

		// 3. Quiet Geometric Dot Legend Footer.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing12))).Children(func() {
				renderAnimalLegendItem(tok, "male", "雄性 ♂")
				renderAnimalLegendItem(tok, "female", "雌性 ♀")
				renderAnimalLegendItem(tok, "empty", "空余笼位（GB 14925）")
			})
			if iacucID := strField(d, "iacuc_id"); iacucID != "" {
				ui.Text(iacucID).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextPlaceholder),
					s.SingleLine(true),
				)
			}
		})
	})
	return true
}

func renderAnimalDotArray(tok tokens.Tokens, males, females, capacity int) {
	slots := capacity
	if slots < males+females {
		slots = males + females
	}
	if slots <= 0 {
		slots = 5
	}
	if slots > 10 {
		slots = 10
	}
	const dotDia float32 = 10
	const dotGap float32 = 5
	totalW := float32(slots)*dotDia + float32(slots-1)*dotGap + 2

	ui.Box().Style(s.Width(totalW), s.Height(14), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		cy := r.Y + r.H/2
		rad := dotDia / 2
		for i := 0; i < slots; i++ {
			cx := r.X + 1 + rad + float32(i)*(dotDia+dotGap)
			switch {
			case i < males:
				// Solid ink dot for male (♂).
				cp := &ui.Path{}
				cp.Circle(cx, cy, rad)
				p.FillPath(cp, tok.Text.Alpha(0.86))
			case i < males+females:
				// Distinct ringed + soft-core dot for female (♀).
				cp := &ui.Path{}
				cp.Circle(cx, cy, rad-0.7)
				p.FillPath(cp, tok.InfoText.Alpha(0.22))
				p.StrokePath(cp, 1.5, tok.InfoText)
				inner := &ui.Path{}
				inner.Circle(cx, cy, 1.8)
				p.FillPath(inner, tok.InfoText)
			default:
				// Faint hollow capacity ring.
				cp := &ui.Path{}
				cp.Circle(cx, cy, rad-0.6)
				p.StrokePath(cp, 1.1, tok.Line2)
			}
		}
	})
}

func renderAnimalLegendItem(tok tokens.Tokens, kind, label string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Box().Style(s.Width(10), s.Height(10), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			rad := float32(4)
			cp := &ui.Path{}
			cp.Circle(cx, cy, rad)
			switch kind {
			case "male":
				p.FillPath(cp, tok.Text.Alpha(0.86))
			case "female":
				p.FillPath(cp, tok.InfoText.Alpha(0.22))
				p.StrokePath(cp, 1.4, tok.InfoText)
				inner := &ui.Path{}
				inner.Circle(cx, cy, 1.4)
				p.FillPath(inner, tok.InfoText)
			default:
				p.StrokePath(cp, 1.1, tok.Line2)
			}
		})
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
			s.SingleLine(true),
		)
	})
}

func formatCageSexBadge(males, females int) string {
	switch {
	case males > 0 && females > 0:
		return fmt.Sprintf("%d♂ %d♀", males, females)
	case males > 0:
		return fmt.Sprintf("%d♂", males)
	case females > 0:
		return fmt.Sprintf("%d♀", females)
	default:
		return "空笼"
	}
}

func formatVivariumCompliance(d map[string]any) (string, bool) {
	grade := firstNonEmptyStr(strField(d, "grade"), "SPF")
	expiring := boolField(d, "iacuc_expiring", false)
	raw := firstNonEmptyStr(strField(d, "compliance"), strField(d, "iacuc_status"))
	low := strings.ToLower(raw)
	switch {
	case low == "" && !expiring:
		return grade + " · IACUC 有效", false
	case low == "" && expiring:
		return grade + " · IACUC 即将到期", true
	case low == "valid" || low == "active" || low == "ok":
		return grade + " · IACUC 有效", false
	case low == "expiring" || low == "warning" || strings.Contains(low, "expir") || strings.Contains(raw, "到期") || expiring:
		if strings.Contains(raw, "IACUC") {
			return raw, true
		}
		return grade + " · IACUC 即将到期", true
	default:
		return sanitizeDisplayText(raw), false
	}
}

// =============================================================================
// D1. Segmented Timer Plan Card (timer_plan)
// Iron Law #3: NEVER blend incubation/waiting into hands-on operation time.
// =============================================================================

type timerPlanStep struct {
	Title      string
	Minutes    float64
	Duration   string
	IsHandsOn  bool
	ModeLabel  string
	Temp       string
}

func buildTimerStartParams(parsed ParsedAsterLabFence) map[string]any {
	steps := parseTimerSteps(parsed.Data)
	stepMaps := make([]any, 0, len(steps))
	var totalMin float64
	for _, st := range steps {
		totalMin += st.Minutes
		stepKind := "hands_on"
		if !st.IsHandsOn {
			stepKind = "incubation"
		}
		seg := map[string]any{
			"title":        st.Title,
			"minutes":      st.Minutes,
			"duration_min": st.Minutes,
			"kind":         stepKind,
			"mode":         stepKind,
		}
		if st.Temp != "" {
			seg["temp"] = st.Temp
		}
		stepMaps = append(stepMaps, seg)
	}
	return map[string]any{
		"title":     parsed.Title,
		"steps":     stepMaps,
		"total_min": totalMin,
	}
}

func parseTimerSteps(data map[string]any) []timerPlanStep {
	raw := mapSliceField(data, "steps", "segments", "phases")
	if len(raw) == 0 {
		return nil
	}
	out := make([]timerPlanStep, 0, len(raw))
	for idx, sm := range raw {
		title := sanitizeDisplayText(firstNonEmptyStr(strField(sm, "title"), strField(sm, "label"), strField(sm, "name")))
		if title == "" {
			title = fmt.Sprintf("阶段 %d", idx+1)
		}
		mins := floatField(sm, "duration_min", floatField(sm, "minutes", 0))
		durStr := strField(sm, "duration")
		if mins <= 0 && durStr != "" {
			mins = parseDurationMinutes(durStr)
		}
		if mins <= 0 {
			if secs := floatField(sm, "duration_sec", floatField(sm, "seconds", 0)); secs > 0 {
				mins = secs / 60.0
			}
		}
		if mins <= 0 {
			mins = 5
		}
		if durStr == "" {
			durStr = formatMinutesZH(mins)
		}
		modeRaw := strings.ToLower(firstNonEmptyStr(strField(sm, "mode"), strField(sm, "type"), strField(sm, "kind")))
		isWait := strings.Contains(modeRaw, "wait") || strings.Contains(modeRaw, "incub") ||
			strings.Contains(modeRaw, "rest") || strings.Contains(modeRaw, "passive") ||
			strings.Contains(modeRaw, "孵育") || strings.Contains(modeRaw, "等待")
		isHandsOn := !isWait
		modeLabel := "人工操作"
		if !isHandsOn {
			modeLabel = "等待"
		}
		out = append(out, timerPlanStep{
			Title:     title,
			Minutes:   mins,
			Duration:  durStr,
			IsHandsOn: isHandsOn,
			ModeLabel: modeLabel,
			Temp:      firstNonEmptyStr(strField(sm, "temp"), strField(sm, "temperature")),
		})
	}
	return out
}

func renderTimerPlanCard(tok tokens.Tokens, parsed ParsedAsterLabFence, _ Config) bool {
	steps := parseTimerSteps(parsed.Data)
	if len(steps) == 0 {
		return false
	}

	var handsOnMin, waitMin float64
	for _, st := range steps {
		if st.IsHandsOn {
			handsOnMin += st.Minutes
		} else {
			waitMin += st.Minutes
		}
	}
	totalMin := handsOnMin + waitMin
	if totalMin <= 0 {
		return false
	}
	handsFrac := float32(handsOnMin / totalMin)
	waitFrac := float32(waitMin / totalMin)
	handsPct := int(math.Round(handsOnMin / totalMin * 100))

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		// 1. KPI strip keeping Hands-On strictly separated from Waiting.
		renderFenceKPIStrip(tok, [][2]string{
			{"人工操作", formatMinutesZH(handsOnMin)},
			{"等待", formatMinutesZH(waitMin)},
			{"预计总耗时", formatMinutesZH(totalMin)},
			{"人工占比", fmt.Sprintf("%d%%", handsPct)},
		})

		// 2. Proportional Hands-On vs Waiting RatioBar.
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: handsFrac, Color: tok.Text.Alpha(0.84), Label: "人工操作"},
				{Fraction: waitFrac, Color: tok.InfoText.Alpha(0.42), Label: "等待"},
			}, geo.WithRatioHeight(float32(tok.Spacing8)), geo.WithRatioLabel("人工操作与等待比例"))

			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing12))).Children(func() {
				renderWellLegendDot(tok, tok.Text.Alpha(0.84), false, fmt.Sprintf("人工操作（%s）", formatMinutesZH(handsOnMin)))
				renderWellLegendDot(tok, tok.InfoText.Alpha(0.42), false, fmt.Sprintf("等待（%s）", formatMinutesZH(waitMin)))
			})
		})

		// 3. Step duration rows.
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.BorderWidth(1),
			s.BorderColor(tok.Line1),
			s.Overflow(s.Clip),
		).Children(func() {
			for i, st := range steps {
				if i > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
				}
				rowBg := s.Transparent
				if !st.IsHandsOn {
					rowBg = tok.Fill1.Alpha(0.28)
				}
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Background(rowBg),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Text(fmt.Sprintf("%02d", i+1)).Style(
						s.Width(20),
						s.NoShrink(true),
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextPlaceholder),
						s.SingleLine(true),
					)
					// Solid dot = hands-on; hollow ring = incubation/wait.
					if st.IsHandsOn {
						ui.Box().Style(
							s.Width(8),
							s.Height(8),
							s.Radius(float32(tok.PillRadius)),
							s.Background(tok.Text.Alpha(0.84)),
							s.NoShrink(true),
						)
					} else {
						ui.Box().Style(
							s.Width(8),
							s.Height(8),
							s.Radius(float32(tok.PillRadius)),
							s.Background(s.Transparent),
							s.BorderWidth(1.5),
							s.BorderColor(tok.InfoText),
							s.NoShrink(true),
						)
					}
					ui.Text(st.Title).Style(
						s.FontSize(float32(tok.TextData)),
						s.TextColor(tok.Text),
						s.Grow(1),
						s.MinWidth(0),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
					if st.Temp != "" {
						renderTonePill(tok, st.Temp, tok.Surface, tok.TextMuted, true)
					}
					modeBg := tok.Fill1
					modeFg := tok.Text
					if !st.IsHandsOn {
						modeBg = tok.InfoBg
						modeFg = tok.InfoText
					}
					renderTonePill(tok, st.ModeLabel, modeBg, modeFg, false)
					ui.Row().Style(s.Width(64), s.NoShrink(true), s.Justify(s.End)).Children(func() {
						ui.Text(st.Duration).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Medium),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
							s.SingleLine(true),
						)
					})
				})
			}
		})
	})
	return true
}

// =============================================================================
// D2. Key Resources Table Card (krt_table)
// =============================================================================

type krtRow struct {
	Category string
	Name     string
	Vendor   string
	RRID     string
	Missing  bool
}

func parseKRTRows(data map[string]any) ([]krtRow, int) {
	raw := mapSliceField(data, "rows", "items", "resources")
	if len(raw) == 0 {
		return nil, 0
	}
	missingCount := 0
	out := make([]krtRow, 0, len(raw))
	for _, rm := range raw {
		cat := localizeKRTCategoryZH(firstNonEmptyStr(strField(rm, "category"), strField(rm, "type")))
		name := sanitizeDisplayText(firstNonEmptyStr(strField(rm, "name"), strField(rm, "resource"), strField(rm, "reagent")))
		vendor := firstNonEmptyStr(strField(rm, "vendor"), strField(rm, "source"), strField(rm, "brand"))
		catNo := firstNonEmptyStr(strField(rm, "catalog_no"), strField(rm, "cat_no"), strField(rm, "identifier"))
		vendorCat := joinNonEmpty(" · ", vendor, catNo)
		rrid := strings.TrimSpace(strField(rm, "rrid"))
		if strings.EqualFold(rrid, "missing") || strings.EqualFold(rrid, "none") || strings.EqualFold(rrid, "n/a") || rrid == "-" {
			rrid = ""
		}
		isMissing := rrid == "" || vendorCat == ""
		if isMissing {
			missingCount++
		}
		out = append(out, krtRow{
			Category: cat,
			Name:     name,
			Vendor:   vendorCat,
			RRID:     rrid,
			Missing:  isMissing,
		})
	}
	return out, missingCount
}

func renderKRTTableCard(tok tokens.Tokens, parsed ParsedAsterLabFence, _ Config) bool {
	rows, missingCount := parseKRTRows(parsed.Data)
	if len(rows) == 0 {
		return false
	}

	scrollState := ui.NewScrollState()
	// Wrap-first, scroll-second column widths (natural vs minimum legible width).
	// On desktop (>= 620px) columns fill width proportionally; on medium screens
	// name/vendor columns wrap; on 402px mobile the table scrolls horizontally
	// cleanly with right-edge fade cues instead of crushing or clipping columns.
	colW := [4]float32{92, 180, 196, 144}
	colM := [4]float32{76, 116, 128, 118}
	var sumW, sumM float32
	for i := range colW {
		sumW += colW[i]
		sumM += colM[i]
	}
	padX := float32(tok.Spacing12)
	padY := float32(tok.Spacing8) * 0.75

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		// Summary & missing-field indicator line.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text(fmt.Sprintf("共 %d 项关键资源（STAR Methods / KRT）", len(rows))).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
			)
			if missingCount > 0 {
				renderTonePill(tok, fmt.Sprintf("%d 项待补全字段", missingCount), tok.WarningBg, tok.WarningText, false)
			} else {
				renderTonePill(tok, "标识符完整", tok.SuccessBg, tok.SuccessText, false)
			}
		})

		// 4-column horizontally scrollable clean bordered table.
		renderScrollableTableShell(tok, scrollState, sumW, sumM, func() {
			// Header row.
			ui.Row().Role(ui.RoleRow).Style(
				s.Width(s.Fill),
				s.Align(s.Stretch),
				s.Background(tok.Fill1.Alpha(0.75)),
			).Children(func() {
				krtHeaderCell(tok, "类别", colW[0], colM[0], padY, padX)
				krtHeaderCell(tok, "名称", colW[1], colM[1], padY, padX)
				krtHeaderCell(tok, "厂商与货号", colW[2], colM[2], padY, padX)
				krtHeaderCell(tok, "RRID", colW[3], colM[3], padY, padX)
			})

			// Body rows.
			for rIdx, row := range rows {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
				rowBg := s.Transparent
				if rIdx%2 == 1 {
					rowBg = tok.Fill1.Alpha(0.28)
				}
				ui.Row().Role(ui.RoleRow).Style(
					s.Width(s.Fill),
					s.Align(s.Stretch),
					s.Background(rowBg),
				).Children(func() {
					krtCellBox(colW[0], colM[0], padY, padX, func() {
						ui.Text(row.Category).Selectable().Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
						)
					})
					krtCellBox(colW[1], colM[1], padY, padX, func() {
						ui.Text(firstNonEmptyStr(row.Name, "—")).Selectable().Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Medium),
							s.TextColor(tok.Text),
						)
					})
					krtCellBox(colW[2], colM[2], padY, padX, func() {
						if row.Vendor != "" {
							ui.Text(row.Vendor).Selectable().Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontFeatures("tnum"),
								s.TextColor(tok.TextMuted),
							)
						} else {
							renderTonePill(tok, "待补全", tok.WarningBg, tok.WarningText, false)
						}
					})
					krtCellBox(colW[3], colM[3], padY, padX, func() {
						if row.RRID != "" {
							ui.Text(row.RRID).Selectable().Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontFeatures("tnum"),
								s.TextColor(tok.Text),
							)
						} else {
							renderTonePill(tok, "缺失 RRID", tok.WarningBg, tok.WarningText, false)
						}
					})
				})
			}
		})
	})
	return true
}

func krtHeaderCell(tok tokens.Tokens, label string, width, minWidth, padY, padX float32) {
	ui.Box().Role(ui.RoleColumnHeader).Style(
		s.Grow(width),
		s.Basis(width),
		s.Shrink(width),
		s.MinWidth(minWidth),
		s.Padding(padY, padX),
		s.Justify(s.Center),
	).Children(func() {
		ui.Text(label).Selectable().Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(tok.Text),
		)
	})
}

func krtCellBox(width, minWidth, padY, padX float32, child func()) {
	ui.Box().Role(ui.RoleCell).Style(
		s.Grow(width),
		s.Basis(width),
		s.Shrink(width),
		s.MinWidth(minWidth),
		s.Padding(padY, padX),
		s.Align(s.Start),
		s.Justify(s.Center),
	).Children(child)
}

// =============================================================================
// Shared Calm Primitives & Parsing Helpers
// =============================================================================

func renderTonePill(tok tokens.Tokens, text string, bg, fg s.Color, bordered bool) {
	attrs := []s.Attr{
		s.Padding(tok.Space(0.5), float32(tok.Spacing8)),
		s.Radius(float32(tok.PillRadius)),
		s.Background(bg),
		s.NoShrink(true),
	}
	if bordered {
		attrs = append(attrs, s.BorderWidth(1), s.BorderColor(tok.BorderSubtle))
	}
	ui.Box().Style(attrs...).Children(func() {
		ui.Text(text).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Medium),
			s.FontFeatures("tnum"),
			s.TextColor(fg),
			s.SingleLine(true),
		)
	})
}

func mapSliceField(m map[string]any, keys ...string) []map[string]any {
	if m == nil {
		return nil
	}
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case []any:
			out := make([]map[string]any, 0, len(x))
			for _, elem := range x {
				if mp, ok := elem.(map[string]any); ok {
					out = append(out, mp)
				}
			}
			if len(out) > 0 {
				return out
			}
		case []map[string]any:
			if len(x) > 0 {
				return x
			}
		}
	}
	return nil
}

func strSliceField(m map[string]any, keys ...string) []string {
	if m == nil {
		return nil
	}
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case []any:
			out := make([]string, 0, len(x))
			for _, elem := range x {
				if t := strings.TrimSpace(anyToString(elem)); t != "" {
					out = append(out, t)
				}
			}
			if len(out) > 0 {
				return out
			}
		case []string:
			out := make([]string, 0, len(x))
			for _, elem := range x {
				if t := strings.TrimSpace(elem); t != "" {
					out = append(out, t)
				}
			}
			if len(out) > 0 {
				return out
			}
		case string:
			if t := strings.TrimSpace(x); t != "" {
				return []string{t}
			}
		}
	}
	return nil
}

func boolField(m map[string]any, key string, def bool) bool {
	if m == nil {
		return def
	}
	v, ok := m[key]
	if !ok || v == nil {
		return def
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "true", "yes", "1":
			return true
		case "false", "no", "0":
			return false
		}
	}
	return def
}

func anyToString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case time.Time:
		return x.Format("2006-01-02")
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return trimFloat(x)
	default:
		return fmt.Sprintf("%v", x)
	}
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			kept = append(kept, t)
		}
	}
	return strings.Join(kept, sep)
}

func parseDayOffset(m map[string]any) (int, bool) {
	for _, k := range []string{"day_offset", "day"} {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case int:
			return x, true
		case int64:
			return int(x), true
		case float64:
			return int(math.Round(x)), true
		case string:
			sVal := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(x, "D"), "d"))
			sVal = strings.TrimPrefix(sVal, "+")
			if n, err := strconv.Atoi(sVal); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

func parseHourValue(m map[string]any, hourKey, timeKey string, def float64) float64 {
	if m == nil {
		return def
	}
	if _, ok := m[hourKey]; ok {
		return floatField(m, hourKey, def)
	}
	if ts := strField(m, timeKey); ts != "" {
		parts := strings.Split(ts, ":")
		if len(parts) >= 2 {
			h, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
			min, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err1 == nil && err2 == nil {
				return float64(h) + float64(min)/60.0
			}
		}
	}
	return def
}

func formatHourHM(hour float64) string {
	totalMin := int(math.Round(hour * 60))
	if totalMin < 0 {
		totalMin = 0
	}
	h := (totalMin / 60) % 24
	m := totalMin % 60
	return fmt.Sprintf("%02d:%02d", h, m)
}

func chineseWeekday(dateStr string) string {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(dateStr))
	if err != nil {
		return ""
	}
	switch t.Weekday() {
	case time.Sunday:
		return "周日"
	case time.Monday:
		return "周一"
	case time.Tuesday:
		return "周二"
	case time.Wednesday:
		return "周三"
	case time.Thursday:
		return "周四"
	case time.Friday:
		return "周五"
	case time.Saturday:
		return "周六"
	default:
		return ""
	}
}

func mapTimelineStatus(raw string) (geo.StatusState, string) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "done", "completed", "finished", "已完成":
		return geo.StatusDone, "已完成"
	case "active", "in_progress", "running", "today", "进行中":
		return geo.StatusActive, "进行中"
	case "shifted", "delayed", "rescheduled", "overdue", "已顺延":
		return geo.StatusOverdue, "已顺延"
	case "blocked", "conflict", "warning", "冲突":
		return geo.StatusBlocked, "已阻塞"
	case "skipped", "cancelled", "excluded", "已跳过":
		return geo.StatusExcluded, "已跳过"
	case "draft", "草稿":
		return geo.StatusDraft, "草稿"
	default:
		return geo.StatusPlanned, "待执行"
	}
}

func localizeStepTypeZH(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch lower {
	case "":
		return ""
	case "hands_on", "handson", "manual", "operation", "active", "人工操作":
		return "人工操作"
	case "incubation", "incubate", "wait", "waiting", "孵育", "等待":
		return "等待"
	case "checkpoint", "readout", "assay", "detection", "检测读数":
		return "检测读数"
	case "milestone", "关键节点":
		return "关键节点"
	case "vivarium", "animal", "动物房":
		return "动物房"
	case "prep", "reagent", "配液":
		return "备料配液"
	default:
		if strings.Contains(lower, "孵育") || strings.Contains(lower, "等待") {
			return "等待"
		}
		return sanitizeDisplayText(raw)
	}
}

func localizeCalendarDomainZH(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "experiment", "protocol", "lab", "assay", "实验":
		return "实验"
	case "vivarium", "animal", "animals", "cage", "动物房":
		return "动物房"
	case "reagent", "pantry", "inventory", "stock", "试剂":
		return "试剂"
	case "equipment", "instrument", "仪器":
		return "仪器"
	case "meeting", "seminar", "会议":
		return "会议"
	default:
		if t := sanitizeDisplayText(raw); t != "" {
			return t
		}
		return "日程"
	}
}

func localizeClonalityZH(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return ""
	case "polyclonal":
		return "多克隆"
	case "monoclonal":
		return "单克隆"
	case "recombinant", "recombinant monoclonal":
		return "重组单抗"
	default:
		return sanitizeDisplayText(raw)
	}
}

func localizeSpeciesZH(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return ""
	case "mouse", "mice":
		return "小鼠"
	case "rat", "rats":
		return "大鼠"
	case "zebrafish":
		return "斑马鱼"
	case "rabbit":
		return "兔"
	case "goat":
		return "山羊"
	case "donkey":
		return "驴"
	case "chicken":
		return "鸡"
	case "human":
		return "人"
	default:
		return sanitizeDisplayText(raw)
	}
}

func localizeSpeciesListZH(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	seps := func(r rune) bool { return r == ',' || r == '/' || r == ';' }
	parts := strings.FieldsFunc(raw, seps)
	if len(parts) <= 1 {
		return localizeSpeciesZH(raw)
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if loc := localizeSpeciesZH(p); loc != "" {
			out = append(out, loc)
		}
	}
	return strings.Join(out, " / ")
}

func localizeSexZH(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return ""
	case "male", "m", "雄", "雄性":
		return "雄性 ♂"
	case "female", "f", "雌", "雌性":
		return "雌性 ♀"
	case "mixed", "both", "混合":
		return "雌雄混合"
	default:
		return sanitizeDisplayText(raw)
	}
}

func localizeKRTCategoryZH(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "antibody", "antibodies", "抗体":
		return "抗体"
	case "material", "materials", "biomaterial", "biomaterials", "hydrogel", "scaffold", "polymer", "材料":
		return "材料"
	case "reagent", "reagents", "chemical", "chemicals", "chemicals & reagents", "chemical_reagent", "buffer", "drug", "solvent", "化学试剂", "试剂", "化学与试剂", "试剂与材料":
		return "化学试剂"
	case "kit", "assay", "assays", "assay_kit", "commercial_assay", "commercial assays", "consumable", "consumables", "商业试剂盒", "试剂盒/耗材":
		return "商业试剂盒"
	case "organism", "animal", "cell", "cell_line", "biosample", "model", "models", "experimental_model", "experimental models", "实验模型":
		return "实验模型"
	case "software", "algorithm", "instrument", "equipment", "software & instruments", "软件与算法", "软件与仪器":
		return "软件与算法"
	case "oligo", "primer", "oligonucleotide", "引物与探针":
		return "引物与探针"
	case "", "other", "unknown":
		return "其他资源"
	default:
		if t := sanitizeDisplayText(raw); t != "" {
			for _, r := range t {
				if r >= 0x4E00 && r <= 0x9FFF {
					return t
				}
			}
		}
		return "其他资源"
	}
}

func parseDurationMinutes(raw string) float64 {
	low := strings.ToLower(strings.TrimSpace(raw))
	if low == "" {
		return 0
	}
	if strings.HasSuffix(low, "min") {
		if v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(low, "min")), 64); err == nil {
			return v
		}
	}
	if strings.HasSuffix(low, "m") {
		if v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(low, "m")), 64); err == nil {
			return v
		}
	}
	if strings.HasSuffix(low, "h") || strings.HasSuffix(low, "hr") {
		num := strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(low, "hr"), "h"))
		if v, err := strconv.ParseFloat(num, 64); err == nil {
			return v * 60
		}
	}
	if v, err := strconv.ParseFloat(low, 64); err == nil {
		return v
	}
	return 0
}

func formatMinutesZH(mins float64) string {
	if mins <= 0 {
		return "0 min"
	}
	rounded := int(math.Round(mins))
	if rounded >= 60 && rounded%60 == 0 {
		return fmt.Sprintf("%d h", rounded/60)
	}
	if rounded > 60 {
		return fmt.Sprintf("%d h %d min", rounded/60, rounded%60)
	}
	return fmt.Sprintf("%d min", rounded)
}

func compactURLHost(raw string) string {
	u := strings.TrimSpace(raw)
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	if idx := strings.IndexByte(u, '/'); idx > 0 {
		u = u[:idx]
	}
	return truncateRunes(u, 28)
}

func truncateRunes(sVal string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	rs := []rune(sVal)
	if len(rs) <= maxRunes {
		return sVal
	}
	return string(rs[:maxRunes]) + "…"
}

func clampFrac(v float64) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return float32(v)
}
