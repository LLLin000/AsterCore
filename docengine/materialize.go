package docengine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
)

// MaterializedPlate holds the deterministic Stratum-2 result of evaluating one plate's
// FillOps and Overrides without mutating the caller's Plate pointer.
type MaterializedPlate struct {
	Plate         *asterdoc.Plate
	Provenance    map[string]asterdoc.CellProvenance // key: "plateID:WELL:layer"
	SkippedPinned []string
	SolverDigest  string
}

func clonePlate(src *asterdoc.Plate) *asterdoc.Plate {
	if src == nil {
		return nil
	}
	cp := *src
	if src.Groups != nil {
		cp.Groups = make(map[string][]string, len(src.Groups))
		for k, vs := range src.Groups {
			cp.Groups[k] = append([]string(nil), vs...)
		}
	}
	if src.Samples != nil {
		cp.Samples = make(map[string]string, len(src.Samples))
		for k, v := range src.Samples {
			cp.Samples[k] = v
		}
	}
	if src.Replicates != nil {
		cp.Replicates = make(map[string]int, len(src.Replicates))
		for k, v := range src.Replicates {
			cp.Replicates[k] = v
		}
	}
	if src.Roles != nil {
		cp.Roles = make(map[string]string, len(src.Roles))
		for k, v := range src.Roles {
			cp.Roles[k] = v
		}
	}
	if src.Factors != nil {
		cp.Factors = make(map[string]map[string]string, len(src.Factors))
		for dim, m := range src.Factors {
			inner := make(map[string]string, len(m))
			for w, v := range m {
				inner[w] = v
			}
			cp.Factors[dim] = inner
		}
	}
	if src.Layers != nil {
		cp.Layers = make(map[string]map[string]string, len(src.Layers))
		for l, m := range src.Layers {
			inner := make(map[string]string, len(m))
			for w, v := range m {
				inner[w] = v
			}
			cp.Layers[l] = inner
		}
	}
	if src.ExcludedWells != nil {
		cp.ExcludedWells = append([]string(nil), src.ExcludedWells...)
	}
	if src.PinnedWells != nil {
		cp.PinnedWells = append([]string(nil), src.PinnedWells...)
	}
	if src.FillOps != nil {
		cp.FillOps = make([]asterdoc.FillOp, len(src.FillOps))
		for i, op := range src.FillOps {
			opCopy := op
			if op.Wells != nil {
				opCopy.Wells = append([]string(nil), op.Wells...)
			}
			if op.TopVal != nil {
				tv := *op.TopVal
				opCopy.TopVal = &tv
			}
			if op.Params != nil {
				pm := make(map[string]any, len(op.Params))
				for k, v := range op.Params {
					pm[k] = v
				}
				opCopy.Params = pm
			}
			if op.Enabled != nil {
				b := *op.Enabled
				opCopy.Enabled = &b
			}
			cp.FillOps[i] = opCopy
		}
	}
	if src.Overrides != nil {
		cp.Overrides = append([]asterdoc.CellOverride(nil), src.Overrides...)
	}
	if src.CacheMeta != nil {
		cm := *src.CacheMeta
		cp.CacheMeta = &cm
	}
	return &cp
}

func parseWellCoord(w string) (row, col int, ok bool) {
	w = strings.ToUpper(strings.TrimSpace(w))
	if len(w) < 2 {
		return 0, 0, false
	}
	r := int(w[0] - 'A')
	if r < 0 || r > 25 {
		return 0, 0, false
	}
	c, err := strconv.Atoi(w[1:])
	if err != nil || c < 1 {
		return 0, 0, false
	}
	return r, c, true
}

func formatWellCoord(row, col int) string {
	return string(rune('A'+row)) + strconv.Itoa(col)
}

func expandWellRange(token string) []string {
	t := strings.ToUpper(strings.TrimSpace(token))
	if t == "" {
		return nil
	}
	if !strings.Contains(t, ":") {
		return []string{t}
	}
	parts := strings.SplitN(t, ":", 2)
	r1, c1, ok1 := parseWellCoord(parts[0])
	r2, c2, ok2 := parseWellCoord(parts[1])
	if !ok1 || !ok2 {
		return []string{t}
	}
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	out := make([]string, 0, (r2-r1+1)*(c2-c1+1))
	for r := r1; r <= r2; r++ {
		for c := c1; c <= c2; c++ {
			out = append(out, formatWellCoord(r, c))
		}
	}
	return out
}

func expandFillOpWells(wells []string) []string {
	if len(wells) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(wells))
	out := make([]string, 0, len(wells))
	for _, raw := range wells {
		for _, w := range expandWellRange(raw) {
			if w != "" && !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
	}
	return out
}

func plateDimensions(p *asterdoc.Plate) (rows, cols int) {
	if p == nil {
		return 0, 0
	}
	if p.Rows > 0 && p.Columns > 0 {
		return p.Rows, p.Columns
	}
	if g, ok := asterdoc.GeometryFor(p.Format); ok {
		return g.Rows, g.Columns
	}
	switch p.Format {
	case 6:
		return 2, 3
	case 12:
		return 3, 4
	case 24:
		return 4, 6
	case 48:
		return 6, 8
	case 96:
		return 8, 12
	case 384:
		return 16, 24
	default:
		return 0, 0
	}
}

func resolveTopParam(op asterdoc.FillOp, params map[string]asterdoc.QuantityVal) (val float64, unit string, ok bool) {
	if ref := strings.TrimSpace(op.TopRef); ref != "" {
		key := strings.TrimPrefix(strings.TrimPrefix(ref, "$param."), "@param.")
		if q, exists := params[key]; exists {
			unit = op.Unit
			if unit == "" {
				unit = q.Unit
			}
			v := q.Value
			if q.Unit != "" && unit != "" && !strings.EqualFold(normalizeUnitLoose(q.Unit), normalizeUnitLoose(unit)) {
				if conv, cOK, sameDim := scimath.Convert(q.Value, q.Unit, unit); cOK && sameDim {
					v = conv
				}
			}
			return v, unit, true
		}
	}
	if op.TopVal != nil {
		u := op.Unit
		if u == "" {
			u = op.TopVal.Unit
		}
		return op.TopVal.Value, u, true
	}
	return 0, op.Unit, false
}

func normalizeUnitLoose(u string) string {
	u = strings.ReplaceAll(strings.TrimSpace(u), "μ", "u")
	u = strings.ReplaceAll(u, "µ", "u")
	return strings.ToLower(u)
}

func formatQtyVal(val float64, unit string) string {
	rounded := asterdoc.Round4(val)
	if math.Abs(rounded-math.Round(rounded)) < 1e-9 {
		rounded = math.Round(rounded)
	}
	numStr := strconv.FormatFloat(rounded, 'f', -1, 64)
	if strings.TrimSpace(unit) != "" {
		return numStr + " " + strings.TrimSpace(unit)
	}
	return numStr
}

func valuesEqualCanonical(a, b string) bool {
	ta := strings.TrimSpace(a)
	tb := strings.TrimSpace(b)
	if strings.EqualFold(ta, tb) {
		return true
	}
	pa := strings.Fields(ta)
	pb := strings.Fields(tb)
	if len(pa) == len(pb) && len(pa) >= 1 {
		fa, errA := strconv.ParseFloat(pa[0], 64)
		fb, errB := strconv.ParseFloat(pb[0], 64)
		if errA == nil && errB == nil && math.Abs(fa-fb) < 1e-9 {
			if len(pa) == 1 || normalizeUnitLoose(pa[1]) == normalizeUnitLoose(pb[1]) {
				return true
			}
		}
	}
	return false
}

func overrideMapKey(well, layer string) string {
	return strings.ToUpper(strings.TrimSpace(well)) + "\x00" + strings.ToLower(strings.TrimSpace(layer))
}

func computeSolverDigest(p *asterdoc.Plate, params map[string]asterdoc.QuantityVal, engineVersion string) string {
	resolvedParams := map[string]asterdoc.QuantityVal{}
	for _, op := range p.FillOps {
		if ref := strings.TrimSpace(op.TopRef); ref != "" {
			key := strings.TrimPrefix(strings.TrimPrefix(ref, "$param."), "@param.")
			if q, ok := params[key]; ok {
				resolvedParams[key] = q
			}
		}
	}
	payload := struct {
		EngineVersion string                          `json:"engine_version"`
		FillOps       []asterdoc.FillOp               `json:"fill_ops"`
		Resolved      map[string]asterdoc.QuantityVal `json:"resolved_params"`
		Overrides     []asterdoc.CellOverride         `json:"overrides"`
		Excluded      []string                        `json:"excluded_wells"`
		Pinned        []string                        `json:"pinned_wells"`
	}{
		EngineVersion: engineVersion,
		FillOps:       p.FillOps,
		Resolved:      resolvedParams,
		Overrides:     p.Overrides,
		Excluded:      p.ExcludedWells,
		Pinned:        p.PinnedWells,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func checkFillOpPinnedConflicts(plate *asterdoc.Plate, op asterdoc.FillOp) []string {
	if plate == nil || !op.IsEnabled() {
		return nil
	}
	pinned := plate.EffectivePinnedWellSet()
	if len(pinned) == 0 {
		return nil
	}
	var wells []string
	if op.Kind == "edge_blank" && len(op.Wells) == 0 {
		r, c := plateDimensions(plate)
		wells = perimeterWells(r, c)
	} else {
		wells = expandFillOpWells(op.Wells)
	}
	var conflicts []string
	seen := map[string]bool{}
	for _, w := range wells {
		if pinned[w] && !seen[w] {
			seen[w] = true
			conflicts = append(conflicts, w)
		}
	}
	sort.Strings(conflicts)
	return conflicts
}

func perimeterWells(rows, cols int) []string {
	if rows <= 0 || cols <= 0 {
		return nil
	}
	var out []string
	for r := 0; r < rows; r++ {
		for c := 1; c <= cols; c++ {
			if r == 0 || r == rows-1 || c == 1 || c == cols {
				out = append(out, formatWellCoord(r, c))
			}
		}
	}
	return out
}

func assignWellToGroup(groups map[string][]string, well, groupID string) {
	if groups == nil || groupID == "" || well == "" {
		return
	}
	for g, ws := range groups {
		kept := ws[:0]
		for _, existing := range ws {
			if strings.ToUpper(strings.TrimSpace(existing)) != well {
				kept = append(kept, existing)
			}
		}
		if len(kept) == 0 {
			delete(groups, g)
		} else {
			groups[g] = kept
		}
	}
	groups[groupID] = append(groups[groupID], well)
}

func paramFloatFromMap(m map[string]any, key string, def float64) float64 {
	if m == nil {
		return def
	}
	raw, ok := m[key]
	if !ok {
		return def
	}
	if n, ok := asterdoc.NumericValue(raw); ok {
		return n
	}
	return def
}

// MaterializePlate deterministically evaluates Stratum-1 FillOps and applies Stratum-2
// Overrides/PinnedWells while computing per-cell CellProvenance and CacheMeta.SolverDigest.
func MaterializePlate(src *asterdoc.Plate, params map[string]asterdoc.QuantityVal, engineVersion string) (MaterializedPlate, error) {
	if src == nil {
		return MaterializedPlate{}, fmt.Errorf("plate cannot be nil")
	}
	if engineVersion == "" {
		engineVersion = EngineVersion
	}
	p := clonePlate(src)
	if p.Groups == nil {
		p.Groups = map[string][]string{}
	}
	if p.Roles == nil {
		p.Roles = map[string]string{}
	}
	if p.Layers == nil {
		p.Layers = map[string]map[string]string{}
	}

	excludedSet := map[string]bool{}
	for _, w := range p.ExcludedWells {
		if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
			excludedSet[uw] = true
		}
	}
	blankSet := map[string]bool{}
	for w, r := range p.Roles {
		if strings.EqualFold(strings.TrimSpace(r), "blank") {
			blankSet[strings.ToUpper(strings.TrimSpace(w))] = true
		}
	}

	// Build override index keyed by (WELL, lowercase layer).
	overridesByKey := make(map[string]asterdoc.CellOverride, len(p.Overrides))
	pinnedByKey := map[string]bool{}
	legacyPinned := map[string]bool{}
	for _, w := range p.PinnedWells {
		if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
			legacyPinned[uw] = true
		}
	}
	for _, ov := range p.Overrides {
		uw := strings.ToUpper(strings.TrimSpace(ov.Well))
		ul := strings.ToLower(strings.TrimSpace(ov.Layer))
		if uw == "" || ul == "" {
			continue
		}
		k := overrideMapKey(uw, ul)
		overridesByKey[k] = ov
		if ov.Pinned {
			pinnedByKey[k] = true
		}
	}

	type ruleWrite struct {
		opID  string
		value string
		layer string
		well  string
	}
	ruleWrites := map[string]ruleWrite{}
	skippedSet := map[string]bool{}
	var skipped []string
	recordSkip := func(well string) {
		if !skippedSet[well] {
			skippedSet[well] = true
			skipped = append(skipped, well)
		}
	}

	setRuleCell := func(opID, well, layer, val string) {
		k := overrideMapKey(well, layer)
		ruleWrites[k] = ruleWrite{opID: opID, value: val, layer: layer, well: well}
		if pinnedByKey[k] {
			recordSkip(well)
			return
		}
		// Legacy pinned well protects cell only when there is no explicit unpinned override for it.
		if legacyPinned[well] {
			if _, hasExplicit := overridesByKey[k]; !hasExplicit {
				recordSkip(well)
				return
			}
		}
		switch strings.ToLower(layer) {
		case "group":
			assignWellToGroup(p.Groups, well, val)
		case "role":
			p.Roles[well] = val
			if strings.EqualFold(val, "blank") {
				blankSet[well] = true
			}
		case "sample":
			if p.Samples == nil {
				p.Samples = map[string]string{}
			}
			p.Samples[well] = val
		default:
			if p.Layers[layer] == nil {
				p.Layers[layer] = map[string]string{}
			}
			p.Layers[layer][well] = val
		}
	}

	// Step 1: Replay enabled Stratum-1 FillOps in listed order.
	for _, op := range p.FillOps {
		if !op.IsEnabled() {
			continue
		}
		layer := strings.TrimSpace(op.Layer)
		wells := expandFillOpWells(op.Wells)
		switch strings.ToLower(strings.TrimSpace(op.Kind)) {
		case "edge_blank":
			if len(wells) == 0 {
				r, c := plateDimensions(p)
				wells = perimeterWells(r, c)
			}
			for _, w := range wells {
				if excludedSet[w] {
					continue
				}
				setRuleCell(op.ID, w, "role", "blank")
			}

		case "assign_group":
			if op.GroupID == "" {
				continue
			}
			for _, w := range wells {
				if excludedSet[w] || blankSet[w] {
					continue
				}
				setRuleCell(op.ID, w, "group", op.GroupID)
			}

		case "replicate_block":
			if op.GroupID != "" {
				for _, w := range wells {
					if excludedSet[w] || blankSet[w] {
						continue
					}
					setRuleCell(op.ID, w, "group", op.GroupID)
				}
			}
			if p.Replicates == nil {
				p.Replicates = map[string]int{}
			}
			repIdx := 1
			for _, w := range wells {
				if excludedSet[w] || blankSet[w] {
					continue
				}
				if legacyPinned[w] && !pinnedByKey[overrideMapKey(w, "replicate")] {
					recordSkip(w)
					continue
				}
				p.Replicates[w] = repIdx
				repIdx++
			}

		case "serial_dilution":
			if layer == "" {
				layer = "concentration"
			}
			topVal, unit, ok := resolveTopParam(op, params)
			if !ok || topVal <= 0 {
				continue
			}
			if op.Factor <= 1 {
				return MaterializedPlate{}, fmt.Errorf("serial_dilution op %q requires factor > 1 (got %v)", op.ID, op.Factor)
			}
			df := op.Factor
			// Filter out excluded and blank wells cleanly so the dilution ladder never hits blanks.
			active := make([]string, 0, len(wells))
			for _, w := range wells {
				if excludedSet[w] || blankSet[w] {
					continue
				}
				active = append(active, w)
			}
			if len(active) == 0 {
				continue
			}
			var concs []float64
			if len(active) >= 2 {
				sdSteps := len(active)
				if op.Include0 && sdSteps >= 3 {
					sdSteps--
				}
				wellVol := paramFloatFromMap(op.Params, "well_vol_ul", 100)
				deadVol := paramFloatFromMap(op.Params, "dead_vol_ul", 20)
				reps := int(paramFloatFromMap(op.Params, "replicates", 1))
				if reps < 1 {
					reps = 1
				}
				sd := scimath.ComputeSerialDilution(scimath.SerialDilutionInput{
					TopConc:            topVal,
					ConcUnit:           unit,
					DilutionFactor:     df,
					Steps:              sdSteps,
					IncludeZero:        op.Include0 && len(active) >= 3,
					TargetStepVolumeUL: wellVol,
					DeadVolumeUL:       deadVol,
					Replicates:         reps,
					Mode:               "minimal_waste",
					TargetWells:        active,
				})
				if sd.Valid {
					for _, st := range sd.Steps {
						concs = append(concs, st.Concentration)
					}
				}
			}
			if len(concs) == 0 {
				for i := range active {
					if op.Include0 && len(active) > 1 && i == len(active)-1 {
						concs = append(concs, 0)
					} else {
						concs = append(concs, topVal/math.Pow(df, float64(i)))
					}
				}
			}
			for i, w := range active {
				if i >= len(concs) {
					break
				}
				if op.GroupID != "" {
					setRuleCell(op.ID, w, "group", op.GroupID)
				}
				setRuleCell(op.ID, w, layer, formatQtyVal(concs[i], unit))
			}

		case "linear_gradient":
			if layer == "" {
				layer = "concentration"
			}
			topVal, unit, ok := resolveTopParam(op, params)
			if !ok {
				continue
			}
			startVal := paramFloatFromMap(op.Params, "start", topVal)
			endVal := paramFloatFromMap(op.Params, "end", 0)
			if _, hasStart := op.Params["start"]; !hasStart {
				startVal = topVal
			}
			if _, hasMin := op.Params["min"]; hasMin {
				endVal = paramFloatFromMap(op.Params, "min", endVal)
			}
			active := make([]string, 0, len(wells))
			for _, w := range wells {
				if excludedSet[w] || blankSet[w] {
					continue
				}
				active = append(active, w)
			}
			n := len(active)
			for i, w := range active {
				var v float64
				if n == 1 {
					v = startVal
				} else {
					t := float64(i) / float64(n-1)
					v = startVal + (endVal-startVal)*t
				}
				if op.GroupID != "" {
					setRuleCell(op.ID, w, "group", op.GroupID)
				}
				setRuleCell(op.ID, w, layer, formatQtyVal(v, unit))
			}
		}
	}

	// Step 2: Apply Stratum-2 Overrides (wins over FillOps) and build CellProvenance map.
	prov := map[string]asterdoc.CellProvenance{}
	for k, rw := range ruleWrites {
		pk := provKey(p.ID, rw.well, rw.layer)
		if ov, hasOv := overridesByKey[k]; hasOv {
			// Apply override value to materialized map.
			applyOverrideToPlate(p, ov)
			prov[pk] = asterdoc.CellProvenance{
				SourceKind:   "override",
				OpID:         rw.opID,
				RuleValue:    rw.value,
				EffectiveVal: ov.Value,
				Pinned:       ov.Pinned,
				DivergesFrom: !valuesEqualCanonical(ov.Value, rw.value),
			}
			continue
		}
		if legacyPinned[rw.well] {
			cur := readPlateCellValue(p, rw.well, rw.layer)
			prov[pk] = asterdoc.CellProvenance{
				SourceKind:   "override",
				OpID:         rw.opID,
				RuleValue:    rw.value,
				EffectiveVal: cur,
				Pinned:       true,
				DivergesFrom: cur != "" && !valuesEqualCanonical(cur, rw.value),
			}
			continue
		}
		prov[pk] = asterdoc.CellProvenance{
			SourceKind:   "derived",
			OpID:         rw.opID,
			RuleValue:    rw.value,
			EffectiveVal: rw.value,
			Pinned:       false,
			DivergesFrom: false,
		}
	}

	// Overrides that did not overlap any ruleWrite still win and appear in Provenance.
	for k, ov := range overridesByKey {
		if _, seen := ruleWrites[k]; seen {
			continue
		}
		applyOverrideToPlate(p, ov)
		prov[provKey(p.ID, ov.Well, ov.Layer)] = asterdoc.CellProvenance{
			SourceKind:   "override",
			OpID:         ov.Supersede,
			EffectiveVal: ov.Value,
			Pinned:       ov.Pinned,
			DivergesFrom: false,
		}
	}

	// Step 3: Legacy static cells (no FillOp and no Override) stay tagged legacy_static.
	for layer, m := range p.Layers {
		for w, v := range m {
			uw := strings.ToUpper(strings.TrimSpace(w))
			pk := provKey(p.ID, uw, layer)
			if _, exists := prov[pk]; !exists {
				prov[pk] = asterdoc.CellProvenance{
					SourceKind:   "legacy_static",
					EffectiveVal: v,
					Pinned:       legacyPinned[uw],
				}
			}
		}
	}

	// Mirror pinned overrides into PinnedWells for backward compatibility.
	mirrorSet := map[string]bool{}
	var mirrored []string
	for _, w := range p.PinnedWells {
		uw := strings.ToUpper(strings.TrimSpace(w))
		if uw != "" && !mirrorSet[uw] {
			mirrorSet[uw] = true
			mirrored = append(mirrored, uw)
		}
	}
	for _, ov := range p.Overrides {
		if ov.Pinned {
			uw := strings.ToUpper(strings.TrimSpace(ov.Well))
			if uw != "" && !mirrorSet[uw] {
				mirrorSet[uw] = true
				mirrored = append(mirrored, uw)
			}
		}
	}
	p.PinnedWells = mirrored

	// Clean empty maps to keep YAML output tidy.
	if len(p.Layers) == 0 {
		p.Layers = nil
	}
	if len(p.Roles) == 0 {
		p.Roles = nil
	}

	digest := computeSolverDigest(p, params, engineVersion)
	p.CacheMeta = &asterdoc.MaterializeMeta{
		EngineVersion: engineVersion,
		SolverDigest:  digest,
		Dirty:         false,
	}
	sort.Strings(skipped)
	return MaterializedPlate{
		Plate:         p,
		Provenance:    prov,
		SkippedPinned: skipped,
		SolverDigest:  digest,
	}, nil
}

func applyOverrideToPlate(p *asterdoc.Plate, ov asterdoc.CellOverride) {
	well := strings.ToUpper(strings.TrimSpace(ov.Well))
	layer := strings.TrimSpace(ov.Layer)
	switch strings.ToLower(layer) {
	case "group":
		assignWellToGroup(p.Groups, well, ov.Value)
	case "role":
		if p.Roles == nil {
			p.Roles = map[string]string{}
		}
		p.Roles[well] = ov.Value
	case "sample":
		if p.Samples == nil {
			p.Samples = map[string]string{}
		}
		p.Samples[well] = ov.Value
	default:
		if p.Layers == nil {
			p.Layers = map[string]map[string]string{}
		}
		if p.Layers[layer] == nil {
			p.Layers[layer] = map[string]string{}
		}
		p.Layers[layer][well] = ov.Value
	}
}

func readPlateCellValue(p *asterdoc.Plate, well, layer string) string {
	uw := strings.ToUpper(strings.TrimSpace(well))
	switch strings.ToLower(layer) {
	case "group":
		for g, ws := range p.Groups {
			for _, w := range ws {
				if strings.ToUpper(strings.TrimSpace(w)) == uw {
					return g
				}
			}
		}
		return ""
	case "role":
		return p.Roles[uw]
	case "sample":
		return p.Samples[uw]
	default:
		if p.Layers == nil || p.Layers[layer] == nil {
			return ""
		}
		return p.Layers[layer][uw]
	}
}
