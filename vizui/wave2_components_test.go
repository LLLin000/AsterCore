package vizui

import (
	"math"
	"strings"
	"testing"

	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func fptr(v float64) *float64 { return &v }

func wave2PlateFixture() *PlateHeatmapState {
	st := NewPlateHeatmapState("p1", "CCK-8 活力板", 24, "OD450", "OD")
	st.Wells["A1"] = PlateHeatmapWell{WellID: "A1", GroupID: "ctrl", GroupName: "对照", SampleID: "S1", Value: fptr(0.2), Status: "ok"}
	st.Wells["A2"] = PlateHeatmapWell{WellID: "A2", GroupID: "ctrl", GroupName: "对照", SampleID: "S2", Value: fptr(1.8), Status: "ok"}
	st.Wells["A3"] = PlateHeatmapWell{WellID: "A3", GroupID: "drug", GroupName: "药物", SampleID: "S3", Value: fptr(9.9), RawValue: "9.9", Status: "overflow"}
	st.Wells["B1"] = PlateHeatmapWell{WellID: "B1", GroupID: "drug", GroupName: "药物", SampleID: "S4", Value: fptr(0.9), Status: "excluded", ExcludeReason: "气泡"}
	st.Wells["B2"] = PlateHeatmapWell{WellID: "B2", GroupID: "ctrl", GroupName: "对照", Status: "missing"}
	st.SelectedWell = "A2"
	return st
}

func wave2SerialFixture() *SerialDilutionBlockState {
	// factor 10, stepVol 10 -> transfer 1 uL < 2 uL warning
	st := NewSerialDilutionBlockState("抗生素系列稀释", 1000, 10, 4, 10)
	st.ConcUnit = "ng/mL"
	st.Recompute()
	return st
}

func wave2StdFixture() *StandardCurveBlockState {
	return &StandardCurveBlockState{
		Title: "BCA 标准曲线", Metric: "蛋白浓度", Unit: "µg/mL", Model: "ols",
		Converged: true, R2: 0.998, RMSE: 0.02, LLOQ: 10, ULOQ: 500,
		EquationText: "y = 0.001x + 0.05",
		Rev:          ui.NewSignal(uint64(1)),
		Points: []StandardPointSpec{
			{Label: "P0", X: 0, Y: 0.05, Included: true},
			{Label: "P1", X: 10, Y: 0.06, Included: true},
			{Label: "P2", X: 100, Y: 0.15, Included: true},
			{Label: "P3", X: 500, Y: 0.55, Included: true},
			{Label: "P4", X: 1000, Y: 1.05, Included: true},
		},
		Unknowns: []UnknownReadoutSpec{
			{Label: "U-low", Signal: 0.055, Conc: fptr(5)},
			{Label: "U-mid", Signal: 0.25, Conc: fptr(200)},
			{Label: "U-high", Signal: 1.2, Conc: fptr(800)},
		},
	}
}

func wave2DoseFixture() *DoseResponseBlockState {
	sev := 92.0
	mid := 48.0
	return &DoseResponseBlockState{
		Title: "剂量反应", Mode: "dose_response", XLabel: "浓度 µM", YLabel: "存活率 %",
		Rev: ui.NewSignal(uint64(1)),
		Arms: []DoseResponseArm{
			{GroupName: "Vehicle", ColorIdx: 0, Converged: true, IC50Text: "—", R2: 0.99, Points: []DoseSummarySpec{
				{XLabel: "0", XVal: 0, N: 3, Mean: 100, SD: 4, SEM: 2.3},
				{XLabel: "1", XVal: 1, N: 3, Mean: 98, SD: 5, SEM: 2.9},
			}},
			{GroupName: "DrugA", ColorIdx: 1, Converged: false, ConvergenceErr: "梯度不足", IC50Text: "9.99 µM", R2: 0.42, Points: []DoseSummarySpec{
				{XLabel: "0", XVal: 0, N: 3, Mean: 100, SD: 3, SEM: 1.7, FittedY: &sev},
				{XLabel: "1", XVal: 1, N: 3, Mean: 82, SD: 6, SEM: 3.5, FittedY: &mid},
				{XLabel: "10", XVal: 10, N: 3, Mean: 35, SD: 7, SEM: 4.0},
			}},
		},
	}
}

func assertHas(t *testing.T, tt *ui.Tester, subs ...string) {
	t.Helper()
	joined := strings.Join(tt.Texts(), "\n")
	for _, s := range subs {
		if !strings.Contains(joined, s) {
			t.Fatalf("expected text %q in UI, got:\n%s", s, joined)
		}
	}
}

func TestWave2PlateHeatmapDesktopAndMobile(t *testing.T) {
	tok := tokens.LightTokens()
	for _, sz := range []struct {
		w, h   float32
		mobile bool
	}{{1120, 900, false}, {402, 874, true}} {
		st := wave2PlateFixture()
		var selected string
		st.OnSelectWell = func(id string) { selected = id }
		tt := ui.NewTesterWith(func() { RenderPlateHeatmap(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "CCK-8 活力板", "OD450", "读数热图", "分组排布", "ok 2", "missing", "overflow 1", "excluded 1", "A2", "对照")
		// toggle exclude via inspector pill (selected A2 ok)
		if err := tt.Click("排除该孔"); err != nil {
			t.Fatalf("click exclude: %v texts=%v", err, tt.Texts())
		}
		tt.Frame()
		if st.Wells["A2"].Status != "excluded" {
			t.Fatalf("expected A2 excluded after toggle, got %+v", st.Wells["A2"])
		}
		// layer switch
		if err := tt.Click("分组排布"); err != nil {
			t.Fatalf("click groups layer: %v", err)
		}
		tt.Frame()
		if st.LayerMode != "groups" {
			t.Fatalf("expected groups layer, got %q", st.LayerMode)
		}
		_ = selected
	}
}

func TestWave2SerialDilutionDesktopAndMobile(t *testing.T) {
	tok := tokens.LightTokens()
	// solver direct checks
	steps, errStr := ComputeSerialDilutionSteps(1000, 10, 4, 10, 0, false)
	if errStr != "" || len(steps) != 4 {
		t.Fatalf("solver err=%q steps=%v", errStr, steps)
	}
	if math.Abs(steps[3].TransferUL-1) > 1e-9 || math.Abs(steps[3].DiluentUL-9) > 1e-9 || !steps[1].MicroPipetteWarn || !steps[3].MicroPipetteWarn {
		t.Fatalf("expected reverse-calculated <2uL warn steps, got s1=%+v s3=%+v", steps[1], steps[3])
	}
	if steps[0].Concentration != 1000 || steps[1].Concentration != 100 {
		t.Fatalf("conc ladder wrong %+v", steps)
	}
	for _, sz := range []struct {
		w, h   float32
		mobile bool
	}{{1120, 900, false}, {402, 874, true}} {
		st := wave2SerialFixture()
		tt := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "抗生素系列稀释", "微体积警报 (< 2 µL)", "< 2 µL", "S1", "1000", "移入")
		if !st.HasMicroWarn() {
			t.Fatal("expected micro warn")
		}
	}
}

func TestWave2StandardCurveDesktopAndMobile(t *testing.T) {
	tok := tokens.LightTokens()
	for _, sz := range []struct {
		w, h   float32
		mobile bool
	}{{1120, 900, false}, {402, 874, true}} {
		st := wave2StdFixture()
		var model string
		st.OnModelChange = func(m string) { model = m }
		tt := ui.NewTesterWith(func() { RenderStandardCurveBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "BCA 标准曲线", "OLS", "1/x", "4PL", "R² = 0.9980", "定量区间 10–500", "<LLOQ", ">ULOQ", "U-low", "U-mid", "残差")
		if err := tt.Click("4PL"); err != nil {
			t.Fatalf("click 4PL: %v texts=%v", err, tt.Texts())
		}
		tt.Frame()
		if st.Model != "4pl" || model != "4pl" {
			t.Fatalf("expected 4pl model, got state=%q cb=%q", st.Model, model)
		}
	}
	// non-converged banner
	st := wave2StdFixture()
	st.Converged = false
	st.ConvergenceErr = "雅可比奇异"
	tt := ui.NewTesterWith(func() { RenderStandardCurveBlock(tok, st, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "模型未收敛", "雅可比奇异")
}

func TestStandardCurve4PLHonestDisplay(t *testing.T) {
	tok := tokens.LightTokens()
	st := wave2StdFixture()
	st.Model = "4pl"
	st.EquationText = ""
	st.Converged = true
	tt := ui.NewTesterWith(func() { RenderStandardCurveBlock(tok, st, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "4PL / 加权拟合结果以顶部方程与 R² 为准，此处展示实测标准点")
	assertHas(t, tt, "非 OLS 模型未提供采样残差数据，此处不绘制线性近似残差")
	joined := strings.Join(tt.Texts(), "\n")
	if strings.Contains(joined, "y = ") {
		t.Fatalf("4PL without EquationText must not fabricate OLS equation, got: %s", joined)
	}

	// Real 4PL curve samples + real residuals + excluded outlier + fit warnings
	stReal := wave2StdFixture()
	stReal.Model = "4pl"
	stReal.Converged = true
	stReal.Points[0].Included = false
	stReal.Points[0].Excluded = true
	stReal.CurveSamples = []CurvePlotPoint{{0, 0.05}, {50, 0.12}, {200, 0.35}, {500, 0.65}, {1000, 0.98}}
	stReal.Residuals = []float64{2.5, 0.01, -0.01, 0.005, -0.008}
	stReal.RelativeErrorsPct = []float64{99, 1.2, -0.8, 0.4, -0.5}
	stReal.AmbiguousFit = true
	stReal.FitWarnings = []string{"高浓度平台斜率偏弱"}
	ttReal := ui.NewTesterWith(func() { RenderStandardCurveBlock(tok, stReal, false) }, 1120, 900, ui.TesterOptions{})
	ttReal.Frame()
	assertHas(t, ttReal, "残差（含 %RE 校准审计）", "拟合存在歧义", "高浓度平台斜率偏弱")
	joinedReal := strings.Join(ttReal.Texts(), "\n")
	if strings.Contains(joinedReal, "非 OLS 模型未提供采样残差数据") {
		t.Fatalf("must render real residuals when Residuals slice matches Points:\n%s", joinedReal)
	}
	if strings.Contains(joinedReal, "此处展示实测标准点") {
		t.Fatalf("must hide scatter-only fallback when CurveSamples provided:\n%s", joinedReal)
	}
}

func TestDoseResponseLog10AndPrismMetrics(t *testing.T) {
	tok := tokens.LightTokens()
	zp := 0.72
	st := wave2DoseFixture()
	st.Arms[1].Converged = true
	st.Arms[1].IC50Text = "1.8 µM"
	st.CurveSamples = []CurvePlotPoint{{0.1, 99}, {1, 80}, {10, 35}, {100, 12}}
	st.HasParams = true
	st.Top = 100
	st.Bottom = 10
	st.HillSlope = -1.25
	st.IC50Type = "Absolute IC50"
	st.ExtrapolatedIC50 = true
	st.IncompletePlateau = true
	st.AmbiguousFit = true
	st.ZPrime = &zp
	st.ZPrimeGrade = "Excellent"

	tt := ui.NewTesterWith(func() { RenderDoseResponseBlock(tok, st, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "log₁₀(浓度 µM) →", "HillSlope = -1.25", "Top–Bottom = 90", "Absolute IC50", "Z' = 0.720 · 优秀", "外推 IC50", "平台未完全收敛", "拟合存在歧义")
}

func TestSerialDilutionBlankLabelAndDiscard(t *testing.T) {
	st := NewSerialDilutionBlockState("空白与弃液", 100, 2, 4, 50)
	st.ConcUnit = "ng/mL"
	st.IncludeZero = true
	st.Replicates = 2
	st.Recompute()
	if len(st.Steps) != 5 {
		t.Fatalf("expected 5 steps with blank, got %d", len(st.Steps))
	}
	if !isBlankStepLabel(st.Steps[4].Label) {
		t.Fatalf("expected scimath blank label to match isBlankStepLabel, got %q", st.Steps[4].Label)
	}
	// Render with DiscardUL populated
	st.Steps[3].DiscardUL = 15
	st.TotalDiscardUL = 15
	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, st, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "弃液 15 µL", "0 ng/mL")
}

func TestWave2DoseResponseDesktopAndMobile(t *testing.T) {
	tok := tokens.LightTokens()
	for _, sz := range []struct {
		w, h   float32
		mobile bool
	}{{1120, 900, false}, {402, 874, true}} {
		st := wave2DoseFixture()
		var mode string
		st.OnToggleMode = func(m string) { mode = m }
		tt := ui.NewTesterWith(func() { RenderDoseResponseBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "剂量反应", "拟合未收敛 · 暂不输出 IC50", "DrugA", "IC50", "未收敛", "均值 ± SD")
		joined := strings.Join(tt.Texts(), "\n")
		// fabricated IC50 for non-converged arm must be suppressed in summary
		if strings.Contains(joined, "IC50 9.99") {
			t.Fatalf("must not show fabricated IC50 for non-converged arm:\n%s", joined)
		}
		if err := tt.Click("动力学"); err != nil {
			t.Fatalf("click kinetic: %v", err)
		}
		tt.Frame()
		if st.Mode != "kinetic" || mode != "kinetic" {
			t.Fatalf("expected kinetic, got %q/%q", st.Mode, mode)
		}
		joined2 := strings.Join(tt.Texts(), "\n")
		if strings.Contains(joined2, "暂不输出 IC50") {
			t.Fatalf("kinetic mode must not show dose guard banner:\n%s", joined2)
		}
	}
}

func TestWave2BrowserItemsSearchAndClick(t *testing.T) {
	tok := tokens.LightTokens()
	if len(DefaultWave1BrowserItems()) != 6 {
		t.Fatalf("wave1 items must stay 6, got %d", len(DefaultWave1BrowserItems()))
	}
	w2 := DefaultWave2BrowserItems()
	if len(w2) != 5 {
		t.Fatalf("expected 5 wave2 items, got %d", len(w2))
	}
	kinds := map[string]bool{}
	for _, it := range w2 {
		kinds[it.Kind] = true
	}
	for _, want := range []string{"plate_heatmap", "serial_dilution", "standard_curve", "dose_response", "data_table"} {
		if !kinds[want] {
			t.Fatalf("wave2 missing %q", want)
		}
	}
	if len(DefaultAllBrowserItems()) != 35 {
		t.Fatalf("expected 35 all items (Wave 1..6), got %d", len(DefaultAllBrowserItems()))
	}
	var inserted string
	st := NewWave2ComponentBrowserState(func(kind string) { inserted = kind })
	tt := ui.NewTesterWith(func() { RenderComponentBrowser(tok, st, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "四状态孔板热图", "标准曲线", "剂量反应 / 动力学")
	// search filter: query 热图
	st.Query.Set("热图")
	tt.Frame()
	assertHas(t, tt, "四状态孔板热图")
	if err := tt.Click("四状态孔板热图"); err != nil {
		t.Fatalf("click heatmap item: %v texts=%v", err, tt.Texts())
	}
	if inserted != "plate_heatmap" || st.LastKind != "plate_heatmap" {
		t.Fatalf("expected plate_heatmap insert, got inserted=%q last=%q", inserted, st.LastKind)
	}
	// mobile render smoke
	st2 := NewAllComponentBrowserState(func(string) {})
	tt2 := ui.NewTesterWith(func() { RenderComponentBrowser(tok, st2, true) }, 402, 874, ui.TesterOptions{})
	tt2.Frame()
	assertHas(t, tt2, "插入科学组件")
}
