package asterdoc

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/analysis"
)

// GroupCompareInputRow records one raw measurement row for SC-27 (either Ct or general metric).
type GroupCompareInputRow struct {
	Group          string  `json:"group"`
	SampleID       string  `json:"sampleID"`
	PairID         string  `json:"pairID,omitempty"`
	Gene           string  `json:"gene,omitempty"`
	IsReference    bool    `json:"isReference,omitempty"`
	TechnicalRepID string  `json:"technicalRepID,omitempty"`
	Value          float64 `json:"value"`
}

// UnblindAuditRecord records when an analyst explicitly revealed blinded group labels.
type UnblindAuditRecord struct {
	UnblindedAt string `json:"unblindedAt"`
	Operator    string `json:"operator,omitempty"`
	Reason      string `json:"reason"`
}

// GroupCompareModel is the canonical SC-27 payload persisted in data_table@1 (`schema_id: "group_compare"`).
type GroupCompareModel struct {
	ID                      string                 `json:"id"`
	Title                   string                 `json:"title"`
	SourceRef               string                 `json:"sourceRef,omitempty"`
	CompareMode             string                 `json:"compareMode"` // "ddct_qpcr" | "group_metric"
	TestKind                string                 `json:"testKind"`    // "auto" | "welch_t" | "paired_t" | "mann_whitney" | "one_way_anova"
	TestScale               string                 `json:"testScale,omitempty"` // "delta_ct" (default) | "fold_change"
	AmplificationEfficiency float64                `json:"amplificationEfficiency,omitempty"`
	ControlGroup            string                 `json:"controlGroup"`
	ReferenceGene           string                 `json:"referenceGene,omitempty"`
	TargetGene              string                 `json:"targetGene,omitempty"`
	MetricUnit              string                 `json:"metricUnit,omitempty"`
	Blinded                 bool                   `json:"blinded"`
	UnblindAudit            []UnblindAuditRecord   `json:"unblindAudit,omitempty"`
	Rows                    []GroupCompareInputRow `json:"rows"`
}

// GroupCompareEval holds the computed ΔΔCt + inferential test summary and blinding/pseudo-rep guards.
type GroupCompareEval struct {
	Valid                 bool                         `json:"valid"`
	Error                 string                       `json:"error,omitempty"`
	DeltaDeltaCt          *analysis.DeltaDeltaCtResult `json:"deltaDeltaCt,omitempty"`
	Comparison            *analysis.GroupCompareResult `json:"comparison,omitempty"`
	PseudoReplicationWarn string                       `json:"pseudoReplicationWarn,omitempty"`
	PairingWarn           string                       `json:"pairingWarn,omitempty"`
}

// IsGroupCompareModule reports whether a data_table@1 payload encodes SC-27.
func IsGroupCompareModule(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "data_table" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(textValue(data, "schema_id")), "group_compare")
}

// BlankGroupCompareModel builds a clean blank SC-27 analysis block without fabricated Ct measurements.
func BlankGroupCompareModel(sourceRef string) GroupCompareModel {
	return GroupCompareModel{
		ID:                      "table-group-compare",
		Title:                   "独立样本统计比较与 qPCR ΔΔCt 定量",
		SourceRef:               strings.TrimSpace(sourceRef),
		CompareMode:             "ddct_qpcr",
		TestKind:                "welch_t",
		TestScale:               "delta_ct",
		AmplificationEfficiency: 2.0,
		ControlGroup:            "Control",
		ReferenceGene:           "GAPDH",
		TargetGene:              "",
		MetricUnit:              "ΔCt / FoldChange",
		Blinded:                 false,
	}
}

// DefaultGroupCompareModel builds a realistic blinded qPCR ΔΔCt multi-unit fixture (n=3 per group × 2 tech reps).
func DefaultGroupCompareModel() GroupCompareModel {
	rows := []GroupCompareInputRow{}
	ctrlT := []float64{24.8, 25.0, 25.2}
	modT := []float64{22.8, 23.0, 23.2}
	for i, c := range ctrlT {
		smp := fmt.Sprintf("Ctrl-U%d", i+1)
		for rep := 1; rep <= 2; rep++ {
			delta := float64(rep)*0.08 - 0.04
			rows = append(rows,
				GroupCompareInputRow{Group: "Control", SampleID: smp, Gene: "COL1A1", TechnicalRepID: fmt.Sprintf("R%d", rep), Value: c + delta},
				GroupCompareInputRow{Group: "Control", SampleID: smp, Gene: "GAPDH", IsReference: true, TechnicalRepID: fmt.Sprintf("R%d", rep), Value: 20.0 + delta},
			)
		}
	}
	for i, c := range modT {
		smp := fmt.Sprintf("DrugX-U%d", i+1)
		for rep := 1; rep <= 2; rep++ {
			delta := float64(rep)*0.08 - 0.04
			rows = append(rows,
				GroupCompareInputRow{Group: "DrugX", SampleID: smp, Gene: "COL1A1", TechnicalRepID: fmt.Sprintf("R%d", rep), Value: c + delta},
				GroupCompareInputRow{Group: "DrugX", SampleID: smp, Gene: "GAPDH", IsReference: true, TechnicalRepID: fmt.Sprintf("R%d", rep), Value: 20.0 + delta},
			)
		}
	}
	return GroupCompareModel{
		ID:                      "table-group-compare",
		Title:                   "独立样本统计比较与 qPCR ΔΔCt 定量",
		SourceRef:               "table-factorial",
		CompareMode:             "ddct_qpcr",
		TestKind:                "welch_t",
		TestScale:               "delta_ct",
		AmplificationEfficiency: 2.0,
		ControlGroup:            "Control",
		ReferenceGene:           "GAPDH",
		TargetGene:              "COL1A1",
		MetricUnit:              "FoldChange",
		Blinded:                 true,
		Rows:                    rows,
	}
}

// BlindRedactedView returns a scrubbed observation copy suitable for blinded display / ACI reads
// without leaking real group labels or informative SampleIDs while Blinded is true.
func (m GroupCompareModel) BlindRedactedView() GroupCompareModel {
	cp := m
	cp.Rows = make([]GroupCompareInputRow, len(m.Rows))
	copy(cp.Rows, m.Rows)
	if !m.Blinded {
		return cp
	}
	groupAlias := map[string]string{}
	sampleAlias := map[string]string{}
	nextGrp := 0
	nextSmp := 0
	for i := range cp.Rows {
		g := cp.Rows[i].Group
		if _, ok := groupAlias[g]; !ok {
			groupAlias[g] = fmt.Sprintf("Blind-%c", 'A'+rune(nextGrp%26))
			nextGrp++
		}
		s := cp.Rows[i].SampleID
		if _, ok := sampleAlias[s]; !ok {
			nextSmp++
			sampleAlias[s] = fmt.Sprintf("Unit-%02d", nextSmp)
		}
		cp.Rows[i].Group = groupAlias[g]
		cp.Rows[i].SampleID = sampleAlias[s]
	}
	if alias, ok := groupAlias[m.ControlGroup]; ok {
		cp.ControlGroup = alias
	}
	return cp
}

// UnblindGroupCompare reveals real group labels and records an audit entry.
func UnblindGroupCompare(m *GroupCompareModel, operator, reason, timestamp string) error {
	if m == nil {
		return fmt.Errorf("group_compare: nil model")
	}
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("解盲必须填写审计原因 (Reason)")
	}
	m.Blinded = false
	m.UnblindAudit = append(m.UnblindAudit, UnblindAuditRecord{
		UnblindedAt: timestamp,
		Operator:    strings.TrimSpace(operator),
		Reason:      strings.TrimSpace(reason),
	})
	return nil
}

// EvaluateGroupCompare computes biological-unit ΔΔCt or direct group hypothesis test + pseudo-replication guard.
func EvaluateGroupCompare(m GroupCompareModel) GroupCompareEval {
	if len(m.Rows) == 0 {
		return GroupCompareEval{Valid: false, Error: "尚无待比较的实测数据行"}
	}
	if strings.EqualFold(strings.TrimSpace(m.CompareMode), "ddct_qpcr") {
		in := make([]analysis.DeltaCtInput, 0, len(m.Rows))
		for _, r := range m.Rows {
			in = append(in, analysis.DeltaCtInput{
				Group:          r.Group,
				SampleID:       r.SampleID,
				PairID:         r.PairID,
				Gene:           firstNonEmpty(r.Gene, m.TargetGene),
				Ct:             r.Value,
				IsReference:    r.IsReference || (m.ReferenceGene != "" && strings.EqualFold(r.Gene, m.ReferenceGene)),
				TechnicalRepID: r.TechnicalRepID,
			})
		}
		dd, err := analysis.ComputeDeltaDeltaCtWithOptions(in, analysis.DeltaDeltaCtOptions{
			ReferenceGene:           m.ReferenceGene,
			TargetGene:              m.TargetGene,
			ControlGroup:            m.ControlGroup,
			TestKind:                m.TestKind,
			TestScale:               firstNonEmpty(m.TestScale, "delta_ct"),
			AmplificationEfficiency: m.AmplificationEfficiency,
			Blinded:                 m.Blinded,
		})
		if err != nil {
			return GroupCompareEval{Valid: false, Error: err.Error()}
		}
		var pairWarn string
		if dd.StatsComparison != nil {
			pairWarn = dd.StatsComparison.PairingWarn
		}
		return GroupCompareEval{
			Valid:                 true,
			DeltaDeltaCt:          &dd,
			Comparison:            dd.StatsComparison,
			PseudoReplicationWarn: dd.PseudoReplicationWarn,
			PairingWarn:           pairWarn,
		}
	}
	meas := make([]analysis.GroupMeasurement, 0, len(m.Rows))
	for _, r := range m.Rows {
		meas = append(meas, analysis.GroupMeasurement{
			Group:    r.Group,
			SampleID: r.SampleID,
			PairID:   r.PairID,
			Value:    r.Value,
		})
	}
	cmp, err := analysis.CompareGroups(meas, analysis.GroupCompareOptions{
		TestKind:     m.TestKind,
		ControlGroup: m.ControlGroup,
		Blinded:      m.Blinded,
	})
	if err != nil {
		return GroupCompareEval{Valid: false, Error: err.Error()}
	}
	return GroupCompareEval{
		Valid:                 true,
		Comparison:            &cmp,
		PseudoReplicationWarn: cmp.PseudoReplicationWarn,
		PairingWarn:           cmp.PairingWarn,
	}
}

// ToBlockMap serializes GroupCompareModel into a valid data_table@1 map.
func (m GroupCompareModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "table-group-compare")
	title := firstNonEmpty(strings.TrimSpace(m.Title), "独立样本统计比较与 ΔΔCt 定量")
	cols := []map[string]any{
		{"key": "group", "label": "组别", "value_kind": "text"},
		{"key": "sample_id", "label": "独立样本 ID", "value_kind": "text"},
		{"key": "pair_id", "label": "配对 ID", "value_kind": "text"},
		{"key": "gene", "label": "基因/指标", "value_kind": "text"},
		{"key": "tech_rep", "label": "技术复孔", "value_kind": "text"},
		{"key": "value", "label": "实测值", "value_kind": "number"},
	}
	audits := make([]any, 0, len(m.UnblindAudit))
	for _, au := range m.UnblindAudit {
		audits = append(audits, map[string]any{
			"unblinded_at": au.UnblindedAt,
			"operator":     au.Operator,
			"reason":       au.Reason,
		})
	}
	rows := make([]any, 0, len(m.Rows)+1)
	rows = append(rows, map[string]any{
		"_meta":                    "group_compare_config",
		"compare_mode":             firstNonEmpty(m.CompareMode, "ddct_qpcr"),
		"test_kind":                firstNonEmpty(m.TestKind, "welch_t"),
		"test_scale":               firstNonEmpty(m.TestScale, "delta_ct"),
		"amplification_efficiency": m.AmplificationEfficiency,
		"control_group":            m.ControlGroup,
		"reference_gene":           m.ReferenceGene,
		"target_gene":              m.TargetGene,
		"metric_unit":              m.MetricUnit,
		"blinded":                  m.Blinded,
		"unblind_audit":            audits,
	})
	for _, r := range m.Rows {
		rows = append(rows, map[string]any{
			"group":        r.Group,
			"sample_id":    r.SampleID,
			"pair_id":      r.PairID,
			"gene":         r.Gene,
			"is_reference": r.IsReference,
			"tech_rep":     r.TechnicalRepID,
			"value":        r.Value,
		})
	}
	out := map[string]any{
		"kind":      "data_table",
		"id":        id,
		"schema":    1,
		"title":     title,
		"schema_id": "group_compare",
		"columns":   cols,
		"rows":      rows,
	}
	if strings.TrimSpace(m.SourceRef) != "" {
		out["source_ref"] = strings.TrimSpace(m.SourceRef)
	}
	return out
}

// ParseGroupCompare parses a data_table@1 map into GroupCompareModel.
func ParseGroupCompare(data map[string]any) (GroupCompareModel, bool) {
	if !IsGroupCompareModule(data) {
		return GroupCompareModel{}, false
	}
	out := GroupCompareModel{
		ID:          textValue(data, "id"),
		Title:       firstNonEmpty(textValue(data, "title"), "独立样本统计比较与 ΔΔCt 定量"),
		SourceRef:   textValue(data, "source_ref"),
		CompareMode: "ddct_qpcr",
		TestKind:    "welch_t",
	}
	for _, rm := range mapSlice(data["rows"]) {
		if textValue(rm, "_meta") == "group_compare_config" {
			out.CompareMode = firstNonEmpty(textValue(rm, "compare_mode"), "ddct_qpcr")
			out.TestKind = firstNonEmpty(textValue(rm, "test_kind"), "welch_t")
			out.TestScale = firstNonEmpty(textValue(rm, "test_scale"), "delta_ct")
			if eff, ok := numericValue(rm["amplification_efficiency"]); ok && eff > 1 {
				out.AmplificationEfficiency = eff
			} else {
				out.AmplificationEfficiency = 2.0
			}
			out.ControlGroup = textValue(rm, "control_group")
			out.ReferenceGene = textValue(rm, "reference_gene")
			out.TargetGene = textValue(rm, "target_gene")
			out.MetricUnit = textValue(rm, "metric_unit")
			out.Blinded, _ = rm["blinded"].(bool)
			for _, am := range mapSlice(rm["unblind_audit"]) {
				out.UnblindAudit = append(out.UnblindAudit, UnblindAuditRecord{
					UnblindedAt: textValue(am, "unblinded_at"),
					Operator:    textValue(am, "operator"),
					Reason:      textValue(am, "reason"),
				})
			}
			continue
		}
		val, _ := numericValue(rm["value"])
		isRef, _ := rm["is_reference"].(bool)
		out.Rows = append(out.Rows, GroupCompareInputRow{
			Group:          textValue(rm, "group"),
			SampleID:       textValue(rm, "sample_id"),
			PairID:         textValue(rm, "pair_id"),
			Gene:           textValue(rm, "gene"),
			IsReference:    isRef,
			TechnicalRepID: textValue(rm, "tech_rep"),
			Value:          val,
		})
	}
	return out, true
}
