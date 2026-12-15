package asterdoc

import (
	"math"
	"testing"
)

func TestMasterMixBlock_BoundPlateOrderAndSpecRoundTrip(t *testing.T) {
	gel := DefaultGelLanesModel("agarose") // 4 lanes: 1 ladder, 2 samples, 1 ntc
	gelData := SerializeGelLanesToPlateData("plate-gel", "PCR Gel", gel)

	mm := DefaultMasterMixBlockModel()
	mm.SourceMode = "bound"
	mm.TargetRef = OperationTargetRef{
		ContainerID: "plate-gel",
		Scope:       ScopeExcludeNegativeControls,
	}
	mmData := SerializeMasterMixToCalculator("calc-mm", "qPCR Master Mix", mm)

	grp := map[string]any{
		"kind": "group_table", "id": "gt-mm", "schema": 1, "title": "实验分组",
		"rows": []any{
			map[string]any{"id": "Marker", "name": "Marker", "independent_n": 1, "role": "standard"},
			map[string]any{"id": "Control", "name": "Control", "independent_n": 1, "role": "control"},
			map[string]any{"id": "Model", "name": "Model", "independent_n": 1, "role": "treatment"},
			map[string]any{"id": "NTC", "name": "NTC", "independent_n": 1, "role": "negative_control"},
		},
	}
	src := "---\nasterml: \"2.1\"\nid: exp-mm\ntitle: MM Test\nstage: planned\n---\n\n```asterlab\n" +
		mustYAML(t, grp) + "```\n\n```asterlab\n" +
		mustYAML(t, gelData) + "```\n\n```asterlab\n" + mustYAML(t, mmData) + "```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse MasterMix + Gel failed: %v\n%s", err, src)
	}
	parsed, ok := ParseMasterMixFromCalculator(doc, doc.Modules[2].Data)
	if !ok {
		t.Fatalf("expected IsWave4MasterMixCalculator to detect SC-12")
	}
	plan, wells := EvalMasterMixBlock(doc, parsed)
	if plan.BlockingErr != "" {
		t.Fatalf("unexpected blocking err: %s", plan.BlockingErr)
	}
	// Gel has 4 lanes: 1 ladder (blank/pre-made marker), 2 samples (PCR-01, PCR-02), 1 negative_control (NTC) -> 2 active sample targets!
	if len(wells) != 2 || plan.ReactionCount != 2 {
		t.Fatalf("expected 2 bound active sample lanes, got wells=%v count=%d", wells, plan.ReactionCount)
	}
	// Preserved StepOrder starts with RNase-free Water (step 1) and ends with cDNA Template (step 5)
	if plan.Rows[0].Name != "RNase-free Water" || plan.Rows[4].Name != "cDNA Template" {
		t.Fatalf("StepOrder mismatch: %+v", plan.Rows)
	}
	// cDNA is excluded from Master Mix (2 uL/rxn); pooled mix = 18 uL/rxn * 2 * 1.1 = 39.6 uL
	if math.Abs(plan.MasterMixPerWellUL-18.0) > 1e-4 || math.Abs(plan.MasterMixTotalUL-39.6) > 1e-4 {
		t.Fatalf("unexpected MasterMix totals: perWell=%v total=%v", plan.MasterMixPerWellUL, plan.MasterMixTotalUL)
	}
}
