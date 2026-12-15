package asterdoc

import (
	"fmt"
	"sort"
	"strings"
)

// RandomizeAssignment holds one biological unit's permuted-block random assignment & blind code (SC-10).
type RandomizeAssignment struct {
	UnitID    string `json:"unitID"`
	Stratum   string `json:"stratum,omitempty"`
	BlockID   string `json:"blockID"`
	Arm       string `json:"arm,omitempty"`
	BlindCode string `json:"blindCode"`
	Confirmed bool   `json:"confirmed,omitempty"`
}

// RandomizationModel is the canonical SC-10 stratified / permuted-block randomization allocator
// persisted via data_table@1 (`schema_id: "randomization_blinding"`).
type RandomizationModel struct {
	ID           string                `json:"id"`
	Title        string                `json:"title"`
	Seed         int                   `json:"seed"`
	Arms         []string              `json:"arms"`
	BlockSize    int                   `json:"blockSize"`
	Blinded      bool                  `json:"blinded"`
	Assignments  []RandomizeAssignment `json:"assignments"`
	UnblindAudit []UnblindAuditRecord  `json:"unblindAudit,omitempty"`
}

// IsRandomizationModule reports whether a data_table@1 block encodes SC-10.
func IsRandomizationModule(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "data_table" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(textValue(data, "schema_id")), "randomization_blinding")
}

// BlankRandomizationModel builds an empty SC-10 template without fabricated subjects.
func BlankRandomizationModel() RandomizationModel {
	return RandomizationModel{
		ID:        "table-randomize",
		Title:     "分层区组随机与盲码分配 (SC-10)",
		Seed:      101,
		Arms:      []string{"Vehicle", "DrugX"},
		BlockSize: 4,
		Blinded:   true,
	}
}

// PermutedBlockRandomize assigns each independent biological unit in-place within stratified
// permuted blocks so every block maintains arm balance (zero arm/block confounding).
func PermutedBlockRandomize(m *RandomizationModel, unitIDs []string, strata []string) error {
	if m == nil {
		return fmt.Errorf("randomization: nil model")
	}
	if len(m.Arms) < 2 {
		return fmt.Errorf("randomization: at least 2 treatment arms required")
	}
	if len(unitIDs) == 0 {
		return fmt.Errorf("randomization: at least 1 independent experimental unit required")
	}
	// Deduplicate units cleanly
	seen := map[string]bool{}
	cleanUnits := make([]struct {
		id, stratum string
	}, 0, len(unitIDs))
	for i, uid := range unitIDs {
		u := strings.TrimSpace(uid)
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		st := "All"
		if i < len(strata) && strings.TrimSpace(strata[i]) != "" {
			st = strings.TrimSpace(strata[i])
		}
		cleanUnits = append(cleanUnits, struct{ id, stratum string }{u, st})
	}

	seed := uint64(m.Seed)
	if seed == 0 {
		seed = 101
	}
	nextRand := func(n int) int {
		seed = seed*6364136223846793005 + 1442695040888963407
		return int((seed >> 32) % uint64(n))
	}

	// Group by stratum
	byStratum := map[string][]string{}
	stratumOrder := []string{}
	for _, cu := range cleanUnits {
		if _, ok := byStratum[cu.stratum]; !ok {
			stratumOrder = append(stratumOrder, cu.stratum)
		}
		byStratum[cu.stratum] = append(byStratum[cu.stratum], cu.id)
	}
	sort.Strings(stratumOrder)

	blockSize := m.BlockSize
	if blockSize < len(m.Arms) || blockSize%len(m.Arms) != 0 {
		blockSize = len(m.Arms) * 2
	}
	m.BlockSize = blockSize

	// Build shuffled blind codes BND-01..N
	totalN := len(cleanUnits)
	codes := make([]string, totalN)
	for i := 0; i < totalN; i++ {
		codes[i] = fmt.Sprintf("BND-%02d", i+1)
	}
	for i := totalN - 1; i > 0; i-- {
		j := nextRand(i + 1)
		codes[i], codes[j] = codes[j], codes[i]
	}

	assignments := make([]RandomizeAssignment, 0, totalN)
	codeIdx := 0
	for _, strat := range stratumOrder {
		uids := byStratum[strat]
		blkNum := 0
		for start := 0; start < len(uids); start += blockSize {
			blkNum++
			end := start + blockSize
			if end > len(uids) {
				end = len(uids)
			}
			chunkLen := end - start
			pool := make([]string, 0, chunkLen)
			for i := 0; i < chunkLen; i++ {
				pool = append(pool, m.Arms[i%len(m.Arms)])
			}
			for i := len(pool) - 1; i > 0; i-- {
				j := nextRand(i + 1)
				pool[i], pool[j] = pool[j], pool[i]
			}
			blkLabel := fmt.Sprintf("%s-B%d", strat, blkNum)
			for i := 0; i < chunkLen; i++ {
				assignments = append(assignments, RandomizeAssignment{
					UnitID:    uids[start+i],
					Stratum:   strat,
					BlockID:   blkLabel,
					Arm:       pool[i],
					BlindCode: codes[codeIdx],
				})
				codeIdx++
			}
		}
	}
	m.Assignments = assignments
	return nil
}

// RedactedAssignments strips real treatment Arm labels while Blinded == true (ACI observation safety).
func (m RandomizationModel) RedactedAssignments() []RandomizeAssignment {
	out := make([]RandomizeAssignment, len(m.Assignments))
	for i, a := range m.Assignments {
		cp := a
		if m.Blinded {
			cp.Arm = "[BLINDED]"
		}
		out[i] = cp
	}
	return out
}

// UnblindRandomization reveals Arm allocations and logs an audit entry.
func UnblindRandomization(m *RandomizationModel, operator, reason, ts string) error {
	if m == nil {
		return fmt.Errorf("randomization: nil model")
	}
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("解盲必须填写审计原因")
	}
	m.Blinded = false
	m.UnblindAudit = append(m.UnblindAudit, UnblindAuditRecord{
		UnblindedAt: ts, Operator: strings.TrimSpace(operator), Reason: strings.TrimSpace(reason),
	})
	return nil
}

// ToBlockMap serializes RandomizationModel into a spec-valid data_table@1 map.
func (m RandomizationModel) ToBlockMap(blockID string) map[string]any {
	id := firstNonEmpty(strings.TrimSpace(blockID), strings.TrimSpace(m.ID), "table-randomize")
	title := firstNonEmpty(strings.TrimSpace(m.Title), "分层区组随机与盲码分配")
	cols := []map[string]any{
		{"key": "unit_id", "label": "独立实验单位", "value_kind": "text"},
		{"key": "stratum", "label": "分层", "value_kind": "text"},
		{"key": "block_id", "label": "区组", "value_kind": "text"},
		{"key": "arm", "label": "分组", "value_kind": "text"},
		{"key": "blind_code", "label": "盲码", "value_kind": "text"},
	}
	arms := make([]any, 0, len(m.Arms))
	for _, a := range m.Arms {
		arms = append(arms, a)
	}
	audits := make([]any, 0, len(m.UnblindAudit))
	for _, au := range m.UnblindAudit {
		audits = append(audits, map[string]any{"unblinded_at": au.UnblindedAt, "operator": au.Operator, "reason": au.Reason})
	}
	rows := make([]any, 0, len(m.Assignments)+1)
	rows = append(rows, map[string]any{
		"_meta":         "randomization_config",
		"seed":          m.Seed,
		"arms":          arms,
		"block_size":    m.BlockSize,
		"blinded":       m.Blinded,
		"unblind_audit": audits,
	})
	for _, a := range m.Assignments {
		rows = append(rows, map[string]any{
			"unit_id":    a.UnitID,
			"stratum":    a.Stratum,
			"block_id":   a.BlockID,
			"arm":        a.Arm,
			"blind_code": a.BlindCode,
			"confirmed":  a.Confirmed,
		})
	}
	return map[string]any{
		"kind":      "data_table",
		"id":        id,
		"schema":    1,
		"title":     title,
		"schema_id": "randomization_blinding",
		"columns":   cols,
		"rows":      rows,
	}
}

// ParseRandomization parses a data_table@1 map into RandomizationModel.
func ParseRandomization(data map[string]any) (RandomizationModel, bool) {
	if !IsRandomizationModule(data) {
		return RandomizationModel{}, false
	}
	out := RandomizationModel{
		ID:        textValue(data, "id"),
		Title:     firstNonEmpty(textValue(data, "title"), "分层区组随机与盲码分配"),
		Seed:      101,
		BlockSize: 4,
	}
	for _, rm := range mapSlice(data["rows"]) {
		if textValue(rm, "_meta") == "randomization_config" {
			if s, ok := numericValue(rm["seed"]); ok && int(s) > 0 {
				out.Seed = int(s)
			}
			if b, ok := numericValue(rm["block_size"]); ok && int(b) > 0 {
				out.BlockSize = int(b)
			}
			out.Arms = stringList(rm, "arms")
			out.Blinded, _ = rm["blinded"].(bool)
			for _, am := range mapSlice(rm["unblind_audit"]) {
				out.UnblindAudit = append(out.UnblindAudit, UnblindAuditRecord{
					UnblindedAt: textValue(am, "unblinded_at"),
					Operator:    textValue(am, "operator"),
					Reason:      textValue(am, "reason"),
				})
			}
			continue
		}
		conf, _ := rm["confirmed"].(bool)
		out.Assignments = append(out.Assignments, RandomizeAssignment{
			UnitID:    textValue(rm, "unit_id"),
			Stratum:   textValue(rm, "stratum"),
			BlockID:   textValue(rm, "block_id"),
			Arm:       textValue(rm, "arm"),
			BlindCode: textValue(rm, "blind_code"),
			Confirmed: conf,
		})
	}
	return out, true
}
