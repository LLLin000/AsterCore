package asterdoc

import (
	"fmt"
	"sort"
	"strings"
)

// AllocationAssayTarget defines one assay/marker column in an SC-09 Sample × Assay matrix.
type AllocationAssayTarget struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	ControlEnabled bool   `json:"controlEnabled,omitempty"`
	ControlLabel   string `json:"controlLabel,omitempty"`
}

// AllocationSampleRow represents one independent sample (or explicit control row) in SC-09.
type AllocationSampleRow struct {
	SampleID    string          `json:"sampleID"`
	Group       string          `json:"group,omitempty"`
	Role        string          `json:"role,omitempty"` // "sample" | "negative_control" | "positive_control" | "blank"
	Assignments map[string]bool `json:"assignments,omitempty"`
	AliquotUL   float64         `json:"aliquotUL,omitempty"`
	AvailableUL float64         `json:"availableUL,omitempty"`
}

// AllocationControlRow represents one dedicated independent negative/no-primary control row.
// Controls live strictly outside biological sample rows and never inflate independent n.
type AllocationControlRow struct {
	ControlID   string `json:"controlID"`
	Label       string `json:"label"`
	ControlKind string `json:"controlKind"` // e.g. "no_primary"
	AssayKey    string `json:"assayKey"`
	Role        string `json:"role"` // "negative_control"
}

// AllocationMatrixModel is the canonical representation of SC-09 persisted in data_table@1
// with schema_id: "allocation_matrix".
type AllocationMatrixModel struct {
	Title     string                  `json:"title"`
	SourceRef string                  `json:"sourceRef,omitempty"`
	Samples   []AllocationSampleRow   `json:"samples,omitempty"`
	Assays    []AllocationAssayTarget `json:"assays,omitempty"`
	Controls  []AllocationControlRow  `json:"controls,omitempty"`
}

// AllocationDiagnostic reports scientific or completeness warnings/errors on SC-09.
type AllocationDiagnostic struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	SampleID string `json:"sampleID,omitempty"`
	AssayKey string `json:"assayKey,omitempty"`
	Message  string `json:"message"`
}

// AllocationAuditSummary strictly separates independent samples from assay units and controls.
type AllocationAuditSummary struct {
	IndependentSampleCount int                    `json:"independentSampleCount"`
	AssayUnitCount         int                    `json:"assayUnitCount"`
	ControlCount           int                    `json:"controlCount"`
	TotalUnitCount         int                    `json:"totalUnitCount"`
	PerAssaySampleCount    map[string]int         `json:"perAssaySampleCount,omitempty"`
	PerAssayControlCount   map[string]int         `json:"perAssayControlCount,omitempty"`
	Diagnostics            []AllocationDiagnostic `json:"diagnostics,omitempty"`
}

// IsAllocationMatrixModule reports whether a data_table@1 payload is an SC-09 Sample × Assay matrix.
func IsAllocationMatrixModule(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "data_table" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(textValue(data, "schema_id")), "allocation_matrix")
}

// NormalizeAssayKey turns a display assay label (e.g. "COL1", "Anti-OCN") into a stable column key.
func NormalizeAssayKey(label string) string {
	frag := sanitizeIDFrag(label)
	if frag == "" || frag == "item" {
		frag = "assay"
	}
	if strings.HasPrefix(frag, "assay-") || strings.HasPrefix(frag, "assay_") {
		return strings.ReplaceAll(frag, "-", "_")
	}
	return "assay_" + strings.ReplaceAll(frag, "-", "_")
}

func isControlRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "negative_control", "no_primary_control", "positive_control", "blank", "ntc":
		return true
	default:
		return false
	}
}

func isAssignedCell(v any) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case int:
		return x != 0
	case int64:
		return x != 0
	case float64:
		return x != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		return s == "1" || s == "true" || s == "yes" || s == "y" || s == "●" || s == "✓"
	default:
		return false
	}
}

func isControlLookingSampleID(sampleID string) bool {
	low := strings.ToLower(strings.TrimSpace(sampleID))
	if low == "" {
		return false
	}
	for _, cue := range []string{"no-primary", "no_primary", "noprimary", "neg_ctrl", "neg-ctrl", "negative_ctrl", "blank", "ctrl-", "ctrl_"} {
		if strings.Contains(low, cue) {
			return true
		}
	}
	return low == "ctrl" || low == "nc" || low == "neg"
}

// ParseAllocationMatrix parses a data_table@1 (schema_id: "allocation_matrix") into AllocationMatrixModel.
func ParseAllocationMatrix(data map[string]any) (AllocationMatrixModel, error) {
	if !IsAllocationMatrixModule(data) {
		return AllocationMatrixModel{}, fmt.Errorf("module is not an allocation_matrix data_table")
	}
	m := AllocationMatrixModel{
		Title:     firstNonEmpty(textValue(data, "title"), "样本–检测分配矩阵"),
		SourceRef: textValue(data, "source_ref"),
	}

	assayIdxByKey := map[string]int{}
	for _, cm := range mapSlice(data["columns"]) {
		key := textValue(cm, "key")
		label := firstNonEmpty(textValue(cm, "label"), key)
		if key == "" {
			continue
		}
		if strings.HasPrefix(key, "assay_") {
			if _, ok := assayIdxByKey[key]; !ok {
				assayIdxByKey[key] = len(m.Assays)
				m.Assays = append(m.Assays, AllocationAssayTarget{
					Key:          key,
					Label:        label,
					ControlLabel: "Ctrl-" + label,
				})
			}
		}
	}

	seenCtrl := map[string]bool{}
	for idx, rm := range mapSlice(data["rows"]) {
		if textValue(rm, "_meta") == "allocation_assays" {
			for _, am := range mapSlice(rm["assays"]) {
				key := strings.TrimSpace(textValue(am, "key"))
				if key == "" {
					continue
				}
				lbl := firstNonEmpty(textValue(am, "label"), strings.TrimPrefix(key, "assay_"))
				ctrlEnabled, _ := am["control_enabled"].(bool)
				ctrlLabel := firstNonEmpty(textValue(am, "control_label"), "Ctrl-"+lbl)
				if aIdx, ok := assayIdxByKey[key]; !ok {
					assayIdxByKey[key] = len(m.Assays)
					m.Assays = append(m.Assays, AllocationAssayTarget{
						Key:            key,
						Label:          lbl,
						ControlEnabled: ctrlEnabled,
						ControlLabel:   ctrlLabel,
					})
				} else if ctrlEnabled && !m.Assays[aIdx].ControlEnabled {
					m.Assays[aIdx].ControlEnabled = true
					m.Assays[aIdx].ControlLabel = ctrlLabel
				}
			}
			continue
		}
		sid := firstNonEmpty(textValue(rm, "sample_id"), textValue(rm, "id"), fmt.Sprintf("S%02d", idx+1))
		role := strings.ToLower(strings.TrimSpace(textValue(rm, "role")))
		if role == "" {
			role = "sample"
		}
		grp := textValue(rm, "group")
		ctrlKind := textValue(rm, "control_kind")

		assign := map[string]bool{}
		for _, a := range m.Assays {
			if isAssignedCell(rm[a.Key]) {
				assign[a.Key] = true
			}
		}
		// Fallback for rows referencing assay keys before columns/_meta were populated.
		// Sort keys so assay order is deterministic across runs.
		var extraAssayKeys []string
		for k := range rm {
			if strings.HasPrefix(k, "assay_") {
				extraAssayKeys = append(extraAssayKeys, k)
			}
		}
		sort.Strings(extraAssayKeys)
		for _, k := range extraAssayKeys {
			if _, ok := assayIdxByKey[k]; !ok {
				assayIdxByKey[k] = len(m.Assays)
				lbl := strings.TrimPrefix(k, "assay_")
				m.Assays = append(m.Assays, AllocationAssayTarget{
					Key:          k,
					Label:        lbl,
					ControlLabel: "Ctrl-" + lbl,
				})
			}
			if isAssignedCell(rm[k]) {
				assign[k] = true
			}
		}

		if isControlRole(role) {
			if ctrlKind == "" {
				ctrlKind = "no_primary"
			}
			assignedKeys := make([]string, 0, len(assign))
			for k, on := range assign {
				if on {
					assignedKeys = append(assignedKeys, k)
				}
			}
			sort.Strings(assignedKeys)
			if len(assignedKeys) == 0 {
				// Do NOT silently bind an unmapped control row to Assays[0] (SCI-002/SCI-003).
				m.Controls = append(m.Controls, AllocationControlRow{
					ControlID:   sid,
					Label:       sid,
					ControlKind: ctrlKind,
					AssayKey:    "",
				})
				continue
			}
			for _, ak := range assignedKeys {
				cKey := sid + "::" + ak
				if seenCtrl[cKey] {
					continue
				}
				seenCtrl[cKey] = true
				m.Controls = append(m.Controls, AllocationControlRow{
					ControlID:   sid,
					Label:       sid,
					ControlKind: ctrlKind,
					AssayKey:    ak,
					Role:        role,
				})
				if aIdx, ok := assayIdxByKey[ak]; ok {
					m.Assays[aIdx].ControlEnabled = true
					m.Assays[aIdx].ControlLabel = sid
				}
			}
			continue
		}

		aliq, _ := numericValue(rm["aliquot_ul"])
		avail, _ := numericValue(rm["available_ul"])
		m.Samples = append(m.Samples, AllocationSampleRow{
			SampleID:    sid,
			Group:       grp,
			Role:        role,
			Assignments: assign,
			AliquotUL:   aliq,
			AvailableUL: avail,
		})
	}
	return m, nil
}

// SerializeAllocationMatrix encodes an AllocationMatrixModel into a minimal canonical data_table@1 map (D-XC13-1).
func SerializeAllocationMatrix(id, title string, m AllocationMatrixModel) map[string]any {
	if strings.TrimSpace(title) == "" {
		title = firstNonEmpty(m.Title, "样本–检测分配矩阵")
	}
	assays := append([]AllocationAssayTarget(nil), m.Assays...)
	for i := range assays {
		if strings.TrimSpace(assays[i].Key) == "" {
			assays[i].Key = NormalizeAssayKey(assays[i].Label)
		}
		if strings.TrimSpace(assays[i].Label) == "" {
			assays[i].Label = strings.TrimPrefix(assays[i].Key, "assay_")
		}
	}

	rows := make([]any, 0, len(m.Samples)+len(m.Controls)+1)
	if len(assays) > 0 {
		metaAssays := make([]any, 0, len(assays))
		for _, a := range assays {
			entry := map[string]any{
				"key":   a.Key,
				"label": a.Label,
			}
			if a.ControlEnabled {
				entry["control_enabled"] = true
				if strings.TrimSpace(a.ControlLabel) != "" {
					entry["control_label"] = a.ControlLabel
				}
			}
			metaAssays = append(metaAssays, entry)
		}
		rows = append(rows, map[string]any{
			"_meta":  "allocation_assays",
			"assays": metaAssays,
		})
	}
	for _, s := range m.Samples {
		role := strings.TrimSpace(s.Role)
		if role == "" {
			role = "sample"
		}
		rm := map[string]any{
			"sample_id": s.SampleID,
			"group":     s.Group,
			"role":      role,
		}
		if s.AliquotUL > 0 {
			rm["aliquot_ul"] = s.AliquotUL
		}
		if s.AvailableUL > 0 {
			rm["available_ul"] = s.AvailableUL
		}
		for _, a := range assays {
			if s.Assignments != nil && s.Assignments[a.Key] {
				rm[a.Key] = "1"
			} else {
				rm[a.Key] = "0"
			}
		}
		rows = append(rows, rm)
	}

	// Emit dedicated independent control rows cleanly separated by role: negative_control
	emittedCtrlByAssay := map[string]bool{}
	for _, ctrl := range m.Controls {
		if ctrl.AssayKey == "" {
			continue
		}
		emittedCtrlByAssay[ctrl.AssayKey] = true
		lbl := firstNonEmpty(ctrl.Label, ctrl.ControlID, "Ctrl-"+ctrl.AssayKey)
		cKind := firstNonEmpty(ctrl.ControlKind, "no_primary")
		cRole := firstNonEmpty(ctrl.Role, "negative_control")
		rm := map[string]any{
			"sample_id":    lbl,
			"group":        "阴性对照",
			"role":         cRole,
			"control_kind": cKind,
		}
		for _, a := range assays {
			if a.Key == ctrl.AssayKey {
				rm[a.Key] = "1"
			} else {
				rm[a.Key] = "0"
			}
		}
		rows = append(rows, rm)
	}
	for _, a := range assays {
		if a.ControlEnabled && !emittedCtrlByAssay[a.Key] {
			lbl := firstNonEmpty(a.ControlLabel, "Ctrl-"+a.Label)
			rm := map[string]any{
				"sample_id":    lbl,
				"group":        "阴性对照",
				"role":         "negative_control",
				"control_kind": "no_primary",
			}
			for _, other := range assays {
				if other.Key == a.Key {
					rm[other.Key] = "1"
				} else {
					rm[other.Key] = "0"
				}
			}
			rows = append(rows, rm)
		}
	}

	out := map[string]any{
		"kind":      "data_table",
		"id":        id,
		"schema":    1,
		"title":     title,
		"schema_id": "allocation_matrix",
		"rows":      rows,
	}
	if strings.TrimSpace(m.SourceRef) != "" {
		out["source_ref"] = strings.TrimSpace(m.SourceRef)
	}
	return out
}

// AuditAllocationMatrix computes independent sample counts, assay units, control counts,
// and scientific integrity diagnostics without ever conflating controls or assay units with n.
func AuditAllocationMatrix(m AllocationMatrixModel) AllocationAuditSummary {
	sum := AllocationAuditSummary{
		PerAssaySampleCount:  map[string]int{},
		PerAssayControlCount: map[string]int{},
	}

	seenSampleIDs := map[string]bool{}
	dupReported := map[string]bool{}
	for _, s := range m.Samples {
		if isControlRole(s.Role) {
			continue
		}
		sid := strings.TrimSpace(s.SampleID)
		if sid != "" {
			if seenSampleIDs[sid] && !dupReported[sid] {
				dupReported[sid] = true
				sum.Diagnostics = append(sum.Diagnostics, AllocationDiagnostic{
					Code:     "SCI-ALLOC-DUP-SAMPLE",
					Severity: "error",
					SampleID: sid,
					Message:  fmt.Sprintf("样本 %s 重复出现，独立样本数不得重复计数", sid),
				})
			} else if !seenSampleIDs[sid] {
				seenSampleIDs[sid] = true
				sum.IndependentSampleCount++
			}
		}
		if isControlLookingSampleID(sid) {
			sum.Diagnostics = append(sum.Diagnostics, AllocationDiagnostic{
				Code:     "SCI-ALLOC-CTRL-POLLUTION",
				Severity: "warning",
				SampleID: sid,
				Message:  fmt.Sprintf("条目 %s 疑似阴性对照却标为样本角色，请移入独立阴性对照行以免污染独立样本数 n", sid),
			})
		}

		assignedCount := 0
		for _, a := range m.Assays {
			if s.Assignments != nil && s.Assignments[a.Key] {
				assignedCount++
				sum.AssayUnitCount++
				sum.PerAssaySampleCount[a.Key]++
			}
		}
		if s.AvailableUL > 0 && s.AliquotUL > 0 && float64(assignedCount)*s.AliquotUL > s.AvailableUL+1e-9 {
			need := float64(assignedCount) * s.AliquotUL
			sum.Diagnostics = append(sum.Diagnostics, AllocationDiagnostic{
				Code:     "SCI-ALLOC-LOW-VOL",
				Severity: "warning",
				SampleID: sid,
				Message:  fmt.Sprintf("样本 %s 分配 %d 项检测共需 %.1f µL，超出可用余量 %.1f µL", sid, assignedCount, need, s.AvailableUL),
			})
		}
	}

	ctrlByAssay := map[string]bool{}
	for _, c := range m.Controls {
		if c.AssayKey == "" {
			continue
		}
		ctrlByAssay[c.AssayKey] = true
		sum.ControlCount++
		sum.PerAssayControlCount[c.AssayKey]++
	}
	for _, a := range m.Assays {
		if a.ControlEnabled && !ctrlByAssay[a.Key] {
			ctrlByAssay[a.Key] = true
			sum.ControlCount++
			sum.PerAssayControlCount[a.Key]++
		}
		if sum.PerAssaySampleCount[a.Key] > 0 && !ctrlByAssay[a.Key] {
			sum.Diagnostics = append(sum.Diagnostics, AllocationDiagnostic{
				Code:     "SCI-ALLOC-NO-CTRL",
				Severity: "warning",
				AssayKey: a.Key,
				Message:  fmt.Sprintf("检测指标 %s 尚未设置独立阴性对照（No-primary）", a.Label),
			})
		}
	}

	sum.TotalUnitCount = sum.AssayUnitCount + sum.ControlCount
	return sum
}
