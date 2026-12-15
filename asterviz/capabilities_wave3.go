package asterviz

import (
	"fmt"
	"strings"
)

// ComponentCapabilityRegistration declares the minimal capability metadata defined in
// parallel-tracks-guide.md §3 for Track B (Scientific ACI) discovery without parallel schemas.
type ComponentCapabilityRegistration struct {
	ID          string   `json:"id" yaml:"id"`
	Component   string   `json:"component" yaml:"component"`
	Version     int      `json:"version" yaml:"version"`
	Description string   `json:"description" yaml:"description"`
	Operations  []string `json:"operations" yaml:"operations"`
	SchemaRef   string   `json:"schema_ref" yaml:"schema_ref"`
	Supports    []string `json:"supports" yaml:"supports"`
	SearchTerms []string `json:"search_terms" yaml:"search_terms"`
}

// Wave3CapabilityRegistrations returns the authoritative Track A Wave 3 capability metadata
// with real AsterML v2 schema_ref values and currently closed-loop design/reading/run support.
func Wave3CapabilityRegistrations() []ComponentCapabilityRegistration {
	return []ComponentCapabilityRegistration{
		{
			ID:          "sample.assay_mapping",
			Component:   "SC-09",
			Version:     1,
			Description: "Allocate independent samples to assay targets while isolating independent negative controls.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "data_table@1/allocation_matrix",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"sample allocation", "assay mapping", "样本分配", "检测矩阵", "SC-09"},
		},
		{
			ID:          "labware.slide_rack",
			Component:   "SC-04",
			Version:     1,
			Description: "Organize slides, tissue sections, staining regions, antibody panels, rack slots, and No-primary controls with SC-11 operation target binding.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "plate@1/rack_1d",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"slide rack", "staining region", "histology", "immunofluorescence", "玻片", "染色架", "SC-04"},
		},
		{
			ID:          "schedule.proportional_timeline",
			Component:   "SC-21",
			Version:     1,
			Description: "Render duration-proportional multi-lane protocol timelines with hands-on/wait split, cross-day markers, live timer recovery, and Plan-vs-Actual overtime tracking.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "timer@1/proportional_timeline",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"proportional timeline", "schedule", "incubation", "比例时间线", "耗时分布", "SC-21"},
		},
		{
			ID:          "imaging.multi_condition_compare",
			Component:   "SC-32",
			Version:     1,
			Description: "Compare multi-condition microscopy images with calibrated physical scale bars, non-destructive ROIs, exposure consistency checks, and >2 MiB content-addressed external attachment storage.",
			Operations:  []string{"inspect", "create", "update"},
			SchemaRef:   "attachment@1/image_compare",
			Supports:    []string{"design", "reading", "run"},
			SearchTerms: []string{"image comparison", "microscopy", "scale bar", "ROI", "多条件图像对照", "显微图像", "SC-32"},
		},
	}
}

// Wave3CapabilityRegistrationsYAML formats Wave3CapabilityRegistrations as clean YAML blocks
// conforming to parallel-tracks-guide.md §3.
func Wave3CapabilityRegistrationsYAML() string {
	var b strings.Builder
	for i, r := range Wave3CapabilityRegistrations() {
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
