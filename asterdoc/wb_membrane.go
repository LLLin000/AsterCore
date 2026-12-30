package asterdoc

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// WBLadderBand represents one calibrated molecular weight marker band on a Western Blot membrane (kDa ONLY).
type WBLadderBand struct {
	KDa   float64 `json:"kda"`
	Rf    float64 `json:"rf"`
	Color string  `json:"color,omitempty"`
}

// WBTargetBand defines one target protein to probe after membrane cutting.
type WBTargetBand struct {
	ID               string  `json:"id"`
	Protein          string  `json:"protein"`
	ExpectedKDa      float64 `json:"expectedKDa"`
	PrimaryAntibody  string  `json:"primaryAntibody"`
	HostSpecies      string  `json:"hostSpecies"` // e.g. "Rabbit", "Mouse", "Goat"
	Dilution         string  `json:"dilution,omitempty"`
	IsLoadingControl bool    `json:"isLoadingControl,omitempty"`
}

// WBCutLine defines a horizontal scissor cut line on the membrane at CutKDa.
type WBCutLine struct {
	ID     string  `json:"id"`
	CutKDa float64 `json:"cutKDa"`
	Label  string  `json:"label,omitempty"`
}

// WBMembraneStrip is one physical membrane strip carved by CutLines, binding targets + per-strip ECL capture.
type WBMembraneStrip struct {
	StripID         string         `json:"stripID"`
	Label           string         `json:"label"`
	MinKDa          float64        `json:"minKDa"`
	MaxKDa          float64        `json:"maxKDa"`
	Extrapolated    bool           `json:"extrapolated,omitempty"` // Extends outside Marker Min/Max calibrated range
	TargetIDs       []string       `json:"targetIDs,omitempty"`
	PrimaryAntibody string         `json:"primaryAntibody,omitempty"`
	HostSpecies     string         `json:"hostSpecies,omitempty"`
	StripReprobe    bool           `json:"stripReprobe,omitempty"` // Explicit strip-and-reprobe workflow overrides same-host warning
	ECLSlot         ImagePanelSlot `json:"eclSlot"`
}

// WBMembraneIssue describes a cutting collision, antibody host conflict, or axis unit error on SC-30.
type WBMembraneIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	StripID  string `json:"stripID,omitempty"`
	TargetID string `json:"targetID,omitempty"`
	Blocking bool   `json:"blocking,omitempty"`
	Message  string `json:"message"`
}

// WBMembraneModel is the canonical SC-30 Western Blot membrane cutting & marker calibration model
// persisted via attachment@1 (`media_hint: "wb_membrane_cut"`, `scope: "step_evidence"`).
type WBMembraneModel struct {
	Title             string            `json:"title"`
	GelRef            string            `json:"gelRef,omitempty"`
	CalibrationSource string            `json:"calibrationSource,omitempty"` // "planned_from_gel" | "measured_marker_image"
	CalibratedMinKDa  float64           `json:"calibratedMinKDa,omitempty"`
	CalibratedMaxKDa  float64           `json:"calibratedMaxKDa,omitempty"`
	AxisUnit          string            `json:"axisUnit"` // Must strictly be "kDa"
	MarkerName        string            `json:"markerName,omitempty"`
	MarkerBands       []WBLadderBand    `json:"markerBands,omitempty"`
	Targets           []WBTargetBand    `json:"targets,omitempty"`
	CutLines          []WBCutLine       `json:"cutLines,omitempty"`
	Strips            []WBMembraneStrip `json:"strips,omitempty"`
}

// IsWBMembraneAttachment reports whether an attachment@1 payload is an SC-30 WB membrane cutting panel.
func IsWBMembraneAttachment(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "attachment" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(textValue(data, "media_hint")), "wb_membrane_cut")
}

// DefaultWBMembraneModel returns a non-colliding starter Western Blot cutting & probing plan (COL1A1 + Vinculin + GAPDH).
func DefaultWBMembraneModel() WBMembraneModel {
	gel := DefaultGelLanesModel("sds_page")
	return NewWBMembraneFromGel("", gel)
}

// NewWBMembraneFromGel constructs a linked SC-30 membrane cutting plan inheriting Marker calibration
// directly from an upstream SC-05 SDS-PAGE gel so gel Rf values match identically until measured image calibration overrides them.
func NewWBMembraneFromGel(gelID string, gel GelLanesModel) WBMembraneModel {
	var bands []WBLadderBand
	var minCal, maxCal float64
	for _, b := range gel.LadderMarks {
		if b.Size <= 0 {
			continue
		}
		col := "blue"
		if math.Abs(b.Size-70) < 1 {
			col = "red"
		} else if math.Abs(b.Size-25) < 1 {
			col = "green"
		}
		bands = append(bands, WBLadderBand{KDa: b.Size, Rf: b.Rf, Color: col})
		if minCal == 0 || b.Size < minCal {
			minCal = b.Size
		}
		if b.Size > maxCal {
			maxCal = b.Size
		}
	}
	src := "planned_from_gel"
	if strings.TrimSpace(gelID) == "" {
		src = "planned_marker"
	}
	m := WBMembraneModel{
		Title:             "Western Blot 裁膜与条带校准",
		GelRef:            strings.TrimSpace(gelID),
		CalibrationSource: src,
		CalibratedMinKDa:  minCal,
		CalibratedMaxKDa:  maxCal,
		AxisUnit:          "kDa",
		MarkerName:        firstNonEmpty(gel.MarkerName, "Prestained Protein Ladder"),
		MarkerBands:       bands,
		Targets: []WBTargetBand{
			{ID: "t-col1", Protein: "COL1A1", ExpectedKDa: 139, PrimaryAntibody: "Anti-COL1A1", HostSpecies: "Rabbit", Dilution: "1:1000"},
			{ID: "t-vinc", Protein: "Vinculin", ExpectedKDa: 117, PrimaryAntibody: "Anti-Vinculin", HostSpecies: "Mouse", Dilution: "1:5000", IsLoadingControl: true},
			{ID: "t-gapdh", Protein: "GAPDH", ExpectedKDa: 37, PrimaryAntibody: "Anti-GAPDH", HostSpecies: "Rabbit", Dilution: "1:5000", IsLoadingControl: true},
		},
		CutLines: []WBCutLine{
			{ID: "cut-1", CutKDa: 75, Label: "75 kDa 裁膜线"},
		},
	}
	AssignTargetsToStrips(&m)
	return m
}

// AssignTargetsToStrips partitions the kDa range using CutLines, binds each TargetBand by ExpectedKDa,
// and preserves any already-attached ECLSlot / StripReprobe settings matching StripID.
func AssignTargetsToStrips(m *WBMembraneModel) {
	if m == nil {
		return
	}
	existingByID := map[string]WBMembraneStrip{}
	for _, s := range m.Strips {
		existingByID[s.StripID] = s
	}

	cuts := append([]WBCutLine(nil), m.CutLines...)
	sort.SliceStable(cuts, func(i, j int) bool {
		return cuts[i].CutKDa > cuts[j].CutKDa
	})

	boundsHi := 250.0
	boundsLo := 10.0
	minCal, maxCal := m.CalibratedMinKDa, m.CalibratedMaxKDa
	for _, b := range m.MarkerBands {
		if minCal == 0 || b.KDa < minCal {
			minCal = b.KDa
		}
		if b.KDa > maxCal {
			maxCal = b.KDa
		}
		if b.KDa*1.3 > boundsHi {
			boundsHi = math.Ceil(b.KDa * 1.2)
		}
		if b.KDa > 0 && b.KDa*0.7 < boundsLo {
			boundsLo = math.Floor(b.KDa * 0.7)
		}
	}
	for _, tgt := range m.Targets {
		if tgt.ExpectedKDa*1.15 > boundsHi {
			boundsHi = math.Ceil(tgt.ExpectedKDa * 1.15)
		}
		if tgt.ExpectedKDa > 0 && tgt.ExpectedKDa*0.7 < boundsLo {
			boundsLo = math.Floor(tgt.ExpectedKDa * 0.7)
		}
	}
	m.CalibratedMinKDa = minCal
	m.CalibratedMaxKDa = maxCal

	type interval struct {
		minKDa float64
		maxKDa float64
	}
	var ranges []interval
	prevHi := boundsHi
	for _, c := range cuts {
		if c.CutKDa <= boundsLo || c.CutKDa >= prevHi {
			continue
		}
		ranges = append(ranges, interval{minKDa: c.CutKDa, maxKDa: prevHi})
		prevHi = c.CutKDa
	}
	ranges = append(ranges, interval{minKDa: boundsLo, maxKDa: prevHi})

	nextStrips := make([]WBMembraneStrip, 0, len(ranges))
	for idx, r := range ranges {
		sid := fmt.Sprintf("strip-%d", idx+1)
		prev := existingByID[sid]
		st := WBMembraneStrip{
			StripID:      sid,
			Label:        fmt.Sprintf("条带 #%d (%.0f–%.0f kDa)", idx+1, r.minKDa, r.maxKDa),
			MinKDa:       r.minKDa,
			MaxKDa:       r.maxKDa,
			Extrapolated: (minCal > 0 && r.minKDa < minCal) || (maxCal > 0 && r.maxKDa > maxCal),
			StripReprobe: prev.StripReprobe,
			ECLSlot:      prev.ECLSlot,
		}
		if st.ECLSlot.SlotID == "" {
			st.ECLSlot = ImagePanelSlot{
				SlotID:    sid + "-ecl",
				Condition: st.Label,
				Channel:   "ECL",
				FOVIndex:  1,
				Status:    "empty",
			}
		}
		var absList []string
		var hostList []string
		for _, tgt := range m.Targets {
			if tgt.ExpectedKDa >= r.minKDa && tgt.ExpectedKDa <= r.maxKDa {
				st.TargetIDs = append(st.TargetIDs, tgt.ID)
				if tgt.PrimaryAntibody != "" {
					absList = append(absList, tgt.PrimaryAntibody)
				}
				if tgt.HostSpecies != "" {
					hostList = append(hostList, tgt.HostSpecies)
				}
			}
		}
		st.PrimaryAntibody = strings.Join(absList, " + ")
		st.HostSpecies = strings.Join(hostList, " / ")
		st.ECLSlot.Condition = st.Label
		if len(st.TargetIDs) > 0 {
			st.ECLSlot.Channel = strings.Join(absList, "+")
		}
		nextStrips = append(nextStrips, st)
	}
	m.Strips = nextStrips
}

// ValidateWBMembrane checks strict kDa calibration, <5 kDa cut collision blocking, and same-strip same-host antibody conflict.
func ValidateWBMembrane(m WBMembraneModel) []WBMembraneIssue {
	var issues []WBMembraneIssue
	if strings.ToLower(strings.TrimSpace(m.AxisUnit)) != "kda" {
		issues = append(issues, WBMembraneIssue{
			Code:     "invalid_axis_unit",
			Severity: "error",
			Blocking: true,
			Message:  fmt.Sprintf("Western Blot 裁膜标尺仅允许 kDa，禁止使用 %q（不得混用 bp 或物理 mm）", m.AxisUnit),
		})
		return issues
	}

	var gelMarks []GelLadderBand
	for _, b := range m.MarkerBands {
		gelMarks = append(gelMarks, GelLadderBand{Size: b.KDa, Unit: "kDa", Rf: b.Rf})
	}
	targetByID := map[string]WBTargetBand{}
	for _, tgt := range m.Targets {
		targetByID[tgt.ID] = tgt
		for _, cut := range m.CutLines {
			dist := math.Abs(cut.CutKDa - tgt.ExpectedKDa)
			if dist < 5.0 {
				rfCut, okC := LogRfFromSize(gelMarks, cut.CutKDa)
				rfTgt, okT := LogRfFromSize(gelMarks, tgt.ExpectedKDa)
				rfHint := ""
				if okC && okT {
					rfHint = fmt.Sprintf("（对数迁移间距 ΔRf=%.3f）", math.Abs(rfCut-rfTgt))
				}
				issues = append(issues, WBMembraneIssue{
					Code:     "cut_band_collision",
					Severity: "warning",
					Blocking: false,
					TargetID: tgt.ID,
					Message:  fmt.Sprintf("裁膜风险提示：%.1f kDa 裁膜线距 %s (%.1f kDa) 仅 %.1f kDa%s，请结合实测 Marker 迁移位置谨慎下剪", cut.CutKDa, tgt.Protein, tgt.ExpectedKDa, dist, rfHint),
				})
			}
		}
	}

	for _, strip := range m.Strips {
		if strip.StripReprobe || len(strip.TargetIDs) < 2 {
			continue
		}
		hostOwners := map[string]string{}
		for _, tid := range strip.TargetIDs {
			tgt, ok := targetByID[tid]
			if !ok {
				continue
			}
			host := strings.ToLower(strings.TrimSpace(tgt.HostSpecies))
			if host == "" {
				continue
			}
			if prevProt, clash := hostOwners[host]; clash {
				issues = append(issues, WBMembraneIssue{
					Code:     "same_strip_host_conflict",
					Severity: "warning",
					Blocking: false,
					StripID:  strip.StripID,
					TargetID: tgt.ID,
					Message:  fmt.Sprintf("%s 中 %s 与 %s 同属 %s 宿主一抗：若同时孵育混合二抗将产生交叉信号（可采用洗脱重探、荧光双标差异或新增裁膜线分开）", strip.Label, prevProt, tgt.Protein, tgt.HostSpecies),
				})
			} else {
				hostOwners[host] = tgt.Protein
			}
		}
	}
	return issues
}

// HasBlockingWBMembraneIssue reports whether any WBMembraneIssue blocks freezing to Run.
func HasBlockingWBMembraneIssue(issues []WBMembraneIssue) (WBMembraneIssue, bool) {
	for _, it := range issues {
		if it.Blocking {
			return it, true
		}
	}
	return WBMembraneIssue{}, false
}

// ParseWBMembraneFromAttachment decodes a WBMembraneModel from an attachment@1 payload.
func ParseWBMembraneFromAttachment(data map[string]any) (WBMembraneModel, bool) {
	if !IsWBMembraneAttachment(data) {
		return WBMembraneModel{}, false
	}
	m := WBMembraneModel{
		Title:    firstNonEmpty(textValue(data, "title"), "Western Blot 裁膜与条带校准"),
		GelRef:   textValue(data, "container_ref"),
		AxisUnit: "kDa",
	}
	for _, fm := range mapSlice(data["files"]) {
		switch strings.TrimSpace(textValue(fm, "entry_type")) {
		case "meta":
			if au := textValue(fm, "axis_unit"); au != "" {
				m.AxisUnit = au
			}
			m.CalibrationSource = textValue(fm, "calibration_source")
			if mn, ok := numericValue(fm["calibrated_min_kda"]); ok {
				m.CalibratedMinKDa = mn
			}
			if mx, ok := numericValue(fm["calibrated_max_kda"]); ok {
				m.CalibratedMaxKDa = mx
			}
			m.MarkerName = textValue(fm, "marker_name")
			if rawBands := textValue(fm, "marker_bands_json"); rawBands != "" {
				_ = json.Unmarshal([]byte(rawBands), &m.MarkerBands)
			}
		case "target":
			kda, _ := numericValue(fm["expected_kda"])
			lc, _ := fm["is_loading_control"].(bool)
			m.Targets = append(m.Targets, WBTargetBand{
				ID:               textValue(fm, "id"),
				Protein:          textValue(fm, "protein"),
				ExpectedKDa:      kda,
				PrimaryAntibody:  textValue(fm, "primary_antibody"),
				HostSpecies:      textValue(fm, "host_species"),
				Dilution:         textValue(fm, "dilution"),
				IsLoadingControl: lc,
			})
		case "cut_line":
			cutVal, _ := numericValue(fm["cut_kda"])
			m.CutLines = append(m.CutLines, WBCutLine{
				ID:     textValue(fm, "id"),
				CutKDa: cutVal,
				Label:  textValue(fm, "label"),
			})
		case "strip":
			minKDa, _ := numericValue(fm["min_kda"])
			maxKDa, _ := numericValue(fm["max_kda"])
			extrap, _ := fm["extrapolated"].(bool)
			reprobe, _ := fm["strip_reprobe"].(bool)
			slot := parseWBSlotMap(fm)
			m.Strips = append(m.Strips, WBMembraneStrip{
				StripID:         textValue(fm, "strip_id"),
				Label:           textValue(fm, "label"),
				MinKDa:          minKDa,
				MaxKDa:          maxKDa,
				Extrapolated:    extrap,
				TargetIDs:       wbStringSlice(fm["target_ids"]),
				PrimaryAntibody: textValue(fm, "primary_antibody"),
				HostSpecies:     textValue(fm, "host_species"),
				StripReprobe:    reprobe,
				ECLSlot:         slot,
			})
		}
	}
	if len(m.Strips) == 0 && (len(m.Targets) > 0 || len(m.CutLines) > 0) {
		AssignTargetsToStrips(&m)
	}
	return m, true
}

func parseWBSlotMap(fm map[string]any) ImagePanelSlot {
	slot := ImagePanelSlot{
		SlotID:        firstNonEmpty(textValue(fm, "slot_id"), textValue(fm, "strip_id")+"-ecl"),
		Condition:     textValue(fm, "label"),
		Channel:       firstNonEmpty(textValue(fm, "channel"), "ECL"),
		FOVIndex:      1,
		OrigName:      textValue(fm, "orig_name"),
		AssetPath:     textValue(fm, "asset_path"),
		SHA256:        textValue(fm, "sha256"),
		Status:        firstNonEmpty(textValue(fm, "status"), "empty"),
		MissingReason: textValue(fm, "missing_reason"),
	}
	if sb, ok := numericValue(fm["size_bytes"]); ok {
		slot.SizeBytes = int64(sb)
	}
	if wp, ok := numericValue(fm["width_px"]); ok {
		slot.WidthPx = int(wp)
	}
	if hp, ok := numericValue(fm["height_px"]); ok {
		slot.HeightPx = int(hp)
	}
	if exp, ok := numericValue(fm["exposure_ms"]); ok {
		slot.ExposureMs = exp
	}
	if conf, ok := fm["confirmed"].(bool); ok {
		slot.Confirmed = conf
	}
	if rawROIs := fm["rois"]; rawROIs != nil {
		for _, rm := range mapSlice(rawROIs) {
			x, _ := numericValue(rm["x"])
			y, _ := numericValue(rm["y"])
			w, _ := numericValue(rm["w"])
			h, _ := numericValue(rm["h"])
			slot.ROIs = append(slot.ROIs, ImageROIBox{
				ID:       textValue(rm, "id"),
				Label:    textValue(rm, "label"),
				X:        x,
				Y:        y,
				W:        w,
				H:        h,
				ColorKey: textValue(rm, "color_key"),
			})
		}
	}
	return slot
}

func wbStringSlice(v any) []string {
	switch arr := v.(type) {
	case []string:
		return append([]string(nil), arr...)
	case []any:
		out := make([]string, 0, len(arr))
		for _, x := range arr {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// SerializeWBMembraneToAttachment encodes a WBMembraneModel into a valid attachment@1 YAML map.
func SerializeWBMembraneToAttachment(id, title string, m WBMembraneModel) map[string]any {
	if strings.TrimSpace(id) == "" {
		id = "attachment-wb"
	}
	if strings.TrimSpace(title) == "" {
		title = firstNonEmpty(m.Title, "Western Blot 裁膜与条带校准")
	}
	var files []any
	meta := map[string]any{
		"entry_type": "meta",
		"axis_unit":  firstNonEmpty(m.AxisUnit, "kDa"),
	}
	if m.CalibrationSource != "" {
		meta["calibration_source"] = m.CalibrationSource
	}
	if m.CalibratedMinKDa > 0 {
		meta["calibrated_min_kda"] = m.CalibratedMinKDa
	}
	if m.CalibratedMaxKDa > 0 {
		meta["calibrated_max_kda"] = m.CalibratedMaxKDa
	}
	if m.MarkerName != "" {
		meta["marker_name"] = m.MarkerName
	}
	if len(m.MarkerBands) > 0 {
		if raw, err := json.Marshal(m.MarkerBands); err == nil {
			meta["marker_bands_json"] = string(raw)
		}
	}
	files = append(files, meta)

	for _, tgt := range m.Targets {
		files = append(files, map[string]any{
			"entry_type":         "target",
			"id":                 tgt.ID,
			"protein":            tgt.Protein,
			"expected_kda":       tgt.ExpectedKDa,
			"primary_antibody":   tgt.PrimaryAntibody,
			"host_species":       tgt.HostSpecies,
			"dilution":           tgt.Dilution,
			"is_loading_control": tgt.IsLoadingControl,
		})
	}
	for _, cut := range m.CutLines {
		files = append(files, map[string]any{
			"entry_type": "cut_line",
			"id":         cut.ID,
			"cut_kda":    cut.CutKDa,
			"label":      cut.Label,
		})
	}
	for _, st := range m.Strips {
		sm := map[string]any{
			"entry_type":       "strip",
			"strip_id":         st.StripID,
			"label":            st.Label,
			"min_kda":          st.MinKDa,
			"max_kda":          st.MaxKDa,
			"extrapolated":     st.Extrapolated,
			"target_ids":       st.TargetIDs,
			"primary_antibody": st.PrimaryAntibody,
			"host_species":     st.HostSpecies,
			"strip_reprobe":    st.StripReprobe,
			"slot_id":          st.ECLSlot.SlotID,
			"channel":          st.ECLSlot.Channel,
			"status":           firstNonEmpty(st.ECLSlot.Status, "empty"),
		}
		if st.ECLSlot.AssetPath != "" {
			sm["asset_path"] = st.ECLSlot.AssetPath
		}
		if st.ECLSlot.SHA256 != "" {
			sm["sha256"] = st.ECLSlot.SHA256
		}
		if st.ECLSlot.SizeBytes > 0 {
			sm["size_bytes"] = st.ECLSlot.SizeBytes
		}
		if st.ECLSlot.OrigName != "" {
			sm["orig_name"] = st.ECLSlot.OrigName
		}
		if st.ECLSlot.WidthPx > 0 {
			sm["width_px"] = st.ECLSlot.WidthPx
		}
		if st.ECLSlot.HeightPx > 0 {
			sm["height_px"] = st.ECLSlot.HeightPx
		}
		if st.ECLSlot.ExposureMs > 0 {
			sm["exposure_ms"] = st.ECLSlot.ExposureMs
		}
		if st.ECLSlot.Confirmed {
			sm["confirmed"] = true
		}
		if len(st.ECLSlot.ROIs) > 0 {
			var rois []any
			for _, r := range st.ECLSlot.ROIs {
				rois = append(rois, map[string]any{
					"id":        r.ID,
					"label":     r.Label,
					"x":         r.X,
					"y":         r.Y,
					"w":         r.W,
					"h":         r.H,
					"color_key": r.ColorKey,
				})
			}
			sm["rois"] = rois
		}
		files = append(files, sm)
	}

	out := map[string]any{
		"kind":       "attachment",
		"id":         id,
		"schema":     1,
		"title":      title,
		"scope":      "step_evidence",
		"media_hint": "wb_membrane_cut",
		"files":      files,
	}
	if strings.TrimSpace(m.GelRef) != "" {
		out["container_ref"] = strings.TrimSpace(m.GelRef)
	}
	return out
}
