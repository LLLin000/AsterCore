package asterviz

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ContainerAdvisorDisclaimer is the mandatory safety disclaimer for all container advice results.
const ContainerAdvisorDisclaimer = "仅按容量与操作初筛，具体以实际定容与材料相容性为准"

// ContainerSelectionState tracks the ownership lifecycle of a container choice.
// Only ContainerSuggested may be replaced automatically when upstream volumes change;
// ContainerSelected and ContainerActual represent explicit user or execution choices
// and must never be silently overwritten by re-advising.
type ContainerSelectionState string

const (
	ContainerSuggested ContainerSelectionState = "suggested"
	ContainerSelected  ContainerSelectionState = "selected"
	ContainerActual    ContainerSelectionState = "actual"
)

// ContainerRecommendation is the structured container advice & selection record.
// Note: the 70-80% max-fill threshold is a default capacity-screening heuristic
// (reserving ~20-30% working headroom for mixing/centrifugation/culture) rather
// than a rigid physical or chemical-compatibility rule.
type ContainerRecommendation struct {
	ContainerID   string
	Name          string
	NominalVolume float64
	WorkingVolume float64
	Operation     ContainerOperation
	State         ContainerSelectionState
	Reasons       []string
	Warnings      []string
	Confirmed     bool
	FillFraction  float64
	HeadroomPct   float64
	InStock       bool
	HasInventory  bool
	Score         float64
	Disclaimer    string
}

// ContainerOperation classifies the intended laboratory unit operation (Tier 2).
type ContainerOperation string

const (
	OpStorage    ContainerOperation = "storage"
	OpMix        ContainerOperation = "mix"
	OpCentrifuge ContainerOperation = "centrifuge"
	OpCulture    ContainerOperation = "culture"
	OpReaction   ContainerOperation = "reaction"
	OpVolumetric ContainerOperation = "volumetric"
)

// NormalizeContainerOperation normalizes an operation string to a known ContainerOperation.
func NormalizeContainerOperation(op ContainerOperation) ContainerOperation {
	switch strings.ToLower(strings.TrimSpace(string(op))) {
	case string(OpStorage):
		return OpStorage
	case string(OpMix):
		return OpMix
	case string(OpCentrifuge):
		return OpCentrifuge
	case string(OpCulture):
		return OpCulture
	case string(OpReaction):
		return OpReaction
	case string(OpVolumetric):
		return OpVolumetric
	default:
		return OpMix
	}
}

// ContainerRequest describes the 3-tier input for AdviseContainers.
type ContainerRequest struct {
	// Tier 1: Capacity (working liquid volume in mL; if 0 and VolumeUL > 0, VolumeUL/1000 is used).
	VolumeML float64
	VolumeUL float64

	// Tier 2: Operation (storage / mix / centrifuge / culture / reaction / volumetric).
	Operation ContainerOperation

	// Tier 3: Optional lab inventory filter (part IDs currently in stock).
	AvailablePartIDs []string
	RequireInStock   bool

	// MaxResults caps returned candidates (default 4 when <= 0).
	MaxResults int
}

// ContainerCandidate represents one ranked container recommendation from the 3-tier advisor.
type ContainerCandidate struct {
	PartID       string
	Name         string
	NominalML    float64
	FillFraction float64
	HeadroomPct  float64
	Operation    ContainerOperation
	InStock      bool
	HasInventory bool
	Score        float64
	Rationale    string
	Disclaimer   string
}

type vesselSpec struct {
	PartID       string
	Name         string
	NominalML    float64
	MaxFill      map[ContainerOperation]float64
	OpPreference map[ContainerOperation]float64
}

var defaultVesselCatalog = []vesselSpec{
	{
		PartID:    "pcr_strip",
		Name:      "0.2 mL PCR 管",
		NominalML: 0.2,
		MaxFill: map[ContainerOperation]float64{
			OpReaction:   0.75,
			OpCentrifuge: 0.75,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpReaction: 1.0, OpCentrifuge: 0.85, OpStorage: 0.7},
	},
	{
		PartID:    "ep_1_5ml",
		Name:      "1.5 mL 离心管",
		NominalML: 1.5,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.75,
			OpCentrifuge: 0.75,
			OpReaction:   0.78,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpCentrifuge: 1.0, OpMix: 0.9, OpReaction: 0.95, OpStorage: 0.85},
	},
	{
		PartID:    "screw_tube_2ml",
		Name:      "2.0 mL 螺口管",
		NominalML: 2.0,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.78,
			OpCentrifuge: 0.75,
			OpReaction:   0.80,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpMix: 0.95, OpCentrifuge: 0.95, OpReaction: 0.9, OpStorage: 0.95},
	},
	{
		PartID:    "cryovial_2ml",
		Name:      "2.0 mL 冻存管",
		NominalML: 2.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage:    0.80,
			OpMix:        0.75,
			OpCentrifuge: 0.75,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 1.0, OpMix: 0.8, OpCentrifuge: 0.8},
	},
	{
		PartID:    "amber_microvial",
		Name:      "2.0 mL 棕色避光管",
		NominalML: 2.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage:  0.80,
			OpReaction: 0.75,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 0.9, OpReaction: 0.85},
	},
	{
		PartID:    "falcon_5ml",
		Name:      "5 mL 离心管",
		NominalML: 5.0,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.78,
			OpCentrifuge: 0.75,
			OpReaction:   0.78,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpMix: 0.95, OpCentrifuge: 0.95, OpReaction: 0.9, OpStorage: 0.85},
	},
	{
		PartID:    "falcon_15ml",
		Name:      "15 mL 离心管",
		NominalML: 15.0,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.78,
			OpCentrifuge: 0.75,
			OpCulture:    0.70,
			OpReaction:   0.78,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpMix: 1.0, OpCentrifuge: 1.0, OpCulture: 0.8, OpReaction: 0.9, OpStorage: 0.9},
	},
	{
		PartID:    "falcon_50ml",
		Name:      "50 mL 离心管",
		NominalML: 50.0,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.78,
			OpCentrifuge: 0.75,
			OpCulture:    0.70,
			OpReaction:   0.78,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpMix: 1.0, OpCentrifuge: 1.0, OpCulture: 0.85, OpReaction: 0.9, OpStorage: 0.9},
	},
	{
		PartID:    "volumetric_flask_50ml",
		Name:      "50 mL 容量瓶",
		NominalML: 50.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
	{
		PartID:    "volumetric_flask_100ml",
		Name:      "100 mL 容量瓶",
		NominalML: 100.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
	{
		PartID:    "erlenmeyer_250ml",
		Name:      "250 mL 三角摇瓶",
		NominalML: 250.0,
		MaxFill: map[ContainerOperation]float64{
			OpCulture:  0.70,
			OpMix:      0.75,
			OpReaction: 0.75,
		},
		OpPreference: map[ContainerOperation]float64{OpCulture: 1.0, OpMix: 0.9, OpReaction: 0.9},
	},
	{
		PartID:    "volumetric_flask_250ml",
		Name:      "250 mL 容量瓶",
		NominalML: 250.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
	{
		PartID:    "media_bottle_500ml",
		Name:      "500 mL 培养基瓶",
		NominalML: 500.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage:    0.80,
			OpMix:        0.78,
			OpCulture:    0.70,
			OpVolumetric: 0.85,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 0.95, OpMix: 0.95, OpCulture: 0.75, OpVolumetric: 0.65},
	},
	{
		PartID:    "reagent_bottle_gl45",
		Name:      "500 mL GL45 试剂瓶",
		NominalML: 500.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage: 0.80,
			OpMix:     0.78,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 1.0, OpMix: 0.9},
	},
	{
		PartID:    "amber_bottle_500ml",
		Name:      "500 mL 棕色试剂瓶",
		NominalML: 500.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage: 0.80,
			OpMix:     0.75,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 0.95, OpMix: 0.8},
	},
	{
		PartID:    "volumetric_flask_500ml",
		Name:      "500 mL 容量瓶",
		NominalML: 500.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
	{
		PartID:    "media_bottle_1000ml",
		Name:      "1000 mL 试剂瓶",
		NominalML: 1000.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage:    0.80,
			OpMix:        0.78,
			OpVolumetric: 0.85,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 0.95, OpMix: 0.95, OpVolumetric: 0.65},
	},
	{
		PartID:    "volumetric_flask_1000ml",
		Name:      "1000 mL 容量瓶",
		NominalML: 1000.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
}

// AdviseContainers ranks suitable lab vessels using the 3-tier ContainerAdvisor:
// Tier 1: Capacity with a default 70-80% fill capacity-screening heuristic
//
//	(reserving ~20-30% working headroom, e.g. 1.5 mL liquid never picks a 1.5 mL tube).
//
// Tier 2: Operation compatibility (storage/mix/centrifuge/culture/reaction/volumetric).
// Tier 3: Optional lab inventory filter (AvailablePartIDs).
func AdviseContainers(req ContainerRequest) []ContainerCandidate {
	_, candidates := screenVessels(req)
	return candidates
}

// AdviseRecommendations returns structured ContainerRecommendation records in the
// ContainerSuggested state using the default 70-80% capacity-screening heuristic.
// To preserve user-locked selections across volume recalculations, pair with
// ReconcileContainerSelection.
func AdviseRecommendations(req ContainerRequest) []ContainerRecommendation {
	volML, candidates := screenVessels(req)
	if len(candidates) == 0 {
		return nil
	}
	recs := make([]ContainerRecommendation, 0, len(candidates))
	for _, c := range candidates {
		reasons := []string{
			buildCapacityHeuristicReason(c),
			fmt.Sprintf("适配操作类型：%s", c.Operation),
		}
		if c.HasInventory && c.InStock {
			reasons = append(reasons, "实验室库存可用")
		}
		var warnings []string
		if c.HasInventory && !c.InStock {
			warnings = append(warnings, "当前不在可用库存清单中")
		}
		if c.Operation != OpVolumetric && c.FillFraction > 0.72 {
			warnings = append(warnings, "接近默认 70-80% 容量初筛上限，请确认实际混匀/离心余量")
		}
		recs = append(recs, ContainerRecommendation{
			ContainerID:   c.PartID,
			Name:          c.Name,
			NominalVolume: c.NominalML,
			WorkingVolume: volML,
			Operation:     c.Operation,
			State:         ContainerSuggested,
			Reasons:       reasons,
			Warnings:      warnings,
			Confirmed:     false,
			FillFraction:  c.FillFraction,
			HeadroomPct:   c.HeadroomPct,
			InStock:       c.InStock,
			HasInventory:  c.HasInventory,
			Score:         c.Score,
			Disclaimer:    c.Disclaimer,
		})
	}
	return recs
}

// ReconcileContainerSelection reconciles an existing container record with newly advised
// candidates after an upstream volume or parameter edit.
// It NEVER silently overwrites a ContainerSelected or ContainerActual container; those
// states survive upstream volume recalculations intact (appending non-destructive Warnings
// only if the new working volume exceeds nominal capacity or default screening headroom).
func ReconcileContainerSelection(existing *ContainerRecommendation, advised []ContainerRecommendation) ContainerRecommendation {
	if existing == nil {
		if len(advised) > 0 {
			return cloneRecommendation(advised[0])
		}
		return ContainerRecommendation{State: ContainerSuggested}
	}

	if existing.State == ContainerSelected || existing.State == ContainerActual {
		out := cloneRecommendation(*existing)
		if len(advised) > 0 && advised[0].WorkingVolume > 0 && out.NominalVolume > 0 {
			newVol := advised[0].WorkingVolume
			if newVol > out.NominalVolume+1e-9 {
				appendUniqueWarning(&out.Warnings, fmt.Sprintf(
					"上游工作体积 %.2f mL 超出已锁定容器标称容量 %.2f mL（未自动替换）",
					newVol, out.NominalVolume,
				))
			} else if maxFill := lookupMaxFill(out.ContainerID, out.Operation); maxFill > 0 && newVol/out.NominalVolume > maxFill+1e-9 {
				appendUniqueWarning(&out.Warnings, fmt.Sprintf(
					"上游工作体积 %.2f mL 超出默认 70-80%% 容量初筛余量（上限 %.0f%%），已保留当前锁定容器",
					newVol, maxFill*100.0,
				))
			}
		}
		return out
	}

	if len(advised) > 0 {
		return cloneRecommendation(advised[0])
	}
	out := cloneRecommendation(*existing)
	if out.State == "" {
		out.State = ContainerSuggested
	}
	return out
}

func cloneRecommendation(rec ContainerRecommendation) ContainerRecommendation {
	out := rec
	if len(rec.Reasons) > 0 {
		out.Reasons = append([]string(nil), rec.Reasons...)
	}
	if len(rec.Warnings) > 0 {
		out.Warnings = append([]string(nil), rec.Warnings...)
	}
	return out
}

func appendUniqueWarning(dst *[]string, msg string) {
	for _, existing := range *dst {
		if existing == msg {
			return
		}
	}
	*dst = append(*dst, msg)
}

func lookupMaxFill(containerID string, op ContainerOperation) float64 {
	normOp := NormalizeContainerOperation(op)
	for _, v := range defaultVesselCatalog {
		if v.PartID == containerID {
			if mf, ok := v.MaxFill[normOp]; ok {
				return mf
			}
			break
		}
	}
	if normOp == OpVolumetric {
		return 1.0
	}
	return 0.78
}

func buildCapacityHeuristicReason(c ContainerCandidate) string {
	if c.Operation == OpVolumetric {
		return fmt.Sprintf("定容容量匹配：占容 %.0f%%（默认定容初筛）", c.FillFraction*100.0)
	}
	return fmt.Sprintf("默认 70-80%% 容量初筛启发式：占容 %.0f%%（预留 %.0f%% 余量）", c.FillFraction*100.0, c.HeadroomPct)
}

func screenVessels(req ContainerRequest) (float64, []ContainerCandidate) {
	volML := req.VolumeML
	if volML <= 0 && req.VolumeUL > 0 {
		volML = req.VolumeUL / 1000.0
	}
	if math.IsNaN(volML) || math.IsInf(volML, 0) || volML <= 0 {
		return 0, nil
	}

	op := NormalizeContainerOperation(req.Operation)
	maxRes := req.MaxResults
	if maxRes <= 0 {
		maxRes = 4
	}

	hasInv := len(req.AvailablePartIDs) > 0
	invSet := make(map[string]bool, len(req.AvailablePartIDs))
	for _, id := range req.AvailablePartIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed != "" {
			invSet[trimmed] = true
		}
	}

	candidates := make([]ContainerCandidate, 0, len(defaultVesselCatalog))
	for _, v := range defaultVesselCatalog {
		maxFill, ok := v.MaxFill[op]
		if !ok {
			continue
		}
		fillFrac := volML / v.NominalML
		// Tier 1: Default 70-80% capacity-screening heuristic (100% for volumetric).
		if fillFrac > maxFill+1e-9 {
			continue
		}
		// Avoid grossly oversized vessels (< 2% fill) unless it's the smallest possible option.
		if fillFrac < 0.02 && v.NominalML > 2.0 {
			continue
		}

		inStock := !hasInv || invSet[v.PartID]
		if hasInv && req.RequireInStock && !inStock {
			continue
		}

		// Score fit: sweet spot around 45%-75% fill for general ops, or 95%-100% for volumetric.
		targetFill := 0.62
		if op == OpVolumetric {
			targetFill = 0.98
		}
		fitDist := math.Abs(fillFrac - targetFill)
		capacityScore := math.Max(0, 1.0-fitDist)
		opScore := v.OpPreference[op]
		if opScore <= 0 {
			opScore = 0.5
		}
		invBonus := 0.0
		if hasInv && inStock {
			invBonus = 2.0 // Strongly prefer in-stock inventory when provided.
		}

		score := invBonus + opScore*1.2 + capacityScore
		headroomPct := math.Max(0, (1.0-fillFrac)*100.0)
		rationale := buildContainerRationale(v, volML, fillFrac, headroomPct, op, hasInv, inStock)

		candidates = append(candidates, ContainerCandidate{
			PartID:       v.PartID,
			Name:         v.Name,
			NominalML:    v.NominalML,
			FillFraction: fillFrac,
			HeadroomPct:  headroomPct,
			Operation:    op,
			InStock:      inStock,
			HasInventory: hasInv,
			Score:        score,
			Rationale:    rationale,
			Disclaimer:   ContainerAdvisorDisclaimer,
		})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if math.Abs(candidates[i].Score-candidates[j].Score) > 1e-6 {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].NominalML != candidates[j].NominalML {
			return candidates[i].NominalML < candidates[j].NominalML
		}
		return candidates[i].PartID < candidates[j].PartID
	})

	if len(candidates) > maxRes {
		candidates = candidates[:maxRes]
	}
	return volML, candidates
}

func buildContainerRationale(v vesselSpec, volML, fillFrac, headroomPct float64, op ContainerOperation, hasInv, inStock bool) string {
	fillPct := fillFrac * 100.0
	invTag := ""
	if hasInv {
		if inStock {
			invTag = " · 在库"
		} else {
			invTag = " · 缺货"
		}
	}
	if op == OpVolumetric {
		return fmt.Sprintf("体积 %.2f mL / 标称 %.0f mL（占容 %.0f%%，定容适配%s）", volML, v.NominalML, fillPct, invTag)
	}
	return fmt.Sprintf("体积 %.2f mL / 标称 %.0f mL（占容 %.0f%%，余量 %.0f%%，适配 %s%s）", volML, v.NominalML, fillPct, headroomPct, op, invTag)
}
