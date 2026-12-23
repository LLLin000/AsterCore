package asterdoc

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Foundation v1 validates the named unit subset in spec/units.json, including
// the additional OperationSpec v2 laboratory units, with a deterministic
// compositional UCUM fallback for arbitrary compound units. Conversions are
// explicit and never rewrite the authored value or unit.
//
//go:embed spec/units.json
var unitSpecJSON []byte

type unitSpecFile struct {
	SchemaVersion int        `json:"schemaVersion"`
	Units         []unitSpec `json:"units"`
}

type unitSpec struct {
	Symbol    string  `json:"symbol"`
	Dimension string  `json:"dimension"`
	Factor    float64 `json:"factor"`
}

// unitDim holds exact integer exponents for the canonical dimensional basis.
// SI-derived mechanical/electrical units (N, Pa, bar, J, W, V, ohm, S, F, Hz,
// eV, L, M) are decomposed into SI base dimensions so equivalents like
// N/mm2 == MPa, mS/cm == 1/(10*ohm*cm), and M-1*cm-1 == L/(mol*cm) unify
// naturally while lab-specific orthogonal counts/scales remain distinct.
type unitDim struct {
	mass         int // g
	length       int // m
	time         int // s
	amount       int // mol
	current      int // A
	temp         int // K / Cel delta
	dalton       int // Da
	seqlen       int // bp
	activity     int // U
	absorbance   int // OD / AU
	cfu          int // CFU
	cells        int // cells
	events       int // events
	luminescence int // RLU
	fluorescence int // RFU
	decade       int // dec
	cv           int // CV
	ph           int // pH
	pixels       int // px
}

func (d *unitDim) add(other unitDim, mult int) {
	d.mass += other.mass * mult
	d.length += other.length * mult
	d.time += other.time * mult
	d.amount += other.amount * mult
	d.current += other.current * mult
	d.temp += other.temp * mult
	d.dalton += other.dalton * mult
	d.seqlen += other.seqlen * mult
	d.activity += other.activity * mult
	d.absorbance += other.absorbance * mult
	d.cfu += other.cfu * mult
	d.cells += other.cells * mult
	d.events += other.events * mult
	d.luminescence += other.luminescence * mult
	d.fluorescence += other.fluorescence * mult
	d.decade += other.decade * mult
	d.cv += other.cv * mult
	d.ph += other.ph * mult
	d.pixels += other.pixels * mult
}

func (d unitDim) signature() string {
	type axis struct {
		name string
		exp  int
	}
	axes := []axis{
		{"M", d.mass},
		{"L", d.length},
		{"T", d.time},
		{"N", d.amount},
		{"I", d.current},
		{"K", d.temp},
		{"da", d.dalton},
		{"bp", d.seqlen},
		{"act", d.activity},
		{"abs", d.absorbance},
		{"cfu", d.cfu},
		{"cells", d.cells},
		{"events", d.events},
		{"rlu", d.luminescence},
		{"rfu", d.fluorescence},
		{"dec", d.decade},
		{"cv", d.cv},
		{"ph", d.ph},
		{"px", d.pixels},
	}
	var parts []string
	for _, a := range axes {
		if a.exp != 0 {
			parts = append(parts, fmt.Sprintf("%s^%d", a.name, a.exp))
		}
	}
	if len(parts) == 0 {
		return "dimensionless"
	}
	return "comp:" + strings.Join(parts, "*")
}

type unitAtom struct {
	dim      unitDim
	scale    float64
	scalable bool
}

type composedUnit struct {
	dim    unitDim
	factor float64
}

type namedDimRef struct {
	dimension string
	refFactor float64 // canonical composed factor / spec/units.json factor
}

var siPrefixes = map[string]float64{
	"f": 1e-15,
	"p": 1e-12,
	"n": 1e-9,
	"u": 1e-6,
	"m": 1e-3,
	"c": 1e-2,
	"d": 1e-1,
	"k": 1e3,
	"M": 1e6,
	"G": 1e9,
}

var baseUnitAtoms = map[string]unitAtom{
	"g":      {dim: unitDim{mass: 1}, scale: 1, scalable: true},
	"m":      {dim: unitDim{length: 1}, scale: 1, scalable: true},
	"L":      {dim: unitDim{length: 3}, scale: 1e-3, scalable: true},
	"s":      {dim: unitDim{time: 1}, scale: 1, scalable: true},
	"min":    {dim: unitDim{time: 1}, scale: 60, scalable: false},
	"h":      {dim: unitDim{time: 1}, scale: 3600, scalable: false},
	"d":      {dim: unitDim{time: 1}, scale: 86400, scalable: false},
	"mol":    {dim: unitDim{amount: 1}, scale: 1, scalable: true},
	"M":      {dim: unitDim{amount: 1, length: -3}, scale: 1e3, scalable: true},
	"V":      {dim: unitDim{mass: 1, length: 2, time: -3, current: -1}, scale: 1e3, scalable: true},
	"A":      {dim: unitDim{current: 1}, scale: 1, scalable: true},
	"W":      {dim: unitDim{mass: 1, length: 2, time: -3}, scale: 1e3, scalable: true},
	"J":      {dim: unitDim{mass: 1, length: 2, time: -2}, scale: 1e3, scalable: true},
	"Hz":     {dim: unitDim{time: -1}, scale: 1, scalable: true},
	"Pa":     {dim: unitDim{mass: 1, length: -1, time: -2}, scale: 1e3, scalable: true},
	"bar":    {dim: unitDim{mass: 1, length: -1, time: -2}, scale: 1e8, scalable: true},
	"N":      {dim: unitDim{mass: 1, length: 1, time: -2}, scale: 1e3, scalable: true},
	"ohm":    {dim: unitDim{mass: 1, length: 2, time: -3, current: -2}, scale: 1e3, scalable: true},
	"S":      {dim: unitDim{mass: -1, length: -2, time: 3, current: 2}, scale: 1e-3, scalable: true},
	"F":      {dim: unitDim{mass: -1, length: -2, time: 4, current: 2}, scale: 1e-3, scalable: true},
	"K":      {dim: unitDim{temp: 1}, scale: 1, scalable: true},
	"Cel":    {dim: unitDim{temp: 1}, scale: 1, scalable: false},
	"eV":     {dim: unitDim{mass: 1, length: 2, time: -2}, scale: 1.602176634e-16, scalable: true},
	"Da":     {dim: unitDim{dalton: 1}, scale: 1, scalable: true},
	"bp":     {dim: unitDim{seqlen: 1}, scale: 1, scalable: true},
	"U":      {dim: unitDim{activity: 1}, scale: 1, scalable: true},
	"OD":     {dim: unitDim{absorbance: 1}, scale: 1, scalable: true},
	"AU":     {dim: unitDim{absorbance: 1}, scale: 1, scalable: true},
	"CFU":    {dim: unitDim{cfu: 1}, scale: 1, scalable: true},
	"cells":  {dim: unitDim{cells: 1}, scale: 1, scalable: false},
	"events": {dim: unitDim{events: 1}, scale: 1, scalable: false},
	"RLU":    {dim: unitDim{luminescence: 1}, scale: 1, scalable: true},
	"RFU":    {dim: unitDim{fluorescence: 1}, scale: 1, scalable: true},
	"dec":    {dim: unitDim{decade: 1}, scale: 1, scalable: false},
	"CV":     {dim: unitDim{cv: 1}, scale: 1, scalable: false},
	"pH":     {dim: unitDim{ph: 1}, scale: 1, scalable: false},
	"px":     {dim: unitDim{pixels: 1}, scale: 1, scalable: false},
	"equiv":  {dim: unitDim{}, scale: 1, scalable: false},
	"X":      {dim: unitDim{}, scale: 1, scalable: false},
	"ppm":    {dim: unitDim{}, scale: 1e-6, scalable: false},
	"ppb":    {dim: unitDim{}, scale: 1e-9, scalable: false},
	"%":      {dim: unitDim{}, scale: 1e-2, scalable: false},
	"mol%":   {dim: unitDim{}, scale: 1e-2, scalable: false},
	"1":      {dim: unitDim{}, scale: 1, scalable: false},
}

var canonicalDimRefs = []struct {
	dimension string
	refSymbol string
}{
	{"dimensionless", "1"},
	{"time", "s"},
	{"length", "m"},
	{"area", "cm2"},
	{"volume", "L"},
	{"mass", "g"},
	{"amount", "mol"},
	{"temperature", "Cel"},
	{"temperature_rate", "Cel/s"},
	{"mass_concentration", "g/L"},
	{"amount_concentration", "mol/L"},
	{"flow_rate", "mL/min"},
	{"linear_speed", "mm/min"},
	{"molar_mass", "g/mol"},
	{"areal_loading", "mg/cm2"},
	{"frequency", "Hz"},
	{"pressure", "bar"},
	{"energy", "eV"},
	{"irradiance", "mW/cm2"},
	{"radiant_exposure", "J/cm2"},
	{"electric_potential", "V"},
	{"electric_current", "A"},
	{"power", "W"},
	{"pixels", "px"},
	{"scan_rate", "mV/s"},
	{"resistance", "ohm"},
	{"current_density", "mA/cm2"},
	{"areal_capacitance", "mF/cm2"},
	{"tafel_slope", "mV/dec"},
	{"molar_extinction", "M-1*cm-1"},
	{"reaction_rate", "umol/min"},
	{"cell_concentration", "cells/mL"},
	{"colony_concentration", "CFU/mL"},
	{"areal_colony_density", "CFU/cm2"},
	{"count", "CFU"},
	{"enzyme_activity", "U"},
	{"enzyme_concentration", "U/mL"},
	{"specific_activity", "U/mg"},
	{"absorbance", "OD"},
	{"luminescence", "RLU"},
	{"fluorescence", "RFU"},
	{"molecular_mass", "Da"},
	{"sequence_length", "bp"},
	{"column_volume", "CV"},
	{"acidity", "pH"},
}

var unitNormalizer = strings.NewReplacer(
	"µ", "u",
	"μ", "u",
	"°C", "Cel",
	"·", "*",
	"²", "2",
	"³", "3",
	"⁻¹", "-1",
	"⁻²", "-2",
)

var (
	unitBySymbol  map[string]unitSpec
	namedDimByVec map[unitDim]namedDimRef
	unitSpecErr   error
)

func init() { unitSpecErr = loadUnits() }

func loadUnits() error {
	var file unitSpecFile
	if err := json.Unmarshal(unitSpecJSON, &file); err != nil {
		return fmt.Errorf("asterdoc unit registry: %w", err)
	}
	if file.SchemaVersion != 1 {
		return fmt.Errorf("asterdoc unit registry: unsupported schema %d", file.SchemaVersion)
	}
	unitBySymbol = make(map[string]unitSpec, len(file.Units))
	for _, unit := range file.Units {
		if unit.Symbol == "" || unit.Dimension == "" || unit.Factor <= 0 {
			return fmt.Errorf("asterdoc unit registry: invalid unit %q", unit.Symbol)
		}
		if _, exists := unitBySymbol[unit.Symbol]; exists {
			return fmt.Errorf("asterdoc unit registry repeats %q", unit.Symbol)
		}
		unitBySymbol[unit.Symbol] = unit
	}
	namedDimByVec = make(map[unitDim]namedDimRef, len(canonicalDimRefs))
	for _, ref := range canonicalDimRefs {
		spec, ok := unitBySymbol[ref.refSymbol]
		if !ok {
			continue
		}
		comp, ok := parseComposedUnit(ref.refSymbol)
		if !ok {
			continue
		}
		namedDimByVec[comp.dim] = namedDimRef{
			dimension: ref.dimension,
			refFactor: comp.factor / spec.Factor,
		}
	}
	return nil
}

// parseUnitToken parses a single factor token: [prefix]base[(^)?exp].
func parseUnitToken(tok string) (atom unitAtom, prefix string, base string, exp int, ok bool) {
	if tok == "" {
		return unitAtom{}, "", "", 0, false
	}
	if tok == "1" {
		return baseUnitAtoms["1"], "", "1", 1, true
	}

	name := tok
	exp = 1
	if idx := strings.IndexByte(tok, '^'); idx >= 0 {
		if strings.IndexByte(tok[idx+1:], '^') >= 0 {
			return unitAtom{}, "", "", 0, false
		}
		name = tok[:idx]
		expStr := tok[idx+1:]
		if name == "" || expStr == "" {
			return unitAtom{}, "", "", 0, false
		}
		parsed, err := strconv.Atoi(expStr)
		if err != nil || parsed == 0 || parsed < -12 || parsed > 12 {
			return unitAtom{}, "", "", 0, false
		}
		exp = parsed
	} else {
		i := len(tok)
		for i > 0 && tok[i-1] >= '0' && tok[i-1] <= '9' {
			i--
		}
		if i < len(tok) {
			start := i
			if start > 0 && tok[start-1] == '-' {
				start--
			}
			if start == 0 {
				return unitAtom{}, "", "", 0, false
			}
			parsed, err := strconv.Atoi(tok[start:])
			if err != nil || parsed == 0 || parsed < -12 || parsed > 12 {
				return unitAtom{}, "", "", 0, false
			}
			name = tok[:start]
			exp = parsed
		}
	}

	if a, exists := baseUnitAtoms[name]; exists {
		return a, "", name, exp, true
	}
	if len(name) >= 2 {
		p := name[:1]
		b := name[1:]
		if _, pOK := siPrefixes[p]; pOK {
			if a, bOK := baseUnitAtoms[b]; bOK && a.scalable {
				return a, p, b, exp, true
			}
		}
	}
	return unitAtom{}, "", "", 0, false
}

// parseComposedUnit parses a normalized UCUM expression into its canonical
// dimensional vector and SI-base scale factor.
func parseComposedUnit(symbol string) (composedUnit, bool) {
	norm := normalizeUnitSymbol(symbol)
	if norm == "" || strings.ContainsAny(norm, " \t\r\n") {
		return composedUnit{}, false
	}
	slashParts := strings.Split(norm, "/")
	var dim unitDim
	factor := 1.0
	for si, part := range slashParts {
		if part == "" {
			return composedUnit{}, false
		}
		sign := 1
		if si > 0 {
			sign = -1
		}
		for _, tok := range strings.Split(part, "*") {
			atom, prefix, _, exp, ok := parseUnitToken(tok)
			if !ok {
				return composedUnit{}, false
			}
			pScale := 1.0
			if prefix != "" {
				pScale = siPrefixes[prefix]
			}
			totalExp := sign * exp
			dim.add(atom.dim, totalExp)
			factor *= math.Pow(pScale*atom.scale, float64(totalExp))
		}
	}
	if math.IsNaN(factor) || math.IsInf(factor, 0) || factor <= 0 {
		return composedUnit{}, false
	}
	return composedUnit{dim: dim, factor: factor}, true
}

func formatDisplayExp(exp int) string {
	switch exp {
	case 1:
		return ""
	case 2:
		return "²"
	case 3:
		return "³"
	case -1:
		return "⁻¹"
	case -2:
		return "⁻²"
	default:
		return "^" + strconv.Itoa(exp)
	}
}

func formatDisplayToken(prefix, base string, exp int) string {
	outPrefix := prefix
	if outPrefix == "u" {
		outPrefix = "μ"
	}
	outBase := base
	switch outBase {
	case "ohm":
		outBase = "Ω"
	case "Cel":
		outBase = "°C"
	}
	return outPrefix + outBase + formatDisplayExp(exp)
}

func formatComposedDisplay(unit string) (string, bool) {
	norm := normalizeUnitSymbol(unit)
	if norm == "" || strings.ContainsAny(norm, " \t\r\n") {
		return "", false
	}
	slashParts := strings.Split(norm, "/")
	if len(slashParts) == 2 && slashParts[0] == "1" && !strings.Contains(slashParts[1], "*") {
		_, prefix, base, exp, ok := parseUnitToken(slashParts[1])
		if ok && base != "1" {
			return formatDisplayToken(prefix, base, -exp), true
		}
	}
	formattedSlash := make([]string, 0, len(slashParts))
	for _, part := range slashParts {
		if part == "" {
			return "", false
		}
		toks := strings.Split(part, "*")
		formattedToks := make([]string, 0, len(toks))
		for _, tok := range toks {
			_, prefix, base, exp, ok := parseUnitToken(tok)
			if !ok {
				return "", false
			}
			formattedToks = append(formattedToks, formatDisplayToken(prefix, base, exp))
		}
		formattedSlash = append(formattedSlash, strings.Join(formattedToks, "·"))
	}
	return strings.Join(formattedSlash, "/"), true
}

// quantityParts reads the Foundation v1 quantity shape {value, unit}. The
// value is a JSON/YAML number; the unit is a UCUM code in the shared subset.
func quantityParts(value any) (float64, string, error) {
	mapping, ok := value.(map[string]any)
	if !ok {
		return 0, "", fmt.Errorf("quantity must be a mapping with value and unit")
	}
	raw, ok := mapping["value"]
	if !ok {
		return 0, "", fmt.Errorf("quantity needs value")
	}
	number, ok := numericValue(raw)
	if !ok {
		return 0, "", fmt.Errorf("quantity value must be a number")
	}
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, "", fmt.Errorf("quantity value must be finite")
	}
	unit, _ := mapping["unit"].(string)
	unit = strings.TrimSpace(unit)
	if unit == "" {
		return 0, "", fmt.Errorf("quantity needs a UCUM unit")
	}
	return number, unit, nil
}

func numericValue(value any) (float64, bool) {
	switch n := value.(type) {
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func normalizeUnitSymbol(symbol string) string {
	return unitNormalizer.Replace(strings.TrimSpace(symbol))
}

// DisplayUnit formats a registered or composed UCUM unit symbol into clean
// scientific typography for UI display while keeping underlying YAML strictly UCUM.
func DisplayUnit(unit string) string {
	u := strings.TrimSpace(unit)
	switch u {
	case "Cel":
		return "°C"
	case "uL", "µL":
		return "μL"
	case "um", "µm":
		return "μm"
	case "uM", "µM":
		return "μM"
	case "ug", "µg":
		return "μg"
	case "ug/mL", "µg/mL":
		return "μg/mL"
	case "ng/uL", "ng/µL":
		return "ng/μL"
	case "ug/uL", "µg/µL":
		return "μg/μL"
	case "umol", "µmol":
		return "μmol"
	case "um2", "µm2":
		return "μm²"
	case "mm2":
		return "mm²"
	case "cm2":
		return "cm²"
	case "mW/cm2":
		return "mW/cm²"
	case "mA/cm2":
		return "mA/cm²"
	case "mF/cm2":
		return "mF/cm²"
	case "mJ/cm2":
		return "mJ/cm²"
	case "J/cm2":
		return "J/cm²"
	case "CFU/cm2":
		return "CFU/cm²"
	case "mg/cm2":
		return "mg/cm²"
	case "umol/min", "µmol/min":
		return "μmol/min"
	case "1/s":
		return "s⁻¹"
	case "M-1*cm-1":
		return "M⁻¹·cm⁻¹"
	case "Cel/s":
		return "°C/s"
	case "Cel/min":
		return "°C/min"
	case "pmol/uL", "pmol/µL":
		return "pmol/μL"
	case "uL/min", "µL/min":
		return "μL/min"
	case "ohm":
		return "Ω"
	case "1/min":
		return "min⁻¹"
	case "xg":
		return "×g"
	default:
		if formatted, ok := formatComposedDisplay(u); ok {
			return formatted
		}
		return u
	}
}

func unitFor(symbol string) (unitSpec, bool) {
	if unitSpecErr != nil {
		return unitSpec{}, false
	}
	norm := normalizeUnitSymbol(symbol)
	if unit, ok := unitBySymbol[norm]; ok {
		return unit, true
	}
	comp, ok := parseComposedUnit(norm)
	if !ok {
		return unitSpec{}, false
	}
	if ref, exists := namedDimByVec[comp.dim]; exists {
		return unitSpec{
			Symbol:    norm,
			Dimension: ref.dimension,
			Factor:    comp.factor / ref.refFactor,
		}, true
	}
	return unitSpec{
		Symbol:    norm,
		Dimension: comp.dim.signature(),
		Factor:    comp.factor,
	}, true
}

// validateQuantity checks the shape and, when dimension is set, that the unit
// belongs to that dimension. No implicit conversion happens here.
func validateQuantity(value any, dimension string) error {
	_, unit, err := quantityParts(value)
	if err != nil {
		return err
	}
	def, ok := unitFor(unit)
	if !ok {
		return fmt.Errorf("unit %q is not registered", unit)
	}
	if dimension != "" && def.Dimension != dimension {
		return fmt.Errorf("unit %q is %s, not %s", unit, def.Dimension, dimension)
	}
	return nil
}

// quantityIn converts a quantity to targetUnit only when both units share the
// same registered or canonical composed dimension. Authored input is never mutated.
func quantityIn(value any, targetUnit string) (float64, error) {
	number, unit, err := quantityParts(value)
	if err != nil {
		return 0, err
	}
	if unitSpecErr != nil {
		return 0, fmt.Errorf("unit %q is not registered", unit)
	}
	fromNorm := normalizeUnitSymbol(unit)
	toNorm := normalizeUnitSymbol(targetUnit)

	fromReg, fromIsReg := unitBySymbol[fromNorm]
	toReg, toIsReg := unitBySymbol[toNorm]
	if fromIsReg && toIsReg {
		if fromReg.Dimension != toReg.Dimension {
			return 0, fmt.Errorf("cannot convert %s to %s", fromReg.Dimension, toReg.Dimension)
		}
		return number * fromReg.Factor / toReg.Factor, nil
	}

	fromComp, fromCompOK := parseComposedUnit(fromNorm)
	toComp, toCompOK := parseComposedUnit(toNorm)
	if fromCompOK && toCompOK {
		if fromComp.dim != toComp.dim {
			fromDim := fromComp.dim.signature()
			if ref, ok := namedDimByVec[fromComp.dim]; ok {
				fromDim = ref.dimension
			}
			toDim := toComp.dim.signature()
			if ref, ok := namedDimByVec[toComp.dim]; ok {
				toDim = ref.dimension
			}
			return 0, fmt.Errorf("cannot convert %s to %s", fromDim, toDim)
		}
		return number * fromComp.factor / toComp.factor, nil
	}

	if !fromIsReg && !fromCompOK {
		return 0, fmt.Errorf("unit %q is not registered", unit)
	}
	if !toIsReg && !toCompOK {
		return 0, fmt.Errorf("unit %q is not registered", targetUnit)
	}
	from, _ := unitFor(fromNorm)
	to, _ := unitFor(toNorm)
	if from.Dimension != to.Dimension {
		return 0, fmt.Errorf("cannot convert %s to %s", from.Dimension, to.Dimension)
	}
	return number * from.Factor / to.Factor, nil
}
