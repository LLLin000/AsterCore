package runtime

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/scimath"
)

// Diagnostic reports a structured error or warning produced during reactive evaluation.
type Diagnostic struct {
	Code     string `json:"code"`
	ID       string `json:"id,omitempty"`
	Message  string `json:"message"`
	Severity string `json:"severity"` // blocking | warning
}

// EvalResult holds the immutable derived output map, deterministic evaluation order,
// and any diagnostics collected while evaluating DerivedDecls.
type EvalResult struct {
	Derived     map[string]any `json:"derived"`
	Order       []string       `json:"order,omitempty"`
	Diagnostics []Diagnostic   `json:"diagnostics,omitempty"`
}

// OK reports whether evaluation produced zero blocking diagnostics.
func (r EvalResult) OK() bool {
	for _, d := range r.Diagnostics {
		if d.Severity == ir.SeverityBlocking {
			return false
		}
	}
	return true
}

// TopologicalOrderDerived computes a deterministic evaluation order for DerivedDecls
// using Kahn's algorithm. If a cycle exists, it returns the exact cycle path (e.g. a -> b -> a)
// and a non-nil error.
func TopologicalOrderDerived(decls []ir.DerivedDecl) (order []string, cycle []string, err error) {
	if len(decls) == 0 {
		return nil, nil, nil
	}

	known := make(map[string]bool, len(decls))
	ids := make([]string, 0, len(decls))
	for _, dd := range decls {
		if dd.ID == "" {
			return nil, nil, fmt.Errorf("derived declaration has empty id")
		}
		if known[dd.ID] {
			return nil, nil, fmt.Errorf("duplicate derived declaration id %q", dd.ID)
		}
		known[dd.ID] = true
		ids = append(ids, dd.ID)
	}
	sort.Strings(ids)

	// deps[u] = set of derived IDs that u depends on
	// adj[v] = sorted list of derived IDs that depend on v (edge v -> u)
	deps := make(map[string]map[string]bool, len(decls))
	for _, dd := range decls {
		set := make(map[string]bool)
		if strings.TrimSpace(dd.Expr) != "" {
			refs, refErr := scimath.ExtractReactiveRefs(dd.Expr)
			if refErr == nil {
				for _, ref := range refs {
					if strings.HasPrefix(ref, "$derived.") {
						target := strings.TrimPrefix(ref, "$derived.")
						if known[target] {
							set[target] = true
						}
					} else if known[ref] {
						set[ref] = true
					}
				}
			}
		}
		for _, dep := range dd.DependsOn {
			target := strings.TrimPrefix(strings.TrimSpace(dep), "$derived.")
			if known[target] {
				set[target] = true
			}
		}
		deps[dd.ID] = set
	}

	inDegree := make(map[string]int, len(ids))
	adj := make(map[string][]string, len(ids))
	for _, u := range ids {
		inDegree[u] = len(deps[u])
		for v := range deps[u] {
			adj[v] = append(adj[v], u)
		}
	}
	for _, v := range ids {
		sort.Strings(adj[v])
	}

	// Deterministic Kahn's algorithm with lexicographically sorted ready queue.
	var queue []string
	for _, id := range ids {
		if inDegree[id] == 0 {
			queue = append(queue, id)
		}
	}
	sort.Strings(queue)

	order = make([]string, 0, len(ids))
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		order = append(order, cur)
		inserted := false
		for _, next := range adj[cur] {
			inDegree[next]--
			if inDegree[next] == 0 {
				queue = append(queue, next)
				inserted = true
			}
		}
		if inserted {
			sort.Strings(queue)
		}
	}

	if len(order) != len(ids) {
		cycle = findExactCycle(ids, deps, inDegree)
		return nil, cycle, fmt.Errorf("derived expression cycle detected: %s", strings.Join(cycle, " -> "))
	}
	return order, nil, nil
}

// findExactCycle runs deterministic 3-color DFS over nodes remaining after Kahn's algorithm
// to extract an exact cycle path in dependency direction (e.g. a -> b -> a).
func findExactCycle(sortedIDs []string, deps map[string]map[string]bool, inDegree map[string]int) []string {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	color := make(map[string]int, len(sortedIDs))
	var stack []string
	posInStack := make(map[string]int, len(sortedIDs))

	var dfs func(u string) []string
	dfs = func(u string) []string {
		color[u] = visiting
		posInStack[u] = len(stack)
		stack = append(stack, u)

		targets := make([]string, 0, len(deps[u]))
		for dep := range deps[u] {
			if inDegree[dep] > 0 {
				targets = append(targets, dep)
			}
		}
		sort.Strings(targets)

		for _, v := range targets {
			switch color[v] {
			case visiting:
				start := posInStack[v]
				cyc := make([]string, 0, len(stack)-start+1)
				cyc = append(cyc, stack[start:]...)
				cyc = append(cyc, v)
				return cyc
			case unvisited:
				if cyc := dfs(v); len(cyc) > 0 {
					return cyc
				}
			}
		}

		stack = stack[:len(stack)-1]
		delete(posInStack, u)
		color[u] = visited
		return nil
	}

	for _, id := range sortedIDs {
		if inDegree[id] > 0 && color[id] == unvisited {
			if cyc := dfs(id); len(cyc) > 0 {
				return cyc
			}
		}
	}
	return nil
}

// EvaluateDerived deterministically evaluates all DerivedDecls in doc against state and resolver.
// It never mutates doc or input state, and returns an immutable derived map plus diagnostics.
func EvaluateDerived(doc *ir.DocumentIR, state map[string]any, resolver DocResolver) (EvalResult, error) {
	res := EvalResult{
		Derived: make(map[string]any),
	}
	if doc == nil || len(doc.DerivedDecls) == 0 {
		return res, nil
	}

	order, cycle, err := TopologicalOrderDerived(doc.DerivedDecls)
	if err != nil {
		msg := err.Error()
		if len(cycle) > 0 {
			msg = fmt.Sprintf("derived expression cycle detected: %s", strings.Join(cycle, " -> "))
		}
		res.Diagnostics = append(res.Diagnostics, Diagnostic{
			Code:     "DERIVED_CYCLE",
			Message:  msg,
			Severity: ir.SeverityBlocking,
		})
		return res, err
	}
	res.Order = order

	declByID := make(map[string]ir.DerivedDecl, len(doc.DerivedDecls))
	for _, dd := range doc.DerivedDecls {
		declByID[dd.ID] = dd
	}

	// Construct isolated read-only env without mutating caller's state map.
	env := buildEvalEnv(doc, state, nil)

	for _, id := range order {
		dd := declByID[id]
		if strings.TrimSpace(dd.Expr) == "" {
			res.Diagnostics = append(res.Diagnostics, Diagnostic{
				Code:     "EMPTY_DERIVED_EXPR",
				ID:       dd.ID,
				Message:  fmt.Sprintf("derived %q has empty expression", dd.ID),
				Severity: ir.SeverityBlocking,
			})
			continue
		}

		refs, refErr := scimath.ExtractReactiveRefs(dd.Expr)
		if refErr != nil {
			res.Diagnostics = append(res.Diagnostics, Diagnostic{
				Code:     "DERIVED_SYNTAX_ERROR",
				ID:       dd.ID,
				Message:  refErr.Error(),
				Severity: ir.SeverityBlocking,
			})
			continue
		}

		populateDocRefs(env, refs, resolver)

		val, evalErr := scimath.EvalReactive(dd.Expr, env)
		if evalErr != nil {
			res.Diagnostics = append(res.Diagnostics, Diagnostic{
				Code:     "DERIVED_EVAL_ERROR",
				ID:       dd.ID,
				Message:  evalErr.Error(),
				Severity: ir.SeverityBlocking,
			})
			continue
		}
		res.Derived[dd.ID] = cloneValue(val)
		env["$derived."+dd.ID] = cloneValue(val)
	}

	return res, nil
}

// EvalBoolExpr safely evaluates a boolean reactive guard expression using scimath.EvalReactiveBool.
func EvalBoolExpr(expr string, doc *ir.DocumentIR, state, derived map[string]any, resolver DocResolver) (bool, error) {
	refs, err := scimath.ExtractReactiveRefs(expr)
	if err != nil {
		return false, err
	}
	env := buildEvalEnv(doc, state, derived)
	populateDocRefs(env, refs, resolver)
	return scimath.EvalReactiveBool(expr, env)
}

func buildEvalEnv(doc *ir.DocumentIR, state, derived map[string]any) map[string]any {
	env := make(map[string]any)
	if doc != nil {
		for _, sd := range doc.StateDecls {
			if sd.ID == "" {
				continue
			}
			if val, ok := state[sd.ID]; ok {
				env["$state."+sd.ID] = cloneValue(val)
			} else if sd.Value != nil {
				env["$state."+sd.ID] = cloneValue(sd.Value)
			}
		}
	}
	for k, v := range state {
		env["$state."+k] = cloneValue(v)
	}
	for k, v := range derived {
		env["$derived."+k] = cloneValue(v)
	}
	return env
}

func populateDocRefs(env map[string]any, refs []string, resolver DocResolver) {
	if resolver == nil {
		return
	}
	for _, ref := range refs {
		if _, exists := env[ref]; exists {
			continue
		}
		if id, field, ok := splitDocRef(ref); ok {
			if val, found := resolver.ResolveDoc(id, field); found {
				env[ref] = cloneValue(val)
			}
		}
	}
}
