package asterdoc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// StainPanelSpec defines one staining target/antibody panel used on slides.
type StainPanelSpec struct {
	ID                  string `json:"id"`
	Label               string `json:"label"`
	PrimaryAntibody     string `json:"primaryAntibody,omitempty"`
	PrimaryHost         string `json:"primaryHost,omitempty"` // e.g. "Rabbit", "Mouse", "Goat", "Rat"
	SecondaryAntibody   string `json:"secondaryAntibody,omitempty"`
	Fluorophore         string `json:"fluorophore,omitempty"`
	HasNoPrimaryControl bool   `json:"hasNoPrimaryControl,omitempty"`
}

// StainingRegionSpec models one physical staining droplet/region on a slide inside a staining rack.
// Strictly preserves the 6-level hierarchy:
// Sample -> Section(s) -> Slide -> StainingRegion -> StainPanel(s) -> RackSlot.
type StainingRegionSpec struct {
	SlotID        string   `json:"slotID"`     // 1-based rack slot string ("1", "2", ...) used by plate@1 rack_1d
	SlideID       string   `json:"slideID"`    // Physical glass slide ID (e.g. "Slide-01")
	RackSlot      string   `json:"rackSlot"`   // Physical staining rack position (e.g. "R1-01")
	RegionLabel   string   `json:"regionLabel,omitempty"`
	RegionMode    string   `json:"regionMode,omitempty"` // "independent" | "shared"
	SampleID      string   `json:"sampleID,omitempty"`
	GroupID       string   `json:"groupID,omitempty"`
	SectionIDs    []string `json:"sectionIDs,omitempty"` // One or more sections covered by this staining region
	PanelIDs      []string `json:"panelIDs,omitempty"`   // Assigned StainPanel IDs
	Role          string   `json:"role,omitempty"`       // "sample" | "negative_control"
	ControlKind   string   `json:"controlKind,omitempty"` // e.g. "no_primary"
	Excluded      bool     `json:"excluded,omitempty"`
	ExcludeReason string   `json:"excludeReason,omitempty"`
}

// SlideRackModel is the canonical SC-04 slide & staining rack model persisted via plate@1 (topology: rack_1d).
type SlideRackModel struct {
	Title                    string               `json:"title"`
	AllocationRef            string               `json:"allocationRef,omitempty"`
	Panels                   []StainPanelSpec     `json:"panels,omitempty"`
	Regions                  []StainingRegionSpec `json:"regions,omitempty"`
	DefaultVolumePerRegionUL float64              `json:"defaultVolumePerRegionUL,omitempty"`
}

// SlideRackCounts reports the strict separation of all 6 spatial hierarchy levels and reagent scopes.
type SlideRackCounts struct {
	OriginalSampleCount     int            `json:"originalSampleCount"`
	SectionCount            int            `json:"sectionCount"`
	PhysicalSlideCount      int            `json:"physicalSlideCount"`
	SampleSlideCount        int            `json:"sampleSlideCount"`
	ControlSlideCount       int            `json:"controlSlideCount"`
	StainingRegionCount     int            `json:"stainingRegionCount"`
	SampleRegionCount       int            `json:"sampleRegionCount"`
	ControlRegionCount      int            `json:"controlRegionCount"`
	RackSlotCount           int            `json:"rackSlotCount"`
	PrimaryRegionsByPanel   map[string]int `json:"primaryRegionsByPanel,omitempty"`   // Excludes No-primary controls
	SecondaryRegionsByPanel map[string]int `json:"secondaryRegionsByPanel,omitempty"` // Includes No-primary controls
	TotalPrimaryRegions     int            `json:"totalPrimaryRegions"`
	TotalSecondaryRegions   int            `json:"totalSecondaryRegions"`
}

// SlideRackDiagnostic reports antibody host conflicts, missing controls, or role errors.
type SlideRackDiagnostic struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	RegionID string `json:"regionID,omitempty"`
	PanelID  string `json:"panelID,omitempty"`
	Message  string `json:"message"`
}

// IsSlideRackPlate reports whether a plate@1 payload represents an SC-04 slide & staining rack.
func IsSlideRackPlate(p *Plate) bool {
	if p == nil {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(p.Topology), "rack_1d") {
		return false
	}
	if p.Layers != nil {
		if sub := p.Layers["container_subtype"]; len(sub) > 0 {
			for _, v := range sub {
				if strings.EqualFold(strings.TrimSpace(v), "slide_rack") {
					return true
				}
			}
		}
		if len(p.Layers["slide_id"]) > 0 || len(p.Layers["stain_panel"]) > 0 {
			return true
		}
	}
	return false
}

// ParseSlideRackFromPlate parses a plate@1 (rack_1d + slide_rack layers) back into SlideRackModel.
func ParseSlideRackFromPlate(p *Plate) (SlideRackModel, bool) {
	if !IsSlideRackPlate(p) {
		return SlideRackModel{}, false
	}
	m := SlideRackModel{
		Title:                    firstNonEmpty(strings.TrimSpace(p.Title), "玻片与染色架布局"),
		DefaultVolumePerRegionUL: 100,
	}
	if p.Layers != nil {
		for _, v := range p.Layers["default_vol_ul"] {
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f > 0 {
				m.DefaultVolumePerRegionUL = f
				break
			}
		}
		for _, v := range p.Layers["allocation_ref"] {
			if strings.TrimSpace(v) != "" {
				m.AllocationRef = strings.TrimSpace(v)
				break
			}
		}
	}

	excludedSet := map[string]bool{}
	for _, w := range p.ExcludedWells {
		excludedSet[normWell(w)] = true
	}
	wellGroup := map[string]string{}
	for gid, ws := range p.Groups {
		for _, w := range ws {
			wellGroup[normWell(w)] = gid
		}
	}

	slotSet := map[string]bool{}
	for w := range wellGroup {
		slotSet[w] = true
	}
	for w := range p.Roles {
		slotSet[normWell(w)] = true
	}
	if p.Layers != nil {
		for _, lm := range p.Layers {
			for w := range lm {
				slotSet[normWell(w)] = true
			}
		}
	}
	slots := make([]string, 0, len(slotSet))
	for s := range slotSet {
		slots = append(slots, s)
	}
	sortWells(slots)

	panelMap := map[string]*StainPanelSpec{}
	var panelOrder []string
	ensurePanel := func(pid string) *StainPanelSpec {
		pid = strings.TrimSpace(pid)
		if pid == "" {
			return nil
		}
		if ps, ok := panelMap[pid]; ok {
			return ps
		}
		ps := &StainPanelSpec{
			ID:    pid,
			Label: pid,
		}
		panelMap[pid] = ps
		panelOrder = append(panelOrder, pid)
		return ps
	}

	layerVal := func(layerName, slot string) string {
		if p.Layers == nil {
			return ""
		}
		if lm := p.Layers[layerName]; lm != nil {
			return strings.TrimSpace(lm[slot])
		}
		return ""
	}

	for _, slot := range slots {
		role := strings.ToLower(strings.TrimSpace(p.Roles[slot]))
		if role == "" {
			role = "sample"
		}
		panelCSV := layerVal("stain_panel", slot)
		var pids []string
		for _, part := range strings.Split(panelCSV, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				pids = append(pids, part)
				ps := ensurePanel(part)
				if ps != nil {
					if host := layerVal("primary_host", slot); host != "" && ps.PrimaryHost == "" && !strings.Contains(host, ",") {
						ps.PrimaryHost = host
					}
					if ab := layerVal("primary_antibody", slot); ab != "" && ps.PrimaryAntibody == "" && !strings.Contains(ab, ",") {
						ps.PrimaryAntibody = ab
					}
					if sec := layerVal("secondary_antibody", slot); sec != "" && ps.SecondaryAntibody == "" {
						ps.SecondaryAntibody = sec
					}
					if isNegativeOrEmptyRole(role) {
						ps.HasNoPrimaryControl = true
					}
				}
			}
		}
		secCSV := layerVal("section_ids", slot)
		var secIDs []string
		for _, part := range strings.Split(secCSV, ",") {
			if pStr := strings.TrimSpace(part); pStr != "" {
				secIDs = append(secIDs, pStr)
			}
		}
		sid := strings.TrimSpace(p.Samples[slot])
		if sid == "" {
			sid = layerVal("control_label", slot)
		}
		if len(secIDs) == 0 && sid != "" && !isNegativeOrEmptyRole(role) {
			secIDs = []string{sid + "-sec1"}
		}
		regMode := firstNonEmpty(layerVal("region_mode", slot), "independent")
		slideID := firstNonEmpty(layerVal("slide_id", slot), "Slide-"+slot)
		rackSlot := firstNonEmpty(layerVal("rack_slot", slot), "R1-"+slot)
		m.Regions = append(m.Regions, StainingRegionSpec{
			SlotID:      slot,
			SlideID:     slideID,
			RackSlot:    rackSlot,
			RegionLabel: layerVal("region_label", slot),
			RegionMode:  regMode,
			SampleID:    sid,
			GroupID:     wellGroup[slot],
			SectionIDs:  secIDs,
			PanelIDs:    pids,
			Role:        role,
			ControlKind: layerVal("control_kind", slot),
			Excluded:    excludedSet[slot],
		})
	}
	for _, pid := range panelOrder {
		m.Panels = append(m.Panels, *panelMap[pid])
	}
	return m, len(m.Regions) > 0
}

// BuildPlateFromSlideRack encodes a SlideRackModel into a spec-valid plate@1 (`topology: rack_1d`).
func BuildPlateFromSlideRack(id, title string, m SlideRackModel) *Plate {
	if strings.TrimSpace(title) == "" {
		title = firstNonEmpty(m.Title, "玻片与染色架布局")
	}
	format := len(m.Regions)
	if format < 1 {
		format = 1
	}
	panelByID := map[string]StainPanelSpec{}
	for _, pn := range m.Panels {
		panelByID[pn.ID] = pn
	}

	p := &Plate{
		Kind:     "plate",
		ID:       id,
		Schema:   1,
		Title:    title,
		Format:   format,
		Topology: "rack_1d",
		Groups:   map[string][]string{},
		Samples:  map[string]string{},
		Roles:    map[string]string{},
		Layers: map[string]map[string]string{
			"container_subtype":  {},
			"slide_id":           {},
			"rack_slot":          {},
			"region_label":       {},
			"region_mode":        {},
			"section_ids":        {},
			"stain_panel":        {},
			"primary_antibody":   {},
			"primary_host":       {},
			"secondary_antibody": {},
			"control_kind":       {},
			"control_label":      {},
		},
	}
	if m.DefaultVolumePerRegionUL > 0 {
		p.Layers["default_vol_ul"] = map[string]string{"1": fmt.Sprintf("%.2f", m.DefaultVolumePerRegionUL)}
	}
	if strings.TrimSpace(m.AllocationRef) != "" {
		p.Layers["allocation_ref"] = map[string]string{"1": strings.TrimSpace(m.AllocationRef)}
	}

	for idx, reg := range m.Regions {
		slot := strings.TrimSpace(reg.SlotID)
		if slot == "" {
			slot = strconv.Itoa(idx + 1)
		}
		gid := strings.TrimSpace(reg.GroupID)
		if gid == "" {
			if isNegativeOrEmptyRole(reg.Role) {
				gid = "g-ctrl-no-primary"
			} else {
				gid = "g-sample"
			}
		}
		p.Groups[gid] = append(p.Groups[gid], slot)

		role := strings.ToLower(strings.TrimSpace(reg.Role))
		if isNegativeOrEmptyRole(role) {
			p.Roles[slot] = "negative_control"
		} else {
			p.Roles[slot] = "sample"
			if strings.TrimSpace(reg.SampleID) != "" {
				p.Samples[slot] = strings.TrimSpace(reg.SampleID)
			}
		}

		p.Layers["container_subtype"][slot] = "slide_rack"
		if reg.SlideID != "" {
			p.Layers["slide_id"][slot] = reg.SlideID
		}
		if reg.RackSlot != "" {
			p.Layers["rack_slot"][slot] = reg.RackSlot
		}
		if reg.RegionLabel != "" {
			p.Layers["region_label"][slot] = reg.RegionLabel
		}
		p.Layers["region_mode"][slot] = firstNonEmpty(reg.RegionMode, "independent")
		if len(reg.SectionIDs) > 0 {
			p.Layers["section_ids"][slot] = strings.Join(reg.SectionIDs, ",")
		}
		if len(reg.PanelIDs) > 0 {
			p.Layers["stain_panel"][slot] = strings.Join(reg.PanelIDs, ",")
			var abs, hosts, secs []string
			for _, pid := range reg.PanelIDs {
				if ps, ok := panelByID[pid]; ok {
					if ps.PrimaryAntibody != "" {
						abs = append(abs, ps.PrimaryAntibody)
					}
					if ps.PrimaryHost != "" {
						hosts = append(hosts, ps.PrimaryHost)
					}
					if ps.SecondaryAntibody != "" {
						secs = append(secs, ps.SecondaryAntibody)
					}
				}
			}
			if len(abs) > 0 {
				p.Layers["primary_antibody"][slot] = strings.Join(abs, ",")
			}
			if len(hosts) > 0 {
				p.Layers["primary_host"][slot] = strings.Join(hosts, ",")
			}
			if len(secs) > 0 {
				p.Layers["secondary_antibody"][slot] = strings.Join(secs, ",")
			}
		}
		if isNegativeOrEmptyRole(role) {
			p.Layers["control_kind"][slot] = firstNonEmpty(reg.ControlKind, "no_primary")
			p.Layers["control_label"][slot] = firstNonEmpty(reg.SampleID, "Ctrl-"+strings.Join(reg.PanelIDs, "+"))
		}
		if reg.Excluded {
			p.ExcludedWells = append(p.ExcludedWells, slot)
		}
	}

	// Clean empty optional layers so YAML stays minimal.
	for k, lm := range p.Layers {
		if len(lm) == 0 {
			delete(p.Layers, k)
		}
	}
	return p
}

// GenerateSlideRackFromAllocation converts an SC-09 AllocationMatrixModel into an SC-04 SlideRackModel,
// preserving independent No-primary controls and supporting 1-or-more sections per physical slide.
func GenerateSlideRackFromAllocation(alloc AllocationMatrixModel, sectionsPerSlide int, regionMode string) SlideRackModel {
	if sectionsPerSlide < 1 {
		sectionsPerSlide = 1
	}
	if regionMode != "shared" {
		regionMode = "independent"
	}
	out := SlideRackModel{
		Title:                    firstNonEmpty(alloc.Title, "玻片与染色架布局"),
		DefaultVolumePerRegionUL: 100,
	}
	hosts := []string{"Rabbit", "Mouse", "Goat", "Rat"}
	for idx, a := range alloc.Assays {
		out.Panels = append(out.Panels, StainPanelSpec{
			ID:                  a.Label,
			Label:               a.Label,
			PrimaryAntibody:     "Anti-" + a.Label,
			PrimaryHost:         hosts[idx%len(hosts)],
			SecondaryAntibody:   "AF-Secondary-" + a.Label,
			HasNoPrimaryControl: a.ControlEnabled,
		})
	}

	slotCounter := 1
	slideCounter := 1
	for _, a := range alloc.Assays {
		onSlide := 0
		curSlideID := fmt.Sprintf("Slide-%02d", slideCounter)
		curRackSlot := fmt.Sprintf("R1-%02d", slideCounter)
		for _, s := range alloc.Samples {
			if isControlRole(s.Role) || s.Assignments == nil || !s.Assignments[a.Key] {
				continue
			}
			if onSlide >= sectionsPerSlide {
				slideCounter++
				curSlideID = fmt.Sprintf("Slide-%02d", slideCounter)
				curRackSlot = fmt.Sprintf("R1-%02d", slideCounter)
				onSlide = 0
			}
			secID := fmt.Sprintf("%s-%s-sec1", s.SampleID, a.Label)
			out.Regions = append(out.Regions, StainingRegionSpec{
				SlotID:      strconv.Itoa(slotCounter),
				SlideID:     curSlideID,
				RackSlot:    curRackSlot,
				RegionLabel: fmt.Sprintf("%s · %s", s.SampleID, a.Label),
				RegionMode:  regionMode,
				SampleID:    s.SampleID,
				GroupID:     firstNonEmpty(s.Group, "g-sample"),
				SectionIDs:  []string{secID},
				PanelIDs:    []string{a.Label},
				Role:        "sample",
			})
			slotCounter++
			onSlide++
		}
		if onSlide > 0 {
			slideCounter++
		}
	}

	// Dedicated independent No-primary control slides (never merged into sample rows)
	ctrlByAssay := map[string]bool{}
	for _, ctrl := range alloc.Controls {
		assayLabel := ctrl.AssayKey
		for _, a := range alloc.Assays {
			if a.Key == ctrl.AssayKey {
				assayLabel = a.Label
				break
			}
		}
		ctrlByAssay[assayLabel] = true
		curSlideID := fmt.Sprintf("Slide-Ctrl-%s", assayLabel)
		curRackSlot := fmt.Sprintf("R1-%02d", slideCounter)
		slideCounter++
		out.Regions = append(out.Regions, StainingRegionSpec{
			SlotID:      strconv.Itoa(slotCounter),
			SlideID:     curSlideID,
			RackSlot:    curRackSlot,
			RegionLabel: firstNonEmpty(ctrl.Label, "Ctrl-"+assayLabel),
			RegionMode:  "independent",
			SampleID:    firstNonEmpty(ctrl.Label, "Ctrl-"+assayLabel),
			GroupID:     "g-ctrl-no-primary",
			SectionIDs:  []string{fmt.Sprintf("Ctrl-%s-sec1", assayLabel)},
			PanelIDs:    []string{assayLabel},
			Role:        "negative_control",
			ControlKind: firstNonEmpty(ctrl.ControlKind, "no_primary"),
		})
		slotCounter++
	}
	for _, a := range alloc.Assays {
		if a.ControlEnabled && !ctrlByAssay[a.Label] {
			curSlideID := fmt.Sprintf("Slide-Ctrl-%s", a.Label)
			curRackSlot := fmt.Sprintf("R1-%02d", slideCounter)
			slideCounter++
			lbl := firstNonEmpty(a.ControlLabel, "Ctrl-"+a.Label)
			out.Regions = append(out.Regions, StainingRegionSpec{
				SlotID:      strconv.Itoa(slotCounter),
				SlideID:     curSlideID,
				RackSlot:    curRackSlot,
				RegionLabel: lbl,
				RegionMode:  "independent",
				SampleID:    lbl,
				GroupID:     "g-ctrl-no-primary",
				SectionIDs:  []string{fmt.Sprintf("Ctrl-%s-sec1", a.Label)},
				PanelIDs:    []string{a.Label},
				Role:        "negative_control",
				ControlKind: "no_primary",
			})
			slotCounter++
		}
	}
	return out
}

// ComputeSlideRackCounts strictly separates Samples, Sections, Physical Slides,
// Staining Regions (Primary vs Secondary/Blocking), and Rack Slots.
func ComputeSlideRackCounts(m SlideRackModel) SlideRackCounts {
	c := SlideRackCounts{
		PrimaryRegionsByPanel:   map[string]int{},
		SecondaryRegionsByPanel: map[string]int{},
	}
	sampleSet := map[string]bool{}
	sectionSet := map[string]bool{}
	allSlides := map[string]bool{}
	sampleSlides := map[string]bool{}
	ctrlSlides := map[string]bool{}
	rackSlots := map[string]bool{}

	for idx, reg := range m.Regions {
		if reg.Excluded {
			continue
		}
		isCtrl := isNegativeOrEmptyRole(reg.Role)
		slideID := firstNonEmpty(reg.SlideID, fmt.Sprintf("Slide-%d", idx+1))
		allSlides[slideID] = true
		if isCtrl {
			ctrlSlides[slideID] = true
			c.ControlRegionCount++
		} else {
			sampleSlides[slideID] = true
			c.SampleRegionCount++
			if sid := strings.TrimSpace(reg.SampleID); sid != "" {
				sampleSet[sid] = true
			}
		}
		if rs := strings.TrimSpace(reg.RackSlot); rs != "" {
			rackSlots[rs] = true
		}
		if len(reg.SectionIDs) > 0 {
			for _, sec := range reg.SectionIDs {
				if s := strings.TrimSpace(sec); s != "" {
					sectionSet[s] = true
				}
			}
		} else {
			sectionSet[fmt.Sprintf("sec-%s-%d", slideID, idx+1)] = true
		}

		c.StainingRegionCount++
		c.TotalSecondaryRegions++
		if !isCtrl {
			c.TotalPrimaryRegions++
		}
		for _, pid := range reg.PanelIDs {
			pid = strings.TrimSpace(pid)
			if pid == "" {
				continue
			}
			c.SecondaryRegionsByPanel[pid]++
			if !isCtrl {
				c.PrimaryRegionsByPanel[pid]++
			}
		}
	}

	c.OriginalSampleCount = len(sampleSet)
	c.SectionCount = len(sectionSet)
	c.PhysicalSlideCount = len(allSlides)
	c.SampleSlideCount = len(sampleSlides)
	c.ControlSlideCount = len(ctrlSlides)
	c.RackSlotCount = len(rackSlots)
	return c
}

// ValidateSlideRack checks antibody host conflicts, missing No-primary controls, and role errors.
func ValidateSlideRack(m SlideRackModel) []SlideRackDiagnostic {
	var diags []SlideRackDiagnostic
	panelByID := map[string]StainPanelSpec{}
	for _, pn := range m.Panels {
		panelByID[pn.ID] = pn
	}

	ctrlByPanel := map[string]bool{}
	activePanel := map[string]bool{}
	for _, reg := range m.Regions {
		if reg.Excluded {
			continue
		}
		isCtrl := isNegativeOrEmptyRole(reg.Role)
		if isCtrl {
			for _, pid := range reg.PanelIDs {
				ctrlByPanel[pid] = true
			}
			continue
		}
		// Check same-host primary antibody conflict when multiple panels share one staining region
		hostOwners := map[string][]string{}
		for _, pid := range reg.PanelIDs {
			activePanel[pid] = true
			if ps, ok := panelByID[pid]; ok {
				h := strings.ToLower(strings.TrimSpace(ps.PrimaryHost))
				if h != "" {
					hostOwners[h] = append(hostOwners[h], ps.Label)
				}
			}
		}
		hosts := make([]string, 0, len(hostOwners))
		for h := range hostOwners {
			hosts = append(hosts, h)
		}
		sort.Strings(hosts)
		for _, h := range hosts {
			if len(hostOwners[h]) >= 2 {
				diags = append(diags, SlideRackDiagnostic{
					Code:     "SCI-SLIDE-HOST-CONFLICT",
					Severity: "error",
					RegionID: reg.SlotID,
					Message:  fmt.Sprintf("染色区域 %s (%s) 同区多标存在同种属一抗冲突 (%s: %s)，请改用不同种属抗体或拆分区域", reg.SlideID, reg.SlotID, h, strings.Join(hostOwners[h], " + ")),
				})
			}
		}
	}

	for _, pn := range m.Panels {
		if activePanel[pn.ID] && !ctrlByPanel[pn.ID] {
			diags = append(diags, SlideRackDiagnostic{
				Code:     "SCI-SLIDE-NO-CTRL",
				Severity: "warning",
				PanelID:  pn.ID,
				Message:  fmt.Sprintf("抗体指标 %s 缺少独立二抗阴性对照（No-primary control）", pn.Label),
			})
		}
	}
	return diags
}

// SlideRackSyncDiff previews region/panel/volume-scope changes between SC-09 allocation and an existing SC-04 slide rack.
type SlideRackSyncDiff struct {
	Changed        bool     `json:"changed"`
	AddedRegions   int      `json:"addedRegions"`
	RemovedRegions int      `json:"removedRegions"`
	PrimaryDelta   int      `json:"primaryDelta"`
	SecondaryDelta int      `json:"secondaryDelta"`
	AffectedPanels []string `json:"affectedPanels,omitempty"`
	Summary        string   `json:"summary"`
}

// DiffSlideRackAgainstAllocation computes the deterministic structural delta between an updated SC-09 matrix
// and an existing SC-04 SlideRackModel without mutating either object.
func DiffSlideRackAgainstAllocation(alloc AllocationMatrixModel, existing SlideRackModel, sectionsPerSlide int, regionMode string) SlideRackSyncDiff {
	expected := GenerateSlideRackFromAllocation(alloc, sectionsPerSlide, regionMode)
	regionKey := func(r StainingRegionSpec) string {
		panels := append([]string(nil), r.PanelIDs...)
		sort.Strings(panels)
		return fmt.Sprintf("%s|%s|%s", strings.TrimSpace(r.SampleID), strings.ToLower(strings.TrimSpace(r.Role)), strings.Join(panels, ","))
	}
	curKeys := map[string]int{}
	for _, r := range existing.Regions {
		curKeys[regionKey(r)]++
	}
	expKeys := map[string]int{}
	for _, r := range expected.Regions {
		expKeys[regionKey(r)]++
	}
	panelSet := map[string]bool{}
	added, removed := 0, 0
	for k, n := range expKeys {
		if diff := n - curKeys[k]; diff > 0 {
			added += diff
			if parts := strings.SplitN(k, "|", 3); len(parts) == 3 && parts[2] != "" {
				for _, p := range strings.Split(parts[2], ",") {
					panelSet[p] = true
				}
			}
		}
	}
	for k, n := range curKeys {
		if diff := n - expKeys[k]; diff > 0 {
			removed += diff
			if parts := strings.SplitN(k, "|", 3); len(parts) == 3 && parts[2] != "" {
				for _, p := range strings.Split(parts[2], ",") {
					panelSet[p] = true
				}
			}
		}
	}
	curCounts := ComputeSlideRackCounts(existing)
	expCounts := ComputeSlideRackCounts(expected)
	pDelta := expCounts.TotalPrimaryRegions - curCounts.TotalPrimaryRegions
	sDelta := expCounts.TotalSecondaryRegions - curCounts.TotalSecondaryRegions
	var affected []string
	for p := range panelSet {
		affected = append(affected, p)
	}
	sort.Strings(affected)
	changed := added > 0 || removed > 0 || pDelta != 0 || sDelta != 0
	summary := "玻片与分配矩阵一致"
	if changed {
		summary = fmt.Sprintf("待同步差异：+%d / -%d 区域（一抗 %+d 区，二抗 %+d 区）", added, removed, pDelta, sDelta)
	}
	return SlideRackSyncDiff{
		Changed:        changed,
		AddedRegions:   added,
		RemovedRegions: removed,
		PrimaryDelta:   pDelta,
		SecondaryDelta: sDelta,
		AffectedPanels: affected,
		Summary:        summary,
	}
}
