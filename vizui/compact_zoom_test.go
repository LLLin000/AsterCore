package vizui

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSemanticZoom_AllFiveBlocks_CompactExpandFooterAndDebug(t *testing.T) {
	tok := tokens.LightTokens()

	// 1. CellSeedingBlockState (SC-14) State A vs State B + Compact + Expand + Footer + DebugMode
	seedSt := NewCellSeedingBlockState("细胞接种 (SC-14) blk-seed-1",
		scimath.CellCountInput{DilutionFactor: 2},
		scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10, TargetWellCount: 12},
	)
	seedSt.ID = "blk-seed-1"
	seedSt.Compact = true
	seedSt.SourceMode = "manual"
	seedSt.CompactFooter = func() {
		ui.Text("写入实验记录").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Accent))
	}

	ttSeed := ui.NewTesterWith(func() { RenderCellSeedingBlock(tok, seedSt, false) }, 900, 600, ui.TesterOptions{})
	ttSeed.Frame()
	joinedA := strings.Join(ttSeed.Texts(), "\n")
	// State A: pending calculation, no fabricated stock/media volumes, SC-14/blk- hidden when DebugMode=false
	for _, want := range []string{"细胞接种", "待计算", "等待活细胞浓度或血球计数结果", "写入实验记录", "调整参数"} {
		if !strings.Contains(joinedA, want) {
			t.Fatalf("SC-14 State A missing %q in:\n%s", want, joinedA)
		}
	}
	for _, banned := range []string{"SC-14", "blk-seed-1"} {
		if strings.Contains(joinedA, banned) {
			t.Fatalf("SC-14 DebugMode=false leaked %q:\n%s", banned, joinedA)
		}
	}

	// Toggle Expanded accordion -> reveals authoritative inputs
	if err := ttSeed.Click("调整参数"); err != nil {
		t.Fatalf("click 调整参数 on seeding: %v", err)
	}
	ttSeed.Frame()
	assertHas(t, ttSeed, "活细胞浓度 (cells/mL)", "各大格活细胞", "每孔细胞")

	// State B1: Hemocytometer reading -> 血球计数测算 + executable volumes
	seedSt.SetSquareCounts([]int{75, 76, 74, 75}, nil, 2)
	ttSeed.Frame()
	assertHas(t, ttSeed, "血球计数测算", "可执行", "原细胞悬液", "培养基", "44 µL", "1.28 mL")

	// State B2: Direct concentration -> 直接录入 + executable volumes
	directConc := 1e6
	seedSt.SeedingInput.ActualStockCellsPerML = &directConc
	bumpRev(seedSt.Rev)
	ttSeed.Frame()
	assertHas(t, ttSeed, "直接录入", "可执行", "66 µL", "1.25 mL")

	// DebugMode=true reveals SC-14 / blk-*
	seedSt.DebugMode = true
	bumpRev(seedSt.Rev)
	ttSeed.Frame()
	assertHas(t, ttSeed, "SC-14", "blk-seed-1")

	// 2. RatioPrepBlockState (SC-11)
	ratioSt := NewRatioPrepBlockState("工作液配制 (SC-11)", "母液", "稀释液",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: 12, OveragePct: 10},
	)
	ratioSt.ID = "blk-ratio-1"
	ratioSt.Compact = true
	ratioSt.SourceMode = "manual"
	ratioSt.CompactFooter = func() {
		ui.Text("确认配液方案").Style(s.FontSize(float32(tok.TextMeta)))
	}
	ttRatio := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, ratioSt, false) }, 900, 600, ui.TesterOptions{})
	ttRatio.Frame()
	assertHas(t, ttRatio, "工作液配制", "1:10", "132 µL", "1.19 mL", "1.32 mL", "确认配液方案")
	if strings.Contains(strings.Join(ttRatio.Texts(), "\n"), "SC-11") {
		t.Fatalf("RatioPrep DebugMode=false leaked SC-11")
	}
	if err := ttRatio.Click("调整参数"); err != nil {
		t.Fatalf("click 调整参数 on ratio: %v", err)
	}
	ttRatio.Frame()
	assertHas(t, ttRatio, "稀释比例 1 :", "单孔用量(µL)")

	// 3. SerialDilutionBlockState
	serialSt := wave2SerialFixture()
	serialSt.Title = "连续稀释 (SC-13)"
	serialSt.Compact = true
	serialSt.CompactFooter = func() {
		ui.Text("应用梯度至孔板").Style(s.FontSize(float32(tok.TextMeta)))
	}
	ttSerial := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, serialSt, false) }, 900, 600, ui.TesterOptions{})
	ttSerial.Frame()
	assertHas(t, ttSerial, "连续稀释", "浓度跨度 (ng/mL)", "1000 → 1", "< 2 µL", "应用梯度至孔板")
	if strings.Contains(strings.Join(ttSerial.Texts(), "\n"), "SC-13") {
		t.Fatalf("SerialDilution DebugMode=false leaked SC-13")
	}
	if err := ttSerial.Click("调整参数"); err != nil {
		t.Fatalf("click 调整参数 on serial: %v", err)
	}
	ttSerial.Frame()
	assertHas(t, ttSerial, "起始浓度", "稀释倍数", "步数")

	// 4. StandardCurveBlockState
	stdSt := wave2StdFixture()
	stdSt.Title = "BCA 标准曲线 (SC-25)"
	stdSt.Compact = true
	stdSt.CompactFooter = func() {
		ui.Text("同步未知样反算").Style(s.FontSize(float32(tok.TextMeta)))
	}
	ttStd := ui.NewTesterWith(func() { RenderStandardCurveBlock(tok, stdSt, false) }, 900, 600, ui.TesterOptions{})
	ttStd.Frame()
	assertHas(t, ttStd, "BCA 标准曲线", "0.9980", "10–500 µg/mL", "U-low", "同步未知样反算")
	if strings.Contains(strings.Join(ttStd.Texts(), "\n"), "SC-25") {
		t.Fatalf("StandardCurve DebugMode=false leaked SC-25")
	}
	if err := ttStd.Click("调整参数"); err != nil {
		t.Fatalf("click 调整参数 on standard curve: %v", err)
	}
	ttStd.Frame()
	assertHas(t, ttStd, "拟合模型", "4PL")

	// 5. DoseResponseBlockState
	doseSt := wave2DoseFixture()
	doseSt.Title = "剂量反应 (SC-26)"
	doseSt.Compact = true
	doseSt.CompactFooter = func() {
		ui.Text("导出 IC50").Style(s.FontSize(float32(tok.TextMeta)))
	}
	ttDose := ui.NewTesterWith(func() { RenderDoseResponseBlock(tok, doseSt, false) }, 900, 600, ui.TesterOptions{})
	ttDose.Frame()
	assertHas(t, ttDose, "剂量反应", "拟合未收敛 · 暂不输出 IC50", "DrugA", "导出 IC50")
	if strings.Contains(strings.Join(ttDose.Texts(), "\n"), "SC-26") {
		t.Fatalf("DoseResponse DebugMode=false leaked SC-26")
	}
	if err := ttDose.Click("调整参数"); err != nil {
		t.Fatalf("click 调整参数 on dose response: %v", err)
	}
	ttDose.Frame()
	assertHas(t, ttDose, "曲线模式", "动力学")

	// 6. HideHeaderToggle=true suppresses duplicate header toggle when caller owns footer toggle
	ratioNoHdr := NewRatioPrepBlockState("工作液配制", "母液", "稀释液",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: 12, OveragePct: 10},
	)
	ratioNoHdr.ID = "blk-ratio-nohdr"
	ratioNoHdr.Compact = true
	ratioNoHdr.HideHeaderToggle = true
	ratioNoHdr.SourceMode = "manual"
	ttNoHdr := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, ratioNoHdr, true) }, 402, 874, ui.TesterOptions{})
	ttNoHdr.Frame()
	if ttNoHdr.HasText("调整参数") {
		t.Fatalf("HideHeaderToggle=true must suppress header 调整参数 pill, got %v", ttNoHdr.Texts())
	}

	// 7. CompactHeaderExtra + ReplaceCompactBadge=true omits built-in badge and renders extra
	ratioReplace := NewRatioPrepBlockState("工作液配制", "母液", "稀释液",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: 12, OveragePct: 10},
	)
	ratioReplace.ID = "blk-ratio-replace"
	ratioReplace.Compact = true
	ratioReplace.HideHeaderToggle = true
	ratioReplace.ReplaceCompactBadge = true
	ratioReplace.SourceMode = "manual"
	ratioReplace.CompactHeaderExtra = func() {
		ui.Text("试算草案").Style(s.FontSize(float32(tok.TextMeta)))
	}
	ttReplace := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, ratioReplace, false) }, 900, 600, ui.TesterOptions{})
	ttReplace.Frame()
	if ttReplace.HasText("1:10") {
		t.Fatalf("ReplaceCompactBadge=true must omit built-in 1:10 badge, got %v", ttReplace.Texts())
	}
	if !ttReplace.HasText("试算草案") {
		t.Fatalf("ReplaceCompactBadge=true must render CompactHeaderExtra, got %v", ttReplace.Texts())
	}

	// 8. ReplaceCompactBadge=false + CompactHeaderExtra!=nil renders both built-in badge and extra
	ratioBoth := NewRatioPrepBlockState("工作液配制", "母液", "稀释液",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: 12, OveragePct: 10},
	)
	ratioBoth.ID = "blk-ratio-both"
	ratioBoth.Compact = true
	ratioBoth.HideHeaderToggle = true
	ratioBoth.ReplaceCompactBadge = false
	ratioBoth.SourceMode = "manual"
	ratioBoth.CompactHeaderExtra = func() {
		ui.Text("Rev 2").Style(s.FontSize(float32(tok.TextMeta)))
	}
	ttBoth := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, ratioBoth, false) }, 900, 600, ui.TesterOptions{})
	ttBoth.Frame()
	assertHas(t, ttBoth, "1:10", "Rev 2")
}

func TestWBMembraneAndThermocyclerCraftAndWellRoleColor(t *testing.T) {
	for _, tok := range []tokens.Tokens{tokens.LightTokens(), tokens.DarkTokens()} {
		// WellRoleColor smoke across all standard roles
		for _, role := range []string{"sample", "standard", "ntc", "blank", "positive_control", "negative_control", "vehicle"} {
			if !WellRoleColor(tok, role).IsSet() {
				t.Fatalf("WellRoleColor(%q) returned unset color", role)
			}
		}

		// WB Membrane with 50 kDa cut line added (must render cleanly desktop + mobile)
		wb := asterdoc.DefaultWBMembraneModel()
		wb.CutLines = append(wb.CutLines, asterdoc.WBCutLine{ID: "cut-50", CutKDa: 50, Label: "50 kDa"})
		asterdoc.AssignTargetsToStrips(&wb)
		wbSt := &WBMembraneState{ID: "wb-craft", Model: wb, Rev: ui.NewSignal(uint64(1))}
		for _, sz := range []struct {
			w, h   float32
			mobile bool
		}{{1000, 700, false}, {402, 874, true}} {
			tt := ui.NewTesterWith(func() { RenderWBMembraneBlock(tok, wbSt, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
			tt.Frame()
			assertHas(t, tt, "Western Blot", "Anti-COL1A1", "Anti-Vinculin", "Anti-GAPDH")
		}

		// Thermocycler Touchdown PCR (6+ steps) desktop + mobile
		tcSt := &ThermocyclerState{ID: "tc-craft", Model: asterdoc.DefaultThermocyclerModel("touchdown_pcr"), Rev: ui.NewSignal(uint64(1))}
		for _, sz := range []struct {
			w, h   float32
			mobile bool
		}{{1000, 700, false}, {402, 874, true}} {
			tt := ui.NewTesterWith(func() { RenderThermocyclerBlock(tok, tcSt, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
			tt.Frame()
			assertHas(t, tt, "Touchdown", "热盖")
		}
	}
}

func TestWave4InstrumentsV3_LightDarkAndDebugMode(t *testing.T) {
	// 1. SerialDilution hides developer density pills unless DebugMode is true
	tok := tokens.LightTokens()
	sd := wave2SerialFixture()
	sd.DebugMode = false
	ttSD := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, sd, false) }, 1180, 900, ui.TesterOptions{})
	ttSD.Frame()
	for _, devPill := range []string{"micro", "compact", "body", "operate"} {
		if ttSD.HasText(devPill) {
			t.Fatalf("SerialDilution DebugMode=false must hide developer pill %q, got %v", devPill, ttSD.Texts())
		}
	}
	sd.DebugMode = true
	bumpRev(sd.Rev)
	ttSD.Frame()
	assertHas(t, ttSD, "micro", "compact", "body", "operate")

	// 2. Render all 5 instruments cleanly in Light and Dark (and export PNGs when ASTERVIZ_SCREENSHOT_DIR is set)
	outDir := os.Getenv("ASTERVIZ_SCREENSHOT_DIR")
	if outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	renderAndCheck := func(name string, w, h float32, dark bool, mobile bool, view func(tokens.Tokens), wants ...string) {
		tk := tokens.LightTokens()
		if dark {
			tk = tokens.DarkTokens()
		}
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(float32(tk.Spacing16)),
				s.Background(tk.Canvas),
			).Children(func() {
				view(tk)
			})
		}, w, h, ui.TesterOptions{Dark: dark})
		tt.Frame()
		if len(wants) > 0 {
			assertHas(t, tt, wants...)
		}
		if outDir != "" {
			img := tt.Image()
			f, err := os.Create(filepath.Join(outDir, name))
			if err != nil {
				t.Fatalf("Create(%s): %v", name, err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatalf("png.Encode(%s): %v", name, err)
			}
		}
	}

	wbModel := asterdoc.NewWBMembraneFromGel("plate-gel", asterdoc.DefaultGelLanesModel("sds_page"))
	wbModel.CutLines = append(wbModel.CutLines, asterdoc.WBCutLine{ID: "cut-50", CutKDa: 50, Label: "50 kDa"})
	asterdoc.AssignTargetsToStrips(&wbModel)

	for _, dark := range []bool{false, true} {
		themeTag := "light"
		if dark {
			themeTag = "dark"
		}
		renderAndCheck("v3_wb_"+themeTag+".png", 1040, 560, dark, false, func(tk tokens.Tokens) {
			st := &WBMembraneState{ID: "wb-v3", Model: wbModel, GelLabel: "SDS-PAGE 凝胶", Rev: ui.NewSignal(uint64(1))}
			RenderWBMembraneBlock(tk, st, false)
		}, "对数 kDa 标尺", "来源凝胶 SDS-PAGE 凝胶", "外推/未校准区间")

		renderAndCheck("v3_gel_"+themeTag+".png", 1040, 560, dark, false, func(tk tokens.Tokens) {
			st := &GelLanesState{ID: "gel-v3", Model: asterdoc.DefaultGelLanesModel("sds_page"), SelectedLane: 2, Rev: ui.NewSignal(uint64(1))}
			RenderGelLanesBlock(tk, st, false)
		}, "SDS-PAGE", "Ladder", "Control 1")

		renderAndCheck("v3_tc_"+themeTag+".png", 1040, 500, dark, false, func(tk tokens.Tokens) {
			st := &ThermocyclerState{ID: "tc-v3", Model: asterdoc.DefaultThermocyclerModel("rt_qpcr_sybr"), Rev: ui.NewSignal(uint64(1))}
			RenderThermocyclerBlock(tk, st, false)
		}, "SYBR Green qPCR", "热盖 105°C", "光学读数")

		renderAndCheck("v3_serial_"+themeTag+".png", 900, 620, dark, false, func(tk tokens.Tokens) {
			st := NewSerialDilutionBlockState("抗生素系列稀释", 1000, 10, 5, 10)
			RenderSerialDilutionBlock(tk, st, false)
		}, "抗生素系列稀释", "微体积警报 (< 2 µL)", "S1")

		renderAndCheck("v3_mm_"+themeTag+".png", 900, 520, dark, false, func(tk tokens.Tokens) {
			st := &MasterMixState{ID: "mm-v3", Model: asterdoc.DefaultMasterMixBlockModel(), Rev: ui.NewSignal(uint64(1))}
			RenderMasterMixBlock(tk, st, false)
		}, "qPCR Master Mix", "RNase-free Water", "预混总管合计", "逐孔单加（不进总管）")
	}
}
