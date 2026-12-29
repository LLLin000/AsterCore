package mermaid

import "strings"

// RGBA represents a pre-parsed 8-bit sRGBA color for zero-allocation GPU rendering.
type RGBA struct {
	R, G, B, A uint8
}

// Palette defines Craft-grade beautiful-mermaid × AsterLab 90/10 porcelain theme colors.
// Every SceneGraph references ColorRole slots, so switching Palette costs 0ms layout work.
type Palette struct {
	Name   string
	IsDark bool

	Surface      string
	Canvas       string
	SubgraphFill string
	Border       string
	Edge         string
	Primary      string
	Text         string
	TextMuted    string
	PrimaryText  string
	NoteFill     string
	NoteBorder   string
	GridLine     string
	Success      string
	Warning      string
	Danger       string
	Series       [8]string

	// Precomputed RGBA cache indexed by ColorRole for zero-alloc GPU painters.
	rgba [24]RGBA
}

// Theme is an ergonomic alias for Palette.
type Theme = Palette

func newPalette(p Palette) Palette {
	roles := []ColorRole{
		RoleSurface, RoleCanvas, RoleSubgraphFill, RoleBorder, RoleEdge,
		RolePrimary, RoleText, RoleTextMuted, RolePrimaryText, RoleNone,
		RoleNoteFill, RoleNoteBorder, RoleGridLine,
		RoleSuccess, RoleWarning, RoleDanger,
		RoleSeries0, RoleSeries1, RoleSeries2, RoleSeries3,
		RoleSeries4, RoleSeries5, RoleSeries6, RoleSeries7,
	}
	for _, r := range roles {
		p.rgba[r] = ParseHexRGBA(p.Color(r))
	}
	return p
}

var (
	paletteLight = newPalette(Palette{
		Name:         "light",
		IsDark:       false,
		Surface:      "#ffffff",
		Canvas:       "#f7f8fb",
		SubgraphFill: "#f0f3f8",
		Border:       "#d5dce6",
		Edge:         "#64748b",
		Primary:      "#2563eb",
		Text:         "#11141b",
		TextMuted:    "#636b7a",
		PrimaryText:  "#ffffff",
		NoteFill:     "#fefce8",
		NoteBorder:   "#e5d89e",
		GridLine:     "#e2e7f0",
		Success:      "#0f8a5f",
		Warning:      "#b45309",
		Danger:       "#dc2626",
		Series: [8]string{
			"#2563eb", // cobalt
			"#0f8a5f", // lab teal-green
			"#d97706", // amber
			"#7c3aed", // violet
			"#db2777", // rose
			"#0891b2", // cyan
			"#4f46e5", // indigo
			"#65a30d", // olive
		},
	})

	paletteWarm = newPalette(Palette{
		Name:         "warm",
		IsDark:       false,
		Surface:      "#fffdf9",
		Canvas:       "#faf7f2",
		SubgraphFill: "#f3eee5",
		Border:       "#dfd6c7",
		Edge:         "#78716c",
		Primary:      "#2563eb",
		Text:         "#1c1917",
		TextMuted:    "#78716c",
		PrimaryText:  "#ffffff",
		NoteFill:     "#fef9e7",
		NoteBorder:   "#e6d39c",
		GridLine:     "#e9e2d5",
		Success:      "#0f8a5f",
		Warning:      "#b45309",
		Danger:       "#dc2626",
		Series: [8]string{
			"#2563eb",
			"#0f8a5f",
			"#c2410c",
			"#7c3aed",
			"#be185d",
			"#0e7490",
			"#4338ca",
			"#4d7c0f",
		},
	})

	paletteDark = newPalette(Palette{
		Name:         "dark",
		IsDark:       true,
		Surface:      "#161c28",
		Canvas:       "#0f131b",
		SubgraphFill: "#1d2535",
		Border:       "#2d394e",
		Edge:         "#8b95a8",
		Primary:      "#60a5fa",
		Text:         "#f1f4f9",
		TextMuted:    "#8b95a8",
		PrimaryText:  "#0f131b",
		NoteFill:     "#242219",
		NoteBorder:   "#4c4529",
		GridLine:     "#222c3e",
		Success:      "#65c996",
		Warning:      "#f0a52b",
		Danger:       "#f08e96",
		Series: [8]string{
			"#60a5fa",
			"#65c996",
			"#f0a52b",
			"#a78bfa",
			"#f472b6",
			"#22d3ee",
			"#818cf8",
			"#a3e635",
		},
	})

	paletteOLED = newPalette(Palette{
		Name:         "oled",
		IsDark:       true,
		Surface:      "#0d1016",
		Canvas:       "#000000",
		SubgraphFill: "#12161f",
		Border:       "#262d3d",
		Edge:         "#8892a6",
		Primary:      "#60a5fa",
		Text:         "#f1f4f9",
		TextMuted:    "#8b95a8",
		PrimaryText:  "#000000",
		NoteFill:     "#1c1a12",
		NoteBorder:   "#3d3720",
		GridLine:     "#181d27",
		Success:      "#65c996",
		Warning:      "#f0a52b",
		Danger:       "#f08e96",
		Series: [8]string{
			"#60a5fa",
			"#65c996",
			"#f0a52b",
			"#a78bfa",
			"#f472b6",
			"#22d3ee",
			"#818cf8",
			"#a3e635",
		},
	})
)

// PaletteLight returns the default Porcelain Mist light theme.
func PaletteLight() Palette { return paletteLight }

// PaletteWarm returns the Warm Paper light theme.
func PaletteWarm() Palette { return paletteWarm }

// PaletteDark returns the Obsidian Liquid dark theme.
func PaletteDark() Palette { return paletteDark }

// PaletteOLED returns the neutral achromatic OLED darkroom theme.
func PaletteOLED() Palette { return paletteOLED }

// ThemeByName looks up a built-in palette by English or Chinese AsterLab theme name.
func ThemeByName(name string) Palette {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "warm", "暖纸", "柔暖":
		return paletteWarm
	case "dark", "深色", "冷灰":
		return paletteDark
	case "oled", "纯黑", "darkroom":
		return paletteOLED
	default:
		return paletteLight
	}
}

// Color returns the CSS hex string for the given semantic ColorRole.
func (p Palette) Color(role ColorRole) string {
	switch role {
	case RoleSurface:
		return p.Surface
	case RoleCanvas:
		return p.Canvas
	case RoleSubgraphFill:
		return p.SubgraphFill
	case RoleBorder:
		return p.Border
	case RoleEdge:
		return p.Edge
	case RolePrimary:
		return p.Primary
	case RoleText:
		return p.Text
	case RoleTextMuted:
		return p.TextMuted
	case RolePrimaryText:
		return p.PrimaryText
	case RoleNoteFill:
		return p.NoteFill
	case RoleNoteBorder:
		return p.NoteBorder
	case RoleGridLine:
		return p.GridLine
	case RoleSuccess:
		return p.Success
	case RoleWarning:
		return p.Warning
	case RoleDanger:
		return p.Danger
	case RoleSeries0, RoleSeries1, RoleSeries2, RoleSeries3,
		RoleSeries4, RoleSeries5, RoleSeries6, RoleSeries7:
		return p.Series[role-RoleSeries0]
	default:
		return "none"
	}
}

// RGBA returns the precomputed 8-bit sRGBA value for role with zero allocations.
func (p Palette) RGBA(role ColorRole) RGBA {
	if int(role) < len(p.rgba) {
		c := p.rgba[role]
		if c.A != 0 || role == RoleNone {
			return c
		}
	}
	return ParseHexRGBA(p.Color(role))
}

// isValidHexColor reports whether s is a strictly valid #RGB, #RRGGBB, or #RRGGBBAA literal.
func isValidHexColor(s string) bool {
	if len(s) != 4 && len(s) != 7 && len(s) != 9 {
		return false
	}
	if s[0] != '#' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if hexNibble(s[i]) < 0 {
			return false
		}
	}
	return true
}

// ResolveFill returns the resolved CSS color string for a primitive fill,
// applying dark-mode contrast adaptation if a valid custom classDef/style color was set.
// Invalid custom color strings fall back safely to p.Color(role).
func (p Palette) ResolveFill(role ColorRole, custom string) string {
	if custom != "" && isValidHexColor(custom) {
		return AdaptColorForPalette(custom, p.IsDark, true)
	}
	return p.Color(role)
}

// ResolveStroke returns the resolved CSS color string for a primitive stroke.
// Invalid custom color strings fall back safely to p.Color(role).
func (p Palette) ResolveStroke(role ColorRole, custom string) string {
	if custom != "" && isValidHexColor(custom) {
		return AdaptColorForPalette(custom, p.IsDark, false)
	}
	return p.Color(role)
}

// ParseHexRGBA parses #rgb, #rrggbb, or #rrggbbaa into RGBA. Returns transparent on invalid input.
func ParseHexRGBA(hex string) RGBA {
	if hex == "" || hex == "none" || hex == "transparent" {
		return RGBA{}
	}
	s := hex
	if s[0] == '#' {
		s = s[1:]
	}
	switch len(s) {
	case 3:
		r := hexNibble(s[0])
		g := hexNibble(s[1])
		b := hexNibble(s[2])
		if r < 0 || g < 0 || b < 0 {
			return RGBA{}
		}
		return RGBA{R: uint8(r*17), G: uint8(g*17), B: uint8(b*17), A: 255}
	case 6:
		r := hexByte(s[0], s[1])
		g := hexByte(s[2], s[3])
		b := hexByte(s[4], s[5])
		if r < 0 || g < 0 || b < 0 {
			return RGBA{}
		}
		return RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
	case 8:
		r := hexByte(s[0], s[1])
		g := hexByte(s[2], s[3])
		b := hexByte(s[4], s[5])
		a := hexByte(s[6], s[7])
		if r < 0 || g < 0 || b < 0 || a < 0 {
			return RGBA{}
		}
		return RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: uint8(a)}
	default:
		return RGBA{}
	}
}

func hexNibble(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	default:
		return -1
	}
}

func hexByte(hi, lo byte) int {
	h := hexNibble(hi)
	l := hexNibble(lo)
	if h < 0 || l < 0 {
		return -1
	}
	return (h << 4) | l
}

// AdaptColorForPalette gently adapts pastel light-mode classDef fills in dark mode
// so dark-theme text remains readable without breaking author intent.
// Invalid color strings return "none" rather than echoing untrusted input.
func AdaptColorForPalette(hex string, isDark bool, isFill bool) string {
	if hex == "none" || hex == "transparent" {
		return hex
	}
	if !isValidHexColor(hex) {
		return "none"
	}
	c := ParseHexRGBA(hex)
	if c.A == 0 {
		return hex
	}
	if !isDark {
		return hex
	}
	// Relative luminance approximation [0..255].
	lum := (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000
	if isFill && lum > 175 {
		// Softly darken pastel light fills into obsidian-compatible tinted surfaces.
		r := uint8(24 + int(c.R)*30/255)
		g := uint8(28 + int(c.G)*32/255)
		b := uint8(38 + int(c.B)*36/255)
		return formatHexRGB(r, g, b)
	}
	if !isFill && lum < 75 {
		// Lift very dark strokes/text in dark mode.
		r := uint8(130 + int(c.R)*120/255)
		g := uint8(135 + int(c.G)*120/255)
		b := uint8(145 + int(c.B)*110/255)
		return formatHexRGB(r, g, b)
	}
	return hex
}

const hexDigits = "0123456789abcdef"

func formatHexRGB(r, g, b uint8) string {
	var buf [7]byte
	buf[0] = '#'
	buf[1] = hexDigits[r>>4]
	buf[2] = hexDigits[r&0x0f]
	buf[3] = hexDigits[g>>4]
	buf[4] = hexDigits[g&0x0f]
	buf[5] = hexDigits[b>>4]
	buf[6] = hexDigits[b&0x0f]
	return string(buf[:])
}
