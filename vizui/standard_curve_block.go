package vizui

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type StandardCurveModelKind string

const (
	StandardCurveOLS    StandardCurveModelKind = "ols"
	StandardCurveWLS1X  StandardCurveModelKind = "wls_1_x"
	StandardCurveWLS1X2 StandardCurveModelKind = "wls_1_x2"
	StandardCurve4PL    StandardCurveModelKind = "4pl"
)

type StandardPointSpec struct {
	Label    string
	X        float64
	Y        float64
	Included bool
	Excluded bool
}

type UnknownReadoutSpec struct {
	Label  string
	Signal float64
	Conc   *float64
	Flag   string
}

// CurvePlotPoint is a sampled point along a fitted smooth curve (4PL, WLS, or OLS).
type CurvePlotPoint struct {
	X float64
	Y float64
}

type StandardCurveBlockState struct {
	Title               string
	Metric              string
	Unit                string
	Model               string
	Converged           bool
	ConvergenceErr      string
	R2                  float64
	RMSE                float64
	CalibrationMin      float64
	CalibrationMax      float64
	HasAcceptedRange    *bool
	LLOQ                float64
	ULOQ                float64
	EquationText        string
	Points              []StandardPointSpec
	Unknowns            []UnknownReadoutSpec
	CurveSamples        []CurvePlotPoint
	Residuals           []float64
	RelativeErrorsPct   []float64
	Top                 float64
	Bottom              float64
	EC50                float64
	HillSlope           float64
	AmbiguousFit        bool
	FitWarnings         []string
	ReadOnly            bool
	Compact             bool
	Expanded            *ui.Signal[bool]
	DebugMode           bool
	HideHeaderToggle    bool
	ReplaceCompactBadge bool
	CompactHeaderExtra  func()
	CompactFooter       func()
	Rev                 *ui.Signal[uint64]
	OnModelChange       func(string)
	OnTogglePoint       func(idx int)
	OnChange            func()

	interactCtrl *interact.SessionController
	pointSigs    []*ui.Signal[interact.CurvePoint]
}

func (st *StandardCurveBlockState) ensure() {
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	if st.Expanded == nil {
		st.Expanded = ui.NewSignal(false)
	}
	if st.Model == "" {
		st.Model = "ols"
	}
	ensureInteractCtrl(&st.interactCtrl)
	if len(st.pointSigs) != len(st.Points) {
		next := make([]*ui.Signal[interact.CurvePoint], len(st.Points))
		for i, pt := range st.Points {
			lbl := pt.Label
			if lbl == "" {
				lbl = formatFloatCleanZero(pt.X)
			}
			next[i] = ui.NewSignal(interact.CurvePoint{
				X:        pt.X,
				Y:        pt.Y,
				Excluded: !pt.isIncluded(),
				Label:    lbl,
			})
		}
		st.pointSigs = next
	}
}

func (pt StandardPointSpec) isIncluded() bool { return pt.Included && !pt.Excluded }

func standardUnknownFlag(u UnknownReadoutSpec, lloq, uloq float64) string {
	f := strings.TrimSpace(u.Flag)
	if f != "" {
		switch strings.ToLower(f) {
		case "ok", "in_range", "in-range", "normal", "pass", "valid", "量程内", "正常":
			return ""
		case "below_lloq", "below", "<lloq":
			return "<LLOQ"
		case "above_uloq", "above", ">uloq":
			return ">ULOQ"
		case "out_of_range", "out-of-range":
			return "超出量程"
		default:
			return f
		}
	}
	if u.Conc == nil {
		return "超出量程"
	}
	if lloq > 0 && *u.Conc < lloq {
		return "<LLOQ"
	}
	if uloq > 0 && *u.Conc > uloq {
		return ">ULOQ"
	}
	return ""
}

func standardUnknownGeoFlag(flag string) geo.RangeFlag {
	switch flag {
	case "<LLOQ":
		return geo.RangeBelow
	case ">ULOQ", "超出量程":
		return geo.RangeAbove
	default:
		return geo.RangeIn
	}
}

func RenderStandardCurveBlock(tok tokens.Tokens, st *StandardCurveBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	st.ensure()
	if st.Compact {
		return renderStandardCurveCompact(tok, st, mobile)
	}
	mid, deep, _ := editorialSteelColors(tok)

	// bounds from included/all points + unknowns conc
	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, p := range st.Points {
		minX = math.Min(minX, p.X)
		maxX = math.Max(maxX, p.X)
		minY = math.Min(minY, p.Y)
		maxY = math.Max(maxY, p.Y)
	}
	for _, cp := range st.CurveSamples {
		if math.IsNaN(cp.X) || math.IsInf(cp.X, 0) || math.IsNaN(cp.Y) || math.IsInf(cp.Y, 0) {
			continue
		}
		minX = math.Min(minX, cp.X)
		maxX = math.Max(maxX, cp.X)
		minY = math.Min(minY, cp.Y)
		maxY = math.Max(maxY, cp.Y)
	}
	for _, u := range st.Unknowns {
		if u.Conc != nil {
			minX = math.Min(minX, *u.Conc)
			maxX = math.Max(maxX, *u.Conc)
		}
		minY = math.Min(minY, u.Signal)
		maxY = math.Max(maxY, u.Signal)
	}
	if math.IsInf(minX, 1) {
		minX, maxX, minY, maxY = 0, 1, 0, 1
	}
	if maxX <= minX {
		maxX = minX + 1
	}
	if maxY <= minY {
		maxY = minY + 1
	}
	padX := (maxX - minX) * 0.08
	padY := (maxY - minY) * 0.12
	minX -= padX
	maxX += padX
	minY -= padY
	maxY += padY
	if minY < 0 && minY > -padY { /* keep */
	}

	// OLS fit for linear curve/residuals ONLY when model is linear/OLS.
	isLinearModel := st.Model == "" || strings.EqualFold(st.Model, "ols") || strings.EqualFold(st.Model, "linear")
	var sx, sy float64
	n := 0
	for _, p := range st.Points {
		if p.isIncluded() {
			sx += p.X
			sy += p.Y
			n++
		}
	}
	slope, intercept := 0.0, 0.0
	if isLinearModel && n >= 2 {
		mx, my := sx/float64(n), sy/float64(n)
		var num, den float64
		for _, p := range st.Points {
			if !p.isIncluded() {
				continue
			}
			num += (p.X - mx) * (p.Y - my)
			den += (p.X - mx) * (p.X - mx)
		}
		if den != 0 {
			slope = num / den
		}
		intercept = my - slope*mx
	}

	return ui.Column().Key("w2-standard-curve").Style(
		s.Width(s.Fill), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface),
		s.BorderWidth(1), s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		wave1Show(st.Rev, func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				title := stripDebugTags(st.Title, st.DebugMode)
				if title == "" {
					title = "标准曲线"
				}
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				if st.Metric != "" {
					ui.Text(st.Metric).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
				}
				ui.Spacer()
				if len(st.Points) == 0 {
					wave1StatusBadge(tok, "待绑定数据", "draft")
				} else if st.Converged {
					wave1StatusBadge(tok, "已收敛", "success")
				} else {
					wave1StatusBadge(tok, "未收敛", "danger")
				}
			})

			if len(st.Points) == 0 {
				ui.Text("尚未录入标准点或绑定 Run 读数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				return
			}

			if !st.Converged {
				msg := "模型未收敛"
				if st.ConvergenceErr != "" {
					msg += " · " + st.ConvergenceErr
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DangerBg), s.BorderWidth(0)).Children(func() {
					ui.Text(msg).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.DangerText))
				})
			}

			// Model segmented switcher
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				wave1SegmentedSwitcher(tok, "w2-std:model", "w2-std-model-pill", st.Model, []wave1SegmentOption{
					{Key: "ols", Label: "OLS"},
					{Key: "wls_1_x", Label: "1/x"},
					{Key: "wls_1_x2", Label: "1/x²"},
					{Key: "4pl", Label: "4PL"},
				}, func(next string) {
					if st.ReadOnly {
						return
					}
					st.Model = next
					if st.OnModelChange != nil {
						st.OnModelChange(next)
					}
					bumpRev(st.Rev)
				})
				ui.Spacer()
				eq := st.EquationText
				if eq == "" && isLinearModel && n >= 2 {
					eq = fmt.Sprintf("y = %s·x + %s", formatFloatCleanZero(slope), formatFloatCleanZero(intercept))
				}
				if eq != "" {
					ui.Text(eq).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
				}
			})

			// Stats strip
			accepted := (st.HasAcceptedRange != nil && *st.HasAcceptedRange) || (st.HasAcceptedRange == nil && (st.LLOQ > 0 || st.ULOQ > 0))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Text(fmt.Sprintf("R² = %.4f", st.R2)).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
				ui.Text(fmt.Sprintf("RMSE = %s", formatFloatCleanZero(st.RMSE))).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
				if st.CalibrationMax > 0 {
					covTxt := fmt.Sprintf("校准覆盖 %s–%s", formatFloatCleanZero(st.CalibrationMin), formatFloatCleanZero(st.CalibrationMax))
					if st.Unit != "" {
						covTxt += " " + st.Unit
					}
					ui.Text(covTxt).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
				}
				if accepted {
					rangeTxt := fmt.Sprintf("定量区间 %s–%s", formatFloatCleanZero(st.LLOQ), formatFloatCleanZero(st.ULOQ))
					if st.Unit != "" {
						rangeTxt += " " + st.Unit
					}
					ui.Text(rangeTxt).ContentTransition(motion.NumericRoll()).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.FontWeight(s.Medium), s.TextColor(tok.InfoText), s.SingleLine(true))
				} else {
					wave1StatusBadge(tok, "未建立有效定量区间", "warning")
				}
				if st.AmbiguousFit {
					wave1StatusBadge(tok, "拟合存在歧义", "warning")
				}
				for _, fw := range st.FitWarnings {
					if trimmed := strings.TrimSpace(fw); trimmed != "" {
						wave1StatusBadge(tok, trimmed, "warning")
					}
				}
			})
			hasSamples := len(st.CurveSamples) >= 2
			hasProvidedRes := len(st.Residuals) == len(st.Points) && len(st.Points) > 0
			ui.Box().Style(s.Width(s.Fill), s.Height(float32(tok.Spacing4)*0.25), s.Background(tok.HairlineDivider))

			// Combined Scatter + Residual instrument well (single borderless RecessedWell separated by HairlineDivider)
			plotH := float32(tok.Spacing48) * 3
			if mobile {
				plotH = float32(tok.Spacing48)*2 + float32(tok.Spacing24)
			}
			ui.Column().Style(
				s.Width(s.Fill),
				s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
				s.Background(tok.RecessedWell),
				s.BorderWidth(0),
				s.Padding(float32(tok.Spacing8)),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(plotH)).Draw(func(p *ui.Painter, r ui.Rect) {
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
					// gridlines
					for k := 0; k <= 4; k++ {
						yt := minY + (maxY-minY)*float64(k)/4
						yy := toY(yt)
						p.StrokePath((&ui.Path{}).MoveTo(r.X+padL, yy).LineTo(r.X+padL+pw, yy), 1, tok.BorderSubtle.Alpha(0.6))
						ts := p.ShapeText(formatAxisTick(yt), s.FontSize(float32(tok.TextMeta)), 0)
						p.Text(ts, r.X+padL-float32(ts.Width)-float32(tok.Spacing4), yy-float32(ts.Height)*0.5, tok.TextMuted)
					}
					// LLOQ-ULOQ shaded acceptance corridor + dashed limits + tucked edge labels
					if st.LLOQ > 0 && st.ULOQ > st.LLOQ {
						lxRaw := toX(st.LLOQ)
						uxRaw := toX(st.ULOQ)
						xLeft := r.X + padL
						xRight := r.X + padL + pw
						lx := min(max(lxRaw, xLeft), xRight)
						ux := min(max(uxRaw, xLeft), xRight)
						if ux > lx {
							p.Fill(ui.Rect{X: lx, Y: r.Y + padT, W: ux - lx, H: ph}, tok.Fill2, 0)
						}
					}
					var lloqLabelEnd float32 = -1
					if st.LLOQ > minX && st.LLOQ < maxX {
						xx := toX(st.LLOQ)
						drawDashedSegment(p, xx, r.Y+padT, xx, r.Y+padT+ph, tok.Warning, 1.2)
						ts := p.ShapeText("LLOQ", s.FontSize(float32(tok.TextMeta)), 0)
						lblX := xx + float32(tok.Spacing4)*0.5
						if lblX+float32(ts.Width) > r.X+padL+pw {
							lblX = xx - float32(ts.Width) - float32(tok.Spacing4)*0.5
						}
						p.Text(ts, lblX, r.Y+padT+float32(tok.Spacing4)*0.5, tok.WarningText)
						lloqLabelEnd = lblX + float32(ts.Width) + float32(tok.Spacing4)
					}
					if st.ULOQ > minX && st.ULOQ < maxX {
						xx := toX(st.ULOQ)
						drawDashedSegment(p, xx, r.Y+padT, xx, r.Y+padT+ph, tok.Danger, 1.2)
						ts := p.ShapeText("ULOQ", s.FontSize(float32(tok.TextMeta)), 0)
						lblX := xx - float32(ts.Width) - float32(tok.Spacing4)*0.5
						if lblX < r.X+padL {
							lblX = xx + float32(tok.Spacing4)*0.5
						}
						if lloqLabelEnd > 0 && lblX < lloqLabelEnd {
							lblX = xx + float32(tok.Spacing4)*0.5
						}
						if lblX+float32(ts.Width) <= r.X+padL+pw {
							p.Text(ts, lblX, r.Y+padT+float32(tok.Spacing4)*0.5, tok.DangerText)
						}
					}
					// axes
					p.StrokePath((&ui.Path{}).MoveTo(r.X+padL, r.Y+padT).LineTo(r.X+padL, r.Y+padT+ph).LineTo(r.X+padL+pw, r.Y+padT+ph), 1.2, tok.BorderStrong)
					// smooth fitted curve from real CurveSamples (4PL / WLS / OLS), or linear OLS fallback
					if hasSamples {
						curvePath := &ui.Path{}
						started := false
						for _, cp := range st.CurveSamples {
							if math.IsNaN(cp.X) || math.IsInf(cp.X, 0) || math.IsNaN(cp.Y) || math.IsInf(cp.Y, 0) {
								started = false
								continue
							}
							px, py := toX(cp.X), toY(cp.Y)
							if !started {
								curvePath.MoveTo(px, py)
								started = true
							} else {
								curvePath.LineTo(px, py)
							}
						}
						if started {
							p.StrokePath(curvePath, 1.8, mid)
						}
					} else if isLinearModel && n >= 2 {
						p.StrokePath((&ui.Path{}).MoveTo(toX(minX), toY(slope*minX+intercept)).LineTo(toX(maxX), toY(slope*maxX+intercept)), 1.8, mid)
					}
					// points
					for _, pt := range st.Points {
						pp := pt
						cx, cy := toX(pp.X), toY(pp.Y)
						rad := float32(tok.Spacing4)
						if pp.isIncluded() {
							p.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, deep, rad)
						} else {
							p.Border(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, tok.TextMuted, 1.2, rad)
							p.StrokePath((&ui.Path{}).MoveTo(cx-rad, cy-rad).LineTo(cx+rad, cy+rad), 1.2, tok.TextMuted)
						}
					}
					// unknowns
					for _, u := range st.Unknowns {
						if u.Conc == nil {
							continue
						}
						ux, uy := toX(*u.Conc), toY(u.Signal)
						flag := standardUnknownFlag(u, st.LLOQ, st.ULOQ)
						col := tok.Warning
						if flag == "" {
							col = tok.Accent
						}
						if flag == ">ULOQ" {
							col = tok.Danger
						}
						rad := float32(tok.Spacing8) * 0.75
						p.Fill(ui.Rect{X: ux - rad, Y: uy - rad, W: rad * 2, H: rad * 2}, col, rad)
						p.Border(ui.Rect{X: ux - rad, Y: uy - rad, W: rad * 2, H: rad * 2}, tok.Surface, 1.5, rad)
					}
					// x tick labels
					for k := 0; k <= 4; k++ {
						xt := minX + (maxX-minX)*float64(k)/4
						xx := toX(xt)
						ts := p.ShapeText(formatAxisTick(xt), s.FontSize(float32(tok.TextMeta)), 0)
						p.Text(ts, xx-float32(ts.Width)*0.5, r.Y+padT+ph+float32(tok.Spacing4), tok.TextMuted)
					}
				})

				if !isLinearModel && !hasSamples {
					ui.Text("4PL / 加权拟合结果以顶部方程与 R² 为准，此处展示实测标准点").Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					)
				}

				// Inline calibration chips integrated directly beneath the curve axis inside the same well.
				if len(st.Points) > 0 {
					idxs := make([]int, len(st.Points))
					for i := range idxs {
						idxs[i] = i
					}
					sort.Slice(idxs, func(a, b int) bool { return st.Points[idxs[a]].X < st.Points[idxs[b]].X })
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("标准点").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true), s.NoShrink(true))
						for _, idx := range idxs {
							i := idx
							pt := st.Points[i]
							shortLbl := pt.Label
							if shortLbl == "" {
								shortLbl = formatFloatCleanZero(pt.X)
							}
							if st.ReadOnly {
								lbl := shortLbl + fmt.Sprintf(" (%s,%s)", formatFloatCleanZero(pt.X), formatFloatCleanZero(pt.Y))
								if pt.isIncluded() {
									wave1PillKey(tok, fmt.Sprintf("w2-std:point:%d", i), lbl, true, nil)
								} else {
									wave1PillKey(tok, fmt.Sprintf("w2-std:point:%d", i), lbl+"（已剔除）", false, nil)
								}
								continue
							}
							ptSig := st.pointSigs[i]
							wantPt := interact.CurvePoint{
								X:        pt.X,
								Y:        pt.Y,
								Excluded: !pt.isIncluded(),
								Label:    shortLbl,
							}
							if ptSig.Peek() != wantPt {
								ptSig.Set(wantPt)
							}
							ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
								interact.CurveNode(
									tok,
									ptSig,
									interact.WithCurveNodeLabel("标准点 "+shortLbl),
									interact.WithCurveNodeCanvas(40, 32),
									interact.WithCurveNodeDomain(minX, maxX, minY, maxY),
									interact.WithCurveNodeUnits(st.Unit, ""),
									interact.WithCurveNodeLocked(st.ReadOnly),
									interact.WithCurveNodeController(ensureInteractCtrl(&st.interactCtrl)),
									interact.WithCurveNodeHooks(interact.DragHooks[interact.CurvePoint]{
										OnCommit: func(start, final interact.CurvePoint) {
											if i < 0 || i >= len(st.Points) {
												return
											}
											if start.Excluded != final.Excluded {
												toggleStdPoint(st, i)
												ptSig.Set(interact.CurvePoint{
													X:        st.Points[i].X,
													Y:        st.Points[i].Y,
													Excluded: !st.Points[i].isIncluded(),
													Label:    shortLbl,
												})
												return
											}
											if start.X != final.X || start.Y != final.Y {
												st.Points[i].X = final.X
												st.Points[i].Y = final.Y
												if st.OnChange != nil {
													st.OnChange()
												}
												bumpRev(st.Rev)
											}
										},
									}),
								)
								nodeTxt := shortLbl
								nodeCol := tok.Text
								if !pt.isIncluded() {
									nodeTxt = shortLbl + " ×"
									nodeCol = tok.TextMuted
								}
								ui.Text(nodeTxt).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontFeatures("tnum"),
									s.TextColor(nodeCol),
									s.SingleLine(true),
								)
							})
						}
					})
				}

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

				// Residual strip inside the same instrument well (supports real non-OLS Residuals and keeps excluded points visible)
				if isLinearModel || hasProvidedRes {
					resTitle := "残差"
					if len(st.RelativeErrorsPct) == len(st.Points) && len(st.Points) > 0 {
						resTitle = "残差（含 %RE 校准审计）"
					}
					ui.Text(resTitle).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					ui.Box().Style(s.Width(s.Fill), s.Height(float32(tok.Spacing24)+float32(tok.Spacing8))).Draw(func(p *ui.Painter, r ui.Rect) {
						padL := float32(tok.Spacing48)
						padR := float32(tok.Spacing16)
						pw := r.W - padL - padR
						midY := r.Y + r.H*0.5
						if pw <= 20 || (!hasProvidedRes && n < 2) {
							p.StrokePath((&ui.Path{}).MoveTo(r.X+padL, midY).LineTo(r.X+padL+pw, midY), 1, tok.BorderStrong)
							return
						}
						var maxRes float64
						res := make(map[int]float64, len(st.Points))
						for i, pt := range st.Points {
							var rv float64
							if hasProvidedRes {
								rv = st.Residuals[i]
							} else {
								rv = pt.Y - (slope*pt.X + intercept)
							}
							if math.IsNaN(rv) || math.IsInf(rv, 0) {
								continue
							}
							res[i] = rv
							// Scale exclusively by included points so huge excluded outliers never crush valid residuals.
							if pt.isIncluded() && math.Abs(rv) > maxRes {
								maxRes = math.Abs(rv)
							}
						}
						if maxRes == 0 {
							for _, rv := range res {
								if math.Abs(rv) > maxRes {
									maxRes = math.Abs(rv)
								}
							}
						}
						if maxRes == 0 {
							maxRes = 1
						}
						p.StrokePath((&ui.Path{}).MoveTo(r.X+padL, midY).LineTo(r.X+padL+pw, midY), 1, tok.BorderStrong)
						toX := func(x float64) float32 { return r.X + padL + float32((x-minX)/(maxX-minX))*pw }
						amp := r.H*0.5 - float32(tok.Spacing4)
						rad := float32(tok.Spacing4) * 0.75
						for i, pt := range st.Points {
							rv, ok := res[i]
							if !ok {
								continue
							}
							clamped := false
							scaled := rv / maxRes
							if scaled > 1 {
								scaled = 1
								clamped = true
							} else if scaled < -1 {
								scaled = -1
								clamped = true
							}
							cx := toX(pt.X)
							cy := midY - float32(scaled)*amp
							if pt.isIncluded() {
								p.StrokePath((&ui.Path{}).MoveTo(cx, midY).LineTo(cx, cy), 1.2, mid)
								p.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, deep, rad)
							} else {
								// Prism auditability: keep excluded points visible as hollow crossed circles.
								p.StrokePath((&ui.Path{}).MoveTo(cx, midY).LineTo(cx, cy), 1, tok.TextMuted.Alpha(0.55))
								p.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, tok.RecessedWell, rad)
								p.Border(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, tok.TextMuted, 1.2, rad)
								p.StrokePath((&ui.Path{}).MoveTo(cx-rad, cy-rad).LineTo(cx+rad, cy+rad), 1.1, tok.TextMuted)
								p.StrokePath((&ui.Path{}).MoveTo(cx+rad, cy-rad).LineTo(cx-rad, cy+rad), 1.1, tok.TextMuted)
								if clamped {
									// Edge tick marks an off-scale excluded outlier cleanly at ±maxRes.
									tickW := float32(tok.Spacing4)
									p.StrokePath((&ui.Path{}).MoveTo(cx-tickW, cy).LineTo(cx+tickW, cy), 1.4, tok.Danger)
								}
							}
						}
					})
				} else {
					ui.Text("非 OLS 模型未提供采样残差数据，此处不绘制线性近似残差").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				}
			})

			// Unknowns table
			if len(st.Unknowns) > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(float32(tok.Spacing4)*0.25), s.Background(tok.HairlineDivider))
				ui.Text("未知样本反算").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
				for _, u := range st.Unknowns {
					uu := u
					flag := standardUnknownFlag(uu, st.LLOQ, st.ULOQ)
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						lbl := uu.Label
						if lbl == "" {
							lbl = "未知样本"
						}
						ui.Text(lbl).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.MinWidth(float32(tok.Spacing48)*2), s.SingleLine(true))
						ui.Text(fmt.Sprintf("信号 %s", formatFloatCleanZero(uu.Signal))).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true))
						if uu.Conc != nil {
							ct := formatFloatCleanZero(*uu.Conc)
							if st.Unit != "" {
								ct += " " + st.Unit
							}
							ui.Text(ct).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true))
						} else {
							ui.Text("—").Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.TextMuted))
						}
						ui.Spacer()
						if accepted && st.ULOQ > st.LLOQ && uu.Conc != nil {
							geo.RangeGauge(
								tok,
								float32(*uu.Conc),
								float32(st.LLOQ),
								float32(st.ULOQ),
								geo.WithOutOfRangeState(standardUnknownGeoFlag(flag)),
								geo.WithRangeWidth(float32(tok.Spacing48)*2),
								geo.WithRangeHeight(float32(tok.Spacing16)),
								geo.WithRangeLabel(lbl+" 定量区间"),
							)
						}
						switch flag {
						case "<LLOQ":
							wave1StatusBadge(tok, "<LLOQ", "warning")
						case ">ULOQ":
							wave1StatusBadge(tok, ">ULOQ", "danger")
						case "超出量程":
							wave1StatusBadge(tok, "超出量程", "danger")
						case "":
							wave1StatusBadge(tok, "量程内", "success")
						default:
							wave1StatusBadge(tok, flag, "warning")
						}
					})
					if flag == "<LLOQ" {
						ui.Text("<LLOQ · 低于定量下限，外推不可信").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
					}
					if flag == ">ULOQ" {
						ui.Text(">ULOQ · 高于定量上限，外推不可信").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
					}
				}
			}
			_ = strings.TrimSpace
		})
	})
}

func toggleStdPoint(st *StandardCurveBlockState, idx int) {
	if st == nil || idx < 0 || idx >= len(st.Points) || st.ReadOnly {
		return
	}
	pt := &st.Points[idx]
	if pt.isIncluded() {
		pt.Included = false
		pt.Excluded = true
	} else {
		pt.Included = true
		pt.Excluded = false
	}
	if st.OnTogglePoint != nil {
		st.OnTogglePoint(idx)
	}
	if st.OnChange != nil {
		st.OnChange()
	}
	bumpRev(st.Rev)
}

func renderStandardCurveCompact(tok tokens.Tokens, st *StandardCurveBlockState, mobile bool) ui.Element {
	headerFn := func() compactZoomHeader {
		title := st.Title
		if title == "" {
			title = "标准曲线"
		}
		badgeLbl, badgeTone := "待绑定数据", "draft"
		if len(st.Points) > 0 {
			if st.Converged {
				badgeLbl, badgeTone = "已收敛", "success"
			} else {
				badgeLbl, badgeTone = "未收敛", "danger"
			}
		}
		sub := strings.ToUpper(st.Model)
		if st.Metric != "" {
			sub = st.Metric + " · " + sub
		}
		if st.EquationText != "" {
			sub += " · " + st.EquationText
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
		"w2-std-compact",
		st.Rev,
		headerFn,
		st.Expanded,
		st.ReadOnly,
		func() bool { return st.DebugMode },
		func() {
			wave1Show(st.Rev, func() {
				if len(st.Points) == 0 {
					ui.Text("尚未录入标准点或绑定 Run 读数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					return
				}
				if !st.Converged {
					msg := "模型未收敛"
					if st.ConvergenceErr != "" {
						msg += " · " + st.ConvergenceErr
					}
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DangerBg), s.BorderWidth(0)).Children(func() {
						ui.Text(msg).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.DangerText))
					})
				}
				accepted := (st.HasAcceptedRange != nil && *st.HasAcceptedRange) || (st.HasAcceptedRange == nil && (st.LLOQ > 0 || st.ULOQ > 0))
				rangeStr := "无合格范围"
				if accepted {
					rangeStr = fmt.Sprintf("%s–%s", formatFloatCleanZero(st.LLOQ), formatFloatCleanZero(st.ULOQ))
					if st.Unit != "" {
						rangeStr += " " + st.Unit
					}
				}
				items := []compactMetricItem{
					{Label: "R²", Value: fmt.Sprintf("%.4f", st.R2), Emphasize: st.Converged},
					{Label: "RMSE", Value: formatFloatCleanZero(st.RMSE), Emphasize: false},
					{Label: "定量区间", Value: rangeStr, Emphasize: false},
				}
				if len(st.Unknowns) > 0 {
					items = append(items, compactMetricItem{Label: "未知样本", Value: fmt.Sprintf("%d 项", len(st.Unknowns)), Emphasize: false})
				}
				renderCompactMetricItems(tok, mobile, items...)
				// Proportional quantitative dynamic-range bar (LLOQ..ULOQ span)
				minX, maxX := st.CalibrationMin, st.CalibrationMax
				if maxX <= minX {
					for _, p := range st.Points {
						if p.X > maxX {
							maxX = p.X
						}
						if minX == 0 || p.X < minX {
							minX = p.X
						}
					}
				}
				if maxX > minX && accepted {
					loFrac := (st.LLOQ - minX) / (maxX - minX)
					hiFrac := (st.ULOQ - minX) / (maxX - minX)
					if loFrac < 0 {
						loFrac = 0
					}
					if hiFrac > 1 {
						hiFrac = 1
					}
					renderCompactProportionalBar(tok, float32(tok.Spacing8)*0.75,
						compactBarSegment{Frac: loFrac, Color: tok.BorderSubtle},
						compactBarSegment{Frac: hiFrac - loFrac, Color: tok.Accent},
					)
				} else {
					renderCompactProportionalBar(tok, float32(tok.Spacing8)*0.75, compactBarSegment{Frac: 0})
				}
				if len(st.Unknowns) > 0 {
					limit := len(st.Unknowns)
					if limit > 3 {
						limit = 3
					}
					for _, u := range st.Unknowns[:limit] {
						uu := u
						flag := standardUnknownFlag(uu, st.LLOQ, st.ULOQ)
						valStr := "—"
						if uu.Conc != nil {
							valStr = formatFloatCleanZero(*uu.Conc)
							if st.Unit != "" {
								valStr += " " + st.Unit
							}
						}
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(firstNonEmpty(uu.Label, "未知样本")).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.Text))
							ui.Text(valStr).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
							ui.Spacer()
							if accepted && st.ULOQ > st.LLOQ && uu.Conc != nil {
								gw := float32(tok.Spacing48) * 1.5
								if mobile {
									gw = float32(tok.Spacing48)
								}
								geo.RangeGauge(
									tok,
									float32(*uu.Conc),
									float32(st.LLOQ),
									float32(st.ULOQ),
									geo.WithOutOfRangeState(standardUnknownGeoFlag(flag)),
									geo.WithRangeWidth(gw),
									geo.WithRangeHeight(float32(tok.Spacing16)),
									geo.WithRangeLabel(firstNonEmpty(uu.Label, "未知样本")+" 定量区间"),
								)
							}
							if flag == "" {
								wave1StatusBadge(tok, "量程内", "success")
							} else if flag == "<LLOQ" {
								wave1StatusBadge(tok, "<LLOQ", "warning")
							} else {
								wave1StatusBadge(tok, flag, "danger")
							}
						})
					}
				}
			})
		},
		func() {
			wave1Show(st.Rev, func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					wave1FieldPair(tok, "拟合模型", func() {
						wave1SegmentedSwitcher(tok, "w2-std-compact:model", "w2-std-compact-model-pill", st.Model, []wave1SegmentOption{
							{Key: "ols", Label: "OLS"},
							{Key: "wls_1_x", Label: "1/x"},
							{Key: "wls_1_x2", Label: "1/x²"},
							{Key: "4pl", Label: "4PL"},
						}, func(next string) {
							st.Model = next
							if st.OnModelChange != nil {
								st.OnModelChange(next)
							}
							bumpRev(st.Rev)
						})
					})
				})
				if len(st.Points) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						for i, pt := range st.Points {
							idx := i
							p := pt
							lbl := p.Label
							if lbl == "" {
								lbl = formatFloatCleanZero(p.X)
							}
							wave1PillKey(tok, fmt.Sprintf("w2-std-compact:pt:%d", idx), lbl, p.isIncluded(), func() {
								toggleStdPoint(st, idx)
							})
						}
					})
				}
			})
			_ = mobile
		},
		st.CompactFooter,
	)
}
