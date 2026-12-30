package vizui

import (
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestWave4Components_GelWBThermocyclerMasterMixAndBrowser(t *testing.T) {
	tok := tokens.LightTokens()
	sizes := []struct {
		name   string
		w, h   float32
		mobile bool
	}{
		{"desktop", 1180, 900, false},
		{"mobile", 402, 874, true},
	}

	// 1. SC-05 Gel Lanes + overflow banner
	for _, sz := range sizes {
		st := &GelLanesState{ID: "gel1", Model: asterdoc.DefaultGelLanesModel("sds_page"), Rev: ui.NewSignal(uint64(1))}
		tt := ui.NewTesterWith(func() { RenderGelLanesBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "SDS-PAGE", "kDa", "Ladder")
		if sz.mobile {
			// XC-2026-005 D-XC005-1: mobile inline canvas defaults to read-only preview until expanded.
			assertHas(t, tt, "打开全屏编辑")
			if err := tt.Click("打开全屏编辑"); err != nil {
				t.Fatalf("%s click 打开全屏编辑: %v", sz.name, err)
			}
			tt.Frame()
		}
		if err := tt.Click("核酸琼脂糖 (bp)"); err != nil {
			t.Fatalf("%s click agarose: %v", sz.name, err)
		}
		tt.Frame()
		assertHas(t, tt, "Agarose", "bp")
	}

	// 2. SC-30 WB Membrane Cut + proximity risk warning + gel provenance
	for _, sz := range sizes {
		m := asterdoc.NewWBMembraneFromGel("plate-gel", asterdoc.DefaultGelLanesModel("sds_page"))
		m.CutLines = append(m.CutLines, asterdoc.WBCutLine{ID: "cut-bad", CutKDa: 38.5, Label: "38.5 kDa"})
		asterdoc.AssignTargetsToStrips(&m)
		st := &WBMembraneState{ID: "wb1", Model: m, GelLabel: "SDS-PAGE 凝胶", Rev: ui.NewSignal(uint64(1))}
		tt := ui.NewTesterWith(func() { RenderWBMembraneBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "Western Blot", "对数 kDa 标尺", "来源凝胶 SDS-PAGE 凝胶", "外推/未校准区间", "提醒")
		stRaw := &WBMembraneState{ID: "wb1-raw", Model: m, Rev: ui.NewSignal(uint64(1))}
		ttRaw := ui.NewTesterWith(func() { RenderWBMembraneBlock(tok, stRaw, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		ttRaw.Frame()
		if ttRaw.HasText("plate-gel") {
			t.Fatalf("WBMembraneState with empty GelLabel must not leak raw GelRef plate-gel: %v", ttRaw.Texts())
		}
	}

	// 3. SC-23 Thermocycler + lid guard + preset switch
	for _, sz := range sizes {
		st := &ThermocyclerState{ID: "tc1", Model: asterdoc.DefaultThermocyclerModel("standard_pcr"), Rev: ui.NewSignal(uint64(1))}
		tt := ui.NewTesterWith(func() { RenderThermocyclerBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "常规 PCR 热循环程序", "热盖 105°C", "×35 循环")
		if err := tt.Click("SYBR qPCR"); err != nil {
			t.Fatalf("%s click qPCR: %v", sz.name, err)
		}
		tt.Frame()
		assertHas(t, tt, "SYBR Green qPCR", "×40 循环", "光学读数")
	}

	// 4. SC-12 Master Mix + StepOrder swap + <2 uL warning
	for _, sz := range sizes {
		mm := asterdoc.DefaultMasterMixBlockModel()
		mm.Components = append(mm.Components, scimath.MasterMixComponent{
			ID: "mm-enz", Name: "HotStart Taq", Mode: scimath.MasterMixModeFixedVol, StepOrder: 6, PerRxnUL: 0.05, Role: "enzyme",
		})
		st := &MasterMixState{ID: "mm1", Model: mm, Rev: ui.NewSignal(uint64(1))}
		tt := ui.NewTesterWith(func() { RenderMasterMixBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "qPCR Master Mix", "预混总管合计", "逐孔单加（不进总管）", "微体积警示")
	}

	// 5. Wave 4 Component Browser items (4 items, total 19)
	w4 := DefaultWave4BrowserItems()
	if len(w4) != 4 {
		t.Fatalf("expected 4 Wave 4 browser items, got %d", len(w4))
	}
	var inserted string
	bst := &ComponentBrowserState{Items: DefaultAllBrowserItems(), Query: ui.NewSignal(""), OnInsert: func(k string) { inserted = k }}
	tt := ui.NewTesterWith(func() { RenderComponentBrowser(tok, bst, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "电泳凝胶泳道", "WB 裁膜与条带", "PCR / qPCR 热循环", "Master Mix 配液")
	if err := tt.Click("电泳凝胶泳道"); err != nil {
		t.Fatalf("click gel_lanes: %v", err)
	}
	if inserted != "gel_lanes" {
		t.Fatalf("expected inserted=gel_lanes, got %q", inserted)
	}
}
