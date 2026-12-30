package asterdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"math/rand"
	"testing"
	"unicode/utf8"
)

func TestSurgicalPatchSnapRangeToRuneBounds(t *testing.T) {
	// "a中😀b": a(1) + 中(3: 1..4) + 😀(4: 4..8) + b(1: 8..9)
	s := "a中😀b"
	cases := []struct {
		name      string
		start     int
		end       int
		wantStart int
		wantEnd   int
	}{
		{"ascii_exact", 0, 1, 0, 1},
		{"cjk_exact", 1, 4, 1, 4},
		{"cjk_interior", 2, 3, 1, 4},
		{"emoji_interior", 5, 7, 4, 8},
		{"cross_cjk_emoji_mid", 3, 6, 1, 8},
		{"bof_clamp", -5, 2, 0, 4},
		{"eof_clamp", 6, 99, 4, 9},
		{"inverted_mid_rune", 3, 2, 1, 4},
		{"at_eof", 9, 9, 9, 9},
		{"empty_zero", 0, 0, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotS, gotE := SnapPatchRangeToRuneBounds(s, tc.start, tc.end)
			if gotS != tc.wantStart || gotE != tc.wantEnd {
				t.Fatalf("SnapPatchRangeToRuneBounds(%q, %d, %d) = (%d, %d), want (%d, %d)",
					s, tc.start, tc.end, gotS, gotE, tc.wantStart, tc.wantEnd)
			}
			if !utf8.ValidString(s[gotS:gotE]) {
				t.Fatalf("snapped slice %q is not valid UTF-8", s[gotS:gotE])
			}
		})
	}

	if gs, ge := SnapPatchRangeToRuneBounds("", -1, 5); gs != 0 || ge != 0 {
		t.Fatalf("empty string snap = (%d, %d), want (0, 0)", gs, ge)
	}
}

func TestRebaseOffset(t *testing.T) {
	// Replace [10, 15) (len 5) with replLen 8 (delta +3).
	cases := []struct {
		name     string
		pos      int
		start    int
		end      int
		replLen  int
		wantPos  int
	}{
		{"before_patch", 4, 10, 15, 8, 4},
		{"at_patch_start", 10, 10, 15, 8, 10},
		{"inside_patch_grow", 12, 10, 15, 8, 18},
		{"at_patch_end_grow", 15, 10, 15, 8, 18},
		{"after_patch_grow", 25, 10, 15, 8, 28},
		{"inside_patch_shrink", 12, 10, 15, 2, 12},
		{"after_patch_shrink", 20, 10, 15, 2, 17},
		{"pure_insert_before", 5, 10, 10, 4, 5},
		{"pure_insert_at", 10, 10, 10, 4, 10},
		{"pure_insert_after", 11, 10, 10, 4, 15},
		{"pure_delete_inside", 13, 10, 16, 0, 10},
		{"pure_delete_after", 20, 10, 16, 0, 14},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RebaseOffset(tc.pos, tc.start, tc.end, tc.replLen); got != tc.wantPos {
				t.Fatalf("RebaseOffset(%d, %d, %d, %d) = %d, want %d",
					tc.pos, tc.start, tc.end, tc.replLen, got, tc.wantPos)
			}
		})
	}
}

func TestMinimalDiffPatch(t *testing.T) {
	t.Run("noop", func(t *testing.T) {
		p, ok := ComputeMinimalDiffPatch("你好世界\n", "你好世界\n", "live_calendar", "调整步骤时长")
		if ok {
			t.Fatalf("expected no-op, got %+v", p)
		}
	})

	cases := []struct {
		name string
		base string
		next string
	}{
		{"ascii_middle", "duration: 15m", "duration: 30m"},
		{"bof_insert", "body text", "---\nstage: run\n---\nbody text"},
		{"eof_append", "line1", "line1\nline2\n"},
		{"pure_delete", "abcdef", "af"},
		{"cjk_shared_lead_byte", "实验中", "实验你"},   // E4 B8 AD vs E4 BD A0
		{"cjk_shared_trail_byte", "a\u4e2d", "a\u4f2d"}, // E4 B8 AD vs E4 BC AD
		{"cjk_shared_both_edges", "前缀\u4e2d后缀", "前缀\u4f2d后缀"},
		{"emoji_shared_3_bytes", "😀", "😁"}, // F0 9F 98 80 vs F0 9F 98 81
		{"emoji_in_sentence", "状态 😀 正常", "状态 😁 正常"},
		{"zwj_emoji_change", "组👨‍🔬A", "组👩‍🔬A"},
		{"mixed_crlf_lf", "a\r\nb\r\nc", "a\nb\nc"},
		{"repeated_substring", "aaaa", "aaaaa"},
		{"step_duration_patch", "<step id=\"s1\" duration=\"10m\">\n步骤内容：孵育细胞\n</step>", "<step id=\"s1\" duration=\"25m\">\n步骤内容：孵育细胞\n</step>"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, ok := ComputeMinimalDiffPatch(tc.base, tc.next, "live_calendar", "调整步骤时长")
			if !ok {
				t.Fatalf("expected patch for %q -> %q", tc.base, tc.next)
			}
			wantSum := sha256.Sum256([]byte(tc.base))
			if p.BaseSHA256 != hex.EncodeToString(wantSum[:]) {
				t.Fatalf("BaseSHA256 mismatch: got %s", p.BaseSHA256)
			}
			if p.ByteStart != len(tc.base) && !utf8.RuneStart(tc.base[p.ByteStart]) {
				t.Fatalf("ByteStart %d not on rune boundary in %q", p.ByteStart, tc.base)
			}
			if p.ByteEnd < len(tc.base) && !utf8.RuneStart(tc.base[p.ByteEnd]) {
				t.Fatalf("ByteEnd %d not on rune boundary in %q", p.ByteEnd, tc.base)
			}
			if !utf8.ValidString(p.Replacement) {
				t.Fatalf("Replacement %q is not valid UTF-8", p.Replacement)
			}
			got, applied := ApplySourceBytePatch(tc.base, p)
			if !applied || got != tc.next {
				t.Fatalf("ApplySourceBytePatch got (%q, %v), want (%q, true)", got, applied, tc.next)
			}
		})
	}
}

func TestMinimalDiffPatchProperty(t *testing.T) {
	alphabet := []rune("abc123\n \t中文实验步骤孵育稀释😀😁😂🧪🔬αβμ°℃")
	rng := rand.New(rand.NewSource(20261230))
	randStr := func(maxRunes int) string {
		n := rng.Intn(maxRunes + 1)
		out := make([]rune, n)
		for i := range out {
			out[i] = alphabet[rng.Intn(len(alphabet))]
		}
		return string(out)
	}
	for i := 0; i < 600; i++ {
		base := randStr(24)
		next := base
		switch rng.Intn(3) {
		case 0:
			next = randStr(24)
		case 1:
			rs := []rune(base)
			a := rng.Intn(len(rs) + 1)
			b := rng.Intn(len(rs) + 1)
			if a > b {
				a, b = b, a
			}
			ins := []rune(randStr(8))
			next = string(append(append(rs[:a:a], ins...), rs[b:]...))
		case 2:
			next = base + randStr(6)
		}
		p, ok := ComputeMinimalDiffPatch(base, next, "test", "编辑")
		if base == next {
			if ok {
				t.Fatalf("iter %d: unexpected patch for identical strings", i)
			}
			continue
		}
		if !ok {
			t.Fatalf("iter %d: missing patch for distinct strings", i)
		}
		if p.ByteStart < len(base) && !utf8.RuneStart(base[p.ByteStart]) {
			t.Fatalf("iter %d: ByteStart %d splits rune", i, p.ByteStart)
		}
		if p.ByteEnd < len(base) && !utf8.RuneStart(base[p.ByteEnd]) {
			t.Fatalf("iter %d: ByteEnd %d splits rune", i, p.ByteEnd)
		}
		if !utf8.ValidString(p.Replacement) {
			t.Fatalf("iter %d: invalid UTF-8 replacement %q", i, p.Replacement)
		}
		got, applied := ApplySourceBytePatch(base, p)
		if !applied || got != next {
			t.Fatalf("iter %d: round-trip failed: got %q, want %q", i, got, next)
		}
	}
}

func FuzzSurgicalUTF8Patch(f *testing.F) {
	f.Add("实验步骤 😀\n时长 15m", "实验步骤 😁\n时长 30m", 3, 12)
	f.Add("a\u4e2db", "a\u4f2db", 2, 3)
	f.Add("", "你好", 0, 0)
	f.Add("prefix😀suffix", "prefix🧪suffix", 7, 9)

	f.Fuzz(func(t *testing.T, base, next string, s, e int) {
		if !utf8.ValidString(base) || !utf8.ValidString(next) {
			return
		}
		gs, ge := SnapPatchRangeToRuneBounds(base, s, e)
		if gs < 0 || ge < gs || ge > len(base) {
			t.Fatalf("invalid snapped bounds (%d, %d) for len %d", gs, ge, len(base))
		}
		if !utf8.ValidString(base[gs:ge]) {
			t.Fatalf("snapped slice invalid UTF-8: %q", base[gs:ge])
		}
		p, ok := ComputeMinimalDiffPatch(base, next, "fuzz", "")
		if base == next {
			if ok {
				t.Fatalf("expected no-op patch")
			}
			return
		}
		if !ok {
			t.Fatalf("expected patch")
		}
		if p.ByteStart < len(base) && !utf8.RuneStart(base[p.ByteStart]) {
			t.Fatalf("ByteStart %d not rune start", p.ByteStart)
		}
		if p.ByteEnd < len(base) && !utf8.RuneStart(base[p.ByteEnd]) {
			t.Fatalf("ByteEnd %d not rune start", p.ByteEnd)
		}
		if !utf8.ValidString(p.Replacement) {
			t.Fatalf("Replacement invalid UTF-8")
		}
		got, applied := ApplySourceBytePatch(base, p)
		if !applied || got != next {
			t.Fatalf("round-trip mismatch")
		}
	})
}
