package asterdoc

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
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

// SealedBlindKey holds the separated blinding key envelope stored outside the blinded .md document.
type SealedBlindKey struct {
	ModuleID   string            `json:"moduleID"`
	Seed       int               `json:"seed"`
	Salt       string            `json:"salt"`
	SealSHA256 string            `json:"sealSHA256"`
	ArmsByCode map[string]string `json:"armsByCode"`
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
	SealSHA256   string                `json:"sealSHA256,omitempty"`
	SealRef      string                `json:"sealRef,omitempty"`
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
		Title:     "分层区组随机与盲码分配",
		Seed:      101,
		Arms:      []string{"Vehicle", "DrugX"},
		BlockSize: 4,
		Blinded:   true,
	}
}

// PermutedBlockRandomize assigns each independent biological unit in-place within stratified
// permuted blocks so every block maintains arm balance (zero arm/block confounding).
// Remainder/tail blocks use balanced full cycles plus an unbiased shuffled subset of arms
// so every arm has equal probability of receiving leftover slots (no Arms[0] bias).
func PermutedBlockRandomize(m *RandomizationModel, unitIDs []string, strata []string) error {
	if m == nil {
		return fmt.Errorf("randomization: nil model")
	}
	cleanArms := make([]string, 0, len(m.Arms))
	seenArm := map[string]bool{}
	for _, a := range m.Arms {
		t := strings.TrimSpace(a)
		if t == "" {
			return fmt.Errorf("随机化处理臂名称不能为空")
		}
		if seenArm[t] {
			return fmt.Errorf("随机化处理臂存在重复名称：%s", t)
		}
		seenArm[t] = true
		cleanArms = append(cleanArms, t)
	}
	if len(cleanArms) < 2 {
		return fmt.Errorf("随机化至少需要 2 个不同的处理臂")
	}
	m.Arms = cleanArms
	if len(unitIDs) == 0 {
		return fmt.Errorf("随机化至少需要 1 个独立实验单位")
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
	if len(cleanUnits) == 0 {
		return fmt.Errorf("随机化至少需要 1 个非空独立实验单位")
	}

	k := len(m.Arms)
	blockSize := m.BlockSize
	if blockSize <= 0 || blockSize < k || blockSize%k != 0 {
		return fmt.Errorf("区组大小（%d）必须为处理臂数量（%d）的正整数倍", blockSize, k)
	}
	m.BlockSize = blockSize

	// Deterministic SplitMix64 PRNG eliminates low-bit and sequential-seed bias.
	state := uint64(m.Seed)
	if state == 0 {
		state = 101
	}
	nextUint64 := func() uint64 {
		state += 0x9e3779b97f4a7c15
		z := state
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		return z ^ (z >> 31)
	}
	nextRand := func(n int) int {
		if n <= 1 {
			return 0
		}
		return int(nextUint64() % uint64(n))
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
			fullCycles := chunkLen / k
			rem := chunkLen % k
			pool := make([]string, 0, chunkLen)
			for c := 0; c < fullCycles; c++ {
				pool = append(pool, m.Arms...)
			}
			if rem > 0 {
				// Shuffle all K arms before taking rem distinct arms: exact balance (diff <= 1)
				// and exact uniform rem/K probability for every arm (zero Arms[0] bias).
				remArms := append([]string(nil), m.Arms...)
				for i := len(remArms) - 1; i > 0; i-- {
					j := nextRand(i + 1)
					remArms[i], remArms[j] = remArms[j], remArms[i]
				}
				pool = append(pool, remArms[:rem]...)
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
	m.SealSHA256 = ""
	return nil
}

func randomSealSaltHex() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func computeSealDigest(moduleID string, seed int, salt string, armsByCode map[string]string) string {
	codes := make([]string, 0, len(armsByCode))
	for c := range armsByCode {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	var sb strings.Builder
	sb.WriteString("asterlab-blind-seal-v1\n")
	sb.WriteString(strings.TrimSpace(moduleID))
	sb.WriteByte('\n')
	fmt.Fprintf(&sb, "%d\n", seed)
	sb.WriteString(strings.TrimSpace(salt))
	sb.WriteByte('\n')
	for _, c := range codes {
		sb.WriteString(c)
		sb.WriteByte('=')
		sb.WriteString(armsByCode[c])
		sb.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:])
}

// SealRandomization creates a separated SealedBlindKey envelope and records SealSHA256 on m.
// If salt is empty, a cryptographically random 128-bit salt is generated.
func SealRandomization(m *RandomizationModel, salt string) (SealedBlindKey, error) {
	if m == nil {
		return SealedBlindKey{}, fmt.Errorf("randomization: nil model")
	}
	if len(m.Assignments) == 0 {
		return SealedBlindKey{}, fmt.Errorf("随机化分配为空，无法生成密封盲底")
	}
	if strings.TrimSpace(salt) == "" {
		s, err := randomSealSaltHex()
		if err != nil {
			return SealedBlindKey{}, fmt.Errorf("生成盲底随机盐失败: %w", err)
		}
		salt = s
	}
	armsByCode := make(map[string]string, len(m.Assignments))
	for _, a := range m.Assignments {
		code := strings.TrimSpace(a.BlindCode)
		arm := strings.TrimSpace(a.Arm)
		if code == "" {
			return SealedBlindKey{}, fmt.Errorf("分配行 %s 缺少盲码", a.UnitID)
		}
		if arm == "" || arm == "sealed" || arm == "[BLINDED]" {
			return SealedBlindKey{}, fmt.Errorf("分配行 %s 的真实分组已脱敏或缺失，无法重复密封", a.UnitID)
		}
		if _, dup := armsByCode[code]; dup {
			return SealedBlindKey{}, fmt.Errorf("盲码重复：%s", code)
		}
		armsByCode[code] = arm
	}
	modID := firstNonEmpty(strings.TrimSpace(m.ID), "table-randomize")
	digest := computeSealDigest(modID, m.Seed, salt, armsByCode)
	m.Blinded = true
	m.SealSHA256 = digest
	return SealedBlindKey{
		ModuleID:   modID,
		Seed:       m.Seed,
		Salt:       salt,
		SealSHA256: digest,
		ArmsByCode: armsByCode,
	}, nil
}

// HasUnsealedPlaintextArms reports whether a blinded model still holds plaintext arms in-memory
// (for example, loaded from a legacy unsealed .md document).
func (m RandomizationModel) HasUnsealedPlaintextArms() bool {
	if !m.Blinded {
		return false
	}
	for _, a := range m.Assignments {
		arm := strings.TrimSpace(a.Arm)
		if arm != "" && arm != "sealed" && arm != "[BLINDED]" {
			return true
		}
	}
	return false
}

// UnblindWithSealedKey verifies the separated SealedBlindKey integrity hash, restores real arm
// labels onto m.Assignments, disables Blinded, and appends an audit record.
func UnblindWithSealedKey(m *RandomizationModel, key SealedBlindKey, operator, reason, ts string) error {
	if m == nil {
		return fmt.Errorf("randomization: nil model")
	}
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("解盲必须填写审计原因")
	}
	if len(m.Assignments) == 0 {
		return fmt.Errorf("随机化分配为空，无法解盲")
	}
	expected := computeSealDigest(key.ModuleID, key.Seed, key.Salt, key.ArmsByCode)
	if key.SealSHA256 == "" || expected != key.SealSHA256 {
		return fmt.Errorf("盲底密钥校验失败（摘要不匹配，可能已被篡改）")
	}
	if m.SealSHA256 != "" && m.SealSHA256 != key.SealSHA256 {
		return fmt.Errorf("盲底密钥与当前文档封存摘要不匹配")
	}
	restored := make([]RandomizeAssignment, len(m.Assignments))
	for i, a := range m.Assignments {
		cp := a
		arm, ok := key.ArmsByCode[strings.TrimSpace(a.BlindCode)]
		if !ok || strings.TrimSpace(arm) == "" {
			return fmt.Errorf("盲底密钥缺少盲码 %s 的分组映射", a.BlindCode)
		}
		cp.Arm = arm
		restored[i] = cp
	}
	m.Assignments = restored
	m.Blinded = false
	m.UnblindAudit = append(m.UnblindAudit, UnblindAuditRecord{
		UnblindedAt: ts, Operator: strings.TrimSpace(operator), Reason: strings.TrimSpace(reason),
	})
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
// If the model was loaded from a sealed .md without real arms, callers must use UnblindWithSealedKey.
func UnblindRandomization(m *RandomizationModel, operator, reason, ts string) error {
	if m == nil {
		return fmt.Errorf("randomization: nil model")
	}
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("解盲必须填写审计原因")
	}
	if m.Blinded {
		for _, a := range m.Assignments {
			arm := strings.TrimSpace(a.Arm)
			if arm == "" || arm == "sealed" || arm == "[BLINDED]" {
				return fmt.Errorf("当前盲态数据已密封，需提供匹配的盲底密钥才能解盲")
			}
		}
	}
	m.Blinded = false
	m.UnblindAudit = append(m.UnblindAudit, UnblindAuditRecord{
		UnblindedAt: ts, Operator: strings.TrimSpace(operator), Reason: strings.TrimSpace(reason),
	})
	return nil
}

// ToBlockMap serializes RandomizationModel into a spec-valid data_table@1 map.
// When Blinded is true, real treatment arm labels are NEVER written into the serialized map.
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
	sealHash := strings.TrimSpace(m.SealSHA256)
	if m.Blinded && sealHash == "" && len(m.Assignments) > 0 && m.HasUnsealedPlaintextArms() {
		cp := m
		cp.ID = id
		if key, err := SealRandomization(&cp, ""); err == nil {
			sealHash = key.SealSHA256
		}
	}
	meta := map[string]any{
		"_meta":         "randomization_config",
		"seed":          m.Seed,
		"arms":          arms,
		"block_size":    m.BlockSize,
		"blinded":       m.Blinded,
		"unblind_audit": audits,
	}
	if sealHash != "" {
		meta["seal_sha256"] = sealHash
	}
	if ref := strings.TrimSpace(m.SealRef); ref != "" {
		meta["seal_ref"] = ref
	}
	rows := make([]any, 0, len(m.Assignments)+1)
	rows = append(rows, meta)
	for _, a := range m.Assignments {
		row := map[string]any{
			"unit_id":    a.UnitID,
			"stratum":    a.Stratum,
			"block_id":   a.BlockID,
			"blind_code": a.BlindCode,
			"confirmed":  a.Confirmed,
		}
		if m.Blinded {
			// Blinded persistence seal: NEVER leak plaintext treatment labels into .md YAML.
			row["arm_sealed"] = true
		} else {
			row["arm"] = a.Arm
		}
		rows = append(rows, row)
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
			out.SealSHA256 = textValue(rm, "seal_sha256")
			out.SealRef = textValue(rm, "seal_ref")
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
		armSealed, _ := rm["arm_sealed"].(bool)
		arm := textValue(rm, "arm")
		if out.Blinded && (armSealed || arm == "sealed") {
			arm = ""
		}
		out.Assignments = append(out.Assignments, RandomizeAssignment{
			UnitID:    textValue(rm, "unit_id"),
			Stratum:   textValue(rm, "stratum"),
			BlockID:   textValue(rm, "block_id"),
			Arm:       arm,
			BlindCode: textValue(rm, "blind_code"),
			Confirmed: conf,
		})
	}
	return out, true
}
