package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/geo"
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
	SourceInputMode  string // "" | "hemocytometer" | "direct"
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
	focusedKey         string
	countParseErr      string
	deadParseErr       string
	dilutParseErr      string
	stockConcErr       string
	targetCellsErr     string
	volPerWellErr      string
	overageErr         string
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

func (st *CellSeedingBlockState) setFocusedKey(key string, focused bool) {
	if focused {
		st.focusedKey = key
	} else if st.focusedKey == key {
		st.focusedKey = ""
	}
}

func (st *CellSeedingBlockState) isAnyFocused(keys ...string) bool {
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

func floatPtrEqual(a, b *float64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

// SyncFromExternal refreshes drafts when external edits (e.g. Undo/Redo or YAML load) update inputs.
// Actively focused inputs and unresolved parse errors on unchanged fields are never clobbered by self-echoes.
func (st *CellSeedingBlockState) SyncFromExternal(countIn scimath.CellCountInput, seedIn scimath.CellSeedingInput) {
	if st == nil {
		return
	}
	prevCount := st.CountInput
	prevSeed := st.SeedingInput
	st.CountInput = countIn
	st.SeedingInput = seedIn
	st.paramParseErr = ""
	st.ensureDrafts()

	if !intSlicesEqual(prevCount.SquareCounts, countIn.SquareCounts) || st.countParseErr == "" {
		st.countParseErr = ""
		if !st.isAnyFocused("seed-sq:"+st.ID, "seed-compact-sq:"+st.ID) {
			st.squareDraft.Set(formatIntSlice(countIn.SquareCounts))
		}
	}
	if !intSlicesEqual(prevCount.DeadCounts, countIn.DeadCounts) || st.deadParseErr == "" {
		st.deadParseErr = ""
		if !st.isAnyFocused("seed-dead:" + st.ID) {
			st.deadDraft.Set(formatIntSlice(countIn.DeadCounts))
		}
	}
	if prevCount.DilutionFactor != countIn.DilutionFactor || st.dilutParseErr == "" {
		st.dilutParseErr = ""
		if !st.isAnyFocused("seed-dil:"+st.ID, "seed-compact-dil:"+st.ID) {
			st.dilutDraft.Set(formatFloatClean(countIn.DilutionFactor))
		}
	}
	if !floatPtrEqual(prevSeed.ActualStockCellsPerML, seedIn.ActualStockCellsPerML) || st.stockConcErr == "" {
		st.stockConcErr = ""
		if !st.isAnyFocused("seed-conc:" + st.ID) {
			st.stockConcDraft.Set(formatOptionalStockConc(seedIn.ActualStockCellsPerML))
		}
	}
	if prevSeed.TargetCellsPerWell != seedIn.TargetCellsPerWell || st.targetCellsErr == "" {
		st.targetCellsErr = ""
		if !st.isAnyFocused("seed-target:"+st.ID, "seed-compact-target:"+st.ID) {
			st.targetCellsDr.Set(formatFloatClean(seedIn.TargetCellsPerWell))
		}
	}
	if prevSeed.VolumePerWellUL != seedIn.VolumePerWellUL || st.volPerWellErr == "" {
		st.volPerWellErr = ""
		if !st.isAnyFocused("seed-vol:"+st.ID, "seed-compact-vol:"+st.ID) {
			st.volPerWellDr.Set(formatFloatClean(seedIn.VolumePerWellUL))
		}
	}
	if prevSeed.OveragePct != seedIn.OveragePct || st.overageErr == "" {
		st.overageErr = ""
		if !st.isAnyFocused("seed-overage:"+st.ID, "seed-compact-overage:"+st.ID) {
			st.overageDr.Set(formatFloatCleanZero(seedIn.OveragePct))
		}
	}
	if prevSeed.TargetWellCount != seedIn.TargetWellCount || st.manualParseErr == "" {
		st.manualParseErr = ""
		if seedIn.TargetWellCount > 0 && !st.isAnyFocused("seed:"+st.ID+":manual-wells", "seed-compact-wells:"+st.ID) {
			st.manualCountDr.Set(strconv.Itoa(seedIn.TargetWellCount))
		}
	}
	if st.explicitParseErr == "" && !st.isAnyFocused("seed:"+st.ID+":explicit-wells") {
		st.explicitWellsDraft.Set(formatWellCSV(st.TargetRef.ExplicitWells))
	}
	if !st.isAnyFocused("seed:"+st.ID+":manual-wells", "seed:"+st.ID+":explicit-wells") {
		bumpRev(st.bindingRev)
	}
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
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	if v == 0 {
		return "0"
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
	for _, msg := range []string{
		st.ValidationErr,
		st.manualParseErr,
		st.explicitParseErr,
		st.countParseErr,
		st.deadParseErr,
		st.dilutParseErr,
		st.stockConcErr,
		st.targetCellsErr,
		st.volPerWellErr,
		st.overageErr,
		st.paramParseErr,
	} {
		if strings.TrimSpace(msg) != "" {
			return msg
		}
	}
	return ""
}

func intSlicesEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (st *CellSeedingBlockState) applyStockConc(raw string, commit bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		changed := st.SeedingInput.ActualStockCellsPerML != nil || st.stockConcErr != ""
		if commit {
			trimDraftOnCommit(st.stockConcDraft)
		}
		st.stockConcErr = ""
		st.SeedingInput.ActualStockCellsPerML = nil
		if changed {
			bumpRev(st.Rev)
			if st.OnChange != nil {
				st.OnChange()
			}
		}
		return
	}
	v, ok := parseFiniteFloat(trimmed)
	if !ok || v <= 0 {
		if st.stockConcErr != "实测原液浓度必须大于 0" {
			st.stockConcErr = "实测原液浓度必须大于 0"
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.stockConcDraft)
	}
	changed := st.stockConcErr != "" || st.SeedingInput.ActualStockCellsPerML == nil || *st.SeedingInput.ActualStockCellsPerML != v
	st.stockConcErr = ""
	st.SeedingInput.ActualStockCellsPerML = &v
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *CellSeedingBlockState) applySquareCounts(raw string, commit bool) {
	sq, ok := parseIntCSV(raw)
	if !ok {
		if st.countParseErr != "活细胞计数字段必须为非负整数" {
			st.countParseErr = "活细胞计数字段必须为非负整数"
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.squareDraft)
	}
	changed := st.countParseErr != "" || !intSlicesEqual(st.CountInput.SquareCounts, sq)
	st.countParseErr = ""
	st.CountInput.SquareCounts = sq
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *CellSeedingBlockState) applyDeadCounts(raw string, commit bool) {
	dc, ok := parseIntCSV(raw)
	if !ok {
		if st.deadParseErr != "死细胞计数字段必须为非负整数" {
			st.deadParseErr = "死细胞计数字段必须为非负整数"
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.deadDraft)
	}
	changed := st.deadParseErr != "" || !intSlicesEqual(st.CountInput.DeadCounts, dc)
	st.deadParseErr = ""
	st.CountInput.DeadCounts = dc
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *CellSeedingBlockState) applyDilution(raw string, commit bool) {
	df, ok := parseFiniteFloat(raw)
	if !ok || df <= 0 {
		if st.dilutParseErr != "稀释倍数必须大于 0" {
			st.dilutParseErr = "稀释倍数必须大于 0"
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.dilutDraft)
	}
	changed := st.dilutParseErr != "" || st.CountInput.DilutionFactor != df
	st.dilutParseErr = ""
	st.CountInput.DilutionFactor = df
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *CellSeedingBlockState) applyTargetCells(raw string, commit bool) {
	v, ok := parseFiniteFloat(raw)
	if !ok || v <= 0 {
		if st.targetCellsErr != "每孔目标细胞数必须大于 0" {
			st.targetCellsErr = "每孔目标细胞数必须大于 0"
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.targetCellsDr)
	}
	changed := st.targetCellsErr != "" || st.SeedingInput.TargetCellsPerWell != v
	st.targetCellsErr = ""
	st.SeedingInput.TargetCellsPerWell = v
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *CellSeedingBlockState) applyVolPerWell(raw string, commit bool) {
	v, ok := parseFiniteFloat(raw)
	if !ok || v <= 0 {
		if st.volPerWellErr != "单孔接种体积必须大于 0" {
			st.volPerWellErr = "单孔接种体积必须大于 0"
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.volPerWellDr)
	}
	changed := st.volPerWellErr != "" || st.SeedingInput.VolumePerWellUL != v
	st.volPerWellErr = ""
	st.SeedingInput.VolumePerWellUL = v
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *CellSeedingBlockState) applyOverage(raw string, commit bool) {
	v, ok := parseFiniteFloat(raw)
	if !ok || v < 0 {
		if st.overageErr != "配制余量百分比不能为负" {
			st.overageErr = "配制余量百分比不能为负"
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.overageDr)
	}
	changed := st.overageErr != "" || st.SeedingInput.OveragePct != v
	st.overageErr = ""
	st.SeedingInput.OveragePct = v
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *CellSeedingBlockState) applyManualCount(raw string, commit bool) {
	n, ok := parseStrictPositiveInt(raw)
	if !ok {
		changed := st.manualParseErr != "目标孔数必须为大于 0 的整数"
		st.manualParseErr = "目标孔数必须为大于 0 的整数"
		if changed {
			bumpRev(st.Rev)
		}
		return
	}
	if commit {
		trimDraftOnCommit(st.manualCountDr)
	}
	changed := st.manualParseErr != "" || st.SeedingInput.TargetWellCount != n
	st.manualParseErr = ""
	st.SeedingInput.TargetWellCount = n
	if changed {
		bumpRev(st.Rev)
		if st.OnChange != nil {
			st.OnChange()
		}
	}
}

func (st *CellSeedingBlockState) applyExplicitWells(raw string) {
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

// Evaluate runs the authoritative Core computation for the current state,
// resolving TargetWellCount strictly from explicit container binding or manual count.
func localizeCellSeedingErrorZH(msg string) string {
	lower := strings.ToLower(strings.TrimSpace(msg))
	switch {
	case strings.Contains(lower, "stock too dilute"):
		var need, total float64
		if _, err := fmt.Sscanf(msg, "stock too dilute: need %f uL stock but total suspension is only %f uL", &need, &total); err == nil {
			return fmt.Sprintf("母液浓度过稀：需取原悬液 %s µL，超过总混悬液 %s µL；请浓缩原液或下调每孔目标细胞数", formatFloatCleanZero(need), formatFloatCleanZero(total))
		}
		return "母液浓度过稀：所需原悬液体积超过总混悬液体积；请浓缩原液或下调每孔目标细胞数"
	case strings.Contains(lower, "insufficient stock volume"):
		var need, avail float64
		if _, err := fmt.Sscanf(msg, "insufficient stock volume: need %f uL stock but only %f uL available", &need, &avail); err == nil {
			return fmt.Sprintf("可用原液体积不足：需取原悬液 %s µL，但仅可用 %s µL；请补充原液或下调目标孔数", formatFloatCleanZero(need), formatFloatCleanZero(avail))
		}
		return "可用原液体积不足：请补充原液或下调目标孔数"
	case strings.Contains(lower, "target cells per well"):
		return "每孔目标细胞数必须大于 0"
	case strings.Contains(lower, "volume per well"):
		return "单孔接种体积必须大于 0"
	case strings.Contains(lower, "target well count"):
		return "目标孔数必须大于 0"
	case strings.Contains(lower, "overage percent"):
		return "配制余量百分比不能为负"
	case strings.Contains(lower, "min pipette threshold"):
		return "最小移液提醒阈值必须为有效有限数值"
	case strings.Contains(lower, "available stock volume"):
		return "可用原液体积不能为负"
	case strings.Contains(lower, "actual stock cells/ml"):
		return "实测活细胞浓度必须大于 0"
	default:
		return msg
	}
}

func localizeCellSeedingWarningZH(msg string) string {
	lower := strings.ToLower(strings.TrimSpace(msg))
	switch {
	case strings.Contains(lower, "stock suspension volume") && strings.Contains(lower, "below"):
		var vol, thr float64
		if _, err := fmt.Sscanf(msg, "stock suspension volume %f uL is below %f uL pipette threshold", &vol, &thr); err == nil {
			return fmt.Sprintf("原细胞悬液取用量 %s µL 低于 %s µL 移液提醒阈值，建议先做中间稀释或提高配制余量", formatFloatCleanZero(vol), formatFloatCleanZero(thr))
		}
		return "原细胞悬液取用量低于最小移液提醒阈值，建议先做中间稀释或提高配制余量"
	case strings.Contains(lower, "no live square counts"):
		return "尚未录入血球计数大格活细胞数"
	case strings.Contains(lower, "dead counts length"):
		return "死细胞计数格数必须与活细胞计数格数一致"
	case strings.Contains(lower, "dilution factor"):
		return "稀释倍数必须大于 0"
	case strings.Contains(lower, "chamber volume"):
		return "计数腔体积必须大于 0"
	case strings.Contains(lower, "viability warning threshold"):
		return "活率预警阈值必须为有效有限数值"
	case strings.Contains(lower, "negative square count"):
		return "活细胞计数不能为负数"
	case strings.Contains(lower, "negative dead count"):
		return "死细胞计数不能为负数"
	case strings.Contains(lower, "no cells observed"):
		return "未观察到细胞，无法判定活率"
	case strings.Contains(lower, "viability") && strings.Contains(lower, "below"):
		var pct, thr float64
		if _, err := fmt.Sscanf(msg, "viability %f%% below %f%% threshold", &pct, &thr); err == nil {
			return fmt.Sprintf("活率 %.1f%% 低于设定警戒阈值 %.1f%%", pct, thr)
		}
		return "活率低于设定警戒阈值"
	default:
		return msg
	}
}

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
	if len(countRes.Warnings) > 0 {
		loc := make([]string, len(countRes.Warnings))
		for i, w := range countRes.Warnings {
			loc[i] = localizeCellSeedingWarningZH(w)
		}
		countRes.Warnings = loc
	}
	if seedRes.ErrorMsg != "" {
		seedRes.ErrorMsg = localizeCellSeedingErrorZH(seedRes.ErrorMsg)
	}
	if len(seedRes.Warnings) > 0 {
		loc := make([]string, len(seedRes.Warnings))
		for i, w := range seedRes.Warnings {
			loc[i] = localizeCellSeedingWarningZH(w)
		}
		seedRes.Warnings = loc
	}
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

func (st *CellSeedingBlockState) effectiveSourceInputMode() string {
	if st != nil {
		switch strings.ToLower(strings.TrimSpace(st.SourceInputMode)) {
		case "hemocytometer", "direct":
			return strings.ToLower(strings.TrimSpace(st.SourceInputMode))
		}
	}
	if st != nil && st.SeedingInput.ActualStockCellsPerML != nil && *st.SeedingInput.ActualStockCellsPerML > 0 {
		return "direct"
	}
	return "hemocytometer"
}

func cellSeedingConcSource(st *CellSeedingBlockState, countRes scimath.CellCountResult) (float64, string, bool) {
	if st != nil && st.SourceInputMode == "hemocytometer" {
		if countRes.HasCount && countRes.ViableCellsPerML > 0 {
			return countRes.ViableCellsPerML, "血球计数测算", true
		}
		return 0, "", false
	}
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
						s.Background(tok.RecessedWell),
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
						s.Background(tok.RecessedWell),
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
			fieldInput := func(key string, sig *ui.Signal[string], ph string, w float32, apply func(string, bool)) {
				wave1CompactInputWith(key, sig, ph, w, tok, wave1InputOpts{
					OnChange: func(raw string) { apply(raw, false) },
					OnCommit: func(raw string) { apply(raw, true) },
					OnFocus:  func(focused bool) { st.setFocusedKey(key, focused) },
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1FieldPair(tok, "活细胞浓度 (cells/mL)", func() {
					fieldInput("seed-conc:"+st.ID, st.stockConcDraft, "留空则按血球计数", 110, st.applyStockConc)
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1GrowFieldPair(tok, "各大格活细胞", 160, func() {
					fieldInput("seed-compact-sq:"+st.ID, st.squareDraft, "如 75, 76, 74, 75", 0, st.applySquareCounts)
				})
				wave1FieldPair(tok, "稀释倍数", func() {
					fieldInput("seed-compact-dil:"+st.ID, st.dilutDraft, "1", 52, st.applyDilution)
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1FieldPair(tok, "每孔细胞", func() {
					fieldInput("seed-compact-target:"+st.ID, st.targetCellsDr, "5000", 72, st.applyTargetCells)
				})
				wave1FieldPair(tok, "单孔体积(µL)", func() {
					fieldInput("seed-compact-vol:"+st.ID, st.volPerWellDr, "100", 58, st.applyVolPerWell)
				})
				wave1FieldPair(tok, "余量(%)", func() {
					fieldInput("seed-compact-overage:"+st.ID, st.overageDr, "10", 48, st.applyOverage)
				})
				if st.effectiveSourceMode() == "manual" {
					wave1FieldPair(tok, "孔数", func() {
						fieldInput("seed-compact-wells:"+st.ID, st.manualCountDr, "12", 52, st.applyManualCount)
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
			renderCalcBindingBarWithFocus(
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
				func(raw string) { st.applyExplicitWells(raw) },
				func(raw string) { st.applyManualCount(raw, false) },
				func(key string, focused bool) { st.setFocusedKey(key, focused) },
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
				s.Background(tok.RecessedWell),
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

	fieldInput := func(key string, sig *ui.Signal[string], ph string, w float32, apply func(string, bool)) {
		wave1CompactInputWith(key, sig, ph, w, tok, wave1InputOpts{
			OnChange: func(raw string) { apply(raw, false) },
			OnCommit: func(raw string) { apply(raw, true) },
			OnFocus:  func(focused bool) { st.setFocusedKey(key, focused) },
		})
	}

	zoneCount := func() {
		wrapZone(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("① 细胞来源").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
				if !st.ReadOnly {
					wave1Show(st.Rev, func() {
						wave1SegmentedSwitcher(tok, "seed-src-mode:"+st.ID, "seed-src-pill:"+st.ID, st.effectiveSourceInputMode(), []wave1SegmentOption{
							{Key: "hemocytometer", Label: "血球计数"},
							{Key: "direct", Label: "直录浓度"},
						}, func(next string) {
							if st.effectiveSourceInputMode() == next && st.SourceInputMode == next {
								return
							}
							st.SourceInputMode = next
							if next == "hemocytometer" {
								st.SeedingInput.ActualStockCellsPerML = nil
								st.stockConcErr = ""
								if st.stockConcDraft != nil {
									st.stockConcDraft.Set("")
								}
							}
							bumpRev(st.Rev)
							if st.OnChange != nil {
								st.OnChange()
							}
						})
					})
				}
			})

			if !st.ReadOnly {
				ui.Show(func() bool {
					if st.Rev != nil {
						_ = st.Rev.Get()
					}
					return st.effectiveSourceInputMode() == "hemocytometer"
				}, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							wave1GrowFieldPair(tok, "各大格活细胞", 160, func() {
								fieldInput("seed-sq:"+st.ID, st.squareDraft, "如 75, 76, 74, 75", 0, st.applySquareCounts)
							})
						})
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							wave1GrowFieldPair(tok, "死细胞(可选)", 160, func() {
								fieldInput("seed-dead:"+st.ID, st.deadDraft, "留空为未测", 0, st.applyDeadCounts)
							})
							wave1FieldPair(tok, "稀释倍数 ×", func() {
								fieldInput("seed-dil:"+st.ID, st.dilutDraft, "2 (1:1)", 64, st.applyDilution)
							})
						})
					})
				}, func() {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						wave1GrowFieldPair(tok, "直录浓度 cells/mL", 180, func() {
							fieldInput("seed-direct:"+st.ID, st.stockConcDraft, "如 2e6", 0, st.applyStockConc)
						})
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
			ui.Text("② 接种目标").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
			if !st.ReadOnly {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					wave1FieldPair(tok, "每孔细胞", func() {
						fieldInput("seed-target:"+st.ID, st.targetCellsDr, "5000", 72, st.applyTargetCells)
					})
					wave1FieldPair(tok, "单孔体积(µL)", func() {
						fieldInput("seed-vol:"+st.ID, st.volPerWellDr, "100", 58, st.applyVolPerWell)
					})
					wave1FieldPair(tok, "余量(%)", func() {
						fieldInput("seed-overage:"+st.ID, st.overageDr, "10", 48, st.applyOverage)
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
							stockPct, mediaPct := 0.0, 0.0
							if sRes.TotalSuspensionUL > 0 {
								stockPct = (*sRes.StockSuspensionUL / sRes.TotalSuspensionUL) * 100
								mediaPct = (*sRes.MediaVolumeUL / sRes.TotalSuspensionUL) * 100
							}
							wave1BenchTable(tok, func() {
								wave1BenchTableHeader(tok, []wave1BenchCol{
									{Label: "组分", Grow: 1},
									{Label: "配制用量", Width: 104, End: true, Tier: "p1"},
									{Label: "占比", Width: 64, End: true, Tier: "p2"},
								})
								wave1BenchTableRow(tok, false, s.Transparent, func() {
									ui.Text("原细胞悬液").Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
									ui.Row().Style(s.Width(104), s.NoShrink(true), s.Justify(s.End)).Children(func() {
										wave1P1Text(tok, formatVolumeSmart(*sRes.StockSuspensionUL))
									})
									ui.Row().Style(s.Width(64), s.NoShrink(true), s.Justify(s.End)).Children(func() {
										wave1P2Text(tok, fmt.Sprintf("%.1f%%", stockPct))
									})
								})
								ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
								wave1BenchTableRow(tok, false, s.Transparent, func() {
									ui.Text("培养基").Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text))
									ui.Row().Style(s.Width(104), s.NoShrink(true), s.Justify(s.End)).Children(func() {
										wave1P1Text(tok, formatVolumeSmart(*sRes.MediaVolumeUL))
									})
									ui.Row().Style(s.Width(64), s.NoShrink(true), s.Justify(s.End)).Children(func() {
										wave1P2Text(tok, fmt.Sprintf("%.1f%%", mediaPct))
									})
								})
								ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
								wave1BenchTableRow(tok, true, tok.Elevated, func() {
									ui.Text("总混悬液").Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
									ui.Row().Style(s.Width(104), s.NoShrink(true), s.Justify(s.End)).Children(func() {
										wave1P1Text(tok, formatVolumeSmart(sRes.TotalSuspensionUL))
									})
									ui.Row().Style(s.Width(64), s.NoShrink(true), s.Justify(s.End)).Children(func() {
										wave1P2Text(tok, "100.0%")
									})
								})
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
							s.Background(tok.RecessedWell),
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
