package asterdoc

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/LLLin000/AsterCore/mermaid"
)

// WorkflowDAGPoint is a headless 2D layout coordinate for DAG rendering.
type WorkflowDAGPoint struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

// WorkflowDAGLayoutNode holds the Sugiyama-computed bounding box and metadata for one DAGNode.
type WorkflowDAGLayoutNode struct {
	ID             string  `json:"id"`
	Title          string  `json:"title"`
	NodeKind       string  `json:"nodeKind"`
	BranchID       string  `json:"branchID,omitempty"`
	Status         string  `json:"status,omitempty"`
	X              float32 `json:"x"`
	Y              float32 `json:"y"`
	W              float32 `json:"w"`
	H              float32 `json:"h"`
	Layer          int     `json:"layer"`
	OnCriticalPath bool    `json:"onCriticalPath,omitempty"`
}

// WorkflowDAGLayoutEdge holds cubic Bezier control points computed by the shared Sugiyama kernel.
type WorkflowDAGLayoutEdge struct {
	FromID         string             `json:"fromID"`
	ToID           string             `json:"toID"`
	Points         []WorkflowDAGPoint `json:"points"`
	OnCriticalPath bool               `json:"onCriticalPath,omitempty"`
}

// WorkflowDAGLayout is the pure headless 2D topology coordinate projection of WorkflowDAGModel,
// computed by reusing AsterCore/mermaid's Sugiyama layered layout engine (XC-2026-007 D-XC07-1).
type WorkflowDAGLayout struct {
	Direction         string                  `json:"direction"`
	Width             float32                 `json:"width"`
	Height            float32                 `json:"height"`
	Nodes             []WorkflowDAGLayoutNode `json:"nodes"`
	Edges             []WorkflowDAGLayoutEdge `json:"edges"`
	HasCycle          bool                    `json:"hasCycle"`
	CriticalPathMin   float64                 `json:"criticalPathMin"`
	CriticalNodeIDs   []string                `json:"criticalNodeIDs,omitempty"`
	UsedMermaidKernel bool                    `json:"usedMermaidKernel"`
}

// MermaidPromotePreview holds the draft DAG and explicit missing-field disclosures
// generated from a Mermaid flowchart before user confirmation (XC-2026-007 D-XC07-2).
// DurationMin and TransferRef are NEVER guessed or auto-filled.
type MermaidPromotePreview struct {
	CandidateDAG             WorkflowDAGModel `json:"candidateDAG"`
	DetectedCycles           [][]string       `json:"detectedCycles,omitempty"`
	MissingFields            []string         `json:"missingFields,omitempty"`
	SourceNodeCount          int              `json:"sourceNodeCount"`
	SourceEdgeCount          int              `json:"sourceEdgeCount"`
	CanConfirm               bool             `json:"canConfirm"`
	RequiresUserConfirmation bool             `json:"requiresUserConfirmation"`
}

// PromoteConfirmOptions supplies explicit user-approved metadata when confirming promotion.
type PromoteConfirmOptions struct {
	BlockID       string             `json:"blockID,omitempty"`
	Title         string             `json:"title,omitempty"`
	NodeDurations map[string]float64 `json:"nodeDurations,omitempty"`
	TransferRefs  map[string]string  `json:"transferRefs,omitempty"`
}

var (
	reSafeMermaidID  = regexp.MustCompile(`[^A-Za-z0-9_]`)
	reFlowHeader     = regexp.MustCompile(`^(?i)(flowchart|graph)(?:\s+(TD|TB|BT|LR|RL))?\s*$`)
	reUnsupportedHdr = regexp.MustCompile(`^(?i)(sequenceDiagram|classDiagram|erDiagram|stateDiagram|stateDiagram-v2|gantt|pie|mindmap|timeline|xychart-beta|gitGraph|journey|quadrantChart|sankey-beta|requirementDiagram|C4Context|C4Container|C4Component|C4Dynamic|C4Deployment|block-beta|kanban|packet-beta|radar-beta|treemap-beta|architecture-beta)\b`)
	reEdgeToken      = regexp.MustCompile(`^(?:-->\|[^|]*\||-\.->\|[^|]*\||==>\|[^|]*\||--\s+[^-]+?\s+-->|-->|-\.->|==>|--o|--x|---\s*|---$|<-->|<-\.->|<==>)`)
	reNodeToken      = regexp.MustCompile(`^([A-Za-z0-9_\p{Han}][A-Za-z0-9_\-\p{Han}]*)(?:\(\["([^"]*)"\]\)|\[\["([^"]*)"\]\]|\["([^"]*)"\]|\[([^\]]*)\]|\("([^"]*)"\)|\(([^)]*)\)|\{"([^"]*)"\}|\{([^}]*)\}|\(\("([^"]*)"\)\)|\(\(([^)]*)\)\))?`)
)

func sanitizeMermaidNodeID(id string, idx int) string {
	cleaned := reSafeMermaidID.ReplaceAllString(strings.TrimSpace(id), "_")
	if cleaned == "" || (cleaned[0] >= '0' && cleaned[0] <= '9') {
		return fmt.Sprintf("n%d_%s", idx, cleaned)
	}
	return cleaned
}

func escapeMermaidLabel(s string) string {
	r := strings.ReplaceAll(s, `"`, `'`)
	r = strings.ReplaceAll(r, "\r\n", " ")
	r = strings.ReplaceAll(r, "\n", " ")
	return strings.TrimSpace(r)
}

// ExportWorkflowDAGToMermaid projects WorkflowDAGModel as read-only standard Mermaid flowchart LR source.
func ExportWorkflowDAGToMermaid(m WorkflowDAGModel) string {
	return ExportWorkflowDAGToMermaidDir(m, "LR")
}

// ExportWorkflowDAGToMermaidDir projects WorkflowDAGModel with an explicit flow direction (LR|TD|TB|BT|RL).
func ExportWorkflowDAGToMermaidDir(m WorkflowDAGModel, direction string) string {
	dir := strings.ToUpper(strings.TrimSpace(direction))
	switch dir {
	case "TD", "TB", "BT", "LR", "RL":
	default:
		dir = "LR"
	}
	id := firstNonEmpty(strings.TrimSpace(m.ID), "subflow-dag")
	var b strings.Builder
	fmt.Fprintf(&b, "%%%% exported-from: workflow_dag:%s\n", id)
	fmt.Fprintf(&b, "flowchart %s\n", dir)

	alias := make(map[string]string, len(m.Nodes))
	used := make(map[string]bool, len(m.Nodes))
	for i, n := range m.Nodes {
		a := sanitizeMermaidNodeID(n.ID, i)
		base := a
		suffix := 2
		for used[a] {
			a = fmt.Sprintf("%s_%d", base, suffix)
			suffix++
		}
		used[a] = true
		alias[n.ID] = a
		lbl := escapeMermaidLabel(firstNonEmpty(n.Title, n.ID))
		switch n.NodeKind {
		case "fork", "join":
			fmt.Fprintf(&b, "    %s{\"%s\"}\n", a, lbl)
		case "start", "terminal":
			fmt.Fprintf(&b, "    %s([\"%s\"])\n", a, lbl)
		default:
			fmt.Fprintf(&b, "    %s[\"%s\"]\n", a, lbl)
		}
	}
	for _, n := range m.Nodes {
		toAlias := alias[n.ID]
		for _, pid := range n.ParentIDs {
			fromAlias, ok := alias[pid]
			if !ok {
				continue
			}
			fmt.Fprintf(&b, "    %s --> %s\n", fromAlias, toAlias)
		}
	}
	return b.String()
}

// LayoutWorkflowDAG computes headless 2D Sugiyama coordinates for a WorkflowDAGModel
// by delegating layout to AsterCore/mermaid's shared Sugiyama engine.
func LayoutWorkflowDAG(m WorkflowDAGModel, direction string) (WorkflowDAGLayout, error) {
	dir := strings.ToUpper(strings.TrimSpace(direction))
	switch dir {
	case "TD", "TB", "BT", "LR", "RL":
	default:
		dir = "LR"
	}
	if len(m.Nodes) == 0 {
		return WorkflowDAGLayout{Direction: dir}, errors.New("asterdoc: empty workflow_dag cannot be laid out")
	}
	eval := EvaluateWorkflowDAG(m)

	aliasByID := make(map[string]string, len(m.Nodes))
	nodeByAlias := make(map[string]DAGNode, len(m.Nodes))
	used := make(map[string]bool, len(m.Nodes))
	for i, n := range m.Nodes {
		a := sanitizeMermaidNodeID(n.ID, i)
		base := a
		suffix := 2
		for used[a] {
			a = fmt.Sprintf("%s_%d", base, suffix)
			suffix++
		}
		used[a] = true
		aliasByID[n.ID] = a
		nodeByAlias[a] = n
	}

	src := ExportWorkflowDAGToMermaidDir(m, dir)
	sg, err := mermaid.Compile(src, mermaid.LayoutOptions{})
	if err != nil {
		return WorkflowDAGLayout{}, fmt.Errorf("asterdoc: shared sugiyama layout failed: %w", err)
	}

	critNodes := computeCriticalPathNodes(m, eval)
	layers := computeNodeLayers(m, eval)

	out := WorkflowDAGLayout{
		Direction:         dir,
		Width:             sg.Width,
		Height:            sg.Height,
		HasCycle:          eval.HasCycle,
		CriticalPathMin:   eval.CriticalPathMin,
		UsedMermaidKernel: true,
		Nodes:             make([]WorkflowDAGLayoutNode, 0, len(sg.Nodes)),
		Edges:             make([]WorkflowDAGLayoutEdge, 0, len(sg.Edges)),
	}
	for _, mn := range sg.Nodes {
		dn, ok := nodeByAlias[mn.ID]
		if !ok {
			continue
		}
		onCrit := critNodes[dn.ID]
		out.Nodes = append(out.Nodes, WorkflowDAGLayoutNode{
			ID:             dn.ID,
			Title:          dn.Title,
			NodeKind:       dn.NodeKind,
			BranchID:       dn.BranchID,
			Status:         dn.Status,
			X:              mn.Bounds.X,
			Y:              mn.Bounds.Y,
			W:              mn.Bounds.W,
			H:              mn.Bounds.H,
			Layer:          layers[dn.ID],
			OnCriticalPath: onCrit,
		})
	}
	idByAlias := make(map[string]string, len(nodeByAlias))
	for a, dn := range nodeByAlias {
		idByAlias[a] = dn.ID
	}
	for _, me := range sg.Edges {
		fromID := idByAlias[me.From]
		toID := idByAlias[me.To]
		pts := make([]WorkflowDAGPoint, len(me.Points))
		for i, p := range me.Points {
			pts[i] = WorkflowDAGPoint{X: p.X, Y: p.Y}
		}
		out.Edges = append(out.Edges, WorkflowDAGLayoutEdge{
			FromID:         fromID,
			ToID:           toID,
			Points:         pts,
			OnCriticalPath: critNodes[fromID] && critNodes[toID],
		})
	}
	for id, ok := range critNodes {
		if ok {
			out.CriticalNodeIDs = append(out.CriticalNodeIDs, id)
		}
	}
	sort.Strings(out.CriticalNodeIDs)
	return out, nil
}

func computeNodeLayers(m WorkflowDAGModel, eval WorkflowDAGEval) map[string]int {
	layers := make(map[string]int, len(m.Nodes))
	if eval.HasCycle {
		for _, n := range m.Nodes {
			layers[n.ID] = 0
		}
		return layers
	}
	byID := make(map[string]DAGNode, len(m.Nodes))
	for _, n := range m.Nodes {
		byID[n.ID] = n
	}
	for _, id := range eval.TopoOrder {
		maxL := 0
		for _, pid := range byID[id].ParentIDs {
			if l := layers[pid] + 1; l > maxL {
				maxL = l
			}
		}
		layers[id] = maxL
	}
	return layers
}

func computeCriticalPathNodes(m WorkflowDAGModel, eval WorkflowDAGEval) map[string]bool {
	crit := make(map[string]bool)
	if eval.HasCycle || len(eval.TopoOrder) == 0 {
		return crit
	}
	byID := make(map[string]DAGNode, len(m.Nodes))
	for _, n := range m.Nodes {
		byID[n.ID] = n
	}
	earliestEnd := make(map[string]float64, len(m.Nodes))
	pred := make(map[string]string, len(m.Nodes))
	bestEnd := -1.0
	bestID := ""
	for _, id := range eval.TopoOrder {
		n := byID[id]
		maxParent := 0.0
		bestP := ""
		for _, pid := range n.ParentIDs {
			if earliestEnd[pid] > maxParent {
				maxParent = earliestEnd[pid]
				bestP = pid
			}
		}
		dur := n.DurationMin
		if dur < 0 {
			dur = 0
		}
		end := maxParent + dur
		earliestEnd[id] = end
		pred[id] = bestP
		if end > bestEnd {
			bestEnd = end
			bestID = id
		}
	}
	for cur := bestID; cur != ""; cur = pred[cur] {
		crit[cur] = true
	}
	return crit
}

// PreviewPromoteMermaidToWorkflowDAG parses a Mermaid flowchart into an explicit preview draft.
// Fail-closed: rejects non-flowchart diagrams, undirected edges, unsafe click callbacks,
// unclosed subgraphs, and unrecognized syntax. Never guesses DurationMin or TransferRef.
func PreviewPromoteMermaidToWorkflowDAG(mermaidSrc string) (MermaidPromotePreview, error) {
	raw := strings.ReplaceAll(strings.TrimSpace(mermaidSrc), "\r\n", "\n")
	if raw == "" {
		return MermaidPromotePreview{}, errors.New("asterdoc: empty mermaid source")
	}
	lines := strings.Split(raw, "\n")

	headerFound := false
	subgraphDepth := 0
	nodes := make(map[string]*DAGNode)
	var nodeOrder []string
	parentSet := make(map[string]map[string]bool)
	outCount := make(map[string]int)
	edgeCount := 0

	ensureNode := func(id, label string) {
		id = strings.TrimSpace(id)
		label = strings.TrimSpace(label)
		if id == "" {
			return
		}
		existing, ok := nodes[id]
		if !ok {
			title := label
			if title == "" {
				title = id
			}
			nodes[id] = &DAGNode{
				ID:          id,
				Title:       title,
				BranchID:    "main",
				DurationMin: 0, // Zero silent guessing!
				TransferRef: "",
				Status:      "pending",
			}
			nodeOrder = append(nodeOrder, id)
			parentSet[id] = make(map[string]bool)
			return
		}
		if label != "" {
			existing.Title = label
		}
	}

	addEdge := func(from, to string) {
		if !parentSet[to][from] {
			parentSet[to][from] = true
			nodes[to].ParentIDs = append(nodes[to].ParentIDs, from)
			outCount[from]++
			edgeCount++
		}
	}

	for lineIdx, line := range lines {
		lineNo := lineIdx + 1
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "%%") {
			continue
		}
		if !headerFound {
			if reUnsupportedHdr.MatchString(trim) {
				hdr := strings.Fields(trim)[0]
				return MermaidPromotePreview{}, fmt.Errorf("asterdoc: unsupported mermaid diagram %q at line %d (only flowchart/graph can promote to workflow_dag)", hdr, lineNo)
			}
			if !reFlowHeader.MatchString(trim) {
				return MermaidPromotePreview{}, fmt.Errorf("asterdoc: unsupported mermaid header %q at line %d", trim, lineNo)
			}
			headerFound = true
			continue
		}

		// Split semicolon-separated statements cleanly outside quotes.
		stmts := splitUnquotedSemicolons(trim)
		for _, st := range stmts {
			st = strings.TrimSpace(st)
			if st == "" || strings.HasPrefix(st, "%%") {
				continue
			}
			low := strings.ToLower(st)
			switch {
			case strings.HasPrefix(low, "subgraph ") || low == "subgraph":
				subgraphDepth++
				continue
			case low == "end":
				if subgraphDepth == 0 {
					return MermaidPromotePreview{}, fmt.Errorf("asterdoc: unmatched 'end' at line %d", lineNo)
				}
				subgraphDepth--
				continue
			case strings.HasPrefix(low, "classdef "), strings.HasPrefix(low, "class "),
				strings.HasPrefix(low, "style "), strings.HasPrefix(low, "linkstyle "),
				strings.HasPrefix(low, "direction "):
				continue
			case strings.HasPrefix(low, "click ") || low == "click":
				return MermaidPromotePreview{}, fmt.Errorf("asterdoc: unsafe or unsupported 'click' directive at line %d", lineNo)
			}

			groups, err := parseStrictFlowStatement(st, lineNo)
			if err != nil {
				return MermaidPromotePreview{}, err
			}
			for _, g := range groups {
				for _, nd := range g {
					ensureNode(nd.id, nd.label)
				}
			}
			for gi := 0; gi+1 < len(groups); gi++ {
				for _, from := range groups[gi] {
					for _, to := range groups[gi+1] {
						addEdge(from.id, to.id)
					}
				}
			}
		}
	}

	if !headerFound {
		return MermaidPromotePreview{}, errors.New("asterdoc: missing mermaid flowchart header")
	}
	if subgraphDepth != 0 {
		return MermaidPromotePreview{}, errors.New("asterdoc: unclosed subgraph in mermaid flowchart")
	}
	if len(nodeOrder) == 0 {
		return MermaidPromotePreview{}, errors.New("asterdoc: mermaid flowchart contains no nodes")
	}

	dagNodes := make([]DAGNode, 0, len(nodeOrder))
	var missing []string
	for _, id := range nodeOrder {
		n := *nodes[id]
		in := len(n.ParentIDs)
		out := outCount[id]
		switch {
		case in == 0 && out > 1:
			n.NodeKind = "fork"
		case in > 1:
			n.NodeKind = "join"
		case in == 0:
			n.NodeKind = "start"
		case out == 0:
			n.NodeKind = "terminal"
		default:
			n.NodeKind = "branch"
		}
		dagNodes = append(dagNodes, n)
		missing = append(missing, fmt.Sprintf("node.%s.duration_min", n.ID))
	}

	dag := WorkflowDAGModel{
		ID:    "subflow-dag",
		Title: "从流程图升格的实验拓扑（待确认参数）",
		Nodes: dagNodes,
	}
	cycles := detectDAGCycles(dag)
	eval := EvaluateWorkflowDAG(dag)
	canConfirm := !eval.HasCycle && len(cycles) == 0 && len(dag.Nodes) > 0

	return MermaidPromotePreview{
		CandidateDAG:             dag,
		DetectedCycles:           cycles,
		MissingFields:            missing,
		SourceNodeCount:          len(dagNodes),
		SourceEdgeCount:          edgeCount,
		CanConfirm:               canConfirm,
		RequiresUserConfirmation: true,
	}, nil
}

// ConfirmPromoteMermaidToWorkflowDAG materializes a WorkflowDAGModel only after explicit user confirmation.
func ConfirmPromoteMermaidToWorkflowDAG(preview MermaidPromotePreview, confirmed bool, opts PromoteConfirmOptions) (WorkflowDAGModel, error) {
	if !confirmed {
		return WorkflowDAGModel{}, errors.New("asterdoc: promotion aborted (explicit user confirmation required)")
	}
	if !preview.CanConfirm || len(preview.DetectedCycles) > 0 {
		return WorkflowDAGModel{}, errors.New("asterdoc: promotion blocked (cycle detected or invalid preview)")
	}
	dag := preview.CandidateDAG
	dag.Nodes = make([]DAGNode, len(preview.CandidateDAG.Nodes))
	copy(dag.Nodes, preview.CandidateDAG.Nodes)
	if strings.TrimSpace(opts.BlockID) != "" {
		dag.ID = strings.TrimSpace(opts.BlockID)
	}
	if strings.TrimSpace(opts.Title) != "" {
		dag.Title = strings.TrimSpace(opts.Title)
	}
	for i := range dag.Nodes {
		id := dag.Nodes[i].ID
		if dur, ok := opts.NodeDurations[id]; ok {
			if dur < 0 {
				return WorkflowDAGModel{}, fmt.Errorf("asterdoc: negative duration for node %q", id)
			}
			dag.Nodes[i].DurationMin = dur
		}
		if ref, ok := opts.TransferRefs[id]; ok {
			dag.Nodes[i].TransferRef = strings.TrimSpace(ref)
		}
	}
	eval := EvaluateWorkflowDAG(dag)
	if eval.HasCycle {
		return WorkflowDAGModel{}, errors.New("asterdoc: promoted workflow_dag contains cycle")
	}
	return dag, nil
}

type parsedFlowNode struct {
	id    string
	label string
}

func splitUnquotedSemicolons(s string) []string {
	var out []string
	inQuote := false
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			inQuote = !inQuote
		} else if s[i] == ';' && !inQuote {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

func parseStrictFlowStatement(stmt string, lineNo int) ([][]parsedFlowNode, error) {
	rest := strings.TrimSpace(stmt)
	var groups [][]parsedFlowNode
	for {
		var group []parsedFlowNode
		for {
			rest = strings.TrimSpace(rest)
			m := reNodeToken.FindStringSubmatchIndex(rest)
			if m == nil {
				return nil, fmt.Errorf("asterdoc: unsupported flowchart syntax at line %d: %q", lineNo, rest)
			}
			id := rest[m[2]:m[3]]
			label := ""
			for g := 2; g*2+1 < len(m); g++ {
				if m[g*2] >= 0 {
					label = rest[m[g*2]:m[g*2+1]]
					break
				}
			}
			group = append(group, parsedFlowNode{id: id, label: label})
			rest = strings.TrimSpace(rest[m[1]:])
			if strings.HasPrefix(rest, "&") {
				rest = strings.TrimSpace(rest[1:])
				continue
			}
			break
		}
		groups = append(groups, group)
		if rest == "" {
			break
		}
		em := reEdgeToken.FindString(rest)
		if em == "" {
			return nil, fmt.Errorf("asterdoc: unsupported edge or trailing token at line %d: %q", lineNo, rest)
		}
		trimmedEdge := strings.TrimSpace(em)
		// Fail-closed on undirected or bidirectional edges: DAGs require strictly directed edges.
		if strings.HasPrefix(trimmedEdge, "---") || strings.HasPrefix(trimmedEdge, "<") ||
			strings.HasSuffix(trimmedEdge, "--o") || strings.HasSuffix(trimmedEdge, "--x") {
			return nil, fmt.Errorf("asterdoc: undirected/non-DAG edge %q at line %d cannot be promoted to workflow_dag", trimmedEdge, lineNo)
		}
		rest = strings.TrimSpace(rest[len(em):])
		if rest == "" {
			return nil, fmt.Errorf("asterdoc: dangling edge %q at line %d", trimmedEdge, lineNo)
		}
	}
	return groups, nil
}

func detectDAGCycles(dag WorkflowDAGModel) [][]string {
	children := make(map[string][]string, len(dag.Nodes))
	nodeSet := make(map[string]bool, len(dag.Nodes))
	for _, n := range dag.Nodes {
		nodeSet[n.ID] = true
	}
	for _, n := range dag.Nodes {
		for _, p := range n.ParentIDs {
			if nodeSet[p] {
				children[p] = append(children[p], n.ID)
			}
		}
	}
	color := make(map[string]uint8, len(dag.Nodes)) // 0=unvisited, 1=stack, 2=done
	var stack []string
	var cycles [][]string
	seenSig := make(map[string]bool)

	var dfs func(u string)
	dfs = func(u string) {
		color[u] = 1
		stack = append(stack, u)
		for _, v := range children[u] {
			if color[v] == 1 {
				// Extract cycle slice from v through u.
				idx := 0
				for i := len(stack) - 1; i >= 0; i-- {
					if stack[i] == v {
						idx = i
						break
					}
				}
				cyc := make([]string, len(stack)-idx)
				copy(cyc, stack[idx:])
				sig := strings.Join(cyc, "->")
				if !seenSig[sig] {
					seenSig[sig] = true
					cycles = append(cycles, cyc)
				}
			} else if color[v] == 0 {
				dfs(v)
			}
		}
		stack = stack[:len(stack)-1]
		color[u] = 2
	}
	for _, n := range dag.Nodes {
		if color[n.ID] == 0 {
			dfs(n.ID)
		}
	}
	return cycles
}
