package vizui

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ScheduleCalendarState drives SC-22 multi-day anchor calendar and ±1d downstream cascade shifts.
type ScheduleCalendarState struct {
	ID          string
	Model       asterdoc.ScheduleCalendarModel
	ReadOnly    bool
	ShowDetails bool // SCI-005.5 P3 collapsible details drawer
	Rev         *ui.Signal[uint64]
	OnChange    func()
}

func (st *ScheduleCalendarState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *ScheduleCalendarState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

func localizedScheduleStatus(status string) (label string, tone string) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "done":
		return "已完成", "success"
	case "shifted":
		return "已顺延", "warning"
	case "active", "running":
		return "进行中", "accent"
	default:
		return "计划中", "neutral"
	}
}

// ShiftEvent shifts eventID by deltaDays safely (guarded by ReadOnly).
func (st *ScheduleCalendarState) ShiftEvent(eventID string, deltaDays int) bool {
	if st == nil || st.ReadOnly {
		return false
	}
	if _, err := asterdoc.ShiftEventDay(&st.Model, eventID, deltaDays); err != nil {
		return false
	}
	st.touch(true)
	return true
}

// RenderScheduleCalendarBlock renders SC-22 inside a clean surface container.
func RenderScheduleCalendarBlock(tok tokens.Tokens, st *ScheduleCalendarState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderScheduleCalendarContent(tok, st, mobile)
	})
}

// RenderScheduleCalendarContent renders anchor day timeline, event cards, and cascade shift controls.
func RenderScheduleCalendarContent(tok tokens.Tokens, st *ScheduleCalendarState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		eval := asterdoc.EvaluateScheduleCalendar(st.Model)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "跨天纵向实验日程"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("锚点 %s · D%d–D%d (%d 项)", st.Model.Anchor, eval.MinDay, eval.MaxDay, len(st.Model.Events)), "accent")
			if eval.ShiftedCount > 0 {
				wave1StatusBadge(tok, fmt.Sprintf("联动顺延 %d 项", eval.ShiftedCount), "warning")
			}
			ui.Spacer()
			wave1DetailsToggle(tok, "cal-details:"+st.ID, st.ShowDetails, "依赖明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured KPI strip
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "锚点跨度", fmt.Sprintf("D%d–D%d", eval.MinDay, eval.MaxDay), true) },
			func() { wave1KPIItem(tok, "日程项", fmt.Sprintf("%d 项", len(st.Model.Events)), false) },
			func() { wave1KPIItem(tok, "已顺延", fmt.Sprintf("%d 项", eval.ShiftedCount), false) },
		)

		if len(st.Model.Events) > 0 {
			railNodes := make([]geo.StepRailNode, 0, len(st.Model.Events))
			for _, ev := range st.Model.Events {
				nodeState := geo.StatusPlanned
				switch ev.Status {
				case "done":
					nodeState = geo.StatusDone
				case "shifted":
					nodeState = geo.StatusBlocked
				case "active", "running":
					nodeState = geo.StatusActive
				}
				meta := ev.Name
				if ev.TimeOfDay != "" {
					meta = ev.TimeOfDay
				}
				railNodes = append(railNodes, geo.StepRailNode{
					Label:  fmt.Sprintf("D%d", ev.DayOffset),
					Meta:   meta,
					State:  nodeState,
					Active: ev.DayOffset == 0 || ev.Status == "active" || ev.Status == "running",
				})
			}
			geo.StepRail(tok, railNodes, geo.WithStepAxis(geo.AxisHorizontal), geo.WithSignalDoneNodes(), geo.WithStepRailLabel("锚点日程"))
		}

		eventByID := make(map[string]asterdoc.ScheduleEvent, len(st.Model.Events))
		for _, ev := range st.Model.Events {
			eventByID[ev.ID] = ev
		}
		wave1BenchTable(tok, func() {
			wave1BenchTableHeader(tok, []wave1BenchCol{
				{Label: "日程节点", Grow: 2, Tier: "p1"},
				{Label: "时间 / 操作", Grow: 2, End: true, Tier: "p2"},
			})
			for idx := range st.Model.Events {
				evIdx := idx
				ev := st.Model.Events[evIdx]
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12))).Children(func() {
					wave1StatusBadge(tok, fmt.Sprintf("D%d", ev.DayOffset), "accent")
					wave1P1Text(tok, ev.Name)
					if ev.TimeOfDay != "" {
						wave1P2Text(tok, ev.TimeOfDay)
					}
					if st.ShowDetails && ev.DependsOn != "" {
						depName := ev.DependsOn
						if dep, ok := eventByID[ev.DependsOn]; ok && strings.TrimSpace(dep.Name) != "" {
							depName = dep.Name
						}
						wave1P2Text(tok, "依赖："+depName)
					}
					ui.Spacer()
					stLabel, stTone := localizedScheduleStatus(ev.Status)
					wave1StatusBadge(tok, stLabel, stTone)
					if !st.ReadOnly {
						wave1PillKey(tok, fmt.Sprintf("cal-shift-plus:%s:%s", st.ID, ev.ID), fmt.Sprintf("%s 顺延+1d", ev.ID), false, func() {
							st.ShiftEvent(ev.ID, 1)
						})
						wave1PillKey(tok, fmt.Sprintf("cal-shift-minus:%s:%s", st.ID, ev.ID), fmt.Sprintf("%s 提前-1d", ev.ID), false, func() {
							st.ShiftEvent(ev.ID, -1)
						})
					}
				})
			}
		})

		for _, iss := range eval.Issues {
			tone := "warning"
			if iss.Blocking {
				tone = "danger"
			}
			wave1StatusBadge(tok, iss.Message, tone)
		}
	})
}
