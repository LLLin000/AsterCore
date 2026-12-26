package chatfence

import (
	"math"
	"strings"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const (
	tableFadeScrimWidth float32 = 20
	tableMinColWidth    float32 = 64
	tableMaxColWidth    float32 = 220
	tableMinWrapCap     float32 = 136
)

// ApplyCalmTableMarkdownOpts configures calm, mobile-friendly table styling and
// bounded column wrapping on MyGo's markdown.Options so wide Markdown tables
// wrap cleanly and scroll horizontally on narrow viewports (e.g. 402px mobile)
// without silently clipping right-hand columns.
//
// Existing non-zero Theme fields provided by the caller are preserved.
func ApplyCalmTableMarkdownOpts(opts *markdown.Options, tok tokens.Tokens) *markdown.Options {
	if opts == nil {
		opts = &markdown.Options{}
	}
	if !tok.Text.IsSet() {
		tok = tokens.LightTokens()
	}
	th := opts.Theme
	if th == nil {
		th = &markdown.Theme{}
		opts.Theme = th
	}
	if !th.TableBorder.IsSet() {
		th.TableBorder = tok.Line1
	}
	if !th.TableHeader.IsSet() {
		th.TableHeader = tok.Fill1.Alpha(0.65)
	}
	if !th.TableStripe.IsSet() {
		th.TableStripe = tok.Fill1.Alpha(0.24)
	}
	if th.TableCellPadding[0] == 0 {
		th.TableCellPadding[0] = 0.65
	}
	if th.TableCellPadding[1] == 0 {
		th.TableCellPadding[1] = 0.45
	}
	if th.TableMaxColumn == 0 {
		// 16em (~224px at 14px body) keeps columns legible while ensuring
		// multi-column tables wrap before triggering horizontal scroll on 402px mobile.
		th.TableMaxColumn = 16
	}
	return opts
}

// tableColMetrics holds per-column natural and minimum widths for wrap-first,
// scroll-second table flex layout (matching Alma's MyGo table pattern).
type tableColMetrics struct {
	Widths   []float32
	Mins     []float32
	SumWidth float32
	SumMin   float32
}

func computeDelimitedColMetrics(tok tokens.Tokens, tbl ParsedTable) tableColMetrics {
	cols := len(tbl.Headers)
	if cols == 0 {
		return tableColMetrics{}
	}
	padX := float32(tok.Spacing12)
	headerAttr := s.Of(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold))
	cellAttr := s.Of(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"))

	widths := make([]float32, cols)
	mins := make([]float32, cols)

	measurePair := func(col int, text string, attr s.Attr) {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return
		}
		nat := measureTextWidth(trimmed, attr)
		if nat > tableMaxColWidth {
			nat = tableMaxColWidth
		}
		if w := nat + 2*padX + 2; w > widths[col] {
			widths[col] = w
		}
		minTok := measureMinTokenWidth(trimmed, attr)
		if minTok > tableMinWrapCap {
			minTok = tableMinWrapCap
		}
		if mw := minTok + 2*padX + 2; mw > mins[col] {
			mins[col] = mw
		}
	}

	for c, h := range tbl.Headers {
		widths[c] = tableMinColWidth + 2*padX
		mins[c] = tableMinColWidth + 2*padX
		measurePair(c, h, headerAttr)
	}
	for _, row := range tbl.Rows {
		for c := 0; c < cols && c < len(row); c++ {
			measurePair(c, row[c], cellAttr)
		}
	}

	var sumW, sumM float32
	for c := 0; c < cols; c++ {
		if mins[c] > widths[c] {
			mins[c] = widths[c]
		}
		sumW += widths[c]
		sumM += mins[c]
	}
	return tableColMetrics{
		Widths:   widths,
		Mins:     mins,
		SumWidth: sumW,
		SumMin:   sumM,
	}
}

func measureTextWidth(text string, attr s.Attr) float32 {
	if text == "" {
		return 0
	}
	l := ui.ShapeText(text, attr, 0)
	if l == nil || math.IsNaN(float64(l.Width)) || math.IsInf(float64(l.Width), 0) {
		return 0
	}
	return l.Width
}

func measureMinTokenWidth(text string, attr s.Attr) float32 {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return 0
	}
	var longest float32
	for _, f := range fields {
		w := measureTextWidth(f, attr)
		if w > longest {
			longest = w
		}
	}
	// If a CJK phrase has no spaces, keep a sensible wrap floor (~4-5 glyphs)
	// so it wraps instead of demanding a single-line width.
	if len(fields) == 1 && longest > tableMinWrapCap {
		return tableMinWrapCap
	}
	return longest
}

// shouldShowTableEdgeFades determines whether left/right horizontal scroll fade
// scrims should render. Left fade is strictly suppressed whenever the table does
// not overflow horizontally (maxX <= 1) or is not scrolled right (scrollX <= 1).
func shouldShowTableEdgeFades(scrollX, maxX float32) (showLeft, showRight bool) {
	if math.IsNaN(float64(scrollX)) || math.IsNaN(float64(maxX)) || maxX <= 1 {
		return false, false
	}
	return scrollX > 1, scrollX < maxX-1
}

// renderScrollableTableShell wraps a bordered table grid inside a horizontal
// scroll container with TrackScroll-driven left/right edge fade indicators.
// The child grid uses wrap-first, scroll-second flex sizing: columns shrink
// down to SumMin before horizontal scroll activates, ensuring right-hand columns
// are never silently clipped on narrow viewports (e.g. 402px mobile).
func renderScrollableTableShell(
	tok tokens.Tokens,
	scrollState *ui.ScrollState,
	sumWidth, sumMin float32,
	buildGrid func(),
) {
	if scrollState == nil {
		scrollState = ui.NewScrollState()
	}
	ui.Box().Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.Line1),
		s.Background(tok.Surface),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().
			TrackScroll(scrollState).
			Style(
				s.Width(s.Fill),
				s.AlignSelf(s.Stretch),
				s.Overflow(s.ScrollX),
			).
			Children(func() {
				ui.Column().
					Role(ui.RoleTable).
					Style(
						s.Grow(1),
						s.Basis(sumWidth),
						s.Shrink(1),
						s.MinWidth(sumMin),
					).
					Children(buildGrid)
			})

		// Subtle left-edge fade cue strictly when overflowing AND scrolled right (X > 1).
		ui.Show(func() bool {
			showLeft, _ := shouldShowTableEdgeFades(scrollState.X(), scrollState.MaxX())
			return showLeft
		}, func() {
			ui.Box().
				IgnoreInput(true).
				AccessHidden(true).
				Style(
					s.Position(s.Absolute),
					s.Top(0),
					s.Bottom(0),
					s.Left(0),
					s.Width(tableFadeScrimWidth),
				).
				Draw(func(p *ui.Painter, b ui.Rect) {
					showLeft, _ := shouldShowTableEdgeFades(scrollState.X(), scrollState.MaxX())
					if !showLeft {
						return
					}
					paintEdgeFadeScrim(p, b, tok.Surface, true)
				})
		})

		// Subtle right-edge fade cue whenever content overflows horizontally.
		ui.Show(func() bool {
			_, showRight := shouldShowTableEdgeFades(scrollState.X(), scrollState.MaxX())
			return showRight
		}, func() {
			ui.Box().
				IgnoreInput(true).
				AccessHidden(true).
				Style(
					s.Position(s.Absolute),
					s.Top(0),
					s.Bottom(0),
					s.Right(0),
					s.Width(tableFadeScrimWidth),
				).
				Draw(func(p *ui.Painter, b ui.Rect) {
					_, showRight := shouldShowTableEdgeFades(scrollState.X(), scrollState.MaxX())
					if !showRight {
						return
					}
					paintEdgeFadeScrim(p, b, tok.Surface, false)
				})
		})
	})
}

func paintEdgeFadeScrim(p *ui.Painter, b ui.Rect, base s.Color, fromLeft bool) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	const steps = 10
	stepW := b.W / float32(steps)
	for i := 0; i < steps; i++ {
		t := float32(i+1) / float32(steps)
		if fromLeft {
			t = float32(steps-i) / float32(steps)
		}
		alpha := t * t * 0.90
		x := b.X + float32(i)*stepW
		w := stepW + 0.5
		if i == steps-1 {
			w = b.X + b.W - x
		}
		p.Fill(ui.Rect{X: x, Y: b.Y, W: w, H: b.H}, base.Alpha(alpha), 0)
	}
}

// renderDelimitedTable renders a CSV/TSV ParsedTable using wrap-first,
// scroll-second aligned columns inside renderScrollableTableShell so wide
// scientific datasets stay fully legible and selectable on narrow mobile screens.
func renderDelimitedTable(tok tokens.Tokens, tbl ParsedTable, scrollState *ui.ScrollState) {
	if len(tbl.Headers) == 0 {
		return
	}
	metrics := computeDelimitedColMetrics(tok, tbl)
	padX := float32(tok.Spacing12)
	padY := float32(tok.Spacing8) * 0.75

	renderScrollableTableShell(tok, scrollState, metrics.SumWidth, metrics.SumMin, func() {
		// Header row.
		ui.Row().
			Role(ui.RoleRow).
			Style(
				s.Width(s.Fill),
				s.Align(s.Stretch),
				s.Background(tok.Fill1.Alpha(0.75)),
			).
			Children(func() {
				for cIdx, h := range tbl.Headers {
					ui.Box().
						Role(ui.RoleColumnHeader).
						Style(
							s.Grow(metrics.Widths[cIdx]),
							s.Basis(metrics.Widths[cIdx]),
							s.Shrink(metrics.Widths[cIdx]),
							s.MinWidth(metrics.Mins[cIdx]),
							s.Padding(padY, padX),
							s.Justify(s.Center),
						).
						Children(func() {
							ui.Text(h).Selectable().Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontWeight(s.Semibold),
								s.TextColor(tok.Text),
							)
						})
				}
			})

		// Body rows.
		for rIdx, row := range tbl.Rows {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
			rowBg := s.Transparent
			if rIdx%2 == 1 {
				rowBg = tok.Fill1.Alpha(0.28)
			}
			ui.Row().
				Role(ui.RoleRow).
				Style(
					s.Width(s.Fill),
					s.Align(s.Stretch),
					s.Background(rowBg),
				).
				Children(func() {
					for cIdx := range tbl.Headers {
						cell := ""
						if cIdx < len(row) {
							cell = row[cIdx]
						}
						clr := tok.TextMuted
						if cIdx == 0 {
							clr = tok.Text
						}
						ui.Box().
							Role(ui.RoleCell).
							Style(
								s.Grow(metrics.Widths[cIdx]),
								s.Basis(metrics.Widths[cIdx]),
								s.Shrink(metrics.Widths[cIdx]),
								s.MinWidth(metrics.Mins[cIdx]),
								s.Padding(padY, padX),
								s.Justify(s.Center),
							).
							Children(func() {
								ui.Text(cell).Selectable().Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontFeatures("tnum"),
									s.TextColor(clr),
								)
							})
					}
				})
		}
	})
}
