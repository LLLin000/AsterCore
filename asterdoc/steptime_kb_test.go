package asterdoc

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type goldenParityCase struct {
	Line         string    `json:"line"`
	LineKind     int       `json:"line_kind"`
	MentionIdx   int       `json:"mention_idx"`
	MentionRaw   string    `json:"mention_raw"`
	DurationSec  int       `json:"duration_sec"`
	IsOvernight  bool      `json:"is_overnight"`
	IsCycle      bool      `json:"is_cycle"`
	SparseCount  int       `json:"sparse_count"`
	Dense        []float32 `json:"dense"`
	RoleLogits   []float32 `json:"role_logits"`
	AnchorLogits []float32 `json:"anchor_logits"`
	PredRole     string    `json:"pred_role"`
	PredAnchor   string    `json:"pred_anchor"`
	ConfRole     float32   `json:"conf_role"`
}

func TestStepTimeKB_PythonGoBitExactParity(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("steptime_train", "golden_parity.json"))
	if err != nil {
		t.Fatalf("read golden_parity.json: %v", err)
	}
	var cases []goldenParityCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("unmarshal golden_parity.json: %v", err)
	}
	if len(cases) < 10 {
		t.Fatalf("expected >=10 golden parity cases, got %d", len(cases))
	}

	for i, tc := range cases {
		ms := HarvestTemporalMentions(tc.Line)
		if tc.MentionIdx >= len(ms) {
			t.Fatalf("case[%d] %q: harvested %d mentions, want idx %d (%q)", i, tc.Line, len(ms), tc.MentionIdx, tc.MentionRaw)
		}
		m := ms[tc.MentionIdx]
		if m.Raw != tc.MentionRaw || m.DurationSec != tc.DurationSec || m.IsOvernight != tc.IsOvernight || m.IsCycle != tc.IsCycle {
			t.Fatalf("case[%d] mention mismatch: got=%+v want raw=%q sec=%d on=%v cyc=%v",
				i, m, tc.MentionRaw, tc.DurationSec, tc.IsOvernight, tc.IsCycle)
		}
		sparse, dense := extractStepTimeFeatures(tc.Line, m, tc.LineKind, len(ms))
		if len(sparse) != tc.SparseCount {
			t.Fatalf("case[%d] %q (%q): sparse_count=%d want %d", i, tc.Line, tc.MentionRaw, len(sparse), tc.SparseCount)
		}
		for j := 0; j < stepTimeDenseDim; j++ {
			if math.Abs(float64(dense[j]-tc.Dense[j])) > 1e-4 {
				t.Fatalf("case[%d] %q (%q): dense[%d]=%v want %v", i, tc.Line, tc.MentionRaw, j, dense[j], tc.Dense[j])
			}
		}
		scored := ScoreTemporalMention(tc.Line, m, tc.LineKind, len(ms))
		for c := 0; c < stepTimeNumRoles; c++ {
			if diff := math.Abs(float64(scored.RoleLogits[c] - tc.RoleLogits[c])); diff > 1e-3 {
				t.Fatalf("case[%d] %q (%q): role_logit[%d]=%v want %v (diff=%v)", i, tc.Line, tc.MentionRaw, c, scored.RoleLogits[c], tc.RoleLogits[c], diff)
			}
		}
		for c := 0; c < stepTimeNumAnchors; c++ {
			if diff := math.Abs(float64(scored.AnchorLogits[c] - tc.AnchorLogits[c])); diff > 1e-3 {
				t.Fatalf("case[%d] %q (%q): anchor_logit[%d]=%v want %v (diff=%v)", i, tc.Line, tc.MentionRaw, c, scored.AnchorLogits[c], tc.AnchorLogits[c], diff)
			}
		}
		if scored.Role.String() != tc.PredRole || scored.Anchor.String() != tc.PredAnchor {
			t.Fatalf("case[%d] %q (%q): pred=(%s,%s) want (%s,%s)", i, tc.Line, tc.MentionRaw,
				scored.Role.String(), scored.Anchor.String(), tc.PredRole, tc.PredAnchor)
		}
	}
}

func TestStepTimeKB_WetLabUnitsAndFalsePositiveGuards(t *testing.T) {
	// Ensure non-time wet-lab units NEVER harvest false durations
	nonTimeLines := []string{
		"- [ ] 加入 5 mM EDTA 与 100 mL PBS 缓冲液",
		"- [ ] 称取 50 mg GelMA 溶于 10 mL 去离子水，剪切速率 100 s-1",
		"- [ ] 3D打印水凝胶支架，孔径 200 µm，激光功率 1.5 W/cm²",
		"- [ ] 细胞形态评分 5 分，按 5分之1 比例分装",
	}
	for _, ln := range nonTimeLines {
		if ms := HarvestTemporalMentions(ln); len(ms) != 0 {
			t.Fatalf("expected 0 mentions for %q, got %+v", ln, ms)
		}
	}

	// Ensure 808 nm laser 1.5 W/cm² 5 min ONLY harvests "5 min" (NOT 1.5 W!)
	laserLine := "- [ ] 808 nm 近红外激光 1.5 W/cm² 照射 5 min"
	ms := HarvestTemporalMentions(laserLine)
	if len(ms) != 1 || ms[0].DurationSec != 300 {
		t.Fatalf("expected single 5 min mention on laser line, got %+v", ms)
	}
}

func TestStepTimeKB_ParseStepTreeAndScheduleIntegration(t *testing.T) {
	src := `---
title: GelMA 抗菌与创面实验
scheduled_date: "2026-12-28"
start_time: "09:00"
---

<step id="s1">
### 37°C 封闭 1h
- [ ] 取培养 48 h 后的细胞上清弃去，加 5% BSA 室温摇床封闭 1 h
- [ ] PBST 摇洗 3×5 min
> 注意：显色时间勿超过 15 min，剩余抗体 4°C 可保存 7 天
</step>

<step id="s2">
### GelMA 光交联与加药
- [ ] 405 nm 蓝光手持照射光交联 30 s
- [ ] 逐孔加药操作 15 min，随后置于 37°C 孵育 2 h
</step>

<step id="s3" duration="45m" mode="hands_on">
### 显式覆盖优先
- [ ] 37°C 孵育 2 h
</step>

<step id="s4">
### 过夜一抗
- [ ] 一抗 4°C 孵育过夜
</step>

<step id="s5">
### 纯无时长与随访偏移
- [ ] 给药后 24 h 处死小鼠取材
</step>
`
	doc, _ := Parse(src)
	tree := ParseStepTree(src, doc)
	if len(tree.Roots) != 5 {
		t.Fatalf("expected 5 steps, got %d", len(tree.Roots))
	}

	// Step 1: Title "1h" echoed in body "1 h" -> deduplicated! + cycle "3x5 min" (15m) = 75m total!
	// 48 h (history), 15 min (caution), 7 天 (storage) ALL filtered out!
	s1 := tree.ByID["s1"]
	if !s1.HasDuration || !s1.DurationInferred || s1.ExplicitDuration {
		t.Fatalf("s1 expected inferred duration, got %+v", s1)
	}
	if s1.DurationMin != 75 || s1.InferredWaitSec != 3600 || s1.InferredHandsOnSec != 900 {
		t.Fatalf("s1 expected 75m (wait=3600s, handsOn=900s), got min=%d wait=%d handsOn=%d segs=%+v",
			s1.DurationMin, s1.InferredWaitSec, s1.InferredHandsOnSec, s1.InferredSegments)
	}
	if s1.Mode != ActionWait || !s1.ModeInferred {
		t.Fatalf("s1 expected inferred wait mode (60m wait > 15m wash), got mode=%q inferred=%v", s1.Mode, s1.ModeInferred)
	}

	// Step 2: 30s hands_on + 15m hands_on + 2h wait = 8130s (handsOn=930s, wait=7200s)
	s2 := tree.ByID["s2"]
	if !s2.DurationInferred || s2.InferredHandsOnSec != 930 || s2.InferredWaitSec != 7200 {
		t.Fatalf("s2 expected handsOn=930s wait=7200s, got handsOn=%d wait=%d segs=%+v",
			s2.InferredHandsOnSec, s2.InferredWaitSec, s2.InferredSegments)
	}

	// Step 3: Explicit <step duration="45m" mode="hands_on"> MUST beat prose "2 h"
	s3 := tree.ByID["s3"]
	if !s3.ExplicitDuration || s3.DurationInferred || s3.DurationMin != 45 || s3.Mode != ActionHandsOn {
		t.Fatalf("s3 explicit override failed: %+v", s3)
	}

	// Step 4: Overnight wait -> InferredOvernight=true, Mode=ActionWait, HandsOn=0, NOT bogus 12h duration
	s4 := tree.ByID["s4"]
	if !s4.InferredOvernight || s4.HasDuration || s4.Mode != ActionWait || s4.InferredHandsOnSec != 0 {
		t.Fatalf("s4 overnight failed: %+v", s4)
	}

	// Step 5: Followup offset "24 h" -> NOT counted as step duration, stored in InferredFollowup="1d"
	s5 := tree.ByID["s5"]
	if s5.HasDuration || s5.DurationMin != 0 || s5.InferredFollowup != "1d" {
		t.Fatalf("s5 followup failed: hasDur=%v min=%d followup=%q", s5.HasDuration, s5.DurationMin, s5.InferredFollowup)
	}

	// Schedule projection check: HandsOnSec MUST NEVER include 2h/1h waits!
	proj := ProjectSchedule(doc, nil, time.Date(2026, 12, 28, 8, 0, 0, 0, time.Local))
	// Expected HandsOnSec = s1(900) + s2(930) + s3(2700) = 4530s
	// Expected WaitSec    = s1(3600) + s2(7200) = 10800s
	if proj.HandsOnSec != 4530 || proj.WaitSec != 10800 {
		t.Fatalf("ScheduleProjection handsOn/wait mismatch: got handsOn=%ds wait=%ds, want handsOn=4530s wait=10800s",
			proj.HandsOnSec, proj.WaitSec)
	}
	if meta := StepTimeKBMetadata(); meta.WeightBytes > 80*1024 || meta.BlindMacroF1 < 0.94 {
		t.Fatalf("unexpected model metadata: %+v", meta)
	}
}

func BenchmarkStepTimeKB_InferStep(b *testing.B) {
	lines := []StepProseLine{
		{Text: "### 37°C 封闭与一抗孵育", LineKind: stepLineKindTitle},
		{Text: "- [ ] 取培养 48 h 后的细胞，5% BSA 室温封闭 1 h，PBST 洗 3×5 min", LineKind: stepLineKindTask},
		{Text: "> 注意：显色时间勿超过 15 min，剩余试剂 4°C 保存 7 天", LineKind: stepLineKindQuote},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = InferStepTiming(lines)
	}
}
