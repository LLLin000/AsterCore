package vizui

import (
	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
)

// RenderEditorialProjection routes an InteractiveScene through asterviz.ResolveSceneProjection
// to the corresponding semantic visual family (A–G) at the requested DensityLevel.
// Returns true if a semantic Editorial projection rendered the scene.
func RenderEditorialProjection(
	tok tokens.Tokens,
	st *SceneCardState,
	density asterviz.DensityLevel,
	mobile bool,
	opts ProjectionRenderOpts,
) bool {
	if st == nil || st.Scene == nil {
		return false
	}
	vw := float32(960)
	if mobile {
		vw = 402
	}
	dec := asterviz.ResolveSceneProjection(st.Scene, vw, density, asterviz.UserProjectionPrefs{}, 1, 0, true)
	effDensity := density
	if !asterviz.IsValidDensity(effDensity) {
		effDensity = dec.Density
	}

	switch dec.Family {
	case asterviz.VisualRatioBar:
		data := asterviz.BuildRatioProjection(st.Scene)
		RenderRatioProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualMultiComponent:
		data := asterviz.BuildMultiComponentProjection(st.Scene)
		RenderMultiComponentProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualDilutionLadder:
		data := asterviz.BuildDilutionLadderProjection(st.Scene)
		RenderDilutionLadderProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualAlignedMatrix:
		data := asterviz.BuildAllocationProjection(st.Scene)
		RenderAllocationProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualPlateSpace:
		data := asterviz.BuildPlateProjection(st.Scene)
		RenderPlateProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualStandardCurve:
		data := asterviz.BuildStandardCurveProjection(st.Scene)
		RenderStandardCurveProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualTimeline:
		RenderTimelineStrip(tok, asterviz.DefaultStainingTimeline(), effDensity, mobile)
		return true
	default:
		return false
	}
}
