package mermaid

import "math"

// clipPointToShape computes the point on the boundary of a node shape (centered
// at bounds center) along the ray toward target. Ensures edges and arrowheads
// attach flush to diamonds, circles, cylinders, stadiums, hexagons, and rects.
func clipPointToShape(b Rect, shape NodeShape, target Point) Point {
	cx := b.X + b.W*0.5
	cy := b.Y + b.H*0.5
	dx := target.X - cx
	dy := target.Y - cy
	if dx == 0 && dy == 0 {
		return Point{X: cx, Y: cy}
	}
	hw := b.W * 0.5
	hh := b.H * 0.5
	if hw <= 0 || hh <= 0 {
		return Point{X: cx, Y: cy}
	}

	switch shape {
	case ShapeCircle, ShapeDoubleCircle, ShapeStartDot, ShapeEndDot:
		// Ellipse / circle intersection: (dx*t/hw)^2 + (dy*t/hh)^2 = 1
		a := dx / hw
		c := dy / hh
		d := float32(math.Sqrt(float64(a*a + c*c)))
		if d == 0 {
			return Point{X: cx, Y: cy}
		}
		t := 1.0 / d
		return Point{X: cx + dx*t, Y: cy + dy*t}

	case ShapeDiamond:
		// Diamond boundary: |x|/hw + |y|/hh = 1
		denom := abs32(dx)/hw + abs32(dy)/hh
		if denom == 0 {
			return Point{X: cx, Y: cy}
		}
		t := 1.0 / denom
		return Point{X: cx + dx*t, Y: cy + dy*t}

	case ShapeHexagon:
		// Hexagon with inset chamfer = min(hh*0.55, hw*0.32)
		inset := min32(hh*0.55, hw*0.32)
		poly := [6]Point{
			{X: b.X + inset, Y: b.Y},
			{X: b.X + b.W - inset, Y: b.Y},
			{X: b.X + b.W, Y: cy},
			{X: b.X + b.W - inset, Y: b.Y + b.H},
			{X: b.X + inset, Y: b.Y + b.H},
			{X: b.X, Y: cy},
		}
		return clipRayToConvexPoly(Point{X: cx, Y: cy}, target, poly[:])

	case ShapeStadium:
		// Pill: flat middle + semicircular caps of radius r = hh
		r := hh
		if hw <= r {
			// degenerates to circle
			return clipPointToShape(b, ShapeCircle, target)
		}
		// Try flat top/bottom first
		if dy != 0 {
			t := hh / abs32(dy)
			ix := cx + dx*t
			if ix >= b.X+r && ix <= b.X+b.W-r {
				return Point{X: ix, Y: cy + dy*t}
			}
		}
		// Intersect left or right semicircle
		capCx := b.X + b.W - r
		if dx < 0 {
			capCx = b.X + r
		}
		// Ray from (cx, cy) with dir (dx, dy) intersecting circle (capCx, cy, r)
		ox := cx - capCx
		// (ox + t*dx)^2 + (t*dy)^2 = r^2
		a := dx*dx + dy*dy
		bb := 2 * ox * dx
		cc := ox*ox - r*r
		disc := bb*bb - 4*a*cc
		if disc >= 0 && a > 0 {
			t := (-bb + float32(math.Sqrt(float64(disc)))) / (2 * a)
			if t > 0 {
				return Point{X: cx + dx*t, Y: cy + dy*t}
			}
		}
		// Fallback to rect
	}

	// Default axis-aligned rectangle intersection
	var t float32 = 1e9
	if dx != 0 {
		tx := hw / abs32(dx)
		if tx < t {
			t = tx
		}
	}
	if dy != 0 {
		ty := hh / abs32(dy)
		if ty < t {
			t = ty
		}
	}
	return Point{X: cx + dx*t, Y: cy + dy*t}
}

func clipRayToConvexPoly(origin, target Point, poly []Point) Point {
	dx := target.X - origin.X
	dy := target.Y - origin.Y
	bestT := float32(1e9)
	found := false
	n := len(poly)
	for i := 0; i < n; i++ {
		p1 := poly[i]
		p2 := poly[(i+1)%n]
		ex := p2.X - p1.X
		ey := p2.Y - p1.Y
		denom := dx*ey - dy*ex
		if abs32(denom) < 1e-6 {
			continue
		}
		rx := p1.X - origin.X
		ry := p1.Y - origin.Y
		t := (rx*ey - ry*ex) / denom
		u := (rx*dy - ry*dx) / denom
		if t > 0 && u >= -1e-4 && u <= 1.0001 && t < bestT {
			bestT = t
			found = true
		}
	}
	if !found {
		return origin
	}
	return Point{X: origin.X + dx*bestT, Y: origin.Y + dy*bestT}
}

// appendArrowhead emits crisp 8x6px tangent-aligned arrowheads or UML/ER markers
// at tip pointing in unit direction (ux, uy).
func appendArrowhead(prims *[]Primitive, tip Point, ux, uy float32, arrow ArrowType, edgeIdx int, strokeRole ColorRole, customStroke string) {
	appendArrowheadSlab(prims, nil, tip, ux, uy, arrow, edgeIdx, strokeRole, customStroke)
}

func slabPts3(slab *[]Point, p0, p1, p2 Point) []Point {
	if slab == nil {
		return []Point{p0, p1, p2}
	}
	base := len(*slab)
	*slab = append(*slab, p0, p1, p2)
	return (*slab)[base : base+3 : base+3]
}

func slabPts4(slab *[]Point, p0, p1, p2, p3 Point) []Point {
	if slab == nil {
		return []Point{p0, p1, p2, p3}
	}
	base := len(*slab)
	*slab = append(*slab, p0, p1, p2, p3)
	return (*slab)[base : base+4 : base+4]
}

func appendArrowheadSlab(prims *[]Primitive, slab *[]Point, tip Point, ux, uy float32, arrow ArrowType, edgeIdx int, strokeRole ColorRole, customStroke string) {
	if arrow == ArrowNone {
		return
	}
	// Perpendicular vector
	px, py := -uy, ux

	switch arrow {
	case ArrowFilled:
		const length float32 = 8.5
		const halfW float32 = 3.6
		bx := tip.X - ux*length
		by := tip.Y - uy*length
		// Sleek notched Craft arrowhead
		nx := tip.X - ux*(length*0.78)
		ny := tip.Y - uy*(length*0.78)
		*prims = append(*prims, Primitive{
			Kind:         PrimPolygon,
			Layer:        2,
			NodeIndex:    -1,
			EdgeIndex:    edgeIdx,
			Points:       slabPts4(slab, tip, Point{X: bx + px*halfW, Y: by + py*halfW}, Point{X: nx, Y: ny}, Point{X: bx - px*halfW, Y: by - py*halfW}),
			Fill:         strokeRole,
			Stroke:       RoleNone,
			CustomFill:   customStroke,
			StrokeWidth:  0,
		})

	case ArrowOpen:
		const length float32 = 8.0
		const halfW float32 = 4.0
		bx := tip.X - ux*length
		by := tip.Y - uy*length
		*prims = append(*prims, Primitive{
			Kind:         PrimPolyline,
			Layer:        2,
			NodeIndex:    -1,
			EdgeIndex:    edgeIdx,
			Points:       slabPts3(slab, Point{X: bx + px*halfW, Y: by + py*halfW}, tip, Point{X: bx - px*halfW, Y: by - py*halfW}),
			Fill:         RoleNone,
			Stroke:       strokeRole,
			CustomStroke: customStroke,
			StrokeWidth:  1.6,
		})

	case ArrowCircle:
		const r float32 = 3.8
		*prims = append(*prims, Primitive{
			Kind:         PrimCircle,
			Layer:        2,
			NodeIndex:    -1,
			EdgeIndex:    edgeIdx,
			X:            tip.X - ux*r,
			Y:            tip.Y - uy*r,
			Rx:           r,
			Ry:           r,
			Fill:         RoleSurface,
			Stroke:       strokeRole,
			CustomStroke: customStroke,
			StrokeWidth:  1.6,
		})

	case ArrowCross:
		const s float32 = 4.0
		cx := tip.X - ux*5.0
		cy := tip.Y - uy*5.0
		*prims = append(*prims,
			Primitive{
				Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: cx - ux*s + px*s, Y: cy - uy*s + py*s,
				X2: cx + ux*s - px*s, Y2: cy + uy*s - py*s,
				Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.6,
			},
			Primitive{
				Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: cx - ux*s - px*s, Y: cy - uy*s - py*s,
				X2: cx + ux*s + px*s, Y2: cy + uy*s + py*s,
				Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.6,
			},
		)

	case ArrowHollowTriangle:
		const length float32 = 10.0
		const halfW float32 = 5.0
		bx := tip.X - ux*length
		by := tip.Y - uy*length
		*prims = append(*prims, Primitive{
			Kind:         PrimPolygon,
			Layer:        2,
			NodeIndex:    -1,
			EdgeIndex:    edgeIdx,
			Points:       slabPts3(slab, tip, Point{X: bx + px*halfW, Y: by + py*halfW}, Point{X: bx - px*halfW, Y: by - py*halfW}),
			Fill:         RoleSurface,
			Stroke:       strokeRole,
			CustomStroke: customStroke,
			StrokeWidth:  1.6,
		})

	case ArrowFilledDiamond, ArrowHollowDiamond:
		const length float32 = 11.0
		const halfW float32 = 4.5
		mid := Point{X: tip.X - ux*(length*0.5), Y: tip.Y - uy*(length*0.5)}
		tail := Point{X: tip.X - ux*length, Y: tip.Y - uy*length}
		fill := RoleSurface
		if arrow == ArrowFilledDiamond {
			fill = strokeRole
		}
		*prims = append(*prims, Primitive{
			Kind:         PrimPolygon,
			Layer:        2,
			NodeIndex:    -1,
			EdgeIndex:    edgeIdx,
			Points:       slabPts4(slab, tip, Point{X: mid.X + px*halfW, Y: mid.Y + py*halfW}, tail, Point{X: mid.X - px*halfW, Y: mid.Y - py*halfW}),
			Fill:         fill,
			Stroke:       strokeRole,
			CustomStroke: customStroke,
			StrokeWidth:  1.5,
		})

	case ArrowCrowOne:
		for _, dist := range [2]float32{4.5, 8.5} {
			cx := tip.X - ux*dist
			cy := tip.Y - uy*dist
			*prims = append(*prims, Primitive{
				Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: cx + px*5, Y: cy + py*5, X2: cx - px*5, Y2: cy - py*5,
				Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.5,
			})
		}

	case ArrowCrowZeroOne:
		cx := tip.X - ux*4.5
		cy := tip.Y - uy*4.5
		*prims = append(*prims,
			Primitive{
				Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: cx + px*5, Y: cy + py*5, X2: cx - px*5, Y2: cy - py*5,
				Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.5,
			},
			Primitive{
				Kind: PrimCircle, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: tip.X - ux*11, Y: tip.Y - uy*11, Rx: 3.5, Ry: 3.5,
				Fill: RoleSurface, Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.5,
			},
		)

	case ArrowCrowMany, ArrowCrowZeroMany:
		bx := tip.X - ux*10
		by := tip.Y - uy*10
		*prims = append(*prims,
			Primitive{
				Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: bx, Y: by, X2: tip.X + px*5.5, Y2: tip.Y + py*5.5,
				Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.5,
			},
			Primitive{
				Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: bx, Y: by, X2: tip.X - px*5.5, Y2: tip.Y - py*5.5,
				Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.5,
			},
		)
		if arrow == ArrowCrowZeroMany {
			*prims = append(*prims, Primitive{
				Kind: PrimCircle, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: tip.X - ux*14, Y: tip.Y - uy*14, Rx: 3.5, Ry: 3.5,
				Fill: RoleSurface, Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.5,
			})
		} else {
			cx := tip.X - ux*10
			cy := tip.Y - uy*10
			*prims = append(*prims, Primitive{
				Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: cx + px*5, Y: cy + py*5, X2: cx - px*5, Y2: cy - py*5,
				Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.5,
			})
		}
	}
}

// emitNodeShape appends Craft-grade GPU vector primitives for a node container and its label.
func emitNodeShape(
	prims *[]Primitive,
	nodeIdx int,
	nodeID string,
	b Rect,
	shape NodeShape,
	label string,
	fontSize float32,
	bold bool,
	fillRole, strokeRole, textRole ColorRole,
	customFill, customStroke, customText string,
	m TextMeasurer,
) {
	emitNodeContainer(prims, nodeIdx, nodeID, b, shape, fillRole, strokeRole, customFill, customStroke)
	emitNodeLabel(prims, nodeIdx, nodeID, b, shape, label, fontSize, bold, textRole, customText, m)
}

// emitNodeContainer appends only Layer 3 geometric shape primitives for a node.
func emitNodeContainer(
	prims *[]Primitive,
	nodeIdx int,
	nodeID string,
	b Rect,
	shape NodeShape,
	fillRole, strokeRole ColorRole,
	customFill, customStroke string,
) {
	cx := b.X + b.W*0.5
	cy := b.Y + b.H*0.5
	sw := float32(1.4)

	switch shape {
	case ShapeStartDot:
		r := min32(b.W, b.H) * 0.5
		*prims = append(*prims, Primitive{
			Kind: PrimCircle, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			X: cx, Y: cy, Rx: r, Ry: r,
			Fill: RolePrimary, Stroke: RoleNone, CustomFill: customFill,
		})
		return

	case ShapeEndDot:
		r := min32(b.W, b.H) * 0.5
		*prims = append(*prims,
			Primitive{
				Kind: PrimCircle, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
				X: cx, Y: cy, Rx: r, Ry: r, DoubleRing: true,
				Fill: RoleSurface, Stroke: RolePrimary, StrokeWidth: 1.8,
			},
			Primitive{
				Kind: PrimCircle, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
				X: cx, Y: cy, Rx: r * 0.55, Ry: r * 0.55,
				Fill: RolePrimary, Stroke: RoleNone,
			},
		)
		return

	case ShapeBar:
		*prims = append(*prims, Primitive{
			Kind: PrimRect, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			X: b.X, Y: b.Y, W: b.W, H: b.H, Rx: 3, Ry: 3,
			Fill: RoleText, Stroke: RoleNone,
		})
		return

	case ShapeRounded:
		*prims = append(*prims, Primitive{
			Kind: PrimRect, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			X: b.X, Y: b.Y, W: b.W, H: b.H, Rx: 12, Ry: 12,
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeStadium:
		r := b.H * 0.5
		*prims = append(*prims, Primitive{
			Kind: PrimStadium, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			X: b.X, Y: b.Y, W: b.W, H: b.H, Rx: r, Ry: r,
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeSubroutine:
		*prims = append(*prims,
			Primitive{
				Kind: PrimRect, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
				X: b.X, Y: b.Y, W: b.W, H: b.H, Rx: 6, Ry: 6,
				Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
			},
			Primitive{
				Kind: PrimLine, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
				X: b.X + 8, Y: b.Y, X2: b.X + 8, Y2: b.Y + b.H,
				Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.2,
			},
			Primitive{
				Kind: PrimLine, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
				X: b.X + b.W - 8, Y: b.Y, X2: b.X + b.W - 8, Y2: b.Y + b.H,
				Stroke: strokeRole, CustomStroke: customStroke, StrokeWidth: 1.2,
			},
		)

	case ShapeCylinder:
		capRy := min32(9, b.H*0.18)
		*prims = append(*prims, Primitive{
			Kind: PrimCylinder, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			X: b.X, Y: b.Y, W: b.W, H: b.H, Rx: b.W * 0.5, Ry: capRy,
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeCircle, ShapeDoubleCircle:
		*prims = append(*prims, Primitive{
			Kind: PrimCircle, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			X: cx, Y: cy, Rx: b.W * 0.5, Ry: b.H * 0.5, DoubleRing: shape == ShapeDoubleCircle,
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeDiamond:
		*prims = append(*prims, Primitive{
			Kind: PrimPolygon, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			Points: []Point{
				{X: cx, Y: b.Y},
				{X: b.X + b.W, Y: cy},
				{X: cx, Y: b.Y + b.H},
				{X: b.X, Y: cy},
			},
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeHexagon:
		inset := min32(b.H*0.28, b.W*0.16)
		*prims = append(*prims, Primitive{
			Kind: PrimPolygon, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			Points: []Point{
				{X: b.X + inset, Y: b.Y},
				{X: b.X + b.W - inset, Y: b.Y},
				{X: b.X + b.W, Y: cy},
				{X: b.X + b.W - inset, Y: b.Y + b.H},
				{X: b.X + inset, Y: b.Y + b.H},
				{X: b.X, Y: cy},
			},
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeParallelogram:
		skew := min32(14, b.W*0.16)
		*prims = append(*prims, Primitive{
			Kind: PrimPolygon, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			Points: []Point{
				{X: b.X + skew, Y: b.Y},
				{X: b.X + b.W, Y: b.Y},
				{X: b.X + b.W - skew, Y: b.Y + b.H},
				{X: b.X, Y: b.Y + b.H},
			},
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeParallelogramAlt:
		skew := min32(14, b.W*0.16)
		*prims = append(*prims, Primitive{
			Kind: PrimPolygon, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			Points: []Point{
				{X: b.X, Y: b.Y},
				{X: b.X + b.W - skew, Y: b.Y},
				{X: b.X + b.W, Y: b.Y + b.H},
				{X: b.X + skew, Y: b.Y + b.H},
			},
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeTrapezoid:
		skew := min32(14, b.W*0.16)
		*prims = append(*prims, Primitive{
			Kind: PrimPolygon, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			Points: []Point{
				{X: b.X + skew, Y: b.Y},
				{X: b.X + b.W - skew, Y: b.Y},
				{X: b.X + b.W, Y: b.Y + b.H},
				{X: b.X, Y: b.Y + b.H},
			},
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeTrapezoidAlt:
		skew := min32(14, b.W*0.16)
		*prims = append(*prims, Primitive{
			Kind: PrimPolygon, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			Points: []Point{
				{X: b.X, Y: b.Y},
				{X: b.X + b.W, Y: b.Y},
				{X: b.X + b.W - skew, Y: b.Y + b.H},
				{X: b.X + skew, Y: b.Y + b.H},
			},
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeAsymmetric:
		notch := min32(12, b.W*0.14)
		*prims = append(*prims, Primitive{
			Kind: PrimPolygon, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			Points: []Point{
				{X: b.X, Y: b.Y},
				{X: b.X + b.W - notch, Y: b.Y},
				{X: b.X + b.W, Y: cy},
				{X: b.X + b.W - notch, Y: b.Y + b.H},
				{X: b.X, Y: b.Y + b.H},
				{X: b.X + notch*0.7, Y: cy},
			},
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})

	case ShapeNote:
		fold := float32(10)
		*prims = append(*prims,
			Primitive{
				Kind: PrimPolygon, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
				Points: []Point{
					{X: b.X, Y: b.Y},
					{X: b.X + b.W - fold, Y: b.Y},
					{X: b.X + b.W, Y: b.Y + fold},
					{X: b.X + b.W, Y: b.Y + b.H},
					{X: b.X, Y: b.Y + b.H},
				},
				Fill: RoleNoteFill, Stroke: RoleNoteBorder, StrokeWidth: 1.2,
			},
			Primitive{
				Kind: PrimPolyline, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
				Points: []Point{
					{X: b.X + b.W - fold, Y: b.Y},
					{X: b.X + b.W - fold, Y: b.Y + fold},
					{X: b.X + b.W, Y: b.Y + fold},
				},
				Fill: RoleNone, Stroke: RoleNoteBorder, StrokeWidth: 1.1,
			},
		)

	default: // ShapeRect
		*prims = append(*prims, Primitive{
			Kind: PrimRect, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: nodeID,
			X: b.X, Y: b.Y, W: b.W, H: b.H, Rx: 8, Ry: 8,
			Fill: fillRole, Stroke: strokeRole, CustomFill: customFill, CustomStroke: customStroke, StrokeWidth: sw,
		})
	}
}

// emitNodeLabel appends only Layer 4 text primitive for a node.
func emitNodeLabel(
	prims *[]Primitive,
	nodeIdx int,
	nodeID string,
	b Rect,
	shape NodeShape,
	label string,
	fontSize float32,
	bold bool,
	textRole ColorRole,
	customText string,
	m TextMeasurer,
) {
	if label == "" || shape == ShapeStartDot || shape == ShapeEndDot || shape == ShapeBar {
		return
	}
	cx := b.X + b.W*0.5
	cy := b.Y + b.H*0.5
	lines, _, _, lh := MeasureMultiline(label, fontSize, bold, m)
	textY := cy
	if shape == ShapeCylinder {
		textY = cy + min32(5, b.H*0.09)
	}
	*prims = append(*prims, Primitive{
		Kind:       PrimText,
		Layer:      4,
		NodeIndex:  nodeIdx,
		EdgeIndex:  -1,
		NodeID:     nodeID,
		X:          cx,
		Y:          textY,
		Text:       label,
		Lines:      lines,
		FontSize:   fontSize,
		LineHeight: lh,
		Bold:       bold,
		Align:      AlignCenter,
		Baseline:   BaselineMiddle,
		Fill:       textRole,
		CustomText: customText,
	})
}

// emitEdgeLabel emits a Craft-style paper-cutout pill label centered at pt.
func emitEdgeLabel(prims *[]Primitive, labels *[]Label, pt Point, text string, fontSize float32, edgeIdx int, m TextMeasurer) {
	if text == "" {
		return
	}
	lines, tw, th, lh := MeasureMultiline(text, fontSize, false, m)
	padX := float32(7)
	padY := float32(3)
	bw := tw + padX*2
	bh := th + padY*2
	bx := pt.X - bw*0.5
	by := pt.Y - bh*0.5

	*prims = append(*prims,
		Primitive{
			Kind:      PrimRect,
			Layer:     4,
			NodeIndex: -1,
			EdgeIndex: edgeIdx,
			X:         bx,
			Y:         by,
			W:         bw,
			H:         bh,
			Rx:        5,
			Ry:        5,
			Fill:      RoleCanvas,
			Stroke:    RoleNone,
		},
		Primitive{
			Kind:       PrimText,
			Layer:      4,
			NodeIndex:  -1,
			EdgeIndex:  edgeIdx,
			X:          pt.X,
			Y:          pt.Y,
			Text:       text,
			Lines:      lines,
			FontSize:   fontSize,
			LineHeight: lh,
			Align:      AlignCenter,
			Baseline:   BaselineMiddle,
			Fill:       RoleTextMuted,
		},
	)
	if labels != nil {
		*labels = append(*labels, Label{
			Text:     text,
			Bounds:   Rect{X: bx, Y: by, W: bw, H: bh},
			FontSize: fontSize,
			Role:     RoleTextMuted,
		})
	}
}

// evalCubic evaluates a single cubic Bezier segment at t in [0,1].
func evalCubic(p0, c1, c2, p3 Point, t float32) Point {
	u := 1 - t
	u2 := u * u
	t2 := t * t
	return Point{
		X: u2*u*p0.X + 3*u2*t*c1.X + 3*u*t2*c2.X + t2*t*p3.X,
		Y: u2*u*p0.Y + 3*u2*t*c1.Y + 3*u*t2*c2.Y + t2*t*p3.Y,
	}
}

// cubicEndTangent returns the unit vector pointing into p3 along the final cubic segment.
func cubicEndTangent(p0, c1, c2, p3 Point) (float32, float32) {
	dx := p3.X - c2.X
	dy := p3.Y - c2.Y
	if abs32(dx) < 1e-4 && abs32(dy) < 1e-4 {
		dx = p3.X - c1.X
		dy = p3.Y - c1.Y
	}
	if abs32(dx) < 1e-4 && abs32(dy) < 1e-4 {
		dx = p3.X - p0.X
		dy = p3.Y - p0.Y
	}
	return unitVec(dx, dy)
}

func unitVec(dx, dy float32) (float32, float32) {
	d := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	if d < 1e-6 {
		return 1, 0
	}
	return dx / d, dy / d
}

// sortPrimitivesByLayer performs an in-place stable sort by Primitive.Layer (0..4)
// using bucket counting (O(N), minimal overhead) so GPU painters render back-to-front.
func sortPrimitivesByLayer(prims []Primitive) {
	if len(prims) <= 1 {
		return
	}
	// Check if already sorted (fast path)
	sorted := true
	for i := 1; i < len(prims); i++ {
		if prims[i].Layer < prims[i-1].Layer {
			sorted = false
			break
		}
	}
	if sorted {
		return
	}
	// Stable insertion/bucket sort for 6 layers (-1..5)
	var counts [7]int
	for i := range prims {
		l := int(prims[i].Layer) + 1
		if l < 0 {
			l = 0
		} else if l > 6 {
			l = 6
		}
		counts[l]++
	}
	var offsets [7]int
	sum := 0
	for i := range counts {
		offsets[i] = sum
		sum += counts[i]
	}
	tmp := make([]Primitive, len(prims))
	for i := range prims {
		l := int(prims[i].Layer) + 1
		if l < 0 {
			l = 0
		} else if l > 6 {
			l = 6
		}
		tmp[offsets[l]] = prims[i]
		offsets[l]++
	}
	copy(prims, tmp)
}

// buildAdjacency populates SceneGraph.EdgeLinks using a single flat int slab
// (1 backing slice instead of 2*numNodes separate heap allocations).
func buildAdjacency(numNodes int, edges []Edge) []EdgeAdjacency {
	if numNodes == 0 {
		return nil
	}
	links := make([]EdgeAdjacency, numNodes)
	if len(edges) == 0 {
		for i := 0; i < numNodes; i++ {
			links[i].NodeIndex = i
		}
		return links
	}

	var degBuf [16]int
	var deg []int
	if numNodes <= len(degBuf) {
		deg = degBuf[:numNodes]
	} else {
		deg = make([]int, numNodes)
	}
	totalDeg := 0
	for i := range edges {
		u, v := edges[i].FromIndex, edges[i].ToIndex
		if u >= 0 && u < numNodes {
			deg[u]++
			totalDeg++
		}
		if v >= 0 && v < numNodes && v != u {
			deg[v]++
			totalDeg++
		}
	}
	slab := make([]int, 0, totalDeg*2)
	off := 0
	for i := 0; i < numNodes; i++ {
		d := deg[i]
		links[i] = EdgeAdjacency{
			NodeIndex:     i,
			EdgeIndices:   slab[off : off : off+d],
			NeighborNodes: slab[off+totalDeg : off+totalDeg : off+totalDeg+d],
		}
		off += d
	}
	for ei := range edges {
		u, v := edges[ei].FromIndex, edges[ei].ToIndex
		if u >= 0 && u < numNodes {
			links[u].EdgeIndices = append(links[u].EdgeIndices, ei)
			if v >= 0 && v < numNodes && v != u {
				links[u].NeighborNodes = appendUniqueInt(links[u].NeighborNodes, v)
			}
		}
		if v >= 0 && v < numNodes && v != u {
			links[v].EdgeIndices = append(links[v].EdgeIndices, ei)
			if u >= 0 && u < numNodes {
				links[v].NeighborNodes = appendUniqueInt(links[v].NeighborNodes, u)
			}
		}
	}
	return links
}

func appendUniqueInt(s []int, v int) []int {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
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

func clamp32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
