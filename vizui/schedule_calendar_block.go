package vizui

import (
	"fmt"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ScheduleCalendarState drives SC-22 multi-day anchor calendar and ±1d downstream cascade shifts.
type ScheduleCalendarState struct {
	ID       string
	Model    asterdoc.ScheduleCalendarModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
		})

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

		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Padding(float32(tok.Spacing8)),
			s.Gap(float32(tok.Spacing4)),
		).Children(func() {
			for idx := range st.Model.Events {
				evIdx := idx
				ev := st.Model.Events[evIdx]
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
					wave1StatusBadge(tok, fmt.Sprintf("D%d", ev.DayOffset), "accent")
					ui.Text(ev.Name).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
					if ev.TimeOfDay != "" {
						ui.Text(ev.TimeOfDay).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
					}
					if ev.DependsOn != "" {
						ui.Text("依赖 " + ev.DependsOn).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					}
					stTone := "neutral"
					switch ev.Status {
					case "done":
						stTone = "success"
					case "shifted":
						stTone = "warning"
					}
					wave1StatusBadge(tok, ev.Status, stTone)
					if !st.ReadOnly {
						wave1PillKey(tok, fmt.Sprintf("cal-shift-plus:%s:%s", st.ID, ev.ID), fmt.Sprintf("%s 顺延+1d", ev.ID), false, func() {
							_, _ = asterdoc.ShiftEventDay(&st.Model, ev.ID, 1)
							st.touch(true)
						})
						wave1PillKey(tok, fmt.Sprintf("cal-shift-minus:%s:%s", st.ID, ev.ID), fmt.Sprintf("%s 提前-1d", ev.ID), false, func() {
							_, _ = asterdoc.ShiftEventDay(&st.Model, ev.ID, -1)
							st.touch(true)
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
