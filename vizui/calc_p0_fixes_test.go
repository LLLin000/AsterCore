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
	// P3 derived details (保留 / 移出箭头) are hidden by default per SCI-005.5.
	if joinedDefault := strings.Join(tt.Texts(), "\n"); strings.Contains(joinedDefault, "至下一梯度") {
		t.Fatalf("expected P3 transfer arrows hidden by default, got:\n%s", joinedDefault)
	}
	if err := tt.Click("推算明细"); err != nil {
		t.Fatalf("click 推算明细: %v", err)
	}
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")

	wantS1Arrow := "↓ 移出 " + formatPipetteUL(st.Steps[0].TransferOutUL) + " µL 至下一梯度"
	wantS2Arrow := "↓ 移出 " + formatPipetteUL(st.Steps[1].TransferOutUL) + " µL 至下一梯度"
	if !strings.Contains(joined, wantS1Arrow) || !strings.Contains(joined, wantS2Arrow) {
		t.Fatalf("missing TransferOutUL arrows (%q, %q) in UI:\n%s", wantS1Arrow, wantS2Arrow, joined)
	}
	// Must NOT show wrong TransferInUL arrow on S1, and must only render 2 arrows (NOT 3 into blank).
	wrongS1Arrow := formatPipetteUL(st.Steps[0].TransferUL) + " µL 至下一梯度"
	if strings.Contains(joined, wrongS1Arrow) {
		t.Fatalf("UI rendered wrong TransferInUL arrow %q:\n%s", wrongS1Arrow, joined)
	}
	if cnt := strings.Count(joined, "至下一梯度"); cnt != 2 {
		t.Fatalf("expected exactly 2 transfer arrows (none into blank), got %d:\n%s", cnt, joined)
	}
}

func TestSerialDilutionSciRigor_UnitModeStockAndZeroDeadSync(t *testing.T) {
	tok := tokens.LightTokens()
	st := NewSerialDilutionBlockState("科学性样板梯度", 100, 2, 6, 200)
	st.ID = "sd-sci-1"
	st.DeadVolumeUL = 0
	st.SyncDraftsFromModel()

	if st.Mode != "equal_volume_discard" {
		t.Fatalf("expected bench-ready default mode equal_volume_discard, got %q", st.Mode)
	}
	if st.ConcUnit != "µM" || st.unitDraft.Peek() != "µM" {
		t.Fatalf("expected default ConcUnit=µM, got %q / %q", st.ConcUnit, st.unitDraft.Peek())
	}
	if st.deadDraft.Peek() != "0" || st.overfillSig.Peek() != 0 {
		t.Fatalf("expected zero dead sync (0/0), got deadDraft=%q overfill=%v", st.deadDraft.Peek(), st.overfillSig.Peek())
	}
	// Equal volume discard: S2..S6 transfer 200 uL uniformly (no 4-decimal numbers).
	if math.Abs(st.Steps[1].TransferUL-200) > 1e-6 || math.Abs(st.Steps[0].RetainedUL-200) > 1e-6 {
		t.Fatalf("expected equal 200 uL bench transfers, got S1=%+v S2=%+v", st.Steps[0], st.Steps[1])
	}

	tt := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, st, false) }, 1180, 900, ui.TesterOptions{})
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "等体积倍比") || !strings.Contains(joined, "省液逆推") {
		t.Fatalf("missing mode switcher in UI:\n%s", joined)
	}
	if !strings.Contains(joined, "母液(200 µM)") {
		t.Fatalf("expected explicit implied stock label 母液(200 µM) in S1:\n%s", joined)
	}

	// Unit change via signal propagates to model.
	st.unitDraft.Set("ng/mL")
	tt.Frame()
	if st.ConcUnit != "ng/mL" {
		t.Fatalf("expected ConcUnit synced to ng/mL, got %q", st.ConcUnit)
	}

	// StockConc == TopConc -> S1 shows 直接取起始液 400 µL (0 diluent).
	st.StockConc = 100
	st.SyncDraftsFromModel()
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "直接取起始液 400 µL") {
		t.Fatalf("expected direct stock S1 label when StockConc==TopConc, got:\n%s", strings.Join(tt.Texts(), "\n"))
	}

	// External dead volume update syncs both deadDraft and overfillSig (20/200 = 10%).
	st.DeadVolumeUL = 20
	st.SyncDraftsFromModel()
	if st.deadDraft.Peek() != "20" || math.Abs(st.overfillSig.Peek()-10) > 1e-6 {
		t.Fatalf("expected deadDraft=20 overfill=10, got %q / %v", st.deadDraft.Peek(), st.overfillSig.Peek())
	}

	// formatPipetteUL rounding rules (SCI-001).
	if got := formatPipetteUL(216.5625); got != "216.6" {
		t.Fatalf("formatPipetteUL(216.5625) = %q, want 216.6", got)
	}
	if got := formatPipetteUL(4.375); got != "4.38" {
		t.Fatalf("formatPipetteUL(4.375) = %q, want 4.38", got)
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
	// P3 derived details (保留 / 移出箭头) are hidden by default per SCI-005.5.
	if joinedDefault := strings.Join(tt.Texts(), "\n"); strings.Contains(joinedDefault, "至下一梯度") {
		t.Fatalf("expected P3 transfer arrows hidden by default, got:\n%s", joinedDefault)
	}
	if err := tt.Click("推算明细"); err != nil {
		t.Fatalf("click 推算明细: %v", err)
	}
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
