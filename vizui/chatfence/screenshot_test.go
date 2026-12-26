package chatfence

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const demoChatFenceMarkdown = `### 1. 原生 ` + "```asterlab```" + ` 孔板布局围栏（96 孔微缩几何视图）

` + "```asterlab" + `
kind: plate_layout
title: 96孔板 CCK-8 细胞活力实验布局
format: 96
mode: edge_pbs_moat
replicates: 4
overage_pct: 15
` + "```" + `

### 2. 原生 ` + "```asterlab```" + ` 比例稀释配液围栏（几何配比条 + 实时计算）

` + "```asterlab" + `
kind: ratio_dilution
title: Ki67 一抗工作液
stock_name: Ki67 一抗
diluent_name: 抗体稀释液
ratio_denom: 200
target_count: 24
volume_per_target_ul: 100
overage_pct: 10
` + "```" + `

### 3. 原生 ` + "```svg```" + ` 矢量示意图围栏（含亮/暗底板自动适配）

` + "```svg" + `
<svg width="460" height="120" viewBox="0 0 460 120">
  <rect x="12" y="28" width="110" height="56" rx="8" fill="#F4F4F5" stroke="#18181B" stroke-width="1.5"/>
  <text x="67" y="54" text-anchor="middle" font-size="13" fill="#18181B">Day 0 铺板</text>
  <text x="67" y="72" text-anchor="middle" font-size="10" fill="#52525B">5,000 cells/well</text>
  <line x1="122" y1="56" x2="168" y2="56" stroke="#18181B" stroke-width="1.5"/>
  <polygon points="168,51 178,56 168,61" fill="#18181B"/>
  <rect x="178" y="28" width="110" height="56" rx="8" fill="#F4F4F5" stroke="#18181B" stroke-width="1.5"/>
  <text x="233" y="54" text-anchor="middle" font-size="13" fill="#18181B">Day 1 加药</text>
  <text x="233" y="72" text-anchor="middle" font-size="10" fill="#52525B">8 梯度 × 2x</text>
  <line x1="288" y1="56" x2="334" y2="56" stroke="#18181B" stroke-width="1.5"/>
  <polygon points="334,51 344,56 334,61" fill="#18181B"/>
  <rect x="344" y="28" width="104" height="56" rx="8" fill="#18181B" stroke="#18181B" stroke-width="1.5"/>
  <text x="396" y="54" text-anchor="middle" font-size="13" fill="#FFFFFF">Day 2 读数</text>
  <text x="396" y="72" text-anchor="middle" font-size="10" fill="#D4D4D8">OD 450 nm</text>
</svg>
` + "```" + `

### 4. 原生 ` + "```diff```" + ` 笔记修订对比围栏

` + "```diff" + `
--- a/exp_cck8.asterml
+++ b/exp_cck8.asterml
@@ -12,2 +12,3 @@
 replicates: 3
-overage_pct: 10
+overage_pct: 20
+edge_blank: true
` + "```" + `

### 5. 原生 ` + "```csv```" + ` 读数表围栏

` + "```csv" + `
well,group,conc_uM,od450
B2,Control,0,1.245
B3,Drug_Low,1.25,1.108
B4,Drug_Mid,5.0,0.742
B5,Drug_High,20.0,0.318
` + "```" + `
`

func TestExportChatFenceScreenshots(t *testing.T) {
	outDir := os.Getenv("CHATFENCE_EXPORT_SHOTS")
	if outDir == "" {
		t.Skip("CHATFENCE_EXPORT_SHOTS not set")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	variants := []struct {
		name string
		dark bool
	}{
		{"chatfence_showcase_light.png", false},
		{"chatfence_showcase_dark.png", true},
	}

	for _, v := range variants {
		v := v
		t.Run(v.name, func(t *testing.T) {
			tok := tokens.LightTokens()
			if v.dark {
				tok = tokens.DarkTokens()
			}
			mdOpts := Apply(&markdown.Options{
				ShareSelection: true,
			}, Config{
				Tokens:          tok,
				OnInsertAsterML: func(string) {},
				OnZoomSVG:       func(string) {},
				OnOpenLink:      func(string) {},
			})

			tt := ui.NewTesterWith(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Background(tok.Canvas),
					s.Padding(float32(tok.Spacing20)),
					s.Gap(float32(tok.Spacing12)),
				).Children(func() {
					textSig := ui.NewSignal(demoChatFenceMarkdown)
					doneSig := ui.NewSignal(true)
					markdown.Stream(textSig, doneSig, mdOpts)

					ui.Text("6. 侧通道 eval 产物媒体条（RenderMediaStrip）").Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
					)
					RenderMediaStrip(tok, []MediaArtifact{
						{RelPath: "assets/ic50_4pl_curve.png", Kind: "image"},
						{RelPath: "assets/pathway_schematic.svg", Kind: "svg"},
						{RelPath: "assets/plate_qc_report.html", Kind: "html"},
						{RelPath: "assets/normalized_viability.csv", Kind: "data"},
					}, func(MediaArtifact) {})
				})
			}, 840, 1480, ui.TesterOptions{Dark: v.dark})

			tt.Advance(300 * time.Millisecond)
			img := tt.Image()
			if img == nil {
				t.Fatalf("nil image for %s", v.name)
			}
			dest := filepath.Join(outDir, v.name)
			f, err := os.Create(dest)
			if err != nil {
				t.Fatalf("create %s: %v", dest, err)
			}
			if err := png.Encode(f, img); err != nil {
				_ = f.Close()
				t.Fatalf("encode %s: %v", dest, err)
			}
			_ = f.Close()
			t.Logf("exported %s (%dx%d)", dest, img.Bounds().Dx(), img.Bounds().Dy())
		})
	}
}

const demoPhase2GlobalCardsMarkdown = `### 1. 多天实验时间线（` + "`schedule_calendar`" + ` · 几何节点标尺 StepRail）

` + "```asterlab" + `
kind: schedule_calendar
title: 原代神经元药物干预 7 天流程
anchor_date: 2026-12-26
source_uri: calendar://protocol/neuron-7d
events:
  - day_offset: 0
    date: 12/26
    time: "09:30"
    title: 96 孔板细胞铺板（5,000 cells/well）
    duration: 45 min
    type: hands_on
    status: done
  - day_offset: 1
    date: 12/27
    time: "10:00"
    title: 化合物 8 梯度加药处理
    duration: 30 min
    type: hands_on
    status: active
  - day_offset: 2
    date: 12/28
    time: "14:00"
    title: 半量换液与显微观察
    duration: 25 min
    type: incubation
    status: shifted
  - day_offset: 7
    date: 01/02
    time: "11:00"
    title: CCK-8 终点 OD 450 nm 读数
    duration: 60 min
    type: checkpoint
    status: planned
` + "```" + `

### 2. 日历昼夜节律与冲突投影（` + "`calendar_agenda`" + ` · 08:00–22:00 比例带 + 淡黄重叠高亮）

` + "```asterlab" + `
kind: calendar_agenda
title: 周末台面与动物房综合排程
events:
  - date: "2026-12-26"
    title: CCK-8 梯度加药与酶标读数
    start_hour: 9.5
    end_hour: 11.5
    domain: experiment
    overlap: true
    overlap_note: 与动物房称重采样重叠 30 min，建议顺延称重至 11:45
    uri: calendar://event/cck8-dose
  - date: "2026-12-26"
    title: A2 房 C57BL/6J 小鼠称重与采样
    start_hour: 11.0
    end_hour: 12.5
    domain: vivarium
    overlap: true
    uri: vivarium://task/a2-weigh
  - date: "2026-12-26"
    title: 10× PBS 与 5% BSA 封闭液补库
    start_hour: 15.0
    end_hour: 16.5
    domain: reagent
    uri: pantry://restock/pbs
  - date: "2026-12-27"
    title: 海马冰冻切片共聚焦成像
    start_hour: 18.5
    end_hour: 21.0
    domain: experiment
    uri: calendar://event/confocal
` + "```" + `

### 3. 抗体说明书白纸便签卡（` + "`antibody`" + ` · 推荐稀释胶囊 + 实验台速记）

` + "```asterlab" + `
kind: antibody
title: Anti-Ki67 兔多克隆抗体
brand: Abcam
catalog_no: ab15580
rrid: AB_443209
clone: polyclonal
storage: "-20 °C 避冻融分装"
host: rabbit
reactivity: human/mouse/rat
mw: 359 kDa
size: 100 µg
concentration: 0.5 mg/mL
lot: GR3419204-1
applications:
  IF: "1:200"
  WB: "1:1000"
  IHC-P: "1:500"
  ICC: "1:250"
notes:
  - 抗原修复：柠檬酸钠缓冲液（pH 6.0），95 °C 热修复 15 min 后自然冷却至室温
  - 封闭液：5% 正常山羊血清 + 0.3% Triton X-100（PBS 配制），室温封闭 1 h
  - 注意事项：首次融化后按 10 µL 分装冻存，避免反复冻融造成效价衰减
product_url: https://www.abcam.com/products/primary-antibodies/ki67-antibody-ab15580.html
` + "```" + `

### 4. 动物房筛选结果与个体点阵卡（` + "`vivarium`" + ` · 12 只 / 3 笼 · GB 14925 个体点阵）

` + "```asterlab" + `
kind: vivarium
title: 8 周龄 C57BL/6J 实验队列筛选
filter_tags:
  - C57BL/6J
  - 8 周龄
  - SPF
grade: SPF
iacuc_id: IACUC-2026-041
cages:
  - cage_code: C-101
    species: mouse
    room: A2
    rack_pos: R2-B3
    strain: C57BL/6J
    genotype: WT
    age_wk: 8
    weight_g: "22.4 ± 0.6"
    male_count: 4
    female_count: 0
    capacity: 5
  - cage_code: C-104
    species: mouse
    room: A2
    rack_pos: R2-B4
    strain: C57BL/6J
    genotype: WT
    age_wk: 8
    weight_g: "23.1 ± 0.5"
    male_count: 3
    female_count: 2
    capacity: 5
  - cage_code: C-109
    species: mouse
    room: A2
    rack_pos: R3-A1
    strain: C57BL/6J
    genotype: WT
    age_wk: 8
    weight_g: "21.9 ± 0.7"
    male_count: 3
    female_count: 0
    capacity: 5
` + "```" + `

### 5. 分段计时（人工操作 vs 孵育等待）与关键资源表（` + "`timer_plan`" + ` + ` + "`krt_table`" + `）

` + "```asterlab" + `
kind: timer_plan
title: Western Blot 封闭与二抗孵育台面计时
steps:
  - title: 配制 5% BSA 封闭液并裁膜标记
    duration_min: 15
    mode: hands_on
  - title: 室温水平摇床封闭
    duration_min: 60
    mode: incubation
    temp: 室温
  - title: TBST 漂洗 3 次（每次 5 min）
    duration_min: 15
    mode: hands_on
  - title: HRP 偶联二抗孵育
    duration_min: 60
    mode: incubation
    temp: 室温
  - title: ECL 显影液滴加与化学发光曝光
    duration_min: 10
    mode: hands_on
` + "```" + `

` + "```asterlab" + `
kind: krt_table
title: STAR Methods 关键资源表核查
rows:
  - category: antibody
    name: Rabbit anti-Ki67
    vendor: Abcam
    catalog_no: ab15580
    rrid: RRID:AB_443209
  - category: kit
    name: Cell Counting Kit-8 (CCK-8)
    vendor: Dojindo
    catalog_no: CK04
    rrid: RRID:SCR_018412
  - category: organism
    name: "Mouse: C57BL/6J (SPF)"
    vendor: The Jackson Laboratory
    catalog_no: "000664"
    rrid: ""
  - category: software
    name: GraphPad Prism 10
    vendor: GraphPad
    catalog_no: v10.2
    rrid: RRID:SCR_002798
` + "```" + `
`

func TestExportPhase2GlobalCardsScreenshots(t *testing.T) {
	outDir := os.Getenv("CHATFENCE_EXPORT_SHOTS")
	if outDir == "" {
		t.Skip("CHATFENCE_EXPORT_SHOTS not set")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	variants := []struct {
		name string
		dark bool
	}{
		{"chatfence_global_cards_light.png", false},
		{"chatfence_global_cards_dark.png", true},
	}

	for _, v := range variants {
		v := v
		t.Run(v.name, func(t *testing.T) {
			tok := tokens.LightTokens()
			if v.dark {
				tok = tokens.DarkTokens()
			}
			mdOpts := Apply(&markdown.Options{
				ShareSelection: true,
			}, Config{
				Tokens:          tok,
				OnInsertAsterML: func(string) {},
				OnZoomSVG:       func(string) {},
				OnOpenLink:      func(string) {},
				OnAct:           func(string, string, map[string]any) {},
			})

			tt := ui.NewTesterWith(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Background(tok.Canvas),
					s.Padding(float32(tok.Spacing20)),
					s.Gap(float32(tok.Spacing12)),
				).Children(func() {
					textSig := ui.NewSignal(demoPhase2GlobalCardsMarkdown)
					doneSig := ui.NewSignal(true)
					markdown.Stream(textSig, doneSig, mdOpts)
				})
			}, 880, 2600, ui.TesterOptions{Dark: v.dark})

			tt.Advance(300 * time.Millisecond)
			img := tt.Image()
			if img == nil {
				t.Fatalf("nil image for %s", v.name)
			}
			dest := filepath.Join(outDir, v.name)
			f, err := os.Create(dest)
			if err != nil {
				t.Fatalf("create %s: %v", dest, err)
			}
			if err := png.Encode(f, img); err != nil {
				_ = f.Close()
				t.Fatalf("encode %s: %v", dest, err)
			}
			_ = f.Close()
			t.Logf("exported %s (%dx%d)", dest, img.Bounds().Dx(), img.Bounds().Dy())
		})
	}
}

