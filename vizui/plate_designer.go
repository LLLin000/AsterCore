package vizui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PlateDesignerState owns SC-01 direct-manipulation plate editing state backed by
// asterdoc.PlateWellState and asterdoc.ComputeProtectedPlateLayout.
// Pinned is strictly orthogonal to GroupID/Role so any treatment, control, or blank
// well can be locked independently.
type PlateDesignerState struct {
	ID              string
	Title           string
	Format          int
	Rows            int
	Cols            int
	Direction       asterdoc.PlateLayoutDirection
	EdgeBlank       bool
	Groups          []ExperimentalGroupSpec
	Wells           map[string]asterdoc.PlateWellState
	Selected        map[string]bool
	HoveredWell     string
	Anomalies       map[string]bool
	Clipboard       []asterdoc.PlateWellState
	UndoStack       []map[string]asterdoc.PlateWellState
	RedoStack       []map[string]asterdoc.PlateWellState
	PendingDiff     *asterdoc.LayoutDiffPreview
	pendingRes      *asterdoc.PlateLayoutPlateResult
	ReadOnly        bool
	Rev             *ui.Signal[uint64]
	OnChange        func(wells []asterdoc.PlateWellState)

	// Direct-manipulation box-drag tracking
	dragActive bool
	dragR0     int
	dragC0     int
	dragR1     int
	dragC1     int
}

func NewPlateDesignerState(id, title string, format int, groups []ExperimentalGroupSpec) *PlateDesignerState {
	if format == 0 {
		format = 96
	}
	rows, cols := 8, 12
	if format == 24 {
		rows, cols = 4, 6
	} else if format == 48 {
		rows, cols = 6, 8
	} else if format == 12 {
		rows, cols = 3, 4
	}
	if strings.TrimSpace(title) == "" {
		title = fmt.Sprintf("%d-well plate", format)
	}
	return &PlateDesignerState{
		ID:        id,
		Title:     title,
		Format:    format,
		Rows:      rows,
		Cols:      cols,
		Direction: asterdoc.LayoutRowMajor,
		EdgeBlank: true,
		Groups:    append([]ExperimentalGroupSpec(nil), groups...),
		Wells:     map[string]asterdoc.PlateWellState{},
		Selected:  map[string]bool{},
		Anomalies: map[string]bool{},
		Rev:       ui.NewSignal(uint64(1)),
	}
}

func cloneWellMap(src map[string]asterdoc.PlateWellState) map[string]asterdoc.PlateWellState {
	out := make(map[string]asterdoc.PlateWellState, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func (st *PlateDesignerState) snapshotUndo() {
	st.UndoStack = append(st.UndoStack, cloneWellMap(st.Wells))
	if len(st.UndoStack) > 64 {
		st.UndoStack = st.UndoStack[len(st.UndoStack)-64:]
	}
	st.RedoStack = nil
}

func (st *PlateDesignerState) notify() {
	bumpRev(st.Rev)
	if st.OnChange != nil {
		st.OnChange(st.SortedWells())
	}
}

// SortedWells exports the canonical slice of well states for scimath / asterdoc resolution.
func (st *PlateDesignerState) SortedWells() []asterdoc.PlateWellState {
	if st == nil {
		return nil
	}
	keys := make([]string, 0, len(st.Wells))
	for k := range st.Wells {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]asterdoc.PlateWellState, 0, len(keys))
	for _, k := range keys {
		out = append(out, st.Wells[k])
	}
	return out
}

// WellCounts computes live seeded, blank, pinned, and total occupied counts.
func (st *PlateDesignerState) WellCounts() (seeded, blank, pinned, total int) {
	if st == nil {
		return 0, 0, 0, 0
	}
	for _, w := range st.Wells {
		if w.Pinned {
			pinned++
		}
		role := strings.ToLower(strings.TrimSpace(w.Role))
		if role == "" && w.GroupID == "" {
			continue
		}
		if role == "blank" || role == "edge_pbs" {
			blank++
		} else {
			seeded++
		}
	}
	return seeded, blank, pinned, seeded + blank
}

func (st *PlateDesignerState) SelectedSorted() []string {
	if st == nil {
		return nil
	}
	out := make([]string, 0, len(st.Selected))
	for k, ok := range st.Selected {
		if ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func (st *PlateDesignerState) SelectWell(coord string, additive bool) {
	if st == nil {
		return
	}
	if !additive {
		st.Selected = map[string]bool{coord: true}
	} else {
		if st.Selected == nil {
			st.Selected = map[string]bool{}
		}
		if st.Selected[coord] {
			delete(st.Selected, coord)
		} else {
			st.Selected[coord] = true
		}
	}
	bumpRev(st.Rev)
}

func (st *PlateDesignerState) SelectRow(row int, additive bool) {
	if st == nil || row < 0 || row >= st.Rows {
		return
	}
	if !additive {
		st.Selected = map[string]bool{}
	}
	for c := 0; c < st.Cols; c++ {
		st.Selected[fmt.Sprintf("%c%d", 'A'+row, c+1)] = true
	}
	bumpRev(st.Rev)
}

func (st *PlateDesignerState) SelectCol(col int, additive bool) {
	if st == nil || col < 0 || col >= st.Cols {
		return
	}
	if !additive {
		st.Selected = map[string]bool{}
	}
	for r := 0; r < st.Rows; r++ {
		st.Selected[fmt.Sprintf("%c%d", 'A'+r, col+1)] = true
	}
	bumpRev(st.Rev)
}

func (st *PlateDesignerState) selectBox(r0, c0, r1, c1 int, additive bool) {
	if r0 > r1 {
		r0, r1 = r1, r0
	}
	if c0 > c1 {
		c0, c1 = c1, c0
	}
	if !additive {
		st.Selected = map[string]bool{}
	}
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			if r >= 0 && r < st.Rows && c >= 0 && c < st.Cols {
				st.Selected[fmt.Sprintf("%c%d", 'A'+r, c+1)] = true
			}
		}
	}
}

func (st *PlateDesignerState) AssignSelectedToGroup(group ExperimentalGroupSpec) {
	if st == nil || st.ReadOnly || len(st.Selected) == 0 {
		return
	}
	st.snapshotUndo()
	role := group.Role
	if strings.TrimSpace(role) == "" {
		role = "treatment"
	}
	for coord := range st.Selected {
		cur := st.Wells[coord]
		cur.Well = coord
		cur.GroupID = group.ID
		cur.Role = role
		st.Wells[coord] = cur
	}
	st.notify()
}

func (st *PlateDesignerState) TogglePinSelected() {
	if st == nil || st.ReadOnly || len(st.Selected) == 0 {
		return
	}
	st.snapshotUndo()
	allPinned := true
	for coord := range st.Selected {
		if !st.Wells[coord].Pinned {
			allPinned = false
			break
		}
	}
	for coord := range st.Selected {
		cur := st.Wells[coord]
		cur.Well = coord
		cur.Pinned = !allPinned
		if cur.Pinned && cur.GroupID == "" && cur.Role == "" {
			delete(st.Wells, coord) // don't leave completely empty pinned shells unless assigned or explicitly pinned
			cur.Pinned = true
		}
		if cur.Pinned || cur.GroupID != "" || cur.Role != "" {
			st.Wells[coord] = cur
		}
	}
	st.notify()
}

func (st *PlateDesignerState) ClearSelected() {
	if st == nil || st.ReadOnly || len(st.Selected) == 0 {
		return
	}
	st.snapshotUndo()
	for coord := range st.Selected {
		delete(st.Wells, coord)
	}
	st.notify()
}

func (st *PlateDesignerState) CopySelected() {
	if st == nil || len(st.Selected) == 0 {
		return
	}
	st.Clipboard = nil
	for _, coord := range st.SelectedSorted() {
		if w, ok := st.Wells[coord]; ok {
			st.Clipboard = append(st.Clipboard, w)
		}
	}
	bumpRev(st.Rev)
}

func (st *PlateDesignerState) PasteToSelected() {
	if st == nil || st.ReadOnly || len(st.Clipboard) == 0 || len(st.Selected) == 0 {
		return
	}
	st.snapshotUndo()
	targets := st.SelectedSorted()
	for i, coord := range targets {
		src := st.Clipboard[i%len(st.Clipboard)]
		st.Wells[coord] = asterdoc.PlateWellState{
			Well:    coord,
			GroupID: src.GroupID,
			Role:    src.Role,
			Pinned:  src.Pinned,
		}
	}
	st.notify()
}

func (st *PlateDesignerState) Undo() bool {
	if st == nil || st.ReadOnly || len(st.UndoStack) == 0 {
		return false
	}
	st.RedoStack = append(st.RedoStack, cloneWellMap(st.Wells))
	st.Wells = st.UndoStack[len(st.UndoStack)-1]
	st.UndoStack = st.UndoStack[:len(st.UndoStack)-1]
	st.notify()
	return true
}

func (st *PlateDesignerState) Redo() bool {
	if st == nil || st.ReadOnly || len(st.RedoStack) == 0 {
		return false
	}
	st.UndoStack = append(st.UndoStack, cloneWellMap(st.Wells))
	st.Wells = st.RedoStack[len(st.RedoStack)-1]
	st.RedoStack = st.RedoStack[:len(st.RedoStack)-1]
	st.notify()
	return true
}

// PreviewAutoFill computes a non-destructive protected layout diff preview.
func (st *PlateDesignerState) PreviewAutoFill(groups []asterdoc.PlateLayoutGroupSpec) asterdoc.LayoutDiffPreview {
	if st == nil {
		return asterdoc.LayoutDiffPreview{}
	}
	var pins []asterdoc.PlateWellState
	for _, w := range st.SortedWells() {
		if w.Pinned {
			pins = append(pins, w)
		}
	}
	res, diff := asterdoc.ComputeProtectedPlateLayout(asterdoc.ProtectedPlateSpec{
		Format:        st.Format,
		Groups:        groups,
		Direction:     st.Direction,
		EdgeBlank:     st.EdgeBlank,
		PinnedWells:   pins,
		PreviousWells: st.SortedWells(),
	})
	st.PendingDiff = &diff
	st.pendingRes = &res
	bumpRev(st.Rev)
	return diff
}

// ApplyAutoFill commits the previewed protected layout while preserving all pinned wells.
func (st *PlateDesignerState) ApplyAutoFill() {
	if st == nil || st.ReadOnly || st.pendingRes == nil {
		return
	}
	st.snapshotUndo()
	next := map[string]asterdoc.PlateWellState{}
	// First keep pinned wells from PendingDiff
	if st.PendingDiff != nil {
		for _, pw := range st.PendingDiff.PreservedPinned {
			next[pw.Well] = pw
		}
	}
	for gid, ws := range st.pendingRes.Groups {
		for _, coord := range ws {
			if cur, exists := next[coord]; exists && cur.Pinned {
				continue
			}
			next[coord] = asterdoc.PlateWellState{
				Well:    coord,
				GroupID: gid,
				Role:    st.pendingRes.Roles[coord],
				Pinned:  false,
			}
		}
	}
	st.Wells = next
	st.PendingDiff = nil
	st.pendingRes = nil
	st.notify()
}

func (st *PlateDesignerState) CancelAutoFill() {
	if st == nil {
		return
	}
	st.PendingDiff = nil
	st.pendingRes = nil
	bumpRev(st.Rev)
}

func (st *PlateDesignerState) ToggleAnomaly(coord string) {
	if st == nil {
		return
	}
	if st.Anomalies == nil {
		st.Anomalies = map[string]bool{}
	}
	if st.Anomalies[coord] {
		delete(st.Anomalies, coord)
	} else {
		st.Anomalies[coord] = true
	}
	bumpRev(st.Rev)
}

// RenderPlateDesigner renders the standalone SC-01 direct-manipulation plate editor.
func RenderPlateDesigner(tok tokens.Tokens, st *PlateDesignerState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Key("sc01-plate-root:" + st.ID).Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		renderPlateInner(tok, st, mobile)
	})
}

func renderPlateInner(tok tokens.Tokens, st *PlateDesignerState, mobile bool) {
	if st == nil {
		return
	}
	wave1Show(st.Rev, func() {
		groupMap := map[string]ExperimentalGroupSpec{}
		for i, g := range st.Groups {
			gCopy := g
			if gCopy.ColorIdx == 0 && i > 0 {
				gCopy.ColorIdx = i
			}
			groupMap[g.ID] = gCopy
		}

		seeded, blank, pinned, occupied := st.WellCounts()
		title := strings.TrimSpace(st.Title)
		if title == "" {
			title = fmt.Sprintf("%d-well plate", st.Format)
		}

		// Clean Scientific Editorial header (zero developer IDs or jargon)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextSection)),
				s.FontWeight(s.Bold),
				s.TextColor(tok.Text),
			)
			if st.EdgeBlank && !mobile {
				ui.Text("外圈未分配").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			}
			ui.Spacer()
			ui.Text(fmt.Sprintf("%d 含细胞 · %d 空白 · %d/%d 已用", seeded, blank, occupied, st.Rows*st.Cols)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
			if !st.ReadOnly {
				wave1Pill(tok, "自动排布", st.PendingDiff != nil, func() {
					var specs []asterdoc.PlateLayoutGroupSpec
					for _, g := range st.Groups {
						if strings.EqualFold(g.Role, "blank") {
							continue
						}
						specs = append(specs, asterdoc.PlateLayoutGroupSpec{
							ID:         g.ID,
							Role:       g.Role,
							Replicates: g.PlannedWells(),
						})
					}
					st.PreviewAutoFill(specs)
				})
				if len(st.UndoStack) > 0 {
					wave1Pill(tok, "撤销", false, func() { st.Undo() })
				}
				if len(st.RedoStack) > 0 {
					wave1Pill(tok, "重做", false, func() { st.Redo() })
				}
			}
		})

		// Interactive plate canvas: click well, drag box, Ctrl+click multi-select, clickable row/col headers
		const padL, padT, padR, padB float32 = 28, 22, 8, 8
		gridH := float32(236)
		if mobile {
			gridH = 192
		}
		var gridRect ui.Rect
		canvasAttrs := []s.Attr{
			s.Width(s.Fill),
			s.Height(gridH),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		}
		if !mobile {
			canvasAttrs = append(canvasAttrs, s.MaxWidth(520))
		}
		canvas := ui.Box().Style(canvasAttrs...).Draw(func(p *ui.Painter, r ui.Rect) {
			gridRect = r
			innerW := r.W - padL - padR
			innerH := r.H - padT - padB
			if innerW <= 0 || innerH <= 0 {
				return
			}
			cellW := innerW / float32(st.Cols)
			cellH := innerH / float32(st.Rows)
			wellR := cellW * 0.34
			if cellH*0.34 < wellR {
				wellR = cellH * 0.34
			}
			if wellR < 4.5 {
				wellR = 4.5
			}

			hovR, hovC := -1, -1
			if len(st.HoveredWell) >= 2 {
				rr := int(st.HoveredWell[0] - 'A')
				cc := 0
				validCoord := rr >= 0 && rr < st.Rows
				for _, ch := range st.HoveredWell[1:] {
					if ch < '0' || ch > '9' {
						validCoord = false
						break
					}
					cc = cc*10 + int(ch-'0')
				}
				if validCoord && cc >= 1 && cc <= st.Cols {
					hovR, hovC = rr, cc-1
				}
			}

			// Whisper-thin crosshair intersecting at hovered well (behind wells for crisp contrast)
			if hovR >= 0 && hovC >= 0 {
				hx := r.X + padL + (float32(hovC)+0.5)*cellW
				hy := r.Y + padT + (float32(hovR)+0.5)*cellH
				p.Line(r.X+padL, hy, r.X+padL+innerW, hy, 1, tok.Line2)
				p.Line(hx, r.Y+padT, hx, r.Y+padT+innerH, 1, tok.Line2)
			}

			// Column headers (clickable)
			for c := 0; c < st.Cols; c++ {
				lbl := fmt.Sprintf("%d", c+1)
				hdrColor := tok.TextMuted
				hdrWeight := s.Regular
				if c == hovC {
					hdrColor = tok.Text
					hdrWeight = s.Semibold
				}
				ts := p.ShapeText(lbl, s.Of(s.FontSize(float32(tok.TextMeta)), s.FontWeight(hdrWeight)), 0)
				cx := r.X + padL + (float32(c)+0.5)*cellW - float32(ts.Width)*0.5
				p.Text(ts, cx, r.Y+float32(tok.Spacing4), hdrColor)
			}
			// Row headers (clickable)
			for rw := 0; rw < st.Rows; rw++ {
				lbl := fmt.Sprintf("%c", 'A'+rw)
				hdrColor := tok.TextMuted
				hdrWeight := s.Regular
				if rw == hovR {
					hdrColor = tok.Text
					hdrWeight = s.Semibold
				}
				ts := p.ShapeText(lbl, s.Of(s.FontSize(float32(tok.TextMeta)), s.FontWeight(hdrWeight)), 0)
				cy := r.Y + padT + (float32(rw)+0.5)*cellH - float32(ts.Height)*0.5
				p.Text(ts, r.X+float32(tok.Spacing8), cy, hdrColor)
			}

			for rw := 0; rw < st.Rows; rw++ {
				for c := 0; c < st.Cols; c++ {
					coord := fmt.Sprintf("%c%d", 'A'+rw, c+1)
					cx := r.X + padL + (float32(c)+0.5)*cellW
					cy := r.Y + padT + (float32(rw)+0.5)*cellH
					wr := ui.Rect{X: cx - wellR, Y: cy - wellR, W: wellR * 2, H: wellR * 2}
					ws, ok := st.Wells[coord]
					if ok && (ws.GroupID != "" || ws.Role != "") {
						colorIdx := 0
						if g, gok := groupMap[ws.GroupID]; gok {
							colorIdx = g.ColorIdx
						}
						col := wave1GroupSwatch(tok, ws.Role, colorIdx)
						p.Fill(wr, col, wellR)
					} else {
						p.Fill(wr, tok.Surface, wellR)
						p.Border(wr, tok.BorderSubtle, 1, wellR)
					}
					if ws.Pinned {
						p.Border(ui.Rect{X: wr.X - 2, Y: wr.Y - 2, W: wr.W + 4, H: wr.H + 4}, tok.Text.Alpha(0.72), 1.4, wellR+2)
						p.Fill(ui.Rect{X: cx + wellR - 4, Y: cy - wellR - 1, W: 5, H: 5}, tok.Text, 2.5)
					}
					if st.Anomalies[coord] {
						p.Line(wr.X+2, wr.Y+2, wr.X+wr.W-2, wr.Y+wr.H-2, 1.8, tok.Danger)
						p.Line(wr.X+wr.W-2, wr.Y+2, wr.X+2, wr.Y+wr.H-2, 1.8, tok.Danger)
					}
					if st.Selected[coord] {
						halo := ui.Rect{X: wr.X - 3, Y: wr.Y - 3, W: wr.W + 6, H: wr.H + 6}
						p.Border(halo, tok.Accent, 2, wellR+3)
					}
				}
			}

			// Active rubber-band drag box visual
			if st.dragActive {
				rMin, rMax := st.dragR0, st.dragR1
				if rMin > rMax {
					rMin, rMax = rMax, rMin
				}
				cMin, cMax := st.dragC0, st.dragC1
				if cMin > cMax {
					cMin, cMax = cMax, cMin
				}
				box := ui.Rect{
					X: r.X + padL + float32(cMin)*cellW,
					Y: r.Y + padT + float32(rMin)*cellH,
					W: float32(cMax-cMin+1) * cellW,
					H: float32(rMax-rMin+1) * cellH,
				}
				p.Fill(box, tok.Accent.Alpha(0.12), 4)
				p.Border(box, tok.Accent, 1.2, 4)
			}
		})

		canvas.OnPointer(func(ev ui.PointerEvent) {
			if gridRect.W <= 0 {
				return
			}
			innerW := gridRect.W - padL - padR
			innerH := gridRect.H - padT - padB
			cellW := innerW / float32(st.Cols)
			cellH := innerH / float32(st.Rows)
			relX := ev.X - (gridRect.X + padL)
			relY := ev.Y - (gridRect.Y + padT)
			col := int(relX / cellW)
			row := int(relY / cellH)
			additive := (ev.Mods & (ui.Ctrl | ui.Super)) != 0

			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				// Header click: row header (left gutter) or column header (top gutter)
				if relX < 0 && row >= 0 && row < st.Rows {
					st.SelectRow(row, additive)
					return
				}
				if relY < 0 && col >= 0 && col < st.Cols {
					st.SelectCol(col, additive)
					return
				}
				if row >= 0 && row < st.Rows && col >= 0 && col < st.Cols {
					st.dragActive = true
					st.dragR0, st.dragC0 = row, col
					st.dragR1, st.dragC1 = row, col
					coord := fmt.Sprintf("%c%d", 'A'+row, col+1)
					st.HoveredWell = coord
					st.SelectWell(coord, additive)
				}
			case ui.PointerMove:
				prev := st.HoveredWell
				next := ""
				if row >= 0 && row < st.Rows && col >= 0 && col < st.Cols {
					next = fmt.Sprintf("%c%d", 'A'+row, col+1)
				}
				st.HoveredWell = next
				if st.dragActive && next != "" {
					st.dragR1, st.dragC1 = row, col
					st.selectBox(st.dragR0, st.dragC0, st.dragR1, st.dragC1, additive)
					bumpRev(st.Rev)
				} else if prev != next {
					bumpRev(st.Rev)
				}
			case ui.PointerRelease:
				if st.dragActive {
					st.dragActive = false
					bumpRev(st.Rev)
				}
			}
		})

		// Contextual selection bar: appears ONLY when wells are selected
		if len(st.Selected) > 0 {
			sel := st.SelectedSorted()
			ui.Row().Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.RecessedWell),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Text(fmt.Sprintf("已选 %d 孔 (%s)", len(sel), sel[0])).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				if !st.ReadOnly {
					hasBlankGroup := false
					for _, grp := range st.Groups {
						g := grp
						if strings.EqualFold(g.Role, "blank") || strings.EqualFold(g.ID, "blank") {
							hasBlankGroup = true
						}
						lbl := g.Name
						if lbl == "" {
							lbl = g.ID
						}
						wave1Pill(tok, lbl, false, func() { st.AssignSelectedToGroup(g) })
					}
					if !hasBlankGroup {
						wave1Pill(tok, "Blank", false, func() {
							st.AssignSelectedToGroup(ExperimentalGroupSpec{ID: "blank", Name: "Blank", Role: "blank"})
						})
					}
					wave1Pill(tok, "锁定/解锁", false, st.TogglePinSelected)
					wave1Pill(tok, "复制", false, st.CopySelected)
					if len(st.Clipboard) > 0 {
						wave1Pill(tok, "粘贴", false, st.PasteToSelected)
					}
					wave1Pill(tok, "清除", false, st.ClearSelected)
				} else {
					wave1Pill(tok, "标记/取消异常孔", false, func() {
						for _, c := range sel {
							st.ToggleAnomaly(c)
						}
					})
				}
			})
		}

		// Opt-in Auto-Fill Diff Preview callout
		RenderPlateDiffBanner(tok, st.PendingDiff, st.ApplyAutoFill, st.CancelAutoFill)

		// Reserved hover HUD footer slot (prevents vertical layout jitter when hovering wells)
		insp := ""
		if st.HoveredWell != "" {
			ws, ok := st.Wells[st.HoveredWell]
			if ok && (ws.GroupID != "" || ws.Role != "") {
				gName := ws.GroupID
				if g, gok := groupMap[ws.GroupID]; gok && g.Name != "" {
					gName = g.Name
				}
				lockTag := ""
				if ws.Pinned {
					lockTag = " · 已锁定"
				}
				insp = fmt.Sprintf("当前孔位 %s · %s (%s)%s", st.HoveredWell, gName, ws.Role, lockTag)
			} else {
				insp = fmt.Sprintf("当前孔位 %s · 空孔", st.HoveredWell)
			}
		} else if pinned > 0 {
			insp = fmt.Sprintf("已锁定 %d 孔 · 自动排布仅填充剩余空闲孔位", pinned)
		}
		ui.Row().Style(s.Width(s.Fill), s.MinHeight(float32(tok.Spacing24)), s.Align(s.Center)).Children(func() {
			if insp != "" {
				ui.Text(insp).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
			}
		})
	})
}

// RenderPlateDiffBanner renders a production LayoutDiffPreview banner showing
// preserved pins, additions, moves, removals, and conflict badges with Confirm/Cancel controls.
func RenderPlateDiffBanner(tok tokens.Tokens, diff *asterdoc.LayoutDiffPreview, onApply, onCancel func()) {
	if diff == nil {
		return
	}
	bg, bd := tok.AccentSoftBg, tok.Accent.Alpha(0.35)
	if diff.HasConflict {
		bg, bd = tok.WarningBg, tok.Warning.Alpha(0.45)
	}
	addedCnt := len(diff.Added)
	if addedCnt == 0 {
		for _, ws := range diff.AutoAssigned {
			addedCnt += len(ws)
		}
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(bd),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			summary := fmt.Sprintf("排布差异预览：保留锁定 %d · 新增 %d · 移动 %d · 移除 %d",
				len(diff.PreservedPinned), addedCnt, len(diff.Moved), len(diff.Removed))
			ui.Text(summary).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.Grow(1))
			if onApply != nil {
				wave1PillKey(tok, "plate-diff-apply", "确认应用", true, onApply)
			}
			if onCancel != nil {
				wave1PillKey(tok, "plate-diff-cancel", "取消", false, onCancel)
			}
		})
		if diff.HasConflict {
			var conflicts []string
			for gid, over := range diff.OverPinnedByGroup {
				if over > 0 {
					conflicts = append(conflicts, fmt.Sprintf("%s 超额锁定 +%d", gid, over))
				}
			}
			for gid, unplaced := range diff.UnplacedByGroup {
				if unplaced > 0 {
					conflicts = append(conflicts, fmt.Sprintf("%s 未排入 %d", gid, unplaced))
				}
			}
			sort.Strings(conflicts)
			detail := "存在容量或锁定冲突（锁定孔保持不动）"
			if len(conflicts) > 0 {
				detail += "：" + strings.Join(conflicts, " · ")
			}
			ui.Text(detail).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
		}
	})
}
