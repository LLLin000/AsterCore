package asterviz

import (
	"fmt"
	"strings"
)

// Wave6CapabilityRegistrations returns the remaining 10 Track A Wave 6 scientific capabilities (total 34/34).
func Wave6CapabilityRegistrations() []ComponentCapabilityRegistration {
	return []ComponentCapabilityRegistration{
		{ID: "labware.cryo_box", Component: "SC-02", Version: 1, Description: "Plan 9x9 cryo storage boxes preserving parent sample linkage and passage tracking.", Operations: []string{"inspect", "create", "update"}, SchemaRef: "plate@1/cryo_box", Supports: []string{"design", "reading", "run"}},
		{ID: "labware.culture_dish", Component: "SC-03", Version: 1, Description: "Manage culture dishes & Transwell inserts with physical growth area (cm2) and TEER tracking.", Operations: []string{"inspect", "create", "update"}, SchemaRef: "plate@1/culture_dish", Supports: []string{"design", "reading", "run"}},
		{ID: "labware.animal_cage", Component: "SC-06", Version: 1, Description: "Assign animal subjects to cages enforcing ethical cage capacity limits and AnimalID unit identity.", Operations: []string{"inspect", "create", "update"}, SchemaRef: "plate@1/animal_cage", Supports: []string{"design", "reading", "run"}},
		{ID: "design.randomization_blinding", Component: "SC-10", Version: 1, Description: "Stratified permuted-block randomization across independent biological units with redacted blind code export and audited unblinding.", Operations: []string{"inspect", "create", "update"}, SchemaRef: "data_table@1/randomization_blinding", Supports: []string{"design", "reading", "run"}},
		{ID: "reagent.centrifuge_calc", Component: "SC-15", Version: 1, Description: "Bidirectional RPM <-> RCF (xg) centrifuge converter using rotor radius (mm) with max-speed safety alerts.", Operations: []string{"inspect", "create", "update"}, SchemaRef: "calculator@1/centrifuge", Supports: []string{"design", "reading", "run"}},
		{ID: "reagent.molarity_calc", Component: "SC-16", Version: 1, Description: "Stoichiometric molarity, mass-volume, mg/mL, and % w/v solution calculator.", Operations: []string{"inspect", "create", "update"}, SchemaRef: "calculator@1/molarity", Supports: []string{"design", "reading", "run"}},
		{ID: "reagent.budget_check", Component: "SC-17", Version: 1, Description: "Verify reagent and consumable demand against pantry:// inventory stock and flag critical shortages.", Operations: []string{"inspect", "create", "update"}, SchemaRef: "data_table@1/reagent_budget", Supports: []string{"design", "reading", "run"}},
		{ID: "structure.multilayer_stack", Component: "SC-29", Version: 1, Description: "Model multilayer coating/tissue/gradient cross-sections with functional-thickness constraint checking.", Operations: []string{"inspect", "create", "update"}, SchemaRef: "data_table@1/multilayer_stack", Supports: []string{"design", "reading", "run"}},
		{ID: "imaging.quantitative_canvas", Component: "SC-31", Version: 1, Description: "Calibrated 1:1 physical 2D canvas (mm/um) blocking uncalibrated physical measurements and boundary overflows.", Operations: []string{"inspect", "create", "update"}, SchemaRef: "attachment@1/quantitative_canvas", Supports: []string{"design", "reading", "run"}},
		{ID: "diagram.conceptual_schematic", Component: "SC-33", Version: 1, Description: "Non-quantitative vector conceptual schematic figure clearly badged as non-fact-source illustration.", Operations: []string{"inspect", "create"}, SchemaRef: "figure@1/conceptual_schematic", Supports: []string{"design", "reading"}},
	}
}

// Wave6CapabilityRegistrationsYAML formats Wave6CapabilityRegistrations as YAML blocks.
func Wave6CapabilityRegistrationsYAML() string {
	var b strings.Builder
	for i, r := range Wave6CapabilityRegistrations() {
		if i > 0 {
			b.WriteString("\n---\n")
		}
		fmt.Fprintf(&b, "id: %s\ncomponent: %s\nversion: %d\ndescription: %s\nschema_ref: %s\n", r.ID, r.Component, r.Version, r.Description, r.SchemaRef)
	}
	return b.String()
}
