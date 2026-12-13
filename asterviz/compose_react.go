package asterviz

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
)

// StateType identifies typed reactive state kinds (Phase 03 · React).
type StateType string

const (
	StateNumber     StateType = "number"
	StateQuantity   StateType = "quantity"
	StateBool       StateType = "bool"
	StateEnum       StateType = "enum"
	StateSelection  StateType = "selection"
	StateCollection StateType = "collection"
)

// StateDecl declares a typed reactive state variable in an InteractiveScene.
type StateDecl struct {
	ID        string    `json:"id" yaml:"id"`
	Label     string    `json:"label" yaml:"label"`
	Type      StateType `json:"type" yaml:"type"`
	Value     any       `json:"value" yaml:"value"`
	Unit      string    `json:"unit,omitempty" yaml:"unit,omitempty"`
	Min       float64   `json:"min,omitempty" yaml:"min,omitempty"`
	Max       float64   `json:"max,omitempty" yaml:"max,omitempty"`
	Step      float64   `json:"step,omitempty" yaml:"step,omitempty"`
	Options   []string  `json:"options,omitempty" yaml:"options,omitempty"`
	Items     []string  `json:"items,omitempty" yaml:"items,omitempty"`
	Ephemeral bool      `json:"ephemeral,omitempty" yaml:"ephemeral,omitempty"`
}

// ActionDecl defines a 0-LLM local interaction trigger on a component.
type ActionDecl struct {
	SetState string `json:"set_state,omitempty" yaml:"set_state,omitempty"`
	Value    string `json:"value,omitempty" yaml:"value,omitempty"`
}

// AbstractionLevel selects the visual abstraction independent of density and composition.
type AbstractionLevel string

const (
	AbstractionAbstract  AbstractionLevel = "abstract"
	AbstractionSchematic AbstractionLevel = "schematic"
	AbstractionPhysical  AbstractionLevel = "physical"
)

// CompositionRole selects the Layer 4 editorial / spatial composition role.
type CompositionRole string

const (
	CompInline        CompositionRole = "inline"
	CompAside         CompositionRole = "aside"
	CompFigure        CompositionRole = "figure"
	CompSeries        CompositionRole = "series"
	CompMargin        CompositionRole = "margin"
	CompAlignedPanels CompositionRole = "aligned_panels"
)

// WidthMode controls intrinsic sizing vs fill/span behavior.
type WidthMode string

const (
	WidthIntrinsic WidthMode = "intrinsic"
	WidthFill      WidthMode = "fill"
	WidthSpan      WidthMode = "span"
)

// ComponentDecl defines a flat adjacency-list visual/layout/interactive node (Phase 02 · Compose).
type ComponentDecl struct {
	ID          string            `json:"id,omitempty" yaml:"id,omitempty"`
	Type        string            `json:"type" yaml:"type"`
	Relation    string            `json:"relation,omitempty" yaml:"relation,omitempty"` // sequence|parallel|association|alignment
	Role        string            `json:"role,omitempty" yaml:"role,omitempty"`         // primary|secondary|supporting|detail
	Density     DensityLevel      `json:"density,omitempty" yaml:"density,omitempty"`
	Abstraction AbstractionLevel  `json:"abstraction,omitempty" yaml:"abstraction,omitempty"`
	Composition CompositionRole   `json:"composition,omitempty" yaml:"composition,omitempty"`
	WidthMode   WidthMode         `json:"width_mode,omitempty" yaml:"width_mode,omitempty"`
	MaxWidth    float32           `json:"max_width,omitempty" yaml:"max_width,omitempty"`
	Columns     int               `json:"columns,omitempty" yaml:"columns,omitempty"`
	Label       string            `json:"label,omitempty" yaml:"label,omitempty"`
	Kicker      string            `json:"kicker,omitempty" yaml:"kicker,omitempty"`
	Caption     string            `json:"caption,omitempty" yaml:"caption,omitempty"`
	ScaleMode   string            `json:"scale_mode,omitempty" yaml:"scale_mode,omitempty"` // order|proportional
	DataRef     string            `json:"data_ref,omitempty" yaml:"data_ref,omitempty"`
	PartID      string            `json:"part_id,omitempty" yaml:"part_id,omitempty"`
	Children    []string          `json:"children,omitempty" yaml:"children,omitempty"`
	From        string            `json:"from,omitempty" yaml:"from,omitempty"`
	As          string            `json:"as,omitempty" yaml:"as,omitempty"`
	Layout      string            `json:"layout,omitempty" yaml:"layout,omitempty"`
	Template    *ComponentDecl    `json:"template,omitempty" yaml:"template,omitempty"`
	Bindings    map[string]string `json:"bindings,omitempty" yaml:"bindings,omitempty"`
	Props       map[string]any    `json:"props,omitempty" yaml:"props,omitempty"`
	OnClick     *ActionDecl       `json:"on_click,omitempty" yaml:"on_click,omitempty"`
}

// EvaluateTypedState converts a StateDecl into a scimath.Quantity (for numeric/quantity/bool/numeric-enum),
// a bool map entry, or a string value.
func normalizeStateValue(decl StateDecl, raw any) (any, error) {
	switch decl.Type {
	case StateNumber, StateQuantity:
		v, ok := toFloat64(raw)
		if !ok {
			return nil, fmt.Errorf("state %q expects numeric value, got %T", decl.ID, raw)
		}
		if decl.Max != 0 && v > decl.Max {
			v = decl.Max
		}
		if decl.Min != 0 && v < decl.Min {
			v = decl.Min
		}
		return v, nil
	case StateBool:
		b, ok := raw.(bool)
		if !ok {
			if s, sok := raw.(string); sok {
				switch strings.ToLower(strings.TrimSpace(s)) {
				case "true", "1", "yes":
					return true, nil
				case "false", "0", "no":
					return false, nil
				}
			}
			return nil, fmt.Errorf("state %q expects bool value, got %T", decl.ID, raw)
		}
		return b, nil
	case StateEnum:
		str := fmt.Sprint(raw)
		if len(decl.Options) > 0 {
			valid := false
			for _, opt := range decl.Options {
				if opt == str {
					valid = true
					break
				}
			}
			if !valid {
				return nil, fmt.Errorf("state %q value %q not in options %v", decl.ID, str, decl.Options)
			}
		}
		return str, nil
	case StateSelection:
		return fmt.Sprint(raw), nil
	case StateCollection:
		switch v := raw.(type) {
		case []string:
			return append([]string(nil), v...), nil
		case []any:
			out := make([]string, 0, len(v))
			for _, item := range v {
				out = append(out, fmt.Sprint(item))
			}
			return out, nil
		default:
			return nil, fmt.Errorf("state %q expects string slice, got %T", decl.ID, raw)
		}
	default:
		return raw, nil
	}
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

// evalTernaryDerived evaluates "cond ? trueExpr : falseExpr" using scimath and bool states.
func evalTernaryDerived(expr string, vars map[string]scimath.Quantity, bools map[string]bool) (scimath.Quantity, bool, error) {
	qIdx := strings.Index(expr, "?")
	cIdx := strings.LastIndex(expr, ":")
	if qIdx <= 0 || cIdx <= qIdx {
		return scimath.Quantity{}, false, nil
	}
	condRaw := strings.TrimSpace(expr[:qIdx])
	trueExpr := strings.TrimSpace(expr[qIdx+1 : cIdx])
	falseExpr := strings.TrimSpace(expr[cIdx+1:])

	var cond bool
	if b, ok := bools[condRaw]; ok {
		cond = b
	} else if strings.HasPrefix(condRaw, "!") {
		if b, ok := bools[strings.TrimSpace(strings.TrimPrefix(condRaw, "!"))]; ok {
			cond = !b
		} else {
			return scimath.Quantity{}, true, fmt.Errorf("unknown bool state %q", condRaw)
		}
	} else {
		p, err := scimath.EvalConstraint(condRaw, vars)
		if err != nil {
			return scimath.Quantity{}, true, err
		}
		cond = p
	}
	chosen := falseExpr
	if cond {
		chosen = trueExpr
	}
	q, err := scimath.EvalQuantity(chosen, vars)
	return q, true, err
}

func evalSeqDerived(d DerivedDecl, vars map[string]scimath.Quantity) ([]string, error) {
	countExpr := strings.TrimSpace(d.CountExpr)
	if countExpr == "" {
		countExpr = strings.TrimSpace(d.Expr)
	}
	countExpr = strings.TrimPrefix(countExpr, "$state.")
	countExpr = strings.TrimPrefix(countExpr, "$derived.")
	q, err := scimath.EvalQuantity(countExpr, vars)
	if err != nil {
		return nil, err
	}
	n := int(q.Base + 0.5)
	if n < 0 {
		n = 0
	}
	if n > 256 {
		n = 256
	}
	prefix := d.Prefix
	if prefix == "" {
		prefix = "S"
	}
	items := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		items = append(items, fmt.Sprintf("%s%02d", prefix, i))
	}
	return items, nil
}
