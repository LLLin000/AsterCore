package vizui

import (
	"math"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func almostEqF64(a, b, eps float64) bool {
	return math.Abs(a-b) <= eps
}

func TestWBCutConstraintEnforces5kDaMarginAndRubberBand(t *testing.T) {
	m := asterdoc.DefaultWBMembraneModel()
	// Default targets: COL1A1=139, Vinculin=117, GAPDH=37; default cut-1=75 kDa.
	c := WBCutConstraint(0, 75, m.Targets, m.CalibratedMinKDa, m.CalibratedMaxKDa, false)

	if !c.HasHardMin || !c.HasHardMax {
		t.Fatalf("expected hard bounds enabled, got %+v", c)
	}
	if !almostEqF64(c.HardMin, 42, 1e-6) {
		t.Fatalf("expected HardMin = 37 + 5 = 42 kDa, got %v", c.HardMin)
	}
	if !almostEqF64(c.HardMax, 112, 1e-6) {
		t.Fatalf("expected HardMax = 117 - 5 = 112 kDa, got %v", c.HardMax)
	}
	if c.MaxRubberPx > 6.0 || c.MaxRubberPx <= 0 {
		t.Fatalf("expected 0 < MaxRubberPx <= 6.0, got %v", c.MaxRubberPx)
	}

	// Attempt to drag far downward into GAPDH (37 kDa) -> blocked at 42 kDa with <= 6px rubber-band.
	down := interact.ApplyScrubDelta(75, -1000, 2, false, c)
	if !down.HitWall || !down.HitWallMin {
		t.Fatalf("expected lower hard-stop wall hit, got %+v", down)
	}
	if down.ClampedValue < 42 {
		t.Fatalf("cut-line violated < 5 kDa margin below: %v < 42", down.ClampedValue)
	}
	if down.RubberOffsetPx < -6.0 || down.RubberOffsetPx >= 0 {
		t.Fatalf("expected rubber-band offset in [-6, 0), got %v", down.RubberOffsetPx)
	}

	// Attempt to drag far upward into Vinculin (117 kDa) -> blocked at 112 kDa with <= 6px rubber-band.
	up := interact.ApplyScrubDelta(75, 1000, 2, false, c)
	if !up.HitWall || !up.HitWallMax {
		t.Fatalf("expected upper hard-stop wall hit, got %+v", up)
	}
	if up.ClampedValue > 112 {
		t.Fatalf("cut-line violated < 5 kDa margin above: %v > 112", up.ClampedValue)
	}
	if up.RubberOffsetPx > 6.0 || up.RubberOffsetPx <= 0 {
		t.Fatalf("expected rubber-band offset in (0, 6], got %v", up.RubberOffsetPx)
	}

	// Narrow gap (< 10 kDa between bands) safely pins/locks cut-line.
	tight := []asterdoc.WBTargetBand{
		{ID: "a", Protein: "BandA", ExpectedKDa: 50},
		{ID: "b", Protein: "BandB", ExpectedKDa: 56},
	}
	cTight := WBCutConstraint(0, 53, tight, 10, 250, false)
	if !cTight.Locked || cTight.HardMin != 53 || cTight.HardMax != 53 {
		t.Fatalf("expected tight <10kDa corridor to lock safely at 53, got %+v", cTight)
	}
}

func TestOverfillScrubConstraintDetentsAndFineScrub(t *testing.T) {
	c := OverfillScrubConstraint(false)
	wantDetents := []float64{0, 10, 15, 20}
	if len(c.Detents) != len(wantDetents) {
		t.Fatalf("detents = %v, want %v", c.Detents, wantDetents)
	}
	for i, w := range wantDetents {
		if c.Detents[i] != w {
			t.Fatalf("detents[%d] = %v, want %v", i, c.Detents[i], w)
		}
	}

	// Snap to 10% and 15% detents (pxPerUnit=10, snapPx=6 -> tol=0.6).
	snap10 := interact.ApplyScrubDelta(8, 22, 10, false, c)
	if !snap10.SnappedDetent || snap10.ClampedValue != 10 {
		t.Fatalf("expected snap to 10%%, got %+v", snap10)
	}
	snap15 := interact.ApplyScrubDelta(12, 33, 10, false, c)
	if !snap15.SnappedDetent || snap15.ClampedValue != 15 {
		t.Fatalf("expected snap to 15%%, got %+v", snap15)
	}

	// Shift = 0.1x precision.
	normal := interact.ApplyScrubDelta(5, 20, 10, false, c) // +2%
	fine := interact.ApplyScrubDelta(5, 20, 10, true, c)    // +0.2%
	if !almostEqF64(normal.ClampedValue, 7, 1e-6) {
		t.Fatalf("normal overfill = %v, want 7", normal.ClampedValue)
	}
	if !fine.FineMode || !almostEqF64(fine.ClampedValue, 5.2, 1e-6) {
		t.Fatalf("fine overfill = %+v, want ClampedValue=5.2 FineMode=true", fine)
	}

	// Dynamic expansion when existing overfill > default max.
	expanded := OverfillScrubConstraintFor(45, false)
	if expanded.HardMax < 45 {
		t.Fatalf("expected expanded HardMax >= 45, got %v", expanded.HardMax)
	}
}

func TestAnnealingTmConstraintBoundsAndFineScrub(t *testing.T) {
	c := AnnealingTmConstraint(false)
	if c.HardMin != 40 || c.HardMax != 75 || c.Step != 0.5 || !almostEqF64(c.FineScale, 0.1, 1e-9) {
		t.Fatalf("unexpected AnnealingTmConstraint: %+v", c)
	}

	lo := interact.ApplyScrubDelta(42, -500, 4, false, c)
	if !lo.HitWall || lo.ClampedValue != 40 || lo.RubberOffsetPx < -6.0 {
		t.Fatalf("lower bound check failed: %+v", lo)
	}
	hi := interact.ApplyScrubDelta(72, 500, 4, false, c)
	if !hi.HitWall || hi.ClampedValue != 75 || hi.RubberOffsetPx > 6.0 {
		t.Fatalf("upper bound check failed: %+v", hi)
	}

	// Avoid detent positions (55/58/60/62/65/68/72) so we verify pure 0.1x precision.
	normal := interact.ApplyScrubDelta(56, 40, 10, false, c) // +4.0°C -> 60 (let's use 56 -> +1.0)
	_ = normal
	n1 := interact.ApplyScrubDelta(51, 10, 10, false, c) // +1.0°C -> 52.0
	f1 := interact.ApplyScrubDelta(51, 10, 10, true, c)  // +0.1°C -> 51.1
	if !almostEqF64(n1.ClampedValue, 52.0, 1e-6) {
		t.Fatalf("normal Tm = %v, want 52.0", n1.ClampedValue)
	}
	if !f1.FineMode || !almostEqF64(f1.ClampedValue, 51.1, 1e-6) {
		t.Fatalf("Shift 0.1x Tm = %+v, want 51.1", f1)
	}
}

func TestGeoInteractAllFiveBlocksLightAndDark(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tok := tokens.TokensForConfig(tokens.PresetPaper, tokens.DensityDefault, dark, true, 1.0)

		cases := []struct {
			name string
			view func()
		}{
			{
				name: "ratio_prep",
				view: func() {
					st := NewRatioPrepBlockState("一抗工作液", "抗体母液", "稀释液", scimath.RatioDilutionInput{
						Mode:              "simple_dilution",
						RatioDenom:        1000,
						VolumePerTargetUL: 100,
						OveragePct:        10,
						TargetCount:       12,
					})
					st.SourceMode = "manual"
					RenderRatioPrepBlock(tok, st, false)
				},
			},
			{
				name: "serial_dilution",
				view: func() {
					st := wave2SerialFixture()
					RenderSerialDilutionBlock(tok, st, false)
				},
			},
			{
				name: "wb_membrane",
				view: func() {
					st := &WBMembraneState{
						ID:    "wb-geo",
						Model: asterdoc.DefaultWBMembraneModel(),
						Rev:   ui.NewSignal(uint64(1)),
					}
					RenderWBMembraneBlock(tok, st, false)
				},
			},
			{
				name: "thermocycler",
				view: func() {
					st := &ThermocyclerState{
						ID:    "tc-geo",
						Model: asterdoc.DefaultThermocyclerModel("standard_pcr"),
						Rev:   ui.NewSignal(uint64(1)),
					}
					RenderThermocyclerBlock(tok, st, false)
				},
			},
			{
				name: "standard_curve",
				view: func() {
					st := wave2StdFixture()
					RenderStandardCurveBlock(tok, st, false)
				},
			},
		}

		for _, tc := range cases {
			tt := ui.NewTesterWith(tc.view, 1120, 900, ui.TesterOptions{Dark: dark})
			tt.Frame()
			if untracked := tt.Untracked(); len(untracked) > 0 {
				t.Fatalf("%s dark=%t: unexpected untracked signal reads: %v", tc.name, dark, untracked)
			}
		}
	}
}

func TestGeoInteractStandardCurveNodeToggleAndWBDragWall(t *testing.T) {
	tok := tokens.LightTokens()

	// 1. Standard curve QC pill click toggles outlier exclusion & fires both callbacks.
	// Per FS-2026-005D D-005D-2, measured (X, Y) coordinates are strictly read-only on the curve.
	stdSt := wave2StdFixture()
	toggledIdx := -1
	stdChanges := 0
	stdSt.OnTogglePoint = func(idx int) { toggledIdx = idx }
	stdSt.OnChange = func() { stdChanges++ }
	ttStd := ui.NewTesterWith(func() { RenderStandardCurveBlock(tok, stdSt, false) }, 1120, 900, ui.TesterOptions{})
	ttStd.Frame()

	origX, origY := stdSt.Points[2].X, stdSt.Points[2].Y
	nodeRect, ok := ttStd.Find("P2 (100,0.15)")
	if !ok {
		t.Fatalf("expected QC toggle pill 'P2 (100,0.15)' in standard curve block, got texts=%v", ttStd.Texts())
	}
	ttStd.ClickAt(ui.Point{X: nodeRect.X + nodeRect.W/2, Y: nodeRect.Y + nodeRect.H/2})
	ttStd.Frame()
	if toggledIdx != 2 || stdChanges != 1 {
		t.Fatalf("expected OnTogglePoint(2) and OnChange count=1, got toggledIdx=%d changes=%d", toggledIdx, stdChanges)
	}
	if stdSt.Points[2].isIncluded() {
		t.Fatalf("expected P2 excluded after QC pill click, got %+v", stdSt.Points[2])
	}
	if stdSt.Points[2].X != origX || stdSt.Points[2].Y != origY {
		t.Fatalf("measured point coordinates must NEVER mutate on toggle: got (%v,%v) want (%v,%v)",
			stdSt.Points[2].X, stdSt.Points[2].Y, origX, origY)
	}

	// Dragging across the excluded point pill MUST NOT mutate measured X or Y values.
	nodeRect, ok = ttStd.Find("P2 ×（已剔除）")
	if !ok {
		t.Fatalf("expected excluded QC pill 'P2 ×（已剔除）' after toggle, got texts=%v", ttStd.Texts())
	}
	pStart := ui.Point{X: nodeRect.X + nodeRect.W/2, Y: nodeRect.Y + nodeRect.H/2}
	pEnd := ui.Point{X: pStart.X + 8, Y: pStart.Y - 6}
	ttStd.PressButton(pStart, 0, 1)
	ttStd.MoveTo(ui.Point{X: pStart.X + 4, Y: pStart.Y - 3})
	ttStd.MoveTo(pEnd)
	ttStd.ReleaseButton(pEnd, 0)
	ttStd.Frame()
	if stdSt.Points[2].X != origX || stdSt.Points[2].Y != origY {
		t.Fatalf("dragging a standard curve point MUST NOT mutate measured X/Y: got (%v,%v) want (%v,%v)",
			stdSt.Points[2].X, stdSt.Points[2].Y, origX, origY)
	}
	if untracked := ttStd.Untracked(); len(untracked) > 0 {
		t.Fatalf("standard curve untracked reads: %v", untracked)
	}

	// 2. WB membrane AxisHandle drag respects < 5 kDa margin and commits on release.
	wbSt := &WBMembraneState{
		ID:    "wb-drag",
		Model: asterdoc.DefaultWBMembraneModel(),
		Rev:   ui.NewSignal(uint64(1)),
	}
	commits := 0
	wbSt.OnChange = func() { commits++ }
	ttWB := ui.NewTesterWith(func() { RenderWBMembraneBlock(tok, wbSt, false) }, 1120, 900, ui.TesterOptions{})
	ttWB.Frame()

	axisRect, ok := ttWB.Find("裁膜线 1")
	if !ok {
		t.Fatalf("expected interactive AxisHandle '裁膜线 1' in WB membrane block")
	}
	startPt := ui.Point{X: axisRect.X + axisRect.W/2, Y: axisRect.Y + axisRect.H/2}
	// Drag far downward toward GAPDH (37 kDa) -> must clamp >= 42 kDa.
	endPt := ui.Point{X: startPt.X, Y: startPt.Y + 240}
	ttWB.PressButton(startPt, 0, 1)
	ttWB.MoveTo(ui.Point{X: startPt.X, Y: startPt.Y + 120})
	ttWB.MoveTo(endPt)
	ttWB.ReleaseButton(endPt, 0)
	ttWB.Frame()

	if commits != 1 {
		t.Fatalf("expected 1 WB cut-line commit, got %d", commits)
	}
	if got := wbSt.Model.CutLines[0].CutKDa; got < 42 {
		t.Fatalf("WB cut-line breached < 5 kDa safety wall: got %v kDa", got)
	}
	if untracked := ttWB.Untracked(); len(untracked) > 0 {
		t.Fatalf("WB membrane untracked reads: %v", untracked)
	}
}

func TestGeoInteractScrubTracksAndThermocyclerDrag(t *testing.T) {
	tok := tokens.LightTokens()

	// 1. RatioPrep ScrubTrack drag updates OveragePct and fires OnChange once on release.
	rpSt := NewRatioPrepBlockState("一抗工作液", "抗体母液", "稀释液", scimath.RatioDilutionInput{
		Mode:              "simple_dilution",
		RatioDenom:        1000,
		VolumePerTargetUL: 100,
		OveragePct:        10,
		TargetCount:       12,
	})
	rpSt.SourceMode = "manual"
	rpCommits := 0
	rpSt.OnChange = func() { rpCommits++ }
	ttRP := ui.NewTesterWith(func() { RenderRatioPrepBlock(tok, rpSt, false) }, 1120, 900, ui.TesterOptions{})
	ttRP.Frame()

	rpRect, ok := ttRP.Find("配制余量")
	if !ok {
		t.Fatalf("expected interactive ScrubTrack '配制余量' in RatioPrep block")
	}
	rpStart := ui.Point{X: rpRect.X + rpRect.W*0.33, Y: rpRect.Y + rpRect.H/2}
	rpEnd := ui.Point{X: rpStart.X + 80, Y: rpStart.Y}
	ttRP.PressButton(rpStart, 0, 1)
	ttRP.MoveTo(ui.Point{X: rpStart.X + 40, Y: rpStart.Y})
	ttRP.MoveTo(rpEnd)
	ttRP.ReleaseButton(rpEnd, 0)
	ttRP.Frame()

	if rpCommits != 1 || rpSt.Input.OveragePct <= 10 {
		t.Fatalf("expected RatioPrep scrub commit raising OveragePct > 10, got commits=%d pct=%v", rpCommits, rpSt.Input.OveragePct)
	}
	if untracked := ttRP.Untracked(); len(untracked) > 0 {
		t.Fatalf("RatioPrep untracked reads: %v", untracked)
	}

	// 2. SerialDilution ScrubTrack drag updates DeadVolumeUL and fires OnChange once on release.
	sdSt := wave2SerialFixture()
	sdCommits := 0
	sdSt.OnChange = func() { sdCommits++ }
	ttSD := ui.NewTesterWith(func() { RenderSerialDilutionBlock(tok, sdSt, false) }, 1120, 900, ui.TesterOptions{})
	ttSD.Frame()

	sdRect, ok := ttSD.Find("稀释余量")
	if !ok {
		t.Fatalf("expected interactive ScrubTrack '稀释余量' in SerialDilution block")
	}
	sdStart := ui.Point{X: sdRect.X + 12, Y: sdRect.Y + sdRect.H/2}
	sdEnd := ui.Point{X: sdStart.X + 120, Y: sdStart.Y}
	ttSD.PressButton(sdStart, 0, 1)
	ttSD.MoveTo(ui.Point{X: sdStart.X + 60, Y: sdStart.Y})
	ttSD.MoveTo(sdEnd)
	ttSD.ReleaseButton(sdEnd, 0)
	ttSD.Frame()

	if sdCommits != 1 || sdSt.DeadVolumeUL <= 0 {
		t.Fatalf("expected SerialDilution scrub commit raising DeadVolumeUL > 0, got commits=%d dead=%v", sdCommits, sdSt.DeadVolumeUL)
	}
	if untracked := ttSD.Untracked(); len(untracked) > 0 {
		t.Fatalf("SerialDilution untracked reads: %v", untracked)
	}

	// 3. Thermocycler AxisHandle drag adjusts annealing temperature within [40, 75] °C.
	tcSt := &ThermocyclerState{
		ID:    "tc-drag",
		Model: asterdoc.DefaultThermocyclerModel("standard_pcr"),
		Rev:   ui.NewSignal(uint64(1)),
	}
	si, pi, found := findAnnealingStep(tcSt.Model)
	if !found {
		t.Fatal("expected annealing step in standard_pcr model")
	}
	startTm := tcSt.Model.Stages[si].Steps[pi].TempC
	tcCommits := 0
	tcSt.OnChange = func() { tcCommits++ }
	ttTC := ui.NewTesterWith(func() { RenderThermocyclerBlock(tok, tcSt, false) }, 1120, 900, ui.TesterOptions{})
	ttTC.Frame()

	tcRect, ok := ttTC.Find(tcSt.Model.Stages[si].Steps[pi].Name)
	if !ok {
		t.Fatalf("expected interactive AxisHandle %q in Thermocycler block", tcSt.Model.Stages[si].Steps[pi].Name)
	}
	tcStart := ui.Point{X: tcRect.X + tcRect.W/2, Y: tcRect.Y + tcRect.H/2}
	// Drag upward to increase annealing temperature.
	tcEnd := ui.Point{X: tcStart.X, Y: tcStart.Y - 24}
	ttTC.PressButton(tcStart, 0, 1)
	ttTC.MoveTo(ui.Point{X: tcStart.X, Y: tcStart.Y - 12})
	ttTC.MoveTo(tcEnd)
	ttTC.ReleaseButton(tcEnd, 0)
	ttTC.Frame()

	gotTm := tcSt.Model.Stages[si].Steps[pi].TempC
	if tcCommits != 1 || gotTm <= startTm || gotTm > 75 {
		t.Fatalf("expected Thermocycler annealing commit in (%v, 75], got commits=%d tm=%v", startTm, tcCommits, gotTm)
	}
	if untracked := ttTC.Untracked(); len(untracked) > 0 {
		t.Fatalf("Thermocycler untracked reads: %v", untracked)
	}
}
