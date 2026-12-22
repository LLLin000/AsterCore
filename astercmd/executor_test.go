package astercmd

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
)

func TestVerticalSliceBlankToGroupPlateWellsEmbedRelation(t *testing.T) {
	blank := "---\ntitle: HUVEC 成管实验\n---\n\n先写一段实验目的：评估 VEGF 对 HUVEC 成管的影响。\n"

	// 1. Atomic batch with client_ref: create group -> create plate -> assign A1,A2 -> embed photo -> relate to A1
	res := ExecuteBatch(blank, BatchRequest{
		ExpectedHash: DocumentHash(blank),
		Operations: []Operation{
			{
				CommandID: "group.create",
				ClientRef: "grp_vegf",
				Args:      map[string]any{"name": "VEGF 处理组", "role": "treatment"},
			},
			{
				CommandID: "plate.create",
				ClientRef: "plate_main",
				Args:      map[string]any{"title": "12 孔成管板", "format": 12},
			},
			{
				CommandID: "plate.assign_wells",
				Args: map[string]any{
					"plate_id": "plate_main",
					"group_id": "grp_vegf",
					"wells":    []string{"A1", "A2"},
				},
			},
			{
				CommandID: "asset.embed",
				Args: map[string]any{
					"asset":     "./assets/huvec-a1-6h.png",
					"targets":   []string{"@plate_main:A1"},
					"timepoint": "6h",
					"fov":       1,
					"role":      "obs",
				},
			},
		},
	})
	if !res.OK {
		t.Fatalf("vertical slice batch failed: %v", res.Error)
	}
	if !strings.Contains(res.NextSource, "先写一段实验目的：评估 VEGF 对 HUVEC 成管的影响。") {
		t.Fatalf("original prose was damaged")
	}
	doc, err := asterdoc.Parse(res.NextSource)
	if err != nil {
		t.Fatalf("Parse after batch failed: %v", err)
	}
	rels := asterdoc.ResolveRelations(doc)
	if len(rels) != 1 || len(rels[0].Contexts) != 1 || !rels[0].Contexts[0].Valid {
		t.Fatalf("expected 1 valid resolved relation, got %+v", rels)
	}
	if rels[0].Contexts[0].GroupName != "VEGF 处理组" || rels[0].Timepoint != "6h" || rels[0].FOV != 1 {
		t.Fatalf("resolved relation context mismatch: %+v", rels[0])
	}

	// 2. Optimistic concurrency conflict check
	conflict := ExecuteBatch(res.NextSource, BatchRequest{
		ExpectedHash: DocumentHash(blank), // stale hash
		Operations: []Operation{
			{CommandID: "doc.append_note", Args: map[string]any{"text": "不会写入"}},
		},
	})
	if conflict.OK || conflict.Error == nil || conflict.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT on stale hash, got %+v", conflict)
	}

	// 3. Atomic rollback on invalid well assignment (H12 outside 12-well plate)
	bad := ExecuteBatch(res.NextSource, BatchRequest{
		Operations: []Operation{
			{CommandID: "group.create", ClientRef: "g_bad", Args: map[string]any{"name": "临时组"}},
			{CommandID: "plate.assign_wells", Args: map[string]any{
				"plate_id": res.CreatedIDs["plate_main"],
				"group_id": "g_bad",
				"wells":    []string{"H12"},
			}},
		},
	})
	if bad.OK || bad.NextSource != "" {
		t.Fatalf("expected atomic failure on invalid well H12, got %+v", bad)
	}

	// 4. LabMode guard: blocks structural edits, allows lab notes & asset embeds
	labBlocked := ExecuteBatch(res.NextSource, BatchRequest{
		Mode: ModeLab,
		Operations: []Operation{
			{CommandID: "group.create", Args: map[string]any{"name": "误触分组"}},
		},
	})
	if labBlocked.OK || labBlocked.Error == nil || labBlocked.Error.Code != "MODE_BLOCKED" {
		t.Fatalf("expected MODE_BLOCKED in LabMode, got %+v", labBlocked)
	}
	labOK := ExecuteBatch(res.NextSource, BatchRequest{
		Mode: ModeLab,
		Operations: []Operation{
			{CommandID: "doc.append_note", Args: map[string]any{"text": "14:20 观察到 A1 成管明显"}},
		},
	})
	if !labOK.OK {
		t.Fatalf("expected doc.append_note allowed in LabMode, got %v", labOK.Error)
	}
}

func TestPlateAssignWellsPinnedConflictAndForceOverride(t *testing.T) {
	src := `---
title: Pinned Guard Test
---

` + "```asterlab" + `
kind: group_table
id: gt_1
schema: 1
rows:
  - id: g1
    name: G1
    role: treatment
  - id: g2
    name: G2
    role: control
` + "```" + `

` + "```asterlab" + `
kind: plate
id: p_1
schema: 1
format: 12
groups:
  g1: [A1, A2, A3]
pinned_wells: [A2]
` + "```" + `
`
	// Default assign hitting pinned well A2 MUST fail with PINNED_WELL_CONFLICT.
	blocked := ExecuteBatch(src, BatchRequest{
		Operations: []Operation{
			{
				CommandID: "plate.assign_wells",
				Args: map[string]any{
					"plate_id": "p_1",
					"group_id": "g2",
					"wells":    []string{"A1", "A2"},
				},
			},
		},
	})
	if blocked.OK || blocked.Error == nil || blocked.Error.Code != "PINNED_WELL_CONFLICT" {
		t.Fatalf("expected PINNED_WELL_CONFLICT, got %+v", blocked)
	}
	if !strings.Contains(blocked.Error.Message, "A2") {
		t.Fatalf("expected conflicting well A2 in message, got %q", blocked.Error.Message)
	}

	// Non-pinned well A1 succeeds cleanly.
	okRes := ExecuteBatch(src, BatchRequest{
		Operations: []Operation{
			{
				CommandID: "plate.assign_wells",
				Args: map[string]any{
					"plate_id": "p_1",
					"group_id": "g2",
					"wells":    []string{"A1"},
				},
			},
		},
	})
	if !okRes.OK {
		t.Fatalf("expected non-pinned A1 assign to succeed, got %+v", okRes.Error)
	}

	// Explicit force_override: true overrides pinned well A2.
	forced := ExecuteBatch(src, BatchRequest{
		Operations: []Operation{
			{
				CommandID: "plate.assign_wells",
				Args: map[string]any{
					"plate_id":       "p_1",
					"group_id":       "g2",
					"wells":          []string{"A2"},
					"force_override": true,
				},
			},
		},
	})
	if !forced.OK {
		t.Fatalf("expected force_override assign to succeed, got %+v", forced.Error)
	}
}

func TestExecuteBatchOnFileIdempotency(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "exp.asterml")
	journalPath := filepath.Join(dir, "cmd-journal.json")
	if err := asterdoc.WriteFileAtomic(docPath, []byte("---\ntitle: 幂等测试\n---\n\n")); err != nil {
		t.Fatal(err)
	}
	req := BatchRequest{
		IdempotencyKey: "op-retry-001",
		Operations: []Operation{
			{CommandID: "step.create", Args: map[string]any{"title": "孵育", "preset": "timed"}},
		},
	}
	r1 := ExecuteBatchOnFile(docPath, journalPath, req)
	if !r1.OK || r1.Replayed {
		t.Fatalf("first run failed: %+v", r1)
	}
	r2 := ExecuteBatchOnFile(docPath, journalPath, req)
	if !r2.OK || !r2.Replayed || r2.DocumentHash != r1.DocumentHash {
		t.Fatalf("second run should replay idempotently: %+v", r2)
	}
}

func TestAllSlashInsertCommandsValidateCleanlyOnBlankDoc(t *testing.T) {
	blank := "---\nasterml: \"2.1\"\ntitle: 空白实验\n---\n\n"
	for _, entry := range DefaultRegistry().SlashEntries("top_level", ModeEdit) {
		if entry.CommandID == "asset.embed" {
			continue
		}
		args := map[string]any{}
		if entry.CommandID == "block.insert" {
			args["kind"] = entry.Kind
			if entry.Preset != "" {
				args["preset"] = entry.Preset
			}
		}
		if entry.CommandID == "step.create" {
			args["preset"] = entry.Preset
		}
		if entry.CommandID == "doc.append_note" {
			args["text"] = "观察备注"
		}
		res := ExecuteBatch(blank, BatchRequest{
			Mode:        ModeEdit,
			PlateFormat: 12,
			ExcessPct:   10,
			Operations:  []Operation{{CommandID: entry.CommandID, Args: args}},
		})
		if !res.OK {
			t.Fatalf("slash %s (%s kind=%s preset=%s) failed on blank doc: %v",
				entry.Slash, entry.CommandID, entry.Kind, entry.Preset, res.Error)
		}
	}
}

func TestWave3To6PresetsAndSchemas(t *testing.T) {
	blank := "---\nasterml: \"2.1\"\ntitle: Wave 3-6 预设验证\n---\n\n"

	// Verify registry schemas expose preset fields
	reg := DefaultRegistry()
	if desc, ok := reg.Describe("plate.create"); !ok || desc.InputSchema["preset"].Type != "string" {
		t.Fatalf("plate.create schema should document preset field: %+v", desc)
	}
	if desc, ok := reg.Describe("block.insert"); !ok || desc.InputSchema["preset"].Type != "string" {
		t.Fatalf("block.insert schema should document preset field: %+v", desc)
	}

	// Verify Wave 3/4/6 plate presets + auto-declared groups
	for _, preset := range []string{"slide_rack", "gel_lanes", "cryo_box", "culture_dish", "animal_cage"} {
		res := ExecuteBatch(blank, BatchRequest{
			Mode: ModeEdit,
			Operations: []Operation{
				{CommandID: "plate.create", Args: map[string]any{"preset": preset}},
			},
		})
		if !res.OK {
			t.Fatalf("plate.create preset=%s failed: %v", preset, res.Error)
		}
		doc, err := asterdoc.Parse(res.NextSource)
		if err != nil {
			t.Fatalf("plate.create preset=%s produced unparseable doc: %v", preset, err)
		}
		if preset == "slide_rack" || preset == "gel_lanes" {
			if len(doc.GroupList()) == 0 {
				t.Fatalf("expected ensurePlateGroupsDeclared to declare groups for %s", preset)
			}
		}
	}

	// Verify Wave 4 linked gel -> wb_membrane_cut
	resGelWB := ExecuteBatch(blank, BatchRequest{
		Mode: ModeEdit,
		Operations: []Operation{
			{CommandID: "plate.create", Args: map[string]any{"preset": "gel_lanes"}},
			{CommandID: "block.insert", Args: map[string]any{"kind": "attachment", "preset": "wb_membrane_cut"}},
		},
	})
	if !resGelWB.OK {
		t.Fatalf("linked gel -> wb_membrane_cut batch failed: %v", resGelWB.Error)
	}

	// Verify Wave 3-6 block.insert presets
	blockCases := []struct {
		kind   string
		preset string
	}{
		// Wave 3
		{"data_table", "allocation_matrix"},
		{"timer", "proportional_timeline"},
		{"attachment", "image_compare"},
		// Wave 4
		{"calculator", "group_mastermix"},
		{"attachment", "wb_membrane_cut"},
		{"timer", "thermocycler"},
		// Wave 5
		{"data_table", "factorial_matrix"},
		{"data_table", "aliquot_transfer"},
		{"data_table", "group_compare"},
		{"subflow", "workflow_dag"},
		{"checklist", "qc_gate"},
		{"timer", "schedule_calendar"},
		// Wave 6
		{"data_table", "randomization_blinding"},
		{"data_table", "reagent_budget"},
		{"data_table", "multilayer_stack"},
		{"calculator", "centrifuge_calc"},
		{"calculator", "molarity_calc"},
		{"attachment", "quantitative_canvas"},
		{"figure", "conceptual_schematic"},
		// Calculator semantic presets
		{"calculator", "seeding"},
		{"calculator", "ratio_dilution"},
		{"calculator", "serial_dilution"},
		{"calculator", "standard_curve"},
		{"calculator", "dose_response"},
	}

	for _, tc := range blockCases {
		res := ExecuteBatch(blank, BatchRequest{
			Mode:        ModeEdit,
			PlateFormat: 12,
			ExcessPct:   10,
			Operations: []Operation{
				{CommandID: "block.insert", Args: map[string]any{"kind": tc.kind, "preset": tc.preset}},
			},
		})
		if !res.OK {
			t.Fatalf("block.insert kind=%s preset=%s failed: %v", tc.kind, tc.preset, res.Error)
		}
		doc, err := asterdoc.Parse(res.NextSource)
		if err != nil {
			t.Fatalf("block.insert kind=%s preset=%s produced invalid AsterML: %v", tc.kind, tc.preset, err)
		}
		if tc.kind == "calculator" && (tc.preset == "seeding" || tc.preset == "ratio_dilution" || tc.preset == "serial_dilution" || tc.preset == "standard_curve" || tc.preset == "dose_response") {
			foundMode := ""
			for _, m := range doc.Modules {
				if m.Kind == "calculator" {
					foundMode = fmt.Sprint(m.Data["mode"])
				}
			}
			if foundMode != tc.preset {
				t.Fatalf("calculator preset %q produced mode=%q, want %q", tc.preset, foundMode, tc.preset)
			}
		}
	}
}
