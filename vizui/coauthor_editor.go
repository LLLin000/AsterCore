package vizui

import (
	"fmt"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RenderCoauthorSheet renders an InteractiveScene Composition Tree in calm reading
// mode by default (zero toolbars). Clicking any component selects it in-place and
// reveals a minimal floating co-authoring toolbar (density, move, insert, remove, undo/redo)
// backed directly by InteractiveScene's atomic editing API with 0 LLM calls.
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
		selectedID := ""
		if st.SelectedCompID != nil {
			selectedID = st.SelectedCompID.Get()
		}
		byID := make(map[string]asterviz.ComponentDecl, len(sc.Spec.Components))
		for _, c := range sc.Spec.Components {
			byID[c.ID] = c
		}
		root, ok := byID[sc.Spec.Root]
		if !ok {
			return
		}

		// Top-level manuscript/column children become in-place selectable blocks.
		if len(root.Children) == 0 {
			renderComponentTreeWithCtx(tok, st, sc, asterviz.SizeMedium, mobile, viewportW)
			return
		}

		for idx, childID := range root.Children {
			cid := childID
			child, exists := byID[cid]
			if !exists {
				continue
			}
			isSel := selectedID == cid
			pos := idx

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
					renderInplaceCoauthorToolbar(tok, st, sc, root.ID, child, pos, len(root.Children))
				}

				btn := ui.ButtonBase().Style(s.Width(s.Fill))
				btn.Label("Edit " + cid)
				btn.OnClick(func() {
					if st.SelectedCompID == nil {
						return
					}
					if st.SelectedCompID.Peek() == cid {
						st.SelectedCompID.Set("")
					} else {
						st.SelectedCompID.Set(cid)
					}
					st.Rev.Set(st.Rev.Peek() + 1)
				})
				btn.Children(func() {
					renderComponent(tok, st, sc, byID, child, asterviz.SizeMedium, mobile, viewportW, 1)
				})
			})
		}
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

	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Background(tok.Elevated),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing4)),
	).Children(func() {
		// Density switcher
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
					st.Rev.Set(st.Rev.Peek() + 1)
				}
			})
			b.Children(func() {
				ui.Text(t.l).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(fg))
			})
		}

		// Reorder Up / Down
		if idx > 0 {
			toolbarChip(tok, "Move Up", func() {
				if err := sc.MoveComponent(comp.ID, parentID, idx-1); err == nil {
					st.Rev.Set(st.Rev.Peek() + 1)
				}
			})
		}
		if idx < total-1 {
			toolbarChip(tok, "Move Down", func() {
				if err := sc.MoveComponent(comp.ID, parentID, idx+1); err == nil {
					st.Rev.Set(st.Rev.Peek() + 1)
				}
			})
		}

		// Insert Note
		toolbarChip(tok, "+ Note", func() {
			newID := fmt.Sprintf("note_%d", sc.Revision+1)
			if err := sc.AddComponent(parentID, asterviz.ComponentDecl{
				ID:    newID,
				Type:  "prose",
				Label: "Researcher note added in-place",
			}, idx+1); err == nil {
				st.Rev.Set(st.Rev.Peek() + 1)
			}
		})

		// Remove
		toolbarChip(tok, "Remove", func() {
			if err := sc.RemoveComponent(comp.ID); err == nil {
				if st.SelectedCompID != nil {
					st.SelectedCompID.Set("")
				}
				st.Rev.Set(st.Rev.Peek() + 1)
			}
		})

		// Undo / Redo
		if sc.CanUndo() {
			toolbarChip(tok, "Undo", func() {
				if err := sc.UndoEdit(); err == nil {
					st.Rev.Set(st.Rev.Peek() + 1)
				}
			})
		}
		if sc.CanRedo() {
			toolbarChip(tok, "Redo", func() {
				if err := sc.RedoEdit(); err == nil {
					st.Rev.Set(st.Rev.Peek() + 1)
				}
			})
		}

		ui.Spacer()
		toolbarChip(tok, "Done", func() {
			if st.SelectedCompID != nil {
				st.SelectedCompID.Set("")
			}
			st.Rev.Set(st.Rev.Peek() + 1)
		})
	})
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
