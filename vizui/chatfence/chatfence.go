// Package chatfence provides AsterViz v3's shared Tern-inspired multi-format
// Markdown fence rendering pipeline built directly on mygo/ui/markdown.Options.
//
// Supported native chat fences (zero LLM JSON UI DSL, zero prompt tax):
//   - ```asterlab / ```asterml : native .md scientific block preview + 1-click Insert into Note
//   - ```mermaid               : native GPU vector diagram via mermaidview (responsive AutoDirection)
//   - ```svg                   : native GPU vector figure + auto backdrop plate + Source toggle + Zoom
//   - ```diff                  : semantic unified diff view via mygo/ui/editor.ParsePatch
//   - ```csv / ```tsv          : compact scrollable tabular preview (capped for UI smoothness)
//
// All fences share a uniform Tern-style calm figure chrome:
//   - streaming-safe via CodeBlockView.Open() (stays calm code while streaming, upgrades on close)
//   - graceful fallback to markdown.DefaultCodeBlock on parse error (never red error walls)
//   - strict AsterLab 90/10 monochrome tokens and 4px spacing grid
package chatfence

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/mermaid"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"golang.org/x/image/webp"
	"gopkg.in/yaml.v3"
)

// Config configures the shared chatfence Markdown extension bundle.
type Config struct {
	Tokens tokens.Tokens
	// OnInsertAsterML inserts a fenced scientific block into the active .md note.
	// Kept for backward compatibility; when OnInsertAsterMLChecked is also set,
	// OnInsertAsterMLChecked takes precedence so failed inserts (e.g. ModeLab
	// shield block) do not prematurely mark the card as inserted.
	OnInsertAsterML        func(fencedAsterML string)
	OnInsertAsterMLChecked func(fencedAsterML string) bool
	OnZoomSVG              func(svgSource string)
	OnOpenLink             func(dest string)
	OnAct                  func(action, targetURI string, params map[string]any)
	LoadImage              func(url string) (ui.ImageSource, error)

	// Native GPU Mermaid fence options (AsterCore/vizui/mermaidview).
	MermaidAssetsDir       string
	MermaidShowDotGrid     bool
	MermaidContainerWidth  float32 // Optional override for fixed-width drawers (e.g. 360)
	MermaidFallbackPNGOnly bool    // Forces PNG file export instead of clipboard image write
	OnExpandMermaid        func(sg *mermaid.SceneGraph, pal mermaid.Palette, source string)
	OnInsertMermaid        func(fencedMermaid string)
	OnInsertMermaidChecked func(fencedMermaid string) bool
	OnToast                func(message string)
}

// dispatchCardAction routes interactive card actions to cfg.OnAct when set,
// falling back to cfg.OnOpenLink(targetURI) for read-only hosts.
func dispatchCardAction(cfg Config, action, targetURI string, params map[string]any) {
	if cfg.OnAct != nil {
		cfg.OnAct(action, targetURI, params)
		return
	}
	if cfg.OnOpenLink != nil && strings.TrimSpace(targetURI) != "" {
		cfg.OnOpenLink(targetURI)
	}
}

// MediaArtifact describes a side-channel file produced by eval or read
// (modeled on Tern/OMP tern-media.ts: rendered by path, never base64-bloated).
type MediaArtifact struct {
	Path     string
	RelPath  string
	Kind     string // image | svg | pdf | html | data
	SizeByte int64
}

var (
	reCodeFileLine = regexp.MustCompile(`^([A-Za-z0-9_./-]+\.(?:md|csv|tsv|py|R|go|json|yaml|yml))(?::L?(\d+))?$`)
	reInternalID   = regexp.MustCompile(`(?i)\b(?:SC-\d+[a-z]*|blk[-_][a-z0-9_-]+)\b`)
)

// Apply attaches AsterViz v3 multi-format fence handlers, scientific CodeLink
// detection, and optional image loader onto opts (creating opts when nil).
func Apply(opts *markdown.Options, cfg Config) *markdown.Options {
	if opts == nil {
		opts = &markdown.Options{}
	}
	if opts.Code == nil {
		opts.Code = make(map[string]func(b *markdown.CodeBlockView))
	}
	opts.Code["asterlab"] = func(b *markdown.CodeBlockView) {
		renderAsterLabFence(b, cfg)
	}
	opts.Code["asterml"] = func(b *markdown.CodeBlockView) {
		renderAsterLabFence(b, cfg)
	}
	opts.Code["mermaid"] = func(b *markdown.CodeBlockView) {
		renderMermaidFence(b, cfg)
	}
	opts.Code["svg"] = func(b *markdown.CodeBlockView) {
		renderSVGFence(b, cfg)
	}
	opts.Code["diff"] = func(b *markdown.CodeBlockView) {
		renderDiffFence(b, cfg)
	}
	opts.Code["csv"] = func(b *markdown.CodeBlockView) {
		renderDelimitedFence(b, cfg, ',', "CSV 数据表")
	}
	opts.Code["tsv"] = func(b *markdown.CodeBlockView) {
		renderDelimitedFence(b, cfg, '\t', "TSV 数据表")
	}
	if cfg.OnOpenLink != nil && opts.OnLink == nil {
		onOpen := cfg.OnOpenLink
		opts.OnLink = func(url string) bool {
			onOpen(url)
			return true
		}
	}
	if cfg.LoadImage != nil && opts.LoadImage == nil {
		opts.LoadImage = cfg.LoadImage
	}
	if opts.CodeLink == nil {
		opts.CodeLink = ResolveScientificCodeLink
	}
	ApplyCalmTableMarkdownOpts(opts, cfg.Tokens)
	return opts
}

// ResolveScientificCodeLink turns inline code spans referencing scientific URIs
// (doi://, pmid://, vault://, pantry://, gallery://, run://, ui://, cfg://, etc.)
// or workspace file:line paths into clickable destinations.
func ResolveScientificCodeLink(code string) (string, bool) {
	c := strings.TrimSpace(code)
	if c == "" || strings.ContainsAny(c, " \t\r\n") {
		return "", false
	}
	lower := strings.ToLower(c)
	for _, prefix := range []string{
		"doi://", "pmid://", "pmc://", "vault://", "pantry://",
		"vivarium://", "calendar://", "reagent://", "timer://",
		"krt://", "source://", "rrid://",
		"gallery://", "run://", "ui://", "cfg://",
	} {
		if strings.HasPrefix(lower, prefix) && len(c) > len(prefix) {
			return c, true
		}
	}
	if m := reCodeFileLine.FindStringSubmatch(c); len(m) >= 2 {
		if len(m) >= 3 && m[2] != "" {
			return "vault://" + m[1] + "#L" + m[2], true
		}
		return "vault://" + m[1], true
	}
	return "", false
}

// ParsedAsterLabFence holds the parsed summary of a ```asterlab fence.
type ParsedAsterLabFence struct {
	OK          bool
	Kind        string
	KindLabel   string
	Title       string
	Data        map[string]any
	SummaryRows [][2]string
	ModuleCount int
	FencedBlock string
}

// ParseAsterLabFence parses raw YAML/AsterML text from a ```asterlab fence
// using AsterCore's authoritative resilient parser.
func ParseAsterLabFence(raw string) ParsedAsterLabFence {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ParsedAsterLabFence{}
	}
	fenced := "```asterlab\n" + trimmed + "\n```"
	doc, _ := asterdoc.ParseResilient(fenced)
	if doc == nil || len(doc.Modules) == 0 {
		doc2, _ := asterdoc.ParseResilient(trimmed)
		if doc2 != nil && len(doc2.Modules) > 0 {
			doc = doc2
		}
	}
	if doc != nil && len(doc.Modules) > 0 {
		mod := doc.Modules[0]
		label := friendlyModuleKindZH(mod.Kind)
		rawTitle := ""
		if mod.Data != nil {
			if t, ok := mod.Data["title"].(string); ok && strings.TrimSpace(t) != "" {
				rawTitle = t
			} else if n, ok := mod.Data["name"].(string); ok {
				rawTitle = n
			}
		}
		title := sanitizeDisplayText(rawTitle)
		if title == "" {
			title = label
		}
		rows := extractModulePreviewRows(&mod)
		return ParsedAsterLabFence{
			OK:          true,
			Kind:        mod.Kind,
			KindLabel:   label,
			Title:       title,
			Data:        mod.Data,
			SummaryRows: rows,
			ModuleCount: len(doc.Modules),
			FencedBlock: fenced,
		}
	}

	// Resilient fallback for concise LLM-authored ```asterlab YAML snippets
	// that omit boilerplate id/schema headers while specifying kind or type.
	var data map[string]any
	if err := yaml.Unmarshal([]byte(trimmed), &data); err != nil || len(data) == 0 {
		return ParsedAsterLabFence{FencedBlock: fenced}
	}
	kind, _ := data["kind"].(string)
	if kind == "" {
		kind, _ = data["type"].(string)
	}
	if strings.TrimSpace(kind) == "" {
		return ParsedAsterLabFence{FencedBlock: fenced}
	}
	mod := asterdoc.Module{Kind: kind, Data: data}
	label := friendlyModuleKindZH(mod.Kind)
	rawTitle, _ := data["title"].(string)
	if strings.TrimSpace(rawTitle) == "" {
		rawTitle, _ = data["name"].(string)
	}
	title := sanitizeDisplayText(rawTitle)
	if title == "" {
		title = label
	}
	return ParsedAsterLabFence{
		OK:          true,
		Kind:        mod.Kind,
		KindLabel:   label,
		Title:       title,
		Data:        data,
		SummaryRows: extractModulePreviewRows(&mod),
		ModuleCount: 1,
		FencedBlock: fenced,
	}
}

// IsInsertableAsterLabKind reports whether a ```asterlab fence kind represents
// an insertable .md document/protocol/plate/dilution/timer/schedule module
// rather than an ephemeral live-query or catalog card.
//
// Ephemeral live-query cards suppressed from showing "插入笔记":
//   - vivarium / animal_cohort / vivarium_select: live animal-facility cohort query
//     snapshot (acts on vivarium:// via "高亮选中" / "打开动物房", not an .md block).
//   - calendar_agenda / calendar: live cross-domain daily agenda / overlap query
//     snapshot (acts on calendar:// via "打开日历"; distinct from schedule_calendar,
//     which is a document-owned multi-day protocol timeline).
//   - krt_table: live workspace-aggregated STAR Methods Key Resources Table audit
//     (acts on krt:// via "打开 KRT", not a single-document .md module).
//   - antibody: live external/catalog antibody lookup card (acts on pantry:// via
//     "收入储藏室"; distinct from document-embedded datasheet / reagent_card specs).
//
// Document-insertable kinds that keep "插入笔记":
//   - plate / plate_map / plate_layout (maps to .md `plate` module)
//   - mass_volume / solid_prep / wv_prep / weigh_prep (solid weighing w/v prep)
//   - dilution / ratio_dilution / serial_dilution / mastermix / ratio_prep /
//     solution_prep / calculator / cell_seeding (maps to .md `calculator` / prep)
//   - timer / timer_plan (maps to .md `timer` / bench segments)
//   - protocol_brief / design_note (maps to .md `prose` / protocol section)
//   - datasheet / reagent_card (reagent spec embedded into protocol notes)
//   - schedule_calendar / schedule / timeline (maps to multi-day .md schedule)
//   - standard_curve / dose_response / gel_lanes / wb_membrane / thermocycler / pcr /
//     param_table / checklist / data_table / group_table / qc_gate & standard asterdoc kinds
func IsInsertableAsterLabKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "vivarium", "animal_cohort", "vivarium_select",
		"calendar_agenda", "calendar",
		"krt_table",
		"antibody":
		return false
	default:
		return true
	}
}

func friendlyModuleKindZH(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "plate", "plate_map", "plate_layout":
		return "孔板布局"
	case "mass_volume", "solid_prep", "wv_prep", "weigh_prep":
		return "称重配液"
	case "mastermix", "ratio_prep", "ratio_dilution", "solution_prep", "calculator", "dilution":
		return "配液计算"
	case "serial_dilution":
		return "梯度稀释"
	case "cell_seeding":
		return "细胞铺板"
	case "standard_curve":
		return "标准曲线"
	case "dose_response":
		return "量效曲线"
	case "gel_lanes":
		return "凝胶电泳"
	case "wb_membrane":
		return "WB 膜条带"
	case "thermocycler", "pcr":
		return "PCR 程序"
	case "schedule_calendar", "schedule", "timeline":
		return "多天日程"
	case "calendar_agenda", "calendar":
		return "日历日程"
	case "antibody":
		return "抗体说明书"
	case "datasheet", "reagent_card":
		return "试剂说明书"
	case "protocol_brief", "design_note":
		return "实验简报"
	case "vivarium", "animal_cohort", "vivarium_select":
		return "动物房筛选"
	case "timer_plan":
		return "分段计时"
	case "krt_table":
		return "关键资源表"
	case "param_table":
		return "实验参数"
	case "checklist":
		return "操作核查"
	case "timer":
		return "步骤计时"
	case "data_table":
		return "读数记录"
	case "group_table":
		return "实验分组"
	case "qc_gate":
		return "质控门槛"
	default:
		return "科学实验块"
	}
}

func sanitizeDisplayText(text string) string {
	cleaned := reInternalID.ReplaceAllString(text, "")
	return strings.TrimSpace(strings.Join(strings.Fields(cleaned), " "))
}

func extractModulePreviewRows(mod *asterdoc.Module) [][2]string {
	if mod == nil {
		return nil
	}
	var rows [][2]string
	if mod.Data != nil {
		keys := make([]string, 0, len(mod.Data))
		for k := range mod.Data {
			kl := strings.ToLower(k)
			if kl == "id" || kl == "type" || kl == "kind" || kl == "title" || kl == "block_id" || kl == "schema" {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if len(rows) >= 6 {
				break
			}
			val := formatCompactValue(mod.Data[k])
			if val == "" {
				continue
			}
			rows = append(rows, [2]string{friendlyFieldLabel(k), val})
		}
	}
	return rows
}

func friendlyFieldLabel(k string) string {
	switch strings.ToLower(k) {
	case "format":
		return "孔板规格"
	case "mode":
		return "模式"
	case "overage_pct", "overage":
		return "余量"
	case "replicates":
		return "重复数"
	case "groups":
		return "分组"
	case "steps":
		return "梯度步数"
	case "dilution_factor":
		return "稀释倍数"
	case "final_volume", "total_volume":
		return "终体积"
	case "solute", "solute_name":
		return "溶质"
	case "solvent", "solvent_name":
		return "溶剂"
	case "mass_needed":
		return "称取质量"
	case "target_pct":
		return "质量体积比 (w/v)"
	case "target_conc":
		return "目标浓度"
	case "storage":
		return "储存条件"
	case "notes":
		return "备注"
	case "duration":
		return "时长"
	case "temperature", "temp":
		return "温度"
	default:
		return k
	}
}

func formatCompactValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		x = strings.TrimSpace(x)
		switch strings.ToLower(x) {
		case "edge_pbs_moat", "edge_pbs":
			return "外圈 PBS 护城河孔"
		case "ratio_dilution":
			return "比例稀释"
		case "c1v1":
			return "浓度稀释 (C1V1)"
		case "mass_conc", "mass_volume":
			return "称量配制"
		case "molarity":
			return "摩尔浓度配制"
		case "minimal_waste":
			return "最少浪费模式"
		case "equal_volume_discard":
			return "等体积弃液模式"
		}
		if utf8.RuneCountInString(x) > 80 {
			return truncateRunes(x, 77)
		}
		return x
	case []any:
		return fmt.Sprintf("%d 项", len(x))
	case map[string]any:
		return fmt.Sprintf("%d 字段", len(x))
	default:
		return fmt.Sprintf("%v", x)
	}
}

var reFullCanvasRect = regexp.MustCompile(`(?i)<rect\b[^>]*width\s*=\s*["']100%["'][^>]*>`)

// PrepareSVGSrc normalizes an LLM-emitted SVG snippet (adds xmlns if absent)
// and validates it via MyGo's native vector SVG parser.
func PrepareSVGSrc(raw string) (*ui.SVG, string, error) {
	src := strings.TrimSpace(raw)
	if src == "" || !strings.Contains(strings.ToLower(src), "<svg") {
		return nil, src, fmt.Errorf("missing <svg> root element")
	}
	if !strings.Contains(src, "xmlns=") {
		src = strings.Replace(src, "<svg", `<svg xmlns="http://www.w3.org/2000/svg"`, 1)
	}
	parsed, err := ui.ParseSVG([]byte(src))
	if err != nil {
		return nil, src, err
	}
	return parsed, src, nil
}

// NeedsLightBackdrop detects dark-ink transparent SVGs that would become hard
// to read on a dark theme canvas (Tern Backdrop::of_svg heuristic).
func NeedsLightBackdrop(svgSrc string, darkMode bool) bool {
	if !darkMode {
		return false
	}
	low := strings.ToLower(svgSrc)
	hasDarkStroke := strings.Contains(low, `stroke="#000`) || strings.Contains(low, `stroke="black"`) ||
		strings.Contains(low, `fill="#000`) || strings.Contains(low, `fill="black"`) ||
		strings.Contains(low, `stroke="#1`) || strings.Contains(low, `stroke="#2`) ||
		strings.Contains(low, `stroke="#3`)
	hasExplicitBg := reFullCanvasRect.MatchString(svgSrc)
	return hasDarkStroke && !hasExplicitBg
}

// ParsedTable holds bounded CSV/TSV preview rows.
type ParsedTable struct {
	Headers   []string
	Rows      [][]string
	TotalRows int
	Truncated bool
}

// ParseDelimitedTable parses CSV or TSV text with a hard preview cap (20 rows, 12 cols)
// so large plate-reader exports stay fast in the chat stream.
func ParseDelimitedTable(raw string, comma rune, maxRows int) (ParsedTable, error) {
	if maxRows <= 0 {
		maxRows = 20
	}
	cleaned := strings.TrimPrefix(strings.TrimSpace(raw), "\ufeff")
	r := csv.NewReader(strings.NewReader(cleaned))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	records, err := r.ReadAll()
	if err != nil || len(records) == 0 {
		return ParsedTable{}, fmt.Errorf("invalid delimited table")
	}
	headers := records[0]
	if len(headers) > 12 {
		headers = headers[:12]
	}
	body := records[1:]
	total := len(body)
	truncated := false
	if len(body) > maxRows {
		body = body[:maxRows]
		truncated = true
	}
	trimmed := make([][]string, len(body))
	for i, row := range body {
		if len(row) > len(headers) {
			row = row[:len(headers)]
		}
		trimmed[i] = row
	}
	return ParsedTable{
		Headers:   headers,
		Rows:      trimmed,
		TotalRows: total,
		Truncated: truncated,
	}, nil
}

func renderAsterLabFence(b *markdown.CodeBlockView, cfg Config) {
	tok := cfg.Tokens
	showSource := ui.NewSignal(false)
	inserted := ui.NewSignal(false)

	ui.Dynamic(func() {
		if b.Open() {
			markdown.DefaultCodeBlock(b)
			return
		}
		parsed := ParseAsterLabFence(b.Code())
		if !parsed.OK {
			markdown.DefaultCodeBlock(b)
			return
		}
		title := parsed.KindLabel
		if parsed.Title != "" && parsed.Title != parsed.KindLabel {
			title = parsed.KindLabel + " · " + parsed.Title
		}
		renderFigureFrame(tok, fenceIconForKind(parsed.Kind), title, parsed.Kind, showSource, b, func() {
			renderGlobalCardHeaderActions(tok, parsed, cfg)
			hasInsert := cfg.OnInsertAsterMLChecked != nil || cfg.OnInsertAsterML != nil
			if hasInsert && IsInsertableAsterLabKind(parsed.Kind) {
				lbl := "插入笔记"
				ic := lucide.Plus()
				isDone := inserted.Get()
				if isDone {
					lbl = "已插入"
					ic = lucide.Check()
				}
				renderQuietHeaderBtn(tok, ic, lbl, isDone, func() {
					if cfg.OnInsertAsterMLChecked != nil {
						if cfg.OnInsertAsterMLChecked(parsed.FencedBlock) {
							inserted.Set(true)
						}
						return
					}
					cfg.OnInsertAsterML(parsed.FencedBlock)
					inserted.Set(true)
				})
			}
		}, func() {
			if showSource.Get() {
				markdown.DefaultCodeBlock(b)
				return
			}
			renderAsterLabVisualBody(tok, parsed, cfg)
		})
	})
}

// RenderAsterLabModuleCard renders a parsed asterdoc chat-card preview module
// (such as protocol_brief, mass_volume, ratio_dilution, plate_layout,
// schedule_calendar, timer_plan, vivarium, krt_table, or antibody) inside
// document preview surfaces using the exact same calm visual renderer as chat.
func RenderAsterLabModuleCard(kind string, data map[string]any, cfg Config) bool {
	k := strings.TrimSpace(kind)
	if k == "" && data != nil {
		if s, ok := data["kind"].(string); ok {
			k = strings.TrimSpace(s)
		} else if s, ok := data["type"].(string); ok {
			k = strings.TrimSpace(s)
		}
	}
	if k == "" || len(data) == 0 {
		return false
	}
	tok := cfg.Tokens
	if !tok.Text.IsSet() {
		tok = tokens.LightTokens()
		cfg.Tokens = tok
	}
	mod := asterdoc.Module{Kind: k, Data: data, CardPreview: true}
	label := friendlyModuleKindZH(k)
	rawTitle, _ := data["title"].(string)
	if strings.TrimSpace(rawTitle) == "" {
		rawTitle, _ = data["name"].(string)
	}
	title := sanitizeDisplayText(rawTitle)
	if title == "" {
		title = label
	}
	parsed := ParsedAsterLabFence{
		OK:          true,
		Kind:        k,
		KindLabel:   label,
		Title:       title,
		Data:        data,
		SummaryRows: extractModulePreviewRows(&mod),
		ModuleCount: 1,
	}
	headerTitle := parsed.KindLabel
	if parsed.Title != "" && parsed.Title != parsed.KindLabel {
		headerTitle = parsed.KindLabel + " · " + parsed.Title
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.Line2),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Background(tok.Fill1.Alpha(0.35)),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
		).Children(func() {
			if icon := fenceIconForKind(parsed.Kind); icon != nil {
				components.IconBoxSized(icon, tok.IconSm, tok.TextMuted)
			}
			ui.Text(headerTitle).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Medium),
				s.TextColor(tok.Text),
				s.Grow(1),
				s.MinWidth(96),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
		renderAsterLabVisualBody(tok, parsed, cfg)
	})
	return true
}

func renderSVGFence(b *markdown.CodeBlockView, cfg Config) {
	tok := cfg.Tokens
	showSource := ui.NewSignal(false)

	ui.Dynamic(func() {
		if b.Open() {
			markdown.DefaultCodeBlock(b)
			return
		}
		parsed, normalized, err := PrepareSVGSrc(b.Code())
		if err != nil || parsed == nil {
			markdown.DefaultCodeBlock(b)
			return
		}
		_, h := parsed.Size()
		if h <= 0 {
			h = 240
		}
		if h > 360 {
			h = 360
		}

		renderFigureFrame(tok, lucide.Shapes(), "矢量示意图", "svg", showSource, b, func() {
			if cfg.OnZoomSVG != nil {
				renderQuietHeaderBtn(tok, lucide.Maximize2(), "放大", false, func() {
					cfg.OnZoomSVG(normalized)
				})
			}
		}, func() {
			if showSource.Get() {
				markdown.DefaultCodeBlock(b)
				return
			}
			needsLight := NeedsLightBackdrop(normalized, tok.Dark)
			outerPad := float32(tok.Spacing12)
			if needsLight {
				// Soft inset warm paper plate inside dark card — avoids stark full-bleed white strip.
				ui.Box().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing8)),
					s.Background(tok.Surface),
				).Children(func() {
					ui.Box().Style(
						s.Width(s.Fill),
						s.Padding(float32(tok.Spacing12)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tokens.LightTokens().Canvas),
						s.BorderWidth(1),
						s.BorderColor(tok.Line1),
						s.Align(s.Center),
					).Children(func() {
						ui.Image(parsed.WithDark(false)).Style(
							s.MaxWidth(720),
							s.Height(h),
						)
					})
				})
				return
			}
			ui.Box().Style(
				s.Width(s.Fill),
				s.Padding(outerPad),
				s.Background(tok.Surface),
				s.Align(s.Center),
			).Children(func() {
				ui.Image(parsed.WithDark(tok.Dark)).Style(
					s.MaxWidth(720),
					s.Height(h),
				)
			})
		})
	})
}

func diffTitleFromRaw(raw string) string {
	var oldName, newName string
	for _, ln := range strings.Split(raw, "\n") {
		if strings.HasPrefix(ln, "--- ") && oldName == "" {
			oldName = strings.TrimSpace(strings.TrimPrefix(ln, "--- "))
		} else if strings.HasPrefix(ln, "+++ ") && newName == "" {
			newName = strings.TrimSpace(strings.TrimPrefix(ln, "+++ "))
		}
		if oldName != "" && newName != "" {
			break
		}
	}
	name := newName
	if name == "" || name == "/dev/null" {
		name = oldName
	}
	name = strings.TrimPrefix(name, "a/")
	name = strings.TrimPrefix(name, "b/")
	if idx := strings.IndexByte(name, '\t'); idx >= 0 {
		name = strings.TrimSpace(name[:idx])
	}
	if name != "" && name != "/dev/null" {
		return "变更对比 · " + name
	}
	return "变更对比"
}

func renderDiffFence(b *markdown.CodeBlockView, cfg Config) {
	tok := cfg.Tokens
	showSource := ui.NewSignal(false)

	ui.Dynamic(func() {
		if b.Open() {
			markdown.DefaultCodeBlock(b)
			return
		}
		raw := b.Code()
		files, err := editor.ParsePatch(raw)
		if err != nil || len(files) == 0 {
			if _, _, ok := extractDiffOldNew(raw); !ok {
				markdown.DefaultCodeBlock(b)
				return
			}
		}
		title := diffTitleFromRaw(raw)
		renderFigureFrame(tok, lucide.FileDiff(), title, "diff", showSource, b, nil, func() {
			if showSource.Get() {
				markdown.DefaultCodeBlock(b)
				return
			}
			ui.Box().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8)),
			).Children(func() {
				RenderDiffBlock(tok, raw)
			})
		})
	})
}

func renderDelimitedFence(b *markdown.CodeBlockView, cfg Config, comma rune, label string) {
	tok := cfg.Tokens
	showSource := ui.NewSignal(false)
	scrollState := ui.NewScrollState()
	cardKind := "csv"
	if comma == '\t' {
		cardKind = "tsv"
	}

	ui.Dynamic(func() {
		if b.Open() {
			markdown.DefaultCodeBlock(b)
			return
		}
		tbl, err := ParseDelimitedTable(b.Code(), comma, 20)
		if err != nil || len(tbl.Headers) == 0 {
			markdown.DefaultCodeBlock(b)
			return
		}
		renderFigureFrame(tok, lucide.Table(), fmt.Sprintf("%s（%d 行）", label, tbl.TotalRows), cardKind, showSource, b, nil, func() {
			if showSource.Get() {
				markdown.DefaultCodeBlock(b)
				return
			}
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8)),
				s.Gap(float32(tok.Spacing4)),
			).Children(func() {
				renderDelimitedTable(tok, tbl, scrollState)
				if tbl.Truncated {
					ui.Text(fmt.Sprintf("已展示前 %d 行（共 %d 行），可切换源码或点击「复制给 Excel/Prism」获取完整数据", len(tbl.Rows), tbl.TotalRows)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					)
				}
			})
		})
	})
}

const copyMorphResetDelay = 2 * time.Second

func trimTrailingNewline(src string) string {
	if strings.HasSuffix(src, "\r\n") {
		return strings.TrimSuffix(src, "\r\n")
	}
	return strings.TrimSuffix(src, "\n")
}

func renderFigureFrame(
	tok tokens.Tokens,
	icon *ui.SVG,
	title string,
	cardKind string,
	showSource *ui.Signal[bool],
	b *markdown.CodeBlockView,
	extraAction func(),
	body func(),
) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.Line2),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Background(tok.Fill1.Alpha(0.35)),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
		).Children(func() {
			if icon != nil {
				components.IconBoxSized(icon, tok.IconSm, tok.TextMuted)
			}
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Medium),
				s.TextColor(tok.Text),
				s.Grow(1),
				s.MinWidth(96),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
			if extraAction != nil {
				extraAction()
			}
			srcLabel := "源码"
			srcIcon := lucide.Code()
			if showSource.Get() {
				srcLabel = "预览"
				srcIcon = lucide.Eye()
			}
			renderQuietHeaderBtn(tok, srcIcon, srcLabel, showSource.Get(), func() {
				showSource.Set(!showSource.Get())
			})
			if b != nil {
				if tsv, ok := ExtractCardTSV(cardKind, b.Code()); ok {
					renderCopyHeaderBtn(tok, lucide.Table(), "复制给 Excel/Prism", "已复制", func() string {
						return tsv
					})
				}
				renderCopyHeaderBtn(tok, lucide.Copy(), "复制源码", "已复制", func() string {
					return trimTrailingNewline(b.Code())
				})
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
		body()
	})
}

func renderCopyHeaderBtn(tok tokens.Tokens, icon *ui.SVG, label, copiedLabel string, getText func() string) {
	copied := ui.NewSignal(false)
	c := ui.Current()
	var cancelReset func()
	ui.OnCleanup(func() {
		if cancelReset != nil {
			cancelReset()
			cancelReset = nil
		}
	})

	ui.Dynamic(func() {
		isCopied := copied.Get()
		btnLabel := label
		btnIcon := icon
		bg := s.Transparent
		txtColor := tok.TextMuted
		if isCopied {
			btnLabel = copiedLabel
			btnIcon = lucide.Check()
			bg = tok.SuccessBg
			txtColor = tok.SuccessText
		}
		ui.ButtonBase().
			Label(btnLabel).
			Style(
				s.Direction(s.Horizontal),
				s.Align(s.Center),
				s.NoShrink(true),
				s.Gap(float32(tok.Spacing4)),
				s.Padding(float32(tok.Spacing4)*0.75, float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(bg),
				s.BorderWidth(0),
				s.Hover(s.Background(tok.ElementHover)),
				s.Cursor(s.CursorPointer),
			).
			Children(func() {
				if btnIcon != nil {
					components.IconBoxSized(btnIcon, tok.IconSm, txtColor)
				}
				ui.Text(btnLabel).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Medium),
					s.TextColor(txtColor),
					s.SingleLine(true),
				)
			}).
			OnClick(func() {
				payload := ""
				if getText != nil {
					payload = getText()
				}
				ctx := ui.Current()
				if ctx == nil {
					ctx = c
				}
				if ctx != nil {
					ctx.WriteClipboard(payload)
				}
				copied.Set(true)
				if cancelReset != nil {
					cancelReset()
					cancelReset = nil
				}
				if ctx != nil {
					cancelReset = ctx.After(copyMorphResetDelay, func() {
						cancelReset = nil
						copied.Set(false)
					})
				}
			})
	})
}

const (
	maxMediaThumbFileBytes     = 16 << 20   // 16 MiB safety cap for inline thumbnail decoding
	maxMediaDelimitedFileBytes = 512 * 1024 // 512 KiB safety cap for direct disk CSV/TSV preview
	mediaDelimitedPreviewRows  = 12         // compact inline row cap in media strip
	mediaThumbMaxSide          = 480        // Retina-crisp bounded bitmap decode side
	mediaThumbCacheLimit       = 64
)

type mediaThumbCacheKey struct {
	path    string
	modNano int64
	size    int64
}

type mediaThumbEntry struct {
	src    ui.ImageSource
	svg    *ui.SVG
	svgRaw string
	ok     bool
}

type mediaDelimitedEntry struct {
	table    ParsedTable
	fullTSV  string
	comma    rune
	sizeByte int64
	ok       bool
}

var (
	mediaThumbMu        sync.RWMutex
	mediaThumbCache     = make(map[mediaThumbCacheKey]mediaThumbEntry)
	mediaDelimitedMu    sync.RWMutex
	mediaDelimitedCache = make(map[mediaThumbCacheKey]mediaDelimitedEntry)
)

func cleanMediaArtifactKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	norm := strings.ReplaceAll(trimmed, `\`, "/")
	cleaned := filepath.ToSlash(filepath.Clean(norm))
	cleaned = strings.TrimPrefix(cleaned, "./")
	if cleaned == "." {
		return ""
	}
	return cleaned
}

// DeduplicateMediaArtifacts normalizes artifact paths (TrimSpace, filepath.Clean,
// slash/relative normalization) so overwriting the same eval output file (e.g.
// figures/cck8_day6.png) never renders duplicate thumbnails side-by-side.
// When duplicates occur, the latest entry wins while preserving the visual order
// of the final unique paths.
func DeduplicateMediaArtifacts(artifacts []MediaArtifact) []MediaArtifact {
	if len(artifacts) == 0 {
		return nil
	}
	if len(artifacts) == 1 {
		return []MediaArtifact{artifacts[0]}
	}
	out := make([]MediaArtifact, 0, len(artifacts))
	idxByPath := make(map[string]int, len(artifacts))
	idxByRel := make(map[string]int, len(artifacts))

	for _, art := range artifacts {
		pKey := cleanMediaArtifactKey(art.Path)
		rKey := cleanMediaArtifactKey(art.RelPath)

		matchedIdx := -1
		if pKey != "" {
			if idx, ok := idxByPath[pKey]; ok {
				matchedIdx = idx
			}
		}
		if matchedIdx < 0 && rKey != "" {
			if idx, ok := idxByRel[rKey]; ok {
				prevPath := cleanMediaArtifactKey(out[idx].Path)
				// Match via RelPath when at least one side has no absolute Path
				// or both refer to the same canonical Path.
				if pKey == "" || prevPath == "" || prevPath == pKey {
					matchedIdx = idx
				}
			}
		}

		if matchedIdx >= 0 {
			updated := art
			if strings.TrimSpace(updated.Path) == "" && strings.TrimSpace(out[matchedIdx].Path) != "" {
				updated.Path = out[matchedIdx].Path
				pKey = cleanMediaArtifactKey(updated.Path)
			}
			out[matchedIdx] = updated
			if pKey != "" {
				idxByPath[pKey] = matchedIdx
			}
			if rKey != "" {
				idxByRel[rKey] = matchedIdx
			}
			continue
		}

		idx := len(out)
		out = append(out, art)
		if pKey != "" {
			idxByPath[pKey] = idx
		}
		if rKey != "" {
			idxByRel[rKey] = idx
		}
	}
	return out
}

// RenderMediaStrip renders side-channel files produced by eval (PNG/JPG/WebP/SVG/PDF/HTML/CSV/TSV)
// without injecting base64 into context. Artifacts are deduplicated by normalized path (latest wins).
// Existing local PNG/JPG/WebP/SVG files render as calm clickable thumbnail cards; local UTF-8
// CSV/TSV files (<= 512 KB) render as verifiable inline data preview cards with one-click Excel/Prism
// TSV copy; other or unreadable paths degrade gracefully to clickable attachment chips.
func RenderMediaStrip(tok tokens.Tokens, artifacts []MediaArtifact, onOpen func(MediaArtifact)) {
	unique := DeduplicateMediaArtifacts(artifacts)
	if len(unique) == 0 {
		return
	}

	type stripItem struct {
		art       MediaArtifact
		kind      string
		lbl       string
		sizeStr   string
		thumb     mediaThumbEntry
		delimited mediaDelimitedEntry
	}

	items := make([]stripItem, 0, len(unique))
	for _, a := range unique {
		art := a
		kind := effectiveMediaKind(art)
		lbl := strings.TrimSpace(art.RelPath)
		if lbl == "" {
			lbl = strings.TrimSpace(art.Path)
		}
		if lbl == "" {
			lbl = mediaKindLabelZH(kind)
		}
		sizeBytes := art.SizeByte
		delim := loadMediaDelimitedPreview(art)
		if delim.ok && sizeBytes <= 0 {
			sizeBytes = delim.sizeByte
		}
		var thumb mediaThumbEntry
		if !delim.ok {
			thumb = loadMediaArtifactThumbnail(art)
		}
		items = append(items, stripItem{
			art:       art,
			kind:      kind,
			lbl:       lbl,
			sizeStr:   formatMediaArtifactSize(sizeBytes),
			thumb:     thumb,
			delimited: delim,
		})
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		var rowBatch []stripItem
		flushRow := func() {
			if len(rowBatch) == 0 {
				return
			}
			batch := rowBatch
			rowBatch = nil
			ui.Row().Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Align(s.Start),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				for _, it := range batch {
					if it.thumb.ok && it.thumb.src != nil {
						renderMediaThumbnailCard(tok, it.art, it.kind, it.lbl, it.sizeStr, it.thumb, onOpen)
						continue
					}
					renderMediaAttachmentChip(tok, it.art, it.kind, it.lbl, it.sizeStr, onOpen)
				}
			})
		}

		for _, it := range items {
			if it.delimited.ok {
				flushRow()
				renderMediaDelimitedCard(tok, it.art, it.lbl, it.sizeStr, it.delimited, onOpen)
				continue
			}
			rowBatch = append(rowBatch, it)
		}
		flushRow()
	})
}

func renderMediaDelimitedCard(
	tok tokens.Tokens,
	art MediaArtifact,
	lbl, sizeStr string,
	entry mediaDelimitedEntry,
	onOpen func(MediaArtifact),
) {
	scrollState := ui.NewScrollState()
	meta := fmt.Sprintf("（%d 行）", entry.table.TotalRows)
	if sizeStr != "" {
		meta = fmt.Sprintf("（%d 行 · %s）", entry.table.TotalRows, sizeStr)
	}
	headerTitle := lbl + " " + meta

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.Line2),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Background(tok.Fill1.Alpha(0.35)),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
		).Children(func() {
			components.IconBoxSized(lucide.FileSpreadsheet(), tok.IconSm, tok.TextMuted)
			ui.Text(headerTitle).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Medium),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
				s.Grow(1),
				s.MinWidth(96),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
			renderCopyHeaderBtn(tok, lucide.Table(), "复制给 Excel/Prism", "已复制", func() string {
				return entry.fullTSV
			})
			renderQuietHeaderBtn(tok, lucide.ExternalLink(), "打开文件", false, func() {
				if onOpen != nil {
					onOpen(art)
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing8)),
			s.Gap(float32(tok.Spacing4)),
		).Children(func() {
			renderDelimitedTable(tok, entry.table, scrollState)
			if entry.table.Truncated {
				ui.Text(fmt.Sprintf("已展示前 %d 行（共 %d 行），点击「复制给 Excel/Prism」复制完整实测数据", len(entry.table.Rows), entry.table.TotalRows)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
				)
			}
		})
	})
}

func delimitedArtifactComma(art MediaArtifact) (rune, bool) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(art.Path)))
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(strings.TrimSpace(art.RelPath)))
	}
	switch ext {
	case ".csv":
		return ',', true
	case ".tsv":
		return '\t', true
	default:
		return 0, false
	}
}

func loadMediaDelimitedPreview(art MediaArtifact) mediaDelimitedEntry {
	path := strings.TrimSpace(art.Path)
	if path == "" {
		return mediaDelimitedEntry{}
	}
	comma, okExt := delimitedArtifactComma(art)
	if !okExt {
		return mediaDelimitedEntry{}
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxMediaDelimitedFileBytes {
		return mediaDelimitedEntry{}
	}
	key := mediaThumbCacheKey{
		path:    path,
		modNano: info.ModTime().UnixNano(),
		size:    info.Size(),
	}
	mediaDelimitedMu.RLock()
	if cached, ok := mediaDelimitedCache[key]; ok {
		mediaDelimitedMu.RUnlock()
		return cached
	}
	mediaDelimitedMu.RUnlock()

	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || !utf8.Valid(data) {
		return mediaDelimitedEntry{}
	}
	raw := string(data)
	tbl, err := ParseDelimitedTable(raw, comma, mediaDelimitedPreviewRows)
	if err != nil || len(tbl.Headers) == 0 {
		return mediaDelimitedEntry{}
	}
	fullTSV, okTSV := extractDelimitedTSV(strings.TrimSpace(raw), comma)
	if !okTSV || fullTSV == "" {
		return mediaDelimitedEntry{}
	}

	entry := mediaDelimitedEntry{
		table:    tbl,
		fullTSV:  fullTSV,
		comma:    comma,
		sizeByte: info.Size(),
		ok:       true,
	}

	mediaDelimitedMu.Lock()
	if len(mediaDelimitedCache) >= mediaThumbCacheLimit {
		mediaDelimitedCache = make(map[mediaThumbCacheKey]mediaDelimitedEntry, mediaThumbCacheLimit)
	}
	mediaDelimitedCache[key] = entry
	mediaDelimitedMu.Unlock()
	return entry
}

func renderMediaThumbnailCard(
	tok tokens.Tokens,
	art MediaArtifact,
	kind, lbl, sizeStr string,
	thumb mediaThumbEntry,
	onOpen func(MediaArtifact),
) {
	ui.ButtonBase().
		Label(fmt.Sprintf("%s · %s", mediaKindLabelZH(kind), lbl)).
		Style(
			s.Direction(s.Vertical),
			s.Width(188),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Surface),
			s.BorderWidth(1),
			s.BorderColor(tok.Line2),
			s.Hover(s.Background(tok.ElementHover), s.BorderColor(tok.Line3)),
			s.Overflow(s.Clip),
			s.Cursor(s.CursorPointer),
		).
		Children(func() {
			stageBg := tok.Fill1.Alpha(0.35)
			if thumb.svg != nil && NeedsLightBackdrop(thumb.svgRaw, tok.Dark) {
				stageBg = tokens.LightTokens().Canvas
			}
			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(108),
				s.Background(stageBg),
				s.Padding(float32(tok.Spacing4)),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Overflow(s.Clip),
			).Children(func() {
				if thumb.svg != nil {
					darkFlag := tok.Dark && !NeedsLightBackdrop(thumb.svgRaw, tok.Dark)
					ui.Image(thumb.svg.WithDark(darkFlag)).
						Fit(ui.Contain).
						Style(s.Width(s.Fill), s.Height(s.Fill))
					return
				}
				if bmp, ok := thumb.src.(*ui.Bitmap); ok && bmp != nil {
					ui.Image(bmp).
						Fit(ui.Contain).
						Style(s.Width(s.Fill), s.Height(s.Fill))
					return
				}
				src := thumb.src
				ui.Image(func() ui.ImageSource { return src }).
					Fit(ui.Contain).
					Style(s.Width(s.Fill), s.Height(s.Fill))
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing4)),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			).Children(func() {
				components.IconBoxSized(mediaKindIcon(kind), tok.IconSm, tok.TextMuted)
				ui.Text(lbl).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.Text),
					s.Grow(1),
					s.MinWidth(0),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
				if sizeStr != "" {
					ui.Text(sizeStr).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
					)
				}
			})
		}).
		OnClick(func() {
			if onOpen != nil {
				onOpen(art)
			}
		})
}

func renderMediaAttachmentChip(
	tok tokens.Tokens,
	art MediaArtifact,
	kind, lbl, sizeStr string,
	onOpen func(MediaArtifact),
) {
	ui.ButtonBase().
		Label(fmt.Sprintf("%s · %s", mediaKindLabelZH(kind), lbl)).
		Style(
			s.Direction(s.Horizontal),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
			s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Surface),
			s.BorderWidth(1),
			s.BorderColor(tok.Line2),
			s.Hover(s.Background(tok.ElementHover), s.BorderColor(tok.Line3)),
			s.Cursor(s.CursorPointer),
		).
		Children(func() {
			components.IconBoxSized(mediaKindIcon(kind), tok.IconSm, tok.TextMuted)
			ui.Text(mediaKindLabelZH(kind)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Medium),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
			)
			ui.Text("·").Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextPlaceholder),
				s.SingleLine(true),
			)
			ui.Text(lbl).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.Text),
				s.MaxWidth(260),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
			if sizeStr != "" {
				ui.Text(sizeStr).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
			}
		}).
		OnClick(func() {
			if onOpen != nil {
				onOpen(art)
			}
		})
}

func effectiveMediaKind(art MediaArtifact) string {
	if k := strings.ToLower(strings.TrimSpace(art.Kind)); k != "" {
		return k
	}
	ref := firstNonEmptyStr(art.Path, art.RelPath)
	switch strings.ToLower(filepath.Ext(ref)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return "image"
	case ".svg":
		return "svg"
	case ".pdf":
		return "pdf"
	case ".html", ".htm":
		return "html"
	case ".csv", ".tsv":
		return "data"
	default:
		return ""
	}
}

func isPreviewableMediaArtifact(kind, path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg":
		return true
	case "":
		return kind == "image" || kind == "svg"
	default:
		return false
	}
}

func loadMediaArtifactThumbnail(art MediaArtifact) mediaThumbEntry {
	path := strings.TrimSpace(art.Path)
	if path == "" {
		return mediaThumbEntry{}
	}
	kind := effectiveMediaKind(art)
	if !isPreviewableMediaArtifact(kind, path) {
		return mediaThumbEntry{}
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxMediaThumbFileBytes {
		return mediaThumbEntry{}
	}
	key := mediaThumbCacheKey{
		path:    path,
		modNano: info.ModTime().UnixNano(),
		size:    info.Size(),
	}
	mediaThumbMu.RLock()
	if cached, ok := mediaThumbCache[key]; ok {
		mediaThumbMu.RUnlock()
		return cached
	}
	mediaThumbMu.RUnlock()

	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return mediaThumbEntry{}
	}
	entry := decodeMediaThumbnail(path, kind, data)

	mediaThumbMu.Lock()
	if len(mediaThumbCache) >= mediaThumbCacheLimit {
		mediaThumbCache = make(map[mediaThumbCacheKey]mediaThumbEntry, mediaThumbCacheLimit)
	}
	mediaThumbCache[key] = entry
	mediaThumbMu.Unlock()
	return entry
}

func decodeMediaThumbnail(path, kind string, data []byte) (entry mediaThumbEntry) {
	defer func() {
		if recover() != nil {
			entry = mediaThumbEntry{}
		}
	}()
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".svg" || (kind == "svg" && looksLikeSVGData(data)) {
		svg, norm, err := PrepareSVGSrc(string(data))
		if err != nil || svg == nil {
			return mediaThumbEntry{}
		}
		return mediaThumbEntry{src: svg, svg: svg, svgRaw: norm, ok: true}
	}
	if ext == ".webp" || isWebPHeader(data) {
		img, err := webp.Decode(bytes.NewReader(data))
		if err != nil || img == nil || img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
			return mediaThumbEntry{}
		}
		return mediaThumbEntry{src: ui.NewBitmap(img), ok: true}
	}
	if bmp, err := ui.DecodeBitmapScaled(data, mediaThumbMaxSide); err == nil && bmp != nil {
		return mediaThumbEntry{src: bmp, ok: true}
	}
	if looksLikeSVGData(data) {
		if svg, norm, err := PrepareSVGSrc(string(data)); err == nil && svg != nil {
			return mediaThumbEntry{src: svg, svg: svg, svgRaw: norm, ok: true}
		}
	}
	return mediaThumbEntry{}
}

func isWebPHeader(data []byte) bool {
	return len(data) >= 12 &&
		string(data[0:4]) == "RIFF" &&
		string(data[8:12]) == "WEBP"
}

func looksLikeSVGData(data []byte) bool {
	n := len(data)
	if n > 512 {
		n = 512
	}
	return strings.Contains(strings.ToLower(string(data[:n])), "<svg")
}

func formatMediaArtifactSize(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024.0)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024.0*1024.0))
	}
}

func mediaKindLabelZH(kind string) string {
	switch strings.ToLower(kind) {
	case "image":
		return "图像"
	case "svg":
		return "矢量图"
	case "pdf":
		return "PDF"
	case "html":
		return "交互页"
	case "data":
		return "数据表"
	default:
		return "产物"
	}
}
