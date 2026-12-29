package mermaid

import (
	"errors"
	"math"
	"strings"
	"sync"
	"sync/atomic"
)

// ErrUnsupportedDiagram is returned alongside a degraded SceneGraph when the
// diagram header is empty or belongs to an unsupported Mermaid diagram family.
var ErrUnsupportedDiagram = errors.New("mermaid: unsupported or empty diagram")

// ErrSourceTooLarge is returned alongside a degraded SceneGraph when src exceeds MaxSourceLen.
var ErrSourceTooLarge = errors.New("mermaid: source exceeds MaxSourceLen")

const defaultCacheCap = 256

type cacheKey struct {
	src            string
	maxWidth       uint32
	containerWidth uint32
	breakpoint     uint32
	autoDir        bool
	maxNodes       int
	maxEdges       int
	maxDepth       int
	maxSourceLen   int
	padding        uint32
	fontSize       uint32
}

type cacheEntry struct {
	key cacheKey
	sg  *SceneGraph
	ref atomic.Uint32
}

// Engine compiles Mermaid source into immutable SceneGraph values with a
// concurrency-safe 256-entry Clock/SIEVE cache (hot cache hit < 50 ns, 0 alloc).
type Engine struct {
	lastHit atomic.Pointer[cacheEntry]
	mu      sync.RWMutex
	index   map[cacheKey]*cacheEntry
	ring    []*cacheEntry
	hand    int
	cap     int
	measure TextMeasurer
}

// NewEngine creates a new thread-safe Mermaid compiler Engine.
func NewEngine() *Engine {
	return NewEngineWithMeasurer(nil)
}

// NewEngineWithMeasurer creates an Engine with a bound default TextMeasurer
// (for example, a GUI font measurer) while preserving zero-alloc cache hits.
func NewEngineWithMeasurer(m TextMeasurer) *Engine {
	return &Engine{
		index:   make(map[cacheKey]*cacheEntry, defaultCacheCap),
		ring:    make([]*cacheEntry, 0, defaultCacheCap),
		cap:     defaultCacheCap,
		measure: m,
	}
}

// DefaultEngine is the package-level concurrency-safe Engine instance.
var DefaultEngine = NewEngine()

// Compile compiles src using DefaultEngine.
func Compile(src string, opt LayoutOptions) (*SceneGraph, error) {
	return DefaultEngine.Compile(src, opt)
}

// ClearCache drops all cached SceneGraph entries.
func (e *Engine) ClearCache() {
	e.lastHit.Store(nil)
	e.mu.Lock()
	clear(e.index)
	e.ring = e.ring[:0]
	e.hand = 0
	e.mu.Unlock()
}

// Compile parses and lays out a Mermaid diagram into an immutable SceneGraph.
// Never panics on malformed input; returns friendly line-numbered Diagnostics.
func (e *Engine) Compile(src string, opt LayoutOptions) (*SceneGraph, error) {
	useCache := opt.Measure == nil
	if opt.Measure == nil && e.measure != nil {
		opt.Measure = e.measure
	}
	norm := opt.normalized()

	if norm.MaxSourceLen > 0 && len(src) > norm.MaxSourceLen {
		return &SceneGraph{
			Kind:     DiagramUnknown,
			Width:    norm.Padding * 2,
			Height:   norm.Padding * 2,
			Degraded: true,
			Diagnostics: []Diagnostic{{
				Line:     1,
				Severity: DiagError,
				Message:  "Mermaid 源码长度超出安全上限，已安全降级为源码显示",
			}},
		}, ErrSourceTooLarge
	}

	var key cacheKey
	if useCache {
		key = cacheKey{
			src:            src,
			maxWidth:       math.Float32bits(norm.MaxWidth),
			containerWidth: math.Float32bits(norm.ContainerWidth),
			breakpoint:     math.Float32bits(norm.DirectionBreakpoint),
			autoDir:        norm.AutoDirection,
			maxNodes:       norm.MaxNodes,
			maxEdges:       norm.MaxEdges,
			maxDepth:       norm.MaxDepth,
			maxSourceLen:   norm.MaxSourceLen,
			padding:        math.Float32bits(norm.Padding),
			fontSize:       math.Float32bits(norm.FontSize),
		}
		// Lock-free hot-slot fast path (~15-38 ns, 0 alloc, race-free since cacheEntry.key/sg are immutable).
		if ent := e.lastHit.Load(); ent != nil && ent.key == key {
			sg := ent.sg
			if sg.Degraded && sg.Kind == DiagramUnknown {
				return sg, ErrUnsupportedDiagram
			}
			return sg, nil
		}

		e.mu.RLock()
		if ent, ok := e.index[key]; ok {
			if ent.ref.Load() == 0 {
				ent.ref.Store(1)
			}
			sg := ent.sg
			e.mu.RUnlock()
			e.lastHit.Store(ent)
			if sg.Degraded && sg.Kind == DiagramUnknown {
				return sg, ErrUnsupportedDiagram
			}
			return sg, nil
		}
		e.mu.RUnlock()
	}

	h1 := hashSource64(src)
	sg, err := compileUncached(src, norm, h1)

	if useCache && sg != nil {
		e.putCache(key, sg)
	}
	return sg, err
}

func (e *Engine) putCache(key cacheKey, sg *SceneGraph) {
	ent := &cacheEntry{
		key: key,
		sg:  sg,
	}
	ent.ref.Store(1)

	e.mu.Lock()
	if existing, ok := e.index[key]; ok {
		e.mu.Unlock()
		e.lastHit.Store(existing)
		return
	}

	if len(e.ring) < e.cap {
		e.ring = append(e.ring, ent)
		e.index[key] = ent
		e.mu.Unlock()
		e.lastHit.Store(ent)
		return
	}

	// Clock/SIEVE eviction
	for {
		victim := e.ring[e.hand]
		if victim.ref.Load() == 0 {
			delete(e.index, victim.key)
			e.ring[e.hand] = ent
			e.index[key] = ent
			e.hand = (e.hand + 1) % e.cap
			e.mu.Unlock()
			e.lastHit.Store(ent)
			return
		}
		victim.ref.Store(0)
		e.hand = (e.hand + 1) % e.cap
	}
}

// hashSource64 computes FNV-1a 64-bit hash of s (used only on cold compile for SceneGraph.Hash).
func hashSource64(s string) uint64 {
	const (
		offset uint64 = 14695981039346656037
		prime  uint64 = 1099511628211
	)
	h := offset
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime
	}
	return h
}

// hasPrefixFoldASCII checks whether s starts with lowercase ASCII prefix without allocating.
func hasPrefixFoldASCII(s, lowerPrefix string) bool {
	if len(s) < len(lowerPrefix) {
		return false
	}
	for i := 0; i < len(lowerPrefix); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lowerPrefix[i] {
			return false
		}
	}
	return true
}

// eqFoldASCII checks whether s equals lowercase ASCII target without allocating.
func eqFoldASCII(s, lowerTarget string) bool {
	if len(s) != len(lowerTarget) {
		return false
	}
	return hasPrefixFoldASCII(s, lowerTarget)
}

// containsFoldASCII reports whether s contains lowercase ASCII substr without allocating.
func containsFoldASCII(s, lowerSub string) bool {
	n := len(lowerSub)
	if n == 0 {
		return true
	}
	if len(s) < n {
		return false
	}
	for i := 0; i <= len(s)-n; i++ {
		if hasPrefixFoldASCII(s[i:], lowerSub) {
			return true
		}
	}
	return false
}

// sourceLine holds a preprocessed line with its 1-based original line number.
type sourceLine struct {
	num  int
	raw  string // preserves leading indentation (needed by mindmap)
	trim string // comment-stripped & trimmed
}

// preprocessSource splits source into lines, strips UTF-8 BOM, %%{init:...}%%,
// optional YAML frontmatter title, and %% comments (outside quotes).
func preprocessSource(src string) (lines []sourceLine, frontTitle string) {
	if strings.HasPrefix(src, "\xef\xbb\xbf") {
		src = src[3:]
	}
	hasPercent := strings.IndexByte(src, '%') >= 0
	est := strings.Count(src, "\n") + 1
	lines = make([]sourceLine, 0, est)

	inFrontmatter := false
	inInitBlock := false
	lineNum := 0
	start := 0
	n := len(src)
	for start <= n {
		rel := strings.IndexByte(src[start:], '\n')
		var end int
		if rel < 0 {
			end = n
		} else {
			end = start + rel
		}
		lineNum++
		raw := src[start:end]
		if rel < 0 {
			start = n + 1
		} else {
			start = end + 1
		}
		if len(raw) > 0 && raw[len(raw)-1] == '\r' {
			raw = raw[:len(raw)-1]
		}
		trim := trimASCII(raw)

		// Handle optional YAML frontmatter at top of diagram
		if lineNum == 1 && trim == "---" {
			inFrontmatter = true
			continue
		}
		if inFrontmatter {
			if trim == "---" {
				inFrontmatter = false
			} else if strings.HasPrefix(trim, "title:") {
				frontTitle = SanitizeLabel(trimASCII(trim[len("title:"):]))
			}
			continue
		}

		clean := raw
		cleanTrim := trim
		if hasPercent {
			// Handle multi-line or single-line %%{init: ...}%% directives safely
			if inInitBlock {
				if idx := strings.Index(trim, "}%%"); idx >= 0 {
					inInitBlock = false
					trim = trimASCII(trim[idx+3:])
					if trim == "" {
						continue
					}
				} else {
					continue
				}
			}
			if len(trim) >= 3 && trim[0] == '%' && trim[1] == '%' && trim[2] == '{' {
				if idx := strings.Index(trim, "}%%"); idx >= 0 {
					trim = trimASCII(trim[idx+3:])
					if trim == "" {
						continue
					}
				} else {
					inInitBlock = true
					continue
				}
			}
			if strings.IndexByte(raw, '%') >= 0 {
				clean = stripLineComment(raw)
				cleanTrim = trimASCII(clean)
			}
		}
		if cleanTrim == "" {
			continue
		}
		// Skip accessibility directives cleanly (zero-alloc ASCII check)
		if cleanTrim[0] == 'a' || cleanTrim[0] == 'A' {
			if hasPrefixFoldASCII(cleanTrim, "acctitle:") {
				if frontTitle == "" {
					frontTitle = SanitizeLabel(trimASCII(cleanTrim[len("acctitle:"):]))
				}
				continue
			}
			if hasPrefixFoldASCII(cleanTrim, "accdescr:") || hasPrefixFoldASCII(cleanTrim, "accdescr{") {
				continue
			}
		}

		lines = append(lines, sourceLine{
			num:  lineNum,
			raw:  clean,
			trim: cleanTrim,
		})
	}
	return lines, frontTitle
}

// stripLineComment removes %% comments when not inside double quotes.
func stripLineComment(s string) string {
	// Fast path: if no '%' exists at all, return immediately.
	if strings.IndexByte(s, '%') < 0 {
		return s
	}
	inQuote := false
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '"' && (i == 0 || s[i-1] != '\\') {
			inQuote = !inQuote
		}
		if !inQuote && s[i] == '%' && s[i+1] == '%' {
			return s[:i]
		}
	}
	return s
}

func detectDiagramKind(header string) DiagramKind {
	first := firstWord(header)
	if first == "" {
		return DiagramUnknown
	}
	first = strings.TrimRight(first, ":;")

	switch {
	case eqFoldASCII(first, "flowchart") || eqFoldASCII(first, "flowchart-v2") ||
		eqFoldASCII(first, "flowchart-elk") || eqFoldASCII(first, "graph"):
		return DiagramFlowchart
	case eqFoldASCII(first, "sequencediagram"):
		return DiagramSequence
	case eqFoldASCII(first, "statediagram") || eqFoldASCII(first, "statediagram-v2"):
		return DiagramState
	case eqFoldASCII(first, "pie"):
		return DiagramPie
	case eqFoldASCII(first, "gantt"):
		return DiagramGantt
	case eqFoldASCII(first, "mindmap"):
		return DiagramMindmap
	case eqFoldASCII(first, "classdiagram") || eqFoldASCII(first, "classdiagram-v2"):
		return DiagramClass
	case eqFoldASCII(first, "erdiagram"):
		return DiagramER
	case eqFoldASCII(first, "timeline"):
		return DiagramTimeline
	case eqFoldASCII(first, "xychart-beta") || eqFoldASCII(first, "xychart"):
		return DiagramXYChart
	case eqFoldASCII(first, "quadrantchart"):
		return DiagramQuadrant
	case eqFoldASCII(first, "gitgraph"):
		return DiagramGitGraph
	case eqFoldASCII(first, "sankey-beta") || eqFoldASCII(first, "sankey"):
		return DiagramSankey
	case eqFoldASCII(first, "radar-beta") || eqFoldASCII(first, "radar"):
		return DiagramRadar
	case eqFoldASCII(first, "treemap-beta") || eqFoldASCII(first, "treemap"):
		return DiagramTreemap
	case eqFoldASCII(first, "journey"):
		return DiagramJourney
	case eqFoldASCII(first, "kanban"):
		return DiagramKanban
	case eqFoldASCII(first, "block-beta") || eqFoldASCII(first, "block"):
		return DiagramBlock
	case eqFoldASCII(first, "architecture-beta") || eqFoldASCII(first, "architecture"):
		return DiagramArchitecture
	case eqFoldASCII(first, "packet-beta") || eqFoldASCII(first, "packet"):
		return DiagramPacket
	case eqFoldASCII(first, "c4context"):
		return DiagramC4Context
	case eqFoldASCII(first, "c4container"):
		return DiagramC4Container
	case eqFoldASCII(first, "c4component"):
		return DiagramC4Component
	case eqFoldASCII(first, "c4dynamic"):
		return DiagramC4Dynamic
	case eqFoldASCII(first, "requirementdiagram"):
		return DiagramRequirement
	default:
		return DiagramUnknown
	}
}

func compileUncached(src string, opt LayoutOptions, hash uint64) (sg *SceneGraph, err error) {
	defer func() {
		if r := recover(); r != nil {
			sg = &SceneGraph{
				Kind:     DiagramUnknown,
				Width:    opt.Padding * 2,
				Height:   opt.Padding * 2,
				Hash:     hash,
				Degraded: true,
				Diagnostics: []Diagnostic{{
					Line:     1,
					Severity: DiagError,
					Message:  "图表解析发生内部异常，已安全降级为源码显示",
				}},
			}
			err = ErrUnsupportedDiagram
		}
	}()

	lines, frontTitle := preprocessSource(src)
	if len(lines) == 0 {
		sg = &SceneGraph{
			Kind:     DiagramUnknown,
			Width:    opt.Padding * 2,
			Height:   opt.Padding * 2,
			Hash:     hash,
			Degraded: true,
			Diagnostics: []Diagnostic{{
				Line:     1,
				Severity: DiagError,
				Message:  "Mermaid 代码块为空，请输入有效的图表定义",
			}},
		}
		return sg, ErrUnsupportedDiagram
	}

	kind := detectDiagramKind(lines[0].trim)
	if kind == DiagramUnknown {
		sg = &SceneGraph{
			Kind:     DiagramUnknown,
			Width:    opt.Padding * 2,
			Height:   opt.Padding * 2,
			Hash:     hash,
			Degraded: true,
			Diagnostics: []Diagnostic{{
				Line:     lines[0].num,
				Severity: DiagError,
				Message:  "暂不支持的 Mermaid 图表类型：" + firstWord(lines[0].trim),
			}},
		}
		return sg, ErrUnsupportedDiagram
	}

	switch kind {
	case DiagramFlowchart:
		sg = compileFlowchart(lines, frontTitle, opt)
	case DiagramSequence:
		sg = compileSequence(lines, frontTitle, opt)
	case DiagramState:
		sg = compileState(lines, frontTitle, opt)
	case DiagramPie:
		sg = compilePie(lines, frontTitle, opt)
	case DiagramGantt:
		sg = compileGantt(lines, frontTitle, opt)
	case DiagramMindmap:
		sg = compileMindmap(lines, frontTitle, opt)
	case DiagramClass:
		sg = compileClass(lines, frontTitle, opt)
	case DiagramER:
		sg = compileER(lines, frontTitle, opt)
	case DiagramTimeline:
		sg = compileTimeline(lines, frontTitle, opt)
	case DiagramXYChart:
		sg = compileXYChart(lines, frontTitle, opt)
	case DiagramQuadrant:
		sg = compileQuadrant(lines, frontTitle, opt)
	case DiagramGitGraph:
		sg = compileGitGraph(lines, frontTitle, opt)
	case DiagramSankey:
		sg = compileSankey(lines, frontTitle, opt)
	case DiagramRadar:
		sg = compileRadar(lines, frontTitle, opt)
	case DiagramTreemap:
		sg = compileTreemap(lines, frontTitle, opt)
	case DiagramJourney:
		sg = compileJourney(lines, frontTitle, opt)
	case DiagramKanban:
		sg = compileKanban(lines, frontTitle, opt)
	case DiagramBlock:
		sg = compileBlock(lines, frontTitle, opt)
	case DiagramArchitecture:
		sg = compileArchitecture(lines, frontTitle, opt)
	case DiagramPacket:
		sg = compilePacket(lines, frontTitle, opt)
	case DiagramC4Context, DiagramC4Container, DiagramC4Component, DiagramC4Dynamic:
		sg = compileC4(kind, lines, frontTitle, opt)
	case DiagramRequirement:
		sg = compileRequirement(lines, frontTitle, opt)
	}
	sg.Hash = hash
	return sg, nil
}

// applyAutoDirection flips horizontal directions (LR/RL) to vertical (TD) when
// AutoDirection is enabled and ContainerWidth is below DirectionBreakpoint.
func applyAutoDirection(dir Direction, opt LayoutOptions) (eff Direction, flipped bool) {
	if opt.AutoDirection && opt.ContainerWidth > 0 && opt.ContainerWidth < opt.DirectionBreakpoint {
		if dir == DirLR || dir == DirRL {
			return DirTD, true
		}
	}
	return dir, false
}

// IsSafeLinkURL strictly allows http://, https://, mailto:, and tel: URLs while
// rejecting javascript:, vbscript:, data:, file:, protocol-relative //host, and
// control/HTML delimiter characters (aligned with Obsidian Pele security model).
func IsSafeLinkURL(raw string) bool {
	u := trimASCII(raw)
	if u == "" || strings.HasPrefix(u, "//") {
		return false
	}
	for i := 0; i < len(u); i++ {
		c := u[i]
		if c < 0x20 || c == 0x7f || c == '"' || c == '\'' || c == '<' || c == '>' || c == '`' {
			return false
		}
	}
	return hasPrefixFoldASCII(u, "https://") ||
		hasPrefixFoldASCII(u, "http://") ||
		hasPrefixFoldASCII(u, "mailto:") ||
		hasPrefixFoldASCII(u, "tel:")
}

func firstWord(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' || s[i] == ':' || s[i] == ';' {
			return s[:i]
		}
	}
	return s
}

func parseDirectionToken(tok string) (Direction, bool) {
	switch strings.ToUpper(strings.TrimRight(trimASCII(tok), ";")) {
	case "TD", "TB":
		return DirTD, true
	case "LR":
		return DirLR, true
	case "BT":
		return DirBT, true
	case "RL":
		return DirRL, true
	default:
		return DirTD, false
	}
}
