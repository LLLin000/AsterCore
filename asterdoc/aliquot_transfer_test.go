package asterdoc

import (
	"math"
	"testing"
)

func hasAliquotIssue(ev AliquotTransferEval, code string, blocking bool) bool {
	for _, iss := range ev.Issues {
		if iss.Code == code && iss.Blocking == blocking {
			return true
		}
	}
	return false
}

func TestAliquotTransfer_DeadVolumeKindAndGuards(t *testing.T) {
	// 1. unrecoverable_holdup counted ONCE per unique SourceID (max declared value).
	holdup := AliquotTransferModel{
		ID: "aliq-holdup",
		Rows: []AliquotTransferRow{
			{ID: "r1", SourceID: "Tube-A", StockVolUL: 200, DeadVolUL: 15, DeadVolumeKind: "unrecoverable_holdup", AliquotVolUL: 40, DestIDs: []string{"A1", "A2"}}, // 80
			{ID: "r2", SourceID: "Tube-A", StockVolUL: 200, DeadVolUL: 20, DeadVolumeKind: "unrecoverable_holdup", AliquotVolUL: 40, DestIDs: []string{"A3", "A4"}}, // 80
		},
	}
	evH := EvaluateAliquotTransfer(holdup)
	if evH.TotalDeadUL != 20 || evH.TotalDispensedUL != 160 || evH.TotalRemainingUL != 20 {
		t.Fatalf("expected holdup max=20 dispensed=160 rem=20, got %+v", evH)
	}
	if len(evH.Issues) != 0 {
		t.Fatalf("unexpected issues: %+v", evH.Issues)
	}

	// 2. pipetting_loss summed per row; mixed with unrecoverable_holdup gives max(holdup) + sum(loss).
	mixed := AliquotTransferModel{
		ID: "aliq-mixed",
		Rows: []AliquotTransferRow{
			{ID: "r1", SourceID: "Tube-M", StockVolUL: 200, DeadVolUL: 15, DeadVolumeKind: "unrecoverable_holdup", AliquotVolUL: 50, DestIDs: []string{"M1"}},
			{ID: "r2", SourceID: "Tube-M", StockVolUL: 200, DeadVolUL: 5, DeadVolumeKind: "pipetting_loss", AliquotVolUL: 50, DestIDs: []string{"M2"}},
			{ID: "r3", SourceID: "Tube-M", StockVolUL: 200, DeadVolUL: 7, DeadVolumeKind: "pipetting_loss", AliquotVolUL: 50, DestIDs: []string{"M3"}},
		},
	}
	evM := EvaluateAliquotTransfer(mixed)
	if evM.TotalDeadUL != 27 || evM.TotalRemainingUL != 23 {
		t.Fatalf("expected mixed dead=27 rem=23, got %+v", evM)
	}

	// 3. Multi-row same-source low_residual_volume (<10 uL).
	lowRem := AliquotTransferModel{
		ID: "aliq-low",
		Rows: []AliquotTransferRow{
			{ID: "r1", SourceID: "Tube-L", StockVolUL: 100, DeadVolUL: 5, DeadVolumeKind: "pipetting_loss", AliquotVolUL: 40, DestIDs: []string{"L1"}},
			{ID: "r2", SourceID: "Tube-L", StockVolUL: 100, DeadVolUL: 8, DeadVolumeKind: "pipetting_loss", AliquotVolUL: 40, DestIDs: []string{"L2"}},
		},
	}
	evL := EvaluateAliquotTransfer(lowRem) // 80 + 13 = 93, rem = 7 < 10
	if !hasAliquotIssue(evL, "low_residual_volume", false) {
		t.Fatalf("expected low_residual_volume warning for multi-row source, got %+v", evL.Issues)
	}

	// 4. Conflicting StockVolUL on same SourceID.
	conflict := AliquotTransferModel{
		ID: "aliq-conflict",
		Rows: []AliquotTransferRow{
			{ID: "r1", SourceID: "Tube-C", StockVolUL: 200, DeadVolUL: 10, AliquotVolUL: 30, DestIDs: []string{"C1"}},
			{ID: "r2", SourceID: "Tube-C", StockVolUL: 150, DeadVolUL: 10, AliquotVolUL: 30, DestIDs: []string{"C2"}},
		},
	}
	if evC := EvaluateAliquotTransfer(conflict); !hasAliquotIssue(evC, "source_stock_conflict", true) {
		t.Fatalf("expected source_stock_conflict, got %+v", evC.Issues)
	}

	// 5. Cumulative ActualDrawnUL overflow across rows.
	drawn := AliquotTransferModel{
		ID: "aliq-drawn",
		Rows: []AliquotTransferRow{
			{ID: "r1", SourceID: "Tube-D", StockVolUL: 100, DeadVolUL: 5, AliquotVolUL: 30, DestIDs: []string{"D1"}, ActualDrawnUL: 60},
			{ID: "r2", SourceID: "Tube-D", StockVolUL: 100, DeadVolUL: 5, AliquotVolUL: 30, DestIDs: []string{"D2"}, ActualDrawnUL: 55},
		},
	}
	if evD := EvaluateAliquotTransfer(drawn); !hasAliquotIssue(evD, "actual_drawn_overflow", true) {
		t.Fatalf("expected cumulative actual_drawn_overflow, got %+v", evD.Issues)
	}

	// 6. Negative & NaN ActualDrawnUL / DeadVolUL rejected.
	bad := AliquotTransferModel{
		ID: "aliq-bad",
		Rows: []AliquotTransferRow{
			{ID: "r1", SourceID: "Tube-B", StockVolUL: 100, DeadVolUL: 5, AliquotVolUL: 20, DestIDs: []string{"B1"}, ActualDrawnUL: -1},
			{ID: "r2", SourceID: "Tube-B2", StockVolUL: 100, DeadVolUL: math.NaN(), AliquotVolUL: 20, DestIDs: []string{"B2"}},
		},
	}
	evB := EvaluateAliquotTransfer(bad)
	invalidCnt := 0
	for _, iss := range evB.Issues {
		if iss.Code == "invalid_transfer_volume" && iss.Blocking {
			invalidCnt++
		}
	}
	if invalidCnt != 2 {
		t.Fatalf("expected 2 invalid_transfer_volume blocking issues, got %+v", evB.Issues)
	}
}
