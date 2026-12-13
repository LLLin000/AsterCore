package asterviz

import "strings"

// WidgetSize defines iOS-WidgetKit-style projection classes unified with DensityLevel.
type WidgetSize string

const (
	SizeInline WidgetSize = "inline"
	SizeSmall  WidgetSize = "small"
	SizeMedium WidgetSize = "medium"
	SizeLarge  WidgetSize = "large"
)

// IsValidWidgetSize reports whether s is one of the 4 canonical widget sizes.
func IsValidWidgetSize(s WidgetSize) bool {
	switch s {
	case SizeInline, SizeSmall, SizeMedium, SizeLarge:
		return true
	default:
		return false
	}
}

// NormalizeWidgetSize returns a valid WidgetSize, defaulting to SizeMedium.
func NormalizeWidgetSize(s WidgetSize) WidgetSize {
	norm := WidgetSize(strings.ToLower(strings.TrimSpace(string(s))))
	if IsValidWidgetSize(norm) {
		return norm
	}
	return SizeMedium
}

// ToDensity maps WidgetSize to the canonical AsterViz DensityLevel.
func (s WidgetSize) ToDensity() DensityLevel {
	switch NormalizeWidgetSize(s) {
	case SizeInline:
		return DensityMicro
	case SizeSmall:
		return DensityCompact
	case SizeLarge:
		return DensityOperate
	default:
		return DensityBody
	}
}

// WidgetSizeFromDensity maps a DensityLevel back to WidgetSize.
func WidgetSizeFromDensity(d DensityLevel) WidgetSize {
	switch d {
	case DensityMicro:
		return SizeInline
	case DensityCompact:
		return SizeSmall
	case DensityOperate:
		return SizeLarge
	default:
		return SizeMedium
	}
}

// ProjectNodesForSize filters and orders nodes according to the active WidgetSize
// without requiring an LLM call:
//   - inline: primary nodes only (max 2)
//   - small:  primary nodes only (max 3)
//   - medium: primary + secondary nodes
//   - large:  all visible nodes
func ProjectNodesForSize(nodes []DeclarativeNode, size WidgetSize) []DeclarativeNode {
	sz := NormalizeWidgetSize(size)
	out := make([]DeclarativeNode, 0, len(nodes))
	for _, n := range nodes {
		if n.Visible != nil && !*n.Visible {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(n.Role))
		switch sz {
		case SizeInline:
			if role == string(RolePrimary) {
				out = append(out, n)
				if len(out) >= 2 {
					return out
				}
			}
		case SizeSmall:
			if role == string(RolePrimary) {
				out = append(out, n)
				if len(out) >= 3 {
					return out
				}
			}
		case SizeMedium:
			if role == string(RolePrimary) || role == string(RoleSecondary) || role == "" {
				out = append(out, n)
			}
		default:
			out = append(out, n)
		}
	}
	if len(out) == 0 && len(nodes) > 0 && sz != SizeLarge {
		// Never return blank if a scene omitted primary roles; show first visible node.
		for _, n := range nodes {
			if n.Visible == nil || *n.Visible {
				return []DeclarativeNode{n}
			}
		}
	}
	return out
}
