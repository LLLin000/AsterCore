package asterviz_atoms

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/vizui/labsticker"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---- L2 #1: container (BioArt layered vessel + preset liquid palette + <2% trace guard) ----

func renderContainer(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	label := firstNonEmpty(propString(node, "label", ctx, ""), node.Title, node.ID)
	fillRaw, hasFill := propFloat(node, "fill_fraction", ctx)
	if !hasFill {
		fillRaw = 0.5
	}
	fill := clampF32(float32(fillRaw), 0, 1)
	trace := fill > 0 && fill < 0.02

	capRaw, _ := resolveProp(node, "capacity", ctx)
	capStr := formatQuantity(capRaw, "")
	volRaw, _ := resolveProp(node, "volume", ctx)
	volStr := formatQuantity(volRaw, "")
	tone := propString(node, "tone", ctx, "")
	pal := PresetLiquidPalette(tok, tone)
	vesselID := resolveVesselID(propString(node, "vessel", ctx, ""))

	if ctx.Density == DensityChip {
		return ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
			geo.DensityMeter(tok, fill, geo.WithDensityWidth(24), geo.WithDensityColor(pal.Mid), geo.WithDensityLabel(label))
			ui.Text(firstNonEmpty(volStr, capStr, label)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
				s.SingleLine(true),
			)
		})
	}

	vw, vh := float32(52), float32(64)
	switch ctx.Density {
	case DensityCompact:
		vw, vh = 40, 48
	case DensityWorkspace:
		vw, vh = 64, 78
	}

	return ui.Row().
		Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.MinWidth(0)).
		Children(func() {
			ui.Box().
				Label(label).
				Style(s.Width(vw), s.Height(vh), s.NoShrink(true)).
				Draw(func(p *ui.Painter, r ui.Rect) {
					// Never artificially raise trace liquid above its true meniscus.
					labsticker.DrawDynamicVessel(p, r, vesselID, labsticker.DynamicLiquidOpts{
						FillFrac: fill,
						Palette:  pal,
					})
					if trace {
						// Crisp trace warning dot anchored at vessel bottom meniscus.
						cx := r.X + r.W*0.5
						by := r.Y + r.H*0.80
						dot := &ui.Path{}
						dot.Circle(cx, by, 3.0)
						p.FillPath(dot, tok.Danger)
					}
				})

			ui.Column().Style(s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text(label).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.Text),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
				meta := fmt.Sprintf("%.0f%%", fill*100)
				if volStr != "" && capStr != "" {
					meta = volStr + " / " + capStr
				} else if capStr != "" {
					meta = capStr
				} else if volStr != "" {
					meta = volStr
				}
				ui.Text(meta).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
				if trace {
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(float32(tok.IconSm)))
						ui.Text("Trace <2%").Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Danger),
							s.SingleLine(true),
						)
					})
				}
			})
		})
}

func resolveVesselID(raw string) labsticker.VesselID {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "erlenmeyer", "flask", "erlenmeyer_250ml":
		return labsticker.VesselErlenmeyer250
	case "media", "media_bottle_500ml":
		return labsticker.VesselMediaBottle500
	case "gl45", "bottle", "reagent_bottle_gl45":
		return labsticker.VesselReagentGL45
	default:
		return labsticker.VesselFalcon15
	}
}

// ---- L2 #2: transfer (bezier arc + ShapeText-measured pill + RatioBar / ArcConnect) ----

func renderTransfer(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	from := propString(node, "from", ctx, "Source")
	to := propString(node, "to", ctx, "Target")
	volRaw, _ := resolveProp(node, "volume", ctx)
	volStr := formatQuantity(volRaw, "")
	if volStr == "" {
		volStr = propString(node, "label", ctx, "Transfer")
	}
	frac, hasFrac := propFloat(node, "fraction", ctx)
	overfill, _ := propFloat(node, "overfill", ctx)

	if ctx.Density == DensityChip {
		return ui.Text(from+" → "+to+" · "+volStr).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.TextColor(tok.TextMuted),
			s.SingleLine(true),
			s.Ellipsis("…"),
		)
	}

	// Interactive ArcConnect in Workspace mode when candidate targets are declared.
	if ctx.Density == DensityWorkspace && !ctx.ReadOnly {
		if rawTargets, ok := resolveProp(node, "targets", ctx); ok {
			if targets := parseArcTargets(rawTargets); len(targets) > 0 {
				targetSig := ui.NewSignal(to)
				opts := []interact.ArcConnectOption{
					interact.WithArcLabel(volStr),
					interact.WithArcSource(from, 28, 48),
					interact.WithArcTargets(targets),
					interact.WithArcHooks(interact.DragHooks[interact.ArcRebind]{
						OnCommit: func(_, final interact.ArcRebind) {
							if ctx.Host != nil {
								ctx.Host.SetState(bindingStateID(node, "to"), final.TargetRef)
							}
						},
					}),
				}
				if ctx.Host != nil && ctx.Host.Controller() != nil {
					opts = append(opts, interact.WithArcController(ctx.Host.Controller()))
				}
				return interact.ArcConnect(tok, targetSig, opts...)
			}
		}
	}

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			renderNodePill(tok, from)
			// Bezier transfer arc with ShapeText-measured volume capsule (no rune-count guessing).
			ui.Box().Style(s.Grow(1), s.MinWidth(48), s.Height(float32(tok.Spacing24))).Draw(func(p *ui.Painter, r ui.Rect) {
				if r.W <= 12 {
					return
				}
				x0, y0 := r.X+4, r.Y+r.H*0.62
				x1, y1 := r.X+r.W-6, r.Y+r.H*0.62
				ctrlY := r.Y + 2
				arc := &ui.Path{}
				arc.MoveTo(x0, y0).CubeTo(x0+(x1-x0)*0.25, ctrlY, x0+(x1-x0)*0.75, ctrlY, x1, y1)
				p.StrokePath(arc, 1.4, tok.Accent)
				// Arrowhead
				p.Line(x1-5, y1-3, x1, y1, 1.4, tok.Accent)
				p.Line(x1-5, y1+3, x1, y1, 1.4, tok.Accent)

				// Exact ShapeText pill measurement.
				st := s.Of(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"))
				tl := p.ShapeText(volStr, st, r.W)
				if tl != nil && tl.Width > 0 {
					pw := tl.Width + float32(tok.Spacing12)
					ph := tl.Height + float32(tok.Spacing4)
					px := r.X + (r.W-pw)*0.5
					py := r.Y + (r.H-ph)*0.5 - 2
					pillR := ui.Rect{X: px, Y: py, W: pw, H: ph}
					p.Fill(pillR, tok.Surface, float32(tok.PillRadius))
					p.Border(pillR, tok.Line2, 1, float32(tok.PillRadius))
					p.Text(tl, px+float32(tok.Spacing12)*0.5, py+float32(tok.Spacing4)*0.5, tok.Text)
				}
			})
			renderNodePill(tok, to)
		})
		if hasFrac {
			opts := []geo.RatioOption{geo.WithRatioHeight(6), geo.WithRatioLabel(volStr)}
			if overfill > 0 {
				opts = append(opts, geo.WithOverfill(float32(overfill)))
			}
			geo.RatioBar(tok, []geo.RatioSegment{{Fraction: clampF32(float32(frac), 0, 1), Color: tok.Accent}}, opts...)
		}
	})
}

func renderNodePill(tok tokens.Tokens, label string) {
	ui.Box().
		Style(
			s.Background(tok.Fill2),
			s.Radius(float32(tok.ControlRadius)),
			s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			s.NoShrink(true),
		).
		Children(func() {
			ui.Text(label).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Medium),
				s.TextColor(tok.Text),
				s.SingleLine(true),
			)
		})
}

// ---- L2 #3: matrix (DotMatrix + pseudoreplication warning + mini well grid / MatrixBrush) ----

func renderMatrix(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	label := firstNonEmpty(node.Title, propString(node, "label", ctx, "Matrix"))
	clusters, hasClusters := propFloat(node, "clusters", ctx)
	perCluster, hasPer := propFloat(node, "per_cluster", ctx)
	rowsF, _ := propFloat(node, "rows", ctx)
	colsF, _ := propFloat(node, "cols", ctx)
	role := parseDotRole(propString(node, "role", ctx, "treatment"))

	// If biological × technical replicate structure is specified, render geo.DotMatrix directly.
	if hasClusters && hasPer {
		n, k := int(clusters), int(perCluster)
		pseudoWarn := n == 1 && k >= 4
		return ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(float32(tok.Spacing8))).Children(func() {
			geo.DotMatrix(tok, n, k, geo.WithRole(role), geo.WithDotLabel(label))
			if pseudoWarn {
				ui.Text(fmt.Sprintf("n=%d × %d (pseudorep)", n, k)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Warning),
					s.SingleLine(true),
				)
			} else {
				ui.Text(fmt.Sprintf("n=%d × %d", n, k)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
			}
		})
	}

	rows := int(rowsF)
	cols := int(colsF)
	if rows <= 0 {
		rows = 4
	}
	if cols <= 0 {
		cols = 6
	}
	if rows > 8 {
		rows = 8
	}
	if cols > 12 {
		cols = 12
	}

	cells := parseMatrixCells(node, ctx)

	if ctx.Density == DensityChip {
		return ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
			geo.ProgressRing(tok, float32(len(cells))/float32(rows*cols), geo.WithProgressSize(float32(tok.IconMd)), geo.WithProgressLabel(label))
			ui.Text(fmt.Sprintf("%d/%d", len(cells), rows*cols)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
		})
	}

	// Interactive MatrixBrush in Workspace mode when not read-only.
	if ctx.Density == DensityWorkspace && !ctx.ReadOnly {
		opts := []interact.MatrixBrushOption{
			interact.WithMatrixLabel(label),
			interact.WithMatrixSelectHooks(interact.DragHooks[[]string]{
				OnCommit: func(_, final []string) {
					if ctx.Host != nil {
						ctx.Host.SetState(bindingStateID(node, "selection"), final)
					}
				},
			}),
		}
		if ctx.Host != nil && ctx.Host.Controller() != nil {
			opts = append(opts, interact.WithMatrixController(ctx.Host.Controller()))
		}
		return interact.MatrixBrush(tok, rows, cols, opts...)
	}

	palette := tokens.CategoricalPalette(tok.Dark)
	h := float32(rows*12 + 12)
	if ctx.Density == DensityCompact && h > 56 {
		h = 56
	}
	return ui.Box().
		Label(label).
		Style(
			s.Width(s.Fill),
			s.Height(h),
			s.Background(tok.Fill1),
			s.Radius(tokens.ConcentricRadius(SurfaceRadius(ctx), float32(tok.Spacing4))),
		).
		Draw(func(p *ui.Painter, r ui.Rect) {
			pad := float32(tok.Spacing8)
			gw := r.W - pad*2
			gh := r.H - pad*2
			if gw <= 0 || gh <= 0 {
				return
			}
			cw := gw / float32(cols)
			ch := gh / float32(rows)
			rad := cw
			if ch < rad {
				rad = ch
			}
			rad = rad * 0.34
			if rad < 2.2 {
				rad = 2.2
			}
			for rr := 0; rr < rows; rr++ {
				for cc := 0; cc < cols; cc++ {
					cx := r.X + pad + (float32(cc)+0.5)*cw
					cy := r.Y + pad + (float32(rr)+0.5)*ch
					key := interact.FormatWellID(rr, cc)
					well := &ui.Path{}
					well.Circle(cx, cy, rad)
					if catIdx, filled := cells[key]; filled {
						col := palette[catIdx%len(palette)].Alpha(0.78)
						p.FillPath(well, col)
					} else {
						p.StrokePath(well, 0.85, tok.Line2)
					}
				}
			}
		})
}

// ---- L2 #4: layer (visibility switch + opacity DensityMeter + composited slot) ----

func renderLayer(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	name := firstNonEmpty(propString(node, "name", ctx, ""), node.Title, node.ID)
	visible := propBool(node, "visible", ctx, true)
	opacityRaw, hasOp := propFloat(node, "opacity", ctx)
	if !hasOp {
		opacityRaw = 1
	}
	opacity := clampF32(float32(opacityRaw), 0, 1)

	state := geo.StatusActive
	if !visible {
		state = geo.StatusExcluded
	}
	childCtx := ctx.DeeperCtx("layer", SurfaceRadius(ctx), float32(tok.Spacing4))
	childIDs := visibleChildIDs(ctx.Doc, containerChildIDs(node), childCtx)

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
		btn := ui.ButtonBase().
			Label(name).
			Disabled(ctx.ReadOnly).
			Style(
				s.Width(s.Fill),
				s.MinHeight(float32(tok.RowHeight)),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(float32(tok.Spacing8)),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Hover(s.Background(tok.GhostHover)),
			).
			OnClick(func() {
				if ctx.Host != nil && !ctx.ReadOnly {
					ctx.Host.SetState(bindingStateID(node, "visible"), !visible)
				}
			})
		btn.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.MinWidth(0)).Children(func() {
				geo.StatusGlyph(tok, state, geo.WithStatusSize(float32(tok.IconSm)))
				txtCol := tok.Text
				if !visible {
					txtCol = tok.TextMuted
				}
				ui.Text(name).Style(
					s.FontSize(float32(tok.TextData)),
					s.TextColor(txtCol),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
				geo.DensityMeter(tok, opacity, geo.WithDensityWidth(32), geo.WithDensityLabel(name+" opacity"))
				ui.Text(fmt.Sprintf("%.0f%%", opacity*100)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
			})
		})

		if visible && len(childIDs) > 0 {
			ui.Box().Style(s.Width(s.Fill), s.MinWidth(0), s.Opacity(opacity)).Children(func() {
				renderSiblingList(childIDs, childCtx, "layer", false)
			})
		}
	})
}

// ---- L2 #5: stat_plot (RangeGauge rows in Compact/Body, detailed plot in Workspace) ----

func renderStatPlot(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	label := firstNonEmpty(node.Title, propString(node, "label", ctx, ""), propString(node, "model", ctx, "Stat Plot"))
	items := parseRangeItems(node, ctx)
	if len(items) == 0 {
		val, okV := propFloat(node, "value", ctx)
		low, okL := propFloat(node, "low", ctx)
		high, okH := propFloat(node, "high", ctx)
		if okV && okL && okH {
			items = []rangeItem{{Label: label, Value: val, Low: low, High: high, Flag: parseRangeFlag(propString(node, "flag", ctx, ""))}}
		}
	}
	if len(items) == 0 {
		return renderChart(node, ctx)
	}

	overflow := 0
	maxItems := MaxPreviewRows
	if ctx.Density == DensityChip {
		maxItems = 1
	} else if ctx.Density == DensityCompact {
		maxItems = 3
	}
	if len(items) > maxItems {
		overflow = len(items) - maxItems
		items = items[:maxItems]
	}

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
		for _, it := range items {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(it.Label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
					s.Ellipsis("…"),
					s.NoShrink(true),
				)
				geo.RangeGauge(tok, float32(it.Value), float32(it.Low), float32(it.High),
					geo.WithOutOfRangeState(it.Flag),
					geo.WithRangeLabel(it.Label),
				)
				ui.Text(formatAny(it.Value)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
					s.SingleLine(true),
					s.NoShrink(true),
				)
			})
		}
		if overflow > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				renderOverflowPill(tok, overflow)
			})
		}
	})
}

// ---- L2 #6: spatial_annotation (hairline leader + ShapeText-measured pill) ----

func renderSpatialAnnotation(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	text := propString(node, "text", ctx, firstNonEmpty(node.Title, ""))
	if text == "" {
		return ui.Element{}
	}
	target := propString(node, "target_id", ctx, "")
	if ctx.Density == DensityChip {
		return ui.Text(text).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
	}

	return ui.Box().
		Label(firstNonEmpty(target, text)).
		Style(s.Width(s.Fill), s.Height(float32(tok.Spacing24))).
		Draw(func(p *ui.Painter, r ui.Rect) {
			cy := r.Y + r.H*0.5
			ax := r.X + 6
			// Anchor dot
			dot := &ui.Path{}
			dot.Circle(ax, cy, 2.5)
			p.FillPath(dot, tok.Accent)

			// ShapeText exact pill width
			st := s.Of(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium))
			tl := p.ShapeText(text, st, maxF32(20, r.W-36))
			if tl == nil {
				return
			}
			pillX := ax + 18
			pw := tl.Width + float32(tok.Spacing12)
			ph := tl.Height + float32(tok.Spacing4)
			if pillX+pw > r.X+r.W {
				pw = maxF32(16, r.X+r.W-pillX)
			}
			p.Line(ax+2.5, cy, pillX, cy, 1, tok.Line3)
			pillR := ui.Rect{X: pillX, Y: cy - ph*0.5, W: pw, H: ph}
			p.Fill(pillR, tok.Surface, float32(tok.PillRadius))
			p.Border(pillR, tok.Line2, 1, float32(tok.PillRadius))
			p.Text(tl, pillX+float32(tok.Spacing12)*0.5, pillR.Y+float32(tok.Spacing4)*0.5, tok.Text)
		})
}

// ---- L2 #7: scale_bar (calibrated physical bar; "Not to scale" when uncalibrated) ----

func renderScaleBar(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	lenRaw, okLen := propFloat(node, "length", ctx)
	pxPerUnit, okPx := propFloat(node, "px_per_unit", ctx)
	unit := propString(node, "unit", ctx, "µm")
	if m, ok := node.Props["length"].(map[string]any); ok {
		if u := formatAny(m["unit"]); u != "" {
			unit = u
		}
	}

	// Scientific guardrail: never draw a fake scale bar without valid calibration.
	if !okLen || !okPx || lenRaw <= 0 || pxPerUnit <= 0 {
		return ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
			geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(float32(tok.IconSm)))
			ui.Text("Not to scale").Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.Warning),
				s.SingleLine(true),
			)
		})
	}

	barW := clampF32(float32(lenRaw*pxPerUnit), 28, 180)
	label := fmt.Sprintf("%s %s", formatAny(lenRaw), unit)

	return ui.Column().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
		ui.Box().Label("Scale bar "+label).Style(s.Width(barW), s.Height(10)).Draw(func(p *ui.Painter, r ui.Rect) {
			cy := r.Y + r.H*0.5
			p.Line(r.X, cy, r.X+r.W, cy, 1.5, tok.Text)
			p.Line(r.X, cy-4, r.X, cy+4, 1.2, tok.Text)
			p.Line(r.X+r.W, cy-4, r.X+r.W, cy+4, 1.2, tok.Text)
			p.Line(r.X+r.W*0.5, cy-2, r.X+r.W*0.5, cy+2, 1.0, tok.TextMuted)
		})
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.TextColor(tok.TextMuted),
			s.SingleLine(true),
		)
	})
}

// ---- L2 #8: axis (linear / log10 hairline axis + interactive AxisHandle in Workspace) ----

func renderAxis(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	label := firstNonEmpty(propString(node, "label", ctx, ""), node.Title)
	unit := propString(node, "unit", ctx, "")
	scale := strings.ToLower(strings.TrimSpace(propString(node, "scale", ctx, "linear")))
	lo, hasLo := propFloat(node, "min", ctx)
	hi, hasHi := propFloat(node, "max", ctx)
	if !hasLo {
		lo = 0
	}
	if !hasHi || hi <= lo {
		hi = 100
	}

	axisTitle := label
	if unit != "" {
		if scale == "log10" {
			axisTitle = fmt.Sprintf("%s (log₁₀ %s)", label, unit)
		} else {
			axisTitle = fmt.Sprintf("%s (%s)", label, unit)
		}
	}

	// Interactive threshold handle in Workspace mode when a state value is bound.
	if ctx.Density == DensityWorkspace && !ctx.ReadOnly {
		if val, ok := propFloat(node, "value", ctx); ok {
			sig := ui.NewSignal(clampF64(val, lo, hi))
			stateID := bindingStateID(node, "value")
			orient := interact.AxisVertical
			if strings.EqualFold(propString(node, "orientation", ctx, "vertical"), "horizontal") {
				orient = interact.AxisHorizontal
			}
			opts := []interact.AxisHandleOption{
				interact.WithAxisLabel(firstNonEmpty(axisTitle, "Axis")),
				interact.WithAxisOrientation(orient),
				interact.WithAxisConstraint(interact.Constraint{
					Min: lo, Max: hi, HardMin: lo, HardMax: hi, HasHardMin: true, HasHardMax: true, Unit: unit,
				}),
				interact.WithAxisHooks(mergeFloatHooks(ctx, bindingRawRef(node, "value"), stateID)),
			}
			if ctx.Host != nil && ctx.Host.Controller() != nil {
				opts = append(opts, interact.WithAxisController(ctx.Host.Controller()))
			}
			return interact.AxisHandle(tok, sig, opts...)
		}
	}

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(12)).Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + 2
			p.Line(r.X, y, r.X+r.W, y, 1, tok.Line3)
			for i := 0; i <= 4; i++ {
				tx := r.X + r.W*float32(i)/4
				tickH := float32(4)
				if i == 0 || i == 4 {
					tickH = 7
				}
				p.Line(tx, y, tx, y+tickH, 1, tok.Line3)
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(formatAny(lo)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextPlaceholder), s.SingleLine(true))
			if axisTitle != "" {
				ui.Text(axisTitle).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
			}
			ui.Text(formatAny(hi)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextPlaceholder), s.SingleLine(true))
		})
	})
}

// ---- L2 #9: legend (inline borderless dot swatches capped at MaxLegendPills=12 + "+N") ----

type legendItem struct {
	Label string
	Color s.Color
}

func parseLegendItems(node *ir.ComponentInstance, ctx RenderCtx) []legendItem {
	raw, ok := resolveProp(node, "items", ctx)
	if !ok || raw == nil {
		return nil
	}
	palette := tokens.CategoricalPalette(ctx.Tok.Dark)
	var out []legendItem
	switch list := raw.(type) {
	case []string:
		for i, lbl := range list {
			out = append(out, legendItem{Label: lbl, Color: palette[i%len(palette)]})
		}
	case []any:
		for i, item := range list {
			switch x := item.(type) {
			case string:
				out = append(out, legendItem{Label: x, Color: palette[i%len(palette)]})
			case map[string]any:
				lbl := firstNonEmpty(formatAny(x["label"]), formatAny(x["name"]))
				if lbl == "" {
					continue
				}
				col := palette[i%len(palette)]
				if tone := formatAny(x["tone"]); tone != "" {
					col = ToneColor(ctx.Tok, tone, propBool(node, "qc_pass", ctx, false))
				}
				out = append(out, legendItem{Label: lbl, Color: col})
			}
		}
	}
	return out
}

func renderLegend(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	items := parseLegendItems(node, ctx)
	if len(items) == 0 {
		return ui.Element{}
	}
	overflow := 0
	if len(items) > MaxLegendPills {
		overflow = len(items) - MaxLegendPills
		items = items[:MaxLegendPills]
	}

	return ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
		for _, it := range items {
			col := it.Color
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(col), s.NoShrink(true))
				ui.Text(it.Label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
			})
		}
		if overflow > 0 {
			renderOverflowPill(tok, overflow)
		}
	})
}

// ---- L2 #10: curve (calibration curve + LLOQ-ULOQ band + locked eq/R² + CurveNode) ----

func renderCurve(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	title := firstNonEmpty(node.Title, propString(node, "title", ctx, ""))
	eq := propString(node, "equation", ctx, "")
	r2, hasR2 := propFloat(node, "r_squared", ctx)
	lloq, hasLLOQ := propFloat(node, "lloq", ctx)
	uloq, hasULOQ := propFloat(node, "uloq", ctx)
	pts := extractXYPoints(node, ctx, "points")

	if ctx.Density == DensityChip {
		txt := firstNonEmpty(title, "Curve")
		if hasR2 {
			txt = fmt.Sprintf("R² %.4f", r2)
		}
		return ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Width(32), s.Height(16)).Draw(func(p *ui.Painter, r ui.Rect) {
				drawMinimalCurve(p, r, tok, pts, lloq, uloq, false, true)
			})
			ui.Text(txt).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
		})
	}

	h := float32(128)
	if ctx.Density == DensityCompact {
		h = 84
	} else if ctx.Density == DensityWorkspace {
		h = 188
	}

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
		if title != "" || hasR2 {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(firstNonEmpty(title, "Calibration Curve")).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
				if hasR2 {
					ui.Text(fmt.Sprintf("R² = %.4f", r2)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.Text),
						s.SingleLine(true),
					)
				}
			})
		}

		// Interactive CurveNode in Workspace when editing a single highlighted point.
		if ctx.Density == DensityWorkspace && !ctx.ReadOnly && len(pts) > 0 && propBool(node, "interactive", ctx, false) {
			ptSig := ui.NewSignal(interact.CurvePoint{X: pts[0].x, Y: pts[0].y, Excluded: pts[0].excluded, Label: pts[0].label})
			opts := []interact.CurveNodeOption{
				interact.WithCurveNodeLabel(firstNonEmpty(title, "Curve Point")),
				interact.WithCurveNodeCanvas(280, h),
				interact.WithCurveNodeHooks(interact.DragHooks[interact.CurvePoint]{
					OnCommit: func(_, final interact.CurvePoint) {
						if ctx.Host != nil {
							ctx.Host.SetState(bindingStateID(node, "points"), map[string]any{"x": final.X, "y": final.Y, "excluded": final.Excluded})
						}
					},
				}),
			}
			if ctx.Host != nil && ctx.Host.Controller() != nil {
				opts = append(opts, interact.WithCurveNodeController(ctx.Host.Controller()))
			}
			interact.CurveNode(tok, ptSig, opts...)
		} else {
			ui.Box().
				Label(firstNonEmpty(title, "Curve")).
				Style(
					s.Width(s.Fill),
					s.Height(h),
					s.Background(tok.Fill1),
					s.Radius(tokens.ConcentricRadius(SurfaceRadius(ctx), float32(tok.Spacing4))),
				).
				Draw(func(p *ui.Painter, r ui.Rect) {
					drawMinimalCurve(p, r, tok, pts, lloq, uloq, hasLLOQ && hasULOQ, ctx.Density == DensityCompact)
				})
		}

		if eq != "" && ctx.Density != DensityCompact {
			renderMonoPill(tok, eq)
		}
	})
}

// ---- L2 #11: group_band (categorical vertical bar + DotMatrix / ClusterHandle) ----

func renderGroupBand(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	groupID := propString(node, "group_id", ctx, node.ID)
	label := firstNonEmpty(propString(node, "label", ctx, ""), node.Title, groupID)
	clustersF, hasC := propFloat(node, "clusters", ctx)
	perF, hasP := propFloat(node, "per_cluster", ctx)
	n, k := 3, 3
	if hasC {
		n = int(clustersF)
	}
	if hasP {
		k = int(perF)
	}
	role := parseDotRole(propString(node, "role", ctx, "treatment"))
	palette := tokens.CategoricalPalette(tok.Dark)
	catIdx := 0
	if ci, ok := propFloat(node, "color_index", ctx); ok && ci >= 0 {
		catIdx = int(ci)
	}
	barColor := palette[catIdx%len(palette)]

	return ui.Row().
		Style(
			s.Width(s.Fill),
			s.MinWidth(0),
			s.MinHeight(float32(tok.RowHeight)),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(float32(tok.Spacing8)),
		).
		Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.MinWidth(0)).Children(func() {
				// 3×14px categorical swatch bar (never floods row background with saturated tint).
				ui.Box().Style(s.Width(3), s.Height(14), s.Radius(float32(tok.PillRadius)), s.Background(barColor), s.NoShrink(true))
				ui.Text(label).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Medium),
					s.TextColor(tok.Text),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.NoShrink(true)).Children(func() {
				if ctx.Density == DensityWorkspace && !ctx.ReadOnly {
					countSig := ui.NewSignal(interact.ClusterCount{Clusters: n, PerCluster: k})
					opts := []interact.ClusterHandleOption{
						interact.WithClusterLabel(label),
						interact.WithClusterRole(role),
						interact.WithClusterHooks(interact.DragHooks[interact.ClusterCount]{
							OnCommit: func(_, final interact.ClusterCount) {
								if ctx.Host != nil {
									ctx.Host.SetState(bindingStateID(node, "clusters"), final.Clusters)
									ctx.Host.SetState(bindingStateID(node, "per_cluster"), final.PerCluster)
								}
							},
						}),
					}
					if ctx.Host != nil && ctx.Host.Controller() != nil {
						opts = append(opts, interact.WithClusterController(ctx.Host.Controller()))
					}
					interact.ClusterHandle(tok, countSig, opts...)
				} else {
					geo.DotMatrix(tok, n, k, geo.WithRole(role), geo.WithDotColor(barColor), geo.WithDotLabel(label))
					ui.Text(fmt.Sprintf("n=%d × %d rep", n, k)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
					)
				}
			})
		})
}

// ---- Ergonomic L2 helpers: timeline, checklist, ratio_bar, range_gauge ----

func renderTimeline(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	raw, _ := resolveProp(node, "steps", ctx)
	var nodes []geo.StepRailNode
	if list, ok := raw.([]any); ok {
		for i, item := range list {
			if m, ok := item.(map[string]any); ok {
				nodes = append(nodes, geo.StepRailNode{
					Index:  fmt.Sprintf("%d", i+1),
					Label:  firstNonEmpty(formatAny(m["label"]), formatAny(m["title"])),
					Meta:   formatAny(m["meta"]),
					State:  ToneStatusState(formatAny(m["state"])),
					Active: formatAny(m["state"]) == "active",
				})
			}
		}
	}
	if len(nodes) == 0 {
		return ui.Element{}
	}
	axis := geo.AxisHorizontal
	if strings.EqualFold(propString(node, "axis", ctx, ""), "vertical") || ctx.Density == DensityCompact {
		axis = geo.AxisVertical
	}
	return geo.StepRail(tok, nodes, geo.WithStepAxis(axis), geo.WithStepRailLabel(firstNonEmpty(node.Title, "Timeline")))
}

func renderChecklist(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	raw, _ := resolveProp(node, "items", ctx)
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return ui.Element{}
	}
	if len(list) > MaxPreviewRows {
		list = list[:MaxPreviewRows]
	}
	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
		for i, item := range list {
			idx := i
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			lbl := firstNonEmpty(formatAny(m["label"]), formatAny(m["text"]))
			done, _ := m["done"].(bool)
			state := geo.StatusPlanned
			if done {
				state = geo.StatusDone
			}
			row := ui.ButtonBase().
				Label(lbl).
				Disabled(ctx.ReadOnly).
				Style(
					s.Width(s.Fill),
					s.MinHeight(float32(tok.RowHeight)),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
					s.Padding(float32(tok.Spacing4), 0),
				).
				OnClick(func() {
					if ctx.Host != nil && !ctx.ReadOnly {
						ctx.Host.SetState(fmt.Sprintf("%s.items.%d.done", node.ID, idx), !done)
					}
				})
			row.Children(func() {
				geo.StatusGlyph(tok, state, geo.WithStatusSize(float32(tok.IconSm)))
				txtCol := tok.Text
				if done {
					txtCol = tok.TextMuted
				}
				ui.Text(lbl).Style(s.FontSize(float32(tok.TextData)), s.TextColor(txtCol), s.SingleLine(true), s.Ellipsis("…"))
			})
		}
	})
}

func renderRatioBarAtom(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	raw, _ := resolveProp(node, "segments", ctx)
	palette := tokens.CategoricalPalette(tok.Dark)
	var segs []geo.RatioSegment
	if list, ok := raw.([]any); ok {
		for i, item := range list {
			if m, ok := item.(map[string]any); ok {
				f, _ := toFloat64(m["fraction"])
				segs = append(segs, geo.RatioSegment{
					Fraction: float32(f),
					Color:    palette[i%len(palette)],
					Label:    formatAny(m["label"]),
				})
			}
		}
	}
	if len(segs) == 0 {
		f, _ := propFloat(node, "value", ctx)
		segs = []geo.RatioSegment{{Fraction: clampF32(float32(f), 0, 1), Color: tok.Accent}}
	}
	opts := []geo.RatioOption{geo.WithRatioLabel(firstNonEmpty(node.Title, "Ratio"))}
	if over, ok := propFloat(node, "overfill", ctx); ok && over > 0 {
		opts = append(opts, geo.WithOverfill(float32(over)))
	}
	return geo.RatioBar(tok, segs, opts...)
}

func renderRangeGaugeAtom(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	val, _ := propFloat(node, "value", ctx)
	low, _ := propFloat(node, "low", ctx)
	high, hasH := propFloat(node, "high", ctx)
	if !hasH {
		high = low + 100
	}
	flag := parseRangeFlag(propString(node, "flag", ctx, ""))
	return geo.RangeGauge(ctx.Tok, float32(val), float32(low), float32(high),
		geo.WithOutOfRangeState(flag),
		geo.WithRangeLabel(firstNonEmpty(node.Title, propString(node, "label", ctx, "Range"))),
	)
}

// ---- Local parsing helpers ----

type rangeItem struct {
	Label string
	Value float64
	Low   float64
	High  float64
	Flag  geo.RangeFlag
}

func parseRangeItems(node *ir.ComponentInstance, ctx RenderCtx) []rangeItem {
	raw, ok := resolveProp(node, "dataset", ctx)
	if !ok || raw == nil {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	var out []rangeItem
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			v, okV := toFloat64(m["value"])
			l, okL := toFloat64(m["low"])
			h, okH := toFloat64(m["high"])
			if okV && okL && okH {
				out = append(out, rangeItem{
					Label: firstNonEmpty(formatAny(m["label"]), formatAny(m["id"])),
					Value: v,
					Low:   l,
					High:  h,
					Flag:  parseRangeFlag(formatAny(m["flag"])),
				})
			}
		}
	}
	return out
}

func parseRangeFlag(raw string) geo.RangeFlag {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "in":
		return geo.RangeIn
	case "below", "lloq":
		return geo.RangeBelow
	case "above", "uloq":
		return geo.RangeAbove
	default:
		return geo.RangeAuto
	}
}

func parseDotRole(raw string) geo.DotRole {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "control":
		return geo.DotControl
	case "blank":
		return geo.DotBlank
	case "warn", "pseudorep":
		return geo.DotWarn
	default:
		return geo.DotTreatment
	}
}

func parseMatrixCells(node *ir.ComponentInstance, ctx RenderCtx) map[string]int {
	out := map[string]int{}
	raw, ok := resolveProp(node, "cells", ctx)
	if !ok || raw == nil {
		return out
	}
	if m, ok := raw.(map[string]any); ok {
		for k, v := range m {
			if idx, okF := toFloat64(v); okF {
				out[strings.ToUpper(strings.TrimSpace(k))] = int(idx)
			} else {
				out[strings.ToUpper(strings.TrimSpace(k))] = 0
			}
		}
	}
	return out
}

func parseArcTargets(raw any) []interact.ArcTarget {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	var out []interact.ArcTarget
	for i, item := range list {
		if m, ok := item.(map[string]any); ok {
			x, _ := toFloat64(m["x"])
			y, _ := toFloat64(m["y"])
			if x == 0 {
				x = 220
			}
			if y == 0 {
				y = float64(28 + i*32)
			}
			valid := true
			if v, has := m["valid"].(bool); has {
				valid = v
			}
			out = append(out, interact.ArcTarget{
				ID:    firstNonEmpty(formatAny(m["id"]), fmt.Sprintf("t%d", i+1)),
				Label: firstNonEmpty(formatAny(m["label"]), formatAny(m["id"])),
				X:     float32(x),
				Y:     float32(y),
				Valid: valid,
			})
		}
	}
	return out
}

func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
