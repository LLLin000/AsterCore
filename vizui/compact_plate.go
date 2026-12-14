package vizui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CompactPlateSpec describes a real 2D spatial plate preview (e.g., 8x12 matrix)
// shared between AsterCore/vizui Small density projection and mobile plate summary cards.
type CompactPlateSpec struct {
	Rows          int
	Cols          int
	WellGroup     map[string]string
	WellRole      map[string]string
	Pinned        map[string]bool
	Excluded      map[string]bool
	GroupColors   map[string]s.Color
	GroupOrder    []string
	GroupLabels   map[string]string
	LegendSummary string
	CompactHeight float32
}

// RenderCompactPlateCanvas renders a true spatial 2D plate matrix with row letters,
// column ticks, group-colored wells, pinned lock rings, excluded crosses, and legend.
func RenderCompactPlateCanvas(tok tokens.Tokens, spec CompactPlateSpec) ui.Element {
	rows := spec.Rows
	if rows <= 0 {
		rows = 8
	}
	cols := spec.Cols
	if cols <= 0 {
		cols = 12
	}
	canvasH := spec.CompactHeight
	if canvasH <= 0 {
		canvasH = float32(rows)*float32(tok.Spacing16) + float32(tok.Spacing24)
		if canvasH < float32(tok.Spacing48)*2.2 {
			canvasH = float32(tok.Spacing48) * 2.2
		}
		if canvasH > float32(tok.Spacing48)*4.0 {
			canvasH = float32(tok.Spacing48) * 4.0
		}
	}

	groupIndex := map[string]int{}
	for i, gid := range spec.GroupOrder {
		groupIndex[gid] = i
	}
	colorForGroup := func(gid, role string) s.Color {
		if c, ok := spec.GroupColors[gid]; ok {
			return c
		}
		return wave1GroupSwatch(tok, role, groupIndex[gid])
	}

	return ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(canvasH),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			padL := float32(tok.Spacing20)
			padT := float32(tok.Spacing16)
			padR := float32(tok.Spacing8)
			padB := float32(tok.Spacing8)
			innerW := r.W - padL - padR
			innerH := r.H - padT - padB
			if innerW <= 0 || innerH <= 0 {
				return
			}
			cellW := innerW / float32(cols)
			cellH := innerH / float32(rows)
			wellR := cellW * 0.34
			if cellH*0.34 < wellR {
				wellR = cellH * 0.34
			}
			if wellR < 3.0 {
				wellR = 3.0
			}

			// Column indices (1..cols, show key ticks when very narrow)
			stepCol := 1
			if cellW < 18 && cols > 6 {
				stepCol = 2
			}
			for c := 0; c < cols; c += stepCol {
				lbl := fmt.Sprintf("%d", c+1)
				ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
				cx := r.X + padL + (float32(c)+0.5)*cellW - float32(ts.Width)*0.5
				p.Text(ts, cx, r.Y+2, tok.TextMuted)
			}

			// Row letters (A..H)
			for rw := 0; rw < rows; rw++ {
				lbl := fmt.Sprintf("%c", 'A'+rw)
				ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
				cy := r.Y + padT + (float32(rw)+0.5)*cellH - float32(ts.Height)*0.5
				p.Text(ts, r.X+float32(tok.Spacing4), cy, tok.TextMuted)
			}

			for rw := 0; rw < rows; rw++ {
				for c := 0; c < cols; c++ {
					coord := fmt.Sprintf("%c%d", 'A'+rw, c+1)
					cx := r.X + padL + (float32(c)+0.5)*cellW
					cy := r.Y + padT + (float32(rw)+0.5)*cellH
					wr := ui.Rect{X: cx - wellR, Y: cy - wellR, W: wellR * 2, H: wellR * 2}
					gid := spec.WellGroup[coord]
					role := spec.WellRole[coord]
					if gid != "" || role != "" {
						col := colorForGroup(gid, role)
						p.Fill(wr, col, wellR)
						if strings.EqualFold(strings.TrimSpace(role), "blank") {
							p.Border(wr, tok.TextMuted, 1, wellR)
						}
					} else {
						p.Fill(wr, tok.Surface, wellR)
						p.Border(wr, tok.BorderSubtle, 1, wellR)
					}
					if spec.Pinned[coord] {
						p.Border(ui.Rect{X: wr.X - 1.5, Y: wr.Y - 1.5, W: wr.W + 3, H: wr.H + 3}, tok.Text.Alpha(0.82), 1.4, wellR+1.5)
						p.Fill(ui.Rect{X: cx + wellR - 2.5, Y: cy - wellR - 1, W: 4, H: 4}, tok.Text, 2)
					}
					if spec.Excluded[coord] {
						p.Line(wr.X+1.5, wr.Y+1.5, wr.X+wr.W-1.5, wr.Y+wr.H-1.5, 1.4, tok.Danger)
						p.Line(wr.X+wr.W-1.5, wr.Y+1.5, wr.X+1.5, wr.Y+wr.H-1.5, 1.4, tok.Danger)
					}
				}
			}
		})

		// Compact legend: group swatches + well count + pinned count
		order := append([]string(nil), spec.GroupOrder...)
		if len(order) == 0 && len(spec.WellGroup) > 0 {
			seen := map[string]bool{}
			for _, gid := range spec.WellGroup {
				if gid != "" && !seen[gid] {
					seen[gid] = true
					order = append(order, gid)
				}
			}
			sort.Strings(order)
		}
		counts := map[string]int{}
		rolesByGroup := map[string]string{}
		for coord, gid := range spec.WellGroup {
			if gid == "" {
				continue
			}
			counts[gid]++
			if rolesByGroup[gid] == "" {
				rolesByGroup[gid] = spec.WellRole[coord]
			}
		}
		if len(order) > 0 || len(spec.Pinned) > 0 || spec.LegendSummary != "" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				for _, gid := range order {
					cnt := counts[gid]
					if cnt == 0 && len(spec.GroupOrder) == 0 {
						continue
					}
					lbl := spec.GroupLabels[gid]
					if lbl == "" {
						lbl = gid
					}
					col := colorForGroup(gid, rolesByGroup[gid])
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(s.Width(float32(tok.Spacing8)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.PillRadius)), s.Background(col))
						ui.Text(fmt.Sprintf("%s %d", lbl, cnt)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
							s.SingleLine(true),
						)
					})
				}
				if len(spec.Pinned) > 0 {
					ui.Text(fmt.Sprintf("已锁定 %d 孔", len(spec.Pinned))).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.Text),
						s.SingleLine(true),
					)
				}
				if spec.LegendSummary != "" {
					ui.Text(spec.LegendSummary).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				}
			})
		}
	})
}
