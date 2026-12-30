package vizui

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ImageCompareBlockState holds SC-32 multi-condition Facet image comparison state.
type ImageCompareBlockState struct {
	ID            string
	Title         string
	Embedded      bool
	Density       string // "micro" | "small" | "medium" | "large"
	Mode          string // "design" | "reading" | "run"
	ReadOnly      bool
	DebugMode     bool
	Model         asterdoc.ImageCompareModel
	ActiveChannel string // optional mobile filter ("" = all)
	SelectedSlot  string
	StatusNotice  string
	Rev           *ui.Signal[uint64]
	LoadImage     func(assetPath string) ui.ImageSource
	OnPickImport  func(slotID string)
	OnChange      func()
}

func NewImageCompareBlockState(id string, model asterdoc.ImageCompareModel) *ImageCompareBlockState {
	if strings.TrimSpace(model.Title) == "" {
		model.Title = "多条件显微图像对照"
	}
	if model.DefaultScaleBarUm <= 0 {
		model.DefaultScaleBarUm = 50
	}
	model.Conditions = append([]string(nil), model.Conditions...)
	model.Channels = append([]string(nil), model.Channels...)
	slotsCopy := make([]asterdoc.ImagePanelSlot, len(model.Slots))
	for i, sl := range model.Slots {
		sl.ROIs = append([]asterdoc.ImageROIBox(nil), sl.ROIs...)
		slotsCopy[i] = sl
	}
	model.Slots = slotsCopy
	return &ImageCompareBlockState{
		ID:      id,
		Title:   model.Title,
		Density: "medium",
		Mode:    "design",
		Model:   model,
		Rev:     ui.NewSignal(uint64(1)),
	}
}

func (st *ImageCompareBlockState) notify() {
	bumpRev(st.Rev)
	if st.OnChange != nil {
		st.OnChange()
	}
}

func (st *ImageCompareBlockState) AddCondition(cond string) {
	if st == nil || st.ReadOnly || st.Mode != "design" {
		return
	}
	if strings.TrimSpace(cond) == "" {
		cond = fmt.Sprintf("Condition %d", len(st.Model.Conditions)+1)
	}
	st.Model.Conditions = append(st.Model.Conditions, cond)
	channels := st.Model.Channels
	if len(channels) == 0 {
		channels = []string{"DAPI", "Merge"}
		st.Model.Channels = channels
	}
	for _, ch := range channels {
		st.Model.Slots = append(st.Model.Slots, asterdoc.ImagePanelSlot{
			SlotID:     fmt.Sprintf("slot-%d", len(st.Model.Slots)+1),
			Condition:  cond,
			Channel:    ch,
			FOVIndex:   1,
			ScaleBarUm: st.Model.DefaultScaleBarUm,
			Status:     "empty",
		})
	}
	st.notify()
}

func (st *ImageCompareBlockState) AddChannel(ch string) {
	if st == nil || st.ReadOnly || st.Mode != "design" {
		return
	}
	if strings.TrimSpace(ch) == "" {
		ch = fmt.Sprintf("Ch-%d", len(st.Model.Channels)+1)
	}
	st.Model.Channels = append(st.Model.Channels, ch)
	conds := st.Model.Conditions
	if len(conds) == 0 {
		conds = []string{"Control"}
		st.Model.Conditions = conds
	}
	for _, cond := range conds {
		st.Model.Slots = append(st.Model.Slots, asterdoc.ImagePanelSlot{
			SlotID:     fmt.Sprintf("slot-%d", len(st.Model.Slots)+1),
			Condition:  cond,
			Channel:    ch,
			FOVIndex:   1,
			ScaleBarUm: st.Model.DefaultScaleBarUm,
			Status:     "empty",
		})
	}
	st.notify()
}

// AddNonDestructiveROI appends an overlay ROI box to a captured slot without altering image bytes or SHA-256.
func (st *ImageCompareBlockState) AddNonDestructiveROI(slotID, label string) {
	if st == nil || st.ReadOnly {
		return
	}
	for i := range st.Model.Slots {
		if st.Model.Slots[i].SlotID == slotID {
			if st.Model.Slots[i].Status != "captured" {
				st.StatusNotice = "仅已采集图像槽可添加 ROI 标注"
				bumpRev(st.Rev)
				return
			}
			n := len(st.Model.Slots[i].ROIs) + 1
			if strings.TrimSpace(label) == "" {
				label = fmt.Sprintf("ROI-%d", n)
			}
			off := float64((n-1)%3) * 0.14
			st.Model.Slots[i].ROIs = append(st.Model.Slots[i].ROIs, asterdoc.ImageROIBox{
				ID:       fmt.Sprintf("roi-%d", n),
				Label:    label,
				X:        0.18 + off,
				Y:        0.22 + off*0.6,
				W:        0.26,
				H:        0.26,
				ColorKey: "accent",
			})
			st.StatusNotice = ""
			st.notify()
			return
		}
	}
}

// MarkSlotMissingOrAbnormal records FOV loss/abnormality explicitly on a slot.
func (st *ImageCompareBlockState) MarkSlotMissingOrAbnormal(slotID, status, reason string) {
	if st == nil || st.ReadOnly {
		return
	}
	for i := range st.Model.Slots {
		if st.Model.Slots[i].SlotID == slotID {
			if st.Model.Slots[i].Confirmed && st.Model.Slots[i].Status == "captured" {
				st.StatusNotice = fmt.Sprintf("图像槽 %s 已确认归档，禁止静默覆盖原图", slotID)
				bumpRev(st.Rev)
				return
			}
			if status != "abnormal" {
				status = "missing"
			}
			if strings.TrimSpace(reason) == "" {
				reason = "视野缺失/对焦异常"
			}
			st.Model.Slots[i].Status = status
			st.Model.Slots[i].MissingReason = reason
			st.StatusNotice = ""
			st.notify()
			return
		}
	}
}

// RenderImageCompareBlock renders SC-32 inside a surface container.
func RenderImageCompareBlock(tok tokens.Tokens, st *ImageCompareBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Key("sc32-img-root:"+st.ID).Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderImageCompareContent(tok, st, mobile)
	})
}

// RenderImageCompareContent renders SC-32 across 4 densities and 3 modes.
func RenderImageCompareContent(tok tokens.Tokens, st *ImageCompareBlockState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		density := normalizeDensityTier(st.Density)
		m := st.Model
		diags := asterdoc.ValidateImageCompare(m)
		title := strings.TrimSpace(m.Title)
		if title == "" {
			title = strings.TrimSpace(st.Title)
		}
		if title == "" {
			title = "多条件显微图像对照"
		}

		capturedN, emptyN, missingN, externalLargeN := 0, 0, 0, 0
		for _, sl := range m.Slots {
			switch sl.Status {
			case "captured":
				capturedN++
				if sl.SizeBytes > 2<<20 {
					externalLargeN++
				}
			case "missing", "abnormal":
				missingN++
			default:
				emptyN++
			}
		}

		if density == "micro" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				microBadge := "图像对照"
				if st.DebugMode {
					microBadge = "SC-32"
				}
				wave1StatusBadge(tok, microBadge, "accent")
				ui.Text(title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Spacer()
				ui.Text(fmt.Sprintf("%d 组×%d 通道 · 已采 %d / 缺失 %d",
					len(m.Conditions), len(m.Channels), capturedN, missingN)).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
			return
		}

		hasCalibratedScale := false
		for _, sl := range m.Slots {
			if sl.Status == "captured" && asterdoc.ComputeScaleBarSpec(sl).Valid {
				hasCalibratedScale = true
				break
			}
		}
		// Header row
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			if !st.Embedded {
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			}
			wave1StatusBadge(tok, fmt.Sprintf("已归档 %d/%d", capturedN, len(m.Slots)), "accent")
			if missingN > 0 {
				wave1StatusBadge(tok, fmt.Sprintf("异常/缺失 %d", missingN), "warning")
			}
			if externalLargeN > 0 {
				wave1StatusBadge(tok, fmt.Sprintf(">2 MiB 外置 %d", externalLargeN), "success")
			}
			if hasCalibratedScale && m.DefaultScaleBarUm > 0 {
				wave1StatusBadge(tok, fmt.Sprintf("标尺 %.0f µm", m.DefaultScaleBarUm), "neutral")
			} else if capturedN > 0 {
				wave1StatusBadge(tok, "待校准比例尺", "warning")
			}
			ui.Spacer()
			if !st.ReadOnly && st.Mode == "design" {
				wave1PillKey(tok, "sc32-add-cond:"+st.ID, "+ 条件组", false, func() { st.AddCondition("") })
				wave1PillKey(tok, "sc32-add-chan:"+st.ID, "+ 通道", false, func() { st.AddChannel("") })
			}
		})

		if st.StatusNotice != "" {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.WarningBg),
				s.BorderWidth(1),
				s.BorderColor(tok.Warning.Alpha(0.35)),
			).Children(func() {
				ui.Text(st.StatusNotice).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
			})
		}

		if density == "small" {
			ui.Text(fmt.Sprintf("%d 条件 × %d 通道（待采 %d · 已采 %d · 缺失 %d）",
				len(m.Conditions), len(m.Channels), emptyN, capturedN, missingN)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
			return
		}

		if len(m.Slots) == 0 {
			ui.Text("暂无图像对照槽，点击“+ 条件组”或“+ 通道”构建对照阵列。").Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
			)
			return
		}

		// Mobile channel filter chips
		if mobile && len(m.Channels) > 1 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				wave1PillKey(tok, "sc32-mch:"+st.ID+":all", "全部通道", st.ActiveChannel == "", func() {
					st.ActiveChannel = ""
					bumpRev(st.Rev)
				})
				for _, ch := range m.Channels {
					cName := ch
					wave1PillKey(tok, "sc32-mch:"+st.ID+":"+cName, cName, st.ActiveChannel == cName, func() {
						st.ActiveChannel = cName
						bumpRev(st.Rev)
					})
				}
			})
		}

		if mobile {
			renderImageCompareMobileStack(tok, st)
		} else {
			renderImageCompareFacetGrid(tok, st)
		}

		// Scientific validation banners
		for _, d := range diags {
			bg, fg, bd := tok.WarningBg, tok.WarningText, tok.Warning.Alpha(0.35)
			gState := geo.StatusBlocked
			if d.Severity == "error" {
				bg, fg, bd = tok.RecessedWell, tok.Text, tok.BorderSubtle
				gState = geo.StatusDanger
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bd),
			).Children(func() {
				geo.StatusGlyph(tok, gState, geo.WithStatusSize(12), geo.WithStatusLabel(d.Severity))
				ui.Text(d.Message).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
			})
		}
	})
}

func renderImageCompareFacetGrid(tok tokens.Tokens, st *ImageCompareBlockState) {
	m := st.Model
	conds := m.Conditions
	if len(conds) == 0 {
		conds = []string{"Control"}
	}
	chans := m.Channels
	if len(chans) == 0 {
		chans = []string{"Merge"}
	}
	slotByKey := map[string]asterdoc.ImagePanelSlot{}
	for _, sl := range m.Slots {
		slotByKey[sl.Condition+"::"+sl.Channel] = sl
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		// Channel column header
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Box().Style(s.Width(104), s.NoShrink(true)).Children(func() {
				ui.Text("条件 / 样本").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
			})
			for _, ch := range chans {
				cName := ch
				ui.Box().Style(s.Grow(1), s.MinWidth(140), s.Align(s.Center)).Children(func() {
					ui.Text(cName).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				})
			}
		})

		for _, cond := range conds {
			cnd := cond
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Column().Style(s.Width(104), s.NoShrink(true), s.Justify(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text(cnd).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				})
				for _, ch := range chans {
					sl, ok := slotByKey[cnd+"::"+ch]
					if !ok {
						sl = asterdoc.ImagePanelSlot{
							SlotID:     fmt.Sprintf("%s-%s", cnd, ch),
							Condition:  cnd,
							Channel:    ch,
							ScaleBarUm: m.DefaultScaleBarUm,
							Status:     "empty",
						}
					}
					ui.Box().Style(s.Grow(1), s.MinWidth(140)).Children(func() {
						renderImageSlotPanel(tok, st, sl)
					})
				}
			})
		}
	})
}

func renderImageCompareMobileStack(tok tokens.Tokens, st *ImageCompareBlockState) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		for _, sl := range st.Model.Slots {
			if st.ActiveChannel != "" && sl.Channel != st.ActiveChannel {
				continue
			}
			renderImageSlotPanel(tok, st, sl)
		}
	})
}

func renderImageSlotPanel(tok tokens.Tokens, st *ImageCompareBlockState, sl asterdoc.ImagePanelSlot) {
	sb := asterdoc.ComputeScaleBarSpec(sl)
	var loadedImg ui.ImageSource
	if sl.Status == "captured" && sl.AssetPath != "" && st.LoadImage != nil {
		loadedImg = st.LoadImage(sl.AssetPath)
	}
	pal := tokens.CategoricalPalette(tok.Dark)
	darkTok := tokens.DarkTokens()

	ui.Column().Key("sc32-slot:"+st.ID+":"+sl.SlotID).Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(darkTok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(darkTok.BorderSubtle),
		s.Gap(float32(tok.Spacing4)),
	).Children(func() {
		// Top caption inside darkroom card
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
			lbl := fmt.Sprintf("%s · %s", sl.Condition, sl.Channel)
			if sl.SampleID != "" {
				lbl = fmt.Sprintf("%s · %s", sl.SampleID, sl.Channel)
			}
			ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(darkTok.Text))
			ui.Spacer()
			if sl.Confirmed {
				geo.StatusGlyph(darkTok, geo.StatusLocked, geo.WithStatusSize(11), geo.WithStatusLabel("已锁定"))
				wave1StatusBadge(tok, "已锁定", "success")
			}
		})

		// Image viewport / Empty placeholder / Missing badge
		panelH := float32(116)
		if sl.Status == "captured" {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(panelH),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(darkTok.Surface),
				s.BorderWidth(1),
				s.BorderColor(darkTok.BorderSubtle),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				if loadedImg != nil {
					p.Image(loadedImg, r, ui.Contain)
				} else {
					// Clean darkroom specimen placeholder when image bytes are stored externally
					p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + 8, W: r.W - 16, H: r.H - 16}, darkTok.Elevated, 3)
					ts := p.ShapeText(firstNonEmptyStr(sl.OrigName, sl.SlotID), s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(ts, r.X+12, r.Y+12, darkTok.TextMuted)
				}
				imgRect := r
				if sl.WidthPx > 0 && sl.HeightPx > 0 && r.W > 0 && r.H > 0 {
					natRatio := float32(sl.WidthPx) / float32(sl.HeightPx)
					boxRatio := r.W / r.H
					if natRatio > boxRatio {
						h := r.W / natRatio
						imgRect = ui.Rect{X: r.X, Y: r.Y + (r.H-h)*0.5, W: r.W, H: h}
					} else {
						w := r.H * natRatio
						imgRect = ui.Rect{X: r.X + (r.W-w)*0.5, Y: r.Y, W: w, H: r.H}
					}
				}
				// Non-destructive ROI boxes aligned to true ui.Contain image bounds
				for rIdx, roi := range sl.ROIs {
					rx := imgRect.X + float32(roi.X)*imgRect.W
					ry := imgRect.Y + float32(roi.Y)*imgRect.H
					rw := float32(roi.W) * imgRect.W
					rh := float32(roi.H) * imgRect.H
					if rw < 8 {
						rw = 8
					}
					if rh < 8 {
						rh = 8
					}
					roiCol := tok.Warning
					if len(pal) > 0 {
						roiCol = pal[rIdx%len(pal)]
					}
					p.Border(ui.Rect{X: rx, Y: ry, W: rw, H: rh}, roiCol, 1.5, 2)
					rts := p.ShapeText(roi.Label, s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(rts, rx+2, max(imgRect.Y+2, ry-float32(rts.Height)-1), roiCol)
				}
				// Calibrated physical scale bar (bottom-right of true image rect)
				if sb.Valid {
					barW := float32(sb.BarFraction) * imgRect.W
					if barW < 10 {
						barW = 10
					}
					if barW > imgRect.W*0.6 {
						barW = imgRect.W * 0.6
					}
					bx := imgRect.X + imgRect.W - barW - 10
					by := imgRect.Y + imgRect.H - 12
					p.Fill(ui.Rect{X: bx, Y: by, W: barW, H: 3}, darkTok.Text, 1)
					sts := p.ShapeText(sb.Label, s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(sts, bx+(barW-float32(sts.Width))*0.5, by-float32(sts.Height)-2, darkTok.Text)
				}
			})
		} else {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Height(panelH),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(darkTok.Surface),
				s.BorderWidth(1),
				s.BorderColor(darkTok.BorderSubtle),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Padding(float32(tok.Spacing8)),
			).Children(func() {
				if sl.Status == "missing" || sl.Status == "abnormal" {
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(darkTok, geo.StatusBlocked, geo.WithStatusSize(12), geo.WithStatusLabel("视野缺失"))
						ui.Text("视野缺失：" + firstNonEmptyStr(sl.MissingReason, "未记录原因")).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(darkTok.Warning),
						)
					})
				} else {
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(darkTok, geo.StatusPlanned, geo.WithStatusSize(11), geo.WithStatusLabel("待采集"))
						ui.Text("空图槽 · 待采集").Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(darkTok.TextMuted),
						)
					})
				}
			})
		}

		// Metadata & SHA-256 provenance line
		if sl.Status == "captured" {
			var metaParts []string
			if sl.Objective != "" {
				metaParts = append(metaParts, sl.Objective)
			}
			if sl.ExposureMs > 0 {
				metaParts = append(metaParts, fmt.Sprintf("%.0f ms", sl.ExposureMs))
			}
			if sl.UmPerPixel > 0 {
				metaParts = append(metaParts, fmt.Sprintf("%.2f µm/px", sl.UmPerPixel))
			} else {
				metaParts = append(metaParts, "未校准比例尺")
			}
			if sl.SizeBytes > 0 {
				metaParts = append(metaParts, fmt.Sprintf("%.2f MiB", float64(sl.SizeBytes)/float64(1<<20)))
			}
			if len(sl.SHA256) >= 8 {
				metaParts = append(metaParts, "SHA:"+sl.SHA256[:8])
			}
			if len(metaParts) > 0 {
				ui.Text(strings.Join(metaParts, " · ")).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(darkTok.TextMuted),
				)
			}
		}

		// Actions in Run/Design
		if !st.ReadOnly && (st.Mode == "run" || st.Mode == "design") {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				if st.OnPickImport != nil && !sl.Confirmed {
					lbl := "导入图像"
					if sl.Status == "captured" {
						lbl = "替换"
					}
					wave1PillKey(tok, fmt.Sprintf("sc32-imp:%s:%s", st.ID, sl.SlotID), lbl, false, func() {
						st.OnPickImport(sl.SlotID)
					})
				}
				if sl.Status == "captured" {
					wave1PillKey(tok, fmt.Sprintf("sc32-roi:%s:%s", st.ID, sl.SlotID), "+ ROI", false, func() {
						st.AddNonDestructiveROI(sl.SlotID, "")
					})
				} else if sl.Status == "empty" {
					wave1PillKey(tok, fmt.Sprintf("sc32-miss:%s:%s", st.ID, sl.SlotID), "记缺失", false, func() {
						st.MarkSlotMissingOrAbnormal(sl.SlotID, "missing", "视野缺失")
					})
				}
			})
		}
	})
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
