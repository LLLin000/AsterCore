package chatfence

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestParseAsterLabFenceAndSanitizeInternalIDs(t *testing.T) {
	raw := `type: plate
title: 96孔板 CCK-8 布局 SC-01 blk-plate-1
format: 96
replicates: 3
overage_pct: 10`

	parsed := ParseAsterLabFence(raw)
	if !parsed.OK {
		t.Fatalf("expected ParseAsterLabFence OK=true")
	}
	if parsed.Kind != "plate" {
		t.Fatalf("Kind = %q, want plate", parsed.Kind)
	}
	if parsed.Data == nil || intField(parsed.Data, "format", 0) != 96 {
		t.Fatalf("expected parsed Data with format=96, got %#v", parsed.Data)
	}
	if parsed.KindLabel != "孔板布局" {
		t.Fatalf("KindLabel = %q, want 孔板布局", parsed.KindLabel)
	}
	if strings.Contains(parsed.Title, "SC-01") || strings.Contains(parsed.Title, "blk-") {
		t.Fatalf("title must not leak internal IDs: %q", parsed.Title)
	}
	if !strings.HasPrefix(parsed.FencedBlock, "```asterlab\n") {
		t.Fatalf("expected fenced asterlab snippet, got %q", parsed.FencedBlock)
	}
}

func TestParseAsterLabFencePopulatesKindAndData(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantKind string
		checkKey string
	}{
		{
			name: "plate_layout",
			raw: `kind: plate_layout
title: 96孔板实验布局
format: 96
mode: edge_pbs_moat
replicates: 4
overage_pct: 15`,
			wantKind: "plate_layout",
			checkKey: "mode",
		},
		{
			name: "ratio_dilution",
			raw: `kind: ratio_dilution
title: Ki67 一抗工作液
stock_name: Ki67 一抗
diluent_name: 抗体稀释液
ratio_denom: 200
target_count: 24
volume_per_target_ul: 100
overage_pct: 10`,
			wantKind: "ratio_dilution",
			checkKey: "ratio_denom",
		},
		{
			name: "serial_dilution",
			raw: `kind: serial_dilution
title: BSA 标准品梯度稀释
top_conc: 2000
conc_unit: µg/mL
dilution_factor: 2
steps: 6
target_step_volume_ul: 100
dead_volume_ul: 20`,
			wantKind: "serial_dilution",
			checkKey: "dilution_factor",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed := ParseAsterLabFence(tc.raw)
			if !parsed.OK {
				t.Fatalf("ParseAsterLabFence returned OK=false")
			}
			if parsed.Kind != tc.wantKind {
				t.Fatalf("Kind = %q, want %q", parsed.Kind, tc.wantKind)
			}
			if parsed.Data == nil {
				t.Fatalf("expected non-nil Data")
			}
			if _, ok := parsed.Data[tc.checkKey]; !ok {
				t.Fatalf("expected key %q in Data, got %#v", tc.checkKey, parsed.Data)
			}
		})
	}
}

func TestPrepareSVGSrcAndBackdropDetection(t *testing.T) {
	raw := `<svg width="200" height="100"><rect x="10" y="10" width="80" height="40" stroke="#000000" fill="none"/></svg>`
	svg, norm, err := PrepareSVGSrc(raw)
	if err != nil || svg == nil {
		t.Fatalf("PrepareSVGSrc failed: %v", err)
	}
	if !strings.Contains(norm, `xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("expected xmlns auto-inserted, got %q", norm)
	}
	if !NeedsLightBackdrop(norm, true) {
		t.Fatal("expected dark-ink transparent SVG to request light backdrop in dark mode")
	}
	if NeedsLightBackdrop(norm, false) {
		t.Fatal("light mode should not need special light backdrop plate")
	}

	if _, _, err := PrepareSVGSrc("not an svg"); err == nil {
		t.Fatal("expected invalid SVG to return error for graceful fallback")
	}
}

func TestParseDelimitedTableAndTruncateCap(t *testing.T) {
	var b strings.Builder
	b.WriteString("well,group,od450\n")
	for i := 0; i < 30; i++ {
		b.WriteString("A1,Control,0.85\n")
	}
	tbl, err := ParseDelimitedTable(b.String(), ',', 10)
	if err != nil {
		t.Fatalf("ParseDelimitedTable failed: %v", err)
	}
	if len(tbl.Headers) != 3 || len(tbl.Rows) != 10 || tbl.TotalRows != 30 || !tbl.Truncated {
		t.Fatalf("unexpected table result: headers=%d rows=%d total=%d trunc=%v", len(tbl.Headers), len(tbl.Rows), tbl.TotalRows, tbl.Truncated)
	}
}

func TestResolveScientificCodeLink(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		// All 16 supported scientific URI schemes
		{"doi://10.1038/s41586-024-00001-1", "doi://10.1038/s41586-024-00001-1", true},
		{"pmid://38123456", "pmid://38123456", true},
		{"pmc://PMC10987654", "pmc://PMC10987654", true},
		{"vault://exp/cck8.asterml", "vault://exp/cck8.asterml", true},
		{"pantry://pbs-10x", "pantry://pbs-10x", true},
		{"vivarium://cages/C-101", "vivarium://cages/C-101", true},
		{"calendar://upcoming", "calendar://upcoming", true},
		{"reagent://ab15580", "reagent://ab15580", true},
		{"timer://bench", "timer://bench", true},
		{"krt://rows", "krt://rows", true},
		{"source://protocol-v2", "source://protocol-v2", true},
		{"rrid://AB_443209", "rrid://AB_443209", true},
		{"gallery://photo/20261225_WB_SMP_001", "gallery://photo/20261225_WB_SMP_001", true},
		{"GALLERY://photos?tags=IF,DAPI", "GALLERY://photos?tags=IF,DAPI", true},
		{"run://current", "run://current", true},
		{"ui://state", "ui://state", true},
		{"cfg://prefs/theme_preset", "cfg://prefs/theme_preset", true},
		// Workspace file:line paths
		{"exp/cck8.asterml:L42", "vault://exp/cck8.asterml#L42", true},
		{"plate.csv", "vault://plate.csv", true},
		// Rejections: bare prefixes, whitespace/CR, unknown schemes
		{"doi://", "", false},
		{"vault://", "", false},
		{"plain text with spaces", "", false},
		{"gallery://photo/has space", "", false},
		{"run://current\r\nextra", "", false},
	}
	for _, tc := range cases {
		got, ok := ResolveScientificCodeLink(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ResolveScientificCodeLink(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestApplyRegistersAllFenceHandlers(t *testing.T) {
	calledLoad := false
	calledLink := false
	opts := Apply(&markdown.Options{}, Config{
		Tokens:     tokens.LightTokens(),
		OnOpenLink: func(string) { calledLink = true },
		LoadImage: func(string) (ui.ImageSource, error) {
			calledLoad = true
			return nil, nil
		},
	})
	for _, lang := range []string{"asterlab", "asterml", "svg", "diff", "csv", "tsv"} {
		if opts.Code[lang] == nil {
			t.Errorf("missing registered fence handler for %q", lang)
		}
	}
	if opts.CodeLink == nil {
		t.Error("expected CodeLink hook registered")
	}
	if opts.LoadImage == nil {
		t.Fatal("expected Config.LoadImage wired onto markdown.Options.LoadImage")
	}
	_, _ = opts.LoadImage("vault://assets/chart.png")
	if !calledLoad {
		t.Error("expected wired LoadImage callback to invoke Config.LoadImage")
	}
	if opts.OnLink == nil {
		t.Fatal("expected Config.OnOpenLink wired onto markdown.Options.OnLink")
	}
	opts.OnLink("run://current")
	if !calledLink {
		t.Error("expected wired OnLink callback to invoke Config.OnOpenLink")
	}

	// Pre-existing opts.LoadImage / opts.OnLink must NOT be clobbered.
	existingLoad := false
	existing := &markdown.Options{
		LoadImage: func(string) (ui.ImageSource, error) {
			existingLoad = true
			return nil, nil
		},
	}
	Apply(existing, Config{
		Tokens: tokens.LightTokens(),
		LoadImage: func(string) (ui.ImageSource, error) {
			t.Error("Apply must not overwrite existing opts.LoadImage")
			return nil, nil
		},
	})
	_, _ = existing.LoadImage("test.png")
	if !existingLoad {
		t.Error("expected pre-existing LoadImage to remain active")
	}
}

func TestRenderDiffBlockUnifiedPatchInHeadlessTester(t *testing.T) {
	unifiedPatch := strings.Join([]string{
		"--- a/exp_cck8.asterml",
		"+++ b/exp_cck8.asterml",
		"@@ -12,2 +12,3 @@",
		" replicates: 3",
		"-overage_pct: 10",
		"+overage_pct: 20",
		"+edge_blank: true",
	}, "\n")
	simpleDiff := "-old_value: 1\n+new_value: 2"

	for _, dark := range []bool{false, true} {
		tok := tokens.LightTokens()
		if dark {
			tok = tokens.DarkTokens()
		}
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(tok.Canvas),
				s.Padding(12),
				s.Gap(12),
			).Children(func() {
				RenderDiffBlock(tok, unifiedPatch)
				RenderDiffBlock(tok, simpleDiff)
				RenderDiffBlock(tok, "")
			})
		}, 720, 480, ui.TesterOptions{Dark: dark})
		tt.Frame()
		if tt.Image() == nil {
			t.Fatalf("expected non-nil rendered image for dark=%v", dark)
		}
	}
}

func TestAsterLabFencesRenderVisualsAndChineseCopyButton(t *testing.T) {
	cases := []struct {
		name      string
		markdown  string
		wantTexts []string
	}{
		{
			name: "plate_layout",
			markdown: "```asterlab\n" +
				"kind: plate_layout\n" +
				"title: 96孔板 CCK-8 细胞活力实验布局\n" +
				"format: 96\n" +
				"mode: edge_pbs_moat\n" +
				"replicates: 4\n" +
				"overage_pct: 15\n" +
				"```\n",
			wantTexts: []string{
				"孔板布局 · 96孔板 CCK-8 细胞活力实验布局",
				"96 孔 (8×12)",
				"60 孔",
				"n = 4",
				"15%",
				"外圈 PBS 护城河孔（36 孔）",
				"插入笔记",
				"源码",
				"复制",
			},
		},
		{
			name: "ratio_dilution",
			markdown: "```asterlab\n" +
				"kind: ratio_dilution\n" +
				"title: Ki67 一抗工作液\n" +
				"stock_name: Ki67 一抗\n" +
				"diluent_name: 抗体稀释液\n" +
				"ratio_denom: 200\n" +
				"target_count: 24\n" +
				"volume_per_target_ul: 100\n" +
				"overage_pct: 10\n" +
				"```\n",
			wantTexts: []string{
				"配液计算 · Ki67 一抗工作液",
				"1:200 · 24 孔 · 100 µL/孔 · 10% 余量",
				"Ki67 一抗",
				"抗体稀释液",
				"工作液总量",
				"13.20 µL",
				"2.627 mL",
				"2.640 mL",
				"插入笔记",
				"源码",
				"复制",
			},
		},
		{
			name: "serial_dilution",
			markdown: "```asterlab\n" +
				"kind: serial_dilution\n" +
				"title: BSA 标准品梯度稀释\n" +
				"top_conc: 2000\n" +
				"conc_unit: µg/mL\n" +
				"dilution_factor: 2\n" +
				"steps: 6\n" +
				"target_step_volume_ul: 100\n" +
				"dead_volume_ul: 20\n" +
				"replicates: 2\n" +
				"```\n",
			wantTexts: []string{
				"梯度稀释 · BSA 标准品梯度稀释",
				"浓度跨度",
				"2000 → 62.5 µg/mL",
				"6 级 × 1:2",
				"总母液",
				"总稀释液",
				"插入笔记",
				"源码",
				"复制",
			},
		},
	}

	tok := tokens.LightTokens()
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			mdOpts := Apply(&markdown.Options{}, Config{
				Tokens:          tok,
				OnInsertAsterML: func(string) {},
			})
			tt := ui.NewTesterWith(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(tok.Canvas),
					s.Padding(12),
				).Children(func() {
					textSig := ui.NewSignal(tc.markdown)
					doneSig := ui.NewSignal(true)
					markdown.Stream(textSig, doneSig, mdOpts)
				})
			}, 840, 560, ui.TesterOptions{})

			tt.Advance(200 * time.Millisecond)
			texts := tt.Texts()
			joined := strings.Join(texts, "\n")

			for _, want := range tc.wantTexts {
				if !strings.Contains(joined, want) {
					t.Errorf("%s: missing expected text %q in rendered texts:\n%s", tc.name, want, joined)
				}
			}
			for _, txt := range texts {
				if strings.TrimSpace(txt) == "Copy" {
					t.Errorf("%s: found raw English button text %q; expected localized 复制", tc.name, txt)
				}
			}
		})
	}
}

func TestPhase2GlobalDomainCardsRenderAndChineseLabels(t *testing.T) {
	cases := []struct {
		name         string
		markdown     string
		wantTexts    []string
		forbidTexts  []string
		clickLabel   string
		wantAction   string
		wantURI      string
		wantParamKey string
	}{
		{
			name: "schedule_calendar_timeline",
			markdown: "```asterlab\n" +
				"kind: schedule_calendar\n" +
				"title: 原代神经元药物干预 7 天流程\n" +
				"anchor_date: 2026-12-26\n" +
				"source_uri: calendar://protocol/neuron-7d\n" +
				"events:\n" +
				"  - day_offset: 0\n" +
				"    date: 12/26\n" +
				"    time: '09:30'\n" +
				"    title: 96 孔板细胞铺板\n" +
				"    duration: 45 min\n" +
				"    type: hands_on\n" +
				"    status: done\n" +
				"  - day_offset: 1\n" +
				"    date: 12/27\n" +
				"    time: '10:00'\n" +
				"    title: 化合物梯度加药\n" +
				"    duration: 30 min\n" +
				"    type: hands_on\n" +
				"    status: active\n" +
				"  - day_offset: 2\n" +
				"    date: 12/28\n" +
				"    time: '14:00'\n" +
				"    title: 半量换液观察\n" +
				"    duration: 20 min\n" +
				"    type: incubation\n" +
				"    status: shifted\n" +
				"  - day_offset: 7\n" +
				"    date: 01/02\n" +
				"    time: '11:00'\n" +
				"    title: CCK-8 终点读数\n" +
				"    duration: 60 min\n" +
				"    type: checkpoint\n" +
				"    status: planned\n" +
				"```\n",
			wantTexts: []string{
				"多天日程 · 原代神经元药物干预 7 天流程",
				"起始日 2026-12-26",
				"含顺延节点",
				"D0", "D1", "D2", "D7",
				"96 孔板细胞铺板",
				"人工操作", "孵育等待", "检测读数",
				"已完成", "进行中", "已顺延", "待执行",
				"打开日历",
			},
			forbidTexts: []string{"hands_on", "shifted", "planned"},
			clickLabel:  "打开日历",
			wantAction:  "ui.open",
			wantURI:     "calendar://protocol/neuron-7d",
		},
		{
			name: "calendar_agenda_overlap",
			markdown: "```asterlab\n" +
				"kind: calendar_agenda\n" +
				"title: 周末台面与动物房日程投影\n" +
				"events:\n" +
				"  - date: '2026-12-26'\n" +
				"    title: CCK-8 加药与酶标读数\n" +
				"    start_hour: 9.5\n" +
				"    end_hour: 11.5\n" +
				"    domain: experiment\n" +
				"    overlap: true\n" +
				"    overlap_note: 与动物房称重采样重叠 30 min\n" +
				"    uri: calendar://event/evt-cck8\n" +
				"  - date: '2026-12-26'\n" +
				"    title: A2 房 C57 小鼠称重与采样\n" +
				"    start_hour: 11.0\n" +
				"    end_hour: 12.5\n" +
				"    domain: vivarium\n" +
				"    overlap: true\n" +
				"    uri: vivarium://task/weigh-a2\n" +
				"  - date: '2026-12-26'\n" +
				"    title: 10× PBS 与封闭液补库存\n" +
				"    start_hour: 15.0\n" +
				"    end_hour: 16.0\n" +
				"    domain: reagent\n" +
				"    uri: pantry://restock/pbs\n" +
				"```\n",
			wantTexts: []string{
				"日历日程 · 周末台面与动物房日程投影",
				"2026-12-26 · 周六",
				"时段重叠",
				"09:30–11:30",
				"CCK-8 加药与酶标读数",
				"实验", "动物房", "试剂",
				"打开日历",
			},
			forbidTexts: []string{"experiment", "vivarium"},
			clickLabel:  "CCK-8 加药与酶标读数",
			wantAction:  "ui.open",
			wantURI:     "calendar://event/evt-cck8",
		},
		{
			name: "antibody_datasheet",
			markdown: "```asterlab\n" +
				"kind: antibody\n" +
				"title: Anti-Ki67 兔多克隆抗体\n" +
				"brand: Abcam\n" +
				"catalog_no: ab15580\n" +
				"rrid: AB_443209\n" +
				"clone: polyclonal\n" +
				"storage: '-20 °C 避冻融'\n" +
				"host: rabbit\n" +
				"reactivity: human/mouse/rat\n" +
				"mw: 359 kDa\n" +
				"size: 100 µg\n" +
				"concentration: 0.5 mg/mL\n" +
				"lot: GR3419204-1\n" +
				"applications:\n" +
				"  IF: '1:200'\n" +
				"  WB: '1:1000'\n" +
				"  IHC: '1:500'\n" +
				"notes:\n" +
				"  - 抗原修复：柠檬酸钠缓冲液 pH 6.0，95 °C 热修复 15 min\n" +
				"  - 封闭液：5% 正常山羊血清 + 0.3% Triton X-100 室温 1 h\n" +
				"product_url: https://www.abcam.com/products/primary-antibodies/ki67-antibody-ab15580.html\n" +
				"```\n",
			wantTexts: []string{
				"抗体说明书 · Anti-Ki67 兔多克隆抗体",
				"Abcam · ab15580",
				"RRID: AB_443209",
				"多克隆",
				"兔 · 人 / 小鼠 / 大鼠",
				"359 kDa",
				"推荐稀释比例",
				"IF", "1:200", "WB", "1:1000", "IHC", "1:500",
				"实验台速记",
				"收入储藏室",
			},
			forbidTexts:  []string{"polyclonal"},
			clickLabel:   "收入储藏室",
			wantAction:   "ui.prefill_new",
			wantURI:      "pantry://items",
			wantParamKey: "from_reagent",
		},
		{
			name: "protocol_brief",
			markdown: "```asterlab\n" +
				"kind: protocol_brief\n" +
				"title: 小鼠海马冰冻切片 Ki67/NeuN 双标方案\n" +
				"objective: 在 8 周龄 C57BL/6J 小鼠海马齿状回定量新生神经元增殖比例。\n" +
				"tags:\n" +
				"  - 冰冻切片 30 µm\n" +
				"  - 2 天流程\n" +
				"sections:\n" +
				"  - title: 关键控制点\n" +
				"    items:\n" +
				"      - 切片后 4% PFA 后固定 10 min，避免抗原过度交联\n" +
				"      - 4 °C 一抗过夜孵育使用湿盒防干片\n" +
				"```\n",
			wantTexts: []string{
				"实验简报 · 小鼠海马冰冻切片 Ki67/NeuN 双标方案",
				"冰冻切片 30 µm",
				"关键控制点",
				"插入笔记",
				"源码",
				"复制",
			},
		},
		{
			name: "vivarium_cohort",
			markdown: "```asterlab\n" +
				"kind: vivarium\n" +
				"title: 8 周龄 C57BL/6J 实验队列筛选\n" +
				"strain: C57BL/6J\n" +
				"sex: male\n" +
				"age_wk: 8\n" +
				"grade: SPF\n" +
				"iacuc_id: IACUC-2026-041\n" +
				"cages:\n" +
				"  - cage_code: C-101\n" +
				"    species: mouse\n" +
				"    room: A2\n" +
				"    rack_pos: R2-B3\n" +
				"    strain: C57BL/6J\n" +
				"    genotype: WT\n" +
				"    age_wk: 8\n" +
				"    weight_g: '22.4'\n" +
				"    male_count: 4\n" +
				"    female_count: 0\n" +
				"    capacity: 5\n" +
				"  - cage_code: C-104\n" +
				"    species: mouse\n" +
				"    room: A2\n" +
				"    rack_pos: R2-B4\n" +
				"    strain: C57BL/6J\n" +
				"    genotype: WT\n" +
				"    age_wk: 8\n" +
				"    weight_g: '23.1'\n" +
				"    male_count: 5\n" +
				"    female_count: 0\n" +
				"    capacity: 5\n" +
				"  - cage_code: C-109\n" +
				"    species: mouse\n" +
				"    room: A2\n" +
				"    rack_pos: R3-A1\n" +
				"    strain: C57BL/6J\n" +
				"    genotype: WT\n" +
				"    age_wk: 8\n" +
				"    weight_g: '21.9'\n" +
				"    male_count: 3\n" +
				"    female_count: 0\n" +
				"    capacity: 5\n" +
				"```\n",
			wantTexts: []string{
				"动物房筛选 · 8 周龄 C57BL/6J 实验队列筛选",
				"12 只 · 3 笼",
				"SPF · IACUC 有效",
				"C-101", "A2 · R2-B3", "4♂", "5♂", "3♂",
				"高亮选中", "打开动物房",
				"雄性 ♂", "雌性 ♀",
			},
			forbidTexts:  []string{"mouse"},
			clickLabel:   "高亮选中",
			wantAction:   "ui.select",
			wantURI:      "vivarium://cages/C-101,C-104,C-109",
			wantParamKey: "cages",
		},
		{
			name: "timer_plan",
			markdown: "```asterlab\n" +
				"kind: timer_plan\n" +
				"title: Western Blot 封闭与抗体孵育计时\n" +
				"steps:\n" +
				"  - title: 配制 5% BSA 封闭液并裁膜\n" +
				"    duration_min: 15\n" +
				"    mode: hands_on\n" +
				"  - title: 室温摇床封闭\n" +
				"    duration_min: 60\n" +
				"    mode: incubation\n" +
				"    temp: 室温\n" +
				"  - title: TBST 洗膜 3 次\n" +
				"    duration_min: 15\n" +
				"    mode: hands_on\n" +
				"  - title: HRP 二抗孵育\n" +
				"    duration_min: 60\n" +
				"    mode: incubation\n" +
				"    temp: 室温\n" +
				"```\n",
			wantTexts: []string{
				"分段计时 · Western Blot 封闭与抗体孵育计时",
				"人工操作", "30 min",
				"孵育等待", "2 h",
				"人工占比", "20%",
				"启动计时器",
			},
			forbidTexts: []string{"hands_on", "incubation"},
			clickLabel:  "启动计时器",
			wantAction:  "timer.start",
			wantURI:     "timer://bench",
		},
		{
			name: "krt_table",
			markdown: "```asterlab\n" +
				"kind: krt_table\n" +
				"title: 论文关键资源表核查\n" +
				"rows:\n" +
				"  - category: antibody\n" +
				"    name: Rabbit anti-Ki67\n" +
				"    vendor: Abcam\n" +
				"    catalog_no: ab15580\n" +
				"    rrid: RRID:AB_443209\n" +
				"  - category: organism\n" +
				"    name: 'Mouse: C57BL/6J'\n" +
				"    vendor: The Jackson Laboratory\n" +
				"    catalog_no: '000664'\n" +
				"    rrid: ''\n" +
				"```\n",
			wantTexts: []string{
				"关键资源表 · 论文关键资源表核查",
				"1 项待补全字段",
				"抗体", "实验模型",
				"Abcam · ab15580",
				"RRID:AB_443209",
				"缺失 RRID",
				"打开 KRT",
			},
			forbidTexts: []string{"organism"},
			clickLabel:  "打开 KRT",
			wantAction:  "ui.open",
			wantURI:     "krt://rows",
		},
	}

	for _, dark := range []bool{false, true} {
		tok := tokens.LightTokens()
		if dark {
			tok = tokens.DarkTokens()
		}
		for _, tc := range cases {
			tc := tc
			mode := "light"
			if dark {
				mode = "dark"
			}
			t.Run(tc.name+"_"+mode, func(t *testing.T) {
				var gotAction, gotURI string
				var gotParams map[string]any
				mdOpts := Apply(&markdown.Options{}, Config{
					Tokens:          tok,
					OnInsertAsterML: func(string) {},
					OnAct: func(action, targetURI string, params map[string]any) {
						gotAction = action
						gotURI = targetURI
						gotParams = params
					},
				})
				tt := ui.NewTesterWith(func() {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(tok.Canvas),
						s.Padding(12),
					).Children(func() {
						textSig := ui.NewSignal(tc.markdown)
						doneSig := ui.NewSignal(true)
						markdown.Stream(textSig, doneSig, mdOpts)
					})
				}, 880, 760, ui.TesterOptions{Dark: dark})

				tt.Advance(200 * time.Millisecond)
				texts := tt.Texts()
				joined := strings.Join(texts, "\n")

				for _, want := range tc.wantTexts {
					if !strings.Contains(joined, want) {
						t.Errorf("%s (%s): missing expected text %q in:\n%s", tc.name, mode, want, joined)
					}
				}
				for _, forbid := range tc.forbidTexts {
					for _, txt := range texts {
						if strings.TrimSpace(txt) == forbid {
							t.Errorf("%s (%s): found raw English enum text %q", tc.name, mode, txt)
						}
					}
				}
				if tc.clickLabel != "" {
					if err := tt.Click(tc.clickLabel); err != nil {
						t.Fatalf("%s (%s): Click(%q) failed: %v", tc.name, mode, tc.clickLabel, err)
					}
					tt.Frame()
					if gotAction != tc.wantAction || gotURI != tc.wantURI {
						t.Errorf("%s (%s): OnAct got (%q, %q), want (%q, %q)", tc.name, mode, gotAction, gotURI, tc.wantAction, tc.wantURI)
					}
					if tc.wantParamKey != "" {
						if gotParams == nil || gotParams[tc.wantParamKey] == nil {
							t.Errorf("%s (%s): expected OnAct param %q, got %#v", tc.name, mode, tc.wantParamKey, gotParams)
						}
					}
				}
			})
		}
	}
}

func TestDispatchCardActionFallbackToOnOpenLink(t *testing.T) {
	var opened string
	dispatchCardAction(Config{
		OnOpenLink: func(dest string) { opened = dest },
	}, "ui.open", "vivarium://cage/C-101", nil)
	if opened != "vivarium://cage/C-101" {
		t.Fatalf("fallback OnOpenLink = %q, want vivarium://cage/C-101", opened)
	}

	var act, uri string
	var params map[string]any
	opened = ""
	dispatchCardAction(Config{
		OnOpenLink: func(dest string) { opened = dest },
		OnAct: func(a, u string, p map[string]any) {
			act, uri, params = a, u, p
		},
	}, "ui.prefill_new", "pantry://items", map[string]any{"from_reagent": "reagent://ab15580"})
	if opened != "" {
		t.Fatalf("expected OnAct to take precedence over OnOpenLink, but OnOpenLink got %q", opened)
	}
	if act != "ui.prefill_new" || uri != "pantry://items" || params["from_reagent"] != "reagent://ab15580" {
		t.Fatalf("unexpected OnAct call: (%q, %q, %#v)", act, uri, params)
	}
}

func TestIsInsertableAsterLabKind(t *testing.T) {
	ephemeral := []string{
		"vivarium", "animal_cohort", "vivarium_select",
		"calendar_agenda", "calendar",
		"krt_table",
		"antibody",
		"  VIVARIUM  ", "Calendar_Agenda", "Antibody",
	}
	for _, k := range ephemeral {
		if IsInsertableAsterLabKind(k) {
			t.Errorf("IsInsertableAsterLabKind(%q) = true, want false (ephemeral query card)", k)
		}
	}

	insertable := []string{
		"plate", "plate_map", "plate_layout",
		"mass_volume", "solid_prep", "wv_prep", "weigh_prep",
		"dilution", "ratio_dilution", "serial_dilution", "mastermix", "calculator", "cell_seeding",
		"timer", "timer_plan",
		"protocol_brief", "design_note",
		"datasheet", "reagent_card",
		"schedule_calendar", "schedule", "timeline",
		"param_table", "checklist", "data_table", "group_table", "qc_gate",
	}
	for _, k := range insertable {
		if !IsInsertableAsterLabKind(k) {
			t.Errorf("IsInsertableAsterLabKind(%q) = false, want true (insertable .asterml module)", k)
		}
	}
}

func TestEphemeralCardsSuppressInsertButtonAndInsertableCardsKeepIt(t *testing.T) {
	cases := []struct {
		name           string
		markdown       string
		wantInsertBtn  bool
	}{
		{
			name: "ephemeral_vivarium",
			markdown: "```asterlab\nkind: vivarium\ntitle: C57 筛选\ncages:\n  - cage_code: C-101\n    strain: C57BL/6J\n    male_count: 4\n```\n",
			wantInsertBtn: false,
		},
		{
			name: "ephemeral_calendar_agenda",
			markdown: "```asterlab\nkind: calendar_agenda\ntitle: 今日日程\nevents:\n  - date: '2026-12-26'\n    title: 细胞换液\n    start_hour: 9.5\n    end_hour: 10.5\n```\n",
			wantInsertBtn: false,
		},
		{
			name: "ephemeral_krt_table",
			markdown: "```asterlab\nkind: krt_table\ntitle: 关键资源表\nrows:\n  - category: antibody\n    name: Anti-Ki67\n    vendor: Abcam\n    catalog_no: ab15580\n    rrid: AB_443209\n```\n",
			wantInsertBtn: false,
		},
		{
			name: "ephemeral_antibody",
			markdown: "```asterlab\nkind: antibody\ntitle: Anti-Ki67\nbrand: Abcam\ncatalog_no: ab15580\nrrid: AB_443209\n```\n",
			wantInsertBtn: false,
		},
		{
			name: "insertable_plate",
			markdown: "```asterlab\nkind: plate\ntitle: 96孔板布局\nformat: 96\nreplicates: 3\n```\n",
			wantInsertBtn: true,
		},
		{
			name: "insertable_dilution",
			markdown: "```asterlab\nkind: dilution\ntitle: 工作液稀释\nfinal_volume: 10 mL\n```\n",
			wantInsertBtn: true,
		},
		{
			name: "insertable_timer_plan",
			markdown: "```asterlab\nkind: timer_plan\ntitle: WB 计时\nsteps:\n  - title: 封闭\n    duration_min: 60\n    mode: incubation\n```\n",
			wantInsertBtn: true,
		},
		{
			name: "insertable_protocol_brief",
			markdown: "```asterlab\nkind: protocol_brief\ntitle: 方案摘要\nobjective: 验证增殖指标\n```\n",
			wantInsertBtn: true,
		},
		{
			name: "insertable_datasheet",
			markdown: "```asterlab\nkind: datasheet\ntitle: 通用试剂说明书\nbrand: Sigma\ncatalog_no: S1234\n```\n",
			wantInsertBtn: true,
		},
		{
			name: "insertable_schedule_calendar",
			markdown: "```asterlab\nkind: schedule_calendar\ntitle: 7天流程\nevents:\n  - day_offset: 0\n    title: 铺板\n```\n",
			wantInsertBtn: true,
		},
	}

	tok := tokens.LightTokens()
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			mdOpts := Apply(&markdown.Options{}, Config{
				Tokens:                 tok,
				OnInsertAsterML:        func(string) {},
				OnInsertAsterMLChecked: func(string) bool { return true },
			})
			tt := ui.NewTesterWith(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(tok.Canvas),
					s.Padding(12),
				).Children(func() {
					markdown.Stream(ui.NewSignal(tc.markdown), ui.NewSignal(true), mdOpts)
				})
			}, 840, 560, ui.TesterOptions{})

			tt.Advance(200 * time.Millisecond)
			joined := strings.Join(tt.Texts(), "\n")
			hasInsert := strings.Contains(joined, "插入笔记")
			if hasInsert != tc.wantInsertBtn {
				t.Errorf("%s: hasInsert=%v, want %v; rendered texts:\n%s", tc.name, hasInsert, tc.wantInsertBtn, joined)
			}
		})
	}
}

func TestOnInsertAsterMLCheckedFailureKeepsInsertedFalse(t *testing.T) {
	tok := tokens.LightTokens()
	md := "```asterlab\nkind: plate\ntitle: 96孔板 CCK-8\nformat: 96\nreplicates: 3\n```\n"

	allowInsert := false
	checkedCalls := 0
	legacyCalls := 0
	var lastPayload string

	mdOpts := Apply(&markdown.Options{}, Config{
		Tokens: tok,
		OnInsertAsterML: func(string) {
			legacyCalls++
		},
		OnInsertAsterMLChecked: func(aml string) bool {
			checkedCalls++
			lastPayload = aml
			return allowInsert
		},
	})

	tt := ui.NewTesterWith(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(tok.Canvas),
			s.Padding(12),
		).Children(func() {
			markdown.Stream(ui.NewSignal(md), ui.NewSignal(true), mdOpts)
		})
	}, 840, 520, ui.TesterOptions{})

	tt.Advance(200 * time.Millisecond)

	// 1. Failing checked callback (e.g. ModeLab block) must keep button as "插入笔记" (inserted==false).
	if err := tt.Click("插入笔记"); err != nil {
		t.Fatalf("first Click(插入笔记) failed: %v", err)
	}
	tt.Frame()
	if checkedCalls != 1 {
		t.Fatalf("checkedCalls = %d, want 1", checkedCalls)
	}
	if legacyCalls != 0 {
		t.Fatalf("legacy OnInsertAsterML should not fire when OnInsertAsterMLChecked is set, got %d", legacyCalls)
	}
	if !strings.HasPrefix(lastPayload, "```asterlab\n") {
		t.Fatalf("expected fenced asterlab payload, got %q", lastPayload)
	}
	joined := strings.Join(tt.Texts(), "\n")
	if strings.Contains(joined, "已插入") {
		t.Fatalf("failed insert must NOT flip label to 已插入; texts:\n%s", joined)
	}
	if !strings.Contains(joined, "插入笔记") {
		t.Fatalf("failed insert must keep 插入笔记 button; texts:\n%s", joined)
	}

	// 2. Subsequent successful checked callback flips label to "已插入".
	allowInsert = true
	if err := tt.Click("插入笔记"); err != nil {
		t.Fatalf("second Click(插入笔记) failed: %v", err)
	}
	tt.Frame()
	if checkedCalls != 2 {
		t.Fatalf("checkedCalls = %d, want 2", checkedCalls)
	}
	joined = strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "已插入") {
		t.Fatalf("successful checked insert must flip label to 已插入; texts:\n%s", joined)
	}
}

func TestOnInsertAsterMLBackwardCompatibility(t *testing.T) {
	tok := tokens.LightTokens()
	md := "```asterlab\nkind: plate\ntitle: 96孔板\nformat: 96\nreplicates: 3\n```\n"

	calls := 0
	mdOpts := Apply(&markdown.Options{}, Config{
		Tokens: tok,
		OnInsertAsterML: func(string) {
			calls++
		},
	})
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(tok.Canvas),
			s.Padding(12),
		).Children(func() {
			markdown.Stream(ui.NewSignal(md), ui.NewSignal(true), mdOpts)
		})
	}, 840, 520, ui.TesterOptions{})

	tt.Advance(200 * time.Millisecond)
	if err := tt.Click("插入笔记"); err != nil {
		t.Fatalf("Click(插入笔记) failed: %v", err)
	}
	tt.Frame()
	if calls != 1 {
		t.Fatalf("legacy OnInsertAsterML calls = %d, want 1", calls)
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "已插入") {
		t.Fatalf("legacy OnInsertAsterML should flip button to 已插入")
	}
}

func writeTestRasterPNG(t *testing.T, path string) int64 {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 48, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 48; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 40, G: 120, B: 210, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png: %v", err)
	}
	_ = f.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat png: %v", err)
	}
	return info.Size()
}

func writeTestRasterJPG(t *testing.T, path string) int64 {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 48, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 48; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 200, G: 90, B: 60, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create jpg: %v", err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 85}); err != nil {
		_ = f.Close()
		t.Fatalf("encode jpg: %v", err)
	}
	_ = f.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat jpg: %v", err)
	}
	return info.Size()
}

// minimalValidWebP is a valid 1x1 lossless VP8L WebP image.
var minimalValidWebP = []byte{
	'R', 'I', 'F', 'F', 0x1a, 0x00, 0x00, 0x00,
	'W', 'E', 'B', 'P',
	'V', 'P', '8', 'L', 0x0d, 0x00, 0x00, 0x00,
	0x2f, 0x00, 0x00, 0x00, 0x10, 0x07, 0x10, 0x11,
	0x11, 0x88, 0x88, 0xfe, 0x07, 0x00,
}

func TestRenderMediaStripThumbnailsAndGracefulFallback(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "ic50_curve.png")
	pngSize := writeTestRasterPNG(t, pngPath)

	jpgPath := filepath.Join(dir, "gel_scan.jpg")
	jpgSize := writeTestRasterJPG(t, jpgPath)

	webpPath := filepath.Join(dir, "microscopy.webp")
	if err := os.WriteFile(webpPath, minimalValidWebP, 0o644); err != nil {
		t.Fatalf("write webp: %v", err)
	}

	svgPath := filepath.Join(dir, "pathway.svg")
	svgSrc := `<svg width="160" height="80" viewBox="0 0 160 80"><rect x="10" y="10" width="140" height="60" stroke="#000000" fill="none"/></svg>`
	if err := os.WriteFile(svgPath, []byte(svgSrc), 0o644); err != nil {
		t.Fatalf("write svg: %v", err)
	}

	corruptPNG := filepath.Join(dir, "corrupt.png")
	if err := os.WriteFile(corruptPNG, []byte("definitely not a png"), 0o644); err != nil {
		t.Fatalf("write corrupt png: %v", err)
	}

	csvPath := filepath.Join(dir, "summary.csv")
	if err := os.WriteFile(csvPath, []byte("group,mean\nctrl,1.0\n"), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	mislabeledCSVPath := filepath.Join(dir, "mislabeled.csv")
	if err := os.WriteFile(mislabeledCSVPath, []byte("group,mean\ntreated,0.5\n"), 0o644); err != nil {
		t.Fatalf("write mislabeled csv: %v", err)
	}

	missingPath := filepath.Join(dir, "does_not_exist.png")

	// Unit-verify thumbnail decoding for every format + graceful degradation for invalid inputs.
	validArts := []MediaArtifact{
		{Path: pngPath, RelPath: "assets/ic50_curve.png", Kind: "image", SizeByte: pngSize},
		{Path: jpgPath, RelPath: "assets/gel_scan.jpg", Kind: "image", SizeByte: jpgSize},
		{Path: webpPath, RelPath: "assets/microscopy.webp", Kind: "image", SizeByte: int64(len(minimalValidWebP))},
		{Path: svgPath, RelPath: "assets/pathway.svg", Kind: "svg", SizeByte: int64(len(svgSrc))},
	}
	for _, art := range validArts {
		entry := loadMediaArtifactThumbnail(art)
		if !entry.ok || entry.src == nil {
			t.Errorf("loadMediaArtifactThumbnail(%s) failed: ok=%v src=%v", art.RelPath, entry.ok, entry.src)
		}
	}

	fallbackArts := []MediaArtifact{
		{Path: missingPath, RelPath: "assets/does_not_exist.png", Kind: "image"},
		{Path: corruptPNG, RelPath: "assets/corrupt.png", Kind: "image"},
		{Path: csvPath, RelPath: "assets/summary.csv", Kind: "data"},
		{Path: mislabeledCSVPath, RelPath: "assets/mislabeled.csv", Kind: "image"},
		{Path: dir, RelPath: "assets/dir_not_file.png", Kind: "image"},
		{Path: "", RelPath: "assets/rel_only.png", Kind: "image"},
	}
	for _, art := range fallbackArts {
		entry := loadMediaArtifactThumbnail(art)
		if entry.ok {
			t.Errorf("loadMediaArtifactThumbnail(%s) unexpectedly succeeded for fallback artifact", art.RelPath)
		}
	}

	allArts := append(append([]MediaArtifact(nil), validArts...), fallbackArts...)
	for _, dark := range []bool{false, true} {
		tok := tokens.LightTokens()
		if dark {
			tok = tokens.DarkTokens()
		}
		var opened []MediaArtifact
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(tok.Canvas),
				s.Padding(12),
			).Children(func() {
				RenderMediaStrip(tok, allArts, func(a MediaArtifact) {
					opened = append(opened, a)
				})
			})
		}, 920, 640, ui.TesterOptions{Dark: dark})

		tt.Frame()
		if tt.Image() == nil {
			t.Fatalf("expected rendered image for dark=%v", dark)
		}
		joined := strings.Join(tt.Texts(), "\n")
		for _, want := range []string{
			"assets/ic50_curve.png",
			"assets/gel_scan.jpg",
			"assets/microscopy.webp",
			"assets/pathway.svg",
			"assets/does_not_exist.png",
			"assets/corrupt.png",
			"assets/summary.csv",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("dark=%v: missing artifact label %q in:\n%s", dark, want, joined)
			}
		}

		// Verify clicking both a thumbnail card and a degraded chip fires onOpen with the exact artifact.
		if err := tt.Click("图像 · assets/ic50_curve.png"); err != nil {
			t.Fatalf("dark=%v: click PNG thumbnail failed: %v", dark, err)
		}
		if err := tt.Click("图像 · assets/does_not_exist.png"); err != nil {
			t.Fatalf("dark=%v: click missing-path fallback chip failed: %v", dark, err)
		}
		tt.Frame()
		if len(opened) != 2 || opened[0].Path != pngPath || opened[1].Path != missingPath {
			t.Fatalf("dark=%v: unexpected onOpen calls: %+v", dark, opened)
		}
	}
}

func TestTimerPlanStartActionEmitsStructuredSegments(t *testing.T) {
	tok := tokens.LightTokens()
	md := "```asterlab\n" +
		"kind: timer_plan\n" +
		"title: Western Blot 封闭与孵育\n" +
		"steps:\n" +
		"  - title: 配制封闭液并裁膜\n" +
		"    duration_min: 15\n" +
		"    mode: hands_on\n" +
		"  - title: 室温摇床封闭\n" +
		"    duration_min: 60\n" +
		"    mode: incubation\n" +
		"    temp: 室温\n" +
		"  - title: TBST 洗膜\n" +
		"    duration_sec: 900\n" +
		"    kind: hands_on\n" +
		"  - title: 二抗孵育\n" +
		"    minutes: 45\n" +
		"    kind: wait\n" +
		"    temperature: 37°C\n" +
		"```\n"

	var gotAction, gotURI string
	var gotParams map[string]any
	mdOpts := Apply(&markdown.Options{}, Config{
		Tokens: tok,
		OnAct: func(action, targetURI string, params map[string]any) {
			gotAction = action
			gotURI = targetURI
			gotParams = params
		},
	})

	tt := ui.NewTesterWith(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(tok.Canvas),
			s.Padding(12),
		).Children(func() {
			markdown.Stream(ui.NewSignal(md), ui.NewSignal(true), mdOpts)
		})
	}, 880, 640, ui.TesterOptions{})

	tt.Advance(200 * time.Millisecond)
	if err := tt.Click("启动计时器"); err != nil {
		t.Fatalf("Click(启动计时器) failed: %v", err)
	}
	tt.Frame()

	if gotAction != "timer.start" || gotURI != "timer://bench" {
		t.Fatalf("OnAct got (%q, %q), want (timer.start, timer://bench)", gotAction, gotURI)
	}
	if gotParams == nil {
		t.Fatal("expected non-nil timer.start params")
	}
	if gotParams["title"] != "Western Blot 封闭与孵育" {
		t.Errorf("params[title] = %#v, want Western Blot 封闭与孵育", gotParams["title"])
	}
	if gotParams["total_min"] != 135.0 {
		t.Errorf("params[total_min] = %#v, want 135", gotParams["total_min"])
	}
	if _, isInt := gotParams["steps"].(int); isInt {
		t.Fatalf("params[steps] must be []any segment slice, NOT int (%v)", gotParams["steps"])
	}
	rawSteps, ok := gotParams["steps"].([]any)
	if !ok {
		t.Fatalf("params[steps] has type %T, want []any", gotParams["steps"])
	}
	want := []struct {
		title   string
		minutes float64
		kind    string
		temp    string
	}{
		{"配制封闭液并裁膜", 15, "hands_on", ""},
		{"室温摇床封闭", 60, "incubation", "室温"},
		{"TBST 洗膜", 15, "hands_on", ""},
		{"二抗孵育", 45, "incubation", "37°C"},
	}
	if len(rawSteps) != len(want) {
		t.Fatalf("len(steps) = %d, want %d: %#v", len(rawSteps), len(want), rawSteps)
	}
	for i, w := range want {
		seg, ok := rawSteps[i].(map[string]any)
		if !ok {
			t.Fatalf("steps[%d] type = %T, want map[string]any", i, rawSteps[i])
		}
		if seg["title"] != w.title {
			t.Errorf("steps[%d].title = %#v, want %q", i, seg["title"], w.title)
		}
		if seg["minutes"] != w.minutes || seg["duration_min"] != w.minutes {
			t.Errorf("steps[%d].minutes/duration_min = (%#v, %#v), want %v", i, seg["minutes"], seg["duration_min"], w.minutes)
		}
		if seg["kind"] != w.kind || seg["mode"] != w.kind {
			t.Errorf("steps[%d].kind/mode = (%#v, %#v), want %q", i, seg["kind"], seg["mode"], w.kind)
		}
		if w.temp != "" {
			if seg["temp"] != w.temp {
				t.Errorf("steps[%d].temp = %#v, want %q", i, seg["temp"], w.temp)
			}
		} else if _, hasTemp := seg["temp"]; hasTemp {
			t.Errorf("steps[%d] unexpected temp = %#v", i, seg["temp"])
		}
	}
}



