package asterdoc

import (
	"fmt"
	"math"
	"strings"
)

// ThermocyclerStep represents one hold/dwell step inside a thermal cycling stage.
type ThermocyclerStep struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	TempC             float64 `json:"tempC"`
	DurationSec       int     `json:"durationSec"` // 0 allowed only when InfiniteHold is true
	InfiniteHold      bool    `json:"infiniteHold,omitempty"`
	PlateRead         bool    `json:"plateRead,omitempty"`         // Optical fluorescence acquisition (qPCR)
	DeltaTempPerCycle float64 `json:"deltaTempPerCycle,omitempty"` // Touchdown °C/cycle shift
}

// ThermocyclerStage groups steps that execute together for Cycles iterations (or 1x for hold/melt).
type ThermocyclerStage struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Kind      string             `json:"kind"`   // "initial_denature" | "cycle" | "final_extension" | "melt_curve" | "hold"
	Cycles    int                `json:"cycles"` // >= 1
	Steps     []ThermocyclerStep `json:"steps,omitempty"`
	MeltStart float64            `json:"meltStartC,omitempty"`
	MeltEnd   float64            `json:"meltEndC,omitempty"`
	MeltRate  float64            `json:"meltRateCPerSec,omitempty"`
}

// ThermocyclerModel is the canonical SC-23 thermal cycler program persisted via timer@1
// (`mode: "cycle"`, `schedule_window: "thermocycler"`).
type ThermocyclerModel struct {
	ID              string              `json:"id"`
	Title           string              `json:"title"`
	Preset          string              `json:"preset"` // "standard_pcr" | "rt_qpcr_sybr" | "touchdown_pcr" | "custom"
	LidTempC        float64             `json:"lidTempC"`
	RampRateCPerSec float64             `json:"rampRateCPerSec"`
	EnableMeltCurve bool                `json:"enableMeltCurve,omitempty"`
	Stages          []ThermocyclerStage `json:"stages,omitempty"`
	Status          string              `json:"status,omitempty"`
	StartedAt       string              `json:"startedAt,omitempty"`
	AccumulatedSec  int                 `json:"accumulatedSec,omitempty"`
}

// ThermocyclerIssue reports lid safety blocks, qPCR missing optical reads, or invalid durations.
type ThermocyclerIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning" | "info"
	StageID  string `json:"stageID,omitempty"`
	Blocking bool   `json:"blocking,omitempty"`
	Message  string `json:"message"`
}

// ThermocyclerEval holds calculated timing, temperature envelope, and validation diagnostics.
type ThermocyclerEval struct {
	DwellSec        float64             `json:"dwellSec"`
	RampSec         float64             `json:"rampSec"`
	MeltSec         float64             `json:"meltSec"`
	TotalSec        float64             `json:"totalSec"`
	MaxStepTempC    float64             `json:"maxStepTempC"`
	MinStepTempC    float64             `json:"minStepTempC"`
	TotalCycles     int                 `json:"totalCycles"`
	HasPlateRead    bool                `json:"hasPlateRead"`
	HasInfiniteHold bool                `json:"hasInfiniteHold"`
	Issues          []ThermocyclerIssue `json:"issues,omitempty"`
}

// IsThermocyclerTimer reports whether a timer@1 payload encodes an SC-23 thermocycler program.
func IsThermocyclerTimer(data map[string]any) bool {
	if data == nil {
		return false
	}
	if kind := strings.TrimSpace(textValue(data, "kind")); kind != "" && kind != "timer" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(textValue(data, "schedule_window")), "thermocycler")
}

// DefaultThermocyclerModel builds a starter thermal cycler program for common presets.
func DefaultThermocyclerModel(preset string) ThermocyclerModel {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "rt_qpcr_sybr", "qpcr":
		return ThermocyclerModel{
			ID:              "timer-thermocycler",
			Title:           "SYBR Green qPCR 热循环程序",
			Preset:          "rt_qpcr_sybr",
			LidTempC:        105,
			RampRateCPerSec: 3.0,
			EnableMeltCurve: true,
			Stages: []ThermocyclerStage{
				{
					ID: "st-init", Name: "预变性", Kind: "initial_denature", Cycles: 1,
					Steps: []ThermocyclerStep{
						{ID: "s1", Name: "预变性", TempC: 95, DurationSec: 180},
					},
				},
				{
					ID: "st-amp", Name: "两步法扩增", Kind: "cycle", Cycles: 40,
					Steps: []ThermocyclerStep{
						{ID: "s2", Name: "变性", TempC: 95, DurationSec: 10},
						{ID: "s3", Name: "退火/延伸 (采荧光)", TempC: 60, DurationSec: 30, PlateRead: true},
					},
				},
				{
					ID: "st-melt", Name: "熔解曲线", Kind: "melt_curve", Cycles: 1, MeltStart: 65, MeltEnd: 95, MeltRate: 0.5,
					Steps: []ThermocyclerStep{
						{ID: "s4", Name: "高分熔解", TempC: 95, DurationSec: 15, PlateRead: true},
					},
				},
			},
		}
	case "touchdown_pcr", "touchdown":
		return ThermocyclerModel{
			ID:              "timer-thermocycler",
			Title:           "Touchdown PCR 热循环程序",
			Preset:          "touchdown_pcr",
			LidTempC:        105,
			RampRateCPerSec: 3.0,
			Stages: []ThermocyclerStage{
				{
					ID: "st-init", Name: "预变性", Kind: "initial_denature", Cycles: 1,
					Steps: []ThermocyclerStep{{ID: "s1", Name: "预变性", TempC: 95, DurationSec: 180}},
				},
				{
					ID: "st-td", Name: "降落循环", Kind: "cycle", Cycles: 10,
					Steps: []ThermocyclerStep{
						{ID: "s2", Name: "变性", TempC: 95, DurationSec: 20},
						{ID: "s3", Name: "降落退火", TempC: 65, DurationSec: 30, DeltaTempPerCycle: -0.5},
						{ID: "s4", Name: "延伸", TempC: 72, DurationSec: 45},
					},
				},
				{
					ID: "st-main", Name: "主扩增循环", Kind: "cycle", Cycles: 25,
					Steps: []ThermocyclerStep{
						{ID: "s5", Name: "变性", TempC: 95, DurationSec: 20},
						{ID: "s6", Name: "退火", TempC: 60, DurationSec: 30},
						{ID: "s7", Name: "延伸", TempC: 72, DurationSec: 45},
					},
				},
				{
					ID: "st-hold", Name: "终末保温", Kind: "hold", Cycles: 1,
					Steps: []ThermocyclerStep{{ID: "s8", Name: "4°C 保存", TempC: 4, InfiniteHold: true}},
				},
			},
		}
	default:
		return ThermocyclerModel{
			ID:              "timer-thermocycler",
			Title:           "常规 PCR 热循环程序",
			Preset:          "standard_pcr",
			LidTempC:        105,
			RampRateCPerSec: 3.5,
			Stages: []ThermocyclerStage{
				{
					ID: "st-init", Name: "预变性", Kind: "initial_denature", Cycles: 1,
					Steps: []ThermocyclerStep{{ID: "s1", Name: "预变性", TempC: 95, DurationSec: 180}},
				},
				{
					ID: "st-pcr", Name: "扩增循环", Kind: "cycle", Cycles: 35,
					Steps: []ThermocyclerStep{
						{ID: "s2", Name: "变性", TempC: 95, DurationSec: 30},
						{ID: "s3", Name: "退火", TempC: 58, DurationSec: 30},
						{ID: "s4", Name: "延伸", TempC: 72, DurationSec: 45},
					},
				},
				{
					ID: "st-ext", Name: "终延伸", Kind: "final_extension", Cycles: 1,
					Steps: []ThermocyclerStep{{ID: "s5", Name: "终延伸", TempC: 72, DurationSec: 300}},
				},
				{
					ID: "st-hold", Name: "保存", Kind: "hold", Cycles: 1,
					Steps: []ThermocyclerStep{{ID: "s6", Name: "4°C Hold", TempC: 4, InfiniteHold: true}},
				},
			},
		}
	}
}

// EvaluateThermocycler calculates ramp/dwell/total runtime and enforces lid-temp & qPCR optical guards.
func EvaluateThermocycler(m ThermocyclerModel) ThermocyclerEval {
	eval := ThermocyclerEval{MinStepTempC: 999}
	ramp := m.RampRateCPerSec
	if ramp <= 0 {
		ramp = 3.0
	}
	prevTemp := 25.0 // Ambient block start temperature
	cyclePlateRead := false

	for _, st := range m.Stages {
		cycles := st.Cycles
		if cycles < 1 {
			cycles = 1
		}
		if st.Kind == "cycle" {
			eval.TotalCycles += cycles
		}
		if st.Kind == "melt_curve" || (m.EnableMeltCurve && st.MeltEnd > st.MeltStart && st.MeltRate > 0) {
			rate := st.MeltRate
			if rate <= 0 {
				rate = 0.5
			}
			mStart := st.MeltStart
			mEnd := st.MeltEnd
			span := math.Abs(mEnd - mStart)
			if span == 0 {
				span = 30
			}
			if st.Kind == "melt_curve" {
				// Ramp from previous block temp to MeltStart, then run the melt ramp once (no double-counting).
				eval.RampSec += math.Abs(mStart-prevTemp) / ramp
				eval.MeltSec += span / rate
				prevTemp = mEnd
				continue
			}
			eval.MeltSec += span / rate
		}
		for c := 0; c < cycles; c++ {
			for _, step := range st.Steps {
				effTemp := step.TempC + float64(c)*step.DeltaTempPerCycle
				if effTemp > eval.MaxStepTempC {
					eval.MaxStepTempC = effTemp
				}
				if effTemp < eval.MinStepTempC {
					eval.MinStepTempC = effTemp
				}
				if effTemp < 0 || effTemp > 105 {
					eval.Issues = append(eval.Issues, ThermocyclerIssue{
						Code:     "temp_out_of_range",
						Severity: "error",
						StageID:  st.ID,
						Blocking: true,
						Message:  fmt.Sprintf("步骤 %q 温度 %.1f°C 超出热模块安全工作范围 [0, 105]°C", step.Name, effTemp),
					})
				}
				if step.PlateRead {
					eval.HasPlateRead = true
					if st.Kind == "cycle" {
						cyclePlateRead = true
					}
				}
				eval.RampSec += math.Abs(effTemp-prevTemp) / ramp
				prevTemp = effTemp
				if step.InfiniteHold {
					eval.HasInfiniteHold = true
				} else {
					eval.DwellSec += float64(step.DurationSec)
				}
			}
		}
	}
	if eval.MinStepTempC == 999 {
		eval.MinStepTempC = 0
	}
	eval.TotalSec = math.Round(eval.DwellSec + eval.RampSec + eval.MeltSec)

	// Guard 1: Risk warning when lid temperature is below peak block temp + 2°C (physical extremes remain blocked above)
	if m.LidTempC < 0 || m.LidTempC > 125 {
		eval.Issues = append(eval.Issues, ThermocyclerIssue{
			Code:     "lid_temp_out_of_range",
			Severity: "error",
			Blocking: true,
			Message:  fmt.Sprintf("热盖温度 %.1f°C 超出物理安全范围 [0, 125]°C", m.LidTempC),
		})
	} else if m.LidTempC <= eval.MaxStepTempC+1.99 {
		eval.Issues = append(eval.Issues, ThermocyclerIssue{
			Code:     "lid_temp_too_low",
			Severity: "warning",
			Blocking: false,
			Message:  fmt.Sprintf("热盖温度提示：当前 %.1f°C 低于模块峰值温度 %.1f°C + 2°C，常规体系易管壁冷凝（若使用矿物油封液或仪器热盖关闭模式可按需确认）", m.LidTempC, eval.MaxStepTempC),
		})
	}
	// Guard 2: qPCR cycle stage requires optical PlateRead camera icon
	if strings.Contains(strings.ToLower(m.Preset), "qpcr") && !cyclePlateRead {
		eval.Issues = append(eval.Issues, ThermocyclerIssue{
			Code:     "missing_plate_read",
			Severity: "warning",
			Message:  "qPCR 程序扩增循环尚未勾选荧光采集步（Plate Read / 相机标记）",
		})
	}
	return eval
}

// HasBlockingThermocyclerIssue reports whether any issue blocks freezing to Run.
func HasBlockingThermocyclerIssue(eval ThermocyclerEval) (ThermocyclerIssue, bool) {
	for _, it := range eval.Issues {
		if it.Blocking {
			return it, true
		}
	}
	return ThermocyclerIssue{}, false
}

// ToTimelineInterval bridges SC-23 calculated duration directly into Wave 3 SC-21 proportional timeline.
func (m ThermocyclerModel) ToTimelineInterval(lane string, offsetMin float64) TimelineInterval {
	eval := EvaluateThermocycler(m)
	durMin := math.Round((eval.TotalSec/60.0)*10) / 10
	if durMin < 1 {
		durMin = 1
	}
	if strings.TrimSpace(lane) == "" {
		lane = "热循环仪"
	}
	return TimelineInterval{
		ID:           firstNonEmpty(m.ID, "timer-thermocycler"),
		Label:        firstNonEmpty(m.Title, "热循环上机"),
		Lane:         lane,
		ActionKind:   "wait",
		OffsetMin:    offsetMin,
		DurationMin:  durMin,
		WindowMinMin: math.Max(1, durMin*0.9),
		WindowMaxMin: durMin * 1.15,
		Status:       firstNonEmpty(m.Status, "idle"),
		StartedAt:    m.StartedAt,
	}
}

// ParseThermocyclerFromTimer decodes a ThermocyclerModel from a timer@1 YAML map.
func ParseThermocyclerFromTimer(data map[string]any) (ThermocyclerModel, bool) {
	if !IsThermocyclerTimer(data) {
		return ThermocyclerModel{}, false
	}
	m := ThermocyclerModel{
		ID:              textValue(data, "id"),
		Title:           firstNonEmpty(textValue(data, "title"), "PCR 热循环程序"),
		Preset:          "custom",
		LidTempC:        105,
		RampRateCPerSec: 3.0,
		Status:          firstNonEmpty(textValue(data, "status"), "idle"),
		StartedAt:       textValue(data, "started_at"),
	}
	if es, ok := numericValue(data["elapsed_sec"]); ok {
		m.AccumulatedSec = int(es)
	}

	stageOrder := []string{}
	stageByID := map[string]*ThermocyclerStage{}
	for idx, ph := range mapSlice(data["phases"]) {
		if idx == 0 {
			if pr := textValue(ph, "preset"); pr != "" {
				m.Preset = pr
			}
			if lid, ok := numericValue(ph["lid_temp_c"]); ok {
				m.LidTempC = lid
			}
			if ramp, ok := numericValue(ph["ramp_rate_c_per_s"]); ok && ramp > 0 {
				m.RampRateCPerSec = ramp
			}
			if em, ok := ph["enable_melt_curve"].(bool); ok {
				m.EnableMeltCurve = em
			}
		}
		sid := firstNonEmpty(textValue(ph, "stage_id"), "st-1")
		st, exists := stageByID[sid]
		if !exists {
			cyc := 1
			if cn, ok := numericValue(ph["cycles"]); ok && cn >= 1 {
				cyc = int(cn)
			}
			ms, _ := numericValue(ph["melt_start_c"])
			me, _ := numericValue(ph["melt_end_c"])
			mr, _ := numericValue(ph["melt_rate_c_per_s"])
			st = &ThermocyclerStage{
				ID:        sid,
				Name:      firstNonEmpty(textValue(ph, "stage_name"), "扩增阶段"),
				Kind:      firstNonEmpty(textValue(ph, "stage_kind"), "cycle"),
				Cycles:    cyc,
				MeltStart: ms,
				MeltEnd:   me,
				MeltRate:  mr,
			}
			stageByID[sid] = st
			stageOrder = append(stageOrder, sid)
		}
		durSec := int(math.Round(durationMinFromMap(ph) * 60.0))
		if ds, ok := numericValue(ph["duration_sec"]); ok && ds > 0 {
			durSec = int(ds)
		}
		tempC, _ := numericValue(ph["temp_c"])
		plateRead, _ := ph["plate_read"].(bool)
		infHold := strings.EqualFold(textValue(ph, "mode"), "open")
		deltaT, _ := numericValue(ph["delta_temp_per_cycle"])
		st.Steps = append(st.Steps, ThermocyclerStep{
			ID:                firstNonEmpty(textValue(ph, "step_id"), fmt.Sprintf("s%d", idx+1)),
			Name:              textValue(ph, "name"),
			TempC:             tempC,
			DurationSec:       durSec,
			InfiniteHold:      infHold,
			PlateRead:         plateRead,
			DeltaTempPerCycle: deltaT,
		})
	}
	for _, sid := range stageOrder {
		m.Stages = append(m.Stages, *stageByID[sid])
	}
	return m, true
}

// SerializeThermocyclerToTimer encodes a ThermocyclerModel into a valid timer@1 map
// satisfying spec.go's timer-fields validator (cycle mode + valid phase duration or open hold).
func SerializeThermocyclerToTimer(id, title string, m ThermocyclerModel) map[string]any {
	if strings.TrimSpace(id) == "" {
		id = firstNonEmpty(m.ID, "timer-thermocycler")
	}
	if strings.TrimSpace(title) == "" {
		title = firstNonEmpty(m.Title, "PCR 热循环程序")
	}
	var phases []any
	for _, st := range m.Stages {
		cycles := st.Cycles
		if cycles < 1 {
			cycles = 1
		}
		for _, step := range st.Steps {
			ph := map[string]any{
				"step_id":     firstNonEmpty(step.ID, fmt.Sprintf("s%d", len(phases)+1)),
				"name":        firstNonEmpty(step.Name, st.Name, "恒温步骤"),
				"stage_id":    st.ID,
				"stage_name":  st.Name,
				"stage_kind":  st.Kind,
				"cycles":      cycles,
				"temp_c":      step.TempC,
				"plate_read":  step.PlateRead,
			}
			if step.DeltaTempPerCycle != 0 {
				ph["delta_temp_per_cycle"] = step.DeltaTempPerCycle
			}
			if st.MeltEnd > st.MeltStart {
				ph["melt_start_c"] = st.MeltStart
				ph["melt_end_c"] = st.MeltEnd
				ph["melt_rate_c_per_s"] = st.MeltRate
			}
			if step.InfiniteHold {
				ph["mode"] = "open"
			} else {
				dur := step.DurationSec
				if dur <= 0 {
					dur = 10
				}
				ph["duration_sec"] = dur
				ph["duration"] = map[string]any{"value": dur, "unit": "s"}
			}
			if len(phases) == 0 {
				ph["preset"] = firstNonEmpty(m.Preset, "standard_pcr")
				ph["lid_temp_c"] = m.LidTempC
				ph["ramp_rate_c_per_s"] = m.RampRateCPerSec
				ph["enable_melt_curve"] = m.EnableMeltCurve
			}
			phases = append(phases, ph)
		}
	}
	if len(phases) == 0 {
		phases = append(phases, map[string]any{
			"name":              "预变性",
			"stage_id":          "st-init",
			"stage_name":        "预变性",
			"stage_kind":        "initial_denature",
			"cycles":            1,
			"temp_c":            95.0,
			"duration_sec":      180,
			"duration":          map[string]any{"value": 180, "unit": "s"},
			"preset":            firstNonEmpty(m.Preset, "standard_pcr"),
			"lid_temp_c":        m.LidTempC,
			"ramp_rate_c_per_s": m.RampRateCPerSec,
		})
	}
	out := map[string]any{
		"kind":            "timer",
		"id":              id,
		"schema":          1,
		"title":           title,
		"mode":            "cycle",
		"rounds":          1,
		"schedule_window": "thermocycler",
		"phases":          phases,
		"status":          firstNonEmpty(m.Status, "idle"),
		"elapsed_sec":     m.AccumulatedSec,
	}
	if m.StartedAt != "" {
		out["started_at"] = m.StartedAt
	}
	return out
}
