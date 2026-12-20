package ir

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
)

// ValidationError is a structured diagnostic emitted by IR validation.
type ValidationError struct {
	Code     string `json:"code"`
	Path     string `json:"path,omitempty"`
	NodeID   string `json:"node_id,omitempty"`
	Field    string `json:"field,omitempty"`
	Message  string `json:"message"`
	Severity string `json:"severity"` // blocking|warning
}

func (e ValidationError) Error() string {
	var loc string
	switch {
	case e.NodeID != "" && e.Field != "":
		loc = fmt.Sprintf("%s.%s", e.NodeID, e.Field)
	case e.Path != "":
		loc = e.Path
	case e.NodeID != "":
		loc = e.NodeID
	}
	if loc != "" {
		return fmt.Sprintf("[%s] %s: %s", e.Code, loc, e.Message)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// ValidationReport collects blocking errors and non-blocking warnings.
type ValidationReport struct {
	Errors   []ValidationError `json:"errors,omitempty"`
	Warnings []ValidationError `json:"warnings,omitempty"`
}

// OK reports whether there are zero blocking validation errors.
func (r ValidationReport) OK() bool {
	return len(r.Errors) == 0
}

// Error formats all blocking errors as a multi-line message.
func (r ValidationReport) Error() string {
	if len(r.Errors) == 0 {
		return ""
	}
	lines := make([]string, len(r.Errors))
	for i, err := range r.Errors {
		lines[i] = err.Error()
	}
	return strings.Join(lines, "; ")
}

func (r *ValidationReport) addError(code, path, nodeID, field, msg string) {
	r.Errors = append(r.Errors, ValidationError{
		Code:     code,
		Path:     path,
		NodeID:   nodeID,
		Field:    field,
		Message:  msg,
		Severity: SeverityBlocking,
	})
}

// DefLookupFunc resolves a component definition by ID.
type DefLookupFunc func(defID string) (*ComponentDef, bool)

// BindingExpr represents a parsed, strictly typed binding expression.
type BindingExpr struct {
	Raw   string
	Scope string // doc|state|derived|data
	ID    string
	Field string // required for doc and data scopes; empty for state and derived
}

// ParseBindingExpr strictly parses $doc.<id>.<field>, $state.<id>, $derived.<id>, or $data.<id>.<field>.
// It never silently rewrites unknown or malformed bindings.
func ParseBindingExpr(raw string) (BindingExpr, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return BindingExpr{}, fmt.Errorf("binding expression is empty")
	}
	if !strings.HasPrefix(trimmed, "$") {
		return BindingExpr{}, fmt.Errorf("binding %q must start with $doc., $state., $derived., or $data.", raw)
	}
	parts := strings.Split(trimmed[1:], ".")
	if len(parts) < 2 {
		return BindingExpr{}, fmt.Errorf("binding %q is incomplete", raw)
	}
	scope := parts[0]
	id := parts[1]
	if !IsValidID(id) {
		return BindingExpr{}, fmt.Errorf("binding %q has invalid target id %q", raw, id)
	}
	switch scope {
	case ScopeState, ScopeDerived:
		if len(parts) != 2 {
			return BindingExpr{}, fmt.Errorf("binding %q for scope $%s must have exactly 2 segments ($%s.<id>)", raw, scope, scope)
		}
		return BindingExpr{Raw: trimmed, Scope: scope, ID: id}, nil
	case ScopeDoc, ScopeData:
		if len(parts) < 3 {
			return BindingExpr{}, fmt.Errorf("binding %q for scope $%s requires a field ($%s.<id>.<field>)", raw, scope, scope)
		}
		for _, seg := range parts[2:] {
			if seg == "" || !IsValidID(seg) {
				return BindingExpr{}, fmt.Errorf("binding %q has invalid field segment %q", raw, seg)
			}
		}
		return BindingExpr{Raw: trimmed, Scope: scope, ID: id, Field: strings.Join(parts[2:], ".")}, nil
	default:
		return BindingExpr{}, fmt.Errorf("binding %q has unknown scope %q (allowed: doc, state, derived, data)", raw, scope)
	}
}

var (
	derivedRefRegexp = regexp.MustCompile(`\$derived\.([a-zA-Z][a-zA-Z0-9._-]*)`)

	visualOnlyDefIDs = map[string]bool{
		"figure":                       true,
		"conceptual_schematic":         true,
		"diagram.conceptual_schematic": true,
		"svg":                          true,
	}

	structuredScientificTokens = map[string]bool{
		"plate":       true,
		"plates":      true,
		"well":        true,
		"wells":       true,
		"group":       true,
		"groups":      true,
		"group_table": true,
		"readout":     true,
		"readouts":    true,
		"data_table":  true,
		"param_table": true,
		"allocation":  true,
		"matrix":      true,
		"sample":      true,
		"samples":     true,
		"replicates":  true,
		"results":     true,
		"measurements": true,
		"raw_data":    true,
		"ledger":      true,
	}
)

// IsVisualOnlyDef reports whether defID is a supplementary visual/illustration component
// prohibited from owning or writing structured scientific data.
func IsVisualOnlyDef(defID string) bool {
	return visualOnlyDefIDs[strings.ToLower(strings.TrimSpace(defID))]
}

func isStructuredScientificToken(s string) bool {
	for _, seg := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return r == '.' || r == '/' || r == ':'
	}) {
		if structuredScientificTokens[seg] {
			return true
		}
	}
	return false
}

// ValidateDocumentIR validates schema caps, safe IDs, defs, strict props, bindings,
// figure restrictions, slot rules, and DAG acyclicity for both SlotChildren and DerivedDecls.
func ValidateDocumentIR(doc *DocumentIR, lookupDef DefLookupFunc) ValidationReport {
	var rep ValidationReport
	if doc == nil {
		rep.addError("NIL_DOCUMENT", "", "", "", "document IR is nil")
		return rep
	}
	if doc.SchemaVersion != SchemaVersionV1 {
		rep.addError("INVALID_SCHEMA_VERSION", "schema_version", "", "schema_version",
			fmt.Sprintf("schema_version %q != %q", doc.SchemaVersion, SchemaVersionV1))
	}
	if doc.ID == "" || !IsValidID(doc.ID) {
		rep.addError("INVALID_ID", "id", "", "id", fmt.Sprintf("invalid document id %q", doc.ID))
	}
	if len(doc.Nodes) > MaxNodes {
		rep.addError("MAX_NODES_EXCEEDED", "nodes", "", "",
			fmt.Sprintf("node count %d exceeds MaxNodes (%d)", len(doc.Nodes), MaxNodes))
	}

	// Validate StateDecls
	stateIDs := make(map[string]bool, len(doc.StateDecls))
	for i, st := range doc.StateDecls {
		path := fmt.Sprintf("state_decls[%d]", i)
		if !IsValidID(st.ID) {
			rep.addError("INVALID_ID", path, "", st.ID, fmt.Sprintf("invalid state id %q", st.ID))
			continue
		}
		if stateIDs[st.ID] {
			rep.addError("DUPLICATE_STATE_ID", path, "", st.ID, fmt.Sprintf("duplicate state id %q", st.ID))
			continue
		}
		stateIDs[st.ID] = true
		if !isValidStateType(st.Type) {
			rep.addError("INVALID_STATE_TYPE", path, "", st.ID, fmt.Sprintf("unsupported state type %q", st.Type))
		}
		if st.Min != nil && st.Max != nil && *st.Min > *st.Max {
			rep.addError("INVALID_RANGE", path, "", st.ID, fmt.Sprintf("state min (%v) > max (%v)", *st.Min, *st.Max))
		}
	}

	// Validate DerivedDecls & detect cycles (Kahn + 3-color DFS)
	derivedIDs := make(map[string]bool, len(doc.DerivedDecls))
	for i, dd := range doc.DerivedDecls {
		path := fmt.Sprintf("derived_decls[%d]", i)
		if !IsValidID(dd.ID) {
			rep.addError("INVALID_ID", path, "", dd.ID, fmt.Sprintf("invalid derived id %q", dd.ID))
			continue
		}
		if derivedIDs[dd.ID] {
			rep.addError("DUPLICATE_DERIVED_ID", path, "", dd.ID, fmt.Sprintf("duplicate derived id %q", dd.ID))
			continue
		}
		derivedIDs[dd.ID] = true
		if strings.TrimSpace(dd.Expr) == "" {
			rep.addError("EMPTY_DERIVED_EXPR", path, "", dd.ID, "derived expression is empty")
		}
	}
	derivedAdj := buildDerivedDependencyGraph(doc.DerivedDecls, derivedIDs)
	if cycle := detectCycleKahnDFS(derivedAdj); len(cycle) > 0 {
		rep.addError("DERIVED_CYCLE", "derived_decls", "", "",
			fmt.Sprintf("cyclic derived dependency detected: %s", strings.Join(cycle, " -> ")))
	}

	// Validate Actions
	actionIDs := make(map[string]bool, len(doc.Actions))
	for i, act := range doc.Actions {
		path := fmt.Sprintf("actions[%d]", i)
		if !IsValidID(act.ID) {
			rep.addError("INVALID_ID", path, "", act.ID, fmt.Sprintf("invalid action id %q", act.ID))
			continue
		}
		if actionIDs[act.ID] {
			rep.addError("DUPLICATE_ACTION_ID", path, "", act.ID, fmt.Sprintf("duplicate action id %q", act.ID))
			continue
		}
		actionIDs[act.ID] = true
		if strings.TrimSpace(act.CmdName) == "" {
			rep.addError("EMPTY_ACTION_CMD", path, "", act.ID, "action cmd_name is required")
		}
	}

	// Root existence
	if len(doc.Nodes) > 0 {
		if doc.Root == "" {
			rep.addError("MISSING_ROOT", "root", "", "root", "root node id is required when nodes are present")
		} else if _, ok := doc.Nodes[doc.Root]; !ok {
			rep.addError("ROOT_NOT_FOUND", "root", doc.Root, "root", fmt.Sprintf("root node %q not found in nodes", doc.Root))
		}
	}

	// Deterministic iteration order
	nodeIDs := make([]string, 0, len(doc.Nodes))
	for id := range doc.Nodes {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)

	resolvedDefs := make(map[string]*ComponentDef, len(nodeIDs))
	for _, mapKey := range nodeIDs {
		node := doc.Nodes[mapKey]
		if node == nil {
			rep.addError("NIL_NODE", "nodes."+mapKey, mapKey, "", "node instance is nil")
			continue
		}
		if !IsValidID(mapKey) {
			rep.addError("INVALID_ID", "nodes."+mapKey, mapKey, "", fmt.Sprintf("invalid node id %q", mapKey))
		}
		if node.ID != "" && node.ID != mapKey {
			rep.addError("NODE_ID_MISMATCH", "nodes."+mapKey, mapKey, "id",
				fmt.Sprintf("node.id %q does not match map key %q", node.ID, mapKey))
		}
		if node.DefID == "" || !IsValidID(node.DefID) {
			rep.addError("INVALID_DEF_ID", "nodes."+mapKey, mapKey, "def_id", fmt.Sprintf("invalid def_id %q", node.DefID))
			continue
		}
		if len(node.SlotChildren) > MaxSlotsPerNode {
			rep.addError("MAX_SLOTS_EXCEEDED", "nodes."+mapKey+".slot_children", mapKey, "slot_children",
				fmt.Sprintf("slot count %d exceeds MaxSlotsPerNode (%d)", len(node.SlotChildren), MaxSlotsPerNode))
		}

		var def *ComponentDef
		if lookupDef != nil {
			d, ok := lookupDef(node.DefID)
			if !ok || d == nil {
				rep.addError("UNKNOWN_DEF_ID", "nodes."+mapKey, mapKey, "def_id",
					fmt.Sprintf("unknown component definition %q", node.DefID))
				continue
			}
			def = d
			resolvedDefs[mapKey] = d
		}

		if node.Layout.Density != "" && !node.Layout.Density.Valid() {
			rep.addError("INVALID_DENSITY", "nodes."+mapKey+".layout.density", mapKey, "layout.density",
				fmt.Sprintf("invalid density %q", node.Layout.Density))
		}

		// Validate bindings strictly
		validateNodeBindings(&rep, node, mapKey, def, stateIDs, derivedIDs)

		// Validate props strictly against ComponentDef
		if def != nil {
			validateNodeProps(&rep, node, mapKey, def)
			validateNodeSlots(&rep, doc, node, mapKey, def, lookupDef)
		} else {
			// Still check dangling slot children even without lookupDef
			slotNames := sortedStringKeys(node.SlotChildren)
			for _, slotName := range slotNames {
				for _, childID := range node.SlotChildren[slotName] {
					if _, exists := doc.Nodes[childID]; !exists {
						rep.addError("MISSING_SLOT_CHILD", fmt.Sprintf("nodes.%s.slot_children.%s", mapKey, slotName),
							mapKey, slotName, fmt.Sprintf("child node %q not found", childID))
					}
				}
			}
		}
	}

	// Build SlotChildren adjacency graph and detect cycles (Kahn + 3-color DFS)
	slotAdj := make(map[string][]string, len(nodeIDs))
	for _, mapKey := range nodeIDs {
		node := doc.Nodes[mapKey]
		if node == nil {
			continue
		}
		var children []string
		for _, slotName := range sortedStringKeys(node.SlotChildren) {
			for _, childID := range node.SlotChildren[slotName] {
				if _, ok := doc.Nodes[childID]; ok {
					children = append(children, childID)
				}
			}
		}
		slotAdj[mapKey] = children
	}
	if cycle := detectCycleKahnDFS(slotAdj); len(cycle) > 0 {
		rep.addError("SLOT_CYCLE", "nodes", "", "",
			fmt.Sprintf("cyclic slot hierarchy detected: %s", strings.Join(cycle, " -> ")))
	} else if doc.Root != "" && doc.Nodes[doc.Root] != nil {
		if depth := maxTreeDepth(doc.Root, slotAdj); depth > MaxDepth {
			rep.addError("MAX_DEPTH_EXCEEDED", "nodes", doc.Root, "",
				fmt.Sprintf("slot tree depth %d exceeds MaxDepth (%d)", depth, MaxDepth))
		}
	}

	return rep
}

func validateNodeProps(rep *ValidationReport, node *ComponentInstance, nodeID string, def *ComponentDef) {
	schemaByName := make(map[string]PropSpec, len(def.PropsSchema))
	for _, ps := range def.PropsSchema {
		schemaByName[ps.Name] = ps
	}
	for _, propKey := range sortedAnyKeys(node.Props) {
		val := node.Props[propKey]
		ps, ok := schemaByName[propKey]
		if !ok {
			rep.addError("UNKNOWN_PROP", fmt.Sprintf("nodes.%s.props.%s", nodeID, propKey),
				nodeID, propKey, fmt.Sprintf("unknown prop %q on component %q", propKey, def.ID))
			continue
		}
		if err := validatePropValue(ps, val); err != nil {
			rep.addError("INVALID_PROP_VALUE", fmt.Sprintf("nodes.%s.props.%s", nodeID, propKey),
				nodeID, propKey, err.Error())
		}
	}
	for _, ps := range def.PropsSchema {
		if !ps.Required {
			continue
		}
		if _, hasProp := node.Props[ps.Name]; hasProp {
			continue
		}
		if def.Defaults != nil {
			if _, hasDef := def.Defaults[ps.Name]; hasDef {
				continue
			}
		}
		if _, hasBind := node.Bindings[ps.Name]; hasBind {
			continue
		}
		rep.addError("MISSING_REQUIRED_PROP", fmt.Sprintf("nodes.%s.props.%s", nodeID, ps.Name),
			nodeID, ps.Name, fmt.Sprintf("required prop %q missing on component %q", ps.Name, def.ID))
	}
}

func validateNodeBindings(
	rep *ValidationReport,
	node *ComponentInstance,
	nodeID string,
	def *ComponentDef,
	stateIDs map[string]bool,
	derivedIDs map[string]bool,
) {
	bindByName := make(map[string]BindingSpec)
	propByName := make(map[string]PropSpec)
	if def != nil {
		for _, bs := range def.Bindings {
			bindByName[bs.Name] = bs
		}
		for _, ps := range def.PropsSchema {
			propByName[ps.Name] = ps
		}
	}
	visualOnly := IsVisualOnlyDef(node.DefID) || (def != nil && IsVisualOnlyDef(def.ID))

	for _, bKey := range sortedStringMapKeys(node.Bindings) {
		rawExpr := node.Bindings[bKey]
		path := fmt.Sprintf("nodes.%s.bindings.%s", nodeID, bKey)
		parsed, err := ParseBindingExpr(rawExpr)
		if err != nil {
			rep.addError("INVALID_BINDING", path, nodeID, bKey, err.Error())
			continue
		}
		if parsed.Scope == ScopeState && !stateIDs[parsed.ID] {
			rep.addError("UNRESOLVED_BINDING_TARGET", path, nodeID, bKey,
				fmt.Sprintf("state target %q is not declared in state_decls", parsed.ID))
		}
		if parsed.Scope == ScopeDerived && !derivedIDs[parsed.ID] {
			rep.addError("UNRESOLVED_BINDING_TARGET", path, nodeID, bKey,
				fmt.Sprintf("derived target %q is not declared in derived_decls", parsed.ID))
		}

		var bs BindingSpec
		hasSpec := false
		if def != nil {
			bs, hasSpec = bindByName[bKey]
			if !hasSpec && len(def.Bindings) > 0 {
				if _, isProp := propByName[bKey]; !isProp {
					rep.addError("UNKNOWN_BINDING_PORT", path, nodeID, bKey,
						fmt.Sprintf("unknown binding port %q on component %q", bKey, def.ID))
				}
			}
		}

		if visualOnly {
			if parsed.Scope == ScopeDoc && hasSpec && (bs.Direction == BindingOut || bs.Direction == BindingInOut) {
				rep.addError("FIGURE_STRUCTURED_BINDING_FORBIDDEN", path, nodeID, bKey,
					fmt.Sprintf("visual-only component %q cannot write to $doc via binding %q", node.DefID, bKey))
			} else if parsed.Scope == ScopeDoc || parsed.Scope == ScopeData {
				if isStructuredScientificToken(bKey) || isStructuredScientificToken(parsed.ID) || isStructuredScientificToken(parsed.Field) {
					rep.addError("FIGURE_STRUCTURED_BINDING_FORBIDDEN", path, nodeID, bKey,
						fmt.Sprintf("visual-only component %q cannot bind structured scientific data (%q -> %q)", node.DefID, bKey, rawExpr))
				}
			} else if isStructuredScientificToken(bKey) {
				rep.addError("FIGURE_STRUCTURED_BINDING_FORBIDDEN", path, nodeID, bKey,
					fmt.Sprintf("visual-only component %q cannot declare structured scientific binding %q", node.DefID, bKey))
			}
		}
	}
}

func validateNodeSlots(
	rep *ValidationReport,
	doc *DocumentIR,
	node *ComponentInstance,
	nodeID string,
	def *ComponentDef,
	lookupDef DefLookupFunc,
) {
	slotByName := make(map[string]SlotSpec, len(def.Slots))
	for _, sl := range def.Slots {
		slotByName[sl.Name] = sl
	}

	for _, slotName := range sortedStringKeys(node.SlotChildren) {
		children := node.SlotChildren[slotName]
		path := fmt.Sprintf("nodes.%s.slot_children.%s", nodeID, slotName)
		slotSpec, ok := slotByName[slotName]
		if !ok {
			rep.addError("UNKNOWN_SLOT", path, nodeID, slotName,
				fmt.Sprintf("slot %q is not declared on component %q", slotName, def.ID))
			continue
		}
		if slotSpec.MaxChildren > 0 && len(children) > slotSpec.MaxChildren {
			rep.addError("SLOT_MAX_CHILDREN", path, nodeID, slotName,
				fmt.Sprintf("slot %q has %d children, max is %d", slotName, len(children), slotSpec.MaxChildren))
		}
		for _, childID := range children {
			child, exists := doc.Nodes[childID]
			if !exists || child == nil {
				rep.addError("MISSING_SLOT_CHILD", path, nodeID, slotName,
					fmt.Sprintf("child node %q not found", childID))
				continue
			}
			if len(slotSpec.AllowedTypes) > 0 && !containsString(slotSpec.AllowedTypes, child.DefID) {
				rep.addError("SLOT_DISALLOWED_TYPE", path, nodeID, slotName,
					fmt.Sprintf("child %q (def %q) not allowed in slot %q (allowed: %v)", childID, child.DefID, slotName, slotSpec.AllowedTypes))
			}
			if len(slotSpec.AllowedTiers) > 0 && lookupDef != nil {
				if childDef, ok := lookupDef(child.DefID); ok && childDef != nil {
					if !containsTier(slotSpec.AllowedTiers, childDef.Tier) {
						rep.addError("SLOT_DISALLOWED_TIER", path, nodeID, slotName,
							fmt.Sprintf("child %q (tier %s) not allowed in slot %q (allowed: %v)", childID, childDef.Tier, slotName, slotSpec.AllowedTiers))
					}
				}
			}
		}
	}

	for _, sl := range def.Slots {
		if sl.Required && len(node.SlotChildren[sl.Name]) == 0 {
			rep.addError("MISSING_REQUIRED_SLOT", fmt.Sprintf("nodes.%s.slot_children.%s", nodeID, sl.Name),
				nodeID, sl.Name, fmt.Sprintf("required slot %q on component %q is empty", sl.Name, def.ID))
		}
	}
}

// ValidatePatchOp enforces schema, slot, and ScientificLocked mutability invariants for one PatchOp.
// Convention: for set_prop, rebind, set_layout, remove_node, upgrade_def, and fork_custom, def is
// the target node's ComponentDef. For add_node and move_in_slot, when def matches the parent node's
// DefID, declared slot constraints are enforced as well.
func ValidatePatchOp(op PatchOp, doc *DocumentIR, def *ComponentDef) error {
	if !op.Op.Valid() {
		return fmt.Errorf("unsupported patch op %q", op.Op)
	}
	switch op.Op {
	case OpSetProp:
		if op.NodeID == "" || op.Field == "" {
			return fmt.Errorf("set_prop requires node_id and field")
		}
		if def == nil {
			return fmt.Errorf("set_prop on %q requires target ComponentDef", op.NodeID)
		}
		if containsString(def.LockedFields, op.Field) {
			return fmt.Errorf("field %q on component %q is scientific_locked and cannot be mutated via UI/AI patch", op.Field, def.ID)
		}
		ps, found := findPropSpec(def, op.Field)
		if !found {
			return fmt.Errorf("unknown prop %q on component %q", op.Field, def.ID)
		}
		if ps.Mutability == MutabilityScientificLocked {
			return fmt.Errorf("prop %q on component %q is scientific_locked and cannot be mutated via UI/AI patch", op.Field, def.ID)
		}
		if ps.Mutability != "" && !ps.Mutability.Valid() {
			return fmt.Errorf("prop %q on component %q has invalid mutability %q", op.Field, def.ID, ps.Mutability)
		}
		return validatePropValue(ps, op.Value)

	case OpRebind:
		if op.NodeID == "" || op.Field == "" {
			return fmt.Errorf("rebind requires node_id and field")
		}
		exprStr, ok := op.Value.(string)
		if !ok {
			return fmt.Errorf("rebind value for %q.%q must be a string binding expression, got %T", op.NodeID, op.Field, op.Value)
		}
		parsed, err := ParseBindingExpr(exprStr)
		if err != nil {
			return err
		}
		if def != nil {
			if containsString(def.LockedFields, op.Field) {
				return fmt.Errorf("binding %q on component %q is scientific_locked", op.Field, def.ID)
			}
			var bs BindingSpec
			hasBS := false
			for _, b := range def.Bindings {
				if b.Name == op.Field {
					bs = b
					hasBS = true
					break
				}
			}
			if hasBS && bs.ScientificLocked {
				return fmt.Errorf("binding %q on component %q is scientific_locked and cannot be rebound via UI/AI patch", op.Field, def.ID)
			}
			if !hasBS && len(def.Bindings) > 0 {
				if _, isProp := findPropSpec(def, op.Field); !isProp {
					return fmt.Errorf("unknown binding port %q on component %q", op.Field, def.ID)
				}
			}
			if IsVisualOnlyDef(def.ID) {
				if parsed.Scope == ScopeDoc && hasBS && (bs.Direction == BindingOut || bs.Direction == BindingInOut) {
					return fmt.Errorf("visual-only component %q cannot write to $doc via binding %q", def.ID, op.Field)
				}
				if (parsed.Scope == ScopeDoc || parsed.Scope == ScopeData) &&
					(isStructuredScientificToken(op.Field) || isStructuredScientificToken(parsed.ID) || isStructuredScientificToken(parsed.Field)) {
					return fmt.Errorf("visual-only component %q cannot bind structured scientific data (%q -> %q)", def.ID, op.Field, exprStr)
				}
				if isStructuredScientificToken(op.Field) {
					return fmt.Errorf("visual-only component %q cannot declare structured scientific binding %q", def.ID, op.Field)
				}
			}
		}
		return nil

	case OpSetLayout:
		if op.NodeID == "" {
			return fmt.Errorf("set_layout requires node_id")
		}
		if def != nil && op.Field != "" && containsString(def.LockedFields, op.Field) {
			return fmt.Errorf("field %q on component %q is scientific_locked", op.Field, def.ID)
		}
		switch op.Field {
		case "", "layout":
			if _, ok := op.Value.(LayoutOverride); ok {
				return nil
			}
			if _, ok := op.Value.(map[string]any); ok {
				return nil
			}
			return fmt.Errorf("set_layout expects LayoutOverride or map value, got %T", op.Value)
		case "density":
			s, ok := op.Value.(string)
			if !ok {
				return fmt.Errorf("layout.density must be a string, got %T", op.Value)
			}
			if !DensityLevel(s).Valid() {
				return fmt.Errorf("invalid layout.density %q", s)
			}
			return nil
		case "width_mode":
			if _, ok := op.Value.(string); !ok {
				return fmt.Errorf("layout.width_mode must be a string, got %T", op.Value)
			}
			return nil
		case "col_span", "order":
			if _, ok := toStrictFloat(op.Value); !ok {
				return fmt.Errorf("layout.%s must be numeric, got %T", op.Field, op.Value)
			}
			return nil
		case "collapsed", "hidden":
			if _, ok := op.Value.(bool); !ok {
				return fmt.Errorf("layout.%s must be bool, got %T", op.Field, op.Value)
			}
			return nil
		case "extra":
			if _, ok := op.Value.(map[string]any); !ok {
				return fmt.Errorf("layout.extra must be map[string]any, got %T", op.Value)
			}
			return nil
		default:
			return fmt.Errorf("unknown layout field %q", op.Field)
		}

	case OpAddNode:
		if op.Node == nil {
			return fmt.Errorf("add_node requires node payload")
		}
		if !IsValidID(op.Node.ID) {
			return fmt.Errorf("add_node has invalid node id %q", op.Node.ID)
		}
		if doc != nil {
			if _, exists := doc.Nodes[op.Node.ID]; exists {
				return fmt.Errorf("node %q already exists", op.Node.ID)
			}
			if len(doc.Nodes)+1 > MaxNodes {
				return fmt.Errorf("adding node %q would exceed MaxNodes (%d)", op.Node.ID, MaxNodes)
			}
			if op.ParentID != "" {
				parent, ok := doc.Nodes[op.ParentID]
				if !ok || parent == nil {
					return fmt.Errorf("parent node %q not found", op.ParentID)
				}
				if op.Slot == "" {
					return fmt.Errorf("add_node under parent %q requires slot name", op.ParentID)
				}
				if def != nil && def.ID == parent.DefID {
					sl, ok := findSlotSpec(def, op.Slot)
					if !ok {
						return fmt.Errorf("slot %q is not declared on parent component %q", op.Slot, def.ID)
					}
					if sl.MaxChildren > 0 && len(parent.SlotChildren[op.Slot])+1 > sl.MaxChildren {
						return fmt.Errorf("slot %q on %q exceeds max_children (%d)", op.Slot, op.ParentID, sl.MaxChildren)
					}
					if len(sl.AllowedTypes) > 0 && !containsString(sl.AllowedTypes, op.Node.DefID) {
						return fmt.Errorf("node def %q not allowed in slot %q (allowed: %v)", op.Node.DefID, op.Slot, sl.AllowedTypes)
					}
				}
			}
		}
		return nil

	case OpRemoveNode:
		if op.NodeID == "" {
			return fmt.Errorf("remove_node requires node_id")
		}
		if doc != nil {
			if _, ok := doc.Nodes[op.NodeID]; !ok {
				return fmt.Errorf("node %q not found", op.NodeID)
			}
			if doc.Root == op.NodeID {
				return fmt.Errorf("cannot remove root node %q", op.NodeID)
			}
		}
		return nil

	case OpMoveInSlot:
		if op.NodeID == "" || op.ParentID == "" || op.Slot == "" {
			return fmt.Errorf("move_in_slot requires node_id, parent_id, and slot")
		}
		if op.Index < 0 {
			return fmt.Errorf("move_in_slot index must be >= 0, got %d", op.Index)
		}
		if doc != nil {
			node, ok := doc.Nodes[op.NodeID]
			if !ok || node == nil {
				return fmt.Errorf("node %q not found", op.NodeID)
			}
			parent, ok := doc.Nodes[op.ParentID]
			if !ok || parent == nil {
				return fmt.Errorf("parent node %q not found", op.ParentID)
			}
			if op.NodeID == op.ParentID {
				return fmt.Errorf("cannot move node %q into itself", op.NodeID)
			}
			if def != nil && def.ID == parent.DefID {
				sl, ok := findSlotSpec(def, op.Slot)
				if !ok {
					return fmt.Errorf("slot %q is not declared on parent component %q", op.Slot, def.ID)
				}
				if len(sl.AllowedTypes) > 0 && !containsString(sl.AllowedTypes, node.DefID) {
					return fmt.Errorf("node def %q not allowed in slot %q (allowed: %v)", node.DefID, op.Slot, sl.AllowedTypes)
				}
			}
		}
		return nil

	case OpSetStateDecl:
		if op.StateDecl == nil {
			return fmt.Errorf("set_state_decl requires state_decl")
		}
		if !IsValidID(op.StateDecl.ID) {
			return fmt.Errorf("invalid state id %q", op.StateDecl.ID)
		}
		if !isValidStateType(op.StateDecl.Type) {
			return fmt.Errorf("unsupported state type %q", op.StateDecl.Type)
		}
		return nil

	case OpRemoveStateDecl:
		if !IsValidID(op.NodeID) && !IsValidID(op.Field) {
			return fmt.Errorf("remove_state_decl requires valid state id in node_id or field")
		}
		return nil

	case OpUpgradeDef:
		if op.NodeID == "" || !IsValidID(op.DefID) || op.DefVersion <= 0 {
			return fmt.Errorf("upgrade_def requires node_id, valid def_id, and positive def_version")
		}
		if doc != nil {
			if node, ok := doc.Nodes[op.NodeID]; ok && node != nil {
				if node.DefVersion > 0 && op.DefVersion < node.DefVersion {
					return fmt.Errorf("cannot downgrade %q from v%d to v%d", op.NodeID, node.DefVersion, op.DefVersion)
				}
			}
		}
		return nil

	case OpForkCustom:
		if op.NodeID == "" || !IsValidID(op.DefID) {
			return fmt.Errorf("fork_custom requires node_id and valid target custom def_id")
		}
		if def != nil && op.DefID == def.ID {
			return fmt.Errorf("fork_custom target def_id %q must differ from base %q", op.DefID, def.ID)
		}
		return nil

	default:
		return fmt.Errorf("unhandled patch op %q", op.Op)
	}
}

// ValidateCustomDefAgainstBase ensures custom/generated wrappers referencing a base L3
// ComponentDef never drop LockedFields, ScientificConstraints, or ScientificLocked props/bindings.
func ValidateCustomDefAgainstBase(custom, base *ComponentDef) error {
	if custom == nil {
		return fmt.Errorf("custom component def is nil")
	}
	if base == nil {
		return fmt.Errorf("base component def is nil")
	}
	if custom.Origin != OriginCustom && custom.Origin != OriginGenerated {
		return fmt.Errorf("wrapper origin must be custom or generated, got %q", custom.Origin)
	}
	if custom.BaseL3Ref != "" && custom.BaseL3Ref != base.ID {
		return fmt.Errorf("custom def %q base_l3_ref %q does not match base %q", custom.ID, custom.BaseL3Ref, base.ID)
	}

	// 1. All base LockedFields must remain locked in custom.
	customLocked := make(map[string]bool, len(custom.LockedFields))
	for _, f := range custom.LockedFields {
		customLocked[f] = true
	}
	for _, f := range base.LockedFields {
		if !customLocked[f] {
			return fmt.Errorf("custom def %q drops locked field %q required by base %q", custom.ID, f, base.ID)
		}
	}

	// 2. All base ScientificConstraints must be retained without downgrading blocking->warning.
	customConstraints := make(map[string]ScientificConstraint, len(custom.Constraints))
	for _, c := range custom.Constraints {
		customConstraints[c.ID] = c
	}
	for _, bc := range base.Constraints {
		cc, ok := customConstraints[bc.ID]
		if !ok {
			return fmt.Errorf("custom def %q drops scientific constraint %q required by base %q", custom.ID, bc.ID, base.ID)
		}
		if bc.Severity == SeverityBlocking && cc.Severity != SeverityBlocking {
			return fmt.Errorf("custom def %q downgrades blocking constraint %q to %q", custom.ID, bc.ID, cc.Severity)
		}
		if bc.Field != "" && cc.Field != bc.Field {
			return fmt.Errorf("custom def %q alters constraint %q field from %q to %q", custom.ID, bc.ID, bc.Field, cc.Field)
		}
		if bc.Rule != "" && cc.Rule != bc.Rule {
			return fmt.Errorf("custom def %q alters constraint %q rule from %q to %q", custom.ID, bc.ID, bc.Rule, cc.Rule)
		}
	}

	// 3. All ScientificLocked props on base must stay present and ScientificLocked with compatible type & unit.
	customProps := make(map[string]PropSpec, len(custom.PropsSchema))
	for _, ps := range custom.PropsSchema {
		customProps[ps.Name] = ps
	}
	for _, bp := range base.PropsSchema {
		if bp.Mutability != MutabilityScientificLocked {
			continue
		}
		cp, ok := customProps[bp.Name]
		if !ok {
			return fmt.Errorf("custom def %q drops scientific_locked prop %q required by base %q", custom.ID, bp.Name, base.ID)
		}
		if cp.Mutability != MutabilityScientificLocked {
			return fmt.Errorf("custom def %q weakens prop %q mutability from scientific_locked to %q", custom.ID, bp.Name, cp.Mutability)
		}
		if bp.Type != "" && cp.Type != bp.Type {
			return fmt.Errorf("custom def %q alters scientific_locked prop %q type from %q to %q", custom.ID, bp.Name, bp.Type, cp.Type)
		}
		if bp.Unit != "" && cp.Unit != bp.Unit {
			return fmt.Errorf("custom def %q alters scientific_locked prop %q unit from %q to %q", custom.ID, bp.Name, bp.Unit, cp.Unit)
		}
	}

	// 4. All ScientificLocked bindings on base must stay present and ScientificLocked with matching direction & scope.
	customBindings := make(map[string]BindingSpec, len(custom.Bindings))
	for _, bs := range custom.Bindings {
		customBindings[bs.Name] = bs
	}
	for _, bb := range base.Bindings {
		if !bb.ScientificLocked {
			continue
		}
		cb, ok := customBindings[bb.Name]
		if !ok {
			return fmt.Errorf("custom def %q drops scientific_locked binding %q required by base %q", custom.ID, bb.Name, base.ID)
		}
		if !cb.ScientificLocked {
			return fmt.Errorf("custom def %q unlocks scientific_locked binding %q", custom.ID, bb.Name)
		}
		if cb.Direction != bb.Direction || cb.Scope != bb.Scope {
			return fmt.Errorf("custom def %q alters scientific_locked binding %q from (%s,%s) to (%s,%s)",
				custom.ID, bb.Name, bb.Direction, bb.Scope, cb.Direction, cb.Scope)
		}
	}

	return nil
}

func validatePropValue(ps PropSpec, val any) error {
	if val == nil {
		if ps.Required {
			return fmt.Errorf("required prop %q cannot be nil", ps.Name)
		}
		return nil
	}
	switch ps.Type {
	case PropString:
		if _, ok := val.(string); !ok {
			return fmt.Errorf("prop %q expects string, got %T", ps.Name, val)
		}
		return nil
	case PropNumber:
		f, ok := toStrictFloat(val)
		if !ok {
			return fmt.Errorf("prop %q expects number, got %T", ps.Name, val)
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return fmt.Errorf("prop %q must be a finite number", ps.Name)
		}
		if ps.Min != nil && f < *ps.Min {
			return fmt.Errorf("prop %q value %v is below min %v", ps.Name, f, *ps.Min)
		}
		if ps.Max != nil && f > *ps.Max {
			return fmt.Errorf("prop %q value %v exceeds max %v", ps.Name, f, *ps.Max)
		}
		return nil
	case PropBool:
		if _, ok := val.(bool); !ok {
			return fmt.Errorf("prop %q expects bool, got %T", ps.Name, val)
		}
		return nil
	case PropEnum:
		s, ok := val.(string)
		if !ok {
			return fmt.Errorf("prop %q expects enum string, got %T", ps.Name, val)
		}
		if len(ps.Enum) > 0 && !containsString(ps.Enum, s) {
			return fmt.Errorf("prop %q value %q not in enum %v", ps.Name, s, ps.Enum)
		}
		return nil
	case PropQuantity:
		switch x := val.(type) {
		case string:
			if _, err := scimath.ParseQuantity(x); err != nil {
				return fmt.Errorf("prop %q invalid quantity %q: %v", ps.Name, x, err)
			}
			return nil
		case map[string]any:
			fv, okV := toStrictFloat(x["value"])
			if !okV || math.IsNaN(fv) || math.IsInf(fv, 0) {
				return fmt.Errorf("prop %q quantity object requires finite numeric value", ps.Name)
			}
			if _, okU := x["unit"].(string); !okU {
				return fmt.Errorf("prop %q quantity object requires string unit", ps.Name)
			}
			if ps.Min != nil && fv < *ps.Min {
				return fmt.Errorf("prop %q value %v is below min %v", ps.Name, fv, *ps.Min)
			}
			if ps.Max != nil && fv > *ps.Max {
				return fmt.Errorf("prop %q value %v exceeds max %v", ps.Name, fv, *ps.Max)
			}
			return nil
		default:
			f, ok := toStrictFloat(val)
			if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
				return fmt.Errorf("prop %q expects quantity string, object, or number, got %T", ps.Name, val)
			}
			if ps.Min != nil && f < *ps.Min {
				return fmt.Errorf("prop %q value %v is below min %v", ps.Name, f, *ps.Min)
			}
			if ps.Max != nil && f > *ps.Max {
				return fmt.Errorf("prop %q value %v exceeds max %v", ps.Name, f, *ps.Max)
			}
			return nil
		}
	case PropStringList:
		switch x := val.(type) {
		case []string:
			return nil
		case []any:
			for i, item := range x {
				if _, ok := item.(string); !ok {
					return fmt.Errorf("prop %q[%d] expects string, got %T", ps.Name, i, item)
				}
			}
			return nil
		default:
			return fmt.Errorf("prop %q expects string_list, got %T", ps.Name, val)
		}
	case PropJSON:
		return nil
	default:
		return fmt.Errorf("prop %q has unsupported schema type %q", ps.Name, ps.Type)
	}
}

func toStrictFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	default:
		return 0, false
	}
}

func isValidStateType(t string) bool {
	switch t {
	case StateNumber, StateQuantity, StateBool, StateEnum, StateSelection, StateCollection:
		return true
	default:
		return false
	}
}

func buildDerivedDependencyGraph(decls []DerivedDecl, known map[string]bool) map[string][]string {
	adj := make(map[string][]string, len(decls))
	for _, dd := range decls {
		if dd.ID == "" {
			continue
		}
		seen := map[string]bool{}
		var deps []string
		addDep := func(id string) {
			if known[id] && !seen[id] {
				seen[id] = true
				deps = append(deps, id)
			}
		}
		for _, dep := range dd.DependsOn {
			addDep(strings.TrimSpace(dep))
		}
		for _, m := range derivedRefRegexp.FindAllStringSubmatch(dd.Expr, -1) {
			if len(m) > 1 {
				addDep(m[1])
			}
		}
		for _, v := range scimath.ExtractVars(dd.Expr) {
			addDep(v)
		}
		sort.Strings(deps)
		adj[dd.ID] = deps
	}
	return adj
}

// detectCycleKahnDFS runs Kahn topological sort first; if any nodes remain unvisited,
// it runs deterministic 3-color DFS on the residual subgraph to extract an exact cycle path.
func detectCycleKahnDFS(adj map[string][]string) []string {
	nodes := make([]string, 0, len(adj))
	inDegree := make(map[string]int, len(adj))
	for n := range adj {
		nodes = append(nodes, n)
		if _, ok := inDegree[n]; !ok {
			inDegree[n] = 0
		}
	}
	sort.Strings(nodes)
	for _, u := range nodes {
		for _, v := range adj[u] {
			if _, ok := adj[v]; ok {
				inDegree[v]++
			}
		}
	}

	queue := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if inDegree[n] == 0 {
			queue = append(queue, n)
		}
	}
	visited := 0
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		visited++
		for _, v := range adj[u] {
			if _, ok := adj[v]; !ok {
				continue
			}
			inDegree[v]--
			if inDegree[v] == 0 {
				queue = append(queue, v)
			}
		}
	}
	if visited == len(nodes) {
		return nil
	}

	// 3-color DFS: 0=white, 1=gray, 2=black
	color := make(map[string]int, len(nodes))
	stack := make([]string, 0, len(nodes))
	var dfs func(u string) []string
	dfs = func(u string) []string {
		color[u] = 1
		stack = append(stack, u)
		for _, v := range adj[u] {
			if _, ok := adj[v]; !ok {
				continue
			}
			if color[v] == 1 {
				// Slice stack starting at v and close loop.
				start := 0
				for i, s := range stack {
					if s == v {
						start = i
						break
					}
				}
				cycle := append([]string(nil), stack[start:]...)
				cycle = append(cycle, v)
				return cycle
			}
			if color[v] == 0 {
				if c := dfs(v); len(c) > 0 {
					return c
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[u] = 2
		return nil
	}
	for _, n := range nodes {
		if inDegree[n] > 0 && color[n] == 0 {
			if c := dfs(n); len(c) > 0 {
				return c
			}
		}
	}
	return nil
}

func maxTreeDepth(root string, adj map[string][]string) int {
	memo := map[string]int{}
	var depth func(u string) int
	depth = func(u string) int {
		if d, ok := memo[u]; ok {
			return d
		}
		best := 1
		for _, c := range adj[u] {
			if d := 1 + depth(c); d > best {
				best = d
			}
		}
		memo[u] = best
		return best
	}
	return depth(root)
}

func findPropSpec(def *ComponentDef, name string) (PropSpec, bool) {
	for _, ps := range def.PropsSchema {
		if ps.Name == name {
			return ps, true
		}
	}
	return PropSpec{}, false
}

func findSlotSpec(def *ComponentDef, name string) (SlotSpec, bool) {
	for _, sl := range def.Slots {
		if sl.Name == name {
			return sl, true
		}
	}
	return SlotSpec{}, false
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func containsTier(list []Tier, target Tier) bool {
	for _, t := range list {
		if t == target {
			return true
		}
	}
	return false
}

func sortedStringKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedStringMapKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedAnyKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
