package vizui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/geo"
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
	ID       string
	Model    asterdoc.CryoBoxModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
		totalSlots := st.Model.Rows * st.Model.Cols
		if totalSlots <= 0 {
			totalSlots = 81
		}
		occupied := len(st.Model.Slots)
		occFrac := float32(occupied) / float32(totalSlots)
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
			wave1StatusBadge(tok, fmt.Sprintf("%s · %dx%d (%d 冻存管)", st.Model.BoxID, st.Model.Rows, st.Model.Cols, occupied), "accent")
		})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				geo.StatusGlyph(tok, geo.StatusActive, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusLabel("已存冻存管"))
				ui.Text(fmt.Sprintf("已占 %d", occupied)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			})
			emptyCount := totalSlots - occupied
			if emptyCount < 0 {
				emptyCount = 0
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("空槽位"))
				ui.Text(fmt.Sprintf("空槽 %d", emptyCount)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			})
		})
		if len(st.Model.Slots) == 0 {
			ui.Text("空冻存盒 — 待绑定 ParentSampleID 放入冻存管").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		} else {
			wave6ListBox(tok, func() {
				for idx, sl := range st.Model.Slots {
					if idx > 0 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok, geo.StatusActive, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusLabel("已占槽位"))
						wave1StatusBadge(tok, sl.Slot, "accent")
						ui.Text(sl.SampleID).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						if sl.ParentSampleID != "" {
							wave1StatusBadge(tok, "母样 "+sl.ParentSampleID, "neutral")
						}
						ui.Text(strings.TrimSpace(sl.CellLine+" "+sl.Passage)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
				}
			})
		}
	})
}

// --- SC-03 Culture Dish / Transwell ---
type CultureDishState struct {
	ID       string
	Model    asterdoc.CultureDishModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
		})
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
			wave6ListBox(tok, func() {
				for idx, sl := range st.Model.Slots {
					if idx > 0 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
					}
					col := tok.Accent
					if len(pal) > 0 {
						col = pal[idx%len(pal)]
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok, geo.StatusActive, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusColor(col), geo.WithStatusLabel(sl.Slot))
						wave1StatusBadge(tok, sl.Slot, "accent")
						ui.Text(sl.Group).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
						wave1StatusBadge(tok, fmt.Sprintf("%.2f cm²", sl.GrowthAreaCM2), "neutral")
						if sl.InsertID != "" {
							ui.Text(fmt.Sprintf("%s · TEER %.0f Ω·cm²", sl.InsertID, sl.TEEROhmsCM2)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						}
					})
				}
			})
		}
	})
}

// --- SC-06 Animal Cage ---
type AnimalCageState struct {
	ID       string
	Model    asterdoc.AnimalCageModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
		})
		for _, iss := range issues {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("伦理上限警示"))
				wave1StatusBadge(tok, iss, "danger")
			})
		}
		if len(st.Model.Animals) == 0 {
			ui.Text("空笼位映射 — 支持导入随机编号与独立 AnimalID").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		} else {
			wave6ListBox(tok, func() {
				for idx, a := range st.Model.Animals {
					if idx > 0 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
						wave1StatusBadge(tok, a.CageID+"/"+a.Slot, "accent")
						ui.Text(a.AnimalID).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						wave1StatusBadge(tok, a.Group, "neutral")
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
			} else {
				geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("已审计解盲"))
			}
			ui.Text(firstNonEmptyViz(st.Model.Title, "分层区组随机与盲码分配")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("区组大小 %d · %d 例独立单位", st.Model.BlockSize, len(st.Model.Assignments)), "accent")
			if st.Model.Blinded {
				wave1StatusBadge(tok, "盲码脱敏投影中", "warning")
			} else {
				wave1StatusBadge(tok, "已审计解盲 ✓", "success")
			}
		})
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
			wave6ListBox(tok, func() {
				for idx, r := range rows {
					if idx > 0 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
					}
					armLabel := r.Arm
					if st.Model.Blinded {
						armLabel = "已设盲"
					} else if strings.TrimSpace(armLabel) == "" {
						armLabel = "—"
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
						wave1StatusBadge(tok, r.BlindCode, "accent")
						ui.Text(r.UnitID).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						wave1StatusBadge(tok, r.BlockID, "neutral")
						wave1StatusBadge(tok, armLabel, "neutral")
					})
				}
			})
		}
	})
}

// --- SC-15 Centrifuge & SC-16 Molarity ---
type CentrifugeState struct {
	ID       string
	Model    asterdoc.CentrifugeModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		res := scimath.ComputeCentrifuge(scimath.CentrifugeInput{
			Mode: st.Model.Mode, RadiusMM: st.Model.RadiusMM, RPM: st.Model.RPM, RCF: st.Model.RCF, MaxRotorRPM: st.Model.MaxRotorRPM, DurationMin: st.Model.DurationMin,
		})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			switch {
			case !res.Valid:
				geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("离心参数异常"))
			case res.SafetyWarn != "":
				geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("超出转子上限"))
			default:
				geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("转速安全"))
			}
			ui.Text(firstNonEmptyViz(st.Model.Title, "离心转速与离心力换算")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			if res.Valid {
				wave1StatusBadge(tok, fmt.Sprintf("r=%.0f mm → %.0f RPM ≈ %.0f ×g", res.RadiusMM, res.RPM, res.RCF), "accent")
			} else {
				wave1StatusBadge(tok, res.Error, "danger")
			}
			if res.SafetyWarn != "" {
				wave1StatusBadge(tok, res.SafetyWarn, "warning")
			}
		})
		if res.Valid && st.Model.MaxRotorRPM > 0 {
			rpmFrac := float32(res.RPM / st.Model.MaxRotorRPM)
			meterCol := tok.Accent
			if res.RPM > st.Model.MaxRotorRPM {
				meterCol = tok.Danger
			} else if rpmFrac >= 0.85 {
				meterCol = tok.Warning
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				geo.DensityMeter(
					tok,
					rpmFrac,
					geo.WithDensityWidth(float32(tok.Spacing48)*2),
					geo.WithDensityHeight(float32(tok.Spacing4)*1.5),
					geo.WithDensityColor(meterCol),
					geo.WithDensityLabel(fmt.Sprintf("转子负荷 %.0f / %.0f RPM", res.RPM, st.Model.MaxRotorRPM)),
				)
				ui.Text(fmt.Sprintf("%.0f / %.0f RPM (%.0f%%)", res.RPM, st.Model.MaxRotorRPM, rpmFrac*100)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			})
		}
		if !st.ReadOnly {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1PillKey(tok, "cent-rcf-up:"+st.ID, "离心力 +1000 ×g", false, func() {
					st.Model.Mode = "rcf_to_rpm"
					st.Model.RCF += 1000
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				})
			})
		}
	})
}

type MolarityState struct {
	ID       string
	Model    asterdoc.MolarityModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		res := scimath.ComputeMolarity(scimath.MolarityInput{
			Mode: st.Model.Mode, SoluteName: st.Model.SoluteName, MWGPerMol: st.Model.MWGPerMol, MolarityMM: st.Model.MolarityMM, VolumeML: st.Model.VolumeML, MassMG: st.Model.MassMG, PercentWV: st.Model.PercentWV,
		})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			if res.Valid {
				geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("配液换算就绪"))
			} else {
				geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("配液参数异常"))
			}
			ui.Text(firstNonEmptyViz(st.Model.Title, "摩尔与质量体积配液")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			if res.Valid {
				wave1StatusBadge(tok, fmt.Sprintf("%s (MW %.2f) · %.1f mM × %.0f mL = %.2f mg (%.3f g)", st.Model.SoluteName, st.Model.MWGPerMol, res.MolarityMM, st.Model.VolumeML, res.MassMG, res.MassG), "accent")
			} else {
				wave1StatusBadge(tok, res.Error, "danger")
			}
		})
		if !st.ReadOnly {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1PillKey(tok, "mol-vol-up:"+st.ID, "体积 +100 mL", false, func() {
					st.Model.VolumeML += 100
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				})
			})
		}
	})
}

// --- SC-17 Budget, SC-29 Stack, SC-31 QuantCanvas, SC-33 Schematic ---
type ReagentBudgetState struct {
	ID       string
	Model    asterdoc.ReagentBudgetModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		ev := asterdoc.EvaluateReagentBudget(st.Model)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			switch {
			case ev.ShortageCount > 0:
				geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("库存缺口"))
			case ev.TotalItems == 0:
				geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("待添加物料"))
			default:
				geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("库存充足"))
			}
			ui.Text(firstNonEmptyViz(st.Model.Title, "试剂与耗材预算校验")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			if ev.ShortageCount > 0 {
				wave1StatusBadge(tok, fmt.Sprintf("库存缺口 %d 项", ev.ShortageCount), "danger")
			} else {
				wave1StatusBadge(tok, fmt.Sprintf("%d 项库存充足 ✓", ev.TotalItems), "success")
			}
		})
		for _, b := range ev.Blocks {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("短缺阻断"))
				wave1StatusBadge(tok, b, "danger")
			})
		}
		if len(st.Model.Items) > 0 {
			wave6ListBox(tok, func() {
				for idx, it := range st.Model.Items {
					if idx > 0 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
					}
					short := it.RequiredQty > it.AvailableStock+1e-6
					denom := math.Max(it.RequiredQty, it.AvailableStock)
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						if short {
							geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("库存不足"))
						} else {
							geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("库存充足"))
						}
						ui.Text(it.Name).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
						if denom > 0 {
							var segs []geo.RatioSegment
							if short {
								segs = []geo.RatioSegment{
									{Fraction: float32(it.AvailableStock / denom), Color: tok.Accent, Label: "现有库存"},
									{Fraction: float32((it.RequiredQty - it.AvailableStock) / denom), Color: tok.Danger, Label: "库存缺口"},
								}
							} else {
								segs = []geo.RatioSegment{
									{Fraction: float32(it.RequiredQty / denom), Color: tok.Accent, Label: "需求量"},
									{Fraction: float32((it.AvailableStock - it.RequiredQty) / denom), Color: tok.Fill3, Label: "结余库存"},
								}
							}
							geo.RatioBar(tok, segs, geo.WithRatioWidth(float32(tok.Spacing48)*2), geo.WithRatioHeight(float32(tok.Spacing4)*1.5), geo.WithRatioLabel(it.Name+" 库存与需求对比"))
						}
						wave1StatusBadge(tok, fmt.Sprintf("需 %.1f / 库存 %.1f %s", it.RequiredQty, it.AvailableStock, it.Unit), "neutral")
						ui.Text(it.PantryURI).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
				}
			})
		}
	})
}

type MultilayerStackState struct {
	ID       string
	Model    asterdoc.MultilayerStackModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
			if ev.ExceedsConstraint {
				geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("厚度超限"))
			} else {
				geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("层厚符合约束"))
			}
			ui.Text(firstNonEmptyViz(st.Model.Title, "多层结构截面")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			tone := "success"
			if ev.ExceedsConstraint {
				tone = "danger"
			}
			wave1StatusBadge(tok, fmt.Sprintf("功能层 %.0f / 上限 %.0f µm", ev.FunctionalThicknessUM, st.Model.MaxFunctionalSumUM), tone)
		})
		if ev.WarningMessage != "" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("厚度警示"))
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
		wave6ListBox(tok, func() {
			for idx, l := range st.Model.Layers {
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
				col := tok.TextMuted.Alpha(0.45)
				if !l.IsSubstrate && len(pal) > 0 {
					col = pal[idx%len(pal)]
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					geo.StatusGlyph(tok, geo.StatusActive, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusColor(col), geo.WithStatusLabel(l.Name))
					ui.Text(l.Name).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					wave1StatusBadge(tok, fmt.Sprintf("%.0f µm", l.PlannedThicknessUM), "neutral")
					if l.IsSubstrate {
						wave1StatusBadge(tok, "基底", "neutral")
					}
				})
			}
		})
	})
}

type QuantCanvasState struct {
	ID       string
	Model    asterdoc.QuantCanvasModel
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func()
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
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			switch {
			case ev.BlockingIssue != "":
				geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("比例尺或边界阻断"))
			case st.Model.PixelCalibrated:
				geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("已校定比例尺"))
			default:
				geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("未校定比例尺"))
			}
			ui.Text(firstNonEmptyViz(st.Model.Title, "定量二维物理标尺画布")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("1:1 %s · %.0f×%.0f", st.Model.Unit, st.Model.CanvasWidthMM, st.Model.CanvasHeightMM), "accent")
			if st.Model.PixelCalibrated {
				wave1StatusBadge(tok, fmt.Sprintf("已校定 %.1f px/%s ✓", st.Model.PxPerMM, st.Model.Unit), "success")
			} else {
				wave1StatusBadge(tok, "未校定像素比例尺", "warning")
			}
		})
		if ev.BlockingIssue != "" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("阻断问题"))
				wave1StatusBadge(tok, ev.BlockingIssue, "danger")
			})
		}
		if len(st.Model.Shapes) > 0 {
			wave6ListBox(tok, func() {
				for _, sh := range st.Model.Shapes {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(sh.Label).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
						wave1StatusBadge(tok, fmt.Sprintf("Ø %.1f %s", sh.DiameterMM, st.Model.Unit), "neutral")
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
			geo.StatusGlyph(tok, geo.StatusDraft, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("非定量概念示意"))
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
