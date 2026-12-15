package asterdoc

import (
	"math"
	"testing"
)

func TestThermocycler_LidSafetyDurationAndTimelineBridge(t *testing.T) {
	qpcr := DefaultThermocyclerModel("rt_qpcr_sybr")
	eval := EvaluateThermocycler(qpcr)
	if _, blocked := HasBlockingThermocyclerIssue(eval); blocked {
		t.Fatalf("valid qPCR preset must not be blocked: %+v", eval.Issues)
	}
	if !eval.HasPlateRead {
		t.Fatalf("qPCR preset must include optical PlateRead step")
	}
	// Total runtime must exceed pure dwell time because ramp time is included!
	if eval.RampSec <= 0 || eval.MeltSec <= 0 || eval.TotalSec <= eval.DwellSec {
		t.Fatalf("expected positive ramp (%v) and melt (%v) time adding above dwell (%v -> %v)", eval.RampSec, eval.MeltSec, eval.DwellSec, eval.TotalSec)
	}

	// Lid temp < max step temp (95 C) emits warning (oil-sealed/instrument protocols still allowed), while out-of-range temp blocks
	lowLid := DefaultThermocyclerModel("standard_pcr")
	lowLid.LidTempC = 85
	evLowLid := EvaluateThermocycler(lowLid)
	if blk, ok := HasBlockingThermocyclerIssue(evLowLid); ok {
		t.Fatalf("85C lid temp should warn rather than hard-block: %+v", blk)
	}
	foundLidWarn := false
	for _, it := range evLowLid.Issues {
		if it.Code == "lid_temp_too_low" && it.Severity == "warning" {
			foundLidWarn = true
		}
	}
	if !foundLidWarn {
		t.Fatalf("expected lid_temp_too_low warning, got %+v", evLowLid.Issues)
	}
	badLid := DefaultThermocyclerModel("standard_pcr")
	badLid.LidTempC = 140
	if blk, ok := HasBlockingThermocyclerIssue(EvaluateThermocycler(badLid)); !ok || blk.Code != "lid_temp_out_of_range" {
		t.Fatalf("expected out-of-range lid temp 140C to hard-block, got ok=%v issue=%+v", ok, blk)
	}

	// Bridge into SC-21 proportional timeline
	iv := qpcr.ToTimelineInterval("分子间", 15)
	if iv.ActionKind != "wait" || math.Abs(iv.DurationMin-(eval.TotalSec/60.0)) > 0.2 {
		t.Fatalf("unexpected SC-21 interval bridge: %+v (evalTotal=%v)", iv, eval.TotalSec)
	}

	// Round-trip through AsterML Parse & spec validation (including InfiniteHold open phase!)
	td := DefaultThermocyclerModel("touchdown_pcr")
	data := SerializeThermocyclerToTimer("timer-tc", "Touchdown", td)
	src := "---\nasterml: \"2.1\"\nid: exp-tc\ntitle: TC\nstage: planned\n---\n\n```asterlab\n" + mustYAML(t, data) + "```\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse thermocycler AsterML failed: %v\n%s", err, src)
	}
	parsed, ok := ParseThermocyclerFromTimer(doc.Modules[0].Data)
	if !ok || parsed.Preset != "touchdown_pcr" || len(parsed.Stages) != 4 {
		t.Fatalf("ParseThermocyclerFromTimer mismatch: ok=%v parsed=%+v", ok, parsed)
	}
	if evalTD := EvaluateThermocycler(parsed); !evalTD.HasInfiniteHold {
		t.Fatalf("expected infinite hold step to round-trip")
	}
}
