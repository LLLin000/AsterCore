package vizui

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// DefaultGestureDragThresholdDIP matches AsterUI/geo/interact.DefaultDragThresholdPx
// so a click (single select / toggle) is cleanly distinguished from a continuous drag.
const DefaultGestureDragThresholdDIP float32 = 3.0

// GestureOwner identifies which layer currently owns the pointer gesture lease (XC-2026-005).
type GestureOwner uint8

const (
	GestureIdle        GestureOwner = iota // No active pointer gesture
	OwnerOuterTextDrag                     // Outer single-buffer Markdown text selection
	OwnerInnerGesture                      // Inner scientific block gesture (brush/marquee/axis/canvas)
)

// String returns a readable name for diagnostics and tests.
func (o GestureOwner) String() string {
	switch o {
	case GestureIdle:
		return "idle"
	case OwnerOuterTextDrag:
		return "outer_text_drag"
	case OwnerInnerGesture:
		return "inner_gesture"
	default:
		return "unknown"
	}
}

// InnerGestureKind classifies the active inner gesture inside an embedded block.
type InnerGestureKind uint8

const (
	InnerGestureMarquee   InnerGestureKind = iota // Plate / cryo box / heatmap marquee select
	InnerGestureGradient                          // Gradient brush arrow (MatrixBrush)
	InnerGestureAxisScrub                         // WB cut line / ratio scrub / PCR temp
	InnerGestureCanvas                            // Quantitative canvas ROI / image pan-zoom
	InnerGestureTableCell                         // GFM table multi-cell select
)

// GestureLease is the exclusive Origin-Wins pointer sovereignty lease (XC-2026-005).
type GestureLease struct {
	Owner     GestureOwner
	BlockID   string
	Kind      InnerGestureKind
	StartX    float32
	StartY    float32
	LastX     float32
	LastY     float32
	Bounds    ui.Rect // optional target bounds for OOB clamping (active when W > 0 && H > 0)
	Engaged   bool    // true once pointer movement >= deadzone DIP
	CancelFn  func()
	ForwardFn func(ev ui.PointerEvent)
}

// GestureArbiter enforces the Origin-Wins Lease protocol (XC-2026-005) between
// outer document text selection and inner embedded scientific block gestures.
type GestureArbiter struct {
	active      *GestureLease
	deadzoneDIP float32
	cancelCount uint64
	lastReason  string
	sig         *ui.Signal[GestureOwner]
}

// NewGestureArbiter creates a GestureArbiter initialized with the canonical 3 DIP deadzone.
func NewGestureArbiter() *GestureArbiter {
	return &GestureArbiter{
		deadzoneDIP: DefaultGestureDragThresholdDIP,
		sig:         ui.NewSignal(GestureIdle),
	}
}

func (a *GestureArbiter) setOwnerSignal(owner GestureOwner) {
	if a != nil && a.sig != nil {
		a.sig.Set(owner)
	}
}

// DeadzoneDIP returns the active drag activation threshold in DIP.
func (a *GestureArbiter) DeadzoneDIP() float32 {
	if a == nil || a.deadzoneDIP <= 0 {
		return DefaultGestureDragThresholdDIP
	}
	return a.deadzoneDIP
}

// SetDeadzoneDIP updates the drag activation threshold (negative values reset to default).
func (a *GestureArbiter) SetDeadzoneDIP(dip float32) {
	if a == nil {
		return
	}
	if dip <= 0 {
		a.deadzoneDIP = DefaultGestureDragThresholdDIP
		return
	}
	a.deadzoneDIP = dip
}

// ActiveOwner returns the current lease holder owner type.
func (a *GestureArbiter) ActiveOwner() GestureOwner {
	if a == nil || a.active == nil {
		return GestureIdle
	}
	return a.active.Owner
}

// ActiveBlockID returns the block ID holding the active inner gesture lease, or "".
func (a *GestureArbiter) ActiveBlockID() string {
	if a == nil || a.active == nil {
		return ""
	}
	return a.active.BlockID
}

// ActiveLease returns a snapshot of the active lease if present.
func (a *GestureArbiter) ActiveLease() (GestureLease, bool) {
	if a == nil || a.active == nil {
		return GestureLease{}, false
	}
	return *a.active, true
}

// IsEngaged reports whether the active lease has moved past the 3 DIP deadzone.
func (a *GestureArbiter) IsEngaged() bool {
	return a != nil && a.active != nil && a.active.Engaged
}

// IsOuterSelectionSuppressed reports whether outer Markdown text selection must yield
// because an inner embedded scientific block currently owns the pointer lease.
func (a *GestureArbiter) IsOuterSelectionSuppressed() bool {
	return a.ActiveOwner() == OwnerInnerGesture
}

// IsInnerMuted reports whether inner block hover/pointer handling must be muted
// because an outer Markdown text drag currently owns the pointer lease.
func (a *GestureArbiter) IsInnerMuted() bool {
	return a.ActiveOwner() == OwnerOuterTextDrag
}

// TryAcquire attempts to claim the single Origin-Wins pointer lease.
// Returns false if the requested owner is GestureIdle or another lease is already active.
func (a *GestureArbiter) TryAcquire(
	owner GestureOwner,
	blockID string,
	kind InnerGestureKind,
	startX, startY float32,
	bounds ui.Rect,
	cancelFn func(),
	forwardFn func(ui.PointerEvent),
) bool {
	if a == nil || owner == GestureIdle {
		return false
	}
	if a.active != nil {
		return false
	}
	a.active = &GestureLease{
		Owner:     owner,
		BlockID:   blockID,
		Kind:      kind,
		StartX:    startX,
		StartY:    startY,
		LastX:     startX,
		LastY:     startY,
		Bounds:    bounds,
		Engaged:   false,
		CancelFn:  cancelFn,
		ForwardFn: forwardFn,
	}
	a.setOwnerSignal(owner)
	return true
}

// TryAcquireOuter claims the pointer lease for outer single-buffer text selection.
func (a *GestureArbiter) TryAcquireOuter(startX, startY float32, cancelFn func()) bool {
	return a.TryAcquire(OwnerOuterTextDrag, "", InnerGestureMarquee, startX, startY, ui.Rect{}, cancelFn, nil)
}

// TryAcquireInner claims the pointer lease for an embedded scientific block gesture.
func (a *GestureArbiter) TryAcquireInner(
	blockID string,
	kind InnerGestureKind,
	startX, startY float32,
	bounds ui.Rect,
	cancelFn func(),
	forwardFn func(ui.PointerEvent),
) bool {
	return a.TryAcquire(OwnerInnerGesture, blockID, kind, startX, startY, bounds, cancelFn, forwardFn)
}

func clampPointerToRect(ev ui.PointerEvent, b ui.Rect) ui.PointerEvent {
	if b.W <= 0 || b.H <= 0 {
		return ev
	}
	if ev.X < b.X {
		ev.X = b.X
	} else if ev.X > b.X+b.W {
		ev.X = b.X + b.W
	}
	if ev.Y < b.Y {
		ev.Y = b.Y
	} else if ev.Y > b.Y+b.H {
		ev.Y = b.Y + b.H
	}
	return ev
}

// UpdateMove updates deadzone engagement and last pointer position for the active lease.
func (a *GestureArbiter) UpdateMove(ev ui.PointerEvent) (engaged bool, handled bool) {
	if a == nil || a.active == nil {
		return false, false
	}
	lease := a.active
	dz := float64(a.DeadzoneDIP())
	if !lease.Engaged {
		dist := math.Hypot(float64(ev.X-lease.StartX), float64(ev.Y-lease.StartY))
		if dist >= dz {
			lease.Engaged = true
		}
	}
	clamped := clampPointerToRect(ev, lease.Bounds)
	lease.LastX = clamped.X
	lease.LastY = clamped.Y
	return lease.Engaged, true
}

// HandleOutOfBoundsMove routes a move event that may have left the active block's bounds,
// clamping its coordinates to lease.Bounds and forwarding it to lease.ForwardFn.
func (a *GestureArbiter) HandleOutOfBoundsMove(ev ui.PointerEvent) (ui.PointerEvent, bool) {
	if a == nil || a.active == nil {
		return ev, false
	}
	lease := a.active
	_, _ = a.UpdateMove(ev)
	clamped := clampPointerToRect(ev, lease.Bounds)
	if lease.ForwardFn != nil {
		lease.ForwardFn(clamped)
	}
	return clamped, true
}

// HandleRelease finalizes the active lease on PointerRelease (including out-of-bounds releases).
// If blockID is non-empty, only releases when owned by that block.
func (a *GestureArbiter) HandleRelease(ev ui.PointerEvent, blockID string) bool {
	if a == nil || a.active == nil {
		return false
	}
	if blockID != "" && a.active.BlockID != blockID {
		return false
	}
	lease := a.active
	a.active = nil
	a.setOwnerSignal(GestureIdle)
	if lease.ForwardFn != nil {
		clamped := clampPointerToRect(ev, lease.Bounds)
		clamped.Kind = ui.PointerRelease
		lease.ForwardFn(clamped)
	}
	return true
}

// Release frees the active lease without invoking ForwardFn.
// If blockID is non-empty, only releases when owned by that block.
func (a *GestureArbiter) Release(blockID string) {
	if a == nil || a.active == nil {
		return
	}
	if blockID != "" && a.active.BlockID != blockID {
		return
	}
	a.active = nil
	a.setOwnerSignal(GestureIdle)
}

// CancelAll atomically aborts any active gesture lease (for PointerCancel, WindowBlur, or Esc).
// The lease is cleared before invoking CancelFn so callbacks observe GestureIdle and cannot recurse.
func (a *GestureArbiter) CancelAll(reason string) bool {
	if a == nil || a.active == nil {
		return false
	}
	cancel := a.active.CancelFn
	a.active = nil
	a.cancelCount++
	a.lastReason = reason
	a.setOwnerSignal(GestureIdle)
	if cancel != nil {
		cancel()
	}
	return true
}

// CancelCount reports how many times CancelAll aborted an active lease.
func (a *GestureArbiter) CancelCount() uint64 {
	if a == nil {
		return 0
	}
	return a.cancelCount
}

// LastCancelReason returns the reason passed to the most recent CancelAll call.
func (a *GestureArbiter) LastCancelReason() string {
	if a == nil {
		return ""
	}
	return a.lastReason
}

// ShouldHandleWheel enforces XC-2026-005 G-XC005-5: bare wheel events pass through
// to document scrolling; only Ctrl/Cmd-modified wheel events zoom embedded canvases.
func (a *GestureArbiter) ShouldHandleWheel(mods ui.Modifiers) bool {
	return mods&(ui.Ctrl|ui.Super) != 0
}

// ShouldDefaultMobileReadOnly enforces XC-2026-005 D-XC005-1:
// on narrow mobile viewports (e.g. 402x874), inline spatial canvas/grid blocks
// default to read-only preview so single-finger scroll passes to the document
// until the user explicitly opens full-screen/expanded edit mode.
func ShouldDefaultMobileReadOnly(mobile, expanded bool) bool {
	return mobile && !expanded
}

// AllowsInlineCanvasDrag reports whether inline canvas/grid pointer capture is allowed.
func (a *GestureArbiter) AllowsInlineCanvasDrag(mobile, expanded bool) bool {
	return !ShouldDefaultMobileReadOnly(mobile, expanded)
}
