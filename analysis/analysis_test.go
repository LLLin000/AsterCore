package analysis

import (
	"math"
	"testing"
)

func ptr(v float64) *float64 { return &v }

func TestAnalyzeCCK8HandReference(t *testing.T) {
	cells := []Cell{
		{Group: "control", Value: ptr(2), Status: Raw}, {Group: "control", Value: ptr(4), Status: Raw},
		{Group: "control", Status: Missing}, {Group: "control", Status: Invalid}, {Group: "control", Status: Undetected},
		{Group: "treated", Value: ptr(3), Status: Raw}, {Group: "treated", Value: ptr(6), Status: Raw},
	}
	got, err := AnalyzeCCK8(cells, "control", Provenance{BatchID: "batch-1", EventID: "event-2"})
	if err != nil {
		t.Fatal(err)
	}
	if got.BatchID != "batch-1" || got.EventID != "event-2" || got.ControlGroup != "control" {
		t.Fatalf("provenance/config lost: %+v", got)
	}
	control, treated := got.Groups[0], got.Groups[1]
	if control.Group != "control" || control.N != 2 || control.Missing != 1 || control.Invalid != 1 || control.Undetected != 1 || control.Mean != 3 || math.Abs(control.SD-math.Sqrt(2)) > 1e-12 || control.RelativeActivity != 1 {
		t.Fatalf("control reference mismatch: %+v", control)
	}
	if treated.Group != "treated" || treated.N != 2 || treated.Mean != 4.5 || math.Abs(treated.SD-math.Sqrt(4.5)) > 1e-12 || treated.RelativeActivity != 1.5 {
		t.Fatalf("treated reference mismatch: %+v", treated)
	}
	if *cells[0].Value != 2 {
		t.Fatal("analysis mutated raw input")
	}
}

func TestAnalyzeQPCRHandReference(t *testing.T) {
	cells := []Cell{
		{SampleID: "cal", Gene: "GAPDH", Replicate: 1, Value: ptr(20), Status: Raw}, {SampleID: "cal", Gene: "GAPDH", Replicate: 2, Value: ptr(22), Status: Raw},
		{SampleID: "cal", Gene: "GENE", Replicate: 1, Value: ptr(25), Status: Raw}, {SampleID: "cal", Gene: "GENE", Replicate: 2, Value: ptr(27), Status: Raw},
		{SampleID: "treated", Gene: "GAPDH", Replicate: 1, Value: ptr(20), Status: Raw}, {SampleID: "treated", Gene: "GAPDH", Replicate: 2, Value: ptr(22), Status: Raw},
		{SampleID: "treated", Gene: "GENE", Replicate: 1, Value: ptr(28), Status: Raw}, {SampleID: "treated", Gene: "GENE", Replicate: 2, Value: ptr(30), Status: Raw},
		{SampleID: "treated", Gene: "GENE", Status: Undetected}, {SampleID: "treated", Gene: "GENE", Status: Missing}, {SampleID: "treated", Gene: "GENE", Status: Invalid},
	}
	got, err := AnalyzeQPCR(cells, "GENE", "GAPDH", "cal", Provenance{BatchID: "batch-q", EventID: "event-q"})
	if err != nil {
		t.Fatal(err)
	}
	if got.BatchID != "batch-q" || got.EventID != "event-q" || got.ReferenceGene != "GAPDH" || got.CalibratorSample != "cal" {
		t.Fatalf("provenance/config lost: %+v", got)
	}
	cal, treated := got.Groups[0], got.Groups[1]
	if cal.SampleID != "cal" || cal.TargetCq != 26 || cal.ReferenceCq != 21 || cal.DeltaCq != 5 || cal.DeltaDeltaCq != 0 || cal.FoldChange != 1 {
		t.Fatalf("calibrator reference mismatch: %+v", cal)
	}
	if treated.SampleID != "treated" || treated.TargetCq != 29 || treated.ReferenceCq != 21 || treated.DeltaCq != 8 || treated.CalibratorDeltaCq != 5 || treated.DeltaDeltaCq != 3 || treated.FoldChange != 0.125 {
		t.Fatalf("treated reference mismatch: %+v", treated)
	}
	if treated.TargetReplicates != 2 || treated.ReferenceReplicates != 2 || treated.Missing != 1 || treated.Invalid != 1 || treated.Undetected != 1 {
		t.Fatalf("replicate/status accounting mismatch: %+v", treated)
	}
	if *cells[0].Value != 20 {
		t.Fatal("analysis mutated raw input")
	}
}

func TestAnalyzeRejectsUnusableInputs(t *testing.T) {
	if _, err := AnalyzeCCK8([]Cell{{Group: "control", Status: Missing}}, "control", Provenance{}); err == nil {
		t.Fatal("expected empty control rejection")
	}
	if _, err := AnalyzeQPCR(nil, "G", "R", "cal", Provenance{}); err == nil {
		t.Fatal("expected missing calibrator rejection")
	}
	multiPlate := []Cell{
		{PlateID: "p1", Group: "control", Value: ptr(1.0), Status: Raw},
		{PlateID: "p2", Group: "treated", Value: ptr(0.5), Status: Raw},
	}
	if _, err := AnalyzeCCK8(multiPlate, "control", Provenance{BatchID: "b1", EventID: "e1"}); err == nil {
		t.Fatal("expected unconfirmed cross-plate pooling rejection")
	}
	got, err := AnalyzeCCK8WithOptions(multiPlate, "control", Provenance{BatchID: "b1", EventID: "e1"}, CCK8Options{SampleLinkage: "independent_units"})
	if err != nil || len(got.PlateIDs) != 2 {
		t.Fatalf("expected explicit cross-plate linkage to succeed, got=%+v err=%v", got, err)
	}
}

func TestAnalyzeCCK8Wave2DrugBUnitVsWellAndBlankCorrection(t *testing.T) {
	// Exact Wave 2 E2E CSV values: Control (Ctrl-01, Ctrl-02), Drug B (DrugB-01: 3 reps, DrugB-02: 2 reps + D7 excluded), Blank (3 wells)
	cells := []Cell{
		// Control
		{PlateID: "p1", Group: "g-ctrl", SampleID: "Ctrl-01", Replicate: 1, Value: ptr(0.812), Status: Raw},
		{PlateID: "p1", Group: "g-ctrl", SampleID: "Ctrl-01", Replicate: 2, Value: ptr(0.798), Status: Raw},
		{PlateID: "p1", Group: "g-ctrl", SampleID: "Ctrl-01", Replicate: 3, Value: ptr(0.806), Status: Raw},
		{PlateID: "p1", Group: "g-ctrl", SampleID: "Ctrl-02", Replicate: 1, Value: ptr(0.820), Status: Raw},
		{PlateID: "p1", Group: "g-ctrl", SampleID: "Ctrl-02", Replicate: 2, Value: ptr(0.804), Status: Raw},
		{PlateID: "p1", Group: "g-ctrl", SampleID: "Ctrl-02", Replicate: 3, Value: ptr(0.810), Status: Raw},
		// Drug B (D7 excluded)
		{PlateID: "p1", Group: "g-b", SampleID: "DrugB-01", Replicate: 1, Value: ptr(0.240), Status: Raw},
		{PlateID: "p1", Group: "g-b", SampleID: "DrugB-01", Replicate: 2, Value: ptr(0.248), Status: Raw},
		{PlateID: "p1", Group: "g-b", SampleID: "DrugB-01", Replicate: 3, Value: ptr(0.236), Status: Raw},
		{PlateID: "p1", Group: "g-b", SampleID: "DrugB-02", Replicate: 1, Value: ptr(0.244), Status: Raw},
		{PlateID: "p1", Group: "g-b", SampleID: "DrugB-02", Replicate: 2, Value: ptr(0.239), Status: Raw},
		{PlateID: "p1", Group: "g-b", SampleID: "DrugB-02", Replicate: 3, Value: ptr(0.950), Status: Excluded},
		// Blank
		{PlateID: "p1", Group: "g-blank", SampleID: "Blank-01", Replicate: 1, Value: ptr(0.095), Status: Raw},
		{PlateID: "p1", Group: "g-blank", SampleID: "Blank-01", Replicate: 2, Value: ptr(0.098), Status: Raw},
		{PlateID: "p1", Group: "g-blank", SampleID: "Blank-01", Replicate: 3, Value: ptr(0.096), Status: Raw},
	}

	// 1. Explicit Blank group subtraction + experimental-unit aggregation
	resBlank, err := AnalyzeCCK8WithOptions(cells, "g-ctrl", Provenance{BatchID: "b", EventID: "e"}, CCK8Options{
		BlankMode:  "group",
		BlankGroup: "g-blank",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resBlank.AggregationLevel != "experimental_unit" || resBlank.BlankMean == nil || math.Abs(*resBlank.BlankMean-0.096333333333) > 1e-9 {
		t.Fatalf("unexpected blank/agg metadata: %+v", resBlank)
	}
	if len(resBlank.Groups) != 2 {
		t.Fatalf("expected Blank excluded from treatment groups (2 groups), got %d: %+v", len(resBlank.Groups), resBlank.Groups)
	}
	drugB := resBlank.Groups[0]
	if drugB.Group != "g-b" || drugB.UnitN != 2 || drugB.N != 2 || drugB.WellN != 5 || drugB.Excluded != 1 {
		t.Fatalf("Drug B hierarchy mismatch: %+v", drugB)
	}
	// Unit means: (0.240+0.248+0.236)/3 = 0.24133333, (0.244+0.239)/2 = 0.2415 -> mean = 0.24141667, SD = 0.00011785
	if math.Abs(drugB.Mean-0.2414166667) > 1e-6 || math.Abs(drugB.SD-0.0001178511) > 1e-6 {
		t.Fatalf("Drug B unit-level Mean/SD mismatch: mean=%.8f sd=%.8f", drugB.Mean, drugB.SD)
	}
	if math.Abs(drugB.WellMean-0.24140) > 1e-6 || math.Abs(drugB.WellSD-0.004669047) > 1e-6 {
		t.Fatalf("Drug B well-level Mean/SD mismatch: wellMean=%.8f wellSD=%.8f", drugB.WellMean, drugB.WellSD)
	}
	// Blank-subtracted viability = (0.24141667 - 0.09633333) / (0.80833333 - 0.09633333) = 0.2037687 (20.38%)
	if math.Abs(drugB.RelativeActivity-0.2037687) > 1e-5 {
		t.Fatalf("Drug B blank-corrected viability mismatch: got %.6f want ~0.203769", drugB.RelativeActivity)
	}

	// 2. Explicit already_subtracted (no double subtraction) -> 0.24141667 / 0.80833333 = 0.298660
	nonBlank := cells[:12]
	resAlready, err := AnalyzeCCK8WithOptions(nonBlank, "g-ctrl", Provenance{BatchID: "b", EventID: "e"}, CCK8Options{
		BlankMode: "already_subtracted",
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(resAlready.Groups[0].RelativeActivity-0.29865979) > 1e-5 {
		t.Fatalf("already_subtracted viability mismatch: got %.6f want ~0.298660", resAlready.Groups[0].RelativeActivity)
	}

	// 3. Invalid blank mode or missing blank group must fail cleanly
	if _, err := AnalyzeCCK8WithOptions(cells, "g-ctrl", Provenance{BatchID: "b", EventID: "e"}, CCK8Options{BlankMode: "group"}); err == nil {
		t.Fatal("expected missing BlankGroup error")
	}
}

func TestAnalyzeCCK8MixedSampleIDAndSingleUnitSD(t *testing.T) {
	// Mixed SampleID + anonymous well in same experiment must fail cleanly
	mixed := []Cell{
		{PlateID: "p1", Group: "g-ctrl", SampleID: "Ctrl-01", Value: ptr(1.0), Status: Raw},
		{PlateID: "p1", Group: "g-ctrl", SampleID: "", Value: ptr(1.0), Status: Raw},
	}
	if _, err := AnalyzeCCK8WithOptions(mixed, "g-ctrl", Provenance{BatchID: "b", EventID: "e"}); err == nil {
		t.Fatal("expected mixed SampleID + anonymous well rejection")
	}

	// All-anonymous cells fall back strictly to well_only_qc with UnitN=0 (never claiming biological UnitN)
	anon := []Cell{
		{PlateID: "p1", Group: "g-ctrl", Value: ptr(1.0), Status: Raw},
		{PlateID: "p1", Group: "g-ctrl", Value: ptr(1.2), Status: Raw},
		{PlateID: "p1", Group: "g-t", Value: ptr(0.55), Status: Raw},
	}
	resAnon, err := AnalyzeCCK8WithOptions(anon, "g-ctrl", Provenance{BatchID: "b", EventID: "e"})
	if err != nil {
		t.Fatal(err)
	}
	if resAnon.AggregationLevel != "well_only_qc" {
		t.Fatalf("expected well_only_qc when SampleID absent, got %q", resAnon.AggregationLevel)
	}
	for _, g := range resAnon.Groups {
		if g.UnitN != 0 {
			t.Fatalf("well_only_qc must report UnitN=0, got %+v", g)
		}
		if g.Group == "g-t" && (g.SDEstimable || g.WellSDEstimable) {
			t.Fatalf("n=1 well_only_qc must mark SDEstimable=false, got %+v", g)
		}
		if g.Group == "g-ctrl" && (!g.SDEstimable || !g.WellSDEstimable) {
			t.Fatalf("n=2 well_only_qc must mark SDEstimable=true, got %+v", g)
		}
	}

	// Single unit (n=1) with single replicate: SDEstimable=false & CVEstimable=false
	singleUnit := []Cell{
		{PlateID: "p1", Group: "g-ctrl", SampleID: "Ctrl-01", Replicate: 1, Value: ptr(1.0), Status: Raw},
		{PlateID: "p1", Group: "g-ctrl", SampleID: "Ctrl-02", Replicate: 1, Value: ptr(1.1), Status: Raw},
		{PlateID: "p1", Group: "g-single", SampleID: "Single-01", Replicate: 1, Value: ptr(0.5), Status: Raw},
	}
	resSingle, err := AnalyzeCCK8WithOptions(singleUnit, "g-ctrl", Provenance{BatchID: "b", EventID: "e"})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range resSingle.Groups {
		if g.Group == "g-single" {
			if g.UnitN != 1 || g.SDEstimable || g.WellSDEstimable {
				t.Fatalf("single unit group must set SDEstimable=false, got %+v", g)
			}
			if g.Units[0].SDEstimable || g.Units[0].CVEstimable {
				t.Fatalf("single replicate unit must set SDEstimable=false CVEstimable=false, got %+v", g.Units[0])
			}
		}
		if g.Group == "g-ctrl" && !g.SDEstimable {
			t.Fatalf("n=2 units must set SDEstimable=true, got %+v", g)
		}
	}
}

func TestAnalyzeQPCRUndetectedAndExcludedGraceful(t *testing.T) {
	cells := []Cell{
		{Group: "ctrl", SampleID: "CTRL-1", Gene: "GAPDH", Replicate: 1, Value: ptr(20.0), Status: Raw},
		{Group: "ctrl", SampleID: "CTRL-1", Gene: "VEGFA", Replicate: 1, Value: ptr(24.0), Status: Raw},
		{Group: "treat", SampleID: "TREAT-1", Gene: "GAPDH", Replicate: 1, Value: ptr(20.0), Status: Raw},
		{Group: "treat", SampleID: "TREAT-1", Gene: "VEGFA", Replicate: 1, Value: ptr(22.0), Status: Raw},
		// Outlier replicate excluded on TREAT-1 must not break or bias mean
		{Group: "treat", SampleID: "TREAT-1", Gene: "VEGFA", Replicate: 2, Value: ptr(39.5), Status: Excluded},
		// TREAT-3 has valid GAPDH but VEGFA completely undetected (B5 T30)
		{Group: "treat", SampleID: "TREAT-3", Gene: "GAPDH", Replicate: 1, Value: ptr(20.0), Status: Raw},
		{Group: "treat", SampleID: "TREAT-3", Gene: "VEGFA", Replicate: 1, Value: nil, Status: Undetected},
		// TREAT-4 has all target replicates excluded
		{Group: "treat", SampleID: "TREAT-4", Gene: "GAPDH", Replicate: 1, Value: ptr(20.5), Status: Raw},
		{Group: "treat", SampleID: "TREAT-4", Gene: "VEGFA", Replicate: 1, Value: ptr(38.0), Status: Excluded},
	}
	res, err := AnalyzeQPCR(cells, "VEGFA", "GAPDH", "CTRL-1", Provenance{BatchID: "b1", EventID: "e1"})
	if err != nil {
		t.Fatalf("AnalyzeQPCR failed on undetected/excluded wells: %v", err)
	}
	if len(res.Groups) != 4 {
		t.Fatalf("expected 4 sample groups, got %d: %+v", len(res.Groups), res.Groups)
	}
	byID := map[string]QPCRGroup{}
	for _, g := range res.Groups {
		byID[g.SampleID] = g
	}
	if g := byID["TREAT-1"]; g.Status != "valid" || math.Abs(g.FoldChange-4.0) > 1e-9 || g.Excluded != 1 || g.TargetReplicates != 1 {
		t.Fatalf("TREAT-1 mismatch: %+v", g)
	}
	if g := byID["TREAT-3"]; g.Status != "undetected" || g.Undetected != 1 || g.TargetReplicates != 0 || g.ReferenceReplicates != 1 || g.ReferenceCq != 20.0 || g.FoldChange != 0 {
		t.Fatalf("TREAT-3 undetected mismatch: %+v", g)
	}
	if g := byID["TREAT-4"]; g.Status != "excluded" || g.Excluded != 1 || g.TargetReplicates != 0 || g.ReferenceReplicates != 1 || g.FoldChange != 0 {
		t.Fatalf("TREAT-4 excluded mismatch: %+v", g)
	}
}
