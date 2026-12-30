package asterdoc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// CryoSlot represents one physical vial slot inside an SC-02 cryo storage box (9x9 = 81).
type CryoSlot struct {
	Slot           string `json:"slot"` // e.g. "A1".."I9"
	SampleID       string `json:"sampleID"`
	ParentSampleID string `json:"parentSampleID,omitempty"`
	CellLine       string `json:"cellLine,omitempty"`
	Passage        string `json:"passage,omitempty"`
	FreezeMedium   string `json:"freezeMedium,omitempty"`
	StoredDate     string `json:"storedDate,omitempty"`
	Occupied       bool   `json:"occupied"`
}

// CryoBoxModel is the SC-02 cryo box persisted in plate@1 (`topology: "cohort"`, `format: 81, rows: 9, columns: 9`).
type CryoBoxModel struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	BoxID string     `json:"boxID,omitempty"`
	Rows  int        `json:"rows"`
	Cols  int        `json:"cols"`
	Slots []CryoSlot `json:"slots,omitempty"`
}

// IsCryoBoxPlate reports whether a plate@1 encodes an SC-02 cryo box.
func IsCryoBoxPlate(p *Plate) bool {
	if p == nil || p.Layers == nil {
		return false
	}
	for _, v := range p.Layers["container_subtype"] {
		if v == "cryo_box" {
			return true
		}
	}
	return p.Layers["cryo_box_meta"] != nil
}

// BlankCryoBoxModel creates a clean empty 9x9 cryo box without fabricated vials.
func BlankCryoBoxModel() CryoBoxModel {
	return CryoBoxModel{ID: "plate-cryo", Title: "冻存盒与样本架 (9×9 · 81 孔)", BoxID: "CRYO-BOX-01", Rows: 9, Cols: 9}
}

// BuildPlateFromCryoBox converts CryoBoxModel into a spec-valid plate@1 map.
func BuildPlateFromCryoBox(id string, m CryoBoxModel) *Plate {
	rows, cols := m.Rows, m.Cols
	if rows <= 0 {
		rows = 9
	}
	if cols <= 0 {
		cols = 9
	}
	p := &Plate{
		Kind:     "plate",
		ID:       firstNonEmpty(id, m.ID, "plate-cryo"),
		Schema:   1,
		Title:    firstNonEmpty(m.Title, "冻存盒与样本架 (9×9)"),
		Format:   rows * cols,
		Topology: "cohort",
		Rows:     rows,
		Columns:  cols,
		Groups:   map[string][]string{},
		Samples:  map[string]string{},
		Roles:    map[string]string{},
		Layers: map[string]map[string]string{
			"container_subtype": {"A1": "cryo_box"},
			"cryo_box_meta":     {"A1": firstNonEmpty(m.BoxID, "CRYO-BOX-01")},
			"cell_line":         {},
			"passage":           {},
			"parent_sample":     {},
			"freeze_medium":     {},
		},
	}
	for _, sl := range m.Slots {
		if !sl.Occupied || sl.Slot == "" {
			continue
		}
		grp := firstNonEmpty(sl.CellLine, "cryo_stock")
		p.Groups[grp] = append(p.Groups[grp], sl.Slot)
		if sl.SampleID != "" {
			p.Samples[sl.Slot] = sl.SampleID
		}
		p.Roles[sl.Slot] = "sample"
		p.Layers["cell_line"][sl.Slot] = sl.CellLine
		p.Layers["passage"][sl.Slot] = sl.Passage
		p.Layers["parent_sample"][sl.Slot] = sl.ParentSampleID
		p.Layers["freeze_medium"][sl.Slot] = sl.FreezeMedium
	}
	return p
}

// ParseCryoBoxFromPlate parses an SC-02 plate@1 back into CryoBoxModel.
func ParseCryoBoxFromPlate(p *Plate) (CryoBoxModel, bool) {
	if !IsCryoBoxPlate(p) {
		return CryoBoxModel{}, false
	}
	rows, cols := p.Rows, p.Columns
	if rows <= 0 {
		rows = 9
	}
	if cols <= 0 {
		cols = 9
	}
	out := CryoBoxModel{
		ID:    p.ID,
		Title: firstNonEmpty(p.Title, "冻存盒与样本架"),
		BoxID: firstNonEmpty(p.Layers["cryo_box_meta"]["A1"], "CRYO-BOX-01"),
		Rows:  rows,
		Cols:  cols,
	}
	seen := map[string]bool{}
	for _, slots := range p.Groups {
		for _, sl := range slots {
			if seen[sl] {
				continue
			}
			seen[sl] = true
			out.Slots = append(out.Slots, CryoSlot{
				Slot:           sl,
				SampleID:       p.Samples[sl],
				ParentSampleID: p.Layers["parent_sample"][sl],
				CellLine:       p.Layers["cell_line"][sl],
				Passage:        p.Layers["passage"][sl],
				FreezeMedium:   p.Layers["freeze_medium"][sl],
				Occupied:       true,
			})
		}
	}
	sort.Slice(out.Slots, func(i, j int) bool { return out.Slots[i].Slot < out.Slots[j].Slot })
	return out, true
}

// CultureVesselSlot represents one dish or Transwell insert inside SC-03.
type CultureVesselSlot struct {
	Slot          string  `json:"slot"` // e.g. "A1".."B3"
	Group         string  `json:"group,omitempty"`
	SampleID      string  `json:"sampleID,omitempty"`
	VesselKind    string  `json:"vesselKind"` // "dish_100mm" | "dish_60mm" | "well_6plate" | "transwell_12mm"
	GrowthAreaCM2 float64 `json:"growthAreaCM2"`
	InsertID      string  `json:"insertID,omitempty"`
	TEEROhmsCM2   float64 `json:"teerOhmsCM2,omitempty"`
}

// CultureDishModel is SC-03 persisted in plate@1 (`topology: "dish"`, `format: 6`).
type CultureDishModel struct {
	ID    string              `json:"id"`
	Title string              `json:"title"`
	Rows  int                 `json:"rows"`
	Cols  int                 `json:"cols"`
	Slots []CultureVesselSlot `json:"slots,omitempty"`
}

// IsCultureDishPlate reports whether a plate@1 encodes SC-03.
func IsCultureDishPlate(p *Plate) bool {
	if p == nil || p.Layers == nil {
		return false
	}
	for _, v := range p.Layers["container_subtype"] {
		if v == "culture_dish" {
			return true
		}
	}
	return false
}

// BlankCultureDishModel creates a clean empty 6-slot Transwell/dish container.
func BlankCultureDishModel() CultureDishModel {
	return CultureDishModel{ID: "plate-dish", Title: "培养皿与 Transwell 小室布局", Rows: 2, Cols: 3}
}

// TotalGrowthAreaCM2 sums the physical growth surface area across occupied vessels.
func (m CultureDishModel) TotalGrowthAreaCM2() float64 {
	sum := 0.0
	for _, sl := range m.Slots {
		sum += sl.GrowthAreaCM2
	}
	return sum
}

// BuildPlateFromCultureDish converts CultureDishModel to plate@1.
func BuildPlateFromCultureDish(id string, m CultureDishModel) *Plate {
	rows, cols := m.Rows, m.Cols
	if rows <= 0 {
		rows = 2
	}
	if cols <= 0 {
		cols = 3
	}
	p := &Plate{
		Kind:     "plate",
		ID:       firstNonEmpty(id, m.ID, "plate-dish"),
		Schema:   1,
		Title:    firstNonEmpty(m.Title, "培养皿与 Transwell 小室布局"),
		Format:   rows * cols,
		Topology: "dish",
		Rows:     rows,
		Columns:  cols,
		Groups:   map[string][]string{},
		Samples:  map[string]string{},
		Roles:    map[string]string{},
		Layers: map[string]map[string]string{
			"container_subtype": {"A1": "culture_dish"},
			"vessel_kind":       {},
			"area_cm2":          {},
			"insert_id":         {},
			"teer_ohms_cm2":     {},
		},
	}
	for _, sl := range m.Slots {
		grp := firstNonEmpty(sl.Group, "culture")
		p.Groups[grp] = append(p.Groups[grp], sl.Slot)
		if sl.SampleID != "" {
			p.Samples[sl.Slot] = sl.SampleID
		}
		p.Roles[sl.Slot] = "sample"
		p.Layers["vessel_kind"][sl.Slot] = sl.VesselKind
		p.Layers["area_cm2"][sl.Slot] = fmt.Sprintf("%.2f", sl.GrowthAreaCM2)
		if sl.InsertID != "" {
			p.Layers["insert_id"][sl.Slot] = sl.InsertID
		}
		if sl.TEEROhmsCM2 > 0 {
			p.Layers["teer_ohms_cm2"][sl.Slot] = fmt.Sprintf("%.1f", sl.TEEROhmsCM2)
		}
	}
	return p
}

// ParseCultureDishFromPlate parses SC-03 back from plate@1.
func ParseCultureDishFromPlate(p *Plate) (CultureDishModel, bool) {
	if !IsCultureDishPlate(p) {
		return CultureDishModel{}, false
	}
	out := CultureDishModel{ID: p.ID, Title: firstNonEmpty(p.Title, "培养皿与小室"), Rows: p.Rows, Cols: p.Columns}
	if out.Rows <= 0 {
		out.Rows = 2
	}
	if out.Cols <= 0 {
		out.Cols = 3
	}
	for grp, slots := range p.Groups {
		for _, sl := range slots {
			vKind := firstNonEmpty(p.Layers["vessel_kind"][sl], "transwell_12mm")
			area, _ := strconv.ParseFloat(p.Layers["area_cm2"][sl], 64)
			if area <= 0 {
				area = defaultVesselGrowthAreaCM2(vKind)
			}
			teer, _ := strconv.ParseFloat(p.Layers["teer_ohms_cm2"][sl], 64)
			out.Slots = append(out.Slots, CultureVesselSlot{
				Slot:          sl,
				Group:         grp,
				SampleID:      p.Samples[sl],
				VesselKind:    vKind,
				GrowthAreaCM2: area,
				InsertID:      p.Layers["insert_id"][sl],
				TEEROhmsCM2:   teer,
			})
		}
	}
	sort.Slice(out.Slots, func(i, j int) bool { return out.Slots[i].Slot < out.Slots[j].Slot })
	return out, true
}

// AnimalUnit represents one independent animal allocated to a cage slot (SC-06).
type AnimalUnit struct {
	Slot     string  `json:"slot"` // e.g. "A1"
	AnimalID string  `json:"animalID"`
	CageID   string  `json:"cageID"`
	Group    string  `json:"group"`
	Sex      string  `json:"sex,omitempty"`
	WeightG  float64 `json:"weightG,omitempty"`
}

// AnimalCageModel is SC-06 persisted in plate@1 (`topology: "cohort"`, `format: 12`).
type AnimalCageModel struct {
	ID         string       `json:"id"`
	Title      string       `json:"title"`
	MaxPerCage int          `json:"maxPerCage"`
	Rows       int          `json:"rows"`
	Cols       int          `json:"cols"`
	Animals    []AnimalUnit `json:"animals,omitempty"`
}

// IsAnimalCagePlate reports whether a plate@1 encodes SC-06.
func IsAnimalCagePlate(p *Plate) bool {
	if p == nil || p.Layers == nil {
		return false
	}
	for _, v := range p.Layers["container_subtype"] {
		if v == "animal_cage" {
			return true
		}
	}
	return false
}

// BlankAnimalCageModel builds an empty SC-06 animal cage allocator (capacity default 5/cage).
func BlankAnimalCageModel() AnimalCageModel {
	return AnimalCageModel{ID: "plate-cages", Title: "动物笼位与个体采样分配", MaxPerCage: 5, Rows: 3, Cols: 4}
}

func defaultVesselGrowthAreaCM2(kind string) float64 {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "transwell_12mm", "transwell_12":
		return 1.12
	case "transwell_24well":
		return 0.33
	case "transwell_6well":
		return 4.67
	case "35mm", "dish_35mm":
		return 9.0
	case "60mm", "dish_60mm":
		return 21.5
	case "100mm", "dish_100mm":
		return 55.0
	case "150mm", "dish_150mm":
		return 152.0
	case "6well":
		return 9.6
	case "12well":
		return 3.8
	case "24well":
		return 1.9
	case "48well":
		return 0.95
	case "96well":
		return 0.32
	default:
		return 0
	}
}

// EvaluateAnimalCage checks cage capacity overflow, duplicate AnimalIDs, mixed sex, and negative weight.
func EvaluateAnimalCage(m AnimalCageModel) (distinctAnimals int, issues []string) {
	seenID := map[string]bool{}
	cageCount := map[string]int{}
	cageSex := map[string]map[string]bool{}
	maxPer := m.MaxPerCage
	if maxPer <= 0 {
		maxPer = 5
	}
	for _, a := range m.Animals {
		aid := strings.TrimSpace(a.AnimalID)
		if aid == "" {
			issues = append(issues, fmt.Sprintf("槽位 %s 缺少独立动物编号", a.Slot))
			continue
		}
		if seenID[aid] {
			issues = append(issues, fmt.Sprintf("动物编号重复：%q", aid))
		} else {
			seenID[aid] = true
			distinctAnimals++
		}
		if a.WeightG < 0 {
			issues = append(issues, fmt.Sprintf("动物 %s 体重不能为负数（%.1f g）", aid, a.WeightG))
		}
		cid := firstNonEmpty(a.CageID, "Cage-1")
		cageCount[cid]++
		if sx := strings.ToUpper(strings.TrimSpace(a.Sex)); sx == "M" || sx == "F" {
			if cageSex[cid] == nil {
				cageSex[cid] = map[string]bool{}
			}
			cageSex[cid][sx] = true
		}
	}
	for cid, cnt := range cageCount {
		if cnt > maxPer {
			issues = append(issues, fmt.Sprintf("笼位 %s 饲养 %d 只，超过伦理上限 %d 只/笼", cid, cnt, maxPer))
		}
		if cageSex[cid]["M"] && cageSex[cid]["F"] {
			issues = append(issues, fmt.Sprintf("笼位 %s 存在雌雄混养，非繁育笼请核实分笼", cid))
		}
	}
	return distinctAnimals, issues
}

// BuildPlateFromAnimalCage converts AnimalCageModel to plate@1.
func BuildPlateFromAnimalCage(id string, m AnimalCageModel) *Plate {
	rows, cols := m.Rows, m.Cols
	if rows <= 0 {
		rows = 3
	}
	if cols <= 0 {
		cols = 4
	}
	maxPer := m.MaxPerCage
	if maxPer <= 0 {
		maxPer = 5
	}
	p := &Plate{
		Kind:     "plate",
		ID:       firstNonEmpty(id, m.ID, "plate-cages"),
		Schema:   1,
		Title:    firstNonEmpty(m.Title, "动物笼位与采样分配"),
		Format:   rows * cols,
		Topology: "cohort",
		Rows:     rows,
		Columns:  cols,
		Groups:   map[string][]string{},
		Samples:  map[string]string{},
		Roles:    map[string]string{},
		Layers: map[string]map[string]string{
			"container_subtype": {"A1": "animal_cage"},
			"cage_meta":         {"A1": strconv.Itoa(maxPer)},
			"cage_id":           {},
			"sex":               {},
			"weight_g":          {},
		},
	}
	for _, a := range m.Animals {
		grp := firstNonEmpty(a.Group, "cohort")
		p.Groups[grp] = append(p.Groups[grp], a.Slot)
		p.Samples[a.Slot] = a.AnimalID
		p.Roles[a.Slot] = "sample"
		p.Layers["cage_id"][a.Slot] = a.CageID
		p.Layers["sex"][a.Slot] = a.Sex
		if a.WeightG > 0 {
			p.Layers["weight_g"][a.Slot] = fmt.Sprintf("%.1f", a.WeightG)
		}
	}
	return p
}

// ParseAnimalCageFromPlate parses SC-06 back from plate@1.
func ParseAnimalCageFromPlate(p *Plate) (AnimalCageModel, bool) {
	if !IsAnimalCagePlate(p) {
		return AnimalCageModel{}, false
	}
	maxPer, _ := strconv.Atoi(p.Layers["cage_meta"]["A1"])
	if maxPer <= 0 {
		maxPer = 5
	}
	out := AnimalCageModel{ID: p.ID, Title: firstNonEmpty(p.Title, "动物笼位分配"), MaxPerCage: maxPer, Rows: p.Rows, Cols: p.Columns}
	if out.Rows <= 0 {
		out.Rows = 3
	}
	if out.Cols <= 0 {
		out.Cols = 4
	}
	for grp, slots := range p.Groups {
		for _, sl := range slots {
			w, _ := strconv.ParseFloat(p.Layers["weight_g"][sl], 64)
			out.Animals = append(out.Animals, AnimalUnit{
				Slot:     sl,
				AnimalID: p.Samples[sl],
				CageID:   firstNonEmpty(p.Layers["cage_id"][sl], "Cage-1"),
				Group:    grp,
				Sex:      p.Layers["sex"][sl],
				WeightG:  w,
			})
		}
	}
	sort.Slice(out.Animals, func(i, j int) bool { return out.Animals[i].Slot < out.Animals[j].Slot })
	return out, true
}
