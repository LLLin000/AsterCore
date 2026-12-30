package vizui

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type DoseSummarySpec struct {
	XLabel  string
	XVal    float64
	N       int
	Mean    float64
	SD      float64
	SEM     float64
	FittedY *float64
}

type DoseResponseArm struct {
	GroupName         string
	ColorIdx          int
	Converged         bool
	ConvergenceErr    string
	IC50Text          string
	R2                float64
	Points            []DoseSummarySpec
	CurveSamples      []CurvePlotPoint
	Bottom            float64
	Top               float64
	HillSlope         float64
	HasParams         bool
	IC50Type          string
	ExtrapolatedIC50  bool
	IncompletePlateau bool
	AmbiguousFit      bool
}

// ResolvedArmCurve describes the final curve source and coordinates drawn for one arm.
type ResolvedArmCurve struct {
	ArmIndex  int
	GroupName string
	ColorIdx  int
	Source    string // "arm_samples" | "block_samples" | "fitted_y" | "none"
	Samples   []CurvePlotPoint
}

func resolvedDoseArmColorIdx(arms []DoseResponseArm, idx int) int {
	if idx < 0 || idx >= len(arms) {
		return 0
	}
	if len(arms) > 1 {
		allZero := true
		for _, a := range arms {
			if a.ColorIdx != 0 {
				allZero = false
				break
			}
		}
		if allZero {
			return idx
		}
	}
	return arms[idx].ColorIdx
}

// ResolvedDoseArmCurves resolves each arm's fitted curve independently so multi-arm
// dose-response charts draw every converged arm distinctly instead of dropping Arm 1+.
func ResolvedDoseArmCurves(st *DoseResponseBlockState) []ResolvedArmCurve {
	if st == nil || len(st.Arms) == 0 {
		return nil
	}
	isDose := st.Mode != "kinetic"
	out := make([]ResolvedArmCurve, 0, len(st.Arms))
	for ai, a := range st.Arms {
		rc := ResolvedArmCurve{
			ArmIndex:  ai,
			GroupName: a.GroupName,
			ColorIdx:  resolvedDoseArmColorIdx(st.Arms, ai),
			Source:    "none",
		}
		// Never fabricate a curve for a non-converged arm in dose-response mode.
		if isDose && !a.Converged {
			out = append(out, rc)
			continue
		}
		cleanAndSort := func(in []CurvePlotPoint) []CurvePlotPoint {
			pts := make([]CurvePlotPoint, 0, len(in))
			for _, cp := range in {
				if math.IsNaN(cp.X) || math.IsInf(cp.X, 0) || math.IsNaN(cp.Y) || math.IsInf(cp.Y, 0) {
					continue
				}
				if isDose && cp.X <= 0 {
					continue
				}
				pts = append(pts, cp)
			}
			sort.Slice(pts, func(i, j int) bool { return pts[i].X < pts[j].X })
			return pts
		}
		if len(a.CurveSamples) >= 2 {
			if pts := cleanAndSort(a.CurveSamples); len(pts) >= 2 {
				rc.Source = "arm_samples"
				rc.Samples = pts
				out = append(out, rc)
				continue
			}
		}
		// Backwards compatibility: block-level st.CurveSamples applies ONLY to arm 0 when arm 0 lacks CurveSamples.
		if ai == 0 && len(st.CurveSamples) >= 2 {
			if pts := cleanAndSort(st.CurveSamples); len(pts) >= 2 {
				rc.Source = "block_samples"
				rc.Samples = pts
				out = append(out, rc)
				continue
			}
		}
		fitted := make([]CurvePlotPoint, 0, len(a.Points))
		for _, pt := range a.Points {
			if pt.FittedY != nil {
				fitted = append(fitted, CurvePlotPoint{X: pt.XVal, Y: *pt.FittedY})
			}
		}
		if pts := cleanAndSort(fitted); len(pts) >= 2 {
			rc.Source = "fitted_y"
			rc.Samples = pts
		}
		out = append(out, rc)
	}
	return out
}

func formatDoseEnumLabel(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "relative":
		return "相对 IC50"
	case "absolute":
		return "绝对 IC50"
	case "excellent":
		return "优秀"
	case "marginal":
		return "临界"
	case "unusable":
		return "不可用"
	default:
		return strings.TrimSpace(v)
	}
}

func armNRangeLabel(points []DoseSummarySpec) string {
	minN, maxN := 0, 0
	for _, pt := range points {
		if pt.N <= 0 {
			continue
		}
		if minN == 0 || pt.N < minN {
			minN = pt.N
		}
		if pt.N > maxN {
			maxN = pt.N
		}
	}
	if minN == 0 {
		return ""
	}
	if minN == maxN {
		return fmt.Sprintf("n=%d", minN)
	}
	return fmt.Sprintf("n=%d–%d", minN, maxN)
}

type DoseResponseBlockState struct {
	Title               string
	Mode                string // "dose_response" | "kinetic"
	XLabel              string
	YLabel              string
	Arms                []DoseResponseArm
	CurveSamples        []CurvePlotPoint
	Bottom              float64
	Top                 float64
	HillSlope           float64
	HasParams           bool
	IC50Type            string
	ExtrapolatedIC50    bool
	IncompletePlateau   bool
	AmbiguousFit        bool
	ZPrime              *float64
	ZPrimeGrade         string
	ReadOnly            bool
	Compact             bool
	Expanded            *ui.Signal[bool]
	DebugMode           bool
	HideHeaderToggle    bool
	ReplaceCompactBadge bool
	CompactHeaderExtra  func()
	CompactFooter       func()
	ShowDetails         bool // SCI-005.5 P3 collapsible details drawer
	Rev                 *ui.Signal[uint64]
	OnToggleMode        func(string)
}

func (st *DoseResponseBlockState) ensure() {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.Expanded == nil {
		st.Expanded = ui.NewSignal(false)
	}
	if st.Mode == "" {
		st.Mode = "dose_response"
	}
}

func (st *DoseResponseBlockState) HasNonConverged() bool {
	if st == nil || st.Mode != "dose_response" {
		return false
	}
	for _, a := range st.Arms {
		if !a.Converged {
			return true
		}
	}
	return false
}

func doseArmColor(tok tokens.Tokens, idx int) s.Color {
	pal := tokens.CategoricalPalette(tok.Dark)
	if len(pal) == 0 {
		return tok.Accent
	}
	i := idx % len(pal)
	if i < 0 {
		i = -i
	}
	return pal[i]
}

func RenderDoseResponseBlock(tok tokens.Tokens, st *DoseResponseBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	st.ensure()
	if st.Compact {
		return renderDoseResponseCompact(tok, st, mobile)
	}
	isDose := st.Mode != "kinetic"

	// bounds (true log10(dose) axis in dose_response mode; linear in kinetic mode)
	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	hasNonPositiveDose := false
	mapDomainX := func(x float64) (float64, bool) {
		if !isDose {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return 0, false
			}
			return x, true
		}
		if x <= 0 || math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, false
		}
		return math.Log10(x), true
	}
	resolvedCurves := ResolvedDoseArmCurves(st)
	for _, a := range st.Arms {
		for _, p := range a.Points {
			if mx, ok := mapDomainX(p.XVal); ok {
				minX = math.Min(minX, mx)
				maxX = math.Max(maxX, mx)
			} else if isDose && p.XVal <= 0 {
				hasNonPositiveDose = true
			}
			lo := p.Mean - p.SD
			hi := p.Mean + p.SD
			if p.FittedY != nil {
				lo = math.Min(lo, *p.FittedY)
				hi = math.Max(hi, *p.FittedY)
			}
			minY = math.Min(minY, lo)
			maxY = math.Max(maxY, hi)
		}
		for _, cp := range a.CurveSamples {
			if mx, ok := mapDomainX(cp.X); ok {
				minX = math.Min(minX, mx)
				maxX = math.Max(maxX, mx)
			}
			if !math.IsNaN(cp.Y) && !math.IsInf(cp.Y, 0) {
				minY = math.Min(minY, cp.Y)
				maxY = math.Max(maxY, cp.Y)
			}
		}
	}
	for _, cp := range st.CurveSamples {
		if mx, ok := mapDomainX(cp.X); ok {
			minX = math.Min(minX, mx)
			maxX = math.Max(maxX, mx)
		}
		if !math.IsNaN(cp.Y) && !math.IsInf(cp.Y, 0) {
			minY = math.Min(minY, cp.Y)
			maxY = math.Max(maxY, cp.Y)
		}
	}
	if math.IsInf(minX, 1) {
		if isDose {
			minX, maxX = -1, 1
		} else {
			minX, maxX = 0, 1
		}
	}
	if math.IsInf(minY, 1) {
		minY, maxY = 0, 1
	}
	if maxX <= minX {
		maxX = minX + 1
	}
	if maxY <= minY {
		maxY = minY + 1
	}
	spanX := maxX - minX
	zeroAnchorX := minX - spanX*0.18
	if isDose && hasNonPositiveDose {
		minX = zeroAnchorX - spanX*0.04
	} else {
		minX -= spanX * 0.06
	}
	maxX += spanX * 0.06
	minY -= (maxY - minY) * 0.12
	maxY += (maxY - minY) * 0.12
	resolvePlotX := func(x float64) (float64, bool) {
		if mx, ok := mapDomainX(x); ok {
			return mx, true
		}
		if isDose && x <= 0 && hasNonPositiveDose {
			return zeroAnchorX, true
		}
		return 0, false
	}

	return ui.Column().Key("w2-dose-response").Style(
		s.Width(s.Fill), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface),
		s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		wave1Show(st.Rev, func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				title := stripDebugTags(st.Title, st.DebugMode)
				if title == "" {
					if isDose {
						title = "剂量–反应"
					} else {
						title = "动力学曲线"
					}
				}
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				ui.Spacer()
				activeMode := "dose_response"
				if !isDose {
					activeMode = "kinetic"
				}
				wave1SegmentedSwitcher(tok, "w2-dose:mode", "w2-dose-mode-pill", activeMode, []wave1SegmentOption{
					{Key: "dose_response", Label: "剂量–反应"},
					{Key: "kinetic", Label: "动力学"},
				}, func(next string) {
					if st.ReadOnly {
						return
					}
					st.Mode = next
					if st.OnToggleMode != nil {
						st.OnToggleMode(next)
					}
					bumpRev(st.Rev)
				})
			})

			if len(st.Arms) == 0 {
				ui.Text("尚未录入剂量数据或绑定 Run 读数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				return
			}

			if st.HasNonConverged() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Warning.Alpha(0.10)), s.BorderWidth(0)).Children(func() {
					geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(12), geo.WithStatusLabel("拟合未收敛"))
					ui.Text("拟合未收敛 · 暂不输出 IC50").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.WarningText))
					for _, a := range st.Arms {
						if !a.Converged && a.ConvergenceErr != "" {
							ui.Text(fmt.Sprintf("%s：%s", a.GroupName, a.ConvergenceErr)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
						}
					}
				})
			}

			// Chart
			plotH := float32(tok.Spacing48) * 3
			if mobile {
				plotH = float32(tok.Spacing48)*2 + float32(tok.Spacing24)
			}
			ui.Box().Style(s.Width(s.Fill), s.Height(plotH), s.Radius(tok.InnerPanelRadius(tok.Spacing4)), s.Background(tok.RecessedWell), s.BorderWidth(0)).Draw(func(p *ui.Painter, r ui.Rect) {
				padL := float32(tok.Spacing48)
				padR := float32(tok.Spacing16)
				padT := float32(tok.Spacing12)
				padB := float32(tok.Spacing24)
				pw := r.W - padL - padR
				ph := r.H - padT - padB
				if pw <= 20 || ph <= 20 {
					return
				}
				toX := func(x float64) float32 { return r.X + padL + float32((x-minX)/(maxX-minX))*pw }
				toY := func(y float64) float32 { return r.Y + padT + ph - float32((y-minY)/(maxY-minY))*ph }
				for k := 0; k <= 4; k++ {
					yt := minY + (maxY-minY)*float64(k)/4
					yy := toY(yt)
					p.StrokePath((&ui.Path{}).MoveTo(r.X+padL, yy).LineTo(r.X+padL+pw, yy), 1, tok.BorderSubtle.Alpha(0.6))
					ts := p.ShapeText(formatAxisTick(yt), s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(ts, r.X+padL-float32(ts.Width)-float32(tok.Spacing4), yy-float32(ts.Height)*0.5, tok.TextMuted)
				}
				for k := 0; k <= 4; k++ {
					xt := minX + (maxX-minX)*float64(k)/4
					xx := toX(xt)
					var tickLbl string
					if isDose {
						if hasNonPositiveDose && k == 0 {
							tickLbl = "0"
						} else {
							tickLbl = formatAxisTick(math.Pow(10, xt))
						}
					} else {
						tickLbl = formatAxisTick(xt)
					}
					ts := p.ShapeText(tickLbl, s.FontSize(float32(tok.TextMeta)), 0)
					p.Text(ts, xx-float32(ts.Width)*0.5, r.Y+padT+ph+float32(tok.Spacing4), tok.TextMuted)
				}
				if isDose && hasNonPositiveDose {
					divX := toX(zeroAnchorX + spanX*0.09)
					drawDashedSegment(p, divX, r.Y+padT, divX, r.Y+padT+ph, tok.BorderSubtle, 1)
				}
				p.StrokePath((&ui.Path{}).MoveTo(r.X+padL, r.Y+padT).LineTo(r.X+padL, r.Y+padT+ph).LineTo(r.X+padL+pw, r.Y+padT+ph), 1.2, tok.BorderStrong)
				// Multi-arm fitted curves: render every converged arm independently in its own distinct color.
				for _, rc := range resolvedCurves {
					if len(rc.Samples) < 2 {
						continue
					}
					col := doseArmColor(tok, rc.ColorIdx)
					path := &ui.Path{}
					started := false
					for _, cp := range rc.Samples {
						mx, ok := resolvePlotX(cp.X)
						if !ok || math.IsNaN(cp.Y) || math.IsInf(cp.Y, 0) {
							started = false
							continue
						}
						x, y := toX(mx), toY(cp.Y)
						if !started {
							path.MoveTo(x, y)
							started = true
						} else {
							path.LineTo(x, y)
						}
					}
					if started {
						p.StrokePath(path, 1.8, col)
					}
				}
				// mean ± SD error bars
				capHalf := float32(tok.Spacing4)
				for ai, a := range st.Arms {
					col := doseArmColor(tok, resolvedDoseArmColorIdx(st.Arms, ai))
					for _, pt := range a.Points {
						mx, ok := resolvePlotX(pt.XVal)
						if !ok {
							continue
						}
						cx := toX(mx)
						yMean := toY(pt.Mean)
						yLo := toY(pt.Mean - pt.SD)
						yHi := toY(pt.Mean + pt.SD)
						p.StrokePath((&ui.Path{}).MoveTo(cx, yHi).LineTo(cx, yLo), 1.5, col)
						p.StrokePath((&ui.Path{}).MoveTo(cx-capHalf, yHi).LineTo(cx+capHalf, yHi), 1.5, col)
						p.StrokePath((&ui.Path{}).MoveTo(cx-capHalf, yLo).LineTo(cx+capHalf, yLo), 1.5, col)
						if !a.Converged && isDose {
							// hollow marker signals untrusted fit arm
							p.Border(ui.Rect{X: cx - float32(tok.Spacing4), Y: yMean - float32(tok.Spacing4), W: float32(tok.Spacing8), H: float32(tok.Spacing8)}, col, 1.5, float32(tok.Spacing4))
							p.Fill(ui.Rect{X: cx - float32(tok.Spacing4)*0.5, Y: yMean - float32(tok.Spacing4)*0.5, W: float32(tok.Spacing4), H: float32(tok.Spacing4)}, tok.Surface, float32(tok.Spacing4)*0.5)
						} else {
							p.Fill(ui.Rect{X: cx - float32(tok.Spacing4), Y: yMean - float32(tok.Spacing4), W: float32(tok.Spacing8), H: float32(tok.Spacing8)}, col, float32(tok.Spacing4))
							p.Border(ui.Rect{X: cx - float32(tok.Spacing4), Y: yMean - float32(tok.Spacing4), W: float32(tok.Spacing8), H: float32(tok.Spacing8)}, tok.Surface, 1, float32(tok.Spacing4))
						}
					}
				}
			})

			// axis labels + legend
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				xl := st.XLabel
				if xl == "" {
					xl = "浓度"
				}
				xAxisCaption := fmt.Sprintf("%s →", xl)
				if isDose && !strings.Contains(strings.ToLower(xl), "log") {
					xAxisCaption = fmt.Sprintf("log₁₀(%s) →", xl)
				}
				yl := st.YLabel
				if yl == "" {
					yl = "响应"
				}
				ui.Text(xAxisCaption).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
				ui.Text(fmt.Sprintf("↑ %s（均值 ± SD）", yl)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
				ui.Spacer()
				for ai, a := range st.Arms {
					col := doseArmColor(tok, resolvedDoseArmColorIdx(st.Arms, ai))
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.Radius(float32(tok.PillRadius)), s.Background(col))
						ui.Text(a.GroupName).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text), s.SingleLine(true))
					})
				}
			})

			// SCI-005.4 / SCI-005.5 structured 4PL parameter & quality strip
			if st.HasParams || st.ZPrime != nil || st.ExtrapolatedIC50 || st.IncompletePlateau || st.AmbiguousFit {
				var cells []func()
				if st.HasParams {
					cells = append(cells,
						func() { wave1KPIItem(tok, "斜率", fmt.Sprintf("HillSlope = %s", formatFloatCleanZero(st.HillSlope)), true) },
						func() { wave1KPIItem(tok, "动态跨度", fmt.Sprintf("Top–Bottom = %s", formatFloatCleanZero(st.Top-st.Bottom)), false) },
					)
				}
				if st.ZPrime != nil {
					zpTxt := fmt.Sprintf("Z' = %.3f", *st.ZPrime)
					if gLbl := formatDoseEnumLabel(st.ZPrimeGrade); gLbl != "" {
						zpTxt += " · " + gLbl
					}
					cells = append(cells, func() { wave1KPIItem(tok, "质控因子", zpTxt, true) })
				}
				if len(cells) > 0 {
					wave1ParamStrip(tok, mobile, cells...)
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					if st.HasParams {
						if icLbl := formatDoseEnumLabel(st.IC50Type); icLbl != "" {
							wave1P2Text(tok, icLbl)
						}
					}
					if st.ExtrapolatedIC50 {
						wave1StatusBadge(tok, "外推 IC50", "warning")
					}
					if st.IncompletePlateau {
						wave1StatusBadge(tok, "平台未完全收敛", "warning")
					}
					if st.AmbiguousFit {
						wave1StatusBadge(tok, "拟合存在歧义", "warning")
					}
					ui.Spacer()
					wave1DetailsToggle(tok, "w2-dose-details", st.ShowDetails, "拟合诊断", func() {
						st.ShowDetails = !st.ShowDetails
						bumpRev(st.Rev)
					})
				})
				if st.ShowDetails && st.HasParams {
					wave1AdvDrawer(tok, func() {
						wave1P2Text(tok, fmt.Sprintf("Bottom = %s · Top = %s · HillSlope = %s", formatFloatCleanZero(st.Bottom), formatFloatCleanZero(st.Top), formatFloatCleanZero(st.HillSlope)))
					})
				}
			}

			// Summary table with aligned columns and hairline dividers (horizontal scroll safe on narrow viewports)
			if len(st.Arms) > 0 {
				tableContent := func() {
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(384), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
						// header
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Box().Style(s.Grow(2), s.MinWidth(96)).Children(func() {
								ui.Text("组别").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
							})
							ui.Row().Style(s.Width(112), s.Justify(s.End), s.NoShrink(true)).Children(func() {
								if isDose {
									ui.Text("IC50").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
								} else {
									ui.Text("终点").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
								}
							})
							ui.Row().Style(s.Width(96), s.Justify(s.End), s.NoShrink(true)).Children(func() {
								ui.Text("R²").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
							})
							ui.Row().Style(s.Width(80), s.Justify(s.End), s.NoShrink(true)).Children(func() {
								ui.Text("状态").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
							})
						})
						for ai, a := range st.Arms {
							arm := a
							armCol := doseArmColor(tok, resolvedDoseArmColorIdx(st.Arms, ai))
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
							ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Row().Style(s.Grow(2), s.MinWidth(96), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Box().Style(s.Width(float32(tok.Spacing8)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.PillRadius)), s.Background(armCol), s.NoShrink(true))
										ui.Text(arm.GroupName).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
										if nLbl := armNRangeLabel(arm.Points); nLbl != "" {
											ui.Text(nLbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
										}
									})
									ic50 := arm.IC50Text
									if isDose && !arm.Converged {
										ic50 = "未收敛"
									}
									if strings.TrimSpace(ic50) == "" {
										ic50 = "—"
									}
									ui.Row().Style(s.Width(112), s.Justify(s.End), s.NoShrink(true)).Children(func() {
										if isDose {
											ui.Text(fmt.Sprintf("IC50 %s", ic50)).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
										} else {
											ui.Text(ic50).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
										}
									})
									ui.Row().Style(s.Width(96), s.Justify(s.End), s.NoShrink(true)).Children(func() {
										r2Text := fmt.Sprintf("%.4f", arm.R2)
										if isDose && !arm.Converged {
											r2Text = "—"
										}
										ui.Text(r2Text).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
									})
									ui.Row().Style(s.Width(80), s.Justify(s.End), s.NoShrink(true)).Children(func() {
										if isDose && !arm.Converged {
											wave1StatusBadge(tok, "未收敛", "warning")
										} else if arm.Converged {
											wave1StatusBadge(tok, "已收敛", "success")
										} else {
											wave1StatusBadge(tok, "—", "draft")
										}
									})
								})
								// Per-arm Prism diagnostics (never drop Arm 1+ warnings!)
								if arm.HasParams || arm.ExtrapolatedIC50 || arm.IncompletePlateau || arm.AmbiguousFit {
									ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
										if arm.HasParams {
											ui.Text(fmt.Sprintf("HillSlope = %s · Top–Bottom = %s", formatFloatCleanZero(arm.HillSlope), formatFloatCleanZero(arm.Top-arm.Bottom))).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
											if icLbl := formatDoseEnumLabel(arm.IC50Type); icLbl != "" {
												ui.Text(icLbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
											}
										}
										if arm.ExtrapolatedIC50 {
											wave1StatusBadge(tok, "外推 IC50", "warning")
										}
										if arm.IncompletePlateau {
											wave1StatusBadge(tok, "平台未完全收敛", "warning")
										}
										if arm.AmbiguousFit {
											wave1StatusBadge(tok, "拟合存在歧义", "warning")
										}
									})
								}
								// per-point SEM detail line (compact)
								if !mobile {
									parts := []string{}
									for _, pt := range arm.Points {
										lbl := pt.XLabel
										if lbl == "" {
											lbl = formatFloatCleanZero(pt.XVal)
										}
										parts = append(parts, fmt.Sprintf("%s: %s±%s (SEM %s)", lbl, formatFloatCleanZero(pt.Mean), formatFloatCleanZero(pt.SD), formatFloatCleanZero(pt.SEM)))
									}
									if len(parts) > 0 {
										ui.Text(strings.Join(parts, " · ")).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
									}
								}
							})
						}
					})
				}
				if mobile {
					ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.MinWidth(0)).Children(tableContent)
				} else {
					tableContent()
				}
			}
		})
	})
}

func renderDoseResponseCompact(tok tokens.Tokens, st *DoseResponseBlockState, mobile bool) ui.Element {
	headerFn := func() compactZoomHeader {
		isDose := st.Mode != "kinetic"
		title := st.Title
		if title == "" {
			if isDose {
				title = "剂量–反应"
			} else {
				title = "动力学曲线"
			}
		}
		xl := st.XLabel
		if xl == "" {
			xl = "浓度"
		}
		yl := st.YLabel
		if yl == "" {
			yl = "响应"
		}
		sub := fmt.Sprintf("%d 个分组 · %s → %s", len(st.Arms), xl, yl)
		badgeLbl, badgeTone := "待绑定数据", "draft"
		if len(st.Arms) > 0 {
			if st.HasNonConverged() {
				badgeLbl, badgeTone = "部分未收敛", "warning"
			} else {
				badgeLbl, badgeTone = "已收敛", "success"
			}
		}
		return compactZoomHeader{
			Title:               title,
			Subtitle:            sub,
			BadgeLabel:          badgeLbl,
			BadgeTone:           badgeTone,
			HideHeaderToggle:    st.HideHeaderToggle,
			ReplaceCompactBadge: st.ReplaceCompactBadge,
			CompactHeaderExtra:  st.CompactHeaderExtra,
		}
	}

	return renderCompactZoomCard(
		tok,
		"w2-dose-compact",
		st.Rev,
		headerFn,
		st.Expanded,
		st.ReadOnly,
		func() bool { return st.DebugMode },
		func() {
			wave1Show(st.Rev, func() {
				isDose := st.Mode != "kinetic"
				if len(st.Arms) == 0 {
					ui.Text("尚未录入剂量数据或绑定 Run 读数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					return
				}
				if st.HasNonConverged() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Warning.Alpha(0.10)), s.BorderWidth(0)).Children(func() {
						geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(12), geo.WithStatusLabel("拟合未收敛"))
						ui.Text("拟合未收敛 · 暂不输出 IC50").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.WarningText))
					})
				}
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
					s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
					s.Background(tok.RecessedWell),
					s.BorderWidth(0),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					for idx, a := range st.Arms {
						arm := a
						col := doseArmColor(tok, arm.ColorIdx)
						ic50 := arm.IC50Text
						if isDose && !arm.Converged {
							ic50 = "未收敛"
						}
						if strings.TrimSpace(ic50) == "" {
							ic50 = "—"
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Box().Style(s.Width(float32(tok.Spacing8)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.PillRadius)), s.Background(col), s.NoShrink(true))
								ui.Text(arm.GroupName).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
								if isDose {
									ui.Text("IC50 " + ic50).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
								} else {
									ui.Text(ic50).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
								}
								ui.Spacer()
								r2Label := fmt.Sprintf("R² = %.3f", arm.R2)
								if isDose && !arm.Converged {
									r2Label = "R² = —"
								}
								ui.Text(r2Label).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
							})
							r2Frac := arm.R2
							if r2Frac < 0 {
								r2Frac = 0
							}
							if r2Frac > 1 {
								r2Frac = 1
							}
							if isDose && !arm.Converged {
								renderCompactProportionalBar(tok, float32(tok.Spacing8)*0.75, compactBarSegment{Frac: r2Frac, Color: tok.Warning})
							} else {
								renderCompactProportionalBar(tok, float32(tok.Spacing8)*0.75, compactBarSegment{Frac: r2Frac, Color: col})
							}
						})
						if idx < len(st.Arms)-1 {
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
						}
					}
				})
			})
		},
		func() {
			wave1Show(st.Rev, func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					activeMode := "dose_response"
					if st.Mode == "kinetic" {
						activeMode = "kinetic"
					}
					wave1FieldPair(tok, "曲线模式", func() {
						wave1SegmentedSwitcher(tok, "w2-dose-compact:mode", "w2-dose-compact-mode-pill", activeMode, []wave1SegmentOption{
							{Key: "dose_response", Label: "剂量–反应"},
							{Key: "kinetic", Label: "动力学"},
						}, func(next string) {
							if st.ReadOnly {
								return
							}
							st.Mode = next
							if st.OnToggleMode != nil {
								st.OnToggleMode(next)
							}
							bumpRev(st.Rev)
						})
					})
				})
			})
			_ = mobile
		},
		st.CompactFooter,
	)
}
