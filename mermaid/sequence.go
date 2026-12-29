package mermaid

import (
	"strconv"
	"strings"
)

type seqParticipant struct {
	id      string
	label   string
	isActor bool
	boxW    float32
	centerX float32
}

type seqItemKind uint8

const (
	seqItemMessage seqItemKind = iota
	seqItemNote
	seqItemFrameStart
	seqItemFrameDivider
	seqItemFrameEnd
)

const (
	seqNoteRight uint8 = iota
	seqNoteLeft
	seqNoteOver
)

type seqItem struct {
	text       string
	textLines  []string
	frameKind  string
	textW      float32
	textH      float32
	textLH     float32
	y          float32
	h          float32
	lineNum    int32
	from       int32
	to         int32
	edgeIdx    int32
	frameIdx   int32
	kind       seqItemKind
	style      LineStyle
	arrowStart ArrowType
	arrowEnd   ArrowType
	activate   int8 // +1 activate target, -1 deactivate source
	notePos    uint8
}

type seqActivation struct {
	partIdx int
	depth   int
	startY  float32
	endY    float32
}

type seqFrame struct {
	kind      string
	label     string
	depth     int
	startY    float32
	endY      float32
	minPart   int
	maxPart   int
	dividers  []seqFrameDiv
	hasBounds bool
}

type seqFrameDiv struct {
	y     float32
	label string
}

func compileSequence(lines []sourceLine, title string, opt LayoutOptions) *SceneGraph {
	var (
		parts      = make([]seqParticipant, 0, 6)
		partMap    map[string]int
		items      = make([]seqItem, 0, len(lines))
		frames     []seqFrame
		frameStack []int
		diags      []Diagnostic
		autoNum    bool
		msgNum     int
		degraded   bool
	)

	ensurePart := func(id, label string, isActor bool, explicit bool, lineNum int) int {
		idx := -1
		if partMap != nil {
			if v, ok := partMap[id]; ok {
				idx = v
			}
		} else {
			for i := range parts {
				if parts[i].id == id {
					idx = i
					break
				}
			}
		}
		if idx >= 0 {
			if explicit {
				if label != "" {
					parts[idx].label = label
				}
				if isActor {
					parts[idx].isActor = true
				}
			}
			return idx
		}
		if len(parts) >= opt.MaxNodes {
			if !degraded {
				degraded = true
				diags = append(diags, Diagnostic{
					Line: lineNum, Severity: DiagWarning,
					Message: "参与者数量超过安全上限（" + strconv.Itoa(opt.MaxNodes) + "）",
				})
			}
			return -1
		}
		lbl := label
		if lbl == "" {
			lbl = id
		}
		idx = len(parts)
		parts = append(parts, seqParticipant{id: id, label: lbl, isActor: isActor})
		if len(parts) > 8 {
			if partMap == nil {
				partMap = make(map[string]int, len(parts)*2)
				for i := range parts {
					partMap[parts[i].id] = i
				}
			} else {
				partMap[id] = idx
			}
		}
		return idx
	}

	// Track explicit activate/deactivate commands as timeline events
	type actCmd struct {
		itemIdx int
		partIdx int
		delta   int
	}
	var actCmds []actCmd

	for li := 1; li < len(lines); li++ {
		ln := lines[li]
		s := ln.trim

		// Fast path: 90% of sequence lines are messages containing '-' (e.g. A->>B: msg).
		dash := strings.IndexByte(s, '-')
		if dash > 0 && !isSeqKeywordPrefix(s) {
			if fromID, toID, style, aStart, aEnd, actMod, msgText, ok := parseSeqMessageAt(s, dash); ok {
				if len(items) < opt.MaxEdges*2 {
					fi := ensurePart(fromID, "", false, false, ln.num)
					ti := ensurePart(toID, "", false, false, ln.num)
					if fi >= 0 && ti >= 0 {
						cleanText := SanitizeLabel(msgText)
						if autoNum {
							msgNum++
							cleanText = strconv.Itoa(msgNum) + ". " + cleanText
						}
						items = append(items, seqItem{
							kind:       seqItemMessage,
							lineNum:    int32(ln.num),
							from:       int32(fi),
							to:         int32(ti),
							text:       cleanText,
							style:      style,
							arrowStart: aStart,
							arrowEnd:   aEnd,
							activate:   int8(actMod),
						})
					}
				}
				continue
			}
		}

		if eqFoldASCII(s, "autonumber") {
			autoNum = true
			continue
		}
		if hasPrefixFoldASCII(s, "title:") || hasPrefixFoldASCII(s, "title ") {
			title = SanitizeLabel(s[6:])
			continue
		}

		// participant / actor declarations
		if hasPrefixFoldASCII(s, "participant ") || hasPrefixFoldASCII(s, "actor ") {
			isActor := hasPrefixFoldASCII(s, "actor ")
			rest := trimASCII(s[strings.IndexByte(s, ' ')+1:])
			id, lbl := parseParticipantDecl(rest)
			if id != "" {
				ensurePart(id, lbl, isActor, true, ln.num)
			}
			continue
		}

		// activate / deactivate
		if hasPrefixFoldASCII(s, "activate ") {
			id := trimASCII(s[len("activate "):])
			idx := ensurePart(id, "", false, false, ln.num)
			if idx >= 0 {
				actCmds = append(actCmds, actCmd{itemIdx: len(items), partIdx: idx, delta: +1})
			}
			continue
		}
		if hasPrefixFoldASCII(s, "deactivate ") {
			id := trimASCII(s[len("deactivate "):])
			idx := ensurePart(id, "", false, false, ln.num)
			if idx >= 0 {
				actCmds = append(actCmds, actCmd{itemIdx: len(items), partIdx: idx, delta: -1})
			}
			continue
		}

		// Frame open: alt / opt / loop / par / critical / break / rect
		if kw, rest, ok := matchSeqFrameStart(s); ok {
			if len(frameStack) < opt.MaxDepth {
				fi := len(frames)
				frames = append(frames, seqFrame{
					kind:    kw,
					label:   SanitizeLabel(rest),
					depth:   len(frameStack),
					minPart: 1 << 30,
					maxPart: -1,
				})
				frameStack = append(frameStack, fi)
				items = append(items, seqItem{kind: seqItemFrameStart, lineNum: int32(ln.num), frameKind: kw, frameIdx: int32(fi), text: SanitizeLabel(rest)})
			}
			continue
		}

		// Frame divider: else / and / option
		if kw, rest, ok := matchSeqFrameDivider(s); ok {
			if len(frameStack) > 0 {
				fi := frameStack[len(frameStack)-1]
				items = append(items, seqItem{kind: seqItemFrameDivider, lineNum: int32(ln.num), frameKind: kw, frameIdx: int32(fi), text: SanitizeLabel(rest)})
			}
			continue
		}

		// Frame close: end
		if eqFoldASCII(s, "end") {
			if len(frameStack) > 0 {
				fi := frameStack[len(frameStack)-1]
				frameStack = frameStack[:len(frameStack)-1]
				items = append(items, seqItem{kind: seqItemFrameEnd, lineNum: int32(ln.num), frameIdx: int32(fi)})
			} else {
				diags = append(diags, Diagnostic{
					Line: ln.num, Severity: DiagWarning,
					Message: "多余的 end（没有匹配的 alt/opt/loop 分组）",
				})
			}
			continue
		}

		// Note left of / right of / over
		if hasPrefixFoldASCII(s, "note ") {
			pos, p1, p2, text, ok := parseSeqNote(s[len("note "):])
			if ok {
				i1 := ensurePart(p1, "", false, false, ln.num)
				i2 := i1
				if p2 != "" {
					i2 = ensurePart(p2, "", false, false, ln.num)
				}
				if i1 >= 0 && i2 >= 0 {
					np := seqNoteOver
					if pos == "left" {
						np = seqNoteLeft
					} else if pos == "right" {
						np = seqNoteRight
					}
					items = append(items, seqItem{
						kind:    seqItemNote,
						lineNum: int32(ln.num),
						from:    int32(i1),
						to:      int32(i2),
						notePos: np,
						text:    SanitizeLabel(text),
					})
				}
			}
			continue
		}

		// Message fallback (in case participant name starts with a keyword-like word)
		if dash > 0 {
			if fromID, toID, style, aStart, aEnd, actMod, msgText, ok := parseSeqMessageAt(s, dash); ok {
				if len(items) < opt.MaxEdges*2 {
					fi := ensurePart(fromID, "", false, false, ln.num)
					ti := ensurePart(toID, "", false, false, ln.num)
					if fi >= 0 && ti >= 0 {
						cleanText := SanitizeLabel(msgText)
						if autoNum {
							msgNum++
							cleanText = strconv.Itoa(msgNum) + ". " + cleanText
						}
						items = append(items, seqItem{
							kind:       seqItemMessage,
							lineNum:    int32(ln.num),
							from:       int32(fi),
							to:         int32(ti),
							text:       cleanText,
							style:      style,
							arrowStart: aStart,
							arrowEnd:   aEnd,
							activate:   int8(actMod),
						})
					}
				}
				continue
			}
		}

		// Ignorable directives like box / create / destroy / link / properties
		if hasPrefixFoldASCII(s, "box ") || hasPrefixFoldASCII(s, "link ") || hasPrefixFoldASCII(s, "links ") ||
			hasPrefixFoldASCII(s, "create ") || hasPrefixFoldASCII(s, "destroy ") {
			continue
		}

		diags = append(diags, Diagnostic{
			Line: ln.num, Severity: DiagWarning,
			Message: "无法识别的时序图语句：" + truncateDiag(s, 40),
		})
	}

	// Layout calculation
	pad := opt.Padding
	fontSize := opt.FontSize
	headBoxH := float32(40)
	actorExtraH := float32(0)
	for i := range parts {
		_, tw, _, _ := MeasureMultiline(parts[i].label, fontSize, true, opt.Measure)
		parts[i].boxW = max32(96, tw+28)
		if parts[i].isActor {
			actorExtraH = 18
		}
	}

	// Compute horizontal gaps between adjacent participants, widening if message labels need space.
	nParts := len(parts)
	if nParts == 0 {
		return &SceneGraph{
			Kind:        DiagramSequence,
			Title:       title,
			Width:       pad * 2,
			Height:      pad * 2,
			Diagnostics: diags,
			Degraded:    degraded,
		}
	}

	var gapsBuf [8]float32
	var gaps []float32
	if nParts-1 <= len(gapsBuf) {
		gaps = gapsBuf[:maxInt(0, nParts-1)]
	} else {
		gaps = make([]float32, nParts-1)
	}
	for i := range gaps {
		gaps[i] = max32(44, (parts[i].boxW+parts[i+1].boxW)*0.5+42)
	}

	// Measure each message/note label ONCE and widen adjacent participant gaps + side margins.
	leftMargin := pad
	rightMargin := pad
	msgCount := 0
	for i := range items {
		it := &items[i]
		if it.kind == seqItemMessage || it.kind == seqItemNote {
			it.textLines, it.textW, it.textH, it.textLH = MeasureMultiline(it.text, fontSize-1, false, opt.Measure)
		}
		if it.kind == seqItemMessage {
			msgCount++
			if it.from != it.to {
				lo, hi := int(it.from), int(it.to)
				if lo > hi {
					lo, hi = hi, lo
				}
				needed := it.textW + 36
				spanW := float32(0)
				for k := lo; k < hi; k++ {
					spanW += gaps[k]
				}
				if needed > spanW {
					extra := (needed - spanW) / float32(hi-lo)
					for k := lo; k < hi; k++ {
						gaps[k] += extra
					}
				}
			} else if int(it.from) == nParts-1 {
				rightMargin = max32(rightMargin, pad+it.textW+56-parts[nParts-1].boxW*0.5)
			}
		} else if it.kind == seqItemNote {
			noteW := max32(84, it.textW+24)
			if it.notePos == seqNoteLeft && it.from == 0 {
				leftMargin = max32(leftMargin, pad+noteW+16-parts[0].boxW*0.5)
			}
			if it.notePos == seqNoteRight && int(it.from) == nParts-1 {
				rightMargin = max32(rightMargin, pad+noteW+16-parts[nParts-1].boxW*0.5)
			}
		}
	}

	curX := leftMargin + parts[0].boxW*0.5
	for i := 0; i < nParts; i++ {
		if i > 0 {
			curX += gaps[i-1]
		}
		parts[i].centerX = curX
	}

	topY := pad
	if title != "" {
		topY += 28
	}
	headerBottomY := topY + headBoxH + actorExtraH
	curY := headerBottomY + 24

	// Vertical simulation: track message Y, notes, frames, and activations.
	// Fast path: depth-1 activations (99% of diagrams) use zero heap allocations.
	var depth1Start [16]float32
	var depth1Active [16]bool
	var actStacks [][]float32
	pushAct := func(pi int, y float32) {
		if pi < len(depth1Start) && !depth1Active[pi] {
			depth1Start[pi] = y
			depth1Active[pi] = true
			return
		}
		if actStacks == nil {
			actStacks = make([][]float32, nParts)
		}
		actStacks[pi] = append(actStacks[pi], y)
	}
	popAct := func(pi int, y float32, acts *[]seqActivation) {
		if actStacks != nil && len(actStacks[pi]) > 0 {
			st := actStacks[pi]
			startY := st[len(st)-1]
			actStacks[pi] = st[:len(st)-1]
			depth := len(actStacks[pi])
			if pi < len(depth1Active) && depth1Active[pi] {
				depth++
			}
			*acts = append(*acts, seqActivation{
				partIdx: pi,
				depth:   depth,
				startY:  startY,
				endY:    max32(y, startY+14),
			})
			return
		}
		if pi < len(depth1Active) && depth1Active[pi] {
			depth1Active[pi] = false
			*acts = append(*acts, seqActivation{
				partIdx: pi,
				depth:   0,
				startY:  depth1Start[pi],
				endY:    max32(y, depth1Start[pi]+14),
			})
		}
	}

	var activations []seqActivation
	if actCount := len(actCmds) + msgCount/2; actCount > 0 {
		activations = make([]seqActivation, 0, actCount)
	}
	var activeFramesBuf [4]int
	activeFrames := activeFramesBuf[:0]

	applyActCmdsAt := func(itemIdx int, y float32) {
		for _, ac := range actCmds {
			if ac.itemIdx != itemIdx {
				continue
			}
			if ac.delta > 0 {
				pushAct(ac.partIdx, y)
			} else {
				popAct(ac.partIdx, y, &activations)
			}
		}
	}

	recordFrameSpan := func(p1, p2 int) {
		if len(activeFrames) == 0 {
			return
		}
		lo, hi := p1, p2
		if lo > hi {
			lo, hi = hi, lo
		}
		for _, fi := range activeFrames {
			if !frames[fi].hasBounds || lo < frames[fi].minPart {
				frames[fi].minPart = lo
			}
			if !frames[fi].hasBounds || hi > frames[fi].maxPart {
				frames[fi].maxPart = hi
			}
			frames[fi].hasBounds = true
		}
	}

	for idx := range items {
		it := &items[idx]
		if len(actCmds) > 0 {
			applyActCmdsAt(idx, curY)
		}
		switch it.kind {
		case seqItemFrameStart:
			frames[it.frameIdx].startY = curY
			activeFrames = append(activeFrames, int(it.frameIdx))
			it.y = curY
			curY += 28

		case seqItemFrameDivider:
			frames[it.frameIdx].dividers = append(frames[it.frameIdx].dividers, seqFrameDiv{
				y:     curY,
				label: it.text,
			})
			it.y = curY
			curY += 24

		case seqItemFrameEnd:
			frames[it.frameIdx].endY = curY + 6
			if len(activeFrames) > 0 {
				activeFrames = activeFrames[:len(activeFrames)-1]
			}
			it.y = curY
			curY += 16

		case seqItemNote:
			nh := max32(28, it.textH+14)
			it.y = curY
			it.h = nh
			recordFrameSpan(int(it.from), int(it.to))
			curY += nh + 14

		case seqItemMessage:
			recordFrameSpan(int(it.from), int(it.to))
			if it.from == it.to {
				y := curY + max32(12, it.textH*0.5)
				it.y = y
				it.h = 28
				curY = y + 40
			} else {
				y := curY + max32(14, it.textH+4)
				it.y = y
				if it.activate > 0 {
					pushAct(int(it.to), y)
				} else if it.activate < 0 {
					popAct(int(it.from), y, &activations)
				}
				curY = y + 26
			}
		}
	}
	if len(actCmds) > 0 {
		applyActCmdsAt(len(items), curY)
	}

	// Close any unclosed activations or frames cleanly.
	if actStacks != nil {
		for pi := 0; pi < nParts; pi++ {
			for len(actStacks[pi]) > 0 {
				popAct(pi, curY, &activations)
			}
		}
	}
	limit := nParts
	if limit > len(depth1Active) {
		limit = len(depth1Active)
	}
	for pi := 0; pi < limit; pi++ {
		if depth1Active[pi] {
			popAct(pi, curY, &activations)
		}
	}
	for _, fi := range activeFrames {
		frames[fi].endY = curY + 4
	}

	lifelineBottomY := curY + 14
	footerTopY := lifelineBottomY
	sceneW := parts[nParts-1].centerX + parts[nParts-1].boxW*0.5 + rightMargin
	sceneH := footerTopY + headBoxH + actorExtraH + pad

	// Emit SceneGraph primitives strictly in Layer order (0 -> 1 -> 2 -> 3 -> 4)
	// so zero sorting copies occur.
	estPrims := nParts*5 + msgCount*3 + len(frames)*4 + len(activations)
	if title != "" {
		estPrims++
	}
	sg := &SceneGraph{
		Kind:        DiagramSequence,
		Title:       title,
		Width:       sceneW,
		Height:      sceneH,
		Nodes:       make([]Node, nParts),
		Edges:       make([]Edge, 0, msgCount),
		NodeBounds:  make([]NodeHitBox, nParts),
		Primitives:  make([]Primitive, 0, estPrims),
		Diagnostics: diags,
		Degraded:    degraded,
	}

	// Layer 0: Control frames
	for fi, f := range frames {
		if f.endY <= f.startY {
			continue
		}
		lo, hi := f.minPart, f.maxPart
		if !f.hasBounds {
			lo, hi = 0, nParts-1
		}
		inset := float32(f.depth) * 8
		fx0 := max32(pad*0.5, parts[lo].centerX-parts[lo].boxW*0.5-12+inset)
		fx1 := min32(sceneW-pad*0.5, parts[hi].centerX+parts[hi].boxW*0.5+12-inset)
		if fx1-fx0 < 120 {
			fx1 = fx0 + 120
		}
		fr := Rect{X: fx0, Y: f.startY, W: fx1 - fx0, H: f.endY - f.startY}
		sg.Subgraphs = append(sg.Subgraphs, Subgraph{
			ID: "frame_" + strconv.Itoa(fi), Label: f.kind + " " + f.label, Bounds: fr, Depth: f.depth,
		})
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimRect, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
			X: fr.X, Y: fr.Y, W: fr.W, H: fr.H, Rx: 8, Ry: 8,
			Fill: RoleSubgraphFill, Stroke: RoleBorder, StrokeWidth: 1.1, Opacity: 0.72,
		})
		tagW, _ := opt.Measure(f.kind, fontSize-2, true)
		tagW = max32(42, tagW+18)
		tagH := float32(20)
		sg.Primitives = append(sg.Primitives,
			Primitive{
				Kind: PrimPolygon, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
				Points: []Point{
					{X: fr.X, Y: fr.Y},
					{X: fr.X + tagW, Y: fr.Y},
					{X: fr.X + tagW, Y: fr.Y + tagH - 6},
					{X: fr.X + tagW - 6, Y: fr.Y + tagH},
					{X: fr.X, Y: fr.Y + tagH},
				},
				Fill: RoleSurface, Stroke: RoleBorder, StrokeWidth: 1.0,
			},
			Primitive{
				Kind: PrimText, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
				X: fr.X + tagW*0.5 - 2, Y: fr.Y + tagH*0.5,
				Text: f.kind, FontSize: fontSize - 2, LineHeight: (fontSize - 2) * 1.3,
				Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RolePrimary,
			},
		)
		if f.label != "" {
			lbl := "[" + f.label + "]"
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimText, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
				X: fr.X + tagW + 10, Y: fr.Y + tagH*0.5,
				Text: lbl, FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
				Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleTextMuted,
			})
		}
		for _, div := range f.dividers {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimLine, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
				X: fr.X, Y: div.y, X2: fr.X + fr.W, Y2: div.y,
				Stroke: RoleBorder, StrokeWidth: 1.0, LineStyle: LineDashed,
			})
			if div.label != "" {
				dl := "[" + div.label + "]"
				sg.Primitives = append(sg.Primitives, Primitive{
					Kind: PrimText, Layer: 0, NodeIndex: -1, EdgeIndex: -1,
					X: fr.X + 10, Y: div.y + 12, Text: dl,
					FontSize: fontSize - 1.5, LineHeight: (fontSize - 1.5) * 1.3,
					Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleTextMuted,
				})
			}
		}
	}

	// Layer 1: Participant dashed lifelines
	for i, p := range parts {
		topBox := Rect{X: p.centerX - p.boxW*0.5, Y: topY + actorExtraH, W: p.boxW, H: headBoxH}
		sg.Nodes[i] = Node{
			ID: p.id, Label: p.label, Shape: ShapeRect, Bounds: topBox,
			Fill: RoleSurface, Stroke: RoleBorder,
		}
		sg.NodeBounds[i] = NodeHitBox{NodeIndex: i, ID: p.id, Label: p.label, Bounds: topBox}
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimLine, Layer: 1, NodeIndex: i, EdgeIndex: -1, NodeID: p.id,
			X: p.centerX, Y: headerBottomY, X2: p.centerX, Y2: lifelineBottomY,
			Stroke: RoleBorder, StrokeWidth: 1.2, LineStyle: LineDashed,
		})
	}

	// Layer 2: Activation bars + message connectors & arrowheads
	for _, act := range activations {
		x := parts[act.partIdx].centerX - 5 + float32(act.depth)*4
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimRect, Layer: 2, NodeIndex: act.partIdx, EdgeIndex: -1, NodeID: parts[act.partIdx].id,
			X: x, Y: act.startY, W: 10, H: act.endY - act.startY, Rx: 3, Ry: 3,
			Fill: RoleSurface, Stroke: RolePrimary, StrokeWidth: 1.3,
		})
	}

	ptSlab := make([]Point, 0, msgCount*6)
	for idx := range items {
		it := &items[idx]
		if it.kind != seqItemMessage {
			continue
		}
		edgeIdx := len(sg.Edges)
		it.edgeIdx = int32(edgeIdx)
		y := it.y
		fromIdx := int(it.from)
		toIdx := int(it.to)
		x1 := parts[fromIdx].centerX
		x2 := parts[toIdx].centerX
		if fromIdx == toIdx {
			loopW := float32(34)
			loopH := it.h
			base := len(ptSlab)
			ptSlab = append(ptSlab,
				Point{X: x1, Y: y},
				Point{X: x1 + loopW, Y: y},
				Point{X: x1 + loopW, Y: y + loopH},
				Point{X: x1 + 4, Y: y + loopH},
			)
			pts := ptSlab[base : base+4 : base+4]
			sg.Edges = append(sg.Edges, Edge{
				From: parts[fromIdx].id, To: parts[toIdx].id,
				FromIndex: fromIdx, ToIndex: toIdx, Label: it.text,
				Style: it.style, ArrowStart: it.arrowStart, ArrowEnd: it.arrowEnd,
				Points: pts,
			})
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimPolyline, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
				Points: pts, CornerRadius: 6, Fill: RoleNone, Stroke: RoleEdge,
				StrokeWidth: 1.5, LineStyle: it.style,
			})
			appendArrowheadSlab(&sg.Primitives, &ptSlab, Point{X: x1 + 4, Y: y + loopH}, -1, 0, it.arrowEnd, edgeIdx, RoleEdge, "")
			continue
		}

		dir := float32(1)
		if x2 < x1 {
			dir = -1
		}
		pStart := Point{X: x1 + dir*4, Y: y}
		pEnd := Point{X: x2 - dir*4, Y: y}
		base := len(ptSlab)
		ptSlab = append(ptSlab, pStart, pEnd)
		pts := ptSlab[base : base+2 : base+2]
		sg.Edges = append(sg.Edges, Edge{
			From: parts[fromIdx].id, To: parts[toIdx].id,
			FromIndex: fromIdx, ToIndex: toIdx, Label: it.text,
			Style: it.style, ArrowStart: it.arrowStart, ArrowEnd: it.arrowEnd,
			Points: pts,
		})
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimLine, Layer: 2, NodeIndex: -1, EdgeIndex: edgeIdx,
			X: pStart.X, Y: pStart.Y, X2: pEnd.X, Y2: pEnd.Y,
			Stroke: RoleEdge, StrokeWidth: 1.5, LineStyle: it.style,
		})
		if it.arrowEnd != ArrowNone {
			appendArrowheadSlab(&sg.Primitives, &ptSlab, pEnd, dir, 0, it.arrowEnd, edgeIdx, RoleEdge, "")
		}
		if it.arrowStart != ArrowNone {
			appendArrowheadSlab(&sg.Primitives, &ptSlab, pStart, -dir, 0, it.arrowStart, edgeIdx, RoleEdge, "")
		}
	}

	// Layer 3: Participant top/bottom boxes/actors + Note boxes
	for i, p := range parts {
		topBox := sg.Nodes[i].Bounds
		botBox := Rect{X: p.centerX - p.boxW*0.5, Y: footerTopY, W: p.boxW, H: headBoxH}
		if p.isActor {
			emitSeqActorGlyph(&sg.Primitives, i, p.id, p.centerX, topY+14)
			emitSeqActorGlyph(&sg.Primitives, i, p.id, p.centerX, footerTopY+14)
		} else {
			emitNodeContainer(&sg.Primitives, i, p.id, topBox, ShapeRect, RoleSurface, RoleBorder, "", "")
			emitNodeContainer(&sg.Primitives, i, p.id, botBox, ShapeRect, RoleSurface, RoleBorder, "", "")
		}
	}
	type notePlacement struct {
		rect Rect
		text string
	}
	var notePlacements []notePlacement
	for idx := range items {
		it := &items[idx]
		if it.kind != seqItemNote {
			continue
		}
		noteW := max32(84, it.textW+24)
		var nx float32
		switch it.notePos {
		case seqNoteLeft:
			nx = parts[it.from].centerX - noteW - 14
		case seqNoteRight:
			nx = parts[it.from].centerX + 14
		default:
			x1 := parts[it.from].centerX
			x2 := parts[it.to].centerX
			if x1 > x2 {
				x1, x2 = x2, x1
			}
			span := (x2 - x1) + 40
			if span > noteW {
				noteW = span
			}
			nx = (x1+x2)*0.5 - noteW*0.5
		}
		nr := Rect{X: nx, Y: it.y, W: noteW, H: it.h}
		emitNodeContainer(&sg.Primitives, -1, "", nr, ShapeNote, RoleNoteFill, RoleNoteBorder, "", "")
		notePlacements = append(notePlacements, notePlacement{rect: nr, text: it.text})
	}

	// Layer 4: Title + Participant labels + Message labels + Note labels
	if title != "" {
		sg.Primitives = append(sg.Primitives, Primitive{
			Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: -1,
			X: sceneW * 0.5, Y: pad + 6, Text: title,
			FontSize: fontSize + 2, LineHeight: (fontSize + 2) * 1.35,
			Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
		})
	}
	for i, p := range parts {
		topBox := sg.Nodes[i].Bounds
		botBox := Rect{X: p.centerX - p.boxW*0.5, Y: footerTopY, W: p.boxW, H: headBoxH}
		if p.isActor {
			lines, _, _, lh := MeasureMultiline(p.label, fontSize, true, opt.Measure)
			sg.Primitives = append(sg.Primitives,
				Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: p.id,
					X: p.centerX, Y: topY + 56, Text: p.label, Lines: lines,
					FontSize: fontSize, LineHeight: lh, Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
				},
				Primitive{
					Kind: PrimText, Layer: 4, NodeIndex: i, EdgeIndex: -1, NodeID: p.id,
					X: p.centerX, Y: footerTopY + 56, Text: p.label, Lines: lines,
					FontSize: fontSize, LineHeight: lh, Bold: true, Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
				},
			)
		} else {
			emitNodeLabel(&sg.Primitives, i, p.id, topBox, ShapeRect, p.label, fontSize, true, RoleText, "", opt.Measure)
			emitNodeLabel(&sg.Primitives, i, p.id, botBox, ShapeRect, p.label, fontSize, true, RoleText, "", opt.Measure)
		}
	}
	for idx := range items {
		it := &items[idx]
		if it.kind != seqItemMessage || it.text == "" {
			continue
		}
		edgeIdx := int(it.edgeIdx)
		y := it.y
		x1 := parts[it.from].centerX
		x2 := parts[it.to].centerX
		if it.from == it.to {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: x1 + 42, Y: y + it.h*0.5,
				Text: it.text, Lines: it.textLines, FontSize: fontSize - 1, LineHeight: it.textLH,
				Align: AlignLeft, Baseline: BaselineMiddle, Fill: RoleText,
			})
		} else {
			sg.Primitives = append(sg.Primitives, Primitive{
				Kind: PrimText, Layer: 4, NodeIndex: -1, EdgeIndex: edgeIdx,
				X: (x1 + x2) * 0.5, Y: y - it.textH*0.5 - 5,
				Text: it.text, Lines: it.textLines, FontSize: fontSize - 1, LineHeight: it.textLH,
				Align: AlignCenter, Baseline: BaselineMiddle, Fill: RoleText,
			})
		}
	}
	for _, np := range notePlacements {
		emitNodeLabel(&sg.Primitives, -1, "", np.rect, ShapeNote, np.text, fontSize-1, false, RoleText, "", opt.Measure)
	}

	sg.EdgeLinks = buildAdjacency(nParts, sg.Edges)
	return sg
}

func emitSeqActorGlyph(prims *[]Primitive, nodeIdx int, id string, cx, headY float32) {
	*prims = append(*prims,
		Primitive{Kind: PrimCircle, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: id, X: cx, Y: headY, Rx: 7, Ry: 7, Fill: RoleSurface, Stroke: RolePrimary, StrokeWidth: 1.5},
		Primitive{Kind: PrimLine, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: id, X: cx, Y: headY + 7, X2: cx, Y2: headY + 22, Stroke: RolePrimary, StrokeWidth: 1.5},
		Primitive{Kind: PrimLine, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: id, X: cx - 10, Y: headY + 13, X2: cx + 10, Y2: headY + 13, Stroke: RolePrimary, StrokeWidth: 1.5},
		Primitive{Kind: PrimLine, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: id, X: cx, Y: headY + 22, X2: cx - 8, Y2: headY + 32, Stroke: RolePrimary, StrokeWidth: 1.5},
		Primitive{Kind: PrimLine, Layer: 3, NodeIndex: nodeIdx, EdgeIndex: -1, NodeID: id, X: cx, Y: headY + 22, X2: cx + 8, Y2: headY + 32, Stroke: RolePrimary, StrokeWidth: 1.5},
	)
}

func parseParticipantDecl(rest string) (id, label string) {
	// Support `A as Alice` (case-insensitive ` as `) without allocating
	for i := 0; i+4 <= len(rest); i++ {
		if rest[i] == ' ' && (rest[i+1] == 'a' || rest[i+1] == 'A') && (rest[i+2] == 's' || rest[i+2] == 'S') && rest[i+3] == ' ' {
			id = strings.TrimSpace(rest[:i])
			label = SanitizeLabel(rest[i+4:])
			return id, label
		}
	}
	id = strings.TrimSpace(rest)
	return id, SanitizeLabel(id)
}

var seqFrameStartKWs = [...]string{"alt", "opt", "loop", "par", "critical", "break", "rect"}
var seqFrameDivKWs = [...]string{"else", "and", "option"}

func matchSeqFrameStart(s string) (kw, rest string, ok bool) {
	for _, k := range seqFrameStartKWs {
		if eqFoldASCII(s, k) {
			return k, "", true
		}
		if len(s) > len(k) && s[len(k)] == ' ' && hasPrefixFoldASCII(s, k) {
			return k, strings.TrimSpace(s[len(k)+1:]), true
		}
	}
	return "", "", false
}

func matchSeqFrameDivider(s string) (kw, rest string, ok bool) {
	for _, k := range seqFrameDivKWs {
		if eqFoldASCII(s, k) {
			return k, "", true
		}
		if len(s) > len(k) && s[len(k)] == ' ' && hasPrefixFoldASCII(s, k) {
			return k, strings.TrimSpace(s[len(k)+1:]), true
		}
	}
	return "", "", false
}

func parseSeqNote(rest string) (pos, p1, p2, text string, ok bool) {
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return "", "", "", "", false
	}
	head := strings.TrimSpace(rest[:colon])
	text = strings.TrimSpace(rest[colon+1:])
	switch {
	case hasPrefixFoldASCII(head, "right of "):
		pos = "right"
		p1 = strings.TrimSpace(head[len("right of "):])
	case hasPrefixFoldASCII(head, "left of "):
		pos = "left"
		p1 = strings.TrimSpace(head[len("left of "):])
	case hasPrefixFoldASCII(head, "over "):
		pos = "over"
		target := strings.TrimSpace(head[len("over "):])
		if comma := strings.IndexByte(target, ','); comma > 0 {
			p1 = strings.TrimSpace(target[:comma])
			p2 = strings.TrimSpace(target[comma+1:])
		} else {
			p1 = target
		}
	default:
		return "", "", "", "", false
	}
	return pos, p1, p2, text, p1 != ""
}

type seqArrowSpec struct {
	op         string
	style      LineStyle
	arrowStart ArrowType
	arrowEnd   ArrowType
}

// Ordered longest operator first.
var seqArrowSpecs = []seqArrowSpec{
	{"<<-->>", LineDashed, ArrowFilled, ArrowFilled},
	{"<<->>", LineSolid, ArrowFilled, ArrowFilled},
	{"-->>", LineDashed, ArrowNone, ArrowFilled},
	{"->>", LineSolid, ArrowNone, ArrowFilled},
	{"-->", LineDashed, ArrowNone, ArrowOpen},
	{"--x", LineDashed, ArrowNone, ArrowCross},
	{"--)", LineDashed, ArrowNone, ArrowOpen},
	{"->", LineSolid, ArrowNone, ArrowOpen},
	{"-x", LineSolid, ArrowNone, ArrowCross},
	{"-)", LineSolid, ArrowNone, ArrowOpen},
}

func isSeqKeywordPrefix(s string) bool {
	if len(s) == 0 {
		return false
	}
	switch s[0] | 0x20 {
	case 'p':
		return hasPrefixFoldASCII(s, "participant ") || hasPrefixFoldASCII(s, "par ")
	case 'a':
		return hasPrefixFoldASCII(s, "actor ") || hasPrefixFoldASCII(s, "alt ") || hasPrefixFoldASCII(s, "activate ") || hasPrefixFoldASCII(s, "and ")
	case 'n':
		return hasPrefixFoldASCII(s, "note ")
	case 'l':
		return hasPrefixFoldASCII(s, "loop ") || hasPrefixFoldASCII(s, "link ") || hasPrefixFoldASCII(s, "links ")
	case 'o':
		return hasPrefixFoldASCII(s, "opt ") || hasPrefixFoldASCII(s, "option ")
	case 'e':
		return hasPrefixFoldASCII(s, "else ")
	case 'd':
		return hasPrefixFoldASCII(s, "deactivate ") || hasPrefixFoldASCII(s, "destroy ")
	case 't':
		return hasPrefixFoldASCII(s, "title ") || hasPrefixFoldASCII(s, "title:")
	case 'c':
		return hasPrefixFoldASCII(s, "critical ") || hasPrefixFoldASCII(s, "create ")
	case 'b':
		return hasPrefixFoldASCII(s, "break ") || hasPrefixFoldASCII(s, "box ")
	case 'r':
		return hasPrefixFoldASCII(s, "rect ")
	default:
		return false
	}
}

func parseSeqMessage(s string) (fromID, toID string, style LineStyle, aStart, aEnd ArrowType, actMod int, text string, ok bool) {
	dash := strings.IndexByte(s, '-')
	if dash <= 0 {
		return "", "", LineSolid, ArrowNone, ArrowNone, 0, "", false
	}
	return parseSeqMessageAt(s, dash)
}

func parseSeqMessageAt(s string, dash int) (fromID, toID string, style LineStyle, aStart, aEnd ArrowType, actMod int, text string, ok bool) {
	head := s
	if colon := strings.IndexByte(s, ':'); colon >= 0 {
		if dash >= colon {
			return "", "", LineSolid, ArrowNone, ArrowNone, 0, "", false
		}
		head = s[:colon]
		text = trimASCII(s[colon+1:])
	}
	start := dash
	if dash >= 2 && head[dash-1] == '<' && head[dash-2] == '<' {
		start = dash - 2
	}
	tail := head[start:]
	for _, spec := range seqArrowSpecs {
		if !strings.HasPrefix(tail, spec.op) {
			continue
		}
		fromID = trimASCII(head[:start])
		after := trimASCII(tail[len(spec.op):])
		if len(after) > 0 && (after[0] == '+' || after[0] == '-') {
			if after[0] == '+' {
				actMod = +1
			} else {
				actMod = -1
			}
			after = trimASCII(after[1:])
		}
		toID = after
		if fromID == "" || toID == "" {
			return "", "", LineSolid, ArrowNone, ArrowNone, 0, "", false
		}
		return fromID, toID, spec.style, spec.arrowStart, spec.arrowEnd, actMod, text, true
	}
	return "", "", LineSolid, ArrowNone, ArrowNone, 0, "", false
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
