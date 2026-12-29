package vizui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RatioPrepBlockState holds SC-11 simple_dilution configuration live-evaluated via
// scimath.ComputeRatioDilution and bound to an explicit container/operation or manual count.
type RatioPrepBlockState struct {
	ID               string
	Title            string
	Embedded         bool
	Density          string // "micro" | "small" | "medium" | "large"
	SourceMode       string // "bound" | "manual"
	ContainerOptions []ContainerBindingOption
	GroupOptions     []GroupBindingOption
	ValidationErr    string

	StockLabel   string
	DiluentLabel string
	TotalLabel   string
	Input        scimath.RatioDilutionInput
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
	Rev           *ui.Signal[uint64]
	OnChange      func()

	bindingRev         *ui.Signal[uint64]
	ratioDenomDraft    *ui.Signal[string]
	volTargetDraft     *ui.Signal[string]
	overageDraft       *ui.Signal[string]
	manualCountDraft   *ui.Signal[string]
	explicitWellsDraft *ui.Signal[string]
	focusedKey         string
	ratioParseErr      string
	volParseErr        string
	overageParseErr    string
	paramParseErr      string
	manualParseErr     string
	explicitParseErr   string
	interactCtrl       *interact.SessionController
	overfillSig        *ui.Signal[float64]
}

func NewRatioPrepBlockState(title, stockLabel, diluentLabel string, in scimath.RatioDilutionInput) *RatioPrepBlockState {
	if strings.TrimSpace(title) == "" {
		title = "工作液配制"
	}
	if strings.TrimSpace(stockLabel) == "" {
		stockLabel = "母液"
	}
	if strings.TrimSpace(diluentLabel) == "" {
		diluentLabel = "稀释液"
	}
	return &RatioPrepBlockState{
		Title:              title,
		Density:            "medium",
		StockLabel:         stockLabel,
		DiluentLabel:       diluentLabel,
		TotalLabel:         "工作液",
		Input:              in,
		Expanded:           ui.NewSignal(false),
		Rev:                ui.NewSignal(uint64(1)),
		bindingRev:         ui.NewSignal(uint64(1)),
		ratioDenomDraft:    ui.NewSignal(formatFloatCleanZero(in.RatioDenom)),
		volTargetDraft:     ui.NewSignal(formatFloatCleanZero(in.VolumePerTargetUL)),
		overageDraft:       ui.NewSignal(formatFloatCleanZero(in.OveragePct)),
		manualCountDraft:   ui.NewSignal(formatPositiveIntOrBlank(in.TargetCount)),
		explicitWellsDraft: ui.NewSignal(""),
	}
}

func (st *RatioPrepBlockState) ensureDrafts() {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.Expanded == nil {
		st.Expanded = ui.NewSignal(false)
	}
	if st.bindingRev == nil {
		st.bindingRev = ui.NewSignal(uint64(1))
	}
	if st.ratioDenomDraft == nil {
		st.ratioDenomDraft = ui.NewSignal(formatFloatCleanZero(st.Input.RatioDenom))
	}
	if st.volTargetDraft == nil {
		st.volTargetDraft = ui.NewSignal(formatFloatCleanZero(st.Input.VolumePerTargetUL))
	}
	if st.overageDraft == nil {
		st.overageDraft = ui.NewSignal(formatFloatCleanZero(st.Input.OveragePct))
	}
	if st.manualCountDraft == nil {
		st.manualCountDraft = ui.NewSignal(formatPositiveIntOrBlank(st.Input.TargetCount))
	}
	if st.explicitWellsDraft == nil {
		st.explicitWellsDraft = ui.NewSignal(formatWellCSV(st.TargetRef.ExplicitWells))
	}
	ensureInteractCtrl(&st.interactCtrl)
	if st.overfillSig == nil {
		st.overfillSig = ui.NewSignal(st.Input.OveragePct)
	}
}

func (st *RatioPrepBlockState) setFocusedKey(key string, focused bool) {
	if focused {
		st.focusedKey = key
	} else if st.focusedKey == key {
		st.focusedKey = ""
	}
}

func (st *RatioPrepBlockState) isAnyFocused(keys ...string) bool {
	if st.focusedKey == "" {
		return false
	}
	for _, k := range keys {
		if st.focusedKey == k {
			return true
		}
	}
	return false
}

// SyncFromExternal updates drafts when external edits (Undo/Redo, YAML edits) occur.
// Actively focused inputs and unresolved parse errors on unchanged fields are never clobbered by self-echoes.
func (st *RatioPrepBlockState) SyncFromExternal(in scimath.RatioDilutionInput) {
	if st == nil {
		return
	}
	prev := st.Input
	st.Input = in
	st.paramParseErr = ""
	st.ensureDrafts()
	if prev.RatioDenom != in.RatioDenom || st.ratioParseErr == "" {
		st.ratioParseErr = ""
		if !st.isAnyFocused("ratio-denom:"+st.ID, "ratio-compact-denom:"+st.ID) {
			st.ratioDenomDraft.Set(formatFloatCleanZero(in.RatioDenom))
		}
	}
	if prev.VolumePerTargetUL != in.VolumePerTargetUL || st.volParseErr == "" {
		st.volParseErr = ""
		if !st.isAnyFocused("ratio-vol:"+st.ID, "ratio-compact-vol:"+st.ID) {
			st.volTargetDraft.Set(formatFloatCleanZero(in.VolumePerTargetUL))
		}
	}
	if prev.OveragePct != in.OveragePct || st.overageParseErr == "" {
		st.overageParseErr = ""
		if !st.isAnyFocused("ratio-compact-overage:" + st.ID) {
			st.overageDraft.Set(formatFloatCleanZero(in.OveragePct))
		}
	}
	st.overfillSig.Set(in.OveragePct)
	if prev.TargetCount != in.TargetCount || st.manualParseErr == "" {
		st.manualParseErr = ""
		if in.TargetCount > 0 && !st.isAnyFocused("ratio:"+st.ID+":manual-wells", "ratio-compact-wells:"+st.ID) {
			st.manualCountDraft.Set(strconv.Itoa(in.TargetCount))
		}
	}
	if st.explicitParseErr == "" && !st.isAnyFocused("ratio:"+st.ID+":explicit-wells") {
		st.explicitWellsDraft.Set(formatWellCSV(st.TargetRef.ExplicitWells))
	}
	if !st.isAnyFocused("ratio:"+st.ID+":manual-wells", "ratio:"+st.ID+":explicit-wells") {
		bumpRev(st.bindingRev)
	}
	bumpRev(st.Rev)
}

func (st *RatioPrepBlockState) effectiveSourceMode() string {
	hasRef := strings.TrimSpace(st.TargetRef.ContainerID) != ""
	return normalizeCalcSourceMode(st.SourceMode, hasRef, st.Input.TargetCount)
}

func (st *RatioPrepBlockState) validationError() string {
	for _, msg := range []string{
		st.ValidationErr,
		st.manualParseErr,
		st.explicitParseErr,
		st.ratioParseErr,
		st.volParseErr,
		st.overageParseErr,
		st.paramParseErr,
	} {
		if strings.TrimSpace(msg) != "" {
			return msg
		}
	}
	return ""
}

func (st *RatioPrepBlockState) applyRatioDenom(raw string, commit bool) {
	val, ok := parseFiniteFloat(raw)
	if !ok || val <= 1 {
		changed := st.ratioParseErr != "稀释分母必须大于 1"
		st.ratioParseErr = "稀释分母必须大于 1"
		if ok {
			if st.Input.RatioDenom != val {
				changed = true
			}
			st.Input.RatioDenom = val
		}
		if changed {
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.ratioDenomDraft)
	}
	changed := st.ratioParseErr != "" || st.Input.RatioDenom != val
	st.ratioParseErr = ""
	st.Input.RatioDenom = val
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *RatioPrepBlockState) applyVolPerTarget(raw string, commit bool) {
	val, ok := parseFiniteFloat(raw)
	if !ok || val <= 0 {
		if st.volParseErr != "单孔用量必须大于 0" {
			st.volParseErr = "单孔用量必须大于 0"
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.volTargetDraft)
	}
	changed := st.volParseErr != "" || st.Input.VolumePerTargetUL != val
	st.volParseErr = ""
	st.Input.VolumePerTargetUL = val
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *RatioPrepBlockState) applyOverage(raw string, commit bool) {
	val, ok := parseFiniteFloat(raw)
	if !ok || val < 0 {
		if st.overageParseErr != "配制余量百分比不能为负" {
			st.overageParseErr = "配制余量百分比不能为负"
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.overageDraft)
	}
	changed := st.overageParseErr != "" || st.Input.OveragePct != val
	st.overageParseErr = ""
	st.Input.OveragePct = val
	if st.overfillSig != nil {
		st.overfillSig.Set(val)
	}
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *RatioPrepBlockState) applyManualCount(raw string, commit bool) {
	n, ok := parseStrictPositiveInt(raw)
	if !ok {
		changed := st.manualParseErr != "目标孔数必须为大于 0 的整数" || st.Input.TargetCount != 0
		st.manualParseErr = "目标孔数必须为大于 0 的整数"
		st.Input.TargetCount = 0
		if changed {
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.manualCountDraft)
	}
	changed := st.manualParseErr != "" || st.Input.TargetCount != n
	st.manualParseErr = ""
	st.Input.TargetCount = n
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *RatioPrepBlockState) applyExplicitWells(raw string) {
	ws, ok := parseWellCSV(raw)
	if !ok {
		changed := st.explicitParseErr != "目标孔位格式无效（例如 B2, B3, C4）" || len(st.TargetRef.ExplicitWells) != 0
		st.explicitParseErr = "目标孔位格式无效（例如 B2, B3, C4）"
		st.TargetRef.ExplicitWells = nil
		if changed {
			bumpRev(st.Rev)
		}
		return
	}
	changed := st.explicitParseErr != "" || !stringSlicesEqual(st.TargetRef.ExplicitWells, ws)
	st.explicitParseErr = ""
	st.TargetRef.ExplicitWells = ws
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

// Evaluate resolves bound plate wells strictly (or validates manual count) and runs scimath.ComputeRatioDilution.
func (st *RatioPrepBlockState) Evaluate() (scimath.RatioDilutionResult, int, string) {
	if st == nil {
		return scimath.RatioDilutionResult{}, 0, ""
	}
	in := st.Input
	if strings.TrimSpace(in.Mode) == "" {
		in.Mode = "simple_dilution"
	}
	var targetErr string
	mode := st.effectiveSourceMode()

	if mode == "manual" {
		if in.TargetCount <= 0 {
			targetErr = "独立手动模式需要大于 0 的目标孔数"
		}
	} else {
		if st.OpContext != nil {
			if strings.TrimSpace(st.TargetRef.ContainerID) == "" && strings.TrimSpace(st.TargetRef.OperationID) == "" {
				targetErr = "未绑定目标孔板：请选择关联容器或切换为独立手动模式"
			} else {
				ref := st.TargetRef
				if ref.Scope == "" {
					ref.Scope = asterdoc.ScopeAllOccupiedWells
				}
				ws, err := asterdoc.ResolveOperationTargetInContext(*st.OpContext, ref)
				if err != nil {
					targetErr = err.Error()
				} else if len(ws) == 0 {
					targetErr = "关联孔板中无符合目标作用域的孔位（0 孔）"
				} else {
					in.TargetCount = len(ws)
				}
			}
		} else if st.ResolveWells != nil && st.TargetRef.Scope != "" {
			ws, err := asterdoc.ResolveOperationTargetWells(st.ResolveWells(), st.TargetRef)
			if err != nil {
				targetErr = err.Error()
			} else if len(ws) == 0 {
				targetErr = "关联孔板中无符合目标作用域的孔位（0 孔）"
			} else {
				in.TargetCount = len(ws)
			}
		} else if strings.TrimSpace(st.TargetRef.ContainerID) == "" && in.TargetCount <= 0 {
			targetErr = "未绑定目标孔板或有效目标孔数"
		}
	}

	if vErr := st.validationError(); vErr != "" {
		if targetErr == "" || st.explicitParseErr != "" || st.manualParseErr != "" {
			targetErr = vErr
		}
		return scimath.RatioDilutionResult{Valid: false, ErrorMsg: targetErr}, in.TargetCount, targetErr
	}
	if targetErr != "" {
		return scimath.RatioDilutionResult{Valid: false, ErrorMsg: targetErr}, 0, targetErr
	}
	res := scimath.ComputeRatioDilution(in)
	if !res.Valid && res.ErrorMsg != "" {
		res.ErrorMsg = localizeRatioErrorZH(res.ErrorMsg)
	}
	return res, in.TargetCount, ""
}

func localizeRatioErrorZH(msg string) string {
	lower := strings.ToLower(strings.TrimSpace(msg))
	switch {
	case strings.Contains(lower, "denominator < 1"), strings.Contains(lower, "exceeds stock"):
		return "稀释分母须 ≥ 1（目标浓度不能高于母液浓度）"
	case strings.Contains(lower, "denominator must be > 0"):
		return "稀释分母须大于 0"
	case strings.Contains(lower, "volume_per_target") || strings.Contains(lower, "volume must be > 0"):
		return "单孔用量须大于 0"
	case strings.Contains(lower, "target_count") || strings.Contains(lower, "count must be > 0"):
		return "目标孔数须大于 0"
	case strings.Contains(lower, "overage"):
		return "余量百分比不能为负"
	default:
		return msg
	}
}

func ratioPrepGeoBar(tok tokens.Tokens, st *RatioPrepBlockState, rNow scimath.RatioDilutionResult, height, width float32) ui.Element {
	stockFrac := float32(0)
	dilFrac := float32(0)
	if rNow.TotalVolumeUL > 0 {
		stockFrac = float32(rNow.StockVolumeUL / rNow.TotalVolumeUL)
		dilFrac = float32(rNow.DiluentVolumeUL / rNow.TotalVolumeUL)
	}
	opts := []geo.RatioOption{
		geo.WithRatioHeight(height),
		geo.WithRatioLabel(fmt.Sprintf("%s 与 %s 配比", st.StockLabel, st.DiluentLabel)),
	}
	if width > 0 {
		opts = append(opts, geo.WithRatioWidth(width))
	}
	if st.Input.OveragePct > 0 {
		opts = append(opts, geo.WithOverfill(float32(st.Input.OveragePct/100.0)))
	}
	return geo.RatioBar(tok, []geo.RatioSegment{
		{Fraction: stockFrac, Color: tok.InfoText, Label: st.StockLabel},
		{Fraction: dilFrac, Color: tok.TextMuted.Alpha(0.25), Label: st.DiluentLabel},
	}, opts...)
}

func ratioPrepStatusLabel(tok tokens.Tokens, ratioText string, valid bool) {
	ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
		if valid {
			geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("配比有效"))
			ui.Text(ratioText).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
		} else {
			geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("配比无效"))
			ui.Text(ratioText).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.DangerText), s.SingleLine(true))
		}
	})
}

// RenderRatioPrepContent renders the SC-11 RatioBar + fused math cleanly inside an existing card shell.
func RenderRatioPrepContent(tok tokens.Tokens, st *RatioPrepBlockState, mobile bool) {
	if st == nil {
		return
	}
	st.ensureDrafts()
	if st.Compact {
		renderRatioPrepCompact(tok, st, mobile)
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
				renderRatioPrepInner(tok, st, mobile)
			})
		},
		func() {
			renderRatioPrepInner(tok, st, mobile)
		},
	)
}

func renderRatioPrepCompact(tok tokens.Tokens, st *RatioPrepBlockState, mobile bool) {
	headerFn := func() compactZoomHeader {
		title := strings.TrimSpace(st.Title)
		if title == "" {
			title = "工作液配制"
		}
		res, targetCount, _ := st.Evaluate()
		ratioStr := fmt.Sprintf("1:%s", formatFloatCleanZero(st.Input.RatioDenom))
		badgeTone := "accent"
		if !res.Valid {
			badgeTone = "danger"
		} else if strings.Contains(title, ratioStr) {
			ratioStr = ""
		}
		unitWord := "孔"
		if st.effectiveSourceMode() != "manual" {
			for _, opt := range st.ContainerOptions {
				if opt.ID == st.TargetRef.ContainerID && opt.Topology == "rack_1d" {
					unitWord = "区域"
					break
				}
			}
		}
		var sub string
		if mobile {
			volStr := formatVolumeSmart(st.Input.VolumePerTargetUL)
			if st.Input.VolumePerTargetUL < 1000 && st.Input.VolumePerTargetUL == float64(int(st.Input.VolumePerTargetUL)) {
				volStr = fmt.Sprintf("%.0f µL", st.Input.VolumePerTargetUL)
			}
			if targetCount > 0 {
				sub = fmt.Sprintf("%d %s · %s · +%.0f%%", targetCount, unitWord, volStr, st.Input.OveragePct)
			} else {
				sub = fmt.Sprintf("%s/%s · +%.0f%%", volStr, unitWord, st.Input.OveragePct)
			}
		} else {
			sub = fmt.Sprintf("%d %s · %s/%s · %.0f%% 余量",
				targetCount, unitWord, formatVolumeSmart(st.Input.VolumePerTargetUL), unitWord, st.Input.OveragePct)
			if targetCount <= 0 {
				sub = fmt.Sprintf("%s/%s · %.0f%% 余量", formatVolumeSmart(st.Input.VolumePerTargetUL), unitWord, st.Input.OveragePct)
			}
		}
		return compactZoomHeader{
			Title:               title,
			Subtitle:            sub,
			BadgeLabel:          ratioStr,
			BadgeTone:           badgeTone,
			IDTag:               st.ID,
			HideHeaderToggle:    st.HideHeaderToggle,
			ReplaceCompactBadge: st.ReplaceCompactBadge,
			CompactHeaderExtra:  st.CompactHeaderExtra,
		}
	}

	renderCompactZoomBody(
		tok,
		"sc11-compact:"+st.ID,
		st.Rev,
		headerFn,
		st.Expanded,
		st.ReadOnly,
		func() bool { return st.DebugMode },
		func() {
			wave1Show(st.Rev, func() {
				rNow, _, _ := st.Evaluate()
				if !rNow.Valid {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.DangerBg),
						s.BorderWidth(0),
					).Children(func() {
						ui.Text("无效配液比例：" + rNow.ErrorMsg).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
					})
					return
				}
				ratioPrepGeoBar(tok, st, rNow, float32(tok.Spacing8), 0)
				renderCompactMetricItems(tok, mobile,
					compactMetricItem{Label: st.StockLabel, Value: formatVolumeSmart(rNow.StockVolumeUL), Emphasize: true},
					compactMetricItem{Label: st.DiluentLabel, Value: formatVolumeSmart(rNow.DiluentVolumeUL), Emphasize: false},
					compactMetricItem{Label: st.TotalLabel, Value: formatVolumeSmart(rNow.TotalVolumeUL), Emphasize: false},
				)
				if rNow.MicroPipetteWarn {
					ui.Text(fmt.Sprintf("微量移液提醒：母液取用量 %s 较小，建议二次稀释", formatVolumeSmart(rNow.StockVolumeUL))).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.WarningText),
					)
				}
			})
		},
		func() {
			fieldInput := func(key string, sig *ui.Signal[string], ph string, w float32, apply func(string, bool)) {
				wave1CompactInputWith(key, sig, ph, w, tok, wave1InputOpts{
					OnChange: func(raw string) { apply(raw, false) },
					OnCommit: func(raw string) { apply(raw, true) },
					OnFocus:  func(focused bool) { st.setFocusedKey(key, focused) },
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1FieldPair(tok, "稀释比例 1 :", func() {
					fieldInput("ratio-compact-denom:"+st.ID, st.ratioDenomDraft, "50", 58, st.applyRatioDenom)
				})
				wave1FieldPair(tok, "单孔用量(µL)", func() {
					fieldInput("ratio-compact-vol:"+st.ID, st.volTargetDraft, "100", 58, st.applyVolPerTarget)
				})
				wave1FieldPair(tok, "余量(%)", func() {
					fieldInput("ratio-compact-overage:"+st.ID, st.overageDraft, "10", 48, st.applyOverage)
				})
				if st.effectiveSourceMode() == "manual" {
					wave1FieldPair(tok, "孔数", func() {
						fieldInput("ratio-compact-wells:"+st.ID, st.manualCountDraft, "12", 52, st.applyManualCount)
					})
				}
			})
			_ = mobile
		},
		st.CompactFooter,
	)
}

// RenderRatioPrepBlock renders the SC-11 RatioBar + fused math equation. When
// dilution inputs are invalid, the proportional track and volume figures are hidden.
func RenderRatioPrepBlock(tok tokens.Tokens, st *RatioPrepBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Key("sc11-ratio-root:" + st.ID).Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderRatioPrepContent(tok, st, mobile)
	})
}

func renderRatioPrepInner(tok tokens.Tokens, st *RatioPrepBlockState, mobile bool) {
	st.ensureDrafts()
	density := normalizeDensityTier(st.Density)
	title := stripDebugTags(strings.TrimSpace(st.Title), st.DebugMode)
	if title == "" {
		title = "工作液配制"
	}

	if density == "micro" {
		res, _, _ := st.Evaluate()
		ratioText := fmt.Sprintf("1:%s", formatFloatCleanZero(st.Input.RatioDenom))
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ratioPrepStatusLabel(tok, ratioText, res.Valid)
			if !res.Valid {
				ui.Text("配液无效：" + res.ErrorMsg).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
				return
			}
			ratioPrepGeoBar(tok, st, res, float32(tok.Spacing8), float32(tok.Spacing48)*2)
			ui.Text(fmt.Sprintf("%s + %s = %s",
				formatVolumeSmart(res.StockVolumeUL),
				formatVolumeSmart(res.DiluentVolumeUL),
				formatVolumeSmart(res.TotalVolumeUL),
			)).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
		})
		return
	}

	wave1Show(st.Rev, func() {
		resNow, targetCountNow, _ := st.Evaluate()
		ratioStr := fmt.Sprintf("1:%s", formatFloatCleanZero(st.Input.RatioDenom))
		curSrcMode := st.effectiveSourceMode()
		metaStr := ""
		unitWord := "孔"
		if curSrcMode != "manual" {
			for _, opt := range st.ContainerOptions {
				if opt.ID == st.TargetRef.ContainerID && opt.Topology == "rack_1d" {
					unitWord = "区域"
					break
				}
			}
		}
		if resNow.Valid && targetCountNow > 0 {
			srcTag := "关联孔板"
			if unitWord == "区域" {
				srcTag = "关联染色架"
			}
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
			if pFilter := strings.TrimSpace(st.TargetRef.LayerFilter["stain_panel"]); pFilter != "" {
				srcTag += " · " + pFilter
			}
			metaStr = fmt.Sprintf("%s · %d %s · %s/%s · %.0f%% 余量",
				srcTag,
				targetCountNow,
				unitWord,
				formatVolumeSmart(st.Input.VolumePerTargetUL),
				unitWord,
				st.Input.OveragePct,
			)
		}

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			if !st.Embedded {
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			}
			ratioPrepStatusLabel(tok, ratioStr, resNow.Valid)
			ui.Spacer()
			if metaStr != "" {
				ui.Text(metaStr).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			}
		})
	})

	if density != "small" && !st.ReadOnly {
		wave1Show(st.bindingRev, func() {
			renderCalcBindingBarWithFocus(
				tok,
				"ratio:"+st.ID,
				st.effectiveSourceMode(),
				&st.TargetRef,
				st.ContainerOptions,
				st.GroupOptions,
				st.manualCountDraft,
				st.explicitWellsDraft,
				func(nextMode string) {
					st.SourceMode = nextMode
					st.manualParseErr = ""
					st.explicitParseErr = ""
					if nextMode == "bound" && st.TargetRef.Scope == "" {
						st.TargetRef.Scope = asterdoc.ScopeAllOccupiedWells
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
					for _, opt := range st.ContainerOptions {
						if opt.ID == cid && opt.Topology == "rack_1d" {
							if st.TargetRef.Scope == "" || st.TargetRef.Scope == asterdoc.ScopeAllOccupiedWells || st.TargetRef.Scope == asterdoc.ScopeCellSeededWells {
								st.TargetRef.Scope = asterdoc.ScopeExcludeNegativeControls
							}
							break
						}
					}
					if st.TargetRef.Scope == "" {
						st.TargetRef.Scope = asterdoc.ScopeAllOccupiedWells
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
				func(raw string) { st.applyExplicitWells(raw) },
				func(raw string) { st.applyManualCount(raw, false) },
				func(key string, focused bool) { st.setFocusedKey(key, focused) },
				st.ReadOnly,
			)
			// Optional stain_panel / layer filter when bound container declares layer values
			if st.effectiveSourceMode() != "manual" && st.TargetRef.ContainerID != "" {
				var panelOpts []string
				for _, opt := range st.ContainerOptions {
					if opt.ID == st.TargetRef.ContainerID && len(opt.LayerValues["stain_panel"]) > 0 {
						panelOpts = opt.LayerValues["stain_panel"]
						break
					}
				}
				if len(panelOpts) > 0 {
					curPanel := ""
					if st.TargetRef.LayerFilter != nil {
						curPanel = strings.TrimSpace(st.TargetRef.LayerFilter["stain_panel"])
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("抗体/指标筛选").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.NoShrink(true))
						wave1PillKey(tok, "ratio:"+st.ID+":panel:all", "全部指标", curPanel == "", func() {
							if st.TargetRef.LayerFilter != nil {
								delete(st.TargetRef.LayerFilter, "stain_panel")
							}
							bumpRev(st.bindingRev)
							bumpRev(st.Rev)
							if st.OnChange != nil {
								st.OnChange()
							}
						})
						for _, pName := range panelOpts {
							pn := pName
							wave1PillKey(tok, "ratio:"+st.ID+":panel:"+pn, pn, strings.EqualFold(curPanel, pn), func() {
								if st.TargetRef.LayerFilter == nil {
									st.TargetRef.LayerFilter = map[string]string{}
								}
								st.TargetRef.LayerFilter["stain_panel"] = pn
								bumpRev(st.bindingRev)
								bumpRev(st.Rev)
								if st.OnChange != nil {
									st.OnChange()
								}
							})
						}
					})
				}
			}
		})

		fieldInput := func(key string, sig *ui.Signal[string], ph string, w float32, apply func(string, bool)) {
			wave1CompactInputWith(key, sig, ph, w, tok, wave1InputOpts{
				OnChange: func(raw string) { apply(raw, false) },
				OnCommit: func(raw string) { apply(raw, true) },
				OnFocus:  func(focused bool) { st.setFocusedKey(key, focused) },
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			wave1FieldPair(tok, "稀释比例 1 :", func() {
				fieldInput("ratio-denom:"+st.ID, st.ratioDenomDraft, "50", 58, st.applyRatioDenom)
			})
			wave1FieldPair(tok, "单孔用量(µL)", func() {
				fieldInput("ratio-vol:"+st.ID, st.volTargetDraft, "100", 58, st.applyVolPerTarget)
			})
		})
	}

	// Unified proportion RatioBar + inline scrubbable overfill control (zero duplicate text input).
	// The ScrubTrack sits outside wave1Show(st.Rev) so dragging never unmounts its pointer session.
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		wave1Show(st.Rev, func() {
			rNow, _, _ := st.Evaluate()
			if !rNow.Valid {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.DangerBg),
					s.BorderWidth(0),
				).Children(func() {
					ui.Text("无效配液比例：" + rNow.ErrorMsg).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.DangerText),
					)
				})
				return
			}
			ratioPrepGeoBar(tok, st, rNow, float32(tok.Spacing8), 0)
		})

		renderRatioPctPair := func(compactInline bool) {
			wave1Show(st.Rev, func() {
				rNow, _, _ := st.Evaluate()
				if !rNow.Valid {
					return
				}
				frac := 0.0
				if rNow.TotalVolumeUL > 0 {
					frac = rNow.StockVolumeUL / rNow.TotalVolumeUL
				}
				stockPct := frac * 100
				dilPct := 100 - stockPct
				accentCol := tok.InfoText
				if compactInline {
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.NoShrink(true)).Children(func() {
						ui.Text(fmt.Sprintf("%.2f%% %s", stockPct, st.StockLabel)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(accentCol),
							s.SingleLine(true),
						)
						ui.Text("·").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Text(fmt.Sprintf("%.2f%% %s", dilPct, st.DiluentLabel)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
							s.SingleLine(true),
						)
					})
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(fmt.Sprintf("%.2f%% %s", stockPct, st.StockLabel)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(accentCol),
					)
					ui.Spacer()
					ui.Text(fmt.Sprintf("%.2f%% %s", dilPct, st.DiluentLabel)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				})
			})
		}

		if density != "small" && !st.ReadOnly {
			applyOverfill := func(pct float64, commit bool) {
				if pct < 0 {
					return
				}
				st.overageParseErr = ""
				st.paramParseErr = ""
				st.Input.OveragePct = pct
				if !st.isAnyFocused("ratio-compact-overage:" + st.ID) {
					st.overageDraft.Set(formatFloatCleanZero(pct))
				}
				bumpRev(st.Rev)
				if commit && st.OnChange != nil {
					st.OnChange()
				}
			}
			renderScrub := func() {
				scrubAttrs := []s.Attr{
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
				}
				if mobile {
					scrubAttrs = append(scrubAttrs, s.Width(s.Fill))
				} else {
					scrubAttrs = append(scrubAttrs, s.Grow(1), s.MinWidth(200), s.MaxWidth(280))
				}
				ui.Row().Style(scrubAttrs...).Children(func() {
					ui.Text("余量").Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
						s.NoShrink(true),
					)
					interact.ScrubTrack(
						tok,
						st.overfillSig,
						interact.WithScrubTrackLabel("配制余量"),
						interact.WithScrubTrackMode(interact.ScrubTrackOverfill),
						interact.WithScrubTrackSize(0, float32(tok.Spacing16)),
						interact.WithScrubTrackConstraint(OverfillScrubConstraintFor(st.Input.OveragePct, st.ReadOnly)),
						interact.WithScrubTrackController(ensureInteractCtrl(&st.interactCtrl)),
						interact.WithScrubTrackValueLabel(true),
						interact.WithScrubTrackHooks(interact.DragHooks[float64]{
							OnPreview: func(cur float64) {
								applyOverfill(cur, false)
							},
							OnCommit: func(_, final float64) {
								applyOverfill(final, true)
							},
							OnCancel: func(start float64) {
								st.overfillSig.Set(start)
								applyOverfill(start, false)
							},
						}),
					)
				})
			}
			if mobile {
				renderRatioPctPair(false)
				ui.Row().Key("ratio-overage:" + st.ID).Style(s.Width(s.Fill), s.Align(s.Center)).Children(renderScrub)
			} else {
				ui.Row().Key("ratio-overage:"+st.ID).Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing12)),
				).Children(func() {
					renderRatioPctPair(true)
					ui.Spacer()
					renderScrub()
				})
			}
		} else {
			renderRatioPctPair(false)
		}
	})

	wave1Show(st.Rev, func() {
		rNow, tcNow, _ := st.Evaluate()
		if !rNow.Valid {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
			accentCol := tok.InfoText

			stockStr := formatVolumeSmart(rNow.StockVolumeUL)
			dilStr := formatVolumeSmart(rNow.DiluentVolumeUL)
			totStr := formatVolumeSmart(rNow.TotalVolumeUL)

			if mobile {
				mathAttrs := []s.Attr{s.Width(s.Fill), s.Gap(float32(tok.Spacing8))}
				if !st.Embedded {
					mathAttrs = append(mathAttrs,
						s.Padding(float32(tok.Spacing12)),
						s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
						s.Background(tok.RecessedWell),
						s.BorderWidth(0),
					)
				}
				// Vertical non-split mobile math (never leaves '=' dangling at end of row)
				ui.Column().Style(mathAttrs...).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(stockStr).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(accentCol))
							ui.Text(st.StockLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
						ui.Text("+").Style(s.FontSize(float32(tok.TextSection)), s.TextColor(tok.TextMuted))
						ui.Column().Style(s.Grow(1), s.Align(s.End), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(dilStr).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
							ui.Text(st.DiluentLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline)).Children(func() {
						ui.Text(st.TotalLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Spacer()
						ui.Text(totStr).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
					})
				})
			} else {
				// Desktop horizontal fused equation: Stock + Diluent = Working solution
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing16))).Children(func() {
					term := func(val, label string, col s.Color) {
						ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(val).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(col))
							ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
					}
					term(stockStr, st.StockLabel, accentCol)
					ui.Text("+").Style(s.FontSize(float32(tok.TextSection)), s.TextColor(tok.TextMuted))
					term(dilStr, st.DiluentLabel, tok.Text)
					ui.Text("=").Style(s.FontSize(float32(tok.TextSection)), s.TextColor(tok.TextMuted))
					term(totStr, st.TotalLabel, tok.Text)
				})
			}

			if normalizeDensityTier(st.Density) == "large" {
				ui.Text(fmt.Sprintf("V_母液 = V_总 / %s · V_总 = %d × %s × (1 + %.0f%%)",
					formatFloatCleanZero(st.Input.RatioDenom),
					tcNow,
					formatVolumeSmart(st.Input.VolumePerTargetUL),
					st.Input.OveragePct,
				)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			}

			if rNow.MicroPipetteWarn {
				ui.Text(fmt.Sprintf("微量移液提醒：母液取用量 %s 较小，建议二次稀释或增大配置余量", stockStr)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.WarningText),
				)
			}
		})
	})
}
