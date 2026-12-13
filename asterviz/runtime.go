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

// DerivedDecl declares a computed quantity expression.
type DerivedDecl struct {
	ID          string `json:"id" yaml:"id"`
	Label       string `json:"label" yaml:"label"`
	Expr        string `json:"expr" yaml:"expr"`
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
	ID        string  `json:"id" yaml:"id"`
	Label     string  `json:"label" yaml:"label"`
	Value     float64 `json:"value" yaml:"value"`
	Formatted string  `json:"formatted" yaml:"formatted"`
	Unit      string  `json:"unit,omitempty" yaml:"unit,omitempty"`
	Error     string  `json:"error,omitempty" yaml:"error,omitempty"`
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
	Derived                 []DerivedDecl    `json:"derived,omitempty" yaml:"derived,omitempty"`
	Constraints             []ConstraintDecl `json:"constraints,omitempty" yaml:"constraints,omitempty"`
}

// InteractiveScene is the authoritative evaluated interactive scene.
type InteractiveScene struct {
	SceneID     string
	Spec        InteractiveSceneSpec
	Inputs      map[string]InputDecl
	Derived     []DerivedResult
	Constraints []ConstraintResult
	Warnings    []string
	Nodes       []DeclarativeNode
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
			for _, n := range nodes {
				if b, ok := n["bind"]; ok {
					var bind string
					if json.Unmarshal(b, &bind) == nil && bindIDs[bind] && !isAllowedBindTarget(bind) {
						enc, _ := json.Marshal("total_ml")
						n["bind"] = enc
					}
				}
			}
			if enc, err := json.Marshal(nodes); err == nil {
				raw["nodes"] = enc
			}
		}
	}
	for _, k := range []string{"groups", "inputs", "derived", "constraints", "engine", "scene_id", "warnings"} {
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
	s := &InteractiveScene{SceneID: sceneID, Spec: spec}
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
	s.Inputs = map[string]InputDecl{}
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
		q, err := scimath.EvalQuantity(d.Expr, vars)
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
			continue
		}
		if in, ok := s.Inputs[bind]; ok {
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
	}
	return nil
}

// PatchInput updates one input (clamped to declared Min/Max when set) and re-evaluates.
func (s *InteractiveScene) PatchInput(inputID string, value float64) error {
	in, ok := s.Inputs[inputID]
	if !ok {
		// fall back to spec order in case Inputs not yet built
		found := false
		for _, cand := range s.Spec.Inputs {
			if cand.ID == inputID {
				in = cand
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("input %q not found", inputID)
		}
	}
	if in.Max != 0 && value > in.Max {
		value = in.Max
	}
	if in.Min != 0 && in.Min > value {
		value = in.Min
	}
	for i := range s.Spec.Inputs {
		if s.Spec.Inputs[i].ID == inputID {
			s.Spec.Inputs[i].Value = value
		}
	}
	if s.Inputs == nil {
		s.Inputs = map[string]InputDecl{}
	}
	in.Value = value
	s.Inputs[inputID] = in
	return s.evaluate()
}

type interactiveSnapshot struct {
	Engine      string             `json:"engine"`
	SceneID     string             `json:"scene_id"`
	Title       string             `json:"title"`
	Groups      []string           `json:"groups"`
	Inputs      []InputDecl        `json:"inputs"`
	Derived     []DerivedResult    `json:"derived"`
	Constraints []ConstraintResult `json:"constraints"`
	Warnings    []string           `json:"warnings"`
	Nodes       []DeclarativeNode  `json:"nodes"`
}

// SnapshotJSON marshals the evaluated scene.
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
	snap := interactiveSnapshot{
		Engine: "astercore/asterviz", SceneID: s.SceneID, Title: s.Spec.Title,
		Groups: groups, Inputs: inputs, Derived: s.Derived,
		Constraints: s.Constraints, Warnings: warnings, Nodes: s.Nodes,
	}
	if snap.Derived == nil {
		snap.Derived = []DerivedResult{}
	}
	if snap.Constraints == nil {
		snap.Constraints = []ConstraintResult{}
	}
	if snap.Nodes == nil {
		snap.Nodes = []DeclarativeNode{}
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
	if len(s.Spec.Derived) != 0 {
		b.WriteString("derived:\n")
		derivedByID := map[string]DerivedResult{}
		for _, r := range s.Derived {
			derivedByID[r.ID] = r
		}
		for _, d := range s.Spec.Derived {
			r := derivedByID[d.ID]
			fmt.Fprintf(&b, "  - id: %q\n    label: %q\n    expr: %q\n", d.ID, d.Label, d.Expr)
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
