package vizui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ProportionalTimelineState holds SC-21 proportional interval timeline state across Design / Reading / Run.
type ProportionalTimelineState struct {
	ID          string
	Title       string
	Embedded    bool
	Density     string // "micro" | "small" | "medium" | "large"
	Mode        string // "design" | "reading" | "run"
	ReadOnly    bool
	DebugMode   bool
	Model       asterdoc.ProportionalTimelineModel
	NowFunc     func() time.Time
	Rev         *ui.Signal[uint64]
	OnChange    func()
	OnRunAction func(intervalID, action string, actualMin *float64)
}

func NewProportionalTimelineState(id string, model asterdoc.ProportionalTimelineModel) *ProportionalTimelineState {
	if strings.TrimSpace(model.Title) == "" {
		model.Title = "实验比例时间线"
	}
	asterdoc.ComputeTimelineMetrics(&model, time.Now())
	return &ProportionalTimelineState{
		ID:      id,
		Title:   model.Title,
		Density: "medium",
		Mode:    "design",
		Model:   model,
		NowFunc: time.Now,
		Rev:     ui.NewSignal(uint64(1)),
	}
}

func (st *ProportionalTimelineState) now() time.Time {
	if st != nil && st.NowFunc != nil {
		return st.NowFunc()
	}
	return time.Now()
}

func (st *ProportionalTimelineState) recomputeAndNotify() {
	asterdoc.ComputeTimelineMetrics(&st.Model, st.now())
	bumpRev(st.Rev)
	if st.OnChange != nil {
		st.OnChange()
	}
}

func (st *ProportionalTimelineState) AddInterval() {
	if st == nil || st.ReadOnly || st.Mode != "design" {
		return
	}
	var endMin float64
	for _, iv := range st.Model.Intervals {
		if e := iv.OffsetMin + iv.DurationMin; e > endMin {
			endMin = e
		}
	}
	n := len(st.Model.Intervals) + 1
	st.Model.Intervals = append(st.Model.Intervals, asterdoc.TimelineInterval{
		ID:          fmt.Sprintf("iv-%d", n),
		Label:       fmt.Sprintf("步骤 %d", n),
		Lane:        "主流程",
		ActionKind:  "hands_on",
		OffsetMin:   endMin,
		DurationMin: 30,
	})
	st.recomputeAndNotify()
}

func (st *ProportionalTimelineState) AdjustDuration(idx int, deltaMin float64) {
	if st == nil || st.ReadOnly || st.Mode != "design" || idx < 0 || idx >= len(st.Model.Intervals) {
		return
	}
	next := st.Model.Intervals[idx].DurationMin + deltaMin
	if next < 5 {
		next = 5
	}
	delta := next - st.Model.Intervals[idx].DurationMin
	oldEnd := st.Model.Intervals[idx].OffsetMin + st.Model.Intervals[idx].DurationMin
	st.Model.Intervals[idx].DurationMin = next
	// Shift sequential downstream intervals in the same lane cleanly
	lane := st.Model.Intervals[idx].Lane
	for j := idx + 1; j < len(st.Model.Intervals); j++ {
		if st.Model.Intervals[j].Lane == lane && st.Model.Intervals[j].OffsetMin >= oldEnd-0.01 {
			st.Model.Intervals[j].OffsetMin += delta
		}
	}
	st.recomputeAndNotify()
}

func (st *ProportionalTimelineState) ToggleActionKind(idx int) {
	if st == nil || st.ReadOnly || st.Mode != "design" || idx < 0 || idx >= len(st.Model.Intervals) {
		return
	}
	if st.Model.Intervals[idx].ActionKind == "wait" {
		st.Model.Intervals[idx].ActionKind = "hands_on"
	} else {
		st.Model.Intervals[idx].ActionKind = "wait"
	}
	st.recomputeAndNotify()
}

func (st *ProportionalTimelineState) TriggerRunAction(idx int, action string, manualActualMin *float64) {
	if st == nil || st.ReadOnly || st.Mode != "run" || idx < 0 || idx >= len(st.Model.Intervals) {
		return
	}
	iv := &st.Model.Intervals[idx]
	now := st.now()
	switch action {
	case "start":
		iv.Status = "running"
		iv.StartedAt = now.UTC().Format(time.RFC3339)
		iv.CompletedAt = ""
	case "pause":
		if iv.Status == "running" {
			iv.AccumulatedSec = asterdoc.RecoverLiveElapsedSec(iv.Status, iv.StartedAt, iv.AccumulatedSec, now)
			iv.StartedAt = ""
			iv.Status = "paused"
		}
	case "complete":
		iv.AccumulatedSec = asterdoc.RecoverLiveElapsedSec(iv.Status, iv.StartedAt, iv.AccumulatedSec, now)
		iv.StartedAt = ""
		iv.CompletedAt = now.UTC().Format(time.RFC3339)
		iv.Status = "completed"
		if manualActualMin != nil {
			v := *manualActualMin
			iv.ActualMin = &v
		} else if iv.ActualMin == nil {
			v := float64(iv.AccumulatedSec) / 60.0
			if v <= 0 {
				v = iv.DurationMin
			}
			iv.ActualMin = &v
		}
	case "record_actual":
		if manualActualMin != nil {
			v := *manualActualMin
			iv.ActualMin = &v
			iv.Status = "completed"
			iv.CompletedAt = now.UTC().Format(time.RFC3339)
		}
	}
	if st.OnRunAction != nil {
		st.OnRunAction(iv.ID, action, manualActualMin)
	}
	st.recomputeAndNotify()
}

// RenderProportionalTimelineBlock renders SC-21 inside a surface card.
func RenderProportionalTimelineBlock(tok tokens.Tokens, st *ProportionalTimelineState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Key("sc21-timeline-root:"+st.ID).Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderProportionalTimelineContent(tok, st, mobile)
	})
}

// RenderProportionalTimelineContent renders SC-21 across 4 densities and 3 modes.
func RenderProportionalTimelineContent(tok tokens.Tokens, st *ProportionalTimelineState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		asterdoc.ComputeTimelineMetrics(&st.Model, st.now())
		density := normalizeDensityTier(st.Density)
		m := st.Model
		title := strings.TrimSpace(m.Title)
		if title == "" {
			title = strings.TrimSpace(st.Title)
		}
		if title == "" {
			title = "实验比例时间线"
		}

		if density == "micro" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				microBadge := "时间分布"
				if st.DebugMode {
					microBadge = "SC-21"
				}
				wave1StatusBadge(tok, microBadge, "accent")
				ui.Text(title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Spacer()
				extra := ""
				if len(m.CrossDayMarks) > 0 {
					extra = " · 含跨天等待"
				}
				ui.Text(fmt.Sprintf("总耗时 %s%s", asterdoc.FormatCompactMin(m.TotalSpanMin), extra)).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
			return
		}

		// Header summary
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			if !st.Embedded {
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			}
			wave1StatusBadge(tok, "计划 "+asterdoc.FormatCompactMin(m.TotalSpanMin), "accent")
			wave1StatusBadge(tok, fmt.Sprintf("人工操作 %s · 等待 %s", asterdoc.FormatCompactMin(m.HandsOnMin), asterdoc.FormatCompactMin(m.WaitMin)), "neutral")
			if m.NightWarningCount > 0 {
				wave1StatusBadge(tok, fmt.Sprintf("夜间提醒 %d 项", m.NightWarningCount), "neutral")
			}
			if len(m.CrossDayMarks) > 0 {
				wave1StatusBadge(tok, fmt.Sprintf("跨天 +%d 日", len(m.CrossDayMarks)), "warning")
			}
			if m.HasOvertime {
				wave1StatusBadge(tok, "存在超时", "danger")
			}
			ui.Spacer()
			if !st.ReadOnly && st.Mode == "design" {
				wave1PillKey(tok, "sc21-add-iv:"+st.ID, "+ 时间区间", false, st.AddInterval)
			}
		})

		if len(m.Intervals) == 0 {
			ui.Text("暂无时间区间，点击“+ 时间区间”添加计划步骤。").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			return
		}

		// Proportional multi-lane canvas + hands-on/wait RatioBar summary
		if m.HandsOnMin+m.WaitMin > 0 {
			totalHW := m.HandsOnMin + m.WaitMin
			mid, _, mist := editorialSteelColors(tok)
			waitCol := mist
			if tok.Dark {
				waitCol = tok.BorderStrong
			}
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: float32(m.HandsOnMin / totalHW), Color: mid, Label: "人工操作"},
				{Fraction: float32(m.WaitMin / totalHW), Color: waitCol, Label: "等待"},
			}, geo.WithRatioHeight(float32(tok.Spacing8)*0.75), geo.WithRatioLabel("人工操作与等待占比"))
		}
		renderProportionalTimelineCanvas(tok, st, mobile)

		if density == "small" {
			return
		}

		// Detailed interval list / Run controls
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			for idx, iv := range m.Intervals {
				i := idx
				interval := iv
				akText := "人工操作"
				akTone := "accent"
				if interval.ActionKind == "wait" {
					akText = "等待"
					akTone = "neutral"
				}
				actualText := ""
				if interval.ActualMin != nil || interval.LiveElapsedSec > 0 {
					actMin := float64(interval.LiveElapsedSec) / 60.0
					if interval.ActualMin != nil {
						actMin = *interval.ActualMin
					}
					actualText = "实测 " + asterdoc.FormatCompactMin(actMin)
					if interval.OvertimeMin > 0 {
						actualText += fmt.Sprintf(" (超时 +%s)", asterdoc.FormatCompactMin(interval.OvertimeMin))
					}
				}
				rowBd := tok.BorderSubtle
				rowBg := tok.Canvas
				if interval.WindowStatus == "overtime" {
					rowBd = tok.Danger.Alpha(0.4)
					rowBg = tok.RecessedWell
				} else if interval.Status == "running" {
					rowBd = tok.Accent
					rowBg = tok.AccentSoftBg
				}
				ui.Row().Style(
					s.Width(s.Fill),
					s.Wrap(true),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(rowBg),
					s.BorderWidth(1),
					s.BorderColor(rowBd),
				).Children(func() {
					ivGlyph := geo.StatusPlanned
					ivGlyphOpts := []geo.StatusOption{geo.WithStatusSize(11), geo.WithStatusLabel(interval.Label)}
					if interval.WindowStatus == "overtime" {
						ivGlyph = geo.StatusDanger
					} else if interval.Status == "running" {
						ivGlyph = geo.StatusActive
						ivGlyphOpts = append(ivGlyphOpts, geo.WithStatusProgress(0.65))
					} else if interval.Status == "completed" {
						ivGlyph = geo.StatusDone
						ivGlyphOpts = append(ivGlyphOpts, geo.WithSignalDone())
					}
					geo.StatusGlyph(tok, ivGlyph, ivGlyphOpts...)
					ui.Text(interval.Label).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					wave1StatusBadge(tok, akText, akTone)
					if len(m.Lanes) > 1 {
						wave1StatusBadge(tok, interval.Lane, "neutral")
					}
					ui.Text(fmt.Sprintf("%s → %s (%s)",
						asterdoc.FormatCompactMin(interval.OffsetMin),
						asterdoc.FormatCompactMin(interval.OffsetMin+interval.DurationMin),
						asterdoc.FormatCompactMin(interval.DurationMin),
					)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
					if interval.WindowMaxMin > 0 {
						ui.Text(fmt.Sprintf("窗 %.0f–%.0f min", interval.WindowMinMin, interval.WindowMaxMin)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
						)
					}
					if actualText != "" {
						tone := "success"
						if interval.WindowStatus == "overtime" {
							tone = "danger"
						}
						wave1StatusBadge(tok, actualText, tone)
					}
					ui.Spacer()
					if !st.ReadOnly && st.Mode == "design" {
						wave1PillKey(tok, fmt.Sprintf("sc21-ak:%s:%d", st.ID, i), akText, false, func() { st.ToggleActionKind(i) })
						wave1PillKey(tok, fmt.Sprintf("sc21-minus:%s:%d", st.ID, i), "-15m", false, func() { st.AdjustDuration(i, -15) })
						wave1PillKey(tok, fmt.Sprintf("sc21-plus:%s:%d", st.ID, i), "+15m", false, func() { st.AdjustDuration(i, 15) })
					}
					if !st.ReadOnly && st.Mode == "run" {
						if interval.Status == "running" {
							wave1PillKey(tok, fmt.Sprintf("sc21-pause:%s:%d", st.ID, i), "暂停", false, func() { st.TriggerRunAction(i, "pause", nil) })
							wave1PillKey(tok, fmt.Sprintf("sc21-done:%s:%d", st.ID, i), "完成", true, func() { st.TriggerRunAction(i, "complete", nil) })
						} else if interval.Status == "completed" {
							wave1StatusBadge(tok, "已完成", "success")
						} else {
							wave1PillKey(tok, fmt.Sprintf("sc21-start:%s:%d", st.ID, i), "开始计时", false, func() { st.TriggerRunAction(i, "start", nil) })
							wave1PillKey(tok, fmt.Sprintf("sc21-done:%s:%d", st.ID, i), "完成", false, func() { st.TriggerRunAction(i, "complete", nil) })
						}
					}
				})
			}
		})

		// Diagnostics
		for _, d := range m.Diagnostics {
			bg, fg, bd := tok.WarningBg, tok.WarningText, tok.Warning.Alpha(0.35)
			if d.Severity == "error" {
				bg, fg, bd = tok.RecessedWell, tok.Text, tok.BorderSubtle
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bd),
			).Children(func() {
				ui.Text(d.Message).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg))
			})
		}
	})
}

func renderProportionalTimelineCanvas(tok tokens.Tokens, st *ProportionalTimelineState, mobile bool) {
	m := st.Model
	lanes := m.Lanes
	if len(lanes) == 0 {
		lanes = []string{"主流程"}
	}
	laneRowH := float32(34)
	rulerH := float32(22)
	calloutCount := 0
	for _, iv := range m.Intervals {
		if iv.NeedsExternalLabel {
			calloutCount++
		}
	}
	calloutH := float32(0)
	if calloutCount > 0 {
		calloutH = 26
	}
	canvasH := float32(len(lanes))*laneRowH + rulerH + calloutH + 10

	mid, deep, mist := editorialSteelColors(tok)
	pal := tokens.CategoricalPalette(tok.Dark)
	showActual := st.Mode == "run" || st.Mode == "reading"

	ui.Box().Style(s.Width(s.Fill), s.Height(canvasH)).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 40 || m.TotalSpanMin <= 0 {
			return
		}
		labelW := float32(72)
		if len(lanes) == 1 && !mobile {
			labelW = 60
		}
		if mobile {
			labelW = 52
		}
		trackX := r.X + labelW
		trackW := r.W - labelW - 8
		if trackW <= 40 {
			return
		}

		// Draw lane rows and proportional interval bars
		var externalLabels []struct {
			cx   float32
			text string
			col  s.Color
		}

		for lIdx, laneName := range lanes {
			ly := r.Y + 4 + float32(lIdx)*laneRowH
			barH := float32(22)
			if showActual {
				barH = 15
			}
			// Lane label
			lts := p.ShapeText(laneName, s.FontSize(float32(tok.TextMeta)), 0)
			p.Text(lts, r.X, ly+3, tok.TextMuted)
			// Track background
			p.Fill(ui.Rect{X: trackX, Y: ly, W: trackW, H: barH}, tok.Elevated, 3)

			for iIdx, iv := range m.Intervals {
				if iv.Lane != laneName {
					continue
				}
				bx := trackX + float32(iv.StartFrac)*trackW
				bw := float32(iv.WidthFrac) * trackW
				drawW := bw
				if drawW < 3 {
					drawW = 3
				}
				if bx+drawW > trackX+trackW {
					drawW = trackX + trackW - bx
				}
				col := mid
				if len(pal) > 0 {
					col = pal[iIdx%len(pal)]
				}
				if iv.ActionKind == "wait" {
					col = mist
					if tok.Dark {
						col = tok.BorderStrong
					}
				}
				barRect := ui.Rect{X: bx, Y: ly, W: drawW, H: barH}
				p.Fill(barRect, col, 3)
				if iv.ActionKind == "wait" {
					// Subtle diagonal hatch inside wait bars to distinguish wait vs hands-on
					for hx := bx + 4; hx < bx+drawW-2; hx += 8 {
						p.Line(hx, ly+barH-2, min(bx+drawW-1, hx+5), ly+2, 1, tok.BorderStrong)
					}
					p.Border(barRect, mid.Alpha(0.55), 1, 3)
				}

				// Plan vs Actual secondary strip underneath planned bar
				if showActual {
					actMin := float64(iv.LiveElapsedSec) / 60.0
					if iv.ActualMin != nil {
						actMin = *iv.ActualMin
					}
					if actMin > 0 {
						actW := float32(actMin/m.TotalSpanMin) * trackW
						if actW < 3 {
							actW = 3
						}
						if bx+actW > trackX+trackW {
							actW = trackX + trackW - bx
						}
						actCol := tok.Success
						if iv.WindowStatus == "overtime" {
							actCol = tok.Danger
						} else if iv.Status == "running" {
							actCol = tok.Accent
						}
						p.Fill(ui.Rect{X: bx, Y: ly + barH + 2, W: actW, H: 6}, actCol, 2)
					}
				}

				// Label inside wide bars; external callout for narrow bars (<9%)
				lblText := fmt.Sprintf("%s · %s", iv.Label, asterdoc.FormatCompactMin(iv.DurationMin))
				if !iv.NeedsExternalLabel && drawW > 64 {
					ts := p.ShapeText(lblText, s.FontSize(float32(tok.TextMeta)), 0)
					if float32(ts.Width)+8 <= drawW {
						txtCol := tok.AccentText
						if iv.ActionKind == "wait" {
							txtCol = tok.Text
						}
						p.Text(ts, bx+(drawW-float32(ts.Width))*0.5, ly+(barH-float32(ts.Height))*0.5, txtCol)
						continue
					}
				}
				externalLabels = append(externalLabels, struct {
					cx   float32
					text string
					col  s.Color
				}{
					cx:   bx + drawW*0.5,
					text: lblText,
					col:  deep,
				})
			}
		}

		// Cross-day midnight dashed markers
		topY := r.Y + 2
		botY := r.Y + float32(len(lanes))*laneRowH
		for _, cd := range m.CrossDayMarks {
			mx := trackX + float32(cd.Frac)*trackW
			for dy := topY; dy < botY; dy += 6 {
				p.Line(mx, dy, mx, min(botY, dy+3), 1.2, tok.Warning)
			}
			mts := p.ShapeText(cd.Label, s.FontSize(float32(tok.TextMeta)), 0)
			tx := mx + 3
			if tx+float32(mts.Width) > trackX+trackW {
				tx = mx - float32(mts.Width) - 3
			}
			p.Text(mts, tx, topY, tok.WarningText)
		}

		// Time ruler ticks (0, mid, end)
		rulerY := botY + 2
		p.Line(trackX, rulerY, trackX+trackW, rulerY, 1, tok.BorderStrong)
		ticks := []struct {
			frac float32
			txt  string
		}{
			{0, "0"},
			{0.5, asterdoc.FormatCompactMin(m.TotalSpanMin * 0.5)},
			{1, asterdoc.FormatCompactMin(m.TotalSpanMin)},
		}
		for idx, tk := range ticks {
			px := trackX + tk.frac*trackW
			p.Line(px, rulerY, px, rulerY+4, 1, tok.BorderStrong)
			ts := p.ShapeText(tk.txt, s.FontSize(float32(tok.TextMeta)), 0)
			tx := px - float32(ts.Width)*0.5
			if idx == 0 {
				tx = px
			} else if idx == len(ticks)-1 {
				tx = px - float32(ts.Width)
			}
			p.Text(ts, tx, rulerY+5, tok.TextMuted)
		}

		// Non-overlapping external callout labels for short intervals
		if len(externalLabels) > 0 {
			callY := rulerY + rulerH
			lastRight := trackX - 10
			for _, el := range externalLabels {
				ts := p.ShapeText(el.text, s.FontSize(float32(tok.TextMeta)), 0)
				tx := el.cx - float32(ts.Width)*0.5
				if tx < lastRight+8 {
					tx = lastRight + 8
				}
				if tx+float32(ts.Width) > r.X+r.W {
					tx = r.X + r.W - float32(ts.Width)
				}
				if tx < lastRight+4 {
					continue
				}
				p.Line(el.cx, botY-4, tx+float32(ts.Width)*0.5, callY, 1, tok.BorderStrong)
				p.Text(ts, tx, callY+2, el.col)
				lastRight = tx + float32(ts.Width)
			}
		}
	})

	_ = math.Round(0)
}
