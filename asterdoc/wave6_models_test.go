package asterdoc

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func roundTripPlateWithGroups(t *testing.T, raw map[string]any, groupIDs ...string) *Document {
	t.Helper()
	var sb strings.Builder
	sb.WriteString("---\ntitle: Wave 6 Plate RoundTrip\n---\n\n# 1. 步骤一\n\n")
	if len(groupIDs) > 0 {
		rows := make([]any, 0, len(groupIDs))
		for _, g := range groupIDs {
			rows = append(rows, map[string]any{"id": g, "name": g, "role": "treatment", "independent_n": 1})
		}
		gtBytes, _ := yaml.Marshal(map[string]any{"kind": "group_table", "id": "gt-w6", "schema": 1, "rows": rows})
		sb.WriteString("```asterlab\n")
		sb.Write(gtBytes)
		sb.WriteString("```\n\n")
	}
	b, err := yaml.Marshal(raw)
	if err != nil {
		t.Fatalf("yaml.Marshal: %v", err)
	}
	sb.WriteString("```asterlab\n")
	sb.Write(b)
	sb.WriteString("```\n")
	doc, err := Parse(sb.String())
	if err != nil {
		t.Fatalf("asterdoc.Parse failed: %v\nsource:\n%s", err, sb.String())
	}
	return doc
}

func TestWave6Models_AllTenRoundTripAndGuards(t *testing.T) {
	// SC-02 Cryo Box
	cryo := BlankCryoBoxModel()
	cryo.Slots = []CryoSlot{{Slot: "A1", SampleID: "CRYO-1", ParentSampleID: "S01", CellLine: "HEK293", Passage: "P12", Occupied: true}}
	pCryo := BuildPlateFromCryoBox("plate-cryo", cryo)
	docCryo := roundTripPlateWithGroups(t, map[string]any{
		"kind": "plate", "id": pCryo.ID, "schema": 1, "title": pCryo.Title, "format": pCryo.Format,
		"topology": pCryo.Topology, "rows": pCryo.Rows, "columns": pCryo.Columns,
		"groups": pCryo.Groups, "samples": pCryo.Samples, "roles": pCryo.Roles, "layers": pCryo.Layers,
	}, "HEK293")
	if p, ok := docCryo.PlateByID("plate-cryo"); !ok {
		t.Fatalf("expected plate-cryo")
	} else if parsed, ok2 := ParseCryoBoxFromPlate(p); !ok2 || len(parsed.Slots) != 1 || parsed.Slots[0].ParentSampleID != "S01" {
		t.Fatalf("CryoBox round-trip failed: ok=%v parsed=%+v", ok2, parsed)
	}

	// SC-03 Culture Dish / Transwell
	dish := BlankCultureDishModel()
	dish.Slots = []CultureVesselSlot{{Slot: "A1", Group: "Control", SampleID: "D1", VesselKind: "transwell_12mm", GrowthAreaCM2: 1.12, InsertID: "INS-01", TEEROhmsCM2: 245}}
	pDish := BuildPlateFromCultureDish("plate-dish", dish)
	docDish := roundTripPlateWithGroups(t, map[string]any{
		"kind": "plate", "id": pDish.ID, "schema": 1, "title": pDish.Title, "format": pDish.Format,
		"topology": pDish.Topology, "rows": pDish.Rows, "columns": pDish.Columns,
		"groups": pDish.Groups, "samples": pDish.Samples, "roles": pDish.Roles, "layers": pDish.Layers,
	}, "Control")
	if p, ok := docDish.PlateByID("plate-dish"); !ok {
		t.Fatalf("expected plate-dish")
	} else if parsed, ok2 := ParseCultureDishFromPlate(p); !ok2 || math.Abs(parsed.TotalGrowthAreaCM2()-1.12) > 0.01 {
		t.Fatalf("CultureDish round-trip failed: ok=%v area=%v", ok2, parsed.TotalGrowthAreaCM2())
	}

	// SC-06 Animal Cage + capacity guard
	cage := BlankAnimalCageModel()
	cage.MaxPerCage = 2
	cage.Animals = []AnimalUnit{
		{Slot: "A1", AnimalID: "M01", CageID: "C1", Group: "Ctrl"},
		{Slot: "A2", AnimalID: "M02", CageID: "C1", Group: "Ctrl"},
		{Slot: "A3", AnimalID: "M03", CageID: "C1", Group: "Drug"},
	}
	if n, issues := EvaluateAnimalCage(cage); n != 3 || len(issues) == 0 {
		t.Fatalf("expected cage overflow issue for 3 animals in max 2 cage, got n=%d issues=%v", n, issues)
	}
	pCage := BuildPlateFromAnimalCage("plate-cage", cage)
	docCage := roundTripPlateWithGroups(t, map[string]any{
		"kind": "plate", "id": pCage.ID, "schema": 1, "title": pCage.Title, "format": pCage.Format,
		"topology": pCage.Topology, "rows": pCage.Rows, "columns": pCage.Columns,
		"groups": pCage.Groups, "samples": pCage.Samples, "roles": pCage.Roles, "layers": pCage.Layers,
	}, "Ctrl", "Drug")
	if p, ok := docCage.PlateByID("plate-cage"); !ok {
		t.Fatalf("expected plate-cage")
	} else if parsed, ok2 := ParseAnimalCageFromPlate(p); !ok2 || len(parsed.Animals) != 3 {
		t.Fatalf("AnimalCage round-trip failed: ok=%v", ok2)
	}

	// SC-10 Stratified Permuted-Block Randomization & Redacted Blinding
	rnd := BlankRandomizationModel()
	rnd.BlockSize = 4
	if err := PermutedBlockRandomize(&rnd, []string{"U1", "U2", "U3", "U4", "U5", "U6", "U7", "U8"}, []string{"Male", "Male", "Male", "Male", "Female", "Female", "Female", "Female"}); err != nil {
		t.Fatalf("PermutedBlockRandomize: %v", err)
	}
	red := rnd.RedactedAssignments()
	if len(red) != 8 || red[0].Arm != "[BLINDED]" {
		t.Fatalf("expected redacted Arm=[BLINDED], got %+v", red[0])
	}
	docRnd := roundTripModuleThroughAsterML(t, rnd.ToBlockMap("table-rnd"))
	if parsed, ok := ParseRandomization(docRnd.Modules[0].Data); !ok || len(parsed.Assignments) != 8 {
		t.Fatalf("Randomization round-trip failed: ok=%v len=%d", ok, len(parsed.Assignments))
	}

	// SC-15 Centrifuge & SC-16 Molarity & SC-17 Budget
	docCent := roundTripModuleThroughAsterML(t, BlankCentrifugeModel().ToBlockMap("calc-cent"))
	if _, ok := ParseCentrifugeFromCalculator(docCent.Modules[0].Data); !ok {
		t.Fatalf("Centrifuge round-trip failed")
	}
	docMol := roundTripModuleThroughAsterML(t, BlankMolarityModel().ToBlockMap("calc-mol"))
	if _, ok := ParseMolarityFromCalculator(docMol.Modules[0].Data); !ok {
		t.Fatalf("Molarity round-trip failed")
	}
	bud := ReagentBudgetModel{ID: "table-bud", Items: []ReagentBudgetItem{{ID: "b1", Name: "SYBR Mix", PantryURI: "pantry://sybr", RequiredQty: 5, AvailableStock: 2, Unit: "mL", Critical: true}}}
	if ev := EvaluateReagentBudget(bud); len(ev.Blocks) != 1 {
		t.Fatalf("expected critical shortage block, got %+v", ev)
	}
	docBud := roundTripModuleThroughAsterML(t, bud.ToBlockMap("table-bud"))
	if _, ok := ParseReagentBudget(docBud.Modules[0].Data); !ok {
		t.Fatalf("ReagentBudget round-trip failed")
	}

	// SC-29 Multilayer Stack
	st := BlankMultilayerStackModel()
	st.Layers = append(st.Layers, StackLayer{ID: "l2", Name: "PEG 涂层", PlannedThicknessUM: 600})
	if ev := EvaluateMultilayerStack(st); !ev.ExceedsConstraint {
		t.Fatalf("expected functional thickness constraint breach (600 > 500)")
	}
	docSt := roundTripModuleThroughAsterML(t, st.ToBlockMap("table-stack"))
	if _, ok := ParseMultilayerStack(docSt.Modules[0].Data); !ok {
		t.Fatalf("MultilayerStack round-trip failed")
	}

	// SC-31 Quant Canvas (blocks uncalibrated physical measurements)
	qc := BlankQuantCanvasModel()
	qc.Shapes = []QuantShape{{ID: "s1", Label: "抑菌环", ShapeKind: "circle", XMM: 20, YMM: 20, DiameterMM: 18, MeasuredMM: 18.2}}
	if ev := EvaluateQuantCanvas(qc); !strings.Contains(ev.BlockingIssue, "未完成像素比例尺校定") {
		t.Fatalf("expected uncalibrated blocking issue, got %+v", ev)
	}
	docQC := roundTripModuleThroughAsterML(t, qc.ToBlockMap("att-quant"))
	if _, ok := ParseQuantCanvasFromAttachment(docQC.Modules[0].Data); !ok {
		t.Fatalf("QuantCanvas round-trip failed")
	}

	// SC-33 Schematic Figure (non-quantitative only)
	docFig := roundTripModuleThroughAsterML(t, BlankSchematicFigureModel().ToBlockMap("fig-sch"))
	if !IsSchematicFigure(docFig.Modules[0].Data) {
		t.Fatalf("Schematic figure round-trip failed")
	}
	_ = fmt.Sprintf("wave6 verified")
}
