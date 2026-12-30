package asterdoc

import (
	"fmt"
	"sort"
	"strings"
)

// FactorAxis defines one experimental factor and its discrete levels (SC-08).
type FactorAxis struct {
	Name   string   `json:"name"`
	Levels []string `json:"levels"`
}

// FactorialCell is one combination cell in a factorial experimental matrix.
type FactorialCell struct {
	ID             string            `json:"id"`
	FactorValues   map[string]string `json:"factorValues"`
	GroupLabel     string            `json:"groupLabel"`
	Role           string            `json:"role"` // "control" | "treatment" | "positive_control" | "blank"
	IndependentN   int               `json:"independentN"`
	TechReplicates int               `json:"techReplicates"`
	BlockID        string            `json:"blockID,omitempty"`
	RandomOrder    int               `json:"randomOrder,omitempty"`
}

// FactorialIssue reports factor conflicts, unbalanced cells, or missing control arms.
type FactorialIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	Blocking bool   `json:"blocking,omitempty"`
	Message  string `json:"message"`
}

// FactorialMatrixModel is the canonical SC-08 payload stored inside data_table@1 (`schema_id: "factorial_matrix"`).
type FactorialMatrixModel struct {
	ID                 string           `json:"id"`
	Title              string           `json:"title"`
	Seed               int              `json:"seed,omitempty"`
	DesignOnly         bool             `json:"designOnly,omitempty"`         // True for reference-only factorial plans without Run execution confirmation
	RandomizationScope string           `json:"randomizationScope,omitempty"` // "cell_order_only" (default) | "independent_units"
	Factors            []FactorAxis     `json:"factors"`
	Cells              []FactorialCell  `json:"cells"`
}

// FactorialSummary holds totals and balance diagnostics for SC-08.
type FactorialSummary struct {
	FactorCount         int              `json:"factorCount"`
	ExpectedCombinations int             `json:"expectedCombinations"`
	CellCount           int              `json:"cellCount"`
	TotalBiologicalUnits int             `json:"totalBiologicalUnits"`
	TotalTechnicalWells int              `json:"totalTechnicalWells"`
	Balanced            bool             `json:"balanced"`
	Issues              []FactorialIssue `json:"issues,omitempty"`
}

// IsFactorialMatrixModule reports whether a data_table@1 block encodes SC-08.
func IsFactorialMatrixModule(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "data_table" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(textValue(data, "schema_id")), "factorial_matrix")
}

// DefaultFactorialMatrixModel builds a 2x2 factorial drug x genotype example with biological n=3, rep=3.
func DefaultFactorialMatrixModel() FactorialMatrixModel {
	factors := []FactorAxis{
		{Name: "Genotype", Levels: []string{"WT", "KO"}},
		{Name: "Treatment", Levels: []string{"Vehicle", "DrugX"}},
	}
	m := FactorialMatrixModel{
		ID:                 "table-factorial",
		Title:              "多因素实验设计矩阵 (2×2)",
		Seed:               42,
		RandomizationScope: "cell_order_only",
		Factors:            factors,
	}
	m.Cells = BuildFactorialCells(factors, 3, 3)
	AssignFactorialRandomOrder(&m)
	return m
}

// BlankFactorialMatrixModel creates a clean unconfounded 2x2 factorial design template for blank notebooks
// without fabricated BlockID assignments that could be mistaken for randomized batch blocking.
func BlankFactorialMatrixModel() FactorialMatrixModel {
	factors := []FactorAxis{
		{Name: "FactorA", Levels: []string{"Level1", "Level2"}},
		{Name: "FactorB", Levels: []string{"Control", "Treated"}},
	}
	return FactorialMatrixModel{
		ID:                 "table-factorial",
		Title:              "多因素实验设计矩阵",
		Seed:               1,
		DesignOnly:         false,
		RandomizationScope: "cell_order_only",
		Factors:            factors,
		Cells:              BuildFactorialCells(factors, 3, 1),
	}
}

// BuildFactorialCells expands the Cartesian product of all FactorAxes.
func BuildFactorialCells(factors []FactorAxis, defaultN, defaultTech int) []FactorialCell {
	if defaultN < 1 {
		defaultN = 1
	}
	if defaultTech < 1 {
		defaultTech = 1
	}
	if len(factors) == 0 {
		return nil
	}
	combos := []map[string]string{{}}
	for _, f := range factors {
		if len(f.Levels) == 0 {
			continue
		}
		next := make([]map[string]string, 0, len(combos)*len(f.Levels))
		for _, base := range combos {
			for _, lvl := range f.Levels {
				cp := make(map[string]string, len(base)+1)
				for k, v := range base {
					cp[k] = v
				}
				cp[f.Name] = lvl
				next = append(next, cp)
			}
		}
		combos = next
	}
	cells := make([]FactorialCell, 0, len(combos))
	for i, c := range combos {
		parts := make([]string, 0, len(factors))
		for _, f := range factors {
			if v := c[f.Name]; v != "" {
				parts = append(parts, v)
			}
		}
		role := "treatment"
		if i == 0 {
			role = "control"
		}
		cells = append(cells, FactorialCell{
			ID:             fmt.Sprintf("cell-%d", i+1),
			FactorValues:   c,
			GroupLabel:     strings.Join(parts, " + "),
			Role:           role,
			IndependentN:   defaultN,
			TechReplicates: defaultTech,
			RandomOrder:    i + 1,
		})
	}
	return cells
}

// AssignFactorialRandomOrder deterministically shuffles cell RandomOrder using m.Seed (Fisher-Yates LCG).
func AssignFactorialRandomOrder(m *FactorialMatrixModel) {
	if m == nil || len(m.Cells) == 0 {
		return
	}
	n := len(m.Cells)
	order := make([]int, n)
	for i := 0; i < n; i++ {
		order[i] = i + 1
	}
	seed := uint64(m.Seed)
	if seed == 0 {
		seed = 1337
	}
	for i := n - 1; i > 0; i-- {
		seed = seed*6364136223846793005 + 1442695040888963407
		j := int((seed >> 32) % uint64(i+1))
		order[i], order[j] = order[j], order[i]
	}
	for i := range m.Cells {
		m.Cells[i].RandomOrder = order[i]
	}
}

// EvaluateFactorialMatrix validates biological n, balance, control presence, and computes totals.
func EvaluateFactorialMatrix(m FactorialMatrixModel) FactorialSummary {
	sum := FactorialSummary{
		FactorCount:          len(m.Factors),
		ExpectedCombinations: 1,
		CellCount:            len(m.Cells),
		Balanced:             true,
	}
	if len(m.Factors) == 0 {
		sum.ExpectedCombinations = 0
		sum.Issues = append(sum.Issues, FactorialIssue{
			Code: "no_factors", Severity: "error", Blocking: true,
			Message: "多因素矩阵至少需要 1 个因素轴。",
		})
	}
	for _, f := range m.Factors {
		if strings.TrimSpace(f.Name) == "" || len(f.Levels) == 0 {
			sum.Issues = append(sum.Issues, FactorialIssue{
				Code: "invalid_factor", Severity: "error", Blocking: true,
				Message: fmt.Sprintf("因素 %q 必须至少包含 1 个水平。", f.Name),
			})
			continue
		}
		sum.ExpectedCombinations *= len(f.Levels)
		seenLvl := map[string]bool{}
		for _, l := range f.Levels {
			if seenLvl[l] {
				sum.Issues = append(sum.Issues, FactorialIssue{
					Code: "duplicate_level", Severity: "error", Blocking: true,
					Message: fmt.Sprintf("因素 %q 包含重复水平 %q。", f.Name, l),
				})
			}
			seenLvl[l] = true
		}
	}
	hasControl := false
	firstN := -1
	for _, c := range m.Cells {
		if c.Role == "control" {
			hasControl = true
		}
		if c.IndependentN < 1 && c.Role != "blank" {
			sum.Issues = append(sum.Issues, FactorialIssue{
				Code: "missing_biological_n", Severity: "error", Blocking: true,
				Message: fmt.Sprintf("条件格 %q 独立生物学样本 n=%d 必须 >= 1。", c.GroupLabel, c.IndependentN),
			})
		}
		if c.Role != "blank" {
			if firstN == -1 {
				firstN = c.IndependentN
			} else if c.IndependentN != firstN {
				sum.Balanced = false
			}
		}
		rep := c.TechReplicates
		if rep < 1 {
			rep = 1
		}
		if c.Role != "blank" {
			sum.TotalBiologicalUnits += c.IndependentN
		}
		sum.TotalTechnicalWells += c.IndependentN * rep
	}
	if sum.ExpectedCombinations > 0 && len(m.Cells) != sum.ExpectedCombinations {
		sum.Balanced = false
		sum.Issues = append(sum.Issues, FactorialIssue{
			Code: "incomplete_design", Severity: "warning",
			Message: fmt.Sprintf("当前排布 %d 个条件格，完整全因子交叉应为 %d 个条件格。", len(m.Cells), sum.ExpectedCombinations),
		})
	}
	if !sum.Balanced {
		sum.Issues = append(sum.Issues, FactorialIssue{
			Code: "unbalanced_cells", Severity: "warning",
			Message: "各因子组合格的独立样本量 n 不完全一致（非均衡设计，需使用混合效应或 Welch/Type-III 检验）。",
		})
	}
	if !hasControl && len(m.Cells) > 0 {
		sum.Issues = append(sum.Issues, FactorialIssue{
			Code: "missing_control_arm", Severity: "warning",
			Message: "建议至少将 1 个基准条件格标记为 control，以便相对定量归一化。",
		})
	}
	return sum
}

// ToBlockMap serializes FactorialMatrixModel into a valid data_table@1 map.
func (m FactorialMatrixModel) ToBlockMap(blockID string) map[string]any {
	id := strings.TrimSpace(blockID)
	if id == "" {
		id = strings.TrimSpace(m.ID)
	}
	if id == "" {
		id = "table-factorial"
	}
	title := strings.TrimSpace(m.Title)
	if title == "" {
		title = "多因素实验设计矩阵"
	}
	cols := []map[string]any{
		{"key": "cell_id", "label": "条件 ID", "value_kind": "text"},
		{"key": "group_label", "label": "条件组合", "value_kind": "text"},
		{"key": "role", "label": "角色", "value_kind": "categorical", "options": []any{"control", "treatment", "positive_control", "blank"}},
		{"key": "independent_n", "label": "独立样本 n", "value_kind": "number", "min": 0},
		{"key": "tech_replicates", "label": "技术复孔", "value_kind": "number", "min": 1},
		{"key": "block_id", "label": "区组", "value_kind": "text"},
		{"key": "random_order", "label": "随机序", "value_kind": "number", "min": 0},
	}
	for i, f := range m.Factors {
		cols = append(cols, map[string]any{
			"key":        fmt.Sprintf("factor_%d", i+1),
			"label":      f.Name,
			"value_kind": "text",
		})
	}

	// Factor axis definition encoded cleanly inside rows metadata row + data rows
	rows := make([]any, 0, len(m.Cells)+1)
	factorSpecs := make([]any, 0, len(m.Factors))
	for _, f := range m.Factors {
		lvls := make([]any, 0, len(f.Levels))
		for _, l := range f.Levels {
			lvls = append(lvls, l)
		}
		factorSpecs = append(factorSpecs, map[string]any{"name": f.Name, "levels": lvls})
	}
	rows = append(rows, map[string]any{
		"_meta":               "factorial_axes",
		"seed":                m.Seed,
		"design_only":         m.DesignOnly,
		"randomization_scope": firstNonEmpty(m.RandomizationScope, "cell_order_only"),
		"factors":             factorSpecs,
	})
	for _, c := range m.Cells {
		fvMap := map[string]any{}
		for k, v := range c.FactorValues {
			fvMap[k] = v
		}
		row := map[string]any{
			"cell_id":         c.ID,
			"group_label":     c.GroupLabel,
			"role":            c.Role,
			"independent_n":   c.IndependentN,
			"tech_replicates": c.TechReplicates,
			"block_id":        c.BlockID,
			"random_order":    c.RandomOrder,
			"factor_values":   fvMap,
		}
		for i, f := range m.Factors {
			row[fmt.Sprintf("factor_%d", i+1)] = c.FactorValues[f.Name]
		}
		rows = append(rows, row)
	}
	return map[string]any{
		"kind":      "data_table",
		"id":        id,
		"schema":    1,
		"title":     title,
		"schema_id": "factorial_matrix",
		"columns":   cols,
		"rows":      rows,
	}
}

// ParseFactorialMatrix parses a data_table@1 map into FactorialMatrixModel.
func ParseFactorialMatrix(data map[string]any) (FactorialMatrixModel, bool) {
	if !IsFactorialMatrixModule(data) {
		return FactorialMatrixModel{}, false
	}
	out := FactorialMatrixModel{
		ID:    textValue(data, "id"),
		Title: firstNonEmpty(textValue(data, "title"), "多因素实验设计矩阵"),
		Seed:  42,
	}
	rows := mapSlice(data["rows"])
	seenFactors := map[string]bool{}
	for _, rm := range rows {
		if textValue(rm, "_meta") == "factorial_axes" {
			if s, ok := numericValue(rm["seed"]); ok && int(s) > 0 {
				out.Seed = int(s)
			}
			out.DesignOnly, _ = rm["design_only"].(bool)
			out.RandomizationScope = firstNonEmpty(textValue(rm, "randomization_scope"), "cell_order_only")
			for _, fm := range mapSlice(rm["factors"]) {
				fname := textValue(fm, "name")
				if fname == "" || seenFactors[fname] {
					continue
				}
				seenFactors[fname] = true
				out.Factors = append(out.Factors, FactorAxis{
					Name:   fname,
					Levels: stringList(fm, "levels"),
				})
			}
			continue
		}
		indN := 1
		if v, ok := numericValue(rm["independent_n"]); ok {
			indN = int(v)
		}
		techRep := 1
		if v, ok := numericValue(rm["tech_replicates"]); ok && int(v) >= 1 {
			techRep = int(v)
		}
		randOrd := 0
		if v, ok := numericValue(rm["random_order"]); ok {
			randOrd = int(v)
		}
		fv := map[string]string{}
		if rawFV, ok := rm["factor_values"].(map[string]any); ok {
			for k, val := range rawFV {
				if s, okS := val.(string); okS {
					fv[k] = s
				}
			}
		}
		out.Cells = append(out.Cells, FactorialCell{
			ID:             firstNonEmpty(textValue(rm, "cell_id"), fmt.Sprintf("cell-%d", len(out.Cells)+1)),
			FactorValues:   fv,
			GroupLabel:     textValue(rm, "group_label"),
			Role:           firstNonEmpty(textValue(rm, "role"), "treatment"),
			IndependentN:   indN,
			TechReplicates: techRep,
			BlockID:        textValue(rm, "block_id"),
			RandomOrder:    randOrd,
		})
	}
	if len(out.Factors) == 0 && len(out.Cells) > 0 {
		// Reconstruct factors sorted by key
		keySet := map[string]map[string]bool{}
		for _, c := range out.Cells {
			for k, v := range c.FactorValues {
				if keySet[k] == nil {
					keySet[k] = map[string]bool{}
				}
				keySet[k][v] = true
			}
		}
		keys := make([]string, 0, len(keySet))
		for k := range keySet {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			lvls := make([]string, 0, len(keySet[k]))
			for l := range keySet[k] {
				lvls = append(lvls, l)
			}
			sort.Strings(lvls)
			out.Factors = append(out.Factors, FactorAxis{Name: k, Levels: lvls})
		}
	}
	return out, true
}
