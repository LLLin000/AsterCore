package asterdoc

import (
	"container/list"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// SciContainer represents one live plate/container node in the document's Scientific Graph.
type SciContainer struct {
	ID            string
	Title         string
	Topology      string
	Format        int
	Rows          int
	Columns       int
	Assigned      bool // false when plate has zero assigned group wells (unassigned blank plate!)
	TotalWells    int
	SampleWells   int // Assigned wells excluding role == "blank", role == "edge_pbs", AND excluded_wells
	BlankWells    int // Analytical assay blanks (role == "blank" only; excludes "edge_pbs")
	EdgePBSWells  int // Physical perimeter PBS evaporation-guard wells (role == "edge_pbs")
	ExcludedWells int
	BlankSet      map[string]bool
	EdgePBSSet    map[string]bool
	ExcludedSet   map[string]bool
	SampleByWell  map[string]string
	GroupWells    map[string][]string
	ByteOffset    int
}

// SciUnit represents one unified experimental unit (one physical well/sample slot bound to its
// experimental group, replicate index, and blank/excluded status) consumed across calculators,
// capture grids, and data tables within the same document.
type SciUnit struct {
	PlateID          string
	WellID           string
	GroupID          string
	GroupName        string
	SampleID         string
	Role             string // "treatment" | "control" | "blank" | "excluded"
	RepIndex         int    // 1-based technical replicate index within its group
	BiologicalUnitID string
	TechRepIndex     int    // 1-based technical replicate index within its BiologicalUnit
	Blank            bool
	Excluded         bool
}

// BiologicalUnit represents one independent biological replicate (n) within an experimental group,
// aggregating its k technical replicate wells (plateID:wellID) so biological sample size n is never
// conflated with technical well count n*k.
type BiologicalUnit struct {
	ID                           string
	GroupID                      string
	GroupName                    string
	BioRepIndex                  int
	SampleIDs                    []string
	TechWells                    []string
	ExperimentalUnitIndependence string // "confirmed" | "inferred" | "unknown"
	IndependentN                 int
	IndependentNKnown            bool
	UnitStatus                   string
}

// EffectiveIndependentN reports the confirmed/inferred experimental sample size n and whether n is known.
// When ExperimentalUnitIndependence is "unknown", it returns (0, false) so callers never mistake unknown for n=0.
func (bu BiologicalUnit) EffectiveIndependentN() (int, bool) {
	if bu.ExperimentalUnitIndependence == "unknown" || !bu.IndependentNKnown || bu.IndependentN <= 0 {
		return 0, false
	}
	return bu.IndependentN, true
}

// IndependentNPtr returns a pointer to the known independent unit count, or nil when unknown.
func (bu BiologicalUnit) IndependentNPtr() *int {
	if n, ok := bu.EffectiveIndependentN(); ok {
		return &n
	}
	return nil
}

// FormatSampleN formats the sample count for display, avoiding "n = 0" when unit independence is unknown.
func (bu BiologicalUnit) FormatSampleN() string {
	if n, ok := bu.EffectiveIndependentN(); ok {
		return fmt.Sprintf("n = %d", n)
	}
	return "n 待确认 (unknown)"
}

// SciGroup represents one experimental group node from group_table@1.
type SciGroup struct {
	ID               string
	Name             string
	Role             string
	Condition        string
	Repeats          int
	IndependentN     int
	TechnicalRepeats int
	ByteOffset       int
}

// SciReagent captures upstream quantitative reagent facts extracted from calculators/params
// so downstream steps and Alt+Hover fallback can inherit known stock concentrations or MW.
type SciReagent struct {
	Name           string
	StockVal       float64
	StockUnit      string
	TargetVal      float64
	TargetUnit     string
	ConcWV         float64
	MW             float64
	SourceModuleID string
	ByteOffset     int
}

// SciAnchor captures a declared step timepoint/reference anchor such as {#t0} or {#obs-6h},
// plus its optional live/persisted RecordedAt wall-clock timestamp when executed in Run/Lab mode.
type SciAnchor struct {
	ID         string
	StepTitle  string
	ByteOffset int
	RecordedAt time.Time
}

// SciCalcOutput records one evaluated output (or parameter) row from an upstream calculator@1
// so downstream calculators can reactively chain via `@calc.<module_id>.<key>`.
type SciCalcOutput struct {
	ModuleID   string
	Title      string
	Key        string
	Label      string
	Amount     float64
	Unit       string
	IsFormula  bool
	ByteOffset int
}

// SciModuleNode records one module's position and kind in document order.
type SciModuleNode struct {
	ID    string
	Kind  string
	Title string
	Start int
	End   int
}

// SciAllocationMatrix captures a parsed SC-09 Sample × Assay mapping table inside SciGraph.
type SciAllocationMatrix struct {
	ModuleID string
	Model    AllocationMatrixModel
	Audit    AllocationAuditSummary
}

// SciGraph is the document-level reactive scientific semantic graph compiled from the AsterML AST
// in < 0.5 ms and cached by source hash. It serves as the single truth for:
//   - Cross-module live sync (plate SampleWells -> calculator @plate.sample_wells & attachment grids)
//   - Deterministic structural zone gating (blocking headings/metadata/materials/review from NL popups)
//   - Dynamic upstream context inheritance (reagents, plate, anchors, enclosing step, previous line)
type SciGraph struct {
	SourceHash                   string
	Source                       string
	Containers                   []SciContainer
	Groups                       []SciGroup
	Units                        []SciUnit
	BiologicalUnits              []BiologicalUnit
	UnitByPlateWell              map[string]SciUnit // key: plateID + ":" + strings.ToUpper(wellID)
	Reagents                     []SciReagent
	Anchors                      []SciAnchor
	CalcOutputs                  []SciCalcOutput
	CalcCycleErrors              []string
	ParamVars                    map[string]float64
	ParamUnits                   map[string]string
	Allocations                  []SciAllocationMatrix
	Modules                      []SciModuleNode
	Outline                      []*OutlineNode
	Steps                        *StepTree
	ExperimentalUnitIndependence string // "confirmed" | "inferred" | "unknown"
	IndependentN                 int
	IndependentNKnown            bool
	UnitStatus                   string
}

// EffectiveIndependentN reports the confirmed/inferred document-level sample size n and whether it is known.
// When ExperimentalUnitIndependence is "unknown", it returns (0, false) so downstream code never treats unknown as n=0.
func (g *SciGraph) EffectiveIndependentN() (int, bool) {
	if g == nil || g.ExperimentalUnitIndependence == "unknown" || !g.IndependentNKnown || g.IndependentN <= 0 {
		return 0, false
	}
	return g.IndependentN, true
}

// IndependentNPtr returns a nullable pointer to the independent sample count (nil when unknown).
func (g *SciGraph) IndependentNPtr() *int {
	if n, ok := g.EffectiveIndependentN(); ok {
		return &n
	}
	return nil
}

// FormatSampleN formats the document-level sample count safely for UI/statistical summaries.
func (g *SciGraph) FormatSampleN() string {
	if n, ok := g.EffectiveIndependentN(); ok {
		return fmt.Sprintf("n = %d", n)
	}
	return "n 待确认 (unknown)"
}

// NLZone classifies a line's structural role in the AsterML document.
type NLZone string

const (
	ZoneStepBody   NLZone = "step_body"
	ZoneDesignPlan NLZone = "design_plan"
	ZoneHeading    NLZone = "heading"
	ZoneMetadata   NLZone = "metadata"
	ZoneMaterials  NLZone = "materials"
	ZoneReview     NLZone = "review"
)

// ScientificLineContext is the dynamic upstream context snapshot at a specific byte offset.
type ScientificLineContext struct {
	Offset           int
	Zone             NLZone
	ChapterTitle     string
	StepTitle        string
	PrevLine         string // Immediately preceding non-empty prose line within the same step/section
	ActivePlate      *SciContainer
	UpstreamGroups   []SciGroup
	UpstreamReagents []SciReagent
	UpstreamAnchors  []SciAnchor
	NextModuleKind   string
}

// AllowedForNL reports whether this structural zone is eligible for Alt+Hover NL->Module conversion.
func (ctx ScientificLineContext) AllowedForNL() bool {
	return ctx.Zone == ZoneStepBody || ctx.Zone == ZoneDesignPlan
}

// AllowsKind checks whether a routed module kind is appropriate for this structural zone.
func (ctx ScientificLineContext) AllowsKind(kind string) bool {
	switch ctx.Zone {
	case ZoneStepBody:
		return kind == "timer" || kind == "calculator" || kind == "plate_group" || kind == "attachment" || kind == "param_table"
	case ZoneDesignPlan:
		return kind == "plate_group" || kind == "calculator"
	default:
		return false
	}
}

// LookupReagent finds the most recent upstream reagent matching name (case-insensitive substring).
// Structured module facts (calculator/param_table) always take precedence over lightweight prose facts!
func (ctx ScientificLineContext) LookupReagent(name string) *SciReagent {
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return nil
	}
	var proseFallback *SciReagent
	for i := len(ctx.UpstreamReagents) - 1; i >= 0; i-- {
		r := &ctx.UpstreamReagents[i]
		rn := strings.ToLower(strings.TrimSpace(r.Name))
		if rn != "" && (rn == want || strings.Contains(rn, want) || strings.Contains(want, rn)) {
			if r.SourceModuleID != "prose" {
				return r
			}
			if proseFallback == nil {
				proseFallback = r
			}
		}
	}
	return proseFallback
}

// LookupReagentForDilution finds the best upstream stock reagent whose concentration is
// physically higher than the target concentration (C1 > C2 in the same unit family), preventing
// working concentrations from ever being mistakenly inherited as stock solutions.
func (ctx ScientificLineContext) LookupReagentForDilution(name string, targetVal float64, targetUnit string) *SciReagent {
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return nil
	}
	s2, f2 := concFactorToBase(targetUnit)
	tBase := targetVal * s2

	satisfiesPhys := func(r *SciReagent) bool {
		if r == nil || r.StockVal <= 0 || r.StockUnit == "" {
			return false
		}
		if targetVal <= 0 {
			return true
		}
		s1, f1 := concFactorToBase(r.StockUnit)
		if f1 == f2 && (f1 == "mass_conc" || f1 == "molar") {
			return r.StockVal*s1 > tBase
		}
		// Cross-dimension (mass_conc <-> molar): STRICTLY forbidden unless molecular weight MW > 0!
		if (f1 == "mass_conc" && f2 == "molar") || (f1 == "molar" && f2 == "mass_conc") {
			if r.MW <= 0 {
				return false
			}
			if f1 == "mass_conc" && f2 == "molar" {
				// ng/mL -> nM: (ng/mL) / MW(g/mol) * 1000 = nM
				c1nM := (r.StockVal * s1) * 1000.0 / r.MW
				return c1nM > tBase
			}
			// nM -> ng/mL: nM * MW / 1000
			c1ngML := (r.StockVal * s1) * r.MW / 1000.0
			return c1ngML > tBase
		}
		return false
	}

	var proseFallback *SciReagent
	for i := len(ctx.UpstreamReagents) - 1; i >= 0; i-- {
		r := &ctx.UpstreamReagents[i]
		rn := strings.ToLower(strings.TrimSpace(r.Name))
		if rn != "" && (rn == want || strings.Contains(rn, want) || strings.Contains(want, rn)) {
			if !satisfiesPhys(r) {
				continue
			}
			if r.SourceModuleID != "prose" {
				return r
			}
			if proseFallback == nil {
				proseFallback = r
			}
		}
	}
	return proseFallback
}
// ONLY when the sentence is short or contains implicit anaphoric references ("同上"/"刚才"/"再做").
func (ctx ScientificLineContext) MicroContextText(sentence string) string {
	s := strings.TrimSpace(sentence)
	if s == "" || ctx.StepTitle == "" {
		return s
	}
	if needsStepMicroContext(s) {
		return fmt.Sprintf("[%s] %s", ctx.StepTitle, s)
	}
	return s
}

var (
	reAnaphoricCue  = regexp.MustCompile(`(同上|刚才|上述|上次|上一步|再做|再照|再孵育|补足|继续|按之前|按上面|该溶液|该步骤)`)
	reMetaKeyBullet = regexp.MustCompile(`^[ \t]*(?:[-*+][ \t]+)?\*\*[^*\r\n]{1,18}\*\*\s*[：:]`)
	rePlainMetaKey  = regexp.MustCompile(`^[ \t]*(?:[-*+][ \t]+)?(?:研究体系|单一自变量|实验目的|实验目标|检测指标|试剂耗材|耗材清单|实验背景|设备参数|注意事项|结论|总结|讨论|复盘)\s*[：:]`)
	reMaterialsChap = regexp.MustCompile(`(?i)(试剂|耗材|材料|仪器|设备|materials|reagents|equipment)`)
	reReviewChap    = regexp.MustCompile(`(?i)(讨论|复盘|总结|结论|数据分析|结果分析|discussion|troubleshooting|analysis|review|notes)`)
	reDesignChap    = regexp.MustCompile(`(?i)(设计|分组|孔板|布局|因子|配液|计算|方案概览|design|layout|setup)`)
	reKnownReagName   = regexp.MustCompile(`(?i)\b(VEGF|EGF|bFGF|TGF-?β1?|GelMA|LAP|FBS|DMEM|RPMI|PBS|DPBS|DMSO|PFA|BSA|Triton|PMSF|RIPA|IPTG|EDTA|HEPES|Tris|NaCl|DTT|DAPI|CCK-?8|Matrigel|SYBR|Doxorubicin|Cisplatin|Rapamycin|Ampicillin|Kanamycin|Puromycin|Primer|引物|一抗|二抗|多聚甲醛)\b`)
	reCustomReagStock = regexp.MustCompile(`(?i)([A-Za-z][A-Za-z0-9_-]{1,24})\s*(?:母液|储液|原液|stock|浓缩液)`)
	reCustomReagDil   = regexp.MustCompile(`(?i)(?:将|把|取)\s*([A-Za-z][A-Za-z0-9_-]{1,24})\s*(?:母液|储液|原液)?\s*(?:稀释|配制|配成|梯度)`)
	reProseStockCue   = regexp.MustCompile(`(?i)(母液|储液|原液|stock|浓缩液|MW|分子量)`)
	reProseWorkingCue = regexp.MustCompile(`(?i)(工作浓度|终浓度|工作液|处理浓度|稀释至|稀释到|稀释成)`)
)

func extractReagentName(text string) string {
	if m := reKnownReagName.FindString(text); m != "" {
		return m
	}
	if sm := reCustomReagStock.FindStringSubmatch(text); len(sm) >= 2 {
		return strings.TrimSpace(sm[1])
	}
	if sm := reCustomReagDil.FindStringSubmatch(text); len(sm) >= 2 {
		return strings.TrimSpace(sm[1])
	}
	return ""
}

func needsStepMicroContext(sentence string) bool {
	if reAnaphoricCue.MatchString(sentence) {
		return true
	}
	// Very short implicit commands inside a step (e.g. "继续 3 轮", "再照 30 秒")
	return len([]rune(sentence)) <= 12
}

const sciGraphCacheMaxEntries = 256

type sciGraphCacheKey struct {
	hash uint64
	len  int
}

type sciGraphCacheEntry struct {
	key   sciGraphCacheKey
	graph *SciGraph
}

var (
	sciGraphMu    sync.Mutex
	sciGraphLRU   = list.New()
	sciGraphCache = make(map[sciGraphCacheKey]*list.Element, 64)

	sciHashMemoRing [8]struct {
		src  string
		ptr  *byte
		len  int
		hash uint64
	}
	sciHashMemoNext int
)

// hashStringFNV64a computes a zero-allocation 64-bit FNV-1a hash of s.
func hashStringFNV64a(s string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var h uint64 = offset64
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime64
	}
	return h
}

func sciGraphHashLocked(s string) uint64 {
	n := len(s)
	if n == 0 {
		return 14695981039346656037
	}
	ptr := unsafe.StringData(s)
	for i := range sciHashMemoRing {
		if sciHashMemoRing[i].ptr == ptr && sciHashMemoRing[i].len == n {
			return sciHashMemoRing[i].hash
		}
	}
	h := hashStringFNV64a(s)
	idx := sciHashMemoNext & 7
	sciHashMemoNext++
	sciHashMemoRing[idx].src = s
	sciHashMemoRing[idx].ptr = ptr
	sciHashMemoRing[idx].len = n
	sciHashMemoRing[idx].hash = h
	return h
}

// BuildSciGraph compiles (or returns cached) the live Scientific Graph for doc in < 0.5 ms.
func BuildSciGraph(doc *Document) *SciGraph {
	g, _, _ := BuildSciGraphWithStats(doc)
	return g
}

// BuildSciGraphWithStats returns the live Scientific Graph along with whether it hit the
// FNV-1a source cache and the exact wall-clock lookup/compile duration.
func BuildSciGraphWithStats(doc *Document) (g *SciGraph, cacheHit bool, dur time.Duration) {
	t0 := time.Now()
	if doc == nil {
		return &SciGraph{}, false, time.Since(t0)
	}
	sciGraphMu.Lock()
	key := sciGraphCacheKey{
		hash: sciGraphHashLocked(doc.Source),
		len:  len(doc.Source),
	}
	if el, ok := sciGraphCache[key]; ok {
		sciGraphLRU.MoveToFront(el)
		cached := el.Value.(*sciGraphCacheEntry).graph
		sciGraphMu.Unlock()
		return cached, true, time.Since(t0)
	}
	sciGraphMu.Unlock()

	hashStr := strconv.FormatUint(key.hash, 16) + ":" + strconv.Itoa(key.len)
	g = compileSciGraph(doc, hashStr)

	sciGraphMu.Lock()
	if el, ok := sciGraphCache[key]; ok {
		sciGraphLRU.MoveToFront(el)
		el.Value.(*sciGraphCacheEntry).graph = g
	} else {
		if sciGraphLRU.Len() >= sciGraphCacheMaxEntries {
			if back := sciGraphLRU.Back(); back != nil {
				old := back.Value.(*sciGraphCacheEntry)
				delete(sciGraphCache, old.key)
				sciGraphLRU.Remove(back)
			}
		}
		el := sciGraphLRU.PushFront(&sciGraphCacheEntry{key: key, graph: g})
		sciGraphCache[key] = el
	}
	sciGraphMu.Unlock()
	return g, false, time.Since(t0)
}

func compileSciGraph(doc *Document, hash string) *SciGraph {
	g := &SciGraph{
		SourceHash:      hash,
		Source:          doc.Source,
		UnitByPlateWell: map[string]SciUnit{},
		Outline:         ParseDocumentOutline(doc.Source, doc),
		Steps:           ParseStepTree(doc.Source, doc),
	}

	flat, _ := flattenModules(doc.Modules)

	// Pre-index recorded timer modules sorted by Start once so step-anchor binding runs
	// in O(steps + modules) / O(steps log timers) instead of O(steps × modules).
	type timedTimer struct {
		start int
		ts    time.Time
	}
	var timers []timedTimer
	timersSorted := true
	prevStart := -1
	for _, m := range flat {
		if m.Kind != "timer" {
			continue
		}
		ts := firstNonEmpty(textValue(m.Data, "started_at"), textValue(m.Data, "completed_at"))
		if ts == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			continue
		}
		if m.Start < prevStart {
			timersSorted = false
		}
		prevStart = m.Start
		timers = append(timers, timedTimer{start: m.Start, ts: parsed})
	}
	if !timersSorted {
		sort.Slice(timers, func(i, j int) bool { return timers[i].start < timers[j].start })
	}

	// 1. Collect step anchors ({#t0}, {#obs-6h}, ...) and link any persisted timer timestamp inside that step!
	var walkSteps func(nodes []*StepNode)
	walkSteps = func(nodes []*StepNode) {
		for _, sn := range nodes {
			if sn == nil {
				continue
			}
			if sn.Anchor != "" {
				anc := SciAnchor{
					ID:         sn.Anchor,
					StepTitle:  sn.Title,
					ByteOffset: sn.LineStart,
				}
				if len(timers) > 0 {
					idx := sort.Search(len(timers), func(i int) bool { return timers[i].start >= sn.LineStart })
					if idx < len(timers) && timers[idx].start <= sn.ScopeEnd {
						anc.RecordedAt = timers[idx].ts
					}
				}
				g.Anchors = append(g.Anchors, anc)
			}
			walkSteps(sn.Children)
		}
	}
	if g.Steps != nil {
		walkSteps(g.Steps.Roots)
	}

	// 1b. Lightweight single-document prose reagent fact harvesting (strictly lower priority than structured modules).
	// Extracts explicit stock concentrations / MW written in Design or Materials bullets within the SAME file.
	harvestProseReagents(doc.Source, g)

	// 2. Compile all modules (including nested step@1.blocks[]) in document order into Containers, Groups, Reagents, and CalcOutputs
	for _, m := range flat {
		g.Modules = append(g.Modules, SciModuleNode{
			ID:    m.ID,
			Kind:  m.Kind,
			Title: textValue(m.Data, "title"),
			Start: m.Start,
			End:   m.End,
		})

		switch m.Kind {
		case "plate":
			sc := compilePlateContainer(m)
			g.Containers = append(g.Containers, sc)
		case "group_table":
			for _, rm := range mapSlice(m.Data["rows"]) {
				indN := int(numOrZero(rm["independent_n"]))
				techR := int(numOrZero(rm["technical_repeats"]))
				repeats := techR
				if indN > 0 {
					repeats = indN
				}
				g.Groups = append(g.Groups, SciGroup{
					ID:               textValue(rm, "id"),
					Name:             textValue(rm, "name"),
					Role:             textValue(rm, "role"),
					Condition:        textValue(rm, "condition"),
					Repeats:          repeats,
					IndependentN:     indN,
					TechnicalRepeats: techR,
					ByteOffset:       m.Start,
				})
			}
		case "calculator":
			if reag, ok := extractReagentFromCalculator(m); ok {
				g.Reagents = append(g.Reagents, reag)
			}
		case "data_table":
			if IsAllocationMatrixModule(m.Data) {
				if am, err := ParseAllocationMatrix(m.Data); err == nil {
					g.Allocations = append(g.Allocations, SciAllocationMatrix{
						ModuleID: m.ID,
						Model:    am,
						Audit:    AuditAllocationMatrix(am),
					})
				}
			}
		case "timer":
			// Allow ANY timer declaring `anchor` + `started_at`/`completed_at` to stamp that anchor
			// for all sibling downstream window timers in the same document!
			if ancID := strings.TrimSpace(textValue(m.Data, "anchor")); ancID != "" {
				if ts := firstNonEmpty(textValue(m.Data, "started_at"), textValue(m.Data, "completed_at")); ts != "" {
					if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
						found := false
						for i := range g.Anchors {
							if g.Anchors[i].ID == ancID {
								if g.Anchors[i].RecordedAt.IsZero() {
									g.Anchors[i].RecordedAt = parsed
								}
								found = true
								break
							}
						}
						if !found {
							g.Anchors = append(g.Anchors, SciAnchor{ID: ancID, StepTitle: textValue(m.Data, "title"), ByteOffset: m.Start, RecordedAt: parsed})
						}
					}
				}
			}
		}
	}

	// 2b. Build unified experimental units table (SciUnit) linking every plate well to group/role/rep/excluded
	populateSciUnitsWithMeta(g, collectUnitDesignMeta(doc))

	// 3. Evaluate upstream calculator outputs in document order for reactive `@calc.<id>.<key>` chaining
	populateCalcOutputsDAG(doc, g)
	return g
}

type unitDesignMeta struct {
	ExperimentalUnit string
	Randomization    string
	GroupIndepN      map[string]int
	GroupTechRep     map[string]int
	PlateBioReps     map[string]map[string]int
}

func collectUnitDesignMeta(doc *Document) unitDesignMeta {
	meta := unitDesignMeta{
		GroupIndepN:  map[string]int{},
		GroupTechRep: map[string]int{},
		PlateBioReps: map[string]map[string]int{},
	}
	if doc == nil {
		return meta
	}
	flat, _ := flattenModules(doc.Modules)
	for _, m := range flat {
		switch m.Kind {
		case "experiment":
			if meta.ExperimentalUnit == "" {
				meta.ExperimentalUnit = strings.TrimSpace(textValue(m.Data, "experimental_unit"))
			}
			if meta.Randomization == "" {
				meta.Randomization = strings.TrimSpace(textValue(m.Data, "randomization"))
			}
		case "group":
			gid := textValue(m.Data, "id")
			if gid != "" {
				if indN := int(numOrZero(m.Data["independent_n"])); indN > 0 {
					meta.GroupIndepN[gid] = indN
				}
				if techR := int(numOrZero(m.Data["technical_repeats"])); techR > 0 {
					meta.GroupTechRep[gid] = techR
				}
			}
		case "group_table":
			for _, rm := range mapSlice(m.Data["rows"]) {
				gid := textValue(rm, "id")
				if gid == "" {
					continue
				}
				if indN := int(numOrZero(rm["independent_n"])); indN > 0 {
					meta.GroupIndepN[gid] = indN
				}
				if techR := int(numOrZero(rm["technical_repeats"])); techR > 0 {
					meta.GroupTechRep[gid] = techR
				}
			}
		case "plate":
			if m.ID == "" {
				continue
			}
			brMap := map[string]int{}
			if rawBR, ok := m.Data["bio_replicates"].(map[string]any); ok {
				for w, bv := range rawBR {
					if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
						if n := int(numOrZero(bv)); n > 0 {
							brMap[uw] = n
						}
					}
				}
			}
			if layersMap, ok := m.Data["layers"].(map[string]any); ok {
				if brLayer, ok := layersMap["bio_replicate"].(map[string]any); ok {
					for w, bv := range brLayer {
						if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
							if n := int(numOrZero(bv)); n > 0 {
								brMap[uw] = n
							}
						}
					}
				}
			}
			if len(brMap) > 0 {
				meta.PlateBioReps[m.ID] = brMap
			}
		}
	}
	return meta
}

func isSubOrganismalSliceUnit(expUnit string) bool {
	low := strings.ToLower(strings.TrimSpace(expUnit))
	if low == "" {
		return false
	}
	for _, cue := range []string{"slice", "section", "fov", "field", "切片", "视野"} {
		if strings.Contains(low, cue) {
			return true
		}
	}
	return false
}

func isTechnicalControlRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "negative_control", "positive_control", "blank", "edge_pbs", "standard", "ntc", "other":
		return true
	default:
		return false
	}
}

func populateSciUnits(g *SciGraph) {
	populateSciUnitsWithMeta(g, unitDesignMeta{
		GroupIndepN:  map[string]int{},
		GroupTechRep: map[string]int{},
		PlateBioReps: map[string]map[string]int{},
	})
}

func populateSciUnitsWithMeta(g *SciGraph, meta unitDesignMeta) {
	if g == nil {
		return
	}
	g.Units = nil
	g.BiologicalUnits = nil
	g.ExperimentalUnitIndependence = ""
	g.IndependentN = 0
	g.IndependentNKnown = false
	g.UnitStatus = ""
	if g.UnitByPlateWell == nil {
		g.UnitByPlateWell = map[string]SciUnit{}
	} else {
		clear(g.UnitByPlateWell)
	}

	groupNames := map[string]string{}
	groupRoles := map[string]string{}
	groupIndepN := map[string]int{}
	for gid, indN := range meta.GroupIndepN {
		if indN > 0 {
			groupIndepN[gid] = indN
		}
	}
	var groupOrder []string
	seenGroup := map[string]bool{}
	for _, grp := range g.Groups {
		if grp.ID == "" {
			continue
		}
		if !seenGroup[grp.ID] {
			seenGroup[grp.ID] = true
			groupOrder = append(groupOrder, grp.ID)
		}
		groupNames[grp.ID] = firstNonEmpty(grp.Name, grp.ID)
		groupRoles[grp.ID] = grp.Role
		if grp.IndependentN > 0 {
			groupIndepN[grp.ID] = grp.IndependentN
		}
	}

	activeUnitIdxByGroup := map[string][]int{}
	groupedWellByPlate := map[string]map[string]bool{}
	var extraGroupIDs []string
	for _, c := range g.Containers {
		if groupedWellByPlate[c.ID] == nil {
			groupedWellByPlate[c.ID] = map[string]bool{}
		}
		cGroupOrder := make([]string, 0, len(c.GroupWells))
		seenInC := map[string]bool{}
		for _, gid := range groupOrder {
			if _, ok := c.GroupWells[gid]; ok {
				cGroupOrder = append(cGroupOrder, gid)
				seenInC[gid] = true
			}
		}
		var rem []string
		for gid := range c.GroupWells {
			if !seenInC[gid] {
				rem = append(rem, gid)
			}
		}
		sort.Strings(rem)
		for _, gid := range rem {
			if !seenGroup[gid] {
				seenGroup[gid] = true
				extraGroupIDs = append(extraGroupIDs, gid)
			}
		}
		cGroupOrder = append(cGroupOrder, rem...)

		for _, gid := range cGroupOrder {
			wells := c.GroupWells[gid]
			gName := firstNonEmpty(groupNames[gid], gid)
			gRole := firstNonEmpty(groupRoles[gid], "treatment")
			rep := 0
			for _, w := range wells {
				uw := strings.ToUpper(strings.TrimSpace(w))
				if uw == "" {
					continue
				}
				groupedWellByPlate[c.ID][uw] = true
				isBlank := c.BlankSet != nil && c.BlankSet[uw]
				isEdgePBS := c.EdgePBSSet != nil && c.EdgePBSSet[uw]
				isExcl := c.ExcludedSet != nil && c.ExcludedSet[uw]
				role := gRole
				if isEdgePBS {
					role = "edge_pbs"
				} else if isBlank {
					role = "blank"
				} else if isExcl {
					role = "excluded"
				} else {
					rep++
				}
				u := SciUnit{
					PlateID:   c.ID,
					WellID:    uw,
					GroupID:   gid,
					GroupName: gName,
					SampleID:  c.SampleByWell[uw],
					Role:      role,
					RepIndex:  rep,
					Blank:     isBlank,
					Excluded:  isExcl,
				}
				idx := len(g.Units)
				g.Units = append(g.Units, u)
				g.UnitByPlateWell[c.ID+":"+uw] = u
				if !isBlank && !isEdgePBS && !isExcl {
					activeUnitIdxByGroup[gid] = append(activeUnitIdxByGroup[gid], idx)
				}
			}
		}
	}
	sort.Strings(extraGroupIDs)
	allGroupOrder := append(append([]string(nil), groupOrder...), extraGroupIDs...)

	hasExpUnit := meta.ExperimentalUnit != ""
	hasRand := meta.Randomization != ""
	hasSliceUnit := isSubOrganismalSliceUnit(meta.ExperimentalUnit)

	for _, gid := range allGroupOrder {
		unitIdxs := activeUnitIdxByGroup[gid]
		indN := groupIndepN[gid]
		if len(unitIdxs) == 0 && indN <= 0 {
			continue
		}
		gName := firstNonEmpty(groupNames[gid], gid)

		var distinctSamples []string
		bySample := map[string][]int{}
		allHaveSample := len(unitIdxs) > 0
		for _, idx := range unitIdxs {
			sid := strings.TrimSpace(g.Units[idx].SampleID)
			if sid == "" {
				allHaveSample = false
				break
			}
			if _, ok := bySample[sid]; !ok {
				distinctSamples = append(distinctSamples, sid)
			}
			bySample[sid] = append(bySample[sid], idx)
		}

		var distinctBioReps []int
		byBioRep := map[int][]int{}
		allHaveBioRep := len(unitIdxs) > 0
		for _, idx := range unitIdxs {
			u := g.Units[idx]
			br := meta.PlateBioReps[u.PlateID][u.WellID]
			if br <= 0 {
				allHaveBioRep = false
				break
			}
			if _, ok := byBioRep[br]; !ok {
				distinctBioReps = append(distinctBioReps, br)
			}
			byBioRep[br] = append(byBioRep[br], idx)
		}
		sort.Ints(distinctBioReps)

		// Detect pseudoreplication conflict: every well has an explicit sample ID,
		// yet fewer distinct samples exist than declared independent_n (e.g. multiple
		// slices from the same subject counted as separate n) without bio_replicates.
		sampleConflict := allHaveSample && indN > 0 && len(distinctSamples) < indN && !(allHaveBioRep && len(distinctBioReps) == indN)

		if indN > 0 && !sampleConflict {
			indepStatus := "inferred"
			if hasExpUnit || hasRand || (allHaveBioRep && len(distinctBioReps) == indN) {
				indepStatus = "confirmed"
			}

			if allHaveSample && len(distinctSamples) == indN {
				for bIdx, sid := range distinctSamples {
					bioID := fmt.Sprintf("%s:bio-%d", gid, bIdx+1)
					techIdxs := bySample[sid]
					techWells := make([]string, 0, len(techIdxs))
					for tIdx, uIdx := range techIdxs {
						g.Units[uIdx].BiologicalUnitID = bioID
						g.Units[uIdx].TechRepIndex = tIdx + 1
						g.UnitByPlateWell[g.Units[uIdx].PlateID+":"+g.Units[uIdx].WellID] = g.Units[uIdx]
						techWells = append(techWells, g.Units[uIdx].PlateID+":"+g.Units[uIdx].WellID)
					}
					g.BiologicalUnits = append(g.BiologicalUnits, BiologicalUnit{
						ID:                           bioID,
						GroupID:                      gid,
						GroupName:                    gName,
						BioRepIndex:                  bIdx + 1,
						SampleIDs:                    []string{sid},
						TechWells:                    techWells,
						ExperimentalUnitIndependence: indepStatus,
						IndependentN:                 indN,
						IndependentNKnown:            indepStatus != "unknown" && indN > 0,
						UnitStatus:                   indepStatus,
					})
				}
				continue
			}

			if allHaveBioRep && len(distinctBioReps) == indN {
				for bIdx, br := range distinctBioReps {
					bioID := fmt.Sprintf("%s:bio-%d", gid, bIdx+1)
					techIdxs := byBioRep[br]
					techWells := make([]string, 0, len(techIdxs))
					var sampleIDs []string
					seenS := map[string]bool{}
					for tIdx, uIdx := range techIdxs {
						g.Units[uIdx].BiologicalUnitID = bioID
						g.Units[uIdx].TechRepIndex = tIdx + 1
						g.UnitByPlateWell[g.Units[uIdx].PlateID+":"+g.Units[uIdx].WellID] = g.Units[uIdx]
						techWells = append(techWells, g.Units[uIdx].PlateID+":"+g.Units[uIdx].WellID)
						if sid := strings.TrimSpace(g.Units[uIdx].SampleID); sid != "" && !seenS[sid] {
							seenS[sid] = true
							sampleIDs = append(sampleIDs, sid)
						}
					}
					g.BiologicalUnits = append(g.BiologicalUnits, BiologicalUnit{
						ID:                           bioID,
						GroupID:                      gid,
						GroupName:                    gName,
						BioRepIndex:                  bIdx + 1,
						SampleIDs:                    sampleIDs,
						TechWells:                    techWells,
						ExperimentalUnitIndependence: indepStatus,
						IndependentN:                 indN,
						IndependentNKnown:            indepStatus != "unknown" && indN > 0,
						UnitStatus:                   indepStatus,
					})
				}
				continue
			}

			// Without explicit samples or bio_replicates mapping, do NOT fabricate biological units
			// by slicing unitIdxs evenly in list order. Fall through to mark independence "unknown".
		}

		// Explicit bio_replicates mapping + randomization/experimental_unit without explicit independent_n
		if indN <= 0 && allHaveBioRep && (hasExpUnit || hasRand) && !hasSliceUnit {
			inferredN := len(distinctBioReps)
			for bIdx, br := range distinctBioReps {
				bioID := fmt.Sprintf("%s:bio-%d", gid, bIdx+1)
				techIdxs := byBioRep[br]
				techWells := make([]string, 0, len(techIdxs))
				var sampleIDs []string
				seenS := map[string]bool{}
				for tIdx, uIdx := range techIdxs {
					g.Units[uIdx].BiologicalUnitID = bioID
					g.Units[uIdx].TechRepIndex = tIdx + 1
					g.UnitByPlateWell[g.Units[uIdx].PlateID+":"+g.Units[uIdx].WellID] = g.Units[uIdx]
					techWells = append(techWells, g.Units[uIdx].PlateID+":"+g.Units[uIdx].WellID)
					if sid := strings.TrimSpace(g.Units[uIdx].SampleID); sid != "" && !seenS[sid] {
						seenS[sid] = true
						sampleIDs = append(sampleIDs, sid)
					}
				}
				g.BiologicalUnits = append(g.BiologicalUnits, BiologicalUnit{
					ID:                           bioID,
					GroupID:                      gid,
					GroupName:                    gName,
					BioRepIndex:                  bIdx + 1,
					SampleIDs:                    sampleIDs,
					TechWells:                    techWells,
					ExperimentalUnitIndependence: "inferred",
					IndependentN:                 inferredN,
					IndependentNKnown:            inferredN > 0,
					UnitStatus:                   "inferred",
				})
			}
			continue
		}

		// Technical assay/calibration controls (e.g. no-primary staining control, NTC, blank, standard)
		// are NOT independent biological subjects; if they have no explicit biological sample_id or bio_rep
		// mapping, do not emit an "unknown" BiologicalUnit that would wipe out the document's confirmed n.
		if isTechnicalControlRole(groupRoles[gid]) && !allHaveSample && !allHaveBioRep {
			continue
		}

		// Ambiguous / unconfirmed independence: NEVER equate well/slice/technical count to independent n.
		var techWells []string
		var sampleIDs []string
		seenSample := map[string]bool{}
		for _, uIdx := range unitIdxs {
			u := g.Units[uIdx]
			techWells = append(techWells, u.PlateID+":"+u.WellID)
			if sid := strings.TrimSpace(u.SampleID); sid != "" && !seenSample[sid] {
				seenSample[sid] = true
				sampleIDs = append(sampleIDs, sid)
			}
		}
		g.BiologicalUnits = append(g.BiologicalUnits, BiologicalUnit{
			ID:                           fmt.Sprintf("%s:unknown", gid),
			GroupID:                      gid,
			GroupName:                    gName,
			BioRepIndex:                  0,
			SampleIDs:                    sampleIDs,
			TechWells:                    techWells,
			ExperimentalUnitIndependence: "unknown",
			IndependentN:                 0,
			IndependentNKnown:            false,
			UnitStatus:                   "unknown",
		})
	}

	// Detect unassigned physical samples in containers (e.g. multiple samples/slices without group assignment).
	hasUnassigned := false
	for _, c := range g.Containers {
		grouped := groupedWellByPlate[c.ID]
		var unassignedWells []string
		for w := range c.SampleByWell {
			uw := strings.ToUpper(strings.TrimSpace(w))
			if uw == "" || grouped[uw] || c.BlankSet[uw] || c.EdgePBSSet[uw] || c.ExcludedSet[uw] {
				continue
			}
			unassignedWells = append(unassignedWells, uw)
		}
		if len(unassignedWells) > 0 {
			hasUnassigned = true
			sort.Strings(unassignedWells)
			var techWells []string
			var sampleIDs []string
			seenS := map[string]bool{}
			for _, uw := range unassignedWells {
				techWells = append(techWells, c.ID+":"+uw)
				if sid := strings.TrimSpace(c.SampleByWell[uw]); sid != "" && !seenS[sid] {
					seenS[sid] = true
					sampleIDs = append(sampleIDs, sid)
				}
			}
			g.BiologicalUnits = append(g.BiologicalUnits, BiologicalUnit{
				ID:                           fmt.Sprintf("%s:unassigned:unknown", c.ID),
				GroupID:                      "",
				GroupName:                    "unassigned",
				BioRepIndex:                  0,
				SampleIDs:                    sampleIDs,
				TechWells:                    techWells,
				ExperimentalUnitIndependence: "unknown",
				IndependentN:                 0,
				UnitStatus:                   "unknown",
			})
		}
	}

	if len(g.BiologicalUnits) == 0 || hasUnassigned {
		g.ExperimentalUnitIndependence = "unknown"
		g.IndependentN = 0
		g.IndependentNKnown = false
		g.UnitStatus = "unknown"
		return
	}

	hasUnknown := false
	hasInferred := false
	for _, bu := range g.BiologicalUnits {
		switch bu.ExperimentalUnitIndependence {
		case "unknown", "":
			hasUnknown = true
		case "inferred":
			hasInferred = true
		}
	}
	switch {
	case hasUnknown:
		g.ExperimentalUnitIndependence = "unknown"
		g.IndependentN = 0
		g.IndependentNKnown = false
		g.UnitStatus = "unknown"
	case hasInferred:
		g.ExperimentalUnitIndependence = "inferred"
		g.IndependentN = len(g.BiologicalUnits)
		g.IndependentNKnown = len(g.BiologicalUnits) > 0
		g.UnitStatus = "inferred"
	default:
		g.ExperimentalUnitIndependence = "confirmed"
		g.IndependentN = len(g.BiologicalUnits)
		g.IndependentNKnown = len(g.BiologicalUnits) > 0
		g.UnitStatus = "confirmed"
	}
}

// AllSampleWells returns the sum of active experimental wells (excluding blank & excluded wells)
// across all plates in the document (for multi-plate mastermix totals via `@plate.all_sample_wells`).
func (g *SciGraph) AllSampleWells() int {
	if g == nil {
		return 0
	}
	tot := 0
	for _, c := range g.Containers {
		tot += c.SampleWells
	}
	return tot
}

// UnitForWell looks up the unified SciUnit for a plate+well coordinate.
// When plateID is specified, ONLY that plate is searched (never falling back to other plates).
// When plateID is empty, lookup succeeds only for genuine single-plate documents.
func (g *SciGraph) UnitForWell(plateID, wellID string) (SciUnit, bool) {
	if g == nil || g.UnitByPlateWell == nil {
		return SciUnit{}, false
	}
	uw := strings.ToUpper(strings.TrimSpace(wellID))
	pid := strings.TrimSpace(plateID)
	if pid != "" {
		u, ok := g.UnitByPlateWell[pid+":"+uw]
		return u, ok
	}
	if sp := g.SinglePlate(); sp != nil {
		u, ok := g.UnitByPlateWell[sp.ID+":"+uw]
		return u, ok
	}
	return SciUnit{}, false
}

// SciGroupReadoutStats holds per-group summary statistics computed from SciUnit-linked well readings,
// automatically excluding blank and excluded wells and optionally subtracting blank mean background.
type SciGroupReadoutStats struct {
	GroupID   string
	GroupName string
	Count     int
	Mean      float64
	SD        float64
	CorrMean  float64 // Mean - BlankMean when blank wells have readings
}

// SummarizeWellReadings aggregates numeric well readings by SciUnit group, automatically
// skipping excluded wells and computing blank-subtracted means when blank wells are present.
func (g *SciGraph) SummarizeWellReadings(plateID string, readings map[string]float64) (blankMean float64, hasBlank bool, stats []SciGroupReadoutStats) {
	if g == nil || len(readings) == 0 {
		return 0, false, nil
	}
	var blankVals []float64
	byGroup := map[string][]float64{}
	groupName := map[string]string{}
	var order []string
	seenOrd := map[string]bool{}

	for _, u := range g.Units {
		if plateID != "" && u.PlateID != plateID {
			continue
		}
		val, ok := readings[u.WellID]
		if !ok || u.Excluded {
			continue
		}
		if u.Blank {
			blankVals = append(blankVals, val)
			continue
		}
		if !seenOrd[u.GroupID] {
			seenOrd[u.GroupID] = true
			order = append(order, u.GroupID)
			groupName[u.GroupID] = u.GroupName
		}
		byGroup[u.GroupID] = append(byGroup[u.GroupID], val)
	}
	if len(blankVals) > 0 {
		sum := 0.0
		for _, v := range blankVals {
			sum += v
		}
		blankMean = sum / float64(len(blankVals))
		hasBlank = true
	}
	for _, gid := range order {
		vals := byGroup[gid]
		if len(vals) == 0 {
			continue
		}
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		mean := sum / float64(len(vals))
		sd := 0.0
		if len(vals) > 1 {
			vSum := 0.0
			for _, v := range vals {
				d := v - mean
				vSum += d * d
			}
			sd = sqrtFloat(vSum / float64(len(vals)-1))
		}
		stats = append(stats, SciGroupReadoutStats{
			GroupID:   gid,
			GroupName: groupName[gid],
			Count:     len(vals),
			Mean:      round4(mean),
			SD:        round4(sd),
			CorrMean:  round4(mean - blankMean),
		})
	}
	return blankMean, hasBlank, stats
}

func sqrtFloat(x float64) float64 {
	if x <= 0 {
		return 0
	}
	z := x
	for i := 0; i < 16; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}

func harvestProseReagents(src string, g *SciGraph) {
	if src == "" || g == nil {
		return
	}
	_, bodyStart, _ := ScanFrontmatter(src)
	inFence := false
	off := 0
	for _, line := range strings.Split(src, "\n") {
		curOff := off
		off += len(line) + 1
		if curOff < bodyStart {
			continue
		}
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			inFence = !inFence
			continue
		}
		if inFence || trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		// Never mis-harvest working/final concentrations or dilution actions as stock solutions!
		if reProseWorkingCue.MatchString(trim) {
			continue
		}
		if !reProseStockCue.MatchString(trim) {
			continue
		}
		reagName := extractReagentName(trim)
		if reagName == "" {
			continue
		}
		r := SciReagent{
			Name:           reagName,
			SourceModuleID: "prose",
			ByteOffset:     curOff,
		}
		hasFact := false
		if cs := reNLConc.FindStringSubmatch(trim); len(cs) >= 3 {
			if v, err := strconv.ParseFloat(cs[1], 64); err == nil && v > 0 {
				r.StockVal = v
				r.StockUnit = strings.ReplaceAll(strings.ReplaceAll(cs[2], "µ", "u"), "μ", "u")
				hasFact = true
			}
		}
		if mwM := reNLMW.FindStringSubmatch(trim); len(mwM) >= 2 {
			if v, err := strconv.ParseFloat(mwM[1], 64); err == nil && v > 0 {
				r.MW = v
				hasFact = true
			}
		}
		if !hasFact {
			if pm := reNLPercentWV.FindStringSubmatch(trim); len(pm) >= 2 {
				if v, err := strconv.ParseFloat(pm[1], 64); err == nil && v > 0 {
					r.ConcWV = v
					hasFact = true
				}
			}
		}
		if hasFact {
			g.Reagents = append(g.Reagents, r)
		}
	}
}

// populatePlateVarsFromSciGraph populates canonical plate and group well-count variables
// from compiled SciGraph containers. Both blank-role wells and excluded_wells are excluded
// consistently for plate_sample_wells and group_*_wells; plate_wells reflects TotalWells.
func populatePlateVarsFromSciGraph(g *SciGraph, vars map[string]float64, varUnits map[string]string) {
	if g == nil {
		return
	}
	if pl := g.SinglePlate(); pl != nil && pl.Assigned {
		if pl.SampleWells > 0 {
			vars["plate_sample_wells"] = float64(pl.SampleWells)
			varUnits["plate_sample_wells"] = "孔"
		}
		vars["plate_blank_wells"] = float64(pl.BlankWells)
		varUnits["plate_blank_wells"] = "孔"
		if activeTotal := pl.SampleWells + pl.BlankWells; activeTotal > 0 {
			vars["plate_wells"] = float64(activeTotal)
			vars["n_wells"] = float64(activeTotal)
			varUnits["plate_wells"] = "孔"
			varUnits["n_wells"] = "孔"
		}
		for gk, ws := range pl.GroupWells {
			active := 0
			for _, w := range ws {
				if !pl.BlankSet[w] && !pl.EdgePBSSet[w] && !pl.ExcludedSet[w] {
					active++
				}
			}
			vars["group_"+sanitizeCalcVar(gk)+"_wells"] = float64(active)
			varUnits["group_"+sanitizeCalcVar(gk)+"_wells"] = "孔"
		}
	}
	if allSW := g.AllSampleWells(); allSW > 0 {
		vars["plate_all_sample_wells"] = float64(allSW)
		varUnits["plate_all_sample_wells"] = "孔"
	}
	for _, c := range g.Containers {
		if !c.Assigned {
			continue
		}
		cid := sanitizeCalcVar(c.ID)
		vars["plate_"+cid+"_sample_wells"] = float64(c.SampleWells)
		vars["plate_"+cid+"_wells"] = float64(c.TotalWells)
		vars["plate_"+cid+"_blank_wells"] = float64(c.BlankWells)
		varUnits["plate_"+cid+"_sample_wells"] = "孔"
		varUnits["plate_"+cid+"_wells"] = "孔"
		varUnits["plate_"+cid+"_blank_wells"] = "孔"
		for gk, ws := range c.GroupWells {
			active := 0
			for _, w := range ws {
				if !c.BlankSet[w] && !c.EdgePBSSet[w] && !c.ExcludedSet[w] {
					active++
				}
			}
			key := "plate_" + cid + "_group_" + sanitizeCalcVar(gk) + "_wells"
			vars[key] = float64(active)
			varUnits[key] = "孔"
		}
	}
}

var rePlateGroupWellsRef = regexp.MustCompile(`@plate\.([A-Za-z0-9_-]+)\.group_wells\(([^)]*)\)`)

// ResolvePlateGroupWellsCount returns the live count of unique non-blank, non-excluded
// wells on plateID belonging to any group in groupIDs.
func (g *SciGraph) ResolvePlateGroupWellsCount(plateID string, groupIDs []string) (int, bool) {
	if g == nil || strings.TrimSpace(plateID) == "" || len(groupIDs) == 0 {
		return 0, false
	}
	var cont *SciContainer
	wantPlate := strings.TrimSpace(plateID)
	for i := range g.Containers {
		if g.Containers[i].ID == wantPlate || sanitizeCalcVar(g.Containers[i].ID) == sanitizeCalcVar(wantPlate) {
			cont = &g.Containers[i]
			break
		}
	}
	if cont == nil {
		return 0, false
	}
	seen := make(map[string]bool)
	for _, gid := range groupIDs {
		tg := strings.TrimSpace(gid)
		if tg == "" {
			continue
		}
		for _, w := range cont.GroupWells[tg] {
			uw := strings.ToUpper(strings.TrimSpace(w))
			if uw == "" || cont.BlankSet[uw] || cont.EdgePBSSet[uw] || cont.ExcludedSet[uw] {
				continue
			}
			seen[uw] = true
		}
	}
	return len(seen), true
}

func plateGroupWellsVarKey(plateID string, groupIDs []string) string {
	clean := make([]string, 0, len(groupIDs))
	seen := make(map[string]bool, len(groupIDs))
	for _, g := range groupIDs {
		sg := sanitizeCalcVar(g)
		if sg != "" && !seen[sg] {
			seen[sg] = true
			clean = append(clean, sg)
		}
	}
	sort.Strings(clean)
	return "plate_" + sanitizeCalcVar(plateID) + "_group_wells_" + strings.Join(clean, "_")
}

func resolveDynamicPlateGroupRefs(g *SciGraph, expr string, vars map[string]float64, varUnits map[string]string) {
	if g == nil || !strings.Contains(expr, ".group_wells(") {
		return
	}
	matches := rePlateGroupWellsRef.FindAllStringSubmatch(expr, -1)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		pid := m[1]
		parts := strings.Split(m[2], ",")
		var groups []string
		for _, p := range parts {
			if tg := strings.TrimSpace(p); tg != "" {
				groups = append(groups, tg)
			}
		}
		if len(groups) == 0 {
			continue
		}
		if cnt, ok := g.ResolvePlateGroupWellsCount(pid, groups); ok {
			key := plateGroupWellsVarKey(pid, groups)
			vars[key] = float64(cnt)
			if varUnits != nil {
				varUnits[key] = "孔"
			}
		}
	}
}

var reCalcRefModule = regexp.MustCompile(`@calc\.([A-Za-z0-9_-]+)\.([A-Za-z0-9_]+)`)

func extractCalcRefModuleIDs(raw string) []string {
	matches := reCalcRefModule.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) >= 2 && m[1] != "" {
			out = append(out, m[1])
		}
	}
	return out
}

// topologicalOrderCalculators orders calculator module IDs via deterministic Kahn's algorithm.
// Any calculators participating in or blocked by a cycle are omitted from order and the exact
// closed cycle paths are returned in cycles (e.g. "calc_b -> calc_a -> calc_b").
func topologicalOrderCalculators(ids []string, deps map[string]map[string]bool) (order []string, cycles []string) {
	if len(ids) == 0 {
		return nil, nil
	}
	sortedIDs := append([]string(nil), ids...)
	sort.Strings(sortedIDs)

	inDegree := make(map[string]int, len(sortedIDs))
	adj := make(map[string][]string, len(sortedIDs))
	for _, u := range sortedIDs {
		inDegree[u] = len(deps[u])
		for v := range deps[u] {
			adj[v] = append(adj[v], u)
		}
	}
	for _, v := range sortedIDs {
		sort.Strings(adj[v])
	}

	var queue []string
	for _, id := range sortedIDs {
		if inDegree[id] == 0 {
			queue = append(queue, id)
		}
	}
	sort.Strings(queue)

	order = make([]string, 0, len(sortedIDs))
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

	if len(order) != len(sortedIDs) {
		cyc := findCalcCycle(sortedIDs, deps, inDegree)
		if len(cyc) > 0 {
			cycles = append(cycles, fmt.Sprintf("calculator dependency cycle detected: %s", strings.Join(cyc, " -> ")))
		}
	}
	return order, cycles
}

// findCalcCycle runs deterministic 3-color DFS over remaining Kahn nodes to extract an exact cycle path.
func findCalcCycle(sortedIDs []string, deps map[string]map[string]bool, inDegree map[string]int) []string {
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

func populateCalcOutputsDAG(doc *Document, g *SciGraph) {
	if doc == nil || g == nil {
		return
	}
	baseVars := map[string]float64{}
	baseUnits := map[string]string{}
	populatePlateVarsFromSciGraph(g, baseVars, baseUnits)

	// Flatten ALL modules including nested step@1.blocks[] so inline params & calculators participate in the DAG.
	flat, _ := flattenModules(doc.Modules)
	paramVars := map[string]float64{}
	paramUnits := map[string]string{}
	for _, m := range flat {
		if m.Kind == "param_table" {
			for _, rm := range mapSlice(m.Data["rows"]) {
				k := strings.TrimSpace(textValue(rm, "key"))
				if k == "" {
					continue
				}
				u := strings.TrimSpace(textValue(rm, "unit"))
				if n, ok := numericValue(rm["value"]); ok {
					baseVars[k] = n
					baseVars["param_"+k] = n
					paramVars[k] = n
					paramVars["param_"+k] = n
					if u != "" {
						baseUnits[k] = u
						baseUnits["param_"+k] = u
						paramUnits[k] = u
						paramUnits["param_"+k] = u
					}
				}
				if act, ok := numericValue(rm["actual"]); ok {
					baseVars[k] = act
					baseVars["param_"+k] = act
					paramVars[k] = act
					paramVars["param_"+k] = act
					if u != "" {
						baseUnits[k] = u
						baseUnits["param_"+k] = u
						paramUnits[k] = u
						paramUnits["param_"+k] = u
					}
				}
			}
		}
	}
	g.ParamVars = paramVars
	g.ParamUnits = paramUnits

	calcByID := map[string]Module{}
	idBySafe := map[string]string{}
	var calcIDs []string
	for _, m := range flat {
		if m.Kind != "calculator" || strings.TrimSpace(m.ID) == "" {
			continue
		}
		if len(mapSlice(m.Data["rows"])) == 0 {
			continue
		}
		if _, exists := calcByID[m.ID]; exists {
			continue
		}
		calcByID[m.ID] = m
		idBySafe[sanitizeCalcVar(m.ID)] = m.ID
		calcIDs = append(calcIDs, m.ID)
	}
	if len(calcIDs) == 0 {
		return
	}

	// Build exact dependency graph over @calc.<id>.<key> references.
	deps := make(map[string]map[string]bool, len(calcIDs))
	for _, id := range calcIDs {
		m := calcByID[id]
		set := map[string]bool{}
		for _, rm := range mapSlice(m.Data["rows"]) {
			for _, field := range []string{textValue(rm, "formula"), fmt.Sprintf("%v", rm["value"])} {
				for _, refID := range extractCalcRefModuleIDs(field) {
					if _, ok := calcByID[refID]; ok {
						set[refID] = true
					} else if canon, ok := idBySafe[sanitizeCalcVar(refID)]; ok {
						set[canon] = true
					}
				}
			}
		}
		deps[id] = set
	}

	order, cycles := topologicalOrderCalculators(calcIDs, deps)
	if len(cycles) > 0 {
		g.CalcCycleErrors = append(g.CalcCycleErrors, cycles...)
	}

	for _, id := range order {
		m := calcByID[id]
		rows := mapSlice(m.Data["rows"])
		if len(rows) == 0 {
			continue
		}
		localVars := make(map[string]float64, len(baseVars)+len(rows))
		for k, v := range baseVars {
			localVars[k] = v
		}
		title := firstNonEmpty(textValue(m.Data, "title"), m.ID)
		midSafe := sanitizeCalcVar(m.ID)
		for _, rm := range rows {
			k := strings.TrimSpace(textValue(rm, "key"))
			lbl := firstNonEmpty(textValue(rm, "label"), k)
			unit := textValue(rm, "unit")
			formula := strings.TrimSpace(textValue(rm, "formula"))
			var val float64
			var ok bool
			if formula == "" {
				valStr := strings.TrimSpace(fmt.Sprintf("%v", rm["value"]))
				if strings.HasPrefix(valStr, "@") {
					resolveDynamicPlateGroupRefs(g, valStr, localVars, baseUnits)
					exp := expandCalcFormulaRefs(valStr)
					if v, exists := localVars[exp]; exists {
						if fromU := baseUnits[exp]; fromU != "" && unit != "" {
							if conv, cOK, sameDim := ConvertScientificUnit(v, fromU, unit); cOK && sameDim {
								val, ok = conv, true
							}
						} else {
							val, ok = v, true
						}
					}
				}
				if !ok {
					val, ok = numericValue(rm["value"])
				}
			} else {
				resolveDynamicPlateGroupRefs(g, formula, localVars, baseUnits)
				if v, err := EvalFormula(expandCalcFormulaRefs(formula), localVars); err == nil {
					val, ok = v, true
				}
			}
			if ok && k != "" {
				localVars[k] = val
				varKey := "calc_" + midSafe + "_" + sanitizeCalcVar(k)
				baseVars[varKey] = val
				if unit != "" {
					baseUnits[varKey] = unit
				}
				g.CalcOutputs = append(g.CalcOutputs, SciCalcOutput{
					ModuleID:   m.ID,
					Title:      title,
					Key:        k,
					Label:      lbl,
					Amount:     round4(val),
					Unit:       unit,
					IsFormula:  formula != "",
					ByteOffset: m.Start,
				})
			}
		}
	}
}

// AnchorByID looks up a compiled time anchor (e.g. "t0") in the single-document SciGraph.
func (g *SciGraph) AnchorByID(id string) *SciAnchor {
	if g == nil {
		return nil
	}
	want := strings.TrimSpace(strings.TrimPrefix(id, "#"))
	for i := range g.Anchors {
		if strings.EqualFold(strings.TrimSpace(g.Anchors[i].ID), want) {
			cp := g.Anchors[i]
			return &cp
		}
	}
	return nil
}

// UpstreamCalcOutputs returns all evaluated formula outputs from calculators appearing
// strictly BEFORE beforeModuleID in the current document (preventing circular dependencies).
func (g *SciGraph) UpstreamCalcOutputs(beforeModuleID string) []SciCalcOutput {
	if g == nil || len(g.CalcOutputs) == 0 {
		return nil
	}
	limitOff := 1 << 30
	for _, mn := range g.Modules {
		if mn.ID == beforeModuleID {
			limitOff = mn.Start
			break
		}
	}
	var out []SciCalcOutput
	for _, co := range g.CalcOutputs {
		if co.ModuleID != beforeModuleID && co.ByteOffset < limitOff && co.IsFormula {
			out = append(out, co)
		}
	}
	return out
}

func compilePlateContainer(m Module) SciContainer {
	sc := SciContainer{
		ID:           m.ID,
		Title:        firstNonEmpty(textValue(m.Data, "title"), m.ID),
		Topology:     firstNonEmpty(textValue(m.Data, "topology"), "plate"),
		Format:       int(numOrZero(m.Data["format"])),
		Rows:         int(numOrZero(m.Data["rows"])),
		Columns:      int(numOrZero(m.Data["columns"])),
		BlankSet:     map[string]bool{},
		EdgePBSSet:   map[string]bool{},
		ExcludedSet:  map[string]bool{},
		SampleByWell: map[string]string{},
		GroupWells:   map[string][]string{},
		ByteOffset:   m.Start,
	}
	if m.Plate != nil {
		if strings.TrimSpace(m.Plate.Topology) != "" {
			sc.Topology = strings.TrimSpace(m.Plate.Topology)
		}
		if m.Plate.Rows > 0 {
			sc.Rows = m.Plate.Rows
		}
		if m.Plate.Columns > 0 {
			sc.Columns = m.Plate.Columns
		}
	}
	if sm, ok := m.Data["samples"].(map[string]any); ok {
		for w, sv := range sm {
			if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
				if s := strings.TrimSpace(fmt.Sprint(sv)); s != "" {
					sc.SampleByWell[uw] = s
				}
			}
		}
	}
	if m.Plate != nil {
		for w, s := range m.Plate.Samples {
			if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && strings.TrimSpace(s) != "" {
				sc.SampleByWell[uw] = strings.TrimSpace(s)
			}
		}
	}
	blankSet := sc.BlankSet
	edgePBSSet := sc.EdgePBSSet
	excludedSet := sc.ExcludedSet
	for _, w := range calcStringSlice(m.Data["excluded_wells"]) {
		if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
			excludedSet[uw] = true
		}
	}
	if m.Plate != nil {
		for _, w := range m.Plate.ExcludedWells {
			if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
				excludedSet[uw] = true
			}
		}
	}
	classifyRole := func(w, rv string) {
		uw := strings.ToUpper(strings.TrimSpace(w))
		if uw == "" {
			return
		}
		switch strings.ToLower(strings.TrimSpace(rv)) {
		case "blank":
			blankSet[uw] = true
		case "edge_pbs":
			edgePBSSet[uw] = true
		}
	}
	if rolesMap, ok := m.Data["roles"].(map[string]any); ok {
		for w, rv := range rolesMap {
			classifyRole(w, fmt.Sprint(rv))
		}
	}
	if m.Plate != nil {
		for w, rv := range m.Plate.Roles {
			classifyRole(w, rv)
		}
	}
	assignedSet := map[string]bool{}
	if m.Plate != nil {
		if sc.Format == 0 {
			sc.Format = m.Plate.Format
		}
		for gid, wells := range m.Plate.Groups {
			clean := make([]string, 0, len(wells))
			for _, w := range wells {
				uw := strings.ToUpper(strings.TrimSpace(w))
				if uw == "" {
					continue
				}
				clean = append(clean, uw)
				assignedSet[uw] = true
			}
			sc.GroupWells[gid] = clean
		}
	} else if gm, ok := m.Data["groups"].(map[string]any); ok {
		for gid, rawW := range gm {
			ws := calcStringSlice(rawW)
			clean := make([]string, 0, len(ws))
			for _, w := range ws {
				uw := strings.ToUpper(strings.TrimSpace(w))
				if uw == "" {
					continue
				}
				clean = append(clean, uw)
				assignedSet[uw] = true
			}
			sc.GroupWells[gid] = clean
		}
	}
	for w := range assignedSet {
		sc.TotalWells++
		if edgePBSSet[w] {
			sc.EdgePBSWells++
		} else if blankSet[w] {
			sc.BlankWells++
		} else if excludedSet[w] {
			sc.ExcludedWells++
		} else {
			sc.SampleWells++
		}
	}
	sc.Assigned = sc.TotalWells > 0
	return sc
}

func extractReagentFromCalculator(m Module) (SciReagent, bool) {
	title := textValue(m.Data, "title")
	reagName := ""
	if match := reKnownReagName.FindString(title); match != "" {
		reagName = match
	}
	rows := mapSlice(m.Data["rows"])
	if reagName == "" {
		for _, rm := range rows {
			if match := reKnownReagName.FindString(textValue(rm, "label")); match != "" {
				reagName = match
				break
			}
		}
	}
	if reagName == "" {
		return SciReagent{}, false
	}
	r := SciReagent{
		Name:           reagName,
		SourceModuleID: m.ID,
		ByteOffset:     m.Start,
	}
	for _, rm := range rows {
		if strings.TrimSpace(textValue(rm, "formula")) != "" {
			continue
		}
		k := strings.ToLower(textValue(rm, "key"))
		lbl := textValue(rm, "label")
		val, ok := numericValue(rm["value"])
		if !ok || val <= 0 {
			continue
		}
		u := textValue(rm, "unit")
		switch {
		case k == "c_1" || strings.Contains(lbl, "母液"):
			r.StockVal = val
			r.StockUnit = u
		case k == "c_2" || strings.Contains(lbl, "目标工作") || strings.Contains(lbl, "目标浓度"):
			if strings.Contains(strings.ToLower(u), "w/v") || strings.Contains(u, "%") {
				r.ConcWV = val
			} else {
				r.TargetVal = val
				r.TargetUnit = u
			}
		case k == "c_w" || k == "c_g" || strings.Contains(strings.ToLower(u), "w/v"):
			r.ConcWV = val
		case k == "mw" || strings.Contains(lbl, "分子量"):
			r.MW = val
		}
	}
	return r, true
}

// PrimaryPlate returns the first plate container in the document (if any).
func (g *SciGraph) PrimaryPlate() *SciContainer {
	if g == nil || len(g.Containers) == 0 {
		return nil
	}
	cp := g.Containers[0]
	return &cp
}

// SinglePlate returns the sole plate container ONLY when len(g.Containers) == 1.
// Returns nil for empty or multi-plate documents so callers never silently guess plate #0.
func (g *SciGraph) SinglePlate() *SciContainer {
	if g == nil || len(g.Containers) != 1 {
		return nil
	}
	cp := g.Containers[0]
	return &cp
}

// ContainerByID looks up a compiled container by module ID.
// When id is empty, it resolves ONLY if len(g.Containers) == 1 (never silently guessing plate #0).
func (g *SciGraph) ContainerByID(id string) *SciContainer {
	if g == nil || len(g.Containers) == 0 {
		return nil
	}
	if strings.TrimSpace(id) == "" {
		return g.SinglePlate()
	}
	for i := range g.Containers {
		if g.Containers[i].ID == id {
			cp := g.Containers[i]
			return &cp
		}
	}
	return nil
}

// ContextAt builds the dynamic upstream ScientificLineContext at byte offset in < 5 microseconds.
func (g *SciGraph) ContextAt(offset int) ScientificLineContext {
	ctx := ScientificLineContext{Offset: offset, Zone: ZoneStepBody}
	if g == nil || g.Source == "" {
		return ctx
	}
	src := g.Source
	if offset < 0 {
		offset = 0
	}
	if offset > len(src) {
		offset = len(src)
	}

	// 1. Check frontmatter bounds
	_, bodyStart, _ := ScanFrontmatter(src)
	if offset < bodyStart {
		ctx.Zone = ZoneMetadata
		return ctx
	}

	// 2. Locate exact line bounds & raw line text
	lnStart := strings.LastIndexByte(src[:offset], '\n') + 1
	lnEnd := len(src)
	if nl := strings.IndexByte(src[offset:], '\n'); nl >= 0 {
		lnEnd = offset + nl
	}
	rawLine := strings.TrimSpace(src[lnStart:lnEnd])

	// 3. Find enclosing chapter and enclosing step from Outline / StepTree
	var inStep *StepNode
	if g.Steps != nil {
		var findStep func(nodes []*StepNode)
		findStep = func(nodes []*StepNode) {
			for _, sn := range nodes {
				if sn == nil {
					continue
				}
				if offset >= sn.LineStart && offset < sn.ScopeEnd {
					inStep = sn
					findStep(sn.Children)
				}
			}
		}
		findStep(g.Steps.Roots)
	}
	for _, on := range g.Outline {
		if on == nil || on.LineStart > lnStart {
			continue
		}
		if !on.IsStep {
			ctx.ChapterTitle = on.Title
		}
	}
	if inStep != nil {
		ctx.StepTitle = inStep.Title
	}

	// 4. Deterministic structural zone classification (ZERO fragile keyword guessing!)
	switch {
	case rawLine == "" || strings.HasPrefix(rawLine, "```") || reThematicBreakLine.MatchString(rawLine):
		ctx.Zone = ZoneMetadata
	case strings.HasPrefix(rawLine, "#"):
		// Covers BOTH plain Markdown headings (# / ## / ###) AND step headings (#@ / ##@)!
		ctx.Zone = ZoneHeading
	case inStep == nil && strings.HasPrefix(rawLine, ">"):
		// Top-level summary blockquotes (e.g. `> **实验目标**：...`) are design metadata, not executable steps.
		ctx.Zone = ZoneMetadata
	case reMetaKeyBullet.MatchString(rawLine) || rePlainMetaKey.MatchString(rawLine):
		// Design metadata bullets like `- **研究体系**：...`, `- **单一自变量**：...`, `实验目的：...`
		// Exception: explicit container/plate layout summary bullet (`- **容器与复孔**：1 块 12 孔板...`)
		if reNLPlateFmt.MatchString(rawLine) && (strings.Contains(rawLine, "复孔") || strings.Contains(rawLine, "实验组")) {
			ctx.Zone = ZoneDesignPlan
		} else {
			ctx.Zone = ZoneMetadata
		}
	case inStep != nil:
		// An explicit orthogonal step (`#@` / `##@`) always owns its body as ZoneStepBody,
		// even if an earlier chapter heading like `## 实验材料` preceded the first `#@` step.
		ctx.Zone = ZoneStepBody
	case reMaterialsChap.MatchString(ctx.ChapterTitle):
		ctx.Zone = ZoneMaterials
	case reReviewChap.MatchString(ctx.ChapterTitle):
		ctx.Zone = ZoneReview
	case reDesignChap.MatchString(ctx.ChapterTitle):
		ctx.Zone = ZoneDesignPlan
	default:
		ctx.Zone = ZoneStepBody
	}

	// 5. Capture immediately preceding prose line within the same step/section (PrevLine)
	if lnStart > bodyStart {
		minStart := bodyStart
		if inStep != nil && inStep.LineEnd > minStart {
			minStart = inStep.LineEnd
		}
		if minStart < lnStart {
			prevChunk := src[minStart:lnStart]
			lines := strings.Split(strings.TrimRight(prevChunk, "\r\n"), "\n")
			inFence := false
			for i := len(lines) - 1; i >= 0; i-- {
				l := strings.TrimSpace(lines[i])
				if strings.HasPrefix(l, "```") {
					inFence = !inFence
					continue
				}
				if inFence || l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "![[") {
					continue
				}
				ctx.PrevLine = CleanNLSentence(l)
				break
			}
		}
	}

	// 6. Dynamically inherit ONLY upstream scientific facts (defined at or above offset!)
	for i := range g.Containers {
		if g.Containers[i].ByteOffset <= offset {
			cp := g.Containers[i]
			ctx.ActivePlate = &cp
		}
	}
	for _, grp := range g.Groups {
		if grp.ByteOffset <= offset {
			ctx.UpstreamGroups = append(ctx.UpstreamGroups, grp)
		}
	}
	for _, reag := range g.Reagents {
		if reag.ByteOffset < lnStart {
			ctx.UpstreamReagents = append(ctx.UpstreamReagents, reag)
		}
	}
	for _, anc := range g.Anchors {
		if anc.ByteOffset <= offset {
			ctx.UpstreamAnchors = append(ctx.UpstreamAnchors, anc)
		}
	}
	for _, m := range g.Modules {
		if m.Start > lnEnd && m.Start-lnEnd < 120 {
			ctx.NextModuleKind = m.Kind
			break
		}
	}
	return ctx
}

// CompactSummary serializes the upstream SciGraph into a < 150-token structured string
// suitable for optional cloud LLM / Jev copilot escalation (never dumped blindly into the 24M ONNX sensor).
func (g *SciGraph) CompactSummary(offset int) string {
	ctx := g.ContextAt(offset)
	var parts []string
	if ctx.ChapterTitle != "" {
		parts = append(parts, "章节="+ctx.ChapterTitle)
	}
	if ctx.StepTitle != "" {
		parts = append(parts, "步骤="+ctx.StepTitle)
	}
	if ctx.ActivePlate != nil {
		parts = append(parts, fmt.Sprintf("孔板=%s(%d孔,实验%d孔,空白%d孔)",
			ctx.ActivePlate.ID, ctx.ActivePlate.Format, ctx.ActivePlate.SampleWells, ctx.ActivePlate.BlankWells))
	}
	if len(ctx.UpstreamGroups) > 0 {
		names := make([]string, 0, len(ctx.UpstreamGroups))
		for _, grp := range ctx.UpstreamGroups {
			names = append(names, grp.Name)
		}
		parts = append(parts, "分组="+strings.Join(names, "/"))
	}
	if len(ctx.UpstreamReagents) > 0 {
		rs := make([]string, 0, len(ctx.UpstreamReagents))
		for _, r := range ctx.UpstreamReagents {
			if r.StockVal > 0 {
				rs = append(rs, fmt.Sprintf("%s(母液%s%s)", r.Name, formatNumber(r.StockVal), r.StockUnit))
			} else if r.ConcWV > 0 {
				rs = append(rs, fmt.Sprintf("%s(%s%%w/v)", r.Name, formatNumber(r.ConcWV)))
			}
		}
		if len(rs) > 0 {
			parts = append(parts, "试剂="+strings.Join(rs, ","))
		}
	}
	if len(ctx.UpstreamAnchors) > 0 {
		as := make([]string, 0, len(ctx.UpstreamAnchors))
		for _, a := range ctx.UpstreamAnchors {
			as = append(as, "#"+a.ID)
		}
		parts = append(parts, "锚点="+strings.Join(as, ","))
	}
	if ctx.PrevLine != "" {
		parts = append(parts, "上句="+ctx.PrevLine)
	}
	return strings.Join(parts, " | ")
}
