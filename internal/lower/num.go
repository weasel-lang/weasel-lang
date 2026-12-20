package lower

import (
	"errors"
	"go/ast"
	"go/token"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Numbers and Go constant expressions.
//
// Go evaluates an expression whose operands are all constants at compile
// time, exactly (with arbitrary precision), and rejects division by a zero
// constant and constants that overflow float64; it has no negative zero
// constant. JavaScript evaluates every operation on doubles, rounding each
// step. A JavaScript operation on literals therefore must not become a Go
// constant expression unless the two agree.
//
// The scheme: every numeric literal is emitted as the Go literal of its double
// value (so 0.1 is the constant 0.1, which rounds to the same double), and
// lowering tracks which Go expressions are constants (numConst). An operation
// on two constants stays a Go constant expression only where Go's exact
// result is provably the double JavaScript computes:
//
//   - +, - and * on integers, and / on integers that divide exactly, when the
//     result is an integer of magnitude below 2^53 and not negative zero;
//   - comparisons and equality, which compare exactly; the operands are
//     integers or single literals, whose Go values are their doubles' values
//     or round to them in the same order;
//   - unary minus, except on zero (its result would be negative zero).
//
// Otherwise the left operand is wrapped in rt.Num, an identity function Go
// does not fold, so the operation happens at run time on float64 values,
// exactly as in JavaScript: 0.1 + 0.2 becomes rt.Num(0.1) + 0.2, 1 / 0
// becomes rt.Num(1) / 0, and -0 becomes -rt.Num(0). A literal that is not a
// finite double (1e400) becomes math.Inf(1). Readable constant arithmetic
// such as 24 * 60 * 60 stays as it is.
//
// A constant also needs a type where Go would otherwise give it a default
// type other than float64: x := 1 would declare an int, and 1 passed to
// rt.ConsoleLog(...any) would be an int. Lowering writes var x float64 = 1
// for a declaration, and 1.0 (or float64(e) for a constant expression) where
// the value goes into an interface (see floatTyped).

// maxExactInt is 2^53: integers of smaller magnitude are exact doubles, and
// Go's exact integer arithmetic on them agrees with float64 arithmetic as
// long as the result stays below it.
const maxExactInt = 1 << 53

// numConst describes a Go untyped numeric constant expression: the
// JavaScript value it stands for, which its Go value rounds to.
type numConst struct {
	v float64
	// isInt reports that v is an integer of magnitude below 2^53, which Go
	// represents exactly.
	isInt bool
}

func newNumConst(v float64) *numConst {
	return &numConst{v: v, isInt: v == math.Trunc(v) && math.Abs(v) < maxExactInt}
}

// parseNumber returns the double value of a JavaScript numeric literal's
// text: decimal (with exponent, leading or trailing point), or binary, octal
// or hexadecimal integer, with optional '_' separators. A value too large
// for a double is ±Inf, as in JavaScript.
func parseNumber(text string) (float64, error) {
	s := strings.ReplaceAll(text, "_", "")
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			n, ok := new(big.Int).SetString(s[2:], base)
			if !ok {
				return 0, errors.New("malformed integer literal " + text)
			}
			f, _ := new(big.Float).SetInt(n).Float64()
			return f, nil
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, err
	}
	return f, nil
}

// numLiteral returns the Go expression for the double v, and whether it is
// a constant: a literal (negated for a negative v), math.Inf for an
// infinity, and -rt.Num(0) for negative zero. v must not be NaN.
func (l *lowerer) numLiteral(v float64) (ast.Expr, *numConst) {
	switch {
	case math.IsInf(v, 0):
		sign := "1"
		if v < 0 {
			sign = "-1"
		}
		return l.mathCall("Inf", &ast.BasicLit{Kind: token.INT, Value: sign}), nil
	case v == 0 && math.Signbit(v):
		return unary(token.SUB, rtCall("Num", &ast.BasicLit{Kind: token.INT, Value: "0"})), nil
	}
	k := newNumConst(v)
	var lit *ast.BasicLit
	if v == math.Trunc(v) && math.Abs(v) < 1e21 {
		lit = &ast.BasicLit{Kind: token.INT, Value: strconv.FormatFloat(math.Abs(v), 'f', -1, 64)}
	} else {
		text := strconv.FormatFloat(math.Abs(v), 'g', -1, 64)
		lit = &ast.BasicLit{Kind: token.FLOAT, Value: text}
		if !strings.ContainsAny(text, ".e") {
			lit.Kind = token.INT // a large integer, such as 1e21 printed in full
		}
	}
	if v < 0 {
		return unary(token.SUB, lit), k
	}
	return lit, k
}

// foldBinary decides whether the operation op on the constants x and y may
// stay a Go constant expression, and returns its constant if so. For a
// comparison the result is a boolean constant, for which the returned
// numConst is nil and ok is true.
func foldBinary(op token.Token, x, y *numConst) (k *numConst, ok bool) {
	switch op {
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		return nil, true
	}
	if !x.isInt || !y.isInt {
		return nil, false
	}
	var r float64
	switch op {
	case token.ADD:
		r = x.v + y.v
	case token.SUB:
		r = x.v - y.v
	case token.MUL:
		r = x.v * y.v
	case token.QUO:
		if y.v == 0 {
			return nil, false
		}
		r = x.v / y.v
	default:
		return nil, false
	}
	k = newNumConst(r)
	if !k.isInt || (r == 0 && math.Signbit(r)) {
		return nil, false
	}
	if op == token.QUO && r*y.v != x.v {
		return nil, false // not an exact division (Go divides integer constants truncating)
	}
	return k, true
}

// floatTyped returns the Go expression of a number for a place without a
// numeric type, such as an argument of rt.ConsoleLog(...any), where an
// untyped constant would get a default type: a literal is written as a
// floating-point literal (1.0), and another constant expression is converted
// with float64(…). A value that is not a constant is returned as it is.
func floatTyped(x ast.Expr, k *numConst) ast.Expr {
	if k == nil {
		return x
	}
	switch e := x.(type) {
	case *ast.BasicLit:
		return floatLit(e)
	case *ast.UnaryExpr:
		if lit, ok := e.X.(*ast.BasicLit); ok && e.Op == token.SUB {
			return &ast.UnaryExpr{Op: token.SUB, X: floatLit(lit)}
		}
	}
	return &ast.CallExpr{Fun: ident("float64"), Args: []ast.Expr{x}}
}

// floatLit returns lit as a floating-point literal: 1 becomes 1.0.
func floatLit(lit *ast.BasicLit) *ast.BasicLit {
	if lit.Kind == token.FLOAT {
		return lit
	}
	return &ast.BasicLit{Kind: token.FLOAT, Value: lit.Value + ".0"}
}

// toUint32 is ECMAScript's ToUint32 of a constant, computed at compile time
// exactly as rt.ToUint32 computes it at run time.
func toUint32(f float64) uint32 {
	if f != f || math.IsInf(f, 0) {
		return 0
	}
	t := math.Trunc(f)
	if t >= 0 && t < 1<<32 {
		return uint32(t)
	}
	if t < 0 && t >= -(1<<31) {
		return uint32(int32(t))
	}
	m := math.Mod(t, 1<<32) // exact
	if m < 0 {
		m += 1 << 32
	}
	return uint32(m)
}

// toInt32 is ECMAScript's ToInt32 of a constant (see toUint32).
func toInt32(f float64) int32 { return int32(toUint32(f)) }

// foldBitwise returns the bitwise or shift operation op on the constants x
// and y, as JavaScript computes it (see lowerer.bitwise); unsigned selects
// >>> for token.SHR.
func foldBitwise(op token.Token, unsigned bool, x, y float64) float64 {
	count := toUint32(y) & 31
	switch op {
	case token.AND:
		return float64(toInt32(x) & toInt32(y))
	case token.OR:
		return float64(toInt32(x) | toInt32(y))
	case token.XOR:
		return float64(toInt32(x) ^ toInt32(y))
	case token.SHL:
		return float64(toInt32(x) << count)
	case token.SHR:
		if unsigned {
			return float64(toUint32(x) >> count)
		}
		return float64(toInt32(x) >> count)
	}
	panic("foldBitwise: unexpected operator " + op.String())
}

// intLit returns the Go literal of the integer v, negated if negative.
func intLit(v int64) ast.Expr {
	lit := &ast.BasicLit{Kind: token.INT, Value: strconv.FormatInt(max(v, -v), 10)}
	if v < 0 {
		return unary(token.SUB, lit)
	}
	return lit
}
