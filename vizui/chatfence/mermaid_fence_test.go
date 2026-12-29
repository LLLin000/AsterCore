package chatfence

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/mermaid"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestMermaidFence_RenderNarrowDrawerAndWideThemes(t *testing.T) {
	md := "```mermaid\n" +
		"flowchart LR\n" +
		"  A([细胞消化]) --> B[血球计数]\n" +
		"  B --> C{活力 > 90%?}\n" +
		"  C -->|是| D[(96孔板接种)]\n" +
		"  C -->|否| E[重新复苏]\n" +
		"```\n"

	outDir := "/tmp/mermaidview_verify"
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	cases := []struct {
		name  string
		w, h  float32
		tok   tokens.Tokens
		want  []string
		save  string
	}{
		{
			name: "drawer_360_light",
			w:    360, h: 640,
			tok:  tokens.TokensFor(tokens.PresetPaper, false, false),
			want: []string{"流程图", "锁定横向", "源码", "插入笔记", "更多操作"},
			save: "chatfence_drawer360_light_2x.png",
		},
		{
			name: "drawer_360_dark",
			w:    360, h: 640,
			tok:  tokens.TokensFor(tokens.PresetPaper, true, false),
			want: []string{"流程图", "锁定横向", "源码", "插入笔记", "更多操作"},
			save: "chatfence_drawer360_dark_2x.png",
		},
		{
			name: "wide_760_warm",
			w:    760, h: 480,
			tok:  tokens.TokensFor(tokens.PresetWarm, false, false),
			want: []string{"流程图", "SVG", "PNG", "插入笔记", "源码"},
			save: "chatfence_wide760_warm_2x.png",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var inserted string
			var toasts []string
			tmpDir := t.TempDir()
			opts := Apply(nil, Config{
				Tokens:             tc.tok,
				MermaidShowDotGrid: true,
				MermaidAssetsDir:   tmpDir,
				OnInsertMermaid:    func(fenced string) { inserted = fenced },
				OnToast:            func(msg string) { toasts = append(toasts, msg) },
			})
			tt := ui.NewTesterWith(func() {
				markdown.Stream(ui.NewSignal(md), ui.NewSignal(true), opts)
			}, tc.w, tc.h, ui.TesterOptions{})
			tt.SetScale(2)
			tt.Frame()
			tt.Frame() // allow root.Size() watch to settle AutoDirection flip

			texts := strings.Join(tt.Texts(), "\n")
			for _, w := range tc.want {
				if !strings.Contains(texts, w) {
					t.Fatalf("%s missing %q in:\n%s", tc.name, w, texts)
				}
			}

			// Verify strictly single-line header on 360px narrow drawers.
			if tc.w <= 420 {
				titleR, ok1 := tt.Find("流程图")
				moreR, ok2 := tt.Find("更多操作")
				lockR, ok3 := tt.Find("锁定横向")
				if !ok1 || !ok2 || !ok3 {
					t.Fatalf("%s missing header rects (ok=%v,%v,%v)", tc.name, ok1, ok2, ok3)
				}
				ty := titleR.Y + titleR.H*0.5
				for name, r := range map[string]ui.Rect{"更多操作": moreR, "锁定横向": lockR} {
					dy := (r.Y + r.H*0.5) - ty
					if dy < -4 || dy > 4 {
						t.Fatalf("%s header wrapped: %s centerY=%.1f != title centerY=%.1f", tc.name, name, r.Y+r.H*0.5, ty)
					}
					if r.X+r.W > tc.w+1 {
						t.Fatalf("%s header overflowed viewport width %.0f: %s rect=%+v", tc.name, tc.w, name, r)
					}
				}
			}

			if tc.save != "" {
				img := tt.Image()
				if img == nil || img.Bounds().Dx() == 0 {
					t.Fatalf("%s rendered empty image", tc.name)
				}
				var buf bytes.Buffer
				if err := png.Encode(&buf, img); err != nil {
					t.Fatalf("encode %s: %v", tc.save, err)
				}
				if err := os.WriteFile(filepath.Join(outDir, tc.save), buf.Bytes(), 0o644); err != nil {
					t.Fatalf("write %s: %v", tc.save, err)
				}
			}

			// Test interactive actions on narrow drawer (including folded ⋯ menu exports).
			if tc.name == "drawer_360_light" {
				// 1. Toggle Lock Horizontal -> button becomes 自动适配
				if err := tt.Click("锁定横向"); err != nil {
					t.Fatalf("click 锁定横向: %v", err)
				}
				tt.Frame()
				if !tt.HasText("自动适配") {
					t.Fatalf("expected 自动适配 after locking horizontal, got %v", tt.Texts())
				}

				// 2. Copy SVG via ⋯ menu
				if err := tt.Click("更多操作"); err != nil {
					t.Fatalf("click 更多操作: %v", err)
				}
				tt.Frame()
				if err := tt.Click("复制 SVG"); err != nil {
					t.Fatalf("click 复制 SVG: %v (texts=%v menu=%v)", err, tt.Texts(), tt.Menu())
				}
				tt.Frame()
				if got := tt.Clipboard(); !strings.Contains(got, "<svg") {
					t.Fatalf("expected SVG in clipboard, got %q", got)
				}

				// 3. Copy PNG via ⋯ menu
				if err := tt.Click("更多操作"); err != nil {
					t.Fatalf("click 更多操作 for PNG: %v", err)
				}
				tt.Frame()
				if err := tt.Click("复制 PNG"); err != nil {
					t.Fatalf("click 复制 PNG: %v (texts=%v menu=%v)", err, tt.Texts(), tt.Menu())
				}
				tt.Frame()
				b, err := tt.ClipboardData().Read(transfer.PNG)
				if err != nil || len(b) == 0 {
					t.Fatalf("expected transfer.PNG bytes, err=%v len=%d", err, len(b))
				}

				// 4. Insert into note
				if err := tt.Click("插入笔记"); err != nil {
					t.Fatalf("click 插入笔记: %v", err)
				}
				tt.Frame()
				if !strings.HasPrefix(inserted, "```mermaid\n") || !tt.HasText("已插入") {
					t.Fatalf("expected mermaid fence inserted and button morphed to 已插入, got inserted=%q", inserted)
				}

				// 5. Toggle source -> preview
				if err := tt.Click("源码"); err != nil {
					t.Fatalf("click 源码: %v", err)
				}
				tt.Frame()
				if !tt.HasText("预览") {
					t.Fatalf("expected 预览 after toggling source, got %v", tt.Texts())
				}
			}
			_ = toasts
		})
	}
}

func TestMermaidFence_DiagnosticAndStreamingSafe(t *testing.T) {
	tok := tokens.LightTokens()
	var expandCalled bool
	opts := Apply(nil, Config{
		Tokens: tok,
		OnExpandMermaid: func(sg *mermaid.SceneGraph, pal mermaid.Palette, source string) {
			expandCalled = sg != nil && pal.Name != "" && source != ""
		},
	})

	// 1. Open streaming fence must remain calm code block (no panic, no premature SVG card).
	openMD := "```mermaid\nflowchart LR\n  A --> B\n"
	ttOpen := ui.NewTesterWith(func() {
		markdown.Stream(ui.NewSignal(openMD), ui.NewSignal(false), opts)
	}, 480, 320, ui.TesterOptions{})
	ttOpen.Frame()
	if ttOpen.HasText("锁定横向") || ttOpen.HasText("SVG") {
		t.Fatalf("open streaming mermaid fence should remain calm code block, got %v", ttOpen.Texts())
	}

	// 2. Closed invalid syntax shows friendly Chinese diagnostic, never blank/panic.
	badMD := "```mermaid\nnot-a-valid-mermaid-diagram\n  foo -> bar\n```\n"
	ttBad := ui.NewTesterWith(func() {
		markdown.Stream(ui.NewSignal(badMD), ui.NewSignal(true), opts)
	}, 480, 320, ui.TesterOptions{})
	ttBad.Frame()
	if !ttBad.HasText("暂无可渲染图形") && !ttBad.HasText("行") && !ttBad.HasText("降级") {
		t.Fatalf("expected friendly diagnostic message for invalid mermaid, got %v", ttBad.Texts())
	}
	_ = expandCalled
}
