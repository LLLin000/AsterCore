package chatfence

import (
	"image"
	"math"
	"testing"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestShouldShowTableEdgeFadesBoundaries(t *testing.T) {
	cases := []struct {
		name      string
		scrollX   float32
		maxX      float32
		wantLeft  bool
		wantRight bool
	}{
		{"no_overflow_zero", 0, 0, false, false},
		{"no_overflow_subpixel", 0, 0.8, false, false},
		{"no_overflow_boundary_1", 0, 1.0, false, false},
		{"no_overflow_scrolled_stale", 12, 0.5, false, false},
		{"overflow_at_rest_zero", 0, 180, false, true},
		{"overflow_subpixel_jitter", 0.75, 180, false, true},
		{"overflow_exact_1px", 1.0, 180, false, true},
		{"overflow_scrolled_middle", 48, 180, true, true},
		{"overflow_scrolled_far_right", 180, 180, true, false},
		{"overflow_within_1px_of_right", 179.2, 180, true, false},
		{"nan_scrollX", float32(math.NaN()), 180, false, false},
		{"nan_maxX", 20, float32(math.NaN()), false, false},
		{"negative_scrollX", -4, 180, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotL, gotR := shouldShowTableEdgeFades(tc.scrollX, tc.maxX)
			if gotL != tc.wantLeft || gotR != tc.wantRight {
				t.Fatalf("shouldShowTableEdgeFades(%v, %v) = (%v, %v), want (%v, %v)",
					tc.scrollX, tc.maxX, gotL, gotR, tc.wantLeft, tc.wantRight)
			}
		})
	}
}

func diffRectPixels(a, b *image.RGBA, x0, y0, x1, y1 int) int {
	if a == nil || b == nil {
		return -1
	}
	changed := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			pa := a.RGBAAt(x, y)
			pb := b.RGBAAt(x, y)
			if absDiffU8(pa.R, pb.R) > 1 || absDiffU8(pa.G, pb.G) > 1 ||
				absDiffU8(pa.B, pb.B) > 1 || absDiffU8(pa.A, pb.A) > 1 {
				changed++
			}
		}
	}
	return changed
}

func TestTableLeftEdgeFadeScrimStrictlyZeroWhenUnscrolled(t *testing.T) {
	rawCSV := "Reagent,Catalog,Lot,Stock_Conc,Target_Conc,Final_Vol,Notes\n" +
		"GelMA_60,EFL-GM-60,GM20260115,8%_w/v,8%_w/v,2.0mL,37C_dark\n" +
		"LAP_Init,EFL-LAP-01,LP20260203,0.25%_w/v,0.25%_w/v,2.0mL,405nm_25s\n"
	tbl, err := ParseDelimitedTable(rawCSV, ',', 20)
	if err != nil {
		t.Fatalf("ParseDelimitedTable: %v", err)
	}

	// Render a reference table with identical geometry and ZERO fade scrim overlays.
	renderPlainTable := func(tok tokens.Tokens, w, h int) *image.RGBA {
		metrics := computeDelimitedColMetrics(tok, tbl)
		padX := float32(tok.Spacing12)
		padY := float32(tok.Spacing8) * 0.75
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(tok.Canvas),
				s.Padding(float32(tok.Spacing12)),
			).Children(func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Radius(float32(tok.ControlRadius)),
					s.BorderWidth(1),
					s.BorderColor(tok.Line1),
					s.Background(tok.Surface),
					s.Overflow(s.Clip),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.AlignSelf(s.Stretch),
						s.Overflow(s.ScrollX),
					).Children(func() {
						ui.Column().Style(
							s.Grow(1),
							s.Basis(metrics.SumWidth),
							s.Shrink(1),
							s.MinWidth(metrics.SumMin),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Background(tok.Fill1.Alpha(0.75))).Children(func() {
								for cIdx, hd := range tbl.Headers {
									ui.Box().Style(
										s.Grow(metrics.Widths[cIdx]), s.Basis(metrics.Widths[cIdx]), s.Shrink(metrics.Widths[cIdx]),
										s.MinWidth(metrics.Mins[cIdx]), s.Padding(padY, padX), s.Justify(s.Center),
									).Children(func() {
										ui.Text(hd).Selectable().Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
									})
								}
							})
							for rIdx, row := range tbl.Rows {
								ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
								rowBg := s.Transparent
								if rIdx%2 == 1 {
									rowBg = tok.Fill1.Alpha(0.28)
								}
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Background(rowBg)).Children(func() {
									for cIdx := range tbl.Headers {
										clr := tok.TextMuted
										if cIdx == 0 {
											clr = tok.Text
										}
										ui.Box().Style(
											s.Grow(metrics.Widths[cIdx]), s.Basis(metrics.Widths[cIdx]), s.Shrink(metrics.Widths[cIdx]),
											s.MinWidth(metrics.Mins[cIdx]), s.Padding(padY, padX), s.Justify(s.Center),
										).Children(func() {
											ui.Text(row[cIdx]).Selectable().Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(clr))
										})
									}
								})
							}
						})
					})
				})
			})
		}, float32(w), float32(h), ui.TesterOptions{Dark: tok.Dark})
		defer tt.Close()
		tt.Frame()
		tt.Frame()
		return tt.Image()
	}

	themes := []struct {
		name string
		tok  tokens.Tokens
	}{
		{"light", tokens.LightTokens()},
		{"dark", tokens.DarkTokens()},
	}

	for _, th := range themes {
		t.Run(th.name+"_unscrolled_narrow_overflow_has_zero_left_scrim", func(t *testing.T) {
			const w, h = 402, 240
			refImg := renderPlainTable(th.tok, w, h)

			scrollState := ui.NewScrollState()
			tt := ui.NewTesterWith(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(th.tok.Canvas),
					s.Padding(float32(th.tok.Spacing12)),
				).Children(func() {
					renderDelimitedTable(th.tok, tbl, scrollState)
				})
			}, w, h, ui.TesterOptions{Dark: th.tok.Dark})
			defer tt.Close()
			tt.Frame()
			tt.Frame()

			if scrollState.MaxX() <= 1 {
				t.Fatalf("expected horizontal overflow at 402px, got MaxX=%v", scrollState.MaxX())
			}
			if scrollState.X() > 1 {
				t.Fatalf("expected initial scrollX <= 1, got X=%v", scrollState.X())
			}

			// Left edge band inside table across header + Row 1 (x in [13, 35], y in [16, 84],
			// above the bottom horizontal overlay scrollbar) must be pixel-identical to the
			// plain unscrimmed reference — zero left-edge scrim washout on Column 1!
			atRestImg := tt.Image()
			if diff := diffRectPixels(refImg, atRestImg, 13, 16, 35, 84); diff != 0 {
				t.Fatalf("expected 0 changed pixels in left-edge band at scrollX=0 (%s), got %d", th.name, diff)
			}

			// Scroll right -> left-edge scrim activates and changes pixels cleanly.
			scrollState.ScrollTo(80, 0)
			tt.Frame()
			tt.Frame()
			if scrollState.X() <= 1 {
				t.Fatalf("expected scrollX > 1 after ScrollTo(80,0), got %v", scrollState.X())
			}
			scrolledImg := tt.Image()
			if diff := diffRectPixels(atRestImg, scrolledImg, 13, 16, 35, 84); diff == 0 {
				t.Fatalf("expected left-edge band pixels to change when scrolled right (%s)", th.name)
			}

			// Scroll back to 0 -> left-edge scrim disappears completely (0 diff vs refImg in Column 1 band).
			scrollState.ScrollTo(0, 0)
			tt.Frame()
			tt.Frame()
			if scrollState.X() > 1 {
				t.Fatalf("expected scrollX <= 1 after ScrollTo(0,0), got %v", scrollState.X())
			}
			resetImg := tt.Image()
			if diff := diffRectPixels(refImg, resetImg, 13, 16, 35, 84); diff != 0 {
				t.Fatalf("expected left-edge scrim to vanish completely after returning to scrollX=0 (%s), got %d diff pixels", th.name, diff)
			}
		})

		t.Run(th.name+"_non_overflowing_wide_table_has_zero_left_scrim", func(t *testing.T) {
			smallTbl, err := ParseDelimitedTable("Reagent,Catalog,Vendor\nGelMA,EFL-GM-60,EFL\n", ',', 20)
			if err != nil {
				t.Fatalf("ParseDelimitedTable: %v", err)
			}
			scrollState := ui.NewScrollState()
			tt := ui.NewTesterWith(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(th.tok.Canvas),
					s.Padding(float32(th.tok.Spacing12)),
				).Children(func() {
					renderDelimitedTable(th.tok, smallTbl, scrollState)
				})
			}, 760, 200, ui.TesterOptions{})
			defer tt.Close()
			tt.Frame()
			tt.Frame()

			if scrollState.MaxX() > 1 {
				t.Fatalf("expected no overflow on 760px wide viewport, got MaxX=%v", scrollState.MaxX())
			}
			showL, showR := shouldShowTableEdgeFades(scrollState.X(), scrollState.MaxX())
			if showL || showR {
				t.Fatalf("expected (false, false) edge fades when MaxX=%v, got (%v, %v)", scrollState.MaxX(), showL, showR)
			}
		})
	}
}

func TestRenderAsterLabModuleCardRendersChatCards(t *testing.T) {
	tok := tokens.LightTokens()
	data := map[string]any{
		"kind":      "protocol_brief",
		"title":     "GPV 复合水凝胶实验设计摘要",
		"objective": "评估 GPV 对 48 h MRSA 成熟生物膜的清除作用",
	}
	renderedOK := false
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12)).Children(func() {
			renderedOK = RenderAsterLabModuleCard("protocol_brief", data, Config{Tokens: tok})
		})
	}, 640, 320, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()
	if !renderedOK {
		t.Fatal("expected RenderAsterLabModuleCard to return true")
	}
	foundTitle := false
	for _, txt := range tt.Texts() {
		if txt == "实验简报 · GPV 复合水凝胶实验设计摘要" {
			foundTitle = true
			break
		}
	}
	if !foundTitle {
		t.Fatalf("expected rendered card header title, got texts=%v", tt.Texts())
	}
}
