package chatfence

import (
	"encoding/csv"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
	"gopkg.in/yaml.v3"
)

// ExtractCardTSV extracts clean, Excel / GraphPad Prism–pasteable tab-separated
// values (TSV) from supported chat fence bodies (csv, tsv, krt_table, mass_volume /
// solid_prep / wv_prep / weigh_prep, dilution / serial_dilution / mastermix /
// ratio_dilution, vivarium, plate / plate_layout, calendar_agenda / schedule_calendar).
// Returns ("", false) when the kind is not tabular or the body yields no structured rows.
func ExtractCardTSV(kind, body string) (string, bool) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return "", false
	}

	k := strings.ToLower(strings.TrimSpace(kind))
	switch k {
	case "csv":
		return extractDelimitedTSV(trimmed, ',')
	case "tsv":
		return extractDelimitedTSV(trimmed, '\t')
	}

	resolvedKind, data := parseCardDataForTSV(k, trimmed)
	if len(data) == 0 {
		return "", false
	}

	switch resolvedKind {
	case "krt_table":
		return extractKRTTSV(data)
	case "mass_volume", "solid_prep", "wv_prep", "weigh_prep":
		return extractMassVolumeTSV(data)
	case "serial_dilution":
		return extractSerialDilutionTSV(data)
	case "dilution", "mastermix", "ratio_dilution", "ratio_prep", "solution_prep", "calculator":
		return extractDilutionOrMastermixTSV(data)
	case "vivarium", "animal_cohort", "vivarium_select":
		return extractVivariumTSV(data)
	case "plate", "plate_layout", "plate_map":
		return extractPlateTSV(data)
	case "calendar_agenda", "calendar":
		return extractCalendarOrScheduleTSV(resolvedKind, data)
	case "schedule_calendar", "schedule", "timeline":
		return extractScheduleTimelineTSV(data)
	default:
		return "", false
	}
}

// CopyMarkdownTableAsTSV parses a GitHub-Flavored Markdown pipe table and converts
// it to clean tab-separated values (TSV) suitable for pasting into Excel or
// GraphPad Prism. Escaped pipes (`\|`) are preserved inside cell values and the
// alignment separator row (`| --- | :---: |`) is stripped.
func CopyMarkdownTableAsTSV(mdTable string) (string, bool) {
	rawLines := strings.Split(strings.ReplaceAll(mdTable, "\r\n", "\n"), "\n")
	lines := make([]string, 0, len(rawLines))
	for _, ln := range rawLines {
		t := strings.TrimSpace(ln)
		if t != "" {
			lines = append(lines, t)
		}
	}
	if len(lines) < 3 {
		return "", false
	}
	if !isMarkdownTableSeparator(lines[1]) {
		return "", false
	}
	headers := splitMarkdownTableRow(lines[0])
	if len(headers) == 0 {
		return "", false
	}
	var rows [][]string
	for _, ln := range lines[2:] {
		if !strings.Contains(ln, "|") {
			continue
		}
		if isMarkdownTableSeparator(ln) {
			continue
		}
		cells := splitMarkdownTableRow(ln)
		if len(cells) == 0 {
			continue
		}
		rows = append(rows, cells)
	}
	if len(rows) == 0 {
		return "", false
	}
	return formatTSV(headers, rows)
}

func isMarkdownTableSeparator(line string) bool {
	if !strings.Contains(line, "-") {
		return false
	}
	cells := splitMarkdownTableRow(line)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if c == "" {
			return false
		}
		hasDash := false
		for _, r := range c {
			switch r {
			case '-':
				hasDash = true
			case ':', ' ', '\t':
			default:
				return false
			}
		}
		if !hasDash {
			return false
		}
	}
	return true
}

func splitMarkdownTableRow(line string) []string {
	s := strings.TrimSpace(line)
	if s == "" || !strings.Contains(s, "|") {
		return nil
	}
	// Strip outer unescaped leading/trailing pipes.
	if strings.HasPrefix(s, "|") {
		s = s[1:]
	}
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		s = s[:len(s)-1]
	}
	var cells []string
	var cur strings.Builder
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' && i+1 < len(s) && s[i+1] == '|' {
			escaped = true
			continue
		}
		if ch == '|' {
			cells = append(cells, tsvSanitizeCell(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	cells = append(cells, tsvSanitizeCell(cur.String()))
	return cells
}

func parseCardDataForTSV(kind, body string) (string, map[string]any) {
	parsed := ParseAsterLabFence(body)
	if parsed.OK && len(parsed.Data) > 0 {
		resolved := strings.ToLower(strings.TrimSpace(parsed.Kind))
		if kind != "" && kind != "asterlab" && kind != "asterml" {
			resolved = kind
		}
		return resolved, parsed.Data
	}
	var data map[string]any
	if err := yaml.Unmarshal([]byte(body), &data); err != nil || len(data) == 0 {
		return "", nil
	}
	resolved := kind
	if resolved == "" || resolved == "asterlab" || resolved == "asterml" {
		if k, ok := data["kind"].(string); ok && strings.TrimSpace(k) != "" {
			resolved = strings.ToLower(strings.TrimSpace(k))
		} else if t, ok := data["type"].(string); ok && strings.TrimSpace(t) != "" {
			resolved = strings.ToLower(strings.TrimSpace(t))
		}
	}
	return resolved, data
}

func extractDelimitedTSV(raw string, comma rune) (string, bool) {
	cleaned := strings.TrimPrefix(raw, "\ufeff")
	r := csv.NewReader(strings.NewReader(cleaned))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	records, err := r.ReadAll()
	if err != nil || len(records) == 0 {
		return "", false
	}
	if len(records) == 1 && len(records[0]) < 2 {
		return "", false
	}
	headers := make([]string, len(records[0]))
	for i, c := range records[0] {
		headers[i] = tsvSanitizeCell(c)
	}
	rows := make([][]string, 0, len(records)-1)
	for _, rec := range records[1:] {
		row := make([]string, len(rec))
		for i, c := range rec {
			row[i] = tsvSanitizeCell(c)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return strings.Join(headers, "\t"), true
	}
	return formatTSV(headers, rows)
}

func extractMassVolumeTSV(data map[string]any) (string, bool) {
	spec, ok := parseMassVolumeSpec(data)
	if !ok {
		return "", false
	}
	soluteNotes := ""
	if spec.OveragePct > 0 {
		soluteNotes = fmt.Sprintf("+%s%% overage", trimFloat(spec.OveragePct))
	}
	solventNotes := joinNonEmpty("; ", spec.Storage, spec.Notes)
	headers := []string{"Component", "Amount", "Unit", "Target Conc", "Notes"}
	rows := [][]string{
		{spec.Solute, formatTSVFloat(spec.MassNeeded), spec.MassUnit, spec.TargetDisplay, soluteNotes},
		{spec.Solvent + " (定容至)", formatTSVFloat(spec.FinalVol), spec.VolumeUnit, "", solventNotes},
	}
	return formatTSV(headers, rows)
}

func extractKRTTSV(data map[string]any) (string, bool) {
	raw := mapSliceField(data, "rows", "items", "resources")
	if len(raw) == 0 {
		return "", false
	}
	headers := []string{"Resource Type", "Resource", "Source", "Identifier", "Notes"}
	rows := make([][]string, 0, len(raw))
	for _, rm := range raw {
		resType := localizeKRTCategoryZH(firstNonEmptyStr(
			strField(rm, "resource_type"),
			strField(rm, "category"),
			strField(rm, "type"),
		))
		name := sanitizeDisplayText(firstNonEmptyStr(
			strField(rm, "resource"),
			strField(rm, "name"),
			strField(rm, "reagent"),
		))
		source := firstNonEmptyStr(
			strField(rm, "source"),
			strField(rm, "vendor"),
			strField(rm, "brand"),
			strField(rm, "manufacturer"),
		)
		catNo := firstNonEmptyStr(strField(rm, "catalog_no"), strField(rm, "cat_no"))
		rrid := strings.TrimSpace(strField(rm, "rrid"))
		if strings.EqualFold(rrid, "missing") || strings.EqualFold(rrid, "none") || strings.EqualFold(rrid, "n/a") || rrid == "-" {
			rrid = ""
		}
		ident := strings.TrimSpace(strField(rm, "identifier"))
		if ident != "" {
			if rrid != "" && !strings.Contains(ident, rrid) {
				ident = ident + "; " + rrid
			}
		} else {
			ident = joinNonEmpty("; ", catNo, rrid)
		}
		notes := sanitizeDisplayText(firstNonEmptyStr(
			strField(rm, "notes"),
			strField(rm, "note"),
			strField(rm, "remark"),
		))
		rows = append(rows, []string{resType, name, source, ident, notes})
	}
	return formatTSV(headers, rows)
}

func extractSerialDilutionTSV(data map[string]any) (string, bool) {
	topConc := floatField(data, "top_conc", 0)
	factor := floatField(data, "dilution_factor", 0)
	steps := intField(data, "steps", 0)
	vol := floatField(data, "target_step_volume_ul", floatField(data, "step_volume_ul", 100))
	unit := firstNonEmptyStr(strField(data, "conc_unit"), strField(data, "unit"), "µg/mL")

	if topConc > 0 && factor > 1 && steps >= 2 && steps <= 24 {
		dead := floatField(data, "dead_volume_ul", 0)
		res := scimath.ComputeSerialDilution(scimath.SerialDilutionInput{
			TopConc:            topConc,
			DilutionFactor:     factor,
			Steps:              steps,
			TargetStepVolumeUL: vol,
			DeadVolumeUL:       dead,
			Replicates:         maxInt(1, intField(data, "replicates", 1)),
		})
		if res.Valid && len(res.Steps) > 0 {
			headers := []string{"Step", "Concentration", "Unit", "Transfer (µL)", "Diluent (µL)", "Total Mix (µL)", "Retained (µL)"}
			rows := make([][]string, 0, len(res.Steps))
			for _, stp := range res.Steps {
				lbl := firstNonEmptyStr(stp.Label, fmt.Sprintf("S%d", stp.Index+1))
				u := firstNonEmptyStr(stp.Unit, unit)
				rows = append(rows, []string{
					lbl,
					trimFloat(stp.Concentration),
					u,
					formatTSVFloat(stp.TransferInUL),
					formatTSVFloat(stp.DiluentUL),
					formatTSVFloat(stp.TotalMixUL),
					formatTSVFloat(stp.RetainedUL),
				})
			}
			return formatTSV(headers, rows)
		}
	}

	if explicit := mapSliceField(data, "steps", "levels", "rows"); len(explicit) > 0 {
		headers := []string{"Step", "Concentration", "Transfer (µL)", "Diluent (µL)", "Volume (µL)"}
		rows := make([][]string, 0, len(explicit))
		for i, sm := range explicit {
			lbl := firstNonEmptyStr(strField(sm, "label"), strField(sm, "step"), strField(sm, "name"), fmt.Sprintf("S%d", i+1))
			conc := formatQtyField(sm, "concentration", "conc")
			tr := formatQtyField(sm, "transfer_ul", "transfer_in_ul", "transfer")
			dil := formatQtyField(sm, "diluent_ul", "diluent")
			tot := formatQtyField(sm, "volume_ul", "final_volume_ul", "total_ul", "volume")
			rows = append(rows, []string{lbl, conc, tr, dil, tot})
		}
		return formatTSV(headers, rows)
	}
	return "", false
}

func extractDilutionOrMastermixTSV(data map[string]any) (string, bool) {
	if strings.EqualFold(strField(data, "mode"), "serial_dilution") ||
		(floatField(data, "top_conc", 0) > 0 && floatField(data, "dilution_factor", 0) > 1 && intField(data, "steps", 0) >= 2) {
		if tsv, ok := extractSerialDilutionTSV(data); ok {
			return tsv, true
		}
	}

	// 1. Ratio dilution computation (matches renderRatioPreview).
	denom := floatField(data, "ratio_denom", 0)
	vol := floatField(data, "volume_per_target_ul", floatField(data, "volume_per_well_ul", 0))
	count := intField(data, "target_count", intField(data, "wells", 0))
	if denom >= 1 && vol > 0 && count > 0 {
		overage := floatField(data, "overage_pct", 10)
		res := scimath.ComputeRatioDilution(scimath.RatioDilutionInput{
			Mode:              "simple_dilution",
			RatioDenom:        denom,
			VolumePerTargetUL: vol,
			TargetCount:       count,
			OveragePct:        overage,
		})
		if res.Valid && res.TotalVolumeUL > 0 {
			stockName := firstNonEmptyStr(strField(data, "stock_name"), "母液")
			diluentName := firstNonEmptyStr(strField(data, "diluent_name"), "稀释液")
			note := fmt.Sprintf("%d × %s µL (+%s%%)", count, trimFloat(vol), trimFloat(overage))
			headers := []string{"Component", "Volume (µL)", "Volume (mL)", "Ratio", "Notes"}
			rows := [][]string{
				{stockName, formatTSVFloat(res.StockVolumeUL), formatTSVFloat(res.StockVolumeUL / 1000.0), "1:" + trimFloat(denom), note},
				{diluentName, formatTSVFloat(res.DiluentVolumeUL), formatTSVFloat(res.DiluentVolumeUL / 1000.0), "", ""},
				{"工作液总量", formatTSVFloat(res.TotalVolumeUL), formatTSVFloat(res.TotalVolumeUL / 1000.0), "", ""},
			}
			return formatTSV(headers, rows)
		}
	}

	// 2. Explicit component / reagent list (mastermix / recipe cards).
	if comps := mapSliceField(data, "components", "reagents", "ingredients", "items", "rows"); len(comps) > 0 {
		headers := []string{"Component", "Stock", "Target", "Volume", "Notes"}
		rows := make([][]string, 0, len(comps))
		for _, cm := range comps {
			name := sanitizeDisplayText(firstNonEmptyStr(strField(cm, "name"), strField(cm, "reagent"), strField(cm, "component")))
			stock := formatQtyField(cm, "stock", "stock_conc", "stock_percent")
			target := formatQtyField(cm, "target", "target_conc", "target_percent")
			volStr := formatQtyField(cm, "volume", "volume_ul", "total_ul", "per_rxn_ul", "per_well_ul")
			notes := sanitizeDisplayText(firstNonEmptyStr(strField(cm, "notes"), strField(cm, "note")))
			if name == "" && stock == "" && target == "" && volStr == "" {
				continue
			}
			rows = append(rows, []string{name, stock, target, volStr, notes})
		}
		if len(rows) > 0 {
			return formatTSV(headers, rows)
		}
	}

	// 3. Flat dilution / calculator parameter key-value table.
	keys := make([]string, 0, len(data))
	for k := range data {
		kl := strings.ToLower(k)
		if kl == "id" || kl == "type" || kl == "kind" || kl == "title" || kl == "name" || kl == "block_id" || kl == "schema" || kl == "source_uri" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var rows [][]string
	for _, k := range keys {
		val := formatQtyValue(data[k])
		if val == "" {
			continue
		}
		rows = append(rows, []string{friendlyFieldLabel(k), val})
	}
	if len(rows) == 0 {
		return "", false
	}
	return formatTSV([]string{"Parameter", "Value"}, rows)
}

func extractVivariumTSV(data map[string]any) (string, bool) {
	raw := mapSliceField(data, "cages", "items", "results")
	cages := parseVivariumCages(data)
	if len(cages) == 0 {
		return "", false
	}
	complianceText, _ := formatVivariumCompliance(data)
	headers := []string{"Cage", "Strain", "Sex", "Count", "Status", "Age"}
	rows := make([][]string, 0, len(cages))
	for i, c := range cages {
		status := ""
		if i < len(raw) {
			status = firstNonEmptyStr(strField(raw[i], "status"), strField(raw[i], "health_status"), strField(raw[i], "state"))
		}
		if status == "" {
			status = complianceText
		}
		strain := joinNonEmpty(" ", c.Strain, c.Genotype)
		sex := formatCageSexBadge(c.MaleCount, c.FemaleCount)
		rows = append(rows, []string{
			c.Code,
			strain,
			sex,
			strconv.Itoa(c.TotalCount),
			status,
			c.AgeWk,
		})
	}
	return formatTSV(headers, rows)
}

type plateTSVEntry struct {
	well  string
	group string
	conc  string
	role  string
}

func extractPlateTSV(data map[string]any) (string, bool) {
	headers := []string{"Well", "Group", "Concentration", "Role"}
	entries := make(map[string]plateTSVEntry)

	// 1. Explicit `wells` slice or map.
	if rawWells := mapSliceField(data, "wells"); len(rawWells) > 0 {
		for _, wm := range rawWells {
			w := strings.ToUpper(strings.TrimSpace(firstNonEmptyStr(strField(wm, "well"), strField(wm, "id"), strField(wm, "coord"))))
			if w == "" {
				continue
			}
			grp := sanitizeDisplayText(firstNonEmptyStr(strField(wm, "group"), strField(wm, "sample"), strField(wm, "condition"), strField(wm, "label")))
			conc := formatQtyField(wm, "concentration", "conc", "dose")
			if conc != "" {
				if u := firstNonEmptyStr(strField(wm, "conc_unit"), strField(wm, "unit")); u != "" && !strings.Contains(conc, u) {
					conc = conc + " " + u
				}
			}
			role := firstNonEmptyStr(strField(wm, "role"), strField(wm, "type"))
			if role == "" {
				role = "Sample"
			}
			entries[w] = plateTSVEntry{well: w, group: grp, conc: conc, role: role}
		}
	} else if wm, ok := data["wells"].(map[string]any); ok && len(wm) > 0 {
		for k, v := range wm {
			w := strings.ToUpper(strings.TrimSpace(k))
			if w == "" {
				continue
			}
			switch x := v.(type) {
			case string:
				entries[w] = plateTSVEntry{well: w, group: sanitizeDisplayText(x), role: "Sample"}
			case map[string]any:
				grp := sanitizeDisplayText(firstNonEmptyStr(strField(x, "group"), strField(x, "sample"), strField(x, "condition")))
				conc := formatQtyField(x, "concentration", "conc", "dose")
				role := firstNonEmptyStr(strField(x, "role"), strField(x, "type"), "Sample")
				entries[w] = plateTSVEntry{well: w, group: grp, conc: conc, role: role}
			}
		}
	}

	// 2. Explicit `groups` map (`groupName -> [A1, A2, ...]`) or slice (`[{name, wells, concentration, role}]`).
	if len(entries) == 0 {
		if gm, ok := data["groups"].(map[string]any); ok && len(gm) > 0 {
			groupNames := make([]string, 0, len(gm))
			for g := range gm {
				groupNames = append(groupNames, g)
			}
			sort.Strings(groupNames)
			for _, g := range groupNames {
				for _, w := range toStringList(gm[g]) {
					wu := strings.ToUpper(strings.TrimSpace(w))
					if wu == "" {
						continue
					}
					entries[wu] = plateTSVEntry{well: wu, group: sanitizeDisplayText(g), role: "Sample"}
				}
			}
		} else if gSlice := mapSliceField(data, "groups"); len(gSlice) > 0 {
			for _, gm := range gSlice {
				gName := sanitizeDisplayText(firstNonEmptyStr(strField(gm, "name"), strField(gm, "group"), strField(gm, "label")))
				conc := formatQtyField(gm, "concentration", "conc", "dose")
				role := firstNonEmptyStr(strField(gm, "role"), strField(gm, "type"), "Sample")
				for _, w := range strSliceField(gm, "wells") {
					wu := strings.ToUpper(strings.TrimSpace(w))
					if wu == "" {
						continue
					}
					entries[wu] = plateTSVEntry{well: wu, group: gName, conc: conc, role: role}
				}
			}
		}
	}

	format := intField(data, "format", 0)
	mode := strings.ToLower(strField(data, "mode"))
	hasMoat := strings.Contains(mode, "edge_pbs") || strings.Contains(mode, "moat")

	if len(entries) > 0 {
		// If format + moat are also specified, annotate unassigned edge wells honestly as PBS Moat.
		if hasMoat && format > 0 {
			if rowsN, colsN := plateDimensions(format); rowsN > 2 && colsN > 2 {
				for r := 0; r < rowsN; r++ {
					for c := 0; c < colsN; c++ {
						if r == 0 || r == rowsN-1 || c == 0 || c == colsN-1 {
							w := fmt.Sprintf("%c%d", 'A'+r, c+1)
							if _, exists := entries[w]; !exists {
								entries[w] = plateTSVEntry{well: w, group: "PBS", role: "PBS Moat"}
							}
						}
					}
				}
			}
		}
		list := make([]plateTSVEntry, 0, len(entries))
		for _, e := range entries {
			list = append(list, e)
		}
		sort.Slice(list, func(i, j int) bool {
			return compareWellID(list[i].well, list[j].well)
		})
		rows := make([][]string, 0, len(list))
		for _, e := range list {
			rows = append(rows, []string{e.well, e.group, e.conc, e.role})
		}
		return formatTSV(headers, rows)
	}

	// 3. Format-only plate spec (e.g. format: 96, mode: edge_pbs_moat).
	if format <= 0 {
		format = 96
		if _, hasFormat := data["format"]; !hasFormat {
			return "", false
		}
	}
	rowsN, colsN := plateDimensions(format)
	if rowsN == 0 || colsN == 0 {
		return "", false
	}
	rows := make([][]string, 0, rowsN*colsN)
	for r := 0; r < rowsN; r++ {
		for c := 0; c < colsN; c++ {
			w := fmt.Sprintf("%c%d", 'A'+r, c+1)
			isEdge := r == 0 || r == rowsN-1 || c == 0 || c == colsN-1
			if hasMoat && isEdge {
				rows = append(rows, []string{w, "PBS", "", "PBS Moat"})
			} else {
				rows = append(rows, []string{w, "", "", "Sample"})
			}
		}
	}
	return formatTSV(headers, rows)
}

func extractCalendarOrScheduleTSV(kind string, data map[string]any) (string, bool) {
	if evs := mapSliceField(data, "events"); len(evs) > 0 {
		hasDatedHours := false
		for _, e := range evs {
			if strField(e, "date") != "" || floatField(e, "start_hour", -1) >= 0 || strField(e, "start_time") != "" {
				hasDatedHours = true
				break
			}
		}
		if !hasDatedHours {
			return extractScheduleTimelineTSV(data)
		}
	}

	groups, _ := parseAgendaDays(data)
	if len(groups) == 0 {
		return extractScheduleTimelineTSV(data)
	}
	headers := []string{"Date", "Weekday", "Start", "End", "Title", "Domain", "Overlap", "Notes"}
	var rows [][]string
	for _, grp := range groups {
		for _, ev := range grp.Events {
			ov := ""
			if ev.Overlap {
				ov = "Yes"
			}
			rows = append(rows, []string{
				grp.Date,
				grp.Weekday,
				formatHourHM(ev.StartHour),
				formatHourHM(ev.EndHour),
				ev.Title,
				ev.Domain,
				ov,
				ev.OverlapNote,
			})
		}
	}
	return formatTSV(headers, rows)
}

func extractScheduleTimelineTSV(data map[string]any) (string, bool) {
	events := parseTimelineEvents(data)
	if len(events) == 0 {
		return "", false
	}
	headers := []string{"Day", "Date", "Time", "Title", "Duration", "Type", "Status"}
	rows := make([][]string, 0, len(events))
	for _, ev := range events {
		rows = append(rows, []string{
			ev.DayBadge,
			ev.Date,
			ev.Time,
			ev.Title,
			ev.Duration,
			ev.StepType,
			ev.StateText,
		})
	}
	return formatTSV(headers, rows)
}

func formatTSV(headers []string, rows [][]string) (string, bool) {
	if len(headers) == 0 || len(rows) == 0 {
		return "", false
	}
	var b strings.Builder
	for i, h := range headers {
		if i > 0 {
			b.WriteByte('\t')
		}
		b.WriteString(tsvSanitizeCell(h))
	}
	for _, row := range rows {
		b.WriteByte('\n')
		cols := len(headers)
		if len(row) > cols {
			cols = len(row)
		}
		for i := 0; i < cols; i++ {
			if i > 0 {
				b.WriteByte('\t')
			}
			if i < len(row) {
				b.WriteString(tsvSanitizeCell(row[i]))
			}
		}
	}
	return b.String(), true
}

func tsvSanitizeCell(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}

func formatTSVFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatQtyField(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		if s := formatQtyValue(v); s != "" {
			if strings.HasSuffix(k, "_percent") && !strings.HasSuffix(s, "%") {
				return s + "%"
			}
			if strings.HasSuffix(k, "_ul") && !strings.Contains(strings.ToLower(s), "l") {
				return s + " µL"
			}
			return s
		}
	}
	return ""
}

func formatQtyValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case map[string]any:
		val := strings.TrimSpace(anyToString(x["value"]))
		unit := strings.TrimSpace(anyToString(x["unit"]))
		if val != "" && unit != "" {
			return val + " " + unit
		}
		return firstNonEmptyStr(val, unit)
	case []any:
		parts := toStringList(x)
		return strings.Join(parts, ", ")
	default:
		return strings.TrimSpace(anyToString(x))
	}
}

func toStringList(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, elem := range x {
			if s := strings.TrimSpace(anyToString(elem)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(x))
		for _, elem := range x {
			if s := strings.TrimSpace(elem); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if s := strings.TrimSpace(x); s != "" {
			return []string{s}
		}
	}
	return nil
}

func parseWellCoord(well string) (row string, col int, ok bool) {
	w := strings.ToUpper(strings.TrimSpace(well))
	if len(w) < 2 {
		return "", 0, false
	}
	i := 0
	for i < len(w) && w[i] >= 'A' && w[i] <= 'Z' {
		i++
	}
	if i == 0 || i == len(w) {
		return "", 0, false
	}
	n, err := strconv.Atoi(w[i:])
	if err != nil {
		return "", 0, false
	}
	return w[:i], n, true
}

func compareWellID(a, b string) bool {
	ra, ca, oka := parseWellCoord(a)
	rb, cb, okb := parseWellCoord(b)
	if oka && okb {
		if len(ra) != len(rb) {
			return len(ra) < len(rb)
		}
		if ra != rb {
			return ra < rb
		}
		return ca < cb
	}
	return a < b
}
