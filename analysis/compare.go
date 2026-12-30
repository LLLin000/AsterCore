package analysis

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// DeltaCtInput records one qPCR measurement row for a biological unit + gene.
// Multiple rows with the same (Group, SampleID, Gene) represent technical replicates
// and are averaged into one unit value before group-level inference.
type DeltaCtInput struct {
	Group          string
	SampleID       string
	PairID         string
	Gene           string
	Ct             float64
	IsReference    bool
	TechnicalRepID string
}

// DeltaDeltaCtOptions configures target gene filtering, test scale, efficiency assumption, and blinding.
type DeltaDeltaCtOptions struct {
	ReferenceGene           string
	TargetGene              string
	ControlGroup            string
	TestKind                string  // "" | "auto" | "welch_t" | "paired_t" | "mann_whitney" | "one_way_anova"
	TestScale               string  // "delta_ct" (default) | "fold_change"
	AmplificationEfficiency float64 // Default 2.0 (100% PCR efficiency)
	Blinded                 bool
}

// UnitDeltaCt holds the unit-level aggregated ΔCt and 2^(-ΔΔCt) fold change.
type UnitDeltaCt struct {
	Group           string
	DisplayGroup    string
	SampleID        string
	TargetGene      string
	ReferenceGene   string
	TechReplicates  int
	TargetMeanCt    float64
	ReferenceMeanCt float64
	DeltaCt         float64
	DeltaDeltaCt    float64
	FoldChange      float64 // 2^(-ΔΔCt)
}

// DeltaCtGroupSummary summarizes one experimental group's biological units.
type DeltaCtGroupSummary struct {
	Group          string
	DisplayGroup   string
	UnitN          int
	TechMeasureN   int
	MeanDeltaCt    float64
	MeanFoldChange float64
	FoldChangeSD   float64
	FoldChangeSEM  float64
	SDEstimable    bool
}

// DeltaDeltaCtResult captures deterministic 2^(-ΔΔCt) outputs plus unit-n / blinding diagnostics.
type DeltaDeltaCtResult struct {
	ReferenceGene           string
	TargetGene              string
	ControlGroup            string
	ControlDisplayGroup     string
	Blinded                 bool
	TestScale               string
	AmplificationEfficiency float64
	EfficiencyAssumption    string
	ControlMeanDeltaCt      float64
	Units                   []UnitDeltaCt
	Groups                  []DeltaCtGroupSummary
	PseudoReplicationWarn   string
	StatsComparison         *GroupCompareResult
	TechnicalReplicateRatio float64
}

// GroupMeasurement is one numeric measurement (Ct, fold change, OD, pathology score, etc.).
type GroupMeasurement struct {
	Group    string
	SampleID string
	PairID   string // Optional pairing key for paired_t
	Value    float64
}

// GroupCompareOptions configures group hypothesis testing, unit aggregation, and blinding.
type GroupCompareOptions struct {
	TestKind          string // "auto" | "welch_t" | "paired_t" | "mann_whitney" | "one_way_anova"
	ControlGroup      string
	TreatTechnicalAsN bool // Deliberately triggers PseudoReplicationWarning when true
	Blinded           bool // Masks real group names as Blind-A / Blind-B until unblinded
}

// GroupSummaryStat summarizes one group's independent biological units.
type GroupSummaryStat struct {
	Group          string
	DisplayGroup   string
	UnitN          int
	MeasurementN   int
	Mean           float64
	Median         float64
	SD             float64
	SEM            float64
	SDEstimable    bool
	UnitMeans      []float64
	UnitSampleIDs  []string
}

// GroupCompareResult holds biological-unit statistics, hypothesis test results, and guards.
type GroupCompareResult struct {
	TestKind              string
	TestLabel             string
	Blinded               bool
	DisplayMap            map[string]string // real group -> masked label (empty unless Blinded)
	Groups                []GroupSummaryStat
	StatisticName         string  // "t" | "U" | "W" | "F"
	Statistic             float64
	DF1                   float64
	DF2                   float64
	PValue                float64
	Estimable             bool
	InestimableReason     string
	Significant05         bool
	PseudoReplicationWarn string
	PairingWarn           string
	UnmatchedPairIDs      []string
	TotalBiologicalUnits  int
	TotalRawMeasurements  int
}

// ComputeDeltaDeltaCt computes unit-aggregated ΔΔCt fold changes and runs Delta-Ct Welch t-test / ANOVA.
func ComputeDeltaDeltaCt(rows []DeltaCtInput, referenceGene, controlGroup string, blinded bool) (DeltaDeltaCtResult, error) {
	return ComputeDeltaDeltaCtWithOptions(rows, DeltaDeltaCtOptions{
		ReferenceGene:           referenceGene,
		ControlGroup:            controlGroup,
		TestScale:               "delta_ct",
		TestKind:                "auto",
		AmplificationEfficiency: 2.0,
		Blinded:                 blinded,
	})
}

// ComputeDeltaDeltaCtWithOptions computes unit-aggregated ΔCt / ΔΔCt / Fold Change with configurable
// test scale ("delta_ct" default | "fold_change"), explicit TestKind forwarding, and multi-target gene guard.
func ComputeDeltaDeltaCtWithOptions(rows []DeltaCtInput, opts DeltaDeltaCtOptions) (DeltaDeltaCtResult, error) {
	refGene := strings.TrimSpace(opts.ReferenceGene)
	reqTarget := strings.TrimSpace(opts.TargetGene)
	ctrlGroup := strings.TrimSpace(opts.ControlGroup)
	testScale := strings.ToLower(strings.TrimSpace(opts.TestScale))
	if testScale == "" {
		testScale = "delta_ct"
	}
	if testScale != "delta_ct" && testScale != "fold_change" {
		return DeltaDeltaCtResult{}, fmt.Errorf("ddct: unsupported test scale %q (must be delta_ct or fold_change)", opts.TestScale)
	}
	eff := opts.AmplificationEfficiency
	if eff == 0 {
		eff = 2.0
	}
	if eff <= 1.0 || math.IsNaN(eff) || math.IsInf(eff, 0) {
		return DeltaDeltaCtResult{}, fmt.Errorf("ddct: amplification efficiency E must be > 1.0 (got %v)", opts.AmplificationEfficiency)
	}
	testKind := strings.TrimSpace(opts.TestKind)
	if testKind == "" {
		testKind = "auto"
	}
	blinded := opts.Blinded

	if len(rows) == 0 {
		return DeltaDeltaCtResult{}, fmt.Errorf("ddct: at least one qPCR measurement row is required")
	}

	type unitKey struct {
		group  string
		sample string
	}
	targetGene := reqTarget
	seenNonRefGenes := map[string]bool{}
	targetCts := map[unitKey][]float64{}
	refCts := map[unitKey][]float64{}
	unitPairID := map[unitKey]string{}
	groupOrder := []string{}
	seenGroup := map[string]bool{}
	unitOrder := []unitKey{}
	seenUnit := map[unitKey]bool{}

	for _, r := range rows {
		grp := strings.TrimSpace(r.Group)
		smp := strings.TrimSpace(r.SampleID)
		gene := strings.TrimSpace(r.Gene)
		if grp == "" || smp == "" || gene == "" {
			return DeltaDeltaCtResult{}, fmt.Errorf("ddct: group, sampleID, and gene must all be non-empty")
		}
		if math.IsNaN(r.Ct) || math.IsInf(r.Ct, 0) || r.Ct <= 0 {
			return DeltaDeltaCtResult{}, fmt.Errorf("ddct: invalid Ct %v for sample %s (%s)", r.Ct, smp, gene)
		}
		if !seenGroup[grp] {
			seenGroup[grp] = true
			groupOrder = append(groupOrder, grp)
		}
		uk := unitKey{group: grp, sample: smp}
		if !seenUnit[uk] {
			seenUnit[uk] = true
			unitOrder = append(unitOrder, uk)
		}
		if pid := strings.TrimSpace(r.PairID); pid != "" {
			if prev, exists := unitPairID[uk]; exists && prev != pid {
				return DeltaDeltaCtResult{}, fmt.Errorf("ddct: sample %s (%s) has conflicting PairID values (%q vs %q)", uk.sample, uk.group, prev, pid)
			}
			unitPairID[uk] = pid
		}
		if r.IsReference || (refGene != "" && strings.EqualFold(gene, refGene)) {
			if refGene == "" {
				refGene = gene
			}
			refCts[uk] = append(refCts[uk], r.Ct)
		} else {
			seenNonRefGenes[gene] = true
			if targetGene == "" {
				targetGene = gene
			} else if reqTarget != "" && !strings.EqualFold(gene, reqTarget) {
				continue
			}
			targetCts[uk] = append(targetCts[uk], r.Ct)
		}
	}
	if refGene == "" {
		return DeltaDeltaCtResult{}, fmt.Errorf("ddct: reference gene (housekeeping) not found")
	}
	if reqTarget == "" && len(seenNonRefGenes) > 1 {
		genes := make([]string, 0, len(seenNonRefGenes))
		for g := range seenNonRefGenes {
			genes = append(genes, g)
		}
		sort.Strings(genes)
		return DeltaDeltaCtResult{}, fmt.Errorf("ddct: detected multiple target genes (%s); specify target_gene explicitly instead of pooling", strings.Join(genes, ", "))
	}
	if targetGene == "" {
		return DeltaDeltaCtResult{}, fmt.Errorf("ddct: target gene not found")
	}
	if ctrlGroup == "" {
		return DeltaDeltaCtResult{}, fmt.Errorf("ddct: control_group is required (specify explicitly; will not fall back to the first group)")
	}

	blindMap := buildBlindMap(groupOrder, blinded)
	ctrlDeltaCts := []float64{}
	units := make([]UnitDeltaCt, 0, len(unitOrder))

	for _, uk := range unitOrder {
		tVals := targetCts[uk]
		rVals := refCts[uk]
		if len(tVals) == 0 || len(rVals) == 0 {
			return DeltaDeltaCtResult{}, fmt.Errorf("ddct: sample %s (%s) missing target (%d) or reference (%d) Ct", uk.sample, uk.group, len(tVals), len(rVals))
		}
		tMean := meanSlice(tVals)
		rMean := meanSlice(rVals)
		dCt := tMean - rMean
		if uk.group == ctrlGroup {
			ctrlDeltaCts = append(ctrlDeltaCts, dCt)
		}
		repCount := len(tVals)
		if len(rVals) > repCount {
			repCount = len(rVals)
		}
		disp := uk.group
		if blinded {
			disp = blindMap[uk.group]
		}
		units = append(units, UnitDeltaCt{
			Group:           uk.group,
			DisplayGroup:    disp,
			SampleID:        uk.sample,
			TargetGene:      targetGene,
			ReferenceGene:   refGene,
			TechReplicates:  repCount,
			TargetMeanCt:    tMean,
			ReferenceMeanCt: rMean,
			DeltaCt:         dCt,
		})
	}
	if len(ctrlDeltaCts) == 0 {
		return DeltaDeltaCtResult{}, fmt.Errorf("ddct: control group %q has no complete paired target/reference units", ctrlGroup)
	}
	ctrlMeanDeltaCt := meanSlice(ctrlDeltaCts)

	groupUnits := map[string][]UnitDeltaCt{}
	totalTech := 0
	for i := range units {
		ddCt := units[i].DeltaCt - ctrlMeanDeltaCt
		units[i].DeltaDeltaCt = ddCt
		units[i].FoldChange = math.Pow(eff, -ddCt)
		groupUnits[units[i].Group] = append(groupUnits[units[i].Group], units[i])
		totalTech += units[i].TechReplicates
	}

	groups := make([]DeltaCtGroupSummary, 0, len(groupOrder))
	meas := make([]GroupMeasurement, 0, len(units))
	minUnitN := len(units)
	for _, grp := range groupOrder {
		us := groupUnits[grp]
		if len(us) < minUnitN {
			minUnitN = len(us)
		}
		dcts := make([]float64, 0, len(us))
		fcs := make([]float64, 0, len(us))
		techN := 0
		for _, u := range us {
			dcts = append(dcts, u.DeltaCt)
			fcs = append(fcs, u.FoldChange)
			techN += u.TechReplicates
			valForTest := u.DeltaCt
			if testScale == "fold_change" {
				valForTest = u.FoldChange
			}
			meas = append(meas, GroupMeasurement{
				Group:    grp,
				SampleID: u.SampleID,
				PairID:   unitPairID[unitKey{group: grp, sample: u.SampleID}],
				Value:    valForTest,
			})
		}
		okSD := len(fcs) >= 2
		sd := sampleSD(fcs)
		sem := 0.0
		if okSD && len(fcs) > 0 {
			sem = sd / math.Sqrt(float64(len(fcs)))
		}
		disp := grp
		if blinded {
			disp = blindMap[grp]
		}
		groups = append(groups, DeltaCtGroupSummary{
			Group:          grp,
			DisplayGroup:   disp,
			UnitN:          len(us),
			TechMeasureN:   techN,
			MeanDeltaCt:    meanSlice(dcts),
			MeanFoldChange: meanSlice(fcs),
			FoldChangeSD:   sd,
			FoldChangeSEM:  sem,
			SDEstimable:    okSD,
		})
	}

	effNote := fmt.Sprintf("E=%.2f (假设效率 %.0f%%; %.2f^-ΔΔCt)", eff, (eff-1)*100, eff)
	res := DeltaDeltaCtResult{
		ReferenceGene:           refGene,
		TargetGene:              targetGene,
		ControlGroup:            ctrlGroup,
		ControlDisplayGroup:     ctrlGroup,
		Blinded:                 blinded,
		TestScale:               testScale,
		AmplificationEfficiency: eff,
		EfficiencyAssumption:    effNote,
		ControlMeanDeltaCt:      ctrlMeanDeltaCt,
		Units:                   units,
		Groups:                  groups,
	}
	if blinded {
		res.ControlDisplayGroup = blindMap[ctrlGroup]
	}
	if len(units) > 0 {
		res.TechnicalReplicateRatio = float64(totalTech) / float64(len(units))
	}
	if len(groupOrder) >= 2 && minUnitN < 3 && totalTech >= 6 {
		res.PseudoReplicationWarn = fmt.Sprintf("检测到 %d 条技术复孔测量，但最少组生物学独立样本仅 n=%d (<3)；已按 SampleID 聚合避免伪重复膨胀。", totalTech, minUnitN)
	}
	if len(groupOrder) >= 2 {
		cmp, err := CompareGroups(meas, GroupCompareOptions{
			TestKind:     testKind,
			ControlGroup: ctrlGroup,
			Blinded:      blinded,
		})
		if err != nil {
			return DeltaDeltaCtResult{}, err
		}
		res.StatsComparison = &cmp
	}
	return res, nil
}

// CompareGroups runs biological-unit aggregation and Welch t / paired t / Mann-Whitney U / one-way ANOVA.
func CompareGroups(measurements []GroupMeasurement, opts GroupCompareOptions) (GroupCompareResult, error) {
	if len(measurements) == 0 {
		return GroupCompareResult{}, fmt.Errorf("compare: at least one measurement is required")
	}

	groupOrder := []string{}
	seenGroup := map[string]bool{}
	type unitKey struct {
		group  string
		sample string
	}
	unitOrder := []unitKey{}
	seenUnit := map[unitKey]bool{}
	unitVals := map[unitKey][]float64{}
	unitPairID := map[unitKey]string{}
	rawGroupVals := map[string][]float64{}
	rawGroupSamples := map[string][]string{}
	rawGroupPairIDs := map[string][]string{}
	pairLookup := map[string]map[string][]float64{} // group -> pairID -> biological-unit means

	for i, m := range measurements {
		grp := strings.TrimSpace(m.Group)
		if grp == "" {
			return GroupCompareResult{}, fmt.Errorf("compare: row %d missing group", i)
		}
		if math.IsNaN(m.Value) || math.IsInf(m.Value, 0) {
			return GroupCompareResult{}, fmt.Errorf("compare: row %d has invalid numeric value %v", i, m.Value)
		}
		smp := strings.TrimSpace(m.SampleID)
		if smp == "" {
			return GroupCompareResult{}, fmt.Errorf("compare: row %d missing SampleID (independent experimental unit identity is required)", i)
		}
		if !seenGroup[grp] {
			seenGroup[grp] = true
			groupOrder = append(groupOrder, grp)
		}
		rawGroupVals[grp] = append(rawGroupVals[grp], m.Value)
		rawGroupSamples[grp] = append(rawGroupSamples[grp], smp)
		pid := strings.TrimSpace(m.PairID)
		rawGroupPairIDs[grp] = append(rawGroupPairIDs[grp], pid)
		uk := unitKey{group: grp, sample: smp}
		if !seenUnit[uk] {
			seenUnit[uk] = true
			unitOrder = append(unitOrder, uk)
		}
		unitVals[uk] = append(unitVals[uk], m.Value)
		if pid != "" {
			if prev, exists := unitPairID[uk]; exists && prev != pid {
				return GroupCompareResult{}, fmt.Errorf("compare: sample %s (%s) has conflicting PairID values (%q vs %q)", smp, grp, prev, pid)
			}
			unitPairID[uk] = pid
		}
	}
	if len(groupOrder) < 2 {
		return GroupCompareResult{}, fmt.Errorf("compare: requires at least 2 groups, got %d", len(groupOrder))
	}

	blindMap := buildBlindMap(groupOrder, opts.Blinded)
	groupUnitMeans := map[string][]float64{}
	groupUnitSamples := map[string][]string{}
	if opts.TreatTechnicalAsN {
		for _, grp := range groupOrder {
			groupUnitMeans[grp] = append([]float64{}, rawGroupVals[grp]...)
			groupUnitSamples[grp] = append([]string{}, rawGroupSamples[grp]...)
			for i, v := range rawGroupVals[grp] {
				if pid := rawGroupPairIDs[grp][i]; pid != "" {
					if pairLookup[grp] == nil {
						pairLookup[grp] = map[string][]float64{}
					}
					pairLookup[grp][pid] = append(pairLookup[grp][pid], v)
				}
			}
		}
	} else {
		// Aggregate technical replicates into biological-unit means BEFORE pairing
		// so unequal replicate counts never weight paired differences (anti-pseudoreplication).
		for _, uk := range unitOrder {
			uMean := meanSlice(unitVals[uk])
			groupUnitMeans[uk.group] = append(groupUnitMeans[uk.group], uMean)
			groupUnitSamples[uk.group] = append(groupUnitSamples[uk.group], uk.sample)
			if pid := unitPairID[uk]; pid != "" {
				if pairLookup[uk.group] == nil {
					pairLookup[uk.group] = map[string][]float64{}
				}
				pairLookup[uk.group][pid] = append(pairLookup[uk.group][pid], uMean)
			}
		}
	}

	summaries := make([]GroupSummaryStat, 0, len(groupOrder))
	totalUnits := 0
	for _, grp := range groupOrder {
		vals := groupUnitMeans[grp]
		totalUnits += len(vals)
		okSD := len(vals) >= 2
		sd := sampleSD(vals)
		sem := 0.0
		if okSD && len(vals) > 0 {
			sem = sd / math.Sqrt(float64(len(vals)))
		}
		disp := grp
		if opts.Blinded {
			disp = blindMap[grp]
		}
		summaries = append(summaries, GroupSummaryStat{
			Group:         grp,
			DisplayGroup:  disp,
			UnitN:         len(vals),
			MeasurementN:  len(rawGroupVals[grp]),
			Mean:          meanSlice(vals),
			Median:        medianSlice(vals),
			SD:            sd,
			SEM:           sem,
			SDEstimable:   okSD,
			UnitMeans:     vals,
			UnitSampleIDs: groupUnitSamples[grp],
		})
	}

	testKind := strings.ToLower(strings.TrimSpace(opts.TestKind))
	if testKind == "" || testKind == "auto" {
		if len(groupOrder) == 2 {
			testKind = "welch_t"
		} else {
			testKind = "one_way_anova"
		}
	}

	res := GroupCompareResult{
		TestKind:             testKind,
		Blinded:              opts.Blinded,
		DisplayMap:           blindMap,
		Groups:               summaries,
		Estimable:            true,
		TotalBiologicalUnits: len(unitOrder),
		TotalRawMeasurements: len(measurements),
	}
	if opts.TreatTechnicalAsN && len(measurements) > len(unitOrder) {
		res.PseudoReplicationWarn = fmt.Sprintf("警告：已将 %d 条技术重复测量直接按样本量纳入检验（独立生物学样本仅 %d 例），存在伪重复 (Pseudo-replication) 风险。", len(measurements), len(unitOrder))
	} else if len(measurements) > len(unitOrder) {
		minGroupN := len(summaries[0].UnitMeans)
		for _, gs := range summaries {
			if gs.UnitN < minGroupN {
				minGroupN = gs.UnitN
			}
		}
		if minGroupN < 3 {
			res.PseudoReplicationWarn = fmt.Sprintf("检测到每例样本多次技术重复（原始 %d 条 -> 独立单位 %d 例，最小组 n=%d < 3）；当前统计已按独立单位先求均值，但样本量偏低。", len(measurements), len(unitOrder), minGroupN)
		}
	}

	switch testKind {
	case "welch_t":
		if len(summaries) != 2 {
			return GroupCompareResult{}, fmt.Errorf("welch_t requires exactly 2 groups, got %d", len(summaries))
		}
		res.TestLabel = "Welch's t-test"
		res.StatisticName = "t"
		tStat, df, p, estimable, reason := welchTTest(summaries[0].UnitMeans, summaries[1].UnitMeans)
		res.Estimable = estimable
		res.InestimableReason = reason
		res.Statistic = tStat
		res.DF1 = df
		res.PValue = p
	case "paired_t":
		if len(summaries) != 2 {
			return GroupCompareResult{}, fmt.Errorf("paired_t requires exactly 2 groups, got %d", len(summaries))
		}
		aVals, bVals, unmatched, pErr := pairedValues(groupOrder[0], groupOrder[1], pairLookup)
		if pErr != nil {
			return GroupCompareResult{}, pErr
		}
		res.UnmatchedPairIDs = unmatched
		if len(unmatched) > 0 {
			res.PairingWarn = fmt.Sprintf("检测到 %d 个未配对样本 (%s)，仅基于 %d 对完整配对单位执行检验。", len(unmatched), strings.Join(unmatched, ", "), len(aVals))
		}
		tStat, df, p, estimable, reason, err := pairedTTest(aVals, bVals)
		if err != nil {
			return GroupCompareResult{}, err
		}
		res.TestLabel = "Paired t-test"
		res.StatisticName = "t"
		res.Estimable = estimable
		res.InestimableReason = reason
		res.Statistic = tStat
		res.DF1 = df
		res.PValue = p
	case "wilcoxon_signed_rank":
		if len(summaries) != 2 {
			return GroupCompareResult{}, fmt.Errorf("wilcoxon_signed_rank requires exactly 2 groups, got %d", len(summaries))
		}
		aVals, bVals, unmatched, pErr := pairedValues(groupOrder[0], groupOrder[1], pairLookup)
		if pErr != nil {
			return GroupCompareResult{}, pErr
		}
		res.UnmatchedPairIDs = unmatched
		if len(unmatched) > 0 {
			res.PairingWarn = fmt.Sprintf("检测到 %d 个未配对样本 (%s)，仅基于 %d 对完整配对单位执行检验。", len(unmatched), strings.Join(unmatched, ", "), len(aVals))
		}
		wStat, p, estimable, reason := wilcoxonSignedRankTest(aVals, bVals)
		res.TestLabel = "Wilcoxon signed-rank"
		res.StatisticName = "W"
		res.Estimable = estimable
		res.InestimableReason = reason
		res.Statistic = wStat
		res.DF1 = float64(len(aVals))
		res.PValue = p
	case "mann_whitney":
		if len(summaries) != 2 {
			return GroupCompareResult{}, fmt.Errorf("mann_whitney requires exactly 2 groups, got %d", len(summaries))
		}
		uStat, p, err := mannWhitneyUTest(summaries[0].UnitMeans, summaries[1].UnitMeans)
		if err != nil {
			return GroupCompareResult{}, err
		}
		res.TestLabel = "Mann-Whitney U (normal approx, continuity-corrected)"
		res.StatisticName = "U"
		res.Statistic = uStat
		res.PValue = p
	case "one_way_anova":
		groupsVals := make([][]float64, 0, len(summaries))
		for _, gs := range summaries {
			groupsVals = append(groupsVals, gs.UnitMeans)
		}
		fStat, df1, df2, p, estimable, reason, err := oneWayANOVA(groupsVals)
		if err != nil {
			return GroupCompareResult{}, err
		}
		res.TestLabel = "One-way ANOVA"
		res.StatisticName = "F"
		res.Estimable = estimable
		res.InestimableReason = reason
		res.Statistic = fStat
		res.DF1 = df1
		res.DF2 = df2
		res.PValue = p
	default:
		return GroupCompareResult{}, fmt.Errorf("compare: unsupported test kind %q", testKind)
	}
	res.Significant05 = res.Estimable && !math.IsNaN(res.PValue) && res.PValue < 0.05
	return res, nil
}

func buildBlindMap(groups []string, blinded bool) map[string]string {
	if !blinded {
		return nil
	}
	out := make(map[string]string, len(groups))
	for i, g := range groups {
		out[g] = fmt.Sprintf("Blind-%c", 'A'+rune(i%26))
	}
	return out
}

func pairedValues(g1, g2 string, lookup map[string]map[string][]float64) ([]float64, []float64, []string, error) {
	seen := map[string]bool{}
	matched := []string{}
	unmatched := []string{}
	for k := range lookup[g1] {
		if seen[k] {
			continue
		}
		seen[k] = true
		if len(lookup[g2][k]) > 0 {
			matched = append(matched, k)
		} else {
			unmatched = append(unmatched, k)
		}
	}
	for k := range lookup[g2] {
		if seen[k] {
			continue
		}
		seen[k] = true
		unmatched = append(unmatched, k)
	}
	sort.Strings(matched)
	sort.Strings(unmatched)
	if len(matched) >= 2 {
		a := make([]float64, 0, len(matched))
		b := make([]float64, 0, len(matched))
		for _, k := range matched {
			a = append(a, meanSlice(lookup[g1][k]))
			b = append(b, meanSlice(lookup[g2][k]))
		}
		return a, b, unmatched, nil
	}
	return nil, nil, unmatched, fmt.Errorf("paired test requires at least 2 explicitly matched PairID pairs between %q and %q (found %d matched, %d unmatched)", g1, g2, len(matched), len(unmatched))
}

// wilcoxonSignedRankTest performs a two-sided Wilcoxon signed-rank test on paired differences
// using average ranks for ties, dropping zero differences, with continuity-corrected normal approximation.
func wilcoxonSignedRankTest(a, b []float64) (wStat, p float64, estimable bool, reason string) {
	if len(a) != len(b) || len(a) < 2 {
		return math.NaN(), math.NaN(), false, fmt.Sprintf("Wilcoxon signed-rank requires equal paired lengths >= 2 (got %d vs %d)", len(a), len(b))
	}
	type diffObs struct {
		abs  float64
		sign int
	}
	obs := make([]diffObs, 0, len(a))
	for i := range a {
		d := a[i] - b[i]
		if d == 0 {
			continue
		}
		sgn := 1
		if d < 0 {
			sgn = -1
			d = -d
		}
		obs = append(obs, diffObs{abs: d, sign: sgn})
	}
	n := len(obs)
	if n == 0 {
		return math.NaN(), math.NaN(), false, "All paired differences are zero; Wilcoxon signed-rank is inestimable"
	}
	sort.Slice(obs, func(i, j int) bool { return obs[i].abs < obs[j].abs })
	wPos, wNeg := 0.0, 0.0
	tieCorr := 0.0
	i := 0
	for i < n {
		j := i + 1
		for j < n && obs[j].abs == obs[i].abs {
			j++
		}
		t := float64(j - i)
		avgRank := (float64(i+1) + float64(j)) / 2.0
		for k := i; k < j; k++ {
			if obs[k].sign > 0 {
				wPos += avgRank
			} else {
				wNeg += avgRank
			}
		}
		if t > 1 {
			tieCorr += t*t*t - t
		}
		i = j
	}
	wStat = math.Min(wPos, wNeg)
	nf := float64(n)
	meanW := nf * (nf + 1) / 4.0
	varW := nf*(nf+1)*(2*nf+1)/24.0 - tieCorr/48.0
	if varW <= 0 {
		return wStat, math.NaN(), false, "Zero variance in signed-rank distribution"
	}
	z := (math.Abs(wPos-meanW) - 0.5) / math.Sqrt(varW)
	if z < 0 {
		z = 0
	}
	p = math.Erfc(z / math.Sqrt2)
	if p > 1 {
		p = 1
	}
	return wStat, p, true, ""
}

func meanSlice(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

func medianSlice(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	cp := append([]float64{}, xs...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2
}

func sampleVar(xs []float64) (float64, bool) {
	if len(xs) < 2 {
		return 0, false
	}
	m := meanSlice(xs)
	ss := 0.0
	for _, x := range xs {
		d := x - m
		ss += d * d
	}
	return ss / float64(len(xs)-1), true
}

func welchTTest(a, b []float64) (tStat, df, p float64, estimable bool, reason string) {
	if len(a) < 2 || len(b) < 2 {
		return math.NaN(), 0, math.NaN(), false, fmt.Sprintf("Welch t-test requires biological n >= 2 per group (got %d vs %d)", len(a), len(b))
	}
	va, _ := sampleVar(a)
	vb, _ := sampleVar(b)
	na := float64(len(a))
	nb := float64(len(b))
	se2 := va/na + vb/nb
	if se2 <= 0 {
		return math.NaN(), na + nb - 2, math.NaN(), false, "Zero within-group variance in both groups; Welch t-test is inestimable"
	}
	tStat = (meanSlice(a) - meanSlice(b)) / math.Sqrt(se2)
	num := se2 * se2
	den := (va/na)*(va/na)/(na-1) + (vb/nb)*(vb/nb)/(nb-1)
	if den <= 0 {
		df = na + nb - 2
	} else {
		df = num / den
	}
	p = twoTailedStudentP(math.Abs(tStat), df)
	return tStat, df, p, true, ""
}

func pairedTTest(a, b []float64) (tStat, df, p float64, estimable bool, reason string, err error) {
	if len(a) != len(b) || len(a) < 2 {
		return math.NaN(), 0, math.NaN(), false, "", fmt.Errorf("paired_t requires equal paired lengths >= 2 (got %d vs %d)", len(a), len(b))
	}
	diffs := make([]float64, len(a))
	for i := range a {
		diffs[i] = a[i] - b[i]
	}
	vd, _ := sampleVar(diffs)
	n := float64(len(diffs))
	df = n - 1
	if vd <= 0 {
		return math.NaN(), df, math.NaN(), false, "Zero variance across paired differences; Paired t-test is inestimable", nil
	}
	tStat = meanSlice(diffs) / math.Sqrt(vd/n)
	p = twoTailedStudentP(math.Abs(tStat), df)
	return tStat, df, p, true, "", nil
}

func mannWhitneyUTest(a, b []float64) (uStat, p float64, err error) {
	if len(a) == 0 || len(b) == 0 {
		return 0, 1, fmt.Errorf("mann_whitney requires non-empty groups")
	}
	type obs struct {
		val   float64
		group int
	}
	all := make([]obs, 0, len(a)+len(b))
	for _, x := range a {
		all = append(all, obs{val: x, group: 0})
	}
	for _, x := range b {
		all = append(all, obs{val: x, group: 1})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].val < all[j].val })

	rankSumA := 0.0
	tieCorrection := 0.0
	i := 0
	for i < len(all) {
		j := i + 1
		for j < len(all) && all[j].val == all[i].val {
			j++
		}
		t := float64(j - i)
		avgRank := (float64(i+1) + float64(j)) / 2.0
		for k := i; k < j; k++ {
			if all[k].group == 0 {
				rankSumA += avgRank
			}
		}
		if t > 1 {
			tieCorrection += t*t*t - t
		}
		i = j
	}
	na := float64(len(a))
	nb := float64(len(b))
	uA := rankSumA - na*(na+1)/2.0
	uB := na*nb - uA
	uStat = math.Min(uA, uB)
	n := na + nb
	meanU := na * nb / 2.0
	varU := (na * nb / 12.0) * ((n + 1) - tieCorrection/(n*(n-1)))
	if varU <= 0 {
		return uStat, 1, nil
	}
	// Continuity correction for two-sided normal approximation
	z := (math.Abs(uA-meanU) - 0.5) / math.Sqrt(varU)
	if z < 0 {
		z = 0
	}
	p = math.Erfc(z / math.Sqrt2)
	if p > 1 {
		p = 1
	}
	return uStat, p, nil
}

func oneWayANOVA(groups [][]float64) (fStat, df1, df2, p float64, estimable bool, reason string, err error) {
	if len(groups) < 2 {
		return math.NaN(), 0, 0, math.NaN(), false, "", fmt.Errorf("one_way_anova requires at least 2 groups")
	}
	allVals := []float64{}
	for idx, g := range groups {
		if len(g) == 0 {
			return math.NaN(), 0, 0, math.NaN(), false, "", fmt.Errorf("one_way_anova group %d is empty", idx)
		}
		allVals = append(allVals, g...)
	}
	nTotal := len(allVals)
	k := len(groups)
	if nTotal <= k {
		return math.NaN(), float64(k - 1), 0, math.NaN(), false, "ANOVA requires total observations > group count", nil
	}
	grandMean := meanSlice(allVals)
	ssBetween := 0.0
	ssWithin := 0.0
	for _, g := range groups {
		gm := meanSlice(g)
		ssBetween += float64(len(g)) * (gm - grandMean) * (gm - grandMean)
		for _, x := range g {
			d := x - gm
			ssWithin += d * d
		}
	}
	df1 = float64(k - 1)
	df2 = float64(nTotal - k)
	msBetween := ssBetween / df1
	msWithin := ssWithin / df2
	if msWithin <= 0 {
		return math.NaN(), df1, df2, math.NaN(), false, "Zero within-group variance; ANOVA F-test is inestimable", nil
	}
	fStat = msBetween / msWithin
	x := df2 / (df2 + df1*fStat)
	p = regularizedBeta(x, df2/2.0, df1/2.0)
	return fStat, df1, df2, p, true, "", nil
}

func twoTailedStudentP(absT, df float64) float64 {
	if df <= 0 || math.IsNaN(absT) {
		return 1
	}
	if math.IsInf(absT, 1) {
		return 0
	}
	x := df / (df + absT*absT)
	p := regularizedBeta(x, df/2.0, 0.5)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// regularizedBeta computes I_x(a, b) using Lentz's continued fraction (Numerical Recipes).
func regularizedBeta(x, a, b float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	la, _ := math.Lgamma(a)
	lb, _ := math.Lgamma(b)
	lab, _ := math.Lgamma(a + b)
	bt := math.Exp(lab - la - lb + a*math.Log(x) + b*math.Log(1-x))
	if x < (a+1.0)/(a+b+2.0) {
		return bt * betacf(a, b, x) / a
	}
	return 1.0 - bt*betacf(b, a, 1.0-x)/b
}

func betacf(a, b, x float64) float64 {
	const maxIter = 200
	const eps = 3e-12
	const fpMin = 1e-30
	qab := a + b
	qap := a + 1.0
	qam := a - 1.0
	c := 1.0
	d := 1.0 - qab*x/qap
	if math.Abs(d) < fpMin {
		d = fpMin
	}
	d = 1.0 / d
	h := d
	for m := 1; m <= maxIter; m++ {
		mf := float64(m)
		m2 := 2.0 * mf
		aa := mf * (b - mf) * x / ((qam + m2) * (a + m2))
		d = 1.0 + aa*d
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = 1.0 + aa/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1.0 / d
		h *= d * c
		aa = -(a + mf) * (qab + mf) * x / ((a + m2) * (qap + m2))
		d = 1.0 + aa*d
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = 1.0 + aa/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1.0 / d
		del := d * c
		h *= del
		if math.Abs(del-1.0) < eps {
			break
		}
	}
	return h
}
