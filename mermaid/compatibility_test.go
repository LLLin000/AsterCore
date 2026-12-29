package mermaid

import (
	"encoding/xml"
	"errors"
	"strings"
	"testing"
)

func TestPeleCompatibility_All25DiagramKinds(t *testing.T) {
	cases := []struct {
		name string
		kind DiagramKind
		src  string
	}{
		{"flowchart", DiagramFlowchart, "flowchart LR\n  A([Start]) --> B[Step] --> C{OK?}"},
		{"sequenceDiagram", DiagramSequence, "sequenceDiagram\n  A->>B: Hello\n  B-->>A: OK"},
		{"stateDiagram-v2", DiagramState, "stateDiagram-v2\n  [*] --> Idle\n  Idle --> Run"},
		{"pie", DiagramPie, "pie\n  title Mix\n  \"A\" : 60\n  \"B\" : 40"},
		{"gantt", DiagramGantt, "gantt\n  section S\n  Task : 2026-01-01, 3d"},
		{"mindmap", DiagramMindmap, "mindmap\n  root((Lab))\n    A\n    B"},
		{"classDiagram", DiagramClass, "classDiagram\n  A <|-- B"},
		{"erDiagram", DiagramER, "erDiagram\n  PLATE ||--|{ WELL : has"},
		{"timeline", DiagramTimeline, "timeline\n  Day 1 : Seed\n  Day 2 : Read"},
		{"xychart-beta", DiagramXYChart, "xychart-beta\n  x-axis [a,b,c]\n  bar [1,2,3]"},
		{"quadrantChart", DiagramQuadrant, "quadrantChart\n  P1: [0.8, 0.9]\n  P2: [0.2, 0.3]"},
		{"gitGraph", DiagramGitGraph, "gitGraph\n  commit\n  branch dev\n  commit\n  checkout main\n  merge dev"},
		{"sankey-beta", DiagramSankey, `sankey-beta
入组筛查,符合条件,120
入组筛查,排除,30
符合条件,实验组,60
符合条件,对照组,60
实验组,完成随访,56
实验组,失访,4
对照组,完成随访,58
对照组,失访,2`},
		{"radar-beta", DiagramRadar, `radar-beta
  title 候选化合物成药性对比
  axis a["活性"], b["选择性"], c["溶解度"], d["代谢稳定"], e["安全性"]
  curve cpd1["CPD-01"]{85, 78, 72, 80, 90}
  curve cpd2["CPD-02"]{68, 92, 60, 74, 86}
  max 100
  min 0`},
		{"treemap-beta", DiagramTreemap, `treemap-beta
  title 课题预算构成
  "耗材试剂": 60
    "抗体与探针": 35
    "培养基血清": 25
  "测序分析": 40`},
		{"journey", DiagramJourney, `journey
  title ELISA 检测实验流程体验
  section 前期准备
    包被与封闭: 4: 实验员
    洗涤准备: 3: 实验员
  section 测定分析
    显色读数: 5: 实验员, 酶标仪
    4PL 拟合: 5: AsterLab`},
		{"kanban", DiagramKanban, `kanban
  todo["待准备"]
    t1["复苏细胞"] @{ assigned: Lin, priority: High }
    t2["配制缓冲液"]
  doing["执行中"]
    t3["96 孔铺板"]
  done["已完成"]
    t4["标准曲线 QC"]`},
		{"block-beta", DiagramBlock, `block-beta
  columns 3
  a["样本库"] b["前处理"] c["检测仪"]
  space d["分析引擎"]:2
  a --> b
  b --> c
  c --> d`},
		{"architecture-beta", DiagramArchitecture, `architecture-beta
  group lab(cloud)[智能实验室]
  service app(server)[AsterLab] in lab
  service db(database)[本地库] in lab
  service ai(disk)[AsterNous] in lab
  app:R -- L:db
  app:B --> T:ai`},
		{"packet-beta", DiagramPacket, `packet-beta
  title 自定义仪器帧协议
  0-7: "Magic"
  8-15: "Version"
  16-31: "Length"
  32-63: "Payload"`},
		{"C4Context", DiagramC4Context, `C4Context
  title AsterLab 系统上下文
  Person(user, "研究员", "实验设计与执行")
  System(app, "AsterLab", "纯本地科学工作台")
  System_Ext(cloud, "同步服务", "端到端加密")
  Rel(user, app, "编写 .md 与读板")
  Rel(app, cloud, "增量同步")`},
		{"C4Container", DiagramC4Container, `C4Container
  Container_Boundary(b1, "AsterLab 桌面端") {
    Container(ui, "MyGo UI", "Go/GPU", "编辑器与科学块")
    ContainerDb(fs, "Vault", "Markdown", "单真源")
  }
  Rel(ui, fs, "原子写回")`},
		{"C4Component", DiagramC4Component, `C4Component
  Component(parser, "Mermaid Engine", "Go stdlib", "SceneGraph")
  Component(view, "mermaidview", "GPU", "零拷贝直绘")
  Rel(parser, view, "SceneGraph IR")`},
		{"C4Dynamic", DiagramC4Dynamic, `C4Dynamic
  Person(r, "实验员", "发起分析")
  Component(agent, "AsterNous", "Agent", "科研助手")
  Rel(r, agent, "1. 请求曲线拟合")`},
		{"requirementDiagram", DiagramRequirement, `requirementDiagram
  requirement zero_fake_n {
    id: REQ-1
    text: 严禁把技术复孔冒充独立样本 n
    risk: high
  }
  element calc_engine {
    type: module
  }
  calc_engine - satisfies -> zero_fake_n`},
	}

	palettes := []Palette{PaletteLight(), PaletteWarm(), PaletteDark(), PaletteOLED()}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sg, err := Compile(tc.src, LayoutOptions{})
			if err != nil {
				t.Fatalf("%s compile failed: %v", tc.name, err)
			}
			if sg.Kind != tc.kind {
				t.Fatalf("%s: got kind %v, want %v", tc.name, sg.Kind, tc.kind)
			}
			if sg.Width <= 0 || sg.Height <= 0 || len(sg.Primitives) == 0 {
				t.Fatalf("%s: empty scene (%vx%v, prims=%d)", tc.name, sg.Width, sg.Height, len(sg.Primitives))
			}
			for _, pal := range palettes {
				svg := sg.ToSVG(pal)
				var doc any
				if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
					t.Fatalf("%s invalid SVG XML (%s): %v", tc.name, pal.Name, err)
				}
			}
		})
	}
}

func TestPeleCompatibility_AutoDirectionResponsive(t *testing.T) {
	lrSrc := "flowchart LR\n  A[细胞复苏] --> B[计数铺板] --> C[梯度加药] --> D[CCK-8 读数]"

	// Narrow container (360px side drawer / 402px mobile) with AutoDirection -> flips LR to TD
	sgNarrow, err := Compile(lrSrc, LayoutOptions{ContainerWidth: 360, AutoDirection: true, DirectionBreakpoint: 540})
	if err != nil {
		t.Fatalf("narrow compile failed: %v", err)
	}
	if !sgNarrow.AutoFlipped || sgNarrow.EffectiveDirection != DirTD {
		t.Fatalf("expected AutoFlipped=true DirTD at 360px, got flipped=%v dir=%v", sgNarrow.AutoFlipped, sgNarrow.EffectiveDirection)
	}

	// Wide container (960px desktop) -> keeps LR
	sgWide, err := Compile(lrSrc, LayoutOptions{ContainerWidth: 960, AutoDirection: true, DirectionBreakpoint: 540})
	if err != nil {
		t.Fatalf("wide compile failed: %v", err)
	}
	if sgWide.AutoFlipped || sgWide.EffectiveDirection != DirLR {
		t.Fatalf("expected AutoFlipped=false DirLR at 960px, got flipped=%v dir=%v", sgWide.AutoFlipped, sgWide.EffectiveDirection)
	}
	if sgNarrow.Width >= sgWide.Width {
		t.Fatalf("expected flipped TD width (%.1f) < horizontal LR width (%.1f)", sgNarrow.Width, sgWide.Width)
	}

	// Locked horizontal (AutoDirection=false) -> stays LR even at 360px
	sgLocked, _ := Compile(lrSrc, LayoutOptions{ContainerWidth: 360, AutoDirection: false})
	if sgLocked.AutoFlipped || sgLocked.EffectiveDirection != DirLR {
		t.Fatalf("expected locked LR when AutoDirection=false, got flipped=%v dir=%v", sgLocked.AutoFlipped, sgLocked.EffectiveDirection)
	}

	// Already TD -> AutoFlipped stays false
	sgTD, _ := Compile("flowchart TD\n  A --> B", LayoutOptions{ContainerWidth: 360, AutoDirection: true})
	if sgTD.AutoFlipped || sgTD.EffectiveDirection != DirTD {
		t.Fatalf("expected AutoFlipped=false for native TD, got flipped=%v dir=%v", sgTD.AutoFlipped, sgTD.EffectiveDirection)
	}
}

func TestPeleCompatibility_DirtySyntaxAndSecurityLimits(t *testing.T) {
	// BOM + YAML frontmatter + multi-line %%{init}%% + multi-line quoted label + <br/> + safe/unsafe click links
	src := "\xef\xbb\xbf---\ntitle: 脏语法兼容测试\n---\n" +
		"%%{init: {\n  'theme': 'base',\n  'flowchart': {'curve': 'basis'}\n}}%%\n" +
		"flowchart LR\n" +
		"  A[\"第一行\n第二行\"] --> B[节点 &lt;5 µM<br/>OK]\n" +
		"  click A href \"https://asterlab.party\" \"官网\"\n" +
		"  click B href \"mailto:team@asterlab.party\"\n" +
		"  click A \"javascript:alert(1)\"\n" +
		"  click B \"data:text/html,<script>alert(1)</script>\"\n" +
		"  click A \"//evil.example/x\"\n"
	sg, err := Compile(src, LayoutOptions{})
	if err != nil {
		t.Fatalf("dirty syntax compile failed: %v", err)
	}
	if sg.Title != "脏语法兼容测试" {
		t.Fatalf("frontmatter title lost: %q", sg.Title)
	}
	if len(sg.Links) != 2 {
		t.Fatalf("expected exactly 2 safe click links, got %d: %+v", len(sg.Links), sg.Links)
	}
	if sg.Links[0].URL != "https://asterlab.party" || sg.Links[1].URL != "mailto:team@asterlab.party" {
		t.Fatalf("unexpected safe links: %+v", sg.Links)
	}

	// Verify IsSafeLinkURL exhaustively
	for _, okURL := range []string{"https://example.com/a", "http://localhost:8080", "mailto:a@b.com", "tel:+123456"} {
		if !IsSafeLinkURL(okURL) {
			t.Fatalf("expected safe URL allowed: %q", okURL)
		}
	}
	for _, badURL := range []string{"", "javascript:alert(1)", "JAVASCRIPT:x", "vbscript:x", "data:text/html,hi", "//evil.com/x", "file:///etc/passwd", "https://a\"b"} {
		if IsSafeLinkURL(badURL) {
			t.Fatalf("expected unsafe URL rejected: %q", badURL)
		}
	}

	// MaxSourceLen guard
	huge := "flowchart LR\n  A --> B\n" + strings.Repeat("  %% pad\n", 8000)
	sgHuge, errHuge := Compile(huge, LayoutOptions{MaxSourceLen: 1024})
	if !errors.Is(errHuge, ErrSourceTooLarge) || sgHuge == nil || !sgHuge.Degraded {
		t.Fatalf("expected ErrSourceTooLarge degraded SceneGraph, got err=%v", errHuge)
	}

	// MaxOutputLen SVG guard (stays valid XML)
	svgCut := sg.ToSVGWithOptions(PaletteLight(), SVGOptions{IncludeBackground: true, MaxOutputLen: 260})
	if !strings.HasSuffix(svgCut, "</svg>") {
		t.Fatalf("truncated SVG missing closing tag: %s", svgCut)
	}
	var doc any
	if err := xml.Unmarshal([]byte(svgCut), &doc); err != nil {
		t.Fatalf("truncated SVG is invalid XML: %v\n%s", err, svgCut)
	}
}
