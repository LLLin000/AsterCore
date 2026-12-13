package asterviz

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// --- B. Multi-Component Prep (Arbitrary N Components from DataRef) ---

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

type MultiComponentProjectionData struct {
	Title        string
	TotalVolML   float64
	TotalStateID string
	TotalVolText string
	FormulaNote  string
	Items        []MultiComponentItem
	Segments     []RatioSegmentData
	MinVolML     float64
	MaxVolML     float64
	StepVolML    float64
}

// ResolveMultiComponentProjection builds MultiComponentProjectionData strictly from
// explicit DataRef components + bound total volume. Zero hardcoded PBS/BSA/Triton!
func ResolveMultiComponentProjection(sc *InteractiveScene, comp ComponentDecl) (MultiComponentProjectionData, error) {
	if sc == nil {
		return MultiComponentProjectionData{}, errors.New("missing InteractiveScene for multi_component")
	}
	totalML, _, err := resolveVolumeInML(sc, comp, "total", "total_ml", "unit")
	if err != nil {
		return MultiComponentProjectionData{}, fmt.Errorf("multi_component: %w", err)
	}
	if totalML <= 0 {
		return MultiComponentProjectionData{}, errors.New("multi_component requires positive 'total' volume")
	}
	totalStateID, minV, maxV, stepV, _ := bindStateMeta(sc, comp.Bindings["total"])
	if maxV <= minV {
		minV = math.Max(0.5, totalML*0.2)
		maxV = totalML * 4.0
		stepV = math.Max(0.5, totalML*0.2)
	}

	raw, ok := resolveSceneValue(sc, comp.DataRef)
	if !ok {
		return MultiComponentProjectionData{}, errors.New("multi_component requires explicit data_ref")
	}
	rawSlice, ok := raw.([]any)
	if !ok || len(rawSlice) == 0 {
		return MultiComponentProjectionData{}, errors.New("multi_component data_ref must be a non-empty component list")
	}

	items := make([]MultiComponentItem, 0, len(rawSlice))
	segs := make([]RatioSegmentData, 0, len(rawSlice))
	var sumFrac float64
	for i, elem := range rawSlice {
		m, mok := elem.(map[string]any)
		if !mok {
			continue
		}
		name := strings.TrimSpace(fmt.Sprint(m["name"]))
		if name == "" || name == "<nil>" {
			continue
		}
		frac, hasFrac := parseAnyFloat(m["fraction"])
		if !hasFrac {
			if volML, hasVol := parseAnyFloat(m["volume_ml"]); hasVol && totalML > 0 {
				frac = volML / totalML
			}
		}
		if !hasFrac && m["volume_ml"] == nil {
			return MultiComponentProjectionData{}, fmt.Errorf("multi_component %q missing fraction or volume_ml", name)
		}
		if frac < 0 || frac > 1 {
			return MultiComponentProjectionData{}, fmt.Errorf("multi_component %q has invalid fraction %.4f (must be in [0, 1])", name, frac)
		}
		sumFrac += frac
		stock := ""
		if s, sok := m["stock"].(string); sok {
			stock = s
		}
		toneIdx := i
		if t, tok := parseAnyFloat(m["tone"]); tok {
			toneIdx = int(math.Round(t))
		}
		isSolvent, _ := m["solvent"].(bool)

		volML := totalML * frac
		volTxt := fmt.Sprintf("%.2f mL", volML)
		if volML < 0.5 {
			volTxt = formatULSmart(volML * 1000.0)
		}
		pctTxt := fmt.Sprintf("%.2f%%", frac*100.0)
		isTrace := frac > 0 && frac < 0.02
		note := ""
		if isTrace {
			note = "non-proportional hairline mark"
		}
		id := fmt.Sprintf("part-%d", i)
		if rawID, iok := m["id"].(string); iok && rawID != "" {
			id = rawID
		}

		items = append(items, MultiComponentItem{
			ID:         id,
			Name:       name,
			StockLabel: stock,
			VolumeText: volTxt,
			PctText:    pctTxt,
			Fraction:   frac,
			IsTrace:    isTrace,
			ToneIndex:  toneIdx,
		})
		segs = append(segs, RatioSegmentData{
			ID:                  id,
			Label:               name,
			VolumeText:          volTxt,
			PctText:             pctTxt,
			Fraction:            frac,
			IsStock:             !isSolvent,
			IsTrace:             isTrace,
			NonProportionalNote: note,
		})
	}
	if len(items) == 0 {
		return MultiComponentProjectionData{}, errors.New("multi_component found 0 valid components in data_ref")
	}
	if math.Abs(sumFrac-1.0) > 0.01 {
		return MultiComponentProjectionData{}, fmt.Errorf("multi_component fractions sum to %.4f, expected 1.0 (±0.01)", sumFrac)
	}

	title := strings.TrimSpace(comp.Label)
	if title == "" {
		title = strings.TrimSpace(sc.Spec.Title)
	}
	return MultiComponentProjectionData{
		Title:        title,
		TotalVolML:   totalML,
		TotalStateID: totalStateID,
		TotalVolText: fmt.Sprintf("%.2f mL", totalML),
		FormulaNote:  "Sum of component volumes = target working volume",
		Items:        items,
		Segments:     segs,
		MinVolML:     minV,
		MaxVolML:     maxV,
		StepVolML:    stepV,
	}, nil
}

func BuildMultiComponentProjection(sc *InteractiveScene) MultiComponentProjectionData {
	comp := findCompByType(sc, "multi_component")
	if comp.Type == "" {
		return MultiComponentProjectionData{}
	}
	d, err := ResolveMultiComponentProjection(sc, comp)
	if err != nil {
		return MultiComponentProjectionData{}
	}
	return d
}

// --- C. Serial Dilution Ladder (Explicit Params Only) ---

type LadderStepData struct {
	Index         int
	Label         string
	ConcValue     float64
	ConcText      string
	TransferText  string
	TotalVolText  string
	IntensityNorm float64
}

type DilutionLadderProjectionData struct {
	Title        string
	StartConc    float64
	Unit         string
	FoldFactor   float64
	FoldOptions  []string
	FoldStateID  string
	StepCount    int
	StepsStateID string
	MinSteps     int
	MaxSteps     int
	TransferUL   float64
	FinalVolUL   float64
	RangeSummary string
	Steps        []LadderStepData
}

// ResolveDilutionLadderProjection builds DilutionLadderProjectionData strictly from explicit bindings/props.
func ResolveDilutionLadderProjection(sc *InteractiveScene, comp ComponentDecl) (DilutionLadderProjectionData, error) {
	if sc == nil {
		return DilutionLadderProjectionData{}, errors.New("missing InteractiveScene for ladder")
	}
	startConc, okStart := resolveNumericValue(sc, comp, "start_conc", "start_conc")
	fold, okFold := resolveNumericValue(sc, comp, "fold", "fold")
	stepsF, okSteps := resolveNumericValue(sc, comp, "steps", "steps")
	transferUL, okTr := resolveNumericValue(sc, comp, "transfer_ul", "transfer_ul")

	if !okStart || startConc <= 0 {
		return DilutionLadderProjectionData{}, errors.New("ladder requires positive 'start_conc'")
	}
	if !okFold || fold <= 1 {
		return DilutionLadderProjectionData{}, errors.New("ladder requires 'fold' > 1")
	}
	stepsN := int(math.Round(stepsF))
	if !okSteps || stepsN < 2 {
		return DilutionLadderProjectionData{}, errors.New("ladder requires 'steps' >= 2")
	}
	if !okTr || transferUL <= 0 {
		return DilutionLadderProjectionData{}, errors.New("ladder requires positive 'transfer_ul'")
	}

	unit := resolveStringValue(sc, comp, "unit", "unit")
	if unit == "" {
		unit = "μM"
	}
	foldStateID, _, _, _, foldOpts := bindStateMeta(sc, comp.Bindings["fold"])
	stepsStateID, minS, maxS, _, _ := bindStateMeta(sc, comp.Bindings["steps"])
	minSteps := int(math.Round(minS))
	maxSteps := int(math.Round(maxS))
	if maxSteps <= minSteps {
		minSteps = 2
		maxSteps = 12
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

	title := strings.TrimSpace(comp.Label)
	if title == "" {
		title = strings.TrimSpace(sc.Spec.Title)
	}
	return DilutionLadderProjectionData{
		Title:        title,
		StartConc:    startConc,
		Unit:         unit,
		FoldFactor:   fold,
		FoldOptions:  foldOpts,
		FoldStateID:  foldStateID,
		StepCount:    stepsN,
		StepsStateID: stepsStateID,
		MinSteps:     minSteps,
		MaxSteps:     maxSteps,
		TransferUL:   transferUL,
		FinalVolUL:   finalTubeUL,
		RangeSummary: fmt.Sprintf("%.0f× · %d steps · %s → %s", fold, stepsN, steps[0].ConcText, steps[len(steps)-1].ConcText),
		Steps:        steps,
	}, nil
}

func BuildDilutionLadderProjection(sc *InteractiveScene) DilutionLadderProjectionData {
	comp := findCompByType(sc, "ladder")
	if comp.Type == "" {
		return DilutionLadderProjectionData{}
	}
	d, err := ResolveDilutionLadderProjection(sc, comp)
	if err != nil {
		return DilutionLadderProjectionData{}
	}
	return d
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

// --- E. 96-Well Plate (Supports Irregular Real Well Assignments + Group Replicates) ---

type PlateGroupSummary struct {
	ID        string
	Label     string
	Count     int
	ToneIndex int
}

type PlateWellData struct {
	Row        int
	Col        int
	Label      string
	GroupID    string
	GroupLabel string
	SampleID   string
	ToneIndex  int
	Occupied   bool
}

type PlateProjectionData struct {
	Title            string
	Rows             int
	Cols             int
	OccupiedWells    int
	TotalWells       int
	Replicates       int
	RepsStateID      string
	SelectionStateID string
	MinReps          int
	MaxReps          int
	HasReplicates    bool
	SelectedWell     string
	SelectedSummary  string
	Groups           []PlateGroupSummary
	Wells            []PlateWellData
}

func parseWellCoord(label string) (row, col int, ok bool) {
	s := strings.ToUpper(strings.TrimSpace(label))
	if len(s) < 2 {
		return 0, 0, false
	}
	r := int(s[0] - 'A')
	if r < 0 || r >= 8 {
		return 0, 0, false
	}
	var c int
	if _, err := fmt.Sscanf(s[1:], "%d", &c); err != nil || c < 1 || c > 12 {
		return 0, 0, false
	}
	return r, c - 1, true
}

// ResolvePlateProjection builds PlateProjectionData strictly from either:
// (1) explicit irregular well assignments in DataRef ("wells": [{well, group, sample, tone}]), or
// (2) explicit group list ("groups": [...]) + bound replicates.
// Returns error when neither is present.
func ResolvePlateProjection(sc *InteractiveScene, comp ComponentDecl) (PlateProjectionData, error) {
	if sc == nil {
		return PlateProjectionData{}, errors.New("missing InteractiveScene for plate")
	}

	const rows, cols = 8, 12
	rowLetters := "ABCDEFGH"
	wells := make([]PlateWellData, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			wells[r*cols+c] = PlateWellData{
				Row:   r,
				Col:   c,
				Label: fmt.Sprintf("%c%d", rowLetters[r], c+1),
			}
		}
	}

	var groups []PlateGroupSummary
	groupIdxByID := map[string]int{}
	occupied := 0
	var reps int
	var hasReps bool
	repsStateID, minR, maxR, _, _ := bindStateMeta(sc, comp.Bindings["replicates"])
	selStateID, _, _, _, _ := bindStateMeta(sc, comp.Bindings["selected_well"])
	selectedWell := strings.ToUpper(resolveStringValue(sc, comp, "selected_well", ""))

	// Path 1: Explicit well assignments in DataRef
	if comp.DataRef != "" {
		if raw, ok := resolveSceneValue(sc, comp.DataRef); ok {
			if rawWells, wok := raw.([]any); wok && len(rawWells) > 0 {
				for _, item := range rawWells {
					m, mok := item.(map[string]any)
					if !mok {
						continue
					}
					wLabel := fmt.Sprint(m["well"])
					r, c, valid := parseWellCoord(wLabel)
					if !valid {
						continue
					}
					grpLbl := strings.TrimSpace(fmt.Sprint(m["group"]))
					if grpLbl == "" || grpLbl == "<nil>" {
						grpLbl = "Sample"
					}
					smpLbl := ""
					if s, sok := m["sample"].(string); sok {
						smpLbl = s
					}
					tone := len(groups) % 4
					if t, tok := parseAnyFloat(m["tone"]); tok {
						tone = int(math.Round(t))
					}
					idx, exists := groupIdxByID[grpLbl]
					if !exists {
						idx = len(groups)
						groupIdxByID[grpLbl] = idx
						groups = append(groups, PlateGroupSummary{
							ID:        strings.ToLower(grpLbl),
							Label:     grpLbl,
							ToneIndex: tone,
						})
					} else {
						tone = groups[idx].ToneIndex
					}
					groups[idx].Count++
					cell := &wells[r*cols+c]
					if !cell.Occupied {
						occupied++
					}
					cell.Occupied = true
					cell.GroupID = groups[idx].ID
					cell.GroupLabel = grpLbl
					cell.SampleID = smpLbl
					cell.ToneIndex = tone
				}
			}
		}
	}

	// Path 2: Explicit groups + bound replicates
	if len(groups) == 0 {
		var groupNames []string
		if ref := strings.TrimSpace(comp.Bindings["groups"]); ref != "" {
			if v, ok := resolveSceneValue(sc, ref); ok {
				groupNames = resolveStringSlice(v)
			}
		}
		if len(groupNames) == 0 && len(sc.Spec.Groups) > 0 {
			groupNames = sc.Spec.Groups
		}
		repVal, okRep := resolveNumericValue(sc, comp, "replicates", "replicates")
		if len(groupNames) == 0 || !okRep || repVal < 1 {
			return PlateProjectionData{}, errors.New("plate requires explicit well assignments or 'groups' + 'replicates' bindings")
		}
		reps = int(math.Round(repVal))
		if reps > 12 {
			reps = 12
		}
		hasReps = true
		for i, gn := range groupNames {
			groups = append(groups, PlateGroupSummary{
				ID:        strings.ToLower(gn),
				Label:     gn,
				Count:     reps,
				ToneIndex: i % 4,
			})
			if i >= rows {
				continue
			}
			for c := 0; c < reps; c++ {
				cell := &wells[i*cols+c]
				cell.Occupied = true
				cell.GroupID = groups[i].ID
				cell.GroupLabel = gn
				cell.ToneIndex = groups[i].ToneIndex
				occupied++
			}
		}
	}

	selectedSummary := ""
	if selectedWell != "" {
		selectedSummary = fmt.Sprintf("Selected %s · Empty well", selectedWell)
		for _, w := range wells {
			if w.Label == selectedWell && w.Occupied {
				if w.SampleID != "" {
					selectedSummary = fmt.Sprintf("Selected %s · %s · %s", w.Label, w.SampleID, w.GroupLabel)
				} else {
					selectedSummary = fmt.Sprintf("Selected %s · %s", w.Label, w.GroupLabel)
				}
				break
			}
		}
	}

	minReps := int(math.Round(minR))
	maxReps := int(math.Round(maxR))
	if maxReps <= minReps {
		minReps = 1
		maxReps = 12
	}
	title := strings.TrimSpace(comp.Label)
	if title == "" {
		title = strings.TrimSpace(sc.Spec.Title)
	}

	return PlateProjectionData{
		Title:            title,
		Rows:             rows,
		Cols:             cols,
		OccupiedWells:    occupied,
		TotalWells:       rows * cols,
		Replicates:       reps,
		RepsStateID:      repsStateID,
		SelectionStateID: selStateID,
		MinReps:          minReps,
		MaxReps:          maxReps,
		HasReplicates:    hasReps,
		SelectedWell:     selectedWell,
		SelectedSummary:  selectedSummary,
		Groups:           groups,
		Wells:            wells,
	}, nil
}

func BuildPlateProjection(sc *InteractiveScene) PlateProjectionData {
	comp := findCompByType(sc, "plate", "plate_grid")
	if comp.Type == "" {
		return PlateProjectionData{}
	}
	d, err := ResolvePlateProjection(sc, comp)
	if err != nil {
		return PlateProjectionData{}
	}
	return d
}

// --- G. Standard Curve (Real User Data Points Only, Dynamic Axis Bounds) ---

type CurvePointData struct {
	Conc   float64
	Signal float64
	Label  string
}

type StandardCurveProjectionData struct {
	Title          string
	XLabel         string
	YLabel         string
	XUnit          string
	Slope          float64
	Intercept      float64
	R2             float64
	EquationText   string
	Points         []CurvePointData
	UnknownSignal  float64
	UnknownStateID string
	UnknownConc    float64
	UnknownText    string
	HasUnknown     bool
	OutOfRange     bool
	RangeWarning   string
	MinSignal      float64
	MaxSignal      float64
	StepSignal     float64
}

// ResolveStandardCurveProjection computes OLS regression strictly on real points from DataRef.
func ResolveStandardCurveProjection(sc *InteractiveScene, comp ComponentDecl) (StandardCurveProjectionData, error) {
	if sc == nil {
		return StandardCurveProjectionData{}, errors.New("missing InteractiveScene for standard_curve")
	}
	raw, ok := resolveSceneValue(sc, comp.DataRef)
	if !ok {
		return StandardCurveProjectionData{}, errors.New("standard_curve requires explicit data_ref")
	}
	rawSlice, ok := raw.([]any)
	if !ok || len(rawSlice) < 2 {
		return StandardCurveProjectionData{}, errors.New("standard_curve requires >= 2 calibration points")
	}

	pts := make([]CurvePointData, 0, len(rawSlice))
	for _, item := range rawSlice {
		m, mok := item.(map[string]any)
		if !mok {
			continue
		}
		x, xok := parseAnyFloat(m["conc"])
		y, yok := parseAnyFloat(m["signal"])
		if !xok || !yok {
			continue
		}
		pts = append(pts, CurvePointData{
			Conc:   x,
			Signal: y,
			Label:  fmt.Sprintf("%g", x),
		})
	}
	if len(pts) < 2 {
		return StandardCurveProjectionData{}, errors.New("standard_curve requires >= 2 valid numeric (conc, signal) points")
	}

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
	denom := sumXX - n*meanX*meanX
	if math.Abs(denom) < 1e-12 {
		return StandardCurveProjectionData{}, errors.New("standard_curve x-values have zero variance")
	}
	slope := (sumXY - n*meanX*meanY) / denom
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

	xLabel := resolveStringValue(sc, comp, "x_label", "x_label")
	if xLabel == "" {
		xLabel = "Concentration"
	}
	yLabel := resolveStringValue(sc, comp, "y_label", "y_label")
	if yLabel == "" {
		yLabel = "Signal"
	}
	xUnit := resolveStringValue(sc, comp, "x_unit", "x_unit")

	unkSig, hasUnk := resolveNumericValue(sc, comp, "unknown", "unknown")
	unkStateID, minS, maxS, stepS, _ := bindStateMeta(sc, comp.Bindings["unknown"])
	var unkConc float64
	var unkTxt string
	var outOfRange bool
	var rangeWarning string
	if hasUnk && math.Abs(slope) > 1e-12 {
		unkConc = (unkSig - intercept) / slope
		minX, maxX := pts[0].Conc, pts[0].Conc
		for _, pt := range pts {
			if pt.Conc < minX {
				minX = pt.Conc
			}
			if pt.Conc > maxX {
				maxX = pt.Conc
			}
		}
		if unkConc < minX {
			outOfRange = true
			rangeWarning = "Below blank / extrapolated"
		} else if unkConc > maxX {
			outOfRange = true
			rangeWarning = "Above standard range"
		}
		if xUnit != "" {
			unkTxt = fmt.Sprintf("%.1f %s", unkConc, xUnit)
		} else {
			unkTxt = fmt.Sprintf("%.2f", unkConc)
		}
	}
	if maxS <= minS {
		minS = pts[0].Signal
		maxS = pts[len(pts)-1].Signal
		stepS = (maxS - minS) / 10.0
	}

	title := strings.TrimSpace(comp.Label)
	if title == "" {
		title = strings.TrimSpace(sc.Spec.Title)
	}
	return StandardCurveProjectionData{
		Title:          title,
		XLabel:         xLabel,
		YLabel:         yLabel,
		XUnit:          xUnit,
		Slope:          slope,
		Intercept:      intercept,
		R2:             r2,
		EquationText:   fmt.Sprintf("y = %.4gx + %.3g", slope, intercept),
		Points:         pts,
		UnknownSignal:  unkSig,
		UnknownStateID: unkStateID,
		UnknownConc:    unkConc,
		UnknownText:    unkTxt,
		HasUnknown:     hasUnk,
		OutOfRange:     outOfRange,
		RangeWarning:   rangeWarning,
		MinSignal:      minS,
		MaxSignal:      maxS,
		StepSignal:     stepS,
	}, nil
}

func BuildStandardCurveProjection(sc *InteractiveScene) StandardCurveProjectionData {
	comp := findCompByType(sc, "standard_curve", "chart")
	if comp.Type == "" {
		return StandardCurveProjectionData{}
	}
	d, err := ResolveStandardCurveProjection(sc, comp)
	if err != nil {
		return StandardCurveProjectionData{}
	}
	return d
}
