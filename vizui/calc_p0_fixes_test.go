package vizui

import (
	"math"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestSerialDilutionTransferOutArrowAndNoBlankArrow(t *testing.T) {
	tok := tokens.LightTokens()
	// minimal_waste, DF=3, 3 active steps + blank, vol=100, dead=20 -> retained=120
	// S3: total=120, in=40, out=0
	// S2: total=160, in=53.33, out=40
	// S1: total=173.33, in=57.78, out=53.33
	st := NewSerialDilutionBlockState("梯度箭头校验", 100, 3, 3, 100)
	st.ID = "sd-arrow-test"
	st.DeadVolumeUL = 20
	st.IncludeZero = true
	st.Mode = "minimal_waste"
	st.Recompute()

	if len(st.Steps) != 4 {
		t.Fatalf("expected 4 steps, got %d", len(st.Steps))
	}
	if math.Abs(st.Steps[0].TransferUL-st.Steps[0].TransferOutUL) < 1.0 {
		t.Fatalf("test fixture must have TransferIn != TransferOut on S1, got %+v", st.Steps[0])
	}
	if st.Steps[2].TransferOutUL != 0 {
		t.Fatalf("last active step S3 must have TransferOutUL==0, got %+v", st.Steps[2])
	}

	tt := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, st, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")

	wantS1Arrow := "↓ 移出 " + formatFloatCleanZero(st.Steps[0].TransferOutUL) + " µL 至下一梯度"
	wantS2Arrow := "↓ 移出 " + formatFloatCleanZero(st.Steps[1].TransferOutUL) + " µL 至下一梯度"
	if !strings.Contains(joined, wantS1Arrow) || !strings.Contains(joined, wantS2Arrow) {
		t.Fatalf("missing TransferOutUL arrows (%q, %q) in UI:\n%s", wantS1Arrow, wantS2Arrow, joined)
	}
	// Must NOT show wrong TransferInUL arrow on S1, and must only render 2 arrows (NOT 3 into blank).
	wrongS1Arrow := formatFloatCleanZero(st.Steps[0].TransferUL) + " µL 至下一梯度"
	if strings.Contains(joined, wrongS1Arrow) {
		t.Fatalf("UI rendered wrong TransferInUL arrow %q:\n%s", wrongS1Arrow, joined)
	}
	if cnt := strings.Count(joined, "至下一梯度"); cnt != 2 {
		t.Fatalf("expected exactly 2 transfer arrows (none into blank), got %d:\n%s", cnt, joined)
	}
}

func TestSerialDilutionSolventCarryoverAndLocalization(t *testing.T) {
	tok := tokens.LightTokens()
	st := NewSerialDilutionBlockState("药筛 DMSO 梯度", 10, 3, 4, 100)
	st.ID = "sd-dmso-1"
	st.ConcUnit = "µM"
	st.DeadVolumeUL = 20
	st.IncludeZero = true
	st.StockConc = 10000
	st.StockSolvent = "DMSO"
	st.StockSolventPct = 100
	st.DiluentSolventPct = 0
	st.MaxSolventPct = 0.05
	st.Recompute()

	if !st.SolventDriftWarn {
		t.Fatalf("expected SolventDriftWarn=true")
	}
	if math.Abs(st.Steps[0].FinalSolventPct-0.1) > 1e-6 {
		t.Fatalf("expected S1 FinalSolventPct=0.1, got %v", st.Steps[0].FinalSolventPct)
	}
	tt := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, st, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "溶剂 0.1% DMSO") {
		t.Fatalf("expected real solvent 0.1%% DMSO in UI:\n%s", joined)
	}
	if !strings.Contains(joined, "稀释液未匹配母液溶剂比例") {
		t.Fatalf("expected solvent drift warning in UI:\n%s", joined)
	}
	if strings.Contains(joined, "micro-pipette precision warning") {
		t.Fatalf("raw English warning leaked:\n%s", joined)
	}
	if st.keyPrefix(true) != "w2-serial-compact:sd-dmso-1" {
		t.Fatalf("expected scoped compact key prefix, got %q", st.keyPrefix(true))
	}
}

func TestRatioPrepInvalidDenomPreserved(t *testing.T) {
	st := NewRatioPrepBlockState("工作液", "母液", "缓冲液",
		scimath.RatioDilutionInput{RatioDenom: 50, VolumePerTargetUL: 100, TargetCount: 12, OveragePct: 10},
	)
	st.ID = "ratio-keep-denom"
	st.SourceMode = "manual"
	for _, bad := range []string{"0.5", "0", "-5", "abc", "Inf", "NaN"} {
		st.applyRatioDenom(bad, true)
		if st.Input.RatioDenom != 50 {
			t.Fatalf("input %q mutated RatioDenom to %v (want 50)", bad, st.Input.RatioDenom)
		}
		if st.ratioParseErr == "" {
			t.Fatalf("input %q expected ratioParseErr", bad)
		}
	}
	st.applyRatioDenom("25", true)
	if st.Input.RatioDenom != 25 || st.ratioParseErr != "" {
		t.Fatalf("expected recovery to 25, got val=%v err=%q", st.Input.RatioDenom, st.ratioParseErr)
	}
}

func TestCellSeedingLocalizedErrorsAndWarnings(t *testing.T) {
	// 1. Too dilute error localized
	lowConc := 5e4
	st := NewCellSeedingBlockState("接种", scimath.CellCountInput{}, scimath.CellSeedingInput{
		TargetCellsPerWell:    50000,
		VolumePerWellUL:       100,
		TargetWellCount:       12,
		OveragePct:            10,
		ActualStockCellsPerML: &lowConc,
	})
	st.ID = "seed-loc-1"
	st.SourceMode = "manual"
	_, sRes, _, _ := st.Evaluate()
	if !strings.Contains(sRes.ErrorMsg, "母液浓度过稀") || strings.Contains(sRes.ErrorMsg, "stock too dilute") {
		t.Fatalf("expected localized too-dilute error, got %q", sRes.ErrorMsg)
	}

	// 2. Insufficient stock error localized
	goodConc := 2e6
	tinyAvail := 10.0
	st.SeedingInput.ActualStockCellsPerML = &goodConc
	st.SeedingInput.AvailableStockVolumeUL = &tinyAvail
	_, sRes2, _, _ := st.Evaluate()
	if !strings.Contains(sRes2.ErrorMsg, "可用原液体积不足") || strings.Contains(sRes2.ErrorMsg, "insufficient stock volume") {
		t.Fatalf("expected localized insufficient-stock error, got %q", sRes2.ErrorMsg)
	}

	// 3. Micro-pipette warning localized
	highConc := 1e9
	st.SeedingInput.ActualStockCellsPerML = &highConc
	st.SeedingInput.AvailableStockVolumeUL = nil
	st.SeedingInput.TargetCellsPerWell = 5000
	_, sRes3, _, _ := st.Evaluate()
	if !sRes3.MicroPipetteWarn || len(sRes3.Warnings) == 0 {
		t.Fatalf("expected micro pipette warning, got %+v", sRes3)
	}
	if !strings.Contains(sRes3.Warnings[0], "移液提醒阈值") || strings.Contains(sRes3.Warnings[0], "stock suspension volume") {
		t.Fatalf("expected localized micro pipette warning, got %q", sRes3.Warnings[0])
	}

	// 4. Dead counts length mismatch & low viability localized
	st.CountInput = scimath.CellCountInput{SquareCounts: []int{75, 76}, DeadCounts: []int{5}, DilutionFactor: 1}
	cRes, _, _, _ := st.Evaluate()
	if len(cRes.Warnings) == 0 || !strings.Contains(cRes.Warnings[0], "格数一致") && !strings.Contains(cRes.Warnings[0], "格数必须") {
		t.Fatalf("expected localized dead count length warning, got %+v", cRes.Warnings)
	}
	st.CountInput = scimath.CellCountInput{SquareCounts: []int{50, 50}, DeadCounts: []int{50, 50}, DilutionFactor: 1}
	cRes2, _, _, _ := st.Evaluate()
	if len(cRes2.Warnings) == 0 || !strings.Contains(cRes2.Warnings[0], "活率 50.0%") {
		t.Fatalf("expected localized low viability warning, got %+v", cRes2.Warnings)
	}
}
