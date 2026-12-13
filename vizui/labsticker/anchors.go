package labsticker

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Standard BioArt local anchor identifiers (AV-01).
const (
	AnchorMouth     = "mouth"
	AnchorSurface   = "surface"
	AnchorBottom    = "bottom"
	AnchorRightWall = "right_wall"
	AnchorTip       = "tip"
)

// WellAnchor formats a standardized well anchor identifier ("well:<id>").
func WellAnchor(id string) string {
	return "well:" + strings.TrimSpace(id)
}

// ParseWellAnchor parses a "well:<id>" anchor (e.g., "well:A1" .. "well:H12")
// into 0-based row and column indices.
func ParseWellAnchor(name string) (row, col int, ok bool) {
	if !strings.HasPrefix(name, "well:") {
		return 0, 0, false
	}
	id := strings.TrimSpace(strings.TrimPrefix(name, "well:"))
	if len(id) < 2 {
		return 0, 0, false
	}
	rCh := id[0]
	if rCh >= 'a' && rCh <= 'z' {
		rCh = rCh - 'a' + 'A'
	}
	if rCh < 'A' || rCh > 'P' {
		return 0, 0, false
	}
	cNum, err := strconv.Atoi(id[1:])
	if err != nil || cNum < 1 || cNum > 24 {
		return 0, 0, false
	}
	return int(rCh - 'A'), cNum - 1, true
}

// AnchorPoint represents a resolved anchor in both 500x500 local BioArt coordinates
// and viewport DIP coordinates transformed identically to DrawDynamicVessel / VesselHitTest.
type AnchorPoint struct {
	Name   string
	X, Y   float32
	LocalX float32
	LocalY float32
	Valid  bool
}

// LocalToViewport transforms a 500x500 local BioArt coordinate into viewport DIP coordinates
// using the exact same FitContain transform as DrawDynamicVessel and VesselHitTest.
func LocalToViewport(r ui.Rect, lx, ly float32) (vx, vy float32) {
	ox, oy, scale := fitSquare500(r)
	return ox + lx*scale, oy + ly*scale
}

type vesselAnchorProfile struct {
	mouthX, mouthY       float32
	bottomX, bottomY     float32
	rightWallX, rightY   float32
	hasTip               bool
	tipX, tipY           float32
}

var dynamicVesselProfiles = map[VesselID]vesselAnchorProfile{
	VesselReagentGL45: {
		mouthX: 248.2, mouthY: 123.1,
		bottomX: 250.5, bottomY: 401.2,
		rightWallX: 322.3, rightY: 280.0,
	},
	VesselMediaBottle500: {
		mouthX: 250.0, mouthY: 136.0,
		bottomX: 250.0, bottomY: 402.0,
		rightWallX: 328.0, rightY: 290.0,
	},
	VesselFalcon15: {
		mouthX: 250.0, mouthY: 126.0,
		bottomX: 250.0, bottomY: 406.0,
		rightWallX: 275.8, rightY: 260.0,
		hasTip: true, tipX: 250.0, tipY: 406.0,
	},
	VesselErlenmeyer250: {
		mouthX: 250.0, mouthY: 96.0,
		bottomX: 250.0, bottomY: 418.0,
		rightWallX: 312.0, rightY: 270.0,
	},
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// VesselAnchor resolves a standard BioArt local anchor (mouth, surface, bottom,
// right_wall, tip, or well:<id>) for vessel id rendered into r at fillFrac (0..1).
func VesselAnchor(r ui.Rect, id VesselID, name string, fillFrac float32) (AnchorPoint, bool) {
	ensureDynamicParts()
	fillFrac = clamp01(fillFrac)

	// Handle plate/box well:<id> anchors.
	if row, col, isWell := ParseWellAnchor(name); isWell {
		rows, cols := boxGridDims(id)
		if rows > 0 && cols > 0 && row < rows && col < cols {
			const x0, y0, w, h float32 = 85, 130, 330, 240
			lx := x0 + (float32(col)+0.5)*(w/float32(cols))
			ly := y0 + (float32(row)+0.5)*(h/float32(rows))
			vx, vy := LocalToViewport(r, lx, ly)
			return AnchorPoint{Name: name, X: vx, Y: vy, LocalX: lx, LocalY: ly, Valid: true}, true
		}
		return AnchorPoint{}, false
	}

	part, ok := dynVessels[id]
	prof, pOK := dynamicVesselProfiles[id]
	if !ok || !pOK || part == nil {
		return AnchorPoint{}, false
	}

	var lx, ly float32
	switch name {
	case AnchorMouth:
		lx, ly = prof.mouthX, prof.mouthY
	case AnchorSurface:
		lx = part.cx
		ly = part.yEmpty - (part.yEmpty-part.yFull)*fillFrac
	case AnchorBottom:
		lx, ly = prof.bottomX, prof.bottomY
	case AnchorRightWall:
		lx, ly = prof.rightWallX, prof.rightY
	case AnchorTip:
		if !prof.hasTip {
			return AnchorPoint{}, false
		}
		lx, ly = prof.tipX, prof.tipY
	default:
		return AnchorPoint{}, false
	}

	vx, vy := LocalToViewport(r, lx, ly)
	return AnchorPoint{
		Name:   name,
		X:      vx,
		Y:      vy,
		LocalX: lx,
		LocalY: ly,
		Valid:  true,
	}, true
}

func boxGridDims(id VesselID) (rows, cols int) {
	switch id {
	case VesselBoxPCR96:
		return 8, 12
	case VesselBoxCryo9x9:
		return 9, 9
	case VesselBoxEP50:
		return 5, 10
	case VesselBoxFalcon15:
		return 4, 6
	case VesselBoxFalcon50:
		return 3, 4
	default:
		return 0, 0
	}
}

// PipetteAnchor resolves a standard BioArt local anchor (mouth, surface, bottom,
// right_wall, tip) for the dynamic P100 micropipette rendered into r at fillFrac (0..1).
func PipetteAnchor(r ui.Rect, name string, fillFrac float32) (AnchorPoint, bool) {
	ensureDynamicParts()
	fillFrac = clamp01(fillFrac)

	const (
		tipTop float32 = 324
		tipBot float32 = 459
	)
	var lx, ly float32
	switch name {
	case AnchorMouth:
		plungerDrop := (1.0 - fillFrac) * 28.0
		lx, ly = 250.0, 42.0+plungerDrop
	case AnchorSurface:
		lx = 250.0
		ly = tipBot - (tipBot-tipTop)*(0.12+0.84*fillFrac)
	case AnchorBottom, AnchorTip:
		lx, ly = 250.0, tipBot
	case AnchorRightWall:
		lx, ly = 276.0, 180.0
	default:
		return AnchorPoint{}, false
	}

	vx, vy := LocalToViewport(r, lx, ly)
	return AnchorPoint{
		Name:   name,
		X:      vx,
		Y:      vy,
		LocalX: lx,
		LocalY: ly,
		Valid:  true,
	}, true
}
