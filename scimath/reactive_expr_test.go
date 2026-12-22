package scimath

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestEvalReactiveArithmeticAndPrecedence(t *testing.T) {
	tests := []struct {
		expr string
		env  map[string]any
		want float64
	}{
		{"1 + 2 * 3", nil, 7},
		{"(1 + 2) * 3", nil, 9},
		{"10 - 3 - 2", nil, 5},
		{"20 / 4 / 2", nil, 2.5},
		{"-5 + +2", nil, -3},
		{"--4", nil, 4},
		{".5 + 1.5", nil, 2},
		{"1e3 + 2.5e-1", nil, 1000.25},
		{"$state.vol * $state.factor + $derived.dead_vol", map[string]any{
			"$state.vol":       int(100),
			"$state.factor":    int64(2),
			"$derived.dead_vol": float64(15.5),
		}, 215.5},
		{"a + b + c + d + e", map[string]any{
			"a": int8(1),
			"b": int16(2),
			"c": int32(3),
			"d": uint16(4),
			"e": float32(0.5),
		}, 10.5},
		{"u + j", map[string]any{
			"u": uint64(5),
			"j": json.Number("2.25"),
		}, 7.25},
	}
	for _, tc := range tests {
		got, err := EvalReactive(tc.expr, tc.env)
		if err != nil {
			t.Fatalf("EvalReactive(%q) unexpected error: %v", tc.expr, err)
		}
		f, ok := got.(float64)
		if !ok || math.Abs(f-tc.want) > 1e-9 {
			t.Fatalf("EvalReactive(%q) = %#v (%T), want %v", tc.expr, got, got, tc.want)
		}
	}
}

func TestEvalReactiveStrings(t *testing.T) {
	got, err := EvalReactive(`'Well: ' + $state.label + " (μL)"`, map[string]any{
		"$state.label": "对照组",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Well: 对照组 (μL)" {
		t.Fatalf("got %q, want %q", got, "Well: 对照组 (μL)")
	}

	esc, err := EvalReactive(`'it\'s\nok' == "it's\nok"`, nil)
	if err != nil || esc != true {
		t.Fatalf("escape compare = (%#v, %v), want (true, nil)", esc, err)
	}

	cmp, err := EvalReactive(`'a' < 'b' && 'z' >= 'b' && 'a' != 'b'`, nil)
	if err != nil || cmp != true {
		t.Fatalf("string compare = (%#v, %v), want (true, nil)", cmp, err)
	}
}

func TestEvalReactiveComparisonsAndBool(t *testing.T) {
	env := map[string]any{
		"$doc.plate_1.well_count": 96,
		"$state.volume":           float64(96),
		"$state.ready":            true,
		"$derived.total":          int64(120),
	}
	tests := []struct {
		expr string
		want bool
	}{
		{"$doc.plate_1.well_count == $state.volume", true},
		{"$doc.plate_1.well_count != $derived.total", true},
		{"$doc.plate_1.well_count < $derived.total", true},
		{"$doc.plate_1.well_count <= 96", true},
		{"$derived.total > 100", true},
		{"$derived.total >= 120", true},
		{"$derived.total > 120", false},
		{"!$state.ready", false},
		{"!!$state.ready", true},
		{"$state.ready == true && $derived.total != 0", true},
		{"$state.ready == false || $doc.plate_1.well_count == 96", true},
		{"1 == 1 && 2 == 3 || true", true}, // && binds tighter than ||
		{"true || false && false", true},
	}
	for _, tc := range tests {
		got, err := EvalReactiveBool(tc.expr, env)
		if err != nil {
			t.Fatalf("EvalReactiveBool(%q) unexpected error: %v", tc.expr, err)
		}
		if got != tc.want {
			t.Fatalf("EvalReactiveBool(%q) = %v, want %v", tc.expr, got, tc.want)
		}
	}

	if _, err := EvalReactiveBool("1 + 2", nil); err == nil {
		t.Fatal("expected EvalReactiveBool to reject numeric result")
	}
	if _, err := EvalReactiveBool(`'true'`, nil); err == nil {
		t.Fatal("expected EvalReactiveBool to reject string result")
	}
}

func TestEvalReactiveShortCircuitAndTernary(t *testing.T) {
	tests := []struct {
		expr string
		env  map[string]any
		want any
	}{
		{"false && (1 / 0 > 0)", nil, false},
		{"false && $missing.ref", nil, false},
		{"false && 'not-a-bool'", nil, false},
		{"true || (1 / 0 > 0)", nil, true},
		{"true || $missing.ref", nil, true},
		{"true || 'not-a-bool'", nil, true},
		{"$state.denom != 0 && (10 / $state.denom) > 2", map[string]any{"$state.denom": 0}, false},
		{"$state.denom != 0 && (10 / $state.denom) > 2", map[string]any{"$state.denom": 4}, true},
		{"$state.n > 0 ? $state.sum / $state.n : 0", map[string]any{"$state.n": 0, "$state.sum": 10}, float64(0)},
		{"$state.n > 0 ? $state.sum / $state.n : 0", map[string]any{"$state.n": 4, "$state.sum": 10}, float64(2.5)},
		{"true ? 'ok' : $missing.ref", nil, "ok"},
		{"false ? (1 / 0) : 42", nil, float64(42)},
		// Right-associative chained ternary
		{"$score >= 90 ? 'A' : $score >= 75 ? 'B' : 'C'", map[string]any{"$score": 80}, "B"},
		{"$score >= 90 ? 'A' : $score >= 75 ? 'B' : 'C'", map[string]any{"$score": 50}, "C"},
	}
	for _, tc := range tests {
		got, err := EvalReactive(tc.expr, tc.env)
		if err != nil {
			t.Fatalf("EvalReactive(%q) unexpected error: %v", tc.expr, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("EvalReactive(%q) = %#v, want %#v", tc.expr, got, tc.want)
		}
	}
}

func TestEvalReactiveDottedRefsNestedAndExact(t *testing.T) {
	nestedEnv := map[string]any{
		"$doc": map[string]any{
			"plate_1": map[string]any{
				"well_count": 96,
			},
		},
		"$state": map[string]any{
			"volume": 2.5,
		},
		"$derived.total": 240, // flat key takes precedence
	}
	got, err := EvalReactive("$doc.plate_1.well_count * $state.volume == $derived.total", nestedEnv)
	if err != nil || got != true {
		t.Fatalf("nested/flat lookup = (%#v, %v), want (true, nil)", got, err)
	}

	// Exact key match (no case-folding / underscore stripping).
	if _, err := EvalReactive("$state.Volume", nestedEnv); err == nil {
		t.Fatal("expected case-sensitive missing ref error for $state.Volume")
	}
	// Present flat key with nil value should error instead of falling through.
	if _, err := EvalReactive("$doc.plate_1.well_count", map[string]any{
		"$doc.plate_1.well_count": nil,
		"$doc":                    map[string]any{"plate_1": map[string]any{"well_count": 96}},
	}); err == nil {
		t.Fatal("expected unsupported type error for explicit nil ref")
	}
}

func TestExtractReactiveRefs(t *testing.T) {
	expr := `false && $derived.total > 0 ? $doc.plate_1.well_count + $state.volume : $state.volume + 'literal_not_ref'`
	refs, err := ExtractReactiveRefs(expr)
	if err != nil {
		t.Fatalf("ExtractReactiveRefs unexpected error: %v", err)
	}
	want := []string{"$derived.total", "$doc.plate_1.well_count", "$state.volume"}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("ExtractReactiveRefs = %v, want %v", refs, want)
	}

	constRefs, err := ExtractReactiveRefs("1 + 2 == 3 ? true : false")
	if err != nil || len(constRefs) != 0 {
		t.Fatalf("ExtractReactiveRefs(const) = (%v, %v), want (nil/empty, nil)", constRefs, err)
	}

	if _, err := ExtractReactiveRefs("$a +"); err == nil {
		t.Fatal("expected syntax error from ExtractReactiveRefs")
	}
}

func TestEvalReactiveErrorsAndTypeSafety(t *testing.T) {
	errCases := []struct {
		name string
		expr string
		env  map[string]any
		sub  string
	}{
		{"div by zero", "10 / 0", nil, "division by zero"},
		{"div by zero via var", "$a / $b", map[string]any{"$a": 5, "$b": 0}, "division by zero"},
		{"missing ref", "$state.missing", map[string]any{"$state.other": 1}, "missing reactive ref"},
		{"missing ref nil env", "$state.missing", nil, "missing reactive ref"},
		{"add num and str", `1 + 'a'`, nil, "type mismatch"},
		{"sub strings", `'a' - 'b'`, nil, "type mismatch"},
		{"mul str", `'a' * 2`, nil, "type mismatch"},
		{"div bool", `true / 1`, nil, "type mismatch"},
		{"eq num and str", `1 == '1'`, nil, "type mismatch"},
		{"neq bool and num", `true != 1`, nil, "type mismatch"},
		{"lt bool", `true < false`, nil, "type mismatch"},
		{"lt num and str", `1 < '2'`, nil, "type mismatch"},
		{"and left non-bool", `1 && true`, nil, "type mismatch"},
		{"and right non-bool", `true && 1`, nil, "type mismatch"},
		{"or right non-bool", `false || 'x'`, nil, "type mismatch"},
		{"not non-bool", `!1`, nil, "type mismatch"},
		{"unary minus str", `-'a'`, nil, "type mismatch"},
		{"unary plus bool", `+true`, nil, "type mismatch"},
		{"ternary non-bool cond", `1 ? 2 : 3`, nil, "type mismatch"},
		{"nan env", "$x", map[string]any{"$x": math.NaN()}, "non-finite"},
		{"inf env", "$x", map[string]any{"$x": math.Inf(1)}, "non-finite"},
		{"overflow mul", "1e308 * 10", nil, "non-finite"},
		{"unsupported env struct", "$x", map[string]any{"$x": struct{}{}}, "unsupported value type"},
		{"unsupported env slice", "$x", map[string]any{"$x": []int{1}}, "unsupported value type"},
		{"empty expr", "   ", nil, "empty"},
		{"unterminated string", `'abc`, nil, "unterminated"},
		{"bad escape", `'\x'`, nil, "escape"},
		{"single eq", "1 = 1", nil, "unexpected character"},
		{"single and", "true & false", nil, "unexpected character"},
		{"single or", "true | false", nil, "unexpected character"},
		{"implicit mul", "2 x", map[string]any{"x": 3}, "unexpected trailing"},
		{"trailing token", "1 2", nil, "unexpected trailing"},
		{"unclosed paren", "(1 + 2", nil, "closing parenthesis"},
		{"missing colon", "true ? 1", nil, "':'"},
		{"bad num double dot", "1.2.3", nil, "invalid number"},
		{"bad num exp", "1e+", nil, "invalid number"},
		{"bare dollar", "$", nil, "invalid identifier"},
		{"trailing dot ident", "$doc.", nil, "invalid dotted identifier"},
		{"double dot ident", "$doc..a", nil, "invalid dotted identifier"},
		{"leading dot ident", ".foo", nil, "unexpected character"},
		{"disallowed bracket", "$a[0]", nil, "unexpected character"},
		{"disallowed semicolon", "1; 2", nil, "unexpected character"},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := EvalReactive(tc.expr, tc.env)
			if err == nil {
				t.Fatalf("expected error for %q, got nil", tc.expr)
			}
			if !strings.Contains(err.Error(), tc.sub) {
				t.Fatalf("error for %q = %q, want substring %q", tc.expr, err.Error(), tc.sub)
			}
		})
	}
}

func TestReactiveExprBudgets(t *testing.T) {
	// Length budget: exact boundary accepted, +1 rejected.
	okLen := strings.Repeat(" ", MaxReactiveExprLen-1) + "1"
	if v, err := EvalReactive(okLen, nil); err != nil || v != float64(1) {
		t.Fatalf("exact MaxReactiveExprLen failed: (%#v, %v)", v, err)
	}
	tooLong := strings.Repeat(" ", MaxReactiveExprLen) + "1"
	if _, err := EvalReactive(tooLong, nil); err == nil || !strings.Contains(err.Error(), "MaxReactiveExprLen") {
		t.Fatalf("expected MaxReactiveExprLen error, got %v", err)
	}

	// Depth budget (parens): exact boundary accepted, +1 rejected.
	okParen := strings.Repeat("(", MaxReactiveExprDepth) + "1" + strings.Repeat(")", MaxReactiveExprDepth)
	if v, err := EvalReactive(okParen, nil); err != nil || v != float64(1) {
		t.Fatalf("exact MaxReactiveExprDepth parens failed: (%#v, %v)", v, err)
	}
	tooDeepParen := strings.Repeat("(", MaxReactiveExprDepth+1) + "1" + strings.Repeat(")", MaxReactiveExprDepth+1)
	if _, err := EvalReactive(tooDeepParen, nil); err == nil || !strings.Contains(err.Error(), "MaxReactiveExprDepth") {
		t.Fatalf("expected MaxReactiveExprDepth error (parens), got %v", err)
	}

	// Depth budget (unary operators).
	tooDeepUnary := strings.Repeat("!", MaxReactiveExprDepth+1) + "true"
	if _, err := EvalReactive(tooDeepUnary, nil); err == nil || !strings.Contains(err.Error(), "MaxReactiveExprDepth") {
		t.Fatalf("expected MaxReactiveExprDepth error (unary), got %v", err)
	}

	// Depth budget (nested ternaries).
	tooDeepTernary := strings.Repeat("true ? 1 : ", MaxReactiveExprDepth+1) + "0"
	if _, err := EvalReactive(tooDeepTernary, nil); err == nil || !strings.Contains(err.Error(), "MaxReactiveExprDepth") {
		t.Fatalf("expected MaxReactiveExprDepth error (ternary), got %v", err)
	}

	// Node budget: 64 literals + 63 '+' = 127 nodes (<= 128) accepted; 65 literals + 64 '+' = 129 nodes (> 128) rejected.
	okNodes := strings.Repeat("1+", 63) + "1"
	if v, err := EvalReactive(okNodes, nil); err != nil || v != float64(64) {
		t.Fatalf("127-node expr failed: (%#v, %v)", v, err)
	}
	tooManyNodes := strings.Repeat("1+", 64) + "1"
	if _, err := EvalReactive(tooManyNodes, nil); err == nil || !strings.Contains(err.Error(), "MaxReactiveExprNodes") {
		t.Fatalf("expected MaxReactiveExprNodes error, got %v", err)
	}
}

func TestEvalReactiveWhitelistedFunctionsAndSolvers(t *testing.T) {
	tests := []struct {
		expr string
		env  map[string]any
		want float64
	}{
		{"min(5, 2, 9, 3)", nil, 2},
		{"max(5, 2, 9, 3)", nil, 9},
		{"clamp(15, 0, 10)", nil, 10},
		{"clamp(-3, 0, 10)", nil, 0},
		{"abs(-4.5)", nil, 4.5},
		{"round(2.6)", nil, 3},
		{"floor(2.9)", nil, 2},
		{"ceil(2.1)", nil, 3},
		{"sqrt(16)", nil, 4},
		{"log10(1000)", nil, 3},
		{"pow(2, 5)", nil, 32},
		{"scimath.dilution_v1($c1, $c2, $v2)", map[string]any{"$c1": 1000, "$c2": 50, "$v2": 200}, 10},
		{"scimath.dilution_c2(100, 20, 200)", nil, 10},
		{"scimath.molarity_mm(58.44, 58.44, 100)", nil, 10},
		{"scimath.mass_mg(10, 58.44, 100)", nil, 58.44},
		{"scimath.serial_top_stock(100, 200, 2, 4, 100, 1, 20)", nil, ComputeSerialDilution(SerialDilutionInput{
			TopConc: 100, DilutionFactor: 2, Steps: 4, TargetStepVolumeUL: 100, DeadVolumeUL: 20, Replicates: 1, Mode: "minimal_waste",
		}).InitialStockNeededUL},
		{"scimath.seeding_stock_ul(10000, 12, 10, 1000000)", nil, 132},
	}
	for _, tc := range tests {
		got, err := EvalReactive(tc.expr, tc.env)
		if err != nil {
			t.Fatalf("EvalReactive(%q) failed: %v", tc.expr, err)
		}
		f, ok := got.(float64)
		if !ok || math.Abs(f-tc.want) > 1e-6 {
			t.Fatalf("EvalReactive(%q) = %#v, want %v", tc.expr, got, tc.want)
		}
	}

	// Custom stock_conc != top_conc * df scales accurately via solute conservation.
	gotStock, err := EvalReactive("scimath.serial_top_stock(100, 1000, 2, 4, 100, 1, 20)", nil)
	if err != nil {
		t.Fatalf("serial_top_stock scaled failed: %v", err)
	}
	sd := ComputeSerialDilution(SerialDilutionInput{
		TopConc: 100, DilutionFactor: 2, Steps: 4, TargetStepVolumeUL: 100, DeadVolumeUL: 20, Replicates: 1, Mode: "minimal_waste",
	})
	wantScaled := (100.0 * sd.Steps[0].TotalMixUL) / 1000.0
	if math.Abs(gotStock.(float64)-wantScaled) > 1e-6 {
		t.Fatalf("serial_top_stock scaled = %v, want %v", gotStock, wantScaled)
	}

	// ExtractReactiveRefs walks into function arguments.
	refs, err := ExtractReactiveRefs("scimath.dilution_v1($param.c1, $param.c2, max($state.v2, 100))")
	if err != nil {
		t.Fatalf("ExtractReactiveRefs call failed: %v", err)
	}
	wantRefs := []string{"$param.c1", "$param.c2", "$state.v2"}
	if !reflect.DeepEqual(refs, wantRefs) {
		t.Fatalf("ExtractReactiveRefs = %v, want %v", refs, wantRefs)
	}

	// Unknown / disallowed functions MUST return ErrUnknownReactiveFunc.
	for _, bad := range []string{"eval('1+1')", "os.exit(1)", "scimath.hack(1)", "unknown_fn(1, 2)"} {
		_, err := EvalReactive(bad, nil)
		if !errors.Is(err, ErrUnknownReactiveFunc) {
			t.Fatalf("EvalReactive(%q) err = %v, want ErrUnknownReactiveFunc", bad, err)
		}
	}

	// Domain validation errors.
	for _, bad := range []string{
		"scimath.dilution_v1(0, 10, 100)",
		"scimath.dilution_v1(10, 20, 100)",
		"scimath.dilution_c2(10, 200, 100)",
		"scimath.molarity_mm(10, 0, 100)",
		"sqrt(-1)",
		"log10(0)",
		"min()",
		"clamp(1, 5, 2)",
		"scimath.seeding_stock_ul(10000, 12.5, 10, 1000000)",
	} {
		if _, err := EvalReactive(bad, nil); err == nil {
			t.Fatalf("expected error for %q, got nil", bad)
		}
	}
}
