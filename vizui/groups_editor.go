package vizui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ExperimentalGroupSpec defines an experimental arm with explicit biological
// units vs technical replicates, driving both GroupsEditorState and PlateDesignerState.
type ExperimentalGroupSpec struct {
	ID             string
	Name           string
	Role           string // "treatment" | "control" | "blank"
	BioN           int
	TechReplicates int
	ColorIdx       int
	Note           string
}

func (g ExperimentalGroupSpec) PlannedWells() int {
	b := g.BioN
	if b < 1 {
		b = 1
	}
	t := g.TechReplicates
	if t < 1 {
		t = 1
	}
	return b * t
}

// GroupsEditorState manages SC-07 experimental groups live without hardcoded defaults.
type GroupsEditorState struct {
	Title    string
	Groups   []ExperimentalGroupSpec
	ReadOnly bool
	Rev      *ui.Signal[uint64]
	OnChange func([]ExperimentalGroupSpec)
}

// NewGroupsEditorState creates an experimental groups state wrapping groups.
func NewGroupsEditorState(groups []ExperimentalGroupSpec) *GroupsEditorState {
	cp := append([]ExperimentalGroupSpec(nil), groups...)
	return &GroupsEditorState{
		Title:  "Experimental groups",
		Groups: cp,
		Rev:    ui.NewSignal(uint64(1)),
	}
}

// Totals computes live independent units, cell-seeded wells, blank wells, and total occupied wells.
func (st *GroupsEditorState) Totals() (bioUnits, seededWells, blankWells, totalWells int) {
	if st == nil {
		return 0, 0, 0, 0
	}
	for _, g := range st.Groups {
		w := g.PlannedWells()
		totalWells += w
		if strings.EqualFold(strings.TrimSpace(g.Role), "blank") {
			blankWells += w
		} else {
			bioUnits += w1MaxInt(g.BioN, 1)
			seededWells += w
		}
	}
	return bioUnits, seededWells, blankWells, totalWells
}

// ToPlateLayoutSpecs converts non-blank (and blank if desired) groups for ComputeProtectedPlateLayout.
func (st *GroupsEditorState) ToPlateLayoutSpecs(includeBlank bool) []asterdoc.PlateLayoutGroupSpec {
	if st == nil {
		return nil
	}
	var out []asterdoc.PlateLayoutGroupSpec
	for _, g := range st.Groups {
		if !includeBlank && strings.EqualFold(strings.TrimSpace(g.Role), "blank") {
			continue
		}
		out = append(out, asterdoc.PlateLayoutGroupSpec{
			ID:         g.ID,
			Role:       g.Role,
			Replicates: g.PlannedWells(),
		})
	}
	return out
}

func (st *GroupsEditorState) notify() {
	bumpRev(st.Rev)
	if st.OnChange != nil {
		st.OnChange(append([]ExperimentalGroupSpec(nil), st.Groups...))
	}
}

func (st *GroupsEditorState) AddGroup() {
	if st == nil || st.ReadOnly {
		return
	}
	idx := len(st.Groups) + 1
	for _, g := range st.Groups {
		if pos := strings.LastIndex(g.ID, "-"); pos >= 0 && pos+1 < len(g.ID) {
			if n, err := strconv.Atoi(g.ID[pos+1:]); err == nil && n >= idx {
				idx = n + 1
			}
		}
	}
	st.Groups = append(st.Groups, ExperimentalGroupSpec{
		ID:             fmt.Sprintf("group-%d", idx),
		Name:           fmt.Sprintf("Treatment %d", idx),
		Role:           "treatment",
		BioN:           3,
		TechReplicates: 2,
		ColorIdx:       idx - 1,
	})
	st.notify()
}

func (st *GroupsEditorState) AdjustGroup(idx, dBio, dTech int) {
	if st == nil || st.ReadOnly || idx < 0 || idx >= len(st.Groups) {
		return
	}
	g := &st.Groups[idx]
	if dBio != 0 {
		g.BioN = w1MaxInt(1, g.BioN+dBio)
	}
	if dTech != 0 {
		g.TechReplicates = w1MaxInt(1, g.TechReplicates+dTech)
	}
	st.notify()
}

// AdjustBlankWells adjusts technical blank well count without exposing biological unit n.
func (st *GroupsEditorState) AdjustBlankWells(idx, delta int) {
	if st == nil || st.ReadOnly || idx < 0 || idx >= len(st.Groups) {
		return
	}
	g := &st.Groups[idx]
	cur := g.PlannedWells()
	next := w1MaxInt(1, cur+delta)
	g.BioN = 1
	g.TechReplicates = next
	st.notify()
}

func (st *GroupsEditorState) RemoveGroup(idx int) {
	if st == nil || st.ReadOnly || idx < 0 || idx >= len(st.Groups) || len(st.Groups) <= 1 {
		return
	}
	st.Groups = append(st.Groups[:idx], st.Groups[idx+1:]...)
	st.notify()
}

func w1MaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// RenderGroupsEditor renders the SC-07 experimental groups table/card with paired-dot
// replicate encoding and live KPI summary.
func RenderGroupsEditor(tok tokens.Tokens, st *GroupsEditorState, compact bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Key("sc07-groups-root").Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		wave1Show(st.Rev, func() {
			renderGroupsBody(tok, st, compact)
		})
	})
}

func renderGroupsBody(tok tokens.Tokens, st *GroupsEditorState, compact bool) {
	title := strings.TrimSpace(st.Title)
	if title == "" {
		title = "Experimental groups"
	}
	units, seeded, blank, total := st.Totals()

	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text(title).Style(
			s.FontSize(float32(tok.TextSection)),
			s.FontWeight(s.Bold),
			s.TextColor(tok.Text),
		)
		ui.Spacer()
		if !st.ReadOnly {
			wave1Pill(tok, "+ 添加组", false, st.AddGroup)
		}
	})

	if len(st.Groups) == 0 {
		ui.Text("尚未添加实验分组，点击“+ 添加组”定义独立实验单位与复孔结构。").Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
		)
		return
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Background(tok.Canvas),
	).Children(func() {
		for i, grp := range st.Groups {
			idx := i
			g := grp
			col := wave1GroupSwatch(tok, g.Role, g.ColorIdx)
			bio := w1MaxInt(g.BioN, 1)
			tech := w1MaxInt(g.TechReplicates, 1)
			wells := g.PlannedWells()

			if i > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			}
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Gap(float32(tok.Spacing4)),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Box().Style(s.Width(10), s.Height(10), s.Radius(float32(tok.PillRadius)), s.Background(col), s.NoShrink(true))
					name := g.Name
					if strings.TrimSpace(name) == "" {
						name = g.ID
					}
					ui.Text(name).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
						s.Grow(1),
					)
					// Paired-dot replicate glyph: BioN clusters × TechReplicates via geo.DotMatrix
					if !strings.EqualFold(g.Role, "blank") {
						role := geo.DotTreatment
						if strings.EqualFold(strings.TrimSpace(g.Role), "control") {
							role = geo.DotControl
						}
						dotOpts := []geo.DotMatrixOption{
							geo.WithRole(role),
							geo.WithMaxClusters(6),
							geo.WithMaxPerCluster(4),
							geo.WithDotLabel(fmt.Sprintf("%d×%d", bio, tech)),
						}
						if bio == 1 && tech >= 4 {
							dotOpts = append(dotOpts, geo.WithRole(geo.DotWarn))
						} else {
							dotOpts = append(dotOpts, geo.WithDotColor(col))
						}
						geo.DotMatrix(tok, bio, tech, dotOpts...)
					}
					ui.Text(fmt.Sprintf("%d 孔", wells)).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Semibold),
						s.FontFeatures("tnum"),
						s.TextColor(tok.Text),
						s.NoShrink(true),
					)
				})

				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					var sub string
					if strings.EqualFold(g.Role, "blank") {
						sub = fmt.Sprintf("无细胞空白对照 · %d 孔", wells)
					} else {
						sub = fmt.Sprintf("%d 个独立实验单位 × %d 个技术复孔", bio, tech)
					}
					ui.Text(sub).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					ui.Spacer()
					if !st.ReadOnly && !compact {
						if strings.EqualFold(g.Role, "blank") {
							wave1Pill(tok, fmt.Sprintf("空白孔:%d -", wells), false, func() { st.AdjustBlankWells(idx, -1) })
							wave1Pill(tok, "+1", false, func() { st.AdjustBlankWells(idx, 1) })
						} else {
							wave1Pill(tok, fmt.Sprintf("单位:%d -", bio), false, func() { st.AdjustGroup(idx, -1, 0) })
							wave1Pill(tok, "+1", false, func() { st.AdjustGroup(idx, 1, 0) })
							wave1Pill(tok, fmt.Sprintf("复孔:%d -", tech), false, func() { st.AdjustGroup(idx, 0, -1) })
							wave1Pill(tok, "+1", false, func() { st.AdjustGroup(idx, 0, 1) })
						}
						if len(st.Groups) > 1 {
							wave1Pill(tok, "删除", false, func() { st.RemoveGroup(idx) })
						}
					}
				})
			})
		}
	})

	// Clean KPI footer: Independent Units | Seeded Wells | Blank (if any) | Total Occupied
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing16))).Children(func() {
		kpiCell := func(lbl string, val int) {
			ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Text(fmt.Sprintf("%d", val)).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(s.Bold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
			})
		}
		kpiCell("独立实验单位", units)
		kpiCell("含细胞孔", seeded)
		if blank > 0 {
			kpiCell("空白对照孔", blank)
		}
		kpiCell("总检测孔", total)
	})
}

// RenderPlateAndGroupsComposition fuses SC-01 Plate Designer and SC-07 Experimental Groups
// side-by-side in Scientific Editorial Figure+Aside style on wide viewports (>= 760px),
// and stacks vertically on narrow mobile viewports. Both remain independently callable.
func RenderPlateAndGroupsComposition(
	tok tokens.Tokens,
	plateSt *PlateDesignerState,
	groupsSt *GroupsEditorState,
	viewportW float32,
) ui.Element {
	if viewportW <= 0 || viewportW >= 760 {
		return ui.Column().Key("w1-fused-plate-groups").Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.PanelRadius)),
			s.Background(tok.Surface),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Padding(float32(tok.Spacing16)),
			s.Gap(float32(tok.Spacing12)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing16))).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(420)).Children(func() {
					renderPlateInner(tok, plateSt, false)
				})
				ui.Box().Style(s.Width(1), s.Height(260), s.Background(tok.HairlineDivider), s.NoShrink(true))
				ui.Column().Style(s.Width(320), s.NoShrink(true), s.Gap(float32(tok.Spacing8))).Children(func() {
					if groupsSt != nil {
						wave1Show(groupsSt.Rev, func() {
							renderGroupsBody(tok, groupsSt, true)
						})
					}
				})
			})
		})
	}
	return ui.Column().Key("w1-fused-plate-groups-mobile").Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		RenderPlateDesigner(tok, plateSt, true)
		RenderGroupsEditor(tok, groupsSt, true)
	})
}
