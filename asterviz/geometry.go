package asterviz

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/scimath"
)

// GeometryShape defines a declarative 2D visual primitive in normalized [0..1, 0..1]
// (schematic) or physical (quantitative) local coordinates. Zero executable scripts;
// strictly whitelisted geometry kinds.
type GeometryShape struct {
	ID           string            `json:"id,omitempty" yaml:"id,omitempty"`
	Kind         string            `json:"kind" yaml:"kind"` // rect|circle|ellipse|polygon|line|arrow|polyline|text|scale_bar|leader
	X            float64           `json:"x,omitempty" yaml:"x,omitempty"`
	Y            float64           `json:"y,omitempty" yaml:"y,omitempty"`
	W            float64           `json:"w,omitempty" yaml:"w,omitempty"`
	H            float64           `json:"h,omitempty" yaml:"h,omitempty"`
	X2           float64           `json:"x2,omitempty" yaml:"x2,omitempty"`
	Y2           float64           `json:"y2,omitempty" yaml:"y2,omitempty"`
	R            float64           `json:"r,omitempty" yaml:"r,omitempty"`
	ScaleLength  float64           `json:"scale_length,omitempty" yaml:"scale_length,omitempty"`
	Points       [][2]float64      `json:"points,omitempty" yaml:"points,omitempty"`
	Label        string            `json:"label,omitempty" yaml:"label,omitempty"`
	Tone         int               `json:"tone,omitempty" yaml:"tone,omitempty"`
	FillAlpha    float64           `json:"fill_alpha,omitempty" yaml:"fill_alpha,omitempty"`
	StrokeWidth  float64           `json:"stroke_width,omitempty" yaml:"stroke_width,omitempty"`
	Dashed       bool              `json:"dashed,omitempty" yaml:"dashed,omitempty"`
	AnchorID     string            `json:"anchor_id,omitempty" yaml:"anchor_id,omitempty"`
	TargetAnchor string            `json:"target_anchor,omitempty" yaml:"target_anchor,omitempty"` // center|top|bottom|left|right
	Bindings     map[string]string `json:"bindings,omitempty" yaml:"bindings,omitempty"`
}

// GeometryCanvasData holds resolved intrinsic geometry, physical scale metadata,
// and named semantic anchors.
type GeometryCanvasData struct {
	Title          string
	Caption        string
	AspectRatio    float64
	MaxWidth       float32
	ScaleMode      string // "schematic" (default) | "quantitative"
	PhysicalWidth  float64
	PhysicalHeight float64
	PhysicalUnit   string
	Shapes         []GeometryShape
	Anchors        map[string][2]float64 // anchorKey "<id>.<side>" -> local [x,y]
}

// GeometryViewport projects local geometry coordinates (schematic [0..1] or
// quantitative physical units) onto pixel space deterministically.
type GeometryViewport struct {
	ScaleMode string
	CanvasW   float64
	CanvasH   float64
	OffsetX   float64
	OffsetY   float64
	ScaleX    float64
	ScaleY    float64
	PxPerUnit float64
}

// Viewport computes the pixel projection for a target canvasW x canvasH area.
func (d GeometryCanvasData) Viewport(canvasW, canvasH float64) GeometryViewport {
	if strings.EqualFold(strings.TrimSpace(d.ScaleMode), "quantitative") && d.PhysicalWidth > 0 && d.PhysicalHeight > 0 {
		pxPerUnit := math.Min(canvasW/d.PhysicalWidth, canvasH/d.PhysicalHeight)
		if pxPerUnit < 0 || math.IsNaN(pxPerUnit) || math.IsInf(pxPerUnit, 0) {
			pxPerUnit = 0
		}
		return GeometryViewport{
			ScaleMode: "quantitative",
			CanvasW:   canvasW,
			CanvasH:   canvasH,
			OffsetX:   (canvasW - d.PhysicalWidth*pxPerUnit) * 0.5,
			OffsetY:   (canvasH - d.PhysicalHeight*pxPerUnit) * 0.5,
			ScaleX:    pxPerUnit,
			ScaleY:    pxPerUnit,
			PxPerUnit: pxPerUnit,
		}
	}
	return GeometryViewport{
		ScaleMode: "schematic",
		CanvasW:   canvasW,
		CanvasH:   canvasH,
		OffsetX:   0,
		OffsetY:   0,
		ScaleX:    canvasW,
		ScaleY:    canvasH,
		PxPerUnit: math.Min(canvasW, canvasH),
	}
}

// ToPixel maps a local (x, y) coordinate into pixel space.
func (v GeometryViewport) ToPixel(x, y float64) (float64, float64) {
	return v.OffsetX + x*v.ScaleX, v.OffsetY + y*v.ScaleY
}

// WidthPx maps a local width into pixel width.
func (v GeometryViewport) WidthPx(w float64) float64 {
	return w * v.ScaleX
}

// HeightPx maps a local height into pixel height.
func (v GeometryViewport) HeightPx(h float64) float64 {
	return h * v.ScaleY
}

// RadiusPx maps a local radius into isotropic pixel radius.
func (v GeometryViewport) RadiusPx(r float64) float64 {
	if v.ScaleMode == "quantitative" {
		return r * v.PxPerUnit
	}
	return r * math.Min(v.CanvasW, v.CanvasH)
}

// ShapeAnchorPixel computes pixel-exact anchor coordinates using the same
// RadiusPx / ToPixel / WidthPx / HeightPx math so anchors never drift on
// non-square canvases.
func (v GeometryViewport) ShapeAnchorPixel(sh GeometryShape, side string) (float64, float64, bool) {
	s := strings.ToLower(strings.TrimSpace(side))
	if s == "" {
		s = "center"
	}
	switch sh.Kind {
	case "circle":
		cx, cy := v.ToPixel(sh.X, sh.Y)
		rp := v.RadiusPx(sh.R)
		switch s {
		case "center":
			return cx, cy, true
		case "top":
			return cx, cy - rp, true
		case "bottom":
			return cx, cy + rp, true
		case "left":
			return cx - rp, cy, true
		case "right":
			return cx + rp, cy, true
		}
	case "rect", "ellipse":
		x0, y0 := v.ToPixel(sh.X, sh.Y)
		wp, hp := v.WidthPx(sh.W), v.HeightPx(sh.H)
		cx, cy := x0+wp*0.5, y0+hp*0.5
		switch s {
		case "center":
			return cx, cy, true
		case "top":
			return cx, y0, true
		case "bottom":
			return cx, y0 + hp, true
		case "left":
			return x0, cy, true
		case "right":
			return x0 + wp, cy, true
		}
	case "polygon":
		if len(sh.Points) == 0 {
			return 0, 0, false
		}
		minX, maxX := sh.Points[0][0], sh.Points[0][0]
		minY, maxY := sh.Points[0][1], sh.Points[0][1]
		for _, pt := range sh.Points {
			if pt[0] < minX {
				minX = pt[0]
			}
			if pt[0] > maxX {
				maxX = pt[0]
			}
			if pt[1] < minY {
				minY = pt[1]
			}
			if pt[1] > maxY {
				maxY = pt[1]
			}
		}
		x0, y0 := v.ToPixel(minX, minY)
		x1, y1 := v.ToPixel(maxX, maxY)
		cx, cy := (x0+x1)*0.5, (y0+y1)*0.5
		switch s {
		case "center":
			return cx, cy, true
		case "top":
			return cx, y0, true
		case "bottom":
			return cx, y1, true
		case "left":
			return x0, cy, true
		case "right":
			return x1, cy, true
		}
	}
	return 0, 0, false
}

var allowedGeometryKinds = map[string]bool{
	"rect": true, "circle": true, "ellipse": true, "polygon": true,
	"line": true, "arrow": true, "polyline": true, "text": true,
	"scale_bar": true, "leader": true,
}

// ResolveGeometryCanvas builds GeometryCanvasData strictly from DataRef or Props["shapes"],
// evaluates live reactive shape bindings against sc, interpolates label placeholders,
// and precomputes semantic anchors for every named shape.
func ResolveGeometryCanvas(sc *InteractiveScene, comp ComponentDecl) (GeometryCanvasData, error) {
	scaleMode := strings.ToLower(strings.TrimSpace(comp.ScaleMode))
	if scaleMode == "" && comp.Props != nil {
		if sm, ok := comp.Props["scale_mode"].(string); ok {
			scaleMode = strings.ToLower(strings.TrimSpace(sm))
		}
	}
	if scaleMode == "" {
		scaleMode = "schematic"
	}

	var physW, physH float64
	var physUnit string
	if comp.Props != nil {
		physW, _ = parseAnyFloat(comp.Props["physical_width"])
		physH, _ = parseAnyFloat(comp.Props["physical_height"])
		if pu, ok := comp.Props["physical_unit"].(string); ok {
			physUnit = strings.TrimSpace(pu)
		}
	}
	if scaleMode == "quantitative" && (physW <= 0 || physH <= 0) {
		return GeometryCanvasData{}, errors.New("quantitative geometry canvas requires positive physical_width and physical_height")
	}

	var rawList []any
	if sc != nil && comp.DataRef != "" {
		if raw, ok := resolveSceneValue(sc, comp.DataRef); ok {
			if s, sok := raw.([]any); sok {
				rawList = s
			}
		}
	}
	if len(rawList) == 0 && comp.Props != nil {
		if s, sok := comp.Props["shapes"].([]any); sok {
			rawList = s
		}
	}
	if len(rawList) == 0 {
		return GeometryCanvasData{}, errors.New("geometry canvas requires explicit shapes in data_ref or props.shapes")
	}

	vars := buildGeometrySceneVars(sc, physUnit)
	shapes := make([]GeometryShape, 0, len(rawList))
	anchors := make(map[string][2]float64, len(rawList)*5)

	for _, item := range rawList {
		m, mok := item.(map[string]any)
		if !mok {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(fmt.Sprint(m["kind"])))
		if !allowedGeometryKinds[kind] {
			return GeometryCanvasData{}, fmt.Errorf("unsupported geometry kind %q", kind)
		}
		sh := GeometryShape{
			Kind:   kind,
			Dashed: false,
		}
		if id, ok := m["id"].(string); ok {
			sh.ID = strings.TrimSpace(id)
		}
		if lbl, ok := m["label"].(string); ok {
			sh.Label = lbl
		}
		if aid, ok := m["anchor_id"].(string); ok {
			sh.AnchorID = strings.TrimSpace(aid)
		}
		if ta, ok := m["target_anchor"].(string); ok {
			sh.TargetAnchor = strings.ToLower(strings.TrimSpace(ta))
		}
		if d, ok := m["dashed"].(bool); ok {
			sh.Dashed = d
		}
		sh.X, _ = parseAnyFloat(m["x"])
		sh.Y, _ = parseAnyFloat(m["y"])
		sh.W, _ = parseAnyFloat(m["w"])
		sh.H, _ = parseAnyFloat(m["h"])
		sh.X2, _ = parseAnyFloat(m["x2"])
		sh.Y2, _ = parseAnyFloat(m["y2"])
		sh.R, _ = parseAnyFloat(m["r"])
		sh.ScaleLength, _ = parseAnyFloat(m["scale_length"])
		if t, ok := parseAnyFloat(m["tone"]); ok {
			sh.Tone = int(t)
		}
		if fa, ok := parseAnyFloat(m["fill_alpha"]); ok {
			sh.FillAlpha = fa
		} else {
			sh.FillAlpha = 0.22
		}
		if sw, ok := parseAnyFloat(m["stroke_width"]); ok {
			sh.StrokeWidth = sw
		} else {
			sh.StrokeWidth = 1.5
		}
		if ptsRaw, ok := m["points"].([]any); ok {
			for _, pr := range ptsRaw {
				if pair, pok := pr.([]any); pok && len(pair) >= 2 {
					px, ok1 := parseAnyFloat(pair[0])
					py, ok2 := parseAnyFloat(pair[1])
					if ok1 && ok2 {
						sh.Points = append(sh.Points, [2]float64{px, py})
					}
				}
			}
		}
		if bm, ok := m["bindings"].(map[string]any); ok && len(bm) > 0 {
			sh.Bindings = make(map[string]string, len(bm))
			for k, v := range bm {
				sh.Bindings[strings.TrimSpace(k)] = strings.TrimSpace(fmt.Sprint(v))
			}
		} else if bm, ok := m["bindings"].(map[string]string); ok && len(bm) > 0 {
			sh.Bindings = make(map[string]string, len(bm))
			for k, v := range bm {
				sh.Bindings[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}

		applyGeometryBindings(sc, &sh, vars, physUnit)
		if sh.Label != "" && sc != nil {
			sh.Label = interpolateGeometryLabel(sc, sh.Label)
		}

		if sh.ID != "" {
			registerShapeAnchors(anchors, sh)
		}
		shapes = append(shapes, sh)
	}

	aspect := 1.6
	if comp.Props != nil {
		if a, ok := parseAnyFloat(comp.Props["aspect_ratio"]); ok && a > 0.2 {
			aspect = a
		}
	}
	if scaleMode == "quantitative" && physW > 0 && physH > 0 && (comp.Props == nil || comp.Props["aspect_ratio"] == nil) {
		aspect = physW / physH
	}
	maxW := comp.MaxWidth
	if maxW <= 0 {
		maxW = 420
	}

	return GeometryCanvasData{
		Title:          comp.Label,
		Caption:        comp.Caption,
		AspectRatio:    aspect,
		MaxWidth:       maxW,
		ScaleMode:      scaleMode,
		PhysicalWidth:  physW,
		PhysicalHeight: physH,
		PhysicalUnit:   physUnit,
		Shapes:         shapes,
		Anchors:        anchors,
	}, nil
}

var geomPlaceholderRe = regexp.MustCompile(`\{\{\s*([^}]+?)\s*\}\}`)
var geomLengthLiteralRe = regexp.MustCompile(`^\s*([+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?)\s*([a-zA-Zμµ]+)\s*$`)

var lengthScaleMeters = map[string]float64{
	"nm": 1e-9,
	"um": 1e-6,
	"mm": 1e-3,
	"cm": 1e-2,
	"m":  1,
}

func convertGeometryUnit(val float64, fromUnit, toUnit string) (float64, bool) {
	fu := scimath.NormalizeUnit(fromUnit)
	tu := scimath.NormalizeUnit(toUnit)
	if fu == "" || tu == "" || strings.EqualFold(fu, tu) {
		return val, true
	}
	if s1, ok1 := lengthScaleMeters[strings.ToLower(fu)]; ok1 {
		if s2, ok2 := lengthScaleMeters[strings.ToLower(tu)]; ok2 {
			return val * s1 / s2, true
		}
		return 0, false
	}
	if out, ok, same := scimath.Convert(val, fu, tu); ok && same {
		return out, true
	}
	return 0, false
}

func scimathBaseUnit(d scimath.Dim) string {
	switch d {
	case scimath.Dim{Volume: 1}:
		return "uL"
	case scimath.Dim{Mass: 1}:
		return "ug"
	case scimath.Dim{Time: 1}:
		return "s"
	case scimath.Dim{Mass: 1, Volume: -1}:
		return "ug/uL"
	case scimath.Dim{Volume: -1, Amount: 1}:
		return "nM"
	default:
		return ""
	}
}

func buildGeometrySceneVars(sc *InteractiveScene, targetUnit string) map[string]scimath.Quantity {
	vars := map[string]scimath.Quantity{}
	if sc == nil {
		return vars
	}
	addVar := func(id string, val float64, unit string) {
		if q, err := scimath.NewQuantity(val, unit); err == nil {
			vars[id] = q
			return
		}
		if targetUnit != "" {
			if conv, ok := convertGeometryUnit(val, unit, targetUnit); ok {
				vars[id], _ = scimath.NewQuantity(conv, "")
				return
			}
		}
		vars[id], _ = scimath.NewQuantity(val, "")
	}
	for _, in := range sc.Inputs {
		addVar(in.ID, in.Value, in.Unit)
	}
	for _, st := range sc.State {
		if v, ok := parseAnyFloat(st.Value); ok {
			addVar(st.ID, v, st.Unit)
		}
	}
	for _, d := range sc.Derived {
		addVar(d.ID, d.Value, d.Unit)
	}
	return vars
}

func resolveGeometryNumericBinding(sc *InteractiveScene, expr string, vars map[string]scimath.Quantity, physUnit string) (float64, bool) {
	e := strings.TrimSpace(expr)
	if e == "" {
		return 0, false
	}
	if sc != nil {
		switch {
		case strings.HasPrefix(e, "$state."):
			id := strings.TrimPrefix(e, "$state.")
			if st, ok := sc.State[id]; ok {
				if v, fok := parseAnyFloat(st.Value); fok {
					if physUnit != "" && st.Unit != "" {
						if conv, ok := convertGeometryUnit(v, st.Unit, physUnit); ok {
							return conv, true
						}
					}
					return v, true
				}
			}
		case strings.HasPrefix(e, "$inputs."):
			id := strings.TrimPrefix(e, "$inputs.")
			if in, ok := sc.Inputs[id]; ok {
				if physUnit != "" && in.Unit != "" {
					if conv, ok := convertGeometryUnit(in.Value, in.Unit, physUnit); ok {
						return conv, true
					}
				}
				return in.Value, true
			}
		case strings.HasPrefix(e, "$derived."):
			id := strings.TrimPrefix(e, "$derived.")
			for _, d := range sc.Derived {
				if d.ID == id {
					if physUnit != "" && d.Unit != "" {
						if conv, ok := convertGeometryUnit(d.Value, d.Unit, physUnit); ok {
							return conv, true
						}
					}
					return d.Value, true
				}
			}
		case strings.HasPrefix(e, "$data."):
			if v, ok := resolveSceneValue(sc, e); ok {
				if f, fok := parseAnyFloat(v); fok {
					return f, true
				}
			}
		default:
			if st, ok := sc.State[e]; ok {
				if v, fok := parseAnyFloat(st.Value); fok {
					if physUnit != "" && st.Unit != "" {
						if conv, ok := convertGeometryUnit(v, st.Unit, physUnit); ok {
							return conv, true
						}
					}
					return v, true
				}
			}
			if in, ok := sc.Inputs[e]; ok {
				if physUnit != "" && in.Unit != "" {
					if conv, ok := convertGeometryUnit(in.Value, in.Unit, physUnit); ok {
						return conv, true
					}
				}
				return in.Value, true
			}
			for _, d := range sc.Derived {
				if d.ID == e {
					if physUnit != "" && d.Unit != "" {
						if conv, ok := convertGeometryUnit(d.Value, d.Unit, physUnit); ok {
							return conv, true
						}
					}
					return d.Value, true
				}
			}
		}
	}

	if f, ok := parseAnyFloat(e); ok {
		return f, true
	}
	if m := geomLengthLiteralRe.FindStringSubmatch(e); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			if physUnit != "" {
				if conv, ok := convertGeometryUnit(v, m[2], physUnit); ok {
					return conv, true
				}
			}
			if _, ok := lengthScaleMeters[strings.ToLower(scimath.NormalizeUnit(m[2]))]; ok {
				return v, true
			}
		}
	}

	if q, err := scimath.EvalQuantity(e, vars); err == nil {
		if physUnit != "" && !q.Dim.IsZero() {
			if baseUnit := scimathBaseUnit(q.Dim); baseUnit != "" {
				if conv, ok, same := scimath.Convert(q.Base, baseUnit, physUnit); ok && same {
					return conv, true
				}
			}
			if formatted, ferr := q.Format(physUnit); ferr == nil {
				if fields := strings.Fields(formatted); len(fields) > 0 {
					if f, err := strconv.ParseFloat(fields[0], 64); err == nil {
						return f, true
					}
				}
			}
		}
		return q.Base, true
	}
	return 0, false
}

func applyGeometryBindings(sc *InteractiveScene, sh *GeometryShape, vars map[string]scimath.Quantity, physUnit string) {
	if len(sh.Bindings) == 0 {
		return
	}
	for field, expr := range sh.Bindings {
		k := strings.ToLower(strings.TrimSpace(field))
		if k == "label" {
			if sc != nil {
				if v, ok := resolveSceneValue(sc, expr); ok {
					sh.Label = formatSceneBindingText(v)
					continue
				}
			}
			sh.Label = expr
			continue
		}
		val, ok := resolveGeometryNumericBinding(sc, expr, vars, physUnit)
		if !ok {
			continue
		}
		switch k {
		case "x":
			sh.X = val
		case "y":
			sh.Y = val
		case "w":
			sh.W = val
		case "h", "dy", "thickness":
			sh.H = val
		case "x2":
			sh.X2 = val
		case "y2":
			sh.Y2 = val
		case "r":
			sh.R = val
		case "scale_length":
			sh.ScaleLength = val
		case "fill_alpha":
			sh.FillAlpha = val
		}
	}
}

func formatSceneBindingText(v any) string {
	switch x := v.(type) {
	case float64:
		return scimath.FormatNumber(x)
	case float32:
		return scimath.FormatNumber(float64(x))
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	default:
		return fmt.Sprint(v)
	}
}

func interpolateGeometryLabel(sc *InteractiveScene, label string) string {
	if sc == nil || !strings.Contains(label, "{{") {
		return label
	}
	return geomPlaceholderRe.ReplaceAllStringFunc(label, func(match string) string {
		sub := geomPlaceholderRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		key := strings.TrimSpace(sub[1])
		key = strings.TrimPrefix(key, "$derived.")
		key = strings.TrimPrefix(key, "$state.")
		key = strings.TrimPrefix(key, "$inputs.")
		for _, d := range sc.Derived {
			if d.ID == key {
				if d.Formatted != "" {
					return d.Formatted
				}
				if d.Unit != "" {
					return scimath.FormatNumber(d.Value) + " " + d.Unit
				}
				return scimath.FormatNumber(d.Value)
			}
		}
		if st, ok := sc.State[key]; ok {
			if v, fok := parseAnyFloat(st.Value); fok {
				if st.Unit != "" {
					return scimath.FormatNumber(v) + " " + st.Unit
				}
				return scimath.FormatNumber(v)
			}
			return fmt.Sprint(st.Value)
		}
		if in, ok := sc.Inputs[key]; ok {
			if in.Unit != "" {
				return scimath.FormatNumber(in.Value) + " " + in.Unit
			}
			return scimath.FormatNumber(in.Value)
		}
		return match
	})
}

func registerShapeAnchors(anchors map[string][2]float64, sh GeometryShape) {
	switch sh.Kind {
	case "circle":
		anchors[sh.ID+".center"] = [2]float64{sh.X, sh.Y}
		anchors[sh.ID+".top"] = [2]float64{sh.X, sh.Y - sh.R}
		anchors[sh.ID+".bottom"] = [2]float64{sh.X, sh.Y + sh.R}
		anchors[sh.ID+".left"] = [2]float64{sh.X - sh.R, sh.Y}
		anchors[sh.ID+".right"] = [2]float64{sh.X + sh.R, sh.Y}
	case "rect", "ellipse":
		cx, cy := sh.X+sh.W*0.5, sh.Y+sh.H*0.5
		anchors[sh.ID+".center"] = [2]float64{cx, cy}
		anchors[sh.ID+".top"] = [2]float64{cx, sh.Y}
		anchors[sh.ID+".bottom"] = [2]float64{cx, sh.Y + sh.H}
		anchors[sh.ID+".left"] = [2]float64{sh.X, cy}
		anchors[sh.ID+".right"] = [2]float64{sh.X + sh.W, cy}
	case "polygon":
		if len(sh.Points) > 0 {
			minX, maxX := sh.Points[0][0], sh.Points[0][0]
			minY, maxY := sh.Points[0][1], sh.Points[0][1]
			for _, pt := range sh.Points {
				if pt[0] < minX {
					minX = pt[0]
				}
				if pt[0] > maxX {
					maxX = pt[0]
				}
				if pt[1] < minY {
					minY = pt[1]
				}
				if pt[1] > maxY {
					maxY = pt[1]
				}
			}
			cx, cy := (minX+maxX)*0.5, (minY+maxY)*0.5
			anchors[sh.ID+".center"] = [2]float64{cx, cy}
			anchors[sh.ID+".top"] = [2]float64{cx, minY}
			anchors[sh.ID+".bottom"] = [2]float64{cx, maxY}
			anchors[sh.ID+".left"] = [2]float64{minX, cy}
			anchors[sh.ID+".right"] = [2]float64{maxX, cy}
		}
	}
}
