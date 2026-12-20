package registry

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/LLLin000/AsterCore/asterviz/ir"
)

// Registry is the thread-safe unified L1/L2/L3 component catalog for AsterViz.
type Registry struct {
	mu      sync.RWMutex
	defs    map[string]map[int]*ir.ComponentDef
	latest  map[string]int
	aliases map[string]string
}

// NewRegistry returns an empty Registry instance.
func NewRegistry() *Registry {
	return &Registry{
		defs:    make(map[string]map[int]*ir.ComponentDef),
		latest:  make(map[string]int),
		aliases: make(map[string]string),
	}
}

var (
	defaultOnce sync.Once
	defaultReg  *Registry
	defaultErr  error
)

// DefaultRegistry returns the process-wide unified builtin registry populated with
// L1 UI primitives, L2 scientific primitives, all 21 asterdoc modules, Wave 1-2 kinds,
// and all 24 Wave 3-6 capability registrations.
func DefaultRegistry() *Registry {
	defaultOnce.Do(func() {
		r := NewRegistry()
		defaultErr = populateBuiltins(r)
		defaultReg = r
	})
	return defaultReg
}

// DefaultRegistryError returns any initialization error from DefaultRegistry.
func DefaultRegistryError() error {
	_ = DefaultRegistry()
	return defaultErr
}

// RegisterBuiltin installs a builtin ComponentDef (version >= 1) and forbids duplicates
// at the same (id, version).
func (r *Registry) RegisterBuiltin(def *ir.ComponentDef) error {
	if def == nil {
		return fmt.Errorf("component def is nil")
	}
	if !ir.IsValidID(def.ID) {
		return fmt.Errorf("invalid builtin component id %q", def.ID)
	}
	if def.Version <= 0 {
		return fmt.Errorf("builtin component %q requires positive version, got %d", def.ID, def.Version)
	}
	if def.Origin != ir.OriginBuiltin {
		return fmt.Errorf("RegisterBuiltin requires origin %q, got %q for %q", ir.OriginBuiltin, def.Origin, def.ID)
	}
	if !def.Tier.Valid() {
		return fmt.Errorf("builtin component %q has invalid tier %q", def.ID, def.Tier)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	return r.putLocked(def.Clone())
}

// RegisterAlias maps an alternate lookup ID (e.g. "labware.slide_rack") to a canonical ID (e.g. "slide_rack").
func (r *Registry) RegisterAlias(alias, canonicalID string) error {
	if !ir.IsValidID(alias) || !ir.IsValidID(canonicalID) {
		return fmt.Errorf("invalid alias mapping %q -> %q", alias, canonicalID)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.defs[canonicalID]; !exists {
		return fmt.Errorf("alias target %q is not registered", canonicalID)
	}
	if _, exists := r.defs[alias]; exists {
		return fmt.Errorf("alias %q collides with an existing component id", alias)
	}
	r.aliases[alias] = canonicalID
	return nil
}

func (r *Registry) resolveLocked(id string) string {
	if _, ok := r.defs[id]; ok {
		return id
	}
	if target, ok := r.aliases[id]; ok {
		return target
	}
	return id
}

func (r *Registry) putLocked(cp *ir.ComponentDef) error {
	vers, ok := r.defs[cp.ID]
	if !ok {
		vers = make(map[int]*ir.ComponentDef)
		r.defs[cp.ID] = vers
	}
	if existing, exists := vers[cp.Version]; exists {
		if existing.Origin == ir.OriginBuiltin {
			return fmt.Errorf("builtin component %s@%d is already registered", cp.ID, cp.Version)
		}
		if cp.Origin == ir.OriginBuiltin {
			return fmt.Errorf("cannot overwrite existing %s@%d with builtin", cp.ID, cp.Version)
		}
	}
	vers[cp.Version] = cp
	if cp.Version >= r.latest[cp.ID] {
		r.latest[cp.ID] = cp.Version
	}
	return nil
}

// Get returns a clone of the latest version of component id (resolving aliases).
func (r *Registry) Get(id string) (*ir.ComponentDef, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	resolved := r.resolveLocked(id)
	ver, ok := r.latest[resolved]
	if !ok {
		return nil, false
	}
	def, ok := r.defs[resolved][ver]
	if !ok || def == nil {
		return nil, false
	}
	return def.Clone(), true
}

// GetVersion returns a clone of a specific version of component id (resolving aliases).
func (r *Registry) GetVersion(id string, ver int) (*ir.ComponentDef, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	resolved := r.resolveLocked(id)
	vers, ok := r.defs[resolved]
	if !ok {
		return nil, false
	}
	def, ok := vers[ver]
	if !ok || def == nil {
		return nil, false
	}
	return def.Clone(), true
}

// List returns cloned latest versions of all registered components sorted deterministically by ID.
func (r *Registry) List() []*ir.ComponentDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*ir.ComponentDef, 0, len(r.latest))
	for id, ver := range r.latest {
		if def := r.defs[id][ver]; def != nil {
			out = append(out, def.Clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ListByTier returns cloned latest versions matching tier sorted by ID.
func (r *Registry) ListByTier(tier ir.Tier) []*ir.ComponentDef {
	all := r.List()
	var out []*ir.ComponentDef
	for _, d := range all {
		if d.Tier == tier {
			out = append(out, d)
		}
	}
	return out
}

// ListByOrigin returns cloned latest versions matching origin sorted by ID.
func (r *Registry) ListByOrigin(origin ir.Origin) []*ir.ComponentDef {
	all := r.List()
	var out []*ir.ComponentDef
	for _, d := range all {
		if d.Origin == origin {
			out = append(out, d)
		}
	}
	return out
}

// PickerItems returns components surfaced in the unified Component Picker:
//   - includeAdvanced == false (default): L3 + Custom + Generated
//   - includeAdvanced == true: L3 + Custom + Generated + L2 + L1
func (r *Registry) PickerItems(includeAdvanced bool) []*ir.ComponentDef {
	all := r.List()
	out := make([]*ir.ComponentDef, 0, len(all))
	for _, d := range all {
		if includeAdvanced {
			out = append(out, d)
			continue
		}
		if d.Tier == ir.TierL3 || d.Origin == ir.OriginCustom || d.Origin == ir.OriginGenerated {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := pickerRank(out[i]), pickerRank(out[j])
		if ri != rj {
			return ri < rj
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func pickerRank(d *ir.ComponentDef) int {
	if d.Origin == ir.OriginCustom || d.Origin == ir.OriginGenerated {
		return 1
	}
	switch d.Tier {
	case ir.TierL3:
		return 0
	case ir.TierL2:
		return 2
	case ir.TierL1:
		return 3
	default:
		return 4
	}
}

// CatalogPromptSummary returns a compact, deterministic catalog digest suitable for LLM prompts.
func (r *Registry) CatalogPromptSummary() string {
	all := r.List()
	var b strings.Builder
	b.WriteString("# AsterViz Component Catalog\n")
	groups := []struct {
		header string
		match  func(*ir.ComponentDef) bool
	}{
		{"## L3 Scientific Modules", func(d *ir.ComponentDef) bool { return d.Origin == ir.OriginBuiltin && d.Tier == ir.TierL3 }},
		{"## Custom & Generated Components", func(d *ir.ComponentDef) bool { return d.Origin == ir.OriginCustom || d.Origin == ir.OriginGenerated }},
		{"## L2 Composable Scientific Primitives", func(d *ir.ComponentDef) bool { return d.Origin == ir.OriginBuiltin && d.Tier == ir.TierL2 }},
		{"## L1 Basic UI Primitives", func(d *ir.ComponentDef) bool { return d.Origin == ir.OriginBuiltin && d.Tier == ir.TierL1 }},
	}
	for _, g := range groups {
		var items []*ir.ComponentDef
		for _, d := range all {
			if g.match(d) {
				items = append(items, d)
			}
		}
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n%s (%d)\n", g.header, len(items))
		for _, d := range items {
			fmt.Fprintf(&b, "- %s@%d [%s]: %s", d.ID, d.Version, d.Tier, d.Title)
			if len(d.Slots) > 0 {
				names := make([]string, len(d.Slots))
				for i, sl := range d.Slots {
					names[i] = sl.Name
				}
				fmt.Fprintf(&b, " | slots=%s", strings.Join(names, ","))
			}
			if len(d.LockedFields) > 0 {
				fmt.Fprintf(&b, " | locked=%s", strings.Join(d.LockedFields, ","))
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}
