package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type mmRowDraft struct {
	name      *ui.Signal[string]
	perRxn    *ui.Signal[string]
	stockConc *ui.Signal[string]
	finalConc *ui.Signal[string]
	stockPct  *ui.Signal[string]
	targetPct *ui.Signal[string]
}

// MasterMixState drives SC-12 ordered multi-reagent Master Mix planning,
// inline component editing, and step reordering.
type MasterMixState struct {
	ID             string
	Model          asterdoc.MasterMixBlockModel
	Doc            *asterdoc.Document
	ContainerLabel string
	ReadOnly       bool
	Rev            *ui.Signal[uint64]
	OnChange       func()
	FocusedKey     string

	rxnDraft   *ui.Signal[string]
	volDraft   *ui.Signal[string]
	overDraft  *ui.Signal[string]
	overScrub  *ui.Signal[float64]
	rowDrafts   map[string]*mmRowDraft
	parseErr    string
	parseErrSig *ui.Signal[string]
	nextCompID  int
}

func (st *MasterMixState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *MasterMixState) ensureDrafts() {
	if st.rxnDraft == nil {
		n := st.Model.ReactionCount
		if n < 1 {
			n = 1
		}
		st.rxnDraft = ui.NewSignal(strconv.Itoa(n))
	}
	if st.volDraft == nil {
		v := st.Model.ReactionVolUL
		if v <= 0 {
			v = 20
		}
		st.volDraft = ui.NewSignal(mmFmtFloat(v))
	}
	if st.overDraft == nil {
		st.overDraft = ui.NewSignal(mmFmtFloat(st.Model.OveragePct))
	}
	if st.overScrub == nil {
		st.overScrub = ui.NewSignal(clampMMOverage(st.Model.OveragePct))
	}
	if st.parseErrSig == nil {
		st.parseErrSig = ui.NewSignal(st.parseErr)
	}
	if st.rowDrafts == nil {
		st.rowDrafts = map[string]*mmRowDraft{}
	}
	for idx := range st.Model.Components {
		c := &st.Model.Components[idx]
		if strings.TrimSpace(c.ID) == "" {
			c.ID = st.allocCompID()
		}
		if _, ok := st.rowDrafts[c.ID]; !ok {
			st.rowDrafts[c.ID] = newMMRowDraft(*c)
		}
	}
}

func newMMRowDraft(c scimath.MasterMixComponent) *mmRowDraft {
	return &mmRowDraft{
		name:      ui.NewSignal(c.Name),
		perRxn:    ui.NewSignal(mmFmtFloat(c.PerRxnUL)),
		stockConc: ui.NewSignal(mmFmtFloat(c.StockConc)),
		finalConc: ui.NewSignal(mmFmtFloat(c.FinalConc)),
		stockPct:  ui.NewSignal(mmFmtFloat(c.StockPct)),
		targetPct: ui.NewSignal(mmFmtFloat(c.TargetPct)),
	}
}

func (st *MasterMixState) allocCompID() string {
	existing := map[string]bool{}
	for _, c := range st.Model.Components {
		existing[c.ID] = true
	}
	for {
		st.nextCompID++
		cand := fmt.Sprintf("mm-c%d", st.nextCompID)
		if !existing[cand] {
			return cand
		}
	}
}

// SyncFromExternal updates the model from an external reload without clobbering
// an active input draft while the user has focus inside the block.
func (st *MasterMixState) SyncFromExternal(model asterdoc.MasterMixBlockModel, doc *asterdoc.Document) {
	if st == nil {
		return
	}
	st.Doc = doc
	if st.FocusedKey != "" {
		return
	}
	st.Model = model
	st.setParseErr("")
	st.ensureDrafts()
	if model.ReactionCount >= 1 {
		st.rxnDraft.Set(strconv.Itoa(model.ReactionCount))
	}
	if model.ReactionVolUL > 0 {
		st.volDraft.Set(mmFmtFloat(model.ReactionVolUL))
	}
	st.overDraft.Set(mmFmtFloat(model.OveragePct))
	st.overScrub.Set(clampMMOverage(model.OveragePct))
	alive := map[string]bool{}
	for _, c := range model.Components {
		alive[c.ID] = true
		d, ok := st.rowDrafts[c.ID]
		if !ok {
			st.rowDrafts[c.ID] = newMMRowDraft(c)
			continue
		}
		d.name.Set(c.Name)
		d.perRxn.Set(mmFmtFloat(c.PerRxnUL))
		d.stockConc.Set(mmFmtFloat(c.StockConc))
		d.finalConc.Set(mmFmtFloat(c.FinalConc))
		d.stockPct.Set(mmFmtFloat(c.StockPct))
		d.targetPct.Set(mmFmtFloat(c.TargetPct))
	}
	for id := range st.rowDrafts {
		if !alive[id] {
			delete(st.rowDrafts, id)
		}
	}
	bumpRev(st.ensureRev())
}

func (st *MasterMixState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

func (st *MasterMixState) findCompIdx(id string) int {
	id = strings.TrimSpace(id)
	for i := range st.Model.Components {
		if strings.TrimSpace(st.Model.Components[i].ID) == id {
			return i
		}
	}
	return -1
}

func (st *MasterMixState) setFocus(key string, focused bool) {
	if focused {
		st.FocusedKey = key
	} else if st.FocusedKey == key {
		st.FocusedKey = ""
	}
}

func clampMMOverage(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > 40 {
		return 40
	}
	return v
}

func mmFmtFloat(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (st *MasterMixState) setParseErr(msg string) {
	st.parseErr = msg
	if st.parseErrSig != nil && st.parseErrSig.Peek() != msg {
		st.parseErrSig.Set(msg)
	}
}

func (st *MasterMixState) applyReactionCount(raw string, commit bool) {
	if strings.TrimSpace(raw) == "" {
		if commit {
			st.setParseErr("反应数必须为 ≥ 1 的整数")
		}
		return
	}
	n, ok := parseStrictPositiveInt(raw)
	if !ok {
		st.setParseErr("反应数必须为 ≥ 1 的整数")
		return
	}
	st.setParseErr("")
	if st.Model.ReactionCount != n || commit {
		st.Model.ReactionCount = n
		st.touch(true)
	}
}

func (st *MasterMixState) applyReactionVol(raw string, commit bool) {
	if strings.TrimSpace(raw) == "" {
		if commit {
			st.setParseErr("单孔体积必须大于 0 µL")
		}
		return
	}
	v, ok := parseFiniteFloat(raw)
	if !ok || v <= 0 {
		st.setParseErr("单孔体积必须大于 0 µL")
		return
	}
	st.setParseErr("")
	if st.Model.ReactionVolUL != v || commit {
		st.Model.ReactionVolUL = v
		st.touch(true)
	}
}

func (st *MasterMixState) applyOverage(raw string, commit bool) {
	if strings.TrimSpace(raw) == "" {
		if commit {
			st.setParseErr("余量百分比须在 0–100 之间")
		}
		return
	}
	v, ok := parseFiniteFloat(raw)
	if !ok || v < 0 || v > 100 {
		st.setParseErr("余量百分比须在 0–100 之间")
		return
	}
	st.setParseErr("")
	st.overScrub.Set(clampMMOverage(v))
	if st.Model.OveragePct != v || commit {
		st.Model.OveragePct = v
		st.touch(true)
	}
}

// RenderMasterMixBlock renders SC-12 inside a surface container.
func RenderMasterMixBlock(tok tokens.Tokens, st *MasterMixState, mobile bool) ui.Element {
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
		RenderMasterMixContent(tok, st, mobile)
	})
}

// RenderMasterMixContent renders SC-12 configuration controls, geometric ratio bar, and ordered editable rows.
func RenderMasterMixContent(tok tokens.Tokens, st *MasterMixState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	st.ensureDrafts()
	wave1Show(rev, func() {
		plan, resolvedWells := asterdoc.EvalMasterMixBlock(st.Doc, st.Model)

		// Header
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				title := firstNonEmptyViz(st.Model.Title, "Master Mix 配制清单")
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				if len(resolvedWells) > 0 {
					cLabel := strings.TrimSpace(st.ContainerLabel)
					if cLabel == "" {
						cLabel = "关联容器"
					}
					wave1StatusBadge(tok, fmt.Sprintf("联动 %s · %d 孔", cLabel, len(resolvedWells)), "success")
				}
				switch {
				case plan.OverVolume:
					wave1StatusBadge(tok, fmt.Sprintf("超容 +%.1f µL", plan.NonBalanceSumPerRxnUL-plan.ReactionVolUL), "danger")
				case plan.BlockingErr != "":
					wave1StatusBadge(tok, "参数阻断", "danger")
				case plan.LowVolumeWarn:
					wave1StatusBadge(tok, "微体积 <2 µL", "warning")
				default:
					wave1StatusBadge(tok, "体积守恒 ✓", "success")
				}
				ui.Spacer()
				if !st.ReadOnly {
					wave1PillKey(tok, "mm-add:"+st.ID, "+ 添加组分", false, func() {
						id := st.allocCompID()
						ord := len(st.Model.Components) + 1
						comp := scimath.MasterMixComponent{
							ID:        id,
							Name:      fmt.Sprintf("组分 %d", ord),
							Mode:      scimath.MasterMixModeFixedVol,
							StepOrder: ord,
							PerRxnUL:  1.0,
							Role:      "reagent",
						}
						st.Model.Components = append(st.Model.Components, comp)
						st.rowDrafts[id] = newMMRowDraft(comp)
						st.touch(true)
					})
				}
			})
			ui.Text(fmt.Sprintf("%d 反应 · %.1f µL/反应 · +%.0f%%", plan.ReactionCount, plan.ReactionVolUL, plan.OveragePct)).
				Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("单管母液分装").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Text(fmt.Sprintf("%.2f µL/孔", plan.MasterMixPerWellUL)).
					ContentTransition(motion.NumericRoll()).
					Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
				ui.Text(fmt.Sprintf("总 %.1f µL", plan.MasterMixTotalUL)).
					Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			})
		})

		// Interactive parameter bar
		if !st.ReadOnly {
			activeOv := fmt.Sprintf("%.0f", st.Model.OveragePct)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				if st.Model.SourceMode != "bound" {
					rxnKey := "mm-rxn:" + st.ID
					wave1FieldPair(tok, "反应", func() {
						wave1CompactInputWith(rxnKey, st.rxnDraft, "16", 56, tok, wave1InputOpts{
							OnChange: func(v string) { st.applyReactionCount(v, false) },
							OnCommit: func(v string) { st.applyReactionCount(v, true) },
							OnFocus:  func(f bool) { st.setFocus(rxnKey, f) },
						})
					})
				}
				volKey := "mm-vol:" + st.ID
				wave1FieldPair(tok, "单孔µL", func() {
					wave1CompactInputWith(volKey, st.volDraft, "20", 60, tok, wave1InputOpts{
						OnChange: func(v string) { st.applyReactionVol(v, false) },
						OnCommit: func(v string) { st.applyReactionVol(v, true) },
						OnFocus:  func(f bool) { st.setFocus(volKey, f) },
					})
				})
				ovKey := "mm-ov-in:" + st.ID
				wave1FieldPair(tok, "余量%", func() {
					wave1CompactInputWith(ovKey, st.overDraft, "10", 52, tok, wave1InputOpts{
						OnChange: func(v string) { st.applyOverage(v, false) },
						OnCommit: func(v string) { st.applyOverage(v, true) },
						OnFocus:  func(f bool) { st.setFocus(ovKey, f) },
					})
				})
				if !mobile {
					interact.ScrubTrack(
						tok,
						st.overScrub,
						interact.WithScrubTrackLabel("配制余量百分比"),
						interact.WithScrubTrackMode(interact.ScrubTrackOverfill),
						interact.WithScrubTrackSize(108, 18),
						interact.WithScrubTrackValueLabel(false),
						interact.WithScrubTrackConstraint(interact.Constraint{
							Min: 0, Max: 40, HardMin: 0, HardMax: 40,
							HasHardMin: true, HasHardMax: true,
							Step: 1, FineScale: 0.1, Detents: []float64{0, 5, 10, 15, 20},
							Unit: "%",
						}),
						interact.WithScrubTrackHooks(interact.DragHooks[float64]{
							OnPreview: func(v float64) {
								r := math.Round(v)
								st.Model.OveragePct = r
								st.overDraft.Set(mmFmtFloat(r))
								bumpRev(st.ensureRev())
							},
							OnCommit: func(_, v float64) {
								r := math.Round(v)
								st.Model.OveragePct = r
								st.overDraft.Set(mmFmtFloat(r))
								st.setParseErr("")
								st.touch(true)
							},
							OnCancel: func(start float64) {
								st.Model.OveragePct = start
								st.overDraft.Set(mmFmtFloat(start))
								bumpRev(st.ensureRev())
							},
						}),
					)
				}
				wave1SegmentedSwitcher(tok, "mm-ov:"+st.ID, "mm-ov-pill:"+st.ID, activeOv, []wave1SegmentOption{
					{Key: "5", Label: "+5%"},
					{Key: "10", Label: "+10%"},
					{Key: "15", Label: "+15%"},
				}, func(k string) {
					v, ok := parseFiniteFloat(k)
					if !ok {
						return
					}
					st.Model.OveragePct = v
					st.overDraft.Set(mmFmtFloat(v))
					st.overScrub.Set(clampMMOverage(v))
					st.setParseErr("")
					st.touch(true)
				})
			})
		}

		// Fixed-slot parse error banner (never shifts sibling indices or drops input focus)
		ui.Dynamic(func() {
			if msg := st.parseErrSig.Get(); msg != "" {
				wave1StatusBadge(tok, msg, "danger")
			}
		})
		if plan.BlockingErr != "" {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.RecessedWell),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				ui.Text("体积守恒阻断：" + plan.BlockingErr).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
			})
		} else if plan.LowVolumeWarn {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Warning.Alpha(0.08)),
			).Children(func() {
				ui.Text("微体积警示：部分组分总加样量 < 2.0 µL，建议先预稀释工作液或提高反应数/余量比例").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.WarningText))
			})
		}

		// Geometric RatioBar: components + water + hatched overage (red on overflow)
		if len(plan.Rows) > 0 && plan.ReactionVolUL > 0 {
			pal := tokens.CategoricalPalette(tok.Dark)
			segs := make([]geo.RatioSegment, 0, len(plan.Rows)+1)
			if plan.OverVolume && plan.NonBalanceSumPerRxnUL > plan.ReactionVolUL {
				denom := plan.NonBalanceSumPerRxnUL
				for idx, r := range plan.Rows {
					if r.PerRxnUL <= 0 || r.Mode == scimath.MasterMixModeBalanceWater {
						continue
					}
					col := tok.Danger
					if !r.ExcludeFromMasterMix && len(pal) > 0 {
						col = pal[idx%len(pal)]
					}
					segs = append(segs, geo.RatioSegment{
						Fraction: float32((r.PerRxnUL / denom) * (plan.ReactionVolUL / denom)),
						Color:    col,
						Label:    r.Name,
					})
				}
				overflow := plan.NonBalanceSumPerRxnUL - plan.ReactionVolUL
				segs = append(segs, geo.RatioSegment{
					Fraction: float32(overflow / denom),
					Color:    tok.Danger,
					Label:    "超出单孔体积",
				})
				geo.RatioBar(tok, segs,
					geo.WithRatioHeight(float32(tok.Spacing8)),
					geo.WithRatioLabel("Master Mix 组分比例（已超容）"),
				)
			} else {
				for idx, r := range plan.Rows {
					if r.PerRxnUL <= 0 {
						continue
					}
					col := tok.BorderStrong
					switch {
					case r.ExcludeFromMasterMix:
						col = tok.TextMuted.Alpha(0.35)
					case r.Mode == scimath.MasterMixModeBalanceWater:
						if len(pal) > 5 {
							col = pal[5].Alpha(0.55)
						} else {
							col = tok.InfoText.Alpha(0.35)
						}
					case len(pal) > 0:
						col = pal[idx%len(pal)]
					default:
						col = tok.InfoText
					}
					segs = append(segs, geo.RatioSegment{
						Fraction: float32(r.PerRxnUL / plan.ReactionVolUL),
						Color:    col,
						Label:    r.Name,
					})
				}
				barOpts := []geo.RatioOption{
					geo.WithRatioHeight(float32(tok.Spacing8)),
					geo.WithRatioLabel("Master Mix 组分比例"),
				}
				if plan.OveragePct > 0 {
					barOpts = append(barOpts, geo.WithOverfill(float32(plan.OveragePct/100.0)))
				}
				geo.RatioBar(tok, segs, barOpts...)
			}
		}

		// Preserved user StepOrder table with inline component editing
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.PanelRadius)),
			s.Background(tok.Elevated),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Children(func() {
			if !mobile && st.ReadOnly {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing12)),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Background(tok.RecessedWell.Alpha(0.45)),
				).Children(func() {
					ui.Text("组分名称").Style(
						s.Grow(3), s.MinWidth(0),
						s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted),
					)
					ui.Row().Style(s.Width(260), s.NoShrink(true), s.Justify(s.End)).Children(func() {
						ui.Text("单反应 · 总量").Style(
							s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted),
						)
					})
					ui.Row().Style(s.Grow(2), s.MinWidth(0)).Children(func() {
						ui.Text("备注").Style(
							s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted),
						)
					})
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			}

			for idx, r := range plan.Rows {
				i := idx
				row := r
				compIdx := st.findCompIdx(row.ID)
				bg := s.Transparent
				if row.ExcludeFromMasterMix {
					bg = tok.RecessedWell.Alpha(0.55)
				} else if row.LowVolumeWarn {
					bg = tok.Warning.Alpha(0.06)
				}

				if st.ReadOnly && !mobile {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Gap(float32(tok.Spacing12)),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Background(bg),
						wave1InteractiveMicro(tok.SelectedRow),
					).Children(func() {
						ui.Text(fmt.Sprintf("%d. %s", i+1, row.Name)).Style(
							s.Grow(3), s.MinWidth(0),
							s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text),
						)
						ui.Row().Style(s.Width(260), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(fmt.Sprintf("单反应 %.2f µL", row.PerRxnUL)).ContentTransition(motion.NumericRoll()).Style(
								s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true),
							)
							if row.ExcludeFromMasterMix {
								wave1StatusBadge(tok, "单孔单独加入", "neutral")
							} else {
								tone := "info"
								if row.LowVolumeWarn {
									tone = "warning"
								}
								wave1StatusBadge(tok, fmt.Sprintf("总量 %.2f µL", row.TotalUL), tone)
							}
						})
						ui.Row().Style(s.Grow(2), s.MinWidth(0), s.Align(s.Center)).Children(func() {
							if row.Note != "" {
								ui.Text(row.Note).Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							}
						})
					})
				} else {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Gap(float32(tok.Spacing4)),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Background(bg),
					).Children(func() {
						// Top line: human-readable step title + volumes + row actions
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(fmt.Sprintf("%d. %s", i+1, row.Name)).Style(
								s.Grow(1), s.MinWidth(0),
								s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text),
							)
							ui.Text(fmt.Sprintf("单反应 %.2f µL", row.PerRxnUL)).ContentTransition(motion.NumericRoll()).Style(
								s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true),
							)
							if row.ExcludeFromMasterMix {
								wave1StatusBadge(tok, "单孔单独加入", "neutral")
							} else {
								tone := "info"
								if row.LowVolumeWarn {
									tone = "warning"
								}
								wave1StatusBadge(tok, fmt.Sprintf("总量 %.2f µL", row.TotalUL), tone)
							}
							if !st.ReadOnly && compIdx >= 0 {
								ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
									if len(st.Model.Components) > 1 && i > 0 {
										wave1PillKey(tok, fmt.Sprintf("mm-up:%s:%s", st.ID, row.ID), "↑", false, func() {
											swapMasterMixComponents(&st.Model.Components, row.ID, -1)
											st.touch(true)
										})
									}
									if len(st.Model.Components) > 1 && i < len(plan.Rows)-1 {
										wave1PillKey(tok, fmt.Sprintf("mm-dn:%s:%s", st.ID, row.ID), "↓", false, func() {
											swapMasterMixComponents(&st.Model.Components, row.ID, 1)
											st.touch(true)
										})
									}
									wave1PillKey(tok, fmt.Sprintf("mm-excl:%s:%s", st.ID, row.ID), "单孔直加", row.ExcludeFromMasterMix, func() {
										ci := st.findCompIdx(row.ID)
										if ci >= 0 {
											st.Model.Components[ci].ExcludeFromMasterMix = !st.Model.Components[ci].ExcludeFromMasterMix
											st.touch(true)
										}
									})
									if len(st.Model.Components) > 1 {
										wave1PillKey(tok, fmt.Sprintf("mm-del:%s:%s", st.ID, row.ID), "×", false, func() {
											ci := st.findCompIdx(row.ID)
											if ci >= 0 {
												rid := st.Model.Components[ci].ID
												st.Model.Components = append(st.Model.Components[:ci], st.Model.Components[ci+1:]...)
												delete(st.rowDrafts, rid)
												for k := range st.Model.Components {
													st.Model.Components[k].StepOrder = k + 1
												}
												st.touch(true)
											}
										})
									}
								})
							}
						})

						// Inline atomic editor strip
						if !st.ReadOnly && compIdx >= 0 {
							draft := st.rowDrafts[row.ID]
							comp := st.Model.Components[compIdx]
							curMode := comp.Mode
							if curMode == "" {
								curMode = scimath.MasterMixModeFixedVol
							}
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								nKey := fmt.Sprintf("mm-name:%s:%s", st.ID, row.ID)
								wave1FieldPair(tok, "名称", func() {
									wave1CompactInputWith(nKey, draft.name, "组分名", 118, tok, wave1InputOpts{
										OnChange: func(v string) {
											ci := st.findCompIdx(row.ID)
											if ci >= 0 && strings.TrimSpace(v) != "" {
												st.Model.Components[ci].Name = strings.TrimSpace(v)
												st.touch(true)
											}
										},
										OnCommit: func(v string) {
											ci := st.findCompIdx(row.ID)
											if ci >= 0 {
												if strings.TrimSpace(v) == "" {
													st.setParseErr("组分名称不能为空")
													st.touch(false)
													return
												}
												st.setParseErr("")
												st.Model.Components[ci].Name = strings.TrimSpace(v)
												st.touch(true)
											}
										},
										OnFocus: func(f bool) { st.setFocus(nKey, f) },
									})
								})
								modeOpts := []wave1SegmentOption{
									{Key: string(scimath.MasterMixModeFixedVol), Label: "定容"},
									{Key: string(scimath.MasterMixModeConc), Label: "浓度"},
									{Key: string(scimath.MasterMixModePercent), Label: "百分"},
									{Key: string(scimath.MasterMixModeBalanceWater), Label: "补水"},
								}
								wave1SegmentedSwitcher(tok, fmt.Sprintf("mm-mode:%s:%s", st.ID, row.ID), fmt.Sprintf("mm-mode-pill:%s:%s", st.ID, row.ID), string(curMode), modeOpts, func(next string) {
									ci := st.findCompIdx(row.ID)
									if ci < 0 {
										return
									}
									nm := scimath.MasterMixComponentMode(next)
									st.Model.Components[ci].Mode = nm
									if nm == scimath.MasterMixModeConc {
										if st.Model.Components[ci].StockConc <= 0 {
											st.Model.Components[ci].StockConc = 10
											draft.stockConc.Set("10")
										}
										if st.Model.Components[ci].FinalConc <= 0 {
											st.Model.Components[ci].FinalConc = 1
											draft.finalConc.Set("1")
										}
										if st.Model.Components[ci].ConcUnit == "" && st.Model.Components[ci].StockUnit == "" {
											st.Model.Components[ci].ConcUnit = "X"
										}
									}
									st.setParseErr("")
									st.touch(true)
								})

								switch curMode {
								case scimath.MasterMixModeFixedVol:
									vKey := fmt.Sprintf("mm-per:%s:%s", st.ID, row.ID)
									wave1FieldPair(tok, "µL/孔", func() {
										wave1CompactInputWith(vKey, draft.perRxn, "1.0", 58, tok, wave1InputOpts{
											OnChange: func(v string) { st.applyRowFloat(row.ID, "per", v, false) },
											OnCommit: func(v string) { st.applyRowFloat(row.ID, "per", v, true) },
											OnFocus:  func(f bool) { st.setFocus(vKey, f) },
										})
									})
								case scimath.MasterMixModeConc:
									scKey := fmt.Sprintf("mm-sc:%s:%s", st.ID, row.ID)
									fcKey := fmt.Sprintf("mm-fc:%s:%s", st.ID, row.ID)
									mmUnits := []components.SelectOption[string]{
										{Value: "X", Label: "X"},
										{Value: "M", Label: "M"},
										{Value: "mM", Label: "mM"},
										{Value: "µM", Label: "µM"},
										{Value: "nM", Label: "nM"},
										{Value: "mg/mL", Label: "mg/mL"},
										{Value: "µg/mL", Label: "µg/mL"},
										{Value: "ng/mL", Label: "ng/mL"},
										{Value: "U/µL", Label: "U/µL"},
									}
									su := firstNonEmptyViz(strings.TrimSpace(comp.StockUnit), firstNonEmptyViz(strings.TrimSpace(comp.ConcUnit), "X"))
									fu := firstNonEmptyViz(strings.TrimSpace(comp.FinalUnit), firstNonEmptyViz(strings.TrimSpace(comp.ConcUnit), "X"))
									suSig := ui.NewSignal(su)
									fuSig := ui.NewSignal(fu)
									ui.Watch(suSig.Get, func(next, _ string) {
										if ci := st.findCompIdx(row.ID); ci >= 0 && next != "" && next != st.Model.Components[ci].StockUnit {
											st.Model.Components[ci].StockUnit = next
											st.touch(true)
										}
									})
									ui.Watch(fuSig.Get, func(next, _ string) {
										if ci := st.findCompIdx(row.ID); ci >= 0 && next != "" && next != st.Model.Components[ci].FinalUnit {
											st.Model.Components[ci].FinalUnit = next
											st.touch(true)
										}
									})
									wave1FieldPair(tok, "母液", func() {
										wave1CompactInputWith(scKey, draft.stockConc, "10", 54, tok, wave1InputOpts{
											OnChange: func(v string) { st.applyRowFloat(row.ID, "stock_conc", v, false) },
											OnCommit: func(v string) { st.applyRowFloat(row.ID, "stock_conc", v, true) },
											OnFocus:  func(f bool) { st.setFocus(scKey, f) },
										})
										components.SelectQuiet(suSig, mmUnits, "母液单位").Key(scKey + ":u")
									})
									wave1FieldPair(tok, "终浓", func() {
										wave1CompactInputWith(fcKey, draft.finalConc, "1", 54, tok, wave1InputOpts{
											OnChange: func(v string) { st.applyRowFloat(row.ID, "final_conc", v, false) },
											OnCommit: func(v string) { st.applyRowFloat(row.ID, "final_conc", v, true) },
											OnFocus:  func(f bool) { st.setFocus(fcKey, f) },
										})
										components.SelectQuiet(fuSig, mmUnits, "终浓单位").Key(fcKey + ":u")
									})
								case scimath.MasterMixModePercent:
									spKey := fmt.Sprintf("mm-sp:%s:%s", st.ID, row.ID)
									tpKey := fmt.Sprintf("mm-tp:%s:%s", st.ID, row.ID)
									wave1FieldPair(tok, "母%", func() {
										wave1CompactInputWith(spKey, draft.stockPct, "100", 54, tok, wave1InputOpts{
											OnChange: func(v string) { st.applyRowFloat(row.ID, "stock_pct", v, false) },
											OnCommit: func(v string) { st.applyRowFloat(row.ID, "stock_pct", v, true) },
											OnFocus:  func(f bool) { st.setFocus(spKey, f) },
										})
									})
									wave1FieldPair(tok, "终%", func() {
										wave1CompactInputWith(tpKey, draft.targetPct, "10", 54, tok, wave1InputOpts{
											OnChange: func(v string) { st.applyRowFloat(row.ID, "target_pct", v, false) },
											OnCommit: func(v string) { st.applyRowFloat(row.ID, "target_pct", v, true) },
											OnFocus:  func(f bool) { st.setFocus(tpKey, f) },
										})
									})
								case scimath.MasterMixModeBalanceWater:
									ui.Text(fmt.Sprintf("自动补水 %s µL/孔", formatPipetteUL(row.PerRxnUL))).Style(
										s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted),
									)
								}
							})
						} else if row.Note != "" {
							ui.Text(row.Note).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						}
					})
				}
				if i < len(plan.Rows)-1 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				}
			}
		})
	})
}

func mmUnitSuffix(primary, fallback string) string {
	u := strings.TrimSpace(primary)
	if u == "" {
		u = strings.TrimSpace(fallback)
	}
	if u == "" {
		return ""
	}
	return "(" + u + ")"
}

func (st *MasterMixState) applyRowFloat(rowID, field, raw string, commit bool) {
	if strings.TrimSpace(raw) == "" {
		if commit {
			st.setParseErr("请输入有效数值")
		}
		return
	}
	v, ok := parseFiniteFloat(raw)
	if !ok {
		st.setParseErr("请输入有效数值")
		return
	}
	ci := st.findCompIdx(rowID)
	if ci < 0 {
		return
	}
	switch field {
	case "per":
		if v < 0 {
			st.setParseErr("单反应体积不能为负")
			return
		}
		st.Model.Components[ci].PerRxnUL = v
	case "stock_conc":
		if v <= 0 {
			st.setParseErr("母液浓度必须大于 0")
			return
		}
		st.Model.Components[ci].StockConc = v
	case "final_conc":
		if v <= 0 {
			st.setParseErr("终浓度必须大于 0")
			return
		}
		st.Model.Components[ci].FinalConc = v
	case "stock_pct":
		if v <= 0 {
			st.setParseErr("母液百分比必须大于 0")
			return
		}
		st.Model.Components[ci].StockPct = v
	case "target_pct":
		if v < 0 {
			st.setParseErr("目标百分比不能为负")
			return
		}
		st.Model.Components[ci].TargetPct = v
	}
	st.setParseErr("")
	st.touch(commit || true)
}

func swapMasterMixComponents(comps *[]scimath.MasterMixComponent, id string, delta int) {
	if comps == nil {
		return
	}
	arr := *comps
	pos := -1
	for i := range arr {
		if arr[i].StepOrder <= 0 {
			arr[i].StepOrder = i + 1
		}
		if strings.TrimSpace(arr[i].ID) == strings.TrimSpace(id) {
			pos = i
		}
	}
	if pos < 0 {
		return
	}
	target := pos + delta
	if target < 0 || target >= len(arr) {
		return
	}
	arr[pos], arr[target] = arr[target], arr[pos]
	for i := range arr {
		arr[i].StepOrder = i + 1
	}
	*comps = arr
}
