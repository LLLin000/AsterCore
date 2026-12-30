package vizui

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

// findPairedTextField locates the visible RoleTextField strictly paired to the right of
// labelText on the exact same horizontal row, failing if the label is missing or if its
// input wrapped onto a different line or overflowed the viewport.
func findPairedTextField(t *testing.T, tt *ui.Tester, labelText string, maxW float32) (ui.Rect, ui.Rect) {
	t.Helper()
	lblRect, ok := tt.Find(labelText)
	if !ok {
		t.Fatalf("missing label %q (texts=%v)", labelText, tt.Texts())
	}
	lblCenterY := lblRect.Y + lblRect.H*0.5
	var best ui.Rect
	bestDX := float32(1e9)
	var allFields []ui.Rect
	for _, info := range tt.AccessAll() {
		if info.Offscreen || info.Role != ui.RoleTextField {
			continue
		}
		b := info.Bounds
		allFields = append(allFields, b)
		fieldCenterY := b.Y + b.H*0.5
		if math.Abs(float64(fieldCenterY-lblCenterY)) > 14 {
			continue
		}
		dx := b.X - (lblRect.X + lblRect.W)
		if dx < -2 {
			continue
		}
		if dx < bestDX {
			bestDX = dx
			best = b
		}
	}
	if best.W <= 0 {
		t.Fatalf("label %q (rect=%+v) orphaned from its input (no RoleTextField on same row at width=%.0f; fields=%+v)",
			labelText, lblRect, maxW, allFields)
	}
	if bestDX > 48 {
		t.Fatalf("label %q (rect=%+v) too far horizontally from paired input (rect=%+v, dx=%.1f)",
			labelText, lblRect, best, bestDX)
	}
	if maxW > 0 && best.X+best.W > maxW+2 {
		t.Fatalf("input for %q overflows viewport width %.0f: rect=%+v", labelText, maxW, best)
	}
	return lblRect, best
}

func assertSameRowControl(t *testing.T, tt *ui.Tester, labelText, siblingText string, maxW float32) {
	t.Helper()
	lbl, ok := tt.Find(labelText)
	if !ok {
		t.Fatalf("missing label %q", labelText)
	}
	ctrl, ok := tt.Find(siblingText)
	if !ok {
		t.Fatalf("missing control %q paired with %q", siblingText, labelText)
	}
	dy := math.Abs(float64((ctrl.Y + ctrl.H*0.5) - (lbl.Y + lbl.H*0.5)))
	if dy > 14 {
		t.Fatalf("label %q (rect=%+v) split across lines from control %q (rect=%+v) at width=%.0f (dy=%.1f)",
			labelText, lbl, siblingText, ctrl, maxW, dy)
	}
	if ctrl.X < lbl.X+lbl.W-2 {
		t.Fatalf("control %q (rect=%+v) not to the right of label %q (rect=%+v)", siblingText, ctrl, labelText, lbl)
	}
	if maxW > 0 && ctrl.X+ctrl.W > maxW+2 {
		t.Fatalf("control %q overflows viewport width %.0f: rect=%+v", siblingText, maxW, ctrl)
	}
}

func clickFieldAndTypeChars(t *testing.T, tt *ui.Tester, field ui.Rect, text string) {
	t.Helper()
	tt.ClickAt(ui.Point{X: field.X + field.W*0.5, Y: field.Y + field.H*0.5})
	tt.Frame()
	if active, _ := tt.TextInputActive(); !active {
		t.Fatalf("clicking text field %+v did not activate text input", field)
	}
	tt.KeyPress(ui.Ctrl, ui.KeyA)
	tt.KeyPress(0, ui.KeyBackspace)
	tt.Frame()
	if active, _ := tt.TextInputActive(); !active {
		t.Fatalf("focus lost after clearing field %+v", field)
	}
	for _, r := range text {
		tt.Type(string(r))
		tt.Frame()
		if active, _ := tt.TextInputActive(); !active {
			t.Fatalf("focus lost mid-typing %q at rune %q in field %+v", text, string(r), field)
		}
	}
}

func TestSciBlock_AtomicLabelInputGeometry_4Viewports(t *testing.T) {
	widths := []float32{540, 680, 960, 1440}
	themes := []struct {
		name string
		tok  tokens.Tokens
	}{
		{"light", tokens.LightTokens()},
		{"dark", tokens.DarkTokens()},
	}

	for _, th := range themes {
		for _, w := range widths {
			t.Run(fmt.Sprintf("%s_w%.0f", th.name, w), func(t *testing.T) {
				tok := th.tok

				// 1a. CellSeeding full mode (manual)
				seedFull := NewCellSeedingBlockState("细胞计数与接种",
					scimath.CellCountInput{SquareCounts: []int{75, 76, 74, 75}, DilutionFactor: 2},
					scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10, TargetWellCount: 12},
				)
				seedFull.ID = "geo-seed-full"
				seedFull.SourceMode = "manual"
				ttSeedFull := ui.NewTesterWith(func() { RenderCellSeedingBlock(tok, seedFull, false) }, w, 900, ui.TesterOptions{})
				ttSeedFull.Frame()
				assertSameRowControl(t, ttSeedFull, "计算来源", "独立手动", w)
				for _, lbl := range []string{"目标孔数", "各大格活细胞", "死细胞(可选)", "稀释倍数 ×", "每孔细胞", "单孔体积(µL)", "余量(%)"} {
					findPairedTextField(t, ttSeedFull, lbl, w)
				}

				// 1b. CellSeeding full mode (bound + explicit wells)
				seedBound := NewCellSeedingBlockState("细胞计数与接种",
					scimath.CellCountInput{SquareCounts: []int{75, 76}, DilutionFactor: 2},
					scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10},
				)
				seedBound.ID = "geo-seed-bound"
				seedBound.SourceMode = "bound"
				seedBound.ContainerOptions = []ContainerBindingOption{{ID: "plate-1", Title: "96孔板", WellCount: 24}}
				seedBound.TargetRef = asterdoc.OperationTargetRef{
					ContainerID:   "plate-1",
					Scope:         asterdoc.ScopeExplicitSelection,
					ExplicitWells: []string{"B2", "B3"},
				}
				ttSeedBound := ui.NewTesterWith(func() { RenderCellSeedingBlock(tok, seedBound, false) }, w, 900, ui.TesterOptions{})
				ttSeedBound.Frame()
				findPairedTextField(t, ttSeedBound, "目标孔位", w)

				// 1c. CellSeeding compact expanded mode
				seedCmp := NewCellSeedingBlockState("细胞计数与接种",
					scimath.CellCountInput{SquareCounts: []int{75, 76, 74, 75}, DilutionFactor: 2},
					scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10, TargetWellCount: 12},
				)
				seedCmp.ID = "geo-seed-cmp"
				seedCmp.Compact = true
				seedCmp.SourceMode = "manual"
				seedCmp.Expanded.Set(true)
				ttSeedCmp := ui.NewTesterWith(func() { RenderCellSeedingBlock(tok, seedCmp, false) }, w, 900, ui.TesterOptions{})
				ttSeedCmp.Frame()
				for _, lbl := range []string{"活细胞浓度 (cells/mL)", "各大格活细胞", "稀释倍数", "每孔细胞", "单孔体积(µL)", "余量(%)", "孔数"} {
					findPairedTextField(t, ttSeedCmp, lbl, w)
				}

				// 2a. RatioPrep full mode (manual)
				ratioFull := NewRatioPrepBlockState("工作液配制", "母液", "缓冲液",
					scimath.RatioDilutionInput{RatioDenom: 50, VolumePerTargetUL: 100, TargetCount: 12, OveragePct: 10},
				)
				ratioFull.ID = "geo-ratio-full"
				ratioFull.SourceMode = "manual"
				ttRatioFull := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, ratioFull, false) }, w, 900, ui.TesterOptions{})
				ttRatioFull.Frame()
				assertSameRowControl(t, ttRatioFull, "计算来源", "独立手动", w)
				for _, lbl := range []string{"目标孔数", "稀释比例 1 :", "单孔用量(µL)"} {
					findPairedTextField(t, ttRatioFull, lbl, w)
				}

				// 2b. RatioPrep compact expanded mode
				ratioCmp := NewRatioPrepBlockState("工作液配制", "母液", "缓冲液",
					scimath.RatioDilutionInput{RatioDenom: 50, VolumePerTargetUL: 100, TargetCount: 12, OveragePct: 10},
				)
				ratioCmp.ID = "geo-ratio-cmp"
				ratioCmp.Compact = true
				ratioCmp.SourceMode = "manual"
				ratioCmp.Expanded.Set(true)
				ttRatioCmp := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, ratioCmp, false) }, w, 900, ui.TesterOptions{})
				ttRatioCmp.Frame()
				for _, lbl := range []string{"稀释比例 1 :", "单孔用量(µL)", "余量(%)", "孔数"} {
					findPairedTextField(t, ttRatioCmp, lbl, w)
				}

				// 3a. SerialDilution full mode
				serialFull := NewSerialDilutionBlockState("梯度稀释", 1000, 10, 5, 100)
				serialFull.ID = "geo-serial-full"
				ttSerialFull := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, serialFull, false) }, w, 900, ui.TesterOptions{})
				ttSerialFull.Frame()
				for _, lbl := range []string{"起始浓度", "稀释倍数", "步数", "每步 µL", "死体积 µL"} {
					findPairedTextField(t, ttSerialFull, lbl, w)
				}

				// 3b. SerialDilution compact expanded mode
				serialCmp := NewSerialDilutionBlockState("梯度稀释", 1000, 10, 5, 100)
				serialCmp.ID = "geo-serial-cmp"
				serialCmp.Compact = true
				serialCmp.Expanded.Set(true)
				ttSerialCmp := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, serialCmp, false) }, w, 900, ui.TesterOptions{})
				ttSerialCmp.Frame()
				for _, lbl := range []string{"起始浓度", "稀释倍数", "步数", "每步 µL", "死体积 µL"} {
					findPairedTextField(t, ttSerialCmp, lbl, w)
				}

				// 4. StandardCurve & DoseResponse compact expanded switchers
				stdCmp := wave2StdFixture()
				stdCmp.Compact = true
				stdCmp.Expanded = ui.NewSignal(true)
				ttStd := ui.NewTesterWith(func() { RenderStandardCurveBlock(tok, stdCmp, false) }, w, 900, ui.TesterOptions{})
				ttStd.Frame()
				assertSameRowControl(t, ttStd, "拟合模型", "OLS", w)

				doseCmp := wave2DoseFixture()
				doseCmp.Compact = true
				doseCmp.Expanded = ui.NewSignal(true)
				ttDose := ui.NewTesterWith(func() { RenderDoseResponseBlock(tok, doseCmp, false) }, w, 900, ui.TesterOptions{})
				ttDose.Frame()
				assertSameRowControl(t, ttDose, "曲线模式", "剂量–反应", w)
			})
		}
	}
}

func TestSciBlock_CellSeeding_RealFormInteractionMatrix(t *testing.T) {
	tok := tokens.LightTokens()
	st := NewCellSeedingBlockState("细胞计数与接种",
		scimath.CellCountInput{SquareCounts: []int{75, 76, 74, 75}, DilutionFactor: 2},
		scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10, TargetWellCount: 12},
	)
	st.ID = "matrix-seed"
	st.SourceMode = "manual"
	changes := 0
	// Hostile external echo: immediately calls SyncFromExternal on every OnChange
	// to verify actively focused drafts are NEVER clobbered mid-keystroke.
	st.OnChange = func() {
		changes++
		st.SyncFromExternal(st.CountInput, st.SeedingInput)
	}

	tt := ui.NewTesterWith(func() { RenderCellSeedingBlock(tok, st, false) }, 960, 760, ui.TesterOptions{})
	tt.Frame()

	// 1. Type square counts with trailing comma & spaces; external echo must not clobber draft or drop focus.
	_, sqBox := findPairedTextField(t, tt, "各大格活细胞", 960)
	clickFieldAndTypeChars(t, tt, sqBox, "80, 82, 78, 80")
	if len(st.CountInput.SquareCounts) != 4 || st.CountInput.SquareCounts[0] != 80 || st.CountInput.SquareCounts[3] != 80 {
		t.Fatalf("expected SquareCounts=[80 82 78 80], got %v", st.CountInput.SquareCounts)
	}
	// Type trailing ", " while focused — SyncFromExternal must not strip it mid-typing.
	tt.Type(", ")
	tt.Frame()
	if got := st.squareDraft.Peek(); got != "80, 82, 78, 80, " {
		t.Fatalf("external echo clobbered trailing draft while focused: got %q", got)
	}
	// Press Enter to commit and trim cleanly.
	tt.KeyPress(0, ui.KeyEnter)
	tt.Frame()

	// 2. Type decimal intermediate "0." -> "0.5" in dilution factor without losing focus or clearing draft.
	_, dilBox := findPairedTextField(t, tt, "稀释倍数 ×", 960)
	clickFieldAndTypeChars(t, tt, dilBox, "0.")
	if !tt.HasText("稀释倍数必须大于 0") {
		t.Fatalf("expected gentle validation for intermediate '0.', got %v", tt.Texts())
	}
	if st.dilutDraft.Peek() != "0." {
		t.Fatalf("invalid intermediate draft '0.' must not be cleared, got %q", st.dilutDraft.Peek())
	}
	tt.Type("5")
	tt.Frame()
	if math.Abs(st.CountInput.DilutionFactor-0.5) > 1e-9 {
		t.Fatalf("expected DilutionFactor=0.5, got %v", st.CountInput.DilutionFactor)
	}
	if tt.HasText("稀释倍数必须大于 0") {
		t.Fatalf("validation error should clear once valid 0.5 is entered")
	}

	// 3. Invalid NaN / negative / non-numeric tests without panic or corrupt OnChange emission.
	_, targetBox := findPairedTextField(t, tt, "每孔细胞", 960)
	beforeChanges := changes
	clickFieldAndTypeChars(t, tt, targetBox, "NaN")
	if !tt.HasText("每孔目标细胞数必须大于 0") {
		t.Fatalf("expected NaN rejected with gentle error, got %v", tt.Texts())
	}
	if changes != beforeChanges {
		t.Fatalf("invalid NaN should not emit OnChange (before=%d after=%d)", beforeChanges, changes)
	}
	if st.targetCellsDr.Peek() != "NaN" {
		t.Fatalf("draft should retain user text for editing, got %q", st.targetCellsDr.Peek())
	}

	// Per-field error independence: editing volPerWell to a valid number while targetCells is still "NaN"
	// must NOT clear the targetCells error!
	_, volBox := findPairedTextField(t, tt, "单孔体积(µL)", 960)
	clickFieldAndTypeChars(t, tt, volBox, "150")
	if st.SeedingInput.VolumePerWellUL != 150 {
		t.Fatalf("expected VolumePerWellUL=150, got %v", st.SeedingInput.VolumePerWellUL)
	}
	if !tt.HasText("每孔目标细胞数必须大于 0") {
		t.Fatalf("editing sibling vol field must not falsely clear unresolved targetCells error")
	}

	// Fix targetCells with leading/trailing spaces and test Blur commit trims it cleanly.
	_, targetBox = findPairedTextField(t, tt, "每孔细胞", 960)
	clickFieldAndTypeChars(t, tt, targetBox, " 6000 ")
	if st.SeedingInput.TargetCellsPerWell != 6000 {
		t.Fatalf("expected TargetCellsPerWell=6000, got %v", st.SeedingInput.TargetCellsPerWell)
	}
	// Blur by clicking card header text
	hdrRect, ok := tt.Find("细胞计数与接种")
	if !ok {
		t.Fatalf("missing card title")
	}
	tt.ClickAt(ui.Point{X: hdrRect.X + 4, Y: hdrRect.Y + 4})
	tt.Frame()
	if got := st.targetCellsDr.Peek(); got != "6000" {
		t.Fatalf("expected blur commit to trim whitespace to '6000', got %q", got)
	}

	// 4. Tab traversal from 单孔体积(µL) -> 余量(%) and direct typing.
	_, volBox = findPairedTextField(t, tt, "单孔体积(µL)", 960)
	tt.ClickAt(ui.Point{X: volBox.X + volBox.W*0.5, Y: volBox.Y + volBox.H*0.5})
	tt.Frame()
	tt.KeyPress(0, ui.KeyTab)
	tt.Frame()
	tt.KeyPress(ui.Ctrl, ui.KeyA)
	tt.KeyPress(0, ui.KeyBackspace)
	tt.Type("15")
	tt.Frame()
	if st.SeedingInput.OveragePct != 15 {
		t.Fatalf("expected Tab from vol->overage to set OveragePct=15, got %v (overageDraft=%q)",
			st.SeedingInput.OveragePct, st.overageDr.Peek())
	}

	// 5. Compact mode direct concentration + manual wells interaction.
	cmp := NewCellSeedingBlockState("细胞接种",
		scimath.CellCountInput{DilutionFactor: 2},
		scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10, TargetWellCount: 12},
	)
	cmp.ID = "matrix-seed-cmp"
	cmp.Compact = true
	cmp.SourceMode = "manual"
	cmp.Expanded.Set(true)
	ttCmp := ui.NewTesterWith(func() { RenderCellSeedingBlock(tok, cmp, false) }, 680, 760, ui.TesterOptions{})
	ttCmp.Frame()

	_, concBox := findPairedTextField(t, ttCmp, "活细胞浓度 (cells/mL)", 680)
	clickFieldAndTypeChars(t, ttCmp, concBox, "1e6")
	if cmp.SeedingInput.ActualStockCellsPerML == nil || *cmp.SeedingInput.ActualStockCellsPerML != 1e6 {
		t.Fatalf("expected ActualStockCellsPerML=1e6, got %v", cmp.SeedingInput.ActualStockCellsPerML)
	}
	assertHas(t, ttCmp, "可执行", "66 µL")
}

func TestSciBlock_RatioPrep_RealFormInteractionMatrix(t *testing.T) {
	tok := tokens.LightTokens()
	st := NewRatioPrepBlockState("工作液配制", "母液", "缓冲液",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: 12, OveragePct: 10},
	)
	st.ID = "matrix-ratio"
	st.SourceMode = "manual"
	changes := 0
	st.OnChange = func() {
		changes++
		st.SyncFromExternal(st.Input)
	}

	tt := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, st, false) }, 680, 680, ui.TesterOptions{})
	tt.Frame()

	// 1. Edit ratio denominator with hostile echo callback.
	_, denomBox := findPairedTextField(t, tt, "稀释比例 1 :", 680)
	clickFieldAndTypeChars(t, tt, denomBox, "25")
	if st.Input.RatioDenom != 25 {
		t.Fatalf("expected RatioDenom=25, got %v", st.Input.RatioDenom)
	}

	// 2. Invalid <= 1 and Inf values rejected gently without clearing draft or panicking.
	before := changes
	clickFieldAndTypeChars(t, tt, denomBox, "Inf")
	if !tt.HasText("稀释分母须大于等于 1") {
		t.Fatalf("expected gentle validation for Inf, got %v", tt.Texts())
	}
	if changes != before {
		t.Fatalf("invalid Inf should not emit OnChange")
	}
	clickFieldAndTypeChars(t, tt, denomBox, "50")
	if st.Input.RatioDenom != 50 {
		t.Fatalf("expected RatioDenom=50 after recovery, got %v", st.Input.RatioDenom)
	}

	// 3. Tab from 稀释比例 1 : -> 单孔用量(µL) and type 200 + Enter.
	tt.KeyPress(0, ui.KeyTab)
	tt.Frame()
	tt.KeyPress(ui.Ctrl, ui.KeyA)
	tt.KeyPress(0, ui.KeyBackspace)
	tt.Type(" 200 ")
	tt.Frame()
	tt.KeyPress(0, ui.KeyEnter)
	tt.Frame()
	if st.Input.VolumePerTargetUL != 200 || st.volTargetDraft.Peek() != "200" {
		t.Fatalf("expected Tab+Enter vol=200 trimmed, got val=%v draft=%q", st.Input.VolumePerTargetUL, st.volTargetDraft.Peek())
	}

	// 4. Compact mode overage negative validation & recovery.
	cmp := NewRatioPrepBlockState("工作液配制", "母液", "缓冲液",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: 12, OveragePct: 10},
	)
	cmp.ID = "matrix-ratio-cmp"
	cmp.Compact = true
	cmp.SourceMode = "manual"
	cmp.Expanded.Set(true)
	ttCmp := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, cmp, false) }, 540, 680, ui.TesterOptions{})
	ttCmp.Frame()

	_, ovBox := findPairedTextField(t, ttCmp, "余量(%)", 540)
	clickFieldAndTypeChars(t, ttCmp, ovBox, "-5")
	if !ttCmp.HasText("配制余量百分比不能为负") {
		t.Fatalf("expected negative overage validation error, got %v", ttCmp.Texts())
	}
	// Layout shifts down when the error banner appears; re-find the paired field and recover.
	_, ovBox = findPairedTextField(t, ttCmp, "余量(%)", 540)
	clickFieldAndTypeChars(t, ttCmp, ovBox, "20")
	if cmp.Input.OveragePct != 20 {
		t.Fatalf("expected OveragePct=20 after recovery, got %v", cmp.Input.OveragePct)
	}
}

func TestSciBlock_SerialDilution_RealFormInteractionMatrix(t *testing.T) {
	tok := tokens.LightTokens()

	for _, compact := range []bool{false, true} {
		name := "full"
		if compact {
			name = "compact"
		}
		t.Run(name, func(t *testing.T) {
			st := NewSerialDilutionBlockState("梯度稀释", 1000, 10, 4, 100)
			st.ID = "matrix-serial-" + name
			st.Compact = compact
			if compact {
				st.Expanded.Set(true)
			}
			changes := 0
			st.OnChange = func() {
				changes++
				st.SyncFromExternal(st.TopConc, st.DilutionFactor, st.StepCount, st.StepVolumeUL, st.DeadVolumeUL, st.IncludeZero)
			}

			tt := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, st, false) }, 680, 900, ui.TesterOptions{})
			tt.Frame()

			// 1. Character-by-character typing across ALL 5 fields without losing focus on any keystroke!
			_, topBox := findPairedTextField(t, tt, "起始浓度", 680)
			clickFieldAndTypeChars(t, tt, topBox, "500")
			if st.TopConc != 500 {
				t.Fatalf("expected TopConc=500, got %v", st.TopConc)
			}

			// Tab from 起始浓度 -> 浓度单位 (SelectQuiet) -> 稀释倍数 and type decimal "2.5"
			tt.KeyPress(0, ui.KeyTab)
			tt.Frame()
			tt.KeyPress(0, ui.KeyTab)
			tt.Frame()
			tt.KeyPress(ui.Ctrl, ui.KeyA)
			tt.KeyPress(0, ui.KeyBackspace)
			tt.Frame()
			for _, ch := range []string{"2", ".", "5"} {
				tt.Type(ch)
				tt.Frame()
				if active, _ := tt.TextInputActive(); !active {
					t.Fatalf("focus dropped in 稀释倍数 at %q", ch)
				}
			}
			if math.Abs(st.DilutionFactor-2.5) > 1e-9 {
				t.Fatalf("expected DilutionFactor=2.5, got %v (draft=%q)", st.DilutionFactor, st.factorDraft.Peek())
			}

			// 2. Edit 步数, 每步 µL, 死体积 µL
			_, stepBox := findPairedTextField(t, tt, "步数", 680)
			clickFieldAndTypeChars(t, tt, stepBox, "6")
			if st.StepCount != 6 || len(st.Steps) != 6 {
				t.Fatalf("expected 6 steps, got count=%d len=%d", st.StepCount, len(st.Steps))
			}

			_, volBox := findPairedTextField(t, tt, "每步 µL", 680)
			clickFieldAndTypeChars(t, tt, volBox, "80")
			if st.StepVolumeUL != 80 {
				t.Fatalf("expected StepVolumeUL=80, got %v", st.StepVolumeUL)
			}

			_, deadBox := findPairedTextField(t, tt, "死体积 µL", 680)
			clickFieldAndTypeChars(t, tt, deadBox, "12")
			if st.DeadVolumeUL != 12 {
				t.Fatalf("expected DeadVolumeUL=12, got %v", st.DeadVolumeUL)
			}

			// 3. Invalid inputs (non-numeric, <=1, out-of-range steps, negative dead vol, NaN):
			// gentle Chinese validation, ZERO raw English scimath errors, draft preserved, no OnChange emit!
			before := changes
			clickFieldAndTypeChars(t, tt, deadBox, "-4")
			if !tt.HasText("死体积不能为负") {
				t.Fatalf("expected Chinese error 死体积不能为负, got %v", tt.Texts())
			}
			for _, forbidden := range []string{"DeadVolumeUL", "TopConc", "DilutionFactor"} {
				if tt.HasText(forbidden) {
					t.Fatalf("raw English validation %q leaked to UI", forbidden)
				}
			}
			if changes != before {
				t.Fatalf("invalid dead volume must not emit OnChange")
			}
			// Recover dead vol with whitespace and Enter commit.
			_, deadBox = findPairedTextField(t, tt, "死体积 µL", 680)
			clickFieldAndTypeChars(t, tt, deadBox, " 10 ")
			tt.KeyPress(0, ui.KeyEnter)
			tt.Frame()
			if st.DeadVolumeUL != 10 || st.deadDraft.Peek() != "10" {
				t.Fatalf("expected dead vol recovered & trimmed to 10, got val=%v draft=%q", st.DeadVolumeUL, st.deadDraft.Peek())
			}

			_, stepBox = findPairedTextField(t, tt, "步数", 680)
			clickFieldAndTypeChars(t, tt, stepBox, "99")
			if !tt.HasText("步数须为 2–12") {
				t.Fatalf("expected out-of-range step count validation, got %v", tt.Texts())
			}
			_, stepBox = findPairedTextField(t, tt, "步数", 680)
			clickFieldAndTypeChars(t, tt, stepBox, "5")
			if st.StepCount != 5 || st.ValidationErr != "" {
				t.Fatalf("expected recovery to 5 steps, got count=%d err=%q", st.StepCount, st.ValidationErr)
			}

			// 4. Toggle 含空白 pill updates steps and IncludeZero state.
			if err := tt.Click("含空白"); err != nil {
				t.Fatalf("click 含空白: %v", err)
			}
			tt.Frame()
			if !st.IncludeZero || len(st.Steps) != 6 {
				t.Fatalf("expected IncludeZero=true and 6 steps (5+blank), got includeZero=%v len=%d", st.IncludeZero, len(st.Steps))
			}
		})
	}
}

func TestSciBlock_StandardCurveDoseResponseAndUnblind_FormStability(t *testing.T) {
	tok := tokens.LightTokens()

	// 1. StandardCurve compact mode switcher & point toggles
	stdSt := wave2StdFixture()
	stdSt.Compact = true
	stdSt.Expanded = ui.NewSignal(true)
	var models []string
	stdSt.OnModelChange = func(m string) { models = append(models, m) }
	ttStd := ui.NewTesterWith(func() { RenderStandardCurveBlock(tok, stdSt, false) }, 680, 680, ui.TesterOptions{})
	ttStd.Frame()
	if err := ttStd.Click("4PL"); err != nil {
		t.Fatalf("click 4PL: %v", err)
	}
	ttStd.Frame()
	if err := ttStd.Click("OLS"); err != nil {
		t.Fatalf("click OLS: %v", err)
	}
	ttStd.Frame()
	if len(models) != 2 || models[0] != "4pl" || models[1] != "ols" {
		t.Fatalf("expected 4pl -> ols callbacks, got %v", models)
	}

	// 2. DoseResponse compact mode switcher
	doseSt := wave2DoseFixture()
	doseSt.Compact = true
	doseSt.Expanded = ui.NewSignal(true)
	var modes []string
	doseSt.OnToggleMode = func(m string) { modes = append(modes, m) }
	ttDose := ui.NewTesterWith(func() { RenderDoseResponseBlock(tok, doseSt, false) }, 680, 680, ui.TesterOptions{})
	ttDose.Frame()
	if err := ttDose.Click("动力学"); err != nil {
		t.Fatalf("click 动力学: %v", err)
	}
	ttDose.Frame()
	if err := ttDose.Click("剂量–反应"); err != nil {
		t.Fatalf("click 剂量–反应: %v", err)
	}
	ttDose.Frame()
	if len(modes) != 2 || modes[0] != "kinetic" || modes[1] != "dose_response" {
		t.Fatalf("expected kinetic -> dose_response callbacks, got %v", modes)
	}

	// 3. GroupCompare unblind form: empty submit -> error -> type reason without losing focus -> error clears reactively -> submit succeeds
	var gotActor, gotReason string
	var gcSt *GroupCompareState
	gcSt = &GroupCompareState{
		ID: "gc-stable",
		Model: asterdoc.GroupCompareModel{
			Title:    "统计比较",
			TestKind: "welch_t",
			Blinded:  true,
		},
		OnUnblindAudit: func(actor, reason string) {
			gotActor, gotReason = actor, reason
			gcSt.Model.Blinded = false
		},
	}
	ttGC := ui.NewTesterWith(func() { RenderGroupCompareBlock(tok, gcSt, false) }, 680, 560, ui.TesterOptions{})
	ttGC.Frame()
	if err := ttGC.Click("记录原因并解盲"); err != nil {
		t.Fatalf("click unblind empty: %v", err)
	}
	ttGC.Frame()
	if !ttGC.HasText("解盲必须填写审计原因") {
		t.Fatalf("expected empty unblind reason error, got %v", ttGC.Texts())
	}
	// Locate actor and reason text fields in order.
	var fields []ui.Rect
	for _, info := range ttGC.AccessAll() {
		if !info.Offscreen && info.Role == ui.RoleTextField {
			fields = append(fields, info.Bounds)
		}
	}
	if len(fields) < 2 {
		t.Fatalf("expected 2 unblind inputs, got %d", len(fields))
	}
	clickFieldAndTypeChars(t, ttGC, fields[0], "Dr. Lin")
	clickFieldAndTypeChars(t, ttGC, fields[1], "统计复核通过")
	// Error badge must clear reactively while still typing without losing focus.
	if ttGC.HasText("解盲必须填写审计原因") {
		t.Fatalf("expected UnblindErr badge to clear reactively after typing reason")
	}
	if err := ttGC.Click("记录原因并解盲"); err != nil {
		t.Fatalf("click unblind valid: %v", err)
	}
	ttGC.Frame()
	if gotActor != "Dr. Lin" || gotReason != "统计复核通过" {
		t.Fatalf("expected OnUnblindAudit(Dr. Lin, 统计复核通过), got (%q, %q)", gotActor, gotReason)
	}
}

func TestActionWaitTerminology_UnifiedToWait(t *testing.T) {
	tok := tokens.LightTokens()
	runStart := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

	makeTimeline := func(density string) *ProportionalTimelineState {
		return &ProportionalTimelineState{
			ID:      "tl-wait-term-" + density,
			Density: density,
			Mode:    "design",
			NowFunc: func() time.Time { return runStart },
			Model: asterdoc.ProportionalTimelineModel{
				Title:           "时间线术语校验",
				BaseStartRFC333: runStart.Format(time.RFC3339),
				Intervals: []asterdoc.TimelineInterval{
					{ID: "iv-1", Label: "加样准备", Lane: "主流程", ActionKind: "hands_on", OffsetMin: 0, DurationMin: 30},
					{ID: "iv-2", Label: "静置反应", Lane: "主流程", ActionKind: "wait", OffsetMin: 30, DurationMin: 1500},
				},
			},
		}
	}

	for _, density := range []string{"medium", "micro"} {
		st := makeTimeline(density)
		tt := ui.NewTesterWith(func() { RenderProportionalTimelineBlock(tok, st, false) }, 900, 600, ui.TesterOptions{})
		tt.Frame()
		joined := strings.Join(tt.Texts(), "\n")
		for _, banned := range []string{"等待/孵育", "含跨天孵育", "孵育等待"} {
			if strings.Contains(joined, banned) {
				t.Fatalf("density=%s leaked banned wait label %q in:\n%s", density, banned, joined)
			}
		}
		if density == "medium" && !tt.HasText("等待") {
			t.Fatalf("expected 「等待」 badge in medium timeline, got:\n%s", joined)
		}
		if density == "micro" && !tt.HasText("含跨天等待") {
			t.Fatalf("expected 「含跨天等待」 summary in micro cross-day timeline, got:\n%s", joined)
		}
	}
}
