package asterdoc

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// StepItem represents one ordered entry inside a step's content flow:
// either a plain Markdown list action (`- ...` / `1. ...` / `- [ ] ...`)
// or an embedded scientific module (`calculator`, `timer`, `plate`, etc.).
type StepItem struct {
	Kind        string `json:"kind"` // "action" | "module"
	Text        string `json:"text,omitempty"`
	ModuleID    string `json:"moduleId,omitempty"`
	ModuleKind  string `json:"moduleKind,omitempty"`
	Ordered     bool   `json:"ordered,omitempty"`
	HasCheckbox bool   `json:"hasCheckbox,omitempty"`
	Checked     bool   `json:"checked,omitempty"`
	Line        int    `json:"line"`
	ByteOffset  int    `json:"byteOffset"`
}

// ActionKind classifies whether a step requires hands-on action or is a passive wait.
type ActionKind string

const (
	ActionUnspecified ActionKind = ""
	ActionActive      ActionKind = "active"
	ActionHandsOn     ActionKind = "hands_on"
	ActionWait        ActionKind = "wait"
)

// TimeConstraintKind classifies how a step's schedule time is constrained.
type TimeConstraintKind string

const (
	TimeUnscheduled TimeConstraintKind = "unscheduled"
	TimeFixed       TimeConstraintKind = "fixed"
	TimeRelative    TimeConstraintKind = "relative"
	TimeWindow      TimeConstraintKind = "window"
)

// StepStatus expresses explicit researcher-level completion state independent of checklist/timer.
type StepStatus string

const (
	StepPending    StepStatus = "pending"
	StepInProgress StepStatus = "in_progress"
	StepCompleted  StepStatus = "completed"
	StepSkipped    StepStatus = "skipped"
)

// StepNode represents one unified executable step in a `.md` document,
// derived from the primary paired `<step ...>...</step>` syntax, or legacy explicit
// `#@` / `<!-- aster:step -->` headings and fenced `step@1` YAML modules.
type StepNode struct {
	ID             string      `json:"id"`
	Anchor         string      `json:"anchor,omitempty"`
	Title          string      `json:"title"`
	Number         string      `json:"number"` // Hierarchical display number: "1", "1.1", "2"
	Level          int         `json:"level"`  // Step syntax depth (1 for `<step>`/`#@`, 2 for `##@`, etc.)
	Depth          int         `json:"depth"`  // 0 = root mainline step, 1 = child substep, ...
	ParentID       string      `json:"parentId,omitempty"`
	SourceKind     string      `json:"sourceKind"`              // "step_tag" | "heading" | "module"
	HeadingSyntax  string      `json:"headingSyntax,omitempty"` // "step_tag" | "legacy" | "comment"
	RoleProb       float64     `json:"roleProb,omitempty"`
	IsStepTag      bool        `json:"isStepTag,omitempty"`
	OpenTagStart   int         `json:"openTagStart,omitempty"`
	OpenTagEnd     int         `json:"openTagEnd,omitempty"`
	CloseTagStart  int         `json:"closeTagStart,omitempty"`
	CloseTagEnd    int         `json:"closeTagEnd,omitempty"`
	DateYMD            string                `json:"dateYMD,omitempty"`
	Duration           string                `json:"duration,omitempty"`
	DurationMin        int                   `json:"durationMin,omitempty"`
	DurationSec        int                   `json:"durationSec,omitempty"`
	HasDuration        bool                  `json:"hasDuration,omitempty"`
	ExplicitDuration   bool                  `json:"explicitDuration,omitempty"`
	ExplicitMode       bool                  `json:"explicitMode,omitempty"`
	DurationInferred   bool                  `json:"durationInferred,omitempty"`
	ModeInferred       bool                  `json:"modeInferred,omitempty"`
	InferredHandsOnSec int                   `json:"inferredHandsOnSec,omitempty"`
	InferredWaitSec    int                   `json:"inferredWaitSec,omitempty"`
	InferredOvernight  bool                  `json:"inferredOvernight,omitempty"`
	InferredFollowup   string                `json:"inferredFollowup,omitempty"`
	InferredSegments   []InferredTimeSegment `json:"inferredSegments,omitempty"`
	Mode               ActionKind            `json:"mode,omitempty"`
	DayInherited       bool                  `json:"dayInherited,omitempty"`
	Optional           bool                  `json:"optional,omitempty"`
	ActionKind         ActionKind            `json:"actionKind,omitempty"`
	Status             StepStatus            `json:"status,omitempty"`
	FixedTimeHHMM      string                `json:"fixedTimeHHMM,omitempty"`
	RelativeAfter      string                `json:"relativeAfter,omitempty"`
	WindowSpec         string                `json:"windowSpec,omitempty"`
	DayOffset          *int                  `json:"dayOffset,omitempty"`
	Line               int                   `json:"line"`      // 1-based line number
	LineStart          int                   `json:"lineStart"` // Exact byte start of tag/heading/fence
	LineEnd            int                   `json:"lineEnd"`   // Exact byte end of opening tag/heading line
	ScopeEnd           int                   `json:"scopeEnd"`  // Exact byte end of this step's owned scope
	OwnChecksDone      int                   `json:"ownChecksDone"`
	OwnChecksTotal     int                   `json:"ownChecksTotal"`
	ChecksDone         int                   `json:"checksDone"`  // Own + rolled-up descendants
	ChecksTotal        int                   `json:"checksTotal"` // Own + rolled-up descendants
	RunningTimers      int                   `json:"runningTimers"`
	OwnedModuleIDs     []string              `json:"ownedModuleIds,omitempty"`
	Items              []StepItem            `json:"items,omitempty"`
	Children           []*StepNode           `json:"children,omitempty"`
}

// StepTree is the parsed hierarchical step projection for a `.md` document.
type StepTree struct {
	Roots       []*StepNode          `json:"roots"`
	Flat        []*StepNode          `json:"flat"`
	ByID        map[string]*StepNode `json:"-"`
	ByLineStart map[int]*StepNode    `json:"-"`
}

// OutlineNode represents one row in the unified Document Outline, seamlessly combining
// plain Markdown section headings (`## 1.1 实验目的`, `## 1.3 实验步骤`, `## 2. 实验讨论`)
// and orthogonal workflow steps (`#@ 主步骤`, `##@ 子步骤`) in exact document order.
type OutlineNode struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	IsStep        bool   `json:"isStep"`
	Number        string `json:"number,omitempty"` // "1", "1.1" for steps; "" for plain headings
	Depth         int    `json:"depth"`            // Nesting depth in the unified outline
	StepDepth     int    `json:"stepDepth"`        // Nesting depth inside step-only view (0 = main, 1 = sub)
	HeadingLevel  int    `json:"headingLevel"`     // 1..6 for plain headings
	Line          int    `json:"line"`
	LineStart     int    `json:"lineStart"`
	ActionCount   int    `json:"actionCount,omitempty"`
	ChecksDone    int    `json:"checksDone,omitempty"`
	ChecksTotal   int    `json:"checksTotal,omitempty"`
	RunningTimers int    `json:"runningTimers,omitempty"`
}

// ParsedHeadingStep holds the parsed tokens of a single `#@ 标题` / `##@ 子步骤` line.
type ParsedHeadingStep struct {
	Level         int
	PrefixEnd     int // byte offset right after `#@ ` (title start)
	TitleStart    int // byte offset where title begins
	TitleEnd      int // byte offset where title ends (before optional trailing `{...}`)
	Title         string
	Anchor        string
	Optional      bool
	ActionKind    ActionKind
	Status        StepStatus
	FixedTimeHHMM string
	RelativeAfter string
	WindowSpec    string
	DayOffset     *int
	AttrStart         int // byte offset of `{` (legacy) or `<!--` (standard) if present, else -1
	AttrEnd           int // byte offset after `}` or `-->` if present, else -1
	RawAttr           string
	CommentStart      int  // byte offset of inline `<!-- aster:step ... -->` if present, else -1
	CommentEnd        int  // byte offset after `-->` if present, else -1
	IsLegacy          bool // true for legacy `#@` / `##@` syntax
	IsExplicitSection bool // true for `<!-- aster:section -->`
}

var (
	reHeadingStepPrefix     = regexp.MustCompile(`^(#{1,6})@([ \t]+)`)
	rePlainHeadingLine      = regexp.MustCompile(`^(#{1,6})[ \t]+(.+)$`)
	reThematicBreakLine     = regexp.MustCompile(`^[ \t]*((?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	reTrailingStepAttr      = regexp.MustCompile(`[ \t]+\{([^}\r\n]+)\}[ \t]*$`)
	reTrailingAsterComment  = regexp.MustCompile(`[ \t]*<!--\s*aster:(step|section)(?:\s+([^>]*?))?\s*-->[ \t]*$`)
	reStandaloneAsterComm   = regexp.MustCompile(`^[ \t]*<!--\s*aster:(step|section)(?:\s+([^>]*?))?\s*-->[ \t]*$`)
	reStepTaskLine          = regexp.MustCompile(`^[ \t]*[-*+][ \t]+\[([ xX])\][ \t]*(.*)$`)
	reStepBulletLine        = regexp.MustCompile(`^[ \t]*[-*+][ \t]+(.+)$`)
	reStepOrderedLine         = regexp.MustCompile(`^[ \t]*\d+[.)][ \t]+(.+)$`)
	reLeadingStepKeyword      = regexp.MustCompile(`^(?:步骤[ \t]*[\d一二三四五六七八九十]+|(?i)step[ \t]*\d+)(?:[.、:：)）][ \t]*|[ \t]+)`)
	reLeadingStepChinese      = regexp.MustCompile(`^(?:[一二三四五六七八九十]+[、.：:][ \t]*|[（(][一二三四五六七八九十]+[）)][ \t]*)`)
	reLeadingUnitAfterNum     = regexp.MustCompile(`(?i)^(?:nm|um|μm|µm|mm|cm|m|ml|ul|μl|µl|l|mg|ug|μg|µg|ng|pg|g|kg|min|mins|h|hr|hrs|s|sec|secs|d|days?|wk|wks|°c|℃|%|rpm|xg|×g|v|ma|w|hz|khz|pa|kpa|mpa|kda|bp|kb|mm|um|μm|µm|nm|pm|mol|mmol|umol|μmol|µmol|au|od|cfu|pfu|iu|u|x|×)(?:[\s/·,，。()（）\-]|$)|^(?:小时|分钟|分|秒|天|日|周|月|年|微升|毫升|升|微克|毫克|克|千克|摄氏度|度|次|倍|孔|组|皿|管|只|株|代)`)
)

// ParseHeadingMetaComment locates a trailing `<!-- aster:step ... -->` or
// `<!-- aster:section -->` HTML metadata comment on a single heading line.
// rawStart..rawEnd span from the start of leading whitespace before `<!--` to
// the end of the line (including trailing whitespace).
func ParseHeadingMetaComment(line string) (rawStart, rawEnd int, isStep, isSection bool, attrs string) {
	m := reTrailingAsterComment.FindStringSubmatchIndex(line)
	if m == nil {
		return -1, -1, false, false, ""
	}
	kind := strings.ToLower(line[m[2]:m[3]])
	if m[4] >= 0 && m[5] > m[4] {
		attrs = strings.TrimSpace(line[m[4]:m[5]])
	}
	if kind == "step" {
		return m[0], m[1], true, false, attrs
	}
	if kind == "section" {
		return m[0], m[1], false, true, attrs
	}
	return -1, -1, false, false, ""
}

// ParseStandaloneAsterComment reports whether a line contains only an
// `<!-- aster:step ... -->` or `<!-- aster:section -->` comment.
func ParseStandaloneAsterComment(line string) (isStep, isSection bool, attrs string) {
	m := reStandaloneAsterComm.FindStringSubmatchIndex(line)
	if m == nil {
		return false, false, ""
	}
	kind := strings.ToLower(line[m[2]:m[3]])
	if m[4] >= 0 && m[5] > m[4] {
		attrs = strings.TrimSpace(line[m[4]:m[5]])
	}
	if kind == "step" {
		return true, false, attrs
	}
	if kind == "section" {
		return false, true, attrs
	}
	return false, false, ""
}

// StripHeadingAsterComment removes any trailing `<!-- aster:step ... -->` or
// `<!-- aster:section -->` comment from a heading line for clean display.
func StripHeadingAsterComment(line string) string {
	rawStart, _, isStep, isSection, _ := ParseHeadingMetaComment(line)
	if (!isStep && !isSection) || rawStart < 0 {
		return strings.TrimSpace(line)
	}
	return strings.TrimSpace(line[:rawStart])
}

func applyStepAttrTokens(out *ParsedHeadingStep, attrContent string) {
	for _, tok := range strings.Fields(attrContent) {
		low := strings.ToLower(strings.TrimSpace(tok))
		switch {
		case strings.HasPrefix(tok, "#") && len(tok) > 1:
			out.Anchor = strings.TrimSpace(tok[1:])
		case strings.HasPrefix(low, "id="):
			idVal := strings.TrimSpace(strings.TrimPrefix(tok[3:], "#"))
			if idVal != "" {
				out.Anchor = idVal
			}
		case low == "optional":
			out.Optional = true
		case low == "done" || low == "completed" || low == "status=completed":
			out.Status = StepCompleted
		case low == "in_progress" || low == "status=in_progress":
			out.Status = StepInProgress
		case low == "skipped" || low == "status=skipped":
			out.Status = StepSkipped
		case low == "status=pending":
			out.Status = StepPending
		case low == "wait" || low == "action=wait":
			out.ActionKind = ActionWait
		case low == "action=active" || low == "action=hands_on":
			out.ActionKind = ActionActive
		case strings.HasPrefix(low, "at="):
			out.FixedTimeHHMM = NormalizeStartTimeHHMM(strings.TrimSpace(tok[3:]))
		case strings.HasPrefix(low, "after="):
			out.RelativeAfter = strings.TrimSpace(tok[6:])
		case strings.HasPrefix(low, "window="):
			out.WindowSpec = strings.TrimSpace(tok[7:])
		case strings.HasPrefix(low, "day="), strings.HasPrefix(low, "day_offset="), strings.HasPrefix(low, "d="):
			if eq := strings.IndexByte(tok, '='); eq > 0 {
				if d, err := strconv.Atoi(strings.TrimSpace(tok[eq+1:])); err == nil && d >= 0 {
					dv := d
					out.DayOffset = &dv
				}
			}
		}
	}
}

// LeadingStepNumberPrefixLen returns the byte length of a redundant leading
// numeric or Chinese numbering prefix such as "1. ", "1、", "1) ", "1）", "2.1 ",
// "01 ", "一、", "Step 1:", or "步骤 1：" at the start of a step title.
// Scientific quantities and clock times ("48 h 成熟生物膜", "24 小时孵育",
// "37°C 孵育", "5% 脱脂奶粉", "100 mL PBS", "0.5 mL 裂解液", "09:00 接种")
// are NEVER treated as step ordinals, and the full title is preserved if
// stripping would leave it empty.
func LeadingStepNumberPrefixLen(title string) int {
	if title == "" {
		return 0
	}
	hasRemainder := func(end int) bool {
		return end > 0 && end < len(title) && strings.TrimSpace(title[end:]) != ""
	}
	skipSpaces := func(idx int) int {
		for idx < len(title) && (title[idx] == ' ' || title[idx] == '\t') {
			idx++
		}
		return idx
	}

	// 1. Explicit keyword ordinals: "Step 1: ...", "步骤 1：...", "步骤一、..."
	if loc := reLeadingStepKeyword.FindStringIndex(title); loc != nil && loc[0] == 0 && hasRemainder(loc[1]) {
		return loc[1]
	}

	// 2. Chinese numeral ordinals: "一、...", "二. ...", "（一）..."
	if loc := reLeadingStepChinese.FindStringIndex(title); loc != nil && loc[0] == 0 && hasRemainder(loc[1]) {
		return loc[1]
	}

	// 3. Arabic numeral ordinals starting at byte 0.
	if title[0] < '0' || title[0] > '9' {
		return 0
	}
	seg0End := 0
	for seg0End < len(title) && title[seg0End] >= '0' && title[seg0End] <= '9' {
		seg0End++
	}
	seg0 := title[:seg0End]

	// Scan optional multi-level dotted segments (e.g. "2.1", "1.2.3").
	numEnd := seg0End
	dotCount := 0
	for numEnd < len(title) && title[numEnd] == '.' {
		dStart := numEnd + 1
		dEnd := dStart
		for dEnd < len(title) && title[dEnd] >= '0' && title[dEnd] <= '9' {
			dEnd++
		}
		if dEnd == dStart {
			break
		}
		numEnd = dEnd
		dotCount++
	}

	seg0AllZero := true
	for i := 0; i < len(seg0); i++ {
		if seg0[i] != '0' {
			seg0AllZero = false
			break
		}
	}
	if seg0AllZero {
		// Reject "0. ...", "0.5 mL ...", "00 ..." (steps are 1-based).
		return 0
	}

	rest := title[numEnd:]
	if rest == "" {
		return 0
	}

	// Match explicit trailing ordinal punctuation after single or multi-level numbers:
	// '.', '、', ')', '）', ':', '：'
	matchPunct := func() (int, bool) {
		switch {
		case rest[0] == '.':
			// Require whitespace or non-ASCII (e.g. "1. 常规步骤", "1.常规步骤") so filenames like "1.csv" never match.
			afterDot := numEnd + 1
			if afterDot < len(title) && (title[afterDot] == ' ' || title[afterDot] == '\t' || title[afterDot] >= 0x80) {
				end := skipSpaces(afterDot)
				return end, hasRemainder(end)
			}
			return 0, false
		case strings.HasPrefix(rest, "、"):
			end := skipSpaces(numEnd + len("、"))
			return end, hasRemainder(end)
		case rest[0] == ')':
			end := skipSpaces(numEnd + 1)
			return end, hasRemainder(end)
		case strings.HasPrefix(rest, "）"):
			end := skipSpaces(numEnd + len("）"))
			return end, hasRemainder(end)
		case rest[0] == ':':
			// Reject clock times like "09:00 接种" where ':' is followed immediately by a digit.
			afterColon := numEnd + 1
			if afterColon < len(title) && title[afterColon] >= '0' && title[afterColon] <= '9' {
				return 0, false
			}
			end := skipSpaces(afterColon)
			return end, hasRemainder(end)
		case strings.HasPrefix(rest, "："):
			afterColon := numEnd + len("：")
			if afterColon < len(title) && title[afterColon] >= '0' && title[afterColon] <= '9' {
				return 0, false
			}
			end := skipSpaces(afterColon)
			return end, hasRemainder(end)
		}
		return 0, false
	}
	if end, ok := matchPunct(); ok {
		return end
	}

	// Multi-level dotted ordinal followed by whitespace (e.g. "2.1 子步骤", "1.2.3 详述"),
	// rejecting decimals followed by scientific units (e.g. "1.5 h 孵育", "2.5 mL PBS").
	if dotCount >= 1 && (rest[0] == ' ' || rest[0] == '\t') {
		end := skipSpaces(numEnd)
		if hasRemainder(end) && !reLeadingUnitAfterNum.MatchString(title[end:]) {
			return end
		}
		return 0
	}

	// Zero-padded 2-digit legacy step labels ("01 配制前驱液", "02-孵育", "01·洗膜"),
	// strictly rejecting non-zero-padded bare numbers ("48 h 成熟生物膜", "24 小时", "100 mL").
	if dotCount == 0 && len(seg0) == 2 && seg0[0] == '0' && seg0[1] >= '1' && seg0[1] <= '9' {
		var end int
		switch {
		case rest[0] == ' ' || rest[0] == '\t':
			end = skipSpaces(numEnd)
		case rest[0] == '-':
			end = skipSpaces(numEnd + 1)
		case strings.HasPrefix(rest, "·"):
			end = skipSpaces(numEnd + len("·"))
		case strings.HasPrefix(rest, "—"):
			end = skipSpaces(numEnd + len("—"))
		default:
			return 0
		}
		if hasRemainder(end) && !reLeadingUnitAfterNum.MatchString(title[end:]) {
			return end
		}
	}
	return 0
}

// StripLeadingStepNumber removes redundant numeric/Chinese prefixes like "1. ", "01 ", or "一、"
// for display in step pills and outlines without mutating document source.
func StripLeadingStepNumber(title string) string {
	n := LeadingStepNumberPrefixLen(title)
	if n <= 0 {
		return title
	}
	return strings.TrimSpace(title[n:])
}

// ParseHeadingStepLine parses one line of Markdown (without trailing newline) as an
// AsterML step header, supporting:
//   - Priority 1 (legacy): `#@ 主步骤`, `##@ 子步骤`
//   - Priority 2 (standard): `# / ## / ### 标题 <!-- aster:step ... -->`
//
// Returns ok=false for unannotated plain headings (`## 标题`), `<!-- aster:section -->`,
// tags (`#tag`), emails, or prose.
func ParseHeadingStepLine(line string) (ParsedHeadingStep, bool) {
	if m := reHeadingStepPrefix.FindStringSubmatchIndex(line); m != nil {
		level := m[3] - m[2]
		prefixEnd := m[1]
		rest := line[prefixEnd:]
		if strings.TrimSpace(rest) == "" {
			return ParsedHeadingStep{}, false
		}

		out := ParsedHeadingStep{
			Level:        level,
			PrefixEnd:    prefixEnd,
			TitleStart:   prefixEnd,
			TitleEnd:     len(line),
			AttrStart:    -1,
			AttrEnd:      -1,
			CommentStart: -1,
			CommentEnd:   -1,
			IsLegacy:     true,
		}

		if am := reTrailingStepAttr.FindStringSubmatchIndex(rest); am != nil {
			attrContent := strings.TrimSpace(rest[am[2]:am[3]])
			braceRel := strings.IndexByte(rest[am[0]:am[1]], '{')
			if braceRel >= 0 {
				out.AttrStart = prefixEnd + am[0] + braceRel
				out.AttrEnd = prefixEnd + am[1]
				out.RawAttr = strings.TrimSpace(line[out.AttrStart:out.AttrEnd])
			}
			out.TitleEnd = prefixEnd + am[0]
			out.Title = strings.TrimSpace(rest[:am[0]])
			applyStepAttrTokens(&out, attrContent)
		} else {
			out.Title = strings.TrimSpace(rest)
		}
		if out.Title == "" {
			return ParsedHeadingStep{}, false
		}
		return out, true
	}

	// Priority 2: standard heading (`#` .. `###`) with inline `<!-- aster:step ... -->`
	pm := rePlainHeadingLine.FindStringSubmatchIndex(line)
	if pm == nil {
		return ParsedHeadingStep{}, false
	}
	level := pm[3] - pm[2]
	if level < 1 || level > 3 {
		return ParsedHeadingStep{}, false
	}
	rawStart, _, isStep, _, attrs := ParseHeadingMetaComment(line)
	if !isStep || rawStart < pm[4] {
		return ParsedHeadingStep{}, false
	}
	commRel := strings.Index(line[rawStart:], "<!--")
	commStart := rawStart
	if commRel >= 0 {
		commStart = rawStart + commRel
	}
	commEnd := len(strings.TrimRight(line, " \t"))
	title := strings.TrimSpace(line[pm[4]:rawStart])
	if title == "" {
		return ParsedHeadingStep{}, false
	}
	out := ParsedHeadingStep{
		Level:        level,
		PrefixEnd:    pm[4],
		TitleStart:   pm[4],
		TitleEnd:     rawStart,
		Title:        title,
		AttrStart:    commStart,
		AttrEnd:      commEnd,
		RawAttr:      strings.TrimSpace(line[commStart:commEnd]),
		CommentStart: commStart,
		CommentEnd:   commEnd,
		IsLegacy:     false,
	}
	applyStepAttrTokens(&out, attrs)
	return out, true
}

// FormatHeadingStep formats a legacy `#@ 标题` (level=1) or `##@ 子步骤` (level=2) line.
func FormatHeadingStep(level int, title, anchor string) string {
	if level < 1 {
		level = 1
	}
	if level > 6 {
		level = 6
	}
	line := strings.Repeat("#", level) + "@ " + strings.TrimSpace(title)
	if a := strings.TrimSpace(strings.TrimPrefix(anchor, "#")); a != "" {
		line += " {#" + a + "}"
	}
	return line
}

// FormatStandardHeadingStep formats a 100% standard Markdown heading (`## 标题`).
// When no attrs are given, it emits pure `## 标题` with zero metadata clutter;
// when attrs are provided (e.g. `day_offset=1`, `at=09:00`, `id=s1`), it appends
// a standard invisible HTML comment `<!-- aster:step ... -->`.
func FormatStandardHeadingStep(level int, title string, attrs ...string) string {
	if level < 1 {
		level = 2
	}
	if level > 3 {
		level = 3
	}
	cleanTitle := StripHeadingAsterComment(title)
	line := strings.Repeat("#", level) + " " + cleanTitle
	var cleaned []string
	for _, a := range attrs {
		if t := strings.TrimSpace(a); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	if len(cleaned) > 0 {
		line += " <!-- aster:step " + strings.Join(cleaned, " ") + " -->"
	}
	return line
}

// FormatStandardHeadingSection formats a standard Markdown heading explicitly
// pinned as a narrative section so the classifier never promotes it to a step.
func FormatStandardHeadingSection(level int, title string) string {
	if level < 1 {
		level = 2
	}
	if level > 3 {
		level = 3
	}
	return strings.Repeat("#", level) + " " + StripHeadingAsterComment(title) + " <!-- aster:section -->"
}

// ToggleHeadingRoleCommentInSource promotes a plain Markdown heading section at lineStart
// into a paired `<step>...</step>` block (asStep=true), or unwraps a `<step>` block /
// strips legacy `<!-- aster:step -->` comments back to a plain heading (asStep=false).
func ToggleHeadingRoleCommentInSource(source string, lineStart int, asStep bool) (string, error) {
	if lineStart < 0 || lineStart >= len(source) {
		return source, fmt.Errorf("invalid lineStart %d", lineStart)
	}
	doc, _ := ParseResilient(source)
	tree := ParseStepTree(source, doc)

	// If lineStart is on or inside an explicit <step> block, handle directly.
	var stepTagOwner *StepNode
	if tree != nil {
		if sn := tree.ByLineStart[lineStart]; sn != nil && sn.IsStepTag {
			stepTagOwner = sn
		} else if ow := StepOwnerAtOffset(tree, lineStart); ow != nil && ow.IsStepTag {
			stepTagOwner = ow
		}
	}
	if stepTagOwner != nil {
		if !asStep {
			return UnwrapStepInSource(source, stepTagOwner.ID)
		}
		return source, nil
	}

	relEnd := strings.IndexByte(source[lineStart:], '\n')
	lineEnd := len(source)
	eol := ""
	if relEnd >= 0 {
		lineEnd = lineStart + relEnd
		if lineEnd > lineStart && source[lineEnd-1] == '\r' {
			lineEnd--
			eol = "\r\n"
		} else {
			eol = "\n"
		}
	}
	rawLine := source[lineStart:lineEnd]
	if reHeadingStepPrefix.MatchString(rawLine) {
		return source, fmt.Errorf("cannot toggle comment on legacy #@ heading")
	}
	pm := rePlainHeadingLine.FindStringSubmatchIndex(rawLine)
	if pm == nil {
		return source, fmt.Errorf("line is not a markdown heading")
	}
	level := pm[3] - pm[2]
	if level < 1 || level > 6 {
		return source, fmt.Errorf("invalid heading level %d", level)
	}
	rawStart, _, wasStep, wasSec, attrs := ParseHeadingMetaComment(rawLine)
	base := rawLine
	if (wasStep || wasSec) && rawStart >= 0 {
		base = strings.TrimRight(rawLine[:rawStart], " \t")
	}
	// Check if the immediately following line is a standalone aster comment.
	nextLineStart := lineEnd + len(eol)
	nextLineEnd := nextLineStart
	nextLineIsComm := false
	nextIsStep := false
	nextAttrs := ""
	if nextLineStart < len(source) {
		if nRel := strings.IndexByte(source[nextLineStart:], '\n'); nRel >= 0 {
			nextLineEnd = nextLineStart + nRel + 1
		} else {
			nextLineEnd = len(source)
		}
		nTrim := strings.TrimRight(source[nextLineStart:nextLineEnd], "\r\n")
		ns, nsec, na := ParseStandaloneAsterComment(nTrim)
		if ns || nsec {
			nextLineIsComm = true
			nextIsStep = ns
			nextAttrs = na
		}
	}

	// Demote to plain Markdown heading (zero comment clutter since heading-kb is retired).
	if !asStep {
		if nextLineIsComm {
			return source[:lineStart] + base + eol + source[nextLineEnd:], nil
		}
		return source[:lineStart] + base + eol + source[lineEnd+len(eol):], nil
	}

	// Clean any legacy comment on/below the heading first, then wrap the heading's section in <step>...</step>.
	cleanedSrc := source
	if nextLineIsComm {
		cleanedSrc = source[:lineStart] + base + eol + source[nextLineEnd:]
	} else if base != rawLine {
		cleanedSrc = source[:lineStart] + base + eol + source[lineEnd+len(eol):]
	}

	// Preserve any legacy step attributes if migrating an existing `<!-- aster:step ... -->` heading.
	var stepAttrs StepTagAttrs
	kept := ""
	if wasStep {
		kept = strings.TrimSpace(attrs)
	} else if nextLineIsComm && nextIsStep {
		kept = strings.TrimSpace(nextAttrs)
	}
	if kept != "" {
		var tmp ParsedHeadingStep
		applyStepAttrTokens(&tmp, kept)
		stepAttrs.ID = tmp.Anchor
		stepAttrs.Day = tmp.DayOffset
		stepAttrs.At = tmp.FixedTimeHHMM
		if tmp.ActionKind == ActionWait {
			stepAttrs.Mode = ActionWait
		} else if tmp.ActionKind == ActionActive {
			stepAttrs.Mode = ActionHandsOn
		}
		stepAttrs.Status = tmp.Status
	}

	sectionEnd := findHeadingSectionEnd(cleanedSrc, lineStart, level)
	return WrapRangeAsStepInSource(cleanedSrc, lineStart, sectionEnd, stepAttrs)
}

func findHeadingSectionEnd(source string, headingStart, headingLevel int) int {
	rest := source[headingStart:]
	lines := strings.SplitAfter(rest, "\n")
	if len(lines) <= 1 {
		return len(source)
	}
	off := headingStart + len(lines[0])
	inFence := false
	fenceTicks := 0
	for i := 1; i < len(lines); i++ {
		lt := strings.TrimRight(lines[i], "\r\n")
		tr := strings.TrimSpace(lt)
		if !inFence {
			if tk := countLeadingBackticks(tr); tk >= 3 {
				inFence = true
				fenceTicks = tk
				off += len(lines[i])
				continue
			}
			if reThematicBreakLine.MatchString(lt) ||
				reStepOpenTagLine.MatchString(lt) ||
				reStepSingleLine.MatchString(lt) ||
				reStepCloseTagLine.MatchString(lt) ||
				reHeadingStepPrefix.MatchString(lt) {
				return off
			}
			if pm := rePlainHeadingLine.FindStringSubmatch(lt); pm != nil && len(pm[1]) <= headingLevel {
				return off
			}
		} else if isClosingBacktickFence(tr, fenceTicks) {
			inFence = false
			fenceTicks = 0
		}
		off += len(lines[i])
	}
	return len(source)
}

// StepOwnerAtOffset returns the innermost StepNode whose scope contains byteOffset, or nil.
func StepOwnerAtOffset(tree *StepTree, byteOffset int) *StepNode {
	if tree == nil {
		return nil
	}
	var owner *StepNode
	for _, nd := range tree.Flat {
		if nd.SourceKind == "module" {
			continue
		}
		if byteOffset >= nd.LineStart && byteOffset < nd.ScopeEnd {
			if owner == nil || nd.Depth >= owner.Depth {
				owner = nd
			}
		}
	}
	return owner
}

// ParseStepTree builds the unified StepTree for source & doc.
// Step Grammar Rules (v2 pure-Markdown):
//  1. Primary syntax: paired `<step ...>...</step>` blocks (single-level; supports arbitrary
//     blank lines, headings, checklists, GFM tables, images, and ```asterlab modules inside).
//  2. Plain Markdown headings (`# / ## / ### / ####`) outside `<step>` are NEVER heuristically
//     guessed as steps — they always remain pure document outline sections.
//  3. Legacy backward compatibility is preserved ONLY for explicit step constructs:
//     `#@` / `##@` heading lines, explicit `<!-- aster:step ... -->` heading comments,
//     and fenced ```asterlab `kind: step` blocks.
func ParseStepTree(source string, doc *Document) *StepTree {
	return ParseStepTreeExcludingLine(source, doc, -1)
}

// ParseStepTreeExcludingLine builds the unified StepTree like ParseStepTree, except when
// activeByteOffset >= 0, the currently edited line is ignored for legacy heading-step
// transitions and heading/divider closures so mid-typing/IME composition never splits an editor.
func ParseStepTreeExcludingLine(source string, doc *Document, activeByteOffset int) *StepTree {
	tree := &StepTree{
		ByID:        map[string]*StepNode{},
		ByLineStart: map[int]*StepNode{},
	}
	if source == "" && doc == nil {
		return tree
	}
	if source == "" && doc != nil {
		source = doc.Source
	}
	fm, bodyStart, _ := ScanFrontmatter(source)
	if bodyStart > len(source) {
		bodyStart = len(source)
	}
	var docBaseDateUTC time.Time
	hasDocBaseDate := false
	if normBase := NormalizeDateYMD(fm.ScheduledDate); normBase != "" {
		if parsed, err := time.Parse("2006-01-02", normBase); err == nil {
			docBaseDateUTC = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)
			hasDocBaseDate = true
		}
	}

	type fencedMod struct {
		start int
		end   int
		mod   Module
	}
	var topMods []fencedMod
	if doc != nil {
		for _, m := range doc.Modules {
			openIdx := strings.LastIndex(source[:min(m.Start, len(source))], "```asterlab")
			if openIdx < bodyStart {
				openIdx = bodyStart
			}
			topMods = append(topMods, fencedMod{start: openIdx, end: m.End, mod: m})
		}
	}

	type stepFrame struct {
		level    int
		isLegacy bool
		node     *StepNode
	}
	var stack []stepFrame
	usedIDs := map[string]bool{}
	allocID := func(preferred, fallback string) string {
		cand := strings.TrimSpace(preferred)
		if cand == "" {
			cand = fallback
		}
		if !usedIDs[cand] {
			usedIDs[cand] = true
			return cand
		}
		for i := 2; ; i++ {
			next := fmt.Sprintf("%s-%d", cand, i)
			if !usedIDs[next] {
				usedIDs[next] = true
				return next
			}
		}
	}

	closeToStepLevel := func(nextLevel int, forLegacy bool, closeByteOffset int) {
		for len(stack) > 0 {
			top := stack[len(stack)-1]
			shouldClose := false
			if forLegacy {
				if top.isLegacy && top.level >= nextLevel {
					shouldClose = true
				} else if !top.isLegacy {
					shouldClose = true
				}
			} else {
				if top.isLegacy || top.level >= nextLevel {
					shouldClose = true
				}
			}
			if !shouldClose {
				break
			}
			stack = stack[:len(stack)-1]
			if top.node != nil && top.node.ScopeEnd == 0 {
				top.node.ScopeEnd = closeByteOffset
			}
		}
	}
	closeAllSteps := func(closeByteOffset int) {
		for len(stack) > 0 {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top.node != nil && top.node.ScopeEnd == 0 {
				top.node.ScopeEnd = closeByteOffset
			}
		}
	}
	closeForSectionHeading := func(secLevel int, closeByteOffset int) {
		for len(stack) > 0 {
			top := stack[len(stack)-1]
			if !top.isLegacy && top.level < secLevel {
				break
			}
			stack = stack[:len(stack)-1]
			if top.node != nil && top.node.ScopeEnd == 0 {
				top.node.ScopeEnd = closeByteOffset
			}
		}
	}
	currentStep := func() *StepNode {
		if len(stack) == 0 {
			return nil
		}
		return stack[len(stack)-1].node
	}

	legacyHandled := map[string]bool{}
	addLegacyStepsBefore := func(bytePos int) {
		for _, fm := range topMods {
			if fm.mod.Kind != "step" || fm.start > bytePos || legacyHandled[fm.mod.ID] {
				continue
			}
			legacyHandled[fm.mod.ID] = true
			done, total, running := countLegacyStepProgress(fm.mod.Data)
			num := fmt.Sprintf("%d", len(tree.Roots)+1)
			id := allocID(fm.mod.ID, "step-"+num)
			anchor := strings.TrimSpace(strings.TrimPrefix(textValue(fm.mod.Data, "anchor"), "#"))
			relativeAfter := strings.TrimSpace(textValue(fm.mod.Data, "relative_after"))
			fixedTime := NormalizeStartTimeHHMM(firstNonEmpty(textValue(fm.mod.Data, "time_of_day"), textValue(fm.mod.Data, "fixed_time")))
			var actionKind ActionKind
			switch strings.ToLower(strings.TrimSpace(textValue(fm.mod.Data, "action"))) {
			case "wait":
				actionKind = ActionWait
			case "active", "hands_on":
				actionKind = ActionActive
			}
			var dayOffset *int
			if rawDO, exists := fm.mod.Data["day_offset"]; exists && rawDO != nil {
				if n, ok := numericValue(rawDO); ok && n >= 0 && n == float64(int(n)) {
					dv := int(n)
					dayOffset = &dv
				}
			}
			nd := &StepNode{
				ID:             id,
				Anchor:         anchor,
				Title:          firstNonEmpty(textValue(fm.mod.Data, "title"), id),
				Number:         num,
				Level:          1,
				Depth:          0,
				SourceKind:     "module",
				ActionKind:     actionKind,
				FixedTimeHHMM:  fixedTime,
				RelativeAfter:  relativeAfter,
				DayOffset:      dayOffset,
				Line:           1 + strings.Count(source[:min(fm.start, len(source))], "\n"),
				LineStart:      fm.start,
				LineEnd:        fm.end,
				ScopeEnd:       fm.end,
				OwnChecksDone:  done,
				OwnChecksTotal: total,
				ChecksDone:     done,
				ChecksTotal:    total,
				RunningTimers:  running,
			}
			for _, bm := range mapSlice(fm.mod.Data["blocks"]) {
				if bid := strings.TrimSpace(textValue(bm, "id")); bid != "" {
					nd.OwnedModuleIDs = append(nd.OwnedModuleIDs, bid)
				}
			}
			tree.Roots = append(tree.Roots, nd)
			tree.Flat = append(tree.Flat, nd)
			tree.ByID[nd.ID] = nd
			if nd.Anchor != "" {
				tree.ByID[nd.Anchor] = nd
			}
			tree.ByLineStart[nd.LineStart] = nd
		}
	}

	var prevStepTagDay *int
	resolveStepTagDay := func(explicitDay *int, dateYMD string) (*int, bool) {
		if explicitDay != nil {
			d := *explicitDay
			prevStepTagDay = &d
			return &d, false
		}
		if dateYMD != "" {
			if hasDocBaseDate {
				if parsed, err := time.Parse("2006-01-02", dateYMD); err == nil {
					stepUTC := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)
					diff := int(stepUTC.Sub(docBaseDateUTC).Hours() / 24)
					prevStepTagDay = &diff
					return &diff, false
				}
			}
			return nil, false
		}
		if prevStepTagDay != nil {
			d := *prevStepTagDay
			return &d, true
		}
		if hasDocBaseDate {
			d := 0
			prevStepTagDay = &d
			return &d, true
		}
		return nil, false
	}

	collectStepLineItem := func(nd *StepNode, lineText string, lineNo, lineOff int) {
		if nd == nil {
			return
		}
		if tm := reStepTaskLine.FindStringSubmatch(lineText); tm != nil {
			checked := tm[1] != " "
			nd.OwnChecksTotal++
			if checked {
				nd.OwnChecksDone++
			}
			nd.Items = append(nd.Items, StepItem{
				Kind:        "action",
				Text:        strings.TrimSpace(tm[2]),
				HasCheckbox: true,
				Checked:     checked,
				Line:        lineNo,
				ByteOffset:  lineOff,
			})
		} else if bm := reStepBulletLine.FindStringSubmatch(lineText); bm != nil {
			nd.Items = append(nd.Items, StepItem{
				Kind:       "action",
				Text:       strings.TrimSpace(bm[1]),
				Line:       lineNo,
				ByteOffset: lineOff,
			})
		} else if om := reStepOrderedLine.FindStringSubmatch(lineText); om != nil {
			nd.Items = append(nd.Items, StepItem{
				Kind:       "action",
				Text:       strings.TrimSpace(om[1]),
				Ordered:    true,
				Line:       lineNo,
				ByteOffset: lineOff,
			})
		}
	}

	emitHeadingStep := func(hs ParsedHeadingStep, syntax string, prob float64, lineOff int, lineText string, lineNo int) {
		addLegacyStepsBefore(lineOff)
		closeToStepLevel(hs.Level, hs.IsLegacy, lineOff)
		parent := currentStep()
		var num string
		depth := 0
		parentID := ""
		if parent == nil {
			num = fmt.Sprintf("%d", len(tree.Roots)+1)
		} else {
			depth = parent.Depth + 1
			parentID = parent.ID
			num = fmt.Sprintf("%s.%d", parent.Number, len(parent.Children)+1)
		}
		id := allocID(hs.Anchor, "step-"+strings.ReplaceAll(num, ".", "-"))
		stStatus := hs.Status
		if stStatus == "" {
			stStatus = StepPending
		}
		nd := &StepNode{
			ID:            id,
			Anchor:        hs.Anchor,
			Title:         hs.Title,
			Number:        num,
			Level:         hs.Level,
			Depth:         depth,
			ParentID:      parentID,
			SourceKind:    "heading",
			HeadingSyntax: syntax,
			RoleProb:      prob,
			Optional:      hs.Optional,
			ActionKind:    hs.ActionKind,
			Status:        stStatus,
			FixedTimeHHMM: hs.FixedTimeHHMM,
			RelativeAfter: hs.RelativeAfter,
			WindowSpec:    hs.WindowSpec,
			DayOffset:     hs.DayOffset,
			Line:          lineNo,
			LineStart:     lineOff,
			LineEnd:       lineOff + len(lineText),
		}
		if parent == nil {
			tree.Roots = append(tree.Roots, nd)
		} else {
			parent.Children = append(parent.Children, nd)
		}
		tree.Flat = append(tree.Flat, nd)
		tree.ByID[nd.ID] = nd
		if nd.Anchor != "" {
			tree.ByID[nd.Anchor] = nd
		}
		tree.ByLineStart[nd.LineStart] = nd
		stack = append(stack, stepFrame{level: hs.Level, isLegacy: hs.IsLegacy, node: nd})
	}

	body := source[bodyStart:]
	lines := strings.SplitAfter(body, "\n")
	off := bodyStart
	lineNum := 1 + strings.Count(source[:bodyStart], "\n")
	inFence := false
	fenceTicks := 0

	for lineIdx := 0; lineIdx < len(lines); lineIdx++ {
		rawLine := lines[lineIdx]
		lineEnd := off + len(rawLine)
		lineText := strings.TrimRight(rawLine, "\r\n")
		trimmed := strings.TrimSpace(lineText)

		if !inFence {
			if ticks := countLeadingBackticks(trimmed); ticks >= 3 {
				addLegacyStepsBefore(off)
				inFence = true
				fenceTicks = ticks
				off = lineEnd
				lineNum++
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			off = lineEnd
			lineNum++
			continue
		}

		// Primary syntax A: single-line paired `<step ...>content</step>`
		if sm := reStepSingleLine.FindStringSubmatchIndex(lineText); sm != nil {
			addLegacyStepsBefore(off)
			closeAllSteps(off)
			rawAttrStr := ""
			if sm[4] >= 0 && sm[5] > sm[4] {
				rawAttrStr = lineText[sm[4]:sm[5]]
			}
			inner := ""
			if sm[6] >= 0 && sm[7] > sm[6] {
				inner = lineText[sm[6]:sm[7]]
			}
			openEndRel := strings.IndexByte(lineText, '>')
			if openEndRel >= 0 {
				openEndRel++
			} else {
				openEndRel = len(lineText)
			}
			closeStartRel := strings.LastIndex(strings.ToLower(lineText), "</step>")
			if closeStartRel < 0 {
				closeStartRel = len(lineText)
			}
			parsed := parseStepOpenAttrs(rawAttrStr)
			dayOff, dayInherited := resolveStepTagDay(parsed.DayOffset, parsed.DateYMD)
			num := fmt.Sprintf("%d", len(tree.Roots)+1)
			id := allocID(firstNonEmpty(parsed.ID, parsed.Anchor), "step-"+num)
			title := extractStepTagLineTitle(inner)
			if title == "" {
				title = firstNonEmpty(parsed.ID, "步骤 "+num)
			}
			nd := &StepNode{
				ID:               id,
				Anchor:           parsed.Anchor,
				Title:            title,
				Number:           num,
				Level:            1,
				Depth:            0,
				SourceKind:       "step_tag",
				HeadingSyntax:    "step_tag",
				RoleProb:         1.0,
				IsStepTag:        true,
				OpenTagStart:     off,
				OpenTagEnd:       off + openEndRel,
				CloseTagStart:    off + closeStartRel,
				CloseTagEnd:      off + len(lineText),
				DateYMD:          parsed.DateYMD,
				Duration:         parsed.Duration,
				DurationMin:      parsed.DurationMin,
				HasDuration:      parsed.HasDuration,
				ExplicitDuration: parsed.HasDuration,
				ExplicitMode:     parsed.HasExplicitMode,
				Mode:             parsed.Mode,
				DayInherited:     dayInherited,
				Optional:         parsed.Optional,
				ActionKind:       parsed.Mode,
				Status:           parsed.Status,
				FixedTimeHHMM:    parsed.FixedTimeHHMM,
				RelativeAfter:    parsed.RelativeAfter,
				WindowSpec:       parsed.WindowSpec,
				DayOffset:        dayOff,
				Line:             lineNum,
				LineStart:        off,
				LineEnd:          off + openEndRel,
				ScopeEnd:         lineEnd,
			}
			collectStepLineItem(nd, inner, lineNum, off+openEndRel)
			applyStepProseTiming(nd, parsed, []StepProseLine{{Text: inner, LineKind: ClassifyStepLineKind(inner)}})
			tree.Roots = append(tree.Roots, nd)
			tree.Flat = append(tree.Flat, nd)
			tree.ByID[nd.ID] = nd
			if nd.Anchor != "" {
				tree.ByID[nd.Anchor] = nd
			}
			tree.ByLineStart[nd.LineStart] = nd
			off = lineEnd
			lineNum++
			continue
		}

		// Primary syntax B: multi-line paired `<step ...>\n...\n</step>`
		if om := reStepOpenTagLine.FindStringSubmatchIndex(lineText); om != nil {
			closeIdx := -1
			closeStartOff := lineEnd
			closeLineEndOff := lineEnd
			closeLineTextLen := 0
			scanOff := lineEnd
			sFence := false
			sTicks := 0
			for j := lineIdx + 1; j < len(lines); j++ {
				jRaw := lines[j]
				jText := strings.TrimRight(jRaw, "\r\n")
				jTrim := strings.TrimSpace(jText)
				if !sFence {
					if tk := countLeadingBackticks(jTrim); tk >= 3 {
						sFence = true
						sTicks = tk
						scanOff += len(jRaw)
						continue
					}
					if reStepCloseTagLine.MatchString(jText) {
						closeIdx = j
						closeStartOff = scanOff
						closeLineTextLen = len(jText)
						closeLineEndOff = scanOff + len(jRaw)
						break
					}
					if reStepOpenTagLine.MatchString(jText) || reStepSingleLine.MatchString(jText) {
						// Unclosed <step> before another <step>: do not swallow the next block.
						break
					}
				} else if isClosingBacktickFence(jTrim, sTicks) {
					sFence = false
					sTicks = 0
				}
				scanOff += len(jRaw)
			}

			if closeIdx >= 0 {
				addLegacyStepsBefore(off)
				closeAllSteps(off)
				rawAttrStr := ""
				if om[4] >= 0 && om[5] > om[4] {
					rawAttrStr = lineText[om[4]:om[5]]
				}
				parsed := parseStepOpenAttrs(rawAttrStr)
				dayOff, dayInherited := resolveStepTagDay(parsed.DayOffset, parsed.DateYMD)
				num := fmt.Sprintf("%d", len(tree.Roots)+1)
				id := allocID(firstNonEmpty(parsed.ID, parsed.Anchor), "step-"+num)

				nd := &StepNode{
					ID:               id,
					Anchor:           parsed.Anchor,
					Number:           num,
					Level:            1,
					Depth:            0,
					SourceKind:       "step_tag",
					HeadingSyntax:    "step_tag",
					RoleProb:         1.0,
					IsStepTag:        true,
					OpenTagStart:     off,
					OpenTagEnd:       off + len(lineText),
					CloseTagStart:    closeStartOff,
					CloseTagEnd:      closeStartOff + closeLineTextLen,
					DateYMD:          parsed.DateYMD,
					Duration:         parsed.Duration,
					DurationMin:      parsed.DurationMin,
					HasDuration:      parsed.HasDuration,
					ExplicitDuration: parsed.HasDuration,
					ExplicitMode:     parsed.HasExplicitMode,
					Mode:             parsed.Mode,
					DayInherited:     dayInherited,
					Optional:         parsed.Optional,
					ActionKind:       parsed.Mode,
					Status:           parsed.Status,
					FixedTimeHHMM:    parsed.FixedTimeHHMM,
					RelativeAfter:    parsed.RelativeAfter,
					WindowSpec:       parsed.WindowSpec,
					DayOffset:        dayOff,
					Line:             lineNum,
					LineStart:        off,
					LineEnd:          off + len(lineText),
					ScopeEnd:         closeLineEndOff,
				}

				// Extract title (first #..#### heading, else #..###### heading, else first plain text line)
				// and collect checklists / action lists / prose lines inside <step>...</step> while respecting code fences.
				var headingTitle, deepHeadingTitle, fallbackTitle string
				headingLvl := 0
				inInnerFence := false
				innerTicks := 0
				innerOff := lineEnd
				innerLineNo := lineNum + 1
				var proseLines []StepProseLine
				for j := lineIdx + 1; j < closeIdx; j++ {
					jRaw := lines[j]
					jText := strings.TrimRight(jRaw, "\r\n")
					jTrim := strings.TrimSpace(jText)
					if !inInnerFence {
						if tk := countLeadingBackticks(jTrim); tk >= 3 {
							inInnerFence = true
							innerTicks = tk
							innerOff += len(jRaw)
							innerLineNo++
							continue
						}
						if jTrim != "" {
							proseLines = append(proseLines, StepProseLine{
								Text:     jText,
								LineKind: ClassifyStepLineKind(jText),
							})
						}
						if pm := rePlainHeadingLine.FindStringSubmatch(jText); pm != nil {
							lvl := len(pm[1])
							t := StripHeadingAsterComment(strings.TrimSpace(pm[2]))
							if t != "" {
								if lvl <= 4 && headingTitle == "" {
									headingTitle = t
									headingLvl = lvl
								} else if deepHeadingTitle == "" {
									deepHeadingTitle = t
								}
							}
						} else {
							if fallbackTitle == "" {
								if cand := extractStepTagLineTitle(jText); cand != "" {
									fallbackTitle = cand
								}
							}
							collectStepLineItem(nd, jText, innerLineNo, innerOff)
						}
					} else if isClosingBacktickFence(jTrim, innerTicks) {
						inInnerFence = false
						innerTicks = 0
					}
					innerOff += len(jRaw)
					innerLineNo++
				}

				nd.Title = firstNonEmpty(headingTitle, deepHeadingTitle, fallbackTitle, parsed.ID, "步骤 "+num)
				if headingLvl > 0 {
					nd.Level = headingLvl
				}
				applyStepProseTiming(nd, parsed, proseLines)
				tree.Roots = append(tree.Roots, nd)
				tree.Flat = append(tree.Flat, nd)
				tree.ByID[nd.ID] = nd
				if nd.Anchor != "" {
					tree.ByID[nd.Anchor] = nd
				}
				tree.ByLineStart[nd.LineStart] = nd

				lineIdx = closeIdx
				off = closeLineEndOff
				lineNum = innerLineNo + 1
				continue
			}
		}

		// Skip standalone metadata comments (consumed via lookahead on preceding heading line).
		if isSt, isSec, _ := ParseStandaloneAsterComment(lineText); isSt || isSec {
			off = lineEnd
			lineNum++
			continue
		}

		isActiveLine := activeByteOffset >= 0 && activeByteOffset >= off && activeByteOffset <= lineEnd
		if strings.HasSuffix(rawLine, "\n") && activeByteOffset == lineEnd {
			isActiveLine = false
		}

		if !isActiveLine {
			// Legacy explicit `#@` / `##@` & inline `<!-- aster:step ... -->`
			if hs, ok := ParseHeadingStepLine(lineText); ok {
				syntax := "comment"
				if hs.IsLegacy {
					syntax = "legacy"
				}
				emitHeadingStep(hs, syntax, 1.0, off, lineText, lineNum)
				off = lineEnd
				lineNum++
				continue
			}

			// Thematic break (`---`) closes all active legacy heading steps unambiguously.
			if reThematicBreakLine.MatchString(lineText) {
				closeAllSteps(off)
				off = lineEnd
				lineNum++
				continue
			}

			// Plain Markdown heading (`# .. ######`) outside `<step>`:
			// NEVER heuristically guessed as a step; only honors legacy explicit
			// standalone `<!-- aster:step ... -->` immediately below it.
			if pm := rePlainHeadingLine.FindStringSubmatchIndex(lineText); pm != nil {
				lvl := pm[3] - pm[2]
				rawRest := lineText[pm[4]:]
				commStart, _, _, isSecComm, _ := ParseHeadingMetaComment(lineText)
				cleanTitle := strings.TrimSpace(rawRest)
				if isSecComm && commStart >= pm[4] {
					cleanTitle = strings.TrimSpace(lineText[pm[4]:commStart])
				}

				if isSecComm && commStart >= pm[4] {
					closeForSectionHeading(lvl, off)
					off = lineEnd
					lineNum++
					continue
				}

				if lvl >= 1 && lvl <= 6 && lineIdx+1 < len(lines) {
					nextLine := strings.TrimRight(lines[lineIdx+1], "\r\n")
					if nIsStep, nIsSec, nAttrs := ParseStandaloneAsterComment(nextLine); nIsStep || nIsSec {
						if nIsSec {
							closeForSectionHeading(lvl, off)
							off = lineEnd
							lineNum++
							continue
						}
						hs := ParsedHeadingStep{
							Level:        lvl,
							PrefixEnd:    pm[4],
							TitleStart:   pm[4],
							TitleEnd:     len(lineText),
							Title:        cleanTitle,
							AttrStart:    -1,
							AttrEnd:      -1,
							CommentStart: -1,
							CommentEnd:   -1,
							IsLegacy:     false,
						}
						applyStepAttrTokens(&hs, nAttrs)
						if hs.Title != "" {
							emitHeadingStep(hs, "comment", 1.0, off, lineText, lineNum)
							off = lineEnd
							lineNum++
							continue
						}
					}
				}

				closeForSectionHeading(lvl, off)
				off = lineEnd
				lineNum++
				continue
			}
		}

		// Collect ordered/unordered list items & checkboxes belonging to the innermost open legacy heading step
		if curStep := currentStep(); curStep != nil {
			collectStepLineItem(curStep, lineText, lineNum, off)
		}

		off = lineEnd
		lineNum++
	}

	closeAllSteps(len(source))
	addLegacyStepsBefore(len(source))

	// Assign top-level fenced modules to their innermost owning step AND interleave into StepNode.Items
	for _, fm := range topMods {
		if fm.mod.Kind == "step" || fm.mod.Kind == "workflow" {
			continue
		}
		owner := StepOwnerAtOffset(tree, fm.start)
		if owner == nil {
			continue
		}
		owner.OwnedModuleIDs = append(owner.OwnedModuleIDs, fm.mod.ID)
		owner.Items = append(owner.Items, StepItem{
			Kind:       "module",
			Text:       firstNonEmpty(textValue(fm.mod.Data, "title"), fm.mod.ID),
			ModuleID:   fm.mod.ID,
			ModuleKind: fm.mod.Kind,
			Line:       1 + strings.Count(source[:min(fm.start, len(source))], "\n"),
			ByteOffset: fm.start,
		})
		switch fm.mod.Kind {
		case "checklist":
			for _, item := range mapSlice(fm.mod.Data["items"]) {
				owner.OwnChecksTotal++
				if done, _ := item["done"].(bool); done {
					owner.OwnChecksDone++
				}
			}
		case "timer":
			if strings.EqualFold(textValue(fm.mod.Data, "status"), "running") {
				owner.RunningTimers++
			}
		}
	}

	// Keep each step's mixed flow (lists + components) sorted in exact document order
	for _, nd := range tree.Flat {
		if len(nd.Items) > 1 {
			sort.SliceStable(nd.Items, func(i, j int) bool {
				return nd.Items[i].ByteOffset < nd.Items[j].ByteOffset
			})
		}
	}

	// Roll up child progress bottom-up into parent steps
	var rollUp func(n *StepNode)
	rollUp = func(n *StepNode) {
		n.ChecksDone = n.OwnChecksDone
		n.ChecksTotal = n.OwnChecksTotal
		for _, ch := range n.Children {
			rollUp(ch)
			n.ChecksDone += ch.ChecksDone
			n.ChecksTotal += ch.ChecksTotal
			n.RunningTimers += ch.RunningTimers
		}
	}
	for _, root := range tree.Roots {
		if root.SourceKind != "module" {
			rollUp(root)
		}
	}
	return tree
}

func extractStepTagLineTitle(line string) string {
	tr := strings.TrimSpace(line)
	if tr == "" {
		return ""
	}
	if reThematicBreakLine.MatchString(tr) {
		return ""
	}
	if strings.HasPrefix(tr, "<!--") && strings.HasSuffix(tr, "-->") {
		return ""
	}
	// Skip GFM table separator rows like |---|---|
	if strings.HasPrefix(tr, "|") && strings.Trim(tr, "|-: \t") == "" {
		return ""
	}
	if pm := rePlainHeadingLine.FindStringSubmatch(tr); pm != nil {
		return StripHeadingAsterComment(strings.TrimSpace(pm[2]))
	}
	if tm := reStepTaskLine.FindStringSubmatch(tr); tm != nil {
		return strings.TrimSpace(tm[2])
	}
	if bm := reStepBulletLine.FindStringSubmatch(tr); bm != nil {
		return strings.TrimSpace(bm[1])
	}
	if om := reStepOrderedLine.FindStringSubmatch(tr); om != nil {
		return strings.TrimSpace(om[1])
	}
	if strings.HasPrefix(tr, ">") {
		return strings.TrimSpace(strings.TrimLeft(tr, "> \t"))
	}
	return tr
}

// ParseDocumentOutline produces ONE coherent outline combining plain Markdown chapter headings
// and explicit executable steps (`<step>...</step>`, legacy `#@`, `<!-- aster:step -->`, `step@1`),
// where steps naturally nest beneath their immediately enclosing chapter heading.
func ParseDocumentOutline(source string, doc *Document) []*OutlineNode {
	if source == "" && doc != nil {
		source = doc.Source
	}
	if source == "" {
		return nil
	}
	fm, bodyStart, _ := ScanFrontmatter(source)
	if bodyStart > len(source) {
		bodyStart = len(source)
	}
	docTitle := strings.TrimSpace(fm.Title)
	stepTree := ParseStepTree(source, doc)

	var out []*OutlineNode
	type chapFrame struct {
		level int
		depth int
	}
	var chapters []chapFrame
	currentChapterBaseDepth := func() int {
		if len(chapters) == 0 {
			return 0
		}
		return chapters[len(chapters)-1].depth + 1
	}

	// Track legacy step@1 modules so they appear at their exact position
	legacyEmitted := map[string]bool{}
	emitLegacyBefore := func(bytePos int) {
		for _, sn := range stepTree.Flat {
			if sn.SourceKind != "module" || sn.LineStart > bytePos || legacyEmitted[sn.ID] {
				continue
			}
			legacyEmitted[sn.ID] = true
			out = append(out, &OutlineNode{
				ID:            sn.ID,
				Title:         StripLeadingStepNumber(sn.Title),
				IsStep:        true,
				Number:        sn.Number,
				Depth:         currentChapterBaseDepth() + sn.Depth,
				StepDepth:     sn.Depth,
				Line:          sn.Line,
				LineStart:     sn.LineStart,
				ActionCount:   len(sn.Items),
				ChecksDone:    sn.ChecksDone,
				ChecksTotal:   sn.ChecksTotal,
				RunningTimers: sn.RunningTimers,
			})
		}
	}

	body := source[bodyStart:]
	lines := strings.SplitAfter(body, "\n")
	off := bodyStart
	lineNum := 1 + strings.Count(source[:bodyStart], "\n")
	inFence := false
	fenceTicks := 0
	headingOrdinal := 0
	firstH1Checked := false
	skipUntilByte := 0

	for _, rawLine := range lines {
		lineEnd := off + len(rawLine)
		lineText := strings.TrimRight(rawLine, "\r\n")
		trimmed := strings.TrimSpace(lineText)

		if off < skipUntilByte {
			off = lineEnd
			lineNum++
			continue
		}

		if !inFence {
			if ticks := countLeadingBackticks(trimmed); ticks >= 3 {
				emitLegacyBefore(off)
				inFence = true
				fenceTicks = ticks
				off = lineEnd
				lineNum++
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			off = lineEnd
			lineNum++
			continue
		}

		if isSt, isSec, _ := ParseStandaloneAsterComment(lineText); isSt || isSec {
			off = lineEnd
			lineNum++
			continue
		}

		if sn := stepTree.ByLineStart[off]; sn != nil && sn.SourceKind != "module" {
			emitLegacyBefore(off)
			out = append(out, &OutlineNode{
				ID:            sn.ID,
				Title:         StripLeadingStepNumber(StripHeadingAsterComment(sn.Title)),
				IsStep:        true,
				Number:        sn.Number,
				Depth:         currentChapterBaseDepth() + sn.Depth,
				StepDepth:     sn.Depth,
				Line:          sn.Line,
				LineStart:     sn.LineStart,
				ActionCount:   len(sn.Items),
				ChecksDone:    sn.ChecksDone,
				ChecksTotal:   sn.ChecksTotal,
				RunningTimers: sn.RunningTimers,
			})
			if sn.IsStepTag && sn.ScopeEnd > lineEnd {
				skipUntilByte = sn.ScopeEnd
			}
			off = lineEnd
			lineNum++
			continue
		}

		if pm := rePlainHeadingLine.FindStringSubmatch(lineText); pm != nil {
			emitLegacyBefore(off)
			lvl := len(pm[1])
			title := StripHeadingAsterComment(strings.TrimSpace(pm[2]))
			// Skip duplicate H1 matching document frontmatter title
			if !firstH1Checked && lvl == 1 && docTitle != "" && strings.EqualFold(title, docTitle) {
				firstH1Checked = true
				off = lineEnd
				lineNum++
				continue
			}
			firstH1Checked = true
			for len(chapters) > 0 && chapters[len(chapters)-1].level >= lvl {
				chapters = chapters[:len(chapters)-1]
			}
			depth := len(chapters)
			chapters = append(chapters, chapFrame{level: lvl, depth: depth})
			headingOrdinal++
			out = append(out, &OutlineNode{
				ID:           fmt.Sprintf("heading-%d", headingOrdinal),
				Title:        title,
				IsStep:       false,
				Depth:        depth,
				HeadingLevel: lvl,
				Line:         lineNum,
				LineStart:    off,
			})
			off = lineEnd
			lineNum++
			continue
		}

		off = lineEnd
		lineNum++
	}
	emitLegacyBefore(len(source))
	return out
}

func countLegacyStepProgress(stepData map[string]any) (done, total, running int) {
	for _, bm := range mapSlice(stepData["blocks"]) {
		switch textValue(bm, "kind") {
		case "checklist":
			for _, it := range mapSlice(bm["items"]) {
				total++
				if d, _ := it["done"].(bool); d {
					done++
				}
			}
		case "timer":
			if strings.EqualFold(textValue(bm, "status"), "running") {
				running++
			}
		}
	}
	return done, total, running
}

// SetStepStatusInSource updates or inserts an explicit step completion status on the target
// `<step>` block, legacy `#@` / `<!-- aster:step -->` heading step, or legacy `step@1` YAML
// module, without touching checklists, timers, or prose body.
func SetStepStatusInSource(source, stepID string, status StepStatus) (string, error) {
	if strings.TrimSpace(stepID) == "" {
		return "", fmt.Errorf("stepID is required")
	}
	if status == "" {
		status = StepPending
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
		return UpdateStepTagAttrsInSource(source, stepID, StepTagAttrPatch{
			SetStatus: true,
			Status:    status,
		})
	}
	if target.SourceKind == "module" && doc != nil {
		return doc.UpdateModule(target.ID, map[string]any{"status": string(status)})
	}
	if target.LineStart < 0 || target.LineEnd > len(source) || target.LineEnd <= target.LineStart {
		return "", fmt.Errorf("invalid heading range for step %q", stepID)
	}
	lineText := source[target.LineStart:target.LineEnd]
	hs, ok := ParseHeadingStepLine(lineText)
	if !ok {
		return "", fmt.Errorf("step %q is not an editable heading step", stepID)
	}
	hs.Status = status
	return replaceLegacyHeadingStepLine(source, target.LineStart, target.LineEnd, hs), nil
}

// AppendStepObservationInSource appends a timestamped `> [!obs]` or `> [!dev]` callout
// inside the target step's scope without altering any existing prose, checklists, or parameters.
func AppendStepObservationInSource(source, stepID, kind, content string, ts time.Time) (string, error) {
	body := strings.ReplaceAll(strings.TrimSpace(content), "\r\n", " ")
	body = strings.ReplaceAll(body, "\n", " ")
	if body == "" {
		return "", fmt.Errorf("observation content cannot be empty")
	}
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
	if ts.IsZero() {
		ts = time.Now()
	}
	tag := "obs"
	if strings.EqualFold(kind, "deviation") || strings.EqualFold(kind, "dev") {
		tag = "dev"
	}
	line := fmt.Sprintf("> [!%s] %s · %s", tag, ts.Format("2006-01-02 15:04"), body)

	if target.IsStepTag && target.CloseTagStart >= target.OpenTagEnd && target.CloseTagStart <= len(source) {
		before := strings.TrimRight(source[:target.CloseTagStart], "\r\n")
		after := source[target.CloseTagStart:]
		return before + "\n" + line + "\n" + after, nil
	}

	end := target.ScopeEnd
	if end < target.LineEnd {
		end = target.LineEnd
	}
	if end > len(source) {
		end = len(source)
	}
	before := strings.TrimRight(source[:end], "\r\n")
	after := source[end:]
	if after == "" {
		return before + "\n" + line + "\n", nil
	}
	return before + "\n" + line + "\n\n" + strings.TrimLeft(after, "\r\n"), nil
}
