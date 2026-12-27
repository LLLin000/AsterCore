package vault

import (
	"os"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
)

func TestIsNoteFileName(t *testing.T) {
	yes := []string{"note.md", "NOTE.MD", "protocol.Md", "exp.asterml", "EXP.ASTERML", "sub/dir/test.md"}
	for _, name := range yes {
		if !IsNoteFileName(name) {
			t.Fatalf("expected IsNoteFileName(%q) == true", name)
		}
	}
	no := []string{"", "readme.txt", "image.png", "data.csv", "note.mdx", "foo.asterml.bak", ".md.tmp"}
	for _, name := range no {
		if IsNoteFileName(name) {
			t.Fatalf("expected IsNoteFileName(%q) == false", name)
		}
	}
}

func TestVaultSupportsMDAndAsterMLIdentically(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateFolder("", "GPV"); err != nil {
		t.Fatal(err)
	}

	mdContent := `---
title: GPV 小鼠创面记录
date: 2026-08-01
start_time: "09:00"
duration: 14d
---

# GPV 小鼠创面记录

参考 [[基线方案]] 与 [[GPV/旧实验]]。

<step id="s1" day="0" at="09:00" duration="30m" mode="hands_on">
### 造模与给药
- [ ] 完成造模
</step>

<step id="s2" duration="2h" mode="wait">
### 术后观察
</step>
`
	baseContent := "---\ntitle: 基线方案\ndate: 2026-07-20\n---\n\n# 基线方案\n\n纯白纸笔记。\n"
	legacyContent := "---\nasterml: \"2.1\"\ntitle: 旧实验\nscheduled_date: \"2026-07-25\"\n---\n\n# 旧实验\n\n链接到 [[GPV 小鼠创面记录]]。\n"

	if err := asterdoc.WriteFileAtomic(v.AbsPath("GPV/创面记录.md"), []byte(mdContent)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.WriteFileAtomic(v.AbsPath("基线方案.md"), []byte(baseContent)); err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.WriteFileAtomic(v.AbsPath("GPV/旧实验.asterml"), []byte(legacyContent)); err != nil {
		t.Fatal(err)
	}
	// Non-note file should be ignored by ScanTree
	if err := os.WriteFile(v.AbsPath("GPV/raw.csv"), []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, files, err := v.ScanTree()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("expected 3 note files (.md + .asterml), got %d: %+v", len(files), files)
	}

	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		t.Fatal(err)
	}

	mdDoc, ok := idx.DocByRelPath("GPV/创面记录.md")
	if !ok {
		t.Fatalf("expected GPV/创面记录.md in VaultIndex")
	}
	if mdDoc.Title != "GPV 小鼠创面记录" || mdDoc.Date != "2026-08-01" || mdDoc.StartTime != "09:00" ||
		mdDoc.Duration != "14d" || mdDoc.EndDate != "2026-08-15" || mdDoc.SpanDays != 15 {
		t.Fatalf("unexpected indexed .md metadata: %+v", mdDoc)
	}
	if len(mdDoc.StepSummaries) != 2 || mdDoc.HandsOnMin != 30 || mdDoc.TotalSpanMin != 150 {
		t.Fatalf("unexpected indexed .md steps/budget: steps=%d handsOn=%d span=%d",
			len(mdDoc.StepSummaries), mdDoc.HandsOnMin, mdDoc.TotalSpanMin)
	}

	// Cross-extension backlinks: .md -> .md AND .asterml -> .md
	blBase := idx.BacklinksFor("基线方案.md")
	if len(blBase) != 1 || blBase[0].SourceRel != "GPV/创面记录.md" {
		t.Fatalf("expected backlink from .md to 基线方案.md, got %+v", blBase)
	}
	blMD := idx.BacklinksFor("GPV/创面记录.md")
	if len(blMD) != 1 || blMD[0].SourceRel != "GPV/旧实验.asterml" {
		t.Fatalf("expected backlink from .asterml to .md, got %+v", blMD)
	}

	// Full-text search hits .md files
	hits := idx.SearchFullText("完成造模", 10)
	if len(hits) != 1 || hits[0].RelPath != "GPV/创面记录.md" {
		t.Fatalf("expected SearchFullText hit on .md file, got %+v", hits)
	}

	// Duplicate .md preserves .md extension
	dup, err := v.DuplicateFile("GPV/创面记录.md", "2026-08-20")
	if err != nil {
		t.Fatalf("DuplicateFile(.md) failed: %v", err)
	}
	if !strings.HasSuffix(dup.RelPath, ".md") {
		t.Fatalf("DuplicateFile(.md) should preserve .md extension, got %q", dup.RelPath)
	}

	// Rename .md preserves .md extension and rewrites wikilinks across vault!
	renamed, err := v.Rename("基线方案.md", "新基线方案")
	if err != nil {
		t.Fatalf("Rename(.md) failed: %v", err)
	}
	if renamed != "新基线方案.md" {
		t.Fatalf("expected renamed path 新基线方案.md, got %q", renamed)
	}
	updatedMD, err := os.ReadFile(v.AbsPath("GPV/创面记录.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updatedMD), "[[新基线方案]]") {
		t.Fatalf("expected wikilink rewritten in .md file, got:\n%s", string(updatedMD))
	}
}

func TestVaultDefaultsToMDInterpolatesTemplateVarsAndModernAgentGuide(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// 1. CreateExperiment defaults to `.md` and interpolates {{title}} / {{date}} / {{time}}.
	tpl := "---\ntitle: {{title}}\nstage: planned\n---\n\n# {{title}}\n\n记录时间：{{date}} {{time}}\n"
	mdExp, err := v.CreateExperiment("水凝胶", "成胶动力学", "2026-12-27", tpl)
	if err != nil {
		t.Fatalf("CreateExperiment default .md: %v", err)
	}
	if !strings.HasSuffix(mdExp.RelPath, ".md") {
		t.Fatalf("expected default .md extension, got %q", mdExp.RelPath)
	}
	mdRaw, err := os.ReadFile(mdExp.AbsPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"{{title}}", "{{date}}", "{{time}}"} {
		if strings.Contains(string(mdRaw), forbidden) {
			t.Fatalf("raw template placeholder %q leaked into %s:\n%s", forbidden, mdExp.RelPath, string(mdRaw))
		}
	}
	if !strings.Contains(string(mdRaw), "# 成胶动力学") || !strings.Contains(string(mdRaw), "2026-12-27") {
		t.Fatalf("expected interpolated title and date in %s:\n%s", mdExp.RelPath, string(mdRaw))
	}

	// 2. Explicit `.asterml` title preserves `.asterml` backward compatibility.
	legacyExp, err := v.CreateExperiment("水凝胶", "历史方案.asterml", "2026-12-27", tpl)
	if err != nil {
		t.Fatalf("CreateExperiment explicit .asterml: %v", err)
	}
	if !strings.HasSuffix(legacyExp.RelPath, ".asterml") {
		t.Fatalf("expected explicit .asterml preserved, got %q", legacyExp.RelPath)
	}

	// 3. SeedTemplates defaults extensionless seed names to `.md`.
	if err := v.SeedTemplates(map[string]string{
		"标准模板": "---\ntitle: 标准模板\nstage: planned\n---\n\n# 标准模板\n",
	}); err != nil {
		t.Fatalf("SeedTemplates: %v", err)
	}
	if _, err := os.Stat(v.AbsPath("templates/标准模板.md")); err != nil {
		t.Fatalf("expected templates/标准模板.md seeded, err=%v", err)
	}

	// 4. Modernized AGENTS.md teaches pure .md + <step> + date/start_time/duration + GFM tables,
	//    with zero obsolete #@ or "暂不支持 Markdown 管道表" statements.
	if err := v.SeedAgentGuide(); err != nil {
		t.Fatalf("SeedAgentGuide: %v", err)
	}
	guideBytes, err := os.ReadFile(v.AbsPath(AgentGuideFileName))
	if err != nil {
		t.Fatal(err)
	}
	guide := string(guideBytes)
	for _, want := range []string{".md", "<step", "start_time", "duration", "GFM 管道表", "asterdoc.validate", "unit"} {
		if !strings.Contains(guide, want) {
			t.Errorf("AGENTS.md missing expected guidance %q", want)
		}
	}
	for _, obsolete := range []string{"#@", "##@", "暂不支持 Markdown 管道表"} {
		if strings.Contains(guide, obsolete) {
			t.Errorf("AGENTS.md still contains obsolete guidance %q", obsolete)
		}
	}
}

