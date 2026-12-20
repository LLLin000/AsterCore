package scimath

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	// MaxReactiveExprNodes caps total AST nodes parsed from a reactive expression.
	MaxReactiveExprNodes = 128
	// MaxReactiveExprDepth caps syntactic nesting depth (parentheses, unary ops, ternary branches).
	MaxReactiveExprDepth = 16
	// MaxReactiveExprLen caps raw reactive expression byte length.
	MaxReactiveExprLen = 512
)

type rxTokKind int

const (
	rxEOF rxTokKind = iota
	rxNum
	rxStr
	rxBool
	rxIdent
	rxPlus
	rxMinus
	rxStar
	rxSlash
	rxBang
	rxEq
	rxNeq
	rxLt
	rxLe
	rxGt
	rxGe
	rxAnd
	rxOr
	rxQuestion
	rxColon
	rxLParen
	rxRParen
)

type rxTok struct {
	kind rxTokKind
	text string
	num  float64
	bval bool
}

func isRxIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$'
}

func isRxIdentPart(b byte) bool {
	return isRxIdentStart(b) || (b >= '0' && b <= '9')
}

func tokenizeReactive(src string) ([]rxTok, error) {
	if len(src) > MaxReactiveExprLen {
		return nil, fmt.Errorf("reactive expression length %d exceeds MaxReactiveExprLen (%d)", len(src), MaxReactiveExprLen)
	}
	s := strings.TrimSpace(src)
	if s == "" {
		return nil, fmt.Errorf("reactive expression cannot be empty")
	}

	var out []rxTok
	for i := 0; i < len(s); {
		b := s[i]
		if b == ' ' || b == '\t' || b == '\n' || b == '\r' {
			i++
			continue
		}

		// Multi-character operators
		if i+1 < len(s) {
			two := s[i : i+2]
			switch two {
			case "==":
				out = append(out, rxTok{kind: rxEq, text: two})
				i += 2
				continue
			case "!=":
				out = append(out, rxTok{kind: rxNeq, text: two})
				i += 2
				continue
			case "<=":
				out = append(out, rxTok{kind: rxLe, text: two})
				i += 2
				continue
			case ">=":
				out = append(out, rxTok{kind: rxGe, text: two})
				i += 2
				continue
			case "&&":
				out = append(out, rxTok{kind: rxAnd, text: two})
				i += 2
				continue
			case "||":
				out = append(out, rxTok{kind: rxOr, text: two})
				i += 2
				continue
			}
		}

		// Single-character operators and delimiters
		switch b {
		case '+':
			out = append(out, rxTok{kind: rxPlus, text: "+"})
			i++
			continue
		case '-':
			out = append(out, rxTok{kind: rxMinus, text: "-"})
			i++
			continue
		case '*':
			out = append(out, rxTok{kind: rxStar, text: "*"})
			i++
			continue
		case '/':
			out = append(out, rxTok{kind: rxSlash, text: "/"})
			i++
			continue
		case '!':
			out = append(out, rxTok{kind: rxBang, text: "!"})
			i++
			continue
		case '<':
			out = append(out, rxTok{kind: rxLt, text: "<"})
			i++
			continue
		case '>':
			out = append(out, rxTok{kind: rxGt, text: ">"})
			i++
			continue
		case '?':
			out = append(out, rxTok{kind: rxQuestion, text: "?"})
			i++
			continue
		case ':':
			out = append(out, rxTok{kind: rxColon, text: ":"})
			i++
			continue
		case '(':
			out = append(out, rxTok{kind: rxLParen, text: "("})
			i++
			continue
		case ')':
			out = append(out, rxTok{kind: rxRParen, text: ")"})
			i++
			continue
		case '\'', '"':
			tok, nextIdx, err := scanRxString(s, i)
			if err != nil {
				return nil, err
			}
			out = append(out, tok)
			i = nextIdx
			continue
		}

		// Number literal: digits or leading dot followed by digit, optional fraction and exponent
		if (b >= '0' && b <= '9') || (b == '.' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9') {
			start := i
			hasDot := false
			for i < len(s) {
				c := s[i]
				if c >= '0' && c <= '9' {
					i++
				} else if c == '.' && !hasDot {
					hasDot = true
					i++
				} else {
					break
				}
			}
			if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
				i++
				if i < len(s) && (s[i] == '+' || s[i] == '-') {
					i++
				}
				expStart := i
				for i < len(s) && s[i] >= '0' && s[i] <= '9' {
					i++
				}
				if i == expStart {
					return nil, fmt.Errorf("invalid number literal %q", s[start:i])
				}
			}
			if i < len(s) && s[i] == '.' {
				return nil, fmt.Errorf("invalid number literal %q", s[start:i+1])
			}
			raw := s[start:i]
			val, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
				return nil, fmt.Errorf("invalid number literal %q", raw)
			}
			out = append(out, rxTok{kind: rxNum, text: raw, num: val})
			continue
		}

		// Identifier (including dotted paths such as $doc.plate_1.well_count) or bool literal
		if isRxIdentStart(b) {
			start := i
			segStart := i
			for {
				for i < len(s) && isRxIdentPart(s[i]) {
					i++
				}
				seg := s[segStart:i]
				if seg == "" || seg == "$" {
					return nil, fmt.Errorf("invalid identifier at offset %d", start)
				}
				if i < len(s) && s[i] == '.' {
					i++
					if i >= len(s) || !isRxIdentStart(s[i]) {
						return nil, fmt.Errorf("invalid dotted identifier %q", s[start:i])
					}
					segStart = i
					continue
				}
				break
			}
			ident := s[start:i]
			switch ident {
			case "true":
				out = append(out, rxTok{kind: rxBool, text: ident, bval: true})
			case "false":
				out = append(out, rxTok{kind: rxBool, text: ident, bval: false})
			default:
				out = append(out, rxTok{kind: rxIdent, text: ident})
			}
			continue
		}

		return nil, fmt.Errorf("unexpected character %q in reactive expression at offset %d", string(b), i)
	}
	return out, nil
}

func scanRxString(s string, start int) (rxTok, int, error) {
	quote := s[start]
	i := start + 1
	var buf strings.Builder
	for i < len(s) {
		c := s[i]
		if c == quote {
			return rxTok{kind: rxStr, text: buf.String()}, i + 1, nil
		}
		if c == '\n' || c == '\r' {
			return rxTok{}, 0, fmt.Errorf("unterminated string literal at offset %d", start)
		}
		if c == '\\' {
			i++
			if i >= len(s) {
				return rxTok{}, 0, fmt.Errorf("unterminated escape sequence at offset %d", i-1)
			}
			switch s[i] {
			case '\\':
				buf.WriteByte('\\')
			case '\'':
				buf.WriteByte('\'')
			case '"':
				buf.WriteByte('"')
			case 'n':
				buf.WriteByte('\n')
			case 'r':
				buf.WriteByte('\r')
			case 't':
				buf.WriteByte('\t')
			default:
				return rxTok{}, 0, fmt.Errorf("unsupported escape sequence \\%c", s[i])
			}
			i++
			continue
		}
		buf.WriteByte(c)
		i++
	}
	return rxTok{}, 0, fmt.Errorf("unterminated string literal at offset %d", start)
}

type rxNodeKind int

const (
	rxNodeLit rxNodeKind = iota
	rxNodeRef
	rxNodeUnary
	rxNodeBinary
	rxNodeTernary
)

type rxNode struct {
	kind  rxNodeKind
	val   any
	ref   string
	op    rxTokKind
	left  *rxNode
	right *rxNode
	cond  *rxNode
	thenN *rxNode
	elseN *rxNode
}

type rxParser struct {
	toks  []rxTok
	pos   int
	nodes int
	depth int
}

func (p *rxParser) peek() rxTok {
	if p.pos >= len(p.toks) {
		return rxTok{kind: rxEOF}
	}
	return p.toks[p.pos]
}

func (p *rxParser) next() rxTok {
	t := p.peek()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return t
}

func (p *rxParser) allocNode(n rxNode) (*rxNode, error) {
	p.nodes++
	if p.nodes > MaxReactiveExprNodes {
		return nil, fmt.Errorf("reactive expression exceeds MaxReactiveExprNodes (%d)", MaxReactiveExprNodes)
	}
	return &n, nil
}

func (p *rxParser) enterDepth() error {
	p.depth++
	if p.depth > MaxReactiveExprDepth {
		return fmt.Errorf("reactive expression exceeds MaxReactiveExprDepth (%d)", MaxReactiveExprDepth)
	}
	return nil
}

func (p *rxParser) leaveDepth() {
	p.depth--
}

func parseReactive(expr string) (*rxNode, error) {
	toks, err := tokenizeReactive(expr)
	if err != nil {
		return nil, err
	}
	p := &rxParser{toks: toks}
	root, err := p.parseTernary()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != rxEOF {
		return nil, fmt.Errorf("unexpected trailing token %q in reactive expression", p.peek().text)
	}
	return root, nil
}

func (p *rxParser) parseTernary() (*rxNode, error) {
	cond, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != rxQuestion {
		return cond, nil
	}
	p.next() // '?'
	if err := p.enterDepth(); err != nil {
		return nil, err
	}
	thenN, err := p.parseTernary()
	if err != nil {
		p.leaveDepth()
		return nil, err
	}
	if p.peek().kind != rxColon {
		p.leaveDepth()
		return nil, fmt.Errorf("expected ':' in ternary expression, got %q", p.peek().text)
	}
	p.next() // ':'
	elseN, err := p.parseTernary()
	p.leaveDepth()
	if err != nil {
		return nil, err
	}
	return p.allocNode(rxNode{kind: rxNodeTernary, cond: cond, thenN: thenN, elseN: elseN})
}

func (p *rxParser) parseOr() (*rxNode, error) {
	return p.parseBinaryLeft(p.parseAnd, rxOr)
}

func (p *rxParser) parseAnd() (*rxNode, error) {
	return p.parseBinaryLeft(p.parseEquality, rxAnd)
}

func (p *rxParser) parseEquality() (*rxNode, error) {
	return p.parseBinaryLeft(p.parseRelational, rxEq, rxNeq)
}

func (p *rxParser) parseRelational() (*rxNode, error) {
	return p.parseBinaryLeft(p.parseAdditive, rxLt, rxLe, rxGt, rxGe)
}

func (p *rxParser) parseAdditive() (*rxNode, error) {
	return p.parseBinaryLeft(p.parseMultiplicative, rxPlus, rxMinus)
}

func (p *rxParser) parseMultiplicative() (*rxNode, error) {
	return p.parseBinaryLeft(p.parseUnary, rxStar, rxSlash)
}

func (p *rxParser) parseBinaryLeft(nextFn func() (*rxNode, error), ops ...rxTokKind) (*rxNode, error) {
	left, err := nextFn()
	if err != nil {
		return nil, err
	}
	for {
		k := p.peek().kind
		matched := false
		for _, op := range ops {
			if k == op {
				matched = true
				break
			}
		}
		if !matched {
			return left, nil
		}
		p.next()
		right, err := nextFn()
		if err != nil {
			return nil, err
		}
		left, err = p.allocNode(rxNode{kind: rxNodeBinary, op: k, left: left, right: right})
		if err != nil {
			return nil, err
		}
	}
}

func (p *rxParser) parseUnary() (*rxNode, error) {
	k := p.peek().kind
	if k == rxBang || k == rxMinus || k == rxPlus {
		p.next()
		if err := p.enterDepth(); err != nil {
			return nil, err
		}
		operand, err := p.parseUnary()
		p.leaveDepth()
		if err != nil {
			return nil, err
		}
		return p.allocNode(rxNode{kind: rxNodeUnary, op: k, right: operand})
	}
	return p.parsePrimary()
}

func (p *rxParser) parsePrimary() (*rxNode, error) {
	t := p.peek()
	switch t.kind {
	case rxNum:
		p.next()
		return p.allocNode(rxNode{kind: rxNodeLit, val: t.num})
	case rxStr:
		p.next()
		return p.allocNode(rxNode{kind: rxNodeLit, val: t.text})
	case rxBool:
		p.next()
		return p.allocNode(rxNode{kind: rxNodeLit, val: t.bval})
	case rxIdent:
		p.next()
		return p.allocNode(rxNode{kind: rxNodeRef, ref: t.text})
	case rxLParen:
		p.next()
		if err := p.enterDepth(); err != nil {
			return nil, err
		}
		inner, err := p.parseTernary()
		p.leaveDepth()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != rxRParen {
			return nil, fmt.Errorf("missing closing parenthesis ')'")
		}
		p.next()
		return inner, nil
	case rxEOF:
		return nil, fmt.Errorf("unexpected end of reactive expression")
	default:
		return nil, fmt.Errorf("unexpected token %q in reactive expression", t.text)
	}
}

// ExtractReactiveRefs parses expr and returns deduplicated, sorted referenced identifiers
// (such as "$doc.plate_1.well_count", "$state.volume", "$derived.total").
// It walks all branches of logical and ternary operators so dependency graphs and cycle
// detection observe every static dependency.
func ExtractReactiveRefs(expr string) ([]string, error) {
	root, err := parseReactive(expr)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	var walk func(n *rxNode)
	walk = func(n *rxNode) {
		if n == nil {
			return
		}
		switch n.kind {
		case rxNodeRef:
			seen[n.ref] = struct{}{}
		case rxNodeUnary:
			walk(n.right)
		case rxNodeBinary:
			walk(n.left)
			walk(n.right)
		case rxNodeTernary:
			walk(n.cond)
			walk(n.thenN)
			walk(n.elseN)
		}
	}
	walk(root)
	if len(seen) == 0 {
		return nil, nil
	}
	refs := make([]string, 0, len(seen))
	for k := range seen {
		refs = append(refs, k)
	}
	sort.Strings(refs)
	return refs, nil
}

// EvalReactive safely evaluates a pure, non-Turing-complete reactive expression against env.
// Returned values are strictly float64, string, or bool.
func EvalReactive(expr string, env map[string]any) (any, error) {
	root, err := parseReactive(expr)
	if err != nil {
		return nil, err
	}
	steps := 0
	return evalRxNode(root, env, &steps)
}

// EvalReactiveBool evaluates expr against env and requires a boolean result.
// Intended for reactive visibility, disabled, and constraint predicates.
func EvalReactiveBool(expr string, env map[string]any) (bool, error) {
	v, err := EvalReactive(expr, env)
	if err != nil {
		return false, err
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("reactive expression must evaluate to bool, got %T", v)
	}
	return b, nil
}

func lookupRxRef(env map[string]any, name string) (any, error) {
	if env == nil {
		return nil, fmt.Errorf("missing reactive ref %q", name)
	}
	if raw, ok := env[name]; ok {
		return normalizeRxValue(name, raw)
	}
	// Fallback traversal for nested map[string]any scopes (e.g. env["$state"]["volume"]).
	parts := strings.Split(name, ".")
	if len(parts) > 1 {
		var cur any = env
		for i, part := range parts {
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("missing reactive ref %q", name)
			}
			next, exists := m[part]
			if !exists {
				return nil, fmt.Errorf("missing reactive ref %q", name)
			}
			if i == len(parts)-1 {
				return normalizeRxValue(name, next)
			}
			cur = next
		}
	}
	return nil, fmt.Errorf("missing reactive ref %q", name)
}

func normalizeRxValue(name string, raw any) (any, error) {
	switch v := raw.(type) {
	case bool:
		return v, nil
	case string:
		return v, nil
	case float64:
		return checkFinite(name, v)
	case float32:
		return checkFinite(name, float64(v))
	case int:
		return float64(v), nil
	case int8:
		return float64(v), nil
	case int16:
		return float64(v), nil
	case int32:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case uint:
		return float64(v), nil
	case uint8:
		return float64(v), nil
	case uint16:
		return float64(v), nil
	case uint32:
		return float64(v), nil
	case uint64:
		return float64(v), nil
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return nil, fmt.Errorf("invalid numeric value for %q: %w", name, err)
		}
		return checkFinite(name, f)
	default:
		return nil, fmt.Errorf("unsupported value type %T for reactive ref %q", raw, name)
	}
}

func checkFinite(label string, f float64) (float64, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("non-finite numeric value for %s", label)
	}
	return f, nil
}

func rxOpName(op rxTokKind) string {
	switch op {
	case rxPlus:
		return "+"
	case rxMinus:
		return "-"
	case rxStar:
		return "*"
	case rxSlash:
		return "/"
	case rxBang:
		return "!"
	case rxEq:
		return "=="
	case rxNeq:
		return "!="
	case rxLt:
		return "<"
	case rxLe:
		return "<="
	case rxGt:
		return ">"
	case rxGe:
		return ">="
	case rxAnd:
		return "&&"
	case rxOr:
		return "||"
	default:
		return "?"
	}
}

func evalRxNode(n *rxNode, env map[string]any, steps *int) (any, error) {
	*steps++
	if *steps > MaxReactiveExprNodes {
		return nil, fmt.Errorf("reactive expression evaluation exceeded MaxReactiveExprNodes (%d)", MaxReactiveExprNodes)
	}
	switch n.kind {
	case rxNodeLit:
		return n.val, nil

	case rxNodeRef:
		return lookupRxRef(env, n.ref)

	case rxNodeUnary:
		rv, err := evalRxNode(n.right, env, steps)
		if err != nil {
			return nil, err
		}
		switch n.op {
		case rxBang:
			b, ok := rv.(bool)
			if !ok {
				return nil, fmt.Errorf("type mismatch: operator '!' expects bool, got %T", rv)
			}
			return !b, nil
		case rxMinus:
			f, ok := rv.(float64)
			if !ok {
				return nil, fmt.Errorf("type mismatch: unary '-' expects number, got %T", rv)
			}
			return -f, nil
		case rxPlus:
			f, ok := rv.(float64)
			if !ok {
				return nil, fmt.Errorf("type mismatch: unary '+' expects number, got %T", rv)
			}
			return f, nil
		default:
			return nil, fmt.Errorf("unsupported unary operator %q", rxOpName(n.op))
		}

	case rxNodeTernary:
		cv, err := evalRxNode(n.cond, env, steps)
		if err != nil {
			return nil, err
		}
		cb, ok := cv.(bool)
		if !ok {
			return nil, fmt.Errorf("type mismatch: ternary condition expects bool, got %T", cv)
		}
		if cb {
			return evalRxNode(n.thenN, env, steps)
		}
		return evalRxNode(n.elseN, env, steps)

	case rxNodeBinary:
		// Short-circuit logical operators.
		if n.op == rxAnd || n.op == rxOr {
			lv, err := evalRxNode(n.left, env, steps)
			if err != nil {
				return nil, err
			}
			lb, ok := lv.(bool)
			if !ok {
				return nil, fmt.Errorf("type mismatch: operator '%s' expects bool left operand, got %T", rxOpName(n.op), lv)
			}
			if n.op == rxAnd && !lb {
				return false, nil
			}
			if n.op == rxOr && lb {
				return true, nil
			}
			rv, err := evalRxNode(n.right, env, steps)
			if err != nil {
				return nil, err
			}
			rb, ok := rv.(bool)
			if !ok {
				return nil, fmt.Errorf("type mismatch: operator '%s' expects bool right operand, got %T", rxOpName(n.op), rv)
			}
			return rb, nil
		}

		lv, err := evalRxNode(n.left, env, steps)
		if err != nil {
			return nil, err
		}
		rv, err := evalRxNode(n.right, env, steps)
		if err != nil {
			return nil, err
		}

		switch n.op {
		case rxPlus:
			switch l := lv.(type) {
			case float64:
				r, ok := rv.(float64)
				if !ok {
					return nil, fmt.Errorf("type mismatch: cannot add %T and %T", lv, rv)
				}
				return checkFinite("expression result", l+r)
			case string:
				r, ok := rv.(string)
				if !ok {
					return nil, fmt.Errorf("type mismatch: cannot add %T and %T", lv, rv)
				}
				return l + r, nil
			default:
				return nil, fmt.Errorf("type mismatch: cannot add %T and %T", lv, rv)
			}

		case rxMinus, rxStar, rxSlash:
			l, lok := lv.(float64)
			r, rok := rv.(float64)
			if !lok || !rok {
				return nil, fmt.Errorf("type mismatch: operator '%s' expects numbers, got %T and %T", rxOpName(n.op), lv, rv)
			}
			switch n.op {
			case rxMinus:
				return checkFinite("expression result", l-r)
			case rxStar:
				return checkFinite("expression result", l*r)
			case rxSlash:
				if r == 0 {
					return nil, fmt.Errorf("division by zero")
				}
				return checkFinite("expression result", l/r)
			}

		case rxEq, rxNeq:
			var eq bool
			switch l := lv.(type) {
			case float64:
				r, ok := rv.(float64)
				if !ok {
					return nil, fmt.Errorf("type mismatch: cannot compare %T and %T with '%s'", lv, rv, rxOpName(n.op))
				}
				eq = l == r
			case string:
				r, ok := rv.(string)
				if !ok {
					return nil, fmt.Errorf("type mismatch: cannot compare %T and %T with '%s'", lv, rv, rxOpName(n.op))
				}
				eq = l == r
			case bool:
				r, ok := rv.(bool)
				if !ok {
					return nil, fmt.Errorf("type mismatch: cannot compare %T and %T with '%s'", lv, rv, rxOpName(n.op))
				}
				eq = l == r
			default:
				return nil, fmt.Errorf("type mismatch: cannot compare %T and %T with '%s'", lv, rv, rxOpName(n.op))
			}
			if n.op == rxNeq {
				return !eq, nil
			}
			return eq, nil

		case rxLt, rxLe, rxGt, rxGe:
			switch l := lv.(type) {
			case float64:
				r, ok := rv.(float64)
				if !ok {
					return nil, fmt.Errorf("type mismatch: cannot compare %T and %T with '%s'", lv, rv, rxOpName(n.op))
				}
				switch n.op {
				case rxLt:
					return l < r, nil
				case rxLe:
					return l <= r, nil
				case rxGt:
					return l > r, nil
				case rxGe:
					return l >= r, nil
				}
			case string:
				r, ok := rv.(string)
				if !ok {
					return nil, fmt.Errorf("type mismatch: cannot compare %T and %T with '%s'", lv, rv, rxOpName(n.op))
				}
				switch n.op {
				case rxLt:
					return l < r, nil
				case rxLe:
					return l <= r, nil
				case rxGt:
					return l > r, nil
				case rxGe:
					return l >= r, nil
				}
			default:
				return nil, fmt.Errorf("type mismatch: cannot compare %T and %T with '%s'", lv, rv, rxOpName(n.op))
			}
		}

		return nil, fmt.Errorf("unsupported binary operator %q", rxOpName(n.op))
	default:
		return nil, fmt.Errorf("invalid reactive AST node")
	}
}
