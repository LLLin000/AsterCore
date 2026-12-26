package asterdoc

import (
	"strings"
	"testing"
)

func TestPureMarkdownAsterMLTitleAndBodyPreservation(t *testing.T) {
	t.Run("bare_markdown_h1_without_frontmatter_or_asterlab", func(t *testing.T) {
		src := "# 2026-01-12 GelMA 抗菌水凝胶开题初筛与陈师兄经验记录\n\n" +
			"先试试 **GelMA (DS 60%) + 单宁酸 (TA)** 看看能不能共交联。\n\n" +
			"## 陈师兄避坑细节\n" +
			"- GelMA 37℃ 避光水浴慢慢溶，绝对不要剧烈涡旋。\n" +
			"- LAP 避光现配，405 nm 照 25 s。\n\n" +
			"| 组别 | 有效 n | Day 14 闭合率 (%) |\n" +
			"|---|---:|---:|\n" +
			"| PBS 对照 | 4 | 64.7 ± 2.7 |\n" +
			"| GPV 协同组 | 5 | 97.6 ± 0.8 |\n"

		wantTitle := "2026-01-12 GelMA 抗菌水凝胶开题初筛与陈师兄经验记录"

		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse bare Markdown failed: %v", err)
		}
		if doc.Title != wantTitle {
			t.Fatalf("Parse doc.Title = %q, want %q", doc.Title, wantTitle)
		}
		if doc.DisplayTitle() != wantTitle {
			t.Fatalf("DisplayTitle() = %q, want %q", doc.DisplayTitle(), wantTitle)
		}
		if ExtractTitle(src) != wantTitle {
			t.Fatalf("ExtractTitle() = %q, want %q", ExtractTitle(src), wantTitle)
		}
		if doc.HasFrontmatter {
			t.Fatal("expected HasFrontmatter=false for bare Markdown")
		}
		if len(doc.Modules) != 0 {
			t.Fatalf("expected 0 modules, got %d", len(doc.Modules))
		}

		rDoc, rErrs := ParseResilient(src)
		if len(rErrs) != 0 {
			t.Fatalf("ParseResilient returned unexpected errors: %+v", rErrs)
		}
		if rDoc.Title != wantTitle {
			t.Fatalf("ParseResilient doc.Title = %q, want %q", rDoc.Title, wantTitle)
		}

		body := MarkdownBody(src)
		for _, wantSub := range []string{"## 陈师兄避坑细节", "405 nm 照 25 s", "| GPV 协同组 | 5 | 97.6 ± 0.8 |"} {
			if !strings.Contains(body, wantSub) {
				t.Fatalf("MarkdownBody lost %q", wantSub)
			}
		}

		segs := SplitDocumentSegments(src, doc)
		if len(segs) != 1 || segs[0].Kind != SegmentProse || segs[0].Text != src {
			t.Fatalf("expected single lossless SegmentProse preserving full Markdown, got %+v", segs)
		}

		meta := InspectExperiment(src, nil)
		if meta.Title != wantTitle {
			t.Fatalf("InspectExperiment Title = %q, want %q", meta.Title, wantTitle)
		}
	})

	t.Run("frontmatter_asterml_2_1_without_asterlab_blocks", func(t *testing.T) {
		src := "---\n" +
			"asterml: \"2.1\"\n" +
			"title: Q3小鼠MRSA创面实验 Day 14取材与4% PFA固定\n" +
			"date: 2026-08-03\n" +
			"stage: planned\n" +
			"---\n\n" +
			"# Q3小鼠MRSA创面实验 Day 14取材与4% PFA固定\n\n" +
			"- 领域：vivarium\n" +
			"- 类型：checkpoint\n\n" +
			"Day 14 harvest and 4% PFA fixation for C-101..C-104.\n"

		wantTitle := "Q3小鼠MRSA创面实验 Day 14取材与4% PFA固定"

		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse frontmatter-only Markdown failed: %v", err)
		}
		if !doc.HasFrontmatter {
			t.Fatal("expected HasFrontmatter=true")
		}
		if doc.Title != wantTitle {
			t.Fatalf("doc.Title = %q, want %q", doc.Title, wantTitle)
		}
		if doc.Frontmatter.ScheduledDate != "2026-08-03" {
			t.Fatalf("Frontmatter.ScheduledDate = %q, want 2026-08-03", doc.Frontmatter.ScheduledDate)
		}

		body := MarkdownBody(src)
		if strings.Contains(body, "asterml: \"2.1\"") {
			t.Fatalf("MarkdownBody should strip frontmatter, got: %q", body)
		}
		if !strings.Contains(body, "Day 14 harvest and 4% PFA fixation") {
			t.Fatalf("MarkdownBody lost paragraph body: %q", body)
		}

		segs := SplitDocumentSegments(src, doc)
		_, fmEnd, _ := ScanFrontmatter(src)
		var rebuilt strings.Builder
		rebuilt.WriteString(src[:fmEnd])
		for _, s := range segs {
			rebuilt.WriteString(s.Text)
		}
		if rebuilt.String() != src {
			t.Fatalf("SplitDocumentSegments not byte-for-byte lossless")
		}

		meta := InspectExperiment(src, nil)
		if meta.Title != wantTitle || meta.ScheduledDate != "2026-08-03" {
			t.Fatalf("InspectExperiment = %+v, want title=%q date=2026-08-03", meta, wantTitle)
		}
	})

	t.Run("skips_hash_comments_inside_code_fences_and_falls_back_from_titleless_frontmatter", func(t *testing.T) {
		src := "---\n" +
			"asterml: \"2.1\"\n" +
			"id: exp-no-fm-title\n" +
			"---\n\n" +
			"```python\n" +
			"# not a markdown heading\n" +
			"print(1)\n" +
			"```\n\n" +
			"# Real Experiment Title <!-- aster:section -->\n\n" +
			"Body paragraph.\n"

		doc, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse failed: %v", err)
		}
		if doc.Title != "Real Experiment Title" {
			t.Fatalf("doc.Title = %q, want %q", doc.Title, "Real Experiment Title")
		}
	})
}

func TestParseResilientChatCardHarmony(t *testing.T) {
	shorthandDoc := "# 2026-04-08 GPV 复合水凝胶抗 MRSA 成熟生物膜实验方案\n\n" +
		"```asterlab\n" +
		"kind: protocol_brief\n" +
		"title: GPV 复合水凝胶实验设计摘要\n" +
		"objective: 评估 GPV 对 48 h MRSA 生物膜的清除作用\n" +
		"```\n\n" +
		"## 配液\n\n" +
		"```asterlab\n" +
		"kind: mass_volume\n" +
		"title: 8% GelMA 配制示例 (2 mL)\n" +
		"solute: GelMA 冻干粉\n" +
		"solvent: PBS\n" +
		"target_pct: 8\n" +
		"final_volume: 2\n" +
		"volume_unit: mL\n" +
		"mass_needed: 0.16\n" +
		"mass_unit: g\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: ratio_dilution\n" +
		"title: 万古霉素工作液稀释\n" +
		"stock_conc: 1000\n" +
		"target_conc: 16\n" +
		"final_volume: 2\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: plate_layout\n" +
		"title: 96孔板布局\n" +
		"format: 96\n" +
		"mode: edge_pbs_moat\n" +
		"replicates: 3\n" +
		"groups:\n" +
		"  - PBS 对照\n" +
		"  - GPV 协同组\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: schedule_calendar\n" +
		"title: GPV 实验时间轴\n" +
		"anchor_date: 2026-04-08\n" +
		"events:\n" +
		"  - day_offset: 0\n" +
		"    title: 接种 48h MRSA 生物膜\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: timer_plan\n" +
		"title: 405 nm 光交联与孵育计时\n" +
		"segments:\n" +
		"  - label: 光交联\n" +
		"    duration_sec: 25\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: vivarium\n" +
		"title: Q3 C57BL/6J 笼位总览\n" +
		"cages:\n" +
		"  - code: C-101\n" +
		"    count: 4\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: krt_table\n" +
		"title: 关键资源表\n" +
		"rows:\n" +
		"  - category: reagent\n" +
		"    name: GelMA\n" +
		"    vendor: EFL\n" +
		"```\n\n" +
		"```asterlab\n" +
		"kind: antibody\n" +
		"title: Anti-CD31\n" +
		"vendor: Abcam\n" +
		"catalog_no: ab28364\n" +
		"```\n"

	// Strict Parse must STILL reject missing id / schema / unsupported card kinds.
	if _, err := Parse(shorthandDoc); err == nil {
		t.Fatal("expected strict Parse to reject chat-card shorthand without id/schema")
	}

	// ParseResilient must accept ALL 9 chat-card blocks gracefully with 0 errors and deterministic IDs.
	doc1, errs1 := ParseResilient(shorthandDoc)
	if len(errs1) != 0 {
		t.Fatalf("ParseResilient returned unexpected errors for chat-card blocks: %+v", errs1)
	}
	if doc1.Title != "2026-04-08 GPV 复合水凝胶抗 MRSA 成熟生物膜实验方案" {
		t.Fatalf("unexpected doc.Title: %q", doc1.Title)
	}
	if len(doc1.Modules) != 9 {
		t.Fatalf("expected 9 parsed card modules, got %d", len(doc1.Modules))
	}
	doc2, errs2 := ParseResilient(shorthandDoc)
	if len(errs2) != 0 || len(doc2.Modules) != 9 {
		t.Fatalf("second ParseResilient failed: errs=%+v len=%d", errs2, len(doc2.Modules))
	}
	for i, m := range doc1.Modules {
		if !m.CardPreview {
			t.Fatalf("module[%d] (%s) expected CardPreview=true", i, m.Kind)
		}
		if m.ID == "" || m.ID != doc2.Modules[i].ID {
			t.Fatalf("module[%d] expected deterministic non-empty ID, got %q vs %q", i, m.ID, doc2.Modules[i].ID)
		}
		if m.Schema != 1 {
			t.Fatalf("module[%d] expected Schema=1, got %d", i, m.Schema)
		}
	}

	// Lossless segmentation with nil doc must also work via ParseResilient.
	segs := SplitDocumentSegments(shorthandDoc, nil)
	var rebuilt strings.Builder
	modSegs := 0
	for _, s := range segs {
		rebuilt.WriteString(s.Text)
		if s.Kind == SegmentModule {
			modSegs++
		}
	}
	if rebuilt.String() != shorthandDoc {
		t.Fatal("SplitDocumentSegments not byte-for-byte lossless with chat-card modules")
	}
	if modSegs != 9 {
		t.Fatalf("expected 9 SegmentModule entries, got %d", modSegs)
	}

	// SciGraph & budget summary must execute cleanly without panicking.
	g := BuildSciGraph(doc1)
	if g == nil {
		t.Fatal("expected non-nil SciGraph")
	}
	_ = ComputeBudgetSummary(doc1)

	// Explicit id + schema on chat-card blocks (Zhou Chen Q2 scenario) must preserve IDs with 0 errors.
	withHeaders := "# GPV Q2\n\n```asterlab\nid: gpv-brief-01\nschema: 1\nkind: protocol_brief\ntitle: GPV 摘要\n```\n"
	if _, err := Parse(withHeaders); err == nil {
		t.Fatal("expected strict Parse to still reject unsupported protocol_brief@1")
	}
	rDoc, rErrs := ParseResilient(withHeaders)
	if len(rErrs) != 0 || len(rDoc.Modules) != 1 || rDoc.Modules[0].ID != "gpv-brief-01" || !rDoc.Modules[0].CardPreview {
		t.Fatalf("expected explicit-id protocol_brief to parse cleanly in ParseResilient, got mods=%+v errs=%+v", rDoc.Modules, rErrs)
	}

	// Malformed YAML and bogus unknown non-card kinds must STILL produce BlockParseErrors without aborting valid blocks.
	mixedBad := "# Mixed\n\n" +
		"```asterlab\nkind: protocol_brief\ntitle: 正常简报\n```\n\n" +
		"```asterlab\nkind: totally_bogus_typo\nid: b1\nschema: 1\n```\n\n" +
		"```asterlab\nkind: mass_volume\nbroken: [unclosed\n```\n"
	mDoc, mErrs := ParseResilient(mixedBad)
	if len(mDoc.Modules) != 1 || mDoc.Modules[0].Kind != "protocol_brief" {
		t.Fatalf("expected 1 surviving card module, got %+v", mDoc.Modules)
	}
	if len(mErrs) != 2 {
		t.Fatalf("expected 2 BlockParseErrors (bogus kind + broken YAML), got %d: %+v", len(mErrs), mErrs)
	}
}
