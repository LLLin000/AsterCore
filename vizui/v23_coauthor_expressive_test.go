package vizui

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func buildV23CoauthorManuscriptScene() *asterviz.InteractiveScene {
	spec := `{
  "id": "v23-coauthor-doc",
  "title": "Primary Antibody Prep & Timing",
  "data": {
    "stock_lbl": "Antibody stock",
    "dil_lbl": "Buffer",
    "tot_lbl": "Working solution",
    "steps": [
      {"label": "Lysis", "duration_min": 60, "active": true},
      {"label": "Incubation", "duration_min": 720, "active": true},
      {"label": "Readout", "duration_min": 90, "active": false}
    ]
  },
  "state": [
    {"id": "v_tot", "label": "Working", "type": "quantity", "value": 1.92, "unit": "mL"},
    {"id": "d_rat", "label": "Ratio", "type": "number", "value": 200}
  ],
  "root": "sheet",
  "components": [
    {"id": "sheet", "type": "manuscript", "children": ["aside_1", "tl_1"]},
    {"id": "aside_1", "type": "aside", "children": ["ratio_1", "note_sci"]},
    {
      "id": "ratio_1",
      "type": "ratio_bar",
      "kicker": "REAGENT PREPARATION / 01",
      "label": "Antibody master mix",
      "density": "body",
      "bindings": {
        "total": "$state.v_tot",
        "ratio": "$state.d_rat",
        "stock_label": "$data.stock_lbl",
        "diluent_label": "$data.dil_lbl",
        "total_label": "$data.tot_lbl"
      },
      "props": {"layout": "fused"}
    },
    {
      "id": "note_sci",
      "type": "margin_note",
      "kicker": "Lab protocol note",
      "label": "Pre-chill buffer to 4 °C and protect fluorophore-conjugated primary antibody from direct light."
    },
    {"id": "tl_1", "type": "timeline", "label": "实验时间分布", "scale_mode": "proportional", "data_ref": "$data.steps"}
  ]
}`
	sc, _ := asterviz.ComposeInteractiveScene("v23-coauthor-doc", []byte(spec))
	return sc
}

func buildV23Expressive4DomainsScene() *asterviz.InteractiveScene {
	spec := `{
  "id": "v23-4domains",
  "title": "Expressive Unseen Scientific Domains (Generic Geometry & Facet)",
  "data": {
    "multilayer_shapes": [
      {"id": "l4", "kind": "polygon", "points": [[0.14,0.68],[0.54,0.68],[0.64,0.58],[0.24,0.58]], "tone": 3, "fill_alpha": 0.28},
      {"id": "l3", "kind": "polygon", "points": [[0.14,0.54],[0.54,0.54],[0.64,0.44],[0.24,0.44]], "tone": 0, "fill_alpha": 0.28},
      {"id": "l2", "kind": "polygon", "points": [[0.14,0.40],[0.54,0.40],[0.64,0.30],[0.24,0.30]], "tone": 1, "fill_alpha": 0.30},
      {"id": "l1", "kind": "polygon", "points": [[0.14,0.26],[0.54,0.26],[0.64,0.16],[0.24,0.16]], "tone": 2, "fill_alpha": 0.34},
      {"kind": "leader", "anchor_id": "l1", "target_anchor": "right", "x2": 0.72, "y2": 0.20, "label": "GelMA 120 μm", "tone": 2},
      {"kind": "leader", "anchor_id": "l2", "target_anchor": "right", "x2": 0.72, "y2": 0.36, "label": "HAMA 80 μm", "tone": 1},
      {"kind": "leader", "anchor_id": "l3", "target_anchor": "right", "x2": 0.72, "y2": 0.50, "label": "PCL mesh", "tone": 0},
      {"kind": "leader", "anchor_id": "l4", "target_anchor": "right", "x2": 0.72, "y2": 0.64, "label": "Ti6Al4V base", "tone": 3}
    ],
    "zoi_shapes": [
      {"id": "agar", "kind": "circle", "x": 0.45, "y": 0.48, "r": 0.40, "tone": 3, "fill_alpha": 0.08},
      {"id": "z1", "kind": "circle", "x": 0.32, "y": 0.36, "r": 0.14, "tone": 1, "fill_alpha": 0.22},
      {"kind": "circle", "x": 0.32, "y": 0.36, "r": 0.03, "tone": 1, "fill_alpha": 0.85},
      {"id": "z2", "kind": "circle", "x": 0.60, "y": 0.36, "r": 0.08, "tone": 0, "fill_alpha": 0.22},
      {"kind": "circle", "x": 0.60, "y": 0.36, "r": 0.03, "tone": 0, "fill_alpha": 0.85},
      {"id": "z3", "kind": "circle", "x": 0.56, "y": 0.64, "r": 0.17, "tone": 2, "fill_alpha": 0.22},
      {"kind": "circle", "x": 0.56, "y": 0.64, "r": 0.03, "tone": 2, "fill_alpha": 0.85},
      {"kind": "line", "x": 0.18, "y": 0.36, "x2": 0.46, "y2": 0.36, "tone": 1, "stroke_width": 1.2},
      {"kind": "leader", "anchor_id": "z1", "target_anchor": "top", "x2": 0.72, "y2": 0.16, "label": "22 mm zone", "tone": 1},
      {"kind": "scale_bar", "x": 0.10, "y": 0.88, "w": 0.20, "label": "10 mm"}
    ],
    "wb_shapes": [
      {"kind": "rect", "x": 0.14, "y": 0.12, "w": 0.10, "h": 0.70, "tone": 3, "fill_alpha": 0.06},
      {"kind": "rect", "x": 0.28, "y": 0.12, "w": 0.10, "h": 0.70, "tone": 3, "fill_alpha": 0.06},
      {"kind": "rect", "x": 0.42, "y": 0.12, "w": 0.10, "h": 0.70, "tone": 3, "fill_alpha": 0.06},
      {"kind": "rect", "x": 0.56, "y": 0.12, "w": 0.10, "h": 0.70, "tone": 3, "fill_alpha": 0.06},
      {"kind": "rect", "x": 0.70, "y": 0.12, "w": 0.10, "h": 0.70, "tone": 3, "fill_alpha": 0.06},
      {"kind": "rect", "x": 0.15, "y": 0.26, "w": 0.08, "h": 0.05, "tone": 0, "fill_alpha": 0.55},
      {"kind": "rect", "x": 0.29, "y": 0.26, "w": 0.08, "h": 0.05, "tone": 0, "fill_alpha": 0.75},
      {"kind": "rect", "x": 0.43, "y": 0.26, "w": 0.08, "h": 0.05, "tone": 0, "fill_alpha": 0.90},
      {"kind": "rect", "x": 0.57, "y": 0.26, "w": 0.08, "h": 0.05, "tone": 0, "fill_alpha": 0.40},
      {"kind": "rect", "x": 0.71, "y": 0.26, "w": 0.08, "h": 0.05, "tone": 0, "fill_alpha": 0.95},
      {"kind": "rect", "x": 0.15, "y": 0.62, "w": 0.08, "h": 0.05, "tone": 3, "fill_alpha": 0.80},
      {"kind": "rect", "x": 0.29, "y": 0.62, "w": 0.08, "h": 0.05, "tone": 3, "fill_alpha": 0.80},
      {"kind": "rect", "x": 0.43, "y": 0.62, "w": 0.08, "h": 0.05, "tone": 3, "fill_alpha": 0.80},
      {"kind": "rect", "x": 0.57, "y": 0.62, "w": 0.08, "h": 0.05, "tone": 3, "fill_alpha": 0.80},
      {"kind": "rect", "x": 0.71, "y": 0.62, "w": 0.08, "h": 0.05, "tone": 3, "fill_alpha": 0.80},
      {"kind": "text", "x": 0.83, "y": 0.25, "label": "COL2A1 (130 kDa)"},
      {"kind": "text", "x": 0.83, "y": 0.61, "label": "GAPDH (37 kDa)"},
      {"kind": "text", "x": 0.18, "y": 0.86, "label": "L1"},
      {"kind": "text", "x": 0.32, "y": 0.86, "label": "L2"},
      {"kind": "text", "x": 0.46, "y": 0.86, "label": "L3"},
      {"kind": "text", "x": 0.60, "y": 0.86, "label": "L4"},
      {"kind": "text", "x": 0.74, "y": 0.86, "label": "L5"}
    ],
    "trace_a": [
      {"kind": "polyline", "points": [[0.10,0.75],[0.35,0.60],[0.65,0.35],[0.90,0.22]], "tone": 1}
    ],
    "trace_b": [
      {"kind": "polyline", "points": [[0.10,0.72],[0.35,0.48],[0.65,0.30],[0.90,0.28]], "tone": 0}
    ],
    "trace_c": [
      {"kind": "polyline", "points": [[0.10,0.78],[0.35,0.68],[0.65,0.52],[0.90,0.45]], "tone": 2}
    ]
  },
  "root": "grid_root",
  "components": [
    {"id": "grid_root", "type": "grid", "columns": 2, "children": ["dom1", "dom2", "dom3", "dom4"]},
    {"id": "dom1", "type": "overlay", "label": "多层材料结构 · Hydrogel Scaffold", "caption": "Overlay + polygons + semantic anchor leaders", "data_ref": "$data.multilayer_shapes", "props": {"aspect_ratio": 1.65}},
    {"id": "dom2", "type": "overlay", "label": "抑菌圈空间示意 · Kirby-Bauer", "caption": "2D circles + diameter caliper + scale bar", "data_ref": "$data.zoi_shapes", "props": {"aspect_ratio": 1.65}},
    {"id": "dom3", "type": "overlay", "label": "Western Blot 条带规划", "caption": "Generic lane rects + kDa labels (0 dedicated WB code)", "data_ref": "$data.wb_shapes", "props": {"aspect_ratio": 1.65}},
    {"id": "dom4", "type": "facet", "label": "科研追踪分面矩阵", "caption": "Group × Time (Faceted small multiples)", "columns": 3, "children": ["f1", "f2", "f3", "f4", "f5", "f6"]},
    {"id": "f1", "type": "canvas", "data_ref": "$data.trace_a", "props": {"aspect_ratio": 1.4}},
    {"id": "f2", "type": "canvas", "data_ref": "$data.trace_b", "props": {"aspect_ratio": 1.4}},
    {"id": "f3", "type": "canvas", "data_ref": "$data.trace_c", "props": {"aspect_ratio": 1.4}},
    {"id": "f4", "type": "canvas", "data_ref": "$data.trace_b", "props": {"aspect_ratio": 1.4}},
    {"id": "f5", "type": "canvas", "data_ref": "$data.trace_c", "props": {"aspect_ratio": 1.4}},
    {"id": "f6", "type": "canvas", "data_ref": "$data.trace_a", "props": {"aspect_ratio": 1.4}}
  ]
}`
	sc, _ := asterviz.ComposeInteractiveScene("v23-4domains", []byte(spec))
	return sc
}

func TestV23_RealHumanCoauthoringUI(t *testing.T) {
	sc := buildV23CoauthorManuscriptScene()
	st := NewSceneCardState(sc)
	tok := tokens.LightTokens()

	tt := ui.NewTesterWith(func() {
		RenderCoauthorSheet(tok, st, false, 960)
	}, 960, 720, ui.TesterOptions{})
	tt.Frame()

	// Calm reading mode by default: ZERO editing toolbar visible
	if tt.HasText("Move Down") || tt.HasText("+ Note") || tt.HasText("Undo") {
		t.Fatalf("expected calm reading mode without toolbars, got %v", tt.Texts())
	}

	// Real click selects tl_1 -> in-place floating toolbar appears
	if err := tt.Click("Edit tl_1"); err != nil {
		t.Fatalf("click Edit tl_1: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Move Up") || !tt.HasText("+ Note") || !tt.HasText("Remove") {
		t.Fatalf("expected in-place toolbar after selecting tl_1, got %v", tt.Texts())
	}

	// Click + Note -> inserts prose node into InteractiveScene with 0 LLM calls
	if err := tt.Click("+ Note"); err != nil {
		t.Fatalf("click + Note: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Researcher note added in-place") || !tt.HasText("Undo") {
		t.Fatalf("expected inserted note and Undo button, got %v", tt.Texts())
	}

	// Click Undo -> removes inserted note
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("click Undo: %v", err)
	}
	tt.Frame()
	if tt.HasText("Researcher note added in-place") || !tt.HasText("Redo") {
		t.Fatalf("expected Undo to remove inserted note and surface Redo, got %v", tt.Texts())
	}

	// Click Redo -> restores inserted note
	if err := tt.Click("Redo"); err != nil {
		t.Fatalf("click Redo: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Researcher note added in-place") {
		t.Fatalf("expected Redo to restore note, got %v", tt.Texts())
	}

	// Verify SnapshotJSON preserves human-edited component for next LLM turn
	snap, err := sc.SnapshotJSON()
	if err != nil || !strings.Contains(string(snap), "Researcher note added in-place") {
		t.Fatalf("expected human edit in SnapshotJSON, err=%v", err)
	}

	// Click Done -> returns to calm reading mode
	if err := tt.Click("Done"); err != nil {
		t.Fatalf("click Done: %v", err)
	}
	tt.Frame()
	if tt.HasText("Move Up") || tt.HasText("+ Note") {
		t.Fatalf("expected calm reading mode after Done, got %v", tt.Texts())
	}
}

func TestV23_ExpressiveExtensibility_4UnseenDomains(t *testing.T) {
	sc := buildV23Expressive4DomainsScene()
	st := NewSceneCardState(sc)
	tok := tokens.LightTokens()

	tt := ui.NewTesterWith(func() {
		RenderEditorialTree(tok, st, false, 960)
	}, 960, 760, ui.TesterOptions{})
	tt.Frame()

	for _, mustHave := range []string{
		"多层材料结构 · Hydrogel Scaffold",
		"抑菌圈空间示意 · Kirby-Bauer",
		"Western Blot 条带规划",
		"科研追踪分面矩阵",
		"Group × Time (Faceted small multiples)",
	} {
		if !tt.HasText(mustHave) {
			t.Fatalf("expected unseen domain %q, got %v", mustHave, tt.Texts())
		}
	}
}

func TestExportV23Screenshots(t *testing.T) {
	outDir := os.Getenv("ASTERVIZ_V23_EXPORT_DIR")
	if outDir == "" {
		t.Skip("ASTERVIZ_V23_EXPORT_DIR not set")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	export := func(name string, w, h float32, dark bool, build func()) {
		tt := ui.NewTesterWith(build, w, h, ui.TesterOptions{Dark: dark})
		tt.Frame()
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: nil image", name)
		}
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatalf("%s: %v", name, err)
		}
		f.Close()
	}

	// 1. 4 Unseen Scientific Domains (Light + Dark)
	sc4 := buildV23Expressive4DomainsScene()
	st4 := NewSceneCardState(sc4)
	export("v23_expressive_4domains_light.png", 960, 740, false, func() {
		RenderEditorialTree(tokens.LightTokens(), st4, false, 960)
	})
	export("v23_expressive_4domains_dark.png", 960, 740, true, func() {
		RenderEditorialTree(tokens.DarkTokens(), st4, false, 960)
	})

	// 2. Real Human In-Place Co-authoring Toolbar + Proportional Interval Timeline
	scCo := buildV23CoauthorManuscriptScene()
	stCo := NewSceneCardState(scCo)
	stCo.SelectedCompID.Set("tl_1")
	export("v23_coauthor_inplace_toolbar_light.png", 960, 520, false, func() {
		RenderCoauthorSheet(tokens.LightTokens(), stCo, false, 960)
	})

	// 3. Mobile 402x874 Fused Dilution Equation + Margin Note + Interval Timeline
	stMob := NewSceneCardState(buildV23CoauthorManuscriptScene())
	export("v23_mobile_fused_math_402x874.png", 402, 620, false, func() {
		RenderCoauthorSheet(tokens.LightTokens(), stMob, true, 402)
	})
}
