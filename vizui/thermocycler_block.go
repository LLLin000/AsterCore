package vizui

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ThermocyclerState drives SC-23 thermal cycler stage profile visualization and preset controls.
type ThermocyclerState struct {
	ID            string
	Model         asterdoc.ThermocyclerModel
	ReadOnly      bool
	Rev           *ui.Signal[uint64]
	OnChange      func()
	OnSwitchPreset func(preset string)
}

func (st *ThermocyclerState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *ThermocyclerState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

// RenderThermocyclerBlock renders SC-23 inside a standard surface container.
func RenderThermocyclerBlock(tok tokens.Tokens, st *ThermocyclerState, mobile bool) ui.Element {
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
		RenderThermocyclerContent(tok, st, mobile)
	})
}

// RenderThermocyclerContent renders SC-23 presets, vector step-temperature polyline, lid safety & stage cards.
func RenderThermocyclerContent(tok tokens.Tokens, st *ThermocyclerState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		eval := asterdoc.EvaluateThermocycler(st.Model)
		blkIssue, isBlocked := asterdoc.HasBlockingThermocyclerIssue(eval)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "PCR / qPCR 热循环程序"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			lidTone := "success"
			if st.Model.LidTempC <= eval.MaxStepTempC+1.99 {
				lidTone = "danger"
			}
			wave1StatusBadge(tok, fmt.Sprintf("热盖 %.0f°C", st.Model.LidTempC), lidTone)
			wave1StatusBadge(tok, fmt.Sprintf("总耗时 %s (升降温 +%.0fs)", asterdoc.FormatCompactMin(eval.TotalSec/60.0), eval.RampSec), "accent")
			if eval.TotalCycles > 0 {
				wave1StatusBadge(tok, fmt.Sprintf("×%d 循环", eval.TotalCycles), "neutral")
			}
		})

		if !st.ReadOnly {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				presets := []struct {
					Key   string
					Label string
				}{
					{"standard_pcr", "常规 PCR"},
					{"rt_qpcr_sybr", "SYBR qPCR"},
					{"touchdown_pcr", "Touchdown"},
				}
				for _, p := range presets {
					pr := p
					wave1PillKey(tok, fmt.Sprintf("tc-preset:%s:%s", st.ID, pr.Key), pr.Label, st.Model.Preset == pr.Key, func() {
						if st.OnSwitchPreset != nil {
							st.OnSwitchPreset(pr.Key)
							return
						}
						next := asterdoc.DefaultThermocyclerModel(pr.Key)
						next.ID = st.Model.ID
						st.Model = next
						st.touch(true)
					})
				}
			})
		}

		if isBlocked {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.DangerBg),
				s.BorderWidth(1),
				s.BorderColor(tok.Danger.Alpha(0.45)),
			).Children(func() {
				ui.Text("阻断校验：" + blkIssue.Message).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.DangerText))
			})
		}

		// Thermal profile polyline diagram
		var flatSteps []asterdoc.ThermocyclerStep
		for _, stage := range st.Model.Stages {
			flatSteps = append(flatSteps, stage.Steps...)
		}
		profH := float32(168)
		if mobile {
			profH = 152
		}
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(profH),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			if len(flatSteps) == 0 {
				return
			}
			padX := float32(14)
			plotX := r.X + padX
			plotW := r.W - padX*2
			plotY := r.Y + 26
			plotH := r.H - 48
			if plotW <= 30 || plotH <= 30 {
				return
			}
			tempY := func(tempC float64) float32 {
				clamped := math.Max(0, math.Min(100, tempC))
				return plotY + plotH - float32(clamped/100.0)*plotH
			}
			// Heated lid reference line
			lidY := plotY - 4
			p.Line(plotX, lidY, plotX+plotW, lidY, 1, tok.BorderStrong)
			lidTs := p.ShapeText(fmt.Sprintf("Lid %.0f°C", st.Model.LidTempC), s.FontSize(float32(tok.TextMeta)), 0)
			p.Text(lidTs, plotX+2, r.Y+4, tok.TextMuted)

			stepW := plotW / float32(len(flatSteps))
			path := &ui.Path{}
			type placedRect struct {
				x0, y0, x1, y1 float32
			}
			var placed []placedRect
			overlaps := func(a placedRect) bool {
				for _, b := range placed {
					if a.x0 < b.x1+4 && a.x1+4 > b.x0 && a.y0 < b.y1+2 && a.y1+2 > b.y0 {
						return true
					}
				}
				return false
			}
			type stepLabelItem struct {
				tempLine string
				durLine  string
				single   string
				sx       float32
				ex       float32
				sy       float32
				col      s.Color
				read     bool
			}
			items := make([]stepLabelItem, 0, len(flatSteps))
			for idx, step := range flatSteps {
				sx := plotX + float32(idx)*stepW
				ex := sx + stepW - 4
				sy := tempY(step.TempC)
				if idx == 0 {
					path.MoveTo(sx, sy)
				} else {
					path.LineTo(sx, sy)
					p.Line(sx-2, plotY, sx-2, plotY+plotH, 1, tok.BorderSubtle.Alpha(0.5))
				}
				path.LineTo(ex, sy)

				dur := "∞"
				if !step.InfiniteHold {
					dur = fmt.Sprintf("%ds", step.DurationSec)
				}
				tempStr := fmt.Sprintf("%.0f°C", step.TempC)
				single := tempStr + "·" + dur
				if step.PlateRead {
					single += " [读]"
					dur += "·读"
				}
				col := tok.Text
				if step.PlateRead {
					col = tok.Accent
				}
				items = append(items, stepLabelItem{
					tempLine: tempStr,
					durLine:  dur,
					single:   single,
					sx:       sx,
					ex:       ex,
					sy:       sy,
					col:      col,
					read:     step.PlateRead,
				})
			}
			p.StrokePath(path, 2.2, tok.Accent)

			for _, it := range items {
				cx := (it.sx + it.ex) * 0.5
				if it.read {
					p.Fill(ui.Rect{X: cx - 3, Y: it.sy - 3, W: 6, H: 6}, tok.Accent, 3)
				}
				singleTs := p.ShapeText(it.single, s.FontSize(float32(tok.TextMeta)), 0)
				twoLines := float32(singleTs.Width) > (it.ex-it.sx)+2
				var w, h float32
				l1 := singleTs
				l2 := singleTs
				if twoLines {
					l1 = p.ShapeText(it.tempLine, s.FontSize(float32(tok.TextMeta)), 0)
					l2 = p.ShapeText(it.durLine, s.FontSize(float32(tok.TextMeta)), 0)
					w = float32(math.Max(float64(l1.Width), float64(l2.Width)))
					h = float32(l1.Height + l2.Height)
				} else {
					w = float32(singleTs.Width)
					h = float32(singleTs.Height)
				}
				tx := cx - w*0.5
				if tx < plotX {
					tx = plotX
				}
				if tx+w > plotX+plotW {
					tx = plotX + plotW - w
				}
				minY := lidY + 4
				maxY := r.Y + r.H - h - 2
				cands := []float32{
					it.sy - h - 5,
					it.sy + 6,
					it.sy - h - float32(tok.TextMeta) - 9,
					it.sy + float32(tok.TextMeta) + 9,
				}
				chosenY := cands[0]
				if chosenY < minY {
					chosenY = it.sy + 6
				}
				for _, cy := range cands {
					if cy < minY || cy > maxY {
						continue
					}
					candRect := placedRect{x0: tx, y0: cy, x1: tx + w, y1: cy + h}
					if !overlaps(candRect) {
						chosenY = cy
						break
					}
				}
				if chosenY < minY {
					chosenY = minY
				}
				if chosenY > maxY {
					chosenY = maxY
				}
				placed = append(placed, placedRect{x0: tx, y0: chosenY, x1: tx + w, y1: chosenY + h})
				if twoLines {
					p.Text(l1, tx+(w-float32(l1.Width))*0.5, chosenY, it.col)
					p.Text(l2, tx+(w-float32(l2.Width))*0.5, chosenY+float32(l1.Height), tok.TextMuted)
				} else {
					p.Text(singleTs, tx, chosenY, it.col)
				}
			}
		})

		// Stage breakdown rows
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Children(func() {
			for idx, stage := range st.Model.Stages {
				i := idx
				sg := stage
				ui.Row().Style(
					s.Width(s.Fill),
					s.Wrap(true),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				).Children(func() {
					ui.Text(sg.Name).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					wave1StatusBadge(tok, fmt.Sprintf("×%d", sg.Cycles), "accent")
					var parts []string
					for _, sp := range sg.Steps {
						d := "∞"
						if !sp.InfiniteHold {
							d = fmt.Sprintf("%ds", sp.DurationSec)
						}
						readTag := ""
						if sp.PlateRead {
							readTag = " · 光学读数"
						}
						parts = append(parts, fmt.Sprintf("%s %.0f°C/%s%s", sp.Name, sp.TempC, d, readTag))
					}
					ui.Text(strings.Join(parts, "  →  ")).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
					if !st.ReadOnly && sg.Kind == "cycle" {
						wave1PillKey(tok, fmt.Sprintf("tc-cyc-inc:%s:%d", st.ID, i), "+5 循环", false, func() {
							st.Model.Stages[i].Cycles += 5
							st.touch(true)
						})
					}
				})
				if i < len(st.Model.Stages)-1 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
			}
		})
	})
}
