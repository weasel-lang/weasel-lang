package lower

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// expr lowers an expression.
func (l *lowerer) expr(n *tsast.Node) value {
	if v, ok := l.bound[n]; ok {
		return v // the receiver of a '?.' (see chain.go)
	}
	if r := l.staleRef(n); r == n && r != nil {
		return l.staleExpr(n)
	}
	if isChainLink(n) && !l.chains[chainTop(n)] {
		return l.optionalChain(n)
	}
	switch n.Kind {
	case tsast.KindParenthesizedExpression, tsast.KindAsExpression: // 'as const' only
		return l.expr(n.Expression())
	case tsast.KindNumericLiteral:
		f, err := parseNumber(n.Text())
		if err != nil {
			l.internal(n, "%v", err)
			return bad(typemap.Float64)
		}
		x, k := l.numLiteral(f)
		return value{x: x, rep: typemap.Float64, k: k, pure: true}
	case tsast.KindStringLiteral, tsast.KindNoSubstitutionTemplateLiteral:
		return value{x: quote(n.Text()), rep: typemap.String, pure: true}
	case tsast.KindTrueKeyword:
		return value{x: ident("true"), rep: typemap.Bool, pure: true}
	case tsast.KindFalseKeyword:
		return value{x: ident("false"), rep: typemap.Bool, pure: true}
	case tsast.KindNullKeyword:
		return value{rep: typemap.Null, pure: true}
	case tsast.KindIdentifier:
		return l.reference(n)
	case tsast.KindTemplateExpression:
		return l.concat(n)
	case tsast.KindBinaryExpression:
		return l.binaryExpr(n)
	case tsast.KindPrefixUnaryExpression:
		return l.prefix(n)
	case tsast.KindPostfixUnaryExpression:
		return l.incExpr(n)
	case tsast.KindCallExpression:
		v := l.call(n)
		if l.typeAt(n).Kind() == tsc.KindNever {
			v.never = true
		}
		return v
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression:
		if l.typeAt(n).Kind() == tsc.KindNever {
			return l.neverValue() // as a variable narrowed to never: see referenceTo
		}
		if n.Kind == tsast.KindPropertyAccessExpression {
			return l.property(n)
		}
		return l.elementRead(n)
	case tsast.KindArrayLiteralExpression:
		return l.arrayLiteral(n)
	case tsast.KindObjectLiteralExpression:
		if info := l.lits[n]; info != nil {
			return l.ifaceLiteral(n, info)
		}
		if rep := l.literalRepOf(n); rep.Kind() == typemap.KindDict {
			return l.dictLiteral(n, rep)
		}
		if hasSpreadAssignment(n) {
			return l.spreadLiteral(n)
		}
		return l.objectLiteral(n)
	case tsast.KindArrowFunction:
		return l.arrowFunction(n)
	case tsast.KindConditionalExpression:
		return l.conditional(n)
	case tsast.KindNewExpression:
		if info, ok := l.classOfIdent(n.Expression()); ok {
			return l.newClassObject(n, info)
		}
		if _, ok := l.collectionName(n); ok {
			return l.newCollection(n)
		}
		return l.newError(n)
	case tsast.KindThisKeyword:
		return l.thisValue(n)
	case tsast.KindSuperKeyword:
		return l.superValue(n)
	case tsast.KindTypeOfExpression:
		return l.typeofExpr(n)
	case tsast.KindDeleteExpression:
		return l.deleteExpr(n)
	}
	l.internal(n, "unexpected expression %s", describeKind(n))
	return bad(typemap.Float64)
}

// arrowFunction lowers an arrow function to a function literal. Its Go
// signature is its own, unless the function type it is written for (its
// contextual type, such as the parameter type of the function it is passed
// to) has more parameters or no result, as TypeScript allows: then the
// literal gets that signature directly, ignores the extra parameters and
// drops its result, so that it needs no adapter.
func (l *lowerer) arrowFunction(n *tsast.Node) value {
	sig := l.signature(n)
	if ctx := l.c.ContextualType(n); !ctx.IsZero() {
		if want, err := l.m.Of(ctx); err == nil && present(want).Kind() == typemap.KindFunc && fitsAs(sig, present(want)) {
			sig = present(want)
		}
	}
	typ, body := l.functionAs(n, sig)
	return value{x: &ast.FuncLit{Type: typ, Body: body}, rep: sig}
}

// present returns the representation of the value of r when it is present:
// the element of an rt.Nullish, else r. A function or array literal written
// for a slot of type R | null | undefined is lowered as an R.
func present(r typemap.Rep) typemap.Rep {
	if r.Kind() == typemap.KindNullish {
		return r.Elem()
	}
	return r
}

// fitsAs reports whether a function literal with the signature own can be
// lowered with the signature want instead: want has own's parameters and
// maybe more, which fit own's, and own's result, or one of the same Go type,
// to which each return statement converts its value, or none. A rest
// parameter must be one in both, at the same position; one that only want has
// must come after own's parameters.
func fitsAs(own, want typemap.Rep) bool {
	op, wp := own.Params(), want.Params()
	switch {
	case len(wp) < len(op),
		own.HasRest() && (!want.HasRest() || len(wp) != len(op)),
		want.HasRest() && !own.HasRest() && len(wp) == len(op):
		return false
	}
	for i := range op {
		if !fitsParam(want, i, op[i]) {
			return false
		}
	}
	return want.Result().Like(own.Result()) || want.Result().Kind() == typemap.KindVoid
}

// reference lowers a reference to a variable, parameter or function (or to
// undefined, NaN or Infinity). The Go variable has the representation of the declared type;
// the reference converts it to the type the checker has narrowed it to at
// this point (Rule 0 of WSL-A-0003), such as x.Value() for a number | undefined
// narrowed to number. A reference narrowed to undefined, null or
// null | undefined keeps the declared representation (an empty rt.Opt, nil,
// or an absent rt.Nullish). A reference that may run before
// the variable's declaration is checked (see tdz.go).
func (l *lowerer) reference(id *tsast.Node) value {
	return l.referenceTo(l.c.SymbolAtLocation(id), id)
}

// referenceTo lowers the reference id to the symbol s, as reference does:
// for the name of a shorthand property assignment ({ x }), s is the
// variable it reads, not the property it declares.
func (l *lowerer) referenceTo(s tsc.Symbol, id *tsast.Node) value {
	if _, ok := l.a.decls[s]; !ok {
		if id.Text() == "undefined" {
			return value{rep: typemap.Undefined, pure: true}
		}
		if v, ok := l.globalValue(id.Text()); ok {
			return v
		}
		l.internal(id, "a reference to '%s', which the program does not declare", id.Text())
		return bad(typemap.Float64)
	}
	if l.a.tdz.early[id] && isNeverVar(l.c, s) {
		// It never gets a value: every access comes early.
		return value{x: rtCall("CheckTDZ", ident("false"), strLit(id.Text())), rep: typemap.Void, never: true}
	}
	if l.typeAt(id).Kind() == tsc.KindNever {
		return l.neverValue()
	}
	var x ast.Expr = ident(l.nameOf(s, id))
	pure := true
	if flag := l.tdzFlag(s, id); flag != "" {
		x, pure = tdzCheck(x, flag, id), false
	}
	declared := l.declaredRep(s, id)
	if l.unnarrowed[id] && l.mayBeUnset(s) {
		return value{x: x, rep: declared, pure: pure}
	}
	narrowed := l.valueRepOf(l.typeAt(id), id)
	if isAbsentRep(narrowed) {
		return value{x: x, rep: declared, pure: pure}
	}
	conv, ok := typemap.Convert(declared, narrowed)
	if !ok {
		// A B | null | undefined (an rt.Nullish) narrowed to a subclass of
		// B, or an Error | null | undefined to a subclass of Error.
		if v, ok := l.convertNarrowed(value{x: x, rep: declared, pure: pure}, narrowed, id); ok {
			return v
		}
		l.internal(id, "no conversion from the declared %s to the narrowed %s", declared, narrowed)
		return bad(narrowed)
	}
	return value{x: conv.Apply(x, narrowed), rep: narrowed, pure: pure}
}

// convertNarrowed converts v, a reference to a variable, property or
// element, to the representation of the type the checker has narrowed it to,
// where typemap.Convert does not: a class, an error, a behavioural interface
// or a union of object types narrowed to one of its own.
func (l *lowerer) convertNarrowed(v value, narrowed typemap.Rep, n *tsast.Node) (value, bool) {
	for _, conv := range []func(value, typemap.Rep, *tsast.Node) (value, bool){l.convertClass, l.convertError, l.convertIface, l.convertUnion} {
		if w, ok := conv(v, narrowed, n); ok {
			return w, true
		}
	}
	return value{}, false
}

// convert converts v to the representation of the slot it flows into: a
// variable, parameter, result, element or operand of representation to.
func (l *lowerer) convert(v value, to typemap.Rep, node *tsast.Node) value {
	if v.stale != nil {
		return l.fit(v, to, node)
	}
	v = refit(v, to)
	if v.rep.Equal(to) {
		return v
	}
	if v.k != nil && isMixed(to) {
		// An untyped constant would not be a float64 in an any.
		v.x = floatTyped(v.x, v.k)
	}
	if v.never && to.HasGoType() {
		// A call that never returns, where a value is expected:
		// func() T { f(); panic("unreachable") }().
		return value{x: iife(l.goType(to, node), l.neverStmts(v, node)...), rep: to}
	}
	conv, ok := typemap.Convert(v.rep, to)
	if !ok {
		if present(v.rep).Like(present(to)) {
			l.aliasRule5(node, v.rep, to)
			return bad(to)
		}
		if v.rep.Kind() == typemap.KindFunc && to.Kind() == typemap.KindFunc {
			return l.adapt(v, to, node)
		}
		if w, ok := l.convertClass(v, to, node); ok {
			return w
		}
		if w, ok := l.convertError(v, to, node); ok {
			return w
		}
		if w, ok := l.convertIface(v, to, node); ok {
			return w
		}
		if w, ok := l.convertUnion(v, to, node); ok {
			return w
		}
		if involvesShape(to) || involvesShape(v.rep) || involvesCollection(to) || involvesCollection(v.rep) {
			l.rule5(node, v.rep, to)
			return bad(to)
		}
		if present(v.rep).Kind() == typemap.KindArray && present(to).Kind() == typemap.KindArray {
			src, dst := l.typeTexts(node)
			l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: the elements of the two arrays have different Go representations, and weasel-ts does not copy an array silently, as the two would no longer be the same value (WSL-A-0003 rule 5). Give the array the type it is used with from the start, or build a new one, as in '[...xs]'.", src, dst)
			return bad(to)
		}
		l.internal(node, "no conversion from %s to %s", v.rep, to)
		return bad(to)
	}
	if (conv == typemap.NoneOf || conv == typemap.Nil || conv == typemap.NullishNull || conv == typemap.NullishUndefined) && !v.pure {
		l.internal(node, "a value converted to undefined has effects")
	}
	return value{x: conv.Apply(v.x, to), rep: to, pure: v.pure}
}

// operands lowers the operands of one operation (the operands of a binary
// operator, a callee and its arguments, the elements of an array literal,
// the parts of a string concatenation) with lower, in JavaScript's order of
// evaluation, left to right.
//
// Go evaluates the calls in an expression from left to right, but not the
// variable reads between them: in x + f(), gc reads x after calling f. So an
// operand that reads a variable outside a call (analysis.readsUnordered),
// followed by an operand that may assign that variable (analysis.mayWrite),
// is pinned: wrapped in an identity call (rt.Num or rt.Val), which Go
// evaluates in order. This is rare: it needs a later operand that assigns
// the variable or calls a function that does.
func (l *lowerer) operands(nodes []*tsast.Node, lower func(i int, n *tsast.Node) value) []value {
	later := make([]map[tsc.Symbol]bool, len(nodes))
	acc := map[tsc.Symbol]bool{}
	for i := len(nodes) - 1; i >= 0; i-- {
		later[i] = acc
		if i > 0 {
			acc = union(acc, l.a.mayWrite(nodes[i]))
		}
	}
	vals := make([]value, len(nodes))
	for i, n := range nodes {
		v := lower(i, n)
		if len(later[i]) > 0 && intersects(l.a.readsUnordered(n), later[i]) {
			v = l.pin(v)
		}
		vals[i] = v
	}
	return vals
}

// readsOutsideCall reports whether the Go expression x reads a variable
// other than as part of a call (an argument, a receiver), whose evaluation
// Go orders with the other calls. A conversion such as float64(x * y), any(x)
// or Shape(x) looks like a call but is not one: Go may read its operand
// after a later call (see isConversion).
func (l *lowerer) readsOutsideCall(x ast.Expr) bool {
	found := false
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if l.isConversion(n) {
				for _, arg := range n.Args {
					ast.Inspect(arg, visit)
				}
			}
			return false
		case *ast.FuncLit:
			return false
		case *ast.Ident:
			switch n.Name {
			case "true", "false", "nil", "_":
			default:
				found = true
			}
		}
		return !found
	}
	ast.Inspect(x, visit)
	return found
}

// isConversion reports whether the Go expression call is not a function
// call but a conversion T(x), or a call of a Go builtin such as len(x), which
// Go need not order with the calls around it either. The callee says so
// itself, whatever code built it: it is type syntax, a predeclared name, or
// the name of a type that the program's types map to. No function has such a
// name: package names gives a program's own function any or Shape another one
// (any_, Shape_2). TestConversions checks the answer against the types that
// the generated code declares.
func (l *lowerer) isConversion(call *ast.CallExpr) bool {
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return types.Universe.Lookup(fun.Name) != nil || l.m.IsTypeName(fun.Name)
	case *ast.StarExpr, *ast.ArrayType, *ast.MapType, *ast.FuncType, *ast.InterfaceType:
		return true
	}
	return false
}

func union(a, b map[tsc.Symbol]bool) map[tsc.Symbol]bool {
	if len(b) == 0 {
		return a
	}
	out := make(map[tsc.Symbol]bool, len(a)+len(b))
	for s := range a {
		out[s] = true
	}
	for s := range b {
		out[s] = true
	}
	return out
}

func intersects(a, b map[tsc.Symbol]bool) bool {
	for s := range a {
		if b[s] {
			return true
		}
	}
	return false
}

// pin wraps v in an identity call so that Go evaluates it in order with
// the calls around it (see operands), unless its Go expression reads no
// variable outside a call.
func (l *lowerer) pin(v value) value {
	if v.k != nil || v.x == nil || !l.readsOutsideCall(v.x) {
		return v
	}
	if v.rep.Kind() == typemap.KindFloat64 {
		v.x = rtCall("Num", v.x)
	} else {
		v.x = rtCall("Val", v.x)
	}
	return v
}

// --- Operators ---

// goOp maps the TypeScript arithmetic, comparison and equality operators
// (and the compound assignments of the arithmetic ones) to Go's.
var goOp = map[tsast.Kind]token.Token{
	tsast.KindPlusToken:                    token.ADD,
	tsast.KindMinusToken:                   token.SUB,
	tsast.KindAsteriskToken:                token.MUL,
	tsast.KindSlashToken:                   token.QUO,
	tsast.KindPlusEqualsToken:              token.ADD,
	tsast.KindMinusEqualsToken:             token.SUB,
	tsast.KindAsteriskEqualsToken:          token.MUL,
	tsast.KindSlashEqualsToken:             token.QUO,
	tsast.KindLessThanToken:                token.LSS,
	tsast.KindLessThanEqualsToken:          token.LEQ,
	tsast.KindGreaterThanToken:             token.GTR,
	tsast.KindGreaterThanEqualsToken:       token.GEQ,
	tsast.KindEqualsEqualsEqualsToken:      token.EQL,
	tsast.KindEqualsEqualsToken:            token.EQL,
	tsast.KindExclamationEqualsEqualsToken: token.NEQ,
	tsast.KindExclamationEqualsToken:       token.NEQ,
}

// binaryExpr lowers a binary expression.
func (l *lowerer) binaryExpr(n *tsast.Node) value {
	b := n.AsBinaryExpression()
	op := b.OperatorToken.Kind
	switch op {
	case tsast.KindAmpersandAmpersandToken, tsast.KindBarBarToken:
		if l.isValueLogical(n) {
			return l.conditional(n)
		}
		// Go's && and || short-circuit as JavaScript's do on booleans.
		return value{x: l.cond(n), rep: typemap.Bool}
	case tsast.KindPlusToken:
		if l.baseKind(n) == tsc.KindString {
			return l.concat(n)
		}
		fallthrough
	case tsast.KindMinusToken, tsast.KindAsteriskToken, tsast.KindSlashToken, tsast.KindPercentToken, tsast.KindAsteriskAsteriskToken:
		lower := l.number
		if op == tsast.KindPlusToken {
			lower = l.addend
		}
		vs := l.operands([]*tsast.Node{b.Left, b.Right}, func(_ int, e *tsast.Node) value { return lower(e) })
		return l.arith(op, vs[0], vs[1])
	case tsast.KindLessThanToken, tsast.KindLessThanEqualsToken, tsast.KindGreaterThanToken, tsast.KindGreaterThanEqualsToken:
		if v, ok := l.staleCompare(op, b.Left, b.Right); ok {
			return v
		}
		if l.baseKind(b.Left) == tsc.KindString {
			vs := l.operands([]*tsast.Node{b.Left, b.Right}, func(_ int, e *tsast.Node) value {
				return l.slot(e, typemap.String)
			})
			return stringCompare(vs[0], goOp[op], vs[1])
		}
		vs := l.numberOperands(b.Left, b.Right)
		return value{x: binary(vs[0].x, goOp[op], vs[1].x), rep: typemap.Bool, pure: vs[0].pure && vs[1].pure}
	case tsast.KindEqualsEqualsEqualsToken, tsast.KindEqualsEqualsToken, tsast.KindExclamationEqualsEqualsToken, tsast.KindExclamationEqualsToken:
		return l.equality(n, goOp[op])
	case tsast.KindAmpersandToken, tsast.KindBarToken, tsast.KindCaretToken,
		tsast.KindLessThanLessThanToken, tsast.KindGreaterThanGreaterThanToken, tsast.KindGreaterThanGreaterThanGreaterThanToken:
		vs := l.numberOperands(b.Left, b.Right)
		return l.bitwise(op, vs[0], vs[1])
	case tsast.KindQuestionQuestionToken:
		return l.nullish(n)
	case tsast.KindInstanceOfKeyword:
		return l.instanceOf(n)
	case tsast.KindInKeyword:
		return l.inExpr(n)
	}
	if tsast.IsAssignmentOperator(op) {
		return l.assignExpr(n)
	}
	l.internal(n, "unexpected binary operator %v", op)
	return bad(typemap.Float64)
}

// numberOperands lowers the operands of an operator on numbers.
func (l *lowerer) numberOperands(nodes ...*tsast.Node) []value {
	return l.operands(nodes, func(_ int, e *tsast.Node) value { return l.number(e) })
}

// arith returns the arithmetic operation op (a binary operator or compound
// assignment) on the numbers x and y. Constant operands stay a Go constant
// expression only where Go's exact arithmetic gives JavaScript's result (see
// num.go); % is math.Mod and ** is rt.Pow, which have JavaScript's semantics.
func (l *lowerer) arith(op tsast.Kind, x, y value) value {
	if _, ok := bitwiseOp[op]; ok {
		return l.bitwise(op, x, y)
	}
	switch op {
	case tsast.KindPercentToken, tsast.KindPercentEqualsToken:
		return value{x: l.mathCall("Mod", x.x, y.x), rep: typemap.Float64}
	case tsast.KindAsteriskAsteriskToken, tsast.KindAsteriskAsteriskEqualsToken:
		return value{x: rtCall("Pow", x.x, y.x), rep: typemap.Float64}
	}
	tok := goOp[op]
	if x.k != nil && y.k != nil {
		if k, ok := foldBinary(tok, x.k, y.k); ok {
			return value{x: binary(x.x, tok, y.x), rep: typemap.Float64, k: k, pure: true}
		}
		x.x = rtCall("Num", x.x)
	}
	var e ast.Expr = binary(x.x, tok, y.x)
	if tok == token.MUL {
		// Go may fuse a product and a later sum into one FMA instruction
		// (gc does on arm64, even across statements), which rounds once
		// where JavaScript rounds twice. An explicit conversion forbids it.
		e = &ast.CallExpr{Fun: ident("float64"), Args: []ast.Expr{e}}
	}
	return value{x: e, rep: typemap.Float64, pure: x.pure && y.pure}
}

// bitwiseOp maps the TypeScript bitwise and shift operators, and their
// compound assignments, to Go's.
var bitwiseOp = map[tsast.Kind]token.Token{
	tsast.KindAmpersandToken:                               token.AND,
	tsast.KindBarToken:                                     token.OR,
	tsast.KindCaretToken:                                   token.XOR,
	tsast.KindLessThanLessThanToken:                        token.SHL,
	tsast.KindGreaterThanGreaterThanToken:                  token.SHR,
	tsast.KindGreaterThanGreaterThanGreaterThanToken:       token.SHR,
	tsast.KindAmpersandEqualsToken:                         token.AND,
	tsast.KindBarEqualsToken:                               token.OR,
	tsast.KindCaretEqualsToken:                             token.XOR,
	tsast.KindLessThanLessThanEqualsToken:                  token.SHL,
	tsast.KindGreaterThanGreaterThanEqualsToken:            token.SHR,
	tsast.KindGreaterThanGreaterThanGreaterThanEqualsToken: token.SHR,
}

// bitwise returns the bitwise or shift operation op (a binary operator or
// compound assignment) on the numbers x and y, as JavaScript defines it: the
// operands are converted to 32-bit integers with ToInt32 (ToUint32 for the
// left operand of >>>, which shifts in zeros), a shift count is the right
// operand's ToUint32 masked with 31, and the 32-bit result converts back to
// a number:
//
//	float64(rt.ToInt32(x) & rt.ToInt32(y))
//	float64(rt.ToInt32(x) << (rt.ToUint32(y) & 31))
//	float64(rt.ToUint32(x) >> (rt.ToUint32(y) & 31))     (x >>> y)
//
// Go's int32 arithmetic wraps and its >> on int32 is arithmetic, as
// JavaScript's are. The conversions of constant operands happen at compile
// time (x & 255, x << 3, int32(1) << (rt.ToUint32(y) & 31)), and an
// operation on two constants is folded into its result.
func (l *lowerer) bitwise(op tsast.Kind, x, y value) value {
	tok := bitwiseOp[op]
	unsigned := op == tsast.KindGreaterThanGreaterThanGreaterThanToken || op == tsast.KindGreaterThanGreaterThanGreaterThanEqualsToken
	shift := tok == token.SHL || tok == token.SHR
	if x.k != nil && y.k != nil {
		e, k := l.numLiteral(foldBitwise(tok, unsigned, x.k.v, y.k.v))
		return value{x: e, rep: typemap.Float64, k: k, pure: true}
	}
	// toInt converts v with ToInt32 (or ToUint32 for >>>). The constant of
	// a shift's left operand needs its Go type: an untyped constant would
	// take the type float64 of the conversion around the shift.
	toInt := func(v value, unsigned, typed bool) ast.Expr {
		conv, goType := "ToInt32", "int32"
		if unsigned {
			conv, goType = "ToUint32", "uint32"
		}
		if v.k == nil {
			return rtCall(conv, v.x)
		}
		lit := intLit(int64(toInt32(v.k.v)))
		if unsigned {
			lit = intLit(int64(toUint32(v.k.v)))
		}
		if typed {
			return &ast.CallExpr{Fun: ident(goType), Args: []ast.Expr{lit}}
		}
		return lit
	}
	var e ast.Expr
	switch {
	case shift && y.k != nil:
		count := &ast.BasicLit{Kind: token.INT, Value: strconv.FormatUint(uint64(toUint32(y.k.v)&31), 10)}
		e = binary(toInt(x, unsigned, true), tok, count)
	case shift:
		count := binary(rtCall("ToUint32", y.x), token.AND, &ast.BasicLit{Kind: token.INT, Value: "31"})
		e = binary(toInt(x, unsigned, true), tok, count)
	default:
		e = binary(toInt(x, false, false), tok, toInt(y, false, false))
	}
	return value{x: &ast.CallExpr{Fun: ident("float64"), Args: []ast.Expr{e}}, rep: typemap.Float64}
}

// equality lowers ===, !==, == and != (the last two only between operands
// of one primitive type, or with the literal null, which the validator
// ensures). Values of one representation compare with Go's == (which
// matches JavaScript for numbers, strings, booleans, array identity, and
// rt.Opt and rt.Nullish values); a T compares with a T | undefined as
// rt.Some(x), and with a T | null | undefined as rt.NullishOf(x); values
// whose absent values differ (a T | null and a T | undefined) compare as
// rt.Nullish values, since null !== undefined. A value of a mixed union
// compares as Go any, the other operand converted to one (see mixed.go). A
// comparison with the literal undefined or null tests for that absent
// value, or with == and != for either (see isAbsent).
func (l *lowerer) equality(n *tsast.Node, tok token.Token) value {
	b := n.AsBinaryExpression()
	op := b.OperatorToken.Kind
	loose := op == tsast.KindEqualsEqualsToken || op == tsast.KindExclamationEqualsToken
	vs := l.operands([]*tsast.Node{b.Left, b.Right}, func(_ int, e *tsast.Node) value { return l.exprOrMissing(e) })
	x, y := vs[0], vs[1]
	xLit, yLit := x.x == nil && isAbsentRep(x.rep), y.x == nil && isAbsentRep(y.rep)
	if xc, yc := presentClass(x.rep), presentClass(y.rep); xc != nil && yc != nil && xc != yc {
		// Objects of a class and of its base class: compare the base's
		// parts, which are the same for the same object. Never the other
		// way: the base's object need not be one of the subclass.
		switch {
		case xc.Inherits(yc):
			x = l.convert(x, asClass(x.rep, yc), b.Left)
		case yc.Inherits(xc):
			y = l.convert(y, asClass(y.rep, xc), b.Right)
		}
	}
	// An error and an object of a subclass of Error: compare the rt.Error
	// inside the object, which is the error if it is the same object.
	if xc, yc := presentClass(x.rep), presentClass(y.rep); xc != nil && xc.IsError() && isErrorRep(y.rep) {
		x = l.convert(x, asError(x.rep), b.Left)
	} else if yc != nil && yc.IsError() && isErrorRep(x.rep) {
		y = l.convert(y, asError(y.rep), b.Right)
	}
	// A value of a behavioural interface holds the most-derived object:
	// an object of a class compares as one of the interface, and values
	// of two interfaces as Go any (the same dynamic type and pointer).
	if xi, yi := presentIface(x.rep), presentIface(y.rep); xi != nil || yi != nil {
		switch {
		case xi != nil && presentClass(y.rep) != nil:
			y = l.convert(y, asIface(y.rep, xi), b.Right)
		case yi != nil && presentClass(x.rep) != nil:
			x = l.convert(x, asIface(x.rep, yi), b.Left)
		case xi != nil && yi != nil && xi != yi && xi.Implements(yi):
			x = l.convert(x, asIface(x.rep, yi), b.Left)
		case xi != nil && yi != nil && xi != yi && yi.Implements(xi):
			y = l.convert(y, asIface(y.rep, xi), b.Right)
		case xi != nil && yi != nil && xi != yi && x.rep.Kind() != typemap.KindNullish && y.rep.Kind() != typemap.KindNullish && !differentAbsent(x.rep, y.rep):
			anyOf := func(v value) ast.Expr { return &ast.CallExpr{Fun: ident("any"), Args: []ast.Expr{v.x}} }
			return value{x: binary(anyOf(x), tok, anyOf(y)), rep: typemap.Bool, pure: x.pure && y.pure}
		}
	}
	// A value of a union of object types holds the object (the
	// most-derived one for a class): see equalUnions.
	if !xLit && !yLit {
		var cmp *value
		if x, y, cmp = l.equalUnions(n, x, y, tok); cmp != nil {
			return *cmp
		}
	}
	switch {
	case xLit && yLit:
		same := loose || x.rep.Kind() == y.rep.Kind()
		return value{x: ident(boolName(same == (tok == token.EQL))), rep: typemap.Bool, pure: true}
	case xLit:
		return l.isAbsent(y, x.rep, loose, tok, b.Right)
	case yLit:
		return l.isAbsent(x, y.rep, loose, tok, b.Left)
	case isMixed(x.rep) || isMixed(y.rep):
		// Values of a mixed union compare as Go any, the other operand
		// converted to one.
		x, y = l.convert(x, typemap.MixedOf(0), b.Left), l.convert(y, typemap.MixedOf(0), b.Right)
	case x.rep.Like(y.rep) && !(x.rep.IsReference() && differentAbsent(x.rep, y.rep)):
	case x.rep.Kind() == typemap.KindNullish:
		y = l.convert(y, x.rep, b.Right)
	case y.rep.Kind() == typemap.KindNullish:
		x = l.convert(x, y.rep, b.Left)
	case x.rep.Kind() == typemap.KindOpt && y.rep.Kind() == typemap.KindOpt,
		x.rep.IsReference() && y.rep.IsReference():
		// null and undefined both present: compare as rt.Nullish values.
		ns := typemap.NullishOf(x.rep.Elem())
		if x.rep.IsReference() {
			ns = typemap.NullishOf(x.rep)
		}
		x, y = l.convert(x, ns, b.Left), l.convert(y, ns, b.Right)
	case x.rep.Kind() == typemap.KindOpt:
		y = l.convert(y, x.rep, b.Right)
	case y.rep.Kind() == typemap.KindOpt:
		x = l.convert(x, y.rep, b.Left)
	default:
		l.internal(n, "comparing %s with %s", x.rep.Describe(), y.rep.Describe())
	}
	return value{x: binary(x.x, tok, y.x), rep: typemap.Bool, pure: x.pure && y.pure}
}

// differentAbsent reports whether a and b, which may be absent, stand for
// different absent values (one null, the other undefined).
func differentAbsent(a, b typemap.Rep) bool {
	aa, ba := a.Absent(), b.Absent()
	return !aa.IsZero() && !ba.IsZero() && aa.Kind() != ba.Kind()
}

// isAbsentRep reports whether r is the representation of undefined, null or
// null | undefined, which has no Go type.
func isAbsentRep(r typemap.Rep) bool {
	switch r.Kind() {
	case typemap.KindUndefined, typemap.KindNull, typemap.KindNullOrUndefined:
		return true
	}
	return false
}

func boolName(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// isAbsent lowers v === absent (tok EQL) or v !== absent (NEQ), where absent
// is Undefined or Null; with loose (== and !=), v == null, which tests for
// either absent value. An rt.Opt or a reference tests for its absent value,
// if that is the one tested for; an rt.Nullish tests its state; a value that
// cannot be absent compares false.
func (l *lowerer) isAbsent(v value, absent typemap.Rep, loose bool, tok token.Token, node *tsast.Node) value {
	eq := tok == token.EQL
	not := func(x ast.Expr) value {
		if eq {
			x = unary(token.NOT, x)
		}
		return value{x: x, rep: typemap.Bool}
	}
	matches := func(r typemap.Rep) bool { return loose || r.Absent().IsZero() || r.Absent().Kind() == absent.Kind() }
	switch {
	case isMixed(v.rep):
		return isAbsentMixed(v, absent, loose, tok)
	case v.rep.Kind() == typemap.KindOpt && matches(v.rep):
		return not(methodCall(v.x, "IsSome"))
	case v.rep.Kind() == typemap.KindNullish && loose:
		return not(methodCall(v.x, "IsPresent"))
	case v.rep.Kind() == typemap.KindNullish:
		method := "IsUndefined"
		if absent.Kind() == typemap.KindNull {
			method = "IsNull"
		}
		x := ast.Expr(methodCall(v.x, method))
		if !eq {
			x = unary(token.NOT, x)
		}
		return value{x: x, rep: typemap.Bool}
	case v.rep.IsReference() && matches(v.rep):
		return value{x: binary(v.x, tok, ident("nil")), rep: typemap.Bool}
	case v.pure && !isIdent(v.x):
		// A constant that cannot be the absent value tested for. A
		// variable is still read below, so that Go sees it used.
		return value{x: ident(boolName(!eq)), rep: typemap.Bool, pure: true}
	}
	x := iife(ident("bool"), at(l, blank(l.typed(v, v.rep, node)), node), at(l, &ast.ReturnStmt{Results: []ast.Expr{ident(boolName(!eq))}}, node))
	return value{x: x, rep: typemap.Bool}
}

// prefix lowers a prefix operator.
func (l *lowerer) prefix(n *tsast.Node) value {
	u := n.AsPrefixUnaryExpression()
	switch u.Operator {
	case tsast.KindExclamationToken:
		if isLogical(skipParens(u.Operand)) {
			return value{x: unary(token.NOT, l.cond(u.Operand)), rep: typemap.Bool}
		}
		return value{x: l.truthy(l.exprOrMissing(u.Operand), u.Operand, true), rep: typemap.Bool}
	case tsast.KindPlusToken:
		return l.number(u.Operand)
	case tsast.KindMinusToken:
		return l.negate(l.number(u.Operand))
	case tsast.KindTildeToken:
		v := l.number(u.Operand)
		return value{x: &ast.CallExpr{Fun: ident("float64"), Args: []ast.Expr{unary(token.XOR, rtCall("ToInt32", v.x))}}, rep: typemap.Float64}
	case tsast.KindPlusPlusToken, tsast.KindMinusMinusToken:
		return l.incExpr(n)
	}
	l.internal(n, "unexpected prefix operator %v", u.Operator)
	return bad(typemap.Float64)
}

// negate returns -v. Negating a constant gives a constant, except for zero,
// whose negation is negative zero, which Go constants do not have: then the
// operand is wrapped in rt.Num so that the negation happens at run time. A
// negated literal is written as a negative literal.
func (l *lowerer) negate(v value) value {
	if v.k == nil {
		return value{x: unary(token.SUB, v.x), rep: typemap.Float64, pure: v.pure}
	}
	if v.k.v == 0 {
		return value{x: unary(token.SUB, rtCall("Num", v.x)), rep: typemap.Float64, pure: true}
	}
	if u, ok := v.x.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		if _, ok := u.X.(*ast.BasicLit); ok {
			return value{x: u.X, rep: typemap.Float64, k: newNumConst(-v.k.v), pure: true}
		}
	}
	return value{x: unary(token.SUB, v.x), rep: typemap.Float64, k: newNumConst(-v.k.v), pure: true}
}

// --- Strings ---

// concatPart is one part of a string concatenation: a TypeScript
// expression, or the text of a template literal.
type concatPart struct {
	node *tsast.Node
	text string
	// strict reports that nothing but the part makes the '+' that it is an
	// operand of a concatenation, so that a stale read there is a slot of
	// type string: s + 1 is a sum if s is a number after all.
	strict bool
}

// concat lowers a string concatenation ('+' with a string operand, flattened
// over nested '+' of strings) or a template literal to one chain of Go '+'.
// Numbers are converted with rt.NumberToString and booleans with
// rt.BoolToString. Adjacent literal texts are joined at compile time and
// empty ones left out; a single string part is the result itself. Go
// evaluates the calls in the chain from left to right, as it does the
// arguments of a call, and operands pins the reads that a later part may
// change, so the parts are evaluated in JavaScript's order.
func (l *lowerer) concat(n *tsast.Node) value {
	return l.concatValues(nil, l.concatParts(n, nil))
}

// concatParts appends the parts of the string concatenation or template
// literal n to parts.
func (l *lowerer) concatParts(n *tsast.Node, parts []concatPart) []concatPart {
	e := skipParens(n)
	switch {
	case e.Kind == tsast.KindTemplateExpression:
		t := e.AsTemplateExpression()
		parts = append(parts, concatPart{text: t.Head.Text()})
		for _, span := range t.TemplateSpans.Nodes {
			s := span.AsTemplateSpan()
			parts = append(parts, concatPart{node: s.Expression}, concatPart{text: s.Literal.Text()})
		}
		return parts
	case e.Kind == tsast.KindBinaryExpression && e.AsBinaryExpression().OperatorToken.Kind == tsast.KindPlusToken &&
		l.baseKind(e) == tsc.KindString:
		b := e.AsBinaryExpression()
		at := len(parts)
		parts = l.concatParts(b.Left, parts)
		if l.isString(b.Left) || l.isString(b.Right) {
			return l.concatParts(b.Right, parts)
		}
		if l.baseKind(b.Left) == tsc.KindString {
			parts[at].strict = true
			return l.concatParts(b.Right, parts)
		}
		at = len(parts)
		parts = l.concatParts(b.Right, parts)
		parts[at].strict = true
		return parts
	case e.Kind == tsast.KindStringLiteral || e.Kind == tsast.KindNoSubstitutionTemplateLiteral:
		return append(parts, concatPart{text: e.Text()})
	}
	return append(parts, concatPart{node: n})
}

// concatValues lowers a concatenation of first (if not nil, an already
// lowered string evaluated before the parts, as the target of +=) and parts.
func (l *lowerer) concatValues(first *value, parts []concatPart) value {
	var nodes []*tsast.Node
	var strict []bool
	for _, p := range parts {
		if p.node != nil {
			nodes, strict = append(nodes, p.node), append(strict, p.strict)
		}
	}
	vals := l.operands(nodes, func(i int, e *tsast.Node) value {
		if strict[i] {
			return l.slot(e, typemap.String)
		}
		return l.toString(e)
	})

	var args []ast.Expr
	if first != nil {
		args = append(args, first.x)
	}
	text, pending := "", false
	flush := func() {
		if pending && text != "" {
			args = append(args, quote(text))
		}
		text, pending = "", false
	}
	i := 0
	for _, p := range parts {
		if p.node == nil {
			text += p.text
			pending = true
			continue
		}
		flush()
		args = append(args, vals[i].x)
		i++
	}
	flush()
	switch len(args) {
	case 0:
		return value{x: strLit(""), rep: typemap.String, pure: true}
	case 1:
		_, lit := args[0].(*ast.BasicLit)
		return value{x: args[0], rep: typemap.String, pure: lit}
	}
	x := args[0]
	for _, y := range args[1:] {
		x = binary(x, token.ADD, y)
	}
	return value{x: x, rep: typemap.String}
}

// toString lowers e, a string, number, boolean, mixed union or error, and
// converts it to a string as JavaScript's ToString does (an error with
// Error.prototype.toString, which rt.Error.String is).
func (l *lowerer) toString(e *tsast.Node) value {
	if l.staleRef(e) != nil {
		return l.stringFrom(l.open(e), e)
	}
	v := l.expr(e)
	if v.never {
		// A value of type never: code that never runs.
		return l.convert(v, typemap.String, e)
	}
	switch v.rep.Kind() {
	case typemap.KindString:
		return v
	case typemap.KindFloat64:
		return value{x: rtCall("NumberToString", v.x), rep: typemap.String}
	case typemap.KindBool:
		return value{x: rtCall("BoolToString", v.x), rep: typemap.String}
	case typemap.KindMixed:
		return value{x: rtCall("AnyToString", v.x), rep: typemap.String}
	case typemap.KindError:
		return value{x: methodCall(v.x, "String"), rep: typemap.String}
	case typemap.KindClass:
		if isErrorClass(v.rep) {
			return value{x: methodCall(errorPart(v), "String"), rep: typemap.String}
		}
	}
	l.internal(e, "converting a value of representation %s to a string", v.rep)
	return bad(typemap.String)
}

// --- Calls and members ---

// call lowers a call: console.log and console.error, a library function
// for numbers (see numberLibraryCall), Array.from (see arrayFrom), the functions of Object (see objectCall), an array method (see arrayMethod), a
// string method (see stringMethod), a method of a map or a set (see
// collectionCall), or a call of a function value (a
// function's name, a variable, any expression).
func (l *lowerer) call(n *tsast.Node) value {
	callee := skipParens(n.Expression())
	args := n.Arguments()
	if v, ok := l.staleMethod(n, callee, args); ok {
		return v
	}
	if v, ok := l.numberLibraryCall(n, callee, args); ok {
		return v
	}
	if l.a.isArrayFrom(callee) {
		return l.arrayFrom(n, args)
	}
	if name, ok := l.a.objectFunction(n); ok {
		return l.objectCall(n, name)
	}
	if callee.Kind == tsast.KindPropertyAccessExpression {
		recv, member := callee.Expression(), callee.Name().Text()
		if l.isConsole(recv) {
			fn := map[string]string{"log": "ConsoleLog", "error": "ConsoleError"}[member]
			if fn == "" {
				l.internal(callee, "unexpected console member '%s'", member)
				return bad(typemap.Void)
			}
			spread := make([]bool, len(args))
			vals := l.operands(args, func(i int, e *tsast.Node) value {
				if e.Kind == tsast.KindSpreadElement {
					spread[i] = true
					return l.spreadAny(e)
				}
				return boxed(l.exprOrMissing(e))
			})
			xs, ellipsis := l.elements(vals, spread, ident("any"), func(i int, v value) ast.Expr {
				switch {
				case v.x == nil && v.rep.Kind() == typemap.KindNull:
					return rtSel("Null")
				case v.x == nil:
					return rtSel("Undefined")
				}
				x := l.typed(v, v.rep, args[i])
				l.checkPrinted(v.rep, args[i])
				if depths := nullDepths(v.rep); len(depths) > 0 {
					x = rtCall("WithNulls", append([]ast.Expr{x}, depths...)...)
				}
				return x
			})
			call := rtCall(fn, xs...)
			if ellipsis {
				call.Ellipsis = 1
			}
			return value{x: call, rep: typemap.Void}
		}
		if l.baseKind(recv) == tsc.KindString {
			return l.stringMethod(n, recv, member, args)
		}
		if v, ok := l.ifaceCall(n, callee, args); ok {
			return v
		}
		if v, ok := l.classCall(n, callee, args); ok {
			return v
		}
		if _, _, _, ok := l.classMember(callee); ok {
			// A field holding a function: a function value.
			return l.callFunc(n, callee, args)
		}
		if l.isShapeAccess(callee) || isDictAccess(l.c, callee) {
			// A property of a function type: a function value.
			return l.callFunc(n, callee, args)
		}
		if v, ok := l.unionCall(n, callee, args); ok {
			return v
		}
		if v, ok := l.collectionCall(n, recv, member, args); ok {
			return v
		}
		return l.arrayMethod(n, recv, member, args)
	}
	return l.callFunc(n, callee, args)
}

// spreadAny lowers the spread element e (...xs), an argument of console.log
// or console.error, to a Go []any of the elements: rt.SpreadAny(xs), or with
// the depths at which their absent values are null (see nullDepths)
// rt.SpreadMap(xs, func(v T) any { return rt.WithNulls(v, …) }); and
// rt.Collect of an iterator for any other iterable (see iterate.go).
func (l *lowerer) spreadAny(e *tsast.Node) value {
	it, ok := l.iterate(e.Expression())
	if !ok {
		return bad(typemap.Float64)
	}
	elem := it.elem
	if it.pairs {
		elem = it.entry
	}
	l.checkPrinted(elem, e)
	depths := nullDepths(elem)
	if it.array != nil && len(depths) == 0 {
		return value{x: rtCall("SpreadAny", it.array.x), rep: elem}
	}
	anyType := []ast.Expr{ident("any")}
	boxed := func(x ast.Expr) []ast.Expr {
		if len(depths) > 0 {
			x = rtCall("WithNulls", append([]ast.Expr{x}, depths...)...)
		}
		return []ast.Expr{x}
	}
	if it.pairs {
		f := l.pairFunc(it, anyType, e, func(k, v value) []ast.Expr { return boxed(l.joined(it, k, v, it.entry, e).x) })
		return value{x: rtCall("Collect", rtCall("Joined", it.seq, f)), rep: elem}
	}
	defer l.enter()()
	v := l.scope.Fresh("v")
	f := funcOf([]*ast.Field{{Names: []*ast.Ident{ident(v)}, Type: l.goType(elem, e)}}, anyType, boxed(ident(v)))
	if it.array != nil {
		return value{x: rtCall("SpreadMap", it.array.x, f), rep: elem}
	}
	return value{x: rtCall("Collect", rtCall("Mapped", it.seq, f)), rep: elem}
}

// isConsole reports whether n refers to the global console.
func (l *lowerer) isConsole(n *tsast.Node) bool {
	if !tsast.IsIdentifier(n) || n.Text() != "console" {
		return false
	}
	_, declared := l.a.decls[l.c.SymbolAtLocation(n)]
	return !declared
}

// property lowers the property access of the subset: a property of a data
// shape (see fieldRead), the length of an array, the size of a map or a set, the constants of Math and
// Number (see libraryConstant), and the message and name of an error (see
// errorMember).
func (l *lowerer) property(n *tsast.Node) value {
	if done := l.bindStaleUnion(n); done != nil {
		defer done()
	}
	if isDictAccess(l.c, n) {
		return l.dictRead(n)
	}
	if v, ok := l.libraryConstant(n); ok {
		return v
	}
	if v, ok := l.errorMember(n); ok {
		return v
	}
	if v, ok := l.classProperty(n); ok {
		return v
	}
	if v, ok := l.ifaceProperty(n); ok {
		return v
	}
	if v, ok := l.unionProperty(n); ok {
		return v
	}
	if l.isShapeAccess(n) {
		return l.fieldRead(n, l.expr(n.Expression()))
	}
	if v, ok := l.collectionSize(n); ok {
		return v
	}
	if name := n.Name().Text(); name != "length" {
		l.internal(n, "unexpected property '%s'", name)
		return bad(typemap.Float64)
	}
	v := l.expr(n.Expression())
	if v.rep.Kind() == typemap.KindArray {
		return value{x: methodCall(v.x, "Len"), rep: typemap.Float64}
	}
	if v.rep.Kind() == typemap.KindTuple {
		return tupleLen(v)
	}
	l.internal(n, "the length of a value of representation %s", v.rep)
	return bad(typemap.Float64)
}

// elementRead lowers an index read xs[i]: Array.Get, a T | undefined
// (rt.Opt) under noUncheckedIndexedAccess, converted to the
// type the checker gives the read here (Rule 0: a read the checker has
// narrowed is unwrapped).
func (l *lowerer) elementRead(n *tsast.Node) value {
	if l.isTupleAccess(n) {
		return l.fieldRead(n, l.expr(n.Expression()))
	}
	if isDictAccess(l.c, n) {
		return l.dictRead(n)
	}
	e := n.AsElementAccessExpression()
	vals := l.operands([]*tsast.Node{e.Expression, e.ArgumentExpression}, func(i int, x *tsast.Node) value {
		if i == 0 {
			return l.expr(x)
		}
		return l.index(x)
	})
	recv, idx := vals[0], vals[1]
	if recv.rep.Kind() != typemap.KindArray {
		l.internal(n, "indexing a value of representation %s", recv.rep)
		return bad(typemap.Float64)
	}
	return l.narrowElement(n, l.getAt(recv, idx, n), recv.rep.Elem())
}

// narrowElement converts raw, the rt.Opt[elem] that reading the element n
// returns, to the representation of n's type at this point: the rt.Opt
// itself while the read may be undefined; the element, unwrapped, once the
// checker has narrowed the read (after a test or an assignment); and for an
// element type that holds undefined itself (an rt.Opt or a reference), the
// element, with a missing element read as undefined. An element that may be
// null reads as an rt.Nullish while the read may also be undefined (see
// fullRead), converted per Rule 0 where the checker has narrowed it.
func (l *lowerer) narrowElement(n *tsast.Node, raw ast.Expr, elem typemap.Rep) value {
	if l.unnarrowed[n] {
		full, x := fullRead(raw, elem)
		return value{x: x, rep: full}
	}
	opt := typemap.OptOf(elem)
	t := l.typeAt(n)
	want := l.valueRepOf(t, n)
	plain := elem.Kind() == typemap.KindFloat64 || elem.Kind() == typemap.KindBool || elem.Kind() == typemap.KindString
	switch {
	case plain && (want.Equal(opt) || isAbsentRep(want)):
		return value{x: raw, rep: opt}
	case want.Equal(elem) && !hasUndefined(t):
		return value{x: methodCall(raw, "Value"), rep: elem}
	case (elem.Kind() == typemap.KindOpt || elem.Kind() == typemap.KindNullish) && want.Equal(elem.Elem()):
		return value{x: methodCall(methodCall(raw, "Value"), "Value"), rep: want}
	}
	full, x := fullRead(raw, elem)
	if isAbsentRep(want) || want.Equal(full) {
		return value{x: x, rep: full}
	}
	conv, ok := typemap.Convert(full, want)
	if !ok {
		l.internal(n, "reading an element of representation %s as %s", elem.Describe(), want.Describe())
		return bad(want)
	}
	return value{x: conv.Apply(x, want), rep: want}
}

// fullRead returns the representation of reading an element of
// representation elem, as JavaScript does, with undefined past the end, and
// the Go expression that converts raw, Array.Get's rt.Opt[elem], to it:
//
//	number          rt.Opt[float64]            raw
//	number | undef  rt.Opt[float64]            raw.ValueOr(rt.None[float64]())
//	number | null   rt.Nullish[float64]        rt.NullOptElem(raw)
//	T[]             *rt.Array[T]               raw.ValueOr(nil)
//	T[] | null      rt.Nullish[*rt.Array[T]]   rt.NullRefElem(raw)
//	T | null | und  rt.Nullish[T]              raw.ValueOr(rt.NullishUndefined[T]())
//	mixed union     any                        raw.ValueOr(nil)
func fullRead(raw ast.Expr, elem typemap.Rep) (typemap.Rep, ast.Expr) {
	switch {
	case elem.Kind() == typemap.KindOpt && elem.Absent().Kind() == typemap.KindNull:
		return typemap.NullishOf(elem.Elem()), rtCall("NullOptElem", raw)
	case elem.IsReference() && elem.Absent().Kind() == typemap.KindNull:
		return typemap.NullishOf(elem), rtCall("NullRefElem", raw)
	case elem.Kind() == typemap.KindOpt || elem.Kind() == typemap.KindNullish:
		return elem, methodCall(raw, "ValueOr", undefinedOf(elem))
	case elem.IsReference():
		return elem.OrAbsent(typemap.Undefined), methodCall(raw, "ValueOr", ident("nil"))
	case isMixed(elem):
		return elem.WithUndefined(), methodCall(raw, "ValueOr", ident("nil"))
	}
	return typemap.OptOf(elem), raw
}

// hasUndefined reports whether the type t is undefined or a union with
// undefined.
func hasUndefined(t tsc.Type) bool {
	if t.Kind() == tsc.KindUndefined {
		return true
	}
	for _, m := range t.UnionMembers() {
		if m.Kind() == tsc.KindUndefined {
			return true
		}
	}
	return false
}

// nullDepths returns the nesting depths at which the absent values of a
// value of representation r are null: the depths that rt.WithNulls needs to
// print the value (an empty rt.Opt and a nil reference print as undefined
// otherwise). An rt.Nullish needs none for itself.
func nullDepths(r typemap.Rep) []ast.Expr {
	var depths []ast.Expr
	for d, mask := 0, nullMask(r); mask != 0; d, mask = d+1, mask>>1 {
		if mask&1 != 0 {
			depths = append(depths, intLit(int64(d)))
		}
	}
	return depths
}

// arrayLiteral lowers an array literal to rt.NewArray[T](…), with spread
// elements as params.go describes. The element type comes from the
// contextual type, if there is one (the declared type of the variable it
// initializes, the parameter it is passed to), so that [] and [1] fit a
// (number | undefined)[]; else from the literal's own type. Where that is a
// tuple type, the literal is a tuple (see tupleLiteral).
func (l *lowerer) arrayLiteral(n *tsast.Node) value {
	rep := l.arrayLiteralRep(n)
	if rep.Kind() == typemap.KindTuple {
		return l.tupleLiteral(n, rep)
	}
	if rep.Kind() != typemap.KindArray {
		l.internal(n, "an array literal of representation %s", rep)
		return bad(typemap.ArrayOf(typemap.Float64))
	}
	elem := rep.Elem()
	vals, spread := l.literalElems(n, elem, func(e *tsast.Node, elem typemap.Rep) value {
		return l.slot(e, elem)
	})
	inner := maxFresh
	for i, v := range vals {
		if inner = min(inner, v.fresh); spread[i] {
			inner = 0
		}
	}
	args, ellipsis := l.elements(vals, spread, l.goType(elem, n), nil)
	return value{x: newArray(l.goType(elem, n), args, ellipsis), rep: rep, fresh: 1 + inner}
}

// undefinedOf returns the value undefined in rep, an rt.Opt for undefined,
// an rt.Nullish or a reference representation.
func undefinedOf(rep typemap.Rep) ast.Expr {
	switch rep.Kind() {
	case typemap.KindOpt:
		return typemap.NoneOf.Apply(nil, rep)
	case typemap.KindNullish:
		return typemap.NullishUndefined.Apply(nil, rep)
	}
	return ident("nil")
}
