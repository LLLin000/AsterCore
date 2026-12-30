package asterdoc

import (
	"math"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRandomization_TailBlockUnbiasedStatistical(t *testing.T) {
	// 1. 2 arms, blockSize=4, 5 units (tail remainder = 1).
	// Prior buggy code assigned the 5th unit to Arms[0] 100% of the time.
	counts2 := map[string]int{"Vehicle": 0, "DrugX": 0}
	const trials2 = 6000
	units5 := []string{"U1", "U2", "U3", "U4", "U5"}
	for seed := 1; seed <= trials2; seed++ {
		m := RandomizationModel{
			ID: "r-tail2", Seed: seed, Arms: []string{"Vehicle", "DrugX"}, BlockSize: 4, Blinded: true,
		}
		if err := PermutedBlockRandomize(&m, units5, nil); err != nil {
			t.Fatalf("seed %d failed: %v", seed, err)
		}
		// Full block (U1..U4) must be strictly 2:2 balanced.
		b1 := map[string]int{}
		b2 := map[string]int{}
		for _, a := range m.Assignments {
			if a.BlockID == "All-B1" {
				b1[a.Arm]++
			} else {
				b2[a.Arm]++
				counts2[a.Arm]++
			}
		}
		if b1["Vehicle"] != 2 || b1["DrugX"] != 2 {
			t.Fatalf("seed %d full block unbalanced: %+v", seed, b1)
		}
		if b2["Vehicle"]+b2["DrugX"] != 1 {
			t.Fatalf("seed %d tail block wrong length: %+v", seed, b2)
		}
	}
	vehFrac := float64(counts2["Vehicle"]) / trials2
	if math.Abs(vehFrac-0.5) > 0.03 {
		t.Fatalf("2-arm tail remainder biased: Vehicle=%.4f (%+v)", vehFrac, counts2)
	}

	// 2. 3 arms, blockSize=6, 7 units (tail remainder = 1).
	counts3 := map[string]int{"A": 0, "B": 0, "C": 0}
	const trials3 = 6000
	units7 := []string{"U1", "U2", "U3", "U4", "U5", "U6", "U7"}
	for seed := 1; seed <= trials3; seed++ {
		m := RandomizationModel{
			ID: "r-tail3", Seed: seed, Arms: []string{"A", "B", "C"}, BlockSize: 6, Blinded: true,
		}
		if err := PermutedBlockRandomize(&m, units7, nil); err != nil {
			t.Fatalf("seed %d failed: %v", seed, err)
		}
		for _, a := range m.Assignments {
			if a.BlockID == "All-B2" {
				counts3[a.Arm]++
			}
		}
	}
	for arm, c := range counts3 {
		frac := float64(c) / trials3
		if math.Abs(frac-1.0/3.0) > 0.03 {
			t.Fatalf("3-arm tail remainder biased for %s: %.4f (%+v)", arm, frac, counts3)
		}
	}

	// 3. 2 arms, blockSize=4, 6 units (tail remainder = 2): MUST always be 1:1 balanced (never 2:0).
	units6 := []string{"U1", "U2", "U3", "U4", "U5", "U6"}
	for seed := 1; seed <= 500; seed++ {
		m := RandomizationModel{
			ID: "r-tail2b", Seed: seed, Arms: []string{"Vehicle", "DrugX"}, BlockSize: 4, Blinded: true,
		}
		if err := PermutedBlockRandomize(&m, units6, nil); err != nil {
			t.Fatalf("seed %d failed: %v", seed, err)
		}
		b2 := map[string]int{}
		for _, a := range m.Assignments {
			if a.BlockID == "All-B2" {
				b2[a.Arm]++
			}
		}
		if b2["Vehicle"] != 1 || b2["DrugX"] != 1 {
			t.Fatalf("seed %d tail block len=2 must be balanced 1:1, got %+v", seed, b2)
		}
	}

	// 4. 3 arms, blockSize=6, 8 units (tail remainder = 2): max-min diff <= 1 and all 3 arms uniform.
	counts3b := map[string]int{"A": 0, "B": 0, "C": 0}
	units8 := []string{"U1", "U2", "U3", "U4", "U5", "U6", "U7", "U8"}
	for seed := 1; seed <= 3000; seed++ {
		m := RandomizationModel{
			ID: "r-tail3b", Seed: seed, Arms: []string{"A", "B", "C"}, BlockSize: 6, Blinded: true,
		}
		if err := PermutedBlockRandomize(&m, units8, nil); err != nil {
			t.Fatalf("seed %d failed: %v", seed, err)
		}
		b2 := map[string]int{}
		for _, a := range m.Assignments {
			if a.BlockID == "All-B2" {
				b2[a.Arm]++
				counts3b[a.Arm]++
			}
		}
		for arm, c := range b2 {
			if c > 1 {
				t.Fatalf("seed %d tail block len=2 duplicated arm %s: %+v", seed, arm, b2)
			}
		}
	}
	for arm, c := range counts3b {
		frac := float64(c) / 6000.0
		if math.Abs(frac-1.0/3.0) > 0.03 {
			t.Fatalf("3-arm tail len=2 biased for %s: %.4f (%+v)", arm, frac, counts3b)
		}
	}
}

func TestRandomization_InvalidBlockSizeAndArmsRejected(t *testing.T) {
	cases := []struct {
		name      string
		arms      []string
		blockSize int
		units     []string
	}{
		{"odd_block_for_2_arms", []string{"Vehicle", "DrugX"}, 3, []string{"U1", "U2"}},
		{"non_mult_for_3_arms", []string{"A", "B", "C"}, 4, []string{"U1", "U2", "U3"}},
		{"zero_block_size", []string{"Vehicle", "DrugX"}, 0, []string{"U1", "U2"}},
		{"negative_block_size", []string{"Vehicle", "DrugX"}, -4, []string{"U1", "U2"}},
		{"duplicate_arms", []string{"A", " A "}, 2, []string{"U1", "U2"}},
		{"single_arm", []string{"Only"}, 2, []string{"U1"}},
		{"empty_units", []string{"A", "B"}, 2, []string{"", "  "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := RandomizationModel{ID: "r-bad", Seed: 7, Arms: tc.arms, BlockSize: tc.blockSize, Blinded: true}
			origBS := m.BlockSize
			if err := PermutedBlockRandomize(&m, tc.units, nil); err == nil {
				t.Fatalf("expected error for %s, got nil (BlockSize=%d)", tc.name, m.BlockSize)
			}
			if m.BlockSize != origBS {
				t.Fatalf("invalid BlockSize must not be silently overwritten: want %d got %d", origBS, m.BlockSize)
			}
		})
	}
}

func TestRandomization_SealedBlindingNoPlaintextLeak(t *testing.T) {
	m := RandomizationModel{
		ID:        "tbl-rnd-seal",
		Title:     "双盲随机分组",
		Seed:      2026,
		Arms:      []string{"PlaceboGroup", "ActiveCompoundZ"},
		BlockSize: 4,
		Blinded:   true,
	}
	units := []string{"M1", "M2", "M3", "M4", "M5"}
	strata := []string{"Male", "Male", "Male", "Male", "Male"}
	if err := PermutedBlockRandomize(&m, units, strata); err != nil {
		t.Fatalf("PermutedBlockRandomize: %v", err)
	}
	// Remember true arms before sealing/serializing.
	wantArms := map[string]string{}
	for _, a := range m.Assignments {
		wantArms[a.BlindCode] = a.Arm
	}

	key, err := SealRandomization(&m, "")
	if err != nil {
		t.Fatalf("SealRandomization: %v", err)
	}
	if key.SealSHA256 == "" || m.SealSHA256 != key.SealSHA256 {
		t.Fatalf("expected matching SealSHA256, got key=%q model=%q", key.SealSHA256, m.SealSHA256)
	}

	// Serialize to YAML while blinded: assignment rows MUST NOT contain plaintext treatment arms.
	blockMap := m.ToBlockMap("tbl-rnd-seal")
	rawBytes, err := yaml.Marshal(blockMap)
	if err != nil {
		t.Fatalf("yaml.Marshal: %v", err)
	}
	rawYAML := string(rawBytes)
	// Strip the declared arms config line to inspect strictly assignment rows.
	for _, row := range blockMap["rows"].([]any)[1:] {
		rm := row.(map[string]any)
		if _, leaked := rm["arm"]; leaked {
			t.Fatalf("blinded serialized row leaked 'arm' key: %+v", rm)
		}
		if sealed, _ := rm["arm_sealed"].(bool); !sealed {
			t.Fatalf("expected arm_sealed=true on blinded row: %+v", rm)
		}
	}
	if !strings.Contains(rawYAML, key.SealSHA256) {
		t.Fatalf("serialized blinded YAML missing seal_sha256 %q", key.SealSHA256)
	}

	// Round-trip through asterdoc.Parse + ParseRandomization.
	doc := roundTripModuleThroughAsterML(t, blockMap)
	parsed, ok := ParseRandomization(doc.Modules[0].Data)
	if !ok {
		t.Fatal("ParseRandomization failed")
	}
	if !parsed.Blinded || parsed.SealSHA256 != key.SealSHA256 {
		t.Fatalf("expected blinded=true and preserved seal_sha256, got blinded=%v sha=%q", parsed.Blinded, parsed.SealSHA256)
	}
	if parsed.HasUnsealedPlaintextArms() {
		t.Fatal("sealed round-tripped model must not hold plaintext arms")
	}
	for _, a := range parsed.Assignments {
		if a.Arm != "" {
			t.Fatalf("expected concealed empty arm after sealed round-trip, got %+v", a)
		}
	}

	// UnblindRandomization without key must fail instead of clearing Blinded with empty arms.
	if err := UnblindRandomization(&parsed, "Dr.Lin", "尝试无密钥解盲", "2026-12-30T10:00:00+08:00"); err == nil {
		t.Fatal("expected sealed model without key to reject plain UnblindRandomization")
	}
	if !parsed.Blinded {
		t.Fatal("failed unblind must keep Blinded=true")
	}

	// Tampered key must be rejected.
	badKey := key
	badKey.ArmsByCode = map[string]string{}
	for k, v := range key.ArmsByCode {
		badKey.ArmsByCode[k] = v
	}
	for k := range badKey.ArmsByCode {
		badKey.ArmsByCode[k] = "TamperedArm"
		break
	}
	if err := UnblindWithSealedKey(&parsed, badKey, "Dr.Lin", "篡改密钥校验", "2026-12-30T10:01:00+08:00"); err == nil {
		t.Fatal("expected tampered sealed key to be rejected")
	}

	// Empty reason must be rejected even with valid key.
	if err := UnblindWithSealedKey(&parsed, key, "Dr.Lin", "   ", "2026-12-30T10:02:00+08:00"); err == nil {
		t.Fatal("expected empty reason to block UnblindWithSealedKey")
	}

	// Valid key + reason restores exact arms and appends audit entry.
	if err := UnblindWithSealedKey(&parsed, key, "Dr.Lin", "盲态读数全部锁定后正式解盲", "2026-12-30T10:05:00+08:00"); err != nil {
		t.Fatalf("UnblindWithSealedKey failed: %v", err)
	}
	if parsed.Blinded || len(parsed.UnblindAudit) != 1 {
		t.Fatalf("expected unblinded model with 1 audit record, got blinded=%v audits=%+v", parsed.Blinded, parsed.UnblindAudit)
	}
	for _, a := range parsed.Assignments {
		if a.Arm != wantArms[a.BlindCode] {
			t.Fatalf("restored arm mismatch for %s: want %q got %q", a.BlindCode, wantArms[a.BlindCode], a.Arm)
		}
	}

	// Verify existing RedactedAssignments contract stays backwards-compatible.
	m2 := m
	m2.Blinded = true
	red := m2.RedactedAssignments()
	if len(red) != 5 || red[0].Arm != "[BLINDED]" {
		t.Fatalf("RedactedAssignments compatibility broken: %+v", red[0])
	}
}
