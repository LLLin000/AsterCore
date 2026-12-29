package mermaid

import (
	"strconv"
	"strings"
)

type flowStyleDef struct {
	fill   string
	stroke string
	color  string
}

type flowNode struct {
	id           string
	label        string
	shape        NodeShape
	explicit     bool // true once declared with explicit shape/label
	subgraphIdx  int
	className    string
	customFill   string
	customStroke string
	customText   string
}

func compileFlowchart(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	dir := DirTD
	headerFields := strings.Fields(lines[0].trim)
	if len(headerFields) >= 2 {
		if d, ok := parseDirectionToken(headerFields[1]); ok {
			dir = d
		}
	}

	est := len(lines)
	if est < 8 {
		est = 8
	}
	var (
		nodes     = make([]flowNode, 0, est)
		nodeMap   = make(map[string]int, est)
		edges     = make([]graphEdgeInput, 0, est)
		subgraphs []graphSubgraphInput
		sgStack   []int
		classDefs map[string]flowStyleDef
		links     []NodeLink
		diags     []Diagnostic
		degraded  bool
	)

	curSubgraph := func() int {
		if len(sgStack) == 0 {
			return -1
		}
		return sgStack[len(sgStack)-1]
	}

	ensureNode := func(id, label string, shape NodeShape, explicit bool, className string, lineNum int) int {
		if idx, ok := nodeMap[id]; ok {
			if explicit {
				nodes[idx].label = label
				nodes[idx].shape = shape
				nodes[idx].explicit = true
			}
			if className != "" {
				nodes[idx].className = className
			}
			if nodes[idx].subgraphIdx < 0 && curSubgraph() >= 0 {
				nodes[idx].subgraphIdx = curSubgraph()
			}
			return idx
		}
		if len(nodes) >= opt.MaxNodes {
			if !degraded {
				degraded = true
				diags = append(diags, Diagnostic{
					Line:     lineNum,
					Severity: DiagWarning,
					Message:  "节点数量超过安全上限（" + strconv.Itoa(opt.MaxNodes) + "），超出部分已省略",
				})
			}
			return -1
		}
		lbl := label
		if lbl == "" {
			lbl = id
		}
		idx := len(nodes)
		nodes = append(nodes, flowNode{
			id:          id,
			label:       lbl,
			shape:       shape,
			explicit:    explicit,
			subgraphIdx: curSubgraph(),
			className:   className,
		})
		nodeMap[id] = idx
		return idx
	}

	processStmt := func(stmt string, lineNum int) {
		stmt = trimASCII(stmt)
		if stmt == "" {
			return
		}

		switch stmt[0] | 0x20 {
		case 'c':
			// Security guardrail: strictly allow http/https/mailto/tel on click links; drop scripts & unsafe schemes
			if hasPrefixFoldASCII(stmt, "click ") || eqFoldASCII(stmt, "click") {
				if link, blocked := parseSafeClickDirective(stmt); blocked {
					diags = append(diags, Diagnostic{
						Line:     lineNum,
						Severity: DiagInfo,
						Message:  "已按安全策略忽略不安全的 click 链接或脚本回调",
					})
				} else if link.URL != "" {
					links = append(links, link)
				}
				return
			}
			// classDef name fill:#...,stroke:#...,color:#...
			if hasPrefixFoldASCII(stmt, "classdef ") {
				if classDefs == nil {
					classDefs = make(map[string]flowStyleDef, 4)
				}
				parseClassDef(trimASCII(stmt[len("classdef "):]), classDefs)
				return
			}
			// class A,B className
			if hasPrefixFoldASCII(stmt, "class ") {
				parts := strings.Fields(stmt[len("class "):])
				if len(parts) >= 2 {
					cls := parts[len(parts)-1]
					ids := strings.Split(strings.Join(parts[:len(parts)-1], ""), ",")
					for _, rawID := range ids {
						id := trimASCII(rawID)
						if idx, ok := nodeMap[id]; ok {
							nodes[idx].className = cls
						}
					}
				}
				return
			}
		case 's':
			// Subgraph start
			if hasPrefixFoldASCII(stmt, "subgraph ") || eqFoldASCII(stmt, "subgraph") {
				if len(sgStack) >= opt.MaxDepth {
					diags = append(diags, Diagnostic{
						Line:     lineNum,
						Severity: DiagWarning,
						Message:  "子图嵌套深度超过上限（" + strconv.Itoa(opt.MaxDepth) + "）",
					})
					return
				}
				sgID, sgLabel := parseSubgraphHeader(trimASCII(stmt[len("subgraph"):]), len(subgraphs))
				parent := curSubgraph()
				sgIdx := len(subgraphs)
				subgraphs = append(subgraphs, graphSubgraphInput{
					ID:        sgID,
					Label:     sgLabel,
					ParentIdx: parent,
					Depth:     len(sgStack),
				})
				sgStack = append(sgStack, sgIdx)
				return
			}
			// style nodeId fill:#...,stroke:#...
			if hasPrefixFoldASCII(stmt, "style ") {
				rest := trimASCII(stmt[len("style "):])
				if sp := strings.IndexAny(rest, " \t"); sp > 0 {
					id := trimASCII(rest[:sp])
					def := parseStyleProps(rest[sp+1:])
					if idx, ok := nodeMap[id]; ok {
						if def.fill != "" {
							nodes[idx].customFill = def.fill
						}
						if def.stroke != "" {
							nodes[idx].customStroke = def.stroke
						}
						if def.color != "" {
							nodes[idx].customText = def.color
						}
					}
				}
				return
			}
		case 'e':
			// Subgraph end
			if eqFoldASCII(stmt, "end") {
				if len(sgStack) > 0 {
					sgStack = sgStack[:len(sgStack)-1]
				} else {
					diags = append(diags, Diagnostic{
						Line:     lineNum,
						Severity: DiagWarning,
						Message:  "多余的 end 关键字（没有匹配的 subgraph）",
					})
				}
				return
			}
		case 'd':
			// Direction override inside flowchart/subgraph
			if hasPrefixFoldASCII(stmt, "direction ") {
				if len(sgStack) == 0 {
					if d, ok := parseDirectionToken(stmt[len("direction "):]); ok {
						dir = d
					}
				}
				return
			}
		case 'l':
			if hasPrefixFoldASCII(stmt, "linkstyle ") {
				return
			}
		}

		// Parse chain of node groups separated by arrows
		ok := parseFlowEdgeChain(stmt, lineNum, ensureNode, &edges, opt.MaxEdges, &diags, &degraded)
		if !ok {
			diags = append(diags, Diagnostic{
				Line:     lineNum,
				Severity: DiagWarning,
				Message:  "无法识别的流程图语句：" + truncateDiag(stmt, 40),
			})
		}
	}

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		stmt := ln.trim
		// Support multi-line quoted labels (e.g. A["line 1\nline 2"])
		if strings.Count(stmt, "\"")%2 == 1 {
			var b strings.Builder
			b.WriteString(stmt)
			for li+1 < len(lines) {
				li++
				b.WriteString("<br/>")
				b.WriteString(lines[li].trim)
				if strings.Count(lines[li].trim, "\"")%2 == 1 {
					break
				}
			}
			stmt = b.String()
		}
		if strings.IndexByte(stmt, ';') < 0 {
			processStmt(stmt, ln.num)
		} else {
			for _, part := range splitFlowStatements(stmt) {
				processStmt(part, ln.num)
			}
		}
	}

	if len(sgStack) > 0 {
		diags = append(diags, Diagnostic{
			Line:     lines[len(lines)-1].num,
			Severity: DiagWarning,
			Message:  "存在未闭合的 subgraph（缺少 end）",
		})
	}

	// Apply classDef styling & measure node sizes.
	gNodes := make([]graphNodeInput, len(nodes))
	for i, nd := range nodes {
		cFill, cStroke, cText := nd.customFill, nd.customStroke, nd.customText
		if nd.className != "" {
			if cd, ok := classDefs[nd.className]; ok {
				if cFill == "" {
					cFill = cd.fill
				}
				if cStroke == "" {
					cStroke = cd.stroke
				}
				if cText == "" {
					cText = cd.color
				}
			}
		}
		nw, nh := measureFlowNode(nd.label, nd.shape, opt.FontSize, opt.Measure)
		gNodes[i] = graphNodeInput{
			ID:           nd.id,
			Label:        nd.label,
			Shape:        nd.shape,
			Width:        nw,
			Height:       nh,
			SubgraphIdx:  nd.subgraphIdx,
			Fill:         RoleSurface,
			Stroke:       RoleBorder,
			TextRole:     RoleText,
			CustomFill:   cFill,
			CustomStroke: cStroke,
			CustomText:   cText,
		}
	}

	effDir, flipped := applyAutoDirection(dir, opt)
	cfg := graphLayoutConfig{
		Direction:    effDir,
		RankSep:      54,
		NodeSep:      34,
		SubgraphPad:  18,
		SubgraphHead: 28,
		Padding:      opt.Padding,
		FontSize:     opt.FontSize,
		Measure:      opt.Measure,
	}
	res := layoutSugiyama(gNodes, edges, subgraphs, cfg)
	sg := buildGraphSceneGraph(DiagramFlowchart, title, gNodes, edges, subgraphs, res, cfg, diags)
	sg.EffectiveDirection = effDir
	sg.AutoFlipped = flipped
	sg.Links = links
	sg.Degraded = degraded
	return sg
}

// parseSafeClickDirective validates `click NodeID href "url" "tooltip"` or `click NodeID "url"`.
// Strictly allows only http://, https://, mailto:, and tel:. Flags unsafe schemes/callbacks as blocked.
func parseSafeClickDirective(stmt string) (NodeLink, bool) {
	if containsFoldASCII(stmt, "call ") || containsFoldASCII(stmt, "javascript:") ||
		containsFoldASCII(stmt, "vbscript:") || containsFoldASCII(stmt, "data:") {
		return NodeLink{}, true
	}
	rest := trimASCII(stmt[len("click"):])
	if rest == "" {
		return NodeLink{}, false
	}
	sp := strings.IndexAny(rest, " \t")
	if sp <= 0 {
		return NodeLink{}, false
	}
	nodeID := trimASCII(rest[:sp])
	tail := trimASCII(rest[sp+1:])
	if hasPrefixFoldASCII(tail, "href ") {
		tail = trimASCII(tail[len("href "):])
	}
	if tail == "" {
		return NodeLink{}, false
	}
	var rawURL, tooltip string
	if tail[0] == '"' || tail[0] == '\'' {
		q := tail[0]
		if end := strings.IndexByte(tail[1:], q); end >= 0 {
			rawURL = tail[1 : 1+end]
			after := trimASCII(tail[2+end:])
			if len(after) >= 2 && (after[0] == '"' || after[0] == '\'') {
				tooltip = SanitizeLabel(after)
			}
		} else {
			return NodeLink{}, true
		}
	} else {
		f := strings.Fields(tail)
		if len(f) > 0 {
			rawURL = f[0]
		}
	}
	if rawURL == "" {
		return NodeLink{}, false
	}
	if !IsSafeLinkURL(rawURL) {
		return NodeLink{}, true
	}
	return NodeLink{NodeID: nodeID, URL: rawURL, Tooltip: tooltip}, false
}

// measureFlowNode computes comfortable Craft-grade node bounds for mixed CJK/Latin labels.
func measureFlowNode(label string, shape NodeShape, fontSize float32, m TextMeasurer) (w, h float32) {
	_, tw, th, _ := MeasureMultiline(label, fontSize, false, m)
	padX := float32(28)
	padY := float32(18)

	switch shape {
	case ShapeDiamond:
		// Diamond requires inscribed box margin so corners never clip text.
		w = max32(72, tw*1.42+32)
		h = max32(54, th*1.48+26)
	case ShapeCircle, ShapeDoubleCircle:
		d := max32(46, max32(tw, th)+28)
		if shape == ShapeDoubleCircle {
			d += 8
		}
		w, h = d, d
	case ShapeHexagon:
		w = max32(76, tw+46)
		h = max32(40, th+padY)
	case ShapeCylinder:
		w = max32(72, tw+padX+8)
		h = max32(48, th+padY+14)
	case ShapeStadium:
		w = max32(68, tw+padX+12)
		h = max32(36, th+padY)
	case ShapeSubroutine:
		w = max32(76, tw+padX+16)
		h = max32(38, th+padY)
	case ShapeParallelogram, ShapeParallelogramAlt, ShapeTrapezoid, ShapeTrapezoidAlt, ShapeAsymmetric:
		w = max32(78, tw+padX+20)
		h = max32(38, th+padY)
	default:
		w = max32(64, tw+padX)
		h = max32(36, th+padY)
	}
	return w, h
}

// splitFlowStatements splits a line on ';' when not inside quotes or brackets.
func splitFlowStatements(s string) []string {
	if !strings.ContainsRune(s, ';') {
		return []string{s}
	}
	var out []string
	inQuote := false
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' && (i == 0 || s[i-1] != '\\') {
			inQuote = !inQuote
		} else if !inQuote {
			switch c {
			case '[', '(', '{':
				depth++
			case ']', ')', '}':
				if depth > 0 {
					depth--
				}
			case ';':
				if depth == 0 {
					out = append(out, s[start:i])
					start = i + 1
				}
			}
		}
	}
	out = append(out, s[start:])
	return out
}

func parseSubgraphHeader(rest string, seq int) (id, label string) {
	if rest == "" {
		id = "subgraph_" + strconv.Itoa(seq)
		return id, ""
	}
	// Pattern: id [Title]
	if lb := strings.IndexByte(rest, '['); lb > 0 && strings.HasSuffix(rest, "]") {
		id = strings.TrimSpace(rest[:lb])
		label = SanitizeLabel(rest[lb+1 : len(rest)-1])
		if id == "" {
			id = "subgraph_" + strconv.Itoa(seq)
		}
		return id, label
	}
	// Pattern: "Title" or plain title
	if strings.HasPrefix(rest, "\"") && strings.HasSuffix(rest, "\"") && len(rest) >= 2 {
		label = SanitizeLabel(rest)
		id = "subgraph_" + strconv.Itoa(seq)
		return id, label
	}
	// Check if single token or multi-word title
	if !strings.ContainsAny(rest, " \t") {
		return rest, rest
	}
	return "subgraph_" + strconv.Itoa(seq), SanitizeLabel(rest)
}

func parseClassDef(rest string, defs map[string]flowStyleDef) {
	sp := strings.IndexAny(rest, " \t")
	if sp <= 0 {
		return
	}
	name := strings.TrimSpace(rest[:sp])
	defs[name] = parseStyleProps(rest[sp+1:])
}

func parseStyleProps(s string) flowStyleDef {
	var d flowStyleDef
	for _, item := range strings.Split(s, ",") {
		kv := strings.SplitN(strings.TrimSpace(item), ":", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(kv[0]))
		v := strings.TrimSpace(kv[1])
		switch k {
		case "fill":
			if isValidHexColor(v) {
				d.fill = v
			}
		case "stroke":
			if isValidHexColor(v) {
				d.stroke = v
			}
		case "color":
			if isValidHexColor(v) {
				d.color = v
			}
		}
	}
	return d
}

type parsedArrow struct {
	style      LineStyle
	arrowStart ArrowType
	arrowEnd   ArrowType
	label      string
	endPos     int
}

// parseFlowEdgeChain scans `Group1 arrow1 Group2 arrow2 Group3 ...` where each
// Group can be `NodeA & NodeB`.
func parseFlowEdgeChain(
	s string,
	lineNum int,
	ensureNode func(id, label string, shape NodeShape, explicit bool, className string, lineNum int) int,
	edges *[]graphEdgeInput,
	maxEdges int,
	diags *[]Diagnostic,
	degraded *bool,
) bool {
	pos := 0
	var prevBuf, nextBuf [4]int
	prevGroup := prevBuf[:0]
	anyParsed := false

	for pos < len(s) {
		pos = skipWS(s, pos)
		if pos >= len(s) {
			break
		}
		// Parse a node group separated by '&'
		prevGroup = prevGroup[:0]
		for {
			pos = skipWS(s, pos)
			id, label, shape, explicit, cls, nextPos, ok := scanFlowNode(s, pos)
			if !ok {
				return anyParsed
			}
			anyParsed = true
			idx := ensureNode(id, label, shape, explicit, cls, lineNum)
			if idx >= 0 {
				prevGroup = append(prevGroup, idx)
			}
			pos = skipWS(s, nextPos)
			if pos < len(s) && s[pos] == '&' {
				pos++
				continue
			}
			break
		}

		pos = skipWS(s, pos)
		if pos >= len(s) {
			break
		}

		// Scan arrow operator(s)
		for pos < len(s) {
			arr, ok := scanFlowArrow(s, pos)
			if !ok {
				return anyParsed
			}
			pos = skipWS(s, arr.endPos)
			// Scan target node group
			nextGroup := nextBuf[:0]
			for {
				pos = skipWS(s, pos)
				id, label, shape, explicit, cls, nextPos, ok := scanFlowNode(s, pos)
				if !ok {
					break
				}
				idx := ensureNode(id, label, shape, explicit, cls, lineNum)
				if idx >= 0 {
					nextGroup = append(nextGroup, idx)
				}
				pos = skipWS(s, nextPos)
				if pos < len(s) && s[pos] == '&' {
					pos++
					continue
				}
				break
			}
			if len(nextGroup) == 0 {
				return anyParsed
			}
			for _, u := range prevGroup {
				for _, v := range nextGroup {
					if len(*edges) >= maxEdges {
						if !*degraded {
							*degraded = true
							*diags = append(*diags, Diagnostic{
								Line:     lineNum,
								Severity: DiagWarning,
								Message:  "连线数量超过安全上限（" + strconv.Itoa(maxEdges) + "），超出部分已省略",
							})
						}
						continue
					}
					*edges = append(*edges, graphEdgeInput{
						From:       u,
						To:         v,
						Label:      arr.label,
						Style:      arr.style,
						ArrowStart: arr.arrowStart,
						ArrowEnd:   arr.arrowEnd,
					})
				}
			}
			prevGroup = append(prevGroup[:0], nextGroup...)
			pos = skipWS(s, pos)
		}
	}
	return anyParsed
}

func skipWS(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

// scanFlowNode parses a node identifier + optional shape/label + optional :::className.
func scanFlowNode(s string, pos int) (id, label string, shape NodeShape, explicit bool, cls string, next int, ok bool) {
	pos = skipWS(s, pos)
	if pos >= len(s) {
		return "", "", ShapeRect, false, "", pos, false
	}

	// Scan node ID: letters, digits, _, Unicode (e.g. Chinese IDs), or single '-' when not starting an arrow.
	start := pos
	for pos < len(s) {
		c := s[pos]
		if c == ' ' || c == '\t' || c == '[' || c == '(' || c == '{' || c == '>' ||
			c == '&' || c == ';' || c == '|' || c == '=' || c == '~' {
			break
		}
		// Stop before ::: class shorthand
		if c == ':' && pos+2 < len(s) && s[pos+1] == ':' && s[pos+2] == ':' {
			break
		}
		// Stop before arrow sequences: --, -., ->, -x, -o, <--, <-, o--, x--
		if c == '-' && pos+1 < len(s) {
			nx := s[pos+1]
			if nx == '-' || nx == '.' || nx == '>' || nx == 'x' || nx == 'o' {
				break
			}
		}
		if c == '<' && pos+1 < len(s) && (s[pos+1] == '-' || s[pos+1] == '=') {
			break
		}
		if (c == 'o' || c == 'x') && pos == start && pos+2 < len(s) && s[pos+1] == '-' && s[pos+2] == '-' {
			break
		}
		pos++
	}
	if pos == start {
		return "", "", ShapeRect, false, "", pos, false
	}
	id = s[start:pos]

	// Optional shape delimiter immediately following id
	if pos < len(s) {
		switch s[pos] {
		case '[', '(', '{', '>':
			sh, lbl, endIdx, matched := scanNodeShapeDelim(s, pos)
			if matched {
				shape = sh
				label = SanitizeLabel(lbl)
				explicit = true
				pos = endIdx
			}
		}
	}

	// Optional :::className
	if pos+3 < len(s) && s[pos] == ':' && s[pos+1] == ':' && s[pos+2] == ':' {
		pos += 3
		cStart := pos
		for pos < len(s) && isIdentByte(s[pos]) {
			pos++
		}
		cls = s[cStart:pos]
	}

	return id, label, shape, explicit, cls, pos, true
}

func isIdentByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func scanNodeShapeDelim(s string, pos int) (NodeShape, string, int, bool) {
	rest := s[pos:]
	if len(rest) < 2 {
		return ShapeRect, "", pos, false
	}
	var openLen int
	var closeStr string
	var shape NodeShape

	switch rest[0] {
	case '[':
		switch rest[1] {
		case '[':
			openLen, closeStr, shape = 2, "]]", ShapeSubroutine
		case '(':
			openLen, closeStr, shape = 2, ")]", ShapeCylinder
		case '/':
			// Could be [/text/] or [/text\]
			if end, ok := findShapeClose(rest, 2, "/]"); ok {
				return ShapeParallelogram, rest[2:end], pos + end + 2, true
			}
			if end, ok := findShapeClose(rest, 2, "\\]"); ok {
				return ShapeTrapezoid, rest[2:end], pos + end + 2, true
			}
			openLen, closeStr, shape = 1, "]", ShapeRect
		case '\\':
			if end, ok := findShapeClose(rest, 2, "\\]"); ok {
				return ShapeParallelogramAlt, rest[2:end], pos + end + 2, true
			}
			if end, ok := findShapeClose(rest, 2, "/]"); ok {
				return ShapeTrapezoidAlt, rest[2:end], pos + end + 2, true
			}
			openLen, closeStr, shape = 1, "]", ShapeRect
		default:
			openLen, closeStr, shape = 1, "]", ShapeRect
		}
	case '(':
		if len(rest) >= 3 && rest[1] == '(' && rest[2] == '(' {
			openLen, closeStr, shape = 3, ")))", ShapeDoubleCircle
		} else if rest[1] == '[' {
			openLen, closeStr, shape = 2, "])", ShapeStadium
		} else if rest[1] == '(' {
			openLen, closeStr, shape = 2, "))", ShapeCircle
		} else {
			openLen, closeStr, shape = 1, ")", ShapeRounded
		}
	case '{':
		if rest[1] == '{' {
			openLen, closeStr, shape = 2, "}}", ShapeHexagon
		} else {
			openLen, closeStr, shape = 1, "}", ShapeDiamond
		}
	case '>':
		openLen, closeStr, shape = 1, "]", ShapeAsymmetric
	default:
		return ShapeRect, "", pos, false
	}

	if end, ok := findShapeClose(rest, openLen, closeStr); ok {
		return shape, rest[openLen:end], pos + end + len(closeStr), true
	}
	return ShapeRect, "", pos, false
}

func findShapeClose(rest string, start int, closeStr string) (int, bool) {
	inQuote := false
	c0 := closeStr[0]
	clen := len(closeStr)
	limit := len(rest) - clen
	for i := start; i <= limit; i++ {
		ch := rest[i]
		if ch == '"' && (i == start || rest[i-1] != '\\') {
			inQuote = !inQuote
			continue
		}
		if !inQuote && ch == c0 && (clen == 1 || rest[i:i+clen] == closeStr) {
			return i, true
		}
	}
	return -1, false
}

// scanFlowArrow scans Mermaid flowchart arrows including inline text forms:
//   -->, ---, -.->, -.-, ==>, ===, ~~~, <--> , <-->, --o, --x, o--o, x--x
//   -->|label|, -- label -->, -. label .->, == label ==>
func scanFlowArrow(s string, pos int) (parsedArrow, bool) {
	pos = skipWS(s, pos)
	if pos >= len(s) {
		return parsedArrow{}, false
	}
	rest := s[pos:]
	var arr parsedArrow

	// Optional start marker
	i := 0
	switch rest[0] {
	case '<':
		arr.arrowStart = ArrowFilled
		i = 1
	case 'o':
		if len(rest) >= 3 && rest[1] == '-' && rest[2] == '-' {
			arr.arrowStart = ArrowCircle
			i = 1
		}
	case 'x':
		if len(rest) >= 3 && rest[1] == '-' && rest[2] == '-' {
			arr.arrowStart = ArrowCross
			i = 1
		}
	}

	if i >= len(rest) {
		return parsedArrow{}, false
	}

	// Invisible link ~~~
	if strings.HasPrefix(rest[i:], "~~~") {
		j := i + 3
		for j < len(rest) && rest[j] == '~' {
			j++
		}
		arr.style = LineInvisible
		arr.endPos = pos + j
		return arr, true
	}

	// Dotted link: -.-> or -.- or -. label .-> / -. label .-
	if strings.HasPrefix(rest[i:], "-.") {
		arr.style = LineDashed
		j := i + 2
		// Check direct -.-> or -.- (with optional extra dots/dashes)
		for j < len(rest) && (rest[j] == '.' || rest[j] == '-') {
			j++
		}
		if j < len(rest) && (rest[j] == '>' || rest[j] == 'o' || rest[j] == 'x') {
			arr.arrowEnd = endMarkerFromByte(rest[j])
			j++
			arr.endPos = pos + j
			arr.label, arr.endPos = scanPipeLabel(s, arr.endPos)
			return arr, true
		}
		// Check if it was plain -.- without inline text (next char is space/node or |)
		if j > i+2 && (j >= len(rest) || rest[j] == ' ' || rest[j] == '\t' || rest[j] == '|') {
			// Could still be "-. label .->" if followed by space and later ".-"
			if idx := strings.Index(rest[i+2:], ".-"); idx > 0 {
				lbl := strings.TrimSpace(rest[i+2 : i+2+idx])
				k := i + 2 + idx + 2
				for k < len(rest) && rest[k] == '-' {
					k++
				}
				if k < len(rest) && (rest[k] == '>' || rest[k] == 'o' || rest[k] == 'x') {
					arr.arrowEnd = endMarkerFromByte(rest[k])
					k++
				}
				arr.label = SanitizeLabel(lbl)
				arr.endPos = pos + k
				return arr, true
			}
			arr.endPos = pos + j
			arr.label, arr.endPos = scanPipeLabel(s, arr.endPos)
			return arr, true
		}
		// Inline label form: -. text .-> or -. text .-
		if idx := strings.Index(rest[i+2:], ".-"); idx >= 0 {
			lbl := strings.TrimSpace(rest[i+2 : i+2+idx])
			k := i + 2 + idx + 2
			for k < len(rest) && rest[k] == '-' {
				k++
			}
			if k < len(rest) && (rest[k] == '>' || rest[k] == 'o' || rest[k] == 'x') {
				arr.arrowEnd = endMarkerFromByte(rest[k])
				k++
			}
			arr.label = SanitizeLabel(lbl)
			arr.endPos = pos + k
			return arr, true
		}
		return parsedArrow{}, false
	}

	// Thick link: ==>, ===, == label ==>
	if strings.HasPrefix(rest[i:], "==") {
		arr.style = LineThick
		j := i + 2
		for j < len(rest) && rest[j] == '=' {
			j++
		}
		if j < len(rest) && (rest[j] == '>' || rest[j] == 'o' || rest[j] == 'x') {
			arr.arrowEnd = endMarkerFromByte(rest[j])
			j++
			arr.endPos = pos + j
			arr.label, arr.endPos = scanPipeLabel(s, arr.endPos)
			return arr, true
		}
		// Check inline label == text ==> or == text ===
		if j == i+2 && j < len(rest) && rest[j] == ' ' {
			if idx := strings.Index(rest[j:], "=="); idx > 0 {
				lbl := strings.TrimSpace(rest[j : j+idx])
				k := j + idx + 2
				for k < len(rest) && rest[k] == '=' {
					k++
				}
				if k < len(rest) && (rest[k] == '>' || rest[k] == 'o' || rest[k] == 'x') {
					arr.arrowEnd = endMarkerFromByte(rest[k])
					k++
				}
				arr.label = SanitizeLabel(lbl)
				arr.endPos = pos + k
				return arr, true
			}
		}
		if j >= i+3 {
			arr.endPos = pos + j
			arr.label, arr.endPos = scanPipeLabel(s, arr.endPos)
			return arr, true
		}
		return parsedArrow{}, false
	}

	// Solid link: -->, ---, --o, --x, ->, -- label -->, -- label ---
	if rest[i] == '-' {
		arr.style = LineSolid
		j := i
		for j < len(rest) && rest[j] == '-' {
			j++
		}
		dashCount := j - i
		if j < len(rest) && (rest[j] == '>' || rest[j] == 'o' || rest[j] == 'x') {
			if dashCount >= 1 {
				arr.arrowEnd = endMarkerFromByte(rest[j])
				j++
				arr.endPos = pos + j
				arr.label, arr.endPos = scanPipeLabel(s, arr.endPos)
				return arr, true
			}
		}
		// Inline label: -- label --> or -- label ---
		if dashCount == 2 && j < len(rest) && rest[j] == ' ' {
			if idx := findInlineSolidEnd(rest[j:]); idx > 0 {
				lbl := strings.TrimSpace(rest[j : j+idx])
				k := j + idx
				for k < len(rest) && rest[k] == '-' {
					k++
				}
				if k < len(rest) && (rest[k] == '>' || rest[k] == 'o' || rest[k] == 'x') {
					arr.arrowEnd = endMarkerFromByte(rest[k])
					k++
				}
				arr.label = SanitizeLabel(lbl)
				arr.endPos = pos + k
				return arr, true
			}
		}
		if dashCount >= 3 || (dashCount == 2 && arr.arrowStart != ArrowNone) {
			arr.endPos = pos + j
			arr.label, arr.endPos = scanPipeLabel(s, arr.endPos)
			return arr, true
		}
	}

	return parsedArrow{}, false
}

func endMarkerFromByte(b byte) ArrowType {
	switch b {
	case '>':
		return ArrowFilled
	case 'o':
		return ArrowCircle
	case 'x':
		return ArrowCross
	default:
		return ArrowNone
	}
}

func findInlineSolidEnd(s string) int {
	for i := 0; i+2 < len(s); i++ {
		if s[i] == '-' && s[i+1] == '-' {
			if s[i+2] == '>' || s[i+2] == '-' || s[i+2] == 'o' || s[i+2] == 'x' {
				return i
			}
		}
	}
	return -1
}

// scanPipeLabel scans optional `|label|` immediately after an arrow.
func scanPipeLabel(s string, pos int) (string, int) {
	p := skipWS(s, pos)
	if p >= len(s) || s[p] != '|' {
		return "", pos
	}
	end := strings.IndexByte(s[p+1:], '|')
	if end < 0 {
		return "", pos
	}
	return SanitizeLabel(s[p+1 : p+1+end]), p + 1 + end + 1
}

func truncateDiag(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
