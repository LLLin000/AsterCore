package asterdoc

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ImageROIBox is a non-destructive normalized [0..1] region-of-interest overlay box.
// Adding or editing ROIs never modifies the original image bytes or its SHA-256 digest.
type ImageROIBox struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	ColorKey string  `json:"colorKey,omitempty"`
}

// ImagePanelSlot represents one image slot in a multi-condition Facet comparison matrix.
type ImagePanelSlot struct {
	SlotID        string        `json:"slotID"`
	SampleID      string        `json:"sampleID,omitempty"`
	Group         string        `json:"group,omitempty"`
	Condition     string        `json:"condition"`
	Timepoint     string        `json:"timepoint,omitempty"`
	Channel       string        `json:"channel"`
	FOVIndex      int           `json:"fovIndex,omitempty"`
	OrigName      string        `json:"origName,omitempty"`
	AssetPath     string        `json:"assetPath,omitempty"`
	SHA256        string        `json:"sha256,omitempty"`
	SizeBytes     int64         `json:"sizeBytes,omitempty"`
	WidthPx       int           `json:"widthPx,omitempty"`
	HeightPx      int           `json:"heightPx,omitempty"`
	UmPerPixel    float64       `json:"umPerPixel,omitempty"`
	ScaleBarUm    float64       `json:"scaleBarUm,omitempty"`
	ExposureMs    float64       `json:"exposureMs,omitempty"`
	Objective     string        `json:"objective,omitempty"`
	ROIs          []ImageROIBox `json:"rois,omitempty"`
	Status        string        `json:"status"` // "empty" | "captured" | "missing" | "abnormal"
	MissingReason string        `json:"missingReason,omitempty"`
	Confirmed     bool          `json:"confirmed,omitempty"`
}

// ImageCompareModel is the canonical SC-32 multi-condition image comparison model
// persisted via attachment@1 (`media_hint: "image_compare"`).
type ImageCompareModel struct {
	Title             string           `json:"title"`
	ContainerRef      string           `json:"containerRef,omitempty"`
	RowDimension      string           `json:"rowDimension,omitempty"` // "condition" | "sample"
	ColDimension      string           `json:"colDimension,omitempty"` // "channel" | "timepoint"
	Conditions        []string         `json:"conditions,omitempty"`
	Channels          []string         `json:"channels,omitempty"`
	DefaultScaleBarUm float64          `json:"defaultScaleBarUm,omitempty"`
	Slots             []ImagePanelSlot `json:"slots,omitempty"`
}

// ScaleBarRenderSpec defines the physical calibration geometry of a scale bar overlay.
type ScaleBarRenderSpec struct {
	ScaleBarUm  float64 `json:"scaleBarUm"`
	UmPerPixel  float64 `json:"umPerPixel"`
	BarPixels   float64 `json:"barPixels"`
	BarFraction float64 `json:"barFraction"`
	Valid       bool    `json:"valid"`
	Label       string  `json:"label"`
}

// ImageCompareDiagnostic reports missing calibration, exposure mismatch, or missing SHA-256.
type ImageCompareDiagnostic struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	SlotID   string `json:"slotID,omitempty"`
	Message  string `json:"message"`
}

// IsImageCompareAttachment reports whether an attachment@1 payload is an SC-32 image comparison panel.
func IsImageCompareAttachment(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "attachment" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(textValue(data, "media_hint")), "image_compare")
}

// ComputeScaleBarSpec calculates the calibrated physical scale bar length for a panel slot.
// The physical scale bar is bound strictly to UmPerPixel and WidthPx so images cannot be arbitrarily
// rescaled without reflecting physical dimensions.
func ComputeScaleBarSpec(slot ImagePanelSlot) ScaleBarRenderSpec {
	barUm := slot.ScaleBarUm
	if barUm <= 0 || slot.UmPerPixel <= 0 || slot.WidthPx <= 0 {
		return ScaleBarRenderSpec{
			ScaleBarUm: barUm,
			UmPerPixel: slot.UmPerPixel,
			Valid:      false,
			Label:      "未校准比例尺",
		}
	}
	barPx := barUm / slot.UmPerPixel
	frac := barPx / float64(slot.WidthPx)
	return ScaleBarRenderSpec{
		ScaleBarUm:  barUm,
		UmPerPixel:  slot.UmPerPixel,
		BarPixels:   barPx,
		BarFraction: frac,
		Valid:       frac > 0 && frac <= 1.0,
		Label:       fmt.Sprintf("%.0f µm", barUm),
	}
}

// ParseImageCompareFromAttachment parses an attachment@1 (`media_hint: image_compare`) into ImageCompareModel.
func ParseImageCompareFromAttachment(data map[string]any) (ImageCompareModel, bool) {
	if !IsImageCompareAttachment(data) {
		return ImageCompareModel{}, false
	}
	m := ImageCompareModel{
		Title:             firstNonEmpty(textValue(data, "title"), "多条件显微图像对照"),
		ContainerRef:      textValue(data, "container_ref"),
		RowDimension:      "condition",
		ColDimension:      "channel",
		DefaultScaleBarUm: 50,
	}
	condSeen := map[string]bool{}
	chanSeen := map[string]bool{}
	for idx, fm := range mapSlice(data["files"]) {
		cond := firstNonEmpty(textValue(fm, "condition"), textValue(fm, "group"), "Control")
		ch := firstNonEmpty(textValue(fm, "channel"), "Merge")
		if !condSeen[cond] {
			condSeen[cond] = true
			m.Conditions = append(m.Conditions, cond)
		}
		if !chanSeen[ch] {
			chanSeen[ch] = true
			m.Channels = append(m.Channels, ch)
		}
		if sb, ok := numericValue(fm["default_scale_bar_um"]); ok && sb > 0 {
			m.DefaultScaleBarUm = sb
		}
		if rd := textValue(fm, "row_dimension"); rd != "" {
			m.RowDimension = rd
		}
		if cd := textValue(fm, "col_dimension"); cd != "" {
			m.ColDimension = cd
		}

		var rois []ImageROIBox
		for rIdx, rm := range mapSlice(fm["rois"]) {
			x, _ := numericValue(rm["x"])
			y, _ := numericValue(rm["y"])
			w, _ := numericValue(rm["w"])
			h, _ := numericValue(rm["h"])
			rois = append(rois, ImageROIBox{
				ID:       firstNonEmpty(textValue(rm, "id"), fmt.Sprintf("roi-%d", rIdx+1)),
				Label:    firstNonEmpty(textValue(rm, "label"), fmt.Sprintf("ROI %d", rIdx+1)),
				X:        x,
				Y:        y,
				W:        w,
				H:        h,
				ColorKey: textValue(rm, "color_key"),
			})
		}

		status := strings.ToLower(strings.TrimSpace(textValue(fm, "status")))
		assetPath := firstNonEmpty(textValue(fm, "path"), textValue(fm, "asset_path"))
		if status == "" {
			if assetPath != "" {
				status = "captured"
			} else {
				status = "empty"
			}
		}
		scaleBarUm, _ := numericValue(fm["scale_bar_um"])
		if scaleBarUm <= 0 {
			scaleBarUm = m.DefaultScaleBarUm
		}
		umPx, _ := numericValue(fm["um_per_pixel"])
		expMs, _ := numericValue(fm["exposure_ms"])
		fovIdx := int(numOrZero(fm["fov_index"]))
		if fovIdx <= 0 {
			fovIdx = 1
		}

		m.Slots = append(m.Slots, ImagePanelSlot{
			SlotID:        firstNonEmpty(textValue(fm, "slot_id"), fmt.Sprintf("slot-%d", idx+1)),
			SampleID:      textValue(fm, "sample_id"),
			Group:         textValue(fm, "group"),
			Condition:     cond,
			Timepoint:     textValue(fm, "timepoint"),
			Channel:       ch,
			FOVIndex:      fovIdx,
			OrigName:      firstNonEmpty(textValue(fm, "name"), textValue(fm, "orig_name")),
			AssetPath:     assetPath,
			SHA256:        textValue(fm, "sha256"),
			SizeBytes:     int64(numOrZero(fm["size_bytes"])),
			WidthPx:       int(numOrZero(fm["width_px"])),
			HeightPx:      int(numOrZero(fm["height_px"])),
			UmPerPixel:    umPx,
			ScaleBarUm:    scaleBarUm,
			ExposureMs:    expMs,
			Objective:     textValue(fm, "objective"),
			ROIs:          rois,
			Status:        status,
			MissingReason: textValue(fm, "missing_reason"),
			Confirmed: func() bool {
				b, _ := fm["confirmed"].(bool)
				return b
			}(),
		})
	}
	return m, true
}

// SerializeImageCompareToAttachment encodes ImageCompareModel into a spec-valid attachment@1 map.
func SerializeImageCompareToAttachment(id, title string, m ImageCompareModel) map[string]any {
	if strings.TrimSpace(title) == "" {
		title = firstNonEmpty(m.Title, "多条件显微图像对照")
	}
	if m.DefaultScaleBarUm <= 0 {
		m.DefaultScaleBarUm = 50
	}
	files := make([]any, 0, len(m.Slots))
	for i, sl := range m.Slots {
		fm := map[string]any{
			"slot_id":    firstNonEmpty(sl.SlotID, fmt.Sprintf("slot-%d", i+1)),
			"condition":  sl.Condition,
			"channel":    sl.Channel,
			"fov_index":  max(1, sl.FOVIndex),
			"status":     firstNonEmpty(sl.Status, "empty"),
			"scale_bar_um": func() float64 {
				if sl.ScaleBarUm > 0 {
					return sl.ScaleBarUm
				}
				return m.DefaultScaleBarUm
			}(),
		}
		if i == 0 {
			fm["default_scale_bar_um"] = m.DefaultScaleBarUm
			if m.RowDimension != "" {
				fm["row_dimension"] = m.RowDimension
			}
			if m.ColDimension != "" {
				fm["col_dimension"] = m.ColDimension
			}
		}
		if sl.SampleID != "" {
			fm["sample_id"] = sl.SampleID
		}
		if sl.Group != "" {
			fm["group"] = sl.Group
		}
		if sl.Timepoint != "" {
			fm["timepoint"] = sl.Timepoint
		}
		if sl.OrigName != "" {
			fm["name"] = sl.OrigName
		}
		if sl.AssetPath != "" {
			fm["path"] = sl.AssetPath
		}
		if sl.SHA256 != "" {
			fm["sha256"] = sl.SHA256
		}
		if sl.SizeBytes > 0 {
			fm["size_bytes"] = sl.SizeBytes
		}
		if sl.WidthPx > 0 {
			fm["width_px"] = sl.WidthPx
		}
		if sl.HeightPx > 0 {
			fm["height_px"] = sl.HeightPx
		}
		if sl.UmPerPixel > 0 {
			fm["um_per_pixel"] = sl.UmPerPixel
		}
		if sl.ExposureMs > 0 {
			fm["exposure_ms"] = sl.ExposureMs
		}
		if sl.Objective != "" {
			fm["objective"] = sl.Objective
		}
		if sl.MissingReason != "" {
			fm["missing_reason"] = sl.MissingReason
		}
		if sl.Confirmed {
			fm["confirmed"] = true
		}
		if len(sl.ROIs) > 0 {
			rois := make([]any, 0, len(sl.ROIs))
			for _, r := range sl.ROIs {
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
			fm["rois"] = rois
		}
		files = append(files, fm)
	}
	scope := "step_evidence"
	out := map[string]any{
		"kind":           "attachment",
		"id":             id,
		"schema":         1,
		"title":          title,
		"scope":          scope,
		"slots_per_cell": max(1, len(m.Channels)),
		"media_hint":     "image_compare",
		"files":          files,
	}
	if strings.TrimSpace(m.ContainerRef) != "" {
		out["container_ref"] = strings.TrimSpace(m.ContainerRef)
	}
	return out
}

// ValidateImageCompare enforces scale-bar consistency, exposure-matching per channel,
// and SHA-256 provenance across all captured panels.
func ValidateImageCompare(m ImageCompareModel) []ImageCompareDiagnostic {
	var diags []ImageCompareDiagnostic
	var baseUmPx float64
	scaleMismatchReported := false
	expByChan := map[string]float64{}
	expMismatchChan := map[string]bool{}

	for _, sl := range m.Slots {
		if sl.Status != "captured" {
			continue
		}
		if strings.TrimSpace(sl.SHA256) == "" {
			diags = append(diags, ImageCompareDiagnostic{
				Code:     "IMG-SHA-MISSING",
				Severity: "error",
				SlotID:   sl.SlotID,
				Message:  fmt.Sprintf("图像槽 %s (%s · %s) 缺少原图 SHA-256 哈希校验记录", sl.SlotID, sl.Condition, sl.Channel),
			})
		}
		if sl.UmPerPixel <= 0 || sl.WidthPx <= 0 {
			diags = append(diags, ImageCompareDiagnostic{
				Code:     "IMG-SCALE-MISSING",
				Severity: "warning",
				SlotID:   sl.SlotID,
				Message:  fmt.Sprintf("图像槽 %s (%s · %s) 缺少物理像素标定 (µm/px)，无法生成准确比例尺", sl.SlotID, sl.Condition, sl.Channel),
			})
		} else {
			if baseUmPx == 0 {
				baseUmPx = sl.UmPerPixel
			} else if math.Abs(sl.UmPerPixel-baseUmPx) > 1e-4 && !scaleMismatchReported {
				scaleMismatchReported = true
				diags = append(diags, ImageCompareDiagnostic{
					Code:     "IMG-SCALE-MISMATCH",
					Severity: "warning",
					SlotID:   sl.SlotID,
					Message:  fmt.Sprintf("同一对照面板存在不同放大标定 (%.3f vs %.3f µm/px)，对比时请保持空间比例尺一致", baseUmPx, sl.UmPerPixel),
				})
			}
		}

		if sl.ExposureMs > 0 {
			if prev, ok := expByChan[sl.Channel]; !ok {
				expByChan[sl.Channel] = sl.ExposureMs
			} else if math.Abs(sl.ExposureMs-prev) > 0.5 && !expMismatchChan[sl.Channel] {
				expMismatchChan[sl.Channel] = true
				diags = append(diags, ImageCompareDiagnostic{
					Code:     "IMG-EXPOSURE-MISMATCH",
					Severity: "warning",
					SlotID:   sl.SlotID,
					Message:  fmt.Sprintf("通道 %s 不同组别曝光不一致 (%.1f ms vs %.1f ms)，严禁单独拉亮某组图像掩盖差异", sl.Channel, prev, sl.ExposureMs),
				})
			}
		}
	}

	sort.Slice(diags, func(i, j int) bool {
		if diags[i].Code != diags[j].Code {
			return diags[i].Code < diags[j].Code
		}
		return diags[i].SlotID < diags[j].SlotID
	})
	return diags
}
