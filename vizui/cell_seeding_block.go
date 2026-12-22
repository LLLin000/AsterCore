package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CellSeedingBlockState holds SC-14 configuration and Run count inputs.
// All displayed concentrations, cell totals, and stock/media volumes are
// computed deterministically on render via scimath.CountCells and
// scimath.ComputeCellSeeding; nothing is ever hardcoded.
type CellSeedingBlockState struct {
	ID               string
	Title            string
	Embedded         bool
	Density          string // "micro" | "small" | "medium" | "large"
	SourceMode       string // "bound" | "manual"
	ContainerOptions []ContainerBindingOption
	GroupOptions     []GroupBindingOption
	ValidationErr    string

	CountInput   scimath.CellCountInput
	SeedingInput scimath.CellSeedingInput
	TargetRef    asterdoc.OperationTargetRef
	ResolveWells func() []asterdoc.PlateWellState
	OpContext    *asterdoc.PlateOperationContext
	ReadOnly            bool
	Compact             bool
	Expanded            *ui.Signal[bool]
	DebugMode           bool
	HideHeaderToggle    bool
	ReplaceCompactBadge bool
	CompactHeaderExtra  func()
	CompactFooter       func()
	Rev          *ui.Signal[uint64]
	OnChange     func()

	// Stable text drafts & live parse diagnostics
	bindingRev         *ui.Signal[uint64]
	squareDraft        *ui.Signal[string]
	deadDraft          *ui.Signal[string]
	dilutDraft         *ui.Signal[string]
	stockConcDraft     *ui.Signal[string]
	targetCellsDr      *ui.Signal[string]
	volPerWellDr       *ui.Signal[string]
	overageDr          *ui.Signal[string]
	manualCountDr      *ui.Signal[string]
	explicitWellsDraft *ui.Signal[string]
	countParseErr      string
	deadParseErr       string
	dilutParseErr      string
	paramParseErr      string
	manualParseErr     string
	explicitParseErr   string
}

func formatOptionalStockConc(v *float64) string {
	if v == nil || *v <= 0 {
		return ""
	}
	return formatFloatCleanZero(*v)
}

func NewCellSeedingBlockState(title string, countIn scimath.CellCountInput, seedIn scimath.CellSeedingInput) *CellSeedingBlockState {
	if strings.TrimSpace(title) == "" {
		title = "细胞计数与接种"
	}
	return &CellSeedingBlockState{
		Title:              title,
		Density:            "medium",
		CountInput:         countIn,
		SeedingInput:       seedIn,
		Expanded:           ui.NewSignal(false),
		Rev:                ui.NewSignal(uint64(1)),
		bindingRev:         ui.NewSignal(uint64(1)),
		squareDraft:        ui.NewSignal(formatIntSlice(countIn.SquareCounts)),
		deadDraft:          ui.NewSignal(formatIntSlice(countIn.DeadCounts)),
		dilutDraft:         ui.NewSignal(formatFloatClean(countIn.DilutionFactor)),
		stockConcDraft:     ui.NewSignal(formatOptionalStockConc(seedIn.ActualStockCellsPerML)),
		targetCellsDr:      ui.NewSignal(formatFloatClean(seedIn.TargetCellsPerWell)),
		volPerWellDr:       ui.NewSignal(formatFloatClean(seedIn.VolumePerWellUL)),
		overageDr:          ui.NewSignal(formatFloatCleanZero(seedIn.OveragePct)),
		manualCountDr:      ui.NewSignal(formatPositiveIntOrBlank(seedIn.TargetWellCount)),
		explicitWellsDraft: ui.NewSignal(""),
	}
}

func (st *CellSeedingBlockState) ensureDrafts() {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.Expanded == nil {
		st.Expanded = ui.NewSignal(false)
	}
	if st.bindingRev == nil {
		st.bindingRev = ui.NewSignal(uint64(1))
	}
	if st.squareDraft == nil {
		st.squareDraft = ui.NewSignal(formatIntSlice(st.CountInput.SquareCounts))
	}
	if st.deadDraft == nil {
		st.deadDraft = ui.NewSignal(formatIntSlice(st.CountInput.DeadCounts))
	}
	if st.dilutDraft == nil {
		st.dilutDraft = ui.NewSignal(formatFloatClean(st.CountInput.DilutionFactor))
	}
	if st.stockConcDraft == nil {
		st.stockConcDraft = ui.NewSignal(formatOptionalStockConc(st.SeedingInput.ActualStockCellsPerML))
	}
	if st.targetCellsDr == nil {
		st.targetCellsDr = ui.NewSignal(formatFloatClean(st.SeedingInput.TargetCellsPerWell))
	}
	if st.volPerWellDr == nil {
		st.volPerWellDr = ui.NewSignal(formatFloatClean(st.SeedingInput.VolumePerWellUL))
	}
	if st.overageDr == nil {
		st.overageDr = ui.NewSignal(formatFloatCleanZero(st.SeedingInput.OveragePct))
	}
	if st.manualCountDr == nil {
		st.manualCountDr = ui.NewSignal(formatPositiveIntOrBlank(st.SeedingInput.TargetWellCount))
	}
	if st.explicitWellsDraft == nil {
		st.explicitWellsDraft = ui.NewSignal(formatWellCSV(st.TargetRef.ExplicitWells))
	}
}

// SyncFromExternal refreshes drafts when external edits (e.g. Undo/Redo or YAML load) update inputs.
func (st *CellSeedingBlockState) SyncFromExternal(countIn scimath.CellCountInput, seedIn scimath.CellSeedingInput) {
	if st == nil {
		return
	}
	st.CountInput = countIn
	st.SeedingInput = seedIn
	st.countParseErr = ""
	st.deadParseErr = ""
	st.dilutParseErr = ""
	st.paramParseErr = ""
	st.manualParseErr = ""
	st.explicitParseErr = ""
	st.ensureDrafts()
	st.squareDraft.Set(formatIntSlice(countIn.SquareCounts))
	st.deadDraft.Set(formatIntSlice(countIn.DeadCounts))
	st.dilutDraft.Set(formatFloatClean(countIn.DilutionFactor))
	st.stockConcDraft.Set(formatOptionalStockConc(seedIn.ActualStockCellsPerML))
	st.targetCellsDr.Set(formatFloatClean(seedIn.TargetCellsPerWell))
	st.volPerWellDr.Set(formatFloatClean(seedIn.VolumePerWellUL))
	st.overageDr.Set(formatFloatCleanZero(seedIn.OveragePct))
	if seedIn.TargetWellCount > 0 {
		st.manualCountDr.Set(strconv.Itoa(seedIn.TargetWellCount))
	}
	st.explicitWellsDraft.Set(formatWellCSV(st.TargetRef.ExplicitWells))
	bumpRev(st.bindingRev)
	bumpRev(st.Rev)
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

func formatFloatCleanZero(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	if math.Abs(v) < 1e-12 {
		return "0"
	}
	if math.Abs(v) >= 1 {
		s := strconv.FormatFloat(v, 'f', 4, 64)
		s = strings.TrimRight(s, "0")
		return strings.TrimRight(s, ".")
	}
	return strconv.FormatFloat(v, 'g', 4, 64)
}

func formatPositiveIntOrBlank(v int) string {
	if v <= 0 {
		return ""
	}
	return strconv.Itoa(v)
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
		if err != nil || v < 0 {
			return nil, false
		}
		out = append(out, v)
	}
	return out, true
}

func (st *CellSeedingBlockState) effectiveSourceMode() string {
	hasRef := strings.TrimSpace(st.TargetRef.ContainerID) != ""
	return normalizeCalcSourceMode(st.SourceMode, hasRef, st.SeedingInput.TargetWellCount)
}

func (st *CellSeedingBlockState) validationError() string {
	for _, msg := range []string{st.ValidationErr, st.manualParseErr, st.explicitParseErr, st.countParseErr, st.deadParseErr, st.dilutParseErr, st.paramParseErr} {
		if strings.TrimSpace(msg) != "" {
			return msg
		}
	}
	return ""
}

// Evaluate runs the authoritative Core computation for the current state,
// resolving TargetWellCount strictly from explicit container binding or manual count.
func (st *CellSeedingBlockState) Evaluate() (scimath.CellCountResult, scimath.CellSeedingResult, int, string) {
	if st == nil {
		return scimath.CellCountResult{}, scimath.CellSeedingResult{}, 0, ""
	}
	targetCount := st.SeedingInput.TargetWellCount
	var targetErr string
	mode := st.effectiveSourceMode()

	if mode == "manual" {
		if targetCount <= 0 {
			targetErr = "独立手动模式需要大于 0 的目标孔数"
		}
	} else {
		if st.OpContext != nil {
			if strings.TrimSpace(st.TargetRef.ContainerID) == "" && strings.TrimSpace(st.TargetRef.OperationID) == "" {
				targetErr = "未绑定目标孔板：请选择关联容器或切换为独立手动模式"
			} else {
				ref := st.TargetRef
				if ref.Scope == "" {
					ref.Scope = asterdoc.ScopeCellSeededWells
				}
				ws, err := asterdoc.ResolveOperationTargetInContext(*st.OpContext, ref)
				if err != nil {
					targetErr = err.Error()
				} else if len(ws) == 0 {
					targetErr = "关联孔板中无符合目标作用域的孔位（0 孔）"
				} else {
					targetCount = len(ws)
				}
			}
		} else if st.ResolveWells != nil && st.TargetRef.Scope != "" {
			ws, err := asterdoc.ResolveOperationTargetWells(st.ResolveWells(), st.TargetRef)
			if err != nil {
				targetErr = err.Error()
			} else if len(ws) == 0 {
				targetErr = "关联孔板中无符合目标作用域的孔位（0 孔）"
			} else {
				targetCount = len(ws)
			}
		} else if strings.TrimSpace(st.TargetRef.ContainerID) == "" && targetCount <= 0 {
			targetErr = "未绑定目标孔板或有效目标孔数"
		}
	}

	if vErr := st.validationError(); vErr != "" {
		if targetErr == "" || st.explicitParseErr != "" || st.manualParseErr != "" {
			targetErr = vErr
		}
		return scimath.CellCountResult{}, scimath.CellSeedingResult{
			Readiness: scimath.OpReadinessInvalidInput,
			ErrorMsg:  targetErr,
		}, targetCount, targetErr
	}
	if targetErr != "" {
		return scimath.CellCountResult{}, scimath.CellSeedingResult{
			Readiness: scimath.OpReadinessInvalidInput,
			ErrorMsg:  targetErr,
		}, 0, targetErr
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
	st.countParseErr = ""
	st.deadParseErr = ""
	if dilution <= 0 {
		st.CountInput.DilutionFactor = dilution
		st.dilutParseErr = "稀释倍数必须大于 0"
	} else {
		st.CountInput.DilutionFactor = dilution
		st.dilutParseErr = ""
	}
	st.ensureDrafts()
	st.squareDraft.Set(formatIntSlice(st.CountInput.SquareCounts))
	st.deadDraft.Set(formatIntSlice(st.CountInput.DeadCounts))
	st.dilutDraft.Set(formatFloatClean(st.CountInput.DilutionFactor))
	bumpRev(st.Rev)
	if st.OnChange != nil {
		st.OnChange()
	}
}

// RenderCellSeedingContent renders the SC-14 body cleanly inside an existing card shell.
func RenderCellSeedingContent(tok tokens.Tokens, st *CellSeedingBlockState, mobile bool) {
	if st == nil {
		return
	}
	st.ensureDrafts()
	if st.Compact {
		renderCellSeedingCompact(tok, st, mobile)
		return
	}
	isCompact := func() bool {
		if st.Rev != nil {
			_ = st.Rev.Get()
		}
		d := normalizeDensityTier(st.Density)
		return d == "micro" || d == "small"
	}
	ui.Show(isCompact,
		func() {
			wave1Show(st.Rev, func() {
				renderCellSeedingInner(tok, st, mobile)
			})
		},
		func() {
			renderCellSeedingInner(tok, st, mobile)
		},
	)
}

func cellSeedingConcSource(st *CellSeedingBlockState, countRes scimath.CellCountResult) (float64, string, bool) {
	if st != nil && st.SeedingInput.ActualStockCellsPerML != nil && *st.SeedingInput.ActualStockCellsPerML > 0 {
		return *st.SeedingInput.ActualStockCellsPerML, "直接录入", true
	}
	if countRes.HasCount && countRes.ViableCellsPerML > 0 {
		return countRes.ViableCellsPerML, "血球计数测算", true
	}
	return 0, "", false
}

func cellSeedingGeoBar(tok tokens.Tokens, st *CellSeedingBlockState, sRes scimath.CellSeedingResult, height, width float32) ui.Element {
	stockFrac := float32(0)
	mediaFrac := float32(0)
	if sRes.TotalSuspensionUL > 0 && sRes.StockSuspensionUL != nil && sRes.MediaVolumeUL != nil {
		stockFrac = float32(*sRes.StockSuspensionUL / sRes.TotalSuspensionUL)
		mediaFrac = float32(*sRes.MediaVolumeUL / sRes.TotalSuspensionUL)
	}
	opts := []geo.RatioOption{
		geo.WithRatioHeight(height),
		geo.WithRatioLabel("细胞悬液与培养基配比"),
	}
	if width > 0 {
		opts = append(opts, geo.WithRatioWidth(width))
	}
	if st.SeedingInput.OveragePct > 0 {
		opts = append(opts, geo.WithOverfill(float32(st.SeedingInput.OveragePct/100.0)))
	}
	return geo.RatioBar(tok, []geo.RatioSegment{
		{Fraction: stockFrac, Color: tok.InfoText, Label: "细胞悬液"},
		{Fraction: mediaFrac, Color: tok.TextMuted.Alpha(0.25), Label: "培养基"},
	}, opts...)
}

func cellSeedingStatusLabel(tok tokens.Tokens, readiness scimath.OpReadiness, label string) {
	state := geo.StatusDraft
	fg := tok.TextMuted
	switch readiness {
	case scimath.OpReadinessReady:
		state = geo.StatusDone
		fg = tok.Success
	case scimath.OpReadinessDraftWaitingCount:
		state = geo.StatusDraft
		fg = tok.TextMuted
	default:
		state = geo.StatusDanger
		fg = tok.DangerText
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
		opts := []geo.StatusOption{geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel(label)}
		if state == geo.StatusDone {
			opts = append(opts, geo.WithSignalDone())
		}
		geo.StatusGlyph(tok, state, opts...)
		ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
	})
}

func renderCellSeedingCompact(tok tokens.Tokens, st *CellSeedingBlockState, mobile bool) {
	headerFn := func() compactZoomHeader {
		title := strings.TrimSpace(st.Title)
		if title == "" {
			title = "细胞计数与接种"
		}
		countRes, seedRes, targetWells, targetErr := st.Evaluate()
		_, _, hasLiveConc := cellSeedingConcSource(st, countRes)
		badgeLabel, badgeTone := "待实测计数", "draft"
		if targetErr != "" {
			badgeLabel, badgeTone = "参数有误", "danger"
		} else if hasLiveConc {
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
		}
		sub := ""
		if targetWells > 0 {
			if mobile {
				volStr := formatVolumeSmart(st.SeedingInput.VolumePerWellUL)
				if st.SeedingInput.VolumePerWellUL < 1000 && st.SeedingInput.VolumePerWellUL == float64(int(st.SeedingInput.VolumePerWellUL)) {
					volStr = fmt.Sprintf("%.0f µL", st.SeedingInput.VolumePerWellUL)
				}
				sub = fmt.Sprintf("%d 孔 · %s/孔 · %s · +%.0f%%",
					targetWells,
					formatFloatComma(st.SeedingInput.TargetCellsPerWell),
					volStr,
					st.SeedingInput.OveragePct,
				)
			} else {
				sub = fmt.Sprintf("%d 孔 · %s cells/孔 · %s/孔 · %.0f%% 余量",
					targetWells,
					formatFloatComma(st.SeedingInput.TargetCellsPerWell),
					formatVolumeSmart(st.SeedingInput.VolumePerWellUL),
					st.SeedingInput.OveragePct,
				)
			}
		}
		return compactZoomHeader{
			Title:               title,
			Subtitle:            sub,
			BadgeLabel:          badgeLabel,
			BadgeTone:           badgeTone,
			IDTag:               st.ID,
			HideHeaderToggle:    st.HideHeaderToggle,
			ReplaceCompactBadge: st.ReplaceCompactBadge,
			CompactHeaderExtra:  st.CompactHeaderExtra,
		}
	}

	renderCompactZoomBody(
		tok,
		"sc14-compact:"+st.ID,
		st.Rev,
		headerFn,
		st.Expanded,
		st.ReadOnly,
		func() bool { return st.DebugMode },
		func() {
			wave1Show(st.Rev, func() {
				cRes, sRes, _, errNow := st.Evaluate()
				conc, srcTag, hasConc := cellSeedingConcSource(st, cRes)
				if errNow != "" {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.DangerBg),
						s.BorderWidth(0),
					).Children(func() {
						ui.Text(errNow).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
					})
					return
				}

				if !hasConc || sRes.Readiness == scimath.OpReadinessDraftWaitingCount {
					// State A: strictly no fabricated stock/media volumes
					renderCompactMetricItems(tok, mobile,
						compactMetricItem{Label: "原细胞悬液", Value: "待计算", Emphasize: false},
						compactMetricItem{Label: "培养基", Value: "待计算", Emphasize: false},
						compactMetricItem{Label: "总需求细胞", Value: formatFloatComma(sRes.TotalCellsNeeded), Emphasize: false},
						compactMetricItem{Label: "总混悬液", Value: formatVolumeSmart(sRes.TotalSuspensionUL), Emphasize: false},
					)
					geo.RatioBar(tok, nil, geo.WithRatioHeight(float32(tok.Spacing8)*0.75), geo.WithRatioLabel("等待细胞计数"))
					ui.Text("等待活细胞浓度或血球计数结果").Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					)
					return
				}

				// State B: valid direct live concentration or hemocytometer reading
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text(formatConcScientific(conc)).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Semibold),
						s.FontFeatures("tnum"),
						s.TextColor(tok.Text),
					)
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel(srcTag))
						ui.Text(srcTag).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
					})
					if cRes.ViabilityPct != nil && srcTag == "血球计数测算" {
						ui.Text(fmt.Sprintf("活率 %.1f%%", *cRes.ViabilityPct)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
						)
					}
				})

				if sRes.Readiness != scimath.OpReadinessReady || sRes.StockSuspensionUL == nil || sRes.MediaVolumeUL == nil {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.DangerBg),
						s.BorderWidth(0),
					).Children(func() {
						ui.Text(sRes.ErrorMsg).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
					})
					return
				}

				cellSeedingGeoBar(tok, st, sRes, float32(tok.Spacing8)*0.75, 0)
				renderCompactMetricItems(tok, mobile,
					compactMetricItem{Label: "原细胞悬液", Value: formatVolumeSmart(*sRes.StockSuspensionUL), Emphasize: true},
					compactMetricItem{Label: "培养基", Value: formatVolumeSmart(*sRes.MediaVolumeUL), Emphasize: false},
					compactMetricItem{Label: "总混悬液", Value: formatVolumeSmart(sRes.TotalSuspensionUL), Emphasize: false},
				)
				if sRes.MicroPipetteWarn && len(sRes.Warnings) > 0 {
					ui.Text("微量移液提醒：" + sRes.Warnings[0]).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
				}
			})
		},
		func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("活细胞浓度 (cells/mL)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				wave1CompactInput("seed-conc:"+st.ID, st.stockConcDraft, "留空则按血球计数", 110, tok, func(raw string) {
					trimmed := strings.TrimSpace(raw)
					if trimmed == "" {
						st.paramParseErr = ""
						st.SeedingInput.ActualStockCellsPerML = nil
						bumpRev(st.Rev)
						if st.OnChange != nil {
							st.OnChange()
						}
						return
					}
					v, err := strconv.ParseFloat(trimmed, 64)
					if err != nil || v <= 0 {
						st.paramParseErr = "实测原液浓度必须大于 0"
						bumpRev(st.Rev)
						return
					}
					st.paramParseErr = ""
					st.SeedingInput.ActualStockCellsPerML = &v
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("各大格活细胞").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				wave1CompactInput("seed-compact-sq:"+st.ID, st.squareDraft, "如 75, 76, 74, 75", 0, tok, func(raw string) {
					sq, ok := parseIntCSV(raw)
					if !ok {
						st.countParseErr = "活细胞计数字段必须为非负整数"
						bumpRev(st.Rev)
						return
					}
					st.countParseErr = ""
					st.CountInput.SquareCounts = sq
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				})
				ui.Text("稀释倍数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				wave1CompactInput("seed-compact-dil:"+st.ID, st.dilutDraft, "1", 52, tok, func(raw string) {
					df, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
					if err != nil || df <= 0 {
						st.dilutParseErr = "稀释倍数必须大于 0"
						bumpRev(st.Rev)
						return
					}
					st.dilutParseErr = ""
					st.CountInput.DilutionFactor = df
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("每孔细胞").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				wave1CompactInput("seed-compact-target:"+st.ID, st.targetCellsDr, "5000", 72, tok, func(raw string) {
					v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
					if err != nil || v <= 0 {
						st.paramParseErr = "每孔目标细胞数必须大于 0"
						bumpRev(st.Rev)
						return
					}
					st.paramParseErr = ""
					st.SeedingInput.TargetCellsPerWell = v
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				})
				ui.Text("单孔体积(µL)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				wave1CompactInput("seed-compact-vol:"+st.ID, st.volPerWellDr, "100", 58, tok, func(raw string) {
					v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
					if err != nil || v <= 0 {
						st.paramParseErr = "单孔接种体积必须大于 0"
						bumpRev(st.Rev)
						return
					}
					st.paramParseErr = ""
					st.SeedingInput.VolumePerWellUL = v
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				})
				ui.Text("余量(%)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				wave1CompactInput("seed-compact-overage:"+st.ID, st.overageDr, "10", 48, tok, func(raw string) {
					v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
					if err != nil || v < 0 {
						st.paramParseErr = "配制余量百分比不能为负"
						bumpRev(st.Rev)
						return
					}
					st.paramParseErr = ""
					st.SeedingInput.OveragePct = v
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				})
				if st.effectiveSourceMode() == "manual" {
					ui.Text("孔数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					wave1CompactInput("seed-compact-wells:"+st.ID, st.manualCountDr, "12", 52, tok, func(raw string) {
						n, ok := parseStrictPositiveInt(raw)
						if !ok {
							st.manualParseErr = "目标孔数必须为大于 0 的整数"
							st.SeedingInput.TargetWellCount = 0
							bumpRev(st.Rev)
							return
						}
						st.manualParseErr = ""
						st.SeedingInput.TargetWellCount = n
						bumpRev(st.Rev)
						if st.OnChange != nil {
							st.OnChange()
						}
					})
				}
			})
			_ = mobile
		},
		st.CompactFooter,
	)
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
	st.ensureDrafts()
	density := normalizeDensityTier(st.Density)
	countRes, seedRes, targetWells, targetErr := st.Evaluate()
	title := stripDebugTags(strings.TrimSpace(st.Title), st.DebugMode)
	if title == "" {
		title = "细胞计数与接种"
	}

	badgeLabel := "待实测计数"
	switch seedRes.Readiness {
	case scimath.OpReadinessReady:
		badgeLabel = "可执行"
	case scimath.OpReadinessInvalidTooDilute:
		badgeLabel = "浓度不足"
	case scimath.OpReadinessInvalidInsufficientStock:
		badgeLabel = "母液余量不足"
	case scimath.OpReadinessInvalidInput:
		badgeLabel = "参数有误"
	}

	if density == "micro" {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			cellSeedingStatusLabel(tok, seedRes.Readiness, badgeLabel)
			if targetErr != "" {
				ui.Text(targetErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
				return
			}
			concStr := "待计数"
			if countRes.HasCount {
				concStr = formatConcScientific(countRes.ViableCellsPerML)
			}
			planStr := fmt.Sprintf("%d 孔 · 需 %s 细胞", targetWells, formatFloatComma(seedRes.TotalCellsNeeded))
			if seedRes.StockSuspensionUL != nil && seedRes.MediaVolumeUL != nil {
				planStr = fmt.Sprintf("%s + %s = %s",
					formatVolumeSmart(*seedRes.StockSuspensionUL),
					formatVolumeSmart(*seedRes.MediaVolumeUL),
					formatVolumeSmart(seedRes.TotalSuspensionUL),
				)
			}
			ui.Text(concStr+" · "+planStr).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
			)
		})
		return
	}

	wave1Show(st.Rev, func() {
		_, seedResNow, targetWellsNow, targetErrNow := st.Evaluate()
		badgeLbl := "待实测计数"
		switch seedResNow.Readiness {
		case scimath.OpReadinessReady:
			badgeLbl = "可执行"
		case scimath.OpReadinessInvalidTooDilute:
			badgeLbl = "浓度不足"
		case scimath.OpReadinessInvalidInsufficientStock:
			badgeLbl = "母液余量不足"
		case scimath.OpReadinessInvalidInput:
			badgeLbl = "参数有误"
		}
		curSrcMode := st.effectiveSourceMode()
		metaStr := ""
		if targetErrNow == "" && targetWellsNow > 0 {
			srcTag := "关联孔板"
			if curSrcMode == "manual" {
				srcTag = "手动孔数"
			} else if st.TargetRef.ContainerID != "" {
				for _, opt := range st.ContainerOptions {
					if opt.ID == st.TargetRef.ContainerID && opt.Title != "" {
						srcTag = opt.Title
						break
					}
				}
			}
			metaStr = fmt.Sprintf("%s · %d 孔 · %.0f%% 余量", srcTag, targetWellsNow, st.SeedingInput.OveragePct)
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			if !st.Embedded {
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			}
			cellSeedingStatusLabel(tok, seedResNow.Readiness, badgeLbl)
			ui.Spacer()
			if metaStr != "" {
				ui.Text(metaStr).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			}
		})
	})

	if density == "small" {
		if targetErr != "" {
			ui.Text("目标或参数异常："+targetErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			if countRes.HasCount {
				ui.Text(formatConcScientific(countRes.ViableCellsPerML)).Style(
					s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text),
				)
			}
			if seedRes.StockSuspensionUL != nil && seedRes.MediaVolumeUL != nil {
				ui.Text(fmt.Sprintf("悬液 %s + 培养基 %s = %s",
					formatVolumeSmart(*seedRes.StockSuspensionUL),
					formatVolumeSmart(*seedRes.MediaVolumeUL),
					formatVolumeSmart(seedRes.TotalSuspensionUL),
				)).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Accent))
			} else {
				ui.Text(fmt.Sprintf("总需求 %s 细胞 · %s", formatFloatComma(seedRes.TotalCellsNeeded), formatVolumeSmart(seedRes.TotalSuspensionUL))).
					Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			}
		})
		return
	}

	if !st.ReadOnly {
		wave1Show(st.bindingRev, func() {
			renderCalcBindingBar(
				tok,
				"seed:"+st.ID,
				st.effectiveSourceMode(),
				&st.TargetRef,
				st.ContainerOptions,
				st.GroupOptions,
				st.manualCountDr,
				st.explicitWellsDraft,
				func(nextMode string) {
					st.SourceMode = nextMode
					st.manualParseErr = ""
					st.explicitParseErr = ""
					if nextMode == "bound" && st.TargetRef.Scope == "" {
						st.TargetRef.Scope = asterdoc.ScopeCellSeededWells
					}
					if nextMode == "bound" && st.TargetRef.ContainerID == "" && len(st.ContainerOptions) > 0 {
						st.TargetRef.ContainerID = st.ContainerOptions[0].ID
					}
					bumpRev(st.bindingRev)
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				},
				func(cid string) {
					st.SourceMode = "bound"
					st.TargetRef.ContainerID = cid
					if st.TargetRef.Scope == "" {
						st.TargetRef.Scope = asterdoc.ScopeCellSeededWells
					}
					bumpRev(st.bindingRev)
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				},
				func(scope asterdoc.OperationTargetScope) {
					st.TargetRef.Scope = scope
					if scope != asterdoc.ScopeExplicitSelection {
						st.explicitParseErr = ""
					}
					bumpRev(st.bindingRev)
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				},
				func(gid string) {
					var next []string
					removed := false
					for _, cur := range st.TargetRef.GroupIDs {
						if cur == gid {
							removed = true
							continue
						}
						next = append(next, cur)
					}
					if !removed {
						next = append(next, gid)
					}
					st.TargetRef.GroupIDs = next
					bumpRev(st.bindingRev)
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				},
				func(raw string) {
					ws, ok := parseWellCSV(raw)
					if !ok {
						st.explicitParseErr = "目标孔位格式无效（例如 B2, B3, C4）"
						st.TargetRef.ExplicitWells = nil
						bumpRev(st.Rev)
						return
					}
					st.explicitParseErr = ""
					st.TargetRef.ExplicitWells = ws
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				},
				func(raw string) {
					n, ok := parseStrictPositiveInt(raw)
					if !ok {
						st.manualParseErr = "目标孔数必须为大于 0 的整数"
						st.SeedingInput.TargetWellCount = 0
						bumpRev(st.Rev)
						return
					}
					st.manualParseErr = ""
					st.SeedingInput.TargetWellCount = n
					bumpRev(st.Rev)
					if st.OnChange != nil {
						st.OnChange()
					}
				},
				st.ReadOnly,
			)
		})
	}

	wave1Show(st.Rev, func() {
		_, _, _, errNow := st.Evaluate()
		if errNow != "" {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.DangerBg),
				s.BorderWidth(0),
			).Children(func() {
				ui.Text("参数或目标孔位异常：" + errNow).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
			})
		}
	})

	wrapZone := func(body func()) {
		if st.Embedded {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(body)
			return
		}
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
			s.Background(tok.RecessedWell),
			s.BorderWidth(0),
			s.Gap(float32(tok.Spacing8)),
		).Children(body)
	}

	zoneCount := func() {
		wrapZone(func() {
			ui.Text("实测计数").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))

			if !st.ReadOnly {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("各大格活细胞").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					wave1CompactInput("seed-sq:"+st.ID, st.squareDraft, "如 75, 76, 74, 75", 0, tok, func(raw string) {
						sq, ok := parseIntCSV(raw)
						if !ok {
							st.countParseErr = "活细胞计数字段必须为非负整数"
							bumpRev(st.Rev)
							return
						}
						st.countParseErr = ""
						st.CountInput.SquareCounts = sq
						bumpRev(st.Rev)
						if st.OnChange != nil {
							st.OnChange()
						}
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("死细胞(可选)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					wave1CompactInput("seed-dead:"+st.ID, st.deadDraft, "留空为未测", 0, tok, func(raw string) {
						dc, ok := parseIntCSV(raw)
						if !ok {
							st.deadParseErr = "死细胞计数字段必须为非负整数"
							bumpRev(st.Rev)
							return
						}
						st.deadParseErr = ""
						st.CountInput.DeadCounts = dc
						bumpRev(st.Rev)
						if st.OnChange != nil {
							st.OnChange()
						}
					})
					ui.Text("稀释倍数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					wave1CompactInput("seed-dil:"+st.ID, st.dilutDraft, "1", 52, tok, func(raw string) {
						df, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
						if err != nil || df <= 0 {
							st.dilutParseErr = "稀释倍数必须大于 0"
							bumpRev(st.Rev)
							return
						}
						st.dilutParseErr = ""
						st.CountInput.DilutionFactor = df
						bumpRev(st.Rev)
						if st.OnChange != nil {
							st.OnChange()
						}
					})
				})
			}

			wave1Show(st.Rev, func() {
				if st.validationError() != "" {
					return
				}
				cRes, _, _, _ := st.Evaluate()
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
					conc, srcTag, hasConc := cellSeedingConcSource(st, cRes)
					if !hasConc {
						msg := "等待活细胞浓度或血球计数结果"
						if len(cRes.Warnings) > 0 && len(st.CountInput.SquareCounts) > 0 {
							msg = strings.Join(cRes.Warnings, "；")
						}
						ui.Text(msg).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					} else {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(formatConcScientific(conc)).Style(
								s.FontSize(float32(tok.TextBody)),
								s.FontWeight(s.Bold),
								s.FontFeatures("tnum"),
								s.TextColor(tok.Text),
							)
							ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel(srcTag))
						ui.Text(srcTag).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
					})
						})
						if cRes.HasCount {
							viabText := "活率：未测死细胞"
							if cRes.ViabilityPct != nil {
								viabText = fmt.Sprintf("活率 %.1f%%", *cRes.ViabilityPct)
							} else if len(st.CountInput.DeadCounts) > 0 {
								viabText = "活率：无有效细胞"
							}
							totalText := "总密度：未测"
							if cRes.TotalCellsPerML != nil {
								totalText = "总密度 " + formatConcScientific(*cRes.TotalCellsPerML)
							}
							ui.Text(viabText+" · "+totalText).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
							if cRes.LowViabilityWarn {
								ui.Text("提示：活率低于设定警戒阈值").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
							}
						}
					}
				})
			})
		})
	}

	zonePlan := func() {
		wrapZone(func() {
			ui.Text("接种配液").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
			if !st.ReadOnly {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("每孔细胞").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					wave1CompactInput("seed-target:"+st.ID, st.targetCellsDr, "5000", 72, tok, func(raw string) {
						v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
						if err != nil || v <= 0 {
							st.paramParseErr = "每孔目标细胞数必须大于 0"
							bumpRev(st.Rev)
							return
						}
						st.paramParseErr = ""
						st.SeedingInput.TargetCellsPerWell = v
						bumpRev(st.Rev)
						if st.OnChange != nil {
							st.OnChange()
						}
					})
					ui.Text("单孔体积(µL)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					wave1CompactInput("seed-vol:"+st.ID, st.volPerWellDr, "100", 58, tok, func(raw string) {
						v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
						if err != nil || v <= 0 {
							st.paramParseErr = "单孔接种体积必须大于 0"
							bumpRev(st.Rev)
							return
						}
						st.paramParseErr = ""
						st.SeedingInput.VolumePerWellUL = v
						bumpRev(st.Rev)
						if st.OnChange != nil {
							st.OnChange()
						}
					})
					ui.Text("余量(%)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					wave1CompactInput("seed-overage:"+st.ID, st.overageDr, "10", 48, tok, func(raw string) {
						v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
						if err != nil || v < 0 {
							st.paramParseErr = "配制余量百分比不能为负"
							bumpRev(st.Rev)
							return
						}
						st.paramParseErr = ""
						st.SeedingInput.OveragePct = v
						bumpRev(st.Rev)
						if st.OnChange != nil {
							st.OnChange()
						}
					})
				})
			} else {
				ui.Text(fmt.Sprintf("每孔 %s 细胞 · %s/孔",
					formatFloatComma(st.SeedingInput.TargetCellsPerWell),
					formatVolumeSmart(st.SeedingInput.VolumePerWellUL),
				)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			}

			wave1Show(st.Rev, func() {
				_, sRes, _, errNow := st.Evaluate()
				if errNow != "" {
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
					if sRes.TotalCellsNeeded > 0 {
						ui.Text(fmt.Sprintf("需细胞 %s 个 · 总混悬液 %s",
							formatFloatComma(sRes.TotalCellsNeeded),
							formatVolumeSmart(sRes.TotalSuspensionUL),
						)).Style(
							s.FontSize(float32(tok.TextData)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
					}

					switch sRes.Readiness {
					case scimath.OpReadinessReady:
						if sRes.StockSuspensionUL != nil && sRes.MediaVolumeUL != nil {
							cellSeedingGeoBar(tok, st, sRes, float32(tok.Spacing8), 0)
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Baseline), s.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text(formatVolumeSmart(*sRes.StockSuspensionUL)+" 细胞悬液").ContentTransition(motion.NumericRoll()).Style(
									s.FontSize(float32(tok.TextBody)),
									s.FontWeight(s.Bold),
									s.FontFeatures("tnum"),
									s.TextColor(tok.InfoText),
								)
								ui.Text("+").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.TextMuted))
								ui.Text(formatVolumeSmart(*sRes.MediaVolumeUL)+" 培养基").ContentTransition(motion.NumericRoll()).Style(
									s.FontSize(float32(tok.TextBody)),
									s.FontWeight(s.Bold),
									s.FontFeatures("tnum"),
									s.TextColor(tok.Text),
								)
								ui.Text("=").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.TextMuted))
								ui.Text(formatVolumeSmart(sRes.TotalSuspensionUL)).ContentTransition(motion.NumericRoll()).Style(
									s.FontSize(float32(tok.TextBody)),
									s.FontWeight(s.Bold),
									s.FontFeatures("tnum"),
									s.TextColor(tok.Text),
								)
							})
						}
						if normalizeDensityTier(st.Density) == "large" {
							ui.Text("C₁V₁ = C₂V₂ · V_悬液 = N_总细胞 / C_活细胞").Style(
								s.FontSize(float32(tok.TextMeta)),
								s.TextColor(tok.TextMuted),
							)
						}
						if sRes.MicroPipetteWarn && len(sRes.Warnings) > 0 {
							ui.Text("微量移液提醒：" + sRes.Warnings[0]).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
						}
					case scimath.OpReadinessDraftWaitingCount:
						ui.Text("原细胞悬液 待计算 · 培养基 待计算").Style(
							s.FontSize(float32(tok.TextData)),
							s.FontWeight(s.Semibold),
							s.TextColor(tok.TextMuted),
						)
						ui.Text("等待活细胞浓度或血球计数结果").Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
						)
					default:
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.DangerBg),
							s.BorderWidth(0),
						).Children(func() {
							ui.Text(sRes.ErrorMsg).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
						})
					}
				})
			})
		})
	}

	if mobile {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			zoneCount()
			if st.Embedded {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			}
			zonePlan()
		})
	} else {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(zoneCount)
			if st.Embedded {
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(tok.HairlineDivider), s.NoShrink(true))
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(zonePlan)
		})
	}
}
