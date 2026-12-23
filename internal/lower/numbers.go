package lower

import (
	"go/ast"
	"go/token"
	"math"
	"strings"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The library functions and values for numbers (WSL-T-0025) lower to
// package math where Go's function gives JavaScript's result, and to the
// functions of rtsrc/rt/number.go and math.go elsewhere:
//
//	String(x)                  rt.NumberToString(x), rt.BoolToString(b), s, rt.AnyToString(m)
//	n.toString()               rt.NumberToString(n)    (b.toString(): rt.BoolToString(b))
//	n.toFixed(d)               rt.ToFixed(n, d)        (d omitted: 0)
//	Number(s)                  rt.StringToNumber(s)    (Number(b): rt.BoolToNumber(b))
//	parseInt(s, r)             rt.ParseInt(s, r)       (r omitted: 0; Number.parseInt alike)
//	parseFloat(s)              rt.ParseFloat(s)
//	isNaN(x), Number.isNaN(x)  rt.IsNaN(x)             (and IsFinite, IsInteger, IsSafeInteger)
//	Math.floor(x)              math.Floor(x)           (and Ceil, Trunc, Abs, Sqrt)
//	Math.round(x)              rt.MathRound(x)         (and MathSign, MathRandom)
//	Math.pow(x, y)             rt.Pow(x, y)            (the same operation as x ** y)
//	Math.max(a, ...xs)         rt.MathMax(rt.Concat([]float64{a}, xs.Spread())...)  (and MathMin, MathHypot)
//	Math.PI                    rt.Num(math.Pi)         (and the other constants)
//	Number.MAX_VALUE           math.MaxFloat64         (and the other constants)
//	NaN, Infinity              math.NaN(), math.Inf(1)
//
// The irrational constants of Math are rt.Num of Go's constants, which round
// to V8's doubles: as untyped constants they would take part in Go's exact
// constant arithmetic. The constants of Number are exact doubles and stay
// Go constants. A conversion that returns its operand (Number(n) of a
// number, String(s) of a string) wraps it in rt.Num or rt.Val unless it is a
// literal, so that its read keeps its order (see operands).

// mathFuncs are the Math functions that are Go's math functions.
var mathFuncs = map[string]string{"abs": "Abs", "ceil": "Ceil", "floor": "Floor", "sqrt": "Sqrt", "trunc": "Trunc"}

// rtMathFuncs are the Math functions that are runtime functions.
var rtMathFuncs = map[string]string{
	"round": "MathRound", "sign": "MathSign", "pow": "Pow", "random": "MathRandom",
	"min": "MathMin", "max": "MathMax", "hypot": "MathHypot",
}

// numberPredicates are the runtime functions of the predicates of Number,
// and of the global isNaN and isFinite.
var numberPredicates = map[string]string{"isNaN": "IsNaN", "isFinite": "IsFinite", "isInteger": "IsInteger", "isSafeInteger": "IsSafeInteger"}

// libraryGlobal returns the name of the library global that n refers to, if
// n is an identifier that the program does not declare.
func (l *lowerer) libraryGlobal(n *tsast.Node) (string, bool) {
	if !tsast.IsIdentifier(n) {
		return "", false
	}
	if _, declared := l.a.decls[l.c.SymbolAtLocation(n)]; declared {
		return "", false
	}
	return n.Text(), true
}

// globalValue lowers a reference to the global NaN or Infinity.
func (l *lowerer) globalValue(name string) (value, bool) {
	switch name {
	case "NaN":
		return value{x: l.mathCall("NaN"), rep: typemap.Float64, pure: true}, true
	case "Infinity":
		x, _ := l.numLiteral(math.Inf(1))
		return value{x: x, rep: typemap.Float64, pure: true}, true
	}
	return value{}, false
}

// libraryConstant lowers the member access n if it is a constant of Math
// or Number.
func (l *lowerer) libraryConstant(n *tsast.Node) (value, bool) {
	g, ok := l.libraryGlobal(skipParens(n.Expression()))
	if !ok {
		return value{}, false
	}
	member := n.Name().Text()
	num := func(v float64) (value, bool) {
		x, k := l.numLiteral(v)
		return value{x: x, rep: typemap.Float64, k: k, pure: true}, true
	}
	exact := func(name string, v float64) (value, bool) { // an exact double, a Go constant
		l.usesMath = true
		return value{x: &ast.SelectorExpr{X: ident("math"), Sel: ident(name)}, rep: typemap.Float64, k: newNumConst(v), pure: true}, true
	}
	rounded := func(x ast.Expr) (value, bool) { // a Go constant rounded to a double
		l.usesMath = true
		return value{x: rtCall("Num", x), rep: typemap.Float64, pure: true}, true
	}
	mathConst := func(name string) ast.Expr { return &ast.SelectorExpr{X: ident("math"), Sel: ident(name)} }
	switch g + "." + member {
	case "Math.PI":
		return rounded(mathConst("Pi"))
	case "Math.E":
		return rounded(mathConst("E"))
	case "Math.LN2":
		return rounded(mathConst("Ln2"))
	case "Math.LN10":
		return rounded(mathConst("Ln10"))
	case "Math.LOG2E":
		return rounded(mathConst("Log2E"))
	case "Math.LOG10E":
		return rounded(mathConst("Log10E"))
	case "Math.SQRT2":
		return rounded(mathConst("Sqrt2"))
	case "Math.SQRT1_2":
		return rounded(binary(mathConst("Sqrt2"), token.QUO, intLit(2)))
	case "Number.MAX_SAFE_INTEGER":
		return num(1<<53 - 1)
	case "Number.MIN_SAFE_INTEGER":
		return num(-(1<<53 - 1))
	case "Number.EPSILON":
		return num(0x1p-52)
	case "Number.MAX_VALUE":
		return exact("MaxFloat64", math.MaxFloat64)
	case "Number.MIN_VALUE":
		return exact("SmallestNonzeroFloat64", math.SmallestNonzeroFloat64)
	case "Number.POSITIVE_INFINITY":
		return num(math.Inf(1))
	case "Number.NEGATIVE_INFINITY":
		return num(math.Inf(-1))
	case "Number.NaN":
		return l.globalValue("NaN")
	}
	return value{}, false
}

// numberLibraryCall lowers the call n if it is a call of a library function
// for numbers: a global (String, Number, parseInt, parseFloat, isNaN,
// isFinite), a function of Math or Number, or toString or toFixed on a
// number or a boolean. The arguments are evaluated left to right, after the
// receiver of a method (see operands).
func (l *lowerer) numberLibraryCall(n, callee *tsast.Node, args []*tsast.Node) (value, bool) {
	name := ""
	var recv *tsast.Node // the receiver of toString and toFixed
	switch {
	case tsast.IsIdentifier(callee):
		g, ok := l.libraryGlobal(callee)
		if !ok {
			return value{}, false
		}
		name = g
	case callee.Kind == tsast.KindPropertyAccessExpression:
		member := callee.Name().Text()
		r := skipParens(callee.Expression())
		if g, ok := l.libraryGlobal(r); ok && (g == "Math" || g == "Number") {
			name = g + "." + member
			break
		}
		switch k := l.baseKind(r); {
		case k == tsc.KindNumber && (member == "toString" || member == "toFixed"),
			k == tsc.KindBoolean && member == "toString":
			name, recv = member, r
		default:
			return value{}, false
		}
	default:
		return value{}, false
	}

	nodes := args
	if recv != nil {
		nodes = append([]*tsast.Node{recv}, args...)
	}
	spread := make([]bool, len(nodes))
	vals := l.operands(nodes, func(i int, e *tsast.Node) value {
		switch {
		case e.Kind == tsast.KindSpreadElement:
			spread[i] = true
			return l.spreadElems(e, typemap.Float64)
		case name == "toFixed" && i == 1, (name == "parseInt" || name == "Number.parseInt") && i == 1:
			return l.optionalNumber(e)
		case name == "String" && l.staleRef(e) != nil:
			return l.stringFrom(l.open(e), e)
		case name == "Number" && l.staleRef(e) != nil:
			return l.number(e)
		case name == "String" || name == "Number" || recv != nil:
			return l.expr(e) // a number, a string or a boolean
		case strings.HasSuffix(name, "parseInt") || strings.HasSuffix(name, "parseFloat"):
			return l.slot(e, typemap.String)
		}
		return l.slot(e, typemap.Float64)
	})
	xs := func() []ast.Expr {
		out := make([]ast.Expr, len(vals))
		for i, v := range vals {
			out[i] = v.x
		}
		return out
	}
	num := func(x ast.Expr) (value, bool) { return value{x: x, rep: typemap.Float64}, true }
	boolean := func(x ast.Expr) (value, bool) { return value{x: x, rep: typemap.Bool}, true }
	str := func(x ast.Expr) (value, bool) { return value{x: x, rep: typemap.String}, true }

	switch name {
	case "String":
		if len(vals) == 0 {
			return value{x: strLit(""), rep: typemap.String, pure: true}, true
		}
		return l.stringOf(vals[0], args[0]), true
	case "Number":
		if len(vals) == 0 {
			x, k := l.numLiteral(0)
			return value{x: x, rep: typemap.Float64, k: k, pure: true}, true
		}
		return l.numberOf(vals[0], args[0]), true
	case "parseInt", "Number.parseInt":
		x := xs()
		if len(x) == 1 {
			x = append(x, intLit(0))
		}
		return num(rtCall("ParseInt", x...))
	case "parseFloat", "Number.parseFloat":
		return num(rtCall("ParseFloat", xs()...))
	case "isNaN", "isFinite", "Number.isNaN", "Number.isFinite", "Number.isInteger", "Number.isSafeInteger":
		_, fn, found := strings.Cut(name, ".")
		if !found {
			fn = name
		}
		return boolean(rtCall(numberPredicates[fn], xs()...))
	case "toString":
		if vals[0].rep.Kind() == typemap.KindBool {
			return str(rtCall("BoolToString", vals[0].x))
		}
		return str(rtCall("NumberToString", vals[0].x))
	case "toFixed":
		x := xs()
		if len(x) == 1 {
			x = append(x, intLit(0))
		}
		return str(rtCall("ToFixed", x...))
	}
	member := name[len("Math."):]
	if fn := mathFuncs[member]; fn != "" {
		return num(l.mathCall(fn, xs()...))
	}
	switch member {
	case "min", "max", "hypot":
		elems, ellipsis := l.elements(vals, spread, ident("float64"), nil)
		call := rtCall(rtMathFuncs[member], elems...)
		if ellipsis {
			call.Ellipsis = 1
		}
		return num(call)
	}
	if fn := rtMathFuncs[member]; fn != "" {
		return num(rtCall(fn, xs()...))
	}
	l.internal(n, "unexpected library function '%s'", name)
	return bad(typemap.Float64), true
}

// optionalNumber lowers e, an optional numeric argument (the radix of
// parseInt, the digits of toFixed), for which undefined is the same as 0:
// the literal undefined becomes 0 and a number | undefined x.ValueOr(0).
func (l *lowerer) optionalNumber(e *tsast.Node) value {
	if l.staleRef(e) != nil {
		return l.number(e) // NaN counts as 0 too
	}
	v := l.expr(e)
	switch v.rep.Kind() {
	case typemap.KindUndefined:
		return value{x: intLit(0), rep: typemap.Float64, pure: true}
	case typemap.KindOpt:
		return value{x: methodCall(v.x, "ValueOr", intLit(0)), rep: typemap.Float64}
	}
	return l.convert(v, typemap.Float64, e)
}

// stringOf converts v, the lowered number, string, boolean or mixed union e, to a string
// as String(x) does. A string is itself; one that is not a literal is
// wrapped in rt.Val, so that its read keeps its place in the order of
// evaluation, as a call (see operands).
func (l *lowerer) stringOf(v value, e *tsast.Node) value {
	switch v.rep.Kind() {
	case typemap.KindString:
		if _, lit := v.x.(*ast.BasicLit); lit {
			return v
		}
		return value{x: rtCall("Val", v.x), rep: typemap.String, pure: v.pure}
	case typemap.KindFloat64:
		return value{x: rtCall("NumberToString", v.x), rep: typemap.String}
	case typemap.KindBool:
		return value{x: rtCall("BoolToString", v.x), rep: typemap.String}
	case typemap.KindMixed:
		return value{x: rtCall("AnyToString", v.x), rep: typemap.String}
	}
	l.internal(e, "String of a value of representation %s", v.rep)
	return bad(typemap.String)
}

// numberOf converts v, the lowered number, string, boolean or mixed union e, to a number
// as Number(x) does. A number is itself; one that is not a constant is
// wrapped in rt.Num (see stringOf).
func (l *lowerer) numberOf(v value, e *tsast.Node) value {
	switch v.rep.Kind() {
	case typemap.KindFloat64:
		if v.k != nil {
			return v
		}
		return value{x: rtCall("Num", v.x), rep: typemap.Float64, pure: v.pure}
	case typemap.KindString:
		return value{x: rtCall("StringToNumber", v.x), rep: typemap.Float64}
	case typemap.KindBool:
		return value{x: rtCall("BoolToNumber", v.x), rep: typemap.Float64}
	case typemap.KindMixed:
		return value{x: rtCall("AnyToNumber", v.x), rep: typemap.Float64}
	}
	l.internal(e, "Number of a value of representation %s", v.rep)
	return bad(typemap.Float64)
}
