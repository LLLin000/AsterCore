package asterviz

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/LLLin000/AsterCore/scimath"
)

// InputDecl declares a numeric input bound to expressions.
type InputDecl struct {
	ID    string  `json:"id" yaml:"id"`
	Label string  `json:"label" yaml:"label"`
	Value float64 `json:"value" yaml:"value"`
	Unit  string  `json:"unit,omitempty" yaml:"unit,omitempty"`
	Min   float64 `json:"min,omitempty" yaml:"min,omitempty"`
	Max   float64 `json:"max,omitempty" yaml:"max,omitempty"`
	Step  float64 `json:"step,omitempty" yaml:"step,omitempty"`
}

// DerivedDecl declares a computed quantity expression or generated sequence.
type DerivedDecl struct {
	ID          string `json:"id" yaml:"id"`
	Label       string `json:"label" yaml:"label"`
	Kind        string `json:"kind,omitempty" yaml:"kind,omitempty"` // "" | "seq"
	Expr        string `json:"expr,omitempty" yaml:"expr,omitempty"`
	Prefix      string `json:"prefix,omitempty" yaml:"prefix,omitempty"`
	CountExpr   string `json:"count,omitempty" yaml:"count,omitempty"`
	Unit        string `json:"unit,omitempty" yaml:"unit,omitempty"`
	DisplayUnit string `json:"display_unit,omitempty" yaml:"display_unit,omitempty"`
}

// ConstraintDecl declares a boolean constraint expression.
type ConstraintDecl struct {
	ID       string `json:"id" yaml:"id"`
	Label    string `json:"label" yaml:"label"`
	Expr     string `json:"expr" yaml:"expr"`
	Severity string `json:"severity,omitempty" yaml:"severity,omitempty"`
}

// DerivedResult is an evaluated DerivedDecl.
type DerivedResult struct {
	ID        string   `json:"id" yaml:"id"`
	Label     string   `json:"label" yaml:"label"`
	Kind      string   `json:"kind,omitempty" yaml:"kind,omitempty"`
	Value     float64  `json:"value"`
	Formatted string   `json:"formatted"`
	Items     []string `json:"items,omitempty" yaml:"items,omitempty"`
	Unit      string   `json:"unit,omitempty" yaml:"unit,omitempty"`
	Error     string   `json:"error,omitempty" yaml:"error,omitempty"`
}

// ConstraintResult is an evaluated ConstraintDecl.
type ConstraintResult struct {
	ID       string `json:"id" yaml:"id"`
	Label    string `json:"label" yaml:"label"`
	Passed   bool   `json:"passed" yaml:"passed"`
	Severity string `json:"severity,omitempty" yaml:"severity,omitempty"`
	Error    string `json:"error,omitempty" yaml:"error,omitempty"`
}

// InteractiveSceneSpec embeds the declarative payload plus interactive layers.
type InteractiveSceneSpec struct {
	DeclarativeScenePayload `json:",inline" yaml:",inline"`
	Groups                  []string         `json:"groups,omitempty" yaml:"groups,omitempty"`
	Inputs                  []InputDecl      `json:"inputs,omitempty" yaml:"inputs,omitempty"`
	State                   []StateDecl      `json:"state,omitempty" yaml:"state,omitempty"`
	Data                    map[string]any   `json:"data,omitempty" yaml:"data,omitempty"`
	Derived                 []DerivedDecl    `json:"derived,omitempty" yaml:"derived,omitempty"`
	Constraints             []ConstraintDecl `json:"constraints,omitempty" yaml:"constraints,omitempty"`
	Root                    string           `json:"root,omitempty" yaml:"root,omitempty"`
	Components              []ComponentDecl  `json:"components,omitempty" yaml:"components,omitempty"`
}

// InteractiveScene is the authoritative evaluated interactive scene.
type InteractiveScene struct {
	SceneID     string
	Revision    uint64
	Spec        InteractiveSceneSpec
	Inputs      map[string]InputDecl
	State       map[string]StateDecl
	Seqs        map[string][]string
	Derived     []DerivedResult
	Constraints []ConstraintResult
	Warnings    []string
	Nodes       []DeclarativeNode
	undoStack   [][]ComponentDecl
	redoStack   [][]ComponentDecl
}

func validateInteractivePayload(sceneID string, specJSON []byte, spec *InteractiveSceneSpec) error {
	if len(spec.Nodes) == 0 {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(specJSON, &raw); err != nil {
		return fmt.Errorf("invalid interactive scene json: %w", err)
	}
	bindIDs := map[string]bool{}
	for _, in := range spec.Inputs {
		bindIDs[in.ID] = true
	}
	for _, d := range spec.Derived {
		bindIDs[d.ID] = true
	}
	if rawNodes, ok := raw["nodes"]; ok {
		var nodes []map[string]json.RawMessage
		if err := json.Unmarshal(rawNodes, &nodes); err == nil {
			for i, n := range nodes {
				if b, ok := n["bind"]; ok {
					var bind string
					if json.Unmarshal(b, &bind) == nil && bind != "" && !isAllowedBindTarget(bind) {
						if !bindIDs[bind] {
							return fmt.Errorf("invalid binding at nodes[%d].bind: %q is not declared in inputs/derived or bind whitelist", i, bind)
						}
						// Declared in spec.Inputs/Derived: omit only from the temporary static
						// whitelist validation copy without rewriting to any fabricated target.
						delete(n, "bind")
					}
				}
			}
			if enc, err := json.Marshal(nodes); err == nil {
				raw["nodes"] = enc
			}
		}
	}
	for _, k := range []string{"groups", "inputs", "state", "data", "derived", "constraints", "root", "components", "engine", "scene_id", "warnings", "revision", "size"} {
		delete(raw, k)
	}
	if _, ok := raw["id"]; !ok && sceneID != "" {
		enc, _ := json.Marshal(sceneID)
		raw["id"] = enc
	}
	if _, ok := raw["title"]; !ok && spec.Title != "" {
		enc, _ := json.Marshal(spec.Title)
		raw["title"] = enc
	}
	filtered, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	if _, err := ParseDeclarativeSceneStrict(filtered); err != nil {
		return err
	}
	return nil
}

// ComposeInteractiveScene unmarshals, validates and evaluates an interactive scene.
func ComposeInteractiveScene(sceneID string, specJSON []byte) (*InteractiveScene, error) {
	var spec InteractiveSceneSpec
	if err := json.Unmarshal(specJSON, &spec); err != nil {
		return nil, fmt.Errorf("invalid interactive scene json: %w", err)
	}
	if spec.ID == "" {
		spec.ID = sceneID
	}
	if sceneID == "" {
		sceneID = spec.ID
	}
	if strings.TrimSpace(spec.Title) == "" {
		spec.Title = sceneID
	}
	if err := validateInteractivePayload(sceneID, specJSON, &spec); err != nil {
		return nil, err
	}
	spec.WidgetSize = NormalizeWidgetSize(spec.WidgetSize)
	s := &InteractiveScene{SceneID: sceneID, Revision: 1, Spec: spec}
	if err := s.evaluate(); err != nil {
		return nil, err
	}
	return s, nil
}
func formattedValue(q scimath.Quantity, unit string) (float64, string, error) {
	if unit != "" {
		f, err := q.Format(unit)
		if err != nil {
			return 0, "", err
		}
		fields := strings.Fields(f)
		var v float64
		if len(fields) != 0 {
			v, _ = strconv.ParseFloat(fields[0], 64)
		}
		return v, f, nil
	}
	if q.DisplayUnit != "" {
		f, err := q.Format(q.DisplayUnit)
		if err == nil {
			return q.Base, f, nil
		}
	}
	return q.Base, scimath.FormatNumber(q.Base), nil
}

func (s *InteractiveScene) evaluate() error {
	vars := map[string]scimath.Quantity{}
	bools := map[string]bool{}
	s.Inputs = map[string]InputDecl{}
	s.State = map[string]StateDecl{}
	s.Seqs = map[string][]string{}

	for _, in := range s.Spec.Inputs {
		if !safeIDRegexp.MatchString(in.ID) {
			return fmt.Errorf("invalid input id %q", in.ID)
		}
		if _, dup := s.Inputs[in.ID]; dup {
			return fmt.Errorf("duplicate input id %q", in.ID)
		}
		q, err := scimath.NewQuantity(in.Value, in.Unit)
		if err != nil {
			return fmt.Errorf("input %s: %w", in.ID, err)
		}
		vars[in.ID] = q
		s.Inputs[in.ID] = in
	}

	for i, st := range s.Spec.State {
		if !safeIDRegexp.MatchString(st.ID) {
			return fmt.Errorf("invalid state id %q", st.ID)
		}
		if _, dup := s.State[st.ID]; dup {
			return fmt.Errorf("duplicate state id %q", st.ID)
		}
		norm, err := normalizeStateValue(st, st.Value)
		if err != nil {
			return err
		}
		st.Value = norm
		s.Spec.State[i].Value = norm
		s.State[st.ID] = st
		switch st.Type {
		case StateNumber, StateQuantity:
			if v, ok := toFloat64(norm); ok {
				if q, err := scimath.NewQuantity(v, st.Unit); err == nil {
					vars[st.ID] = q
				}
			}
		case StateBool:
			if b, ok := norm.(bool); ok {
				bools[st.ID] = b
				if b {
					vars[st.ID], _ = scimath.NewQuantity(1, "")
				} else {
					vars[st.ID], _ = scimath.NewQuantity(0, "")
				}
			}
		case StateEnum:
			if v, ok := toFloat64(norm); ok {
				if q, err := scimath.NewQuantity(v, st.Unit); err == nil {
					vars[st.ID] = q
				}
			}
		case StateCollection:
			if items, ok := norm.([]string); ok {
				s.Seqs[st.ID] = items
				vars[st.ID], _ = scimath.NewQuantity(float64(len(items)), "")
			}
		}
	}

	s.Derived = []DerivedResult{}
	derivedByID := map[string]DerivedResult{}
	for i := range s.Spec.Derived {
		if s.Spec.Derived[i].Unit == "" && s.Spec.Derived[i].DisplayUnit != "" {
			s.Spec.Derived[i].Unit = s.Spec.Derived[i].DisplayUnit
		}
	}
	for _, d := range s.Spec.Derived {
		if !safeIDRegexp.MatchString(d.ID) {
			return fmt.Errorf("invalid derived id %q", d.ID)
		}
		if strings.EqualFold(d.Kind, "seq") {
			items, err := evalSeqDerived(d, vars)
			if err != nil {
				return fmt.Errorf("derived seq %s: %w", d.ID, err)
			}
			s.Seqs[d.ID] = items
			res := DerivedResult{
				ID:        d.ID,
				Label:     d.Label,
				Kind:      "seq",
				Value:     float64(len(items)),
				Formatted: fmt.Sprintf("%d", len(items)),
				Items:     items,
			}
			s.Derived = append(s.Derived, res)
			derivedByID[d.ID] = res
			vars[d.ID], _ = scimath.NewQuantity(float64(len(items)), "")
			continue
		}

		q, usedTernary, err := evalTernaryDerived(d.Expr, vars, bools)
		if !usedTernary {
			q, err = scimath.EvalQuantity(d.Expr, vars)
		}
		if err != nil {
			return fmt.Errorf("derived %s: %w", d.ID, err)
		}
		v, f, err := formattedValue(q, d.Unit)
		if err != nil {
			return fmt.Errorf("derived %s: %w", d.ID, err)
		}
		res := DerivedResult{ID: d.ID, Label: d.Label, Value: v, Formatted: f, Unit: d.Unit}
		s.Derived = append(s.Derived, res)
		derivedByID[d.ID] = res
		vars[d.ID] = q
	}
	s.Constraints = []ConstraintResult{}
	s.Warnings = []string{}
	for _, c := range s.Spec.Constraints {
		if !safeIDRegexp.MatchString(c.ID) {
			return fmt.Errorf("invalid constraint id %q", c.ID)
		}
		passed, err := scimath.EvalConstraint(c.Expr, vars)
		if err != nil {
			return fmt.Errorf("constraint %s: %w", c.ID, err)
		}
		sev := c.Severity
		if sev == "" {
			sev = "warning"
		}
		s.Constraints = append(s.Constraints, ConstraintResult{ID: c.ID, Label: c.Label, Passed: passed, Severity: sev})
		if !passed {
			s.Warnings = append(s.Warnings, fmt.Sprintf("constraint %s failed: %s", c.ID, c.Label))
		}
	}
	s.Nodes = append([]DeclarativeNode(nil), s.Spec.Nodes...)
	for i := range s.Nodes {
		bind := s.Nodes[i].Bind
		if r, ok := derivedByID[bind]; ok {
			s.Nodes[i].ValueLabel = r.Formatted
			if r.Unit != "" {
				s.Nodes[i].Unit = r.Unit
			}
		} else if in, ok := s.Inputs[bind]; ok {
			q, err := scimath.NewQuantity(in.Value, in.Unit)
			if err == nil {
				_, f, ferr := formattedValue(q, in.Unit)
				if ferr == nil {
					s.Nodes[i].ValueLabel = f
				}
			}
			if in.Unit != "" {
				s.Nodes[i].Unit = in.Unit
			}
		}
		if err := evalNodeBindings(&s.Nodes[i], vars, derivedByID, s.Inputs); err != nil {
			return fmt.Errorf("node %s bindings: %w", s.Nodes[i].ID, err)
		}
	}
	return nil
}

func evalNodeBindings(n *DeclarativeNode, vars map[string]scimath.Quantity, derivedByID map[string]DerivedResult, inputs map[string]InputDecl) error {
	if len(n.Bindings) == 0 {
		return nil
	}
	if ref, ok := n.Bindings["value_label"]; ok && strings.TrimSpace(ref) != "" {
		if r, ok := derivedByID[ref]; ok {
			n.ValueLabel = r.Formatted
		} else if in, ok := inputs[ref]; ok {
			if q, err := scimath.NewQuantity(in.Value, in.Unit); err == nil {
				if _, f, ferr := formattedValue(q, in.Unit); ferr == nil {
					n.ValueLabel = f
				}
			}
		} else if q, err := scimath.EvalQuantity(ref, vars); err == nil {
			if _, f, ferr := formattedValue(q, n.Unit); ferr == nil {
				n.ValueLabel = f
			}
		}
	}
	if ref, ok := n.Bindings["sublabel"]; ok && strings.TrimSpace(ref) != "" {
		if r, ok := derivedByID[ref]; ok {
			n.Sublabel = r.Formatted
		} else if q, err := scimath.EvalQuantity(ref, vars); err == nil {
			if _, f, ferr := formattedValue(q, ""); ferr == nil {
				n.Sublabel = f
			}
		}
	}
	if u, ok := n.Bindings["unit"]; ok && strings.TrimSpace(u) != "" {
		n.Unit = strings.TrimSpace(u)
	}
	if expr, ok := n.Bindings["fill_frac"]; ok && strings.TrimSpace(expr) != "" {
		q, err := scimath.EvalQuantity(expr, vars)
		if err != nil {
			return fmt.Errorf("fill_frac %q: %w", expr, err)
		}
		frac := q.Base
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		n.FillFrac = frac
	}
	if expr, ok := n.Bindings["visible"]; ok && strings.TrimSpace(expr) != "" {
		passed, err := scimath.EvalConstraint(expr, vars)
		if err != nil {
			return fmt.Errorf("visible %q: %w", expr, err)
		}
		v := passed
		n.Visible = &v
	}
	return nil
}

// SetWidgetSize updates the scene's active WidgetSize and bumps Revision.
func (s *InteractiveScene) SetWidgetSize(size WidgetSize) {
	s.Spec.WidgetSize = NormalizeWidgetSize(size)
	s.Revision++
}

// ToSceneSpec projects the evaluated InteractiveScene into an authoritative
// SceneSpec ready for BuildSceneRuntime (asymmetric RoleWeight layout, anchors,
// transfer arcs, and collision-free annotations).
func (s *InteractiveScene) ToSceneSpec(size WidgetSize) SceneSpec {
	if s == nil {
		return SceneSpec{}
	}
	sz := NormalizeWidgetSize(size)
	payload := s.Spec.DeclarativeScenePayload
	payload.ID = s.SceneID
	payload.Nodes = ProjectNodesForSize(s.Nodes, sz)
	switch sz {
	case SizeInline, SizeSmall:
		payload.Transfers = nil
		payload.Annotations = nil
	case SizeMedium:
		if len(payload.Annotations) > 1 {
			payload.Annotations = payload.Annotations[:1]
		}
	}
	return buildSceneFromDeclarative(payload)
}

// PatchInput atomically evaluates one updated input on a candidate copy.
// On formula or constraint evaluation failure, s remains untouched.
func (s *InteractiveScene) PatchInput(inputID string, value float64) error {
	var in InputDecl
	found := false
	for _, cand := range s.Spec.Inputs {
		if cand.ID == inputID {
			in = cand
			found = true
			break
		}
	}
	if !found {
		if cur, ok := s.Inputs[inputID]; ok {
			in = cur
			found = true
		}
	}
	if !found {
		return fmt.Errorf("input %q not found", inputID)
	}
	if in.Max != 0 && value > in.Max {
		value = in.Max
	}
	if in.Min != 0 && in.Min > value {
		value = in.Min
	}

	candSpec := s.Spec
	candSpec.Inputs = append([]InputDecl(nil), s.Spec.Inputs...)
	for i := range candSpec.Inputs {
		if candSpec.Inputs[i].ID == inputID {
			candSpec.Inputs[i].Value = value
		}
	}
	cand := &InteractiveScene{
		SceneID:  s.SceneID,
		Revision: s.Revision + 1,
		Spec:     candSpec,
	}
	if err := cand.evaluate(); err != nil {
		return err
	}
	s.Spec = cand.Spec
	s.Inputs = cand.Inputs
	s.State = cand.State
	s.Seqs = cand.Seqs
	s.Derived = cand.Derived
	s.Constraints = cand.Constraints
	s.Warnings = cand.Warnings
	s.Nodes = cand.Nodes
	s.Revision = cand.Revision
	return nil
}

// PatchState atomically updates a typed state variable (or falls back to PatchInput)
// on a candidate copy. On validation or evaluation failure, s remains untouched.
func (s *InteractiveScene) PatchState(stateID string, value any) error {
	idx := -1
	for i, st := range s.Spec.State {
		if st.ID == stateID {
			idx = i
			break
		}
	}
	if idx < 0 {
		if v, ok := toFloat64(value); ok {
			return s.PatchInput(stateID, v)
		}
		return fmt.Errorf("state %q not found", stateID)
	}
	norm, err := normalizeStateValue(s.Spec.State[idx], value)
	if err != nil {
		return err
	}
	candSpec := s.Spec
	candSpec.State = append([]StateDecl(nil), s.Spec.State...)
	candSpec.State[idx].Value = norm
	cand := &InteractiveScene{
		SceneID:  s.SceneID,
		Revision: s.Revision + 1,
		Spec:     candSpec,
	}
	if err := cand.evaluate(); err != nil {
		return err
	}
	s.Spec = cand.Spec
	s.Inputs = cand.Inputs
	s.State = cand.State
	s.Seqs = cand.Seqs
	s.Derived = cand.Derived
	s.Constraints = cand.Constraints
	s.Warnings = cand.Warnings
	s.Nodes = cand.Nodes
	s.Revision = cand.Revision
	return nil
}

type snapshotDerivedItem struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Kind        string   `json:"kind,omitempty"`
	Expr        string   `json:"expr,omitempty"`
	Prefix      string   `json:"prefix,omitempty"`
	CountExpr   string   `json:"count,omitempty"`
	Unit        string   `json:"unit,omitempty"`
	DisplayUnit string   `json:"display_unit,omitempty"`
	Value       float64  `json:"value"`
	Formatted   string   `json:"formatted"`
	Items       []string `json:"items,omitempty"`
	Error       string   `json:"error,omitempty"`
}

type snapshotConstraintItem struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Expr     string `json:"expr"`
	Passed   bool   `json:"passed"`
	Severity string `json:"severity,omitempty"`
	Error    string `json:"error,omitempty"`
}

type interactiveSnapshot struct {
	Engine      string                   `json:"engine"`
	ID          string                   `json:"id"`
	SceneID     string                   `json:"scene_id"`
	Revision    uint64                   `json:"revision"`
	Version     string                   `json:"version,omitempty"`
	Title       string                   `json:"title"`
	Subtitle    string                   `json:"subtitle,omitempty"`
	Precision   string                   `json:"precision,omitempty"`
	Size        WidgetSize               `json:"size,omitempty"`
	SummaryNote string                   `json:"summary_note,omitempty"`
	Groups      []string                 `json:"groups"`
	Inputs      []InputDecl              `json:"inputs"`
	State       []StateDecl              `json:"state,omitempty"`
	Data        map[string]any           `json:"data,omitempty"`
	Derived     []snapshotDerivedItem    `json:"derived"`
	Constraints []snapshotConstraintItem `json:"constraints"`
	Warnings    []string                 `json:"warnings"`
	Nodes       []DeclarativeNode        `json:"nodes"`
	Root        string                   `json:"root,omitempty"`
	Components  []ComponentDecl          `json:"components,omitempty"`
	Transfers   []DeclarativeTransfer    `json:"transfers,omitempty"`
	Annotations []DeclarativeAnnotation  `json:"annotations,omitempty"`
}

// SnapshotJSON marshals the single authoritative, directly-recomposable scene document.
func (s *InteractiveScene) SnapshotJSON() ([]byte, error) {
	inputs := []InputDecl{}
	for _, in := range s.Spec.Inputs {
		if cur, ok := s.Inputs[in.ID]; ok {
			inputs = append(inputs, cur)
		} else {
			inputs = append(inputs, in)
		}
	}
	groups := s.Spec.Groups
	if groups == nil {
		groups = []string{}
	}
	warnings := s.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	resByID := map[string]DerivedResult{}
	for _, r := range s.Derived {
		resByID[r.ID] = r
	}
	derived := make([]snapshotDerivedItem, 0, len(s.Spec.Derived))
	for _, d := range s.Spec.Derived {
		r := resByID[d.ID]
		unit := d.Unit
		if unit == "" {
			unit = d.DisplayUnit
		}
		derived = append(derived, snapshotDerivedItem{
			ID:        d.ID,
			Label:     d.Label,
			Kind:      d.Kind,
			Expr:      d.Expr,
			Prefix:    d.Prefix,
			CountExpr: d.CountExpr,
			Unit:      unit,
			Value:     r.Value,
			Formatted: r.Formatted,
			Items:     r.Items,
			Error:     r.Error,
		})
	}
	cresByID := map[string]ConstraintResult{}
	for _, r := range s.Constraints {
		cresByID[r.ID] = r
	}
	constraints := make([]snapshotConstraintItem, 0, len(s.Spec.Constraints))
	for _, c := range s.Spec.Constraints {
		r := cresByID[c.ID]
		sev := c.Severity
		if sev == "" {
			sev = r.Severity
		}
		constraints = append(constraints, snapshotConstraintItem{
			ID:       c.ID,
			Label:    c.Label,
			Expr:     c.Expr,
			Passed:   r.Passed,
			Severity: sev,
			Error:    r.Error,
		})
	}
	nodes := s.Nodes
	if nodes == nil {
		nodes = []DeclarativeNode{}
	}
	rev := s.Revision
	if rev == 0 {
		rev = 1
	}
	snap := interactiveSnapshot{
		Engine:      "astercore/asterviz",
		ID:          s.SceneID,
		SceneID:     s.SceneID,
		Revision:    rev,
		Version:     s.Spec.Version,
		Title:       s.Spec.Title,
		Subtitle:    s.Spec.Subtitle,
		Precision:   s.Spec.Precision,
		Size:        NormalizeWidgetSize(s.Spec.WidgetSize),
		SummaryNote: s.Spec.SummaryNote,
		Groups:      groups,
		Inputs:      inputs,
		State:       s.Spec.State,
		Data:        s.Spec.Data,
		Derived:     derived,
		Constraints: constraints,
		Warnings:    warnings,
		Nodes:       nodes,
		Root:        s.Spec.Root,
		Components:  s.Spec.Components,
		Transfers:   s.Spec.Transfers,
		Annotations: s.Spec.Annotations,
	}
	return json.MarshalIndent(snap, "", "  ")
}

// CompileToAsterML emits lossless AsterML preserving all inputs (min/max/step),
// derived formulas, constraints, nodes, transfers, and annotations.
func (s *InteractiveScene) CompileToAsterML() (string, error) {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "title: %q\n", s.Spec.Title)
	fmt.Fprintf(&b, "id: %q\n", s.SceneID)
	if s.Spec.Subtitle != "" {
		fmt.Fprintf(&b, "subtitle: %q\n", s.Spec.Subtitle)
	}
	if s.Spec.Precision != "" {
		fmt.Fprintf(&b, "precision: %q\n", s.Spec.Precision)
	}
	if s.Spec.WidgetSize != "" {
		fmt.Fprintf(&b, "size: %q\n", NormalizeWidgetSize(s.Spec.WidgetSize))
	}
	if s.Spec.SummaryNote != "" {
		fmt.Fprintf(&b, "summary_note: %q\n", s.Spec.SummaryNote)
	}
	if len(s.Spec.Groups) != 0 {
		b.WriteString("groups:\n")
		for _, g := range s.Spec.Groups {
			fmt.Fprintf(&b, "  - %q\n", g)
		}
	}
	if len(s.Spec.Inputs) != 0 {
		b.WriteString("inputs:\n")
		for _, in := range s.Spec.Inputs {
			cur := in
			if c, ok := s.Inputs[in.ID]; ok {
				cur = c
			}
			fmt.Fprintf(&b, "  - id: %q\n    label: %q\n    value: %s\n", cur.ID, cur.Label, strconv.FormatFloat(cur.Value, 'g', -1, 64))
			if cur.Unit != "" {
				fmt.Fprintf(&b, "    unit: %q\n", cur.Unit)
			}
			if cur.Min != 0 {
				fmt.Fprintf(&b, "    min: %s\n", strconv.FormatFloat(cur.Min, 'g', -1, 64))
			}
			if cur.Max != 0 {
				fmt.Fprintf(&b, "    max: %s\n", strconv.FormatFloat(cur.Max, 'g', -1, 64))
			}
			if cur.Step != 0 {
				fmt.Fprintf(&b, "    step: %s\n", strconv.FormatFloat(cur.Step, 'g', -1, 64))
			}
		}
	}
	if len(s.Spec.State) != 0 {
		persisted := make([]StateDecl, 0, len(s.Spec.State))
		for _, st := range s.Spec.State {
			if st.Ephemeral {
				continue
			}
			cur := st
			if c, ok := s.State[st.ID]; ok {
				if c.Ephemeral {
					continue
				}
				cur = c
			}
			persisted = append(persisted, cur)
		}
		if len(persisted) != 0 {
			if sb, err := yaml.Marshal(struct {
				State []StateDecl `yaml:"state"`
			}{State: persisted}); err == nil {
				b.Write(sb)
			}
		}
	}
	if len(s.Spec.Data) != 0 {
		if db, err := yaml.Marshal(struct {
			Data map[string]any `yaml:"data"`
		}{Data: s.Spec.Data}); err == nil {
			b.Write(db)
		}
	}
	if len(s.Spec.Derived) != 0 {
		b.WriteString("derived:\n")
		derivedByID := map[string]DerivedResult{}
		for _, r := range s.Derived {
			derivedByID[r.ID] = r
		}
		for _, d := range s.Spec.Derived {
			r := derivedByID[d.ID]
			fmt.Fprintf(&b, "  - id: %q\n    label: %q\n", d.ID, d.Label)
			if d.Kind != "" {
				fmt.Fprintf(&b, "    kind: %q\n", d.Kind)
			}
			if d.Expr != "" {
				fmt.Fprintf(&b, "    expr: %q\n", d.Expr)
			}
			if d.Prefix != "" {
				fmt.Fprintf(&b, "    prefix: %q\n", d.Prefix)
			}
			if d.CountExpr != "" {
				fmt.Fprintf(&b, "    count: %q\n", d.CountExpr)
			}
			if d.Unit != "" {
				fmt.Fprintf(&b, "    unit: %q\n", d.Unit)
			}
			fmt.Fprintf(&b, "    value: %q\n", r.Formatted)
			if r.Error != "" {
				fmt.Fprintf(&b, "    error: %q\n", r.Error)
			}
		}
	}
	if len(s.Spec.Constraints) != 0 {
		b.WriteString("constraints:\n")
		constraintByID := map[string]ConstraintResult{}
		for _, r := range s.Constraints {
			constraintByID[r.ID] = r
		}
		for _, c := range s.Spec.Constraints {
			r := constraintByID[c.ID]
			status := "failed"
			if r.Passed {
				status = "passed"
			}
			fmt.Fprintf(&b, "  - id: %q\n    label: %q\n    expr: %q\n    status: %q\n", c.ID, c.Label, c.Expr, status)
			if c.Severity != "" {
				fmt.Fprintf(&b, "    severity: %q\n", c.Severity)
			}
		}
	}
	if len(s.Nodes) != 0 {
		b.WriteString("nodes:\n")
		for _, n := range s.Nodes {
			fmt.Fprintf(&b, "  - id: %q\n    kind: %q\n    label: %q\n", n.ID, n.Kind, n.Label)
			if n.Role != "" {
				fmt.Fprintf(&b, "    role: %q\n", n.Role)
			}
			if n.Primitive != "" {
				fmt.Fprintf(&b, "    primitive: %q\n", n.Primitive)
			}
			if n.PartID != "" {
				fmt.Fprintf(&b, "    part_id: %q\n", n.PartID)
			}
			if n.Precision != "" {
				fmt.Fprintf(&b, "    precision: %q\n", n.Precision)
			}
			if n.Sublabel != "" {
				fmt.Fprintf(&b, "    sublabel: %q\n", n.Sublabel)
			}
			if n.Bind != "" {
				fmt.Fprintf(&b, "    bind: %q\n", n.Bind)
			}
			if len(n.Bindings) != 0 {
				b.WriteString("    bindings:\n")
				for bk, bv := range n.Bindings {
					fmt.Fprintf(&b, "      %s: %q\n", bk, bv)
				}
			}
			if n.ValueLabel != "" {
				fmt.Fprintf(&b, "    value_label: %q\n", n.ValueLabel)
			}
			if n.Unit != "" {
				fmt.Fprintf(&b, "    unit: %q\n", n.Unit)
			}
			if n.FillFrac != 0 {
				fmt.Fprintf(&b, "    fill_frac: %s\n", strconv.FormatFloat(n.FillFrac, 'g', -1, 64))
			}
		}
	}
	if len(s.Spec.Transfers) != 0 {
		b.WriteString("transfers:\n")
		for _, tr := range s.Spec.Transfers {
			fmt.Fprintf(&b, "  - id: %q\n    from_node: %q\n    from_anchor: %q\n    to_node: %q\n    to_anchor: %q\n    label: %q\n",
				tr.ID, tr.FromNode, tr.FromAnchor, tr.ToNode, tr.ToAnchor, tr.Label)
			if tr.Unit != "" {
				fmt.Fprintf(&b, "    unit: %q\n", tr.Unit)
			}
			if tr.Progress != 0 {
				fmt.Fprintf(&b, "    progress: %s\n", strconv.FormatFloat(tr.Progress, 'g', -1, 64))
			}
		}
	}
	if len(s.Spec.Annotations) != 0 {
		b.WriteString("annotations:\n")
		for _, ann := range s.Spec.Annotations {
			fmt.Fprintf(&b, "  - id: %q\n    target_node: %q\n    anchor: %q\n    text: %q\n",
				ann.ID, ann.TargetNode, ann.Anchor, ann.Text)
			if ann.Priority != 0 {
				fmt.Fprintf(&b, "    priority: %d\n", ann.Priority)
			}
		}
	}
	if s.Spec.Root != "" {
		fmt.Fprintf(&b, "root: %q\n", s.Spec.Root)
	}
	if len(s.Spec.Components) != 0 {
		if cb, err := yaml.Marshal(struct {
			Components []ComponentDecl `yaml:"components"`
		}{Components: s.Spec.Components}); err == nil {
			b.Write(cb)
		}
	}
	b.WriteString("---\n")
	return b.String(), nil
}

// ParseInteractiveSceneFromAsterML reconstructs an InteractiveScene from
// lossless AsterML emitted by CompileToAsterML (Scene -> AsterML -> Scene').
func ParseInteractiveSceneFromAsterML(src string) (*InteractiveScene, error) {
	yamlBlock := src
	trimmed := strings.TrimSpace(src)
	if strings.HasPrefix(trimmed, "---") {
		rest := strings.TrimPrefix(trimmed, "---")
		rest = strings.TrimLeft(rest, "\r\n")
		if end := strings.Index(rest, "\n---"); end >= 0 {
			yamlBlock = rest[:end]
		} else {
			yamlBlock = rest
		}
	}
	var spec InteractiveSceneSpec
	if err := yaml.Unmarshal([]byte(yamlBlock), &spec); err != nil {
		return nil, fmt.Errorf("parse interactive scene yaml: %w", err)
	}
	for i := range spec.Derived {
		if spec.Derived[i].Unit == "" && spec.Derived[i].DisplayUnit != "" {
			spec.Derived[i].Unit = spec.Derived[i].DisplayUnit
		}
	}
	rawJSON, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("marshal interactive scene spec: %w", err)
	}
	sceneID := spec.ID
	if sceneID == "" {
		sceneID = "restored-scene"
	}
	return ComposeInteractiveScene(sceneID, rawJSON)
}
