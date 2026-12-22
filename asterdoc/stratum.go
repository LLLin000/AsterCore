package asterdoc

import (
	"sort"
	"strings"
)

// QuantityVal is the canonical physical value carried inside parametric rules and overrides.
type QuantityVal struct {
	Value float64 `yaml:"value" json:"value"`
	Unit  string  `yaml:"unit,omitempty" json:"unit,omitempty"`
}

// FillOp is a Stratum-1 parametric rule attached to a plate/container module.
// Inspired by CAD feature trees: ordered, replayable, and ID-addressed.
type FillOp struct {
	ID       string         `yaml:"id" json:"id"`
	Kind     string         `yaml:"kind" json:"kind"` // "assign_group" | "serial_dilution" | "linear_gradient" | "edge_blank" | "replicate_block"
	Wells    []string       `yaml:"wells,omitempty" json:"wells,omitempty"`
	GroupID  string         `yaml:"group_id,omitempty" json:"group_id,omitempty"`
	Layer    string         `yaml:"layer,omitempty" json:"layer,omitempty"`
	TopRef   string         `yaml:"top_ref,omitempty" json:"top_ref,omitempty"`
	TopVal   *QuantityVal   `yaml:"top_val,omitempty" json:"top_val,omitempty"`
	Factor   float64        `yaml:"factor,omitempty" json:"factor,omitempty"`
	Include0 bool           `yaml:"include_zero,omitempty" json:"include_zero,omitempty"`
	Unit     string         `yaml:"unit,omitempty" json:"unit,omitempty"`
	Params   map[string]any `yaml:"params,omitempty" json:"params,omitempty"`
	Enabled  *bool          `yaml:"enabled,omitempty" json:"enabled,omitempty"` // nil == true
}

// IsEnabled reports whether this fill op participates in materialization (nil defaults to true).
func (op FillOp) IsEnabled() bool {
	return op.Enabled == nil || *op.Enabled
}

// CellOverride is a Stratum-2 first-class manual exception that wins over FillOps
// during deterministic materialization and survives upstream parametric edits.
type CellOverride struct {
	Well      string `yaml:"well" json:"well"`
	Layer     string `yaml:"layer" json:"layer"` // "concentration" | "group" | "role" | "sample"
	Value     string `yaml:"value" json:"value"`
	Pinned    bool   `yaml:"pinned" json:"pinned"`
	Reason    string `yaml:"reason,omitempty" json:"reason,omitempty"`
	Author    string `yaml:"author,omitempty" json:"author,omitempty"` // "human" | "agent"
	UpdatedAt string `yaml:"updated_at,omitempty" json:"updated_at,omitempty"`
	Supersede string `yaml:"supersedes_op,omitempty" json:"supersedes_op,omitempty"`
}

// CellProvenance is derived in-memory by the semantic engine (never hand-edited).
type CellProvenance struct {
	SourceKind   string `json:"source_kind"` // "derived" | "override" | "legacy_static"
	OpID         string `json:"op_id,omitempty"`
	RuleValue    string `json:"rule_value,omitempty"`
	EffectiveVal string `json:"effective_val"`
	Pinned       bool   `json:"pinned"`
	DivergesFrom bool   `json:"diverges_from_rule"`
}

// MaterializeMeta stamps which solver & rule digest produced the inline materialized layers/groups.
type MaterializeMeta struct {
	EngineVersion string `yaml:"engine_version" json:"engine_version"`
	SolverDigest  string `yaml:"solver_digest" json:"solver_digest"`
	Dirty         bool   `yaml:"dirty,omitempty" json:"dirty,omitempty"`
}

// normalizeFillOps trims IDs/strings and uppercases well references while preserving rule order.
func normalizeFillOps(in []FillOp) []FillOp {
	if len(in) == 0 {
		return nil
	}
	out := make([]FillOp, len(in))
	for i, op := range in {
		op.ID = strings.TrimSpace(op.ID)
		op.Kind = strings.TrimSpace(op.Kind)
		op.GroupID = strings.TrimSpace(op.GroupID)
		op.Layer = strings.TrimSpace(op.Layer)
		op.TopRef = strings.TrimSpace(op.TopRef)
		op.Unit = strings.TrimSpace(op.Unit)
		if op.TopVal != nil {
			tv := *op.TopVal
			tv.Unit = strings.TrimSpace(tv.Unit)
			op.TopVal = &tv
		}
		if len(op.Wells) > 0 {
			wells := make([]string, 0, len(op.Wells))
			for _, w := range op.Wells {
				tw := strings.TrimSpace(w)
				if tw == "" {
					continue
				}
				if strings.Contains(tw, ":") {
					parts := strings.SplitN(tw, ":", 2)
					wells = append(wells, strings.ToUpper(strings.TrimSpace(parts[0]))+":"+strings.ToUpper(strings.TrimSpace(parts[1])))
				} else {
					wells = append(wells, strings.ToUpper(tw))
				}
			}
			op.Wells = wells
		}
		if op.Params != nil {
			cp := make(map[string]any, len(op.Params))
			for k, v := range op.Params {
				cp[k] = v
			}
			op.Params = cp
		}
		if op.Enabled != nil {
			b := *op.Enabled
			op.Enabled = &b
		}
		out[i] = op
	}
	return out
}

// normalizeCellOverrides uppercases well IDs, trims string fields, and deduplicates by (well, layer)
// keeping the last entry so later overrides cleanly supersede earlier entries.
func normalizeCellOverrides(in []CellOverride) []CellOverride {
	if len(in) == 0 {
		return nil
	}
	type key struct{ well, layer string }
	idxByKey := make(map[key]int, len(in))
	out := make([]CellOverride, 0, len(in))
	for _, ov := range in {
		ov.Well = strings.ToUpper(strings.TrimSpace(ov.Well))
		ov.Layer = strings.TrimSpace(ov.Layer)
		ov.Value = strings.TrimSpace(ov.Value)
		ov.Reason = strings.TrimSpace(ov.Reason)
		ov.Author = strings.TrimSpace(ov.Author)
		ov.UpdatedAt = strings.TrimSpace(ov.UpdatedAt)
		ov.Supersede = strings.TrimSpace(ov.Supersede)
		if ov.Well == "" || ov.Layer == "" {
			continue
		}
		k := key{well: ov.Well, layer: strings.ToLower(ov.Layer)}
		if idx, exists := idxByKey[k]; exists {
			out[idx] = ov
			continue
		}
		idxByKey[k] = len(out)
		out = append(out, ov)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Well != out[j].Well {
			return out[i].Well < out[j].Well
		}
		return out[i].Layer < out[j].Layer
	})
	return out
}

func cloneMaterializeMeta(m *MaterializeMeta) *MaterializeMeta {
	if m == nil {
		return nil
	}
	cp := *m
	return &cp
}

// EffectivePinnedWellSet returns the uppercase set of wells protected by either
// legacy Plate.PinnedWells or a Stratum-2 CellOverride with Pinned == true.
func (p *Plate) EffectivePinnedWellSet() map[string]bool {
	out := map[string]bool{}
	if p == nil {
		return out
	}
	for _, w := range p.PinnedWells {
		if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
			out[uw] = true
		}
	}
	for _, ov := range p.Overrides {
		if ov.Pinned {
			if uw := strings.ToUpper(strings.TrimSpace(ov.Well)); uw != "" {
				out[uw] = true
			}
		}
	}
	return out
}
