package vizui

import (
	"fmt"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Wave1Lifecycle int

const (
	W1StateBlank Wave1Lifecycle = iota
	W1StateEditing
	W1StateReading
	W1StateRun
)

type Wave1StorybookState struct {
	Rev                 *ui.Signal[uint64]
	Lifecycle           Wave1Lifecycle
	BioN, Tech          int
	GroupCount          int
	CellCount           int // 0 => Draft Waiting for Count; e.g. 100 => 1.0x10^6 cells/mL
	Selected            map[string]bool
	Pinned              map[string]bool
	Anomalies           map[string]bool
	ActiveTool          string
	SimpleDilutionError bool
	ShowDiff            bool
	ShowBrowser         bool
}

func NewWave1StorybookState() *Wave1StorybookState {
	return &Wave1StorybookState{
		Rev:        ui.NewSignal(uint64(1)),
		Lifecycle:  W1StateEditing,
		BioN:       3,
		Tech:       2,
		GroupCount: 4,
		ActiveTool: "Box",
		Selected:   map[string]bool{"B5": true, "B6": true},
		Pinned:     map[string]bool{"B2": true, "B3": true, "B4": true},
		Anomalies:  map[string]bool{},
	}
}

func (st *Wave1StorybookState) bump() {
	if st != nil && st.Rev != nil {
		st.Rev.Set(st.Rev.Peek() + 1)
	}
}
func w1Reactive(st *Wave1StorybookState, body func()) {
	if st == nil || st.Rev == nil {
		body()
		return
	}
	ui.Show(func() bool { return st.Rev.Get()%2 == 0 }, body, body)
}
func (st *Wave1StorybookState) CellWells() int { return st.GroupCount * st.BioN * st.Tech }
func (st *Wave1StorybookState) Units() int     { return st.GroupCount * st.BioN }
func (st *Wave1StorybookState) Occupied() int  { return st.CellWells() + len(st.Pinned) }
func (st *Wave1StorybookState) EnterCellCount(n int) {
	st.CellCount = n
	st.Lifecycle = W1StateRun
	st.bump()
}

func w1WellGroupAt(st *Wave1StorybookState, row, col int) (tone int, occupied bool, label string) {
	coord := fmt.Sprintf("%c%d", 'A'+row, col+1)
	if st.Pinned[coord] {
		return 0, true, "Blank"
	}
	// 24 cell wells in inner ring (B..E, col 2..11): 6 wells per group x 4 groups.
	// Row B (row 1): B5..B10 (col 4..9) -> Group 1
	// Row C (row 2): C2..C7 (col 1..6) -> Group 2
	// Row D (row 3): D2..D7 (col 1..6) -> Group 3
	// Row E (row 4): E2..E7 (col 1..6) -> Group 4
	if row == 1 && col >= 4 && col <= 9 && st.GroupCount >= 1 {
		return 0, true, "G1"
	}
	if row >= 2 && row <= 4 && col >= 1 && col <= 6 {
		g := row - 1
		if g < st.GroupCount {
			return g, true, fmt.Sprintf("G%d", g+1)
		}
	}
	return 0, false, ""
}

func w1Button(tok tokens.Tokens, label string, active bool, fn func()) {
	bg, bd, tc := tok.Surface, tok.BorderSubtle, tok.Text
	if active {
		bg, bd, tc = tok.Elevated, tok.Accent, tok.Accent
	}
	b := ui.Button(label).Style(
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.BorderWidth(1),
		s.BorderColor(bd),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(bg),
		s.TextColor(tc),
		s.FontSize(float32(tok.TextMeta)),
		s.FontWeight(s.Medium),
	)
	if fn != nil {
		b.OnClick(fn)
	}
}

func w1SectionHead(tok tokens.Tokens, title, meta string) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text(title).Style(
			s.FontSize(float32(tok.TextSection)),
			s.FontWeight(s.Semibold),
			s.TextColor(tok.Text),
		)
		ui.Spacer()
		if meta != "" {
			ui.Text(meta).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		}
	})
}

func w1Hairline(tok tokens.Tokens) {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
}

func w1Pill(tok tokens.Tokens, text string, bg, bd, fg s.Color) {
	ui.Row().Style(
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(float32(tok.PillRadius)),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(bd),
		s.Align(s.Center),
	).Children(func() {
		ui.Text(text).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Medium),
			s.FontFeatures("tnum"),
			s.TextColor(fg),
		)
	})
}

// RenderWave1GroupsComponent renders SC-07 with explicit separation of independent biological
// units (bio_n) and technical replicates, in a single hairline-separated editorial container.
func RenderWave1GroupsComponent(tok tokens.Tokens, st *Wave1StorybookState, mode string, mobile bool) ui.Element {
	return ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w1Reactive(st, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				w1SectionHead(tok, "SC-07 · Experimental groups", fmt.Sprintf("%d independent units · %d cell wells · 3 Blank", st.Units(), st.CellWells()))
				ui.Column().Style(
					s.Width(s.Fill),
					s.Radius(float32(tok.PanelRadius)),
					s.Background(tok.Surface),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Gap(float32(tok.Spacing4)),
				).Children(func() {
					if st.Lifecycle == W1StateBlank {
						ui.Text("Blank groups block — click Add Group to define independent units (bio_n) and technical replicates.").Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
						)
						return
					}
					if mobile {
						for i := 0; i < st.GroupCount; i++ {
							idx := i
							ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(plateGroupColor(tok, idx)))
									ui.Text(fmt.Sprintf("Group %02d · Treatment", idx+1)).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
									ui.Spacer()
									ui.Text(fmt.Sprintf("%d wells", st.BioN*st.Tech)).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
								})
								ui.Text(fmt.Sprintf("Independent bio_n = %d  ·  tech = %d", st.BioN, st.Tech)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
							})
							w1Hairline(tok)
						}
						ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(tok.Elevated), s.BorderWidth(1.5), s.BorderColor(tok.Text))
							ui.Text("Blank (No-cell) · B2:B4 Pinned").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
							ui.Spacer()
							ui.Text(fmt.Sprintf("%d wells", len(st.Pinned))).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
						})
						return
					}
					// Column header row (desktop)
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("Group / Role").Style(s.Grow(1), s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Text("Independent Units").Style(s.Width(116), s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Text("Tech Reps").Style(s.Width(76), s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Text("Wells").Style(s.Width(52), s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
					w1Hairline(tok)
					for i := 0; i < st.GroupCount; i++ {
						idx := i
						ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(plateGroupColor(tok, idx)))
								ui.Text(fmt.Sprintf("Group %02d", idx+1)).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
								ui.Text("Treatment").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							})
							ui.Text(fmt.Sprintf("bio_n = %d", st.BioN)).Style(s.Width(116), s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Text))
							ui.Text(fmt.Sprintf("tech = %d", st.Tech)).Style(s.Width(76), s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Text))
							ui.Text(fmt.Sprintf("%d", st.BioN*st.Tech)).Style(s.Width(52), s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
						})
						w1Hairline(tok)
					}
					// Explicit pinned Blank row
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(tok.Elevated), s.BorderWidth(1.5), s.BorderColor(tok.Text))
							ui.Text("Blank (No-cell)").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
							ui.Text("B2:B4 · Pinned").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
						ui.Text("—").Style(s.Width(116), s.FontSize(float32(tok.TextData)), s.TextColor(tok.TextMuted))
						ui.Text("3 wells").Style(s.Width(76), s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Text))
						ui.Text(fmt.Sprintf("%d", len(st.Pinned))).Style(s.Width(52), s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
					})
				})
			})
		})
	})
}

// RenderWave1PlateComponent renders SC-01 96-well plate with true painted circular wells,
// perimeter empty rings, pinned B2:B4 markers, and 9 direct-manipulation operations.
func RenderWave1PlateComponent(tok tokens.Tokens, st *Wave1StorybookState, mode string, density string, mobile bool) ui.Element {
	return ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w1Reactive(st, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				w1SectionHead(tok, "SC-01 · 96-well plate (plate-01)", fmt.Sprintf("%d units · %d cell wells · 3 Blank · %d occupied", st.Units(), st.CellWells(), st.Occupied()))

				if density == "Micro" {
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						for idx := 0; idx < 4; idx++ {
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(plateGroupColor(tok, idx)))
						}
						ui.Text("96W · B2:B4 pinned Blank · perimeter unassigned").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Spacer()
						ui.Text(fmt.Sprintf("%d / 96", st.Occupied())).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
					})
					return
				}

				// Interaction toolbar in Editing/Run mode (never in Reading mode)
				if mode != "Reading" {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						if mode == "Run" {
							w1Pill(tok, "Locked Baseline", tok.Elevated, tok.BorderSubtle, tok.Text)
							w1Button(tok, "Mark Anomaly", st.Anomalies["C3"], func() {
								st.Anomalies["C3"] = !st.Anomalies["C3"]
								st.bump()
							})
						} else {
							for _, op := range []string{"Click", "Box", "Row/Col", "Multi", "Copy/Paste", "Auto-Fill", "Lock Pin", "Undo"} {
								tool := op
								w1Button(tok, tool, st.ActiveTool == tool, func() {
									st.ActiveTool = tool
									st.bump()
								})
							}
							ui.Spacer()
							w1Button(tok, "Increase Groups", false, func() {
								st.GroupCount++
								st.ShowDiff = true
								st.bump()
							})
						}
					})
				}

				// Real vector 96-well grid canvas
				gridH := float32(236)
				if mobile {
					gridH = 188
				}
				var gridRect ui.Rect
				const padL, padT, padR, padB float32 = 24, 20, 8, 8
				boxStyle := []s.Attr{
					s.Width(s.Fill),
					s.Height(gridH),
					s.Radius(float32(tok.PanelRadius)),
					s.Background(tok.Elevated),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
				}
				if !mobile {
					boxStyle = append(boxStyle, s.MaxWidth(520))
				}
				canvas := ui.Box().Style(boxStyle...).Draw(func(p *ui.Painter, r ui.Rect) {
					gridRect = r
					innerW := r.W - padL - padR
					innerH := r.H - padT - padB
					if innerW <= 0 || innerH <= 0 {
						return
					}
					cellW := innerW / 12
					cellH := innerH / 8
					wellR := cellW * 0.36
					if cellH*0.36 < wellR {
						wellR = cellH * 0.36
					}
					if wellR < 4 {
						wellR = 4
					}

					// Column labels 1..12
					for c := 0; c < 12; c++ {
						lbl := fmt.Sprintf("%d", c+1)
						ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
						cx := r.X + padL + (float32(c)+0.5)*cellW - float32(ts.Width)*0.5
						p.Text(ts, cx, r.Y+4, tok.TextMuted)
					}
					// Row labels A..H
					for rw := 0; rw < 8; rw++ {
						lbl := string(rune('A' + rw))
						ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
						cy := r.Y + padT + (float32(rw)+0.5)*cellH - float32(ts.Height)*0.5
						p.Text(ts, r.X+8, cy, tok.TextMuted)
					}

					for rw := 0; rw < 8; rw++ {
						for c := 0; c < 12; c++ {
							coord := fmt.Sprintf("%c%d", 'A'+rw, c+1)
							cx := r.X + padL + (float32(c)+0.5)*cellW
							cy := r.Y + padT + (float32(rw)+0.5)*cellH
							wr := ui.Rect{X: cx - wellR, Y: cy - wellR, W: wellR * 2, H: wellR * 2}

							if st.Lifecycle == W1StateBlank {
								p.Fill(wr, tok.Surface, wellR)
								p.Border(wr, tok.BorderSubtle, 1, wellR)
								continue
							}

							tone, occ, _ := w1WellGroupAt(st, rw, c)
							pinned := st.Pinned[coord]
							if pinned {
								p.Fill(wr, tok.Surface, wellR)
								p.Border(wr, tok.Text, 1.8, wellR)
								pts := p.ShapeText("P", s.FontSize(float32(tok.TextMeta-2)), 0)
								p.Text(pts, cx-float32(pts.Width)*0.5, cy-float32(pts.Height)*0.5, tok.Text)
							} else if occ {
								p.Fill(wr, plateGroupColor(tok, tone), wellR)
							} else {
								p.Fill(wr, tok.Surface, wellR)
								p.Border(wr, tok.BorderSubtle, 1, wellR)
							}

							if st.Anomalies[coord] {
								p.Border(wr, tok.Danger, 2.0, wellR)
							} else if st.Selected[coord] && mode != "Reading" {
								halo := ui.Rect{X: wr.X - 2.5, Y: wr.Y - 2.5, W: wr.W + 5, H: wr.H + 5}
								p.Border(halo, tok.Accent, 1.8, wellR+2.5)
							}
						}
					}
				})
				canvas.OnPointer(func(ev ui.PointerEvent) {
					if mode == "Reading" || ev.Kind != ui.PointerPress || ev.Button != 0 || gridRect.W <= 0 {
						return
					}
					col := int((ev.X - (gridRect.X + padL)) / ((gridRect.W - padL - padR) / 12))
					row := int((ev.Y - (gridRect.Y + padT)) / ((gridRect.H - padT - padB) / 8))
					if row >= 0 && row < 8 && col >= 0 && col < 12 {
						coord := fmt.Sprintf("%c%d", 'A'+row, col+1)
						if mode == "Run" {
							st.Anomalies[coord] = !st.Anomalies[coord]
						} else {
							st.Selected[coord] = !st.Selected[coord]
						}
						st.bump()
					}
				})

				// Legend & mode caption
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
					for idx := 0; idx < 4; idx++ {
						g := idx
						ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(plateGroupColor(tok, g)))
							ui.Text(fmt.Sprintf("G%d (6)", g+1)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
						})
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(tok.Surface), s.BorderWidth(1.5), s.BorderColor(tok.Text))
						ui.Text("Blank B2:B4 (3 pinned)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
					ui.Spacer()
					ui.Text(fmt.Sprintf("%s · %s · perimeter unassigned", mode, density)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})

				if st.ShowDiff {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.Elevated),
						s.BorderWidth(1),
						s.BorderColor(tok.Warning),
						s.Align(s.Center),
					).Children(func() {
						ui.Text("Diff Preview · group expansion queued in open inner wells; manual pinned B2:B4 preserved untouched.").Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Medium),
							s.TextColor(tok.Warning),
						)
					})
				}
			})
		})
	})
}

// RenderWave1CellSeedingComponent renders SC-14 with clear Draft (Waiting Count) vs Ready
// separation and zero premature stock/media volume display before cell count is recorded.
func RenderWave1CellSeedingComponent(tok tokens.Tokens, st *Wave1StorybookState, mode string, mobile bool) ui.Element {
	return ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w1Reactive(st, func() {
			ready := st.CellCount > 0
			buildZones := func() {
				// Zone 1: Hemocytometer 4-square count
				zone1Style := []s.Attr{s.Gap(float32(tok.Spacing8))}
				if !mobile {
					zone1Style = append(zone1Style, s.Grow(1))
				} else {
					zone1Style = append(zone1Style, s.Width(s.Fill))
				}
				ui.Column().Style(zone1Style...).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("1 · Hemocytometer count").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						ui.Spacer()
						if ready {
							w1Pill(tok, "Counted", tok.Elevated, editorialPassColor(tok), editorialPassColor(tok))
						} else {
							w1Pill(tok, "Waiting for Count", tok.Elevated, tok.Warning, tok.Warning)
						}
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
						ui.Box().Style(s.Width(44), s.Height(44), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Draw(func(p *ui.Painter, r ui.Rect) {
							p.Line(r.X+r.W*0.5, r.Y+4, r.X+r.W*0.5, r.Y+r.H-4, 1, tok.BorderSubtle)
							p.Line(r.X+4, r.Y+r.H*0.5, r.X+r.W-4, r.Y+r.H*0.5, 1, tok.BorderSubtle)
							if ready {
								mid, _, _ := editorialSteelColors(tok)
								for _, pt := range [][2]float32{{0.25, 0.25}, {0.75, 0.25}, {0.25, 0.75}, {0.75, 0.75}} {
									cx, cy := r.X+r.W*pt[0], r.Y+r.H*pt[1]
									p.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, mid, 3)
								}
							}
						})
						ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
							if ready {
								ui.Text("1.0×10⁶ cells/mL · viability 95%").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
								ui.Text("4 large squares · mean 100 live / sq").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							} else {
								ui.Text("Stock density pending bench count").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.TextMuted))
								ui.Text("Safe to save draft and start Run; Run counting unlocks seeding.").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							}
						})
					})
					if !ready && mode != "Reading" {
						w1Button(tok, "Enter cell count 100", false, func() { st.EnterCellCount(100) })
					}
				})

				if mobile {
					w1Hairline(tok)
				}

				// Zone 2: Operation-scoped Seeding plan
				zone2Style := []s.Attr{s.Gap(float32(tok.Spacing8))}
				if !mobile {
					zone2Style = append(zone2Style, s.Grow(1))
				} else {
					zone2Style = append(zone2Style, s.Width(s.Fill))
				}
				ui.Column().Style(zone2Style...).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("2 · Seeding plan").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						ui.Spacer()
						if ready {
							w1Pill(tok, "Ready", tok.Elevated, editorialPassColor(tok), editorialPassColor(tok))
						} else {
							w1Pill(tok, "Draft (Waiting Count)", tok.Elevated, tok.BorderSubtle, tok.TextMuted)
						}
					})
					ui.Text("5,000 viable cells/well · 100 µL/well · +10% overage (24 seeded wells)").Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
					ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16))).Children(func() {
						ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("Planned cells").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							ui.Text("132,000").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
						})
						ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("Planned total vol").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							ui.Text("2.640 mL").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
						})
					})
					w1Hairline(tok)
					if ready {
						ui.Text("132.0 µL stock + 2.508 mL media = 2.640 mL").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
					} else {
						ui.Text("Stock (µL) + Media (mL) will compute once Run cell density is entered.").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					}
				})
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				w1SectionHead(tok, "SC-14 · Cell count & seeding (seeding-01)", fmt.Sprintf("Target: plate-01 · seeding-01 · %d cell wells", st.CellWells()))
				if mobile {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Radius(float32(tok.PanelRadius)),
						s.Background(tok.Surface),
						s.BorderWidth(1),
						s.BorderColor(tok.BorderSubtle),
						s.Padding(float32(tok.Spacing12)),
						s.Gap(float32(tok.Spacing12)),
					).Children(buildZones)
				} else {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Radius(float32(tok.PanelRadius)),
						s.Background(tok.Surface),
						s.BorderWidth(1),
						s.BorderColor(tok.BorderSubtle),
						s.Padding(float32(tok.Spacing12)),
						s.Gap(float32(tok.Spacing24)),
					).Children(buildZones)
				}
			})
		})
	})
}

// RenderWave1RatioComponent renders SC-11 fused RatioBar + equation bound to explicit
// operation-scoped target wells (27 occupied wells). Invalid simple dilutions preserve the
// draft while strictly hiding valid output volumes.
func RenderWave1RatioComponent(tok tokens.Tokens, st *Wave1StorybookState, mode string, mobile bool) ui.Element {
	return ui.Column().Style(s.Width(s.Fill)).Children(func() {
		w1Reactive(st, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				w1SectionHead(tok, "SC-11 · Common detection reagent (detection-01)", fmt.Sprintf("Target: plate-01 · detection-01 · %d occupied wells", st.Occupied()))
				ui.Column().Style(
					s.Width(s.Fill),
					s.Radius(float32(tok.PanelRadius)),
					s.Background(tok.Surface),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.Padding(float32(tok.Spacing12)),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("10% stock").Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.Text))
						ui.Box().Style(s.Grow(1), s.Height(float32(tok.Spacing8))).Draw(func(p *ui.Painter, r ui.Rect) {
							frac := 0.1
							if st.SimpleDilutionError {
								frac = 0
							}
							drawProportionalRatioTrack(p, r, tok, frac, float32(tok.Spacing8))
						})
						ui.Text("90% diluent").Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
					})
					if st.SimpleDilutionError {
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Elevated),
							s.BorderWidth(1),
							s.BorderColor(tok.Danger),
							s.Align(s.Center),
						).Children(func() {
							ui.Text("Invalid simple dilution · target concentration exceeds stock (draft saved; blocked from official prep / Run)").Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontWeight(s.Medium),
								s.TextColor(tok.Danger),
							)
						})
					} else if mobile {
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("297.0 µL + 2.673 mL").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
							ui.Text("↓ 2.970 mL").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
						})
					} else {
						ui.Text("297.0 µL + 2.673 mL = 2.970 mL").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
					}
					ui.Text("1:10 simple dilution · 100 µL/well · +10% overage · independent operation (does not add liquid volume to seeding)").Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				})
			})
		})
	})
}

// RenderWave1GoldenManuscript renders SC-01, SC-07, SC-11, SC-14, and SC-34 together inside one
// canonical AsterML v2.1 Markdown-First (#@ / ##@ / top-level objects) scientific notebook.
func RenderWave1GoldenManuscript(tok tokens.Tokens, st *Wave1StorybookState, mobile bool) ui.Element {
	pad := float32(tok.Spacing24)
	if mobile {
		pad = float32(tok.Spacing12)
	}
	return ui.Column().Style(s.Width(s.Fill), s.Background(tok.Canvas), s.Padding(pad), s.Gap(float32(tok.Spacing16))).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("# Cell viability experiment · W1-Golden").Style(s.FontSize(float32(tok.TextPage)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			ui.Text("Top-level objects: plate-01 · groups-01 · Markdown-first AsterML v2.1 (#@ steps)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			ui.Text("Four treatment groups arranged with 3 independent biological units × 2 technical replicates (24 cell wells). B2:B4 manually pinned as no-cell Blank (3 wells); outer perimeter left unassigned.").Style(
				s.FontSize(float32(tok.TextBody)),
				s.TextColor(tok.Text),
			)
		})

		RenderWave1GroupsComponent(tok, st, "Reading", mobile)
		RenderWave1PlateComponent(tok, st, "Reading", "M", mobile)

		w1Hairline(tok)
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("#@ 1. 细胞计数与接种").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			ui.Text("☑ Count live cells in 4 hemocytometer squares (1.0×10⁶ cells/mL, 95% viability)").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.Text))
			ui.Text("☐ Seed 5,000 viable cells/well at 100 µL/well into target seeding-01 (24 cell wells)").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.Text))
		})
		RenderWave1CellSeedingComponent(tok, st, "Run", mobile)

		w1Hairline(tok)
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("#@ 2. 共同检测试剂配制").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			ui.Text("☐ Prepare 1:10 common detection reagent (100 µL/well, +10% overage) for all 27 occupied wells").Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.Text))
		})
		RenderWave1RatioComponent(tok, st, "Reading", mobile)
	})
}

func drawBrowserThumbnail(p *ui.Painter, r ui.Rect, tok tokens.Tokens, id string) {
	p.Fill(r, tok.Elevated, float32(tok.ControlRadius))
	p.Border(r, tok.BorderSubtle, 1, float32(tok.ControlRadius))
	mid, deep, _ := editorialSteelColors(tok)
	switch id {
	case "SC-01":
		for rw := 0; rw < 4; rw++ {
			for c := 0; c < 6; c++ {
				cx := r.X + 12 + float32(c)*12
				cy := r.Y + 11 + float32(rw)*10
				wr := ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}
				if rw >= 1 && rw <= 2 && c >= 1 && c <= 4 {
					p.Fill(wr, plateGroupColor(tok, rw), 3)
				} else {
					p.Border(wr, tok.BorderSubtle, 1, 3)
				}
			}
		}
	case "SC-07":
		for i := 0; i < 3; i++ {
			y := r.Y + 10 + float32(i)*12
			p.Fill(ui.Rect{X: r.X + 10, Y: y, W: 6, H: 6}, plateGroupColor(tok, i), 3)
			p.Fill(ui.Rect{X: r.X + 22, Y: y + 1, W: 44 - float32(i*6), H: 4}, tok.BorderSubtle, 2)
		}
	case "SC-11":
		bar := ui.Rect{X: r.X + 10, Y: r.Y + 18, W: r.W - 20, H: 8}
		drawProportionalRatioTrack(p, bar, tok, 0.25, 8)
		p.Fill(ui.Rect{X: r.X + 10, Y: r.Y + 32, W: 28, H: 4}, deep, 2)
		p.Fill(ui.Rect{X: r.X + 46, Y: r.Y + 32, W: 26, H: 4}, tok.BorderSubtle, 2)
	case "SC-14":
		sq := ui.Rect{X: r.X + 12, Y: r.Y + 10, W: 28, H: 28}
		p.Border(sq, tok.BorderSubtle, 1, 3)
		p.Line(sq.X+14, sq.Y, sq.X+14, sq.Y+28, 1, tok.BorderSubtle)
		p.Line(sq.X, sq.Y+14, sq.X+28, sq.Y+14, 1, tok.BorderSubtle)
		p.Fill(ui.Rect{X: sq.X + 5, Y: sq.Y + 5, W: 4, H: 4}, mid, 2)
		p.Fill(ui.Rect{X: sq.X + 19, Y: sq.Y + 19, W: 4, H: 4}, mid, 2)
		p.Fill(ui.Rect{X: r.X + 48, Y: r.Y + 16, W: 28, H: 5}, deep, 2)
		p.Fill(ui.Rect{X: r.X + 48, Y: r.Y + 26, W: 22, H: 4}, tok.BorderSubtle, 2)
	default:
		for i := 0; i < 3; i++ {
			y := r.Y + 10 + float32(i)*12
			p.Border(ui.Rect{X: r.X + 10, Y: y, W: 6, H: 6}, deep, 1, 2)
			p.Fill(ui.Rect{X: r.X + 22, Y: y + 1, W: 52, H: 4}, tok.BorderSubtle, 2)
		}
	}
}

// RenderWave1ComponentBrowser renders the visual-first "Insert Scientific Component" picker
// showing painted scientific previews for Wave 1's 5 capabilities.
func RenderWave1ComponentBrowser(tok tokens.Tokens, mobile bool) ui.Element {
	items := []struct{ id, title, subtitle string }{
		{"SC-01", "96-well plate", "Click · Box · Row/Col · Multi · Lock Pin"},
		{"SC-07", "Experimental groups", "Separate bio_n vs tech replicates"},
		{"SC-11", "Ratio preparation", "Operation-scoped dilution + RatioBar"},
		{"SC-14", "Cell count & seeding", "Hemocytometer -> seeding (Draft/Run/Ready)"},
		{"SC-34", "Scientific notebook", "Top-level objects + #@ steps + checklists"},
	}
	return ui.Column().Style(s.Width(s.Fill), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle), s.Radius(float32(tok.PanelRadius)), s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12))).Children(func() {
		w1SectionHead(tok, "Insert Scientific Component", "Top-level or inside any #@ heading · LLM-OFF ready")
		w1Hairline(tok)
		for _, item := range items {
			it := item
			ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Box().Style(s.Width(84), s.Height(48)).Draw(func(p *ui.Painter, r ui.Rect) {
					drawBrowserThumbnail(p, r, tok, it.id)
				})
				ui.Column().Style(s.Grow(1), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(it.id).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Accent))
						ui.Text(it.title).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					})
					ui.Text(it.subtitle).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
				w1Button(tok, "Insert "+it.id, false, func() {})
			})
			w1Hairline(tok)
		}
	})
}
