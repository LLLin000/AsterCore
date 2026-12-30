package scimath

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// MasterMixComponentMode defines how one reagent's per-reaction volume is derived.
type MasterMixComponentMode string

const (
	MasterMixModeFixedVol     MasterMixComponentMode = "fixed_vol"
	MasterMixModeConc         MasterMixComponentMode = "concentration"
	MasterMixModePercent      MasterMixComponentMode = "percent"
	MasterMixModeBalanceWater MasterMixComponentMode = "balance_water"
)

// MasterMixComponent defines one reagent row inside an SC-12 Master Mix table.
type MasterMixComponent struct {
	ID                  string                 `json:"id"`
	Name                string                 `json:"name"`
	Mode                MasterMixComponentMode `json:"mode"`
	StepOrder           int                    `json:"stepOrder"` // User pipetting order; strictly preserved in output.
	PerRxnUL            float64                `json:"perRxnUL,omitempty"`
	StockConc           float64                `json:"stockConc,omitempty"`
	FinalConc           float64                `json:"finalConc,omitempty"`
	ConcUnit            string                 `json:"concUnit,omitempty"`
	StockUnit           string                 `json:"stockUnit,omitempty"`
	FinalUnit           string                 `json:"finalUnit,omitempty"`
	StockPct            float64                `json:"stockPct,omitempty"`
	TargetPct           float64                `json:"targetPct,omitempty"`
	Role                string                 `json:"role,omitempty"` // "reagent" | "water" | "template" | "primer" | "enzyme"
	ExcludeFromMasterMix bool                  `json:"excludeFromMasterMix,omitempty"`
	Note                string                 `json:"note,omitempty"`
}

// MasterMixInput configures one deterministic Master Mix calculation.
type MasterMixInput struct {
	ReactionCount int                  `json:"reactionCount"`
	ReactionVolUL float64              `json:"reactionVolUL"`
	OveragePct    float64              `json:"overagePct"`
	Components    []MasterMixComponent `json:"components"`
}

// MasterMixComputedRow is one calculated pipetting row in preserved StepOrder.
type MasterMixComputedRow struct {
	ID                   string                 `json:"id"`
	Name                 string                 `json:"name"`
	Mode                 MasterMixComponentMode `json:"mode"`
	StepOrder            int                    `json:"stepOrder"`
	Role                 string                 `json:"role,omitempty"`
	PerRxnUL             float64                `json:"perRxnUL"`
	TotalUL              float64                `json:"totalUL"`
	ExcludeFromMasterMix bool                   `json:"excludeFromMasterMix,omitempty"`
	LowVolumeWarn        bool                   `json:"lowVolumeWarn,omitempty"`
	Note                 string                 `json:"note,omitempty"`
}

// MasterMixPlan holds the deterministic outputs and volume-conservation checks for SC-12.
type MasterMixPlan struct {
	ReactionCount      int                    `json:"reactionCount"`
	ReactionVolUL      float64                `json:"reactionVolUL"`
	OveragePct         float64                `json:"overagePct"`
	Multiplier         float64                `json:"multiplier"`
	Rows               []MasterMixComputedRow `json:"rows"`
	NonBalanceSumPerRxnUL float64             `json:"nonBalanceSumPerRxnUL"`
	BalanceWaterPerRxnUL float64              `json:"balanceWaterPerRxnUL"`
	MasterMixPerWellUL float64                `json:"masterMixPerWellUL"`
	MasterMixTotalUL   float64                `json:"masterMixTotalUL"`
	TotalRxnBudgetUL   float64                `json:"totalRxnBudgetUL"`
	OverVolume         bool                   `json:"overVolume"`
	LowVolumeWarn      bool                   `json:"lowVolumeWarn"`
	BlockingErr        string                 `json:"blockingErr,omitempty"`
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

type orderedMasterMixComp struct {
	idx  int
	comp MasterMixComponent
}

// EvalMasterMix computes per-reaction and overage-adjusted Master Mix pipetting volumes
// while strictly preserving user StepOrder, supporting concentration/percent/fixed_vol/balance_water,
// excluding individual-well templates from pooled mastermix totals, and blocking > V_total overflow.
func EvalMasterMix(in MasterMixInput) MasterMixPlan {
	plan := MasterMixPlan{
		ReactionCount: in.ReactionCount,
		ReactionVolUL: in.ReactionVolUL,
		OveragePct:    in.OveragePct,
	}
	if plan.ReactionCount < 1 {
		plan.BlockingErr = "反应数 N 必须 >= 1"
		return plan
	}
	if plan.ReactionVolUL <= 0 || math.IsNaN(plan.ReactionVolUL) || math.IsInf(plan.ReactionVolUL, 0) {
		plan.BlockingErr = "单反应总体积必须大于 0 µL"
		return plan
	}
	if plan.OveragePct < 0 || math.IsNaN(plan.OveragePct) || math.IsInf(plan.OveragePct, 0) {
		plan.BlockingErr = "配制余量百分比必须为非负有限数值"
		return plan
	}
	plan.Multiplier = float64(plan.ReactionCount) * (1.0 + plan.OveragePct/100.0)

	ordered := make([]orderedMasterMixComp, 0, len(in.Components))
	for i, c := range in.Components {
		if strings.TrimSpace(c.Name) == "" {
			continue
		}
		ordered = append(ordered, orderedMasterMixComp{idx: i, comp: c})
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		oi := ordered[i].comp.StepOrder
		oj := ordered[j].comp.StepOrder
		if oi <= 0 {
			oi = ordered[i].idx + 1
		}
		if oj <= 0 {
			oj = ordered[j].idx + 1
		}
		if oi != oj {
			return oi < oj
		}
		return ordered[i].idx < ordered[j].idx
	})

	perRxnByID := make([]float64, len(ordered))
	notesByIdx := make([]string, len(ordered))
	balanceCount := 0
	nonBalanceSum := 0.0

	for i, item := range ordered {
		c := item.comp
		mode := c.Mode
		if mode == "" {
			mode = MasterMixModeFixedVol
		}
		switch mode {
		case MasterMixModeFixedVol:
			if c.PerRxnUL < 0 || math.IsNaN(c.PerRxnUL) || math.IsInf(c.PerRxnUL, 0) {
				plan.BlockingErr = fmt.Sprintf("组分 %q 单反应体积必须为非负有限数值", c.Name)
				return plan
			}
			perRxnByID[i] = c.PerRxnUL
			nonBalanceSum += c.PerRxnUL
			notesByIdx[i] = c.Note
			if notesByIdx[i] == "" {
				notesByIdx[i] = fmt.Sprintf("固定 %.2f µL/反应", c.PerRxnUL)
			}

		case MasterMixModeConc:
			if c.StockConc <= 0 || c.FinalConc <= 0 {
				plan.BlockingErr = fmt.Sprintf("组分 %q 浓度模式需要正的母液与终浓度", c.Name)
				return plan
			}
			su := strings.TrimSpace(c.StockUnit)
			if su == "" {
				su = strings.TrimSpace(c.ConcUnit)
			}
			fu := strings.TrimSpace(c.FinalUnit)
			if fu == "" {
				fu = strings.TrimSpace(c.ConcUnit)
			}
			finalInStock := c.FinalConc
			if su != "" && fu != "" && !strings.EqualFold(NormalizeUnit(su), NormalizeUnit(fu)) {
				converted, ok, same := Convert(c.FinalConc, fu, su)
				if !ok || !same {
					plan.BlockingErr = fmt.Sprintf("组分 %q 单位 %q 与 %q 量纲不兼容", c.Name, su, fu)
					return plan
				}
				finalInStock = converted
			}
			if finalInStock > c.StockConc {
				plan.BlockingErr = fmt.Sprintf("组分 %q 终浓度不能高于母液浓度", c.Name)
				return plan
			}
			perRxn := plan.ReactionVolUL * (finalInStock / c.StockConc)
			perRxnByID[i] = perRxn
			nonBalanceSum += perRxn
			notesByIdx[i] = c.Note
			if notesByIdx[i] == "" {
				if su != "" && fu != "" && !strings.EqualFold(NormalizeUnit(su), NormalizeUnit(fu)) {
					notesByIdx[i] = fmt.Sprintf("%g %s → %g %s", c.StockConc, su, c.FinalConc, fu)
				} else {
					unitLbl := firstNonEmptyStr(fu, su, "X")
					notesByIdx[i] = fmt.Sprintf("%g → %g %s", c.StockConc, c.FinalConc, unitLbl)
				}
			}

		case MasterMixModePercent:
			if c.StockPct <= 0 || c.TargetPct < 0 || c.TargetPct > c.StockPct {
				plan.BlockingErr = fmt.Sprintf("组分 %q 百分比配制需满足 0 <= 终%% <= 母液%%", c.Name)
				return plan
			}
			perRxn := plan.ReactionVolUL * (c.TargetPct / c.StockPct)
			perRxnByID[i] = perRxn
			nonBalanceSum += perRxn
			notesByIdx[i] = c.Note
			if notesByIdx[i] == "" {
				notesByIdx[i] = fmt.Sprintf("%g%%→%g%%", c.StockPct, c.TargetPct)
			}

		case MasterMixModeBalanceWater:
			balanceCount++
			notesByIdx[i] = c.Note
			if notesByIdx[i] == "" {
				notesByIdx[i] = "补齐单反应总体积"
			}

		default:
			plan.BlockingErr = fmt.Sprintf("组分 %q 存在未支持的计算模式 %q", c.Name, mode)
			return plan
		}
	}

	if balanceCount > 1 {
		plan.BlockingErr = "最多允许一个“补足体系（自动补水）”水相行"
		return plan
	}

	plan.NonBalanceSumPerRxnUL = round4(nonBalanceSum)
	if nonBalanceSum > plan.ReactionVolUL+1e-6 {
		plan.OverVolume = true
		plan.BlockingErr = fmt.Sprintf("非补水组分单反应总和 %.2f µL 超过设定总体积 %.2f µL", nonBalanceSum, plan.ReactionVolUL)
	}

	balancePerRxn := math.Max(0, plan.ReactionVolUL-nonBalanceSum)
	plan.BalanceWaterPerRxnUL = round4(balancePerRxn)

	pooledPerRxn := 0.0
	pooledTotal := 0.0
	budgetTotal := 0.0

	for i, item := range ordered {
		c := item.comp
		mode := c.Mode
		if mode == "" {
			mode = MasterMixModeFixedVol
		}
		perRxn := perRxnByID[i]
		if mode == MasterMixModeBalanceWater {
			if plan.OverVolume {
				perRxn = 0
			} else {
				perRxn = balancePerRxn
			}
		}
		perRxnR := round4(perRxn)
		totalUL := round4(perRxn * plan.Multiplier)
		if c.ExcludeFromMasterMix {
			totalUL = 0
		} else {
			pooledPerRxn += perRxn
			pooledTotal += totalUL
		}
		budgetTotal += perRxnR
		lowWarn := !c.ExcludeFromMasterMix && totalUL > 0 && totalUL < 2.0
		if lowWarn {
			plan.LowVolumeWarn = true
		}
		stepOrd := c.StepOrder
		if stepOrd <= 0 {
			stepOrd = item.idx + 1
		}
		note := notesByIdx[i]
		if c.ExcludeFromMasterMix {
			note = strings.TrimSpace(note + " · 单孔单独加入（不入预混母液）")
		} else if lowWarn {
			note = strings.TrimSpace(note + " · 总加样量 <2 µL")
		}
		plan.Rows = append(plan.Rows, MasterMixComputedRow{
			ID:                   c.ID,
			Name:                 c.Name,
			Mode:                 mode,
			StepOrder:            stepOrd,
			Role:                 c.Role,
			PerRxnUL:             perRxnR,
			TotalUL:              totalUL,
			ExcludeFromMasterMix: c.ExcludeFromMasterMix,
			LowVolumeWarn:        lowWarn,
			Note:                 note,
		})
	}

	plan.MasterMixPerWellUL = round4(pooledPerRxn)
	plan.MasterMixTotalUL = round4(pooledTotal)
	plan.TotalRxnBudgetUL = round4(budgetTotal)
	return plan
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
