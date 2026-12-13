package vizui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RenderCoauthorSheet renders an InteractiveScene Composition Tree in calm reading
// mode by default (zero toolbars). Clicking any component (including nested nodes)
// selects it in-place and reveals a minimal floating co-authoring toolbar backed
// directly by InteractiveScene's atomic editing API with 0 LLM calls.
func RenderCoauthorSheet(tok tokens.Tokens, st *SceneCardState, mobile bool, viewportW float32) ui.Element {
	if st == nil || st.Scene == nil {
		return ui.Box()
	}
	pad := float32(tok.Spacing24)
	gap := float32(tok.Spacing12)
	if mobile {
		pad = float32(tok.Spacing16)
		gap = float32(tok.Spacing8)
	}

	renderSheet := func() {
		sc := st.Scene
		byID := make(map[string]asterviz.ComponentDecl, len(sc.Spec.Components))
		for _, c := range sc.Spec.Components {
			byID[c.ID] = c
		}
		root, ok := byID[sc.Spec.Root]
		if !ok {
			return
		}
		if len(root.Children) == 0 {
			renderComponentTreeWithCtx(tok, st, sc, asterviz.SizeMedium, mobile, viewportW)
			return
		}
		renderCoauthorNode(tok, st, sc, byID, root, "", 0, 1, mobile, viewportW, 0)
	}

	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(pad),
		s.Background(tok.Surface),
		s.Gap(gap),
	).Children(func() {
		ui.Show(func() bool { return st.Rev.Get()%2 == 0 }, renderSheet, renderSheet)
	})
}

func isCoauthorContainer(compType string) bool {
	switch compType {
	case "manuscript", "column", "row", "aside", "figure",
		"sequence", "parallel", "alignment", "grid",
		"flow_inline", "series", "wrap", "facet":
		return true
	default:
		return false
	}
}

func renderCoauthorNode(
	tok tokens.Tokens,
	st *SceneCardState,
	sc *asterviz.InteractiveScene,
	byID map[string]asterviz.ComponentDecl,
	comp asterviz.ComponentDecl,
	parentID string,
	idx int,
	siblingCount int,
	mobile bool,
	availW float32,
	depth int,
) {
	if depth > 32 {
		return
	}
	sz := asterviz.SizeMedium
	if st.Size != nil {
		sz = st.Size.Peek()
	}
	if depth > 0 && !roleAllowed(comp.Role, sz) {
		return
	}

	// Root container renders its children directly in calm reading mode.
	if depth == 0 && isCoauthorContainer(comp.Type) {
		renderCoauthorContainer(tok, st, sc, byID, comp, mobile, availW, depth)
		return
	}

	selectedID := ""
	if st.SelectedCompID != nil {
		selectedID = st.SelectedCompID.Get()
	}
	isSel := selectedID == comp.ID

	selectClick := func() {
		if st.SelectedCompID == nil {
			return
		}
		if st.SelectedCompID.Peek() == comp.ID {
			st.SelectedCompID.Set("")
		} else {
			st.SelectedCompID.Set(comp.ID)
			if st.EditLabelDraft != nil {
				st.EditLabelDraft.Set(comp.Label)
			}
			if st.BindDraft != nil {
				st.BindDraft.Set(firstNonEmpty(comp.DataRef, comp.Bindings["value"]))
			}
			if st.InsertMenuOpen != nil {
				st.InsertMenuOpen.Set(false)
			}
		}
		st.Rev.Set(st.Rev.Peek() + 1)
	}

	blockStyle := []s.Attr{s.Width(s.Fill), s.Gap(float32(tok.Spacing4))}
	if isSel {
		blockStyle = append(blockStyle,
			s.Padding(float32(tok.Spacing8)),
			s.Radius(float32(tok.ControlRadius)),
			s.BorderWidth(1),
			s.BorderColor(toStyleColor(asterviz.EditorialSteelBlue)),
		)
	}

	ui.Column().Style(blockStyle...).Children(func() {
		if isSel {
			renderInplaceCoauthorToolbar(tok, st, sc, parentID, comp, idx, siblingCount)
		}

		if isCoauthorContainer(comp.Type) && len(comp.Children) > 0 {
			// Quiet clickable hit strip for the container itself so child ButtonBases
			// remain independent and never conflict with an outer ButtonBase.
			ui.ButtonBase().Style(s.Width(s.Fill), s.Height(6)).Label("Edit " + comp.ID).OnClick(selectClick)
			renderCoauthorContainer(tok, st, sc, byID, comp, mobile, availW, depth)
			return
		}

		btn := ui.ButtonBase().Style(s.Width(s.Fill))
		btn.Label("Edit " + comp.ID)
		btn.OnClick(selectClick)
		btn.Children(func() {
			renderComponent(tok, st, sc, byID, comp, sz, mobile, availW, depth)
		})
	})
}

func renderCoauthorContainer(
	tok tokens.Tokens,
	st *SceneCardState,
	sc *asterviz.InteractiveScene,
	byID map[string]asterviz.ComponentDecl,
	comp asterviz.ComponentDecl,
	mobile bool,
	availW float32,
	depth int,
) {
	n := len(comp.Children)
	switch comp.Type {
	case "manuscript", "column":
		gap := float32(tok.Spacing12)
		if comp.Type == "manuscript" {
			gap = float32(tok.Spacing16)
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(gap)).Children(func() {
			for i, id := range comp.Children {
				if child, ok := byID[id]; ok {
					renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, availW, depth+1)
				}
			}
		})
	case "row", "flow_inline":
		ui.Row().Style(s.Width(s.Fill), s.Wrap(mobile), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			for i, id := range comp.Children {
				if child, ok := byID[id]; ok {
					renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, availW, depth+1)
				}
			}
		})
	case "wrap":
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
			for i, id := range comp.Children {
				if child, ok := byID[id]; ok {
					renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, availW, depth+1)
				}
			}
		})
	case "aside":
		if n == 0 {
			return
		}
		primary, ok1 := byID[comp.Children[0]]
		if !ok1 {
			return
		}
		if n < 2 {
			renderCoauthorNode(tok, st, sc, byID, primary, comp.ID, 0, n, mobile, availW, depth+1)
			return
		}
		asideChild, ok2 := byID[comp.Children[1]]
		if !ok2 {
			renderCoauthorNode(tok, st, sc, byID, primary, comp.ID, 0, n, mobile, availW, depth+1)
			return
		}
		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
				renderCoauthorNode(tok, st, sc, byID, primary, comp.ID, 0, n, mobile, availW, depth+1)
				renderCoauthorNode(tok, st, sc, byID, asideChild, comp.ID, 1, n, mobile, availW, depth+1)
			})
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing24))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing8))).Children(func() {
				renderCoauthorNode(tok, st, sc, byID, primary, comp.ID, 0, n, mobile, availW-244, depth+1)
			})
			ui.Box().Style(s.Width(220)).Children(func() {
				renderCoauthorNode(tok, st, sc, byID, asideChild, comp.ID, 1, n, mobile, 220, depth+1)
			})
		})
	case "figure":
		applyWidthConstraint(comp, mobile, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				if comp.Kicker != "" {
					ui.Text(comp.Kicker).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
				}
				if comp.Label != "" {
					ui.Text(comp.Label).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				}
				for i, id := range comp.Children {
					if child, ok := byID[id]; ok {
						renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, availW, depth+1)
					}
				}
				if comp.Caption != "" {
					ui.Text(comp.Caption).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				}
			})
		})
	case "sequence":
		if n == 0 {
			return
		}
		childW := availW
		if !mobile && n > 1 {
			childW = (availW - float32(n-1)*28) / float32(n)
		}
		renderBody := func() {
			for i, id := range comp.Children {
				child, ok := byID[id]
				if !ok {
					continue
				}
				if mobile {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, childW, depth+1)
					})
					if i < n-1 {
						ui.Box().Style(s.Width(s.Fill), s.Height(16)).Draw(func(p *ui.Painter, r ui.Rect) {
							cx := r.X + 16
							p.StrokePath((&ui.Path{}).MoveTo(cx, r.Y+1).LineTo(cx, r.Y+14), 1.2, tok.BorderStrong)
							p.StrokePath((&ui.Path{}).MoveTo(cx-4, r.Y+10).LineTo(cx, r.Y+14).LineTo(cx+4, r.Y+10), 1.2, tok.BorderStrong)
						})
					}
				} else {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, childW, depth+1)
					})
					if i < n-1 {
						ui.Box().Style(s.Width(20), s.Height(24), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
							cy := r.Y + r.H*0.5
							p.StrokePath((&ui.Path{}).MoveTo(r.X+2, cy).LineTo(r.X+17, cy), 1.3, tok.BorderStrong)
							p.StrokePath((&ui.Path{}).MoveTo(r.X+13, cy-4).LineTo(r.X+17, cy).LineTo(r.X+13, cy+4), 1.3, tok.BorderStrong)
						})
					}
				}
			}
		}
		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(renderBody)
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(renderBody)
		}
	case "alignment":
		if n == 0 {
			return
		}
		childW := availW
		if !mobile && n > 1 {
			childW = (availW - float32(n-1)*12) / float32(n)
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			if comp.Label != "" {
				ui.Text(comp.Label).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			}
			renderCols := func() {
				for i, id := range comp.Children {
					child, ok := byID[id]
					if !ok {
						continue
					}
					colStyle := []s.Attr{s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))}
					if mobile {
						colStyle = []s.Attr{s.Width(s.Fill), s.Gap(float32(tok.Spacing8))}
					}
					ui.Column().Style(colStyle...).Children(func() {
						if !mobile {
							ui.Box().Style(s.Width(1), s.Height(10), s.Background(tok.BorderSubtle))
						}
						renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, childW, depth+1)
					})
				}
			}
			if mobile {
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(renderCols)
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing12))).Children(renderCols)
			}
		})
	case "parallel", "series":
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			if comp.Type == "parallel" && n >= 2 && !mobile {
				ui.Box().Style(s.Width(s.Fill), s.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
					midX := r.X + r.W*0.5
					p.StrokePath((&ui.Path{}).MoveTo(midX, r.Y).LineTo(midX, r.Y+6), 1.2, tok.BorderStrong)
					leftX := r.X + r.W/(float32(n)*2)
					rightX := r.X + r.W - r.W/(float32(n)*2)
					p.StrokePath((&ui.Path{}).MoveTo(leftX, r.Y+6).LineTo(rightX, r.Y+6), 1.2, tok.BorderStrong)
					for i := 0; i < n; i++ {
						bx := r.X + (float32(i)+0.5)*r.W/float32(n)
						p.StrokePath((&ui.Path{}).MoveTo(bx, r.Y+6).LineTo(bx, r.Y+14), 1.2, tok.BorderStrong)
					}
				})
			}
			renderBranches := func() {
				for i, id := range comp.Children {
					child, ok := byID[id]
					if !ok {
						continue
					}
					if mobile {
						ui.Column().Style(s.Width(s.Fill)).Children(func() {
							renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, availW, depth+1)
						})
					} else {
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, availW/float32(maxInt(n, 1)), depth+1)
						})
					}
				}
			}
			if mobile {
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(renderBranches)
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing12))).Children(renderBranches)
			}
		})
	case "grid", "facet":
		cols := comp.Columns
		if cols <= 0 {
			cols = 2
		}
		if mobile && cols > 2 {
			cols = 2
		}
		childW := (availW - float32(cols-1)*float32(tok.Spacing12)) / float32(cols)
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
			if comp.Label != "" {
				ui.Text(comp.Label).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			}
			for i := 0; i < n; i += cols {
				end := i + cols
				if end > n {
					end = n
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing12))).Children(func() {
					for j := i; j < end; j++ {
						if child, ok := byID[comp.Children[j]]; ok {
							idxCopy := j
							ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								renderCoauthorNode(tok, st, sc, byID, child, comp.ID, idxCopy, n, mobile, childW, depth+1)
							})
						}
					}
				})
			}
		})
	default:
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			for i, id := range comp.Children {
				if child, ok := byID[id]; ok {
					renderCoauthorNode(tok, st, sc, byID, child, comp.ID, i, n, mobile, availW, depth+1)
				}
			}
		})
	}
}

func renderInplaceCoauthorToolbar(
	tok tokens.Tokens,
	st *SceneCardState,
	sc *asterviz.InteractiveScene,
	parentID string,
	comp asterviz.ComponentDecl,
	idx int,
	total int,
) {
	mid, deep, _ := editorialSteelColors(tok)

	// Resolve authoritative parent/index/siblingCount via sc.ParentOf when available.
	if pID, pIdx, pTot, ok := sc.ParentOf(comp.ID); ok {
		parentID = pID
		idx = pIdx
		total = pTot
	}

	crumb := fmt.Sprintf("%s (%s)", comp.ID, comp.Type)
	if parentID != "" {
		crumb = fmt.Sprintf("%s > %s (%s)", parentID, comp.ID, comp.Type)
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Background(tok.Elevated),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing4)),
	).Children(func() {
		// Row 1: Breadcrumb + Inline Label/Text editor + Done
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(crumb).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.TextMuted),
			)
			if st.EditLabelDraft != nil {
				ui.Box().Style(s.Width(180)).Children(func() {
					ui.TextInput(st.EditLabelDraft).Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.Surface),
						s.BorderWidth(1),
						s.BorderColor(tok.BorderSubtle),
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.Text),
					)
				})
				toolbarChip(tok, "Save Text", func() {
					draft := st.EditLabelDraft.Peek()
					if err := sc.UpdateComponent(comp.ID, func(c *asterviz.ComponentDecl) {
						c.Label = draft
					}); err == nil {
						st.notifySceneMutated()
					}
				})
			}
			ui.Spacer()
			toolbarChip(tok, "Done", func() {
				if st.SelectedCompID != nil {
					st.SelectedCompID.Set("")
				}
				if st.InsertMenuOpen != nil {
					st.InsertMenuOpen.Set(false)
				}
				st.Rev.Set(st.Rev.Peek() + 1)
			})
		})

		// Row 2: Density, Abstraction, Bind, Reorder, Insert, Remove, Undo/Redo
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
			for _, tier := range []struct {
				d asterviz.DensityLevel
				l string
			}{
				{asterviz.DensityMicro, "Micro"},
				{asterviz.DensityCompact, "Small"},
				{asterviz.DensityBody, "Medium"},
				{asterviz.DensityOperate, "Large"},
			} {
				t := tier
				active := comp.Density == t.d
				bg := tok.Surface
				bd := tok.BorderSubtle
				fg := tok.TextMuted
				if active {
					bg = mid.Alpha(0.14)
					bd = mid
					fg = deep
				}
				b := ui.ButtonBase().Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(bd),
				).Label(t.l).OnClick(func() {
					if err := sc.SetComponentPresentation(comp.ID, t.d, "", ""); err == nil {
						st.notifySceneMutated()
					}
				})
				b.Children(func() {
					ui.Text(t.l).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(fg))
				})
			}

			for _, abs := range []struct {
				a asterviz.AbstractionLevel
				l string
			}{
				{asterviz.AbstractionAbstract, "Abstract"},
				{asterviz.AbstractionSchematic, "Schematic"},
				{asterviz.AbstractionPhysical, "Physical"},
			} {
				ab := abs
				active := comp.Abstraction == ab.a
				bg := tok.Surface
				bd := tok.BorderSubtle
				fg := tok.TextMuted
				if active {
					bg = mid.Alpha(0.14)
					bd = mid
					fg = deep
				}
				b := ui.ButtonBase().Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(bd),
				).Label(ab.l).OnClick(func() {
					if err := sc.SetComponentPresentation(comp.ID, "", ab.a, ""); err == nil {
						st.notifySceneMutated()
					}
				})
				b.Children(func() {
					ui.Text(ab.l).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(fg))
				})
			}

			// Data Binding switcher
			bindKeys := collectSceneBindingKeys(sc)
			if len(bindKeys) > 0 {
				curBind := firstNonEmpty(comp.DataRef, comp.Bindings["value"])
				bindLabel := "Bind"
				if curBind != "" {
					bindLabel = "Bind: " + curBind
				}
				toolbarChip(tok, bindLabel, func() {
					next := nextBindingKey(bindKeys, curBind)
					var newBindings map[string]string
					var newDataRef string
					if strings.HasPrefix(next, "$data.") && usesDataRefByDefault(comp) {
						newDataRef = next
					} else {
						newBindings = make(map[string]string, len(comp.Bindings)+1)
						for k, v := range comp.Bindings {
							newBindings[k] = v
						}
						newBindings["value"] = next
					}
					if err := sc.RebindComponent(comp.ID, newBindings, newDataRef); err == nil {
						if st.BindDraft != nil {
							st.BindDraft.Set(next)
						}
						st.notifySceneMutated()
					}
				})
			}

			// Reorder Up / Down
			if parentID != "" && idx > 0 {
				toolbarChip(tok, "Move Up", func() {
					if err := sc.MoveComponent(comp.ID, parentID, idx-1); err == nil {
						st.notifySceneMutated()
					}
				})
			}
			if parentID != "" && idx < total-1 {
				toolbarChip(tok, "Move Down", func() {
					if err := sc.MoveComponent(comp.ID, parentID, idx+1); err == nil {
						st.notifySceneMutated()
					}
				})
			}

			// Quick + Note (preserved) and Palette + Insert
			toolbarChip(tok, "+ Note", func() {
				newID := nextUniqueCompID(sc, "note")
				targetParent, insertIdx := resolveInsertTarget(comp, parentID, idx)
				if err := sc.AddComponent(targetParent, asterviz.ComponentDecl{
					ID:    newID,
					Type:  "prose",
					Label: "Researcher note added in-place",
				}, insertIdx); err == nil {
					st.notifySceneMutated()
				}
			})

			toolbarChip(tok, "+ Insert", func() {
				if st.InsertMenuOpen != nil {
					st.InsertMenuOpen.Set(!st.InsertMenuOpen.Peek())
				}
				st.Rev.Set(st.Rev.Peek() + 1)
			})

			// Remove
			toolbarChip(tok, "Remove", func() {
				if err := sc.RemoveComponent(comp.ID); err == nil {
					if st.SelectedCompID != nil {
						st.SelectedCompID.Set("")
					}
					st.notifySceneMutated()
				}
			})

			// Undo / Redo
			if sc.CanUndo() {
				toolbarChip(tok, "Undo", func() {
					if err := sc.UndoEdit(); err == nil {
						st.notifySceneMutated()
					}
				})
			}
			if sc.CanRedo() {
				toolbarChip(tok, "Redo", func() {
					if err := sc.RedoEdit(); err == nil {
						st.notifySceneMutated()
					}
				})
			}
		})

		// Row 3: Inline Component Palette Insert picker
		if st.InsertMenuOpen != nil && st.InsertMenuOpen.Get() {
			renderCoauthorInsertPalette(tok, st, sc, comp, parentID, idx)
		}
	})
}

func renderCoauthorInsertPalette(
	tok tokens.Tokens,
	st *SceneCardState,
	sc *asterviz.InteractiveScene,
	comp asterviz.ComponentDecl,
	parentID string,
	idx int,
) {
	firstState := firstStateKey(sc)
	firstAny := firstAnyBindingKey(sc)

	palette := []struct {
		label string
		build func(id string) asterviz.ComponentDecl
	}{
		{
			label: "Prose",
			build: func(id string) asterviz.ComponentDecl {
				return asterviz.ComponentDecl{ID: id, Type: "prose", Label: "New prose paragraph."}
			},
		},
		{
			label: "Margin Note",
			build: func(id string) asterviz.ComponentDecl {
				return asterviz.ComponentDecl{ID: id, Type: "margin_note", Kicker: "Note", Label: "Margin annotation."}
			},
		},
		{
			label: "Readout",
			build: func(id string) asterviz.ComponentDecl {
				d := asterviz.ComponentDecl{ID: id, Type: "readout", Label: "Metric"}
				if firstAny != "" {
					d.Bindings = map[string]string{"value": firstAny}
				}
				return d
			},
		},
		{
			label: "Ratio Bar",
			build: func(id string) asterviz.ComponentDecl {
				d := asterviz.ComponentDecl{ID: id, Type: "ratio_bar", Label: "Ratio"}
				if firstAny != "" {
					d.Bindings = map[string]string{"value": firstAny}
				}
				return d
			},
		},
		{
			label: "Geometry Canvas",
			build: func(id string) asterviz.ComponentDecl {
				return asterviz.ComponentDecl{
					ID:    id,
					Type:  "canvas",
					Label: "Geometry Diagram",
					Props: map[string]any{"aspect_ratio": 1.6},
				}
			},
		},
		{
			label: "Number Input",
			build: func(id string) asterviz.ComponentDecl {
				d := asterviz.ComponentDecl{ID: id, Type: "number_input", Label: "Parameter"}
				if firstState != "" {
					d.Bindings = map[string]string{"value": firstState}
				}
				return d
			},
		},
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Padding(float32(tok.Spacing4), 0),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Text("Insert:").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		for _, item := range palette {
			it := item
			toolbarChip(tok, it.label, func() {
				decl := it.build(nextUniqueCompID(sc, strings.ToLower(strings.ReplaceAll(it.label, " ", "_"))))
				targetParent, insertIdx := resolveInsertTarget(comp, parentID, idx)
				if err := sc.AddComponent(targetParent, decl, insertIdx); err != nil {
					if st.LastError != nil {
						st.LastError.Set(err.Error())
					}
					st.Rev.Set(st.Rev.Peek() + 1)
					return
				}
				if st.InsertMenuOpen != nil {
					st.InsertMenuOpen.Set(false)
				}
				st.notifySceneMutated()
			})
		}
	})
}

func resolveInsertTarget(comp asterviz.ComponentDecl, parentID string, idx int) (string, int) {
	if isCoauthorContainer(comp.Type) {
		return comp.ID, len(comp.Children)
	}
	return parentID, idx + 1
}

func nextUniqueCompID(sc *asterviz.InteractiveScene, prefix string) string {
	existing := make(map[string]struct{}, len(sc.Spec.Components))
	for _, c := range sc.Spec.Components {
		existing[c.ID] = struct{}{}
	}
	n := sc.Revision + 1
	for {
		cand := fmt.Sprintf("%s_%d", prefix, n)
		if _, exists := existing[cand]; !exists {
			return cand
		}
		n++
	}
}

func collectSceneBindingKeys(sc *asterviz.InteractiveScene) []string {
	if sc == nil {
		return nil
	}
	var keys []string
	stateKeys := make([]string, 0, len(sc.State))
	for k := range sc.State {
		stateKeys = append(stateKeys, "$state."+k)
	}
	sort.Strings(stateKeys)
	keys = append(keys, stateKeys...)

	derivedKeys := make([]string, 0, len(sc.Derived))
	for _, d := range sc.Derived {
		if d.ID != "" {
			derivedKeys = append(derivedKeys, "$derived."+d.ID)
		}
	}
	sort.Strings(derivedKeys)
	keys = append(keys, derivedKeys...)

	dataKeys := make([]string, 0, len(sc.Spec.Data))
	for k := range sc.Spec.Data {
		dataKeys = append(dataKeys, "$data."+k)
	}
	sort.Strings(dataKeys)
	keys = append(keys, dataKeys...)
	return keys
}

func firstStateKey(sc *asterviz.InteractiveScene) string {
	if sc == nil || len(sc.State) == 0 {
		return ""
	}
	keys := make([]string, 0, len(sc.State))
	for k := range sc.State {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return "$state." + keys[0]
}

func firstAnyBindingKey(sc *asterviz.InteractiveScene) string {
	keys := collectSceneBindingKeys(sc)
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

func nextBindingKey(keys []string, current string) string {
	if len(keys) == 0 {
		return ""
	}
	for i, k := range keys {
		if k == current {
			return keys[(i+1)%len(keys)]
		}
	}
	return keys[0]
}

func usesDataRefByDefault(comp asterviz.ComponentDecl) bool {
	if comp.DataRef != "" && len(comp.Bindings) == 0 {
		return true
	}
	switch comp.Type {
	case "timeline", "canvas", "overlay", "chart", "standard_curve", "allocation_matrix", "plate", "multi_component":
		return true
	default:
		return false
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func toolbarChip(tok tokens.Tokens, label string, onClick func()) {
	b := ui.ButtonBase().Style(
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Label(label)
	if onClick != nil {
		b.OnClick(onClick)
	}
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
	})
}
