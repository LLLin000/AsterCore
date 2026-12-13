package vizui

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func sampleInteractiveScene(t *testing.T) *asterviz.InteractiveScene {
	t.Helper()
	spec := `{
  "id": "if-mix",
  "title": "IF Antibody Master Mix",
  "size": "medium",
  "inputs": [
    {"id": "replicates", "label": "Replicates / Group", "value": 4, "unit": "", "min": 1, "max": 24, "step": 1},
    {"id": "well_vol", "label": "Well Volume", "value": 100, "unit": "uL", "min": 20, "max": 500, "step": 10}
  ],
  "derived": [
    {"id": "total_vol", "label": "Total Prep", "expr": "4 * replicates * well_vol * 1.2", "unit": "mL"},
    {"id": "ab_vol", "label": "Primary Ab", "expr": "total_vol / 200", "unit": "uL"}
  ],
  "constraints": [
    {"id": "max_tube", "label": "Fits 15 mL Falcon", "expr": "total_vol <= 15 mL", "severity": "warning"}
  ],
  "nodes": [
    {
      "id": "mix_tube",
      "kind": "vessel",
      "part_id": "falcon_15ml",
      "role": "primary",
      "label": "15 mL Master Mix",
      "sublabel": "Keep on ice",
      "bind": "total_vol",
      "bindings": {"fill_frac": "total_vol / 15 mL"}
    },
    {
      "id": "ab_pipette",
      "kind": "pipette",
      "role": "secondary",
      "label": "Ab Stock (1:200)",
      "bind": "ab_vol",
      "fill_frac": 0.45
    }
  ],
  "transfers": [
    {"id": "tr1", "from_node": "ab_pipette", "from_anchor": "mouth", "to_node": "mix_tube", "to_anchor": "mouth", "label": "9.6 uL Ab"}
  ],
  "annotations": [
    {"id": "ann1", "target_node": "mix_tube", "anchor": "mouth", "text": "Protect secondary from light"}
  ]
}`
	sc, err := asterviz.ComposeInteractiveScene("if-mix", []byte(spec))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	return sc
}

func TestSceneCard_WidgetSizes_PatchAndErrorRollback(t *testing.T) {
	sc := sampleInteractiveScene(t)
	st := NewSceneCardState(sc)
	tok := tokens.LightTokens()

	tt := ui.NewTesterWith(func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(12), s.Background(tok.Canvas)).Children(func() {
			RenderInteractiveSceneCard(tok, st, func(string) {})
		})
	}, 520, 680, ui.TesterOptions{})
	tt.Frame()

	if !tt.HasText("IF Antibody Master Mix") || !tt.HasText("Replicates / Group") || !tt.HasText("Fits 15 mL Falcon") {
		t.Fatalf("expected medium editorial card header/controls/constraints, got %v", tt.Texts())
	}

	// Switch S -> L -> · (inline) -> M
	if err := tt.Click("Size S"); err != nil {
		t.Fatalf("click Size S: %v", err)
	}
	tt.Frame()
	if st.Size.Peek() != asterviz.SizeSmall {
		t.Fatalf("expected SizeSmall, got %s", st.Size.Peek())
	}

	if err := tt.Click("Size L"); err != nil {
		t.Fatalf("click Size L: %v", err)
	}
	tt.Frame()
	if st.Size.Peek() != asterviz.SizeLarge || !tt.HasText("Well Volume") || tt.Image() == nil {
		t.Fatalf("expected SizeLarge editorial canvas + controls, got size=%s texts=%v", st.Size.Peek(), tt.Texts())
	}

	if err := tt.Click("Size ·"); err != nil {
		t.Fatalf("click Size inline: %v", err)
	}
	tt.Frame()
	if st.Size.Peek() != asterviz.SizeInline {
		t.Fatalf("expected SizeInline, got %s", st.Size.Peek())
	}

	if err := tt.Click("M"); err != nil {
		t.Fatalf("click expand M: %v", err)
	}
	tt.Frame()
	if st.Size.Peek() != asterviz.SizeMedium {
		t.Fatalf("expected SizeMedium, got %s", st.Size.Peek())
	}

	// Verify OnPatch error surfaces LastError and keeps prior valid value
	st.OnPatch = func(sceneID, inputID string, value float64) (string, error) {
		return "", errors.New("patch rejected by host")
	}
	if err := tt.Click("Increase Replicates / Group"); err != nil {
		t.Fatalf("click + replicates: %v", err)
	}
	tt.Frame()
	if !tt.HasText("patch rejected by host") || !tt.HasText("4") {
		t.Fatalf("expected LastError banner and preserved input 4, got %v", tt.Texts())
	}
}

func TestEditorial_Screenshots(t *testing.T) {
	outDir := os.Getenv("ASTERVIZ_SCREENSHOT_DIR")
	if outDir == "" {
		t.Skip("set ASTERVIZ_SCREENSHOT_DIR to export editorial screenshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	render := func(name string, w, h int, dark bool, body func(tokens.Tokens)) {
		tok := tokens.LightTokens()
		if dark {
			tok = tokens.DarkTokens()
		}
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(8), s.Background(tok.Canvas)).Children(func() {
				body(tok)
			})
		}, float32(w), float32(h), ui.TesterOptions{})
		tt.Frame()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	dilution := func(tok tokens.Tokens) {
		sc := sampleInteractiveScene(t)
		for i := range sc.Nodes {
			if sc.Nodes[i].ID == "ab_pipette" {
				sc.Nodes[i].FillFrac = 0.005
			}
		}
		st := NewSceneCardState(sc)
		st.SetSize(asterviz.SizeLarge)
		RenderInteractiveSceneCard(tok, st, nil)
	}
	slides := func(tok tokens.Tokens) {
		st := NewSceneCardState(sampleMarkerScene(t))
		st.SetSize(asterviz.SizeLarge)
		RenderInteractiveSceneCard(tok, st, nil)
	}
	render("asterviz_v2_editorial_dilution_light.png", 640, 520, false, dilution)
	render("asterviz_v2_editorial_dilution_dark.png", 640, 520, true, dilution)
	render("asterviz_v2_editorial_slides_light.png", 640, 520, false, slides)
	render("asterviz_v2_editorial_mobile_402x874.png", 402, 874, false, func(tok tokens.Tokens) {
		dilution(tok)
		slides(tok)
	})
}

func TestSceneCard_RenderAllSizesScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERVIZ_SCREENSHOT_DIR")
	if outDir == "" {
		t.Skip("set ASTERVIZ_SCREENSHOT_DIR to export widget size screenshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	renderOne := func(name string, w, h int, dark bool, fn func(tok tokens.Tokens)) {
		tok := tokens.LightTokens()
		if dark {
			tok = tokens.DarkTokens()
		}
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(16),
				s.Gap(12),
				s.Background(tok.Canvas),
			).Children(func() {
				fn(tok)
			})
		}, float32(w), float32(h), ui.TesterOptions{})
		tt.Frame()
		img := tt.Image()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("Create(%s): %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("png.Encode(%s): %v", name, err)
		}
	}

	renderOne("asterviz_sizes_gallery_light.png", 640, 920, false, func(tok tokens.Tokens) {
		stInline := NewSceneCardState(sampleInteractiveScene(t))
		stInline.SetSize(asterviz.SizeInline)
		RenderInteractiveSceneCard(tok, stInline, nil)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			s1 := NewSceneCardState(sampleInteractiveScene(t))
			s1.SetSize(asterviz.SizeSmall)
			ui.Box().Style(s.Grow(1), s.MinWidth(180)).Children(func() {
				RenderInteractiveSceneCard(tok, s1, nil)
			})
			s2 := NewSceneCardState(sampleInteractiveScene(t))
			s2.SetSize(asterviz.SizeSmall)
			_ = s2.Scene.PatchInput("replicates", 12)
			ui.Box().Style(s.Grow(1), s.MinWidth(180)).Children(func() {
				RenderInteractiveSceneCard(tok, s2, nil)
			})
		})

		stMed := NewSceneCardState(sampleInteractiveScene(t))
		RenderInteractiveSceneCard(tok, stMed, func(string) {})
	})

	renderOne("asterviz_large_workbench_dark.png", 640, 720, true, func(tok tokens.Tokens) {
		stLarge := NewSceneCardState(sampleInteractiveScene(t))
		stLarge.SetSize(asterviz.SizeLarge)
		RenderInteractiveSceneCard(tok, stLarge, func(string) {})
	})

	renderOne("asterviz_mobile_402x874.png", 402, 874, false, func(tok tokens.Tokens) {
		stMed := NewSceneCardState(sampleInteractiveScene(t))
		RenderInteractiveSceneCard(tok, stMed, func(string) {})
	})
}
