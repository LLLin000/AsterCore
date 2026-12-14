package vizui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CellSeedingBlockState holds SC-14 configuration and Run count inputs.
// All displayed concentrations, cell totals, and stock/media volumes are
// computed deterministically on render via scimath.CountCells and
// scimath.ComputeCellSeeding; nothing is ever hardcoded.
type CellSeedingBlockState struct {
	ID           string
	Title        string
	CountInput   scimath.CellCountInput
	SeedingInput scimath.CellSeedingInput
	TargetRef    asterdoc.OperationTargetRef
	ResolveWells func() []asterdoc.PlateWellState
	OpContext    *asterdoc.PlateOperationContext
	ReadOnly     bool
	Rev          *ui.Signal[uint64]
	OnChange     func()

	// Text drafts for interactive editing of hemocytometer squares and targets
	squareDraft *ui.Signal[string]
	deadDraft   *ui.Signal[string]
	dilutDraft  *ui.Signal[string]
}

func NewCellSeedingBlockState(title string, countIn scimath.CellCountInput, seedIn scimath.CellSeedingInput) *CellSeedingBlockState {
	if strings.TrimSpace(title) == "" {
		title = "细胞计数与接种"
	}
	return &CellSeedingBlockState{
		Title:        title,
		CountInput:   countIn,
		SeedingInput: seedIn,
		Rev:          ui.NewSignal(uint64(1)),
		squareDraft:  ui.NewSignal(formatIntSlice(countIn.SquareCounts)),
		deadDraft:    ui.NewSignal(formatIntSlice(countIn.DeadCounts)),
		dilutDraft:   ui.NewSignal(formatFloatClean(countIn.DilutionFactor)),
	}
}

func formatIntSlice(xs []int) string {
	if len(xs) == 0 {
		return ""
	}
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = strconv.Itoa(x)
	}
	return strings.Join(parts, ", ")
}

func formatFloatClean(v float64) string {
	if v == 0 {
		return "1"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func parseIntCSV(raw string) ([]int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, true
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';' || r == '、'
	})
	out := make([]int, 0, len(fields))
	for _, f := range fields {
		v, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			return nil, false
		}
		out = append(out, v)
	}
	return out, true
}

// Evaluate runs the authoritative Core computation for the current state,
// resolving TargetWellCount from bound plate wells when configured.
func (st *CellSeedingBlockState) Evaluate() (scimath.CellCountResult, scimath.CellSeedingResult, int, string) {
	if st == nil {
		return scimath.CellCountResult{}, scimath.CellSeedingResult{}, 0, ""
	}
	targetCount := st.SeedingInput.TargetWellCount
	var targetErr string
	if st.OpContext != nil && st.TargetRef.Scope != "" {
		ws, err := asterdoc.ResolveOperationTargetInContext(*st.OpContext, st.TargetRef)
		if err != nil {
			targetErr = err.Error()
		} else {
			targetCount = len(ws)
		}
	} else if st.ResolveWells != nil && st.TargetRef.Scope != "" {
		ws, err := asterdoc.ResolveOperationTargetWells(st.ResolveWells(), st.TargetRef)
		if err != nil {
			targetErr = err.Error()
		} else {
			targetCount = len(ws)
		}
	}

	countRes := scimath.CountCells(st.CountInput)
	seedIn := st.SeedingInput
	seedIn.TargetWellCount = targetCount
	if countRes.HasCount && seedIn.ActualStockCellsPerML == nil {
		v := countRes.ViableCellsPerML
		seedIn.ActualStockCellsPerML = &v
	}
	seedRes := scimath.ComputeCellSeeding(seedIn)
	return countRes, seedRes, targetCount, targetErr
}

// SetSquareCounts updates the live count squares and recomputes cleanly.
func (st *CellSeedingBlockState) SetSquareCounts(squares []int, dead []int, dilution float64) {
	if st == nil {
		return
	}
	st.CountInput.SquareCounts = append([]int(nil), squares...)
	st.CountInput.DeadCounts = append([]int(nil), dead...)
	if dilution > 0 {
		st.CountInput.DilutionFactor = dilution
	}
	if st.squareDraft != nil {
		st.squareDraft.Set(formatIntSlice(st.CountInput.SquareCounts))
	}
	if st.deadDraft != nil {
		st.deadDraft.Set(formatIntSlice(st.CountInput.DeadCounts))
	}
	if st.dilutDraft != nil {
		st.dilutDraft.Set(formatFloatClean(st.CountInput.DilutionFactor))
	}
	bumpRev(st.Rev)
	if st.OnChange != nil {
		st.OnChange()
	}
}

// RenderCellSeedingContent renders the SC-14 two-zone body cleanly inside an existing card shell.
func RenderCellSeedingContent(tok tokens.Tokens, st *CellSeedingBlockState, mobile bool) {
	if st == nil {
		return
	}
	wave1Show(st.Rev, func() {
		renderCellSeedingInner(tok, st, mobile)
	})
}

// RenderCellSeedingBlock renders the SC-14 two-zone hemocytometer count -> seeding planner.
func RenderCellSeedingBlock(tok tokens.Tokens, st *CellSeedingBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Key("sc14-seeding-root:" + st.ID).Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderCellSeedingContent(tok, st, mobile)
	})
}

func renderCellSeedingInner(tok tokens.Tokens, st *CellSeedingBlockState, mobile bool) {
	countRes, seedRes, targetWells, targetErr := st.Evaluate()
	title := strings.TrimSpace(st.Title)
	if title == "" {
		title = "细胞计数与接种"
	}

	badgeLabel, badgeTone := "待实测计数", "draft"
	switch seedRes.Readiness {
	case scimath.OpReadinessReady:
		badgeLabel, badgeTone = "可执行", "ready"
	case scimath.OpReadinessInvalidTooDilute:
		badgeLabel, badgeTone = "浓度不足", "danger"
	case scimath.OpReadinessInvalidInsufficientStock:
		badgeLabel, badgeTone = "母液余量不足", "danger"
	case scimath.OpReadinessInvalidInput:
		badgeLabel, badgeTone = "参数有误", "danger"
	}

	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
		wave1StatusBadge(tok, badgeLabel, badgeTone)
		ui.Spacer()
		if targetWells > 0 {
			ui.Text(fmt.Sprintf("%d 含细胞孔 · 含 %.0f%% 余量", targetWells, st.SeedingInput.OveragePct)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		}
	})

	if targetErr != "" {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.DangerBg),
			s.BorderWidth(1),
			s.BorderColor(tok.Danger.Alpha(0.35)),
		).Children(func() {
			ui.Text("目标孔位解析失败：" + targetErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
		})
	}

	zoneCount := func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("实测计数").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))

			if !st.ReadOnly {
				if st.squareDraft == nil {
					st.squareDraft = ui.NewSignal(formatIntSlice(st.CountInput.SquareCounts))
				}
				if st.deadDraft == nil {
					st.deadDraft = ui.NewSignal(formatIntSlice(st.CountInput.DeadCounts))
				}
				if st.dilutDraft == nil {
					st.dilutDraft = ui.NewSignal(formatFloatClean(st.CountInput.DilutionFactor))
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("各大格活细胞").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					ui.TextInputBase(st.squareDraft).Placeholder("如 75, 76, 74, 75").
						Style(
							s.MinWidth(132),
							s.Grow(1),
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Surface),
							s.BorderWidth(1),
							s.BorderColor(tok.BorderSubtle),
							s.FontSize(float32(tok.TextData)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						).
						OnChange(func() {
							raw := st.squareDraft.Peek()
							if sq, ok := parseIntCSV(raw); ok {
								st.CountInput.SquareCounts = sq
								bumpRev(st.Rev)
								if st.OnChange != nil {
									st.OnChange()
								}
							}
						})
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("死细胞(可选)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					ui.TextInputBase(st.deadDraft).Placeholder("留空为未测").
						Style(
							s.MinWidth(100),
							s.Grow(1),
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Surface),
							s.BorderWidth(1),
							s.BorderColor(tok.BorderSubtle),
							s.FontSize(float32(tok.TextData)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						).
						OnChange(func() {
							raw := st.deadDraft.Peek()
							if dc, ok := parseIntCSV(raw); ok {
								st.CountInput.DeadCounts = dc
								bumpRev(st.Rev)
								if st.OnChange != nil {
									st.OnChange()
								}
							}
						})
					ui.Text("稀释倍数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					ui.TextInputBase(st.dilutDraft).Placeholder("1").
						Style(
							s.Width(48),
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Surface),
							s.BorderWidth(1),
							s.BorderColor(tok.BorderSubtle),
							s.FontSize(float32(tok.TextData)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						).
						OnChange(func() {
							raw := st.dilutDraft.Peek()
							if df, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
								st.CountInput.DilutionFactor = df
								bumpRev(st.Rev)
								if st.OnChange != nil {
									st.OnChange()
								}
							}
						})
				})
			}

			if !countRes.HasCount {
				msg := "等待血球计数板读数"
				if len(countRes.Warnings) > 0 && len(st.CountInput.SquareCounts) > 0 {
					msg = strings.Join(countRes.Warnings, "；")
				}
				ui.Text(msg).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			} else {
				ui.Text(formatConcScientific(countRes.ViableCellsPerML)).Style(
					s.FontSize(float32(tok.TextBody)),
					s.FontWeight(s.Bold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				viabText := "活率：未测死细胞"
				if countRes.ViabilityPct != nil {
					viabText = fmt.Sprintf("活率 %.1f%%", *countRes.ViabilityPct)
				} else if len(st.CountInput.DeadCounts) > 0 {
					viabText = "活率：无有效细胞"
				}
				totalText := "总密度：未测"
				if countRes.TotalCellsPerML != nil {
					totalText = "总密度 " + formatConcScientific(*countRes.TotalCellsPerML)
				}
				ui.Text(viabText+" · "+totalText).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
				if countRes.LowViabilityWarn {
					ui.Text("提示：活率低于设定警戒阈值").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
				}
			}
		})
	}

	zonePlan := func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("接种配液").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
			ui.Text(fmt.Sprintf("每孔 %s 细胞 · %s/孔",
				formatFloatComma(st.SeedingInput.TargetCellsPerWell),
				formatVolumeSmart(st.SeedingInput.VolumePerWellUL),
			)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))

			if seedRes.TotalCellsNeeded > 0 {
				ui.Text(fmt.Sprintf("需细胞 %s 个 · 总混悬液 %s",
					formatFloatComma(seedRes.TotalCellsNeeded),
					formatVolumeSmart(seedRes.TotalSuspensionUL),
				)).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			}

			switch seedRes.Readiness {
			case scimath.OpReadinessReady:
				if seedRes.StockSuspensionUL != nil && seedRes.MediaVolumeUL != nil {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Baseline), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(formatVolumeSmart(*seedRes.StockSuspensionUL)+" 细胞悬液").Style(
							s.FontSize(float32(tok.TextBody)),
							s.FontWeight(s.Bold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Accent),
						)
						ui.Text("+").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.TextMuted))
						ui.Text(formatVolumeSmart(*seedRes.MediaVolumeUL)+" 培养基").Style(
							s.FontSize(float32(tok.TextBody)),
							s.FontWeight(s.Bold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
						ui.Text("=").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.TextMuted))
						ui.Text(formatVolumeSmart(seedRes.TotalSuspensionUL)).Style(
							s.FontSize(float32(tok.TextBody)),
							s.FontWeight(s.Bold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
					})
				}
				if seedRes.MicroPipetteWarn && len(seedRes.Warnings) > 0 {
					ui.Text("微量移液提醒：" + seedRes.Warnings[0]).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
				}
			case scimath.OpReadinessDraftWaitingCount:
				ui.Text("细胞悬液 —  +  培养基 —（录入计数后自动算出）").Style(
					s.FontSize(float32(tok.TextData)),
					s.TextColor(tok.TextMuted),
				)
			default:
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.DangerBg),
					s.BorderWidth(1),
					s.BorderColor(tok.Danger.Alpha(0.35)),
				).Children(func() {
					ui.Text(seedRes.ErrorMsg).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
				})
			}
		})
	}

	if mobile {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			zoneCount()
			zonePlan()
		})
	} else {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(zoneCount)
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(zonePlan)
		})
	}
}
