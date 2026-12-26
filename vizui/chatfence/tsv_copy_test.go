package chatfence

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestExtractCardTSVAllSupportedKinds(t *testing.T) {
	t.Run("csv_untruncated", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("well,group,od450\n")
		for i := 1; i <= 25; i++ {
			b.WriteString(fmt.Sprintf("A%d,Ctrl,0.%02d\n", i, i))
		}
		tsv, ok := ExtractCardTSV("csv", b.String())
		if !ok {
			t.Fatal("expected csv ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 26 {
			t.Fatalf("csv TSV lines = %d, want 26 (no preview cap truncation)", len(lines))
		}
		if lines[0] != "well\tgroup\tod450" || lines[25] != "A25\tCtrl\t0.25" {
			t.Fatalf("unexpected csv TSV boundary lines: first=%q last=%q", lines[0], lines[25])
		}
		if strings.HasSuffix(tsv, "\n") {
			t.Fatalf("TSV must not end with trailing newline")
		}
	})

	t.Run("tsv", func(t *testing.T) {
		raw := "sample\tvalue\nS1\t12.5\nS2\t18.0\n"
		tsv, ok := ExtractCardTSV("tsv", raw)
		if !ok {
			t.Fatal("expected tsv ExtractCardTSV ok=true")
		}
		want := "sample\tvalue\nS1\t12.5\nS2\t18.0"
		if tsv != want {
			t.Fatalf("tsv = %q, want %q", tsv, want)
		}
	})

	t.Run("krt_table", func(t *testing.T) {
		body := `kind: krt_table
title: STAR Methods KRT
rows:
  - category: antibody
    name: Rabbit anti-Ki67
    vendor: Abcam
    catalog_no: ab15580
    rrid: RRID:AB_443209
    notes: IF 1:200
  - category: organism
    name: 'Mouse: C57BL/6J'
    vendor: The Jackson Laboratory
    catalog_no: '000664'
    rrid: ''
`
		tsv, ok := ExtractCardTSV("krt_table", body)
		if !ok {
			t.Fatal("expected krt_table ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 3 {
			t.Fatalf("krt_table lines = %d, want 3:\n%s", len(lines), tsv)
		}
		if lines[0] != "Resource Type\tResource\tSource\tIdentifier\tNotes" {
			t.Fatalf("unexpected krt_table header: %q", lines[0])
		}
		if lines[1] != "抗体\tRabbit anti-Ki67\tAbcam\tab15580; RRID:AB_443209\tIF 1:200" {
			t.Fatalf("unexpected krt_table row 1: %q", lines[1])
		}
		if lines[2] != "实验模型\tMouse: C57BL/6J\tThe Jackson Laboratory\t000664\t" {
			t.Fatalf("unexpected krt_table row 2: %q", lines[2])
		}
		// Calling with "asterlab" outer fence kind should resolve to the exact same TSV.
		if tsv2, ok2 := ExtractCardTSV("asterlab", body); !ok2 || tsv2 != tsv {
			t.Fatalf("asterlab wrapper mismatch: ok=%v tsv=%q", ok2, tsv2)
		}
	})

	t.Run("ratio_dilution", func(t *testing.T) {
		body := `kind: ratio_dilution
title: Ki67 一抗工作液
stock_name: Ki67 一抗
diluent_name: 抗体稀释液
ratio_denom: 200
target_count: 24
volume_per_target_ul: 100
overage_pct: 10`
		tsv, ok := ExtractCardTSV("ratio_dilution", body)
		if !ok {
			t.Fatal("expected ratio_dilution ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 4 {
			t.Fatalf("ratio_dilution lines = %d, want 4:\n%s", len(lines), tsv)
		}
		if !strings.HasPrefix(lines[0], "Component\tVolume (µL)\tVolume (mL)") {
			t.Fatalf("unexpected ratio_dilution header: %q", lines[0])
		}
		if !strings.Contains(lines[1], "Ki67 一抗\t13.2\t0.0132\t1:200") {
			t.Fatalf("unexpected stock row: %q", lines[1])
		}
		if !strings.Contains(lines[3], "工作液总量\t2640\t2.64") {
			t.Fatalf("unexpected total row: %q", lines[3])
		}
	})

	t.Run("serial_dilution", func(t *testing.T) {
		body := `kind: serial_dilution
title: BSA 标准品梯度稀释
top_conc: 2000
conc_unit: µg/mL
dilution_factor: 2
steps: 4
target_step_volume_ul: 100`
		tsv, ok := ExtractCardTSV("serial_dilution", body)
		if !ok {
			t.Fatal("expected serial_dilution ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 5 {
			t.Fatalf("serial_dilution lines = %d, want 5:\n%s", len(lines), tsv)
		}
		if !strings.Contains(lines[1], "\t2000\tµg/mL\t") || !strings.Contains(lines[4], "\t250\tµg/mL\t") {
			t.Fatalf("unexpected serial dilution steps:\n%s", tsv)
		}
	})

	t.Run("mastermix_components", func(t *testing.T) {
		body := `kind: mastermix
title: GelMA Mastermix
components:
  - name: GelMA
    stock_percent: 10
    target_percent: 5
    volume_ul: 500
    notes: 37°C warm
  - name: LAP
    stock_percent: 0.5
    target_percent: 0.05
    volume_ul: 100`
		tsv, ok := ExtractCardTSV("mastermix", body)
		if !ok {
			t.Fatal("expected mastermix ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 3 {
			t.Fatalf("mastermix lines = %d, want 3:\n%s", len(lines), tsv)
		}
		if lines[0] != "Component\tStock\tTarget\tVolume\tNotes" {
			t.Fatalf("unexpected mastermix header: %q", lines[0])
		}
		if lines[1] != "GelMA\t10%\t5%\t500 µL\t37°C warm" {
			t.Fatalf("unexpected mastermix row 1: %q", lines[1])
		}
	})

	t.Run("dilution_flat_params", func(t *testing.T) {
		body := `kind: dilution
title: VEGF Dilution
stock: {value: 10, unit: ug/mL}
target: {value: 50, unit: ng/mL}
final_volume: {value: 1980, unit: uL}`
		tsv, ok := ExtractCardTSV("dilution", body)
		if !ok {
			t.Fatal("expected dilution ExtractCardTSV ok=true")
		}
		if !strings.Contains(tsv, "Parameter\tValue") || !strings.Contains(tsv, "1980 uL") {
			t.Fatalf("unexpected dilution TSV:\n%s", tsv)
		}
	})

	t.Run("vivarium", func(t *testing.T) {
		body := `kind: vivarium
title: C57BL/6J 筛选
grade: SPF
cages:
  - cage_code: C-101
    strain: C57BL/6J
    genotype: WT
    age_wk: 8
    male_count: 4
    female_count: 0
    status: Ready
  - cage_code: C-104
    strain: C57BL/6J
    age_wk: 9
    male_count: 0
    female_count: 3`
		tsv, ok := ExtractCardTSV("vivarium", body)
		if !ok {
			t.Fatal("expected vivarium ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 3 {
			t.Fatalf("vivarium lines = %d, want 3:\n%s", len(lines), tsv)
		}
		if lines[0] != "Cage\tStrain\tSex\tCount\tStatus\tAge" {
			t.Fatalf("unexpected vivarium header: %q", lines[0])
		}
		if lines[1] != "C-101\tC57BL/6J WT\t4♂\t4\tReady\t8 周" {
			t.Fatalf("unexpected vivarium row 1: %q", lines[1])
		}
		if lines[2] != "C-104\tC57BL/6J\t3♀\t3\tSPF · IACUC 有效\t9 周" {
			t.Fatalf("unexpected vivarium row 2: %q", lines[2])
		}
	})

	t.Run("plate_layout_moat", func(t *testing.T) {
		body := `kind: plate_layout
format: 96
mode: edge_pbs_moat
replicates: 3`
		tsv, ok := ExtractCardTSV("plate_layout", body)
		if !ok {
			t.Fatal("expected plate_layout ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 97 {
			t.Fatalf("plate_layout lines = %d, want 97 (1 header + 96 wells)", len(lines))
		}
		if lines[0] != "Well\tGroup\tConcentration\tRole" {
			t.Fatalf("unexpected plate header: %q", lines[0])
		}
		if lines[1] != "A1\tPBS\t\tPBS Moat" {
			t.Fatalf("expected A1 to be PBS Moat, got %q", lines[1])
		}
		// B2 is row 1, col 1 -> index 1 + 12 + 1 = 14
		if lines[14] != "B2\t\t\tSample" {
			t.Fatalf("expected B2 to be Sample, got %q", lines[14])
		}
	})

	t.Run("plate_explicit_wells_and_groups", func(t *testing.T) {
		body := `kind: plate
wells:
  - well: B2
    group: Drug High
    concentration: 100
    unit: nM
    role: Sample
  - well: A1
    group: Blank
    role: Blank`
		tsv, ok := ExtractCardTSV("plate", body)
		if !ok {
			t.Fatal("expected plate ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 3 {
			t.Fatalf("plate lines = %d, want 3:\n%s", len(lines), tsv)
		}
		if lines[1] != "A1\tBlank\t\tBlank" || lines[2] != "B2\tDrug High\t100 nM\tSample" {
			t.Fatalf("unexpected sorted plate rows:\n%s", tsv)
		}
	})

	t.Run("calendar_agenda", func(t *testing.T) {
		body := `kind: calendar_agenda
events:
  - date: '2026-12-26'
    title: CCK-8 读数
    start_hour: 9.5
    end_hour: 11.5
    domain: experiment
    overlap: true
    overlap_note: 与称重重叠`
		tsv, ok := ExtractCardTSV("calendar_agenda", body)
		if !ok {
			t.Fatal("expected calendar_agenda ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 2 {
			t.Fatalf("calendar_agenda lines = %d, want 2:\n%s", len(lines), tsv)
		}
		if lines[0] != "Date\tWeekday\tStart\tEnd\tTitle\tDomain\tOverlap\tNotes" {
			t.Fatalf("unexpected calendar_agenda header: %q", lines[0])
		}
		if lines[1] != "2026-12-26\t周六\t09:30\t11:30\tCCK-8 读数\t实验\tYes\t与称重重叠" {
			t.Fatalf("unexpected calendar_agenda row: %q", lines[1])
		}
	})

	t.Run("schedule_calendar", func(t *testing.T) {
		body := `kind: schedule_calendar
events:
  - day_offset: 0
    date: 12/26
    time: '09:30'
    title: 铺板
    duration: 45 min
    type: hands_on
    status: done
  - day_offset: 3
    date: 12/29
    title: 终点读数
    type: checkpoint
    status: planned`
		tsv, ok := ExtractCardTSV("schedule_calendar", body)
		if !ok {
			t.Fatal("expected schedule_calendar ExtractCardTSV ok=true")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 3 {
			t.Fatalf("schedule_calendar lines = %d, want 3:\n%s", len(lines), tsv)
		}
		if lines[0] != "Day\tDate\tTime\tTitle\tDuration\tType\tStatus" {
			t.Fatalf("unexpected schedule_calendar header: %q", lines[0])
		}
		if lines[1] != "D0\t12/26\t09:30\t铺板\t45 min\t人工操作\t已完成" {
			t.Fatalf("unexpected schedule_calendar row 1: %q", lines[1])
		}
	})

	t.Run("unsupported_or_empty", func(t *testing.T) {
		for _, tc := range []struct{ kind, body string }{
			{"svg", `<svg><rect/></svg>`},
			{"diff", "-a\n+b"},
			{"protocol_brief", "kind: protocol_brief\nobjective: test"},
			{"krt_table", ""},
			{"csv", ""},
		} {
			if got, ok := ExtractCardTSV(tc.kind, tc.body); ok || got != "" {
				t.Errorf("ExtractCardTSV(%q) = (%q, %v), want (\"\", false)", tc.kind, got, ok)
			}
		}
	})
}

func TestCopyMarkdownTableAsTSV(t *testing.T) {
	md := `| Group | Dose (nM) | Mean \| SD |
| :--- | :---: | ---: |
| Control | 0 | 1.00 \| 0.05 |
| Drug A | 10 | 0.48 \| 0.03 |`

	tsv, ok := CopyMarkdownTableAsTSV(md)
	if !ok {
		t.Fatal("expected CopyMarkdownTableAsTSV ok=true")
	}
	want := "Group\tDose (nM)\tMean | SD\nControl\t0\t1.00 | 0.05\nDrug A\t10\t0.48 | 0.03"
	if tsv != want {
		t.Fatalf("CopyMarkdownTableAsTSV =\n%q\nwant:\n%q", tsv, want)
	}

	// Pipe table without outer pipes.
	compact := "A | B\n--- | ---\n1 | 2"
	tsv2, ok2 := CopyMarkdownTableAsTSV(compact)
	if !ok2 || tsv2 != "A\tB\n1\t2" {
		t.Fatalf("compact table got (%q, %v), want (\"A\\tB\\n1\\t2\", true)", tsv2, ok2)
	}

	// Reject non-table text.
	if _, ok := CopyMarkdownTableAsTSV("just a normal paragraph\nwith two lines"); ok {
		t.Fatal("expected non-table text to return ok=false")
	}
	if _, ok := CopyMarkdownTableAsTSV("| H1 | H2 |\n| --- | --- |"); ok {
		t.Fatal("expected header-only table with no data rows to return ok=false")
	}
}

func TestFigureFrameCopyMorphTrailingNewlineAndTSVButton(t *testing.T) {
	tok := tokens.LightTokens()
	krtMD := "```asterlab\n" +
		"kind: krt_table\n" +
		"title: 资源核查\n" +
		"rows:\n" +
		"  - category: antibody\n" +
		"    name: Anti-Ki67\n" +
		"    vendor: Abcam\n" +
		"    catalog_no: ab15580\n" +
		"    rrid: RRID:AB_443209\n" +
		"```\n"

	mdOpts := Apply(&markdown.Options{}, Config{Tokens: tok})
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(tok.Canvas),
			s.Padding(12),
		).Children(func() {
			markdown.Stream(ui.NewSignal(krtMD), ui.NewSignal(true), mdOpts)
		})
	}, 900, 560, ui.TesterOptions{})
	defer tt.Close()

	tt.Advance(200 * time.Millisecond)
	if !tt.HasText("复制给 Excel/Prism") || !tt.HasText("复制源码") {
		t.Fatalf("expected both 复制给 Excel/Prism and 复制源码 buttons, got %v", tt.Texts())
	}

	// 1. Clicking 复制源码 copies raw source WITHOUT trailing newline and morphs to 已复制 for 2s.
	if err := tt.Click("复制源码"); err != nil {
		t.Fatalf("Click(复制源码) failed: %v", err)
	}
	tt.Frame()
	clip := tt.Clipboard()
	if !strings.Contains(clip, "kind: krt_table") || strings.HasSuffix(clip, "\n") {
		t.Fatalf("unexpected raw copy clipboard (must trim trailing \\n): %q", clip)
	}
	if !tt.HasText("已复制") {
		t.Fatalf("expected 复制源码 button to morph to 已复制, got %v", tt.Texts())
	}

	// Still morphed after 1s, reverts back after passing 2s.
	tt.Advance(1 * time.Second)
	if !tt.HasText("已复制") {
		t.Fatalf("expected 复制源码 button to remain 已复制 at 1s")
	}
	tt.Advance(1200 * time.Millisecond)
	if tt.HasText("已复制") {
		t.Fatalf("expected 已复制 to revert after 2s, got %v", tt.Texts())
	}
	if !tt.HasText("复制源码") {
		t.Fatalf("expected 复制源码 label restored after 2s, got %v", tt.Texts())
	}

	// 2. Clicking 复制给 Excel/Prism copies TSV for Excel/Prism and also morphs for 2s.
	if err := tt.Click("复制给 Excel/Prism"); err != nil {
		t.Fatalf("Click(复制给 Excel/Prism) failed: %v", err)
	}
	tt.Frame()
	tsvClip := tt.Clipboard()
	wantTSV := "Resource Type\tResource\tSource\tIdentifier\tNotes\n抗体\tAnti-Ki67\tAbcam\tab15580; RRID:AB_443209\t"
	if tsvClip != wantTSV {
		t.Fatalf("TSV clipboard =\n%q\nwant:\n%q", tsvClip, wantTSV)
	}
	if !tt.HasText("已复制") {
		t.Fatalf("expected 复制给 Excel/Prism button to morph to 已复制")
	}
	tt.Advance(2100 * time.Millisecond)
	if !tt.HasText("复制给 Excel/Prism") || tt.HasText("已复制") {
		t.Fatalf("expected 复制给 Excel/Prism label restored after 2s, got %v", tt.Texts())
	}

	// 3. Clicking copy then immediately closing tester cancels timer cleanly (no race/leak).
	if err := tt.Click("复制源码"); err != nil {
		t.Fatalf("second Click(复制源码) failed: %v", err)
	}
	tt.Frame()
}

func TestSVGFenceHasNoCopyTableButtonAndCSVFenceHasIt(t *testing.T) {
	tok := tokens.LightTokens()
	mdOpts := Apply(&markdown.Options{}, Config{Tokens: tok})

	t.Run("svg_no_copy_table", func(t *testing.T) {
		svgMD := "```svg\n<svg width=\"120\" height=\"60\"><rect x=\"4\" y=\"4\" width=\"100\" height=\"40\" stroke=\"#000\"/></svg>\n```\n"
		tt := ui.NewTesterWith(func() {
			markdown.Stream(ui.NewSignal(svgMD), ui.NewSignal(true), mdOpts)
		}, 720, 360, ui.TesterOptions{})
		defer tt.Close()
		tt.Advance(100 * time.Millisecond)
		if tt.HasText("复制给 Excel/Prism") {
			t.Fatalf("SVG fence must not show 复制给 Excel/Prism button, got %v", tt.Texts())
		}
		if !tt.HasText("复制源码") {
			t.Fatalf("SVG fence should still show 复制源码 button")
		}
	})

	t.Run("csv_has_copy_table_and_selectable_cells", func(t *testing.T) {
		csvMD := "```csv\nWell,Group,OD450\nA1,Control,0.85\nA2,Treated,0.42\n```\n"
		tt := ui.NewTesterWith(func() {
			markdown.Stream(ui.NewSignal(csvMD), ui.NewSignal(true), mdOpts)
		}, 720, 360, ui.TesterOptions{})
		defer tt.Close()
		tt.Advance(100 * time.Millisecond)
		if !tt.HasText("复制给 Excel/Prism") {
			t.Fatalf("CSV fence should show 复制给 Excel/Prism button, got %v", tt.Texts())
		}
		if err := tt.Click("复制给 Excel/Prism"); err != nil {
			t.Fatalf("Click(复制给 Excel/Prism) on CSV failed: %v", err)
		}
		tt.Frame()
		want := "Well\tGroup\tOD450\nA1\tControl\t0.85\nA2\tTreated\t0.42"
		if got := tt.Clipboard(); got != want {
			t.Fatalf("CSV 复制给 Excel/Prism clipboard = %q, want %q", got, want)
		}

		// Verify CSV header and body cells are selectable via pointer focus + selectAll/copy and drag.
		for _, cellText := range []string{"OD450", "Control", "0.85"} {
			rect, ok := tt.Find(cellText)
			if !ok {
				t.Fatalf("could not find CSV cell %q", cellText)
			}
			pt := ui.Point{X: rect.X + 4, Y: rect.Y + rect.H/2}
			tt.MoveTo(pt)
			if cur := tt.Cursor(); cur != s.CursorText {
				t.Fatalf("expected text cursor over CSV cell %q, got %v", cellText, cur)
			}
			tt.SetClipboard("")
			tt.Drag(ui.Point{X: rect.X + 1, Y: rect.Y + rect.H/2}, ui.Point{X: rect.X + rect.W - 1, Y: rect.Y + rect.H/2})
			tt.Frame()
			if !tt.Command("copy") {
				t.Fatalf("expected copy command enabled after dragging CSV cell %q", cellText)
			}
			if got := strings.TrimSpace(tt.Clipboard()); got != cellText {
				t.Fatalf("expected dragged CSV cell %q copied to clipboard, got %q", cellText, got)
			}
		}
	})
}

func TestRenderDiffBlockFallbackLinesSelectable(t *testing.T) {
	tok := tokens.LightTokens()
	// Plain non-patch text forces the graceful fallback path (visuals.go lines 71-116).
	fallbackDiff := "HEADER_TOKEN\nCONTEXT_VALUE_42"
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(12)).Children(func() {
			RenderDiffBlock(tok, fallbackDiff)
		})
	}, 640, 240, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()

	rect, ok := tt.Find("CONTEXT_VALUE_42")
	if !ok {
		t.Fatalf("could not find fallback diff line, texts=%v", tt.Texts())
	}
	center := ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2}
	tt.SetClipboard("")
	tt.ClickCount(center, 2)
	tt.Command("copy")
	if got := strings.TrimSpace(tt.Clipboard()); got != "CONTEXT_VALUE_42" {
		t.Fatalf("expected RenderDiffBlock fallback line to be selectable; got %q", got)
	}
}
