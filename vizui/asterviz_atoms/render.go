package asterviz_atoms

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var l1Kinds = []string{
	"text", "row", "column", "grid", "input", "slider", "button", "select",
	"table", "svg", "chart", "badge", "divider", "metric", "callout", "card",
	"tabs", "progress",
}

var l2Kinds = []string{
	"container", "transfer", "matrix", "layer", "stat_plot",
	"spatial_annotation", "scale_bar", "axis", "legend", "curve", "group_band",
}

// SupportedL1Kinds returns all 18 canonical AsterViz L1 primitive IDs.
func SupportedL1Kinds() []string {
	return append([]string(nil), l1Kinds...)
}

// SupportedL2Kinds returns all 11 canonical AsterViz L2 scientific primitive IDs.
func SupportedL2Kinds() []string {
	return append([]string(nil), l2Kinds...)
}

// CanonicalKind normalizes legacy and ergonomic aliases onto canonical L1/L2 IDs.
func CanonicalKind(defID string) string {
	low := strings.ToLower(strings.TrimSpace(defID))
	switch low {
	// Legacy builtin_defs.go aliases
	case "vessel", "tube", "flask", "beaker", "bottle", "reagent":
		return "container"
	case "process", "instrument":
		return "card"
	case "readout":
		return "metric"
	// asterdoc L1/L2 aliases
	case "prose", "heading", "caption":
		return "text"
	case "figure":
		return "svg"
	case "reference":
		return "text"
	// Ergonomic L1 aliases
	case "stack":
		return "column"
	// Ergonomic L2 aliases
	case "annotation":
		return "spatial_annotation"
	case "plot":
		return "stat_plot"
	default:
		return low
	}
}

// IsSupportedAtom reports whether defID maps directly to a built-in L1, L2, or ergonomic atom handler.
func IsSupportedAtom(defID string) bool {
	switch CanonicalKind(defID) {
	case "text", "row", "column", "grid", "input", "slider", "button", "select",
		"table", "svg", "chart", "badge", "divider", "metric", "callout", "card",
		"tabs", "progress",
		// Ergonomic L1
		"section", "split", "spacer", "toggle",
		// Canonical L2 (11)
		"container", "transfer", "matrix", "layer", "stat_plot",
		"spatial_annotation", "scale_bar", "axis", "legend", "curve", "group_band",
		// Ergonomic L2
		"formula", "timeline", "checklist", "ratio_bar", "range_gauge",
		// Native L3 mount slots
		"block_ref", "native_block":
		return true
	default:
		return false
	}
}

// RenderDocumentIR renders a complete ir.DocumentIR starting from doc.Root.
// If doc is nil or its root node is missing, a calm inline diagnostic pill is returned.
func RenderDocumentIR(doc *ir.DocumentIR, tok tokens.Tokens, reader EvalReader, host Host, opts ...RenderOption) ui.Element {
	if doc == nil {
		return renderDiagnosticPill(tok, "DocumentIR", "missing document")
	}
	root := lookupNode(doc, doc.Root)
	if root == nil {
		return renderDiagnosticPill(tok, firstNonEmpty(doc.ID, "DocumentIR"), "missing root node "+doc.Root)
	}
	ctx := NewRenderCtx(tok, doc, reader, host, opts...)
	return RenderNode(root, ctx)
}

// RenderInstanceByID resolves node ID inside ctx.Doc and renders it with void/cycle protection.
func RenderInstanceByID(id string, ctx RenderCtx) ui.Element {
	if ctx.Doc == nil || id == "" {
		return ui.Element{}
	}
	node := lookupNode(ctx.Doc, id)
	if node == nil {
		return renderDiagnosticPill(ctx.Tok, id, "missing node")
	}
	return RenderNode(node, ctx)
}

// RenderNode renders a single ir.ComponentInstance with Tern's per-node recover()
// panic isolation, .sf-void empty-branch collapse, and recursion depth guards.
func RenderNode(node *ir.ComponentInstance, ctx RenderCtx) (out ui.Element) {
	if node == nil || node.Layout.Hidden {
		return ui.Element{}
	}
	if ctx.Depth > ir.MaxDepth {
		return renderDiagnosticPill(ctx.Tok, node.ID, "max depth exceeded")
	}
	if ctx.Visited != nil && ctx.Visited[node.ID] {
		return renderDiagnosticPill(ctx.Tok, node.ID, "cycle detected")
	}
	effCtx := ctx.WithNodeDensity(node.Layout.Density)
	if NodeIsVoid(effCtx.Doc, node, effCtx) {
		return ui.Element{}
	}

	if ctx.Visited == nil {
		ctx.Visited = map[string]bool{}
	}
	ctx.Visited[node.ID] = true
	defer delete(ctx.Visited, node.ID)

	defer func() {
		if r := recover(); r != nil {
			out = renderDiagnosticPill(effCtx.Tok, node.ID, fmt.Sprintf("render panic: %v", r))
		}
	}()

	el := dispatchNode(node, effCtx)
	if node.ID != "" {
		// Guard against zero ui.Element returned for void branches.
		el.Key(node.ID)
	}
	return el
}

func dispatchNode(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	rawKind := strings.ToLower(strings.TrimSpace(node.DefID))
	kind := CanonicalKind(rawKind)

	switch kind {
	// ---- 18 Canonical L1 Primitives + ergonomic L1 ----
	case "card":
		return renderCard(node, ctx)
	case "row":
		return renderRow(node, ctx)
	case "column":
		return renderColumn(node, ctx)
	case "grid":
		return renderGrid(node, ctx)
	case "section":
		return renderSection(node, ctx)
	case "split":
		return renderSplit(node, ctx)
	case "tabs":
		return renderTabs(node, ctx)
	case "divider":
		return renderDivider(node, ctx)
	case "spacer":
		return renderSpacer(node, ctx)
	case "text":
		return renderText(node, ctx)
	case "formula":
		return renderFormula(node, ctx)
	case "metric":
		return renderMetric(node, ctx)
	case "badge":
		return renderBadge(node, ctx)
	case "callout":
		return renderCallout(node, ctx)
	case "progress":
		return renderProgress(node, ctx)
	case "table":
		return renderTable(node, ctx)
	case "svg":
		return renderSVG(node, ctx)
	case "chart":
		return renderChart(node, ctx)
	case "input":
		return renderInput(node, ctx)
	case "slider":
		return renderSlider(node, ctx)
	case "select":
		return renderSelect(node, ctx)
	case "button":
		return renderButton(node, ctx)
	case "toggle":
		return renderToggle(node, ctx)

	// ---- 11 Canonical L2 Scientific Primitives + ergonomic L2 ----
	case "container":
		return renderContainer(node, ctx)
	case "transfer":
		return renderTransfer(node, ctx)
	case "matrix":
		return renderMatrix(node, ctx)
	case "layer":
		return renderLayer(node, ctx)
	case "stat_plot":
		return renderStatPlot(node, ctx)
	case "spatial_annotation":
		return renderSpatialAnnotation(node, ctx)
	case "scale_bar":
		return renderScaleBar(node, ctx)
	case "axis":
		return renderAxis(node, ctx)
	case "legend":
		return renderLegend(node, ctx)
	case "curve":
		return renderCurve(node, ctx)
	case "group_band":
		return renderGroupBand(node, ctx)
	case "timeline":
		return renderTimeline(node, ctx)
	case "checklist":
		return renderChecklist(node, ctx)
	case "ratio_bar":
		return renderRatioBarAtom(node, ctx)
	case "range_gauge":
		return renderRangeGaugeAtom(node, ctx)

	// ---- Explicit Native L3 Block Slot ----
	case "block_ref", "native_block":
		blockID := propString(node, "block_id", ctx, node.ID)
		blockKind := propString(node, "block_kind", ctx, propString(node, "kind", ctx, rawKind))
		return mountL3Block(node, blockID, blockKind, ctx)

	// ---- Any L3 / Registered Domain Kind ----
	default:
		return mountL3Block(node, node.ID, rawKind, ctx)
	}
}

func mountL3Block(node *ir.ComponentInstance, blockID, blockKind string, ctx RenderCtx) ui.Element {
	if ctx.Host != nil {
		childCtx := ctx.DeeperCtx("l3_slot", SurfaceRadius(ctx), float32(ctx.Tok.Spacing8))
		if el := ctx.Host.RenderL3Block(blockID, blockKind, childCtx); !isZeroElement(el) {
			return el
		}
	}
	return renderL3FallbackCard(node, blockID, blockKind, ctx)
}

func renderL3FallbackCard(node *ir.ComponentInstance, blockID, blockKind string, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	title := firstNonEmpty(node.Title, propString(node, "title", ctx, blockKind))
	if ctx.Density == DensityChip {
		return ui.Row().
			Style(
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing4)),
				s.Padding(0, float32(tok.Spacing8)),
				s.Height(float32(tok.IconBoxSize)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(tok.Fill1),
			).
			Children(func() {
				geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(float32(tok.IconSm)))
				ui.Text(title).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			})
	}
	childCtx := ctx.DeeperCtx("card", SurfaceRadius(ctx), CardPaddingForDensity(ctx))
	return ui.Column().
		Style(
			SurfaceStyle(ctx),
			s.Width(s.Fill),
			s.MinWidth(0),
			s.Padding(CardPaddingForDensity(ctx)),
			s.Gap(float32(tok.Spacing8)),
		).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(title).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.Text),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
				ui.Text(blockKind).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextPlaceholder),
					s.SingleLine(true),
				)
			})
			if ids := visibleChildIDs(ctx.Doc, containerChildIDs(node), childCtx); len(ids) > 0 {
				for i, cid := range ids {
					RenderInstanceByID(cid, childCtx.ChildCtx("card", i, len(ids)))
				}
			} else if blockID != "" {
				ui.Text(blockID).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
			}
		})
}

func renderDiagnosticPill(tok tokens.Tokens, id, reason string) ui.Element {
	msg := reason
	if id != "" {
		msg = id + ": " + reason
	}
	return ui.Row().
		Label("Diagnostic: "+msg).
		Style(
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
			s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Danger.Alpha(0.08)),
		).
		Children(func() {
			geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.IconSm)))
			ui.Text(msg).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Danger),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		})
}

// isZeroElement checks whether a returned ui.Element is uninitialized.
func isZeroElement(el ui.Element) bool {
	return el == (ui.Element{})
}
