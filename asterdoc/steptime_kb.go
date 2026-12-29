package asterdoc

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// LineKind constants mirroring `steptime_train/features.py` exactly.
const (
	stepLineKindTitle = 0
	stepLineKindTask  = 1
	stepLineKindList  = 2
	stepLineKindQuote = 3
	stepLineKindProse = 4
)

// StepTimeRole is the 4-class operational role predicted by `step-time-kb`.
type StepTimeRole uint8

const (
	StepTimeRoleHandsOn StepTimeRole = iota
	StepTimeRoleWait
	StepTimeRoleCycle
	StepTimeRoleIgnore
)

func (r StepTimeRole) String() string {
	if int(r) < len(stepTimeRoleLabels) {
		return stepTimeRoleLabels[r]
	}
	return "ignore"
}

// StepTimeAnchor is the 4-class schedule anchor role predicted by `step-time-kb`.
type StepTimeAnchor uint8

const (
	StepTimeAnchorStepDuration StepTimeAnchor = iota
	StepTimeAnchorOvernightWait
	StepTimeAnchorFollowupOffset
	StepTimeAnchorNoise
)

func (a StepTimeAnchor) String() string {
	if int(a) < len(stepTimeAnchorLabels) {
		return stepTimeAnchorLabels[a]
	}
	return "noise"
}

// TemporalMention is a deterministically harvested time span inside one step line.
type TemporalMention struct {
	Start        int    // rune index in original line
	End          int    // rune index (exclusive)
	Raw          string // verbatim substring
	DurationSec  int    // normalized seconds (0 for overnight)
	IsOvernight  bool
	IsCycle      bool
	CycleCount   int
	CycleUnitSec int
	IsRange      bool
	UnitKind     string // "sec" | "min" | "hour" | "overnight" | "day_plus"
}

// ScoredTemporalMention pairs a harvested mention with calibrated model predictions.
type ScoredTemporalMention struct {
	Mention      TemporalMention
	Role         StepTimeRole
	Anchor       StepTimeAnchor
	RoleConf     float32
	AnchorConf   float32
	RoleLogits   [stepTimeNumRoles]float32
	AnchorLogits [stepTimeNumAnchors]float32
}

// StepProseLine represents one non-fenced line inside a `<step>...</step>` block.
type StepProseLine struct {
	Text     string
	LineKind int
}

// InferredTimeSegment is one active bench/wait/cycle duration segment inferred from step prose.
type InferredTimeSegment struct {
	Kind         ActionKind `json:"kind"`                   // hands_on | wait
	IsCycle      bool       `json:"isCycle,omitempty"`      // true for 3x5 min cycles
	CycleCount   int        `json:"cycleCount,omitempty"`   // e.g. 3
	CycleUnitSec int        `json:"cycleUnitSec,omitempty"` // e.g. 300
	DurationSec  int        `json:"durationSec"`            // total seconds for this segment
	Raw          string     `json:"raw,omitempty"`          // matched token, e.g. "2 h", "3×5 min"
	FromTitle    bool       `json:"fromTitle,omitempty"`    // true when sourced from step title line
}

// InferredStepTiming is the aggregated, read-only prose timing projection for a `<step>`.
type InferredStepTiming struct {
	HasDuration  bool                  `json:"hasDuration,omitempty"`
	Duration     string                `json:"duration,omitempty"`
	DurationSec  int                   `json:"durationSec,omitempty"`
	DurationMin  int                   `json:"durationMin,omitempty"`
	HandsOnSec   int                   `json:"handsOnSec,omitempty"`
	WaitSec      int                   `json:"waitSec,omitempty"`
	Mode         ActionKind            `json:"mode,omitempty"`
	HasMode      bool                  `json:"hasMode,omitempty"`
	Overnight    bool                  `json:"overnight,omitempty"`
	FollowupHint string                `json:"followupHint,omitempty"`
	Segments     []InferredTimeSegment `json:"segments,omitempty"`
}

// ---------------------------------------------------------------------------
// Stage 1: Deterministic Temporal Mention Harvester (Exact Parity with Python)
// ---------------------------------------------------------------------------

var (
	reSTCycleMul = regexp.MustCompile(`(?i)(\d{1,2})\s*[×xX\*]\s*(\d+(?:\.\d+)?)\s*(hours?|hrs?|hr|h|mins?|minutes?|min|m|secs?|seconds?|sec|s|小时|分钟|分|秒)`)
	reSTCycleZH  = regexp.MustCompile(`(?i)(\d{1,2})\s*[次轮遍回]\s*[,，、\s]*每[次轮遍回]\s*(\d+(?:\.\d+)?)\s*(hours?|hrs?|hr|h|mins?|minutes?|min|m|secs?|seconds?|sec|s|小时|分钟|分|秒)`)
	reSTCycleEN  = regexp.MustCompile(`(?i)(\d{1,2})\s*(?:cycles?|rounds?|times?)\s*(?:of\s*)?(\d+(?:\.\d+)?)\s*(hours?|hrs?|hr|h|mins?|minutes?|min|m|secs?|seconds?|sec|s)`)

	reSTCompoundHM = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:hours?|hrs?|hr|h|小时)\s*(\d+(?:\.\d+)?)\s*(?:mins?|minutes?|min|m|分钟|分)`)

	reSTRangeDur = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:[-~–—～]|to|至|到)\s*(\d+(?:\.\d+)?)\s*(years?|yrs?|months?|mos?|weeks?|wks?|wk|days?|hours?|hrs?|hr|mins?|minutes?|min|secs?|seconds?|sec|个月|月|年|周|天|小时|分钟|分|秒|[dhms])`)

	reSTSingleDur = regexp.MustCompile(`(\d+(?:\.\d+)?)(?:\s*((?i:years?|yrs?|months?|mos?|weeks?|wks?|wk|days?|hours?|hrs?|hr|mins?|minutes?|min|secs?|seconds?|sec|个月内|个月|年|周|天|小时|分钟|分|秒))|\s*(h|H|s|d)|(m))`)

	reSTColloquial = regexp.MustCompile(`(半个小时|半小时|一刻钟|半分钟|半天)`)
	reSTOvernight  = regexp.MustCompile(`(?i)(过夜|整夜|通宵|overnight|o/n)`)
)

func isASCIIAlnumDot(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.'
}

func isASCIIAlnumDotUnderscore(r rune) bool {
	return isASCIIAlnumDot(r) || r == '_'
}

func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isForbiddenTrailing(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '/' || r == '²' || r == '³'
}

func byteSpanToRuneSpan(s string, bStart, bEnd int) (int, int) {
	rStart := len([]rune(s[:bStart]))
	rEnd := rStart + len([]rune(s[bStart:bEnd]))
	return rStart, rEnd
}

func unitToSecAndKind(unit string) (float64, string) {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "s", "sec", "secs", "second", "seconds", "秒":
		return 1.0, "sec"
	case "m", "min", "mins", "minute", "minutes", "分", "分钟":
		return 60.0, "min"
	case "h", "hr", "hrs", "hour", "hours", "小时":
		return 3600.0, "hour"
	case "d", "day", "days", "天":
		return 86400.0, "day_plus"
	case "wk", "wks", "week", "weeks", "周":
		return 7 * 86400.0, "day_plus"
	case "mo", "mos", "month", "months", "个月", "个月内", "月":
		return 30 * 86400.0, "day_plus"
	case "yr", "yrs", "year", "years", "年":
		return 365 * 86400.0, "day_plus"
	default:
		return 0, ""
	}
}

func spanOverlaps(s, e int, used [][2]int) bool {
	for _, u := range used {
		if s < u[1] && e > u[0] {
			return true
		}
	}
	return false
}

func isFalseUnitContext(runes []rune, start, end int, unitRaw string) bool {
	u := strings.TrimSpace(unitRaw)
	afterEnd := end + 4
	if afterEnd > len(runes) {
		afterEnd = len(runes)
	}
	after := strings.ToLower(string(runes[end:afterEnd]))
	beforeStart := start - 6
	if beforeStart < 0 {
		beforeStart = 0
	}
	before := strings.ToLower(string(runes[beforeStart:start]))

	if u == "分" {
		for _, pref := range []string{"之", "子", "贝", "离", "装", "散", "段", "级", "层", "液", "析", "布"} {
			if strings.HasPrefix(after, pref) {
				return true
			}
		}
		for _, k := range []string{"评分", "得分", "打分", "满分", "分数"} {
			if strings.Contains(before, k) {
				return true
			}
		}
	}
	if strings.EqualFold(u, "d") {
		for _, pref := range []string{"打印", "培养", "支架", "结构", "扫描", "重建", "模型", "成像"} {
			if strings.HasPrefix(after, pref) {
				return true
			}
		}
		rawLower := strings.ToLower(string(runes[start:end]))
		if strings.HasSuffix(before, "2") || strings.HasSuffix(before, "3") || rawLower == "2d" || rawLower == "3d" {
			after6End := end + 6
			if after6End > len(runes) {
				after6End = len(runes)
			}
			after6 := strings.ToLower(string(runes[end:after6End]))
			if len(after) > 0 {
				firstR := []rune(after)[0]
				if firstR == ' ' || firstR == '打' || firstR == '培' || firstR == '支' || firstR == '结' || firstR == '模' || firstR == '成' {
					return true
				}
				for _, k := range []string{"culture", "print", "scaffold", "model", "cell"} {
					if strings.Contains(after6, k) {
						return true
					}
				}
			}
		}
	}
	if strings.EqualFold(u, "s") || strings.EqualFold(u, "sec") {
		if strings.HasPrefix(after, "-1") || strings.HasPrefix(after, "^-1") || strings.HasPrefix(after, "⁻¹") {
			return true
		}
	}
	if strings.HasPrefix(after, "-1") || strings.HasPrefix(after, "^-1") || strings.HasPrefix(after, "⁻¹") || strings.HasPrefix(after, "/") {
		return true
	}
	if strings.HasSuffix(before, ":") {
		return true
	}
	return false
}

// HarvestTemporalMentions deterministically extracts all temporal mentions from one line in document order.
func HarvestTemporalMentions(line string) []TemporalMention {
	if line == "" {
		return nil
	}
	var (
		hasDigit     bool
		hasNonASCII  bool
		hasUnitASCII bool
		hasH         bool
		hasM         bool
		hasCycleMul  bool
		hasCycleWord bool
		hasRangeSep  bool
		hasO         bool
		hasVOrSlash  bool
	)
	for i := 0; i < len(line); i++ {
		b := line[i]
		if b >= 0x80 {
			hasNonASCII = true
			continue
		}
		if b >= '0' && b <= '9' {
			hasDigit = true
			continue
		}
		switch b {
		case 'h', 'H':
			hasUnitASCII = true
			hasH = true
		case 'm', 'M':
			hasUnitASCII = true
			hasM = true
		case 's', 'S', 'd', 'D', 'w', 'W', 'y', 'Y':
			hasUnitASCII = true
		case 'x', 'X', '*':
			hasCycleMul = true
		case 'c', 'C', 'r', 'R':
			hasCycleWord = true
		case 't', 'T':
			hasCycleWord = true
			hasRangeSep = true
		case '-', '~':
			hasRangeSep = true
		case 'o', 'O':
			hasO = true
		case 'v', 'V', '/':
			hasVOrSlash = true
		}
	}
	hasZHTimeUnit := hasNonASCII && (strings.Contains(line, "秒") || strings.Contains(line, "分") || strings.Contains(line, "时") || strings.Contains(line, "天") || strings.Contains(line, "周") || strings.Contains(line, "月") || strings.Contains(line, "年"))
	hasColloquialHint := hasNonASCII && (strings.Contains(line, "半") || strings.Contains(line, "刻"))
	hasOvernightHint := (hasNonASCII && (strings.Contains(line, "夜") || strings.Contains(line, "宵"))) || (hasO && hasVOrSlash)
	hasAnyUnit := hasUnitASCII || hasZHTimeUnit
	if !(hasDigit && hasAnyUnit) && !hasColloquialHint && !hasOvernightHint {
		return nil
	}

	var runes []rune
	ensureRunes := func() []rune {
		if runes == nil {
			runes = []rune(line)
		}
		return runes
	}
	var mentions []TemporalMention
	var used [][2]int

	checkBoundaryLeft := func(rStart int, allowUnderscore bool) bool {
		if rStart <= 0 {
			return true
		}
		prev := ensureRunes()[rStart-1]
		if allowUnderscore {
			return !isASCIIAlnumDotUnderscore(prev)
		}
		return !isASCIIAlnumDot(prev)
	}
	checkBoundaryRight := func(rEnd int) bool {
		rs := ensureRunes()
		if rEnd >= len(rs) {
			return true
		}
		return !isForbiddenTrailing(rs[rEnd])
	}

	// 1. Cycle patterns
	if hasDigit && hasAnyUnit {
		if hasCycleMul || (hasNonASCII && strings.Contains(line, "×")) {
			for _, loc := range reSTCycleMul.FindAllStringSubmatchIndex(line, -1) {
				rS, rE := byteSpanToRuneSpan(line, loc[0], loc[1])
				if !checkBoundaryLeft(rS, false) || !checkBoundaryRight(rE) || spanOverlaps(rS, rE, used) {
					continue
				}
				cnt, err1 := strconv.Atoi(line[loc[2]:loc[3]])
				val, err2 := strconv.ParseFloat(line[loc[4]:loc[5]], 64)
				unit := line[loc[6]:loc[7]]
				if err1 != nil || err2 != nil || cnt <= 1 || cnt > 50 || val <= 0 {
					continue
				}
				if isFalseUnitContext(ensureRunes(), rS, rE, unit) {
					continue
				}
				mult, ukind := unitToSecAndKind(unit)
				if mult <= 0 {
					continue
				}
				unitSec := int(math.Round(val * mult))
				totalSec := cnt * unitSec
				if totalSec < 5 {
					continue
				}
				used = append(used, [2]int{rS, rE})
				mentions = append(mentions, TemporalMention{
					Start:        rS,
					End:          rE,
					Raw:          line[loc[0]:loc[1]],
					DurationSec:  totalSec,
					IsCycle:      true,
					CycleCount:   cnt,
					CycleUnitSec: unitSec,
					UnitKind:     ukind,
				})
			}
		}
		if hasNonASCII && strings.Contains(line, "每") {
			for _, loc := range reSTCycleZH.FindAllStringSubmatchIndex(line, -1) {
				rS, rE := byteSpanToRuneSpan(line, loc[0], loc[1])
				if !checkBoundaryRight(rE) || spanOverlaps(rS, rE, used) {
					continue
				}
				cnt, err1 := strconv.Atoi(line[loc[2]:loc[3]])
				val, err2 := strconv.ParseFloat(line[loc[4]:loc[5]], 64)
				unit := line[loc[6]:loc[7]]
				if err1 != nil || err2 != nil || cnt <= 1 || cnt > 50 || val <= 0 {
					continue
				}
				if isFalseUnitContext(ensureRunes(), rS, rE, unit) {
					continue
				}
				mult, ukind := unitToSecAndKind(unit)
				if mult <= 0 {
					continue
				}
				unitSec := int(math.Round(val * mult))
				totalSec := cnt * unitSec
				if totalSec < 5 {
					continue
				}
				used = append(used, [2]int{rS, rE})
				mentions = append(mentions, TemporalMention{
					Start:        rS,
					End:          rE,
					Raw:          line[loc[0]:loc[1]],
					DurationSec:  totalSec,
					IsCycle:      true,
					CycleCount:   cnt,
					CycleUnitSec: unitSec,
					UnitKind:     ukind,
				})
			}
		}
		if hasCycleWord && hasUnitASCII {
			for _, loc := range reSTCycleEN.FindAllStringSubmatchIndex(line, -1) {
				rS, rE := byteSpanToRuneSpan(line, loc[0], loc[1])
				if !checkBoundaryLeft(rS, false) || !checkBoundaryRight(rE) || spanOverlaps(rS, rE, used) {
					continue
				}
				cnt, err1 := strconv.Atoi(line[loc[2]:loc[3]])
				val, err2 := strconv.ParseFloat(line[loc[4]:loc[5]], 64)
				unit := line[loc[6]:loc[7]]
				if err1 != nil || err2 != nil || cnt <= 1 || cnt > 50 || val <= 0 {
					continue
				}
				if isFalseUnitContext(ensureRunes(), rS, rE, unit) {
					continue
				}
				mult, ukind := unitToSecAndKind(unit)
				if mult <= 0 {
					continue
				}
				unitSec := int(math.Round(val * mult))
				totalSec := cnt * unitSec
				if totalSec < 5 {
					continue
				}
				used = append(used, [2]int{rS, rE})
				mentions = append(mentions, TemporalMention{
					Start:        rS,
					End:          rE,
					Raw:          line[loc[0]:loc[1]],
					DurationSec:  totalSec,
					IsCycle:      true,
					CycleCount:   cnt,
					CycleUnitSec: unitSec,
					UnitKind:     ukind,
				})
			}
		}
	}

	// 2. Compound hour + min
	if hasDigit && ((hasH && hasM) || (hasZHTimeUnit && strings.Contains(line, "时") && strings.Contains(line, "分"))) {
		for _, loc := range reSTCompoundHM.FindAllStringSubmatchIndex(line, -1) {
			rS, rE := byteSpanToRuneSpan(line, loc[0], loc[1])
			if !checkBoundaryLeft(rS, false) || !checkBoundaryRight(rE) || spanOverlaps(rS, rE, used) {
				continue
			}
			hVal, err1 := strconv.ParseFloat(line[loc[2]:loc[3]], 64)
			mVal, err2 := strconv.ParseFloat(line[loc[4]:loc[5]], 64)
			if err1 != nil || err2 != nil {
				continue
			}
			totalSec := int(math.Round(hVal*3600.0 + mVal*60.0))
			if totalSec <= 0 {
				continue
			}
			used = append(used, [2]int{rS, rE})
			mentions = append(mentions, TemporalMention{
				Start:       rS,
				End:         rE,
				Raw:         line[loc[0]:loc[1]],
				DurationSec: totalSec,
				UnitKind:    "hour",
			})
		}
	}

	// 3. Range durations
	if hasDigit && hasAnyUnit && (hasRangeSep || (hasNonASCII && (strings.Contains(line, "至") || strings.Contains(line, "到") || strings.Contains(line, "～") || strings.Contains(line, "—") || strings.Contains(line, "–")))) {
		for _, loc := range reSTRangeDur.FindAllStringSubmatchIndex(line, -1) {
			rS, rE := byteSpanToRuneSpan(line, loc[0], loc[1])
			if !checkBoundaryLeft(rS, false) || !checkBoundaryRight(rE) || spanOverlaps(rS, rE, used) {
				continue
			}
			lo, err1 := strconv.ParseFloat(line[loc[2]:loc[3]], 64)
			hi, err2 := strconv.ParseFloat(line[loc[4]:loc[5]], 64)
			unit := line[loc[6]:loc[7]]
			// Single-letter unit in range must be immediately attached to second number (matching Python `(?<=\d)[dhms]`)
			if len(unit) == 1 && (unit[0] == 'd' || unit[0] == 'h' || unit[0] == 'm' || unit[0] == 's' || unit[0] == 'D' || unit[0] == 'H' || unit[0] == 'M' || unit[0] == 'S') {
				if loc[6] != loc[5] {
					continue
				}
			}
			if err1 != nil || err2 != nil || lo <= 0 || hi < lo || isFalseUnitContext(ensureRunes(), rS, rE, unit) {
				continue
			}
			mult, ukind := unitToSecAndKind(unit)
			if mult <= 0 {
				continue
			}
			midSec := int(math.Round(((lo + hi) * 0.5) * mult))
			if midSec < 5 {
				continue
			}
			used = append(used, [2]int{rS, rE})
			mentions = append(mentions, TemporalMention{
				Start:       rS,
				End:         rE,
				Raw:         line[loc[0]:loc[1]],
				DurationSec: midSec,
				IsRange:     true,
				UnitKind:    ukind,
			})
		}
	}

	// 4. Single durations
	if hasDigit && hasAnyUnit {
		for _, loc := range reSTSingleDur.FindAllStringSubmatchIndex(line, -1) {
			rS, rE := byteSpanToRuneSpan(line, loc[0], loc[1])
			if !checkBoundaryLeft(rS, true) || !checkBoundaryRight(rE) || spanOverlaps(rS, rE, used) {
				continue
			}
			val, err := strconv.ParseFloat(line[loc[2]:loc[3]], 64)
			if err != nil || val <= 0 {
				continue
			}
			var unit string
			if loc[4] >= 0 && loc[5] > loc[4] {
				unit = line[loc[4]:loc[5]]
			} else if loc[6] >= 0 && loc[7] > loc[6] {
				unit = line[loc[6]:loc[7]]
			} else if loc[8] >= 0 && loc[9] > loc[8] {
				unit = line[loc[8]:loc[9]]
			}
			if unit == "" || isFalseUnitContext(ensureRunes(), rS, rE, unit) {
				continue
			}
			mult, ukind := unitToSecAndKind(unit)
			if mult <= 0 {
				continue
			}
			totalSec := int(math.Round(val * mult))
			if totalSec < 5 {
				continue
			}
			used = append(used, [2]int{rS, rE})
			mentions = append(mentions, TemporalMention{
				Start:       rS,
				End:         rE,
				Raw:         line[loc[0]:loc[1]],
				DurationSec: totalSec,
				UnitKind:    ukind,
			})
		}
	}

	// 5. Chinese colloquial durations
	if hasColloquialHint {
		for _, loc := range reSTColloquial.FindAllStringSubmatchIndex(line, -1) {
			rS, rE := byteSpanToRuneSpan(line, loc[0], loc[1])
			if spanOverlaps(rS, rE, used) {
				continue
			}
			raw := line[loc[0]:loc[1]]
			sec, ukind := 0, ""
			switch raw {
			case "半个小时", "半小时":
				sec, ukind = 1800, "min"
			case "一刻钟":
				sec, ukind = 900, "min"
			case "半分钟":
				sec, ukind = 30, "sec"
			case "半天":
				sec, ukind = 43200, "hour"
			}
			if sec <= 0 {
				continue
			}
			used = append(used, [2]int{rS, rE})
			mentions = append(mentions, TemporalMention{
				Start:       rS,
				End:         rE,
				Raw:         raw,
				DurationSec: sec,
				UnitKind:    ukind,
			})
		}
	}

	// 6. Overnight
	if hasOvernightHint {
		for _, loc := range reSTOvernight.FindAllStringSubmatchIndex(line, -1) {
			rS, rE := byteSpanToRuneSpan(line, loc[0], loc[1])
			if spanOverlaps(rS, rE, used) {
				continue
			}
			raw := line[loc[0]:loc[1]]
			low := strings.ToLower(raw)
			if low == "overnight" || low == "o/n" {
				rs := ensureRunes()
				if rS > 0 && isASCIILetter(rs[rS-1]) {
					continue
				}
				if rE < len(rs) && isASCIILetter(rs[rE]) {
					continue
				}
			}
			used = append(used, [2]int{rS, rE})
			mentions = append(mentions, TemporalMention{
				Start:       rS,
				End:         rE,
				Raw:         raw,
				IsOvernight: true,
				UnitKind:    "overnight",
			})
		}
	}

	if len(mentions) > 1 {
		sort.Slice(mentions, func(i, j int) bool {
			return mentions[i].Start < mentions[j].Start
		})
	}
	return mentions
}

// ---------------------------------------------------------------------------
// Stage 2: Directional Anchor Feature Extractor & Quantized INT8 Tiny-MLP
// ---------------------------------------------------------------------------

type stepTimeSparseFeat struct {
	bucket int
	val    float32
}

var stepTimeFullwidthReplacer = strings.NewReplacer(
	"（", "(", "）", ")", "：", ":", "，", ",", "；", ";", "。", ".",
	"～", "~", "—", "-", "–", "-", "－", "-", "×", "x", "＊", "*",
	"℃", "°c", "μ", "u", "µ", "u", "\u3000", " ", "\t", " ",
)

func normalizeStepTimeText(s string) string {
	return strings.ToLower(stepTimeFullwidthReplacer.Replace(s))
}

func fnv1a32StepTime(s string) uint32 {
	var h uint32 = 0x811c9dc5
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 0x01000193
	}
	return h
}

func hashStepTimeFeature(key string) (int, float64) {
	h := fnv1a32StepTime(key)
	bucket := int(h % stepTimeHashBuckets)
	sign := 1.0
	if ((h >> 31) & 1) == 1 {
		sign = -1.0
	}
	return bucket, sign
}

func isCJKStepTime(r rune) bool {
	return r >= 0x4E00 && r <= 0x9FFF
}

func isASCIIAlnumStepTime(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func stripClauseLeftStepTime(s string) string {
	runes := []rune(s)
	best := -1
	for i := len(runes) - 1; i >= 0; i-- {
		switch runes[i] {
		case ',', ';', '!', '?', '\n':
			if i > best {
				best = i
			}
		}
	}
	for _, joiner := range []string{" and ", " then "} {
		if idx := strings.LastIndex(s, joiner); idx >= 0 {
			endByte := idx + len(joiner) - 1
			rPos := len([]rune(s[:endByte]))
			if rPos > best {
				best = rPos
			}
		}
	}
	for i := len(runes) - 1; i >= 0; i-- {
		if runes[i] == '.' {
			prevDig := i > 0 && unicode.IsDigit(runes[i-1])
			nextDig := i+1 < len(runes) && unicode.IsDigit(runes[i+1])
			if !(prevDig && nextDig) {
				if i > best {
					best = i
				}
				break
			}
		}
	}
	if best >= 0 {
		return string(runes[best+1:])
	}
	return s
}

func stripClauseRightStepTime(s string) string {
	runes := []rune(s)
	best := len(runes)
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case ',', ';', '!', '?', '\n', ')':
			if i < best {
				best = i
			}
		}
	}
	for i := 0; i < best; i++ {
		if runes[i] == '.' {
			prevDig := i > 0 && unicode.IsDigit(runes[i-1])
			nextDig := i+1 < len(runes) && unicode.IsDigit(runes[i+1])
			if !(prevDig && nextDig) {
				best = i
				break
			}
		}
	}
	return string(runes[:best])
}

func isInsideParensStepTime(normLeft string) bool {
	depth := 0
	for _, r := range normLeft {
		if r == '(' {
			depth++
		} else if r == ')' && depth > 0 {
			depth--
		}
	}
	return depth > 0
}

func containsAnyStepTime(s string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

var (
	stTempNeedles              = []string{"°c", "37度", "4度", "25度", "室温", "常温", "冰上", "水浴", "水热", "烘箱", "烤", "on ice", "at rt", "room temp", "temp"}
	stColdStorageNeedles       = []string{"-80", "-20", "-196", "4°c", "4度", "冰箱", "液氮", "冻存", "冷藏", "冷冻", "freezer"}
	stCentrifugeShakerNeedles  = []string{"rpm", "xg", " g ", "离心", "摇床", "振荡", "超声", "涡旋", "磁力搅拌", "搅拌", "centrifug", "shake", "rock", "sonic", "vortex", "stir"}
	stLightLaserNeedles        = []string{"uv", "紫外", "蓝光", "405", "365", "808", "660", "nir", "激光", "光照", "光固化", "光交联", "照射", "irradiat", "photocross", "light"}
	stLimitComparatorNeedles   = []string{"不超过", "勿超", "勿超过", "最多", "不得超过", "小于", "以内", "至多", "至少", "不少于", "大于", "以上", "up to", "within", "no more than", "not exceed", "max ", "at least", "minimum"}
	stBeforePrepLeftNeedles    = []string{"使用前", "临用前", "用前", "实验前", "接种前", "造模前", "加药前", "提前", "预先", "prior to", "before use", "freshly prepared"}
	stBeforePrepRightNeedles   = []string{"before use", "before assay", "before lysis", "before seeding", "prior to", "前现配", "前配制", "前预热", "前取出"}
	stAfterFollowupLeftNeedles = []string{"给药后", "注射后", "处理后", "感染后", "造模后", "术后", "手术后", "转染后", "接种后", "免疫后", "损伤后", "烧伤后", "干预后", "post-", "after injection", "after dosing", "after treatment", "after surgery", "after seeding", "after transfection"}
	stAfterFollowupRightNeedles = []string{"post-treatment", "post-injection", "post-dosing", "post-surgery", "post-infection", "post-seeding", "post-transfection", "post treatment", "post injection", "after injection", "after dosing", "after treatment", "after surgery", "after seeding", "after transfection"}
	stNoteMarkers              = []string{"注:", "注意:", "注意", "提示:", "备注:", "tips:", "note:", "nb:", "warning:", "caution:"}
	stStorageVerbs             = []string{"保存", "储存", "存储", "冻存", "存放", "放置于", "避光存", "可存", "置于-80", "置于-20", "置于4°c", "store", "keep at", "kept at", "kept in", "aliquot", "stable"}
	stWaitVerbs                = []string{"孵育", "培养", "静置", "封闭", "透膜", "固定", "消化", "脱色", "浸泡", "溶胀", "交联", "显色", "水浴", "烘干", "干燥", "冻干", "冷冻干燥", "透析", "脱钙", "烤片", "浸染", "脱水", "透明", "摇菌", "平衡", "沉淀", "裂解", "反应", "染色", "杂交", "转膜", "电泳", "退火", "延伸", "煮沸", "变性", "灭菌", "高压", "紫外", "光照", "照射", "洗脱", "孵", "incubat", "cultur", "block", "permeab", "fix", "digest", "stain", "destain", "soak", "swell", "crosslink", "cure", "dry", "lyophiliz", "freeze-dry", "equilibrat", "lyse", "react", "electrophor", "transfer", "boil", "autoclave", "stand", "rest", "settle"}
	stHandsOnVerbs             = []string{"加样", "加药", "吹打", "混匀", "称量", "配制", "配液", "涂板", "划线", "接种", "灌胃", "注射", "称重", "取材", "手术", "清创", "解剖", "拍照", "成像", "观察", "读数", "上机", "吸弃", "移液", "分装", "铺板", "换液", "刮取", "研磨", "匀浆", "过滤", "抽滤", "封口", "标记", "贴标", "pipett", "seed", "weigh", "prepar", "inject", "gavage", "harvest", "dissect", "imag", "photograph", "read", "aspirat", "dispens", "aliquot", "mix", "homogeniz", "filter", "label", "plate", "count"}
	stRightValidityWords       = []string{"有效", "内使用", "内用完", "内完成", "内上", "内检测", "内读数", "稳定", "过期", "保质", "失效", "可存", "valid", "stable", "shelf", "expire", "usable"}
	stRightActionAfterHeads    = []rune{'弃', '吸', '洗', '收', '加', '测', '取', '移', '读', '离', '终', '拍', '换', '倒', '滴', '转', '上', '检', '放', '用', '观', '记', '进', '开', '停', '切', '剥', '刮', '染', '封'}
	stRightModifierDeHeads     = []string{"的", "后的", "前的", "内的", "之内的", "以上的", "后的细胞", "后细胞", "后上清", "后培养基", "后菌液", "后小鼠", "后组织", "后样品", "后样本"}
	stRightModifierDeContains  = []string{"的细胞", "的上清", "的菌液", "的样本", "的样品", "的小鼠", "的组织", "摇菌的", "were ", "was "}
	stEnPastHistLeft           = []string{"cultured for", "grown for", "incubated for", "swollen for", "fixed for", "treated for", "bacteria incubated", "cells incubated", "biofilm grown", "hydrogel swollen"}
	stEnMainHarvestLeft        = []string{"harvest", "collect", "wash ", "use ", "take ", "transfer", "aspirat", "from "}
)

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

type stepTimeBucketAcc struct {
	vals    [stepTimeHashBuckets]float64
	seen    [stepTimeHashBuckets]uint8
	touched []int
}

var stepTimeBucketPool = sync.Pool{
	New: func() any {
		return &stepTimeBucketAcc{
			touched: make([]int, 0, 96),
		}
	},
}

func (a *stepTimeBucketAcc) addHash(h uint32, w float64) {
	b := int(h % stepTimeHashBuckets)
	if a.seen[b] == 0 {
		a.seen[b] = 1
		a.touched = append(a.touched, b)
	}
	if ((h >> 31) & 1) == 1 {
		a.vals[b] -= w
	} else {
		a.vals[b] += w
	}
}

func (a *stepTimeBucketAcc) reset() {
	for _, b := range a.touched {
		a.vals[b] = 0
		a.seen[b] = 0
	}
	a.touched = a.touched[:0]
}

func fnvFeedStr(h uint32, s string) uint32 {
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 0x01000193
	}
	return h
}

func fnvFeedByte(h uint32, b byte) uint32 {
	h ^= uint32(b)
	h *= 0x01000193
	return h
}

func fnvFeedRune(h uint32, r rune) uint32 {
	var buf [utf8.UTFMax]byte
	n := utf8.EncodeRune(buf[:], r)
	for i := 0; i < n; i++ {
		h ^= uint32(buf[i])
		h *= 0x01000193
	}
	return h
}

func extractStepTimeTokensDirect(text, prefix string, acc *stepTimeBucketAcc, weight float64) {
	var cjkStack [32]rune
	cjkBuf := cjkStack[:0]
	var asciiWordBuf [16]string
	asciiWords := asciiWordBuf[:0]
	var curASCIIStack [32]byte
	curASCII := curASCIIStack[:0]

	hBase := fnvFeedStr(0x811c9dc5, prefix)
	hC1 := fnvFeedStr(hBase, "c1:")
	hC2 := fnvFeedStr(hBase, "c2:")
	hC3 := fnvFeedStr(hBase, "c3:")
	hW1 := fnvFeedStr(hBase, "w1:")
	hW2 := fnvFeedStr(hBase, "w2:")

	flushCJK := func() {
		n := len(cjkBuf)
		for i := 0; i < n; i++ {
			r0 := cjkBuf[i]
			acc.addHash(fnvFeedRune(hC1, r0), weight)
			if i+1 < n {
				r1 := cjkBuf[i+1]
				h2 := fnvFeedRune(fnvFeedRune(hC2, r0), r1)
				acc.addHash(h2, weight*1.25)
				if i+2 < n {
					h3 := fnvFeedRune(fnvFeedRune(fnvFeedRune(hC3, r0), r1), cjkBuf[i+2])
					acc.addHash(h3, weight*1.1)
				}
			}
		}
		cjkBuf = cjkBuf[:0]
	}
	flushASCII := func() {
		if len(curASCII) >= 2 {
			allDig := true
			for _, b := range curASCII {
				if b < '0' || b > '9' {
					allDig = false
					break
				}
			}
			if !allDig {
				asciiWords = append(asciiWords, string(curASCII))
			}
		}
		curASCII = curASCII[:0]
	}

	for _, r := range text {
		if isCJKStepTime(r) {
			flushASCII()
			cjkBuf = append(cjkBuf, r)
		} else if isASCIIAlnumStepTime(r) {
			flushCJK()
			curASCII = append(curASCII, byte(r))
		} else {
			flushCJK()
			flushASCII()
		}
	}
	flushCJK()
	flushASCII()

	for i, w := range asciiWords {
		acc.addHash(fnvFeedStr(hW1, w), weight*1.15)
		if i+1 < len(asciiWords) {
			h := fnvFeedStr(fnvFeedByte(fnvFeedStr(hW2, w), '_'), asciiWords[i+1])
			acc.addHash(h, weight*1.25)
		}
	}
}

func lastCJKTail(s string, maxLen int) string {
	var stack [16]rune
	chars := stack[:0]
	for _, r := range s {
		if isCJKStepTime(r) {
			chars = append(chars, r)
		}
	}
	if len(chars) > maxLen {
		chars = chars[len(chars)-maxLen:]
	}
	return string(chars)
}

func firstCJKHead(s string, maxLen int) string {
	var stack [8]rune
	chars := stack[:0]
	for _, r := range s {
		if isCJKStepTime(r) {
			chars = append(chars, r)
			if len(chars) >= maxLen {
				break
			}
		}
	}
	return string(chars)
}

func sliceRunesTail(s string, maxLen int) string {
	// Fast byte-walk from end to avoid []rune slice allocation.
	if len(s) <= maxLen {
		return s
	}
	i := len(s)
	count := 0
	for i > 0 && count < maxLen {
		_, sz := utf8.DecodeLastRuneInString(s[:i])
		i -= sz
		count++
	}
	return s[i:]
}

func sliceRunesHead(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	i := 0
	count := 0
	for i < len(s) && count < maxLen {
		_, sz := utf8.DecodeRuneInString(s[i:])
		i += sz
		count++
	}
	return s[:i]
}

func extractStepTimeFeatures(
	line string,
	mention TemporalMention,
	lineKind int,
	mentionCountOnLine int,
) ([]stepTimeSparseFeat, [stepTimeDenseDim]float32) {
	runes := []rune(line)
	start := mention.Start
	end := mention.End
	if start < 0 {
		start = 0
	}
	if end > len(runes) {
		end = len(runes)
	}
	if start > end {
		start = end
	}

	leftAll := normalizeStepTimeText(string(runes[:start]))
	rightAll := normalizeStepTimeText(string(runes[end:]))

	leftClause := strings.TrimSpace(stripClauseLeftStepTime(leftAll))
	rightClause := strings.TrimSpace(stripClauseRightStepTime(rightAll))
	leftNear := sliceRunesTail(leftClause, 10)
	leftWin := sliceRunesTail(leftClause, 20)
	rightNear := sliceRunesHead(rightClause, 8)
	rightWin := sliceRunesHead(rightClause, 16)

	acc := stepTimeBucketPool.Get().(*stepTimeBucketAcc)
	extractStepTimeTokensDirect(leftWin, "L:", acc, 1.0)
	extractStepTimeTokensDirect(leftNear, "LN:", acc, 1.2)
	extractStepTimeTokensDirect(rightWin, "R:", acc, 1.0)
	extractStepTimeTokensDirect(rightNear, "RN:", acc, 1.25)

	lt2 := lastCJKTail(leftNear, 2)
	rh2 := firstCJKHead(rightNear, 2)
	rh1 := sliceRunesHead(rh2, 1)
	if lt2 != "" && rh2 != "" {
		acc.addHash(fnvFeedStr(fnvFeedByte(fnvFeedStr(fnvFeedStr(0x811c9dc5, "LR:"), lt2), '|'), rh2), 1.6)
	}
	if lt2 != "" && rh1 != "" {
		acc.addHash(fnvFeedStr(fnvFeedByte(fnvFeedStr(fnvFeedStr(0x811c9dc5, "LR1:"), lt2), '|'), rh1), 1.4)
	}
	if rightClause == "" {
		acc.addHash(fnvFeedStr(fnvFeedStr(fnvFeedStr(0x811c9dc5, "LR_END:"), lt2), "|$"), 1.3)
	}

	acc.addHash(fnvFeedStr(fnvFeedStr(0x811c9dc5, "UK:"), mention.UnitKind), 1.0)
	if lt2 != "" {
		acc.addHash(fnvFeedStr(fnvFeedByte(fnvFeedStr(fnvFeedStr(0x811c9dc5, "UL:"), mention.UnitKind), '|'), lt2), 1.3)
	}
	if rh2 != "" {
		acc.addHash(fnvFeedStr(fnvFeedByte(fnvFeedStr(fnvFeedStr(0x811c9dc5, "UR:"), mention.UnitKind), '|'), rh2), 1.3)
	}
	acc.addHash(fnvFeedByte(fnvFeedStr(0x811c9dc5, "LK:"), byte('0'+lineKind)), 0.8)

	var normSq float64
	for _, b := range acc.touched {
		v := acc.vals[b]
		normSq += v * v
	}
	invNorm := 1.0
	if normSq > 1e-12 {
		invNorm = 1.0 / math.Sqrt(normSq)
	}
	sparse := make([]stepTimeSparseFeat, 0, len(acc.touched))
	for _, b := range acc.touched {
		v := acc.vals[b]
		if math.Abs(v) > 1e-9 {
			sparse = append(sparse, stepTimeSparseFeat{bucket: b, val: float32(v * invNorm)})
		}
	}
	acc.reset()
	stepTimeBucketPool.Put(acc)
	sort.Slice(sparse, func(i, j int) bool { return sparse[i].bucket < sparse[j].bucket })

	var d [stepTimeDenseDim]float32
	sec := mention.DurationSec
	switch {
	case mention.IsOvernight:
		d[5] = 1.0
	case sec < 60:
		d[0] = 1.0
	case sec <= 5*60:
		d[1] = 1.0
	case sec <= 20*60:
		d[2] = 1.0
	case sec <= 90*60:
		d[3] = 1.0
	case sec <= 6*3600:
		d[4] = 1.0
	case sec <= 24*3600:
		d[5] = 1.0
	default:
		d[6] = 1.0
	}

	if mention.IsOvernight {
		d[7] = 1.0
	}
	if mention.IsCycle {
		d[8] = 1.0
	}
	if mention.IsRange {
		d[9] = 1.0
	}
	if mention.UnitKind == "day_plus" {
		d[10] = 1.0
	}
	if mention.UnitKind == "sec" {
		d[11] = 1.0
	}
	if lineKind == stepLineKindTitle {
		d[12] = 1.0
	}
	if lineKind == stepLineKindTask || lineKind == stepLineKindList {
		d[13] = 1.0
	}
	if lineKind == stepLineKindQuote {
		d[14] = 1.0
	}
	if isInsideParensStepTime(leftAll) {
		d[15] = 1.0
	}
	if containsAnyStepTime(leftAll, stNoteMarkers) {
		d[16] = 1.0
	}
	if containsAnyStepTime(leftClause, stTempNeedles) || containsAnyStepTime(rightNear, stTempNeedles) {
		d[17] = 1.0
	}
	if containsAnyStepTime(leftClause, stColdStorageNeedles) || containsAnyStepTime(rightClause, stColdStorageNeedles) {
		d[18] = 1.0
	}
	if containsAnyStepTime(leftClause, stCentrifugeShakerNeedles) {
		d[19] = 1.0
	}
	if containsAnyStepTime(leftClause, stLightLaserNeedles) {
		d[20] = 1.0
	}
	rNear4 := sliceRunesHead(rightNear, 4)
	if containsAnyStepTime(leftNear, stLimitComparatorNeedles) || containsAnyStepTime(rNear4, []string{"以内", "内", "以上"}) {
		d[21] = 1.0
	}
	if containsAnyStepTime(leftClause, stBeforePrepLeftNeedles) || containsAnyStepTime(rightClause, stBeforePrepRightNeedles) {
		d[22] = 1.0
	}
	if containsAnyStepTime(leftClause, stAfterFollowupLeftNeedles) || containsAnyStepTime(rightClause, stAfterFollowupRightNeedles) {
		d[23] = 1.0
	}

	rStrip := strings.TrimLeftFunc(rightNear, unicode.IsSpace)
	rStripRunes := []rune(rStrip)
	enPastMod := containsAnyStepTime(leftClause, stEnPastHistLeft) && containsAnyStepTime(leftClause, stEnMainHarvestLeft)
	hasDe := enPastMod || containsAnyStepTime(rightNear, stRightModifierDeContains)
	if !hasDe {
		for _, h := range stRightModifierDeHeads {
			if strings.HasPrefix(rStrip, h) {
				hasDe = true
				break
			}
		}
	}
	if !hasDe && len(rStripRunes) >= 2 && rStripRunes[0] == '后' && rStripRunes[1] == '的' {
		hasDe = true
	}
	if hasDe {
		d[24] = 1.0
	}

	hasActAfter := strings.HasPrefix(rStrip, "then ") || strings.HasPrefix(rStrip, "and then ")
	if !hasActAfter && len(rStripRunes) >= 2 && rStripRunes[0] == '后' {
		for _, hr := range stRightActionAfterHeads {
			if rStripRunes[1] == hr {
				hasActAfter = true
				break
			}
		}
	}
	if hasActAfter {
		d[25] = 1.0
	}

	if containsAnyStepTime(rightClause, stRightValidityWords) {
		d[26] = 1.0
	}
	if containsAnyStepTime(leftClause, stStorageVerbs) || containsAnyStepTime(rightClause, stStorageVerbs) {
		d[27] = 1.0
	}
	if containsAnyStepTime(leftClause, stWaitVerbs) || containsAnyStepTime(rightNear, stWaitVerbs) {
		d[28] = 1.0
	}
	if containsAnyStepTime(leftClause, stHandsOnVerbs) {
		d[29] = 1.0
	}
	if len([]rune(rightClause)) <= 1 {
		d[30] = 1.0
	}
	if mentionCountOnLine > 1 {
		d[31] = 1.0
	}
	return sparse, d
}

func softmax4(logits [4]float32, temp float32) [4]float32 {
	if temp <= 0 {
		temp = 1.0
	}
	invT := 1.0 / temp
	var scaled [4]float32
	maxV := logits[0] * invT
	for i := 0; i < 4; i++ {
		v := logits[i] * invT
		scaled[i] = v
		if v > maxV {
			maxV = v
		}
	}
	var sum float64
	var exps [4]float64
	for i := 0; i < 4; i++ {
		e := math.Exp(float64(scaled[i] - maxV))
		exps[i] = e
		sum += e
	}
	var out [4]float32
	if sum <= 0 {
		return [4]float32{0.25, 0.25, 0.25, 0.25}
	}
	for i := 0; i < 4; i++ {
		out[i] = float32(exps[i] / sum)
	}
	return out
}

// ScoreTemporalMention runs the compiled-in INT8 Tiny-MLP + Temperature Scaling + conservative gate.
func ScoreTemporalMention(
	line string,
	mention TemporalMention,
	lineKind int,
	mentionCountOnLine int,
) ScoredTemporalMention {
	sparse, dense := extractStepTimeFeatures(line, mention, lineKind, mentionCountOnLine)

	var z [stepTimeZDim]float32
	w1s := stepTimeWeights.w1s
	w1d := stepTimeWeights.w1d

	for h := 0; h < stepTimeHiddenDim; h++ {
		sRowOff := h * stepTimeHashBuckets
		var sAcc float32
		for _, sf := range sparse {
			sAcc += float32(w1s[sRowOff+sf.bucket]) * sf.val
		}
		sAcc *= stepTimeW1SScales[h]

		dRowOff := h * stepTimeDenseDim
		var dAcc float32
		for j := 0; j < stepTimeDenseDim; j++ {
			if dense[j] != 0 {
				dAcc += float32(w1d[dRowOff+j]) * dense[j]
			}
		}
		dAcc *= stepTimeW1DScales[h]

		pre := sAcc + dAcc + stepTimeB1[h]
		if pre > 0 {
			z[h] = pre
		}
	}
	for j := 0; j < stepTimeDenseDim; j++ {
		z[stepTimeHiddenDim+j] = dense[j]
	}

	var rLogits [stepTimeNumRoles]float32
	wRole := stepTimeWeights.wRole
	for c := 0; c < stepTimeNumRoles; c++ {
		rowOff := c * stepTimeZDim
		var acc float32
		for k := 0; k < stepTimeZDim; k++ {
			if z[k] != 0 {
				acc += float32(wRole[rowOff+k]) * z[k]
			}
		}
		rLogits[c] = acc*stepTimeWRoleScales[c] + stepTimeBRole[c]
	}

	var aLogits [stepTimeNumAnchors]float32
	wAnc := stepTimeWeights.wAnc
	for c := 0; c < stepTimeNumAnchors; c++ {
		rowOff := c * stepTimeZDim
		var acc float32
		for k := 0; k < stepTimeZDim; k++ {
			if z[k] != 0 {
				acc += float32(wAnc[rowOff+k]) * z[k]
			}
		}
		aLogits[c] = acc*stepTimeWAncScales[c] + stepTimeBAnc[c]
	}

	rProbs := softmax4(rLogits, stepTimeTempRole)
	aProbs := softmax4(aLogits, stepTimeTempAnchor)

	bestR := 0
	for c := 1; c < stepTimeNumRoles; c++ {
		if rProbs[c] > rProbs[bestR] {
			bestR = c
		}
	}
	bestA := 0
	for c := 1; c < stepTimeNumAnchors; c++ {
		if aProbs[c] > aProbs[bestA] {
			bestA = c
		}
	}

	role := StepTimeRole(bestR)
	anchor := StepTimeAnchor(bestA)
	if role != StepTimeRoleIgnore && rProbs[bestR] < stepTimeAbstainThresh {
		role = StepTimeRoleIgnore
		anchor = StepTimeAnchorNoise
	}

	return ScoredTemporalMention{
		Mention:      mention,
		Role:         role,
		Anchor:       anchor,
		RoleConf:     rProbs[bestR],
		AnchorConf:   aProbs[bestA],
		RoleLogits:   rLogits,
		AnchorLogits: aLogits,
	}
}

// ---------------------------------------------------------------------------
// Stage 3: Step-Level Deduplication & Multi-Segment Aggregator
// ---------------------------------------------------------------------------

// ClassifyStepLineKind returns the lineKind constant for a raw line inside `<step>`.
func ClassifyStepLineKind(rawLine string) int {
	t := strings.TrimSpace(rawLine)
	switch {
	case strings.HasPrefix(t, "#"):
		return stepLineKindTitle
	case strings.HasPrefix(t, ">"):
		return stepLineKindQuote
	case reStepTaskLine.MatchString(rawLine):
		return stepLineKindTask
	case reStepBulletLine.MatchString(rawLine) || reStepOrderedLine.MatchString(rawLine):
		return stepLineKindList
	default:
		return stepLineKindProse
	}
}

// InferStepTiming analyzes all non-fenced lines inside a `<step>...</step>` block,
// filters out background noise & follow-up offsets via `step-time-kb`, deduplicates
// title↔body echoes, and aggregates separate `HandsOnSec` and `WaitSec` totals.
func InferStepTiming(lines []StepProseLine) InferredStepTiming {
	if len(lines) == 0 {
		return InferredStepTiming{}
	}
	var titleSegs []InferredTimeSegment
	var bodySegs []InferredTimeSegment
	var titleOvernight, bodyOvernight bool
	var followupHint string

	for _, ln := range lines {
		if strings.TrimSpace(ln.Text) == "" {
			continue
		}
		mentions := HarvestTemporalMentions(ln.Text)
		if len(mentions) == 0 {
			continue
		}
		isTitle := ln.LineKind == stepLineKindTitle
		for _, m := range mentions {
			scored := ScoreTemporalMention(ln.Text, m, ln.LineKind, len(mentions))
			if scored.Anchor == StepTimeAnchorFollowupOffset {
				if followupHint == "" && m.DurationSec > 0 {
					followupHint = FormatDurationCompact(time.Duration(m.DurationSec) * time.Second)
				}
				continue
			}
			if scored.Role == StepTimeRoleIgnore || scored.Anchor == StepTimeAnchorNoise {
				continue
			}
			if scored.Anchor == StepTimeAnchorOvernightWait || m.IsOvernight {
				if isTitle {
					titleOvernight = true
				} else {
					bodyOvernight = true
				}
				continue
			}
			if m.DurationSec <= 0 {
				continue
			}
			var ak ActionKind
			switch scored.Role {
			case StepTimeRoleWait:
				ak = ActionWait
			case StepTimeRoleCycle:
				// Washing / cycling involves intermittent bench handling; keep HandsOn unless >20m single cycle
				if m.CycleUnitSec >= 15*60 {
					ak = ActionWait
				} else {
					ak = ActionHandsOn
				}
			default:
				ak = ActionHandsOn
			}
			seg := InferredTimeSegment{
				Kind:         ak,
				IsCycle:      m.IsCycle || scored.Role == StepTimeRoleCycle,
				CycleCount:   m.CycleCount,
				CycleUnitSec: m.CycleUnitSec,
				DurationSec:  m.DurationSec,
				Raw:          m.Raw,
				FromTitle:    isTitle,
			}
			if isTitle {
				titleSegs = append(titleSegs, seg)
			} else {
				bodySegs = append(bodySegs, seg)
			}
		}
	}

	// Title <-> Body echo deduplication:
	// If body already breaks down the step with active durations, drop title mentions
	// that echo a body segment (~same duration & kind) or whose total is already covered by body.
	var keptSegs []InferredTimeSegment
	if len(bodySegs) > 0 {
		bodyTotal := 0
		for _, bs := range bodySegs {
			bodyTotal += bs.DurationSec
		}
		for _, ts := range titleSegs {
			echoed := false
			for _, bs := range bodySegs {
				if bs.Kind == ts.Kind {
					diff := math.Abs(float64(bs.DurationSec - ts.DurationSec))
					maxV := math.Max(float64(bs.DurationSec), float64(ts.DurationSec))
					if maxV > 0 && diff/maxV <= 0.15 {
						echoed = true
						break
					}
				}
			}
			if !echoed && bodyTotal >= ts.DurationSec {
				// Body provides a fuller breakdown than the title summary; prefer body segments.
				echoed = true
			}
			if !echoed {
				keptSegs = append(keptSegs, ts)
			}
		}
		keptSegs = append(keptSegs, bodySegs...)
	} else {
		keptSegs = append(keptSegs, titleSegs...)
	}

	overnight := bodyOvernight || titleOvernight
	var res InferredStepTiming
	res.Overnight = overnight
	res.FollowupHint = followupHint
	res.Segments = keptSegs

	for _, seg := range keptSegs {
		res.DurationSec += seg.DurationSec
		if seg.Kind == ActionWait {
			res.WaitSec += seg.DurationSec
		} else {
			res.HandsOnSec += seg.DurationSec
		}
	}

	if res.DurationSec > 0 {
		res.HasDuration = true
		res.Duration = FormatDurationCompact(time.Duration(res.DurationSec) * time.Second)
		mins := int(math.Round(float64(res.DurationSec) / 60.0))
		if mins < 1 {
			mins = 1
		}
		res.DurationMin = mins
		res.HasMode = true
		if res.WaitSec > res.HandsOnSec {
			res.Mode = ActionWait
		} else {
			res.Mode = ActionHandsOn
		}
	} else if overnight {
		res.HasMode = true
		res.Mode = ActionWait
	}
	return res
}

// applyStepProseTiming populates read-only prose-inferred duration/mode on nd
// without ever overriding explicit `<step duration="..." mode="...">` attributes.
func applyStepProseTiming(nd *StepNode, parsed parsedStepOpenTag, proseLines []StepProseLine) {
	if nd == nil {
		return
	}
	if parsed.HasDuration {
		if d, ok := ParseDurationString(parsed.Duration); ok && d > 0 {
			nd.DurationSec = int(math.Round(d.Seconds()))
		}
	}
	inf := InferStepTiming(proseLines)
	nd.InferredHandsOnSec = inf.HandsOnSec
	nd.InferredWaitSec = inf.WaitSec
	nd.InferredOvernight = inf.Overnight
	nd.InferredFollowup = inf.FollowupHint
	nd.InferredSegments = inf.Segments

	if !parsed.HasDuration && inf.HasDuration {
		nd.HasDuration = true
		nd.Duration = inf.Duration
		nd.DurationMin = inf.DurationMin
		nd.DurationSec = inf.DurationSec
		nd.DurationInferred = true
	}
	if !parsed.HasExplicitMode && inf.HasMode {
		nd.Mode = inf.Mode
		nd.ActionKind = inf.Mode
		nd.ModeInferred = true
	}
}

