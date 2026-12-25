package asterdoc

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// HeadingRoleDecision is the three-zone confidence-gated role assigned to a
// standard Markdown heading (`#` / `##` / `###`).
type HeadingRoleDecision uint8

const (
	// HeadingRoleSection means the heading is confidently a narrative/structural section (p <= 0.25).
	HeadingRoleSection HeadingRoleDecision = 0
	// HeadingRoleNeutral means the heading falls in the ambiguous band (0.25 < p < 0.75) and
	// defaults to a plain Markdown heading unless explicitly annotated.
	HeadingRoleNeutral HeadingRoleDecision = 1
	// HeadingRoleStep means the heading is confidently an executable experimental step (p >= 0.75).
	HeadingRoleStep HeadingRoleDecision = 2
)

// String returns the canonical label for d.
func (d HeadingRoleDecision) String() string {
	switch d {
	case HeadingRoleStep:
		return "step"
	case HeadingRoleSection:
		return "section"
	default:
		return "neutral"
	}
}

// HeadingRoleContext carries lightweight lexical and structural signals extracted
// from one Markdown heading and its enclosing document context.
type HeadingRoleContext struct {
	Heading         string
	Level           int
	ParentHeading   string
	ParentIsStep    bool
	HasCheckbox     bool
	HasTimeTempDose bool
	HasLabBlock     bool
	HasProsePara    bool
	HasImageOrTable bool
	RelPos          float64
}

const (
	headingKBMagicContext uint32 = 0x484B4331 // "HKC1"
	headingKBTextBuckets  int    = 6144
	headingKBParentBucket int    = 4096
	headingKBStructSlots  int    = 64

	// Three-zone confidence gating thresholds.
	HeadingRoleStepThreshold    = 0.75
	HeadingRoleSectionThreshold = 0.25
)

type headingKBModel struct {
	rawSize     int
	bias        float32
	textScale   float32
	parentScale float32
	structScale float32
	textW       []int8
	parentW     []int8
	structW     []int8
}

var (
	reHeadingKBNumbered     = regexp.MustCompile(`^(?:\d+(?:\.\d+)*[.、:：)）]?\s*|[一二三四五六七八九十]+[、.：:]\s*|步骤\s*\d+|(?i)step\s*\d+)`)
	reHeadingKBStrip        = regexp.MustCompile(`^(?:\d+(?:\.\d+)*[.、:：)）]?\s*|步骤\s*\d+[.、:：\s]*|(?i)step\s*\d+[.、:：\s]*)`)
	reHeadingKBActionUnit   = regexp.MustCompile(`(?i)(\d+\s*(?:°c|℃|c\b|min|h\b|hr|s\b|sec|ml|μl|ul|l\b|mg|μg|ug|g\b|kg|mm\b|μm|um|nm|m\b|rpm|v\b|ma\b|%|1:\d+|×\s*g|xg|次|遍|轮|cycles?|times?)|过夜|overnight|rt\b|室温|冰上|on ice|预冷|ice-cold)`)
	reHeadingKBTimePrefix   = regexp.MustCompile(`(?i)^(?:day\s*\d+|d\d+|第[一二三四五六七八九十\d]+天|t\d+|\d{1,2}:\d{2})(?:\s|$|[-–—:：])`)
	reHeadingKBRangeTL      = regexp.MustCompile(`(?i)(?:day\s*\d+\s*[-–—~到至]\s*(?:day\s*)?\d+|d\d+\s*[-–—~到至]\s*d?\d+|第[一二三四五六七八九十\d]+[-–—~到至]第?[一二三四五六七八九十\d]+天)`)
	reHeadingKBParentStep   = regexp.MustCompile(`(?i)(实验步骤|操作步骤|实验流程|具体步骤|主要步骤|步骤|流程|方案|操作|steps?|methods?|procedures?|protocols?|workflow|execution)`)
	reHeadingKBParentSec    = regexp.MustCompile(`(?i)(研究背景|实验背景|背景|实验目的|目的|实验结果|结果与讨论|结果分析|数据分析|结果|讨论与展望|讨论|结论|展望|摘要|总结|附录|附表|附件|参考文献|参考|注意事项|安全|偏离|background|introduction|objective|purpose|aims?|results?|discussion|conclusion|outlook|analysis|summary|abstract|appendix|supplementary|references?|notes?|safety|deviation|overview)`)
	reHeadingKBContainer    = regexp.MustCompile(`(?i)^(?:\d+(?:\.\d+)*[.、:：)）]?\s*)?(?:实验步骤|操作步骤|实验流程|具体步骤|研究方法|实验方法|步骤|方法|流程|实验结果|结果与讨论|结果分析|数据分析|结果|讨论与展望|讨论|结论与展望|结论|研究背景|实验背景|背景|实验目的|目的|实验材料与仪器|实验材料|材料与试剂|材料与方法|仪器与试剂|试剂与耗材|试剂清单|摘要|总结|参考文献|附录|附表|注意事项|安全警示|偏离记录|methods?|materials?\s*(?:and|&)\s*(?:methods?|reagents?|instruments?|equipment)|experimental\s+(?:procedure|protocol|background|design|section)|procedures?|protocols?|protocol\s+execution|results?\s*(?:and|&)\s*discussion|results?|data\s+analysis|discussion|background|introduction|objectives?|conclusions?|abstract|summary|references?|appendix|supplementary|troubleshooting|safety\s+notes?|protocol\s+deviations?)(?:[（(][^）)]*[）)])?\s*$`)
	reHeadingKBExplicitStep = regexp.MustCompile(`(?i)^(?:步骤\s*\d+|step\s*\d+)(?:\s|$|[.、:：—\-])`)
	reHeadingKBBodyCheckbox = regexp.MustCompile(`(?m)^[ \t]*[-*+][ \t]+\[[ xX]\]`)
	reHeadingKBBodyImage    = regexp.MustCompile(`(?m)(?:!\[\[|!\[[^\]]*\]\(|^\|.+\|$)`)

	defaultHeadingKB *headingKBModel
)

func init() {
	raw, err := base64.StdEncoding.DecodeString(headingKBWeightsB64)
	if err != nil {
		panic(fmt.Sprintf("asterdoc: decode heading KB base64: %v", err))
	}
	m, err := decodeHeadingKBModel(raw)
	if err != nil {
		panic(fmt.Sprintf("asterdoc: decode heading KB binary: %v", err))
	}
	defaultHeadingKB = m
}

// HeadingRoleModelSizeBytes returns the decoded int8 weight binary size in bytes.
func HeadingRoleModelSizeBytes() int {
	if defaultHeadingKB == nil {
		return 0
	}
	return defaultHeadingKB.rawSize
}

func decodeHeadingKBModel(data []byte) (*headingKBModel, error) {
	r := bytes.NewReader(data)
	var magic uint32
	if err := binary.Read(r, binary.LittleEndian, &magic); err != nil {
		return nil, err
	}
	if magic != headingKBMagicContext {
		return nil, fmt.Errorf("unexpected heading KB magic: %#x", magic)
	}
	var nText, nParent, nStruct uint16
	if err := binary.Read(r, binary.LittleEndian, &nText); err != nil {
		return nil, err
	}
	if err := binary.Read(r, binary.LittleEndian, &nParent); err != nil {
		return nil, err
	}
	if err := binary.Read(r, binary.LittleEndian, &nStruct); err != nil {
		return nil, err
	}
	m := &headingKBModel{rawSize: len(data)}
	if err := binary.Read(r, binary.LittleEndian, &m.bias); err != nil {
		return nil, err
	}
	if err := binary.Read(r, binary.LittleEndian, &m.textScale); err != nil {
		return nil, err
	}
	if err := binary.Read(r, binary.LittleEndian, &m.parentScale); err != nil {
		return nil, err
	}
	if err := binary.Read(r, binary.LittleEndian, &m.structScale); err != nil {
		return nil, err
	}
	readI8 := func(n int) ([]int8, error) {
		raw := make([]byte, n)
		if _, err := r.Read(raw); err != nil {
			return nil, err
		}
		out := make([]int8, n)
		for i, b := range raw {
			out[i] = int8(b)
		}
		return out, nil
	}
	var err error
	if m.textW, err = readI8(int(nText)); err != nil {
		return nil, err
	}
	if m.parentW, err = readI8(int(nParent)); err != nil {
		return nil, err
	}
	if m.structW, err = readI8(int(nStruct)); err != nil {
		return nil, err
	}
	return m, nil
}

func headingKBFNV1aSign(s string, salt uint32, n int) (int, float32) {
	var h uint32 = 2166136261 ^ salt
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	sign := float32(1.0)
	if (h & 0x80000000) != 0 {
		sign = -1.0
	}
	return int((h & 0x7fffffff) % uint32(n)), sign
}

func extractHeadingKBTextFeatures(text string, salt uint32, nBuckets int, outIdx *[]int, outSign *[]float32) {
	cleaned := strings.ToLower(strings.TrimSpace(text))
	if cleaned == "" {
		return
	}
	stripped := strings.TrimSpace(reHeadingKBStrip.ReplaceAllString(cleaned, ""))
	if stripped == "" {
		stripped = cleaned
	}
	add := func(tok string) {
		idx, sg := headingKBFNV1aSign(tok, salt, nBuckets)
		*outIdx = append(*outIdx, idx)
		*outSign = append(*outSign, sg)
	}
	var wordBuf strings.Builder
	var words []string
	var cjkRunes []rune
	flushWord := func() {
		if wordBuf.Len() > 0 {
			w := wordBuf.String()
			words = append(words, w)
			add("w:" + w)
			wordBuf.Reset()
		}
	}
	flushCJK := func() {
		if len(cjkRunes) == 0 {
			return
		}
		for i := 0; i < len(cjkRunes); i++ {
			add("c1:" + string(cjkRunes[i]))
			if i+2 <= len(cjkRunes) {
				add("c2:" + string(cjkRunes[i:i+2]))
			}
			if i+3 <= len(cjkRunes) {
				add("c3:" + string(cjkRunes[i:i+3]))
			}
		}
		if len(cjkRunes) >= 2 {
			add("ce:" + string(cjkRunes[len(cjkRunes)-2:]))
		}
		cjkRunes = cjkRunes[:0]
	}
	for _, r := range stripped {
		if unicode.Is(unicode.Han, r) {
			flushWord()
			cjkRunes = append(cjkRunes, r)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			flushCJK()
			wordBuf.WriteRune(r)
		} else {
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()
	for i := 0; i+1 < len(words); i++ {
		add("wb:" + words[i] + "_" + words[i+1])
	}
	if len(words) > 0 {
		add("wf:" + words[0])
		add("wl:" + words[len(words)-1])
	}
}

func headingKBSigmoid(z float64) float64 {
	if z > 35 {
		return 1.0
	}
	if z < -35 {
		return 0.0
	}
	return 1.0 / (1.0 + math.Exp(-z))
}

func (m *headingKBModel) predictProb(ctx HeadingRoleContext) float64 {
	if m == nil {
		return 0.5
	}
	var tIdx, pIdx []int
	var tSign, pSign []float32
	tIdx = make([]int, 0, 24)
	tSign = make([]float32, 0, 24)
	extractHeadingKBTextFeatures(ctx.Heading, 0x13579BDF, len(m.textW), &tIdx, &tSign)

	pTrim := strings.TrimSpace(ctx.ParentHeading)
	if pTrim != "" {
		pIdx = make([]int, 0, 16)
		pSign = make([]float32, 0, 16)
		extractHeadingKBTextFeatures(pTrim, 0x2468ACE1, len(m.parentW), &pIdx, &pSign)
	}

	z := float64(m.bias)
	if len(tIdx) > 0 && m.textScale != 0 {
		normT := float64(m.textScale) / math.Sqrt(float64(len(tIdx)))
		for j, idx := range tIdx {
			z += float64(m.textW[idx]) * float64(tSign[j]) * normT
		}
	}
	if len(pIdx) > 0 && m.parentScale != 0 {
		normP := float64(m.parentScale) / math.Sqrt(float64(len(pIdx)))
		for j, idx := range pIdx {
			z += float64(m.parentW[idx]) * float64(pSign[j]) * normP
		}
	}
	if m.structScale != 0 {
		sc := float64(m.structScale)
		addSlot := func(slot int) {
			if slot >= 0 && slot < len(m.structW) {
				z += float64(m.structW[slot]) * sc
			}
		}

		h := strings.TrimSpace(ctx.Heading)
		lower := strings.ToLower(h)
		hasNum := reHeadingKBNumbered.MatchString(h)
		hasActionUnit := reHeadingKBActionUnit.MatchString(lower)
		hasTimePrefix := reHeadingKBTimePrefix.MatchString(lower)
		hasRangeTL := reHeadingKBRangeTL.MatchString(lower)
		hasArrowOrColon := strings.ContainsAny(h, "→:：")
		runeCount := utf8.RuneCountInString(strings.TrimSpace(reHeadingKBStrip.ReplaceAllString(h, "")))
		isExplicitStep := reHeadingKBExplicitStep.MatchString(h)

		if hasNum {
			addSlot(0)
		}
		if hasActionUnit {
			addSlot(1)
		}
		if hasTimePrefix && !hasRangeTL {
			addSlot(2)
		}
		if hasRangeTL {
			addSlot(3)
		}
		if hasArrowOrColon {
			addSlot(4)
		}
		if runeCount <= 6 {
			addSlot(5)
		}
		if runeCount >= 16 {
			addSlot(6)
		}
		if strings.Contains(h, "°C") || strings.Contains(h, "℃") || strings.Contains(lower, "min") || strings.Contains(lower, "过夜") {
			addSlot(7)
		}
		if strings.ContainsAny(h, "与和&") {
			addSlot(8)
		}
		if isExplicitStep {
			addSlot(9)
		}

		pNone := pTrim == ""
		switch ctx.Level {
		case 1:
			addSlot(10)
		case 2:
			addSlot(11)
		default:
			addSlot(12)
		}
		if pNone {
			addSlot(13)
		} else {
			addSlot(14)
		}
		if ctx.HasCheckbox {
			addSlot(15)
		}
		if ctx.HasTimeTempDose {
			addSlot(16)
		}
		if ctx.HasLabBlock {
			addSlot(17)
		}
		if ctx.HasProsePara {
			addSlot(18)
		}
		if ctx.HasImageOrTable {
			addSlot(19)
		}
		rel := ctx.RelPos
		if rel < 0 {
			rel = 0
		} else if rel > 1 {
			rel = 1
		}
		if rel < 0.20 {
			addSlot(20)
		} else if rel <= 0.78 {
			addSlot(21)
		} else {
			addSlot(22)
		}
		if ctx.HasCheckbox || ctx.HasLabBlock {
			addSlot(23)
		}
		if ctx.HasProsePara && !ctx.HasCheckbox && !ctx.HasLabBlock {
			addSlot(24)
		}
		if ctx.HasTimeTempDose && !ctx.HasProsePara {
			addSlot(25)
		}
		if ctx.HasTimeTempDose && ctx.HasProsePara {
			addSlot(26)
		}
		if ctx.HasImageOrTable && ctx.HasProsePara {
			addSlot(27)
		}
		if ctx.HasImageOrTable && ctx.HasCheckbox {
			addSlot(28)
		}
		if ctx.Level == 3 && !pNone {
			addSlot(29)
		}
		if ctx.Level == 2 && pNone {
			addSlot(30)
		}
		if hasNum && ctx.HasProsePara && !ctx.HasCheckbox {
			addSlot(31)
		}
		if hasNum && (ctx.HasCheckbox || ctx.HasLabBlock) {
			addSlot(32)
		}
		if hasTimePrefix && !hasRangeTL && !ctx.HasProsePara {
			addSlot(33)
		}
		if hasTimePrefix && ctx.HasProsePara && !ctx.HasCheckbox {
			addSlot(34)
		}
		if rel > 0.78 && !ctx.HasCheckbox && !ctx.HasLabBlock && !(ctx.HasTimeTempDose && !ctx.HasProsePara) {
			addSlot(35)
		}
		if rel < 0.20 && ctx.HasProsePara && !ctx.HasCheckbox {
			addSlot(36)
		}
		if !ctx.HasCheckbox && !ctx.HasLabBlock && !ctx.HasTimeTempDose && ctx.HasProsePara {
			addSlot(37)
		}
		bareBody := !ctx.HasCheckbox && !ctx.HasLabBlock && !ctx.HasProsePara && !ctx.HasImageOrTable
		if bareBody {
			addSlot(38)
		}
		if runeCount <= 6 && !ctx.HasProsePara {
			addSlot(39)
		}
		if ctx.Level == 2 && ctx.HasCheckbox {
			addSlot(40)
		}
		if ctx.Level == 1 && !ctx.HasCheckbox && !ctx.HasLabBlock {
			addSlot(41)
		}
		if ctx.HasImageOrTable && !ctx.HasCheckbox && !ctx.HasLabBlock {
			addSlot(42)
		}
		if ctx.HasTimeTempDose && !ctx.HasImageOrTable && !ctx.HasProsePara {
			addSlot(43)
		}

		// Parent-role x level interactions to eliminate level=3 positive prior bias.
		// Never let ParentIsStep override an explicit section/container heading (e.g. `### 注意事项`).
		isContainer := reHeadingKBContainer.MatchString(h)
		pStep := (!pNone && reHeadingKBParentStep.MatchString(pTrim)) || (ctx.ParentIsStep && !isContainer)
		pSec := !pNone && !ctx.ParentIsStep && reHeadingKBParentSec.MatchString(pTrim)
		onlyPStep := pStep && !pSec
		onlyPSec := pSec && !pStep
		if onlyPStep {
			addSlot(44)
		}
		if onlyPSec {
			addSlot(45)
		}
		if ctx.Level == 3 && onlyPStep {
			addSlot(46)
		}
		if ctx.Level == 3 && onlyPSec {
			addSlot(47)
		}
		if ctx.Level == 2 && onlyPStep {
			addSlot(48)
		}
		if ctx.Level == 2 && onlyPSec {
			addSlot(49)
		}
		if onlyPStep && bareBody {
			addSlot(50)
		}
		if onlyPSec && bareBody {
			addSlot(51)
		}
		if reHeadingKBContainer.MatchString(h) {
			addSlot(52)
		}
		if isExplicitStep {
			addSlot(53)
		}
		if ctx.Level == 3 && onlyPSec && !ctx.HasCheckbox && !ctx.HasLabBlock {
			addSlot(54)
		}
		if ctx.Level == 3 && onlyPStep && !ctx.HasProsePara {
			addSlot(55)
		}
	}
	return headingKBSigmoid(z)
}

// ClassifyHeadingRole classifies a standard Markdown heading as an executable step,
// a narrative section, or neutral using the embedded <15 KB int8 quantized model
// with three-zone confidence gating:
//   - p >= 0.75 -> HeadingRoleStep
//   - p <= 0.25 -> HeadingRoleSection
//   - otherwise -> HeadingRoleNeutral
func ClassifyHeadingRole(ctx HeadingRoleContext) (prob float64, decision HeadingRoleDecision) {
	prob = defaultHeadingKB.predictProb(ctx)
	switch {
	case prob >= HeadingRoleStepThreshold:
		return prob, HeadingRoleStep
	case prob <= HeadingRoleSectionThreshold:
		return prob, HeadingRoleSection
	default:
		return prob, HeadingRoleNeutral
	}
}

// ExtractHeadingBodySignals scans the raw Markdown body beneath a heading (up to
// the next heading or thematic break) and derives lightweight structural signals
// for ClassifyHeadingRole without requiring an AST.
func ExtractHeadingBodySignals(body string) (hasCheckbox, hasTimeTempDose, hasLabBlock, hasProsePara, hasImageOrTable bool) {
	if strings.TrimSpace(body) == "" {
		return false, false, false, false, false
	}
	hasCheckbox = reHeadingKBBodyCheckbox.MatchString(body)
	hasLabBlock = strings.Contains(body, "```asterlab")
	hasTimeTempDose = reHeadingKBActionUnit.MatchString(strings.ToLower(body))
	hasImageOrTable = reHeadingKBBodyImage.MatchString(body)

	// Treat non-list narrative paragraphs as prose, while keeping single concise
	// operational instruction sentences (e.g. "每孔加入 150 μL RIPA，冰上孵育 15 min。")
	// from falsely tripping the narrative-prose section penalty.
	inFence := false
	proseLines := 0
	for _, rawLine := range strings.Split(body, "\n") {
		tr := strings.TrimSpace(rawLine)
		if tr == "" {
			continue
		}
		if strings.HasPrefix(tr, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(tr, "<!--") || strings.HasPrefix(tr, "- ") || strings.HasPrefix(tr, "* ") || strings.HasPrefix(tr, "+ ") || strings.HasPrefix(tr, "|") || strings.HasPrefix(tr, "!") || reStepOrderedLine.MatchString(tr) {
			continue
		}
		rc := utf8.RuneCountInString(tr)
		if rc >= 24 {
			proseLines++
			lineHasAction := reHeadingKBActionUnit.MatchString(strings.ToLower(tr))
			if !lineHasAction || rc >= 64 || proseLines >= 2 {
				hasProsePara = true
				break
			}
		}
	}
	return hasCheckbox, hasTimeTempDose, hasLabBlock, hasProsePara, hasImageOrTable
}

// Embedded int8 quantized signed-feature-hashing model (HKC1, 10330 bytes = 10.09 KB).
const headingKBWeightsB64 = 
	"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" +
	"AAAAAP8BAP8A/wQAAAACAAAA/wAFAP8AAAD/GAAA6QAAAfUCAPoMAP8AAAAAAMUAAPcAAAEAAAAB" +
	"AAAAAP4AAAAAAP8AAAB+AQAAAEruAAAAAAALAAAAAAAAAAAAAgEA/9cA1fcAAP8AAAAAAA3/AAAE" +
	"AAAAAAwA//YAAv8AAAAAAAD/AP/4AP8AAP0A/wAAAAD/K+8A//8AAAD8AAADAP7NAAAAAgAAAAIA" +
	"AAAAAAAAAAAAAABJAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA9wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAARAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAzgAAAAAAAAAAAAAAAAAAAAAAAAACAAAAAAAAAAAAAAAAAAAAAAAAGgAAEQAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAACAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"FQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAOQAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAADQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADwCQAAAAAAAAAAAA0A" +
	"AAAAAAAAAAAAAAAAABUAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAEYAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADvAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAzgAAAAAAAAAQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAOQAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAHAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADQAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"5gAAAB3kAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAgAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAA7AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAIwAAAAAAAAAAAAAAAAAAADvAAAA" +
	"AAAAABwAAAAAABcAAAAAAAAAAAAAAAAADQAAAAAAAAAAAAAAAAD3AAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAA7wAAAAAAABwAAAAAAAAAAAAAAAAAAAAAAAB0AAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAA9wAAAAARAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAADvAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAcAAAA" +
	"AAAAAAAAAAAAAAAAQQAAAAAAAAAAAAAAAAAAAAAAAAAAAOkAAAAAAAAAAAAAAAAABwAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAADsAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAADFAAAAAAAAAAAAAAAAAAAAFwAAAAAAAAAAAAAAAAAAAAAAAAAAAO8A" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA7wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAACzAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAD1AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAA5AAAAAAAAAAAAAAAAADgAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADpAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAB0AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAkA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA7wAAAAAAAOMAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADp6wAAAAAAAAAAAAAAAAAAAAAAAAAAAH8A" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAADvAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADAAAAAAAO8AAAAAAAAAAAAA" +
	"AAAAAAkAABEAAAAAAAAgAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAOQAAAAAAAAAAAAAAAAAAL8AAACzAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAGgAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABwAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAADpEQAAAAAAAAAAFwAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAB0AAAAAAAAAAAAAAAAAAAAAAAAAzgAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAcAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAO8AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAMAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAC/AAAAAAAA" +
	"AAAAAAAAAAAAAAAAAADzAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAM4AAADpAAAAAAA7AAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADvABUA" +
	"AAAAAAAA7wAAAAAAAAAAAAAAAADnAAAAABEAAAAAAAAAAAAAAAAAAAAAAAAAADIAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAb" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA0AAA5AAAAAAXAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AOsAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"AAAAAAAADQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" +
	"9wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAXAAAAAAAA" +
	"AAAAAAAA3zId+wIA9hX6PekG//8EHQ8J4ff2ENwd4Rbp7BkABOgQIvbc5eMRCiXp7DEi0xvRFPoi" +
	"xYE90RsAAAAAAAAAAA=="
