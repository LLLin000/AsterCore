package vault

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHomePinsCRUDReorderAndLabelResolution(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v.Config.LastProjectDir = "ProjA"
	if err := v.SaveConfig(); err != nil {
		t.Fatal(err)
	}

	if _, err := v.CreateFolder("", "ProjA"); err != nil {
		t.Fatal(err)
	}
	exp, err := v.CreateExperiment("ProjA", "细胞增殖实验", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}

	pFile, err := v.AddHomePin(HomePin{Kind: PinKindFile, Target: exp.RelPath})
	if err != nil {
		t.Fatalf("AddHomePin file: %v", err)
	}
	pFolder, err := v.AddHomePin(HomePin{Kind: PinKindFolder, Target: "ProjA"})
	if err != nil {
		t.Fatalf("AddHomePin folder: %v", err)
	}
	pTool, err := v.AddHomePin(HomePin{Kind: PinKindTool, Target: "sop"})
	if err != nil {
		t.Fatalf("AddHomePin tool: %v", err)
	}

	// Deduplication check
	dup, err := v.AddHomePin(HomePin{Kind: PinKindFile, Target: "/" + exp.RelPath + "/"})
	if err != nil {
		t.Fatal(err)
	}
	if dup.ID != pFile.ID {
		t.Fatalf("expected deduplicated pin ID %q, got %q", pFile.ID, dup.ID)
	}

	// SaveHomePins must NOT wipe VaultPath / LastProjectDir in local.json
	rawLocal, err := os.ReadFile(v.systemPath(LocalFileName))
	if err != nil {
		t.Fatal(err)
	}
	var lm LocalMachineState
	if err := json.Unmarshal(rawLocal, &lm); err != nil {
		t.Fatal(err)
	}
	if lm.VaultPath != v.Root || lm.LastProjectDir != "ProjA" {
		t.Fatalf("local.json lost machine paths after AddHomePin: %+v", lm)
	}

	// Default display label resolves dynamically from live target title;
	// LabelOverride takes precedence when set and reverts when cleared.
	resFile := v.ResolveHomePin(pFile, nil)
	if resFile.Status != PinStatusActive || resFile.DisplayLabel != "细胞增殖实验" {
		t.Fatalf("unexpected file resolution: %+v", resFile)
	}
	resTool := v.ResolveHomePin(pTool, nil)
	if resTool.Status != PinStatusActive || resTool.DisplayLabel != "参考示例" {
		t.Fatalf("expected ToolSOP display label 参考示例, got %+v", resTool)
	}
	if err := v.UpdateHomePinLabel(pFile.ID, "我的置顶实验"); err != nil {
		t.Fatal(err)
	}
	pins, err := v.LoadHomePins()
	if err != nil {
		t.Fatal(err)
	}
	resCustom := v.ResolveHomePin(pins[0], nil)
	if resCustom.DisplayLabel != "我的置顶实验" {
		t.Fatalf("expected LabelOverride, got %q", resCustom.DisplayLabel)
	}
	if err := v.UpdateHomePinLabel(pFile.ID, ""); err != nil {
		t.Fatal(err)
	}

	// Reorder + MoveHomePin
	if err := v.ReorderHomePins([]string{pTool.ID, pFolder.ID, pFile.ID}); err != nil {
		t.Fatal(err)
	}
	pins, _ = v.LoadHomePins()
	if len(pins) != 3 || pins[0].ID != pTool.ID || pins[1].ID != pFolder.ID || pins[2].ID != pFile.ID {
		t.Fatalf("unexpected reorder result: %+v", pins)
	}
	if err := v.MoveHomePin(pFile.ID, -1); err != nil {
		t.Fatal(err)
	}
	pins, _ = v.LoadHomePins()
	if pins[1].ID != pFile.ID {
		t.Fatalf("expected pFile moved up to index 1, got %+v", pins)
	}

	// Remove
	if err := v.RemoveHomePin(pFolder.ID); err != nil {
		t.Fatal(err)
	}
	pins, _ = v.LoadHomePins()
	if len(pins) != 2 {
		t.Fatalf("expected 2 pins after remove, got %d", len(pins))
	}
}

// Lifecycle #1: File rename updates HomePin.Target and live resolved display label.
func TestHomePinsLifecycle_FileRename(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateFolder("", "Biofilm"); err != nil {
		t.Fatal(err)
	}
	exp, err := v.CreateExperiment("Biofilm", "旧实验名", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}
	pinDefault, err := v.AddHomePin(HomePin{Kind: PinKindFile, Target: exp.RelPath})
	if err != nil {
		t.Fatal(err)
	}
	pinCustom, err := v.AddHomePin(HomePin{Kind: PinKindFile, Target: exp.RelPath, ID: "custom-copy", LabelOverride: "自定义别名"})
	if err != nil {
		t.Fatal(err)
	}
	// Save both explicitly so both stay tracked for same target.
	if err := v.SaveHomePins([]HomePin{pinDefault, pinCustom}); err != nil {
		t.Fatal(err)
	}

	newRel, err := v.Rename(exp.RelPath, "新实验名")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if newRel != "Biofilm/新实验名.asterml" {
		t.Fatalf("unexpected newRel: %q", newRel)
	}
	resolved, err := v.ResolveHomePins(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != 2 {
		t.Fatalf("expected 2 resolved pins, got %d", len(resolved))
	}
	if resolved[0].Pin.Target != newRel || resolved[0].Status != PinStatusActive || resolved[0].DisplayLabel != "新实验名" {
		t.Fatalf("default-label pin did not track rename: %+v", resolved[0])
	}
	if resolved[1].Pin.Target != newRel || resolved[1].DisplayLabel != "自定义别名" {
		t.Fatalf("override-label pin lost target or override: %+v", resolved[1])
	}
}

// Lifecycle #2: File move across directories updates HomePin.Target.
func TestHomePinsLifecycle_FileMove(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateFolder("", "Inbox"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateFolder("", "Archive"); err != nil {
		t.Fatal(err)
	}
	exp, err := v.CreateExperiment("Inbox", "迁移测试", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := v.AddHomePin(HomePin{Kind: PinKindFile, Target: exp.RelPath})
	if err != nil {
		t.Fatal(err)
	}

	movedRel, err := v.Move(exp.RelPath, "Archive")
	if err != nil {
		t.Fatalf("Move: %v", err)
	}
	if movedRel != "Archive/迁移测试.asterml" {
		t.Fatalf("unexpected movedRel: %q", movedRel)
	}
	pins, err := v.LoadHomePins()
	if err != nil {
		t.Fatal(err)
	}
	if pins[0].ID != pin.ID || pins[0].Target != movedRel {
		t.Fatalf("expected pin target %q, got %+v", movedRel, pins[0])
	}
	res := v.ResolveHomePin(pins[0], nil)
	if res.Status != PinStatusActive || res.DisplayLabel != "迁移测试" {
		t.Fatalf("expected active moved pin, got %+v", res)
	}
}

// Lifecycle #3: Folder move/rename updates matching folder pin AND all descendant file/subfolder pins by prefix,
// without mutating sibling folders sharing a string prefix (e.g. Proj vs Proj2).
func TestHomePinsLifecycle_FolderMoveUpdatesDescendants(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateFolder("", "Proj"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateFolder("Proj", "Sub"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateFolder("", "Proj2"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateFolder("", "Dest"); err != nil {
		t.Fatal(err)
	}
	expNested, err := v.CreateExperiment("Proj/Sub", "深层实验", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}
	expSibling, err := v.CreateExperiment("Proj2", "兄弟实验", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}

	pFolder, _ := v.AddHomePin(HomePin{Kind: PinKindFolder, Target: "Proj"})
	pSub, _ := v.AddHomePin(HomePin{Kind: PinKindFolder, Target: "Proj/Sub"})
	pChild, _ := v.AddHomePin(HomePin{Kind: PinKindFile, Target: expNested.RelPath})
	pSibling, _ := v.AddHomePin(HomePin{Kind: PinKindFile, Target: expSibling.RelPath})

	movedDir, err := v.Move("Proj", "Dest")
	if err != nil {
		t.Fatalf("Move folder: %v", err)
	}
	if movedDir != "Dest/Proj" {
		t.Fatalf("unexpected movedDir: %q", movedDir)
	}
	renamedDir, err := v.Rename(movedDir, "ProjRenamed")
	if err != nil {
		t.Fatalf("Rename folder: %v", err)
	}
	if renamedDir != "Dest/ProjRenamed" {
		t.Fatalf("unexpected renamedDir: %q", renamedDir)
	}

	pins, err := v.LoadHomePins()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]HomePin{}
	for _, p := range pins {
		byID[p.ID] = p
	}
	if byID[pFolder.ID].Target != "Dest/ProjRenamed" {
		t.Fatalf("folder pin mismatch: %+v", byID[pFolder.ID])
	}
	if byID[pSub.ID].Target != "Dest/ProjRenamed/Sub" {
		t.Fatalf("subfolder pin mismatch: %+v", byID[pSub.ID])
	}
	if byID[pChild.ID].Target != "Dest/ProjRenamed/Sub/深层实验.asterml" {
		t.Fatalf("descendant file pin mismatch: %+v", byID[pChild.ID])
	}
	if byID[pSibling.ID].Target != expSibling.RelPath {
		t.Fatalf("sibling folder with shared prefix must NOT be rewritten, got %+v", byID[pSibling.ID])
	}
	if res := v.ResolveHomePin(byID[pChild.ID], nil); res.Status != PinStatusActive {
		t.Fatalf("expected moved descendant pin active, got %+v", res)
	}
}

// Lifecycle #4: Moving a pinned file or parent folder to trash marks pin as trashed & recoverable.
func TestHomePinsLifecycle_MoveToTrash(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateFolder("", "TrashFolder"); err != nil {
		t.Fatal(err)
	}
	exp, err := v.CreateExperiment("TrashFolder", "待删实验", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}
	pFile, _ := v.AddHomePin(HomePin{Kind: PinKindFile, Target: exp.RelPath})
	pFolder, _ := v.AddHomePin(HomePin{Kind: PinKindFolder, Target: "TrashFolder"})

	tr, err := v.Trash("TrashFolder")
	if err != nil {
		t.Fatalf("Trash: %v", err)
	}

	resFile := v.ResolveHomePin(pFile, nil)
	if resFile.Status != PinStatusTrashed || !resFile.CanRestore || !resFile.Removable || resFile.TrashName != tr.TrashName {
		t.Fatalf("expected trashed file pin state, got %+v", resFile)
	}
	if !strings.Contains(resFile.StatusHint, "回收站") {
		t.Fatalf("expected trash status hint, got %q", resFile.StatusHint)
	}
	resFolder := v.ResolveHomePin(pFolder, nil)
	if resFolder.Status != PinStatusTrashed || !resFolder.CanRestore || resFolder.TrashName != tr.TrashName {
		t.Fatalf("expected trashed folder pin state, got %+v", resFolder)
	}
}

// Lifecycle #5: Restoring a trashed file or folder automatically restores pin validity.
func TestHomePinsLifecycle_RestoreFromTrash(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exp, err := v.CreateExperiment("", "可恢复实验", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}
	pin, _ := v.AddHomePin(HomePin{Kind: PinKindFile, Target: exp.RelPath})

	tr, err := v.Trash(exp.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	if res := v.ResolveHomePin(pin, nil); res.Status != PinStatusTrashed {
		t.Fatalf("expected trashed status before restore, got %+v", res)
	}

	restoredRel, err := v.RestoreFromTrash(tr.TrashName)
	if err != nil {
		t.Fatalf("RestoreFromTrash: %v", err)
	}
	if restoredRel != exp.RelPath {
		t.Fatalf("unexpected restoredRel: %q", restoredRel)
	}
	res := v.ResolveHomePin(pin, nil)
	if res.Status != PinStatusActive || res.CanRestore || res.DisplayLabel != "可恢复实验" {
		t.Fatalf("expected pin automatically active after restore, got %+v", res)
	}
}

// Lifecycle #6: Deleted cryo box degrades cleanly to deleted/missing status with fallback to pantry & removal option.
func TestHomePinsLifecycle_DeletedBoxStatus(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pantryJSONL := filepath.Join(v.Root, SystemDirName, "pantry.jsonl")
	boxLine := `{"type":"box","id":"box-cryo-1","name":"-80°C 样本盒 A","kind":"cryobox_9x9","zoneKey":"-80","rows":9,"cols":9}` + "\n"
	if err := os.WriteFile(pantryJSONL, []byte(boxLine), 0o644); err != nil {
		t.Fatal(err)
	}

	pin, err := v.AddHomePin(HomePin{Kind: PinKindBox, Target: "pantry", SubTarget: "box-cryo-1"})
	if err != nil {
		t.Fatal(err)
	}
	resActive := v.ResolveHomePin(pin, nil)
	if resActive.Status != PinStatusActive || resActive.DisplayLabel != "-80°C 样本盒 A" {
		t.Fatalf("expected active box resolution, got %+v", resActive)
	}

	// Delete the box from pantry.jsonl
	if err := os.WriteFile(pantryJSONL, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	resDeleted := v.ResolveHomePin(pin, nil)
	if resDeleted.Status != PinStatusMissing || !resDeleted.Removable || resDeleted.FallbackTool != "pantry" {
		t.Fatalf("expected deleted box missing status with fallback & removable, got %+v", resDeleted)
	}
}

// Lifecycle #7: Unknown tool (and unknown subTarget) safely degrades without crashing.
func TestHomePinsLifecycle_UnknownToolFallback(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	unknownToolPin, err := v.AddHomePin(HomePin{Kind: PinKindTool, Target: "retired_legacy_tool"})
	if err != nil {
		t.Fatal(err)
	}
	resTool := v.ResolveHomePin(unknownToolPin, nil)
	if resTool.Status != PinStatusDegraded || resTool.FallbackTool != "pantry" || !resTool.Removable {
		t.Fatalf("expected degraded unknown tool fallback to pantry, got %+v", resTool)
	}

	unknownSubPin, err := v.AddHomePin(HomePin{Kind: PinKindTool, Target: "pantry", SubTarget: "nonexistent_tab"})
	if err != nil {
		t.Fatal(err)
	}
	resSub := v.ResolveHomePin(unknownSubPin, nil)
	if resSub.Status != PinStatusDegraded || resSub.FallbackTool != "pantry" || resSub.FallbackSubTarget != "" || !resSub.Removable {
		t.Fatalf("expected degraded unknown subTarget fallback to pantry root, got %+v", resSub)
	}
}

// Persistence regression #1: SaveConfig after theme change preserves HomePins (and keeps config.json clean).
func TestHomePinsPersistence_SaveConfigAfterThemeChangePreservesPins(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exp, err := v.CreateExperiment("", "主题回归实验", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := v.AddHomePin(HomePin{Kind: PinKindFile, Target: exp.RelPath})
	if err != nil {
		t.Fatal(err)
	}

	v.Config.ThemeSource = "dark"
	v.Config.ThemePreset = "paper"
	if err := v.SaveConfig(); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	pins, err := v.LoadHomePins()
	if err != nil {
		t.Fatal(err)
	}
	if len(pins) != 1 || pins[0].ID != p1.ID || pins[0].Target != exp.RelPath {
		t.Fatalf("SaveConfig after theme change wiped or altered pins: %+v", pins)
	}
	cfgBytes, err := os.ReadFile(v.systemPath(ConfigFileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(cfgBytes), "homePins") {
		t.Fatalf("homePins must NOT be stored in config.json: %s", string(cfgBytes))
	}
}

// Persistence regression #2: SaveConfig after textScale change preserves HomePins.
func TestHomePinsPersistence_SaveConfigAfterTextScaleChangePreservesPins(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p1, err := v.AddHomePin(HomePin{Kind: PinKindTool, Target: "plate"})
	if err != nil {
		t.Fatal(err)
	}
	v.Config.TextScale = 1.25
	v.Config.LastProjectDir = "ScaleProj"
	if err := v.SaveConfig(); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	reopened, err := Open(v.Root)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Config.TextScale != 1.25 {
		t.Fatalf("expected TextScale=1.25 persisted, got %v", reopened.Config.TextScale)
	}
	pins, err := reopened.LoadHomePins()
	if err != nil {
		t.Fatal(err)
	}
	if len(pins) != 1 || pins[0].ID != p1.ID || pins[0].Target != "plate" {
		t.Fatalf("SaveConfig after textScale change wiped pins: %+v", pins)
	}
}

// Persistence regression #3: Switching vaults completely isolates HomePins per vault.
func TestHomePinsPersistence_SwitchingVaultsIsolatesPins(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	vA, err := Open(dirA)
	if err != nil {
		t.Fatal(err)
	}
	expA, err := vA.CreateExperiment("", "VaultA 实验", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vA.AddHomePin(HomePin{Kind: PinKindFile, Target: expA.RelPath}); err != nil {
		t.Fatal(err)
	}

	vB, err := Open(dirB)
	if err != nil {
		t.Fatal(err)
	}
	pinsB, err := vB.LoadHomePins()
	if err != nil {
		t.Fatal(err)
	}
	if len(pinsB) != 0 {
		t.Fatalf("expected empty pins in fresh Vault B, got %+v", pinsB)
	}
	if _, err := vB.AddHomePin(HomePin{Kind: PinKindTool, Target: "dilution"}); err != nil {
		t.Fatal(err)
	}

	reA, err := Open(dirA)
	if err != nil {
		t.Fatal(err)
	}
	pinsA, err := reA.LoadHomePins()
	if err != nil {
		t.Fatal(err)
	}
	if len(pinsA) != 1 || pinsA[0].Target != expA.RelPath {
		t.Fatalf("Vault A pins leaked or corrupted by Vault B: %+v", pinsA)
	}
}

// Persistence regression #4: External sync removing target degrades safely without panicking.
func TestHomePinsPersistence_ExternalSyncMissingTargetDegradesSafely(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exp, err := v.CreateExperiment("", "同步删除实验", "2026-12-06", sampleExpSource)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := v.AddHomePin(HomePin{Kind: PinKindFile, Target: exp.RelPath})
	if err != nil {
		t.Fatal(err)
	}

	// External sync deletes the file directly on disk (not via v.Trash)
	if err := os.Remove(exp.AbsPath); err != nil {
		t.Fatal(err)
	}
	res := v.ResolveHomePin(pin, nil)
	if res.Status != PinStatusMissing || !res.Removable || res.CanRestore {
		t.Fatalf("expected missing (non-trashed) status on external delete, got %+v", res)
	}
	if err := v.RemoveHomePin(pin.ID); err != nil {
		t.Fatal(err)
	}
	pins, err := v.LoadHomePins()
	if err != nil || len(pins) != 0 {
		t.Fatalf("expected clean removal after missing target, pins=%+v err=%v", pins, err)
	}
}

// Persistence regression #5: Write failure on local.json must return error and never report success.
func TestHomePinsPersistence_WriteFailureDoesNotReportSuccess(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initial, err := v.AddHomePin(HomePin{Kind: PinKindTool, Target: "plate"})
	if err != nil {
		t.Fatal(err)
	}

	// Case A: atomic write failure must return error and keep prior disk state intact.
	origWrite := writeLocalStateFile
	writeLocalStateFile = func(string, []byte) error {
		return errors.New("simulated disk write failure")
	}
	if _, addErr := v.AddHomePin(HomePin{Kind: PinKindTool, Target: "dilution"}); addErr == nil {
		writeLocalStateFile = origWrite
		t.Fatal("expected AddHomePin to fail when disk write fails")
	}
	if saveErr := v.SaveHomePins([]HomePin{{Kind: PinKindTool, Target: "sop"}}); saveErr == nil {
		writeLocalStateFile = origWrite
		t.Fatal("expected SaveHomePins to fail when disk write fails")
	}
	writeLocalStateFile = origWrite

	pins, err := v.LoadHomePins()
	if err != nil {
		t.Fatal(err)
	}
	if len(pins) != 1 || pins[0].ID != initial.ID {
		t.Fatalf("expected original pin untouched after failed writes, got %+v", pins)
	}

	// Case B: local.json replaced by a non-empty directory also fails cleanly.
	v2, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	localDir := v2.systemPath(LocalFileName)
	if err := os.MkdirAll(filepath.Join(localDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := v2.AddHomePin(HomePin{Kind: PinKindTool, Target: "plate"}); err == nil {
		t.Fatal("expected AddHomePin to return error when local.json is an unwriteable directory")
	}
}
