package vizui

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func wave1Show(rev *ui.Signal[uint64], body func()) {
	if rev == nil {
		body()
		return
	}
	ui.Show(func() bool { return rev.Get()%2 == 0 }, body, body)
}

func bumpRev(rev *ui.Signal[uint64]) {
	if rev != nil {
		rev.Set(rev.Peek() + 1)
	}
}

func wave1Pill(tok tokens.Tokens, label string, active bool, onClick func()) {
	bg := tok.Elevated
	bd := tok.BorderSubtle
	fg := tok.Text
	if active {
		bg = tok.AccentSoftBg
		bd = tok.Accent
		fg = tok.Accent
	}
	btn := ui.ButtonBase().Label(label).Style(
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(bd),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(fg),
			s.SingleLine(true),
		)
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func wave1StatusBadge(tok tokens.Tokens, label, tone string) {
	bg, fg, bd := tok.NeutralBg, tok.NeutralText, tok.BorderSubtle
	switch tone {
	case "ready", "success":
		bg, fg, bd = tok.SuccessBg, tok.SuccessText, tok.Success.Alpha(0.35)
	case "warning", "draft":
		bg, fg, bd = tok.WarningBg, tok.WarningText, tok.Warning.Alpha(0.35)
	case "danger", "error":
		bg, fg, bd = tok.DangerBg, tok.DangerText, tok.Danger.Alpha(0.35)
	case "accent":
		bg, fg, bd = tok.AccentSoftBg, tok.Accent, tok.Accent.Alpha(0.35)
	}
	ui.Row().Style(
		s.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
		s.Radius(float32(tok.PillRadius)),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(bd),
		s.Align(s.Center),
		s.NoShrink(true),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(fg),
			s.SingleLine(true),
		)
	})
}

func wave1GroupSwatch(tok tokens.Tokens, role string, colorIdx int) s.Color {
	if strings.EqualFold(strings.TrimSpace(role), "blank") {
		return tok.TextMuted.Alpha(0.42)
	}
	if strings.EqualFold(strings.TrimSpace(role), "edge_pbs") {
		return tok.Border
	}
	pal := tokens.CategoricalPalette(tok.Dark)
	if len(pal) == 0 {
		return tok.Accent
	}
	idx := colorIdx % len(pal)
	if idx < 0 {
		idx = -idx
	}
	return pal[idx]
}

// formatVolumeSmart formats µL cleanly into µL or mL with fixed precision suitable for bench pipetting.
func formatVolumeSmart(volUL float64) string {
	if math.IsNaN(volUL) || math.IsInf(volUL, 0) {
		return "—"
	}
	if math.Abs(volUL) >= 1000 {
		return fmt.Sprintf("%.3f mL", volUL/1000.0)
	}
	return fmt.Sprintf("%.1f µL", volUL)
}

func formatConcScientific(cellsPerML float64) string {
	if cellsPerML <= 0 || math.IsNaN(cellsPerML) || math.IsInf(cellsPerML, 0) {
		return "0 cells/mL"
	}
	exp := int(math.Floor(math.Log10(cellsPerML)))
	mant := cellsPerML / math.Pow10(exp)
	sup := toSuperscriptInt(exp)
	return fmt.Sprintf("%.2f×10%s cells/mL", mant, sup)
}

func toSuperscriptInt(n int) string {
	digits := map[rune]rune{
		'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴',
		'5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹', '-': '⁻',
	}
	raw := fmt.Sprintf("%d", n)
	var b strings.Builder
	for _, ch := range raw {
		if r, ok := digits[ch]; ok {
			b.WriteRune(r)
		} else {
			b.WriteRune(ch)
		}
	}
	return b.String()
}

func formatIntComma(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ",")
	if neg {
		return "-" + out
	}
	return out
}

func formatFloatComma(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return formatIntComma(int(math.Round(v)))
	}
	return fmt.Sprintf("%.1f", v)
}
