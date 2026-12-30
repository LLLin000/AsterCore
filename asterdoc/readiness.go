package asterdoc

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ExperimentMeta summarizes an AsterML document's scheduling metadata,
// objective completeness status, and scientific budget without inventing defaults.
type ExperimentMeta struct {
	Title            string
	ScheduledDate    string // YYYY-MM-DD when declared in experiment@1.scheduled_date
	Objective        string
	PrimaryEndpoint  string
	FirstGapStepID   string
	Complete         bool
	IncompleteReason string
	Summary          string
	Budget           BudgetSummary
}

var placeholderTitles = map[string]bool{
	"":        true,
	"新实验":     true,
	"新建实验设计":  true,
	"未命名实验":   true,
	"未命名实验方案": true,
	"未命名设计":   true,
}

// InspectExperiment inspects an AsterML v2 document and returns objective
// completeness criteria plus scheduling metadata.
func InspectExperiment(source string, coreErrors []string) ExperimentMeta {
	var meta ExperimentMeta
	doc, err := Parse(source)
	if err != nil {
		meta.Complete = false
		meta.IncompleteReason = "方案语法待修复"
		meta.Summary = "存在语法问题，需在源码中修正"
		return meta
	}
	meta.Budget = ComputeBudgetSummary(doc)

	for _, m := range doc.Modules {
		if m.Kind == "experiment" {
			meta.Title = strings.TrimSpace(textValue(m.Data, "title"))
			meta.ScheduledDate = NormalizeDateYMD(textValue(m.Data, "scheduled_date"))
			meta.Objective = strings.TrimSpace(textValue(m.Data, "objective"))
			meta.PrimaryEndpoint = strings.TrimSpace(textValue(m.Data, "primary_endpoint"))
			break
		}
	}
	if meta.Title == "" {
		meta.Title = strings.TrimSpace(doc.Title)
	}
	if meta.ScheduledDate == "" && doc.HasFrontmatter {
		meta.ScheduledDate = NormalizeDateYMD(doc.Frontmatter.ScheduledDate)
	}

	if len(coreErrors) > 0 && strings.TrimSpace(coreErrors[0]) != "" {
		meta.Complete = false
		meta.IncompleteReason = strings.TrimSpace(coreErrors[0])
		meta.Summary = formatBudgetSummaryLine(meta.Budget, meta.IncompleteReason)
		return meta
	}

	if placeholderTitles[meta.Title] {
		meta.Complete = false
		meta.IncompleteReason = "待填写实验标题"
		meta.Summary = formatBudgetSummaryLine(meta.Budget, meta.IncompleteReason)
		return meta
	}

	var execSteps []*Module
	var allPlates []*Module
	var allDataTables []map[string]any
	var allParamTables []map[string]any

	for i := range doc.Modules {
		m := &doc.Modules[i]
		if m.CardPreview {
			continue
		}
		switch m.Kind {
		case "step":
			execMode := firstNonEmpty(textValue(m.Data, "execution"), "executable")
			if execMode != "organizational" {
				execSteps = append(execSteps, m)
			}
			for _, bm := range mapSlice(m.Data["blocks"]) {
				k := textValue(bm, "kind")
				switch k {
				case "plate":
					cp := Module{Kind: "plate", ID: textValue(bm, "id"), Data: bm}
					allPlates = append(allPlates, &cp)
				case "data_table":
					allDataTables = append(allDataTables, bm)
				case "param_table":
					allParamTables = append(allParamTables, bm)
				}
			}
		case "plate":
			allPlates = append(allPlates, m)
		case "data_table":
			allDataTables = append(allDataTables, m.Data)
		case "param_table":
			allParamTables = append(allParamTables, m.Data)
		}
	}

	if len(execSteps) == 0 {
		meta.Complete = false
		meta.IncompleteReason = "待添加实验步骤"
		meta.Summary = formatBudgetSummaryLine(meta.Budget, meta.IncompleteReason)
		return meta
	}

	for _, step := range execSteps {
		sTitle := strings.TrimSpace(textValue(step.Data, "title"))
		if sTitle == "" {
			meta.Complete = false
			meta.FirstGapStepID = step.ID
			meta.IncompleteReason = "存在未命名步骤"
			meta.Summary = formatBudgetSummaryLine(meta.Budget, meta.IncompleteReason)
			return meta
		}
		blocks := mapSlice(step.Data["blocks"])
		refs := stringList(step.Data, "block_refs")
		if len(blocks) == 0 && len(refs) == 0 {
			meta.Complete = false
			meta.FirstGapStepID = step.ID
			meta.IncompleteReason = fmt.Sprintf("步骤「%s」待补充实验模块", stripLeadingStepNumber(sTitle))
			meta.Summary = formatBudgetSummaryLine(meta.Budget, meta.IncompleteReason)
			return meta
		}
	}

	for _, pm := range allPlates {
		assigned := 0
		if pm.Plate != nil {
			for _, wells := range pm.Plate.Groups {
				assigned += len(wells)
			}
		} else if rawGroups, ok := pm.Data["groups"].(map[string]any); ok {
			for _, rawList := range rawGroups {
				if arr, ok := rawList.([]any); ok {
					assigned += len(arr)
				}
			}
		}
		if assigned == 0 {
			meta.Complete = false
			meta.IncompleteReason = "孔板尚未分配样本孔位"
			meta.Summary = formatBudgetSummaryLine(meta.Budget, meta.IncompleteReason)
			return meta
		}
	}

	for _, dt := range allDataTables {
		if len(mapSlice(dt["columns"])) == 0 && len(DefaultColumnsForSchemaID(textValue(dt, "schema_id"))) == 0 {
			meta.Complete = false
			meta.IncompleteReason = "表格模块字段待完善"
			meta.Summary = formatBudgetSummaryLine(meta.Budget, meta.IncompleteReason)
			return meta
		}
	}

	for _, pt := range allParamTables {
		if len(mapSlice(pt["rows"])) == 0 {
			meta.Complete = false
			meta.IncompleteReason = "表格模块字段待完善"
			meta.Summary = formatBudgetSummaryLine(meta.Budget, meta.IncompleteReason)
			return meta
		}
	}

	if crossWarns := CrossModuleWarnings(doc); len(crossWarns) > 0 {
		meta.Complete = false
		meta.IncompleteReason = crossWarns[0]
		meta.Summary = formatBudgetSummaryLine(meta.Budget, meta.IncompleteReason)
		return meta
	}

	meta.Complete = true
	meta.Summary = formatBudgetSummaryLine(meta.Budget, "")
	return meta
}

// DiagnosticSeverity represents the three-level scientific diagnostic grading.
type DiagnosticSeverity string

const (
	SeverityBlocking          DiagnosticSeverity = "blocking"
	SeverityNeedsConfirmation DiagnosticSeverity = "needs_confirmation"
	SeverityAdvisory          DiagnosticSeverity = "advisory"
)

// ScientificDiagnostic is a structured cross-module scientific finding (SCI-01 ~ SCI-07).
type ScientificDiagnostic struct {
	Code        string             `json:"code"`
	TargetID    string             `json:"target_id"`
	FieldPath   string             `json:"field_path"`
	Severity    DiagnosticSeverity `json:"severity"`
	Summary     string             `json:"summary"`
	Evidence    string             `json:"evidence"`
	AffectedIDs []string           `json:"affected_ids,omitempty"`
	NextAction  string             `json:"next_action"`
}

var (
	reAllowedGroupRole = map[string]bool{
		"":                 true,
		"control":          true,
		"treatment":        true,
		"comparator":       true,
		"reference":        true,
		"blank":            true,
		"edge_pbs":         true,
		"vehicle":          true,
		"positive_control": true,
		"negative_control": true,
		"standard":         true,
		"ntc":              true,
		"other":            true,
	}
	reProseWellCount = regexp.MustCompile(`(?i)(?:每组|单组)\s*(\d+)\s*孔`)
	reProseStatClaim = regexp.MustCompile(`(?i)(显著上调|显著下降|显著降低|显著升高|显著差异|显著|协同作用|协同效应|协同清除|协同|p\s*<\s*0\.\d+|statistically\s+significant|synerg)`)
)

func isMoatRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "edge_pbs", "other":
		return true
	default:
		return false
	}
}

func isNonSampleRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "blank", "edge_pbs", "other":
		return true
	default:
		return false
	}
}

// DiagnoseDocument evaluates structured cross-module scientific consistency checks (SCI-01 ~ SCI-07)
// without mutating the source document.
func DiagnoseDocument(doc *Document, graph *SciGraph) []ScientificDiagnostic {
	if doc == nil {
		return nil
	}
	if graph == nil {
		graph = BuildSciGraph(doc)
	}
	var out []ScientificDiagnostic
	add := func(d ScientificDiagnostic) {
		out = append(out, d)
	}

	flat, _ := flattenModules(doc.Modules)
	fm, bodyStart, _ := ScanFrontmatter(doc.Source)
	proseOnly := stripMarkdownCodeFences(doc.Source[bodyStart:])

	type groupRecord struct {
		id         string
		name       string
		role       string
		indN       int
		techRep    int
		hasTechRep bool
		rowIndex   int
		moduleID   string
	}
	declaredGroups := map[string]groupRecord{}
	maxIndN := 0
	for _, m := range flat {
		switch m.Kind {
		case "group":
			role := strings.TrimSpace(textValue(m.Data, "role"))
			if !reAllowedGroupRole[role] {
				add(ScientificDiagnostic{
					Code:       "SCI-01",
					TargetID:   m.ID,
					FieldPath:  fmt.Sprintf("group.%s.role", m.ID),
					Severity:   SeverityAdvisory,
					Summary:    fmt.Sprintf("分组「%s」使用了非规范角色 %q", firstNonEmpty(textValue(m.Data, "name"), m.ID), role),
					Evidence:   fmt.Sprintf("role=%q 不在 AsterML v2 分组角色枚举中", role),
					NextAction: "改为 role: treatment 并在 condition 或 factors 中中性标注「联合处理组」",
				})
			}
			indN := int(numOrZero(m.Data["independent_n"]))
			techF, hasTech := numericValue(m.Data["technical_repeats"])
			if indN > maxIndN {
				maxIndN = indN
			}
			rec := groupRecord{id: m.ID, name: textValue(m.Data, "name"), role: role, indN: indN, techRep: int(techF), hasTechRep: hasTech, moduleID: m.ID}
			if m.ID != "" {
				declaredGroups[m.ID] = rec
			}
			if rec.name != "" {
				declaredGroups[rec.name] = rec
			}
		case "group_table":
			for rIdx, row := range mapSlice(m.Data["rows"]) {
				gid := textValue(row, "id")
				gname := textValue(row, "name")
				role := strings.TrimSpace(textValue(row, "role"))
				if !reAllowedGroupRole[role] {
					add(ScientificDiagnostic{
						Code:        "SCI-01",
						TargetID:    firstNonEmpty(gid, m.ID),
						FieldPath:   fmt.Sprintf("group_table.%s.rows[%d].role", m.ID, rIdx),
						Severity:    SeverityAdvisory,
						Summary:     fmt.Sprintf("分组「%s」存在非规范角色定义 %q（建议保持统计学中性表述）", firstNonEmpty(gname, gid), role),
						Evidence:    fmt.Sprintf("group_table.%s.rows[%d].role = %q", m.ID, rIdx, role),
						AffectedIDs: []string{m.ID, gid},
						NextAction:  "将 role 改为 treatment，并在 condition/factors 中中性标为「联合处理组」",
					})
				}
				indN := int(numOrZero(row["independent_n"]))
				techF, hasTech := numericValue(row["technical_repeats"])
				if indN > maxIndN {
					maxIndN = indN
				}
				rec := groupRecord{id: gid, name: gname, role: role, indN: indN, techRep: int(techF), hasTechRep: hasTech, rowIndex: rIdx, moduleID: m.ID}
				if gid != "" {
					declaredGroups[gid] = rec
				}
				if gname != "" {
					declaredGroups[gname] = rec
				}
			}
		}
	}

	// Collect containers and well assignments.
	type containerStat struct {
		id          string
		title       string
		topology    string
		total       int
		sampleTotal int
		hasSamples  bool
		hasFactors  bool
		byGroup     map[string]int
		roles       map[string]string
		groupWells  map[string][]string
	}
	containers := make([]containerStat, 0)
	hasRack1D := false
	for _, m := range flat {
		if m.Kind != "plate" {
			continue
		}
		topo := firstNonEmpty(textValue(m.Data, "topology"), "plate")
		if m.Plate != nil && strings.TrimSpace(m.Plate.Topology) != "" {
			topo = strings.TrimSpace(m.Plate.Topology)
		}
		if topo == "rack_1d" {
			hasRack1D = true
		}
		hasFactors := false
		if fmMap, ok := m.Data["factors"].(map[string]any); ok && len(fmMap) > 0 {
			hasFactors = true
		}
		hasSamples := false
		if sm, ok := m.Data["samples"].(map[string]any); ok && len(sm) > 0 {
			hasSamples = true
		}
		if m.Plate != nil && len(m.Plate.Samples) > 0 {
			hasSamples = true
		}
		roles := map[string]string{}
		if rawR, ok := m.Data["roles"].(map[string]any); ok {
			for w, rv := range rawR {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
					if rs, ok := rv.(string); ok {
						roles[uw] = strings.ToLower(strings.TrimSpace(rs))
					}
				}
			}
		}
		if m.Plate != nil {
			for w, rv := range m.Plate.Roles {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
					roles[uw] = strings.ToLower(strings.TrimSpace(rv))
				}
			}
		}
		byG := map[string]int{}
		gWells := map[string][]string{}
		allW := map[string]bool{}
		if rawG, ok := m.Data["groups"].(map[string]any); ok {
			for gk, gv := range rawG {
				gkey := strings.TrimSpace(gk)
				if arr, ok := gv.([]any); ok {
					for _, rawW := range arr {
						if ws, ok := rawW.(string); ok && strings.TrimSpace(ws) != "" {
							uw := strings.ToUpper(strings.TrimSpace(ws))
							byG[gkey]++
							gWells[gkey] = append(gWells[gkey], uw)
							allW[uw] = true
						}
					}
				}
			}
		}
		sampleTotal := 0
		for uw := range allW {
			if !isNonSampleRole(roles[uw]) {
				sampleTotal++
			}
		}
		cs := containerStat{
			id:          m.ID,
			title:       firstNonEmpty(textValue(m.Data, "title"), m.ID),
			topology:    topo,
			total:       len(allW),
			sampleTotal: sampleTotal,
			hasSamples:  hasSamples,
			hasFactors:  hasFactors,
			byGroup:     byG,
			roles:       roles,
			groupWells:  gWells,
		}
		containers = append(containers, cs)
		if cs.sampleTotal > 0 && !cs.hasSamples && (maxIndN > 1 || topo != "rack_1d") {
			add(ScientificDiagnostic{
				Code:        "SCI-01",
				TargetID:    cs.id,
				FieldPath:   fmt.Sprintf("plate.%s.samples", cs.id),
				Severity:    SeverityAdvisory,
				Summary:     fmt.Sprintf("容器「%s」已分配 %d 个槽位，尚未声明显式 samples/replicates 映射", cs.title, cs.total),
				Evidence:    fmt.Sprintf("plate.%s.samples 为空，无法区分物理槽位分别属于哪一个独立实验单位", cs.id),
				AffectedIDs: []string{cs.id},
				NextAction:  "确认每个物理孔位/玻底皿对应的独立生物重复 sample_id 与 replicates 编号",
			})
		}
	}

	// Check mentioned well counts inside calculators & prose (e.g., Biofilm 6孔 vs plate 4孔 vs n=3/tech=3).
	mentionedPerGroupWells := 0
	for _, m := range flat {
		if m.Kind == "calculator" {
			sc := int(numOrZero(m.Data["sample_count"]))
			if sc > 0 && len(containers) > 0 && len(declaredGroups) > 0 {
				// If sample_count exceeds plate wells when single container
				pref := firstNonEmpty(textValue(m.Data, "plate_ref"), textValue(m.Data, "container_ref"))
				for _, cs := range containers {
					if cs.id == pref && cs.total > 0 && sc != cs.total {
						add(ScientificDiagnostic{
							Code:        "SCI-02",
							TargetID:    m.ID,
							FieldPath:   fmt.Sprintf("calculator.%s.sample_count", m.ID),
							Severity:    SeverityNeedsConfirmation,
							Summary:     fmt.Sprintf("计算器 %s 的样本数 (%d) 与关联容器 %s 已分配孔数 (%d) 不一致", m.ID, sc, cs.id, cs.total),
							Evidence:    fmt.Sprintf("sample_count=%d vs %s=%d 槽位", sc, cs.id, cs.total),
							AffectedIDs: []string{m.ID, cs.id},
							NextAction:  "确认配液按实际孔数还是含冗余备孔配制",
						})
					}
				}
			}
			for _, r := range mapSlice(m.Data["rows"]) {
				lbl := textValue(r, "label") + " " + textValue(r, "note")
				if matches := reProseWellCount.FindStringSubmatch(lbl); len(matches) == 2 {
					if v, err := strconv.Atoi(matches[1]); err == nil && v > 0 {
						mentionedPerGroupWells = v
					}
				}
			}
		}
	}
	if mentionedPerGroupWells == 0 {
		for _, match := range reProseWellCount.FindAllStringSubmatch(proseOnly, -1) {
			if len(match) == 2 {
				if v, err := strconv.Atoi(match[1]); err == nil && v > 0 && v != 96 && v != 24 && v != 12 && v != 6*16 {
					// Look for per-group well counts like "每组 6 孔" or "按 6 孔"
					mentionedPerGroupWells = v
				}
			}
		}
	}

	// Reconcile group independent_n / technical_repeats vs container well counts.
	seenGroupChecks := map[string]bool{}
	for _, m := range flat {
		checkRow := func(rec groupRecord) {
			if rec.id == "" || seenGroupChecks[rec.id] {
				return
			}
			seenGroupChecks[rec.id] = true
			if isNonSampleRole(rec.role) {
				return
			}
			for _, cs := range containers {
				gKey := rec.id
				perGroup := cs.byGroup[gKey]
				if perGroup == 0 && rec.name != "" {
					gKey = rec.name
					perGroup = cs.byGroup[gKey]
				}
				if perGroup == 0 {
					continue
				}
				ws := cs.groupWells[gKey]
				if len(ws) > 0 {
					sampleWells := 0
					for _, uw := range ws {
						if !isNonSampleRole(cs.roles[uw]) {
							sampleWells++
						}
					}
					if sampleWells == 0 {
						continue
					}
					perGroup = sampleWells
				}
				var evParts []string
				conflict := false
				if rec.indN > 0 {
					evParts = append(evParts, fmt.Sprintf("independent_n=%d", rec.indN))
				}
				if rec.hasTechRep {
					evParts = append(evParts, fmt.Sprintf("technical_repeats=%d", rec.techRep))
				}
				evParts = append(evParts, fmt.Sprintf("容器(%s)每组=%d槽位", cs.id, perGroup))
				switch cs.topology {
				case "dish":
					if rec.indN > 0 {
						expected := rec.indN
						if rec.hasTechRep && rec.techRep >= 1 {
							expectedTech := rec.indN * rec.techRep
							if perGroup != expected && perGroup != expectedTech && !(cs.hasFactors && perGroup > expected && perGroup%expected == 0) {
								conflict = true
							}
						} else if perGroup != expected && !(cs.hasFactors && perGroup > expected && perGroup%expected == 0) {
							conflict = true
						}
					}
				case "rack_1d":
					if rec.indN > 1 && perGroup != rec.indN {
						conflict = true
					}
				default:
					if len(containers) == 1 && mentionedPerGroupWells > 0 && mentionedPerGroupWells != perGroup {
						evParts = append(evParts, fmt.Sprintf("配液/描述=%d孔", mentionedPerGroupWells))
						conflict = true
					}
					if rec.indN > 0 && rec.hasTechRep && rec.techRep >= 1 {
						expected := rec.indN * rec.techRep
						if !(perGroup == expected || (cs.hasFactors && perGroup > expected && perGroup%expected == 0)) {
							conflict = true
						}
					} else if rec.indN == 0 && rec.hasTechRep && rec.techRep != perGroup {
						conflict = true
					}
				}
				if conflict {
					add(ScientificDiagnostic{
						Code:        "SCI-01",
						TargetID:    rec.id,
						FieldPath:   fmt.Sprintf("group_table.%s.rows[%d]", rec.moduleID, rec.rowIndex),
						Severity:    SeverityNeedsConfirmation,
						Summary:     fmt.Sprintf("分组「%s」在容器「%s」的样本数、技术复孔或配液孔数存在张力，需研究者确认", firstNonEmpty(rec.name, rec.id), cs.title),
						Evidence:    strings.Join(evParts, " · "),
						AffectedIDs: []string{rec.moduleID, rec.id, cs.id},
						NextAction:  "请确认：(1) 每组独立生物重复对应哪几个物理容器；(2) 单孔板实际每组孔数与技术复孔归属",
					})
				}
			}
		}
		switch m.Kind {
		case "group":
			if rec, ok := declaredGroups[m.ID]; ok {
				checkRow(rec)
			}
		case "group_table":
			for _, row := range mapSlice(m.Data["rows"]) {
				if rec, ok := declaredGroups[textValue(row, "id")]; ok {
					checkRow(rec)
				}
			}
		}
	}

	// Unresolved or collapsed sample -> group_ref check (e.g. WB g-wb).
	sampleCount := 0
	samplesByGroup := map[string][]string{}
	knownSampleKeys := map[string]bool{}
	for _, m := range flat {
		if m.Kind == "sample" {
			sampleCount++
			if m.ID != "" {
				knownSampleKeys[m.ID] = true
			}
			if sid := strings.TrimSpace(textValue(m.Data, "sample_id")); sid != "" {
				knownSampleKeys[sid] = true
			}
			gref := strings.TrimSpace(textValue(m.Data, "group_ref"))
			if gref != "" {
				samplesByGroup[gref] = append(samplesByGroup[gref], firstNonEmpty(textValue(m.Data, "sample_id"), m.ID))
				if _, ok := declaredGroups[gref]; !ok {
					add(ScientificDiagnostic{
						Code:        "SCI-01",
						TargetID:    m.ID,
						FieldPath:   fmt.Sprintf("sample.%s.group_ref", m.ID),
						Severity:    SeverityNeedsConfirmation,
						Summary:     fmt.Sprintf("样本「%s」引用的分组 %q 未在实验分组表中独立声明", firstNonEmpty(textValue(m.Data, "sample_id"), m.ID), gref),
						Evidence:    fmt.Sprintf("sample.%s.group_ref=%q 无对应 group/group_table 记录", m.ID, gref),
						AffectedIDs: []string{m.ID, gref},
						NextAction:  "补充 group_table 分组行或将处理条件结构化映射至各样本",
					})
				}
			}
		}
	}
	for gref, sids := range samplesByGroup {
		// If 2+ distinct samples share a single group while no group_table separates their conditions,
		// surface the collapsed treatment structure as an Advisory hint (e.g. WB g-wb catch-all group).
		if len(sids) >= 2 && len(declaredGroups) <= 2 && declaredGroups[gref].moduleID == gref {
			add(ScientificDiagnostic{
				Code:        "SCI-01",
				TargetID:    gref,
				FieldPath:   fmt.Sprintf("group.%s", gref),
				Severity:    SeverityAdvisory,
				Summary:     fmt.Sprintf("分组「%s」下聚合了 %d 个不同处理样本，建议拆分为独立处理条件分组", firstNonEmpty(declaredGroups[gref].name, gref), len(sids)),
				Evidence:    strings.Join(sids, "、"),
				AffectedIDs: append([]string{gref}, sids...),
				NextAction:  "如需要分条件统计，可改用 group_table 或为 rack_1d 补充条件映射",
			})
		}
	}

	// SCI-UNIT-01..04: Scientific experimental unit & technical replicate identity checks across plates.
	diagnosePlateSampleUnits := func() {
		uniqueGroups := map[string]groupRecord{}
		var groupOrder []string
		for _, rec := range declaredGroups {
			if rec.id == "" {
				continue
			}
			if _, ok := uniqueGroups[rec.id]; !ok {
				uniqueGroups[rec.id] = rec
				groupOrder = append(groupOrder, rec.id)
			}
		}
		sort.Strings(groupOrder)
		if len(groupOrder) == 0 {
			return
		}

		type plateUnitParsed struct {
			id            string
			title         string
			topology      string
			sampleLinkage string
			hasSamples    bool
			wellsByGroup  map[string][]string
			samples       map[string]string
			replicates    map[string]int
			roles         map[string]string
			factorSig     map[string]string
		}
		var plates []plateUnitParsed
		for _, m := range flat {
			if m.Kind != "plate" {
				continue
			}
			topo := firstNonEmpty(textValue(m.Data, "topology"), "plate")
			linkage := strings.TrimSpace(textValue(m.Data, "sample_linkage"))
			samplesMap := map[string]string{}
			repsMap := map[string]int{}
			rolesMap := map[string]string{}
			wellsByG := map[string][]string{}
			factorDims := map[string]map[string]string{}

			if m.Plate != nil {
				if strings.TrimSpace(m.Plate.Topology) != "" {
					topo = strings.TrimSpace(m.Plate.Topology)
				}
				if strings.TrimSpace(m.Plate.SampleLinkage) != "" {
					linkage = strings.TrimSpace(m.Plate.SampleLinkage)
				}
				for w, s := range m.Plate.Samples {
					samplesMap[strings.ToUpper(strings.TrimSpace(w))] = strings.TrimSpace(s)
				}
				for w, r := range m.Plate.Replicates {
					repsMap[strings.ToUpper(strings.TrimSpace(w))] = r
				}
				for w, rv := range m.Plate.Roles {
					rolesMap[strings.ToUpper(strings.TrimSpace(w))] = strings.ToLower(strings.TrimSpace(rv))
				}
				for gid, ws := range m.Plate.Groups {
					for _, w := range ws {
						if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
							wellsByG[gid] = append(wellsByG[gid], uw)
						}
					}
					sort.Strings(wellsByG[gid])
				}
				for dim, wm := range m.Plate.Factors {
					factorDims[dim] = wm
				}
			}
			if rawS, ok := m.Data["samples"].(map[string]any); ok {
				for w, sv := range rawS {
					if ss, ok := sv.(string); ok && strings.TrimSpace(ss) != "" {
						samplesMap[strings.ToUpper(strings.TrimSpace(w))] = strings.TrimSpace(ss)
					}
				}
			}
			if rawR, ok := m.Data["replicates"].(map[string]any); ok {
				for w, rv := range rawR {
					if rn, ok := numericValue(rv); ok && int(rn) > 0 {
						repsMap[strings.ToUpper(strings.TrimSpace(w))] = int(rn)
					}
				}
			}
			if rawRoles, ok := m.Data["roles"].(map[string]any); ok {
				for w, rv := range rawRoles {
					if rs, ok := rv.(string); ok && strings.TrimSpace(rs) != "" {
						rolesMap[strings.ToUpper(strings.TrimSpace(w))] = strings.ToLower(strings.TrimSpace(rs))
					}
				}
			}
			if len(wellsByG) == 0 {
				if rawG, ok := m.Data["groups"].(map[string]any); ok {
					for gid, gv := range rawG {
						if arr, ok := gv.([]any); ok {
							for _, rawW := range arr {
								if ws, ok := rawW.(string); ok && strings.TrimSpace(ws) != "" {
									wellsByG[gid] = append(wellsByG[gid], strings.ToUpper(strings.TrimSpace(ws)))
								}
							}
							sort.Strings(wellsByG[gid])
						}
					}
				}
			}
			if len(factorDims) == 0 {
				if rawF, ok := m.Data["factors"].(map[string]any); ok {
					for dim, dv := range rawF {
						if wm, ok := dv.(map[string]any); ok {
							factorDims[dim] = map[string]string{}
							for w, val := range wm {
								factorDims[dim][strings.ToUpper(strings.TrimSpace(w))] = strings.TrimSpace(fmt.Sprint(val))
							}
						}
					}
				}
			}

			var dimNames []string
			for d := range factorDims {
				dimNames = append(dimNames, d)
			}
			sort.Strings(dimNames)
			fSig := map[string]string{}
			for _, ws := range wellsByG {
				for _, w := range ws {
					if len(dimNames) == 0 {
						continue
					}
					var parts []string
					for _, d := range dimNames {
						if v := strings.TrimSpace(factorDims[d][w]); v != "" {
							parts = append(parts, d+"="+v)
						}
					}
					fSig[w] = strings.Join(parts, "|")
				}
			}

			plates = append(plates, plateUnitParsed{
				id:            m.ID,
				title:         firstNonEmpty(textValue(m.Data, "title"), m.ID),
				topology:      topo,
				sampleLinkage: linkage,
				hasSamples:    len(samplesMap) > 0,
				wellsByGroup:  wellsByG,
				samples:       samplesMap,
				replicates:    repsMap,
				roles:         rolesMap,
				factorSig:     fSig,
			})
		}

		for _, gid := range groupOrder {
			rec := uniqueGroups[gid]
			type plateOccurrence struct {
				plateID string
				linkage string
				samples map[string]bool
			}
			var crossOccurrences []plateOccurrence

			for _, pl := range plates {
				ws := pl.wellsByGroup[gid]
				if len(ws) == 0 && rec.name != "" {
					ws = pl.wellsByGroup[rec.name]
				}
				if len(ws) == 0 || !pl.hasSamples {
					continue
				}

				unitWells := map[string][]string{}
				unitRepsSeen := map[string]map[string]int{}
				var unitOrder []string
				var groupIDFallbackWells []string
				var missingSampleWells []string

				for _, w := range ws {
					if isNonSampleRole(pl.roles[w]) {
						continue
					}
					sid := strings.TrimSpace(pl.samples[w])
					if sid == "" {
						missingSampleWells = append(missingSampleWells, w)
						continue
					}
					if (rec.indN > 1 || rec.techRep > 1) && (sid == gid || (rec.name != "" && strings.EqualFold(sid, rec.name))) {
						groupIDFallbackWells = append(groupIDFallbackWells, w)
					}
					if _, exists := unitWells[sid]; !exists {
						unitOrder = append(unitOrder, sid)
					}
					unitWells[sid] = append(unitWells[sid], w)
					repKey := pl.factorSig[w] + "\x00" + strconv.Itoa(pl.replicates[w])
					if pl.replicates[w] > 0 {
						if unitRepsSeen[sid] == nil {
							unitRepsSeen[sid] = map[string]int{}
						}
						unitRepsSeen[sid][repKey]++
					}
				}
				sort.Strings(unitOrder)

				if !isNonSampleRole(rec.role) && !isTechnicalControlRole(rec.role) && (len(groupIDFallbackWells) > 0 || len(missingSampleWells) > 0) {
					badWells := append(append([]string(nil), groupIDFallbackWells...), missingSampleWells...)
					add(ScientificDiagnostic{
						Code:        "SCI-UNIT-01",
						TargetID:    pl.id,
						FieldPath:   fmt.Sprintf("plate.%s.samples", pl.id),
						Severity:    SeverityNeedsConfirmation,
						Summary:     fmt.Sprintf("容器「%s」中分组「%s」存在以分组名冒充样本 ID 或缺少独立单位身份的孔位 (%s)", pl.title, firstNonEmpty(rec.name, gid), strings.Join(badWells, ",")),
						Evidence:    fmt.Sprintf("expected_units=%d×%d · ambiguous_wells=%v", rec.indN, rec.techRep, badWells),
						AffectedIDs: []string{pl.id, gid},
						NextAction:  "为每个物理孔位分配独立的生物重复 sample_id（如 " + gid + "-1, " + gid + "-2），勿直接将 Group ID 当作 Sample ID",
					})
				}

				if !isNonSampleRole(rec.role) && rec.indN > 0 && len(unitOrder) > 0 && len(unitOrder) != rec.indN {
					add(ScientificDiagnostic{
						Code:        "SCI-UNIT-02",
						TargetID:    pl.id,
						FieldPath:   fmt.Sprintf("plate.%s.samples", pl.id),
						Severity:    SeverityNeedsConfirmation,
						Summary:     fmt.Sprintf("容器「%s」中分组「%s」实际独立样本单位数 (%d: %s) 与分组声明 independent_n=%d 不一致", pl.title, firstNonEmpty(rec.name, gid), len(unitOrder), strings.Join(unitOrder, ","), rec.indN),
						Evidence:    fmt.Sprintf("declared independent_n=%d · observed_units=%v", rec.indN, unitOrder),
						AffectedIDs: []string{pl.id, gid},
						NextAction:  "核对样本身份分配或修正实验分组表中的独立实验单位数（避免统计误用伪重复）",
					})
				}

				if rec.techRep > 0 {
					for _, sid := range unitOrder {
						wsForUnit := unitWells[sid]
						dupRep := false
						for _, cnt := range unitRepsSeen[sid] {
							if cnt > 1 {
								dupRep = true
								break
							}
						}
						if len(wsForUnit) != rec.techRep || dupRep {
							add(ScientificDiagnostic{
								Code:        "SCI-UNIT-03",
								TargetID:    pl.id,
								FieldPath:   fmt.Sprintf("plate.%s.replicates", pl.id),
								Severity:    SeverityNeedsConfirmation,
								Summary:     fmt.Sprintf("容器「%s」中样本 %s（分组 %s）技术复孔结构异常：实有 %d 孔（预期 %d 个技术复孔）", pl.title, sid, firstNonEmpty(rec.name, gid), len(wsForUnit), rec.techRep),
								Evidence:    fmt.Sprintf("sample=%s wells=%v expected_tech=%d dup_rep=%v", sid, wsForUnit, rec.techRep, dupRep),
								AffectedIDs: []string{pl.id, gid, sid},
								NextAction:  "核对该样本的技术复孔归属或复孔编号，确保同一生物单位的复孔数一致",
							})
						}
					}
				}

				unitSet := map[string]bool{}
				for _, sid := range unitOrder {
					unitSet[sid] = true
				}
				crossOccurrences = append(crossOccurrences, plateOccurrence{
					plateID: pl.id,
					linkage: pl.sampleLinkage,
					samples: unitSet,
				})
			}

			if !isNonSampleRole(rec.role) && len(crossOccurrences) >= 2 && rec.indN > 0 {
				allExplicit := true
				combined := map[string]bool{}
				overlapCount := 0
				for i, occ := range crossOccurrences {
					if occ.linkage != "shared_units" && occ.linkage != "independent_units" {
						allExplicit = false
					}
					for sid := range occ.samples {
						if combined[sid] && i > 0 {
							overlapCount++
						}
						combined[sid] = true
					}
				}
				if !allExplicit {
					var pids []string
					for _, occ := range crossOccurrences {
						pids = append(pids, occ.plateID)
					}
					if overlapCount == 0 && len(combined) > rec.indN {
						add(ScientificDiagnostic{
							Code:        "SCI-UNIT-04",
							TargetID:    gid,
							FieldPath:   fmt.Sprintf("group_table.%s", gid),
							Severity:    SeverityNeedsConfirmation,
							Summary:     fmt.Sprintf("分组「%s」跨越 %d 块容器 (%s) 且合计出现 %d 个不重复样本 ID，超过声明的 independent_n=%d", firstNonEmpty(rec.name, gid), len(crossOccurrences), strings.Join(pids, ","), len(combined), rec.indN),
							Evidence:    fmt.Sprintf("cross_plate_units=%d independent_n=%d plates=%v", len(combined), rec.indN, pids),
							AffectedIDs: append([]string{gid}, pids...),
							NextAction:  "明确跨容器是重复测定同一批独立单位（sample_linkage: shared_units）还是新增独立实验单位（sample_linkage: independent_units）",
						})
					} else if overlapCount > 0 {
						add(ScientificDiagnostic{
							Code:        "SCI-UNIT-04",
							TargetID:    gid,
							FieldPath:   fmt.Sprintf("group_table.%s", gid),
							Severity:    SeverityAdvisory,
							Summary:     fmt.Sprintf("分组「%s」跨多块容器 (%s) 共享样本 ID，建议在孔板上显式声明 sample_linkage: shared_units", firstNonEmpty(rec.name, gid), strings.Join(pids, ",")),
							Evidence:    fmt.Sprintf("shared_samples_overlap=%d plates=%v", overlapCount, pids),
							AffectedIDs: append([]string{gid}, pids...),
							NextAction:  "为多孔板协同测定设置 sample_linkage: shared_units 以避免统计汇总误加倍",
						})
					}
				}
			}
		}
	}
	diagnosePlateSampleUnits()

	// SCI-03: Calculator physical impossibility (Blocking) & dilution-mode hint (Advisory).
	for _, m := range flat {
		if m.Kind != "calculator" {
			continue
		}
		mode := textValue(m.Data, "mode")
		_, hasStock := m.Data["stock"]
		_, hasTarget := m.Data["target"]
		_, hasInputs := m.Data["inputs"]
		hasFormula := strings.TrimSpace(textValue(m.Data, "formula")) != ""
		comps := mapSlice(m.Data["components"])
		rows := mapSlice(m.Data["rows"])
		rowHasFormula := false
		impliesDilution := strings.Contains(textValue(m.Data, "title"), "配方") || strings.Contains(textValue(m.Data, "title"), "稀释") || strings.Contains(textValue(m.Data, "title"), "工作液")
		for _, r := range rows {
			if strings.TrimSpace(textValue(r, "formula")) != "" || strings.EqualFold(textValue(r, "kind"), "formula") {
				rowHasFormula = true
			}
			lbl := textValue(r, "label")
			if strings.Contains(lbl, "母液") || strings.Contains(lbl, "稀释") || strings.Contains(lbl, "µg/mL") || strings.Contains(lbl, "mg/mL") {
				impliesDilution = true
			}
		}
		if mode == "formula" && !hasFormula && !rowHasFormula && !hasInputs && !hasStock && len(comps) == 0 && impliesDilution {
			add(ScientificDiagnostic{
				Code:        "SCI-03",
				TargetID:    m.ID,
				FieldPath:   fmt.Sprintf("calculator.%s.stock", m.ID),
				Severity:    SeverityNeedsConfirmation,
				Summary:     fmt.Sprintf("计算器「%s」仅含静态数值行，缺少母液浓度与稀释定容模式声明", firstNonEmpty(textValue(m.Data, "title"), m.ID)),
				Evidence:    "未声明 stock/target/inputs/formula/components，无法判定总体积为定容还是基础液叠加",
				AffectedIDs: []string{m.ID},
				NextAction:  "补充各药液母液浓度（stock）并确认是定容至终体积还是基础液叠加",
			})
		}
		if hasStock && hasTarget {
			sVal, sUnit, sErr := quantityParts(m.Data["stock"])
			tVal, tUnit, tErr := quantityParts(m.Data["target"])
			if sErr == nil && tErr == nil {
				sSpec, sOK := unitFor(sUnit)
				tSpec, tOK := unitFor(tUnit)
				if sOK && tOK && sSpec.Dimension == tSpec.Dimension && tVal*tSpec.Factor > sVal*sSpec.Factor {
					add(ScientificDiagnostic{
						Code:        "SCI-03",
						TargetID:    m.ID,
						FieldPath:   fmt.Sprintf("calculator.%s.target", m.ID),
						Severity:    SeverityBlocking,
						Summary:     fmt.Sprintf("计算器「%s」目标浓度 (%g %s) 高于母液浓度 (%g %s)", firstNonEmpty(textValue(m.Data, "title"), m.ID), tVal, tUnit, sVal, sUnit),
						Evidence:    fmt.Sprintf("target=%g %s > stock=%g %s", tVal, tUnit, sVal, sUnit),
						AffectedIDs: []string{m.ID},
						NextAction:  "降低目标浓度或更换更高浓度母液",
					})
				}
			}
		}
	}

	// SCI-04 & SCI-05: data_table provenance & statistical claim evidence completeness.
	maxObsPerGroup := 0
	hasStatCol := false
	dataTableIDs := []string{}
	for _, m := range flat {
		if m.Kind != "data_table" {
			continue
		}
		dataTableIDs = append(dataTableIDs, m.ID)
		rows := mapSlice(m.Data["rows"])
		cols := mapSlice(m.Data["columns"])
		for _, c := range cols {
			ck := strings.ToLower(textValue(c, "key") + " " + textValue(c, "label"))
			if strings.Contains(ck, "sd") || strings.Contains(ck, "sem") || strings.Contains(ck, "p_val") || strings.Contains(ck, "pvalue") || strings.Contains(ck, "p值") {
				hasStatCol = true
			}
		}
		hasNumeric := false
		obsCount := map[string]int{}
		for _, r := range rows {
			gk := firstNonEmpty(textValue(r, "group"), textValue(r, "sample"), textValue(r, "label"))
			if gk != "" {
				obsCount[gk]++
				if obsCount[gk] > maxObsPerGroup {
					maxObsPerGroup = obsCount[gk]
				}
			}
			for _, v := range r {
				if _, ok := numericValue(v); ok {
					hasNumeric = true
				}
			}
		}
		hasProvenance := strings.TrimSpace(textValue(m.Data, "source_asset")) != "" ||
			strings.TrimSpace(textValue(m.Data, "source_name")) != "" ||
			strings.TrimSpace(textValue(m.Data, "instrument")) != "" ||
			len(mapSlice(m.Data["import_batches"])) > 0
		schemaHint := strings.ToLower(textValue(m.Data, "schema_id") + " " + textValue(m.Data, "title"))
		isExplicitTemplate := strings.Contains(schemaHint, "template") || strings.Contains(schemaHint, "example") || strings.Contains(schemaHint, "示例") || strings.Contains(schemaHint, "预期")
		if strings.EqualFold(strings.TrimSpace(fm.Stage), "planned") && hasNumeric && !hasProvenance && !isExplicitTemplate {
			add(ScientificDiagnostic{
				Code:        "SCI-04",
				TargetID:    m.ID,
				FieldPath:   fmt.Sprintf("data_table.%s.rows", m.ID),
				Severity:    SeverityAdvisory,
				Summary:     fmt.Sprintf("文档处于 planned 阶段，数据表「%s」包含数值行（尚未声明数据来源）", firstNonEmpty(textValue(m.Data, "title"), m.ID)),
				Evidence:    fmt.Sprintf("frontmatter.stage=planned 且 %s 缺少 source_asset/source_name/instrument 溯源字段", m.ID),
				AffectedIDs: []string{m.ID},
				NextAction:  "确认该数据是预置参考示例、历史基线导入还是已执行的 Run 实测记录",
			})
		}
	}

	if claim := findUnqualifiedStatClaim(proseOnly); claim != "" && len(dataTableIDs) > 0 && maxObsPerGroup <= 1 && !hasStatCol {
		add(ScientificDiagnostic{
			Code:        "SCI-05",
			TargetID:    dataTableIDs[0],
			FieldPath:   "prose.conclusion",
			Severity:    SeverityAdvisory,
			Summary:     fmt.Sprintf("正文使用了推断性统计表述「%s」，但当前数据表每组仅见单次观测/汇总值", claim),
			Evidence:    fmt.Sprintf("命中表述 %q，而关联 data_table 每组记录数=%d 且无 SD/SEM/p 值或检验关联", claim, maxObsPerGroup),
			AffectedIDs: dataTableIDs,
			NextAction:  "补充独立生物重复原始数据并关联统计检验方法后再下显著性或协同结论",
		})
	}

	// SCI-06: Image / lane sample linkage completeness.
	if sampleCount > 0 || hasRack1D {
		knownContainers := map[string]bool{}
		for _, cs := range containers {
			knownContainers[cs.id] = true
		}
		var unlinked []string
		for _, m := range flat {
			if m.Kind == "figure" {
				capTxt := textValue(m.Data, "caption") + " " + textValue(m.Data, "title")
				hasAnnot := len(mapSlice(m.Data["annotations"])) > 0
				hasSampleRef := false
				for sk := range knownSampleKeys {
					if sk != "" && strings.Contains(capTxt, sk) {
						hasSampleRef = true
						break
					}
				}
				if !hasAnnot && !hasSampleRef {
					unlinked = append(unlinked, firstNonEmpty(textValue(m.Data, "title"), m.ID))
				}
			}
		}
		for _, rel := range ExtractInlineRelations(doc.Source, false) {
			if rel.SyntaxKind != "wiki_embed" && rel.SyntaxKind != "md_image" {
				continue
			}
			hasTypedTarget := false
			for _, tgt := range rel.Targets {
				if knownSampleKeys[tgt.ObjectID] || knownContainers[tgt.ObjectID] || declaredGroups[tgt.ObjectID].id != "" {
					hasTypedTarget = true
					break
				}
			}
			if !hasTypedTarget {
				label := strings.TrimSpace(rel.Asset)
				if label == "" {
					label = fmt.Sprintf("line:%d", rel.Line)
				}
				unlinked = append(unlinked, label)
			}
		}
		if len(unlinked) > 0 {
			add(ScientificDiagnostic{
				Code:        "SCI-06",
				TargetID:    unlinked[0],
				FieldPath:   "figure.sample_id",
				Severity:    SeverityAdvisory,
				Summary:     fmt.Sprintf("%d 张实验图像/条带图尚未建立 @sample / @container 引用关联", len(unlinked)),
				Evidence:    strings.Join(unlinked, "、"),
				AffectedIDs: unlinked,
				NextAction:  "使用 {@sample-id} 或 {@rack-id:slot} 为每张原始图像建立结构化样本血缘，禁止未确认时自动拼接",
			})
		}
	}

	// SCI-07: Multi-container SharedCondition identity guard.
	edges := BuildSciEdges(doc, graph)
	if len(containers) > 1 && len(edges) > 0 {
		hasSharedEdge := false
		for _, e := range edges {
			if e.Kind == EdgeSharedCondition && !e.PropagatesExclusion {
				hasSharedEdge = true
				break
			}
		}
		if hasSharedEdge {
			cids := make([]string, 0, len(containers))
			for _, cs := range containers {
				cids = append(cids, cs.id)
			}
			add(ScientificDiagnostic{
				Code:        "SCI-07",
				TargetID:    strings.Join(cids, ","),
				FieldPath:   "plate.groups",
				Severity:    SeverityAdvisory,
				Summary:     "多物理容器仅通过实验条件联动高亮，异常值剔除不会跨容器自动传播",
				Evidence:    fmt.Sprintf("检测到 %d 个独立物理容器（%s）共享实验条件边", len(containers), strings.Join(cids, " + ")),
				AffectedIDs: cids,
				NextAction:  "如两组数据对应同一批生物个体（1-hop 衍生），请显式标注相同 sample_id",
			})
		}
	}

	// Soft advisory diagnostics for non-UCUM display units in param_table rows.
	// param_table no longer hard-fails document parsing for display labels like "视野" or "倍".
	for _, m := range flat {
		if m.Kind != "param_table" {
			continue
		}
		for rIdx, row := range mapSlice(m.Data["rows"]) {
			u := textValue(row, "unit")
			if u == "" {
				continue
			}
			if _, ok := unitFor(u); !ok {
				rKey := firstNonEmpty(textValue(row, "key"), textValue(row, "label"), fmt.Sprintf("rows[%d]", rIdx))
				add(ScientificDiagnostic{
					Code:        "PARAM_DISPLAY_UNIT",
					TargetID:    m.ID,
					FieldPath:   fmt.Sprintf("param_table.%s.rows[%d].unit", m.ID, rIdx),
					Severity:    SeverityAdvisory,
					Summary:     fmt.Sprintf("参数「%s」使用非 UCUM 显示单位 %q（仅作展示，不参与量纲换算）", rKey, u),
					Evidence:    fmt.Sprintf("param_table %s row %s unit=%q is not in UCUM subset", m.ID, rKey, u),
					AffectedIDs: []string{m.ID},
					NextAction:  "如需参与计算器单位换算，请改为标准 UCUM 单位（如 um、mL、kV、px）",
				})
			}
		}
	}

	return out
}

func stripMarkdownCodeFences(src string) string {
	var b strings.Builder
	inFence := false
	for _, ln := range strings.Split(src, "\n") {
		tr := strings.TrimSpace(ln)
		if strings.HasPrefix(tr, "```") {
			inFence = !inFence
			continue
		}
		if !inFence {
			b.WriteString(ln)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func findUnqualifiedStatClaim(prose string) string {
	for _, ln := range strings.Split(prose, "\n") {
		tr := strings.TrimSpace(ln)
		if tr == "" || strings.HasPrefix(tr, ">") {
			continue
		}
		if strings.Contains(tr, "禁止") || strings.Contains(tr, "是否协同需") || strings.Contains(tr, "未作显著") || strings.Contains(tr, "待统计") {
			continue
		}
		if m := reProseStatClaim.FindString(tr); m != "" {
			return m
		}
	}
	return ""
}
// CrossModuleWarnings checks quantitative consistency across modules (such as
// calculator.sample_count vs referenced plate assigned wells, and group independent_n
// vs plate well counts).
func CrossModuleWarnings(doc *Document) []string {
	if doc == nil {
		return nil
	}
	flat, _ := flattenModules(doc.Modules)
	type plateStat struct {
		total      int
		hasFactors bool
		byGroup    map[string]int
	}
	plates := map[string]plateStat{}
	for _, m := range flat {
		if m.Kind != "plate" {
			continue
		}
		hasFactors := false
		if fm, ok := m.Data["factors"].(map[string]any); ok && len(fm) > 0 {
			hasFactors = true
		}
		all := map[string]bool{}
		byG := map[string]int{}
		roles := map[string]string{}
		if rawRoles, ok := m.Data["roles"].(map[string]any); ok {
			for w, rv := range rawRoles {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
					if rs, ok := rv.(string); ok {
						roles[uw] = strings.ToLower(strings.TrimSpace(rs))
					}
				}
			}
		}
		if rawGroups, ok := m.Data["groups"].(map[string]any); ok {
			for gk, gv := range rawGroups {
				gkey := strings.TrimSpace(gk)
				if gkey == "" {
					continue
				}
				gset := map[string]bool{}
				if arr, ok := gv.([]any); ok {
					for _, rawW := range arr {
						if ws, ok := rawW.(string); ok {
							w := strings.ToUpper(strings.TrimSpace(ws))
							if w != "" {
								if !isMoatRole(roles[w]) {
									gset[w] = true
								}
								all[w] = true
							}
						}
					}
				}
				if len(gset) > 0 {
					byG[gkey] += len(gset)
				}
			}
		}
		plates[m.ID] = plateStat{total: len(all), hasFactors: hasFactors, byGroup: byG}
	}

	var warnings []string
	var plateIDs []string
	for pid := range plates {
		plateIDs = append(plateIDs, pid)
	}
	sort.Strings(plateIDs)
	for _, m := range flat {
		if m.Kind != "calculator" {
			continue
		}
		pref := firstNonEmpty(textValue(m.Data, "plate_ref"), textValue(m.Data, "container_ref"))
		scF, _ := numericValue(m.Data["sample_count"])
		sc := int(scF)
		if pref != "" && sc > 0 {
			if ps, ok := plates[pref]; ok && ps.total > 0 && sc != ps.total {
				warnings = append(warnings, fmt.Sprintf("calculator %s sample_count (%d) does not match plate %s assigned wells (%d)", m.ID, sc, pref, ps.total))
			}
		}
	}

	checkGroup := func(row map[string]any) {
		if isMoatRole(textValue(row, "role")) {
			return
		}
		gid := textValue(row, "id")
		gname := textValue(row, "name")
		indNF, _ := numericValue(row["independent_n"])
		indN := int(indNF)
		if indN <= 0 {
			return
		}
		repF, hasRep := numericValue(row["technical_repeats"])
		rep := int(repF)
		label := firstNonEmpty(gname, gid)
		for _, pid := range plateIDs {
			ps := plates[pid]
			matched := 0
			if gid != "" && ps.byGroup[gid] > 0 {
				matched = ps.byGroup[gid]
			} else if gname != "" && ps.byGroup[gname] > 0 {
				matched = ps.byGroup[gname]
			}
			if matched == 0 {
				continue
			}
			if matched < indN {
				warnings = append(warnings, fmt.Sprintf("group %s (%s) declares independent_n=%d, but plate %s assigns only %d well(s)", gid, label, indN, pid, matched))
			} else if hasRep && rep >= 1 {
				expected := indN * rep
				ok := matched == expected || (ps.hasFactors && matched > expected && matched%expected == 0)
				if !ok {
					warnings = append(warnings, fmt.Sprintf("group %s (%s) declares independent_n=%d x technical_repeats=%d (%d wells), but plate %s assigns %d well(s)", gid, label, indN, rep, expected, pid, matched))
				}
			} else if !hasRep && matched%indN != 0 {
				warnings = append(warnings, fmt.Sprintf("group %s (%s) declares independent_n=%d, which does not evenly divide plate %s assigned %d well(s)", gid, label, indN, pid, matched))
			}
		}
	}

	for _, m := range flat {
		switch m.Kind {
		case "group":
			checkGroup(m.Data)
		case "group_table":
			for _, row := range mapSlice(m.Data["rows"]) {
				checkGroup(row)
			}
		}
	}
	return warnings
}

func formatBudgetSummaryLine(b BudgetSummary, gap string) string {
	parts := []string{
		fmt.Sprintf("%d 步", b.ExecutableSteps),
	}
	if b.Groups > 0 {
		parts = append(parts, fmt.Sprintf("%d 组", b.Groups))
	}
	if b.Wells > 0 {
		parts = append(parts, fmt.Sprintf("%d 孔", b.Wells))
	}
	if gap != "" {
		return strings.Join(parts, " · ") + " · " + gap
	}
	return strings.Join(parts, " · ")
}

// NormalizeDateYMD extracts a YYYY-MM-DD date prefix if valid.
func NormalizeDateYMD(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) < 10 {
		return ""
	}
	cand := s[:10]
	if _, err := time.Parse("2006-01-02", cand); err != nil {
		return ""
	}
	return cand
}

// StampScheduledDate sets experiment@1.scheduled_date in an AsterML source document.
// If dateYMD is invalid or the source cannot be parsed, source is returned unchanged.
func StampScheduledDate(source, dateYMD string) string {
	norm := NormalizeDateYMD(dateYMD)
	if norm == "" {
		return source
	}
	doc, err := Parse(source)
	if err != nil {
		return source
	}
	for i := range doc.Modules {
		if doc.Modules[i].Kind == "experiment" {
			updated, upErr := doc.UpdateModule(doc.Modules[i].ID, map[string]any{
				"scheduled_date": norm,
			})
			if upErr == nil && strings.TrimSpace(updated) != "" {
				return updated
			}
			break
		}
	}
	return source
}
