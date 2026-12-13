package asterdoc

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func textValue(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	value, _ := data[key].(string)
	return strings.TrimSpace(value)
}

func stringList(data map[string]any, key string) []string {
	if data == nil {
		return nil
	}
	items, _ := data[key].([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if value, ok := item.(string); ok {
			out = append(out, value)
		}
	}
	return out
}

func nonEmpty(values []string) []string {
	out := values[:0]
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			out = append(out, value)
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, s := range values {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func formatNumber(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }

func mapSlice(raw any) []map[string]any {
	items, _ := raw.([]any)
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func moduleDirectivePrefix(key string) string {
	return "# @" + strings.TrimSpace(key) + ":"
}

func isModuleDirectiveLine(ln string) bool {
	tr := strings.TrimSpace(ln)
	return strings.HasPrefix(tr, "# @") && strings.Contains(tr, ":")
}

func leadingModuleDirectives(body string) string {
	var b strings.Builder
	for _, ln := range strings.Split(body, "\n") {
		tr := strings.TrimSpace(ln)
		if isModuleDirectiveLine(tr) {
			b.WriteString(tr)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func stripModuleDirective(body, key string) string {
	pref := moduleDirectivePrefix(key)
	lines := strings.SplitAfter(body, "\n")
	var kept []string
	for _, ln := range lines {
		if strings.HasPrefix(strings.TrimSpace(ln), pref) {
			continue
		}
		kept = append(kept, ln)
	}
	return strings.Join(kept, "")
}

func plateFromData(data map[string]any) (Plate, error) {
	raw, err := yaml.Marshal(data)
	if err != nil {
		return Plate{}, err
	}
	var plate Plate
	if err := yaml.Unmarshal(raw, &plate); err != nil {
		return Plate{}, err
	}
	plate.Groups = normalizeGroups(plate.Groups)
	if plate.Format == 0 {
		plate.Format = 96
	}
	plate.Samples = normalizeSamples(plate.Samples)
	plate.Replicates = normalizeReplicates(plate.Replicates)
	plate.Roles = normalizeRoles(plate.Roles)
	plate.Factors = normalizeFactors(plate.Factors)
	plate.Layers = normalizeFactors(plate.Layers)
	plate.ExcludedWells = normalizeWellList(plate.ExcludedWells)
	if err := validatePlate(plate); err != nil {
		return Plate{}, err
	}
	return plate, nil
}

func rawAnySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func sanitizeIDFrag(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('-')
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "item"
	}
	return res
}

func PlateGroupLabelMap(doc *Document) map[string]string {
	out := map[string]string{}
	if doc == nil {
		return out
	}
	for _, g := range doc.GroupList() {
		if g.ID != "" && strings.TrimSpace(g.Name) != "" {
			out[g.ID] = strings.TrimSpace(g.Name)
		}
	}
	return out
}

func toUnicodeSuperscript(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '0':
			b.WriteRune('⁰')
		case '1':
			b.WriteRune('¹')
		case '2':
			b.WriteRune('²')
		case '3':
			b.WriteRune('³')
		case '4':
			b.WriteRune('⁴')
		case '5':
			b.WriteRune('⁵')
		case '6':
			b.WriteRune('⁶')
		case '7':
			b.WriteRune('⁷')
		case '8':
			b.WriteRune('⁸')
		case '9':
			b.WriteRune('⁹')
		case '+':
			b.WriteRune('⁺')
		case '-':
			b.WriteRune('⁻')
		case 'n':
			b.WriteRune('ⁿ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func formatSciParts(v float64) (mantissa string, exp int, isSci bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v == 0 {
		return formatNumber(v), 0, false
	}
	absV := math.Abs(v)
	if absV < 1000 && absV > 0.001 {
		return formatNumber(round4(v)), 0, false
	}
	exp = int(math.Floor(math.Log10(absV)))
	m := v / math.Pow(10, float64(exp))
	m = math.Round(m*100) / 100
	if math.Abs(m) >= 10 {
		m /= 10
		exp++
	}
	mantissa = strconv.FormatFloat(m, 'f', -1, 64)
	return mantissa, exp, true
}

func formatSciCompactText(v float64) string {
	m, exp, isSci := formatSciParts(v)
	if !isSci {
		return m
	}
	if m == "1" {
		return "10" + toUnicodeSuperscript(strconv.Itoa(exp))
	}
	return m + "×10" + toUnicodeSuperscript(strconv.Itoa(exp))
}

func stripLeadingStepNumber(title string) string {
	runes := []rune(strings.TrimSpace(title))
	i := 0
	for i < len(runes) && runes[i] >= '0' && runes[i] <= '9' {
		i++
	}
	if i > 0 && i <= 3 && i < len(runes) && (runes[i] == ' ' || runes[i] == '.' || runes[i] == '、') {
		rest := strings.TrimSpace(string(runes[i+1:]))
		if rest != "" {
			return rest
		}
	}
	return string(runes)
}

func findModuleByID(doc *Document, moduleID string) *Module {
	if doc == nil || moduleID == "" {
		return nil
	}
	for i := range doc.Modules {
		if doc.Modules[i].ID == moduleID {
			return &doc.Modules[i]
		}
	}
	return nil
}

// DefaultCalculatorPreset constructs a formula-centered LaTeX calculator preset.
func DefaultCalculatorPreset(doc *Document, stepID, preset string) map[string]any {
	id := nextUniqueBlockID(doc, stepID+"-calc")
	plateWellsRef := func() any {
		if doc != nil {
			if g := BuildSciGraph(doc); g != nil {
				if pl := g.PrimaryPlate(); pl != nil {
					if pl.BlankWells > 0 {
						return "@plate.sample_wells"
					}
					return "@plate.wells"
				}
			}
		}
		return 12
	}
	switch preset {
	case "mastermix":
		wellsVal := plateWellsRef()
		wellsLabel := "有效实验孔数"
		if wellsVal == "@plate.wells" {
			wellsLabel = "反应孔数"
		}
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "孔板预混液配制", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "N", "label": wellsLabel, "kind": "input", "value": wellsVal, "unit": "孔"},
				map[string]any{"key": "V_0", "label": "单孔加样体积", "kind": "input", "value": 200, "unit": "uL"},
				map[string]any{"key": "r", "label": "富余比例 (15% = 0.15)", "kind": "input", "value": 0.15, "unit": ""},
				map[string]any{"key": "V_tot", "label": "预混液总体积", "kind": "formula", "formula": `N \times V_{0} \times (1 + r)`, "unit": "uL"},
			},
		}
	case "ratio_dilution":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "比例稀释配制 (1:N)", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "N", "label": "稀释倍数 (1:N)", "kind": "input", "value": 1000, "unit": "倍"},
				map[string]any{"key": "V_2", "label": "配制终体积", "kind": "input", "value": 5000, "unit": "uL"},
				map[string]any{"key": "V_1", "label": "取母液体积", "kind": "formula", "formula": `\frac{V_{2}}{N}`, "unit": "uL"},
				map[string]any{"key": "V_dil", "label": "补加稀释液", "kind": "formula", "formula": `V_{2} - \frac{V_{2}}{N}`, "unit": "uL"},
			},
		}
	case "serial_dilution":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "连续倍比稀释", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "D", "label": "单级稀释倍数 (如 2 或 10)", "kind": "input", "value": 2, "unit": "倍"},
				map[string]any{"key": "V_step", "label": "每级终留存体积", "kind": "input", "value": 100, "unit": "uL"},
				map[string]any{"key": "k", "label": "目标梯度级数", "kind": "input", "value": 6, "unit": "级"},
				map[string]any{"key": "V_tr", "label": "逐级转移体积", "kind": "formula", "formula": `\frac{V_{step}}{D - 1}`, "unit": "uL"},
				map[string]any{"key": "V_dil", "label": "每管预加稀释液", "kind": "formula", "formula": `V_{step}`, "unit": "uL"},
			},
		}
	case "weighing_wv":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "% w/v 称量配液计算", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "C_w", "label": "目标质量体积浓度", "kind": "input", "value": 5, "unit": "% w/v"},
				map[string]any{"key": "V", "label": "配制终体积", "kind": "input", "value": 2, "unit": "mL"},
				map[string]any{"key": "m", "label": "需称取干粉质量", "kind": "formula", "formula": `C_{w} \times V \times 10`, "unit": "mg"},
			},
		}
	case "molar", "weighing":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "摩尔称量配液计算", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "C", "label": "目标摩尔浓度", "kind": "input", "value": 10, "unit": "mM"},
				map[string]any{"key": "V", "label": "配制终体积", "kind": "input", "value": 5, "unit": "mL"},
				map[string]any{"key": "MW", "label": "分子量", "kind": "input", "value": 543.5, "unit": "g/mol"},
				map[string]any{"key": "m", "label": "需称取溶质质量", "kind": "formula", "formula": `\frac{C \times V \times MW}{1000}`, "unit": "mg"},
			},
		}
	case "seeding":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "细胞接种稀释计算", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "rho", "label": "实测悬液密度", "kind": "input", "value": 500000, "unit": "cells/mL"},
				map[string]any{"key": "n_w", "label": "每孔目标细胞数", "kind": "input", "value": 50000, "unit": "cells"},
				map[string]any{"key": "N", "label": "接种总孔数 (含余量)", "kind": "input", "value": plateWellsRef(), "unit": "孔"},
				map[string]any{"key": "V_w", "label": "每孔接种体积", "kind": "input", "value": 500, "unit": "uL"},
				map[string]any{"key": "V_cell", "label": "取细胞悬液", "kind": "formula", "formula": `\frac{n_{w} \times N}{\rho}`, "unit": "mL"},
				map[string]any{"key": "V_med", "label": "补加培养基", "kind": "formula", "formula": `\frac{V_{w} \times N}{1000} - \frac{n_{w} \times N}{\rho}`, "unit": "mL"},
			},
		}
	case "rcf_rpm":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "离心力换算 (RCF ↔ RPM)", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "r", "label": "转子有效半径", "kind": "input", "value": 10, "unit": "cm"},
				map[string]any{"key": "RPM", "label": "设定转速", "kind": "input", "value": 1500, "unit": "rpm"},
				map[string]any{"key": "RCF", "label": "相对离心力", "kind": "formula", "formula": `0.00001118 \times r \times RPM^{2}`, "unit": "×g"},
			},
		}
	case "blank", "custom":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "自定义公式计算器", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "C_1", "label": "输入参数 1", "kind": "input", "value": 5, "unit": "% w/v"},
				map[string]any{"key": "V", "label": "配制体积", "kind": "input", "value": 2, "unit": "mL"},
				map[string]any{"key": "m", "label": "计算结果", "kind": "formula", "formula": `C_{1} \times V \times 10`, "unit": "mg"},
			},
		}
	default: // dilution
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "溶液稀释配制 (C₁V₁ = C₂V₂)", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "C_1", "label": "母液浓度", "kind": "input", "value": 100, "unit": "ug/mL"},
				map[string]any{"key": "C_2", "label": "目标浓度", "kind": "input", "value": 0.05, "unit": "ug/mL"},
				map[string]any{"key": "V_2", "label": "配制终体积", "kind": "input", "value": 5000, "unit": "uL"},
				map[string]any{"key": "V_1", "label": "取母液体积", "kind": "formula", "formula": `\frac{C_{2} \times V_{2}}{C_{1}}`, "unit": "uL"},
				map[string]any{"key": "V_dil", "label": "补加稀释液", "kind": "formula", "formula": `V_{2} - \frac{C_{2} \times V_{2}}{C_{1}}`, "unit": "uL"},
			},
		}
	}
}

func nextUniqueBlockID(doc *Document, base string) string {
	used := map[string]bool{}
	if doc != nil {
		flat, _ := flattenModules(doc.Modules)
		for _, m := range flat {
			used[m.ID] = true
		}
	}
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if !used[cand] {
			return cand
		}
	}
}

// CalculatorFormulaPreset describes one universal formula template inside calculator@1 (mode: formula).
type CalculatorFormulaPreset struct {
	ID           string
	Label        string
	Category     string
	ShortFormula string
}

// CalculatorFormulaPresets returns the curated library of universal wet-lab formula presets.
func CalculatorFormulaPresets() []CalculatorFormulaPreset {
	return []CalculatorFormulaPreset{
		{ID: "dilution", Label: "稀释 C₁V₁ = C₂V₂", Category: "溶液稀释", ShortFormula: "V₁ = C₂V₂ / C₁"},
		{ID: "ratio_dilution", Label: "比例稀释 (1:N)", Category: "溶液稀释", ShortFormula: "V₁ = V₂ / N"},
		{ID: "serial_dilution", Label: "连续倍比稀释", Category: "溶液稀释", ShortFormula: "V_tr = V_step / (D - 1)"},
		{ID: "weighing_wv", Label: "% w/v 称量配液", Category: "称量配液", ShortFormula: "m = C(%) × V × 10"},
		{ID: "weighing", Label: "摩尔称量配液", Category: "称量配液", ShortFormula: "m = C · V · MW / 1000"},
		{ID: "mastermix", Label: "孔板预混液 (含余量)", Category: "孔板与细胞", ShortFormula: "V_tot = N · V₀ · (1 + r)"},
		{ID: "seeding", Label: "细胞接种稀释", Category: "孔板与细胞", ShortFormula: "V_cell = n_w · N / ρ"},
		{ID: "rcf_rpm", Label: "离心力换算 (RCF ↔ RPM)", Category: "通用物理", ShortFormula: "RCF = 1.118e-5 · r · RPM²"},
		{ID: "custom", Label: "自定义 LaTeX 公式", Category: "自由公式", ShortFormula: "自由输入变量与 LaTeX"},
	}
}
