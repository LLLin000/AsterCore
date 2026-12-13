package scimath

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

type qtKind int

const (
	qtNum qtKind = iota
	qtIdent
	qtOp
	qtPct
)

type qtTok struct {
	kind qtKind
	text string
	num  float64
}

func tokenizeQuantity(expr string) ([]qtTok, error) {
	expr = NormalizeUnit(expr)
	var toks []qtTok
	i := 0
	for i != len(expr) {
		c := expr[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if unicode.IsDigit(rune(c)) || (c == '.' && i+1 != len(expr) && unicode.IsDigit(rune(expr[i+1]))) {
			j := i
			for j != len(expr) && (unicode.IsDigit(rune(expr[j])) || expr[j] == '.' || expr[j] == 'e' || expr[j] == 'E' || ((expr[j] == '+' || expr[j] == '-') && j != i && (expr[j-1] == 'e' || expr[j-1] == 'E'))) {
				j++
			}
			v, err := strconv.ParseFloat(expr[i:j], 64)
			if err != nil {
				return nil, fmt.Errorf("invalid number %q", expr[i:j])
			}
			toks = append(toks, qtTok{kind: qtNum, text: expr[i:j], num: v})
			i = j
			continue
		}
		if unicode.IsLetter(rune(c)) || c == '_' {
			j := i
			for j != len(expr) && (unicode.IsLetter(rune(expr[j])) || unicode.IsDigit(rune(expr[j])) || expr[j] == '_') {
				j++
			}
			toks = append(toks, qtTok{kind: qtIdent, text: expr[i:j]})
			i = j
			continue
		}
		if c == '%' {
			toks = append(toks, qtTok{kind: qtPct, text: "%"})
			i++
			continue
		}
		if strings.ContainsRune("+-*/(),", rune(c)) {
			toks = append(toks, qtTok{kind: qtOp, text: string(c)})
			i++
			continue
		}
		return nil, fmt.Errorf("invalid character %q in expression", string(c))
	}
	return toks, nil
}

type qtParser struct {
	toks []qtTok
	pos  int
	vars map[string]Quantity
}

func (p *qtParser) peek() (qtTok, bool) {
	if p.pos == len(p.toks) {
		return qtTok{}, false
	}
	return p.toks[p.pos], true
}
func (p *qtParser) next() (qtTok, bool) {
	t, ok := p.peek()
	if ok {
		p.pos++
	}
	return t, ok
}
func (p *qtParser) lookupVar(name string) (Quantity, bool) {
	if v, ok := p.vars[name]; ok {
		return v, true
	}
	for k, v := range p.vars {
		if strings.EqualFold(k, name) || NormalizeVarLookup(k) == NormalizeVarLookup(name) {
			return v, true
		}
	}
	return Quantity{}, false
}
func dimMismatch(op string, a, b Dim) error {
	return fmt.Errorf("dimensional mismatch: cannot %s %s and %s", op, a, b)
}
func (p *qtParser) parseExpr() (Quantity, error) { return p.parseAddSub() }
func (p *qtParser) parseAddSub() (Quantity, error) {
	left, err := p.parseMulDiv()
	if err != nil {
		return Quantity{}, err
	}
	for {
		t, ok := p.peek()
		if !ok || t.kind != qtOp || (t.text != "+" && t.text != "-") {
			return left, nil
		}
		p.next()
		right, err := p.parseMulDiv()
		if err != nil {
			return Quantity{}, err
		}
		if !left.Dim.Equal(right.Dim) {
			verb := "add"
			if t.text == "-" {
				verb = "subtract"
			}
			return Quantity{}, dimMismatch(verb, left.Dim, right.Dim)
		}
		if t.text == "+" {
			left.Base += right.Base
		} else {
			left.Base -= right.Base
		}
	}
}
func preferDisplay(a, b Quantity) string {
	if !a.Dim.IsZero() {
		return a.DisplayUnit
	}
	return b.DisplayUnit
}
func (p *qtParser) parseMulDiv() (Quantity, error) {
	left, err := p.parseUnary()
	if err != nil {
		return Quantity{}, err
	}
	for {
		t, ok := p.peek()
		isMulDiv := ok && t.kind == qtOp && (t.text == "*" || t.text == "/")
		isImplicit := ok && (t.kind == qtNum || t.kind == qtIdent || (t.kind == qtOp && t.text == "("))
		if isMulDiv {
			p.next()
		} else if !isImplicit {
			return left, nil
		}
		right, err := p.parseUnary()
		if err != nil {
			return Quantity{}, err
		}
		if isMulDiv && t.text == "/" {
			if right.Base == 0 {
				return Quantity{}, fmt.Errorf("division by zero")
			}
			left = Quantity{Base: left.Base / right.Base, Dim: left.Dim.Sub(right.Dim), DisplayUnit: preferDisplay(left, right)}
			if left.Dim.IsZero() {
				left.DisplayUnit = ""
			}
		} else {
			disp := preferDisplay(left, right)
			left = Quantity{Base: left.Base * right.Base, Dim: left.Dim.Add(right.Dim), DisplayUnit: disp}
		}
	}
}
func (p *qtParser) parseUnary() (Quantity, error) {
	t, ok := p.peek()
	if ok && t.kind == qtOp && t.text == "-" {
		p.next()
		v, err := p.parseUnary()
		if err != nil {
			return Quantity{}, err
		}
		v.Base = -v.Base
		return v, nil
	}
	if ok && t.kind == qtOp && t.text == "+" {
		p.next()
		return p.parseUnary()
	}
	return p.parsePrimary()
}
func (p *qtParser) parsePrimary() (Quantity, error) {
	t, ok := p.next()
	if !ok {
		return Quantity{}, fmt.Errorf("unexpected end of expression")
	}
	if t.kind == qtNum {
		// optional unit: % or ident or ident/ident
		if nt, ok2 := p.peek(); ok2 && nt.kind == qtPct {
			p.next()
			return NewQuantity(t.num, "%")
		}
		if nt, ok2 := p.peek(); ok2 && nt.kind == qtIdent {
			save := p.pos
			p.next()
			unit := nt.text
			if st, ok3 := p.peek(); ok3 && st.kind == qtOp && st.text == "/" {
				if it, ok4 := p.toksPos(p.pos + 1); ok4 && it.kind == qtIdent && isKnownUnit(unit+"/"+it.text) {
					p.next()
					p.next()
					return p.finishLiteral(t.num, unit+"/"+it.text)
				}
			}
			if !isKnownUnit(unit) {
				p.pos = save
				return Quantity{Base: t.num}, nil
			}
			return p.finishLiteral(t.num, unit)
		}
		return Quantity{Base: t.num}, nil
	}
	if t.kind == qtIdent {
		name := t.text
		if nt, ok2 := p.peek(); ok2 && nt.kind == qtOp && nt.text == "(" {
			return p.parseFuncCall(name)
		}
		switch strings.ToLower(name) {
		case "pi":
			return Quantity{Base: math.Pi}, nil
		case "e":
			return Quantity{Base: math.E}, nil
		}
		if v, found := p.lookupVar(name); found {
			return v, nil
		}
		return Quantity{}, fmt.Errorf("unknown variable %q", name)
	}
	if t.kind == qtOp && t.text == "(" {
		v, err := p.parseExpr()
		if err != nil {
			return Quantity{}, err
		}
		ct, ok2 := p.next()
		if !ok2 || ct.kind != qtOp || ct.text != ")" {
			return Quantity{}, fmt.Errorf("missing closing parenthesis")
		}
		return v, nil
	}
	return Quantity{}, fmt.Errorf("unexpected token %q", t.text)
}
func (p *qtParser) toksPos(i int) (qtTok, bool) {
	if i >= len(p.toks) || i == -1 {
		return qtTok{}, false
	}
	return p.toks[i], true
}
func (p *qtParser) finishLiteral(num float64, unit string) (Quantity, error) {
	if !isKnownUnit(unit) {
		return Quantity{}, fmt.Errorf("unknown unit %q", unit)
	}
	return NewQuantity(num, unit)
}
func (p *qtParser) parseFuncCall(name string) (Quantity, error) {
	p.next() // (
	var args []Quantity
	if t, ok := p.peek(); ok && t.kind == qtOp && t.text == ")" {
		p.next()
		return Quantity{}, fmt.Errorf("function %s requires at least one argument", name)
	}
	for {
		a, err := p.parseExpr()
		if err != nil {
			return Quantity{}, err
		}
		args = append(args, a)
		t, ok := p.next()
		if !ok {
			return Quantity{}, fmt.Errorf("missing closing parenthesis in %s call", name)
		}
		if t.kind == qtOp && t.text == ")" {
			break
		}
		if t.kind == qtOp && t.text == "," {
			continue
		}
		return Quantity{}, fmt.Errorf("expected , or ) in %s call, got %q", name, t.text)
	}
	fn := strings.ToLower(name)
	switch fn {
	case "min", "max":
		for _, a := range args[1:] {
			if !a.Dim.Equal(args[0].Dim) {
				return Quantity{}, dimMismatch(fn+" arguments", args[0].Dim, a.Dim)
			}
		}
		best := args[0]
		for _, a := range args[1:] {
			if (fn == "min" && math.Signbit(a.Base-best.Base) && a.Base != best.Base) || (fn == "max" && math.Signbit(best.Base-a.Base) && a.Base != best.Base) {
				best = a
			}
		}
		return best, nil
	case "abs", "round", "ceil", "floor", "sqrt":
		if len(args) != 1 {
			return Quantity{}, fmt.Errorf("function %s requires exactly one argument", fn)
		}
		a := args[0]
		switch fn {
		case "abs":
			a.Base = math.Abs(a.Base)
		case "round":
			a.Base = math.Round(a.Base)
		case "ceil":
			a.Base = math.Ceil(a.Base)
		case "floor":
			a.Base = math.Floor(a.Base)
		case "sqrt":
			if a.Base != math.Abs(a.Base) {
				return Quantity{}, fmt.Errorf("sqrt of negative quantity")
			}
			d := a.Dim
			if d.Mass%2 != 0 || d.Volume%2 != 0 || d.Time%2 != 0 || d.Amount%2 != 0 {
				return Quantity{}, fmt.Errorf("dimensional mismatch: sqrt of %s has fractional exponents", d)
			}
			a.Dim = Dim{d.Mass / 2, d.Volume / 2, d.Time / 2, d.Amount / 2}
			a.Base = math.Sqrt(a.Base)
			a.DisplayUnit = ""
		}
		return a, nil
	}
	return Quantity{}, fmt.Errorf("unknown function %q", name)
}

// EvalQuantity evaluates expr with dimensional analysis.
func EvalQuantity(expr string, vars map[string]Quantity) (Quantity, error) {
	toks, err := tokenizeQuantity(expr)
	if err != nil {
		return Quantity{}, err
	}
	if len(toks) == 0 {
		return Quantity{}, fmt.Errorf("empty expression")
	}
	p := &qtParser{toks: toks, vars: vars}
	v, err := p.parseExpr()
	if err != nil {
		return Quantity{}, err
	}
	if p.pos != len(p.toks) {
		return Quantity{}, fmt.Errorf("unexpected trailing token %q", p.toks[p.pos].text)
	}
	return v, nil
}

// EvalConstraint evaluates a comparison expression with dimensional checks.
func EvalConstraint(expr string, vars map[string]Quantity) (bool, error) {
	lt := string(rune(60))
	gt := string(rune(62))
	ops := []string{gt + "=", lt + "=", "==", "!=", gt, lt, "="}
	depth := 0
	for i := 0; i != len(expr); i++ {
		c := expr[i]
		if c == '(' {
			depth++
			continue
		}
		if c == ')' {
			depth--
			continue
		}
		if depth != 0 {
			continue
		}
		matched := ""
		for _, op := range ops {
			if strings.HasPrefix(expr[i:], op) {
				matched = op
				break
			}
		}
		if matched == "" {
			continue
		}
		lhs := strings.TrimSpace(expr[:i])
		rhs := strings.TrimSpace(expr[i+len(matched):])
		lv, err := EvalQuantity(lhs, vars)
		if err != nil {
			return false, err
		}
		rv, err := EvalQuantity(rhs, vars)
		if err != nil {
			return false, err
		}
		if !lv.Dim.Equal(rv.Dim) {
			return false, fmt.Errorf("dimensional mismatch: cannot compare %s and %s", lv.Dim, rv.Dim)
		}
		scale := math.Max(1, math.Max(math.Abs(lv.Base), math.Abs(rv.Base)))
		eq := !(math.Abs(lv.Base-rv.Base)/scale > 1e-9)
		gtv := lv.Base > rv.Base && !eq
		ltv := rv.Base > lv.Base && !eq
		switch matched {
		case gt:
			return gtv, nil
		case lt:
			return ltv, nil
		case gt + "=":
			return gtv || eq, nil
		case lt + "=":
			return ltv || eq, nil
		case "==", "=":
			return eq, nil
		case "!=":
			return !eq, nil
		}
		return false, fmt.Errorf("unsupported constraint operator %q", matched)
	}
	return false, fmt.Errorf("no comparison operator in constraint %q", expr)
}
