package asterdoc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type OperationTargetScope string

const (
	ScopeExplicitSelection OperationTargetScope = "explicit_selection"
	ScopeCellSeededWells   OperationTargetScope = "cell_seeded_wells"
	ScopeAllOccupiedWells  OperationTargetScope = "all_occupied_wells"
	ScopeSpecificGroups    OperationTargetScope = "specific_groups"
	ScopeAssayTimepoint    OperationTargetScope = "assay_timepoint"
)

type OperationTargetRef struct {
	ContainerID   string
	OperationID   string
	Scope         OperationTargetScope
	GroupIDs      []string
	ExplicitWells []string
}

type PlateWellState struct {
	Well    string
	GroupID string
	Role    string // "treatment" | "control" | "blank" | "edge_pbs"
	Pinned  bool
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

func normWell(w string) string { return strings.ToUpper(strings.TrimSpace(w)) }

func sortWells(ws []string) {
	sort.Slice(ws, func(i, j int) bool {
		ri, ci, oi := parseWell(ws[i])
		rj, cj, oj := parseWell(ws[j])
		if oi && oj {
			if ri != rj {
				return ri < rj
			}
			return ci < cj
		}
		return ws[i] < ws[j]
	})
}

// ResolveOperationTargetWells resolves an operation-scoped target to wells.
func ResolveOperationTargetWells(wells []PlateWellState, ref OperationTargetRef) ([]string, error) {
	existing := map[string]bool{}
	for _, s := range wells {
		if w := normWell(s.Well); w != "" {
			existing[w] = true
		}
	}
	pick := func(keep func(PlateWellState) bool) []string {
		var out []string
		seen := map[string]bool{}
		for _, s := range wells {
			w := normWell(s.Well)
			if w == "" || seen[w] || !keep(s) {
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
	case ScopeAllOccupiedWells:
		return pick(func(s PlateWellState) bool {
			switch strings.ToLower(strings.TrimSpace(s.Role)) {
			case "treatment", "control", "blank":
				return true
			}
			return false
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
			if _, _, ok := parseWell(w); !ok {
				return nil, fmt.Errorf("invalid well %q", raw)
			}
			if !existing[w] {
				return nil, fmt.Errorf("well %s does not exist in plate state", w)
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
	Format      int
	Groups      []PlateLayoutGroupSpec
	Direction   PlateLayoutDirection
	EdgeBlank   bool
	PinnedWells []PlateWellState
}

type LayoutDiffPreview struct {
	HasConflict     bool
	PreservedPinned []PlateWellState
	AutoAssigned    map[string][]string
	UnplacedByGroup map[string]int
	Summary         string
}

// ComputeProtectedPlateLayout fills only non-pinned usable wells; pinned wells
// keep their exact coordinates and are never overwritten.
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
		AutoAssigned:    map[string][]string{},
		UnplacedByGroup: map[string]int{},
	}
	res := PlateLayoutPlateResult{
		PlateIndex: 1,
		Format:     format,
		Rows:       geom.Rows,
		Cols:       geom.Columns,
		Groups:     map[string][]string{},
		Roles:      map[string]string{},
	}
	pinned := map[string]bool{}
	var invalidPinned []string
	for _, p := range spec.PinnedWells {
		w := normWell(p.Well)
		r, c, pok := parseWell(w)
		if !pok || r >= geom.Rows || c > geom.Columns {
			invalidPinned = append(invalidPinned, p.Well)
			continue
		}
		if pinned[w] {
			continue
		}
		pinned[w] = true
		cp := p
		cp.Well = w
		cp.Pinned = true
		preview.PreservedPinned = append(preview.PreservedPinned, cp)
		if cp.GroupID != "" {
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
		rep := g.Replicates
		if rep < 1 {
			rep = 1
		}
		for i := 0; i < rep; i++ {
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
		if res.Roles[w] == "blank" || res.Roles[w] == "edge_pbs" {
			res.BlankWells++
		} else {
			res.SampleWells++
		}
	}
	if len(invalidPinned) > 0 {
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
	if preview.HasConflict && unplacedTotal > 0 {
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
		fmt.Fprintf(&b, "; all %d group wells placed in %d auto-assigned wells", cursor, cursor)
	}
	preview.Summary = b.String()
	return res, preview
}
