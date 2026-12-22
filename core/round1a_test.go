package core

import (
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
)

func TestAssessDocumentExemptsEdgePBSAndOtherMoatRoles(t *testing.T) {
	src := `---
title: "Edge PBS Moat Exemption"
date: "2026-12-22"
---

` + "```asterlab" + `
id: gt-moat
kind: group_table
schema: 1
rows:
  - {id: ctrl, name: Control, role: control, independent_n: 3}
  - {id: drug, name: Drug, role: treatment, independent_n: 3}
  - {id: edge_pbs, name: Edge PBS, role: edge_pbs, independent_n: 0}
  - {id: moat_other, name: Spacer, role: other, independent_n: 0}
` + "```" + `
` + "```asterlab" + `
id: p-1
kind: plate
schema: 1
format: 12
groups:
  ctrl: [A1, A2, A3]
  drug: [B1, B2, B3]
  edge_pbs: [A4, B4, C4]
roles:
  A4: edge_pbs
  B4: edge_pbs
  C4: edge_pbs
` + "```" + `
`
	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rep := AssessDocument(doc, nil)
	for _, d := range rep.Diagnostics {
		if d.Code == "ARRIVE_MISSING_N" {
			t.Fatalf("edge_pbs/other moat roles must be exempt from ARRIVE_MISSING_N, got %+v", d)
		}
	}
}
