package vizui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGestureArbiter_OriginWinsLease(t *testing.T) {
	arb := NewGestureArbiter()
	if arb.ActiveOwner() != GestureIdle {
		t.Fatalf("expected initial GestureIdle, got %v", arb.ActiveOwner())
	}
	if arb.IsOuterSelectionSuppressed() || arb.IsInnerMuted() {
		t.Fatalf("expected neither outer nor inner suppressed when idle")
	}
	if arb.TryAcquire(GestureIdle, "", InnerGestureMarquee, 0, 0, ui.Rect{}, nil, nil) {
		t.Fatalf("must reject acquiring GestureIdle lease")
	}

	// Inner acquires first -> outer MUST be suppressed and denied lease.
	if !arb.TryAcquireInner("plate-1", InnerGestureMarquee, 10, 10, ui.Rect{X: 0, Y: 0, W: 100, H: 100}, nil, nil) {
		t.Fatalf("expected inner acquire to succeed")
	}
	if !arb.IsOuterSelectionSuppressed() {
		t.Fatalf("expected IsOuterSelectionSuppressed=true during inner gesture")
	}
	if arb.IsInnerMuted() {
		t.Fatalf("inner must not be muted by itself")
	}
	if arb.TryAcquireOuter(5, 5, nil) {
		t.Fatalf("outer acquire must fail while inner owns lease")
	}
	if arb.TryAcquireInner("plate-2", InnerGestureAxisScrub, 20, 20, ui.Rect{}, nil, nil) {
		t.Fatalf("competing inner block acquire must fail while plate-1 owns lease")
	}
	if arb.ActiveBlockID() != "plate-1" {
		t.Fatalf("expected active block plate-1, got %q", arb.ActiveBlockID())
	}

	// Wrong block ID release must NOT drop plate-1's lease.
	arb.Release("plate-2")
	if arb.ActiveOwner() != OwnerInnerGesture {
		t.Fatalf("wrong block release must not clear active lease")
	}
	arb.Release("plate-1")
	if arb.ActiveOwner() != GestureIdle {
		t.Fatalf("expected GestureIdle after matching Release")
	}

	// Outer acquires first -> inner MUST be muted and denied lease.
	if !arb.TryAcquireOuter(0, 0, nil) {
		t.Fatalf("expected outer acquire to succeed")
	}
	if !arb.IsInnerMuted() {
		t.Fatalf("expected IsInnerMuted=true during outer text drag")
	}
	if arb.IsOuterSelectionSuppressed() {
		t.Fatalf("outer must not suppress itself")
	}
	if arb.TryAcquireInner("plate-1", InnerGestureMarquee, 10, 10, ui.Rect{}, nil, nil) {
		t.Fatalf("inner acquire must fail while outer text drag owns lease")
	}
	arb.Release("")
	if arb.ActiveOwner() != GestureIdle {
		t.Fatalf("expected GestureIdle after outer release")
	}
}

func TestGestureArbiter_Deadzone3DIP(t *testing.T) {
	arb := NewGestureArbiter()
	if arb.DeadzoneDIP() != DefaultGestureDragThresholdDIP || arb.DeadzoneDIP() != 3.0 {
		t.Fatalf("expected 3.0 DIP deadzone, got %v", arb.DeadzoneDIP())
	}
	arb.TryAcquireInner("plate-1", InnerGestureGradient, 100, 100, ui.Rect{}, nil, nil)

	engaged, handled := arb.UpdateMove(ui.PointerEvent{Kind: ui.PointerMove, X: 102, Y: 101}) // hypot=sqrt(5)<3
	if !handled || engaged {
		t.Fatalf("expected move < 3 DIP not to engage drag (handled=%v engaged=%v)", handled, engaged)
	}
	engaged, handled = arb.UpdateMove(ui.PointerEvent{Kind: ui.PointerMove, X: 103, Y: 100}) // hypot=3.0
	if !handled || !engaged {
		t.Fatalf("expected move == 3 DIP to engage drag (handled=%v engaged=%v)", handled, engaged)
	}
	if !arb.IsEngaged() {
		t.Fatalf("expected IsEngaged()=true once deadzone crossed")
	}
}

func TestGestureArbiter_OutOfBoundsMoveAndRelease(t *testing.T) {
	arb := NewGestureArbiter()
	var forwarded []ui.PointerEvent
	bounds := ui.Rect{X: 20, Y: 30, W: 200, H: 100}

	arb.TryAcquireInner("plate-1", InnerGestureMarquee, 50, 60, bounds, nil, func(ev ui.PointerEvent) {
		forwarded = append(forwarded, ev)
	})

	clamped, handled := arb.HandleOutOfBoundsMove(ui.PointerEvent{Kind: ui.PointerMove, X: 350, Y: -40})
	if !handled {
		t.Fatalf("expected OOB move to be handled")
	}
	if clamped.X != 220 || clamped.Y != 30 {
		t.Fatalf("expected clamped (220,30), got (%v,%v)", clamped.X, clamped.Y)
	}
	if !arb.IsEngaged() {
		t.Fatalf("expected OOB move to engage drag")
	}

	if !arb.HandleRelease(ui.PointerEvent{Kind: ui.PointerRelease, X: -100, Y: 500}, "plate-1") {
		t.Fatalf("expected OOB release to succeed")
	}
	if arb.ActiveOwner() != GestureIdle {
		t.Fatalf("expected GestureIdle after OOB release")
	}
	if len(forwarded) != 2 {
		t.Fatalf("expected 2 forwarded events (move + release), got %d", len(forwarded))
	}
	last := forwarded[1]
	if last.Kind != ui.PointerRelease || last.X != 20 || last.Y != 130 {
		t.Fatalf("unexpected clamped release event: %+v", last)
	}
}

func TestGestureArbiter_CancelAllReentrancySafe(t *testing.T) {
	arb := NewGestureArbiter()
	cancelled := 0
	var ownerDuringCancel GestureOwner
	arb.TryAcquireInner("plate-1", InnerGestureAxisScrub, 10, 10, ui.Rect{}, func() {
		cancelled++
		ownerDuringCancel = arb.ActiveOwner()
		// Safe re-entrant CancelAll must be a no-op.
		if arb.CancelAll("nested") {
			t.Errorf("nested CancelAll should return false once lease is cleared")
		}
	}, nil)

	if !arb.CancelAll("esc") {
		t.Fatalf("expected CancelAll to abort active lease")
	}
	if cancelled != 1 || ownerDuringCancel != GestureIdle {
		t.Fatalf("expected cancel called once with GestureIdle, got count=%d owner=%v", cancelled, ownerDuringCancel)
	}
	if arb.CancelCount() != 1 || arb.LastCancelReason() != "esc" {
		t.Fatalf("unexpected cancel telemetry: count=%d reason=%q", arb.CancelCount(), arb.LastCancelReason())
	}
	if arb.CancelAll("window_blur") {
		t.Fatalf("CancelAll when idle must return false")
	}
}

func TestGestureArbiter_WheelModifierIsolation(t *testing.T) {
	arb := NewGestureArbiter()
	if arb.ShouldHandleWheel(0) {
		t.Fatalf("bare wheel must pass through to document scroll")
	}
	if arb.ShouldHandleWheel(ui.Shift) {
		t.Fatalf("Shift-only wheel must not hijack zoom")
	}
	if !arb.ShouldHandleWheel(ui.Ctrl) {
		t.Fatalf("Ctrl+wheel should zoom canvas")
	}
	if !arb.ShouldHandleWheel(ui.Super) {
		t.Fatalf("Cmd/Super+wheel should zoom canvas")
	}
}
