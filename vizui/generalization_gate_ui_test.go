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

func buildV22Scene1_FusedReagentAside() *asterviz.InteractiveScene {
	spec := `{
  "id": "v22-fused-reagent",
  "title": "Master mix",
  "data": {
    "stock_lbl": "Antibody stock",
    "dil_lbl": "Buffer",
    "tot_lbl": "Working solution"
  },
  "state": [
    {"id": "v_total", "label": "Working volume", "type": "quantity", "value": 1.92, "unit": "mL", "min": 0.48, "max": 5.0, "step": 0.24},
    {"id": "d_ratio", "label": "Dilution", "type": "enum", "value": "200", "options": ["100", "200", "500"]}
  ],
  "root": "sheet",
  "components": [
    {"id": "sheet", "type": "manuscript", "children": ["aside_row"]},
    {"id": "aside_row", "type": "aside", "children": ["reagent_fig", "margin_1"]},
    {
      "id": "reagent_fig",
      "type": "ratio_bar",
      "kicker": "REAGENT PREPARATION / 01",
      "label": "Master mix",
      "density": "body",
      "width_mode": "intrinsic",
      "max_width": 640,
      "bindings": {
        "total": "$state.v_total",
        "ratio": "$state.d_ratio",
        "stock_label": "$data.stock_lbl",
        "diluent_label": "$data.dil_lbl",
        "total_label": "$data.tot_lbl"
      },
      "props": {"layout": "fused"}
    },
    {
      "id": "margin_1",
      "type": "margin_note",
      "kicker": "Margin note",
      "label": "Single-source quantitative figure: stock, diluent, and working solution form one equation without repeating numbers."
    }
  ]
}`
	sc, _ := asterviz.ComposeInteractiveScene("v22-fused-reagent", []byte(spec))
	return sc
}

func buildV22Scene2_BiofilmDualBranch() *asterviz.InteractiveScene {
	spec := `{
  "id": "v22-biofilm-dual",
  "title": "生物膜处理与双支路检测",
  "groups": ["HAMA", "+ Van", "+ Lys", "+ Van + Lys"],
  "data": {
    "plate_wells": [
      {"well": "A1", "group": "HAMA", "tone": 0}, {"well": "A2", "group": "HAMA", "tone": 0}, {"well": "A3", "group": "HAMA", "tone": 0},
      {"well": "B1", "group": "+ Van", "tone": 1}, {"well": "B2", "group": "+ Van", "tone": 1}, {"well": "B3", "group": "+ Van", "tone": 1},
      {"well": "C1", "group": "+ Lys", "tone": 2}, {"well": "C2", "group": "+ Lys", "tone": 2}, {"well": "C3", "group": "+ Lys", "tone": 2},
      {"well": "D1", "group": "+ Van + Lys", "tone": 3}, {"well": "D2", "group": "+ Van + Lys", "tone": 3}, {"well": "D3", "group": "+ Van + Lys", "tone": 3}
    ]
  },
  "root": "sheet",
  "components": [
    {"id": "sheet", "type": "manuscript", "children": ["hdr", "grp_top", "branches", "div1", "rel_strip"]},
    {
      "id": "hdr",
      "type": "heading",
      "role": "primary",
      "kicker": "EXPERIMENT DESIGN / BIOFILM",
      "label": "生物膜处理与双支路检测",
      "caption": "同一实验设计下的分组、检测关系与资源规划。"
    },
    {
      "id": "grp_top",
      "type": "group_strip",
      "label": "Treatment groups (2×2 factorial)",
      "caption": "4 groups · 2 parallel branches"
    },
    {"id": "branches", "type": "parallel", "children": ["branch_clsm", "branch_cv"]},
    {
      "id": "branch_clsm",
      "type": "figure",
      "kicker": "01 · Confocal imaging",
      "label": "CLSM · 成像容器与处理组映射",
      "caption": "活死染色 · 独立共聚焦培养皿 (Schematic)",
      "children": ["dish_grid"]
    },
    {"id": "dish_grid", "type": "grid", "columns": 2, "children": ["d1", "d2", "d3", "d4"]},
    {"id": "d1", "type": "dish", "label": "G1", "props": {"tone": 0.0}},
    {"id": "d2", "type": "dish", "label": "G2", "props": {"tone": 1.0}},
    {"id": "d3", "type": "dish", "label": "G3", "props": {"tone": 2.0}},
    {"id": "d4", "type": "dish", "label": "G4", "props": {"tone": 3.0}},
    {
      "id": "branch_cv",
      "type": "figure",
      "kicker": "02 · Biomass readout",
      "label": "Crystal Violet · 96 孔板检测布局",
      "caption": "按处理组组织 OD590 读数 (n = 3)",
      "children": ["cv_plate"]
    },
    {
      "id": "cv_plate",
      "type": "plate",
      "label": "96-well biomass plate",
      "density": "body",
      "width_mode": "intrinsic",
      "max_width": 400,
      "data_ref": "$data.plate_wells"
    },
    {"id": "div1", "type": "divider"},
    {
      "id": "rel_strip",
      "type": "group_strip",
      "label": "Scientific relationships",
      "caption": "4 groups · 2 branches"
    }
  ]
}`
	sc, _ := asterviz.ComposeInteractiveScene("v22-biofilm-dual", []byte(spec))
	return sc
}

func buildV22Scene3_UnseenFreeManuscript() *asterviz.InteractiveScene {
	spec := `{
  "id": "v22-unseen-manuscript",
  "title": "04 · Cytokine Lysis & Quantification",
  "data": {
    "lysis_parts": [
      {"id": "p1", "name": "TRIS-HCl pH 7.4", "stock": "1 M → 50 mM", "fraction": 0.05, "tone": 0},
      {"id": "p2", "name": "NaCl", "stock": "5 M → 150 mM", "fraction": 0.03, "tone": 1},
      {"id": "p3", "name": "EDTA", "stock": "0.5 M → 1 mM", "fraction": 0.002, "tone": 2},
      {"id": "p4", "name": "NP-40", "stock": "10% → 1%", "fraction": 0.10, "tone": 0},
      {"id": "p5", "name": "Glycerol + ddH₂O", "stock": "Balance", "fraction": 0.818, "tone": 3, "solvent": true}
    ],
    "rfu_points": [
      {"conc": 0.1, "signal": 120},
      {"conc": 1.0, "signal": 210},
      {"conc": 10.0, "signal": 1100},
      {"conc": 50.0, "signal": 4850},
      {"conc": 100.0, "signal": 9400}
    ],
    "clinical_wells": [
      {"well": "A1", "group": "Cohort A", "sample": "PT-042", "tone": 0},
      {"well": "A2", "group": "Cohort A", "sample": "PT-042", "tone": 0},
      {"well": "B1", "group": "Cohort B", "sample": "PT-089", "tone": 2},
      {"well": "B2", "group": "Cohort B", "sample": "PT-089", "tone": 2},
      {"well": "B3", "group": "Cohort B", "sample": "PT-089", "tone": 2},
      {"well": "H12", "group": "Blank", "sample": "BLK", "tone": 1}
    ],
    "steps": [
      {"label": "Lysis", "duration_min": 60, "active": true},
      {"label": "Incubation", "duration_min": 720, "active": true},
      {"label": "Readout", "duration_min": 90, "active": false}
    ]
  },
  "state": [
    {"id": "buf_vol", "label": "Buffer volume", "type": "quantity", "value": 10.0, "unit": "mL", "min": 2.0, "max": 50.0, "step": 2.0},
    {"id": "obs_rfu", "label": "Observed RFU", "type": "number", "value": 2950, "min": 100, "max": 9500, "step": 250}
  ],
  "root": "sheet",
  "components": [
    {"id": "sheet", "type": "manuscript", "children": ["hdr", "inline_mix", "div1", "buf_fig", "div2", "dual_data", "div3", "tl"]},
    {"id": "hdr", "type": "heading", "role": "primary", "label": "04 · Cytokine Lysis & Quantification"},
    {"id": "inline_mix", "type": "flow_inline", "children": ["mix_prose", "mix_micro"]},
    {"id": "mix_prose", "type": "prose", "label": "Prepare 5-component RIPA lysis buffer and quantify cytokine RFU against user calibration points."},
    {"id": "mix_micro", "type": "multi_component", "density": "micro", "data_ref": "$data.lysis_parts", "bindings": {"total": "$state.buf_vol"}},
    {"id": "div1", "type": "divider"},
    {"id": "buf_fig", "type": "multi_component", "label": "Custom RIPA Lysis Mix", "density": "compact", "data_ref": "$data.lysis_parts", "bindings": {"total": "$state.buf_vol"}},
    {"id": "div2", "type": "divider"},
    {"id": "dual_data", "type": "series", "children": ["rfu_curve", "clin_plate"]},
    {"id": "rfu_curve", "type": "standard_curve", "label": "Cytokine Fluorescence Curve", "density": "body", "data_ref": "$data.rfu_points", "bindings": {"unknown": "$state.obs_rfu"}, "props": {"x_label": "Cytokine (ng/mL)", "y_label": "RFU", "x_unit": "ng/mL"}},
    {"id": "clin_plate", "type": "plate", "label": "Clinical Sample Layout", "density": "body", "width_mode": "intrinsic", "max_width": 420, "data_ref": "$data.clinical_wells"},
    {"id": "div3", "type": "divider"},
    {"id": "tl", "type": "timeline", "label": "Timing", "scale_mode": "proportional", "data_ref": "$data.steps"}
  ]
}`
	sc, _ := asterviz.ComposeInteractiveScene("v22-unseen-manuscript", []byte(spec))
	return sc
}

func TestGeneralizationGate_UI_DualProjectionAndHumanEdit(t *testing.T) {
	sc := buildV22Scene3_UnseenFreeManuscript()
	st := NewSceneCardState(sc)
	tok := tokens.LightTokens()

	tt := ui.NewTesterWith(func() {
		RenderEditorialTree(tok, st, false, 960)
	}, 960, 960, ui.TesterOptions{})
	tt.Frame()

	// Verify BOTH Micro ("5 components → 10.00 mL") and Compact ("TRIS-HCl pH 7.4") render simultaneously
	// alongside unseen RFU curve, irregular clinical plate (6 / 96 wells), and exact 14.5 h proportional timeline!
	if !tt.HasText("5 components → 10.00 mL") || !tt.HasText("TRIS-HCl pH 7.4 0.50 mL") || !tt.HasText("6 / 96 wells") || !tt.HasText("14.5 h total") || !tt.HasText("Time scale · proportional") {
		t.Fatalf("unexpected unseen manuscript texts: %v", tt.Texts())
	}

	// Patch shared state -> both Micro and Compact update synchronously with 0 LLM calls!
	if err := sc.PatchState("buf_vol", 20.0); err != nil {
		t.Fatalf("PatchState buf_vol: %v", err)
	}
	st.Rev.Set(st.Rev.Peek() + 1)
	tt.Frame()
	if !tt.HasText("5 components → 20.00 mL") || !tt.HasText("TRIS-HCl pH 7.4 1.00 mL") {
		t.Fatalf("expected dual Micro+Compact update to 20.00 mL, got %v", tt.Texts())
	}

	// Human 0-LLM free edit: AddComponent without LLM -> renders immediately!
	if err := sc.AddComponent("sheet", asterviz.ComponentDecl{
		ID:    "human_note",
		Type:  "prose",
		Label: "Added by researcher without LLM",
	}, 1); err != nil {
		t.Fatalf("AddComponent: %v", err)
	}
	st.Rev.Set(st.Rev.Peek() + 1)
	tt.Frame()
	if !tt.HasText("Added by researcher without LLM") {
		t.Fatalf("expected human-added component to render, got %v", tt.Texts())
	}
}

func TestExportV22ComposableEditorialScenes(t *testing.T) {
	outDir := os.Getenv("ASTERVIZ_V22_EXPORT_DIR")
	if outDir == "" {
		t.Skip("ASTERVIZ_V22_EXPORT_DIR not set; skipping V2.2 PNG export")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	export := func(name string, w, h float32, dark bool, mobile bool, sc *asterviz.InteractiveScene) {
		st := NewSceneCardState(sc)
		tok := tokens.LightTokens()
		if dark {
			tok = tokens.DarkTokens()
		}
		tt := ui.NewTesterWith(func() {
			RenderEditorialTree(tok, st, mobile, w)
		}, w, h, ui.TesterOptions{Dark: dark})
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

	s1 := buildV22Scene1_FusedReagentAside()
	export("v22_scene1_fused_reagent_light.png", 960, 320, false, false, s1)
	export("v22_scene1_fused_reagent_dark.png", 960, 320, true, false, s1)
	export("v22_scene1_fused_reagent_mobile_402x874.png", 402, 460, false, true, s1)

	s2 := buildV22Scene2_BiofilmDualBranch()
	export("v22_scene2_biofilm_dual_branch_light.png", 960, 680, false, false, s2)
	export("v22_scene2_biofilm_dual_branch_dark.png", 960, 680, true, false, s2)
	export("v22_scene2_biofilm_dual_branch_mobile_402x874.png", 402, 920, false, true, s2)

	s3 := buildV22Scene3_UnseenFreeManuscript()
	export("v22_scene3_unseen_manuscript_light.png", 960, 720, false, false, s3)
	export("v22_scene3_unseen_manuscript_dark.png", 960, 720, true, false, s3)
	export("v22_scene3_unseen_manuscript_mobile_402x874.png", 402, 1020, false, true, s3)
}
