package ir

import "fmt"

// PatchOpKind enumerates all structured, ID-addressed IR mutation operations.
type PatchOpKind string

const (
	OpAddNode         PatchOpKind = "add_node"
	OpRemoveNode      PatchOpKind = "remove_node"
	OpMoveInSlot      PatchOpKind = "move_in_slot"
	OpSetProp         PatchOpKind = "set_prop"
	OpSetLayout       PatchOpKind = "set_layout"
	OpRebind          PatchOpKind = "rebind"
	OpSetStateDecl    PatchOpKind = "set_state_decl"
	OpRemoveStateDecl PatchOpKind = "remove_state_decl"
	OpUpgradeDef      PatchOpKind = "upgrade_def"
	OpForkCustom      PatchOpKind = "fork_custom"
)

// Valid reports whether k is a known PatchOpKind.
func (k PatchOpKind) Valid() bool {
	switch k {
	case OpAddNode, OpRemoveNode, OpMoveInSlot, OpSetProp, OpSetLayout,
		OpRebind, OpSetStateDecl, OpRemoveStateDecl, OpUpgradeDef, OpForkCustom:
		return true
	default:
		return false
	}
}

// PatchOp describes a single incremental mutation against a DocumentIR.
type PatchOp struct {
	Op         PatchOpKind        `json:"op" yaml:"op"`
	NodeID     string             `json:"node_id,omitempty" yaml:"node_id,omitempty"`
	ParentID   string             `json:"parent_id,omitempty" yaml:"parent_id,omitempty"`
	Slot       string             `json:"slot,omitempty" yaml:"slot,omitempty"`
	Index      int                `json:"index,omitempty" yaml:"index,omitempty"`
	Field      string             `json:"field,omitempty" yaml:"field,omitempty"`
	Value      any                `json:"value,omitempty" yaml:"value,omitempty"`
	DefID      string             `json:"def_id,omitempty" yaml:"def_id,omitempty"`
	DefVersion int                `json:"def_version,omitempty" yaml:"def_version,omitempty"`
	Node       *ComponentInstance `json:"node,omitempty" yaml:"node,omitempty"`
	StateDecl  *StateDecl         `json:"state_decl,omitempty" yaml:"state_decl,omitempty"`
	Reason     string             `json:"reason,omitempty" yaml:"reason,omitempty"`
}

// PatchBatch carries an atomic list of operations with optimistic concurrency control.
type PatchBatch struct {
	ExpectRev *uint64   `json:"expect_rev,omitempty" yaml:"expect_rev,omitempty"`
	Author    string    `json:"author" yaml:"author"` // human|agent|system
	Ops       []PatchOp `json:"ops" yaml:"ops"`
}

// PatchPair stores Immer-style forward and inverse patch ops for lossless Undo/Redo.
type PatchPair struct {
	Forward []PatchOp `json:"forward" yaml:"forward"`
	Inverse []PatchOp `json:"inverse" yaml:"inverse"`
}

// ValidateBatchEnvelope checks hard caps, author validity, and op kind validity.
func ValidateBatchEnvelope(batch PatchBatch) error {
	switch batch.Author {
	case AuthorHuman, AuthorAgent, AuthorSystem:
	default:
		return fmt.Errorf("invalid patch author %q (want human|agent|system)", batch.Author)
	}
	if len(batch.Ops) == 0 {
		return fmt.Errorf("patch batch must contain at least one op")
	}
	if len(batch.Ops) > MaxPatchOps {
		return fmt.Errorf("patch batch has %d ops, exceeding MaxPatchOps (%d)", len(batch.Ops), MaxPatchOps)
	}
	for i, op := range batch.Ops {
		if !op.Op.Valid() {
			return fmt.Errorf("patch op[%d] has unsupported kind %q", i, op.Op)
		}
	}
	return nil
}
