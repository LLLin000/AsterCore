package mermaid

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func assertValidScene(t *testing.T, sg *SceneGraph, wantKind DiagramKind) {
	t.Helper()
	if sg == nil {
		t.Fatal("SceneGraph is nil")
	}
	if sg.Kind != wantKind {
		t.Fatalf("got kind %v, want %v", sg.Kind, wantKind)
	}
	if sg.Width <= 0 || sg.Height <= 0 || math.IsNaN(float64(sg.Width)) || math.IsNaN(float64(sg.Height)) {
		t.Fatalf("invalid scene dimensions: %v x %v", sg.Width, sg.Height)
	}
	if len(sg.Primitives) == 0 {
		t.Fatalf("expected non-empty primitives for %v", wantKind)
	}
	// Verify primitives are sorted by Layer and contain finite coordinates.
	for i, p := range sg.Primitives {
		if i > 0 && p.Layer < sg.Primitives[i-1].Layer {
			t.Fatalf("primitives not sorted by layer at %d: %d < %d", i, p.Layer, sg.Primitives[i-1].Layer)
		}
		if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) {
			t.Fatalf("non-finite primitive coordinate at %d: (%v,%v)", i, p.X, p.Y)
		}
	}
	// Verify SVG output is well-formed XML across all 4 built-in themes.
	for _, pal := range []Palette{PaletteLight(), PaletteWarm(), PaletteDark(), PaletteOLED()} {
		svg := sg.ToSVG(pal)
		if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
			t.Fatalf("malformed SVG envelope for %v / %s", wantKind, pal.Name)
		}
		var doc any
		if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
			t.Fatalf("invalid XML in SVG for %v / %s: %v\n%s", wantKind, pal.Name, err, svg)
		}
	}
}

func TestMermaid_FlowchartAllShapesDirectionsSubgraphs(t *testing.T) {
	src := `flowchart LR
    %% 科研细胞培养与检测流程
    subgraph prep [前处理阶段]
        A([细胞复苏]) --> B[细胞计数 1e5/mL]
        B ==>|重悬| C[(液氮样本库)]
    end
    subgraph assay [检测阶段]
        D{OD450 > 0.8?}
        E((阳性对照))
        F{{梯度稀释}}
        G[[标准曲线拟合]]
        H(((终点复核)))
    end
    B & C -.->|分组| D
    D -->|是| E --> H
    D -- 否 --> F <--> G --o H
    classDef key fill:#e0f2fe,stroke:#0284c7,color:#0c4a6e
    class A,H key
    style D fill:#fef3c7,stroke:#d97706
`
	for _, dir := range []string{"TD", "LR", "BT", "RL"} {
		dsrc := strings.Replace(src, "flowchart LR", "flowchart "+dir, 1)
		sg, err := Compile(dsrc, LayoutOptions{})
		if err != nil {
			t.Fatalf("dir %s compile failed: %v", dir, err)
		}
		assertValidScene(t, sg, DiagramFlowchart)
		if len(sg.Nodes) != 8 {
			t.Fatalf("dir %s: got %d nodes, want 8", dir, len(sg.Nodes))
		}
		if len(sg.Subgraphs) != 2 {
			t.Fatalf("dir %s: got %d subgraphs, want 2", dir, len(sg.Subgraphs))
		}
		if len(sg.Edges) < 7 {
			t.Fatalf("dir %s: got %d edges, want >= 7", dir, len(sg.Edges))
		}
		// Verify hit-testing & adjacency work for GPU hover highlighting
		b0 := sg.Nodes[0].Bounds
		hit := sg.HitTestNode(b0.X+b0.W*0.5, b0.Y+b0.H*0.5)
		if hit == nil || hit.ID != sg.Nodes[0].ID {
			t.Fatalf("dir %s: HitTestNode missed node 0", dir)
		}
		if len(sg.EdgeLinks) != len(sg.Nodes) {
			t.Fatalf("dir %s: EdgeLinks len %d != nodes %d", dir, len(sg.EdgeLinks), len(sg.Nodes))
		}
	}
}

func TestMermaid_FlowchartCyclesAndSelfLoop(t *testing.T) {
	src := `graph TD
    A[开始筛选] --> B[PCR 扩增]
    B --> C{纯度达标?}
    C -->|否，重新纯化| A
    C -->|重试| C
    C -->|是| D([入库测序])
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("cyclic flowchart failed: %v", err)
	}
	assertValidScene(t, sg, DiagramFlowchart)
	if len(sg.Nodes) != 4 || len(sg.Edges) != 5 {
		t.Fatalf("got %d nodes / %d edges, want 4 / 5", len(sg.Nodes), len(sg.Edges))
	}
}

func TestMermaid_SequenceDiagram(t *testing.T) {
	src := `sequenceDiagram
    autonumber
    actor R as 研究员
    participant L as 移液工作站
    participant P as 酶标仪
    R->>+L: 下发 96 孔梯度稀释方案
    Note right of L: 10 µM → 0.01 µM<br/>三复孔
    L->>L: 枪头自检校准
    alt 液面检测正常
        L-->>-P: 转移孔板并触发读数
        P-->>R: 返回 OD450 原始矩阵
    else 试剂余量不足
        L--xR: 告警：余量低于 10%
    end
    loop 每 15 分钟读数
        P->>P: 动力学采样
    end
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("sequence compile failed: %v", err)
	}
	assertValidScene(t, sg, DiagramSequence)
	if len(sg.Nodes) != 3 {
		t.Fatalf("got %d participants, want 3", len(sg.Nodes))
	}
	if len(sg.Subgraphs) != 2 {
		t.Fatalf("got %d frames, want 2 (alt + loop)", len(sg.Subgraphs))
	}
	if len(sg.Edges) != 6 {
		t.Fatalf("got %d messages, want 6", len(sg.Edges))
	}
}

func TestMermaid_StateDiagramV2(t *testing.T) {
	src := `stateDiagram-v2
    [*] --> 待接种
    待接种 --> 培养中 : 37 °C 5% CO2
    state 培养中 {
        [*] --> 对数期
        对数期 --> 平台期 : 48 h
        平台期 --> [*]
    }
    培养中 --> 检测完成 : 加药 + CCK-8
    检测完成 --> [*]
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("stateDiagram-v2 failed: %v", err)
	}
	assertValidScene(t, sg, DiagramState)
	if len(sg.Subgraphs) != 1 {
		t.Fatalf("got %d composite states, want 1", len(sg.Subgraphs))
	}
}

func TestMermaid_EdgeLabelNoOverlapAndBackEdgeClearance(t *testing.T) {
	// 1. Diverging & bidirectional state labels must never overlap.
	stateSrc := `stateDiagram-v2
    [*] --> 设计
    设计 --> 执行中 : 开始实验
    执行中 --> 等待 : 过夜静置
    等待 --> 执行中 : 恢复操作
    执行中 --> 已复盘 : 写入 Δ 偏差
    已复盘 --> [*]
`
	sg, err := Compile(stateSrc, LayoutOptions{})
	if err != nil {
		t.Fatalf("state compile failed: %v", err)
	}
	assertValidScene(t, sg, DiagramState)
	for i := 0; i < len(sg.Labels); i++ {
		for j := i + 1; j < len(sg.Labels); j++ {
			a, b := sg.Labels[i].Bounds, sg.Labels[j].Bounds
			if a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y {
				t.Fatalf("overlapping edge labels: %q %+v vs %q %+v",
					sg.Labels[i].Text, a, sg.Labels[j].Text, b)
			}
		}
	}

	// 2. Flowchart LR back-edge must route cleanly outside intermediate nodes.
	flowSrc := `flowchart LR
    A[接种] --> B[培养]
    B --> C{QC?}
    C -->|是| D[检测]
    D --> E[复核]
    E -.->|重试| A
`
	sgF, err := Compile(flowSrc, LayoutOptions{})
	if err != nil {
		t.Fatalf("flowchart back-edge compile failed: %v", err)
	}
	assertValidScene(t, sgF, DiagramFlowchart)
	var backEdge *Edge
	for i := range sgF.Edges {
		if sgF.Edges[i].From == "E" && sgF.Edges[i].To == "A" {
			backEdge = &sgF.Edges[i]
			break
		}
	}
	if backEdge == nil || len(backEdge.Points) < 4 {
		t.Fatalf("missing routed back-edge E -> A")
	}
	arcY := backEdge.Points[1].Y
	for _, nd := range sgF.Nodes {
		if nd.ID == "A" || nd.ID == "E" {
			continue
		}
		if arcY > nd.Bounds.Y && arcY < nd.Bounds.Y+nd.Bounds.H {
			t.Fatalf("back-edge arcY=%.1f intersects intermediate node %s bounds %+v", arcY, nd.ID, nd.Bounds)
		}
	}
}

func TestMermaid_PieChart(t *testing.T) {
	src := `pie showData
    title 试剂成本占比
    "血清与培养基" : 45.5
    "抗体与探针" : 32
    "耗材孔板" : 14.5
    "缓冲液" : 8
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("pie failed: %v", err)
	}
	assertValidScene(t, sg, DiagramPie)
	if len(sg.Nodes) != 4 {
		t.Fatalf("got %d slices, want 4", len(sg.Nodes))
	}
	svg := sg.ToSVG(PaletteLight())
	if !strings.Contains(svg, "试剂成本占比") || !strings.Contains(svg, "45.5") {
		t.Fatalf("pie SVG missing title or data")
	}
}

func TestMermaid_GanttChart(t *testing.T) {
	src := `gantt
    title 动物实验 7 天给药排程
    dateFormat YYYY-MM-DD
    section 准备期
    适应性饲养 :done, prep1, 2026-05-01, 2d
    随机分组称重 :active, grp, after prep1, 1d
    section 给药与采样
    尾静脉给药 :crit, dose, after grp, 3d
    终点取材 :milestone, m1, after dose, 0d
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("gantt failed: %v", err)
	}
	assertValidScene(t, sg, DiagramGantt)
	if len(sg.Nodes) != 4 {
		t.Fatalf("got %d gantt tasks, want 4", len(sg.Nodes))
	}
}

func TestMermaid_Mindmap(t *testing.T) {
	src := `mindmap
  root((细胞毒性测定))
    细胞准备
      传代培养
      台盼蓝计数
    加药处理
      梯度稀释
      DMSO 对照
    检测指标
      CCK-8 吸光度
      IC50 4PL 拟合
    质控复核
      CV < 5%
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("mindmap failed: %v", err)
	}
	assertValidScene(t, sg, DiagramMindmap)
	if len(sg.Nodes) != 12 {
		t.Fatalf("got %d mindmap nodes, want 12", len(sg.Nodes))
	}
}

func TestMermaid_ClassDiagram(t *testing.T) {
	src := `classDiagram
    class Protocol {
        <<interface>>
        +string ID
        +Run() error
    }
    class CellSeeding {
        +int Wells
        +float64 Density
        +CalcTotal() Volume
    }
    Protocol <|.. CellSeeding : implements
    CellSeeding "1" *-- "*" PlateWell : contains
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("classDiagram failed: %v", err)
	}
	assertValidScene(t, sg, DiagramClass)
	if len(sg.Nodes) != 3 || len(sg.Edges) != 2 {
		t.Fatalf("got %d classes / %d edges, want 3 / 2", len(sg.Nodes), len(sg.Edges))
	}
}

func TestMermaid_ERDiagram(t *testing.T) {
	src := `erDiagram
    EXPERIMENT ||--o{ PLATE : "has"
    PLATE ||--|{ WELL : "contains"
    EXPERIMENT {
        string id PK
        string title
        date created_at
    }
    WELL {
        string pos PK
        float od450
    }
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("erDiagram failed: %v", err)
	}
	assertValidScene(t, sg, DiagramER)
	if len(sg.Nodes) != 3 || len(sg.Edges) != 2 {
		t.Fatalf("got %d entities / %d relations, want 3 / 2", len(sg.Nodes), len(sg.Edges))
	}
}

func TestMermaid_Timeline(t *testing.T) {
	src := `timeline
    title CRISPR 基因编辑实验周期
    section 载体构建
      Day 1 : sgRNA 设计与退火 : 酶切连接转化
      Day 3 : 菌落 PCR 测序验证
    section 细胞转染
      Day 5 : 电转染 HEK293T
      Day 8 : 嘌呤霉素筛选 : 单克隆挑取
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("timeline failed: %v", err)
	}
	assertValidScene(t, sg, DiagramTimeline)
	if len(sg.Nodes) < 8 {
		t.Fatalf("expected periods + events nodes, got %d", len(sg.Nodes))
	}
}

func TestMermaid_XYChart(t *testing.T) {
	src := `xychart-beta
    title "化合物浓度-抑制率曲线"
    x-axis [0.01, 0.1, 1, 10, 100]
    y-axis "抑制率 (%)" 0 --> 100
    bar [5, 18, 52, 84, 96]
    line [6, 20, 50, 82, 95]
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("xychart failed: %v", err)
	}
	assertValidScene(t, sg, DiagramXYChart)
	if len(sg.Nodes) != 10 {
		t.Fatalf("got %d plotted points/bars, want 10", len(sg.Nodes))
	}
}

func TestMermaid_QuadrantChart(t *testing.T) {
	src := `quadrantChart
    title 候选化合物评估矩阵
    x-axis 低溶解度 --> 高溶解度
    y-axis 低活性 --> 高活性
    quadrant-1 优先推进
    quadrant-2 优化成药性
    quadrant-3 淘汰
    quadrant-4 备选骨架
    CPD-01: [0.82, 0.91]
    CPD-02: [0.35, 0.78]
    CPD-03: [0.22, 0.25]
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("quadrantChart failed: %v", err)
	}
	assertValidScene(t, sg, DiagramQuadrant)
	if len(sg.Nodes) != 3 {
		t.Fatalf("got %d quadrant points, want 3", len(sg.Nodes))
	}
}

func TestMermaid_GitGraph(t *testing.T) {
	src := `gitGraph
    commit id:"init"
    branch assay-v2
    checkout assay-v2
    commit id:"opt-pH" tag:"v0.2"
    commit id:"add-ctrl" type:HIGHLIGHT
    checkout main
    merge assay-v2 tag:"release-1"
    commit id:"verify" type:REVERSE
`
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("gitGraph failed: %v", err)
	}
	assertValidScene(t, sg, DiagramGitGraph)
	if len(sg.Nodes) != 5 {
		t.Fatalf("got %d commits, want 5", len(sg.Nodes))
	}
}

func TestMermaid_CJKTextMeasureAndCustomMeasurer(t *testing.T) {
	wCJK, hCJK := CalibratedTextMeasure("细胞培养皿", 13, false)
	wASCII, _ := CalibratedTextMeasure("hello", 13, false)
	if wCJK <= wASCII {
		t.Fatalf("CJK width (%v) must exceed ASCII 5-char width (%v)", wCJK, wASCII)
	}
	if wCJK < 5*13 {
		t.Fatalf("CJK 5 chars must be >= 5.0em (%v), got %v", 5*13, wCJK)
	}
	if hCJK <= 13 {
		t.Fatalf("line height must exceed fontSize, got %v", hCJK)
	}

	called := false
	custom := func(text string, fontSize float32, bold bool) (float32, float32) {
		called = true
		return float32(len([]rune(text))) * fontSize, fontSize * 1.5
	}
	sg, err := Compile("flowchart LR\n  A[中文节点 10 µM] --> B[37 °C]", LayoutOptions{Measure: custom})
	if err != nil {
		t.Fatalf("custom measurer compile failed: %v", err)
	}
	if !called {
		t.Fatal("custom TextMeasurer was not invoked")
	}
	assertValidScene(t, sg, DiagramFlowchart)
}

func TestMermaid_SecurityAndErrorHandling(t *testing.T) {
	// Empty input -> graceful error & diagnostic
	sg, err := Compile("   \n  %% only comment\n", LayoutOptions{})
	if err == nil || sg == nil || !sg.Degraded || len(sg.Diagnostics) == 0 {
		t.Fatalf("expected degraded SceneGraph + diagnostic on empty input")
	}

	// Unsupported diagram -> graceful degraded fallback
	sg2, err2 := Compile("unsupported-diagram-xyz\nA,B,10", LayoutOptions{})
	if err2 == nil || sg2 == nil || !sg2.Degraded || len(sg2.Diagnostics) == 0 || sg2.Diagnostics[0].Line != 1 {
		t.Fatalf("expected degraded SceneGraph with line 1 diagnostic on unsupported diagram")
	}

	// XSS & click callback guardrail + %%{init}%% tolerance + style attribute injection
	xssSrc := `%%{init: {'theme': 'dark'}}%%
flowchart TD
    A["Safe <script>alert('xss')</script>Label<br/>Line2"] --> B["<img src=x onerror=alert(1)>OK & <5 mg"]
    style A fill:#000" onload="alert(1),stroke:#xyz" onclick="bad()
    click A call evilJS()
    click B href "javascript:alert(1)"
`
	sg3, err3 := Compile(xssSrc, LayoutOptions{})
	if err3 != nil {
		t.Fatalf("XSS guarded flowchart should still compile: %v", err3)
	}
	assertValidScene(t, sg3, DiagramFlowchart)
	svg := sg3.ToSVG(PaletteDark())
	lowSVG := strings.ToLower(svg)
	if strings.Contains(lowSVG, "<script") || strings.Contains(lowSVG, "onerror=") ||
		strings.Contains(lowSVG, "onload=") || strings.Contains(lowSVG, "onclick=") {
		t.Fatalf("SVG leaked unsafe script/attribute payload: %s", svg)
	}
	if !strings.Contains(svg, "&lt;5 mg") {
		t.Fatalf("SVG failed to preserve and XML-escape scientific comparison '<5 mg': %s", svg)
	}
	// Defense-in-depth: FontFamily injection and corrupted custom hex directly in SceneGraph
	sg3.Primitives[0].CustomFill = `#fff" onmouseover="alert(1)`
	svgInject := sg3.ToSVGWithOptions(PaletteLight(), SVGOptions{
		IncludeBackground: true,
		FontFamily:        `Arial" onload="alert(1)`,
	})
	if strings.Contains(strings.ToLower(svgInject), `onmouseover="`) ||
		strings.Contains(strings.ToLower(svgInject), `onload="`) {
		t.Fatalf("SVG allowed attribute injection via CustomFill or FontFamily: %s", svgInject)
	}
	if p := PaletteDark(); p.ResolveFill(RoleSurface, `#000" onload="x`) != p.Color(RoleSurface) {
		t.Fatalf("ResolveFill failed to fall back on invalid hex")
	}

	// xychart MaxNodes safety cap
	var xy strings.Builder
	xy.WriteString("xychart-beta\n  x-axis [")
	for i := 0; i < 600; i++ {
		if i > 0 {
			xy.WriteByte(',')
		}
		xy.WriteString(strconv.Itoa(i))
	}
	xy.WriteString("]\n  bar [")
	for i := 0; i < 600; i++ {
		if i > 0 {
			xy.WriteByte(',')
		}
		xy.WriteString(strconv.Itoa(i % 100))
	}
	xy.WriteString("]\n")
	sgXY, errXY := Compile(xy.String(), LayoutOptions{MaxNodes: 50})
	if errXY != nil {
		t.Fatalf("xychart cap compile failed: %v", errXY)
	}
	if !sgXY.Degraded || len(sgXY.Nodes) != 50 {
		t.Fatalf("expected xychart capped at 50 degraded=true, got nodes=%d degraded=%v", len(sgXY.Nodes), sgXY.Degraded)
	}
	assertValidScene(t, sgXY, DiagramXYChart)
}

func TestMermaid_500NodeLargeGraphAndDefaultCap(t *testing.T) {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for i := 0; i < 500; i++ {
		if i > 0 {
			b.WriteString("  N")
			b.WriteString(strconv.Itoa((i - 1) / 2))
			b.WriteString(" --> N")
			b.WriteString(strconv.Itoa(i))
			b.WriteString("[节点 ")
			b.WriteString(strconv.Itoa(i))
			b.WriteString("]\n")
		} else {
			b.WriteString("  N0[根节点 0]\n")
		}
	}
	src := b.String()

	// Default cap (400) degrades cleanly with diagnostic
	sgCap, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("default cap compile failed: %v", err)
	}
	if !sgCap.Degraded || len(sgCap.Nodes) != 400 {
		t.Fatalf("expected default cap 400 degraded=true, got nodes=%d degraded=%v", len(sgCap.Nodes), sgCap.Degraded)
	}

	// Raised cap (600) lays out all 500 nodes cleanly
	sg500, err := Compile(src, LayoutOptions{MaxNodes: 600, MaxEdges: 1200})
	if err != nil {
		t.Fatalf("500-node compile failed: %v", err)
	}
	if len(sg500.Nodes) != 500 {
		t.Fatalf("got %d nodes, want 500", len(sg500.Nodes))
	}
	assertValidScene(t, sg500, DiagramFlowchart)
}

func TestMermaid_ConcurrentCacheSafetyAndThemes(t *testing.T) {
	eng := NewEngine()
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				src := "flowchart LR\n  A" + strconv.Itoa((id*7+i)%300) + " --> B[结果]"
				sg, err := eng.Compile(src, LayoutOptions{})
				if err != nil || sg == nil || len(sg.Nodes) != 2 {
					t.Errorf("concurrent compile failed: %v", err)
					return
				}
			}
		}(g)
	}
	wg.Wait()

	// Verify Palette RGBA cache & ThemeByName
	for _, name := range []string{"默认", "暖纸", "深色", "纯黑", "light", "warm", "dark", "oled"} {
		p := ThemeByName(name)
		if p.RGBA(RolePrimary).A != 255 || p.RGBA(RoleCanvas).A != 255 {
			t.Fatalf("invalid RGBA cache for theme %s", name)
		}
	}
	// Verify dot-grid SVG option
	sg, _ := eng.Compile("flowchart LR\n  A --> B", LayoutOptions{})
	svgGrid := sg.ToSVGWithOptions(PaletteLight(), SVGOptions{IncludeBackground: true, ShowDotGrid: true})
	if !strings.Contains(svgGrid, "aster-dotgrid") {
		t.Fatal("expected dot grid pattern in SVG")
	}
}
