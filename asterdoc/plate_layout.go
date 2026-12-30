package asterdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"sort"
	"strings"
)

// PlateLayoutDirection controls sequential well filling order matching wet-lab pipetting ergonomics.
type PlateLayoutDirection string

const (
	LayoutRowMajor PlateLayoutDirection = "row" // Sequential across rows (A1, A2, A3... — 12-channel / standard)
	LayoutColMajor PlateLayoutDirection = "col" // Sequential down columns (A1, B1, C1... — 8-channel pipette friendly)
)

// PlateLayoutGroupSpec describes one logical experimental group independent of physical coordinates.
// Semantic models / NL extractors emit ONLY this logical spec; the deterministic layout engine
// assigns exact physical coordinates with zero overlap or out-of-bounds hallucinations.
type PlateLayoutGroupSpec struct {
	ID         string
	Name       string
	Role       string // "treatment" | "control" | "blank"
	Replicates int
}

// PlateLayoutSpec is the input to the deterministic microplate layout engine.
type PlateLayoutSpec struct {
	Format       int
	Groups       []PlateLayoutGroupSpec
	Direction    PlateLayoutDirection // defaults to LayoutRowMajor
	EdgeBlank    bool                 // true only when explicitly requested by user/prose or right-click toggle
	BlankGroupID string               // optional group ID assigned to perimeter/edge blank wells
}

// PlateLayoutPlateResult holds one deterministically assigned physical plate.
type PlateLayoutPlateResult struct {
	PlateIndex   int
	Format       int
	Rows         int
	Cols         int
	Groups       map[string][]string
	Roles        map[string]string
	SampleWells  int
	BlankWells   int
	EdgePBSWells int
}

// PlateLayoutPlan holds the full layout output, transparently spilling into >=2 plates
// whenever total experimental wells exceed single-plate usable capacity (zero silent truncation!).
type PlateLayoutPlan struct {
	Plates         []PlateLayoutPlateResult
	UsablePerPlate int
	TotalSamples   int
	EdgeBlankUsed  bool
	Note           string
}

// edgeBlankWellSet returns the deterministic edge-evaporation guard wells for a plate geometry:
//   - Format >= 24 (rows >= 4 && cols >= 6): full outer perimeter ring (row A/last, col 1/last).
//   - Format == 12 (3x4): rightmost column (A4, B4, C4) so 9 inner wells remain usable (3x3).
//   - Format <= 6: no perimeter possible (returns empty map).
func edgeBlankWellSet(geom Geometry) map[string]bool {
	out := map[string]bool{}
	if geom.Rows >= 4 && geom.Columns >= 6 {
		for r := 0; r < geom.Rows; r++ {
			for col := 0; col < geom.Columns; col++ {
				if r == 0 || r == geom.Rows-1 || col == 0 || col == geom.Columns-1 {
					out[fmt.Sprintf("%s%d", rowLabel(r), col+1)] = true
				}
			}
		}
		return out
	}
	if geom.Rows == 3 && geom.Columns == 4 {
		// 12-well plate: right column (col 4) as standard PBS edge buffer -> 9 sample wells A1-C3
		for r := 0; r < geom.Rows; r++ {
			out[fmt.Sprintf("%s4", rowLabel(r))] = true
		}
	}
	return out
}

// orderedUsableWells returns all non-edge-blank well coordinates in strict sequential order
// (row-major or col-major — never randomized).
func orderedUsableWells(geom Geometry, dir PlateLayoutDirection, edgeBlankSet map[string]bool) []string {
	var wells []string
	if dir == LayoutColMajor {
		for col := 0; col < geom.Columns; col++ {
			for r := 0; r < geom.Rows; r++ {
				w := fmt.Sprintf("%s%d", rowLabel(r), col+1)
				if !edgeBlankSet[w] {
					wells = append(wells, w)
				}
			}
		}
		return wells
	}
	for r := 0; r < geom.Rows; r++ {
		for col := 0; col < geom.Columns; col++ {
			w := fmt.Sprintf("%s%d", rowLabel(r), col+1)
			if !edgeBlankSet[w] {
				wells = append(wells, w)
			}
		}
	}
	return wells
}

// ComputePlateLayout deterministically maps logical experimental groups onto 1 or more physical
// plates in sequential row-major or column-major order, honoring optional edge-blank protection
// and automatically spilling into additional plates if capacity is exceeded.
func ComputePlateLayout(spec PlateLayoutSpec) PlateLayoutPlan {
	format := spec.Format
	geom, ok := geometryForPlate(format, "", 0, 0)
	if !ok {
		format = 12
		geom, _ = geometryForPlate(12, "", 0, 0)
	}
	dir := spec.Direction
	if dir != LayoutColMajor {
		dir = LayoutRowMajor
	}

	// Separate experimental groups from any explicit blank group
	var sampleGroups []PlateLayoutGroupSpec
	blankGroupID := strings.TrimSpace(spec.BlankGroupID)
	explicitBlankReps := 0
	totalSampleNeed := 0
	for _, g := range spec.Groups {
		rep := g.Replicates
		if rep < 1 {
			rep = 1
		}
		if strings.EqualFold(g.Role, "blank") {
			if blankGroupID == "" {
				blankGroupID = g.ID
			}
			explicitBlankReps += rep
			continue
		}
		cp := g
		cp.Replicates = rep
		sampleGroups = append(sampleGroups, cp)
		totalSampleNeed += rep
	}

	edgeSet := map[string]bool{}
	edgeUsed := false
	note := ""
	if spec.EdgeBlank {
		cand := edgeBlankWellSet(geom)
		if len(cand) > 0 {
			edgeSet = cand
			edgeUsed = true
		} else {
			note = fmt.Sprintf("%d 孔板规格过小不支持外周留空，已自动紧凑排布", format)
		}
	}

	usableSeq := orderedUsableWells(geom, dir, edgeSet)
	if len(usableSeq) == 0 {
		edgeSet = map[string]bool{}
		edgeUsed = false
		usableSeq = orderedUsableWells(geom, dir, edgeSet)
	}

	// Build sorted list of edge blank wells for deterministic assignment
	var edgeBlankList []string
	for r := 0; r < geom.Rows; r++ {
		for col := 0; col < geom.Columns; col++ {
			w := fmt.Sprintf("%s%d", rowLabel(r), col+1)
			if edgeSet[w] {
				edgeBlankList = append(edgeBlankList, w)
			}
		}
	}

	// Pack groups sequentially; whenever a group would overflow remaining slots on the current plate,
	// open a fresh plate cleanly (multi-plate auto-spillover!).
	newPlate := func(idx int) PlateLayoutPlateResult {
		pr := PlateLayoutPlateResult{
			PlateIndex: idx,
			Format:     format,
			Rows:       geom.Rows,
			Cols:       geom.Columns,
			Groups:     map[string][]string{},
			Roles:      map[string]string{},
		}
		if edgeUsed && len(edgeBlankList) > 0 {
			for _, bw := range edgeBlankList {
				pr.Roles[bw] = "edge_pbs"
			}
			pr.EdgePBSWells = len(edgeBlankList)
			if blankGroupID != "" {
				pr.Groups[blankGroupID] = append([]string(nil), edgeBlankList...)
			}
		}
		return pr
	}

	var plates []PlateLayoutPlateResult
	cur := newPlate(1)
	cursor := 0

	// Try to keep each group's replicates contiguous on a single row/column when they fit nicely;
	// otherwise pack seamlessly into consecutive usable slots!
	for _, g := range sampleGroups {
		rem := g.Replicates
		for rem > 0 {
			if cursor >= len(usableSeq) {
				plates = append(plates, cur)
				cur = newPlate(len(plates) + 1)
				cursor = 0
			}
			// If group fits on one fresh line/col and remaining slots in current line/col aren't enough
			// (while plenty of total space remains on this plate), align cleanly to next row/col start!
			if !edgeUsed && rem <= geom.Columns && dir == LayoutRowMajor && cursor%geom.Columns != 0 {
				lineRem := geom.Columns - (cursor % geom.Columns)
				nextLineStart := cursor + lineRem
				if lineRem < rem && nextLineStart+rem <= len(usableSeq) && nextLineStart+totalRemainingAfter(sampleGroups, g.ID) <= len(usableSeq) {
					cursor = nextLineStart
				}
			} else if !edgeUsed && rem <= geom.Rows && dir == LayoutColMajor && cursor%geom.Rows != 0 {
				colRem := geom.Rows - (cursor % geom.Rows)
				nextColStart := cursor + colRem
				if colRem < rem && nextColStart+rem <= len(usableSeq) && nextColStart+totalRemainingAfter(sampleGroups, g.ID) <= len(usableSeq) {
					cursor = nextColStart
				}
			}
			take := rem
			if avail := len(usableSeq) - cursor; take > avail {
				take = avail
			}
			for i := 0; i < take; i++ {
				w := usableSeq[cursor]
				cursor++
				cur.Groups[g.ID] = append(cur.Groups[g.ID], w)
				cur.SampleWells++
			}
			rem -= take
		}
	}

	// If user requested explicit blank replicates WITHOUT full-perimeter edge guard, pack them cleanly at the tail
	if !edgeUsed && explicitBlankReps > 0 && blankGroupID != "" {
		rem := explicitBlankReps
		for rem > 0 {
			if cursor >= len(usableSeq) {
				plates = append(plates, cur)
				cur = newPlate(len(plates) + 1)
				cursor = 0
			}
			w := usableSeq[cursor]
			cursor++
			cur.Groups[blankGroupID] = append(cur.Groups[blankGroupID], w)
			cur.Roles[w] = "blank"
			cur.BlankWells++
			rem--
		}
	}

	plates = append(plates, cur)
	if len(plates) > 1 {
		note = fmt.Sprintf("总计 %d 实验孔超出单块 %d 孔板可用容量 (%d 孔)，已自动拆分为 %d 块板",
			totalSampleNeed, format, len(usableSeq), len(plates))
	}

	return PlateLayoutPlan{
		Plates:         plates,
		UsablePerPlate: len(usableSeq),
		TotalSamples:   totalSampleNeed,
		EdgeBlankUsed:  edgeUsed,
		Note:           note,
	}
}

func totalRemainingAfter(groups []PlateLayoutGroupSpec, curID string) int {
	sum := 0
	seen := false
	for _, g := range groups {
		if g.ID == curID {
			seen = true
		}
		if seen {
			sum += g.Replicates
		}
	}
	return sum
}

// PlateHasRecordedData checks whether plate p already carries experimental execution records
// (excluded wells, sample labels, well-linked data_table observations, or container_grid attachments).
// When true, automatic relayout MUST be blocked to prevent silently re-mapping historical data to wrong groups!
func PlateHasRecordedData(doc *Document, p *Plate) (bool, string) {
	if p == nil {
		return false, ""
	}
	if len(p.ExcludedWells) > 0 {
		return true, fmt.Sprintf("已标记 %d 个异常孔", len(p.ExcludedWells))
	}
	if len(p.Samples) > 0 {
		return true, fmt.Sprintf("已录入 %d 个孔位样本编号", len(p.Samples))
	}
	if doc == nil {
		return false, ""
	}
	flat, _ := flattenModules(doc.Modules)
	plateCount := 0
	for _, m := range flat {
		if m.Kind == "plate" {
			plateCount++
		}
	}
	for _, m := range flat {
		switch m.Kind {
		case "data_table":
			ref := strings.TrimSpace(firstNonEmpty(textValue(m.Data, "container_ref"), textValue(m.Data, "plate_id")))
			if ref != "" {
				if ref != p.ID {
					continue
				}
			} else if plateCount != 1 {
				continue
			}
			for _, rm := range mapSlice(m.Data["rows"]) {
				w := strings.TrimSpace(firstNonEmpty(textValue(rm, "well"), textValue(rm, "well_id")))
				if w != "" {
					return true, fmt.Sprintf("数据表「%s」已有按孔位记录的读数", firstNonEmpty(textValue(m.Data, "title"), m.ID))
				}
			}
		case "attachment":
			if textValue(m.Data, "container_ref") == p.ID {
				if items, ok := m.Data["items"].([]any); ok && len(items) > 0 {
					return true, fmt.Sprintf("采图网格「%s」已关联 %d 张照片", firstNonEmpty(textValue(m.Data, "title"), m.ID), len(items))
				}
			}
		}
	}
	return false, ""
}

// PlateShrinkImpact describes every out-of-bounds well that would be pruned when shrinking
// a plate to targetRows×targetCols (D-005F-2 / G-005F-6 data-loss guard).
// Pure outer-ring edge_pbs wells are tracked separately in EdgePBSWells and do not count as user data.
type PlateShrinkImpact struct {
	FromRows        int
	FromCols        int
	TargetRows      int
	TargetCols      int
	IsShrink        bool
	AffectedWells   []string
	AssignedWells   []string
	SampleWells     []string
	PinnedWells     []string
	ExcludedWells   []string
	DataWells       []string
	EdgePBSWells    []string
	HasRecordedData bool
	DataReasons     []string
	RangeSummary    string
	Summary         string
}

// RequiresConfirmation reports whether shrinking would prune any occupied, pinned, excluded,
// or recorded-data wells (requiring explicit user confirmation before pruning).
func (im PlateShrinkImpact) RequiresConfirmation() bool {
	return len(im.AffectedWells) > 0 || len(im.DataWells) > 0
}

func sortPlateWellsByCoord(ws []string) {
	sort.Slice(ws, func(i, j int) bool {
		r1, c1, ok1 := parseWell(ws[i])
		r2, c2, ok2 := parseWell(ws[j])
		if ok1 && ok2 {
			if r1 != r2 {
				return r1 < r2
			}
			return c1 < c2
		}
		return ws[i] < ws[j]
	})
}

func formatPlateWellRange(wells []string) string {
	if len(wells) == 0 {
		return ""
	}
	cp := append([]string(nil), wells...)
	sortPlateWellsByCoord(cp)
	if len(cp) == 1 {
		return cp[0]
	}
	return cp[0] + "–" + cp[len(cp)-1]
}

func isPureEdgePBSRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "edge_pbs", "pbs_barrier", "pbs":
		return true
	default:
		return false
	}
}

func sortedSetKeys(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sortPlateWellsByCoord(out)
	return out
}

func finalizePlateShrinkImpact(im *PlateShrinkImpact, assignedSet, sampleSet, pinnedSet, excludedSet, dataSet, edgePBSSet map[string]bool) {
	im.AssignedWells = sortedSetKeys(assignedSet)
	im.SampleWells = sortedSetKeys(sampleSet)
	im.PinnedWells = sortedSetKeys(pinnedSet)
	im.ExcludedWells = sortedSetKeys(excludedSet)
	im.DataWells = sortedSetKeys(dataSet)
	im.EdgePBSWells = sortedSetKeys(edgePBSSet)

	affectedSet := map[string]bool{}
	for _, s := range []map[string]bool{assignedSet, sampleSet, pinnedSet, excludedSet, dataSet} {
		for w := range s {
			affectedSet[w] = true
		}
	}
	im.AffectedWells = sortedSetKeys(affectedSet)
	im.RangeSummary = formatPlateWellRange(im.AffectedWells)
	if len(im.AffectedWells) == 0 {
		im.Summary = ""
		return
	}
	var cats []string
	if len(im.AssignedWells) > 0 {
		cats = append(cats, "分组")
	}
	if len(im.SampleWells) > 0 {
		cats = append(cats, "样本")
	}
	if len(im.PinnedWells) > 0 {
		cats = append(cats, "锁定")
	}
	if len(im.ExcludedWells) > 0 {
		cats = append(cats, "异常标记")
	}
	if len(im.DataWells) > 0 {
		cats = append(cats, "读数")
	}
	catText := "数据"
	if len(cats) > 0 {
		catText = strings.Join(cats, "/")
	}
	im.Summary = fmt.Sprintf("%s 共 %d 孔已有%s", im.RangeSummary, len(im.AffectedWells), catText)
}

// ComputePlateShrinkImpact inspects p against targetRows×targetCols and returns the exact
// out-of-bounds affected wells (assigned, sample, pinned, excluded) separately from pure edge_pbs wells.
func ComputePlateShrinkImpact(p *Plate, targetRows, targetCols int) PlateShrinkImpact {
	return ComputePlateShrinkImpactInDoc(nil, p, targetRows, targetCols)
}

// ComputePlateShrinkImpactInDoc extends ComputePlateShrinkImpact by also scanning doc for
// linked data_table readings and attachment items referencing out-of-bounds wells via PlateHasRecordedData semantics.
func ComputePlateShrinkImpactInDoc(doc *Document, p *Plate, targetRows, targetCols int) PlateShrinkImpact {
	im := PlateShrinkImpact{
		TargetRows: targetRows,
		TargetCols: targetCols,
	}
	if p == nil || targetRows <= 0 || targetCols <= 0 {
		return im
	}
	fromRows, fromCols := p.Rows, p.Columns
	if geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns); ok {
		fromRows, fromCols = geom.Rows, geom.Columns
	}
	im.FromRows = fromRows
	im.FromCols = fromCols
	im.IsShrink = targetRows < fromRows || targetCols < fromCols || (fromRows*fromCols > targetRows*targetCols)

	isOOB := func(raw string) (string, bool) {
		uw := normWell(raw)
		if uw == "" {
			return "", false
		}
		r, c, ok := parseWell(uw)
		if !ok {
			return "", false
		}
		if r >= 0 && r < targetRows && c >= 1 && c <= targetCols {
			return uw, false
		}
		return uw, true
	}

	assignedSet := map[string]bool{}
	sampleSet := map[string]bool{}
	pinnedSet := map[string]bool{}
	excludedSet := map[string]bool{}
	dataSet := map[string]bool{}
	edgePBSSet := map[string]bool{}

	for gid, list := range p.Groups {
		isEdgeGroup := isPureEdgePBSRole(gid)
		for _, raw := range list {
			uw, oob := isOOB(raw)
			if !oob {
				continue
			}
			role := p.Roles[uw]
			if isEdgeGroup || isPureEdgePBSRole(role) {
				edgePBSSet[uw] = true
				continue
			}
			assignedSet[uw] = true
		}
	}
	for raw, rv := range p.Roles {
		uw, oob := isOOB(raw)
		if !oob || strings.TrimSpace(rv) == "" {
			continue
		}
		if isPureEdgePBSRole(rv) || (strings.EqualFold(strings.TrimSpace(rv), "blank") && strings.EqualFold(strings.TrimSpace(p.Samples[uw]), "PBS")) {
			edgePBSSet[uw] = true
			continue
		}
		assignedSet[uw] = true
	}
	for raw, sid := range p.Samples {
		uw, oob := isOOB(raw)
		if !oob || strings.TrimSpace(sid) == "" {
			continue
		}
		if isPureEdgePBSRole(p.Roles[uw]) && strings.EqualFold(strings.TrimSpace(sid), "PBS") {
			edgePBSSet[uw] = true
			continue
		}
		sampleSet[uw] = true
	}
	for dim, fm := range p.Factors {
		for raw, val := range fm {
			uw, oob := isOOB(raw)
			if !oob || strings.TrimSpace(val) == "" {
				continue
			}
			if (strings.EqualFold(dim, "barrier") || dim == "防蒸发") && strings.EqualFold(strings.TrimSpace(val), "PBS") {
				edgePBSSet[uw] = true
				continue
			}
			assignedSet[uw] = true
		}
	}
	for lName, lm := range p.Layers {
		for raw, val := range lm {
			uw, oob := isOOB(raw)
			if !oob || strings.TrimSpace(val) == "" {
				continue
			}
			if (strings.EqualFold(lName, "barrier") || lName == "防蒸发") && strings.EqualFold(strings.TrimSpace(val), "PBS") {
				edgePBSSet[uw] = true
				continue
			}
			assignedSet[uw] = true
		}
	}
	for raw := range p.EffectivePinnedWellSet() {
		if uw, oob := isOOB(raw); oob {
			pinnedSet[uw] = true
		}
	}
	for _, raw := range p.ExcludedWells {
		if uw, oob := isOOB(raw); oob {
			excludedSet[uw] = true
		}
	}

	if hasRec, reason := PlateHasRecordedData(doc, p); hasRec {
		im.HasRecordedData = true
		if reason != "" {
			im.DataReasons = append(im.DataReasons, reason)
		}
	}
	if doc != nil {
		flat, _ := flattenModules(doc.Modules)
		plateCount := 0
		for _, m := range flat {
			if m.Kind == "plate" {
				plateCount++
			}
		}
		for _, m := range flat {
			switch m.Kind {
			case "data_table":
				ref := strings.TrimSpace(firstNonEmpty(textValue(m.Data, "container_ref"), textValue(m.Data, "plate_id")))
				if ref != "" {
					if ref != p.ID {
						continue
					}
				} else if plateCount != 1 {
					continue
				}
				foundOOB := false
				for _, rm := range mapSlice(m.Data["rows"]) {
					rawW := strings.TrimSpace(firstNonEmpty(textValue(rm, "well"), textValue(rm, "well_id")))
					if uw, oob := isOOB(rawW); oob {
						dataSet[uw] = true
						foundOOB = true
					}
				}
				if foundOOB {
					r := fmt.Sprintf("数据表「%s」在越界孔位已有读数", firstNonEmpty(textValue(m.Data, "title"), m.ID))
					im.DataReasons = append(im.DataReasons, r)
				}
			case "attachment":
				if textValue(m.Data, "container_ref") == p.ID {
					foundOOB := false
					for _, rm := range mapSlice(m.Data["items"]) {
						rawW := strings.TrimSpace(firstNonEmpty(textValue(rm, "well"), textValue(rm, "well_id"), textValue(rm, "coord")))
						if uw, oob := isOOB(rawW); oob {
							dataSet[uw] = true
							foundOOB = true
						}
					}
					if foundOOB {
						r := fmt.Sprintf("采图网格「%s」在越界孔位已关联照片", firstNonEmpty(textValue(m.Data, "title"), m.ID))
						im.DataReasons = append(im.DataReasons, r)
					}
				}
			}
		}
	}

	// Remove pure edge_pbs markers that also carry real user data.
	for w := range edgePBSSet {
		if assignedSet[w] || sampleSet[w] || pinnedSet[w] || excludedSet[w] || dataSet[w] {
			delete(edgePBSSet, w)
		}
	}

	finalizePlateShrinkImpact(&im, assignedSet, sampleSet, pinnedSet, excludedSet, dataSet, edgePBSSet)
	return im
}

// PlateToCoreWellStates converts a Plate into PlateWellState slices
// preserving each well's group, role, and pinned lock state (including Stratum-2 pinned overrides).
func PlateToCoreWellStates(p *Plate) []PlateWellState {
	if p == nil {
		return nil
	}
	pinned := p.EffectivePinnedWellSet()
	byWell := map[string]PlateWellState{}
	for w, gid := range p.WellGroups() {
		uw := strings.ToUpper(strings.TrimSpace(w))
		if uw == "" {
			continue
		}
		roleVal := strings.ToLower(strings.TrimSpace(p.Roles[uw]))
		switch roleVal {
		case "", "sample":
			roleVal = "treatment"
		case "vehicle":
			roleVal = "control"
		}
		byWell[uw] = PlateWellState{
			Well:    uw,
			GroupID: gid,
			Role:    roleVal,
			Pinned:  pinned[uw],
		}
	}
	for w, rv := range p.Roles {
		uw := strings.ToUpper(strings.TrimSpace(w))
		if uw == "" {
			continue
		}
		cur := byWell[uw]
		cur.Well = uw
		if cur.Role == "" {
			cur.Role = rv
		}
		cur.Pinned = cur.Pinned || pinned[uw]
		byWell[uw] = cur
	}
	for uw := range pinned {
		cur, ok := byWell[uw]
		if !ok {
			cur = PlateWellState{Well: uw, Pinned: true}
		} else {
			cur.Pinned = true
		}
		byWell[uw] = cur
	}
	attachLayerMap := func(src map[string]map[string]string) {
		for layerName, lm := range src {
			for w, val := range lm {
				uw := strings.ToUpper(strings.TrimSpace(w))
				if uw == "" {
					continue
				}
				cur, exists := byWell[uw]
				if !exists {
					continue
				}
				if cur.Layers == nil {
					cur.Layers = map[string]string{}
				}
				if _, has := cur.Layers[layerName]; !has {
					cur.Layers[layerName] = val
				}
				byWell[uw] = cur
			}
		}
	}
	attachLayerMap(p.Layers)
	attachLayerMap(p.Factors)
	keys := make([]string, 0, len(byWell))
	for k := range byWell {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]PlateWellState, 0, len(keys))
	for _, k := range keys {
		out = append(out, byWell[k])
	}
	return out
}

// CoreRolesToLocalPlateRoles maps protected layout role names back to plate@1 role enums,
// preserving existing custom role assignments on untouched wells.
func CoreRolesToLocalPlateRoles(coreRoles, prevRoles map[string]string) map[string]string {
	out := map[string]string{}
	for w, r := range coreRoles {
		uw := strings.ToUpper(strings.TrimSpace(w))
		if uw == "" {
			continue
		}
		if prev := strings.TrimSpace(prevRoles[uw]); prev != "" {
			out[uw] = prev
			continue
		}
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "blank":
			out[uw] = "blank"
		case "edge_pbs":
			out[uw] = "edge_pbs"
		case "control", "vehicle":
			out[uw] = "vehicle"
		case "positive_control", "negative_control", "standard", "ntc", "sample":
			out[uw] = strings.ToLower(strings.TrimSpace(r))
		case "treatment":
			out[uw] = "sample"
		}
	}
	return out
}

func coreRolesToLocalPlateRoles(coreRoles, prevRoles map[string]string) map[string]string {
	return CoreRolesToLocalPlateRoles(coreRoles, prevRoles)
}

// RelayoutExistingPlate deterministically re-arranges an existing plate@1's groups in row-major
// or col-major order with optional edge-blank protection while strictly keeping pinned wells untouched
// and avoiding double-allocation of already pinned group wells.
func RelayoutExistingPlate(doc *Document, p *Plate, dir PlateLayoutDirection, edgeBlank bool) (groups map[string][]string, roles map[string]string, overflow int, err error) {
	if p == nil {
		return nil, nil, 0, fmt.Errorf("未找到孔板")
	}
	if hasRec, reason := PlateHasRecordedData(doc, p); hasRec {
		return nil, nil, 0, fmt.Errorf("无法自动重排：%s，为避免历史数据归组错乱已锁定孔位；请先清空记录或新建孔板", reason)
	}
	geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	if !ok {
		return nil, nil, 0, fmt.Errorf("不支持的孔板规格 %d", p.Format)
	}

	// Preserve deterministic group ordering (prefer group_table order, fallback to alphabetical)
	var groupOrder []string
	seen := map[string]bool{}
	if doc != nil {
		for _, g := range doc.GroupList() {
			if len(p.Groups[g.ID]) > 0 && !seen[g.ID] {
				groupOrder = append(groupOrder, g.ID)
				seen[g.ID] = true
			}
		}
	}
	var rest []string
	for gid := range p.Groups {
		if !seen[gid] {
			rest = append(rest, gid)
		}
	}
	sort.Strings(rest)
	groupOrder = append(groupOrder, rest...)

	var specs []PlateLayoutGroupSpec
	blankGroupID := ""
	totalSample := 0
	for _, gid := range groupOrder {
		ws := p.Groups[gid]
		if len(ws) == 0 {
			continue
		}
		allBlank := true
		for _, w := range ws {
			r := strings.ToLower(strings.TrimSpace(p.Roles[strings.ToUpper(w)]))
			if r != "blank" && r != "edge_pbs" {
				allBlank = false
				break
			}
		}
		if allBlank {
			blankGroupID = gid
			specs = append(specs, PlateLayoutGroupSpec{ID: gid, Name: gid, Role: "blank", Replicates: len(ws)})
		} else {
			totalSample += len(ws)
			specs = append(specs, PlateLayoutGroupSpec{ID: gid, Name: gid, Role: "treatment", Replicates: len(ws)})
		}
	}

	if edgeBlank {
		edgeSet := edgeBlankWellSet(geom)
		usable := geom.Rows*geom.Columns - len(edgeSet)
		if len(edgeSet) == 0 {
			return nil, nil, 0, fmt.Errorf("%d 孔板规格不支持外周留空", p.Format)
		}
		if totalSample > usable {
			return nil, nil, totalSample - usable, fmt.Errorf("外周留空后仅剩 %d 可用孔，当前实验组需 %d 孔（超出 %d 孔）", usable, totalSample, totalSample-usable)
		}
	}

	if len(p.EffectivePinnedWellSet()) > 0 {
		var pins []PlateWellState
		for _, ws := range PlateToCoreWellStates(p) {
			if ws.Pinned {
				pins = append(pins, ws)
			}
		}
		cRes, diff := ComputeProtectedPlateLayout(ProtectedPlateSpec{
			Format:        p.Format,
			Groups:        specs,
			Direction:     dir,
			EdgeBlank:     edgeBlank,
			PinnedWells:   pins,
			PreviousWells: PlateToCoreWellStates(p),
		})
		if diff.HasConflict && len(diff.UnplacedByGroup) > 0 {
			unplaced := 0
			for _, n := range diff.UnplacedByGroup {
				unplaced += n
			}
			return nil, nil, unplaced, fmt.Errorf("锁定孔位保护排版冲突：%s", diff.Summary)
		}
		return cRes.Groups, coreRolesToLocalPlateRoles(cRes.Roles, p.Roles), 0, nil
	}

	plan := ComputePlateLayout(PlateLayoutSpec{
		Format:       p.Format,
		Groups:       specs,
		Direction:    dir,
		EdgeBlank:    edgeBlank,
		BlankGroupID: blankGroupID,
	})
	if len(plan.Plates) == 0 {
		return nil, nil, 0, fmt.Errorf("排版结果为空")
	}
	return plan.Plates[0].Groups, plan.Plates[0].Roles, 0, nil
}

// PreservePinnedAndAssignSampleIDs preserves custom samples/replicates on pinned wells
// untouched while assigning non-colliding sample & replicate numbers to remaining wells.
func PreservePinnedAndAssignSampleIDs(p *Plate, docGroups []GroupInfo, resGroups map[string][]string) (map[string]string, map[string]int) {
	samples := map[string]string{}
	replicates := map[string]int{}
	if p == nil {
		return samples, replicates
	}
	pinnedSet := p.EffectivePinnedWellSet()
	techByGroup := map[string]int{}
	for _, g := range docGroups {
		t := g.TechnicalRepeats
		if t <= 0 {
			t = 3
		}
		techByGroup[g.ID] = t
	}
	pinnedCounts := map[string]map[string]int{}
	usedReps := map[string]map[string]map[int]bool{}
	pinnedUnitOrder := map[string][]string{}
	for gid, ws := range resGroups {
		pinnedCounts[gid] = map[string]int{}
		usedReps[gid] = map[string]map[int]bool{}
		for _, rawW := range ws {
			w := strings.ToUpper(strings.TrimSpace(rawW))
			if !pinnedSet[w] {
				continue
			}
			sid := strings.TrimSpace(p.Samples[w])
			if sid != "" {
				samples[w] = sid
			}
			rep := p.Replicates[w]
			if rep > 0 {
				replicates[w] = rep
				if sid != "" && sid != gid {
					if usedReps[gid][sid] == nil {
						usedReps[gid][sid] = map[int]bool{}
					}
					usedReps[gid][sid][rep] = true
				}
			}
			if sid != "" && sid != gid {
				if pinnedCounts[gid][sid] == 0 {
					pinnedUnitOrder[gid] = append(pinnedUnitOrder[gid], sid)
				}
				pinnedCounts[gid][sid]++
			}
		}
	}
	lowestUnusedRep := func(gid, sid string) int {
		for r := 1; ; r++ {
			if !usedReps[gid][sid][r] {
				return r
			}
		}
	}
	for gid, ws := range resGroups {
		tech := techByGroup[gid]
		if tech <= 0 {
			tech = 3
		}
		var queue []string
		for _, rawW := range ws {
			w := strings.ToUpper(strings.TrimSpace(rawW))
			if w == "" || pinnedSet[w] {
				continue
			}
			queue = append(queue, w)
		}
		claimed := map[string]bool{}
		for _, sid := range pinnedUnitOrder[gid] {
			claimed[sid] = true
		}
		for _, sid := range pinnedUnitOrder[gid] {
			for pinnedCounts[gid][sid] < tech && len(queue) > 0 {
				w := queue[0]
				queue = queue[1:]
				rep := lowestUnusedRep(gid, sid)
				if usedReps[gid][sid] == nil {
					usedReps[gid][sid] = map[int]bool{}
				}
				usedReps[gid][sid][rep] = true
				samples[w] = sid
				replicates[w] = rep
				pinnedCounts[gid][sid]++
			}
		}
		for len(queue) > 0 {
			bioIdx := 1
			var cand string
			for {
				cand = fmt.Sprintf("%s-%d", gid, bioIdx)
				if !claimed[cand] {
					break
				}
				bioIdx++
			}
			claimed[cand] = true
			for k := 0; k < tech && len(queue) > 0; k++ {
				w := queue[0]
				queue = queue[1:]
				rep := lowestUnusedRep(gid, cand)
				if usedReps[gid][cand] == nil {
					usedReps[gid][cand] = map[int]bool{}
				}
				usedReps[gid][cand][rep] = true
				samples[w] = cand
				replicates[w] = rep
				pinnedCounts[gid][cand]++
			}
		}
	}
	return samples, replicates
}

// RelayoutExistingPlateWithDiff computes a protected relayout patch together with an
// authoritative LayoutDiffPreview while strictly preserving pinned wells' samples, replicates, and roles.
func RelayoutExistingPlateWithDiff(doc *Document, p *Plate, dir PlateLayoutDirection, edgeBlank bool) (map[string]any, *LayoutDiffPreview, error) {
	if p == nil {
		return nil, nil, fmt.Errorf("未找到孔板")
	}
	if hasRec, reason := PlateHasRecordedData(doc, p); hasRec {
		return nil, nil, fmt.Errorf("无法自动重排：%s，为避免历史数据归组错乱已锁定孔位；请先清空记录或新建孔板", reason)
	}
	geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	if !ok {
		return nil, nil, fmt.Errorf("不支持的孔板规格 %d", p.Format)
	}
	var groupOrder []string
	seen := map[string]bool{}
	if doc != nil {
		for _, g := range doc.GroupList() {
			if len(p.Groups[g.ID]) > 0 && !seen[g.ID] {
				groupOrder = append(groupOrder, g.ID)
				seen[g.ID] = true
			}
		}
	}
	var rest []string
	for gid := range p.Groups {
		if !seen[gid] {
			rest = append(rest, gid)
		}
	}
	sort.Strings(rest)
	groupOrder = append(groupOrder, rest...)

	var coreGroups []PlateLayoutGroupSpec
	totalSample := 0
	for _, gid := range groupOrder {
		ws := p.Groups[gid]
		if len(ws) == 0 {
			continue
		}
		allBlank := true
		for _, w := range ws {
			r := strings.ToLower(strings.TrimSpace(p.Roles[strings.ToUpper(w)]))
			if r != "blank" && r != "edge_pbs" {
				allBlank = false
				break
			}
		}
		role := "treatment"
		if allBlank {
			role = "blank"
		} else {
			totalSample += len(ws)
		}
		coreGroups = append(coreGroups, PlateLayoutGroupSpec{
			ID: gid, Name: gid, Role: role, Replicates: len(ws),
		})
	}
	if edgeBlank {
		edgeSet := edgeBlankWellSet(geom)
		usable := geom.Rows*geom.Columns - len(edgeSet)
		if len(edgeSet) == 0 {
			return nil, nil, fmt.Errorf("%d 孔板规格不支持外周留空", p.Format)
		}
		if totalSample > usable {
			return nil, nil, fmt.Errorf("外周留空后仅剩 %d 可用孔，当前实验组需 %d 孔（超出 %d 孔）", usable, totalSample, totalSample-usable)
		}
	}
	var pins []PlateWellState
	for _, ws := range PlateToCoreWellStates(p) {
		if ws.Pinned {
			pins = append(pins, ws)
		}
	}
	cRes, diff := ComputeProtectedPlateLayout(ProtectedPlateSpec{
		Format:        p.Format,
		Groups:        coreGroups,
		Direction:     dir,
		EdgeBlank:     edgeBlank,
		PinnedWells:   pins,
		PreviousWells: PlateToCoreWellStates(p),
	})
	var docGroups []GroupInfo
	if doc != nil {
		docGroups = doc.GroupList()
	}
	samples, replicates := PreservePinnedAndAssignSampleIDs(p, docGroups, cRes.Groups)
	pinnedList := normalizeWellList(p.PinnedWells)
	patch := map[string]any{
		"groups":       cRes.Groups,
		"roles":        coreRolesToLocalPlateRoles(cRes.Roles, p.Roles),
		"pinned_wells": pinnedList,
		"samples":      samples,
		"replicates":   replicates,
	}
	return patch, &diff, nil
}

// SourceSHA256Hex returns the canonical SHA-256 hex digest of an AsterML document source string.
func SourceSHA256Hex(src string) string {
	sum := sha256.Sum256([]byte(src))
	return hex.EncodeToString(sum[:])
}

// ApplyStagedPlateLayoutPatch verifies that doc has not diverged since the LayoutDiffPreview
// was computed and applies patch to plateID; returns an explicit error on stale previews.
func ApplyStagedPlateLayoutPatch(doc *Document, plateID, expectedSourceHash string, patch map[string]any) (string, error) {
	if doc == nil {
		return "", fmt.Errorf("文档不可用，无法应用排布")
	}
	if strings.TrimSpace(expectedSourceHash) != "" && SourceSHA256Hex(doc.Source) != expectedSourceHash {
		return "", fmt.Errorf("文档已变更，原排布预览已过期，请重新预览后确认")
	}
	return doc.UpdateModule(plateID, patch)
}

// RandomizePlateLayout deterministically permutes unpinned experimental sample wells on a cloned Plate
// using the explicit seed and strategy:
//   - "crd": complete randomization across all movable sample wells.
//   - "rcbd_row": randomized complete block design blocked by plate row (balances groups across rows).
//   - "rcbd_col": randomized complete block design blocked by plate column (balances groups across columns).
//
// Strictly preserves all p.EffectivePinnedWellSet() wells, all "edge_pbs" wells, all "blank" wells,
// and all excluded wells in place. Reassigns Groups, Roles, Samples, Replicates (and Factors/Layers)
// consistently with every moved well.
func RandomizePlateLayout(p *Plate, seed int64, strategy string) (*Plate, error) {
	if p == nil {
		return nil, fmt.Errorf("未找到孔板")
	}
	strat := strings.ToLower(strings.TrimSpace(strategy))
	if strat == "" {
		strat = "crd"
	}
	switch strat {
	case "crd", "rcbd_row", "rcbd_col":
	default:
		return nil, fmt.Errorf("不支持的随机化策略 %q（仅支持 crd / rcbd_row / rcbd_col）", strategy)
	}

	// Deep-clone Plate so input is never mutated.
	out := &Plate{
		Kind:          p.Kind,
		ID:            p.ID,
		Schema:        p.Schema,
		Title:         p.Title,
		Format:        p.Format,
		Topology:      p.Topology,
		Rows:          p.Rows,
		Columns:       p.Columns,
		Assay:         p.Assay,
		Timepoint:     p.Timepoint,
		SampleLinkage: p.SampleLinkage,
		Groups:        map[string][]string{},
		ExcludedWells: append([]string(nil), p.ExcludedWells...),
		PinnedWells:   append([]string(nil), p.PinnedWells...),
		FillOps:       append([]FillOp(nil), p.FillOps...),
		Overrides:     append([]CellOverride(nil), p.Overrides...),
	}
	if p.CacheMeta != nil {
		cm := *p.CacheMeta
		out.CacheMeta = &cm
	}
	if p.Samples != nil {
		out.Samples = make(map[string]string, len(p.Samples))
		for k, v := range p.Samples {
			out.Samples[normWell(k)] = v
		}
	}
	if p.Replicates != nil {
		out.Replicates = make(map[string]int, len(p.Replicates))
		for k, v := range p.Replicates {
			out.Replicates[normWell(k)] = v
		}
	}
	if p.Roles != nil {
		out.Roles = make(map[string]string, len(p.Roles))
		for k, v := range p.Roles {
			out.Roles[normWell(k)] = v
		}
	}
	if p.Factors != nil {
		out.Factors = make(map[string]map[string]string, len(p.Factors))
		for fk, m := range p.Factors {
			cp := make(map[string]string, len(m))
			for w, v := range m {
				cp[normWell(w)] = v
			}
			out.Factors[fk] = cp
		}
	}
	if p.Layers != nil {
		out.Layers = make(map[string]map[string]string, len(p.Layers))
		for lk, m := range p.Layers {
			cp := make(map[string]string, len(m))
			for w, v := range m {
				cp[normWell(w)] = v
			}
			out.Layers[lk] = cp
		}
	}

	pinnedSet := p.EffectivePinnedWellSet()
	excludedSet := map[string]bool{}
	for _, w := range p.ExcludedWells {
		if uw := normWell(w); uw != "" {
			excludedSet[uw] = true
		}
	}
	isLocked := func(uw string) bool {
		if pinnedSet[uw] || excludedSet[uw] {
			return true
		}
		if out.Roles != nil {
			r := strings.ToLower(strings.TrimSpace(out.Roles[uw]))
			if r == "edge_pbs" || r == "blank" {
				return true
			}
		}
		return false
	}

	type wellPayload struct {
		groupID   string
		role      string
		hasRole   bool
		sample    string
		hasSample bool
		replicate int
		hasRep    bool
		factors   map[string]string
		layers    map[string]string
	}

	capturePayload := func(uw, gid string) wellPayload {
		pl := wellPayload{groupID: gid}
		if out.Roles != nil {
			if rv, ok := out.Roles[uw]; ok {
				pl.role, pl.hasRole = rv, true
			}
		}
		if out.Samples != nil {
			if sv, ok := out.Samples[uw]; ok {
				pl.sample, pl.hasSample = sv, true
			}
		}
		if out.Replicates != nil {
			if rep, ok := out.Replicates[uw]; ok {
				pl.replicate, pl.hasRep = rep, true
			}
		}
		for fk, m := range out.Factors {
			if v, ok := m[uw]; ok {
				if pl.factors == nil {
					pl.factors = map[string]string{}
				}
				pl.factors[fk] = v
			}
		}
		for lk, m := range out.Layers {
			if v, ok := m[uw]; ok {
				if pl.layers == nil {
					pl.layers = map[string]string{}
				}
				pl.layers[lk] = v
			}
		}
		return pl
	}

	sortWells := func(ws []string) {
		sort.Slice(ws, func(i, j int) bool {
			r1, c1, ok1 := parseWell(ws[i])
			r2, c2, ok2 := parseWell(ws[j])
			if ok1 && ok2 {
				if r1 != r2 {
					return r1 < r2
				}
				return c1 < c2
			}
			return ws[i] < ws[j]
		})
	}

	// Partition wells into locked vs movable in deterministic order.
	groupIDs := make([]string, 0, len(p.Groups))
	for gid := range p.Groups {
		groupIDs = append(groupIDs, gid)
	}
	sort.Strings(groupIDs)

	seenWell := map[string]bool{}
	var movableWells []string
	movableByWell := map[string]wellPayload{}
	for _, gid := range groupIDs {
		for _, rawW := range p.Groups[gid] {
			uw := normWell(rawW)
			if uw == "" || seenWell[uw] {
				continue
			}
			seenWell[uw] = true
			if isLocked(uw) {
				out.Groups[gid] = append(out.Groups[gid], uw)
				continue
			}
			movableWells = append(movableWells, uw)
			movableByWell[uw] = capturePayload(uw, gid)
		}
	}

	if len(movableWells) <= 1 {
		for _, gid := range groupIDs {
			if len(out.Groups[gid]) > 0 {
				sortWells(out.Groups[gid])
			} else if len(p.Groups[gid]) > 0 {
				out.Groups[gid] = nil
			}
		}
		return out, nil
	}

	sortWells(movableWells)
	rng := rand.New(rand.NewSource(seed))
	assigned := make(map[string]wellPayload, len(movableWells))

	switch strat {
	case "crd":
		payloads := make([]wellPayload, len(movableWells))
		for i, uw := range movableWells {
			payloads[i] = movableByWell[uw]
		}
		rng.Shuffle(len(payloads), func(i, j int) {
			payloads[i], payloads[j] = payloads[j], payloads[i]
		})
		for i, uw := range movableWells {
			assigned[uw] = payloads[i]
		}
	case "rcbd_row", "rcbd_col":
		blockMap := map[int][]string{}
		var blockKeys []int
		for _, uw := range movableWells {
			r, c, ok := parseWell(uw)
			bk := 0
			if ok {
				if strat == "rcbd_row" {
					bk = r
				} else {
					bk = c
				}
			}
			if _, exists := blockMap[bk]; !exists {
				blockKeys = append(blockKeys, bk)
			}
			blockMap[bk] = append(blockMap[bk], uw)
		}
		sort.Ints(blockKeys)

		// Group movable payloads deterministically by groupID and shuffle within each group.
		byGroup := map[string][]wellPayload{}
		var activeGroups []string
		for _, uw := range movableWells {
			pl := movableByWell[uw]
			if _, exists := byGroup[pl.groupID]; !exists {
				activeGroups = append(activeGroups, pl.groupID)
			}
			byGroup[pl.groupID] = append(byGroup[pl.groupID], pl)
		}
		sort.Strings(activeGroups)

		nBlocks := len(blockKeys)
		blockLoads := make([][]wellPayload, nBlocks)
		blockGroupCount := make([]map[string]int, nBlocks)
		for bi := 0; bi < nBlocks; bi++ {
			blockGroupCount[bi] = map[string]int{}
		}

		// Deal each group's payloads evenly across blocks with remaining capacity (true RCBD balance).
		for _, gid := range activeGroups {
			plist := byGroup[gid]
			rng.Shuffle(len(plist), func(i, j int) {
				plist[i], plist[j] = plist[j], plist[i]
			})
			for _, pl := range plist {
				bestIdx := -1
				for bi := 0; bi < nBlocks; bi++ {
					capB := len(blockMap[blockKeys[bi]])
					if len(blockLoads[bi]) >= capB {
						continue
					}
					if bestIdx == -1 {
						bestIdx = bi
						continue
					}
					gcCur := blockGroupCount[bi][gid]
					gcBest := blockGroupCount[bestIdx][gid]
					if gcCur < gcBest || (gcCur == gcBest && len(blockLoads[bi]) < len(blockLoads[bestIdx])) {
						bestIdx = bi
					}
				}
				blockLoads[bestIdx] = append(blockLoads[bestIdx], pl)
				blockGroupCount[bestIdx][gid]++
			}
		}

		// Shuffle payload positions within each block.
		for bi, bk := range blockKeys {
			wells := blockMap[bk]
			loads := blockLoads[bi]
			rng.Shuffle(len(loads), func(i, j int) {
				loads[i], loads[j] = loads[j], loads[i]
			})
			for i, uw := range wells {
				assigned[uw] = loads[i]
			}
		}
	}

	// Clear old movable well metadata before writing permuted payloads.
	for _, uw := range movableWells {
		delete(out.Roles, uw)
		delete(out.Samples, uw)
		delete(out.Replicates, uw)
		for _, m := range out.Factors {
			delete(m, uw)
		}
		for _, m := range out.Layers {
			delete(m, uw)
		}
	}

	for _, uw := range movableWells {
		pl := assigned[uw]
		out.Groups[pl.groupID] = append(out.Groups[pl.groupID], uw)
		if pl.hasRole {
			if out.Roles == nil {
				out.Roles = map[string]string{}
			}
			out.Roles[uw] = pl.role
		}
		if pl.hasSample {
			if out.Samples == nil {
				out.Samples = map[string]string{}
			}
			out.Samples[uw] = pl.sample
		}
		if pl.hasRep {
			if out.Replicates == nil {
				out.Replicates = map[string]int{}
			}
			out.Replicates[uw] = pl.replicate
		}
		for fk, v := range pl.factors {
			if out.Factors == nil {
				out.Factors = map[string]map[string]string{}
			}
			if out.Factors[fk] == nil {
				out.Factors[fk] = map[string]string{}
			}
			out.Factors[fk][uw] = v
		}
		for lk, v := range pl.layers {
			if out.Layers == nil {
				out.Layers = map[string]map[string]string{}
			}
			if out.Layers[lk] == nil {
				out.Layers[lk] = map[string]string{}
			}
			out.Layers[lk][uw] = v
		}
	}

	for gid := range out.Groups {
		sortWells(out.Groups[gid])
	}
	return out, nil
}
