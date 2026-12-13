package vizui

import (
	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RatioSegmentTone selects a semantic editorial swatch when Fill is not explicitly set.
type RatioSegmentTone string

const (
	RatioToneDefault RatioSegmentTone = ""
	RatioTonePrimary RatioSegmentTone = "primary"
	RatioToneAccent  RatioSegmentTone = "accent"
	RatioToneNeutral RatioSegmentTone = "neutral"
	RatioToneMuted   RatioSegmentTone = "muted"
)

// RatioSegmentSpec describes one domain-agnostic proportional segment for RenderStackedRatioBar.
// Usable by calculator mixes, material fractions, sample prep, reagent budgets,
// cell composition, or QC proportions.
type RatioSegmentSpec struct {
	ID             string
	Label          string
	ValueText      string
	PctText        string
	Fraction       float64 // Normalized proportion in [0, 1]
	Tone           RatioSegmentTone
	Fill           *asterviz.Color // Optional explicit framework-independent color override
	IsMicroZoom    bool            // True when trace component below the micro threshold
	ZoomDetailText string          // Pre-computed callout detail (e.g. "65 uL / 15 mL = 0.43%")
}

// RatioBarSpec configures RenderStackedRatioBar.
type RatioBarSpec struct {
	Segments       []RatioSegmentSpec
	BarHeight      float32 // Defaults to tok.Spacing24 when not positive
	ShowLegend     bool
	ShowMicroZoom  bool
	MicroZoomTitle string  // Defaults to the micro-zoom title when empty
	MicroThreshold float64 // Fraction below which segment draws a 2px hairline (defaults to 0.015)
}

// MicroZoomItem describes a hairline zoomed callout row for trace components.
type MicroZoomItem struct {
	Title      string // Defaults to the micro-zoom title when empty
	Label      string
	DetailText string
	Accent     *asterviz.Color
}

// LadderNodeSpec describes one node in a tonal progression ladder, reusable for
// serial dilutions, temperature/concentration gradients, or sequential step series.
type LadderNodeSpec struct {
	StepIndex      int
	Label          string
	PrimaryText    string
	SecondaryText  string
	TransitionText string
	IntensityNorm  float64 // Pre-computed normalized intensity in [0, 1]
}

// LadderSpec configures optional density, wrapping, and color ramp overrides for RenderConcentrationLadder.
type LadderSpec struct {
	Density   asterviz.DensityLevel
	Wrap      bool
	LowColor  *asterviz.Color
	HighColor *asterviz.Color
}

const microZoomDefaultTitle = "微量放大镜"

func toStyleColor(c asterviz.Color) s.Color {
	col := s.RGB(c.R, c.G, c.B)
	if 255 > c.A {
		return col.Alpha(float32(c.A) / 255.0)
	}
	return col
}

func ratioSegmentColor(tok tokens.Tokens, seg RatioSegmentSpec, idx int) s.Color {
	if seg.Fill != nil {
		return toStyleColor(*seg.Fill)
	}
	switch seg.Tone {
	case RatioTonePrimary:
		if tok.Dark {
			return s.RGB(0x47, 0x7e, 0xa8)
		}
		return s.RGB(0x2f, 0x5b, 0x7e)
	case RatioToneAccent:
		return s.RGB(0xb4, 0x8a, 0x5a)
	case RatioToneNeutral:
		if tok.Dark {
			return tokens.MixColor(tok.Elevated, s.RGB(0x8f, 0xb8, 0xd6), 0.28)
		}
		return s.RGB(0xd4, 0xe4, 0xf0)
	case RatioToneMuted:
		return tok.Elevated
	default:
		palette := tokens.CategoricalPalette(tok.Dark)
		return palette[idx%len(palette)]
	}
}

// RenderStackedRatioBar renders a domain-agnostic proportional stacked bar with optional
// tabular-numeric legend and hairline micro-zoom callout rows.
func RenderStackedRatioBar(tok tokens.Tokens, spec RatioBarSpec) {
	if len(spec.Segments) == 0 {
		return
	}
	barH := spec.BarHeight
	if !(barH > 0) {
		barH = float32(tok.Spacing24)
	}
	microThresh := spec.MicroThreshold
	if !(microThresh > 0) {
		microThresh = 0.015
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(barH),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Background(tok.Elevated),
	).Children(func() {
		for i, seg := range spec.Segments {
			fill := ratioSegmentColor(tok, seg, i)
			frac := seg.Fraction
			if 0 > frac {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			// Keep trace items visible as a crisp 2px hairline without distorting the main bar.
			if frac > 0 && microThresh > frac {
				ui.Box().Style(s.Width(2), s.Height(s.Fill), s.Background(fill))
				continue
			}
			weight := float32(frac * 100.0)
			if !(weight > 0) {
				continue
			}
			ui.Box().Style(s.Grow(weight), s.Height(s.Fill), s.Background(fill))
		}
	})
	if spec.ShowLegend {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Gap(float32(tok.Spacing16)),
		).Children(func() {
			for i, seg := range spec.Segments {
				swatch := ratioSegmentColor(tok, seg, i)
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Box().Style(
						s.Width(float32(tok.Spacing8)),
						s.Height(float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(swatch),
					)
					ui.Text(seg.Label).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
					)
					if seg.ValueText != "" {
						ui.Text(seg.ValueText).Style(
							s.FontSize(float32(tok.TextData)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
					}
					if seg.PctText != "" {
						ui.Text(seg.PctText).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
						)
					}
				})
			}
		})
	}
	if spec.ShowMicroZoom {
		for _, seg := range spec.Segments {
			if seg.IsMicroZoom && seg.ZoomDetailText != "" {
				RenderMicroZoomInset(tok, MicroZoomItem{
					Title:      spec.MicroZoomTitle,
					Label:      seg.Label,
					DetailText: seg.ZoomDetailText,
				})
			}
		}
	}
}

// RenderMicroZoomInset renders a hairline callout strip for trace components.
func RenderMicroZoomInset(tok tokens.Tokens, item MicroZoomItem) {
	if item.Label == "" && item.DetailText == "" {
		return
	}
	steelMid := s.RGB(0x47, 0x7e, 0xa8)
	if item.Accent != nil {
		steelMid = toStyleColor(*item.Accent)
	}
	steelDeep := s.RGB(0x2f, 0x5b, 0x7e)
	if tok.Dark {
		steelDeep = s.RGB(0x8f, 0xb8, 0xd6)
	}
	if item.Accent != nil && !tok.Dark {
		steelDeep = toStyleColor(*item.Accent)
	}
	title := item.Title
	if title == "" {
		title = microZoomDefaultTitle
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Background(tok.Elevated),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(steelMid.Alpha(0.45)),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		ui.Box().Style(s.Width(2), s.Height(float32(tok.Spacing16)), s.Background(steelMid))
		ui.Text(title).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(steelDeep),
		)
		if item.Label != "" {
			ui.Text(item.Label).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.Text),
			)
		}
		ui.Spacer()
		if item.DetailText != "" {
			ui.Text(item.DetailText).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
		}
	})
}

// RenderConcentrationLadder renders a sequential tonal-shaded step ladder usable for
// serial dilutions, temperature/concentration gradients, or discrete step series.
func RenderConcentrationLadder(tok tokens.Tokens, nodes []LadderNodeSpec, opts ...LadderSpec) {
	if len(nodes) == 0 {
		return
	}
	var cfg LadderSpec
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if !asterviz.IsValidDensity(cfg.Density) {
		cfg.Density = asterviz.DensityBody
	}
	lowCol := s.RGB(0xd4, 0xe4, 0xf0)
	highCol := s.RGB(0x2f, 0x5b, 0x7e)
	if tok.Dark {
		lowCol = tok.Elevated
		highCol = s.RGB(0x47, 0x7e, 0xa8)
	}
	if cfg.LowColor != nil {
		lowCol = toStyleColor(*cfg.LowColor)
	}
	if cfg.HighColor != nil {
		highCol = toStyleColor(*cfg.HighColor)
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(cfg.Wrap),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for i, node := range nodes {
			shade := node.IntensityNorm
			if 0 > shade {
				shade = 0
			}
			if shade > 1 {
				shade = 1
			}
			bg := tokens.MixColor(lowCol, highCol, float32(shade))
			fg := tok.Text
			if !tok.Dark && shade > 0.55 {
				fg = tok.AccentText
			}
			ui.Column().Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Padding(float32(tok.Spacing8)),
				s.Background(bg),
				s.Radius(float32(tok.ControlRadius)),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Gap(float32(tok.Spacing4)),
			).Children(func() {
				if node.Label != "" {
					ui.Text(node.Label).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(fg),
					)
				}
				if node.PrimaryText != "" {
					ui.Text(node.PrimaryText).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontFeatures("tnum"),
						s.FontWeight(s.Bold),
						s.TextColor(fg),
					)
				}
				if node.SecondaryText != "" && cfg.Density != asterviz.DensityCompact {
					ui.Text(node.SecondaryText).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(fg),
					)
				}
			})
			if len(nodes)-1 > i && node.TransitionText != "" {
				ui.Text(node.TransitionText).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.TextMuted),
				)
			}
		}
	})
}
