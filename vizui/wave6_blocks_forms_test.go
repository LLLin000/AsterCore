package vizui

import (
	"math"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/ui"
)

func TestMasterMixForm_AddRemoveEditReorderOverflowAndNoRawContainerID(t *testing.T) {
	tok := tokens.LightTokens()
	doc := &asterdoc.Document{
		Modules: []asterdoc.Module{{
			Kind: "plate",
			ID:   "plate-1",
			Plate: &asterdoc.Plate{
				Kind:    "plate",
				ID:      "plate-1",
				Schema:  1,
				Title:   "96孔荧光定量板",
				Format:  96,
				Rows:    8,
				Columns: 12,
				Groups:  map[string][]string{"Ctrl": {"A1", "A2"}, "Drug": {"A3", "A4"}},
			},
		}},
	}
	mm := asterdoc.DefaultMasterMixBlockModel()
	mm.SourceMode = "bound"
	mm.TargetRef = asterdoc.OperationTargetRef{ContainerID: "plate-1", Scope: asterdoc.ScopeAllOccupiedWells}
	var changed int
	st := &MasterMixState{
		ID:             "mm-form",
		Model:          mm,
		Doc:            doc,
		ContainerLabel: "96孔荧光定量板",
		Rev:            ui.NewSignal(uint64(1)),
		OnChange:       func() { changed++ },
	}
	tt := ui.NewTesterWith(func() { RenderMasterMixBlock(tok, st, false) }, 1180, 900, ui.TesterOptions{})
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	if strings.Contains(joined, "plate-1") {
		t.Fatalf("MasterMix UI leaked raw ContainerID plate-1:\n%s", joined)
	}
	assertHas(t, tt, "联动 96孔荧光定量板 · 4 孔", "+ 添加组分", "单孔µL", "余量%")

	// Add a component row
	origCount := len(st.Model.Components)
	if err := tt.Click("+ 添加组分"); err != nil {
		t.Fatalf("click add component: %v", err)
	}
	tt.Frame()
	if len(st.Model.Components) != origCount+1 || changed == 0 {
		t.Fatalf("expected component added and OnChange fired, len=%d changed=%d", len(st.Model.Components), changed)
	}

	// Switch to manual mode (blur active input first to simulate external reload)
	st.FocusedKey = ""
	st.Model.SourceMode = "manual"
	st.SyncFromExternal(st.Model, doc)
	tt.Frame()
	_, rxnField := findPairedTextField(t, tt, "反应", 1180)
	clickFieldAndTypeChars(t, tt, rxnField, "abc")
	if st.Model.ReactionCount == 0 {
		t.Fatal("invalid reaction count input must not zero model value")
	}
	assertHas(t, tt, "反应数必须为 ≥ 1 的整数")
	clickFieldAndTypeChars(t, tt, rxnField, "32")
	if st.Model.ReactionCount != 32 {
		t.Fatalf("expected ReactionCount=32, got %d", st.Model.ReactionCount)
	}

	// Overflow test: force fixed component > reaction volume (external reload after blur)
	st.FocusedKey = ""
	st.Model.Components = []scimath.MasterMixComponent{
		{ID: "c1", Name: "母液A", Mode: scimath.MasterMixModeFixedVol, StepOrder: 1, PerRxnUL: 15},
		{ID: "c2", Name: "母液B", Mode: scimath.MasterMixModeFixedVol, StepOrder: 2, PerRxnUL: 12},
	}
	st.Model.ReactionVolUL = 20
	st.SyncFromExternal(st.Model, doc)
	tt.Frame()
	assertHas(t, tt, "超容 +7.0 µL", "体积守恒阻断")
}

func TestAliquotTransferForm_AddEditDeadVolKindNoRawIDAndOverdraw(t *testing.T) {
	tok := tokens.LightTokens()
	var changed int
	st := &AliquotTransferState{
		ID:       "aliq-form",
		Model:    asterdoc.DefaultAliquotTransferModel(),
		Rev:      ui.NewSignal(uint64(1)),
		OnChange: func() { changed++ },
	}
	tt := ui.NewTesterWith(func() { RenderAliquotTransferBlock(tok, st, false) }, 1180, 960, ui.TesterOptions{})
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	if strings.Contains(joined, "tx-1") || strings.Contains(joined, "tx-2") {
		t.Fatalf("AliquotTransfer UI leaked raw row ID tx-1/tx-2:\n%s", joined)
	}
	assertHas(t, tt, "损耗明细", "+ 添加分装行", "母液µL", "单管µL", "管数", "目标管")
	if strings.Contains(joined, "管底死体积") {
		t.Fatalf("expected P3 管底死体积 collapsed by default")
	}
	if err := tt.Click("损耗明细"); err != nil {
		t.Fatalf("click 损耗明细: %v", err)
	}
	tt.Frame()
	assertHas(t, tt, "管底死体积", "移液损耗", "死容µL")

	// Add a transfer row
	origLen := len(st.Model.Rows)
	if err := tt.Click("+ 添加分装行"); err != nil {
		t.Fatalf("click add aliquot row: %v", err)
	}
	tt.Frame()
	if len(st.Model.Rows) != origLen+1 || changed == 0 {
		t.Fatalf("expected row added, got len=%d changed=%d", len(st.Model.Rows), changed)
	}

	// Trigger overdraw and verify danger badge + zero leaked tx-1
	st.Model.Rows[0].AliquotVolUL = 200
	st.SyncFromExternal(st.Model)
	tt.Frame()
	assertHas(t, tt, "体积超支阻断", "超支")
	if joined2 := strings.Join(tt.Texts(), "\n"); strings.Contains(joined2, "tx-1") {
		t.Fatalf("overdraw issue banner leaked raw tx-1:\n%s", joined2)
	}

	// Invalid draft preserves model value
	_, stkField := findPairedTextField(t, tt, "母液µL", 1180)
	prev := st.Model.Rows[0].StockVolUL
	clickFieldAndTypeChars(t, tt, stkField, "-50")
	if st.Model.Rows[0].StockVolUL != prev {
		t.Fatalf("invalid stock vol mutated model from %v to %v", prev, st.Model.Rows[0].StockVolUL)
	}
}

func TestMolarityForm_FourModesPurityDensityAndDraftGuard(t *testing.T) {
	tok := tokens.LightTokens()
	var changed int
	mod := asterdoc.BlankMolarityModel()
	mod.PurityPct = 98
	mod.SaltFactor = 1
	st := &MolarityState{
		ID:       "mol-form",
		Model:    mod,
		Rev:      ui.NewSignal(uint64(1)),
		OnChange: func() { changed++ },
	}
	tt := ui.NewTesterWith(func() { RenderMolarityBlock(tok, st, false) }, 1180, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "配溶液", "算浓度", "校正 · 纯度 98%", "MW g/mol", "目标浓度", "体积mL", "实称质量")
	if err := tt.Click("校正 · 纯度 98%"); err != nil {
		t.Fatalf("click 校正 drawer: %v", err)
	}
	tt.Frame()
	assertHas(t, tt, "纯度%", "盐型", "密度g/mL")

	// Switch between 算浓度 and 配溶液 modes + unit dropdown
	if err := tt.Click("算浓度"); err != nil {
		t.Fatalf("click molarity_from_mass: %v", err)
	}
	tt.Frame()
	if st.Model.Mode != "molarity_from_mass" {
		t.Fatalf("expected mode=molarity_from_mass, got %q", st.Model.Mode)
	}
	if err := tt.Click("配溶液"); err != nil {
		t.Fatalf("click mass_from_molarity: %v", err)
	}
	tt.Frame()
	st.prepUnitSig.Set("% w/v")
	tt.Frame()
	if st.Model.Mode != "percent_wv" {
		t.Fatalf("expected mode=percent_wv, got %q", st.Model.Mode)
	}
	st.prepUnitSig.Set("mg/mL")
	tt.Frame()
	if st.Model.Mode != "mgml_to_mm" {
		t.Fatalf("expected mode=mgml_to_mm, got %q", st.Model.Mode)
	}
	st.prepUnitSig.Set("mM")
	tt.Frame()

	// Select EtOH preset with density -> auto-opens calibration & shows liquid µL pipette badge
	if err := tt.Click("EtOH"); err != nil {
		t.Fatalf("click EtOH preset: %v", err)
	}
	tt.Frame()
	assertHas(t, tt, "液体移取")
	if changed == 0 {
		t.Fatal("expected OnChange callbacks on mode/preset switches")
	}

	// Invalid MW keeps user draft without zeroing
	_, mwField := findPairedTextField(t, tt, "MW g/mol", 1180)
	prevMW := st.Model.MWGPerMol
	clickFieldAndTypeChars(t, tt, mwField, "0")
	if st.Model.MWGPerMol != prevMW || math.IsNaN(st.Model.MWGPerMol) {
		t.Fatalf("invalid MW zeroed/mutated model: got %v want %v", st.Model.MWGPerMol, prevMW)
	}
	assertHas(t, tt, "分子量 MW 必须大于 0")
}

func TestCentrifugeForm_ModePresetsOverLimitAndDraftGuard(t *testing.T) {
	tok := tokens.LightTokens()
	var changed int
	mod := asterdoc.BlankCentrifugeModel()
	mod.MaxRotorRCF = 21300
	st := &CentrifugeState{
		ID:       "cent-form",
		Model:    mod,
		Rev:      ui.NewSignal(uint64(1)),
		OnChange: func() { changed++ },
	}
	tt := ui.NewTesterWith(func() { RenderCentrifugeBlock(tok, st, false) }, 1180, 900, ui.TesterOptions{})
	tt.Frame()
	assertHas(t, tt, "×g→RPM", "RPM→×g", "转子", "自定义", "目标×g", "温度°C", "时长min", "安全")
	if err := tt.Click("自定义"); err != nil {
		t.Fatalf("click 自定义 rotor drawer: %v", err)
	}
	tt.Frame()
	assertHas(t, tt, "r_max mm", "上限RPM", "上限×g")

	// Switch to A-4-62 rotor (max 4000 RPM / 3220 ×g) via dropdown while RCF=12000 -> exceeds ceiling!
	st.rotorSel.Set("a462")
	tt.Frame()
	assertHas(t, tt, "超转子上限")
	if changed == 0 {
		t.Fatal("expected OnChange callback after rotor preset")
	}

	// Re-open custom drawer for invalid radius check
	if err := tt.Click("自定义"); err != nil {
		t.Fatalf("re-open 自定义 drawer: %v", err)
	}
	tt.Frame()

	// Switch mode to RPM→×g
	if err := tt.Click("RPM→×g"); err != nil {
		t.Fatalf("click RPM→×g: %v", err)
	}
	tt.Frame()
	if st.Model.Mode != "rpm_to_rcf" {
		t.Fatalf("expected mode=rpm_to_rcf, got %q", st.Model.Mode)
	}

	// Invalid radius preserves model value without zeroing
	_, rField := findPairedTextField(t, tt, "r_max mm", 1180)
	prevR := st.Model.RadiusMM
	clickFieldAndTypeChars(t, tt, rField, "-10")
	if st.Model.RadiusMM != prevR {
		t.Fatalf("invalid radius mutated model from %v to %v", prevR, st.Model.RadiusMM)
	}
}

func TestReagentBudgetForm_AddRemoveWarningsNoPantryURIAndCriticalToggle(t *testing.T) {
	tok := tokens.LightTokens()
	var changed int
	st := &ReagentBudgetState{
		ID: "bud-form",
		Model: asterdoc.ReagentBudgetModel{
			ID:    "bud-1",
			Title: "试剂与耗材预算校验",
			Items: []asterdoc.ReagentBudgetItem{
				{ID: "i1", Name: "缓冲液 PBS", PantryURI: "pantry://pbs-1x", RequiredQty: 50, AvailableStock: 20, Unit: "mL", Critical: false},
				{ID: "i2", Name: "关键一抗", PantryURI: "pantry://ab-col1", RequiredQty: 10, AvailableStock: 2, Unit: "µL", Critical: true},
				{ID: "i3", Name: "胰蛋白酶-EDTA", PantryURI: "pantry://item/reag-tryp", RequiredQty: 20, AvailableStock: 8, Unit: "mL", Critical: true},
			},
		},
		Rev:      ui.NewSignal(uint64(1)),
		OnChange: func() { changed++ },
	}
	tt := ui.NewTesterWith(func() { RenderReagentBudgetBlock(tok, st, false) }, 1180, 900, ui.TesterOptions{})
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	for _, banned := range []string{"pantry://", "pantry", "库存://", "://", "pbs-1x", "ab-col1", "reag-tryp"} {
		if strings.Contains(strings.ToLower(joined), banned) {
			t.Fatalf("ReagentBudget UI leaked raw URI fragment %q:\n%s", banned, joined)
		}
	}
	// Both ev.Warnings (non-critical PBS) and ev.Blocks (critical antibody/trypsin) must appear in clean Chinese
	assertHas(t, tt, "缓冲液 PBS", "关键一抗", "胰蛋白酶-EDTA", "库存余量仅", "缺 30.0 mL", "缺 8.0 µL", "+ 添加物料")

	// Add a new row
	if err := tt.Click("+ 添加物料"); err != nil {
		t.Fatalf("click add reagent: %v", err)
	}
	tt.Frame()
	if len(st.Model.Items) != 4 || changed == 0 {
		t.Fatalf("expected 4 items after add, got %d changed=%d", len(st.Model.Items), changed)
	}

	// Toggle critical on PBS (first row "设关键")
	if err := tt.Click("设关键"); err != nil {
		t.Fatalf("click critical toggle: %v", err)
	}
	tt.Frame()
	if !st.Model.Items[0].Critical {
		t.Fatal("expected PBS Critical toggled to true")
	}
}
