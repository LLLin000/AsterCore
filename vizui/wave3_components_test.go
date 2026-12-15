package vizui

import (
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func wave3AllocFixture() *AllocationMatrixBlockState {
	m := asterdoc.AllocationMatrixModel{
		Title: "骨组织双标 IF 样本–检测矩阵",
		Assays: []asterdoc.AllocationAssayTarget{
			{Key: "assay_col1", Label: "COL1", ControlEnabled: true, ControlLabel: "Ctrl-COL1"},
			{Key: "assay_ocn", Label: "OCN", ControlEnabled: true, ControlLabel: "Ctrl-OCN"},
		},
		Samples: []asterdoc.AllocationSampleRow{
			{SampleID: "S01", Group: "Control", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
			{SampleID: "S02", Group: "Control", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
			{SampleID: "S03", Group: "Treat", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": false}},
		},
		Controls: []asterdoc.AllocationControlRow{
			{ControlID: "Ctrl-COL1", Label: "Ctrl-COL1", ControlKind: "no_primary", AssayKey: "assay_col1", Role: "negative_control"},
			{ControlID: "Ctrl-OCN", Label: "Ctrl-OCN", ControlKind: "no_primary", AssayKey: "assay_ocn", Role: "negative_control"},
		},
	}
	return NewAllocationMatrixBlockState("alloc-1", m)
}

func TestWave3AllocationMatrixDesktopAndMobile(t *testing.T) {
	tok := tokens.LightTokens()
	for _, sz := range []struct {
		w, h   float32
		mobile bool
	}{{1120, 900, false}, {402, 874, true}} {
		st := wave3AllocFixture()
		changed := 0
		st.OnChange = func() { changed++ }
		tt := ui.NewTesterWith(func() { RenderAllocationMatrixBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "骨组织双标 IF 样本–检测矩阵", "独立样本 n=3", "检测单元 5", "独立阴性对照 2", "Ctrl-COL1", "Ctrl-OCN", "不计入独立样本数 n")

		if !sz.mobile {
			if err := tt.Click("+ 样本"); err != nil {
				t.Fatalf("click + 样本: %v texts=%v", err, tt.Texts())
			}
			tt.Frame()
			if len(st.Model.Samples) != 4 || changed == 0 {
				t.Fatalf("expected 4 samples after add, got %d (changed=%d)", len(st.Model.Samples), changed)
			}
			assertHas(t, tt, "独立样本 n=4", "检测单元 7")
		}
	}
}

func TestWave3AllocationMatrixRunProgressMode(t *testing.T) {
	tok := tokens.LightTokens()
	st := wave3AllocFixture()
	st.Mode = "run"
	tt := ui.NewTesterWith(func() { RenderAllocationMatrixBlock(tok, st, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "独立样本 n=3", "待测")
	st.ToggleAssignment(0, "assay_col1")
	tt.Frame()
	if got := st.RunProgress["S01::assay_col1"]; got != "sampled" {
		t.Fatalf("expected sampled status, got %q", got)
	}
	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "进行中") {
		t.Fatalf("expected 进行中 after Run click, got:\n%s", joined)
	}
}

func wave3SlideRackFixture() *SlideRackBlockState {
	m := asterdoc.SlideRackModel{
		Title: "双标 IF 玻片染色架",
		Panels: []asterdoc.StainPanelSpec{
			{ID: "COL1", Label: "COL1", PrimaryAntibody: "Anti-COL1", PrimaryHost: "Rabbit", SecondaryAntibody: "AF488", HasNoPrimaryControl: true},
			{ID: "OCN", Label: "OCN", PrimaryAntibody: "Anti-OCN", PrimaryHost: "Mouse", SecondaryAntibody: "AF594", HasNoPrimaryControl: true},
		},
		Regions: []asterdoc.StainingRegionSpec{
			{SlotID: "1", SlideID: "Slide-01", RackSlot: "R1-01", RegionMode: "independent", SampleID: "S01", GroupID: "g-ctrl", SectionIDs: []string{"S01-sec1"}, PanelIDs: []string{"COL1"}, Role: "sample"},
			{SlotID: "2", SlideID: "Slide-01", RackSlot: "R1-01", RegionMode: "independent", SampleID: "S02", GroupID: "g-ctrl", SectionIDs: []string{"S02-sec1"}, PanelIDs: []string{"COL1"}, Role: "sample"},
			{SlotID: "3", SlideID: "Slide-02", RackSlot: "R1-02", RegionMode: "independent", SampleID: "S01", GroupID: "g-ctrl", SectionIDs: []string{"S01-sec2"}, PanelIDs: []string{"OCN"}, Role: "sample"},
			{SlotID: "4", SlideID: "Slide-02", RackSlot: "R1-02", RegionMode: "independent", SampleID: "S02", GroupID: "g-ctrl", SectionIDs: []string{"S02-sec2"}, PanelIDs: []string{"OCN"}, Role: "sample"},
			{SlotID: "5", SlideID: "Slide-Ctrl-COL1", RackSlot: "R1-03", RegionMode: "independent", SampleID: "Ctrl-COL1", GroupID: "g-ctrl-no-primary", SectionIDs: []string{"Ctrl-COL1-sec1"}, PanelIDs: []string{"COL1"}, Role: "negative_control", ControlKind: "no_primary"},
			{SlotID: "6", SlideID: "Slide-Ctrl-OCN", RackSlot: "R1-04", RegionMode: "independent", SampleID: "Ctrl-OCN", GroupID: "g-ctrl-no-primary", SectionIDs: []string{"Ctrl-OCN-sec1"}, PanelIDs: []string{"OCN"}, Role: "negative_control", ControlKind: "no_primary"},
		},
	}
	return NewSlideRackBlockState("rack-1", m)
}

func TestWave3SlideRackAndRatioOperationBinding(t *testing.T) {
	tok := tokens.LightTokens()
	for _, sz := range []struct {
		w, h   float32
		mobile bool
	}{{1120, 900, false}, {402, 874, true}} {
		st := wave3SlideRackFixture()
		tt := ui.NewTesterWith(func() { RenderSlideRackBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "双标 IF 玻片染色架", "原始样本 2", "切片 6 · 玻片 4 · 槽位 4", "一抗 4 区 / 二抗 6 区", "独立二抗阴性对照玻片", "Slide-Ctrl-COL1")
	}

	// Verify SC-11 RatioPrepBlock binds rack_1d and distinguishes primary (exclude negative controls) vs secondary (all active regions)
	wells := []asterdoc.PlateWellState{
		{Well: "1", GroupID: "g-ctrl", Role: "treatment", Layers: map[string]string{"stain_panel": "COL1"}},
		{Well: "2", GroupID: "g-ctrl", Role: "treatment", Layers: map[string]string{"stain_panel": "COL1"}},
		{Well: "3", GroupID: "g-ctrl", Role: "treatment", Layers: map[string]string{"stain_panel": "OCN"}},
		{Well: "4", GroupID: "g-ctrl", Role: "treatment", Layers: map[string]string{"stain_panel": "OCN"}},
		{Well: "5", GroupID: "g-ctrl-no-primary", Role: "negative_control", Layers: map[string]string{"stain_panel": "COL1"}},
		{Well: "6", GroupID: "g-ctrl-no-primary", Role: "negative_control", Layers: map[string]string{"stain_panel": "OCN"}},
	}
	ctx := asterdoc.PlateOperationContext{
		Containers: map[string][]asterdoc.PlateWellState{"rack-1": wells},
		Operations: map[string]asterdoc.PlateOperationDef{},
	}
	rb := NewRatioPrepBlockState("一抗工作液", "一抗母液", "抗体稀释液", scimath.RatioDilutionInput{
		RatioDenom:        200,
		VolumePerTargetUL: 100,
		OveragePct:        10,
		Mode:              "simple_dilution",
	})
	rb.ID = "rb-if"
	rb.SourceMode = "bound"
	rb.TargetRef = asterdoc.OperationTargetRef{
		ContainerID: "rack-1",
		Scope:       asterdoc.ScopeExcludeNegativeControls,
		LayerFilter: map[string]string{"stain_panel": "COL1"},
	}
	rb.OpContext = &ctx
	rb.ContainerOptions = []ContainerBindingOption{{
		ID:          "rack-1",
		Title:       "IF 染色架",
		WellCount:   6,
		Topology:    "rack_1d",
		LayerValues: map[string][]string{"stain_panel": {"COL1", "OCN"}},
	}}

	resPrimCOL1, countPrimCOL1, errStr := rb.Evaluate()
	if errStr != "" || !resPrimCOL1.Valid || countPrimCOL1 != 2 {
		t.Fatalf("primary COL1 expected 2 regions, got count=%d err=%q res=%+v", countPrimCOL1, errStr, resPrimCOL1)
	}

	tt := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, rb, false) }, 1120, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "2 区域", "仅实验区(排除阴性对照)", "全部指标", "COL1", "OCN")

	// Switch to all active regions (including No-primary) & all panels -> 6 regions
	if err := tt.Click("全部区域(含阴性对照)"); err != nil {
		t.Fatalf("click scope all_active_regions: %v", err)
	}
	if err := tt.Click("全部指标"); err != nil {
		t.Fatalf("click panel all: %v", err)
	}
	tt.Frame()
	resSecAll, countSecAll, errStr2 := rb.Evaluate()
	if errStr2 != "" || !resSecAll.Valid || countSecAll != 6 {
		t.Fatalf("secondary all expected 6 regions, got count=%d err=%q", countSecAll, errStr2)
	}
}

func TestWave3ProportionalTimelineDesktopAndMobile(t *testing.T) {
	tok := tokens.LightTokens()
	base := time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC)
	runStart := base.Add(60 * time.Minute)
	nowRecover := runStart.Add(14*time.Hour + 30*time.Minute)

	model := asterdoc.ProportionalTimelineModel{
		Title:           "双标 IF 染色比例时间线",
		BaseStartRFC333: base.Format(time.RFC3339),
		Intervals: []asterdoc.TimelineInterval{
			{ID: "iv-fix", Label: "固定通透", Lane: "前处理", ActionKind: "hands_on", OffsetMin: 0, DurationMin: 30},
			{ID: "iv-blk", Label: "封闭", Lane: "主流程", ActionKind: "wait", OffsetMin: 30, DurationMin: 30},
			{ID: "iv-p1", Label: "一抗过夜孵育", Lane: "主流程", ActionKind: "wait", OffsetMin: 60, DurationMin: 720, WindowMinMin: 600, WindowMaxMin: 840, Status: "running", StartedAt: runStart.Format(time.RFC3339)},
			{ID: "iv-dapi", Label: "DAPI 核染", Lane: "并行通道", ActionKind: "hands_on", OffsetMin: 780, DurationMin: 5},
		},
	}

	for _, sz := range []struct {
		w, h   float32
		mobile bool
	}{{1120, 900, false}, {402, 874, true}} {
		st := NewProportionalTimelineState("tl-1", model)
		st.Mode = "run"
		st.NowFunc = func() time.Time { return nowRecover }
		tt := ui.NewTesterWith(func() { RenderProportionalTimelineBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "双标 IF 染色比例时间线", "计划 13.1 h", "跨天 +1 日", "存在超时", "一抗过夜孵育", "实测 14.5 h (超时 +30 min)", "DAPI 核染")
	}

	// Design mode interactive duration edit + run timer completion
	stDesign := NewProportionalTimelineState("tl-2", model)
	stDesign.NowFunc = func() time.Time { return nowRecover }
	ttD := ui.NewTesterWith(func() { RenderProportionalTimelineBlock(tok, stDesign, false) }, 1120, 900, ui.TesterOptions{})
	ttD.Frame()
	stDesign.AdjustDuration(0, 15)
	if stDesign.Model.Intervals[0].DurationMin != 45 {
		t.Fatalf("expected 45 min after +15m, got %v", stDesign.Model.Intervals[0].DurationMin)
	}
	stDesign.Mode = "run"
	stDesign.TriggerRunAction(0, "start", nil)
	if stDesign.Model.Intervals[0].Status != "running" {
		t.Fatalf("expected running status after start")
	}
	stDesign.TriggerRunAction(0, "complete", nil)
	if stDesign.Model.Intervals[0].Status != "completed" || stDesign.Model.Intervals[0].ActualMin == nil {
		t.Fatalf("expected completed with ActualMin recorded, got %+v", stDesign.Model.Intervals[0])
	}
}

func TestWave3ImageCompareDesktopAndMobile(t *testing.T) {
	tok := tokens.LightTokens()
	model := asterdoc.ImageCompareModel{
		Title:             "COL1 / OCN 多条件图像对照",
		Conditions:        []string{"Control", "Treatment"},
		Channels:          []string{"DAPI", "COL1", "OCN"},
		DefaultScaleBarUm: 50,
		Slots: []asterdoc.ImagePanelSlot{
			{SlotID: "c-dapi", SampleID: "S01", Condition: "Control", Channel: "DAPI", OrigName: "c_dapi.png", AssetPath: "./assets/blobs/aa/aa11.png", SHA256: "aa11223344556677", SizeBytes: 2500000, WidthPx: 1024, HeightPx: 1024, UmPerPixel: 0.5, ScaleBarUm: 50, ExposureMs: 120, Objective: "20x", Status: "captured", Confirmed: true},
			{SlotID: "c-col1", SampleID: "S01", Condition: "Control", Channel: "COL1", OrigName: "c_col1.png", AssetPath: "./assets/blobs/bb/bb11.png", SHA256: "bb11223344556677", SizeBytes: 2200000, WidthPx: 1024, HeightPx: 1024, UmPerPixel: 0.5, ScaleBarUm: 50, ExposureMs: 200, Objective: "20x", Status: "captured"},
			{SlotID: "c-ocn", SampleID: "S01", Condition: "Control", Channel: "OCN", Status: "missing", MissingReason: "边缘干涸无视野"},
			{SlotID: "t-dapi", SampleID: "S09", Condition: "Treatment", Channel: "DAPI", OrigName: "t_dapi.png", AssetPath: "./assets/blobs/cc/cc11.png", SHA256: "cc11223344556677", SizeBytes: 2400000, WidthPx: 1024, HeightPx: 1024, UmPerPixel: 0.5, ScaleBarUm: 50, ExposureMs: 120, Objective: "20x", Status: "captured"},
			{SlotID: "t-col1", SampleID: "S09", Condition: "Treatment", Channel: "COL1", OrigName: "t_col1.png", AssetPath: "./assets/blobs/dd/dd11.png", SHA256: "dd11223344556677", SizeBytes: 2400000, WidthPx: 1024, HeightPx: 1024, UmPerPixel: 0.5, ScaleBarUm: 50, ExposureMs: 200, Objective: "20x", Status: "captured"},
			{SlotID: "t-ocn", SampleID: "S09", Condition: "Treatment", Channel: "OCN", Status: "empty"},
		},
	}
	for _, sz := range []struct {
		w, h   float32
		mobile bool
	}{{1120, 900, false}, {402, 874, true}} {
		st := NewImageCompareBlockState("img-1", model)
		st.Mode = "run"
		tt := ui.NewTesterWith(func() { RenderImageCompareBlock(tok, st, sz.mobile) }, sz.w, sz.h, ui.TesterOptions{})
		tt.Frame()
		assertHas(t, tt, "COL1 / OCN 多条件图像对照", "已归档 4/6", "异常/缺失 1", ">2 MiB 外置 4", "50 µm", "SHA:aa112233", "边缘干涸无视野", "空图槽 · 待采集")

		// Non-destructive ROI preserves SHA-256
		beforeSHA := st.Model.Slots[0].SHA256
		st.AddNonDestructiveROI("c-dapi", "皮质骨 ROI")
		if st.Model.Slots[0].SHA256 != beforeSHA || len(st.Model.Slots[0].ROIs) != 1 {
			t.Fatalf("ROI must be non-destructive and keep SHA-256 unchanged")
		}
		// Confirmed image cannot be silently overwritten via missing mark
		st.MarkSlotMissingOrAbnormal("c-dapi", "missing", "overwrite")
		if st.Model.Slots[0].Status != "captured" || !strings.Contains(st.StatusNotice, "禁止静默覆盖") {
			t.Fatalf("expected confirmed slot overwrite guard, got status=%q notice=%q", st.Model.Slots[0].Status, st.StatusNotice)
		}
	}

	// Uncalibrated image compare must NOT show fake calibrated scale bar pill
	uncalModel := asterdoc.ImageCompareModel{
		Title:             "未校准图组",
		Conditions:        []string{"Control"},
		Channels:          []string{"DAPI"},
		DefaultScaleBarUm: 50,
		Slots: []asterdoc.ImagePanelSlot{
			{SlotID: "u-1", Condition: "Control", Channel: "DAPI", Status: "captured", WidthPx: 1024, UmPerPixel: 0, SHA256: "abc12345"},
		},
	}
	stUncal := NewImageCompareBlockState("img-uncal", uncalModel)
	ttU := ui.NewTesterWith(func() { RenderImageCompareBlock(tok, stUncal, false) }, 1120, 900, ui.TesterOptions{})
	ttU.Frame()
	assertHas(t, ttU, "待校准比例尺", "未校准比例尺")
	if strings.Contains(strings.Join(ttU.Texts(), "\n"), "标尺 50 µm") {
		t.Fatalf("uncalibrated model must NOT display calibrated 标尺 50 µm pill; texts=%v", ttU.Texts())
	}
}
