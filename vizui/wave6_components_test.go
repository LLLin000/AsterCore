package vizui

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestWave6Components_AllTenDesktopAndMobileAndBrowser(t *testing.T) {
	tok := tokens.LightTokens()
	sizes := []struct {
		name   string
		w, h   float32
		mobile bool
	}{
		{"desktop", 1180, 900, false},
		{"mobile", 402, 874, true},
	}

	for _, sz := range sizes {
		st1 := &CryoBoxState{ID: "c1", Model: asterdoc.BlankCryoBoxModel(), Rev: ui.NewSignal(uint64(1))}
		tt1 := ui.NewTesterWith(func() { RenderCryoBoxBlock(tok, st1, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt1.Frame()
		assertHas(t, tt1, "冻存盒与样本架", "9x9")

		st2 := &CultureDishState{ID: "d1", Model: asterdoc.BlankCultureDishModel(), Rev: ui.NewSignal(uint64(1))}
		tt2 := ui.NewTesterWith(func() { RenderCultureDishBlock(tok, st2, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt2.Frame()
		assertHas(t, tt2, "培养皿与 Transwell", "cm²")

		st3 := &AnimalCageState{ID: "a1", Model: asterdoc.BlankAnimalCageModel(), Rev: ui.NewSignal(uint64(1))}
		tt3 := ui.NewTesterWith(func() { RenderAnimalCageBlock(tok, st3, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt3.Frame()
		assertHas(t, tt3, "动物笼位", "5/笼")

		st4 := &RandomizationState{ID: "r1", Model: asterdoc.BlankRandomizationModel(), Rev: ui.NewSignal(uint64(1))}
		tt4 := ui.NewTesterWith(func() { RenderRandomizationBlock(tok, st4, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt4.Frame()
		assertHas(t, tt4, "分层区组随机", "盲码脱敏")

		st5 := &CentrifugeState{ID: "ce1", Model: asterdoc.BlankCentrifugeModel(), Rev: ui.NewSignal(uint64(1))}
		tt5 := ui.NewTesterWith(func() { RenderCentrifugeBlock(tok, st5, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt5.Frame()
		assertHas(t, tt5, "离心转速", "×g")

		st6 := &MolarityState{ID: "m1", Model: asterdoc.BlankMolarityModel(), Rev: ui.NewSignal(uint64(1))}
		tt6 := ui.NewTesterWith(func() { RenderMolarityBlock(tok, st6, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt6.Frame()
		assertHas(t, tt6, "NaCl", "mg")

		st7 := &ReagentBudgetState{ID: "b1", Model: asterdoc.BlankReagentBudgetModel(), Rev: ui.NewSignal(uint64(1))}
		tt7 := ui.NewTesterWith(func() { RenderReagentBudgetBlock(tok, st7, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt7.Frame()
		assertHas(t, tt7, "试剂与耗材预算")

		st8 := &MultilayerStackState{ID: "s1", Model: asterdoc.BlankMultilayerStackModel(), Rev: ui.NewSignal(uint64(1))}
		tt8 := ui.NewTesterWith(func() { RenderMultilayerStackBlock(tok, st8, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt8.Frame()
		assertHas(t, tt8, "多层结构截面", "功能层")

		st9 := &QuantCanvasState{ID: "q1", Model: asterdoc.BlankQuantCanvasModel(), Rev: ui.NewSignal(uint64(1))}
		tt9 := ui.NewTesterWith(func() { RenderQuantCanvasBlock(tok, st9, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt9.Frame()
		assertHas(t, tt9, "定量二维物理标尺画布")

		st10 := &SchematicFigureState{ID: "f1", Model: asterdoc.BlankSchematicFigureModel()}
		tt10 := ui.NewTesterWith(func() { RenderSchematicFigureBlock(tok, st10, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt10.Frame()
		assertHas(t, tt10, "Schematic · 概念示意")
	}

	if len(DefaultWave6BrowserItems()) != 10 || len(DefaultAllBrowserItems()) != 35 {
		t.Fatalf("expected 10 wave6 and 35 total items, got w6=%d all=%d", len(DefaultWave6BrowserItems()), len(DefaultAllBrowserItems()))
	}
}

func TestRandomizationInlineUnblindAndAudit(t *testing.T) {
	tok := tokens.LightTokens()
	mod := asterdoc.BlankRandomizationModel()
	if err := asterdoc.PermutedBlockRandomize(&mod, []string{"U1", "U2", "U3", "U4"}, nil); err != nil {
		t.Fatalf("randomize: %v", err)
	}
	var cbCalled bool
	st := &RandomizationState{
		ID:        "r-audit",
		Model:     mod,
		Rev:       ui.NewSignal(uint64(1)),
		OnUnblind: func() { cbCalled = true },
	}
	tt := ui.NewTesterWith(func() { RenderRandomizationBlock(tok, st, false) }, 1180, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "盲码脱敏投影中", "解盲", "已设盲")
	if joined := strings.Join(tt.Texts(), "\n"); strings.Contains(joined, "[BLINDED]") || strings.Contains(joined, "Vehicle") || strings.Contains(joined, "DrugX") {
		t.Fatalf("blinded UI must not leak raw [BLINDED] or treatment arm names:\n%s", joined)
	}
	if err := tt.Click("解盲"); err != nil {
		t.Fatalf("click unblind blank: %v", err)
	}
	tt.Frame()
	assertHas(t, tt, "解盲必须填写审计原因")
	if !st.Model.Blinded || cbCalled {
		t.Fatal("blank reason must block unblinding")
	}
	st.UnblindActor.Set("PI Alice")
	st.UnblindReason.Set("Analysis freeze complete")
	if err := tt.Click("解盲"); err != nil {
		t.Fatalf("click unblind valid: %v", err)
	}
	tt.Frame()
	if st.Model.Blinded || !cbCalled {
		t.Fatal("expected randomization to unblind and fire callback")
	}
	assertHas(t, tt, "已审计解盲", "PI Alice", "Analysis freeze complete")
}
