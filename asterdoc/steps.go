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

// StepNode represents one unified executable step in an `.asterml` document,
// derived either from the orthogonal heading syntax (`#@ 主步骤` / `##@ 子步骤`)
// or from a legacy fenced `step@1` YAML module.
type StepNode struct {
	ID             string      `json:"id"`
	Anchor         string      `json:"anchor,omitempty"`
	Title          string      `json:"title"`
	Number         string      `json:"number"` // Hierarchical display number: "1", "1.1", "2"
	Level          int         `json:"level"`  // Step syntax depth (1 for `#@`, 2 for `##@`, etc.)
	Depth          int         `json:"depth"`  // 0 = root mainline step, 1 = child substep, ...
	ParentID       string      `json:"parentId,omitempty"`
	SourceKind     string      `json:"sourceKind"` // "heading" | "module"
	HeadingSyntax  string      `json:"headingSyntax,omitempty"` // "legacy" | "comment" | "inferred"
	RoleProb       float64     `json:"roleProb,omitempty"`
	Optional       bool        `json:"optional,omitempty"`
	ActionKind     ActionKind  `json:"actionKind,omitempty"`
	Status         StepStatus  `json:"status,omitempty"`
	FixedTimeHHMM  string      `json:"fixedTimeHHMM,omitempty"`
	RelativeAfter  string      `json:"relativeAfter,omitempty"`
	WindowSpec     string      `json:"windowSpec,omitempty"`
	DayOffset      *int        `json:"dayOffset,omitempty"`
	Line           int         `json:"line"`      // 1-based line number
	LineStart      int         `json:"lineStart"` // Exact byte start of heading/fence
	LineEnd        int         `json:"lineEnd"`   // Exact byte end of heading line
	ScopeEnd       int         `json:"scopeEnd"`  // Exact byte end of this step's owned scope
	OwnChecksDone  int         `json:"ownChecksDone"`
	OwnChecksTotal int         `json:"ownChecksTotal"`
	ChecksDone     int         `json:"checksDone"`  // Own + rolled-up descendants
	ChecksTotal    int         `json:"checksTotal"` // Own + rolled-up descendants
	RunningTimers  int         `json:"runningTimers"`
	OwnedModuleIDs []string    `json:"ownedModuleIds,omitempty"`
	Items          []StepItem  `json:"items,omitempty"`
	Children       []*StepNode `json:"children,omitempty"`
}

// StepTree is the parsed hierarchical step projection for an `.asterml` document.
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
	reStepOrderedLine       = regexp.MustCompile(`^[ \t]*\d+[.)][ \t]+(.+)$`)
	reLeadingStepNumber     = regexp.MustCompile(`^\d+(?:\.\d+)*[\.、\s]+`)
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
// numeric prefix such as "1. ", "01 ", or "1.1 " at the start of a step title
// (while preserving the entire title if stripping would leave it empty).
func LeadingStepNumberPrefixLen(title string) int {
	loc := reLeadingStepNumber.FindStringIndex(title)
	if loc == nil || loc[0] != 0 || loc[1] >= len(strings.TrimSpace(title)) {
		return 0
	}
	return loc[1]
}

// StripLeadingStepNumber removes redundant numeric prefixes like "1. " or "01 "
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

// ToggleHeadingRoleCommentInSource explicitly marks the standard Markdown heading
// at lineStart as `<!-- aster:step -->` (asStep=true) or `<!-- aster:section -->`
// (asStep=false), preserving any existing step attributes when switching to step.
func ToggleHeadingRoleCommentInSource(source string, lineStart int, asStep bool) (string, error) {
	if lineStart < 0 || lineStart >= len(source) {
		return source, fmt.Errorf("invalid lineStart %d", lineStart)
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
	if level < 1 || level > 3 {
		return source, fmt.Errorf("only # / ## / ### headings support role toggle")
	}
	rawStart, _, wasStep, wasSec, attrs := ParseHeadingMetaComment(rawLine)
	base := rawLine
	if (wasStep || wasSec) && rawStart >= 0 {
		base = strings.TrimRight(rawLine[:rawStart], " \t")
	}
	// Also check if the immediately following line is a standalone aster comment.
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

	var keptAttrs string
	if wasStep {
		keptAttrs = strings.TrimSpace(attrs)
	} else if nextLineIsComm && nextIsStep {
		keptAttrs = strings.TrimSpace(nextAttrs)
	}

	var nextLine string
	if asStep {
		if keptAttrs != "" {
			nextLine = base + " <!-- aster:step " + keptAttrs + " -->"
		} else {
			nextLine = base + " <!-- aster:step -->"
		}
	} else {
		nextLine = base + " <!-- aster:section -->"
	}

	if nextLineIsComm {
		return source[:lineStart] + nextLine + eol + source[nextLineEnd:], nil
	}
	return source[:lineStart] + nextLine + eol + source[lineEnd+len(eol):], nil
}

// StepOwnerAtOffset returns the innermost StepNode whose scope contains byteOffset, or nil.
func StepOwnerAtOffset(tree *StepTree, byteOffset int) *StepNode {
	if tree == nil {
		return nil
	}
	var owner *StepNode
	for _, nd := range tree.Flat {
		if nd.SourceKind != "heading" {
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

// ParseStepTree builds the unified nested StepTree for source & doc.
// Orthogonal Grammar Rules:
//  1. Step hierarchy (`#@ ` = mainline step, `##@ ` = substep) is completely decoupled from
//     plain Markdown chapter headings (`#`, `##`, `###`). Monotonic step stack assigns
//     document-wide continuous numbering (`1`, `1.1`, `1.2`, `2`).
//  2. Any plain Markdown heading (`# .. ######`) OR thematic break (`---`) unambiguously
//     closes all currently open steps and returns to normal prose.
//  3. Plain unordered/ordered lists and embedded modules inside a step's scope form one
//     continuous ordered StepNode.Items flow (never broken when a component sits between lists).
func ParseStepTree(source string, doc *Document) *StepTree {
	return ParseStepTreeExcludingLine(source, doc, -1)
}

// ParseStepTreeExcludingLine builds the unified nested StepTree like ParseStepTree, except when
// activeByteOffset >= 0, the currently edited line is ignored for heading-step transitions and
// heading/divider closures so mid-typing/IME composition (e.g. `#@ ...`) never splits an open editor.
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
	_, bodyStart, _ := ScanFrontmatter(source)
	if bodyStart > len(source) {
		bodyStart = len(source)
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

	// Step-only monotonic stack (decoupled from plain Markdown heading levels for legacy #@,
	// level-scoped for standard Markdown # / ## / ###).
	type stepFrame struct {
		level    int
		isLegacy bool
		node     *StepNode
	}
	type chapterHeadingFrame struct {
		level  int
		title  string
		isStep bool
	}
	var stack []stepFrame
	var chapterStack []chapterHeadingFrame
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
	pushChapterHeading := func(lvl int, title string, isStep bool) {
		clean := StripHeadingAsterComment(title)
		for len(chapterStack) > 0 && chapterStack[len(chapterStack)-1].level >= lvl {
			chapterStack = chapterStack[:len(chapterStack)-1]
		}
		chapterStack = append(chapterStack, chapterHeadingFrame{level: lvl, title: clean, isStep: isStep})
	}
	enclosingParent := func(lvl int) (string, bool) {
		for i := len(chapterStack) - 1; i >= 0; i-- {
			if chapterStack[i].level < lvl {
				return chapterStack[i].title, chapterStack[i].isStep
			}
		}
		return "", false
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

	body := source[bodyStart:]
	lines := strings.SplitAfter(body, "\n")
	// Pre-scan to detect sole H1 document title (skipped from automatic step classification).
	plainH1Count := 0
	{
		sFence := false
		sTicks := 0
		for _, rl := range lines {
			lt := strings.TrimRight(rl, "\r\n")
			tr := strings.TrimSpace(lt)
			if !sFence {
				if tk := countLeadingBackticks(tr); tk >= 3 {
					sFence = true
					sTicks = tk
					continue
				}
			} else {
				if isClosingBacktickFence(tr, sTicks) {
					sFence = false
					sTicks = 0
				}
				continue
			}
			if reHeadingStepPrefix.MatchString(lt) {
				continue
			}
			if pm := rePlainHeadingLine.FindStringSubmatch(lt); pm != nil && len(pm[1]) == 1 {
				plainH1Count++
			}
		}
	}
	hasSoleH1 := plainH1Count == 1
	bodyTotalLen := len(body)
	if bodyTotalLen <= 0 {
		bodyTotalLen = 1
	}
	extractHeadingBody := func(startIdx int, ownLevel int, includeSubHeadings bool) string {
		var sb strings.Builder
		sFence := false
		sTicks := 0
		for j := startIdx; j < len(lines); j++ {
			lt := strings.TrimRight(lines[j], "\r\n")
			tr := strings.TrimSpace(lt)
			if !sFence {
				if tk := countLeadingBackticks(tr); tk >= 3 {
					sFence = true
					sTicks = tk
					sb.WriteString(lines[j])
					continue
				}
				if reThematicBreakLine.MatchString(lt) {
					break
				}
				if reHeadingStepPrefix.MatchString(lt) {
					if !includeSubHeadings {
						break
					}
					if hs, ok := ParseHeadingStepLine(lt); ok && hs.Level <= ownLevel {
						break
					}
					continue
				}
				if pm := rePlainHeadingLine.FindStringSubmatch(lt); pm != nil {
					if !includeSubHeadings || len(pm[1]) <= ownLevel {
						break
					}
					continue
				}
			} else if isClosingBacktickFence(tr, sTicks) {
				sFence = false
				sTicks = 0
			}
			sb.WriteString(lines[j])
		}
		return sb.String()
	}

	off := bodyStart
	lineNum := 1 + strings.Count(source[:bodyStart], "\n")
	inFence := false
	fenceTicks := 0
	fmTitle := ""
	if fm, _, _ := ScanFrontmatter(source); fm.Title != "" {
		fmTitle = strings.TrimSpace(fm.Title)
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
		if !hs.IsLegacy {
			pushChapterHeading(hs.Level, hs.Title, true)
		}
	}

	for lineIdx, rawLine := range lines {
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
			// Priority 1 (legacy `#@` / `##@`) & Priority 2 inline (`<!-- aster:step ... -->`)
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

			// Thematic break (`---`) closes all active steps unambiguously.
			if reThematicBreakLine.MatchString(lineText) {
				closeAllSteps(off)
				off = lineEnd
				lineNum++
				continue
			}

			// Plain Markdown heading (`# .. ######`)
			if pm := rePlainHeadingLine.FindStringSubmatchIndex(lineText); pm != nil {
				lvl := pm[3] - pm[2]
				rawRest := lineText[pm[4]:]
				commStart, _, _, isSecComm, _ := ParseHeadingMetaComment(lineText)
				cleanTitle := strings.TrimSpace(rawRest)
				if isSecComm && commStart >= pm[4] {
					cleanTitle = strings.TrimSpace(lineText[pm[4]:commStart])
				}

				// Priority 2: explicit inline `<!-- aster:section -->`
				if isSecComm && commStart >= pm[4] {
					closeForSectionHeading(lvl, off)
					pushChapterHeading(lvl, cleanTitle, false)
					off = lineEnd
					lineNum++
					continue
				}

				// Priority 2: immediately following standalone comment line (all Markdown levels # .. ######)
				if lvl >= 1 && lvl <= 6 && lineIdx+1 < len(lines) {
					nextLine := strings.TrimRight(lines[lineIdx+1], "\r\n")
					if nIsStep, nIsSec, nAttrs := ParseStandaloneAsterComment(nextLine); nIsStep || nIsSec {
						if nIsSec {
							closeForSectionHeading(lvl, off)
							pushChapterHeading(lvl, cleanTitle, false)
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

				// Priority 3: unannotated native `# .. ######` via <15 KB quantized KB model.
				// True Markdown heading depth (`lvl` 1..6) is preserved as a hard hierarchy constraint
				// on the monotonic step stack while KB feature level clamps to 3.
				// Skip sole H1 document title (or H1 matching frontmatter title).
				skipAsDocTitle := lvl == 1 && (hasSoleH1 || (fmTitle != "" && strings.EqualFold(cleanTitle, fmTitle)))
				if skipAsDocTitle {
					closeForSectionHeading(lvl, off)
					off = lineEnd
					lineNum++
					continue
				}
				if lvl >= 1 && lvl <= 6 && cleanTitle != "" {
					headingBody := extractHeadingBody(lineIdx+1, lvl, false)
					cb, ttd, blk, prose, img := ExtractHeadingBodySignals(headingBody)
					// When a non-container parent heading (e.g. `## 1. 细胞裂解`) has an empty direct
					// body because it immediately decomposes into `###` substeps, inherit positive
					// operational signals from its child subtree (without importing prose penalties).
					if strings.TrimSpace(headingBody) == "" && !reHeadingKBContainer.MatchString(cleanTitle) && !reHeadingKBParentSec.MatchString(cleanTitle) {
						subBody := extractHeadingBody(lineIdx+1, lvl, true)
						scb, sttd, sblk, _, _ := ExtractHeadingBodySignals(subBody)
						cb = cb || scb
						ttd = ttd || sttd
						blk = blk || sblk
					}
					relPos := float64(off-bodyStart) / float64(bodyTotalLen)
					parentTitle, parentIsStep := enclosingParent(lvl)
					kbLvl := lvl
					if kbLvl > 3 {
						kbLvl = 3
					}
					prob, decision := ClassifyHeadingRole(HeadingRoleContext{
						Heading:         cleanTitle,
						Level:           kbLvl,
						ParentHeading:   parentTitle,
						ParentIsStep:    parentIsStep,
						HasCheckbox:     cb,
						HasTimeTempDose: ttd,
						HasLabBlock:     blk,
						HasProsePara:    prose,
						HasImageOrTable: img,
						RelPos:          relPos,
					})
					if decision == HeadingRoleStep {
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
						emitHeadingStep(hs, "inferred", prob, off, lineText, lineNum)
						off = lineEnd
						lineNum++
						continue
					}
				}

				closeForSectionHeading(lvl, off)
				pushChapterHeading(lvl, cleanTitle, false)
				off = lineEnd
				lineNum++
				continue
			}
		}

		// 3. Collect ordered/unordered list items & checkboxes belonging to the innermost open step
		if curStep := currentStep(); curStep != nil {
			if tm := reStepTaskLine.FindStringSubmatch(lineText); tm != nil {
				checked := tm[1] != " "
				curStep.OwnChecksTotal++
				if checked {
					curStep.OwnChecksDone++
				}
				curStep.Items = append(curStep.Items, StepItem{
					Kind:        "action",
					Text:        strings.TrimSpace(tm[2]),
					HasCheckbox: true,
					Checked:     checked,
					Line:        lineNum,
					ByteOffset:  off,
				})
			} else if bm := reStepBulletLine.FindStringSubmatch(lineText); bm != nil {
				curStep.Items = append(curStep.Items, StepItem{
					Kind:       "action",
					Text:       strings.TrimSpace(bm[1]),
					Line:       lineNum,
					ByteOffset: off,
				})
			} else if om := reStepOrderedLine.FindStringSubmatch(lineText); om != nil {
				curStep.Items = append(curStep.Items, StepItem{
					Kind:       "action",
					Text:       strings.TrimSpace(om[1]),
					Ordered:    true,
					Line:       lineNum,
					ByteOffset: off,
				})
			}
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
		if root.SourceKind == "heading" {
			rollUp(root)
		}
	}
	return tree
}

// ParseDocumentOutline produces ONE coherent outline combining plain Markdown chapter headings
// and orthogonal workflow steps (`#@ ` / `##@ ` / legacy `step@1`), where steps naturally nest
// beneath their immediately enclosing chapter heading without sharing `#` depth math.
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

	for _, rawLine := range lines {
		lineEnd := off + len(rawLine)
		lineText := strings.TrimRight(rawLine, "\r\n")
		trimmed := strings.TrimSpace(lineText)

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

		if sn := stepTree.ByLineStart[off]; sn != nil && sn.SourceKind == "heading" {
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
// `#@` heading step (via `{... status=...}`) or legacy `step@1` YAML module, without touching
// checklists, timers, or prose body.
func SetStepStatusInSource(source, stepID string, status StepStatus) (string, error) {
	if strings.TrimSpace(stepID) == "" {
		return "", fmt.Errorf("stepID is required")
	}
	if status == "" {
		status = StepPending
	}
	doc, _ := Parse(source)
	tree := ParseStepTree(source, doc)
	var target *StepNode
	if tree != nil {
		target = tree.ByID[stepID]
	}
	if target == nil {
		return "", fmt.Errorf("step %q not found", stepID)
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
		// Priority 3 inferred standard heading step (no inline comment yet).
		if pm := rePlainHeadingLine.FindStringSubmatchIndex(lineText); pm != nil {
			lvl := pm[3] - pm[2]
			var tokens []string
			if target.Anchor != "" {
				tokens = append(tokens, "id="+target.Anchor)
			}
			if target.Optional {
				tokens = append(tokens, "optional")
			}
			if target.ActionKind != ActionUnspecified {
				tokens = append(tokens, "action="+string(target.ActionKind))
			}
			if target.FixedTimeHHMM != "" {
				tokens = append(tokens, "at="+target.FixedTimeHHMM)
			}
			if target.RelativeAfter != "" {
				tokens = append(tokens, "after="+target.RelativeAfter)
			}
			if target.WindowSpec != "" {
				tokens = append(tokens, "window="+target.WindowSpec)
			}
			if target.DayOffset != nil {
				tokens = append(tokens, fmt.Sprintf("day_offset=%d", *target.DayOffset))
			}
			if status != StepPending {
				tokens = append(tokens, "status="+string(status))
			}
			updated := FormatStandardHeadingStep(lvl, strings.TrimSpace(lineText[pm[4]:]), tokens...)
			return source[:target.LineStart] + updated + source[target.LineEnd:], nil
		}
		return "", fmt.Errorf("step %q is not a heading step", stepID)
	}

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
	if status != StepPending {
		tokens = append(tokens, "status="+string(status))
	}

	var prefix string
	if hs.IsLegacy {
		prefix = strings.Repeat("#", hs.Level) + "@ " + hs.Title
		if len(tokens) > 0 {
			prefix += " {" + strings.Join(tokens, " ") + "}"
		}
	} else {
		prefix = FormatStandardHeadingStep(hs.Level, hs.Title, tokens...)
	}
	return source[:target.LineStart] + prefix + source[target.LineEnd:], nil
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
	doc, _ := Parse(source)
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
