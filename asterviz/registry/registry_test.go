package registry

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/asterviz/ir"
)

func TestDefaultRegistryCompleteness(t *testing.T) {
	if err := DefaultRegistryError(); err != nil {
		t.Fatalf("DefaultRegistryError: %v", err)
	}
	reg := DefaultRegistry()

	// 1. All 21 asterdoc builtin kinds
	descs := asterdoc.BuiltinRegistry().Descriptors()
	if len(descs) != 21 {
		t.Fatalf("expected 21 asterdoc builtin descriptors, got %d", len(descs))
	}
	for _, d := range descs {
		got, ok := reg.Get(d.Kind)
		if !ok {
			t.Errorf("registry missing asterdoc kind %q", d.Kind)
			continue
		}
		if got.Origin != ir.OriginBuiltin {
			t.Errorf("asterdoc kind %q has origin %q, want builtin", d.Kind, got.Origin)
		}
	}

	// 2. All 24 Wave 3-6 capability registrations (short canonical IDs + dot-ID aliases)
	wave36 := []struct {
		id    string
		alias string
	}{
		{"allocation_matrix", "sample.assay_mapping"},
		{"slide_rack", "labware.slide_rack"},
		{"proportional_timeline", "schedule.proportional_timeline"},
		{"image_compare", "imaging.multi_condition_compare"},
		{"gel_lanes", "labware.gel_lanes"},
		{"wb_membrane_cut", "imaging.wb_membrane_cut"},
		{"thermocycler", "schedule.thermocycler"},
		{"group_mastermix", "reagent.group_mastermix"},
		{"factorial_matrix", "design.factorial_matrix"},
		{"workflow_dag", "workflow.dag_subflow"},
		{"aliquot_transfer", "labware.aliquot_transfer"},
		{"qc_gate", "qc.troubleshooting_gate"},
		{"schedule_calendar", "schedule.multiday_calendar"},
		{"group_compare", "analysis.group_compare"},
		{"cryo_box", "labware.cryo_box"},
		{"culture_dish", "labware.culture_dish"},
		{"animal_cage", "labware.animal_cage"},
		{"randomization_blinding", "design.randomization_blinding"},
		{"centrifuge_calc", "reagent.centrifuge_calc"},
		{"molarity_calc", "reagent.molarity_calc"},
		{"reagent_budget", "reagent.budget_check"},
		{"multilayer_stack", "structure.multilayer_stack"},
		{"quantitative_canvas", "imaging.quantitative_canvas"},
		{"conceptual_schematic", "diagram.conceptual_schematic"},
	}
	for _, w := range wave36 {
		d, ok := reg.Get(w.id)
		if !ok {
			t.Errorf("registry missing Wave 3-6 kind %q", w.id)
			continue
		}
		if d.Tier != ir.TierL3 {
			t.Errorf("Wave 3-6 kind %q tier = %q, want L3", w.id, d.Tier)
		}
		byAlias, ok := reg.Get(w.alias)
		if !ok || byAlias.ID != w.id {
			t.Errorf("alias lookup %q -> (%v, %v), want %q", w.alias, byAlias, ok, w.id)
		}
	}

	// 3. All 18 L1 primitives
	l1 := []string{"text", "row", "column", "grid", "input", "slider", "button", "select", "table", "svg", "chart", "badge", "divider", "metric", "callout", "card", "tabs", "progress"}
	for _, id := range l1 {
		d, ok := reg.Get(id)
		if !ok || d.Tier != ir.TierL1 {
			t.Errorf("L1 primitive %q missing or wrong tier (ok=%v)", id, ok)
		}
	}

	// 4. All 11 L2 composable scientific primitives
	l2 := []string{"container", "transfer", "matrix", "layer", "stat_plot", "spatial_annotation", "scale_bar", "axis", "legend", "curve", "group_band"}
	for _, id := range l2 {
		d, ok := reg.Get(id)
		if !ok || d.Tier != ir.TierL2 {
			t.Errorf("L2 primitive %q missing or wrong tier (ok=%v)", id, ok)
		}
	}
}

func TestPickerItemsAndPromptSummaryDeterminism(t *testing.T) {
	reg := NewRegistry()
	if err := populateBuiltins(reg); err != nil {
		t.Fatalf("populateBuiltins: %v", err)
	}
	// Register a custom component derived from plate
	fork, err := reg.ForkFromL3("plate", "custom_assay_plate", "My Assay Plate", []ir.SlotSpec{
		{Name: "notes", Label: "Notes", AllowedTiers: []ir.Tier{ir.TierL1}},
	})
	if err != nil {
		t.Fatalf("ForkFromL3: %v", err)
	}
	if err := reg.RegisterCustom(fork); err != nil {
		t.Fatalf("RegisterCustom: %v", err)
	}

	basic := reg.PickerItems(false)
	for _, d := range basic {
		if d.Tier != ir.TierL3 && d.Origin != ir.OriginCustom && d.Origin != ir.OriginGenerated {
			t.Fatalf("PickerItems(false) leaked non-L3 builtin %q (%s)", d.ID, d.Tier)
		}
	}
	foundCustom := false
	for _, d := range basic {
		if d.ID == "custom_assay_plate" {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Fatal("PickerItems(false) missing custom_assay_plate")
	}

	adv := reg.PickerItems(true)
	if len(adv) <= len(basic) {
		t.Fatalf("expected PickerItems(true) (%d) > PickerItems(false) (%d)", len(adv), len(basic))
	}

	s1 := reg.CatalogPromptSummary()
	s2 := reg.CatalogPromptSummary()
	if s1 != s2 {
		t.Fatal("CatalogPromptSummary is not deterministic")
	}
	if !strings.Contains(s1, "custom_assay_plate") || !strings.Contains(s1, "## L3 Scientific Modules") {
		t.Fatalf("CatalogPromptSummary missing expected sections:\n%s", s1)
	}
}

func TestCustomGuardsForkOverrideAndUnregister(t *testing.T) {
	reg := NewRegistry()
	if err := populateBuiltins(reg); err != nil {
		t.Fatalf("populateBuiltins: %v", err)
	}

	// Fork preserves locked fields, constraints, and scientific_locked props/bindings
	base, _ := reg.Get("group_compare")
	fork, err := reg.ForkFromL3("group_compare", "my_ddct_panel", "My ddCt Panel", []ir.SlotSpec{
		{Name: "summary_footer", Label: "Footer", AllowedTiers: []ir.Tier{ir.TierL1}},
	})
	if err != nil {
		t.Fatalf("ForkFromL3: %v", err)
	}
	if fork.BaseL3Ref != "group_compare" || fork.Origin != ir.OriginCustom {
		t.Fatalf("unexpected fork metadata: base=%q origin=%q", fork.BaseL3Ref, fork.Origin)
	}
	if len(fork.LockedFields) != len(base.LockedFields) || len(fork.Constraints) != len(base.Constraints) {
		t.Fatalf("fork did not preserve locked fields / constraints")
	}
	if err := reg.RegisterCustom(fork); err != nil {
		t.Fatalf("RegisterCustom(fork): %v", err)
	}

	// Dropping locked fields is rejected
	tampered := fork.Clone()
	tampered.ID = "bad_ddct_panel"
	tampered.LockedFields = nil
	if err := reg.RegisterCustom(tampered); err == nil {
		t.Fatal("expected error when registering custom wrapper that drops LockedFields")
	}

	// Dropping blocking constraint is rejected
	tamperedC := fork.Clone()
	tamperedC.ID = "bad_ddct_constraint"
	tamperedC.Constraints = nil
	if err := reg.RegisterGenerated(tamperedC); err == nil {
		t.Fatal("expected error when registering generated wrapper that drops Constraints")
	}

	// Overriding builtin ID is rejected
	override := fork.Clone()
	override.ID = "plate"
	override.BaseL3Ref = ""
	if err := reg.RegisterCustom(override); err == nil {
		t.Fatal("expected error overriding builtin id 'plate'")
	}

	// Overriding builtin alias is rejected
	overrideAlias := fork.Clone()
	overrideAlias.ID = "labware.slide_rack"
	overrideAlias.BaseL3Ref = ""
	if err := reg.RegisterCustom(overrideAlias); err == nil {
		t.Fatal("expected error overriding builtin alias 'labware.slide_rack'")
	}

	// Unregister builtin rejected
	if err := reg.UnregisterCustom("plate"); err == nil {
		t.Fatal("expected error unregistering builtin 'plate'")
	}

	// Unregister custom succeeds
	if err := reg.UnregisterCustom("my_ddct_panel"); err != nil {
		t.Fatalf("UnregisterCustom: %v", err)
	}
	if _, ok := reg.Get("my_ddct_panel"); ok {
		t.Fatal("expected my_ddct_panel to be removed")
	}
}
