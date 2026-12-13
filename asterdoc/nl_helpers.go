package asterdoc

import (
	"regexp"
	"strings"

	"github.com/LLLin000/astercore/scimath"
)

var (
	reNLListPrefix = regexp.MustCompile(`^[ \t]*(?:[-*+•·▪‣⁃][ \t]+(?:\[[ xX]\][ \t]+)?|\d+[.)][ \t]+)`)
	reNLConc       = regexp.MustCompile(`(\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)\s*(mg/mL|ug/mL|µg/mL|μg/mL|ng/mL|mg/ml|ug/ml|µg/ml|μg/ml|ng/ml|mM|uM|µM|μM|nM|M)(?:[^a-zA-Z/]|$)`)
	reNLPercentWV  = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*%\s*(?:\(?\s*w/v\s*\)?)?`)
	reNLMW         = regexp.MustCompile(`(?i)(?:MW|分子量)\s*[=:：]?\s*(\d+(?:\.\d+)?)`)
	reNLPlateFmt   = regexp.MustCompile(`(4|6|12|24|48|96|384)\s*孔板?`)
)

func CleanNLSentence(raw string) string {
	s := strings.TrimSpace(raw)
	if hs, ok := ParseHeadingStepLine(s); ok {
		return strings.TrimSpace(hs.Title)
	}
	s = reNLListPrefix.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func concFactorToBase(unit string) (scale float64, family string) {
	if s, f := scimath.ConcFactorToBase(unit); f != "" {
		return s, f
	}
	return 1, scimath.NormalizeUnit(unit)
}
