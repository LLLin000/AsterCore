// Package mermaidview provides a thin GPU vector renderer and interactive viewer
// over AsterCore/mermaid's zero-dependency immutable SceneGraph IR.
//
// It paints directly through MyGo ui.Painter/ui.Path with zero JS/DOM/SVG parsing,
// supports 0ms theme switching across AsterLab's 4 palettes (Light/Warm/Dark/OLED),
// Craft-grade hover path highlighting via SceneGraph.HitTestNode + EdgeLinks,
// and crisp @2x PNG clipboard/file export with honest platform fallback.
package mermaidview

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/LLLin000/AsterCore/mermaid"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	// kappa is the standard cubic Bezier constant for approximating a 90° circular arc.
	kappa = 0.5522847498307936

	defaultDimOpacity = float32(0.25)
	dotGridSpacing    = float32(16)
	dotGridRadius     = float32(0.9)
	minScaleFactor    = float32(0.05)
)

var (
	defaultEngineOnce sync.Once
	defaultEngineInst *mermaid.Engine
)

// DefaultEngine returns a concurrency-safe shared Engine configured with MyGo text shaping.
func DefaultEngine() *mermaid.Engine {
	defaultEngineOnce.Do(func() {
		defaultEngineInst = NewEngine()
	})
	return defaultEngineInst
}

// NewEngine creates a new mermaid.Engine backed by MeasureWithMyGo for exact font metrics.
func NewEngine() *mermaid.Engine {
	return mermaid.NewEngineWithMeasurer(MeasureWithMyGo)
}

// MeasureWithMyGo measures text using MyGo's real font shaping engine (ui.ShapeText),
// falling back gracefully to mermaid.CalibratedTextMeasure when shaping yields zero size.
func MeasureWithMyGo(text string, fontSize float32, bold bool) (w, h float32) {
	if text == "" {
		return 0, fontSize * 1.2
	}
	if fontSize <= 0 {
		fontSize = 13
	}
	weight := s.Regular
	if bold {
		weight = s.Semibold
	}
	// Avoid ui.ShapeText outside a live window if it panics in restricted environments.
	var layout *ui.TextLayout
	func() {
		defer func() {
			if recover() != nil {
				layout = nil
			}
		}()
		layout = ui.ShapeText(text, s.Of(s.FontSize(fontSize), s.FontWeight(weight)), 0)
	}()
	if layout != nil && layout.Width > 0 && layout.Height > 0 {
		return layout.Width, layout.Height
	}
	return mermaid.CalibratedTextMeasure(text, fontSize, bold)
}

// PaletteFromTokens maps AsterUI tokens into the matching AsterGraph Mermaid palette
// so theme switches happen in 0ms with zero layout recomputation.
func PaletteFromTokens(tok tokens.Tokens) mermaid.Palette {
	if tok.Dark {
		if tok.Canvas.R <= 4 && tok.Canvas.G <= 4 && tok.Canvas.B <= 4 {
			return mermaid.PaletteOLED()
		}
		return mermaid.PaletteDark()
	}
	switch tok.Preset {
	case tokens.PresetWarm, tokens.PresetAmber:
		return mermaid.PaletteWarm()
	default:
		return mermaid.PaletteLight()
	}
}

// DrawOptions configures how DrawScene renders a SceneGraph.
type DrawOptions struct {
	IncludeBackground bool    // Paint canvas background rect (default true in DefaultDrawOptions)
	ShowDotGrid       bool    // Paint subtle 16px porcelain dot-grid pattern
	HoverNodeIndex    int     // Node index for hover path highlighting; < 0 disables dimming
	DimOpacity        float32 // Opacity for unrelated primitives when hovering (0 defaults to 0.25)
	CornerRadius      float32 // Optional background corner radius in DIPs
}

// DefaultDrawOptions returns crisp porcelain rendering defaults with no hover dimming.
func DefaultDrawOptions() DrawOptions {
	return DrawOptions{
		IncludeBackground: true,
		ShowDotGrid:       false,
		HoverNodeIndex:    -1,
		DimOpacity:        defaultDimOpacity,
	}
}

// Transform describes uniform scale + translation from scene space to canvas DIP space.
type Transform struct {
	Scale float32
	TX    float32
	TY    float32
}

// SceneToLocal converts a scene-space point to canvas-local DIP coordinates.
func (t Transform) SceneToLocal(px, py float32) (float32, float32) {
	return px*t.Scale + t.TX, py*t.Scale + t.TY
}

// LocalToScene converts a canvas-local DIP coordinate to scene space.
func (t Transform) LocalToScene(lx, ly float32) (float32, float32) {
	sc := t.Scale
	if sc <= minScaleFactor {
		sc = 1
	}
	return (lx - t.TX) / sc, (ly - t.TY) / sc
}

// ComputeFitTransform computes the transform that centers sg inside bounds scaled by zoom
// and offset by (panX, panY). When fitDown is true, diagrams wider/taller than bounds shrink
// to fit cleanly without clipping.
func ComputeFitTransform(sg *mermaid.SceneGraph, boundsW, boundsH, zoom, panX, panY float32, fitDown bool) Transform {
	if sg == nil || sg.Width <= 0 || sg.Height <= 0 || boundsW <= 0 || boundsH <= 0 {
		return Transform{Scale: 1}
	}
	baseScale := float32(1)
	if fitDown {
		sx := boundsW / sg.Width
		sy := boundsH / sg.Height
		if sx < baseScale {
			baseScale = sx
		}
		if sy < baseScale {
			baseScale = sy
		}
		if baseScale < 0.2 {
			baseScale = 0.2
		}
	}
	if zoom <= 0 {
		zoom = 1
	}
	sc := baseScale * zoom
	tx := (boundsW-sg.Width*sc)*0.5 + panX
	ty := (boundsH-sg.Height*sc)*0.5 + panY
	return Transform{Scale: sc, TX: tx, TY: ty}
}

// hoverMask tracks incident nodes and edges for O(N) zero-heap-churn hover highlighting.
type hoverMask struct {
	active    bool
	nodeIdx   int
	neighbors map[int]bool
	edges     map[int]bool
	dim       float32
}

func buildHoverMask(sg *mermaid.SceneGraph, hoverIdx int, dim float32) hoverMask {
	if sg == nil || hoverIdx < 0 {
		return hoverMask{}
	}
	if dim <= 0 || dim > 1 {
		dim = defaultDimOpacity
	}
	m := hoverMask{
		active:  true,
		nodeIdx: hoverIdx,
		dim:     dim,
	}
	if hoverIdx < len(sg.EdgeLinks) {
		adj := sg.EdgeLinks[hoverIdx]
		if len(adj.NeighborNodes) > 0 {
			m.neighbors = make(map[int]bool, len(adj.NeighborNodes))
			for _, n := range adj.NeighborNodes {
				m.neighbors[n] = true
			}
		}
		if len(adj.EdgeIndices) > 0 {
			m.edges = make(map[int]bool, len(adj.EdgeIndices))
			for _, e := range adj.EdgeIndices {
				m.edges[e] = true
			}
		}
	}
	return m
}

func (m hoverMask) opacityFactor(p mermaid.Primitive) float32 {
	if !m.active {
		return 1
	}
	if p.NodeIndex >= 0 {
		if p.NodeIndex == m.nodeIdx || m.neighbors[p.NodeIndex] {
			return 1
		}
		return m.dim
	}
	if p.EdgeIndex >= 0 {
		if m.edges[p.EdgeIndex] {
			return 1
		}
		return m.dim
	}
	// Subgraph containers, grid lines, and titles keep subtle visibility while highlighting paths.
	if p.Layer <= 0 {
		return max32(0.55, m.dim)
	}
	if p.Layer == 1 {
		return m.dim
	}
	return 1
}

// DrawScene renders sg directly into bounds using zero-copy iteration over sg.Primitives
// (already pre-sorted Layer 0→4). Transform and clipping are managed by the caller or via
// DrawSceneTransformed.
func DrawScene(p *ui.Painter, bounds ui.Rect, sg *mermaid.SceneGraph, pal mermaid.Palette, opts DrawOptions) {
	if p == nil || sg == nil {
		return
	}
	tf := ComputeFitTransform(sg, bounds.W, bounds.H, 1, 0, 0, true)
	DrawSceneTransformed(p, bounds, sg, pal, tf, opts)
}

// DrawSceneTransformed renders sg with an explicit scene→local Transform (supporting zoom & pan).
func DrawSceneTransformed(p *ui.Painter, bounds ui.Rect, sg *mermaid.SceneGraph, pal mermaid.Palette, tf Transform, opts DrawOptions) {
	if p == nil || sg == nil || bounds.W <= 0 || bounds.H <= 0 {
		return
	}
	if opts.IncludeBackground {
		bg := palColor(pal, mermaid.RoleCanvas)
		p.Fill(bounds, bg, opts.CornerRadius)
	}
	if opts.ShowDotGrid {
		drawDotGrid(p, bounds, tf, palColor(pal, mermaid.RoleGridLine))
	}

	mat := ui.Scaling(tf.Scale, tf.Scale).Then(ui.Translation(bounds.X+tf.TX, bounds.Y+tf.TY))
	hm := buildHoverMask(sg, opts.HoverNodeIndex, opts.DimOpacity)
	var scratch ui.Path

	p.Clip(bounds, opts.CornerRadius, func() {
		p.Transform(mat, func() {
			for i := range sg.Primitives {
				pr := &sg.Primitives[i]
				factor := hm.opacityFactor(*pr)
				drawPrimitive(p, &scratch, pr, pal, factor)
			}
		})
	})
}

func drawDotGrid(p *ui.Painter, bounds ui.Rect, tf Transform, col s.Color) {
	step := dotGridSpacing * tf.Scale
	if step < 8 {
		return
	}
	dotCol := col.Alpha(0.65)
	dotR := dotGridRadius
	if dotR < 0.7 {
		dotR = 0.7
	}
	d := dotR * 2
	offX := float32(math.Mod(float64(tf.TX), float64(step)))
	if offX < 0 {
		offX += step
	}
	offY := float32(math.Mod(float64(tf.TY), float64(step)))
	if offY < 0 {
		offY += step
	}
	p.Clip(bounds, 0, func() {
		for y := bounds.Y + offY; y <= bounds.Y+bounds.H; y += step {
			for x := bounds.X + offX; x <= bounds.X+bounds.W; x += step {
				p.Fill(ui.Rect{X: x - dotR, Y: y - dotR, W: d, H: d}, dotCol, dotR)
			}
		}
	})
}

func drawPrimitive(p *ui.Painter, path *ui.Path, pr *mermaid.Primitive, pal mermaid.Palette, hoverFactor float32) {
	op := pr.EffectiveOpacity() * hoverFactor
	if op <= 0.005 {
		return
	}
	fillCol, hasFill := resolveFillColor(pal, pr.Fill, pr.CustomFill, op)
	strokeCol, hasStroke := resolveStrokeColor(pal, pr.Stroke, pr.CustomStroke, op)
	sw := pr.StrokeWidth

	switch pr.Kind {
	case mermaid.PrimRect, mermaid.PrimGroup:
		r := ui.Rect{X: pr.X, Y: pr.Y, W: pr.W, H: pr.H}
		rad := pr.Rx
		if rad <= 0 {
			rad = pr.CornerRadius
		}
		if hasFill {
			p.Fill(r, fillCol, rad)
		}
		if hasStroke && sw > 0 {
			if pr.LineStyle == mermaid.LineDashed || pr.LineStyle == mermaid.LineDotted {
				path.Reset()
				appendRoundedRectPath(path, pr.X, pr.Y, pr.W, pr.H, rad)
				strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)
			} else {
				p.Border(r, strokeCol, sw, rad)
			}
		}

	case mermaid.PrimStadium:
		r := ui.Rect{X: pr.X, Y: pr.Y, W: pr.W, H: pr.H}
		rad := min32(pr.W, pr.H) * 0.5
		if pr.Rx > 0 && pr.Rx < rad {
			rad = pr.Rx
		}
		if hasFill {
			p.Fill(r, fillCol, rad)
		}
		if hasStroke && sw > 0 {
			if pr.LineStyle == mermaid.LineDashed || pr.LineStyle == mermaid.LineDotted {
				path.Reset()
				appendRoundedRectPath(path, pr.X, pr.Y, pr.W, pr.H, rad)
				strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)
			} else {
				p.Border(r, strokeCol, sw, rad)
			}
		}

	case mermaid.PrimCylinder:
		rx := pr.W * 0.5
		ry := pr.Ry
		if ry <= 0 {
			ry = min32(9, pr.H*0.18)
		}
		topY := pr.Y + ry
		botY := pr.Y + pr.H - ry
		cx := pr.X + rx

		// Cylinder body silhouette
		path.Reset()
		path.MoveTo(pr.X, topY)
		path.LineTo(pr.X, botY)
		appendEllipseArc(path, cx, botY, rx, ry, math.Pi, 0)
		path.LineTo(pr.X+pr.W, topY)
		appendEllipseArc(path, cx, topY, rx, ry, 0, math.Pi)
		path.Close()
		if hasFill {
			p.FillPath(path, fillCol)
		}
		if hasStroke && sw > 0 {
			strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)
		}

		// Top rim ellipse
		path.Reset()
		appendEllipse(path, cx, topY, rx, ry)
		if hasFill {
			p.FillPath(path, fillCol)
		}
		if hasStroke && sw > 0 {
			strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)
		}

	case mermaid.PrimCircle:
		rx, ry := pr.Rx, pr.Ry
		if ry <= 0 {
			ry = rx
		}
		if rx <= 0 {
			return
		}
		path.Reset()
		if math.Abs(float64(rx-ry)) < 0.01 {
			path.Circle(pr.X, pr.Y, rx)
		} else {
			appendEllipse(path, pr.X, pr.Y, rx, ry)
		}
		if hasFill {
			p.FillPath(path, fillCol)
		}
		if hasStroke && sw > 0 {
			strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)
		}
		if pr.DoubleRing && rx > 4 && ry > 4 {
			innerRX := rx - 3.5
			innerRY := ry - 3.5
			innerSW := max32(1.0, sw-0.2)
			path.Reset()
			if math.Abs(float64(innerRX-innerRY)) < 0.01 {
				path.Circle(pr.X, pr.Y, innerRX)
			} else {
				appendEllipse(path, pr.X, pr.Y, innerRX, innerRY)
			}
			if hasStroke {
				strokeStyledPath(p, path, innerSW, pr.LineStyle, strokeCol)
			}
		}

	case mermaid.PrimArc:
		r := pr.Rx
		if r <= 0 {
			return
		}
		startA := float64(pr.StartAngle)
		endA := float64(pr.EndAngle)
		if endA <= startA {
			return
		}
		path.Reset()
		if endA-startA >= math.Pi*2-1e-4 {
			path.Circle(pr.X, pr.Y, r)
		} else {
			path.MoveTo(pr.X, pr.Y)
			sx := pr.X + r*float32(math.Cos(startA))
			sy := pr.Y + r*float32(math.Sin(startA))
			path.LineTo(sx, sy)
			appendEllipseArc(path, pr.X, pr.Y, r, r, startA, endA)
			path.Close()
		}
		if hasFill {
			p.FillPath(path, fillCol)
		}
		if hasStroke && sw > 0 {
			strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)
		}

	case mermaid.PrimPolygon:
		if len(pr.Points) < 2 {
			return
		}
		path.Reset()
		path.MoveTo(pr.Points[0].X, pr.Points[0].Y)
		for i := 1; i < len(pr.Points); i++ {
			path.LineTo(pr.Points[i].X, pr.Points[i].Y)
		}
		path.Close()
		if hasFill {
			p.FillPath(path, fillCol)
		}
		if hasStroke && sw > 0 {
			strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)
		}

	case mermaid.PrimLine:
		if !hasStroke || sw <= 0 || pr.LineStyle == mermaid.LineInvisible {
			return
		}
		if pr.LineStyle == mermaid.LineDashed || pr.LineStyle == mermaid.LineDotted {
			path.Reset()
			path.MoveTo(pr.X, pr.Y)
			path.LineTo(pr.X2, pr.Y2)
			strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)
		} else {
			p.Line(pr.X, pr.Y, pr.X2, pr.Y2, sw, strokeCol)
		}

	case mermaid.PrimPolyline:
		if len(pr.Points) < 2 || !hasStroke || sw <= 0 || pr.LineStyle == mermaid.LineInvisible {
			return
		}
		path.Reset()
		path.MoveTo(pr.Points[0].X, pr.Points[0].Y)
		for i := 1; i < len(pr.Points); i++ {
			path.LineTo(pr.Points[i].X, pr.Points[i].Y)
		}
		strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)

	case mermaid.PrimCubicBezier:
		if len(pr.Points) < 4 || pr.LineStyle == mermaid.LineInvisible {
			return
		}
		path.Reset()
		path.MoveTo(pr.Points[0].X, pr.Points[0].Y)
		for i := 1; i+2 < len(pr.Points); i += 3 {
			c1, c2, end := pr.Points[i], pr.Points[i+1], pr.Points[i+2]
			path.CubeTo(c1.X, c1.Y, c2.X, c2.Y, end.X, end.Y)
		}
		if hasFill {
			path.Close()
			p.FillPath(path, fillCol)
		}
		if hasStroke && sw > 0 {
			strokeStyledPath(p, path, sw, pr.LineStyle, strokeCol)
		}

	case mermaid.PrimText:
		drawTextPrimitive(p, pr, pal, op)
	}
}

func drawTextPrimitive(p *ui.Painter, pr *mermaid.Primitive, pal mermaid.Palette, op float32) {
	lines := pr.Lines
	if len(lines) == 0 {
		if pr.Text == "" {
			return
		}
		lines = []string{pr.Text}
	}
	textCol, ok := resolveStrokeColor(pal, pr.Fill, pr.CustomText, op)
	if !ok {
		textCol = palColor(pal, mermaid.RoleText).Alpha(op)
	}
	fs := pr.FontSize
	if fs <= 0 {
		fs = 13
	}
	lh := pr.LineHeight
	if lh <= 0 {
		lh = fs * 1.38
	}
	weight := s.Regular
	if pr.Bold {
		weight = s.Semibold
	}
	attrs := []s.Attr{s.FontSize(fs), s.FontWeight(weight)}
	if pr.Italic {
		attrs = append(attrs, s.Italic(true))
	}
	if pr.Monospace {
		attrs = append(attrs, s.Font("monospace"))
	}
	stAttr := s.Of(attrs...)

	totalH := float32(len(lines)) * lh
	var topY float32
	switch pr.Baseline {
	case mermaid.BaselineTop:
		topY = pr.Y
	case mermaid.BaselineAlphabetic:
		topY = pr.Y - fs*0.85
	default: // BaselineMiddle
		topY = pr.Y - totalH*0.5
	}

	for i, ln := range lines {
		if ln == "" {
			continue
		}
		layout := p.ShapeText(ln, stAttr, 0)
		if layout == nil {
			continue
		}
		var drawX float32
		switch pr.Align {
		case mermaid.AlignLeft:
			drawX = pr.X
		case mermaid.AlignRight:
			drawX = pr.X - layout.Width
		default: // AlignCenter
			drawX = pr.X - layout.Width*0.5
		}
		// Vertically center each shaped line inside its line-height slot.
		drawY := topY + float32(i)*lh + (lh-layout.Height)*0.5
		p.Text(layout, drawX, drawY, textCol)
	}
}

func strokeStyledPath(p *ui.Painter, path *ui.Path, sw float32, style mermaid.LineStyle, col s.Color) {
	if style == mermaid.LineInvisible || sw <= 0 {
		return
	}
	path.Cap(ui.RoundCap).Join(ui.RoundJoin)
	switch style {
	case mermaid.LineDashed:
		path.Dash(0, 5, 4)
	case mermaid.LineDotted:
		path.Dash(0, 2, 3)
	case mermaid.LineThick:
		if sw < 2.5 {
			sw = 2.5
		}
	}
	p.StrokePath(path, sw, col)
}

func appendRoundedRectPath(path *ui.Path, x, y, w, h, r float32) {
	if r <= 0 {
		path.MoveTo(x, y)
		path.LineTo(x+w, y)
		path.LineTo(x+w, y+h)
		path.LineTo(x, y+h)
		path.Close()
		return
	}
	maxR := min32(w, h) * 0.5
	if r > maxR {
		r = maxR
	}
	k := r * kappa
	path.MoveTo(x+r, y)
	path.LineTo(x+w-r, y)
	path.CubeTo(x+w-r+k, y, x+w, y+r-k, x+w, y+r)
	path.LineTo(x+w, y+h-r)
	path.CubeTo(x+w, y+h-r+k, x+w-r+k, y+h, x+w-r, y+h)
	path.LineTo(x+r, y+h)
	path.CubeTo(x+r-k, y+h, x, y+h-r+k, x, y+h-r)
	path.LineTo(x, y+r)
	path.CubeTo(x, y+r-k, x+r-k, y, x+r, y)
	path.Close()
}

func appendEllipse(path *ui.Path, cx, cy, rx, ry float32) {
	kx := rx * kappa
	ky := ry * kappa
	path.MoveTo(cx+rx, cy)
	path.CubeTo(cx+rx, cy+ky, cx+kx, cy+ry, cx, cy+ry)
	path.CubeTo(cx-kx, cy+ry, cx-rx, cy+ky, cx-rx, cy)
	path.CubeTo(cx-rx, cy-ky, cx-kx, cy-ry, cx, cy-ry)
	path.CubeTo(cx+kx, cy-ry, cx+rx, cy-ky, cx+rx, cy)
	path.Close()
}

// appendEllipseArc appends cubic Bezier segments approximating an elliptical arc
// from startAngle to endAngle (radians, screen coords). Supports both CW and CCW sweeps.
func appendEllipseArc(path *ui.Path, cx, cy, rx, ry float32, startAngle, endAngle float64) {
	sweep := endAngle - startAngle
	if sweep == 0 {
		return
	}
	// Handle full wrap for CCW arcs like cylinder top rim (0 -> pi) vs bottom (pi -> 0).
	if sweep < 0 {
		// Step CW/CCW smoothly in segments <= pi/2
		segs := int(math.Ceil(math.Abs(sweep) / (math.Pi * 0.5)))
		if segs < 1 {
			segs = 1
		}
		dt := sweep / float64(segs)
		t := startAngle
		for i := 0; i < segs; i++ {
			appendArcSegment(path, cx, cy, rx, ry, t, t+dt)
			t += dt
		}
		return
	}
	segs := int(math.Ceil(sweep / (math.Pi * 0.5)))
	if segs < 1 {
		segs = 1
	}
	dt := sweep / float64(segs)
	t := startAngle
	for i := 0; i < segs; i++ {
		appendArcSegment(path, cx, cy, rx, ry, t, t+dt)
		t += dt
	}
}

func appendArcSegment(path *ui.Path, cx, cy, rx, ry float32, a0, a1 float64) {
	dt := a1 - a0
	alpha := float32(math.Sin(dt) * (math.Sqrt(4+3*math.Tan(dt*0.5)*math.Tan(dt*0.5)) - 1) / 3)
	cos0, sin0 := float32(math.Cos(a0)), float32(math.Sin(a0))
	cos1, sin1 := float32(math.Cos(a1)), float32(math.Sin(a1))

	p0x, p0y := cx+rx*cos0, cy+ry*sin0
	p1x, p1y := cx+rx*cos1, cy+ry*sin1

	c1x := p0x - alpha*rx*sin0
	c1y := p0y + alpha*ry*cos0
	c2x := p1x + alpha*rx*sin1
	c2y := p1y - alpha*ry*cos1
	path.CubeTo(c1x, c1y, c2x, c2y, p1x, p1y)
}

func palColor(pal mermaid.Palette, role mermaid.ColorRole) s.Color {
	c := pal.RGBA(role)
	return s.Color{R: c.R, G: c.G, B: c.B, A: c.A}
}

func resolveFillColor(pal mermaid.Palette, role mermaid.ColorRole, custom string, op float32) (s.Color, bool) {
	if custom != "" {
		resolved := pal.ResolveFill(role, custom)
		if resolved == "" || resolved == "none" || resolved == "transparent" {
			return s.Transparent, false
		}
		c := mermaid.ParseHexRGBA(resolved)
		if c.A == 0 {
			return s.Transparent, false
		}
		return applyOpacity(s.Color{R: c.R, G: c.G, B: c.B, A: c.A}, op), true
	}
	if role == mermaid.RoleNone {
		return s.Transparent, false
	}
	c := pal.RGBA(role)
	if c.A == 0 {
		return s.Transparent, false
	}
	return applyOpacity(s.Color{R: c.R, G: c.G, B: c.B, A: c.A}, op), true
}

func resolveStrokeColor(pal mermaid.Palette, role mermaid.ColorRole, custom string, op float32) (s.Color, bool) {
	if custom != "" {
		resolved := pal.ResolveStroke(role, custom)
		if resolved == "" || resolved == "none" || resolved == "transparent" {
			return s.Transparent, false
		}
		c := mermaid.ParseHexRGBA(resolved)
		if c.A == 0 {
			return s.Transparent, false
		}
		return applyOpacity(s.Color{R: c.R, G: c.G, B: c.B, A: c.A}, op), true
	}
	if role == mermaid.RoleNone {
		return s.Transparent, false
	}
	c := pal.RGBA(role)
	if c.A == 0 {
		return s.Transparent, false
	}
	return applyOpacity(s.Color{R: c.R, G: c.G, B: c.B, A: c.A}, op), true
}

func applyOpacity(c s.Color, op float32) s.Color {
	if op >= 1 {
		return c
	}
	if op <= 0 {
		c.A = 0
		return c
	}
	c.A = uint8(math.Round(float64(c.A) * float64(op)))
	return c
}

// ExportPNGBytes rasterizes sg cleanly at scale (e.g. 2.0 for @2x) using MyGo's
// thread-safe CPU vector renderer (ui.RenderDraw) and returns PNG-encoded bytes.
func ExportPNGBytes(sg *mermaid.SceneGraph, pal mermaid.Palette, scale float32, opts DrawOptions) ([]byte, error) {
	if sg == nil {
		return nil, fmt.Errorf("mermaidview: nil SceneGraph")
	}
	if scale <= 0 {
		scale = 2
	}
	w := int(math.Ceil(float64(max32(1, sg.Width))))
	h := int(math.Ceil(float64(max32(1, sg.Height))))
	exportOpts := opts
	exportOpts.HoverNodeIndex = -1
	tf := Transform{Scale: 1, TX: 0, TY: 0}
	img := ui.RenderDraw(w, h, scale, func(p *ui.Painter, r ui.Rect) {
		DrawSceneTransformed(p, r, sg, pal, tf, exportOpts)
	})
	if img == nil {
		return nil, fmt.Errorf("mermaidview: failed to rasterize diagram")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("mermaidview: encode PNG: %w", err)
	}
	return buf.Bytes(), nil
}

// WritePNGAsset saves PNG bytes into <assetsDir>/mermaid-<hash>.png and returns the saved path.
func WritePNGAsset(assetsDir string, hash uint64, pngBytes []byte) (string, error) {
	if assetsDir == "" {
		assetsDir = "assets"
	}
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return "", fmt.Errorf("mermaidview: create assets dir: %w", err)
	}
	name := fmt.Sprintf("mermaid-%016x.png", hash)
	fullPath := filepath.Join(assetsDir, name)
	if err := os.WriteFile(fullPath, pngBytes, 0o644); err != nil {
		return "", fmt.Errorf("mermaidview: write PNG asset: %w", err)
	}
	return filepath.ToSlash(fullPath), nil
}

// SupportsImageClipboard reports whether the current platform supports writing
// transfer.PNG binary images directly into the system clipboard.
func SupportsImageClipboard() bool {
	return runtime.GOOS != "android" && runtime.GOOS != "ios"
}

// CopySVG serializes sg as pure SVG and writes it to the clipboard.
func CopySVG(c *ui.Context, sg *mermaid.SceneGraph, pal mermaid.Palette, opts DrawOptions) string {
	svg := sg.ToSVGWithOptions(pal, mermaid.SVGOptions{
		IncludeBackground: opts.IncludeBackground,
		ShowDotGrid:       opts.ShowDotGrid,
	})
	if c != nil {
		c.WriteClipboard(svg)
	}
	return svg
}

// CopyOrExportPNG renders sg at @2x PNG and writes it to the system clipboard via transfer.Data.
// If the platform does not support image clipboards (or readback confirms the write was dropped),
// it honestly saves the PNG to <assetsDir>/mermaid-<hash>.png and returns copiedToClipboard=false
// with savedPath populated so the UI can show an accurate toast.
func CopyOrExportPNG(c *ui.Context, sg *mermaid.SceneGraph, pal mermaid.Palette, opts DrawOptions, assetsDir string, forceFallback bool) (copiedToClipboard bool, savedPath string, err error) {
	pngBytes, err := ExportPNGBytes(sg, pal, 2, opts)
	if err != nil {
		return false, "", err
	}
	if !forceFallback && c != nil && SupportsImageClipboard() {
		data := transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngBytes)))
		c.Clipboard().SetData(data)
		// Verify clipboard accepted binary PNG representation rather than silently dropping it.
		readBack := c.Clipboard().Data(transfer.PNG)
		if b, rErr := readBack.Read(transfer.PNG); rErr == nil && len(b) > 0 {
			return true, "", nil
		}
	}
	savedPath, err = WritePNGAsset(assetsDir, sg.Hash, pngBytes)
	if err != nil {
		return false, "", err
	}
	return false, savedPath, nil
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
