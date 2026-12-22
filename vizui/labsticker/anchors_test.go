package labsticker

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestVesselAnchorsAllStandardAndTransform(t *testing.T) {
	r := ui.Rect{X: 40, Y: 20, W: 200, H: 200}

	for _, id := range SupportedDynamicVessels() {
		for _, name := range []string{AnchorMouth, AnchorSurface, AnchorBottom, AnchorRightWall} {
			pt, ok := VesselAnchor(r, id, name, 0.5)
			if !ok || !pt.Valid {
				t.Fatalf("vessel %q missing anchor %q", id, name)
			}
			if pt.X < r.X || pt.X > r.X+r.W || pt.Y < r.Y || pt.Y > r.Y+r.H {
				t.Fatalf("vessel %q anchor %q out of rect %+v: got (%.1f, %.1f)", id, name, r, pt.X, pt.Y)
			}
		}

		// Surface must move upward (smaller Y) as fillFrac increases.
		low, okLow := VesselAnchor(r, id, AnchorSurface, 0.1)
		high, okHigh := VesselAnchor(r, id, AnchorSurface, 0.9)
		if !okLow || !okHigh {
			t.Fatalf("vessel %q surface anchor failed", id)
		}
		if high.Y >= low.Y {
			t.Fatalf("vessel %q expected high fill surface Y (%.1f) < low fill surface Y (%.1f)", id, high.Y, low.Y)
		}
	}

	// Falcon15 has a conical tip; GL45 does not.
	if tip, ok := VesselAnchor(r, VesselFalcon15, AnchorTip, 0.5); !ok || !tip.Valid {
		t.Fatalf("expected VesselFalcon15 to support AnchorTip")
	}
	if _, ok := VesselAnchor(r, VesselReagentGL45, AnchorTip, 0.5); ok {
		t.Fatalf("expected VesselReagentGL45 not to report AnchorTip")
	}
}

func TestPipetteAndWellAnchors(t *testing.T) {
	r := ui.Rect{X: 0, Y: 0, W: 500, H: 500}

	tip, ok := PipetteAnchor(r, AnchorTip, 0.65)
	if !ok || math.Abs(float64(tip.Y-459)) > 1e-3 {
		t.Fatalf("expected pipette tip at Y=459 in 500x500, got %+v (ok=%v)", tip, ok)
	}
	mouthEmpty, _ := PipetteAnchor(r, AnchorMouth, 0.0)
	mouthFull, _ := PipetteAnchor(r, AnchorMouth, 1.0)
	if mouthFull.Y >= mouthEmpty.Y {
		t.Fatalf("expected plunger mouth to rise when full: full=%.1f empty=%.1f", mouthFull.Y, mouthEmpty.Y)
	}

	wA1, ok := VesselAnchor(r, VesselBoxPCR96, WellAnchor("A1"), 0)
	wH12, ok2 := VesselAnchor(r, VesselBoxPCR96, WellAnchor("H12"), 0)
	if !ok || !ok2 {
		t.Fatalf("expected 96-well anchors A1 and H12 to resolve")
	}
	if wH12.X <= wA1.X || wH12.Y <= wA1.Y {
		t.Fatalf("expected H12 (%.1f,%.1f) down-right of A1 (%.1f,%.1f)", wH12.X, wH12.Y, wA1.X, wA1.Y)
	}
	if _, bad := VesselAnchor(r, VesselBoxPCR96, WellAnchor("Z99"), 0); bad {
		t.Fatalf("expected out-of-range well:Z99 to fail")
	}
}
