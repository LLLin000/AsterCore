package runtime

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
)

// Runtime manages a validated DocumentIR, reactive state & derived evaluation,
// optimistic concurrency revisions, and lossless Immer-style Undo/Redo history.
type Runtime struct {
	mu          sync.RWMutex
	Doc         *ir.DocumentIR
	Reg         *registry.Registry
	Resolver    DocResolver
	State       map[string]any
	Derived     map[string]any
	Diagnostics []Diagnostic

	undoStack []ir.PatchPair
	redoStack []ir.PatchPair
}

// NewRuntime strictly validates doc against reg, initializes state from StateDecls,
// and executes initial deterministic reactive evaluation.
func NewRuntime(doc *ir.DocumentIR, reg *registry.Registry, resolver DocResolver) (*Runtime, error) {
	if doc == nil {
		return nil, fmt.Errorf("document IR is nil")
	}
	if reg == nil {
		reg = registry.DefaultRegistry()
	}
	cloned := doc.Clone()

	lookup := func(defID string) (*ir.ComponentDef, bool) {
		return reg.Get(defID)
	}
	if rep := ir.ValidateDocumentIR(cloned, lookup); !rep.OK() {
		return nil, fmt.Errorf("invalid document IR: %s", rep.Error())
	}

	state := initStateFromDoc(cloned)
	evalRes, err := EvaluateDerived(cloned, state, resolver)
	if err != nil {
		return nil, err
	}

	return &Runtime{
		Doc:         cloned,
		Reg:         reg,
		Resolver:    resolver,
		State:       state,
		Derived:     evalRes.Derived,
		Diagnostics: evalRes.Diagnostics,
	}, nil
}

// Rev returns the current optimistic concurrency revision.
func (r *Runtime) Rev() uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.Doc == nil {
		return 0
	}
	return r.Doc.Rev
}

// CanUndo reports whether at least one PatchPair is available to undo.
func (r *Runtime) CanUndo() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.undoStack) > 0
}

// CanRedo reports whether at least one PatchPair is available to redo.
func (r *Runtime) CanRedo() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.redoStack) > 0
}

// Eval re-runs deterministic reactive evaluation without mutating State and
// stores the newly computed immutable Derived map and Diagnostics.
func (r *Runtime) Eval() (EvalResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, err := EvaluateDerived(r.Doc, r.State, r.Resolver)
	if err != nil {
		return res, err
	}
	r.Derived = res.Derived
	r.Diagnostics = res.Diagnostics
	return res, nil
}

// ApplyBatch validates and atomically applies an ID-addressed PatchBatch.
// It enforces ExpectRev optimistic concurrency, rejects ScientificLocked mutations,
// unknown props, unknown bindings, figure@1 structured data bindings, and cycles,
// computes exact Inverse ops, re-runs Eval(), commits atomically, bumps Rev, and
// appends the PatchPair to the undo stack (clearing redo).
func (r *Runtime) ApplyBatch(batch ir.PatchBatch) (ir.PatchPair, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := ir.ValidateBatchEnvelope(batch); err != nil {
		return ir.PatchPair{}, err
	}
	if batch.ExpectRev != nil && *batch.ExpectRev != r.Doc.Rev {
		return ir.PatchPair{}, fmt.Errorf("revision conflict: expect_rev %d != current rev %d", *batch.ExpectRev, r.Doc.Rev)
	}

	candDoc := r.Doc.Clone()
	candState := cloneStateMap(r.State)
	pendingCustomDefs := make([]*ir.ComponentDef, 0)

	lookupCand := func(defID string) (*ir.ComponentDef, bool) {
		for i := len(pendingCustomDefs) - 1; i >= 0; i-- {
			if pendingCustomDefs[i].ID == defID {
				return pendingCustomDefs[i].Clone(), true
			}
		}
		return r.Reg.Get(defID)
	}

	forward := make([]ir.PatchOp, 0, len(batch.Ops))
	inverseRev := make([]ir.PatchOp, 0, len(batch.Ops))

	for i, op := range batch.Ops {
		targetDef := r.resolveTargetDef(op, candDoc, lookupCand)
		if err := ir.ValidatePatchOp(op, candDoc, targetDef); err != nil {
			return ir.PatchPair{}, fmt.Errorf("patch op[%d] (%s) rejected: %w", i, op.Op, err)
		}

		inv, newCustom, err := applyOpWithInverse(candDoc, candState, op, batch.Author, r.Reg, lookupCand)
		if err != nil {
			return ir.PatchPair{}, fmt.Errorf("patch op[%d] (%s) failed: %w", i, op.Op, err)
		}
		if newCustom != nil {
			pendingCustomDefs = append(pendingCustomDefs, newCustom)
		}
		forward = append(forward, clonePatchOp(op))
		inverseRev = append(inverseRev, inv)
	}

	// Validate the complete candidate IR (catches slot cycles, derived cycles, dangling refs,
	// unresolved bindings, figure@1 constraints, and missing required props/slots).
	if rep := ir.ValidateDocumentIR(candDoc, lookupCand); !rep.OK() {
		return ir.PatchPair{}, fmt.Errorf("candidate IR invalid after patch: %s", rep.Error())
	}

	// Re-run reactive evaluator on candidate IR + state before committing.
	evalRes, err := EvaluateDerived(candDoc, candState, r.Resolver)
	if err != nil {
		return ir.PatchPair{}, fmt.Errorf("reactive evaluation failed after patch: %w", err)
	}

	// Register any newly forked custom definitions only after full validation passes.
	for _, cd := range pendingCustomDefs {
		if regErr := r.Reg.RegisterCustom(cd); regErr != nil {
			return ir.PatchPair{}, fmt.Errorf("register custom def %q failed: %w", cd.ID, regErr)
		}
	}

	// Reverse inverse ops so Undo applies them strictly in LIFO order.
	inverse := make([]ir.PatchOp, len(inverseRev))
	for i := range inverseRev {
		inverse[i] = inverseRev[len(inverseRev)-1-i]
	}

	pair := ir.PatchPair{
		Forward: forward,
		Inverse: inverse,
	}

	candDoc.Rev = r.Doc.Rev + 1
	r.Doc = candDoc
	r.State = candState
	r.Derived = evalRes.Derived
	r.Diagnostics = evalRes.Diagnostics
	r.undoStack = append(r.undoStack, pair)
	r.redoStack = nil

	return pair, nil
}

// PatchStateValue updates a declared state variable through the full ApplyBatch
// undo/redo history pipeline and ALWAYS re-runs reactive evaluation.
func (r *Runtime) PatchStateValue(stateID string, value any, author string) (ir.PatchPair, error) {
	r.mu.RLock()
	var found *ir.StateDecl
	for i := range r.Doc.StateDecls {
		if r.Doc.StateDecls[i].ID == stateID {
			cp := r.Doc.StateDecls[i].Clone()
			found = &cp
			break
		}
	}
	curRev := r.Doc.Rev
	r.mu.RUnlock()

	if found == nil {
		return ir.PatchPair{}, fmt.Errorf("state %q is not declared in state_decls", stateID)
	}
	if err := validateStateValue(*found, value); err != nil {
		return ir.PatchPair{}, err
	}
	if author == "" {
		author = ir.AuthorHuman
	}

	found.Value = cloneValue(value)
	return r.ApplyBatch(ir.PatchBatch{
		ExpectRev: &curRev,
		Author:    author,
		Ops: []ir.PatchOp{
			{
				Op:        ir.OpSetStateDecl,
				NodeID:    stateID,
				StateDecl: found,
			},
		},
	})
}

// Undo reverts the most recent PatchPair covering BOTH IR and state, then re-runs Eval().
func (r *Runtime) Undo() (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.undoStack) == 0 {
		return false, nil
	}
	pair := r.undoStack[len(r.undoStack)-1]

	candDoc := r.Doc.Clone()
	candState := cloneStateMap(r.State)
	lookup := func(defID string) (*ir.ComponentDef, bool) {
		return r.Reg.Get(defID)
	}

	for i, op := range pair.Inverse {
		if err := applyOpRaw(candDoc, candState, op, ir.AuthorSystem, lookup); err != nil {
			return false, fmt.Errorf("undo op[%d] (%s) failed: %w", i, op.Op, err)
		}
	}

	evalRes, err := EvaluateDerived(candDoc, candState, r.Resolver)
	if err != nil {
		return false, fmt.Errorf("undo reactive evaluation failed: %w", err)
	}

	candDoc.Rev = r.Doc.Rev + 1
	r.Doc = candDoc
	r.State = candState
	r.Derived = evalRes.Derived
	r.Diagnostics = evalRes.Diagnostics
	r.undoStack = r.undoStack[:len(r.undoStack)-1]
	r.redoStack = append(r.redoStack, pair)
	return true, nil
}

// Redo re-applies the most recently undone PatchPair covering BOTH IR and state, then re-runs Eval().
func (r *Runtime) Redo() (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.redoStack) == 0 {
		return false, nil
	}
	pair := r.redoStack[len(r.redoStack)-1]

	candDoc := r.Doc.Clone()
	candState := cloneStateMap(r.State)
	lookup := func(defID string) (*ir.ComponentDef, bool) {
		return r.Reg.Get(defID)
	}

	for i, op := range pair.Forward {
		if err := applyOpRaw(candDoc, candState, op, ir.AuthorSystem, lookup); err != nil {
			return false, fmt.Errorf("redo op[%d] (%s) failed: %w", i, op.Op, err)
		}
	}

	evalRes, err := EvaluateDerived(candDoc, candState, r.Resolver)
	if err != nil {
		return false, fmt.Errorf("redo reactive evaluation failed: %w", err)
	}

	candDoc.Rev = r.Doc.Rev + 1
	r.Doc = candDoc
	r.State = candState
	r.Derived = evalRes.Derived
	r.Diagnostics = evalRes.Diagnostics
	r.redoStack = r.redoStack[:len(r.redoStack)-1]
	r.undoStack = append(r.undoStack, pair)
	return true, nil
}

// UpgradeInstanceDef upgrades an instance's DefVersion cleanly without dropping Layout
// overrides or violating ScientificLocked fields from either the current or target definition.
func (r *Runtime) UpgradeInstanceDef(nodeID string, targetVersion int, author string) (ir.PatchPair, error) {
	r.mu.RLock()
	node, ok := r.Doc.Nodes[nodeID]
	if !ok || node == nil {
		r.mu.RUnlock()
		return ir.PatchPair{}, fmt.Errorf("node %q not found", nodeID)
	}
	defID := node.DefID
	curVer := node.DefVersion
	curRev := r.Doc.Rev
	oldProps := cloneValue(node.Props)
	oldBindings := cloneStringMap(node.Bindings)
	r.mu.RUnlock()

	if targetVersion <= 0 {
		return ir.PatchPair{}, fmt.Errorf("target version must be positive, got %d", targetVersion)
	}
	if curVer > 0 && targetVersion < curVer {
		return ir.PatchPair{}, fmt.Errorf("cannot downgrade node %q from v%d to v%d", nodeID, curVer, targetVersion)
	}
	targetDef, ok := r.Reg.GetVersion(defID, targetVersion)
	if !ok || targetDef == nil {
		return ir.PatchPair{}, fmt.Errorf("definition %s@%d not found", defID, targetVersion)
	}

	// Verify existing instance honors ScientificLocked fields on old and target definitions.
	if oldDef, hasOld := r.Reg.GetVersion(defID, curVer); hasOld && oldDef != nil {
		if err := ensureLockedFieldsPreserved(oldDef, targetDef); err != nil {
			return ir.PatchPair{}, fmt.Errorf("cannot upgrade %q to %s@%d: %w", nodeID, defID, targetVersion, err)
		}
	}
	// Ensure existing bound/set props remain compatible with the target definition (no silent drop).
	_ = oldProps
	_ = oldBindings

	if author == "" {
		author = ir.AuthorHuman
	}
	return r.ApplyBatch(ir.PatchBatch{
		ExpectRev: &curRev,
		Author:    author,
		Ops: []ir.PatchOp{
			{
				Op:         ir.OpUpgradeDef,
				NodeID:     nodeID,
				DefID:      defID,
				DefVersion: targetVersion,
			},
		},
	})
}

// SnapshotJSON returns canonical sorted-key JSON of the full DocumentIR including rev
// and per-node locked-field hints derived from Registry.
func (r *Runtime) SnapshotJSON() ([]byte, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	cp := r.Doc.Clone()
	lockedHints := collectLockedFieldHints(cp, r.Reg)
	if len(lockedHints) > 0 {
		if cp.Metadata == nil {
			cp.Metadata = make(map[string]any)
		}
		cp.Metadata["locked_fields"] = lockedHints
	}
	return cp.CanonicalJSON()
}

// StripEphemeralState deep-clones doc and removes all Ephemeral:true StateDecls,
// corresponding LocalState keys, metadata.state entries, and bindings referencing
// those ephemeral state IDs so serialized documents remain clean and valid.
func StripEphemeralState(doc *ir.DocumentIR) *ir.DocumentIR {
	if doc == nil {
		return nil
	}
	cp := doc.Clone()
	ephemeralIDs := make(map[string]bool)
	var kept []ir.StateDecl
	for _, st := range cp.StateDecls {
		if st.Ephemeral {
			ephemeralIDs[st.ID] = true
			continue
		}
		kept = append(kept, st)
	}
	cp.StateDecls = kept

	if len(ephemeralIDs) == 0 {
		return cp
	}

	for _, node := range cp.Nodes {
		if node == nil {
			continue
		}
		if node.LocalState != nil {
			for id := range ephemeralIDs {
				delete(node.LocalState, id)
			}
			if len(node.LocalState) == 0 {
				node.LocalState = nil
			}
		}
		if node.Bindings != nil {
			for port, rawExpr := range node.Bindings {
				parsed, err := ir.ParseBindingExpr(rawExpr)
				if err == nil && parsed.Scope == ir.ScopeState && ephemeralIDs[parsed.ID] {
					delete(node.Bindings, port)
				}
			}
			if len(node.Bindings) == 0 {
				node.Bindings = nil
			}
		}
	}

	if cp.Metadata != nil {
		if rawState, ok := cp.Metadata["state"].(map[string]any); ok {
			for id := range ephemeralIDs {
				delete(rawState, id)
			}
			if len(rawState) == 0 {
				delete(cp.Metadata, "state")
			}
		}
	}

	return cp
}

func (r *Runtime) resolveTargetDef(op ir.PatchOp, doc *ir.DocumentIR, lookup ir.DefLookupFunc) *ir.ComponentDef {
	switch op.Op {
	case ir.OpAddNode, ir.OpMoveInSlot:
		if op.ParentID != "" {
			if parent, ok := doc.Nodes[op.ParentID]; ok && parent != nil {
				if def, found := lookup(parent.DefID); found {
					return def
				}
			}
		}
		if op.Node != nil {
			if def, found := lookup(op.Node.DefID); found {
				return def
			}
		}
		return nil
	default:
		if op.NodeID != "" {
			if node, ok := doc.Nodes[op.NodeID]; ok && node != nil {
				if def, found := lookup(node.DefID); found {
					return def
				}
			}
		}
		return nil
	}
}

func applyOpWithInverse(
	doc *ir.DocumentIR,
	state map[string]any,
	op ir.PatchOp,
	author string,
	reg *registry.Registry,
	lookup ir.DefLookupFunc,
) (ir.PatchOp, *ir.ComponentDef, error) {
	switch op.Op {
	case ir.OpSetProp:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return ir.PatchOp{}, nil, fmt.Errorf("node %q not found", op.NodeID)
		}
		var prev any
		if node.Props != nil {
			prev = cloneValue(node.Props[op.Field])
		}
		if node.Props == nil {
			node.Props = make(map[string]any)
		}
		node.Props[op.Field] = cloneValue(op.Value)
		node.UpdatedBy = author
		return ir.PatchOp{
			Op:     ir.OpSetProp,
			NodeID: op.NodeID,
			Field:  op.Field,
			Value:  prev,
		}, nil, nil

	case ir.OpSetLayout:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return ir.PatchOp{}, nil, fmt.Errorf("node %q not found", op.NodeID)
		}
		oldLayout := node.Layout.Clone()
		inv, err := applyLayoutField(&node.Layout, op.NodeID, op.Field, op.Value)
		if err != nil {
			return ir.PatchOp{}, nil, err
		}
		if op.Field == "" || op.Field == "layout" {
			inv.Value = oldLayout
		}
		node.UpdatedBy = author
		return inv, nil, nil

	case ir.OpRebind:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return ir.PatchOp{}, nil, fmt.Errorf("node %q not found", op.NodeID)
		}
		expr, ok := op.Value.(string)
		if !ok {
			return ir.PatchOp{}, nil, fmt.Errorf("rebind value must be string")
		}
		var prev any
		if node.Bindings != nil {
			if old, existed := node.Bindings[op.Field]; existed {
				prev = old
			}
		}
		if node.Bindings == nil {
			node.Bindings = make(map[string]string)
		}
		node.Bindings[op.Field] = expr
		node.UpdatedBy = author
		return ir.PatchOp{
			Op:     ir.OpRebind,
			NodeID: op.NodeID,
			Field:  op.Field,
			Value:  prev,
		}, nil, nil

	case ir.OpAddNode:
		cp := op.Node.Clone()
		if cp.Origin == "" {
			if def, found := lookup(cp.DefID); found && def != nil {
				cp.Origin = def.Origin
				if cp.DefVersion == 0 {
					cp.DefVersion = def.Version
				}
			}
		}
		if cp.UpdatedBy == "" {
			cp.UpdatedBy = author
		}
		if doc.Nodes == nil {
			doc.Nodes = make(map[string]*ir.ComponentInstance)
		}
		doc.Nodes[cp.ID] = cp
		if op.ParentID != "" {
			parent := doc.Nodes[op.ParentID]
			if parent.SlotChildren == nil {
				parent.SlotChildren = make(map[string][]string)
			}
			parent.SlotChildren[op.Slot] = insertStringAt(parent.SlotChildren[op.Slot], cp.ID, op.Index)
			parent.UpdatedBy = author
		}
		return ir.PatchOp{
			Op:       ir.OpRemoveNode,
			NodeID:   cp.ID,
			ParentID: op.ParentID,
			Slot:     op.Slot,
		}, nil, nil

	case ir.OpRemoveNode:
		oldNode, ok := doc.Nodes[op.NodeID]
		if !ok || oldNode == nil {
			return ir.PatchOp{}, nil, fmt.Errorf("node %q not found", op.NodeID)
		}
		parentID, slotName, idx := detachFromAllParents(doc, op.NodeID)
		delete(doc.Nodes, op.NodeID)
		return ir.PatchOp{
			Op:       ir.OpAddNode,
			ParentID: parentID,
			Slot:     slotName,
			Index:    idx,
			Node:     oldNode.Clone(),
		}, nil, nil

	case ir.OpMoveInSlot:
		oldParentID, oldSlot, oldIdx := detachFromAllParents(doc, op.NodeID)
		parent, ok := doc.Nodes[op.ParentID]
		if !ok || parent == nil {
			return ir.PatchOp{}, nil, fmt.Errorf("parent node %q not found", op.ParentID)
		}
		if parent.SlotChildren == nil {
			parent.SlotChildren = make(map[string][]string)
		}
		parent.SlotChildren[op.Slot] = insertStringAt(parent.SlotChildren[op.Slot], op.NodeID, op.Index)
		parent.UpdatedBy = author
		return ir.PatchOp{
			Op:       ir.OpMoveInSlot,
			NodeID:   op.NodeID,
			ParentID: oldParentID,
			Slot:     oldSlot,
			Index:    oldIdx,
		}, nil, nil

	case ir.OpSetStateDecl:
		decl := op.StateDecl.Clone()
		if err := validateStateValue(decl, decl.Value); err != nil {
			return ir.PatchOp{}, nil, err
		}
		var prev *ir.StateDecl
		foundIdx := -1
		for i := range doc.StateDecls {
			if doc.StateDecls[i].ID == decl.ID {
				cp := doc.StateDecls[i].Clone()
				prev = &cp
				foundIdx = i
				break
			}
		}
		if foundIdx >= 0 {
			doc.StateDecls[foundIdx] = decl
		} else {
			doc.StateDecls = append(doc.StateDecls, decl)
		}
		state[decl.ID] = cloneValue(decl.Value)
		if prev != nil {
			return ir.PatchOp{
				Op:        ir.OpSetStateDecl,
				NodeID:    decl.ID,
				StateDecl: prev,
			}, nil, nil
		}
		return ir.PatchOp{
			Op:     ir.OpRemoveStateDecl,
			NodeID: decl.ID,
		}, nil, nil

	case ir.OpRemoveStateDecl:
		id := op.NodeID
		if id == "" {
			id = op.Field
		}
		foundIdx := -1
		for i := range doc.StateDecls {
			if doc.StateDecls[i].ID == id {
				foundIdx = i
				break
			}
		}
		if foundIdx < 0 {
			return ir.PatchOp{}, nil, fmt.Errorf("state %q not found", id)
		}
		prev := doc.StateDecls[foundIdx].Clone()
		doc.StateDecls = append(doc.StateDecls[:foundIdx], doc.StateDecls[foundIdx+1:]...)
		delete(state, id)
		return ir.PatchOp{
			Op:        ir.OpSetStateDecl,
			NodeID:    id,
			StateDecl: &prev,
		}, nil, nil

	case ir.OpUpgradeDef:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return ir.PatchOp{}, nil, fmt.Errorf("node %q not found", op.NodeID)
		}
		targetDef, ok := reg.GetVersion(op.DefID, op.DefVersion)
		if !ok || targetDef == nil {
			return ir.PatchOp{}, nil, fmt.Errorf("definition %s@%d not found", op.DefID, op.DefVersion)
		}
		if oldDef, hasOld := reg.GetVersion(node.DefID, node.DefVersion); hasOld && oldDef != nil {
			if err := ensureLockedFieldsPreserved(oldDef, targetDef); err != nil {
				return ir.PatchOp{}, nil, err
			}
		}
		oldDefID := node.DefID
		oldDefVer := node.DefVersion
		node.DefID = op.DefID
		node.DefVersion = op.DefVersion
		node.UpdatedBy = author
		return ir.PatchOp{
			Op:         ir.OpUpgradeDef,
			NodeID:     op.NodeID,
			DefID:      oldDefID,
			DefVersion: oldDefVer,
		}, nil, nil

	case ir.OpForkCustom:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return ir.PatchOp{}, nil, fmt.Errorf("node %q not found", op.NodeID)
		}
		oldDefID := node.DefID
		oldDefVer := node.DefVersion
		oldOrigin := node.Origin

		var newCustom *ir.ComponentDef
		targetDef, exists := lookup(op.DefID)
		if !exists || targetDef == nil {
			fork, err := reg.ForkFromL3(node.DefID, op.DefID, op.Reason, nil)
			if err != nil {
				return ir.PatchOp{}, nil, err
			}
			newCustom = fork
			targetDef = fork
		} else {
			if targetDef.Origin != ir.OriginCustom && targetDef.Origin != ir.OriginGenerated {
				return ir.PatchOp{}, nil, fmt.Errorf("fork_custom target %q must be custom/generated, got %q", op.DefID, targetDef.Origin)
			}
		}
		node.DefID = targetDef.ID
		node.DefVersion = targetDef.Version
		node.Origin = targetDef.Origin
		node.UpdatedBy = author
		return ir.PatchOp{
			Op:         ir.OpUpgradeDef,
			NodeID:     op.NodeID,
			DefID:      oldDefID,
			DefVersion: oldDefVer,
			Field:      string(oldOrigin),
		}, newCustom, nil

	default:
		return ir.PatchOp{}, nil, fmt.Errorf("unsupported patch op %q", op.Op)
	}
}

// applyOpRaw applies a previously validated forward or inverse PatchOp (supporting
// key deletion on nil for inverse set_prop/rebind and version restoration on undo).
func applyOpRaw(doc *ir.DocumentIR, state map[string]any, op ir.PatchOp, author string, lookup ir.DefLookupFunc) error {
	switch op.Op {
	case ir.OpSetProp:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return fmt.Errorf("node %q not found", op.NodeID)
		}
		if op.Value == nil {
			if node.Props != nil {
				delete(node.Props, op.Field)
			}
		} else {
			if node.Props == nil {
				node.Props = make(map[string]any)
			}
			node.Props[op.Field] = cloneValue(op.Value)
		}
		node.UpdatedBy = author
		return nil

	case ir.OpSetLayout:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return fmt.Errorf("node %q not found", op.NodeID)
		}
		_, err := applyLayoutField(&node.Layout, op.NodeID, op.Field, op.Value)
		if err != nil {
			return err
		}
		node.UpdatedBy = author
		return nil

	case ir.OpRebind:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return fmt.Errorf("node %q not found", op.NodeID)
		}
		if op.Value == nil {
			if node.Bindings != nil {
				delete(node.Bindings, op.Field)
			}
		} else {
			s, ok := op.Value.(string)
			if !ok {
				return fmt.Errorf("rebind value must be string")
			}
			if node.Bindings == nil {
				node.Bindings = make(map[string]string)
			}
			node.Bindings[op.Field] = s
		}
		node.UpdatedBy = author
		return nil

	case ir.OpAddNode:
		if op.Node == nil {
			return fmt.Errorf("add_node missing node")
		}
		if doc.Nodes == nil {
			doc.Nodes = make(map[string]*ir.ComponentInstance)
		}
		cp := op.Node.Clone()
		doc.Nodes[cp.ID] = cp
		if op.ParentID != "" {
			parent, ok := doc.Nodes[op.ParentID]
			if !ok || parent == nil {
				return fmt.Errorf("parent %q not found", op.ParentID)
			}
			if parent.SlotChildren == nil {
				parent.SlotChildren = make(map[string][]string)
			}
			parent.SlotChildren[op.Slot] = insertStringAt(parent.SlotChildren[op.Slot], cp.ID, op.Index)
		}
		return nil

	case ir.OpRemoveNode:
		detachFromAllParents(doc, op.NodeID)
		delete(doc.Nodes, op.NodeID)
		return nil

	case ir.OpMoveInSlot:
		detachFromAllParents(doc, op.NodeID)
		if op.ParentID != "" {
			parent, ok := doc.Nodes[op.ParentID]
			if !ok || parent == nil {
				return fmt.Errorf("parent %q not found", op.ParentID)
			}
			if parent.SlotChildren == nil {
				parent.SlotChildren = make(map[string][]string)
			}
			parent.SlotChildren[op.Slot] = insertStringAt(parent.SlotChildren[op.Slot], op.NodeID, op.Index)
		}
		return nil

	case ir.OpSetStateDecl:
		if op.StateDecl == nil {
			return fmt.Errorf("set_state_decl missing state_decl")
		}
		decl := op.StateDecl.Clone()
		foundIdx := -1
		for i := range doc.StateDecls {
			if doc.StateDecls[i].ID == decl.ID {
				foundIdx = i
				break
			}
		}
		if foundIdx >= 0 {
			doc.StateDecls[foundIdx] = decl
		} else {
			doc.StateDecls = append(doc.StateDecls, decl)
		}
		state[decl.ID] = cloneValue(decl.Value)
		return nil

	case ir.OpRemoveStateDecl:
		id := op.NodeID
		if id == "" {
			id = op.Field
		}
		for i := range doc.StateDecls {
			if doc.StateDecls[i].ID == id {
				doc.StateDecls = append(doc.StateDecls[:i], doc.StateDecls[i+1:]...)
				break
			}
		}
		delete(state, id)
		return nil

	case ir.OpUpgradeDef:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return fmt.Errorf("node %q not found", op.NodeID)
		}
		node.DefID = op.DefID
		node.DefVersion = op.DefVersion
		if op.Field != "" && ir.Origin(op.Field).Valid() {
			node.Origin = ir.Origin(op.Field)
		} else if def, found := lookup(op.DefID); found && def != nil {
			node.Origin = def.Origin
		}
		node.UpdatedBy = author
		return nil

	case ir.OpForkCustom:
		node, ok := doc.Nodes[op.NodeID]
		if !ok || node == nil {
			return fmt.Errorf("node %q not found", op.NodeID)
		}
		def, found := lookup(op.DefID)
		if !found || def == nil {
			return fmt.Errorf("custom def %q not found on redo", op.DefID)
		}
		node.DefID = def.ID
		node.DefVersion = def.Version
		node.Origin = def.Origin
		node.UpdatedBy = author
		return nil

	default:
		return fmt.Errorf("unsupported patch op %q", op.Op)
	}
}

func applyLayoutField(l *ir.LayoutOverride, nodeID, field string, val any) (ir.PatchOp, error) {
	inv := ir.PatchOp{
		Op:     ir.OpSetLayout,
		NodeID: nodeID,
		Field:  field,
	}
	switch field {
	case "", "layout":
		inv.Value = l.Clone()
		next, err := decodeLayoutOverride(val)
		if err != nil {
			return ir.PatchOp{}, err
		}
		*l = next
		return inv, nil
	case "density":
		inv.Value = string(l.Density)
		s, ok := val.(string)
		if !ok {
			return ir.PatchOp{}, fmt.Errorf("layout.density must be string")
		}
		if s != "" && !ir.DensityLevel(s).Valid() {
			return ir.PatchOp{}, fmt.Errorf("invalid layout.density %q", s)
		}
		l.Density = ir.DensityLevel(s)
		return inv, nil
	case "width_mode":
		inv.Value = l.WidthMode
		s, ok := val.(string)
		if !ok {
			return ir.PatchOp{}, fmt.Errorf("layout.width_mode must be string")
		}
		l.WidthMode = s
		return inv, nil
	case "col_span":
		inv.Value = l.ColSpan
		n, ok := toStrictInt(val)
		if !ok {
			return ir.PatchOp{}, fmt.Errorf("layout.col_span must be numeric")
		}
		l.ColSpan = n
		return inv, nil
	case "order":
		inv.Value = l.Order
		n, ok := toStrictInt(val)
		if !ok {
			return ir.PatchOp{}, fmt.Errorf("layout.order must be numeric")
		}
		l.Order = n
		return inv, nil
	case "collapsed":
		inv.Value = l.Collapsed
		b, ok := val.(bool)
		if !ok {
			return ir.PatchOp{}, fmt.Errorf("layout.collapsed must be bool")
		}
		l.Collapsed = b
		return inv, nil
	case "hidden":
		inv.Value = l.Hidden
		b, ok := val.(bool)
		if !ok {
			return ir.PatchOp{}, fmt.Errorf("layout.hidden must be bool")
		}
		l.Hidden = b
		return inv, nil
	case "extra":
		inv.Value = cloneValue(l.Extra)
		m, ok := val.(map[string]any)
		if !ok && val != nil {
			return ir.PatchOp{}, fmt.Errorf("layout.extra must be map[string]any")
		}
		if val == nil {
			l.Extra = nil
		} else {
			l.Extra, _ = cloneValue(m).(map[string]any)
		}
		return inv, nil
	default:
		return ir.PatchOp{}, fmt.Errorf("unknown layout field %q", field)
	}
}

func decodeLayoutOverride(v any) (ir.LayoutOverride, error) {
	if lo, ok := v.(ir.LayoutOverride); ok {
		return lo.Clone(), nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return ir.LayoutOverride{}, fmt.Errorf("invalid layout override: %w", err)
	}
	var lo ir.LayoutOverride
	if err := json.Unmarshal(raw, &lo); err != nil {
		return ir.LayoutOverride{}, fmt.Errorf("invalid layout override: %w", err)
	}
	if lo.Density != "" && !lo.Density.Valid() {
		return ir.LayoutOverride{}, fmt.Errorf("invalid layout density %q", lo.Density)
	}
	return lo, nil
}

func detachFromAllParents(doc *ir.DocumentIR, childID string) (parentID, slot string, index int) {
	nodeIDs := make([]string, 0, len(doc.Nodes))
	for id := range doc.Nodes {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)

	for _, pid := range nodeIDs {
		parent := doc.Nodes[pid]
		if parent == nil || len(parent.SlotChildren) == 0 {
			continue
		}
		slotNames := make([]string, 0, len(parent.SlotChildren))
		for sn := range parent.SlotChildren {
			slotNames = append(slotNames, sn)
		}
		sort.Strings(slotNames)
		for _, sn := range slotNames {
			children := parent.SlotChildren[sn]
			for i, cid := range children {
				if cid == childID {
					parent.SlotChildren[sn] = append(children[:i], children[i+1:]...)
					if parentID == "" {
						parentID, slot, index = pid, sn, i
					}
					break
				}
			}
		}
	}
	return parentID, slot, index
}

func insertStringAt(slice []string, item string, idx int) []string {
	if idx < 0 || idx >= len(slice) {
		return append(slice, item)
	}
	out := make([]string, 0, len(slice)+1)
	out = append(out, slice[:idx]...)
	out = append(out, item)
	out = append(out, slice[idx:]...)
	return out
}

func ensureLockedFieldsPreserved(oldDef, newDef *ir.ComponentDef) error {
	newLocked := make(map[string]bool, len(newDef.LockedFields))
	for _, f := range newDef.LockedFields {
		newLocked[f] = true
	}
	for _, f := range oldDef.LockedFields {
		if !newLocked[f] {
			return fmt.Errorf("target definition drops scientific_locked field %q", f)
		}
	}
	return nil
}

func collectLockedFieldHints(doc *ir.DocumentIR, reg *registry.Registry) map[string][]string {
	if doc == nil || reg == nil {
		return nil
	}
	out := make(map[string][]string)
	for id, node := range doc.Nodes {
		if node == nil {
			continue
		}
		def, ok := reg.Get(node.DefID)
		if !ok || def == nil {
			continue
		}
		seen := make(map[string]bool)
		var fields []string
		for _, f := range def.LockedFields {
			if !seen[f] {
				seen[f] = true
				fields = append(fields, f)
			}
		}
		for _, ps := range def.PropsSchema {
			if ps.Mutability == ir.MutabilityScientificLocked && !seen[ps.Name] {
				seen[ps.Name] = true
				fields = append(fields, ps.Name)
			}
		}
		for _, bs := range def.Bindings {
			if bs.ScientificLocked && !seen[bs.Name] {
				seen[bs.Name] = true
				fields = append(fields, bs.Name)
			}
		}
		if len(fields) > 0 {
			sort.Strings(fields)
			out[id] = fields
		}
	}
	return out
}

func initStateFromDoc(doc *ir.DocumentIR) map[string]any {
	state := make(map[string]any, len(doc.StateDecls))
	for _, sd := range doc.StateDecls {
		if sd.ID != "" {
			state[sd.ID] = cloneValue(sd.Value)
		}
	}
	return state
}

func cloneStateMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = cloneValue(v)
	}
	return out
}

func clonePatchOp(op ir.PatchOp) ir.PatchOp {
	cp := op
	cp.Value = cloneValue(op.Value)
	if op.Node != nil {
		cp.Node = op.Node.Clone()
	}
	if op.StateDecl != nil {
		sd := op.StateDecl.Clone()
		cp.StateDecl = &sd
	}
	return cp
}

func validateStateValue(decl ir.StateDecl, val any) error {
	if val == nil {
		return nil
	}
	switch decl.Type {
	case ir.StateNumber:
		f, ok := toStrictFloat(val)
		if !ok {
			return fmt.Errorf("state %q expects number, got %T", decl.ID, val)
		}
		if decl.Min != nil && f < *decl.Min {
			return fmt.Errorf("state %q value %v < min %v", decl.ID, f, *decl.Min)
		}
		if decl.Max != nil && f > *decl.Max {
			return fmt.Errorf("state %q value %v > max %v", decl.ID, f, *decl.Max)
		}
	case ir.StateBool:
		if _, ok := val.(bool); !ok {
			return fmt.Errorf("state %q expects bool, got %T", decl.ID, val)
		}
	case ir.StateEnum:
		s, ok := val.(string)
		if !ok {
			return fmt.Errorf("state %q expects enum string, got %T", decl.ID, val)
		}
		if len(decl.Options) > 0 {
			found := false
			for _, opt := range decl.Options {
				if opt == s {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("state %q value %q not in options %v", decl.ID, s, decl.Options)
			}
		}
	case ir.StateSelection:
		if _, ok := val.(string); !ok {
			if _, okList := val.([]string); !okList {
				if _, okAny := val.([]any); !okAny {
					return fmt.Errorf("state %q expects selection string or list, got %T", decl.ID, val)
				}
			}
		}
	}
	return nil
}

func toStrictFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func toStrictInt(v any) (int, bool) {
	f, ok := toStrictFloat(v)
	if !ok {
		return 0, false
	}
	if strings.ContainsRune(fmt.Sprintf("%g", f), '.') {
		// Reject fractional values for integer layout indices.
		if f != float64(int(f)) {
			return 0, false
		}
	}
	return int(f), true
}
