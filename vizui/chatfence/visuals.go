package chatfence

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// RenderDiffBlock renders a unified semantic diff using MyGo's native editor.DiffView
// (dual-column line numbers, pale red/green bands, character-level highlight).
// Shared identically between chat ```diff fences and inline pending edit previews
// so there is one unified diff aesthetic across the entire application.
func RenderDiffBlock(tok tokens.Tokens, diff string) {
	raw := strings.TrimRight(diff, "\r\n")
	if strings.TrimSpace(raw) == "" {
		return
	}

	var ds *editor.DiffState
	if files, err := editor.ParsePatch(raw); err == nil && len(files) > 0 && len(files[0].Hunks) > 0 {
		ds = &editor.DiffState{
			Layout:       editor.DiffUnified,
			Indicators:   editor.DiffClassic,
			FitContent:   true,
			Wrap:         true,
			NoScrollbars: true,
			NoCaretFind:  true,
			Font:         editor.Font{Size: float32(tok.TextMeta)},
		}
		ds.SetPatch(files[0])
	} else if oldText, newText, ok := extractDiffOldNew(raw); ok {
		ds = &editor.DiffState{
			Old:             editor.NewBuffer(oldText),
			New:             editor.NewBuffer(newText),
			Layout:          editor.DiffUnified,
			Indicators:      editor.DiffClassic,
			FitContent:      true,
			Wrap:            true,
			NoScrollbars:    true,
			NoCaretFind:     true,
			ExpandUnchanged: true,
			Font:            editor.Font{Size: float32(tok.TextMeta)},
		}
	}

	if ds != nil {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Background(tok.CodeBg),
			s.Radius(float32(tok.ControlRadius)),
			s.BorderWidth(1),
			s.BorderColor(tok.Line1),
			s.Overflow(s.Clip),
		).Children(func() {
			editor.DiffView(ds).Style(s.Width(s.Fill))
		})
		return
	}

	// Graceful fallback for non-standard patch lines with soft tinted bands.
	lines := strings.Split(raw, "\n")
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(tok.CodeBg),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.Line1),
		s.Padding(float32(tok.Spacing8), 0),
		s.Gap(1),
		s.Overflow(s.Clip),
	).Children(func() {
		for i, ln := range lines {
			if i >= 120 {
				ui.Box().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing12))).Children(func() {
					ui.Text(fmt.Sprintf("… 另有 %d 行，可切换源码查看", len(lines)-i)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					)
				})
				break
			}
			bg := s.Transparent
			clr := tok.Text
			switch {
			case strings.HasPrefix(ln, "+") && !strings.HasPrefix(ln, "+++"):
				bg = tok.SuccessBg
				clr = tok.SuccessText
			case strings.HasPrefix(ln, "-") && !strings.HasPrefix(ln, "---"):
				bg = tok.DangerBg
				clr = tok.DangerText
			case strings.HasPrefix(ln, "@@") || strings.HasPrefix(ln, "---") || strings.HasPrefix(ln, "+++"):
				bg = tok.Fill1.Alpha(0.55)
				clr = tok.TextMuted
			}
			ui.Box().Style(
				s.Width(s.Fill),
				s.Background(bg),
				s.Padding(tok.Space(0.5), float32(tok.Spacing12)),
			).Children(func() {
				ui.Text(ln).Selectable().Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(clr),
				)
			})
		}
	})
}

func extractDiffOldNew(diff string) (oldText, newText string, ok bool) {
	lines := strings.Split(strings.TrimRight(diff, "\r\n"), "\n")
	var oldLines, newLines []string
	hasChange := false
	for _, ln := range lines {
		switch {
		case strings.HasPrefix(ln, "diff --git "),
			strings.HasPrefix(ln, "index "),
			strings.HasPrefix(ln, "--- "),
			strings.HasPrefix(ln, "+++ "),
			strings.HasPrefix(ln, "@@"),
			strings.HasPrefix(ln, `\ No newline`):
			continue
		case strings.HasPrefix(ln, "-"):
			oldLines = append(oldLines, ln[1:])
			hasChange = true
		case strings.HasPrefix(ln, "+"):
			newLines = append(newLines, ln[1:])
			hasChange = true
		case strings.HasPrefix(ln, " "):
			oldLines = append(oldLines, ln[1:])
			newLines = append(newLines, ln[1:])
		default:
			oldLines = append(oldLines, ln)
			newLines = append(newLines, ln)
		}
	}
	if !hasChange {
		return "", "", false
	}
	return strings.Join(oldLines, "\n"), strings.Join(newLines, "\n"), true
}

// renderAsterLabVisualBody dispatches known scientific block kinds to compact,
// geometric Obsidian-calm visualizations (plate grid, proportional ratio bar,
// serial dilution ladder, timeline/calendar, editorial datasheet, vivarium
// cohort, segmented timer, KRT table) before falling back to a refined KPI grid.
func renderAsterLabVisualBody(tok tokens.Tokens, parsed ParsedAsterLabFence, cfg Config) {
	kind := strings.ToLower(strings.TrimSpace(parsed.Kind))
	switch kind {
	case "plate", "plate_map", "plate_layout":
		if renderPlatePreview(tok, parsed) {
			return
		}
	case "mastermix", "ratio_prep", "ratio_dilution", "solution_prep":
		if renderRatioPreview(tok, parsed) {
			return
		}
	case "mass_volume", "solid_prep", "wv_prep", "weigh_prep":
		if renderMassVolumePreview(tok, parsed) {
			return
		}
	case "serial_dilution":
		if renderSerialDilutionPreview(tok, parsed) {
			return
		}
	case "schedule_calendar", "timeline", "schedule":
		if renderTimelineCard(tok, parsed, cfg) {
			return
		}
	case "calendar_agenda", "calendar":
		if renderCalendarAgendaCard(tok, parsed, cfg) {
			return
		}
	case "datasheet", "antibody", "reagent_card":
		if renderDatasheetCard(tok, parsed, cfg) {
			return
		}
	case "protocol_brief", "design_note":
		if renderProtocolBriefCard(tok, parsed, cfg) {
			return
		}
	case "vivarium", "animal_cohort", "vivarium_select":
		if renderVivariumCohortCard(tok, parsed, cfg) {
			return
		}
	case "timer_plan":
		if renderTimerPlanCard(tok, parsed, cfg) {
			return
		}
	case "krt_table":
		if renderKRTTableCard(tok, parsed, cfg) {
			return
		}
	}
	renderStructuredKVGrid(tok, parsed)
}

func renderPlatePreview(tok tokens.Tokens, parsed ParsedAsterLabFence) bool {
	format := intField(parsed.Data, "format", 96)
	rows, cols := plateDimensions(format)
	if rows == 0 || cols == 0 {
		return false
	}
	mode := strings.ToLower(strField(parsed.Data, "mode"))
	hasMoat := strings.Contains(mode, "edge_pbs") || strings.Contains(mode, "moat")
	replicates := intField(parsed.Data, "replicates", 3)
	if replicates < 1 {
		replicates = 1
	}
	overage := floatField(parsed.Data, "overage_pct", floatField(parsed.Data, "overage", 0))

	activeWells := rows * cols
	moatWells := 0
	if hasMoat && rows > 2 && cols > 2 {
		activeWells = (rows - 2) * (cols - 2)
		moatWells = rows*cols - activeWells
	}

	// Calm monochrome-editorial well palette (respects 90/10 monochrome iron law).
	groupColors := []s.Color{
		tok.Text.Alpha(0.82),
		tok.InfoText.Alpha(0.78),
		tok.TextMuted.Alpha(0.68),
		tok.SuccessText.Alpha(0.70),
		tok.Text.Alpha(0.45),
	}

	wellSize := float32(14)
	if cols <= 6 {
		wellSize = 20
	} else if cols <= 8 {
		wellSize = 17
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		// Compact KPI bar above the miniature plate.
		renderFenceKPIStrip(tok, [][2]string{
			{"孔板规格", fmt.Sprintf("%d 孔 (%d×%d)", rows*cols, rows, cols)},
			{"有效孔位", fmt.Sprintf("%d 孔", activeWells)},
			{"重复数", fmt.Sprintf("n = %d", replicates)},
			{"余量", formatPctOrDash(overage)},
		})

		// Miniature geometric well-plate map.
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Fill1.Alpha(0.45)),
			s.BorderWidth(1),
			s.BorderColor(tok.Line1),
			s.Gap(4),
			s.Align(s.Center),
		).Children(func() {
			// Column header numbers (1..cols).
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Box().Style(s.Width(16))
				for c := 1; c <= cols; c++ {
					ui.Box().Style(s.Width(wellSize), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(strconv.Itoa(c)).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontFeatures("tnum"),
							s.TextColor(tok.TextPlaceholder),
							s.SingleLine(true),
						)
					})
				}
			})

			// Well rows A..H.
			for r := 0; r < rows; r++ {
				rowLetter := string(rune('A' + r))
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Box().Style(s.Width(16), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(rowLetter).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Medium),
							s.TextColor(tok.TextPlaceholder),
							s.SingleLine(true),
						)
					})
					for c := 0; c < cols; c++ {
						isEdge := r == 0 || r == rows-1 || c == 0 || c == cols-1
						if hasMoat && isEdge {
							// Hollow muted PBS moat ring.
							ui.Box().Style(
								s.Width(wellSize),
								s.Height(wellSize),
								s.Radius(wellSize/2),
								s.Background(tok.Surface),
								s.BorderWidth(1),
								s.BorderColor(tok.Line2),
							)
						} else {
							innerCol := c
							if hasMoat {
								innerCol = c - 1
							}
							grpIdx := (innerCol / maxInt(1, 2)) % len(groupColors)
							fill := groupColors[grpIdx]
							ui.Box().Style(
								s.Width(wellSize),
								s.Height(wellSize),
								s.Radius(wellSize/2),
								s.Background(fill),
							)
						}
					}
				})
			}

			// Quiet geometric legend row.
			ui.Row().Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Padding(float32(tok.Spacing4), 0, 0, 0),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing12)), s.Wrap(true)).Children(func() {
					renderWellLegendDot(tok, tok.Text.Alpha(0.82), false, fmt.Sprintf("实验孔位（%d 孔）", activeWells))
					if hasMoat && moatWells > 0 {
						renderWellLegendDot(tok, tok.Surface, true, fmt.Sprintf("外圈 PBS 护城河孔（%d 孔）", moatWells))
					}
				})
				if parsed.ModuleCount > 1 {
					ui.Text(fmt.Sprintf("共 %d 个关联实验块", parsed.ModuleCount)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					)
				}
			})
		})
	})
	return true
}

func renderWellLegendDot(tok tokens.Tokens, fill s.Color, hollow bool, label string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
		dot := ui.Box().Style(
			s.Width(8),
			s.Height(8),
			s.Radius(float32(tok.PillRadius)),
			s.Background(fill),
		)
		if hollow {
			dot.Style(s.BorderWidth(1), s.BorderColor(tok.Line2))
		}
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.TextMuted),
			s.SingleLine(true),
		)
	})
}

func renderRatioPreview(tok tokens.Tokens, parsed ParsedAsterLabFence) bool {
	denom := floatField(parsed.Data, "ratio_denom", 0)
	vol := floatField(parsed.Data, "volume_per_target_ul", floatField(parsed.Data, "volume_per_well_ul", 0))
	count := intField(parsed.Data, "target_count", intField(parsed.Data, "wells", 0))
	if denom < 1 || vol <= 0 || count <= 0 {
		return false
	}
	overage := floatField(parsed.Data, "overage_pct", 10)
	res := scimath.ComputeRatioDilution(scimath.RatioDilutionInput{
		Mode:              "simple_dilution",
		RatioDenom:        denom,
		VolumePerTargetUL: vol,
		TargetCount:       count,
		OveragePct:        overage,
	})
	if !res.Valid || res.TotalVolumeUL <= 0 {
		return false
	}
	stockName := firstNonEmptyStr(strField(parsed.Data, "stock_name"), "母液")
	diluentName := firstNonEmptyStr(strField(parsed.Data, "diluent_name"), "稀释液")

	stockFrac := float32(res.StockVolumeUL / res.TotalVolumeUL)
	dilFrac := float32(res.DiluentVolumeUL / res.TotalVolumeUL)
	opts := []geo.RatioOption{
		geo.WithRatioHeight(float32(tok.Spacing8)),
		geo.WithRatioLabel(fmt.Sprintf("%s 与 %s 配比", stockName, diluentName)),
	}
	if overage > 0 {
		opts = append(opts, geo.WithOverfill(float32(overage/100.0)))
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text(fmt.Sprintf("1:%s · %d 孔 · %s µL/孔 · %s%% 余量",
			trimFloat(denom), count, trimFloat(vol), trimFloat(overage))).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.TextColor(tok.TextMuted),
		)
		geo.RatioBar(tok, []geo.RatioSegment{
			{Fraction: stockFrac, Color: tok.InfoText, Label: stockName},
			{Fraction: dilFrac, Color: tok.TextMuted.Alpha(0.25), Label: diluentName},
		}, opts...)
		renderFenceKPIStrip(tok, [][2]string{
			{stockName, formatSmartVol(res.StockVolumeUL)},
			{diluentName, formatSmartVol(res.DiluentVolumeUL)},
			{"工作液总量", formatSmartVol(res.TotalVolumeUL)},
		})
	})
	return true
}

// massVolumeSpec holds normalized physical parameters for solid-in-liquid (w/v)
// solution preparation, strictly distinct from liquid 1:N v/v ratio dilution.
type massVolumeSpec struct {
	Solute        string
	Solvent       string
	TargetPct     float64
	TargetConc    float64
	TargetUnit    string
	TargetDisplay string
	FinalVol      float64
	VolumeUnit    string
	FinalVolML    float64
	MassNeeded    float64
	MassUnit      string
	MassG         float64
	EffectivePct  float64
	OveragePct    float64
	Storage       string
	Notes         string
}

func parseMassVolumeSpec(data map[string]any) (massVolumeSpec, bool) {
	if len(data) == 0 {
		return massVolumeSpec{}, false
	}

	spec := massVolumeSpec{
		Solute: sanitizeDisplayText(firstNonEmptyStr(
			strField(data, "solute"),
			strField(data, "solute_name"),
			strField(data, "reagent"),
			strField(data, "powder"),
		)),
		Solvent: sanitizeDisplayText(firstNonEmptyStr(
			strField(data, "solvent"),
			strField(data, "solvent_name"),
			strField(data, "diluent"),
			strField(data, "diluent_name"),
			strField(data, "buffer"),
		)),
		OveragePct: floatField(data, "overage_pct", floatField(data, "overage", 0)),
		Storage: sanitizeDisplayText(firstNonEmptyStr(
			strField(data, "storage"),
			strField(data, "storage_temp"),
			strField(data, "store"),
		)),
		Notes: sanitizeDisplayText(strings.Join(
			strSliceField(data, "notes", "note", "instructions"),
			"；",
		)),
	}
	if spec.Solute == "" {
		spec.Solute = "溶质"
	}
	if spec.Solvent == "" {
		spec.Solvent = "溶剂"
	}

	// 1. Parse final volume + unit (normalized to mL for exact w/v math).
	volVal, volUnit, hasVol := parseQtyWithUnit(
		data,
		[]string{"final_volume", "total_volume", "volume"},
		[]string{"volume_unit", "vol_unit"},
		"mL",
	)
	if !hasVol {
		if v := floatField(data, "final_volume_ml", floatField(data, "volume_ml", 0)); v > 0 {
			volVal, volUnit, hasVol = v, "mL", true
		} else if v := floatField(data, "final_volume_ul", floatField(data, "volume_ul", 0)); v > 0 {
			volVal, volUnit, hasVol = v, "µL", true
		}
	}
	if !hasVol || volVal <= 0 {
		return massVolumeSpec{}, false
	}
	volUnit = canonicalVolumeUnit(volUnit)
	volML, okVol := volumeToML(volVal, volUnit)
	if !okVol || volML <= 0 {
		return massVolumeSpec{}, false
	}
	spec.FinalVol = roundClean(volVal)
	spec.VolumeUnit = volUnit
	spec.FinalVolML = volML

	// 2. Parse target concentration: either w/v % (`target_pct`) or mass/vol (`target_conc` + `target_unit`).
	if pctVal, _, okPct := parseQtyWithUnit(
		data,
		[]string{"target_pct", "percent_wv", "wv_pct", "target_wv_pct"},
		nil,
		"%",
	); okPct && pctVal > 0 {
		spec.TargetPct = roundClean(pctVal)
	}
	if concVal, concUnit, okConc := parseQtyWithUnit(
		data,
		[]string{"target_conc", "concentration", "conc"},
		[]string{"target_unit", "conc_unit", "unit"},
		"mg/mL",
	); okConc && concVal > 0 {
		if isPercentWVUnit(concUnit) {
			if spec.TargetPct == 0 {
				spec.TargetPct = roundClean(concVal)
			}
		} else {
			spec.TargetConc = roundClean(concVal)
			spec.TargetUnit = strings.TrimSpace(concUnit)
		}
	}

	// 3. Parse explicit mass_needed or auto-compute from target_pct / target_conc & final_volume_mL.
	explicitMassUnit := firstNonEmptyStr(strField(data, "mass_unit"), strField(data, "weight_unit"))
	massVal, massUnit, hasMass := parseQtyWithUnit(
		data,
		[]string{"mass_needed", "mass", "weight"},
		[]string{"mass_unit", "weight_unit"},
		"g",
	)
	if !hasMass {
		if v := floatField(data, "mass_g", 0); v > 0 {
			massVal, massUnit, hasMass = v, "g", true
		} else if v := floatField(data, "mass_mg", 0); v > 0 {
			massVal, massUnit, hasMass = v, "mg", true
		} else if v := floatField(data, "mass_ug", 0); v > 0 {
			massVal, massUnit, hasMass = v, "µg", true
		}
	}

	if hasMass && massVal > 0 {
		massUnit = canonicalMassUnit(massUnit)
		massG, okMass := massToGrams(massVal, massUnit)
		if !okMass || massG <= 0 {
			return massVolumeSpec{}, false
		}
		spec.MassNeeded = roundClean(massVal)
		spec.MassUnit = massUnit
		spec.MassG = massG
	} else {
		var computedG float64
		if spec.TargetPct > 0 {
			res := scimath.ComputeMolarity(scimath.MolarityInput{
				Mode:      "percent_wv",
				PercentWV: spec.TargetPct,
				VolumeML:  spec.FinalVolML,
			})
			if res.Valid && res.MassG > 0 {
				computedG = res.MassG
			}
		} else if spec.TargetConc > 0 {
			if gPerML, ok := massConcToGPerML(spec.TargetConc, spec.TargetUnit); ok && gPerML > 0 {
				computedG = gPerML * spec.FinalVolML
			}
		}
		if computedG <= 0 {
			return massVolumeSpec{}, false
		}
		spec.MassG = computedG
		if explicitMassUnit != "" {
			u := canonicalMassUnit(explicitMassUnit)
			if scaled, ok := gramsToMassUnit(computedG, u); ok {
				spec.MassNeeded = roundClean(scaled)
				spec.MassUnit = u
			}
		}
		if spec.MassUnit == "" {
			spec.MassNeeded, spec.MassUnit = smartMassFromGrams(computedG)
		}
	}

	// 4. Derive effective w/v % and human-readable target concentration label.
	if spec.TargetPct > 0 {
		spec.EffectivePct = spec.TargetPct
		spec.TargetDisplay = fmt.Sprintf("%s%% w/v", trimFloat(spec.TargetPct))
	} else if spec.TargetConc > 0 {
		spec.EffectivePct = roundClean((spec.MassG / spec.FinalVolML) * 100.0)
		spec.TargetDisplay = fmt.Sprintf("%s %s", trimFloat(spec.TargetConc), spec.TargetUnit)
	} else {
		spec.EffectivePct = roundClean((spec.MassG / spec.FinalVolML) * 100.0)
		spec.TargetDisplay = fmt.Sprintf("%s%% w/v", trimFloat(spec.EffectivePct))
	}

	return spec, true
}

func renderMassVolumePreview(tok tokens.Tokens, parsed ParsedAsterLabFence) bool {
	spec, ok := parseMassVolumeSpec(parsed.Data)
	if !ok {
		return false
	}

	massDisplay := fmt.Sprintf("%s %s", trimFloat(spec.MassNeeded), spec.MassUnit)
	volDisplay := fmt.Sprintf("%s %s", trimFloat(spec.FinalVol), spec.VolumeUnit)

	// Compose concise scientific subtitle (never liquid 1:N v/v ratio!).
	subParts := make([]string, 0, 4)
	if spec.TargetPct > 0 {
		mgPerML := roundClean(spec.TargetPct * 10.0)
		subParts = append(subParts, fmt.Sprintf("%s%% w/v（%s mg/mL）", trimFloat(spec.TargetPct), trimFloat(mgPerML)))
	} else if spec.TargetDisplay != "" {
		subParts = append(subParts, spec.TargetDisplay)
	}
	subParts = append(subParts, "溶剂 "+spec.Solvent)
	if spec.OveragePct > 0 {
		subParts = append(subParts, fmt.Sprintf("含 %s%% 余量", trimFloat(spec.OveragePct)))
	}

	// Geometric solute vs solvent proportion bar (clamped for visual legibility).
	soluteFrac := clampFrac(spec.EffectivePct / 100.0)
	if soluteFrac > 0 && soluteFrac < 0.03 {
		soluteFrac = 0.03
	}
	if soluteFrac > 0.95 {
		soluteFrac = 0.95
	}
	solventFrac := float32(1.0) - soluteFrac
	barOpts := []geo.RatioOption{
		geo.WithRatioHeight(float32(tok.Spacing8)),
		geo.WithRatioLabel(fmt.Sprintf("称重定容 · %s 溶于 %s", spec.Solute, spec.Solvent)),
	}
	if spec.OveragePct > 0 {
		barOpts = append(barOpts, geo.WithOverfill(float32(spec.OveragePct/100.0)))
	}

	soluteLabel := "称取溶质"
	if spec.Solute != "" && spec.Solute != "溶质" {
		soluteLabel = "称取溶质 · " + spec.Solute
	}
	solventLabel := "溶剂定容至"
	if spec.Solvent != "" && spec.Solvent != "溶剂" {
		solventLabel = "溶剂定容至 · " + spec.Solvent
	}
	kpis := [][2]string{
		{soluteLabel, massDisplay},
		{solventLabel, volDisplay},
		{"目标浓度", spec.TargetDisplay},
	}
	if spec.OveragePct > 0 {
		kpis = append(kpis, [2]string{"余量", formatPctOrDash(spec.OveragePct)})
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text(strings.Join(subParts, " · ")).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontFeatures("tnum"),
			s.TextColor(tok.TextMuted),
		)
		geo.RatioBar(tok, []geo.RatioSegment{
			{Fraction: soluteFrac, Color: tok.InfoText, Label: spec.Solute},
			{Fraction: solventFrac, Color: tok.TextMuted.Alpha(0.25), Label: spec.Solvent},
		}, barOpts...)
		renderFenceKPIStrip(tok, kpis)
		if spec.Storage != "" || spec.Notes != "" {
			footParts := make([]string, 0, 2)
			if spec.Storage != "" {
				footParts = append(footParts, "储存："+spec.Storage)
			}
			if spec.Notes != "" {
				footParts = append(footParts, spec.Notes)
			}
			ui.Text(strings.Join(footParts, " · ")).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
			)
		}
	})
	return true
}

func parseQtyWithUnit(m map[string]any, valKeys []string, unitKeys []string, defaultUnit string) (float64, string, bool) {
	if m == nil {
		return 0, "", false
	}
	fallbackUnit := ""
	for _, uk := range unitKeys {
		if u := strField(m, uk); u != "" {
			fallbackUnit = u
			break
		}
	}
	if fallbackUnit == "" {
		fallbackUnit = defaultUnit
	}
	for _, k := range valKeys {
		raw, ok := m[k]
		if !ok || raw == nil {
			continue
		}
		switch x := raw.(type) {
		case float64:
			return x, fallbackUnit, true
		case int:
			return float64(x), fallbackUnit, true
		case int64:
			return float64(x), fallbackUnit, true
		case map[string]any:
			v := floatField(x, "value", math.NaN())
			if !math.IsNaN(v) {
				u := firstNonEmptyStr(strField(x, "unit"), fallbackUnit)
				return v, u, true
			}
		case string:
			v, u, parsed := splitLeadingNumberAndUnit(x)
			if parsed {
				if u == "" {
					u = fallbackUnit
				}
				return v, u, true
			}
		}
	}
	return 0, "", false
}

func splitLeadingNumberAndUnit(raw string) (float64, string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, "", false
	}
	i := 0
	for i < len(s) {
		ch := s[i]
		if (ch >= '0' && ch <= '9') || ch == '.' || ch == '+' || ch == '-' || ch == 'e' || ch == 'E' {
			i++
			continue
		}
		break
	}
	if i == 0 {
		return 0, "", false
	}
	numStr := s[:i]
	v, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, "", false
	}
	return v, strings.TrimSpace(s[i:]), true
}

func canonicalVolumeUnit(u string) string {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "l", "liter", "liters", "litre", "litres":
		return "L"
	case "ul", "µl", "μl", "microliter", "microliters":
		return "µL"
	default:
		return "mL"
	}
}

func volumeToML(v float64, unit string) (float64, bool) {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "l", "liter", "liters", "litre", "litres":
		return v * 1000.0, true
	case "ml", "milliliter", "milliliters", "":
		return v, true
	case "ul", "µl", "μl", "microliter", "microliters":
		return v / 1000.0, true
	default:
		return 0, false
	}
}

func canonicalMassUnit(u string) string {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "kg":
		return "kg"
	case "mg":
		return "mg"
	case "ug", "µg", "μg":
		return "µg"
	case "ng":
		return "ng"
	default:
		return "g"
	}
}

func massToGrams(v float64, unit string) (float64, bool) {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "kg":
		return v * 1000.0, true
	case "g", "":
		return v, true
	case "mg":
		return v / 1000.0, true
	case "ug", "µg", "μg":
		return v / 1e6, true
	case "ng":
		return v / 1e9, true
	default:
		return 0, false
	}
}

func gramsToMassUnit(g float64, unit string) (float64, bool) {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "kg":
		return g / 1000.0, true
	case "g", "":
		return g, true
	case "mg":
		return g * 1000.0, true
	case "ug", "µg", "μg":
		return g * 1e6, true
	case "ng":
		return g * 1e9, true
	default:
		return 0, false
	}
}

func smartMassFromGrams(g float64) (float64, string) {
	switch {
	case g >= 1000.0:
		return roundClean(g / 1000.0), "kg"
	case g >= 1.0:
		return roundClean(g), "g"
	case g >= 0.001:
		return roundClean(g * 1000.0), "mg"
	default:
		return roundClean(g * 1e6), "µg"
	}
}

func isPercentWVUnit(u string) bool {
	norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(u), " ", ""))
	return norm == "%" || norm == "%w/v" || norm == "w/v%" || norm == "w/v" || norm == "%(w/v)"
}

func massConcToGPerML(conc float64, unit string) (float64, bool) {
	norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(unit), " ", ""))
	switch norm {
	case "g/ml":
		return conc, true
	case "mg/ml", "g/l":
		return conc / 1000.0, true
	case "ug/ml", "µg/ml", "μg/ml", "mg/l":
		return conc / 1e6, true
	case "ng/ml", "ug/l", "µg/l", "μg/l":
		return conc / 1e9, true
	case "%", "%w/v", "w/v%", "w/v", "%(w/v)":
		return conc / 100.0, true
	default:
		return 0, false
	}
}

func roundClean(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func renderSerialDilutionPreview(tok tokens.Tokens, parsed ParsedAsterLabFence) bool {
	topConc := floatField(parsed.Data, "top_conc", 0)
	factor := floatField(parsed.Data, "dilution_factor", 0)
	steps := intField(parsed.Data, "steps", 0)
	vol := floatField(parsed.Data, "target_step_volume_ul", floatField(parsed.Data, "step_volume_ul", 100))
	if topConc <= 0 || factor <= 1 || steps < 2 || steps > 12 {
		return false
	}
	unit := firstNonEmptyStr(strField(parsed.Data, "conc_unit"), strField(parsed.Data, "unit"), "µg/mL")
	dead := floatField(parsed.Data, "dead_volume_ul", 0)
	res := scimath.ComputeSerialDilution(scimath.SerialDilutionInput{
		TopConc:            topConc,
		DilutionFactor:     factor,
		Steps:              steps,
		TargetStepVolumeUL: vol,
		DeadVolumeUL:       dead,
		Replicates:         maxInt(1, intField(parsed.Data, "replicates", 1)),
	})
	if !res.Valid || len(res.Steps) == 0 {
		return false
	}
	lowConc := res.Steps[len(res.Steps)-1].Concentration
	dilTotal := 0.0
	for _, stp := range res.Steps {
		dilTotal += stp.DiluentUL
	}
	segs := make([]geo.RatioSegment, 0, len(res.Steps))
	frac := float32(1) / float32(len(res.Steps))
	for i, stp := range res.Steps {
		alpha := float32(0.88)
		if len(res.Steps) > 1 {
			t := float32(i) / float32(len(res.Steps)-1)
			alpha = 0.88 - t*(0.88-0.22)
		}
		segs = append(segs, geo.RatioSegment{
			Fraction: frac,
			Color:    tok.InfoText.Alpha(alpha),
			Label:    stp.Label,
		})
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		renderFenceKPIStrip(tok, [][2]string{
			{"浓度跨度", fmt.Sprintf("%s → %s %s", trimFloat(topConc), trimFloat(lowConc), unit)},
			{"梯度", fmt.Sprintf("%d 级 × 1:%s", steps, trimFloat(factor))},
			{"总母液", formatSmartVol(res.Steps[0].TransferInUL)},
			{"总稀释液", formatSmartVol(dilTotal)},
		})
		geo.RatioBar(tok, segs, geo.WithRatioHeight(float32(tok.Spacing8)), geo.WithRatioLabel("梯度稀释阶梯"))
	})
	return true
}

func renderStructuredKVGrid(tok tokens.Tokens, parsed ParsedAsterLabFence) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		if len(parsed.SummaryRows) > 0 {
			renderFenceKPIStrip(tok, parsed.SummaryRows)
		}
		if parsed.ModuleCount > 1 {
			ui.Text(fmt.Sprintf("包含 %d 个关联实验块", parsed.ModuleCount)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
			)
		}
	})
}

func renderFenceKPIStrip(tok tokens.Tokens, items [][2]string) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Wrap(true),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Fill1.Alpha(0.55)),
		s.Gap(float32(tok.Spacing16)),
	).Children(func() {
		for i, kv := range items {
			emph := i == 0
			ui.Column().Style(s.Gap(2), s.MinWidth(72)).Children(func() {
				valStyle := []s.Attr{
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
					s.SingleLine(true),
				}
				if !emph {
					valStyle[1] = s.FontWeight(s.Medium)
				}
				ui.Text(kv[1]).Style(valStyle...)
				ui.Text(kv[0]).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
					s.SingleLine(true),
				)
			})
		}
	})
}

func fenceIconForKind(kind string) *ui.SVG {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "plate", "plate_map", "plate_layout":
		return lucide.Grid3x3()
	case "mastermix", "ratio_prep", "ratio_dilution", "solution_prep", "serial_dilution":
		return lucide.FlaskConical()
	case "mass_volume", "solid_prep", "wv_prep", "weigh_prep":
		return lucide.Scale()
	case "standard_curve", "dose_response":
		return lucide.TrendingUp()
	case "schedule_calendar", "schedule", "timeline":
		return lucide.CalendarDays()
	case "calendar_agenda", "calendar":
		return lucide.CalendarClock()
	case "datasheet", "antibody", "reagent_card":
		return lucide.FileText()
	case "protocol_brief", "design_note":
		return lucide.NotebookText()
	case "vivarium", "animal_cohort", "vivarium_select":
		return lucide.Rat()
	case "timer_plan", "timer":
		return lucide.Timer()
	case "krt_table", "data_table", "param_table", "group_table":
		return lucide.Table()
	default:
		return lucide.FlaskConical()
	}
}

func mediaKindIcon(kind string) *ui.SVG {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "image":
		return lucide.Image()
	case "svg":
		return lucide.Shapes()
	case "pdf":
		return lucide.FileText()
	case "html":
		return lucide.Globe()
	case "data":
		return lucide.Table()
	default:
		return lucide.Paperclip()
	}
}

func renderQuietHeaderBtn(tok tokens.Tokens, icon *ui.SVG, label string, active bool, onClick func()) {
	bg := s.Transparent
	txtColor := tok.TextMuted
	if active {
		bg = tok.Fill1
		txtColor = tok.Text
	}
	ui.ButtonBase().
		Label(label).
		Style(
			s.Direction(s.Horizontal),
			s.Align(s.Center),
			s.NoShrink(true),
			s.Gap(float32(tok.Spacing4)),
			s.Padding(float32(tok.Spacing4)*0.75, float32(tok.Spacing8)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(bg),
			s.BorderWidth(0),
			s.Hover(s.Background(tok.ElementHover)),
			s.Cursor(s.CursorPointer),
		).
		Children(func() {
			if icon != nil {
				components.IconBoxSized(icon, tok.IconSm, txtColor)
			}
			ui.Text(label).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Medium),
				s.TextColor(txtColor),
				s.SingleLine(true),
			)
		}).
		OnClick(onClick)
}

func plateDimensions(format int) (rows, cols int) {
	switch format {
	case 6:
		return 2, 3
	case 12:
		return 3, 4
	case 24:
		return 4, 6
	case 48:
		return 6, 8
	case 96:
		return 8, 12
	default:
		return 0, 0
	}
}

func intField(m map[string]any, key string, def int) int {
	if m == nil {
		return def
	}
	v, ok := m[key]
	if !ok {
		return def
	}
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(math.Round(x))
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil {
			return n
		}
	}
	return def
}

func floatField(m map[string]any, key string, def float64) float64 {
	if m == nil {
		return def
	}
	v, ok := m[key]
	if !ok {
		return def
	}
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return f
		}
	}
	return def
}

func strField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case interface{ Format(string) string }:
		return x.Format("2006-01-02")
	default:
		return ""
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func trimFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatPctOrDash(v float64) string {
	if v <= 0 {
		return "—"
	}
	return trimFloat(v) + "%"
}

func formatSmartVol(uL float64) string {
	if uL >= 1000 {
		return fmt.Sprintf("%.3f mL", uL/1000.0)
	}
	if uL >= 100 {
		return fmt.Sprintf("%.1f µL", uL)
	}
	return fmt.Sprintf("%.2f µL", uL)
}
