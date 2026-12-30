package asterdoc

import (
	"math"
	"strings"
	"testing"
)

func TestGroupCompare_PairIDForwardedInDeltaDeltaCt(t *testing.T) {
	rows := []GroupCompareInputRow{}
	ctrlT := []float64{24.6, 25.0, 25.4, 24.8, 25.2}
	trtT := []float64{22.5, 22.9, 23.4, 22.8, 23.4}
	for i := range ctrlT {
		pid := "PAIR-" + string(rune('1'+i))
		rows = append(rows,
			GroupCompareInputRow{Group: "Control", SampleID: "C-" + pid, PairID: pid, Gene: "COL1A1", Value: ctrlT[i]},
			GroupCompareInputRow{Group: "Control", SampleID: "C-" + pid, PairID: pid, Gene: "GAPDH", IsReference: true, Value: 20.0},
			GroupCompareInputRow{Group: "DrugX", SampleID: "D-" + pid, PairID: pid, Gene: "COL1A1", Value: trtT[i]},
			GroupCompareInputRow{Group: "DrugX", SampleID: "D-" + pid, PairID: pid, Gene: "GAPDH", IsReference: true, Value: 20.0},
		)
	}

	gc := GroupCompareModel{
		ID:                      "gc-paired-qpcr",
		Title:                   "配对 qPCR ΔΔCt",
		CompareMode:             "ddct_qpcr",
		TestKind:                "paired_t",
		TestScale:               "delta_ct",
		AmplificationEfficiency: 2.0,
		ControlGroup:            "Control",
		ReferenceGene:           "GAPDH",
		TargetGene:              "COL1A1",
		Blinded:                 false,
		Rows:                    rows,
	}

	// Round-trip through YAML to prove pair_id column & row values persist.
	doc := roundTripModuleThroughAsterML(t, gc.ToBlockMap("gc-paired-qpcr"))
	parsed, ok := ParseGroupCompare(doc.Modules[0].Data)
	if !ok {
		t.Fatal("ParseGroupCompare failed")
	}

	ev := EvaluateGroupCompare(parsed)
	if !ev.Valid || ev.Comparison == nil || !ev.Comparison.Estimable {
		t.Fatalf("expected valid paired_t ddct_qpcr eval after PairID forwarding, got %+v", ev)
	}
	if ev.Comparison.TestKind != "paired_t" || ev.Comparison.DF1 != 4 || !ev.Comparison.Significant05 {
		t.Fatalf("unexpected paired_t stats: %+v", ev.Comparison)
	}

	// Wilcoxon signed-rank must also receive forwarded PairIDs in ddct_qpcr mode.
	parsed.TestKind = "wilcoxon_signed_rank"
	evW := EvaluateGroupCompare(parsed)
	if !evW.Valid || evW.Comparison == nil || evW.Comparison.TestKind != "wilcoxon_signed_rank" || evW.Comparison.Statistic != 0 {
		t.Fatalf("expected valid wilcoxon_signed_rank W=0 in ddct_qpcr mode, got %+v", evW)
	}

	// Unmatched pair triggers PairingWarn (never silently dropped).
	parsed.TestKind = "paired_t"
	parsed.Rows = append(parsed.Rows,
		GroupCompareInputRow{Group: "Control", SampleID: "C-UNMATCHED", PairID: "PAIR-9", Gene: "COL1A1", Value: 25.1},
		GroupCompareInputRow{Group: "Control", SampleID: "C-UNMATCHED", PairID: "PAIR-9", Gene: "GAPDH", IsReference: true, Value: 20.0},
	)
	evPartial := EvaluateGroupCompare(parsed)
	if !evPartial.Valid || !strings.Contains(evPartial.PairingWarn, "PAIR-9") {
		t.Fatalf("expected PairingWarn mentioning PAIR-9, got %+v", evPartial)
	}

	// Missing PairID in paired_t must error instead of silently downgrading to Welch t.
	noPair := parsed
	noPair.Rows = append([]GroupCompareInputRow(nil), rows...)
	for i := range noPair.Rows {
		noPair.Rows[i].PairID = ""
	}
	evErr := EvaluateGroupCompare(noPair)
	if evErr.Valid || !strings.Contains(evErr.Error, "PairID") {
		t.Fatalf("expected explicit PairID error (no silent downgrade), got %+v", evErr)
	}

	// Verify fold change approx 4x.
	if ev.DeltaDeltaCt == nil || math.Abs(ev.DeltaDeltaCt.Groups[1].MeanFoldChange-4.0) > 0.25 {
		t.Fatalf("unexpected fold change summary: %+v", ev.DeltaDeltaCt)
	}
}
