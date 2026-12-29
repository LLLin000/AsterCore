package asterviz_atoms

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func numericText(ctx RenderCtx, text string) ui.Element {
	el := ui.Text(text)
	if ctx.MotionOK && !motion.ReducedMotionEnabled() {
		el.ContentTransition(motion.NumericRoll())
	}
	return el
}

func renderText(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	text := propString(node, "text", ctx, firstNonEmpty(node.Title, ""))
	if text == "" {
		return ui.Element{}
	}
	variant := strings.ToLower(strings.TrimSpace(propString(node, "variant", ctx, "body")))
	tone := propString(node, "tone", ctx, "")

	color := tok.Text
	size := float32(tok.TextBody)
	weight := s.Regular
	if tone != "" {
		color = ToneColor(tok, tone, propBool(node, "qc_pass", ctx, false))
	}

	switch variant {
	case "heading":
		size = float32(tok.TextSection)
		weight = s.Semibold
	case "caption", "meta":
		size = float32(tok.TextMeta)
		if tone == "" {
			color = tok.TextMuted
		}
	case "mono", "formula":
		return renderMonoPill(tok, text)
	default:
		if ctx.Density == DensityChip {
			size = float32(tok.TextMeta)
		} else if ctx.Density == DensityCompact {
			size = float32(tok.TextData)
		}
	}

	attrs := []s.Attr{
		s.FontSize(size),
		s.FontWeight(weight),
		s.TextColor(color),
		s.MinWidth(0),
	}
	if ctx.Density == DensityChip {
		attrs = append(attrs, s.SingleLine(true), s.Ellipsis("…"))
	} else if ctx.Density == DensityCompact && variant == "body" {
		attrs = append(attrs, s.Ellipsis("…"))
	}
	return ui.Text(text).Style(attrs...)
}

func renderFormula(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	text := firstNonEmpty(
		propString(node, "equation", ctx, ""),
		propString(node, "formula", ctx, ""),
		propString(node, "text", ctx, ""),
		node.Title,
	)
	if text == "" {
		return ui.Element{}
	}
	return renderMonoPill(ctx.Tok, text)
}

func renderMonoPill(tok tokens.Tokens, text string) ui.Element {
	return ui.Box().
		Style(
			s.Background(tok.Fill1),
			s.Radius(float32(tok.ControlRadius)),
			s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			s.MinWidth(0),
		).
		Children(func() {
			ui.Text(text).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.Text),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		})
}

func renderMetric(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	label := firstNonEmpty(propString(node, "label", ctx, ""), node.Title, node.ID)
	rawVal, _ := resolveProp(node, "value", ctx)
	unit := propString(node, "unit", ctx, "")
	valStr := formatQuantity(rawVal, "")
	if m, ok := rawVal.(map[string]any); ok && unit == "" {
		unit = formatAny(m["unit"])
	}
	if valStr == "" {
		valStr = "—"
	}
	delta := propString(node, "delta", ctx, "")
	tone := propString(node, "tone", ctx, "")
	qcPass := propBool(node, "qc_pass", ctx, false)

	valColor := tok.Text
	if tone != "" && tone != "neutral" {
		valColor = ToneColor(tok, tone, qcPass)
	}

	// Density 0: <=28px inline chip
	if ctx.Density == DensityChip {
		return ui.Row().
			Style(
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing4)),
				s.NoShrink(true),
			).
			Children(func() {
				ui.Text(label+":").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
				disp := valStr
				if unit != "" {
					disp = valStr + " " + unit
				}
				numericText(ctx, disp).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(valColor),
					s.SingleLine(true),
				)
			})
	}

	valSize := float32(tok.TextPage)
	if ctx.Density == DensityCompact {
		valSize = float32(tok.TextSection)
	}

	return ui.Column().
		Style(s.MinWidth(0), s.Gap(float32(tok.Spacing4))).
		Children(func() {
			ui.Text(label).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
			ui.Row().Style(s.Align(s.Baseline), s.Gap(float32(tok.Spacing4)), s.MinWidth(0)).Children(func() {
				numericText(ctx, valStr).Style(
					s.FontSize(valSize),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(valColor),
					s.SingleLine(true),
				)
				if unit != "" {
					ui.Text(unit).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
					)
				}
			})
			if delta != "" && ctx.Density == DensityWorkspace {
				ui.Text(delta).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(ToneColor(tok, tone, qcPass)),
					s.SingleLine(true),
				)
			}
		})
}

func renderBadge(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	text := propString(node, "text", ctx, firstNonEmpty(node.Title, ""))
	if text == "" {
		return ui.Element{}
	}
	tone := propString(node, "tone", ctx, "neutral")
	qcPass := propBool(node, "qc_pass", ctx, false)
	state := ToneStatusState(tone)
	glyphOpts := []geo.StatusOption{
		geo.WithStatusSize(float32(tok.IconSm)),
		geo.WithStatusLabel(text),
	}
	// Decision 2.A: StatusDone stays quiet monochrome unless real QC pass is declared.
	if qcPass && state == geo.StatusDone {
		glyphOpts = append(glyphOpts, geo.WithSignalDone())
	}

	if ctx.Density == DensityChip {
		return ui.Box().
			Label(text).
			Style(
				s.Width(float32(tok.IconBoxSize)),
				s.Height(float32(tok.IconBoxSize)),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
			).
			Children(func() {
				geo.StatusGlyph(tok, state, glyphOpts...)
			})
	}

	fg := tok.TextMuted
	bg := tok.Fill1
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "warn", "warning":
		fg = tok.Warning
		bg = tok.Warning.Alpha(0.10)
	case "error", "danger":
		fg = tok.Danger
		bg = tok.Danger.Alpha(0.10)
	case "accent", "info":
		fg = tok.Accent
		bg = tok.Fill2
	case "ok", "done", "pass", "success":
		if qcPass {
			fg = tok.Success
			bg = tok.Success.Alpha(0.10)
		}
	}

	return ui.Row().
		Label(text).
		Style(
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
			s.Padding(0, float32(tok.Spacing8)),
			s.Height(float32(tok.IconBoxSize)),
			s.Radius(float32(tok.PillRadius)),
			s.Background(bg),
			s.NoShrink(true),
		).
		Children(func() {
			geo.StatusGlyph(tok, state, glyphOpts...)
			ui.Text(text).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Medium),
				s.TextColor(fg),
				s.SingleLine(true),
			)
		})
}

func renderCallout(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	title := firstNonEmpty(node.Title, propString(node, "title", ctx, ""))
	body := propString(node, "text", ctx, "")
	tone := propString(node, "tone", ctx, "info")
	qcPass := propBool(node, "qc_pass", ctx, false)
	state := ToneStatusState(tone)
	glyphOpts := []geo.StatusOption{geo.WithStatusSize(float32(tok.IconMd))}
	if qcPass && state == geo.StatusDone {
		glyphOpts = append(glyphOpts, geo.WithSignalDone())
	}

	childCtx := ctx.DeeperCtx("callout", SurfaceRadius(ctx), float32(tok.Spacing8))
	childIDs := visibleChildIDs(ctx.Doc, containerChildIDs(node), childCtx)
	if title == "" && body == "" && len(childIDs) == 0 {
		return ui.Element{}
	}

	if ctx.Density == DensityChip {
		return geo.StatusGlyph(tok, state, append(glyphOpts, geo.WithStatusLabel(firstNonEmpty(title, body, tone)))...)
	}

	wash := tok.Fill1
	titleColor := tok.Text
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "warn", "warning":
		wash = tok.Warning.Alpha(0.08)
		titleColor = tok.Warning
	case "error", "danger":
		wash = tok.Danger.Alpha(0.08)
		titleColor = tok.Danger
	case "ok", "success":
		if qcPass {
			wash = tok.Success.Alpha(0.08)
			titleColor = tok.Success
		}
	}

	// Calm soft wash + leading StatusGlyph (zero rounded-card heavy side stripe).
	return ui.Row().
		Style(
			s.Width(s.Fill),
			s.MinWidth(0),
			s.Align(s.Start),
			s.Gap(float32(tok.Spacing8)),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Radius(tokens.ConcentricRadius(SurfaceRadius(ctx), float32(tok.Spacing4))),
			s.Background(wash),
		).
		Children(func() {
			ui.Box().Style(s.Width(float32(tok.IconBoxSize)), s.Height(float32(tok.IconBoxSize)), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				geo.StatusGlyph(tok, state, glyphOpts...)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
				if title != "" {
					ui.Text(title).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Semibold),
						s.TextColor(titleColor),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
				}
				if body != "" && ctx.Density != DensityCompact {
					ui.Text(body).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					)
				}
				if len(childIDs) > 0 && ctx.Density != DensityCompact {
					renderSiblingList(childIDs, childCtx, "callout", false)
				}
			})
		})
}

func renderProgress(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	val, _ := propFloat(node, "value", ctx)
	maxV, hasMax := propFloat(node, "max", ctx)
	if !hasMax || maxV <= 0 {
		maxV = 1
		if val > 1 && val <= 100 {
			maxV = 100
		}
	}
	frac := clampF32(float32(val/maxV), 0, 1)
	overfill, _ := propFloat(node, "overfill", ctx)
	label := propString(node, "label", ctx, node.Title)
	tone := propString(node, "tone", ctx, "")
	col := tok.Accent
	if tone != "" {
		col = ToneColor(tok, tone, propBool(node, "qc_pass", ctx, false))
	}

	switch ctx.Density {
	case DensityChip:
		return ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
			geo.ProgressRing(tok, frac,
				geo.WithProgressStyle(geo.StylePie),
				geo.WithProgressSize(float32(tok.IconMd)),
				geo.WithProgressColor(col),
				geo.WithProgressLabel(firstNonEmpty(label, "Progress")),
			)
			ui.Text(fmt.Sprintf("%.0f%%", frac*100)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
			)
		})
	case DensityCompact:
		return ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.NoShrink(true)).Children(func() {
			if label != "" {
				ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
			}
			geo.DensityMeter(tok, frac,
				geo.WithDensityWidth(36),
				geo.WithDensityColor(col),
				geo.WithDensityLabel(firstNonEmpty(label, "Progress")),
			)
			ui.Text(fmt.Sprintf("%.0f%%", frac*100)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
			)
		})
	default:
		barOpts := []geo.RatioOption{
			geo.WithRatioHeight(6),
			geo.WithRatioLabel(firstNonEmpty(label, "Progress")),
		}
		if ctx.Density == DensityWorkspace && overfill > 0 {
			barOpts = append(barOpts, geo.WithRatioHeight(8), geo.WithOverfill(float32(overfill)))
		}
		return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(firstNonEmpty(label, "Progress")).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
				pctText := fmt.Sprintf("%.0f%%", frac*100)
				if ctx.Density == DensityWorkspace && overfill > 0 {
					pctText = fmt.Sprintf("%.0f%% (+%.0f%%)", frac*100, overfill*100)
				}
				numericText(ctx, pctText).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
			})
			geo.RatioBar(tok, []geo.RatioSegment{{Fraction: frac, Color: col, Label: label}}, barOpts...)
		})
	}
}

func renderTable(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	cols := propStringSlice(node, "columns", ctx)
	rows := extractTableRows(node, ctx, cols)
	if len(cols) == 0 && len(rows) > 0 {
		for i := range rows[0] {
			cols = append(cols, fmt.Sprintf("Col %d", i+1))
		}
	}
	if len(cols) == 0 && len(rows) == 0 {
		return ui.Element{}
	}

	maxRows := MaxPreviewRows
	if ctx.Density == DensityChip {
		maxRows = 1
	} else if ctx.Density == DensityCompact {
		maxRows = 4
	}
	overflowRows := 0
	if len(rows) > maxRows {
		overflowRows = len(rows) - maxRows
		rows = rows[:maxRows]
	}

	// Precompute column classification ONCE before loops: O(R·C) instead of O(R²·C).
	isNumCol := make([]bool, len(cols))
	isShortCode := make([]bool, len(cols))
	for c := range cols {
		isNumCol[c] = isNumericColumn(rows, c)
		if c > 0 && !isNumCol[c] {
			short := len([]rune(cols[c])) <= 8
			for _, r := range rows {
				if c < len(r) && len([]rune(strings.TrimSpace(r[c]))) > 8 {
					short = false
					break
				}
			}
			isShortCode[c] = short
		}
	}

	// Priority-based column selection (preserve primary text + numeric + status before notes/timestamps).
	maxCols := len(cols)
	if ctx.Density == DensityChip && maxCols > 2 {
		maxCols = 2
	} else if ctx.Density == DensityCompact && maxCols > 3 {
		maxCols = 3
	}
	visCols := selectVisibleColumns(cols, isNumCol, maxCols)

	colStyle := func(c int, alignEnd bool) []s.Attr {
		align := s.Start
		if alignEnd {
			align = s.End
		}
		if isNumCol[c] {
			return []s.Attr{s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)}
		}
		if isShortCode[c] {
			return []s.Attr{s.NoShrink(true), s.MinWidth(0), s.Justify(align)}
		}
		return []s.Attr{s.Grow(2), s.Basis(0), s.MinWidth(0), s.Justify(align)}
	}

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
		// Header row (whisper muted 11px, hairline bottom border only — zero Excel grid).
		ui.Row().Style(
			s.Width(s.Fill),
			s.MinWidth(0),
			s.Padding(float32(tok.Spacing4), 0),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(tok.HairlineDivider),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			for _, c := range visCols {
				ui.Box().Style(colStyle(c, isNumCol[c])...).Children(func() {
					ui.Text(cols[c]).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Medium),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
				})
			}
		})

		for rIdx, row := range rows {
			border := s.BorderWidth(0, 0, 1, 0)
			if rIdx == len(rows)-1 && overflowRows == 0 {
				border = s.BorderWidth(0)
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.MinWidth(0),
				s.MinHeight(float32(tok.RowHeight)),
				s.Padding(float32(tok.Spacing4), 0),
				s.Align(s.Center),
				border,
				s.BorderColor(tok.HairlineDivider),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				for _, c := range visCols {
					cell := ""
					if c < len(row) {
						cell = row[c]
					}
					numeric := isNumCol[c] || looksNumeric(cell)
					ui.Box().Style(colStyle(c, numeric)...).Children(func() {
						attrs := []s.Attr{
							s.FontSize(float32(tok.TextData)),
							s.TextColor(tok.Text),
							s.SingleLine(true),
							s.Ellipsis("…"),
						}
						if numeric {
							attrs = append(attrs, s.FontFeatures("tnum"))
						}
						ui.Text(cell).Style(attrs...)
					})
				}
			})
		}

		if overflowRows > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Justify(s.End)).Children(func() {
				ui.Text(fmt.Sprintf("+%d more rows", overflowRows)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextPlaceholder),
				)
			})
		}
	})
}

func selectVisibleColumns(cols []string, isNumCol []bool, maxCols int) []int {
	if len(cols) == 0 {
		return nil
	}
	if maxCols <= 0 {
		maxCols = 1
	}
	if len(cols) <= maxCols {
		out := make([]int, len(cols))
		for i := range cols {
			out[i] = i
		}
		return out
	}
	prio := make([]int, len(cols))
	for i, name := range cols {
		low := strings.ToLower(strings.TrimSpace(name))
		switch {
		case i == 0:
			prio[i] = 3
		case strings.Contains(low, "note") || strings.Contains(low, "comment") || strings.Contains(low, "remark") ||
			strings.Contains(low, "time") || strings.Contains(low, "date") || strings.Contains(low, "updated") ||
			strings.Contains(low, "created") || strings.Contains(low, "备注") || strings.Contains(low, "说明") ||
			strings.Contains(low, "时间") || strings.Contains(low, "日期"):
			prio[i] = 0
		case isNumCol[i] || strings.Contains(low, "status") || strings.Contains(low, "state") ||
			strings.Contains(low, "flag") || strings.Contains(low, "qc") || strings.Contains(low, "pass") ||
			strings.Contains(low, "状态") || strings.Contains(low, "结果") || strings.Contains(low, "判定"):
			prio[i] = 2
		default:
			prio[i] = 1
		}
	}
	keep := make([]bool, len(cols))
	selected := 0
	for p := 3; p >= 0 && selected < maxCols; p-- {
		for i := range cols {
			if prio[i] == p && selected < maxCols {
				keep[i] = true
				selected++
			}
		}
	}
	out := make([]int, 0, selected)
	for i, ok := range keep {
		if ok {
			out = append(out, i)
		}
	}
	return out
}

func renderSVG(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	src := propString(node, "src", ctx, "")
	alt := propString(node, "alt", ctx, firstNonEmpty(node.Title, "Schematic"))

	var parsed *ui.SVG
	if strings.HasPrefix(strings.TrimSpace(src), "<svg") {
		if svg, err := ui.ParseSVG([]byte(src)); err == nil {
			parsed = svg
		}
	}

	h := float32(160)
	switch ctx.Density {
	case DensityChip:
		h = float32(tok.Spacing24)
	case DensityCompact:
		h = 96
	case DensityWorkspace:
		h = 240
	}

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Box().
			Label(alt).
			Style(
				s.Width(s.Fill),
				s.Height(h),
				s.Radius(tokens.ConcentricRadius(SurfaceRadius(ctx), float32(tok.Spacing4))),
				s.Background(tok.Fill1),
				s.Align(s.Center),
				s.Justify(s.Center),
			).
			Children(func() {
				if parsed != nil {
					ui.Icon(parsed).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else {
					ui.Text(alt).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
				}
			})
		if ctx.Density != DensityChip {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(alt).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text("Schematic").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextPlaceholder), s.SingleLine(true))
			})
		}
	})
}

func renderChart(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	title := firstNonEmpty(node.Title, propString(node, "title", ctx, ""))
	xLabel := propString(node, "x_label", ctx, "")
	yLabel := propString(node, "y_label", ctx, "")
	pts := extractXYPoints(node, ctx, "series")
	if len(pts) == 0 {
		pts = extractXYPoints(node, ctx, "points")
	}

	h := float32(128)
	switch ctx.Density {
	case DensityChip:
		h = float32(tok.Spacing24)
	case DensityCompact:
		h = 80
	case DensityWorkspace:
		h = 200
	}

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
		if title != "" && ctx.Density != DensityChip {
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		}
		ui.Box().
			Label(firstNonEmpty(title, "Chart")).
			Style(
				s.Width(s.Fill),
				s.Height(h),
				s.Background(tok.Fill1),
				s.Radius(tokens.ConcentricRadius(SurfaceRadius(ctx), float32(tok.Spacing4))),
			).
			Draw(func(p *ui.Painter, r ui.Rect) {
				drawMinimalCurve(p, r, tok, pts, 0, 0, false, ctx.Density == DensityChip)
			})
		if (xLabel != "" || yLabel != "") && ctx.Density != DensityChip && ctx.Density != DensityCompact {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(yLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextPlaceholder), s.SingleLine(true))
				ui.Text(xLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextPlaceholder), s.SingleLine(true))
			})
		}
	})
}

func renderInput(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	label := firstNonEmpty(propString(node, "label", ctx, ""), node.Title)
	unit := propString(node, "unit", ctx, "")
	placeholder := propString(node, "placeholder", ctx, "")
	rawVal, _ := resolveProp(node, "value", ctx)
	stateID := bindingStateID(node, "value")

	// Numeric bindings upgrade automatically to interact.InlineExact (calm tnum rest -> inline popover).
	if numVal, isNum := toFloat64(rawVal); isNum && propString(node, "type", ctx, "") != "text" {
		sig := ui.NewSignal(numVal)
		c := interact.Constraint{
			Unit:   unit,
			Locked: ctx.ReadOnly,
		}
		if decl, ok := findStateDecl(ctx.Doc, stateID); ok {
			if decl.Min != nil {
				c.Min, c.HardMin, c.HasHardMin = *decl.Min, *decl.Min, true
			}
			if decl.Max != nil {
				c.Max, c.HardMax, c.HasHardMax = *decl.Max, *decl.Max, true
			}
			if decl.Step != nil {
				c.Step = *decl.Step
			}
			if c.Unit == "" {
				c.Unit = decl.Unit
			}
		}
		hooks := mergeFloatHooks(ctx, bindingRawRef(node, "value"), stateID)
		return ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(float32(tok.Spacing8))).Children(func() {
			if label != "" {
				ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			}
			interact.InlineExact(tok, sig,
				interact.WithInlineLabel(firstNonEmpty(label, node.ID)),
				interact.WithInlineUnit(c.Unit),
				interact.WithInlineConstraint(c),
				interact.WithInlineHooks(hooks),
			)
		})
	}

	strSig := ui.NewSignal(formatAny(rawVal))
	return ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		if label != "" && ctx.Density != DensityChip {
			ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.NoShrink(true))
		}
		inp := components.TextBox(strSig, components.TextBoxOptions{
			Label:       firstNonEmpty(label, node.ID),
			Placeholder: placeholder,
		})
		inp.Disabled(ctx.ReadOnly).
			Style(s.Grow(1), s.MinWidth(0)).
			OnChange(func() {
				if ctx.Host != nil && !ctx.ReadOnly {
					ctx.Host.SetState(stateID, strSig.Peek())
				}
			})
		if unit != "" {
			// Locked scientific unit slot — read-only muted ink.
			ui.Text(unit).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
				s.NoShrink(true),
			)
		}
	})
}

func renderSlider(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	label := firstNonEmpty(propString(node, "label", ctx, ""), node.Title)
	val, _ := propFloat(node, "value", ctx)
	lo, hasLo := propFloat(node, "min", ctx)
	hi, hasHi := propFloat(node, "max", ctx)
	step, hasStep := propFloat(node, "step", ctx)
	unit := propString(node, "unit", ctx, "")
	stateID := bindingStateID(node, "value")

	if decl, ok := findStateDecl(ctx.Doc, stateID); ok {
		if !hasLo && decl.Min != nil {
			lo, hasLo = *decl.Min, true
		}
		if !hasHi && decl.Max != nil {
			hi, hasHi = *decl.Max, true
		}
		if !hasStep && decl.Step != nil {
			step, hasStep = *decl.Step, true
		}
		if unit == "" {
			unit = decl.Unit
		}
	}
	if !hasLo {
		lo = 0
	}
	if !hasHi || hi <= lo {
		hi = lo + 100
	}
	if !hasStep || step <= 0 {
		step = (hi - lo) / 100
	}

	if ctx.Density == DensityChip {
		return ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
			if label != "" {
				ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
			}
			ui.Text(formatAny(val)+unit).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
		})
	}

	sig := ui.NewSignal(clampF64(val, lo, hi))
	constraint := interact.Constraint{
		Min:         lo,
		Max:         hi,
		HardMin:     lo,
		HardMax:     hi,
		HasHardMin:  true,
		HasHardMax:  true,
		Step:        step,
		Unit:        unit,
		Locked:      ctx.ReadOnly,
		MaxRubberPx: interact.DefaultMaxRubberPx,
	}
	hooks := mergeFloatHooks(ctx, bindingRawRef(node, "value"), stateID)
	opts := []interact.ScrubTrackOption{
		interact.WithScrubTrackLabel(firstNonEmpty(label, node.ID)),
		interact.WithScrubTrackConstraint(constraint),
		interact.WithScrubTrackHooks(hooks),
		interact.WithScrubTrackValueLabel(true),
	}
	if ctx.Host != nil && ctx.Host.Controller() != nil {
		opts = append(opts, interact.WithScrubTrackController(ctx.Host.Controller()))
	}

	return ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
		if label != "" {
			ui.Text(label).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		}
		interact.ScrubTrack(tok, sig, opts...)
	})
}

func renderSelect(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	tok := ctx.Tok
	label := firstNonEmpty(propString(node, "label", ctx, ""), node.Title)
	options := propStringSlice(node, "options", ctx)
	stateID := bindingStateID(node, "value")
	if len(options) == 0 {
		if decl, ok := findStateDecl(ctx.Doc, stateID); ok {
			options = append([]string(nil), decl.Options...)
		}
	}
	cur := propString(node, "value", ctx, "")
	if cur == "" && len(options) > 0 {
		cur = options[0]
	}

	if ctx.Density == DensityChip {
		return ui.Row().Style(
			s.Align(s.Center),
			s.Padding(0, float32(tok.Spacing8)),
			s.Height(float32(tok.IconBoxSize)),
			s.Radius(float32(tok.PillRadius)),
			s.Background(tok.Fill1),
			s.NoShrink(true),
		).Children(func() {
			ui.Text(firstNonEmpty(cur, label)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text), s.SingleLine(true))
		})
	}

	sig := ui.NewSignal(cur)
	last := cur
	ui.Effect(func() {
		next := sig.Get()
		if next == last {
			return
		}
		last = next
		if ctx.Host != nil && !ctx.ReadOnly {
			ctx.Host.SetState(stateID, next)
		}
	})

	// <= 4 options upgrade to SegmentIconBar capsule; > 4 use quiet borderless SelectQuiet.
	if len(options) > 0 && len(options) <= MaxTabs {
		segOpts := make([]geo.SegmentIconOption[string], 0, len(options))
		for _, opt := range options {
			segOpts = append(segOpts, geo.SegmentIconOption[string]{
				Value:    opt,
				Label:    opt,
				Short:    opt,
				Disabled: ctx.ReadOnly,
			})
		}
		mode := geo.ModeAlwaysLabel
		if ctx.Density == DensityCompact {
			mode = geo.ModeActiveExpanded
		}
		return ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(float32(tok.Spacing8))).Children(func() {
			if label != "" {
				ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			}
			geo.SegmentIconBar(tok, sig, segOpts,
				geo.WithSegmentMode(mode),
				geo.WithSegmentLabel(firstNonEmpty(label, node.ID)),
			)
		})
	}

	selOpts := make([]components.SelectOption[string], 0, len(options))
	for _, opt := range options {
		selOpts = append(selOpts, components.SelectOption[string]{Value: opt, Label: opt})
	}
	return ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(float32(tok.Spacing8))).Children(func() {
		if label != "" {
			ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
		}
		components.SelectQuiet(sig, selOpts, firstNonEmpty(label, node.ID)).Disabled(ctx.ReadOnly)
	})
}

func renderButton(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	label := firstNonEmpty(propString(node, "label", ctx, ""), node.Title, "Action")
	actionID := propString(node, "action", ctx, "")
	if actionID == "" {
		actionID = node.ID
	}
	variantStr := strings.ToLower(strings.TrimSpace(propString(node, "variant", ctx, "secondary")))
	variant := components.ButtonSecondary
	switch variantStr {
	case "primary":
		variant = components.ButtonPrimary
	case "ghost":
		variant = components.ButtonGhost
	case "outline":
		variant = components.ButtonOutline
	case "danger":
		variant = components.ButtonDanger
	}
	if ctx.Density == DensityChip && variant == components.ButtonSecondary {
		variant = components.ButtonGhost
	}

	payload := map[string]any{}
	if p, ok := node.Props["payload"].(map[string]any); ok {
		for k, v := range p {
			payload[k] = v
		}
	}

	btn := components.ButtonWith(label, components.ButtonOptions{Variant: variant})
	btn.Label(label).Disabled(ctx.ReadOnly)
	btn.OnClick(func() {
		if ctx.Host != nil && !ctx.ReadOnly {
			ctx.Host.DispatchAction(actionID, payload)
		}
	})
	return btn
}

func renderToggle(node *ir.ComponentInstance, ctx RenderCtx) ui.Element {
	label := firstNonEmpty(propString(node, "label", ctx, ""), node.Title)
	val := propBool(node, "value", ctx, false)
	stateID := bindingStateID(node, "value")
	sig := ui.NewSignal(val)
	last := val
	ui.Effect(func() {
		next := sig.Get()
		if next == last {
			return
		}
		last = next
		if ctx.Host != nil && !ctx.ReadOnly {
			ctx.Host.SetState(stateID, next)
		}
	})
	return components.Switch(sig, label).Disabled(ctx.ReadOnly)
}

func mergeFloatHooks(ctx RenderCtx, bindingRef, stateID string) interact.DragHooks[float64] {
	var hostHooks interact.DragHooks[float64]
	if ctx.Host != nil {
		hostHooks = ctx.Host.DragHooks(bindingRef)
	}
	return interact.DragHooks[float64]{
		OnBegin: func(start float64) {
			if hostHooks.OnBegin != nil {
				hostHooks.OnBegin(start)
			}
		},
		OnPreview: func(cur float64) {
			if hostHooks.OnPreview != nil {
				hostHooks.OnPreview(cur)
			}
		},
		OnCommit: func(start, final float64) {
			if hostHooks.OnCommit != nil {
				hostHooks.OnCommit(start, final)
			}
			if ctx.Host != nil && !ctx.ReadOnly {
				ctx.Host.SetState(stateID, final)
			}
		},
		OnCancel: func(start float64) {
			if hostHooks.OnCancel != nil {
				hostHooks.OnCancel(start)
			}
		},
	}
}

func extractTableRows(node *ir.ComponentInstance, ctx RenderCtx, cols []string) [][]string {
	raw, ok := resolveProp(node, "rows", ctx)
	if !ok || raw == nil {
		return nil
	}
	var out [][]string
	switch list := raw.(type) {
	case [][]string:
		return list
	case []any:
		for _, item := range list {
			switch row := item.(type) {
			case []any:
				cells := make([]string, len(row))
				for i, c := range row {
					cells[i] = formatAny(c)
				}
				out = append(out, cells)
			case []string:
				out = append(out, append([]string(nil), row...))
			case map[string]any:
				cells := make([]string, len(cols))
				for i, col := range cols {
					cells[i] = formatAny(row[col])
				}
				out = append(out, cells)
			}
		}
	}
	return out
}

func isNumericColumn(rows [][]string, col int) bool {
	if len(rows) == 0 {
		return false
	}
	found := false
	for _, r := range rows {
		if col >= len(r) || strings.TrimSpace(r[col]) == "" {
			continue
		}
		if !looksNumeric(r[col]) {
			return false
		}
		found = true
	}
	return found
}

func looksNumeric(raw string) bool {
	t := strings.TrimSpace(raw)
	if t == "" || t == "—" {
		return false
	}
	fields := strings.Fields(t)
	if len(fields) == 0 {
		return false
	}
	token := strings.TrimRight(fields[0], "%")
	token = strings.ReplaceAll(token, ",", "")
	_, err := strconv.ParseFloat(token, 64)
	return err == nil
}

type xyPoint struct {
	x, y     float64
	excluded bool
	label    string
}

func extractXYPoints(node *ir.ComponentInstance, ctx RenderCtx, key string) []xyPoint {
	raw, ok := resolveProp(node, key, ctx)
	if !ok || raw == nil {
		return nil
	}
	var pts []xyPoint
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	for i, item := range list {
		switch p := item.(type) {
		case map[string]any:
			x, okX := toFloat64(p["x"])
			y, okY := toFloat64(p["y"])
			if !okX {
				x = float64(i)
			}
			if okY {
				ex, _ := p["excluded"].(bool)
				pts = append(pts, xyPoint{x: x, y: y, excluded: ex, label: formatAny(p["label"])})
			}
		case []any:
			if len(p) >= 2 {
				x, okX := toFloat64(p[0])
				y, okY := toFloat64(p[1])
				if okX && okY {
					pts = append(pts, xyPoint{x: x, y: y})
				}
			}
		case float64:
			pts = append(pts, xyPoint{x: float64(i), y: p})
		case int:
			pts = append(pts, xyPoint{x: float64(i), y: float64(p)})
		}
	}
	return pts
}

func drawMinimalCurve(p *ui.Painter, r ui.Rect, tok tokens.Tokens, pts []xyPoint, lloq, uloq float64, showBand bool, spark bool) {
	if r.W <= 8 || r.H <= 8 {
		return
	}
	padX := float32(12)
	padY := float32(10)
	if spark {
		padX, padY = 4, 4
	}
	x0, y0 := r.X+padX, r.Y+padY
	pw, ph := r.W-padX*2, r.H-padY*2
	if pw <= 4 || ph <= 4 {
		return
	}

	// Whisper horizontal gridlines (zero heavy axis box).
	if !spark {
		for i := 0; i <= 2; i++ {
			gy := y0 + ph*float32(i)/2
			p.Line(x0, gy, x0+pw, gy, 1, tok.HairlineDivider)
		}
	}

	if len(pts) == 0 {
		// Minimal idle baseline.
		p.Line(x0, y0+ph*0.5, x0+pw, y0+ph*0.5, 1, tok.Line2)
		return
	}

	minX, maxX := pts[0].x, pts[0].x
	minY, maxY := pts[0].y, pts[0].y
	for _, pt := range pts[1:] {
		if pt.x < minX {
			minX = pt.x
		}
		if pt.x > maxX {
			maxX = pt.x
		}
		if pt.y < minY {
			minY = pt.y
		}
		if pt.y > maxY {
			maxY = pt.y
		}
	}
	if maxX <= minX {
		maxX = minX + 1
	}
	if maxY <= minY {
		maxY = minY + 1
	}
	marginY := (maxY - minY) * 0.12
	minY -= marginY
	maxY += marginY

	mapX := func(x float64) float32 { return x0 + float32((x-minX)/(maxX-minX))*pw }
	mapY := func(y float64) float32 { return y0 + ph - float32((y-minY)/(maxY-minY))*ph }

	// Optional LLOQ-ULOQ quantitative band.
	if showBand && uloq > lloq && !spark {
		lx := clampF32(mapX(lloq), x0, x0+pw)
		ux := clampF32(mapX(uloq), x0, x0+pw)
		if ux > lx {
			band := ui.Rect{X: lx, Y: y0, W: ux - lx, H: ph}
			p.Fill(band, tok.Fill2, 0)
			p.Line(lx, y0, lx, y0+ph, 1, tok.Line3)
			p.Line(ux, y0, ux, y0+ph, 1, tok.Line3)
		}
	}

	// Smooth polyline curve in tok.Accent.
	path := &ui.Path{}
	started := false
	for _, pt := range pts {
		if pt.excluded {
			continue
		}
		sx, sy := mapX(pt.x), mapY(pt.y)
		if !started {
			path.MoveTo(sx, sy)
			started = true
		} else {
			path.LineTo(sx, sy)
		}
	}
	if started {
		strokeW := float32(1.8)
		if spark {
			strokeW = 1.4
		}
		p.StrokePath(path, strokeW, tok.Accent)
	}

	// Standard hollow nodes (omitted in sparkline chip).
	if !spark {
		for _, pt := range pts {
			sx, sy := mapX(pt.x), mapY(pt.y)
			if pt.excluded {
				p.StrokeDashed(ui.Rect{X: sx - 3.5, Y: sy - 3.5, W: 7, H: 7}, tok.Danger, float32(tok.PillRadius), 1)
				continue
			}
			node := &ui.Path{}
			node.Circle(sx, sy, 3.0)
			p.FillPath(node, tok.Surface)
			p.StrokePath(node, 1.4, tok.Accent)
		}
	}
}

func mathMin(a, b float64) float64 {
	return math.Min(a, b)
}
