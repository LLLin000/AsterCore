package vizui

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AllocationMatrixBlockState holds SC-09 Sample × Assay mapping configuration and live UI state.
type AllocationMatrixBlockState struct {
	ID          string
	Title       string
	Embedded    bool
	Density     string // "micro" | "small" | "medium" | "large"
	Mode        string // "design" | "reading" | "run"
	ReadOnly    bool
	DebugMode   bool
	Model          asterdoc.AllocationMatrixModel
	RunProgress    map[string]string // "sampleID::assayKey" -> "pending" | "sampled" | "completed"
	SyncDiffNotice string
	ShowDetails    bool // SCI-005.5 P3 collapsible details drawer
	Rev            *ui.Signal[uint64]
	OnChange    func()
	OnSyncSlide func(asterdoc.AllocationMatrixModel)
}

func NewAllocationMatrixBlockState(id string, model asterdoc.AllocationMatrixModel) *AllocationMatrixBlockState {
	if strings.TrimSpace(model.Title) == "" {
		model.Title = "样本–检测分配矩阵"
	}
	return &AllocationMatrixBlockState{
		ID:          id,
		Title:       model.Title,
		Density:     "medium",
		Mode:        "design",
		Model:       model,
		RunProgress: map[string]string{},
		Rev:         ui.NewSignal(uint64(1)),
	}
}

func (st *AllocationMatrixBlockState) notify() {
	bumpRev(st.Rev)
	if st.OnChange != nil {
		st.OnChange()
	}
}

func (st *AllocationMatrixBlockState) AddSample() {
	if st == nil || st.ReadOnly || st.Mode == "run" || st.Mode == "reading" {
		return
	}
	n := len(st.Model.Samples) + 1
	sid := fmt.Sprintf("S%02d", n)
	assign := map[string]bool{}
	for _, a := range st.Model.Assays {
		assign[a.Key] = true
	}
	st.Model.Samples = append(st.Model.Samples, asterdoc.AllocationSampleRow{
		SampleID:    sid,
		Group:       "实验组",
		Role:        "sample",
		Assignments: assign,
	})
	st.notify()
}

func (st *AllocationMatrixBlockState) RemoveLastSample() {
	if st == nil || st.ReadOnly || st.Mode == "run" || st.Mode == "reading" || len(st.Model.Samples) <= 1 {
		return
	}
	st.Model.Samples = st.Model.Samples[:len(st.Model.Samples)-1]
	st.notify()
}

func (st *AllocationMatrixBlockState) AddAssay(label string) {
	if st == nil || st.ReadOnly || st.Mode == "run" || st.Mode == "reading" {
		return
	}
	if strings.TrimSpace(label) == "" {
		label = fmt.Sprintf("指标 %d", len(st.Model.Assays)+1)
	}
	key := asterdoc.NormalizeAssayKey(label)
	for _, a := range st.Model.Assays {
		if a.Key == key {
			key = fmt.Sprintf("%s_%d", key, len(st.Model.Assays)+1)
			break
		}
	}
	st.Model.Assays = append(st.Model.Assays, asterdoc.AllocationAssayTarget{
		Key:            key,
		Label:          label,
		ControlEnabled: true,
		ControlLabel:   "Ctrl-" + label,
	})
	for i := range st.Model.Samples {
		if st.Model.Samples[i].Assignments == nil {
			st.Model.Samples[i].Assignments = map[string]bool{}
		}
		st.Model.Samples[i].Assignments[key] = true
	}
	st.Model.Controls = append(st.Model.Controls, asterdoc.AllocationControlRow{
		ControlID:   "Ctrl-" + label,
		Label:       "Ctrl-" + label,
		ControlKind: "no_primary",
		AssayKey:    key,
		Role:        "negative_control",
	})
	st.notify()
}

func (st *AllocationMatrixBlockState) ToggleAssignment(sampleIdx int, assayKey string) {
	if st == nil || st.ReadOnly || st.Mode == "reading" {
		return
	}
	if sampleIdx < 0 || sampleIdx >= len(st.Model.Samples) {
		return
	}
	if st.Mode == "run" {
		key := st.Model.Samples[sampleIdx].SampleID + "::" + assayKey
		if st.RunProgress == nil {
			st.RunProgress = map[string]string{}
		}
		switch st.RunProgress[key] {
		case "sampled":
			st.RunProgress[key] = "completed"
		case "completed":
			st.RunProgress[key] = "pending"
		default:
			st.RunProgress[key] = "sampled"
		}
		st.notify()
		return
	}
	row := &st.Model.Samples[sampleIdx]
	if row.Assignments == nil {
		row.Assignments = map[string]bool{}
	}
	row.Assignments[assayKey] = !row.Assignments[assayKey]
	st.notify()
}

func (st *AllocationMatrixBlockState) ToggleAssayControl(assayIdx int) {
	if st == nil || st.ReadOnly || st.Mode == "run" || st.Mode == "reading" {
		return
	}
	if assayIdx < 0 || assayIdx >= len(st.Model.Assays) {
		return
	}
	a := &st.Model.Assays[assayIdx]
	a.ControlEnabled = !a.ControlEnabled
	if a.ControlEnabled {
		lbl := a.ControlLabel
		if strings.TrimSpace(lbl) == "" {
			lbl = "Ctrl-" + a.Label
			a.ControlLabel = lbl
		}
		found := false
		for _, c := range st.Model.Controls {
			if c.AssayKey == a.Key {
				found = true
				break
			}
		}
		if !found {
			st.Model.Controls = append(st.Model.Controls, asterdoc.AllocationControlRow{
				ControlID:   lbl,
				Label:       lbl,
				ControlKind: "no_primary",
				AssayKey:    a.Key,
				Role:        "negative_control",
			})
		}
	} else {
		var kept []asterdoc.AllocationControlRow
		for _, c := range st.Model.Controls {
			if c.AssayKey != a.Key {
				kept = append(kept, c)
			}
		}
		st.Model.Controls = kept
	}
	st.notify()
}

// RenderAllocationMatrixBlock renders SC-09 inside a clean surface frame.
func RenderAllocationMatrixBlock(tok tokens.Tokens, st *AllocationMatrixBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Key("sc09-alloc-root:"+st.ID).Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderAllocationMatrixContent(tok, st, mobile)
	})
}

// RenderAllocationMatrixContent renders SC-09 Sample × Assay mapping across 4 densities and 3 modes.
func RenderAllocationMatrixContent(tok tokens.Tokens, st *AllocationMatrixBlockState, mobile bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	wave1Show(st.Rev, func() {
		density := normalizeDensityTier(st.Density)
		audit := asterdoc.AuditAllocationMatrix(st.Model)
		title := strings.TrimSpace(st.Model.Title)
		if title == "" {
			title = strings.TrimSpace(st.Title)
		}
		if title == "" {
			title = "样本–检测分配矩阵"
		}

		if density == "micro" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				microBadge := "样本分配"
				if st.DebugMode {
					microBadge = "SC-09"
				}
				wave1StatusBadge(tok, microBadge, "accent")
				ui.Text(title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Spacer()
				ui.Text(fmt.Sprintf("独立样本 %d · 检测单元 %d · 独立对照 %d",
					audit.IndependentSampleCount, audit.AssayUnitCount, audit.ControlCount)).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
			return
		}

		// Header row with clean title + single KPI badge + quiet inline metadata
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					if !st.Embedded {
						ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					}
					wave1StatusBadge(tok, fmt.Sprintf("独立样本 n=%d", audit.IndependentSampleCount), "accent")
				})
				ui.Text(fmt.Sprintf("检测单元 %d · 独立阴性对照 %d", audit.AssayUnitCount, audit.ControlCount)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
			if !st.ReadOnly && st.Mode == "design" && st.OnSyncSlide != nil {
				if strings.TrimSpace(st.SyncDiffNotice) != "" {
					wave1StatusBadge(tok, st.SyncDiffNotice, "warning")
				}
				wave1PillKey(tok, "sc09-sync-slide:"+st.ID, "同步生成玻片", false, func() {
					st.OnSyncSlide(st.Model)
				})
			}
			wave1DetailsToggle(tok, "sc09-details:"+st.ID, st.ShowDetails, "对照与诊断", func() {
				st.ShowDetails = !st.ShowDetails
				bumpRev(st.Rev)
			})
		})

		// SCI-005.4 / SCI-005.5 structured KPI strip
		wave1ParamStrip(tok, mobile,
			func() { wave1KPIItem(tok, "独立样本", fmt.Sprintf("n=%d", audit.IndependentSampleCount), true) },
			func() { wave1KPIItem(tok, "检测单元", fmt.Sprintf("%d", audit.AssayUnitCount), true) },
			func() { wave1KPIItem(tok, "独立阴性对照", fmt.Sprintf("%d", audit.ControlCount), false) },
		)
		if st.ShowDetails {
			wave1AdvDrawer(tok, func() {
				wave1P2Text(tok, fmt.Sprintf("共 %d 项检测指标 · 阴性对照严格隔离，不计入独立样本数 n", len(st.Model.Assays)))
			})
		}

		if density == "small" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
				for idx, a := range st.Model.Assays {
					pal := resolveMarkerPalette(tok, idx)
					nS := audit.PerAssaySampleCount[a.Key]
					nC := audit.PerAssayControlCount[a.Key]
					ui.Row().Style(
						s.Grow(1),
						s.MinWidth(136),
						s.Align(s.Center),
						s.Gap(float32(tok.Spacing8)),
						s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
						s.Background(tok.RecessedWell),
						s.BorderWidth(0),
					).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(float32(tok.PillRadius)), s.Background(pal.Dot))
						ui.Text(a.Label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
						ui.Spacer()
						ui.Text(fmt.Sprintf("%d 样本 + %d 对照", nS, nC)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
					})
				}
			})
			return
		}

		// Design toolbar (structural actions only; per-assay negative control toggles live in the control band below)
		if !st.ReadOnly && st.Mode == "design" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				wave1PillKey(tok, "sc09-add-sample:"+st.ID, "+ 样本", false, st.AddSample)
				if len(st.Model.Samples) > 1 {
					wave1PillKey(tok, "sc09-del-sample:"+st.ID, "- 样本", false, st.RemoveLastSample)
				}
				wave1PillKey(tok, "sc09-add-assay:"+st.ID, "+ 指标", false, func() {
					st.AddAssay(fmt.Sprintf("指标 %d", len(st.Model.Assays)+1))
				})
			})
		}

		// Matrix table
		if len(st.Model.Samples) == 0 || len(st.Model.Assays) == 0 {
			ui.Text("尚无样本或检测指标，请点击上方按钮添加。").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		} else if mobile {
			renderAllocationMobileCards(tok, st, audit)
		} else {
			renderAllocationDesktopMatrix(tok, st)
		}

		// Dedicated bottom dashed independent negative-control section (never duplicated into sample rows)
		renderAllocationControlBand(tok, st, audit, mobile)

		// Diagnostics
		for _, d := range audit.Diagnostics {
			bg, fg := tok.WarningBg, tok.WarningText
			gState := geo.StatusBlocked
			if d.Severity == "error" {
				bg, fg = tok.RecessedWell, tok.Text
				gState = geo.StatusDanger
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
				geo.StatusGlyph(tok, gState, geo.WithStatusSize(12), geo.WithStatusLabel(d.Severity))
				ui.Text(d.Message).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
			})
		}
	})
}

func renderAllocationDesktopMatrix(tok tokens.Tokens, st *AllocationMatrixBlockState) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Background(tok.Canvas),
	).Children(func() {
		// Column headers
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Background(tok.Elevated),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Box().Style(s.Width(136), s.NoShrink(true)).Children(func() {
				ui.Text("独立样本").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted))
			})
			ui.Box().Style(s.Width(96), s.NoShrink(true)).Children(func() {
				ui.Text("分组").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted))
			})
			for _, a := range st.Model.Assays {
				assay := a
				ui.Box().Style(s.Grow(1), s.MinWidth(68), s.Align(s.Center)).Children(func() {
					ui.Text(assay.Label).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
				})
			}
		})

		maxRows := len(st.Model.Samples)
		if normalizeDensityTier(st.Density) == "medium" && maxRows > 12 {
			maxRows = 12
		}
		for rIdx := 0; rIdx < maxRows; rIdx++ {
			row := st.Model.Samples[rIdx]
			sIdx := rIdx
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Box().Style(s.Width(136), s.NoShrink(true)).Children(func() {
					ui.Text(row.SampleID).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Medium), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
				})
				ui.Box().Style(s.Width(96), s.NoShrink(true)).Children(func() {
					grp := row.Group
					if strings.TrimSpace(grp) == "" {
						grp = "—"
					}
					ui.Text(grp).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
				})
				for aIdx, a := range st.Model.Assays {
					assay := a
					pal := resolveMarkerPalette(tok, aIdx)
					assigned := row.Assignments != nil && row.Assignments[assay.Key]
					cellLabel := "—"
					bg := tok.RecessedWell
					fg := tok.TextMuted
					fw := s.Regular
					if assigned {
						cellLabel = "● 已分配"
						if st.Mode == "run" {
							prog := st.RunProgress[row.SampleID+"::"+assay.Key]
							switch prog {
							case "sampled":
								cellLabel = "进行中"
							case "completed":
								cellLabel = "✓ 完成"
							default:
								cellLabel = "待测"
							}
						}
						bg = pal.Fill
						fg = tok.Text
						fw = s.Medium
					}
					clickable := !st.ReadOnly && (st.Mode == "design" || (st.Mode == "run" && assigned))
					hoverBg := tok.GhostHover
					if assigned {
						hoverBg = pal.Border
					}
					cellAttrs := []s.Attr{
						s.Grow(1),
						s.MinWidth(68),
						s.Height(float32(tok.Spacing24)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(bg),
						s.BorderWidth(0),
						s.Align(s.Center),
						s.Justify(s.Center),
					}
					if clickable {
						cellAttrs = append(cellAttrs, motion.TactilePress(), wave1InteractiveMicro(hoverBg), s.Cursor(s.CursorPointer))
					}
					btn := ui.ButtonBase().Key(fmt.Sprintf("sc09-cell:%s:%d:%s", st.ID, sIdx, assay.Key)).
						Label(fmt.Sprintf("%s × %s", row.SampleID, assay.Label)).
						Style(cellAttrs...)
					btn.Children(func() {
						ui.Text(cellLabel).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(fw), s.TextColor(fg), s.SingleLine(true))
					})
					if clickable {
						btn.OnClick(func() {
							st.ToggleAssignment(sIdx, assay.Key)
						})
					}
				}
			})
		}
		if maxRows < len(st.Model.Samples) {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing12))).Children(func() {
				ui.Text(fmt.Sprintf("其余 %d 个独立样本已折叠（切换至完整工作台视图可展开全部 %d 样本）",
					len(st.Model.Samples)-maxRows, len(st.Model.Samples))).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
		}
	})
}

func renderAllocationMobileCards(tok tokens.Tokens, st *AllocationMatrixBlockState, _ asterdoc.AllocationAuditSummary) {
	maxRows := len(st.Model.Samples)
	if normalizeDensityTier(st.Density) == "medium" && maxRows > 8 {
		maxRows = 8
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
		s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		s.Background(tok.RecessedWell),
		s.BorderWidth(0),
	).Children(func() {
		for rIdx := 0; rIdx < maxRows; rIdx++ {
			row := st.Model.Samples[rIdx]
			sIdx := rIdx
			if rIdx > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Padding(float32(tok.Spacing8), 0),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.NoShrink(true)).Children(func() {
					ui.Text(row.SampleID).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
					if row.Group != "" {
						ui.Text(row.Group).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					}
				})
				ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Justify(s.End), s.Gap(float32(tok.Spacing4))).Children(func() {
					for _, a := range st.Model.Assays {
						assay := a
						assigned := row.Assignments != nil && row.Assignments[assay.Key]
						lbl := assay.Label
						bg := tok.Surface
						fg := tok.TextMuted
						hoverBg := tok.GhostHover
						if assigned {
							lbl = assay.Label + " ✓"
							bg = tok.InfoBg
							fg = tok.InfoText
							hoverBg = tok.InfoBg
						}
						btn := ui.ButtonBase().
							Key(fmt.Sprintf("sc09-mcell:%s:%d:%s", st.ID, sIdx, assay.Key)).
							Label(lbl).
							Style(
								s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								s.Radius(float32(tok.ControlRadius)),
								s.Background(bg),
								s.BorderWidth(0),
								s.Align(s.Center),
								s.Justify(s.Center),
								motion.TactilePress(),
								wave1InteractiveMicro(hoverBg),
							).
							Children(func() {
								ui.Text(lbl).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontWeight(s.Medium),
									s.TextColor(fg),
									s.SingleLine(true),
								)
							})
						if !st.ReadOnly {
							btn.OnClick(func() {
								st.ToggleAssignment(sIdx, assay.Key)
							})
						}
					}
				})
			})
		}
		if maxRows < len(st.Model.Samples) {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0)).Children(func() {
				ui.Text(fmt.Sprintf("已展示前 %d/%d 样本", maxRows, len(st.Model.Samples))).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
		}
	})
}

func renderAllocationControlBand(tok tokens.Tokens, st *AllocationMatrixBlockState, audit asterdoc.AllocationAuditSummary, mobile bool) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		s.Background(tok.RecessedWell),
		s.BorderWidth(0),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("阴性对照（无一抗）").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			ui.Spacer()
			ui.Text(fmt.Sprintf("共 %d 个独立对照 · 不计入独立样本数 n", audit.ControlCount)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
		})
		if !st.ReadOnly && st.Mode == "design" && len(st.Model.Assays) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				for aIdx, a := range st.Model.Assays {
					idx := aIdx
					lbl := a.Label + " 无一抗:关"
					if a.ControlEnabled {
						lbl = a.Label + " 无一抗:开"
					}
					wave1PillKey(tok, fmt.Sprintf("sc09-ctrl-%d:%s", idx, st.ID), lbl, a.ControlEnabled, func() {
						st.ToggleAssayControl(idx)
					})
				}
			})
		}
		if len(st.Model.Controls) == 0 {
			ui.Text("暂无独立阴性对照").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			return
		}
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for idx, ctrl := range st.Model.Controls {
				c := ctrl
				assayLbl := c.AssayKey
				for _, a := range st.Model.Assays {
					if a.Key == c.AssayKey {
						assayLbl = a.Label
						break
					}
				}
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				}
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
					s.Padding(float32(tok.Spacing8), 0),
				).Children(func() {
					wave1StatusBadge(tok, "对照", "info")
					ui.Text(c.Label).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					ui.Spacer()
					ui.Text("仅绑定 " + assayLbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
			}
		})
		_ = mobile
	})
}
