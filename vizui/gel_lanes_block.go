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

// GelLanesState drives SC-05 electrophoresis gel lane planning and log-scale visualization.
type GelLanesState struct {
	ID            string
	Model         asterdoc.GelLanesModel
	SelectedLane  int
	ReadOnly      bool
	Rev           *ui.Signal[uint64]
	OnChange      func()
	OnSwitchKind  func(kind string)
}

func (st *GelLanesState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *GelLanesState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

// RenderGelLanesBlock renders the SC-05 electrophoresis gel planner inside a standard surface container.
func RenderGelLanesBlock(tok tokens.Tokens, st *GelLanesState, mobile bool) ui.Element {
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
		RenderGelLanesContent(tok, st, mobile)
	})
}

// RenderGelLanesContent renders SC-05 inner content (gel kind, log10 band ruler, lane planning table).
func RenderGelLanesContent(tok tokens.Tokens, st *GelLanesState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		issues := asterdoc.ValidateGelLanes(st.Model)
		blkIssue, isBlocked := asterdoc.HasBlockingGelLanesIssue(issues)

		// Header row: title + gel system + strict unit badge
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "电泳凝胶泳道规划"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			kindLbl := "SDS-PAGE"
			if st.Model.GelKind == "agarose" {
				kindLbl = "Agarose 凝胶"
			}
			wave1StatusBadge(tok, fmt.Sprintf("%s %.1f%%", kindLbl, st.Model.GelPercent), "accent")
			wave1StatusBadge(tok, fmt.Sprintf("标尺 %s (非物理距离 mm)", st.Model.AxisUnit), "neutral")
			wave1StatusBadge(tok, fmt.Sprintf("%d 孔梳 · 上限 %.0f µL/孔", st.Model.CombSlots, st.Model.MaxWellVolUL), "neutral")
		})

		// Mode switcher pills (protein kDa vs nucleic acid bp) when editable
		if !st.ReadOnly {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1PillKey(tok, "gel-kind-sds:"+st.ID, "蛋白 SDS-PAGE (kDa)", st.Model.GelKind != "agarose", func() {
					if st.OnSwitchKind != nil {
						st.OnSwitchKind("sds_page")
						return
					}
					st.Model = asterdoc.DefaultGelLanesModel("sds_page")
					st.touch(true)
				})
				wave1PillKey(tok, "gel-kind-dna:"+st.ID, "核酸琼脂糖 (bp)", st.Model.GelKind == "agarose", func() {
					if st.OnSwitchKind != nil {
						st.OnSwitchKind("agarose")
						return
					}
					st.Model = asterdoc.DefaultGelLanesModel("agarose")
					st.touch(true)
				})
				wave1PillKey(tok, "gel-batch-load:"+st.ID, "批量上样 15 µL", false, func() {
					for i := range st.Model.Lanes {
						if !strings.EqualFold(st.Model.Lanes[i].Role, "ladder") && st.Model.Lanes[i].Role != "blank" {
							st.Model.Lanes[i].LoadVolUL = 15
						}
					}
					st.touch(true)
				})
				wave1PillKey(tok, "gel-add-lane:"+st.ID, "+ 新增泳道", false, func() {
					no := len(st.Model.Lanes) + 1
					st.Model.Lanes = append(st.Model.Lanes, asterdoc.GelLaneSlot{
						LaneNo:       no,
						SlotKey:      fmt.Sprintf("%d", no),
						Role:         "sample",
						GroupID:      "Model",
						Label:        fmt.Sprintf("Sample L%d", no),
						LoadVolUL:    10,
						ExpectedSize: 55,
						ExpectedUnit: st.Model.AxisUnit,
					})
					if no > st.Model.CombSlots {
						st.Model.CombSlots = no
					}
					st.SelectedLane = no
					st.touch(true)
				})
			})
		}

		// Legend distinguishing Marker calibration vs planned reference bands
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Text("━ Marker 参考位置").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Accent))
			ui.Text("┄ 预期目标条带 (规划参考，非实测条带)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		})

		// Blocking / warning banner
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

		// Non-linear log10 gel slab schematic preserving all CombSlots physical positions
		gelH := float32(224)
		if mobile {
			gelH = 192
		}
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(gelH),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Draw(func(p *ui.Painter, r ui.Rect) {
				leftAxisW := float32(62)
				plotX := r.X + leftAxisW
				plotW := r.W - leftAxisW - 12
				plotY := r.Y + 22
				plotH := r.H - 36
				if plotW <= 40 || plotH <= 40 {
					return
				}
				p.Fill(ui.Rect{X: plotX, Y: plotY, W: plotW, H: plotH}, tok.Elevated, 4)
				p.Border(ui.Rect{X: plotX, Y: plotY, W: plotW, H: plotH}, tok.BorderStrong, 1, 4)

				for _, b := range st.Model.LadderMarks {
					by := plotY + float32(b.Rf)*plotH
					p.Line(plotX, by, plotX+plotW, by, 1, tok.BorderSubtle)
					lbl := fmt.Sprintf("%.0f %s", b.Size, b.Unit)
					ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(ts, r.X+6, by-7, tok.TextMuted)
				}

				totalSlots := st.Model.CombSlots
				if len(st.Model.Lanes) > totalSlots {
					totalSlots = len(st.Model.Lanes)
				}
				if totalSlots < 1 {
					return
				}
				laneByNo := map[int]asterdoc.GelLaneSlot{}
				for _, l := range st.Model.Lanes {
					laneByNo[l.LaneNo] = l
				}
				laneW := plotW / float32(totalSlots)
				for slotNo := 1; slotNo <= totalSlots; slotNo++ {
					lx := plotX + float32(slotNo-1)*laneW
					lane, occupied := laneByNo[slotNo]
					wellRect := ui.Rect{X: lx + 3, Y: plotY - 12, W: maxF32(10, laneW-6), H: 10}
					wellBg := tok.Canvas
					wellBd := tok.BorderSubtle
					if occupied {
						wellBg = tok.Surface
						wellBd = tok.BorderStrong
						if st.Model.MaxWellVolUL > 0 && lane.LoadVolUL > st.Model.MaxWellVolUL {
							wellBg = tok.DangerBg
							wellBd = tok.Danger
						} else if lane.LaneNo == st.SelectedLane {
							wellBg = tok.AccentSoftBg
							wellBd = tok.Accent
						}
					}
					p.Fill(wellRect, wellBg, 2)
					p.Border(wellRect, wellBd, 1, 2)

					lTxt := p.ShapeText(fmt.Sprintf("L%d", slotNo), s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(lTxt, lx+4, plotY+plotH+2, tok.TextMuted)
					if !occupied {
						continue
					}

					if strings.EqualFold(lane.Role, "ladder") {
						for _, b := range st.Model.LadderMarks {
							by := plotY + float32(b.Rf)*plotH
							p.Fill(ui.Rect{X: lx + 5, Y: by - 2, W: maxF32(6, laneW-10), H: 4}, tok.Accent, 2)
						}
						continue
					}

					sizes := lane.TargetSizes
					if len(sizes) == 0 && lane.ExpectedSize > 0 {
						sizes = []float64{lane.ExpectedSize}
					}
					for _, sz := range sizes {
						if sz <= 0 {
							continue
						}
						if rf, ok := asterdoc.LogRfFromSize(st.Model.LadderMarks, sz); ok {
							by := plotY + float32(rf)*plotH
							bandCol := tok.Text.Alpha(0.55)
							if strings.EqualFold(lane.Role, "negative_control") {
								bandCol = tok.BorderStrong
							}
							// Segmented dashed planned band (visually distinct from solid measured bands)
							bw := maxF32(8, laneW-12)
							segW := maxF32(4, (bw-6)/3)
							p.Fill(ui.Rect{X: lx + 6, Y: by - 1.5, W: segW, H: 3}, bandCol, 1)
							p.Fill(ui.Rect{X: lx + 6 + segW + 3, Y: by - 1.5, W: segW, H: 3}, bandCol, 1)
							if bw > segW*2+6 {
								p.Fill(ui.Rect{X: lx + 6 + (segW+3)*2, Y: by - 1.5, W: segW, H: 3}, bandCol, 1)
							}
						}
					}
				}
		})

		// Per-lane tabular rows inside a single grouped container (no card-inside-card borders)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Children(func() {
			for idx, ln := range st.Model.Lanes {
				i := idx
				lane := ln
				overflow := st.Model.MaxWellVolUL > 0 && lane.LoadVolUL > st.Model.MaxWellVolUL
				bg := tok.Canvas
				if lane.LaneNo == st.SelectedLane {
					bg = tok.AccentSoftBg
				} else if overflow {
					bg = tok.DangerBg
				}
				ui.Row().Style(
					s.Width(s.Fill),
					s.Wrap(true),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Background(bg),
				).Children(func() {
					ui.Text(fmt.Sprintf("L%d", lane.LaneNo)).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Accent))
					name := lane.Label
					if name == "" {
						name = lane.SampleID
					}
					if name == "" {
						name = "未命名泳道"
					}
					ui.Text(name).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					wave1StatusBadge(tok, lane.Role, roleToneForGel(lane.Role))
					volTxt := fmt.Sprintf("%.1f / %.0f µL", lane.LoadVolUL, st.Model.MaxWellVolUL)
					volTone := "neutral"
					if overflow {
						volTone = "danger"
					}
					wave1StatusBadge(tok, volTxt, volTone)
					if len(lane.TargetProteins) > 0 {
						ui.Text("面板 " + strings.Join(lane.TargetProteins, "/")).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
						)
					} else if lane.ExpectedSize > 0 {
						rfTxt := ""
						if rf, ok := asterdoc.LogRfFromSize(st.Model.LadderMarks, lane.ExpectedSize); ok {
							rfTxt = fmt.Sprintf(" · Rf %.2f", math.Round(rf*100)/100)
						}
						ui.Text(fmt.Sprintf("目的条带 %.0f %s%s", lane.ExpectedSize, lane.ExpectedUnit, rfTxt)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
						)
					}
					if !st.ReadOnly {
						wave1PillKey(tok, fmt.Sprintf("gel-vol-dec:%s:%d", st.ID, i), "-5 µL", false, func() {
							if st.Model.Lanes[i].LoadVolUL >= 5 {
								st.Model.Lanes[i].LoadVolUL -= 5
							}
							st.SelectedLane = st.Model.Lanes[i].LaneNo
							st.touch(true)
						})
						wave1PillKey(tok, fmt.Sprintf("gel-vol-inc:%s:%d", st.ID, i), "+5 µL", false, func() {
							st.Model.Lanes[i].LoadVolUL += 5
							st.SelectedLane = st.Model.Lanes[i].LaneNo
							st.touch(true)
						})
					}
				})
				if i < len(st.Model.Lanes)-1 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
			}
		})
	})
}

func roleToneForGel(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "ladder":
		return "accent"
	case "negative_control", "blank":
		return "warning"
	default:
		return "neutral"
	}
}

func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
