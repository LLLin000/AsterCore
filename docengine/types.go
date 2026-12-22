package docengine

import (
	"fmt"
	"strings"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
)

// EngineVersion identifies the Stratum-2 materialization solver version stamped into CacheMeta.
const EngineVersion = "docengine/v2"

// NodeKind classifies every vertex in the unified reactive SciGraph v2 DAG.
type NodeKind string

const (
	NodeDocParam    NodeKind = "doc_param"
	NodeGroupTable  NodeKind = "group_table"
	NodeContainer   NodeKind = "container"
	NodeSolver      NodeKind = "solver"
	NodeVizState    NodeKind = "viz_state"
	NodeDerivedExpr NodeKind = "derived_expr"
	NodeDiagnostic  NodeKind = "diagnostic"
)

// SolverKind identifies deterministic scientific solvers dispatched inside NodeSolver vertices.
type SolverKind string

const (
	SolverSerialDilution SolverKind = "scimath.serial_dilution"
	SolverRatioPrep      SolverKind = "scimath.ratio_prep"
	SolverCellSeeding    SolverKind = "scimath.cell_seeding"
	SolverMastermix      SolverKind = "scimath.mastermix"
	SolverFormulaRows    SolverKind = "scimath.formula_rows"
	SolverStandardCurve  SolverKind = "analysis.standard_curve"
	SolverQCGate         SolverKind = "asterdoc.qc_gate"
	SolverWBMembrane     SolverKind = "asterdoc.wb_membrane"
)

// PinPolicy determines behavior when a rule or bulk mutation touches a pinned well.
type PinPolicy string

const (
	PolicySkipPinned    PinPolicy = "skip_pinned"
	PolicyAbortOnPinned PinPolicy = "abort_on_pinned"
	PolicyForceOverride PinPolicy = "force_override"
)

// DefaultPinPolicy implements Decision T2 (asymmetric pin protection by author):
// Agent mutations abort atomically on pinned wells; Human/System drags skip and preserve pins.
func DefaultPinPolicy(author string) PinPolicy {
	if strings.EqualFold(strings.TrimSpace(author), "agent") {
		return PolicyAbortOnPinned
	}
	return PolicySkipPinned
}

// Structured error types for deterministic conflict handling across UI, CLI, and Agent ACI.

type ErrRevConflict struct {
	ExpectRev uint64
	ActualRev uint64
}

func (e *ErrRevConflict) Error() string {
	return fmt.Sprintf("REV_CONFLICT: expected rev %d, current rev is %d", e.ExpectRev, e.ActualRev)
}

type ErrSealedDesign struct {
	Target string
}

func (e *ErrSealedDesign) Error() string {
	if e.Target != "" {
		return fmt.Sprintf("SEALED_DESIGN: Stratum-3 sealed document blocks edit to %s", e.Target)
	}
	return "SEALED_DESIGN: Stratum-3 sealed document blocks Stratum-1/2 edits"
}

type ErrPinnedWellConflict struct {
	PlateID string
	Wells   []string
	OpID    string
}

func (e *ErrPinnedWellConflict) Error() string {
	if e.OpID != "" {
		return fmt.Sprintf("PINNED_WELL_CONFLICT: plate %s op %s touches pinned wells [%s]", e.PlateID, e.OpID, strings.Join(e.Wells, ", "))
	}
	return fmt.Sprintf("PINNED_WELL_CONFLICT: plate %s touches pinned wells [%s]", e.PlateID, strings.Join(e.Wells, ", "))
}

type ErrScopeConflict struct {
	TargetID string
	Message  string
}

func (e *ErrScopeConflict) Error() string {
	return fmt.Sprintf("SCOPE_CONFLICT: %s: %s", e.TargetID, e.Message)
}

type ErrGraphCycle struct {
	Path []string
}

func (e *ErrGraphCycle) Error() string {
	return fmt.Sprintf("GRAPH_CYCLE: %s", strings.Join(e.Path, " -> "))
}

type ErrModeLabShield struct {
	Mode    string
	Command string
}

func (e *ErrModeLabShield) Error() string {
	return fmt.Sprintf("MODE_LAB_SHIELD: command %q is blocked in %q mode", e.Command, e.Mode)
}

// TxCommand is the single typed semantic command interface consumed by Human UI,
// DragSession, AsterViz ActionDecl, and Agent ACI.
type TxCommand interface {
	CommandName() string
	RequiresEditMode() bool
	TargetNodes() []string
}

// SetRuleParamCmd updates a Stratum-1 design parameter row inside a param_table@1 module.
type SetRuleParamCmd struct {
	ModuleID string
	Key      string
	Value    asterdoc.QuantityVal
}

func (c SetRuleParamCmd) CommandName() string    { return "set_rule_param" }
func (c SetRuleParamCmd) RequiresEditMode() bool { return true }
func (c SetRuleParamCmd) TargetNodes() []string  { return []string{paramNodeID(c.Key)} }

// ApplyPlateFillOpCmd adds or replaces a Stratum-1 FillOp rule on a plate@1 module.
type ApplyPlateFillOpCmd struct {
	PlateID   string
	Op        asterdoc.FillOp
	ReplaceID string
}

func (c ApplyPlateFillOpCmd) CommandName() string    { return "apply_plate_fill_op" }
func (c ApplyPlateFillOpCmd) RequiresEditMode() bool { return true }
func (c ApplyPlateFillOpCmd) TargetNodes() []string  { return []string{plateNodeID(c.PlateID)} }

// SetCellOverrideCmd sets (and optionally pins) a Stratum-2 manual exception on one well/layer.
type SetCellOverrideCmd struct {
	PlateID string
	Well    string
	Layer   string
	Value   string
	Pin     bool
	Reason  string
}

func (c SetCellOverrideCmd) CommandName() string    { return "set_cell_override" }
func (c SetCellOverrideCmd) RequiresEditMode() bool { return true }
func (c SetCellOverrideCmd) TargetNodes() []string  { return []string{plateNodeID(c.PlateID)} }

// UnpinOverrideCmd removes a Stratum-2 override/pin on one well/layer so Stratum-1 rule resumes.
type UnpinOverrideCmd struct {
	PlateID string
	Well    string
	Layer   string
}

func (c UnpinOverrideCmd) CommandName() string    { return "unpin_override" }
func (c UnpinOverrideCmd) RequiresEditMode() bool { return true }
func (c UnpinOverrideCmd) TargetNodes() []string  { return []string{plateNodeID(c.PlateID)} }

// RebindTargetScopeCmd rebinds a calculator's target_ref to a live container/group/fill_op scope.
type RebindTargetScopeCmd struct {
	CalcID              string
	Ref                 asterdoc.OperationTargetRef
	ClearExplicitVolume bool
}

func (c RebindTargetScopeCmd) CommandName() string    { return "rebind_target_scope" }
func (c RebindTargetScopeCmd) RequiresEditMode() bool { return true }
func (c RebindTargetScopeCmd) TargetNodes() []string  { return []string{calcNodeID(c.CalcID)} }

// RecordActualParamCmd records a Run-stage measured parameter into the Stratum-3 ExecutionLedger.
// It is the ONLY command allowed when Mode == "run" or the document is Stratum-3 sealed.
type RecordActualParamCmd struct {
	ModuleID string
	Key      string
	Actual   asterdoc.QuantityVal
}

func (c RecordActualParamCmd) CommandName() string    { return "record_actual_param" }
func (c RecordActualParamCmd) RequiresEditMode() bool { return false }
func (c RecordActualParamCmd) TargetNodes() []string  { return []string{paramNodeID(c.Key)} }

// UpdateModuleCmd applies a general module patch through docengine.ApplyTx,
// enforcing ExpectRev, SealedDesign, and ModeLabShield while re-materializing
// Stratum-1/2 plates and re-evaluating downstream DAG vertices.
type UpdateModuleCmd struct {
	ModuleID string
	Patch    map[string]any
}

func (c UpdateModuleCmd) CommandName() string    { return "update_module" }
func (c UpdateModuleCmd) RequiresEditMode() bool { return true }
func (c UpdateModuleCmd) TargetNodes() []string  { return []string{strings.TrimSpace(c.ModuleID)} }

// TogglePinnedWellsCmd toggles pinned state for the specified wells on a plate
// through docengine, updating BOTH PinnedWells and Overrides/provenance atomically.
type TogglePinnedWellsCmd struct {
	PlateID string
	Wells   []string
}

func (c TogglePinnedWellsCmd) CommandName() string    { return "toggle_pinned_wells" }
func (c TogglePinnedWellsCmd) RequiresEditMode() bool { return true }
func (c TogglePinnedWellsCmd) TargetNodes() []string  { return []string{plateNodeID(c.PlateID)} }

// TxRequest wraps an atomic batch of typed semantic commands with concurrency and pin controls.
type TxRequest struct {
	ExpectRev      uint64
	IdempotencyKey string
	Author         string // "human" | "agent" | "system"
	Mode           string // "design" | "run" | "review" | "notebook"
	DryRun         bool
	PinPolicy      PinPolicy
	Commands       []TxCommand
}

// TxResult reports the deterministic outcome of ApplyTx / Undo / Redo.
type TxResult struct {
	Rev           uint64
	Applied       bool
	DryRun        bool
	Source        string
	Snapshot      *EvalSnapshot
	SkippedPinned []string
	ConflictError error
}

// GraphNode is one immutable vertex in SciGraph v2.
type GraphNode struct {
	ID      string
	Kind    NodeKind
	Deps    []string
	Edges   []asterdoc.SciEdge
	ByteOff int
	Solver  SolverKind
	Locked  bool
}

// EvalSnapshot is an immutable, race-free read view served to UI, DragSession, Agent ACI, and AsterViz.
type EvalSnapshot struct {
	Rev         uint64
	SourceHash  string
	Ephemeral   bool
	Graph       *asterdoc.SciGraph
	Provenance  map[string]asterdoc.CellProvenance // key: "plateID:WELL:layer"
	SolverOuts  map[string]any                     // key: NodeID (e.g. "calc:dil-1")
	Derived     map[string]any                     // key: DerivedID
	Diagnostics []asterdoc.ScientificDiagnostic
	EvalTime    time.Duration
}

func paramNodeID(key string) string  { return "param:" + strings.TrimSpace(key) }
func groupNodeID(id string) string   { return "group:" + strings.TrimSpace(id) }
func plateNodeID(id string) string   { return "plate:" + strings.TrimSpace(id) }
func calcNodeID(id string) string    { return "calc:" + strings.TrimSpace(id) }
func diagNodeID(id string) string    { return "diag:" + strings.TrimSpace(id) }
func provKey(plateID, well, layer string) string {
	return strings.TrimSpace(plateID) + ":" + strings.ToUpper(strings.TrimSpace(well)) + ":" + strings.ToLower(strings.TrimSpace(layer))
}
