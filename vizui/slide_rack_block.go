package vizui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SlideRackBlockState holds SC-04 slide, section, staining region, panel, and rack slot state.
type SlideRackBlockState struct {
	ID          string
	Title       string
	Embedded    bool
	Density     string // "micro" | "small" | "medium" | "large"
	Mode        string // "design" | "reading" | "run"
	ReadOnly       bool
	ExpandedEdit   bool   // XC-2026-005 D-XC005-1: mobile read-only preview default
	ShowDetails    bool   // SCI-005.5 P3 collapsible details drawer
	OnOpenExpanded func() // Optional host full-screen editor callback
	DebugMode      bool
	Model       asterdoc.SlideRackModel
	RunStages   map[string]string // slotID -> "待固定" | "封闭中" | "一抗" | "二抗" | "已封片" | "脱片异常"
	Rev         *ui.Signal[uint64]
	OnChange    func()
	OnSyncAlloc func()
}

func NewSlideRackBlockState(id string, model asterdoc.SlideRackModel) *SlideRackBlockState {
	if strings.TrimSpace(model.Title) == "" {
		model.Title = "玻片与染色架布局"
	}
	if model.DefaultVolumePerRegionUL <= 0 {
		model.DefaultVolumePerRegionUL = 100
	}
	return &SlideRackBlockState{
		ID:        id,
		Title:     model.Title,
		Density:   "medium",
		Mode:      "design",
		Model:     model,
		RunStages: map[string]string{},
		Rev:       ui.NewSignal(uint64(1)),
	}
}

func (st *SlideRackBlockState) notify() {
	bumpRev(st.Rev)
	if st.OnChange != nil {
		st.OnChange()
	}
}

func (st *SlideRackBlockState) ToggleExpanded() {
	if st == nil {
		return
	}
	if !st.ExpandedEdit && st.OnOpenExpanded != nil {
		st.OnOpenExpanded()
		return
	}
	st.ExpandedEdit = !st.ExpandedEdit
	bumpRev(st.Rev)
}

func (st *SlideRackBlockState) AddSampleSlide() {
	if st == nil || st.ReadOnly || st.Mode != "design" {
		return
	}
	nextSlot := len(st.Model.Regions) + 1
	sampleNum := 0
	slideNum := 0
	seenSlides := map[string]bool{}
	for _, r := range st.Model.Regions {
		if r.Role != "negative_control" {
			sampleNum++
		}
		if r.SlideID != "" && !seenSlides[r.SlideID] {
			seenSlides[r.SlideID] = true
			slideNum++
		}
	}
	sid := fmt.Sprintf("S%02d", sampleNum+1)
	slideID := fmt.Sprintf("Slide-%02d", slideNum+1)
	rackSlot := fmt.Sprintf("R1-%02d", slideNum+1)
	var pids []string
	if len(st.Model.Panels) > 0 {
		pids = []string{st.Model.Panels[0].ID}
	}
	st.Model.Regions = append(st.Model.Regions, asterdoc.StainingRegionSpec{
		SlotID:      strconv.Itoa(nextSlot),
		SlideID:     slideID,
		RackSlot:    rackSlot,
		RegionLabel: sid,
		RegionMode:  "independent",
		SampleID:    sid,
		GroupID:     "g-sample",
		SectionIDs:  []string{sid + "-sec1"},
		PanelIDs:    pids,
		Role:        "sample",
	})
	st.notify()
}

func (st *SlideRackBlockState) ToggleRegionMode(regionIdx int) {
	if st == nil || st.ReadOnly || st.Mode != "design" || regionIdx < 0 || regionIdx >= len(st.Model.Regions) {
		return
	}
	r := &st.Model.Regions[regionIdx]
	if r.RegionMode == "shared" {
		r.RegionMode = "independent"
	} else {
		r.RegionMode = "shared"
	}
	st.notify()
}

// localizedHostSpecies maps antibody host species names to researcher-facing Chinese labels
// while preserving canonical stored strings in YAML (shared by slide_rack and wb_membrane_cut).
func localizedHostSpecies(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "未设种属"
	}
	parts := strings.Split(s, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		switch strings.ToLower(tok) {
		case "rabbit", "rab":
			out = append(out, "兔源")
		case "mouse", "ms":
			out = append(out, "鼠源")
		case "goat":
			out = append(out, "山羊源")
		case "rat":
			out = append(out, "大鼠源")
		case "chicken":
			out = append(out, "鸡源")
		case "sheep":
			out = append(out, "绵羊源")
		case "donkey":
			out = append(out, "驴源")
		case "guinea pig", "guineapig":
			out = append(out, "豚鼠源")
		case "human":
			out = append(out, "人源")
		case "":
		default:
			out = append(out, tok)
		}
	}
	if len(out) == 0 {
		return "未设种属"
	}
	return strings.Join(out, " / ")
}

func (st *SlideRackBlockState) CyclePanelHost(panelIdx int) {
	if st == nil || st.ReadOnly || st.Mode != "design" || panelIdx < 0 || panelIdx >= len(st.Model.Panels) {
		return
	}
	hosts := []string{"Rabbit", "Mouse", "Goat", "Rat"}
	cur := st.Model.Panels[panelIdx].PrimaryHost
	next := hosts[0]
	for i, h := range hosts {
		if strings.EqualFold(h, cur) {
			next = hosts[(i+1)%len(hosts)]
			break
		}
	}
	st.Model.Panels[panelIdx].PrimaryHost = next
	st.notify()
}

func (st *SlideRackBlockState) AdvanceRunStage(slotID string) {
	if st == nil || st.ReadOnly || st.Mode != "run" {
		return
	}
	if st.RunStages == nil {
		st.RunStages = map[string]string{}
	}
	order := []string{"待固定", "封闭中", "一抗", "二抗", "已封片"}
	cur := st.RunStages[slotID]
	next := order[0]
	for i, sName := range order {
		if sName == cur {
			next = order[(i+1)%len(order)]
			break
		}
	}
	st.RunStages[slotID] = next
	st.notify()
}

func (st *SlideRackBlockState) ToggleExcludeRegion(regionIdx int, reason string) {
	if st == nil || st.ReadOnly || regionIdx < 0 || regionIdx >= len(st.Model.Regions) {
		return
	}
	r := &st.Model.Regions[regionIdx]
	r.Excluded = !r.Excluded
	if r.Excluded {
		if strings.TrimSpace(reason) == "" {
			reason = "脱片/干片异常"
		}
		r.ExcludeReason = reason
		if st.RunStages != nil {
			st.RunStages[r.SlotID] = "脱片异常"
		}
	} else {
		r.ExcludeReason = ""
	}
	st.notify()
}

// RenderSlideRackBlock renders SC-04 inside a clean panel container.
func RenderSlideRackBlock(tok tokens.Tokens, st *SlideRackBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Key("sc04-rack-root:"+st.ID).Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderSlideRackContent(tok, st, mobile)
	})
}

// RenderSlideRackContent renders SC-04 across 4 densities and 3 modes.
func RenderSlideRackContent(tok tokens.Tokens, st *SlideRackBlockState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		density := normalizeDensityTier(st.Density)
		counts := asterdoc.ComputeSlideRackCounts(st.Model)
		diags := asterdoc.ValidateSlideRack(st.Model)
		title := strings.TrimSpace(st.Model.Title)
		if title == "" {
			title = strings.TrimSpace(st.Title)
		}
		if title == "" {
			title = "玻片与染色架布局"
		}

		if density == "micro" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				microBadge := "玻片染色架"
				if st.DebugMode {
					microBadge = "SC-04"
				}
				wave1StatusBadge(tok, microBadge, "accent")
				ui.Text(title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Spacer()
				ui.Text(fmt.Sprintf("%d 玻片 · 一抗 %d 区 / 二抗 %d 区",
					counts.PhysicalSlideCount, counts.TotalPrimaryRegions, counts.TotalSecondaryRegions)).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
			return
		}

		// Header + 6-level spatial hierarchy strip
		mobileReadOnly := ShouldDefaultMobileReadOnly(mobile, st.ExpandedEdit)
		effectiveReadOnly := st.ReadOnly || mobileReadOnly

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			if !st.Embedded {
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			}
			wave1StatusBadge(tok, fmt.Sprintf("原始样本 %d", counts.OriginalSampleCount), "accent")
			wave1StatusBadge(tok, fmt.Sprintf("切片 %d · 玻片 %d · 槽位 %d", counts.SectionCount, counts.PhysicalSlideCount, counts.RackSlotCount), "neutral")
			wave1StatusBadge(tok, fmt.Sprintf("一抗 %d 区 / 二抗 %d 区", counts.TotalPrimaryRegions, counts.TotalSecondaryRegions), "info")
			ui.Spacer()
			if !effectiveReadOnly && st.Mode == "design" && st.OnSyncAlloc != nil {
				wave1PillKey(tok, "sc04-sync-alloc:"+st.ID, "从样本矩阵同步", false, st.OnSyncAlloc)
			}
			wave1DetailsToggle(tok, "sc04-details:"+st.ID, st.ShowDetails, "配液明细", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(st.Rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured KPI strip (P1: reagent region counts, P2: physical hierarchy)
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "一抗区", fmt.Sprintf("%d 区", counts.TotalPrimaryRegions), true) },
			func() { wave1KPIItem(tok, "二抗区", fmt.Sprintf("%d 区", counts.TotalSecondaryRegions), true) },
			func() { wave1KPIItem(tok, "原始样本", fmt.Sprintf("%d", counts.OriginalSampleCount), false) },
			func() { wave1KPIItem(tok, "玻片 / 槽位", fmt.Sprintf("%d / %d", counts.PhysicalSlideCount, counts.RackSlotCount), false) },
		)

		if mobile {
			wave1MobilePreviewGateBar(tok, "sc04-mobile-edit:"+st.ID, st.ExpandedEdit, st.ToggleExpanded)
		}

		if density == "small" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
				for idx, pn := range st.Model.Panels {
					pal := resolveMarkerPalette(tok, idx)
					pCnt := counts.PrimaryRegionsByPanel[pn.ID]
					sCnt := counts.SecondaryRegionsByPanel[pn.ID]
					ui.Row().Style(
						s.Grow(1),
						s.MinWidth(150),
						s.Align(s.Center),
						s.Gap(float32(tok.Spacing8)),
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
						s.Background(tok.RecessedWell),
						s.BorderWidth(0),
					).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(pal.Dot))
						ui.Text(pn.Label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						ui.Spacer()
						ui.Text(fmt.Sprintf("一抗 %d / 二抗 %d", pCnt, sCnt)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
					})
				}
			})
			return
		}

		// Staining Panels summary & host species controls
		if len(st.Model.Panels) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("染色面板").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				for idx, pn := range st.Model.Panels {
					pIdx := idx
					panel := pn
					pCnt := counts.PrimaryRegionsByPanel[panel.ID]
					sCnt := counts.SecondaryRegionsByPanel[panel.ID]
					host := localizedHostSpecies(panel.PrimaryHost)
					lbl := fmt.Sprintf("%s (%s) · 一抗 %d / 二抗 %d", panel.Label, host, pCnt, sCnt)
					wave1PillKey(tok, fmt.Sprintf("sc04-panel:%s:%d", st.ID, pIdx), lbl, false, func() {
						if !effectiveReadOnly && st.Mode == "design" {
							st.CyclePanelHost(pIdx)
						}
					})
				}
				if !effectiveReadOnly && st.Mode == "design" {
					ui.Spacer()
					wave1PillKey(tok, "sc04-add-slide:"+st.ID, "+ 样本玻片", false, st.AddSampleSlide)
				}
			})
		}

		// Group sample regions by physical SlideID (keeping control slides strictly in separate bottom band)
		type slideGroup struct {
			slideID  string
			rackSlot string
			indices  []int
		}
		var sampleSlides []slideGroup
		slideIdxMap := map[string]int{}
		var controlIndices []int

		for i, reg := range st.Model.Regions {
			if reg.Role == "negative_control" || reg.Role == "no_primary_control" {
				controlIndices = append(controlIndices, i)
				continue
			}
			sid := reg.SlideID
			if sid == "" {
				sid = fmt.Sprintf("Slide-%02d", i+1)
			}
			if pos, ok := slideIdxMap[sid]; ok {
				sampleSlides[pos].indices = append(sampleSlides[pos].indices, i)
			} else {
				slideIdxMap[sid] = len(sampleSlides)
				sampleSlides = append(sampleSlides, slideGroup{
					slideID:  sid,
					rackSlot: reg.RackSlot,
					indices:  []int{i},
				})
			}
		}

		panelTone := map[string]int{}
		for i, pn := range st.Model.Panels {
			panelTone[pn.ID] = i
		}

		maxSlides := len(sampleSlides)
		if density == "medium" && maxSlides > 8 {
			maxSlides = 8
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			for sIdx := 0; sIdx < maxSlides; sIdx++ {
				sg := sampleSlides[sIdx]
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
					s.Background(tok.RecessedWell),
					s.BorderWidth(0),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text(sg.slideID).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
						if sg.rackSlot != "" {
							wave1StatusBadge(tok, "槽位 "+sg.rackSlot, "neutral")
						}
						ui.Spacer()
						ui.Text(fmt.Sprintf("%d 染色区域", len(sg.indices))).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
					})
					renderRegionRow := func() {
						for _, rIdx := range sg.indices {
							idx := rIdx
							reg := st.Model.Regions[idx]
							tone := 0
							if len(reg.PanelIDs) > 0 {
								tone = panelTone[reg.PanelIDs[0]]
							}
							pal := resolveMarkerPalette(tok, tone)
							bg := pal.Fill
							if reg.Excluded {
								bg = tok.DangerBg
							}
							modeTxt := "独立区"
							if reg.RegionMode == "shared" {
								modeTxt = "共享区"
							}
							ui.Row().Style(
								s.Grow(1),
								s.MinWidth(180),
								s.Align(s.Center),
								s.Wrap(true),
								s.Gap(float32(tok.Spacing4)),
								s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								s.Radius(float32(tok.ControlRadius)),
								s.Background(bg),
								s.BorderWidth(0),
							).Children(func() {
								ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(pal.Dot))
								ui.Text(fmt.Sprintf("#%s %s", reg.SlotID, reg.SampleID)).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
								ui.Text(fmt.Sprintf("%d切片 · %s · %s", max(1, len(reg.SectionIDs)), strings.Join(reg.PanelIDs, "+"), modeTxt)).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.TextColor(tok.TextMuted),
								)
								ui.Spacer()
								if reg.Excluded {
									wave1StatusBadge(tok, "异常排除", "danger")
								}
								if !effectiveReadOnly && st.Mode == "design" {
									wave1PillKey(tok, fmt.Sprintf("sc04-rmode:%s:%d", st.ID, idx), modeTxt, reg.RegionMode == "shared", func() {
										st.ToggleRegionMode(idx)
									})
								}
								if !effectiveReadOnly && st.Mode == "run" {
									stageLbl := st.RunStages[reg.SlotID]
									if stageLbl == "" {
										stageLbl = "待固定"
									}
									wave1PillKey(tok, fmt.Sprintf("sc04-rstage:%s:%s", st.ID, reg.SlotID), stageLbl, stageLbl == "已封片", func() {
										st.AdvanceRunStage(reg.SlotID)
									})
									exclLbl := "标异常"
									if reg.Excluded {
										exclLbl = "恢复"
									}
									wave1PillKey(tok, fmt.Sprintf("sc04-rexcl:%s:%d", st.ID, idx), exclLbl, reg.Excluded, func() {
										st.ToggleExcludeRegion(idx, "脱片/干片")
									})
								}
							})
						}
					}
					if mobile {
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(renderRegionRow)
					} else {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(renderRegionRow)
					}
				})
			}
			if maxSlides < len(sampleSlides) {
				ui.Text(fmt.Sprintf("其余 %d 张样本玻片已折叠（展开完整台面可查看全部 %d 张玻片）",
					len(sampleSlides)-maxSlides, len(sampleSlides))).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			}
		})

		// Dedicated bottom No-primary control group band (borderless recessed well)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
			s.Background(tok.RecessedWell),
			s.BorderWidth(0),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("独立二抗阴性对照玻片（无一抗）").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				ui.Spacer()
				ui.Text(fmt.Sprintf("共 %d 张 / %d 区域 · 计入二抗/封闭液，排除一抗", counts.ControlSlideCount, counts.ControlRegionCount)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
			if len(controlIndices) == 0 {
				ui.Text("暂无独立阴性对照片").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			} else {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					for idx, cIdx := range controlIndices {
						reg := st.Model.Regions[cIdx]
						if idx > 0 {
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Gap(float32(tok.Spacing8)),
							s.Padding(float32(tok.Spacing8), 0),
						).Children(func() {
							wave1StatusBadge(tok, "无一抗对照", "info")
							ui.Text(fmt.Sprintf("%s (%s)", reg.SlideID, strings.Join(reg.PanelIDs, "+"))).Style(
								s.FontSize(float32(tok.TextData)),
								s.FontWeight(s.Semibold),
								s.TextColor(tok.Text),
							)
							ui.Spacer()
							ui.Text("槽位 " + reg.RackSlot).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
					}
				})
			}
		})

		// Reagent scope summary strip (P3 collapsible drawer, SCI-005.5)
		if st.ShowDetails {
			panelKeys := make([]string, 0, len(counts.SecondaryRegionsByPanel))
			for k := range counts.SecondaryRegionsByPanel {
				panelKeys = append(panelKeys, k)
			}
			sort.Strings(panelKeys)
			if len(panelKeys) > 0 {
				var parts []string
				for _, pk := range panelKeys {
					parts = append(parts, fmt.Sprintf("%s: 一抗 %d 区 / 二抗 %d 区", pk, counts.PrimaryRegionsByPanel[pk], counts.SecondaryRegionsByPanel[pk]))
				}
				wave1AdvDrawer(tok, func() {
					wave1P2Text(tok, "配液区统计："+strings.Join(parts, " · "))
				})
			}
		}

		// Diagnostics
		for _, d := range diags {
			bg, fg := tok.WarningBg, tok.WarningText
			gState := geo.StatusBlocked
			sevLabel := "提醒"
			if d.Severity == "error" {
				bg, fg = tok.RecessedWell, tok.Text
				gState = geo.StatusDanger
				sevLabel = "严重冲突"
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(bg),
				s.BorderWidth(0),
			).Children(func() {
				geo.StatusGlyph(tok, gState, geo.WithStatusSize(12), geo.WithStatusLabel(sevLabel))
				ui.Text(d.Message).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
			})
		}
	})
}
