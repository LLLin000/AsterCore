package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func wave6Card(tok tokens.Tokens, body func()) ui.Element {
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing12)),
	).Children(body)
}

func wave6ListBox(tok tokens.Tokens, body func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing8)),
		s.Gap(float32(tok.Spacing4)),
	).Children(body)
}

// --- SC-02 Cryo Box ---
type CryoBoxState struct {
	ID             string
	Model          asterdoc.CryoBoxModel
	ReadOnly       bool
	ExpandedEdit   bool   // XC-2026-005 D-XC005-1: mobile read-only preview default
	ShowDetails    bool   // SCI-005.5 P3 collapsible details drawer
	OnOpenExpanded func() // Optional host full-screen editor callback
	Rev            *ui.Signal[uint64]
	OnChange       func()
}

func (st *CryoBoxState) ToggleExpanded() {
	if st == nil {
		return
	}
	if !st.ExpandedEdit && st.OnOpenExpanded != nil {
		st.OnOpenExpanded()
		return
	}
	st.ExpandedEdit = !st.ExpandedEdit
	bumpRev(st.Rev)
}

func RenderCryoBoxBlock(tok tokens.Tokens, st *CryoBoxState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() { RenderCryoBoxContent(tok, st, mobile) })
}

func RenderCryoBoxContent(tok tokens.Tokens, st *CryoBoxState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		rows, cols := st.Model.Rows, st.Model.Cols
		if rows <= 0 {
			rows = 9
		}
		if cols <= 0 {
			cols = 9
		}
		totalSlots := rows * cols
		occupied := len(st.Model.Slots)
		emptyCount := totalSlots - occupied
		if emptyCount < 0 {
			emptyCount = 0
		}
		occFrac := float32(occupied) / float32(totalSlots)
		mobileReadOnly := ShouldDefaultMobileReadOnly(mobile, st.ExpandedEdit)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			geo.ProgressRing(
				tok,
				occFrac,
				geo.WithProgressStyle(geo.StyleRing),
				geo.WithProgressSize(float32(tok.IconSm)),
				geo.WithCountdownWarn(occupied >= totalSlots && totalSlots > 0),
				geo.WithProgressLabel(fmt.Sprintf("冻存盒占用 %d/%d", occupied, totalSlots)),
			)
			ui.Text(firstNonEmptyViz(st.Model.Title, "冻存盒与样本架 (9×9)")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("%s · %dx%d (%d 冻存管)", st.Model.BoxID, rows, cols, occupied), "accent")
			ui.Spacer()
			wave1DetailsToggle(tok, "cryo-details:"+st.ID, st.ShowDetails, "溯源明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(st.Rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured KPI strip
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "已占槽位", fmt.Sprintf("%d", occupied), true) },
			func() { wave1KPIItem(tok, "空槽位", fmt.Sprintf("%d", emptyCount), true) },
			func() { wave1KPIItem(tok, "规格", fmt.Sprintf("%dx%d", rows, cols), false) },
		)

		if mobile {
			wave1MobilePreviewGateBar(tok, "cryo-mobile-edit:"+st.ID, st.ExpandedEdit, st.ToggleExpanded)
		}

		// Spatial 9x9 read-only thermal dot grid preview (XC-2026-005 D-XC005-1 safe: zero pointer capture)
		wellGroup := make(map[string]string, len(st.Model.Slots))
		for _, sl := range st.Model.Slots {
			if sl.Slot != "" {
				wellGroup[strings.ToUpper(strings.TrimSpace(sl.Slot))] = firstNonEmptyViz(sl.CellLine, "occupied")
			}
		}
		RenderCompactPlateCanvas(tok, CompactPlateSpec{
			Rows:          rows,
			Cols:          cols,
			WellGroup:     wellGroup,
			CompactHeight: float32(tok.Spacing48)*2 + float32(tok.Spacing32),
		})

		if mobileReadOnly {
			return
		}

		if st.ShowDetails {
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, fmt.Sprintf("盒号 %s · 共 %d/%d 管（母样 ParentSampleID 与冻存日期随表保存）", firstNonEmptyViz(st.Model.BoxID, "—"), occupied, totalSlots))
			})
		}

		if len(st.Model.Slots) == 0 {
			ui.Text("空冻存盒 — 待绑定母样编号放入冻存管").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		} else {
			wave1BenchTable(tok, func() {
				wave1BenchTableHeader(tok, []wave1BenchCol{
					{Label: "槽位 / 样本", Grow: 2, Tier: "p1"},
					{Label: "谱系 / 代次", Grow: 2, Tier: "p2"},
				})
				for _, sl := range st.Model.Slots {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					wave1BenchTableRow(tok, false, s.Transparent, func() {
						ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							geo.StatusGlyph(tok, geo.StatusActive, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusLabel("已占槽位"))
							wave1StatusBadge(tok, sl.Slot, "accent")
							wave1P1Text(tok, sl.SampleID)
						})
						ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							if sl.ParentSampleID != "" {
								wave1P2Text(tok, "母样 "+sl.ParentSampleID)
							}
							if meta := strings.TrimSpace(sl.CellLine + " " + sl.Passage); meta != "" {
								wave1P2Text(tok, meta)
							}
							if st.ShowDetails && strings.TrimSpace(sl.StoredDate) != "" {
								wave1P2Text(tok, sl.StoredDate)
							}
						})
					})
				}
			})
		}
	})
}

// --- SC-03 Culture Dish / Transwell ---
type CultureDishState struct {
	ID          string
	Model       asterdoc.CultureDishModel
	ReadOnly    bool
	ShowDetails bool // SCI-005.5 P3 collapsible details drawer
	Rev         *ui.Signal[uint64]
	OnChange    func()
}

func RenderCultureDishBlock(tok tokens.Tokens, st *CultureDishState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() { RenderCultureDishContent(tok, st, mobile) })
}

func RenderCultureDishContent(tok tokens.Tokens, st *CultureDishState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		totalArea := st.Model.TotalGrowthAreaCM2()
		pal := tokens.CategoricalPalette(tok.Dark)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			glyphState := geo.StatusPlanned
			if len(st.Model.Slots) > 0 {
				glyphState = geo.StatusActive
			}
			geo.StatusGlyph(tok, glyphState, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusLabel("培养器皿状态"))
			ui.Text(firstNonEmptyViz(st.Model.Title, "培养皿与 Transwell 小室")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("%d 器皿 · 总生长面积 %.2f cm²", len(st.Model.Slots), totalArea), "accent")
			ui.Spacer()
			wave1DetailsToggle(tok, "dish-details:"+st.ID, st.ShowDetails, "面积明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(st.Rev)
			})
		})
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "总生长面积", fmt.Sprintf("%.2f cm²", totalArea), true) },
			func() { wave1KPIItem(tok, "器皿数量", fmt.Sprintf("%d", len(st.Model.Slots)), false) },
		)
		if st.ShowDetails {
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, "面积严格按标准器皿规格累加，供下游细胞接种密度（cells/cm²）直接引用。")
			})
		}
		if len(st.Model.Slots) == 0 {
			ui.Text("空培养器皿 · 可按面积关联细胞接种与 TEER 记录").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		} else {
			if totalArea > 0 {
				segs := make([]geo.RatioSegment, 0, len(st.Model.Slots))
				for idx, sl := range st.Model.Slots {
					if sl.GrowthAreaCM2 <= 0 {
						continue
					}
					col := tok.Accent
					if len(pal) > 0 {
						col = pal[idx%len(pal)]
					}
					segs = append(segs, geo.RatioSegment{
						Fraction: float32(sl.GrowthAreaCM2 / totalArea),
						Color:    col,
						Label:    sl.Slot,
					})
				}
				if len(segs) > 0 {
					geo.RatioBar(tok, segs, geo.WithRatioHeight(float32(tok.Spacing4)*1.5), geo.WithRatioLabel("器皿生长面积占比"))
				}
			}
			wave1BenchTable(tok, func() {
				wave1BenchTableHeader(tok, []wave1BenchCol{
					{Label: "槽位 / 分组", Grow: 2, Tier: "p1"},
					{Label: "面积", Width: 96, End: true, Tier: "p1"},
					{Label: "Transwell / TEER", Grow: 2, End: true, Tier: "p2"},
				})
				for idx, sl := range st.Model.Slots {
					col := tok.Accent
					if len(pal) > 0 {
						col = pal[idx%len(pal)]
					}
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					wave1BenchTableRow(tok, false, s.Transparent, func() {
						ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							geo.StatusGlyph(tok, geo.StatusActive, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusColor(col), geo.WithStatusLabel(sl.Slot))
							wave1StatusBadge(tok, sl.Slot, "accent")
							wave1P1Text(tok, firstNonEmptyViz(sl.Group, "—"))
						})
						ui.Row().Style(s.Width(96), s.Justify(s.End), s.NoShrink(true)).Children(func() {
							wave1P1Text(tok, fmt.Sprintf("%.2f cm²", sl.GrowthAreaCM2))
						})
						ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Justify(s.End)).Children(func() {
							teerTxt := "—"
							if sl.TEEROhmsCM2 > 0 {
								teerTxt = fmt.Sprintf("TEER %.0f Ω·cm²", sl.TEEROhmsCM2)
							} else if sl.InsertID != "" {
								teerTxt = "TEER —"
							}
							if sl.InsertID != "" {
								teerTxt = sl.InsertID + " · " + teerTxt
							}
							wave1P2Text(tok, teerTxt)
						})
					})
				}
			})
		}
	})
}

// --- SC-06 Animal Cage ---
type AnimalCageState struct {
	ID          string
	Model       asterdoc.AnimalCageModel
	ReadOnly    bool
	ShowDetails bool // SCI-005.5 P3 collapsible details drawer
	Rev         *ui.Signal[uint64]
	OnChange    func()
}

func RenderAnimalCageBlock(tok tokens.Tokens, st *AnimalCageState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() { RenderAnimalCageContent(tok, st, mobile) })
}

func RenderAnimalCageContent(tok tokens.Tokens, st *AnimalCageState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		nAnim, issues := asterdoc.EvaluateAnimalCage(st.Model)
		maxPer := st.Model.MaxPerCage
		if maxPer <= 0 {
			maxPer = 5
		}
		cageCounts := map[string]int{}
		peakCount := 0
		for _, a := range st.Model.Animals {
			cid := firstNonEmptyViz(a.CageID, "Cage-1")
			cageCounts[cid]++
			if cageCounts[cid] > peakCount {
				peakCount = cageCounts[cid]
			}
		}
		occFrac := float32(peakCount) / float32(maxPer)
		meterCol := tok.TextMuted.Alpha(0.75)
		statusState := geo.StatusPlanned
		switch {
		case len(issues) > 0 || peakCount > maxPer:
			meterCol = tok.Danger
			statusState = geo.StatusDanger
		case occFrac >= 0.8:
			meterCol = tok.Warning
			statusState = geo.StatusBlocked
		case peakCount > 0:
			meterCol = tok.Accent
			statusState = geo.StatusActive
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			geo.StatusGlyph(tok, statusState, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusLabel("动物笼位伦理状态"))
			ui.Text(firstNonEmptyViz(st.Model.Title, "动物笼位与个体采样分配")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("独立动物 n=%d · 笼容上限 %d/笼", nAnim, st.Model.MaxPerCage), "accent")
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				geo.DensityMeter(
					tok,
					occFrac,
					geo.WithDensityWidth(float32(tok.Spacing48)),
					geo.WithDensityHeight(float32(tok.Spacing4)*1.5),
					geo.WithDensityColor(meterCol),
					geo.WithDensityLabel(fmt.Sprintf("峰值笼密度 %d/%d", peakCount, maxPer)),
				)
				ui.Text(fmt.Sprintf("%d/%d", peakCount, maxPer)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			})
			ui.Spacer()
			wave1DetailsToggle(tok, "cage-details:"+st.ID, st.ShowDetails, "伦理明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(st.Rev)
			})
		})
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "独立动物", fmt.Sprintf("n=%d", nAnim), true) },
			func() { wave1KPIItem(tok, "峰值密度", fmt.Sprintf("%d/%d", peakCount, maxPer), true) },
			func() { wave1KPIItem(tok, "笼数", fmt.Sprintf("%d 笼", len(cageCounts)), false) },
		)
		if st.ShowDetails {
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, fmt.Sprintf("伦理上限 %d/笼 · 按独立动物编号去重防伪重复", maxPer))
			})
		}
		for _, iss := range issues {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				wave1StatusBadge(tok, iss, "danger")
			})
		}
		if len(st.Model.Animals) == 0 {
			ui.Text("空笼位映射 — 支持导入随机编号与独立动物编号").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		} else {
			wave1BenchTable(tok, func() {
				wave1BenchTableHeader(tok, []wave1BenchCol{
					{Label: "笼位 / 个体", Grow: 2, Tier: "p1"},
					{Label: "分组 / 性别 / 体重", Grow: 2, End: true, Tier: "p2"},
				})
				for _, a := range st.Model.Animals {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					wave1BenchTableRow(tok, false, s.Transparent, func() {
						ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							wave1StatusBadge(tok, a.CageID+"/"+a.Slot, "accent")
							wave1P1Text(tok, a.AnimalID)
						})
						ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Wrap(true), s.Justify(s.End), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							wave1P2Text(tok, firstNonEmptyViz(a.Group, "—"))
							if sx := strings.ToUpper(strings.TrimSpace(a.Sex)); sx == "M" || sx == "F" {
								sxLbl := "雄"
								if sx == "F" {
									sxLbl = "雌"
								}
								wave1P2Text(tok, sxLbl)
							}
							if a.WeightG > 0 {
								wave1P2Text(tok, fmt.Sprintf("%.1f g", a.WeightG))
							}
						})
					})
				}
			})
		}
	})
}

// --- SC-10 Stratified Permuted-Block Randomization & Blinding ---
type RandomizationState struct {
	ID             string
	Model          asterdoc.RandomizationModel
	ReadOnly       bool
	ShowDetails    bool // SCI-005.5 P3 collapsible details drawer
	Rev            *ui.Signal[uint64]
	UnblindActor   *ui.Signal[string]
	UnblindReason  *ui.Signal[string]
	UnblindErr     *ui.Signal[string]
	OnChange       func()
	OnUnblind      func()
	OnUnblindAudit func(actor, reason string)
}

func RenderRandomizationBlock(tok tokens.Tokens, st *RandomizationState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() { RenderRandomizationContent(tok, st, mobile) })
}

func RenderRandomizationContent(tok tokens.Tokens, st *RandomizationState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.UnblindActor == nil {
		st.UnblindActor = ui.NewSignal("")
	}
	if st.UnblindReason == nil {
		st.UnblindReason = ui.NewSignal("")
	}
	if st.UnblindErr == nil {
		st.UnblindErr = ui.NewSignal("")
	}
	wave1Show(st.Rev, func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			if st.Model.Blinded {
				geo.StatusGlyph(tok, geo.StatusLocked, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("盲码锁定"))
			}
			ui.Text(firstNonEmptyViz(st.Model.Title, "分层区组随机与盲码分配")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("区组大小 %d · %d 例独立单位", st.Model.BlockSize, len(st.Model.Assignments)), "accent")
			if st.Model.Blinded {
				wave1StatusBadge(tok, "盲码脱敏投影中", "warning")
			} else {
				wave1StatusBadge(tok, "已审计解盲 ✓", "success")
			}
			ui.Spacer()
			wave1DetailsToggle(tok, "rnd-details:"+st.ID, st.ShowDetails, "盲态审计", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(st.Rev)
			})
		})
		blindTxt := "已设盲"
		if !st.Model.Blinded {
			blindTxt = "已解盲"
		}
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "独立单位", fmt.Sprintf("%d 例", len(st.Model.Assignments)), true) },
			func() { wave1KPIItem(tok, "区组大小", fmt.Sprintf("%d", st.Model.BlockSize), false) },
			func() { wave1KPIItem(tok, "盲态", blindTxt, false) },
		)
	})

	ui.Show(func() bool {
		_ = st.Rev.Get()
		return st.Model.Blinded && !st.ReadOnly && (st.OnUnblind != nil || st.OnUnblindAudit != nil)
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1CompactInputWith("rnd-unblind-actor:"+st.ID, st.UnblindActor, "操作人", float32(tok.Spacing48)*2, tok, wave1InputOpts{
					OnCommit: func(string) { trimDraftOnCommit(st.UnblindActor) },
				})
				wave1CompactInputWith("rnd-unblind-reason:"+st.ID, st.UnblindReason, "解盲原因（必填）", float32(tok.Spacing48)*3, tok, wave1InputOpts{
					OnChange: func(v string) {
						if strings.TrimSpace(v) != "" && st.UnblindErr.Peek() != "" {
							st.UnblindErr.Set("")
						}
					},
					OnCommit: func(string) { trimDraftOnCommit(st.UnblindReason) },
				})
				wave1PillKey(tok, "rnd-unblind:"+st.ID, "解盲", false, func() {
					reason := strings.TrimSpace(st.UnblindReason.Peek())
					if reason == "" {
						st.UnblindErr.Set("解盲必须填写审计原因")
						return
					}
					actor := strings.TrimSpace(st.UnblindActor.Peek())
					if actor == "" {
						actor = defaultAuditActor()
					}
					st.UnblindErr.Set("")
					if st.OnUnblindAudit != nil {
						st.OnUnblindAudit(actor, reason)
						bumpRev(st.Rev)
						if st.OnChange != nil {
							st.OnChange()
						}
						return
					}
					if err := asterdoc.UnblindRandomization(&st.Model, actor, reason, time.Now().In(time.Local).Format(time.RFC3339)); err != nil {
						st.UnblindErr.Set(err.Error())
						return
					}
					if st.OnUnblind != nil {
						st.OnUnblind()
					}
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				})
			})
			ui.Dynamic(func() {
				if errMsg := st.UnblindErr.Get(); errMsg != "" {
					wave1StatusBadge(tok, errMsg, "danger")
				}
			})
		})
	})

	wave1Show(st.Rev, func() {
		if len(st.Model.UnblindAudit) > 0 {
			latest := st.Model.UnblindAudit[len(st.Model.UnblindAudit)-1]
			actor := latest.Operator
			if actor == "" {
				actor = "—"
			}
			auditTxt := fmt.Sprintf("解盲审计：%s · %s", actor, latest.Reason)
			if strings.TrimSpace(latest.UnblindedAt) != "" {
				auditTxt += " · " + latest.UnblindedAt
			}
			ui.Text(auditTxt).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
		}
		rows := st.Model.RedactedAssignments()
		if len(rows) == 0 {
			ui.Text("尚无随机化独立实验单位 — 添加 UnitID 后生成区组随机表").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		} else {
			wave1BenchTable(tok, func() {
				wave1BenchTableHeader(tok, []wave1BenchCol{
					{Label: "盲码 / 独立单位", Grow: 2, Tier: "p1"},
					{Label: "区组 / 分组状态", Grow: 2, End: true, Tier: "p2"},
				})
				for _, r := range rows {
					armLabel := r.Arm
					if st.Model.Blinded {
						armLabel = "已设盲"
					} else if strings.TrimSpace(armLabel) == "" {
						armLabel = "—"
					}
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					wave1BenchTableRow(tok, false, s.Transparent, func() {
						ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							wave1StatusBadge(tok, r.BlindCode, "accent")
							wave1P1Text(tok, r.UnitID)
						})
						ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Justify(s.End), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							if st.ShowDetails || r.BlockID != "" {
								wave1P2Text(tok, r.BlockID)
							}
							wave1StatusBadge(tok, armLabel, "neutral")
						})
					})
				}
			})
		}
	})
}

// --- SC-15 Centrifuge & SC-16 Molarity ---

type rotorPreset struct {
	Key    string
	Label  string
	Name   string
	Radius float64
	MaxRPM float64
	MaxRCF float64
}

var defaultRotorPresets = []rotorPreset{
	{Key: "f45", Label: "1.5/2 mL EP 管 · 台式高速角转（F45 · r=85 mm）", Name: "F45-24-11 (24孔微量转子)", Radius: 85, MaxRPM: 15000, MaxRCF: 21300},
	{Key: "a462", Label: "15/50 mL 离心管 · 水平吊篮（A-4-62 · r=180 mm）", Name: "A-4-62 (水平吊篮转子)", Radius: 180, MaxRPM: 4000, MaxRCF: 3220},
	{Key: "fa45", Label: "1.5/2 mL 大容量 · 角转（FA-45 · r=95 mm）", Name: "FA-45-30-11 (高速角转子)", Radius: 95, MaxRPM: 14000, MaxRCF: 20800},
	{Key: "a2mtp", Label: "96 孔板 · 水平板转子（A-2-MTP · r=146 mm）", Name: "A-2-MTP (96孔板水平转子)", Radius: 146, MaxRPM: 4000, MaxRCF: 2250},
}

func matchRotorPresetKey(radiusMM, maxRPM float64) string {
	for _, rp := range defaultRotorPresets {
		if math.Abs(radiusMM-rp.Radius) < 0.01 && math.Abs(maxRPM-rp.MaxRPM) < 1 {
			return rp.Key
		}
	}
	return "custom"
}

func w6FmtFloat(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func w6FmtOptFloat(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) || v == 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

type CentrifugeState struct {
	ID            string
	Model         asterdoc.CentrifugeModel
	ReadOnly      bool
	ShowRotorSpec bool
	Rev           *ui.Signal[uint64]
	OnChange      func()
	FocusedKey    string

	rotorSel    *ui.Signal[string]
	rDraft      *ui.Signal[string]
	rpmDraft    *ui.Signal[string]
	rcfDraft    *ui.Signal[string]
	maxRPMDraft *ui.Signal[string]
	maxRCFDraft *ui.Signal[string]
	durDraft    *ui.Signal[string]
	tempDraft   *ui.Signal[string]
	parseErr    string
	parseErrSig *ui.Signal[string]
}

func (st *CentrifugeState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *CentrifugeState) ensureDrafts() {
	if st.rotorSel == nil {
		st.rotorSel = ui.NewSignal(matchRotorPresetKey(st.Model.RadiusMM, st.Model.MaxRotorRPM))
	}
	if st.rDraft == nil {
		st.rDraft = ui.NewSignal(w6FmtFloat(st.Model.RadiusMM))
	}
	if st.rpmDraft == nil {
		st.rpmDraft = ui.NewSignal(w6FmtFloat(math.Round(st.Model.RPM)))
	}
	if st.rcfDraft == nil {
		st.rcfDraft = ui.NewSignal(w6FmtFloat(math.Round(st.Model.RCF)))
	}
	if st.maxRPMDraft == nil {
		st.maxRPMDraft = ui.NewSignal(w6FmtOptFloat(st.Model.MaxRotorRPM))
	}
	if st.maxRCFDraft == nil {
		st.maxRCFDraft = ui.NewSignal(w6FmtOptFloat(st.Model.MaxRotorRCF))
	}
	if st.durDraft == nil {
		st.durDraft = ui.NewSignal(w6FmtFloat(st.Model.DurationMin))
	}
	if st.tempDraft == nil {
		st.tempDraft = ui.NewSignal(w6FmtOptFloat(st.Model.TempC))
	}
	if st.parseErrSig == nil {
		st.parseErrSig = ui.NewSignal(st.parseErr)
	}
}

func (st *CentrifugeState) setParseErr(msg string) {
	st.parseErr = msg
	if st.parseErrSig != nil && st.parseErrSig.Peek() != msg {
		st.parseErrSig.Set(msg)
	}
}

func (st *CentrifugeState) setFocus(key string, focused bool) {
	if focused {
		st.FocusedKey = key
	} else if st.FocusedKey == key {
		st.FocusedKey = ""
	}
}

// SyncFromExternal refreshes centrifuge drafts when no input inside this block is focused.
func (st *CentrifugeState) SyncFromExternal(model asterdoc.CentrifugeModel) {
	if st == nil || st.FocusedKey != "" {
		return
	}
	st.Model = model
	st.setParseErr("")
	st.ensureDrafts()
	if st.rotorSel != nil {
		st.rotorSel.Set(matchRotorPresetKey(model.RadiusMM, model.MaxRotorRPM))
	}
	st.rDraft.Set(w6FmtFloat(model.RadiusMM))
	st.rpmDraft.Set(w6FmtFloat(math.Round(model.RPM)))
	st.rcfDraft.Set(w6FmtFloat(math.Round(model.RCF)))
	st.maxRPMDraft.Set(w6FmtOptFloat(model.MaxRotorRPM))
	st.maxRCFDraft.Set(w6FmtOptFloat(model.MaxRotorRCF))
	st.durDraft.Set(w6FmtFloat(model.DurationMin))
	st.tempDraft.Set(w6FmtFloat(model.TempC))
	bumpRev(st.ensureRev())
}

func (st *CentrifugeState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

func (st *CentrifugeState) applyField(field, raw string, commit bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		switch field {
		case "max_rpm":
			st.Model.MaxRotorRPM = 0
			st.setParseErr("")
			st.touch(true)
			return
		case "max_rcf":
			st.Model.MaxRotorRCF = 0
			st.setParseErr("")
			st.touch(true)
			return
		}
		if commit {
			st.setParseErr("请输入有效数值")
		}
		return
	}
	v, ok := parseFiniteFloat(trimmed)
	if !ok {
		st.setParseErr("请输入有效数值")
		return
	}
	switch field {
	case "r_mm":
		if v <= 0 {
			st.setParseErr("转子半径必须大于 0 mm")
			return
		}
		st.Model.RadiusMM = v
	case "rpm":
		if v < 0 {
			st.setParseErr("转速 RPM 不能为负")
			return
		}
		st.Model.Mode = "rpm_to_rcf"
		st.Model.RPM = v
	case "rcf":
		if v < 0 {
			st.setParseErr("离心力 ×g 不能为负")
			return
		}
		st.Model.Mode = "rcf_to_rpm"
		st.Model.RCF = v
	case "max_rpm":
		if v < 0 {
			st.setParseErr("上限 RPM 不能为负")
			return
		}
		st.Model.MaxRotorRPM = v
	case "max_rcf":
		if v < 0 {
			st.setParseErr("上限 ×g 不能为负")
			return
		}
		st.Model.MaxRotorRCF = v
	case "dur":
		if v < 0 {
			st.setParseErr("时长不能为负")
			return
		}
		st.Model.DurationMin = v
	case "temp":
		st.Model.TempC = v
	}
	st.setParseErr("")
	st.touch(true)
}

func RenderCentrifugeBlock(tok tokens.Tokens, st *CentrifugeState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() { RenderCentrifugeContent(tok, st, mobile) })
}

func RenderCentrifugeContent(tok tokens.Tokens, st *CentrifugeState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	st.ensureDrafts()
	wave1Show(rev, func() {
		mode := strings.ToLower(strings.TrimSpace(st.Model.Mode))
		if mode != "rpm_to_rcf" {
			mode = "rcf_to_rpm"
		}
		res := scimath.ComputeCentrifuge(scimath.CentrifugeInput{
			Mode:        mode,
			RadiusMM:    st.Model.RadiusMM,
			RPM:         st.Model.RPM,
			RCF:         st.Model.RCF,
			MaxRotorRPM: st.Model.MaxRotorRPM,
			MaxRotorRCF: st.Model.MaxRotorRCF,
			DurationMin: st.Model.DurationMin,
			TempC:       st.Model.TempC,
		})
		overRPM := res.Valid && st.Model.MaxRotorRPM > 0 && res.RPM > st.Model.MaxRotorRPM
		overRCF := res.Valid && st.Model.MaxRotorRCF > 0 && res.RCF > st.Model.MaxRotorRCF
		overLimit := overRPM || overRCF || res.SafetyWarn != ""

		// Header
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(firstNonEmptyViz(st.Model.Title, "离心转速与离心力换算")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			if res.Valid {
				wave1StatusBadge(tok, fmt.Sprintf("r=%.0f mm → %s RPM ≈ %s ×g", res.RadiusMM, formatIntCommas(int64(math.Round(res.RPM))), formatIntCommas(int64(math.Round(res.RCF)))), "accent")
			} else {
				wave1StatusBadge(tok, res.Error, "danger")
			}
			if overLimit {
				wave1StatusBadge(tok, "超转子上限", "danger")
			} else if res.Valid {
				wave1StatusBadge(tok, "安全", "success")
			}
		})

		// Mode switcher + single-line vessel-first rotor dropdown (SCI-005.4)
		if !st.ReadOnly {
			matchedKey := matchRotorPresetKey(st.Model.RadiusMM, st.Model.MaxRotorRPM)
			if st.rotorSel.Peek() != matchedKey {
				st.rotorSel.Set(matchedKey)
			}
			rotorOpts := make([]components.SelectOption[string], 0, len(defaultRotorPresets)+1)
			for _, rp := range defaultRotorPresets {
				rotorOpts = append(rotorOpts, components.SelectOption[string]{Value: rp.Key, Label: rp.Label})
			}
			rotorOpts = append(rotorOpts, components.SelectOption[string]{Value: "custom", Label: "自定义转子…"})
			ui.Watch(st.rotorSel.Get, func(next, _ string) {
				if next == "" || next == matchedKey {
					return
				}
				if next == "custom" {
					st.ShowRotorSpec = true
					bumpRev(rev)
					return
				}
				for _, rp := range defaultRotorPresets {
					if rp.Key == next {
						st.Model.RotorName = rp.Name
						st.Model.RadiusMM = rp.Radius
						st.Model.MaxRotorRPM = rp.MaxRPM
						st.Model.MaxRotorRCF = rp.MaxRCF
						st.rDraft.Set(w6FmtFloat(rp.Radius))
						st.maxRPMDraft.Set(w6FmtFloat(rp.MaxRPM))
						st.maxRCFDraft.Set(w6FmtFloat(rp.MaxRCF))
						st.ShowRotorSpec = false
						st.setParseErr("")
						st.touch(true)
						return
					}
				}
			})

			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1SegmentedSwitcher(tok, "cent-mode:"+st.ID, "cent-mode-pill:"+st.ID, mode, []wave1SegmentOption{
					{Key: "rcf_to_rpm", Label: "×g→RPM"},
					{Key: "rpm_to_rcf", Label: "RPM→×g"},
				}, func(next string) {
					if res.Valid {
						st.Model.RPM = res.RPM
						st.Model.RCF = res.RCF
						st.rpmDraft.Set(w6FmtFloat(math.Round(res.RPM)))
						st.rcfDraft.Set(w6FmtFloat(math.Round(res.RCF)))
					}
					st.Model.Mode = next
					st.setParseErr("")
					st.touch(true)
				})
				wave1FieldPair(tok, "转子", func() {
					components.SelectQuiet(st.rotorSel, rotorOpts, "选择转子").Key("cent-rotor-sel:" + st.ID)
				})
				advLbl := "自定义"
				if st.ShowRotorSpec {
					advLbl = "收起规格"
				}
				wave1PillKey(tok, "cent-adv:"+st.ID, advLbl, st.ShowRotorSpec, func() {
					st.ShowRotorSpec = !st.ShowRotorSpec
					bumpRev(rev)
				})
			})

			// Core 3-cell bench parameter strip (SCI-005.4 / SCI-005.5)
			wave1ParamStrip(tok, mobile,
				func() {
					if mode == "rcf_to_rpm" {
						gKey := "cent-rcf:" + st.ID
						wave1FieldPair(tok, "目标×g", func() {
							wave1CompactInputWith(gKey, st.rcfDraft, "12000", 72, tok, wave1InputOpts{
								OnChange: func(v string) { st.applyField("rcf", v, false) },
								OnCommit: func(v string) { st.applyField("rcf", v, true) },
								OnFocus:  func(f bool) { st.setFocus(gKey, f) },
							})
						})
					} else {
						pKey := "cent-rpm:" + st.ID
						wave1FieldPair(tok, "目标RPM", func() {
							wave1CompactInputWith(pKey, st.rpmDraft, "11237", 72, tok, wave1InputOpts{
								OnChange: func(v string) { st.applyField("rpm", v, false) },
								OnCommit: func(v string) { st.applyField("rpm", v, true) },
								OnFocus:  func(f bool) { st.setFocus(pKey, f) },
							})
						})
					}
				},
				func() {
					tKey := "cent-temp:" + st.ID
					wave1FieldPair(tok, "温度°C", func() {
						wave1CompactInputWith(tKey, st.tempDraft, "室温", 56, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("temp", v, false) },
							OnCommit: func(v string) { st.applyField("temp", v, true) },
							OnFocus:  func(f bool) { st.setFocus(tKey, f) },
						})
					})
				},
				func() {
					dKey := "cent-dur:" + st.ID
					wave1FieldPair(tok, "时长min", func() {
						wave1CompactInputWith(dKey, st.durDraft, "15", 52, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("dur", v, false) },
							OnCommit: func(v string) { st.applyField("dur", v, true) },
							OnFocus:  func(f bool) { st.setFocus(dKey, f) },
						})
					})
				},
			)

			// Collapsible rotor specs drawer (r_max / MaxRotorRPM / MaxRotorRCF)
			if st.ShowRotorSpec {
				wave1AdvDrawer(tok, func() {
					rKey := "cent-r:" + st.ID
					wave1FieldPair(tok, "r_max mm", func() {
						wave1CompactInputWith(rKey, st.rDraft, "85", 58, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("r_mm", v, false) },
							OnCommit: func(v string) { st.applyField("r_mm", v, true) },
							OnFocus:  func(f bool) { st.setFocus(rKey, f) },
						})
					})
					mrKey := "cent-maxrpm:" + st.ID
					wave1FieldPair(tok, "上限RPM", func() {
						wave1CompactInputWith(mrKey, st.maxRPMDraft, "15000", 68, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("max_rpm", v, false) },
							OnCommit: func(v string) { st.applyField("max_rpm", v, true) },
							OnFocus:  func(f bool) { st.setFocus(mrKey, f) },
						})
					})
					mgKey := "cent-maxrcf:" + st.ID
					wave1FieldPair(tok, "上限×g", func() {
						wave1CompactInputWith(mgKey, st.maxRCFDraft, "21300", 68, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("max_rcf", v, false) },
							OnCommit: func(v string) { st.applyField("max_rcf", v, true) },
							OnFocus:  func(f bool) { st.setFocus(mgKey, f) },
						})
					})
				})
			}
		}

		ui.Dynamic(func() {
			if msg := st.parseErrSig.Get(); msg != "" {
				wave1StatusBadge(tok, msg, "danger")
			}
		})
		if res.SafetyWarn != "" {
			wave1StatusBadge(tok, res.SafetyWarn, "danger")
		}

		// Geometric P1 readout & rotor load bar
		if res.Valid {
			p1Label, p1Val, p2Input := "设定转速", formatIntCommas(int64(math.Round(res.RPM)))+" RPM", "目标 "+formatIntCommas(int64(math.Round(res.RCF)))+" ×g"
			if mode == "rpm_to_rcf" {
				p1Label, p1Val, p2Input = "离心力", formatIntCommas(int64(math.Round(res.RCF)))+" ×g", "转速 "+formatIntCommas(int64(math.Round(res.RPM)))+" RPM"
			}
			loadFrac := float32(0)
			loadLabel := ""
			if st.Model.MaxRotorRPM > 0 {
				f := float32(res.RPM / st.Model.MaxRotorRPM)
				if f >= loadFrac {
					loadFrac = f
					loadLabel = fmt.Sprintf("负荷 %.0f%%", f*100)
				}
			}
			if st.Model.MaxRotorRCF > 0 {
				f := float32(res.RCF / st.Model.MaxRotorRCF)
				if f >= loadFrac {
					loadFrac = f
					loadLabel = fmt.Sprintf("负荷 %.0f%%", f*100)
				}
			}
			meterCol := tok.Accent
			if overLimit || loadFrac > 1 {
				meterCol = tok.Danger
			} else if loadFrac >= 0.85 {
				meterCol = tok.Warning
			}
			meterW := float32(tok.Spacing48) * 2.5
			if mobile {
				meterW = float32(tok.Spacing48) * 2
			}
			ui.Row().Style(
				s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(float32(tok.Spacing12)),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated),
				s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				ui.Column().Style(s.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
					ui.Text(p1Label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted))
					ui.Text(p1Val).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
				})
				ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					if loadLabel != "" {
						geo.DensityMeter(
							tok, loadFrac,
							geo.WithDensityWidth(meterW),
							geo.WithDensityHeight(float32(tok.Spacing8)),
							geo.WithDensityColor(meterCol),
							geo.WithDensityLabel("转子"+loadLabel),
						)
					}
					meta := []string{p2Input}
					if loadLabel != "" {
						meta = append(meta, loadLabel)
					}
					if st.Model.DurationMin > 0 {
						meta = append(meta, fmt.Sprintf("%.0f min", st.Model.DurationMin))
					}
					if st.Model.TempC != 0 {
						meta = append(meta, fmt.Sprintf("%.0f°C", st.Model.TempC))
					} else {
						meta = append(meta, "室温")
					}
					txtCol := tok.TextMuted
					if overLimit || loadFrac > 1 {
						txtCol = tok.DangerText
					}
					ui.Text(strings.Join(meta, " · ")).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(txtCol))
				})
			})
		}
	})
}

type solutePreset struct {
	Name    string
	MW      float64
	Density float64
}

var defaultSolutePresets = []solutePreset{
	{Name: "NaCl", MW: 58.44},
	{Name: "Tris", MW: 121.14},
	{Name: "BSA", MW: 66430},
	{Name: "EtOH", MW: 46.07, Density: 0.789},
}

type MolarityState struct {
	ID              string
	Model           asterdoc.MolarityModel
	ReadOnly        bool
	ShowCalibration bool
	Rev             *ui.Signal[uint64]
	OnChange        func()
	FocusedKey      string

	prepUnitSig  *ui.Signal[string]
	nameDraft    *ui.Signal[string]
	mwDraft      *ui.Signal[string]
	concDraft    *ui.Signal[string]
	volDraft     *ui.Signal[string]
	massDraft    *ui.Signal[string]
	pctDraft     *ui.Signal[string]
	mgmlDraft    *ui.Signal[string]
	purityDraft  *ui.Signal[string]
	saltDraft    *ui.Signal[string]
	densityDraft *ui.Signal[string]
	parseErr     string
	parseErrSig  *ui.Signal[string]
}

func (st *MolarityState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *MolarityState) ensureDrafts() {
	if st.prepUnitSig == nil {
		u := "mM"
		switch strings.ToLower(strings.TrimSpace(st.Model.Mode)) {
		case "percent_wv":
			u = "% w/v"
		case "mgml_to_mm":
			u = "mg/mL"
		}
		st.prepUnitSig = ui.NewSignal(u)
	}
	if st.nameDraft == nil {
		st.nameDraft = ui.NewSignal(st.Model.SoluteName)
	}
	if st.mwDraft == nil {
		st.mwDraft = ui.NewSignal(w6FmtFloat(st.Model.MWGPerMol))
	}
	if st.concDraft == nil {
		st.concDraft = ui.NewSignal(w6FmtFloat(st.Model.MolarityMM))
	}
	if st.volDraft == nil {
		st.volDraft = ui.NewSignal(w6FmtFloat(st.Model.VolumeML))
	}
	if st.massDraft == nil {
		st.massDraft = ui.NewSignal(w6FmtFloat(st.Model.MassMG))
	}
	if st.pctDraft == nil {
		st.pctDraft = ui.NewSignal(w6FmtFloat(st.Model.PercentWV))
	}
	if st.mgmlDraft == nil {
		st.mgmlDraft = ui.NewSignal(w6FmtFloat(st.Model.ConcMGPerML))
	}
	if st.purityDraft == nil {
		p := st.Model.PurityPct
		if p <= 0 {
			p = 100
		}
		st.purityDraft = ui.NewSignal(w6FmtFloat(p))
	}
	if st.saltDraft == nil {
		sf := st.Model.SaltFactor
		if sf <= 0 {
			sf = 1
		}
		st.saltDraft = ui.NewSignal(w6FmtFloat(sf))
	}
	if st.densityDraft == nil {
		st.densityDraft = ui.NewSignal(w6FmtOptFloat(st.Model.DensityGPerML))
	}
	if st.parseErrSig == nil {
		st.parseErrSig = ui.NewSignal(st.parseErr)
	}
}

func (st *MolarityState) setParseErr(msg string) {
	st.parseErr = msg
	if st.parseErrSig != nil && st.parseErrSig.Peek() != msg {
		st.parseErrSig.Set(msg)
	}
}

func (st *MolarityState) setFocus(key string, focused bool) {
	if focused {
		st.FocusedKey = key
	} else if st.FocusedKey == key {
		st.FocusedKey = ""
	}
}

// SyncFromExternal refreshes molarity drafts when no input inside this block is focused.
func (st *MolarityState) SyncFromExternal(model asterdoc.MolarityModel) {
	if st == nil || st.FocusedKey != "" {
		return
	}
	st.Model = model
	st.setParseErr("")
	st.ensureDrafts()
	st.nameDraft.Set(model.SoluteName)
	st.mwDraft.Set(w6FmtFloat(model.MWGPerMol))
	st.concDraft.Set(w6FmtFloat(model.MolarityMM))
	st.volDraft.Set(w6FmtFloat(model.VolumeML))
	st.massDraft.Set(w6FmtFloat(model.MassMG))
	st.pctDraft.Set(w6FmtFloat(model.PercentWV))
	st.mgmlDraft.Set(w6FmtFloat(model.ConcMGPerML))
	p := model.PurityPct
	if p <= 0 {
		p = 100
	}
	st.purityDraft.Set(w6FmtFloat(p))
	sf := model.SaltFactor
	if sf <= 0 {
		sf = 1
	}
	st.saltDraft.Set(w6FmtFloat(sf))
	st.densityDraft.Set(w6FmtOptFloat(model.DensityGPerML))
	bumpRev(st.ensureRev())
}

func (st *MolarityState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

func (st *MolarityState) applyField(field, raw string, commit bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if field == "density" {
			st.Model.DensityGPerML = 0
			st.setParseErr("")
			st.touch(true)
			return
		}
		if commit {
			st.setParseErr("请输入有效数值")
		}
		return
	}
	v, ok := parseFiniteFloat(trimmed)
	if !ok {
		st.setParseErr("请输入有效数值")
		return
	}
	switch field {
	case "mw":
		if v <= 0 {
			st.setParseErr("分子量 MW 必须大于 0")
			return
		}
		st.Model.MWGPerMol = v
	case "conc":
		if v < 0 {
			st.setParseErr("浓度 mM 不能为负")
			return
		}
		st.Model.MolarityMM = v
	case "vol":
		if v <= 0 {
			st.setParseErr("体积 mL 必须大于 0")
			return
		}
		st.Model.VolumeML = v
	case "mass":
		if v < 0 {
			st.setParseErr("质量 mg 不能为负")
			return
		}
		st.Model.MassMG = v
	case "pct":
		if v < 0 {
			st.setParseErr("质量体积比 %w/v 不能为负")
			return
		}
		st.Model.PercentWV = v
	case "mgml":
		if v < 0 {
			st.setParseErr("浓度 mg/mL 不能为负")
			return
		}
		st.Model.ConcMGPerML = v
	case "purity":
		if v <= 0 || v > 100 {
			st.setParseErr("纯度必须在 (0, 100] 范围内")
			return
		}
		st.Model.PurityPct = v
	case "salt":
		if v <= 0 {
			st.setParseErr("盐型系数必须大于 0")
			return
		}
		st.Model.SaltFactor = v
	case "density":
		if v < 0 {
			st.setParseErr("密度 g/mL 不能为负")
			return
		}
		st.Model.DensityGPerML = v
	}
	st.setParseErr("")
	st.touch(true)
}

func RenderMolarityBlock(tok tokens.Tokens, st *MolarityState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() { RenderMolarityContent(tok, st, mobile) })
}

func RenderMolarityContent(tok tokens.Tokens, st *MolarityState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	st.ensureDrafts()
	wave1Show(rev, func() {
		mode := strings.ToLower(strings.TrimSpace(st.Model.Mode))
		switch mode {
		case "molarity_from_mass", "percent_wv", "mgml_to_mm":
		default:
			mode = "mass_from_molarity"
		}
		res := scimath.ComputeMolarity(scimath.MolarityInput{
			Mode:          mode,
			SoluteName:    st.Model.SoluteName,
			MWGPerMol:     st.Model.MWGPerMol,
			MolarityMM:    st.Model.MolarityMM,
			VolumeML:      st.Model.VolumeML,
			MassMG:        st.Model.MassMG,
			PercentWV:     st.Model.PercentWV,
			ConcMGPerML:   st.Model.ConcMGPerML,
			PurityPct:     st.Model.PurityPct,
			SaltFactor:    st.Model.SaltFactor,
			DensityGPerML: st.Model.DensityGPerML,
		})

		// Header (SCI-005.4: presets + 2-mode switcher + collapsible 校正 drawer)
		purityPct := st.Model.PurityPct
		if purityPct <= 0 {
			purityPct = 100
		}
		saltFactor := st.Model.SaltFactor
		if saltFactor <= 0 {
			saltFactor = 1
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(firstNonEmptyViz(st.Model.Title, "摩尔与质量体积配液")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				if !st.ReadOnly {
					for _, sp := range defaultSolutePresets {
						preset := sp
						active := strings.EqualFold(st.Model.SoluteName, preset.Name) && math.Abs(st.Model.MWGPerMol-preset.MW) < 0.01
						wave1PillKey(tok, fmt.Sprintf("mol-preset:%s:%s", st.ID, preset.Name), preset.Name, active, func() {
							st.Model.SoluteName = preset.Name
							st.Model.MWGPerMol = preset.MW
							st.Model.DensityGPerML = preset.Density
							st.nameDraft.Set(preset.Name)
							st.mwDraft.Set(w6FmtFloat(preset.MW))
							st.densityDraft.Set(w6FmtOptFloat(preset.Density))
							if preset.Density > 0 {
								st.ShowCalibration = true
							}
							st.setParseErr("")
							st.touch(true)
						})
					}
				}
			})
			if !st.ReadOnly {
				topMode := "prep"
				if mode == "molarity_from_mass" {
					topMode = "conc"
				}
				var calTags []string
				if math.Abs(purityPct-100) > 1e-6 {
					calTags = append(calTags, fmt.Sprintf("纯度 %.0f%%", purityPct))
				}
				if st.Model.DensityGPerML > 0 {
					calTags = append(calTags, fmt.Sprintf("%s g/mL", w6FmtFloat(st.Model.DensityGPerML)))
				}
				if math.Abs(saltFactor-1) > 1e-6 {
					calTags = append(calTags, fmt.Sprintf("盐型 %s", w6FmtFloat(saltFactor)))
				}
				calLabel := "校正"
				if len(calTags) > 0 {
					calLabel = "校正 · " + strings.Join(calTags, " / ")
				}
				ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					wave1SegmentedSwitcher(tok, "mol-mode:"+st.ID, "mol-mode-pill:"+st.ID, topMode, []wave1SegmentOption{
						{Key: "prep", Label: "配溶液"},
						{Key: "conc", Label: "算浓度"},
					}, func(next string) {
						if res.Valid {
							if res.MassMG > 0 {
								st.Model.MassMG = res.MassMG
								st.massDraft.Set(w6FmtFloat(math.Round(res.MassMG*100) / 100))
							}
							if res.MolarityMM > 0 {
								st.Model.MolarityMM = res.MolarityMM
								st.concDraft.Set(w6FmtFloat(math.Round(res.MolarityMM*100) / 100))
							}
						}
						if next == "conc" {
							st.Model.Mode = "molarity_from_mass"
						} else {
							switch st.prepUnitSig.Peek() {
							case "% w/v":
								st.Model.Mode = "percent_wv"
							case "mg/mL":
								st.Model.Mode = "mgml_to_mm"
							default:
								st.Model.Mode = "mass_from_molarity"
							}
						}
						st.setParseErr("")
						st.touch(true)
					})
					wave1PillKey(tok, "mol-adv:"+st.ID, calLabel, st.ShowCalibration, func() {
						st.ShowCalibration = !st.ShowCalibration
						bumpRev(rev)
					})
				})
			}
		})

		// Core 3-cell parameter strip + collapsible calibration drawer (SCI-005.4 / SCI-005.5)
		if !st.ReadOnly {
			if mode != "molarity_from_mass" {
				wantU := "mM"
				if mode == "percent_wv" {
					wantU = "% w/v"
				} else if mode == "mgml_to_mm" {
					wantU = "mg/mL"
				}
				if st.prepUnitSig.Peek() != wantU {
					st.prepUnitSig.Set(wantU)
				}
				ui.Watch(st.prepUnitSig.Get, func(next, _ string) {
					if next == "" || next == wantU {
						return
					}
					switch next {
					case "% w/v":
						st.Model.Mode = "percent_wv"
					case "mg/mL":
						st.Model.Mode = "mgml_to_mm"
					default:
						st.Model.Mode = "mass_from_molarity"
					}
					st.setParseErr("")
					st.touch(true)
				})
			}
			prepUnits := []components.SelectOption[string]{
				{Value: "mM", Label: "mM"},
				{Value: "% w/v", Label: "% w/v"},
				{Value: "mg/mL", Label: "mg/mL"},
			}
			wave1ParamStrip(tok, mobile,
				func() {
					mwKey := "mol-mw:" + st.ID
					mwLbl := "MW g/mol"
					if mode == "percent_wv" {
						mwLbl = "MW (可选)"
					}
					wave1FieldPair(tok, mwLbl, func() {
						wave1CompactInputWith(mwKey, st.mwDraft, "58.44", 66, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("mw", v, false) },
							OnCommit: func(v string) { st.applyField("mw", v, true) },
							OnFocus:  func(f bool) { st.setFocus(mwKey, f) },
						})
					})
				},
				func() {
					switch mode {
					case "molarity_from_mass":
						mKey := "mol-mass:" + st.ID
						wave1FieldPair(tok, "质量mg", func() {
							wave1CompactInputWith(mKey, st.massDraft, "4383", 68, tok, wave1InputOpts{
								OnChange: func(v string) { st.applyField("mass", v, false) },
								OnCommit: func(v string) { st.applyField("mass", v, true) },
								OnFocus:  func(f bool) { st.setFocus(mKey, f) },
							})
						})
					case "percent_wv":
						pKey := "mol-pct:" + st.ID
						wave1FieldPair(tok, "目标浓度", func() {
							wave1CompactInputWith(pKey, st.pctDraft, "0.9", 58, tok, wave1InputOpts{
								OnChange: func(v string) { st.applyField("pct", v, false) },
								OnCommit: func(v string) { st.applyField("pct", v, true) },
								OnFocus:  func(f bool) { st.setFocus(pKey, f) },
							})
							components.SelectQuiet(st.prepUnitSig, prepUnits, "浓度单位").Key("mol-unit:" + st.ID)
						})
					case "mgml_to_mm":
						mgKey := "mol-mgml:" + st.ID
						wave1FieldPair(tok, "目标浓度", func() {
							wave1CompactInputWith(mgKey, st.mgmlDraft, "10", 62, tok, wave1InputOpts{
								OnChange: func(v string) { st.applyField("mgml", v, false) },
								OnCommit: func(v string) { st.applyField("mgml", v, true) },
								OnFocus:  func(f bool) { st.setFocus(mgKey, f) },
							})
							components.SelectQuiet(st.prepUnitSig, prepUnits, "浓度单位").Key("mol-unit:" + st.ID)
						})
					default:
						cKey := "mol-conc:" + st.ID
						wave1FieldPair(tok, "目标浓度", func() {
							wave1CompactInputWith(cKey, st.concDraft, "150", 62, tok, wave1InputOpts{
								OnChange: func(v string) { st.applyField("conc", v, false) },
								OnCommit: func(v string) { st.applyField("conc", v, true) },
								OnFocus:  func(f bool) { st.setFocus(cKey, f) },
							})
							components.SelectQuiet(st.prepUnitSig, prepUnits, "浓度单位").Key("mol-unit:" + st.ID)
						})
					}
				},
				func() {
					vKey := "mol-vol:" + st.ID
					wave1FieldPair(tok, "体积mL", func() {
						wave1CompactInputWith(vKey, st.volDraft, "500", 62, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("vol", v, false) },
							OnCommit: func(v string) { st.applyField("vol", v, true) },
							OnFocus:  func(f bool) { st.setFocus(vKey, f) },
						})
					})
				},
			)

			if st.ShowCalibration {
				wave1AdvDrawer(tok, func() {
					nameKey := "mol-name:" + st.ID
					wave1FieldPair(tok, "溶质", func() {
						wave1CompactInputWith(nameKey, st.nameDraft, "NaCl", 78, tok, wave1InputOpts{
							OnChange: func(v string) {
								st.Model.SoluteName = strings.TrimSpace(v)
								st.touch(true)
							},
							OnCommit: func(v string) {
								st.Model.SoluteName = strings.TrimSpace(v)
								st.touch(true)
							},
							OnFocus: func(f bool) { st.setFocus(nameKey, f) },
						})
					})
					puKey := "mol-purity:" + st.ID
					wave1FieldPair(tok, "纯度%", func() {
						wave1CompactInputWith(puKey, st.purityDraft, "100", 54, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("purity", v, false) },
							OnCommit: func(v string) { st.applyField("purity", v, true) },
							OnFocus:  func(f bool) { st.setFocus(puKey, f) },
						})
					})
					saKey := "mol-salt:" + st.ID
					wave1FieldPair(tok, "盐型", func() {
						wave1CompactInputWith(saKey, st.saltDraft, "1", 50, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("salt", v, false) },
							OnCommit: func(v string) { st.applyField("salt", v, true) },
							OnFocus:  func(f bool) { st.setFocus(saKey, f) },
						})
					})
					deKey := "mol-density:" + st.ID
					wave1FieldPair(tok, "密度g/mL", func() {
						wave1CompactInputWith(deKey, st.densityDraft, "固体留空", 68, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyField("density", v, false) },
							OnCommit: func(v string) { st.applyField("density", v, true) },
							OnFocus:  func(f bool) { st.setFocus(deKey, f) },
						})
					})
				})
			}
		}

		ui.Dynamic(func() {
			if msg := st.parseErrSig.Get(); msg != "" {
				wave1StatusBadge(tok, msg, "danger")
			}
		})

		// Left-P1 / Right-P2 result bar (no duplicate echo of input unit — SCI-005.5)
		if !res.Valid {
			wave1StatusBadge(tok, res.Error, "danger")
			return
		}
		pK, pV, pSub := "", "", ""
		type eqPair struct{ k, v string }
		var equivs []eqPair
		if mode == "molarity_from_mass" {
			pK = "摩尔浓度"
			pV = fmt.Sprintf("%.2f mM", res.MolarityMM)
			if math.Abs(purityPct-100) > 1e-6 {
				pSub = fmt.Sprintf("含 %.1f%% 纯度折算", purityPct)
			}
			equivs = []eqPair{
				{"质量浓度", fmt.Sprintf("%.2f mg/mL", res.ConcMGPerML)},
				{"% w/v", fmt.Sprintf("%.3f%%", res.PercentWV)},
			}
		} else {
			if res.LiquidVolumeUL > 0 {
				pK = "液体移取"
				pV = formatVolumeSmart(res.LiquidVolumeUL)
				if res.MassMG > 0 {
					effMass := res.MassMG * (purityPct / 100.0)
					pSub = fmt.Sprintf("对应有效溶质 %s", formatMassBenchMG(effMass))
				}
			} else if mode == "mgml_to_mm" {
				pK = "摩尔浓度"
				pV = fmt.Sprintf("%.2f mM", res.MolarityMM)
				if res.MassMG > 0 {
					pSub = fmt.Sprintf("配 %.0f mL 需实称 %s", st.Model.VolumeML, formatMassBenchMG(res.MassMG))
				}
			} else {
				pK = "实称质量"
				pV = formatMassBenchMG(res.MassMG)
				if res.MassMG > 0 && res.MassMG < 1.0 {
					pSub = "低于 1 mg 称量下限，建议先配母液"
				} else if math.Abs(purityPct-100) > 1e-6 {
					pSub = fmt.Sprintf("含 %.1f%% 纯度校正（有效 %s）", purityPct, formatMassBenchMG(res.MassMG*(purityPct/100.0)))
				}
			}
			switch mode {
			case "percent_wv":
				if st.Model.MWGPerMol > 0 {
					equivs = append(equivs, eqPair{"摩尔浓度", fmt.Sprintf("%.2f mM", res.MolarityMM)})
				}
				equivs = append(equivs, eqPair{"质量浓度", fmt.Sprintf("%.2f mg/mL", res.ConcMGPerML)})
			case "mgml_to_mm":
				equivs = append(equivs, eqPair{"% w/v", fmt.Sprintf("%.3f%%", res.PercentWV)})
			default:
				equivs = []eqPair{
					{"质量浓度", fmt.Sprintf("%.2f mg/mL", res.ConcMGPerML)},
					{"% w/v", fmt.Sprintf("%.3f%%", res.PercentWV)},
				}
			}
		}
		ui.Row().Style(
			s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(float32(tok.Spacing12)),
			s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
		).Children(func() {
			ui.Column().Style(s.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				ui.Text(pK).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted))
				ui.Text(pV).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
				if pSub != "" {
					ui.Text(pSub).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				}
			})
			ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing16))).Children(func() {
				for _, eq := range equivs {
					item := eq
					ui.Column().Style(s.Align(s.End), s.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						ui.Text(item.k).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
						wave1P2Text(tok, item.v)
					})
				}
			})
		})
	})
}

// --- SC-17 Budget, SC-29 Stack, SC-31 QuantCanvas, SC-33 Schematic ---

type budgetRowDraft struct {
	name  *ui.Signal[string]
	req   *ui.Signal[string]
	avail *ui.Signal[string]
	unit  *ui.Signal[string]
}

func newBudgetRowDraft(it asterdoc.ReagentBudgetItem) *budgetRowDraft {
	return &budgetRowDraft{
		name:  ui.NewSignal(it.Name),
		req:   ui.NewSignal(w6FmtFloat(it.RequiredQty)),
		avail: ui.NewSignal(w6FmtFloat(it.AvailableStock)),
		unit:  ui.NewSignal(it.Unit),
	}
}

func sanitizeBudgetMessage(msg string, items []asterdoc.ReagentBudgetItem) string {
	out := msg
	// Strip explicit item URIs BEFORE any word substitution so "pantry://" never mutates into "库存://".
	for _, it := range items {
		uri := strings.TrimSpace(it.PantryURI)
		if uri != "" {
			out = strings.ReplaceAll(out, " ("+uri+")", "")
			out = strings.ReplaceAll(out, "("+uri+")", "")
			out = strings.ReplaceAll(out, uri, "")
		}
	}
	for _, scheme := range []string{"pantry://", "库存://"} {
		for {
			idx := strings.Index(out, scheme)
			if idx < 0 {
				break
			}
			end := idx + len(scheme)
			for end < len(out) {
				if out[end] == ' ' || out[end] == ')' || out[end] == ',' || strings.HasPrefix(out[end:], "，") {
					break
				}
				end++
			}
			out = strings.TrimRight(out[:idx], " (") + strings.TrimLeft(out[end:], ")")
		}
	}
	out = strings.ReplaceAll(out, "pantry 余量", "库存余量")
	out = strings.ReplaceAll(out, "pantry", "库存")
	out = strings.ReplaceAll(out, " ()", "")
	out = strings.ReplaceAll(out, "()", "")
	for strings.Contains(out, "  ") {
		out = strings.ReplaceAll(out, "  ", " ")
	}
	return strings.TrimSpace(out)
}

type ReagentBudgetState struct {
	ID         string
	Model      asterdoc.ReagentBudgetModel
	ReadOnly   bool
	Rev        *ui.Signal[uint64]
	OnChange   func()
	FocusedKey string

	rowDrafts   map[string]*budgetRowDraft
	parseErr    string
	parseErrSig *ui.Signal[string]
	nextID      int
}

func (st *ReagentBudgetState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *ReagentBudgetState) allocItemID() string {
	existing := map[string]bool{}
	for _, it := range st.Model.Items {
		existing[it.ID] = true
	}
	for {
		st.nextID++
		cand := fmt.Sprintf("item-%d", st.nextID)
		if !existing[cand] {
			return cand
		}
	}
}

func (st *ReagentBudgetState) ensureDrafts() {
	if st.parseErrSig == nil {
		st.parseErrSig = ui.NewSignal(st.parseErr)
	}
	if st.rowDrafts == nil {
		st.rowDrafts = map[string]*budgetRowDraft{}
	}
	for idx := range st.Model.Items {
		it := &st.Model.Items[idx]
		if strings.TrimSpace(it.ID) == "" {
			it.ID = st.allocItemID()
		}
		if _, ok := st.rowDrafts[it.ID]; !ok {
			st.rowDrafts[it.ID] = newBudgetRowDraft(*it)
		}
	}
}

func (st *ReagentBudgetState) findItemIdx(id string) int {
	for i := range st.Model.Items {
		if st.Model.Items[i].ID == id {
			return i
		}
	}
	return -1
}

func (st *ReagentBudgetState) setFocus(key string, focused bool) {
	if focused {
		st.FocusedKey = key
	} else if st.FocusedKey == key {
		st.FocusedKey = ""
	}
}

func (st *ReagentBudgetState) setParseErr(msg string) {
	st.parseErr = msg
	if st.parseErrSig != nil && st.parseErrSig.Peek() != msg {
		st.parseErrSig.Set(msg)
	}
}

// SyncFromExternal refreshes budget drafts when no input inside this block is focused.
func (st *ReagentBudgetState) SyncFromExternal(model asterdoc.ReagentBudgetModel) {
	if st == nil || st.FocusedKey != "" {
		return
	}
	st.Model = model
	st.setParseErr("")
	st.ensureDrafts()
	alive := map[string]bool{}
	for _, it := range model.Items {
		alive[it.ID] = true
		d, ok := st.rowDrafts[it.ID]
		if !ok {
			st.rowDrafts[it.ID] = newBudgetRowDraft(it)
			continue
		}
		d.name.Set(it.Name)
		d.req.Set(w6FmtFloat(it.RequiredQty))
		d.avail.Set(w6FmtFloat(it.AvailableStock))
		d.unit.Set(it.Unit)
	}
	for id := range st.rowDrafts {
		if !alive[id] {
			delete(st.rowDrafts, id)
		}
	}
	bumpRev(st.ensureRev())
}

func (st *ReagentBudgetState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

func (st *ReagentBudgetState) applyItemNum(itemID, field, raw string, commit bool) {
	if strings.TrimSpace(raw) == "" {
		if commit {
			st.setParseErr("请输入有效数量")
		}
		return
	}
	v, ok := parseFiniteFloat(raw)
	if !ok || v < 0 {
		st.setParseErr("数量必须为非负数值")
		return
	}
	idx := st.findItemIdx(itemID)
	if idx < 0 {
		return
	}
	switch field {
	case "req":
		st.Model.Items[idx].RequiredQty = v
	case "avail":
		st.Model.Items[idx].AvailableStock = v
	}
	st.setParseErr("")
	st.touch(true)
}

func RenderReagentBudgetBlock(tok tokens.Tokens, st *ReagentBudgetState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() { RenderReagentBudgetContent(tok, st, mobile) })
}

func RenderReagentBudgetContent(tok tokens.Tokens, st *ReagentBudgetState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	st.ensureDrafts()
	wave1Show(rev, func() {
		ev := asterdoc.EvaluateReagentBudget(st.Model)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(firstNonEmptyViz(st.Model.Title, "试剂与耗材预算校验")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			if ev.ShortageCount > 0 {
				tone := "warning"
				if len(ev.Blocks) > 0 {
					tone = "danger"
				}
				wave1StatusBadge(tok, fmt.Sprintf("库存缺口 %d 项", ev.ShortageCount), tone)
			} else {
				wave1StatusBadge(tok, fmt.Sprintf("%d 项库存充足", ev.TotalItems), "success")
			}
			ui.Spacer()
			if !st.ReadOnly {
				wave1PillKey(tok, "bud-add:"+st.ID, "+ 添加物料", false, func() {
					id := st.allocItemID()
					it := asterdoc.ReagentBudgetItem{
						ID:             id,
						Name:           fmt.Sprintf("试剂 %d", len(st.Model.Items)+1),
						RequiredQty:    10,
						AvailableStock: 20,
						Unit:           "µL",
					}
					st.Model.Items = append(st.Model.Items, it)
					st.rowDrafts[id] = newBudgetRowDraft(it)
					st.touch(true)
				})
			}
		})

		ui.Dynamic(func() {
			if msg := st.parseErrSig.Get(); msg != "" {
				wave1StatusBadge(tok, msg, "danger")
			}
		})
		for _, b := range ev.Blocks {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Align(s.Center),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.RecessedWell),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				ui.Text(sanitizeBudgetMessage(b, st.Model.Items)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
			})
		}
		for _, w := range ev.Warnings {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Align(s.Center),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.RecessedWell),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				ui.Text(sanitizeBudgetMessage(w, st.Model.Items)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
			})
		}

		wave6ListBox(tok, func() {
			if len(st.Model.Items) == 0 {
				ui.Text("尚无试剂或耗材项 — 点击「+ 添加物料」开始预算校验").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			}
			for idx, it := range st.Model.Items {
				itemID := it.ID
				draft := st.rowDrafts[itemID]
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
				short := it.RequiredQty > it.AvailableStock+1e-6
				diff := it.AvailableStock - it.RequiredQty
				fillFrac := float32(1)
				if it.RequiredQty > 0 {
					fillFrac = float32(it.AvailableStock / it.RequiredQty)
				}
				meterCol := tok.Accent
				diffTone := "success"
				diffLabel := fmt.Sprintf("余 %.1f %s", diff, it.Unit)
				if short {
					meterCol = tok.Text.Alpha(0.55)
					diffTone = "danger"
					if !it.Critical {
						meterCol = tok.TextMuted
						diffTone = "warning"
					}
					diffLabel = fmt.Sprintf("缺 %.1f %s", -diff, it.Unit)
				} else if it.RequiredQty > 0 && fillFrac < 1.2 {
					meterCol = tok.TextMuted
					diffTone = "warning"
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
					// Summary line with geometric deficit meter (never exposes raw pantry:// URI)
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(firstNonEmptyViz(it.Name, "未命名物料")).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
						geo.DensityMeter(
							tok,
							fillFrac,
							geo.WithDensityWidth(float32(tok.Spacing48)*1.8),
							geo.WithDensityHeight(float32(tok.Spacing8)),
							geo.WithDensityColor(meterCol),
							geo.WithDensityLabel(it.Name+" 库存充足度"),
						)
						wave1StatusBadge(tok, fmt.Sprintf("需 %.1f / 库存 %.1f %s", it.RequiredQty, it.AvailableStock, it.Unit), "neutral")
						wave1StatusBadge(tok, diffLabel, diffTone)
						if it.Critical && st.ReadOnly {
							wave1StatusBadge(tok, "关键", "neutral")
						}
						ui.Spacer()
						if !st.ReadOnly {
							critLabel := "设关键"
							if it.Critical {
								critLabel = "关键物料"
							}
							wave1PillKey(tok, fmt.Sprintf("bud-crit:%s:%s", st.ID, itemID), critLabel, it.Critical, func() {
								if i := st.findItemIdx(itemID); i >= 0 {
									st.Model.Items[i].Critical = !st.Model.Items[i].Critical
									st.touch(true)
								}
							})
							wave1PillKey(tok, fmt.Sprintf("bud-del:%s:%s", st.ID, itemID), "×", false, func() {
								if i := st.findItemIdx(itemID); i >= 0 {
									st.Model.Items = append(st.Model.Items[:i], st.Model.Items[i+1:]...)
									delete(st.rowDrafts, itemID)
									st.touch(true)
								}
							})
						}
					})

					if !st.ReadOnly {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							nKey := fmt.Sprintf("bud-name:%s:%s", st.ID, itemID)
							wave1FieldPair(tok, "名称", func() {
								wave1CompactInputWith(nKey, draft.name, "试剂名", 118, tok, wave1InputOpts{
									OnChange: func(v string) {
										if i := st.findItemIdx(itemID); i >= 0 {
											st.Model.Items[i].Name = strings.TrimSpace(v)
											st.touch(true)
										}
									},
									OnCommit: func(v string) {
										if i := st.findItemIdx(itemID); i >= 0 {
											st.Model.Items[i].Name = strings.TrimSpace(v)
											st.touch(true)
										}
									},
									OnFocus: func(f bool) { st.setFocus(nKey, f) },
								})
							})
							rKey := fmt.Sprintf("bud-req:%s:%s", st.ID, itemID)
							uKey := fmt.Sprintf("bud-unit:%s:%s", st.ID, itemID)
							budUnits := []components.SelectOption[string]{
								{Value: "µL", Label: "µL"},
								{Value: "mL", Label: "mL"},
								{Value: "L", Label: "L"},
								{Value: "µg", Label: "µg"},
								{Value: "mg", Label: "mg"},
								{Value: "g", Label: "g"},
								{Value: "支", Label: "支"},
								{Value: "盒", Label: "盒"},
								{Value: "块", Label: "块"},
							}
							if cu := strings.TrimSpace(it.Unit); cu != "" {
								found := false
								for _, opt := range budUnits {
									if opt.Value == cu {
										found = true
										break
									}
								}
								if !found {
									budUnits = append([]components.SelectOption[string]{{Value: cu, Label: cu}}, budUnits...)
								}
							}
							if draft.unit.Peek() != it.Unit && it.Unit != "" {
								draft.unit.Set(it.Unit)
							}
							ui.Watch(draft.unit.Get, func(next, _ string) {
								if i := st.findItemIdx(itemID); i >= 0 && next != "" && next != st.Model.Items[i].Unit {
									st.Model.Items[i].Unit = next
									st.touch(true)
								}
							})
							wave1FieldPair(tok, "需求", func() {
								wave1CompactInputWith(rKey, draft.req, "10", 60, tok, wave1InputOpts{
									OnChange: func(v string) { st.applyItemNum(itemID, "req", v, false) },
									OnCommit: func(v string) { st.applyItemNum(itemID, "req", v, true) },
									OnFocus:  func(f bool) { st.setFocus(rKey, f) },
								})
								components.SelectQuiet(draft.unit, budUnits, "物料单位").Key(uKey)
							})
							aKey := fmt.Sprintf("bud-avail:%s:%s", st.ID, itemID)
							if strings.TrimSpace(it.PantryURI) != "" {
								wave1StatusBadge(tok, fmt.Sprintf("实时库存 %s %s（只读）", formatPipetteUL(it.AvailableStock), firstNonEmptyViz(it.StockUnit, it.Unit)), "neutral")
							} else {
								wave1FieldPair(tok, "库存", func() {
									wave1CompactInputWith(aKey, draft.avail, "20", 60, tok, wave1InputOpts{
										OnChange: func(v string) { st.applyItemNum(itemID, "avail", v, false) },
										OnCommit: func(v string) { st.applyItemNum(itemID, "avail", v, true) },
										OnFocus:  func(f bool) { st.setFocus(aKey, f) },
									})
								})
							}
						})
					}
				})
			}
		})
	})
}

type MultilayerStackState struct {
	ID          string
	Model       asterdoc.MultilayerStackModel
	ReadOnly    bool
	ShowDetails bool // SCI-005.5 P3 collapsible details drawer
	Rev         *ui.Signal[uint64]
	OnChange    func()
}

func RenderMultilayerStackBlock(tok tokens.Tokens, st *MultilayerStackState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() { RenderMultilayerStackContent(tok, st, mobile) })
}

func RenderMultilayerStackContent(tok tokens.Tokens, st *MultilayerStackState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		ev := asterdoc.EvaluateMultilayerStack(st.Model)
		pal := tokens.CategoricalPalette(tok.Dark)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(firstNonEmptyViz(st.Model.Title, "多层结构截面")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			tone := "success"
			if ev.ExceedsConstraint {
				tone = "danger"
			}
			wave1StatusBadge(tok, fmt.Sprintf("功能层 %s / 上限 %s µm", formatPipetteUL(ev.FunctionalThicknessUM), formatPipetteUL(st.Model.MaxFunctionalSumUM)), tone)
			ui.Spacer()
			wave1DetailsToggle(tok, "stack-details:"+st.ID, st.ShowDetails, "层厚明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(st.Rev)
			})
		})
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "功能层总厚", fmt.Sprintf("%s µm", formatPipetteUL(ev.FunctionalThicknessUM)), true) },
			func() { wave1KPIItem(tok, "约束上限", fmt.Sprintf("%s µm", formatPipetteUL(st.Model.MaxFunctionalSumUM)), false) },
			func() { wave1KPIItem(tok, "总厚度", fmt.Sprintf("%s µm", formatPipetteUL(ev.TotalThicknessUM)), false) },
		)
		if st.ShowDetails {
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, fmt.Sprintf("共 %d 层结构（基底不计入功能层厚度求和约束）", len(st.Model.Layers)))
			})
		}
		if ev.WarningMessage != "" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center)).Children(func() {
				wave1StatusBadge(tok, ev.WarningMessage, "danger")
			})
		}
		if ev.TotalThicknessUM > 0 && len(st.Model.Layers) > 0 {
			segs := make([]geo.RatioSegment, 0, len(st.Model.Layers))
			for idx, l := range st.Model.Layers {
				if l.PlannedThicknessUM <= 0 {
					continue
				}
				col := tok.TextMuted.Alpha(0.45)
				if !l.IsSubstrate {
					if len(pal) > 0 {
						col = pal[idx%len(pal)]
					} else {
						col = tok.Accent
					}
				}
				segs = append(segs, geo.RatioSegment{
					Fraction: float32(l.PlannedThicknessUM / ev.TotalThicknessUM),
					Color:    col,
					Label:    l.Name,
				})
			}
			if len(segs) > 0 {
				geo.RatioBar(tok, segs, geo.WithRatioHeight(float32(tok.Spacing8)), geo.WithRatioLabel("多层厚度比例"))
			}
		}
		wave1BenchTable(tok, func() {
			wave1BenchTableHeader(tok, []wave1BenchCol{
				{Label: "层名称", Grow: 2, Tier: "p1"},
				{Label: "类型", Width: 72, Tier: "p2"},
				{Label: "厚度", Width: 96, End: true, Tier: "p1"},
			})
			for idx, l := range st.Model.Layers {
				col := tok.TextMuted.Alpha(0.45)
				if !l.IsSubstrate && len(pal) > 0 {
					col = pal[idx%len(pal)]
				}
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				wave1BenchTableRow(tok, false, s.Transparent, func() {
					ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						geo.StatusGlyph(tok, geo.StatusActive, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusColor(col), geo.WithStatusLabel(l.Name))
						wave1P1Text(tok, l.Name)
					})
					ui.Row().Style(s.Width(72), s.NoShrink(true)).Children(func() {
						if l.IsSubstrate {
							wave1P2Text(tok, "基底")
						} else {
							wave1P2Text(tok, "功能层")
						}
					})
					ui.Row().Style(s.Width(96), s.Justify(s.End), s.NoShrink(true)).Children(func() {
						wave1P1Text(tok, fmt.Sprintf("%s µm", formatPipetteUL(l.PlannedThicknessUM)))
					})
				})
			}
		})
	})
}

type QuantCanvasState struct {
	ID          string
	Model       asterdoc.QuantCanvasModel
	ReadOnly    bool
	ShowDetails bool // SCI-005.5 P3 collapsible details drawer
	Rev         *ui.Signal[uint64]
	OnChange    func()
}

func RenderQuantCanvasBlock(tok tokens.Tokens, st *QuantCanvasState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() { RenderQuantCanvasContent(tok, st, mobile) })
}

func RenderQuantCanvasContent(tok tokens.Tokens, st *QuantCanvasState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		ev := asterdoc.EvaluateQuantCanvas(st.Model)
		unit := firstNonEmptyViz(st.Model.Unit, "mm")
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(firstNonEmptyViz(st.Model.Title, "定量二维物理标尺画布")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("1:1 %s · %.0f×%.0f", unit, st.Model.CanvasWidthMM, st.Model.CanvasHeightMM), "accent")
			if st.Model.PixelCalibrated && st.Model.PxPerMM > 0 {
				wave1StatusBadge(tok, fmt.Sprintf("已校定 %.1f px/%s", st.Model.PxPerMM, unit), "success")
			} else {
				wave1StatusBadge(tok, "未校定像素比例尺", "warning")
			}
			ui.Spacer()
			wave1DetailsToggle(tok, "quant-details:"+st.ID, st.ShowDetails, "标尺明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(st.Rev)
			})
		})
		calTxt := "未校定"
		if st.Model.PixelCalibrated && st.Model.PxPerMM > 0 {
			calTxt = fmt.Sprintf("%.1f px/%s", st.Model.PxPerMM, unit)
		}
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "比例尺状态", calTxt, true) },
			func() { wave1KPIItem(tok, "画布尺寸", fmt.Sprintf("%.0f×%.0f %s", st.Model.CanvasWidthMM, st.Model.CanvasHeightMM, unit), false) },
			func() { wave1KPIItem(tok, "标注对象", fmt.Sprintf("%d", len(st.Model.Shapes)), false) },
		)
		if st.ShowDetails {
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, "像素比例尺未校定前禁止输出任何物理实测读数。")
			})
		}
		if ev.BlockingIssue != "" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center)).Children(func() {
				wave1StatusBadge(tok, ev.BlockingIssue, "danger")
			})
		}
		if len(st.Model.Shapes) > 0 {
			wave1BenchTable(tok, func() {
				wave1BenchTableHeader(tok, []wave1BenchCol{
					{Label: "对象", Grow: 2, Tier: "p1"},
					{Label: "实测尺寸", Width: 112, End: true, Tier: "p1"},
				})
				for _, sh := range st.Model.Shapes {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					wave1BenchTableRow(tok, false, s.Transparent, func() {
						ui.Row().Style(s.Grow(2), s.MinWidth(0)).Children(func() {
							wave1P1Text(tok, sh.Label)
						})
						ui.Row().Style(s.Width(112), s.Justify(s.End), s.NoShrink(true)).Children(func() {
							wave1P1Text(tok, fmt.Sprintf("Ø %.1f %s", sh.DiameterMM, unit))
						})
					})
				}
			})
		}
	})
}

type SchematicFigureState struct {
	ID    string
	Model asterdoc.SchematicFigureModel
}

func RenderSchematicFigureBlock(tok tokens.Tokens, st *SchematicFigureState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return wave6Card(tok, func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(firstNonEmptyViz(st.Model.Title, "自由概念示意图")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, asterdoc.SchematicNonQuantitativeBanner, "neutral")
		})
	})
}

func firstNonEmptyViz(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
