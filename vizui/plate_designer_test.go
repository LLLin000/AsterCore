package vizui

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestPlateDesigner_EdgePBSNotCountedAsBlank(t *testing.T) {
	groups := []ExperimentalGroupSpec{
		{ID: "ctrl", Name: "对照组", Role: "vehicle", BioN: 1, TechReplicates: 3},
	}
	st := NewPlateDesignerState("plate-pbs", "", 96, groups)

	// 3 treatment/vehicle wells
	st.SelectWell("B2", false)
	st.SelectWell("B3", true)
	st.SelectWell("B4", true)
	st.AssignSelectedToGroup(ExperimentalGroupSpec{ID: "ctrl", Name: "对照组", Role: "vehicle"})

	// 2 optical blank wells
	st.SelectWell("C2", false)
	st.SelectWell("C3", true)
	st.AssignSelectedToGroup(ExperimentalGroupSpec{ID: "blank", Name: "空白对照", Role: "blank"})

	// 36 outer moat edge_pbs wells (must NEVER count as blank or seeded)
	st.Selected = map[string]bool{}
	for c := 0; c < st.Cols; c++ {
		st.Selected["A"+itoa(c+1)] = true
		st.Selected["H"+itoa(c+1)] = true
	}
	for r := 1; r < st.Rows-1; r++ {
		st.Selected[string(rune('A'+r))+"1"] = true
		st.Selected[string(rune('A'+r))+"12"] = true
	}
	st.AssignSelectedToGroup(ExperimentalGroupSpec{ID: "edge_pbs", Name: "外圈 PBS", Role: "edge_pbs"})
	st.Selected = map[string]bool{}

	detailed := st.WellDetailedCounts()
	if detailed.Seeded != 3 || detailed.Blank != 2 || detailed.EdgePBS != 36 || detailed.Occupied != 41 {
		t.Fatalf("unexpected WellDetailedCounts: %+v (want seeded=3 blank=2 edgePBS=36 occupied=41)", detailed)
	}
	seeded, blank, pinned, total := st.WellCounts()
	if seeded != 3 || blank != 2 || pinned != 0 || total != 41 {
		t.Fatalf("WellCounts leaked edge_pbs into blank/seeded: seeded=%d blank=%d pinned=%d total=%d", seeded, blank, pinned, total)
	}

	// Verify rendered top stats display all three independently.
	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		RenderPlateDesigner(tok, st, false)
	}, 900, 500, ui.TesterOptions{})
	tt.Frame()
	if !tt.HasText("含样本 3 · 空白对照 2 · 外圈 PBS 36 · 41/96 已用") {
		t.Fatalf("top stats did not separate sample/blank/edge_pbs; texts=%v", tt.Texts())
	}
}

func TestPlateDesigner_OutOfBoundsAndPointerCancelDragCleanup(t *testing.T) {
	st := NewPlateDesignerState("plate-drag", "", 96, []ExperimentalGroupSpec{
		{ID: "treat", Name: "给药组", Role: "treatment"},
	})
	gridRect := ui.Rect{X: 0, Y: 0, W: 480, H: 236}
	cellW := (gridRect.W - platePadL - platePadR) / float32(st.Cols)
	cellH := (gridRect.H - platePadT - platePadB) / float32(st.Rows)
	wellCenter := func(row, col int) (float32, float32) {
		return gridRect.X + platePadL + (float32(col)+0.5)*cellW,
			gridRect.Y + platePadT + (float32(row)+0.5)*cellH
	}

	// Start with A1 selected.
	st.SelectWell("A1", false)

	// Case 1: Press B2, drag out-of-bounds (+80px right/bottom), release out-of-bounds.
	bx, by := wellCenter(1, 1) // B2
	st.HandlePointerEvent(ui.PointerEvent{Kind: ui.PointerPress, Button: 0, X: bx, Y: by}, gridRect)
	if !st.IsDragActive() || !st.EnsureArbiter().IsOuterSelectionSuppressed() {
		t.Fatalf("expected active drag and suppressed outer selection after press")
	}
	// Outer drag must be denied while plate owns lease.
	if st.EnsureArbiter().TryAcquireOuter(0, 0, nil) {
		t.Fatalf("outer drag must not steal active plate lease")
	}
	st.HandlePointerEvent(ui.PointerEvent{Kind: ui.PointerMove, X: gridRect.W + 80, Y: gridRect.H + 80}, gridRect)
	if !st.Selected["H12"] {
		t.Fatalf("expected OOB drag to clamp to H12; selected=%v", st.SelectedSorted())
	}
	// Release outside grid (even with zero rect simulating unmounted/outside layout).
	st.HandlePointerEvent(ui.PointerEvent{Kind: ui.PointerRelease, X: gridRect.W + 80, Y: gridRect.H + 80}, ui.Rect{})
	if st.IsDragActive() {
		t.Fatalf("dragActive stuck true after OOB PointerRelease")
	}
	if st.EnsureArbiter().ActiveOwner() != GestureIdle {
		t.Fatalf("arbiter lease stuck after OOB PointerRelease: %v", st.EnsureArbiter().ActiveOwner())
	}

	// Case 2: PointerCancel mid-drag must restore pre-drag selection and clear dragActive.
	st.SelectWell("A1", false)
	st.HandlePointerEvent(ui.PointerEvent{Kind: ui.PointerPress, Button: 0, X: bx, Y: by}, gridRect)
	cx, cy := wellCenter(3, 4) // D5
	st.HandlePointerEvent(ui.PointerEvent{Kind: ui.PointerMove, X: cx, Y: cy}, gridRect)
	if !st.Selected["D5"] {
		t.Fatalf("expected D5 selected during drag")
	}
	st.HandlePointerEvent(ui.PointerEvent{Kind: ui.PointerCancel}, ui.Rect{})
	if st.IsDragActive() || st.EnsureArbiter().ActiveOwner() != GestureIdle {
		t.Fatalf("dragActive/arbiter not cleared on PointerCancel")
	}
	sel := st.SelectedSorted()
	if len(sel) != 1 || sel[0] != "A1" {
		t.Fatalf("expected PointerCancel to restore pre-drag selection [A1], got %v", sel)
	}

	// Case 3: Arbiter CancelAll (Esc / WindowBlur) atomically cancels plate drag.
	st.HandlePointerEvent(ui.PointerEvent{Kind: ui.PointerPress, Button: 0, X: bx, Y: by}, gridRect)
	if !st.IsDragActive() {
		t.Fatalf("expected dragActive before Esc CancelAll")
	}
	if !st.EnsureArbiter().CancelAll("esc") {
		t.Fatalf("expected CancelAll to abort active plate drag")
	}
	if st.IsDragActive() {
		t.Fatalf("dragActive must be false after Esc CancelAll")
	}

	// Case 4: Outer text drag mutes inner plate press/hover.
	if !st.EnsureArbiter().TryAcquireOuter(0, 0, nil) {
		t.Fatalf("expected outer acquire to succeed when idle")
	}
	st.HoveredWell = ""
	st.HandlePointerEvent(ui.PointerEvent{Kind: ui.PointerMove, X: bx, Y: by}, gridRect)
	if st.HoveredWell != "" {
		t.Fatalf("expected plate hover muted during outer text drag, got %q", st.HoveredWell)
	}
	st.HandlePointerEvent(ui.PointerEvent{Kind: ui.PointerPress, Button: 0, X: bx, Y: by}, gridRect)
	if st.IsDragActive() {
		t.Fatalf("plate must not start inner drag during outer text drag")
	}
	st.EnsureArbiter().Release("")
}

func TestPlateDesigner_LocalizedChineseLabels(t *testing.T) {
	st := NewPlateDesignerState("plate-zh", "", 96, []ExperimentalGroupSpec{
		{ID: "treat", Name: "给药组", Role: "treatment"},
	})
	if st.Title != "96 孔板" {
		t.Fatalf("expected localized default title '96 孔板', got %q", st.Title)
	}
	if st6 := NewPlateDesignerState("plate-6", "", 6, nil); st6.Rows != 2 || st6.Cols != 3 || st6.Title != "6 孔板" {
		t.Fatalf("unexpected 6-well plate init: rows=%d cols=%d title=%q", st6.Rows, st6.Cols, st6.Title)
	}
	if st384 := NewPlateDesignerState("plate-384", "", 384, nil); st384.Rows != 16 || st384.Cols != 24 || st384.Title != "384 孔板" {
		t.Fatalf("unexpected 384-well plate init: rows=%d cols=%d title=%q", st384.Rows, st384.Cols, st384.Title)
	}

	st.Wells["B2"] = asterdoc.PlateWellState{Well: "B2", GroupID: "treat", Role: "treatment"}
	st.Selected = map[string]bool{"B2": true}
	st.HoveredWell = "B2"

	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		RenderPlateDesigner(tok, st, false)
	}, 900, 500, ui.TesterOptions{})
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	for _, banned := range []string{"96-well plate", "(treatment)", "(vehicle)", "Blank"} {
		if strings.Contains(joined, banned) {
			t.Fatalf("raw English label %q leaked into UI:\n%s", banned, joined)
		}
	}
	for _, want := range []string{"96 孔板", "空白对照", "外圈 PBS", "当前孔位 B2 · 给药组（实验样本）"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected localized label %q missing from UI:\n%s", want, joined)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
