// Package mermaid implements AsterGraph, a zero-dependency pure Go standard library
// Mermaid parser, high-performance layout engine, immutable vector SceneGraph IR,
// and SVG exporter designed for direct GPU rendering and headless CLI/PDF export.
package mermaid

// DiagramKind identifies the Mermaid diagram family.
type DiagramKind uint8

const (
	DiagramUnknown DiagramKind = iota
	DiagramFlowchart
	DiagramSequence
	DiagramState
	DiagramPie
	DiagramGantt
	DiagramMindmap
	DiagramClass
	DiagramER
	DiagramTimeline
	DiagramXYChart
	DiagramQuadrant
	DiagramGitGraph
	DiagramSankey
	DiagramRadar
	DiagramTreemap
	DiagramJourney
	DiagramKanban
	DiagramBlock
	DiagramArchitecture
	DiagramPacket
	DiagramC4Context
	DiagramC4Container
	DiagramC4Component
	DiagramC4Dynamic
	DiagramRequirement
)

// String returns the canonical Mermaid diagram kind name.
func (k DiagramKind) String() string {
	switch k {
	case DiagramFlowchart:
		return "flowchart"
	case DiagramSequence:
		return "sequenceDiagram"
	case DiagramState:
		return "stateDiagram-v2"
	case DiagramPie:
		return "pie"
	case DiagramGantt:
		return "gantt"
	case DiagramMindmap:
		return "mindmap"
	case DiagramClass:
		return "classDiagram"
	case DiagramER:
		return "erDiagram"
	case DiagramTimeline:
		return "timeline"
	case DiagramXYChart:
		return "xychart-beta"
	case DiagramQuadrant:
		return "quadrantChart"
	case DiagramGitGraph:
		return "gitGraph"
	case DiagramSankey:
		return "sankey-beta"
	case DiagramRadar:
		return "radar-beta"
	case DiagramTreemap:
		return "treemap-beta"
	case DiagramJourney:
		return "journey"
	case DiagramKanban:
		return "kanban"
	case DiagramBlock:
		return "block-beta"
	case DiagramArchitecture:
		return "architecture-beta"
	case DiagramPacket:
		return "packet-beta"
	case DiagramC4Context:
		return "C4Context"
	case DiagramC4Container:
		return "C4Container"
	case DiagramC4Component:
		return "C4Component"
	case DiagramC4Dynamic:
		return "C4Dynamic"
	case DiagramRequirement:
		return "requirementDiagram"
	default:
		return "unknown"
	}
}

// TextMeasurer allows GUI renderers to inject exact font metrics while headless
// CLI, tests, and exporters fall back to CalibratedTextMeasure.
type TextMeasurer func(text string, fontSize float32, bold bool) (w, h float32)

// LayoutOptions controls diagram compilation, responsive layout sizing, and safety bounds.
type LayoutOptions struct {
	MaxWidth            float32      // Optional container width hint; 0 means natural width.
	ContainerWidth      float32      // Actual viewport/container width for AutoDirection (0 = unconstrained).
	AutoDirection       bool         // When true & ContainerWidth < DirectionBreakpoint, flip LR/RL -> TD.
	DirectionBreakpoint float32      // Width threshold below which AutoDirection flips horizontal layouts (default 540).
	Measure             TextMeasurer // Optional text measurer; nil falls back to CalibratedTextMeasure.
	MaxNodes            int          // Safety limit on nodes/entities (default 400).
	MaxEdges            int          // Safety limit on edges/messages (default 1200).
	MaxDepth            int          // Safety limit on subgraph/nesting depth (default 16).
	MaxSourceLen        int          // Safety limit on input Mermaid source bytes (default 50000).
	MaxOutputLen        int          // Safety limit on serialized SVG output bytes (default 4000000).
	Padding             float32      // Canvas outer padding in px (default 24).
	FontSize            float32      // Base label font size in px (default 13).
}

func (o LayoutOptions) normalized() LayoutOptions {
	if o.Measure == nil {
		o.Measure = CalibratedTextMeasure
	}
	if o.DirectionBreakpoint <= 0 {
		o.DirectionBreakpoint = 540
	}
	if o.MaxNodes <= 0 {
		o.MaxNodes = 400
	}
	if o.MaxEdges <= 0 {
		o.MaxEdges = 1200
	}
	if o.MaxDepth <= 0 {
		o.MaxDepth = 16
	}
	if o.MaxSourceLen <= 0 {
		o.MaxSourceLen = 50000
	}
	if o.MaxOutputLen <= 0 {
		o.MaxOutputLen = 4000000
	}
	if o.Padding <= 0 {
		o.Padding = 24
	}
	if o.FontSize <= 0 {
		o.FontSize = 13
	}
	return o
}

// ColorRole is a theme-independent semantic color slot so switching themes
// requires 0ms layout recomputation.
type ColorRole uint8

const (
	RoleSurface ColorRole = iota
	RoleCanvas
	RoleSubgraphFill
	RoleBorder
	RoleEdge
	RolePrimary
	RoleText
	RoleTextMuted
	RolePrimaryText
	RoleNone
	RoleNoteFill
	RoleNoteBorder
	RoleGridLine
	RoleSuccess
	RoleWarning
	RoleDanger
	RoleSeries0
	RoleSeries1
	RoleSeries2
	RoleSeries3
	RoleSeries4
	RoleSeries5
	RoleSeries6
	RoleSeries7
)

// SeriesRole returns the categorical lab palette ColorRole for index i (mod 8).
func SeriesRole(i int) ColorRole {
	if i < 0 {
		i = -i
	}
	return RoleSeries0 + ColorRole(i%8)
}

// Direction represents primary flow axis for flowcharts, state, class, and ER graphs.
type Direction uint8

const (
	DirTD Direction = iota // Top to Bottom (TD / TB)
	DirLR                  // Left to Right
	DirBT                  // Bottom to Top
	DirRL                  // Right to Left
)

// NodeShape defines geometric node container silhouettes.
type NodeShape uint8

const (
	ShapeRect          NodeShape = iota // [text] crisp rounded card (r=8)
	ShapeRounded                        // (text) softer rounded rect (r=12)
	ShapeStadium                        // ([text]) pill/capsule
	ShapeSubroutine                     // [[text]] double side bars
	ShapeCylinder                       // [(text)] database cylinder
	ShapeCircle                         // ((text)) circle
	ShapeDoubleCircle                   // (((text))) concentric double circle
	ShapeDiamond                        // {text} decision rhombus
	ShapeHexagon                        // {{text}} hexagon
	ShapeParallelogram                  // [/text/]
	ShapeParallelogramAlt               // [\text\]
	ShapeTrapezoid                      // [/text\]
	ShapeTrapezoidAlt                   // [\text/]
	ShapeAsymmetric                     // >text] flag/ribbon
	ShapeStartDot                       // [*] solid state start dot
	ShapeEndDot                         // [*] bull's-eye state end dot
	ShapeNote                           // folded-corner note
	ShapeActor                          // sequence actor stick figure
	ShapeBar                            // fork/join synchronization bar
)

// LineStyle controls connector stroke pattern and weight.
type LineStyle uint8

const (
	LineSolid  LineStyle = iota // 1.5px solid
	LineDashed                  // 1.5px dashed (5,4)
	LineThick                   // 2.5px solid
	LineDotted                  // 1.5px dotted (2,3)
	LineInvisible               // layout constraint only, not drawn
)

// ArrowType defines endpoint markers for edges and sequence messages.
type ArrowType uint8

const (
	ArrowNone          ArrowType = iota
	ArrowFilled                  // sleek 8x6 filled triangle
	ArrowOpen                    // sleek open chevron
	ArrowCircle                  // hollow/filled circle marker
	ArrowCross                   // X marker
	ArrowHollowTriangle          // UML inheritance / realization
	ArrowFilledDiamond           // UML composition
	ArrowHollowDiamond           // UML aggregation
	ArrowCrowOne                 // ER ||
	ArrowCrowZeroOne             // ER o|
	ArrowCrowMany                // ER }|
	ArrowCrowZeroMany            // ER o{
)

// TextAlign controls horizontal text alignment.
type TextAlign uint8

const (
	AlignLeft TextAlign = iota
	AlignCenter
	AlignRight
)

// TextBaseline controls vertical text positioning.
type TextBaseline uint8

const (
	BaselineMiddle TextBaseline = iota
	BaselineAlphabetic
	BaselineTop
)

// Point is a 2D coordinate in scene space (logical px, origin top-left).
type Point struct {
	X, Y float32
}

// Rect is an axis-aligned bounding box in scene space.
type Rect struct {
	X, Y, W, H float32
}

// Contains reports whether (px, py) lies inside the rectangle.
func (r Rect) Contains(px, py float32) bool {
	return px >= r.X && px <= r.X+r.W && py >= r.Y && py <= r.Y+r.H
}

// PrimitiveKind enumerates normalized GPU-ready vector drawing primitives.
type PrimitiveKind uint8

const (
	PrimRect PrimitiveKind = iota
	PrimPolygon
	PrimStadium
	PrimCylinder
	PrimCircle
	PrimArc
	PrimCubicBezier
	PrimPolyline
	PrimLine
	PrimText
	PrimGroup
)

// Primitive is a single immutable, theme-agnostic vector drawing command.
// GPU painters (AsterCore/vizui/mermaidview) and SVG exporters iterate
// SceneGraph.Primitives directly in slice order (pre-sorted by Layer).
type Primitive struct {
	// Pointer-bearing fields grouped at front so Go GC pointer bitmap is minimal.
	Points       []Point
	Lines        []string
	NodeID       string
	Text         string
	CustomFill   string // optional CSS hex from classDef/style (empty => use Fill role)
	CustomStroke string // optional CSS hex from classDef/style (empty => use Stroke role)
	CustomText   string // optional CSS hex from classDef/style (empty => use Text role)

	// Semantic ownership for interactive hover path highlighting (-1 if none).
	NodeIndex int
	EdgeIndex int

	// Geometry fields (used according to Kind):
	// PrimRect / PrimStadium / PrimCylinder / PrimGroup: X, Y, W, H, Rx, Ry
	// PrimCircle / PrimArc: X (cx), Y (cy), Rx (rx/r), Ry (ry/r), StartAngle, EndAngle, DoubleRing
	// PrimLine: X (x1), Y (y1), X2, Y2
	// PrimPolygon / PrimPolyline / PrimCubicBezier: Points (for Bezier: P0, C1, C2, P3, C4, C5, P6...)
	// PrimText: X, Y, Text, Lines, FontSize, LineHeight, Bold, Italic, Monospace, Align, Baseline
	X, Y         float32
	W, H         float32
	X2, Y2       float32
	Rx, Ry       float32
	StartAngle   float32 // radians, 0 = +X clockwise (SVG/screen coords)
	EndAngle     float32
	CornerRadius float32
	StrokeWidth  float32
	Opacity      float32 // 0 means 1.0 (opaque)
	FontSize     float32
	LineHeight   float32

	// Compact byte flags & enums (zero padding waste).
	Kind       PrimitiveKind
	Layer      int8 // z-order: 0=subgraph/frame, 1=grid/lifeline, 2=edge, 3=node, 4=label/text
	Fill       ColorRole
	Stroke     ColorRole
	LineStyle  LineStyle
	Align      TextAlign
	Baseline   TextBaseline
	DoubleRing bool
	Bold       bool
	Italic     bool
	Monospace  bool
}

// EffectiveOpacity returns Opacity if explicitly set in (0, 1], else 1.0.
func (p Primitive) EffectiveOpacity() float32 {
	if p.Opacity <= 0 || p.Opacity > 1 {
		return 1
	}
	return p.Opacity
}

// Node represents a semantic diagram node in the laid-out SceneGraph IR.
type Node struct {
	ID       string
	Label    string
	Shape    NodeShape
	Bounds   Rect
	Fill     ColorRole
	Stroke   ColorRole
	Subgraph string // owning subgraph ID, if any
}

// Edge represents a semantic connector in the laid-out SceneGraph IR.
type Edge struct {
	ID         string
	From       string
	To         string
	FromIndex  int
	ToIndex    int
	Label      string
	Style      LineStyle
	ArrowStart ArrowType
	ArrowEnd   ArrowType
	Points     []Point // polyline or cubic bezier control points
	IsBezier   bool
}

// Subgraph represents a logical grouping container (flowchart subgraph, sequence frame, composite state).
type Subgraph struct {
	ID       string
	Label    string
	ParentID string
	Bounds   Rect
	Depth    int
}

// Label represents a standalone or edge/title label in scene space.
type Label struct {
	Text     string
	Bounds   Rect
	FontSize float32
	Role     ColorRole
}

// NodeHitBox supports O(N) pointer hit-testing in GPU renderers.
type NodeHitBox struct {
	NodeIndex int
	ID        string
	Label     string
	Bounds    Rect
}

// EdgeAdjacency maps a node to its incident edges and adjacent nodes for
// instant hover path highlighting.
type EdgeAdjacency struct {
	NodeIndex     int
	EdgeIndices   []int
	NeighborNodes []int
}

// DiagSeverity classifies parser/layout diagnostics.
type DiagSeverity uint8

const (
	DiagInfo DiagSeverity = iota
	DiagWarning
	DiagError
)

// Diagnostic reports a line-numbered friendly message without panicking.
type Diagnostic struct {
	Line     int // 1-based line number (0 if global)
	Column   int // 1-based column number (0 if unknown)
	Severity DiagSeverity
	Message  string
}

// NodeLink stores a validated, safe clickable href attached to a node via `click`.
// Only http://, https://, mailto:, and tel: URIs are ever populated.
type NodeLink struct {
	NodeID  string
	URL     string
	Tooltip string
}

// SceneGraph is the immutable, zero-dependency layout output shared across
// AsterCore/vizui/mermaidview (GPU), SVG/PDF exporters, and CLI tools.
type SceneGraph struct {
	Kind               DiagramKind
	Title              string
	Width              float32
	Height             float32
	EffectiveDirection Direction
	AutoFlipped        bool
	Primitives         []Primitive
	Nodes              []Node
	Edges              []Edge
	Subgraphs          []Subgraph
	Labels             []Label
	NodeBounds         []NodeHitBox
	EdgeLinks          []EdgeAdjacency
	Links              []NodeLink
	Diagnostics        []Diagnostic
	Hash               uint64
	Degraded           bool
}

// Scene is an ergonomic alias for SceneGraph.
type Scene = SceneGraph

// HitTestNode returns the topmost NodeHitBox containing (x, y), or nil.
func (sg *SceneGraph) HitTestNode(x, y float32) *NodeHitBox {
	if sg == nil {
		return nil
	}
	for i := len(sg.NodeBounds) - 1; i >= 0; i-- {
		if sg.NodeBounds[i].Bounds.Contains(x, y) {
			return &sg.NodeBounds[i]
		}
	}
	return nil
}

// HasErrors reports whether any diagnostic has DiagError severity.
func (sg *SceneGraph) HasErrors() bool {
	if sg == nil {
		return false
	}
	for _, d := range sg.Diagnostics {
		if d.Severity == DiagError {
			return true
		}
	}
	return false
}
