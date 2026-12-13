package asterviz

// ProjectionMode selects how a ScientificObject is projected into AsterViz (AV-04 / AV-05).
type ProjectionMode string

const (
	ModeInline   ProjectionMode = "inline"
	ModeTable    ProjectionMode = "table"
	ModeTransfer ProjectionMode = "transfer"
	ModeOperate  ProjectionMode = "operate"
)

// ProjectionContext carries rendering/presentation context without UI framework coupling.
type ProjectionContext struct {
	Mode         ProjectionMode
	Precision    PrecisionMode
	Dark         bool
	Mobile       bool
	ReduceMotion bool
}

// ScientificObject is an abstract reference to an AsterLab scientific entity (Calculator, Plate, etc.).
type ScientificObject struct {
	Kind    string
	ID      string
	Title   string
	Payload any
}

// ProjectionProvider builds a declarative SceneSpec from a ScientificObject (AV-04).
// Implementations must remain pure Go without UI framework dependencies.
type ProjectionProvider interface {
	SupportedModes() []ProjectionMode
	BuildScene(ctx ProjectionContext, obj ScientificObject) (SceneSpec, error)
}
