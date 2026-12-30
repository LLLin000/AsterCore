package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type SerialDilutionStepSpec struct {
	Index            int
	Label            string
	Concentration    float64
	TransferUL       float64
	TransferOutUL    float64
	DiluentUL        float64
	RetainedUL       float64
	DiscardUL        float64
	MicroPipetteWarn bool
	MappedWells      []string
	FinalSolventPct  float64
}

func isBlankStepLabel(label string) bool {
	return strings.Contains(strings.ToLower(label), "blank")
}

// alias field names used in spec prose: TransferInUL == TransferUL
func (s SerialDilutionStepSpec) TransferInUL() float64 { return s.TransferUL }

type SerialDilutionBlockState struct {
	ID                  string
	Title               string
	TopConc             float64
	ConcUnit            string
	DilutionFactor      float64
	StepCount           int
	StepVolumeUL        float64
	DeadVolumeUL        float64
	Replicates          int
	Mode                string
	TargetWells         []string
	StockConc           float64
	StockSolvent        string
	StockSolventPct     float64
	DiluentSolventPct   float64
	MaxSolventPct       float64
	SolventDriftWarn    bool
	Warnings            []string
	TotalDiscardUL      float64
	IncludeZero         bool
	Density             string
	ShowDerivedDetails  bool
	Steps               []SerialDilutionStepSpec
	ValidationErr       string
	ReadOnly            bool
	Compact             bool
	Expanded            *ui.Signal[bool]
	DebugMode           bool
	HideHeaderToggle    bool
	ReplaceCompactBadge bool
	CompactHeaderExtra  func()
	CompactFooter       func()
	Rev                 *ui.Signal[uint64]
	OnChange            func()

	topDraft       *ui.Signal[string]
	factorDraft    *ui.Signal[string]
	stepsDraft     *ui.Signal[string]
	volDraft       *ui.Signal[string]
	deadDraft      *ui.Signal[string]
	unitDraft      *ui.Signal[string]
	stockConcDraft *ui.Signal[string]

	focusedKey     string
	topParseErr    string
	factorParseErr string
	stepsParseErr  string
	volParseErr    string
	deadParseErr   string
	stockParseErr  string

	interactCtrl *interact.SessionController
	overfillSig  *ui.Signal[float64]
}

var serialConcUnits = []string{"µM", "mM", "nM", "mg/mL", "µg/mL", "ng/mL", "U/mL", "X", "%"}

func serialConcUnitOptions(current string) []components.SelectOption[string] {
	opts := make([]components.SelectOption[string], 0, len(serialConcUnits)+1)
	seen := false
	for _, u := range serialConcUnits {
		opts = append(opts, components.SelectOption[string]{Value: u, Label: u})
		if u == current {
			seen = true
		}
	}
	if cur := strings.TrimSpace(current); cur != "" && !seen {
		opts = append([]components.SelectOption[string]{{Value: cur, Label: cur}}, opts...)
	}
	return opts
}

const serialMicroWarnUL = 2.0

func localizeSerialErrorZH(msg string) string {
	lower := strings.ToLower(strings.TrimSpace(msg))
	switch {
	case strings.Contains(lower, "stockconc"):
		if strings.Contains(lower, ">=") && strings.Contains(lower, "topconc") {
			return "母液原浓度不能低于起始浓度"
		}
		return "母液原浓度必须大于等于 0"
	case strings.Contains(lower, "topconc"):
		return "起始浓度必须大于 0"
	case strings.Contains(lower, "dilutionfactor"):
		return "稀释倍数必须大于 1"
	case strings.Contains(lower, "steps"):
		return "步数须为 2–12 的整数"
	case strings.Contains(lower, "targetstepvolumeul"):
		return "每步体积必须大于 0"
	case strings.Contains(lower, "deadvolumeul"):
		return "死体积不能为负"
	case strings.Contains(lower, "replicates"):
		return "复孔数必须至少为 1"
	case strings.Contains(lower, "unsupported serial dilution mode"):
		return "不支持的系列稀释模式"
	case strings.Contains(lower, "must be finite"):
		return "请输入有效有限数值"
	default:
		return msg
	}
}

func localizeSerialWarningZH(msg string) string {
	trimmed := strings.TrimSpace(msg)
	lower := strings.ToLower(trimmed)
	switch {
	case strings.Contains(lower, "micro-pipette precision warning"):
		return "存在低于 2 µL 的微体积移液步骤，建议先做中间稀释或增大每步体积"
	case strings.Contains(lower, "targetwells unused"):
		return "部分目标孔位未被分配（供给孔位数多于梯度级数 × 复孔数）"
	default:
		return trimmed
	}
}

// ComputeSerialDilutionSteps delegates directly to the authoritative scimath reverse
// ladder solver (scimath.ComputeSerialDilution) so design & UI never diverge.
func ComputeSerialDilutionSteps(topConc, factor float64, stepCount int, stepVolUL, deadVolUL float64, includeZero bool) ([]SerialDilutionStepSpec, string) {
	steps, _, errStr := computeSerialDilutionStepsWithReplicates(topConc, factor, stepCount, stepVolUL, deadVolUL, includeZero, 1)
	return steps, errStr
}

func computeSerialDilutionStepsWithReplicates(topConc, factor float64, stepCount int, stepVolUL, deadVolUL float64, includeZero bool, replicates int) ([]SerialDilutionStepSpec, float64, string) {
	steps, totalDiscard, _, _, errStr := computeSerialDilutionStepsFull(scimath.SerialDilutionInput{
		TopConc:            topConc,
		DilutionFactor:     factor,
		Steps:              stepCount,
		IncludeZero:        includeZero,
		TargetStepVolumeUL: stepVolUL,
		DeadVolumeUL:       deadVolUL,
		Replicates:         replicates,
	})
	return steps, totalDiscard, errStr
}

func computeSerialDilutionStepsFull(in scimath.SerialDilutionInput) ([]SerialDilutionStepSpec, float64, bool, []string, string) {
	if in.Steps < 2 || in.Steps > 12 {
		return nil, 0, false, nil, "步数须为 2–12"
	}
	if in.Replicates < 1 {
		in.Replicates = 1
	}
	res := scimath.ComputeSerialDilution(in)
	if !res.Valid {
		return nil, 0, false, nil, localizeSerialErrorZH(res.ErrorMsg)
	}
	steps := make([]SerialDilutionStepSpec, 0, len(res.Steps))
	for _, st := range res.Steps {
		steps = append(steps, SerialDilutionStepSpec{
			Index:            st.Index,
			Label:            st.Label,
			Concentration:    st.Concentration,
			TransferUL:       st.TransferInUL,
			TransferOutUL:    st.TransferOutUL,
			DiluentUL:        st.DiluentUL,
			RetainedUL:       st.RetainedUL,
			DiscardUL:        st.DiscardUL,
			MicroPipetteWarn: st.MicroPipetteWarn,
			MappedWells:      append([]string(nil), st.MappedWells...),
			FinalSolventPct:  st.FinalSolventPct,
		})
	}
	var warns []string
	for _, w := range res.Warnings {
		if loc := localizeSerialWarningZH(w); loc != "" {
			warns = append(warns, loc)
		}
	}
	return steps, res.TotalDiscardUL, res.SolventDriftWarn, warns, ""
}

func NewSerialDilutionBlockState(title string, topConc, factor float64, stepCount int, stepVolUL float64) *SerialDilutionBlockState {
	if strings.TrimSpace(title) == "" {
		title = "系列稀释"
	}
	st := &SerialDilutionBlockState{
		Title: title, TopConc: topConc, ConcUnit: "µM", DilutionFactor: factor,
		StepCount: stepCount, StepVolumeUL: stepVolUL, Mode: "equal_volume_discard", Density: "body",
		Expanded: ui.NewSignal(false),
		Rev:      ui.NewSignal(uint64(1)),
	}
	st.ensureDrafts()
	st.Recompute()
	return st
}

func (st *SerialDilutionBlockState) ensureDrafts() {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.Expanded == nil {
		st.Expanded = ui.NewSignal(false)
	}
	if st.topDraft == nil {
		st.topDraft = ui.NewSignal(formatFloatCleanZero(st.TopConc))
	}
	if st.factorDraft == nil {
		st.factorDraft = ui.NewSignal(formatFloatCleanZero(st.DilutionFactor))
	}
	if st.stepsDraft == nil {
		st.stepsDraft = ui.NewSignal(strconv.Itoa(st.StepCount))
	}
	if st.volDraft == nil {
		st.volDraft = ui.NewSignal(formatFloatCleanZero(st.StepVolumeUL))
	}
	if st.deadDraft == nil {
		st.deadDraft = ui.NewSignal(formatFloatCleanZero(st.DeadVolumeUL))
	}
	if st.unitDraft == nil {
		u := st.ConcUnit
		if u == "" {
			u = "µM"
		}
		st.unitDraft = ui.NewSignal(u)
	}
	if st.stockConcDraft == nil {
		initStock := ""
		if st.StockConc > 0 {
			initStock = formatFloatCleanZero(st.StockConc)
		}
		st.stockConcDraft = ui.NewSignal(initStock)
	}
	ensureInteractCtrl(&st.interactCtrl)
	if st.overfillSig == nil {
		st.overfillSig = ui.NewSignal(st.derivedOverfillPct())
	}
}

func (st *SerialDilutionBlockState) keyPrefix(compact bool) string {
	base := "w2-serial"
	if compact {
		base = "w2-serial-compact"
	}
	if strings.TrimSpace(st.ID) != "" {
		return base + ":" + st.ID
	}
	return base
}

func (st *SerialDilutionBlockState) setFocusedKey(key string, focused bool) {
	if focused {
		st.focusedKey = key
	} else if st.focusedKey == key {
		st.focusedKey = ""
	}
}

func (st *SerialDilutionBlockState) isFieldFocused(label string) bool {
	if st.focusedKey == "" {
		return false
	}
	return st.focusedKey == st.keyPrefix(false)+":"+label || st.focusedKey == st.keyPrefix(true)+":"+label
}

// SyncFromExternal refreshes drafts when external edits (Undo/Redo, YAML sync) update inputs,
// without clobbering the actively focused input draft or unresolved parse errors on unchanged fields.
func (st *SerialDilutionBlockState) SyncFromExternal(topConc, factor float64, stepCount int, stepVolUL, deadVolUL float64, includeZero bool) {
	if st == nil {
		return
	}
	prevTop, prevFactor, prevSteps := st.TopConc, st.DilutionFactor, st.StepCount
	prevVol, prevDead := st.StepVolumeUL, st.DeadVolumeUL
	st.TopConc = topConc
	st.DilutionFactor = factor
	st.StepCount = stepCount
	st.StepVolumeUL = stepVolUL
	st.DeadVolumeUL = deadVolUL
	st.IncludeZero = includeZero
	st.ensureDrafts()
	if prevTop != topConc || st.topParseErr == "" {
		st.topParseErr = ""
		if !st.isFieldFocused("起始浓度") {
			st.topDraft.Set(formatFloatCleanZero(topConc))
		}
	}
	if prevFactor != factor || st.factorParseErr == "" {
		st.factorParseErr = ""
		if !st.isFieldFocused("稀释倍数") {
			st.factorDraft.Set(formatFloatCleanZero(factor))
		}
	}
	if prevSteps != stepCount || st.stepsParseErr == "" {
		st.stepsParseErr = ""
		if !st.isFieldFocused("步数") {
			st.stepsDraft.Set(strconv.Itoa(stepCount))
		}
	}
	if prevVol != stepVolUL || st.volParseErr == "" {
		st.volParseErr = ""
		if !st.isFieldFocused("每步 µL") {
			st.volDraft.Set(formatFloatCleanZero(stepVolUL))
		}
	}
	if prevDead != deadVolUL || st.deadParseErr == "" {
		st.deadParseErr = ""
		if !st.isFieldFocused("死体积 µL") {
			st.deadDraft.Set(formatFloatCleanZero(deadVolUL))
		}
	}
	st.SyncDraftsFromModel()
}

// SyncDraftsFromModel synchronizes all unfocused input drafts, unit selector, stock draft,
// and overfill scrub slider strictly from the struct fields (SCI-002 zero silent override).
func (st *SerialDilutionBlockState) SyncDraftsFromModel() {
	if st == nil {
		return
	}
	st.ensureDrafts()
	if !st.isFieldFocused("起始浓度") {
		st.topDraft.Set(formatFloatCleanZero(st.TopConc))
	}
	if !st.isFieldFocused("稀释倍数") {
		st.factorDraft.Set(formatFloatCleanZero(st.DilutionFactor))
	}
	if !st.isFieldFocused("步数") {
		st.stepsDraft.Set(strconv.Itoa(st.StepCount))
	}
	if !st.isFieldFocused("每步 µL") {
		st.volDraft.Set(formatFloatCleanZero(st.StepVolumeUL))
	}
	if !st.isFieldFocused("死体积 µL") {
		st.deadDraft.Set(formatFloatCleanZero(st.DeadVolumeUL))
	}
	if st.ConcUnit != "" && st.unitDraft.Peek() != st.ConcUnit {
		st.unitDraft.Set(st.ConcUnit)
	}
	if !st.isFieldFocused("母液浓度") {
		stockTxt := ""
		if st.StockConc > 0 {
			stockTxt = formatFloatCleanZero(st.StockConc)
		}
		st.stockConcDraft.Set(stockTxt)
	}
	st.syncOverfillSig()
	st.Recompute()
	bumpRev(st.Rev)
}

func (st *SerialDilutionBlockState) parseValidationError() string {
	for _, msg := range []string{st.topParseErr, st.stockParseErr, st.factorParseErr, st.stepsParseErr, st.volParseErr, st.deadParseErr} {
		if strings.TrimSpace(msg) != "" {
			return msg
		}
	}
	return ""
}

func (st *SerialDilutionBlockState) applyStockConc(raw string, commit bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		changed := st.stockParseErr != "" || st.StockConc != 0
		st.stockParseErr = ""
		st.StockConc = 0
		if changed {
			st.notify()
		}
		return
	}
	f, ok := parseFiniteFloat(trimmed)
	if !ok || f < 0 {
		changed := st.stockParseErr != "母液原浓度必须大于等于 0"
		st.stockParseErr = "母液原浓度必须大于等于 0"
		if changed {
			st.Recompute()
			bumpRev(st.Rev)
		}
		return
	}
	if f > 0 && st.TopConc > 0 && f < st.TopConc {
		changed := st.stockParseErr != "母液原浓度不能低于起始浓度"
		st.stockParseErr = "母液原浓度不能低于起始浓度"
		if changed {
			st.Recompute()
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.stockConcDraft)
	}
	changed := st.stockParseErr != "" || st.StockConc != f
	st.stockParseErr = ""
	st.StockConc = f
	if changed {
		st.notify()
	}
}

func (st *SerialDilutionBlockState) applyTopConc(raw string, commit bool) {
	f, ok := parseFiniteFloat(raw)
	if !ok || f <= 0 {
		changed := st.topParseErr != "起始浓度必须大于 0"
		st.topParseErr = "起始浓度必须大于 0"
		if changed {
			st.Recompute()
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.topDraft)
	}
	changed := st.topParseErr != "" || st.TopConc != f
	st.topParseErr = ""
	st.TopConc = f
	if changed {
		st.notify()
	}
}

func (st *SerialDilutionBlockState) applyFactor(raw string, commit bool) {
	f, ok := parseFiniteFloat(raw)
	if !ok || f <= 1 {
		changed := st.factorParseErr != "稀释倍数必须大于 1"
		st.factorParseErr = "稀释倍数必须大于 1"
		if changed {
			st.Recompute()
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.factorDraft)
	}
	changed := st.factorParseErr != "" || st.DilutionFactor != f
	st.factorParseErr = ""
	st.DilutionFactor = f
	if changed {
		st.notify()
	}
}

func (st *SerialDilutionBlockState) applySteps(raw string, commit bool) {
	n, ok := parseStrictPositiveInt(raw)
	if !ok || n < 2 || n > 12 {
		changed := st.stepsParseErr != "步数须为 2–12 的整数"
		st.stepsParseErr = "步数须为 2–12 的整数"
		if changed {
			st.Recompute()
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.stepsDraft)
	}
	changed := st.stepsParseErr != "" || st.StepCount != n
	st.stepsParseErr = ""
	st.StepCount = n
	if changed {
		st.notify()
	}
}

func (st *SerialDilutionBlockState) applyStepVol(raw string, commit bool) {
	f, ok := parseFiniteFloat(raw)
	if !ok || f <= 0 {
		changed := st.volParseErr != "每步体积必须大于 0"
		st.volParseErr = "每步体积必须大于 0"
		if changed {
			st.Recompute()
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.volDraft)
	}
	changed := st.volParseErr != "" || st.StepVolumeUL != f
	st.volParseErr = ""
	st.StepVolumeUL = f
	st.syncOverfillSig()
	if changed {
		st.notify()
	}
}

func (st *SerialDilutionBlockState) applyDeadVol(raw string, commit bool) {
	f, ok := parseFiniteFloat(raw)
	if !ok || f < 0 {
		changed := st.deadParseErr != "死体积不能为负"
		st.deadParseErr = "死体积不能为负"
		if changed {
			st.Recompute()
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.deadDraft)
	}
	changed := st.deadParseErr != "" || st.DeadVolumeUL != f
	st.deadParseErr = ""
	st.DeadVolumeUL = f
	st.syncOverfillSig()
	if changed {
		st.notify()
	}
}

func (st *SerialDilutionBlockState) derivedOverfillPct() float64 {
	if st.StepVolumeUL <= 0 || st.DeadVolumeUL <= 0 {
		return 0
	}
	return math.Round((st.DeadVolumeUL/st.StepVolumeUL)*1000) / 10
}

func (st *SerialDilutionBlockState) syncOverfillSig() {
	if st.overfillSig != nil {
		st.overfillSig.Set(st.derivedOverfillPct())
	}
}

func (st *SerialDilutionBlockState) Recompute() {
	if parseErr := st.parseValidationError(); parseErr != "" {
		st.ValidationErr = parseErr
		return
	}
	reps := st.Replicates
	if reps < 1 {
		reps = 1
	}
	steps, totalDiscard, driftWarn, warns, errStr := computeSerialDilutionStepsFull(scimath.SerialDilutionInput{
		TopConc:            st.TopConc,
		ConcUnit:           st.ConcUnit,
		DilutionFactor:     st.DilutionFactor,
		Steps:              st.StepCount,
		IncludeZero:        st.IncludeZero,
		TargetStepVolumeUL: st.StepVolumeUL,
		DeadVolumeUL:       st.DeadVolumeUL,
		Replicates:         reps,
		Mode:               st.Mode,
		TargetWells:        st.TargetWells,
		StockConc:          st.StockConc,
		StockSolvent:       st.StockSolvent,
		StockSolventPct:    st.StockSolventPct,
		DiluentSolventPct:  st.DiluentSolventPct,
		MaxSolventPct:      st.MaxSolventPct,
	})
	st.Steps = steps
	st.TotalDiscardUL = totalDiscard
	st.SolventDriftWarn = driftWarn
	st.Warnings = warns
	st.ValidationErr = errStr
}

func (st *SerialDilutionBlockState) HasMicroWarn() bool {
	for _, s := range st.Steps {
		if s.MicroPipetteWarn {
			return true
		}
	}
	return false
}

func (st *SerialDilutionBlockState) notify() {
	st.Recompute()
	bumpRev(st.Rev)
	if st.OnChange != nil && st.ValidationErr == "" {
		st.OnChange()
	}
}

func RenderSerialDilutionBlock(tok tokens.Tokens, st *SerialDilutionBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	st.ensureDrafts()
	if st.Compact {
		return renderSerialDilutionCompact(tok, st, mobile)
	}
	if st.Density == "" {
		st.Density = "body"
	}
	density := normalizeDensityTier(st.Density)
	// normalizeDensityTier may map to other names; treat micro/compact as compact density visually
	compact := density == "micro" || density == "compact" || st.Density == "micro" || st.Density == "compact"

	return ui.Column().Key(st.keyPrefix(false)).Style(
		s.Width(s.Fill), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface),
		s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		wave1Show(st.Rev, func() {
			title := stripDebugTags(st.Title, st.DebugMode)
			if title == "" {
				title = "系列稀释"
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				if st.DilutionFactor > 0 {
					ui.Text(fmt.Sprintf("1:%s", formatFloatCleanZero(st.DilutionFactor))).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
				}
				if st.ValidationErr == "" && len(st.Steps) > 0 {
					if st.Mode == "minimal_waste" {
						wave1StatusBadge(tok, "末管零弃液", "neutral")
					} else if st.TotalDiscardUL > 0 {
						wave1StatusBadge(tok, fmt.Sprintf("末管弃 %s µL", formatPipetteUL(st.TotalDiscardUL)), "neutral")
					}
				}
				ui.Spacer()
				wave1PillKey(tok, st.keyPrefix(false)+":p3", "推算明细", st.ShowDerivedDetails, func() {
					st.ShowDerivedDetails = !st.ShowDerivedDetails
					bumpRev(st.Rev)
				})
			})

			if st.ValidationErr != "" {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Children(func() {
					ui.Text(st.ValidationErr).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
				})
			}
			if st.ValidationErr == "" && st.HasMicroWarn() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Children(func() {
					ui.Text("微体积警报 (< 2 µL)").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
					ui.Text("移液体积过小，误差显著放大，请改用中间稀释或增大每步体积。").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
			}
			if st.ValidationErr == "" && len(st.Warnings) > 0 {
				var extra []string
				for _, w := range st.Warnings {
					if strings.Contains(w, "低于 2 µL") {
						continue
					}
					extra = append(extra, w)
				}
				if len(extra) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Children(func() {
						ui.Text(strings.Join(extra, "；")).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
					})
				}
			}
		})

		// Inputs sit OUTSIDE wave1Show(st.Rev) so live recomputation never unmounts focused TextInputs.
		if !st.ReadOnly {
			// Keep unitDraft aligned with direct model mutations before ui.Watch attaches
			// so initial mount never triggers a spurious OnChange commit or reverts ConcUnit.
			if st.ConcUnit != "" && st.unitDraft.Peek() != st.ConcUnit {
				st.unitDraft.Set(st.ConcUnit)
			}
			ui.Watch(st.unitDraft.Get, func(next, _ string) {
				if next != "" && next != st.ConcUnit {
					st.ConcUnit = next
					st.notify()
				}
			})
			pfx := st.keyPrefix(false)
			field := func(label string, sig *ui.Signal[string], placeholder string, apply func(string, bool)) {
				key := pfx + ":" + label
				wave1FieldPair(tok, label, func() {
					wave1CompactInputWith(key, sig, placeholder, float32(tok.Spacing48)+float32(tok.Spacing24), tok, wave1InputOpts{
						OnChange: func(v string) { apply(v, false) },
						OnCommit: func(v string) { apply(v, true) },
						OnFocus:  func(focused bool) { st.setFocusedKey(key, focused) },
					})
				})
			}
			zoneBox := func(zTitle string, body func()) {
				ui.Column().Style(
					s.Grow(1), s.MinWidth(0),
					s.Padding(float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.Elevated),
					s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Text(zTitle).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
					body()
				})
			}
			z1 := func() {
				zoneBox("① 浓度梯度", func() {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						field("起始浓度", st.topDraft, "", st.applyTopConc)
						components.SelectQuiet(st.unitDraft, serialConcUnitOptions(st.ConcUnit), "浓度单位").Key(pfx + ":unit")
						field("稀释倍数", st.factorDraft, "", st.applyFactor)
						field("步数", st.stepsDraft, "", st.applySteps)
						field("母液浓度", st.stockConcDraft, "选填", st.applyStockConc)
					})
				})
			}
			z2 := func() {
				zoneBox("② 移液参数", func() {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						field("每步 µL", st.volDraft, "", st.applyStepVol)
						field("死体积 µL", st.deadDraft, "", st.applyDeadVol)
						wave1Show(st.Rev, func() {
							curMode := st.Mode
							if curMode == "" {
								curMode = "equal_volume_discard"
							}
							wave1SegmentedSwitcher(tok, pfx+":mode", pfx+":mode-pill", curMode, []wave1SegmentOption{
								{Key: "equal_volume_discard", Label: "等体积倍比"},
								{Key: "minimal_waste", Label: "省液逆推"},
							}, func(next string) {
								if st.Mode != next {
									st.Mode = next
									st.notify()
								}
							})
							if st.DebugMode {
								for _, d := range []string{"micro", "compact", "body", "operate"} {
									dd := d
									wave1PillKey(tok, pfx+":density:"+dd, dd, st.Density == dd, func() {
										st.Density = dd
										bumpRev(st.Rev)
										if st.OnChange != nil {
											st.OnChange()
										}
									})
								}
							}
							wave1PillKey(tok, pfx+":include-zero", "含空白", st.IncludeZero, func() {
								st.IncludeZero = !st.IncludeZero
								st.notify()
							})
						})
					})
				})
			}
			if mobile {
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
					z1()
					z2()
				})
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(float32(tok.Spacing8))).Children(func() {
					z1()
					z2()
				})
			}
		}

		// Integrated volume-budget & dead-volume scrub strip directly ABOVE the dilution ladder.
		// The ScrubTrack sits outside wave1Show(st.Rev) so dragging updates the ladder live without unmounting.
		renderBudgetSummary := func() {
			wave1Show(st.Rev, func() {
				if len(st.Steps) == 0 {
					return
				}
				totalDil := 0.0
				totalPrep := 0.0
				for _, stp := range st.Steps {
					totalDil += stp.DiluentUL
					totalPrep += stp.RetainedUL + stp.DiscardUL
				}
				stockIn := st.Steps[0].TransferUL
				parts := []string{
					fmt.Sprintf("总配制 %s µL", formatPipetteUL(totalPrep)),
					fmt.Sprintf("母液 %s µL", formatPipetteUL(stockIn)),
					fmt.Sprintf("稀释液 %s µL", formatPipetteUL(totalDil)),
				}
				if st.DeadVolumeUL > 0 {
					parts = append(parts, fmt.Sprintf("死体积 %s µL/级", formatPipetteUL(st.DeadVolumeUL)))
				}
				if st.TotalDiscardUL > 0 {
					parts = append(parts, fmt.Sprintf("弃液 %s µL", formatPipetteUL(st.TotalDiscardUL)))
				}
				ui.Text(strings.Join(parts, " · ")).ContentTransition(motion.NumericRoll()).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
		}

		if !st.ReadOnly {
			applyOverfillPct := func(pct float64, commit bool) {
				if pct < 0 {
					return
				}
				base := st.StepVolumeUL
				if base <= 0 {
					base = 100
				}
				dead := math.Round(base*(pct/100.0)*100) / 100
				st.deadParseErr = ""
				st.DeadVolumeUL = dead
				if !st.isFieldFocused("死体积 µL") {
					st.deadDraft.Set(formatFloatCleanZero(dead))
				}
				if commit {
					st.notify()
				} else {
					st.Recompute()
					bumpRev(st.Rev)
				}
			}
			stripAttrs := []s.Attr{
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.RecessedWell),
				s.BorderWidth(0),
				s.Gap(float32(tok.Spacing8)),
			}
			renderScrub := func() {
				scrubWrap := []s.Attr{
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
				}
				if mobile {
					scrubWrap = append(scrubWrap, s.Width(s.Fill))
				} else {
					scrubWrap = append(scrubWrap, s.Grow(1), s.MinWidth(200), s.MaxWidth(300))
				}
				ui.Row().Style(scrubWrap...).Children(func() {
					ui.Text("余量").Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
						s.NoShrink(true),
					)
					interact.ScrubTrack(
						tok,
						st.overfillSig,
						interact.WithScrubTrackLabel("稀释余量"),
						interact.WithScrubTrackMode(interact.ScrubTrackOverfill),
						interact.WithScrubTrackSize(0, float32(tok.Spacing16)),
						interact.WithScrubTrackConstraint(OverfillScrubConstraintFor(st.derivedOverfillPct(), st.ReadOnly)),
						interact.WithScrubTrackController(ensureInteractCtrl(&st.interactCtrl)),
						interact.WithScrubTrackValueLabel(true),
						interact.WithScrubTrackHooks(interact.DragHooks[float64]{
							OnPreview: func(cur float64) {
								applyOverfillPct(cur, false)
							},
							OnCommit: func(_, final float64) {
								applyOverfillPct(final, true)
							},
							OnCancel: func(start float64) {
								st.overfillSig.Set(start)
								applyOverfillPct(start, false)
							},
						}),
					)
				})
			}
			if mobile {
				ui.Column().Style(stripAttrs...).Children(func() {
					renderBudgetSummary()
					renderScrub()
				})
			} else {
				stripAttrs = append(stripAttrs, s.Align(s.Center))
				ui.Row().Style(stripAttrs...).Children(func() {
					renderBudgetSummary()
					ui.Spacer()
					renderScrub()
				})
			}
		} else {
			renderBudgetSummary()
		}

		wave1Show(st.Rev, func() {
			// SCI-005.5 3-tier bench dilution table: P1 (移入 / 稀释液) | P2 (目标浓度) | P3 collapsible (保留 / 移出 / 弃液)
			top := st.TopConc
			if len(st.Steps) == 0 {
				ui.Text("暂无梯度").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.TextMuted))
				return
			}
			showP3 := st.ShowDerivedDetails
			concW := float32(88)
			transferW := float32(196)
			diluentW := float32(88)
			retainedW := float32(84)
			discardW := float32(92)
			densityW := float32(tok.Spacing48) * 2
			if showP3 {
				concW = 84
				diluentW = 84
				densityW = float32(tok.Spacing48)
			}
			cols := []wave1BenchCol{
				{Label: "梯度", Grow: 1},
				{Label: "目标浓度", Width: concW, End: true, Tier: "p2"},
				{Label: "移入", Width: transferW, End: true, Tier: "p1"},
				{Label: "稀释液", Width: diluentW, End: true, Tier: "p1"},
			}
			if showP3 {
				cols = append(cols,
					wave1BenchCol{Label: "保留", Width: retainedW, End: true, Tier: "p3"},
					wave1BenchCol{Label: "移出/弃液", Width: discardW, End: true, Tier: "p3"},
				)
			}
			nonBlankCount := 0
			for _, step := range st.Steps {
				if !isBlankStepLabel(step.Label) {
					nonBlankCount++
				}
			}
			nonBlankIdx := 0
			wave1BenchTable(tok, func() {
				if !mobile {
					wave1BenchTableHeader(tok, cols)
				}
				for idx, step := range st.Steps {
					stp := step
					blank := isBlankStepLabel(stp.Label)
					stepCobaltAlpha := float32(0.90)
					if !blank {
						if nonBlankCount > 1 {
							t := float32(nonBlankIdx) / float32(nonBlankCount-1)
							stepCobaltAlpha = 0.90 - t*(0.90-0.24)
						}
						nonBlankIdx++
					}
					frac := 0.0
					if top > 0 && stp.Concentration > 0 {
						frac = stp.Concentration / top
					}
					barFrac := frac
					if barFrac < 0.04 && stp.Concentration > 0 {
						barFrac = 0.04
					}
					if blank {
						barFrac = 0.02
					}
					concText := formatFloatCleanZero(stp.Concentration) + " " + st.ConcUnit
					if blank {
						concText = "0 " + st.ConcUnit
					}
					transferText := "—"
					if !blank {
						if idx == 0 {
							if st.StockConc > 0 && math.Abs(st.StockConc-st.TopConc) < 1e-12 {
								transferText = fmt.Sprintf("直接取起始液 %s µL", formatPipetteUL(stp.TransferUL))
							} else {
								s1StockConc := st.StockConc
								if s1StockConc <= 0 {
									s1StockConc = st.TopConc * st.DilutionFactor
								}
								transferText = fmt.Sprintf("母液(%s %s) %s µL", formatFloatCleanZero(s1StockConc), st.ConcUnit, formatPipetteUL(stp.TransferUL))
							}
						} else {
							transferText = fmt.Sprintf("%s µL", formatPipetteUL(stp.TransferUL))
						}
					}
					diluentText := fmt.Sprintf("%s µL", formatPipetteUL(stp.DiluentUL))
					meterCol := tok.InfoText.Alpha(stepCobaltAlpha)
					if blank {
						meterCol = tok.TextMuted.Alpha(0.28)
					} else if stp.MicroPipetteWarn {
						meterCol = tok.Warning
					}

					ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Gap(float32(tok.Spacing4))).Children(func() {
						if mobile {
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Text(stp.Label).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
								wave1P2Text(tok, concText)
								ui.Spacer()
								if !compact {
									wave1P1Text(tok, "移入 "+transferText)
									wave1P1Text(tok, "稀释液 "+diluentText)
								}
							})
							if showP3 && !compact {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
									wave1P2Text(tok, fmt.Sprintf("保留 %s µL", formatPipetteUL(stp.RetainedUL)))
									if stp.DiscardUL > 0 {
										wave1P2Text(tok, fmt.Sprintf("弃液 %s µL", formatPipetteUL(stp.DiscardUL)))
									}
								})
							}
						} else {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text(stp.Label).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.Width(72), s.SingleLine(true), s.NoShrink(true))
									geo.DensityMeter(tok, float32(barFrac),
										geo.WithDensityStyle(geo.DensityFluid),
										geo.WithDensityWidth(densityW),
										geo.WithDensityHeight(float32(tok.Spacing8)),
										geo.WithDensityColor(meterCol),
										geo.WithDensityLabel(stp.Label+" 浓度比例"),
									)
								})
								ui.Row().Style(s.Width(concW), s.NoShrink(true), s.Justify(s.End)).Children(func() {
									wave1P2Text(tok, concText)
								})
								ui.Row().Style(s.Width(transferW), s.NoShrink(true), s.Justify(s.End)).Children(func() {
									if compact {
										wave1P2Text(tok, "—")
									} else {
										wave1P1Text(tok, transferText)
									}
								})
								ui.Row().Style(s.Width(diluentW), s.NoShrink(true), s.Justify(s.End)).Children(func() {
									if compact {
										wave1P2Text(tok, "—")
									} else {
										wave1P1Text(tok, diluentText)
									}
								})
								if showP3 {
									ui.Row().Style(s.Width(retainedW), s.NoShrink(true), s.Justify(s.End)).Children(func() {
										wave1P2Text(tok, fmt.Sprintf("保留 %s µL", formatPipetteUL(stp.RetainedUL)))
									})
									ui.Row().Style(s.Width(discardW), s.NoShrink(true), s.Justify(s.End)).Children(func() {
										if stp.DiscardUL > 0 {
											wave1P2Text(tok, fmt.Sprintf("弃液 %s µL", formatPipetteUL(stp.DiscardUL)))
										} else {
											wave1P2Text(tok, "—")
										}
									})
								}
							})
						}
						if stp.FinalSolventPct > 0 && !compact {
							solvCol := tok.TextMuted
							if st.MaxSolventPct > 0 && stp.FinalSolventPct > st.MaxSolventPct {
								solvCol = tok.WarningText
							}
							solvLabel := strings.TrimSpace(st.StockSolvent)
							if solvLabel != "" {
								solvLabel = " " + solvLabel
							}
							ui.Text(fmt.Sprintf("溶剂 %s%%%s", formatFloatCleanZero(stp.FinalSolventPct), solvLabel)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(solvCol), s.SingleLine(true))
						}
						if len(stp.MappedWells) > 0 {
							ui.Text(strings.Join(stp.MappedWells, ",")).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
						}
						if showP3 && idx < len(st.Steps)-1 && stp.TransferOutUL > 0 {
							ui.Text(fmt.Sprintf("↓ 移出 %s µL 至下一梯度", formatPipetteUL(stp.TransferOutUL))).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
						}
					})
					if idx < len(st.Steps)-1 {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
					}
				}
			})
		})
	})
}

func renderSerialDilutionCompact(tok tokens.Tokens, st *SerialDilutionBlockState, mobile bool) ui.Element {
	unit := st.ConcUnit
	if unit == "" {
		unit = "ng/mL"
	}
	headerFn := func() compactZoomHeader {
		title := st.Title
		if title == "" {
			title = "系列稀释"
		}
		sub := fmt.Sprintf("顶浓度 %s %s · %d 级 · 每步 %s µL",
			formatFloatCleanZero(st.TopConc), unit, st.StepCount, formatFloatCleanZero(st.StepVolumeUL))
		if st.DeadVolumeUL > 0 {
			sub += fmt.Sprintf(" · 死体积 %s µL", formatFloatCleanZero(st.DeadVolumeUL))
		}
		badgeLbl := fmt.Sprintf("1:%s", formatFloatCleanZero(st.DilutionFactor))
		badgeTone := "accent"
		if st.ValidationErr != "" {
			badgeLbl = "参数有误"
			badgeTone = "danger"
		}
		return compactZoomHeader{
			Title:               title,
			Subtitle:            sub,
			BadgeLabel:          badgeLbl,
			BadgeTone:           badgeTone,
			HideHeaderToggle:    st.HideHeaderToggle,
			ReplaceCompactBadge: st.ReplaceCompactBadge,
			CompactHeaderExtra:  st.CompactHeaderExtra,
		}
	}

	return renderCompactZoomCard(
		tok,
		st.keyPrefix(true),
		st.Rev,
		headerFn,
		st.Expanded,
		st.ReadOnly,
		func() bool { return st.DebugMode },
		func() {
			wave1Show(st.Rev, func() {
				if st.ValidationErr != "" {
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Children(func() {
						ui.Text(st.ValidationErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
					})
					return
				}
				if len(st.Steps) == 0 {
					ui.Text("暂无梯度").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					return
				}
				lowConc := st.Steps[len(st.Steps)-1].Concentration
				for i := len(st.Steps) - 1; i >= 0; i-- {
					if !isBlankStepLabel(st.Steps[i].Label) {
						lowConc = st.Steps[i].Concentration
						break
					}
				}
				var transferTxt, dilTxt string
				if len(st.Steps) > 1 {
					transferTxt = formatVolumeSmart(st.Steps[1].TransferUL)
					dilTxt = formatVolumeSmart(st.Steps[1].DiluentUL)
				} else {
					transferTxt = formatVolumeSmart(st.Steps[0].TransferUL)
					dilTxt = formatVolumeSmart(st.Steps[0].DiluentUL)
				}
				stockTotal := st.Steps[0].TransferUL
				dilTotal := 0.0
				for _, stp := range st.Steps {
					dilTotal += stp.DiluentUL
				}
				rangeLabel := "浓度跨度"
				if unit != "" {
					rangeLabel = fmt.Sprintf("浓度跨度 (%s)", unit)
				}
				renderCompactMetricItems(tok, mobile,
					compactMetricItem{Label: rangeLabel, Value: fmt.Sprintf("%s → %s", formatFloatCleanZero(st.TopConc), formatFloatCleanZero(lowConc)), Emphasize: true},
					compactMetricItem{Label: "总母液", Value: formatVolumeSmart(stockTotal)},
					compactMetricItem{Label: "总稀释液", Value: formatVolumeSmart(dilTotal)},
					compactMetricItem{Label: "单级移入", Value: transferTxt},
					compactMetricItem{Label: "单级稀释液", Value: dilTxt},
				)
				nonBlankCount := 0
				for _, stp := range st.Steps {
					if !isBlankStepLabel(stp.Label) {
						nonBlankCount++
					}
				}
				nonBlankIdx := 0
				ratioSegs := make([]geo.RatioSegment, 0, len(st.Steps))
				segFrac := float32(1) / float32(len(st.Steps))
				for _, stp := range st.Steps {
					blank := isBlankStepLabel(stp.Label)
					alpha := float32(0.90)
					if !blank {
						if nonBlankCount > 1 {
							t := float32(nonBlankIdx) / float32(nonBlankCount-1)
							alpha = 0.90 - t*(0.90-0.24)
						}
						nonBlankIdx++
					}
					col := tok.InfoText.Alpha(alpha)
					if blank {
						col = tok.RecessedWell
					}
					ratioSegs = append(ratioSegs, geo.RatioSegment{
						Fraction: segFrac,
						Color:    col,
						Label:    stp.Label,
					})
				}
				geo.RatioBar(tok, ratioSegs, geo.WithRatioHeight(float32(tok.Spacing8)*0.75), geo.WithRatioLabel("稀释梯度比例"))
				if st.HasMicroWarn() {
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Children(func() {
						ui.Text("微体积警报 (< 2 µL)：移液体积过小，建议增加中间稀释或增大每步体积").Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
						)
					})
				}
			})
		},
		func() {
			if st.ConcUnit != "" && st.unitDraft.Peek() != st.ConcUnit {
				st.unitDraft.Set(st.ConcUnit)
			}
			ui.Watch(st.unitDraft.Get, func(next, _ string) {
				if next != "" && next != st.ConcUnit {
					st.ConcUnit = next
					st.notify()
				}
			})
			pfx := st.keyPrefix(true)
			field := func(label string, sig *ui.Signal[string], placeholder string, apply func(string, bool)) {
				key := pfx + ":" + label
				wave1FieldPair(tok, label, func() {
					wave1CompactInputWith(key, sig, placeholder, float32(tok.Spacing48)+float32(tok.Spacing24), tok, wave1InputOpts{
						OnChange: func(v string) { apply(v, false) },
						OnCommit: func(v string) { apply(v, true) },
						OnFocus:  func(focused bool) { st.setFocusedKey(key, focused) },
					})
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				field("起始浓度", st.topDraft, "", st.applyTopConc)
				components.SelectQuiet(st.unitDraft, serialConcUnitOptions(st.ConcUnit), "浓度单位").Key(pfx + ":unit")
				field("稀释倍数", st.factorDraft, "", st.applyFactor)
				field("步数", st.stepsDraft, "", st.applySteps)
				field("每步 µL", st.volDraft, "", st.applyStepVol)
				field("死体积 µL", st.deadDraft, "", st.applyDeadVol)
				field("母液浓度", st.stockConcDraft, "选填", st.applyStockConc)
				wave1Show(st.Rev, func() {
					wave1PillKey(tok, pfx+":include-zero", "含空白", st.IncludeZero, func() {
						st.IncludeZero = !st.IncludeZero
						st.notify()
					})
				})
			})
			_ = mobile
		},
		st.CompactFooter,
	)
}
