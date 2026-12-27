package docengine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
)

type cachedVal struct {
	inputDigest string
	output      any
	prov        map[string]asterdoc.CellProvenance
}

type txRecord struct {
	beforeSource string
	afterSource  string
}

// Engine is the single authoritative reactive document engine (SciGraph v2).
// Pure Go, zero UI imports, zero disk I/O.
type Engine struct {
	mu     sync.RWMutex
	rev    uint64
	source string
	env    *asterdoc.Envelope
	doc    *asterdoc.Document
	sealed bool

	params       map[string]asterdoc.QuantityVal
	plates       map[string]*asterdoc.Plate
	plateOwners  map[string]string // plateID -> owner step ID ("" if top-level)
	calcs        map[string]asterdoc.Module
	calcOwners   map[string]string

	nodes     map[string]*GraphNode
	adj       map[string][]string // upstream -> downstream sorted list
	topoOrder []string            // cached Kahn topological order
	cache     map[string]cachedVal

	baseGraph    *asterdoc.SciGraph
	baseDiags    []asterdoc.ScientificDiagnostic
	lastSnapshot *EvalSnapshot

	activeDrag  *DragSession
	undoStack   []txRecord
	redoStack   []txRecord
	idemResults map[string]*TxResult
}

var (
	reRefParam = regexp.MustCompile(`[\$@](?:param|doc)\.([A-Za-z0-9_]+)`)
	reRefCalc  = regexp.MustCompile(`@calc\.([A-Za-z0-9_-]+)\.([A-Za-z0-9_]+)`)
	reRefPlate = regexp.MustCompile(`@plate\.([A-Za-z0-9_-]+)\.`)
)

// New parses an AsterML source string, compiles the unified Kahn DAG, detects cycles,
// and performs the initial full evaluation snapshot.
func New(source string) (*Engine, error) {
	e := &Engine{
		rev:         1,
		cache:       map[string]cachedVal{},
		idemResults: map[string]*TxResult{},
	}
	if err := e.loadSource(source, true); err != nil {
		return nil, err
	}
	return e, nil
}

// Snapshot returns the latest immutable read snapshot.
func (e *Engine) Snapshot() *EvalSnapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.lastSnapshot
}

// Rev returns the current monotonic committed revision.
func (e *Engine) Rev() uint64 {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.rev
}

// Source returns the canonical serialized .md scientific note source string.
func (e *Engine) Source() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.source
}

// Document returns the current parsed *asterdoc.Document matching Source().
// Callers must treat it as read-only or clone before mutating.
func (e *Engine) Document() *asterdoc.Document {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.doc
}

// SyncExternalSource reconciles an external or host Undo/Redo markdown source
// update while preserving this Engine instance, updating source/doc/rev safely,
// and recomputing the EvalSnapshot against the new source.
func (e *Engine) SyncExternalSource(source string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if source == e.source {
		return nil
	}
	prevSource := e.source
	prevEnv := e.env
	prevDoc := e.doc
	prevSealed := e.sealed
	prevParams := e.params
	prevPlates := e.plates
	prevPlateOwners := e.plateOwners
	prevCalcs := e.calcs
	prevCalcOwners := e.calcOwners
	prevNodes := e.nodes
	prevAdj := e.adj
	prevTopo := e.topoOrder
	prevCache := e.cache
	prevBaseGraph := e.baseGraph
	prevBaseDiags := e.baseDiags
	prevSnap := e.lastSnapshot

	if err := e.loadSource(source, false); err != nil {
		e.source = prevSource
		e.env = prevEnv
		e.doc = prevDoc
		e.sealed = prevSealed
		e.params = prevParams
		e.plates = prevPlates
		e.plateOwners = prevPlateOwners
		e.calcs = prevCalcs
		e.calcOwners = prevCalcOwners
		e.nodes = prevNodes
		e.adj = prevAdj
		e.topoOrder = prevTopo
		e.cache = prevCache
		e.baseGraph = prevBaseGraph
		e.baseDiags = prevBaseDiags
		e.lastSnapshot = prevSnap
		return err
	}
	e.rev++
	if e.lastSnapshot != nil {
		e.lastSnapshot.Rev = e.rev
	}
	e.undoStack = nil
	e.redoStack = nil
	if e.activeDrag != nil {
		e.activeDrag.closed = true
		e.activeDrag.lastCmd = nil
		e.activeDrag = nil
	}
	return nil
}

// IsSealed reports whether the document carries a Stratum-3 cryptographic seal.
func (e *Engine) IsSealed() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.sealed
}

// UndoCount returns the number of committed Undo steps available.
func (e *Engine) UndoCount() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.undoStack)
}

func isEnvelopeSealed(env *asterdoc.Envelope) bool {
	if env == nil || env.Frontmatter.Seal == nil {
		return false
	}
	return strings.TrimSpace(env.Frontmatter.Seal.DesignSHA256) != "" ||
		strings.TrimSpace(env.Frontmatter.Seal.ExecutionSHA256) != ""
}

func (e *Engine) loadSource(source string, clearCache bool) error {
	env, envErr := asterdoc.ParseEnvelope(source)
	if envErr != nil {
		env = nil
	}
	doc, err := asterdoc.Parse(source)
	if err != nil {
		return err
	}
	e.source = source
	e.env = env
	e.doc = doc
	e.sealed = isEnvelopeSealed(env)

	e.extractEntities(doc, env)
	if err := e.compileDAG(); err != nil {
		return err
	}
	if clearCache {
		e.cache = map[string]cachedVal{}
	}
	e.baseGraph = asterdoc.BuildSciGraph(doc)
	e.baseDiags = asterdoc.DiagnoseDocument(doc, e.baseGraph)

	snap, err := e.evaluate(nil, nil, nil, false)
	if err != nil {
		return err
	}
	e.lastSnapshot = snap
	return nil
}

func (e *Engine) extractEntities(doc *asterdoc.Document, env *asterdoc.Envelope) {
	e.params = map[string]asterdoc.QuantityVal{}
	e.plates = map[string]*asterdoc.Plate{}
	e.plateOwners = map[string]string{}
	e.calcs = map[string]asterdoc.Module{}
	e.calcOwners = map[string]string{}

	extractMod := func(m asterdoc.Module, owner string) {
		switch m.Kind {
		case "param_table":
			rows, _ := m.Data["rows"].([]any)
			for _, raw := range rows {
				rm, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				k := strings.TrimSpace(fmt.Sprint(rm["key"]))
				if k == "" || k == "<nil>" {
					continue
				}
				unit := ""
				if u, ok := rm["unit"].(string); ok {
					unit = strings.TrimSpace(u)
				}
				if n, ok := asterdoc.NumericValue(rm["value"]); ok {
					e.params[k] = asterdoc.QuantityVal{Value: n, Unit: unit}
				}
				if act, ok := asterdoc.NumericValue(rm["actual"]); ok {
					e.params[k] = asterdoc.QuantityVal{Value: act, Unit: unit}
				}
			}
		case "plate":
			if m.Plate != nil {
				e.plates[m.ID] = clonePlate(m.Plate)
				e.plateOwners[m.ID] = owner
			} else if m.Data != nil {
				if p := decodePlateFromMap(m.Data); p != nil && p.ID != "" {
					e.plates[p.ID] = p
					e.plateOwners[p.ID] = owner
				}
			}
		case "calculator":
			if strings.TrimSpace(m.ID) != "" {
				e.calcs[m.ID] = m
				e.calcOwners[m.ID] = owner
			}
		}
	}

	for _, m := range doc.Modules {
		extractMod(m, "")
		if m.Kind == "step" && m.Data != nil {
			if rawBlks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range rawBlks {
					bm, ok := rb.(map[string]any)
					if !ok {
						continue
					}
					bid, _ := bm["id"].(string)
					kind, _ := bm["kind"].(string)
					extractMod(asterdoc.Module{Kind: kind, ID: bid, Schema: 1, Data: bm}, m.ID)
				}
			}
		}
	}

	// Overlay Stratum-3 ExecutionLedger actual_params into live param view.
	if env != nil && env.Execution != nil && env.Execution.ActualParams != nil {
		for k, raw := range env.Execution.ActualParams {
			if n, ok := asterdoc.NumericValue(raw); ok {
				prev := e.params[k]
				prev.Value = n
				e.params[k] = prev
			} else if m, ok := raw.(map[string]any); ok {
				if n, ok := asterdoc.NumericValue(m["value"]); ok {
					u, _ := m["unit"].(string)
					if u == "" {
						u = e.params[k].Unit
					}
					e.params[k] = asterdoc.QuantityVal{Value: n, Unit: u}
				}
			}
		}
	}
}

func decodePlateFromMap(data map[string]any) *asterdoc.Plate {
	if data == nil {
		return nil
	}
	p := &asterdoc.Plate{
		Kind:          mapString(data, "kind"),
		ID:            mapString(data, "id"),
		Schema:        mapInt(data, "schema"),
		Title:         mapString(data, "title"),
		Format:        mapInt(data, "format"),
		Topology:      mapString(data, "topology"),
		Rows:          mapInt(data, "rows"),
		Columns:       mapInt(data, "columns"),
		Assay:         mapString(data, "assay"),
		Timepoint:     mapString(data, "timepoint"),
		SampleLinkage: mapString(data, "sample_linkage"),
		Groups:        mapStringSliceMap(data["groups"]),
		Samples:       mapStringMap(data["samples"]),
		Replicates:    mapStringIntMap(data["replicates"]),
		Roles:         mapStringMap(data["roles"]),
		Factors:       mapNestedStringMap(data["factors"]),
		Layers:        mapNestedStringMap(data["layers"]),
		ExcludedWells: mapStringSlice(data["excluded_wells"]),
		PinnedWells:   mapStringSlice(data["pinned_wells"]),
		FillOps:       decodeFillOpsFromAny(data["fill_ops"]),
		Overrides:     decodeCellOverridesFromAny(data["overrides"]),
		CacheMeta:     decodeMaterializeMetaFromAny(data["cache_meta"]),
	}
	return p
}

func mapString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func mapInt(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	if n, ok := asterdoc.NumericValue(v); ok {
		return int(n)
	}
	return 0
}

func mapBool(m map[string]any, key string) (bool, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return false, false
	}
	if b, ok := v.(bool); ok {
		return b, true
	}
	return false, false
}

func mapStringSlice(raw any) []string {
	if raw == nil {
		return nil
	}
	switch s := raw.(type) {
	case []string:
		out := make([]string, len(s))
		copy(out, s)
		return out
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			if item == nil {
				out = append(out, "")
				continue
			}
			if str, ok := item.(string); ok {
				out = append(out, str)
			} else {
				out = append(out, fmt.Sprint(item))
			}
		}
		return out
	default:
		return nil
	}
}

func mapStringMap(raw any) map[string]string {
	if raw == nil {
		return nil
	}
	switch m := raw.(type) {
	case map[string]string:
		out := make(map[string]string, len(m))
		for k, v := range m {
			out[k] = v
		}
		return out
	case map[string]any:
		out := make(map[string]string, len(m))
		for k, v := range m {
			if v == nil {
				out[k] = ""
			} else if str, ok := v.(string); ok {
				out[k] = str
			} else {
				out[k] = fmt.Sprint(v)
			}
		}
		return out
	default:
		return nil
	}
}

func mapStringIntMap(raw any) map[string]int {
	if raw == nil {
		return nil
	}
	switch m := raw.(type) {
	case map[string]int:
		out := make(map[string]int, len(m))
		for k, v := range m {
			out[k] = v
		}
		return out
	case map[string]any:
		out := make(map[string]int, len(m))
		for k, v := range m {
			if n, ok := asterdoc.NumericValue(v); ok {
				out[k] = int(n)
			}
		}
		return out
	default:
		return nil
	}
}

func mapStringSliceMap(raw any) map[string][]string {
	if raw == nil {
		return nil
	}
	switch m := raw.(type) {
	case map[string][]string:
		out := make(map[string][]string, len(m))
		for k, v := range m {
			cp := make([]string, len(v))
			copy(cp, v)
			out[k] = cp
		}
		return out
	case map[string]any:
		out := make(map[string][]string, len(m))
		for k, v := range m {
			out[k] = mapStringSlice(v)
		}
		return out
	default:
		return nil
	}
}

func mapNestedStringMap(raw any) map[string]map[string]string {
	if raw == nil {
		return nil
	}
	switch m := raw.(type) {
	case map[string]map[string]string:
		out := make(map[string]map[string]string, len(m))
		for k, v := range m {
			out[k] = mapStringMap(v)
		}
		return out
	case map[string]any:
		out := make(map[string]map[string]string, len(m))
		for k, v := range m {
			if sub := mapStringMap(v); sub != nil {
				out[k] = sub
			}
		}
		return out
	default:
		return nil
	}
}

func decodeFillOpsFromAny(raw any) []asterdoc.FillOp {
	slice, ok := raw.([]any)
	if !ok {
		if typed, ok := raw.([]asterdoc.FillOp); ok {
			out := make([]asterdoc.FillOp, len(typed))
			copy(out, typed)
			return out
		}
		return nil
	}
	out := make([]asterdoc.FillOp, 0, len(slice))
	for _, item := range slice {
		m, ok := item.(map[string]any)
		if !ok {
			if op, ok := item.(asterdoc.FillOp); ok {
				out = append(out, op)
			}
			continue
		}
		op := asterdoc.FillOp{
			ID:      mapString(m, "id"),
			Kind:    mapString(m, "kind"),
			Wells:   mapStringSlice(m["wells"]),
			GroupID: mapString(m, "group_id"),
			Layer:   mapString(m, "layer"),
			TopRef:  mapString(m, "top_ref"),
			Unit:    mapString(m, "unit"),
		}
		if f, ok := asterdoc.NumericValue(m["factor"]); ok {
			op.Factor = f
		}
		if b, ok := mapBool(m, "include_zero"); ok {
			op.Include0 = b
		}
		if b, ok := mapBool(m, "enabled"); ok {
			op.Enabled = &b
		}
		if tv, ok := m["top_val"].(map[string]any); ok {
			q := &asterdoc.QuantityVal{Unit: mapString(tv, "unit")}
			if n, ok := asterdoc.NumericValue(tv["value"]); ok {
				q.Value = n
			}
			op.TopVal = q
		}
		if pm, ok := m["params"].(map[string]any); ok {
			cp := make(map[string]any, len(pm))
			for k, v := range pm {
				cp[k] = v
			}
			op.Params = cp
		}
		out = append(out, op)
	}
	return out
}

func decodeCellOverridesFromAny(raw any) []asterdoc.CellOverride {
	slice, ok := raw.([]any)
	if !ok {
		if typed, ok := raw.([]asterdoc.CellOverride); ok {
			out := make([]asterdoc.CellOverride, len(typed))
			copy(out, typed)
			return out
		}
		return nil
	}
	out := make([]asterdoc.CellOverride, 0, len(slice))
	for _, item := range slice {
		m, ok := item.(map[string]any)
		if !ok {
			if ov, ok := item.(asterdoc.CellOverride); ok {
				out = append(out, ov)
			}
			continue
		}
		ov := asterdoc.CellOverride{
			Well:      mapString(m, "well"),
			Layer:     mapString(m, "layer"),
			Value:     mapString(m, "value"),
			Reason:    mapString(m, "reason"),
			Author:    mapString(m, "author"),
			UpdatedAt: mapString(m, "updated_at"),
			Supersede: mapString(m, "supersedes_op"),
		}
		if b, ok := mapBool(m, "pinned"); ok {
			ov.Pinned = b
		}
		out = append(out, ov)
	}
	return out
}

func decodeMaterializeMetaFromAny(raw any) *asterdoc.MaterializeMeta {
	if raw == nil {
		return nil
	}
	if mm, ok := raw.(*asterdoc.MaterializeMeta); ok && mm != nil {
		cp := *mm
		return &cp
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	meta := &asterdoc.MaterializeMeta{
		EngineVersion: mapString(m, "engine_version"),
		SolverDigest:  mapString(m, "solver_digest"),
	}
	if b, ok := mapBool(m, "dirty"); ok {
		meta.Dirty = b
	}
	return meta
}

func (e *Engine) compileDAG() error {
	nodes := map[string]*GraphNode{}
	addNode := func(n *GraphNode) {
		sort.Strings(n.Deps)
		n.Deps = dedupStrings(n.Deps)
		nodes[n.ID] = n
	}

	// 1. DocParam nodes.
	for k := range e.params {
		addNode(&GraphNode{ID: paramNodeID(k), Kind: NodeDocParam, Locked: e.sealed})
	}

	// 2. GroupTable nodes.
	if e.doc != nil {
		for _, g := range e.doc.GroupList() {
			addNode(&GraphNode{ID: groupNodeID(g.ID), Kind: NodeGroupTable, Locked: e.sealed})
		}
	}

	// 3. Container (plate) nodes depending on referenced $param.* and group_id.
	for pid, p := range e.plates {
		var deps []string
		for _, op := range p.FillOps {
			if !op.IsEnabled() {
				continue
			}
			if ref := strings.TrimSpace(op.TopRef); ref != "" {
				key := strings.TrimPrefix(strings.TrimPrefix(ref, "$param."), "@param.")
				if key != "" && nodes[paramNodeID(key)] != nil {
					deps = append(deps, paramNodeID(key))
				}
			}
			if op.GroupID != "" && nodes[groupNodeID(op.GroupID)] != nil {
				deps = append(deps, groupNodeID(op.GroupID))
			}
		}
		addNode(&GraphNode{ID: plateNodeID(pid), Kind: NodeContainer, Deps: deps, Locked: e.sealed})
	}

	// 4. Solver (calculator) nodes depending on target_ref container, @plate.*, @param.*, and @calc.*.
	for cid, m := range e.calcs {
		var deps []string
		if tref := extractTargetRef(m.Data); tref != nil && tref.ContainerID != "" {
			if _, ok := e.plates[tref.ContainerID]; ok {
				deps = append(deps, plateNodeID(tref.ContainerID))
			}
		}
		rawBytes, _ := json.Marshal(m.Data)
		rawStr := string(rawBytes)
		for _, match := range reRefParam.FindAllStringSubmatch(rawStr, -1) {
			if len(match) >= 2 && nodes[paramNodeID(match[1])] != nil {
				deps = append(deps, paramNodeID(match[1]))
			}
		}
		for _, match := range reRefPlate.FindAllStringSubmatch(rawStr, -1) {
			if len(match) >= 2 {
				if _, ok := e.plates[match[1]]; ok {
					deps = append(deps, plateNodeID(match[1]))
				}
			}
		}
		for _, match := range reRefCalc.FindAllStringSubmatch(rawStr, -1) {
			if len(match) >= 2 {
				if _, ok := e.calcs[match[1]]; ok {
					deps = append(deps, calcNodeID(match[1]))
				}
			}
		}
		addNode(&GraphNode{
			ID:      calcNodeID(cid),
			Kind:    NodeSolver,
			Deps:    deps,
			ByteOff: m.Start,
			Solver:  solverKindForMode(fmt.Sprint(m.Data["mode"])),
			Locked:  e.sealed,
		})
	}

	// 5. Diagnostic readiness node depends on all containers and solvers.
	var diagDeps []string
	for pid := range e.plates {
		diagDeps = append(diagDeps, plateNodeID(pid))
	}
	for cid := range e.calcs {
		diagDeps = append(diagDeps, calcNodeID(cid))
	}
	addNode(&GraphNode{ID: diagNodeID("readiness"), Kind: NodeDiagnostic, Deps: diagDeps, Locked: true})

	// Build adjacency list and run Kahn topological sort + 3-color DFS cycle check.
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	inDeg := make(map[string]int, len(ids))
	adj := make(map[string][]string, len(ids))
	for _, id := range ids {
		inDeg[id] = len(nodes[id].Deps)
		for _, dep := range nodes[id].Deps {
			adj[dep] = append(adj[dep], id)
		}
	}
	for _, id := range ids {
		sort.Strings(adj[id])
	}

	var queue []string
	for _, id := range ids {
		if inDeg[id] == 0 {
			queue = append(queue, id)
		}
	}
	sort.Strings(queue)

	order := make([]string, 0, len(ids))
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		order = append(order, cur)
		inserted := false
		for _, nxt := range adj[cur] {
			inDeg[nxt]--
			if inDeg[nxt] == 0 {
				queue = append(queue, nxt)
				inserted = true
			}
		}
		if inserted {
			sort.Strings(queue)
		}
	}

	if len(order) != len(ids) {
		cyc := findCyclePath(ids, nodes, inDeg)
		return &ErrGraphCycle{Path: cyc}
	}

	e.nodes = nodes
	e.adj = adj
	e.topoOrder = order
	return nil
}

func findCyclePath(sortedIDs []string, nodes map[string]*GraphNode, inDeg map[string]int) []string {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	color := make(map[string]int, len(sortedIDs))
	var stack []string
	pos := make(map[string]int, len(sortedIDs))

	var dfs func(u string) []string
	dfs = func(u string) []string {
		color[u] = visiting
		pos[u] = len(stack)
		stack = append(stack, u)
		for _, dep := range nodes[u].Deps {
			if inDeg[dep] <= 0 {
				continue
			}
			switch color[dep] {
			case visiting:
				start := pos[dep]
				cyc := append([]string(nil), stack[start:]...)
				cyc = append(cyc, dep)
				return cyc
			case unvisited:
				if found := dfs(dep); len(found) > 0 {
					return found
				}
			}
		}
		stack = stack[:len(stack)-1]
		delete(pos, u)
		color[u] = visited
		return nil
	}

	for _, id := range sortedIDs {
		if inDeg[id] > 0 && color[id] == unvisited {
			if found := dfs(id); len(found) > 0 {
				return found
			}
		}
	}
	return nil
}

func (e *Engine) computeDirtySubtree(seeds []string) map[string]bool {
	dirty := map[string]bool{}
	queue := make([]string, 0, len(seeds))
	for _, s := range seeds {
		if _, exists := e.nodes[s]; exists && !dirty[s] {
			dirty[s] = true
			queue = append(queue, s)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nxt := range e.adj[cur] {
			if !dirty[nxt] {
				dirty[nxt] = true
				queue = append(queue, nxt)
			}
		}
	}
	return dirty
}

func (e *Engine) evaluate(dirtySet map[string]bool, overlayParams map[string]asterdoc.QuantityVal, overlayPlates map[string]*asterdoc.Plate, ephemeral bool) (*EvalSnapshot, error) {
	start := time.Now()

	params := e.params
	if len(overlayParams) > 0 {
		params = make(map[string]asterdoc.QuantityVal, len(e.params)+len(overlayParams))
		for k, v := range e.params {
			params[k] = v
		}
		for k, v := range overlayParams {
			params[k] = v
		}
	}

	plates := e.plates
	if len(overlayPlates) > 0 {
		plates = make(map[string]*asterdoc.Plate, len(e.plates))
		for k, v := range e.plates {
			plates[k] = v
		}
		for k, v := range overlayPlates {
			plates[k] = v
		}
	}

	targetCache := e.cache
	if ephemeral {
		// Never mutate committed memo cache during DragSession preview.
		targetCache = make(map[string]cachedVal, len(e.cache))
		for k, v := range e.cache {
			targetCache[k] = v
		}
	}

	prov := map[string]asterdoc.CellProvenance{}
	solverOuts := map[string]any{}
	derived := map[string]any{}
	calcOutputs := map[string]float64{}

	for _, id := range e.topoOrder {
		node := e.nodes[id]
		if node == nil {
			continue
		}
		_, isCached := targetCache[id]
		needEval := dirtySet == nil || dirtySet[id] || !isCached

		switch node.Kind {
		case NodeDocParam:
			key := strings.TrimPrefix(id, "param:")
			q := params[key]
			digest := quickDigest(fmt.Sprintf("%v|%s", q.Value, q.Unit))
			if needEval || targetCache[id].inputDigest != digest {
				targetCache[id] = cachedVal{inputDigest: digest, output: q}
			}
			derived["param."+key] = q.Value

		case NodeContainer:
			pid := strings.TrimPrefix(id, "plate:")
			p := plates[pid]
			if p == nil {
				continue
			}
			digest := computeSolverDigest(p, params, EngineVersion)
			if !needEval || (isCached && targetCache[id].inputDigest == digest) {
				for k, v := range targetCache[id].prov {
					prov[k] = v
				}
				continue
			}
			mp, err := MaterializePlate(p, params, EngineVersion)
			if err != nil {
				return nil, err
			}
			targetCache[id] = cachedVal{
				inputDigest: mp.SolverDigest,
				output:      mp.Plate,
				prov:        mp.Provenance,
			}
			for k, v := range mp.Provenance {
				prov[k] = v
			}

		case NodeSolver:
			cid := strings.TrimPrefix(id, "calc:")
			m := e.calcs[cid]
			inDigest := e.solverInputDigest(m.Data, params, targetCache, calcOutputs)
			if !needEval || (isCached && targetCache[id].inputDigest == inDigest) {
				out := targetCache[id].output
				if out != nil {
					solverOuts[id] = out
					recordSolverDerived(cid, out, derived, calcOutputs)
				}
				continue
			}
			out := evalSolverNode(m.Data, params, targetCache)
			targetCache[id] = cachedVal{inputDigest: inDigest, output: out}
			solverOuts[id] = out
			recordSolverDerived(cid, out, derived, calcOutputs)

		case NodeDiagnostic:
			// Diagnostic list reuses cached baseDiags during ephemeral previews;
			// committed evaluations refresh baseDiags in loadSource.
		}
	}

	var srcHash string
	if e.baseGraph != nil {
		srcHash = e.baseGraph.SourceHash
	}
	diags := append([]asterdoc.ScientificDiagnostic(nil), e.baseDiags...)

	return &EvalSnapshot{
		Rev:         e.rev,
		SourceHash:  srcHash,
		Ephemeral:   ephemeral,
		Graph:       e.baseGraph,
		Provenance:  prov,
		SolverOuts:  solverOuts,
		Derived:     derived,
		Diagnostics: diags,
		EvalTime:    time.Since(start),
	}, nil
}

func (e *Engine) solverInputDigest(data map[string]any, params map[string]asterdoc.QuantityVal, cache map[string]cachedVal, calcOuts map[string]float64) string {
	var b strings.Builder
	b.WriteString(fmt.Sprint(data["mode"]))
	b.WriteByte('|')
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		q := params[k]
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(fmt.Sprintf("%.6g%s;", q.Value, q.Unit))
	}
	if tref := extractTargetRef(data); tref != nil && tref.ContainerID != "" {
		if cv, ok := cache[plateNodeID(tref.ContainerID)]; ok {
			b.WriteString("|plate:")
			b.WriteString(cv.inputDigest)
		}
	}
	if len(calcOuts) > 0 {
		ck := make([]string, 0, len(calcOuts))
		for k := range calcOuts {
			ck = append(ck, k)
		}
		sort.Strings(ck)
		for _, k := range ck {
			b.WriteString(k)
			b.WriteByte(':')
			b.WriteString(fmt.Sprintf("%.6g;", calcOuts[k]))
		}
	}
	return quickDigest(b.String())
}

func evalSolverNode(data map[string]any, params map[string]asterdoc.QuantityVal, cache map[string]cachedVal) any {
	mode := strings.ToLower(strings.TrimSpace(fmt.Sprint(data["mode"])))
	inMap, _ := data["inputs"].(map[string]any)
	resolveNum := func(key string, def float64) float64 {
		if inMap == nil {
			return def
		}
		raw, ok := inMap[key]
		if !ok {
			return def
		}
		if s, isStr := raw.(string); isStr {
			ts := strings.TrimSpace(s)
			if strings.HasPrefix(ts, "@param.") || strings.HasPrefix(ts, "$param.") {
				pk := strings.TrimPrefix(strings.TrimPrefix(ts, "@param."), "$param.")
				if q, exists := params[pk]; exists {
					return q.Value
				}
			}
		}
		if n, ok := asterdoc.NumericValue(raw); ok {
			return n
		}
		return def
	}

	switch mode {
	case "serial_dilution":
		top := resolveNum("top_conc", 0)
		df := resolveNum("dilution_factor", 2)
		steps := int(resolveNum("steps_count", 2))
		wellVol := resolveNum("target_step_volume_ul", resolveNum("well_vol_ul", 100))
		deadVol := resolveNum("dead_volume_ul", 20)
		reps := int(resolveNum("replicates", 1))
		if reps < 1 {
			reps = 1
		}
		unit := ""
		if inMap != nil {
			unit, _ = inMap["conc_unit"].(string)
		}
		sdMode := "minimal_waste"
		if inMap != nil {
			if m, ok := inMap["mode"].(string); ok && m != "" {
				sdMode = m
			}
		}
		return scimath.ComputeSerialDilution(scimath.SerialDilutionInput{
			TopConc:            top,
			ConcUnit:           unit,
			DilutionFactor:     df,
			Steps:              steps,
			TargetStepVolumeUL: wellVol,
			DeadVolumeUL:       deadVol,
			Replicates:         reps,
			Mode:               sdMode,
		})

	case "ratio_dilution", "simple_dilution":
		ratio := resolveNum("ratio_denom", 10)
		vol := resolveNum("volume_per_target_ul", 100)
		cnt := int(resolveNum("target_count", 0))
		over := resolveNum("overage_pct", 10)
		if tref := extractTargetRef(data); tref != nil && tref.ContainerID != "" && cnt == 0 {
			if cv, ok := cache[plateNodeID(tref.ContainerID)]; ok {
				if pl, ok := cv.output.(*asterdoc.Plate); ok && pl != nil {
					cnt = countPlateTargetWells(pl, tref)
				}
			}
		}
		return scimath.ComputeRatioDilution(scimath.RatioDilutionInput{
			RatioDenom:        ratio,
			VolumePerTargetUL: vol,
			TargetCount:       cnt,
			OveragePct:        over,
			Mode:              "simple_dilution",
		})

	case "cell_seeding":
		cells := resolveNum("target_cells_per_well", 10000)
		vol := resolveNum("volume_per_well_ul", 100)
		cnt := int(resolveNum("target_count", 1))
		over := resolveNum("overage_pct", 10)
		var stock *float64
		if inMap != nil {
			if n, ok := asterdoc.NumericValue(inMap["actual_stock_cells_per_ml"]); ok && n > 0 {
				stock = &n
			}
		}
		return scimath.ComputeCellSeeding(scimath.CellSeedingInput{
			TargetCellsPerWell:    cells,
			VolumePerWellUL:       vol,
			TargetWellCount:       cnt,
			OveragePct:            over,
			ActualStockCellsPerML: stock,
		})

	default:
		actuals := &asterdoc.CalcActualContext{Params: map[string]float64{}, ParamUnits: map[string]string{}}
		for k, q := range params {
			actuals.Params[k] = q.Value
			actuals.ParamUnits[k] = q.Unit
		}
		return asterdoc.EvalCalculatorWithActuals(nil, data, actuals)
	}
}

func countPlateTargetWells(p *asterdoc.Plate, tref *asterdoc.OperationTargetRef) int {
	if p == nil || tref == nil {
		return 0
	}
	excl := map[string]bool{}
	for _, w := range p.ExcludedWells {
		excl[strings.ToUpper(strings.TrimSpace(w))] = true
	}
	blank := map[string]bool{}
	for w, r := range p.Roles {
		if strings.EqualFold(strings.TrimSpace(r), "blank") {
			blank[strings.ToUpper(strings.TrimSpace(w))] = true
		}
	}
	seen := map[string]bool{}
	if len(tref.GroupIDs) > 0 {
		for _, g := range tref.GroupIDs {
			for _, w := range p.Groups[g] {
				uw := strings.ToUpper(strings.TrimSpace(w))
				if uw != "" && !excl[uw] && !blank[uw] {
					seen[uw] = true
				}
			}
		}
		return len(seen)
	}
	for _, ws := range p.Groups {
		for _, w := range ws {
			uw := strings.ToUpper(strings.TrimSpace(w))
			if uw != "" && !excl[uw] && !blank[uw] {
				seen[uw] = true
			}
		}
	}
	return len(seen)
}

func extractTargetRef(data map[string]any) *asterdoc.OperationTargetRef {
	if data == nil {
		return nil
	}
	raw := data["target_ref"]
	if raw == nil {
		if in, ok := data["inputs"].(map[string]any); ok {
			raw = in["target_ref"]
		}
	}
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return nil
	}
	ref := &asterdoc.OperationTargetRef{}
	if v, ok := m["container_id"].(string); ok {
		ref.ContainerID = strings.TrimSpace(v)
	}
	if v, ok := m["operation_id"].(string); ok {
		ref.OperationID = strings.TrimSpace(v)
	}
	if v, ok := m["scope"].(string); ok {
		ref.Scope = asterdoc.OperationTargetScope(strings.TrimSpace(v))
	}
	if rawG, ok := m["group_ids"].([]any); ok {
		for _, g := range rawG {
			if s, ok := g.(string); ok && strings.TrimSpace(s) != "" {
				ref.GroupIDs = append(ref.GroupIDs, strings.TrimSpace(s))
			}
		}
	} else if sg, ok := m["group_ids"].([]string); ok {
		ref.GroupIDs = append(ref.GroupIDs, sg...)
	}
	if rawW, ok := m["explicit_wells"].([]any); ok {
		for _, w := range rawW {
			if s, ok := w.(string); ok && strings.TrimSpace(s) != "" {
				ref.ExplicitWells = append(ref.ExplicitWells, strings.ToUpper(strings.TrimSpace(s)))
			}
		}
	} else if sw, ok := m["explicit_wells"].([]string); ok {
		ref.ExplicitWells = append(ref.ExplicitWells, sw...)
	}
	return ref
}

func solverKindForMode(mode string) SolverKind {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "serial_dilution":
		return SolverSerialDilution
	case "ratio_dilution", "simple_dilution":
		return SolverRatioPrep
	case "cell_seeding":
		return SolverCellSeeding
	case "mastermix":
		return SolverMastermix
	case "standard_curve":
		return SolverStandardCurve
	case "qc_gate":
		return SolverQCGate
	case "wb_membrane":
		return SolverWBMembrane
	default:
		return SolverFormulaRows
	}
}

// ApplyTx executes a batch of typed semantic commands atomically against the document.
func (e *Engine) ApplyTx(req TxRequest) (*TxResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if req.IdempotencyKey != "" {
		if prev, ok := e.idemResults[req.IdempotencyKey]; ok {
			return prev, nil
		}
	}

	if req.ExpectRev > 0 && req.ExpectRev != e.rev {
		err := &ErrRevConflict{ExpectRev: req.ExpectRev, ActualRev: e.rev}
		return &TxResult{Rev: e.rev, Applied: false, ConflictError: err}, err
	}

	policy := req.PinPolicy
	if policy == "" {
		policy = DefaultPinPolicy(req.Author)
	}
	isRunMode := strings.EqualFold(strings.TrimSpace(req.Mode), "run")

	// Validate guards before touching working copy.
	for _, cmd := range req.Commands {
		if e.sealed && cmd.RequiresEditMode() {
			err := &ErrSealedDesign{Target: cmd.CommandName()}
			return &TxResult{Rev: e.rev, Applied: false, ConflictError: err}, err
		}
		if isRunMode && cmd.RequiresEditMode() {
			err := &ErrModeLabShield{Mode: req.Mode, Command: cmd.CommandName()}
			return &TxResult{Rev: e.rev, Applied: false, ConflictError: err}, err
		}
	}

	workingSource := e.source
	workingDoc, err := asterdoc.Parse(workingSource)
	if err != nil {
		return nil, err
	}
	workingEnv, _ := asterdoc.ParseEnvelope(workingSource)

	workingParams := make(map[string]asterdoc.QuantityVal, len(e.params))
	for k, v := range e.params {
		workingParams[k] = v
	}
	workingPlates := make(map[string]*asterdoc.Plate, len(e.plates))
	for k, v := range e.plates {
		workingPlates[k] = clonePlate(v)
	}
	plateOwners := e.plateOwners

	dirtyPlates := map[string]bool{}
	var skippedAll []string
	addSkipped := func(ws []string) {
		seen := map[string]bool{}
		for _, s := range skippedAll {
			seen[s] = true
		}
		for _, w := range ws {
			if !seen[w] {
				seen[w] = true
				skippedAll = append(skippedAll, w)
			}
		}
	}

	// Apply commands sequentially onto working copy.
	for _, rawCmd := range req.Commands {
		switch cmd := rawCmd.(type) {
		case SetRuleParamCmd:
			if err := applySetRuleParam(&workingSource, &workingDoc, cmd); err != nil {
				return nil, err
			}
			workingParams[cmd.Key] = cmd.Value
			// Mark all plates referencing $param.<key> dirty for inline materialization.
			for pid, p := range workingPlates {
				for _, op := range p.FillOps {
					refKey := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(op.TopRef), "$param."), "@param.")
					if refKey == cmd.Key {
						dirtyPlates[pid] = true
					}
				}
			}

		case ApplyPlateFillOpCmd:
			p := workingPlates[cmd.PlateID]
			if p == nil {
				return nil, fmt.Errorf("plate %q not found", cmd.PlateID)
			}
			if policy == PolicyAbortOnPinned {
				if conflicts := checkFillOpPinnedConflicts(p, cmd.Op); len(conflicts) > 0 {
					cErr := &ErrPinnedWellConflict{PlateID: cmd.PlateID, Wells: conflicts, OpID: cmd.Op.ID}
					return &TxResult{Rev: e.rev, Applied: false, ConflictError: cErr}, cErr
				}
			}
			if cmd.ReplaceID != "" {
				replaced := false
				for i, existing := range p.FillOps {
					if existing.ID == cmd.ReplaceID {
						p.FillOps[i] = cmd.Op
						replaced = true
						break
					}
				}
				if !replaced {
					p.FillOps = append(p.FillOps, cmd.Op)
				}
			} else {
				updated := false
				if cmd.Op.ID != "" {
					for i, existing := range p.FillOps {
						if existing.ID == cmd.Op.ID {
							p.FillOps[i] = cmd.Op
							updated = true
							break
						}
					}
				}
				if !updated {
					p.FillOps = append(p.FillOps, cmd.Op)
				}
			}
			dirtyPlates[cmd.PlateID] = true

		case SetCellOverrideCmd:
			p := workingPlates[cmd.PlateID]
			if p == nil {
				return nil, fmt.Errorf("plate %q not found", cmd.PlateID)
			}
			uw := strings.ToUpper(strings.TrimSpace(cmd.Well))
			pinned := p.EffectivePinnedWellSet()
			if pinned[uw] && policy == PolicyAbortOnPinned {
				cErr := &ErrPinnedWellConflict{PlateID: cmd.PlateID, Wells: []string{uw}}
				return &TxResult{Rev: e.rev, Applied: false, ConflictError: cErr}, cErr
			}
			ov := asterdoc.CellOverride{
				Well:   uw,
				Layer:  strings.TrimSpace(cmd.Layer),
				Value:  strings.TrimSpace(cmd.Value),
				Pinned: cmd.Pin,
				Reason: strings.TrimSpace(cmd.Reason),
				Author: strings.TrimSpace(req.Author),
			}
			replaced := false
			for i, existing := range p.Overrides {
				if strings.EqualFold(existing.Well, ov.Well) && strings.EqualFold(existing.Layer, ov.Layer) {
					p.Overrides[i] = ov
					replaced = true
					break
				}
			}
			if !replaced {
				p.Overrides = append(p.Overrides, ov)
			}
			dirtyPlates[cmd.PlateID] = true

		case UnpinOverrideCmd:
			p := workingPlates[cmd.PlateID]
			if p == nil {
				return nil, fmt.Errorf("plate %q not found", cmd.PlateID)
			}
			uw := strings.ToUpper(strings.TrimSpace(cmd.Well))
			ul := strings.ToLower(strings.TrimSpace(cmd.Layer))
			keptOv := make([]asterdoc.CellOverride, 0, len(p.Overrides))
			for _, existing := range p.Overrides {
				if strings.EqualFold(existing.Well, uw) && (ul == "" || strings.EqualFold(existing.Layer, ul)) {
					continue
				}
				keptOv = append(keptOv, existing)
			}
			p.Overrides = keptOv
			// Remove from legacy PinnedWells if no remaining pinned override exists on that well.
			stillPinned := false
			for _, existing := range p.Overrides {
				if strings.EqualFold(existing.Well, uw) && existing.Pinned {
					stillPinned = true
					break
				}
			}
			if !stillPinned && len(p.PinnedWells) > 0 {
				keptPins := make([]string, 0, len(p.PinnedWells))
				for _, pw := range p.PinnedWells {
					if !strings.EqualFold(pw, uw) {
						keptPins = append(keptPins, pw)
					}
				}
				p.PinnedWells = keptPins
			}
			dirtyPlates[cmd.PlateID] = true

		case RebindTargetScopeCmd:
			if err := applyRebindTargetScope(&workingSource, &workingDoc, cmd); err != nil {
				return nil, err
			}

		case RecordActualParamCmd:
			var ledger asterdoc.ExecutionLedger
			if workingEnv != nil && workingEnv.Execution != nil {
				ledger = *workingEnv.Execution
			} else {
				ledger.Schema = 1
			}
			if ledger.ActualParams == nil {
				ledger.ActualParams = map[string]any{}
			}
			ledger.ActualParams[cmd.Key] = map[string]any{
				"value": cmd.Actual.Value,
				"unit":  cmd.Actual.Unit,
			}
			nextSrc, pErr := asterdoc.PatchEnvelopeExecution(workingSource, ledger)
			if pErr != nil {
				return nil, pErr
			}
			workingSource = nextSrc
			workingEnv, _ = asterdoc.ParseEnvelope(workingSource)
			workingDoc, _ = asterdoc.Parse(workingSource)

		case UpdateModuleCmd:
			mod, ownerStep := findModuleOwnerStep(workingDoc, cmd.ModuleID)
			if mod == nil {
				return nil, fmt.Errorf("module %q not found", cmd.ModuleID)
			}
			prevPlate := workingPlates[cmd.ModuleID]
			if mod.Kind == "plate" && prevPlate != nil && policy == PolicyAbortOnPinned {
				if conflicts := checkUpdateModulePinnedConflicts(prevPlate, cmd.Patch); len(conflicts) > 0 {
					cErr := &ErrPinnedWellConflict{PlateID: cmd.ModuleID, Wells: conflicts}
					return &TxResult{Rev: e.rev, Applied: false, ConflictError: cErr}, cErr
				}
			}
			var nextSrc string
			var uErr error
			if ownerStep != "" {
				nextSrc, uErr = asterdoc.UpdateStepBlockInSource(workingSource, ownerStep, cmd.ModuleID, cmd.Patch)
			} else {
				nextSrc, uErr = workingDoc.UpdateModule(cmd.ModuleID, cmd.Patch)
			}
			if uErr != nil {
				return nil, uErr
			}
			workingSource = nextSrc
			workingDoc, uErr = asterdoc.Parse(workingSource)
			if uErr != nil {
				return nil, uErr
			}
			switch mod.Kind {
			case "param_table":
				nextParams := extractParamsFromDoc(workingDoc, workingEnv)
				for k, v := range nextParams {
					if prev, ok := workingParams[k]; !ok || prev.Value != v.Value || prev.Unit != v.Unit {
						for pid, p := range workingPlates {
							for _, op := range p.FillOps {
								refKey := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(op.TopRef), "$param."), "@param.")
								if refKey == k {
									dirtyPlates[pid] = true
								}
							}
						}
					}
				}
				workingParams = nextParams
			case "plate":
				if updMod, updOwner := findModuleOwnerStep(workingDoc, cmd.ModuleID); updMod != nil {
					if updPlate := extractPlateFromModule(*updMod); updPlate != nil {
						workingPlates[cmd.ModuleID] = updPlate
						plateOwners[cmd.ModuleID] = updOwner
						if len(updPlate.FillOps) > 0 || len(updPlate.Overrides) > 0 {
							dirtyPlates[cmd.ModuleID] = true
						}
					}
				}
			}

		case TogglePinnedWellsCmd:
			p := workingPlates[cmd.PlateID]
			if p == nil {
				return nil, fmt.Errorf("plate %q not found", cmd.PlateID)
			}
			selected := normalizeUpperWells(cmd.Wells)
			if len(selected) == 0 {
				continue
			}
			curPinned := p.EffectivePinnedWellSet()
			allPinned := true
			for _, uw := range selected {
				if !curPinned[uw] {
					allPinned = false
					break
				}
			}
			if allPinned {
				selSet := make(map[string]bool, len(selected))
				for _, uw := range selected {
					selSet[uw] = true
				}
				keptPins := make([]string, 0, len(p.PinnedWells))
				for _, pw := range p.PinnedWells {
					if !selSet[strings.ToUpper(strings.TrimSpace(pw))] {
						keptPins = append(keptPins, pw)
					}
				}
				p.PinnedWells = keptPins
				keptOv := make([]asterdoc.CellOverride, 0, len(p.Overrides))
				for _, ov := range p.Overrides {
					if !selSet[strings.ToUpper(strings.TrimSpace(ov.Well))] {
						keptOv = append(keptOv, ov)
					}
				}
				p.Overrides = keptOv
			} else {
				pinSet := make(map[string]bool, len(p.PinnedWells)+len(selected))
				for _, pw := range p.PinnedWells {
					if uw := strings.ToUpper(strings.TrimSpace(pw)); uw != "" {
						pinSet[uw] = true
					}
				}
				for _, uw := range selected {
					pinSet[uw] = true
					// Promote existing overrides on this well to pinned.
					hasLayerOv := make(map[string]bool)
					for i := range p.Overrides {
						if strings.EqualFold(p.Overrides[i].Well, uw) {
							p.Overrides[i].Pinned = true
							hasLayerOv[strings.ToLower(strings.TrimSpace(p.Overrides[i].Layer))] = true
						}
					}
					// Snapshot materialized layer values into pinned overrides so provenance stays authoritative.
					for layer, lm := range p.Layers {
						ul := strings.ToLower(strings.TrimSpace(layer))
						if hasLayerOv[ul] {
							continue
						}
						if val, ok := lm[uw]; ok && strings.TrimSpace(val) != "" {
							p.Overrides = append(p.Overrides, asterdoc.CellOverride{
								Well:   uw,
								Layer:  layer,
								Value:  strings.TrimSpace(val),
								Pinned: true,
								Author: strings.TrimSpace(req.Author),
							})
							hasLayerOv[ul] = true
						}
					}
				}
				nextPins := make([]string, 0, len(pinSet))
				for uw := range pinSet {
					nextPins = append(nextPins, uw)
				}
				sort.Strings(nextPins)
				p.PinnedWells = nextPins
			}
			dirtyPlates[cmd.PlateID] = true

		default:
			return nil, fmt.Errorf("unsupported TxCommand %T", rawCmd)
		}
	}

	// Materialize all dirty plates and persist Stratum-1 + Stratum-2 inline into .md (Decision T1).
	plateIDs := make([]string, 0, len(dirtyPlates))
	for pid := range dirtyPlates {
		plateIDs = append(plateIDs, pid)
	}
	sort.Strings(plateIDs)
	for _, pid := range plateIDs {
		p := workingPlates[pid]
		mp, mErr := MaterializePlate(p, workingParams, EngineVersion)
		if mErr != nil {
			return nil, mErr
		}
		addSkipped(mp.SkippedPinned)
		props := plateToPatchProps(mp.Plate)
		var uErr error
		if owner := plateOwners[pid]; owner != "" {
			workingSource, uErr = asterdoc.UpdateStepBlockInSource(workingSource, owner, pid, props)
		} else {
			workingSource, uErr = workingDoc.UpdateModule(pid, props)
		}
		if uErr != nil {
			return nil, uErr
		}
		workingDoc, uErr = asterdoc.Parse(workingSource)
		if uErr != nil {
			return nil, uErr
		}
	}
	sort.Strings(skippedAll)

	// DryRun validates and builds preview snapshot without mutating Engine state or bumping Rev.
	if req.DryRun {
		tmp, err := New(workingSource)
		if err != nil {
			return nil, err
		}
		snap := tmp.Snapshot()
		snap.Rev = e.rev
		snap.Ephemeral = true
		return &TxResult{
			Rev:           e.rev,
			Applied:       false,
			DryRun:        true,
			Source:        workingSource,
			Snapshot:      snap,
			SkippedPinned: skippedAll,
		}, nil
	}

	prevSource := e.source
	prevRev := e.rev
	prevCache := e.cache

	// Commit new source into live Engine.
	if err := e.loadSource(workingSource, false); err != nil {
		// Roll back cleanly on cycle or parse failure.
		_ = e.loadSource(prevSource, false)
		e.rev = prevRev
		e.cache = prevCache
		return &TxResult{Rev: e.rev, Applied: false, ConflictError: err}, err
	}

	e.rev++
	e.lastSnapshot.Rev = e.rev
	e.undoStack = append(e.undoStack, txRecord{beforeSource: prevSource, afterSource: workingSource})
	e.redoStack = nil

	res := &TxResult{
		Rev:           e.rev,
		Applied:       true,
		DryRun:        false,
		Source:        e.source,
		Snapshot:      e.lastSnapshot,
		SkippedPinned: skippedAll,
	}
	if req.IdempotencyKey != "" {
		e.idemResults[req.IdempotencyKey] = res
	}
	return res, nil
}

// Undo reverts the most recent committed transaction atomically.
func (e *Engine) Undo() (*TxResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.undoStack) == 0 {
		return &TxResult{Rev: e.rev, Applied: false, Source: e.source, Snapshot: e.lastSnapshot}, nil
	}
	rec := e.undoStack[len(e.undoStack)-1]
	e.undoStack = e.undoStack[:len(e.undoStack)-1]
	e.redoStack = append(e.redoStack, rec)

	if err := e.loadSource(rec.beforeSource, false); err != nil {
		return nil, err
	}
	e.rev++
	e.lastSnapshot.Rev = e.rev
	return &TxResult{
		Rev:      e.rev,
		Applied:  true,
		Source:   e.source,
		Snapshot: e.lastSnapshot,
	}, nil
}

// Redo re-applies the most recently undone transaction atomically.
func (e *Engine) Redo() (*TxResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.redoStack) == 0 {
		return &TxResult{Rev: e.rev, Applied: false, Source: e.source, Snapshot: e.lastSnapshot}, nil
	}
	rec := e.redoStack[len(e.redoStack)-1]
	e.redoStack = e.redoStack[:len(e.redoStack)-1]
	e.undoStack = append(e.undoStack, rec)

	if err := e.loadSource(rec.afterSource, false); err != nil {
		return nil, err
	}
	e.rev++
	e.lastSnapshot.Rev = e.rev
	return &TxResult{
		Rev:      e.rev,
		Applied:  true,
		Source:   e.source,
		Snapshot: e.lastSnapshot,
	}, nil
}

func applySetRuleParam(workingSource *string, workingDoc **asterdoc.Document, cmd SetRuleParamCmd) error {
	doc := *workingDoc
	var targetMod *asterdoc.Module
	ownerStep := ""
	for i := range doc.Modules {
		m := &doc.Modules[i]
		if m.Kind == "param_table" && (cmd.ModuleID == "" || m.ID == cmd.ModuleID) {
			targetMod = m
			break
		}
		if m.Kind == "step" && m.Data != nil {
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range blks {
					bm, ok := rb.(map[string]any)
					if !ok || fmt.Sprint(bm["kind"]) != "param_table" {
						continue
					}
					bid := fmt.Sprint(bm["id"])
					if cmd.ModuleID == "" || bid == cmd.ModuleID {
						mod := asterdoc.Module{Kind: "param_table", ID: bid, Data: bm}
						targetMod = &mod
						ownerStep = m.ID
						break
					}
				}
			}
		}
		if targetMod != nil {
			break
		}
	}
	if targetMod == nil {
		return fmt.Errorf("param_table module %q not found", cmd.ModuleID)
	}
	rowsRaw, _ := targetMod.Data["rows"].([]any)
	rows := make([]any, 0, len(rowsRaw)+1)
	found := false
	for _, r := range rowsRaw {
		rm, ok := r.(map[string]any)
		if !ok {
			rows = append(rows, r)
			continue
		}
		cp := make(map[string]any, len(rm))
		for k, v := range rm {
			cp[k] = v
		}
		if strings.TrimSpace(fmt.Sprint(cp["key"])) == cmd.Key {
			cp["value"] = cmd.Value.Value
			if cmd.Value.Unit != "" {
				cp["unit"] = cmd.Value.Unit
			}
			found = true
		}
		rows = append(rows, cp)
	}
	if !found {
		row := map[string]any{"key": cmd.Key, "value": cmd.Value.Value}
		if cmd.Value.Unit != "" {
			row["unit"] = cmd.Value.Unit
		}
		rows = append(rows, row)
	}
	props := map[string]any{"rows": rows}
	var next string
	var err error
	if ownerStep != "" {
		next, err = asterdoc.UpdateStepBlockInSource(*workingSource, ownerStep, targetMod.ID, props)
	} else {
		next, err = doc.UpdateModule(targetMod.ID, props)
	}
	if err != nil {
		return err
	}
	*workingSource = next
	parsed, err := asterdoc.Parse(next)
	if err != nil {
		return err
	}
	*workingDoc = parsed
	return nil
}

func applyRebindTargetScope(workingSource *string, workingDoc **asterdoc.Document, cmd RebindTargetScopeCmd) error {
	doc := *workingDoc
	var targetMod *asterdoc.Module
	ownerStep := ""
	for i := range doc.Modules {
		m := &doc.Modules[i]
		if m.ID == cmd.CalcID && m.Kind == "calculator" {
			targetMod = m
			break
		}
		if m.Kind == "step" && m.Data != nil {
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range blks {
					bm, ok := rb.(map[string]any)
					if ok && fmt.Sprint(bm["id"]) == cmd.CalcID && fmt.Sprint(bm["kind"]) == "calculator" {
						mod := asterdoc.Module{Kind: "calculator", ID: cmd.CalcID, Data: bm}
						targetMod = &mod
						ownerStep = m.ID
						break
					}
				}
			}
		}
	}
	if targetMod == nil {
		return fmt.Errorf("calculator %q not found", cmd.CalcID)
	}
	inputs := map[string]any{}
	if rawIn, ok := targetMod.Data["inputs"].(map[string]any); ok {
		for k, v := range rawIn {
			inputs[k] = v
		}
	}
	// Enforce SCOPE_CONFLICT if explicit volume remains bound alongside a new target_ref.
	if _, hasExplicitVol := inputs["final_volume"]; hasExplicitVol && !cmd.ClearExplicitVolume {
		return &ErrScopeConflict{
			TargetID: cmd.CalcID,
			Message:  "explicit inputs.final_volume conflicts with bound target_ref; pass ClearExplicitVolume=true to rebind",
		}
	}
	if cmd.ClearExplicitVolume {
		delete(inputs, "final_volume")
		delete(inputs, "final_volume_unit")
	}
	refMap := map[string]any{
		"container_id": cmd.Ref.ContainerID,
		"scope":        string(cmd.Ref.Scope),
	}
	if cmd.Ref.OperationID != "" {
		refMap["operation_id"] = cmd.Ref.OperationID
	}
	if len(cmd.Ref.GroupIDs) > 0 {
		refMap["group_ids"] = append([]string(nil), cmd.Ref.GroupIDs...)
	}
	if len(cmd.Ref.ExplicitWells) > 0 {
		refMap["explicit_wells"] = append([]string(nil), cmd.Ref.ExplicitWells...)
	}
	inputs["target_ref"] = refMap
	props := map[string]any{
		"inputs": inputs,
	}
	var next string
	var err error
	if ownerStep != "" {
		next, err = asterdoc.UpdateStepBlockInSource(*workingSource, ownerStep, cmd.CalcID, props)
	} else {
		next, err = doc.UpdateModule(cmd.CalcID, props)
	}
	if err != nil {
		return err
	}
	*workingSource = next
	parsed, err := asterdoc.Parse(next)
	if err != nil {
		return err
	}
	*workingDoc = parsed
	return nil
}

func plateToPatchProps(p *asterdoc.Plate) map[string]any {
	props := map[string]any{
		"groups": p.Groups,
	}
	if len(p.Roles) > 0 {
		props["roles"] = p.Roles
	} else {
		props["roles"] = nil
	}
	if len(p.Samples) > 0 {
		props["samples"] = p.Samples
	}
	if len(p.Replicates) > 0 {
		props["replicates"] = p.Replicates
	}
	if len(p.Layers) > 0 {
		props["layers"] = p.Layers
	} else {
		props["layers"] = nil
	}
	if len(p.PinnedWells) > 0 {
		props["pinned_wells"] = p.PinnedWells
	} else {
		props["pinned_wells"] = nil
	}
	if len(p.FillOps) > 0 {
		props["fill_ops"] = p.FillOps
	} else {
		props["fill_ops"] = nil
	}
	if len(p.Overrides) > 0 {
		props["overrides"] = p.Overrides
	} else {
		props["overrides"] = nil
	}
	if p.CacheMeta != nil {
		props["cache_meta"] = p.CacheMeta
	}
	return props
}

func recordSolverDerived(cid string, out any, derived map[string]any, calcOutputs map[string]float64) {
	if sd, ok := out.(scimath.SerialDilutionResult); ok && sd.Valid {
		derived["calc."+cid+".initial_stock_ul"] = sd.InitialStockNeededUL
		derived["calc."+cid+".total_diluent_ul"] = sd.TotalDiluentUL
	} else if rd, ok := out.(scimath.RatioDilutionResult); ok && rd.Valid {
		derived["calc."+cid+".stock_ul"] = rd.StockVolumeUL
		derived["calc."+cid+".diluent_ul"] = rd.DiluentVolumeUL
	} else if cr, ok := out.(asterdoc.CalcResult); ok {
		for _, row := range cr.Rows {
			calcOutputs[cid+"."+row.Label] = row.Amount
		}
	}
}

func quickDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

func dedupStrings(in []string) []string {
	if len(in) <= 1 {
		return in
	}
	out := in[:1]
	for i := 1; i < len(in); i++ {
		if in[i] != in[i-1] {
			out = append(out, in[i])
		}
	}
	return out
}

func findModuleOwnerStep(doc *asterdoc.Document, moduleID string) (*asterdoc.Module, string) {
	if doc == nil || strings.TrimSpace(moduleID) == "" {
		return nil, ""
	}
	for i := range doc.Modules {
		m := &doc.Modules[i]
		if m.ID == moduleID {
			return m, ""
		}
		if m.Kind == "step" && m.Data != nil {
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range blks {
					bm, ok := rb.(map[string]any)
					if ok && fmt.Sprint(bm["id"]) == moduleID {
						kind, _ := bm["kind"].(string)
						found := asterdoc.Module{Kind: kind, ID: moduleID, Schema: 1, Data: bm}
						return &found, m.ID
					}
				}
			}
		}
	}
	return nil, ""
}

func extractPlateFromModule(m asterdoc.Module) *asterdoc.Plate {
	if m.Plate != nil {
		return clonePlate(m.Plate)
	}
	if m.Data != nil {
		if raw, err := json.Marshal(m.Data); err == nil {
			var p asterdoc.Plate
			if json.Unmarshal(raw, &p) == nil && p.ID != "" {
				return &p
			}
		}
	}
	return nil
}

func extractParamsFromDoc(doc *asterdoc.Document, env *asterdoc.Envelope) map[string]asterdoc.QuantityVal {
	out := map[string]asterdoc.QuantityVal{}
	if doc == nil {
		return out
	}
	extractMod := func(m asterdoc.Module) {
		if m.Kind != "param_table" {
			return
		}
		rows, _ := m.Data["rows"].([]any)
		for _, raw := range rows {
			rm, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			k := strings.TrimSpace(fmt.Sprint(rm["key"]))
			if k == "" || k == "<nil>" {
				continue
			}
			unit := ""
			if u, ok := rm["unit"].(string); ok {
				unit = strings.TrimSpace(u)
			}
			if n, ok := asterdoc.NumericValue(rm["value"]); ok {
				out[k] = asterdoc.QuantityVal{Value: n, Unit: unit}
			}
			if act, ok := asterdoc.NumericValue(rm["actual"]); ok {
				out[k] = asterdoc.QuantityVal{Value: act, Unit: unit}
			}
		}
	}
	for _, m := range doc.Modules {
		extractMod(m)
		if m.Kind == "step" && m.Data != nil {
			if rawBlks, ok := m.Data["blocks"].([]any); ok {
				for _, rb := range rawBlks {
					bm, ok := rb.(map[string]any)
					if !ok {
						continue
					}
					bid, _ := bm["id"].(string)
					kind, _ := bm["kind"].(string)
					extractMod(asterdoc.Module{Kind: kind, ID: bid, Schema: 1, Data: bm})
				}
			}
		}
	}
	if env != nil && env.Execution != nil && env.Execution.ActualParams != nil {
		for k, raw := range env.Execution.ActualParams {
			if n, ok := asterdoc.NumericValue(raw); ok {
				prev := out[k]
				prev.Value = n
				out[k] = prev
			} else if m, ok := raw.(map[string]any); ok {
				if n, ok := asterdoc.NumericValue(m["value"]); ok {
					u, _ := m["unit"].(string)
					if u == "" {
						u = out[k].Unit
					}
					out[k] = asterdoc.QuantityVal{Value: n, Unit: u}
				}
			}
		}
	}
	return out
}

func normalizeUpperWells(wells []string) []string {
	seen := make(map[string]bool, len(wells))
	out := make([]string, 0, len(wells))
	for _, w := range wells {
		uw := strings.ToUpper(strings.TrimSpace(w))
		if uw != "" && !seen[uw] {
			seen[uw] = true
			out = append(out, uw)
		}
	}
	sort.Strings(out)
	return out
}

func checkUpdateModulePinnedConflicts(prev *asterdoc.Plate, patch map[string]any) []string {
	if prev == nil || len(patch) == 0 {
		return nil
	}
	pinned := prev.EffectivePinnedWellSet()
	if len(pinned) == 0 {
		return nil
	}
	conflictSet := map[string]bool{}
	if rawSamples, ok := patch["samples"].(map[string]string); ok {
		for uw := range pinned {
			if nv, has := rawSamples[uw]; has && nv != prev.Samples[uw] {
				conflictSet[uw] = true
			}
		}
	} else if rawSamplesAny, ok := patch["samples"].(map[string]any); ok {
		for uw := range pinned {
			if nv, has := rawSamplesAny[uw]; has && fmt.Sprint(nv) != prev.Samples[uw] {
				conflictSet[uw] = true
			}
		}
	}
	if rawRoles, ok := patch["roles"].(map[string]string); ok {
		for uw := range pinned {
			if nv, has := rawRoles[uw]; has && nv != prev.Roles[uw] {
				conflictSet[uw] = true
			}
		}
	} else if rawRolesAny, ok := patch["roles"].(map[string]any); ok {
		for uw := range pinned {
			if nv, has := rawRolesAny[uw]; has && fmt.Sprint(nv) != prev.Roles[uw] {
				conflictSet[uw] = true
			}
		}
	}
	if rawLayers, ok := patch["layers"].(map[string]any); ok {
		for layer, lmRaw := range rawLayers {
			lm, ok := lmRaw.(map[string]any)
			if !ok {
				continue
			}
			for uw := range pinned {
				if nv, has := lm[uw]; has {
					oldVal := ""
					if prev.Layers != nil && prev.Layers[layer] != nil {
						oldVal = prev.Layers[layer][uw]
					}
					if !valuesEqualCanonical(fmt.Sprint(nv), oldVal) {
						conflictSet[uw] = true
					}
				}
			}
		}
	} else if rawLayersStr, ok := patch["layers"].(map[string]map[string]string); ok {
		for layer, lm := range rawLayersStr {
			for uw := range pinned {
				if nv, has := lm[uw]; has {
					oldVal := ""
					if prev.Layers != nil && prev.Layers[layer] != nil {
						oldVal = prev.Layers[layer][uw]
					}
					if !valuesEqualCanonical(nv, oldVal) {
						conflictSet[uw] = true
					}
				}
			}
		}
	}
	if rawPins, ok := patch["pinned_wells"].([]string); ok {
		nextSet := map[string]bool{}
		for _, w := range rawPins {
			nextSet[strings.ToUpper(strings.TrimSpace(w))] = true
		}
		for uw := range pinned {
			if !nextSet[uw] {
				conflictSet[uw] = true
			}
		}
	}
	if len(conflictSet) == 0 {
		return nil
	}
	out := make([]string, 0, len(conflictSet))
	for uw := range conflictSet {
		out = append(out, uw)
	}
	sort.Strings(out)
	return out
}
