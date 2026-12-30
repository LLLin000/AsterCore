package vizui

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestSpatial005B_SlideRackLocalizedHostSpecies(t *testing.T) {
	tok := tokens.LightTokens()
	m := asterdoc.SlideRackModel{
		Title: "免疫荧光染色架",
		Panels: []asterdoc.StainPanelSpec{
			{ID: "p1", Label: "COL1", PrimaryHost: "Rabbit"},
			{ID: "p2", Label: "OCN", PrimaryHost: "Mouse"},
		},
		Regions: []asterdoc.StainingRegionSpec{
			{SlotID: "1", SlideID: "Slide-01", RackSlot: "R1-01", SampleID: "S01", PanelIDs: []string{"p1", "p2"}, Role: "sample"},
		},
	}
	st := NewSlideRackBlockState("sr-1", m)
	tt := ui.NewTesterWith(func() { RenderSlideRackBlock(tok, st, false) }, 1120, 800, ui.TesterOptions{})
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	if strings.Contains(joined, "Rabbit") || strings.Contains(joined, "Mouse") {
		t.Fatalf("raw English host species leaked in slide_rack UI: %s", joined)
	}
	if !strings.Contains(joined, "兔源") || !strings.Contains(joined, "鼠源") {
		t.Fatalf("expected localized host species 兔源/鼠源, got: %s", joined)
	}
}

func TestSpatial005B_GelLanesCanvasClickAndAgaroseAddAndChineseRoles(t *testing.T) {
	tok := tokens.LightTokens()
	m := asterdoc.DefaultGelLanesModel("sds_page")
	st := &GelLanesState{ID: "gel-w3", Model: m, Rev: ui.NewSignal(uint64(1))}
	tt := ui.NewTesterWith(func() { RenderGelLanesBlock(tok, st, false) }, 1180, 840, ui.TesterOptions{})
	tt.Frame()

	// Role badges must be localized Chinese, not raw "ladder"/"negative_control".
	joined := strings.Join(tt.Texts(), "\n")
	if strings.Contains(joined, "negative_control") {
		t.Fatalf("raw English gel role negative_control leaked: %s", joined)
	}
	if !strings.Contains(joined, "分子量标准") {
		t.Fatalf("expected localized role 分子量标准, got: %s", joined)
	}

	// Hit-test lane selection on cassette canvas.
	rect := ui.Rect{X: 0, Y: 0, W: 470, H: 280} // plotX=58, plotW=400
	if !st.HandleCanvasPointer(ui.PointerEvent{Kind: ui.PointerPress, Button: 0, X: 258, Y: 120}, rect) {
		t.Fatal("expected HandleCanvasPointer to handle click inside gel plot")
	}
	if st.SelectedLane <= 1 {
		t.Fatalf("expected clicking center of gel to select lane > 1, got %d", st.SelectedLane)
	}
	if !st.HandleCanvasPointer(ui.PointerEvent{Kind: ui.PointerCancel}, rect) {
		t.Fatal("expected HandleCanvasPointer to accept PointerCancel cleanly")
	}

	// Switch to agarose and add a lane: must NOT hardcode 55 kDa or GroupID "Model".
	st.Model = asterdoc.DefaultGelLanesModel("agarose")
	before := len(st.Model.Lanes)
	st.touch(false)
	tt.Frame()
	if err := tt.Click("+ 新增泳道"); err != nil {
		t.Fatalf("click + 新增泳道: %v", err)
	}
	if len(st.Model.Lanes) != before+1 {
		t.Fatalf("expected %d lanes, got %d", before+1, len(st.Model.Lanes))
	}
	added := st.Model.Lanes[len(st.Model.Lanes)-1]
	if added.ExpectedUnit != "bp" || added.ExpectedSize != 500 || added.GroupID != "" {
		t.Fatalf("agarose add-lane used wrong defaults: %+v", added)
	}
}

func TestSpatial005B_WBMembraneDynamicLanesDeleteCutAndPointerCancel(t *testing.T) {
	tok := tokens.LightTokens()
	arb := NewGestureArbiter()
	m := asterdoc.NewWBMembraneFromGel("gel-1", asterdoc.DefaultGelLanesModel("sds_page"))
	st := &WBMembraneState{
		ID:              "wb-w3",
		Model:           m,
		GelLabel:        "SDS-PAGE 胶",
		SampleLaneCount: 8,
		Arbiter:         arb,
		Rev:             ui.NewSignal(uint64(1)),
	}
	if st.effectiveSampleLaneCount() != 8 {
		t.Fatalf("expected SampleLaneCount=8, got %d", st.effectiveSampleLaneCount())
	}
	tt := ui.NewTesterWith(func() { RenderWBMembraneBlock(tok, st, false) }, 1180, 840, ui.TesterOptions{})
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	if strings.Contains(joined, "Rabbit") || strings.Contains(joined, "Mouse") {
		t.Fatalf("raw English host species leaked in wb_membrane: %s", joined)
	}

	// Simulate active drag lease canceled via CancelDrag (PointerCancel).
	arb.TryAcquireInner(st.ID, InnerGestureAxisScrub, 10, 10, ui.Rect{X: 0, Y: 0, W: 100, H: 40}, nil, nil)
	st.CancelDrag()
	if arb.ActiveOwner() != GestureIdle {
		t.Fatalf("expected arbiter idle after CancelDrag, got %s", arb.ActiveOwner())
	}

	// Delete cut line guarded by ReadOnly.
	origCuts := len(st.Model.CutLines)
	if origCuts == 0 {
		t.Fatal("expected default WB membrane to have >=1 cut line")
	}
	st.ReadOnly = true
	if st.DeleteCutLine(0) {
		t.Fatal("ReadOnly must block DeleteCutLine")
	}
	st.ReadOnly = false
	if !st.DeleteCutLine(0) {
		t.Fatal("expected DeleteCutLine(0) to succeed")
	}
	if len(st.Model.CutLines) != origCuts-1 {
		t.Fatalf("expected %d cut lines after delete, got %d", origCuts-1, len(st.Model.CutLines))
	}
}

func TestWorkflow005E_ThermocyclerWarningsVisibleAndCycleTempBounds(t *testing.T) {
	tok := tokens.LightTokens()
	m := asterdoc.DefaultThermocyclerModel("rt_qpcr_sybr")
	// Trigger non-blocking lid_temp_too_low warning (still inside [0,125] physical limit).
	m.LidTempC = 90
	// Also clear PlateRead flags to trigger missing_plate_read warning.
	for si := range m.Stages {
		for pi := range m.Stages[si].Steps {
			m.Stages[si].Steps[pi].PlateRead = false
		}
	}
	st := &ThermocyclerState{ID: "tc-w3", Model: m, Rev: ui.NewSignal(uint64(1))}
	tt := ui.NewTesterWith(func() { RenderThermocyclerBlock(tok, st, false) }, 1180, 840, ui.TesterOptions{})
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "热盖温度提示") {
		t.Fatalf("expected non-blocking lid_temp_too_low warning rendered visibly, got: %s", joined)
	}
	if !strings.Contains(joined, "荧光采集步") {
		t.Fatalf("expected non-blocking missing_plate_read warning rendered visibly, got: %s", joined)
	}

	// Cycle bounds guard: [1, 99].
	st.SetStageCycles(1, 500)
	if st.Model.Stages[1].Cycles != ThermocyclerMaxCycles {
		t.Fatalf("expected cycles clamped to %d, got %d", ThermocyclerMaxCycles, st.Model.Stages[1].Cycles)
	}
	st.SetStageCycles(1, 0)
	if st.Model.Stages[1].Cycles != ThermocyclerMinCycles {
		t.Fatalf("expected cycles clamped to %d, got %d", ThermocyclerMinCycles, st.Model.Stages[1].Cycles)
	}

	// Step temperature & duration guards.
	st.SetStepTempC(1, 0, 150)
	if st.Model.Stages[1].Steps[0].TempC != ThermocyclerMaxTempC {
		t.Fatalf("expected temp clamped to %.1f, got %.1f", ThermocyclerMaxTempC, st.Model.Stages[1].Steps[0].TempC)
	}
	st.SetStepDurationSec(1, 0, -10)
	if st.Model.Stages[1].Steps[0].DurationSec != ThermocyclerMinDurSec {
		t.Fatalf("expected duration clamped to %d, got %d", ThermocyclerMinDurSec, st.Model.Stages[1].Steps[0].DurationSec)
	}

	// ReadOnly blocks mutations.
	st.ReadOnly = true
	if st.SetStageCycles(1, 30) || st.SetStepTempC(1, 0, 60) || st.SetStepDurationSec(1, 0, 30) {
		t.Fatal("ReadOnly must block thermocycler mutations")
	}
}

func TestWorkflow005E_DAGCycleAndReadOnlyGuardAndChineseLabels(t *testing.T) {
	tok := tokens.LightTokens()
	m := asterdoc.DefaultWorkflowDAGModel()
	m.Nodes[0].Status = "active" // authoritative active status must localize to 进行中
	st := &WorkflowDAGState{ID: "dag-w3", Model: m, Rev: ui.NewSignal(uint64(1))}
	tt := ui.NewTesterWith(func() { RenderWorkflowDAGBlock(tok, st, false) }, 1180, 840, ui.TesterOptions{})
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	for _, banned := range []string{"FORK", "BRANCH", "JOIN", "n-split", "n-branch-wb", "pending"} {
		if strings.Contains(joined, banned) {
			t.Fatalf("raw English/internal ID %q leaked in workflow_dag UI: %s", banned, joined)
		}
	}
	if !strings.Contains(joined, "进行中") || !strings.Contains(joined, "分流") || !strings.Contains(joined, "汇合") {
		t.Fatalf("expected localized Chinese labels 进行中/分流/汇合, got: %s", joined)
	}

	// ReadOnly guard blocks toggling.
	st.ReadOnly = true
	if st.ToggleNodeDone(0) {
		t.Fatal("ReadOnly must block ToggleNodeDone")
	}
	st.ReadOnly = false

	// Cycle guard blocks toggling.
	cyclic := asterdoc.WorkflowDAGModel{
		ID:    "cyc-1",
		Title: "环路测试",
		Nodes: []asterdoc.DAGNode{
			{ID: "a", Title: "步骤 A", NodeKind: "branch", ParentIDs: []string{"b"}, DurationMin: 10, Status: "pending"},
			{ID: "b", Title: "步骤 B", NodeKind: "branch", ParentIDs: []string{"a"}, DurationMin: 10, Status: "pending"},
		},
	}
	stCyc := &WorkflowDAGState{ID: "dag-cyc", Model: cyclic, Rev: ui.NewSignal(uint64(1))}
	if stCyc.ToggleNodeDone(0) {
		t.Fatal("cyclic DAG must block ToggleNodeDone")
	}
	ttCyc := ui.NewTesterWith(func() { RenderWorkflowDAGBlock(tok, stCyc, false) }, 1180, 840, ui.TesterOptions{})
	ttCyc.Frame()
	if !strings.Contains(strings.Join(ttCyc.Texts(), "\n"), "有向环路硬阻断") {
		t.Fatal("expected cycle blocking badge on cyclic DAG")
	}
}

func TestWorkflow005E_QCGateAndScheduleCalendarLocalized(t *testing.T) {
	tok := tokens.LightTokens()
	qc := asterdoc.DefaultQCGateModel()
	qc.Gates[0].DependentOperationIDs = []string{"op-rna-1"}
	stQC := &QCGateState{
		ID:       "qc-w3",
		Model:    qc,
		OpLabels: map[string]string{"op-rna-1": "RNA 反转录"},
		Rev:      ui.NewSignal(uint64(1)),
	}
	ttQC := ui.NewTesterWith(func() { RenderQCGateBlock(tok, stQC, false) }, 1180, 840, ui.TesterOptions{})
	ttQC.Frame()
	qcTxt := strings.Join(ttQC.Texts(), "\n")
	if strings.Contains(qcTxt, "op-rna-1") || strings.Contains(qcTxt, "IF 条件") || strings.Contains(qcTxt, "PASS →") || strings.Contains(qcTxt, "ELSE →") {
		t.Fatalf("raw ID or English keyword leaked in qc_gate: %s", qcTxt)
	}
	if !strings.Contains(qcTxt, "RNA 反转录") || !strings.Contains(qcTxt, "判定条件：") {
		t.Fatalf("expected localized OpLabels and 判定条件 in qc_gate: %s", qcTxt)
	}
	stQC.ReadOnly = true
	if stQC.SetGateOutcome(0, "pass") {
		t.Fatal("ReadOnly must block SetGateOutcome")
	}

	cal := asterdoc.DefaultScheduleCalendarModel()
	stCal := &ScheduleCalendarState{ID: "cal-w3", Model: cal, Rev: ui.NewSignal(uint64(1))}
	ttCal := ui.NewTesterWith(func() { RenderScheduleCalendarBlock(tok, stCal, false) }, 1180, 840, ui.TesterOptions{})
	ttCal.Frame()
	calTxt := strings.Join(ttCal.Texts(), "\n")
	if !strings.Contains(calTxt, "计划中") {
		t.Fatalf("expected localized schedule status 计划中, got: %s", calTxt)
	}
	stCal.ReadOnly = true
	if stCal.ShiftEvent(cal.Events[0].ID, 1) {
		t.Fatal("ReadOnly must block ShiftEvent")
	}
}
