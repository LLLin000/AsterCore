package vizui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type PlateHeatmapWell struct {
	WellID        string
	GroupID       string
	GroupName     string
	SampleID      string
	Role          string
	Value         *float64
	RawValue      string
	Status        string
	ExcludeReason string
}

type PlateHeatmapState struct {
	PlateID         string
	PlateTitle      string
	Format          int
	Metric          string
	Unit            string
	LayerMode       string
	Wells           map[string]PlateHeatmapWell
	SelectedWell    string
	ReadOnly        bool
	Rev             *ui.Signal[uint64]
	OnSelectWell    func(wellID string)
	OnToggleExclude func(wellID string)
}

func plateHeatmapDims(format int) (int, int) {
	switch format {
	case 24:
		return 4, 6
	case 48:
		return 6, 8
	case 384:
		return 16, 24
	case 12:
		return 3, 4
	case 6:
		return 2, 3
	default:
		return 8, 12
	}
}

func plateHeatmapWellID(row, col int) string {
	return fmt.Sprintf("%s%d", string(rune('A'+row)), col+1)
}

func NewPlateHeatmapState(plateID, title string, format int, metric, unit string) *PlateHeatmapState {
	if format == 0 {
		format = 96
	}
	if strings.TrimSpace(title) == "" {
		title = fmt.Sprintf("%d 孔板", format)
	}
	return &PlateHeatmapState{PlateID: plateID, PlateTitle: title, Format: format, Metric: metric, Unit: unit, LayerMode: "heatmap", Wells: map[string]PlateHeatmapWell{}, Rev: ui.NewSignal(uint64(1))}
}

func (st *PlateHeatmapState) ensure() {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.Wells == nil {
		st.Wells = map[string]PlateHeatmapWell{}
	}
	if st.Format == 0 {
		st.Format = 96
	}
	if st.LayerMode == "" {
		st.LayerMode = "heatmap"
	}
}

func (st *PlateHeatmapState) Counts() (ok, missing, overflow, excluded int) {
	if st == nil {
		return
	}
	rows, cols := plateHeatmapDims(st.Format)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			w, present := st.Wells[plateHeatmapWellID(r, c)]
			if !present {
				missing++
				continue
			}
			switch w.Status {
			case "ok":
				ok++
			case "overflow":
				overflow++
			case "excluded":
				excluded++
			default:
				missing++
			}
		}
	}
	return
}

func (st *PlateHeatmapState) valueRange() (float64, float64, bool) {
	var lo, hi float64
	found := false
	for _, w := range st.Wells {
		if strings.EqualFold(strings.TrimSpace(w.Role), "edge_pbs") {
			continue
		}
		if w.Status == "ok" && w.Value != nil {
			v := *w.Value
			if !found || v < lo {
				lo = v
			}
			if !found || v > hi {
				hi = v
			}
			found = true
		}
	}
	return lo, hi, found
}

func RenderPlateHeatmap(tok tokens.Tokens, st *PlateHeatmapState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	st.ensure()
	rows, cols := plateHeatmapDims(st.Format)
	ok, missing, overflow, excluded := st.Counts()
	lo, hi, hasRange := st.valueRange()

	// deterministic group order -> palette index
	gids := map[string]bool{}
	for _, w := range st.Wells {
		if w.GroupID != "" {
			gids[w.GroupID] = true
		}
	}
	glist := make([]string, 0, len(gids))
	for g := range gids {
		glist = append(glist, g)
	}
	sort.Strings(glist)
	gidx := map[string]int{}
	for i, g := range glist {
		gidx[g] = i
	}
	pal := tokens.CategoricalPalette(tok.Dark)
	groupColor := func(w PlateHeatmapWell) s.Color {
		if len(pal) == 0 {
			return tok.Accent
		}
		return pal[gidx[w.GroupID]%len(pal)]
	}

	return ui.Column().Key("w2-plate-heatmap").Style(
		s.Width(s.Fill), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface),
		s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		wave1Show(st.Rev, func() {
			// Header
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				title := st.PlateTitle
				if title == "" {
					title = fmt.Sprintf("%d 孔板", st.Format)
				}
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true))
				if st.Metric != "" {
					lbl := st.Metric
					if st.Unit != "" {
						lbl += " (" + st.Unit + ")"
					}
					ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
				}
				ui.Spacer()
				wave1PillKey(tok, "w2-heat:layer-heatmap", "读数热图", st.LayerMode != "groups", func() {
					st.LayerMode = "heatmap"
					bumpRev(st.Rev)
				})
				wave1PillKey(tok, "w2-heat:layer-groups", "分组排布", st.LayerMode == "groups", func() {
					st.LayerMode = "groups"
					bumpRev(st.Rev)
				})
			})
			// Counts strip with semantic geo.StatusGlyph icons
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
					geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(11), geo.WithStatusLabel("有效"))
					ui.Text(fmt.Sprintf("ok %d", ok)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.SuccessText), s.SingleLine(true))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
					geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(11), geo.WithStatusLabel("缺失"))
					ui.Text(fmt.Sprintf("missing %d", missing)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.NeutralText), s.SingleLine(true))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
					geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(11), geo.WithStatusLabel("溢出"))
					ui.Text(fmt.Sprintf("overflow %d", overflow)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.DangerText), s.SingleLine(true))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
					geo.StatusGlyph(tok, geo.StatusExcluded, geo.WithStatusSize(11), geo.WithStatusLabel("排除"))
					ui.Text(fmt.Sprintf("excluded %d", excluded)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.WarningText), s.SingleLine(true))
				})
				ui.Spacer()
				if hasRange {
					ui.Text(fmt.Sprintf("min %s · max %s%s", formatFloatCleanZero(lo), formatFloatCleanZero(hi), unitSuffix(st.Unit))).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(float32(tok.Spacing4)*0.25), s.Background(tok.HairlineDivider))

			// Grid
			cellH := float32(tok.Spacing24) + float32(tok.Spacing8)
			if cols >= 24 {
				cellH = float32(tok.Spacing16) + float32(tok.Spacing4)
			} else if mobile {
				cellH = float32(tok.Spacing24)
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
				// column header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Box().Style(s.Width(float32(tok.Spacing16)), s.NoShrink(true))
					for c := 0; c < cols; c++ {
						ui.Text(fmt.Sprintf("%d", c+1)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.Grow(1), s.SingleLine(true))
					}
				})
				for r := 0; r < rows; r++ {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(string(rune('A'+r))).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.Width(float32(tok.Spacing16)), s.Align(s.Center), s.SingleLine(true))
						for c := 0; c < cols; c++ {
							wellID := plateHeatmapWellID(r, c)
							w, present := st.Wells[wellID]
							status := "missing"
							if present && w.Status != "" {
								status = w.Status
							}
							bg, fg, bd := tok.NeutralBg, tok.NeutralText, tok.BorderSubtle
							label := wellID
							switch {
							case st.LayerMode == "groups" && present && w.GroupID != "":
								bg = groupColor(w)
								fg = tok.Surface
								bd = bg
								if w.GroupName != "" {
									label = w.GroupName
								}
							case status == "overflow":
								bg, fg, bd = tok.DangerBg, tok.DangerText, tok.Danger
								label = "over"
								if w.Value != nil {
									label = formatFloatCleanZero(*w.Value)
								}
							case status == "excluded":
								bg, fg, bd = tok.Elevated, tok.WarningText, tok.Warning
								label = "✕"
							case status == "ok" && w.Value != nil && hasRange:
								t := 0.0
								if hi > lo {
									t = (*w.Value - lo) / (hi - lo)
								}
								bg = tok.Accent.Alpha(float32(0.12 + 0.68*t))
								fg = tok.Text
								if t > 0.65 {
									fg = tok.Surface
								}
								bd = tok.Accent.Alpha(0.45)
								label = formatFloatCleanZero(*w.Value)
							case status == "ok":
								bg, fg, bd = tok.AccentSoftBg, tok.AccentText, tok.Accent
								if w.Value != nil {
									label = formatFloatCleanZero(*w.Value)
								}
							default: // missing
								bg, fg, bd = tok.NeutralBg, tok.NeutralText, tok.BorderSubtle
								label = "·"
							}
							if st.SelectedWell == wellID {
								bd = tok.Text
								fg = tok.Text
								if status == "ok" && hasRange && w.Value != nil {
									// keep readable
								}
							}
							btn := ui.ButtonBase().Key("w2-heat:well:" + wellID).Label(wellID)
							btn.Style(s.Grow(1), s.MinWidth(float32(tok.Spacing12)), s.Height(cellH), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(1), s.BorderColor(bd), s.Align(s.Center), s.Justify(s.Center), s.Padding(float32(tok.Spacing4)*0.5))
							btn.Children(func() {
								ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true), s.Align(s.Center))
							})
							btn.OnClick(func() {
								wid := wellID
								st.SelectedWell = wid
								if st.OnSelectWell != nil {
									st.OnSelectWell(wid)
								}
								bumpRev(st.Rev)
							})
						}
					})
				}
			})

			// Scale legend
			if st.LayerMode != "groups" && hasRange {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("低").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					ui.Box().Style(s.Width(float32(tok.Spacing48)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Accent.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle))
					ui.Box().Style(s.Width(float32(tok.Spacing48)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Accent.Alpha(0.45)), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle))
					ui.Box().Style(s.Width(float32(tok.Spacing48)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Accent.Alpha(0.8)), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle))
					ui.Text("高").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					ui.Text(fmt.Sprintf("%s .. %s%s", formatFloatCleanZero(lo), formatFloatCleanZero(hi), unitSuffix(st.Unit))).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
					ui.Spacer()
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
						geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(11), geo.WithStatusLabel("有效"))
						ui.Text("有效").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.SuccessText), s.SingleLine(true))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
						geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(11), geo.WithStatusLabel("overflow"))
						ui.Text("overflow").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText), s.SingleLine(true))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
						geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(11), geo.WithStatusLabel("missing"))
						ui.Text("missing").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
						geo.StatusGlyph(tok, geo.StatusExcluded, geo.WithStatusSize(11), geo.WithStatusLabel("excluded"))
						ui.Text("excluded").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText), s.SingleLine(true))
					})
				})
			}

			// Inspector strip
			if st.SelectedWell != "" {
				w, present := st.Wells[st.SelectedWell]
				ui.Box().Style(s.Width(s.Fill), s.Height(float32(tok.Spacing4)*0.25), s.Background(tok.HairlineDivider))
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text(st.SelectedWell).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
					if present {
						if w.GroupName != "" {
							ui.Text(w.GroupName).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
						}
						if w.SampleID != "" {
							ui.Text(w.SampleID).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
						}
						valText := "missing"
						if w.Value != nil {
							valText = formatFloatCleanZero(*w.Value) + unitSuffix(st.Unit)
						} else if w.RawValue != "" {
							valText = w.RawValue
						}
						ui.Text(valText).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
						tone := "ready"
						switch w.Status {
						case "overflow":
							tone = "danger"
						case "excluded":
							tone = "warning"
						case "missing", "":
							tone = "draft"
						}
						stText := w.Status
						if stText == "" {
							stText = "missing"
						}
						wave1StatusBadge(tok, stText, tone)
						if w.ExcludeReason != "" {
							ui.Text(w.ExcludeReason).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
						}
						if !st.ReadOnly {
							isExcluded := w.Status == "excluded"
							lbl := "排除该孔"
							if isExcluded {
								lbl = "恢复该孔"
							}
							wave1PillKey(tok, "w2-heat:toggle-exclude:"+st.SelectedWell, lbl, isExcluded, func() {
								wid := st.SelectedWell
								cur := st.Wells[wid]
								if cur.Status == "excluded" {
									if cur.Value != nil {
										cur.Status = "ok"
									} else {
										cur.Status = "missing"
									}
									cur.ExcludeReason = ""
								} else {
									cur.Status = "excluded"
									if cur.ExcludeReason == "" {
										cur.ExcludeReason = "手动排除"
									}
								}
								st.Wells[wid] = cur
								if st.OnToggleExclude != nil {
									st.OnToggleExclude(wid)
								}
								bumpRev(st.Rev)
							})
						}
					} else {
						wave1StatusBadge(tok, "missing", "draft")
					}
				})
			}
		})
	})
}

func unitSuffix(u string) string {
	if strings.TrimSpace(u) == "" {
		return ""
	}
	return " " + u
}
