package vizui

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func ladderToneColor(tok tokens.Tokens, norm float64) (fill s.Color, text s.Color) {
	mid, deep, mist := editorialSteelColors(tok)
	if norm >= 0.72 {
		return deep, tok.AccentText
	}
	if norm >= 0.45 {
		return mid.Alpha(0.75), contrastInkOnFill(tok)
	}
	if norm >= 0.25 {
		if tok.Dark {
			return mid.Alpha(0.38), tok.Text
		}
		return toStyleColor(asterviz.EditorialSteelLight), toStyleColor(asterviz.EditorialSlateInk)
	}
	return mist, tok.Text
}

// RenderDilutionLadderProjection renders a serial dilution ladder across all 4 semantic densities.
func RenderDilutionLadderProjection(
	tok tokens.Tokens,
	st *SceneCardState,
	data asterviz.DilutionLadderProjectionData,
	density asterviz.DensityLevel,
	mobile bool,
	opts ProjectionRenderOpts,
) ui.Element {
	if !asterviz.IsValidDensity(density) {
		density = asterviz.DensityBody
	}
	return ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		switch density {
		case asterviz.DensityMicro:
			renderLadderMicro(tok, data)
		case asterviz.DensityCompact:
			renderLadderCompact(tok, data)
		case asterviz.DensityBody:
			renderLadderStepsGrid(tok, data, mobile, false)
		case asterviz.DensityOperate:
			renderLadderOperate(tok, st, data, mobile)
		}
	})
}

func ladderRatioSegments(tok tokens.Tokens, steps []asterviz.LadderStepData) []geo.RatioSegment {
	if len(steps) == 0 {
		return nil
	}
	segs := make([]geo.RatioSegment, 0, len(steps))
	frac := float32(1) / float32(len(steps))
	for _, step := range steps {
		fill, _ := ladderToneColor(tok, step.IntensityNorm)
		segs = append(segs, geo.RatioSegment{
			Fraction: frac,
			Color:    fill,
			Label:    step.Label,
		})
	}
	return segs
}

func renderLadderMicro(tok tokens.Tokens, data asterviz.DilutionLadderProjectionData) {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(28), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		geo.RatioBar(tok, ladderRatioSegments(tok, data.Steps),
			geo.WithRatioWidth(float32(tok.Spacing48)+float32(tok.Spacing16)),
			geo.WithRatioHeight(float32(tok.Spacing8)*0.75),
			geo.WithRatioLabel(data.Title),
		)
		ui.Spacer()
		ui.Text(data.RangeSummary).Style(
			s.FontSize(float32(tok.TextData)),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.TextColor(tok.Text),
		)
	})
}

func renderLadderCompact(tok tokens.Tokens, data asterviz.DilutionLadderProjectionData) {
	steps := data.Steps
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Text(fmt.Sprintf("%.0f× serial · %d steps", data.FoldFactor, data.StepCount)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		})
		geo.RatioBar(tok, ladderRatioSegments(tok, steps),
			geo.WithRatioHeight(float32(tok.Spacing12)),
			geo.WithRatioLabel(data.Title+" 梯度"),
		)
		if len(steps) >= 2 {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(fmt.Sprintf("%s: %s", steps[0].Label, steps[0].ConcText)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				ui.Spacer()
				ui.Text(fmt.Sprintf("%s: %s", steps[len(steps)-1].Label, steps[len(steps)-1].ConcText)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
		}
	})
}

func renderLadderStepsGrid(tok tokens.Tokens, data asterviz.DilutionLadderProjectionData, mobile bool, interactive bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		if !interactive {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(data.Title).Style(
					s.FontSize(float32(tok.TextBody)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.Text),
				)
				ui.Spacer()
				ui.Text(fmt.Sprintf("%.0f× · %s/step", data.FoldFactor, fmt.Sprintf("%.0f μL", data.FinalVolUL))).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontFeatures("tnum"),
					s.TextColor(tok.TextMuted),
				)
			})
		}

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			minW := float32(92)
			if mobile {
				minW = 104
			}
			for _, step := range data.Steps {
				stItem := step
				fill, onFill := ladderToneColor(tok, stItem.IntensityNorm)
				ui.Column().Style(
					s.Grow(1),
					s.MinWidth(minW),
					s.Radius(float32(tok.ControlRadius)),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.Background(tok.Elevated),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Background(fill),
						s.Align(s.Center),
					).Children(func() {
						ui.Text(stItem.Label).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Bold),
							s.FontFeatures("tnum"),
							s.TextColor(onFill),
						)
						ui.Spacer()
						if stItem.TransferText != "" {
							ui.Text(stItem.TransferText).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontFeatures("tnum"),
								s.TextColor(onFill),
							)
						}
					})
					ui.Column().Style(s.Padding(float32(tok.Spacing8)), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(stItem.ConcText).Style(
							s.FontSize(float32(tok.TextData)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(tok.Text),
						)
						geo.DensityMeter(tok, float32(stItem.IntensityNorm),
							geo.WithDensityStyle(geo.DensityFluid),
							geo.WithDensityWidth(float32(tok.Spacing48)),
							geo.WithDensityHeight(float32(tok.Spacing4)),
							geo.WithDensityColor(fill),
							geo.WithDensityLabel(stItem.Label+" 相对浓度"),
						)
						ui.Text(stItem.TotalVolText).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextMuted),
						)
					})
				})
			}
		})
	})
}

func renderLadderOperate(tok tokens.Tokens, st *SceneCardState, data asterviz.DilutionLadderProjectionData, mobile bool) {
	mid, deep, _ := editorialSteelColors(tok)
	foldState := data.FoldStateID
	if foldState == "" {
		foldState = "fold_factor"
	}
	stepsState := data.StepsStateID
	if stepsState == "" {
		stepsState = "ladder_steps"
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Text(data.Title).Style(
				s.FontSize(float32(tok.TextSection)),
				s.FontWeight(s.Bold),
				s.TextColor(tok.Text),
			)
			ui.Spacer()
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("Fold").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				for _, opt := range data.FoldOptions {
					raw := strings.TrimSpace(opt)
					disp := raw + "×"
					active := fmt.Sprintf("%.0f", data.FoldFactor) == raw
					bg := tok.Elevated
					bd := tok.BorderSubtle
					fg := tok.TextMuted
					if active {
						bg = mid.Alpha(0.14)
						bd = mid
						fg = deep
					}
					btn := ui.ButtonBase().Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(bd),
					)
					btn.Label(disp)
					if st != nil {
						btn.OnClick(func() {
							st.applyStatePatch(foldState, raw)
						})
					}
					btn.Children(func() {
						ui.Text(disp).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(fg),
						)
					})
				}
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("Steps").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				renderStepperChip(tok, "Decrease Steps", "-", func() {
					if st == nil {
						return
					}
					next := data.StepCount - 1
					if next < data.MinSteps {
						next = data.MinSteps
					}
					st.applyStatePatch(stepsState, next)
				})
				ui.Text(fmt.Sprintf("%d", data.StepCount)).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Bold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				renderStepperChip(tok, "Increase Steps", "+", func() {
					if st == nil {
						return
					}
					next := data.StepCount + 1
					if next > data.MaxSteps {
						next = data.MaxSteps
					}
					st.applyStatePatch(stepsState, next)
				})
			})
		})

		renderLadderStepsGrid(tok, data, mobile, true)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(data.RangeSummary).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
			ui.Spacer()
			ui.Text(fmt.Sprintf("Transfer %.0f μL / step", data.TransferUL)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
			)
		})
	})
}

// RenderLadderGalleryComparison renders all 4 densities for Family C in Gallery.
func RenderLadderGalleryComparison(tok tokens.Tokens, st *SceneCardState, mobile bool) ui.Element {
	pad := float32(tok.Spacing24)
	if mobile {
		pad = float32(tok.Spacing12)
	}
	renderBody := func() {
		data := asterviz.BuildDilutionLadderProjection(st.Scene)
		renderSliceSection(tok, "Micro · Inline", "28–36 pt", func() {
			RenderDilutionLadderProjection(tok, st, data, asterviz.DensityMicro, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Small · Compact", "64–96 pt", func() {
			RenderDilutionLadderProjection(tok, st, data, asterviz.DensityCompact, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Medium · Body", "Log-shaded progression", func() {
			RenderDilutionLadderProjection(tok, st, data, asterviz.DensityBody, mobile, ProjectionRenderOpts{})
		})
		renderSliceSection(tok, "Large · Operate", "Interactive ladder workbench", func() {
			RenderDilutionLadderProjection(tok, st, data, asterviz.DensityOperate, mobile, ProjectionRenderOpts{})
		})
	}
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(pad),
		s.Background(tok.Canvas),
		s.Gap(float32(tok.Spacing16)),
	).Children(func() {
		ui.Show(func() bool { return st.Rev.Get()%2 == 0 }, renderBody, renderBody)
	})
}
