package asterviz

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/LLLin000/AsterCore/scimath"
)

const (
	// SEH-10 hard caps on declarative scene graph complexity.
	MaxNodes       = 64
	MaxTransfers   = 64
	MaxAnnotations = 64

	maxDeclarativePayloadBytes = 64 * 1024
	maxDeclarativeNodes        = MaxNodes
	maxDeclarativeTransfers    = MaxTransfers
	maxDeclarativeAnnotations  = MaxAnnotations
	maxDeclarativeTextRunes    = 160
)

var safeIDRegexp = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// SafeIDRegexp matches safe identifier strings accepted by declarative scene specs.
var SafeIDRegexp = safeIDRegexp

// DeclarativeNode describes a constrained Agent-authored visual node (AV-11).
type DeclarativeNode struct {
	ID         string  `json:"id" yaml:"id"`
	Kind       string  `json:"kind" yaml:"kind"`
	Primitive  string  `json:"primitive,omitempty" yaml:"primitive,omitempty"`
	PartID     string  `json:"part_id,omitempty" yaml:"part_id,omitempty"`
	Role       string  `json:"role" yaml:"role"`
	Precision  string  `json:"precision,omitempty" yaml:"precision,omitempty"`
	Label      string  `json:"label" yaml:"label"`
	Sublabel   string  `json:"sublabel,omitempty" yaml:"sublabel,omitempty"`
	ValueLabel string  `json:"value_label,omitempty" yaml:"value_label,omitempty"`
	FillFrac   float64           `json:"fill_frac,omitempty" yaml:"fill_frac,omitempty"`
	Palette    string            `json:"palette,omitempty" yaml:"palette,omitempty"`
	Bind       string            `json:"bind,omitempty" yaml:"bind,omitempty"`
	Bindings   map[string]string `json:"bindings,omitempty" yaml:"bindings,omitempty"`
	Visible    *bool             `json:"visible,omitempty" yaml:"visible,omitempty"`
	Unit       string            `json:"unit,omitempty" yaml:"unit,omitempty"`
}

// DeclarativeTransfer describes a constrained anchor-to-anchor transfer arc.
type DeclarativeTransfer struct {
	ID         string  `json:"id" yaml:"id"`
	FromNode   string  `json:"from_node" yaml:"from_node"`
	FromAnchor string  `json:"from_anchor" yaml:"from_anchor"`
	ToNode     string  `json:"to_node" yaml:"to_node"`
	ToAnchor   string  `json:"to_anchor" yaml:"to_anchor"`
	Label      string  `json:"label" yaml:"label"`
	Unit       string  `json:"unit,omitempty" yaml:"unit,omitempty"`
	Progress   float64 `json:"progress,omitempty" yaml:"progress,omitempty"`
}

// DeclarativeAnnotation describes a constrained in-place annotation.
type DeclarativeAnnotation struct {
	ID         string `json:"id" yaml:"id"`
	TargetNode string `json:"target_node" yaml:"target_node"`
	Anchor     string `json:"anchor" yaml:"anchor"`
	Text       string `json:"text" yaml:"text"`
	Priority   int    `json:"priority,omitempty" yaml:"priority,omitempty"`
}

// DeclarativeScenePayload is the constrained JSON/YAML schema for Agent scene generation (AV-11).
type DeclarativeScenePayload struct {
	Version     string                  `json:"version,omitempty" yaml:"version,omitempty"`
	ID          string                  `json:"id" yaml:"id"`
	Title       string                  `json:"title" yaml:"title"`
	Subtitle    string                  `json:"subtitle,omitempty" yaml:"subtitle,omitempty"`
	Precision   string                  `json:"precision,omitempty" yaml:"precision,omitempty"`
	WidgetSize  WidgetSize              `json:"size,omitempty" yaml:"size,omitempty"`
	SummaryNote string                  `json:"summary_note,omitempty" yaml:"summary_note,omitempty"`
	Nodes       []DeclarativeNode       `json:"nodes" yaml:"nodes"`
	Transfers   []DeclarativeTransfer   `json:"transfers,omitempty" yaml:"transfers,omitempty"`
	Annotations []DeclarativeAnnotation `json:"annotations,omitempty" yaml:"annotations,omitempty"`
}

// ValidationIssue describes a structured SEH-10 validation error or warning.
type ValidationIssue struct {
	Code     string `json:"code"`
	Path     string `json:"path"`
	Message  string `json:"message"`
	Severity string `json:"severity"` // "error" | "warning"
}

// DeclarativeValidationResult reports whether the Agent payload passed strict whitelist checks.
type DeclarativeValidationResult struct {
	Valid        bool
	UsedFallback bool
	Format       string // "json" | "yaml" | "unknown"
	Errors       []string
	Issues       []ValidationIssue
}

var allowedNodeKinds = map[string]NodeKind{
	string(NodeVessel):  NodeVessel,
	string(NodePipette): NodePipette,
	string(NodeReadout): NodeReadout,
	string(NodeChart):   NodeChart,
}

// Nine canonical scientific visual primitives + concrete node kinds.
var allowedPrimitives = map[string]bool{
	"container":    true,
	"transfer":     true,
	"matrix":       true,
	"time":         true,
	"stats":        true,
	"layer":        true,
	"zoom":         true,
	"gradient":     true,
	"distribution": true,
	"vessel":       true,
	"pipette":      true,
	"readout":      true,
	"chart":        true,
}

var allowedRoles = map[string]RoleWeight{
	string(RolePrimary):    RolePrimary,
	string(RoleSecondary):  RoleSecondary,
	string(RoleSupporting): RoleSupporting,
	string(RoleContext):    RoleContext,
}

var allowedPrecisions = map[string]PrecisionMode{
	string(PrecisionIllustrative): PrecisionIllustrative,
	string(PrecisionProportional): PrecisionProportional,
	string(PrecisionCalibrated):   PrecisionCalibrated,
}

var allowedBindTargets = map[string]bool{
	"":             true,
	"none":         true,
	"stock_ml":     true,
	"pipette_ul":   true,
	"total_ml":     true,
	"deviation_h":  true,
	"group_filter": true,
	"metric_view":  true,
}

var allowedVesselParts = map[string]bool{
	"pcr_strip":          true,
	"ep_1_5ml":           true,
	"cryovial_2ml":       true,
	"screw_tube_2ml":     true,
	"amber_microvial":    true,
	"serum_vial":         true,
	"falcon_15ml":        true,
	"falcon_50ml":        true,
	"media_bottle_500ml": true,
	"reagent_bottle_gl45": true,
	"amber_bottle_500ml": true,
	"erlenmeyer_250ml":   true,
	"box_cryo_9x9":       true,
	"box_ep_50":          true,
	"box_falcon_15ml":    true,
	"box_falcon_50ml":    true,
	"box_pcr_96":         true,
}

var allowedAnchors = map[string]bool{
	AnchorMouth:     true,
	AnchorSurface:   true,
	AnchorBottom:    true,
	AnchorRightWall: true,
	AnchorTip:       true,
}

var (
	structuredModuleBindRe = regexp.MustCompile(`^module:[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}\.[a-zA-Z0-9_]{1,64}$`)
	structuredWellBindRe   = regexp.MustCompile(`^well:[a-zA-Z0-9][a-zA-Z0-9_-]{0,15}$`)
)

func isAllowedBindTarget(bind string) bool {
	if allowedBindTargets[bind] {
		return true
	}
	return structuredModuleBindRe.MatchString(bind) || structuredWellBindRe.MatchString(bind)
}

func isAllowedDeclarativeUnit(unit string) bool {
	u := strings.TrimSpace(unit)
	if u == "" {
		return true
	}
	if _, _, ok := scimath.DimensionOf(u); ok {
		return true
	}
	switch u {
	case "%", "×", "x", "°C", "degC", "rpm", "×g":
		return true
	default:
		return false
	}
}

func isAllowedAnchor(a string) bool {
	if allowedAnchors[a] {
		return true
	}
	if strings.HasPrefix(a, "well:") && len(a) > 5 && len(a) <= 16 {
		return safeIDRegexp.MatchString(strings.TrimPrefix(a, "well:"))
	}
	return false
}

func sanitizePlainText(s string) (string, bool) {
	trimmed := strings.TrimSpace(s)
	if len([]rune(trimmed)) > maxDeclarativeTextRunes {
		return "", false
	}
	lower := strings.ToLower(trimmed)
	for _, forbidden := range []string{"<script", "javascript:", "eval(", "${", "{{"} {
		if strings.Contains(lower, forbidden) {
			return "", false
		}
	}
	return trimmed, true
}

// IsAllowedBindTarget reports whether bind matches the declarative whitelist or structured ref grammar.
func IsAllowedBindTarget(bind string) bool { return isAllowedBindTarget(bind) }

// IsAllowedAnchor reports whether a is an allowed vessel or well anchor name.
func IsAllowedAnchor(a string) bool { return isAllowedAnchor(a) }

// SanitizePlainText trims and validates plain text against length and injection guards.
func SanitizePlainText(s string) (string, bool) { return sanitizePlainText(s) }

// SafeFallbackSceneSpec returns a valid, read-only fallback SceneSpec when an Agent payload
// fails declarative whitelist validation.
func SafeFallbackSceneSpec(reason string) SceneSpec {
	note := "受约束声明式场景校验未通过，已回退至安全只读摘要视图"
	if reason != "" {
		note = fmt.Sprintf("%s（%s）", note, reason)
	}
	return SceneSpec{
		ID:          "agent_safe_fallback",
		Title:       "安全回退视图（Agent 场景未通过白名单校验）",
		Subtitle:    "Declarative Whitelist Fallback",
		Precision:   PrecisionIllustrative,
		Grammar:     DefaultEditorialGrammar(true),
		SummaryNote: note,
		Nodes: []SceneNode{
			{
				ID:         "fallback_readout",
				Kind:       NodeReadout,
				Role:       RolePrimary,
				Label:      "安全回退摘要",
				ValueLabel: note,
				Precision:  PrecisionIllustrative,
			},
		},
	}
}

// ParseDeclarativeScene parses a constrained JSON or YAML Agent scene payload, enforces
// strict primitive/role/precision/bind whitelist validation with zero code execution, and
// returns a safe fallback SceneSpec if validation fails.
func ParseDeclarativeScene(raw []byte) (SceneSpec, DeclarativeValidationResult) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		msg := "empty declarative payload"
		res := DeclarativeValidationResult{
			Valid:        false,
			UsedFallback: true,
			Format:       "unknown",
			Errors:       []string{msg},
			Issues:       []ValidationIssue{{Code: "EMPTY_PAYLOAD", Path: "$", Message: msg, Severity: "error"}},
		}
		return SafeFallbackSceneSpec(msg), res
	}
	if len(trimmed) > maxDeclarativePayloadBytes {
		msg := fmt.Sprintf("payload exceeds %d bytes limit", maxDeclarativePayloadBytes)
		res := DeclarativeValidationResult{
			Valid:        false,
			UsedFallback: true,
			Format:       "unknown",
			Errors:       []string{msg},
			Issues:       []ValidationIssue{{Code: "PAYLOAD_TOO_LARGE", Path: "$", Message: msg, Severity: "error"}},
		}
		return SafeFallbackSceneSpec(msg), res
	}

	var payload DeclarativeScenePayload
	format := "yaml"
	if trimmed[0] == '{' {
		format = "json"
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&payload); err != nil {
			msg := fmt.Sprintf("invalid json: %v", err)
			res := DeclarativeValidationResult{
				Valid:        false,
				UsedFallback: true,
				Format:       format,
				Errors:       []string{msg},
				Issues:       []ValidationIssue{{Code: "INVALID_JSON", Path: "$", Message: msg, Severity: "error"}},
			}
			return SafeFallbackSceneSpec("JSON 解析失败"), res
		}
		// Reject trailing non-whitespace tokens after JSON object
		if err := dec.Decode(&struct{}{}); err != io.EOF {
			msg := "trailing tokens after JSON payload"
			res := DeclarativeValidationResult{
				Valid:        false,
				UsedFallback: true,
				Format:       format,
				Errors:       []string{msg},
				Issues:       []ValidationIssue{{Code: "TRAILING_JSON_TOKENS", Path: "$", Message: msg, Severity: "error"}},
			}
			return SafeFallbackSceneSpec("JSON 存在多余内容"), res
		}
	} else {
		dec := yaml.NewDecoder(bytes.NewReader(trimmed))
		dec.KnownFields(true)
		if err := dec.Decode(&payload); err != nil {
			msg := fmt.Sprintf("invalid yaml: %v", err)
			res := DeclarativeValidationResult{
				Valid:        false,
				UsedFallback: true,
				Format:       format,
				Errors:       []string{msg},
				Issues:       []ValidationIssue{{Code: "INVALID_YAML", Path: "$", Message: msg, Severity: "error"}},
			}
			return SafeFallbackSceneSpec("YAML 解析失败"), res
		}
	}

	issues := validateDeclarativePayloadIssues(&payload)
	if len(issues) > 0 {
		errs := make([]string, 0, len(issues))
		for _, iss := range issues {
			errs = append(errs, iss.Message)
		}
		res := DeclarativeValidationResult{
			Valid:        false,
			UsedFallback: true,
			Format:       format,
			Errors:       errs,
			Issues:       issues,
		}
		return SafeFallbackSceneSpec(errs[0]), res
	}

	spec := buildSceneFromDeclarative(payload)
	return spec, DeclarativeValidationResult{
		Valid:        true,
		UsedFallback: false,
		Format:       format,
	}
}

// ParseDeclarativeSceneStrict parses and validates a declarative scene, returning an error
// instead of a fallback SceneSpec when validation fails.
func ParseDeclarativeSceneStrict(raw []byte) (SceneSpec, error) {
	spec, res := ParseDeclarativeScene(raw)
	if !res.Valid {
		return SceneSpec{}, errors.New(strings.Join(res.Errors, "; "))
	}
	return spec, nil
}

func validateDeclarativePayloadIssues(p *DeclarativeScenePayload) []ValidationIssue {
	var issues []ValidationIssue
	add := func(code, path, msg string) {
		issues = append(issues, ValidationIssue{
			Code:     code,
			Path:     path,
			Message:  msg,
			Severity: "error",
		})
	}

	if p.Version != "" && p.Version != "1" && p.Version != "asterviz/v1" {
		add("UNSUPPORTED_VERSION", "version", fmt.Sprintf("unsupported version %q", p.Version))
	}
	if !safeIDRegexp.MatchString(p.ID) {
		add("INVALID_SCENE_ID", "id", fmt.Sprintf("invalid scene id %q", p.ID))
	}
	if _, ok := sanitizePlainText(p.Title); !ok || strings.TrimSpace(p.Title) == "" {
		add("INVALID_TITLE", "title", "invalid or empty scene title")
	}
	if _, ok := sanitizePlainText(p.Subtitle); !ok {
		add("INVALID_SUBTITLE", "subtitle", "invalid scene subtitle")
	}
	if _, ok := sanitizePlainText(p.SummaryNote); !ok {
		add("INVALID_SUMMARY_NOTE", "summary_note", "invalid scene summary_note")
	}
	if p.Precision != "" {
		if _, ok := allowedPrecisions[p.Precision]; !ok {
			add("UNKNOWN_PRECISION", "precision", fmt.Sprintf("precision %q not in whitelist", p.Precision))
		}
	}

	if len(p.Nodes) == 0 {
		add("EMPTY_NODES", "nodes", "nodes must not be empty")
	} else if len(p.Nodes) > maxDeclarativeNodes {
		add("CAP_EXCEEDED_NODES", "nodes", fmt.Sprintf("nodes count %d exceeds limit %d", len(p.Nodes), maxDeclarativeNodes))
	}
	if len(p.Transfers) > maxDeclarativeTransfers {
		add("CAP_EXCEEDED_TRANSFERS", "transfers", fmt.Sprintf("transfers count %d exceeds limit %d", len(p.Transfers), maxDeclarativeTransfers))
	}
	if len(p.Annotations) > maxDeclarativeAnnotations {
		add("CAP_EXCEEDED_ANNOTATIONS", "annotations", fmt.Sprintf("annotations count %d exceeds limit %d", len(p.Annotations), maxDeclarativeAnnotations))
	}

	nodeIDs := make(map[string]bool, len(p.Nodes))
	for i, n := range p.Nodes {
		np := fmt.Sprintf("nodes[%d]", i)
		if !safeIDRegexp.MatchString(n.ID) {
			add("INVALID_NODE_ID", np+".id", fmt.Sprintf("node[%d] invalid id %q", i, n.ID))
		} else if nodeIDs[n.ID] {
			add("DUPLICATE_NODE_ID", np+".id", fmt.Sprintf("duplicate node id %q", n.ID))
		} else {
			nodeIDs[n.ID] = true
		}

		if _, ok := allowedNodeKinds[n.Kind]; !ok {
			add("UNKNOWN_NODE_KIND", np+".kind", fmt.Sprintf("node %q kind %q not in whitelist", n.ID, n.Kind))
		}
		if n.Primitive != "" && !allowedPrimitives[n.Primitive] {
			add("UNKNOWN_PRIMITIVE", np+".primitive", fmt.Sprintf("node %q primitive %q not in whitelist", n.ID, n.Primitive))
		}
		if n.Kind == string(NodeVessel) && n.PartID != "" && !allowedVesselParts[n.PartID] {
			add("UNKNOWN_PART_ID", np+".part_id", fmt.Sprintf("node %q part_id %q not in vessel whitelist", n.ID, n.PartID))
		}
		if n.Role != "" {
			if _, ok := allowedRoles[n.Role]; !ok {
				add("UNKNOWN_ROLE", np+".role", fmt.Sprintf("node %q role %q not in whitelist", n.ID, n.Role))
			}
		}
		if n.Precision != "" {
			if _, ok := allowedPrecisions[n.Precision]; !ok {
				add("UNKNOWN_PRECISION", np+".precision", fmt.Sprintf("node %q precision %q not in whitelist", n.ID, n.Precision))
			}
		}
		if !isAllowedBindTarget(n.Bind) {
			add("INVALID_BINDING", np+".bind", fmt.Sprintf("node %q bind %q not in whitelist", n.ID, n.Bind))
		}
		if !isAllowedDeclarativeUnit(n.Unit) {
			add("UNKNOWN_UNIT", np+".unit", fmt.Sprintf("node %q unknown unit %q", n.ID, n.Unit))
		}
		if math.IsNaN(n.FillFrac) || math.IsInf(n.FillFrac, 0) || n.FillFrac < 0 || n.FillFrac > 1 {
			add("INVALID_FILL_FRAC", np+".fill_frac", fmt.Sprintf("node %q fill_frac %.3f out of [0,1]", n.ID, n.FillFrac))
		}
		for _, txt := range []string{n.Label, n.Sublabel, n.ValueLabel} {
			if _, ok := sanitizePlainText(txt); !ok {
				add("DISALLOWED_TEXT", np, fmt.Sprintf("node %q contains disallowed text", n.ID))
				break
			}
		}
	}

	for i, tr := range p.Transfers {
		tp := fmt.Sprintf("transfers[%d]", i)
		if !safeIDRegexp.MatchString(tr.ID) {
			add("INVALID_TRANSFER_ID", tp+".id", fmt.Sprintf("transfer[%d] invalid id %q", i, tr.ID))
		}
		if !nodeIDs[tr.FromNode] {
			add("UNKNOWN_NODE_REF", tp+".from_node", fmt.Sprintf("transfer %q unknown from_node %q", tr.ID, tr.FromNode))
		}
		if !nodeIDs[tr.ToNode] {
			add("UNKNOWN_NODE_REF", tp+".to_node", fmt.Sprintf("transfer %q unknown to_node %q", tr.ID, tr.ToNode))
		}
		if !isAllowedAnchor(tr.FromAnchor) {
			add("UNKNOWN_ANCHOR", tp+".from_anchor", fmt.Sprintf("transfer %q from_anchor %q not in whitelist", tr.ID, tr.FromAnchor))
		}
		if !isAllowedAnchor(tr.ToAnchor) {
			add("UNKNOWN_ANCHOR", tp+".to_anchor", fmt.Sprintf("transfer %q to_anchor %q not in whitelist", tr.ID, tr.ToAnchor))
		}
		if !isAllowedDeclarativeUnit(tr.Unit) {
			add("UNKNOWN_UNIT", tp+".unit", fmt.Sprintf("transfer %q unknown unit %q", tr.ID, tr.Unit))
		}
		if _, ok := sanitizePlainText(tr.Label); !ok {
			add("DISALLOWED_TEXT", tp+".label", fmt.Sprintf("transfer %q label disallowed", tr.ID))
		}
	}

	for i, ann := range p.Annotations {
		ap := fmt.Sprintf("annotations[%d]", i)
		if !safeIDRegexp.MatchString(ann.ID) {
			add("INVALID_ANNOTATION_ID", ap+".id", fmt.Sprintf("annotation[%d] invalid id %q", i, ann.ID))
		}
		if !nodeIDs[ann.TargetNode] {
			add("UNKNOWN_NODE_REF", ap+".target_node", fmt.Sprintf("annotation %q unknown target_node %q", ann.ID, ann.TargetNode))
		}
		if !isAllowedAnchor(ann.Anchor) {
			add("UNKNOWN_ANCHOR", ap+".anchor", fmt.Sprintf("annotation %q anchor %q not in whitelist", ann.ID, ann.Anchor))
		}
		if _, ok := sanitizePlainText(ann.Text); !ok {
			add("DISALLOWED_TEXT", ap+".text", fmt.Sprintf("annotation %q text disallowed", ann.ID))
		}
	}

	return issues
}

func buildSceneFromDeclarative(p DeclarativeScenePayload) SceneSpec {
	prec := PrecisionProportional
	if mapped, ok := allowedPrecisions[p.Precision]; ok {
		prec = mapped
	}

	nodes := make([]SceneNode, 0, len(p.Nodes))
	for _, n := range p.Nodes {
		role := RoleSecondary
		if r, ok := allowedRoles[n.Role]; ok {
			role = r
		}
		nPrec := prec
		if np, ok := allowedPrecisions[n.Precision]; ok {
			nPrec = np
		}
		pal := EditorialPalettePBS
		switch strings.ToLower(strings.TrimSpace(n.Palette)) {
		case "stock":
			pal = EditorialPaletteStock
		case "amber", "buffer":
			pal = EditorialPaletteAmber
		case "pbs", "editorial":
			pal = EditorialPalettePBS
		default:
			if role == RoleSecondary {
				pal = EditorialPaletteStock
			}
		}
		draggable := n.Bind != "" && n.Bind != "none"
		nodes = append(nodes, SceneNode{
			ID:         n.ID,
			Kind:       allowedNodeKinds[n.Kind],
			PartID:     n.PartID,
			Role:       role,
			Label:      strings.TrimSpace(n.Label),
			Sublabel:   strings.TrimSpace(n.Sublabel),
			ValueLabel: strings.TrimSpace(n.ValueLabel),
			FillFrac:   Clamp01(n.FillFrac),
			Palette:    pal,
			Precision:  nPrec,
			Draggable:  draggable,
			DragParam:  n.Bind,
		})
	}

	transfers := make([]TransferArc, 0, len(p.Transfers))
	for _, tr := range p.Transfers {
		prog := tr.Progress
		if prog <= 0 {
			prog = 1.0
		}
		transfers = append(transfers, TransferArc{
			ID:         tr.ID,
			FromNode:   tr.FromNode,
			FromAnchor: tr.FromAnchor,
			ToNode:     tr.ToNode,
			ToAnchor:   tr.ToAnchor,
			Label:      strings.TrimSpace(tr.Label),
			Progress:   Clamp01(prog),
			Color:      EditorialSteelBlue,
		})
	}

	anns := make([]Annotation, 0, len(p.Annotations))
	for _, ann := range p.Annotations {
		anns = append(anns, Annotation{
			ID:         ann.ID,
			TargetNode: ann.TargetNode,
			Anchor:     ann.Anchor,
			Text:       strings.TrimSpace(ann.Text),
			Priority:   ann.Priority,
			Color:      EditorialSteelDeep,
		})
	}

	return SceneSpec{
		ID:          p.ID,
		Title:       strings.TrimSpace(p.Title),
		Subtitle:    strings.TrimSpace(p.Subtitle),
		Precision:   prec,
		Grammar:     DefaultEditorialGrammar(false),
		Nodes:       nodes,
		Transfers:   transfers,
		Annotations: anns,
		SummaryNote: strings.TrimSpace(p.SummaryNote),
	}
}
