package asterdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"unicode/utf8"
)

// ErrPatchTargetGone indicates that a deferred or external patch's target
// region no longer exists in the latest document source.
var ErrPatchTargetGone = errors.New("patch target no longer exists")

// SourceBytePatch describes a minimal byte-range replacement aligned strictly
// to UTF-8 rune boundaries in the base document text.
type SourceBytePatch struct {
	ByteStart   int
	ByteEnd     int
	Replacement string
	BaseSHA256  string
	Origin      string // e.g. "live_calendar", "calendar", "run", "prep_pad", "split_pane", "agent", "fsnotify"
	UndoLabel   string // Passed to Buffer.NameStep, e.g. "调整步骤时长"
}

// SnapPatchRangeToRuneBounds clamps [start, end] to [0, len(text)] and expands
// the interval outward to valid UTF-8 rune boundaries so multi-byte characters
// (CJK, emoji, etc.) are never split into replacement characters (U+FFFD).
func SnapPatchRangeToRuneBounds(text string, start, end int) (int, int) {
	n := len(text)
	if start < 0 {
		start = 0
	} else if start > n {
		start = n
	}
	if end < 0 {
		end = 0
	} else if end > n {
		end = n
	}
	if end < start {
		end = start
	}
	for start > 0 && start < n && !utf8.RuneStart(text[start]) {
		start--
	}
	for end < n && !utf8.RuneStart(text[end]) {
		end++
	}
	if end < start {
		end = start
	}
	return start, end
}

// RebaseOffset remaps a byte offset in a plain string context after replacing
// [patchStart, patchEnd) with replLen bytes.
//
// Offsets at or before patchStart stay put; offsets at or after patchEnd shift
// by replLen - (patchEnd - patchStart); offsets strictly inside the replaced
// range move to the end of the inserted replacement.
func RebaseOffset(pos, patchStart, patchEnd, replLen int) int {
	delta := replLen - (patchEnd - patchStart)
	switch {
	case pos <= patchStart:
		return pos
	case pos >= patchEnd:
		return pos + delta
	default:
		return patchStart + replLen
	}
}

// ComputeMinimalDiffPatch computes the minimal common-prefix/common-suffix
// replacement transforming base into next, guaranteed to align both the removed
// range in base and the replacement range in next to UTF-8 rune boundaries.
//
// Returns (patch, false) when base == next.
func ComputeMinimalDiffPatch(base, next, origin, undoLabel string) (SourceBytePatch, bool) {
	if base == next {
		return SourceBytePatch{}, false
	}
	minLen := len(base)
	if len(next) < minLen {
		minLen = len(next)
	}
	prefix := 0
	for prefix < minLen && base[prefix] == next[prefix] {
		prefix++
	}
	// Back up if the byte-level common prefix landed inside a multi-byte UTF-8
	// sequence in either base or next (e.g. CJK or emoji sharing lead bytes).
	for prefix > 0 && ((prefix < len(base) && !utf8.RuneStart(base[prefix])) || (prefix < len(next) && !utf8.RuneStart(next[prefix]))) {
		prefix--
	}

	oldEnd := len(base)
	newEnd := len(next)
	for oldEnd > prefix && newEnd > prefix && base[oldEnd-1] == next[newEnd-1] {
		oldEnd--
		newEnd--
	}
	// Advance in lockstep if the byte-level common suffix landed inside a
	// multi-byte UTF-8 sequence in either base or next (e.g. two runes sharing
	// trailing continuation bytes).
	for (oldEnd < len(base) && !utf8.RuneStart(base[oldEnd])) || (newEnd < len(next) && !utf8.RuneStart(next[newEnd])) {
		if oldEnd < len(base) {
			oldEnd++
		}
		if newEnd < len(next) {
			newEnd++
		}
	}

	sum := sha256.Sum256([]byte(base))
	return SourceBytePatch{
		ByteStart:   prefix,
		ByteEnd:     oldEnd,
		Replacement: next[prefix:newEnd],
		BaseSHA256:  hex.EncodeToString(sum[:]),
		Origin:      origin,
		UndoLabel:   undoLabel,
	}, true
}

// ApplySourceBytePatch applies patch to base after validating byte bounds.
// Returns ("", false) if the patch range is out of bounds.
func ApplySourceBytePatch(base string, patch SourceBytePatch) (string, bool) {
	if patch.ByteStart < 0 || patch.ByteEnd < patch.ByteStart || patch.ByteEnd > len(base) {
		return "", false
	}
	return base[:patch.ByteStart] + patch.Replacement + base[patch.ByteEnd:], true
}
