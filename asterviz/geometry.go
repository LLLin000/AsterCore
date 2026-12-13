package asterviz

import (
	"errors"
	"fmt"
	"strings"
)

// GeometryShape defines a declarative 2D visual primitive in normalized [0..1, 0..1]
// local coordinates. Zero executable scripts; strictly whitelisted geometry kinds.
type GeometryShape struct {
	ID           string       `json:"id,omitempty" yaml:"id,omitempty"`
	Kind         string       `json:"kind" yaml:"kind"` // rect|circle|ellipse|polygon|line|arrow|polyline|text|scale_bar|leader
	X            float64      `json:"x,omitempty" yaml:"x,omitempty"`
	Y            float64      `json:"y,omitempty" yaml:"y,omitempty"`
	W            float64      `json:"w,omitempty" yaml:"w,omitempty"`
	H            float64      `json:"h,omitempty" yaml:"h,omitempty"`
	X2           float64      `json:"x2,omitempty" yaml:"x2,omitempty"`
	Y2           float64      `json:"y2,omitempty" yaml:"y2,omitempty"`
	R            float64      `json:"r,omitempty" yaml:"r,omitempty"`
	Points       [][2]float64 `json:"points,omitempty" yaml:"points,omitempty"`
	Label        string       `json:"label,omitempty" yaml:"label,omitempty"`
	Tone         int          `json:"tone,omitempty" yaml:"tone,omitempty"`
	FillAlpha    float64      `json:"fill_alpha,omitempty" yaml:"fill_alpha,omitempty"`
	StrokeWidth  float64      `json:"stroke_width,omitempty" yaml:"stroke_width,omitempty"`
	Dashed       bool         `json:"dashed,omitempty" yaml:"dashed,omitempty"`
	AnchorID     string       `json:"anchor_id,omitempty" yaml:"anchor_id,omitempty"`
	TargetAnchor string       `json:"target_anchor,omitempty" yaml:"target_anchor,omitempty"` // center|top|bottom|left|right
}

// GeometryCanvasData holds resolved intrinsic geometry and named semantic anchors.
type GeometryCanvasData struct {
	Title       string
	Caption     string
	AspectRatio float64
	MaxWidth    float32
	Shapes      []GeometryShape
	Anchors     map[string][2]float64 // anchorKey "<id>.<side>" -> normalized [x,y]
}

var allowedGeometryKinds = map[string]bool{
	"rect": true, "circle": true, "ellipse": true, "polygon": true,
	"line": true, "arrow": true, "polyline": true, "text": true,
	"scale_bar": true, "leader": true,
}

// ResolveGeometryCanvas builds GeometryCanvasData strictly from DataRef or Props["shapes"]
// and precomputes semantic anchors for every named shape.
func ResolveGeometryCanvas(sc *InteractiveScene, comp ComponentDecl) (GeometryCanvasData, error) {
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
	maxW := comp.MaxWidth
	if maxW <= 0 {
		maxW = 420
	}

	return GeometryCanvasData{
		Title:       comp.Label,
		Caption:     comp.Caption,
		AspectRatio: aspect,
		MaxWidth:    maxW,
		Shapes:      shapes,
		Anchors:     anchors,
	}, nil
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
