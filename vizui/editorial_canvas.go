package vizui

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterCore/vizui/labsticker"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func toLabLiquidPalette(p asterviz.ReagentPalette) labsticker.LiquidPalette {
	if p.Mid.A == 0 && p.Top.A == 0 && p.Bottom.A == 0 {
		p = asterviz.EditorialPalettePBS
	}
	return labsticker.LiquidPalette{
		Top:      toStyleColor(p.Top),
		Mid:      toStyleColor(p.Mid),
		Bottom:   toStyleColor(p.Bottom),
		Meniscus: toStyleColor(p.Meniscus),
		Stroke:   toStyleColor(p.Stroke),
	}
}

// RenderEditorialSceneCanvas renders an InteractiveScene's Nodes, Transfers, and
// Annotations through AsterCore/asterviz.BuildSceneRuntime with BioArt reagent
// palettes, cubic Bézier anchor-to-anchor transfer arcs, collision-free
// in-place annotations, and <2% micro-volume zoom insets.
func RenderEditorialSceneCanvas(
	tok tokens.Tokens,
	sc *asterviz.InteractiveScene,
	sz asterviz.WidgetSize,
	mobile bool,
	selectedNodeID string,
	onNodeClick func(string),
) {
	if sc == nil {
		return
	}
	spec := sc.ToSceneSpec(sz)
	if len(spec.Nodes) == 0 {
		return
	}

	canvasH := float32(220)
	switch sz {
	case asterviz.SizeSmall:
		canvasH = 148
	case asterviz.SizeLarge:
		canvasH = 264
	}

	steelBlue := toStyleColor(asterviz.EditorialSteelBlue)
	steelDeep := toStyleColor(asterviz.EditorialSteelDeep)
	if tok.Dark {
		steelDeep = toStyleColor(asterviz.EditorialSteelLight)
	}

	var lastRT *asterviz.SceneRuntime
	canvas := ui.Box().Style(
		s.Width(s.Fill),
		s.Height(canvasH),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	)
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		rt := asterviz.BuildSceneRuntime(spec, asterviz.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, mobile)
		lastRT = rt

		nodeByID := make(map[string]asterviz.SceneNode, len(rt.Spec.Nodes))
		for _, n := range rt.Spec.Nodes {
			nodeByID[n.ID] = n
		}

		// 1. Draw BioArt Vessels & Pipettes using pure-Go asymmetric RoleWeight bounds
		for _, node := range rt.Spec.Nodes {
			nb, ok := rt.NodeBounds[node.ID]
			if !ok {
				continue
			}
			vr := ui.Rect{X: nb.X, Y: nb.Y, W: nb.W, H: nb.H}
			pal := toLabLiquidPalette(node.Palette)

			if selectedNodeID != "" && node.ID == selectedNodeID {
				halo := ui.Rect{X: vr.X - 4, Y: vr.Y - 4, W: vr.W + 8, H: vr.H + 8}
				p.Border(halo, steelBlue, 2, float32(tok.ControlRadius))
			}

			switch node.Kind {
			case asterviz.NodePipette:
				labsticker.DrawDynamicPipette(p, vr, float32(node.FillFrac), pal)
			case asterviz.NodeVessel:
				vid := resolveLabStickerVesselID(node.PartID)
				labsticker.DrawDynamicVessel(p, vr, vid, labsticker.DynamicLiquidOpts{
					FillFrac:     float32(node.FillFrac),
					BaseTierFrac: float32(node.BaseTierFrac),
					Palette:      pal,
				})
				// Precision red line: never inflate <2% micro-volume into half-full; draw bottom meniscus dot
				if node.FillFrac > 0 && node.FillFrac < 0.02 {
					if pt, ok := labsticker.VesselAnchor(vr, vid, labsticker.AnchorBottom, float32(node.FillFrac)); ok {
						p.Fill(ui.Rect{X: pt.X - 3, Y: pt.Y - 6, W: 6, H: 4}, steelBlue, 2)
					}
				}
			default:
				p.Fill(vr, tok.Elevated, float32(tok.ControlRadius))
				p.Border(vr, tok.BorderSubtle, 1, float32(tok.ControlRadius))
			}

			// Node title cleanly above object
			if node.Label != "" {
				p.Text(p.ShapeText(node.Label, s.FontSize(float32(tok.TextMeta)), 0), vr.X, r.Y+float32(tok.Spacing8), tok.TextMuted)
			}
			// Primary readout directly beneath object (CutRedundantKPI)
			if node.ValueLabel != "" {
				p.Text(p.ShapeText(node.ValueLabel, s.FontSize(float32(tok.TextData)), 0), vr.X, vr.Y+vr.H+float32(tok.Spacing4), steelDeep)
			} else if node.Sublabel != "" {
				p.Text(p.ShapeText(node.Sublabel, s.FontSize(float32(tok.TextMeta)), 0), vr.X, vr.Y+vr.H+float32(tok.Spacing4), tok.TextMuted)
			}
		}

		// 2. Draw Anchor-to-Anchor Cubic Bézier Transfer Arcs
		for _, tr := range rt.Spec.Transfers {
			fromNB, ok1 := rt.NodeBounds[tr.FromNode]
			toNB, ok2 := rt.NodeBounds[tr.ToNode]
			if !ok1 || !ok2 {
				continue
			}
			fromPt := resolveNodeAnchorPoint(nodeByID[tr.FromNode], fromNB, tr.FromAnchor)
			toPt := resolveNodeAnchorPoint(nodeByID[tr.ToNode], toNB, tr.ToAnchor)

			x0, y0 := fromPt.X, fromPt.Y
			x1, y1 := toPt.X, toPt.Y
			arcH := float32(math.Max(22, float64(r.H)*0.16))
			c1x, c1y := x0+(x1-x0)*0.25, float32(math.Min(float64(y0), float64(y1)))-arcH
			c2x, c2y := x0+(x1-x0)*0.75, float32(math.Min(float64(y0), float64(y1)))-arcH

			fullPath := (&ui.Path{}).MoveTo(x0, y0).CubeTo(c1x, c1y, c2x, c2y, x1, y1)
			p.StrokePath(fullPath, 1.5, tok.BorderSubtle)

			trimEnd := float32(tr.Progress)
			if !rt.Spec.Grammar.ShouldAnimatePaths() || trimEnd <= 0 || trimEnd > 1 {
				trimEnd = 1.0
			}
			arcCol := toStyleColor(tr.Color)
			if tr.Color.A == 0 {
				arcCol = steelBlue
			}
			activePath := (&ui.Path{}).MoveTo(x0, y0).CubeTo(c1x, c1y, c2x, c2y, x1, y1).Trim(0, trimEnd)
			p.StrokePath(activePath, 2.2, arcCol)

			// Arrowhead at target anchor
			ah := (&ui.Path{}).MoveTo(x1-5, y1-6).LineTo(x1, y1).LineTo(x1+5, y1-6)
			p.StrokePath(ah, 2.0, arcCol)

			if strings.TrimSpace(tr.Label) != "" {
				midX := (x0 + x1) * 0.5
				midY := float32(math.Min(float64(y0), float64(y1))) - arcH*0.62
				pillW := float32(len([]rune(tr.Label))*7 + 16)
				if pillW < 48 {
					pillW = 48
				}
				pill := ui.Rect{X: midX - pillW*0.5, Y: midY - 10, W: pillW, H: 20}
				p.Fill(pill, tok.Surface, 10)
				p.Border(pill, arcCol.Alpha(0.55), 1, 10)
				p.Text(p.ShapeText(tr.Label, s.FontSize(float32(tok.TextMeta)), 0), pill.X+8, pill.Y+3, steelDeep)
			}
		}

		// 3. Draw Collision-Free In-Place Annotations with Hairline Leader
		for _, ann := range rt.ResolvedAnnotations {
			ar := ui.Rect{X: ann.Rect.X, Y: ann.Rect.Y, W: ann.Rect.W, H: ann.Rect.H}
			if nb, ok := rt.NodeBounds[ann.TargetNode]; ok {
				// Avoid covering the target vessel cap: nudge right into open whitespace when overlapping nb.
				if ar.X < nb.X+nb.W+8 && ar.X+ar.W > nb.X-8 && ar.Y < nb.Y+nb.H && ar.Y+ar.H > nb.Y-4 {
					candX := nb.X + nb.W + 14
					if candX+ar.W <= r.X+r.W-10 {
						ar.X = candX
					}
					ar.Y = nb.Y + nb.H*0.28
				}
				tx := nb.X + nb.W
				ty := nb.Y + nb.H*0.32
				ax := ar.X
				ay := ar.Y + ar.H*0.5
				if ar.X < nb.X {
					tx = nb.X
					ax = ar.X + ar.W
				}
				leader := (&ui.Path{}).MoveTo(tx, ty).LineTo(ax, ay)
				p.StrokePath(leader, 1, tok.BorderSubtle)
			}
			p.Fill(ar, tok.Surface.Alpha(0.95), float32(tok.ControlRadius))
			p.Border(ar, tok.BorderSubtle, 1, float32(tok.ControlRadius))
			annCol := toStyleColor(ann.Color)
			if tok.Dark || ann.Color.A == 0 {
				annCol = tok.Text
			}
			p.Text(p.ShapeText(ann.Text, s.FontSize(float32(tok.TextMeta)), 0), ar.X+float32(tok.Spacing8), ar.Y+float32(tok.Spacing4), annCol)
		}
	})

	if onNodeClick != nil {
		canvas.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress || ev.Button != 0 || lastRT == nil {
				return
			}
			for id, nb := range lastRT.NodeBounds {
				if ev.X >= nb.X && ev.X <= nb.X+nb.W && ev.Y >= nb.Y && ev.Y <= nb.Y+nb.H {
					onNodeClick(id)
					return
				}
			}
		})
	}

	// Precision red line: surface <2% trace components via MicroZoomInset below canvas
	if sz != asterviz.SizeSmall {
		var microItems []MicroZoomItem
		for _, n := range spec.Nodes {
			if n.FillFrac > 0 && n.FillFrac < 0.02 {
				detail := n.ValueLabel
				if detail == "" {
					detail = fmt.Sprintf("%.2f%%", n.FillFrac*100)
				} else {
					detail = fmt.Sprintf("%s (%.2f%%)", detail, n.FillFrac*100)
				}
				accent := asterviz.EditorialSteelBlue
				microItems = append(microItems, MicroZoomItem{
					Label:      n.Label,
					DetailText: detail,
					Accent:     &accent,
				})
			}
		}
		for _, item := range microItems {
			RenderMicroZoomInset(tok, item)
		}
	}
}

func resolveNodeAnchorPoint(node asterviz.SceneNode, nb asterviz.Rect, anchor string) asterviz.Point {
	vr := ui.Rect{X: nb.X, Y: nb.Y, W: nb.W, H: nb.H}
	if node.Kind == asterviz.NodeVessel {
		vid := resolveLabStickerVesselID(node.PartID)
		if pt, ok := labsticker.VesselAnchor(vr, vid, anchor, float32(node.FillFrac)); ok {
			return asterviz.Point{X: pt.X, Y: pt.Y}
		}
	}
	if node.Kind == asterviz.NodePipette && anchor == asterviz.AnchorTip {
		return asterviz.Point{X: nb.X + nb.W*0.5, Y: nb.Y + nb.H*0.92}
	}
	switch anchor {
	case asterviz.AnchorBottom:
		return asterviz.Point{X: nb.X + nb.W*0.5, Y: nb.Y + nb.H}
	case asterviz.AnchorRightWall:
		return asterviz.Point{X: nb.X + nb.W, Y: nb.Y + nb.H*0.5}
	default:
		return asterviz.Point{X: nb.X + nb.W*0.5, Y: nb.Y + nb.H*0.12}
	}
}
