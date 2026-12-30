package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ContainerBindingOption describes a selectable container/plate target for bound calculators.
type ContainerBindingOption struct {
	ID          string
	Title       string
	WellCount   int
	Topology    string              // "plate" | "rack_1d" | "dish" | "cohort"
	LayerValues map[string][]string // e.g. "stain_panel": ["COL1", "OCN"]
}

// GroupBindingOption describes a selectable experimental group for ScopeSpecificGroups.
type GroupBindingOption struct {
	ID   string
	Name string
	Role string
}

func wave1Show(rev *ui.Signal[uint64], body func()) {
	if rev == nil {
		body()
		return
	}
	ui.DynamicOn(rev.Get, func(uint64) {
		body()
	})
}

func bumpRev(rev *ui.Signal[uint64]) {
	if rev != nil {
		rev.Set(rev.Peek() + 1)
	}
}

func safeCurrentContext() *ui.Context {
	defer func() { _ = recover() }()
	return ui.Current()
}

// wave1RunUnowned runs signal writes outside an active MyGo owned scope
// (component body, memo, or effect) while staying synchronous so host view
// builders observe up-to-date drafts on the very first frame. Outside a UI
// context it calls fn directly with zero reactive overhead.
func wave1RunUnowned(fn func()) {
	if fn == nil {
		return
	}
	if safeCurrentContext() == nil {
		fn()
		return
	}
	// Watch's apply callback runs untracked and outside the owned scope in MyGo;
	// reading a local signal keeps Watch.Static() false.
	gate := ui.NewSignal(false)
	ui.Watch(gate.Get, func(_, _ bool) {
		fn()
	})
}

func setSignalIfChanged[T comparable](sig *ui.Signal[T], next T) {
	if sig != nil && sig.Peek() != next {
		sig.Set(next)
	}
}

func wave1Pill(tok tokens.Tokens, label string, active bool, onClick func()) {
	wave1PillKey(tok, "", label, active, onClick)
}

func wave1InteractiveMicro(hoverBg s.Color) s.Attr {
	attrs := []s.Attr{
		s.Hover(s.Background(hoverBg)),
	}
	if motion.ReducedMotionEnabled() {
		attrs = append(attrs, ui.Animate(&ui.Transition{
			Animation: motion.MicroFade,
			Colors:    true,
		}))
		return s.Of(attrs...)
	}
	attrs = append(attrs,
		ui.Animate(&ui.Transition{
			Animation: motion.Micro,
			Colors:    true,
			Pose:      true,
		}),
		s.Pressed(s.Scale(0.97)),
	)
	return s.Of(attrs...)
}

type wave1SegmentOption struct {
	Key   string
	Label string
}

func wave1SegmentedSwitcher(tok tokens.Tokens, prefix, matchKey string, activeKey string, opts []wave1SegmentOption, onSelect func(string)) {
	ui.Row().Style(
		s.Wrap(true),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing4)),
		s.Padding(float32(tok.Spacing4)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.RecessedWell),
		s.BorderWidth(0),
	).Children(func() {
		for _, opt := range opts {
			o := opt
			active := activeKey == o.Key
			fg := tok.TextMuted
			weight := s.Medium
			if active {
				fg = tok.Text
				weight = s.Semibold
			}
			attrs := []s.Attr{
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(tok.InnerControlRadius(tok.Spacing4)),
				s.BorderWidth(0),
				s.Align(s.Center),
				s.Justify(s.Center),
				motion.TactilePress(),
			}
			if !active {
				attrs = append(attrs, s.Hover(s.Background(tok.GhostHover)))
			}
			btn := ui.ButtonBase().Key(fmt.Sprintf("%s:%s", prefix, o.Key)).Label(o.Label).Style(attrs...)
			btn.Children(func() {
				ui.Box().IgnoreInput(true).Style(
					s.Position(s.Absolute),
					s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				).Children(func() {
					ui.Show(func() bool { return active }, func() {
						ui.Box().IgnoreInput(true).Style(
							s.Position(s.Absolute),
							s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
							s.Radius(tok.InnerControlRadius(tok.Spacing4)),
							s.Background(tok.Surface),
							s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
							motion.SharedPillTransition(matchKey),
						)
					})
				})
				ui.Text(o.Label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(weight),
					s.TextColor(fg),
					s.SingleLine(true),
				)
			})
			if onSelect != nil {
				btn.OnClick(func() { onSelect(o.Key) })
			}
		}
	})
}

func wave1PillKey(tok tokens.Tokens, key, label string, active bool, onClick func()) {
	bg := tok.Elevated
	bd := tok.BorderSubtle
	bw := float32(1)
	fg := tok.Text
	hoverBg := tok.SelectedRow
	if active {
		bg = tok.InfoBg
		bd = s.Transparent
		bw = 0
		fg = tok.InfoText
		hoverBg = tok.InfoBg.Alpha(0.18)
	}
	btn := ui.ButtonBase().Label(label)
	if key != "" {
		btn.Key(key)
	}
	btn.Style(
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(bg),
		s.BorderWidth(bw),
		s.BorderColor(bd),
		s.Align(s.Center),
		s.Justify(s.Center),
		wave1InteractiveMicro(hoverBg),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Medium),
			s.TextColor(fg),
			s.SingleLine(true),
		)
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func wave1StatusBadge(tok tokens.Tokens, label, tone string) {
	bg, fg := tok.TextMuted.Alpha(0.08), tok.TextMuted
	var borderW float32
	borderCol := s.Transparent
	switch tone {
	case "ok", "ready", "success":
		bg, fg = tok.TextMuted.Alpha(0.08), tok.TextMuted
	case "warn", "warning", "draft":
		bg, fg = tok.TextMuted.Alpha(0.09), tok.Text
	case "danger", "error":
		bg, fg = tok.Text.Alpha(0.06), tok.Text
		borderW = 1
		borderCol = tok.BorderStrong
	case "info", "cobalt":
		bg, fg = tok.InfoBg, tok.InfoText
	case "accent":
		bg, fg = tok.TextMuted.Alpha(0.09), tok.Text
	}
	ui.Row().Style(
		s.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(bg),
		s.BorderWidth(borderW),
		s.BorderColor(borderCol),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.MaxWidth(s.Fill),
		s.MinWidth(0),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Medium),
			s.TextColor(fg),
			s.SingleLine(true),
			s.Ellipsis("…"),
			s.MinWidth(0),
			s.Shrink(1),
		)
	})
}

func wave1GroupSwatch(tok tokens.Tokens, role string, colorIdx int) s.Color {
	if strings.EqualFold(strings.TrimSpace(role), "blank") {
		return tok.TextMuted.Alpha(0.42)
	}
	if strings.EqualFold(strings.TrimSpace(role), "edge_pbs") {
		return tok.Border
	}
	pal := tokens.CategoricalPalette(tok.Dark)
	if len(pal) == 0 {
		return tok.Accent
	}
	idx := colorIdx % len(pal)
	if idx < 0 {
		idx = -idx
	}
	return pal[idx]
}

// WellRoleColor returns the registered scientific palette color for a well role
// (sample | standard | ntc | blank | positive_control | negative_control | vehicle).
func WellRoleColor(tok tokens.Tokens, role string) s.Color {
	pal := tokens.CategoricalPalette(tok.Dark)
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "blank", "edge_pbs":
		return tok.TextMuted.Alpha(0.42)
	case "vehicle":
		return tok.BorderStrong
	case "standard":
		if len(pal) > 3 {
			return pal[3]
		}
		return tok.Accent
	case "ntc", "negative_control":
		if len(pal) > 4 {
			return pal[4]
		}
		return tok.Danger
	case "positive_control":
		if len(pal) > 1 {
			return pal[1]
		}
		return tok.Success
	default:
		if len(pal) > 0 {
			return pal[0]
		}
		return tok.Accent
	}
}

func contrastInkOnFill(tok tokens.Tokens) s.Color {
	if tok.Dark {
		return tok.Text
	}
	return tok.Surface
}

// RenderPairedReplicateDots renders paired biological-unit clusters of technical-replicate dots,
// shared across AsterCore/vizui and AsterLab/mygo-run experimental group rows.
func RenderPairedReplicateDots(tok tokens.Tokens, indN, techR int, col s.Color) {
	if indN <= 0 && techR <= 0 {
		return
	}
	if indN <= 0 {
		indN = 1
	}
	if techR <= 0 {
		techR = 1
	}
	showBio := indN
	if showBio > 6 {
		showBio = 6
	}
	showTech := techR
	if showTech > 4 {
		showTech = 4
	}
	w := float32(showBio*(showTech*7+4) - 4)
	if w < 12 {
		w = 12
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(w), s.Height(float32(tok.Spacing12)), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
			x := r.X + 1
			cy := r.Y + r.H*0.5
			for b := 0; b < showBio; b++ {
				for t := 0; t < showTech; t++ {
					p.Fill(ui.Rect{X: x, Y: cy - 2.5, W: 5, H: 5}, col, 2.5)
					x += 7
				}
				x += 4
			}
		})
		if indN > 6 || techR > 4 {
			ui.Text(fmt.Sprintf("%d×%d", indN, techR)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
			)
		}
	})
}

func normalizeDensityTier(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "micro", "small", "medium", "large":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "medium"
	}
}

func normalizeCalcSourceMode(raw string, hasExplicitRef bool, manualCount int) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "manual":
		return "manual"
	case "bound":
		return "bound"
	}
	if !hasExplicitRef && manualCount > 0 {
		return "manual"
	}
	return "bound"
}

type wave1InputOpts struct {
	OnChange func(string)
	OnCommit func(string)
	OnFocus  func(bool)
}

func wave1CompactInput(key string, sig *ui.Signal[string], ph string, width float32, tok tokens.Tokens, onValid func(string)) {
	wave1CompactInputWith(key, sig, ph, width, tok, wave1InputOpts{
		OnChange: onValid,
		OnCommit: onValid,
	})
}

func wave1CompactInputWith(key string, sig *ui.Signal[string], ph string, width float32, tok tokens.Tokens, opts wave1InputOpts) {
	ti := ui.TextInputBase(sig).Placeholder(ph)
	if key != "" {
		ti.Key(key)
	}
	attrs := []s.Attr{
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.FocusVisible(s.BorderColor(tok.InfoText)),
		ui.Animate(&ui.Transition{Animation: motion.Effective(motion.Micro), Colors: true}),
		s.FontSize(float32(tok.TextData)),
		s.FontFeatures("tnum"),
		s.TextColor(tok.Text),
	}
	if width > 0 {
		attrs = append(attrs, s.Width(width), s.NoShrink(true))
	} else {
		attrs = append(attrs, s.MinWidth(84), s.Grow(1))
	}
	el := ti.Style(attrs...)
	el.OnChange(func() {
		if opts.OnChange != nil {
			opts.OnChange(sig.Peek())
		}
	})
	ti.OnSubmit(func() {
		if opts.OnCommit != nil {
			opts.OnCommit(sig.Peek())
		} else if opts.OnChange != nil {
			opts.OnChange(sig.Peek())
		}
	})
	el.OnFocus(func(focused bool) {
		if opts.OnFocus != nil {
			opts.OnFocus(focused)
		}
		if !focused && opts.OnCommit != nil {
			opts.OnCommit(sig.Peek())
		}
	})
}

// wave1FieldPair binds a field label and its fixed-width control into an atomic,
// non-splittable horizontal group (NoShrink) so parent Wrap rows never orphan a
// label on one line while its input drops to the next.
func wave1FieldPair(tok tokens.Tokens, label string, control func()) {
	ui.Row().Style(
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing4)),
		s.NoShrink(true),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
			s.SingleLine(true),
			s.NoShrink(true),
		)
		if control != nil {
			control()
		}
	})
}

// wave1GrowFieldPair binds a field label and a flexible (width==0) input into an
// atomic non-wrapping horizontal row that grows to fill available space while
// never splitting the label from its input across wrap lines.
func wave1GrowFieldPair(tok tokens.Tokens, label string, minWidth float32, control func()) {
	if minWidth <= 0 {
		minWidth = 160
	}
	ui.Row().Style(
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing4)),
		s.Grow(1),
		s.MinWidth(minWidth),
		s.MaxWidth(s.Fill),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
			s.SingleLine(true),
			s.NoShrink(true),
		)
		if control != nil {
			control()
		}
	})
}

func parseFiniteFloat(raw string) (float64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func trimDraftOnCommit(sig *ui.Signal[string]) string {
	if sig == nil {
		return ""
	}
	raw := sig.Peek()
	trimmed := strings.TrimSpace(raw)
	if trimmed != raw {
		sig.Set(trimmed)
	}
	return trimmed
}

// renderCalcBindingBar renders the interactive SourceMode ("关联容器" vs "独立手动"),
// Container selector, OperationTargetScope selector, Group chips, Explicit wells input, and Manual count input.
func renderCalcBindingBar(
	tok tokens.Tokens,
	prefix string,
	sourceMode string,
	targetRef *asterdoc.OperationTargetRef,
	containers []ContainerBindingOption,
	groups []GroupBindingOption,
	manualDraft *ui.Signal[string],
	explicitDraft *ui.Signal[string],
	onModeChange func(mode string),
	onSelectContainer func(id string),
	onSelectScope func(scope asterdoc.OperationTargetScope),
	onToggleGroup func(gid string),
	onExplicitWells func(raw string),
	onManualCount func(raw string),
	readOnly bool,
) {
	renderCalcBindingBarWithFocus(
		tok, prefix, sourceMode, targetRef, containers, groups,
		manualDraft, explicitDraft,
		onModeChange, onSelectContainer, onSelectScope, onToggleGroup,
		onExplicitWells, onManualCount, nil, readOnly,
	)
}

func renderCalcBindingBarWithFocus(
	tok tokens.Tokens,
	prefix string,
	sourceMode string,
	targetRef *asterdoc.OperationTargetRef,
	containers []ContainerBindingOption,
	groups []GroupBindingOption,
	manualDraft *ui.Signal[string],
	explicitDraft *ui.Signal[string],
	onModeChange func(mode string),
	onSelectContainer func(id string),
	onSelectScope func(scope asterdoc.OperationTargetScope),
	onToggleGroup func(gid string),
	onExplicitWells func(raw string),
	onManualCount func(raw string),
	onInputFocus func(key string, focused bool),
	readOnly bool,
) {
	if readOnly {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			activeSrc := "bound"
			if sourceMode == "manual" {
				activeSrc = "manual"
			}
			wave1FieldPair(tok, "计算来源", func() {
				wave1SegmentedSwitcher(tok, prefix+":src", prefix+":src-pill", activeSrc, []wave1SegmentOption{
					{Key: "bound", Label: "关联容器"},
					{Key: "manual", Label: "独立手动"},
				}, func(next string) {
					if onModeChange != nil {
						onModeChange(next)
					}
				})
			})

			if sourceMode == "manual" {
				if manualDraft != nil {
					k := prefix + ":manual-wells"
					wave1FieldPair(tok, "目标孔数", func() {
						wave1CompactInputWith(k, manualDraft, "12", 56, tok, wave1InputOpts{
							OnChange: onManualCount,
							OnCommit: func(raw string) {
								if _, ok := parseStrictPositiveInt(raw); ok {
									raw = trimDraftOnCommit(manualDraft)
								}
								if onManualCount != nil {
									onManualCount(raw)
								}
							},
							OnFocus: func(focused bool) {
								if onInputFocus != nil {
									onInputFocus(k, focused)
								}
							},
						})
					})
				}
			} else {
				for _, opt := range containers {
					opt := opt
					lbl := opt.Title
					if lbl == "" {
						lbl = opt.ID
					}
					if opt.WellCount > 0 {
						unit := "孔"
						if opt.Topology == "rack_1d" {
							unit = "区"
						}
						lbl = fmt.Sprintf("%s (%d%s)", lbl, opt.WellCount, unit)
					}
					active := targetRef != nil && targetRef.ContainerID == opt.ID
					wave1PillKey(tok, prefix+":plate:"+opt.ID, lbl, active, func() {
						if onSelectContainer != nil {
							onSelectContainer(opt.ID)
						}
					})
				}
			}
		})

		if sourceMode != "manual" && targetRef != nil {
			selectedTopo := ""
			for _, opt := range containers {
				if opt.ID == targetRef.ContainerID {
					selectedTopo = opt.Topology
					break
				}
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("目标作用域").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.NoShrink(true))
				type scopeOpt struct {
					scope asterdoc.OperationTargetScope
					label string
				}
				var scopes []scopeOpt
				if selectedTopo == "rack_1d" {
					scopes = []scopeOpt{
						{asterdoc.ScopeExcludeNegativeControls, "仅实验区(排除阴性对照)"},
						{asterdoc.ScopeAllActiveRegions, "全部区域(含阴性对照)"},
						{asterdoc.ScopeSpecificGroups, "指定组别"},
						{asterdoc.ScopeExplicitSelection, "指定区域"},
					}
				} else {
					scopes = []scopeOpt{
						{asterdoc.ScopeCellSeededWells, "含细胞孔"},
						{asterdoc.ScopeAllOccupiedWells, "全部占用孔"},
						{asterdoc.ScopeExcludeNegativeControls, "排除阴性对照"},
						{asterdoc.ScopeSpecificGroups, "指定组别"},
						{asterdoc.ScopeExplicitSelection, "手动孔位"},
					}
				}
				for _, sc := range scopes {
					sc := sc
					wave1PillKey(tok, prefix+":scope:"+string(sc.scope), sc.label, targetRef.Scope == sc.scope, func() {
						if onSelectScope != nil {
							onSelectScope(sc.scope)
						}
					})
				}
			})
			if targetRef.Scope == asterdoc.ScopeSpecificGroups && len(groups) > 0 {
				selected := map[string]bool{}
				for _, g := range targetRef.GroupIDs {
					selected[g] = true
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("已选组别").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.NoShrink(true))
					for _, g := range groups {
						g := g
						lbl := g.Name
						if lbl == "" {
							lbl = g.ID
						}
						wave1PillKey(tok, prefix+":grp:"+g.ID, lbl, selected[g.ID], func() {
							if onToggleGroup != nil {
								onToggleGroup(g.ID)
							}
						})
					}
				})
			}
			if targetRef.Scope == asterdoc.ScopeExplicitSelection && explicitDraft != nil {
				k := prefix + ":explicit-wells"
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					wave1GrowFieldPair(tok, "目标孔位", 160, func() {
						wave1CompactInputWith(k, explicitDraft, "如 B2, B3, C4", 0, tok, wave1InputOpts{
							OnChange: onExplicitWells,
							OnCommit: func(raw string) {
								if _, ok := parseWellCSV(raw); ok {
									raw = trimDraftOnCommit(explicitDraft)
								}
								if onExplicitWells != nil {
									onExplicitWells(raw)
								}
							},
							OnFocus: func(focused bool) {
								if onInputFocus != nil {
									onInputFocus(k, focused)
								}
							},
						})
					})
				})
			}
		}
	})
}

func formatWellCSV(wells []string) string {
	if len(wells) == 0 {
		return ""
	}
	out := make([]string, 0, len(wells))
	for _, w := range wells {
		nw := strings.ToUpper(strings.TrimSpace(w))
		if nw != "" {
			out = append(out, nw)
		}
	}
	return strings.Join(out, ", ")
}

func parseWellCSV(raw string) ([]string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, false
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';' || r == '、'
	})
	if len(fields) == 0 {
		return nil, false
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		w := strings.ToUpper(strings.TrimSpace(f))
		if idx, err := strconv.Atoi(w); err == nil && idx >= 1 && w == strconv.Itoa(idx) {
			if !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
			continue
		}
		if len(w) < 2 || w[0] < 'A' || w[0] > 'Z' {
			return nil, false
		}
		numPart := w[1:]
		col, err := strconv.Atoi(numPart)
		if err != nil || col <= 0 || numPart != strconv.Itoa(col) {
			return nil, false
		}
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out, len(out) > 0
}

func parseStrictPositiveInt(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// formatPipetteUL rounds pipette volumes to realistic bench instrument divisions:
// < 10 uL -> at most 2 decimals; >= 10 uL -> at most 1 decimal (SCI-001).
func formatPipetteUL(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	if math.Abs(v) < 1e-12 {
		return "0"
	}
	prec := 1
	if math.Abs(v) < 10 {
		prec = 2
	}
	out := strconv.FormatFloat(v, 'f', prec, 64)
	out = strings.TrimRight(out, "0")
	return strings.TrimRight(out, ".")
}

// formatMassBenchMG rounds masses for analytical balances (SCI-001):
// < 10 mg -> 2 decimals; 10-999.9 mg -> 1 decimal; >= 1000 mg -> g with 3 decimals.
func formatMassBenchMG(mg float64) string {
	if math.IsNaN(mg) || math.IsInf(mg, 0) {
		return "—"
	}
	if math.Abs(mg) < 1e-12 {
		return "0 mg"
	}
	if math.Abs(mg) >= 1000 {
		return fmt.Sprintf("%.3f g", mg/1000.0)
	}
	prec := 1
	if math.Abs(mg) < 10 {
		prec = 2
	}
	out := strconv.FormatFloat(mg, 'f', prec, 64)
	out = strings.TrimRight(strings.TrimRight(out, "0"), ".")
	return out + " mg"
}

// formatIntCommas formats an integer with thousands separators (e.g., 12000 -> "12,000").
func formatIntCommas(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	raw := strconv.FormatInt(n, 10)
	if len(raw) <= 3 {
		if neg {
			return "-" + raw
		}
		return raw
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := len(raw) % 3
	if rem > 0 {
		b.WriteString(raw[:rem])
		b.WriteByte(',')
	}
	for i := rem; i < len(raw); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(raw[i : i+3])
	}
	return b.String()
}

// formatVolumeSmart formats µL cleanly into µL or mL with bench-appropriate divisions (SCI-001).
func formatVolumeSmart(volUL float64) string {
	if math.IsNaN(volUL) || math.IsInf(volUL, 0) {
		return "—"
	}
	if math.Abs(volUL) >= 1000 {
		return fmt.Sprintf("%.2f mL", volUL/1000.0)
	}
	return formatPipetteUL(volUL) + " µL"
}

func formatConcScientific(cellsPerML float64) string {
	if cellsPerML <= 0 || math.IsNaN(cellsPerML) || math.IsInf(cellsPerML, 0) {
		return "0 cells/mL"
	}
	exp := int(math.Floor(math.Log10(cellsPerML)))
	mant := cellsPerML / math.Pow10(exp)
	sup := toSuperscriptInt(exp)
	return fmt.Sprintf("%.2f×10%s cells/mL", mant, sup)
}

func toSuperscriptInt(n int) string {
	digits := map[rune]rune{
		'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴',
		'5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹', '-': '⁻',
	}
	raw := fmt.Sprintf("%d", n)
	var b strings.Builder
	for _, ch := range raw {
		if r, ok := digits[ch]; ok {
			b.WriteRune(r)
		} else {
			b.WriteRune(ch)
		}
	}
	return b.String()
}

func formatIntComma(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	str := fmt.Sprintf("%d", n)
	if len(str) <= 3 {
		if neg {
			return "-" + str
		}
		return str
	}
	var parts []string
	for len(str) > 3 {
		parts = append([]string{str[len(str)-3:]}, parts...)
		str = str[:len(str)-3]
	}
	parts = append([]string{str}, parts...)
	out := strings.Join(parts, ",")
	if neg {
		return "-" + out
	}
	return out
}

func formatFloatComma(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return formatIntComma(int(math.Round(v)))
	}
	return fmt.Sprintf("%.1f", v)
}

// --- SCI-005.4 / SCI-005.5 Shared Structured-Grid & 3-Tier Bench Hierarchy Helpers ---

type wave1BenchCol struct {
	Label string
	Grow  float32
	Width float32
	End   bool
	Tier  string // "p1" | "p2" | "p3"
}

// wave1ParamStrip renders a single-border unified horizontal strip (or stacked column on mobile)
// separating core global parameters with hairline dividers instead of scattered floating boxes.
func wave1ParamStrip(tok tokens.Tokens, mobile bool, cells ...func()) {
	if len(cells) == 0 {
		return
	}
	attrs := []s.Attr{
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing8)),
	}
	if mobile {
		ui.Column().Style(attrs...).Children(func() {
			for i, cell := range cells {
				if i > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				}
				if cell != nil {
					cell()
				}
			}
		})
		return
	}
	attrs = append(attrs, s.Wrap(true), s.Align(s.Center))
	ui.Row().Style(attrs...).Children(func() {
		for i, cell := range cells {
			if i > 0 {
				ui.Box().Style(s.Width(1), s.Height(float32(tok.Spacing16)), s.Background(tok.HairlineDivider), s.NoShrink(true))
			}
			if cell != nil {
				cell()
			}
		}
	})
}

// wave1AdvDrawer renders a quiet collapsible secondary drawer for low-frequency calibration
// specs or optional P3 audit fields (SCI-005.4 / SCI-005.5).
func wave1AdvDrawer(tok tokens.Tokens, body func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.RecessedWell.Alpha(0.55)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Children(body)
}

// wave1P1Text renders a primary bench action value (bold ink, tabular numerals).
func wave1P1Text(tok tokens.Tokens, text string) ui.Element {
	return ui.Text(text).ContentTransition(motion.NumericRoll()).Style(
		s.FontSize(float32(tok.TextBody)),
		s.FontWeight(s.Bold),
		s.FontFeatures("tnum"),
		s.TextColor(tok.Text),
		s.SingleLine(true),
	)
}

// wave1P2Text renders a secondary target/context verification value (muted regular ink, tabular numerals).
func wave1P2Text(tok tokens.Tokens, text string) ui.Element {
	return ui.Text(text).ContentTransition(motion.NumericRoll()).Style(
		s.FontSize(float32(tok.TextMeta)),
		s.FontWeight(s.Regular),
		s.FontFeatures("tnum"),
		s.TextColor(tok.TextMuted),
		s.SingleLine(true),
	)
}

func wave1BenchTable(tok tokens.Tokens, body func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Children(body)
}

func wave1BenchTableHeader(tok tokens.Tokens, cols []wave1BenchCol) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Background(tok.Elevated),
	).Children(func() {
		for _, col := range cols {
			attrs := []s.Attr{s.MinWidth(0)}
			if col.Width > 0 {
				attrs = append(attrs, s.Width(col.Width), s.NoShrink(true))
			} else if col.Grow > 0 {
				attrs = append(attrs, s.Grow(col.Grow))
			} else {
				attrs = append(attrs, s.Grow(1))
			}
			if col.End {
				attrs = append(attrs, s.Justify(s.End))
			}
			fg := tok.TextMuted
			wt := s.Medium
			if col.Tier == "p1" {
				fg = tok.Text
				wt = s.Semibold
			}
			ui.Row().Style(attrs...).Children(func() {
				ui.Text(col.Label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(wt),
					s.TextColor(fg),
					s.SingleLine(true),
				)
			})
		}
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
}

func wave1BenchTableRow(tok tokens.Tokens, total bool, bg s.Color, body func()) {
	if total {
		bg = tok.Elevated
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Background(bg),
	).Children(body)
}

func wave1BenchSectionRow(tok tokens.Tokens, label string) {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
		s.Background(tok.Elevated),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(tok.TextMuted),
			s.SingleLine(true),
		)
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
}

// wave1DetailsToggle renders a calm P3 collapsible drawer toggle pill (SCI-005.5).
func wave1DetailsToggle(tok tokens.Tokens, key string, expanded bool, label string, onToggle func()) {
	if strings.TrimSpace(label) == "" {
		label = "推算明细"
	}
	txt := "▸ " + label
	if expanded {
		txt = "▾ 收起" + label
	}
	wave1PillKey(tok, key, txt, expanded, onToggle)
}

// wave1MobilePreviewGateBar renders the canonical mobile read-only preview banner
// and explicit full-screen/expanded edit toggle required by XC-2026-005 D-XC005-1.
func wave1MobilePreviewGateBar(tok tokens.Tokens, key string, expanded bool, onToggle func()) {
	if !expanded {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.RecessedWell),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Children(func() {
			ui.Text("只读预览 · 单指上下滚动文档").Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
				s.Grow(1),
				s.MinWidth(0),
			)
			wave1PillKey(tok, key, "打开全屏编辑", true, onToggle)
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.InfoBg),
		s.BorderWidth(0),
	).Children(func() {
		ui.Text("已进入全屏/展开编辑模式").Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Medium),
			s.TextColor(tok.InfoText),
			s.Grow(1),
			s.MinWidth(0),
		)
		wave1PillKey(tok, key+":close", "收起预览", false, onToggle)
	})
}

// wave1KPIItem renders a compact column-aligned KPI cell for wave1ParamStrip
// separating P1 action values (bold ink) from P2 context labels (muted).
func wave1KPIItem(tok tokens.Tokens, label, value string, p1 bool) {
	ui.Column().Style(s.Gap(float32(tok.Spacing4)*0.5), s.MinWidth(0)).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
			s.SingleLine(true),
		)
		if p1 {
			wave1P1Text(tok, value)
		} else {
			wave1P2Text(tok, value)
		}
	})
}
