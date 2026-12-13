package asterviz

// GrammarPreset identifies a curated AsterViz visual composition grammar.
type GrammarPreset string

const (
	// GrammarScientificEditorial is the primary publication-grade editorial style (AV-03).
	GrammarScientificEditorial GrammarPreset = "scientific_editorial"
)

// MotionPolicy enforces event-driven motion with zero idle redraws and ReduceMotion compliance.
type MotionPolicy struct {
	EventDriven   bool // true: redraw only on state/pointer events, 0 idle redraws
	ReduceMotion  bool // true: suppress path/ripple animations while preserving color/stroke/text state
	TransitionMs  int  // 150-250ms preset/reset transition when !ReduceMotion
	DragLatencyMs int  // 0ms for direct-manipulation responsiveness
}

// VisualGrammar configures Editorial composition, motion policy, and KPI deduplication.
type VisualGrammar struct {
	Preset          GrammarPreset
	Motion          MotionPolicy
	HeroScale       float32
	CutRedundantKPI bool
}

// DefaultEditorialGrammar returns the standard Scientific Editorial grammar.
func DefaultEditorialGrammar(reduceMotion bool) VisualGrammar {
	transMs := 180
	if reduceMotion {
		transMs = 0
	}
	return VisualGrammar{
		Preset: GrammarScientificEditorial,
		Motion: MotionPolicy{
			EventDriven:   true,
			ReduceMotion:  reduceMotion,
			TransitionMs:  transMs,
			DragLatencyMs: 0,
		},
		HeroScale:       RoleScale(RolePrimary),
		CutRedundantKPI: true,
	}
}

// AnimationDurationMs returns the effective transition duration in milliseconds (0 under ReduceMotion).
func (g VisualGrammar) AnimationDurationMs() int {
	if g.Motion.ReduceMotion {
		return 0
	}
	return g.Motion.TransitionMs
}

// ShouldAnimatePaths reports whether path trim / ripple animations are permitted.
func (g VisualGrammar) ShouldAnimatePaths() bool {
	return !g.Motion.ReduceMotion
}
