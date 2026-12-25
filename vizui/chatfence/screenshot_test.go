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

const demoChatFenceMarkdown = `### 1. 原生 ` + "```asterlab```" + ` 科学块围栏（当前聊天默认呈现）

` + "```asterlab" + `
kind: plate
title: 96孔板 CCK-8 细胞活力实验布局
format: 96
mode: edge_pbs_moat
replicates: 4
overage_pct: 15
` + "```" + `

### 2. 原生 ` + "```svg```" + ` 矢量示意图围栏（含亮/暗底板自动适配）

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

### 3. 原生 ` + "```diff```" + ` 笔记修订对比围栏

` + "```diff" + `
--- a/exp_cck8.asterml
+++ b/exp_cck8.asterml
@@ -12,3 +12,4 @@
 replicates: 3
-overage_pct: 10
+overage_pct: 20
+edge_blank: true
` + "```" + `

### 4. 原生 ` + "```csv```" + ` 读数表围栏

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

					ui.Text("5. 侧通道 eval 产物媒体条（RenderMediaStrip）").Style(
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
			}, 840, 1260, ui.TesterOptions{Dark: v.dark})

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
