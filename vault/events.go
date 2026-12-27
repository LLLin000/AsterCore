package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterCore/asterdoc"
)

// EventKind identifies a Vault filesystem lifecycle event.
type EventKind string

const (
	EventCreate EventKind = "create"
	EventModify EventKind = "modify"
	EventRename EventKind = "rename"
	EventDelete EventKind = "delete"
)

// VaultEvent describes a change to a tracked file or folder inside the Vault.
type VaultEvent struct {
	Kind    EventKind
	RelPath string
	OldPath string
	At      time.Time
}

// EventBus implements an Obsidian-style publish/subscribe bus for Vault changes.
type EventBus struct {
	mu   sync.RWMutex
	seq  int
	subs map[int]func(VaultEvent)
}

// Subscribe registers a listener and returns an unsubscribe closure.
func (b *EventBus) Subscribe(fn func(VaultEvent)) func() {
	if b == nil || fn == nil {
		return func() {}
	}
	b.mu.Lock()
	b.seq++
	id := b.seq
	if b.subs == nil {
		b.subs = map[int]func(VaultEvent){}
	}
	b.subs[id] = fn
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

// Emit broadcasts ev synchronously to registered subscribers.
func (b *EventBus) Emit(ev VaultEvent) {
	if b == nil {
		return
	}
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	b.mu.RLock()
	fns := make([]func(VaultEvent), 0, len(b.subs))
	for _, fn := range b.subs {
		fns = append(fns, fn)
	}
	b.mu.RUnlock()
	for _, fn := range fns {
		fn(ev)
	}
}

// SnapshotMeta records one File Recovery snapshot inside `.asterlab/snapshots/`.
type SnapshotMeta struct {
	ID        string    `json:"id"`
	RelPath   string    `json:"relPath"`
	CreatedAt time.Time `json:"createdAt"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
}

const (
	SnapshotsDirName      = "snapshots"
	maxSnapshotsPerFile   = 20
	defaultSnapshotMinGap = 2 * time.Minute
)

// RecordSnapshot saves a deduplicated point-in-time recovery snapshot of relPath
// inside `.asterlab/snapshots/`, throttling repeated writes unless force is true.
func (v *Vault) RecordSnapshot(relPath, content string, force bool) error {
	if v == nil || strings.TrimSpace(relPath) == "" || strings.TrimSpace(content) == "" {
		return nil
	}
	sumBytes := sha256.Sum256([]byte(content))
	sum := hex.EncodeToString(sumBytes[:])
	dir := v.snapshotDirFor(relPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	existing := v.ListSnapshots(relPath)
	if len(existing) > 0 {
		latest := existing[0]
		if latest.SHA256 == sum {
			return nil
		}
		if !force && time.Since(latest.CreatedAt) < defaultSnapshotMinGap {
			return nil
		}
	}
	id := fmt.Sprintf("%s_%s", time.Now().Format("20060102-150405"), sum[:8])
	snapPath := filepath.Join(dir, id+".md")
	if err := asterdoc.WriteFileAtomic(snapPath, []byte(content)); err != nil {
		return err
	}
	meta := SnapshotMeta{
		ID:        id,
		RelPath:   relPath,
		CreatedAt: time.Now(),
		Size:      int64(len(content)),
		SHA256:    sum,
	}
	metaBytes, _ := json.Marshal(meta)
	_ = asterdoc.WriteFileAtomic(filepath.Join(dir, id+".json"), metaBytes)

	// Prune old snapshots beyond retention limit.
	updated := v.ListSnapshots(relPath)
	for i := maxSnapshotsPerFile; i < len(updated); i++ {
		_ = os.Remove(filepath.Join(dir, updated[i].ID+".md"))
		_ = os.Remove(filepath.Join(dir, updated[i].ID+".json"))
	}
	return nil
}

// ListSnapshots returns all recovery snapshots for relPath, newest first.
func (v *Vault) ListSnapshots(relPath string) []SnapshotMeta {
	if v == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	dir := v.snapshotDirFor(relPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []SnapshotMeta
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var m SnapshotMeta
		if json.Unmarshal(raw, &m) == nil && m.ID != "" {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// ReadSnapshot loads the saved source of snapshotID for relPath.
func (v *Vault) ReadSnapshot(relPath, snapshotID string) (string, error) {
	if v == nil || relPath == "" || snapshotID == "" {
		return "", os.ErrInvalid
	}
	p := filepath.Join(v.snapshotDirFor(relPath), filepath.Base(snapshotID)+".md")
	raw, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (v *Vault) snapshotDirFor(relPath string) string {
	h := sha256.Sum256([]byte(filepath.ToSlash(strings.TrimSpace(relPath))))
	return v.systemPath(SnapshotsDirName, hex.EncodeToString(h[:8]))
}

type vaultWikiMatch struct {
	start  int
	end    int
	target string
	anchor string // includes leading '#' if present
	alias  string // includes leading '|' if present
}

// scanVaultWikiLinks finds all [[target#anchor|alias]] spans, supporting single ']'
// inside note names and aliases (e.g. [[GelMA+10% (Batch #2) [final] & pH7.4]]
// and [[file [v2]|Alias [1]]]) while stopping at "]]".
func scanVaultWikiLinks(source string) []vaultWikiMatch {
	var out []vaultWikiMatch
	n := len(source)
	for i := 0; i+3 < n; {
		if source[i] != '[' || source[i+1] != '[' {
			i++
			continue
		}
		contentStart := i + 2
		nested := 0
		contentEnd := -1
		closeEnd := -1
		fallbackContentEnd := -1
		fallbackCloseEnd := -1
		for j := contentStart; j < n; {
			ch := source[j]
			if ch == '\r' || ch == '\n' {
				break
			}
			if ch == '[' {
				if j+1 < n && source[j+1] == '[' {
					break
				}
				nested++
				j++
				continue
			}
			if ch == ']' {
				if nested > 0 {
					if j+2 < n && source[j+1] == ']' && source[j+2] == ']' {
						contentEnd = j + 1
						closeEnd = j + 3
						break
					}
					if j+1 < n && source[j+1] == ']' && fallbackContentEnd < 0 {
						fallbackContentEnd = j
						fallbackCloseEnd = j + 2
					}
					nested--
					j++
					continue
				}
				if j+1 < n && source[j+1] == ']' {
					contentEnd = j
					closeEnd = j + 2
					break
				}
				j++
				continue
			}
			j++
		}
		if contentEnd < 0 && fallbackContentEnd >= 0 {
			contentEnd = fallbackContentEnd
			closeEnd = fallbackCloseEnd
		}
		if contentEnd <= contentStart {
			i += 2
			continue
		}
		body := source[contentStart:contentEnd]
		left, alias := body, ""
		if pipeIdx := strings.IndexByte(body, '|'); pipeIdx >= 0 {
			left = body[:pipeIdx]
			alias = body[pipeIdx:]
		}
		target, anchor := left, ""
		if hashIdx := findWikiAnchorHash(left); hashIdx >= 0 {
			target = left[:hashIdx]
			anchor = left[hashIdx:]
		}
		out = append(out, vaultWikiMatch{
			start:  i,
			end:    closeEnd,
			target: target,
			anchor: anchor,
			alias:  alias,
		})
		i = closeEnd
	}
	return out
}

// findWikiAnchorHash finds the '#' introducing an Obsidian heading/block anchor
// (e.g. "Note#Heading" or "Note [v2]#Section [A]"), ignoring literal '#' tokens
// inside filenames such as "GelMA+10% (Batch #2) [final] & pH7.4".
func findWikiAnchorHash(left string) int {
	parenDepth := 0
	bracketDepth := 0
	for i := 0; i < len(left); i++ {
		switch left[i] {
		case '(':
			parenDepth++
		case ')':
			if parenDepth > 0 {
				parenDepth--
			}
		case '[':
			bracketDepth++
		case ']':
			if bracketDepth > 0 {
				bracketDepth--
			}
		case '#':
			if i > 0 && parenDepth == 0 && bracketDepth == 0 && left[i-1] != ' ' && left[i-1] != '\t' {
				return i
			}
		}
	}
	return -1
}

// ExtractWikiLinks returns normalized target note names/paths referenced via [[...]].
func ExtractWikiLinks(source string) []string {
	matches := scanVaultWikiLinks(source)
	if len(matches) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		target := strings.TrimSpace(m.target)
		if target == "" || seen[target] {
			continue
		}
		seen[target] = true
		out = append(out, target)
	}
	return out
}

// RewriteWikiAndRepeatLinks updates cross-file references (`[[old]]` and `repeat_of`)
// across all vault `.md` files whenever a file is renamed or moved.
func (v *Vault) RewriteWikiAndRepeatLinks(oldRel, newRel string) (int, error) {
	if v == nil || oldRel == "" || newRel == "" || oldRel == newRel {
		return 0, nil
	}
	oldBase := trimNoteExt(filepath.Base(oldRel))
	newBase := trimNoteExt(filepath.Base(newRel))
	oldRelNoExt := trimNoteExt(filepath.ToSlash(oldRel))
	newRelNoExt := trimNoteExt(filepath.ToSlash(newRel))

	_, files, err := v.ScanTree()
	if err != nil {
		return 0, err
	}
	updatedCount := 0
	for _, f := range files {
		if f.IsAsset {
			continue
		}
		rawBytes, rErr := os.ReadFile(f.AbsPath)
		if rErr != nil {
			continue
		}
		orig := string(rawBytes)
		next := orig
		if matches := scanVaultWikiLinks(orig); len(matches) > 0 {
			var b strings.Builder
			last := 0
			changed := false
			for _, m := range matches {
				tgt := strings.TrimSpace(m.target)
				tgtNorm := trimNoteExt(filepath.ToSlash(tgt))
				var replaced string
				switch {
				case tgtNorm == oldRelNoExt || tgt == oldRel:
					replaced = newRelNoExt
				case oldBase != newBase && strings.EqualFold(tgtNorm, oldBase):
					replaced = newBase
				}
				if replaced != "" {
					if !changed {
						b.Grow(len(orig))
						changed = true
					}
					b.WriteString(orig[last:m.start])
					b.WriteString("[[")
					b.WriteString(replaced)
					b.WriteString(m.anchor)
					b.WriteString(m.alias)
					b.WriteString("]]")
					last = m.end
				}
			}
			if changed {
				b.WriteString(orig[last:])
				next = b.String()
			}
		}
		if fm, _, hasFM := asterdoc.ScanFrontmatter(next); hasFM && fm.RepeatOf != "" {
			if fm.RepeatOf == oldRel || fm.RepeatOf == oldRelNoExt || (oldBase != newBase && fm.RepeatOf == oldBase) {
				next = strings.Replace(next, "repeat_of: "+fm.RepeatOf, "repeat_of: "+newRelNoExt, 1)
			}
		}
		if next != orig {
			if asterdoc.WriteFileAtomic(f.AbsPath, []byte(next)) == nil {
				updatedCount++
				if v.Events != nil {
					v.Events.Emit(VaultEvent{Kind: EventModify, RelPath: f.RelPath})
				}
			}
		}
	}
	return updatedCount, nil
}
