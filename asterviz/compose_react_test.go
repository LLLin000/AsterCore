package asterviz

import (
	"testing"
)

func TestComposeReact_SampleAndMarkerAllocation(t *testing.T) {
	spec := `{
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
    {"id": "box_cap", "label": "单盒上限 60 张玻片", "expr": "total_slides <= 60", "severity": "warning"}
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
	sc, err := ComposeInteractiveScene("sample-marker-alloc", []byte(spec))
	if err != nil {
		t.Fatalf("ComposeInteractiveScene: %v", err)
	}
	if len(sc.Seqs["samples"]) != 6 || sc.Seqs["samples"][0] != "S01" || sc.Seqs["samples"][5] != "S06" {
		t.Fatalf("unexpected samples seq: %v", sc.Seqs["samples"])
	}
	if sc.Derived[0].Value != 12 || sc.Derived[1].Value != 2 || sc.Derived[2].Value != 14 {
		t.Fatalf("expected 12/2/14, got %+v", sc.Derived)
	}

	// Toggle add_control = false -> 12 / 0 / 12
	if err := sc.PatchState("add_control", false); err != nil {
		t.Fatalf("PatchState(add_control): %v", err)
	}
	if sc.Derived[1].Value != 0 || sc.Derived[2].Value != 12 {
		t.Fatalf("expected 0/12 after add_control=false, got %+v", sc.Derived)
	}

	// Switch marker_count = "3" -> 18 / 0 / 18
	if err := sc.PatchState("marker_count", "3"); err != nil {
		t.Fatalf("PatchState(marker_count): %v", err)
	}
	if sc.Derived[0].Value != 18 || sc.Derived[2].Value != 18 {
		t.Fatalf("expected 18/18 after marker_count=3, got %+v", sc.Derived)
	}

	// Select S03 (ephemeral UI selection)
	if err := sc.PatchState("selected_sample", "S03"); err != nil {
		t.Fatalf("PatchState(selected_sample): %v", err)
	}
	if sc.State["selected_sample"].Value != "S03" {
		t.Fatalf("expected selected_sample=S03, got %v", sc.State["selected_sample"].Value)
	}

	// Invalid enum option rolls back cleanly
	prevRev := sc.Revision
	if err := sc.PatchState("marker_count", "99"); err == nil {
		t.Fatal("expected error for invalid enum option")
	}
	if sc.Revision != prevRev || sc.State["marker_count"].Value != "3" {
		t.Fatalf("expected atomic rollback, got rev=%d val=%v", sc.Revision, sc.State["marker_count"].Value)
	}

	// SnapshotJSON + AsterML lossless round-trip
	snap, err := sc.SnapshotJSON()
	if err != nil {
		t.Fatal(err)
	}
	recomposed, err := ComposeInteractiveScene("sample-marker-alloc", snap)
	if err != nil {
		t.Fatalf("recompose from SnapshotJSON: %v", err)
	}
	if recomposed.Spec.Root != "layout_root" || len(recomposed.Spec.Components) != 10 {
		t.Fatalf("SnapshotJSON dropped root/components: root=%q len=%d", recomposed.Spec.Root, len(recomposed.Spec.Components))
	}

	aml, err := sc.CompileToAsterML()
	if err != nil {
		t.Fatal(err)
	}
	round, err := ParseInteractiveSceneFromAsterML(aml)
	if err != nil {
		t.Fatalf("ParseInteractiveSceneFromAsterML: %v", err)
	}
	if round.Spec.Root != "layout_root" || len(round.Seqs["samples"]) != 6 || round.Derived[0].Value != 18 {
		t.Fatalf("AsterML round-trip mismatch: root=%q samples=%v derived=%+v", round.Spec.Root, round.Seqs["samples"], round.Derived)
	}
}
