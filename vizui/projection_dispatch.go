package vizui

import (
	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/tokens"
)

// RenderEditorialProjection routes an InteractiveScene through asterviz.ResolveSceneProjection
// to the corresponding semantic visual family (A–G) using strictly explicit scene data.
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
		if len(data.Segments) == 0 {
			return false
		}
		RenderRatioProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualMultiComponent:
		data := asterviz.BuildMultiComponentProjection(st.Scene)
		if len(data.Items) == 0 {
			return false
		}
		RenderMultiComponentProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualDilutionLadder:
		data := asterviz.BuildDilutionLadderProjection(st.Scene)
		if len(data.Steps) == 0 {
			return false
		}
		RenderDilutionLadderProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualAlignedMatrix:
		data := asterviz.BuildAllocationProjection(st.Scene)
		if len(data.Samples) == 0 {
			return false
		}
		RenderAllocationProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualPlateSpace:
		data := asterviz.BuildPlateProjection(st.Scene)
		if len(data.Groups) == 0 {
			return false
		}
		RenderPlateProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualStandardCurve:
		data := asterviz.BuildStandardCurveProjection(st.Scene)
		if len(data.Points) < 2 {
			return false
		}
		RenderStandardCurveProjection(tok, st, data, effDensity, mobile, opts)
		return true
	case asterviz.VisualTimeline:
		for _, c := range st.Scene.Spec.Components {
			if c.Type == "timeline" {
				if data, err := asterviz.ResolveTimelineProjection(st.Scene, c); err == nil {
					RenderTimelineStrip(tok, data, effDensity, mobile)
					return true
				}
			}
		}
		return false
	default:
		return false
	}
}
