package vizui

import (
	"regexp"
	"strings"

	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	reDebugTagSC  = regexp.MustCompile(`(?i)\s*[\(\[]?\bSC-\d+[a-z]*\b[\)\]]?\s*`)
	reDebugTagBlk = regexp.MustCompile(`(?i)\s*[\(\[]?\bblk-[a-z0-9_-]+\b[\)\]]?\s*`)
)

// stripDebugTags removes raw SC-* / blk-* internal tags from user-facing strings
// unless debugMode is true.
func stripDebugTags(raw string, debugMode bool) string {
	if debugMode || raw == "" {
		return raw
	}
	cleaned := reDebugTagSC.ReplaceAllString(raw, " ")
	cleaned = reDebugTagBlk.ReplaceAllString(cleaned, " ")
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	return strings.TrimSpace(cleaned)
}

type compactBarSegment struct {
	Frac  float64
	Color s.Color
}

// renderCompactProportionalBar draws a crisp Leica Monochrome proportional bar.
func renderCompactProportionalBar(tok tokens.Tokens, height float32, segs ...compactBarSegment) {
	if height <= 0 {
		height = float32(tok.Spacing8) + 2
	}
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(height),
		s.Radius(float32(tok.PillRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 2 || r.H <= 2 {
			return
		}
		rad := r.H * 0.5
		x := r.X
		remain := r.W
		for _, seg := range segs {
			if seg.Frac <= 0 || remain <= 0 {
				continue
			}
			f := seg.Frac
			if f > 1 {
				f = 1
			}
			w := float32(f) * r.W
			if w < 4 {
				w = 4
			}
			if w > remain {
				w = remain
			}
			col := seg.Color
			if !col.IsSet() {
				col = tok.Accent
			}
			p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, col, rad)
			x += w
			remain -= w
		}
	})
}

type compactZoomHeader struct {
	Title            string
	Subtitle         string
	BadgeLabel       string
	BadgeTone        string
	IDTag            string
	HideHeaderToggle bool
}

func renderCompactZoomBody(
	tok tokens.Tokens,
	rootKey string,
	rev *ui.Signal[uint64],
	headerFn func() compactZoomHeader,
	expanded *ui.Signal[bool],
	readOnly bool,
	debugModeFn func() bool,
	summaryBody func(),
	paramBody func(),
	footer func(),
) {
	wave1Show(rev, func() {
		hdr := headerFn()
		dbg := debugModeFn != nil && debugModeFn()
		dispTitle := stripDebugTags(hdr.Title, dbg)
		dispSub := stripDebugTags(hdr.Subtitle, dbg)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text(dispTitle).Style(
						s.FontSize(float32(tok.TextSection)),
						s.FontWeight(s.Bold),
						s.TextColor(tok.Text),
					)
					if dbg && strings.TrimSpace(hdr.IDTag) != "" {
						wave1StatusBadge(tok, hdr.IDTag, "neutral")
					}
				})
				if dispSub != "" {
					ui.Text(dispSub).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.NoShrink(true)).Children(func() {
				if hdr.BadgeLabel != "" {
					wave1StatusBadge(tok, hdr.BadgeLabel, hdr.BadgeTone)
				}
				if !readOnly && !hdr.HideHeaderToggle && paramBody != nil && expanded != nil {
					wave1PillKey(tok, rootKey+":toggle-params", "调整参数", expanded.Get(), func() {
						expanded.Set(!expanded.Peek())
					})
				}
			})
		})
	})

	if summaryBody != nil {
		summaryBody()
	}

	if !readOnly && paramBody != nil && expanded != nil {
		ui.Show(func() bool { return expanded.Get() }, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing12)),
				s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
				s.Background(tok.Canvas),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Gap(float32(tok.Spacing8)),
				motion.AccordionTransition(),
			).Children(paramBody)
		})
	}

	if footer != nil {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(footer)
	}
}

func renderCompactZoomCard(
	tok tokens.Tokens,
	rootKey string,
	rev *ui.Signal[uint64],
	headerFn func() compactZoomHeader,
	expanded *ui.Signal[bool],
	readOnly bool,
	debugModeFn func() bool,
	summaryBody func(),
	paramBody func(),
	footer func(),
) ui.Element {
	return ui.Column().Key(rootKey).Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		renderCompactZoomBody(tok, rootKey, rev, headerFn, expanded, readOnly, debugModeFn, summaryBody, paramBody, footer)
	})
}

func compactMetricPair(tok tokens.Tokens, label, value string, emphasize bool) {
	valColor := tok.Text
	if emphasize {
		valColor = tok.Accent
	}
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Text(value).Style(
			s.FontSize(float32(tok.TextSection)),
			s.FontWeight(s.Bold),
			s.FontFeatures("tnum"),
			s.TextColor(valColor),
			s.SingleLine(true),
		)
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
			s.SingleLine(true),
		)
	})
}
