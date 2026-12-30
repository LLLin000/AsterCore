package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type aliqRowDraft struct {
	sourceID *ui.Signal[string]
	stockVol *ui.Signal[string]
	deadVol  *ui.Signal[string]
	aliqVol  *ui.Signal[string]
	destIDs  *ui.Signal[string]
}

// AliquotTransferState drives SC-19 1->N aliquot mapping, inline editing,
// and per-source volume conservation validation.
type AliquotTransferState struct {
	ID              string
	Model           asterdoc.AliquotTransferModel
	ReadOnly        bool
	ShowLossDetails bool
	Rev             *ui.Signal[uint64]
	OnChange        func()
	FocusedKey      string

	rowDrafts   map[string]*aliqRowDraft
	parseErr    string
	parseErrSig *ui.Signal[string]
	nextRowID   int
}

func (st *AliquotTransferState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func newAliqRowDraft(r asterdoc.AliquotTransferRow) *aliqRowDraft {
	return &aliqRowDraft{
		sourceID: ui.NewSignal(r.SourceID),
		stockVol: ui.NewSignal(aliqFmtFloat(r.StockVolUL)),
		deadVol:  ui.NewSignal(aliqFmtFloat(r.DeadVolUL)),
		aliqVol:  ui.NewSignal(aliqFmtFloat(r.AliquotVolUL)),
		destIDs:  ui.NewSignal(strings.Join(r.DestIDs, ", ")),
	}
}

func aliqFmtFloat(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (st *AliquotTransferState) allocRowID() string {
	existing := map[string]bool{}
	for _, r := range st.Model.Rows {
		existing[r.ID] = true
	}
	for {
		st.nextRowID++
		cand := fmt.Sprintf("tx-%d", st.nextRowID)
		if !existing[cand] {
			return cand
		}
	}
}

func (st *AliquotTransferState) ensureDrafts() {
	if st.parseErrSig == nil {
		st.parseErrSig = ui.NewSignal(st.parseErr)
	}
	if st.rowDrafts == nil {
		st.rowDrafts = map[string]*aliqRowDraft{}
	}
	for idx := range st.Model.Rows {
		r := &st.Model.Rows[idx]
		if strings.TrimSpace(r.ID) == "" {
			r.ID = st.allocRowID()
		}
		if _, ok := st.rowDrafts[r.ID]; !ok {
			st.rowDrafts[r.ID] = newAliqRowDraft(*r)
		}
	}
}

func (st *AliquotTransferState) setParseErr(msg string) {
	st.parseErr = msg
	if st.parseErrSig != nil && st.parseErrSig.Peek() != msg {
		st.parseErrSig.Set(msg)
	}
}

// SyncFromExternal updates the model without clobbering an active focused input draft.
func (st *AliquotTransferState) SyncFromExternal(model asterdoc.AliquotTransferModel) {
	if st == nil || st.FocusedKey != "" {
		return
	}
	st.Model = model
	st.setParseErr("")
	st.ensureDrafts()
	alive := map[string]bool{}
	for _, r := range model.Rows {
		alive[r.ID] = true
		d, ok := st.rowDrafts[r.ID]
		if !ok {
			st.rowDrafts[r.ID] = newAliqRowDraft(r)
			continue
		}
		d.sourceID.Set(r.SourceID)
		d.stockVol.Set(aliqFmtFloat(r.StockVolUL))
		d.deadVol.Set(aliqFmtFloat(r.DeadVolUL))
		d.aliqVol.Set(aliqFmtFloat(r.AliquotVolUL))
		d.destIDs.Set(strings.Join(r.DestIDs, ", "))
	}
	for id := range st.rowDrafts {
		if !alive[id] {
			delete(st.rowDrafts, id)
		}
	}
	bumpRev(st.ensureRev())
}

func (st *AliquotTransferState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

func (st *AliquotTransferState) findRowIdx(id string) int {
	for i := range st.Model.Rows {
		if st.Model.Rows[i].ID == id {
			return i
		}
	}
	return -1
}

func (st *AliquotTransferState) setFocus(key string, focused bool) {
	if focused {
		st.FocusedKey = key
	} else if st.FocusedKey == key {
		st.FocusedKey = ""
	}
}

func parseAliqDestCSV(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func sanitizeAliqMessage(msg string, rows []asterdoc.AliquotTransferRow) string {
	out := msg
	for idx, r := range rows {
		if r.ID != "" && strings.Contains(out, r.ID) {
			out = strings.ReplaceAll(out, r.ID, fmt.Sprintf("第 %d 行", idx+1))
		}
	}
	return out
}

type aliqSourceSummary struct {
	sourceID  string
	stockUL   float64
	dispensed float64
	holdupMax float64
	lossSum   float64
	rowCount  int
	conflict  bool
}

func summarizeAliqSources(rows []asterdoc.AliquotTransferRow) []aliqSourceSummary {
	byID := map[string]*aliqSourceSummary{}
	var order []string
	for _, r := range rows {
		key := strings.TrimSpace(r.SourceID)
		if key == "" {
			key = "未命名源管"
		}
		sum, ok := byID[key]
		if !ok {
			sum = &aliqSourceSummary{sourceID: key, stockUL: r.StockVolUL}
			byID[key] = sum
			order = append(order, key)
		} else if math.Abs(sum.stockUL-r.StockVolUL) > 1e-6 {
			sum.conflict = true
		}
		sum.rowCount++
		sum.dispensed += float64(len(r.DestIDs)) * r.AliquotVolUL
		kind := strings.ToLower(strings.TrimSpace(r.DeadVolumeKind))
		if kind == "pipetting_loss" {
			sum.lossSum += r.DeadVolUL
		} else if r.DeadVolUL > sum.holdupMax {
			sum.holdupMax = r.DeadVolUL
		}
	}
	out := make([]aliqSourceSummary, 0, len(order))
	for _, k := range order {
		out = append(out, *byID[k])
	}
	return out
}

// RenderAliquotTransferBlock renders SC-19 inside a surface container.
func RenderAliquotTransferBlock(tok tokens.Tokens, st *AliquotTransferState, mobile bool) ui.Element {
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
		RenderAliquotTransferContent(tok, st, mobile)
	})
}

// RenderAliquotTransferContent renders editable source -> destination 1->N rows,
// per-source geometric ratio bars, and volume-conservation alerts.
func RenderAliquotTransferContent(tok tokens.Tokens, st *AliquotTransferState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	st.ensureDrafts()
	wave1Show(rev, func() {
		eval := asterdoc.EvaluateAliquotTransfer(st.Model)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := firstNonEmptyViz(st.Model.Title, "1→N 样本分装与液体转移映射")
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, fmt.Sprintf("%d 来源 → %d 分装管", len(summarizeAliqSources(st.Model.Rows)), eval.TotalAliquots), "accent")
			wave1StatusBadge(tok, fmt.Sprintf("分装 %s + 死容 %s / 母液 %s µL (余 %s µL)", formatPipetteUL(eval.TotalDispensedUL), formatPipetteUL(eval.TotalDeadUL), formatPipetteUL(eval.TotalStockUL), formatPipetteUL(eval.TotalRemainingUL)), "neutral")
			blocked := false
			for _, iss := range eval.Issues {
				if iss.Blocking {
					blocked = true
					break
				}
			}
			if blocked {
				wave1StatusBadge(tok, "体积超支阻断", "danger")
			} else {
				wave1StatusBadge(tok, "体积守恒", "success")
			}
			ui.Spacer()
			wave1PillKey(tok, "aliq-p3:"+st.ID, "损耗明细", st.ShowLossDetails, func() {
				st.ShowLossDetails = !st.ShowLossDetails
				bumpRev(rev)
			})
			if !st.ReadOnly {
				wave1PillKey(tok, "aliq-add:"+st.ID, "+ 添加分装行", false, func() {
					rid := st.allocRowID()
					n := len(st.Model.Rows) + 1
					row := asterdoc.AliquotTransferRow{
						ID:             rid,
						SourceID:       fmt.Sprintf("源管-%d", n),
						StockVolUL:     300,
						DeadVolUL:      15,
						DeadVolumeKind: "unrecoverable_holdup",
						AliquotVolUL:   80,
						DestIDs:        []string{fmt.Sprintf("管-%dA", n), fmt.Sprintf("管-%dB", n)},
					}
					st.Model.Rows = append(st.Model.Rows, row)
					st.rowDrafts[rid] = newAliqRowDraft(row)
					st.touch(true)
				})
			}
		})

		// Fixed-slot parse error banner (never shifts sibling indices or drops input focus)
		ui.Dynamic(func() {
			if msg := st.parseErrSig.Get(); msg != "" {
				wave1StatusBadge(tok, msg, "danger")
			}
		})

		// Per-source geometric RatioBar separating aliquot / dead vol / remaining stock
		sources := summarizeAliqSources(st.Model.Rows)
		if len(sources) > 0 {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Padding(float32(tok.Spacing8)),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				for _, src := range sources {
					dead := src.holdupMax + src.lossSum
					used := src.dispensed + dead
					rem := src.stockUL - used
					over := rem < -1e-6 || src.conflict
					dispCol := tok.InfoText
					remTone := "success"
					if over {
						dispCol = tok.Danger
						remTone = "danger"
					} else if rem < 10 {
						dispCol = tok.Warning
						remTone = "warning"
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(src.sourceID).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
							if src.conflict {
								wave1StatusBadge(tok, "母液量冲突", "danger")
							}
							ui.Text(fmt.Sprintf("分装 %s · 管底 %s · 损耗 %s / 母液 %s µL", formatPipetteUL(src.dispensed), formatPipetteUL(src.holdupMax), formatPipetteUL(src.lossSum), formatPipetteUL(src.stockUL))).
								Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
							ui.Spacer()
							if rem < 0 {
								wave1StatusBadge(tok, fmt.Sprintf("超支 %s µL", formatPipetteUL(-rem)), "danger")
							} else {
								wave1StatusBadge(tok, fmt.Sprintf("余 %s µL", formatPipetteUL(rem)), remTone)
							}
						})
						if src.stockUL > 0 {
							var segs []geo.RatioSegment
							if over {
								denom := math.Max(used, src.stockUL)
								if src.dispensed > 0 {
									segs = append(segs, geo.RatioSegment{Fraction: float32(src.dispensed / denom), Color: tok.Danger, Label: "分装超支"})
								}
								if src.holdupMax > 0 {
									segs = append(segs, geo.RatioSegment{Fraction: float32(src.holdupMax / denom), Color: tok.BorderStrong, Label: "管底死体积"})
								}
								if src.lossSum > 0 {
									segs = append(segs, geo.RatioSegment{Fraction: float32(src.lossSum / denom), Color: tok.Warning, Label: "移液损耗"})
								}
							} else {
								if src.dispensed > 0 {
									segs = append(segs, geo.RatioSegment{Fraction: float32(src.dispensed / src.stockUL), Color: dispCol, Label: "分装"})
								}
								if src.holdupMax > 0 {
									segs = append(segs, geo.RatioSegment{Fraction: float32(src.holdupMax / src.stockUL), Color: tok.BorderStrong, Label: "管底死体积"})
								}
								if src.lossSum > 0 {
									segs = append(segs, geo.RatioSegment{Fraction: float32(src.lossSum / src.stockUL), Color: tok.Warning.Alpha(0.75), Label: "移液损耗"})
								}
								if rem > 0 {
									segs = append(segs, geo.RatioSegment{Fraction: float32(rem / src.stockUL), Color: tok.Success.Alpha(0.32), Label: "余量"})
								}
							}
							var opts []geo.RatioOption
							opts = append(opts, geo.WithRatioHeight(float32(tok.Spacing8)), geo.WithRatioLabel(src.sourceID+" 分装比例"))
							geo.RatioBar(tok, segs, opts...)
						}
					})
				}
			})
		}

		srcRemByKey := map[string]float64{}
		for _, src := range sources {
			srcRemByKey[strings.ToLower(strings.TrimSpace(src.sourceID))] = src.stockUL - src.dispensed - src.holdupMax - src.lossSum
		}
		// Editable transfer rows
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Padding(float32(tok.Spacing8)),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			if len(st.Model.Rows) == 0 {
				ui.Text("尚无分装记录 — 点击「+ 添加分装行」创建 1→N 映射").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			}
			for idx := range st.Model.Rows {
				r := st.Model.Rows[idx]
				rowID := r.ID
				draft := st.rowDrafts[rowID]
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
				rem := r.StockVolUL - float64(len(r.DestIDs))*r.AliquotVolUL - r.DeadVolUL
				if cumRem, ok := srcRemByKey[strings.ToLower(strings.TrimSpace(r.SourceID))]; ok {
					rem = cumRem
				}
				remTone := "success"
				if rem < 0 {
					remTone = "danger"
				} else if rem < 10 {
					remTone = "warning"
				}
				deadKind := strings.ToLower(strings.TrimSpace(r.DeadVolumeKind))
				if deadKind == "" {
					deadKind = "unrecoverable_holdup"
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4))).Children(func() {
					// Summary header line (zero internal row ID)
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(fmt.Sprintf("%d. %s", idx+1, firstNonEmptyViz(r.SourceID, "未命名源管"))).
							Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						wave1StatusBadge(tok, fmt.Sprintf("%s µL → %d×%s µL (+%s死)", formatPipetteUL(r.StockVolUL), len(r.DestIDs), formatPipetteUL(r.AliquotVolUL), formatPipetteUL(r.DeadVolUL)), "neutral")
						wave1StatusBadge(tok, fmt.Sprintf("余 %s µL", formatPipetteUL(rem)), remTone)
						ui.Text("→ " + strings.Join(r.DestIDs, ", ")).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Spacer()
						if !st.ReadOnly {
							wave1PillKey(tok, fmt.Sprintf("aliq-del:%s:%s", st.ID, rowID), "×", false, func() {
								ri := st.findRowIdx(rowID)
								if ri >= 0 {
									st.Model.Rows = append(st.Model.Rows[:ri], st.Model.Rows[ri+1:]...)
									delete(st.rowDrafts, rowID)
									st.touch(true)
								}
							})
						}
					})

					// Inline editable controls
					if !st.ReadOnly {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							srcKey := fmt.Sprintf("aliq-src:%s:%s", st.ID, rowID)
							wave1FieldPair(tok, "源管", func() {
								wave1CompactInputWith(srcKey, draft.sourceID, "源管名", 112, tok, wave1InputOpts{
									OnChange: func(v string) {
										if ri := st.findRowIdx(rowID); ri >= 0 {
											st.Model.Rows[ri].SourceID = strings.TrimSpace(v)
											st.touch(true)
										}
									},
									OnCommit: func(v string) {
										if ri := st.findRowIdx(rowID); ri >= 0 {
											st.Model.Rows[ri].SourceID = strings.TrimSpace(v)
											st.touch(true)
										}
									},
									OnFocus: func(f bool) { st.setFocus(srcKey, f) },
								})
							})
							stkKey := fmt.Sprintf("aliq-stock:%s:%s", st.ID, rowID)
							wave1FieldPair(tok, "母液µL", func() {
								wave1CompactInputWith(stkKey, draft.stockVol, "300", 60, tok, wave1InputOpts{
									OnChange: func(v string) { st.applyRowNum(rowID, "stock", v, false) },
									OnCommit: func(v string) { st.applyRowNum(rowID, "stock", v, true) },
									OnFocus:  func(f bool) { st.setFocus(stkKey, f) },
								})
							})
							volKey := fmt.Sprintf("aliq-vol:%s:%s", st.ID, rowID)
							wave1FieldPair(tok, "单管µL", func() {
								wave1CompactInputWith(volKey, draft.aliqVol, "80", 58, tok, wave1InputOpts{
									OnChange: func(v string) { st.applyRowNum(rowID, "aliq", v, false) },
									OnCommit: func(v string) { st.applyRowNum(rowID, "aliq", v, true) },
									OnFocus:  func(f bool) { st.setFocus(volKey, f) },
								})
							})
							wave1FieldPair(tok, "管数", func() {
								if len(r.DestIDs) > 1 {
									wave1PillKey(tok, fmt.Sprintf("aliq-dst-sub:%s:%s", st.ID, rowID), "−", false, func() {
										if ri := st.findRowIdx(rowID); ri >= 0 && len(st.Model.Rows[ri].DestIDs) > 1 {
											st.Model.Rows[ri].DestIDs = st.Model.Rows[ri].DestIDs[:len(st.Model.Rows[ri].DestIDs)-1]
											draft.destIDs.Set(strings.Join(st.Model.Rows[ri].DestIDs, ", "))
											st.touch(true)
										}
									})
								}
								wave1P1Text(tok, fmt.Sprintf("%d", len(r.DestIDs)))
								wave1PillKey(tok, fmt.Sprintf("aliq-dst-add:%s:%s", st.ID, rowID), "+", false, func() {
									if ri := st.findRowIdx(rowID); ri >= 0 {
										used := map[string]bool{}
										for _, ar := range st.Model.Rows {
											for _, d := range ar.DestIDs {
												used[strings.TrimSpace(d)] = true
											}
										}
										nextIdx := len(st.Model.Rows[ri].DestIDs) + 1
										cand := fmt.Sprintf("分装-%d", nextIdx)
										for used[cand] {
											nextIdx++
											cand = fmt.Sprintf("分装-%d", nextIdx)
										}
										st.Model.Rows[ri].DestIDs = append(st.Model.Rows[ri].DestIDs, cand)
										draft.destIDs.Set(strings.Join(st.Model.Rows[ri].DestIDs, ", "))
										st.touch(true)
									}
								})
							})
							dstKey := fmt.Sprintf("aliq-dst:%s:%s", st.ID, rowID)
							dstW := float32(156)
							if mobile {
								dstW = 0
							}
							if dstW == 0 {
								wave1GrowFieldPair(tok, "目标管", 140, func() {
									wave1CompactInputWith(dstKey, draft.destIDs, "A1, A2, A3", 0, tok, wave1InputOpts{
										OnChange: func(v string) { st.applyDestCSV(rowID, v) },
										OnCommit: func(v string) { st.applyDestCSV(rowID, v) },
										OnFocus:  func(f bool) { st.setFocus(dstKey, f) },
									})
								})
							} else {
								wave1FieldPair(tok, "目标管", func() {
									wave1CompactInputWith(dstKey, draft.destIDs, "A1, A2, A3", dstW, tok, wave1InputOpts{
										OnChange: func(v string) { st.applyDestCSV(rowID, v) },
										OnCommit: func(v string) { st.applyDestCSV(rowID, v) },
										OnFocus:  func(f bool) { st.setFocus(dstKey, f) },
									})
								})
							}
							if st.ShowLossDetails {
								wave1AdvDrawer(tok, func() {
									deadKey := fmt.Sprintf("aliq-dead:%s:%s", st.ID, rowID)
									wave1FieldPair(tok, "死容µL", func() {
										wave1CompactInputWith(deadKey, draft.deadVol, "15", 54, tok, wave1InputOpts{
											OnChange: func(v string) { st.applyRowNum(rowID, "dead", v, false) },
											OnCommit: func(v string) { st.applyRowNum(rowID, "dead", v, true) },
											OnFocus:  func(f bool) { st.setFocus(deadKey, f) },
										})
									})
									wave1SegmentedSwitcher(tok, fmt.Sprintf("aliq-dk:%s:%s", st.ID, rowID), fmt.Sprintf("aliq-dk-pill:%s:%s", st.ID, rowID), deadKind, []wave1SegmentOption{
										{Key: "unrecoverable_holdup", Label: "管底死体积"},
										{Key: "pipetting_loss", Label: "移液损耗"},
									}, func(next string) {
										if ri := st.findRowIdx(rowID); ri >= 0 {
											st.Model.Rows[ri].DeadVolumeKind = next
											st.touch(true)
										}
									})
								})
							}
						})
					}
				})
			}
		})

		for _, iss := range eval.Issues {
			tone := "warning"
			if iss.Blocking {
				tone = "danger"
			}
			wave1StatusBadge(tok, sanitizeAliqMessage(iss.Message, st.Model.Rows), tone)
		}
	})
}

func (st *AliquotTransferState) applyRowNum(rowID, field, raw string, commit bool) {
	if strings.TrimSpace(raw) == "" {
		if commit {
			st.setParseErr("请输入有效体积数值")
		}
		return
	}
	v, ok := parseFiniteFloat(raw)
	if !ok {
		st.setParseErr("请输入有效体积数值")
		return
	}
	ri := st.findRowIdx(rowID)
	if ri < 0 {
		return
	}
	switch field {
	case "stock":
		if v <= 0 {
			st.setParseErr("母液体积必须大于 0 µL")
			return
		}
		st.Model.Rows[ri].StockVolUL = v
	case "dead":
		if v < 0 {
			st.setParseErr("死体积不能为负")
			return
		}
		st.Model.Rows[ri].DeadVolUL = v
	case "aliq":
		if v <= 0 {
			st.setParseErr("单管分装体积必须大于 0 µL")
			return
		}
		st.Model.Rows[ri].AliquotVolUL = v
	}
	st.setParseErr("")
	st.touch(true)
}

func (st *AliquotTransferState) applyDestCSV(rowID, raw string) {
	ri := st.findRowIdx(rowID)
	if ri < 0 {
		return
	}
	st.Model.Rows[ri].DestIDs = parseAliqDestCSV(raw)
	st.touch(true)
}
