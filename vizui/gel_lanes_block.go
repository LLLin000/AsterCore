package vizui

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// GelLanesState drives SC-05 electrophoresis gel lane planning and log-scale visualization.
type GelLanesState struct {
	ID               string
	Model            asterdoc.GelLanesModel
	SelectedLane     int
	ReadOnly         bool
	ExpandedEdit     bool   // XC-2026-005 D-XC005-1: mobile read-only preview default
	ShowDetails      bool   // SCI-005.5 P3 collapsible details drawer
	OnOpenExpanded   func() // Optional host full-screen editor callback
	Rev              *ui.Signal[uint64]
	OnChange         func()
	OnSwitchKind     func(kind string)
	Arbiter          *GestureArbiter
	lastCassetteRect ui.Rect
}

// localizedGelLaneRole returns researcher-facing Chinese labels for gel lane roles.
func localizedGelLaneRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "ladder", "marker":
		return "分子量标准"
	case "sample":
		return "样本"
	case "negative_control":
		return "阴性对照"
	case "positive_control":
		return "阳性对照"
	case "blank":
		return "空白对照"
	case "ntc":
		return "无模板对照"
	case "loading_control":
		return "内参对照"
	case "":
		return "未指定"
	default:
		return "样本"
	}
}

// HandleCanvasPointer performs lane hit-testing on the gel cassette canvas so clicking
// any lane selects it and syncs with the right-side lane list. Also cleans up PointerCancel.
func (st *GelLanesState) HandleCanvasPointer(ev ui.PointerEvent, rect ui.Rect) bool {
	if st == nil {
		return false
	}
	if rect.W > 0 && rect.H > 0 {
		st.lastCassetteRect = rect
	}
	if ev.Kind == ui.PointerCancel {
		if st.Arbiter != nil && st.Arbiter.ActiveBlockID() == st.ID {
			st.Arbiter.CancelAll("pointer_cancel")
		}
		return true
	}
	if ev.Kind != ui.PointerPress || ev.Button != 0 {
		return false
	}
	leftAxisW := float32(58)
	plotX := rect.X + leftAxisW
	plotW := rect.W - leftAxisW - 12
	if plotW <= 40 || ev.X < plotX || ev.X > plotX+plotW {
		return false
	}
	totalSlots := st.Model.CombSlots
	if len(st.Model.Lanes) > totalSlots {
		totalSlots = len(st.Model.Lanes)
	}
	if totalSlots < 1 {
		return false
	}
	laneW := plotW / float32(totalSlots)
	slotNo := int((ev.X-plotX)/laneW) + 1
	if slotNo < 1 {
		slotNo = 1
	} else if slotNo > totalSlots {
		slotNo = totalSlots
	}
	st.SelectedLane = slotNo
	st.touch(false)
	return true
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

func (st *GelLanesState) ToggleExpanded() {
	if st == nil {
		return
	}
	if !st.ExpandedEdit && st.OnOpenExpanded != nil {
		st.OnOpenExpanded()
		return
	}
	st.ExpandedEdit = !st.ExpandedEdit
	bumpRev(st.ensureRev())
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
		mobileReadOnly := ShouldDefaultMobileReadOnly(mobile, st.ExpandedEdit)
		effectiveReadOnly := st.ReadOnly || mobileReadOnly

		// Header row: title + gel system + strict unit badge
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "电泳凝胶泳道规划"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			kindLbl := "SDS-PAGE"
			if st.Model.GelKind == "agarose" {
				kindLbl = "琼脂糖凝胶 (Agarose)"
			}
			wave1StatusBadge(tok, fmt.Sprintf("%s %.1f%%", kindLbl, st.Model.GelPercent), "info")
			wave1StatusBadge(tok, fmt.Sprintf("标尺 %s (非物理距离 mm)", st.Model.AxisUnit), "neutral")
			wave1StatusBadge(tok, fmt.Sprintf("%d 孔梳 · 上限 %.0f µL/孔", st.Model.CombSlots, st.Model.MaxWellVolUL), "neutral")
			ui.Spacer()
			wave1DetailsToggle(tok, "gel-details:"+st.ID, st.ShowDetails, "标尺明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured parameter strip
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "孔容上限", fmt.Sprintf("%.0f µL", st.Model.MaxWellVolUL), true) },
			func() { wave1KPIItem(tok, "泳道数", fmt.Sprintf("%d / %d", len(st.Model.Lanes), st.Model.CombSlots), true) },
			func() { wave1KPIItem(tok, "胶浓度", fmt.Sprintf("%.1f%%", st.Model.GelPercent), false) },
			func() { wave1KPIItem(tok, "迁移标尺", st.Model.AxisUnit, false) },
		)
		if st.ShowDetails {
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, fmt.Sprintf("Marker 预设：%s · %d 条校准带（严禁混用物理 mm/cm 刻度）", firstNonEmptyViz(st.Model.MarkerName, "默认标准"), len(st.Model.LadderMarks)))
			})
		}

		if mobile {
			wave1MobilePreviewGateBar(tok, "gel-mobile-edit:"+st.ID, st.ExpandedEdit, st.ToggleExpanded)
		}

		// Mode switcher segmented track (protein kDa vs nucleic acid bp) + quick actions when editable
		if !effectiveReadOnly {
			activeKind := "sds_page"
			if st.Model.GelKind == "agarose" {
				activeKind = "agarose"
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1SegmentedSwitcher(tok, "gel-kind:"+st.ID, "gel-kind-pill:"+st.ID, activeKind, []wave1SegmentOption{
					{Key: "sds_page", Label: "蛋白 SDS-PAGE (kDa)"},
					{Key: "agarose", Label: "核酸琼脂糖 (bp)"},
				}, func(kind string) {
					if st.OnSwitchKind != nil {
						st.OnSwitchKind(kind)
						return
					}
					st.Model = asterdoc.DefaultGelLanesModel(kind)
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
					axisUnit := strings.TrimSpace(st.Model.AxisUnit)
					defaultSize := 55.0
					if strings.EqualFold(st.Model.GelKind, "agarose") || strings.EqualFold(axisUnit, "bp") {
						defaultSize = 500.0
						if axisUnit == "" {
							axisUnit = "bp"
						}
					} else if axisUnit == "" {
						axisUnit = "kDa"
					}
					st.Model.Lanes = append(st.Model.Lanes, asterdoc.GelLaneSlot{
						LaneNo:       no,
						SlotKey:      fmt.Sprintf("%d", no),
						Role:         "sample",
						GroupID:      "",
						Label:        fmt.Sprintf("样本 L%d", no),
						LoadVolUL:    10,
						ExpectedSize: defaultSize,
						ExpectedUnit: axisUnit,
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
			ui.Text("━ Marker 参考位置").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			ui.Text("┄ 预期目标条带 (规划参考，非实测条带)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.InfoText))
		})

		// Blocking / warning banner (borderless soft-tinted)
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

		renderGelCassette := func() {
			gelH := float32(280)
			if mobile {
				gelH = 220
			}
			cassetteAttrs := []s.Attr{
				s.Height(gelH),
				s.Radius(float32(tok.PanelRadius)),
				s.Background(tok.RecessedWell),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			}
			if mobile {
				cassetteAttrs = append(cassetteAttrs, s.Width(s.Fill))
			} else {
				cassetteAttrs = append(cassetteAttrs, s.Grow(3), s.MinWidth(360), s.MaxWidth(520))
			}
			cassetteBox := ui.Box().Style(cassetteAttrs...).Draw(func(p *ui.Painter, r ui.Rect) {
				st.lastCassetteRect = r
				leftAxisW := float32(58)
				plotX := r.X + leftAxisW
				plotW := r.W - leftAxisW - 12
				plotY := r.Y + 26
				plotH := r.H - 44
				if plotW <= 40 || plotH <= 40 {
					return
				}

				gelRad := float32(tok.ControlRadius)
				gelRect := ui.Rect{X: plotX, Y: plotY, W: plotW, H: plotH}
				p.FillGradient(gelRect, ui.LinearGradient{
					From:  tok.Elevated.Alpha(0.50),
					To:    tok.Surface,
					Angle: 180,
					Oklab: true,
				}, gelRad)
				p.Border(gelRect, tok.Border, 1, gelRad)
				if tok.SpecularRimTop.IsSet() {
					p.Line(plotX+gelRad, plotY+0.5, plotX+plotW-gelRad, plotY+0.5, 1, tok.SpecularRimTop)
				}

				// Unit header
				unitTs := p.ShapeText(st.Model.AxisUnit, s.FontSize(float32(tok.TextMeta)), 0)
				p.Text(unitTs, plotX-6-float32(unitTs.Width), r.Y+6, tok.TextMuted)

				// Horizontal log10 gridlines + right-aligned tnum axis ticks
				for _, b := range st.Model.LadderMarks {
					by := plotY + float32(b.Rf)*plotH
					p.Line(plotX+2, by, plotX+plotW-2, by, 1, tok.HairlineDivider)
					lbl := fmt.Sprintf("%.0f", b.Size)
					ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(ts, plotX-6-float32(ts.Width), by-float32(ts.Height)*0.5, tok.TextMuted)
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

					// Subtle vertical translucent lane column
					colBg := tok.RecessedWell.Alpha(0.18)
					if occupied {
						colBg = tok.RecessedWell.Alpha(0.30)
						if lane.LaneNo == st.SelectedLane {
							colBg = tok.InfoBg
						}
					}
					p.Fill(ui.Rect{X: lx + 2, Y: plotY + 4, W: maxF32(6, laneW-4), H: plotH - 8}, colBg, 2)

					// Notched comb loading well along top edge
					wellW := maxF32(10, laneW-6)
					wellX := lx + (laneW-wellW)*0.5
					wellH := float32(13)
					wellY := plotY - 8
					wellRect := ui.Rect{X: wellX, Y: wellY, W: wellW, H: wellH}
					wellBg := tok.Canvas
					wellBd := tok.BorderSubtle
					overflow := false
					if occupied {
						wellBg = tok.Surface
						wellBd = tok.BorderStrong
						if st.Model.MaxWellVolUL > 0 && lane.LoadVolUL > st.Model.MaxWellVolUL {
							overflow = true
							wellBg = tok.Danger.Alpha(0.12)
							wellBd = tok.Danger
						} else if lane.LaneNo == st.SelectedLane {
							wellBd = tok.InfoText
						}
					}
					p.Fill(wellRect, wellBg, 2)
					p.Border(wellRect, wellBd, 1, 2)

					// Proportional loading dye fill + meniscus inside occupied well
					if occupied && lane.LoadVolUL > 0 && st.Model.MaxWellVolUL > 0 {
						fillFrac := float32(lane.LoadVolUL / st.Model.MaxWellVolUL)
						if fillFrac > 1 {
							fillFrac = 1
						}
						if fillFrac < 0.15 {
							fillFrac = 0.15
						}
						liqH := (wellH - 2) * fillFrac
						liqY := wellY + wellH - 1 - liqH
						liqCol := tok.InfoText.Alpha(0.28)
						meniscusCol := tok.InfoText.Alpha(0.75)
						if overflow {
							liqCol = tok.Danger.Alpha(0.32)
							meniscusCol = tok.Danger
						}
						p.Fill(ui.Rect{X: wellX + 1, Y: liqY, W: maxF32(4, wellW-2), H: liqH}, liqCol, 1)
						p.Line(wellX+1, liqY, wellX+wellW-1, liqY, 1.2, meniscusCol)
					}

					lTxt := p.ShapeText(fmt.Sprintf("L%d", slotNo), s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(lTxt, lx+(laneW-float32(lTxt.Width))*0.5, plotY+plotH+4, tok.TextMuted)
					if !occupied {
						continue
					}

					// Pre-stained ladder capsules
					if strings.EqualFold(lane.Role, "ladder") {
						capW := maxF32(8, laneW-10)
						capX := lx + (laneW-capW)*0.5
						capH := float32(5)
						for _, b := range st.Model.LadderMarks {
							by := plotY + float32(b.Rf)*plotH
							capCol := tok.TextMuted
							if strings.EqualFold(b.Unit, "kDa") {
								if math.Abs(b.Size-70) < 1 {
									capCol = tok.Danger
								} else if math.Abs(b.Size-25) < 1 {
									capCol = tok.Success
								}
							} else {
								capCol = tok.InfoText.Alpha(0.72)
							}
							p.Fill(ui.Rect{X: capX, Y: by - capH*0.5, W: capW, H: capH}, capCol, capH*0.5)
						}
						continue
					}

					// Soft 3-layer glowing cool-cobalt / slate planned target bands
					sizes := lane.TargetSizes
					if len(sizes) == 0 && lane.ExpectedSize > 0 {
						sizes = []float64{lane.ExpectedSize}
					}
					bandBase := tok.InfoText
					if strings.EqualFold(lane.Role, "negative_control") {
						bandBase = tok.TextMuted
					}
					for _, sz := range sizes {
						if sz <= 0 {
							continue
						}
						if rf, ok := asterdoc.LogRfFromSize(st.Model.LadderMarks, sz); ok {
							by := plotY + float32(rf)*plotH
							bw := maxF32(8, laneW-10)
							bx := lx + (laneW-bw)*0.5
							p.Fill(ui.Rect{X: bx - 2, Y: by - 4.5, W: bw + 4, H: 9}, bandBase.Alpha(0.11), 4.5)
							p.Fill(ui.Rect{X: bx - 0.5, Y: by - 2.75, W: bw + 1, H: 5.5}, bandBase.Alpha(0.32), 2.75)
							p.Fill(ui.Rect{X: bx + 1, Y: by - 1.25, W: maxF32(4, bw-2), H: 2.5}, bandBase.Alpha(0.85), 1.25)
						}
					}
				}
			})
			if !mobileReadOnly {
				cassetteBox.OnPointer(func(ev ui.PointerEvent) {
					r := st.lastCassetteRect
					// OnPointer delivers element-local coordinates (0..W, 0..H).
					localRect := ui.Rect{X: 0, Y: 0, W: r.W, H: r.H}
					st.HandleCanvasPointer(ev, localRect)
				})
			}
		}

		renderLaneList := func() {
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
				for idx, ln := range st.Model.Lanes {
					i := idx
					lane := ln
					overflow := st.Model.MaxWellVolUL > 0 && lane.LoadVolUL > st.Model.MaxWellVolUL
					bg := s.Transparent
					if lane.LaneNo == st.SelectedLane {
						bg = tok.SelectedRow
					} else if overflow {
						bg = tok.Danger.Alpha(0.08)
					}
					ui.Column().Style(
						s.Width(s.Fill),
						s.Gap(float32(tok.Spacing4)),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Background(bg),
						wave1InteractiveMicro(tok.SelectedRow),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(fmt.Sprintf("L%d", lane.LaneNo)).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.InfoText))
							name := lane.Label
							if name == "" {
								name = lane.SampleID
							}
							if name == "" {
								name = "未命名泳道"
							}
							ui.Text(name).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
							wave1StatusBadge(tok, localizedGelLaneRole(lane.Role), roleToneForGel(lane.Role))
							ui.Spacer()
							volTxt := fmt.Sprintf("%.1f / %.0f µL", lane.LoadVolUL, st.Model.MaxWellVolUL)
							volTone := "neutral"
							loadCol := tok.InfoText
							if overflow {
								volTone = "danger"
								loadCol = tok.Danger
							}
							if st.Model.MaxWellVolUL > 0 {
								loadFrac := float32(lane.LoadVolUL / st.Model.MaxWellVolUL)
								if loadFrac < 0 {
									loadFrac = 0
								}
								if loadFrac > 1 {
									loadFrac = 1
								}
								geo.DensityMeter(tok, loadFrac,
									geo.WithDensityStyle(geo.DensityFluid),
									geo.WithDensityWidth(float32(tok.Spacing32)+float32(tok.Spacing8)),
									geo.WithDensityHeight(float32(tok.Spacing8)*0.75),
									geo.WithDensityColor(loadCol),
									geo.WithDensityLabel(fmt.Sprintf("L%d 上样负荷", lane.LaneNo)),
								)
							}
							wave1StatusBadge(tok, volTxt, volTone)
						})
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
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
								ui.Text(fmt.Sprintf("目的条带 %.0f %s%s", lane.ExpectedSize, lane.ExpectedUnit, rfTxt)).ContentTransition(motion.NumericRoll()).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontFeatures("tnum"),
									s.TextColor(tok.TextMuted),
								)
							}
							ui.Spacer()
							if !effectiveReadOnly {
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
					})
					if i < len(st.Model.Lanes)-1 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					}
				}
			})
		}

		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
				renderGelCassette()
				renderLaneList()
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing16))).Children(func() {
				renderGelCassette()
				renderLaneList()
			})
		}
	})
}

func roleToneForGel(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "ladder":
		return "info"
	case "negative_control", "blank":
		return "neutral"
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
