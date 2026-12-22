// Package asterviz_atoms renders AsterViz ir.DocumentIR trees into calm,
// token-strict MyGo ui.Element trees using the 6 RenderCtx cascade laws,
// AsterUI/geo Layer 1 vector primitives, AsterUI/geo/interact Layer 2 direct
// manipulation controls, and Tern dynamic rendering guardrails.
//
// Note on MyGo v1.0.0-beta.14 types: ui.View is the window-root builder
// function func(func()) *ui.Content; individual composable views are ui.Element.
package asterviz_atoms

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/vizui/labsticker"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Tern dynamic rendering cardinality caps protecting arbitrary Agent-composed trees.
const (
	MaxMetricStrip   = 5
	MaxLegendPills   = 12
	MaxTabs          = 4
	MaxPreviewRows   = 10
	MaxFooterButtons = 2
)

// Density maps the 4 semantic zoom tiers onto RenderCtx cascade morphs.
type Density uint8

const (
	DensityChip      Density = iota // <= 28px inline chip / micro summary (ir.DensityMicro)
	DensityCompact                    // Chat / sidebar summary (ir.DensityCompact)
	DensityBody                       // Notebook reading card (ir.DensityBody)
	DensityWorkspace                  // Full interactive sheet (ir.DensityOperate)
)

// String returns the canonical readable name for d.
func (d Density) String() string {
	switch d {
	case DensityChip:
		return "chip"
	case DensityCompact:
		return "compact"
	case DensityBody:
		return "body"
	case DensityWorkspace:
		return "workspace"
	default:
		return "body"
	}
}

// DensityFromIR converts an ir.DensityLevel into a renderer Density.
func DensityFromIR(level ir.DensityLevel) Density {
	switch level {
	case ir.DensityMicro:
		return DensityChip
	case ir.DensityCompact:
		return DensityCompact
	case ir.DensityOperate:
		return DensityWorkspace
	default:
		return DensityBody
	}
}

// ToIR returns the corresponding ir.DensityLevel.
func (d Density) ToIR() ir.DensityLevel {
	switch d {
	case DensityChip:
		return ir.DensityMicro
	case DensityCompact:
		return ir.DensityCompact
	case DensityWorkspace:
		return ir.DensityOperate
	default:
		return ir.DensityBody
	}
}

// EvalReader decouples asterviz_atoms from any concrete runtime.Engine implementation.
// *runtime.Engine or any test mock satisfies this interface trivially.
type EvalReader interface {
	GetState(id string) (any, bool)
	GetDerived(id string) (any, bool)
	ReadDoc(ref string) (any, bool)
	Diagnostics() []string
}

// Host wires interactive gestures, state mutations, actions, and native L3 blocks
// back to the embedding application without coupling to AsterCore runtime internals.
type Host interface {
	DispatchAction(actionID string, payload map[string]any)
	SetState(stateID string, value any)
	DragHooks(bindingRef string) interact.DragHooks[float64]
	RenderL3Block(blockID string, blockKind string, ctx RenderCtx) ui.Element
	Controller() *interact.SessionController
}

// RenderCtx carries the 6 cascade laws through an ir.DocumentIR traversal.
// Agents and DocumentIR never pass hex colors, pixel paddings, borders, or font sizes.
type RenderCtx struct {
	Tok          tokens.Tokens
	Density      Density
	Mode         ir.Mode
	SurfaceDepth int     // 0 = porcelain surface, 1 = borderless fill, 2+ = hairline-only
	InGlass      bool    // Tern inside-glass remap: opaque surfaces demote to Fill washes
	ParentKind   string  // "row" | "column" | "grid" | "card" | "callout" | "tabs" | "split" | "section"
	ParentRadius float32 // Outer corner radius for tokens.ConcentricRadius
	SiblingCount int
	SiblingIndex int
	ReadOnly     bool
	MotionOK     bool

	Doc    *ir.DocumentIR
	Reader EvalReader
	Host   Host

	Depth   int             // Structural recursion guard against ir.MaxDepth
	Visited map[string]bool // Cycle guard for graph traversal
}

// RenderOption configures the root RenderCtx for RenderDocumentIR.
type RenderOption func(*RenderCtx)

// WithDensity sets the root semantic density tier.
func WithDensity(d Density) RenderOption {
	return func(c *RenderCtx) { c.Density = d }
}

// WithIRDensity sets the root density directly from an ir.DensityLevel.
func WithIRDensity(level ir.DensityLevel) RenderOption {
	return func(c *RenderCtx) { c.Density = DensityFromIR(level) }
}

// WithMode sets the authoring/reading surface mode. Reading and Review default to ReadOnly.
func WithMode(m ir.Mode) RenderOption {
	return func(c *RenderCtx) {
		c.Mode = m
		if m == ir.ModeReading || m == ir.ModeReview {
			c.ReadOnly = true
		}
	}
}

// WithSurfaceDepth sets the initial Law 1 nesting depth.
func WithSurfaceDepth(depth int) RenderOption {
	return func(c *RenderCtx) {
		if depth >= 0 {
			c.SurfaceDepth = depth
		}
	}
}

// WithInGlass activates Tern's inside-glass surface ladder remap.
func WithInGlass(inGlass bool) RenderOption {
	return func(c *RenderCtx) { c.InGlass = inGlass }
}

// WithReadOnly locks interactive controls against mutations.
func WithReadOnly(readOnly bool) RenderOption {
	return func(c *RenderCtx) { c.ReadOnly = readOnly }
}

// WithMotion controls animation eligibility (respecting ReduceMotion).
func WithMotion(ok bool) RenderOption {
	return func(c *RenderCtx) { c.MotionOK = ok }
}

// NewRenderCtx builds a default RenderCtx with all 6 cascade laws initialized.
func NewRenderCtx(tok tokens.Tokens, doc *ir.DocumentIR, reader EvalReader, host Host, opts ...RenderOption) RenderCtx {
	ctx := RenderCtx{
		Tok:      tok,
		Density:  DensityBody,
		Mode:     ir.ModeDesign,
		MotionOK: true,
		Doc:      doc,
		Reader:   reader,
		Host:     host,
		Visited:  map[string]bool{},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&ctx)
		}
	}
	return ctx
}

// ChildCtx derives a child context preserving cascade laws while updating parent metadata.
func (c RenderCtx) ChildCtx(parentKind string, siblingIdx, siblingCount int) RenderCtx {
	next := c
	next.ParentKind = parentKind
	next.SiblingIndex = siblingIdx
	next.SiblingCount = siblingCount
	next.Depth++
	return next
}

// DeeperCtx increments SurfaceDepth and computes the concentric inner radius for Law 1.
func (c RenderCtx) DeeperCtx(parentKind string, outerRadius, pad float32) RenderCtx {
	next := c
	next.ParentKind = parentKind
	next.SurfaceDepth++
	next.ParentRadius = tokens.ConcentricRadius(outerRadius, pad)
	next.Depth++
	return next
}

// WithNodeDensity applies a node-level LayoutOverride.Density without breaking root limits.
func (c RenderCtx) WithNodeDensity(override ir.DensityLevel) RenderCtx {
	if override == "" || !override.Valid() {
		return c
	}
	next := c
	next.Density = DensityFromIR(override)
	return next
}

// SurfaceRadius returns the effective outer radius for a container at ctx.SurfaceDepth.
func SurfaceRadius(ctx RenderCtx) float32 {
	if ctx.SurfaceDepth <= 0 {
		return float32(ctx.Tok.PanelRadius)
	}
	if ctx.SurfaceDepth == 1 {
		base := ctx.ParentRadius
		if base <= 0 {
			base = float32(ctx.Tok.PanelRadius)
		}
		return tokens.ConcentricRadius(base, float32(ctx.Tok.Spacing8))
	}
	return 0
}

// SurfaceStyle applies Law 1 (SurfaceDepth 0 -> 1 -> 2+) and Tern's inside-glass remap.
// Depth 0 inside glass demotes opaque tok.Surface to translucent tok.Fill1 so cards never
// punch solid rectangles out of blurred glass sheets.
func SurfaceStyle(ctx RenderCtx) s.Attr {
	tok := ctx.Tok
	switch {
	case ctx.SurfaceDepth <= 0:
		bg := tok.Surface
		if ctx.InGlass {
			bg = tok.Fill1
			return s.Of(
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(tok.Line1),
				s.Radius(float32(tok.PanelRadius)),
			)
		}
		shadow := s.Shadow(
			s.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient},
			s.BoxShadow{Y: 6, Blur: 18, Color: tok.ShadowColor.Alpha(0.24)},
		)
		return s.Of(
			s.Background(bg),
			tokens.TopLitBorder(tok, 1),
			s.Radius(float32(tok.PanelRadius)),
			shadow,
		)
	case ctx.SurfaceDepth == 1:
		bg := tok.Fill1
		if tok.Dark || ctx.InGlass {
			bg = tok.Fill2
		}
		return s.Of(
			s.Background(bg),
			s.BorderWidth(0),
			s.Radius(SurfaceRadius(ctx)),
		)
	default:
		return s.Of(
			s.Background(s.Transparent),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(tok.HairlineDivider),
			s.Radius(0),
		)
	}
}

// CardPaddingForDensity returns strict 4px-grid inner padding tokens for cards.
func CardPaddingForDensity(ctx RenderCtx) float32 {
	if ctx.SurfaceDepth >= 2 {
		return 0
	}
	switch ctx.Density {
	case DensityChip:
		return float32(ctx.Tok.Spacing4)
	case DensityCompact:
		return float32(ctx.Tok.Spacing8)
	case DensityWorkspace:
		return float32(ctx.Tok.Spacing20)
	default:
		if ctx.SurfaceDepth == 1 {
			return float32(ctx.Tok.Spacing12)
		}
		return float32(ctx.Tok.Spacing16)
	}
}

// GapForDensity snaps an optional numeric gap prop onto the strict 4px spacing grid.
func GapForDensity(ctx RenderCtx, explicit float64, hasExplicit bool) float32 {
	tok := ctx.Tok
	if hasExplicit && !math.IsNaN(explicit) && !math.IsInf(explicit, 0) {
		switch {
		case explicit <= 4:
			return float32(tok.Spacing4)
		case explicit <= 8:
			return float32(tok.Spacing8)
		case explicit <= 12:
			return float32(tok.Spacing12)
		case explicit <= 16:
			return float32(tok.Spacing16)
		case explicit <= 20:
			return float32(tok.Spacing20)
		default:
			return float32(tok.Spacing24)
		}
	}
	switch ctx.Density {
	case DensityChip:
		return float32(tok.Spacing4)
	case DensityCompact:
		return float32(tok.Spacing8)
	case DensityWorkspace:
		return float32(tok.Spacing16)
	default:
		return float32(tok.Spacing12)
	}
}

// ControlHeight returns the token-bound control height for the current density.
func ControlHeight(ctx RenderCtx) float32 {
	switch ctx.Density {
	case DensityChip:
		return float32(ctx.Tok.IconBoxSize)
	case DensityCompact:
		return float32(ctx.Tok.RowHeight)
	case DensityWorkspace:
		return float32(ctx.Tok.ButtonHeight)
	default:
		return float32(ctx.Tok.ButtonHeight)
	}
}

// ToneColor maps semantic IR tones onto tokens.Tokens (Law 3 — zero hardcoded Hex).
// Decision 2.A: "ok"/"done" defaults to quiet monochrome tok.TextMuted unless qcPass is true.
func ToneColor(tok tokens.Tokens, tone string, qcPass bool) s.Color {
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "accent", "primary", "active", "info":
		return tok.Accent
	case "ok", "done", "pass", "success", "ready":
		if qcPass {
			return tok.Success
		}
		return tok.TextMuted.Alpha(0.72)
	case "warn", "warning", "caution", "blocked", "overdue":
		return tok.Warning
	case "error", "danger", "fail", "critical":
		return tok.Danger
	default:
		return tok.TextMuted
	}
}

// ToneStatusState maps semantic tones onto geo.StatusState.
func ToneStatusState(tone string) geo.StatusState {
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "draft":
		return geo.StatusDraft
	case "planned", "pending", "idle":
		return geo.StatusPlanned
	case "active", "running", "accent", "info":
		return geo.StatusActive
	case "ok", "done", "pass", "success", "ready":
		return geo.StatusDone
	case "excluded", "skipped":
		return geo.StatusExcluded
	case "warn", "warning", "blocked", "overdue":
		return geo.StatusBlocked
	case "error", "danger", "fail", "critical":
		return geo.StatusDanger
	case "locked":
		return geo.StatusLocked
	default:
		return geo.StatusPlanned
	}
}

// PresetLiquidPalette derives a reagent liquid ramp strictly from tokens.Tokens
// so 2A Cold Porcelain stays free of AI blue while 2B/2C/2D carry their material hues.
func PresetLiquidPalette(tok tokens.Tokens, tone string) labsticker.LiquidPalette {
	var base s.Color
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "warn", "warning", "amber":
		base = tok.Warning
	case "error", "danger", "rose":
		base = tok.Danger
	case "ok", "success", "emerald":
		base = tok.Success
	case "pbs", "info":
		base = tok.InfoText
	case "cat0", "cat1", "cat2", "cat3", "cat4", "cat5", "cat6", "cat7":
		idx, _ := strconv.Atoi(strings.TrimPrefix(strings.ToLower(tone), "cat"))
		pal := tokens.CategoricalPalette(tok.Dark)
		base = pal[idx%len(pal)]
	default:
		base = tok.Accent
		if tok.Preset == tokens.PresetPaper && !tok.Dark {
			// Machined titanium wash for 2A Cold Porcelain (0% AI blue).
			base = tok.TextMuted.Mix(tok.Accent, 0.25)
		}
	}
	if tok.Dark {
		// Soften glass-backed fluid contrast in darkrooms.
		return labsticker.LiquidPalette{
			Top:      base.Mix(tok.Surface, 0.28).Alpha(0.72),
			Mid:      base.Alpha(0.68),
			Bottom:   base.Mix(tok.Canvas, 0.36).Alpha(0.78),
			Meniscus: base.Mix(tok.Text, 0.42).Alpha(0.76),
			Stroke:   base.Mix(tok.Text, 0.22).Alpha(0.65),
		}
	}
	return labsticker.LiquidPalette{
		Top:      base.Mix(tok.Surface, 0.56),
		Mid:      base,
		Bottom:   base.Mix(tok.Text, 0.22),
		Meniscus: base.Mix(tok.Surface, 0.76),
		Stroke:   base.Mix(tok.Text, 0.32),
	}
}

// resolveRef resolves "$state.x", "$derived.x", "$doc.x", or bare state/derived ids.
func resolveRef(ref string, ctx RenderCtx) (any, bool) {
	r := strings.TrimSpace(ref)
	if r == "" {
		return nil, false
	}
	if ctx.Reader != nil {
		switch {
		case strings.HasPrefix(r, "$state."):
			return ctx.Reader.GetState(strings.TrimPrefix(r, "$state."))
		case strings.HasPrefix(r, "$derived."):
			return ctx.Reader.GetDerived(strings.TrimPrefix(r, "$derived."))
		case strings.HasPrefix(r, "$doc."):
			return ctx.Reader.ReadDoc(strings.TrimPrefix(r, "$doc."))
		case strings.HasPrefix(r, "$data."):
			return ctx.Reader.ReadDoc(r)
		case strings.HasPrefix(r, "state."):
			return ctx.Reader.GetState(strings.TrimPrefix(r, "state."))
		case strings.HasPrefix(r, "derived."):
			return ctx.Reader.GetDerived(strings.TrimPrefix(r, "derived."))
		case strings.HasPrefix(r, "doc."):
			return ctx.Reader.ReadDoc(strings.TrimPrefix(r, "doc."))
		}
	}
	if ctx.Doc != nil {
		key := strings.TrimPrefix(strings.TrimPrefix(r, "$state."), "state.")
		for _, st := range ctx.Doc.StateDecls {
			if st.ID == key {
				return st.Value, true
			}
		}
		dkey := strings.TrimPrefix(strings.TrimPrefix(r, "$derived."), "derived.")
		for _, dd := range ctx.Doc.DerivedDecls {
			if dd.ID == dkey {
				return dd.Expr, true
			}
		}
	}
	return nil, false
}

// interpolateTemplate expands inline "${$state.foo}" or "{{state.foo}}" placeholders.
func interpolateTemplate(raw string, ctx RenderCtx) string {
	if !strings.Contains(raw, "$") && !strings.Contains(raw, "{{") {
		return raw
	}
	if strings.HasPrefix(raw, "$state.") || strings.HasPrefix(raw, "$derived.") || strings.HasPrefix(raw, "$doc.") {
		if v, ok := resolveRef(raw, ctx); ok {
			return formatAny(v)
		}
		return ""
	}
	out := raw
	for i := 0; i < 8; i++ {
		start := strings.Index(out, "{{")
		if start < 0 {
			break
		}
		end := strings.Index(out[start+2:], "}}")
		if end < 0 {
			break
		}
		expr := strings.TrimSpace(out[start+2 : start+2+end])
		repl := "—"
		if v, ok := resolveRef(expr, ctx); ok {
			repl = formatAny(v)
		}
		out = out[:start] + repl + out[start+2+end+2:]
	}
	return out
}

func resolveProp(node *ir.ComponentInstance, key string, ctx RenderCtx) (any, bool) {
	if node == nil {
		return nil, false
	}
	if ref, ok := node.Bindings[key]; ok && strings.TrimSpace(ref) != "" {
		if v, found := resolveRef(ref, ctx); found {
			return v, true
		}
	}
	if v, ok := node.LocalState[key]; ok {
		return v, true
	}
	if v, ok := node.Props[key]; ok {
		if sVal, isStr := v.(string); isStr && (strings.HasPrefix(sVal, "$state.") || strings.HasPrefix(sVal, "$derived.") || strings.HasPrefix(sVal, "$doc.")) {
			if resolved, found := resolveRef(sVal, ctx); found {
				return resolved, true
			}
		}
		return v, true
	}
	return nil, false
}

func propString(node *ir.ComponentInstance, key string, ctx RenderCtx, fallback string) string {
	v, ok := resolveProp(node, key, ctx)
	if !ok || v == nil {
		return fallback
	}
	str := formatAny(v)
	if str == "" {
		return fallback
	}
	return interpolateTemplate(str, ctx)
}

func propFloat(node *ir.ComponentInstance, key string, ctx RenderCtx) (float64, bool) {
	v, ok := resolveProp(node, key, ctx)
	if !ok || v == nil {
		return 0, false
	}
	return toFloat64(v)
}

func propBool(node *ir.ComponentInstance, key string, ctx RenderCtx, fallback bool) bool {
	v, ok := resolveProp(node, key, ctx)
	if !ok || v == nil {
		return fallback
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		low := strings.ToLower(strings.TrimSpace(x))
		if low == "true" || low == "1" || low == "yes" {
			return true
		}
		if low == "false" || low == "0" || low == "no" {
			return false
		}
	case int:
		return x != 0
	case float64:
		return x != 0
	}
	return fallback
}

func propStringSlice(node *ir.ComponentInstance, key string, ctx RenderCtx) []string {
	v, ok := resolveProp(node, key, ctx)
	if !ok || v == nil {
		return nil
	}
	switch x := v.(type) {
	case []string:
		return append([]string(nil), x...)
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if item != nil {
				out = append(out, formatAny(item))
			}
		}
		return out
	case string:
		if strings.TrimSpace(x) == "" {
			return nil
		}
		return []string{x}
	default:
		return nil
	}
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, false
		}
		return x, true
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case map[string]any:
		if val, ok := x["value"]; ok {
			return toFloat64(val)
		}
	}
	return 0, false
}

func formatQuantity(v any, unit string) string {
	if m, ok := v.(map[string]any); ok {
		valStr := formatAny(m["value"])
		u := formatAny(m["unit"])
		if u == "" {
			u = unit
		}
		if valStr == "" {
			return ""
		}
		if u != "" {
			return valStr + " " + u
		}
		return valStr
	}
	valStr := formatAny(v)
	if valStr == "" {
		return ""
	}
	if unit != "" && !strings.HasSuffix(valStr, unit) {
		return valStr + " " + unit
	}
	return valStr
}

func formatAny(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return ""
		}
		if x == math.Trunc(x) && math.Abs(x) < 1e12 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'g', 4, 64)
	case float32:
		return formatAny(float64(x))
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case map[string]any:
		if val, ok := x["value"]; ok {
			u := formatAny(x["unit"])
			return formatQuantity(val, u)
		}
		return ""
	default:
		return fmt.Sprintf("%v", x)
	}
}

func bindingStateID(node *ir.ComponentInstance, key string) string {
	if node == nil {
		return ""
	}
	if ref, ok := node.Bindings[key]; ok && strings.TrimSpace(ref) != "" {
		r := strings.TrimSpace(ref)
		r = strings.TrimPrefix(r, "$state.")
		r = strings.TrimPrefix(r, "state.")
		return r
	}
	return node.ID + "." + key
}

func bindingRawRef(node *ir.ComponentInstance, key string) string {
	if node == nil {
		return ""
	}
	if ref, ok := node.Bindings[key]; ok && strings.TrimSpace(ref) != "" {
		return strings.TrimSpace(ref)
	}
	return "$state." + node.ID + "." + key
}

func findStateDecl(doc *ir.DocumentIR, id string) (ir.StateDecl, bool) {
	if doc == nil {
		return ir.StateDecl{}, false
	}
	clean := strings.TrimPrefix(strings.TrimPrefix(id, "$state."), "state.")
	for _, st := range doc.StateDecls {
		if st.ID == clean {
			return st, true
		}
	}
	return ir.StateDecl{}, false
}

func sortedSlotIDs(node *ir.ComponentInstance, slot string) []string {
	if node == nil || len(node.SlotChildren) == 0 {
		return nil
	}
	if ids, ok := node.SlotChildren[slot]; ok {
		return ids
	}
	return nil
}

func containerChildIDs(node *ir.ComponentInstance) []string {
	if node == nil || len(node.SlotChildren) == 0 {
		return nil
	}
	for _, key := range []string{"children", "blocks", "content"} {
		if ids, ok := node.SlotChildren[key]; ok {
			return ids
		}
	}
	keys := make([]string, 0, len(node.SlotChildren))
	for k := range node.SlotChildren {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		out = append(out, node.SlotChildren[k]...)
	}
	return out
}

func lookupNode(doc *ir.DocumentIR, id string) *ir.ComponentInstance {
	if doc == nil || id == "" {
		return nil
	}
	return doc.Nodes[id]
}

// NodeIsVoid reports whether a node produces zero visual output (Tern .sf-void rule),
// allowing parent containers to drop wrappers and phantom gaps before emitting elements.
func NodeIsVoid(doc *ir.DocumentIR, node *ir.ComponentInstance, ctx RenderCtx) bool {
	if node == nil || node.Layout.Hidden {
		return true
	}
	if ctx.Depth > ir.MaxDepth || (ctx.Visited != nil && ctx.Visited[node.ID]) {
		return true
	}
	kind := CanonicalKind(node.DefID)
	childCtx := ctx
	childCtx.Depth++
	switch kind {
	case "row", "column", "grid", "split":
		ids := visibleChildIDs(doc, containerChildIDs(node), childCtx)
		return len(ids) == 0
	case "card":
		title := firstNonEmpty(node.Title, propString(node, "title", ctx, ""))
		subtitle := propString(node, "subtitle", ctx, "")
		if title != "" || subtitle != "" {
			return false
		}
		ids := visibleChildIDs(doc, containerChildIDs(node), childCtx)
		return len(ids) == 0
	case "section":
		title := firstNonEmpty(node.Title, propString(node, "title", ctx, ""))
		if title != "" {
			return false
		}
		ids := visibleChildIDs(doc, containerChildIDs(node), childCtx)
		return len(ids) == 0
	case "callout":
		title := firstNonEmpty(node.Title, propString(node, "title", ctx, ""))
		body := propString(node, "text", ctx, "")
		if title != "" || body != "" {
			return false
		}
		ids := visibleChildIDs(doc, containerChildIDs(node), childCtx)
		return len(ids) == 0
	case "tabs":
		panels := visibleChildIDs(doc, sortedSlotIDs(node, "panels"), childCtx)
		labels := propStringSlice(node, "labels", ctx)
		return len(panels) == 0 && len(labels) == 0
	case "text":
		return propString(node, "text", ctx, firstNonEmpty(node.Title, "")) == ""
	case "badge":
		return propString(node, "text", ctx, firstNonEmpty(node.Title, "")) == ""
	case "legend":
		items := parseLegendItems(node, ctx)
		return len(items) == 0
	case "spacer":
		return false
	case "divider":
		return ctx.Density == DensityChip
	default:
		return false
	}
}

func visibleChildIDs(doc *ir.DocumentIR, ids []string, ctx RenderCtx) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		child := lookupNode(doc, id)
		if child == nil || NodeIsVoid(doc, child, ctx) {
			continue
		}
		out = append(out, id)
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
