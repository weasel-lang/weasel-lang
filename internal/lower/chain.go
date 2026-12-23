package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Optional chaining (a?.b, a?.b.c, a?.m(), xs?.length, f?.(), xs?.[i];
// WSL-T-0033).
//
// A chain is the longest run of property accesses, element accesses and
// calls that contain a '?.' (its links), up to parentheses, which end it:
// (a?.b).c is the chain a?.b followed by an ordinary access. Each '?.' tests
// its receiver: if it is null or undefined, the whole chain stops and gives
// undefined, so nothing after it is evaluated (no later property is read, no
// argument of a later call is evaluated). The chain lowers as '??' does (see
// conditional.go): into if statements that deliver the value to a sink, a
// variable, a return or nothing, where the chain is a whole statement,
// initializer, assigned value or returned value, and into an immediately
// invoked function literal elsewhere:
//
//	const n = a?.b.c;        var n rt.Opt[float64]
//	                         if a != nil { n = rt.Some[float64](a.b.c) } else { n = rt.None[float64]() }
//	f(a?.o?.c)               f(func() rt.Opt[float64] {
//	                             if a != nil {
//	                                 if v := a.o; v != nil { return rt.Some[float64](v.c) }
//	                             }
//	                             return rt.None[float64]()
//	                         }())
//	cb?.(x);                 if cb != nil { cb(x) }
//
// A receiver that is not a variable is evaluated once, into a temporary
// (if v := a.o; v != nil). Where the chain goes on, the receiver is bound
// (lowerer.bound) to its present value, of its type without null and
// undefined (lowerer.typeAt), and the rest of the chain is lowered as
// ordinary accesses and calls on it. Its value is converted to the chain's
// type, which has undefined (Rule 0).
//
// tsc types the links inside a chain with an "optional marker" undefined,
// which the tsc package leaves out (Checker.TypeAtLocation); the last link
// has the chain's own type, with undefined. Lowering a call at the end of a
// chain takes the call's own result type instead (the resolved signature's
// return type), as the methods of arrays and strings are lowered for it.

// isChainLink reports whether n is a property access, element access or
// call in an optional chain.
func isChainLink(n *tsast.Node) bool {
	switch n.Kind {
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression, tsast.KindCallExpression:
		return tsast.IsOptionalChain(n)
	}
	return false
}

// chainTop returns the outermost link of the optional chain that the link n
// is part of.
func chainTop(n *tsast.Node) *tsast.Node {
	for p := n.Parent; p != nil && isChainLink(p) && p.Expression() == n; p = p.Parent {
		n = p
	}
	return n
}

// isChainTop reports whether e is the outermost link of an optional chain.
func isChainTop(e *tsast.Node) bool {
	return isChainLink(e) && chainTop(e) == e
}

// typeAt returns the type of the expression n where it is evaluated: the
// checker's (see tsc.Checker.TypeAtLocation), except for the receiver of a
// '?.' whose chain goes on, which is present (not null or undefined) there,
// and for a call at the end of a chain being lowered, whose own type is its
// result type, without the undefined of the chain.
func (l *lowerer) typeAt(n *tsast.Node) tsc.Type {
	t := l.c.TypeAtLocation(n)
	switch {
	case l.unnarrowed[n]:
		return declaredTypeOf(l.c, n)
	case l.present[n]:
		return l.c.NonNullableType(t)
	case n.Kind == tsast.KindCallExpression && l.chains[n]:
		if sig := l.c.ResolvedSignature(n); !sig.IsZero() {
			return l.c.ReturnTypeOfSignature(sig)
		}
	}
	return t
}

// optionalChain lowers the optional chain top, used as a value, to an
// immediately invoked function literal (see the top of this file).
func (l *lowerer) optionalChain(top *tsast.Node) value {
	rep := l.valueRepOf(l.c.TypeAtLocation(top), top)
	if l.unnarrowed[top] {
		rep = l.declaredRead(top)
	}
	if !rep.HasGoType() {
		l.internal(top, "an optional chain of representation %s used as a value", rep.Describe())
		return bad(rep)
	}
	defer l.enter()()
	fresh := maxFresh
	stmts := l.deliverOptionalChain(top, sink{kind: sinkReturn, rep: rep, fresh: &fresh})
	return value{x: iife(l.goType(rep, top), stmts...), rep: rep, fresh: fresh}
}

// deliverOptionalChain lowers the optional chain top into statements that deliver
// its value to s: undefined where a receiver is null or undefined.
func (l *lowerer) deliverOptionalChain(top *tsast.Node, s sink) []ast.Stmt {
	undefined := value{rep: typemap.Undefined, pure: true}
	var absent func() []ast.Stmt
	if s.kind == sinkStore {
		absent = func() []ast.Stmt { return l.deliverValue(undefined, s, top) }
	}
	// The links with a '?.', innermost first.
	var links []*tsast.Node
	for n := top; ; {
		if n.QuestionDotToken() != nil {
			links = append([]*tsast.Node{n}, links...)
		}
		inner := n.Expression()
		if !isChainLink(inner) || inner.Parent != n {
			break
		}
		n = inner
	}
	l.chains[top] = true
	defer delete(l.chains, top)
	stmts := l.chainLinks(top, links, s, absent)
	if s.kind == sinkReturn && !isTerminatingList(stmts) {
		stmts = append(stmts, l.deliverValue(undefined, s, top)...)
	}
	return stmts
}

// chainLinks lowers the links of the chain top from links[0] on: it
// evaluates the receiver of links[0], tests it, and goes on where it is
// present; after the last link, it delivers the chain's value to s. Where
// a receiver is absent, it runs absent, if not nil, and otherwise goes on
// after the if statement.
func (l *lowerer) chainLinks(top *tsast.Node, links []*tsast.Node, s sink, absent func() []ast.Stmt) []ast.Stmt {
	if len(links) == 0 {
		v := l.open(top)
		if s.kind == sinkDiscard {
			v.stale = nil
		}
		return l.deliverValue(v, s, top)
	}
	link := links[0]
	recvNode := link.Expression()
	stale := l.staleRef(recvNode)
	if stale == nil && narrowedPresent(l.c, recvNode) && !(tsast.IsIdentifier(recvNode) && l.a.isConst(refSymbol(l.c, recvNode))) {
		// Test the variable or property itself (see narrowedPresent).
		l.unnarrowed[recvNode] = true
		defer delete(l.unnarrowed, recvNode)
	}
	recv := l.open(recvNode)
	stmt := &ast.IfStmt{}
	present := recv
	switch {
	case recv.x == nil:
		// The literal undefined or null: the chain always stops.
		if absent != nil {
			return absent()
		}
		return nil
	case recv.rep.Kind() == typemap.KindOpt || recv.rep.Kind() == typemap.KindNullish:
		v, ok := l.scope.Fresh("v"), l.scope.Fresh("ok")
		stmt.Init = &ast.AssignStmt{Lhs: []ast.Expr{ident(v), ident(ok)}, Tok: token.DEFINE, Rhs: []ast.Expr{methodCall(recv.x, "Get")}}
		stmt.Cond = ident(ok)
		present = value{x: ident(v), rep: recv.rep.Elem(), pure: true}
	case recv.rep.IsReference() && !recv.rep.Absent().IsZero():
		if !(recv.pure && isIdent(recv.x)) {
			v := l.scope.Fresh("v")
			stmt.Init = assignStmt(ident(v), token.DEFINE, recv.x)
			present = value{x: ident(v), rep: recv.rep, pure: true}
		}
		stmt.Cond = binary(present.x, token.NEQ, ident("nil"))
	case isMixed(recv.rep) && stale != nil:
		v := l.scope.Fresh("v")
		stmt.Init = assignStmt(ident(v), token.DEFINE, recv.x)
		stmt.Cond = unary(token.NOT, rtCall("IsNullish", ident(v)))
		present = value{x: ident(v), rep: recv.rep, pure: true}
	default:
		// A receiver that cannot be null or undefined: the chain goes on.
		stmt = nil
	}
	if stale != nil {
		present.stale = recv.stale.without()
		present = l.convert(present, l.valueRepOf(l.c.NonNullableType(l.typeAt(stale)), stale), stale)
	}
	l.bound[recvNode], l.present[recvNode] = present, true
	body := l.chainLinks(top, links[1:], s, absent)
	delete(l.bound, recvNode)
	delete(l.present, recvNode)
	if stmt == nil {
		return body
	}
	stmt.Body = &ast.BlockStmt{List: body}
	if absent != nil {
		if els := absent(); len(els) > 0 {
			stmt.Else = &ast.BlockStmt{List: els}
		}
	}
	return []ast.Stmt{at(l, stmt, link)}
}

// narrowedPresent reports whether recv, the receiver of a '?.', is a
// variable (other than a const, see chainLinks), property or tuple element
// whose declared type may be null or undefined but
// which the checker has narrowed to a type that cannot (as after an
// assignment, x = f(); x?.y). The checker's conclusion does not survive a
// call that assigns the variable or property, which it does not see, so the
// chain tests the variable's or property's own value, as JavaScript does
// (and the validator requires the chain's value to be able to be undefined,
// unless it is discarded).
func narrowedPresent(c *tsc.Checker, recv *tsast.Node) bool {
	d := declaredTypeOf(c, recv)
	return !d.IsZero() && hasNullishType(d) && !hasNullishType(c.TypeAtLocation(recv))
}

// declaredTypeOf returns the declared type of the variable, property or
// tuple element that the identifier, property access or element access n
// refers to, or the zero Type.
func declaredTypeOf(c *tsc.Checker, n *tsast.Node) tsc.Type {
	if isDictAccess(c, n) {
		return tsc.Type{} // as an element of an array: see dictRead
	}
	switch n.Kind {
	case tsast.KindIdentifier:
		return c.TypeOfSymbol(refSymbol(c, n))
	case tsast.KindPropertyAccessExpression:
		return c.TypeOfSymbol(c.SymbolAtLocation(n.Name()))
	case tsast.KindElementAccessExpression:
		return c.TupleElementType(n)
	}
	return tsc.Type{}
}

// hasNullishType reports whether t is null or undefined or a union with
// one of them.
func hasNullishType(t tsc.Type) bool {
	if k := t.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
		return true
	}
	for _, m := range t.UnionMembers() {
		if k := m.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
			return true
		}
	}
	return false
}
