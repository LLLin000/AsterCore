// Package asterdoc parses AsterML: ordinary Markdown plus fenced `asterlab`
// modules. The fenced YAML is the authored source; modules are the parsed,
// stable-ID view of the same text. Nothing here writes experimental facts.
package asterdoc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Module is one parsed `asterlab` fence. Start and End bound the YAML body in
// Source, excluding the fence lines, so a change can replace only that body.
// CardPreview is true when ParseResilient gracefully accepted a chat-card
// shorthand block (such as protocol_brief, mass_volume, plate_layout,
// schedule_calendar, timer_plan, vivarium, krt_table, or antibody) so preview
// surfaces can render it cleanly instead of failing the document.
type Module struct {
	Kind        string
	ID          string
	Schema      int
	Body        string
	Start       int
	End         int
	Plate       *Plate
	Data        map[string]any
	CardPreview bool
}

// Plate is the container module payload; topology + format/rows/columns select its geometry.
type Plate struct {
	Kind       string              `yaml:"kind" json:"kind"`
	ID         string              `yaml:"id" json:"id"`
	Schema     int                 `yaml:"schema" json:"schema"`
	Title      string              `yaml:"title,omitempty" json:"title,omitempty"`
	Format     int                 `yaml:"format,omitempty" json:"format,omitempty"`
	Topology   string              `yaml:"topology,omitempty" json:"topology,omitempty"`
	Rows       int                 `yaml:"rows,omitempty" json:"rows,omitempty"`
	Columns    int                 `yaml:"columns,omitempty" json:"columns,omitempty"`
	Assay         string                       `yaml:"assay,omitempty" json:"assay,omitempty"`
	Timepoint     string                       `yaml:"timepoint,omitempty" json:"timepoint,omitempty"`
	SampleLinkage string                       `yaml:"sample_linkage,omitempty" json:"sample_linkage,omitempty"` // "" | "shared_units" | "independent_units"
	Groups        map[string][]string          `yaml:"groups" json:"groups"`
	Samples    map[string]string              `yaml:"samples,omitempty" json:"samples,omitempty"`
	Replicates map[string]int                 `yaml:"replicates,omitempty" json:"replicates,omitempty"`
	Roles         map[string]string              `yaml:"roles,omitempty" json:"roles,omitempty"`
	Factors       map[string]map[string]string `yaml:"factors,omitempty" json:"factors,omitempty"`
	Layers        map[string]map[string]string `yaml:"layers,omitempty" json:"layers,omitempty"`
	ExcludedWells []string                     `yaml:"excluded_wells,omitempty" json:"excluded_wells,omitempty"`
	PinnedWells   []string                     `yaml:"pinned_wells,omitempty" json:"pinned_wells,omitempty"`
	// Stratum-1 parametric intent rules and Stratum-2 explicit overrides/cache metadata.
	FillOps   []FillOp         `yaml:"fill_ops,omitempty" json:"fill_ops,omitempty"`
	Overrides []CellOverride   `yaml:"overrides,omitempty" json:"overrides,omitempty"`
	CacheMeta *MaterializeMeta `yaml:"cache_meta,omitempty" json:"cache_meta,omitempty"`
}

// BlockParseError records a single malformed or invalid `asterlab` block while
// allowing the rest of the document to finish parsing in resilient mode.
type BlockParseError struct {
	Index   int    `json:"index"`              // 0-based asterlab fence index in document order
	Line    int    `json:"line"`               // 1-based start line of the block body
	Start   int    `json:"start"`              // byte offset of block body start in Source
	End     int    `json:"end"`                // byte offset of block body end in Source
	ID      string `json:"id,omitempty"`       // best-effort extracted module id (may be empty)
	Kind    string `json:"kind,omitempty"`     // best-effort extracted module kind (may be empty)
	Message string `json:"message"`            // human-readable error message
	RawBody string `json:"raw_body,omitempty"` // raw YAML body of the broken fence
}

// Document is a parsed AsterML source. Source is always the canonical text;
// Modules are derived from it. Title is resolved from YAML frontmatter `title:`,
// an `experiment@1` module title, or the first top-level Markdown `# H1` heading
// so pure Markdown `.md` files never degrade to blank untitled documents.
// In resilient mode, BlockErrors records blocks that failed parsing/validation
// while valid blocks (and tolerated chat-card preview blocks) remain in Modules.
type Document struct {
	Source         string
	Title          string
	Frontmatter    EnvelopeFrontmatter
	HasFrontmatter bool
	Modules        []Module
	BlockErrors    []BlockParseError
}

var rows = "ABCDEFGH"

// ExtractTitle returns the canonical title of a `.md` scientific note without
// requiring any structured `asterlab` modules: YAML frontmatter `title:` takes
// precedence, followed by the first top-level Markdown `# H1` heading outside
// fenced code blocks.
func ExtractTitle(source string) string {
	fm, bodyStart, hasFM := ScanFrontmatter(source)
	if hasFM && strings.TrimSpace(fm.Title) != "" {
		return strings.TrimSpace(fm.Title)
	}
	if bodyStart < 0 || bodyStart > len(source) {
		bodyStart = 0
	}
	return extractFirstH1Heading(source[bodyStart:])
}

// MarkdownBody returns the lossless Markdown body of a `.md` scientific note after
// stripping any leading UTF-8 BOM and YAML frontmatter control plane.
func MarkdownBody(source string) string {
	_, bodyStart, hasFM := ScanFrontmatter(source)
	if hasFM && bodyStart > 0 && bodyStart <= len(source) {
		return strings.TrimLeft(source[bodyStart:], "\r\n")
	}
	return strings.TrimPrefix(source, "\ufeff")
}

// DisplayTitle returns the resolved document title, checking doc.Title,
// frontmatter title, experiment@1 module title, and the first `# H1` heading.
func (d *Document) DisplayTitle() string {
	if d == nil {
		return ""
	}
	if t := strings.TrimSpace(d.Title); t != "" {
		return t
	}
	if d.HasFrontmatter && strings.TrimSpace(d.Frontmatter.Title) != "" {
		return strings.TrimSpace(d.Frontmatter.Title)
	}
	for _, m := range d.Modules {
		if m.Kind == "experiment" {
			if t := strings.TrimSpace(textValue(m.Data, "title")); t != "" {
				return t
			}
		}
	}
	return ExtractTitle(d.Source)
}

func extractFirstH1Heading(body string) string {
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	for _, rawLine := range strings.Split(body, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		if !inFence {
			if n := countLeadingChar(trimmed, '`'); n >= 3 {
				inFence = true
				fenceChar = '`'
				fenceLen = n
				continue
			}
			if n := countLeadingChar(trimmed, '~'); n >= 3 {
				inFence = true
				fenceChar = '~'
				fenceLen = n
				continue
			}
		} else {
			if isClosingFenceChar(trimmed, fenceChar, fenceLen) {
				inFence = false
				fenceChar = 0
				fenceLen = 0
			}
			continue
		}
		// Allow up to 3 leading spaces per CommonMark ATX heading rules.
		lead := 0
		for lead < len(line) && lead < 3 && line[lead] == ' ' {
			lead++
		}
		rest := line[lead:]
		if len(rest) < 2 || rest[0] != '#' || (rest[1] != ' ' && rest[1] != '\t') {
			continue
		}
		title := StripHeadingAsterComment(strings.TrimSpace(rest[1:]))
		title = stripClosingATXHashes(title)
		if title != "" {
			return title
		}
	}
	return ""
}

func countLeadingChar(s string, ch byte) int {
	n := 0
	for n < len(s) && s[n] == ch {
		n++
	}
	return n
}

func isClosingFenceChar(trimmed string, ch byte, minLen int) bool {
	if minLen < 3 || len(trimmed) < minLen {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != ch {
			return false
		}
	}
	return true
}

func stripClosingATXHashes(s string) string {
	s = strings.TrimSpace(s)
	end := len(s)
	for end > 0 && s[end-1] == '#' {
		end--
	}
	if end < len(s) && (end == 0 || s[end-1] == ' ' || s[end-1] == '\t') {
		return strings.TrimSpace(s[:end])
	}
	return s
}

// IsChatCardKind reports whether kind is a known chat-card shorthand ```asterlab
// kind (such as protocol_brief, mass_volume, ratio_dilution, plate_layout,
// schedule_calendar, timer_plan, vivarium, krt_table, antibody, or their aliases)
// that ParseResilient should gracefully tolerate as a structured preview card.
func IsChatCardKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "protocol_brief", "design_note",
		"mass_volume", "solid_prep", "wv_prep", "weigh_prep",
		"ratio_dilution", "dilution", "serial_dilution", "mastermix", "ratio_prep", "solution_prep", "cell_seeding",
		"plate_layout", "plate_map",
		"schedule_calendar", "schedule", "timeline", "calendar_agenda", "calendar",
		"timer_plan",
		"vivarium", "animal_cohort", "vivarium_select",
		"krt_table",
		"antibody", "datasheet", "reagent_card",
		"standard_curve", "dose_response", "gel_lanes", "wb_membrane", "thermocycler", "pcr", "qc_gate":
		return true
	default:
		return false
	}
}

func isShorthandRegisteredCardKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "plate", "timer", "calculator", "group_table", "param_table", "data_table", "checklist":
		return true
	default:
		return false
	}
}

func autoCardFallbackID(kind string, blockIdx int, seen map[string]bool) string {
	frag := sanitizeIDFrag(kind)
	if frag == "" {
		frag = "card"
	}
	base := fmt.Sprintf("card-%s-%d", frag, blockIdx+1)
	if !seen[base] {
		return base
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s-%d", base, n)
		if !seen[cand] {
			return cand
		}
	}
}

// Parse reads every fenced asterlab block, validates stable IDs and plate
// assignments, and returns the document. Plain Markdown is left untouched.
func Parse(source string) (*Document, error) {
	return ParseWith(source, BuiltinRegistry())
}

// ParseWith reads fenced asterlab blocks and validates them against registry.
func ParseWith(source string, registry *Registry) (*Document, error) {
	doc, _, err := parseWithMode(source, registry, false)
	return doc, err
}

// ParseResilient reads every fenced asterlab block without aborting on individual
// block errors, broken inline step blocks, duplicate IDs, unclosed trailing fences,
// or broken cross-references. Valid blocks (plus tolerated chat-card shorthand
// blocks) remain in doc.Modules; failed blocks are captured in doc.BlockErrors
// and returned as the second value.
func ParseResilient(source string) (*Document, []BlockParseError) {
	return ParseResilientWith(source, BuiltinRegistry())
}

// ParseResilientWith is the registry-aware fault-tolerant counterpart to ParseWith.
func ParseResilientWith(source string, registry *Registry) (*Document, []BlockParseError) {
	doc, errs, _ := parseWithMode(source, registry, true)
	return doc, errs
}

func peekModuleHeader(raw string) (kind, id string) {
	var hdr struct {
		Kind string `yaml:"kind"`
		ID   string `yaml:"id"`
	}
	if err := yaml.Unmarshal([]byte(raw), &hdr); err == nil {
		return strings.TrimSpace(hdr.Kind), strings.TrimSpace(hdr.ID)
	}
	for _, ln := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(ln)
		if kind == "" && strings.HasPrefix(t, "kind:") {
			kind = strings.Trim(strings.TrimSpace(strings.TrimPrefix(t, "kind:")), `"'`)
		} else if id == "" && strings.HasPrefix(t, "id:") {
			id = strings.Trim(strings.TrimSpace(strings.TrimPrefix(t, "id:")), `"'`)
		}
	}
	return kind, id
}

func lineNumberAtOffset(source string, offset int) int {
	if offset < 0 {
		offset = 0
	}
	if offset > len(source) {
		offset = len(source)
	}
	return 1 + strings.Count(source[:offset], "\n")
}

func parseResilientStep(body string, start, end int, registry *Registry, blockIdx, line int) (Module, []BlockParseError, bool) {
	var header struct {
		Kind   string `yaml:"kind"`
		ID     string `yaml:"id"`
		Schema int    `yaml:"schema"`
	}
	if err := yaml.Unmarshal([]byte(body), &header); err != nil {
		return Module{}, nil, false
	}
	header.Kind = strings.TrimSpace(header.Kind)
	header.ID = strings.TrimSpace(header.ID)
	if header.Kind != "step" || header.ID == "" || header.Schema <= 0 {
		return Module{}, nil, false
	}
	stepSpec, ok := registry.Lookup(header.Kind, header.Schema)
	if !ok {
		return Module{}, nil, false
	}
	var data map[string]any
	if err := yaml.Unmarshal([]byte(body), &data); err != nil {
		return Module{}, nil, false
	}
	if normalized, ok := normalizeYAMLValue(data).(map[string]any); ok {
		data = normalized
	}
	rawBlocks, hasBlocks := data["blocks"].([]any)
	if !hasBlocks {
		return Module{}, nil, false
	}
	kept := make([]any, 0, len(rawBlocks))
	var inlineErrs []BlockParseError
	for _, rawItem := range rawBlocks {
		itemMap, ok := rawItem.(map[string]any)
		if !ok {
			inlineErrs = append(inlineErrs, BlockParseError{
				Index:   blockIdx,
				Line:    line,
				Start:   start,
				End:     end,
				Message: "step.blocks item must be a mapping",
				RawBody: body,
			})
			continue
		}
		ik := textValue(itemMap, "kind")
		bid := textValue(itemMap, "id")
		switch ik {
		case "prose", "group_table", "param_table", "figure", "data_table",
			"checklist", "calculator", "timer", "attachment", "subflow", "plate":
		default:
			inlineErrs = append(inlineErrs, BlockParseError{
				Index:   blockIdx,
				Line:    line,
				Start:   start,
				End:     end,
				ID:      bid,
				Kind:    ik,
				Message: fmt.Sprintf("step.blocks cannot embed module kind %q", ik),
				RawBody: body,
			})
			continue
		}
		isch, hasSchema := numericValue(itemMap["schema"])
		if !hasSchema || isch <= 0 {
			inlineErrs = append(inlineErrs, BlockParseError{
				Index:   blockIdx,
				Line:    line,
				Start:   start,
				End:     end,
				ID:      bid,
				Kind:    ik,
				Message: fmt.Sprintf("step.blocks item %q needs positive schema", ik),
				RawBody: body,
			})
			continue
		}
		itemSpec, specExists := registry.Lookup(ik, int(isch))
		if !specExists {
			inlineErrs = append(inlineErrs, BlockParseError{
				Index:   blockIdx,
				Line:    line,
				Start:   start,
				End:     end,
				ID:      bid,
				Kind:    ik,
				Message: fmt.Sprintf("step.blocks embeds unsupported module %s@%d", ik, int(isch)),
				RawBody: body,
			})
			continue
		}
		if err := itemSpec.Validate(itemMap); err != nil {
			inlineErrs = append(inlineErrs, BlockParseError{
				Index:   blockIdx,
				Line:    line,
				Start:   start,
				End:     end,
				ID:      bid,
				Kind:    ik,
				Message: fmt.Sprintf("%s %q: %v", ik, bid, err),
				RawBody: body,
			})
			continue
		}
		kept = append(kept, itemMap)
	}
	if len(inlineErrs) == 0 {
		return Module{}, nil, false
	}
	data["blocks"] = kept
	if err := stepSpec.Validate(data); err != nil {
		return Module{}, nil, false
	}
	return Module{
		Kind:   header.Kind,
		ID:     header.ID,
		Schema: header.Schema,
		Body:   body,
		Start:  start,
		End:    end,
		Data:   data,
	}, inlineErrs, true
}

func parseResilientCardFallback(rawBody string, start, end int, registry *Registry, blockIdx int, seen map[string]bool) (Module, bool) {
	var data map[string]any
	if err := yaml.Unmarshal([]byte(rawBody), &data); err != nil || len(data) == 0 {
		return Module{}, false
	}
	if normalized, ok := normalizeYAMLValue(data).(map[string]any); ok {
		data = normalized
	}
	kind := strings.TrimSpace(textValue(data, "kind"))
	if kind == "" {
		kind = strings.TrimSpace(textValue(data, "type"))
	}
	if kind == "" {
		return Module{}, false
	}
	origID := strings.TrimSpace(textValue(data, "id"))
	origSchema := int(numOrZero(data["schema"]))
	schema := origSchema
	if schema <= 0 {
		schema = 1
	}

	if spec, registered := registry.Lookup(kind, schema); registered {
		// Explicit registered module (with both id & schema) that failed validation
		// must remain a strict BlockParseError so malformed scientific modules are surfaced.
		if origID != "" && origSchema > 0 {
			return Module{}, false
		}
		id := origID
		if id == "" {
			id = autoCardFallbackID(kind, blockIdx, seen)
		}
		candidate := cloneAnyMap(data)
		candidate["kind"] = kind
		candidate["id"] = id
		candidate["schema"] = schema
		if err := spec.Validate(candidate); err == nil {
			mod := Module{
				Kind:   kind,
				ID:     id,
				Schema: schema,
				Body:   rawBody,
				Start:  start,
				End:    end,
				Data:   candidate,
			}
			if kind == "plate" {
				if p, pErr := plateFromData(candidate); pErr == nil {
					mod.Plate = &p
				}
			}
			return mod, true
		}
		// Shorthand chat-card syntax using a registered kind name (e.g. `kind: plate`
		// with list-form `groups:` and omitted id/schema) degrades cleanly to a preview card.
		if origID == "" && origSchema <= 0 && isShorthandRegisteredCardKind(kind) {
			return Module{
				Kind:        kind,
				ID:          id,
				Schema:      schema,
				Body:        rawBody,
				Start:       start,
				End:         end,
				Data:        candidate,
				CardPreview: true,
			}, true
		}
		return Module{}, false
	}

	if !IsChatCardKind(kind) {
		return Module{}, false
	}
	id := origID
	if id == "" {
		id = autoCardFallbackID(kind, blockIdx, seen)
	}
	data["kind"] = kind
	data["id"] = id
	data["schema"] = schema
	return Module{
		Kind:        kind,
		ID:          id,
		Schema:      schema,
		Body:        rawBody,
		Start:       start,
		End:         end,
		Data:        data,
		CardPreview: true,
	}, true
}

func resolveDocumentTitle(fm EnvelopeFrontmatter, hasFM bool, bodyAfterFM string, modules []Module) string {
	if hasFM && strings.TrimSpace(fm.Title) != "" {
		return strings.TrimSpace(fm.Title)
	}
	for _, m := range modules {
		if m.Kind == "experiment" {
			if t := strings.TrimSpace(textValue(m.Data, "title")); t != "" {
				return t
			}
		}
	}
	if h1 := extractFirstH1Heading(bodyAfterFM); h1 != "" {
		return h1
	}
	for _, m := range modules {
		switch strings.ToLower(strings.TrimSpace(m.Kind)) {
		case "protocol_brief", "design_note":
			if t := strings.TrimSpace(textValue(m.Data, "title")); t != "" {
				return t
			}
		}
	}
	return ""
}

func parseWithMode(source string, registry *Registry, resilient bool) (*Document, []BlockParseError, error) {
	if registry == nil {
		registry = BuiltinRegistry()
	}
	fm, startOffset, hasFM := ScanFrontmatter(source)
	doc := &Document{
		Source:         source,
		Frontmatter:    fm,
		HasFrontmatter: hasFM,
	}
	lines := strings.SplitAfter(source[startOffset:], "\n")
	offset := startOffset
	inFence := false
	inOtherFence := false
	fenceTicks := 0
	fenceLang := ""
	bodyStart := 0
	blockIdx := 0
	var body strings.Builder
	seen := map[string]bool{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inFence && !inOtherFence {
			if ticks := countLeadingBackticks(trimmed); ticks >= 3 {
				lang := strings.TrimSpace(trimmed[ticks:])
				if lang == "asterlab" && ticks == 3 {
					inFence = true
					fenceTicks = ticks
					fenceLang = lang
					bodyStart = offset + len(line)
					body.Reset()
				} else {
					inOtherFence = true
					fenceTicks = ticks
				}
			}
			offset += len(line)
			continue
		}
		if inOtherFence {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inOtherFence = false
				fenceTicks = 0
			}
			offset += len(line)
			continue
		}
		if isClosingBacktickFence(trimmed, fenceTicks) {
			bodyEnd := offset
			rawBody := body.String()
			curIdx := blockIdx
			blockIdx++
			curLine := lineNumberAtOffset(source, bodyStart)
			module, err := parseModuleWith(rawBody, bodyStart, bodyEnd, registry)
			if err != nil {
				if !resilient {
					return nil, nil, err
				}
				if recovered, inlineErrs, ok := parseResilientStep(rawBody, bodyStart, bodyEnd, registry, curIdx, curLine); ok {
					doc.BlockErrors = append(doc.BlockErrors, inlineErrs...)
					module = recovered
				} else if cardMod, ok := parseResilientCardFallback(rawBody, bodyStart, bodyEnd, registry, curIdx, seen); ok {
					module = cardMod
				} else {
					gk, gid := peekModuleHeader(rawBody)
					doc.BlockErrors = append(doc.BlockErrors, BlockParseError{
						Index:   curIdx,
						Line:    curLine,
						Start:   bodyStart,
						End:     bodyEnd,
						ID:      gid,
						Kind:    gk,
						Message: err.Error(),
						RawBody: rawBody,
					})
					inFence = false
					fenceTicks = 0
					fenceLang = ""
					offset += len(line)
					continue
				}
			}
			if seen[module.ID] {
				if !resilient {
					return nil, nil, fmt.Errorf("asterlab module id %q is duplicated", module.ID)
				}
				doc.BlockErrors = append(doc.BlockErrors, BlockParseError{
					Index:   curIdx,
					Line:    curLine,
					Start:   bodyStart,
					End:     bodyEnd,
					ID:      module.ID,
					Kind:    module.Kind,
					Message: fmt.Sprintf("asterlab module id %q is duplicated", module.ID),
					RawBody: rawBody,
				})
				inFence = false
				fenceTicks = 0
				fenceLang = ""
				offset += len(line)
				continue
			}
			seen[module.ID] = true
			if module.Kind == "step" {
				if blocks, ok := module.Data["blocks"].([]any); ok {
					keptBlocks := blocks[:0]
					for _, rawBlock := range blocks {
						bm, _ := rawBlock.(map[string]any)
						bid := textValue(bm, "id")
						bkind := textValue(bm, "kind")
						if bid == "" {
							if !resilient {
								return nil, nil, fmt.Errorf("inline step block needs a stable id")
							}
							doc.BlockErrors = append(doc.BlockErrors, BlockParseError{
								Index:   curIdx,
								Line:    curLine,
								Start:   bodyStart,
								End:     bodyEnd,
								Kind:    bkind,
								Message: "inline step block needs a stable id",
								RawBody: rawBody,
							})
							continue
						}
						if seen[bid] {
							if !resilient {
								return nil, nil, fmt.Errorf("asterlab module id %q is duplicated", bid)
							}
							doc.BlockErrors = append(doc.BlockErrors, BlockParseError{
								Index:   curIdx,
								Line:    curLine,
								Start:   bodyStart,
								End:     bodyEnd,
								ID:      bid,
								Kind:    bkind,
								Message: fmt.Sprintf("asterlab module id %q is duplicated", bid),
								RawBody: rawBody,
							})
							continue
						}
						seen[bid] = true
						keptBlocks = append(keptBlocks, rawBlock)
					}
					if resilient {
						module.Data["blocks"] = keptBlocks
					}
				}
			}
			doc.Modules = append(doc.Modules, module)
			inFence = false
			fenceTicks = 0
			fenceLang = ""
			offset += len(line)
			continue
		}
		body.WriteString(line)
		offset += len(line)
	}
	if inFence {
		msg := fmt.Sprintf("asterlab block opened with %q is not closed", fenceLang)
		if !resilient {
			return nil, nil, fmt.Errorf("%s", msg)
		}
		gk, gid := peekModuleHeader(body.String())
		doc.BlockErrors = append(doc.BlockErrors, BlockParseError{
			Index:   blockIdx,
			Line:    lineNumberAtOffset(source, bodyStart),
			Start:   bodyStart,
			End:     len(source),
			ID:      gid,
			Kind:    gk,
			Message: msg,
			RawBody: body.String(),
		})
	}
	doc.Title = resolveDocumentTitle(fm, hasFM, source[startOffset:], doc.Modules)
	if err := validateDocumentRefs(doc.Modules); err != nil {
		if !resilient {
			return nil, nil, err
		}
		doc.BlockErrors = append(doc.BlockErrors, BlockParseError{
			Index:   -1,
			Line:    1,
			Start:   0,
			End:     0,
			Message: err.Error(),
		})
	}
	return doc, doc.BlockErrors, nil
}

func countLeadingBackticks(trimmed string) int {
	n := 0
	for n < len(trimmed) && trimmed[n] == '`' {
		n++
	}
	if n < 3 {
		return 0
	}
	return n
}

func isClosingBacktickFence(trimmed string, minTicks int) bool {
	if minTicks < 3 || len(trimmed) < minTicks {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != '`' {
			return false
		}
	}
	return true
}

// validateDocumentRefs checks stable-ID references across modules. It only
// enforces the kinds the compiler understands; unknown kinds are already
// rejected by the registry.
func flattenModules(modules []Module) ([]Module, map[string]bool) {
	flat := make([]Module, 0, len(modules))
	topIDs := make(map[string]bool, len(modules))
	for _, m := range modules {
		topIDs[m.ID] = true
		flat = append(flat, m)
		if m.Kind == "step" {
			if blocks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blocks {
					bm, _ := raw.(map[string]any)
					if bm == nil {
						continue
					}
					flat = append(flat, Module{
						Kind:   textValue(bm, "kind"),
						ID:     textValue(bm, "id"),
						Schema: int(numOrZero(bm["schema"])),
						Data:   bm,
						Start:  m.Start,
						End:    m.End,
					})
				}
			}
		}
	}
	return flat, topIDs
}

func numOrZero(v any) float64 {
	n, _ := numericValue(v)
	return n
}

func validateDocumentRefs(modules []Module) error {
	flat, topIDs := flattenModules(modules)
	if err := validateTypedReferences(flat); err != nil {
		return err
	}
	if err := validateStepUses(modules, flat, topIDs); err != nil {
		return err
	}
	groups := map[string]bool{}
	assays := map[string]bool{}
	steps := map[string]bool{}
	for _, module := range flat {
		switch module.Kind {
		case "group":
			groups[module.ID] = true
		case "group_table":
			rows, _ := module.Data["rows"].([]any)
			for _, raw := range rows {
				rm, _ := raw.(map[string]any)
				if gid := textValue(rm, "id"); gid != "" {
					groups[gid] = true
				}
			}
		case "assay":
			assays[module.ID] = true
		case "step":
			steps[module.ID] = true
		}
	}
	for _, module := range flat {
		if module.CardPreview {
			continue
		}
		switch module.Kind {
		case "assay":
			for _, ref := range stringList(module.Data, "group_refs") {
				if !groups[ref] {
					return fmt.Errorf("assay %q references missing group %q", module.ID, ref)
				}
			}
		case "step":
			if assay := textValue(module.Data, "assay"); assay != "" && !assays[assay] {
				return fmt.Errorf("step %q references missing assay %q", module.ID, assay)
			}
		case "workflow":
			declared := map[string]bool{}
			for _, step := range stringList(module.Data, "steps") {
				if !steps[step] {
					return fmt.Errorf("workflow %q references missing step %q", module.ID, step)
				}
				if declared[step] {
					return fmt.Errorf("workflow %q repeats step %q", module.ID, step)
				}
				declared[step] = true
			}
			edges, _ := module.Data["edges"].([]any)
			for _, raw := range edges {
				edge, _ := raw.(map[string]any)
				from, _ := edge["from"].(string)
				to, _ := edge["to"].(string)
				if !declared[from] || !declared[to] {
					return fmt.Errorf("workflow %q edge %q→%q does not join declared steps", module.ID, from, to)
				}
			}
			for _, step := range stringList(module.Data, "business_order") {
				if !declared[step] {
					return fmt.Errorf("workflow %q business_order references %q outside steps", module.ID, step)
				}
			}
		case "plate":
			if assay := textValue(module.Data, "assay"); assay != "" && !assays[assay] {
				return fmt.Errorf("plate %q references missing assay %q", module.ID, assay)
			}
			groupsRaw, _ := module.Data["groups"].(map[string]any)
			for group := range groupsRaw {
				if !groups[group] {
					return fmt.Errorf("plate %q references missing group %q", module.ID, group)
				}
			}
		}
	}
	return nil
}

// validateTypedReferences enforces the target kind declared in the module
// manifest. It does not guess from field names or ID prefixes.
func validateTypedReferences(modules []Module) error {
	idsByKind := map[string]map[string]bool{}
	allIDs := map[string]bool{}
	for _, module := range modules {
		if idsByKind[module.Kind] == nil {
			idsByKind[module.Kind] = map[string]bool{}
		}
		idsByKind[module.Kind][module.ID] = true
		if module.Kind == "group_table" {
			if idsByKind["group"] == nil {
				idsByKind["group"] = map[string]bool{}
			}
			rows, _ := module.Data["rows"].([]any)
			for _, raw := range rows {
				rm, _ := raw.(map[string]any)
				if gid := textValue(rm, "id"); gid != "" {
					idsByKind["group"][gid] = true
				}
			}
		}
		allIDs[module.ID] = true
	}
	for _, module := range modules {
		if module.CardPreview {
			continue
		}
		spec, ok := specByKey[specKey(module.Kind, module.Schema)]
		if !ok {
			continue
		}
		for _, input := range spec.Inputs {
			if input.Type != "reference" && !(input.Type == "list" && input.ItemType == "reference") {
				continue
			}
			values := []string{}
			if input.Type == "reference" {
				if value, _ := module.Data[input.Name].(string); strings.TrimSpace(value) != "" {
					values = append(values, value)
				}
			} else if items, ok := module.Data[input.Name].([]any); ok {
				for _, item := range items {
					if value, ok := item.(string); ok && strings.TrimSpace(value) != "" {
						values = append(values, value)
					}
				}
			}
			for _, value := range values {
				target := input.Target
				if target == "module" {
					if !allIDs[value] {
						return fmt.Errorf("%s %q field %q references missing module %q", module.Kind, module.ID, input.Name, value)
					}
					continue
				}
				if !idsByKind[target][value] {
					return fmt.Errorf("%s %q field %q references missing %s %q", module.Kind, module.ID, input.Name, target, value)
				}
			}
		}
	}
	return nil
}

func validateStepUses(modules, flat []Module, topIDs map[string]bool) error {
	byID := map[string]Module{}
	all := map[string]bool{}
	for _, module := range flat {
		byID[module.ID] = module
		all[module.ID] = true
	}
	for _, module := range modules {
		if module.Kind != "step" {
			continue
		}
		for _, ref := range stringList(module.Data, "block_refs") {
			ref = strings.TrimSpace(ref)
			if ref != "" && !topIDs[ref] && !all[ref] {
				return fmt.Errorf("step %q block_refs references missing module %q", module.ID, ref)
			}
		}
		uses, _ := module.Data["uses"].([]any)
		seenUses := map[string]bool{}
		for _, raw := range uses {
			item, _ := raw.(map[string]any)
			ref, _ := item["ref"].(string)
			role, _ := item["role"].(string)
			ref, role = strings.TrimSpace(ref), strings.TrimSpace(role)
			if ref == "" {
				continue
			}
			useKey := ref + "\x00" + role
			if seenUses[useKey] {
				return fmt.Errorf("step %q repeats use %q with role %q", module.ID, ref, role)
			}
			seenUses[useKey] = true
			target, ok := byID[ref]
			if !ok {
				return fmt.Errorf("step %q uses missing module %q", module.ID, ref)
			}
			spec, ok := specByKey[specKey(target.Kind, target.Schema)]
			if !ok {
				return fmt.Errorf("step %q uses unregistered module %q", module.ID, ref)
			}
			if !roleAllowedForModule(role, spec.Descriptor) {
				return fmt.Errorf("step %q use %q has role %q incompatible with %s", module.ID, ref, role, target.Kind)
			}
		}
	}
	return nil
}

func roleAllowedForModule(role string, module Descriptor) bool {
	required, builtin := roleCapabilities[role]
	if !builtin {
		// Namespaced extension roles are explicit capabilities on the target
		// module, e.g. role "acme:imaging" requires capability "acme:imaging".
		if !strings.Contains(role, ":") {
			return false
		}
		required = []string{role}
	}
	if len(required) == 0 {
		return true
	}
	for _, capability := range required {
		for _, declared := range module.Capabilities {
			if declared == capability {
				return true
			}
		}
	}
	return false
}

func parseModule(body string, start, end int) (Module, error) {
	return parseModuleWith(body, start, end, BuiltinRegistry())
}

func parseModuleWith(body string, start, end int, registry *Registry) (Module, error) {
	var header struct {
		Kind   string `yaml:"kind"`
		ID     string `yaml:"id"`
		Schema int    `yaml:"schema"`
	}
	if err := yaml.Unmarshal([]byte(body), &header); err != nil {
		return Module{}, fmt.Errorf("asterlab block: %w", err)
	}
	header.Kind = strings.TrimSpace(header.Kind)
	header.ID = strings.TrimSpace(header.ID)
	if header.ID == "" {
		return Module{}, fmt.Errorf("asterlab module needs a stable id")
	}
	if header.Schema <= 0 {
		return Module{}, fmt.Errorf("asterlab module %q needs a positive schema", header.ID)
	}
	var data map[string]any
	if err := yaml.Unmarshal([]byte(body), &data); err != nil {
		return Module{}, fmt.Errorf("asterlab module %q: %w", header.ID, err)
	}
	if normalized, ok := normalizeYAMLValue(data).(map[string]any); ok {
		data = normalized
	}
	spec, ok := registry.Lookup(header.Kind, header.Schema)
	if !ok {
		return Module{}, fmt.Errorf("asterlab module %q uses unsupported %s@%d; supported: %s",
			header.ID, header.Kind, header.Schema, strings.Join(registry.supported(), ", "))
	}
	if err := spec.Validate(data); err != nil {
		return Module{}, fmt.Errorf("%s %q: %w", header.Kind, header.ID, err)
	}
	module := Module{Kind: header.Kind, ID: header.ID, Schema: header.Schema,
		Body: body, Start: start, End: end, Data: data}
	if header.Kind == "plate" {
		var plate Plate
		if err := yaml.Unmarshal([]byte(body), &plate); err != nil {
			return Module{}, fmt.Errorf("plate %q: %w", header.ID, err)
		}
		plate.Groups = normalizeGroups(plate.Groups)
		plate.Samples = normalizeSamples(plate.Samples)
		plate.Replicates = normalizeReplicates(plate.Replicates)
		plate.Roles = normalizeRoles(plate.Roles)
		plate.Factors = normalizeFactors(plate.Factors)
		plate.Layers = normalizeFactors(plate.Layers)
		plate.ExcludedWells = normalizeWellList(plate.ExcludedWells)
		plate.PinnedWells = normalizeWellList(plate.PinnedWells)
		plate.FillOps = normalizeFillOps(plate.FillOps)
		plate.Overrides = normalizeCellOverrides(plate.Overrides)
		if plate.Format == 0 {
			plate.Format = 96
		}
		module.Plate = &plate
	}
	return module, nil
}

func normalizeYAMLValue(v any) any {
	switch tv := v.(type) {
	case time.Time:
		if tv.Hour() == 0 && tv.Minute() == 0 && tv.Second() == 0 && tv.Nanosecond() == 0 {
			return tv.Format("2006-01-02")
		}
		return tv.Format(time.RFC3339)
	case map[string]any:
		for k, val := range tv {
			tv[k] = normalizeYAMLValue(val)
		}
		return tv
	case []any:
		for i, val := range tv {
			tv[i] = normalizeYAMLValue(val)
		}
		return tv
	default:
		return v
	}
}

func normalizeGroups(groups map[string][]string) map[string][]string {
	out := make(map[string][]string, len(groups))
	for group, wells := range groups {
		normalized := make([]string, 0, len(wells))
		for _, well := range wells {
			normalized = append(normalized, strings.ToUpper(strings.TrimSpace(well)))
		}
		out[strings.TrimSpace(group)] = normalized
	}
	return out
}

func normalizeSamples(samples map[string]string) map[string]string {
	out := make(map[string]string, len(samples))
	for well, sample := range samples {
		out[strings.ToUpper(strings.TrimSpace(well))] = strings.TrimSpace(sample)
	}
	return out
}

func normalizeRoles(roles map[string]string) map[string]string {
	out := make(map[string]string, len(roles))
	for well, role := range roles {
		out[strings.ToUpper(strings.TrimSpace(well))] = strings.TrimSpace(role)
	}
	return out
}

func normalizeReplicates(replicates map[string]int) map[string]int {
	out := make(map[string]int, len(replicates))
	for well, replicate := range replicates {
		out[strings.ToUpper(strings.TrimSpace(well))] = replicate
	}
	return out
}

func normalizeFactors(factors map[string]map[string]string) map[string]map[string]string {
	if len(factors) == 0 {
		return nil
	}
	out := make(map[string]map[string]string, len(factors))
	for dim, m := range factors {
		d := strings.TrimSpace(dim)
		sub := make(map[string]string, len(m))
		for well, val := range m {
			sub[strings.ToUpper(strings.TrimSpace(well))] = strings.TrimSpace(val)
		}
		out[d] = sub
	}
	return out
}

func normalizeWellList(wells []string) []string {
	if len(wells) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(wells))
	for _, w := range wells {
		nw := strings.ToUpper(strings.TrimSpace(w))
		if nw == "" || seen[nw] {
			continue
		}
		seen[nw] = true
		out = append(out, nw)
	}
	return out
}

func factorSignatureMap(factors map[string]map[string]string) map[string]string {
	perWell := map[string][]string{}
	for dim, m := range factors {
		d := strings.TrimSpace(dim)
		for well, val := range m {
			w := strings.ToUpper(strings.TrimSpace(well))
			perWell[w] = append(perWell[w], d+"="+strings.TrimSpace(val))
		}
	}
	out := make(map[string]string, len(perWell))
	for well, pairs := range perWell {
		sort.Strings(pairs)
		out[well] = strings.Join(pairs, "\x1f")
	}
	return out
}

func validatePlate(plate Plate) error {
	topo := strings.TrimSpace(plate.Topology)
	if topo == "" {
		topo = "plate"
	}
	geometry, ok := geometryForPlate(plate.Format, topo, plate.Rows, plate.Columns)
	if !ok {
		return fmt.Errorf("format %d is not a registered plate geometry", plate.Format)
	}
	if plate.Format == 0 {
		plate.Format = geometry.Format
	}
	if plate.Groups == nil {
		return fmt.Errorf("plate needs groups")
	}
	seen := map[string]string{}
	groups := make([]string, 0, len(plate.Groups))
	for group := range plate.Groups {
		if strings.TrimSpace(group) == "" {
			return fmt.Errorf("group name cannot be empty")
		}
		groups = append(groups, group)
	}
	sort.Strings(groups)
	for _, group := range groups {
		for _, well := range plate.Groups[group] {
			if !ValidPlateWell(well, topo, geometry.Rows, geometry.Columns) {
				return fmt.Errorf("well %q is outside %dx%d", well, geometry.Rows, geometry.Columns)
			}
			if owner, ok := seen[well]; ok {
				return fmt.Errorf("well %s is assigned to both %q and %q", well, owner, group)
			}
			seen[well] = group
		}
	}
	sampleByWell := map[string]string{}
	for well, sampleID := range plate.Samples {
		well = strings.ToUpper(strings.TrimSpace(well))
		if !ValidPlateWell(well, topo, geometry.Rows, geometry.Columns) {
			return fmt.Errorf("sample well %q is outside %dx%d", well, geometry.Rows, geometry.Columns)
		}
		if _, ok := seen[well]; !ok {
			return fmt.Errorf("sample well %s has no group assignment", well)
		}
		sampleID = strings.TrimSpace(sampleID)
		if sampleID == "" {
			return fmt.Errorf("sample ID for well %s cannot be empty", well)
		}
		if _, exists := sampleByWell[well]; exists {
			return fmt.Errorf("sample assignment for well %s is duplicated", well)
		}
		sampleByWell[well] = sampleID
	}
	for dim, m := range plate.Factors {
		d := strings.TrimSpace(dim)
		if d == "" {
			return fmt.Errorf("plate factor dimension name cannot be empty")
		}
		for well, val := range m {
			w := strings.ToUpper(strings.TrimSpace(well))
			if !ValidPlateWell(w, topo, geometry.Rows, geometry.Columns) {
				return fmt.Errorf("factor %q well %q is outside %dx%d", d, w, geometry.Rows, geometry.Columns)
			}
			if _, ok := seen[w]; !ok {
				return fmt.Errorf("factor %q well %s has no group assignment", d, w)
			}
			if strings.TrimSpace(val) == "" {
				return fmt.Errorf("factor %q value for well %s cannot be empty", d, w)
			}
		}
	}
	factorSigs := factorSignatureMap(plate.Factors)
	seenReplicates := map[string]string{}
	for well, replicate := range plate.Replicates {
		well = strings.ToUpper(strings.TrimSpace(well))
		if !ValidPlateWell(well, topo, geometry.Rows, geometry.Columns) {
			return fmt.Errorf("replicate well %q is outside %dx%d", well, geometry.Rows, geometry.Columns)
		}
		sampleID := sampleByWell[well]
		if sampleID == "" {
			return fmt.Errorf("replicate well %s has no sample ID", well)
		}
		if replicate < 1 {
			return fmt.Errorf("replicate for well %s must be positive", well)
		}
		key := fmt.Sprintf("%s\x00%s\x00%d", sampleID, factorSigs[well], replicate)
		if previous, exists := seenReplicates[key]; exists {
			return fmt.Errorf("sample %s replicate %d is assigned to both %s and %s", sampleID, replicate, previous, well)
		}
		seenReplicates[key] = well
	}
	for well, role := range plate.Roles {
		w := strings.ToUpper(strings.TrimSpace(well))
		if !ValidPlateWell(w, topo, geometry.Rows, geometry.Columns) {
			return fmt.Errorf("role well %q is outside %dx%d", w, geometry.Rows, geometry.Columns)
		}
		switch strings.TrimSpace(role) {
		case "sample", "blank", "edge_pbs", "vehicle", "positive_control", "negative_control", "standard", "ntc":
		default:
			return fmt.Errorf("invalid well role %q for %s", role, w)
		}
	}
	return nil
}

// PlateByID returns the parsed plate with the stable ID.
func (d *Document) PlateByID(id string) (*Plate, bool) {
	for i := range d.Modules {
		if d.Modules[i].ID == id && d.Modules[i].Plate != nil {
			return d.Modules[i].Plate, true
		}
	}
	return nil, false
}

// UpdatePlate replaces one plate's groups and rewrites only that fence body.
// The returned source is regenerated deterministically; parsing it again must
// yield the same plate.
func (d *Document) UpdatePlate(id string, groups map[string][]string) (string, error) {
	index := -1
	for i := range d.Modules {
		if d.Modules[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return "", fmt.Errorf("plate %q is not in this document", id)
	}
	module := d.Modules[index]
	if module.Plate == nil {
		return "", fmt.Errorf("module %q is not a plate", id)
	}
	previous := module.End
	plate := *module.Plate
	plate.Groups = normalizeGroups(groups)
	plate.ExcludedWells = normalizeWellList(plate.ExcludedWells)
	plate.PinnedWells = normalizeWellList(plate.PinnedWells)
	plate.FillOps = normalizeFillOps(plate.FillOps)
	plate.Overrides = normalizeCellOverrides(plate.Overrides)
	plate.CacheMeta = cloneMaterializeMeta(plate.CacheMeta)
	assigned := map[string]bool{}
	for _, ws := range plate.Groups {
		for _, w := range ws {
			assigned[w] = true
		}
	}
	pinnedSet := plate.EffectivePinnedWellSet()
	for w := range plate.Samples {
		if !assigned[w] && !pinnedSet[w] {
			delete(plate.Samples, w)
		}
	}
	for w := range plate.Replicates {
		if !assigned[w] && !pinnedSet[w] {
			delete(plate.Replicates, w)
		}
	}
	for w := range plate.Roles {
		if !assigned[w] && !pinnedSet[w] {
			delete(plate.Roles, w)
		}
	}
	for dim, m := range plate.Factors {
		for w := range m {
			if !assigned[w] && !pinnedSet[w] {
				delete(m, w)
			}
		}
		if len(m) == 0 {
			delete(plate.Factors, dim)
		}
	}
	if err := validatePlate(plate); err != nil {
		return "", err
	}
	var data map[string]any
	if err := yaml.Unmarshal([]byte(module.Body), &data); err != nil {
		return "", err
	}
	data["groups"] = plate.Groups
	if len(plate.Samples) > 0 {
		data["samples"] = plate.Samples
	} else {
		delete(data, "samples")
	}
	if len(plate.Replicates) > 0 {
		data["replicates"] = plate.Replicates
	} else {
		delete(data, "replicates")
	}
	if len(plate.Roles) > 0 {
		data["roles"] = plate.Roles
	} else {
		delete(data, "roles")
	}
	if len(plate.Factors) > 0 {
		data["factors"] = plate.Factors
	} else {
		delete(data, "factors")
	}
	raw, err := yaml.Marshal(data)
	if err != nil {
		return "", err
	}
	body := string(raw)
	source := d.Source[:module.Start] + body + d.Source[previous:]
	next, err := Parse(source)
	if err != nil {
		return "", err
	}
	d.Source = source
	d.Modules = next.Modules
	return source, nil
}

// UpdateModule merges properties into one module's fence body and rewrites
// only that fence. It re-parses the document, so invalid edits are rejected.
func (d *Document) UpdateModule(id string, properties map[string]any) (string, error) {
	return d.UpdateModuleWithDirective(id, "", "", properties)
}

// UpdateModuleWithDirective atomically applies property updates and sets/clears a
// zero-schema `# @<dirKey>: <dirVal>` directive line (when dirKey != "") inside the module fence.
func (d *Document) UpdateModuleWithDirective(id, dirKey, dirVal string, properties map[string]any) (string, error) {
	index := -1
	for i := range d.Modules {
		if d.Modules[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return "", fmt.Errorf("module %q is not in this document", id)
	}
	module := d.Modules[index]
	var data map[string]any
	if err := yaml.Unmarshal([]byte(module.Body), &data); err != nil {
		return "", err
	}
	if data == nil {
		data = map[string]any{}
	}
	for key, value := range properties {
		if value == nil {
			delete(data, key)
			continue
		}
		data[key] = value
	}
	raw, err := yaml.Marshal(data)
	if err != nil {
		return "", err
	}
	body := string(raw)
	dirBody := module.Body
	if strings.TrimSpace(dirKey) != "" {
		dirBody = stripModuleDirective(dirBody, dirKey)
		if strings.TrimSpace(dirVal) != "" {
			dirBody = fmt.Sprintf("# @%s: %s\n%s", strings.TrimSpace(dirKey), strings.TrimSpace(dirVal), dirBody)
		}
	}
	if dirs := leadingModuleDirectives(dirBody); dirs != "" {
		body = dirs + body
	}
	source := d.Source[:module.Start] + body + d.Source[module.End:]
	next, err := Parse(source)
	if err != nil {
		return "", err
	}
	d.Source = source
	d.Modules = next.Modules
	return source, nil
}

// WellGroups inverts the plate into one group per well.
func (p Plate) WellGroups() map[string]string {
	out := map[string]string{}
	for group, wells := range p.Groups {
		for _, well := range wells {
			out[well] = group
		}
	}
	return out
}

// GroupNames returns the groups in stable order.
func (p Plate) GroupNames() []string {
	names := make([]string, 0, len(p.Groups))
	for name := range p.Groups {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// FactorDimensions returns the sorted orthogonal factor/layer dimension names declared on the plate.
func (p Plate) FactorDimensions() []string {
	if len(p.Factors) == 0 && len(p.Layers) == 0 {
		return nil
	}
	seen := map[string]bool{}
	dims := make([]string, 0, len(p.Factors)+len(p.Layers))
	for dim, m := range p.Factors {
		if d := strings.TrimSpace(dim); d != "" && len(m) > 0 && !seen[d] {
			seen[d] = true
			dims = append(dims, d)
		}
	}
	for dim, m := range p.Layers {
		if d := strings.TrimSpace(dim); d != "" && len(m) > 0 && !seen[d] {
			seen[d] = true
			dims = append(dims, d)
		}
	}
	sort.Strings(dims)
	return dims
}

// WellFactors returns all factor/layer key->value annotations on well.
func (p Plate) WellFactors(well string) map[string]string {
	if len(p.Factors) == 0 && len(p.Layers) == 0 {
		return nil
	}
	w := strings.ToUpper(strings.TrimSpace(well))
	var out map[string]string
	for _, src := range []map[string]map[string]string{p.Factors, p.Layers} {
		for dim, m := range src {
			if val := strings.TrimSpace(m[w]); val != "" {
				if out == nil {
					out = map[string]string{}
				}
				out[dim] = val
			}
		}
	}
	return out
}

func validWell(well string, geometry Geometry) bool {
	return ValidPlateWell(well, "plate", geometry.Rows, geometry.Columns)
}

// ValidPlateWell validates well coordinates (A1..P24) or 1..N linear slot indices for non-plate topologies.
func ValidPlateWell(well, topology string, rows, cols int) bool {
	w := strings.ToUpper(strings.TrimSpace(well))
	if w == "" {
		return false
	}
	if len(w) >= 2 && w[0] >= 'A' && w[0] <= 'Z' {
		row := int(w[0] - 'A')
		if row >= 0 && row < rows {
			if col, err := strconv.Atoi(w[1:]); err == nil {
				return col >= 1 && col <= cols
			}
		}
	}
	if topology != "" && topology != "plate" {
		if idx, err := strconv.Atoi(w); err == nil {
			return idx >= 1 && idx <= rows*cols
		}
	}
	return false
}

// GroupInfo describes a canonical experimental group declared via group@1 or group_table@1.
type GroupInfo struct {
	ID               string
	Name             string
	Role             string
	Condition        string
	IndependentN     int
	TechnicalRepeats int
}

// GroupList collects all unique experimental groups declared in top-level group@1 and group_table@1 modules.
func (d *Document) GroupList() []GroupInfo {
	if d == nil {
		return nil
	}
	flat, _ := flattenModules(d.Modules)
	seen := map[string]bool{}
	var out []GroupInfo
	for _, m := range flat {
		switch m.Kind {
		case "group":
			if m.ID == "" || seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			indN, _ := numericValue(m.Data["independent_n"])
			techR, _ := numericValue(m.Data["technical_repeats"])
			out = append(out, GroupInfo{
				ID: m.ID, Name: textValue(m.Data, "name"), Role: textValue(m.Data, "role"),
				Condition: textValue(m.Data, "condition"), IndependentN: int(indN), TechnicalRepeats: int(techR),
			})
		case "group_table":
			rows, _ := m.Data["rows"].([]any)
			for _, raw := range rows {
				rm, _ := raw.(map[string]any)
				gid := textValue(rm, "id")
				if gid == "" || seen[gid] {
					continue
				}
				seen[gid] = true
				indN, _ := numericValue(rm["independent_n"])
				techR, _ := numericValue(rm["technical_repeats"])
				if techR == 0 {
					techR, _ = numericValue(rm["replicate_count"])
				}
				out = append(out, GroupInfo{
					ID: gid, Name: textValue(rm, "name"), Role: textValue(rm, "role"),
					Condition: textValue(rm, "condition"), IndependentN: int(indN), TechnicalRepeats: int(techR),
				})
			}
		}
	}
	for _, m := range flat {
		if m.Kind != "plate" {
			continue
		}
		if p, err := plateFromData(m.Data); err == nil {
			for _, g := range p.GroupNames() {
				if g == "" || seen[g] {
					continue
				}
				seen[g] = true
				out = append(out, GroupInfo{ID: g, Name: g})
			}
		}
	}
	return out
}

// MoveStepBlockToIndex reorders one inline block inside stepID's blocks[] list to toIndex
// directly in AsterML Markdown source and validates the result via Parse.
func MoveStepBlockToIndex(source, stepID, blockID string, toIndex int) (string, error) {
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
		seq, _ := data["blocks"].([]any)
		from := -1
		for i, raw := range seq {
			bm, _ := raw.(map[string]any)
			if textValue(bm, "id") == blockID {
				from = i
				break
			}
		}
		if from < 0 {
			return "", fmt.Errorf("step %q block %q does not exist", stepID, blockID)
		}
		if len(seq) <= 1 {
			return doc.Source, nil
		}
		if toIndex < 0 {
			toIndex = 0
		}
		if toIndex >= len(seq) {
			toIndex = len(seq) - 1
		}
		if from == toIndex {
			return doc.Source, nil
		}
		item := seq[from]
		without := append([]any{}, seq[:from]...)
		without = append(without, seq[from+1:]...)
		reordered := append([]any{}, without[:toIndex]...)
		reordered = append(reordered, item)
		reordered = append(reordered, without[toIndex:]...)
		data["blocks"] = reordered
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
	return "", fmt.Errorf("step %q does not exist", stepID)
}

// BudgetSummary summarizes document structure and timer duration budgets for the header bar.
type BudgetSummary struct {
	Steps           int
	ExecutableSteps int
	Groups          int
	Wells           int
	HandsOnSec      int
	TotalSpanSec    int
	HasOpenPhase    bool
}

// ComputeBudgetSummary calculates structural counts and timer budgets directly from AsterML v2 modules.
func ComputeBudgetSummary(doc *Document) BudgetSummary {
	if doc == nil {
		return BudgetSummary{}
	}
	var sum BudgetSummary
	sum.Groups = len(doc.GroupList())
	flat, _ := flattenModules(doc.Modules)
	stepHandsOn, stepSpan := 0, 0
	calHandsOn, calSpan := 0, 0
	for _, m := range flat {
		switch m.Kind {
		case "step":
			sum.Steps++
			exec := textValue(m.Data, "execution")
			if exec == "" || exec == "executable" {
				sum.ExecutableSteps++
			}
		case "plate":
			if p, err := plateFromData(m.Data); err == nil {
				sum.Wells += len(p.WellGroups())
			}
		case "timer":
			sec, span, open, _, _ := resolveTimerBudget(doc, m.Data)
			if IsScheduleCalendarTimer(m.Data) {
				calHandsOn += sec
				if span > calSpan {
					calSpan = span
				}
			} else {
				stepHandsOn += sec
				stepSpan += span
			}
			if open {
				sum.HasOpenPhase = true
			}
		}
	}
	sum.HandsOnSec = stepHandsOn
	if calHandsOn > sum.HandsOnSec {
		sum.HandsOnSec = calHandsOn
	}
	sum.TotalSpanSec = stepSpan
	if calSpan > sum.TotalSpanSec {
		sum.TotalSpanSec = calSpan
	}
	return sum
}

func extractParamRefKey(raw any, explicitRef string) string {
	for _, cand := range []string{explicitRef} {
		tr := strings.TrimSpace(cand)
		if strings.HasPrefix(tr, "@param.") {
			return strings.TrimSpace(strings.TrimPrefix(tr, "@param."))
		}
	}
	switch tv := raw.(type) {
	case string:
		tr := strings.TrimSpace(tv)
		if strings.HasPrefix(tr, "@param.") {
			return strings.TrimSpace(strings.TrimPrefix(tr, "@param."))
		}
	case map[string]any:
		if r := strings.TrimSpace(textValue(tv, "ref")); strings.HasPrefix(r, "@param.") {
			return strings.TrimSpace(strings.TrimPrefix(r, "@param."))
		}
		if s, ok := tv["value"].(string); ok {
			tr := strings.TrimSpace(s)
			if strings.HasPrefix(tr, "@param.") {
				return strings.TrimSpace(strings.TrimPrefix(tr, "@param."))
			}
		}
	}
	return ""
}

func resolveParamTimeSeconds(doc *Document, raw any, explicitRef string) (sec int, paramKey string, ok bool) {
	key := extractParamRefKey(raw, explicitRef)
	if key == "" || doc == nil {
		return 0, "", false
	}
	val, unit, found := docPlannedParamFloat(doc, key)
	if !found || val < 0 {
		return 0, key, false
	}
	if strings.TrimSpace(unit) == "" {
		unit = "min"
	}
	s, err := quantityIn(map[string]any{"value": val, "unit": unit}, "s")
	if err != nil || s < 0 {
		return 0, key, false
	}
	return int(s + 0.5), key, true
}

func isTimerInstanceLocked(data map[string]any) bool {
	if data == nil {
		return false
	}
	if strings.TrimSpace(textValue(data, "started_at")) != "" || strings.TrimSpace(textValue(data, "completed_at")) != "" {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(textValue(data, "status"))) {
	case "running", "paused", "completed":
		return true
	}
	if n, ok := numericValue(data["locked_duration_sec"]); ok && n > 0 {
		return true
	}
	return false
}

// resolveTimerBudget computes timer hands-on/span seconds, resolving `@param.*` ONLY for
// unstarted timer instances. Once a timer has started/paused/completed, its duration stays
// locked to the instance value so subsequent design parameter edits never mutate active/past runs.
func resolveTimerBudget(doc *Document, data map[string]any) (handsOn, span int, open bool, paramRef string, locked bool) {
	mode := textValue(data, "mode")
	isWait := strings.EqualFold(textValue(data, "action"), "wait")
	if isTimerInstanceLocked(data) {
		locked = true
		if n, ok := numericValue(data["locked_duration_sec"]); ok && n > 0 {
			sec := int(n + 0.5)
			if mode == "window" || isWait {
				return 0, sec, false, "", true
			}
			return sec, sec, false, "", true
		}
		h, sp, op := timerBudgetSec(data)
		return h, sp, op, "", true
	}
	if IsScheduleCalendarTimer(data) {
		h, sp, op := timerBudgetSec(data)
		return h, sp, op, "", false
	}
	switch mode {
	case "countdown":
		if sec, pKey, ok := resolveParamTimeSeconds(doc, data["duration"], textValue(data, "duration_ref")); ok {
			if isWait {
				return 0, sec, false, pKey, false
			}
			return sec, sec, false, pKey, false
		}
	case "window":
		if sec, pKey, ok := resolveParamTimeSeconds(doc, data["offset"], textValue(data, "offset_ref")); ok {
			return 0, sec, false, pKey, false
		}
	}
	h, sp, op := timerBudgetSec(data)
	return h, sp, op, "", false
}

func quantitySeconds(val any) int {
	v, err := quantityIn(val, "s")
	if err != nil || v <= 0 {
		return 0
	}
	return int(v + 0.5)
}

func timerBudgetSec(data map[string]any) (handsOn, span int, open bool) {
	if IsScheduleCalendarTimer(data) {
		cal, ok := ParseScheduleCalendarFromTimer(data)
		if !ok {
			return 0, 0, false
		}
		if len(cal.Events) == 0 {
			spanSec := cal.TotalDays * 86400
			if spanSec < 0 {
				spanSec = 0
			}
			return 0, spanSec, false
		}
		eval := EvaluateScheduleCalendar(cal)
		handsOnSec := 0
		lastEventSec := 0
		for _, ev := range cal.Events {
			evDurSec := ev.DurationMin * 60
			if evDurSec < 0 {
				evDurSec = 0
			}
			isEvWait := strings.EqualFold(ev.Action, "wait") ||
				strings.EqualFold(ev.EventKind, "wait") ||
				strings.EqualFold(ev.EventKind, "incubation")
			if !isEvWait {
				handsOnSec += evDurSec
			}
			if ev.DayOffset == eval.MaxDay && evDurSec > lastEventSec {
				lastEventSec = evDurSec
			}
		}
		spanSec := (eval.MaxDay-eval.MinDay)*86400 + lastEventSec
		if spanSec < handsOnSec {
			spanSec = handsOnSec
		}
		return handsOnSec, spanSec, false
	}
	isWait := strings.EqualFold(textValue(data, "action"), "wait")
	switch textValue(data, "mode") {
	case "countdown":
		s := quantitySeconds(data["duration"])
		if isWait {
			return 0, s, false
		}
		return s, s, false
	case "stopwatch":
		s := quantitySeconds(data["duration"])
		if isWait {
			return 0, s, s == 0
		}
		return s, s, s == 0
	case "cycle":
		rounds := 1
		if r, ok := numericValue(data["rounds"]); ok && r >= 1 {
			rounds = int(r)
		}
		perRoundHandsOn := 0
		perRoundSpan := 0
		phases, _ := data["phases"].([]any)
		for _, raw := range phases {
			ph, _ := raw.(map[string]any)
			if textValue(ph, "mode") == "open" {
				open = true
			}
			d := quantitySeconds(ph["duration"])
			perRoundSpan += d
			if !isWait && !strings.EqualFold(textValue(ph, "action"), "wait") {
				perRoundHandsOn += d
			}
		}
		return perRoundHandsOn * rounds, perRoundSpan * rounds, open
	case "window":
		off := quantitySeconds(data["offset"])
		if off == 0 {
			off = quantitySeconds(data["duration"])
		}
		return 0, off, false
	}
	return 0, 0, false
}
