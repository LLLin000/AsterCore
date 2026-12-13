package vizui

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestRC1_CoauthorNestedEditPaletteBindUndoAndCallback(t *testing.T) {
	sc := buildV23CoauthorManuscriptScene()
	st := NewSceneCardState(sc)

	var snapshots []string
	st.OnSceneMutated = func(sceneID, snapshotJSON string) error {
		if sceneID != sc.SceneID {
			t.Fatalf("unexpected sceneID %q", sceneID)
		}
		snapshots = append(snapshots, snapshotJSON)
		return nil
	}

	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		RenderCoauthorSheet(tok, st, false, 960)
	}, 960, 760, ui.TesterOptions{})
	tt.Frame()

	// Calm reading mode: zero toolbars initially.
	if tt.HasText("Save Text") || tt.HasText("+ Insert") || tt.HasText("Undo") {
		t.Fatalf("expected calm reading mode initially, got %v", tt.Texts())
	}

	// Select nested child note_sci inside aside_1.
	if err := tt.Click("Edit note_sci"); err != nil {
		t.Fatalf("click Edit note_sci: %v", err)
	}
	tt.Frame()

	if !tt.HasText("aside_1 > note_sci (margin_note)") {
		t.Fatalf("expected breadcrumb for nested node, got %v", tt.Texts())
	}

	// Inline label/text edit via EditLabelDraft + Save Text.
	st.EditLabelDraft.Set("Updated margin guidance at 4C")
	if err := tt.Click("Save Text"); err != nil {
		t.Fatalf("click Save Text: %v", err)
	}
	tt.Frame()

	if !tt.HasText("Updated margin guidance at 4C") {
		t.Fatalf("expected updated label in UI, got %v", tt.Texts())
	}
	if len(snapshots) == 0 || !strings.Contains(snapshots[len(snapshots)-1], "Updated margin guidance at 4C") {
		t.Fatalf("expected OnSceneMutated snapshot to contain updated text, got %d snapshots", len(snapshots))
	}

	// Open Component Palette Insert and insert a Readout.
	if err := tt.Click("+ Insert"); err != nil {
		t.Fatalf("click + Insert: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Readout") || !tt.HasText("Geometry Canvas") || !tt.HasText("Number Input") {
		t.Fatalf("expected insert palette items, got %v", tt.Texts())
	}
	prevSnaps := len(snapshots)
	if err := tt.Click("Readout"); err != nil {
		t.Fatalf("click Readout: %v", err)
	}
	tt.Frame()
	if len(snapshots) <= prevSnaps {
		t.Fatalf("expected OnSceneMutated after palette insert")
	}
	if !strings.Contains(snapshots[len(snapshots)-1], `"type":"readout"`) && !strings.Contains(snapshots[len(snapshots)-1], `"type": "readout"`) {
		t.Fatalf("expected inserted readout in snapshot, got %s", snapshots[len(snapshots)-1])
	}

	// Select tl_1 and test data rebinding via Bind switcher.
	if err := tt.Click("Edit tl_1"); err != nil {
		t.Fatalf("click Edit tl_1: %v", err)
	}
	tt.Frame()
	prevSnaps = len(snapshots)
	if err := tt.Click("Bind: $data.steps"); err != nil {
		t.Fatalf("click Bind switcher: %v", err)
	}
	tt.Frame()
	if len(snapshots) <= prevSnaps {
		t.Fatalf("expected OnSceneMutated after rebind")
	}

	// Undo -> Redo should both fire OnSceneMutated.
	prevSnaps = len(snapshots)
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("click Undo: %v", err)
	}
	tt.Frame()
	if len(snapshots) <= prevSnaps {
		t.Fatalf("expected OnSceneMutated after Undo")
	}

	prevSnaps = len(snapshots)
	if err := tt.Click("Redo"); err != nil {
		t.Fatalf("click Redo: %v", err)
	}
	tt.Frame()
	if len(snapshots) <= prevSnaps {
		t.Fatalf("expected OnSceneMutated after Redo")
	}
}

func TestRC1_QuantitativeGeometryCanvasLightAndDark(t *testing.T) {
	quantData := asterviz.GeometryCanvasData{
		Title:          "Microfluidic Chamber (Quantitative)",
		Caption:        "100 x 60 mm physical footprint",
		AspectRatio:    100.0 / 60.0,
		MaxWidth:       460,
		ScaleMode:      "quantitative",
		PhysicalWidth:  100,
		PhysicalHeight: 60,
		PhysicalUnit:   "mm",
		Shapes: []asterviz.GeometryShape{
			{ID: "chamber", Kind: "rect", X: 10, Y: 10, W: 80, H: 40, Tone: 0, FillAlpha: 0.12, Label: "Chamber"},
			{ID: "well_a", Kind: "circle", X: 25, Y: 30, R: 6, Tone: 1, FillAlpha: 0.35, Label: "A"},
			{ID: "oval_b", Kind: "ellipse", X: 55, Y: 22, W: 16, H: 16, Tone: 2, FillAlpha: 0.25},
			{ID: "tri", Kind: "polygon", Points: [][2]float64{{40, 15}, {48, 25}, {36, 25}}, Tone: 3, FillAlpha: 0.2},
			{ID: "flow", Kind: "polyline", Points: [][2]float64{{15, 30}, {35, 30}, {55, 30}}, Tone: 1},
			{ID: "axis", Kind: "line", X: 10, Y: 52, X2: 90, Y2: 52, Tone: 3, Dashed: true},
			{ID: "arr1", Kind: "arrow", AnchorID: "well_a", TargetAnchor: "right", X2: 55, Y2: 30, Tone: 0},
			{ID: "lead1", Kind: "leader", AnchorID: "chamber", TargetAnchor: "top", X2: 68, Y2: 5, Label: "Inlet", Tone: 0},
			{Kind: "scale_bar", X: 12, Y: 55, ScaleLength: 20, Label: "20 mm"},
			{Kind: "text", X: 72, Y: 44, Label: "Outlet"},
		},
	}

	for _, tc := range []struct {
		name string
		tok  tokens.Tokens
		dark bool
	}{
		{name: "light", tok: tokens.LightTokens(), dark: false},
		{name: "dark", tok: tokens.DarkTokens(), dark: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTesterWith(func() {
				RenderGeometryCanvas(tc.tok, quantData, false)
			}, 520, 380, ui.TesterOptions{Dark: tc.dark})
			tt.Frame()

			if !tt.HasText("Quantitative · mm") {
				t.Fatalf("%s: expected quantitative mode pill, got %v", tc.name, tt.Texts())
			}
			if !tt.HasText("Microfluidic Chamber (Quantitative)") {
				t.Fatalf("%s: expected title, got %v", tc.name, tt.Texts())
			}
			if tt.Image() == nil {
				t.Fatalf("%s: expected non-nil rendered image", tc.name)
			}
		})
	}

	// Schematic mode pill check
	schemData := asterviz.GeometryCanvasData{
		Title:     "Schematic Flow",
		ScaleMode: "schematic",
		Shapes: []asterviz.GeometryShape{
			{ID: "box1", Kind: "rect", X: 0.1, Y: 0.2, W: 0.3, H: 0.4, Tone: 0},
			{Kind: "scale_bar", X: 0.1, Y: 0.85, W: 0.2, Label: "10 mm"},
		},
	}
	ttSchem := ui.NewTesterWith(func() {
		RenderGeometryCanvas(tokens.LightTokens(), schemData, false)
	}, 480, 340, ui.TesterOptions{})
	ttSchem.Frame()
	if !ttSchem.HasText("Schematic · Not to scale") {
		t.Fatalf("expected schematic mode pill, got %v", ttSchem.Texts())
	}
}

func TestFormatBoundValuePlainIDs(t *testing.T) {
	sc := &asterviz.InteractiveScene{
		Inputs: map[string]asterviz.InputDecl{
			"in_vol": {ID: "in_vol", Value: 25, Unit: "mL"},
		},
		State: map[string]asterviz.StateDecl{
			"st_conc": {ID: "st_conc", Value: 12.5, Unit: "mM"},
		},
		Derived: []asterviz.DerivedResult{
			{ID: "d_u1", Value: 3.125, Formatted: "3.13 U/mL"},
		},
	}

	if got := formatBoundValue(sc, "d_u1"); got != "3.13 U/mL" {
		t.Fatalf("plain derived ID = %q, want %q", got, "3.13 U/mL")
	}
	if got := formatBoundValue(sc, "$derived.d_u1"); got != "3.13 U/mL" {
		t.Fatalf("prefixed derived ID = %q, want %q", got, "3.13 U/mL")
	}
	if got := formatBoundValue(sc, "in_vol"); got != "25" {
		t.Fatalf("plain input ID = %q, want %q", got, "25")
	}
	if got := formatBoundValue(sc, "$inputs.in_vol"); got != "25" {
		t.Fatalf("prefixed input ID = %q, want %q", got, "25")
	}
	if got := formatBoundValue(sc, "st_conc"); got != "12.5" {
		t.Fatalf("plain state ID = %q, want %q", got, "12.5")
	}
	if got := formatBoundValue(sc, "literal_text"); got != "literal_text" {
		t.Fatalf("literal = %q, want %q", got, "literal_text")
	}
}
