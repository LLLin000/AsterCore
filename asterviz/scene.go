package asterviz

import (
	"fmt"
	"math"
	"sort"
)

// Rect is a pure-Go 2D rectangle in DIP coordinates.
type Rect struct {
	X, Y, W, H float32
}

// Point is a pure-Go 2D coordinate in DIP space.
type Point struct {
	X, Y float32
}

// RoleWeight drives Editorial asymmetric composition (AV-02 / AV-03).
type RoleWeight string

const (
	RolePrimary    RoleWeight = "primary"
	RoleSecondary  RoleWeight = "secondary"
	RoleSupporting RoleWeight = "supporting"
	RoleContext    RoleWeight = "context"
)

// RoleScale returns the relative visual scale factor for a role weight.
// Primary objects are 1.25-1.7x larger than supporting/context objects.
func RoleScale(w RoleWeight) float32 {
	switch w {
	case RolePrimary:
		return 1.35
	case RoleSecondary:
		return 1.00
	case RoleSupporting:
		return 0.85
	case RoleContext:
		return 0.72
	default:
		return 1.00
	}
}

// NodeKind identifies the visual primitive represented by a SceneNode.
type NodeKind string

const (
	NodeVessel  NodeKind = "vessel"
	NodePipette NodeKind = "pipette"
	NodeReadout NodeKind = "readout"
	NodeChart   NodeKind = "chart"
)

// SceneNode describes a single BioArt or scientific object in a SceneSpec.
type SceneNode struct {
	ID           string
	Kind         NodeKind
	PartID       string
	Role         RoleWeight
	Label        string
	Sublabel     string
	ValueLabel   string
	FillFrac     float64
	BaseTierFrac float64
	Palette      ReagentPalette
	BasePalette  ReagentPalette
	Precision    PrecisionMode
	Draggable    bool
	DragParam    string
}

// TransferArc connects two BioArt anchors with an in-place volume annotation.
type TransferArc struct {
	ID         string
	FromNode   string
	FromAnchor string
	ToNode     string
	ToAnchor   string
	Label      string
	Progress   float64
	Color      Color
}

// Annotation is an in-place scientific label anchored to a SceneNode.
type Annotation struct {
	ID         string
	TargetNode string
	Anchor     string
	Text       string
	Priority   int
	Color      Color
	Rect       Rect
}

// CurvePoint represents a point on an analytical dilution/response curve.
type CurvePoint struct {
	X float64
	Y float64
}

// SceneSpec is the declarative, UI-framework-independent AsterViz scene graph.
type SceneSpec struct {
	ID          string
	Title       string
	Subtitle    string
	Precision   PrecisionMode
	Grammar     VisualGrammar
	Nodes       []SceneNode
	Transfers   []TransferArc
	Annotations []Annotation
	Curve       []CurvePoint
	TargetLine  *float64
	SummaryNote string
}

// SceneRuntime holds resolved layout geometry, anchor positions, and collision-free
// annotations for a SceneSpec within a given viewport Rect.
type SceneRuntime struct {
	Spec                SceneSpec
	Bounds              Rect
	Mobile              bool
	NodeBounds          map[string]Rect
	ResolvedAnnotations []Annotation
}

// BuildSceneRuntime lays out spec inside bounds using role-weight-driven Editorial
// composition and resolves annotation collisions.
func BuildSceneRuntime(spec SceneSpec, bounds Rect, mobile bool) *SceneRuntime {
	rt := &SceneRuntime{
		Spec:       spec,
		Bounds:     bounds,
		Mobile:     mobile,
		NodeBounds: make(map[string]Rect, len(spec.Nodes)),
	}
	rt.layoutNodes()
	rt.resolveAnnotations()
	return rt
}

func (rt *SceneRuntime) layoutNodes() {
	n := len(rt.Spec.Nodes)
	if n == 0 || rt.Bounds.W <= 0 || rt.Bounds.H <= 0 {
		return
	}

	// Reserve top strip for node titles and bottom strip for primary value readout.
	padX := float32(16)
	padTop := float32(28)
	padBottom := float32(36)
	availW := rt.Bounds.W - padX*2
	availH := rt.Bounds.H - padTop - padBottom
	if availW < 40 {
		availW = 40
	}
	if availH < 40 {
		availH = 40
	}

	// Compute weighted horizontal slots so Primary nodes command 1.25-1.7x area.
	weights := make([]float32, n)
	var totalW float32
	for i, node := range rt.Spec.Nodes {
		w := RoleScale(node.Role)
		weights[i] = w
		totalW += w
	}
	if totalW <= 0 {
		totalW = float32(n)
	}

	gap := float32(16)
	if rt.Mobile {
		gap = 8
	}
	usableW := availW - gap*float32(n-1)
	if usableW < 40 {
		usableW = availW
	}

	curX := rt.Bounds.X + padX
	for i, node := range rt.Spec.Nodes {
		slotW := usableW * (weights[i] / totalW)
		scaleRatio := RoleScale(node.Role) / RoleScale(RolePrimary)
		if scaleRatio > 1 {
			scaleRatio = 1
		}
		nodeH := availH * (0.72 + 0.28*scaleRatio)
		nodeW := slotW
		if nodeW > nodeH*1.05 {
			nodeW = nodeH * 1.05
		}
		nx := curX + (slotW-nodeW)*0.5
		ny := rt.Bounds.Y + padTop + (availH - nodeH)
		rt.NodeBounds[node.ID] = Rect{X: nx, Y: ny, W: nodeW, H: nodeH}
		curX += slotW + gap
	}
}

// ResolveAnchor computes a node's anchor point in viewport DIP space using the
// same FitContain 500x500 -> DIP transform as labsticker.
func (rt *SceneRuntime) ResolveAnchor(nodeID, anchor string) (Point, bool) {
	r, ok := rt.NodeBounds[nodeID]
	if !ok {
		return Point{}, false
	}
	var fillFrac float32
	var isPipette bool
	for _, n := range rt.Spec.Nodes {
		if n.ID == nodeID {
			fillFrac = float32(n.FillFrac)
			isPipette = n.Kind == NodePipette
			break
		}
	}
	if fillFrac < 0 {
		fillFrac = 0
	}
	if fillFrac > 1 {
		fillFrac = 1
	}

	side := r.W
	if r.H < side {
		side = r.H
	}
	if side <= 0 {
		side = 1
	}
	ox := r.X + (r.W-side)*0.5
	oy := r.Y + (r.H-side)*0.5
	scale := side / 500.0

	lx, ly := float32(250), float32(250)
	if isPipette {
		switch anchor {
		case AnchorMouth:
			lx, ly = 250, 42+(1-fillFrac)*28
		case AnchorSurface:
			lx, ly = 250, 459-(459-324)*(0.12+0.84*fillFrac)
		case AnchorBottom, AnchorTip:
			lx, ly = 250, 459
		case AnchorRightWall:
			lx, ly = 276, 180
		}
	} else {
		switch anchor {
		case AnchorMouth:
			lx, ly = 250, 128
		case AnchorSurface:
			lx, ly = 250, 398-(398-190)*fillFrac
		case AnchorBottom:
			lx, ly = 250, 404
		case AnchorRightWall:
			lx, ly = 324, 280
		case AnchorTip:
			lx, ly = 250, 406
		}
	}
	return Point{X: ox + lx*scale, Y: oy + ly*scale}, true
}

func (rt *SceneRuntime) resolveAnnotations() {
	if len(rt.Spec.Annotations) == 0 {
		return
	}
	sorted := make([]Annotation, len(rt.Spec.Annotations))
	copy(sorted, rt.Spec.Annotations)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Priority > sorted[j].Priority
	})

	placed := make([]Annotation, 0, len(sorted))
	for _, ann := range sorted {
		pt, ok := rt.ResolveAnchor(ann.TargetNode, ann.Anchor)
		if !ok {
			continue
		}
		estW := float32(len([]rune(ann.Text)))*7.2 + 16
		if estW < 48 {
			estW = 48
		}
		if estW > 180 {
			estW = 180
		}
		estH := float32(22)

		annBounds := Rect{
			X: rt.Bounds.X,
			Y: rt.Bounds.Y + 24,
			W: rt.Bounds.W,
			H: rt.Bounds.H - 58,
		}
		if annBounds.H < estH+8 {
			annBounds = rt.Bounds
		}

		cand := Rect{
			X: pt.X + 8,
			Y: pt.Y - estH*0.5,
			W: estW,
			H: estH,
		}
		if cand.X+cand.W > annBounds.X+annBounds.W-4 {
			cand.X = pt.X - estW - 18
		}
		if ann.Anchor == AnchorBottom {
			cand.X = pt.X - estW*0.5
			cand.Y = pt.Y + 6
		}
		cand = clampRectToBounds(cand, annBounds)

		// Nudge vertically if colliding with any already-placed annotation.
		for step := 0; step < 8; step++ {
			if !overlapsAny(cand, placed) {
				break
			}
			dir := float32(1)
			if step%2 == 1 {
				dir = -1
			}
			offset := float32((step/2)+1) * (estH + 4) * dir
			cand = clampRectToBounds(Rect{X: cand.X, Y: cand.Y + offset, W: cand.W, H: cand.H}, annBounds)
		}
		ann.Rect = cand
		placed = append(placed, ann)
	}
	rt.ResolvedAnnotations = placed
}

func overlapsAny(r Rect, list []Annotation) bool {
	for _, other := range list {
		if rectsOverlap(r, other.Rect) {
			return true
		}
	}
	return false
}

func rectsOverlap(a, b Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

// RectsOverlap reports whether two axis-aligned rectangles overlap with positive area.
func RectsOverlap(a, b Rect) bool { return rectsOverlap(a, b) }

func clampRectToBounds(r, b Rect) Rect {
	if r.W > b.W {
		r.W = b.W
	}
	if r.H > b.H {
		r.H = b.H
	}
	if r.X < b.X+4 {
		r.X = b.X + 4
	}
	if r.X+r.W > b.X+b.W-4 {
		r.X = b.X + b.W - 4 - r.W
	}
	if r.Y < b.Y+4 {
		r.Y = b.Y + 4
	}
	if r.Y+r.H > b.Y+b.H-4 {
		r.Y = b.Y + b.H - 4 - r.H
	}
	return r
}

// --- Safe Transaction FSM (AV-02) ---

// TxState represents the lifecycle of an interactive scientific parameter edit.
type TxState string

const (
	TxIdle       TxState = "idle"
	TxPreview    TxState = "preview"
	TxValidating TxState = "validating"
	TxCommitting TxState = "committing"
	TxCommitted  TxState = "committed"
	TxError      TxState = "error"
)

// Transaction guards saved experimental parameters from direct-manipulation mutations
// until explicit validation and user confirmation.
type Transaction[T any] struct {
	Saved      T
	Draft      T
	State      TxState
	Err        error
	ErrMessage string
}

// NewTransaction creates an Idle transaction initialized with saved.
func NewTransaction[T any](saved T) *Transaction[T] {
	return &Transaction[T]{
		Saved: saved,
		Draft: saved,
		State: TxIdle,
	}
}

// BeginPreview mutates Draft in Preview state without modifying Saved.
func (tx *Transaction[T]) BeginPreview(mutate func(*T)) {
	if mutate != nil {
		mutate(&tx.Draft)
	}
	tx.State = TxPreview
	tx.Err = nil
	tx.ErrMessage = ""
}

// Cancel discards Draft changes, restores Saved, and returns to Idle.
func (tx *Transaction[T]) Cancel() {
	tx.Draft = tx.Saved
	tx.State = TxIdle
	tx.Err = nil
	tx.ErrMessage = ""
}

// ValidateAndCommit transitions Preview -> Validating -> Committing -> Committed.
// On validation or commit failure, it transitions to Error while preserving Draft
// and leaving Saved untouched.
func (tx *Transaction[T]) ValidateAndCommit(validate func(T) error, commit func(T) error) bool {
	tx.State = TxValidating
	if validate != nil {
		if err := validate(tx.Draft); err != nil {
			tx.State = TxError
			tx.Err = err
			tx.ErrMessage = err.Error()
			return false
		}
	}
	tx.State = TxCommitting
	if commit != nil {
		if err := commit(tx.Draft); err != nil {
			tx.State = TxError
			tx.Err = err
			tx.ErrMessage = err.Error()
			return false
		}
	}
	tx.Saved = tx.Draft
	tx.State = TxCommitted
	tx.Err = nil
	tx.ErrMessage = ""
	return true
}

// StatusText returns a concise human-readable status for the transaction banner.
func (tx *Transaction[T]) StatusText() string {
	switch tx.State {
	case TxIdle:
		return "已同步计划参数 · 拖动或输入数值进入预览"
	case TxPreview:
		return "预览态 · 仅实时模拟，点击「应用到方案」确认写回"
	case TxValidating:
		return "校验中 · SciMath 量纲与边界检查"
	case TxCommitting:
		return "写回中 · 更新实验方案"
	case TxCommitted:
		return "已确认写回计划方案（不影响已锁定实测记录）"
	case TxError:
		return fmt.Sprintf("校验未通过（已保留草稿）：%s", tx.ErrMessage)
	default:
		return ""
	}
}

// Clamp01 clamps v to [0, 1].
func Clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
