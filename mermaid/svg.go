package mermaid

import (
	"math"
	"strconv"
	"strings"
)

// SVGOptions customizes pure Go SVG export.
type SVGOptions struct {
	IncludeBackground bool // Paint canvas background rect (default true)
	ShowDotGrid       bool // Paint subtle 16px porcelain dot-grid pattern
	FontFamily        string
	MaxOutputLen      int // Optional output byte limit (default 4000000).
}

// DefaultSVGOptions returns publication-grade SVG export defaults.
func DefaultSVGOptions() SVGOptions {
	return SVGOptions{
		IncludeBackground: true,
		ShowDotGrid:       false,
		FontFamily:        `-apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif`,
		MaxOutputLen:      4000000,
	}
}

// ToSVG serializes the SceneGraph into a crisp, standalone, XSS-safe SVG string
// using the given Palette (0ms theme switching without re-running layout).
func (sg *SceneGraph) ToSVG(pal Palette) string {
	return sg.ToSVGWithOptions(pal, DefaultSVGOptions())
}

// ToSVGWithOptions serializes the SceneGraph to SVG with customizable canvas options.
func (sg *SceneGraph) ToSVGWithOptions(pal Palette, opt SVGOptions) string {
	if sg == nil {
		return `<svg xmlns="http://www.w3.org/2000/svg" width="0" height="0"></svg>`
	}
	if opt.FontFamily == "" {
		opt.FontFamily = DefaultSVGOptions().FontFamily
	}
	maxOut := opt.MaxOutputLen
	if maxOut <= 0 {
		maxOut = 4000000
	}

	var b strings.Builder
	grow := len(sg.Primitives)*160 + 512
	if grow > maxOut {
		grow = maxOut
	}
	b.Grow(grow)

	w := sg.Width
	h := sg.Height
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}

	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="`)
	writeFloat(&b, w)
	b.WriteString(`" height="`)
	writeFloat(&b, h)
	b.WriteString(`" viewBox="0 0 `)
	writeFloat(&b, w)
	b.WriteByte(' ')
	writeFloat(&b, h)
	b.WriteString(`" role="img">`)

	if opt.ShowDotGrid {
		b.WriteString(`<defs><pattern id="aster-dotgrid" width="16" height="16" patternUnits="userSpaceOnUse"><circle cx="1.5" cy="1.5" r="0.9" fill="`)
		writeXMLEscaped(&b, safeSVGColor(pal.Color(RoleGridLine)))
		b.WriteString(`" opacity="0.65"/></pattern></defs>`)
	}

	if opt.IncludeBackground {
		b.WriteString(`<rect x="0" y="0" width="`)
		writeFloat(&b, w)
		b.WriteString(`" height="`)
		writeFloat(&b, h)
		b.WriteString(`" rx="10" fill="`)
		writeXMLEscaped(&b, safeSVGColor(pal.Color(RoleCanvas)))
		b.WriteString(`"/>`)
		if opt.ShowDotGrid {
			b.WriteString(`<rect x="0" y="0" width="`)
			writeFloat(&b, w)
			b.WriteString(`" height="`)
			writeFloat(&b, h)
			b.WriteString(`" rx="10" fill="url(#aster-dotgrid)"/>`)
		}
	}

	for _, p := range sg.Primitives {
		if b.Len() >= maxOut-64 {
			break
		}
		writeSVGPrimitive(&b, p, pal, opt.FontFamily)
	}

	b.WriteString(`</svg>`)
	return b.String()
}

func writeSVGPrimitive(b *strings.Builder, p Primitive, pal Palette, fontFamily string) {
	fill := pal.ResolveFill(p.Fill, p.CustomFill)
	stroke := pal.ResolveStroke(p.Stroke, p.CustomStroke)
	op := p.EffectiveOpacity()

	switch p.Kind {
	case PrimRect, PrimStadium:
		b.WriteString(`<rect x="`)
		writeFloat(b, p.X)
		b.WriteString(`" y="`)
		writeFloat(b, p.Y)
		b.WriteString(`" width="`)
		writeFloat(b, p.W)
		b.WriteString(`" height="`)
		writeFloat(b, p.H)
		b.WriteByte('"')
		if p.Rx > 0 {
			b.WriteString(` rx="`)
			writeFloat(b, p.Rx)
			b.WriteByte('"')
		}
		if p.Ry > 0 {
			b.WriteString(` ry="`)
			writeFloat(b, p.Ry)
			b.WriteByte('"')
		}
		writeSVGPaintAttrs(b, fill, stroke, p.StrokeWidth, p.LineStyle, op)
		b.WriteString(`/>`)

	case PrimCylinder:
		// Database cylinder: bottom ellipse + body + top ellipse
		rx := p.W * 0.5
		ry := p.Ry
		if ry <= 0 {
			ry = min32(9, p.H*0.18)
		}
		topY := p.Y + ry
		botY := p.Y + p.H - ry
		b.WriteString(`<path d="M `)
		writeFloat(b, p.X)
		b.WriteByte(' ')
		writeFloat(b, topY)
		b.WriteString(` L `)
		writeFloat(b, p.X)
		b.WriteByte(' ')
		writeFloat(b, botY)
		b.WriteString(` A `)
		writeFloat(b, rx)
		b.WriteByte(' ')
		writeFloat(b, ry)
		b.WriteString(` 0 0 0 `)
		writeFloat(b, p.X+p.W)
		b.WriteByte(' ')
		writeFloat(b, botY)
		b.WriteString(` L `)
		writeFloat(b, p.X+p.W)
		b.WriteByte(' ')
		writeFloat(b, topY)
		b.WriteString(` A `)
		writeFloat(b, rx)
		b.WriteByte(' ')
		writeFloat(b, ry)
		b.WriteString(` 0 0 0 `)
		writeFloat(b, p.X)
		b.WriteByte(' ')
		writeFloat(b, topY)
		b.WriteString(` Z"`)
		writeSVGPaintAttrs(b, fill, stroke, p.StrokeWidth, p.LineStyle, op)
		b.WriteString(`/>`)
		// Top rim ellipse
		b.WriteString(`<ellipse cx="`)
		writeFloat(b, p.X+rx)
		b.WriteString(`" cy="`)
		writeFloat(b, topY)
		b.WriteString(`" rx="`)
		writeFloat(b, rx)
		b.WriteString(`" ry="`)
		writeFloat(b, ry)
		b.WriteByte('"')
		writeSVGPaintAttrs(b, fill, stroke, p.StrokeWidth, p.LineStyle, op)
		b.WriteString(`/>`)

	case PrimCircle:
		b.WriteString(`<ellipse cx="`)
		writeFloat(b, p.X)
		b.WriteString(`" cy="`)
		writeFloat(b, p.Y)
		b.WriteString(`" rx="`)
		writeFloat(b, p.Rx)
		b.WriteString(`" ry="`)
		writeFloat(b, p.Ry)
		b.WriteByte('"')
		writeSVGPaintAttrs(b, fill, stroke, p.StrokeWidth, p.LineStyle, op)
		b.WriteString(`/>`)
		if p.DoubleRing && p.Rx > 4 && p.Ry > 4 {
			b.WriteString(`<ellipse cx="`)
			writeFloat(b, p.X)
			b.WriteString(`" cy="`)
			writeFloat(b, p.Y)
			b.WriteString(`" rx="`)
			writeFloat(b, p.Rx-3.5)
			b.WriteString(`" ry="`)
			writeFloat(b, p.Ry-3.5)
			b.WriteByte('"')
			writeSVGPaintAttrs(b, "none", stroke, max32(1.0, p.StrokeWidth-0.2), p.LineStyle, op)
			b.WriteString(`/>`)
		}

	case PrimArc:
		// Pie wedge sector from StartAngle to EndAngle
		r := p.Rx
		x1 := p.X + r*float32(math.Cos(float64(p.StartAngle)))
		y1 := p.Y + r*float32(math.Sin(float64(p.StartAngle)))
		x2 := p.X + r*float32(math.Cos(float64(p.EndAngle)))
		y2 := p.Y + r*float32(math.Sin(float64(p.EndAngle)))
		largeArc := byte('0')
		if p.EndAngle-p.StartAngle > math.Pi {
			largeArc = '1'
		}
		b.WriteString(`<path d="M `)
		writeFloat(b, p.X)
		b.WriteByte(' ')
		writeFloat(b, p.Y)
		b.WriteString(` L `)
		writeFloat(b, x1)
		b.WriteByte(' ')
		writeFloat(b, y1)
		b.WriteString(` A `)
		writeFloat(b, r)
		b.WriteByte(' ')
		writeFloat(b, r)
		b.WriteString(` 0 `)
		b.WriteByte(largeArc)
		b.WriteString(` 1 `)
		writeFloat(b, x2)
		b.WriteByte(' ')
		writeFloat(b, y2)
		b.WriteString(` Z"`)
		writeSVGPaintAttrs(b, fill, stroke, p.StrokeWidth, p.LineStyle, op)
		b.WriteString(`/>`)

	case PrimPolygon:
		if len(p.Points) < 2 {
			return
		}
		b.WriteString(`<polygon points="`)
		for i, pt := range p.Points {
			if i > 0 {
				b.WriteByte(' ')
			}
			writeFloat(b, pt.X)
			b.WriteByte(',')
			writeFloat(b, pt.Y)
		}
		b.WriteByte('"')
		writeSVGPaintAttrs(b, fill, stroke, p.StrokeWidth, p.LineStyle, op)
		b.WriteString(`/>`)

	case PrimLine:
		b.WriteString(`<line x1="`)
		writeFloat(b, p.X)
		b.WriteString(`" y1="`)
		writeFloat(b, p.Y)
		b.WriteString(`" x2="`)
		writeFloat(b, p.X2)
		b.WriteString(`" y2="`)
		writeFloat(b, p.Y2)
		b.WriteByte('"')
		writeSVGPaintAttrs(b, "none", stroke, p.StrokeWidth, p.LineStyle, op)
		b.WriteString(`/>`)

	case PrimPolyline:
		if len(p.Points) < 2 {
			return
		}
		b.WriteString(`<path d="M `)
		writeFloat(b, p.Points[0].X)
		b.WriteByte(' ')
		writeFloat(b, p.Points[0].Y)
		for i := 1; i < len(p.Points); i++ {
			b.WriteString(` L `)
			writeFloat(b, p.Points[i].X)
			b.WriteByte(' ')
			writeFloat(b, p.Points[i].Y)
		}
		b.WriteByte('"')
		writeSVGPaintAttrs(b, "none", stroke, p.StrokeWidth, p.LineStyle, op)
		b.WriteString(`/>`)

	case PrimCubicBezier:
		if len(p.Points) < 4 {
			return
		}
		b.WriteString(`<path d="M `)
		writeFloat(b, p.Points[0].X)
		b.WriteByte(' ')
		writeFloat(b, p.Points[0].Y)
		for i := 1; i+2 < len(p.Points); i += 3 {
			b.WriteString(` C `)
			writeFloat(b, p.Points[i].X)
			b.WriteByte(' ')
			writeFloat(b, p.Points[i].Y)
			b.WriteString(`, `)
			writeFloat(b, p.Points[i+1].X)
			b.WriteByte(' ')
			writeFloat(b, p.Points[i+1].Y)
			b.WriteString(`, `)
			writeFloat(b, p.Points[i+2].X)
			b.WriteByte(' ')
			writeFloat(b, p.Points[i+2].Y)
		}
		b.WriteByte('"')
		writeSVGPaintAttrs(b, "none", stroke, p.StrokeWidth, p.LineStyle, op)
		b.WriteString(`/>`)

	case PrimText:
		lines := p.Lines
		if len(lines) == 0 {
			if p.Text == "" {
				return
			}
			lines = []string{p.Text}
		}
		textFill := pal.ResolveStroke(p.Fill, p.CustomText)
		if textFill == "" || textFill == "none" {
			textFill = pal.Color(RoleText)
		}
		fs := p.FontSize
		if fs <= 0 {
			fs = 13
		}
		lh := p.LineHeight
		if lh <= 0 {
			lh = fs * 1.38
		}
		anchor := "middle"
		switch p.Align {
		case AlignLeft:
			anchor = "start"
		case AlignRight:
			anchor = "end"
		}
		ff := fontFamily
		if p.Monospace {
			ff = `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace`
		}

		// Compute vertical start Y so multi-line blocks center cleanly at p.Y
		startY := p.Y
		if p.Baseline == BaselineMiddle {
			startY = p.Y - float32(len(lines)-1)*lh*0.5 + fs*0.35
		} else if p.Baseline == BaselineTop {
			startY = p.Y + fs*0.85
		}

		b.WriteString(`<text x="`)
		writeFloat(b, p.X)
		b.WriteString(`" y="`)
		writeFloat(b, startY)
		b.WriteString(`" fill="`)
		writeXMLEscaped(b, safeSVGColor(textFill))
		b.WriteString(`" font-family="`)
		writeXMLEscaped(b, ff)
		b.WriteString(`" font-size="`)
		writeFloat(b, fs)
		b.WriteString(`" text-anchor="`)
		b.WriteString(anchor)
		b.WriteByte('"')
		if p.Bold {
			b.WriteString(` font-weight="600"`)
		}
		if p.Italic {
			b.WriteString(` font-style="italic"`)
		}
		if op < 1 {
			b.WriteString(` opacity="`)
			writeFloat(b, op)
			b.WriteByte('"')
		}
		b.WriteByte('>')
		if len(lines) == 1 {
			writeXMLEscaped(b, lines[0])
		} else {
			for i, ln := range lines {
				b.WriteString(`<tspan x="`)
				writeFloat(b, p.X)
				if i > 0 {
					b.WriteString(`" dy="`)
					writeFloat(b, lh)
				}
				b.WriteString(`">`)
				writeXMLEscaped(b, ln)
				b.WriteString(`</tspan>`)
			}
		}
		b.WriteString(`</text>`)
	}
}

func safeSVGColor(c string) string {
	if c == "" || c == "none" || c == "transparent" {
		if c == "" {
			return "none"
		}
		return c
	}
	if isValidHexColor(c) {
		return c
	}
	return "none"
}

func writeSVGPaintAttrs(b *strings.Builder, fill, stroke string, sw float32, style LineStyle, op float32) {
	// safeSVGColor guarantees only #hex, "none", or "transparent" — zero XML special chars.
	b.WriteString(` fill="`)
	b.WriteString(safeSVGColor(fill))
	b.WriteByte('"')
	if stroke != "" && stroke != "none" && sw > 0 {
		stroke = safeSVGColor(stroke)
		if stroke != "none" {
			b.WriteString(` stroke="`)
			b.WriteString(stroke)
			b.WriteString(`" stroke-width="`)
			writeFloat(b, sw)
			b.WriteString(`" stroke-linecap="round" stroke-linejoin="round"`)
			switch style {
			case LineDashed:
				b.WriteString(` stroke-dasharray="5 4"`)
			case LineDotted:
				b.WriteString(` stroke-dasharray="2 3"`)
			}
		} else {
			b.WriteString(` stroke="none"`)
		}
	} else {
		b.WriteString(` stroke="none"`)
	}
	if op < 1 {
		b.WriteString(` opacity="`)
		writeFloat(b, op)
		b.WriteByte('"')
	}
}

func writeFloat(b *strings.Builder, v float32) {
	// Round to 2 decimal places for compact, clean SVG output
	r := math.Round(float64(v)*100) / 100
	if r == 0 {
		b.WriteByte('0')
		return
	}
	var buf [24]byte
	s := strconv.AppendFloat(buf[:0], r, 'f', -1, 64)
	b.Write(s)
}

func writeXMLEscaped(b *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		default:
			b.WriteByte(s[i])
		}
	}
}
