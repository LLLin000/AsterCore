package vizui

import (
	"math"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestStandardCurve_ExcludedPointKeepsResidualsAndNoDragMutation(t *testing.T) {
	tok := tokens.LightTokens()
	st := &StandardCurveBlockState{
		Title:     "ELISA 4PL 标曲",
		Metric:    "OD450",
		Unit:      "pg/mL",
		Model:     "4pl",
		Converged: true,
		R2:        0.999,
		Bottom:    2.1,
		Top:       0.1,
		EC50:      50,
		HillSlope: 1.0,
		Rev:       ui.NewSignal(uint64(1)),
		Points: []StandardPointSpec{
			{Label: "S1", X: 1, Y: 0.14, Included: true},
			{Label: "S2", X: 10, Y: 0.43, Included: true},
			{Label: "S3", X: 50, Y: 1.10, Included: true},
			{Label: "S4", X: 200, Y: 1.70, Included: true},
			{Label: "S5", X: 500, Y: 9.50, Included: false, Excluded: true}, // outlier excluded
			{Label: "S6", X: 1000, Y: 2.00, Included: true},
		},
		// Direct included-only slice from analysis.FitStandardCurve (len=5 < len(Points)=6)
		Residuals: []float64{0.001, -0.002, 0.003, -0.001, 0.002},
		CurveSamples: []CurvePlotPoint{
			{1, 0.139}, {10, 0.432}, {50, 1.097}, {200, 1.701}, {500, 1.918}, {1000, 1.998},
		},
		FitWarnings: []string{
			"4PL EC50 (2000) lies outside calibration range [1, 1000]; curve fit may be ambiguous",
		},
	}

	if !st.useLog10X() {
		t.Fatal("expected 4PL to default to log10 X scale")
	}

	// Verify ResolveStandardResiduals aligns ALL 6 points, including computed audit residual for S5.
	res, ok := ResolveStandardResiduals(st)
	if !ok || len(res) != 6 {
		t.Fatalf("expected all 6 residuals resolved even with excluded point, got ok=%v len=%d", ok, len(res))
	}
	if math.Abs(res[5]-0.002) > 1e-9 {
		t.Fatalf("expected included point S6 residual 0.002, got %v", res[5])
	}
	wantS5 := 9.50 - (2.1 + (0.1-2.1)/(1+math.Pow(500.0/50.0, 1.0)))
	if math.Abs(res[4]-wantS5) > 1e-6 {
		t.Fatalf("expected excluded point S5 true residual %.4f, got %.4f", wantS5, res[4])
	}

	origX := st.Points[0].X
	origY := st.Points[0].Y
	tt := ui.NewTesterWith(func() { RenderStandardCurveBlock(tok, st, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	if strings.Contains(joined, "非 OLS 模型未提供采样残差数据") {
		t.Fatalf("residual plot must remain visible when 1 point is excluded:\n%s", joined)
	}
	assertHas(t, tt, "残差（实测 − 拟合）", "4PL EC50 落在校准范围之外")

	// Clicking point pill ONLY toggles include/exclude; measured X/Y NEVER mutate.
	if err := tt.Click("S1 (1,0.14)"); err != nil {
		t.Fatalf("click S1 toggle pill: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if st.Points[0].isIncluded() {
		t.Fatal("expected S1 toggled to excluded")
	}
	if st.Points[0].X != origX || st.Points[0].Y != origY {
		t.Fatalf("measured point coordinates must NEVER mutate: got (%v,%v) want (%v,%v)", st.Points[0].X, st.Points[0].Y, origX, origY)
	}
}

func TestDoseResponse_MultiArmDistinctCurvesAndReadOnly(t *testing.T) {
	tok := tokens.LightTokens()
	st := &DoseResponseBlockState{
		Title:  "多药物 IC50 对比",
		Mode:   "dose_response",
		XLabel: "浓度 µM",
		YLabel: "存活率 %",
		Rev:    ui.NewSignal(uint64(1)),
		Arms: []DoseResponseArm{
			{
				GroupName: "CompoundA",
				ColorIdx:  0, // deliberately both 0 to verify distinct auto-color fallback
				Converged: true,
				IC50Text:  "1.2 µM",
				R2:        0.99,
				Points: []DoseSummarySpec{
					{XLabel: "0.1", XVal: 0.1, N: 3, Mean: 98, SD: 2},
					{XLabel: "1", XVal: 1, N: 4, Mean: 55, SD: 3},
					{XLabel: "10", XVal: 10, N: 2, Mean: 12, SD: 2},
				},
				CurveSamples: []CurvePlotPoint{{0.1, 98}, {1, 55}, {10, 12}},
			},
			{
				GroupName:         "CompoundB",
				ColorIdx:          0,
				Converged:         true,
				IC50Text:          "5.8 µM",
				R2:                0.96,
				IncompletePlateau: true,
				Points: []DoseSummarySpec{
					{XLabel: "0.1", XVal: 0.1, N: 3, Mean: 99, SD: 2},
					{XLabel: "1", XVal: 1, N: 3, Mean: 85, SD: 4},
					{XLabel: "10", XVal: 10, N: 3, Mean: 40, SD: 5},
				},
				CurveSamples: []CurvePlotPoint{{0.1, 99}, {1, 85}, {10, 40}},
			},
			{
				GroupName:      "FlatCtrl",
				ColorIdx:       0,
				Converged:      false,
				ConvergenceErr: "动态范围不足",
				Points: []DoseSummarySpec{
					{XLabel: "0.1", XVal: 0.1, N: 3, Mean: 100, SD: 2},
					{XLabel: "10", XVal: 10, N: 3, Mean: 99, SD: 2},
				},
				CurveSamples: []CurvePlotPoint{{0.1, 100}, {10, 99}},
			},
		},
	}

	resolved := ResolvedDoseArmCurves(st)
	if len(resolved) != 3 {
		t.Fatalf("expected 3 resolved arm entries, got %d", len(resolved))
	}
	if resolved[0].Source != "arm_samples" || resolved[1].Source != "arm_samples" {
		t.Fatalf("both converged arms must keep independent curve samples: %+v", resolved)
	}
	if resolved[0].ColorIdx == resolved[1].ColorIdx {
		t.Fatalf("multi-arm curves sharing ColorIdx=0 must auto-separate colors: %+v", resolved)
	}
	if resolved[1].Samples[1].Y == resolved[0].Samples[1].Y {
		t.Fatal("Arm 1 curve must not collapse onto Arm 0 samples")
	}
	if resolved[2].Source != "none" || len(resolved[2].Samples) != 0 {
		t.Fatalf("non-converged arm must suppress fitted curve, got %+v", resolved[2])
	}

	// Render desktop & mobile; Arm 1 warning + true n range label (n=2–4) must appear.
	for _, sz := range []struct {
		w, h   float32
		mobile bool
	}{{1180, 900, false}, {402, 874, true}} {
		tt := ui.NewTesterWith(func() { RenderDoseResponseBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "CompoundA", "CompoundB", "FlatCtrl", "平台未完全收敛", "n=2–4")
	}

	// ReadOnly mode must block mode toggling.
	ro := *st
	ro.ReadOnly = true
	ro.Rev = ui.NewSignal(uint64(1))
	toggled := false
	ro.OnToggleMode = func(string) { toggled = true }
	ttRO := ui.NewTesterWith(func() { RenderDoseResponseBlock(tok, &ro, false) }, 1180, 900, ui.TesterOptions{})
	ttRO.Frame()
	if err := ttRO.Click("动力学"); err == nil {
		ttRO.Frame()
		if toggled || ro.Mode != "dose_response" {
			t.Fatalf("ReadOnly mode must block switching mode: toggled=%v mode=%q", toggled, ro.Mode)
		}
	}
}

func TestGroupCompare_WilcoxonAndPairingWarnUI(t *testing.T) {
	tok := tokens.LightTokens()
	st := &GroupCompareState{
		ID:  "gc-w-ui",
		Rev: ui.NewSignal(uint64(1)),
		Model: asterdoc.GroupCompareModel{
			ID:            "gc-w-ui",
			Title:         "配对 qPCR Wilcoxon",
			CompareMode:   "ddct_qpcr",
			TestKind:      "wilcoxon_signed_rank",
			TestScale:     "delta_ct",
			ControlGroup:  "Control",
			ReferenceGene: "GAPDH",
			TargetGene:    "COL1A1",
			Blinded:       false,
			Rows: []asterdoc.GroupCompareInputRow{
				{Group: "Control", SampleID: "C1", PairID: "P1", Gene: "COL1A1", Value: 25.0},
				{Group: "Control", SampleID: "C1", PairID: "P1", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Drug", SampleID: "D1", PairID: "P1", Gene: "COL1A1", Value: 22.0},
				{Group: "Drug", SampleID: "D1", PairID: "P1", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Control", SampleID: "C2", PairID: "P2", Gene: "COL1A1", Value: 26.0},
				{Group: "Control", SampleID: "C2", PairID: "P2", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Drug", SampleID: "D2", PairID: "P2", Gene: "COL1A1", Value: 23.0},
				{Group: "Drug", SampleID: "D2", PairID: "P2", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Control", SampleID: "C3", PairID: "P3", Gene: "COL1A1", Value: 25.4},
				{Group: "Control", SampleID: "C3", PairID: "P3", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Drug", SampleID: "D3", PairID: "P3", Gene: "COL1A1", Value: 22.3},
				{Group: "Drug", SampleID: "D3", PairID: "P3", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Control", SampleID: "C4", PairID: "P4", Gene: "COL1A1", Value: 24.8},
				{Group: "Control", SampleID: "C4", PairID: "P4", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Drug", SampleID: "D4", PairID: "P4", Gene: "COL1A1", Value: 21.9},
				{Group: "Drug", SampleID: "D4", PairID: "P4", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Control", SampleID: "C5", PairID: "P5", Gene: "COL1A1", Value: 25.2},
				{Group: "Control", SampleID: "C5", PairID: "P5", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Drug", SampleID: "D5", PairID: "P5", Gene: "COL1A1", Value: 22.1},
				{Group: "Drug", SampleID: "D5", PairID: "P5", Gene: "GAPDH", IsReference: true, Value: 20},
				{Group: "Drug", SampleID: "D6", PairID: "P6", Gene: "COL1A1", Value: 24.0},
				{Group: "Drug", SampleID: "D6", PairID: "P6", Gene: "GAPDH", IsReference: true, Value: 20},
			},
		},
	}
	tt := ui.NewTesterWith(func() { RenderGroupCompareBlock(tok, st, false) }, 1180, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "Wilcoxon 配对", "Wilcoxon signed-rank", "W=0.00", "P6")
}
