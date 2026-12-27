package asterdoc

import (
	"strings"
	"testing"
)

func TestFrontmatterSurgicalPatchPreservesCreatedAtAndUnknownKeys(t *testing.T) {
	orig := strings.Join([]string{
		"---",
		`title: "CAR-T 杀伤实验"`,
		"created_at: 2026-01-15T08:30:00Z",
		"date: 2026-08-01",
		"stage: planned",
		"custom_pi: Dr. Lin",
		"notebook_id: NB-2026-042",
		"---",
		"",
		"# 实验正文",
		"保留全部内容。",
		"",
	}, "\n")

	// 1. SetFrontmatterMetadata (triggered during file rename / status update / date change)
	afterMeta := SetFrontmatterMetadata(orig, "CAR-T 杀伤实验 v2", "2026-08-05", "in_progress")
	for _, want := range []string{
		"created_at: 2026-01-15T08:30:00Z",
		"custom_pi: Dr. Lin",
		"notebook_id: NB-2026-042",
		"CAR-T 杀伤实验 v2",
		"2026-08-05",
		"stage: in_progress",
		"保留全部内容。",
	} {
		if !strings.Contains(afterMeta, want) {
			t.Fatalf("SetFrontmatterMetadata lost/failed %q:\n%s", want, afterMeta)
		}
	}

	// 2. SetFrontmatterStartTime must preserve created_at and custom keys
	afterTime := SetFrontmatterStartTime(afterMeta, "09:30")
	for _, want := range []string{
		"created_at: 2026-01-15T08:30:00Z",
		"custom_pi: Dr. Lin",
		"notebook_id: NB-2026-042",
		"start_time: \"09:30\"",
	} {
		if !strings.Contains(afterTime, want) && !strings.Contains(afterTime, "start_time: 09:30") {
			t.Fatalf("SetFrontmatterStartTime lost/failed %q:\n%s", want, afterTime)
		}
	}

	// 3. SetFrontmatterPlanSnapshot must preserve created_at and custom keys
	afterSnap := SetFrontmatterPlanSnapshot(afterTime, "abcdef0123456789")
	for _, want := range []string{
		"created_at: 2026-01-15T08:30:00Z",
		"custom_pi: Dr. Lin",
		"notebook_id: NB-2026-042",
		"plan_snapshot: abcdef0123456789",
	} {
		if !strings.Contains(afterSnap, want) {
			t.Fatalf("SetFrontmatterPlanSnapshot lost/failed %q:\n%s", want, afterSnap)
		}
	}
}
