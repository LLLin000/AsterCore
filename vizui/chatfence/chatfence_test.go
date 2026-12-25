package chatfence

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterUI/tokens"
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
		{"doi://10.1038/s41586-024-00001-1", "doi://10.1038/s41586-024-00001-1", true},
		{"pantry://pbs-10x", "pantry://pbs-10x", true},
		{"exp/cck8.asterml:L42", "vault://exp/cck8.asterml#L42", true},
		{"plate.csv", "vault://plate.csv", true},
		{"plain text with spaces", "", false},
	}
	for _, tc := range cases {
		got, ok := ResolveScientificCodeLink(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ResolveScientificCodeLink(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestApplyRegistersAllFenceHandlers(t *testing.T) {
	opts := Apply(&markdown.Options{}, Config{Tokens: tokens.LightTokens()})
	for _, lang := range []string{"asterlab", "asterml", "svg", "diff", "csv", "tsv"} {
		if opts.Code[lang] == nil {
			t.Errorf("missing registered fence handler for %q", lang)
		}
	}
	if opts.CodeLink == nil {
		t.Error("expected CodeLink hook registered")
	}
}
