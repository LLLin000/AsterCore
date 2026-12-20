package registry

import (
	"fmt"

	"github.com/LLLin000/AsterCore/asterviz/ir"
)

// RegisterCustom installs a user-authored custom ComponentDef into the registry.
// Builtin IDs (and aliases pointing to builtins) cannot be overridden.
// If BaseL3Ref is non-empty, the wrapper is strictly verified against the base L3 contract.
func (r *Registry) RegisterCustom(def *ir.ComponentDef) error {
	return r.registerNonBuiltin(def, ir.OriginCustom)
}

// RegisterGenerated installs an AI-generated ComponentDef into the registry.
// Builtin IDs (and aliases pointing to builtins) cannot be overridden.
// If BaseL3Ref is non-empty, the wrapper is strictly verified against the base L3 contract.
func (r *Registry) RegisterGenerated(def *ir.ComponentDef) error {
	return r.registerNonBuiltin(def, ir.OriginGenerated)
}

func (r *Registry) registerNonBuiltin(def *ir.ComponentDef, wantOrigin ir.Origin) error {
	if def == nil {
		return fmt.Errorf("component def is nil")
	}
	if !ir.IsValidID(def.ID) {
		return fmt.Errorf("invalid component id %q", def.ID)
	}
	cp := def.Clone()
	if cp.Origin == "" {
		cp.Origin = wantOrigin
	} else if cp.Origin != wantOrigin {
		return fmt.Errorf("component %q origin %q does not match expected %q", cp.ID, cp.Origin, wantOrigin)
	}
	if cp.Version <= 0 {
		cp.Version = 1
	}
	if !cp.Tier.Valid() {
		cp.Tier = ir.TierL3
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Reject overriding any builtin ID or alias pointing to a builtin.
	resolved := r.resolveLocked(cp.ID)
	if vers, exists := r.defs[resolved]; exists {
		for _, existing := range vers {
			if existing != nil && existing.Origin == ir.OriginBuiltin {
				return fmt.Errorf("cannot override builtin component %q", cp.ID)
			}
		}
	}

	// Enforce L3 scientific contract inheritance when referencing a base L3 component.
	if cp.BaseL3Ref != "" {
		baseResolved := r.resolveLocked(cp.BaseL3Ref)
		baseVer, ok := r.latest[baseResolved]
		if !ok {
			return fmt.Errorf("base L3 component %q not found for wrapper %q", cp.BaseL3Ref, cp.ID)
		}
		base := r.defs[baseResolved][baseVer]
		if base == nil {
			return fmt.Errorf("base L3 component %q missing definition", cp.BaseL3Ref)
		}
		cp.BaseL3Ref = base.ID
		if err := ir.ValidateCustomDefAgainstBase(cp, base); err != nil {
			return err
		}
	}

	return r.putLocked(cp)
}

// UnregisterCustom removes a custom or generated component definition by ID.
// Builtin definitions cannot be removed.
func (r *Registry) UnregisterCustom(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	resolved := r.resolveLocked(id)
	vers, exists := r.defs[resolved]
	if !exists {
		return fmt.Errorf("component %q not found", id)
	}
	for _, d := range vers {
		if d != nil && d.Origin == ir.OriginBuiltin {
			return fmt.Errorf("cannot unregister builtin component %q", id)
		}
	}
	delete(r.defs, resolved)
	delete(r.latest, resolved)
	for alias, target := range r.aliases {
		if target == resolved {
			delete(r.aliases, alias)
		}
	}
	return nil
}

// ForkFromL3 constructs a custom ComponentDef wrapping baseDefID while preserving
// BaseL3Ref, all LockedFields, ScientificConstraints, and ScientificLocked props/bindings.
// It does not register the fork automatically; callers may inspect/extend exposed props and
// pass the result to RegisterCustom.
func (r *Registry) ForkFromL3(baseDefID, newID, title string, extraSlots []ir.SlotSpec) (*ir.ComponentDef, error) {
	if !ir.IsValidID(newID) {
		return nil, fmt.Errorf("invalid custom component id %q", newID)
	}
	base, ok := r.Get(baseDefID)
	if !ok {
		return nil, fmt.Errorf("base component %q not found", baseDefID)
	}
	if base.Tier != ir.TierL3 {
		return nil, fmt.Errorf("ForkFromL3 requires an L3 base component, %q is %s", base.ID, base.Tier)
	}
	if existing, exists := r.Get(newID); exists && existing.Origin == ir.OriginBuiltin {
		return nil, fmt.Errorf("custom id %q collides with builtin component", newID)
	}

	fork := base.Clone()
	fork.ID = newID
	fork.Version = 1
	fork.Origin = ir.OriginCustom
	fork.Tier = ir.TierL3
	fork.BaseL3Ref = base.ID
	if title != "" {
		fork.Title = title
	}

	seenSlots := make(map[string]bool, len(fork.Slots))
	for _, sl := range fork.Slots {
		seenSlots[sl.Name] = true
	}
	for _, extra := range extraSlots {
		if !ir.IsValidID(extra.Name) {
			return nil, fmt.Errorf("invalid extra slot name %q", extra.Name)
		}
		if seenSlots[extra.Name] {
			return nil, fmt.Errorf("duplicate slot name %q when forking %q", extra.Name, base.ID)
		}
		seenSlots[extra.Name] = true
		fork.Slots = append(fork.Slots, extra.Clone())
	}

	if err := ir.ValidateCustomDefAgainstBase(fork, base); err != nil {
		return nil, err
	}
	return fork, nil
}
