package asterviz

import (
	"fmt"
	"strings"
)

// Wave4CapabilityRegistrations returns the authoritative Track A Wave 4 molecular biology capability
// metadata with real AsterML v2 schema_ref values and closed-loop design/reading/run support.
func Wave4CapabilityRegistrations() []ComponentCapabilityRegistration {
	return []ComponentCapabilityRegistration{
		{
			ID:          "labware.gel_lanes",
			Component:   "SC-05",
			Version:     1,
			Description: "Plan electrophoresis gel lanes (SDS-PAGE kDa / agarose bp) with non-linear log10 marker ladder calibration, strict kDa/bp vs mm isolation, and comb well-volume overflow blocking.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "plate@1/gel_lanes",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"gel lanes", "SDS-PAGE", "agarose", "kDa", "bp", "electrophoresis", "电泳", "凝胶泳道", "SC-05"},
		},
		{
			ID:          "imaging.wb_membrane_cut",
			Component:   "SC-30",
			Version:     1,
			Description: "Plan Western Blot membrane cutting on a strict log-kDa axis with <5 kDa band-cut collision blocking, same-strip host-species conflict checks, and per-strip >2 MiB ECL blot image archival.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "attachment@1/wb_membrane_cut",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"Western Blot", "membrane cut", "kDa", "ECL", "antibody host", "裁膜", "条带校准", "SC-30"},
		},
		{
			ID:          "schedule.thermocycler",
			Component:   "SC-23",
			Version:     1,
			Description: "Edit PCR / SYBR qPCR / Touchdown thermal cycler profiles with ramp-included runtime calculation, SC-21 timeline interval bridging, heated-lid safety blocking, and optical plate-read guards.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "timer@1/thermocycler",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"thermocycler", "PCR", "qPCR", "Touchdown", "melt curve", "热循环", "SC-23"},
		},
		{
			ID:          "reagent.group_mastermix",
			Component:   "SC-12",
			Version:     1,
			Description: "Compute ordered multi-reagent Master Mix recipes (fixed_vol, concentration, percent, balance_water) preserving user pipetting StepOrder, excluding per-well templates, flagging <2 uL transfers, and blocking volume overflow.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "calculator@1/group_mastermix",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"Master Mix", "PCR mix", "pipetting order", "reagent mix", "多组分工作液", "SC-12"},
		},
	}
}

// Wave4CapabilityRegistrationsYAML formats Wave4CapabilityRegistrations as YAML blocks
// conforming to parallel-tracks-guide.md §3.
func Wave4CapabilityRegistrationsYAML() string {
	var b strings.Builder
	for i, r := range Wave4CapabilityRegistrations() {
		if i > 0 {
			b.WriteString("\n---\n")
		}
		fmt.Fprintf(&b, "id: %s\n", r.ID)
		fmt.Fprintf(&b, "component: %s\n", r.Component)
		fmt.Fprintf(&b, "version: %d\n", r.Version)
		fmt.Fprintf(&b, "description: %s\n", r.Description)
		b.WriteString("operations:\n")
		for _, op := range r.Operations {
			fmt.Fprintf(&b, "  - %s\n", op)
		}
		fmt.Fprintf(&b, "schema_ref: %s\n", r.SchemaRef)
		b.WriteString("supports:\n")
		for _, sp := range r.Supports {
			fmt.Fprintf(&b, "  - %s\n", sp)
		}
		b.WriteString("search_terms:\n")
		for _, st := range r.SearchTerms {
			fmt.Fprintf(&b, "  - %s\n", st)
		}
	}
	return b.String()
}
