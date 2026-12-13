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
