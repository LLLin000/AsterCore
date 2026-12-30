package asterdoc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type OperationTargetScope string

const (
	ScopeExplicitSelection         OperationTargetScope = "explicit_selection"
	ScopeCellSeededWells           OperationTargetScope = "cell_seeded_wells"
	ScopeAllOccupiedWells          OperationTargetScope = "all_occupied_wells"
	ScopeSpecificGroups            OperationTargetScope = "specific_groups"
	ScopeAssayTimepoint            OperationTargetScope = "assay_timepoint"
	ScopeExcludeNegativeControls   OperationTargetScope = "exclude_negative_controls"
	ScopeAllActiveRegions          OperationTargetScope = "all_active_regions"
)

type OperationTargetRef struct {
	ContainerID   string
	OperationID   string
	Scope         OperationTargetScope
	GroupIDs      []string
	ExplicitWells []string
	LayerFilter   map[string]string
	ExcludeRoles  []string
}

type PlateWellState struct {
	Well    string
	GroupID string
	Role    string // "treatment" | "control" | "blank" | "edge_pbs" | "negative_control" | "no_primary_control"
	Pinned  bool
	Layers  map[string]string
}

// PlateOperationDef declares an explicit scientific operation targeting a container.
type PlateOperationDef struct {
	OperationID   string
	ContainerID   string
	DefaultScope  OperationTargetScope
	SeededWells   []string
	ExcludedWells []string
	GroupIDs      []string
}

// PlateOperationContext binds containers and operations inside a single document.
type PlateOperationContext struct {
	Containers map[string][]PlateWellState
	Operations map[string]PlateOperationDef
}

func parseWell(w string) (row, col int, ok bool) {
	w = strings.ToUpper(strings.TrimSpace(w))
	if len(w) < 2 {
		return 0, 0, false
	}
	r := int(w[0] - 'A')
	if r < 0 || r > 25 {
		return 0, 0, false
	}
	c, err := strconv.Atoi(w[1:])
	if err != nil || c < 1 {
		return 0, 0, false
	}
	// canonical: no leading zeros
	if w[1:] != strconv.Itoa(c) {
		return 0, 0, false
	}
	return r, c, true
}

func parseSlotOrWell(w string) (isLinear bool, linearIdx, row, col int, ok bool) {
	w = strings.ToUpper(strings.TrimSpace(w))
	if w == "" {
		return false, 0, 0, 0, false
	}
	if r, c, wok := parseWell(w); wok {
		return false, 0, r, c, true
	}
	if idx, err := strconv.Atoi(w); err == nil && idx >= 1 && w == strconv.Itoa(idx) {
		return true, idx, 0, 0, true
	}
	return false, 0, 0, 0, false
}

func normWell(w string) string { return strings.ToUpper(strings.TrimSpace(w)) }

func sortWells(ws []string) {
	sort.Slice(ws, func(i, j int) bool {
		li, idxI, ri, ci, oi := parseSlotOrWell(ws[i])
		lj, idxJ, rj, cj, oj := parseSlotOrWell(ws[j])
		if oi && oj {
			if li && lj {
				return idxI < idxJ
			}
			if !li && !lj {
				if ri != rj {
					return ri < rj
				}
				return ci < cj
			}
		}
		return ws[i] < ws[j]
	})
}

func isNegativeOrEmptyRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "blank", "edge_pbs", "negative_control", "no_primary_control", "ntc":
		return true
	default:
		return false
	}
}

func wellMatchesFilters(s PlateWellState, ref OperationTargetRef) bool {
	if len(ref.ExcludeRoles) > 0 {
		r := strings.ToLower(strings.TrimSpace(s.Role))
		for _, ex := range ref.ExcludeRoles {
			if r == strings.ToLower(strings.TrimSpace(ex)) {
				return false
			}
		}
	}
	if len(ref.LayerFilter) > 0 {
		for k, want := range ref.LayerFilter {
			want = strings.TrimSpace(want)
			if want == "" {
				continue
			}
			got := ""
			if s.Layers != nil {
				got = strings.TrimSpace(s.Layers[k])
			}
			if got == "" {
				return false
			}
			// Support comma-separated multi-panel values (e.g. "COL1,OCN") in a staining region.
			matched := strings.EqualFold(got, want)
			if !matched && strings.Contains(got, ",") {
				for _, part := range strings.Split(got, ",") {
					if strings.EqualFold(strings.TrimSpace(part), want) {
						matched = true
						break
					}
				}
			}
			if !matched {
				return false
			}
		}
	}
	return true
}

func subtractWells(ws []string, excluded []string) []string {
	if len(excluded) == 0 {
		return ws
	}
	ex := map[string]bool{}
	for _, w := range excluded {
		if nw := normWell(w); nw != "" {
			ex[nw] = true
		}
	}
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		if !ex[normWell(w)] {
			out = append(out, w)
		}
	}
	return out
}

// ResolveOperationTargetInContext resolves an operation-scoped target against explicit
// container and operation registries rather than guessing solely from well roles.
func ResolveOperationTargetInContext(ctx PlateOperationContext, ref OperationTargetRef) ([]string, error) {
	var op PlateOperationDef
	hasOp := false
	if strings.TrimSpace(ref.OperationID) != "" {
		var ok bool
		op, ok = ctx.Operations[ref.OperationID]
		if !ok {
			return nil, fmt.Errorf("unknown operation %q", ref.OperationID)
		}
		hasOp = true
	}
	containerID := strings.TrimSpace(ref.ContainerID)
	if containerID == "" && hasOp {
		containerID = strings.TrimSpace(op.ContainerID)
	}
	if containerID == "" {
		return nil, fmt.Errorf("container id is required")
	}
	if hasOp && op.ContainerID != "" && ref.ContainerID != "" && op.ContainerID != ref.ContainerID {
		return nil, fmt.Errorf("operation %q targets container %q, not %q", ref.OperationID, op.ContainerID, ref.ContainerID)
	}
	wells, ok := ctx.Containers[containerID]
	if !ok {
		return nil, fmt.Errorf("unknown container %q", containerID)
	}
	effective := ref
	if effective.Scope == "" && hasOp {
		effective.Scope = op.DefaultScope
	}
	if len(effective.GroupIDs) == 0 && hasOp && len(op.GroupIDs) > 0 {
		effective.GroupIDs = append([]string(nil), op.GroupIDs...)
	}
	if effective.Scope == ScopeCellSeededWells && hasOp && len(op.SeededWells) > 0 {
		existing := map[string]PlateWellState{}
		for _, s := range wells {
			if w := normWell(s.Well); w != "" {
				existing[w] = s
			}
		}
		seen := map[string]bool{}
		var out []string
		for _, raw := range op.SeededWells {
			w := normWell(raw)
			if _, _, _, _, pok := parseSlotOrWell(w); !pok {
				return nil, fmt.Errorf("operation %q has invalid seeded well %q", ref.OperationID, raw)
			}
			st, exists := existing[w]
			if !exists {
				return nil, fmt.Errorf("operation %q seeded well %s not found in container %s", ref.OperationID, w, containerID)
			}
			role := strings.ToLower(strings.TrimSpace(st.Role))
			if role == "blank" || role == "edge_pbs" {
				return nil, fmt.Errorf("operation %q seeded well %s has non-cell role %q", ref.OperationID, w, st.Role)
			}
			if !wellMatchesFilters(st, effective) {
				continue
			}
			if !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
		sortWells(out)
		return subtractWells(out, op.ExcludedWells), nil
	}
	resolved, err := ResolveOperationTargetWells(wells, effective)
	if err != nil {
		return nil, err
	}
	if hasOp {
		resolved = subtractWells(resolved, op.ExcludedWells)
	}
	return resolved, nil
}

// ResolveOperationTargetWells resolves an operation-scoped target to wells or 1D slots.
func ResolveOperationTargetWells(wells []PlateWellState, ref OperationTargetRef) ([]string, error) {
	byWell := map[string]PlateWellState{}
	for _, s := range wells {
		if w := normWell(s.Well); w != "" {
			byWell[w] = s
		}
	}
	pick := func(keep func(PlateWellState) bool) []string {
		var out []string
		seen := map[string]bool{}
		for _, s := range wells {
			w := normWell(s.Well)
			if w == "" || seen[w] || !keep(s) || !wellMatchesFilters(s, ref) {
				continue
			}
			seen[w] = true
			out = append(out, w)
		}
		sortWells(out)
		return out
	}
	switch ref.Scope {
	case ScopeCellSeededWells:
		return pick(func(s PlateWellState) bool {
			role := strings.ToLower(strings.TrimSpace(s.Role))
			return role != "" && role != "blank" && role != "edge_pbs"
		}), nil
	case ScopeExcludeNegativeControls:
		return pick(func(s PlateWellState) bool {
			role := strings.ToLower(strings.TrimSpace(s.Role))
			if isNegativeOrEmptyRole(role) {
				return false
			}
			return role != "" || strings.TrimSpace(s.GroupID) != ""
		}), nil
	case ScopeAllOccupiedWells, ScopeAllActiveRegions:
		return pick(func(s PlateWellState) bool {
			role := strings.ToLower(strings.TrimSpace(s.Role))
			if role == "edge_pbs" || role == "blank" {
				if ref.Scope == ScopeAllOccupiedWells && role == "blank" {
					return true
				}
				return false
			}
			return role != "" || strings.TrimSpace(s.GroupID) != ""
		}), nil
	case ScopeSpecificGroups:
		if len(ref.GroupIDs) == 0 {
			return nil, fmt.Errorf("specific_groups scope requires at least one group id")
		}
		set := map[string]bool{}
		for _, g := range ref.GroupIDs {
			set[g] = true
		}
		return pick(func(s PlateWellState) bool {
			return strings.ToLower(strings.TrimSpace(s.Role)) != "edge_pbs" && set[s.GroupID]
		}), nil
	case ScopeExplicitSelection:
		if len(ref.ExplicitWells) == 0 {
			return nil, fmt.Errorf("explicit_selection scope requires at least one well")
		}
		seen := map[string]bool{}
		var out []string
		for _, raw := range ref.ExplicitWells {
			w := normWell(raw)
			if _, _, _, _, ok := parseSlotOrWell(w); !ok {
				return nil, fmt.Errorf("invalid well %q", raw)
			}
			st, ok := byWell[w]
			if !ok {
				return nil, fmt.Errorf("well %s does not exist in plate state", w)
			}
			if !wellMatchesFilters(st, ref) {
				continue
			}
			if !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
		sortWells(out)
		return out, nil
	case ScopeAssayTimepoint:
		return nil, fmt.Errorf("assay_timepoint scope requires a timepoint not present in OperationTargetRef")
	default:
		return nil, fmt.Errorf("unknown operation target scope %q", ref.Scope)
	}
}

type ProtectedPlateSpec struct {
	Format        int
	Groups        []PlateLayoutGroupSpec
	Direction     PlateLayoutDirection
	EdgeBlank     bool
	PinnedWells   []PlateWellState
	PreviousWells []PlateWellState
}

// WellMove records a well whose group or role changed between PreviousWells and the new layout.
type WellMove struct {
	Well      string
	FromGroup string
	ToGroup   string
	FromRole  string
	ToRole    string
}

type LayoutDiffPreview struct {
	HasConflict       bool
	PreservedPinned   []PlateWellState
	AutoAssigned      map[string][]string
	UnplacedByGroup   map[string]int
	OverPinnedByGroup map[string]int
	Added             []PlateWellState
	Removed           []PlateWellState
	Moved             []WellMove
	Preserved         []PlateWellState
	Summary           string
}

// ComputeProtectedPlateLayout fills only non-pinned usable wells for the remaining
// group quota (planned - already pinned in that group); pinned wells keep their
// exact coordinates, groups, and roles and are never double-allocated.
func ComputeProtectedPlateLayout(spec ProtectedPlateSpec) (PlateLayoutPlateResult, LayoutDiffPreview) {
	format := spec.Format
	geom, ok := geometryForPlate(format, "", 0, 0)
	if !ok {
		format = 96
		geom, ok = geometryForPlate(96, "", 0, 0)
		if !ok {
			geom, _ = geometryForPlate(12, "", 0, 0)
			format = 12
		}
	}
	dir := spec.Direction
	if dir != LayoutColMajor {
		dir = LayoutRowMajor
	}
	edgeSet := map[string]bool{}
	if spec.EdgeBlank {
		edgeSet = edgeBlankWellSet(geom)
	}
	usable := orderedUsableWells(geom, dir, edgeSet)

	preview := LayoutDiffPreview{
		AutoAssigned:      map[string][]string{},
		UnplacedByGroup:   map[string]int{},
		OverPinnedByGroup: map[string]int{},
	}
	res := PlateLayoutPlateResult{
		PlateIndex: 1,
		Format:     format,
		Rows:       geom.Rows,
		Cols:       geom.Columns,
		Groups:     map[string][]string{},
		Roles:      map[string]string{},
	}
	for w := range edgeSet {
		res.Roles[w] = "edge_pbs"
	}
	pinned := map[string]bool{}
	pinnedByGroup := map[string]int{}
	finalWells := map[string]PlateWellState{}
	var invalidPinned []string
	var duplicatePinned []string
	for _, p := range spec.PinnedWells {
		w := normWell(p.Well)
		r, c, pok := parseWell(w)
		if !pok || r >= geom.Rows || c > geom.Columns {
			invalidPinned = append(invalidPinned, p.Well)
			continue
		}
		if pinned[w] {
			duplicatePinned = append(duplicatePinned, w)
			continue
		}
		pinned[w] = true
		cp := p
		cp.Well = w
		cp.Pinned = true
		preview.PreservedPinned = append(preview.PreservedPinned, cp)
		finalWells[w] = cp
		if cp.GroupID != "" {
			pinnedByGroup[cp.GroupID]++
			res.Groups[cp.GroupID] = append(res.Groups[cp.GroupID], w)
		}
		if role := strings.TrimSpace(cp.Role); role != "" {
			res.Roles[w] = role
		}
	}
	// Remaining usable = usable minus pinned.
	var remaining []string
	for _, w := range usable {
		if !pinned[w] {
			remaining = append(remaining, w)
		}
	}
	cursor := 0
	for _, g := range spec.Groups {
		planned := g.Replicates
		if planned < 1 {
			planned = 1
		}
		already := pinnedByGroup[g.ID]
		if already > planned {
			preview.OverPinnedByGroup[g.ID] = already - planned
			preview.HasConflict = true
			continue
		}
		need := planned - already
		for i := 0; i < need; i++ {
			if cursor >= len(remaining) {
				preview.UnplacedByGroup[g.ID]++
				continue
			}
			w := remaining[cursor]
			cursor++
			res.Groups[g.ID] = append(res.Groups[g.ID], w)
			preview.AutoAssigned[g.ID] = append(preview.AutoAssigned[g.ID], w)
			if g.Role != "" {
				res.Roles[w] = g.Role
			}
			finalWells[w] = PlateWellState{
				Well:    w,
				GroupID: g.ID,
				Role:    g.Role,
				Pinned:  false,
			}
		}
	}
	// True before/after diff against PreviousWells (if supplied).
	prevMap := map[string]PlateWellState{}
	for _, pw := range spec.PreviousWells {
		w := normWell(pw.Well)
		if w == "" {
			continue
		}
		pw.Well = w
		prevMap[w] = pw
	}
	allWellKeys := make([]string, 0, len(finalWells)+len(prevMap))
	seenKey := map[string]bool{}
	for w := range finalWells {
		seenKey[w] = true
		allWellKeys = append(allWellKeys, w)
	}
	for w := range prevMap {
		if !seenKey[w] {
			seenKey[w] = true
			allWellKeys = append(allWellKeys, w)
		}
	}
	sortWells(allWellKeys)
	for _, w := range allWellKeys {
		cur, inCur := finalWells[w]
		prev, inPrev := prevMap[w]
		switch {
		case inCur && !inPrev:
			preview.Added = append(preview.Added, cur)
		case !inCur && inPrev:
			preview.Removed = append(preview.Removed, prev)
		case inCur && inPrev:
			if cur.GroupID != prev.GroupID || strings.TrimSpace(cur.Role) != strings.TrimSpace(prev.Role) {
				preview.Moved = append(preview.Moved, WellMove{
					Well:      w,
					FromGroup: prev.GroupID,
					ToGroup:   cur.GroupID,
					FromRole:  prev.Role,
					ToRole:    cur.Role,
				})
			} else {
				preview.Preserved = append(preview.Preserved, cur)
			}
		}
	}

	// Counts by final role/assignment.
	assigned := map[string]bool{}
	for _, ws := range res.Groups {
		for _, w := range ws {
			assigned[w] = true
		}
	}
	for w := range res.Roles {
		assigned[w] = true
	}
	for w := range assigned {
		if res.Roles[w] == "edge_pbs" {
			continue
		}
		if res.Roles[w] == "blank" {
			res.BlankWells++
		} else {
			res.SampleWells++
		}
	}
	if len(invalidPinned) > 0 || len(duplicatePinned) > 0 || len(preview.OverPinnedByGroup) > 0 {
		preview.HasConflict = true
	}
	unplacedTotal := 0
	for _, n := range preview.UnplacedByGroup {
		unplacedTotal += n
		preview.HasConflict = true
	}
	var b strings.Builder
	fmt.Fprintf(&b, "preserved %d pinned wells", len(preview.PreservedPinned))
	if len(invalidPinned) > 0 {
		fmt.Fprintf(&b, "; invalid pinned wells ignored: %s", strings.Join(invalidPinned, ","))
	}
	if len(duplicatePinned) > 0 {
		fmt.Fprintf(&b, "; duplicate pinned wells ignored: %s", strings.Join(duplicatePinned, ","))
	}
	if len(preview.OverPinnedByGroup) > 0 {
		keys := make([]string, 0, len(preview.OverPinnedByGroup))
		for k := range preview.OverPinnedByGroup {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprintf(&b, "; over-pinned groups:")
		for _, k := range keys {
			fmt.Fprintf(&b, " %s=+%d", k, preview.OverPinnedByGroup[k])
		}
	}
	if unplacedTotal > 0 {
		fmt.Fprintf(&b, "; %d planned wells unplaced (capacity exceeded), pinned wells untouched:", unplacedTotal)
		keys := make([]string, 0, len(preview.UnplacedByGroup))
		for k := range preview.UnplacedByGroup {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, " %s=%d", k, preview.UnplacedByGroup[k])
		}
	} else if !preview.HasConflict {
		fmt.Fprintf(&b, "; auto-assigned %d additional wells", cursor)
	}
	if len(spec.PreviousWells) > 0 {
		fmt.Fprintf(&b, " (diff: +%d -%d ~%d =%d)", len(preview.Added), len(preview.Removed), len(preview.Moved), len(preview.Preserved))
	}
	preview.Summary = b.String()
	return res, preview
}
