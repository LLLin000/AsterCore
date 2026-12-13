package asterviz

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// --- B. Multi-Component Prep ---

// MultiComponentItem describes one component in a multi-reagent mix.
type MultiComponentItem struct {
	ID         string
	Name       string
	StockLabel string
	VolumeText string
	PctText    string
	Fraction   float64
	IsTrace    bool
	ToneIndex  int
}

// MultiComponentProjectionData holds the pure-Go projection model for Family B.
type MultiComponentProjectionData struct {
	Title        string
	TotalVolML   float64
	TotalVolText string
	FormulaNote  string
	Items        []MultiComponentItem
	Segments     []RatioSegmentData
	MinVolML     float64
	MaxVolML     float64
	StepVolML    float64
}

// BuildMultiComponentProjection derives MultiComponentProjectionData deterministically from an InteractiveScene.
func BuildMultiComponentProjection(sc *InteractiveScene) MultiComponentProjectionData {
	totalML := 5.0
	minML := 1.0
	maxML := 20.0
	stepML := 1.0
	title := "Blocking & permeabilization buffer"

	if sc != nil {
		if strings.TrimSpace(sc.Spec.Title) != "" {
			title = sc.Spec.Title
		}
		if st, ok := sc.State["multi_total_vol"]; ok {
			if f, fok := toFloat64(st.Value); fok && f > 0 {
				totalML = f
			}
			if st.Min > 0 {
				minML = st.Min
			}
			if st.Max > 0 {
				maxML = st.Max
			}
			if st.Step > 0 {
				stepML = st.Step
			}
		}
	}

	type rawPart struct {
		id    string
		name  string
		stock string
		frac  float64
		tone  int
	}
	parts := []rawPart{
		{id: "buf", name: "10× PBS Buffer", stock: "10× stock → 1×", frac: 0.10, tone: 0},
		{id: "bsa", name: "BSA 10%", stock: "10% → 0.5%", frac: 0.05, tone: 1},
		{id: "triton", name: "Triton X-100 10%", stock: "10% → 0.05%", frac: 0.005, tone: 2},
		{id: "water", name: "ddH₂O", stock: "Solvent balance", frac: 0.845, tone: 3},
	}

	items := make([]MultiComponentItem, 0, len(parts))
	segs := make([]RatioSegmentData, 0, len(parts))
	for _, p := range parts {
		volML := totalML * p.frac
		volTxt := fmt.Sprintf("%.2f mL", volML)
		if volML < 0.5 {
			volTxt = formatULSmart(volML * 1000.0)
		}
		pctTxt := fmt.Sprintf("%.2f%%", p.frac*100.0)
		isTrace := p.frac > 0 && p.frac < 0.02
		note := ""
		if isTrace {
			note = "non-proportional hairline mark"
		}
		items = append(items, MultiComponentItem{
			ID:         p.id,
			Name:       p.name,
			StockLabel: p.stock,
			VolumeText: volTxt,
			PctText:    pctTxt,
			Fraction:   p.frac,
			IsTrace:    isTrace,
			ToneIndex:  p.tone,
		})
		segs = append(segs, RatioSegmentData{
			ID:                  p.id,
			Label:               p.name,
			VolumeText:          volTxt,
			PctText:             pctTxt,
			Fraction:            p.frac,
			IsStock:             p.id != "water",
			IsTrace:             isTrace,
			NonProportionalNote: note,
		})
	}

	return MultiComponentProjectionData{
		Title:        title,
		TotalVolML:   totalML,
		TotalVolText: fmt.Sprintf("%.2f mL", totalML),
		FormulaNote:  "Sum of component volumes = target working volume",
		Items:        items,
		Segments:     segs,
		MinVolML:     minML,
		MaxVolML:     maxML,
		StepVolML:    stepML,
	}
}

// NewMultiComponentGalleryScene creates an InteractiveScene for Family B.
func NewMultiComponentGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-multicomp-mix",
  "title": "Blocking & permeabilization buffer",
  "state": [
    {"id": "multi_total_vol", "label": "Total volume", "type": "quantity", "value": 5.0, "unit": "mL", "min": 1.0, "max": 20.0, "step": 1.0}
  ],
  "derived": [
    {"id": "buf_vol", "label": "10x PBS", "expr": "multi_total_vol * 0.1", "unit": "uL"},
    {"id": "bsa_vol", "label": "BSA 10%", "expr": "multi_total_vol * 0.05", "unit": "uL"},
    {"id": "triton_vol", "label": "Triton X-100 10%", "expr": "multi_total_vol * 0.005", "unit": "uL"},
    {"id": "water_vol", "label": "ddH2O", "expr": "multi_total_vol * 0.845", "unit": "mL"}
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-multicomp-mix", []byte(spec))
	return sc
}

// --- C. Serial Dilution Ladder ---

// LadderStepData describes one step in a serial dilution progression.
type LadderStepData struct {
	Index         int
	Label         string
	ConcValue     float64
	ConcText      string
	TransferText  string
	TotalVolText  string
	IntensityNorm float64 // Log-normalized intensity in [0.12, 1.0]
}

// DilutionLadderProjectionData holds the pure-Go projection model for Family C.
type DilutionLadderProjectionData struct {
	Title        string
	StartConc    float64
	Unit         string
	FoldFactor   float64
	FoldOptions  []string
	StepCount    int
	MinSteps     int
	MaxSteps     int
	TransferUL   float64
	FinalVolUL   float64
	RangeSummary string
	Steps        []LadderStepData
}

// BuildDilutionLadderProjection derives DilutionLadderProjectionData deterministically from an InteractiveScene.
func BuildDilutionLadderProjection(sc *InteractiveScene) DilutionLadderProjectionData {
	title := "Serial dilution ladder"
	startConc := 100.0
	unit := "μM"
	fold := 2.0
	stepsN := 6
	minSteps := 4
	maxSteps := 8
	transferUL := 100.0
	foldOpts := []string{"2", "5", "10"}

	if sc != nil {
		if strings.TrimSpace(sc.Spec.Title) != "" {
			title = sc.Spec.Title
		}
		if st, ok := sc.State["fold_factor"]; ok {
			switch v := st.Value.(type) {
			case string:
				if f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "x"), 64); err == nil && f > 1 {
					fold = f
				}
			default:
				if f, fok := toFloat64(v); fok && f > 1 {
					fold = f
				}
			}
			if len(st.Options) > 0 {
				foldOpts = append([]string(nil), st.Options...)
			}
		}
		if st, ok := sc.State["ladder_steps"]; ok {
			if f, fok := toFloat64(st.Value); fok && f >= 2 {
				stepsN = int(math.Round(f))
			}
			if st.Min >= 2 {
				minSteps = int(math.Round(st.Min))
			}
			if st.Max >= 2 {
				maxSteps = int(math.Round(st.Max))
			}
		}
	}

	if stepsN < 2 {
		stepsN = 2
	}
	if fold <= 1 {
		fold = 2
	}
	diluentUL := transferUL * (fold - 1.0)
	finalTubeUL := transferUL + diluentUL

	steps := make([]LadderStepData, 0, stepsN)
	for i := 0; i < stepsN; i++ {
		conc := startConc / math.Pow(fold, float64(i))
		concTxt := formatConcSmart(conc, unit)
		norm := 1.0
		if stepsN > 1 {
			norm = 1.0 - 0.85*(float64(i)/float64(stepsN-1))
		}
		trTxt := ""
		if i < stepsN-1 {
			trTxt = fmt.Sprintf("→ %.0f μL", transferUL)
		}
		steps = append(steps, LadderStepData{
			Index:         i + 1,
			Label:         fmt.Sprintf("S%d", i+1),
			ConcValue:     conc,
			ConcText:      concTxt,
			TransferText:  trTxt,
			TotalVolText:  fmt.Sprintf("%.0f μL", finalTubeUL),
			IntensityNorm: norm,
		})
	}

	rangeSum := fmt.Sprintf("%.0f× · %d steps · %s → %s", fold, stepsN, steps[0].ConcText, steps[len(steps)-1].ConcText)

	return DilutionLadderProjectionData{
		Title:        title,
		StartConc:    startConc,
		Unit:         unit,
		FoldFactor:   fold,
		FoldOptions:  foldOpts,
		StepCount:    stepsN,
		MinSteps:     minSteps,
		MaxSteps:     maxSteps,
		TransferUL:   transferUL,
		FinalVolUL:   finalTubeUL,
		RangeSummary: rangeSum,
		Steps:        steps,
	}
}

func formatConcSmart(v float64, unit string) string {
	switch {
	case v >= 10:
		return fmt.Sprintf("%.1f %s", v, unit)
	case v >= 1:
		return fmt.Sprintf("%.2f %s", v, unit)
	case v >= 0.01:
		return fmt.Sprintf("%.3f %s", v, unit)
	default:
		return fmt.Sprintf("%.4g %s", v, unit)
	}
}

// NewDilutionLadderGalleryScene creates an InteractiveScene for Family C.
func NewDilutionLadderGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-serial-ladder",
  "title": "Serial dilution ladder",
  "state": [
    {"id": "fold_factor", "label": "Fold factor", "type": "enum", "value": "2", "options": ["2", "5", "10"]},
    {"id": "ladder_steps", "label": "Steps", "type": "number", "value": 6, "min": 4, "max": 8, "step": 1}
  ],
  "derived": [
    {"id": "step2_conc", "label": "Step 2", "expr": "100 / fold_factor", "unit": ""}
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-serial-ladder", []byte(spec))
	return sc
}

// --- E. 96-Well Plate ---

// PlateGroupSummary summarizes one experimental group assigned on a 96-well plate.
type PlateGroupSummary struct {
	ID        string
	Label     string
	Count     int
	ToneIndex int
}

// PlateWellData describes a single well in the 8×12 grid.
type PlateWellData struct {
	Row        int
	Col        int
	Label      string
	GroupID    string
	GroupLabel string
	ToneIndex  int
	Occupied   bool
}

// PlateProjectionData holds the pure-Go projection model for Family E (96-well plate).
type PlateProjectionData struct {
	Title           string
	Rows            int
	Cols            int
	OccupiedWells   int
	TotalWells      int
	Replicates      int
	MinReps         int
	MaxReps         int
	SelectedWell    string
	SelectedSummary string
	Groups          []PlateGroupSummary
	Wells           []PlateWellData
}

// BuildPlateProjection derives PlateProjectionData deterministically from an InteractiveScene.
func BuildPlateProjection(sc *InteractiveScene) PlateProjectionData {
	title := "96-well assay layout"
	reps := 4
	minReps := 2
	maxReps := 12
	selectedWell := "A1"

	if sc != nil {
		if strings.TrimSpace(sc.Spec.Title) != "" {
			title = sc.Spec.Title
		}
		if st, ok := sc.State["plate_replicates"]; ok {
			if f, fok := toFloat64(st.Value); fok && f >= 1 {
				reps = int(math.Round(f))
			}
			if st.Min >= 1 {
				minReps = int(math.Round(st.Min))
			}
			if st.Max >= 1 {
				maxReps = int(math.Round(st.Max))
			}
		}
		if st, ok := sc.State["selected_well"]; ok {
			if s, sok := st.Value.(string); sok && strings.TrimSpace(s) != "" {
				selectedWell = strings.ToUpper(strings.TrimSpace(s))
			}
		}
	}
	if reps < 1 {
		reps = 1
	}
	if reps > 12 {
		reps = 12
	}

	groupNames := []string{"Ctrl", "Low", "Mid", "High"}
	groups := make([]PlateGroupSummary, len(groupNames))
	for i, gn := range groupNames {
		groups[i] = PlateGroupSummary{
			ID:        strings.ToLower(gn),
			Label:     gn,
			Count:     reps,
			ToneIndex: i,
		}
	}

	const rows, cols = 8, 12
	wells := make([]PlateWellData, 0, rows*cols)
	rowLetters := "ABCDEFGH"
	occupied := 0
	selectedSummary := fmt.Sprintf("Selected %s · Empty well", selectedWell)

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			lbl := fmt.Sprintf("%c%d", rowLetters[r], c+1)
			w := PlateWellData{
				Row:   r,
				Col:   c,
				Label: lbl,
			}
			if r < len(groupNames) && c < reps {
				w.Occupied = true
				w.GroupID = groups[r].ID
				w.GroupLabel = groups[r].Label
				w.ToneIndex = groups[r].ToneIndex
				occupied++
			}
			if lbl == selectedWell {
				if w.Occupied {
					selectedSummary = fmt.Sprintf("Selected %s · %s · Rep %d/%d", lbl, w.GroupLabel, c+1, reps)
				} else {
					selectedSummary = fmt.Sprintf("Selected %s · Empty well", lbl)
				}
			}
			wells = append(wells, w)
		}
	}

	return PlateProjectionData{
		Title:           title,
		Rows:            rows,
		Cols:            cols,
		OccupiedWells:   occupied,
		TotalWells:      rows * cols,
		Replicates:      reps,
		MinReps:         minReps,
		MaxReps:         maxReps,
		SelectedWell:    selectedWell,
		SelectedSummary: selectedSummary,
		Groups:          groups,
		Wells:           wells,
	}
}

// NewPlateGalleryScene creates an InteractiveScene for Family E.
func NewPlateGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-plate-96",
  "title": "96-well assay layout",
  "state": [
    {"id": "plate_replicates", "label": "Replicates / group", "type": "number", "value": 4, "min": 2, "max": 12, "step": 1},
    {"id": "selected_well", "label": "Selected well", "type": "selection", "value": "A1", "ephemeral": true}
  ],
  "derived": [
    {"id": "occupied_wells", "label": "Occupied wells", "expr": "4 * plate_replicates", "unit": ""}
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-plate-96", []byte(spec))
	return sc
}

// --- G. Standard Curve ---

// CurvePointData represents one calibration standard point.
type CurvePointData struct {
	Conc   float64
	Signal float64
	Label  string
}

// StandardCurveProjectionData holds the pure-Go projection model for Family G.
type StandardCurveProjectionData struct {
	Title         string
	XLabel        string
	YLabel        string
	Slope         float64
	Intercept     float64
	R2            float64
	EquationText  string
	Points        []CurvePointData
	UnknownSignal float64
	UnknownConc   float64
	UnknownText   string
	MinSignal     float64
	MaxSignal     float64
	StepSignal    float64
}

// BuildStandardCurveProjection computes OLS regression & unknown interpolation deterministically.
func BuildStandardCurveProjection(sc *InteractiveScene) StandardCurveProjectionData {
	title := "BCA protein standard curve"
	unknownOD := 0.48
	minOD := 0.08
	maxOD := 1.15
	stepOD := 0.05

	if sc != nil {
		if strings.TrimSpace(sc.Spec.Title) != "" {
			title = sc.Spec.Title
		}
		if st, ok := sc.State["unknown_od"]; ok {
			if f, fok := toFloat64(st.Value); fok && f > 0 {
				unknownOD = f
			}
			if st.Min > 0 {
				minOD = st.Min
			}
			if st.Max > 0 {
				maxOD = st.Max
			}
			if st.Step > 0 {
				stepOD = st.Step
			}
		}
	}

	pts := []CurvePointData{
		{Conc: 0, Signal: 0.042, Label: "0"},
		{Conc: 125, Signal: 0.168, Label: "125"},
		{Conc: 250, Signal: 0.295, Label: "250"},
		{Conc: 500, Signal: 0.542, Label: "500"},
		{Conc: 750, Signal: 0.785, Label: "750"},
		{Conc: 1000, Signal: 1.032, Label: "1000"},
	}

	// Deterministic OLS linear regression y = m*x + b
	n := float64(len(pts))
	var sumX, sumY, sumXX, sumXY float64
	for _, pt := range pts {
		sumX += pt.Conc
		sumY += pt.Signal
		sumXX += pt.Conc * pt.Conc
		sumXY += pt.Conc * pt.Signal
	}
	meanX := sumX / n
	meanY := sumY / n
	slope := (sumXY - n*meanX*meanY) / (sumXX - n*meanX*meanX)
	intercept := meanY - slope*meanX

	var ssTot, ssRes float64
	for _, pt := range pts {
		pred := slope*pt.Conc + intercept
		ssTot += (pt.Signal - meanY) * (pt.Signal - meanY)
		ssRes += (pt.Signal - pred) * (pt.Signal - pred)
	}
	r2 := 1.0
	if ssTot > 0 {
		r2 = 1.0 - ssRes/ssTot
	}

	unknownConc := (unknownOD - intercept) / slope
	if unknownConc < 0 {
		unknownConc = 0
	}

	return StandardCurveProjectionData{
		Title:         title,
		XLabel:        "Concentration (μg/mL)",
		YLabel:        "OD562",
		Slope:         slope,
		Intercept:     intercept,
		R2:            r2,
		EquationText:  fmt.Sprintf("y = %.4fx + %.3f", slope, intercept),
		Points:        pts,
		UnknownSignal: unknownOD,
		UnknownConc:   unknownConc,
		UnknownText:   fmt.Sprintf("%.1f μg/mL", unknownConc),
		MinSignal:     minOD,
		MaxSignal:     maxOD,
		StepSignal:    stepOD,
	}
}

// NewStandardCurveGalleryScene creates an InteractiveScene for Family G.
func NewStandardCurveGalleryScene() *InteractiveScene {
	spec := `{
  "id": "gallery-std-curve",
  "title": "BCA protein standard curve",
  "state": [
    {"id": "unknown_od", "label": "Unknown OD562", "type": "number", "value": 0.48, "min": 0.08, "max": 1.15, "step": 0.05},
    {"id": "curve_slope", "label": "Slope", "type": "number", "value": 0.00099}
  ],
  "derived": [
    {"id": "unknown_conc", "label": "Interpolated", "expr": "(unknown_od - 0.045) / 0.00099", "unit": ""}
  ]
}`
	sc, _ := ComposeInteractiveScene("gallery-std-curve", []byte(spec))
	return sc
}
