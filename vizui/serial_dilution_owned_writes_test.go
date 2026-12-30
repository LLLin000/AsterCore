package vizui

import (
	"math"
	"strings"
	"testing"

	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestSerialDilutionZeroOwnedWritesOnRenderMountAndExternalSync(t *testing.T) {
	tok := tokens.LightTokens()

	for _, compact := range []bool{false, true} {
		name := "full"
		if compact {
			name = "compact"
		}
		t.Run(name, func(t *testing.T) {
			var st *SerialDilutionBlockState
			var onChanges int
			rev := ui.NewSignal(uint64(1))
			extTop, extFactor, extSteps, extVol, extDead := 100.0, 2.0, 6, 200.0, 20.0
			extUnit := "ng/mL"
			extStock := 500.0
			doExternalSync := false

			tt := ui.NewTesterWith(func() {
				ui.DynamicOn(rev.Get, func(uint64) {
					if st == nil {
						// Mirrors host mount pattern in asterdoc/widget_ops.go.
						st = NewSerialDilutionBlockState("OWNED写校验梯度", extTop, extFactor, extSteps, extVol)
						st.ID = "sd-owned-" + name
						st.ConcUnit = extUnit
						st.Mode = "equal_volume_discard"
						st.StockConc = extStock
						st.DeadVolumeUL = extDead
						st.IncludeZero = false
						st.Compact = compact
						if compact {
							st.Expanded = ui.NewSignal(true)
						}
						st.OnChange = func() { onChanges++ }
						st.SyncDraftsFromModel()
					} else if doExternalSync {
						st.ConcUnit = extUnit
						st.StockConc = extStock
						st.SyncFromExternal(extTop, extFactor, extSteps, extVol, extDead, false)
						doExternalSync = false
					}
					RenderSerialDilutionBlock(tok, st, false)
				})
			}, 1180, 900, ui.TesterOptions{})

			tt.Frame()

			if ow := tt.OwnedWrites(); len(ow) > 0 {
				t.Fatalf("mount emitted OwnedWrites: %v", ow)
			}
			if se := tt.StaticEffects(); len(se) > 0 {
				t.Fatalf("mount emitted StaticEffects: %v", se)
			}
			if onChanges != 0 {
				t.Fatalf("mount triggered spurious OnChange (%d) — SCI-002.5 violation", onChanges)
			}
			if st.ConcUnit != "ng/mL" || st.unitDraft.Peek() != "ng/mL" {
				t.Fatalf("expected ConcUnit/unitDraft=ng/mL on frame 1, got %q / %q", st.ConcUnit, st.unitDraft.Peek())
			}
			if st.deadDraft.Peek() != "20" || st.stockConcDraft.Peek() != "500" || math.Abs(st.overfillSig.Peek()-10) > 1e-6 {
				t.Fatalf("expected frame-1 synced drafts dead=20 stock=500 overfill=10, got dead=%q stock=%q overfill=%v",
					st.deadDraft.Peek(), st.stockConcDraft.Peek(), st.overfillSig.Peek())
			}

			// External YAML/Undo update inside render pass while 起始浓度 is focused:
			// must emit zero OwnedWrites, preserve focused draft, and update unfocused drafts.
			st.setFocusedKey(st.keyPrefix(compact)+":起始浓度", true)
			st.topDraft.Set("123.")
			extTop = 250
			extFactor = 5
			extSteps = 4
			extVol = 100
			extDead = 15
			extUnit = "mM"
			extStock = 1000
			doExternalSync = true
			rev.Set(rev.Peek() + 1)
			tt.Frame()

			if ow := tt.OwnedWrites(); len(ow) > 0 {
				t.Fatalf("external sync during render emitted OwnedWrites: %v", ow)
			}
			if se := tt.StaticEffects(); len(se) > 0 {
				t.Fatalf("external sync during render emitted StaticEffects: %v", se)
			}
			if st.topDraft.Peek() != "123." {
				t.Fatalf("focused draft was clobbered during external sync: got %q, want %q", st.topDraft.Peek(), "123.")
			}
			if st.factorDraft.Peek() != "5" || st.stepsDraft.Peek() != "4" || st.volDraft.Peek() != "100" || st.deadDraft.Peek() != "15" {
				t.Fatalf("unfocused drafts failed to sync: factor=%q steps=%q vol=%q dead=%q",
					st.factorDraft.Peek(), st.stepsDraft.Peek(), st.volDraft.Peek(), st.deadDraft.Peek())
			}
			if st.unitDraft.Peek() != "mM" || st.ConcUnit != "mM" || st.stockConcDraft.Peek() != "1000" {
				t.Fatalf("unit/stock failed to sync: unit=%q/%q stock=%q", st.ConcUnit, st.unitDraft.Peek(), st.stockConcDraft.Peek())
			}
			if math.Abs(st.overfillSig.Peek()-15) > 1e-6 {
				t.Fatalf("expected overfill=15, got %v", st.overfillSig.Peek())
			}
			if onChanges != 0 {
				t.Fatalf("external sync triggered spurious OnChange (%d)", onChanges)
			}

			// Verify unit change via signal still propagates to model and fires OnChange.
			st.unitDraft.Set("µM")
			tt.Frame()
			if st.ConcUnit != "µM" || onChanges != 1 {
				t.Fatalf("expected unit change propagation to µM with OnChange=1, got ConcUnit=%q onChanges=%d", st.ConcUnit, onChanges)
			}
			if ow := tt.OwnedWrites(); len(ow) > 0 {
				t.Fatalf("unit change emitted OwnedWrites: %v", ow)
			}
		})
	}
}

func TestSerialDilutionWatchUnitDraftSyncsDirectMutationWithoutOwnedWrites(t *testing.T) {
	tok := tokens.LightTokens()
	st := NewSerialDilutionBlockState("直接修改单位", 100, 2, 4, 100)
	st.ConcUnit = "nM" // intentionally diverge from unitDraft ("µM") before mount
	var onChanges int
	st.OnChange = func() { onChanges++ }

	tt := ui.NewTesterWith(func() {
		RenderSerialDilutionBlock(tok, st, false)
	}, 1180, 900, ui.TesterOptions{})
	tt.Frame()

	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Fatalf("direct ConcUnit divergence mount emitted OwnedWrites: %v", ow)
	}
	if onChanges != 0 {
		t.Fatalf("direct ConcUnit divergence triggered spurious OnChange (%d)", onChanges)
	}
	if st.ConcUnit != "nM" || st.unitDraft.Peek() != "nM" {
		t.Fatalf("expected ConcUnit/unitDraft aligned to nM, got %q / %q", st.ConcUnit, st.unitDraft.Peek())
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "nM") {
		t.Fatalf("expected rendered text to include nM")
	}
}
