package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ThermocyclerState drives SC-23 thermal cycler stage profile visualization and preset controls.
type ThermocyclerState struct {
	ID             string
	Model          asterdoc.ThermocyclerModel
	ReadOnly       bool
	ShowDetails    bool // SCI-005.5 P3 collapsible details drawer
	Rev            *ui.Signal[uint64]
	OnChange       func()
	OnSwitchPreset func(preset string)
	Arbiter        *GestureArbiter

	interactCtrl  *interact.SessionController
	annealSig     *ui.Signal[float64]
	annealSlotRev *ui.Signal[uint64]
}

// Thermocycler cycle, temperature, and duration safety bounds (FS-2026-005E).
const (
	ThermocyclerMinCycles  = 1
	ThermocyclerMaxCycles  = 99
	ThermocyclerMinTempC   = 0.0
	ThermocyclerMaxTempC   = 105.0
	ThermocyclerMinDurSec  = 1
	ThermocyclerMaxDurSec  = 86400
)

// SetStageCycles updates stage cycles clamped strictly to [1, 99] (guarded by ReadOnly).
func (st *ThermocyclerState) SetStageCycles(stageIdx, cycles int) bool {
	if st == nil || st.ReadOnly || stageIdx < 0 || stageIdx >= len(st.Model.Stages) {
		return false
	}
	if cycles < ThermocyclerMinCycles {
		cycles = ThermocyclerMinCycles
	} else if cycles > ThermocyclerMaxCycles {
		cycles = ThermocyclerMaxCycles
	}
	if st.Model.Stages[stageIdx].Cycles == cycles {
		return false
	}
	st.Model.Stages[stageIdx].Cycles = cycles
	st.touch(true)
	return true
}

// SetStepTempC updates a step's block temperature clamped strictly to [0, 105] °C (guarded by ReadOnly).
func (st *ThermocyclerState) SetStepTempC(stageIdx, stepIdx int, tempC float64) bool {
	if st == nil || st.ReadOnly || stageIdx < 0 || stageIdx >= len(st.Model.Stages) {
		return false
	}
	if stepIdx < 0 || stepIdx >= len(st.Model.Stages[stageIdx].Steps) {
		return false
	}
	if math.IsNaN(tempC) || math.IsInf(tempC, 0) {
		return false
	}
	if tempC < ThermocyclerMinTempC {
		tempC = ThermocyclerMinTempC
	} else if tempC > ThermocyclerMaxTempC {
		tempC = ThermocyclerMaxTempC
	}
	st.Model.Stages[stageIdx].Steps[stepIdx].TempC = tempC
	st.syncAnnealSig()
	st.touch(true)
	return true
}

// SetStepDurationSec updates a step's duration clamped strictly to [1, 86400] s (guarded by ReadOnly).
func (st *ThermocyclerState) SetStepDurationSec(stageIdx, stepIdx, sec int) bool {
	if st == nil || st.ReadOnly || stageIdx < 0 || stageIdx >= len(st.Model.Stages) {
		return false
	}
	if stepIdx < 0 || stepIdx >= len(st.Model.Stages[stageIdx].Steps) {
		return false
	}
	if sec < ThermocyclerMinDurSec {
		sec = ThermocyclerMinDurSec
	} else if sec > ThermocyclerMaxDurSec {
		sec = ThermocyclerMaxDurSec
	}
	st.Model.Stages[stageIdx].Steps[stepIdx].DurationSec = sec
	st.touch(true)
	return true
}

// CancelDrag cleanly aborts any active annealing-temperature drag (for PointerCancel / Esc).
func (st *ThermocyclerState) CancelDrag() {
	if st == nil {
		return
	}
	if st.interactCtrl != nil {
		st.interactCtrl.CancelActive()
	}
	if st.Arbiter != nil && st.Arbiter.ActiveBlockID() == st.ID {
		st.Arbiter.CancelAll("pointer_cancel")
	}
	st.syncAnnealSig()
	bumpRev(st.ensureRev())
}

func (st *ThermocyclerState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.annealSlotRev == nil {
		st.annealSlotRev = ui.NewSignal(uint64(1))
	}
	ensureInteractCtrl(&st.interactCtrl)
	if st.annealSig == nil {
		initTemp := 60.0
		if si, pi, ok := findAnnealingStep(st.Model); ok {
			initTemp = st.Model.Stages[si].Steps[pi].TempC
		}
		st.annealSig = ui.NewSignal(initTemp)
	}
	return st.Rev
}

func (st *ThermocyclerState) syncAnnealSig() {
	st.ensureRev()
	if si, pi, ok := findAnnealingStep(st.Model); ok {
		st.annealSig.Set(st.Model.Stages[si].Steps[pi].TempC)
	}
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

// RenderThermocyclerContent renders SC-23 presets, vector step-temperature cobalt area chart, lid safety & stage cards.
func RenderThermocyclerContent(tok tokens.Tokens, st *ThermocyclerState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		eval := asterdoc.EvaluateThermocycler(st.Model)
		blkIssue, isBlocked := asterdoc.HasBlockingThermocyclerIssue(eval)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
				title := st.Model.Title
				if title == "" {
					title = "PCR / qPCR 热循环程序"
				}
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				metaParts := []string{
					fmt.Sprintf("总耗时 %s (升降温 +%.0fs)", asterdoc.FormatCompactMin(eval.TotalSec/60.0), eval.RampSec),
				}
				if eval.TotalCycles > 0 {
					metaParts = append(metaParts, fmt.Sprintf("×%d 循环", eval.TotalCycles))
				}
				ui.Text(strings.Join(metaParts, " · ")).ContentTransition(motion.NumericRoll()).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
			lidTone := "success"
			if st.Model.LidTempC <= eval.MaxStepTempC+1.99 {
				lidTone = "danger"
			}
			wave1StatusBadge(tok, fmt.Sprintf("热盖 %.0f°C", st.Model.LidTempC), lidTone)
			wave1DetailsToggle(tok, "tc-details:"+st.ID, st.ShowDetails, "升降温明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured KPI strip
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "总耗时", asterdoc.FormatCompactMin(eval.TotalSec/60.0), true) },
			func() { wave1KPIItem(tok, "热盖温度", fmt.Sprintf("%.0f°C", st.Model.LidTempC), true) },
			func() { wave1KPIItem(tok, "循环数", fmt.Sprintf("×%d", eval.TotalCycles), false) },
			func() { wave1KPIItem(tok, "升降温", fmt.Sprintf("+%.0fs", eval.RampSec), false) },
		)
		if st.ShowDetails {
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, fmt.Sprintf("升降温速率 %.1f °C/s · 恒温停留 %.0fs · 峰值温度 %.1f°C", st.Model.RampRateCPerSec, eval.TotalSec-eval.RampSec, eval.MaxStepTempC))
			})
		}

		if !st.ReadOnly {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1SegmentedSwitcher(tok, "tc-preset:"+st.ID, "tc-preset-pill:"+st.ID, st.Model.Preset, []wave1SegmentOption{
					{Key: "standard_pcr", Label: "常规 PCR"},
					{Key: "rt_qpcr_sybr", Label: "SYBR qPCR"},
					{Key: "touchdown_pcr", Label: "Touchdown"},
				}, func(presetKey string) {
					if st.OnSwitchPreset != nil {
						st.OnSwitchPreset(presetKey)
						return
					}
					next := asterdoc.DefaultThermocyclerModel(presetKey)
					next.ID = st.Model.ID
					st.Model = next
					st.syncAnnealSig()
					bumpRev(st.annealSlotRev)
					st.touch(true)
				})
			})
		}

		if isBlocked {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.RecessedWell),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.BorderWidth(0),
			).Children(func() {
				ui.Text("阻断校验：" + blkIssue.Message).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.DangerText))
			})
		}
		// Surface non-blocking safety warnings (e.g. lid_temp_too_low, missing_plate_read) visibly (G-005E-4).
		for _, iss := range eval.Issues {
			if iss.Blocking {
				continue
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Warning.Alpha(0.10)),
				s.BorderWidth(0),
			).Children(func() {
				geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(12), geo.WithStatusLabel("提醒"))
				ui.Text("提醒：" + iss.Message).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.WarningText), s.Grow(1), s.MinWidth(0))
			})
		}

		if len(st.Model.Stages) > 0 {
			railNodes := make([]geo.StepRailNode, 0, len(st.Model.Stages))
			for _, sg := range st.Model.Stages {
				nodeState := geo.StatusPlanned
				if isBlocked {
					nodeState = geo.StatusDanger
				} else if sg.Kind == "cycle" {
					nodeState = geo.StatusActive
				}
				meta := fmt.Sprintf("×%d", sg.Cycles)
				if len(sg.Steps) > 0 {
					meta = fmt.Sprintf("×%d · %d 步", sg.Cycles, len(sg.Steps))
				}
				railNodes = append(railNodes, geo.StepRailNode{
					Label:    sg.Name,
					Meta:     meta,
					State:    nodeState,
					Progress: 0,
					Active:   sg.Kind == "cycle",
				})
			}
			geo.StepRail(tok, railNodes, geo.WithStepAxis(geo.AxisHorizontal), geo.WithSignalDoneNodes(), geo.WithStepRailLabel("热循环阶段"))
		}

	})

	renderThermalChart := func() {
		profH := float32(216)
		if mobile {
			profH = 172
		}
		chartPanelAttrs := []s.Attr{
			s.Radius(float32(tok.PanelRadius)),
			s.Background(tok.Elevated.Alpha(0.55)),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		}
		if mobile {
			chartPanelAttrs = append(chartPanelAttrs, s.Width(s.Fill))
		} else {
			chartPanelAttrs = append(chartPanelAttrs, s.Grow(3), s.MinWidth(380), s.MaxWidth(540))
		}
		ui.Column().Style(chartPanelAttrs...).Children(func() {
			// Integrated annealing band control in the thermal profile header.
			// Keyed by st.annealSlotRev (sibling to wave1Show(rev)) so dragging never unmounts AxisHandle.
			if !st.ReadOnly {
				wave1Show(st.annealSlotRev, func() {
					si, pi, ok := findAnnealingStep(st.Model)
					if !ok {
						return
					}
					stepName := st.Model.Stages[si].Steps[pi].Name
					if stepName == "" {
						stepName = "退火温度"
					}
					axisW := float32(180)
					if mobile {
						axisW = 144
					}
					applyTm := func(tempC float64, commit bool) {
						if si >= len(st.Model.Stages) || pi >= len(st.Model.Stages[si].Steps) {
							return
						}
						st.Model.Stages[si].Steps[pi].TempC = tempC
						if commit {
							st.touch(true)
						} else {
							bumpRev(rev)
						}
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Wrap(mobile),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Gap(float32(tok.Spacing8)),
					).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							ui.Dynamic(func() {
								curTm := st.annealSig.Get()
								ui.Text(fmt.Sprintf("%s · %.1f°C", stepName, curTm)).Style(
									s.FontSize(float32(tok.TextData)),
									s.FontWeight(s.Semibold),
									s.FontFeatures("tnum"),
									s.TextColor(tok.InfoText),
									s.SingleLine(true),
								)
							})
							ui.Text("40–75°C").Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontFeatures("tnum"),
								s.TextColor(tok.TextMuted),
								s.SingleLine(true),
							)
						})
						interact.AxisHandle(
							tok,
							st.annealSig,
							interact.WithAxisLabel(stepName),
							interact.WithAxisOrientation(interact.AxisHorizontal),
							interact.WithAxisSize(axisW, 36),
							interact.WithAxisConstraint(AnnealingTmConstraint(st.ReadOnly)),
							interact.WithAxisReferences(
								interact.AxisReference{Value: 55, Label: "55°C", Color: tok.TextMuted.Alpha(0.35)},
								interact.AxisReference{Value: 60, Label: "60°C", Color: tok.InfoText.Alpha(0.40)},
								interact.AxisReference{Value: 68, Label: "68°C", Color: tok.TextMuted.Alpha(0.35)},
							),
							interact.WithAxisController(ensureInteractCtrl(&st.interactCtrl)),
							interact.WithAxisValueLabel(true),
							interact.WithAxisHooks(interact.DragHooks[float64]{
								OnPreview: func(cur float64) {
									applyTm(cur, false)
								},
								OnCommit: func(_, final float64) {
									applyTm(final, true)
								},
								OnCancel: func(start float64) {
									st.annealSig.Set(start)
									applyTm(start, false)
								},
							}),
						)
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				})
			}

			wave1Show(rev, func() {
				type tcCycleZone struct {
					startIdx int
					endIdx   int
					cycles   int
				}
				var flatSteps []asterdoc.ThermocyclerStep
				var cycleZones []tcCycleZone
				for _, stage := range st.Model.Stages {
					startIdx := len(flatSteps)
					flatSteps = append(flatSteps, stage.Steps...)
					if stage.Kind == "cycle" && stage.Cycles > 1 && len(stage.Steps) > 0 {
						cycleZones = append(cycleZones, tcCycleZone{
							startIdx: startIdx,
							endIdx:   len(flatSteps) - 1,
							cycles:   stage.Cycles,
						})
					}
				}
				ui.Box().Style(s.Width(s.Fill), s.Height(profH)).Draw(func(p *ui.Painter, r ui.Rect) {
				if len(flatSteps) == 0 {
					return
				}
				leftAxisW := float32(42)
				plotX := r.X + leftAxisW
				plotW := r.W - leftAxisW - 14
				plotY := r.Y + 28
				plotH := r.H - 44
				if plotW <= 30 || plotH <= 30 {
					return
				}
				tempY := func(tempC float64) float32 {
					clamped := math.Max(0, math.Min(105, tempC))
					return plotY + plotH - float32(clamped/105.0)*plotH
				}

				// Faint 50/60/72/95°C horizontal reference gridlines + right-aligned tnum ticks
				for _, tickC := range []float64{50, 60, 72, 95} {
					ty := tempY(tickC)
					p.Line(plotX, ty, plotX+plotW, ty, 1, tok.HairlineDivider)
					tTs := p.ShapeText(fmt.Sprintf("%.0f°", tickC), s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(tTs, plotX-6-float32(tTs.Width), ty-float32(tTs.Height)*0.5, tok.TextMuted)
				}

				// Subtle heated lid dashed reference line at top
				lidY := plotY - 6
				lidPath := (&ui.Path{}).MoveTo(plotX, lidY).LineTo(plotX+plotW, lidY).Dash(0, 4, 4).Cap(ui.RoundCap)
				p.StrokePath(lidPath, 1, tok.BorderStrong)
				lidTs := p.ShapeText(fmt.Sprintf("热盖 %.0f°C", st.Model.LidTempC), s.FontSize(float32(tok.TextMeta)), 0)
				p.Text(lidTs, plotX+2, r.Y+5, tok.TextMuted)

				stepW := plotW / float32(len(flatSteps))

				// Vertical translucent cycle highlight zone (e.g. ×45)
				for _, cz := range cycleZones {
					zx0 := plotX + float32(cz.startIdx)*stepW
					zx1 := plotX + float32(cz.endIdx+1)*stepW
					if zx1 > zx0+4 {
						p.Fill(ui.Rect{X: zx0 + 1, Y: plotY, W: zx1 - zx0 - 2, H: plotH}, tok.InfoText.Alpha(0.055), float32(tok.ControlRadius))
						cycLbl := fmt.Sprintf("×%d", cz.cycles)
						cTs := p.ShapeText(cycLbl, s.FontSize(float32(tok.TextMeta)), 0)
						pillW := float32(cTs.Width) + 10
						pillH := float32(cTs.Height) + 4
						pillX := zx0 + ((zx1-zx0)-pillW)*0.5
						p.Fill(ui.Rect{X: pillX, Y: r.Y + 4, W: pillW, H: pillH}, tok.InfoBg, float32(tok.ControlRadius))
						p.Text(cTs, pillX+5, r.Y+6, tok.InfoText)
					}
				}

				tracePath := (&ui.Path{}).Join(ui.RoundJoin).Cap(ui.RoundCap)
				areaPath := &ui.Path{}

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
				rampW := stepW * 0.22
				if rampW > 12 {
					rampW = 12
				}
				if rampW < 3 {
					rampW = 3
				}
				var firstX, lastX float32
				for idx, step := range flatSteps {
					sx := plotX + float32(idx)*stepW
					ex := sx + stepW - 3
					sy := tempY(step.TempC)
					holdStart := sx + rampW
					if holdStart > ex-2 {
						holdStart = sx
					}
					if idx == 0 {
						firstX = sx
						tracePath.MoveTo(sx, sy)
						areaPath.MoveTo(sx, plotY+plotH)
						areaPath.LineTo(sx, sy)
					} else {
						tracePath.LineTo(holdStart, sy)
						areaPath.LineTo(holdStart, sy)
					}
					tracePath.LineTo(ex, sy)
					areaPath.LineTo(ex, sy)
					lastX = ex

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
						col = tok.InfoText
					}
					items = append(items, stepLabelItem{
						tempLine: tempStr,
						durLine:  dur,
						single:   single,
						sx:       holdStart,
						ex:       ex,
						sy:       sy,
						col:      col,
						read:     step.PlateRead,
					})
				}

				if len(flatSteps) > 0 {
					areaPath.LineTo(lastX, plotY+plotH)
					areaPath.LineTo(firstX, plotY+plotH)
					areaPath.Close()
					p.FillPathGradient(areaPath, ui.LinearGradient{
						From:  tok.InfoText.Alpha(0.14),
						To:    tok.InfoText.Alpha(0.03),
						Angle: 180,
						Oklab: true,
					})
					p.StrokePath(tracePath, 2.5, tok.InfoText)
				}

				for _, it := range items {
					cx := (it.sx + it.ex) * 0.5
					if it.read {
						// Glowing white-core cobalt halo ring node on [读] steps
						p.Fill(ui.Rect{X: cx - 8, Y: it.sy - 8, W: 16, H: 16}, tok.InfoText.Alpha(0.18), 8)
						p.Fill(ui.Rect{X: cx - 5, Y: it.sy - 5, W: 10, H: 10}, tok.InfoText, 5)
						p.Fill(ui.Rect{X: cx - 2.25, Y: it.sy - 2.25, W: 4.5, H: 4.5}, tok.Surface, 2.25)
					} else {
						p.Fill(ui.Rect{X: cx - 2.5, Y: it.sy - 2.5, W: 5, H: 5}, tok.InfoText, 2.5)
					}

					singleTs := p.ShapeText(it.single, s.FontSize(float32(tok.TextMeta)), 0)
					twoLines := float32(singleTs.Width) > (it.ex-it.sx)+4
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
					minY := plotY + 2
					maxY := r.Y + r.H - h - 2
					cands := []float32{
						it.sy - h - 7,
						it.sy + 8,
						it.sy - h - float32(tok.TextMeta) - 10,
						it.sy + float32(tok.TextMeta) + 10,
					}
					chosenY := cands[0]
					if chosenY < minY {
						chosenY = it.sy + 8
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
			})
		})
	}

	renderStageList := func() {
		wave1Show(rev, func() {
			listAttrs := []s.Attr{
				s.Radius(float32(tok.PanelRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			}
			if mobile {
				listAttrs = append(listAttrs, s.Width(s.Fill))
			} else {
				listAttrs = append(listAttrs, s.Grow(2), s.MinWidth(260))
			}
			ui.Column().Style(listAttrs...).Children(func() {
				for idx, stage := range st.Model.Stages {
					i := idx
					sg := stage
					tone := "neutral"
					if sg.Kind == "cycle" {
						tone = "info"
					}
					ui.Column().Style(
						s.Width(s.Fill),
						s.Gap(float32(tok.Spacing4)),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(sg.Name).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
							wave1StatusBadge(tok, fmt.Sprintf("×%d", sg.Cycles), tone)
							ui.Spacer()
							if !st.ReadOnly && sg.Kind == "cycle" {
								wave1PillKey(tok, fmt.Sprintf("tc-cyc-dec:%s:%d", st.ID, i), "-5 循环", false, func() {
									st.SetStageCycles(i, st.Model.Stages[i].Cycles-5)
								})
								wave1PillKey(tok, fmt.Sprintf("tc-cyc-inc:%s:%d", st.ID, i), "+5 循环", false, func() {
									st.SetStageCycles(i, st.Model.Stages[i].Cycles+5)
								})
							}
						})
						var parts []string
						for _, sp := range sg.Steps {
							d := "∞"
							if !sp.InfiniteHold {
								if sp.DurationSec >= 60 {
									if sp.DurationSec%60 == 0 {
										d = fmt.Sprintf("%d min", sp.DurationSec/60)
									} else {
										d = fmt.Sprintf("%dm %ds", sp.DurationSec/60, sp.DurationSec%60)
									}
								} else {
									d = fmt.Sprintf("%ds", sp.DurationSec)
								}
							}
							readTag := ""
							if sp.PlateRead {
								readTag = " · 光学读数"
							}
							parts = append(parts, fmt.Sprintf("%s %s°C/%s%s", sp.Name, strconv.FormatFloat(sp.TempC, 'f', -1, 64), d, readTag))
						}
						ui.Text(strings.Join(parts, "  →  ")).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
						)
					})
					if i < len(st.Model.Stages)-1 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					}
				}
			})
		})
	}

	if mobile {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
			renderThermalChart()
			renderStageList()
		})
	} else {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing16))).Children(func() {
			renderThermalChart()
			renderStageList()
		})
	}
}
