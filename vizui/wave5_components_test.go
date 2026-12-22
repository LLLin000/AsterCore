package vizui

import (
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestWave5Components_AllSixDesktopAndMobileAndBrowser(t *testing.T) {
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
		// 1. SC-08 Factorial Matrix
		stFac := &FactorialMatrixState{ID: "fac1", Model: asterdoc.DefaultFactorialMatrixModel(), Rev: ui.NewSignal(uint64(1))}
		ttFac := ui.NewTesterWith(func() { RenderFactorialMatrixBlock(tok, stFac, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		ttFac.Frame()
		assertHas(t, ttFac, "多因素实验设计矩阵", "生物学 n=12", "各组 n 均衡")

		// 2. SC-18 Workflow DAG + cycle guard
		stDAG := &WorkflowDAGState{ID: "dag1", Model: asterdoc.DefaultWorkflowDAGModel(), Rev: ui.NewSignal(uint64(1))}
		ttDAG := ui.NewTesterWith(func() { RenderWorkflowDAGBlock(tok, stDAG, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		ttDAG.Frame()
		assertHas(t, ttDAG, "多分支并行实验流程拓扑", "关键路径 170 min", "拓扑无环 ✓")

		// 3. SC-19 1->N Aliquot Transfer
		stAliq := &AliquotTransferState{ID: "aliq1", Model: asterdoc.DefaultAliquotTransferModel(), Rev: ui.NewSignal(uint64(1))}
		ttAliq := ui.NewTesterWith(func() { RenderAliquotTransferBlock(tok, stAliq, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		ttAliq.Frame()
		assertHas(t, ttAliq, "1→N 样本分装与液体转移映射", "体积守恒 ✓")

		// 4. SC-20 QC Gate
		qcMod := asterdoc.DefaultQCGateModel()
		qcMod.Gates[0].Outcome = "fail"
		stQC := &QCGateState{ID: "qc1", Model: qcMod, Rev: ui.NewSignal(uint64(1))}
		ttQC := ui.NewTesterWith(func() { RenderQCGateBlock(tok, stQC, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		ttQC.Frame()
		assertHas(t, ttQC, "实验质控决策树", "ABORT")

		// 5. SC-22 Schedule Calendar + interactive +1d cascade
		stCal := &ScheduleCalendarState{ID: "cal1", Model: asterdoc.DefaultScheduleCalendarModel(), Rev: ui.NewSignal(uint64(1))}
		ttCal := ui.NewTesterWith(func() { RenderScheduleCalendarBlock(tok, stCal, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		ttCal.Frame()
		assertHas(t, ttCal, "跨天纵向实验日程", "D0", "D14")
		if err := ttCal.Click("ev-d3 顺延+1d"); err != nil {
			t.Fatalf("%s shift +1d: %v", sz.name, err)
		}
		ttCal.Frame()
		assertHas(t, ttCal, "D4", "D8", "D15")

		// 6. SC-27 Group Compare & Blinding
		stGC := &GroupCompareState{ID: "gc1", Model: asterdoc.DefaultGroupCompareModel(), Rev: ui.NewSignal(uint64(1))}
		ttGC := ui.NewTesterWith(func() { RenderGroupCompareBlock(tok, stGC, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		ttGC.Frame()
		assertHas(t, ttGC, "盲态显示遮罩", "Blind-A", "Blind-B")
		// Blank reason must be refused (ALCOA+ guard)
		if err := ttGC.Click("记录原因并解盲"); err != nil {
			t.Fatalf("%s unblind blank guard: %v", sz.name, err)
		}
		ttGC.Frame()
		assertHas(t, ttGC, "解盲必须填写审计原因")
		if !stGC.Model.Blinded {
			t.Fatalf("%s expected blank reason to stay blinded", sz.name)
		}
		// Valid actor + reason reveals labels and displays audit record
		stGC.UnblindActor.Set("Dr. Lin")
		stGC.UnblindReason.Set("Primary endpoint locked")
		if err := ttGC.Click("记录原因并解盲"); err != nil {
			t.Fatalf("%s unblind: %v", sz.name, err)
		}
		ttGC.Frame()
		assertHas(t, ttGC, "已审计解盲", "DrugX", "Dr. Lin", "Primary endpoint locked")
	}

	if len(DefaultWave5BrowserItems()) != 6 || len(DefaultAllBrowserItems()) < 25 {
		t.Fatalf("unexpected browser counts: w5=%d all=%d", len(DefaultWave5BrowserItems()), len(DefaultAllBrowserItems()))
	}
}
