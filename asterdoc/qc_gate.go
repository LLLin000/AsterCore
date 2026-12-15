package asterdoc

import (
	"fmt"
	"strings"
)

// QCGateRule represents one troubleshooting If/Else decision gate (SC-20).
type QCGateRule struct {
	ID                    string   `json:"id"`
	Label                 string   `json:"label"`
	Condition             string   `json:"condition"`
	PassAction            string   `json:"passAction"`
	FailAction            string   `json:"failAction"`
	AbortOnFail           bool     `json:"abortOnFail,omitempty"`
	DependentOperationIDs []string `json:"dependentOperationIDs,omitempty"`
	Outcome               string   `json:"outcome"` // "pending" | "pass" | "fail"
	Note                  string   `json:"note,omitempty"`
}

// QCGateEval summarizes QC decisions and downstream abort flags.
type QCGateEval struct {
	TotalGates        int      `json:"totalGates"`
	PassedCount       int      `json:"passedCount"`
	FailedCount       int      `json:"failedCount"`
	PendingCount      int      `json:"pendingCount"`
	HasAbortTriggered bool     `json:"hasAbortTriggered"`
	AbortedGateIDs    []string `json:"abortedGateIDs,omitempty"`
	AbortedSummary    string   `json:"abortedSummary,omitempty"`
}

// QCGateModel is the canonical SC-20 payload stored inside checklist@1.
type QCGateModel struct {
	ID    string       `json:"id"`
	Title string       `json:"title"`
	Gates []QCGateRule `json:"gates"`
}

// IsQCGateChecklist reports whether a checklist@1 block encodes SC-20 QC gates.
func IsQCGateChecklist(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "checklist" {
		return false
	}
	for _, it := range mapSlice(data["items"]) {
		if strings.EqualFold(textValue(it, "item_kind"), "qc_gate") || textValue(it, "condition") != "" {
			return true
		}
	}
	return false
}

// BlankQCGateModel builds a clean If/Else troubleshooting QC checklist binding explicit dependencies if provided.
func BlankQCGateModel(depIDsByGate map[string][]string) QCGateModel {
	m := DefaultQCGateModel()
	for i := range m.Gates {
		if deps, ok := depIDsByGate[m.Gates[i].ID]; ok {
			m.Gates[i].DependentOperationIDs = append([]string(nil), deps...)
		}
	}
	return m
}

// DefaultQCGateModel builds canonical RNA & Western Blot troubleshooting QC gates.
func DefaultQCGateModel() QCGateModel {
	return QCGateModel{
		ID:    "check-qc-gate",
		Title: "实验质控决策树 (If / Else QC 门控)",
		Gates: []QCGateRule{
			{
				ID:          "qc-rna-purity",
				Label:       "RNA 纯度与完整度门控",
				Condition:   "A260/A280 ∈ [1.8, 2.1] 且 RIN >= 7.0",
				PassAction:  "放行进入逆转录与 qPCR 体系",
				FailAction:  "止损：重提 RNA 或标记低质量剔除",
				AbortOnFail: true,
				Outcome:     "pending",
			},
			{
				ID:          "qc-ponceau-transfer",
				Label:       "转膜 Ponceau S 均一性检查",
				Condition:   "条带清晰无气泡、上样内参条带 CV < 15%",
				PassAction:  "继续封闭并孵育一抗",
				FailAction:  "补救：重跑 SDS-PAGE / 调整转膜时间",
				AbortOnFail: false,
				Outcome:     "pending",
			},
		},
	}
}

// EvaluateQCGates counts gate statuses and detects hard downstream abort conditions.
func EvaluateQCGates(m QCGateModel) QCGateEval {
	eval := QCGateEval{TotalGates: len(m.Gates)}
	aborts := []string{}
	for _, g := range m.Gates {
		switch strings.ToLower(strings.TrimSpace(g.Outcome)) {
		case "pass":
			eval.PassedCount++
		case "fail":
			eval.FailedCount++
			if g.AbortOnFail {
				eval.HasAbortTriggered = true
				eval.AbortedGateIDs = append(eval.AbortedGateIDs, g.ID)
				aborts = append(aborts, fmt.Sprintf("%s -> %s", g.Label, g.FailAction))
			}
		default:
			eval.PendingCount++
		}
	}
	if len(aborts) > 0 {
		eval.AbortedSummary = strings.Join(aborts, "；")
	}
	return eval
}

// ToBlockMap serializes QCGateModel into a valid checklist@1 map.
func (m QCGateModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "check-qc-gate")
	title := firstNonEmpty(strings.TrimSpace(m.Title), "实验质控决策树 (QC 门控)")
	items := make([]any, 0, len(m.Gates))
	for _, g := range m.Gates {
		outcome := firstNonEmpty(strings.ToLower(strings.TrimSpace(g.Outcome)), "pending")
		deps := make([]any, 0, len(g.DependentOperationIDs))
		for _, dep := range g.DependentOperationIDs {
			deps = append(deps, dep)
		}
		item := map[string]any{
			"id":            g.ID,
			"label":         g.Label,
			"done":          outcome == "pass",
			"blocking":      true,
			"item_kind":     "qc_gate",
			"condition":     g.Condition,
			"pass_action":   g.PassAction,
			"fail_action":   g.FailAction,
			"abort_on_fail": g.AbortOnFail,
			"outcome":       outcome,
			"note":          g.Note,
		}
		if len(deps) > 0 {
			item["dependent_op_ids"] = deps
		}
		items = append(items, item)
	}
	return map[string]any{
		"kind":   "checklist",
		"id":     id,
		"schema": 1,
		"title":  title,
		"items":  items,
	}
}

// ParseQCGatesFromChecklist parses a checklist@1 map into QCGateModel.
func ParseQCGatesFromChecklist(data map[string]any) (QCGateModel, bool) {
	if !IsQCGateChecklist(data) {
		return QCGateModel{}, false
	}
	out := QCGateModel{
		ID:    textValue(data, "id"),
		Title: firstNonEmpty(textValue(data, "title"), "实验质控决策树 (QC 门控)"),
	}
	for _, it := range mapSlice(data["items"]) {
		abortOnFail, _ := it["abort_on_fail"].(bool)
		done, _ := it["done"].(bool)
		outcome := strings.ToLower(textValue(it, "outcome"))
		if outcome == "" {
			if done {
				outcome = "pass"
			} else {
				outcome = "pending"
			}
		}
		out.Gates = append(out.Gates, QCGateRule{
			ID:                    textValue(it, "id"),
			Label:                 textValue(it, "label"),
			Condition:             textValue(it, "condition"),
			PassAction:            textValue(it, "pass_action"),
			FailAction:            textValue(it, "fail_action"),
			AbortOnFail:           abortOnFail,
			DependentOperationIDs: stringList(it, "dependent_op_ids"),
			Outcome:               outcome,
			Note:                  textValue(it, "note"),
		})
	}
	return out, true
}
