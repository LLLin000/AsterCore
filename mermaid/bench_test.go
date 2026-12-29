package mermaid

import (
	"strconv"
	"strings"
	"testing"
)

const benchFlowchart10Src = `flowchart LR
    A([细胞复苏]) --> B[台盼蓝计数]
    B --> C{存活率 > 90%?}
    C -->|是| D[96 孔铺板]
    C -->|否| A
    D --> E[37 °C 培养 24h]
    E --> F[梯度加药 10 µM]
    F --> G[CCK-8 孵育 2h]
    G --> H[(酶标仪读数)]
    H --> I[4PL IC50 拟合]
    I --> J([生成报告])
`

func makeFlowchart50SubgraphSrc() string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for g := 0; g < 5; g++ {
		b.WriteString("  subgraph SG")
		b.WriteString(strconv.Itoa(g))
		b.WriteString(" [阶段 ")
		b.WriteString(strconv.Itoa(g + 1))
		b.WriteString("]\n")
		base := g * 10
		for i := 0; i < 10; i++ {
			id := base + i
			b.WriteString("    N")
			b.WriteString(strconv.Itoa(id))
			b.WriteString("[步骤 ")
			b.WriteString(strconv.Itoa(id))
			b.WriteString("]\n")
			if i > 0 {
				b.WriteString("    N")
				b.WriteString(strconv.Itoa(base + i/2))
				b.WriteString(" --> N")
				b.WriteString(strconv.Itoa(id))
				b.WriteByte('\n')
			}
		}
		b.WriteString("  end\n")
		if g > 0 {
			b.WriteString("  N")
			b.WriteString(strconv.Itoa(g*10 - 1))
			b.WriteString(" -->|进入| N")
			b.WriteString(strconv.Itoa(g * 10))
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func makeSequence20Src() string {
	var b strings.Builder
	b.WriteString("sequenceDiagram\n")
	b.WriteString("  participant UI as 编辑器\n")
	b.WriteString("  participant Eng as Mermaid内核\n")
	b.WriteString("  participant GPU as 矢量画布\n")
	b.WriteString("  participant FS as 本地库\n")
	for i := 0; i < 20; i++ {
		switch i % 4 {
		case 0:
			b.WriteString("  UI->>+Eng: 编译图表 #")
		case 1:
			b.WriteString("  Eng-->>-GPU: 提交 SceneGraph #")
		case 2:
			b.WriteString("  GPU->>FS: 导出矢量图 #")
		case 3:
			b.WriteString("  FS-->>UI: 完成通知 #")
		}
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteByte('\n')
	}
	return b.String()
}

func BenchmarkMermaid_Flowchart10_Cold(b *testing.B) {
	opt := LayoutOptions{}.normalized()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sg, err := compileUncached(benchFlowchart10Src, opt, 0)
		if err != nil || sg == nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMermaid_Flowchart50_Subgraph_Cold(b *testing.B) {
	src := makeFlowchart50SubgraphSrc()
	opt := LayoutOptions{}.normalized()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sg, err := compileUncached(src, opt, 0)
		if err != nil || sg == nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMermaid_CacheHit(b *testing.B) {
	eng := NewEngine()
	if _, err := eng.Compile(benchFlowchart10Src, LayoutOptions{}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sg, err := eng.Compile(benchFlowchart10Src, LayoutOptions{})
		if err != nil || sg == nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMermaid_Sequence20_Cold(b *testing.B) {
	src := makeSequence20Src()
	opt := LayoutOptions{}.normalized()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sg, err := compileUncached(src, opt, 0)
		if err != nil || sg == nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMermaid_Flowchart500_Cold(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("flowchart TD\n")
	for i := 1; i < 500; i++ {
		sb.WriteString("  N")
		sb.WriteString(strconv.Itoa((i - 1) / 2))
		sb.WriteString(" --> N")
		sb.WriteString(strconv.Itoa(i))
		sb.WriteByte('\n')
	}
	src := sb.String()
	opt := LayoutOptions{MaxNodes: 600, MaxEdges: 1200}.normalized()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sg, err := compileUncached(src, opt, 0)
		if err != nil || sg == nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMermaid_ToSVG(b *testing.B) {
	sg, err := Compile(benchFlowchart10Src, LayoutOptions{})
	if err != nil {
		b.Fatal(err)
	}
	pal := PaletteLight()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		svg := sg.ToSVG(pal)
		if len(svg) == 0 {
			b.Fatal("empty svg")
		}
	}
}

func FuzzMermaidCompile(f *testing.F) {
	seeds := []string{
		benchFlowchart10Src,
		makeSequence20Src(),
		"stateDiagram-v2\n  [*] --> A\n  A --> [*]",
		"pie\n  \"A\" : 10\n  \"B\" : 20",
		"gantt\n  section S\n  Task : 2026-01-01, 3d",
		"mindmap\n  root((R))\n    A\n      B",
		"classDiagram\n  A <|-- B",
		"erDiagram\n  A ||--o{ B : rel",
		"timeline\n  2026 : Event",
		"xychart-beta\n  x-axis [a,b]\n  bar [1,2]",
		"quadrantChart\n  P: [0.5, 0.5]",
		"gitGraph\n  commit\n  branch dev\n  commit\n  checkout main\n  merge dev",
		"",
		"flowchart TD\n  subgraph a\n  subgraph b\n  A --> B",
		"flowchart LR\n  A[<script>alert(1)</script>] -- label --> B(((())))",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	eng := NewEngine()
	pal := PaletteDark()
	f.Fuzz(func(t *testing.T, src string) {
		sg, _ := eng.Compile(src, LayoutOptions{})
		if sg != nil {
			_ = sg.ToSVG(pal)
		}
	})
}
