package chatfence

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

type renderLatencyStats struct {
	Samples int
	Min     time.Duration
	P50     time.Duration
	P95     time.Duration
	P99     time.Duration
	Max     time.Duration
	Mean    time.Duration
}

func computeRenderLatencyStats(samples []time.Duration) renderLatencyStats {
	if len(samples) == 0 {
		return renderLatencyStats{}
	}
	sorted := append([]time.Duration(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var sum time.Duration
	for _, d := range sorted {
		sum += d
	}
	pct := func(p float64) time.Duration {
		idx := int(math.Ceil(p*float64(len(sorted)))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		return sorted[idx]
	}
	return renderLatencyStats{
		Samples: len(sorted),
		Min:     sorted[0],
		P50:     pct(0.50),
		P95:     pct(0.95),
		P99:     pct(0.99),
		Max:     sorted[len(sorted)-1],
		Mean:    sum / time.Duration(len(sorted)),
	}
}

const benchPlateLayout96Body = `kind: plate_layout
title: 96孔板 CCK-8 细胞活力实验布局
format: 96
mode: edge_pbs_moat
replicates: 4
overage_pct: 15`

const benchVivarium3CageBody = `kind: vivarium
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
    capacity: 5`

const benchAntibodyCardBody = `kind: antibody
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
product_url: https://www.abcam.com/products/primary-antibodies/ki67-antibody-ab15580.html`

const benchCalendarAgendaBody = `kind: calendar_agenda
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
    uri: calendar://event/confocal`

func buildBenchUnifiedDiff50Lines() string {
	var sb strings.Builder
	sb.WriteString("--- a/experiments/cck8_dose_response.asterml\n")
	sb.WriteString("+++ b/experiments/cck8_dose_response.asterml\n")
	// Hunk 1: 10 context + 10 removed + 10 added = 30 body lines (old=20, new=20)
	sb.WriteString("@@ -1,20 +1,20 @@\n")
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&sb, " param_ctx_%02d: %d\n", i, i*10)
		fmt.Fprintf(&sb, "-old_conc_%02d_uM: %.2f\n", i, float64(i)*0.5)
		fmt.Fprintf(&sb, "+new_conc_%02d_uM: %.2f\n", i, float64(i)*0.75)
	}
	// Hunk 2: 10 context + 5 removed + 5 added = 20 body lines (old=15, new=15) => total 50 diff body lines
	sb.WriteString("@@ -40,15 +40,15 @@\n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&sb, " step_ctx_%02d: incubation_%dmin\n", i, i*15)
		fmt.Fprintf(&sb, "-overage_step_%02d: 10%%\n", i)
		fmt.Fprintf(&sb, "+overage_step_%02d: 15%%\n", i)
		fmt.Fprintf(&sb, " check_ctx_%02d: verified\n", i)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func buildBenchCSV20Rows() string {
	var sb strings.Builder
	sb.WriteString("well,group,conc_uM,od450,viability_pct\n")
	groups := []string{"Control", "Drug_0.5uM", "Drug_2uM", "Drug_10uM", "Drug_50uM"}
	concs := []float64{0, 0.5, 2.0, 10.0, 50.0}
	for i := 0; i < 20; i++ {
		row := 'B' + (i / 10)
		col := 2 + (i % 10)
		g := i % len(groups)
		od := 1.28 - float64(g)*0.22 - float64(i%4)*0.015
		viab := (od / 1.28) * 100.0
		fmt.Fprintf(&sb, "%c%d,%s,%.2f,%.3f,%.1f%%\n", row, col, groups[g], concs[g], od, viab)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func buildStreamingChunks(openFence string, chunkSize int) []string {
	runes := []rune(openFence)
	if chunkSize <= 0 {
		chunkSize = 12
	}
	chunks := make([]string, 0, (len(runes)+chunkSize-1)/chunkSize)
	// Start right after the opening fence line so every chunk hits CodeBlockView.Open() == true.
	nl := strings.IndexByte(openFence, '\n')
	if nl < 0 {
		return []string{openFence}
	}
	prefixRunes := []rune(openFence[:nl+1])
	bodyRunes := []rune(openFence[nl+1:])
	for end := chunkSize; end < len(bodyRunes); end += chunkSize {
		chunks = append(chunks, string(prefixRunes)+string(bodyRunes[:end]))
	}
	chunks = append(chunks, openFence)
	return chunks
}

func newBenchMarkdownOptions(tok tokens.Tokens) *markdown.Options {
	return Apply(&markdown.Options{
		ShareSelection: true,
		Reveal:         &markdown.Reveal{Unit: markdown.AtOnce, Fade: -1},
	}, Config{
		Tokens:          tok,
		OnInsertAsterML: func(string) {},
		OnZoomSVG:       func(string) {},
		OnOpenLink:      func(string) {},
		OnAct:           func(string, string, map[string]any) {},
	})
}

func mountBenchStreamTester(tok tokens.Tokens, mdOpts *markdown.Options, initialText string, initialDone bool) (*ui.Tester, *ui.Signal[string], *ui.Signal[bool]) {
	textSig := ui.NewSignal(initialText)
	doneSig := ui.NewSignal(initialDone)
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(tok.Canvas),
			s.Padding(float32(tok.Spacing12)),
		).Children(func() {
			markdown.Stream(textSig, doneSig, mdOpts)
		})
	}, 880, 760, ui.TesterOptions{Dark: tok.Dark})
	return tt, textSig, doneSig
}

func TestChatFenceRenderPerfReport(t *testing.T) {
	tok := tokens.LightTokens()
	diff50 := buildBenchUnifiedDiff50Lines()
	if files, err := editor.ParsePatch(diff50); err != nil || len(files) == 0 {
		t.Fatalf("expected valid 50-line unified diff, got files=%d err=%v", len(files), err)
	}
	csv20 := buildBenchCSV20Rows()
	if tbl, err := ParseDelimitedTable(csv20, ',', 20); err != nil || len(tbl.Rows) != 20 {
		t.Fatalf("expected 20-row CSV table, got rows=%d err=%v", len(tbl.Rows), err)
	}

	type reportRow struct {
		Name  string
		Stats renderLatencyStats
	}
	rows := make([]reportRow, 0, 8)

	// 1. Streaming open-fence redraw (CodeBlockView.Open() == true, token-by-token markdown streaming)
	openPlate := "```asterlab\n" + benchPlateLayout96Body
	chunks := buildStreamingChunks(openPlate, 10)
	var openHits int
	streamOpts := newBenchMarkdownOptions(tok)
	origAsterLab := streamOpts.Code["asterlab"]
	streamOpts.Code["asterlab"] = func(b *markdown.CodeBlockView) {
		if b.Open() {
			openHits++
		}
		origAsterLab(b)
	}

	var streamSamples []time.Duration
	for round := 0; round < 6; round++ {
		tt, textSig, _ := mountBenchStreamTester(tok, streamOpts, "```asterlab\n", false)
		tt.Frame()
		for _, ch := range chunks {
			start := time.Now()
			textSig.Set(ch)
			tt.Frame()
			if round >= 1 { // skip first warmup round
				streamSamples = append(streamSamples, time.Since(start))
			}
		}
		if tt.HasText("孔板布局 ·") {
			tt.Close()
			t.Fatalf("open streaming fence unexpectedly upgraded before closing")
		}
		tt.Close()
	}
	if openHits == 0 {
		t.Fatalf("expected CodeBlockView.Open() == true hits during streaming, got 0")
	}
	rows = append(rows, reportRow{
		Name:  "Streaming open-fence redraw (CodeBlockView.Open()==true, token chunk)",
		Stats: computeRenderLatencyStats(streamSamples),
	})

	// 2. Closed graphical card upgrade & full layout/render frame time for all 6 card types
	upgradeCases := []struct {
		name     string
		lang     string
		body     string
		wantText string
	}{
		{
			name:     "Closed upgrade: 96-well plate_layout",
			lang:     "asterlab",
			body:     benchPlateLayout96Body,
			wantText: "孔板布局 · 96孔板 CCK-8 细胞活力实验布局",
		},
		{
			name:     "Closed upgrade: vivarium 3-cage dot array",
			lang:     "asterlab",
			body:     benchVivarium3CageBody,
			wantText: "动物房筛选 · 8 周龄 C57BL/6J 实验队列筛选",
		},
		{
			name:     "Closed upgrade: antibody editorial note card",
			lang:     "asterlab",
			body:     benchAntibodyCardBody,
			wantText: "抗体说明书 · Anti-Ki67 兔多克隆抗体",
		},
		{
			name:     "Closed upgrade: calendar_agenda circadian overlap strip",
			lang:     "asterlab",
			body:     benchCalendarAgendaBody,
			wantText: "日历日程 · 周末台面与动物房综合排程",
		},
		{
			name:     "Closed upgrade: diff fence -> RenderDiffBlock (50-line diff)",
			lang:     "diff",
			body:     diff50,
			wantText: "变更对比 · experiments/cck8_dose_response.asterml",
		},
		{
			name:     "Closed upgrade: 20-row csv table",
			lang:     "csv",
			body:     csv20,
			wantText: "CSV 数据表（20 行）",
		},
	}

	const upgradeWarmups = 2
	const upgradeIterations = 40
	mdOpts := newBenchMarkdownOptions(tok)
	for _, tc := range upgradeCases {
		openMD := "```" + tc.lang + "\n" + tc.body
		closedMD := openMD + "\n```\n"
		samples := make([]time.Duration, 0, upgradeIterations)

		for i := 0; i < upgradeWarmups+upgradeIterations; i++ {
			tt, textSig, doneSig := mountBenchStreamTester(tok, mdOpts, openMD, false)
			tt.Frame() // render open streaming state first

			start := time.Now()
			textSig.Set(closedMD)
			doneSig.Set(true)
			tt.Frame()
			elapsed := time.Since(start)

			if i == 0 {
				if !tt.HasText(tc.wantText) {
					joined := strings.Join(tt.Texts(), " | ")
					tt.Close()
					t.Fatalf("%s: missing upgraded text %q in %q", tc.name, tc.wantText, joined)
				}
				if tt.Image() == nil {
					tt.Close()
					t.Fatalf("%s: expected non-nil rendered image", tc.name)
				}
			}
			if i >= upgradeWarmups {
				samples = append(samples, elapsed)
			}
			tt.Close()
		}
		rows = append(rows, reportRow{
			Name:  tc.name,
			Stats: computeRenderLatencyStats(samples),
		})
	}

	// 3. Direct Unified RenderDiffBlock (50-line diff) full headless layout/render frame
	directDiffSamples := make([]time.Duration, 0, upgradeIterations)
	for i := 0; i < upgradeWarmups+upgradeIterations; i++ {
		start := time.Now()
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(tok.Canvas),
				s.Padding(float32(tok.Spacing12)),
			).Children(func() {
				RenderDiffBlock(tok, diff50)
			})
		}, 880, 760, ui.TesterOptions{Dark: false})
		tt.Frame()
		elapsed := time.Since(start)
		if i == 0 && tt.Image() == nil {
			tt.Close()
			t.Fatalf("direct RenderDiffBlock: expected non-nil rendered image")
		}
		if i >= upgradeWarmups {
			directDiffSamples = append(directDiffSamples, elapsed)
		}
		tt.Close()
	}
	rows = append(rows, reportRow{
		Name:  "Direct RenderDiffBlock (50-line unified diff, cold frame)",
		Stats: computeRenderLatencyStats(directDiffSamples),
	})

	var sb strings.Builder
	fmt.Fprintf(&sb, "\n=== chatfence MyGo Headless Frame Perf Report (880x760) ===\n")
	fmt.Fprintf(&sb, "Streaming open-fence verification: openHits=%d, chunks/round=%d\n\n", openHits, len(chunks))
	fmt.Fprintf(&sb, "| Scenario | N | P50 (ms) | P95 (ms) | P99 (ms) | Mean (ms) |\n")
	fmt.Fprintf(&sb, "|---|---:|---:|---:|---:|---:|\n")
	for _, r := range rows {
		ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
		fmt.Fprintf(&sb, "| %s | %d | %.4f | %.4f | %.4f | %.4f |\n",
			r.Name, r.Stats.Samples, ms(r.Stats.P50), ms(r.Stats.P95), ms(r.Stats.P99), ms(r.Stats.Mean))
	}
	t.Log(sb.String())
}

func BenchmarkChatFenceStreamingOpenFence(b *testing.B) {
	tok := tokens.LightTokens()
	mdOpts := newBenchMarkdownOptions(tok)
	openPlate := "```asterlab\n" + benchPlateLayout96Body
	chunks := buildStreamingChunks(openPlate, 10)

	tt, textSig, _ := mountBenchStreamTester(tok, mdOpts, "```asterlab\n", false)
	tt.Frame()
	defer func() {
		if tt != nil {
			tt.Close()
		}
	}()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx := i % len(chunks)
		if i > 0 && idx == 0 {
			b.StopTimer()
			tt.Close()
			tt, textSig, _ = mountBenchStreamTester(tok, mdOpts, "```asterlab\n", false)
			tt.Frame()
			b.StartTimer()
		}
		textSig.Set(chunks[idx])
		tt.Frame()
	}
}

func benchmarkClosedFenceUpgrade(b *testing.B, lang, body string) {
	tok := tokens.LightTokens()
	mdOpts := newBenchMarkdownOptions(tok)
	openMD := "```" + lang + "\n" + body
	closedMD := openMD + "\n```\n"

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		tt, textSig, doneSig := mountBenchStreamTester(tok, mdOpts, openMD, false)
		tt.Frame()
		b.StartTimer()

		textSig.Set(closedMD)
		doneSig.Set(true)
		tt.Frame()

		b.StopTimer()
		tt.Close()
		b.StartTimer()
	}
}

func BenchmarkChatFenceUpgradePlateLayout96(b *testing.B) {
	benchmarkClosedFenceUpgrade(b, "asterlab", benchPlateLayout96Body)
}

func BenchmarkChatFenceUpgradeVivarium3Cage(b *testing.B) {
	benchmarkClosedFenceUpgrade(b, "asterlab", benchVivarium3CageBody)
}

func BenchmarkChatFenceUpgradeAntibodyCard(b *testing.B) {
	benchmarkClosedFenceUpgrade(b, "asterlab", benchAntibodyCardBody)
}

func BenchmarkChatFenceUpgradeCalendarAgenda(b *testing.B) {
	benchmarkClosedFenceUpgrade(b, "asterlab", benchCalendarAgendaBody)
}

func BenchmarkChatFenceUpgradeDiff50(b *testing.B) {
	benchmarkClosedFenceUpgrade(b, "diff", buildBenchUnifiedDiff50Lines())
}

func BenchmarkChatFenceRenderDiffBlock50(b *testing.B) {
	tok := tokens.LightTokens()
	diff50 := buildBenchUnifiedDiff50Lines()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(tok.Canvas),
				s.Padding(float32(tok.Spacing12)),
			).Children(func() {
				RenderDiffBlock(tok, diff50)
			})
		}, 880, 760, ui.TesterOptions{Dark: false})
		tt.Frame()
		b.StopTimer()
		tt.Close()
		b.StartTimer()
	}
}

func BenchmarkChatFenceUpgradeCSV20Rows(b *testing.B) {
	benchmarkClosedFenceUpgrade(b, "csv", buildBenchCSV20Rows())
}
