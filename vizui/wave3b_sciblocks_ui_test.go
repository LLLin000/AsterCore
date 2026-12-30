package vizui

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestWave3B_Plate384CompactCardAndCanonicalEntry(t *testing.T) {
	groups := []ExperimentalGroupSpec{
		{ID: "treat", Name: "给药组", Role: "treatment", BioN: 3, TechReplicates: 4},
	}
	st := NewPlateDesignerState("plate-384-w3b", "", 384, groups)
	st.Wells["A1"] = asterdoc.PlateWellState{Well: "A1", GroupID: "edge_pbs", Role: "edge_pbs"}
	st.Wells["B2"] = asterdoc.PlateWellState{Well: "B2", GroupID: "treat", Role: "treatment"}
	st.Wells["C3"] = asterdoc.PlateWellState{Well: "C3", GroupID: "blank", Role: "blank"}

	if !st.IsCompact384() {
		t.Fatal("expected 384-well plate IsCompact384() == true")
	}

	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		RenderCanonicalPlate(tok, st, false)
	}, 1180, 900, ui.TesterOptions{})
	tt.Frame()

	// Default on desktop for 384-well must be compact thermal dot summary card (D-005F-3).
	assertHas(t, tt, "384 孔板", "384 孔微缩热色点阵预览", "展开精编 384 孔", "含样本 1 · 空白对照 1 · 外圈 PBS 1 · 3/384 已用")

	// Toggle expand to edit full grid.
	if err := tt.Click("展开精编 384 孔"); err != nil {
		t.Fatalf("click 展开精编 384 孔: %v", err)
	}
	tt.Frame()
	if !st.ExpandedEdit {
		t.Fatal("expected ExpandedEdit == true after clicking expand")
	}
	assertHas(t, tt, "收起微缩卡", "自动排布")

	// Collapse back to compact thermal dot summary card.
	if err := tt.Click("收起微缩卡"); err != nil {
		t.Fatalf("click 收起微缩卡: %v", err)
	}
	tt.Frame()
	if st.ExpandedEdit {
		t.Fatal("expected ExpandedEdit == false after clicking collapse")
	}
	assertHas(t, tt, "384 孔微缩热色点阵预览")

	// Custom host OnOpenExpanded callback overrides in-place toggle.
	hostOpened := false
	st.OnOpenExpanded = func() { hostOpened = true }
	if err := tt.Click("展开精编 384 孔"); err != nil {
		t.Fatalf("click host expand: %v", err)
	}
	if !hostOpened || st.ExpandedEdit {
		t.Fatalf("expected OnOpenExpanded callback without in-place toggle: hostOpened=%v expanded=%v", hostOpened, st.ExpandedEdit)
	}
}

func TestWave3B_MobileReadOnlyDefaultAcrossSpatialBlocks(t *testing.T) {
	tok := tokens.LightTokens()
	arb := NewGestureArbiter()

	if !ShouldDefaultMobileReadOnly(true, false) {
		t.Fatal("expected mobile=true, expanded=false to default to read-only")
	}
	if ShouldDefaultMobileReadOnly(true, true) || ShouldDefaultMobileReadOnly(false, false) {
		t.Fatal("expected expanded mobile or desktop to allow editing")
	}
	if arb.AllowsInlineCanvasDrag(true, false) {
		t.Fatal("expected arbiter to block inline canvas drag on unexpanded mobile")
	}
	if !arb.AllowsInlineCanvasDrag(true, true) || !arb.AllowsInlineCanvasDrag(false, false) {
		t.Fatal("expected arbiter to allow inline canvas drag when expanded or on desktop")
	}

	// 1. plate
	pSt := NewPlateDesignerState("p-mob", "", 96, []ExperimentalGroupSpec{{ID: "t", Name: "给药组", Role: "treatment"}})
	ttP := ui.NewTesterWith(func() { RenderCanonicalPlate(tok, pSt, true) }, 402, 874, ui.TesterOptions{})
	ttP.Frame()
	assertHas(t, ttP, "只读预览 · 单指上下滚动文档", "打开全屏编辑")
	if ttP.HasText("自动排布") {
		t.Fatal("plate on unexpanded mobile must hide edit button 自动排布")
	}
	if err := ttP.Click("打开全屏编辑"); err != nil {
		t.Fatalf("plate mobile expand: %v", err)
	}
	ttP.Frame()
	if !pSt.ExpandedEdit {
		t.Fatal("expected plate ExpandedEdit == true after tap")
	}
	assertHas(t, ttP, "收起预览", "自动排布")

	// 2. cryo_box
	cSt := &CryoBoxState{ID: "cryo-mob", Model: asterdoc.BlankCryoBoxModel(), Rev: ui.NewSignal(uint64(1))}
	ttC := ui.NewTesterWith(func() { RenderCryoBoxBlock(tok, cSt, true) }, 402, 874, ui.TesterOptions{})
	ttC.Frame()
	assertHas(t, ttC, "只读预览 · 单指上下滚动文档", "打开全屏编辑", "9x9")
	if err := ttC.Click("打开全屏编辑"); err != nil {
		t.Fatalf("cryo mobile expand: %v", err)
	}
	ttC.Frame()
	if !cSt.ExpandedEdit {
		t.Fatal("expected cryo ExpandedEdit == true after tap")
	}
	assertHas(t, ttC, "收起预览")

	// 3. slide_rack
	sSt := NewSlideRackBlockState("sr-mob", asterdoc.SlideRackModel{
		Title:  "移动玻片架",
		Panels: []asterdoc.StainPanelSpec{{ID: "p1", Label: "COL1", PrimaryHost: "Rabbit"}},
		Regions: []asterdoc.StainingRegionSpec{
			{SlotID: "1", SlideID: "Slide-01", RackSlot: "R1-01", SampleID: "S01", PanelIDs: []string{"p1"}, Role: "sample"},
		},
	})
	ttS := ui.NewTesterWith(func() { RenderSlideRackBlock(tok, sSt, true) }, 402, 874, ui.TesterOptions{})
	ttS.Frame()
	assertHas(t, ttS, "只读预览 · 单指上下滚动文档", "打开全屏编辑")
	if ttS.HasText("+ 样本玻片") {
		t.Fatal("slide_rack on unexpanded mobile must hide + 样本玻片")
	}
	if err := ttS.Click("打开全屏编辑"); err != nil {
		t.Fatalf("slide_rack mobile expand: %v", err)
	}
	ttS.Frame()
	if !sSt.ExpandedEdit {
		t.Fatal("expected slide_rack ExpandedEdit == true after tap")
	}
	assertHas(t, ttS, "收起预览", "+ 样本玻片")

	// 4. gel_lanes
	gSt := &GelLanesState{ID: "gel-mob", Model: asterdoc.DefaultGelLanesModel("sds_page"), Rev: ui.NewSignal(uint64(1))}
	ttG := ui.NewTesterWith(func() { RenderGelLanesBlock(tok, gSt, true) }, 402, 874, ui.TesterOptions{})
	ttG.Frame()
	assertHas(t, ttG, "只读预览 · 单指上下滚动文档", "打开全屏编辑")
	if ttG.HasText("+ 新增泳道") {
		t.Fatal("gel_lanes on unexpanded mobile must hide + 新增泳道")
	}
	if err := ttG.Click("打开全屏编辑"); err != nil {
		t.Fatalf("gel_lanes mobile expand: %v", err)
	}
	ttG.Frame()
	assertHas(t, ttG, "收起预览", "+ 新增泳道")

	// 5. wb_membrane_cut
	wSt := &WBMembraneState{ID: "wb-mob", Model: asterdoc.DefaultWBMembraneModel(), Rev: ui.NewSignal(uint64(1))}
	ttW := ui.NewTesterWith(func() { RenderWBMembraneBlock(tok, wSt, true) }, 402, 874, ui.TesterOptions{})
	ttW.Frame()
	assertHas(t, ttW, "只读预览 · 单指上下滚动文档", "打开全屏编辑")
	if ttW.HasText("裁切微调") {
		t.Fatal("wb_membrane_cut on unexpanded mobile must hide AxisHandle drag rail 裁切微调")
	}
	if err := ttW.Click("打开全屏编辑"); err != nil {
		t.Fatalf("wb_membrane mobile expand: %v", err)
	}
	ttW.Frame()
	assertHas(t, ttW, "收起预览", "裁切微调")
}

func TestWave3B_GroupTableCanonicalLocalizationAndIDSafety(t *testing.T) {
	st := NewGroupsEditorState([]ExperimentalGroupSpec{
		{ID: "group-1", Name: "对照组", Role: "control", BioN: 3, TechReplicates: 2},
		{ID: "group-2", Name: "处理组 2", Role: "treatment", BioN: 3, TechReplicates: 2},
		{ID: "group-3", Name: "处理组 3", Role: "treatment", BioN: 1, TechReplicates: 6},
	})
	if st.Title != "实验分组表" {
		t.Fatalf("expected localized default title 实验分组表, got %q", st.Title)
	}
	// Delete middle group and add a new one -> must not collide with group-3.
	st.RemoveGroup(1)
	st.AddGroup()
	seen := map[string]bool{}
	for _, g := range st.Groups {
		if seen[g.ID] {
			t.Fatalf("duplicate group ID generated: %s", g.ID)
		}
		seen[g.ID] = true
		if strings.Contains(g.Name, "Treatment") {
			t.Fatalf("expected localized Chinese default group name, got %q", g.Name)
		}
	}

	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() { RenderGroupTable(tok, st, false) }, 1180, 900, ui.TesterOptions{})
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	if strings.Contains(joined, "Experimental groups") {
		t.Fatalf("English default title leaked in group_table:\n%s", joined)
	}
	assertHas(t, tt, "实验分组表", "独立实验单位", "含细胞孔", "总检测孔")

	// Toggle P3 collapsible drawer and verify pseudoreplication warning appears.
	if err := tt.Click("▸ 分组明细"); err != nil {
		t.Fatalf("click 分组明细: %v", err)
	}
	tt.Frame()
	assertHas(t, tt, "防伪重复提示")
}

func TestWave3B_SCI0054_0055_LightAndDarkNoLeak(t *testing.T) {
	themes := []struct {
		name string
		tok  tokens.Tokens
	}{
		{"light", tokens.LightTokens()},
		{"dark", tokens.DarkTokens()},
	}
	for _, th := range themes {
		t.Run(th.name, func(t *testing.T) {
			tok := th.tok

			facSt := &FactorialMatrixState{ID: "fac-t", Model: asterdoc.DefaultFactorialMatrixModel(), ShowDetails: true, Rev: ui.NewSignal(uint64(1))}
			ttFac := ui.NewTesterWith(func() { RenderFactorialMatrixBlock(tok, facSt, false) }, 1180, 900, ui.TesterOptions{})
			ttFac.Frame()
			facTxt := strings.Join(ttFac.Texts(), "\n")
			if strings.Contains(facTxt, "pantry://") {
				t.Fatalf("%s factorial leaked pantry:// URI", th.name)
			}
			for _, banned := range []string{"\ncontrol\n", "\ntreatment\n"} {
				if strings.Contains(facTxt, banned) {
					t.Fatalf("%s factorial leaked raw English role %q", th.name, banned)
				}
			}
			assertHas(t, ttFac, "对照组", "生物学样本", "复孔总槽")

			dagSt := &WorkflowDAGState{ID: "dag-t", Model: asterdoc.DefaultWorkflowDAGModel(), Rev: ui.NewSignal(uint64(1))}
			ttDAG := ui.NewTesterWith(func() { RenderWorkflowDAGBlock(tok, dagSt, false) }, 1180, 900, ui.TesterOptions{})
			ttDAG.Frame()
			assertHas(t, ttDAG, "关键路径", "节点 / 分支", "拓扑校验", "▸ 执行顺序")
			if err := ttDAG.Click("▸ 执行顺序"); err != nil {
				t.Fatalf("%s expand dag details: %v", th.name, err)
			}
			ttDAG.Frame()
			assertHas(t, ttDAG, "执行顺序：")

			qcSt := &QCGateState{ID: "qc-t", Model: asterdoc.DefaultQCGateModel(), Rev: ui.NewSignal(uint64(1))}
			ttQC := ui.NewTesterWith(func() { RenderQCGateBlock(tok, qcSt, false) }, 1180, 900, ui.TesterOptions{})
			ttQC.Frame()
			assertHas(t, ttQC, "已通过", "未通过", "待判定", "▸ 分支说明")

			stackSt := &MultilayerStackState{ID: "stk-t", Model: asterdoc.BlankMultilayerStackModel(), Rev: ui.NewSignal(uint64(1))}
			ttStk := ui.NewTesterWith(func() { RenderMultilayerStackBlock(tok, stackSt, false) }, 1180, 900, ui.TesterOptions{})
			ttStk.Frame()
			assertHas(t, ttStk, "功能层总厚", "约束上限", "总厚度")

			qSt := &QuantCanvasState{ID: "qnt-t", Model: asterdoc.BlankQuantCanvasModel(), Rev: ui.NewSignal(uint64(1))}
			ttQ := ui.NewTesterWith(func() { RenderQuantCanvasBlock(tok, qSt, false) }, 1180, 900, ui.TesterOptions{})
			ttQ.Frame()
			assertHas(t, ttQ, "比例尺状态", "画布尺寸", "标注对象")

			gcSt := &GroupCompareState{ID: "gc-t", Model: asterdoc.DefaultGroupCompareModel(), Rev: ui.NewSignal(uint64(1))}
			ttGC := ui.NewTesterWith(func() { RenderGroupCompareBlock(tok, gcSt, false) }, 1180, 900, ui.TesterOptions{})
			ttGC.Frame()
			assertHas(t, ttGC, "独立单位", "p 值", "盲态", "▸ 统计明细")

			dishSt := &CultureDishState{ID: "dsh-t", Model: asterdoc.BlankCultureDishModel(), Rev: ui.NewSignal(uint64(1))}
			ttDsh := ui.NewTesterWith(func() { RenderCultureDishBlock(tok, dishSt, false) }, 1180, 900, ui.TesterOptions{})
			ttDsh.Frame()
			assertHas(t, ttDsh, "总生长面积", "器皿数量")

			cageSt := &AnimalCageState{ID: "cg-t", Model: asterdoc.BlankAnimalCageModel(), Rev: ui.NewSignal(uint64(1))}
			ttCg := ui.NewTesterWith(func() { RenderAnimalCageBlock(tok, cageSt, false) }, 1180, 900, ui.TesterOptions{})
			ttCg.Frame()
			assertHas(t, ttCg, "独立动物", "峰值密度", "笼数")
		})
	}
}
