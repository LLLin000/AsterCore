// Package chatfence provides AsterViz v3's shared Tern-inspired multi-format
// Markdown fence rendering pipeline built directly on mygo/ui/markdown.Options.
//
// Supported native chat fences (zero LLM JSON UI DSL, zero prompt tax):
//   - ```asterlab / ```asterml : native .asterml scientific block preview + 1-click Insert into Note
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
	"encoding/csv"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"gopkg.in/yaml.v3"
)

// Config configures the shared chatfence Markdown extension bundle.
type Config struct {
	Tokens          tokens.Tokens
	OnInsertAsterML func(fencedAsterML string)
	OnZoomSVG       func(svgSource string)
	OnOpenLink      func(dest string)
	LoadImage       func(url string) (ui.ImageSource, error)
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
	reCodeFileLine = regexp.MustCompile(`^([A-Za-z0-9_./-]+\.(?:asterml|md|csv|tsv|py|R|go|json|yaml|yml))(?::L?(\d+))?$`)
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
		opts.OnLink = cfg.OnOpenLink
	}
	if cfg.LoadImage != nil && opts.LoadImage == nil {
		opts.LoadImage = cfg.LoadImage
	}
	if opts.CodeLink == nil {
		opts.CodeLink = ResolveScientificCodeLink
	}
	return opts
}

// ResolveScientificCodeLink turns inline code spans referencing scientific URIs
// (doi://, pmid://, vault://, pantry://) or workspace file:line paths into
// clickable destinations.
func ResolveScientificCodeLink(code string) (string, bool) {
	c := strings.TrimSpace(code)
	if c == "" || strings.ContainsAny(c, " \t\n") {
		return "", false
	}
	for _, prefix := range []string{"doi://", "pmid://", "pmc://", "vault://", "pantry://", "vivarium://", "calendar://", "source://", "rrid://"} {
		if strings.HasPrefix(strings.ToLower(c), prefix) {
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
	KindLabel   string
	Title       string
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
			if t, ok := mod.Data["title"].(string); ok {
				rawTitle = t
			}
		}
		title := sanitizeDisplayText(rawTitle)
		if title == "" {
			title = label
		}
		rows := extractModulePreviewRows(&mod)
		return ParsedAsterLabFence{
			OK:          true,
			KindLabel:   label,
			Title:       title,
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
	title := sanitizeDisplayText(rawTitle)
	if title == "" {
		title = label
	}
	return ParsedAsterLabFence{
		OK:          true,
		KindLabel:   label,
		Title:       title,
		SummaryRows: extractModulePreviewRows(&mod),
		ModuleCount: 1,
		FencedBlock: fenced,
	}
}

func friendlyModuleKindZH(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "plate", "plate_map", "plate_layout":
		return "孔板布局"
	case "mastermix", "ratio_prep", "solution_prep", "calculator":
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
		case "mass_conc":
			return "称量配制"
		case "molarity":
			return "摩尔浓度配制"
		case "minimal_waste":
			return "最少浪费模式"
		case "equal_volume_discard":
			return "等体积弃液模式"
		}
		if len(x) > 80 {
			return x[:77] + "..."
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
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(raw)))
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
		renderFigureFrame(tok, parsed.KindLabel+" · "+parsed.Title, showSource, b, func() {
			if cfg.OnInsertAsterML != nil {
				lbl := "插入笔记"
				if inserted.Get() {
					lbl = "已插入"
				}
				ui.Button(lbl).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.Fill1),
					s.TextColor(tok.Text),
				).OnClick(func() {
					cfg.OnInsertAsterML(parsed.FencedBlock)
					inserted.Set(true)
				})
			}
		}, func() {
			if showSource.Get() {
				markdown.DefaultCodeBlock(b)
				return
			}
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing12)),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				for _, kv := range parsed.SummaryRows {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Gap(float32(tok.Spacing12)),
					).Children(func() {
						ui.Text(kv[0]).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
							s.MinWidth(84),
						)
						ui.Text(kv[1]).Style(
							s.FontSize(float32(tok.TextData)),
							s.TextColor(tok.Text),
						)
					})
				}
				if parsed.ModuleCount > 1 {
					ui.Text(fmt.Sprintf("包含 %d 个关联实验块", parsed.ModuleCount)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					)
				}
			})
		})
	})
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

		renderFigureFrame(tok, "矢量示意图", showSource, b, func() {
			if cfg.OnZoomSVG != nil {
				ui.Button("放大").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.Fill1),
					s.TextColor(tok.Text),
				).OnClick(func() {
					cfg.OnZoomSVG(normalized)
				})
			}
		}, func() {
			if showSource.Get() {
				markdown.DefaultCodeBlock(b)
				return
			}
			plateBg := tok.Surface
			if NeedsLightBackdrop(normalized, tok.Dark) {
				plateBg = tokens.LightTokens().Surface
			}
			ui.Box().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing12)),
				s.Background(plateBg),
				s.Align(s.Center),
			).Children(func() {
				ui.Image(parsed.WithDark(tok.Dark && !NeedsLightBackdrop(normalized, tok.Dark))).Style(
					s.MaxWidth(720),
					s.Height(h),
				)
			})
		})
	})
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
			markdown.DefaultCodeBlock(b)
			return
		}
		renderFigureFrame(tok, "变更对比", showSource, b, nil, func() {
			if showSource.Get() {
				markdown.DefaultCodeBlock(b)
				return
			}
			lines := strings.Split(strings.TrimRight(raw, "\r\n"), "\n")
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8)),
				s.Gap(float32(tok.Spacing4)),
			).Children(func() {
				for i, ln := range lines {
					if i >= 120 {
						ui.Text(fmt.Sprintf("... 另有 %d 行，可切换源码查看", len(lines)-i)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
						)
						break
					}
					clr := tok.Text
					switch {
					case strings.HasPrefix(ln, "+") && !strings.HasPrefix(ln, "+++"):
						clr = tok.SuccessText
					case strings.HasPrefix(ln, "-") && !strings.HasPrefix(ln, "---"):
						clr = tok.DangerText
					case strings.HasPrefix(ln, "@@") || strings.HasPrefix(ln, "---") || strings.HasPrefix(ln, "+++"):
						clr = tok.TextMuted
					}
					ui.Text(ln).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(clr),
					)
				}
			})
		})
	})
}

func renderDelimitedFence(b *markdown.CodeBlockView, cfg Config, comma rune, label string) {
	tok := cfg.Tokens
	showSource := ui.NewSignal(false)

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
		renderFigureFrame(tok, fmt.Sprintf("%s（%d 行）", label, tbl.TotalRows), showSource, b, nil, func() {
			if showSource.Get() {
				markdown.DefaultCodeBlock(b)
				return
			}
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8)),
				s.Gap(float32(tok.Spacing4)),
			).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Background(tok.Fill1),
					s.Gap(float32(tok.Spacing12)),
				).Children(func() {
					for _, h := range tbl.Headers {
						ui.Text(h).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.Text),
							s.MinWidth(64),
						)
					}
				})
				for _, row := range tbl.Rows {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Gap(float32(tok.Spacing12)),
					).Children(func() {
						for _, cell := range row {
							ui.Text(cell).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.TextColor(tok.TextMuted),
								s.MinWidth(64),
							)
						}
					})
				}
				if tbl.Truncated {
					ui.Text(fmt.Sprintf("已展示前 %d 行（共 %d 行），可切换源码查看完整数据", len(tbl.Rows), tbl.TotalRows)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					)
				}
			})
		})
	})
}

func renderFigureFrame(
	tok tokens.Tokens,
	title string,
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
		s.BorderColor(tok.BorderSubtle),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
				s.Grow(1),
			)
			if extraAction != nil {
				extraAction()
			}
			srcLabel := "源码"
			if showSource.Get() {
				srcLabel = "预览"
			}
			ui.Button(srcLabel).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Fill1),
				s.TextColor(tok.Text),
			).OnClick(func() {
				showSource.Set(!showSource.Get())
			})
			if b != nil {
				b.CopyButton()
			}
		})
		body()
	})
}

// RenderMediaStrip renders side-channel files produced by eval (PNG/SVG/PDF/HTML/CSV)
// as calm clickable attachment chips/cards without injecting base64 into context.
func RenderMediaStrip(tok tokens.Tokens, artifacts []MediaArtifact, onOpen func(MediaArtifact)) {
	if len(artifacts) == 0 {
		return
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for _, a := range artifacts {
			art := a
			lbl := art.RelPath
			if lbl == "" {
				lbl = art.Path
			}
			ui.Button(fmt.Sprintf("%s · %s", mediaKindLabelZH(art.Kind), lbl)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Fill1),
				s.TextColor(tok.Text),
			).OnClick(func() {
				if onOpen != nil {
					onOpen(art)
				}
			})
		}
	})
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
