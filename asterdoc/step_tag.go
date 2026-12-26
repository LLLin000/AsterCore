package asterdoc

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// StepTagAttrs describes the canonical attribute set on a paired `<step ...>...</step>` block.
// All fields are optional; zero/empty values are omitted when formatting.
type StepTagAttrs struct {
	ID       string
	Day      *int
	Date     string
	At       string
	Duration string
	Mode     ActionKind
	Status   StepStatus
}

// StepTagAttrPatch specifies surgical attribute mutations for UpdateStepTagAttrsInSource.
// Untouched attributes (and every byte outside the opening tag) are preserved verbatim.
// When Set* is true and the corresponding value is empty/nil, that attribute is removed.
type StepTagAttrPatch struct {
	SetDay      bool
	Day         *int
	SetDate     bool
	Date        string
	SetAt       bool
	At          string
	SetDuration bool
	Duration    string
	SetMode     bool
	Mode        ActionKind
	SetStatus   bool
	Status      StepStatus
}

type stepTagKV struct {
	key    string
	val    string
	hasVal bool
}

type parsedStepOpenTag struct {
	ID            string
	Anchor        string
	DayOffset     *int
	DateYMD       string
	FixedTimeHHMM string
	RawAt         string
	Duration      string
	DurationMin   int
	HasDuration   bool
	Mode          ActionKind
	HasExplicitMode bool
	Status        StepStatus
	Optional      bool
	RelativeAfter string
	WindowSpec    string
	ActualAtRaw   string
	CompletedAtRaw string
	RawAttrs      []stepTagKV
}

var (
	reStepSingleLine   = regexp.MustCompile(`(?i)^([ \t]*)<step(?:[ \t]+([^>\r\n]*?))?[ \t]*>(.*?)</step>[ \t]*$`)
	reStepOpenTagLine  = regexp.MustCompile(`(?i)^([ \t]*)<step(?:[ \t]+([^>\r\n]*?))?[ \t]*>[ \t]*$`)
	reStepCloseTagLine = regexp.MustCompile(`(?i)^[ \t]*</step>[ \t]*$`)
)

// ParseDurationString parses compact human-friendly durations such as
// "14d", "2h", "30m", "1.5h", "90min", "45s", "1h30m", "2d12h", or "1h 30m".
// Returns (0, false) for empty, non-positive, or malformed inputs.
func ParseDurationString(raw string) (time.Duration, bool) {
	s := strings.TrimSpace(strings.Trim(raw, `"'`))
	if s == "" {
		return 0, false
	}
	var total time.Duration
	tokens := 0
	i := 0
	n := len(s)
	for i < n {
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= n {
			break
		}
		numStart := i
		hasDot := false
		hasDigit := false
		for i < n {
			c := s[i]
			if c >= '0' && c <= '9' {
				hasDigit = true
				i++
			} else if c == '.' && !hasDot {
				hasDot = true
				i++
			} else {
				break
			}
		}
		if !hasDigit {
			return 0, false
		}
		val, err := strconv.ParseFloat(s[numStart:i], 64)
		if err != nil || val < 0 || math.IsNaN(val) || math.IsInf(val, 0) {
			return 0, false
		}
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		unitStart := i
		for i < n {
			if s[i] < 0x80 {
				c := s[i]
				if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
					i++
					continue
				}
				break
			}
			rr, sz := decodeRuneAt(s, i)
			if unicode.IsLetter(rr) {
				i += sz
				continue
			}
			break
		}
		unit := strings.ToLower(strings.TrimSpace(s[unitStart:i]))
		if unit == "" {
			return 0, false
		}
		var mult time.Duration
		switch unit {
		case "w", "wk", "wks", "week", "weeks", "周":
			mult = 7 * 24 * time.Hour
		case "d", "day", "days", "天":
			mult = 24 * time.Hour
		case "h", "hr", "hrs", "hour", "hours", "小时":
			mult = time.Hour
		case "m", "min", "mins", "minute", "minutes", "分", "分钟":
			mult = time.Minute
		case "s", "sec", "secs", "second", "seconds", "秒":
			mult = time.Second
		default:
			return 0, false
		}
		part := time.Duration(math.Round(val * float64(mult)))
		total += part
		tokens++
	}
	if tokens == 0 || total <= 0 {
		return 0, false
	}
	return total, true
}

func decodeRuneAt(s string, idx int) (rune, int) {
	for _, r := range s[idx:] {
		return r, len(string(r))
	}
	return 0, 1
}

// FormatDurationCompact formats a positive duration into a clean compact token
// (e.g. "14d", "2h", "30m", "1h30m", "45s"). Returns "" for d <= 0.
func FormatDurationCompact(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	totalSec := int64(math.Round(d.Seconds()))
	if totalSec <= 0 {
		return ""
	}
	if totalSec%86400 == 0 {
		return fmt.Sprintf("%dd", totalSec/86400)
	}
	if totalSec%3600 == 0 {
		return fmt.Sprintf("%dh", totalSec/3600)
	}
	if totalSec%60 == 0 {
		mins := totalSec / 60
		if mins < 60 {
			return fmt.Sprintf("%dm", mins)
		}
		h := mins / 60
		m := mins % 60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh%dm", h, m)
	}
	if totalSec < 60 {
		return fmt.Sprintf("%ds", totalSec)
	}
	var sb strings.Builder
	if h := totalSec / 3600; h > 0 {
		sb.WriteString(fmt.Sprintf("%dh", h))
		totalSec %= 3600
	}
	if m := totalSec / 60; m > 0 {
		sb.WriteString(fmt.Sprintf("%dm", m))
		totalSec %= 60
	}
	if totalSec > 0 {
		sb.WriteString(fmt.Sprintf("%ds", totalSec))
	}
	return sb.String()
}

// parseStepTagKVList lexes HTML-like attributes supporting double-quoted, single-quoted,
// bare values, and standalone boolean flags while preserving attribute order.
func parseStepTagKVList(raw string) []stepTagKV {
	var out []stepTagKV
	s := strings.TrimSpace(raw)
	i := 0
	n := len(s)
	for i < n {
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= n {
			break
		}
		kStart := i
		for i < n && s[i] != '=' && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		key := strings.TrimSpace(s[kStart:i])
		if key == "" {
			if i < n {
				i++
			}
			continue
		}
		// Skip spaces before potential '='
		j := i
		for j < n && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j >= n || s[j] != '=' {
			out = append(out, stepTagKV{key: key, hasVal: false})
			i = j
			continue
		}
		i = j + 1
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= n {
			out = append(out, stepTagKV{key: key, val: "", hasVal: true})
			break
		}
		var val string
		if s[i] == '"' || s[i] == '\'' {
			q := s[i]
			i++
			vStart := i
			for i < n && s[i] != q {
				i++
			}
			val = s[vStart:i]
			if i < n && s[i] == q {
				i++
			}
		} else {
			vStart := i
			for i < n && s[i] != ' ' && s[i] != '\t' {
				i++
			}
			val = s[vStart:i]
		}
		out = append(out, stepTagKV{key: key, val: val, hasVal: true})
	}
	return out
}

func normalizeStepTagStatus(raw string) StepStatus {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "todo", "pending", "planned":
		return StepPending
	case "in_progress", "doing", "running", "active":
		return StepInProgress
	case "done", "completed":
		return StepCompleted
	case "skipped":
		return StepSkipped
	default:
		return ""
	}
}

func normalizeStepTagMode(raw string) (ActionKind, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "wait", "incubate", "incubation", "passive":
		return ActionWait, true
	case "hands_on", "handson", "active", "manual":
		return ActionHandsOn, true
	default:
		return ActionUnspecified, false
	}
}

func parseStepTagDayInt(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	if len(s) > 1 && (s[0] == 'd' || s[0] == 'D') {
		s = s[1:]
	}
	d, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return d, true
}

func parseStepOpenAttrs(rawAttrStr string) parsedStepOpenTag {
	kvs := parseStepTagKVList(rawAttrStr)
	res := parsedStepOpenTag{
		Mode:     ActionHandsOn,
		Status:   StepPending,
		RawAttrs: kvs,
	}
	for _, kv := range kvs {
		lowK := strings.ToLower(strings.TrimSpace(kv.key))
		val := strings.TrimSpace(kv.val)
		if !kv.hasVal {
			switch lowK {
			case "optional":
				res.Optional = true
			case "wait", "incubate":
				res.Mode = ActionWait
				res.HasExplicitMode = true
			case "done", "completed":
				res.Status = StepCompleted
			case "in_progress":
				res.Status = StepInProgress
			case "skipped":
				res.Status = StepSkipped
			default:
				if strings.HasPrefix(kv.key, "#") && len(kv.key) > 1 {
					res.Anchor = strings.TrimSpace(kv.key[1:])
					if res.ID == "" {
						res.ID = res.Anchor
					}
				}
			}
			continue
		}
		switch lowK {
		case "id":
			cleaned := strings.TrimSpace(strings.TrimPrefix(val, "#"))
			if cleaned != "" {
				res.ID = cleaned
				if res.Anchor == "" {
					res.Anchor = cleaned
				}
			}
		case "anchor":
			cleaned := strings.TrimSpace(strings.TrimPrefix(val, "#"))
			if cleaned != "" {
				res.Anchor = cleaned
			}
		case "day", "day_offset", "d":
			if d, ok := parseStepTagDayInt(val); ok {
				dv := d
				res.DayOffset = &dv
			}
		case "date", "scheduled_date":
			if norm := NormalizeDateYMD(val); norm != "" {
				res.DateYMD = norm
			}
		case "at", "time", "time_of_day":
			res.RawAt = val
			if norm := NormalizeStartTimeHHMM(val); norm != "" {
				res.FixedTimeHHMM = norm
			}
		case "duration", "dur":
			if val != "" {
				res.Duration = val
				if dur, ok := ParseDurationString(val); ok {
					res.HasDuration = true
					mins := int(math.Round(dur.Minutes()))
					res.DurationMin = mins
				}
			}
		case "mode", "action":
			if ak, ok := normalizeStepTagMode(val); ok {
				res.Mode = ak
				res.HasExplicitMode = true
			}
		case "status":
			if st := normalizeStepTagStatus(val); st != "" {
				res.Status = st
			}
		case "after":
			res.RelativeAfter = val
		case "window":
			res.WindowSpec = val
		case "optional":
			res.Optional = strings.EqualFold(val, "true") || val == "1"
		case "actual_at", "started_at":
			res.ActualAtRaw = val
		case "completed_at":
			res.CompletedAtRaw = val
		}
	}
	return res
}

func formatStepTagKVList(kvs []stepTagKV) string {
	if len(kvs) == 0 {
		return "<step>"
	}
	var sb strings.Builder
	sb.WriteString("<step")
	for _, kv := range kvs {
		sb.WriteByte(' ')
		sb.WriteString(kv.key)
		if kv.hasVal {
			sb.WriteString(`="`)
			sb.WriteString(strings.ReplaceAll(kv.val, `"`, `'`))
			sb.WriteByte('"')
		}
	}
	sb.WriteByte('>')
	return sb.String()
}

func formatStepOpenTag(attrs StepTagAttrs) string {
	var kvs []stepTagKV
	if id := strings.TrimSpace(strings.TrimPrefix(attrs.ID, "#")); id != "" {
		kvs = append(kvs, stepTagKV{key: "id", val: id, hasVal: true})
	}
	if attrs.Day != nil {
		kvs = append(kvs, stepTagKV{key: "day", val: strconv.Itoa(*attrs.Day), hasVal: true})
	}
	if d := NormalizeDateYMD(attrs.Date); d != "" {
		kvs = append(kvs, stepTagKV{key: "date", val: d, hasVal: true})
	}
	if at := strings.TrimSpace(attrs.At); at != "" {
		if norm := NormalizeStartTimeHHMM(at); norm != "" {
			kvs = append(kvs, stepTagKV{key: "at", val: norm, hasVal: true})
		} else {
			kvs = append(kvs, stepTagKV{key: "at", val: at, hasVal: true})
		}
	}
	if dur := strings.TrimSpace(attrs.Duration); dur != "" {
		kvs = append(kvs, stepTagKV{key: "duration", val: dur, hasVal: true})
	}
	switch attrs.Mode {
	case ActionWait:
		kvs = append(kvs, stepTagKV{key: "mode", val: "wait", hasVal: true})
	case ActionHandsOn, ActionActive:
		kvs = append(kvs, stepTagKV{key: "mode", val: "hands_on", hasVal: true})
	}
	if rawStatus := strings.TrimSpace(string(attrs.Status)); rawStatus != "" {
		if strings.EqualFold(rawStatus, "todo") {
			kvs = append(kvs, stepTagKV{key: "status", val: "todo", hasVal: true})
		} else if norm := normalizeStepTagStatus(rawStatus); norm != "" {
			kvs = append(kvs, stepTagKV{key: "status", val: string(norm), hasVal: true})
		}
	}
	return formatStepTagKVList(kvs)
}

// FormatStepTagBlock renders one canonical paired `<step ...>...</step>` block
// containing a clean Markdown heading title and optional Markdown body.
func FormatStepTagBlock(title, body string, attrs StepTagAttrs) string {
	var sb strings.Builder
	sb.WriteString(formatStepOpenTag(attrs))
	sb.WriteByte('\n')

	cleanTitle := strings.TrimSpace(StripHeadingAsterComment(title))
	cleanBody := strings.Trim(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	if cleanTitle != "" {
		if rePlainHeadingLine.MatchString(cleanTitle) {
			sb.WriteString(cleanTitle)
		} else {
			sb.WriteString("### ")
			sb.WriteString(cleanTitle)
		}
		sb.WriteByte('\n')
		if cleanBody != "" {
			sb.WriteByte('\n')
			sb.WriteString(cleanBody)
			sb.WriteByte('\n')
		}
	} else if cleanBody != "" {
		sb.WriteString(cleanBody)
		sb.WriteByte('\n')
	}

	sb.WriteString("</step>")
	return sb.String()
}

func upsertStepKV(kvs []stepTagKV, aliases []string, canonKey, val string, keep bool) []stepTagKV {
	aliasSet := make(map[string]bool, len(aliases)+1)
	aliasSet[strings.ToLower(canonKey)] = true
	for _, a := range aliases {
		aliasSet[strings.ToLower(a)] = true
	}
	out := make([]stepTagKV, 0, len(kvs)+1)
	replaced := false
	for _, kv := range kvs {
		if aliasSet[strings.ToLower(strings.TrimSpace(kv.key))] {
			if keep && !replaced {
				out = append(out, stepTagKV{key: canonKey, val: val, hasVal: true})
				replaced = true
			}
			continue
		}
		out = append(out, kv)
	}
	if keep && !replaced {
		out = append(out, stepTagKV{key: canonKey, val: val, hasVal: true})
	}
	return out
}

// UpdateStepTagAttrsInSource surgically updates attributes on target stepID while
// preserving every untouched attribute and every untouched byte in source.
// Supports primary `<step ...>...</step>` blocks as well as legacy `#@` / `<!-- aster:step -->`
// and `kind: step` blocks gracefully.
func UpdateStepTagAttrsInSource(source, stepID string, patch StepTagAttrPatch) (string, error) {
	if strings.TrimSpace(stepID) == "" {
		return "", fmt.Errorf("stepID is required")
	}
	doc, _ := ParseResilient(source)
	tree := ParseStepTree(source, doc)
	var target *StepNode
	if tree != nil {
		target = tree.ByID[stepID]
	}
	if target == nil {
		return "", fmt.Errorf("step %q not found", stepID)
	}

	if target.IsStepTag {
		if target.OpenTagStart < 0 || target.OpenTagEnd > len(source) || target.OpenTagEnd <= target.OpenTagStart {
			return "", fmt.Errorf("invalid open tag range for step %q", stepID)
		}
		openText := source[target.OpenTagStart:target.OpenTagEnd]
		ltIdx := strings.IndexByte(openText, '<')
		gtIdx := strings.LastIndexByte(openText, '>')
		if ltIdx < 0 || gtIdx <= ltIdx {
			return "", fmt.Errorf("malformed <step> open tag for %q", stepID)
		}
		indent := openText[:ltIdx]
		trailing := openText[gtIdx+1:]
		tagBody := strings.TrimSpace(openText[ltIdx+1 : gtIdx])
		// Strip leading "step" keyword (case-insensitive)
		attrStr := ""
		if len(tagBody) >= 4 && strings.EqualFold(tagBody[:4], "step") {
			attrStr = strings.TrimSpace(tagBody[4:])
		}
		kvs := parseStepTagKVList(attrStr)

		if patch.SetDay {
			if patch.Day != nil {
				kvs = upsertStepKV(kvs, []string{"day_offset", "d"}, "day", strconv.Itoa(*patch.Day), true)
			} else {
				kvs = upsertStepKV(kvs, []string{"day_offset", "d"}, "day", "", false)
			}
		}
		if patch.SetDate {
			if norm := NormalizeDateYMD(patch.Date); norm != "" {
				kvs = upsertStepKV(kvs, []string{"scheduled_date"}, "date", norm, true)
			} else {
				kvs = upsertStepKV(kvs, []string{"scheduled_date"}, "date", "", false)
			}
		}
		if patch.SetAt {
			trimmed := strings.TrimSpace(patch.At)
			if trimmed == "" {
				kvs = upsertStepKV(kvs, []string{"time", "time_of_day"}, "at", "", false)
			} else if norm := NormalizeStartTimeHHMM(trimmed); norm != "" {
				kvs = upsertStepKV(kvs, []string{"time", "time_of_day"}, "at", norm, true)
			} else {
				kvs = upsertStepKV(kvs, []string{"time", "time_of_day"}, "at", trimmed, true)
			}
		}
		if patch.SetDuration {
			if dur := strings.TrimSpace(patch.Duration); dur != "" {
				kvs = upsertStepKV(kvs, []string{"dur"}, "duration", dur, true)
			} else {
				kvs = upsertStepKV(kvs, []string{"dur"}, "duration", "", false)
			}
		}
		if patch.SetMode {
			switch patch.Mode {
			case ActionWait:
				kvs = upsertStepKV(kvs, []string{"action"}, "mode", "wait", true)
			case ActionHandsOn, ActionActive:
				kvs = upsertStepKV(kvs, []string{"action"}, "mode", "hands_on", true)
			default:
				kvs = upsertStepKV(kvs, []string{"action"}, "mode", "", false)
			}
		}
		if patch.SetStatus {
			rawSt := strings.TrimSpace(string(patch.Status))
			if rawSt == "" {
				kvs = upsertStepKV(kvs, nil, "status", "", false)
			} else if strings.EqualFold(rawSt, "todo") {
				kvs = upsertStepKV(kvs, nil, "status", "todo", true)
			} else if norm := normalizeStepTagStatus(rawSt); norm != "" {
				if norm == StepPending {
					kvs = upsertStepKV(kvs, nil, "status", "", false)
				} else {
					kvs = upsertStepKV(kvs, nil, "status", string(norm), true)
				}
			}
		}

		nextOpen := indent + formatStepTagKVList(kvs) + trailing
		return source[:target.OpenTagStart] + nextOpen + source[target.OpenTagEnd:], nil
	}

	if target.SourceKind == "module" && doc != nil {
		props := map[string]any{}
		if patch.SetDay {
			if patch.Day != nil {
				props["day_offset"] = *patch.Day
			} else {
				props["day_offset"] = nil
			}
		}
		if patch.SetDate {
			if norm := NormalizeDateYMD(patch.Date); norm != "" {
				props["scheduled_date"] = norm
			} else {
				props["scheduled_date"] = nil
			}
		}
		if patch.SetAt {
			if norm := NormalizeStartTimeHHMM(patch.At); norm != "" {
				props["time_of_day"] = norm
			} else {
				props["time_of_day"] = nil
			}
		}
		if patch.SetMode {
			switch patch.Mode {
			case ActionWait:
				props["action"] = "wait"
			case ActionHandsOn, ActionActive:
				props["action"] = "hands_on"
			default:
				props["action"] = nil
			}
		}
		if patch.SetStatus {
			if norm := normalizeStepTagStatus(string(patch.Status)); norm != "" {
				props["status"] = string(norm)
			} else {
				props["status"] = nil
			}
		}
		if len(props) == 0 {
			return source, nil
		}
		return doc.UpdateModule(target.ID, props)
	}

	// Legacy `#@` or `<!-- aster:step ... -->` heading step
	if target.LineStart < 0 || target.LineEnd > len(source) || target.LineEnd <= target.LineStart {
		return "", fmt.Errorf("invalid heading range for step %q", stepID)
	}
	lineText := source[target.LineStart:target.LineEnd]
	hs, ok := ParseHeadingStepLine(lineText)
	if !ok {
		return "", fmt.Errorf("step %q cannot update attributes on non-explicit heading", stepID)
	}
	if patch.SetDay {
		hs.DayOffset = patch.Day
	}
	if patch.SetAt {
		hs.FixedTimeHHMM = NormalizeStartTimeHHMM(patch.At)
	}
	if patch.SetMode {
		switch patch.Mode {
		case ActionWait:
			hs.ActionKind = ActionWait
		case ActionHandsOn, ActionActive:
			hs.ActionKind = ActionActive
		default:
			hs.ActionKind = ActionUnspecified
		}
	}
	if patch.SetStatus {
		hs.Status = normalizeStepTagStatus(string(patch.Status))
	}
	return replaceLegacyHeadingStepLine(source, target.LineStart, target.LineEnd, hs), nil
}

func replaceLegacyHeadingStepLine(source string, lineStart, lineEnd int, hs ParsedHeadingStep) string {
	var tokens []string
	if hs.IsLegacy {
		if hs.Anchor != "" {
			tokens = append(tokens, "#"+hs.Anchor)
		}
	} else if hs.Anchor != "" {
		tokens = append(tokens, "id="+hs.Anchor)
	}
	if hs.Optional {
		tokens = append(tokens, "optional")
	}
	if hs.ActionKind != ActionUnspecified {
		tokens = append(tokens, "action="+string(hs.ActionKind))
	}
	if hs.FixedTimeHHMM != "" {
		tokens = append(tokens, "at="+hs.FixedTimeHHMM)
	}
	if hs.RelativeAfter != "" {
		tokens = append(tokens, "after="+hs.RelativeAfter)
	}
	if hs.WindowSpec != "" {
		tokens = append(tokens, "window="+hs.WindowSpec)
	}
	if hs.DayOffset != nil {
		tokens = append(tokens, fmt.Sprintf("day_offset=%d", *hs.DayOffset))
	}
	if hs.Status != "" && hs.Status != StepPending {
		tokens = append(tokens, "status="+string(hs.Status))
	}
	var updated string
	if hs.IsLegacy {
		updated = strings.Repeat("#", hs.Level) + "@ " + hs.Title
		if len(tokens) > 0 {
			updated += " {" + strings.Join(tokens, " ") + "}"
		}
	} else {
		if len(tokens) > 0 {
			updated = FormatStandardHeadingStep(hs.Level, hs.Title, tokens...)
		} else {
			updated = strings.Repeat("#", hs.Level) + " " + StripHeadingAsterComment(hs.Title) + " <!-- aster:step -->"
		}
	}
	return source[:lineStart] + updated + source[lineEnd:]
}

// WrapRangeAsStepInSource wraps source[startByte:endByte] inside a paired `<step ...>...</step>`
// block while preserving every byte outside [startByte, endByte) and every inner content byte.
func WrapRangeAsStepInSource(source string, startByte, endByte int, attrs StepTagAttrs) (string, error) {
	if startByte < 0 || endByte > len(source) || startByte > endByte {
		return "", fmt.Errorf("invalid byte range [%d:%d] for source length %d", startByte, endByte, len(source))
	}
	_, bodyStart, _ := ScanFrontmatter(source)
	if startByte < bodyStart {
		return "", fmt.Errorf("cannot wrap frontmatter range [%d:%d] (body starts at %d)", startByte, endByte, bodyStart)
	}
	eol := "\n"
	if strings.Contains(source, "\r\n") {
		eol = "\r\n"
	}

	before := source[:startByte]
	inner := source[startByte:endByte]
	after := source[endByte:]

	// Preserve trailing newlines outside </step> so wrap -> unwrap round-trips byte-for-byte.
	contentEnd := len(inner)
	for contentEnd > 0 && (inner[contentEnd-1] == '\n' || inner[contentEnd-1] == '\r') {
		contentEnd--
	}
	content := inner[:contentEnd]
	trailingEOLs := inner[contentEnd:]

	openTag := formatStepOpenTag(attrs)
	var sb strings.Builder
	sb.WriteString(before)
	if before != "" && !strings.HasSuffix(before, "\n") {
		sb.WriteString(eol)
	}
	sb.WriteString(openTag)
	sb.WriteString(eol)
	if content != "" {
		sb.WriteString(content)
		sb.WriteString(eol)
	}
	sb.WriteString("</step>")
	if trailingEOLs != "" {
		sb.WriteString(trailingEOLs)
	} else if after != "" && !strings.HasPrefix(after, "\n") && !strings.HasPrefix(after, "\r\n") {
		sb.WriteString(eol)
	}
	sb.WriteString(after)
	return sb.String(), nil
}

// UnwrapStepInSource removes the `<step ...>` and `</step>` wrapper lines of stepID
// while preserving all inner Markdown content and all surrounding bytes verbatim.
func UnwrapStepInSource(source, stepID string) (string, error) {
	if strings.TrimSpace(stepID) == "" {
		return "", fmt.Errorf("stepID is required")
	}
	doc, _ := ParseResilient(source)
	tree := ParseStepTree(source, doc)
	var target *StepNode
	if tree != nil {
		target = tree.ByID[stepID]
	}
	if target == nil {
		return "", fmt.Errorf("step %q not found", stepID)
	}
	if target.IsStepTag {
		if target.OpenTagStart < 0 || target.CloseTagEnd > len(source) || target.OpenTagEnd > target.CloseTagStart {
			return "", fmt.Errorf("invalid <step> tag span for %q", stepID)
		}
		// Single-line `<step ...>content</step>`
		between := source[target.OpenTagEnd:target.CloseTagStart]
		if !strings.Contains(between, "\n") {
			return source[:target.OpenTagStart] + between + source[target.CloseTagEnd:], nil
		}
		openAfterEOL := target.OpenTagEnd
		if openAfterEOL < len(source) && source[openAfterEOL] == '\r' {
			openAfterEOL++
		}
		if openAfterEOL < len(source) && source[openAfterEOL] == '\n' {
			openAfterEOL++
		}
		closeBefore := target.CloseTagStart
		closeAfterEOL := target.CloseTagEnd
		hadCloseEOL := false
		if closeAfterEOL < len(source) && source[closeAfterEOL] == '\r' {
			closeAfterEOL++
			hadCloseEOL = true
		}
		if closeAfterEOL < len(source) && source[closeAfterEOL] == '\n' {
			closeAfterEOL++
			hadCloseEOL = true
		}
		// If </step> sat at EOF without trailing newline, also strip the newline we placed right before </step>.
		if !hadCloseEOL && closeBefore > openAfterEOL {
			if source[closeBefore-1] == '\n' {
				closeBefore--
				if closeBefore > openAfterEOL && source[closeBefore-1] == '\r' {
					closeBefore--
				}
			}
		}
		return source[:target.OpenTagStart] + source[openAfterEOL:closeBefore] + source[closeAfterEOL:], nil
	}

	// Graceful fallback for legacy heading steps (`<!-- aster:step -->` or `#@`)
	if target.SourceKind == "heading" && target.LineStart >= 0 && target.LineEnd <= len(source) && target.LineEnd > target.LineStart {
		rawLine := source[target.LineStart:target.LineEnd]
		if reHeadingStepPrefix.MatchString(rawLine) {
			hs, ok := ParseHeadingStepLine(rawLine)
			if ok {
				plain := strings.Repeat("#", hs.Level) + " " + hs.Title
				return source[:target.LineStart] + plain + source[target.LineEnd:], nil
			}
		}
		return ToggleHeadingRoleCommentInSource(source, target.LineStart, false)
	}
	return "", fmt.Errorf("step %q cannot be unwrapped (sourceKind=%s)", stepID, target.SourceKind)
}

// AppendStepBlockInSource appends a new paired `<step ...>...</step>` block cleanly
// to the end of the document (or before legacy envelope exec/record tail if present).
func AppendStepBlockInSource(source, title, body string, attrs StepTagAttrs) (string, error) {
	blk := FormatStepTagBlock(title, body, attrs)
	if strings.TrimSpace(source) == "" {
		return blk + "\n", nil
	}
	if env, err := ParseEnvelope(source); err == nil && env != nil && (env.Execution != nil || env.Record != nil) && env.DesignEnd > 0 && env.DesignEnd < len(source) {
		head := strings.TrimRight(source[:env.DesignEnd], "\r\n")
		tail := strings.TrimLeft(source[env.DesignEnd:], "\r\n")
		return head + "\n\n" + blk + "\n\n" + tail, nil
	}
	trimmed := strings.TrimRight(source, "\r\n")
	return trimmed + "\n\n" + blk + "\n", nil
}
