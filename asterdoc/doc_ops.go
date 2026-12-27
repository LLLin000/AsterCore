package asterdoc

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

func patchFrontmatterMapping(source string, createIfMissing bool, mutate func(m *yaml.Node)) (string, bool) {
	bom := ""
	work := source
	if strings.HasPrefix(work, "\ufeff") {
		bom = "\ufeff"
		work = work[len("\ufeff"):]
	}
	yamlText, fmEnd, eol, hasFM := scanRawFrontmatterBlock(work)
	if !hasFM && !createIfMissing {
		return source, false
	}
	if eol == "" {
		if strings.Contains(work, "\r\n") {
			eol = "\r\n"
		} else {
			eol = "\n"
		}
	}
	var docNode yaml.Node
	var mapNode *yaml.Node
	if hasFM {
		if err := yaml.Unmarshal([]byte(yamlText), &docNode); err == nil &&
			docNode.Kind == yaml.DocumentNode && len(docNode.Content) > 0 &&
			docNode.Content[0].Kind == yaml.MappingNode {
			mapNode = docNode.Content[0]
		}
	}
	if mapNode == nil {
		if hasFM {
			return source, false
		}
		mapNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	mutate(mapNode)

	body := work
	if hasFM {
		body = work[fmEnd:]
	}
	cleanBody := strings.TrimLeft(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	if len(mapNode.Content) == 0 {
		out := bom + cleanBody
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		return out, true
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(mapNode); err != nil {
		return source, false
	}
	_ = enc.Close()

	encoded := strings.TrimRight(strings.ReplaceAll(buf.String(), "\r\n", "\n"), "\n")
	out := bom + "---\n" + encoded + "\n---\n\n" + cleanBody
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out, true
}

// SetFrontmatterMetadata updates title, date (scheduled_date), and status on
// a single-source `.md` scientific note cleanly while preserving all untouched
// frontmatter keys (such as created_at, id, tags, and custom fields) and the body.
func SetFrontmatterMetadata(source, title, dateYMD, status string) string {
	fm, fmEnd, hasFM := ScanFrontmatter(source)
	out, patched := patchFrontmatterMapping(source, !hasFM, func(m *yaml.Node) {
		if strings.TrimSpace(title) != "" {
			setYAMLMappingScalar(m, "title", strings.TrimSpace(title), 0)
		}
		if dateYMD != "" {
			normDate := NormalizeDateYMD(dateYMD)
			if normDate != "" {
				if hasYAMLMappingKey(m, "date") && !hasYAMLMappingKey(m, "scheduled_date") {
					setYAMLMappingScalar(m, "date", normDate, 0)
				} else {
					setYAMLMappingScalar(m, "scheduled_date", normDate, yaml.DoubleQuotedStyle)
					deleteYAMLMappingKey(m, "date")
				}
			}
		} else if hasFM {
			deleteYAMLMappingKey(m, "scheduled_date")
			deleteYAMLMappingKey(m, "date")
		}
		if strings.TrimSpace(status) != "" {
			st := strings.TrimSpace(status)
			if hasYAMLMappingKey(m, "status") && !hasYAMLMappingKey(m, "stage") {
				setYAMLMappingScalar(m, "status", st, 0)
			} else {
				setYAMLMappingScalar(m, "stage", st, 0)
			}
		}
		// Strip legacy seal so single-source editing remains unlocked.
		deleteYAMLMappingKey(m, "seal")
	})
	if !patched {
		body := source
		if hasFM {
			body = source[fmEnd:]
		}
		if strings.TrimSpace(title) != "" {
			fm.Title = strings.TrimSpace(title)
		}
		if dateYMD != "" {
			fm.ScheduledDate = NormalizeDateYMD(dateYMD)
		} else if hasFM {
			fm.ScheduledDate = ""
		}
		if strings.TrimSpace(status) != "" {
			fm.Stage = strings.TrimSpace(status)
		}
		fm.Seal = nil
		fmBytes, err := yaml.Marshal(fm)
		if err != nil {
			return source
		}
		cleanBody := strings.TrimLeft(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
		out = "---\n" + strings.TrimRight(string(fmBytes), "\r\n") + "\n---\n\n" + cleanBody
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
	}
	// Also synchronize experiment@1 module fields when present so both match.
	if doc, err := Parse(out); err == nil {
		for _, m := range doc.Modules {
			if m.Kind == "experiment" {
				props := map[string]any{}
				if strings.TrimSpace(title) != "" {
					props["title"] = strings.TrimSpace(title)
				}
				if dateYMD != "" {
					if norm := NormalizeDateYMD(dateYMD); norm != "" {
						props["scheduled_date"] = norm
					}
				} else {
					props["scheduled_date"] = ""
				}
				if strings.TrimSpace(status) != "" {
					switch status {
					case "planned", "in_progress", "completed":
						props["status"] = status
					}
				}
				if updated, uErr := doc.UpdateModule(m.ID, props); uErr == nil {
					out = updated
				}
				break
			}
		}
	}
	return out
}

// SetFrontmatterStartTime updates start_time (HH:MM) in the YAML frontmatter without altering body or unknown keys.
func SetFrontmatterStartTime(source, startTimeHHMM string) string {
	norm := NormalizeStartTimeHHMM(startTimeHHMM)
	if out, ok := patchFrontmatterMapping(source, true, func(m *yaml.Node) {
		if norm == "" {
			deleteYAMLMappingKey(m, "start_time")
		} else {
			setYAMLMappingScalar(m, "start_time", norm, yaml.DoubleQuotedStyle)
		}
	}); ok {
		return out
	}
	return source
}

// SetFrontmatterPlanSnapshot updates plan_snapshot (SHA-256) in YAML frontmatter without altering body or unknown keys.
func SetFrontmatterPlanSnapshot(source, sha256Hex string) string {
	val := strings.ToLower(strings.TrimSpace(sha256Hex))
	if out, ok := patchFrontmatterMapping(source, true, func(m *yaml.Node) {
		if val == "" {
			deleteYAMLMappingKey(m, "plan_snapshot")
		} else {
			setYAMLMappingScalar(m, "plan_snapshot", val, 0)
		}
	}); ok {
		return out
	}
	return source
}

// ClearExecutionDataForTemplate creates a clean date-free template copy from
// an experiment `.md` file by removing frontmatter date/status and clearing
// inline execution values (done flags, actuals, timer runs, table row readouts).
// ClearExecutionDataForTemplate removes all execution state (timers, readouts,
// checklists, observations, plan_snapshot, seal, and step statuses) to produce a clean template.
func ClearExecutionDataForTemplate(source, templateTitle string) (string, error) {
	return stripExecutionArtifacts(source, templateTitle, "", "", "", true)
}

// PrepareRepeatExperiment creates a clean, unpinned, planned repeat draft from an
// existing experiment while recording `repeat_of` provenance (ADR-0003 Hardening Gate #8).
func PrepareRepeatExperiment(source, newTitle, targetDateYMD, repeatOf string) (string, error) {
	return stripExecutionArtifacts(source, newTitle, targetDateYMD, "planned", repeatOf, false)
}

var (
	reCheckedTaskLine    = regexp.MustCompile(`^(\s*[-*]\s+)\[[xX]\](\s+)`)
	reStepStatusAttrWord = regexp.MustCompile(`\s+(?:done|status\s*=\s*(?:"[^"]*"|'[^']*'|[^\s}]+))`)
)

func stripExecutionArtifacts(source, newTitle, targetDateYMD, stage, repeatOf string, isTemplate bool) (string, error) {
	flat, err := FlattenEnvelopeToSingleSource(source)
	if err != nil {
		flat = source
	}
	doc, err := Parse(flat)
	if err != nil {
		return "", err
	}
	working := doc.Source
	for _, m := range doc.Modules {
		curDoc, pErr := Parse(working)
		if pErr != nil {
			break
		}
		switch m.Kind {
		case "experiment":
			props := map[string]any{"scheduled_date": "", "status": "planned", "conclusion": "", "outcome": ""}
			if strings.TrimSpace(newTitle) != "" {
				props["title"] = strings.TrimSpace(newTitle)
			}
			if !isTemplate && strings.TrimSpace(targetDateYMD) != "" {
				props["scheduled_date"] = strings.TrimSpace(targetDateYMD)
			}
			if next, uErr := curDoc.UpdateModule(m.ID, props); uErr == nil {
				working = next
			}
		case "timer":
			if next, uErr := curDoc.UpdateModule(m.ID, map[string]any{
				"status":       nil,
				"started_at":   nil,
				"completed_at": nil,
				"elapsed_sec":  nil,
				"phase_index":  nil,
				"round_index":  nil,
			}); uErr == nil {
				working = next
			}
		case "data_table":
			if next, uErr := curDoc.UpdateModule(m.ID, map[string]any{"rows": []any{}}); uErr == nil {
				working = next
			}
		case "checklist":
			items := mapSlice(m.Data["items"])
			for ii, it := range items {
				delete(it, "done")
				delete(it, "note")
				items[ii] = it
			}
			if next, uErr := curDoc.UpdateModule(m.ID, map[string]any{"items": items}); uErr == nil {
				working = next
			}
		case "param_table":
			rows := mapSlice(m.Data["rows"])
			for ri, r := range rows {
				delete(r, "actual")
				delete(r, "note")
				rows[ri] = r
			}
			if next, uErr := curDoc.UpdateModule(m.ID, map[string]any{"rows": rows}); uErr == nil {
				working = next
			}
		case "step":
			blocks := mapSlice(m.Data["blocks"])
			changed := false
			for bi, bm := range blocks {
				switch textValue(bm, "kind") {
				case "checklist":
					items := mapSlice(bm["items"])
					for ii, it := range items {
						delete(it, "done")
						delete(it, "note")
						items[ii] = it
					}
					bm["items"] = items
					changed = true
				case "param_table":
					rows := mapSlice(bm["rows"])
					for ri, r := range rows {
						delete(r, "actual")
						delete(r, "note")
						rows[ri] = r
					}
					bm["rows"] = rows
					changed = true
				case "data_table":
					bm["rows"] = []any{}
					changed = true
				case "timer":
					delete(bm, "status")
					delete(bm, "started_at")
					delete(bm, "completed_at")
					delete(bm, "elapsed_sec")
					delete(bm, "phase_index")
					delete(bm, "round_index")
					changed = true
				}
				blocks[bi] = bm
			}
			if changed {
				if next, uErr := curDoc.UpdateModule(m.ID, map[string]any{"blocks": blocks}); uErr == nil {
					working = next
				}
			}
		}
	}

	// Strip Markdown execution state: checked boxes, step status/done attrs, and > [!obs]/[!dev] callouts.
	fm, fmEnd, hasFM := ScanFrontmatter(working)
	body := working
	if hasFM {
		body = working[fmEnd:]
	}
	body = stripBodyExecutionArtifacts(body)
	if hasFM {
		recombined := working[:fmEnd] + body
		if patched, ok := patchFrontmatterMapping(recombined, false, func(m *yaml.Node) {
			deleteYAMLMappingKey(m, "plan_snapshot")
			deleteYAMLMappingKey(m, "seal")
			if isTemplate {
				deleteYAMLMappingKey(m, "scheduled_date")
				deleteYAMLMappingKey(m, "date")
				deleteYAMLMappingKey(m, "stage")
				deleteYAMLMappingKey(m, "status")
			} else {
				if td := strings.TrimSpace(targetDateYMD); td != "" {
					if hasYAMLMappingKey(m, "date") && !hasYAMLMappingKey(m, "scheduled_date") {
						setYAMLMappingScalar(m, "date", td, 0)
					} else {
						setYAMLMappingScalar(m, "scheduled_date", td, yaml.DoubleQuotedStyle)
						deleteYAMLMappingKey(m, "date")
					}
				} else {
					deleteYAMLMappingKey(m, "scheduled_date")
					deleteYAMLMappingKey(m, "date")
				}
				if strings.TrimSpace(stage) != "" {
					setYAMLMappingScalar(m, "stage", strings.TrimSpace(stage), 0)
				} else {
					deleteYAMLMappingKey(m, "stage")
				}
				if ro := strings.TrimSpace(repeatOf); ro != "" {
					setYAMLMappingScalar(m, "repeat_of", ro, 0)
				}
			}
			if nt := strings.TrimSpace(newTitle); nt != "" {
				setYAMLMappingScalar(m, "title", nt, 0)
			}
		}); ok {
			working = patched
		} else {
			fm.PlanSnapshot = ""
			fm.Seal = nil
			if isTemplate {
				fm.ScheduledDate = ""
				fm.Stage = ""
			} else {
				fm.ScheduledDate = strings.TrimSpace(targetDateYMD)
				fm.Stage = stage
				if strings.TrimSpace(repeatOf) != "" {
					fm.RepeatOf = strings.TrimSpace(repeatOf)
				}
			}
			if strings.TrimSpace(newTitle) != "" {
				fm.Title = strings.TrimSpace(newTitle)
			}
			if fmBytes, err := yaml.Marshal(fm); err == nil {
				working = "---\n" + strings.TrimRight(string(fmBytes), "\r\n") + "\n---\n\n" + strings.TrimLeft(body, "\r\n")
			} else {
				working = body
			}
		}
	} else {
		working = body
	}
	return working, nil
}

func stripBodyExecutionArtifacts(body string) string {
	norm := strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	out := make([]string, 0, len(lines))
	inFence := false
	skipCallout := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			skipCallout = false
			out = append(out, line)
			continue
		}
		if inFence {
			out = append(out, line)
			continue
		}
		if skipCallout {
			if strings.HasPrefix(trimmed, ">") {
				continue
			}
			skipCallout = false
			if trimmed == "" {
				continue
			}
		}
		if reObsCalloutLine.MatchString(trimmed) {
			skipCallout = true
			continue
		}
		if reCheckedTaskLine.MatchString(line) {
			line = reCheckedTaskLine.ReplaceAllString(line, "${1}[ ]${2}")
		}
		if reStepOpenTagLine.MatchString(line) {
			if lt := strings.IndexByte(line, '<'); lt >= 0 {
				if gt := strings.LastIndexByte(line, '>'); gt > lt {
					tagBody := strings.TrimSpace(line[lt+1 : gt])
					if len(tagBody) >= 4 && strings.EqualFold(tagBody[:4], "step") {
						kvs := parseStepTagKVList(strings.TrimSpace(tagBody[4:]))
						kvs = upsertStepKV(kvs, nil, "status", "", false)
						kvs = upsertStepKV(kvs, []string{"started_at"}, "actual_at", "", false)
						kvs = upsertStepKV(kvs, nil, "completed_at", "", false)
						line = line[:lt] + formatStepTagKVList(kvs) + line[gt+1:]
					}
				}
			}
		}
		if strings.HasPrefix(trimmed, "#") && strings.Contains(line, "{") && strings.Contains(line, "}") {
			if lbrace := strings.LastIndex(line, "{"); lbrace >= 0 {
				if rbrace := strings.LastIndex(line, "}"); rbrace > lbrace {
					attr := line[lbrace+1 : rbrace]
					cleaned := reStepStatusAttrWord.ReplaceAllString(" "+attr, "")
					line = line[:lbrace+1] + strings.TrimSpace(cleaned) + line[rbrace:]
				}
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// FlattenEnvelopeToSingleSource folds any legacy ```asterlab-exec``` ledger and
// ````asterlab-record```` markdown section into the single authoritative `.md`
// module tree & document body, guaranteeing zero duplicated design copies.
func FlattenEnvelopeToSingleSource(raw string) (string, error) {
	env, err := ParseEnvelope(raw)
	if err != nil {
		return raw, err
	}
	if env.Execution == nil && env.Record == nil && (env.Frontmatter.Seal == nil) {
		return raw, nil
	}
	designSrc := strings.TrimSpace(env.DesignSource)
	if designSrc == "" {
		designSrc = raw
	}
	doc, err := Parse(designSrc)
	if err != nil {
		return raw, err
	}
	working := doc.Source
	if env.Execution != nil {
		for _, m := range doc.Modules {
			if m.Kind != "step" {
				continue
			}
			curDoc, pErr := Parse(working)
			if pErr != nil {
				break
			}
			var stepMod *Module
			for i := range curDoc.Modules {
				if curDoc.Modules[i].ID == m.ID {
					stepMod = &curDoc.Modules[i]
					break
				}
			}
			if stepMod == nil {
				continue
			}
			blocks := mapSlice(stepMod.Data["blocks"])
			changed := false
			for bi, bm := range blocks {
				bid := textValue(bm, "id")
				switch textValue(bm, "kind") {
				case "checklist":
					items := mapSlice(bm["items"])
					for ii, it := range items {
						cid := textValue(it, "id")
						if st := firstNonEmpty(env.Execution.Checks[m.ID+":"+cid], env.Execution.Checks[cid]); st == "checked" || st == "true" {
							it["done"] = true
							items[ii] = it
							changed = true
						}
					}
					if changed {
						bm["items"] = items
					}
				case "param_table":
					rows := mapSlice(bm["rows"])
					for ri, r := range rows {
						k := textValue(r, "key")
						if val, ok := env.Execution.ActualParams[m.ID+":"+bid+":"+k]; ok {
							r["actual"] = val
							rows[ri] = r
							changed = true
						} else if val, ok := env.Execution.ActualParams[k]; ok {
							r["actual"] = val
							rows[ri] = r
							changed = true
						}
					}
					if changed {
						bm["rows"] = rows
					}
				}
				blocks[bi] = bm
			}
			if changed {
				if next, uErr := curDoc.UpdateModule(m.ID, map[string]any{"blocks": blocks}); uErr == nil {
					working = next
				}
			}
		}
	}
	if env.Record != nil && strings.TrimSpace(env.Record.Markdown) != "" {
		working = strings.TrimRight(working, "\r\n") + "\n\n## 结果分析与实验结论\n\n" + strings.TrimSpace(env.Record.Markdown) + "\n"
	}
	fm := env.Frontmatter
	fm.Seal = nil
	if env.Execution != nil && fm.Stage == "" {
		fm.Stage = env.Execution.Status
	}
	fmBytes, mErr := yaml.Marshal(fm)
	if mErr != nil {
		return working, nil
	}
	return "---\n" + strings.TrimRight(string(fmBytes), "\r\n") + "\n---\n\n" + strings.TrimLeft(working, "\r\n"), nil
}

// UpdateStepBlockInSource merges props into a single inline block inside stepID.
func UpdateStepBlockInSource(source, stepID, blockID string, props map[string]any) (string, error) {
	doc, err := Parse(source)
	if err != nil {
		return "", err
	}
	for _, m := range doc.Modules {
		if m.Kind != "step" || m.ID != stepID {
			continue
		}
		var data map[string]any
		if err := yaml.Unmarshal([]byte(m.Body), &data); err != nil {
			return "", err
		}
		seq := rawAnySlice(data["blocks"])
		found := false
		for bi := range seq {
			bm, _ := seq[bi].(map[string]any)
			if textValue(bm, "id") == blockID {
				for k, pv := range props {
					if k != "id" && k != "kind" && k != "schema" {
						if pv == nil {
							delete(bm, k)
						} else {
							bm[k] = pv
						}
					}
				}
				seq[bi] = bm
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("block %q not found in step %q", blockID, stepID)
		}
		data["blocks"] = seq
		raw, err := yaml.Marshal(data)
		if err != nil {
			return "", err
		}
		next := doc.Source[:m.Start] + string(raw) + doc.Source[m.End:]
		if _, err := Parse(next); err != nil {
			return "", err
		}
		return next, nil
	}
	return "", fmt.Errorf("step %q not found", stepID)
}

// InsertStepBlockInSource inserts a block into stepID.blocks[] at index (clamped).
func InsertStepBlockInSource(source, stepID string, index int, block map[string]any) (string, error) {
	doc, err := Parse(source)
	if err != nil {
		return "", err
	}
	flat, _ := flattenModules(doc.Modules)
	used := make(map[string]bool, len(flat))
	for _, fm := range flat {
		used[fm.ID] = true
	}
	blkCopy := make(map[string]any, len(block))
	for k, v := range block {
		blkCopy[k] = v
	}
	if id, _ := blkCopy["id"].(string); strings.TrimSpace(id) == "" || used[id] {
		kind := textValue(blkCopy, "kind")
		if kind == "" {
			kind = "blk"
		}
		base := "blk-" + sanitizeIDFrag(kind)
		cand := base
		for n := 2; used[cand]; n++ {
			cand = fmt.Sprintf("%s-%d", base, n)
		}
		blkCopy["id"] = cand
	}
	if blkCopy["schema"] == nil {
		blkCopy["schema"] = 1
	}
	for _, m := range doc.Modules {
		if m.Kind != "step" || m.ID != stepID {
			continue
		}
		var data map[string]any
		if err := yaml.Unmarshal([]byte(m.Body), &data); err != nil {
			return "", err
		}
		seq := rawAnySlice(data["blocks"])
		if index < 0 || index > len(seq) {
			index = len(seq)
		}
		nextSeq := make([]any, 0, len(seq)+1)
		nextSeq = append(nextSeq, seq[:index]...)
		nextSeq = append(nextSeq, blkCopy)
		nextSeq = append(nextSeq, seq[index:]...)
		data["blocks"] = nextSeq
		raw, err := yaml.Marshal(data)
		if err != nil {
			return "", err
		}
		next := doc.Source[:m.Start] + string(raw) + doc.Source[m.End:]
		if _, err := Parse(next); err != nil {
			return "", err
		}
		return next, nil
	}
	return "", fmt.Errorf("step %q not found", stepID)
}

// RemoveStepBlockInSource removes blockID from stepID.blocks[].
func RemoveStepBlockInSource(source, stepID, blockID string) (string, error) {
	doc, err := Parse(source)
	if err != nil {
		return "", err
	}
	for _, m := range doc.Modules {
		if m.Kind != "step" || m.ID != stepID {
			continue
		}
		var data map[string]any
		if err := yaml.Unmarshal([]byte(m.Body), &data); err != nil {
			return "", err
		}
		seq := rawAnySlice(data["blocks"])
		nextSeq := make([]any, 0, len(seq))
		for _, rawBlk := range seq {
			bm, _ := rawBlk.(map[string]any)
			if textValue(bm, "id") == blockID {
				continue
			}
			nextSeq = append(nextSeq, rawBlk)
		}
		data["blocks"] = nextSeq
		raw, err := yaml.Marshal(data)
		if err != nil {
			return "", err
		}
		next := doc.Source[:m.Start] + string(raw) + doc.Source[m.End:]
		if _, err := Parse(next); err != nil {
			return "", err
		}
		return next, nil
	}
	return "", fmt.Errorf("step %q not found", stepID)
}

// MoveStepBlockInSource moves blockID up or down within stepID.blocks[].
func MoveStepBlockInSource(source, stepID, blockID, direction string) (string, error) {
	doc, err := Parse(source)
	if err != nil {
		return "", err
	}
	for _, m := range doc.Modules {
		if m.Kind != "step" || m.ID != stepID {
			continue
		}
		var data map[string]any
		if err := yaml.Unmarshal([]byte(m.Body), &data); err != nil {
			return "", err
		}
		seq := rawAnySlice(data["blocks"])
		idx := -1
		for i, rawBlk := range seq {
			bm, _ := rawBlk.(map[string]any)
			if textValue(bm, "id") == blockID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return "", fmt.Errorf("block %q not found in step %q", blockID, stepID)
		}
		target := idx + 1
		if strings.EqualFold(direction, "up") {
			target = idx - 1
		}
		if target < 0 || target >= len(seq) {
			return source, nil
		}
		seq[idx], seq[target] = seq[target], seq[idx]
		data["blocks"] = seq
		raw, err := yaml.Marshal(data)
		if err != nil {
			return "", err
		}
		next := doc.Source[:m.Start] + string(raw) + doc.Source[m.End:]
		if _, err := Parse(next); err != nil {
			return "", err
		}
		return next, nil
	}
	return "", fmt.Errorf("step %q not found", stepID)
}

// DuplicateStepBlockInSource clones blockID immediately below itself with a fresh ID.
func DuplicateStepBlockInSource(source, stepID, blockID string) (string, error) {
	doc, err := Parse(source)
	if err != nil {
		return "", err
	}
	for _, m := range doc.Modules {
		if m.Kind != "step" || m.ID != stepID {
			continue
		}
		seq := rawAnySlice(m.Data["blocks"])
		for idx, rawBlk := range seq {
			bm, _ := rawBlk.(map[string]any)
			if textValue(bm, "id") == blockID {
				clone := cloneAnyMap(bm)
				delete(clone, "id")
				return InsertStepBlockInSource(source, stepID, idx+1, clone)
			}
		}
	}
	return "", fmt.Errorf("block %q not found in step %q", blockID, stepID)
}

// AddStepInSource appends a new executable step module and wires workflow.steps if present.
func AddStepInSource(source, title string) (nextSource, stepID string, err error) {
	doc, err := Parse(source)
	if err != nil {
		return "", "", err
	}
	used := map[string]bool{}
	stepCount := 0
	var wf *Module
	for i := range doc.Modules {
		used[doc.Modules[i].ID] = true
		if doc.Modules[i].Kind == "step" {
			stepCount++
		}
		if doc.Modules[i].Kind == "workflow" && wf == nil {
			wf = &doc.Modules[i]
		}
	}
	n := stepCount + 1
	stepID = fmt.Sprintf("step-%02d", n)
	for used[stepID] {
		n++
		stepID = fmt.Sprintf("step-%02d", n)
	}
	if strings.TrimSpace(title) == "" {
		title = fmt.Sprintf("%02d 新实验步骤", stepCount+1)
	}
	mod := map[string]any{
		"kind":      "step",
		"id":        stepID,
		"schema":    1,
		"execution": "executable",
		"title":     strings.TrimSpace(title),
		"blocks":    []any{},
	}
	raw, err := yaml.Marshal(mod)
	if err != nil {
		return "", "", err
	}
	fence := "\n```asterlab\n" + string(raw) + "```\n"
	insertPos := len(doc.Source)
	if wf != nil {
		if idx := strings.LastIndex(doc.Source[:wf.Start], "```asterlab"); idx >= 0 {
			insertPos = idx
		}
	}
	nextSrc := doc.Source[:insertPos] + fence + doc.Source[insertPos:]
	nextDoc, err := Parse(nextSrc)
	if err != nil {
		return "", "", err
	}
	if wf != nil {
		for _, m := range nextDoc.Modules {
			if m.ID == wf.ID {
				steps := append([]string{}, stringList(m.Data, "steps")...)
				steps = append(steps, stepID)
				if updated, uErr := nextDoc.UpdateModule(wf.ID, map[string]any{"steps": steps}); uErr == nil {
					nextSrc = updated
				}
				break
			}
		}
	}
	return nextSrc, stepID, nil
}

// MoveStepInSource moves stepID by delta (-1 up, +1 down) in workflow/document order.
func MoveStepInSource(source, stepID string, delta int) (string, error) {
	doc, err := Parse(source)
	if err != nil {
		return "", err
	}
	for _, m := range doc.Modules {
		if m.Kind == "workflow" {
			steps := append([]string{}, stringList(m.Data, "steps")...)
			idx := -1
			for i, sid := range steps {
				if sid == stepID {
					idx = i
					break
				}
			}
			if idx < 0 {
				continue
			}
			target := idx + delta
			if target < 0 || target >= len(steps) {
				return source, nil
			}
			steps[idx], steps[target] = steps[target], steps[idx]
			return doc.UpdateModule(m.ID, map[string]any{"steps": steps})
		}
	}
	return source, nil
}

// RemoveStepInSource removes a step fence and detaches it from workflow.steps.
func RemoveStepInSource(source, stepID string) (string, error) {
	doc, err := Parse(source)
	if err != nil {
		return "", err
	}
	working := doc.Source
	for _, m := range doc.Modules {
		if m.Kind == "workflow" {
			var filtered []string
			for _, sid := range stringList(m.Data, "steps") {
				if sid != stepID {
					filtered = append(filtered, sid)
				}
			}
			if len(filtered) > 0 {
				if next, uErr := doc.UpdateModule(m.ID, map[string]any{"steps": filtered}); uErr == nil {
					working = next
				}
			}
		}
	}
	doc, err = Parse(working)
	if err != nil {
		return "", err
	}
	for _, m := range doc.Modules {
		if m.Kind == "step" && m.ID == stepID {
			openIdx := strings.LastIndex(doc.Source[:m.Start], "```asterlab")
			closeIdx := strings.Index(doc.Source[m.End:], "```")
			if openIdx >= 0 && closeIdx >= 0 {
				endPos := m.End + closeIdx + 3
				if endPos < len(doc.Source) && doc.Source[endPos] == '\n' {
					endPos++
				}
				next := doc.Source[:openIdx] + doc.Source[endPos:]
				if _, pErr := Parse(next); pErr == nil {
					return next, nil
				}
			}
		}
	}
	return working, nil
}

func stripModuleMetaKeys(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k == "kind" || k == "id" || k == "schema" {
			continue
		}
		out[k] = v
	}
	return out
}

func cloneAnyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	raw, err := yaml.Marshal(src)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := yaml.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// EnsureUniqueBlockID generates a unique block ID inside doc for kind.
func EnsureUniqueBlockID(doc *Document, kind string) string {
	used := map[string]bool{}
	if doc != nil {
		flat, _ := flattenModules(doc.Modules)
		for _, m := range flat {
			used[m.ID] = true
		}
	}
	base := "blk-" + sanitizeIDFrag(kind)
	if base == "blk-" {
		base = "blk-item"
	}
	cand := base
	for n := 2; used[cand]; n++ {
		cand = fmt.Sprintf("%s-%d", base, n)
	}
	_ = time.Now()
	return cand
}

// ApplyTimerActionInSource executes start / pause / complete on either a top-level
// timer@1 module OR a nested step@1.blocks timer, locking the resolved `@param.*`
// duration/offset when first started so later parameter edits never mutate active runs.
func ApplyTimerActionInSource(source, stepID, timerID, action string, now time.Time) (string, error) {
	if strings.TrimSpace(timerID) == "" {
		return "", fmt.Errorf("missing timer id")
	}
	doc, err := Parse(source)
	if err != nil {
		return "", err
	}
	if now.IsZero() {
		now = time.Now()
	}

	var curData map[string]any
	var topLevelModID string
	for _, m := range doc.Modules {
		if m.Kind == "timer" && m.ID == timerID {
			curData = m.Data
			topLevelModID = m.ID
			break
		}
		if m.Kind == "step" && (stepID == "" || m.ID == stepID) {
			for _, bm := range mapSlice(m.Data["blocks"]) {
				if textValue(bm, "kind") == "timer" && textValue(bm, "id") == timerID {
					curData = bm
					if stepID == "" {
						stepID = m.ID
					}
					break
				}
			}
			if curData != nil {
				break
			}
		}
	}
	if curData == nil {
		return "", fmt.Errorf("timer %q not found", timerID)
	}

	nowRFC := now.UTC().Format(time.RFC3339)
	curStatus := strings.ToLower(strings.TrimSpace(textValue(curData, "status")))
	patch := map[string]any{}

	rawAction := strings.ToLower(strings.TrimSpace(action))
	if verb, rest, hasColon := strings.Cut(rawAction, ":"); hasColon && IsProportionalTimelineTimer(curData) {
		intervalID := strings.TrimSpace(rest)
		var manualActualMin *float64
		if idPart, valPart, hasVal := strings.Cut(rest, ":"); hasVal {
			intervalID = strings.TrimSpace(idPart)
			if f, fErr := strconv.ParseFloat(strings.TrimSpace(valPart), 64); fErr == nil && f >= 0 {
				manualActualMin = &f
			}
		}
		model := ParseProportionalTimelineFromTimer(curData, now)
		foundIdx := -1
		for i := range model.Intervals {
			if strings.EqualFold(model.Intervals[i].ID, intervalID) {
				foundIdx = i
				break
			}
		}
		if foundIdx < 0 {
			return "", fmt.Errorf("timer %q interval %q not found", timerID, intervalID)
		}
		iv := &model.Intervals[foundIdx]
		switch verb {
		case "start":
			iv.Status = "running"
			iv.StartedAt = nowRFC
			iv.CompletedAt = ""
		case "pause":
			if iv.Status == "running" {
				iv.AccumulatedSec = RecoverLiveElapsedSec(iv.Status, iv.StartedAt, iv.AccumulatedSec, now)
				iv.StartedAt = ""
				iv.Status = "paused"
			}
		case "complete":
			iv.AccumulatedSec = RecoverLiveElapsedSec(iv.Status, iv.StartedAt, iv.AccumulatedSec, now)
			iv.StartedAt = ""
			iv.CompletedAt = nowRFC
			iv.Status = "completed"
			if manualActualMin != nil {
				v := *manualActualMin
				iv.ActualMin = &v
			} else if iv.ActualMin == nil {
				v := float64(iv.AccumulatedSec) / 60.0
				if v <= 0 {
					v = iv.DurationMin
				}
				iv.ActualMin = &v
			}
		case "record_actual":
			if manualActualMin != nil {
				v := *manualActualMin
				iv.ActualMin = &v
				iv.Status = "completed"
				iv.CompletedAt = nowRFC
			}
		case "reset":
			iv.Status = "idle"
			iv.StartedAt = ""
			iv.CompletedAt = ""
			iv.AccumulatedSec = 0
			iv.ActualMin = nil
		default:
			return source, nil
		}
		serialized := SerializeProportionalTimelineToTimer(timerID, model.Title, model)
		patch = stripModuleMetaKeys(serialized)
		anyRunning, anyPaused, allCompleted := false, false, len(model.Intervals) > 0
		for _, item := range model.Intervals {
			switch item.Status {
			case "running":
				anyRunning = true
				allCompleted = false
			case "paused":
				anyPaused = true
				allCompleted = false
			case "completed":
			default:
				allCompleted = false
			}
		}
		switch {
		case anyRunning:
			patch["status"] = "running"
			patch["started_at"] = nowRFC
			patch["completed_at"] = nil
		case anyPaused:
			patch["status"] = "paused"
			patch["started_at"] = nil
		case allCompleted:
			patch["status"] = "completed"
			patch["completed_at"] = nowRFC
			patch["started_at"] = nil
		default:
			patch["status"] = "idle"
			patch["started_at"] = nil
			patch["completed_at"] = nil
		}
		if topLevelModID != "" {
			return doc.UpdateModule(topLevelModID, patch)
		}
		return UpdateStepBlockInSource(source, stepID, timerID, patch)
	}

	switch rawAction {
	case "start":
		if curStatus == "" || curStatus == "idle" {
			handsOn, span, _, pRef, _ := resolveTimerBudget(doc, curData)
			if pRef != "" {
				mode := strings.ToLower(strings.TrimSpace(textValue(curData, "mode")))
				if mode == "window" && span > 0 {
					patch["offset"] = map[string]any{"value": span, "unit": "s", "ref": pRef}
				} else if handsOn > 0 {
					patch["duration"] = map[string]any{"value": handsOn, "unit": "s", "ref": pRef}
				}
			}
		}
		patch["status"] = "running"
		patch["started_at"] = nowRFC
	case "pause":
		elapsed := int(numOrZero(curData["elapsed_sec"]))
		if sa := textValue(curData, "started_at"); sa != "" {
			if started, pErr := time.Parse(time.RFC3339, sa); pErr == nil {
				delta := int(now.Sub(started).Seconds())
				if delta > 0 {
					elapsed += delta
				}
			}
		}
		patch["status"] = "paused"
		patch["elapsed_sec"] = elapsed
	case "complete":
		elapsed := int(numOrZero(curData["elapsed_sec"]))
		if curStatus == "running" {
			if sa := textValue(curData, "started_at"); sa != "" {
				if started, pErr := time.Parse(time.RFC3339, sa); pErr == nil {
					delta := int(now.Sub(started).Seconds())
					if delta > 0 {
						elapsed += delta
					}
				}
			}
			patch["elapsed_sec"] = elapsed
		}
		patch["status"] = "completed"
		patch["completed_at"] = nowRFC
	case "reset":
		patch["status"] = "idle"
		patch["started_at"] = nil
		patch["completed_at"] = nil
		patch["elapsed_sec"] = 0
	default:
		return source, nil
	}

	if topLevelModID != "" {
		return doc.UpdateModule(topLevelModID, patch)
	}
	return UpdateStepBlockInSource(source, stepID, timerID, patch)
}
