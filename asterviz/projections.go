package asterviz

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RatioSegmentData describes one proportional segment of a dilution or multi-component
// ratio bar, preserving true volumetric fractions without inflating trace volumes.
type RatioSegmentData struct {
	ID                  string
	Label               string
	VolumeText          string
	PctText             string
	Fraction            float64 // Exact proportion in [0, 1]
	IsStock             bool
	IsTrace             bool   // True when Fraction > 0 && Fraction < 0.02 (<2% precision red line)
	NonProportionalNote string // Explicit note when rendered as a minimum hairline mark
}

// RatioProjectionData holds the pure-Go semantic projection model for single-step
// dilution and reagent prep across all 4 densities (Micro / Compact / Body / Operate).
type RatioProjectionData struct {
	Title          string
	RatioLabel     string
	RatioValue     float64
	RatioOptions   []string
	TargetVolML    float64
	TargetVolText  string
	StockVolUL     float64
	StockVolText   string
	DiluentVolUL   float64
	DiluentVolText string
	FormulaShort   string
	FormulaLaw     string
	ConstraintText string
	ConstraintOK   bool
	Segments       []RatioSegmentData
	MinVolML       float64
	MaxVolML       float64
	StepVolML      float64
}

// AllocationMarkerSpec describes one marker column in an aligned sample-allocation matrix.
// Semantic color encodes Marker (ToneIndex), never per-sample rainbow.
type AllocationMarkerSpec struct {
	ID        string
	Label     string
	ToneIndex int // 0=slate-blue, 1=sage-teal, 2=warm-amber
}

// AllocationMatrixData holds the pure-Go semantic projection model for sample × marker
// slide/assay allocation across all 4 densities.
// Scientific invariant: Controls live in a dedicated row (ControlSlides = len(Markers) when
// IncludeControlPerMarker is true) and are NEVER duplicated onto individual sample rows.
type AllocationMatrixData struct {
	Title                   string
	Samples                 []string
	Markers                 []AllocationMarkerSpec
	IncludeControlPerMarker bool
	ControlLabels           []string
	SelectedSample          string
	AssaySlides             int
	ControlSlides           int
	TotalSlides             int
	MinSamples              int
	MaxSamples              int
}

// TimelineMilestone represents a single step or checkpoint on a horizontal timing strip.
type TimelineMilestone struct {
	Label        string
	DurationText string
	Note         string
	Active       bool
}

// TimelineStripData holds the pure-Go semantic projection model for step timing.
type TimelineStripData struct {
	Title             string
	TotalDurationText string
	Milestones        []TimelineMilestone
}

// BuildRatioProjection derives RatioProjectionData deterministically from an InteractiveScene.
// It supports both Gallery scenes (target_vol / ratio_denom) and general dilution scenes
// (replicates / well_vol / overage / prep_vol / stock_vol).
func BuildRatioProjection(sc *InteractiveScene) RatioProjectionData {
	out := RatioProjectionData{
		Title:          "Antibody master mix",
		RatioValue:     200,
		RatioLabel:     "1:200",
		RatioOptions:   []string{"1:100", "1:200", "1:500"},
		TargetVolML:    1.92,
		FormulaLaw:     "C₁V₁ = C₂V₂",
		ConstraintText: "Fits 5 mL tube",
		ConstraintOK:   true,
		MinVolML:       0.48,
		MaxVolML:       5.0,
		StepVolML:      0.24,
	}
	if sc == nil {
		return finalizeRatioProjection(out)
	}
	if strings.TrimSpace(sc.Spec.Title) != "" {
		out.Title = sc.Spec.Title
	}

	if tv, ok := sc.State["target_vol"]; ok {
		if f, fok := toFloat64(tv.Value); fok && f > 0 {
			out.TargetVolML = f
		}
		if tv.Min > 0 {
			out.MinVolML = tv.Min
		}
		if tv.Max > 0 {
			out.MaxVolML = tv.Max
		}
		if tv.Step > 0 {
			out.StepVolML = tv.Step
		}
	} else if inp, ok := sc.Inputs["target_vol"]; ok && inp.Value > 0 {
		out.TargetVolML = inp.Value
		if inp.Min > 0 {
			out.MinVolML = inp.Min
		}
		if inp.Max > 0 {
			out.MaxVolML = inp.Max
		}
		if inp.Step > 0 {
			out.StepVolML = inp.Step
		}
	} else if d, ok := findDerivedResult(sc, "prep_vol"); ok && d.Value > 0 {
		out.TargetVolML = d.Value
	} else if d, ok := findDerivedResult(sc, "total_vol"); ok && d.Value > 0 {
		out.TargetVolML = d.Value
	}

	if rd, ok := sc.State["ratio_denom"]; ok {
		switch v := rd.Value.(type) {
		case string:
			if parsed := parseRatioDenom(v); parsed > 0 {
				out.RatioValue = parsed
			}
		default:
			if f, fok := toFloat64(v); fok && f > 0 {
				out.RatioValue = f
			}
		}
		if len(rd.Options) > 0 {
			out.RatioOptions = append([]string(nil), rd.Options...)
		}
	} else if inp, ok := sc.Inputs["ratio_denom"]; ok && inp.Value > 0 {
		out.RatioValue = inp.Value
	}

	if len(sc.Constraints) > 0 {
		out.ConstraintText = sc.Constraints[0].Label
		out.ConstraintOK = sc.Constraints[0].Passed
	}

	return finalizeRatioProjection(out)
}

func finalizeRatioProjection(out RatioProjectionData) RatioProjectionData {
	if out.RatioValue <= 1 {
		out.RatioValue = 200
	}
	if out.TargetVolML <= 0 {
		out.TargetVolML = 1.92
	}
	out.RatioLabel = fmt.Sprintf("1:%.0f", out.RatioValue)
	out.FormulaShort = fmt.Sprintf("V_stock = V_total / %.0f", out.RatioValue)

	totalUL := out.TargetVolML * 1000.0
	out.StockVolUL = totalUL / out.RatioValue
	out.DiluentVolUL = totalUL - out.StockVolUL
	if out.DiluentVolUL < 0 {
		out.DiluentVolUL = 0
	}

	out.TargetVolText = fmt.Sprintf("%.2f mL", out.TargetVolML)
	out.StockVolText = formatULSmart(out.StockVolUL)
	out.DiluentVolText = formatULSmart(out.DiluentVolUL)

	stockFrac := out.StockVolUL / totalUL
	if stockFrac < 0 {
		stockFrac = 0
	}
	if stockFrac > 1 {
		stockFrac = 1
	}
	diluentFrac := 1.0 - stockFrac
	isTrace := stockFrac > 0 && stockFrac < 0.02
	note := ""
	if isTrace {
		note = "non-proportional hairline mark"
	}

	out.Segments = []RatioSegmentData{
		{
			ID:                  "stock",
			Label:               "Ab stock",
			VolumeText:          out.StockVolText,
			PctText:             fmt.Sprintf("%.2f%%", stockFrac*100.0),
			Fraction:            stockFrac,
			IsStock:             true,
			IsTrace:             isTrace,
			NonProportionalNote: note,
		},
		{
			ID:         "diluent",
			Label:      "Diluent",
			VolumeText: out.DiluentVolText,
			PctText:    fmt.Sprintf("%.2f%%", diluentFrac*100.0),
			Fraction:   diluentFrac,
			IsStock:    false,
		},
	}
	return out
}

func formatULSmart(ul float64) string {
	rounded1 := math.Round(ul*10.0) / 10.0
	if math.Abs(ul-rounded1) < 0.005 {
		return fmt.Sprintf("%.1f μL", rounded1)
	}
	return fmt.Sprintf("%.2f μL", ul)
}

func parseRatioDenom(raw string) float64 {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, ":"); idx >= 0 {
		s = s[idx+1:]
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return v
}

func findDerivedResult(sc *InteractiveScene, id string) (DerivedResult, bool) {
	for _, d := range sc.Derived {
		if d.ID == id {
			return d, true
		}
	}
	return DerivedResult{}, false
}

// BuildAllocationProjection derives AllocationMatrixData deterministically from an InteractiveScene.
func BuildAllocationProjection(sc *InteractiveScene) AllocationMatrixData {
	sampleCount := 6
	markerCount := 2
	includeCtrl := true
	selectedSample := "S01"
	title := "Sample & marker allocation"
	minSamples := 2
	maxSamples := 12

	if sc != nil {
		if strings.TrimSpace(sc.Spec.Title) != "" {
			title = sc.Spec.Title
		}
		if st, ok := sc.State["sample_count"]; ok {
			if f, fok := toFloat64(st.Value); fok && f >= 1 {
				sampleCount = int(math.Round(f))
			}
			if st.Min >= 1 {
				minSamples = int(math.Round(st.Min))
			}
			if st.Max >= 1 {
				maxSamples = int(math.Round(st.Max))
			}
		} else if inp, ok := sc.Inputs["sample_count"]; ok && inp.Value >= 1 {
			sampleCount = int(math.Round(inp.Value))
		}
		if st, ok := sc.State["marker_count"]; ok {
			if f, fok := toFloat64(st.Value); fok && f >= 1 {
				markerCount = int(math.Round(f))
			}
		} else if inp, ok := sc.Inputs["marker_count"]; ok && inp.Value >= 1 {
			markerCount = int(math.Round(inp.Value))
		}
		if st, ok := sc.State["include_control"]; ok {
			if b, bok := st.Value.(bool); bok {
				includeCtrl = b
			}
		}
		if st, ok := sc.State["selected_sample"]; ok {
			if s, sok := st.Value.(string); sok && strings.TrimSpace(s) != "" {
				selectedSample = strings.TrimSpace(s)
			}
		}
	}

	if sampleCount < 1 {
		sampleCount = 1
	}
	if markerCount < 1 {
		markerCount = 1
	}
	if markerCount > 3 {
		markerCount = 3
	}

	samples := make([]string, sampleCount)
	selectedValid := false
	for i := 0; i < sampleCount; i++ {
		id := fmt.Sprintf("S%02d", i+1)
		samples[i] = id
		if id == selectedSample {
			selectedValid = true
		}
	}
	if !selectedValid && len(samples) > 0 {
		selectedSample = samples[0]
	}

	markers := make([]AllocationMarkerSpec, markerCount)
	ctrlLabels := make([]string, 0, markerCount)
	for i := 0; i < markerCount; i++ {
		markers[i] = AllocationMarkerSpec{
			ID:        fmt.Sprintf("M%d", i+1),
			Label:     fmt.Sprintf("Marker %d", i+1),
			ToneIndex: i % 3,
		}
		if includeCtrl {
			ctrlLabels = append(ctrlLabels, fmt.Sprintf("Ctrl M%d", i+1))
		}
	}

	assaySlides := sampleCount * markerCount
	ctrlSlides := 0
	if includeCtrl {
		ctrlSlides = markerCount
	}

	return AllocationMatrixData{
		Title:                   title,
		Samples:                 samples,
		Markers:                 markers,
		IncludeControlPerMarker: includeCtrl,
		ControlLabels:           ctrlLabels,
		SelectedSample:          selectedSample,
		AssaySlides:             assaySlides,
		ControlSlides:           ctrlSlides,
		TotalSlides:             assaySlides + ctrlSlides,
		MinSamples:              minSamples,
		MaxSamples:              maxSamples,
	}
}

// NewDilutionGalleryScene creates an authoritative InteractiveScene for Slice 01
// (1.92 mL antibody master mix at 1:200 dilution) backed by SciMath formulas.
func NewDilutionGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-ab-dilution",
  "title": "Antibody master mix",
  "state": [
    {"id": "target_vol", "label": "Target volume", "type": "quantity", "value": 1.92, "unit": "mL", "min": 0.48, "max": 5.0, "step": 0.24},
    {"id": "ratio_denom", "label": "Dilution ratio", "type": "enum", "value": "200", "options": ["100", "200", "500"]}
  ],
  "derived": [
    {"id": "stock_vol", "label": "Ab stock", "expr": "target_vol / ratio_denom", "unit": "uL"},
    {"id": "diluent_vol", "label": "Diluent", "expr": "target_vol - (target_vol / ratio_denom)", "unit": "uL"}
  ],
  "constraints": [
    {"id": "tube_cap", "label": "Fits 5 mL tube", "expr": "target_vol <= 5 mL", "severity": "warning"}
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-ab-dilution", []byte(spec))
	return sc
}

// NewAllocationGalleryScene creates an authoritative InteractiveScene for Slice 02
// (6 samples × 2 markers + 2 marker-level controls = 14 slides).
func NewAllocationGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-sample-alloc",
  "title": "Sample & marker allocation",
  "state": [
    {"id": "sample_count", "label": "Samples", "type": "number", "value": 6, "min": 2, "max": 12, "step": 1},
    {"id": "marker_count", "label": "Markers", "type": "number", "value": 2, "min": 1, "max": 3, "step": 1},
    {"id": "include_control", "label": "Control per marker", "type": "bool", "value": true},
    {"id": "selected_sample", "label": "Selected sample", "type": "selection", "value": "S01", "ephemeral": true}
  ],
  "derived": [
    {"id": "assay_slides", "label": "Assay slides", "expr": "sample_count * marker_count", "unit": ""},
    {"id": "ctrl_slides", "label": "Control slides", "expr": "include_control ? marker_count : 0", "unit": ""},
    {"id": "total_slides", "label": "Total slides", "expr": "assay_slides + ctrl_slides", "unit": ""}
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-sample-alloc", []byte(spec))
	return sc
}

// DefaultStainingTimeline returns the 3-milestone Timing strip used in Slice 03 Manuscript.
func DefaultStainingTimeline() TimelineStripData {
	return TimelineStripData{
		Title:             "Timing",
		TotalDurationText: "15 h total",
		Milestones: []TimelineMilestone{
			{Label: "Blocking", DurationText: "60 min", Note: "RT · 5% BSA", Active: true},
			{Label: "Primary Ab", DurationText: "12 h", Note: "4 °C · humidified", Active: true},
			{Label: "Wash + 2° Ab", DurationText: "90 min", Note: "Protect from light", Active: false},
		},
	}
}
