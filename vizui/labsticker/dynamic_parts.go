package labsticker

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// LiquidPalette defines a named BioArt reagent liquid color ramp so scientific fluids
// look like real laboratory solutions rather than flat UI ink.
type LiquidPalette struct {
	Top      style.Color
	Mid      style.Color
	Bottom   style.Color
	Meniscus style.Color
	Stroke   style.Color
}

var (
	// LiquidPBS is a clear ice-blue buffer palette matching BioArt reagent bottles.
	LiquidPBS = LiquidPalette{
		Top:      style.Hex("#BAE6FD"),
		Mid:      style.Hex("#38BDF8"),
		Bottom:   style.Hex("#0284C7"),
		Meniscus: style.Hex("#E0F2FE"),
		Stroke:   style.Hex("#0369A1"),
	}
	// LiquidStockBlue is a concentrated royal-blue stock solution palette.
	LiquidStockBlue = LiquidPalette{
		Top:      style.Hex("#60A5FA"),
		Mid:      style.Hex("#2563EB"),
		Bottom:   style.Hex("#1D4ED8"),
		Meniscus: style.Hex("#93C5FD"),
		Stroke:   style.Hex("#1E40AF"),
	}
	// LiquidDMEM is a phenol-red rose culture media palette.
	LiquidDMEM = LiquidPalette{
		Top:      style.Hex("#FECDD3"),
		Mid:      style.Hex("#FB7185"),
		Bottom:   style.Hex("#E11D48"),
		Meniscus: style.Hex("#FFE4E6"),
		Stroke:   style.Hex("#BE123C"),
	}
	// LiquidAmber is a rich amber LB / broth palette.
	LiquidAmber = LiquidPalette{
		Top:      style.Hex("#FDE68A"),
		Mid:      style.Hex("#F59E0B"),
		Bottom:   style.Hex("#D97706"),
		Meniscus: style.Hex("#FEF3C7"),
		Stroke:   style.Hex("#B45309"),
	}
)

// DynamicLiquidOpts controls live liquid height, optional two-tier stock/solvent banding,
// and BioArt reagent color palette for DrawDynamicVessel.
type DynamicLiquidOpts struct {
	FillFrac     float32       // 0..1 total liquid fill height
	BaseTierFrac float32       // optional 0..FillFrac bottom stock layer
	Palette      LiquidPalette // primary/upper liquid palette
	BasePalette  LiquidPalette // optional lower stock tier palette (defaults to Palette)
}

type dynamicVesselPart struct {
	backSVG  *ui.SVG
	frontSVG *ui.SVG
	clipPath *ui.Path
	yFull    float32 // 500x500 coordinate at 100% fill
	yEmpty   float32 // 500x500 coordinate at 0% fill
	cx       float32
	rx       float32
	ry       float32
}

type dynamicPipetteRig struct {
	plungerSVG  *ui.SVG
	barrelSVG   *ui.SVG
	tipFrontSVG *ui.SVG
	tipClip     *ui.Path
}

var (
	dynInitOnce sync.Once
	dynVessels  map[VesselID]*dynamicVesselPart
	dynPipette  *dynamicPipetteRig
)

func ensureDynamicParts() {
	dynInitOnce.Do(func() {
		dynVessels = map[VesselID]*dynamicVesselPart{
			VesselReagentGL45:    buildGL45DynamicPart(),
			VesselMediaBottle500: buildMedia500DynamicPart(),
			VesselFalcon15:       buildFalcon15DynamicPart(),
			VesselErlenmeyer250:  buildErlenmeyer250DynamicPart(),
		}
		dynPipette = buildPipetteDynamicRig()
	})
}

// SupportedDynamicVessels returns the VesselIDs with layered 4-stage BioArt dynamic support.
func SupportedDynamicVessels() []VesselID {
	return []VesselID{
		VesselFalcon15,
		VesselReagentGL45,
		VesselMediaBottle500,
		VesselErlenmeyer250,
	}
}

// fitSquare500 computes the exact FitContain 500x500 -> DIP rect origin and uniform scale.
func fitSquare500(r ui.Rect) (ox, oy, scale float32) {
	side := r.W
	if r.H < side {
		side = r.H
	}
	if side <= 0 {
		side = 1
	}
	ox = r.X + (r.W-side)*0.5
	oy = r.Y + (r.H-side)*0.5
	scale = side / 500.0
	return ox, oy, scale
}

func drawEllipticalMeniscus(p *ui.Painter, cx, y, rx, ry float32, pal LiquidPalette) {
	m := &ui.Path{}
	m.MoveTo(cx-rx, y).
		QuadTo(cx, y-ry*1.35, cx+rx, y).
		QuadTo(cx, y+ry*1.35, cx-rx, y).
		Close()
	p.FillPath(m, pal.Meniscus.Alpha(0.95))
	p.StrokePath(m, 1.3, style.Hex("#FFFFFF").Alpha(0.68))
}

// DrawDynamicVessel renders a 4-layer BioArt laboratory vessel:
// 1) Back glass shell SVG, 2) Inner ClipPath 60fps native liquid + meniscus,
// 3) Front glass reflection, graduation ticks, and ribbed cap SVG.
func DrawDynamicVessel(p *ui.Painter, r ui.Rect, id VesselID, opts DynamicLiquidOpts) {
	ensureDynamicParts()
	part, ok := dynVessels[id]
	if !ok || part == nil {
		return
	}
	ox, oy, scale := fitSquare500(r)
	sq := ui.Rect{X: ox, Y: oy, W: 500 * scale, H: 500 * scale}

	// 1. Back Glass Shell
	if part.backSVG != nil {
		p.Image(part.backSVG, sq, ui.Contain)
	}

	// 2. Dynamic Liquid Clipped Inside 500x500 Inner Wall Path
	fillFrac := opts.FillFrac
	if fillFrac < 0 {
		fillFrac = 0
	}
	if fillFrac > 1 {
		fillFrac = 1
	}
	if fillFrac > 0.005 && part.clipPath != nil {
		pal := opts.Palette
		if pal.Mid.A == 0 {
			pal = LiquidPBS
		}
		basePal := opts.BasePalette
		if basePal.Mid.A == 0 {
			basePal = pal
		}
		p.Transform(ui.Scaling(scale, scale).Then(ui.Translation(ox, oy)).Around(0, 0), func() {
			p.ClipPath(part.clipPath, func() {
				liqY := part.yEmpty - (part.yEmpty-part.yFull)*fillFrac
				liqH := (part.yEmpty + 24) - liqY
				fullRect := ui.Rect{X: 110, Y: liqY, W: 280, H: liqH}
				p.FillGradient(fullRect, ui.LinearGradient{
					From: pal.Top.Alpha(0.86), To: pal.Bottom.Alpha(0.90), Angle: 90, Oklab: true,
				}, 0)

				// Optional bottom concentrated stock tier
				baseFrac := opts.BaseTierFrac
				if baseFrac > fillFrac {
					baseFrac = fillFrac
				}
				if baseFrac > 0.005 {
					baseY := part.yEmpty - (part.yEmpty-part.yFull)*baseFrac
					baseH := (part.yEmpty + 24) - baseY
					p.FillGradient(ui.Rect{X: 110, Y: baseY, W: 280, H: baseH}, ui.LinearGradient{
						From: basePal.Top.Alpha(0.88), To: basePal.Bottom.Alpha(0.94), Angle: 90, Oklab: true,
					}, 0)
					if baseFrac < fillFrac-0.02 {
						p.Line(120, baseY, 380, baseY, 1.2, basePal.Meniscus.Alpha(0.65))
					}
				}

				drawEllipticalMeniscus(p, part.cx, liqY, part.rx, part.ry, pal)
			})
		})
	}

	// 3. Front Glass Reflections, Ticks & Ribbed Cap
	if part.frontSVG != nil {
		p.Image(part.frontSVG, sq, ui.Contain)
	}
}

// VesselHitTest checks whether pointer coordinate (x, y) lies inside the vessel's
// physical body contour in DIP coordinates.
func VesselHitTest(id VesselID, x, y float32, r ui.Rect) bool {
	ensureDynamicParts()
	part, ok := dynVessels[id]
	if !ok || part == nil || part.clipPath == nil {
		return false
	}
	ox, oy, scale := fitSquare500(r)
	if scale <= 0 {
		return false
	}
	sx := (x - ox) / scale
	sy := (y - oy) / scale
	return part.clipPath.Contains(sx, sy)
}

// DrawDynamicPipette renders the BioArt P100 micropipette with animated plunger travel
// and live liquid column inside the frosted tapered tip.
func DrawDynamicPipette(p *ui.Painter, r ui.Rect, fillFrac float32, pal LiquidPalette) {
	ensureDynamicParts()
	if dynPipette == nil {
		return
	}
	if fillFrac < 0 {
		fillFrac = 0
	}
	if fillFrac > 1 {
		fillFrac = 1
	}
	if pal.Mid.A == 0 {
		pal = LiquidPBS
	}
	ox, oy, scale := fitSquare500(r)
	sq := ui.Rect{X: ox, Y: oy, W: 500 * scale, H: 500 * scale}

	// 1. Movable Blue Plunger (travels upward as fillFrac increases)
	plungerDrop := (1.0 - fillFrac) * 28.0 * scale
	p.Image(dynPipette.plungerSVG, ui.Rect{X: sq.X, Y: sq.Y + plungerDrop, W: sq.W, H: sq.H}, ui.Contain)

	// 2. Ergonomic Handle, Digital Window & Tip Frosted Backing
	p.Image(dynPipette.barrelSVG, sq, ui.Contain)

	// 3. Live Liquid Column Clipped Inside Tapered Tip
	if fillFrac > 0.01 && dynPipette.tipClip != nil {
		p.Transform(ui.Scaling(scale, scale).Then(ui.Translation(ox, oy)).Around(0, 0), func() {
			p.ClipPath(dynPipette.tipClip, func() {
				const tipTop float32 = 324
				const tipBot float32 = 459
				liqY := tipBot - (tipBot-tipTop)*(0.12+0.84*fillFrac)
				p.FillGradient(ui.Rect{X: 225, Y: liqY, W: 50, H: tipBot - liqY + 4}, ui.LinearGradient{
					From: pal.Top.Alpha(0.88), To: pal.Bottom.Alpha(0.94), Angle: 90, Oklab: true,
				}, 0)
				drawEllipticalMeniscus(p, 250, liqY, 18, 2.8, pal)
			})
		})
	}

	// 4. Tip Contour & Specular Highlight
	p.Image(dynPipette.tipFrontSVG, sq, ui.Contain)
}

func mustSVG(src string) *ui.SVG {
	s, err := ui.ParseSVG([]byte(src))
	if err != nil {
		panic(fmt.Sprintf("labsticker dynamic svg parse error: %v", err))
	}
	return s
}

// --- Decomposed BioArt SVG Layers (derived directly from assets/07, 09, 10, 12 & 18) ---

func buildGL45DynamicPart() *dynamicVesselPart {
	const d = `M 281.8,141.2 L 280.9,141.2 C 280.0,141.2 279.3,140.5 279.3,139.6 L 279.3,136.3 C 282.2,135.3 284.0,134.2 284.0,132.9 L 284.0,129.9 C 284.0,126.1 267.9,123.1 248.2,123.1 C 228.5,123.1 212.4,126.1 212.4,129.9 L 212.4,132.9 C 212.4,134.3 214.6,135.6 218.1,136.6 L 218.1,139.7 C 218.1,140.6 217.5,141.2 216.6,141.3 C 195.5,142.7 178.8,160.2 178.8,181.6 L 178.8,355.5 C 178.8,380.7 199.3,401.2 224.5,401.2 L 276.6,401.2 C 301.8,401.2 322.3,380.7 322.3,355.5 L 322.3,181.6 C 322.3,159.3 304.2,141.2 281.8,141.2 Z`
	back := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <defs><linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#E2E8F0"/><stop offset="26%" stop-color="#FFFFFF"/><stop offset="76%" stop-color="#F1F5F9"/><stop offset="100%" stop-color="#CBD5E1"/></linearGradient></defs>
  <path d="` + d + `" fill="url(#g)"/>
</svg>`)
	front := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <defs><linearGradient id="c" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#2563EB"/><stop offset="30%" stop-color="#60A5FA"/><stop offset="75%" stop-color="#2563EB"/><stop offset="100%" stop-color="#1E40AF"/></linearGradient></defs>
  <path d="` + d + `" fill="none" stroke="#475569" stroke-width="2.8" stroke-linejoin="round"/>
  <path d="M 196,172 C 218,179 278,179 302,172" fill="none" stroke="#FFFFFF" stroke-width="3.2" stroke-linecap="round" opacity="0.85"/>
  <path d="M 193,182 L 193,354 C 193,372 203,384 216,389" fill="none" stroke="#FFFFFF" stroke-width="6" stroke-linecap="round" opacity="0.52"/>
  <g stroke="#475569" stroke-width="1.8" stroke-linecap="round" stroke-opacity="0.55">
    <line x1="292" y1="202" x2="310" y2="202"/><line x1="298" y1="242" x2="310" y2="242"/>
    <line x1="292" y1="282" x2="310" y2="282"/><line x1="298" y1="322" x2="310" y2="322"/>
    <line x1="292" y1="362" x2="310" y2="362"/>
  </g>
  <path d="M 212.4,129.9 C 212.4,126.1 228.5,123.1 248.2,123.1 C 267.9,123.1 284.0,126.1 284.0,129.9 L 284.0,133.5 C 284.0,137.3 267.9,140.3 248.2,140.3 C 228.5,140.3 212.4,137.3 212.4,133.5 Z" fill="#60A5FA" stroke="#1E40AF" stroke-width="2.0"/>
  <path d="M 212.4,84.2 C 212.4,80.5 228.5,77.4 248.2,77.4 C 267.9,77.4 284.0,80.5 284.0,84.2 L 284.0,124.1 C 283.2,127.7 267.5,130.6 248.2,130.6 C 228.9,130.6 213.2,127.7 212.4,124.1 Z" fill="url(#c)" stroke="#1E40AF" stroke-width="2.6" stroke-linejoin="round"/>
  <ellipse cx="248.2" cy="84.2" rx="35.8" ry="6.8" fill="#60A5FA" stroke="#1E40AF" stroke-width="1.8"/>
  <g stroke="#1E40AF" stroke-width="1.5" stroke-opacity="0.34" stroke-linecap="round">
    <line x1="220" y1="92" x2="220" y2="122"/><line x1="230" y1="94" x2="230" y2="124"/><line x1="242" y1="95" x2="242" y2="125"/>
    <line x1="254" y1="95" x2="254" y2="125"/><line x1="266" y1="94" x2="266" y2="124"/><line x1="278" y1="92" x2="278" y2="122"/>
  </g>
  <rect x="220" y="92" width="10" height="30" rx="3" fill="#FFFFFF" fill-opacity="0.24"/>
</svg>`)
	return &dynamicVesselPart{
		backSVG: back, frontSVG: front, clipPath: ui.MustParsePath(d),
		yFull: 185, yEmpty: 396, cx: 250.5, rx: 71.5, ry: 7.5,
	}
}

func buildMedia500DynamicPart() *dynamicVesselPart {
	const d = `M 218,136 L 282,136 L 284,152 L 318,176 C 325,181 328,189 328,198 L 328,380 C 328,393 317,402 302,402 L 198,402 C 183,402 172,393 172,380 L 172,198 C 172,189 175,181 182,176 L 216,152 Z`
	back := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <defs><linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#E2E8F0"/><stop offset="22%" stop-color="#FFFFFF"/><stop offset="76%" stop-color="#F1F5F9"/><stop offset="100%" stop-color="#CBD5E1"/></linearGradient></defs>
  <path d="` + d + `" fill="url(#g)"/>
</svg>`)
	front := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <defs><linearGradient id="c" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#2563EB"/><stop offset="28%" stop-color="#60A5FA"/><stop offset="80%" stop-color="#1D4ED8"/><stop offset="100%" stop-color="#1E3A8A"/></linearGradient></defs>
  <line x1="194" y1="184" x2="194" y2="396" stroke="#FFFFFF" stroke-width="2.0" stroke-opacity="0.5"/>
  <line x1="306" y1="184" x2="306" y2="396" stroke="#64748B" stroke-width="1.3" stroke-opacity="0.25"/>
  <g stroke="#475569" stroke-width="1.8" stroke-linecap="round" opacity="0.55">
    <line x1="296" y1="214" x2="314" y2="214"/><line x1="300" y1="274" x2="314" y2="274"/><line x1="296" y1="334" x2="314" y2="334"/><line x1="300" y1="372" x2="314" y2="372"/>
  </g>
  <path d="` + d + `" fill="none" stroke="#475569" stroke-width="2.8" stroke-linejoin="round"/>
  <path d="M 183,194 L 183,378" fill="none" stroke="#FFFFFF" stroke-width="5.5" stroke-linecap="round" opacity="0.62"/>
  <rect x="210" y="128" width="80" height="10" rx="4" fill="#93C5FD" stroke="#1E40AF" stroke-width="2.0"/>
  <path d="M 211,88 C 211,81 289,81 289,88 L 289,126 C 289,130 211,130 211,126 Z" fill="url(#c)" stroke="#1E40AF" stroke-width="2.6" stroke-linejoin="round"/>
  <ellipse cx="250" cy="88" rx="39" ry="6.5" fill="#93C5FD" stroke="#1E40AF" stroke-width="1.8"/>
  <rect x="219" y="94" width="10" height="28" rx="3" fill="#FFFFFF" fill-opacity="0.25"/>
</svg>`)
	return &dynamicVesselPart{
		backSVG: back, frontSVG: front, clipPath: ui.MustParsePath(d),
		yFull: 194, yEmpty: 398, cx: 250, rx: 77, ry: 6.5,
	}
}

func buildFalcon15DynamicPart() *dynamicVesselPart {
	const d = `M 224.2,126 L 275.8,126 L 275.8,356 C 275.8,358.8 275.2,361.4 274.2,363.6 L 256.8,402.4 C 255.7,404.6 254.0,406 252.2,406 L 247.8,406 C 246.0,406 244.3,404.6 243.2,402.4 L 225.8,363.6 C 224.8,361.4 224.2,358.8 224.2,356 Z`
	back := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <defs><linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#E2E8F0"/><stop offset="28%" stop-color="#FFFFFF"/><stop offset="72%" stop-color="#F8FAFC"/><stop offset="100%" stop-color="#CBD5E1"/></linearGradient></defs>
  <path d="` + d + `" fill="url(#g)"/>
</svg>`)
	front := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <defs><linearGradient id="c" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#2563EB"/><stop offset="28%" stop-color="#60A5FA"/><stop offset="75%" stop-color="#2563EB"/><stop offset="100%" stop-color="#1E40AF"/></linearGradient></defs>
  <path d="` + d + `" fill="none" stroke="#475569" stroke-width="2.6" stroke-linejoin="round"/>
  <g stroke="#475569" stroke-width="1.8" stroke-linecap="round" opacity="0.55">
    <line x1="258" y1="165" x2="272" y2="165"/><line x1="263" y1="205" x2="272" y2="205"/>
    <line x1="258" y1="245" x2="272" y2="245"/><line x1="263" y1="285" x2="272" y2="285"/>
    <line x1="258" y1="325" x2="272" y2="325"/>
  </g>
  <path d="M 229,140 L 229,354 L 244,390" fill="none" stroke="#FFFFFF" stroke-width="3.6" stroke-linecap="round" opacity="0.58"/>
  <path d="M 221,94 L 279,94 C 281,94 283,96.2 283,99 L 283,129 L 217,129 L 217,99 C 217,96.2 219,94 221,94 Z" fill="url(#c)" stroke="#1E40AF" stroke-width="2.5" stroke-linejoin="round"/>
  <rect x="220" y="96" width="60" height="6" rx="2.5" fill="#FFFFFF" fill-opacity="0.28"/>
  <rect x="222" y="100" width="10" height="25" rx="2" fill="#FFFFFF" fill-opacity="0.22"/>
</svg>`)
	return &dynamicVesselPart{
		backSVG: back, frontSVG: front, clipPath: ui.MustParsePath(d),
		yFull: 158, yEmpty: 400, cx: 250, rx: 25.5, ry: 4.5,
	}
}

func buildErlenmeyer250DynamicPart() *dynamicVesselPart {
	const d = `M 219.3,98.8 L 221.0,101.2 L 221.0,149.7 C 221.0,153.9 220.4,158.0 219.3,162.0 L 156.5,375.2 C 154.1,383.3 155.1,392.2 159.3,399.6 C 163.2,406.5 169.4,411.9 176.7,414.7 C 182.2,416.9 188.0,418.0 194.0,418.0 L 306.0,418.0 C 311.9,418.0 317.7,416.9 323.2,414.7 C 330.6,411.9 336.8,406.5 340.7,399.6 C 344.8,392.2 345.8,383.3 343.4,375.2 L 280.7,162.0 C 279.5,158.0 278.9,153.9 278.9,149.7 L 278.9,101.3 L 280.6,98.5 L 280.6,96.0 C 280.6,95.0 280.3,94.2 279.7,93.4 C 278.4,92.5 268.2,89.1 250.2,89.1 C 232.8,89.1 222.1,92.5 220.4,93.5 C 219.7,94.3 219.3,95.2 219.3,96.3 Z`
	back := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <path d="` + d + `" fill="#F1F5F9"/>
</svg>`)
	front := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <path d="` + d + `" fill="none" stroke="#475569" stroke-width="2.8" stroke-linejoin="round"/>
  <g stroke="#475569" stroke-width="1.8" stroke-linecap="round" opacity="0.55">
    <line x1="250" y1="245" x2="278" y2="245"/><line x1="261" y1="275" x2="278" y2="275"/><line x1="250" y1="305" x2="278" y2="305"/>
  </g>
  <path d="M 225,112 L 225,154 L 166,368" fill="none" stroke="#FFFFFF" stroke-width="4.2" stroke-linecap="round" opacity="0.60"/>
</svg>`)
	return &dynamicVesselPart{
		backSVG: back, frontSVG: front, clipPath: ui.MustParsePath(d),
		yFull: 230, yEmpty: 412, cx: 250, rx: 84, ry: 6.5,
	}
}

func buildPipetteDynamicRig() *dynamicPipetteRig {
	const tipD = `M 229,310 L 271,310 L 257,454 C 256.5,457 254.5,459 250,459 C 245.5,459 243.5,457 243,454 Z`
	plunger := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <defs><linearGradient id="pa" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#2563EB"/><stop offset="30%" stop-color="#60A5FA"/><stop offset="78%" stop-color="#2563EB"/><stop offset="100%" stop-color="#1E40AF"/></linearGradient></defs>
  <rect x="242" y="54" width="16" height="48" rx="3" fill="#CBD5E1" stroke="#475569" stroke-width="2.2"/>
  <path d="M 226,42 C 226,38 274,38 274,42 L 274,56 C 274,60 226,60 226,56 Z" fill="url(#pa)" stroke="#1E40AF" stroke-width="2.4" stroke-linejoin="round"/>
</svg>`)
	barrel := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <defs>
    <linearGradient id="pb" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#E2E8F0"/><stop offset="28%" stop-color="#FFFFFF"/><stop offset="76%" stop-color="#F1F5F9"/><stop offset="100%" stop-color="#CBD5E1"/></linearGradient>
    <linearGradient id="pc" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#2563EB"/><stop offset="30%" stop-color="#60A5FA"/><stop offset="78%" stop-color="#2563EB"/><stop offset="100%" stop-color="#1E40AF"/></linearGradient>
  </defs>
  <path d="M 218,98 L 288,98 C 304,98 312,106 312,116 C 312,124 303,130 292,130 L 280,130 L 276,226 C 276,232 271,237 265,237 L 235,237 C 229,237 224,232 224,226 L 220,126 C 216,118 214,104 218,98 Z" fill="url(#pb)" stroke="#475569" stroke-width="2.6" stroke-linejoin="round"/>
  <rect x="219" y="96" width="62" height="14" rx="4" fill="url(#pc)" stroke="#1E40AF" stroke-width="2.2"/>
  <rect x="234" y="138" width="32" height="54" rx="5" fill="#0F172A" stroke="#475569" stroke-width="1.8"/>
  <rect x="239" y="146" width="22" height="10" rx="2" fill="#E2E8F0" fill-opacity="0.88"/>
  <rect x="239" y="161" width="22" height="10" rx="2" fill="#E2E8F0" fill-opacity="0.88"/>
  <rect x="239" y="176" width="22" height="10" rx="2" fill="#E2E8F0" fill-opacity="0.88"/>
  <path d="M 232,237 L 268,237 L 264,306 L 236,306 Z" fill="url(#pb)" stroke="#475569" stroke-width="2.4" stroke-linejoin="round"/>
  <rect x="228" y="302" width="44" height="10" rx="3" fill="url(#pc)" stroke="#1E40AF" stroke-width="2.0"/>
  <path d="` + tipD + `" fill="#F8FAFC" fill-opacity="0.72"/>
  <path d="M 232,118 L 234,224" fill="none" stroke="#FFFFFF" stroke-width="4" stroke-linecap="round" opacity="0.65"/>
</svg>`)
	tipFront := mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 500 500">
  <path d="` + tipD + `" fill="none" stroke="#475569" stroke-width="2.2" stroke-linejoin="round"/>
  <path d="M 236,320 L 245,442" fill="none" stroke="#FFFFFF" stroke-width="2.5" stroke-linecap="round" opacity="0.7"/>
</svg>`)
	return &dynamicPipetteRig{
		plungerSVG: plunger, barrelSVG: barrel, tipFrontSVG: tipFront,
		tipClip: ui.MustParsePath(tipD),
	}
}
