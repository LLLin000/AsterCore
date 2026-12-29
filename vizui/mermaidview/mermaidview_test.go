package mermaidview

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/mermaid"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

var sampleDiagrams = []struct {
	name string
	src  string
}{
	{
		name: "flowchart",
		src: `flowchart LR
  subgraph Prep["样本准备"]
    A([细胞消化]) --> B[血球计数]
    B --> C{活力 > 90%?}
  end
  C -->|是| D[(96孔板接种)]
  C -->|否| E[重新复苏]
  D --> F((CCK-8 读数))
  E -.-> A`,
	},
	{
		name: "sequence",
		src: `sequenceDiagram
  autonumber
  participant U as 实验员
  participant A as AsterLab
  participant S as 酶标仪
  U->>A: 打开 CCK-8 方案
  A-->>U: 显示配液与孔板
  loop 每孔读数
    U->>S: OD450 检测
    S-->>A: 回传原始值
  end
  Note over A,S: 自动剔除 edge_pbs 空白`,
	},
	{
		name: "state",
		src: `stateDiagram-v2
  [*] --> 设计中
  设计中 --> 待执行: 排期确认
  待执行 --> 执行中: 开始实验
  执行中 --> 等待: 过夜静置
  等待 --> 执行中: 继续操作
  执行中 --> 已复盘: 写入 Δ 偏差
  已复盘 --> [*]`,
	},
	{
		name: "pie",
		src: `pie showData
  title 实验时间分布 (min)
  "人工操作" : 45
  "等待" : 180
  "备料配液" : 25
  "数据分析" : 30`,
	},
	{
		name: "gantt",
		src: `gantt
  title 7 天细胞实验计划
  section 前期
  复苏传代 :done, a1, 2026-12-01, 2d
  铺板 :active, a2, after a1, 1d
  section 给药与检测
  药物干预 :a3, after a2, 3d
  读数 :milestone, a4, after a3, 0d`,
	},
	{
		name: "mindmap",
		src: `mindmap
  root((课题方案))
    细胞模型
      HEK293
      HeLa
    检测指标
      CCK-8
      Western Blot`,
	},
	{
		name: "class",
		src: `classDiagram
  class Plate {
    +int rows
    +int cols
    +assign()
  }
  class Assay {
    +run()
  }
  Plate <|-- Assay`,
	},
	{
		name: "er",
		src: `erDiagram
  PROJECT ||--o{ EXPERIMENT : contains
  EXPERIMENT ||--|{ PLATE : uses`,
	},
	{
		name: "timeline",
		src: `timeline
  title 里程碑
  D0 : 细胞铺板
  D1 : 药物处理
  D3 : 终点检测`,
	},
	{
		name: "xychart",
		src: `xychart-beta
  title "标准曲线"
  x-axis [0, 10, 50, 100]
  y-axis "OD450" 0 --> 2
  bar [0.1, 0.4, 1.1, 1.8]
  line [0.1, 0.42, 1.08, 1.79]`,
	},
	{
		name: "quadrant",
		src: `quadrantChart
  title 筛选矩阵
  x-axis 低毒性 --> 高毒性
  y-axis 低活性 --> 高活性
  CompoundA: [0.25, 0.85]
  CompoundB: [0.75, 0.35]`,
	},
	{
		name: "gitgraph",
		src: `gitGraph
  commit id: "init"
  branch exp-v2
  checkout exp-v2
  commit id: "dose-tune"
  checkout main
  merge exp-v2`,
	},
	{
		name: "sankey",
		src: `sankey-beta
纳入筛选,随机分组,120
纳入筛选,排除,30
随机分组,实验组,60
随机分组,对照组,60
实验组,完成随访,56
实验组,失访,4
对照组,完成随访,58
对照组,失访,2`,
	},
	{
		name: "radar",
		src: `radar-beta
  title 药物候选物多维对比
  axis 活性, 选择性, 溶解度, 稳定性, 安全性
  curve A["Compound A"]{85, 78, 72, 88, 90}
  curve B["Compound B"]{68, 84, 92, 65, 75}`,
	},
	{
		name: "treemap",
		src: `treemap-beta
"实验耗材预算"
  "细胞培养"
    "培养基": 4200
    "血清": 6800
    "培养板": 2400
  "检测分析"
    "CCK-8": 1800
    "抗体": 5600`,
	},
}

func TestAll12DiagramKindsAnd4Themes(t *testing.T) {
	themes := []struct {
		name string
		tok  tokens.Tokens
	}{
		{"light", tokens.TokensFor(tokens.PresetPaper, false, false)},
		{"warm", tokens.TokensFor(tokens.PresetWarm, false, false)},
		{"dark", tokens.TokensFor(tokens.PresetPaper, true, false)},
		{"oled", oledTokens()},
	}

	eng := NewEngine()
	for _, d := range sampleDiagrams {
		t.Run(d.name, func(t *testing.T) {
			var firstHash uint64
			for i, th := range themes {
				st := NewState("test-"+d.name+"-"+th.name, d.src)
				st.Engine = eng
				sg, err := st.Compile()
				if err != nil {
					t.Fatalf("compile %s failed: %v", d.name, err)
				}
				if sg == nil || len(sg.Primitives) == 0 {
					t.Fatalf("expected non-empty primitives for %s", d.name)
				}
				if i == 0 {
					firstHash = sg.Hash
				} else if sg.Hash != firstHash {
					t.Fatalf("theme switch recomputed SceneGraph hash for %s: got %x want %x", d.name, sg.Hash, firstHash)
				}
				tt := ui.NewTesterWith(func() {
					Render(th.tok, st)
				}, 760, 520, ui.TesterOptions{})
				tt.Frame()
				if img := tt.Image(); img == nil || img.Bounds().Dx() == 0 {
					t.Fatalf("empty image rendered for %s/%s", d.name, th.name)
				}
			}
		})
	}
}

func TestZeroRecomputeThemeSwitchPixelsDiffer(t *testing.T) {
	src := sampleDiagrams[0].src
	eng := NewEngine()
	sg, err := eng.Compile(src, mermaid.LayoutOptions{})
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}

	palettes := []struct {
		name string
		pal  mermaid.Palette
	}{
		{"light", mermaid.PaletteLight()},
		{"warm", mermaid.PaletteWarm()},
		{"dark", mermaid.PaletteDark()},
		{"oled", mermaid.PaletteOLED()},
	}
	var imgs [][]byte
	for _, p := range palettes {
		b, err := ExportPNGBytes(sg, p.pal, 1, DefaultDrawOptions())
		if err != nil {
			t.Fatalf("export %s: %v", p.name, err)
		}
		imgs = append(imgs, b)
	}
	for i := 0; i < len(imgs); i++ {
		for j := i + 1; j < len(imgs); j++ {
			if bytes.Equal(imgs[i], imgs[j]) {
				t.Fatalf("palettes %s and %s produced identical PNG bytes", palettes[i].name, palettes[j].name)
			}
		}
	}
}

func TestHoverPathHighlightingDimsUnrelatedElements(t *testing.T) {
	src := `flowchart LR
  A[起点] --> B[中间]
  C[孤立1] --> D[孤立2]`
	eng := NewEngine()
	sg, err := eng.Compile(src, mermaid.LayoutOptions{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if len(sg.NodeBounds) < 4 {
		t.Fatalf("expected >=4 node hitboxes, got %d", len(sg.NodeBounds))
	}

	baseOpts := DefaultDrawOptions()
	baseImg := ui.RenderDraw(int(sg.Width)+1, int(sg.Height)+1, 1, func(p *ui.Painter, r ui.Rect) {
		DrawSceneTransformed(p, r, sg, mermaid.PaletteLight(), Transform{Scale: 1}, baseOpts)
	})

	hoverOpts := DefaultDrawOptions()
	hoverOpts.HoverNodeIndex = sg.NodeBounds[0].NodeIndex
	hoverImg := ui.RenderDraw(int(sg.Width)+1, int(sg.Height)+1, 1, func(p *ui.Painter, r ui.Rect) {
		DrawSceneTransformed(p, r, sg, mermaid.PaletteLight(), Transform{Scale: 1}, hoverOpts)
	})

	diffPixels := countDiffPixels(baseImg, hoverImg)
	if diffPixels < 100 {
		t.Fatalf("expected hover path highlighting to dim unrelated nodes/edges (>=100 changed pixels), got %d", diffPixels)
	}
	if err := os.MkdirAll("/tmp/mermaidview_verify", 0o755); err == nil {
		var hBuf bytes.Buffer
		if err := png.Encode(&hBuf, hoverImg); err == nil {
			_ = os.WriteFile("/tmp/mermaidview_verify/hover_highlight_light.png", hBuf.Bytes(), 0o644)
		}
	}

	// Verify interactive pointer hover updates HoverNode signal.
	tok := tokens.LightTokens()
	st := NewState("hover-test", src)
	st.Engine = eng
	tt := ui.NewTesterWith(func() { Render(tok, st) }, 720, 400, ui.TesterOptions{})
	tt.Frame()
	if st.lastBoxW <= 0 || st.lastBoxH <= 0 {
		t.Fatalf("expected canvas bounds captured after Frame")
	}
	tf := ComputeFitTransform(sg, st.lastBoxW, st.lastBoxH, 1, 0, 0, true)
	nb := sg.NodeBounds[0]
	lx, ly := tf.SceneToLocal(nb.Bounds.X+nb.Bounds.W*0.5, nb.Bounds.Y+nb.Bounds.H*0.5)
	tt.MoveTo(ui.Point{X: lx, Y: ly})
	tt.Frame()
	if st.HoverNode.Peek() != nb.NodeIndex {
		t.Fatalf("expected HoverNode=%d after hovering node %q at (%.1f, %.1f), got %d", nb.NodeIndex, nb.ID, lx, ly, st.HoverNode.Peek())
	}
}

func TestToolbarZoomResetCopySVGCopyPNGAndSourceToggle(t *testing.T) {
	tmpDir := t.TempDir()
	tok := tokens.LightTokens()
	st := NewState("tb-test", sampleDiagrams[0].src)
	st.AssetsDir = tmpDir
	var toasts []string
	st.OnToast = func(msg string) { toasts = append(toasts, msg) }
	var expanded bool
	st.OnExpand = func(sg *mermaid.SceneGraph, pal mermaid.Palette) {
		expanded = sg != nil && pal.Name != ""
	}

	tt := ui.NewTesterWith(func() { Render(tok, st) }, 800, 520, ui.TesterOptions{})
	tt.Frame()

	// Hover diagram card to reveal minimal top toolbar.
	tt.MoveTo(ui.Point{X: 200, Y: 120})
	tt.Frame()
	if !st.Hovered.Peek() {
		t.Fatalf("expected Hovered=true after MoveTo")
	}

	// Zoom in & reset.
	if err := tt.Click("放大视图"); err != nil {
		t.Fatalf("click zoom in: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if st.Zoom.Peek() <= 1.05 {
		t.Fatalf("expected zoom > 1.05, got %v", st.Zoom.Peek())
	}
	if err := tt.Click("重置视图"); err != nil {
		t.Fatalf("click reset: %v", err)
	}
	tt.Frame()
	if st.Zoom.Peek() != 1 || st.PanX.Peek() != 0 || st.PanY.Peek() != 0 {
		t.Fatalf("expected view reset to 100%% (0,0), got zoom=%v pan=(%v,%v)", st.Zoom.Peek(), st.PanX.Peek(), st.PanY.Peek())
	}

	// Expand lightbox hook.
	if err := tt.Click("放大灯箱"); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	if !expanded {
		t.Fatalf("expected OnExpand callback invoked")
	}

	// Copy SVG.
	if err := tt.Click("SVG"); err != nil {
		t.Fatalf("click copy SVG: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); !strings.Contains(got, "<svg") || !strings.Contains(got, "</svg>") {
		t.Fatalf("expected SVG written to clipboard, got %q", got)
	}

	// Copy PNG via transfer.Data.
	if err := tt.Click("PNG"); err != nil {
		t.Fatalf("click copy PNG: %v", err)
	}
	tt.Frame()
	pngData, err := tt.ClipboardData().Read(transfer.PNG)
	if err != nil || len(pngData) == 0 {
		t.Fatalf("expected transfer.PNG bytes in clipboard, err=%v len=%d", err, len(pngData))
	}
	if _, err := png.Decode(bytes.NewReader(pngData)); err != nil {
		t.Fatalf("clipboard PNG failed decode: %v", err)
	}

	// Honest fallback when clipboard image write is unsupported.
	st.ForceClipboardFallback = true
	if err := tt.Click("PNG"); err != nil {
		t.Fatalf("click copy PNG fallback: %v", err)
	}
	tt.Frame()
	lastToast := toasts[len(toasts)-1]
	if !strings.Contains(lastToast, "当前平台不支持图像剪贴板") || !strings.Contains(lastToast, ".png") {
		t.Fatalf("expected honest fallback toast with saved path, got %q", lastToast)
	}
	entries, err := os.ReadDir(tmpDir)
	if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "mermaid-") {
		t.Fatalf("expected fallback PNG saved in %s, got entries=%v err=%v", tmpDir, entries, err)
	}

	// Toggle source & back.
	if err := tt.Click("源码"); err != nil {
		t.Fatalf("click source toggle: %v", err)
	}
	tt.Frame()
	if !st.ShowSource.Peek() {
		t.Fatalf("expected ShowSource=true")
	}
	if err := tt.Click("图形"); err != nil {
		t.Fatalf("click return to graph: %v", err)
	}
	tt.Frame()
	if st.ShowSource.Peek() {
		t.Fatalf("expected ShowSource=false")
	}

	// Ctrl+Wheel zooms while bare wheel leaves scroll uncaptured.
	tt.Wheel(ui.Point{X: 200, Y: 120}, 0, -40, false, 0)
	tt.Frame()
	if st.Zoom.Peek() != 1 {
		t.Fatalf("bare wheel must not zoom diagram (XC-2026-005), got zoom=%v", st.Zoom.Peek())
	}
	tt.Wheel(ui.Point{X: 200, Y: 120}, 0, -40, false, ui.Ctrl)
	tt.Frame()
	if st.Zoom.Peek() <= 1.01 {
		t.Fatalf("Ctrl+Wheel should zoom in diagram, got zoom=%v", st.Zoom.Peek())
	}
}

func TestDiagnosticBannerAndEditSourceHook(t *testing.T) {
	tok := tokens.LightTokens()
	st := NewState("err-test", "not-a-valid-diagram\n  foo -> bar")
	var editCalled bool
	st.OnEditSource = func() { editCalled = true }

	tt := ui.NewTesterWith(func() { Render(tok, st) }, 640, 260, ui.TesterOptions{})
	tt.Frame()
	tt.MoveTo(ui.Point{X: 120, Y: 80})
	tt.Frame()
	if err := tt.Click("源码"); err != nil {
		t.Fatalf("click source with OnEditSource hook: %v", err)
	}
	if !editCalled {
		t.Fatalf("expected OnEditSource called")
	}
}

func TestGenerateHeadlessScreenshots(t *testing.T) {
	outDir := "/tmp/mermaidview_verify"
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}
	want := map[string]bool{
		"flowchart": true,
		"sequence":  true,
		"state":     true,
		"pie":       true,
		"sankey":    true,
		"radar":     true,
		"treemap":   true,
	}
	eng := NewEngine()
	for _, d := range sampleDiagrams {
		if !want[d.name] {
			continue
		}
		sg, err := eng.Compile(d.src, mermaid.LayoutOptions{})
		if err != nil {
			t.Fatalf("compile %s: %v", d.name, err)
		}
		for _, th := range []struct {
			name string
			pal  mermaid.Palette
		}{
			{"light", mermaid.PaletteLight()},
			{"dark", mermaid.PaletteDark()},
		} {
			opts := DefaultDrawOptions()
			opts.ShowDotGrid = true
			opts.CornerRadius = 10
			pngBytes, err := ExportPNGBytes(sg, th.pal, 2, opts)
			if err != nil {
				t.Fatalf("export %s/%s: %v", d.name, th.name, err)
			}
			p := filepath.Join(outDir, d.name+"_"+th.name+"_2x.png")
			if err := os.WriteFile(p, pngBytes, 0o644); err != nil {
				t.Fatalf("write %s: %v", p, err)
			}
		}
	}
}

func TestAutoDirectionNarrowDrawerAndLockToggle(t *testing.T) {
	src := `flowchart LR
  A[样本采集] --> B[离心提取]
  B --> C[浓度测定]
  C --> D[上机检测]`
	tok := tokens.LightTokens()
	st := NewState("auto-dir-test", src)

	// Narrow 360px AsterNous right drawer: AutoDirection flips LR -> TD (taller than wide).
	tt := ui.NewTesterWith(func() { Render(tok, st) }, 360, 640, ui.TesterOptions{})
	tt.Frame()
	tt.Frame()
	if !st.AutoFlipped.Peek() {
		t.Fatalf("expected AutoFlipped=true on 360px container for LR flowchart")
	}
	sgVert, _, err := st.CompileForWidth(360, true)
	if err != nil {
		t.Fatalf("compile narrow: %v", err)
	}
	sgHoriz, flippedHoriz, err := st.CompileForWidth(360, false)
	if err != nil {
		t.Fatalf("compile locked horiz: %v", err)
	}
	if flippedHoriz {
		t.Fatalf("expected flipped=false when AutoDirection disabled")
	}
	if !(sgVert.Height > sgHoriz.Height && sgVert.Width < sgHoriz.Width) {
		t.Fatalf("expected TD flip (%.0fx%.0f) to be narrower & taller than LR (%.0fx%.0f)",
			sgVert.Width, sgVert.Height, sgHoriz.Width, sgHoriz.Height)
	}

	// Hover & click 锁定横向 -> restores horizontal LR layout.
	tt.MoveTo(ui.Point{X: 120, Y: 100})
	tt.Frame()
	if err := tt.Click("锁定横向"); err != nil {
		t.Fatalf("click 锁定横向: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if st.AutoDirection.Peek() || st.AutoFlipped.Peek() {
		t.Fatalf("expected AutoDirection=false & AutoFlipped=false after lock, got dir=%v flipped=%v",
			st.AutoDirection.Peek(), st.AutoFlipped.Peek())
	}
}

func oledTokens() tokens.Tokens {
	tok := tokens.TokensFor(tokens.PresetPaper, true, false)
	tok.Canvas = s.Color{R: 0, G: 0, B: 0, A: 255}
	return tok
}

func countDiffPixels(a, b *image.RGBA) int {
	if a == nil || b == nil {
		return 0
	}
	ba := a.Bounds()
	bb := b.Bounds()
	if ba != bb {
		return -1
	}
	diff := 0
	for i := 0; i+3 < len(a.Pix) && i+3 < len(b.Pix); i += 4 {
		dr := int(a.Pix[i]) - int(b.Pix[i])
		dg := int(a.Pix[i+1]) - int(b.Pix[i+1])
		db := int(a.Pix[i+2]) - int(b.Pix[i+2])
		if dr < 0 {
			dr = -dr
		}
		if dg < 0 {
			dg = -dg
		}
		if db < 0 {
			db = -db
		}
		if dr+dg+db > 12 {
			diff++
		}
	}
	return diff
}
