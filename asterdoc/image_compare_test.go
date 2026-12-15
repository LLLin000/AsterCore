package asterdoc

import (
	"math"
	"testing"
)

func TestImageCompareRoundTripScaleBarAndIntegrityGuards(t *testing.T) {
	model := ImageCompareModel{
		Title:             "COL1 / OCN 免疫荧光多条件对照",
		Conditions:        []string{"Control", "Treatment"},
		Channels:          []string{"DAPI", "COL1", "OCN"},
		DefaultScaleBarUm: 50,
		Slots: []ImagePanelSlot{
			{SlotID: "ctrl-dapi", SampleID: "S01", Condition: "Control", Channel: "DAPI", FOVIndex: 1, OrigName: "ctrl_dapi.png", AssetPath: "./assets/blobs/ab/abcd.png", SHA256: "abcd1234", SizeBytes: 2400000, WidthPx: 1024, HeightPx: 1024, UmPerPixel: 0.5, ScaleBarUm: 50, ExposureMs: 120, Objective: "20x", Status: "captured", Confirmed: true, ROIs: []ImageROIBox{{ID: "roi-1", Label: "骨小梁 ROI", X: 0.2, Y: 0.25, W: 0.3, H: 0.3}}},
			{SlotID: "ctrl-col1", SampleID: "S01", Condition: "Control", Channel: "COL1", FOVIndex: 1, OrigName: "ctrl_col1.png", AssetPath: "./assets/blobs/cd/cdef.png", SHA256: "cdef5678", SizeBytes: 2500000, WidthPx: 1024, HeightPx: 1024, UmPerPixel: 0.5, ScaleBarUm: 50, ExposureMs: 200, Objective: "20x", Status: "captured", Confirmed: true},
			{SlotID: "ctrl-ocn", SampleID: "S01", Condition: "Control", Channel: "OCN", FOVIndex: 1, Status: "missing", MissingReason: "边缘脱片无有效视野"},
			{SlotID: "trt-dapi", SampleID: "S09", Condition: "Treatment", Channel: "DAPI", FOVIndex: 1, OrigName: "trt_dapi.png", AssetPath: "./assets/blobs/ef/ef01.png", SHA256: "ef019999", SizeBytes: 2300000, WidthPx: 1024, HeightPx: 1024, UmPerPixel: 0.5, ScaleBarUm: 50, ExposureMs: 120, Objective: "20x", Status: "captured"},
			{SlotID: "trt-col1", SampleID: "S09", Condition: "Treatment", Channel: "COL1", FOVIndex: 1, OrigName: "trt_col1.png", AssetPath: "./assets/blobs/12/1234.png", SHA256: "1234aaaa", SizeBytes: 2600000, WidthPx: 1024, HeightPx: 1024, UmPerPixel: 0.5, ScaleBarUm: 50, ExposureMs: 350, Objective: "20x", Status: "captured"}, // mismatched exposure!
			{SlotID: "trt-ocn", SampleID: "S09", Condition: "Treatment", Channel: "OCN", FOVIndex: 1, Status: "empty"},
		},
	}

	raw := SerializeImageCompareToAttachment("att-if", "COL1 / OCN 免疫荧光多条件对照", model)
	if err := specValidator("attachment")(raw); err != nil {
		t.Fatalf("SerializeImageCompareToAttachment failed attachment@1 validation: %v", err)
	}
	if !IsImageCompareAttachment(raw) {
		t.Fatal("expected IsImageCompareAttachment=true")
	}

	parsed, ok := ParseImageCompareFromAttachment(raw)
	if !ok || len(parsed.Slots) != 6 {
		t.Fatalf("ParseImageCompareFromAttachment ok=%v len=%d", ok, len(parsed.Slots))
	}

	// Scale bar physical calibration: 50 um at 0.5 um/px on 1024px wide image = 100 px = 100/1024 fraction
	sb := ComputeScaleBarSpec(parsed.Slots[0])
	if !sb.Valid || math.Abs(sb.BarPixels-100) > 1e-6 || math.Abs(sb.BarFraction-(100.0/1024.0)) > 1e-6 {
		t.Fatalf("unexpected scale bar spec: %+v", sb)
	}

	diags := ValidateImageCompare(parsed)
	hasExpMismatch := false
	for _, d := range diags {
		if d.Code == "IMG-EXPOSURE-MISMATCH" {
			hasExpMismatch = true
		}
	}
	if !hasExpMismatch {
		t.Fatalf("expected IMG-EXPOSURE-MISMATCH for 200ms vs 350ms on COL1, got %+v", diags)
	}

	// Uncalibrated image (UmPerPixel==0 or WidthPx==0) must NEVER emit fake quantitative scale bar geometry
	uncal := ComputeScaleBarSpec(ImagePanelSlot{SlotID: "no-cal", ScaleBarUm: 50, WidthPx: 1024, UmPerPixel: 0, Status: "captured"})
	if uncal.Valid || uncal.BarPixels != 0 || uncal.BarFraction != 0 || uncal.Label != "未校准比例尺" {
		t.Fatalf("uncalibrated slot must forbid fake scale bar, got %+v", uncal)
	}
	uncalModel := ImageCompareModel{
		Title: "未校准对照",
		Slots: []ImagePanelSlot{{SlotID: "s1", Condition: "Control", Channel: "COL1", ScaleBarUm: 50, WidthPx: 1024, UmPerPixel: 0, SHA256: "abc", Status: "captured"}},
	}
	diagsUncal := ValidateImageCompare(uncalModel)
	hasScaleMissing := false
	for _, d := range diagsUncal {
		if d.Code == "IMG-SCALE-MISSING" {
			hasScaleMissing = true
		}
	}
	if !hasScaleMissing {
		t.Fatalf("expected IMG-SCALE-MISSING diagnostic when UmPerPixel==0, got %+v", diagsUncal)
	}
}
