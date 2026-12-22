package labsticker

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDynamicPartsParseAndHitTest(t *testing.T) {
	ensureDynamicParts()
	if dynPipette == nil || dynPipette.plungerSVG == nil || dynPipette.barrelSVG == nil || dynPipette.tipFrontSVG == nil || dynPipette.tipClip == nil {
		t.Fatalf("expected non-nil dynamic pipette rig")
	}

	r := ui.Rect{X: 0, Y: 0, W: 200, H: 200}
	for _, id := range SupportedDynamicVessels() {
		part, ok := dynVessels[id]
		if !ok || part == nil || part.backSVG == nil || part.frontSVG == nil || part.clipPath == nil {
			t.Fatalf("vessel %q missing layered dynamic parts", id)
		}
		if !VesselHitTest(id, 100, 120, r) {
			t.Fatalf("vessel %q expected center (100,120) inside hit mask", id)
		}
		if VesselHitTest(id, 8, 8, r) {
			t.Fatalf("vessel %q expected outer corner (8,8) outside hit mask", id)
		}
	}
}
