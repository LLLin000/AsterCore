package asterdoc

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// GelLadderBand represents one calibrated molecular weight (kDa) or nucleic acid length (bp) ladder band.
type GelLadderBand struct {
	Size float64 `json:"size"`
	Unit string  `json:"unit"` // "kDa" | "bp" (NEVER "mm")
	Rf   float64 `json:"rf"`   // Normalized migration distance [0.05..0.95]
}

// GelLaneSlot represents one vertical lane in an SC-05 electrophoresis gel.
type GelLaneSlot struct {
	LaneNo         int       `json:"laneNo"`
	SlotKey        string    `json:"slotKey"` // 1-based string ("1", "2", ...) matching plate@1 rack_1d
	Role           string    `json:"role"`    // "ladder" | "sample" | "positive_control" | "negative_control" | "blank"
	SampleID       string    `json:"sampleID,omitempty"`
	GroupID        string    `json:"groupID,omitempty"`
	Label          string    `json:"label,omitempty"`
	LoadVolUL      float64   `json:"loadVolUL,omitempty"`
	LoadMass       float64   `json:"loadMass,omitempty"`
	MassUnit       string    `json:"massUnit,omitempty"`       // "ug" | "ng"
	PanelRef       string    `json:"panelRef,omitempty"`       // Shared antibody / target panel reference
	TargetProteins []string  `json:"targetProteins,omitempty"` // Multiple probed targets in the same lane
	TargetSizes    []float64 `json:"targetSizes,omitempty"`    // Corresponding expected sizes (kDa or bp)
	ExpectedSize   float64   `json:"expectedSize,omitempty"`   // Primary/legacy expected band size (kDa or bp)
	ExpectedUnit   string    `json:"expectedUnit,omitempty"`   // Must match AxisUnit ("kDa" or "bp")
	Note           string    `json:"note,omitempty"`
}

// GelLanesModel is the canonical SC-05 electrophoresis gel lane planning model
// backed by plate@1 (`topology: "rack_1d"`, `layers.container_subtype: "gel_lanes"`).
type GelLanesModel struct {
	Title        string          `json:"title"`
	GelKind      string          `json:"gelKind"`    // "sds_page" | "agarose" | "native_page"
	GelPercent   float64         `json:"gelPercent"` // e.g. 10.0 (% polyacrylamide or % agarose)
	AxisUnit     string          `json:"axisUnit"`   // Strictly "kDa" or "bp"
	MaxWellVolUL float64         `json:"maxWellVolUL"`
	CombSlots    int             `json:"combSlots"`
	MarkerName   string          `json:"markerName,omitempty"`
	LadderMarks  []GelLadderBand `json:"ladderMarks,omitempty"`
	Lanes        []GelLaneSlot   `json:"lanes,omitempty"`
}

// GelLanesIssue describes a scientific or physical constraint diagnostic on SC-05.
type GelLanesIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	LaneNo   int    `json:"laneNo,omitempty"`
	Blocking bool   `json:"blocking,omitempty"`
	Message  string `json:"message"`
}

// IsGelLanesPlate reports whether p is an SC-05 electrophoresis gel container (`plate@1` with gel_lanes layer).
func IsGelLanesPlate(p *Plate) bool {
	if p == nil || !strings.EqualFold(strings.TrimSpace(p.Topology), "rack_1d") {
		return false
	}
	if p.Layers != nil {
		for _, v := range p.Layers["container_subtype"] {
			if strings.EqualFold(strings.TrimSpace(v), "gel_lanes") {
				return true
			}
		}
	}
	return false
}

// DefaultGelLanesModel returns a calibrated starter electrophoresis gel (protein SDS-PAGE or DNA agarose).
func DefaultGelLanesModel(gelKind string) GelLanesModel {
	if strings.EqualFold(strings.TrimSpace(gelKind), "agarose") {
		return GelLanesModel{
			Title:        "琼脂糖凝胶泳道规划",
			GelKind:      "agarose",
			GelPercent:   1.5,
			AxisUnit:     "bp",
			MaxWellVolUL: 25,
			CombSlots:    8,
			MarkerName:   "DL2000 DNA Ladder",
			LadderMarks: []GelLadderBand{
				{Size: 2000, Unit: "bp", Rf: 0.16},
				{Size: 1000, Unit: "bp", Rf: 0.31},
				{Size: 750, Unit: "bp", Rf: 0.41},
				{Size: 500, Unit: "bp", Rf: 0.54},
				{Size: 250, Unit: "bp", Rf: 0.72},
				{Size: 100, Unit: "bp", Rf: 0.88},
			},
			Lanes: []GelLaneSlot{
				{LaneNo: 1, SlotKey: "1", Role: "ladder", GroupID: "Marker", Label: "DL2000", LoadVolUL: 5, ExpectedUnit: "bp"},
				{LaneNo: 2, SlotKey: "2", Role: "sample", SampleID: "PCR-01", GroupID: "Control", Label: "GAPDH-Ctrl", LoadVolUL: 10, LoadMass: 120, MassUnit: "ng", ExpectedSize: 250, ExpectedUnit: "bp"},
				{LaneNo: 3, SlotKey: "3", Role: "sample", SampleID: "PCR-02", GroupID: "Model", Label: "Target-A", LoadVolUL: 10, LoadMass: 120, MassUnit: "ng", ExpectedSize: 500, ExpectedUnit: "bp"},
				{LaneNo: 4, SlotKey: "4", Role: "negative_control", SampleID: "NTC", GroupID: "NTC", Label: "No-Template", LoadVolUL: 10, ExpectedUnit: "bp"},
			},
		}
	}
	return GelLanesModel{
		Title:        "SDS-PAGE 凝胶泳道规划",
		GelKind:      "sds_page",
		GelPercent:   10.0,
		AxisUnit:     "kDa",
		MaxWellVolUL: 30,
		CombSlots:    10,
		MarkerName:   "Prestained Protein Ladder (10–180 kDa)",
		LadderMarks: []GelLadderBand{
			{Size: 180, Unit: "kDa", Rf: 0.12},
			{Size: 130, Unit: "kDa", Rf: 0.21},
			{Size: 95, Unit: "kDa", Rf: 0.30},
			{Size: 70, Unit: "kDa", Rf: 0.40},
			{Size: 55, Unit: "kDa", Rf: 0.49},
			{Size: 35, Unit: "kDa", Rf: 0.64},
			{Size: 25, Unit: "kDa", Rf: 0.75},
			{Size: 15, Unit: "kDa", Rf: 0.89},
		},
		Lanes: []GelLaneSlot{
			{LaneNo: 1, SlotKey: "1", Role: "ladder", GroupID: "Marker", Label: "Ladder", LoadVolUL: 5, ExpectedUnit: "kDa"},
			{LaneNo: 2, SlotKey: "2", Role: "sample", SampleID: "Ctrl-01", GroupID: "Control", Label: "Control 1", LoadVolUL: 15, LoadMass: 20, MassUnit: "ug", PanelRef: "WB-Panel-1", TargetProteins: []string{"COL1A1", "Vinculin", "GAPDH"}, TargetSizes: []float64{139, 117, 37}, ExpectedSize: 139, ExpectedUnit: "kDa"},
			{LaneNo: 3, SlotKey: "3", Role: "sample", SampleID: "Ctrl-02", GroupID: "Control", Label: "Control 2", LoadVolUL: 15, LoadMass: 20, MassUnit: "ug", PanelRef: "WB-Panel-1", TargetProteins: []string{"COL1A1", "Vinculin", "GAPDH"}, TargetSizes: []float64{139, 117, 37}, ExpectedSize: 139, ExpectedUnit: "kDa"},
			{LaneNo: 4, SlotKey: "4", Role: "sample", SampleID: "Mod-01", GroupID: "Model", Label: "Model 1", LoadVolUL: 15, LoadMass: 20, MassUnit: "ug", PanelRef: "WB-Panel-1", TargetProteins: []string{"COL1A1", "Vinculin", "GAPDH"}, TargetSizes: []float64{139, 117, 37}, ExpectedSize: 139, ExpectedUnit: "kDa"},
			{LaneNo: 5, SlotKey: "5", Role: "sample", SampleID: "Mod-02", GroupID: "Model", Label: "Model 2", LoadVolUL: 15, LoadMass: 20, MassUnit: "ug", PanelRef: "WB-Panel-1", TargetProteins: []string{"COL1A1", "Vinculin", "GAPDH"}, TargetSizes: []float64{139, 117, 37}, ExpectedSize: 139, ExpectedUnit: "kDa"},
		},
	}
}

func isValidGelAxisUnit(u string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "kda":
		return "kDa", true
	case "bp":
		return "bp", true
	default:
		return strings.TrimSpace(u), false
	}
}

// LogRfFromSize computes normalized gel migration position Rf [0..1] using non-linear log10(size)
// interpolation across LadderMarks. Never assumes linear physical mm distance.
func LogRfFromSize(marks []GelLadderBand, size float64) (float64, bool) {
	if size <= 0 || len(marks) < 2 {
		return 0, false
	}
	valid := make([]GelLadderBand, 0, len(marks))
	for _, b := range marks {
		if b.Size > 0 && b.Rf >= 0 && b.Rf <= 1 {
			valid = append(valid, b)
		}
	}
	if len(valid) < 2 {
		return 0, false
	}
	// Sort descending by Size (top of gel = highest kDa/bp = smallest Rf)
	sort.SliceStable(valid, func(i, j int) bool {
		return valid[i].Size > valid[j].Size
	})
	logTarget := math.Log10(size)
	for i := 0; i < len(valid)-1; i++ {
		hi := valid[i]
		lo := valid[i+1]
		if (size <= hi.Size && size >= lo.Size) ||
			(i == 0 && size >= hi.Size) ||
			(i == len(valid)-2 && size <= lo.Size) {
			logHi := math.Log10(hi.Size)
			logLo := math.Log10(lo.Size)
			if math.Abs(logHi-logLo) < 1e-9 {
				return hi.Rf, true
			}
			t := (logHi - logTarget) / (logHi - logLo)
			rf := hi.Rf + t*(lo.Rf-hi.Rf)
			if rf < 0.02 {
				rf = 0.02
			} else if rf > 0.98 {
				rf = 0.98
			}
			return rf, true
		}
	}
	return 0, false
}

// ValidateGelLanes audits unit isolation (kDa vs bp vs forbidden mm), comb overflow, and ladder coverage.
func ValidateGelLanes(m GelLanesModel) []GelLanesIssue {
	var issues []GelLanesIssue
	canonAxis, okAxis := isValidGelAxisUnit(m.AxisUnit)
	if !okAxis {
		issues = append(issues, GelLanesIssue{
			Code:     "physical_unit_forbidden",
			Severity: "error",
			Blocking: true,
			Message:  fmt.Sprintf("电泳迁移轴单位必须为 kDa 或 bp，禁止使用 %q（不得混用物理距离 mm/cm）", m.AxisUnit),
		})
		return issues
	}
	expectedAxisForKind := "kDa"
	if strings.EqualFold(strings.TrimSpace(m.GelKind), "agarose") {
		expectedAxisForKind = "bp"
	}
	if m.GelKind != "" && canonAxis != expectedAxisForKind {
		issues = append(issues, GelLanesIssue{
			Code:     "cross_unit_forbidden",
			Severity: "error",
			Blocking: true,
			Message:  fmt.Sprintf("凝胶类型 %s 与刻度单位 %s 不匹配（应为 %s，禁止 kDa/bp 互混）", m.GelKind, canonAxis, expectedAxisForKind),
		})
	}
	for _, b := range m.LadderMarks {
		bu, bok := isValidGelAxisUnit(b.Unit)
		if b.Unit != "" && (!bok || bu != canonAxis) {
			issues = append(issues, GelLanesIssue{
				Code:     "cross_unit_forbidden",
				Severity: "error",
				Blocking: true,
				Message:  fmt.Sprintf("Marker 条带 %g 单位 %q 与凝胶主单位 %s 冲突（禁止跨量纲混用）", b.Size, b.Unit, canonAxis),
			})
			break
		}
	}
	hasLadder := false
	for _, lane := range m.Lanes {
		if strings.EqualFold(strings.TrimSpace(lane.Role), "ladder") {
			hasLadder = true
		}
		if lane.ExpectedUnit != "" {
			lu, lok := isValidGelAxisUnit(lane.ExpectedUnit)
			if !lok || lu != canonAxis {
				issues = append(issues, GelLanesIssue{
					Code:     "cross_unit_forbidden",
					Severity: "error",
					Blocking: true,
					LaneNo:   lane.LaneNo,
					Message:  fmt.Sprintf("泳道 L%d 目标单位 %q 与凝胶单位 %s 冲突", lane.LaneNo, lane.ExpectedUnit, canonAxis),
				})
			}
		}
		if m.MaxWellVolUL > 0 && lane.LoadVolUL > m.MaxWellVolUL {
			issues = append(issues, GelLanesIssue{
				Code:     "well_volume_overflow",
				Severity: "error",
				Blocking: true,
				LaneNo:   lane.LaneNo,
				Message:  fmt.Sprintf("泳道 L%d 上样体积 %.1f µL 超出单孔梳齿上限 %.1f µL", lane.LaneNo, lane.LoadVolUL, m.MaxWellVolUL),
			})
		}
		if lane.Role != "blank" && lane.Role != "empty" && lane.LoadVolUL <= 0 {
			issues = append(issues, GelLanesIssue{
				Code:     "empty_load_volume",
				Severity: "warning",
				LaneNo:   lane.LaneNo,
				Message:  fmt.Sprintf("泳道 L%d 上样体积未填写或 <= 0 µL", lane.LaneNo),
			})
		}
	}
	if !hasLadder {
		issues = append(issues, GelLanesIssue{
			Code:     "missing_ladder_lane",
			Severity: "warning",
			Message:  "建议至少保留 1 个 Marker / Ladder 泳道用于相对迁移率对照",
		})
	}
	if len(m.LadderMarks) < 2 {
		issues = append(issues, GelLanesIssue{
			Code:     "missing_ladder_calibration",
			Severity: "warning",
			Message:  "Marker 阶梯条带不足 2 条，无法绘制对数迁移率校准曲线",
		})
	}
	return issues
}

// HasBlockingGelLanesIssue reports whether any GelLanesIssue blocks freezing to Run.
func HasBlockingGelLanesIssue(issues []GelLanesIssue) (GelLanesIssue, bool) {
	for _, it := range issues {
		if it.Blocking || it.Severity == "error" {
			return it, true
		}
	}
	return GelLanesIssue{}, false
}

// ParseGelLanesFromPlate extracts a structured GelLanesModel from an SC-05 plate@1 container.
func ParseGelLanesFromPlate(p *Plate) (GelLanesModel, bool) {
	if !IsGelLanesPlate(p) {
		return GelLanesModel{}, false
	}
	layerVal := func(dim, slot string) string {
		if p.Layers == nil {
			return ""
		}
		return strings.TrimSpace(p.Layers[dim][slot])
	}
	firstLayer := func(dim string) string {
		if p.Layers == nil {
			return ""
		}
		if v := strings.TrimSpace(p.Layers[dim]["1"]); v != "" {
			return v
		}
		keys := make([]string, 0, len(p.Layers[dim]))
		for k := range p.Layers[dim] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if v := strings.TrimSpace(p.Layers[dim][k]); v != "" {
				return v
			}
		}
		return ""
	}
	m := GelLanesModel{
		Title:        strings.TrimSpace(p.Title),
		GelKind:      firstNonEmpty(firstLayer("gel_kind"), "sds_page"),
		AxisUnit:     firstNonEmpty(firstLayer("axis_unit"), "kDa"),
		MarkerName:   firstLayer("marker_name"),
		MaxWellVolUL: parseFloatOr(firstLayer("max_well_vol_ul"), 30),
		GelPercent:   parseFloatOr(firstLayer("gel_percent"), 10),
		CombSlots:    p.Format,
	}
	if m.Title == "" {
		m.Title = "电泳凝胶泳道规划"
	}
	if m.CombSlots <= 0 {
		m.CombSlots = 10
	}
	if rawMarks := firstLayer("ladder_marks_json"); rawMarks != "" {
		var marks []GelLadderBand
		if err := json.Unmarshal([]byte(rawMarks), &marks); err == nil {
			m.LadderMarks = marks
		}
	}

	wg := p.WellGroups()
	slotSet := map[string]bool{}
	for _, w := range keysFromMap(wg) {
		slotSet[w] = true
	}
	for w := range p.Samples {
		slotSet[w] = true
	}
	for w := range p.Roles {
		slotSet[w] = true
	}
	if p.Layers != nil {
		for _, w := range keysFromMap(p.Layers["lane_label"]) {
			slotSet[w] = true
		}
		for _, w := range keysFromMap(p.Layers["load_vol_ul"]) {
			slotSet[w] = true
		}
	}
	slots := keysFromMap(slotSet)
	sort.SliceStable(slots, func(i, j int) bool {
		ni, ei := strconv.Atoi(slots[i])
		nj, ej := strconv.Atoi(slots[j])
		if ei == nil && ej == nil {
			return ni < nj
		}
		return slots[i] < slots[j]
	})
	for _, sk := range slots {
		n, err := strconv.Atoi(sk)
		if err != nil || n <= 0 {
			n = len(m.Lanes) + 1
		}
		role := firstNonEmpty(layerVal("lane_role", sk), strings.TrimSpace(p.Roles[sk]), "sample")
		var tgtProts []string
		if rawP := layerVal("target_proteins_json", sk); rawP != "" {
			_ = json.Unmarshal([]byte(rawP), &tgtProts)
		}
		var tgtSizes []float64
		if rawS := layerVal("target_sizes_json", sk); rawS != "" {
			_ = json.Unmarshal([]byte(rawS), &tgtSizes)
		}
		expSize := parseFloatOr(layerVal("expected_size", sk), 0)
		if len(tgtSizes) == 0 && expSize > 0 {
			tgtSizes = []float64{expSize}
		}
		m.Lanes = append(m.Lanes, GelLaneSlot{
			LaneNo:         n,
			SlotKey:        sk,
			Role:           role,
			SampleID:       strings.TrimSpace(p.Samples[sk]),
			GroupID:        strings.TrimSpace(wg[sk]),
			Label:          layerVal("lane_label", sk),
			LoadVolUL:      parseFloatOr(layerVal("load_vol_ul", sk), 0),
			LoadMass:       parseFloatOr(layerVal("load_mass", sk), 0),
			MassUnit:       firstNonEmpty(layerVal("mass_unit", sk), "ug"),
			PanelRef:       layerVal("panel_ref", sk),
			TargetProteins: tgtProts,
			TargetSizes:    tgtSizes,
			ExpectedSize:   expSize,
			ExpectedUnit:   firstNonEmpty(layerVal("expected_unit", sk), m.AxisUnit),
			Note:           layerVal("lane_note", sk),
		})
	}
	return m, true
}

// BuildPlateFromGelLanes serializes a GelLanesModel into a canonical plate@1 struct conforming to rack_1d & validatePlate.
func BuildPlateFromGelLanes(id, title string, m GelLanesModel) *Plate {
	if strings.TrimSpace(id) == "" {
		id = "plate-gel"
	}
	if strings.TrimSpace(title) == "" {
		title = firstNonEmpty(m.Title, "电泳凝胶泳道规划")
	}
	format := m.CombSlots
	if format < len(m.Lanes) {
		format = len(m.Lanes)
	}
	if format <= 0 {
		format = 8
	}
	p := &Plate{
		ID:       id,
		Kind:     "plate",
		Schema:   1,
		Title:    title,
		Format:   format,
		Topology: "rack_1d",
		Groups:   map[string][]string{},
		Samples:  map[string]string{},
		Roles:    map[string]string{},
		Layers: map[string]map[string]string{
			"container_subtype": {},
			"gel_kind":          {},
			"gel_percent":       {},
			"axis_unit":         {},
			"max_well_vol_ul":   {},
			"marker_name":       {},
			"ladder_marks_json": {},
			"lane_label":        {},
			"lane_role":         {},
			"load_vol_ul":       {},
			"load_mass":         {},
			"mass_unit":         {},
			"expected_size":        {},
			"expected_unit":        {},
			"panel_ref":            {},
			"target_proteins_json": {},
			"target_sizes_json":    {},
			"lane_note":            {},
		},
	}
	p.Layers["container_subtype"]["1"] = "gel_lanes"
	p.Layers["gel_kind"]["1"] = firstNonEmpty(m.GelKind, "sds_page")
	p.Layers["gel_percent"]["1"] = fmt.Sprintf("%.2f", m.GelPercent)
	p.Layers["axis_unit"]["1"] = firstNonEmpty(m.AxisUnit, "kDa")
	p.Layers["max_well_vol_ul"]["1"] = fmt.Sprintf("%.2f", m.MaxWellVolUL)
	if m.MarkerName != "" {
		p.Layers["marker_name"]["1"] = m.MarkerName
	}
	if len(m.LadderMarks) > 0 {
		if raw, err := json.Marshal(m.LadderMarks); err == nil {
			p.Layers["ladder_marks_json"]["1"] = string(raw)
		}
	}

	for i, lane := range m.Lanes {
		no := lane.LaneNo
		if no <= 0 {
			no = i + 1
		}
		sk := strings.TrimSpace(lane.SlotKey)
		if sk == "" {
			sk = strconv.Itoa(no)
		}
		p.Layers["container_subtype"][sk] = "gel_lanes"
		grp := strings.TrimSpace(lane.GroupID)
		if grp == "" {
			if strings.EqualFold(lane.Role, "ladder") {
				grp = "Marker"
			} else {
				grp = "Lanes"
			}
		}
		p.Groups[grp] = append(p.Groups[grp], sk)
		if strings.TrimSpace(lane.SampleID) != "" {
			p.Samples[sk] = strings.TrimSpace(lane.SampleID)
		}
		if strings.TrimSpace(lane.Role) != "" {
			r := strings.TrimSpace(lane.Role)
			p.Layers["lane_role"][sk] = r
			switch strings.ToLower(r) {
			case "ladder":
				p.Roles[sk] = "standard"
			case "sample", "blank", "vehicle", "positive_control", "negative_control", "standard", "ntc":
				p.Roles[sk] = r
			default:
				p.Roles[sk] = "sample"
			}
		}
		if strings.TrimSpace(lane.PanelRef) != "" {
			p.Layers["panel_ref"][sk] = strings.TrimSpace(lane.PanelRef)
		}
		if len(lane.TargetProteins) > 0 {
			if rawP, err := json.Marshal(lane.TargetProteins); err == nil {
				p.Layers["target_proteins_json"][sk] = string(rawP)
			}
		}
		if len(lane.TargetSizes) > 0 {
			if rawS, err := json.Marshal(lane.TargetSizes); err == nil {
				p.Layers["target_sizes_json"][sk] = string(rawS)
			}
		}
		if strings.TrimSpace(lane.Label) != "" {
			p.Layers["lane_label"][sk] = strings.TrimSpace(lane.Label)
		}
		if lane.LoadVolUL > 0 {
			p.Layers["load_vol_ul"][sk] = fmt.Sprintf("%.2f", lane.LoadVolUL)
		}
		if lane.LoadMass > 0 {
			p.Layers["load_mass"][sk] = fmt.Sprintf("%.2f", lane.LoadMass)
			if lane.MassUnit != "" {
				p.Layers["mass_unit"][sk] = lane.MassUnit
			}
		}
		if lane.ExpectedSize > 0 {
			p.Layers["expected_size"][sk] = fmt.Sprintf("%.2f", lane.ExpectedSize)
		}
		if lane.ExpectedUnit != "" {
			p.Layers["expected_unit"][sk] = lane.ExpectedUnit
		}
		if lane.Note != "" {
			p.Layers["lane_note"][sk] = lane.Note
		}
	}
	return p
}

// SerializeGelLanesToPlateData converts a GelLanesModel into an AsterML plate@1 data map.
func SerializeGelLanesToPlateData(id, title string, m GelLanesModel) map[string]any {
	p := BuildPlateFromGelLanes(id, title, m)
	layersOut := map[string]any{}
	for k, mp := range p.Layers {
		if len(mp) > 0 {
			layersOut[k] = mp
		}
	}
	out := map[string]any{
		"kind":     "plate",
		"id":       p.ID,
		"schema":   1,
		"title":    p.Title,
		"format":   p.Format,
		"topology": "rack_1d",
		"groups":   p.Groups,
		"layers":   layersOut,
	}
	if len(p.Samples) > 0 {
		out["samples"] = p.Samples
	}
	if len(p.Roles) > 0 {
		out["roles"] = p.Roles
	}
	return out
}

func parseFloatOr(s string, fallback float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return fallback
	}
	return v
}

func keysFromMap[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
