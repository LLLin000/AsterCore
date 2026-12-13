package asterviz

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
)

// --- Shared Ref / Binding Resolution Helpers (Pure Go, No Hardcoded Defaults) ---

func resolveSceneValue(sc *InteractiveScene, ref string) (any, bool) {
	if sc == nil {
		return nil, false
	}
	r := strings.TrimSpace(ref)
	if r == "" {
		return nil, false
	}
	switch {
	case strings.HasPrefix(r, "$state."):
		id := strings.TrimPrefix(r, "$state.")
		if st, ok := sc.State[id]; ok {
			return st.Value, true
		}
		if in, ok := sc.Inputs[id]; ok {
			return in.Value, true
		}
	case strings.HasPrefix(r, "$inputs."):
		id := strings.TrimPrefix(r, "$inputs.")
		if in, ok := sc.Inputs[id]; ok {
			return in.Value, true
		}
	case strings.HasPrefix(r, "$derived."):
		id := strings.TrimPrefix(r, "$derived.")
		for _, d := range sc.Derived {
			if d.ID == id {
				return d.Value, true
			}
		}
	case strings.HasPrefix(r, "$data."):
		path := strings.TrimPrefix(r, "$data.")
		return resolveDataPath(sc.Spec.Data, path)
	default:
		if st, ok := sc.State[r]; ok {
			return st.Value, true
		}
		if in, ok := sc.Inputs[r]; ok {
			return in.Value, true
		}
		for _, d := range sc.Derived {
			if d.ID == r {
				return d.Value, true
			}
		}
		if v, ok := resolveDataPath(sc.Spec.Data, r); ok {
			return v, true
		}
	}
	return nil, false
}

func resolveDataPath(root map[string]any, path string) (any, bool) {
	if root == nil || path == "" {
		return nil, false
	}
	parts := strings.Split(path, ".")
	var cur any = root
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		val, exists := m[p]
		if !exists {
			return nil, false
		}
		cur = val
	}
	return cur, true
}

func resolveNumericValue(sc *InteractiveScene, comp ComponentDecl, bindKey string, fallbackProp string) (float64, bool) {
	if ref := strings.TrimSpace(comp.Bindings[bindKey]); ref != "" {
		if v, ok := resolveSceneValue(sc, ref); ok {
			if f, fok := parseAnyFloat(v); fok {
				return f, true
			}
		}
	}
	if comp.Props != nil && fallbackProp != "" {
		if v, ok := comp.Props[fallbackProp]; ok {
			if f, fok := parseAnyFloat(v); fok {
				return f, true
			}
		}
	}
	return 0, false
}

func parseAnyFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	case float32:
		return float64(x), !math.IsNaN(float64(x))
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		s := strings.TrimSpace(x)
		if strings.Contains(s, ":") {
			if p := parseRatioDenom(s); p > 0 {
				return p, true
			}
		}
		s = strings.TrimSuffix(s, "×")
		s = strings.TrimSuffix(s, "x")
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func bindUnit(sc *InteractiveScene, comp ComponentDecl, bindKey, propUnitKey string) string {
	ref := strings.TrimSpace(comp.Bindings[bindKey])
	id := ref
	for _, p := range []string{"$state.", "$inputs."} {
		id = strings.TrimPrefix(id, p)
	}
	if sc != nil && id != "" {
		if st, ok := sc.State[id]; ok && strings.TrimSpace(st.Unit) != "" {
			return strings.TrimSpace(st.Unit)
		}
		if in, ok := sc.Inputs[id]; ok && strings.TrimSpace(in.Unit) != "" {
			return strings.TrimSpace(in.Unit)
		}
	}
	if comp.Props != nil && propUnitKey != "" {
		if u, ok := comp.Props[propUnitKey].(string); ok && strings.TrimSpace(u) != "" {
			return strings.TrimSpace(u)
		}
	}
	return ""
}

func resolveVolumeInML(sc *InteractiveScene, comp ComponentDecl, bindKey, propKey, propUnitKey string) (float64, string, error) {
	val, ok := resolveNumericValue(sc, comp, bindKey, propKey)
	if !ok {
		return 0, "", fmt.Errorf("missing %q volume binding", bindKey)
	}
	unit := bindUnit(sc, comp, bindKey, propUnitKey)
	if unit == "" || strings.EqualFold(unit, "mL") {
		return val, "mL", nil
	}
	converted, okConv, sameDim := scimath.Convert(val, unit, "mL")
	if !okConv || !sameDim {
		return 0, "", fmt.Errorf("incompatible unit %q for volume %q (expected volume dimension)", unit, bindKey)
	}
	return converted, unit, nil
}

func resolveStringValue(sc *InteractiveScene, comp ComponentDecl, bindKey, propKey string) string {
	if ref := strings.TrimSpace(comp.Bindings[bindKey]); ref != "" {
		if v, ok := resolveSceneValue(sc, ref); ok {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		if !strings.HasPrefix(ref, "$") {
			return ref
		}
	}
	if comp.Props != nil && propKey != "" {
		if v, ok := comp.Props[propKey]; ok {
			return strings.TrimSpace(fmt.Sprint(v))
		}
	}
	return ""
}

func resolveStringSlice(v any) []string {
	switch x := v.(type) {
	case []string:
		return append([]string(nil), x...)
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			out = append(out, fmt.Sprint(item))
		}
		return out
	default:
		return nil
	}
}

func bindStateMeta(sc *InteractiveScene, ref string) (stateID string, minV, maxV, stepV float64, opts []string) {
	r := strings.TrimSpace(ref)
	for _, p := range []string{"$state.", "$inputs."} {
		r = strings.TrimPrefix(r, p)
	}
	if sc == nil || r == "" {
		return "", 0, 0, 0, nil
	}
	if st, ok := sc.State[r]; ok {
		return r, st.Min, st.Max, st.Step, append([]string(nil), st.Options...)
	}
	if in, ok := sc.Inputs[r]; ok {
		return r, in.Min, in.Max, in.Step, nil
	}
	return r, 0, 0, 0, nil
}

func findCompByType(sc *InteractiveScene, types ...string) ComponentDecl {
	if sc == nil {
		return ComponentDecl{}
	}
	for _, c := range sc.Spec.Components {
		for _, t := range types {
			if c.Type == t {
				return c
			}
		}
	}
	return ComponentDecl{}
}

// --- A. Single Dilution Ratio Projection (Zero Hardcoded Reagents or Volumes) ---

type RatioSegmentData struct {
	ID                  string
	Label               string
	VolumeText          string
	PctText             string
	Fraction            float64
	IsStock             bool
	IsTrace             bool
	NonProportionalNote string
}

type RatioProjectionData struct {
	Title            string
	Kicker           string
	StockLabel       string
	DiluentLabel     string
	TotalLabel       string
	RatioLabel       string
	RatioValue       float64
	RatioOptions     []string
	RatioStateID     string
	TargetVolML      float64
	TargetVolState   string
	TargetVolText    string
	StockVolUL       float64
	StockVolText     string
	DiluentVolUL     float64
	DiluentVolText   string
	FormulaShort     string
	FormulaLaw       string
	ConstraintText   string
	ConstraintOK     bool
	HasConstraint    bool
	Constraints      []ConstraintResult
	AllConstraintsOK bool
	LayoutStyle      string // "" | "fused"
	Segments         []RatioSegmentData
	MinVolML         float64
	MaxVolML         float64
	StepVolML        float64
}

// ResolveRatioProjection builds RatioProjectionData strictly from explicit Bindings / DataRef / Props,
// converting units deterministically via scimath.Convert and rejecting illegal dilutions.
func ResolveRatioProjection(sc *InteractiveScene, comp ComponentDecl) (RatioProjectionData, error) {
	if sc == nil {
		return RatioProjectionData{}, errors.New("missing InteractiveScene for ratio_bar")
	}

	totalML, _, err := resolveVolumeInML(sc, comp, "total", "total_ml", "unit")
	if err != nil {
		return RatioProjectionData{}, fmt.Errorf("ratio_bar: %w", err)
	}
	if totalML <= 0 {
		return RatioProjectionData{}, errors.New("ratio_bar requires positive 'total' volume")
	}

	ratioVal, okRatio := resolveNumericValue(sc, comp, "ratio", "ratio_denom")
	stockUL, okStock := resolveNumericValue(sc, comp, "stock", "stock_ul")
	if !okRatio && !okStock {
		return RatioProjectionData{}, errors.New("ratio_bar requires 'ratio' or 'stock' binding")
	}

	totalUL := totalML * 1000.0
	if okRatio {
		if ratioVal <= 1.0 {
			return RatioProjectionData{}, fmt.Errorf("ratio_bar dilution ratio must exceed 1:1, got 1:%g", ratioVal)
		}
		stockUL = totalUL / ratioVal
	} else {
		if su := bindUnit(sc, comp, "stock", "stock_unit"); su != "" && su != "uL" && su != "µL" && su != "μL" {
			if ml, okC, same := scimath.Convert(stockUL, su, "mL"); okC && same {
				stockUL = ml * 1000.0
			} else {
				return RatioProjectionData{}, fmt.Errorf("ratio_bar incompatible stock unit %q", su)
			}
		}
		if stockUL <= 0 {
			return RatioProjectionData{}, errors.New("ratio_bar stock volume must be positive")
		}
		ratioVal = totalUL / stockUL
	}
	if stockUL > totalUL {
		return RatioProjectionData{}, fmt.Errorf("ratio_bar stock volume (%.2f μL) exceeds total volume (%.2f μL)", stockUL, totalUL)
	}
	diluentUL := totalUL - stockUL

	title := strings.TrimSpace(comp.Label)
	if title == "" {
		title = strings.TrimSpace(sc.Spec.Title)
	}
	stockLbl := resolveStringValue(sc, comp, "stock_label", "stock_label")
	if stockLbl == "" {
		stockLbl = "Stock"
	}
	diluentLbl := resolveStringValue(sc, comp, "diluent_label", "diluent_label")
	if diluentLbl == "" {
		diluentLbl = "Diluent"
	}
	totalLbl := resolveStringValue(sc, comp, "total_label", "total_label")
	if totalLbl == "" {
		totalLbl = "Total"
	}

	targetStateID, minV, maxV, stepV, _ := bindStateMeta(sc, comp.Bindings["total"])
	if maxV <= minV {
		minV = math.Max(0.1, totalML*0.25)
		maxV = totalML * 2.5
		stepV = math.Round((totalML*0.125)*100) / 100
		if stepV <= 0 {
			stepV = 0.1
		}
	}
	ratioStateID, _, _, _, ratioOpts := bindStateMeta(sc, comp.Bindings["ratio"])

	formulaShort := resolveStringValue(sc, comp, "formula", "formula")
	if formulaShort == "" {
		formulaShort = fmt.Sprintf("V_stock = V_total / %.0f", ratioVal)
	}
	formulaLaw := resolveStringValue(sc, comp, "law", "law")
	if formulaLaw == "" {
		formulaLaw = "C₁V₁ = C₂V₂"
	}

	layoutStyle := ""
	if comp.Props != nil {
		if ls, ok := comp.Props["layout"].(string); ok {
			layoutStyle = strings.TrimSpace(ls)
		}
	}

	var cText string
	cOK := true
	allOK := true
	var hasC bool
	var allConstraints []ConstraintResult
	if len(sc.Constraints) > 0 {
		hasC = true
		allConstraints = append([]ConstraintResult(nil), sc.Constraints...)
		cText = sc.Constraints[0].Label
		cOK = sc.Constraints[0].Passed
		for _, cr := range sc.Constraints {
			if !cr.Passed {
				allOK = false
				if cOK {
					cText = cr.Label
					cOK = false
				}
			}
		}
	}

	stockFrac := stockUL / totalUL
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

	return RatioProjectionData{
		Title:          title,
		Kicker:         comp.Kicker,
		StockLabel:     stockLbl,
		DiluentLabel:   diluentLbl,
		TotalLabel:     totalLbl,
		RatioLabel:     fmt.Sprintf("1:%.0f", ratioVal),
		RatioValue:     ratioVal,
		RatioOptions:   ratioOpts,
		RatioStateID:   ratioStateID,
		TargetVolML:    totalML,
		TargetVolState: targetStateID,
		TargetVolText:  fmt.Sprintf("%.2f mL", totalML),
		StockVolUL:     stockUL,
		StockVolText:   formatULSmart(stockUL),
		DiluentVolUL:   diluentUL,
		DiluentVolText: formatULSmart(diluentUL),
		FormulaShort:   formulaShort,
		FormulaLaw:     formulaLaw,
		ConstraintText:   cText,
		ConstraintOK:     cOK,
		HasConstraint:    hasC,
		Constraints:      allConstraints,
		AllConstraintsOK: allOK,
		LayoutStyle:      layoutStyle,
		MinVolML:       minV,
		MaxVolML:       maxV,
		StepVolML:      stepV,
		Segments: []RatioSegmentData{
			{
				ID:                  "stock",
				Label:               stockLbl,
				VolumeText:          formatULSmart(stockUL),
				PctText:             fmt.Sprintf("%.2f%%", stockFrac*100.0),
				Fraction:            stockFrac,
				IsStock:             true,
				IsTrace:             isTrace,
				NonProportionalNote: note,
			},
			{
				ID:         "diluent",
				Label:      diluentLbl,
				VolumeText: formatULSmart(diluentUL),
				PctText:    fmt.Sprintf("%.2f%%", diluentFrac*100.0),
				Fraction:   diluentFrac,
				IsStock:    false,
			},
		},
	}, nil
}

// BuildRatioProjection resolves the first ratio_bar component in sc (used by legacy wrappers).
func BuildRatioProjection(sc *InteractiveScene) RatioProjectionData {
	comp := findCompByType(sc, "ratio_bar")
	if comp.Type == "" {
		return RatioProjectionData{}
	}
	d, err := ResolveRatioProjection(sc, comp)
	if err != nil {
		return RatioProjectionData{}
	}
	return d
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

// --- D. Sample & Marker Allocation Matrix (Arbitrary Samples, Arbitrary N Markers) ---

type AllocationMarkerSpec struct {
	ID        string
	Label     string
	ToneIndex int
}

type AllocationMatrixData struct {
	Title                   string
	Samples                 []string
	Markers                 []AllocationMarkerSpec
	IncludeControlPerMarker bool
	ControlLabels           []string
	SelectedSample          string
	SampleCountStateID      string
	MarkerCountStateID      string
	ControlStateID          string
	SelectionStateID        string
	AssaySlides             int
	ControlSlides           int
	TotalSlides             int
	MinSamples              int
	MaxSamples              int
}

// ResolveAllocationProjection builds AllocationMatrixData strictly from explicit data/bindings.
func ResolveAllocationProjection(sc *InteractiveScene, comp ComponentDecl) (AllocationMatrixData, error) {
	if sc == nil {
		return AllocationMatrixData{}, errors.New("missing InteractiveScene for allocation_matrix")
	}

	var samples []string
	if ref := strings.TrimSpace(comp.Bindings["samples"]); ref != "" {
		if v, ok := resolveSceneValue(sc, ref); ok {
			samples = resolveStringSlice(v)
		}
	}
	sampleCountStateID, minS, maxS, _, _ := bindStateMeta(sc, comp.Bindings["sample_count"])
	if len(samples) == 0 {
		if cnt, ok := resolveNumericValue(sc, comp, "sample_count", "sample_count"); ok && cnt >= 1 {
			n := int(math.Round(cnt))
			samples = make([]string, n)
			for i := 0; i < n; i++ {
				samples[i] = fmt.Sprintf("S%02d", i+1)
			}
		}
	}
	if len(samples) == 0 && comp.DataRef != "" {
		if raw, ok := resolveSceneValue(sc, comp.DataRef); ok {
			if m, mok := raw.(map[string]any); mok {
				samples = resolveStringSlice(m["samples"])
			}
		}
	}
	if len(samples) == 0 {
		return AllocationMatrixData{}, errors.New("allocation_matrix requires explicit 'samples' or 'sample_count' binding")
	}

	var markers []AllocationMarkerSpec
	if ref := strings.TrimSpace(comp.Bindings["markers"]); ref != "" {
		if v, ok := resolveSceneValue(sc, ref); ok {
			for i, lbl := range resolveStringSlice(v) {
				markers = append(markers, AllocationMarkerSpec{ID: fmt.Sprintf("M%d", i+1), Label: lbl, ToneIndex: i % 3})
			}
		}
	}
	markerCountStateID, _, _, _, _ := bindStateMeta(sc, comp.Bindings["marker_count"])
	if len(markers) == 0 {
		if cnt, ok := resolveNumericValue(sc, comp, "marker_count", "marker_count"); ok && cnt >= 1 {
			n := int(math.Round(cnt))
			for i := 0; i < n; i++ {
				markers = append(markers, AllocationMarkerSpec{ID: fmt.Sprintf("M%d", i+1), Label: fmt.Sprintf("Marker %d", i+1), ToneIndex: i % 3})
			}
		}
	}
	if len(markers) == 0 {
		return AllocationMatrixData{}, errors.New("allocation_matrix requires explicit 'markers' or 'marker_count' binding")
	}

	ctrlStateID, _, _, _, _ := bindStateMeta(sc, comp.Bindings["include_control"])
	includeCtrl := false
	if ref := strings.TrimSpace(comp.Bindings["include_control"]); ref != "" {
		if v, ok := resolveSceneValue(sc, ref); ok {
			if b, bok := v.(bool); bok {
				includeCtrl = b
			}
		}
	}
	var ctrlLabels []string
	if includeCtrl {
		for _, m := range markers {
			ctrlLabels = append(ctrlLabels, "Ctrl "+m.ID)
		}
	}

	selStateID, _, _, _, _ := bindStateMeta(sc, comp.Bindings["selected_sample"])
	selected := resolveStringValue(sc, comp, "selected_sample", "")

	assaySlides := len(samples) * len(markers)
	ctrlSlides := len(ctrlLabels)
	minSamples := int(math.Round(minS))
	maxSamples := int(math.Round(maxS))
	if maxSamples <= minSamples {
		minSamples = 1
		maxSamples = 24
	}

	title := strings.TrimSpace(comp.Label)
	if title == "" {
		title = strings.TrimSpace(sc.Spec.Title)
	}

	return AllocationMatrixData{
		Title:                   title,
		Samples:                 samples,
		Markers:                 markers,
		IncludeControlPerMarker: includeCtrl,
		ControlLabels:           ctrlLabels,
		SelectedSample:          selected,
		SampleCountStateID:      sampleCountStateID,
		MarkerCountStateID:      markerCountStateID,
		ControlStateID:          ctrlStateID,
		SelectionStateID:        selStateID,
		AssaySlides:             assaySlides,
		ControlSlides:           ctrlSlides,
		TotalSlides:             assaySlides + ctrlSlides,
		MinSamples:              minSamples,
		MaxSamples:              maxSamples,
	}, nil
}

// BuildAllocationProjection resolves the first allocation_matrix component in sc.
func BuildAllocationProjection(sc *InteractiveScene) AllocationMatrixData {
	comp := findCompByType(sc, "allocation_matrix")
	if comp.Type == "" {
		return AllocationMatrixData{}
	}
	d, err := ResolveAllocationProjection(sc, comp)
	if err != nil {
		return AllocationMatrixData{}
	}
	return d
}

// --- F. Timeline Strip (Exact Mathematical Duration + Order vs Proportional Scale) ---

type TimelineMilestone struct {
	Label          string
	DurationMin    float64
	DurationText   string
	Note           string
	Active         bool
	CumulativeFrac float64
}

type TimelineStripData struct {
	Title             string
	ScaleMode         string // "order" | "proportional"
	TotalMinutes      float64
	TotalDurationText string
	Milestones        []TimelineMilestone
}

// FormatDurationMinutes formats total minutes accurately (e.g. 870 min -> "14.5 h total", 90 min -> "90 min total").
func FormatDurationMinutes(totalMin float64) string {
	if totalMin <= 0 {
		return "0 min total"
	}
	if totalMin < 120 {
		return fmt.Sprintf("%.0f min total", totalMin)
	}
	hrs := totalMin / 60.0
	if math.Abs(hrs-math.Round(hrs)) < 1e-6 {
		return fmt.Sprintf("%.0f h total", math.Round(hrs))
	}
	return fmt.Sprintf("%.1f h total", hrs)
}

// ResolveTimelineProjection builds TimelineStripData strictly from explicit DataRef milestones.
func ResolveTimelineProjection(sc *InteractiveScene, comp ComponentDecl) (TimelineStripData, error) {
	if sc == nil {
		return TimelineStripData{}, errors.New("missing InteractiveScene for timeline")
	}
	raw, ok := resolveSceneValue(sc, comp.DataRef)
	if !ok {
		return TimelineStripData{}, errors.New("timeline requires explicit data_ref")
	}

	rawSlice, ok := raw.([]any)
	if !ok {
		if typed, tok := raw.([]TimelineMilestone); tok {
			return finalizeTimeline(comp.Label, comp.ScaleMode, typed)
		}
		return TimelineStripData{}, errors.New("timeline data_ref must be a milestone array")
	}

	milestones := make([]TimelineMilestone, 0, len(rawSlice))
	for _, item := range rawSlice {
		m, mok := item.(map[string]any)
		if !mok {
			continue
		}
		durMin, _ := parseAnyFloat(m["duration_min"])
		durTxt := fmt.Sprint(m["duration_text"])
		if durTxt == "" || durTxt == "<nil>" {
			if durMin >= 120 && math.Mod(durMin, 60) == 0 {
				durTxt = fmt.Sprintf("%.0f h", durMin/60.0)
			} else if durMin > 0 {
				durTxt = fmt.Sprintf("%.0f min", durMin)
			}
		}
		active, _ := m["active"].(bool)
		note := ""
		if n, nok := m["note"].(string); nok {
			note = n
		}
		milestones = append(milestones, TimelineMilestone{
			Label:        fmt.Sprint(m["label"]),
			DurationMin:  durMin,
			DurationText: durTxt,
			Note:         note,
			Active:       active,
		})
	}
	return finalizeTimeline(comp.Label, comp.ScaleMode, milestones)
}

func finalizeTimeline(title, scaleMode string, milestones []TimelineMilestone) (TimelineStripData, error) {
	if len(milestones) == 0 {
		return TimelineStripData{}, errors.New("timeline requires at least 1 milestone")
	}
	if scaleMode == "" {
		scaleMode = "order"
	}
	var totalMin float64
	for _, m := range milestones {
		totalMin += m.DurationMin
	}
	out := make([]TimelineMilestone, len(milestones))
	var acc float64
	for i, m := range milestones {
		cp := m
		if totalMin > 0 && len(milestones) > 1 {
			if i == 0 {
				cp.CumulativeFrac = 0
			} else {
				cp.CumulativeFrac = acc / totalMin
			}
			acc += m.DurationMin
		} else if len(milestones) > 1 {
			cp.CumulativeFrac = float64(i) / float64(len(milestones)-1)
		}
		out[i] = cp
	}
	if title == "" {
		title = "Timing"
	}
	return TimelineStripData{
		Title:             title,
		ScaleMode:         scaleMode,
		TotalMinutes:      totalMin,
		TotalDurationText: FormatDurationMinutes(totalMin),
		Milestones:        out,
	}, nil
}
