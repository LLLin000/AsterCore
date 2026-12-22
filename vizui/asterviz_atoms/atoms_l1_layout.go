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

func renderCard(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	title := firstNonEmpty(node.Title, propString(node, "title", ctx, ""))
	subtitle := propString(node, "subtitle", ctx, "")

	rawChildren := containerChildIDs(node)
	pad := CardPaddingForDensity(ctx)
	outerR := SurfaceRadius(ctx)
	childCtx := ctx.DeeperCtx("card", outerR, pad)
	childIDs := visibleChildIDs(ctx.Doc, rawChildren, childCtx)

	// Tern .sf-void collapse: empty card with no heading emits nothing.
	if title == "" && subtitle == "" && len(childIDs) == 0 {
		return ui.Element{}
	}

	// Chip density collapses card into a quiet <=28px inline pill.
	if ctx.Density == DensityChip {
		label := firstNonEmpty(title, subtitle)
		if label == "" && len(childIDs) > 0 {
			if first := lookupNode(ctx.Doc, childIDs[0]); first != nil {
				label = firstNonEmpty(first.Title, propString(first, "label", ctx, ""), propString(first, "text", ctx, first.DefID))
			}
		}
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
				ui.Text(label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Medium),
					s.TextColor(tok.Text),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			})
	}

	gap := GapForDensity(ctx, 0, false)
	topPad := pad
	if ctx.SurfaceDepth >= 2 {
		topPad = float32(tok.Spacing8)
	}
	colStyle := []s.Attr{
		SurfaceStyle(ctx),
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Gap(gap),
	}
	if ctx.SurfaceDepth >= 2 {
		colStyle = append(colStyle, s.Padding(topPad, 0, 0, 0))
	} else {
		colStyle = append(colStyle, s.Padding(pad))
	}

	titleSize := float32(tok.TextSection)
	if ctx.SurfaceDepth == 0 && ctx.Density == DensityWorkspace {
		titleSize = float32(tok.TextPage)
	}

	return ui.Column().Style(colStyle...).Children(func() {
		if title != "" || subtitle != "" {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
				if title != "" {
					ui.Text(title).Style(
						s.FontSize(titleSize),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
				}
				if subtitle != "" && ctx.Density != DensityCompact {
					ui.Text(subtitle).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextPlaceholder),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
				}
			})
		}
		renderSiblingList(childIDs, childCtx, "card", false)
	})
}

func renderRow(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	childCtx := ctx.ChildCtx("row", 0, 0)
	childIDs := visibleChildIDs(ctx.Doc, containerChildIDs(node), childCtx)
	if len(childIDs) == 0 {
		return ui.Element{}
	}

	// Law 5: if every visible child is a metric, automatically merge into a hairline KPI strip.
	if allOfKind(ctx.Doc, childIDs, "metric") && len(childIDs) >= 2 {
		return renderKPIMetricStrip(childIDs, childCtx)
	}
	// Law 5: if every visible child is an interactive control, merge into a single Fill1 control band.
	if allControls(ctx.Doc, childIDs) && len(childIDs) >= 2 && ctx.Density != DensityChip {
		return renderControlBand(childIDs, childCtx)
	}

	rawGap, hasGap := propFloat(node, "gap", ctx)
	gap := GapForDensity(ctx, rawGap, hasGap)
	align := strings.ToLower(strings.TrimSpace(propString(node, "align", ctx, "center")))
	var justify s.Alignment
	var cross s.Alignment = s.Center
	switch align {
	case "start":
		cross = s.Start
	case "end":
		justify = s.End
		cross = s.Center
	case "stretch":
		cross = s.Stretch
	case "between", "space_between":
		justify = s.SpaceBetween
		cross = s.Center
	default:
		cross = s.Center
	}

	attrs := []s.Attr{
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Gap(gap),
		s.Align(cross),
	}
	if justify != 0 {
		attrs = append(attrs, s.Justify(justify))
	}

	// Cap visible footer buttons visually when row holds pure buttons.
	visible := childIDs
	overflow := 0
	if allOfKind(ctx.Doc, childIDs, "button") && len(childIDs) > MaxFooterButtons && ctx.Density != DensityWorkspace {
		visible = childIDs[:MaxFooterButtons]
		overflow = len(childIDs) - MaxFooterButtons
	}

	return ui.Row().Style(attrs...).Children(func() {
		for i, id := range visible {
			RenderInstanceByID(id, childCtx.ChildCtx("row", i, len(visible)))
		}
		if overflow > 0 {
			renderOverflowPill(ctx.Tok, overflow)
		}
	})
}

func renderColumn(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	childCtx := ctx.ChildCtx("column", 0, 0)
	childIDs := visibleChildIDs(ctx.Doc, containerChildIDs(node), childCtx)
	if len(childIDs) == 0 {
		return ui.Element{}
	}
	rawGap, hasGap := propFloat(node, "gap", ctx)
	gap := GapForDensity(ctx, rawGap, hasGap)
	return ui.Column().Style(
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Gap(gap),
	).Children(func() {
		renderSiblingList(childIDs, childCtx, "column", true)
	})
}

func renderGrid(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	childCtx := ctx.ChildCtx("grid", 0, 0)
	childIDs := visibleChildIDs(ctx.Doc, containerChildIDs(node), childCtx)
	if len(childIDs) == 0 {
		return ui.Element{}
	}

	// Law 5: consecutive metrics collapse into a borderless hairline KPI Strip.
	if allOfKind(ctx.Doc, childIDs, "metric") {
		return renderKPIMetricStrip(childIDs, childCtx)
	}

	cols := 2
	if c, ok := propFloat(node, "columns", ctx); ok && c >= 1 {
		cols = int(c)
	}
	if ctx.Density == DensityChip {
		cols = 1
	} else if ctx.Density == DensityCompact && cols > 2 {
		cols = 2
	}
	if cols > len(childIDs) {
		cols = len(childIDs)
	}

	rawGap, hasGap := propFloat(node, "gap", ctx)
	gap := GapForDensity(ctx, rawGap, hasGap)

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(gap)).Children(func() {
		for start := 0; start < len(childIDs); start += cols {
			end := start + cols
			if end > len(childIDs) {
				end = len(childIDs)
			}
			rowSlice := childIDs[start:end]
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(gap), s.Align(s.Stretch)).Children(func() {
				for i, cid := range rowSlice {
					ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
						RenderInstanceByID(cid, childCtx.ChildCtx("grid", start+i, len(childIDs)))
					})
				}
				// Fill trailing empty slots to keep equal column rhythm.
				for pad := len(rowSlice); pad < cols; pad++ {
					ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0))
				}
			})
		}
	})
}

func renderSection(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	title := firstNonEmpty(node.Title, propString(node, "title", ctx, ""))
	childCtx := ctx.DeeperCtx("section", SurfaceRadius(ctx), float32(tok.Spacing8))
	childIDs := visibleChildIDs(ctx.Doc, containerChildIDs(node), childCtx)
	if title == "" && len(childIDs) == 0 {
		return ui.Element{}
	}
	return ui.Column().Style(
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Padding(float32(tok.Spacing12), 0, 0, 0),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(tok.HairlineDivider),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		if title != "" {
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		}
		renderSiblingList(childIDs, childCtx, "section", false)
	})
}

func renderSplit(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	childCtx := ctx.ChildCtx("split", 0, 0)
	childIDs := visibleChildIDs(ctx.Doc, containerChildIDs(node), childCtx)
	if len(childIDs) == 0 {
		return ui.Element{}
	}
	rawGap, hasGap := propFloat(node, "gap", ctx)
	gap := GapForDensity(ctx, rawGap, hasGap)
	if ctx.Density == DensityChip || ctx.Density == DensityCompact {
		return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(gap)).Children(func() {
			for i, cid := range childIDs {
				RenderInstanceByID(cid, childCtx.ChildCtx("split", i, len(childIDs)))
			}
		})
	}
	return ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(gap), s.Align(s.Stretch)).Children(func() {
		for i, cid := range childIDs {
			ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				RenderInstanceByID(cid, childCtx.ChildCtx("split", i, len(childIDs)))
			})
		}
	})
}

func renderTabs(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	panelIDs := visibleChildIDs(ctx.Doc, sortedSlotIDs(node, "panels"), ctx.ChildCtx("tabs", 0, 0))
	labels := propStringSlice(node, "labels", ctx)

	tabCount := len(panelIDs)
	if len(labels) > tabCount {
		tabCount = len(labels)
	}
	if tabCount == 0 {
		return ui.Element{}
	}

	overflow := 0
	if tabCount > MaxTabs {
		overflow = tabCount - MaxTabs
		tabCount = MaxTabs
	}

	opts := make([]geo.SegmentIconOption[int], 0, tabCount)
	for i := 0; i < tabCount; i++ {
		lbl := fmt.Sprintf("Tab %d", i+1)
		if i < len(labels) && labels[i] != "" {
			lbl = labels[i]
		} else if i < len(panelIDs) {
			if p := lookupNode(ctx.Doc, panelIDs[i]); p != nil {
				lbl = firstNonEmpty(p.Title, propString(p, "title", ctx, lbl))
			}
		}
		opts = append(opts, geo.SegmentIconOption[int]{
			Value: i,
			Label: lbl,
			Short: lbl,
		})
	}

	initialIdx := 0
	activeRaw := propString(node, "active_tab", ctx, "")
	if activeRaw != "" {
		for i, opt := range opts {
			if strings.EqualFold(opt.Label, activeRaw) || (i < len(panelIDs) && panelIDs[i] == activeRaw) {
				initialIdx = i
				break
			}
		}
	}
	selected := ui.NewSignal(initialIdx)
	stateID := bindingStateID(node, "active_tab")
	ui.Effect(func() {
		idx := selected.Get()
		if ctx.Host != nil && !ctx.ReadOnly && idx != initialIdx && idx >= 0 && idx < len(opts) {
			ctx.Host.SetState(stateID, opts[idx].Label)
		}
	})

	segMode := geo.ModeAlwaysLabel
	if ctx.Density == DensityChip {
		segMode = geo.ModeIconOnly
	} else if ctx.Density == DensityCompact || ctx.Density == DensityBody {
		segMode = geo.ModeActiveExpanded
	}

	childCtx := ctx.DeeperCtx("tabs", SurfaceRadius(ctx), float32(tok.Spacing8))
	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			geo.SegmentIconBar(tok, selected, opts,
				geo.WithSegmentMode(segMode),
				geo.WithSegmentLabel(firstNonEmpty(node.Title, "Tabs")),
			)
			if overflow > 0 {
				renderOverflowPill(tok, overflow)
			}
		})
		ui.Dynamic(func() {
			idx := selected.Get()
			if idx < 0 || idx >= len(panelIDs) {
				return
			}
			RenderInstanceByID(panelIDs[idx], childCtx.ChildCtx("tabs", idx, len(panelIDs)))
		})
	})
}

func renderDivider(_ *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	if ctx.Density == DensityChip {
		return ui.Element{}
	}
	tok := ctx.Tok
	if ctx.ParentKind == "row" {
		return ui.Box().Style(
			s.Width(1),
			s.Height(float32(tok.IconBoxSize)),
			s.Background(tok.HairlineDivider),
			s.NoShrink(true),
		)
	}
	return ui.Box().Style(
		s.Width(s.Fill),
		s.Height(1),
		s.Background(tok.HairlineDivider),
	)
}

func renderSpacer(_ *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	sp := GapForDensity(ctx, 0, false)
	if ctx.ParentKind == "row" {
		return ui.Box().Style(s.Width(sp), s.Height(1), s.NoShrink(true))
	}
	return ui.Box().Style(s.Width(1), s.Height(sp), s.NoShrink(true))
}

func renderKPIMetricStrip(metricIDs []string, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	visible := metricIDs
	overflow := 0
	if len(visible) > MaxMetricStrip {
		overflow = len(visible) - MaxMetricStrip
		visible = visible[:MaxMetricStrip]
	}

	if ctx.Density == DensityChip {
		return ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			for i, id := range visible {
				if i > 0 {
					ui.Box().Style(s.Width(1), s.Height(float32(tok.IconSm)), s.Background(tok.HairlineDivider), s.NoShrink(true))
				}
				RenderInstanceByID(id, ctx.ChildCtx("metric_strip", i, len(visible)))
			}
			if overflow > 0 {
				renderOverflowPill(tok, overflow)
			}
		})
	}

	return ui.Row().
		Style(
			s.Width(s.Fill),
			s.MinWidth(0),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing12)),
		).
		Children(func() {
			for i, id := range visible {
				if i > 0 {
					ui.Box().Style(
						s.Width(1),
						s.Height(float32(tok.Spacing24)),
						s.Background(tok.HairlineDivider),
						s.NoShrink(true),
					)
				}
				ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					RenderInstanceByID(id, ctx.ChildCtx("metric_strip", i, len(visible)))
				})
			}
			if overflow > 0 {
				renderOverflowPill(tok, overflow)
			}
		})
}

func renderControlBand(controlIDs []string, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	return ui.Row().
		Style(
			s.Width(s.Fill),
			s.MinWidth(0),
			s.Align(s.Center),
			s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			s.Radius(tokens.ConcentricRadius(SurfaceRadius(ctx), float32(tok.Spacing4))),
			s.Background(tok.Fill1),
			s.Gap(float32(tok.Spacing8)),
		).
		Children(func() {
			for i, id := range controlIDs {
				if i > 0 {
					ui.Box().Style(
						s.Width(1),
						s.Height(float32(tok.IconBoxSize)),
						s.Background(tok.HairlineDivider),
						s.NoShrink(true),
					)
				}
				ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					RenderInstanceByID(id, ctx.ChildCtx("control_band", i, len(controlIDs)))
				})
			}
		})
}

// renderSiblingList applies Law 5 sibling grouping inside vertical containers:
// consecutive metric runs merge into KPI strips, and homogeneous lists use hairlines.
func renderSiblingList(ids []string, ctx RenderCtx, parentKind string, addHairlines bool) {
	i := 0
	for i < len(ids) {
		n := lookupNode(ctx.Doc, ids[i])
		if n != nil && CanonicalKind(n.DefID) == "metric" {
			j := i
			for j < len(ids) {
				m := lookupNode(ctx.Doc, ids[j])
				if m == nil || CanonicalKind(m.DefID) != "metric" {
					break
				}
				j++
			}
			if j-i >= 2 {
				renderKPIMetricStrip(ids[i:j], ctx.ChildCtx(parentKind, i, len(ids)))
				i = j
				continue
			}
		}
		if addHairlines && i > 0 && n != nil {
			prev := lookupNode(ctx.Doc, ids[i-1])
			if prev != nil && isHomogeneousRowKind(CanonicalKind(prev.DefID)) && CanonicalKind(prev.DefID) == CanonicalKind(n.DefID) {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(ctx.Tok.HairlineDivider))
			}
		}
		RenderInstanceByID(ids[i], ctx.ChildCtx(parentKind, i, len(ids)))
		i++
	}
}

func isHomogeneousRowKind(kind string) bool {
	switch kind {
	case "group_band", "stat_plot", "range_gauge", "checklist", "layer":
		return true
	default:
		return false
	}
}

func allOfKind(doc *ir.DocumentIR, ids []string, target string) bool {
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		n := lookupNode(doc, id)
		if n == nil || CanonicalKind(n.DefID) != target {
			return false
		}
	}
	return true
}

func allControls(doc *ir.DocumentIR, ids []string) bool {
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		n := lookupNode(doc, id)
		if n == nil {
			return false
		}
		switch CanonicalKind(n.DefID) {
		case "input", "slider", "select", "toggle":
		default:
			return false
		}
	}
	return true
}

func renderOverflowPill(tok tokens.Tokens, count int) ui.Element {
	return ui.Row().
		Style(
			s.Align(s.Center),
			s.Padding(0, float32(tok.Spacing8)),
			s.Height(float32(tok.IconBoxSize)),
			s.Radius(float32(tok.PillRadius)),
			s.Background(tok.Fill2),
			s.NoShrink(true),
		).
		Children(func() {
			ui.Text(fmt.Sprintf("+%d", count)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
			)
		})
}
