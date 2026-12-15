package asterdoc

import (
	"fmt"
	"math"
	"testing"

	"gopkg.in/yaml.v3"
)

func roundTripModuleThroughAsterML(t *testing.T, raw map[string]any) *Document {
	t.Helper()
	b, err := yaml.Marshal(raw)
	if err != nil {
		t.Fatalf("yaml.Marshal: %v", err)
	}
	src := fmt.Sprintf("---\ntitle: Wave 5 RoundTrip\n---\n\n# 1. 步骤一\n\n```asterlab\n%s```\n", string(b))
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("asterdoc.Parse failed: %v\nsource:\n%s", err, src)
	}
	if len(doc.Modules) == 0 {
		t.Fatalf("expected parsed module, got 0")
	}
	return doc
}

func TestWave5Models_RoundTripAndScientificGuards(t *testing.T) {
	// 1. SC-08 Factorial Matrix
	fac := DefaultFactorialMatrixModel()
	facSum := EvaluateFactorialMatrix(fac)
	if facSum.ExpectedCombinations != 4 || facSum.TotalBiologicalUnits != 12 || facSum.TotalTechnicalWells != 36 || !facSum.Balanced {
		t.Fatalf("unexpected factorial summary: %+v", facSum)
	}
	docFac := roundTripModuleThroughAsterML(t, fac.ToBlockMap("table-fac"))
	parsedFac, ok := ParseFactorialMatrix(docFac.Modules[0].Data)
	if !ok || len(parsedFac.Cells) != 4 || len(parsedFac.Factors) != 2 {
		t.Fatalf("ParseFactorialMatrix round-trip failed: ok=%v cells=%d", ok, len(parsedFac.Cells))
	}

	// 2. SC-18 Workflow Fork/Join DAG + cycle hard-block
	dag := DefaultWorkflowDAGModel()
	dagEval := EvaluateWorkflowDAG(dag)
	if dagEval.HasCycle || len(dagEval.TopoOrder) != 4 || dagEval.CriticalPathMin != 170 {
		t.Fatalf("unexpected DAG eval: %+v", dagEval)
	}
	docDAG := roundTripModuleThroughAsterML(t, dag.ToBlockMap("subflow-dag"))
	parsedDAG, ok := ParseWorkflowDAGFromSubflow(docDAG.Modules[0].Data)
	if !ok || len(parsedDAG.Nodes) != 4 {
		t.Fatalf("ParseWorkflowDAGFromSubflow round-trip failed: ok=%v", ok)
	}
	// Inject cycle n-split -> n-join
	badDAG := dag
	badDAG.Nodes[0].ParentIDs = []string{"n-join"}
	badEval := EvaluateWorkflowDAG(badDAG)
	if !badEval.HasCycle || len(badEval.Issues) == 0 || !badEval.Issues[0].Blocking {
		t.Fatalf("expected cycle hard-block, got %+v", badEval)
	}

	// 3. SC-19 1->N Aliquot Transfer + volume conservation hard-block
	aliq := DefaultAliquotTransferModel()
	aliqEval := EvaluateAliquotTransfer(aliq)
	if aliqEval.TotalAliquots != 6 || aliqEval.TotalDispensedUL != 480 || aliqEval.TotalDeadUL != 30 || aliqEval.TotalRemainingUL != 90 || len(aliqEval.Issues) != 0 {
		t.Fatalf("unexpected aliquot eval: %+v", aliqEval)
	}
	docAliq := roundTripModuleThroughAsterML(t, aliq.ToBlockMap("table-aliquot"))
	parsedAliq, ok := ParseAliquotTransfer(docAliq.Modules[0].Data)
	if !ok || len(parsedAliq.Rows) != 2 {
		t.Fatalf("ParseAliquotTransfer round-trip failed: ok=%v", ok)
	}
	badAliq := aliq
	badAliq.Rows[0].AliquotVolUL = 100 // 3*100 + 15 = 315 > 300 stock!
	badAliqEval := EvaluateAliquotTransfer(badAliq)
	if len(badAliqEval.Issues) == 0 || !badAliqEval.Issues[0].Blocking || badAliqEval.Issues[0].Code != "volume_conservation_violation" {
		t.Fatalf("expected volume_conservation_violation hard-block, got %+v", badAliqEval.Issues)
	}

	// 4. SC-20 Troubleshooting If/Else QC Gate
	qc := DefaultQCGateModel()
	qc.Gates[0].Outcome = "fail"
	qcEval := EvaluateQCGates(qc)
	if !qcEval.HasAbortTriggered || qcEval.FailedCount != 1 {
		t.Fatalf("expected abort triggered on failing abort_on_fail gate, got %+v", qcEval)
	}
	docQC := roundTripModuleThroughAsterML(t, qc.ToBlockMap("check-qc"))
	parsedQC, ok := ParseQCGatesFromChecklist(docQC.Modules[0].Data)
	if !ok || len(parsedQC.Gates) != 2 || parsedQC.Gates[0].Outcome != "fail" {
		t.Fatalf("ParseQCGatesFromChecklist round-trip failed: ok=%v gates=%+v", ok, parsedQC.Gates)
	}

	// 5. SC-22 Multi-day Schedule Calendar + ±1d downstream cascade shift
	cal := DefaultScheduleCalendarModel()
	shifted, err := ShiftEventDay(&cal, "ev-d3", 1)
	if err != nil {
		t.Fatalf("ShiftEventDay(+1): %v", err)
	}
	if len(shifted) != 3 {
		t.Fatalf("expected 3 cascaded events (ev-d3, ev-d7, ev-d14), got %v", shifted)
	}
	if cal.Events[1].DayOffset != 4 || cal.Events[2].DayOffset != 8 || cal.Events[3].DayOffset != 15 {
		t.Fatalf("expected shifted days 4/8/15, got %d/%d/%d", cal.Events[1].DayOffset, cal.Events[2].DayOffset, cal.Events[3].DayOffset)
	}
	docCal := roundTripModuleThroughAsterML(t, cal.ToBlockMap("timer-cal"))
	parsedCal, ok := ParseScheduleCalendarFromTimer(docCal.Modules[0].Data)
	if !ok || len(parsedCal.Events) != 4 || parsedCal.Events[3].DayOffset != 15 {
		t.Fatalf("ParseScheduleCalendarFromTimer round-trip failed: ok=%v ev=%+v", ok, parsedCal.Events)
	}

	// 6. SC-27 Group Compare & ΔΔCt + blinding guard + audited unblinding
	gc := DefaultGroupCompareModel()
	gcEval := EvaluateGroupCompare(gc)
	if !gcEval.Valid || gcEval.DeltaDeltaCt == nil || !gcEval.DeltaDeltaCt.Blinded {
		t.Fatalf("expected valid blinded ddct eval, got %+v", gcEval)
	}
	for _, g := range gcEval.DeltaDeltaCt.Groups {
		if g.DisplayGroup == "Control" || g.DisplayGroup == "DrugX" {
			t.Fatalf("blinded mode leaked real group label: %q", g.DisplayGroup)
		}
		if g.Group == "DrugX" && math.Abs(g.MeanFoldChange-4.0) > 0.05 {
			t.Fatalf("expected ~4.0x fold change, got %f", g.MeanFoldChange)
		}
	}
	if err := UnblindGroupCompare(&gc, "Dr.Lin", "主指标已完成核查，按方案解盲", "2026-12-17T10:00:00Z"); err != nil {
		t.Fatalf("UnblindGroupCompare: %v", err)
	}
	docGC := roundTripModuleThroughAsterML(t, gc.ToBlockMap("table-gc"))
	parsedGC, ok := ParseGroupCompare(docGC.Modules[0].Data)
	if !ok || parsedGC.Blinded || len(parsedGC.UnblindAudit) != 1 || parsedGC.TestScale != "delta_ct" {
		t.Fatalf("ParseGroupCompare round-trip failed: ok=%v blinded=%v audit=%d scale=%q", ok, parsedGC.Blinded, len(parsedGC.UnblindAudit), parsedGC.TestScale)
	}

	// Verify BlindRedactedView strips real group labels & SampleIDs while preserving quantitative ΔCt
	defGC := DefaultGroupCompareModel()
	red := defGC.BlindRedactedView()
	if !red.Blinded || red.ControlGroup == "Control" || len(red.Rows) == 0 || red.Rows[0].Group == "Control" || red.Rows[0].SampleID == "Ctrl-U1" {
		t.Fatalf("BlindRedactedView leaked real identity: ctrl=%q row0=%+v", red.ControlGroup, red.Rows[0])
	}

	// Verify Blank templates never fabricate Ct measurements or confounded BlockIDs
	blankFac := BlankFactorialMatrixModel()
	if blankFac.Cells[0].BlockID != "" {
		t.Fatalf("BlankFactorialMatrixModel must not auto-confound BlockID, got %q", blankFac.Cells[0].BlockID)
	}
	blankGC := BlankGroupCompareModel("")
	if len(blankGC.Rows) != 0 {
		t.Fatalf("BlankGroupCompareModel must have 0 fabricated Ct rows, got %d", len(blankGC.Rows))
	}

	// Verify multi-row cumulative source overflow & duplicate dest tube protection on SC-19
	cumAliq := AliquotTransferModel{
		ID: "aliq-cum",
		Rows: []AliquotTransferRow{
			{ID: "r1", SourceID: "Tube-A", StockVolUL: 200, DeadVolUL: 10, AliquotVolUL: 50, DestIDs: []string{"D1", "D2"}}, // 110 uL
			{ID: "r2", SourceID: "Tube-A", StockVolUL: 200, DeadVolUL: 10, AliquotVolUL: 50, DestIDs: []string{"D3", "D4"}}, // +110 = 220 > 200!
		},
	}
	cumEval := EvaluateAliquotTransfer(cumAliq)
	foundCum := false
	for _, iss := range cumEval.Issues {
		if iss.Code == "cumulative_volume_overflow" && iss.Blocking {
			foundCum = true
		}
	}
	if !foundCum {
		t.Fatalf("expected cumulative_volume_overflow blocking issue, got %+v", cumEval.Issues)
	}
	dupAliq := AliquotTransferModel{
		ID: "aliq-dup",
		Rows: []AliquotTransferRow{
			{ID: "r1", SourceID: "Tube-A", StockVolUL: 300, DeadVolUL: 10, AliquotVolUL: 50, DestIDs: []string{"D1"}},
			{ID: "r2", SourceID: "Tube-B", StockVolUL: 300, DeadVolUL: 10, AliquotVolUL: 50, DestIDs: []string{"D1"}},
		},
	}
	dupEval := EvaluateAliquotTransfer(dupAliq)
	foundDup := false
	for _, iss := range dupEval.Issues {
		if iss.Code == "duplicate_dest_tube_id" && iss.Blocking {
			foundDup = true
		}
	}
	if !foundDup {
		t.Fatalf("expected duplicate_dest_tube_id blocking issue, got %+v", dupEval.Issues)
	}

	// Verify QC gate DependentOperationIDs round-trip
	qcDeps := BlankQCGateModel(map[string][]string{"qc-rna-purity": {"op-qpcr"}})
	docQCDeps := roundTripModuleThroughAsterML(t, qcDeps.ToBlockMap("check-qc-deps"))
	parsedQCDeps, ok := ParseQCGatesFromChecklist(docQCDeps.Modules[0].Data)
	if !ok || len(parsedQCDeps.Gates[0].DependentOperationIDs) != 1 || parsedQCDeps.Gates[0].DependentOperationIDs[0] != "op-qpcr" {
		t.Fatalf("expected dependent_op_ids round-trip, got %+v", parsedQCDeps.Gates[0])
	}
}
