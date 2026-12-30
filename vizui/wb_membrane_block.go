package vizui

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WBMembraneState drives SC-30 Western Blot membrane cutting, Marker calibration, and per-strip ECL imaging.
type WBMembraneState struct {
	ID              string
	Model           asterdoc.WBMembraneModel
	GelLabel        string
	SampleLaneCount int // linked gel sample lane count (<= 0 defaults to 4)
	SelectedStrip   string
	ReadOnly        bool
	ExpandedEdit    bool   // XC-2026-005 D-XC005-1: mobile read-only preview default
	ShowDetails     bool   // SCI-005.5 P3 collapsible details drawer
	OnOpenExpanded  func() // Optional host full-screen editor callback
	Rev             *ui.Signal[uint64]
	OnChange        func()
	OnAttachECL     func(stripID string)
	Arbiter         *GestureArbiter

	interactCtrl *interact.SessionController
	cutListRev   *ui.Signal[uint64]
	cutSigs      map[string]*ui.Signal[float64]
}

func (st *WBMembraneState) effectiveSampleLaneCount() int {
	if st == nil || st.SampleLaneCount <= 0 {
		return 4
	}
	if st.SampleLaneCount > 24 {
		return 24
	}
	return st.SampleLaneCount
}

// DeleteCutLine removes the cut line at idx, recomputes strips, and emits OnChange (guarded by ReadOnly).
func (st *WBMembraneState) DeleteCutLine(idx int) bool {
	if st == nil || st.ReadOnly || idx < 0 || idx >= len(st.Model.CutLines) {
		return false
	}
	st.Model.CutLines = append(st.Model.CutLines[:idx], st.Model.CutLines[idx+1:]...)
	asterdoc.AssignTargetsToStrips(&st.Model)
	st.cutSigs = map[string]*ui.Signal[float64]{}
	bumpRev(st.cutListRev)
	st.touch(true)
	return true
}

// CancelDrag cleanly aborts any active cut-line drag (for PointerCancel / Esc / WindowBlur).
func (st *WBMembraneState) CancelDrag() {
	if st == nil {
		return
	}
	if st.interactCtrl != nil {
		st.interactCtrl.CancelActive()
	}
	if st.Arbiter != nil && st.Arbiter.ActiveBlockID() == st.ID {
		st.Arbiter.CancelAll("pointer_cancel")
	}
	for idx, cut := range st.Model.CutLines {
		sig := st.ensureCutSig(idx, cut)
		sig.Set(cut.CutKDa)
	}
	bumpRev(st.ensureRev())
}

func (st *WBMembraneState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.cutListRev == nil {
		st.cutListRev = ui.NewSignal(uint64(1))
	}
	ensureInteractCtrl(&st.interactCtrl)
	if st.cutSigs == nil {
		st.cutSigs = map[string]*ui.Signal[float64]{}
	}
	return st.Rev
}

func (st *WBMembraneState) ensureCutSig(idx int, cut asterdoc.WBCutLine) *ui.Signal[float64] {
	st.ensureRev()
	key := strings.TrimSpace(cut.ID)
	if key == "" {
		key = fmt.Sprintf("cut-idx-%d", idx)
	}
	sig, ok := st.cutSigs[key]
	if !ok || sig == nil {
		sig = ui.NewSignal(cut.CutKDa)
		st.cutSigs[key] = sig
	}
	return sig
}

func (st *WBMembraneState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

func (st *WBMembraneState) ToggleExpanded() {
	if st == nil {
		return
	}
	if !st.ExpandedEdit && st.OnOpenExpanded != nil {
		st.OnOpenExpanded()
		return
	}
	if st.ExpandedEdit {
		st.CancelDrag()
	}
	st.ExpandedEdit = !st.ExpandedEdit
	bumpRev(st.cutListRev)
	bumpRev(st.ensureRev())
}

// RenderWBMembraneBlock renders SC-30 wrapped in a surface card.
func RenderWBMembraneBlock(tok tokens.Tokens, st *WBMembraneState, mobile bool) ui.Element {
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
		RenderWBMembraneContent(tok, st, mobile)
	})
}

// RenderWBMembraneContent renders the SC-30 log-kDa membrane schematic, cut collision alerts, and strip slots.
func RenderWBMembraneContent(tok tokens.Tokens, st *WBMembraneState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()

	wave1Show(rev, func() {
		effectiveReadOnly := st.ReadOnly || ShouldDefaultMobileReadOnly(mobile, st.ExpandedEdit)
		issues := asterdoc.ValidateWBMembrane(st.Model)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
				title := st.Model.Title
				if title == "" {
					title = "Western Blot 裁膜与条带校准"
				}
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				metaParts := []string{
					"对数 kDa 标尺",
					fmt.Sprintf("%d 刀裁切 → %d 条带", len(st.Model.CutLines), len(st.Model.Strips)),
				}
				if gelLbl := strings.TrimSpace(st.GelLabel); gelLbl != "" {
					metaParts = append(metaParts, "来源凝胶 "+gelLbl)
				}
				if st.Model.CalibratedMaxKDa > st.Model.CalibratedMinKDa {
					srcTxt := "规划校准"
					if st.Model.CalibrationSource == "measured_marker_image" {
						srcTxt = "实测 Marker"
					}
					metaParts = append(metaParts, fmt.Sprintf("%s %.0f–%.0f kDa", srcTxt, st.Model.CalibratedMinKDa, st.Model.CalibratedMaxKDa))
				}
				ui.Text(strings.Join(metaParts, " · ")).ContentTransition(motion.NumericRoll()).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
			wave1DetailsToggle(tok, "wb-details:"+st.ID, st.ShowDetails, "条带明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured summary strip
		calRange := "未校准"
		if st.Model.CalibratedMaxKDa > st.Model.CalibratedMinKDa {
			calRange = fmt.Sprintf("%.0f–%.0f kDa", st.Model.CalibratedMinKDa, st.Model.CalibratedMaxKDa)
		}
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "裁切方案", fmt.Sprintf("%d 刀 → %d 条带", len(st.Model.CutLines), len(st.Model.Strips)), true) },
			func() { wave1KPIItem(tok, "样本泳道", fmt.Sprintf("%d 道", st.effectiveSampleLaneCount()), true) },
			func() { wave1KPIItem(tok, "校准量程", calRange, false) },
			func() { wave1KPIItem(tok, "目的蛋白", fmt.Sprintf("%d 个", len(st.Model.Targets)), false) },
		)
		if st.ShowDetails {
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, fmt.Sprintf("安全边距阈值 %.0f kDa · 校准带 %d 条 · 目标蛋白 %d 个", WBCutMinMarginKDa, len(st.Model.MarkerBands), len(st.Model.Targets)))
			})
		}

		if mobile {
			wave1MobilePreviewGateBar(tok, "wb-mobile-edit:"+st.ID, st.ExpandedEdit, st.ToggleExpanded)
		}

		if !effectiveReadOnly {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1PillKey(tok, "wb-add-cut50:"+st.ID, "+ 新增 50 kDa 裁膜线", false, func() {
					st.Model.CutLines = append(st.Model.CutLines, asterdoc.WBCutLine{
						ID:     fmt.Sprintf("cut-%d", len(st.Model.CutLines)+1),
						CutKDa: 50,
						Label:  "50 kDa 裁膜线",
					})
					asterdoc.AssignTargetsToStrips(&st.Model)
					bumpRev(st.cutListRev)
					st.touch(true)
				})
				wave1PillKey(tok, "wb-reset-cuts:"+st.ID, "重置默认裁切", false, func() {
					def := asterdoc.DefaultWBMembraneModel()
					st.Model.CutLines = def.CutLines
					asterdoc.AssignTargetsToStrips(&st.Model)
					st.cutSigs = map[string]*ui.Signal[float64]{}
					bumpRev(st.cutListRev)
					st.touch(true)
				})
			})
		}

		for _, iss := range issues {
			bg, fg := tok.Warning.Alpha(0.08), tok.WarningText
			gState := geo.StatusBlocked
			prefix := "提醒："
			if iss.Severity == "error" || iss.Blocking {
				bg, fg = tok.RecessedWell, tok.Text
				gState = geo.StatusDanger
				prefix = "阻断警告："
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(bg),
				s.BorderWidth(0),
			).Children(func() {
				geo.StatusGlyph(tok, gState, geo.WithStatusSize(12), geo.WithStatusLabel(prefix))
				ui.Text(prefix + iss.Message).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
			})
		}

	})

	renderMembranePanel := func() {
		memH := float32(280)
		if mobile {
			memH = 248
		}
		panelAttrs := []s.Attr{
			s.Radius(float32(tok.PanelRadius)),
			s.Background(tok.RecessedWell),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		}
		if mobile {
			panelAttrs = append(panelAttrs, s.Width(s.Fill))
		} else {
			panelAttrs = append(panelAttrs, s.Grow(3), s.MinWidth(380), s.MaxWidth(520))
		}
		ui.Column().Style(panelAttrs...).Children(func() {
			wave1Show(rev, func() {
				var marks []asterdoc.GelLadderBand
				for _, b := range st.Model.MarkerBands {
					marks = append(marks, asterdoc.GelLadderBand{Size: b.KDa, Unit: "kDa", Rf: b.Rf})
				}
				ui.Box().Style(s.Width(s.Fill), s.Height(memH)).Draw(func(p *ui.Painter, r ui.Rect) {
				leftW := float32(52)
				annotW := float32(146)
				if mobile || r.W < 380 {
					annotW = (r.W - leftW - 14) * 0.42
				}
				memX := r.X + leftW
				memW := r.W - leftW - annotW - 14
				memY := r.Y + 22
				memHInner := r.H - 34
				if memW < 92 || memHInner < 64 {
					return
				}

				memRad := float32(tok.ControlRadius)
				memRect := ui.Rect{X: memX, Y: memY, W: memW, H: memHInner}
				p.FillGradient(memRect, ui.LinearGradient{
					From:  tok.Elevated.Alpha(0.55),
					To:    tok.Surface,
					Angle: 180,
					Oklab: true,
				}, memRad)

				// Subtle strip-zone translucent tint between cut lines
				var cutYs []float32
				for _, cut := range st.Model.CutLines {
					if rf, ok := asterdoc.LogRfFromSize(marks, cut.CutKDa); ok {
						cutYs = append(cutYs, memY+float32(rf)*memHInner)
					}
				}
				sort.Slice(cutYs, func(i, j int) bool { return cutYs[i] < cutYs[j] })
				zoneBounds := append([]float32{memY}, cutYs...)
				zoneBounds = append(zoneBounds, memY+memHInner)
				for zi := 0; zi < len(zoneBounds)-1; zi++ {
					if zi%2 == 0 {
						zy0, zy1 := zoneBounds[zi], zoneBounds[zi+1]
						if zy1-zy0 > 2 {
							p.Fill(ui.Rect{X: memX + 1, Y: zy0, W: memW - 2, H: zy1 - zy0}, tok.InfoText.Alpha(0.035), 2)
						}
					}
				}

				p.Border(memRect, tok.Border, 1, memRad)
				if tok.SpecularRimTop.IsSet() {
					p.Line(memX+memRad, memY+0.5, memX+memW-memRad, memY+0.5, 1, tok.SpecularRimTop)
				}

				// Unit header above left kDa axis
				unitTs := p.ShapeText("kDa", s.FontSize(float32(tok.TextMeta)), 0)
				p.Text(unitTs, memX-6-float32(unitTs.Width), r.Y+5, tok.TextMuted)

				// Columns inside PVDF sheet: M + dynamic sample lanes from linked gel
				sampleLaneCount := st.effectiveSampleLaneCount()
				markerW := float32(30)
				if memW < 150 {
					markerW = 24
				}
				markerX := memX + 6
				sampleX0 := markerX + markerW + 6
				sampleAreaW := memW - (sampleX0 - memX) - 6
				sampleLaneW := sampleAreaW / float32(sampleLaneCount)

				// Subtle translucent vertical lane columns & top labels
				mHdr := p.ShapeText("M", s.FontSize(float32(tok.TextMeta)), 0)
				p.Text(mHdr, markerX+(markerW-float32(mHdr.Width))*0.5, r.Y+5, tok.TextMuted)
				p.Fill(ui.Rect{X: markerX + 1, Y: memY + 3, W: markerW - 2, H: memHInner - 6}, tok.RecessedWell.Alpha(0.32), 2)
				for li := 0; li < sampleLaneCount; li++ {
					lx := sampleX0 + float32(li)*sampleLaneW
					p.Fill(ui.Rect{X: lx + 1.5, Y: memY + 3, W: maxF32(6, sampleLaneW-3), H: memHInner - 6}, tok.RecessedWell.Alpha(0.24), 2)
					lHdr := p.ShapeText(fmt.Sprintf("%d", li+1), s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(lHdr, lx+(sampleLaneW-float32(lHdr.Width))*0.5, r.Y+5, tok.TextMuted)
				}

				// 1. Horizontal log-kDa hairline gridlines, right-aligned tnum kDa ticks, and pre-stained ladder capsules
				lineH := float32(tok.TextMeta) + 2
				lastMarkerY := float32(-1e6)
				sortedBands := append([]asterdoc.WBLadderBand(nil), st.Model.MarkerBands...)
				sort.Slice(sortedBands, func(i, j int) bool { return sortedBands[i].Rf < sortedBands[j].Rf })
				for _, b := range sortedBands {
					by := memY + float32(b.Rf)*memHInner
					p.Line(memX+3, by, memX+memW-3, by, 1, tok.HairlineDivider)

					capCol := tok.TextMuted
					if b.Color == "red" || math.Abs(b.KDa-70) < 1 {
						capCol = tok.Danger
					} else if b.Color == "green" || math.Abs(b.KDa-25) < 1 {
						capCol = tok.Success
					}
					capH := float32(5.5)
					p.Fill(ui.Rect{X: markerX + 4, Y: by - capH*0.5, W: maxF32(8, markerW-8), H: capH}, capCol, capH*0.5)

					if by-lastMarkerY >= lineH {
						ts := p.ShapeText(fmt.Sprintf("%.0f", b.KDa), s.FontSize(float32(tok.TextMeta)), 0)
						ty := by - float32(ts.Height)*0.5
						if ty < memY-2 {
							ty = memY - 2
						}
						if ty+float32(ts.Height) > r.Y+r.H-2 {
							ty = r.Y + r.H - 2 - float32(ts.Height)
						}
						p.Text(ts, memX-6-float32(ts.Width), ty, tok.TextMuted)
						lastMarkerY = by
					}
				}

				type memAnnot struct {
					rawY   float32
					label  string
					col    s.Color
					pillBg s.Color
					isCut  bool
					placed float32
				}
				var annots []memAnnot

				// 2. Organic 3-layer feathered chemiluminescent blot capsules per lane + protein callouts
				for _, tgt := range st.Model.Targets {
					if rf, ok := asterdoc.LogRfFromSize(marks, tgt.ExpectedKDa); ok {
						by := memY + float32(rf)*memHInner
						for li := 0; li < sampleLaneCount; li++ {
							lx := sampleX0 + float32(li)*sampleLaneW
							bw := maxF32(8, sampleLaneW-8)
							bx := lx + (sampleLaneW-bw)*0.5
							p.Fill(ui.Rect{X: bx - 3, Y: by - 5.5, W: bw + 6, H: 11}, tok.Text.Alpha(0.10), 5.5)
							p.Fill(ui.Rect{X: bx - 1, Y: by - 3.5, W: bw + 2, H: 7}, tok.Text.Alpha(0.30), 3.5)
							p.Fill(ui.Rect{X: bx, Y: by - 1.75, W: bw, H: 3.5}, tok.Text.Alpha(0.82), 1.75)
						}
						lbl := fmt.Sprintf("%s · %.0f kDa", tgt.Protein, tgt.ExpectedKDa)
						annots = append(annots, memAnnot{
							rawY:  by,
							label: lbl,
							col:   tok.Text,
						})
					}
				}

				// 3. Cool-cobalt dashed cut lines across membrane
				for _, cut := range st.Model.CutLines {
					if rf, ok := asterdoc.LogRfFromSize(marks, cut.CutKDa); ok {
						cy := memY + float32(rf)*memHInner
						col := tok.InfoText
						pillBg := tok.InfoBg
						for _, tgt := range st.Model.Targets {
							if math.Abs(cut.CutKDa-tgt.ExpectedKDa) < 5.0 {
								col = tok.Danger
								pillBg = tok.Danger.Alpha(0.12)
								break
							}
						}
						cutPath := (&ui.Path{}).MoveTo(memX-3, cy).LineTo(memX+memW+3, cy).Dash(0, 5, 4).Cap(ui.RoundCap)
						p.StrokePath(cutPath, 1.5, col)
						annots = append(annots, memAnnot{
							rawY:   cy,
							label:  fmt.Sprintf("✂ %.0f kDa", cut.CutKDa),
							col:    col,
							pillBg: pillBg,
							isCut:  true,
						})
					}
				}

				// 4. Deterministic vertical relaxation for right-side callouts
				labelX := memX + memW + 10
				if len(annots) > 0 {
					sort.SliceStable(annots, func(i, j int) bool {
						return annots[i].rawY < annots[j].rawY
					})
					minStep := float32(tok.TextMeta) + 8
					minTop := memY
					maxBot := memY + memHInner - lineH
					for i := range annots {
						y := annots[i].rawY - lineH*0.5
						if y < minTop {
							y = minTop
						}
						if i > 0 && y < annots[i-1].placed+minStep {
							y = annots[i-1].placed + minStep
						}
						annots[i].placed = y
					}
					if last := len(annots) - 1; annots[last].placed > maxBot {
						annots[last].placed = maxBot
						for i := last - 1; i >= 0; i-- {
							if annots[i].placed > annots[i+1].placed-minStep {
								annots[i].placed = annots[i+1].placed - minStep
							}
						}
					}
					for _, a := range annots {
						ts := p.ShapeText(a.label, s.FontSize(float32(tok.TextMeta)), 0)
						cyLabel := a.placed + float32(ts.Height)*0.5
						tickCol := tok.BorderStrong
						if a.isCut {
							tickCol = a.col.Alpha(0.60)
						}
						p.Line(memX+memW+2, a.rawY, labelX-3, cyLabel, 1, tickCol)
						if a.isCut {
							padX := float32(5)
							padY := float32(2)
							pillRect := ui.Rect{
								X: labelX,
								Y: a.placed - padY,
								W: float32(ts.Width) + padX*2,
								H: float32(ts.Height) + padY*2,
							}
							p.Fill(pillRect, a.pillBg, float32(tok.ControlRadius))
							p.Text(ts, labelX+padX, a.placed, a.col)
						} else {
							p.Text(ts, labelX, a.placed, a.col)
						}
					}
				}
				})
			})

			// Integrated cut-line calibration rail mounted directly inside the membrane panel.
			// Keyed by st.cutListRev (sibling to wave1Show(rev)) so dragging never unmounts AxisHandle.
			wave1Show(st.cutListRev, func() {
				if st.ReadOnly || ShouldDefaultMobileReadOnly(mobile, st.ExpandedEdit) {
					return
				}
				if len(st.Model.CutLines) == 0 {
					return
				}
					minCal := st.Model.CalibratedMinKDa
					maxCal := st.Model.CalibratedMaxKDa
					if minCal <= 0 || maxCal <= minCal {
						minCal, maxCal = 10, 250
					}
					refs := WBCutReferences(st.Model.Targets, tok)
					axisW := float32(192)
					if len(st.Model.CutLines) > 1 || mobile {
						axisW = 156
					}
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					ui.Row().Style(
						s.Width(s.Fill),
						s.Wrap(true),
						s.Align(s.Center),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Gap(float32(tok.Spacing8)),
					).Children(func() {
						ui.Text("裁切微调").Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
							s.SingleLine(true),
							s.NoShrink(true),
						)
						for idx := range st.Model.CutLines {
							i := idx
							cut := st.Model.CutLines[i]
							sig := st.ensureCutSig(i, cut)
							c := WBCutConstraint(i, cut.CutKDa, st.Model.Targets, minCal, maxCal, st.ReadOnly)
							applyCut := func(kda float64, commit bool) {
								if i < 0 || i >= len(st.Model.CutLines) {
									return
								}
								st.Model.CutLines[i].CutKDa = kda
								st.Model.CutLines[i].Label = fmt.Sprintf("%.0f kDa 裁膜线", kda)
								asterdoc.AssignTargetsToStrips(&st.Model)
								if commit {
									st.touch(true)
								} else {
									bumpRev(rev)
								}
							}
							interact.AxisHandle(
								tok,
								sig,
								interact.WithAxisLabel(fmt.Sprintf("裁膜线 %d", i+1)),
								interact.WithAxisOrientation(interact.AxisHorizontal),
								interact.WithAxisSize(axisW, 40),
								interact.WithAxisConstraint(c),
								interact.WithAxisReferences(refs...),
								interact.WithAxisController(ensureInteractCtrl(&st.interactCtrl)),
								interact.WithAxisValueLabel(true),
								interact.WithAxisHooks(interact.DragHooks[float64]{
									OnPreview: func(cur float64) {
										applyCut(cur, false)
									},
									OnCommit: func(_, final float64) {
										applyCut(final, true)
									},
									OnCancel: func(start float64) {
										sig.Set(start)
										applyCut(start, false)
										if st.Arbiter != nil && st.Arbiter.ActiveBlockID() == st.ID {
											st.Arbiter.Release(st.ID)
										}
									},
								}),
							)
							wave1PillKey(tok, fmt.Sprintf("wb-del-cut:%s:%d", st.ID, i), fmt.Sprintf("删刀%d", i+1), false, func() {
								st.DeleteCutLine(i)
							})
						}
					})
				})
		})
	}

	renderStripInspector := func() {
		wave1Show(rev, func() {
			effectiveReadOnly := st.ReadOnly || ShouldDefaultMobileReadOnly(mobile, st.ExpandedEdit)
			inspAttrs := []s.Attr{
				s.Radius(float32(tok.PanelRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.MinWidth(0),
				s.Overflow(s.Clip),
			}
			if mobile {
				inspAttrs = append(inspAttrs, s.Width(s.Fill))
			} else {
				inspAttrs = append(inspAttrs, s.Grow(2), s.MinWidth(260))
			}
			ui.Column().Style(inspAttrs...).Children(func() {
				for idx, strip := range st.Model.Strips {
					i := idx
					sSpec := strip
					bg := s.Transparent
					if sSpec.StripID == st.SelectedStrip {
						bg = tok.SelectedRow
					}
					ui.Column().Style(
						s.Width(s.Fill),
						s.Gap(float32(tok.Spacing4)),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Background(bg),
						wave1InteractiveMicro(tok.SelectedRow),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(sSpec.Label).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
							if sSpec.Extrapolated {
								wave1StatusBadge(tok, "外推/未校准区间", "neutral")
							}
							if sSpec.PrimaryAntibody != "" {
								wave1StatusBadge(tok, sSpec.PrimaryAntibody+" ("+localizedHostSpecies(sSpec.HostSpecies)+")", "info")
							}
						})
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							if sSpec.ECLSlot.Status == "captured" && sSpec.ECLSlot.SHA256 != "" {
								shaShort := sSpec.ECLSlot.SHA256
								if len(shaShort) > 8 {
									shaShort = shaShort[:8]
								}
								ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
									geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(11), geo.WithStatusLabel("ECL 已采图"))
									ui.Text(fmt.Sprintf("ECL · %.2f MiB · %s · %d ROI", float64(sSpec.ECLSlot.SizeBytes)/(1024*1024), shaShort, len(sSpec.ECLSlot.ROIs))).Style(
										s.FontSize(float32(tok.TextMeta)),
										s.FontFeatures("tnum"),
										s.TextColor(tok.SuccessText),
									)
								})
							} else {
								ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
									geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(11), geo.WithStatusLabel("ECL 待采图"))
									ui.Text("ECL 待采图").Style(
										s.FontSize(float32(tok.TextMeta)),
										s.TextColor(tok.TextMuted),
									)
								})
							}
							ui.Spacer()
							if !effectiveReadOnly {
								lbl := "启用洗脱重探"
								if sSpec.StripReprobe {
									lbl = "已启用重探 ✓"
								}
								wave1PillKey(tok, fmt.Sprintf("wb-reprobe:%s:%s", st.ID, sSpec.StripID), lbl, sSpec.StripReprobe, func() {
									st.Model.Strips[i].StripReprobe = !st.Model.Strips[i].StripReprobe
									st.touch(true)
								})
							}
							if !effectiveReadOnly && st.OnAttachECL != nil {
								sid := sSpec.StripID
								wave1PillKey(tok, fmt.Sprintf("wb-ecl:%s:%s", st.ID, sid), "挂载条带 ECL 图", false, func() {
									st.SelectedStrip = sid
									st.OnAttachECL(sid)
								})
							}
						})
					})
					if i < len(st.Model.Strips)-1 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					}
				}
			})
		})
	}

	if mobile {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
			renderMembranePanel()
			renderStripInspector()
		})
	} else {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing16))).Children(func() {
			renderMembranePanel()
			renderStripInspector()
		})
	}
}

func absDiffString(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
