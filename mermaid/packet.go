package mermaid

import (
	"strconv"
	"strings"
)

type packetField struct {
	startBit int
	endBit   int
	label    string
}

// compilePacket compiles `packet-beta` bit-level protocol layout grids (32 bits per row).
func compilePacket(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		fields   []packetField
		nextBit  = 0
		diags    []Diagnostic
		degraded bool
	)

	for li := 1; li < len(lines); li++ {
		s := lines[li].trim
		if s == "" {
			continue
		}
		if hasPrefixFoldASCII(s, "title ") {
			title = SanitizeLabel(s[len("title "):])
			continue
		}
		colon := strings.IndexByte(s, ':')
		if colon <= 0 {
			continue
		}
		if len(fields) >= opt.MaxNodes {
			degraded = true
			continue
		}
		rangeSpec := trimASCII(s[:colon])
		lbl := SanitizeLabel(s[colon+1:])
		var sb, eb int
		if strings.HasPrefix(rangeSpec, "+") {
			w, err := strconv.Atoi(trimASCII(rangeSpec[1:]))
			if err != nil || w <= 0 {
				continue
			}
			sb = nextBit
			eb = nextBit + w - 1
		} else if dash := strings.IndexByte(rangeSpec, '-'); dash > 0 {
			a, errA := strconv.Atoi(trimASCII(rangeSpec[:dash]))
			b, errB := strconv.Atoi(trimASCII(rangeSpec[dash+1:]))
			if errA != nil || errB != nil || b < a {
				continue
			}
			sb, eb = a, b
		} else {
			a, err := strconv.Atoi(rangeSpec)
			if err != nil || a < 0 {
				continue
			}
			sb, eb = a, a
		}
		nextBit = eb + 1
		fields = append(fields, packetField{startBit: sb, endBit: eb, label: lbl})
	}

	pad := opt.Padding
	fontSize := opt.FontSize
	if len(fields) == 0 {
		return &SceneGraph{
			Kind: DiagramPacket, Title: title,
			Width: pad*2 + 240, Height: pad*2 + 80,
			Diagnostics: diags, Degraded: degraded,
		}
	}

	const bitsPerRow = 32
	maxBit := 0
	for _, f := range fields {
		if f.endBit > maxBit {
			maxBit = f.endBit
		}
	}
	nRows := maxBit/bitsPerRow + 1
	bitW := float32(16)
	rowW := float32(bitsPerRow) * bitW
	rowH := float32(42)
	rowGap := float32(22)
	titleH := float32(0)
	if title != "" {
		titleH = 28
	}

	sceneW := pad*2 + rowW
	sceneH := pad*2 + titleH + 18 + float32(nRows)*rowH + float32(maxInt(0, nRows-1))*rowGap

	sg := &SceneGraph{
		Kind:        DiagramPacket,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Primitives:  make([]Primitive, 0, len(fields)*4+bitsPerRow+4),
		Diagnostics: diags,
		Degraded:    degraded,
	}

	if title != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: sceneW * 0.5, Y: pad + 8, Text: title,
			FontSize: fontSize + 2, LineHeight: (fontSize + 2) * 1.35,
			Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}

	topY := pad + titleH + 18
	// Bit index ticks 0, 8, 16, 24, 31 across top
	for _, b := range []int{0, 7, 8, 15, 16, 23, 24, 31} {
		tx := pad + (float32(b)+0.5)*bitW
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: tx, Y: topY - 10, Text: strconv.Itoa(b),
			FontSize: fontSize - 3, LineHeight: (fontSize - 3) * 1.2, Monospace: true,
			Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleTextMuted,
		})
	}

	for fi, f := range fields {
		role := SeriesRole(fi)
		for sb := f.startBit; sb <= f.endBit; {
			row := sb / bitsPerRow
			rowEnd := (row+1)*bitsPerRow - 1
			segEnd := f.endBit
			if segEnd > rowEnd {
				segEnd = rowEnd
			}
			colStart := sb % bitsPerRow
			colSpan := segEnd - sb + 1
			r := Rect{
				X: pad + float32(colStart)*bitW,
				Y: topY + float32(row)*(rowH+rowGap),
				W: float32(colSpan) * bitW,
				H: rowH,
			}
			nodeIdx := len(sg.Nodes)
			sg.Nodes = append(sg.Nodes, Node{ID: "pkt_" + strconv.Itoa(nodeIdx), Label: f.label, Shape: ShapeRect, Bounds: r, Fill: role})
			sg.NodeBounds = append(sg.NodeBounds, NodeHitBox{NodeIndex: nodeIdx, ID: sg.Nodes[nodeIdx].ID, Label: f.label, Bounds: r})
			sg.Primitives = append(sg.Primitives,
				Primitive{
					Kind: PrimRect, Layer: 2, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: f.label,
					X: r.X + 0.5, Y: r.Y, W: max32(1, r.W-1), H: r.H, Rx: 4, Ry: 4,
					Fill: role, Stroke: RoleCanvas, StrokeWidth: 1.2, Opacity: 0.22,
				},
				Primitive{
					Kind: PrimRect, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: f.label,
					X: r.X + 0.5, Y: r.Y, W: max32(1, r.W-1), H: r.H, Rx: 4, Ry: 4,
					Fill: RoleNone, Stroke: role, StrokeWidth: 1.3,
				},
				Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: f.label,
					X: r.X + r.W*0.5, Y: r.Y + r.H*0.5, Text: f.label,
					FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.25,
					Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
				},
			)
			sb = segEnd + 1
		}
	}

	sortPrimitivesByLayer(sg.Primitives)
	return sg
}
