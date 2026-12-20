package ir

import (
	"regexp"
	"strings"
)

// SchemaVersionV1 is the canonical schema version for DocumentIR.
const SchemaVersionV1 = "asterviz.ir/v1"

// Hard structural caps protecting runtime and LLM patching from unbounded growth or DoS.
const (
	MaxNodes        = 64
	MaxDepth        = 12
	MaxPatchOps     = 128
	MaxSlotsPerNode = 16
)

// safeIDRegexp matches valid IR identifiers (document, node, def, state, derived, action, slot).
var safeIDRegexp = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._-]{0,63}$`)

// IsValidID reports whether id conforms to the safe identifier grammar.
func IsValidID(id string) bool {
	return safeIDRegexp.MatchString(id)
}

// Origin classifies who owns a ComponentDef or ComponentInstance.
type Origin string

const (
	OriginBuiltin   Origin = "builtin"
	OriginCustom    Origin = "custom"
	OriginGenerated Origin = "generated"
)

// Valid reports whether o is a canonical Origin.
func (o Origin) Valid() bool {
	switch o {
	case OriginBuiltin, OriginCustom, OriginGenerated:
		return true
	default:
		return false
	}
}

// Tier classifies a component's abstraction layer in the unified registry.
type Tier string

const (
	TierL1 Tier = "L1"
	TierL2 Tier = "L2"
	TierL3 Tier = "L3"
)

// Valid reports whether t is a canonical Tier.
func (t Tier) Valid() bool {
	switch t {
	case TierL1, TierL2, TierL3:
		return true
	default:
		return false
	}
}

// Mutability declares what kind of UI/AI patch may modify a prop or field.
type Mutability string

const (
	MutabilityScientificLocked     Mutability = "scientific_locked"
	MutabilityParamEditable        Mutability = "param_editable"
	MutabilityPresentationEditable Mutability = "presentation_editable"
	MutabilityStructureEditable    Mutability = "structure_editable"
)

// Valid reports whether m is a canonical Mutability class.
func (m Mutability) Valid() bool {
	switch m {
	case MutabilityScientificLocked, MutabilityParamEditable, MutabilityPresentationEditable, MutabilityStructureEditable:
		return true
	default:
		return false
	}
}

// DensityLevel is the canonical semantic zoom / information density scale.
type DensityLevel string

const (
	DensityMicro   DensityLevel = "micro"
	DensityCompact DensityLevel = "compact"
	DensityBody    DensityLevel = "body"
	DensityOperate DensityLevel = "operate"
)

// Valid reports whether d is one of the 4 canonical DensityLevel values.
func (d DensityLevel) Valid() bool {
	switch d {
	case DensityMicro, DensityCompact, DensityBody, DensityOperate:
		return true
	default:
		return false
	}
}

// NormalizeDensity maps canonical and legacy density/size tokens to a canonical DensityLevel.
// Legacy aliases: inline->micro, small->compact, inspector->compact, medium->body, large->operate, full->operate.
func NormalizeDensity(raw string) DensityLevel {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "micro", "inline":
		return DensityMicro
	case "compact", "small", "inspector":
		return DensityCompact
	case "body", "medium":
		return DensityBody
	case "operate", "large", "full":
		return DensityOperate
	default:
		return DensityBody
	}
}

// Mode is the canonical authoring/execution surface mode.
type Mode string

const (
	ModeDesign   Mode = "design"
	ModeReading  Mode = "reading"
	ModeRun      Mode = "run"
	ModeReview   Mode = "review"
	ModeNotebook Mode = "notebook"
	ModeProtocol Mode = "protocol"
)

// Valid reports whether m is one of the 6 canonical Mode values.
func (m Mode) Valid() bool {
	switch m {
	case ModeDesign, ModeReading, ModeRun, ModeReview, ModeNotebook, ModeProtocol:
		return true
	default:
		return false
	}
}

// NormalizeMode maps canonical and legacy mode tokens to a canonical Mode.
// Legacy aliases: edit->design, lab->run.
func NormalizeMode(raw string) Mode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "design", "edit":
		return ModeDesign
	case "reading":
		return ModeReading
	case "run", "lab":
		return ModeRun
	case "review":
		return ModeReview
	case "notebook":
		return ModeNotebook
	case "protocol":
		return ModeProtocol
	default:
		return ModeDesign
	}
}

// PropType enumerates supported PropSpec schema types.
const (
	PropString     = "string"
	PropNumber     = "number"
	PropBool       = "bool"
	PropEnum       = "enum"
	PropQuantity   = "quantity"
	PropJSON       = "json"
	PropStringList = "string_list"
)

// Binding directions.
const (
	BindingIn    = "in"
	BindingOut   = "out"
	BindingInOut = "inout"
)

// Binding scopes.
const (
	ScopeDoc     = "doc"
	ScopeState   = "state"
	ScopeDerived = "derived"
	ScopeData    = "data"
)

// Constraint severities.
const (
	SeverityBlocking = "blocking"
	SeverityWarning  = "warning"
)

// State declaration types.
const (
	StateNumber     = "number"
	StateQuantity   = "quantity"
	StateBool       = "bool"
	StateEnum       = "enum"
	StateSelection  = "selection"
	StateCollection = "collection"
)

// Patch author roles.
const (
	AuthorHuman  = "human"
	AuthorAgent  = "agent"
	AuthorSystem = "system"
)
