package scimath

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Dim is a dimensional exponent vector over Mass, Volume, Time, Amount.
type Dim struct {
	Mass   int `json:"mass"`
	Volume int `json:"volume"`
	Time   int `json:"time"`
	Amount int `json:"amount"`
}

func (d Dim) Equal(o Dim) bool { return d == o }
func (d Dim) Add(o Dim) Dim {
	return Dim{d.Mass + o.Mass, d.Volume + o.Volume, d.Time + o.Time, d.Amount + o.Amount}
}
func (d Dim) Sub(o Dim) Dim {
	return Dim{d.Mass - o.Mass, d.Volume - o.Volume, d.Time - o.Time, d.Amount - o.Amount}
}
func (d Dim) IsZero() bool { return d == Dim{} }
func (d Dim) String() string {
	if d.IsZero() {
		return "dimensionless"
	}
	var parts []string
	for _, p := range []struct {
		n string
		e int
	}{{"M", d.Mass}, {"V", d.Volume}, {"T", d.Time}, {"n", d.Amount}} {
		if p.e != 0 {
			parts = append(parts, fmt.Sprintf("%s^%d", p.n, p.e))
		}
	}
	return strings.Join(parts, "*")
}

// Quantity is a value in coherent canonical base units (ug, uL, s, fmol, ug/uL, nM, dimensionless) plus its dimension.
type Quantity struct {
	Base        float64 `json:"base"`
	Dim         Dim     `json:"dim"`
	DisplayUnit string  `json:"display_unit,omitempty"`
}

// Coherent with Volume base uL (1e-6 L) and MolarConc base nM (1e-9 mol/L): 1 nM * 1 uL = 1e-15 mol = 1 fmol.
var amountScales = map[string]float64{"fmol": 1, "pmol": 1e3, "nmol": 1e6, "umol": 1e9, "mmol": 1e12, "mol": 1e15}
var countUnits = map[string]bool{
	"well": true, "wells": true,
	"group": true, "groups": true,
	"cell": true, "cells": true,
	"cells/well": true, "cell/well": true,
	"cells/wells": true, "cell/wells": true,
}

func dimOfFamily(d Dimension) Dim {
	switch d {
	case DimVolume:
		return Dim{Volume: 1}
	case DimMass:
		return Dim{Mass: 1}
	case DimMassConc:
		return Dim{Mass: 1, Volume: -1}
	case DimMolarConc:
		return Dim{Volume: -1, Amount: 1}
	case DimTime:
		return Dim{Time: 1}
	}
	return Dim{}
}

// unitInfo returns canonical dim and scale-to-base for a unit string.
func unitInfo(unit string) (Dim, float64, error) {
	u := NormalizeUnit(unit)
	if u == "" || u == "1" {
		return Dim{}, 1, nil
	}
	if u == "%" {
		return Dim{}, 0.01, nil
	}
	if countUnits[strings.ToLower(u)] {
		return Dim{}, 1, nil
	}
	if s, ok := amountScales[u]; ok {
		return Dim{Amount: 1}, s, nil
	}
	if dim, scale, known := DimensionOf(u); known {
		if dim == DimMassConc {
			// DimensionOf uses ng/mL (1e-6 ug/uL); rescale to coherent ug/uL.
			scale *= 1e-6
		}
		if dim == DimCellConc {
			// DimensionOf uses cells/mL (1e-3 cells/uL); rescale to coherent cells/uL.
			return Dim{Volume: -1}, scale * 1e-3, nil
		}
		return dimOfFamily(dim), scale, nil
	}
	return Dim{}, 0, fmt.Errorf("unknown unit %q", unit)
}

func isKnownUnit(unit string) bool { _, _, err := unitInfo(unit); return err == nil }

// NewQuantity normalizes µ/μ via NormalizeUnit and errors on unknown units.
func NewQuantity(val float64, unit string) (Quantity, error) {
	u := NormalizeUnit(unit)
	dim, scale, err := unitInfo(u)
	if err != nil {
		return Quantity{}, err
	}
	return Quantity{Base: val * scale, Dim: dim, DisplayUnit: u}, nil
}

var quantityRe = regexp.MustCompile(`^\s*([+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?)\s*(.*?)\s*$`)

func ParseQuantity(s string) (Quantity, error) {
	m := quantityRe.FindStringSubmatch(s)
	if m == nil {
		return Quantity{}, fmt.Errorf("invalid quantity %q", s)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return Quantity{}, fmt.Errorf("invalid quantity %q: %v", s, err)
	}
	return NewQuantity(v, m[2])
}

// FormatQuantity checks dimensional compatibility and formats in targetUnit.
func FormatQuantity(q Quantity, targetUnit string) (string, error) {
	tu := NormalizeUnit(targetUnit)
	dim, scale, err := unitInfo(tu)
	if err != nil {
		return "", err
	}
	if !dim.Equal(q.Dim) {
		return "", fmt.Errorf("dimensional mismatch: quantity %s cannot be expressed in %q (%s)", q.Dim, targetUnit, dim)
	}
	if tu == "%" {
		return FormatNumber(q.Base*100) + " %", nil
	}
	v := FormatNumber(q.Base / scale)
	if tu == "" || tu == "1" {
		if q.DisplayUnit == "%" {
			// base is fraction; dimensionless "1" shows fraction
			return v, nil
		}
		return v, nil
	}
	return v + " " + tu, nil
}

func (q Quantity) Format(targetUnit string) (string, error) { return FormatQuantity(q, targetUnit) }
