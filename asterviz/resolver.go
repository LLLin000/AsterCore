package asterviz

import "strings"

// DensityLevel defines the 4 semantic zoom / information density levels (SEH-03).
type DensityLevel string

const (
	DensityMicro   DensityLevel = "micro"
	DensityCompact DensityLevel = "compact"
	DensityBody    DensityLevel = "body"
	DensityOperate DensityLevel = "operate"
)

// AllDensityLevels returns the 4 canonical density levels in ascending detail order.
func AllDensityLevels() []DensityLevel {
	return []DensityLevel{DensityMicro, DensityCompact, DensityBody, DensityOperate}
}

// IsValidDensity reports whether d is one of the 4 canonical density levels.
func IsValidDensity(d DensityLevel) bool {
	switch d {
	case DensityMicro, DensityCompact, DensityBody, DensityOperate:
		return true
	default:
		return false
	}
}

// VisualFamily identifies the structural visual projection family selected by ProjectionResolver.
type VisualFamily string

const (
	VisualInlineReadout  VisualFamily = "inline_readout"
	VisualRatioBar       VisualFamily = "ratio_bar"
	VisualMultiComponent VisualFamily = "multi_component"
	VisualDilutionLadder VisualFamily = "dilution_ladder"
	VisualAlignedMatrix  VisualFamily = "aligned_matrix"
	VisualStandardCurve  VisualFamily = "standard_curve"
	VisualFormulaTable   VisualFamily = "formula_table"
	VisualTimeline       VisualFamily = "timeline"
	VisualPlateSpace     VisualFamily = "plate_space"
)

// IsValidVisualFamily reports whether f is one of the 9 canonical visual families.
func IsValidVisualFamily(f VisualFamily) bool {
	switch f {
	case VisualInlineReadout,
		VisualRatioBar,
		VisualMultiComponent,
		VisualDilutionLadder,
		VisualAlignedMatrix,
		VisualStandardCurve,
		VisualFormulaTable,
		VisualTimeline,
		VisualPlateSpace:
		return true
	default:
		return false
	}
}

// ScientificStructureKind classifies the pure scientific structure of an object,
// independent of experiment title or free-text labels.
type ScientificStructureKind string

const (
	StructSingleDilution  ScientificStructureKind = "single_dilution"
	StructMultiComponent  ScientificStructureKind = "multi_component"
	StructSerialDilution  ScientificStructureKind = "serial_dilution"
	StructAlignedMatrix   ScientificStructureKind = "aligned_matrix"
	StructStandardCurve   ScientificStructureKind = "standard_curve"
	StructFormulaTable    ScientificStructureKind = "formula_table"
	StructScalarReadout   ScientificStructureKind = "scalar_readout"
	StructTimeline        ScientificStructureKind = "timeline"
	StructPlateSpace      ScientificStructureKind = "plate_space"
)

// ProjectionRequest carries ONLY structural, viewport, and container parameters.
// Free text / experiment titles are intentionally excluded so composition never
// drifts on wording changes (SEH-03).
type ProjectionRequest struct {
	ObjectID         string
	ModuleKind       string
	Structure        ScientificStructureKind
	ViewportWidth    float32
	ComponentCount   int
	SeriesSteps      int
	HasCurveData     bool
	RequestedDensity   DensityLevel
	VolumeML           float64
	Operation          ContainerOperation
	AvailableParts     []string
	BudgetSlotCount    int
	StepModuleRank     int
	IsPrimaryObjective bool
}

// UserProjectionPrefs holds persisted user overrides per object ID or globally.
type UserProjectionPrefs struct {
	PinnedFamily   map[string]VisualFamily
	PinnedDensity  map[string]DensityLevel
	DefaultFamily  VisualFamily
	DefaultDensity DensityLevel
}

// ProjectionDecision is the deterministic output of ResolveProjection.
type ProjectionDecision struct {
	Density             DensityLevel
	Family              VisualFamily
	FallbackFamily      VisualFamily
	ContainerCandidates []ContainerCandidate
	OverriddenByUser    bool
	Rationale           string
}

// ResolveProjection deterministically selects a DensityLevel and VisualFamily from
// scientific structure, viewport width, visual budget rank, and persisted UserProjectionPrefs.
// Volume changes (e.g. 14 mL -> 16 mL) never alter VisualFamily; only ContainerCandidates update.
func ResolveProjection(req ProjectionRequest, prefs UserProjectionPrefs) ProjectionDecision {
	density := resolveDensity(req, prefs)
	density, budgetDemoted := applyVisualBudgetDemotion(req, prefs, density)
	structuralFamily := resolveStructuralFamily(req, density)

	family := structuralFamily
	overridden := false
	rationale := "按科学结构与视口宽度自动选择投影"
	if budgetDemoted {
		rationale = "按同步骤视觉预算自动降级次要模块密度"
	}

	if req.ObjectID != "" {
		if pinned, ok := prefs.PinnedFamily[req.ObjectID]; ok && IsValidVisualFamily(pinned) {
			family = pinned
			overridden = true
			rationale = "使用对象级用户显式视觉偏好"
		}
	}
	if !overridden && IsValidVisualFamily(prefs.DefaultFamily) {
		family = prefs.DefaultFamily
		overridden = true
		rationale = "使用全局用户显式视觉偏好"
	}

	var cands []ContainerCandidate
	if req.VolumeML > 0 {
		cands = AdviseContainers(ContainerRequest{
			VolumeML:         req.VolumeML,
			Operation:        req.Operation,
			AvailablePartIDs: req.AvailableParts,
		})
	}

	return ProjectionDecision{
		Density:             density,
		Family:              family,
		FallbackFamily:      VisualFormulaTable,
		ContainerCandidates: cands,
		OverriddenByUser:    overridden,
		Rationale:           rationale,
	}
}

// ResolveVisualBudget resolves projections across all modules sharing a step's viewport budget.
// In crowded multi-module steps (e.g. 5 calculators), only the primary objective keeps full
// Body/Operate density while secondary modules are demoted to Compact/Micro unless explicitly pinned.
func ResolveVisualBudget(reqs []ProjectionRequest, prefs UserProjectionPrefs) []ProjectionDecision {
	n := len(reqs)
	if n == 0 {
		return nil
	}

	hasExplicitPrimary := false
	hasExplicitRank := false
	for _, r := range reqs {
		if r.IsPrimaryObjective {
			hasExplicitPrimary = true
		}
		if r.StepModuleRank > 0 {
			hasExplicitRank = true
		}
	}

	decisions := make([]ProjectionDecision, n)
	secondaryRank := 1
	for i, req := range reqs {
		eff := req
		if eff.BudgetSlotCount <= 0 {
			eff.BudgetSlotCount = n
		}
		if n > 1 && !hasExplicitRank {
			if hasExplicitPrimary {
				if eff.IsPrimaryObjective {
					eff.StepModuleRank = 0
				} else {
					eff.StepModuleRank = secondaryRank
					secondaryRank++
				}
			} else {
				eff.StepModuleRank = i
				if i == 0 {
					eff.IsPrimaryObjective = true
				}
			}
		}
		decisions[i] = ResolveProjection(eff, prefs)
	}
	return decisions
}

func hasPinnedDensity(req ProjectionRequest, prefs UserProjectionPrefs) bool {
	if req.ObjectID == "" {
		return false
	}
	pinned, ok := prefs.PinnedDensity[req.ObjectID]
	return ok && IsValidDensity(pinned)
}

func applyVisualBudgetDemotion(req ProjectionRequest, prefs UserProjectionPrefs, density DensityLevel) (DensityLevel, bool) {
	if req.BudgetSlotCount <= 1 || req.StepModuleRank <= 0 || req.IsPrimaryObjective {
		return density, false
	}
	if hasPinnedDensity(req, prefs) {
		return density, false
	}
	demoted := density
	switch {
	case req.BudgetSlotCount >= 4 && req.StepModuleRank >= 2:
		if density == DensityOperate || density == DensityBody || density == DensityCompact {
			demoted = DensityMicro
		}
	case req.StepModuleRank >= 3:
		if density == DensityOperate || density == DensityBody || density == DensityCompact {
			demoted = DensityMicro
		}
	default:
		if density == DensityOperate || density == DensityBody {
			demoted = DensityCompact
		}
	}
	return demoted, demoted != density
}

func resolveDensity(req ProjectionRequest, prefs UserProjectionPrefs) DensityLevel {
	if req.ObjectID != "" {
		if pinned, ok := prefs.PinnedDensity[req.ObjectID]; ok && IsValidDensity(pinned) {
			return pinned
		}
	}
	if IsValidDensity(req.RequestedDensity) {
		return req.RequestedDensity
	}
	if IsValidDensity(prefs.DefaultDensity) {
		return prefs.DefaultDensity
	}
	vw := req.ViewportWidth
	switch {
	case vw > 0 && vw < 360:
		return DensityMicro
	case vw > 0 && vw < 560:
		return DensityCompact
	case vw > 0 && vw < 960:
		return DensityBody
	default:
		return DensityOperate
	}
}

func resolveStructuralFamily(req ProjectionRequest, density DensityLevel) VisualFamily {
	if density == DensityMicro {
		return VisualInlineReadout
	}

	switch req.Structure {
	case StructSerialDilution:
		return VisualDilutionLadder
	case StructMultiComponent:
		return VisualMultiComponent
	case StructSingleDilution:
		return VisualRatioBar
	case StructStandardCurve:
		return VisualStandardCurve
	case StructAlignedMatrix:
		return VisualAlignedMatrix
	case StructFormulaTable:
		return VisualFormulaTable
	case StructTimeline:
		return VisualTimeline
	case StructPlateSpace:
		return VisualPlateSpace
	case StructScalarReadout:
		return VisualInlineReadout
	}

	// Infer deterministically from structural counts & module kind when Structure is omitted.
	if req.HasCurveData {
		return VisualStandardCurve
	}
	if req.SeriesSteps >= 2 {
		return VisualDilutionLadder
	}
	if req.ComponentCount >= 3 {
		return VisualMultiComponent
	}

	switch strings.ToLower(strings.TrimSpace(req.ModuleKind)) {
	case "calculator":
		return VisualRatioBar
	case "plate", "group_table":
		return VisualAlignedMatrix
	case "data_table", "param_table":
		return VisualFormulaTable
	case "timer":
		return VisualInlineReadout
	case "timeline":
		return VisualTimeline
	default:
		return VisualFormulaTable
	}
}

// ResolveSceneProjection infers a ProjectionRequest purely from InteractiveScene
// structural properties (never from experiment titles or free text) and delegates
// to ResolveProjection.
func ResolveSceneProjection(
	sc *InteractiveScene,
	viewportWidth float32,
	requestedDensity DensityLevel,
	prefs UserProjectionPrefs,
	budgetSlotCount int,
	stepModuleRank int,
	isPrimary bool,
) ProjectionDecision {
	req := ProjectionRequest{
		ViewportWidth:      viewportWidth,
		RequestedDensity:   requestedDensity,
		BudgetSlotCount:    budgetSlotCount,
		StepModuleRank:     stepModuleRank,
		IsPrimaryObjective: isPrimary,
	}
	if sc != nil {
		req.ObjectID = sc.SceneID
		if _, hasMulti := sc.State["multi_total_vol"]; hasMulti {
			req.Structure = StructMultiComponent
			req.ModuleKind = "calculator"
		} else if _, hasComps := sc.State["components"]; hasComps {
			req.Structure = StructMultiComponent
			req.ModuleKind = "calculator"
		} else if _, hasFold := sc.State["fold_factor"]; hasFold {
			req.Structure = StructSerialDilution
			req.ModuleKind = "calculator"
		} else if _, hasSteps := sc.State["ladder_steps"]; hasSteps {
			req.Structure = StructSerialDilution
			req.ModuleKind = "calculator"
		} else if _, hasPlateReps := sc.State["plate_replicates"]; hasPlateReps {
			req.Structure = StructPlateSpace
			req.ModuleKind = "plate"
		} else if _, hasPlateGrps := sc.State["plate_groups"]; hasPlateGrps {
			req.Structure = StructPlateSpace
			req.ModuleKind = "plate"
		} else if _, hasUnknown := sc.State["unknown_od"]; hasUnknown {
			req.Structure = StructStandardCurve
			req.ModuleKind = "data_table"
			req.HasCurveData = true
		} else if _, hasSlope := sc.State["curve_slope"]; hasSlope {
			req.Structure = StructStandardCurve
			req.ModuleKind = "data_table"
			req.HasCurveData = true
		} else if _, hasR2 := sc.State["curve_r2"]; hasR2 {
			req.Structure = StructStandardCurve
			req.ModuleKind = "data_table"
			req.HasCurveData = true
		} else if _, hasSamples := sc.State["sample_count"]; hasSamples {
			req.Structure = StructAlignedMatrix
			req.ModuleKind = "group_table"
		} else if _, hasMarkers := sc.State["marker_count"]; hasMarkers {
			req.Structure = StructAlignedMatrix
			req.ModuleKind = "group_table"
		} else if _, hasRatio := sc.State["ratio_denom"]; hasRatio {
			req.Structure = StructSingleDilution
			req.ModuleKind = "calculator"
		} else if _, hasTarget := sc.State["target_vol"]; hasTarget {
			req.Structure = StructSingleDilution
			req.ModuleKind = "calculator"
		} else {
			for _, comp := range sc.Spec.Components {
				if comp.Type == "timeline" {
					req.Structure = StructTimeline
					req.ModuleKind = "timeline"
					break
				}
				if comp.Type == "plate_grid" {
					req.Structure = StructPlateSpace
					req.ModuleKind = "plate"
					break
				}
			}
			if req.Structure == "" {
				for _, d := range sc.Spec.Derived {
					if d.ID == "stock_vol" || d.ID == "prep_vol" || d.ID == "ab_vol" {
						req.Structure = StructSingleDilution
						req.ModuleKind = "calculator"
						break
					}
				}
			}
		}
	}
	return ResolveProjection(req, prefs)
}
