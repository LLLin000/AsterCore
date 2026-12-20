package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/astercmd"
	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
)

// AsterVizIRFenceLang is the Markdown fence tag embedding canonical DocumentIR JSON inside AsterML.
const AsterVizIRFenceLang = "asterviz_ir"

// CompileToAsterML strips Ephemeral:true state and emits canonical AsterML carrying
// frontmatter metadata and a deterministically formatted fenced asterviz_ir JSON block.
func CompileToAsterML(doc *ir.DocumentIR) (string, error) {
	if doc == nil {
		return "", fmt.Errorf("document IR is nil")
	}
	clean := StripEphemeralState(doc)
	canon, err := clean.CanonicalJSON()
	if err != nil {
		return "", fmt.Errorf("canonicalize IR: %w", err)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, canon, "", "  "); err != nil {
		return "", fmt.Errorf("indent IR JSON: %w", err)
	}

	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "asterml: %q\n", asterdoc.EnvelopeFormatVersion)
	fmt.Fprintf(&b, "id: %q\n", clean.ID)
	if clean.Title != "" {
		fmt.Fprintf(&b, "title: %q\n", clean.Title)
	}
	fmt.Fprintf(&b, "rev: %d\n", clean.Rev)
	b.WriteString("---\n\n")
	fmt.Fprintf(&b, "```%s\n", AsterVizIRFenceLang)
	b.Write(pretty.Bytes())
	b.WriteString("\n```\n")
	return b.String(), nil
}

// LiftFromAsterML reconstructs a validated DocumentIR from AsterML source.
// If a fenced `asterviz_ir` JSON block is present, it is decoded strictly and validated.
// Otherwise, native asterdoc.Modules (from asterDoc or parsed from src) are lifted into
// canonical DocumentIR nodes via Registry.
func LiftFromAsterML(src string, asterDoc *asterdoc.Document) (*ir.DocumentIR, error) {
	reg := registry.DefaultRegistry()
	lookup := func(defID string) (*ir.ComponentDef, bool) {
		return reg.Get(defID)
	}

	if body, found := extractFencedBlock(src, AsterVizIRFenceLang); found {
		var doc ir.DocumentIR
		dec := json.NewDecoder(strings.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&doc); err != nil {
			return nil, fmt.Errorf("parse %s block: %w", AsterVizIRFenceLang, err)
		}
		if rep := ir.ValidateDocumentIR(&doc, lookup); !rep.OK() {
			return nil, fmt.Errorf("invalid %s document IR: %s", AsterVizIRFenceLang, rep.Error())
		}
		return &doc, nil
	}

	if asterDoc == nil {
		parsed, err := asterdoc.Parse(src)
		if err != nil {
			return nil, fmt.Errorf("parse asterml: %w", err)
		}
		asterDoc = parsed
	}

	return liftNativeModules(src, asterDoc, reg)
}

func liftNativeModules(src string, asterDoc *asterdoc.Document, reg *registry.Registry) (*ir.DocumentIR, error) {
	fm, _, hasFM := asterdoc.ScanFrontmatter(src)
	docID := "doc-lifted"
	title := ""
	if hasFM {
		if ir.IsValidID(fm.ID) {
			docID = fm.ID
		} else if fm.ID != "" {
			docID = sanitizeToSafeID(fm.ID, "doc-lifted")
		}
		title = fm.Title
	}

	doc := &ir.DocumentIR{
		SchemaVersion: ir.SchemaVersionV1,
		ID:            docID,
		Title:         title,
		Rev:           1,
		Nodes:         make(map[string]*ir.ComponentInstance),
	}

	rootID := "root"
	rootChildren := make([]string, 0, len(asterDoc.Modules))

	for i, m := range asterDoc.Modules {
		nodeID := m.ID
		if !ir.IsValidID(nodeID) {
			nodeID = fmt.Sprintf("mod-%d", i+1)
		}
		if nodeID == rootID {
			nodeID = nodeID + "-mod"
		}
		def, ok := reg.Get(m.Kind)
		if !ok || def == nil {
			return nil, fmt.Errorf("unknown asterdoc module kind %q (id %q)", m.Kind, m.ID)
		}

		inst := buildInstanceFromModule(nodeID, def, m.Data)

		// Lift nested step.blocks[] into the step's "blocks" slot when present.
		if m.Kind == "step" && m.Data != nil {
			if rawBlocks, ok := m.Data["blocks"].([]any); ok {
				for bi, raw := range rawBlocks {
					bm, ok := raw.(map[string]any)
					if !ok {
						continue
					}
					bKind, _ := bm["kind"].(string)
					bDef, bOK := reg.Get(bKind)
					if !bOK || bDef == nil {
						return nil, fmt.Errorf("unknown nested block kind %q in step %q", bKind, m.ID)
					}
					bid, _ := bm["id"].(string)
					if !ir.IsValidID(bid) {
						bid = fmt.Sprintf("%s-b%d", nodeID, bi+1)
					}
					child := buildInstanceFromModule(bid, bDef, bm)
					doc.Nodes[bid] = child
					if inst.SlotChildren == nil {
						inst.SlotChildren = make(map[string][]string)
					}
					inst.SlotChildren["blocks"] = append(inst.SlotChildren["blocks"], bid)
				}
			}
		}

		doc.Nodes[nodeID] = inst
		rootChildren = append(rootChildren, nodeID)
	}

	root := &ir.ComponentInstance{
		ID:         rootID,
		DefID:      "column",
		DefVersion: 1,
		Origin:     ir.OriginBuiltin,
		Title:      title,
	}
	if len(rootChildren) > 0 {
		root.SlotChildren = map[string][]string{
			"children": rootChildren,
		}
	}
	doc.Root = rootID
	doc.Nodes[rootID] = root

	lookup := func(defID string) (*ir.ComponentDef, bool) {
		return reg.Get(defID)
	}
	if rep := ir.ValidateDocumentIR(doc, lookup); !rep.OK() {
		return nil, fmt.Errorf("lifted DocumentIR invalid: %s", rep.Error())
	}
	return doc, nil
}

func buildInstanceFromModule(nodeID string, def *ir.ComponentDef, data map[string]any) *ir.ComponentInstance {
	inst := &ir.ComponentInstance{
		ID:         nodeID,
		DefID:      def.ID,
		DefVersion: def.Version,
		Origin:     def.Origin,
		UpdatedBy:  ir.AuthorSystem,
	}
	if data == nil {
		return inst
	}
	if t, ok := data["title"].(string); ok && t != "" {
		inst.Title = t
	}
	schemaByName := make(map[string]ir.PropSpec, len(def.PropsSchema))
	for _, ps := range def.PropsSchema {
		schemaByName[ps.Name] = ps
	}
	for k, v := range data {
		if k == "blocks" {
			continue
		}
		ps, declared := schemaByName[k]
		if !declared {
			continue
		}
		if !propMatchesSchemaType(ps, v) {
			continue
		}
		if inst.Props == nil {
			inst.Props = make(map[string]any)
		}
		inst.Props[k] = cloneValue(v)
	}
	return inst
}

func propMatchesSchemaType(ps ir.PropSpec, val any) bool {
	if val == nil {
		return false
	}
	switch ps.Type {
	case ir.PropString:
		_, ok := val.(string)
		return ok
	case ir.PropNumber:
		_, ok := toStrictFloat(val)
		return ok
	case ir.PropBool:
		_, ok := val.(bool)
		return ok
	case ir.PropEnum:
		s, ok := val.(string)
		if !ok {
			return false
		}
		if len(ps.Enum) == 0 {
			return true
		}
		for _, opt := range ps.Enum {
			if opt == s {
				return true
			}
		}
		return false
	case ir.PropStringList:
		if _, ok := val.([]string); ok {
			return true
		}
		if list, ok := val.([]any); ok {
			for _, item := range list {
				if _, okStr := item.(string); !okStr {
					return false
				}
			}
			return true
		}
		return false
	case ir.PropJSON, ir.PropQuantity:
		return true
	default:
		return false
	}
}

// ValidateActionPermission verifies that action.CmdName is registered in astercmd.DefaultRegistry()
// and that action.Permission is allowed for that command (enforcing Lab/read-only boundaries).
func ValidateActionPermission(action ir.ActionDecl) error {
	if strings.TrimSpace(action.CmdName) == "" {
		return fmt.Errorf("action %q has empty cmd_name", action.ID)
	}
	cmd, ok := astercmd.DefaultRegistry().Describe(action.CmdName)
	if !ok {
		return fmt.Errorf("action %q references unknown command %q", action.ID, action.CmdName)
	}

	perm := strings.TrimSpace(action.Permission)
	if perm == "" {
		return nil
	}
	switch perm {
	case asterdoc.PermDocumentEdit:
		return nil
	case asterdoc.PermRunReadout, asterdoc.PermNoteAppend, "lab":
		if !cmd.AllowInLab {
			return fmt.Errorf("action %q command %q is not allowed under permission %q (AllowInLab=false)", action.ID, cmd.ID, perm)
		}
		return nil
	case "read_only", "read":
		return fmt.Errorf("action %q command %q is mutating and cannot run under permission %q", action.ID, cmd.ID, perm)
	default:
		return fmt.Errorf("action %q has unrecognized permission %q", action.ID, perm)
	}
}

func extractFencedBlock(src, wantLang string) (string, bool) {
	lines := strings.SplitAfter(src, "\n")
	inFence := false
	ticks := 0
	var buf strings.Builder
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inFence {
			n := 0
			for n < len(trimmed) && trimmed[n] == '`' {
				n++
			}
			if n >= 3 {
				lang := strings.TrimSpace(trimmed[n:])
				if lang == wantLang {
					inFence = true
					ticks = n
					buf.Reset()
				}
			}
			continue
		}
		if isClosingFence(trimmed, ticks) {
			return buf.String(), true
		}
		buf.WriteString(line)
	}
	return "", false
}

func isClosingFence(trimmed string, minTicks int) bool {
	if minTicks < 3 || len(trimmed) < minTicks {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != '`' {
			return false
		}
	}
	return true
}

func sanitizeToSafeID(raw, fallback string) string {
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-._")
	if len(s) > 64 {
		s = s[:64]
	}
	if s == "" || !ir.IsValidID(s) {
		return fallback
	}
	return s
}
