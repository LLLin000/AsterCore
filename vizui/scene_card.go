// Package vizui provides the shared MyGo v1.0.0-beta.14 + AsterUI native
// scientific block renderer (plate, mastermix, serial dilution, standard curve,
// gel, WB, PCR, schedule, labsticker SVGs) and chatfence multi-format Markdown
// pipeline across AsterLab (Notebook/Run) and AsterNous (Chat).
package vizui

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterCore/vizui/labsticker"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SceneCardState holds reactive signals for a legacy AsterViz InteractiveScene.
//
// Deprecated: Per AsterCore/docs/asterviz-next-rfc.md (AsterViz v3), chat
// previews now use native ```asterlab / ```svg / ```diff / ```csv fences via
// AsterCore/vizui/chatfence instead of LLM-authored InteractiveScene cards.
type SceneCardState struct {
	Scene          *asterviz.InteractiveScene
	Rev            *ui.Signal[uint64]
	Size           *ui.Signal[asterviz.WidgetSize]
	Inserted       *ui.Signal[bool]
	LastError      *ui.Signal[string]
	SelectedCompID *ui.Signal[string]
	EditLabelDraft *ui.Signal[string]
	InsertMenuOpen *ui.Signal[bool]
	BindDraft      *ui.Signal[string]
	// OnPatch persists/broadcasts a local input edit and returns the updated
	// authoritative SnapshotJSON (or an error to surface & roll back).
	OnPatch func(sceneID, inputID string, value float64) (string, error)
	// OnPatchState persists/broadcasts a typed-state edit (number/enum/bool/
	// selection) and returns the updated authoritative SnapshotJSON.
	OnPatchState func(sceneID, stateID string, value any) (string, error)
	// OnSceneMutated persists/broadcasts a structural/coauthor edit via the
	// authoritative SnapshotJSON.
	OnSceneMutated func(sceneID, snapshotJSON string) error
}

// NewSceneCardState wraps an evaluated AsterCore/asterviz.InteractiveScene.
func NewSceneCardState(sc *asterviz.InteractiveScene) *SceneCardState {
	var rev uint64 = 1
	sz := asterviz.SizeMedium
	if sc != nil {
		if sc.Revision > 0 {
			rev = sc.Revision
		}
		sz = asterviz.NormalizeWidgetSize(sc.Spec.WidgetSize)
	}
	return &SceneCardState{
		Scene:          sc,
		Rev:            ui.NewSignal(rev),
		Size:           ui.NewSignal(sz),
		Inserted:       ui.NewSignal(false),
		LastError:      ui.NewSignal(""),
		SelectedCompID: ui.NewSignal(""),
		EditLabelDraft: ui.NewSignal(""),
		InsertMenuOpen: ui.NewSignal(false),
		BindDraft:      ui.NewSignal(""),
	}
}

// notifySceneMutated snapshots the current scene, invokes OnSceneMutated if set
// (recording any error into LastError), and bumps Rev to re-render.
func (st *SceneCardState) notifySceneMutated() {
	if st == nil || st.Scene == nil {
		return
	}
	if st.OnSceneMutated != nil {
		snap, err := st.Scene.SnapshotJSON()
		if err != nil {
			if st.LastError != nil {
				st.LastError.Set(err.Error())
			}
		} else if err := st.OnSceneMutated(st.Scene.SceneID, string(snap)); err != nil {
			if st.LastError != nil {
				st.LastError.Set(err.Error())
			}
		} else if st.LastError != nil {
			st.LastError.Set("")
		}
	}
	if st.Rev != nil {
		st.Rev.Set(st.Rev.Peek() + 1)
	}
}

// ApplyAuthoritativeSnapshot replaces st.Scene from an authoritative JSON
// snapshot if its revision is >= st.Scene.Revision, clearing LastError.
func (st *SceneCardState) ApplyAuthoritativeSnapshot(rawJSON string) error {
	if st == nil || strings.TrimSpace(rawJSON) == "" {
		return nil
	}
	sceneID := ""
	if st.Scene != nil {
		sceneID = st.Scene.SceneID
	}
	sc, err := asterviz.ComposeInteractiveScene(sceneID, []byte(rawJSON))
	if err != nil {
		return err
	}
	if st.Scene != nil && sc.Revision > 0 && st.Scene.Revision > 0 && sc.Revision < st.Scene.Revision {
		return nil
	}
	st.Scene = sc
	st.LastError.Set("")
	st.Rev.Set(st.Rev.Peek() + 1)
	return nil
}

// SetSize switches the widget projection size locally with zero LLM calls.
func (st *SceneCardState) SetSize(sz asterviz.WidgetSize) {
	if st == nil {
		return
	}
	norm := asterviz.NormalizeWidgetSize(sz)
	if st.Scene != nil {
		st.Scene.SetWidgetSize(norm)
	}
	st.Size.Set(norm)
	st.Rev.Set(st.Rev.Peek() + 1)
}

func (st *SceneCardState) applyStepperDelta(inputID string, next float64) {
	st.applyStatePatch(inputID, next)
}

// applyStatePatch routes a typed-state (or numeric input) edit:
// OnPatchState first; else numeric values fall back to OnPatch; else
// Scene.PatchState locally. On error LastError is set and prior valid
// state is preserved (host callbacks never mutate; PatchState is atomic).
func (st *SceneCardState) applyStatePatch(stateID string, value any) {
	if st == nil || st.Scene == nil {
		return
	}
	fail := func(err error) {
		st.LastError.Set(err.Error())
		st.Rev.Set(st.Rev.Peek() + 1)
	}
	if st.OnPatchState != nil {
		snap, err := st.OnPatchState(st.Scene.SceneID, stateID, value)
		if err != nil {
			fail(err)
			return
		}
		if strings.TrimSpace(snap) != "" {
			if err := st.ApplyAuthoritativeSnapshot(snap); err != nil {
				fail(err)
			}
			return
		}
	}
	if st.OnPatch != nil && isNumericPatch(st.Scene, stateID, value) {
		f, _ := toFloatLocal(value)
		snap, err := st.OnPatch(st.Scene.SceneID, stateID, f)
		if err != nil {
			fail(err)
			return
		}
		if strings.TrimSpace(snap) != "" {
			if err := st.ApplyAuthoritativeSnapshot(snap); err != nil {
				fail(err)
			}
			return
		}
	}
	if err := st.Scene.PatchState(stateID, value); err != nil {
		fail(err)
		return
	}
	st.LastError.Set("")
	st.Rev.Set(st.Rev.Peek() + 1)
}

// isNumericPatch: numeric-typed value bound to a number/quantity state,
// or to no declared state at all (legacy numeric input).
func isNumericPatch(sc *asterviz.InteractiveScene, stateID string, value any) bool {
	switch value.(type) {
	case float64, float32, int, int64:
	default:
		return false
	}
	if decl, ok := sc.State[stateID]; ok {
		return decl.Type == asterviz.StateNumber || decl.Type == asterviz.StateQuantity || decl.Type == ""
	}
	return true
}

// RenderInteractiveSceneCard renders an AsterViz InteractiveScene using the
// active WidgetSize (inline / small / medium / large) and 90/10 monochrome tokens.
func RenderInteractiveSceneCard(tok tokens.Tokens, st *SceneCardState, onInsert func(asterml string)) ui.Element {
	if st == nil || st.Scene == nil {
		return ui.Box()
	}

	outerStyle := []s.Attr{
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8)),
		s.Gap(float32(tok.Spacing8)),
	}

	return ui.Column().Style(outerStyle...).Children(func() {
		renderBody := func() {
			sc := st.Scene
			sz := asterviz.NormalizeWidgetSize(st.Size.Get())

			if sz == asterviz.SizeInline {
				if len(sc.Spec.Transfers) == 0 {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							RenderEditorialProjection(tok, st, asterviz.DensityMicro, false, ProjectionRenderOpts{})
						})
						expBtn := ui.ButtonBase().Style(
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Elevated),
						).Label("M").OnClick(func() { st.SetSize(asterviz.SizeMedium) })
						expBtn.Children(func() {
							ui.Text("M").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
					})
					return
				}
				renderInlinePill(tok, st, sc)
				return
			}

			renderCardHeader(tok, st, sc, sz, onInsert)
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
			if errMsg := strings.TrimSpace(st.LastError.Get()); errMsg != "" {
				renderErrorBanner(tok, errMsg)
			}

			if len(sc.Spec.Transfers) == 0 && sc.Spec.Root == "" && RenderEditorialProjection(tok, st, sz.ToDensity(), false, ProjectionRenderOpts{}) {
				return
			}

			if len(sc.Nodes) > 0 {
				RenderEditorialSceneCanvas(tok, sc, sz, sz == asterviz.SizeSmall, "", nil)
					if len(sc.Spec.Inputs) > 0 {
						inputsToShow := sc.Spec.Inputs
						if sz == asterviz.SizeSmall && len(inputsToShow) > 1 {
							inputsToShow = inputsToShow[:1]
						}
						renderInputSteppers(tok, st, sc, inputsToShow, sz == asterviz.SizeSmall)
					}
					renderDerivedKPIs(tok, derivedNotBoundToNodes(sc), sz == asterviz.SizeSmall)
				} else if sc.Spec.Root != "" && len(sc.Spec.Components) > 0 {
					renderComponentTree(tok, st, sc, sz)
				} else {
					if len(sc.Spec.Inputs) > 0 {
						inputsToShow := sc.Spec.Inputs
						if sz == asterviz.SizeSmall && len(inputsToShow) > 1 {
							inputsToShow = inputsToShow[:1]
						}
						renderInputSteppers(tok, st, sc, inputsToShow, sz == asterviz.SizeSmall)
					}
					renderDerivedKPIs(tok, sc.Derived, sz == asterviz.SizeSmall)
				}
			// Constraints (hidden in small unless failed).
			if len(sc.Constraints) > 0 {
				renderConstraints(tok, sc.Constraints, sz == asterviz.SizeSmall)
			}
		}

		// Parity-flipping Show forces MyGo 1.0 to re-run renderBody cleanly on every Rev bump.
		ui.Show(func() bool { return st.Rev.Get()%2 == 0 }, renderBody, renderBody)
	})
}

func derivedNotBoundToNodes(sc *asterviz.InteractiveScene) []asterviz.DerivedResult {
	bound := make(map[string]bool, len(sc.Nodes))
	for _, n := range sc.Nodes {
		bound[n.Bind] = true
		if n.Bindings != nil {
			bound[n.Bindings["value_label"]] = true
		}
	}
	out := make([]asterviz.DerivedResult, 0, len(sc.Derived))
	for _, d := range sc.Derived {
		if !bound[d.ID] {
			out = append(out, d)
		}
	}
	return out
}

func renderInlinePill(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene) {
	title := sc.Spec.Title
	if title == "" {
		title = sc.SceneID
	}
	kpi := ""
	if len(sc.Derived) > 0 {
		kpi = sc.Derived[0].Formatted
	}
	allPassed := true
	for _, c := range sc.Constraints {
		if !c.Passed {
			allPassed = false
			break
		}
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			components.IconBoxSized(lucide.FlaskConical(), tok.IconSm, tok.Text)
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
			if kpi != "" {
				components.Badge(kpi, components.BadgeNeutral)
			}
			if len(sc.Constraints) > 0 {
				if allPassed {
					geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(12), geo.WithStatusBoxSize(float32(tok.IconSm)), geo.WithStatusLabel("Constraints passed"))
				} else {
					geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(12), geo.WithStatusBoxSize(float32(tok.IconSm)), geo.WithStatusLabel("Constraint failed"))
				}
			}
		})
		components.ButtonWith("M", components.ButtonOptions{Variant: components.ButtonOutline}).OnClick(func() {
			st.SetSize(asterviz.SizeMedium)
		})
	})
}

func renderCardHeader(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, sz asterviz.WidgetSize, onInsert func(string)) {
	title := sc.Spec.Title
	if title == "" {
		title = sc.SceneID
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Wrap(true),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(140), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			components.IconBoxSized(lucide.FlaskConical(), tok.IconSm, tok.Text)
			ui.Text(title).Style(
				s.Shrink(1),
				s.MinWidth(0),
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		})

		ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Gap(float32(tok.Spacing4))).Children(func() {
			// iOS-style S / M / L size switcher
			sizes := []struct {
				sz  asterviz.WidgetSize
				lbl string
			}{
				{asterviz.SizeInline, "·"},
				{asterviz.SizeSmall, "S"},
				{asterviz.SizeMedium, "M"},
				{asterviz.SizeLarge, "L"},
			}
			for _, item := range sizes {
				item := item
				active := sz == item.sz
				bg := tok.Elevated
				fg := tok.TextMuted
				border := tok.BorderSubtle
				if active {
					bg = tok.Text
					fg = tok.Surface
					border = tok.Text
				}
				btn := ui.ButtonBase().Label("Size "+item.lbl).Style(
					s.Width(24),
					s.Height(24),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
				).Children(func() {
					ui.Text(item.lbl).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(fg),
					)
				})
				btn.OnClick(func() { st.SetSize(item.sz) })
			}

			if sc.Spec.Precision == string(asterviz.PrecisionProportional) || sc.Spec.Precision == "" {
				components.Badge("Proportional", components.BadgeNeutral)
			}

			if onInsert != nil && sz != asterviz.SizeSmall {
				lbl := "Insert into AsterML"
				bg := tok.Elevated
				fg := tok.Text
				border := tok.BorderSubtle
				if st.Inserted.Get() {
					lbl = "Inserted"
					bg = tok.Text
					fg = tok.Surface
					border = tok.Text
				}
				insBtn := ui.ButtonBase().Label(lbl).Style(
					s.Height(24),
					s.Padding(0, float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
				).Children(func() {
					ui.Text(lbl).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(fg),
						s.SingleLine(true),
					)
				})
				insBtn.OnClick(func() {
					if aml, err := sc.CompileToAsterML(); err == nil {
						st.Inserted.Set(true)
						onInsert(aml)
					}
				})
			}
		})
	})
}

func renderErrorBanner(tok tokens.Tokens, msg string) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.DangerBg),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(12), geo.WithStatusBoxSize(float32(tok.IconSm)), geo.WithStatusLabel("Error"))
		ui.Text(msg).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.DangerText),
			s.Grow(1),
			s.MinWidth(0),
		)
	})
}

func renderInputSteppers(tok tokens.Tokens, st *SceneCardState, sc *asterviz.InteractiveScene, inputs []asterviz.InputDecl, compact bool) {
	if len(inputs) == 0 {
		return
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for _, decl := range inputs {
			in, ok := sc.Inputs[decl.ID]
			if !ok {
				in = decl
			}
			step := in.Step
			if step <= 0 {
				step = 1
			}
			ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text(in.Label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					inCopy := in
					stepperIconBtn(tok, "Decrease "+in.Label, lucide.Minus(), func() {
						st.applyStepperDelta(inCopy.ID, inCopy.Value-step)
					})

					valTxt := fmt.Sprintf("%g", in.Value)
					if in.Unit != "" && !compact {
						valTxt += " " + in.Unit
					}
					ui.Text(valTxt).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
						s.FontFeatures("tnum"),
					)

					stepperIconBtn(tok, "Increase "+in.Label, lucide.Plus(), func() {
						st.applyStepperDelta(inCopy.ID, inCopy.Value+step)
					})
				})
			})
		}
	})
}

func stepperIconBtn(tok tokens.Tokens, label string, icon *ui.SVG, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(
		s.Width(24),
		s.Height(24),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
	).Children(func() {
		components.IconBoxSized(icon, tok.IconSm, tok.Text)
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func renderDerivedKPIs(tok tokens.Tokens, derived []asterviz.DerivedResult, compact bool) {
	if len(derived) == 0 {
		return
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for _, d := range derived {
			val := d.Formatted
			if val == "" {
				val = fmt.Sprintf("%g %s", d.Value, d.Unit)
			}
			minW := float32(108)
			if compact {
				minW = 84
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(minW), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text(d.Label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
				ui.Text(val).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(s.Bold),
					s.TextColor(tok.Text),
					s.FontFeatures("tnum"),
					s.SingleLine(true),
				)
			})
		}
	})
}

func renderVisualNodes(tok tokens.Tokens, nodes []asterviz.DeclarativeNode, sz asterviz.WidgetSize) {
	monoPalette := labsticker.LiquidPalette{
		Top:      s.RGB(212, 212, 216),
		Mid:      s.RGB(113, 113, 122),
		Bottom:   s.RGB(63, 63, 70),
		Meniscus: s.RGB(244, 244, 245),
		Stroke:   s.RGB(82, 82, 91),
	}
	if tok.Dark {
		monoPalette = labsticker.LiquidPalette{
			Top:      s.RGB(161, 161, 170),
			Mid:      s.RGB(113, 113, 122),
			Bottom:   s.RGB(63, 63, 70),
			Meniscus: s.RGB(228, 228, 231),
			Stroke:   s.RGB(161, 161, 170),
		}
	}

	vesselW, vesselH := float32(40), float32(48)
	if sz == asterviz.SizeLarge {
		vesselW, vesselH = 52, 64
	} else if sz == asterviz.SizeSmall {
		vesselW, vesselH = 32, 40
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for _, n := range nodes {
			n := n
			ui.Row().Style(
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
				s.Padding(float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).Children(func() {
				fill := float32(math.Max(0, math.Min(1, n.FillFrac)))
				if n.Kind == "vessel" || n.Kind == "pipette" {
					ui.Box().Style(s.Width(vesselW), s.Height(vesselH), s.NoShrink(true)).Draw(func(p *ui.Painter, bounds ui.Rect) {
						if n.Kind == "pipette" {
							labsticker.DrawDynamicPipette(p, bounds, fill, monoPalette)
							return
						}
						vid := resolveLabStickerVesselID(n.PartID)
						labsticker.DrawDynamicVessel(p, bounds, vid, labsticker.DynamicLiquidOpts{
							FillFrac: fill,
							Palette:  monoPalette,
						})
					})
				}

				ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text(n.Label).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
					)
					val := n.ValueLabel
					if val == "" {
						val = fmt.Sprintf("%.0f%%", fill*100)
					}
					ui.Text(val).Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.Text),
						s.FontFeatures("tnum"),
					)
					if sz == asterviz.SizeLarge && n.Sublabel != "" {
						ui.Text(n.Sublabel).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
						)
					}
				})
			})
		}
	})
}

func resolveLabStickerVesselID(partID string) labsticker.VesselID {
	switch strings.TrimSpace(partID) {
	case "pcr_strip":
		return labsticker.VesselPCRStrip
	case "ep_1_5ml", "cryovial_2ml", "screw_tube_2ml", "amber_microvial":
		return labsticker.VesselEP15
	case "falcon_15ml":
		return labsticker.VesselFalcon15
	case "falcon_50ml":
		return labsticker.VesselFalcon50
	case "media_bottle_500ml", "reagent_bottle_gl45", "amber_bottle_500ml", "serum_vial":
		return labsticker.VesselReagentGL45
	case "erlenmeyer_250ml":
		return labsticker.VesselErlenmeyer250
	default:
		return labsticker.VesselFalcon15
	}
}

func renderTransfersStrip(tok tokens.Tokens, transfers []asterviz.DeclarativeTransfer) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8)),
		s.Gap(float32(tok.Spacing4)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Children(func() {
		ui.Text("Liquid Transfers").Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Semibold),
			s.TextColor(tok.TextMuted),
		)
		for _, tr := range transfers {
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				components.IconBoxSized(lucide.ArrowRight(), tok.IconSm, tok.TextMuted)
				txt := fmt.Sprintf("%s → %s · %s", tr.FromNode, tr.ToNode, tr.Label)
				ui.Text(txt).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.Text),
					s.FontFeatures("tnum"),
				)
			})
		}
	})
}

func renderAnnotationsList(tok tokens.Tokens, annotations []asterviz.DeclarativeAnnotation) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		for _, ann := range annotations {
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				components.IconBoxSized(lucide.Info(), tok.IconSm, tok.TextMuted)
				ui.Text(fmt.Sprintf("%s: %s", ann.TargetNode, ann.Text)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
				)
			})
		}
	})
}

func renderConstraints(tok tokens.Tokens, constraints []asterviz.ConstraintResult, onlyFailed bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		for _, c := range constraints {
			if onlyFailed && c.Passed {
				continue
			}
			state := geo.StatusDone
			col := tok.Success
			opts := []geo.StatusOption{geo.WithSignalDone(), geo.WithStatusSize(12), geo.WithStatusBoxSize(float32(tok.IconSm)), geo.WithStatusLabel(c.Label)}
			if !c.Passed {
				state = geo.StatusDanger
				col = tok.Danger
				opts = []geo.StatusOption{geo.WithStatusSize(12), geo.WithStatusBoxSize(float32(tok.IconSm)), geo.WithStatusLabel(c.Label)}
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				geo.StatusGlyph(tok, state, opts...)
				ui.Text(c.Label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(col),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			})
		}
	})
}
