package mermaid

import (
	"math"
	"strconv"
	"strings"
)

type radarCurve struct {
	id     string
	label  string
	values []float64
}

// compileRadar compiles `radar-beta` multi-axis comparison spider charts.
// Supports `title`, `axis id["Label"], ...`, `curve id["Label"]{v1, v2, ...}`,
// `min`, `max`, `ticks`, `graticule polygon|circle`, and `showLegend`.
func compileRadar(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		axes       []string
		curves     []radarCurve
		minV       = 0.0
		maxV       = 0.0
		hasMax     = false
		ticks      = 4
		circleGrid = false
		showLegend = true
		diags      []Diagnostic
		degraded   bool
	)

	for li := 1; li < len(lines); li++ {
		s := lines[li].trim
		switch {
		case hasPrefixFoldASCII(s, "title "):
			title = SanitizeLabel(s[len("title "):])
		case hasPrefixFoldASCII(s, "axis "):
			for _, tok := range strings.Split(s[len("axis "):], ",") {
				if len(axes) >= opt.MaxNodes {
					degraded = true
					break
				}
				lbl := parseBracketedOrIdentLabel(tok)
				if lbl != "" {
					axes = append(axes, lbl)
				}
			}
		case hasPrefixFoldASCII(s, "curve "):
			if len(curves) >= opt.MaxNodes {
				degraded = true
				continue
			}
			rest := trimASCII(s[len("curve "):])
			lb := strings.IndexByte(rest, '{')
			rb := strings.LastIndexByte(rest, '}')
			if lb < 0 || rb <= lb {
				continue
			}
			head := trimASCII(rest[:lb])
			id, lbl := parseIDAndLabel(head)
			vals := parseFloatList(rest[lb+1 : rb])
			if len(vals) > 0 {
				curves = append(curves, radarCurve{id: id, label: lbl, values: vals})
			}
		case hasPrefixFoldASCII(s, "max "):
			if v, err := strconv.ParseFloat(trimASCII(s[4:]), 64); err == nil && !math.IsNaN(v) {
				maxV = v
				hasMax = true
			}
		case hasPrefixFoldASCII(s, "min "):
			if v, err := strconv.ParseFloat(trimASCII(s[4:]), 64); err == nil && !math.IsNaN(v) {
				minV = v
			}
		case hasPrefixFoldASCII(s, "ticks "):
			if v, err := strconv.Atoi(trimASCII(s[6:])); err == nil && v >= 1 && v <= 10 {
				ticks = v
			}
		case hasPrefixFoldASCII(s, "graticule "):
			if eqFoldASCII(trimASCII(s[len("graticule "):]), "circle") {
				circleGrid = true
			}
		case hasPrefixFoldASCII(s, "showlegend "):
			showLegend = eqFoldASCII(trimASCII(s[len("showlegend "):]), "true")
		}
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	nAxes := len(axes)
	if nAxes < 3 {
		for _, c := range curves {
			if len(c.values) > nAxes {
				nAxes = len(c.values)
			}
		}
		for len(axes) < nAxes {
			axes = append(axes, "维度 "+strconv.Itoa(len(axes)+1))
		}
	}
	if nAxes < 3 || len(curves) == 0 {
		return &SceneGraph{
			Kind: DiagramRadar, Title: title,
			Width: pad*2 + 220, Height: pad*2 + 80,
			Diagnostics: diags, Degraded: degraded,
		}
	}

	if !hasMax {
		dataMax := minV + 1
		for _, c := range curves {
			for _, v := range c.values {
				if v > dataMax {
					dataMax = v
				}
			}
		}
		maxV = math.Ceil(dataMax/niceNum((dataMax-minV)/float64(ticks), true)) * niceNum((dataMax-minV)/float64(ticks), true)
	}
	if maxV <= minV {
		maxV = minV + 1
	}

	radius := float32(118)
	if opt.ContainerWidth > 0 && opt.ContainerWidth < 460 {
		radius = max32(82, (opt.ContainerWidth-pad*2-90)*0.5)
	}
	titleH := float32(0)
	if title != "" {
		titleH = 28
	}
	legendH := float32(0)
	if showLegend && len(curves) > 0 {
		legendH = 30
	}
	labelMargin := float32(58)
	cx := pad + labelMargin + radius
	cy := pad + titleH + labelMargin + radius
	sceneW := (pad+labelMargin+radius)*2
	sceneH := pad + titleH + (labelMargin+radius)*2 + legendH

	sg := &SceneGraph{
		Kind:        DiagramRadar,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, len(curves)),
		NodeBounds:  make([]NodeHitBox, len(curves)),
		Primitives:  make([]Primitive, 0, ticks+nAxes*2+len(curves)*4+4),
		Diagnostics: diags,
		Degraded:    degraded,
	}

	if title != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: sceneW * 0.5, Y: pad + 8, Text: title,
			FontSize: fontSize + 2, LineHeight: (fontSize + 2) * 1.35,
			Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}

	angleAt := func(i int) float64 {
		return -math.Pi/2 + float64(i)*2*math.Pi/float64(nAxes)
	}

	// Concentric graticule rings (Layer 1)
	for ti := 1; ti <= ticks; ti++ {
		r := radius * float32(ti) / float32(ticks)
		if circleGrid {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimCircle, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
				X: cx, Y: cy, Rx: r, Ry: r, Fill: RoleNone, Stroke: RoleGridLine, StrokeWidth: 1.0,
			})
		} else {
			pts := make([]Point, nAxes)
			for i := 0; i < nAxes; i++ {
				a := angleAt(i)
				pts[i] = Point{X: cx + r*float32(math.Cos(a)), Y: cy + r*float32(math.Sin(a))}
			}
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimPolygon, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
				Points: pts, Fill: RoleNone, Stroke: RoleGridLine, StrokeWidth: 1.0,
			})
		}
	}

	// Radial spokes & axis labels
	for i := 0; i < nAxes; i++ {
		a := angleAt(i)
		cosA := float32(math.Cos(a))
		sinA := float32(math.Sin(a))
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimLine, Layer: 1, NodeIndex: -1, EdgeIndex: -1,
			X: cx, Y: cy, X2: cx + radius*cosA, Y2: cy + radius*sinA,
			Stroke: RoleGridLine, StrokeWidth: 1.0,
		})
		lx := cx + (radius+18)*cosA
		ly := cy + (radius+18)*sinA
		align := AlignCenter
		if cosA > 0.25 {
			align = AlignLeft
		} else if cosA < -0.25 {
			align = AlignRight
		}
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: lx, Y: ly, Text: axes[i],
			FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
			Bold: true, Align: align, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}

	// Curves (translucent polygon fill + crisp stroke + vertex dots)
	for ci, c := range curves {
		role := SeriesRole(ci)
		pts := make([]Point, nAxes)
		for i := 0; i < nAxes; i++ {
			v := minV
			if i < len(c.values) {
				v = c.values[i]
			}
			frac := clamp32(float32((v-minV)/(maxV-minV)), 0, 1)
			r := radius * frac
			a := angleAt(i)
			pts[i] = Point{X: cx + r*float32(math.Cos(a)), Y: cy + r*float32(math.Sin(a))}
		}
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimPolygon, Layer: 2, NodeIndex: ci, EdgeIndex: -1, NodeID: c.label,
				Points: pts, Fill: role, Stroke: RoleNone, Opacity: 0.18,
			},
			Primitive{
				Kind: PrimPolygon, Layer: 3, NodeIndex: ci, EdgeIndex: -1, NodeID: c.label,
				Points: pts, Fill: RoleNone, Stroke: role, StrokeWidth: 2.0,
			},
		)
		for _, pt := range pts {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimCircle, Layer: 3, NodeIndex: ci, EdgeIndex: -1, NodeID: c.label,
				X: pt.X, Y: pt.Y, Rx: 3.2, Ry: 3.2, Fill: role, Stroke: RoleCanvas, StrokeWidth: 1.0,
			})
		}
		sg.Nodes[ci] = Node{ID: c.id, Label: c.label, Shape: ShapeRect, Fill: role}
	}

	// Horizontal legend row at bottom
	if showLegend && len(curves) > 0 {
		ly := sceneH - pad - 6
		totalW := float32(0)
		itemW := make([]float32, len(curves))
		for ci, c := range curves {
			tw, _ := opt.Measure(c.label, fontSize-1.5, false)
			itemW[ci] = tw + 26
			totalW += itemW[ci]
		}
		lx := (sceneW - totalW) * 0.5
		if lx < pad {
			lx = pad
		}
		for ci, c := range curves {
			role := SeriesRole(ci)
			sw := Rect{X: lx, Y: ly - 5, W: 10, H: 10}
			sg.Primitives = append(sg.Primitives,
				Primitive{
					Kind: PrimRect, Layer: 3, NodeIndex: ci, EdgeIndex: -1, NodeID: c.label,
					X: sw.X, Y: sw.Y, W: sw.W, H: sw.H, Rx: 3, Ry: 3, Fill: role, Stroke: RoleNone,
				},
				Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: ci, EdgeIndex: -1, NodeID: c.label,
					X: lx + 15, Y: ly, Text: c.label,
					FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
					Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleText,
				},
			)
			b := Rect{X: lx, Y: ly - 10, W: itemW[ci] - 4, H: 20}
			sg.Nodes[ci].Bounds = b
			sg.NodeBounds[ci] = NodeHitBox{NodeIndex: ci, ID: c.id, Label: c.label, Bounds: b}
			lx += itemW[ci]
		}
	}

	sortPrimitivesByLayer(sg.Primitives)
	return sg
}

func parseBracketedOrIdentLabel(tok string) string {
	s := trimASCII(tok)
	if lb := strings.IndexByte(s, '['); lb >= 0 {
		if rb := strings.LastIndexByte(s, ']'); rb > lb {
			return SanitizeLabel(s[lb+1 : rb])
		}
	}
	return SanitizeLabel(s)
}

func parseIDAndLabel(head string) (id, label string) {
	if lb := strings.IndexByte(head, '['); lb >= 0 {
		if rb := strings.LastIndexByte(head, ']'); rb > lb {
			id = trimASCII(head[:lb])
			label = SanitizeLabel(head[lb+1 : rb])
			if id == "" {
				id = label
			}
			return id, label
		}
	}
	id = trimASCII(head)
	return id, SanitizeLabel(id)
}
