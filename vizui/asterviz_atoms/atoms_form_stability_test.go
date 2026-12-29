package asterviz_atoms_test

import (
	"testing"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/vizui/asterviz_atoms"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestRenderSelectAndToggle_RoundTripDispatchStability(t *testing.T) {
	tok := tokens.LightTokens()

	host := newMockHost()
	var dispatchLog []string
	doc := &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            "form_roundtrip_test",
		Root:          "root",
		StateDecls: []ir.StateDecl{
			{ID: "mode", Type: ir.StateEnum, Value: "A", Options: []string{"A", "B", "C"}},
			{ID: "flag", Type: ir.StateBool, Value: false},
		},
		Nodes: map[string]*ir.ComponentInstance{
			"root": {
				ID:           "root",
				DefID:        "column",
				SlotChildren: map[string][]string{"children": {"sel-mode", "tog-flag"}},
			},
			"sel-mode": {
				ID:    "sel-mode",
				DefID: "select",
				Props: map[string]any{
					"label":   "模式",
					"options": []any{"A", "B", "C"},
				},
				Bindings: map[string]string{
					"value": "$state.mode",
				},
			},
			"tog-flag": {
				ID:    "tog-flag",
				DefID: "toggle",
				Props: map[string]any{
					"label": "启用校正",
				},
				Bindings: map[string]string{
					"value": "$state.flag",
				},
			},
		},
	}
	reader := &mockReader{
		state: map[string]any{
			"mode": "A",
			"flag": false,
		},
	}
	recHost := &recordingHost{
		mockHost: host,
		onSet: func(id string, v any) {
			if id == "mode" || id == "flag" {
				dispatchLog = append(dispatchLog, id+"="+toStr(v))
			}
		},
	}

	tt := ui.NewTesterWith(func() {
		asterviz_atoms.RenderDocumentIR(doc, tok, reader, recHost, asterviz_atoms.WithDensity(asterviz_atoms.DensityBody))
	}, 640, 320, ui.TesterOptions{})
	tt.Frame()

	// Initial mount must not emit spurious SetState calls.
	if len(dispatchLog) != 0 {
		t.Fatalf("expected 0 initial SetState emissions, got %v", dispatchLog)
	}

	// Select B -> then back to A (must dispatch A, not drop it because it matches initial!).
	if err := tt.Click("B"); err != nil {
		t.Fatalf("click B: %v", err)
	}
	tt.Frame()
	if err := tt.Click("A"); err != nil {
		t.Fatalf("click A: %v", err)
	}
	tt.Frame()

	// Toggle false -> true -> false (must dispatch false back to host).
	if err := tt.Click("启用校正"); err != nil {
		t.Fatalf("click toggle on: %v", err)
	}
	tt.Frame()
	if err := tt.Click("启用校正"); err != nil {
		t.Fatalf("click toggle off: %v", err)
	}
	tt.Frame()

	want := []string{"mode=B", "mode=A", "flag=true", "flag=false"}
	if len(dispatchLog) != len(want) {
		t.Fatalf("expected round-trip dispatches %v, got %v", want, dispatchLog)
	}
	for i := range want {
		if dispatchLog[i] != want[i] {
			t.Fatalf("dispatch[%d] = %v, want %v (full=%v)", i, dispatchLog[i], want[i], dispatchLog)
		}
	}
}

type recordingHost struct {
	*mockHost
	onSet func(id string, v any)
}

func (r *recordingHost) SetState(stateID string, value any) {
	r.mockHost.SetState(stateID, value)
	if r.onSet != nil {
		r.onSet(stateID, value)
	}
}

func toStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}
