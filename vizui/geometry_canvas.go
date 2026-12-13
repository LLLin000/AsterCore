package vizui

import (
	"math"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func geometryToneColor(tok tokens.Tokens, tone int) s.Color {
	switch tone % 4 {
	case 0: // Steel blue
		return toStyleColor(asterviz.EditorialSteelBlue)
	case 1: // Sage teal
		if tok.Dark {
			return s.Hex("#5D9A89")
		}
		return s.Hex("#4B8072")
	case 2: // Warm amber
		return toStyleColor(asterviz.EditorialWarmAmber)
	default: // Slate
		if tok.Dark {
			return s.Hex("#94A3B8")
		}
		return s.Hex("#64748B")
	}
}

// RenderGeometryCanvas renders any declarative 2D geometry + semantic anchors + scale bar
// in intrinsic aspect ratio (no fixed-experiment widget code).
func RenderGeometryCanvas(tok tokens.Tokens, data asterviz.GeometryCanvasData, mobile bool) ui.Element {
	if len(data.Shapes) == 0 {
		return ui.Box()
	}
	maxW := data.MaxWidth
	if maxW <= 0 {
		maxW = 420
	}
	aspect := data.AspectRatio
	if aspect <= 0.2 {
		aspect = 1.6
	}
	effW := maxW
	if mobile && effW > 360 {
		effW = 360
	}
	canvasH := float32(math.Round(float64(effW) / aspect))
	if canvasH < 96 {
		canvasH = 96
	}
	if canvasH > 320 {
		canvasH = 320
	}

	shapes := data.Shapes
	anchors := data.Anchors

	boxStyle := []s.Attr{
		s.Width(s.Fill),
		s.Height(canvasH),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	}
	if !mobile {
		boxStyle = append(boxStyle, s.MaxWidth(maxW))
	}

	return ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		if data.Title != "" {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
		}
		ui.Box().Style(boxStyle...).Draw(func(p *ui.Painter, r ui.Rect) {
			tx := func(nx float64) float32 { return r.X + float32(nx)*r.W }
			ty := func(ny float64) float32 { return r.Y + float32(ny)*r.H }

			for _, sh := range shapes {
				col := geometryToneColor(tok, sh.Tone)
				sw := float32(sh.StrokeWidth)
				if sw <= 0 {
					sw = 1.5
				}
				switch sh.Kind {
				case "rect":
					rc := ui.Rect{X: tx(sh.X), Y: ty(sh.Y), W: float32(sh.W) * r.W, H: float32(sh.H) * r.H}
					if sh.FillAlpha > 0 {
						p.Fill(rc, col.Alpha(float32(sh.FillAlpha)), 3)
					}
					if sh.Dashed {
						drawDashedRect(p, rc, col, sw)
					} else {
						p.Border(rc, col, sw, 3)
					}
					if sh.Label != "" {
						ts := p.ShapeText(sh.Label, s.FontSize(float32(tok.TextMeta)), 0)
						p.Text(ts, rc.X+(rc.W-float32(ts.Width))*0.5, rc.Y+(rc.H-float32(ts.Height))*0.5, tok.Text)
					}
				case "circle":
					rad := float32(sh.R) * r.W
					if r.H < r.W {
						rad = float32(sh.R) * r.H
					}
					cx, cy := tx(sh.X), ty(sh.Y)
					rc := ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}
					if sh.FillAlpha > 0 {
						p.Fill(rc, col.Alpha(float32(sh.FillAlpha)), rad)
					}
					p.Border(rc, col, sw, rad)
					if sh.Label != "" {
						ts := p.ShapeText(sh.Label, s.FontSize(float32(tok.TextMeta)), 0)
						p.Text(ts, cx-float32(ts.Width)*0.5, cy-float32(ts.Height)*0.5, tok.Text)
					}
				case "ellipse":
					rc := ui.Rect{X: tx(sh.X), Y: ty(sh.Y), W: float32(sh.W) * r.W, H: float32(sh.H) * r.H}
					rad := rc.H * 0.5
					if sh.FillAlpha > 0 {
						p.Fill(rc, col.Alpha(float32(sh.FillAlpha)), rad)
					}
					p.Border(rc, col, sw, rad)
				case "polygon":
					if len(sh.Points) >= 3 {
						path := (&ui.Path{}).MoveTo(tx(sh.Points[0][0]), ty(sh.Points[0][1]))
						for i := 1; i < len(sh.Points); i++ {
							path = path.LineTo(tx(sh.Points[i][0]), ty(sh.Points[i][1]))
						}
						path = path.Close()
						if sh.FillAlpha > 0 {
							p.FillPath(path, col.Alpha(float32(sh.FillAlpha)))
						}
						p.StrokePath(path, sw, col)
					}
				case "polyline":
					if len(sh.Points) >= 2 {
						path := (&ui.Path{}).MoveTo(tx(sh.Points[0][0]), ty(sh.Points[0][1]))
						for i := 1; i < len(sh.Points); i++ {
							path = path.LineTo(tx(sh.Points[i][0]), ty(sh.Points[i][1]))
						}
						p.StrokePath(path, sw, col)
					}
				case "line":
					x0, y0, x1, y1 := tx(sh.X), ty(sh.Y), tx(sh.X2), ty(sh.Y2)
					if sh.Dashed {
						drawDashedSegment(p, x0, y0, x1, y1, col, sw)
					} else {
						p.StrokePath((&ui.Path{}).MoveTo(x0, y0).LineTo(x1, y1), sw, col)
					}
				case "arrow", "leader":
					x0, y0 := tx(sh.X), ty(sh.Y)
					if sh.AnchorID != "" {
						key := sh.AnchorID + "."
						if sh.TargetAnchor != "" {
							key += sh.TargetAnchor
						} else {
							key += "center"
						}
						if pt, ok := anchors[key]; ok {
							x0, y0 = tx(pt[0]), ty(pt[1])
						}
					}
					x1, y1 := tx(sh.X2), ty(sh.Y2)
					if sh.Kind == "leader" {
						midX := x1 - 14
						if x1 < x0 {
							midX = x1 + 14
						}
						path := (&ui.Path{}).MoveTo(x0, y0).LineTo(midX, y1).LineTo(x1, y1)
						p.StrokePath(path, 1.1, col.Alpha(0.85))
						p.Fill(ui.Rect{X: x0 - 2.5, Y: y0 - 2.5, W: 5, H: 5}, col, 2.5)
						if sh.Label != "" {
							ts := p.ShapeText(sh.Label, s.FontSize(float32(tok.TextMeta)), 0)
							lx := x1 + 4
							if x1 < x0 {
								lx = x1 - float32(ts.Width) - 4
							}
							p.Text(ts, lx, y1-float32(ts.Height)*0.5, tok.Text)
						}
					} else {
						p.StrokePath((&ui.Path{}).MoveTo(x0, y0).LineTo(x1, y1), sw, col)
						p.Fill(ui.Rect{X: x1 - 2.5, Y: y1 - 2.5, W: 5, H: 5}, col, 2.5)
					}
				case "scale_bar":
					x0, y0 := tx(sh.X), ty(sh.Y)
					wBar := float32(sh.W) * r.W
					p.StrokePath((&ui.Path{}).MoveTo(x0, y0-3).LineTo(x0, y0+3).MoveTo(x0, y0).LineTo(x0+wBar, y0).MoveTo(x0+wBar, y0-3).LineTo(x0+wBar, y0+3), 1.4, tok.Text)
					if sh.Label != "" {
						ts := p.ShapeText(sh.Label, s.FontSize(float32(tok.TextMeta)), 0)
						p.Text(ts, x0+(wBar-float32(ts.Width))*0.5, y0+4, tok.TextMuted)
					}
				case "text":
					if sh.Label != "" {
						ts := p.ShapeText(sh.Label, s.FontSize(float32(tok.TextMeta)), 0)
						p.Text(ts, tx(sh.X), ty(sh.Y), tok.TextMuted)
					}
				}
			}
		})
		if data.Caption != "" {
			ui.Text(data.Caption).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		}
	})
}
