package vizui

import (
	"testing"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
)

func TestNewRegistryComponentBrowserState_DefaultHidesL1L2AndAdvancedReveals(t *testing.T) {
	reg := registry.DefaultRegistry()
	custom := []*ir.ComponentDef{
		{
			ID:          "custom_panel",
			Version:     1,
			Origin:      ir.OriginCustom,
			Tier:        ir.TierL3,
			Title:       "Custom Panel",
			Description: "User saved assay panel",
		},
	}

	st := NewRegistryComponentBrowserState(reg, custom, false)
	if st.ShowAdvanced {
		t.Fatalf("expected ShowAdvanced=false by default")
	}
	if len(st.CustomItems) != 1 || st.CustomItems[0].Kind != "custom_panel" {
		t.Fatalf("expected CustomItems to contain custom_panel, got %+v", st.CustomItems)
	}

	defaultItems := st.VisibleItems()
	seenDefault := make(map[string]ComponentBrowserItem, len(defaultItems))
	for _, it := range defaultItems {
		seenDefault[it.Kind] = it
		if it.Origin != ir.OriginCustom && it.Origin != ir.OriginGenerated && it.Tier != ir.TierL3 {
			t.Fatalf("default picker leaked non-L3 builtin item: kind=%q tier=%s origin=%s", it.Kind, it.Tier, it.Origin)
		}
	}

	if _, ok := seenDefault["plate"]; !ok {
		t.Fatalf("expected L3 component 'plate' in default picker")
	}
	if _, ok := seenDefault["custom_panel"]; !ok {
		t.Fatalf("expected custom component 'custom_panel' in default picker")
	}
	if _, ok := seenDefault["slider"]; ok {
		t.Fatalf("L1 primitive 'slider' must be hidden when ShowAdvanced=false")
	}
	if _, ok := seenDefault["container"]; ok {
		t.Fatalf("L2 primitive 'container' must be hidden when ShowAdvanced=false")
	}

	// Toggle advanced -> reveals L2 and L1 primitives while keeping L3 + Custom.
	st.SetShowAdvanced(true)
	if !st.ShowAdvanced {
		t.Fatalf("expected ShowAdvanced=true after SetShowAdvanced(true)")
	}
	advItems := st.VisibleItems()
	seenAdv := make(map[string]ComponentBrowserItem, len(advItems))
	hasL1, hasL2, hasL3, hasCustom := false, false, false, false
	for _, it := range advItems {
		seenAdv[it.Kind] = it
		if it.Origin == ir.OriginCustom {
			hasCustom = true
		} else {
			switch it.Tier {
			case ir.TierL1:
				hasL1 = true
			case ir.TierL2:
				hasL2 = true
			case ir.TierL3:
				hasL3 = true
			}
		}
	}
	if !hasL1 || !hasL2 || !hasL3 || !hasCustom {
		t.Fatalf("expected all tiers + custom when advanced enabled: L1=%v L2=%v L3=%v custom=%v", hasL1, hasL2, hasL3, hasCustom)
	}
	if _, ok := seenAdv["slider"]; !ok {
		t.Fatalf("expected L1 primitive 'slider' when ShowAdvanced=true")
	}
	if _, ok := seenAdv["container"]; !ok {
		t.Fatalf("expected L2 primitive 'container' when ShowAdvanced=true")
	}
	if _, ok := seenAdv["custom_panel"]; !ok {
		t.Fatalf("expected custom component 'custom_panel' retained when ShowAdvanced=true")
	}
	if len(advItems) <= len(defaultItems) {
		t.Fatalf("expected more items with advanced enabled (%d) than default (%d)", len(advItems), len(defaultItems))
	}
}

func TestNewAllComponentBrowserState_BackwardCompatible(t *testing.T) {
	var inserted string
	st := NewAllComponentBrowserState(func(kind string) { inserted = kind })
	if len(st.Items) != 35 {
		t.Fatalf("NewAllComponentBrowserState item count = %d, want 35", len(st.Items))
	}
	st.CustomItems = []ComponentBrowserItem{
		{Kind: "lab_extra", Title: "Lab Extra", Category: "自定义组件", Origin: ir.OriginCustom, Tier: ir.TierL3},
	}
	vis := st.VisibleItems()
	if len(vis) != 36 {
		t.Fatalf("VisibleItems with 1 CustomItem = %d, want 36", len(vis))
	}
	if st.OnInsert != nil {
		st.OnInsert("plate")
	}
	if inserted != "plate" {
		t.Fatalf("OnInsert callback failed, got %q", inserted)
	}
}
