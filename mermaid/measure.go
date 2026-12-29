package mermaid

import (
	"strings"
	"unicode/utf8"
)

// asciiWidthTable stores calibrated proportional advance widths (in em units)
// for printable ASCII characters, tuned for system sans-serif UI fonts.
var asciiWidthTable = [128]float32{
	' ': 0.29, '!': 0.30, '"': 0.38, '#': 0.58, '$': 0.56, '%': 0.84, '&': 0.68, '\'': 0.24,
	'(': 0.34, ')': 0.34, '*': 0.44, '+': 0.58, ',': 0.28, '-': 0.36, '.': 0.28, '/': 0.36,
	'0': 0.57, '1': 0.52, '2': 0.57, '3': 0.57, '4': 0.57, '5': 0.57, '6': 0.57, '7': 0.57,
	'8': 0.57, '9': 0.57, ':': 0.30, ';': 0.30, '<': 0.58, '=': 0.58, '>': 0.58, '?': 0.50,
	'@': 0.90, 'A': 0.68, 'B': 0.66, 'C': 0.70, 'D': 0.72, 'E': 0.62, 'F': 0.58, 'G': 0.74,
	'H': 0.72, 'I': 0.30, 'J': 0.50, 'K': 0.66, 'L': 0.56, 'M': 0.84, 'N': 0.72, 'O': 0.76,
	'P': 0.64, 'Q': 0.76, 'R': 0.68, 'S': 0.64, 'T': 0.62, 'U': 0.72, 'V': 0.66, 'W': 0.92,
	'X': 0.66, 'Y': 0.64, 'Z': 0.62, '[': 0.32, '\\': 0.36, ']': 0.32, '^': 0.54, '_': 0.52,
	'`': 0.34, 'a': 0.54, 'b': 0.58, 'c': 0.52, 'd': 0.58, 'e': 0.55, 'f': 0.34, 'g': 0.57,
	'h': 0.57, 'i': 0.26, 'j': 0.26, 'k': 0.52, 'l': 0.26, 'm': 0.86, 'n': 0.57, 'o': 0.58,
	'p': 0.58, 'q': 0.58, 'r': 0.36, 's': 0.50, 't': 0.36, 'u': 0.57, 'v': 0.52, 'w': 0.76,
	'x': 0.52, 'y': 0.52, 'z': 0.50, '{': 0.38, '|': 0.28, '}': 0.38, '~': 0.58,
}

// isEastAsianWide reports whether r occupies a full ~1.0em East Asian cell
// (CJK ideographs, punctuation, fullwidth forms, Hangul, Kana, emojis).
func isEastAsianWide(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || // CJK Unified Ideographs
		(r >= 0x3400 && r <= 0x4DBF) || // CJK Extension A
		(r >= 0x3000 && r <= 0x303F) || // CJK Symbols and Punctuation
		(r >= 0x3040 && r <= 0x30FF) || // Hiragana & Katakana
		(r >= 0xFF00 && r <= 0xFFEF) || // Fullwidth / Halfwidth Forms
		(r >= 0xAC00 && r <= 0xD7AF) || // Hangul Syllables
		(r >= 0x2E80 && r <= 0x2FDF) || // CJK Radicals
		(r >= 0xF900 && r <= 0xFAFF) || // CJK Compatibility Ideographs
		(r >= 0x1F300 && r <= 0x1FAFF) // Emoji & Pictographs
}

// CalibratedTextMeasure accurately estimates single- or multi-line text bounds
// for mixed CJK/Latin/scientific strings without GUI font dependencies.
// East Asian wide runes use 1.0em advance to prevent Chinese text truncation.
func CalibratedTextMeasure(text string, fontSize float32, bold bool) (w, h float32) {
	if fontSize <= 0 {
		fontSize = 13
	}
	lineHeight := fontSize * 1.38
	if text == "" {
		return 0, lineHeight
	}
	boldScale := float32(1.0)
	if bold {
		boldScale = 1.06
	}

	var maxLineW float32
	var curW float32
	lines := 1

	for i := 0; i < len(text); {
		b := text[i]
		if b < 0x80 {
			if b == '\n' {
				if curW > maxLineW {
					maxLineW = curW
				}
				curW = 0
				lines++
				i++
				continue
			}
			aw := asciiWidthTable[b]
			if aw == 0 {
				aw = 0.55
			}
			curW += aw
			i++
			continue
		}
		// Fast path for valid 3-byte UTF-8 CJK/Kana range U+3000..U+9FFF (0xE3..0xE9).
		if b >= 0xE3 && b <= 0xE9 && i+2 < len(text) && (text[i+1]&0xC0) == 0x80 && (text[i+2]&0xC0) == 0x80 {
			curW += 1.02
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		if isEastAsianWide(r) {
			curW += 1.02 // slight safety margin to guarantee zero CJK clipping
		} else {
			curW += 0.62 // Greek/math/accented Latin (µ, °, ±, Δ, α, β)
		}
	}
	if curW > maxLineW {
		maxLineW = curW
	}
	return maxLineW * fontSize * boldScale, float32(lines) * lineHeight
}

// MeasureMultiline splits text on '\n' and returns the lines (nil for single-line fast path;
// callers should fall back to text when len(lines)==0), max width, total height, and line height.
func MeasureMultiline(text string, fontSize float32, bold bool, m TextMeasurer) (lines []string, w, h, lineHeight float32) {
	if m == nil {
		m = CalibratedTextMeasure
	}
	if fontSize <= 0 {
		fontSize = 13
	}
	lineHeight = fontSize * 1.38
	if strings.IndexByte(text, '\n') < 0 {
		lw, lh := m(text, fontSize, bold)
		if lh > lineHeight {
			lineHeight = lh
		}
		return nil, lw, lineHeight, lineHeight
	}
	lines = strings.Split(text, "\n")
	for _, ln := range lines {
		lw, lh := m(ln, fontSize, bold)
		if lw > w {
			w = lw
		}
		if lh > lineHeight {
			lineHeight = lh
		}
	}
	h = float32(len(lines)) * lineHeight
	return lines, w, h, lineHeight
}

// WrapText wraps text into lines that fit within maxWidth (when maxWidth > 0).
func WrapText(text string, maxWidth, fontSize float32, bold bool, m TextMeasurer) []string {
	if m == nil {
		m = CalibratedTextMeasure
	}
	if maxWidth <= 0 || text == "" {
		return strings.Split(text, "\n")
	}
	rawLines := strings.Split(text, "\n")
	out := make([]string, 0, len(rawLines))
	for _, raw := range rawLines {
		w, _ := m(raw, fontSize, bold)
		if w <= maxWidth {
			out = append(out, raw)
			continue
		}
		// Rune-aware wrapping (supports CJK without spaces + Latin word breaks).
		var cur strings.Builder
		var lastSpaceIdx = -1
		for _, r := range raw {
			cur.WriteRune(r)
			if r == ' ' {
				lastSpaceIdx = cur.Len()
			}
			cw, _ := m(cur.String(), fontSize, bold)
			if cw > maxWidth && cur.Len() > 1 {
				s := cur.String()
				if lastSpaceIdx > 0 && lastSpaceIdx < len(s) {
					out = append(out, strings.TrimSpace(s[:lastSpaceIdx]))
					rem := strings.TrimLeft(s[lastSpaceIdx:], " ")
					cur.Reset()
					cur.WriteString(rem)
				} else {
					// Break right before last rune.
					_, lastSz := utf8.DecodeLastRuneInString(s)
					if lastSz < len(s) {
						out = append(out, s[:len(s)-lastSz])
						cur.Reset()
						cur.WriteRune(r)
					}
				}
				lastSpaceIdx = -1
			}
		}
		if cur.Len() > 0 {
			out = append(out, cur.String())
		}
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

// trimASCII strips leading/trailing ASCII whitespace without UTF-8 rune decoding.
func trimASCII(s string) string {
	start := 0
	for start < len(s) && (s[start] == ' ' || s[start] == '\t' || s[start] == '\r' || s[start] == '\n') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r' || s[end-1] == '\n') {
		end--
	}
	return s[start:end]
}

// SanitizeLabel normalizes Mermaid labels: unquotes outer quotes, converts <br>/<br/>
// and \n escape sequences to real newlines, decodes safe HTML entities, and strips
// unsafe tags like <script> (aligned with Obsidian Pele security model).
func SanitizeLabel(raw string) string {
	s := trimASCII(raw)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		s = s[1 : len(s)-1]
	}
	if s == "" {
		return ""
	}
	// Fast ASCII byte scan: avoids UTF-8 rune decoding of strings.ContainsAny on CJK text.
	hasSpecial := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '<' || c == '&' || c == '\\' {
			hasSpecial = true
			break
		}
	}
	if !hasSpecial {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		ch := s[i]
		if ch == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i += 2
				continue
			case '"', '\'', '\\':
				b.WriteByte(s[i+1])
				i += 2
				continue
			}
		}
		if ch == '<' {
			end := strings.IndexByte(s[i:], '>')
			if end > 0 {
				tag := strings.ToLower(strings.TrimSpace(s[i+1 : i+end]))
				if tag == "br" || tag == "br/" || tag == "br /" {
					b.WriteByte('\n')
					i += end + 1
					continue
				}
				if strings.HasPrefix(tag, "script") {
					// Drop entire <script>...</script> payload safely.
					closeIdx := strings.Index(strings.ToLower(s[i+end+1:]), "</script>")
					if closeIdx >= 0 {
						i = i + end + 1 + closeIdx + len("</script>")
					} else {
						return strings.TrimSpace(b.String())
					}
					continue
				}
				// Strip benign inline HTML formatting tags (<b>, <i>, <span>, etc.) keeping inner text.
				if isLikelyHTMLTag(tag) {
					i += end + 1
					continue
				}
			}
		}
		if ch == '&' {
			if dec, n := decodeHTMLEntity(s[i:]); n > 0 {
				b.WriteString(dec)
				i += n
				continue
			}
		}
		b.WriteByte(ch)
		i++
	}
	return strings.TrimSpace(b.String())
}

func isLikelyHTMLTag(tag string) bool {
	if tag == "" {
		return false
	}
	if tag[0] == '/' {
		tag = tag[1:]
	}
	if tag == "" {
		return false
	}
	// Tag name starts with ASCII letter (e.g. b, i, u, sub, sup, span, div, a, img, svg, iframe)
	// Do NOT strip scientific expressions like "< 5 mg" or "<<interface>>".
	c := tag[0]
	if !(c >= 'a' && c <= 'z') {
		return false
	}
	// Check first token is an HTML tag word
	sp := strings.IndexAny(tag, " \t/")
	name := tag
	if sp >= 0 {
		name = tag[:sp]
	}
	switch name {
	case "b", "i", "u", "em", "strong", "small", "sub", "sup", "span", "div", "p",
		"code", "pre", "a", "img", "svg", "iframe", "style", "font", "center", "hr":
		return true
	default:
		return false
	}
}

func decodeHTMLEntity(s string) (string, int) {
	switch {
	case strings.HasPrefix(s, "&amp;"):
		return "&", 5
	case strings.HasPrefix(s, "&lt;"):
		return "<", 4
	case strings.HasPrefix(s, "&gt;"):
		return ">", 4
	case strings.HasPrefix(s, "&quot;"):
		return "\"", 6
	case strings.HasPrefix(s, "&#39;"):
		return "'", 5
	case strings.HasPrefix(s, "&nbsp;"):
		return " ", 6
	case strings.HasPrefix(s, "#quot;"):
		return "\"", 6
	}
	return "", 0
}
