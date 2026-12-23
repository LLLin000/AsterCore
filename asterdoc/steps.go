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
	AttrStart     int // byte offset of `{` if trailing `{...}` present, else -1
	AttrEnd       int // byte offset after `}` if present, else -1
	RawAttr       string
}

var (
	reHeadingStepPrefix = regexp.MustCompile(`^(#{1,6})@([ \t]+)`)
	rePlainHeadingLine  = regexp.MustCompile(`^(#{1,6})[ \t]+(.+)$`)
	reThematicBreakLine = regexp.MustCompile(`^[ \t]*((?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	reTrailingStepAttr  = regexp.MustCompile(`[ \t]+\{([^}\r\n]+)\}[ \t]*$`)
	reStepTaskLine      = regexp.MustCompile(`^[ \t]*[-*+][ \t]+\[([ xX])\][ \t]*(.*)$`)
	reStepBulletLine    = regexp.MustCompile(`^[ \t]*[-*+][ \t]+(.+)$`)
	reStepOrderedLine   = regexp.MustCompile(`^[ \t]*\d+[.)][ \t]+(.+)$`)
	reLeadingStepNumber = regexp.MustCompile(`^\d+(?:\.\d+)*[\.、\s]+`)
)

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
// orthogonal AsterML step header (`#@ 主步骤`, `##@ 子步骤`). Returns ok=false for
// normal headings (`## 标题`), tags (`#tag`), emails, or prose.
func ParseHeadingStepLine(line string) (ParsedHeadingStep, bool) {
	m := reHeadingStepPrefix.FindStringSubmatchIndex(line)
	if m == nil {
		return ParsedHeadingStep{}, false
	}
	level := m[3] - m[2]
	prefixEnd := m[1]
	rest := line[prefixEnd:]
	if strings.TrimSpace(rest) == "" {
		return ParsedHeadingStep{}, false
	}

	out := ParsedHeadingStep{
		Level:      level,
		PrefixEnd:  prefixEnd,
		TitleStart: prefixEnd,
		TitleEnd:   len(line),
		AttrStart:  -1,
		AttrEnd:    -1,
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
		for _, tok := range strings.Fields(attrContent) {
			low := strings.ToLower(strings.TrimSpace(tok))
			switch {
			case strings.HasPrefix(tok, "#") && len(tok) > 1:
				out.Anchor = strings.TrimSpace(tok[1:])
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
	} else {
		out.Title = strings.TrimSpace(rest)
	}
	if out.Title == "" {
		return ParsedHeadingStep{}, false
	}
	return out, true
}

// FormatHeadingStep formats a canonical `#@ 标题` (mainline, level=1) or `##@ 子步骤` (level=2) line.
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

	// Step-only monotonic stack (decoupled from plain Markdown heading levels!)
	type stepFrame struct {
		level int
		node  *StepNode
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

	closeToStepLevel := func(nextLevel, closeByteOffset int) {
		for len(stack) > 0 && stack[len(stack)-1].level >= nextLevel {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top.node != nil && top.node.ScopeEnd == 0 {
				top.node.ScopeEnd = closeByteOffset
			}
		}
	}
	closeAllSteps := func(closeByteOffset int) {
		closeToStepLevel(0, closeByteOffset)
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
	off := bodyStart
	lineNum := 1 + strings.Count(source[:bodyStart], "\n")
	inFence := false
	fenceTicks := 0

	for _, rawLine := range lines {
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

		isActiveLine := activeByteOffset >= 0 && activeByteOffset >= off && activeByteOffset <= lineEnd
		if strings.HasSuffix(rawLine, "\n") && activeByteOffset == lineEnd {
			isActiveLine = false
		}

		// 1. Orthogonal step header (`#@ 主步骤` / `##@ 子步骤`)
		if !isActiveLine {
			if hs, ok := ParseHeadingStepLine(lineText); ok {
				addLegacyStepsBefore(off)
				closeToStepLevel(hs.Level, off)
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
					Optional:      hs.Optional,
					ActionKind:    hs.ActionKind,
					Status:        stStatus,
					FixedTimeHHMM: hs.FixedTimeHHMM,
					RelativeAfter: hs.RelativeAfter,
					WindowSpec:    hs.WindowSpec,
					DayOffset:     hs.DayOffset,
					Line:          lineNum,
					LineStart:     off,
					LineEnd:       off + len(lineText),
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
				stack = append(stack, stepFrame{level: hs.Level, node: nd})
				off = lineEnd
				lineNum++
				continue
			}

			// 2. Plain Markdown heading (`# .. ######`) or thematic break (`---`) closes active steps unambiguously
			if rePlainHeadingLine.MatchString(lineText) || reThematicBreakLine.MatchString(lineText) {
				closeAllSteps(off)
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

		if _, isStep := ParseHeadingStepLine(lineText); isStep {
			emitLegacyBefore(off)
			if sn := stepTree.ByLineStart[off]; sn != nil {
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
			off = lineEnd
			lineNum++
			continue
		}

		if pm := rePlainHeadingLine.FindStringSubmatch(lineText); pm != nil {
			emitLegacyBefore(off)
			lvl := len(pm[1])
			title := strings.TrimSpace(pm[2])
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
		return "", fmt.Errorf("step %q is not a heading step", stepID)
	}

	var tokens []string
	if hs.Anchor != "" {
		tokens = append(tokens, "#"+hs.Anchor)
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

	prefix := strings.Repeat("#", hs.Level) + "@ " + hs.Title
	if len(tokens) > 0 {
		prefix += " {" + strings.Join(tokens, " ") + "}"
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
