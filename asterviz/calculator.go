package asterviz

import (
	"errors"
	"fmt"
	"math"

	"github.com/LLLin000/AsterCore/scimath"
)

// DilutionParams holds the editable parameters for a C1*V1 = C2*V2 PBS dilution plan.
type DilutionParams struct {
	StockConcX float64
	StockVolML float64
	TotalVolML float64
	CapacityML float64
	PipetteUL  float64
	StockUnit  string
	TotalUnit  string
}

// DefaultPBSDilutionParams returns a calibrated 500 mL PBS dilution preset (10x -> 1x).
func DefaultPBSDilutionParams() DilutionParams {
	return DilutionParams{
		StockConcX: 10,
		StockVolML: 50,
		TotalVolML: 500,
		CapacityML: 500,
		PipetteUL:  65,
		StockUnit:  "mL",
		TotalUnit:  "mL",
	}
}

// DilutionResult is the SciMath-validated derived state for a PBS dilution plan.
type DilutionResult struct {
	Params          DilutionParams
	SolventML       float64
	FinalConcX      float64
	StockTierFrac   float64
	TotalFillFrac   float64
	PipetteTubeFrac float64
	PipettePctLabel string
	IsTarget1X      bool
	FormulaText     string
}

// ValidateDilutionParams checks dimensional compatibility via scimath and physical bounds.
func ValidateDilutionParams(p DilutionParams) error {
	if math.IsNaN(p.StockConcX) || math.IsInf(p.StockConcX, 0) || p.StockConcX <= 0 {
		return errors.New("母液浓度必须大于 0×")
	}
	if math.IsNaN(p.TotalVolML) || math.IsInf(p.TotalVolML, 0) || p.TotalVolML <= 0 {
		return errors.New("目标总体积必须大于 0 mL")
	}
	if math.IsNaN(p.StockVolML) || math.IsInf(p.StockVolML, 0) || p.StockVolML < 0 {
		return errors.New("母液取用量不能为负数")
	}
	if math.IsNaN(p.PipetteUL) || math.IsInf(p.PipetteUL, 0) || p.PipetteUL < 0 || p.PipetteUL > 1000 {
		return errors.New("微量移液量须在 0–1000 µL 范围内")
	}

	capML := p.CapacityML
	if capML <= 0 {
		capML = 500
	}

	stockUnit := p.StockUnit
	if stockUnit == "" {
		stockUnit = "mL"
	}
	totalUnit := p.TotalUnit
	if totalUnit == "" {
		totalUnit = "mL"
	}

	if d, _, ok := scimath.DimensionOf(stockUnit); !ok || d != scimath.DimVolume {
		return fmt.Errorf("母液单位 %q 不是有效的体积量纲", stockUnit)
	}
	if d, _, ok := scimath.DimensionOf(totalUnit); !ok || d != scimath.DimVolume {
		return fmt.Errorf("总体积单位 %q 不是有效的体积量纲", totalUnit)
	}

	stockInML, ok, same := scimath.Convert(p.StockVolML, stockUnit, "mL")
	if !ok || !same {
		return fmt.Errorf("无法将母液单位 %q 换算为 mL", stockUnit)
	}
	totalInML, ok, same := scimath.Convert(p.TotalVolML, totalUnit, "mL")
	if !ok || !same {
		return fmt.Errorf("无法将总体积单位 %q 换算为 mL", totalUnit)
	}

	if totalInML > capML {
		return fmt.Errorf("目标总体积 (%.1f mL) 超出容器额定容量 (%.0f mL)", totalInML, capML)
	}
	if stockInML > totalInML {
		return fmt.Errorf("母液取用量 (%.1f mL) 不能超过目标总体积 (%.1f mL)", stockInML, totalInML)
	}
	return nil
}

// ComputeDilution validates p via SciMath and returns exact volumetric/concentration outputs.
func ComputeDilution(p DilutionParams) (DilutionResult, error) {
	if err := ValidateDilutionParams(p); err != nil {
		return DilutionResult{}, err
	}
	capML := p.CapacityML
	if capML <= 0 {
		capML = 500
	}
	stockUnit := p.StockUnit
	if stockUnit == "" {
		stockUnit = "mL"
	}
	totalUnit := p.TotalUnit
	if totalUnit == "" {
		totalUnit = "mL"
	}
	stockInML, _, _ := scimath.Convert(p.StockVolML, stockUnit, "mL")
	totalInML, _, _ := scimath.Convert(p.TotalVolML, totalUnit, "mL")

	solventML := totalInML - stockInML
	finalX := p.StockConcX * stockInML / totalInML

	// Precision red line: fixed total volume keeps working-bottle liquid level constant
	// when only stock aliquot changes; only StockTierFrac and concentration change.
	totalFillFrac, _ := ComputeFillFraction(totalInML*1000.0, capML*1000.0, PrecisionProportional)
	stockTierFrac, _ := ComputeFillFraction(stockInML*1000.0, capML*1000.0, PrecisionProportional)

	// Precision red line: 65 uL in 15 mL (15000 uL) = 0.43%, never inflated to half-full.
	pipFrac, pipPct := ComputeFillFraction(p.PipetteUL, 15000.0, PrecisionProportional)

	return DilutionResult{
		Params:          p,
		SolventML:       solventML,
		FinalConcX:      finalX,
		StockTierFrac:   stockTierFrac,
		TotalFillFrac:   totalFillFrac,
		PipetteTubeFrac: pipFrac,
		PipettePctLabel: pipPct,
		IsTarget1X:      math.Abs(finalX-1.0) < 0.015,
		FormulaText:     fmt.Sprintf("%.0f× × %.1f mL = %.2f× × %.0f mL", p.StockConcX, stockInML, finalX, totalInML),
	}, nil
}

// CalculatorProjectionProvider projects Calculator dilution objects into 4 modes (AV-04 / AV-05).
type CalculatorProjectionProvider struct{}

// SupportedModes returns all 4 Calculator projection modes: Inline, Table, Transfer, Operate.
func (CalculatorProjectionProvider) SupportedModes() []ProjectionMode {
	return []ProjectionMode{ModeInline, ModeTable, ModeTransfer, ModeOperate}
}

// BuildScene builds a pure-Go SceneSpec for a DilutionParams payload.
func (CalculatorProjectionProvider) BuildScene(ctx ProjectionContext, obj ScientificObject) (SceneSpec, error) {
	params := DefaultPBSDilutionParams()
	switch v := obj.Payload.(type) {
	case DilutionParams:
		params = v
	case *DilutionParams:
		if v != nil {
			params = *v
		}
	}

	res, err := ComputeDilution(params)
	if err != nil {
		return SceneSpec{}, err
	}

	precision := ctx.Precision
	if precision == "" {
		precision = PrecisionProportional
	}
	grammar := DefaultEditorialGrammar(ctx.ReduceMotion)

	title := obj.Title
	if title == "" {
		title = "PBS 工作液配液（C₁V₁ = C₂V₂）"
	}

	spec := SceneSpec{
		ID:          obj.ID,
		Title:       title,
		Subtitle:    res.FormulaText,
		Precision:   precision,
		Grammar:     grammar,
		SummaryNote: fmt.Sprintf("母液 %.1f mL + ddH₂O %.1f mL → %.2f× (%g mL)", res.Params.StockVolML, res.SolventML, res.FinalConcX, res.Params.TotalVolML),
	}

	if ctx.Mode == ModeInline || ctx.Mode == ModeTable {
		spec.Nodes = []SceneNode{
			{
				ID:         "readout",
				Kind:       NodeReadout,
				Role:       RolePrimary,
				Label:      title,
				ValueLabel: fmt.Sprintf("%.2f× PBS · %.1f mL + %.1f mL", res.FinalConcX, res.Params.StockVolML, res.SolventML),
				Precision:  precision,
			},
		}
		return spec, nil
	}

	// Transfer & Operate modes: Editorial asymmetric hero composition.
	// Working bottle is Primary (1.35x); Stock GL45 is Supporting (0.85x);
	// 15 mL Falcon micro-aliquot is Context (0.72x) showing true 0.43% for 65 uL.
	stockRemFrac := 1.0 - (res.Params.StockVolML/500.0)*0.75
	if stockRemFrac < 0.15 {
		stockRemFrac = 0.15
	}

	spec.Nodes = []SceneNode{
		{
			ID:        "stock_gl45",
			Kind:      NodeVessel,
			PartID:    "reagent_bottle_gl45",
			Role:      RoleSupporting,
			Label:     fmt.Sprintf("母液 %.0f× PBS", res.Params.StockConcX),
			Sublabel:  fmt.Sprintf("取用 %.1f mL", res.Params.StockVolML),
			FillFrac:  stockRemFrac,
			Palette:   EditorialPaletteStock,
			Precision: precision,
		},
		{
			ID:           "working_500",
			Kind:         NodeVessel,
			PartID:       "media_bottle_500ml",
			Role:         RolePrimary,
			Label:        fmt.Sprintf("目标工作液 %.0f mL", res.Params.TotalVolML),
			Sublabel:     fmt.Sprintf("补液 ddH₂O %.1f mL", res.SolventML),
			ValueLabel:   fmt.Sprintf("终浓度 %.2f×", res.FinalConcX),
			FillFrac:     res.TotalFillFrac,
			BaseTierFrac: res.StockTierFrac,
			Palette:      EditorialPalettePBS,
			BasePalette:  EditorialPaletteStock,
			Precision:    precision,
			Draggable:    true,
			DragParam:    "stock_ml",
		},
		{
			ID:         "aliquot_falcon15",
			Kind:       NodeVessel,
			PartID:     "falcon_15ml",
			Role:       RoleContext,
			Label:      "15 mL 分装管",
			Sublabel:   fmt.Sprintf("%.0f µL (%s)", res.Params.PipetteUL, res.PipettePctLabel),
			FillFrac:   res.PipetteTubeFrac,
			Palette:    EditorialPalettePBS,
			Precision:  precision,
			Draggable:  true,
			DragParam:  "pipette_ul",
		},
	}

	spec.Transfers = []TransferArc{
		{
			ID:         "stock_to_working",
			FromNode:   "stock_gl45",
			FromAnchor: AnchorMouth,
			ToNode:     "working_500",
			ToAnchor:   AnchorMouth,
			Label:      fmt.Sprintf("→ %.1f mL", res.Params.StockVolML),
			Progress:   Clamp01(res.Params.StockVolML / res.Params.TotalVolML * 2.0),
			Color:      EditorialSteelBlue,
		},
	}

	spec.Annotations = []Annotation{
		{
			ID:         "ann_solvent",
			TargetNode: "working_500",
			Anchor:     AnchorSurface,
			Text:       fmt.Sprintf("+%.1f mL 水", res.SolventML),
			Priority:   3,
			Color:      EditorialSteelDeep,
		},
		{
			ID:         "ann_total",
			TargetNode: "working_500",
			Anchor:     AnchorRightWall,
			Text:       fmt.Sprintf("总 %.0f mL", res.Params.TotalVolML),
			Priority:   2,
			Color:      EditorialSlateInk,
		},
		{
			ID:         "ann_micro",
			TargetNode: "aliquot_falcon15",
			Anchor:     AnchorRightWall,
			Text:       res.PipettePctLabel,
			Priority:   1,
			Color:      EditorialSteelBlue,
		},
	}

	if ctx.Mode == ModeOperate {
		target := 1.0
		spec.TargetLine = &target
		curve := make([]CurvePoint, 0, 21)
		for v := 10.0; v <= 210.0; v += 10.0 {
			if v > res.Params.TotalVolML {
				break
			}
			curve = append(curve, CurvePoint{
				X: v,
				Y: res.Params.StockConcX * v / res.Params.TotalVolML,
			})
		}
		spec.Curve = curve
	}

	return spec, nil
}
