package vizui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterCore/vizui/labsticker"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderComponentTree renders the flat adjacency tree rooted at sc.Spec.Root.
func renderComponentTree(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, sz asterviz.WidgetSize) {
	renderComponentTreeWithCtx(tok, st, sc, sz, false, 960)
}

func renderComponentTreeWithCtx(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, sz asterviz.WidgetSize, mobile bool, viewportW float32) {
	byID := map[string]asterviz.ComponentDecl{}
	for _, c := range sc.Spec.Components {
		byID[c.ID] = c
	}
	root, ok := byID[sc.Spec.Root]
	if !ok {
		return
	}
	renderComponent(tok, st, sc, byID, root, sz, mobile, viewportW, 0)
}

func resolveNodeDensity(comp asterviz.ComponentDecl, sz asterviz.WidgetSize, viewportW float32) asterviz.DensityLevel {
	if asterviz.IsValidDensity(comp.Density) {
		return comp.Density
	}
	if comp.Composition == asterviz.CompInline {
		return asterviz.DensityMicro
	}
	if viewportW > 0 && viewportW < 960 {
		dec := asterviz.ResolveComponentProjection(comp, viewportW, asterviz.UserProjectionPrefs{}, 1, 0)
		if asterviz.IsValidDensity(dec.Density) {
			return dec.Density
		}
	}
	return sz.ToDensity()
}

func applyWidthConstraint(comp asterviz.ComponentDecl, mobile bool, content func()) {
	if !mobile && (comp.WidthMode == asterviz.WidthIntrinsic || comp.MaxWidth > 0) {
		mw := comp.MaxWidth
		if mw <= 0 {
			mw = 460
		}
		ui.Box().Style(s.Width(s.Fill), s.MaxWidth(mw)).Children(content)
		return
	}
	content()
}

func renderMissingDataPill(tok tokens.Tokens, compType string, err error) {
	ui.Row().Style(
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.Danger),
	).Children(func() {
		ui.Text(fmt.Sprintf("%s: %v", compType, err)).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.Danger),
		)
	})
}

func renderRatioBar(tok tokens.Tokens, st *SceneCardState, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool) {
	if len(comp.Children) > 0 && len(comp.Bindings) == 0 {
		spec := RatioBarSpec{ShowLegend: true, ShowMicroZoom: true}
		for _, id := range comp.Children {
			part, ok := byID[id]
			if !ok {
				continue
			}
			ref := bindingValue(part, "fraction", "value")
			value, _ := toFloatLocal(resolveRef(sc, ref))
			label := firstNonEmpty(part.Label, part.ID)
			spec.Segments = append(spec.Segments, RatioSegmentSpec{
				ID: part.ID, Label: label, ValueText: formatBoundValue(sc, bindingValue(part, "value")),
				Fraction: value, IsMicroZoom: value > 0 && value < .02,
			})
		}
		RenderStackedRatioBar(tok, spec)
		return
	}
	data, err := asterviz.ResolveRatioProjection(sc, comp)
	if err != nil {
		renderMissingDataPill(tok, "ratio_bar", err)
		return
	}
	dens := resolveNodeDensity(comp, sz, 960)
	applyWidthConstraint(comp, mobile, func() {
		RenderRatioProjection(tok, st, data, dens, mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})
	})
}

func renderLadder(tok tokens.Tokens, st *SceneCardState, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool) {
	if len(comp.Children) > 0 && len(comp.Bindings) == 0 {
		nodes := make([]LadderNodeSpec, 0, len(comp.Children))
		for i, id := range comp.Children {
			part, ok := byID[id]
			if !ok {
				continue
			}
			val := formatBoundValue(sc, bindingValue(part, "value"))
			v, _ := toFloatLocal(resolveRef(sc, bindingValue(part, "value")))
			nodes = append(nodes, LadderNodeSpec{StepIndex: i + 1, Label: part.Label, PrimaryText: val, IntensityNorm: v})
		}
		RenderConcentrationLadder(tok, nodes)
		return
	}
	data, err := asterviz.ResolveDilutionLadderProjection(sc, comp)
	if err != nil {
		renderMissingDataPill(tok, "ladder", err)
		return
	}
	dens := resolveNodeDensity(comp, sz, 960)
	applyWidthConstraint(comp, mobile, func() {
		RenderDilutionLadderProjection(tok, st, data, dens, mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})
	})
}

func roleAllowed(role string, sz asterviz.WidgetSize) bool {
	switch sz {
	case asterviz.SizeSmall:
		return role == "primary"
	case asterviz.SizeLarge:
		return true
	default: // medium (+ inline handled earlier)
		return role == "" || role == "primary" || role == "secondary"
	}
}

func renderComponent(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int) {
	if depth > 32 {
		return
	}
	switch comp.Type {
	case "ratio_bar":
		renderRatioBar(tok, st, comp, sc, byID, sz, mobile)
	case "multi_component":
		data, err := asterviz.ResolveMultiComponentProjection(sc, comp)
		if err != nil {
			renderMissingDataPill(tok, "multi_component", err)
			return
		}
		dens := resolveNodeDensity(comp, sz, viewportW)
		applyWidthConstraint(comp, mobile, func() {
			RenderMultiComponentProjection(tok, st, data, dens, mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})
		})
	case "ladder":
		renderLadder(tok, st, comp, sc, byID, sz, mobile)
	case "allocation_matrix":
		data, err := asterviz.ResolveAllocationProjection(sc, comp)
		if err != nil {
			renderMissingDataPill(tok, "allocation_matrix", err)
			return
		}
		dens := resolveNodeDensity(comp, sz, viewportW)
		applyWidthConstraint(comp, mobile, func() {
			RenderAllocationProjection(tok, st, data, dens, mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})
		})
	case "standard_curve":
		data, err := asterviz.ResolveStandardCurveProjection(sc, comp)
		if err != nil {
			renderMissingDataPill(tok, "standard_curve", err)
			return
		}
		dens := resolveNodeDensity(comp, sz, viewportW)
		applyWidthConstraint(comp, mobile, func() {
			RenderStandardCurveProjection(tok, st, data, dens, mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})
		})
	case "chart":
		if comp.DataRef != "" {
			if data, err := asterviz.ResolveStandardCurveProjection(sc, comp); err == nil {
				RenderStandardCurveProjection(tok, st, data, resolveNodeDensity(comp, sz, viewportW), mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})
				return
			}
		}
		renderDeclarativeChartMark(tok, comp, sc)
	case "timeline":
		if comp.DataRef != "" {
			data, err := asterviz.ResolveTimelineProjection(sc, comp)
			if err != nil {
				renderMissingDataPill(tok, "timeline", err)
				return
			}
			RenderTimelineStrip(tok, data, resolveNodeDensity(comp, sz, viewportW), mobile)
			return
		}
		renderTimelineMark(tok, comp, sc)
	case "plate":
		data, err := asterviz.ResolvePlateProjection(sc, comp)
		if err != nil {
			renderMissingDataPill(tok, "plate", err)
			return
		}
		dens := resolveNodeDensity(comp, sz, viewportW)
		applyWidthConstraint(comp, mobile, func() {
			RenderPlateProjection(tok, st, data, dens, mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})
		})
	case "plate_grid":
		if comp.DataRef != "" || len(comp.Bindings) > 0 {
			if data, err := asterviz.ResolvePlateProjection(sc, comp); err == nil {
				RenderPlateProjection(tok, st, data, resolveNodeDensity(comp, sz, viewportW), mobile, ProjectionRenderOpts{EmbeddedInManuscript: true})
				return
			}
		}
		renderPlateGrid(tok, comp, sc)
	case "manuscript", "column":
		gap := float32(tok.Spacing12)
		if comp.Type == "manuscript" {
			gap = float32(tok.Spacing16)
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(gap)).Children(func() {
			renderComponentChildren(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
		})
	case "sequence":
		renderSequenceComp(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
	case "alignment":
		renderAlignmentComp(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
	case "facet":
		renderFacetComp(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
	case "overlay", "canvas":
		renderOverlayOrCanvasComp(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
	case "row", "flow_inline":
		ui.Row().Style(s.Width(s.Fill), s.Wrap(mobile), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			renderComponentChildren(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
		})
	case "series", "parallel":
		renderParallelOrSeriesComp(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
	case "aside":
		renderAsideComp(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
	case "figure":
		renderFigureComp(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
	case "heading":
		renderHeadingComp(tok, comp)
	case "prose":
		renderProseComp(tok, comp, sc)
	case "caption":
		ui.Text(comp.Label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
	case "formula":
		ui.Text(comp.Label).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
	case "divider":
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
	case "margin_note":
		renderMarginNoteComp(tok, comp)
	case "dish":
		renderDishSchematic(tok, comp)
	case "group_strip":
		renderGroupStripComp(tok, comp, sc)
	case "grid":
		cols := comp.Columns
		if cols > 0 && !mobile {
			childW := (viewportW - float32(cols-1)*float32(tok.Spacing12)) / float32(cols)
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16))).Children(func() {
				for i := 0; i < len(comp.Children); i += cols {
					end := i + cols
					if end > len(comp.Children) {
						end = len(comp.Children)
					}
					rowIDs := comp.Children[i:end]
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing12))).Children(func() {
						for _, id := range rowIDs {
							child, ok := byID[id]
							if !ok || !roleAllowed(child.Role, sz) {
								continue
							}
							c := child
							ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								renderComponent(tok, st, sc, byID, c, sz, mobile, childW, depth+1)
							})
						}
					})
				}
			})
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
			renderComponentChildren(tok, st, sc, byID, comp, sz, mobile, viewportW, depth, true)
		})
	case "wrap":
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
			renderComponentChildren(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
		})
	case "repeat":
		renderRepeat(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
	case "number_input":
		renderNumberInput(tok, st, sc, comp)
	case "segmented":
		renderSegmented(tok, st, sc, comp)
	case "checkbox":
		renderCheckbox(tok, st, sc, comp)
	case "chip_select", "slide":
		renderChipTile(tok, st, sc, comp)
	case "readout":
		renderReadout(tok, comp, sc)
	case "vessel", "pipette":
		renderVesselComponent(tok, comp, sc, sz)
	case "badge":
		renderBadge(tok, comp, sc)
	default:
		if len(comp.Children) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				renderComponentChildren(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
			})
		} else if comp.Label != "" {
			renderBadge(tok, comp, sc)
		}
	}
}

func renderComponentChildren(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int, grid ...bool) {
	isGrid := len(grid) > 0 && grid[0]
	for _, id := range comp.Children {
		child, ok := byID[id]
		if !ok || !roleAllowed(child.Role, sz) {
			continue
		}
		childCopy := child
		if isGrid {
			minW := float32(140)
			switch comp.Columns {
			case 2:
				minW = 180
			case 4:
				minW = 110
			case 3:
				minW = 140
			}
			ui.Box().Style(s.Grow(1), s.MinWidth(minW)).Children(func() {
				renderComponent(tok, st, sc, byID, childCopy, sz, mobile, viewportW, depth+1)
			})
		} else {
			renderComponent(tok, st, sc, byID, childCopy, sz, mobile, viewportW, depth+1)
		}
	}
}

func renderRepeat(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int) {
	if comp.Template != nil && comp.Template.Type == "slide" {
		renderSlideAllocationCanvas(tok, st, sc, comp)
		return
	}
	items := resolveSeq(sc, comp.From)
	renderItems := func() {
		for _, item := range items {
			if comp.Template != nil {
				tpl := substituteItemClone(*comp.Template, item)
				renderComponent(tok, st, sc, byID, tpl, sz, mobile, viewportW, depth+1)
			} else {
				renderBadge(tok, asterviz.ComponentDecl{Type: "badge", Label: item}, sc)
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(comp.Layout)) {
	case "column":
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(renderItems)
	case "grid", "row", "wrap", "":
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(renderItems)
	default:
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(renderItems)
	}
}

// substituteItemClone deep-copies a template replacing $item.id with item.
func substituteItemClone(c asterviz.ComponentDecl, item string) asterviz.ComponentDecl {
	sub := func(v string) string {
		v = strings.ReplaceAll(v, "$item.id", item)
		return strings.ReplaceAll(v, "$item", item)
	}
	out := c
	out.Label = sub(c.Label)
	out.PartID = sub(c.PartID)
	out.From = sub(c.From)
	if c.Bindings != nil {
		out.Bindings = make(map[string]string, len(c.Bindings))
		for k, v := range c.Bindings {
			out.Bindings[k] = sub(v)
		}
	}
	if c.OnClick != nil {
		oc := *c.OnClick
		oc.SetState = sub(oc.SetState)
		oc.Value = sub(oc.Value)
		out.OnClick = &oc
	}
	if c.Template != nil {
		tpl := substituteItemClone(*c.Template, item)
		out.Template = &tpl
	}
	return out
}

func resolveSeq(sc *asterviz.InteractiveScene, from string) []string {
	id := refID(from)
	if items, ok := sc.Seqs[id]; ok {
		return items
	}
	for _, d := range sc.Derived {
		if d.ID == id && len(d.Items) > 0 {
			return d.Items
		}
	}
	if st, ok := sc.State[id]; ok {
		if items, ok := st.Value.([]string); ok {
			return items
		}
	}
	return nil
}

// refID strips a "$state." / "$derived." prefix.
func refID(ref string) string {
	ref = strings.TrimSpace(ref)
	for _, p := range []string{"$state.", "$derived.", "$inputs.", "$input."} {
		if strings.HasPrefix(ref, p) {
			return strings.TrimPrefix(ref, p)
		}
	}
	return ref
}

func resolveRef(sc *asterviz.InteractiveScene, ref string) any {
	ref = strings.TrimSpace(ref)
	if sc == nil || ref == "" {
		return ref
	}
	switch {
	case strings.HasPrefix(ref, "$state."):
		id := refID(ref)
		if st, ok := sc.State[id]; ok {
			return st.Value
		}
		if in, ok := sc.Inputs[id]; ok {
			return in.Value
		}
	case strings.HasPrefix(ref, "$inputs."), strings.HasPrefix(ref, "$input."):
		id := refID(ref)
		if in, ok := sc.Inputs[id]; ok {
			return in.Value
		}
		if st, ok := sc.State[id]; ok {
			return st.Value
		}
	case strings.HasPrefix(ref, "$derived."):
		id := refID(ref)
		for _, d := range sc.Derived {
			if d.ID == id {
				return d
			}
		}
	default:
		if !strings.HasPrefix(ref, "$") {
			for _, d := range sc.Derived {
				if d.ID == ref {
					return d
				}
			}
			if st, ok := sc.State[ref]; ok {
				return st.Value
			}
			if in, ok := sc.Inputs[ref]; ok {
				return in.Value
			}
		}
	}
	return ref
}

func formatBoundValue(sc *asterviz.InteractiveScene, ref string) string {
	switch v := resolveRef(sc, ref).(type) {
	case asterviz.DerivedResult:
		if v.Formatted != "" {
			return v.Formatted
		}
		return fmt.Sprintf("%g", v.Value)
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(v), 'g', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case bool:
		if v {
			return "true"
		}
		return "false"
	case []string:
		return strings.Join(v, ", ")
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func toFloatLocal(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	case asterviz.DerivedResult:
		return x.Value, true
	}
	return 0, false
}

func bindingValue(comp asterviz.ComponentDecl, keys ...string) string {
	for _, k := range keys {
		if v, ok := comp.Bindings[k]; ok && v != "" {
			return v
		}
	}
	return ""
}

// evalSelectedBinding evaluates bindings["selected"]:
//
//	"$item.id == $state.x" (already item-substituted), "$state.x", or a literal.
func evalSelectedBinding(sc *asterviz.InteractiveScene, expr string) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return false
	}
	if i := strings.Index(expr, "=="); i >= 0 {
		left := strings.TrimSpace(expr[:i])
		right := strings.TrimSpace(expr[i+2:])
		return formatBoundValue(sc, left) == formatBoundValue(sc, right)
	}
	v := resolveRef(sc, expr)
	if b, ok := v.(bool); ok {
		return b
	}
	return formatBoundValue(sc, expr) != "" && formatBoundValue(sc, expr) != "false"
}

func fireOnClick(st *SceneCardState, sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl) {
	if comp.OnClick == nil || strings.TrimSpace(comp.OnClick.SetState) == "" {
		return
	}
	stateID := refID(comp.OnClick.SetState)
	val := resolveRef(sc, comp.OnClick.Value)
	if s, ok := val.(asterviz.DerivedResult); ok {
		val = s.Formatted
	}
	st.applyStatePatch(stateID, val)
}

func tileButton(tok tokens.Tokens, label string, selected bool, onClick func()) {
	bg, fg := tok.Surface, tok.Text
	if selected {
		bg, fg = tok.Text, tok.Surface
	}
	btn := ui.ButtonBase().Label(label).Style(
		s.Padding(0, float32(tok.Spacing8)),
		s.Height(32),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(fg),
			s.FontFeatures("tnum"),
			s.SingleLine(true),
		)
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func renderNumberInput(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl) {
	ref := bindingValue(comp, "value")
	id := refID(ref)
	decl, hasState := sc.State[id]
	label := comp.Label
	if label == "" {
		label = decl.Label
	}
	if label == "" {
		label = id
	}
	step := decl.Step
	if step == 0 {
		step = 1
	}
	cur, _ := toFloatLocal(resolveRef(sc, ref))
	if !hasState {
		if in, ok := sc.Inputs[id]; ok {
			cur, label = in.Value, firstNonEmpty(label, in.Label)
			if in.Step > 0 {
				step = in.Step
			}
		}
	}
	curCopy, stepCopy := cur, step
	ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
		ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			stepperIconBtn(tok, "Decrease "+label, lucide.Minus(), func() {
				st.applyStatePatch(id, curCopy-stepCopy)
			})
			txt := strconv.FormatFloat(curCopy, 'g', -1, 64)
			if decl.Unit != "" {
				txt += " " + decl.Unit
			}
			ui.Text(txt).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
			stepperIconBtn(tok, "Increase "+label, lucide.Plus(), func() {
				st.applyStatePatch(id, curCopy+stepCopy)
			})
		})
	})
}

func renderSegmented(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl) {
	ref := bindingValue(comp, "value")
	id := refID(ref)
	decl := sc.State[id]
	label := firstNonEmpty(comp.Label, decl.Label, id)
	current := formatBoundValue(sc, ref)
	options := decl.Options
	if len(options) == 0 {
		options = []string{current}
	}
	ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
		ui.Row().Style(s.Wrap(true), s.Gap(float32(tok.Spacing4))).Children(func() {
			for _, opt := range options {
				optCopy := opt
				tileButton(tok, optCopy, optCopy == current, func() {
					st.applyStatePatch(id, optCopy)
				})
			}
		})
	})
}

func renderCheckbox(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl) {
	ref := bindingValue(comp, "value")
	id := refID(ref)
	decl := sc.State[id]
	label := firstNonEmpty(comp.Label, decl.Label, id)
	checked, _ := resolveRef(sc, ref).(bool)
	boxBg, boxFg := tok.Surface, tok.Text
	if checked {
		boxBg, boxFg = tok.Text, tok.Surface
	}
	btn := ui.ButtonBase().Label(label).Style(
		s.Width(s.Fill), s.Padding(float32(tok.Spacing4)),
		s.Align(s.Center), s.Cursor(s.CursorPointer),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Box().Style(
				s.Width(16), s.Height(16), s.Radius(tok.InnerControlRadius(3)),
				s.Background(boxBg), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			).Children(func() {
				if checked {
					components.IconBoxSized(lucide.Check(), tok.IconSm, boxFg)
				}
			})
			ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
		})
	})
	btn.OnClick(func() { st.applyStatePatch(id, !checked) })
}

func renderChipTile(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, comp asterviz.ComponentDecl) {
	label := bindingValue(comp, "label")
	if label == "" || strings.HasPrefix(label, "$") {
		label = formatBoundValue(sc, label)
	}
	if label == "" {
		label = comp.Label
	}
	selected := evalSelectedBinding(sc, bindingValue(comp, "selected"))
	compCopy := comp
	tileButton(tok, label, selected, func() { fireOnClick(st, sc, compCopy) })
}

func renderReadout(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene) {
	ref := bindingValue(comp, "value")
	label := firstNonEmpty(comp.Label, refID(ref))
	val := formatBoundValue(sc, ref)
	ui.Column().Style(s.Grow(1), s.MinWidth(90), s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
		ui.Text(val).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"), s.SingleLine(true))
	})
}

func renderBadge(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene) {
	label := comp.Label
	if v := bindingValue(comp, "value", "label"); v != "" {
		if f := formatBoundValue(sc, v); f != "" && !strings.HasPrefix(v, "$item") {
			label = f
		}
	}
	if label == "" {
		label = comp.ID
	}
	ui.Row().Style(
		s.Padding(0, float32(tok.Spacing8)), s.Height(24),
		s.Radius(float32(tok.ControlRadius)), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
	})
}

func renderVesselComponent(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene, sz asterviz.WidgetSize) {
	monoPalette := labsticker.LiquidPalette{
		Top: s.RGB(212, 212, 216), Mid: s.RGB(113, 113, 122), Bottom: s.RGB(63, 63, 70),
		Meniscus: s.RGB(244, 244, 245), Stroke: s.RGB(82, 82, 91),
	}
	if tok.Dark {
		monoPalette = labsticker.LiquidPalette{
			Top: s.RGB(161, 161, 170), Mid: s.RGB(113, 113, 122), Bottom: s.RGB(63, 63, 70),
			Meniscus: s.RGB(228, 228, 231), Stroke: s.RGB(161, 161, 170),
		}
	}
	fill := 0.5
	label := comp.Label
	for _, n := range sc.Nodes {
		if n.ID == comp.ID || (comp.PartID != "" && n.PartID == comp.PartID) {
			fill = n.FillFrac
			if label == "" {
				label = n.Label
			}
			break
		}
	}
	if v := bindingValue(comp, "fill_frac"); v != "" {
		if f, ok := toFloatLocal(resolveRef(sc, v)); ok {
			fill = f
		}
	}
	fill = math.Max(0, math.Min(1, fill))
	w, h := float32(40), float32(48)
	if sz == asterviz.SizeLarge {
		w, h = 52, 64
	}
	kind := comp.Type
	partID := comp.PartID
	ui.Row().Style(
		s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated),
		s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
	).Children(func() {
		ui.Box().Style(s.Width(w), s.Height(h), s.NoShrink(true)).Draw(func(p *ui.Painter, bounds ui.Rect) {
			if kind == "pipette" {
				labsticker.DrawDynamicPipette(p, bounds, float32(fill), monoPalette)
				return
			}
			labsticker.DrawDynamicVessel(p, bounds, resolveLabStickerVesselID(partID), labsticker.DynamicLiquidOpts{FillFrac: float32(fill), Palette: monoPalette})
		})
		ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(firstNonEmpty(label, comp.ID)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
			ui.Text(fmt.Sprintf("%.0f%%", fill*100)).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
		})
	})
}

func renderPlateGrid(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene) {
	renderPlateGridMark(tok, comp, sc)
}

func renderLegacyPlateGrid(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene) {
	label := firstNonEmpty(comp.Label, comp.ID)
	count := 24
	if v := bindingValue(comp, "value", "count"); v != "" {
		if f, ok := toFloatLocal(resolveRef(sc, v)); ok && f > 0 {
			count = int(f)
		}
	}
	if count > 96 {
		count = 96
	}
	cols := comp.Columns
	if cols == 0 {
		cols = 8
	}
	ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
		// Chunk wells into rows of `cols` compact squares.
		for rowStart := 0; rowStart < count; rowStart += cols {
			rowEnd := rowStart + cols
			if rowEnd > count {
				rowEnd = count
			}
			ui.Row().Style(s.Gap(4)).Children(func() {
				for i := rowStart; i < rowEnd; i++ {
					ui.Box().Style(s.Width(16), s.Height(16), s.Radius(tok.InnerControlRadius(2)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle))
				}
			})
		}
	})
}

func renderSequenceComp(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int) {
	n := len(comp.Children)
	if n == 0 {
		return
	}
	childW := viewportW
	if !mobile && n > 1 {
		childW = (viewportW - float32(n-1)*28) / float32(n)
	}
	renderBody := func() {
		for i, id := range comp.Children {
			child, ok := byID[id]
			if !ok {
				continue
			}
			c := child
			if mobile {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					renderComponent(tok, st, sc, byID, c, sz, mobile, childW, depth+1)
				})
				if i < n-1 {
					ui.Box().Style(s.Width(s.Fill), s.Height(16)).Draw(func(p *ui.Painter, r ui.Rect) {
						cx := r.X + 16
						p.StrokePath((&ui.Path{}).MoveTo(cx, r.Y+1).LineTo(cx, r.Y+14), 1.2, tok.BorderStrong)
						p.StrokePath((&ui.Path{}).MoveTo(cx-4, r.Y+10).LineTo(cx, r.Y+14).LineTo(cx+4, r.Y+10), 1.2, tok.BorderStrong)
					})
				}
			} else {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					renderComponent(tok, st, sc, byID, c, sz, mobile, childW, depth+1)
				})
				if i < n-1 {
					ui.Box().Style(s.Width(20), s.Height(24), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
						cy := r.Y + r.H*0.5
						p.StrokePath((&ui.Path{}).MoveTo(r.X+2, cy).LineTo(r.X+17, cy), 1.3, tok.BorderStrong)
						p.StrokePath((&ui.Path{}).MoveTo(r.X+13, cy-4).LineTo(r.X+17, cy).LineTo(r.X+13, cy+4), 1.3, tok.BorderStrong)
					})
				}
			}
		}
	}
	if mobile {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(renderBody)
	} else {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(renderBody)
	}
}

func renderAlignmentComp(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int) {
	n := len(comp.Children)
	if n == 0 {
		return
	}
	childW := viewportW
	if !mobile && n > 1 {
		childW = (viewportW - float32(n-1)*12) / float32(n)
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		if comp.Label != "" {
			ui.Text(comp.Label).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
		}
		renderCols := func() {
			for _, id := range comp.Children {
				child, ok := byID[id]
				if !ok {
					continue
				}
				c := child
				colStyle := []s.Attr{s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))}
				if mobile {
					colStyle = []s.Attr{s.Width(s.Fill), s.Gap(float32(tok.Spacing8))}
				}
				ui.Column().Style(colStyle...).Children(func() {
					// Shared alignment vertical axis hairline above aligned group items
					if !mobile {
						ui.Box().Style(s.Width(1), s.Height(10), s.Background(tok.BorderSubtle))
					}
					renderComponent(tok, st, sc, byID, c, sz, mobile, childW, depth+1)
				})
			}
		}
		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(renderCols)
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing12))).Children(renderCols)
		}
	})
}

func renderFacetComp(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int) {
	cols := comp.Columns
	if cols <= 0 {
		cols = 3
	}
	if mobile && cols > 2 {
		cols = 2
	}
	childW := (viewportW - float32(cols-1)*float32(tok.Spacing8)) / float32(cols)
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		if comp.Label != "" {
			ui.Text(comp.Label).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
		}
		for i := 0; i < len(comp.Children); i += cols {
			end := i + cols
			if end > len(comp.Children) {
				end = len(comp.Children)
			}
			rowIDs := comp.Children[i:end]
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				for _, id := range rowIDs {
					child, ok := byID[id]
					if !ok {
						continue
					}
					c := child
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						renderComponent(tok, st, sc, byID, c, sz, mobile, childW, depth+1)
					})
				}
			})
		}
		if comp.Caption != "" {
			ui.Box().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(comp.Caption).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
			})
		}
	})
}

func renderOverlayOrCanvasComp(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		if comp.DataRef != "" || (comp.Props != nil && comp.Props["shapes"] != nil) {
			gd, err := asterviz.ResolveGeometryCanvas(sc, comp)
			if err != nil {
				renderMissingDataPill(tok, comp.Type, err)
			} else {
				RenderGeometryCanvas(tok, gd, mobile)
			}
		}
		if len(comp.Children) > 0 {
			renderComponentChildren(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
		}
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// --- Layer 1, 3, 4 Composable Editorial & Schematic Primitives ---

func renderHeadingComp(tok tokens.Tokens, comp asterviz.ComponentDecl) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		if comp.Kicker != "" {
			ui.Text(comp.Kicker).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.TextMuted),
			)
		}
		if comp.Label != "" {
			fs := float32(tok.TextSection)
			if comp.Role == "primary" {
				fs = float32(tok.TextPage)
			}
			ui.Text(comp.Label).Style(
				s.FontSize(fs),
				s.FontWeight(s.Bold),
				s.TextColor(tok.Text),
			)
		}
		if comp.Caption != "" {
			ui.Text(comp.Caption).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
			)
		}
	})
}

func renderProseComp(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene) {
	txt := comp.Label
	if txt == "" && comp.DataRef != "" {
		txt = formatBoundValue(sc, comp.DataRef)
	}
	ui.Text(txt).Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.Text))
}

func renderMarginNoteComp(tok tokens.Tokens, comp asterviz.ComponentDecl) {
	title := firstNonEmpty(comp.Kicker, "Margin note")
	ui.Row().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		ui.Box().Style(s.Width(2), s.Height(s.Fill), s.Background(tok.BorderSubtle))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(0, 0, 0, float32(tok.Spacing12)), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(title).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			ui.Text(comp.Label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		})
	})
}

func renderAsideComp(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int) {
	if len(comp.Children) == 0 {
		return
	}
	primaryChild, ok1 := byID[comp.Children[0]]
	if !ok1 {
		return
	}
	var asideChild asterviz.ComponentDecl
	hasAside := false
	if len(comp.Children) >= 2 {
		if c2, ok2 := byID[comp.Children[1]]; ok2 {
			asideChild = c2
			hasAside = true
		}
	}
	if !hasAside {
		renderComponent(tok, st, sc, byID, primaryChild, sz, mobile, viewportW, depth+1)
		return
	}
	if mobile {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
			renderComponent(tok, st, sc, byID, primaryChild, sz, mobile, viewportW, depth+1)
			renderComponent(tok, st, sc, byID, asideChild, sz, mobile, viewportW, depth+1)
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing24))).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing8))).Children(func() {
			renderComponent(tok, st, sc, byID, primaryChild, sz, mobile, viewportW, depth+1)
		})
		ui.Box().Style(s.Width(220)).Children(func() {
			renderComponent(tok, st, sc, byID, asideChild, sz, mobile, viewportW, depth+1)
		})
	})
}

func renderFigureComp(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int) {
	applyWidthConstraint(comp, mobile, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			if comp.Kicker != "" {
				ui.Text(comp.Kicker).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
			}
			if comp.Label != "" {
				ui.Text(comp.Label).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			}
			renderComponentChildren(tok, st, sc, byID, comp, sz, mobile, viewportW, depth)
			if comp.Caption != "" {
				ui.Text(comp.Caption).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			}
		})
	})
}

func renderParallelOrSeriesComp(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, byID map[string]asterviz.ComponentDecl, comp asterviz.ComponentDecl, sz asterviz.WidgetSize, mobile bool, viewportW float32, depth int) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		if comp.Type == "parallel" && len(comp.Children) >= 2 && !mobile {
			// Subtle parallel branch connector bracket above branches
			n := len(comp.Children)
			ui.Box().Style(s.Width(s.Fill), s.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
				midX := r.X + r.W*0.5
				p.StrokePath((&ui.Path{}).MoveTo(midX, r.Y).LineTo(midX, r.Y+6), 1.2, tok.BorderStrong)
				leftX := r.X + r.W/(float32(n)*2)
				rightX := r.X + r.W - r.W/(float32(n)*2)
				p.StrokePath((&ui.Path{}).MoveTo(leftX, r.Y+6).LineTo(rightX, r.Y+6), 1.2, tok.BorderStrong)
				for i := 0; i < n; i++ {
					bx := r.X + (float32(i)+0.5)*r.W/float32(n)
					p.StrokePath((&ui.Path{}).MoveTo(bx, r.Y+6).LineTo(bx, r.Y+14), 1.2, tok.BorderStrong)
				}
			})
		}
		renderBranches := func() {
			for _, id := range comp.Children {
				child, ok := byID[id]
				if !ok {
					continue
				}
				c := child
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing8))).Children(func() {
					renderComponent(tok, st, sc, byID, c, sz, mobile, viewportW, depth+1)
				})
			}
		}
		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16))).Children(func() {
				for _, id := range comp.Children {
					child, ok := byID[id]
					if !ok {
						continue
					}
					c := child
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
						renderComponent(tok, st, sc, byID, c, sz, mobile, viewportW, depth+1)
					})
				}
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing24))).Children(renderBranches)
		}
	})
}

func renderDishSchematic(tok tokens.Tokens, comp asterviz.ComponentDecl) {
	tone := 0
	if comp.Props != nil {
		if t, ok := comp.Props["tone"].(float64); ok {
			tone = int(t)
		}
	}
	col := plateGroupColor(tok, tone)
	lbl := comp.Label
	ui.Box().Style(s.Width(68), s.Height(68), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		outer := ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}
		inner := ui.Rect{X: r.X + 10, Y: r.Y + 10, W: r.W - 20, H: r.H - 20}
		p.Fill(outer, col.Alpha(0.14), outer.W*0.5)
		p.Border(outer, col, 1.5, outer.W*0.5)
		p.Border(inner, col.Alpha(0.45), 1, inner.W*0.5)
		if lbl != "" {
			ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextData)), 0)
			p.Text(ts, r.X+(r.W-float32(ts.Width))*0.5, r.Y+(r.H-float32(ts.Height))*0.5, tok.Text)
		}
	})
}

func renderGroupStripComp(tok tokens.Tokens, comp asterviz.ComponentDecl, sc *asterviz.InteractiveScene) {
	groups := sc.Spec.Groups
	if len(groups) == 0 && comp.Props != nil {
		if raw, ok := comp.Props["groups"].([]any); ok {
			for _, g := range raw {
				groups = append(groups, fmt.Sprint(g))
			}
		}
	}
	if len(groups) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(firstNonEmpty(comp.Label, "Scientific relationships")).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.TextMuted),
			)
			ui.Spacer()
			if comp.Caption != "" {
				ui.Text(comp.Caption).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
			for i, g := range groups {
				grp := g
				col := plateGroupColor(tok, i)
				ui.Column().Style(s.Grow(1), s.MinWidth(90), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(8), s.Radius(tok.InnerControlRadius(2)), s.Background(col))
					ui.Text(grp).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				})
			}
		})
	})
}
