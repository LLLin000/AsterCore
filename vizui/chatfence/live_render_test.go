package chatfence

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func absDiffU8(a, b uint8) uint8 {
	if a >= b {
		return a - b
	}
	return b - a
}

// cropVerticalToContent trims trailing uniform background rows from a rendered
// headless RGBA image while keeping bottomPad pixels of clean breathing room.
// Returns the cropped image and whether content reached within 32px of the
// canvas bottom (indicating potential vertical clipping).
func cropVerticalToContent(src *image.RGBA, bottomPad int) (*image.RGBA, bool) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src, false
	}
	// Sample background color from top-left pixel (0,0).
	bgOff := src.PixOffset(b.Min.X, b.Min.Y)
	bgR, bgG, bgB, bgA := src.Pix[bgOff], src.Pix[bgOff+1], src.Pix[bgOff+2], src.Pix[bgOff+3]

	lastY := 0
	for y := h - 1; y >= 0; y-- {
		rowStart := src.PixOffset(b.Min.X, b.Min.Y+y)
		found := false
		for x := 0; x < w; x++ {
			off := rowStart + x*4
			if absDiffU8(src.Pix[off], bgR) > 2 ||
				absDiffU8(src.Pix[off+1], bgG) > 2 ||
				absDiffU8(src.Pix[off+2], bgB) > 2 ||
				absDiffU8(src.Pix[off+3], bgA) > 2 {
				found = true
				break
			}
		}
		if found {
			lastY = y
			break
		}
	}

	nearClip := lastY >= h-32
	cropH := lastY + 1 + bottomPad
	if cropH > h {
		cropH = h
	}
	if cropH < 64 {
		cropH = min(h, 64)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, cropH))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst, nearClip
}

func stitchVerticalImages(imgs []*image.RGBA, dividerGap int, dark bool) *image.RGBA {
	if len(imgs) == 0 {
		return nil
	}
	w := imgs[0].Bounds().Dx()
	totalH := 0
	for i, img := range imgs {
		if img.Bounds().Dx() > w {
			w = img.Bounds().Dx()
		}
		totalH += img.Bounds().Dy()
		if i > 0 {
			totalH += dividerGap
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, w, totalH))
	// Fill with top-left canvas pixel of first image.
	bgOff := imgs[0].PixOffset(imgs[0].Bounds().Min.X, imgs[0].Bounds().Min.Y)
	bg := image.NewUniform(imgs[0].RGBAAt(imgs[0].Bounds().Min.X, imgs[0].Bounds().Min.Y))
	_ = bgOff
	draw.Draw(out, out.Bounds(), bg, image.Point{}, draw.Src)

	divRGBA := image.NewUniform(color.RGBA{R: 228, G: 228, B: 231, A: 255})
	if dark {
		divRGBA = image.NewUniform(color.RGBA{R: 48, G: 48, B: 54, A: 255})
	}

	y := 0
	for i, img := range imgs {
		if i > 0 {
			divY := y + dividerGap/2
			draw.Draw(out, image.Rect(20, divY, w-20, divY+1), divRGBA, image.Point{}, draw.Src)
			y += dividerGap
		}
		h := img.Bounds().Dy()
		draw.Draw(out, image.Rect(0, y, img.Bounds().Dx(), y+h), img, img.Bounds().Min, draw.Src)
		y += h
	}
	return out
}

func writePNGFile(dest string, img image.Image) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// TestRenderLiveEvalMarkdownDir renders real LLM-generated S*.md files from
// LIVE_EVAL_MD_DIR verbatim through MyGo markdown.View + chatfence.Apply and
// writes tight-height, unclipped PNGs into LIVE_EVAL_SHOT_DIR.
//
// Optional environment variables:
//   - LIVE_EVAL_PREFIX: output prefix (default: basename of LIVE_EVAL_MD_DIR, e.g. "muse", "deepseek")
//   - LIVE_EVAL_THEMES: comma-separated themes ("light", "dark"; default: "light,dark")
//   - LIVE_EVAL_FILES:  comma-separated filenames to render (default: all S*.md containing ```asterlab / ```asterml)
func TestRenderLiveEvalMarkdownDir(t *testing.T) {
	mdDir := strings.TrimSpace(os.Getenv("LIVE_EVAL_MD_DIR"))
	shotDir := strings.TrimSpace(os.Getenv("LIVE_EVAL_SHOT_DIR"))
	if mdDir == "" || shotDir == "" {
		t.Skip("LIVE_EVAL_MD_DIR / LIVE_EVAL_SHOT_DIR not set")
	}
	if err := os.MkdirAll(shotDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", shotDir, err)
	}

	prefix := strings.TrimSpace(os.Getenv("LIVE_EVAL_PREFIX"))
	if prefix == "" {
		prefix = filepath.Base(filepath.Clean(mdDir))
	}

	themesEnv := strings.TrimSpace(os.Getenv("LIVE_EVAL_THEMES"))
	if themesEnv == "" {
		themesEnv = "light,dark"
	}
	var themes []bool // false=light, true=dark
	for _, tok := range strings.Split(themesEnv, ",") {
		switch strings.ToLower(strings.TrimSpace(tok)) {
		case "light":
			themes = append(themes, false)
		case "dark":
			themes = append(themes, true)
		}
	}
	if len(themes) == 0 {
		themes = []bool{false, true}
	}

	type mdEntry struct {
		name string
		stem string
		raw  string
	}
	var entries []mdEntry
	if filesEnv := strings.TrimSpace(os.Getenv("LIVE_EVAL_FILES")); filesEnv != "" {
		for _, fn := range strings.Split(filesEnv, ",") {
			fn = strings.TrimSpace(fn)
			if fn == "" {
				continue
			}
			rawBytes, err := os.ReadFile(filepath.Join(mdDir, fn))
			if err != nil {
				t.Fatalf("read %s: %v", fn, err)
			}
			entries = append(entries, mdEntry{
				name: fn,
				stem: strings.TrimSuffix(fn, filepath.Ext(fn)),
				raw:  string(rawBytes),
			})
		}
	} else {
		matches, err := filepath.Glob(filepath.Join(mdDir, "S*.md"))
		if err != nil {
			t.Fatalf("glob S*.md: %v", err)
		}
		sort.Strings(matches)
		for _, p := range matches {
			rawBytes, err := os.ReadFile(p)
			if err != nil {
				t.Fatalf("read %s: %v", p, err)
			}
			raw := string(rawBytes)
			if !strings.Contains(raw, "```asterlab") && !strings.Contains(raw, "```asterml") {
				continue
			}
			fn := filepath.Base(p)
			entries = append(entries, mdEntry{
				name: fn,
				stem: strings.TrimSuffix(fn, filepath.Ext(fn)),
				raw:  raw,
			})
		}
	}
	if len(entries) == 0 {
		t.Fatalf("no renderable S*.md files found in %s", mdDir)
	}

	const canvasW = 920
	const maxCanvasH = 4200

	for _, dark := range themes {
		themeName := "light"
		tok := tokens.LightTokens()
		if dark {
			themeName = "dark"
			tok = tokens.DarkTokens()
		}

		mdOpts := Apply(&markdown.Options{
			ShareSelection: true,
			Reveal:         &markdown.Reveal{Unit: markdown.AtOnce, Fade: -1},
		}, Config{
			Tokens:          tok,
			OnInsertAsterML: func(string) {},
			OnZoomSVG:       func(string) {},
			OnOpenLink:      func(string) {},
			OnAct:           func(string, string, map[string]any) {},
		})

		rendered := make([]*image.RGBA, 0, len(entries))
		for _, ent := range entries {
			ent := ent
			tt := ui.NewTesterWith(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Background(tok.Canvas),
					s.Padding(float32(tok.Spacing20)),
					s.Gap(float32(tok.Spacing12)),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Gap(float32(tok.Spacing8)),
					).Children(func() {
						ui.Text(fmt.Sprintf("%s · %s", strings.ToUpper(prefix), ent.stem)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Semibold),
							s.TextColor(tok.TextMuted),
						)
						ui.Box().Style(s.Grow(1), s.Height(1), s.Background(tok.Line1))
					})
					markdown.View(ent.raw, mdOpts)
				})
			}, canvasW, maxCanvasH, ui.TesterOptions{Dark: dark})

			tt.Frame()
			img := tt.Image()
			texts := tt.Texts()
			tt.Close()
			if img == nil {
				t.Fatalf("nil rendered image for %s (%s)", ent.name, themeName)
			}

			cropped, nearClip := cropVerticalToContent(img, 24)
			if nearClip {
				t.Fatalf("%s (%s): rendered content reached bottom of %dpx canvas (vertical clipping risk)", ent.name, themeName, maxCanvasH)
			}

			indivName := fmt.Sprintf("live_%s_%s_%s.png", prefix, ent.stem, themeName)
			indivPath := filepath.Join(shotDir, indivName)
			if err := writePNGFile(indivPath, cropped); err != nil {
				t.Fatalf("write %s: %v", indivPath, err)
			}

			hasInsertBtn := false
			hasRawCodeBadge := false
			for _, tx := range texts {
				if strings.TrimSpace(tx) == "插入笔记" {
					hasInsertBtn = true
				}
				if strings.TrimSpace(tx) == "asterlab" {
					hasRawCodeBadge = true
				}
			}
			t.Logf("rendered %s (%dx%d) nativeCard=%v rawAsterlabCode=%v",
				indivPath, cropped.Bounds().Dx(), cropped.Bounds().Dy(), hasInsertBtn, hasRawCodeBadge)
			rendered = append(rendered, cropped)
		}

		combined := stitchVerticalImages(rendered, 16, dark)
		combinedName := fmt.Sprintf("live_%s_cards_%s.png", prefix, themeName)
		combinedPath := filepath.Join(shotDir, combinedName)
		if err := writePNGFile(combinedPath, combined); err != nil {
			t.Fatalf("write %s: %v", combinedPath, err)
		}
		t.Logf("exported showcase %s (%dx%d)", combinedPath, combined.Bounds().Dx(), combined.Bounds().Dy())
	}
}
