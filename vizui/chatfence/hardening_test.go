package chatfence

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestMassVolumeCardRenderingAndTSV(t *testing.T) {
	tok := tokens.LightTokens()

	t.Run("auto_compute_from_target_pct_and_never_shows_1_to_20", func(t *testing.T) {
		body := `kind: mass_volume
title: 5% BSA 封闭液配制
solute: BSA 干粉
target_pct: 5
final_volume: 44
volume_unit: mL
solvent: TBST
overage_pct: 10
storage: 4°C 保存不超过 3 天
notes: 轻柔颠倒混匀，避免剧烈涡旋起泡`

		parsed := ParseAsterLabFence(body)
		if !parsed.OK {
			t.Fatal("expected ParseAsterLabFence ok=true for mass_volume")
		}
		if parsed.KindLabel != "称重配液" {
			t.Fatalf("KindLabel = %q, want 称重配液", parsed.KindLabel)
		}
		if !IsInsertableAsterLabKind(parsed.Kind) {
			t.Fatal("expected mass_volume to be insertable")
		}

		// Verify ExtractCardTSV computes exact 2.2 g (5 * 44 / 100) and outputs Excel/Prism TSV.
		tsv, ok := ExtractCardTSV("mass_volume", body)
		if !ok {
			t.Fatal("expected ExtractCardTSV ok=true for mass_volume")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 3 {
			t.Fatalf("mass_volume TSV lines = %d, want 3:\n%s", len(lines), tsv)
		}
		if lines[0] != "Component\tAmount\tUnit\tTarget Conc\tNotes" {
			t.Fatalf("unexpected header: %q", lines[0])
		}
		if lines[1] != "BSA 干粉\t2.2\tg\t5% w/v\t+10% overage" {
			t.Fatalf("unexpected solute row: %q", lines[1])
		}
		if !strings.HasPrefix(lines[2], "TBST (定容至)\t44\tmL\t\t") {
			t.Fatalf("unexpected solvent row: %q", lines[2])
		}
		if strings.Contains(tsv, "1:20") {
			t.Fatalf("mass_volume TSV must never display liquid 1:20 ratio:\n%s", tsv)
		}

		// Render full fence in MyGo headless tester and verify calm UI + TSV copy button.
		md := "```asterlab\n" + body + "\n```\n"
		mdOpts := Apply(&markdown.Options{}, Config{
			Tokens:          tok,
			OnInsertAsterML: func(string) {},
		})
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(12)).Children(func() {
				markdown.Stream(ui.NewSignal(md), ui.NewSignal(true), mdOpts)
			})
		}, 820, 480, ui.TesterOptions{})
		defer tt.Close()
		tt.Advance(200 * time.Millisecond)

		joined := strings.Join(tt.Texts(), "\n")
		for _, want := range []string{
			"称重配液",
			"5% BSA 封闭液配制",
			"称取溶质 · BSA 干粉",
			"2.2 g",
			"溶剂定容至 · TBST",
			"44 mL",
			"5% w/v",
			"插入笔记",
			"复制给 Excel/Prism",
			"复制源码",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("rendered mass_volume card missing %q in:\n%s", want, joined)
			}
		}
		if strings.Contains(joined, "1:20") {
			t.Fatalf("mass_volume card must NEVER render 1:20 v/v ratio:\n%s", joined)
		}

		if err := tt.Click("复制给 Excel/Prism"); err != nil {
			t.Fatalf("Click(复制给 Excel/Prism) failed: %v", err)
		}
		tt.Frame()
		if got := tt.Clipboard(); got != tsv {
			t.Fatalf("clipboard TSV mismatch:\ngot:  %q\nwant: %q", got, tsv)
		}
	})

	t.Run("aliases_and_target_conc_and_subgram_mg", func(t *testing.T) {
		for _, alias := range []string{"mass_volume", "solid_prep", "wv_prep", "weigh_prep"} {
			if got := friendlyModuleKindZH(alias); got != "称重配液" {
				t.Errorf("friendlyModuleKindZH(%q) = %q, want 称重配液", alias, got)
			}
			if !IsInsertableAsterLabKind(alias) {
				t.Errorf("IsInsertableAsterLabKind(%q) = false, want true", alias)
			}
		}

		// target_conc + target_unit (50 mg/mL in 44 mL -> 2.2 g)
		bodyConc := `kind: solid_prep
solute: BSA 干粉
target_conc: 50
target_unit: mg/mL
final_volume: 44 mL
solvent: TBST`
		tsv, ok := ExtractCardTSV("solid_prep", bodyConc)
		if !ok {
			t.Fatal("expected solid_prep ExtractCardTSV ok=true")
		}
		if !strings.Contains(tsv, "BSA 干粉\t2.2\tg\t50 mg/mL\t") {
			t.Fatalf("unexpected solid_prep TSV:\n%s", tsv)
		}

		// Sub-gram auto unit: 0.5% w/v in 50 mL -> 250 mg
		bodyMG := `kind: wv_prep
solute: Triton X-100 固体
target_pct: 0.5
final_volume: 50
volume_unit: mL
solvent: PBS`
		tsvMG, ok := ExtractCardTSV("wv_prep", bodyMG)
		if !ok {
			t.Fatal("expected wv_prep ExtractCardTSV ok=true")
		}
		if !strings.Contains(tsvMG, "\t250\tmg\t0.5% w/v\t") {
			t.Fatalf("expected 250 mg auto-computed, got:\n%s", tsvMG)
		}

		// Explicit mass_needed preserved verbatim.
		bodyExplicit := `kind: weigh_prep
solute: NaCl
mass_needed: 8.766
mass_unit: g
final_volume: 1
volume_unit: L
solvent: ddH2O`
		tsvExp, ok := ExtractCardTSV("weigh_prep", bodyExplicit)
		if !ok {
			t.Fatal("expected weigh_prep ExtractCardTSV ok=true")
		}
		if !strings.Contains(tsvExp, "NaCl\t8.766\tg\t") || !strings.Contains(tsvExp, "ddH2O (定容至)\t1\tL\t") {
			t.Fatalf("unexpected explicit weigh_prep TSV:\n%s", tsvExp)
		}
	})

	t.Run("help_cards_mass_volume_yaml_list_notes_rendered_and_in_tsv", func(t *testing.T) {
		// Exact YAML template from AsterNous help://cards/mass_volume (with YAML list `notes:`).
		body := `kind: mass_volume
title: 5% BSA 封闭液配制 (w/v)
solute: BSA 干粉
solvent: 1× TBST
target_pct: 5
final_volume: 44
volume_unit: mL
mass_needed: 2.2
mass_unit: g
overage_pct: 10
storage: 4°C 避光保存
notes:
  - 先加约 80% 体积 TBST 充分溶解后再定容至 44 mL`

		const wantNote = "先加约 80% 体积 TBST 充分溶解后再定容至 44 mL"

		tsv, ok := ExtractCardTSV("mass_volume", body)
		if !ok {
			t.Fatal("expected ExtractCardTSV ok=true for help://cards/mass_volume template")
		}
		lines := strings.Split(tsv, "\n")
		if len(lines) != 3 {
			t.Fatalf("mass_volume TSV lines = %d, want 3:\n%s", len(lines), tsv)
		}
		if wantSolventRow := "1× TBST (定容至)\t44\tmL\t\t4°C 避光保存; " + wantNote; lines[2] != wantSolventRow {
			t.Fatalf("solvent TSV row mismatch:\ngot:  %q\nwant: %q", lines[2], wantSolventRow)
		}

		md := "```asterlab\n" + body + "\n```\n"
		mdOpts := Apply(&markdown.Options{}, Config{
			Tokens:          tok,
			OnInsertAsterML: func(string) {},
		})
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(12)).Children(func() {
				markdown.Stream(ui.NewSignal(md), ui.NewSignal(true), mdOpts)
			})
		}, 820, 480, ui.TesterOptions{})
		defer tt.Close()
		tt.Advance(200 * time.Millisecond)

		joined := strings.Join(tt.Texts(), "\n")
		for _, want := range []string{
			"5% BSA 封闭液配制 (w/v)",
			"2.2 g",
			"44 mL",
			"储存：4°C 避光保存 · " + wantNote,
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("rendered help://cards/mass_volume card missing %q in:\n%s", want, joined)
			}
		}

		// Multi-item YAML list notes + []string slice join with "；".
		multiBody := body + "\n  - 轻柔颠倒混匀，避免剧烈涡旋起泡"
		wantMultiNotes := wantNote + "；轻柔颠倒混匀，避免剧烈涡旋起泡"
		tsvMulti, ok := ExtractCardTSV("mass_volume", multiBody)
		if !ok {
			t.Fatal("expected ExtractCardTSV ok=true for multi-item list notes")
		}
		if !strings.Contains(tsvMulti, "4°C 避光保存; "+wantMultiNotes) {
			t.Fatalf("expected multi-item list notes joined with ； in TSV, got:\n%s", tsvMulti)
		}

		specStrSlice, ok := parseMassVolumeSpec(map[string]any{
			"solute":       "BSA",
			"solvent":      "TBST",
			"target_pct":   5.0,
			"final_volume": 44.0,
			"notes":        []string{"第一步溶解", "第二步定容"},
		})
		if !ok {
			t.Fatal("expected parseMassVolumeSpec ok=true for []string notes")
		}
		if specStrSlice.Notes != "第一步溶解；第二步定容" {
			t.Fatalf("[]string notes = %q, want %q", specStrSlice.Notes, "第一步溶解；第二步定容")
		}
	})
}

func TestDeduplicateMediaArtifactsLatestWinsAndPreservesOrder(t *testing.T) {
	in := []MediaArtifact{
		{Path: " /vault/figures/cck8_day6.png ", RelPath: "figures/cck8_day6.png", Kind: "image", SizeByte: 1000},
		{Path: "/vault/results/stats.csv", RelPath: "results/stats.csv", Kind: "data", SizeByte: 420},
		{Path: "/vault/figures/../figures/./cck8_day6.png", RelPath: "./figures/cck8_day6.png", Kind: "image", SizeByte: 2450},
		{Path: "/vault/figures/dose_curve.svg", RelPath: "figures/dose_curve.svg", Kind: "svg", SizeByte: 800},
		// Distinct absolute path with same RelPath basename must NOT collapse.
		{Path: "/other_dir/stats.csv", RelPath: "results/stats.csv", Kind: "data", SizeByte: 999},
	}

	got := DeduplicateMediaArtifacts(in)
	if len(got) != 4 {
		t.Fatalf("DeduplicateMediaArtifacts len = %d, want 4: %+v", len(got), got)
	}
	// Slot 0 keeps cck8_day6 visual position with latest entry's SizeByte (2450).
	if got[0].SizeByte != 2450 || got[0].RelPath != "./figures/cck8_day6.png" {
		t.Fatalf("slot 0 expected latest cck8_day6 (2450 B), got %+v", got[0])
	}
	if got[1].Path != "/vault/results/stats.csv" || got[2].Path != "/vault/figures/dose_curve.svg" || got[3].Path != "/other_dir/stats.csv" {
		t.Fatalf("unexpected order after dedup: %+v", got)
	}

	// RenderMediaStrip with overwritten PNG renders only 1 thumbnail card (never duplicates).
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "cck8_day6.png")
	sz := writeTestRasterPNG(t, pngPath)
	dupArts := []MediaArtifact{
		{Path: pngPath, RelPath: "figures/cck8_day6.png", Kind: "image", SizeByte: 100},
		{Path: filepath.Join(dir, ".", "cck8_day6.png"), RelPath: "./figures/cck8_day6.png", Kind: "image", SizeByte: sz},
	}
	tok := tokens.LightTokens()
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(12)).Children(func() {
			RenderMediaStrip(tok, dupArts, nil)
		})
	}, 720, 320, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()

	thumbCount := 0
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "cck8_day6.png") && strings.HasPrefix(txt, "图像 · ") {
			thumbCount++
		}
	}
	if thumbCount != 1 {
		t.Fatalf("expected exactly 1 deduplicated thumbnail for cck8_day6.png, got %d; texts=%v", thumbCount, tt.Texts())
	}
}

func TestRenderMediaStripDirectCSVTSVPreviewAndCopy(t *testing.T) {
	dir := t.TempDir()

	// Build a 15-row CSV with UTF-8 BOM (> mediaDelimitedPreviewRows=12 so we verify
	// that inline preview truncates gracefully while "复制给 Excel/Prism" copies ALL 15 rows).
	var csvBuilder strings.Builder
	csvBuilder.WriteString("\ufeffWell,Group,Dose_nM,OD450,Viability_Pct\n")
	for i := 1; i <= 15; i++ {
		fmt.Fprintf(&csvBuilder, "A%d,Group_%d,%d,%.3f,%.1f\n", i, i, i*10, 0.900-float64(i)*0.03, 100.0-float64(i)*4.0)
	}
	csvPath := filepath.Join(dir, "cck8_day6_summary.csv")
	if err := os.WriteFile(csvPath, []byte(csvBuilder.String()), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	// Oversized (> 512 KB) and invalid UTF-8 CSV must degrade safely to attachment chips.
	bigCSVPath := filepath.Join(dir, "oversized.csv")
	bigData := make([]byte, maxMediaDelimitedFileBytes+128)
	for i := range bigData {
		bigData[i] = 'a'
	}
	if err := os.WriteFile(bigCSVPath, bigData, 0o644); err != nil {
		t.Fatalf("write oversized csv: %v", err)
	}
	badUTF8Path := filepath.Join(dir, "binary_bad.csv")
	if err := os.WriteFile(badUTF8Path, []byte{0xff, 0xfe, 0x00, 0x80}, 0o644); err != nil {
		t.Fatalf("write bad utf8 csv: %v", err)
	}

	arts := []MediaArtifact{
		{Path: csvPath, RelPath: "results/cck8_day6_summary.csv", Kind: "data"},
		{Path: bigCSVPath, RelPath: "results/oversized.csv", Kind: "data", SizeByte: int64(len(bigData))},
		{Path: badUTF8Path, RelPath: "results/binary_bad.csv", Kind: "data", SizeByte: 4},
	}

	tok := tokens.LightTokens()
	var opened []MediaArtifact
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(12)).Children(func() {
			RenderMediaStrip(tok, arts, func(a MediaArtifact) {
				opened = append(opened, a)
			})
		})
	}, 860, 760, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{
		"results/cck8_day6_summary.csv",
		"15 行",
		"复制给 Excel/Prism",
		"打开文件",
		"Well",
		"Viability_Pct",
		"Group_1",
		"Group_12",
		"已展示前 12 行（共 15 行）",
		"results/oversized.csv",
		"results/binary_bad.csv",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in RenderMediaStrip CSV preview output:\n%s", want, joined)
		}
	}
	// Row 15 should NOT be rendered in the 12-row inline preview, but MUST be in copied TSV!
	if strings.Contains(joined, "Group_15") {
		t.Errorf("expected inline preview to cap at 12 rows, but found Group_15")
	}

	// Click "复制给 Excel/Prism" -> copies ALL 15 rows from disk + morphs to 已复制 for 2s.
	if err := tt.Click("复制给 Excel/Prism"); err != nil {
		t.Fatalf("Click(复制给 Excel/Prism) failed: %v", err)
	}
	tt.Frame()
	clip := tt.Clipboard()
	clipLines := strings.Split(clip, "\n")
	if len(clipLines) != 16 {
		t.Fatalf("expected 16 TSV lines (1 header + 15 full rows), got %d:\n%s", len(clipLines), clip)
	}
	if clipLines[0] != "Well\tGroup\tDose_nM\tOD450\tViability_Pct" {
		t.Fatalf("BOM should be stripped from first TSV header, got %q", clipLines[0])
	}
	if !strings.HasPrefix(clipLines[15], "A15\tGroup_15\t150\t") {
		t.Fatalf("expected full 15th row in clipboard TSV, got %q", clipLines[15])
	}
	if !tt.HasText("已复制") {
		t.Fatalf("expected 复制给 Excel/Prism to morph to 已复制, got %v", tt.Texts())
	}
	tt.Advance(2100 * time.Millisecond)
	if !tt.HasText("复制给 Excel/Prism") || tt.HasText("已复制") {
		t.Fatalf("expected 复制给 Excel/Prism to restore after 2s, got %v", tt.Texts())
	}

	// Click "打开文件" -> invokes onOpen with exact CSV artifact.
	if err := tt.Click("打开文件"); err != nil {
		t.Fatalf("Click(打开文件) failed: %v", err)
	}
	tt.Frame()
	if len(opened) != 1 || opened[0].Path != csvPath {
		t.Fatalf("expected onOpen(%s), got %+v", csvPath, opened)
	}
}

func TestNarrow402pxWideTableHorizontalScrollAndFadeCue(t *testing.T) {
	tok := tokens.LightTokens()

	t.Run("wide_csv_scrolls_horizontally_on_402px_without_clipping_right_columns", func(t *testing.T) {
		rawCSV := "Well,Group,Dose_nM,OD450_R1,OD450_R2,OD450_R3,Mean_OD,SD_450\n" +
			"B2,Vehicle_Ctrl,0,0.892,0.905,0.884,0.894,0.011\n" +
			"B3,Drug_High,1000,0.214,0.228,0.219,0.220,0.007\n"
		tbl, err := ParseDelimitedTable(rawCSV, ',', 20)
		if err != nil {
			t.Fatalf("ParseDelimitedTable: %v", err)
		}

		scrollState := ui.NewScrollState()
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(tok.Canvas),
				s.Padding(float32(tok.Spacing12)),
			).Children(func() {
				renderDelimitedTable(tok, tbl, scrollState)
			})
		}, 402, 420, ui.TesterOptions{})
		defer tt.Close()
		tt.Frame()
		tt.Frame()

		maxX := scrollState.MaxX()
		if maxX <= 1 {
			t.Fatalf("expected wide 8-column CSV at 402px to overflow horizontally (MaxX > 1), got MaxX=%v", maxX)
		}

		// Right-most column header SD_450 must maintain legible width (never crushed to 0 or clipped away).
		beforeRect, ok := tt.Find("SD_450")
		if !ok {
			t.Fatalf("expected right-most column SD_450 in layout tree, texts=%v", tt.Texts())
		}
		if beforeRect.W < 30 {
			t.Fatalf("expected SD_450 to retain legible width, got W=%v", beforeRect.W)
		}

		// Scroll horizontally to the far right -> SD_450 moves completely inside the 402px viewport!
		scrollState.ScrollTo(maxX, 0)
		tt.Frame()
		tt.Frame()

		if scrollState.X() < maxX-2 {
			t.Fatalf("expected horizontal scroll to reach end (%v), got X=%v", maxX, scrollState.X())
		}
		afterRect, ok := tt.Find("SD_450")
		if !ok {
			t.Fatal("SD_450 missing after horizontal scroll")
		}
		if afterRect.X < 0 || afterRect.X+afterRect.W > 402 {
			t.Fatalf("after scrolling to end on 402px viewport, SD_450 rect %+v must be fully visible inside [0, 402]", afterRect)
		}
	})

	t.Run("krt_table_stays_legible_and_scrollable_on_402px", func(t *testing.T) {
		krtMD := "```asterlab\n" +
			"kind: krt_table\n" +
			"title: 关键资源核查\n" +
			"rows:\n" +
			"  - category: antibody\n" +
			"    name: Anti-Ki67 Rabbit Monoclonal\n" +
			"    vendor: Abcam\n" +
			"    catalog_no: ab15580\n" +
			"    rrid: RRID:AB_443209\n" +
			"```\n"
		mdOpts := Apply(&markdown.Options{}, Config{Tokens: tok})
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(tok.Canvas),
				s.Padding(float32(tok.Spacing12)),
			).Children(func() {
				markdown.Stream(ui.NewSignal(krtMD), ui.NewSignal(true), mdOpts)
			})
		}, 402, 480, ui.TesterOptions{})
		defer tt.Close()
		tt.Advance(200 * time.Millisecond)

		for _, col := range []string{"类别", "名称", "厂商与货号", "RRID", "Anti-Ki67 Rabbit Monoclonal", "RRID:AB_443209"} {
			r, ok := tt.Find(col)
			if !ok {
				t.Fatalf("missing KRT column/cell %q at 402px, texts=%v", col, tt.Texts())
			}
			if r.W <= 0 || r.H <= 0 {
				t.Errorf("KRT cell %q collapsed to empty rect %+v", col, r)
			}
		}
		// Name and Vendor columns must NOT be crushed to < 80px on 402px mobile!
		if nameR, ok := tt.Find("Anti-Ki67 Rabbit Monoclonal"); ok && nameR.W < 80 {
			t.Errorf("KRT name column was crushed to W=%v on 402px mobile (want >= 80)", nameR.W)
		}
	})

	t.Run("apply_calm_table_markdown_opts_and_402px_gfm_table", func(t *testing.T) {
		// Preserves caller non-zero theme fields while filling calm defaults.
		custom := &markdown.Options{
			Theme: &markdown.Theme{TableMaxColumn: 20},
		}
		got := ApplyCalmTableMarkdownOpts(custom, tok)
		if got.Theme.TableMaxColumn != 20 {
			t.Fatalf("expected caller TableMaxColumn=20 preserved, got %v", got.Theme.TableMaxColumn)
		}
		if !got.Theme.TableBorder.IsSet() || !got.Theme.TableHeader.IsSet() || !got.Theme.TableStripe.IsSet() {
			t.Fatalf("expected calm table colors set, got %+v", got.Theme)
		}

		// Nil options creates clean default with bounded mobile TableMaxColumn (16em).
		fresh := ApplyCalmTableMarkdownOpts(nil, tok)
		if fresh.Theme == nil || fresh.Theme.TableMaxColumn != 16 {
			t.Fatalf("expected default TableMaxColumn=16, got %+v", fresh.Theme)
		}

		gfmTable := "| Group | Dose (nM) | Replicates | Mean OD450 | SD | IC50_Est | Status |\n" +
			"| :--- | :---: | :---: | :---: | :---: | :---: | ---: |\n" +
			"| Control | 0 | 3 | 0.912 | 0.015 | — | Pass |\n" +
			"| Drug A | 100 | 3 | 0.431 | 0.021 | 84.2 nM | Pass |\n"

		tt := ui.NewTesterWith(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(tok.Canvas),
				s.Padding(float32(tok.Spacing12)),
			).Children(func() {
				markdown.Stream(ui.NewSignal(gfmTable), ui.NewSignal(true), fresh)
			})
		}, 402, 420, ui.TesterOptions{})
		defer tt.Close()
		tt.Advance(200 * time.Millisecond)

		for _, want := range []string{"Group", "Control", "IC50_Est", "84.2 nM", "Status", "Pass"} {
			if !tt.HasText(want) {
				t.Errorf("GFM Markdown table at 402px missing %q; texts=%v", want, tt.Texts())
			}
		}
	})
}

func TestRuneSafeChineseTruncation(t *testing.T) {
	// Test every Chinese string length from 1 to 120 runes (3 to 360 UTF-8 bytes)
	// specifically crossing the old broken 77-byte / 80-byte boundary (~26-27 runes).
	for n := 1; n <= 120; n++ {
		zh := strings.Repeat("实", n)
		got := formatCompactValue(zh)
		if !utf8.ValidString(got) {
			t.Fatalf("formatCompactValue produced invalid UTF-8 for %d Chinese runes: %q", n, got)
		}
		if n <= 80 && got != zh {
			t.Fatalf("formatCompactValue unexpectedly truncated %d-rune Chinese string (<= 80 runes): got %d runes", n, utf8.RuneCountInString(got))
		}
		if n > 80 {
			if !strings.HasSuffix(got, "…") {
				t.Fatalf("expected ellipsis suffix for %d-rune Chinese string, got %q", n, got)
			}
			if rc := utf8.RuneCountInString(got); rc != 78 {
				t.Fatalf("expected 78 runes (77 + ellipsis) for %d-rune input, got %d", n, rc)
			}
		}
	}

	// Mixed Chinese + ASCII + emoji truncation via truncateRunes.
	mixed := "实验步骤：BSA干粉称量🧪定容至44mL并混匀检查无沉淀后4°C保存"
	for maxR := 0; maxR <= utf8.RuneCountInString(mixed)+2; maxR++ {
		out := truncateRunes(mixed, maxR)
		if !utf8.ValidString(out) {
			t.Fatalf("truncateRunes(mixed, %d) produced invalid UTF-8: %q", maxR, out)
		}
		if maxR == 0 && out != "" {
			t.Fatalf("truncateRunes(mixed, 0) = %q, want empty", out)
		}
	}
}
