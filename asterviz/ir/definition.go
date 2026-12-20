package ir

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// PropSpec describes one typed, mutability-annotated property on a ComponentDef.
type PropSpec struct {
	Name        string     `json:"name" yaml:"name"`
	Label       string     `json:"label,omitempty" yaml:"label,omitempty"`
	Type        string     `json:"type" yaml:"type"` // string|number|bool|enum|quantity|json|string_list
	Unit        string     `json:"unit,omitempty" yaml:"unit,omitempty"`
	Default     any        `json:"default,omitempty" yaml:"default,omitempty"`
	Min         *float64   `json:"min,omitempty" yaml:"min,omitempty"`
	Max         *float64   `json:"max,omitempty" yaml:"max,omitempty"`
	Enum        []string   `json:"enum,omitempty" yaml:"enum,omitempty"`
	Required    bool       `json:"required,omitempty" yaml:"required,omitempty"`
	Mutability  Mutability `json:"mutability,omitempty" yaml:"mutability,omitempty"`
	Description string     `json:"description,omitempty" yaml:"description,omitempty"`
}

// SlotSpec declares a named structural composition slot inside a ComponentDef.
type SlotSpec struct {
	Name         string   `json:"name" yaml:"name"`
	Label        string   `json:"label,omitempty" yaml:"label,omitempty"`
	AllowedTiers []Tier   `json:"allowed_tiers,omitempty" yaml:"allowed_tiers,omitempty"`
	AllowedTypes []string `json:"allowed_types,omitempty" yaml:"allowed_types,omitempty"`
	MaxChildren  int      `json:"max_children,omitempty" yaml:"max_children,omitempty"`
	Required     bool     `json:"required,omitempty" yaml:"required,omitempty"`
}

// BindingSpec declares a typed reactive/data binding port on a ComponentDef.
type BindingSpec struct {
	Name             string `json:"name" yaml:"name"`
	Direction        string `json:"direction" yaml:"direction"` // in|out|inout
	Scope            string `json:"scope" yaml:"scope"`         // doc|state|derived|data
	Type             string `json:"type,omitempty" yaml:"type,omitempty"`
	Required         bool   `json:"required,omitempty" yaml:"required,omitempty"`
	ScientificLocked bool   `json:"scientific_locked,omitempty" yaml:"scientific_locked,omitempty"`
}

// ScientificConstraint declares an invariant that custom/generated wrappers cannot drop or weaken.
type ScientificConstraint struct {
	ID          string `json:"id" yaml:"id"`
	Field       string `json:"field,omitempty" yaml:"field,omitempty"`
	Rule        string `json:"rule" yaml:"rule"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	Severity    string `json:"severity" yaml:"severity"` // blocking|warning
}

// ComponentDef is the immutable/versioned definition of an L1, L2, or L3 component.
type ComponentDef struct {
	ID            string                        `json:"id" yaml:"id"`
	Version       int                           `json:"version" yaml:"version"`
	Origin        Origin                        `json:"origin" yaml:"origin"`
	Tier          Tier                          `json:"tier" yaml:"tier"`
	Category      string                        `json:"category,omitempty" yaml:"category,omitempty"`
	Title         string                        `json:"title" yaml:"title"`
	Subtitle      string                        `json:"subtitle,omitempty" yaml:"subtitle,omitempty"`
	Icon          string                        `json:"icon,omitempty" yaml:"icon,omitempty"`
	BaseL3Ref     string                        `json:"base_l3_ref,omitempty" yaml:"base_l3_ref,omitempty"`
	PropsSchema   []PropSpec                    `json:"props_schema,omitempty" yaml:"props_schema,omitempty"`
	Defaults      map[string]any                `json:"defaults,omitempty" yaml:"defaults,omitempty"`
	ExposedProps  []string                      `json:"exposed_props,omitempty" yaml:"exposed_props,omitempty"`
	Slots         []SlotSpec                    `json:"slots,omitempty" yaml:"slots,omitempty"`
	Bindings      []BindingSpec                 `json:"bindings,omitempty" yaml:"bindings,omitempty"`
	LockedFields  []string                      `json:"locked_fields,omitempty" yaml:"locked_fields,omitempty"`
	Constraints   []ScientificConstraint        `json:"constraints,omitempty" yaml:"constraints,omitempty"`
	TemplateNodes map[string]*ComponentInstance `json:"template_nodes,omitempty" yaml:"template_nodes,omitempty"`
	TemplateRoot  string                        `json:"template_root,omitempty" yaml:"template_root,omitempty"`
	Tags          []string                      `json:"tags,omitempty" yaml:"tags,omitempty"`
	Description   string                        `json:"description,omitempty" yaml:"description,omitempty"`
}

// LayoutOverride holds presentation-only placement/density overrides separated from scientific data.
type LayoutOverride struct {
	Density   DensityLevel   `json:"density,omitempty" yaml:"density,omitempty"`
	WidthMode string         `json:"width_mode,omitempty" yaml:"width_mode,omitempty"`
	ColSpan   int            `json:"col_span,omitempty" yaml:"col_span,omitempty"`
	Order     int            `json:"order,omitempty" yaml:"order,omitempty"`
	Collapsed bool           `json:"collapsed,omitempty" yaml:"collapsed,omitempty"`
	Hidden    bool           `json:"hidden,omitempty" yaml:"hidden,omitempty"`
	Extra     map[string]any `json:"extra,omitempty" yaml:"extra,omitempty"`
}

// ComponentInstance is one node inside a flat adjacency-list DocumentIR.
type ComponentInstance struct {
	ID           string              `json:"id" yaml:"id"`
	DefID        string              `json:"def_id" yaml:"def_id"`
	DefVersion   int                 `json:"def_version,omitempty" yaml:"def_version,omitempty"`
	Origin       Origin              `json:"origin,omitempty" yaml:"origin,omitempty"`
	Title        string              `json:"title,omitempty" yaml:"title,omitempty"`
	Props        map[string]any      `json:"props,omitempty" yaml:"props,omitempty"`
	Bindings     map[string]string   `json:"bindings,omitempty" yaml:"bindings,omitempty"`
	SlotChildren map[string][]string `json:"slot_children,omitempty" yaml:"slot_children,omitempty"`
	Layout       LayoutOverride      `json:"layout,omitempty" yaml:"layout,omitempty"`
	LocalState   map[string]any      `json:"local_state,omitempty" yaml:"local_state,omitempty"`
	UpdatedBy    string              `json:"updated_by,omitempty" yaml:"updated_by,omitempty"`
}

// StateDecl declares a typed reactive state variable in DocumentIR.
type StateDecl struct {
	ID        string   `json:"id" yaml:"id"`
	Label     string   `json:"label,omitempty" yaml:"label,omitempty"`
	Type      string   `json:"type" yaml:"type"` // number|quantity|bool|enum|selection|collection
	Value     any      `json:"value,omitempty" yaml:"value,omitempty"`
	Unit      string   `json:"unit,omitempty" yaml:"unit,omitempty"`
	Min       *float64 `json:"min,omitempty" yaml:"min,omitempty"`
	Max       *float64 `json:"max,omitempty" yaml:"max,omitempty"`
	Step      *float64 `json:"step,omitempty" yaml:"step,omitempty"`
	Options   []string `json:"options,omitempty" yaml:"options,omitempty"`
	Ephemeral bool     `json:"ephemeral,omitempty" yaml:"ephemeral,omitempty"`
}

// DerivedDecl declares a deterministic computed value derived from state, doc, or other derived IDs.
type DerivedDecl struct {
	ID        string   `json:"id" yaml:"id"`
	Label     string   `json:"label,omitempty" yaml:"label,omitempty"`
	Expr      string   `json:"expr" yaml:"expr"`
	Unit      string   `json:"unit,omitempty" yaml:"unit,omitempty"`
	DependsOn []string `json:"depends_on,omitempty" yaml:"depends_on,omitempty"`
}

// ActionDecl declares an abstract permission-gated command action bound to an AsterCmd command name.
type ActionDecl struct {
	ID         string         `json:"id" yaml:"id"`
	Label      string         `json:"label,omitempty" yaml:"label,omitempty"`
	Permission string         `json:"permission,omitempty" yaml:"permission,omitempty"`
	CmdName    string         `json:"cmd_name" yaml:"cmd_name"`
	Args       map[string]any `json:"args,omitempty" yaml:"args,omitempty"`
	Confirm    bool           `json:"confirm,omitempty" yaml:"confirm,omitempty"`
}

// DocumentIR is the canonical flat adjacency-list representation (A2UI v0.9 + json-render style).
type DocumentIR struct {
	SchemaVersion string                        `json:"schema_version" yaml:"schema_version"`
	ID            string                        `json:"id" yaml:"id"`
	Title         string                        `json:"title,omitempty" yaml:"title,omitempty"`
	Rev           uint64                        `json:"rev" yaml:"rev"`
	Root          string                        `json:"root" yaml:"root"`
	Nodes         map[string]*ComponentInstance `json:"nodes" yaml:"nodes"`
	StateDecls    []StateDecl                   `json:"state_decls,omitempty" yaml:"state_decls,omitempty"`
	DerivedDecls  []DerivedDecl                 `json:"derived_decls,omitempty" yaml:"derived_decls,omitempty"`
	Actions       []ActionDecl                  `json:"actions,omitempty" yaml:"actions,omitempty"`
	Metadata      map[string]any                `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

// Clone returns a deep copy of PropSpec.
func (p PropSpec) Clone() PropSpec {
	cp := p
	cp.Default = deepCopyAny(p.Default)
	cp.Min = copyFloatPtr(p.Min)
	cp.Max = copyFloatPtr(p.Max)
	if p.Enum != nil {
		cp.Enum = append([]string(nil), p.Enum...)
	}
	return cp
}

// Clone returns a deep copy of SlotSpec.
func (s SlotSpec) Clone() SlotSpec {
	cp := s
	if s.AllowedTiers != nil {
		cp.AllowedTiers = append([]Tier(nil), s.AllowedTiers...)
	}
	if s.AllowedTypes != nil {
		cp.AllowedTypes = append([]string(nil), s.AllowedTypes...)
	}
	return cp
}

// Clone returns a deep copy of ComponentDef.
func (d *ComponentDef) Clone() *ComponentDef {
	if d == nil {
		return nil
	}
	cp := *d
	if d.PropsSchema != nil {
		cp.PropsSchema = make([]PropSpec, len(d.PropsSchema))
		for i, ps := range d.PropsSchema {
			cp.PropsSchema[i] = ps.Clone()
		}
	}
	cp.Defaults = deepCopyMap(d.Defaults)
	if d.ExposedProps != nil {
		cp.ExposedProps = append([]string(nil), d.ExposedProps...)
	}
	if d.Slots != nil {
		cp.Slots = make([]SlotSpec, len(d.Slots))
		for i, sl := range d.Slots {
			cp.Slots[i] = sl.Clone()
		}
	}
	if d.Bindings != nil {
		cp.Bindings = append([]BindingSpec(nil), d.Bindings...)
	}
	if d.LockedFields != nil {
		cp.LockedFields = append([]string(nil), d.LockedFields...)
	}
	if d.Constraints != nil {
		cp.Constraints = append([]ScientificConstraint(nil), d.Constraints...)
	}
	if d.TemplateNodes != nil {
		cp.TemplateNodes = make(map[string]*ComponentInstance, len(d.TemplateNodes))
		for k, v := range d.TemplateNodes {
			cp.TemplateNodes[k] = v.Clone()
		}
	}
	if d.Tags != nil {
		cp.Tags = append([]string(nil), d.Tags...)
	}
	return &cp
}

// Clone returns a deep copy of LayoutOverride.
func (l LayoutOverride) Clone() LayoutOverride {
	cp := l
	cp.Extra = deepCopyMap(l.Extra)
	return cp
}

// Clone returns a deep copy of ComponentInstance.
func (n *ComponentInstance) Clone() *ComponentInstance {
	if n == nil {
		return nil
	}
	cp := *n
	cp.Props = deepCopyMap(n.Props)
	if n.Bindings != nil {
		cp.Bindings = make(map[string]string, len(n.Bindings))
		for k, v := range n.Bindings {
			cp.Bindings[k] = v
		}
	}
	if n.SlotChildren != nil {
		cp.SlotChildren = make(map[string][]string, len(n.SlotChildren))
		for k, v := range n.SlotChildren {
			cp.SlotChildren[k] = append([]string(nil), v...)
		}
	}
	cp.Layout = n.Layout.Clone()
	cp.LocalState = deepCopyMap(n.LocalState)
	return &cp
}

// Clone returns a deep copy of StateDecl.
func (s StateDecl) Clone() StateDecl {
	cp := s
	cp.Value = deepCopyAny(s.Value)
	cp.Min = copyFloatPtr(s.Min)
	cp.Max = copyFloatPtr(s.Max)
	cp.Step = copyFloatPtr(s.Step)
	if s.Options != nil {
		cp.Options = append([]string(nil), s.Options...)
	}
	return cp
}

// Clone returns a deep copy of DerivedDecl.
func (d DerivedDecl) Clone() DerivedDecl {
	cp := d
	if d.DependsOn != nil {
		cp.DependsOn = append([]string(nil), d.DependsOn...)
	}
	return cp
}

// Clone returns a deep copy of ActionDecl.
func (a ActionDecl) Clone() ActionDecl {
	cp := a
	cp.Args = deepCopyMap(a.Args)
	return cp
}

// Clone returns a deep copy of DocumentIR.
func (d *DocumentIR) Clone() *DocumentIR {
	if d == nil {
		return nil
	}
	cp := *d
	if d.Nodes != nil {
		cp.Nodes = make(map[string]*ComponentInstance, len(d.Nodes))
		for k, v := range d.Nodes {
			cp.Nodes[k] = v.Clone()
		}
	}
	if d.StateDecls != nil {
		cp.StateDecls = make([]StateDecl, len(d.StateDecls))
		for i, s := range d.StateDecls {
			cp.StateDecls[i] = s.Clone()
		}
	}
	if d.DerivedDecls != nil {
		cp.DerivedDecls = make([]DerivedDecl, len(d.DerivedDecls))
		for i, dd := range d.DerivedDecls {
			cp.DerivedDecls[i] = dd.Clone()
		}
	}
	if d.Actions != nil {
		cp.Actions = make([]ActionDecl, len(d.Actions))
		for i, a := range d.Actions {
			cp.Actions[i] = a.Clone()
		}
	}
	cp.Metadata = deepCopyMap(d.Metadata)
	return &cp
}

// CanonicalJSON serializes DocumentIR into deterministic sorted-key JSON with no HTML escaping.
func (d *DocumentIR) CanonicalJSON() ([]byte, error) {
	if d == nil {
		return nil, fmt.Errorf("document IR is nil")
	}
	return canonicalMarshal(d)
}

// CanonicalJSON serializes ComponentDef into deterministic sorted-key JSON with no HTML escaping.
func (d *ComponentDef) CanonicalJSON() ([]byte, error) {
	if d == nil {
		return nil, fmt.Errorf("component def is nil")
	}
	return canonicalMarshal(d)
}

// canonicalMarshal round-trips through encoding/json into generic values so that every
// object key (including nested maps and struct fields normalized to maps) is emitted in
// strict lexicographical order.
func canonicalMarshal(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&generic); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(generic); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func copyFloatPtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func deepCopyMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = deepCopyAny(v)
	}
	return out
}

func deepCopyAny(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return deepCopyMap(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = deepCopyAny(item)
		}
		return out
	case []string:
		return append([]string(nil), x...)
	case []float64:
		return append([]float64(nil), x...)
	case []int:
		return append([]int(nil), x...)
	default:
		return x
	}
}
