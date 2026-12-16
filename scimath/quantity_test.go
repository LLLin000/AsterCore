package scimath

import "testing"

func TestQuantityDilution(t *testing.T) {
	q, err := EvalQuantity("(50 ug/mL * 4.5 mL) / (10 mg/mL)", nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := q.Format("uL")
	if err != nil {
		t.Fatal(err)
	}
	if s != "22.5 uL" {
		t.Fatalf("got %q want 22.5 uL", s)
	}
}
func TestQuantityOverage(t *testing.T) {
	q, err := EvalQuantity("4 * 4 * 100 uL * (1 + 20%)", nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := q.Format("mL")
	if err != nil {
		t.Fatal(err)
	}
	if s != "1.92 mL" {
		t.Fatalf("got %q want 1.92 mL", s)
	}
}
func TestQuantityMismatchAndUnknown(t *testing.T) {
	if _, err := EvalQuantity("10 mL + 5 mg", nil); err == nil {
		t.Fatal("expected dimensional mismatch error")
	}
	if _, err := NewQuantity(5, "furlongs"); err == nil {
		t.Fatal("expected unknown unit error")
	}
}
func TestEvalConstraintQuantity(t *testing.T) {
	le := string(rune(60)) + "="
	ok, err := EvalConstraint("22.5 uL "+le+" 1 mL", nil)
	if err != nil || !ok {
		t.Fatalf("got %v %v want true nil", ok, err)
	}
	if _, err := EvalConstraint("10 mL > 5 mg", nil); err == nil {
		t.Fatal("expected dimensional mismatch error")
	}
}
func TestParseAndFormatQuantity(t *testing.T) {
	q, err := ParseQuantity("50 ug/mL")
	if err != nil {
		t.Fatal(err)
	}
	s, err := FormatQuantity(q, "mg/mL")
	if err != nil || s != "0.05 mg/mL" {
		t.Fatalf("got %q %v", s, err)
	}
	p, err := ParseQuantity("20%")
	if err != nil {
		t.Fatal(err)
	}
	s, _ = p.Format("%")
	if s != "20 %" {
		t.Fatalf("got %q want 20 %%", s)
	}
	micro, err := NewQuantity(1, "µg/mL")
	if err != nil {
		t.Fatal(err)
	}
	s, _ = micro.Format("ug/mL")
	if s != "1 ug/mL" {
		t.Fatalf("got %q", s)
	}
}

func TestCellsUnitSupport(t *testing.T) {
	// Cell seeding expression (B5 T24/T25): cells, cells/well, cells/mL, cells/uL
	q, err := EvalQuantity("(48 wells * 10000 cells/well * (1 + 10%)) / (1000000 cells/mL)", nil)
	if err != nil {
		t.Fatalf("EvalQuantity cells seeding failed: %v", err)
	}
	s, err := q.Format("uL")
	if err != nil || s != "528 uL" {
		t.Fatalf("expected 528 uL, got %q (err=%v)", s, err)
	}

	q2, err := EvalQuantity("5000 cells + 3000 cells", nil)
	if err != nil {
		t.Fatalf("EvalQuantity cells sum failed: %v", err)
	}
	if s2, err := q2.Format("cells"); err != nil || s2 != "8000 cells" {
		t.Fatalf("expected 8000 cells, got %q (err=%v)", s2, err)
	}

	if _, err := EvalQuantity("5000 cells + 10 mL", nil); err == nil {
		t.Fatal("expected dimensional mismatch between cells and mL")
	}

	if c, ok, same := Convert(1e6, "cells/mL", "cells/uL"); !ok || !same || c != 1000 {
		t.Fatalf("expected 1e6 cells/mL -> 1000 cells/uL, got (%v, %v, %v)", c, ok, same)
	}
	if _, ok, same := Convert(5000, "cells", "uL"); ok || same {
		t.Fatal("expected cells -> uL conversion rejection")
	}
}
