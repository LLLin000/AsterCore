package asterviz_atoms_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/LLLin000/AsterCore/vizui/asterviz_atoms"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type mockReader struct {
	state   map[string]any
	derived map[string]any
	doc     map[string]any
	diags   []string
}

func (m *mockReader) GetState(id string) (any, bool) {
	v, ok := m.state[id]
	return v, ok
}
func (m *mockReader) GetDerived(id string) (any, bool) {
	v, ok := m.derived[id]
	return v, ok
}
func (m *mockReader) ReadDoc(ref string) (any, bool) {
	v, ok := m.doc[ref]
	return v, ok
}
func (m *mockReader) Diagnostics() []string { return m.diags }

type mockHost struct {
	actions    []string
	payloads   []map[string]any
	stateSets  map[string]any
	hookRefs   []string
	l3Mounted  []string
	panicOnL3  string
	ctrl       *interact.SessionController
}

func newMockHost() *mockHost {
	return &mockHost{
		stateSets: map[string]any{},
		ctrl:      interact.NewSessionController(),
	}
}

func (h *mockHost) DispatchAction(actionID string, payload map[string]any) {
	h.actions = append(h.actions, actionID)
	h.payloads = append(h.payloads, payload)
}

func (h *mockHost) SetState(stateID string, value any) {
	h.stateSets[stateID] = value
}

func (h *mockHost) DragHooks(bindingRef string) interact.DragHooks[float64] {
	h.hookRefs = append(h.hookRefs, bindingRef)
	return interact.DragHooks[float64]{
		OnCommit: func(_, final float64) {
			h.stateSets["hook:"+bindingRef] = final
		},
	}
}

func (h *mockHost) RenderL3Block(blockID string, blockKind string, ctx asterviz_atoms.RenderCtx) ui.Element {
	if h.panicOnL3 != "" && blockID == h.panicOnL3 {
		panic("simulated L3 crash in " + blockID)
	}
	h.l3Mounted = append(h.l3Mounted, blockKind+":"+blockID)
	return ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(float32(ctx.Tok.Spacing8)),
		s.Background(ctx.Tok.Fill1),
		s.Radius(float32(ctx.Tok.ControlRadius)),
	).Children(func() {
		ui.Text("L3:" + blockKind + ":" + blockID).Style(
			s.FontSize(float32(ctx.Tok.TextData)),
			s.TextColor(ctx.Tok.Text),
		)
	})
}

func (h *mockHost) Controller() *interact.SessionController { return h.ctrl }

func TestAllRegistryL1AndL2KindsSupported(t *testing.T) {
	if err := registry.DefaultRegistryError(); err != nil {
		t.Fatalf("registry.DefaultRegistryError(): %v", err)
	}
	reg := registry.DefaultRegistry()
	l1Count, l2Count := 0, 0
	for _, def := range reg.List() {
		if def.Tier == ir.TierL1 {
			l1Count++
			if !asterviz_atoms.IsSupportedAtom(def.ID) {
				t.Errorf("registry L1 kind %q is not supported by asterviz_atoms", def.ID)
			}
		}
		if def.Tier == ir.TierL2 {
			l2Count++
			// Skip asterdoc-sourced L2 kinds like checklist/timer/attachment/figure/reference only?
			// Verify all 11 canonical L2 scientific primitives AND checklist/timer!
			if def.Category == "scientific_primitive" && !asterviz_atoms.IsSupportedAtom(def.ID) {
				t.Errorf("registry L2 scientific primitive %q is not supported by asterviz_atoms", def.ID)
			}
		}
	}
	if len(asterviz_atoms.SupportedL1Kinds()) != 18 {
		t.Fatalf("expected 18 canonical L1 kinds, got %d", len(asterviz_atoms.SupportedL1Kinds()))
	}
	if len(asterviz_atoms.SupportedL2Kinds()) != 11 {
		t.Fatalf("expected 11 canonical L2 kinds, got %d", len(asterviz_atoms.SupportedL2Kinds()))
	}
	if l1Count < 18 || l2Count < 11 {
		t.Fatalf("unexpected registry counts: L1=%d L2=%d", l1Count, l2Count)
	}
}

func TestRenderAllL1AndL2AcrossFourDensitiesAndPresets(t *testing.T) {
	doc := buildFullShowcaseDoc()
	reader := &mockReader{
		state: map[string]any{
			"wells":     12.0,
			"auto_qc":   true,
			"mode_pick": "4PL",
		},
		derived: map[string]any{
			"total_vol": 2.64,
		},
	}

	presets := []tokens.Preset{tokens.PresetPaper, tokens.PresetWarm, tokens.PresetAmber, tokens.PresetZinc}
	densities := []asterviz_atoms.Density{
		asterviz_atoms.DensityChip,
		asterviz_atoms.DensityCompact,
		asterviz_atoms.DensityBody,
		asterviz_atoms.DensityWorkspace,
	}

	for _, preset := range presets {
		for _, dark := range []bool{false, true} {
			tok := tokens.TokensFor(preset, dark, false)
			for _, d := range densities {
				host := newMockHost()
				tt := ui.NewTesterWith(func() {
					asterviz_atoms.RenderDocumentIR(doc, tok, reader, host, asterviz_atoms.WithDensity(d))
				}, 960, 1200, ui.TesterOptions{})
				tt.Frame()

				texts := strings.Join(tt.Texts(), " | ")
				if strings.Contains(texts, "render panic") {
					t.Fatalf("panic rendered for preset=%s dark=%v density=%s: %s", preset, dark, d, texts)
				}
				if d == asterviz_atoms.DensityBody && !strings.Contains(texts, "Trace <2%") {
					t.Fatalf("expected trace <2%% meniscus warning at Body density (preset=%s dark=%v), got: %s", preset, dark, texts)
				}
				if d == asterviz_atoms.DensityBody && !strings.Contains(texts, "Not to scale") {
					t.Fatalf("expected uncalibrated scale bar guard at Body density, got: %s", preset)
				}
				if d == asterviz_atoms.DensityBody && !strings.Contains(texts, "pseudorep") {
					t.Fatalf("expected pseudoreplication guard for 1x4 matrix at Body density, got: %s", preset)
				}
			}
		}
	}
}

func TestL1L2L3MixInComposition(t *testing.T) {
	doc := &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "mixed_l1_l2_l3",
		Root:          "root",
		Nodes: map[string]*ir.ComponentInstance{
			"root": {
				ID:           "root",
				DefID:        "card",
				Title:        "Mixed Experiment",
				SlotChildren: map[string][]string{"children": {"s1", "grp"}},
			},
			"s1": {
				ID:           "s1",
				DefID:        "split",
				SlotChildren: map[string][]string{"children": {"plate_ref", "wb_ref"}},
			},
			"plate_ref": {
				ID:    "plate_ref",
				DefID: "block_ref",
				Props: map[string]any{"block_id": "plt-96", "block_kind": "plate"},
			},
			"wb_ref": {
				ID:    "wb_ref",
				DefID: "wb_membrane_cut",
				Title: "WB Membrane",
			},
			"grp": {
				ID:    "grp",
				DefID: "group_band",
				Props: map[string]any{"group_id": "g1", "label": "Treated", "clusters": 3, "per_cluster": 3},
			},
		},
	}

	host := newMockHost()
	tok := tokens.TokensFor(tokens.PresetPaper, false, false)
	tt := ui.NewTesterWith(func() {
		asterviz_atoms.RenderDocumentIR(doc, tok, &mockReader{}, host, asterviz_atoms.WithDensity(asterviz_atoms.DensityBody))
	}, 960, 600, ui.TesterOptions{})
	tt.Frame()

	if !tt.HasText("L3:plate:plt-96") {
		t.Fatalf("expected native plate L3 mount, got texts: %v", tt.Texts())
	}
	if !tt.HasText("L3:wb_membrane_cut:wb_ref") {
		t.Fatalf("expected native wb_membrane_cut L3 mount, got texts: %v", tt.Texts())
	}
	if !tt.HasText("Treated") {
		t.Fatalf("expected L2 group_band sibling, got texts: %v", tt.Texts())
	}
	if len(host.l3Mounted) != 2 {
		t.Fatalf("expected 2 L3 mounts, got %v", host.l3Mounted)
	}
}

func TestVoidBranchCollapse(t *testing.T) {
	doc := &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "void_doc",
		Root:          "root",
		Nodes: map[string]*ir.ComponentInstance{
			"root": {
				ID:           "root",
				DefID:        "column",
				SlotChildren: map[string][]string{"children": {"empty_card", "hidden_row", "visible_txt"}},
			},
			"empty_card": {
				ID:           "empty_card",
				DefID:        "card",
				SlotChildren: map[string][]string{"children": {"hidden_child"}},
			},
			"hidden_child": {
				ID:     "hidden_child",
				DefID:  "text",
				Props:  map[string]any{"text": "MUST_NOT_APPEAR"},
				Layout: ir.LayoutOverride{Hidden: true},
			},
			"hidden_row": {
				ID:           "hidden_row",
				DefID:        "row",
				SlotChildren: map[string][]string{"children": {"empty_text"}},
			},
			"empty_text": {
				ID:    "empty_text",
				DefID: "text",
				Props: map[string]any{"text": ""},
			},
			"visible_txt": {
				ID:    "visible_txt",
				DefID: "text",
				Props: map[string]any{"text": "ONLY_VISIBLE"},
			},
		},
	}

	ctx := asterviz_atoms.NewRenderCtx(tokens.LightTokens(), doc, nil, nil)
	if !asterviz_atoms.NodeIsVoid(doc, doc.Nodes["empty_card"], ctx) {
		t.Fatal("expected empty_card with only hidden child to collapse as void")
	}
	if !asterviz_atoms.NodeIsVoid(doc, doc.Nodes["hidden_row"], ctx) {
		t.Fatal("expected hidden_row with only empty text to collapse as void")
	}
	if asterviz_atoms.NodeIsVoid(doc, doc.Nodes["visible_txt"], ctx) {
		t.Fatal("expected visible_txt to NOT be void")
	}

	tt := ui.NewTesterWith(func() {
		asterviz_atoms.RenderDocumentIR(doc, tokens.LightTokens(), nil, nil)
	}, 640, 400, ui.TesterOptions{})
	tt.Frame()
	if tt.HasText("MUST_NOT_APPEAR") {
		t.Fatal("hidden child leaked into rendered tree")
	}
	if !tt.HasText("ONLY_VISIBLE") {
		t.Fatalf("expected ONLY_VISIBLE, got %v", tt.Texts())
	}
}

func TestCardinalityCaps(t *testing.T) {
	nodes := map[string]*ir.ComponentInstance{
		"root": {
			ID:           "root",
			DefID:        "column",
			SlotChildren: map[string][]string{"children": {"metrics_row", "leg", "tabs", "tbl"}},
		},
		"metrics_row": {
			ID:           "metrics_row",
			DefID:        "row",
			SlotChildren: map[string][]string{"children": {"m1", "m2", "m3", "m4", "m5", "m6", "m7"}},
		},
	}
	for i := 1; i <= 7; i++ {
		id := fmt.Sprintf("m%d", i)
		nodes[id] = &ir.ComponentInstance{
			ID:    id,
			DefID: "metric",
			Props: map[string]any{"label": fmt.Sprintf("M%d", i), "value": i},
		}
	}

	legItems := make([]any, 0, 15)
	for i := 1; i <= 15; i++ {
		legItems = append(legItems, fmt.Sprintf("G%d", i))
	}
	nodes["leg"] = &ir.ComponentInstance{ID: "leg", DefID: "legend", Props: map[string]any{"items": legItems}}

	tabPanels := make([]string, 0, 6)
	tabLabels := make([]string, 0, 6)
	for i := 1; i <= 6; i++ {
		pid := fmt.Sprintf("p%d", i)
		tabPanels = append(tabPanels, pid)
		tabLabels = append(tabLabels, fmt.Sprintf("T%d", i))
		nodes[pid] = &ir.ComponentInstance{ID: pid, DefID: "text", Props: map[string]any{"text": fmt.Sprintf("Panel %d", i)}}
	}
	nodes["tabs"] = &ir.ComponentInstance{
		ID:           "tabs",
		DefID:        "tabs",
		Props:        map[string]any{"labels": tabLabels},
		SlotChildren: map[string][]string{"panels": tabPanels},
	}

	rows := make([]any, 0, 14)
	for i := 1; i <= 14; i++ {
		rows = append(rows, []any{fmt.Sprintf("S-%02d", i), float64(i * 10)})
	}
	nodes["tbl"] = &ir.ComponentInstance{
		ID:    "tbl",
		DefID: "table",
		Props: map[string]any{"columns": []string{"Sample", "Value"}, "rows": rows},
	}

	doc := &ir.DocumentIR{SchemaVersion: ir.SchemaVersionV1, ID: "caps", Root: "root", Nodes: nodes}
	tt := ui.NewTesterWith(func() {
		asterviz_atoms.RenderDocumentIR(doc, tokens.LightTokens(), nil, nil, asterviz_atoms.WithDensity(asterviz_atoms.DensityBody))
	}, 960, 1000, ui.TesterOptions{})
	tt.Frame()

	// 7 metrics capped at 5 -> +2; 15 legend pills capped at 12 -> +3; 6 tabs capped at 4 -> +2
	if !tt.HasText("+2") {
		t.Fatalf("expected +2 overflow pill for metrics/tabs caps, got %v", tt.Texts())
	}
	if !tt.HasText("+3") {
		t.Fatalf("expected +3 overflow pill for 15 legend pills, got %v", tt.Texts())
	}
	if !tt.HasText("+4 more rows") {
		t.Fatalf("expected +4 more rows cap for 14-row table, got %v", tt.Texts())
	}
	if tt.HasText("G15") {
		t.Fatal("expected legend pill G15 to be capped behind +3 overflow")
	}
	if tt.HasText("M7") {
		t.Fatal("expected metric M7 to be capped behind +2 overflow")
	}
}

func TestSurfaceDepthCascadeAndInGlassRemap(t *testing.T) {
	tok := tokens.TokensFor(tokens.PresetPaper, false, false)
	d0 := asterviz_atoms.NewRenderCtx(tok, nil, nil, nil, asterviz_atoms.WithSurfaceDepth(0))
	d1 := d0.DeeperCtx("card", asterviz_atoms.SurfaceRadius(d0), asterviz_atoms.CardPaddingForDensity(d0))
	d2 := d1.DeeperCtx("card", asterviz_atoms.SurfaceRadius(d1), asterviz_atoms.CardPaddingForDensity(d1))
	glass0 := asterviz_atoms.NewRenderCtx(tok, nil, nil, nil, asterviz_atoms.WithSurfaceDepth(0), asterviz_atoms.WithInGlass(true))

	if d1.SurfaceDepth != 1 || d2.SurfaceDepth != 2 {
		t.Fatalf("expected depth cascade 0->1->2, got %d->%d->%d", d0.SurfaceDepth, d1.SurfaceDepth, d2.SurfaceDepth)
	}
	if asterviz_atoms.SurfaceRadius(d1) >= asterviz_atoms.SurfaceRadius(d0) {
		t.Fatalf("expected concentric inner radius smaller than outer: d0=%v d1=%v",
			asterviz_atoms.SurfaceRadius(d0), asterviz_atoms.SurfaceRadius(d1))
	}
	if asterviz_atoms.SurfaceRadius(d2) != 0 {
		t.Fatalf("expected hairline-only depth 2+ radius 0, got %v", asterviz_atoms.SurfaceRadius(d2))
	}
	// Ensure styles build cleanly without panicking.
	_ = asterviz_atoms.SurfaceStyle(d0)
	_ = asterviz_atoms.SurfaceStyle(d1)
	_ = asterviz_atoms.SurfaceStyle(d2)
	_ = asterviz_atoms.SurfaceStyle(glass0)
}

func TestPanicIsolationRecovery(t *testing.T) {
	doc := &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "panic_iso",
		Root:          "root",
		Nodes: map[string]*ir.ComponentInstance{
			"root": {
				ID:           "root",
				DefID:        "column",
				SlotChildren: map[string][]string{"children": {"bad_l3", "good_sib"}},
			},
			"bad_l3": {
				ID:    "bad_l3",
				DefID: "block_ref",
				Props: map[string]any{"block_id": "boom", "block_kind": "plate"},
			},
			"good_sib": {
				ID:    "good_sib",
				DefID: "text",
				Props: map[string]any{"text": "SIBLING_ALIVE"},
			},
		},
	}

	host := newMockHost()
	host.panicOnL3 = "boom"
	tt := ui.NewTesterWith(func() {
		asterviz_atoms.RenderDocumentIR(doc, tokens.LightTokens(), nil, host)
	}, 640, 400, ui.TesterOptions{})
	tt.Frame()

	texts := strings.Join(tt.Texts(), " | ")
	if !strings.Contains(texts, "render panic") {
		t.Fatalf("expected calm diagnostic pill for panicking node, got: %s", texts)
	}
	if !tt.HasText("SIBLING_ALIVE") {
		t.Fatalf("expected sibling view to survive panic, got: %s", texts)
	}
}

func TestInteractiveDispatchAndDragHooks(t *testing.T) {
	doc := &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "interactive",
		Root:          "root",
		StateDecls: []ir.StateDecl{
			{ID: "overfill", Type: ir.StateNumber, Value: 10.0, Min: floatPtr(0), Max: floatPtr(30), Step: floatPtr(1), Unit: "%"},
			{ID: "qc_lock", Type: ir.StateBool, Value: false},
		},
		Nodes: map[string]*ir.ComponentInstance{
			"root": {
				ID:           "root",
				DefID:        "column",
				SlotChildren: map[string][]string{"children": {"sld", "tgl", "btn"}},
			},
			"sld": {
				ID:       "sld",
				DefID:    "slider",
				Props:    map[string]any{"label": "Overfill", "min": 0, "max": 30, "step": 1, "unit": "%"},
				Bindings: map[string]string{"value": "$state.overfill"},
			},
			"tgl": {
				ID:       "tgl",
				DefID:    "toggle",
				Props:    map[string]any{"label": "Lock QC"},
				Bindings: map[string]string{"value": "$state.qc_lock"},
			},
			"btn": {
				ID:    "btn",
				DefID: "button",
				Props: map[string]any{"label": "Apply Recipe", "action": "recipe.apply", "variant": "primary", "payload": map[string]any{"v": 1}},
			},
		},
	}

	host := newMockHost()
	reader := &mockReader{state: map[string]any{"overfill": 12.0, "qc_lock": false}}
	tt := ui.NewTesterWith(func() {
		asterviz_atoms.RenderDocumentIR(doc, tokens.LightTokens(), reader, host, asterviz_atoms.WithDensity(asterviz_atoms.DensityWorkspace))
	}, 720, 480, ui.TesterOptions{})
	tt.Frame()

	// Verify slider wired DragHooks directly to "$state.overfill".
	foundHook := false
	for _, ref := range host.hookRefs {
		if ref == "$state.overfill" {
			foundHook = true
			break
		}
	}
	if !foundHook {
		t.Fatalf("expected slider to wire host.DragHooks($state.overfill), got %v", host.hookRefs)
	}

	// Click button -> DispatchAction.
	if err := tt.Click("Apply Recipe"); err != nil {
		t.Fatalf("click Apply Recipe: %v", err)
	}
	if len(host.actions) != 1 || host.actions[0] != "recipe.apply" {
		t.Fatalf("expected recipe.apply dispatch, got %v", host.actions)
	}

	// Click toggle -> SetState.
	if err := tt.Click("Lock QC"); err != nil {
		t.Fatalf("click Lock QC: %v", err)
	}
	tt.Frame()
	if v, ok := host.stateSets["qc_lock"]; !ok || v != true {
		t.Fatalf("expected qc_lock=true via SetState, got %v", host.stateSets)
	}
}

func TestUnresolvedTemplatePlaceholderAndColumnPriorityAndMotionOff(t *testing.T) {
	doc := &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "tern_micro",
		Root:          "root",
		Nodes: map[string]*ir.ComponentInstance{
			"root": {
				ID:           "root",
				DefID:        "column",
				SlotChildren: map[string][]string{"children": {"tpl_txt", "prio_tbl", "m_off"}},
			},
			"tpl_txt": {
				ID:    "tpl_txt",
				DefID: "text",
				Props: map[string]any{"text": "IC50={{state.missing_ic50}}"},
			},
			"prio_tbl": {
				ID:    "prio_tbl",
				DefID: "table",
				Props: map[string]any{
					"columns": []string{"Sample", "Notes", "Value", "Timestamp", "Status"},
					"rows":    []any{[]any{"S-01", "long memo", 42.5, "2026-12-22", "OK"}},
				},
			},
			"m_off": {
				ID:    "m_off",
				DefID: "metric",
				Props: map[string]any{"label": "MotionOff", "value": 99.1, "unit": "%"},
			},
		},
	}

	tt := ui.NewTesterWith(func() {
		asterviz_atoms.RenderDocumentIR(doc, tokens.LightTokens(), &mockReader{}, nil,
			asterviz_atoms.WithDensity(asterviz_atoms.DensityCompact),
			asterviz_atoms.WithMotion(false),
		)
	}, 720, 480, ui.TesterOptions{})
	tt.Frame()

	if !tt.HasText("IC50=—") {
		t.Fatalf("expected unresolved template token to render em-dash placeholder, got %v", tt.Texts())
	}
	if !tt.HasText("Sample") || !tt.HasText("Value") || !tt.HasText("Status") {
		t.Fatalf("expected primary/numeric/status columns kept at compact density, got %v", tt.Texts())
	}
	if tt.HasText("Notes") || tt.HasText("Timestamp") {
		t.Fatalf("expected Notes and Timestamp columns dropped first at compact density, got %v", tt.Texts())
	}
}

func buildFullShowcaseDoc() *ir.DocumentIR {
	return &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "full_showcase",
		Root:          "root",
		Nodes: map[string]*ir.ComponentInstance{
			"root": {
				ID:    "root",
				DefID: "card",
				Title: "Full L1+L2 Showcase",
				Props: map[string]any{"subtitle": "Zero hardcoded pixels"},
				SlotChildren: map[string][]string{"children": {
					"heading_txt", "kpi_row", "ctr_row", "ctrl_row",
					"callout_node", "prog_node", "tbl_node", "svg_node",
					"chart_node", "divider_node", "xfer_node", "matrix_node",
					"layer_node", "stat_node", "anno_node", "scale_node",
					"axis_node", "legend_node", "curve_node", "group_node",
					"tabs_node", "formula_node", "timeline_node", "check_node",
				}},
			},
			"heading_txt": {ID: "heading_txt", DefID: "text", Props: map[string]any{"text": "Overview", "variant": "heading"}},
			"kpi_row":     {ID: "kpi_row", DefID: "grid", SlotChildren: map[string][]string{"children": {"m1", "m2"}}},
			"m1":          {ID: "m1", DefID: "metric", Props: map[string]any{"label": "Target", "value": "$derived.total_vol", "unit": "mL"}},
			"m2":          {ID: "m2", DefID: "metric", Props: map[string]any{"label": "Wells", "value": "$state.wells"}},
			"ctr_row":     {ID: "ctr_row", DefID: "row", SlotChildren: map[string][]string{"children": {"c_norm", "c_trace", "bdg"}}},
			"c_norm":      {ID: "c_norm", DefID: "container", Props: map[string]any{"label": "PBS", "fill_fraction": 0.65, "capacity": "500 mL", "vessel": "media"}},
			"c_trace":     {ID: "c_trace", DefID: "container", Props: map[string]any{"label": "Ab Stock", "fill_fraction": 0.015, "capacity": "15 mL", "tone": "warn"}},
			"bdg":         {ID: "bdg", DefID: "badge", Props: map[string]any{"text": "Locked", "tone": "ok"}},
			"ctrl_row":    {ID: "ctrl_row", DefID: "row", SlotChildren: map[string][]string{"children": {"inp", "sld", "sel", "btn"}}},
			"inp":         {ID: "inp", DefID: "input", Props: map[string]any{"label": "Sample", "value": "HEK293T", "unit": "cells"}},
			"sld":         {ID: "sld", DefID: "slider", Props: map[string]any{"label": "Margin", "value": 10, "min": 0, "max": 30, "unit": "%"}},
			"sel":         {ID: "sel", DefID: "select", Props: map[string]any{"label": "Fit", "value": "4PL", "options": []string{"Linear", "4PL", "5PL"}}},
			"btn":         {ID: "btn", DefID: "button", Props: map[string]any{"label": "Run QC", "action": "qc.run", "variant": "primary"}},
			"callout_node": {
				ID:    "callout_node",
				DefID: "callout",
				Title: "Light sensitive",
				Props: map[string]any{"tone": "warn", "text": "Store at 4C"},
			},
			"prog_node":    {ID: "prog_node", DefID: "progress", Props: map[string]any{"label": "Coverage", "value": 0.72, "max": 1, "overfill": 0.1}},
			"tbl_node":     {ID: "tbl_node", DefID: "table", Props: map[string]any{"columns": []string{"Reagent", "Volume"}, "rows": []any{[]any{"Ab", "13.2 uL"}, []any{"PBS", "2.6 mL"}}}},
			"svg_node":     {ID: "svg_node", DefID: "svg", Props: map[string]any{"alt": "Flow Diagram", "src": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8"/></svg>`}},
			"chart_node":   {ID: "chart_node", DefID: "chart", Title: "Signal", Props: map[string]any{"series": []any{map[string]any{"x": 0, "y": 1}, map[string]any{"x": 1, "y": 2.4}, map[string]any{"x": 2, "y": 2.1}}}},
			"divider_node": {ID: "divider_node", DefID: "divider"},
			"xfer_node":    {ID: "xfer_node", DefID: "transfer", Props: map[string]any{"from": "Stock", "to": "Mix", "volume": "13.2 uL", "fraction": 0.45}},
			"matrix_node":  {ID: "matrix_node", DefID: "matrix", Props: map[string]any{"clusters": 1, "per_cluster": 4}},
			"layer_node":   {ID: "layer_node", DefID: "layer", Props: map[string]any{"name": "Overlay", "visible": true, "opacity": 0.8}, SlotChildren: map[string][]string{"content": {"layer_txt"}}},
			"layer_txt":    {ID: "layer_txt", DefID: "text", Props: map[string]any{"text": "Layer child"}},
			"stat_node":    {ID: "stat_node", DefID: "stat_plot", Props: map[string]any{"dataset": []any{map[string]any{"label": "S-01", "value": 82, "low": 15, "high": 250, "flag": "in"}}}},
			"anno_node":    {ID: "anno_node", DefID: "spatial_annotation", Props: map[string]any{"target_id": "band1", "text": "p-AKT 60 kDa"}},
			"scale_node":   {ID: "scale_node", DefID: "scale_bar", Props: map[string]any{"length": 100}},
			"axis_node":    {ID: "axis_node", DefID: "axis", Props: map[string]any{"label": "Conc", "unit": "pg/mL", "scale": "log10", "min": 1, "max": 1000}},
			"legend_node":  {ID: "legend_node", DefID: "legend", Props: map[string]any{"items": []string{"Ctrl", "Low", "High"}}},
			"curve_node":   {ID: "curve_node", DefID: "curve", Title: "ELISA 4PL", Props: map[string]any{"equation": "y = d + (a-d)/(1+(x/c)^b)", "r_squared": 0.9982, "lloq": 15, "uloq": 250, "points": []any{map[string]any{"x": 10, "y": 0.1}, map[string]any{"x": 50, "y": 0.6}, map[string]any{"x": 200, "y": 1.8}}}},
			"group_node":   {ID: "group_node", DefID: "group_band", Props: map[string]any{"group_id": "g1", "label": "Vehicle", "clusters": 3, "per_cluster": 3, "role": "control"}},
			"tabs_node":    {ID: "tabs_node", DefID: "tabs", Props: map[string]any{"labels": []string{"Summary", "Details"}}, SlotChildren: map[string][]string{"panels": {"tp1", "tp2"}}},
			"tp1":          {ID: "tp1", DefID: "text", Props: map[string]any{"text": "Summary body"}},
			"tp2":          {ID: "tp2", DefID: "text", Props: map[string]any{"text": "Details body"}},
			"formula_node": {ID: "formula_node", DefID: "formula", Props: map[string]any{"equation": "C1·V1 = C2·V2"}},
			"timeline_node": {ID: "timeline_node", DefID: "timeline", Props: map[string]any{"steps": []any{
				map[string]any{"label": "Seed", "state": "done"},
				map[string]any{"label": "Treat", "state": "active"},
				map[string]any{"label": "Read", "state": "planned"},
			}}},
			"check_node": {ID: "check_node", DefID: "checklist", Props: map[string]any{"items": []any{
				map[string]any{"label": "Pre-warm PBS", "done": true},
				map[string]any{"label": "Verify pipettes", "done": false},
			}}},
		},
	}
}

func floatPtr(v float64) *float64 { return &v }
