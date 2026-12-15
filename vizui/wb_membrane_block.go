package vizui

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WBMembraneState drives SC-30 Western Blot membrane cutting, Marker calibration, and per-strip ECL imaging.
type WBMembraneState struct {
	ID            string
	Model         asterdoc.WBMembraneModel
	SelectedStrip string
	ReadOnly      bool
	Rev           *ui.Signal[uint64]
	OnChange      func()
	OnAttachECL   func(stripID string)
}

func (st *WBMembraneState) ensureRev() *ui.Signal[uint64] {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	return st.Rev
}

func (st *WBMembraneState) touch(emit bool) {
	bumpRev(st.ensureRev())
	if emit && st.OnChange != nil {
		st.OnChange()
	}
}

// RenderWBMembraneBlock renders SC-30 wrapped in a surface card.
func RenderWBMembraneBlock(tok tokens.Tokens, st *WBMembraneState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderWBMembraneContent(tok, st, mobile)
	})
}

// RenderWBMembraneContent renders the SC-30 log-kDa membrane schematic, cut collision alerts, and strip slots.
func RenderWBMembraneContent(tok tokens.Tokens, st *WBMembraneState, mobile bool) {
	if st == nil {
		return
	}
	rev := st.ensureRev()
	wave1Show(rev, func() {
		issues := asterdoc.ValidateWBMembrane(st.Model)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			title := st.Model.Title
			if title == "" {
				title = "Western Blot 裁膜与条带校准"
			}
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			wave1StatusBadge(tok, "对数 kDa 标尺", "accent")
			wave1StatusBadge(tok, fmt.Sprintf("%d 刀裁切 → %d 条带", len(st.Model.CutLines), len(st.Model.Strips)), "neutral")
			if st.Model.GelRef != "" {
				wave1StatusBadge(tok, "来源凝胶 "+st.Model.GelRef, "success")
			}
			if st.Model.CalibratedMaxKDa > st.Model.CalibratedMinKDa {
				srcTxt := "规划校准"
				if st.Model.CalibrationSource == "measured_marker_image" {
					srcTxt = "实测 Marker"
				}
				wave1StatusBadge(tok, fmt.Sprintf("%s %.0f–%.0f kDa", srcTxt, st.Model.CalibratedMinKDa, st.Model.CalibratedMaxKDa), "neutral")
			}
		})

		if !st.ReadOnly {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1PillKey(tok, "wb-add-cut50:"+st.ID, "+ 新增 50 kDa 裁膜线", false, func() {
					st.Model.CutLines = append(st.Model.CutLines, asterdoc.WBCutLine{
						ID:     fmt.Sprintf("cut-%d", len(st.Model.CutLines)+1),
						CutKDa: 50,
						Label:  "50 kDa 裁膜线",
					})
					asterdoc.AssignTargetsToStrips(&st.Model)
					st.touch(true)
				})
				wave1PillKey(tok, "wb-reset-cuts:"+st.ID, "重置默认裁切", false, func() {
					def := asterdoc.DefaultWBMembraneModel()
					st.Model.CutLines = def.CutLines
					asterdoc.AssignTargetsToStrips(&st.Model)
					st.touch(true)
				})
			})
		}

		for _, iss := range issues {
			bg, bd, fg := tok.WarningBg, tok.Warning.Alpha(0.45), tok.WarningText
			prefix := "提醒："
			if iss.Severity == "error" || iss.Blocking {
				bg, bd, fg = tok.DangerBg, tok.Danger.Alpha(0.45), tok.DangerText
				prefix = "阻断警告："
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bd),
			).Children(func() {
				ui.Text(prefix + iss.Message).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(fg))
			})
		}

		// Membrane cutting schematic on log10(kDa) axis
		var marks []asterdoc.GelLadderBand
		for _, b := range st.Model.MarkerBands {
			marks = append(marks, asterdoc.GelLadderBand{Size: b.KDa, Unit: "kDa", Rf: b.Rf})
		}
		memH := float32(160)
		if mobile {
			memH = 140
		}
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(memH),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Draw(func(p *ui.Painter, r ui.Rect) {
				leftW := float32(68)
				mx := r.X + leftW
				mw := r.W - leftW - 14
				my := r.Y + 14
				mh := r.H - 28
				if mw <= 40 || mh <= 40 {
					return
				}
				p.Fill(ui.Rect{X: mx, Y: my, W: mw, H: mh}, tok.Surface, 4)
				p.Border(ui.Rect{X: mx, Y: my, W: mw, H: mh}, tok.BorderStrong, 1, 4)

				for _, b := range st.Model.MarkerBands {
					by := my + float32(b.Rf)*mh
					p.Fill(ui.Rect{X: mx + 6, Y: by - 2, W: 26, H: 4}, tok.Accent, 2)
					ts := p.ShapeText(fmt.Sprintf("%.0f kDa", b.KDa), s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(ts, r.X+6, by-7, tok.TextMuted)
				}
				for _, tgt := range st.Model.Targets {
					if rf, ok := asterdoc.LogRfFromSize(marks, tgt.ExpectedKDa); ok {
						by := my + float32(rf)*mh
						p.Fill(ui.Rect{X: mx + 44, Y: by - 2, W: mw - 110, H: 4}, tok.Text, 2)
						lbl := fmt.Sprintf("%s (%.0f kDa · %s)", tgt.Protein, tgt.ExpectedKDa, tgt.HostSpecies)
						ts := p.ShapeText(lbl, s.FontSize(float32(tok.TextMeta)), 0)
						p.Text(ts, mx+mw-175, by-13, tok.TextMuted)
					}
				}
				for _, cut := range st.Model.CutLines {
					if rf, ok := asterdoc.LogRfFromSize(marks, cut.CutKDa); ok {
						cy := my + float32(rf)*mh
						col := tok.Warning
						for _, tgt := range st.Model.Targets {
							if math.Abs(cut.CutKDa-tgt.ExpectedKDa) < 5.0 {
								col = tok.Danger
								break
							}
						}
						p.Line(mx-4, cy, mx+mw+4, cy, 2, col)
						ts := p.ShapeText(fmt.Sprintf("✂ %.0f kDa", cut.CutKDa), s.FontSize(float32(tok.TextMeta)), 0)
						p.Text(ts, mx+42, cy+2, col)
					}
				}
		})

		// Per-strip list: target proteins, antibody host, Reprobe toggle, and >2MiB ECL capture status
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
		).Children(func() {
			for idx, strip := range st.Model.Strips {
				i := idx
				sSpec := strip
				bg := tok.Canvas
				if sSpec.StripID == st.SelectedStrip {
					bg = tok.AccentSoftBg
				}
				ui.Row().Style(
					s.Width(s.Fill),
					s.Wrap(true),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Background(bg),
				).Children(func() {
					ui.Text(sSpec.Label).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					if sSpec.Extrapolated {
						wave1StatusBadge(tok, "外推/未校准区间", "warning")
					}
					if sSpec.PrimaryAntibody != "" {
						wave1StatusBadge(tok, sSpec.PrimaryAntibody+" ("+sSpec.HostSpecies+")", "accent")
					}
					if sSpec.ECLSlot.Status == "captured" && sSpec.ECLSlot.SHA256 != "" {
						shaShort := sSpec.ECLSlot.SHA256
						if len(shaShort) > 8 {
							shaShort = shaShort[:8]
						}
						wave1StatusBadge(tok, fmt.Sprintf("ECL · %.2f MiB · %s · %d ROI", float64(sSpec.ECLSlot.SizeBytes)/(1024*1024), shaShort, len(sSpec.ECLSlot.ROIs)), "success")
					} else {
						wave1StatusBadge(tok, "ECL 待采图", "neutral")
					}
					if !st.ReadOnly {
						lbl := "启用洗脱重探"
						if sSpec.StripReprobe {
							lbl = "已启用重探 ✓"
						}
						wave1PillKey(tok, fmt.Sprintf("wb-reprobe:%s:%s", st.ID, sSpec.StripID), lbl, sSpec.StripReprobe, func() {
							st.Model.Strips[i].StripReprobe = !st.Model.Strips[i].StripReprobe
							st.touch(true)
						})
					}
					if st.OnAttachECL != nil {
						sid := sSpec.StripID
						wave1PillKey(tok, fmt.Sprintf("wb-ecl:%s:%s", st.ID, sid), "挂载条带 ECL 图", false, func() {
							st.SelectedStrip = sid
							st.OnAttachECL(sid)
						})
					}
				})
				if i < len(st.Model.Strips)-1 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				}
			}
		})
	})
}

func absDiffString(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
