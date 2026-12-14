package vizui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestWave1Storybook_InteractiveAndGoldenValues(t *testing.T) {
	st, tok := NewWave1StorybookState(), tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(16), s.Gap(16)).Children(func() {
			RenderWave1GroupsComponent(tok, st, "Run", false)
			RenderWave1PlateComponent(tok, st, "Run", "M", false)
			RenderWave1CellSeedingComponent(tok, st, "Run", false)
			RenderWave1RatioComponent(tok, st, "Run", false)
		})
	}, 1200, 1400, ui.TesterOptions{})
	tt.Frame()

	// Draft state BEFORE cell count: MUST show waiting state and MUST NOT show 132.0 uL stock yet!
	if !tt.HasText("Waiting for Count") || !tt.HasText("Draft (Waiting Count)") {
		t.Fatalf("expected draft waiting-for-count state: %v", tt.Texts())
	}
	if tt.HasText("132.0 µL stock + 2.508 mL media = 2.640 mL") {
		t.Fatalf("must not display stock/media split before actual cell count is recorded")
	}

	// Switch to Editing mode briefly for Enter Cell Count in Run state and Increase Groups
	if err := tt.Click("Enter cell count 100"); err != nil {
		t.Fatalf("click enter count: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Ready") || !tt.HasText("1.0×10⁶ cells/mL · viability 95%") {
		t.Fatalf("expected ready count state after cell count entry: %v", tt.Texts())
	}

	// Verify all 11 W1-Golden values appear cleanly
	for _, value := range []string{"12", "24", "3", "27", "132,000", "2.640 mL", "132.0 µL", "2.508 mL", "2.970 mL", "297.0 µL", "2.673 mL"} {
		if !tt.HasText(value) {
			t.Errorf("missing golden value %q in screen text %v", value, tt.Texts())
		}
	}

	// Test manual pin preservation & Diff Preview under Editing mode
	editSt := NewWave1StorybookState()
	ttEdit := ui.NewTesterWith(func() {
		RenderWave1PlateComponent(tok, editSt, "Editing", "M", false)
	}, 1000, 500, ui.TesterOptions{})
	ttEdit.Frame()
	if err := ttEdit.Click("Increase Groups"); err != nil {
		t.Fatalf("click Increase Groups: %v", err)
	}
	ttEdit.Frame()
	if !editSt.ShowDiff || !editSt.Pinned["B2"] || !editSt.Pinned["B3"] || !editSt.Pinned["B4"] || !ttEdit.HasText("Diff Preview") {
		t.Fatalf("group expansion must preserve pinned wells and show diff preview: %v", ttEdit.Texts())
	}

	// Test invalid simple dilution error does NOT display valid volumes
	errSt := NewWave1StorybookState()
	errSt.SimpleDilutionError = true
	ttErr := ui.NewTesterWith(func() {
		RenderWave1RatioComponent(tok, errSt, "Editing", false)
	}, 1000, 260, ui.TesterOptions{})
	ttErr.Frame()
	if !ttErr.HasText("Invalid simple dilution") || ttErr.HasText("297.0 µL + 2.673 mL = 2.970 mL") {
		t.Fatalf("invalid simple dilution must show error and hide valid volume output: %v", ttErr.Texts())
	}
}

func TestWave1Storybook_ExportScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERVIZ_EXPORT_DIR")
	if outDir == "" {
		t.Skip("ASTERVIZ_EXPORT_DIR not set; skipping Wave 1 PNG export")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	tok := tokens.LightTokens()
	export := func(name string, w, h float32, build func()) {
		t.Helper()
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
		if err := f.Close(); err != nil {
			t.Fatalf("%s: close: %v", name, err)
		}
	}

	readySt := NewWave1StorybookState()
	readySt.EnterCellCount(100)

	export("w1_storybook_golden_desktop.png", 1120, 1280, func() { RenderWave1GoldenManuscript(tok, readySt, false) })
	export("w1_storybook_golden_mobile.png", 402, 1680, func() { RenderWave1GoldenManuscript(tok, readySt, true) })
	export("w1_storybook_blank_browser.png", 1040, 760, func() {
		ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(20), s.Gap(16)).Children(func() {
			RenderWave1ComponentBrowser(tok, false)
			blank := NewWave1StorybookState()
			blank.Lifecycle = W1StateBlank
			RenderWave1PlateComponent(tok, blank, "Blank", "M", false)
		})
	})
	export("w1_storybook_plate_edit_run.png", 1120, 740, func() {
		ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(20), s.Gap(20)).Children(func() {
			editSt := NewWave1StorybookState()
			RenderWave1PlateComponent(tok, editSt, "Editing", "M", false)
			runSt := NewWave1StorybookState()
			runSt.EnterCellCount(100)
			runSt.Anomalies["C3"] = true
			RenderWave1PlateComponent(tok, runSt, "Run", "M", false)
		})
	})
	export("w1_storybook_seeding_ratio_states.png", 1120, 920, func() {
		ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(20), s.Gap(16)).Children(func() {
			waiting := NewWave1StorybookState()
			RenderWave1CellSeedingComponent(tok, waiting, "Design", false)
			RenderWave1CellSeedingComponent(tok, readySt, "Run", false)
			RenderWave1RatioComponent(tok, readySt, "Design", false)
			invalid := NewWave1StorybookState()
			invalid.SimpleDilutionError = true
			RenderWave1RatioComponent(tok, invalid, "Design", false)
		})
	})
}
