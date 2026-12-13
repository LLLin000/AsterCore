package vizui

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const sampleMarkerSpec = `{
  "id": "sample-marker-alloc",
  "title": "样本与检测指标分配",
  "size": "medium",
  "state": [
    {"id": "sample_count", "label": "样本数量", "type": "number", "value": 6, "min": 1, "max": 48, "step": 1},
    {"id": "marker_count", "label": "检测指标数量", "type": "enum", "value": "2", "options": ["1", "2", "3"]},
    {"id": "add_control", "label": "每个检测指标另预留一张独立对照玻片", "type": "bool", "value": true},
    {"id": "selected_sample", "label": "当前选中样本", "type": "selection", "value": "S01", "ephemeral": true}
  ],
  "derived": [
    {"id": "assay_slides", "label": "检测玻片", "expr": "sample_count * marker_count"},
    {"id": "control_slides", "label": "预留对照", "expr": "add_control ? marker_count : 0"},
    {"id": "total_slides", "label": "玻片总数", "expr": "assay_slides + control_slides"},
    {"id": "samples", "label": "样本列表", "kind": "seq", "prefix": "S", "count": "sample_count"}
  ],
  "constraints": [
    {"id": "box_cap", "label": "单盒上限 60 张玻片", "expr": "total_slides \u003c= 60", "severity": "warning"}
  ],
  "root": "layout_root",
  "components": [
    {"id": "layout_root", "type": "column", "relation": "alignment", "children": ["controls", "sample_strip", "kpis"]},
    {"id": "controls", "type": "wrap", "role": "secondary", "children": ["in_samples", "in_markers", "in_ctrl"]},
    {"id": "in_samples", "type": "number_input", "bindings": {"value": "$state.sample_count"}},
    {"id": "in_markers", "type": "segmented", "bindings": {"value": "$state.marker_count"}},
    {"id": "in_ctrl", "type": "checkbox", "label": "每个检测指标另预留一张独立对照玻片", "bindings": {"value": "$state.add_control"}},
    {
      "id": "sample_strip",
      "type": "repeat",
      "role": "primary",
      "from": "$derived.samples",
      "as": "item",
      "layout": "wrap",
      "template": {
        "type": "slide",
        "bindings": {"label": "$item.id", "selected": "$item.id == $state.selected_sample"},
        "on_click": {"set_state": "selected_sample", "value": "$item.id"}
      }
    },
    {"id": "kpis", "type": "grid", "columns": 3, "role": "primary", "children": ["kpi_assay", "kpi_ctrl", "kpi_total"]},
    {"id": "kpi_assay", "type": "readout", "label": "检测玻片", "bindings": {"value": "$derived.assay_slides"}},
    {"id": "kpi_ctrl", "type": "readout", "label": "预留对照", "bindings": {"value": "$derived.control_slides"}},
    {"id": "kpi_total", "type": "readout", "label": "玻片总数", "bindings": {"value": "$derived.total_slides"}}
  ]
}`

func sampleMarkerScene(t *testing.T) *asterviz.InteractiveScene {
	t.Helper()
	sc, err := asterviz.ComposeInteractiveScene("sample-marker-alloc", []byte(sampleMarkerSpec))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	return sc
}

func derivedVal(sc *asterviz.InteractiveScene, id string) float64 {
	for _, d := range sc.Derived {
		if d.ID == id {
			return d.Value
		}
	}
	return -1
}

func TestComposeReact_SampleAndMarkerAllocationUI(t *testing.T) {
	sc := sampleMarkerScene(t)
	st := NewSceneCardState(sc)
	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(12), s.Background(tok.Canvas)).Children(func() {
			RenderInteractiveSceneCard(tok, st, func(string) {})
		})
	}, 640, 760, ui.TesterOptions{})
	tt.Frame()
	if derivedVal(sc, "assay_slides") != 12 || derivedVal(sc, "control_slides") != 2 || derivedVal(sc, "total_slides") != 14 {
		t.Fatalf("initial expected 12/2/14, got assay=%v control=%v total=%v texts=%v", derivedVal(sc, "assay_slides"), derivedVal(sc, "control_slides"), derivedVal(sc, "total_slides"), tt.Texts())
	}
	if !tt.HasText("12") || !tt.HasText("14") || !tt.HasText("S01") || !tt.HasText("S06") {
		t.Fatalf("initial render missing KPI/slides, texts=%v", tt.Texts())
	}
	if err := tt.Click("3"); err != nil {
		t.Fatalf("click segmented 3: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if derivedVal(sc, "assay_slides") != 18 || derivedVal(sc, "control_slides") != 3 || derivedVal(sc, "total_slides") != 21 {
		t.Fatalf("after marker=3 expected 18/3/21, got %v/%v/%v texts=%v", derivedVal(sc, "assay_slides"), derivedVal(sc, "control_slides"), derivedVal(sc, "total_slides"), tt.Texts())
	}
	if err := tt.Click("每个检测指标另预留一张独立对照玻片"); err != nil {
		t.Fatalf("click checkbox: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if derivedVal(sc, "assay_slides") != 18 || derivedVal(sc, "control_slides") != 0 || derivedVal(sc, "total_slides") != 18 {
		t.Fatalf("after checkbox off expected 18/0/18, got %v/%v/%v texts=%v", derivedVal(sc, "assay_slides"), derivedVal(sc, "control_slides"), derivedVal(sc, "total_slides"), tt.Texts())
	}
	// No OnPatch/OnPatchState host is registered: selection is a purely
	// local PatchState (0 LLM / 0 host calls).
	if err := tt.Click("S03"); err != nil {
		t.Fatalf("click S03: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if got := fmt.Sprint(sc.State["selected_sample"].Value); got != "S03" {
		t.Fatalf("expected selected_sample=S03 via local patch, got %q", got)
	}
	if st.OnPatch != nil || st.OnPatchState != nil {
		t.Fatal("expected no host patch handlers (0 LLM calls)")
	}
}

func TestComposeReact_Screenshots(t *testing.T) {
	outDir := os.Getenv("ASTERVIZ_SCREENSHOT_DIR")
	if outDir == "" {
		t.Skip("set ASTERVIZ_SCREENSHOT_DIR to export compose-react screenshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	renderOne := func(name string, w, h int, dark bool) {
		tok := tokens.LightTokens()
		if dark {
			tok = tokens.DarkTokens()
		}
		st := NewSceneCardState(sampleMarkerScene(t))
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Background(tok.Canvas)).Children(func() {
				RenderInteractiveSceneCard(tok, st, func(string) {})
			})
		}, float32(w), float32(h), ui.TesterOptions{})
		tt.Frame()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("Create(%s): %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatalf("png.Encode(%s): %v", name, err)
		}
	}
	renderOne("asterviz_compose_react_light.png", 640, 760, false)
	renderOne("asterviz_compose_react_dark.png", 640, 760, true)
	renderOne("asterviz_compose_react_mobile_402x874.png", 402, 874, false)
}
