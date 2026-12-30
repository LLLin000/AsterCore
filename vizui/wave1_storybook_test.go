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

func buildProductionWave1ManuscriptFixture(
	tok tokens.Tokens,
	title string,
	groupsSt *GroupsEditorState,
	plateSt *PlateDesignerState,
	seedSt *CellSeedingBlockState,
	ratioSt *RatioPrepBlockState,
	viewportW float32,
) {
	mobile := viewportW > 0 && viewportW < 680
	pad := float32(tok.Spacing24)
	if mobile {
		pad = float32(tok.Spacing12)
	}
	stepBadge := func(num, heading string) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(num).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Accent))
			ui.Text(heading).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
		})
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(tok.Canvas),
		s.Padding(pad),
		s.Gap(float32(tok.Spacing16)),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(title).Style(s.FontSize(float32(tok.TextPage)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			ui.Text("比较不同处理条件对细胞活力的影响。").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.TextMuted))
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
		RenderPlateAndGroupsComposition(tok, plateSt, groupsSt, viewportW)
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
		stepBadge("01", "细胞计数与接种")
		RenderCellSeedingBlock(tok, seedSt, mobile)
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
		stepBadge("02", "工作液配制")
		RenderRatioPrepBlock(tok, ratioSt, mobile)
	})
}

func makeParametricGroupsFixture() []ExperimentalGroupSpec {
	return []ExperimentalGroupSpec{
		{ID: "ctrl", Name: "Vehicle control", Role: "control", BioN: 2, TechReplicates: 3, ColorIdx: 0},
		{ID: "drug-a", Name: "Drug A", Role: "treatment", BioN: 2, TechReplicates: 3, ColorIdx: 1},
		{ID: "drug-b", Name: "Drug B", Role: "treatment", BioN: 2, TechReplicates: 3, ColorIdx: 2},
		{ID: "blank", Name: "Blank media", Role: "blank", BioN: 1, TechReplicates: 3, ColorIdx: 3},
	}
}

func makeGoldenGroupsFixture() []ExperimentalGroupSpec {
	return []ExperimentalGroupSpec{
		{ID: "ctrl", Name: "Vehicle control", Role: "control", BioN: 3, TechReplicates: 2, ColorIdx: 0},
		{ID: "low", Name: "Low dose", Role: "treatment", BioN: 3, TechReplicates: 2, ColorIdx: 1},
		{ID: "mid", Name: "Medium dose", Role: "treatment", BioN: 3, TechReplicates: 2, ColorIdx: 2},
		{ID: "high", Name: "High dose", Role: "treatment", BioN: 3, TechReplicates: 2, ColorIdx: 3},
		{ID: "blank", Name: "Blank", Role: "blank", BioN: 1, TechReplicates: 3, ColorIdx: 4},
	}
}

func TestWave1Production_NoDevJargon_And_LiveCoreMath(t *testing.T) {
	tok := tokens.LightTokens()
	groups := NewGroupsEditorState(makeGoldenGroupsFixture())
	plate := NewPlateDesignerState("plate-1", "", 96, groups.Groups)
	// Pin Blank wells B2:B4, then trigger Auto-Fill diff and apply
	plate.Selected = map[string]bool{"B2": true, "B3": true, "B4": true}
	plate.AssignSelectedToGroup(ExperimentalGroupSpec{ID: "blank", Name: "Blank", Role: "blank"})
	plate.TogglePinSelected()
	plate.Selected = map[string]bool{}
	plate.PreviewAutoFill(groups.ToPlateLayoutSpecs(false))
	plate.ApplyAutoFill()

	seedSt := NewCellSeedingBlockState("细胞计数与接种",
		scimath.CellCountInput{DilutionFactor: 2},
		scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10},
	)
	seedSt.TargetRef = asterdoc.OperationTargetRef{ContainerID: "plate-1", OperationID: "seed-1", Scope: asterdoc.ScopeCellSeededWells}
	seedSt.ResolveWells = plate.SortedWells

	ratioSt := NewRatioPrepBlockState("CCK-8 工作液", "CCK-8 原液", "完全培养基",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, OveragePct: 10, Mode: "simple_dilution"},
	)
	ratioSt.TargetRef = asterdoc.OperationTargetRef{ContainerID: "plate-1", OperationID: "detect-1", Scope: asterdoc.ScopeAllOccupiedWells}
	ratioSt.ResolveWells = plate.SortedWells

	tt := ui.NewTesterWith(func() {
		buildProductionWave1ManuscriptFixture(tok, "Cell viability experiment", groups, plate, seedSt, ratioSt, 1120)
	}, 1120, 1280, ui.TesterOptions{})
	tt.Frame()

	// Must display Design waiting state before cell count is entered
	if !tt.HasText("待实测计数") || !tt.HasText("132,000") || !tt.HasText("2.64 mL") {
		t.Fatalf("expected live Design waiting state & totals, got %v", tt.Texts())
	}
	if tt.HasText("132.0 µL 细胞悬液") {
		t.Fatalf("must not show 132.0 uL stock before count is entered: %v", tt.Texts())
	}

	// Must have ZERO developer jargon anywhere in screen texts
	joined := strings.Join(tt.Texts(), "\n")
	for _, banned := range []string{"SC-01", "SC-07", "SC-11", "SC-14", "(plate-", "bio_n =", "W1-Golden", "#@ ", "Markdown-first", "Reading · M"} {
		if strings.Contains(joined, banned) {
			t.Fatalf("developer jargon %q leaked into rendered UI:\n%s", banned, joined)
		}
	}

	// Enter live cell count -> updates through scimath.CountCells & scimath.ComputeCellSeeding
	seedSt.SetSquareCounts([]int{50, 50, 50, 50}, []int{2, 2, 2, 2}, 2)
	tt.Frame()
	if !tt.HasText("可执行") || !tt.HasText("原细胞悬液") || !tt.HasText("132 µL") || !tt.HasText("培养基") || !tt.HasText("2.51 mL") || !tt.HasText("297 µL") || !tt.HasText("2.67 mL") || !tt.HasText("2.97 mL") {
		t.Fatalf("expected live computed Ready seeding & ratio values, got %v", tt.Texts())
	}
}

func TestWave1Production_ParametricNonGolden_DirectPlate_And_Browser(t *testing.T) {
	tok := tokens.LightTokens()
	// Non-Golden parametric setup: 3 cell groups * 2 bio * 3 tech = 18 wells + 3 blank = 21 total
	groups := NewGroupsEditorState(makeParametricGroupsFixture())
	plate := NewPlateDesignerState("plate-param", "96-well plate", 96, groups.Groups)

	// Direct-manipulation test: assign B2 & B3 to Control & Lock them (pinned treatment wells!),
	// then H10..H12 to Blank & Lock them -> Auto-Fill MUST add only 4 more Control wells (total 6, NOT 8).
	plate.SelectWell("B2", false)
	plate.SelectWell("B3", true)
	plate.AssignSelectedToGroup(groups.Groups[0]) // ctrl
	plate.TogglePinSelected()

	plate.SelectWell("H10", false)
	plate.SelectWell("H11", true)
	plate.SelectWell("H12", true)
	plate.AssignSelectedToGroup(groups.Groups[3]) // blank
	plate.TogglePinSelected()

	diff := plate.PreviewAutoFill(groups.ToPlateLayoutSpecs(false))
	if len(diff.AutoAssigned["ctrl"]) != 4 || len(diff.PreservedPinned) != 5 {
		t.Fatalf("expected 4 auto-assigned ctrl wells and 5 preserved pins, got auto=%v pinned=%d", diff.AutoAssigned["ctrl"], len(diff.PreservedPinned))
	}
	plate.ApplyAutoFill()
	seeded, blank, pinned, total := plate.WellCounts()
	if seeded != 18 || blank != 3 || pinned != 5 || total != 21 {
		t.Fatalf("got seeded=%d blank=%d pinned=%d total=%d, want 18/3/5/21", seeded, blank, pinned, total)
	}

	// Copy/paste & Undo/Redo on plate
	plate.SelectWell("B2", false)
	plate.CopySelected()
	plate.SelectWell("F2", false)
	plate.PasteToSelected()
	if plate.Wells["F2"].GroupID != "ctrl" {
		t.Fatalf("paste failed: %+v", plate.Wells["F2"])
	}
	if !plate.Undo() {
		t.Fatalf("expected Undo to succeed")
	}
	if _, exists := plate.Wells["F2"]; exists {
		t.Fatalf("Undo did not revert pasted well F2")
	}
	if !plate.Redo() || plate.Wells["F2"].GroupID != "ctrl" {
		t.Fatalf("Redo did not restore pasted well F2")
	}
	plate.Undo() // restore clean 18/3/21 state

	// Non-Golden cell seeding: 1.5e6 viable/mL ([75,76,74,75] dil 2) -> 18 wells * 5000 * 1.1 = 99,000 cells, 1980 uL -> 66.0 uL stock + 1.914 mL media
	seedSt := NewCellSeedingBlockState("细胞计数与接种",
		scimath.CellCountInput{SquareCounts: []int{75, 76, 74, 75}, DilutionFactor: 2},
		scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10},
	)
	seedSt.TargetRef = asterdoc.OperationTargetRef{Scope: asterdoc.ScopeCellSeededWells}
	seedSt.ResolveWells = plate.SortedWells

	// Non-Golden ratio: 1:50 on 21 wells -> total 2.310 mL, stock 46.2 uL, diluent 2.264 mL
	ratioSt := NewRatioPrepBlockState("药物工作液", "药物母液", "培养基",
		scimath.RatioDilutionInput{RatioDenom: 50, VolumePerTargetUL: 100, OveragePct: 10, Mode: "simple_dilution"},
	)
	ratioSt.TargetRef = asterdoc.OperationTargetRef{Scope: asterdoc.ScopeAllOccupiedWells}
	ratioSt.ResolveWells = plate.SortedWells

	ttParam := ui.NewTesterWith(func() {
		buildProductionWave1ManuscriptFixture(tok, "Parametric non-Golden validation", groups, plate, seedSt, ratioSt, 1120)
	}, 1120, 1280, ui.TesterOptions{})
	ttParam.Frame()
	if !ttParam.HasText("99,000") || !ttParam.HasText("原细胞悬液") || !ttParam.HasText("66 µL") || !ttParam.HasText("培养基") || !ttParam.HasText("1.91 mL") || !ttParam.HasText("46.2 µL") || !ttParam.HasText("2.31 mL") {
		t.Fatalf("non-Golden parametric values mismatch: %v", ttParam.Texts())
	}

	// Invalid ratio 1:0.5 MUST hide RatioBar & valid output
	ratioBad := NewRatioPrepBlockState("工作液配制", "母液", "缓冲液",
		scimath.RatioDilutionInput{RatioDenom: 0.5, VolumePerTargetUL: 100, TargetCount: 21, OveragePct: 10},
	)
	ttBad := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, ratioBad, false) }, 900, 220, ui.TesterOptions{})
	ttBad.Frame()
	if !ttBad.HasText("无效配液比例") || ttBad.HasText("缓冲液") || ttBad.HasText("2.310 mL") {
		t.Fatalf("invalid dilution must hide diluent/totals and show error: %v", ttBad.Texts())
	}

	// Live working Component Browser callback
	var inserted []string
	cb := NewComponentBrowserState(func(kind string) { inserted = append(inserted, kind) })
	ttCB := ui.NewTesterWith(func() { RenderComponentBrowser(tok, cb, false) }, 960, 420, ui.TesterOptions{})
	ttCB.Frame()
	if err := ttCB.Click("96 孔板设计"); err != nil {
		t.Fatalf("click browser plate item: %v", err)
	}
	ttCB.Frame()
	if len(inserted) != 1 || inserted[0] != "plate" {
		t.Fatalf("expected live browser callback [plate], got %v", inserted)
	}

	// Row/Col selection & direct-manipulation non-duplicate Blank button check
	plate.SelectRow(0, false)
	if len(plate.Selected) != 12 || !plate.Selected["A1"] || !plate.Selected["A12"] {
		t.Fatalf("SelectRow(0) failed: %+v", plate.Selected)
	}
	plate.SelectCol(1, false)
	if len(plate.Selected) != 8 || !plate.Selected["A2"] || !plate.Selected["H2"] {
		t.Fatalf("SelectCol(1) failed: %+v", plate.Selected)
	}
	plate.selectBox(1, 1, 2, 3, false)
	if len(plate.Selected) != 6 || !plate.Selected["B2"] || !plate.Selected["C4"] {
		t.Fatalf("selectBox(1,1..2,3) failed: %+v", plate.Selected)
	}
}

func TestWave1Step21_SharedPrimitives_Binding_Density_And_StrictValidation(t *testing.T) {
	tok := tokens.LightTokens()

	// 1. CompactPlateCanvas + RenderPairedReplicateDots + RenderPlateDiffBanner
	spec := CompactPlateSpec{
		Rows: 8, Cols: 12,
		WellGroup: map[string]string{"B2": "ctrl", "B3": "ctrl", "H10": "blank"},
		WellRole:  map[string]string{"B2": "control", "B3": "control", "H10": "blank"},
		Pinned:    map[string]bool{"B2": true, "H10": true},
		GroupOrder:  []string{"ctrl", "blank"},
		GroupLabels: map[string]string{"ctrl": "Control", "blank": "Blank"},
	}
	diff := &asterdoc.LayoutDiffPreview{
		PreservedPinned: []asterdoc.PlateWellState{{Well: "B2"}, {Well: "H10"}},
		Added:           []asterdoc.PlateWellState{{Well: "B4"}},
		OverPinnedByGroup: map[string]int{},
		UnplacedByGroup:   map[string]int{},
	}
	ttShared := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Gap(float32(tok.Spacing8))).Children(func() {
			RenderCompactPlateCanvas(tok, spec)
			RenderPairedReplicateDots(tok, 8, 5, tok.Accent)
			RenderPlateDiffBanner(tok, diff, func() {}, func() {})
		})
	}, 420, 420, ui.TesterOptions{})
	ttShared.Frame()
	if !ttShared.HasText("Control 2") || !ttShared.HasText("已锁定 2 孔") || !ttShared.HasText("8×5") || !ttShared.HasText("保留锁定 2") {
		t.Fatalf("shared primitives render mismatch: %v", ttShared.Texts())
	}

	// 2. Multi-plate strict container binding, manual mode & embedded 4-tier density
	opCtx := asterdoc.PlateOperationContext{
		Containers: map[string][]asterdoc.PlateWellState{
			"plate-a": {
				{Well: "B2", GroupID: "ctrl", Role: "control"},
				{Well: "B3", GroupID: "ctrl", Role: "control"},
				{Well: "H12", GroupID: "blank", Role: "blank"},
			},
			"plate-b": {
				{Well: "C2", GroupID: "t1", Role: "treatment"},
				{Well: "C3", GroupID: "t1", Role: "treatment"},
				{Well: "C4", GroupID: "t1", Role: "treatment"},
				{Well: "C5", GroupID: "t1", Role: "treatment"},
				{Well: "C6", GroupID: "t1", Role: "treatment"},
				{Well: "C7", GroupID: "t1", Role: "treatment"},
			},
		},
	}
	ratioSt := NewRatioPrepBlockState("工作液配制", "母液", "缓冲液",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, OveragePct: 10},
	)
	ratioSt.ID = "calc-r1"
	ratioSt.Embedded = true
	ratioSt.SourceMode = "bound"
	ratioSt.TargetRef = asterdoc.OperationTargetRef{Scope: asterdoc.ScopeAllOccupiedWells} // intentionally missing ContainerID!
	ratioSt.OpContext = &opCtx
	ratioSt.ContainerOptions = []ContainerBindingOption{
		{ID: "plate-a", Title: "Plate A", WellCount: 3},
		{ID: "plate-b", Title: "Plate B", WellCount: 6},
	}

	ttBind := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12))).Children(func() {
			RenderRatioPrepContent(tok, ratioSt, false)
		})
	}, 900, 360, ui.TesterOptions{})
	ttBind.Frame()
	// Missing ContainerID MUST fail loudly with diagnostic error and hide bogus 1-well result
	if !ttBind.HasText("未绑定目标孔板") {
		t.Fatalf("expected unbound plate diagnostic error, got %v", ttBind.Texts())
	}
	// Embedded must NOT render duplicate top title
	if ttBind.HasText("工作液配制") {
		t.Fatalf("Embedded=true must suppress duplicate top title, got %v", ttBind.Texts())
	}

	// Click Plate B container selector pill -> switches to 6 wells -> total 660 uL (1:10 -> 66.0 uL)
	if err := ttBind.Click("Plate B (6孔)"); err != nil {
		t.Fatalf("click Plate B selector: %v", err)
	}
	ttBind.Frame()
	if !ttBind.HasText("66 µL") || !ttBind.HasText("660 µL") {
		t.Fatalf("expected Plate B 6-well volumes (66.0 uL / 660.0 uL), got %v", ttBind.Texts())
	}

	// Switch to standalone manual mode
	if err := ttBind.Click("独立手动"); err != nil {
		t.Fatalf("click manual mode: %v", err)
	}
	ttBind.Frame()
	if !ttBind.HasText("目标孔数") {
		t.Fatalf("expected manual well count input in manual mode, got %v", ttBind.Texts())
	}

	// Switch to micro density
	ratioSt.SourceMode = "bound"
	ratioSt.TargetRef.ContainerID = "plate-a"
	ratioSt.Density = "micro"
	bumpRev(ratioSt.Rev)
	ttBind.Frame()
	if !ttBind.HasText("33 µL + 297 µL = 330 µL") {
		t.Fatalf("expected micro density 1-line equation for plate-a (3 wells), got %v", ttBind.Texts())
	}

	// 3. CellSeeding strict invalid input rejection (non-integer square & dilution <= 0)
	seedSt := NewCellSeedingBlockState("细胞计数与接种",
		scimath.CellCountInput{SquareCounts: []int{75, 76, 74, 75}, DilutionFactor: 2},
		scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10},
	)
	seedSt.ID = "calc-s1"
	seedSt.Embedded = true
	seedSt.SourceMode = "bound"
	seedSt.TargetRef = asterdoc.OperationTargetRef{ContainerID: "plate-a", Scope: asterdoc.ScopeCellSeededWells}
	seedSt.OpContext = &opCtx
	seedSt.SetSquareCounts([]int{75, 76}, nil, 0) // dilution <= 0 MUST fail loudly!
	ttSeed := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12))).Children(func() {
			RenderCellSeedingContent(tok, seedSt, false)
		})
	}, 900, 420, ui.TesterOptions{})
	ttSeed.Frame()
	if !ttSeed.HasText("稀释倍数必须大于 0") {
		t.Fatalf("expected explicit error for dilution_factor<=0, got %v", ttSeed.Texts())
	}
}

func TestWave1Production_ExportScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERVIZ_EXPORT_DIR")
	if outDir == "" {
		t.Skip("ASTERVIZ_EXPORT_DIR not set; skipping Wave 1 production PNG export")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	tok := tokens.LightTokens()
	export := func(name string, w, h float32, build func()) {
		t.Helper()
		tt := ui.NewTesterWith(build, w, h, ui.TesterOptions{})
		tt.Frame()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: nil image", name)
		}
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("%s: create: %v", name, err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatalf("%s: encode: %v", name, err)
		}
		_ = f.Close()
	}

	groups := NewGroupsEditorState(makeGoldenGroupsFixture())
	plate := NewPlateDesignerState("plate-1", "96-well plate", 96, groups.Groups)
	plate.Selected = map[string]bool{"B2": true, "B3": true, "B4": true}
	plate.AssignSelectedToGroup(ExperimentalGroupSpec{ID: "blank", Name: "Blank", Role: "blank"})
	plate.TogglePinSelected()
	plate.PreviewAutoFill(groups.ToPlateLayoutSpecs(false))
	plate.ApplyAutoFill()
	plate.Selected = map[string]bool{"B5": true, "B6": true}
	plate.HoveredWell = "B5"

	seedSt := NewCellSeedingBlockState("细胞计数与接种",
		scimath.CellCountInput{SquareCounts: []int{50, 50, 50, 50}, DeadCounts: []int{3, 2, 3, 2}, DilutionFactor: 2},
		scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, OveragePct: 10},
	)
	seedSt.TargetRef = asterdoc.OperationTargetRef{Scope: asterdoc.ScopeCellSeededWells}
	seedSt.ResolveWells = plate.SortedWells

	ratioSt := NewRatioPrepBlockState("CCK-8 工作液", "CCK-8 原液", "培养基",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, OveragePct: 10},
	)
	ratioSt.TargetRef = asterdoc.OperationTargetRef{Scope: asterdoc.ScopeAllOccupiedWells}
	ratioSt.ResolveWells = plate.SortedWells

	export("w1_prod_desktop.png", 1120, 1080, func() {
		buildProductionWave1ManuscriptFixture(tok, "Cell viability experiment", groups, plate, seedSt, ratioSt, 1120)
	})
	export("w1_prod_mobile.png", 402, 1380, func() {
		buildProductionWave1ManuscriptFixture(tok, "Cell viability experiment", groups, plate, seedSt, ratioSt, 402)
	})
	export("w1_prod_browser_and_states.png", 1040, 820, func() {
		cb := NewComponentBrowserState(func(string) {})
		waiting := NewCellSeedingBlockState("细胞计数与接种",
			scimath.CellCountInput{DilutionFactor: 2},
			scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, TargetWellCount: 18, OveragePct: 10},
		)
		invalid := NewRatioPrepBlockState("工作液配制", "母液", "稀释液",
			scimath.RatioDilutionInput{RatioDenom: 0.5, VolumePerTargetUL: 100, TargetCount: 18, OveragePct: 10},
		)
		ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing16))).Children(func() {
			RenderComponentBrowser(tok, cb, false)
			RenderCellSeedingBlock(tok, waiting, false)
			RenderRatioPrepBlock(tok, invalid, false)
		})
	})
}

func TestWave1Step21_InputsRetainFocusAcrossClearAndType(t *testing.T) {
	tok := tokens.LightTokens()

	seedSt := NewCellSeedingBlockState("细胞计数与接种",
		scimath.CellCountInput{SquareCounts: []int{75, 76, 74, 75}, DilutionFactor: 1},
		scimath.CellSeedingInput{TargetCellsPerWell: 5000, VolumePerWellUL: 100, TargetWellCount: 18, OveragePct: 10},
	)
	seedSt.ID = "focus-s1"
	seedSt.SourceMode = "manual"

	ttSeed := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12))).Children(func() {
			RenderCellSeedingContent(tok, seedSt, false)
		})
	}, 900, 460, ui.TesterOptions{})
	ttSeed.Frame()

	dilLbl, ok := ttSeed.Find("稀释倍数 ×")
	if !ok {
		t.Fatalf("missing 稀释倍数 × label")
	}
	var dilBox ui.Rect
	for _, info := range ttSeed.AccessAll() {
		if info.Offscreen || info.Role != ui.RoleTextField {
			continue
		}
		b := info.Bounds
		if b.X > dilLbl.X && b.Y >= dilLbl.Y-16 && b.Y <= dilLbl.Y+dilLbl.H+16 {
			dilBox = b
			break
		}
	}
	if dilBox.W <= 0 {
		t.Fatalf("failed to find dilution_factor input box")
	}
	ttSeed.ClickAt(ui.Point{X: dilBox.X + dilBox.W*0.5, Y: dilBox.Y + dilBox.H*0.5})
	ttSeed.Frame()
	ttSeed.KeyPress(ui.Ctrl, ui.KeyA)
	ttSeed.KeyPress(0, ui.KeyBackspace)
	ttSeed.Frame()
	if !ttSeed.HasText("稀释倍数必须大于 0") {
		t.Fatalf("expected transient invalid error after clearing dilution_factor, got %v", ttSeed.Texts())
	}
	ttSeed.Type("2")
	ttSeed.Frame()
	if seedSt.CountInput.DilutionFactor != 2 {
		t.Fatalf("expected DilutionFactor=2 after typing with preserved focus, got %v (texts=%v)",
			seedSt.CountInput.DilutionFactor, ttSeed.Texts())
	}
	if !ttSeed.HasText("原细胞悬液") || !ttSeed.HasText("66 µL") {
		t.Fatalf("expected live seeding output 66.0 uL after typing 2, got %v", ttSeed.Texts())
	}

	ratioSt := NewRatioPrepBlockState("工作液配制", "母液", "缓冲液",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, TargetCount: 21, OveragePct: 10},
	)
	ratioSt.ID = "focus-r1"
	ratioSt.SourceMode = "manual"

	ttRatio := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12))).Children(func() {
			RenderRatioPrepContent(tok, ratioSt, false)
		})
	}, 900, 420, ui.TesterOptions{})
	ttRatio.Frame()

	rLbl, ok := ttRatio.Find("稀释比例 1 :")
	if !ok {
		t.Fatalf("missing 稀释比例 1 : label")
	}
	var ratioBox ui.Rect
	for _, info := range ttRatio.AccessAll() {
		if info.Offscreen || info.Role != ui.RoleTextField {
			continue
		}
		b := info.Bounds
		if b.X > rLbl.X && b.Y >= rLbl.Y-16 && b.Y <= rLbl.Y+rLbl.H+16 {
			ratioBox = b
			break
		}
	}
	if ratioBox.W <= 0 {
		t.Fatalf("failed to find ratio-denom input box")
	}
	ttRatio.ClickAt(ui.Point{X: ratioBox.X + ratioBox.W*0.5, Y: ratioBox.Y + ratioBox.H*0.5})
	ttRatio.Frame()
	ttRatio.KeyPress(ui.Ctrl, ui.KeyA)
	ttRatio.KeyPress(0, ui.KeyBackspace)
	ttRatio.Frame()
	ttRatio.Type("50")
	ttRatio.Frame()
	if ratioSt.Input.RatioDenom != 50 {
		t.Fatalf("expected RatioDenom=50 after clearing and typing, got %v", ratioSt.Input.RatioDenom)
	}
	if !ttRatio.HasText("46.2 µL") || !ttRatio.HasText("2.26 mL") {
		t.Fatalf("expected 46.2 uL / 2.264 mL for 1:50, got %v", ttRatio.Texts())
	}

	// Explicit well selection UI editing ("手动孔位" -> "B2, B3, C4" + malformed rejection)
	opCtx := asterdoc.PlateOperationContext{
		Containers: map[string][]asterdoc.PlateWellState{
			"plate-a": {
				{Well: "B2", GroupID: "c", Role: "control"},
				{Well: "B3", GroupID: "c", Role: "control"},
				{Well: "C4", GroupID: "t", Role: "treatment"},
				{Well: "C5", GroupID: "t", Role: "treatment"},
			},
		},
	}
	expCalls := 0
	var lastExplicit []string
	ratioExp := NewRatioPrepBlockState("工作液配制", "母液", "缓冲液",
		scimath.RatioDilutionInput{RatioDenom: 10, VolumePerTargetUL: 100, OveragePct: 10},
	)
	ratioExp.ID = "explicit-r1"
	ratioExp.SourceMode = "bound"
	ratioExp.TargetRef = asterdoc.OperationTargetRef{ContainerID: "plate-a", Scope: asterdoc.ScopeAllOccupiedWells}
	ratioExp.OpContext = &opCtx
	ratioExp.ContainerOptions = []ContainerBindingOption{{ID: "plate-a", Title: "Plate A", WellCount: 4}}
	ratioExp.OnChange = func() {
		expCalls++
		lastExplicit = append([]string(nil), ratioExp.TargetRef.ExplicitWells...)
	}

	ttExp := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12))).Children(func() {
			RenderRatioPrepContent(tok, ratioExp, false)
		})
	}, 900, 420, ui.TesterOptions{})
	ttExp.Frame()
	if err := ttExp.Click("手动孔位"); err != nil {
		t.Fatalf("click 手动孔位: %v", err)
	}
	ttExp.Frame()
	if !ttExp.HasText("目标孔位") {
		t.Fatalf("expected 目标孔位 field in ScopeExplicitSelection, got %v", ttExp.Texts())
	}
	wLbl, _ := ttExp.Find("目标孔位")
	var wBox ui.Rect
	for _, info := range ttExp.AccessAll() {
		if info.Offscreen || info.Role != ui.RoleTextField {
			continue
		}
		b := info.Bounds
		if b.X > wLbl.X && b.Y >= wLbl.Y-16 && b.Y <= wLbl.Y+wLbl.H+16 {
			wBox = b
			break
		}
	}
	if wBox.W <= 0 {
		t.Fatalf("failed to find explicit-wells input box")
	}
	ttExp.ClickAt(ui.Point{X: wBox.X + wBox.W*0.5, Y: wBox.Y + wBox.H*0.5})
	ttExp.Frame()
	ttExp.Type("bad-well")
	ttExp.Frame()
	if !ttExp.HasText("目标孔位格式无效") {
		t.Fatalf("expected malformed explicit-wells rejection, got %v", ttExp.Texts())
	}
	ttExp.KeyPress(ui.Ctrl, ui.KeyA)
	ttExp.KeyPress(0, ui.KeyBackspace)
	ttExp.Type("b2, B3, c4")
	ttExp.Frame()
	if len(lastExplicit) != 3 || lastExplicit[0] != "B2" || lastExplicit[1] != "B3" || lastExplicit[2] != "C4" || expCalls == 0 {
		t.Fatalf("expected ExplicitWells=[B2 B3 C4] via OnChange, got %v (calls=%d)", lastExplicit, expCalls)
	}
	if !ttExp.HasText("33 µL") || !ttExp.HasText("330 µL") {
		t.Fatalf("expected 3-well explicit calculation 33.0 uL / 330.0 uL, got %v", ttExp.Texts())
	}
}
