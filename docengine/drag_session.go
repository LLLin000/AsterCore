package docengine

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
)

// DragSession provides 60fps (<4ms) ephemeral drag preview over immutable Engine state.
// Zero YAML serialization, zero disk I/O, zero Undo entry, and Rev stays untouched
// until Commit() coalesces the entire drag into exactly ONE ApplyTx transaction.
type DragSession struct {
	engine       *Engine
	targetNodeID string
	baseRev      uint64
	dirtySet     map[string]bool
	lastCmd      TxCommand
	closed       bool
}

// BeginDrag opens a coalesced drag preview session anchored at baseRev.
// It precomputes the dirty downstream subtree once for <1ms per-frame previews.
func (e *Engine) BeginDrag(targetNodeID string, baseRev uint64) (*DragSession, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if baseRev > 0 && baseRev != e.rev {
		return nil, &ErrRevConflict{ExpectRev: baseRev, ActualRev: e.rev}
	}
	if e.sealed {
		return nil, &ErrSealedDesign{Target: targetNodeID}
	}
	seeds := []string{targetNodeID}
	if _, ok := e.nodes[targetNodeID]; !ok {
		// Allow bare param key or plate ID conveniences.
		if _, ok := e.nodes[paramNodeID(targetNodeID)]; ok {
			seeds = []string{paramNodeID(targetNodeID)}
		} else if _, ok := e.nodes[plateNodeID(targetNodeID)]; ok {
			seeds = []string{plateNodeID(targetNodeID)}
		}
	}
	ds := &DragSession{
		engine:       e,
		targetNodeID: seeds[0],
		baseRev:      e.rev,
		dirtySet:     e.computeDirtySubtree(seeds),
	}
	e.activeDrag = ds
	return ds, nil
}

// Preview evaluates cmd on an ephemeral in-memory overlay without mutating Engine.source,
// bumping Rev, or pushing to the Undo stack.
func (ds *DragSession) Preview(cmd TxCommand) (*EvalSnapshot, error) {
	if ds == nil || ds.engine == nil {
		return nil, fmt.Errorf("drag session is nil")
	}
	e := ds.engine
	e.mu.RLock()
	defer e.mu.RUnlock()

	if ds.closed {
		return nil, fmt.Errorf("drag session is already closed")
	}
	if e.rev != ds.baseRev {
		return nil, &ErrRevConflict{ExpectRev: ds.baseRev, ActualRev: e.rev}
	}
	if e.sealed && cmd.RequiresEditMode() {
		return nil, &ErrSealedDesign{Target: cmd.CommandName()}
	}

	var overlayParams map[string]asterdoc.QuantityVal
	var overlayPlates map[string]*asterdoc.Plate
	dirty := ds.dirtySet

	switch c := cmd.(type) {
	case SetRuleParamCmd:
		overlayParams = map[string]asterdoc.QuantityVal{c.Key: c.Value}
		// Ensure dirtySet covers this param if preview targets a different key than BeginDrag.
		pid := paramNodeID(c.Key)
		if !dirty[pid] {
			dirty = e.computeDirtySubtree([]string{pid})
		}
	case ApplyPlateFillOpCmd:
		basePlate := e.plates[c.PlateID]
		if basePlate == nil {
			return nil, fmt.Errorf("plate %q not found", c.PlateID)
		}
		cp := clonePlate(basePlate)
		replaced := false
		for i, ex := range cp.FillOps {
			if (c.ReplaceID != "" && ex.ID == c.ReplaceID) || (c.Op.ID != "" && ex.ID == c.Op.ID) {
				cp.FillOps[i] = c.Op
				replaced = true
				break
			}
		}
		if !replaced {
			cp.FillOps = append(cp.FillOps, c.Op)
		}
		overlayPlates = map[string]*asterdoc.Plate{c.PlateID: cp}
		plid := plateNodeID(c.PlateID)
		if !dirty[plid] {
			dirty = e.computeDirtySubtree([]string{plid})
		}
	case SetCellOverrideCmd:
		basePlate := e.plates[c.PlateID]
		if basePlate == nil {
			return nil, fmt.Errorf("plate %q not found", c.PlateID)
		}
		cp := clonePlate(basePlate)
		ov := asterdoc.CellOverride{
			Well:   strings.ToUpper(strings.TrimSpace(c.Well)),
			Layer:  strings.TrimSpace(c.Layer),
			Value:  strings.TrimSpace(c.Value),
			Pinned: c.Pin,
			Reason: strings.TrimSpace(c.Reason),
		}
		replaced := false
		for i, ex := range cp.Overrides {
			if strings.EqualFold(ex.Well, ov.Well) && strings.EqualFold(ex.Layer, ov.Layer) {
				cp.Overrides[i] = ov
				replaced = true
				break
			}
		}
		if !replaced {
			cp.Overrides = append(cp.Overrides, ov)
		}
		overlayPlates = map[string]*asterdoc.Plate{c.PlateID: cp}
		plid := plateNodeID(c.PlateID)
		if !dirty[plid] {
			dirty = e.computeDirtySubtree([]string{plid})
		}
	default:
		return nil, fmt.Errorf("command %q is not supported in DragSession preview", cmd.CommandName())
	}

	snap, err := e.evaluate(dirty, overlayParams, overlayPlates, true)
	if err != nil {
		return nil, err
	}
	ds.lastCmd = cmd
	return snap, nil
}

// Commit coalesces the entire DragSession into ONE ApplyTx transaction (1 Undo step).
func (ds *DragSession) Commit(author, mode string) (*TxResult, error) {
	if ds == nil || ds.engine == nil {
		return nil, fmt.Errorf("drag session is nil")
	}
	e := ds.engine
	if ds.closed {
		return nil, fmt.Errorf("drag session is already closed")
	}
	ds.closed = true

	e.mu.Lock()
	if e.activeDrag == ds {
		e.activeDrag = nil
	}
	e.mu.Unlock()

	if ds.lastCmd == nil {
		return &TxResult{Rev: ds.baseRev, Applied: false, Source: e.Source(), Snapshot: e.Snapshot()}, nil
	}
	return e.ApplyTx(TxRequest{
		ExpectRev: ds.baseRev,
		Author:    author,
		Mode:      mode,
		Commands:  []TxCommand{ds.lastCmd},
	})
}

// Cancel discards the ephemeral overlay cleanly without bumping Rev or pushing an Undo entry.
func (ds *DragSession) Cancel() {
	if ds == nil || ds.engine == nil {
		return
	}
	e := ds.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	ds.closed = true
	ds.lastCmd = nil
	if e.activeDrag == ds {
		e.activeDrag = nil
	}
}
