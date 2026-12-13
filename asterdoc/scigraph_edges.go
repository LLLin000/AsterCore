package asterdoc

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// SciEdgeKind classifies the 4 semantic tiers of relationships in SciGraph.
// See docs/research/2026-12-07-scientific-manuscript-presentation.md §4.2:
// "同源不等于同组" (shared experimental condition != same physical sample/well).
type SciEdgeKind string

const (
	// EdgeExactObjectRef binds an artifact, image, or readout to a specific physical
	// object or container+well (e.g. `![[clsm_04.png]]{@plate:B2}`).
	// This is the ONLY edge kind that propagates outlier exclusion by default.
	EdgeExactObjectRef SciEdgeKind = "exact_object_ref"

	// EdgeSampleLineage tracks physical sample provenance: aliquoting from the same
	// sample_id tube or `repeat_of` experiment/module lineage.
	// Does NOT silently propagate outlier exclusion across aliquots.
	EdgeSampleLineage SciEdgeKind = "sample_lineage"

	// EdgeSharedCondition connects wells, containers, or modules that share the same
	// experimental group_id (e.g. CV 96-well plate + CLSM glass-bottom dish in HAMA).
	// Strictly visual Hover/Focus highlight only; NEVER propagates exclusion across containers.
	EdgeSharedCondition SciEdgeKind = "shared_condition"

	// EdgeCalcDependency tracks parameter -> calculator -> plate/step ForecastAt
	// quantitative and temporal dependencies.
	EdgeCalcDependency SciEdgeKind = "calc_dependency"
)

// SciEdge represents a typed relationship edge in the document's Scientific Graph.
type SciEdge struct {
	Kind                SciEdgeKind `json:"kind"`
	FromID              string      `json:"fromId"`
	ToID                string      `json:"toId"`
	ContainerID         string      `json:"containerId,omitempty"`
	WellID              string      `json:"wellId,omitempty"`
	GroupID             string      `json:"groupId,omitempty"`
	Label               string      `json:"label,omitempty"`
	PropagatesExclusion bool        `json:"propagatesExclusion"`
}

var (
	reEdgeCalcRef      = regexp.MustCompile(`@calc\.([A-Za-z0-9_-]+)\.([A-Za-z0-9_]+)`)
	reEdgeParamRef     = regexp.MustCompile(`@param\.([A-Za-z0-9_]+)`)
	reEdgePlateSpecRef = regexp.MustCompile(`@plate\.([A-Za-z0-9_-]+)\.(sample_wells|wells|blank_wells)`)
	reEdgePlateGenRef  = regexp.MustCompile(`@plate\.(all_sample_wells|sample_wells|wells|blank_wells)`)
)

// BuildSciEdges deterministically extracts all 4 tiers of SciGraph edges from doc and g.
// If g is nil and doc is non-nil, BuildSciGraph(doc) is compiled automatically.
func BuildSciEdges(doc *Document, g *SciGraph) []SciEdge {
	if doc == nil && g == nil {
		return nil
	}
	if g == nil {
		g = BuildSciGraph(doc)
	}

	var edges []SciEdge
	seen := map[string]bool{}
	addEdge := func(e SciEdge) {
		e.FromID = strings.TrimSpace(e.FromID)
		e.ToID = strings.TrimSpace(e.ToID)
		if e.FromID == "" || e.ToID == "" {
			return
		}
		if e.Kind != EdgeExactObjectRef {
			// Enforce scientific red line: non-exact edges never auto-propagate exclusion.
			e.PropagatesExclusion = false
		}
		key := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%t",
			e.Kind, e.FromID, e.ToID, e.ContainerID, e.WellID, e.GroupID, e.Label, e.PropagatesExclusion)
		if seen[key] {
			return
		}
		seen[key] = true
		edges = append(edges, e)
	}

	var flat []Module
	if doc != nil {
		flat, _ = flattenModules(doc.Modules)
	}

	groupNames := map[string]string{}
	for _, grp := range g.Groups {
		if grp.ID != "" {
			groupNames[grp.ID] = firstNonEmpty(grp.Name, grp.ID)
		}
	}

	// 1. EdgeExactObjectRef (and inline group refs -> EdgeSharedCondition) from ResolveRelations.
	if doc != nil {
		for _, rr := range ResolveRelations(doc) {
			srcID := firstNonEmpty(rr.Asset, rr.ModuleID)
			if srcID == "" {
				continue
			}
			for _, tc := range rr.Contexts {
				if !tc.Valid {
					continue
				}
				switch tc.ObjectKind {
				case "group":
					addEdge(SciEdge{
						Kind:                EdgeSharedCondition,
						FromID:              srcID,
						ToID:                tc.ObjectID,
						GroupID:             tc.ObjectID,
						Label:               firstNonEmpty(tc.GroupName, rr.Role),
						PropagatesExclusion: false,
					})
				case "plate_well":
					well := strings.ToUpper(strings.TrimSpace(tc.SubTarget))
					toID := tc.ObjectID
					if well != "" {
						toID = tc.ObjectID + ":" + well
					}
					addEdge(SciEdge{
						Kind:                EdgeExactObjectRef,
						FromID:              srcID,
						ToID:                toID,
						ContainerID:         tc.ObjectID,
						WellID:              well,
						GroupID:             tc.GroupID,
						Label:               rr.Role,
						PropagatesExclusion: true,
					})
				default:
					cid := ""
					if tc.ObjectKind == "plate" {
						cid = tc.ObjectID
					}
					addEdge(SciEdge{
						Kind:                EdgeExactObjectRef,
						FromID:              srcID,
						ToID:                tc.ObjectID,
						ContainerID:         cid,
						GroupID:             tc.GroupID,
						Label:               rr.Role,
						PropagatesExclusion: true,
					})
				}
			}
		}

		// Structured figure/data_table module container_ref / group_ref bindings.
		for _, m := range flat {
			if m.Kind != "figure" && m.Kind != "data_table" {
				continue
			}
			if cref := strings.TrimSpace(textValue(m.Data, "container_ref")); cref != "" {
				well := strings.ToUpper(strings.TrimSpace(textValue(m.Data, "well_id")))
				toID := cref
				if well != "" {
					toID = cref + ":" + well
				}
				addEdge(SciEdge{
					Kind:                EdgeExactObjectRef,
					FromID:              m.ID,
					ToID:                toID,
					ContainerID:         cref,
					WellID:              well,
					Label:               m.Kind,
					PropagatesExclusion: true,
				})
			}
			if gref := firstNonEmpty(textValue(m.Data, "group_ref"), textValue(m.Data, "group_id")); gref != "" {
				addEdge(SciEdge{
					Kind:                EdgeSharedCondition,
					FromID:              m.ID,
					ToID:                gref,
					GroupID:             gref,
					Label:               firstNonEmpty(groupNames[gref], m.Kind),
					PropagatesExclusion: false,
				})
			}
		}
	}

	// 2. EdgeSampleLineage: frontmatter repeat_of, module lineage, and shared SampleID across wells.
	if doc != nil {
		if fm, _, hasFM := ScanFrontmatter(doc.Source); hasFM && strings.TrimSpace(fm.RepeatOf) != "" {
			docID := firstNonEmpty(strings.TrimSpace(fm.ID), "document")
			addEdge(SciEdge{
				Kind:                EdgeSampleLineage,
				FromID:              docID,
				ToID:                strings.TrimSpace(fm.RepeatOf),
				Label:               "repeat_of",
				PropagatesExclusion: false,
			})
		}
		for _, m := range flat {
			if ref := firstNonEmpty(
				textValue(m.Data, "repeat_of"),
				textValue(m.Data, "source_sample"),
				textValue(m.Data, "aliquot_of"),
			); ref != "" {
				addEdge(SciEdge{
					Kind:                EdgeSampleLineage,
					FromID:              m.ID,
					ToID:                ref,
					Label:               "sample_lineage",
					PropagatesExclusion: false,
				})
			}
		}
	}

	unitsBySample := map[string][]SciUnit{}
	for _, u := range g.Units {
		sid := strings.TrimSpace(u.SampleID)
		if sid == "" {
			continue
		}
		uKey := u.PlateID + ":" + strings.ToUpper(strings.TrimSpace(u.WellID))
		addEdge(SciEdge{
			Kind:                EdgeSampleLineage,
			FromID:              uKey,
			ToID:                sid,
			ContainerID:         u.PlateID,
			WellID:              strings.ToUpper(strings.TrimSpace(u.WellID)),
			GroupID:             u.GroupID,
			Label:               "sample:" + sid,
			PropagatesExclusion: false,
		})
		unitsBySample[sid] = append(unitsBySample[sid], u)
	}
	sampleIDs := make([]string, 0, len(unitsBySample))
	for sid := range unitsBySample {
		sampleIDs = append(sampleIDs, sid)
	}
	sort.Strings(sampleIDs)
	for _, sid := range sampleIDs {
		us := unitsBySample[sid]
		if len(us) < 2 {
			continue
		}
		sort.Slice(us, func(i, j int) bool {
			return us[i].PlateID+":"+us[i].WellID < us[j].PlateID+":"+us[j].WellID
		})
		for i := 0; i < len(us); i++ {
			for j := i + 1; j < len(us); j++ {
				u1, u2 := us[i], us[j]
				addEdge(SciEdge{
					Kind:                EdgeSampleLineage,
					FromID:              u1.PlateID + ":" + strings.ToUpper(u1.WellID),
					ToID:                u2.PlateID + ":" + strings.ToUpper(u2.WellID),
					ContainerID:         u2.PlateID,
					WellID:              strings.ToUpper(u2.WellID),
					GroupID:             u1.GroupID,
					Label:               "sample_lineage:" + sid,
					PropagatesExclusion: false,
				})
			}
		}
	}

	// 3. EdgeSharedCondition: well -> group_id and cross-container shared group_id.
	for _, u := range g.Units {
		if u.GroupID == "" {
			continue
		}
		well := strings.ToUpper(strings.TrimSpace(u.WellID))
		addEdge(SciEdge{
			Kind:                EdgeSharedCondition,
			FromID:              u.PlateID + ":" + well,
			ToID:                u.GroupID,
			ContainerID:         u.PlateID,
			WellID:              well,
			GroupID:             u.GroupID,
			Label:               firstNonEmpty(u.GroupName, groupNames[u.GroupID], u.GroupID),
			PropagatesExclusion: false,
		})
	}

	type containerGroupWells struct {
		containerID string
		wells       []string
	}
	byGroupContainers := map[string][]containerGroupWells{}
	sortedContainers := make([]SciContainer, len(g.Containers))
	copy(sortedContainers, g.Containers)
	sort.Slice(sortedContainers, func(i, j int) bool {
		return sortedContainers[i].ID < sortedContainers[j].ID
	})
	for _, c := range sortedContainers {
		gids := make([]string, 0, len(c.GroupWells))
		for gid := range c.GroupWells {
			gids = append(gids, gid)
		}
		sort.Strings(gids)
		for _, gid := range gids {
			ws := append([]string(nil), c.GroupWells[gid]...)
			sort.Strings(ws)
			if len(ws) > 0 {
				byGroupContainers[gid] = append(byGroupContainers[gid], containerGroupWells{
					containerID: c.ID,
					wells:       ws,
				})
			}
		}
	}
	sharedGids := make([]string, 0, len(byGroupContainers))
	for gid := range byGroupContainers {
		sharedGids = append(sharedGids, gid)
	}
	sort.Strings(sharedGids)
	for _, gid := range sharedGids {
		entries := byGroupContainers[gid]
		if len(entries) < 2 {
			continue
		}
		lbl := firstNonEmpty(groupNames[gid], gid)
		for i := 0; i < len(entries); i++ {
			for j := i + 1; j < len(entries); j++ {
				c1, c2 := entries[i], entries[j]
				addEdge(SciEdge{
					Kind:                EdgeSharedCondition,
					FromID:              c1.containerID,
					ToID:                c2.containerID,
					ContainerID:         c2.containerID,
					GroupID:             gid,
					Label:               lbl,
					PropagatesExclusion: false,
				})
				for _, w1 := range c1.wells {
					for _, w2 := range c2.wells {
						addEdge(SciEdge{
							Kind:                EdgeSharedCondition,
							FromID:              c1.containerID + ":" + strings.ToUpper(w1),
							ToID:                c2.containerID + ":" + strings.ToUpper(w2),
							ContainerID:         c2.containerID,
							WellID:              strings.ToUpper(w2),
							GroupID:             gid,
							Label:               lbl,
							PropagatesExclusion: false,
						})
					}
				}
			}
		}
	}

	// 4. EdgeCalcDependency: param_table -> calculator -> calculator, @plate.* -> calculator,
	// and step/timer anchor -> ForecastAt dependencies.
	paramModByKey := map[string]string{}
	for _, m := range flat {
		if m.Kind != "param_table" {
			continue
		}
		for _, rm := range mapSlice(m.Data["rows"]) {
			if k := strings.TrimSpace(textValue(rm, "key")); k != "" {
				paramModByKey[k] = m.ID
			}
		}
	}

	for _, m := range flat {
		if m.Kind != "calculator" {
			continue
		}
		for _, rm := range mapSlice(m.Data["rows"]) {
			exprs := []string{
				textValue(rm, "formula"),
				strings.TrimSpace(fmt.Sprint(rm["value"])),
			}
			for _, expr := range exprs {
				if expr == "" || expr == "<nil>" {
					continue
				}
				for _, match := range reEdgeCalcRef.FindAllStringSubmatch(expr, -1) {
					addEdge(SciEdge{
						Kind:                EdgeCalcDependency,
						FromID:              match[1],
						ToID:                m.ID,
						Label:               match[0],
						PropagatesExclusion: false,
					})
				}
				for _, match := range reEdgeParamRef.FindAllStringSubmatch(expr, -1) {
					srcID := paramModByKey[match[1]]
					if srcID == "" {
						srcID = "param:" + match[1]
					}
					addEdge(SciEdge{
						Kind:                EdgeCalcDependency,
						FromID:              srcID,
						ToID:                m.ID,
						Label:               match[0],
						PropagatesExclusion: false,
					})
				}
				for _, match := range reEdgePlateSpecRef.FindAllStringSubmatch(expr, -1) {
					addEdge(SciEdge{
						Kind:                EdgeCalcDependency,
						FromID:              match[1],
						ToID:                m.ID,
						ContainerID:         match[1],
						Label:               match[0],
						PropagatesExclusion: false,
					})
				}
				cleaned := reEdgePlateSpecRef.ReplaceAllString(expr, "")
				for _, match := range reEdgePlateGenRef.FindAllStringSubmatch(cleaned, -1) {
					if match[1] == "all_sample_wells" {
						for _, c := range sortedContainers {
							addEdge(SciEdge{
								Kind:                EdgeCalcDependency,
								FromID:              c.ID,
								ToID:                m.ID,
								ContainerID:         c.ID,
								Label:               match[0],
								PropagatesExclusion: false,
							})
						}
					} else if p := g.PrimaryPlate(); p != nil {
						addEdge(SciEdge{
							Kind:                EdgeCalcDependency,
							FromID:              p.ID,
							ToID:                m.ID,
							ContainerID:         p.ID,
							Label:               match[0],
							PropagatesExclusion: false,
						})
					}
				}
			}
		}
	}

	// Anchor / ForecastAt temporal dependencies from StepTree and timer modules.
	anchorOwner := map[string]string{}
	if g.Steps != nil {
		var walkStepAnchors func(nodes []*StepNode)
		walkStepAnchors = func(nodes []*StepNode) {
			for _, sn := range nodes {
				if sn == nil {
					continue
				}
				if sn.Anchor != "" && anchorOwner[sn.Anchor] == "" {
					anchorOwner[sn.Anchor] = sn.ID
				}
				walkStepAnchors(sn.Children)
			}
		}
		walkStepAnchors(g.Steps.Roots)
	}
	for _, m := range flat {
		if m.Kind == "timer" {
			if anc := strings.TrimSpace(strings.TrimPrefix(textValue(m.Data, "anchor"), "#")); anc != "" {
				src := firstNonEmpty(anchorOwner[anc], "anchor:"+anc)
				if src != m.ID {
					addEdge(SciEdge{
						Kind:                EdgeCalcDependency,
						FromID:              src,
						ToID:                m.ID,
						Label:               "anchor:" + anc,
						PropagatesExclusion: false,
					})
				}
			}
		}
		if m.Kind == "step" {
			if after := strings.TrimSpace(strings.TrimPrefix(firstNonEmpty(textValue(m.Data, "after"), textValue(m.Data, "dep_anchor")), "#")); after != "" {
				src := firstNonEmpty(anchorOwner[after], after)
				if src != m.ID {
					addEdge(SciEdge{
						Kind:                EdgeCalcDependency,
						FromID:              src,
						ToID:                m.ID,
						Label:               "forecast_after:" + after,
						PropagatesExclusion: false,
					})
				}
			}
		}
	}

	return edges
}

// RelatedObjects returns all edges incident to objectID (either as FromID or ToID),
// suitable for Hover/Focus visual highlighting across all 4 edge tiers.
func RelatedObjects(edges []SciEdge, objectID string) []SciEdge {
	want := strings.TrimSpace(objectID)
	if want == "" || len(edges) == 0 {
		return nil
	}
	var out []SciEdge
	for _, e := range edges {
		if e.FromID == want || e.ToID == want {
			out = append(out, e)
		}
	}
	return out
}

// ExclusionScope returns the deterministic, sorted set of object IDs that should be
// excluded when objectID is marked as an outlier/excluded.
//
// Enforces the §4.2 scientific red line:
//   - Only EdgeExactObjectRef with PropagatesExclusion == true propagates exclusion.
//   - EdgeSharedCondition (shared group_id across distinct containers), EdgeSampleLineage,
//     and EdgeCalcDependency NEVER propagate outlier exclusion.
func ExclusionScope(edges []SciEdge, objectID string) []string {
	start := strings.TrimSpace(objectID)
	if start == "" {
		return nil
	}
	visited := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range edges {
			if e.Kind != EdgeExactObjectRef || !e.PropagatesExclusion {
				continue
			}
			var next string
			if e.FromID == cur {
				next = e.ToID
			} else if e.ToID == cur {
				next = e.FromID
			}
			if next != "" && !visited[next] {
				visited[next] = true
				queue = append(queue, next)
			}
		}
	}
	scope := make([]string, 0, len(visited))
	for id := range visited {
		scope = append(scope, id)
	}
	sort.Strings(scope)
	return scope
}
