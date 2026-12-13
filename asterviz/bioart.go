package asterviz

import "fmt"

// PrecisionMode declares the scientific geometric fidelity of a BioArt scene (AV-01).
type PrecisionMode string

const (
	// PrecisionIllustrative communicates relationships only; omits pseudo-precision graduation ticks.
	PrecisionIllustrative PrecisionMode = "illustrative"
	// PrecisionProportional renders true volumetric ratios (e.g. 65 uL / 15 mL = 0.43%).
	PrecisionProportional PrecisionMode = "proportional"
	// PrecisionCalibrated represents verified vessel geometry and dimensional calibration.
	PrecisionCalibrated PrecisionMode = "calibrated"
)

// Standard BioArt local anchor identifiers shared with uikit/labsticker.
const (
	AnchorMouth     = "mouth"
	AnchorSurface   = "surface"
	AnchorBottom    = "bottom"
	AnchorRightWall = "right_wall"
	AnchorTip       = "tip"
)

// WellAnchor formats a standardized well anchor identifier ("well:<id>").
func WellAnchor(id string) string {
	return "well:" + id
}

// Color is a UI-framework-independent straight-alpha RGBA color.
type Color struct {
	R, G, B, A uint8
}

// Alpha returns a copy of c with alpha scaled by f in [0, 1].
func (c Color) Alpha(f float32) Color {
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return Color{
		R: c.R,
		G: c.G,
		B: c.B,
		A: uint8(float32(c.A) * f),
	}
}

// ReagentPalette defines a low-saturation Scientific Editorial color ramp.
type ReagentPalette struct {
	Name     string
	Top      Color
	Mid      Color
	Bottom   Color
	Meniscus Color
	Stroke   Color
}

// Editorial steel-blue palette (#477EA8 family) designed to stay legible in both
// light and dark paper modes without colliding with semantic group colors.
var (
	EditorialSteelBlue  = Color{R: 0x47, G: 0x7E, B: 0xA8, A: 0xFF} // #477EA8
	EditorialSteelLight = Color{R: 0x8F, G: 0xB8, B: 0xD6, A: 0xFF} // #8FB8D6
	EditorialSteelMist  = Color{R: 0xD4, G: 0xE4, B: 0xF0, A: 0xFF} // #D4E4F0
	EditorialSteelDeep  = Color{R: 0x2F, G: 0x5B, B: 0x7E, A: 0xFF} // #2F5B7E
	EditorialGlassTint  = Color{R: 0x5E, G: 0x8C, B: 0xAE, A: 0xFF} // #5E8CAE
	EditorialSlateInk   = Color{R: 0x33, G: 0x41, B: 0x55, A: 0xFF} // #334155
	EditorialWarmAmber  = Color{R: 0xB4, G: 0x8A, B: 0x5A, A: 0xFF} // #B48A5A

	EditorialPalettePBS = ReagentPalette{
		Name:     "PBS",
		Top:      EditorialSteelMist,
		Mid:      EditorialSteelLight,
		Bottom:   EditorialSteelBlue,
		Meniscus: Color{R: 0xE6, G: 0xF0, B: 0xF7, A: 0xFF},
		Stroke:   EditorialSteelDeep,
	}

	EditorialPaletteStock = ReagentPalette{
		Name:     "Stock",
		Top:      EditorialSteelLight,
		Mid:      EditorialSteelBlue,
		Bottom:   EditorialSteelDeep,
		Meniscus: EditorialSteelMist,
		Stroke:   Color{R: 0x23, G: 0x44, B: 0x60, A: 0xFF},
	}

	EditorialPaletteAmber = ReagentPalette{
		Name:     "Buffer",
		Top:      Color{R: 0xEC, G: 0xDF, B: 0xCC, A: 0xFF},
		Mid:      Color{R: 0xC9, G: 0xA8, B: 0x7C, A: 0xFF},
		Bottom:   EditorialWarmAmber,
		Meniscus: Color{R: 0xF5, G: 0xEE, B: 0xE2, A: 0xFF},
		Stroke:   Color{R: 0x8C, G: 0x68, B: 0x3E, A: 0xFF},
	}
)

// ComputeFillFraction returns the clamped volumetric fill fraction [0, 1] and a
// formatted percentage label. Under Proportional/Calibrated precision, micro-volumes
// such as 65 uL in 15 mL (0.43%) are never inflated to look half-full.
func ComputeFillFraction(volumeUL, capacityUL float64, mode PrecisionMode) (frac float64, pctLabel string) {
	if capacityUL <= 0 || volumeUL <= 0 {
		return 0, "0.0%"
	}
	raw := volumeUL / capacityUL
	if raw < 0 {
		raw = 0
	}
	if raw > 1 {
		raw = 1
	}
	if mode == PrecisionIllustrative {
		// Illustrative mode still avoids gross distortion, but may clamp floor for visibility.
		if raw > 0 && raw < 0.08 {
			raw = 0.08
		}
		return raw, fmt.Sprintf("%.2f%%", (volumeUL/capacityUL)*100.0)
	}
	return raw, fmt.Sprintf("%.2f%%", (volumeUL/capacityUL)*100.0)
}

// ShouldShowTickMarks reports whether graduation ticks should be rendered.
// Illustrative scenes omit pseudo-precision ticks.
func ShouldShowTickMarks(mode PrecisionMode) bool {
	return mode == PrecisionProportional || mode == PrecisionCalibrated
}
