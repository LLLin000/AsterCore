package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractWikiLinksWithSingleBracketsAndDots(t *testing.T) {
	src := strings.Join([]string{
		"关联配方 [[GelMA+10% (Batch #2) [final] & pH7.4]]",
		"带别名与锚点 [[file [v2]#Section [A]|Alias [1]]]",
		"末尾带中括号 [[note [final]]]",
		"同一行两个链接 [[Buffer pH7.2]] 与 [[Buffer pH7.4 [v1]]]",
	}, "\n")

	links := ExtractWikiLinks(src)
	want := []string{
		"GelMA+10% (Batch #2) [final] & pH7.4",
		"file [v2]",
		"note [final]",
		"Buffer pH7.2",
		"Buffer pH7.4 [v1]",
	}
	if len(links) != len(want) {
		t.Fatalf("expected %d links, got %d: %#v", len(want), len(links), links)
	}
	for i := range want {
		if links[i] != want[i] {
			t.Errorf("link[%d] = %q, want %q", i, links[i], want[i])
		}
	}
}

func TestRewriteWikiLinksPreservesBracketsAndDecimalNames(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}
	oldName := "GelMA+10% (Batch #2) [final] & pH7.4.md"
	newName := "GelMA+10% (Batch #3) [final] & pH7.2.md"
	if err := os.WriteFile(filepath.Join(root, oldName), []byte("---\ntitle: GelMA\n---\n\nbody\n"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	refPath := filepath.Join(root, "ref.md")
	refSrc := "---\ntitle: Ref\n---\n\nSee [[GelMA+10% (Batch #2) [final] & pH7.4]] and [[GelMA+10% (Batch #2) [final] & pH7.4#Prep|Alias [1]]].\n"
	if err := os.WriteFile(refPath, []byte(refSrc), 0o644); err != nil {
		t.Fatalf("write ref: %v", err)
	}
	if err := os.Rename(filepath.Join(root, oldName), filepath.Join(root, newName)); err != nil {
		t.Fatalf("rename: %v", err)
	}

	updated, err := v.RewriteWikiAndRepeatLinks(oldName, newName)
	if err != nil {
		t.Fatalf("RewriteWikiAndRepeatLinks: %v", err)
	}
	if updated != 1 {
		t.Fatalf("expected 1 updated file, got %d", updated)
	}
	gotBytes, err := os.ReadFile(refPath)
	if err != nil {
		t.Fatalf("read ref: %v", err)
	}
	got := string(gotBytes)
	want1 := "[[GelMA+10% (Batch #3) [final] & pH7.2]]"
	want2 := "[[GelMA+10% (Batch #3) [final] & pH7.2#Prep|Alias [1]]]"
	if !strings.Contains(got, want1) || !strings.Contains(got, want2) {
		t.Fatalf("rewritten ref mismatch:\n%s", got)
	}
}
