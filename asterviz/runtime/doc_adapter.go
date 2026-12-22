package runtime

import (
	"errors"
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/docengine"
)

// ErrDocReadOnly is returned on any attempted mutation against $doc.* sources
// or a sealed ExecutionLedger.
var ErrDocReadOnly = errors.New("$doc.* and sealed execution ledgers are read-only")

// DocResolver provides strictly read-only resolution of $doc.<id>.<field> references.
// Implementations must return defensive copies and must never expose write paths
// into source AsterML documents or sealed ExecutionLedgers.
type DocResolver interface {
	ResolveDoc(id, field string) (any, bool)
}

// AsterDocAdapter is the canonical DocResolver over *asterdoc.Document,
// *asterdoc.SciGraph, and *asterdoc.Envelope. It is strictly read-only unless a
// live *docengine.Engine is attached via NewLiveDocAdapter or WithDocEngine.
type AsterDocAdapter struct {
	doc    *asterdoc.Document
	graph  *asterdoc.SciGraph
	env    *asterdoc.Envelope
	sealed bool
	engine *docengine.Engine
}

// NewAsterDocAdapter constructs a read-only adapter over parsed AsterML artifacts.
// Any of doc, graph, or env may be nil.
func NewAsterDocAdapter(doc *asterdoc.Document, graph *asterdoc.SciGraph, env *asterdoc.Envelope) *AsterDocAdapter {
	sealed := false
	if env != nil && env.Frontmatter.Seal != nil {
		sealed = strings.TrimSpace(env.Frontmatter.Seal.ExecutionSHA256) != "" ||
			strings.TrimSpace(env.Frontmatter.Seal.DesignSHA256) != ""
	}
	return &AsterDocAdapter{
		doc:    doc,
		graph:  graph,
		env:    env,
		sealed: sealed,
	}
}

// NewLiveDocAdapter constructs an AsterDocAdapter backed by a live *docengine.Engine
// so reads reflect the latest EvalSnapshot and WriteDoc routes through eng.ApplyTx.
func NewLiveDocAdapter(eng *docengine.Engine) *AsterDocAdapter {
	a := &AsterDocAdapter{engine: eng}
	if eng != nil {
		a.sealed = eng.IsSealed()
		if snap := eng.Snapshot(); snap != nil {
			a.graph = snap.Graph
		}
	}
	return a
}

// WithDocEngine attaches a live *docengine.Engine to the adapter and returns it.
func (a *AsterDocAdapter) WithDocEngine(eng *docengine.Engine) *AsterDocAdapter {
	if a == nil {
		return NewLiveDocAdapter(eng)
	}
	a.engine = eng
	if eng != nil {
		a.sealed = eng.IsSealed()
	}
	return a
}

// IsSealed reports whether the wrapped Envelope or live DocEngine carries a tamper-evident seal.
func (a *AsterDocAdapter) IsSealed() bool {
	if a == nil {
		return false
	}
	if a.engine != nil {
		return a.engine.IsSealed()
	}
	return a.sealed
}

// WriteDoc rejects mutations when read-only, or routes through the attached live DocEngine.ApplyTx.
func (a *AsterDocAdapter) WriteDoc(id, field string, val any) error {
	if a != nil && a.IsSealed() {
		return fmt.Errorf("%w: envelope is sealed (target $doc.%s.%s)", ErrDocReadOnly, id, field)
	}
	if strings.EqualFold(id, "ledger") || strings.EqualFold(id, "execution") || strings.EqualFold(id, "exec") {
		return fmt.Errorf("%w: execution ledger is immutable (target $doc.%s.%s)", ErrDocReadOnly, id, field)
	}
	if a == nil || a.engine == nil {
		return fmt.Errorf("%w: target $doc.%s.%s", ErrDocReadOnly, id, field)
	}

	var cmd docengine.TxCommand
	switch {
	case id == "param":
		num, ok := asterdoc.NumericValue(val)
		if !ok {
			if m, isMap := val.(map[string]any); isMap {
				if n, nOK := asterdoc.NumericValue(m["value"]); nOK {
					u, _ := m["unit"].(string)
					cmd = docengine.SetRuleParamCmd{Key: field, Value: asterdoc.QuantityVal{Value: n, Unit: u}}
				}
			}
			if cmd == nil {
				return fmt.Errorf("live WriteDoc($doc.param.%s) expects numeric value or {value, unit}, got %T", field, val)
			}
		} else {
			cmd = docengine.SetRuleParamCmd{Key: field, Value: asterdoc.QuantityVal{Value: num}}
		}
	case strings.HasPrefix(field, "override."):
		parts := strings.SplitN(strings.TrimPrefix(field, "override."), ".", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return fmt.Errorf("live WriteDoc($doc.%s.%s) expected override.<WELL>.<layer>", id, field)
		}
		cmd = docengine.SetCellOverrideCmd{
			PlateID: id,
			Well:    parts[0],
			Layer:   parts[1],
			Value:   fmt.Sprint(val),
			Pin:     true,
		}
	default:
		return fmt.Errorf("%w: unsupported live write target $doc.%s.%s", ErrDocReadOnly, id, field)
	}

	_, err := a.engine.ApplyTx(docengine.TxRequest{
		ExpectRev: a.engine.Rev(),
		Author:    "human",
		Mode:      "design",
		Commands:  []docengine.TxCommand{cmd},
	})
	return err
}

// ResolveRef parses "$doc.<id>.<field>" and resolves it read-only.
func (a *AsterDocAdapter) ResolveRef(ref string) (any, bool) {
	id, field, ok := splitDocRef(ref)
	if !ok {
		return nil, false
	}
	return a.ResolveDoc(id, field)
}

// ResolveDoc resolves $doc.<id>.<field> against live DocEngine snapshots (when attached),
// frontmatter, execution ledger, SciGraph nodes, and raw AsterDoc modules.
func (a *AsterDocAdapter) ResolveDoc(id, field string) (any, bool) {
	if a == nil || id == "" || field == "" {
		return nil, false
	}

	activeGraph := a.graph
	var liveSnap *docengine.EvalSnapshot
	if a.engine != nil {
		liveSnap = a.engine.Snapshot()
		if liveSnap != nil && liveSnap.Graph != nil {
			activeGraph = liveSnap.Graph
		}
		// Live DocEngine $doc.param.<key> and $doc.derived.<key> reads.
		if id == "param" {
			if liveSnap != nil {
				if v, ok := liveSnap.Derived["param."+field]; ok {
					return cloneValue(v), true
				}
			}
		}
		if id == "derived" && liveSnap != nil {
			if v, ok := liveSnap.Derived[field]; ok {
				return cloneValue(v), true
			}
		}
		// Live plate provenance and scope_count(<g1,g2>) resolution.
		if liveSnap != nil && strings.HasPrefix(field, "scope_count(") && strings.HasSuffix(field, ")") {
			inner := strings.TrimSuffix(strings.TrimPrefix(field, "scope_count("), ")")
			var groups []string
			for _, g := range strings.Split(inner, ",") {
				if tg := strings.TrimSpace(g); tg != "" {
					groups = append(groups, tg)
				}
			}
			if cnt, ok := activeGraph.ResolvePlateGroupWellsCount(id, groups); ok {
				return cnt, true
			}
		}
		if liveSnap != nil && field == "provenance" {
			out := map[string]asterdoc.CellProvenance{}
			prefix := id + ":"
			for k, v := range liveSnap.Provenance {
				if strings.HasPrefix(k, prefix) {
					out[k] = v
				}
			}
			return out, len(out) > 0
		}
		if liveSnap != nil && strings.HasPrefix(field, "provenance.") {
			parts := strings.SplitN(strings.TrimPrefix(field, "provenance."), ".", 2)
			if len(parts) == 2 {
				key := id + ":" + strings.ToUpper(strings.TrimSpace(parts[0])) + ":" + strings.ToLower(strings.TrimSpace(parts[1]))
				if p, ok := liveSnap.Provenance[key]; ok {
					return p, true
				}
			}
			return nil, false
		}
	}

	switch id {
	case "frontmatter", "meta":
		return a.resolveFrontmatter(field)
	case "ledger", "execution", "exec":
		return a.resolveLedger(field)
	case "graph":
		return a.resolveGraphMeta(field)
	case "calc":
		return a.resolveCalcPrefixed(field)
	}

	if activeGraph != nil {
		prev := a.graph
		a.graph = activeGraph
		defer func() { a.graph = prev }()
		if val, ok := a.resolveContainer(id, field); ok {
			return cloneValue(val), true
		}
		if val, ok := a.resolveGroup(id, field); ok {
			return cloneValue(val), true
		}
		if val, ok := a.resolveCalcOutput(id, field); ok {
			return cloneValue(val), true
		}
		if val, ok := a.resolveAllocation(id, field); ok {
			return cloneValue(val), true
		}
	}

	if a.doc != nil {
		if val, ok := a.resolveModule(id, field); ok {
			return cloneValue(val), true
		}
	}

	return nil, false
}

func (a *AsterDocAdapter) resolveFrontmatter(field string) (any, bool) {
	if a.env == nil {
		return nil, false
	}
	fm := a.env.Frontmatter
	switch field {
	case "asterml":
		return fm.AsterML, true
	case "id":
		return fm.ID, true
	case "title":
		return fm.Title, true
	case "scheduled_date", "date":
		return fm.ScheduledDate, true
	case "start_time":
		return fm.StartTime, true
	case "stage", "status":
		return fm.Stage, true
	case "tags":
		return cloneValue(fm.Tags), true
	case "repeat_of":
		return fm.RepeatOf, true
	case "plan_snapshot":
		return fm.PlanSnapshot, true
	case "sealed":
		return a.sealed, true
	case "design_sha256":
		if fm.Seal == nil {
			return "", true
		}
		return fm.Seal.DesignSHA256, true
	case "execution_sha256":
		if fm.Seal == nil {
			return "", true
		}
		return fm.Seal.ExecutionSHA256, true
	case "frozen_at":
		if fm.Seal == nil {
			return "", true
		}
		return fm.Seal.FrozenAt, true
	default:
		return nil, false
	}
}

func (a *AsterDocAdapter) resolveLedger(field string) (any, bool) {
	if a.env == nil || a.env.Execution == nil {
		return nil, false
	}
	exec := a.env.Execution
	switch {
	case field == "schema":
		return exec.Schema, true
	case field == "run_id":
		return exec.RunID, true
	case field == "design_sha256":
		return exec.DesignSHA256, true
	case field == "status":
		return exec.Status, true
	case field == "updated_at":
		return exec.UpdatedAt, true
	case field == "sealed":
		return a.sealed, true
	case field == "checks":
		return cloneStringMap(exec.Checks), true
	case strings.HasPrefix(field, "checks."):
		k := strings.TrimPrefix(field, "checks.")
		v, ok := exec.Checks[k]
		return v, ok
	case field == "actual_params":
		return cloneValue(exec.ActualParams), true
	case strings.HasPrefix(field, "actual_params."):
		v, ok := lookupNestedMap(exec.ActualParams, strings.TrimPrefix(field, "actual_params."))
		return cloneValue(v), ok
	case field == "timers":
		return cloneValue(exec.Timers), true
	case field == "readouts":
		return cloneValue(exec.Readouts), true
	case field == "assets":
		return cloneValue(exec.Assets), true
	case field == "deviations":
		return cloneValue(exec.Deviations), true
	default:
		return nil, false
	}
}

func (a *AsterDocAdapter) resolveGraphMeta(field string) (any, bool) {
	if a.graph == nil {
		return nil, false
	}
	g := a.graph
	switch field {
	case "source_hash":
		return g.SourceHash, true
	case "independent_n":
		if n, ok := g.EffectiveIndependentN(); ok {
			return n, true
		}
		return nil, false
	case "independent_n_known":
		return g.IndependentNKnown, true
	case "experimental_unit_independence":
		return g.ExperimentalUnitIndependence, true
	case "unit_status":
		return g.UnitStatus, true
	case "container_count":
		return len(g.Containers), true
	case "group_count":
		return len(g.Groups), true
	case "unit_count":
		return len(g.Units), true
	default:
		return nil, false
	}
}

func (a *AsterDocAdapter) resolveContainer(id, field string) (any, bool) {
	for i := range a.graph.Containers {
		c := &a.graph.Containers[i]
		if c.ID != id {
			continue
		}
		switch {
		case field == "id":
			return c.ID, true
		case field == "title":
			return c.Title, true
		case field == "topology":
			return c.Topology, true
		case field == "format":
			return c.Format, true
		case field == "rows":
			return c.Rows, true
		case field == "columns":
			return c.Columns, true
		case field == "assigned":
			return c.Assigned, true
		case field == "total_wells":
			return c.TotalWells, true
		case field == "well_count":
			if c.Rows > 0 && c.Columns > 0 {
				return c.Rows * c.Columns, true
			}
			if c.Format > 0 {
				return c.Format, true
			}
			return c.TotalWells, true
		case field == "sample_wells":
			return c.SampleWells, true
		case field == "blank_wells":
			return c.BlankWells, true
		case field == "excluded_wells":
			return c.ExcludedWells, true
		case field == "byte_offset":
			return c.ByteOffset, true
		case field == "group_wells":
			return cloneStringSliceMap(c.GroupWells), true
		case strings.HasPrefix(field, "group_wells."):
			gk := strings.TrimPrefix(field, "group_wells.")
			wells, ok := c.GroupWells[gk]
			if !ok {
				return nil, false
			}
			return append([]string(nil), wells...), true
		case field == "sample_by_well":
			return cloneStringMap(c.SampleByWell), true
		case strings.HasPrefix(field, "sample_by_well."):
			wk := strings.TrimPrefix(field, "sample_by_well.")
			s, ok := c.SampleByWell[wk]
			return s, ok
		}
	}
	return nil, false
}

func (a *AsterDocAdapter) resolveGroup(id, field string) (any, bool) {
	for i := range a.graph.Groups {
		g := &a.graph.Groups[i]
		if g.ID != id {
			continue
		}
		switch field {
		case "id":
			return g.ID, true
		case "name":
			return g.Name, true
		case "role":
			return g.Role, true
		case "condition":
			return g.Condition, true
		case "repeats":
			return g.Repeats, true
		case "independent_n":
			return g.IndependentN, true
		case "technical_repeats":
			return g.TechnicalRepeats, true
		}
	}
	return nil, false
}

func (a *AsterDocAdapter) resolveCalcPrefixed(field string) (any, bool) {
	idx := strings.IndexByte(field, '.')
	if idx <= 0 || idx >= len(field)-1 {
		return nil, false
	}
	return a.resolveCalcOutput(field[:idx], field[idx+1:])
}

func (a *AsterDocAdapter) resolveCalcOutput(moduleID, field string) (any, bool) {
	key := field
	sub := ""
	if idx := strings.IndexByte(field, '.'); idx > 0 {
		key = field[:idx]
		sub = field[idx+1:]
	}
	for i := range a.graph.CalcOutputs {
		co := &a.graph.CalcOutputs[i]
		if co.ModuleID != moduleID || co.Key != key {
			continue
		}
		switch sub {
		case "", "amount", "value":
			return co.Amount, true
		case "unit":
			return co.Unit, true
		case "label":
			return co.Label, true
		case "title":
			return co.Title, true
		case "is_formula":
			return co.IsFormula, true
		default:
			return nil, false
		}
	}
	return nil, false
}

func (a *AsterDocAdapter) resolveAllocation(id, field string) (any, bool) {
	for i := range a.graph.Allocations {
		al := &a.graph.Allocations[i]
		if al.ModuleID != id {
			continue
		}
		switch field {
		case "module_id":
			return al.ModuleID, true
		case "sample_count":
			return len(al.Model.Samples), true
		case "assay_count":
			return len(al.Model.Assays), true
		default:
			return nil, false
		}
	}
	return nil, false
}

func (a *AsterDocAdapter) resolveModule(id, field string) (any, bool) {
	m, ok := findModuleByID(a.doc.Modules, id)
	if !ok {
		return nil, false
	}
	switch field {
	case "id":
		return m.ID, true
	case "kind":
		return m.Kind, true
	case "schema":
		return m.Schema, true
	}
	if m.Plate != nil {
		switch field {
		case "well_count":
			if m.Plate.Rows > 0 && m.Plate.Columns > 0 {
				return m.Plate.Rows * m.Plate.Columns, true
			}
			if m.Plate.Format > 0 {
				return m.Plate.Format, true
			}
		case "format":
			return m.Plate.Format, true
		case "rows":
			return m.Plate.Rows, true
		case "columns":
			return m.Plate.Columns, true
		case "assay":
			return m.Plate.Assay, true
		case "timepoint":
			return m.Plate.Timepoint, true
		case "title":
			return m.Plate.Title, true
		case "groups":
			return cloneStringSliceMap(m.Plate.Groups), true
		case "roles":
			return cloneStringMap(m.Plate.Roles), true
		case "samples":
			return cloneStringMap(m.Plate.Samples), true
		case "excluded_wells":
			return append([]string(nil), m.Plate.ExcludedWells...), true
		case "pinned_wells":
			return append([]string(nil), m.Plate.PinnedWells...), true
		}
	}
	if m.Data != nil {
		return lookupNestedMap(m.Data, field)
	}
	return nil, false
}

func findModuleByID(modules []asterdoc.Module, id string) (asterdoc.Module, bool) {
	for _, m := range modules {
		if m.ID == id {
			return m, true
		}
		if m.Kind == "step" && m.Data != nil {
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range rawBlocks {
					bm, ok := raw.(map[string]any)
					if !ok {
						continue
					}
					bid, _ := bm["id"].(string)
					if bid == id {
						kind, _ := bm["kind"].(string)
						schema := 1
						if s, ok := bm["schema"].(int); ok && s > 0 {
							schema = s
						} else if sf, ok := bm["schema"].(float64); ok && sf > 0 {
							schema = int(sf)
						}
						return asterdoc.Module{
							Kind:   kind,
							ID:     bid,
							Schema: schema,
							Data:   bm,
						}, true
					}
				}
			}
		}
	}
	return asterdoc.Module{}, false
}

// MapDocResolver is a lightweight read-only DocResolver backed by nested maps.
// All returned values are deep-cloned to enforce read-only semantics.
type MapDocResolver map[string]map[string]any

// ResolveDoc implements DocResolver.
func (m MapDocResolver) ResolveDoc(id, field string) (any, bool) {
	if m == nil {
		return nil, false
	}
	entry, ok := m[id]
	if !ok || entry == nil {
		return nil, false
	}
	if v, ok := entry[field]; ok {
		return cloneValue(v), true
	}
	v, ok := lookupNestedMap(entry, field)
	if !ok {
		return nil, false
	}
	return cloneValue(v), true
}

func splitDocRef(ref string) (id, field string, ok bool) {
	if !strings.HasPrefix(ref, "$doc.") {
		return "", "", false
	}
	rest := strings.TrimPrefix(ref, "$doc.")
	idx := strings.IndexByte(rest, '.')
	if idx <= 0 || idx >= len(rest)-1 {
		return "", "", false
	}
	return rest[:idx], rest[idx+1:], true
}

func lookupNestedMap(root map[string]any, dotted string) (any, bool) {
	if root == nil || dotted == "" {
		return nil, false
	}
	if v, ok := root[dotted]; ok {
		return v, true
	}
	parts := strings.Split(dotted, ".")
	var cur any = root
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := m[p]
		if !exists {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

func cloneStringMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func cloneStringSliceMap(m map[string][]string) map[string][]string {
	if m == nil {
		return nil
	}
	out := make(map[string][]string, len(m))
	for k, v := range m {
		out[k] = append([]string(nil), v...)
	}
	return out
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if x == nil {
			return nil
		}
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = cloneValue(val)
		}
		return out
	case map[string]string:
		return cloneStringMap(x)
	case map[string][]string:
		return cloneStringSliceMap(x)
	case []any:
		if x == nil {
			return nil
		}
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = cloneValue(item)
		}
		return out
	case []map[string]any:
		if x == nil {
			return nil
		}
		out := make([]map[string]any, len(x))
		for i, item := range x {
			out[i], _ = cloneValue(item).(map[string]any)
		}
		return out
	case []string:
		if x == nil {
			return nil
		}
		return append([]string(nil), x...)
	case []float64:
		if x == nil {
			return nil
		}
		return append([]float64(nil), x...)
	case []int:
		if x == nil {
			return nil
		}
		return append([]int(nil), x...)
	default:
		return v
	}
}
