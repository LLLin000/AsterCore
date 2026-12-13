package vizui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestSlice01_DilutionFourDensitiesInteractive(t *testing.T) {
	sc := asterviz.NewDilutionGalleryScene()
	st := NewSceneCardState(sc)
	tok := tokens.LightTokens()

	tt := ui.NewTesterWith(func() {
		RenderRatioGalleryComparison(tok, st, false)
	}, 960, 980, ui.TesterOptions{})
	tt.Frame()

	if !tt.HasText("1:200") || !tt.HasText("9.6 μL") || !tt.HasText("1.92 mL") || !tt.HasText("1910.40 μL") {
		t.Fatalf("expected initial 1:200 dilution values across 4 levels, got %v", tt.Texts())
	}

	// Switch ratio to 1:100 in Operate level -> ALL 4 levels update with 0 LLM calls.
	if err := tt.Click("1:100"); err != nil {
		t.Fatalf("click 1:100: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1:100") || !tt.HasText("19.2 μL") || !tt.HasText("1900.80 μL") {
		t.Fatalf("expected deterministic 1:100 recompute across all levels, got %v", tt.Texts())
	}

	// Increment target volume -> 1.92 + 0.24 = 2.16 mL
	if err := tt.Click("Increase Target Volume"); err != nil {
		t.Fatalf("click Increase Target Volume: %v", err)
	}
	tt.Frame()
	if !tt.HasText("2.16 mL") || !tt.HasText("21.6 μL") {
		t.Fatalf("expected deterministic 2.16 mL / 21.6 uL after + click, got %v", tt.Texts())
	}
}

func TestSlice02_AllocationFourDensitiesInteractive(t *testing.T) {
	sc := asterviz.NewAllocationGalleryScene()
	st := NewSceneCardState(sc)
	tok := tokens.LightTokens()

	tt := ui.NewTesterWith(func() {
		RenderAllocationGalleryComparison(tok, st, false)
	}, 960, 1180, ui.TesterOptions{})
	tt.Frame()

	if !tt.HasText("14 slides") || !tt.HasText("Total 14 slides") || !tt.HasText("Assay 12 · Control 2") {
		t.Fatalf("expected initial 6x2+2=14 allocation readouts, got %v", tt.Texts())
	}

	// Increase samples 6 -> 7 => 7x2 + 2 = 16 slides across all 4 levels
	if err := tt.Click("Increase Samples"); err != nil {
		t.Fatalf("click Increase Samples: %v", err)
	}
	tt.Frame()
	if !tt.HasText("16 slides") || !tt.HasText("Assay 14 · Control 2") {
		t.Fatalf("expected 16 slides after increasing samples, got %v", tt.Texts())
	}

	// Selecting S02 updates ephemeral UI selection without altering scientific slide counts
	if err := tt.Click("Select S02"); err != nil {
		t.Fatalf("click Select S02: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Selected S02 → 2 assay slides across 2 markers") || !tt.HasText("16 slides") {
		t.Fatalf("expected S02 selection without mutating slide count, got %v", tt.Texts())
	}

	// Toggle controls off -> 7x2 + 0 = 14 slides
	if err := tt.Click("Toggle Control Slides"); err != nil {
		t.Fatalf("click Toggle Control Slides: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Assay 14 · Control 0") || !tt.HasText("Total 14 slides") {
		t.Fatalf("expected 14/0/14 after toggling controls off, got %v", tt.Texts())
	}
}

func TestSlice03_MixedDensityManuscriptVisualBudget(t *testing.T) {
	dilSt := NewSceneCardState(asterviz.NewDilutionGalleryScene())
	allocSt := NewSceneCardState(asterviz.NewAllocationGalleryScene())
	timeline := asterviz.DefaultStainingTimeline()

	decisions := ResolveManuscriptStepBudget(dilSt, allocSt, 960, asterviz.UserProjectionPrefs{})
	if decisions[0].Density != asterviz.DensityBody || decisions[1].Density != asterviz.DensityCompact || decisions[2].Density != asterviz.DensityCompact {
		t.Fatalf("unexpected manuscript budget decisions: %+v", decisions)
	}

	tok := tokens.LightTokens()
	for _, tc := range []struct {
		name   string
		w, h   float32
		mobile bool
	}{
		{"desktop", 960, 820, false},
		{"mobile", 402, 874, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTesterWith(func() {
				RenderManuscriptStep(tok, tc.mobile, tc.w, dilSt, allocSt, timeline)
			}, tc.w, tc.h, ui.TesterOptions{})
			tt.Frame()
			if !tt.HasText("02 · Primary antibody staining") || !tt.HasText("Reagent preparation") || !tt.HasText("Sample allocation") || !tt.HasText("Timing") {
				t.Fatalf("missing manuscript sections on %s: %v", tc.name, tt.Texts())
			}
			if !tt.HasText("14 slides") || !tt.HasText("15 h total") || tt.Image() == nil {
				t.Fatalf("missing scientific readouts or image on %s", tc.name)
			}
		})
	}
}

func TestExportEditorialGallerySlices(t *testing.T) {
	outDir := os.Getenv("ASTERVIZ_EXPORT_DIR")
	if outDir == "" {
		t.Skip("ASTERVIZ_EXPORT_DIR not set; skipping Gallery PNG export")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	export := func(name string, w, h float32, build func()) {
		tt := ui.NewTesterWith(build, w, h, ui.TesterOptions{})
		tt.Frame()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: nil image", name)
		}
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("%s: create: %v", name, err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatalf("%s: encode: %v", name, err)
		}
		f.Close()
	}

	light := tokens.LightTokens()
	dark := tokens.DarkTokens()

	// Slice 01: Dilution 4 densities
	dilSt := NewSceneCardState(asterviz.NewDilutionGalleryScene())
	export("slice01_dilution_4levels_light.png", 960, 980, func() {
		RenderRatioGalleryComparison(light, dilSt, false)
	})
	export("slice01_dilution_4levels_dark.png", 960, 980, func() {
		RenderRatioGalleryComparison(dark, dilSt, false)
	})
	export("slice01_dilution_mobile_402x874.png", 402, 1080, func() {
		RenderRatioGalleryComparison(light, dilSt, true)
	})

	// Slice 02: Sample & marker allocation 4 densities
	allocSt := NewSceneCardState(asterviz.NewAllocationGalleryScene())
	export("slice02_allocation_4levels_light.png", 960, 1180, func() {
		RenderAllocationGalleryComparison(light, allocSt, false)
	})
	export("slice02_allocation_4levels_dark.png", 960, 1180, func() {
		RenderAllocationGalleryComparison(dark, allocSt, false)
	})
	export("slice02_allocation_mobile_402x874.png", 402, 1280, func() {
		RenderAllocationGalleryComparison(light, allocSt, true)
	})

	// Slice 03: Mixed-density Layer 4 Scientific Manuscript
	timeline := asterviz.DefaultStainingTimeline()
	export("slice03_manuscript_desktop_light.png", 960, 820, func() {
		RenderManuscriptStep(light, false, 960, dilSt, allocSt, timeline)
	})
	export("slice03_manuscript_desktop_dark.png", 960, 820, func() {
		RenderManuscriptStep(dark, false, 960, dilSt, allocSt, timeline)
	})
	export("slice03_manuscript_mobile_402x874.png", 402, 874, func() {
		RenderManuscriptStep(light, true, 402, dilSt, allocSt, timeline)
	})

	// Slice 04: Multi-component mix 4 densities
	multiSt := NewSceneCardState(asterviz.NewMultiComponentGalleryScene())
	export("slice04_multicomp_4levels_light.png", 960, 1020, func() {
		RenderMultiCompGalleryComparison(light, multiSt, false)
	})
	export("slice04_multicomp_4levels_dark.png", 960, 1020, func() {
		RenderMultiCompGalleryComparison(dark, multiSt, false)
	})
	export("slice04_multicomp_mobile_402x874.png", 402, 1100, func() {
		RenderMultiCompGalleryComparison(light, multiSt, true)
	})

	// Slice 05: Serial dilution ladder 4 densities
	ladderSt := NewSceneCardState(asterviz.NewDilutionLadderGalleryScene())
	export("slice05_ladder_4levels_light.png", 960, 960, func() {
		RenderLadderGalleryComparison(light, ladderSt, false)
	})
	export("slice05_ladder_4levels_dark.png", 960, 960, func() {
		RenderLadderGalleryComparison(dark, ladderSt, false)
	})
	export("slice05_ladder_mobile_402x874.png", 402, 1140, func() {
		RenderLadderGalleryComparison(light, ladderSt, true)
	})

	// Slice 06: 96-well plate 4 densities
	plateSt := NewSceneCardState(asterviz.NewPlateGalleryScene())
	export("slice06_plate_4levels_light.png", 960, 1040, func() {
		RenderPlateGalleryComparison(light, plateSt, false)
	})
	export("slice06_plate_4levels_dark.png", 960, 1040, func() {
		RenderPlateGalleryComparison(dark, plateSt, false)
	})
	export("slice06_plate_mobile_402x874.png", 402, 1100, func() {
		RenderPlateGalleryComparison(light, plateSt, true)
	})

	// Slice 07: Standard curve 4 densities
	curveSt := NewSceneCardState(asterviz.NewStandardCurveGalleryScene())
	export("slice07_curve_4levels_light.png", 960, 980, func() {
		RenderCurveGalleryComparison(light, curveSt, false)
	})
	export("slice07_curve_4levels_dark.png", 960, 980, func() {
		RenderCurveGalleryComparison(dark, curveSt, false)
	})
	export("slice07_curve_mobile_402x874.png", 402, 1060, func() {
		RenderCurveGalleryComparison(light, curveSt, true)
	})
}

func TestSlice04_MultiComponentInteractive(t *testing.T) {
	st := NewSceneCardState(asterviz.NewMultiComponentGalleryScene())
	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		RenderMultiCompGalleryComparison(tok, st, false)
	}, 960, 1020, ui.TesterOptions{})
	tt.Frame()
	if !tt.HasText("5.00 mL") || !tt.HasText("Triton X-100 10%") {
		t.Fatalf("expected 5.00 mL multi-component readouts, got %v", tt.Texts())
	}
	if err := tt.Click("Increase Mix Volume"); err != nil {
		t.Fatalf("click Increase Mix Volume: %v", err)
	}
	tt.Frame()
	if !tt.HasText("6.00 mL") {
		t.Fatalf("expected 6.00 mL across all levels after + click, got %v", tt.Texts())
	}
}

func TestSlice05_DilutionLadderInteractive(t *testing.T) {
	st := NewSceneCardState(asterviz.NewDilutionLadderGalleryScene())
	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		RenderLadderGalleryComparison(tok, st, false)
	}, 960, 960, ui.TesterOptions{})
	tt.Frame()
	if !tt.HasText("100.0 μM") || !tt.HasText("3.12 μM") {
		t.Fatalf("expected 2x 6-step ladder readouts, got %v", tt.Texts())
	}
	if err := tt.Click("10×"); err != nil {
		t.Fatalf("click 10x: %v", err)
	}
	tt.Frame()
	if !tt.HasText("10.0 μM") || !tt.HasText("0.100 μM") {
		t.Fatalf("expected 10x ladder recompute, got %v", tt.Texts())
	}
}

func TestSlice06_PlateSpaceInteractive(t *testing.T) {
	st := NewSceneCardState(asterviz.NewPlateGalleryScene())
	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		RenderPlateGalleryComparison(tok, st, false)
	}, 960, 1040, ui.TesterOptions{})
	tt.Frame()
	if !tt.HasText("16 / 96 wells") {
		t.Fatalf("expected 16 / 96 wells, got %v", tt.Texts())
	}
	if err := tt.Click("Increase Plate Reps"); err != nil {
		t.Fatalf("click Increase Plate Reps: %v", err)
	}
	tt.Frame()
	if !tt.HasText("20 / 96 wells") {
		t.Fatalf("expected 20 / 96 wells after + click, got %v", tt.Texts())
	}
	if err := tt.Click("Select B2"); err != nil {
		t.Fatalf("click Select B2: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Selected B2 · Low · Rep 2/5") || !tt.HasText("20 / 96 wells") {
		t.Fatalf("expected B2 selection without mutating 20 wells, got %v", tt.Texts())
	}
}

func TestSlice07_StandardCurveInteractive(t *testing.T) {
	st := NewSceneCardState(asterviz.NewStandardCurveGalleryScene())
	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		RenderCurveGalleryComparison(tok, st, false)
	}, 960, 980, ui.TesterOptions{})
	tt.Frame()
	if !tt.HasText("0.48") {
		t.Fatalf("expected initial OD 0.48, got %v", tt.Texts())
	}
	if err := tt.Click("Increase Unknown OD"); err != nil {
		t.Fatalf("click Increase Unknown OD: %v", err)
	}
	tt.Frame()
	if !tt.HasText("0.53") {
		t.Fatalf("expected updated OD 0.53 across levels, got %v", tt.Texts())
	}
}
