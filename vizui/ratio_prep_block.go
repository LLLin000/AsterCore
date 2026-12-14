package vizui

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RatioPrepBlockState holds SC-11 simple_dilution configuration live-evaluated via
// scimath.ComputeRatioDilution and optionally bound to an operation target scope.
type RatioPrepBlockState struct {
	ID           string
	Title        string
	StockLabel   string
	DiluentLabel string
	TotalLabel   string
	Input        scimath.RatioDilutionInput
	TargetRef    asterdoc.OperationTargetRef
	ResolveWells func() []asterdoc.PlateWellState
	OpContext    *asterdoc.PlateOperationContext
	ReadOnly     bool
	Rev          *ui.Signal[uint64]
	OnChange     func()
}

func NewRatioPrepBlockState(title, stockLabel, diluentLabel string, in scimath.RatioDilutionInput) *RatioPrepBlockState {
	if strings.TrimSpace(title) == "" {
		title = "工作液配制"
	}
	if strings.TrimSpace(stockLabel) == "" {
		stockLabel = "母液"
	}
	if strings.TrimSpace(diluentLabel) == "" {
		diluentLabel = "稀释液"
	}
	return &RatioPrepBlockState{
		Title:        title,
		StockLabel:   stockLabel,
		DiluentLabel: diluentLabel,
		TotalLabel:   "工作液",
		Input:        in,
		Rev:          ui.NewSignal(uint64(1)),
	}
}

// Evaluate resolves bound plate wells (if any) and runs scimath.ComputeRatioDilution.
func (st *RatioPrepBlockState) Evaluate() (scimath.RatioDilutionResult, int, string) {
	if st == nil {
		return scimath.RatioDilutionResult{}, 0, ""
	}
	in := st.Input
	if strings.TrimSpace(in.Mode) == "" {
		in.Mode = "simple_dilution"
	}
	var targetErr string
	if st.OpContext != nil && st.TargetRef.Scope != "" {
		ws, err := asterdoc.ResolveOperationTargetInContext(*st.OpContext, st.TargetRef)
		if err != nil {
			targetErr = err.Error()
		} else {
			in.TargetCount = len(ws)
		}
	} else if st.ResolveWells != nil && st.TargetRef.Scope != "" {
		ws, err := asterdoc.ResolveOperationTargetWells(st.ResolveWells(), st.TargetRef)
		if err != nil {
			targetErr = err.Error()
		} else {
			in.TargetCount = len(ws)
		}
	}
	if targetErr != "" {
		return scimath.RatioDilutionResult{Valid: false, ErrorMsg: targetErr}, in.TargetCount, targetErr
	}
	return scimath.ComputeRatioDilution(in), in.TargetCount, ""
}

// RenderRatioPrepContent renders the SC-11 RatioBar + fused math cleanly inside an existing card shell.
func RenderRatioPrepContent(tok tokens.Tokens, st *RatioPrepBlockState, mobile bool) {
	if st == nil {
		return
	}
	wave1Show(st.Rev, func() {
		renderRatioPrepInner(tok, st, mobile)
	})
}

// RenderRatioPrepBlock renders the SC-11 RatioBar + fused math equation. When
// dilution inputs are invalid, the proportional track and volume figures are hidden.
func RenderRatioPrepBlock(tok tokens.Tokens, st *RatioPrepBlockState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	return ui.Column().Key("sc11-ratio-root:" + st.ID).Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		RenderRatioPrepContent(tok, st, mobile)
	})
}

func renderRatioPrepInner(tok tokens.Tokens, st *RatioPrepBlockState, mobile bool) {
	res, targetCount, _ := st.Evaluate()
	title := strings.TrimSpace(st.Title)
	if title == "" {
		title = "工作液配制"
	}
	ratioText := fmt.Sprintf("1:%s", formatFloatClean(st.Input.RatioDenom))

	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
		wave1StatusBadge(tok, ratioText, "accent")
		ui.Spacer()
		if targetCount > 0 {
			ui.Text(fmt.Sprintf("%d 孔 · %s/孔 · %.0f%% 余量",
				targetCount,
				formatVolumeSmart(st.Input.VolumePerTargetUL),
				st.Input.OveragePct,
			)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
		}
	})

	// Strict scientific safety gate: never render a proportional RatioBar or valid-looking
	// output volumes when ComputeRatioDilution fails.
	if !res.Valid {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.DangerBg),
			s.BorderWidth(1),
			s.BorderColor(tok.Danger.Alpha(0.35)),
		).Children(func() {
			ui.Text("无效配液比例：" + res.ErrorMsg).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.DangerText),
			)
		})
		return
	}

	frac := 0.0
	if res.TotalVolumeUL > 0 {
		frac = res.StockVolumeUL / res.TotalVolumeUL
	}
	stockPct := frac * 100
	dilPct := 100 - stockPct
	mid, _, mist := editorialSteelColors(tok)

	// Proportional RatioBar track
	ui.Box().Style(s.Width(s.Fill), s.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, mist, 5)
		p.Border(r, tok.BorderSubtle, 1, 5)
		if frac > 0 {
			w := float32(frac) * r.W
			if w < 4 {
				w = 4
			}
			if w > r.W {
				w = r.W
			}
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, mid, 5)
		}
	})

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(fmt.Sprintf("%.2f%% %s", stockPct, st.StockLabel)).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.TextColor(mid),
		)
		ui.Spacer()
		ui.Text(fmt.Sprintf("%.2f%% %s", dilPct, st.DiluentLabel)).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.TextColor(tok.TextMuted),
		)
	})

	stockStr := formatVolumeSmart(res.StockVolumeUL)
	dilStr := formatVolumeSmart(res.DiluentVolumeUL)
	totStr := formatVolumeSmart(res.TotalVolumeUL)

	if mobile {
		// Vertical non-split mobile math (never leaves '=' dangling at end of row)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Canvas),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(stockStr).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(mid))
					ui.Text(st.StockLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
				ui.Text("+").Style(s.FontSize(float32(tok.TextSection)), s.TextColor(tok.TextMuted))
				ui.Column().Style(s.Grow(1), s.Align(s.End), s.Gap(2)).Children(func() {
					ui.Text(dilStr).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
					ui.Text(st.DiluentLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline)).Children(func() {
				ui.Text(st.TotalLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Spacer()
				ui.Text(totStr).Style(s.FontSize(float32(tok.TextPage)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text))
			})
		})
	} else {
		// Desktop horizontal fused equation: Stock + Diluent = Working solution
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing16))).Children(func() {
			term := func(val, label string, col s.Color) {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text(val).Style(s.FontSize(float32(tok.TextPage)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(col))
					ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
			}
			term(stockStr, st.StockLabel, mid)
			ui.Text("+").Style(s.FontSize(float32(tok.TextSection)), s.TextColor(tok.TextMuted))
			term(dilStr, st.DiluentLabel, tok.Text)
			ui.Text("=").Style(s.FontSize(float32(tok.TextSection)), s.TextColor(tok.TextMuted))
			term(totStr, st.TotalLabel, tok.Text)
		})
	}

	if res.MicroPipetteWarn {
		ui.Text(fmt.Sprintf("微量移液提醒：母液取用量 %s 较小，建议二次稀释或增大配置余量", stockStr)).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.WarningText),
		)
	}
}
