// Package astercore implements AsterLab's Pure Go unified scientific core
// (ADR-0002): graded scientific diagnostics, ARRIVE 2.0 experimental unit checks,
// deterministic assay projection/analysis (CCK-8, RT-qPCR), and Vault-native validation.
package core

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
)

// Severity matches CONTEXT.md ValidationIssue levels.
type Severity string

const (
	SeverityBlocking          Severity = "blocking"
	SeverityNeedsConfirmation Severity = "needs_confirmation"
	SeverityAdvisory          Severity = "advisory"
)

// Diagnostic is a machine-readable scientific/structural finding with stable code & path.
type Diagnostic struct {
	Code       string   `json:"code"`
	Severity   Severity `json:"severity"`
	Path       string   `json:"path"`
	Message    string   `json:"message"`
	NextAction string   `json:"next_action,omitempty"`
}

// AssessmentReport summarizes readiness & graded scientific issues for an AsterML document.
type AssessmentReport struct {
	Ready       bool         `json:"ready"`
	Blocking    int          `json:"blocking"`
	Confirm     int          `json:"needs_confirmation"`
	Advisory    int          `json:"advisory"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

// AssessDocument evaluates structural validity, ARRIVE 2.0 experimental unit vs
// replicate separation, control presence, concentration bounds, and pantry refs.
func AssessDocument(doc *asterdoc.Document, knownPantryCodes map[string]bool) AssessmentReport {
	var rep AssessmentReport
	add := func(code string, sev Severity, path, msg, next string) {
		rep.Diagnostics = append(rep.Diagnostics, Diagnostic{
			Code:       code,
			Severity:   sev,
			Path:       path,
			Message:    msg,
			NextAction: next,
		})
		switch sev {
		case SeverityBlocking:
			rep.Blocking++
		case SeverityNeedsConfirmation:
			rep.Confirm++
		case SeverityAdvisory:
			rep.Advisory++
		}
	}

	if doc == nil {
		add("DOC_MISSING", SeverityBlocking, "document", "文档未能正常加载，请检查实验内容格式。", "可从右上角菜单打开高级源码视图排查。")
		return rep
	}

	fm, _, _ := asterdoc.ScanFrontmatter(doc.Source)
	if strings.TrimSpace(fm.Title) == "" {
		add("MISSING_TITLE", SeverityNeedsConfirmation, "frontmatter.title", "缺少实验标题。", "在文档顶部输入实验名称。")
	}

	var hasControlGroup, hasAnyGroup, hasPlate, hasStep bool
	var multiTreatmentGroupTable bool
	var plateTotalAssigned int
	if st := asterdoc.ParseStepTree(doc.Source, doc); st != nil && len(st.Roots) > 0 {
		hasStep = true
	}

	// Pre-scan all plates so group_table diagnostics can cross-check explicit blank well roles
	// regardless of module order in the document.
	type plateWellRef struct {
		plateID string
		well    string
	}
	groupMappedWells := map[string][]plateWellRef{}
	plateWellRoles := map[string]map[string]string{}
	recordPlate := func(pid string, groups map[string][]string, roles map[string]string) {
		if pid == "" {
			return
		}
		if plateWellRoles[pid] == nil {
			plateWellRoles[pid] = map[string]string{}
		}
		for w, r := range roles {
			uw := strings.ToUpper(strings.TrimSpace(w))
			if uw != "" {
				plateWellRoles[pid][uw] = strings.ToLower(strings.TrimSpace(r))
			}
		}
		for gk, ws := range groups {
			key := strings.TrimSpace(gk)
			if key == "" {
				continue
			}
			for _, w := range ws {
				uw := strings.ToUpper(strings.TrimSpace(w))
				if uw != "" {
					groupMappedWells[key] = append(groupMappedWells[key], plateWellRef{plateID: pid, well: uw})
				}
			}
		}
	}
	for _, m := range doc.Modules {
		switch m.Kind {
		case "plate":
			if m.Plate != nil {
				recordPlate(m.ID, m.Plate.Groups, m.Plate.Roles)
			} else {
				grps := map[string][]string{}
				if rawG, ok := m.Data["groups"].(map[string]any); ok {
					for gk, gv := range rawG {
						if arr, ok := gv.([]any); ok {
							for _, item := range arr {
								if ws, ok := item.(string); ok {
									grps[gk] = append(grps[gk], ws)
								}
							}
						}
					}
				}
				roles := map[string]string{}
				if rawR, ok := m.Data["roles"].(map[string]any); ok {
					for w, rv := range rawR {
						if rs, ok := rv.(string); ok {
							roles[w] = rs
						}
					}
				}
				recordPlate(m.ID, grps, roles)
			}
		case "step":
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					bm, _ := raw.(map[string]any)
					if bm == nil {
						continue
					}
					if bk, _ := bm["kind"].(string); bk == "plate" {
						bid, _ := bm["id"].(string)
						grps := map[string][]string{}
						if rawG, ok := bm["groups"].(map[string]any); ok {
							for gk, gv := range rawG {
								if arr, ok := gv.([]any); ok {
									for _, item := range arr {
										if ws, ok := item.(string); ok {
											grps[gk] = append(grps[gk], ws)
										}
									}
								}
							}
						}
						roles := map[string]string{}
						if rawR, ok := bm["roles"].(map[string]any); ok {
							for w, rv := range rawR {
								if rs, ok := rv.(string); ok {
									roles[w] = rs
								}
							}
						}
						recordPlate(bid, grps, roles)
					}
				}
			}
		}
	}
	isNonSampleRole := func(r string) bool {
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "blank", "edge_pbs", "other":
			return true
		default:
			return false
		}
	}
	groupAllMappedWellsBlank := func(gid, gname string) bool {
		var refs []plateWellRef
		if k := strings.TrimSpace(gid); k != "" {
			refs = append(refs, groupMappedWells[k]...)
		}
		if k := strings.TrimSpace(gname); k != "" && k != strings.TrimSpace(gid) {
			refs = append(refs, groupMappedWells[k]...)
		}
		if len(refs) == 0 {
			return false
		}
		for _, r := range refs {
			if !isNonSampleRole(plateWellRoles[r.plateID][r.well]) {
				return false
			}
		}
		return true
	}

	checkGroupTable := func(bid string, bm map[string]any) {
		hasAnyGroup = true
		rows, _ := bm["rows"].([]any)
		missingCount := 0
		treatmentCount := 0
		tableHasControl := false
		for _, rRaw := range rows {
			rm, _ := rRaw.(map[string]any)
			if rm == nil {
				continue
			}
			gid, _ := rm["id"].(string)
			name, _ := rm["name"].(string)
			role := strings.ToLower(strings.TrimSpace(stringVal(rm["role"])))
			allBlankWells := groupAllMappedWellsBlank(gid, name)
			isControlOrBlank := role == "control" || role == "reference" || role == "blank" || role == "negative_control" || role == "vehicle"
			if isControlOrBlank {
				hasControlGroup = true
				tableHasControl = true
			}
			// Blank / edge_pbs / other moat rows (or groups whose mapped plate wells are all blank/edge_pbs/other) do not represent biological experimental units.
			if isNonSampleRole(role) || allBlankWells {
				continue
			}
			if !isControlOrBlank {
				treatmentCount++
			}
			indN := numericFromAny(rm["independent_n"])
			if indN <= 0 {
				missingCount++
			}
		}
		if missingCount > 0 {
			tableTitle := firstNonEmpty(stringVal(bm["title"]), bid)
			add("ARRIVE_MISSING_N", SeverityNeedsConfirmation,
				bid,
				fmt.Sprintf("实验分组表「%s」有 %d 个实验组未声明独立样本数 n。", tableTitle, missingCount),
				"在分组表 n 列补充独立样本数，或为空白孔设置 blank 角色")
		}
		if treatmentCount >= 2 && !tableHasControl {
			multiTreatmentGroupTable = true
		}
	}
	checkCalcStock := func(bid string, bm map[string]any) {
		var c1, c2 float64
		hasC1, hasC2 := false, false
		if stockMap, ok := bm["stock"].(map[string]any); ok {
			c1 = numericFromAny(stockMap["value"])
			hasC1 = c1 > 0
		}
		if targetMap, ok := bm["target"].(map[string]any); ok {
			c2 = numericFromAny(targetMap["value"])
			hasC2 = c2 > 0
		}
		if rows, ok := bm["rows"].([]any); ok {
			for _, rr := range rows {
				rm, _ := rr.(map[string]any)
				if rm == nil {
					continue
				}
				k, _ := rm["key"].(string)
				if k == "c1" || k == "C_1" || k == "stock_concentration" {
					c1 = numericFromAny(rm["value"])
					hasC1 = c1 > 0
				}
				if k == "c2" || k == "C_2" || k == "target_concentration" {
					c2 = numericFromAny(rm["value"])
					hasC2 = c2 > 0
				}
			}
		}
		if hasC1 && hasC2 && c2 > c1 {
			add("TARGET_EXCEEDS_STOCK", SeverityBlocking, bid,
				fmt.Sprintf("计算表目标浓度 (%g) 高于母液浓度 (%g)，物理上无法稀释配制。", c2, c1),
				"降低目标浓度或更换更高浓度母液。")
		}
	}

	for _, m := range doc.Modules {
		switch m.Kind {
		case "step":
			hasStep = true
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					bm, _ := raw.(map[string]any)
					if bm == nil {
						continue
					}
					bk, _ := bm["kind"].(string)
					bid, _ := bm["id"].(string)
					switch bk {
					case "group_table":
						checkGroupTable(bid, bm)
					case "plate":
						hasPlate = true
						if grps, ok := bm["groups"].(map[string]any); ok {
							for _, v := range grps {
								if arr, ok := v.([]any); ok {
									plateTotalAssigned += len(arr)
								}
							}
						}
					case "calculator":
						checkCalcStock(bid, bm)
					}
				}
			}
		case "group_table":
			checkGroupTable(m.ID, m.Data)
		case "calculator":
			checkCalcStock(m.ID, m.Data)
		case "group":
			hasAnyGroup = true
			gname, _ := m.Data["name"].(string)
			role := strings.ToLower(strings.TrimSpace(stringVal(m.Data["role"])))
			if role == "control" || role == "reference" || role == "blank" || role == "negative_control" || role == "vehicle" {
				hasControlGroup = true
			}
			if isNonSampleRole(role) || groupAllMappedWellsBlank(m.ID, gname) {
				continue
			}
			if numericFromAny(m.Data["independent_n"]) <= 0 {
				add("ARRIVE_MISSING_N", SeverityNeedsConfirmation, m.ID, "该实验分组尚未填写独立样本数 n。", "在分组中补充独立样本数 n。")
			}
		case "plate":
			hasPlate = true
			if m.Plate != nil {
				plateTotalAssigned += len(m.Plate.WellGroups())
			}
		case "material":
			if pc, _ := m.Data["pantry_code"].(string); strings.TrimSpace(pc) != "" && len(knownPantryCodes) > 0 {
				if !knownPantryCodes[strings.TrimSpace(pc)] {
					add("PANTRY_CODE_UNRESOLVED", SeverityNeedsConfirmation, m.ID,
						fmt.Sprintf("试剂编号 %q 在当前储藏室台账中未找到。", pc),
						"核对储藏室货架编号或补充入库。")
				}
			}
		}
	}

	// Freeform Markdown documents without any structured module are valid and ready by default;
	// only assess structural completeness once the author opts into structured scientific modules.
	hasStructuredModules := hasStep || hasAnyGroup || hasPlate
	if !hasStructuredModules {
		if asterdoc.NormalizeDateYMD(fm.ScheduledDate) == "" {
			add("UNSCHEDULED_DATE", SeverityAdvisory, "frontmatter.date", "实验尚未排期（未填写日期）。", "可在需要排期时填写实验日期。")
		}
		rep.Ready = rep.Blocking == 0 && rep.Confirm == 0
		return rep
	}

	if multiTreatmentGroupTable && !hasControlGroup {
		add("NO_CONTROL_GROUP", SeverityNeedsConfirmation, "groups", "当前分组中缺少对照组。", "将空白或溶剂组角色设为「对照组」。")
	}
	if hasPlate && plateTotalAssigned == 0 {
		add("EMPTY_PLATE", SeverityAdvisory, "plate", "已插入孔板但尚未分配任何孔位。", "框选孔位并点选分组即可分配。")
	}
	if asterdoc.NormalizeDateYMD(fm.ScheduledDate) == "" {
		add("UNSCHEDULED_DATE", SeverityAdvisory, "frontmatter.date", "实验尚未排期（未填写日期）。", "在顶部属性栏填写实验日期。")
	}

	rep.Ready = rep.Blocking == 0 && rep.Confirm == 0
	return rep
}

func numericFromAny(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case float64:
		return n
	case float32:
		return float64(n)
	default:
		return 0
	}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}
