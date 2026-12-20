package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The try statement of WSL-I-0003 that WSL-T-0016 supports: try with catch,
// finally or both, a catch binding of type unknown that may only be narrowed
// with instanceof or rethrown, and no return, break or continue that leaves
// a try, catch or finally block.

// catchClause checks a catch clause: a binding, if any, must be a plain name,
// left without a type or annotated unknown (any is denied, as everywhere).
// The binding's type, unknown, has no representation outside a catch
// binding, so the binding is not checked as a variable is (see
// variableDeclaration); its references are (see catchBindingReference).
func (v *validator) catchClause(n *ast.Node) bool {
	c := n.AsCatchClause()
	if d := c.VariableDeclaration; d != nil {
		if !ast.IsIdentifier(d.Name()) {
			v.reject(d.Name(), "Destructuring a catch binding is not supported yet: catch the exception as a name, as in 'catch (e)'.")
		} else {
			v.walk(d.Type())
		}
	}
	v.walk(c.Block)
	return false
}

// unknownType allows the type unknown as the annotation of a catch binding,
// catch (e: unknown). Anywhere else it has no representation yet.
func (v *validator) unknownType(n *ast.Node) bool {
	if p := n.Parent; p != nil && p.Kind == ast.KindVariableDeclaration && p.Type() == n &&
		p.Parent != nil && p.Parent.Kind == ast.KindCatchClause {
		return false
	}
	v.report(diag.UnsupportedType, n, "The type 'unknown' is supported only as the type of a catch binding, as in 'catch (e: unknown)'.")
	return false
}

// isCatchBinding reports whether s is the binding of a catch clause.
func isCatchBinding(s tsc.Symbol) bool {
	d := s.ValueDeclaration()
	return d != nil && d.Kind == ast.KindVariableDeclaration && d.Parent != nil && d.Parent.Kind == ast.KindCatchClause
}

// catchBindingReference checks the reference n to a catch binding, of type
// unknown (WSL-A-0003: Go any). Where the checker has narrowed it to an
// error (inside if (e instanceof Error) { … }), it is an error like any
// other. Unnarrowed, it may only be the left operand of instanceof or
// rethrown with throw: every other use of a value of type unknown is not
// supported yet. The binding may not be assigned.
func (v *validator) catchBindingReference(n *ast.Node) bool {
	if isWriteTarget(n) {
		return v.reject(n, "Assigning to the catch binding '%s' is not supported yet.", n.Text())
	}
	t := v.typeOf(n)
	if t.Kind() != tsc.KindUnknown {
		if v.isError(t) {
			return true
		}
		return v.reject(n, "The catch binding '%s' narrowed to the type '%s' is not supported yet: narrow it with 'instanceof Error', 'instanceof TypeError' or 'instanceof RangeError'.", n.Text(), v.str(t))
	}
	if isRethrow(n) || isInstanceOfOperand(n) {
		return true
	}
	return v.reject(n, "Using the catch binding '%s' of type 'unknown' here is not supported yet: narrow it first, as in 'if (%s instanceof Error) { … }', or rethrow it with 'throw %s'.", n.Text(), n.Text(), n.Text())
}

// isRethrow reports whether n is the operand of a throw statement.
func isRethrow(n *ast.Node) bool {
	p, _ := parentSkippingParens(n)
	return p != nil && p.Kind == ast.KindThrowStatement
}

// isInstanceOfOperand reports whether n is the left operand of instanceof.
func isInstanceOfOperand(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	if p == nil || p.Kind != ast.KindBinaryExpression {
		return false
	}
	b := p.AsBinaryExpression()
	return b.OperatorToken.Kind == ast.KindInstanceOfKeyword && b.Left == c
}

// instanceOf checks x instanceof C: C must be the standard library's Error,
// TypeError or RangeError, and x a catch binding of type unknown or a value
// of an error type, which may be null or undefined (as JavaScript, the
// result is false then).
func (v *validator) instanceOf(n *ast.Node) bool {
	b := n.AsBinaryExpression()
	right := ast.SkipParentheses(b.Right)
	if !ast.IsIdentifier(right) || !isErrorConstructor(v.c.SymbolAtLocation(right)) {
		return v.reject(b.Right, "'instanceof %s' is not supported yet: 'instanceof' is supported only with Error, TypeError or RangeError.", scanner.GetTextOfNode(b.Right))
	}
	m := v.mark()
	v.walk(b.Left)
	if v.since(m) {
		return false
	}
	t := v.typeOf(b.Left)
	if t.Kind() == tsc.KindUnknown {
		return false // a catch binding, checked as a reference
	}
	if r, err := v.m.ValueOf(t); (err != nil || r.Kind() != typemap.KindError) && !v.anyIn(t) {
		v.report(diag.UnsupportedSyntax, b.Left, "'instanceof' on a value of type '%s' is not supported yet: its left operand must be a caught exception or an error.", v.str(t))
	}
	return false
}

// returnStatement checks that a return does not leave a try statement's
// block (see leavesTry).
func (v *validator) returnStatement(n *ast.Node) bool {
	return !v.leavesTry(n)
}

// leavesTry reports, and returns true, if the return, break or continue n
// leaves the try, catch or finally block of a try statement on its way to
// its target: the function it returns from, or the loop, switch or
// labelled statement it breaks out of or continues. A jump whose target is
// inside the block stays in it.
//
// Out of a try or catch block, this waits for the completion-code lowering
// of WSL-I-0003 (each block is a Go function literal, which a Go return,
// break, continue or goto cannot leave). Out of a finally block, it would
// discard the pending exception or the completion of the try statement,
// which ESLint's no-unsafe-finally warns about; WSL-I-0003 rejects it for
// good.
func (v *validator) leavesTry(n *ast.Node) bool {
	what, label := "return", ""
	switch n.Kind {
	case ast.KindBreakStatement:
		what = "break"
	case ast.KindContinueStatement:
		what = "continue"
	}
	if n.Kind != ast.KindReturnStatement && n.Label() != nil {
		label = n.Label().Text()
		what += " " + label
	}
	what = "'" + what + "'"
	for c, p := n, n.Parent; p != nil; c, p = p, p.Parent {
		switch {
		case ast.IsFunctionLike(p), p.Kind == ast.KindSourceFile:
			return false
		case n.Kind == ast.KindReturnStatement:
		case label != "":
			if p.Kind == ast.KindLabeledStatement && p.AsLabeledStatement().Label.Text() == label {
				return false
			}
		case ast.IsIterationStatement(p, false):
			return false
		case n.Kind == ast.KindBreakStatement && p.Kind == ast.KindSwitchStatement:
			return false
		}
		if p.Kind != ast.KindTryStatement {
			continue
		}
		switch t := p.AsTryStatement(); c {
		case t.FinallyBlock:
			v.report(diag.UnsupportedSyntax, n, "%s out of a 'finally' block is not supported: it would discard the exception that is on its way out, or the 'return', 'break' or 'continue' that left the 'try' or 'catch' block (ESLint's no-unsafe-finally). Move it after the 'try' statement.", what)
		case t.CatchClause:
			v.report(diag.UnsupportedSyntax, n, "%s out of a 'catch' block is not supported yet: set a variable and act on it after the 'try' statement instead.", what)
		default:
			v.report(diag.UnsupportedSyntax, n, "%s out of a 'try' block is not supported yet: set a variable and act on it after the 'try' statement instead.", what)
		}
		return true
	}
	return false
}
