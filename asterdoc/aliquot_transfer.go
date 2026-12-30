package asterdoc

import (
	"fmt"
	"math"
	"strings"
)

// AliquotTransferRow represents one 1 -> N split/transfer from a source tube/sample into child aliquots (SC-19).
type AliquotTransferRow struct {
	ID             string   `json:"id"`
	SourceID       string   `json:"sourceID"`
	SampleID       string   `json:"sampleID,omitempty"`
	ParentSampleID string   `json:"parentSampleID,omitempty"`
	StockVolUL     float64  `json:"stockVolUL"`
	DeadVolUL      float64  `json:"deadVolUL"`
	DeadVolumeKind string   `json:"deadVolumeKind,omitempty"` // "unrecoverable_holdup" | "pipetting_loss"
	AliquotVolUL   float64  `json:"aliquotVolUL"`
	DestIDs        []string `json:"destIDs"`
	TargetBranch   string   `json:"targetBranch,omitempty"`
	Confirmed      bool     `json:"confirmed,omitempty"`
	ActualDrawnUL  float64  `json:"actualDrawnUL,omitempty"`
}

// AliquotTransferIssue reports volume-conservation overflow (hard-block) or low residual margin.
type AliquotTransferIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	Blocking bool   `json:"blocking,omitempty"`
	RowID    string `json:"rowID,omitempty"`
	Message  string `json:"message"`
}

// AliquotTransferModel is the canonical SC-19 payload persisted via data_table@1 (`schema_id: "aliquot_transfer"`).
type AliquotTransferModel struct {
	ID        string               `json:"id"`
	Title     string               `json:"title"`
	SourceRef string               `json:"sourceRef,omitempty"`
	Rows      []AliquotTransferRow `json:"rows"`
}

// AliquotTransferEval computes dispensed volume, dead volume, residual volume, and conservation blocks.
type AliquotTransferEval struct {
	TotalStockUL     float64                `json:"totalStockUL"`
	TotalDispensedUL float64                `json:"totalDispensedUL"`
	TotalDeadUL      float64                `json:"totalDeadUL"`
	TotalRemainingUL float64                `json:"totalRemainingUL"`
	TotalAliquots    int                    `json:"totalAliquots"`
	ConfirmedRows    int                    `json:"confirmedRows"`
	Issues           []AliquotTransferIssue `json:"issues,omitempty"`
}

// IsAliquotTransferModule reports whether a data_table@1 map encodes SC-19.
func IsAliquotTransferModule(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "data_table" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(textValue(data, "schema_id")), "aliquot_transfer")
}

// BlankAliquotTransferModel builds a clean blank SC-19 container without fabricated transfers.
func BlankAliquotTransferModel(sourceRef string) AliquotTransferModel {
	return AliquotTransferModel{
		ID:        "table-aliquot",
		Title:     "1→N 样本分装与液体转移映射",
		SourceRef: strings.TrimSpace(sourceRef),
	}
}

// DefaultAliquotTransferModel builds a valid 1 -> N split plan (300 uL stock -> 3x80 uL + 15 uL dead = 255 uL <= 300 uL).
func DefaultAliquotTransferModel() AliquotTransferModel {
	return AliquotTransferModel{
		ID:        "table-aliquot",
		Title:     "1→N 样本分装与液体转移映射",
		SourceRef: "table-factorial",
		Rows: []AliquotTransferRow{
			{
				ID:             "tx-1",
				SourceID:       "Lysate-WT-Ctrl-1",
				SampleID:       "S1",
				ParentSampleID: "S01",
				StockVolUL:     300,
				DeadVolUL:      15,
				DeadVolumeKind: "unrecoverable_holdup",
				AliquotVolUL:   80,
				DestIDs:        []string{"Aliquot-1A (WB)", "Aliquot-1B (qPCR)", "Aliquot-1C (Backup)"},
				TargetBranch:   "Branch-A + Branch-B",
			},
			{
				ID:             "tx-2",
				SourceID:       "Lysate-KO-Drug-1",
				SampleID:       "S2",
				ParentSampleID: "S04",
				StockVolUL:     300,
				DeadVolUL:      15,
				DeadVolumeKind: "unrecoverable_holdup",
				AliquotVolUL:   80,
				DestIDs:        []string{"Aliquot-2A (WB)", "Aliquot-2B (qPCR)", "Aliquot-2C (Backup)"},
				TargetBranch:   "Branch-A + Branch-B",
			},
		},
	}
}

// EvaluateAliquotTransfer enforces strict mass/volume conservation (per-row, cumulative per SourceID,
// semantic DeadVolumeKind accounting, source stock conflict detection, duplicate destination tube ID
// protection, and single/cumulative actual drawn volume guards).
func EvaluateAliquotTransfer(m AliquotTransferModel) AliquotTransferEval {
	eval := AliquotTransferEval{}
	sourceStockSeen := map[string]float64{}
	sourceOrder := []string{}
	sourceDispensed := map[string]float64{}
	sourceHoldupMax := map[string]float64{}
	sourcePipettingLoss := map[string]float64{}
	sourceActualDrawn := map[string]float64{}
	sourceCount := map[string]int{}
	sourceFirstRowID := map[string]string{}
	sourceStockConflict := map[string]bool{}
	seenDestIDs := map[string]string{} // normalized dest ID -> first rowID

	for _, r := range m.Rows {
		nDest := len(r.DestIDs)
		srcKey := strings.TrimSpace(r.SourceID)
		deadKind := strings.ToLower(strings.TrimSpace(r.DeadVolumeKind))
		if deadKind == "" {
			deadKind = "unrecoverable_holdup"
		}
		if r.Confirmed {
			eval.ConfirmedRows++
		}
		eval.TotalAliquots += nDest

		validNums := isFiniteNum(r.StockVolUL) && isFiniteNum(r.DeadVolUL) && isFiniteNum(r.AliquotVolUL) && isFiniteNum(r.ActualDrawnUL)
		dispensed := float64(nDest) * r.AliquotVolUL
		if isFiniteNum(dispensed) {
			eval.TotalDispensedUL += dispensed
		}
		if srcKey == "" {
			if isFiniteNum(r.DeadVolUL) {
				eval.TotalDeadUL += r.DeadVolUL
			}
		} else {
			if _, exists := sourceStockSeen[srcKey]; !exists {
				sourceOrder = append(sourceOrder, srcKey)
				sourceFirstRowID[srcKey] = r.ID
				if isFiniteNum(r.StockVolUL) {
					sourceStockSeen[srcKey] = r.StockVolUL
					eval.TotalStockUL += r.StockVolUL
				} else {
					sourceStockSeen[srcKey] = 0
				}
			} else if isFiniteNum(r.StockVolUL) && math.Abs(sourceStockSeen[srcKey]-r.StockVolUL) > 1e-6 {
				if !sourceStockConflict[srcKey] {
					sourceStockConflict[srcKey] = true
				}
				eval.Issues = append(eval.Issues, AliquotTransferIssue{
					Code: "source_stock_conflict", Severity: "error", Blocking: true, RowID: r.ID,
					Message: fmt.Sprintf("来源管 %s 母液体积冲突：行 %s 声明 %.1f µL，与先前声明 %.1f µL 不一致。", r.SourceID, r.ID, r.StockVolUL, sourceStockSeen[srcKey]),
				})
			}
			sourceCount[srcKey]++
			if isFiniteNum(dispensed) {
				sourceDispensed[srcKey] += dispensed
			}
			if isFiniteNum(r.DeadVolUL) && r.DeadVolUL >= 0 {
				if deadKind == "pipetting_loss" {
					sourcePipettingLoss[srcKey] += r.DeadVolUL
				} else if r.DeadVolUL > sourceHoldupMax[srcKey] {
					sourceHoldupMax[srcKey] = r.DeadVolUL
				}
			}
			if isFiniteNum(r.ActualDrawnUL) && r.ActualDrawnUL > 0 {
				sourceActualDrawn[srcKey] += r.ActualDrawnUL
			}
		}

		if srcKey == "" || nDest == 0 {
			eval.Issues = append(eval.Issues, AliquotTransferIssue{
				Code: "invalid_transfer_endpoints", Severity: "error", Blocking: true, RowID: r.ID,
				Message: fmt.Sprintf("分装记录 %s 必须声明来源管与至少 1 个目标分装管。", r.ID),
			})
			continue
		}
		if !validNums || r.AliquotVolUL <= 0 || r.DeadVolUL < 0 || r.StockVolUL <= 0 || r.ActualDrawnUL < 0 {
			eval.Issues = append(eval.Issues, AliquotTransferIssue{
				Code: "invalid_transfer_volume", Severity: "error", Blocking: true, RowID: r.ID,
				Message: fmt.Sprintf("分装记录 %s (%s) 体积参数无效（Stock=%.1f, Aliquot=%.1f, Dead=%.1f, Actual=%.1f µL）。", r.ID, r.SourceID, r.StockVolUL, r.AliquotVolUL, r.DeadVolUL, r.ActualDrawnUL),
			})
			continue
		}
		for _, did := range r.DestIDs {
			nd := strings.TrimSpace(did)
			if nd == "" {
				continue
			}
			if prevRow, dup := seenDestIDs[nd]; dup {
				eval.Issues = append(eval.Issues, AliquotTransferIssue{
					Code: "duplicate_dest_tube_id", Severity: "error", Blocking: true, RowID: r.ID,
					Message: fmt.Sprintf("目标分装管 ID 冲突：%q 在行 %s 与行 %s 重复出现。", nd, prevRow, r.ID),
				})
			} else {
				seenDestIDs[nd] = r.ID
			}
		}
		required := dispensed + r.DeadVolUL
		if r.ActualDrawnUL > r.StockVolUL+1e-6 {
			eval.Issues = append(eval.Issues, AliquotTransferIssue{
				Code: "actual_drawn_overflow", Severity: "error", Blocking: true, RowID: r.ID,
				Message: fmt.Sprintf("实测吸取量 %.1f µL 超出来源管 %s 总储量 %.1f µL。", r.ActualDrawnUL, r.SourceID, r.StockVolUL),
			})
		} else if required > r.StockVolUL+1e-6 {
			deficit := required - r.StockVolUL
			eval.Issues = append(eval.Issues, AliquotTransferIssue{
				Code: "volume_conservation_violation", Severity: "error", Blocking: true, RowID: r.ID,
				Message: fmt.Sprintf("体积守恒硬阻断：%s 分装需求 %.1f µL (%d×%.1f + 死体积 %.1f µL) 超出母液 %.1f µL，缺口 %.1f µL。",
					r.SourceID, required, nDest, r.AliquotVolUL, r.DeadVolUL, r.StockVolUL, deficit),
			})
		}
	}

	for _, srcKey := range sourceOrder {
		stock := sourceStockSeen[srcKey]
		dead := sourceHoldupMax[srcKey] + sourcePipettingLoss[srcKey]
		used := sourceDispensed[srcKey] + dead
		rem := stock - used
		eval.TotalDeadUL += dead
		eval.TotalRemainingUL += rem

		if sourceCount[srcKey] > 1 && sourceActualDrawn[srcKey] > stock+1e-6 && stock > 0 {
			eval.Issues = append(eval.Issues, AliquotTransferIssue{
				Code: "actual_drawn_overflow", Severity: "error", Blocking: true,
				Message: fmt.Sprintf("同源多行累计实测吸取量 %.1f µL 超出来源管 %s 总储量 %.1f µL。", sourceActualDrawn[srcKey], srcKey, stock),
			})
		}
		if stock <= 0 || !isFiniteNum(rem) {
			continue
		}
		if used > stock+1e-6 {
			if sourceCount[srcKey] > 1 {
				eval.Issues = append(eval.Issues, AliquotTransferIssue{
					Code: "cumulative_volume_overflow", Severity: "error", Blocking: true,
					Message: fmt.Sprintf("同源多行累计超支硬阻断：来源管 %s 共 %d 条分装累计需求 %.1f µL（含死体积 %.1f µL）超出总母液 %.1f µL。", srcKey, sourceCount[srcKey], used, dead, stock),
				})
			}
		} else if rem < 10 {
			rowID := ""
			if sourceCount[srcKey] == 1 {
				rowID = sourceFirstRowID[srcKey]
			}
			eval.Issues = append(eval.Issues, AliquotTransferIssue{
				Code: "low_residual_volume", Severity: "warning", RowID: rowID,
				Message: fmt.Sprintf("%s 余量仅 %.1f µL (<10 µL)，移液误差风险较高。", srcKey, rem),
			})
		}
	}
	return eval
}

// ToBlockMap serializes AliquotTransferModel into a valid data_table@1 map.
func (m AliquotTransferModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "table-aliquot")
	title := firstNonEmpty(strings.TrimSpace(m.Title), "1→N 样本分装与液体转移映射")
	cols := []map[string]any{
		{"key": "row_id", "label": "转移 ID", "value_kind": "text"},
		{"key": "source_id", "label": "来源管", "value_kind": "text"},
		{"key": "sample_id", "label": "样本 ID", "value_kind": "text"},
		{"key": "stock_vol_ul", "label": "母液体积", "value_kind": "number", "unit": "uL", "min": 0},
		{"key": "dead_vol_ul", "label": "死体积", "value_kind": "number", "unit": "uL", "min": 0},
		{"key": "aliquot_vol_ul", "label": "单管分装", "value_kind": "number", "unit": "uL", "min": 0},
		{"key": "dest_count", "label": "分装管数", "value_kind": "number", "min": 1},
		{"key": "dest_ids_text", "label": "目标分装管", "value_kind": "text"},
		{"key": "target_branch", "label": "下游去向", "value_kind": "text"},
	}
	rows := make([]any, 0, len(m.Rows))
	for _, r := range m.Rows {
		dests := make([]any, 0, len(r.DestIDs))
		for _, d := range r.DestIDs {
			dests = append(dests, d)
		}
		rows = append(rows, map[string]any{
			"row_id":           r.ID,
			"source_id":        r.SourceID,
			"sample_id":        r.SampleID,
			"parent_sample_id": r.ParentSampleID,
			"stock_vol_ul":     r.StockVolUL,
			"dead_vol_ul":      r.DeadVolUL,
			"dead_volume_kind": r.DeadVolumeKind,
			"aliquot_vol_ul":   r.AliquotVolUL,
			"dest_count":       len(r.DestIDs),
			"dest_ids":         dests,
			"dest_ids_text":    strings.Join(r.DestIDs, ", "),
			"target_branch":    r.TargetBranch,
			"confirmed":        r.Confirmed,
			"actual_drawn_ul":  r.ActualDrawnUL,
		})
	}
	out := map[string]any{
		"kind":      "data_table",
		"id":        id,
		"schema":    1,
		"title":     title,
		"schema_id": "aliquot_transfer",
		"columns":   cols,
		"rows":      rows,
	}
	if strings.TrimSpace(m.SourceRef) != "" {
		out["source_ref"] = strings.TrimSpace(m.SourceRef)
	}
	return out
}

// ParseAliquotTransfer parses a data_table@1 map into AliquotTransferModel.
func ParseAliquotTransfer(data map[string]any) (AliquotTransferModel, bool) {
	if !IsAliquotTransferModule(data) {
		return AliquotTransferModel{}, false
	}
	out := AliquotTransferModel{
		ID:        textValue(data, "id"),
		Title:     firstNonEmpty(textValue(data, "title"), "1→N 样本分装与液体转移映射"),
		SourceRef: textValue(data, "source_ref"),
	}
	for _, rm := range mapSlice(data["rows"]) {
		stock, _ := numericValue(rm["stock_vol_ul"])
		dead, _ := numericValue(rm["dead_vol_ul"])
		aliq, _ := numericValue(rm["aliquot_vol_ul"])
		actualDrawn, _ := numericValue(rm["actual_drawn_ul"])
		confirmed, _ := rm["confirmed"].(bool)
		dests := stringList(rm, "dest_ids")
		if len(dests) == 0 {
			if txt := textValue(rm, "dest_ids_text"); txt != "" {
				for _, p := range strings.Split(txt, ",") {
					if tr := strings.TrimSpace(p); tr != "" {
						dests = append(dests, tr)
					}
				}
			}
		}
		out.Rows = append(out.Rows, AliquotTransferRow{
			ID:             firstNonEmpty(textValue(rm, "row_id"), fmt.Sprintf("tx-%d", len(out.Rows)+1)),
			SourceID:       textValue(rm, "source_id"),
			SampleID:       textValue(rm, "sample_id"),
			ParentSampleID: textValue(rm, "parent_sample_id"),
			StockVolUL:     stock,
			DeadVolUL:      dead,
			DeadVolumeKind: textValue(rm, "dead_volume_kind"),
			AliquotVolUL:   aliq,
			DestIDs:        dests,
			TargetBranch:   textValue(rm, "target_branch"),
			Confirmed:      confirmed,
			ActualDrawnUL:  actualDrawn,
		})
	}
	return out, true
}
