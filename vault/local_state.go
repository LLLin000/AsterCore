package vault

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LLLin000/astercore/asterdoc"
)

const (
	PinKindFile   = "file"
	PinKindFolder = "folder"
	PinKindBox    = "box"
	PinKindTool   = "tool"
)

// HomePinStatus describes the live resolution state of a pinned Home entry.
type HomePinStatus string

const (
	PinStatusActive   HomePinStatus = "active"
	PinStatusTrashed  HomePinStatus = "trashed"
	PinStatusMissing  HomePinStatus = "missing"
	PinStatusDegraded HomePinStatus = "degraded"
)

// HomePin is a machine-local quick-access bookmark stored inside `.asterlab/local.json`.
type HomePin struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"` // "file" | "folder" | "box" | "tool"
	Target        string `json:"target"`
	SubTarget     string `json:"subTarget,omitempty"`
	LabelOverride string `json:"labelOverride,omitempty"`
}

// LocalMachineState keeps machine-specific paths and HomePins isolated from
// syncable `.asterlab/config.json` so cloud-syncing a Vault never overwrites another device's path.
type LocalMachineState struct {
	VaultPath      string    `json:"vaultPath,omitempty"`
	LastProjectDir string    `json:"lastProjectDir,omitempty"`
	HomePins       []HomePin `json:"homePins,omitempty"`
}

// ResolvedHomePin is the live UI-ready projection of a HomePin after inspecting
// the Vault filesystem, trash, pantry boxes, and known tools.
type ResolvedHomePin struct {
	Pin               HomePin
	DisplayLabel      string
	Status            HomePinStatus
	StatusHint        string
	TrashName         string
	CanRestore        bool
	Removable         bool
	FallbackTool      string
	FallbackSubTarget string
}

// PinResolveOptions provides optional live lookups (e.g. from tools.Workspace)
// when resolving box or tool pins outside disk fallback.
type PinResolveOptions struct {
	BoxNameLookup func(boxID string) (name string, ok bool)
	ToolKnown     func(toolID, subTarget string) (label string, knownTool bool, knownSub bool)
}

var writeLocalStateFile = asterdoc.WriteFileAtomic

func normalizePinRelPath(p string) string {
	s := filepath.ToSlash(strings.TrimSpace(p))
	return strings.Trim(s, "/")
}

func normalizeHomePin(pin HomePin) HomePin {
	pin.ID = strings.TrimSpace(pin.ID)
	pin.Kind = strings.ToLower(strings.TrimSpace(pin.Kind))
	pin.SubTarget = strings.TrimSpace(pin.SubTarget)
	pin.LabelOverride = strings.TrimSpace(pin.LabelOverride)
	switch pin.Kind {
	case PinKindFile, PinKindFolder:
		pin.Target = normalizePinRelPath(pin.Target)
	case PinKindTool:
		pin.Target = strings.ToLower(strings.TrimSpace(pin.Target))
	default:
		pin.Target = strings.TrimSpace(pin.Target)
	}
	return pin
}

func cloneHomePins(pins []HomePin) []HomePin {
	if len(pins) == 0 {
		return nil
	}
	out := make([]HomePin, len(pins))
	copy(out, pins)
	return out
}

func nextUniquePinID(existing []HomePin) string {
	used := make(map[string]bool, len(existing))
	for _, p := range existing {
		if p.ID != "" {
			used[p.ID] = true
		}
	}
	base := time.Now().UnixNano()
	for i := 0; ; i++ {
		cand := fmt.Sprintf("pin-%d-%d", base, i)
		if !used[cand] {
			return cand
		}
	}
}

func (v *Vault) loadLocalState() (LocalMachineState, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return LocalMachineState{}, fmt.Errorf("vault root is empty")
	}
	data, err := os.ReadFile(v.systemPath(LocalFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return LocalMachineState{}, nil
		}
		return LocalMachineState{}, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return LocalMachineState{}, nil
	}
	var lm LocalMachineState
	if err := json.Unmarshal(data, &lm); err != nil {
		return LocalMachineState{}, err
	}
	return lm, nil
}

func (v *Vault) updateLocalState(fn func(*LocalMachineState)) error {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return fmt.Errorf("vault root is empty")
	}
	v.localMu.Lock()
	defer v.localMu.Unlock()

	lm, err := v.loadLocalState()
	if err != nil {
		return err
	}
	if fn != nil {
		fn(&lm)
	}
	data, err := json.MarshalIndent(lm, "", "  ")
	if err != nil {
		return err
	}
	return writeLocalStateFile(v.systemPath(LocalFileName), data)
}

// LoadHomePins returns the machine-local HomePins stored in `.asterlab/local.json`.
func (v *Vault) LoadHomePins() ([]HomePin, error) {
	if v == nil {
		return nil, fmt.Errorf("vault is nil")
	}
	v.localMu.Lock()
	defer v.localMu.Unlock()

	lm, err := v.loadLocalState()
	if err != nil {
		return nil, err
	}
	return cloneHomePins(lm.HomePins), nil
}

// SaveHomePins atomically replaces HomePins inside `.asterlab/local.json` while
// preserving VaultPath and LastProjectDir.
func (v *Vault) SaveHomePins(pins []HomePin) error {
	normalized := make([]HomePin, 0, len(pins))
	for _, p := range pins {
		np := normalizeHomePin(p)
		if np.Kind == "" || (np.Target == "" && np.SubTarget == "") {
			continue
		}
		if np.ID == "" {
			np.ID = nextUniquePinID(normalized)
		}
		normalized = append(normalized, np)
	}
	return v.updateLocalState(func(lm *LocalMachineState) {
		lm.HomePins = normalized
	})
}

// AddHomePin appends a pin to `.asterlab/local.json` (deduplicating by kind+target+subTarget).
func (v *Vault) AddHomePin(pin HomePin) (HomePin, error) {
	np := normalizeHomePin(pin)
	if np.Kind == "" {
		return HomePin{}, fmt.Errorf("pin kind cannot be empty")
	}
	if np.Target == "" && np.SubTarget == "" {
		return HomePin{}, fmt.Errorf("pin target cannot be empty")
	}
	var saved HomePin
	err := v.updateLocalState(func(lm *LocalMachineState) {
		for i := range lm.HomePins {
			cur := normalizeHomePin(lm.HomePins[i])
			if cur.Kind == np.Kind && cur.Target == np.Target && cur.SubTarget == np.SubTarget {
				if np.LabelOverride != "" {
					lm.HomePins[i].LabelOverride = np.LabelOverride
				}
				saved = lm.HomePins[i]
				return
			}
		}
		if np.ID == "" {
			np.ID = nextUniquePinID(lm.HomePins)
		}
		lm.HomePins = append(lm.HomePins, np)
		saved = np
	})
	if err != nil {
		return HomePin{}, err
	}
	return saved, nil
}

// RemoveHomePin removes a pin by ID from `.asterlab/local.json`.
func (v *Vault) RemoveHomePin(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	return v.updateLocalState(func(lm *LocalMachineState) {
		kept := make([]HomePin, 0, len(lm.HomePins))
		for _, p := range lm.HomePins {
			if p.ID == id {
				continue
			}
			kept = append(kept, p)
		}
		lm.HomePins = kept
	})
}

// UpdateHomePinLabel sets or clears (when labelOverride == "") a pin's custom label.
func (v *Vault) UpdateHomePinLabel(id, labelOverride string) error {
	id = strings.TrimSpace(id)
	labelOverride = strings.TrimSpace(labelOverride)
	found := false
	err := v.updateLocalState(func(lm *LocalMachineState) {
		for i := range lm.HomePins {
			if lm.HomePins[i].ID == id {
				lm.HomePins[i].LabelOverride = labelOverride
				found = true
				return
			}
		}
	})
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("home pin %q not found", id)
	}
	return nil
}

// ReorderHomePins orders HomePins according to orderedIDs, keeping any unlisted
// pins in their original relative order at the end.
func (v *Vault) ReorderHomePins(orderedIDs []string) error {
	return v.updateLocalState(func(lm *LocalMachineState) {
		if len(lm.HomePins) <= 1 {
			return
		}
		byID := make(map[string]HomePin, len(lm.HomePins))
		for _, p := range lm.HomePins {
			byID[p.ID] = p
		}
		reordered := make([]HomePin, 0, len(lm.HomePins))
		seen := make(map[string]bool, len(lm.HomePins))
		for _, id := range orderedIDs {
			if p, ok := byID[id]; ok && !seen[id] {
				reordered = append(reordered, p)
				seen[id] = true
			}
		}
		for _, p := range lm.HomePins {
			if !seen[p.ID] {
				reordered = append(reordered, p)
			}
		}
		lm.HomePins = reordered
	})
}

// MoveHomePin shifts pin id by delta positions (-1 = up, +1 = down).
func (v *Vault) MoveHomePin(id string, delta int) error {
	if delta == 0 {
		return nil
	}
	return v.updateLocalState(func(lm *LocalMachineState) {
		idx := -1
		for i, p := range lm.HomePins {
			if p.ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			return
		}
		next := idx + delta
		if next < 0 {
			next = 0
		}
		if next >= len(lm.HomePins) {
			next = len(lm.HomePins) - 1
		}
		if next == idx {
			return
		}
		item := lm.HomePins[idx]
		without := append([]HomePin(nil), lm.HomePins[:idx]...)
		without = append(without, lm.HomePins[idx+1:]...)
		rebuilt := make([]HomePin, 0, len(lm.HomePins))
		rebuilt = append(rebuilt, without[:next]...)
		rebuilt = append(rebuilt, item)
		rebuilt = append(rebuilt, without[next:]...)
		lm.HomePins = rebuilt
	})
}

func (v *Vault) rewriteHomePinsPrefix(oldRel, newRel string) (int, error) {
	oldNorm := normalizePinRelPath(oldRel)
	newNorm := normalizePinRelPath(newRel)
	if oldNorm == "" || newNorm == "" || oldNorm == newNorm {
		return 0, nil
	}
	changed := 0
	err := v.updateLocalState(func(lm *LocalMachineState) {
		for i := range lm.HomePins {
			p := &lm.HomePins[i]
			if p.Kind != PinKindFile && p.Kind != PinKindFolder {
				continue
			}
			tNorm := normalizePinRelPath(p.Target)
			if tNorm == oldNorm {
				p.Target = newNorm
				changed++
			} else if strings.HasPrefix(tNorm, oldNorm+"/") {
				p.Target = newNorm + strings.TrimPrefix(tNorm, oldNorm)
				changed++
			}
		}
	})
	return changed, err
}

func (v *Vault) findTrashMatch(rel string) (TrashItem, bool) {
	relNorm := normalizePinRelPath(rel)
	if relNorm == "" {
		return TrashItem{}, false
	}
	for _, it := range v.ListTrash() {
		origNorm := normalizePinRelPath(it.OrigRel)
		if origNorm == "" {
			continue
		}
		if relNorm == origNorm || strings.HasPrefix(relNorm, origNorm+"/") {
			return it, true
		}
	}
	return TrashItem{}, false
}

func (v *Vault) lookupBoxNameFromDisk(boxID string) (string, bool) {
	if v == nil || strings.TrimSpace(boxID) == "" {
		return "", false
	}
	jsonlPath := v.systemPath("pantry.jsonl")
	raw, err := os.ReadFile(jsonlPath)
	if err == nil {
		sc := bufio.NewScanner(bytes.NewReader(raw))
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			var rec struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			if json.Unmarshal(line, &rec) == nil && rec.Type == "box" && rec.ID == boxID {
				return rec.Name, true
			}
		}
	}
	// Fallback to legacy pantry_boxes.json if present.
	if legacyRaw, err := os.ReadFile(v.systemPath("pantry_boxes.json")); err == nil {
		var boxes []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if json.Unmarshal(legacyRaw, &boxes) == nil {
			for _, b := range boxes {
				if b.ID == boxID {
					return b.Name, true
				}
			}
		}
	}
	return "", false
}

func defaultToolDisplayLabel(toolID, subTarget string) (label string, knownTool bool, knownSub bool) {
	t := strings.ToLower(strings.TrimSpace(toolID))
	sub := strings.TrimSpace(subTarget)
	switch t {
	case "pantry":
		switch strings.ToLower(sub) {
		case "", "shelf":
			return "试剂货架", true, true
		case "table":
			return "试剂台账", true, true
		case "boxes":
			return "冻存盒", true, true
		case "vivarium":
			return "动物房", true, true
		default:
			return "储藏室", true, false
		}
	case "plate":
		if sub == "" {
			return "孔板速排", true, true
		}
		switch strings.ToLower(sub) {
		case "plate-6", "plate-12", "plate-24", "plate-48", "plate-96", "plate-384", "rack-8":
			return "孔板速排", true, true
		default:
			return "孔板速排", true, false
		}
	case "dilution":
		switch strings.ToLower(sub) {
		case "", "molar", "dilution", "cell", "seeding", "mastermix", "pcr", "0", "1", "2", "3":
			return "实验台速算", true, true
		default:
			return "实验台速算", true, false
		}
	case "sop":
		if sub == "" {
			return "参考示例", true, true
		}
		return "参考示例", true, true
	default:
		return "", false, false
	}
}

// ResolveHomePin resolves live display label and lifecycle status for pin without
// mutating persisted local.json state.
func (v *Vault) ResolveHomePin(pin HomePin, opts *PinResolveOptions) ResolvedHomePin {
	np := normalizeHomePin(pin)
	hasOverride := np.LabelOverride != ""
	pickLabel := func(live string) string {
		if hasOverride {
			return np.LabelOverride
		}
		return live
	}

	switch np.Kind {
	case PinKindFile:
		rel := np.Target
		abs := v.AbsPath(rel)
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			fe := v.inspectFileEntry(abs, rel, v.RelPath(filepath.Dir(abs)))
			live := strings.TrimSpace(fe.Title)
			if live == "" {
				live = fe.Name
			}
			return ResolvedHomePin{
				Pin:          np,
				DisplayLabel: pickLabel(live),
				Status:       PinStatusActive,
			}
		}
		fallback := strings.TrimSuffix(filepath.Base(filepath.FromSlash(rel)), filepath.Ext(rel))
		if fallback == "" || fallback == "." {
			fallback = rel
		}
		if tr, ok := v.findTrashMatch(rel); ok {
			return ResolvedHomePin{
				Pin:          np,
				DisplayLabel: pickLabel(fallback),
				Status:       PinStatusTrashed,
				StatusHint:   "已移入回收站（可恢复/移除）",
				TrashName:    tr.TrashName,
				CanRestore:   true,
				Removable:    true,
			}
		}
		return ResolvedHomePin{
			Pin:          np,
			DisplayLabel: pickLabel(fallback),
			Status:       PinStatusMissing,
			StatusHint:   "目标文件不存在（可能已被外部删除或同步移除）",
			Removable:    true,
		}

	case PinKindFolder:
		rel := np.Target
		abs := v.AbsPath(rel)
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			live := filepath.Base(filepath.FromSlash(rel))
			if live == "" || live == "." {
				live = rel
			}
			return ResolvedHomePin{
				Pin:          np,
				DisplayLabel: pickLabel(live),
				Status:       PinStatusActive,
			}
		}
		fallback := filepath.Base(filepath.FromSlash(rel))
		if fallback == "" || fallback == "." {
			fallback = rel
		}
		if tr, ok := v.findTrashMatch(rel); ok {
			return ResolvedHomePin{
				Pin:          np,
				DisplayLabel: pickLabel(fallback),
				Status:       PinStatusTrashed,
				StatusHint:   "已移入回收站（可恢复/移除）",
				TrashName:    tr.TrashName,
				CanRestore:   true,
				Removable:    true,
			}
		}
		return ResolvedHomePin{
			Pin:          np,
			DisplayLabel: pickLabel(fallback),
			Status:       PinStatusMissing,
			StatusHint:   "目标文件夹不存在（可能已被外部删除或同步移除）",
			Removable:    true,
		}

	case PinKindBox:
		boxID := np.SubTarget
		if boxID == "" {
			boxID = np.Target
		}
		if strings.HasPrefix(boxID, "box:") {
			boxID = strings.TrimPrefix(boxID, "box:")
		}
		if at := strings.Index(boxID, "@"); at >= 0 {
			boxID = boxID[:at]
		}
		var boxName string
		var ok bool
		if opts != nil && opts.BoxNameLookup != nil {
			boxName, ok = opts.BoxNameLookup(boxID)
		} else {
			boxName, ok = v.lookupBoxNameFromDisk(boxID)
		}
		if ok {
			if strings.TrimSpace(boxName) == "" {
				boxName = boxID
			}
			return ResolvedHomePin{
				Pin:          np,
				DisplayLabel: pickLabel(boxName),
				Status:       PinStatusActive,
			}
		}
		fallback := "已删除的冻存盒"
		if boxID != "" {
			fallback = boxID + "（已删除）"
		}
		return ResolvedHomePin{
			Pin:          np,
			DisplayLabel: pickLabel(fallback),
			Status:       PinStatusMissing,
			StatusHint:   "冻存盒已删除（可打开储藏室或移除）",
			Removable:    true,
			FallbackTool: "pantry",
		}

	case PinKindTool:
		toolID := strings.ToLower(strings.TrimSpace(np.Target))
		sub := strings.TrimSpace(np.SubTarget)
		if toolID == "pantry" && strings.HasPrefix(sub, "box:") {
			boxPin := np
			boxPin.Kind = PinKindBox
			res := v.ResolveHomePin(boxPin, opts)
			res.Pin = np
			return res
		}
		var live string
		var knownTool, knownSub bool
		if opts != nil && opts.ToolKnown != nil {
			live, knownTool, knownSub = opts.ToolKnown(toolID, sub)
		} else {
			live, knownTool, knownSub = defaultToolDisplayLabel(toolID, sub)
		}
		if !knownTool {
			fallback := toolID
			if fallback == "" {
				fallback = "未知工具"
			}
			return ResolvedHomePin{
				Pin:          np,
				DisplayLabel: pickLabel(fallback),
				Status:       PinStatusDegraded,
				StatusHint:   "未知工具，已安全降级到工作台",
				Removable:    true,
				FallbackTool: "pantry",
			}
		}
		if !knownSub {
			return ResolvedHomePin{
				Pin:               np,
				DisplayLabel:      pickLabel(live),
				Status:            PinStatusDegraded,
				StatusHint:        "未知子视图，已安全降级到工具根视图",
				Removable:         true,
				FallbackTool:      toolID,
				FallbackSubTarget: "",
			}
		}
		return ResolvedHomePin{
			Pin:          np,
			DisplayLabel: pickLabel(live),
			Status:       PinStatusActive,
		}

	default:
		fallback := np.Target
		if fallback == "" {
			fallback = "未知书签"
		}
		return ResolvedHomePin{
			Pin:          np,
			DisplayLabel: pickLabel(fallback),
			Status:       PinStatusDegraded,
			StatusHint:   "未知书签类型，已安全降级到工作台",
			Removable:    true,
			FallbackTool: "pantry",
		}
	}
}

// ResolveHomePins loads and resolves all HomePins in `.asterlab/local.json`.
func (v *Vault) ResolveHomePins(opts *PinResolveOptions) ([]ResolvedHomePin, error) {
	pins, err := v.LoadHomePins()
	if err != nil {
		return nil, err
	}
	out := make([]ResolvedHomePin, len(pins))
	for i, p := range pins {
		out[i] = v.ResolveHomePin(p, opts)
	}
	return out, nil
}
