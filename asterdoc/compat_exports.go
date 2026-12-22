package asterdoc

import (
	"regexp"

	"github.com/LLLin000/AsterCore/analysis"
	"github.com/LLLin000/AsterCore/scimath"
)

// Exported thin helpers so downstream UI layers (e.g. AsterLab mygo-run) can reuse
// AsterCore's single-source-of-truth backend logic without forking asterdoc files.

var (
	ReFootnoteDefLine   = reFootnoteDefLine
	RePlainHeadingLine  = rePlainHeadingLine
	ReStepOrderedLine   = reStepOrderedLine
	ReThematicBreakLine = reThematicBreakLine
)

func CountLeadingBackticks(trimmed string) int                      { return countLeadingBackticks(trimmed) }
func IsClosingBacktickFence(trimmed string, minTicks int) bool      { return isClosingBacktickFence(trimmed, minTicks) }
func FlattenModules(modules []Module) ([]Module, map[string]bool)   { return flattenModules(modules) }
func NumOrZero(v any) float64                                       { return numOrZero(v) }
func NumOrDefault(raw any, def float64) float64                     { return numOrDefault(raw, def) }
func ParseModuleWith(body string, start, end int, r *Registry) (Module, error) {
	return parseModuleWith(body, start, end, r)
}
func NormalizeYAMLValue(v any) any                                  { return normalizeYAMLValue(v) }
func NormalizeGroups(g map[string][]string) map[string][]string     { return normalizeGroups(g) }
func NormalizeSamples(s map[string]string) map[string]string        { return normalizeSamples(s) }
func NormalizeRoles(r map[string]string) map[string]string          { return normalizeRoles(r) }
func NormalizeReplicates(r map[string]int) map[string]int           { return normalizeReplicates(r) }
func NormalizeFactors(f map[string]map[string]string) map[string]map[string]string {
	return normalizeFactors(f)
}
func NormalizeWellList(wells []string) []string                     { return normalizeWellList(wells) }
func FactorSignatureMap(f map[string]map[string]string) map[string]string {
	return factorSignatureMap(f)
}
func ValidatePlate(plate Plate) error                               { return validatePlate(plate) }
func ValidWell(well string, geometry Geometry) bool                 { return validWell(well, geometry) }
func QuantitySeconds(val any) int                                   { return quantitySeconds(val) }
func TimerBudgetSec(data map[string]any) (int, int, bool)           { return timerBudgetSec(data) }
func DocPlannedParamFloat(doc *Document, key string) (float64, string, bool) {
	return docPlannedParamFloat(doc, key)
}
func CalcStringSlice(raw any) []string                              { return calcStringSlice(raw) }
func SanitizeCalcVar(s string) string                               { return sanitizeCalcVar(s) }
func BoolValue(m map[string]any, key string) bool                   { return boolValue(m, key) }
func NormalizeStdModel(s string) analysis.StandardCurveModel        { return normalizeStdModel(s) }
func PointXY(pm map[string]any) (float64, float64, bool)            { return pointXY(pm) }
func ParseStandardPoints(inMap map[string]any) []analysis.StandardPoint {
	return parseStandardPoints(inMap)
}
func ParseUnknownInputs(inMap map[string]any) []analysis.UnknownSampleInput {
	return parseUnknownInputs(inMap)
}
func CalcInputsMap(data map[string]any) map[string]any              { return calcInputsMap(data) }
func BuildWave1CellSeedingInputs(doc *Document, data map[string]any, actuals *CalcActualContext) (Wave1SeedingInputs, error) {
	return buildWave1CellSeedingInputs(doc, data, actuals)
}
func BuildWave1RatioInput(doc *Document, data map[string]any) (scimath.RatioDilutionInput, error) {
	return buildWave1RatioInput(doc, data)
}
func Round4(v float64) float64                                      { return round4(v) }
func CloneAnyMap(src map[string]any) map[string]any                 { return cloneAnyMap(src) }
func GeometryFor(format int) (Geometry, bool)                       { return geometryFor(format) }
func RowLabel(index int) string                                     { return rowLabel(index) }
func ValidateReadoutFields(data map[string]any) error               { return validateReadoutFields(data) }
func ExtractReagentName(text string) string                         { return extractReagentName(text) }
func BuiltinDescriptor(kind string) Descriptor                      { return builtinDescriptor(kind) }
func DescriptorFor(kind string, schema int) Descriptor              { return descriptorFor(kind, schema) }
func SpecValidator(kind string) func(map[string]any) error          { return specValidator(kind) }
func SpecValidatorFor(kind string, schema int) func(map[string]any) error {
	return specValidatorFor(kind, schema)
}
type SpecModule = specModule
func SpecKey(kind string, schema int) string { return specKey(kind, schema) }
func ValidateSpecModule(m SpecModule, sdkVersion string) error {
	return validateSpecModule(m, sdkVersion)
}
func SourceHash(source string) string                               { return sourceHash(source) }
func QuantityParts(value any) (float64, string, error)              { return quantityParts(value) }
func NumericValue(value any) (float64, bool)                        { return numericValue(value) }
func NormalizeUnitSymbol(symbol string) string                      { return normalizeUnitSymbol(symbol) }
func IsKnownUnit(symbol string) bool {
	_, ok := unitFor(symbol)
	return ok
}

// LookupSpec returns the Descriptor and Validate function from a pure core Registry.
func (r *Registry) CoreSupported() []string { return r.supported() }

// Expose regex pointer check helper to avoid unused import lint if changed.
var _ *regexp.Regexp
