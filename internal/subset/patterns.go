package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Destructuring, object spread and optional chaining (WSL-T-0033).
//
// Destructuring patterns are supported in let and const declarations,
// parameters (with a default value too), for…of loops and assignments:
//
//   - an object pattern destructures a data shape, by property names that
//     are identifiers (a computed or quoted key is rejected), with
//     renaming, defaults, nesting and a rest element;
//   - an array pattern destructures an array (its elements are T | undefined
//     under noUncheckedIndexedAccess), with holes, defaults, nesting and a
//     rest element that is a name; or a tuple, whose rest element is a
//     tuple of the remaining elements; or an array literal destructured
//     directly, as in [a, b] = [b, a], whose elements are assigned one by
//     one;
//   - in an assignment, an object rest element only in a pattern that is
//     assigned directly ({ a, ...rest } = o), not in a nested one.
//
// Object spread ({ ...a }) spreads a data shape, possibly null or
// undefined. Optional chains are checked as the accesses and calls they
// are made of, on the receiver's type without null and undefined, and their
// value must have a representation unless it is discarded.

// objectBindingPattern checks an object binding pattern, whose source has
// the type of the pattern (the checker gives a pattern the type of the value
// it destructures): a data shape. The elements are walked.
func (v *validator) objectBindingPattern(n *ast.Node) bool {
	t := v.typeOf(n)
	if v.anyIn(t) {
		return false
	}
	if v.isDict(t) {
		return v.reject(n, msgDictPattern, v.str(t))
	}
	if r, err := v.m.ValueOf(t); err != nil || r.Kind() != typemap.KindStruct || !r.Absent().IsZero() {
		return v.reject(n, "Destructuring a value of type '%s' with an object pattern is not supported yet: only objects (data shapes) can be destructured.", v.str(t))
	}
	return true
}

// arrayBindingPattern checks an array binding pattern: its source must be an
// array or a tuple, or, for the pattern of a variable declaration whose initializer is
// an array literal without spread elements (whose type is a tuple), that
// literal. The elements are walked; a hole is skipped.
func (v *validator) arrayBindingPattern(n *ast.Node) bool {
	t := v.typeOf(n)
	if v.anyIn(t) {
		return false
	}
	if r, err := v.m.ValueOf(t); !v.isArray(t) && !v.literalSource(n) && !(err == nil && r.Kind() == typemap.KindTuple && r.Absent().IsZero()) {
		return v.rejectArraySource(n)
	}
	for _, e := range n.AsBindingPattern().Elements.Nodes {
		if !isHole(e) {
			v.walk(e)
		}
	}
	return false
}

// literalSource reports whether the array binding pattern n is the name of
// a variable declaration initialized with an array literal without spread
// elements, which the lowering destructures element by element.
func (v *validator) literalSource(n *ast.Node) bool {
	p := n.Parent
	if p == nil || p.Kind != ast.KindVariableDeclaration || p.Name() != n || p.Initializer() == nil {
		return false
	}
	return isPlainArrayLiteral(p.Initializer())
}

// isPlainArrayLiteral reports whether e is an array literal without spread
// elements.
func isPlainArrayLiteral(e *ast.Node) bool {
	e = ast.SkipParentheses(e)
	if e.Kind != ast.KindArrayLiteralExpression {
		return false
	}
	for _, x := range e.Elements() {
		if x.Kind == ast.KindSpreadElement {
			return false
		}
	}
	return true
}

// isHole reports whether the element e of an array binding pattern is a
// hole ([, b]): tsc parses one as a binding element without a name.
func isHole(e *ast.Node) bool {
	return e.Kind == ast.KindOmittedExpression || e.Kind == ast.KindBindingElement && e.Name() == nil
}

// rejectArraySource rejects the array pattern n, whose source is not an
// array or a tuple with a representation.
func (v *validator) rejectArraySource(n *ast.Node) bool {
	tt := v.typeOf(n)
	if v.c.IsTupleType(tt) {
		v.checkType(n, nil, "the destructured tuple", tt, false, false)
		return false
	}
	if v.isCollection(tt) {
		v.collectionPattern(n, v.str(tt))
		return false
	}
	return v.reject(n, "Destructuring a value of type '%s' with an array pattern is not supported yet: only arrays and tuples can be destructured.", v.str(tt))
}

// collectionPattern rejects the array pattern n of a map or a set of the type
// name.
func (v *validator) collectionPattern(n *ast.Node, name string) {
	v.report(diag.UnsupportedType, n, "Destructuring a value of type '%s' with an array pattern is not supported: it would take the values from an iterator. Destructure an array of them instead, as in 'const [first] = Array.from(…)'.", name)
}

// bindingElement checks an element of a binding pattern: a key that is an
// identifier, a rest element that is a name, its default value, and its
// name, a pattern (walked) or an identifier, whose variable's type must
// have a representation.
func (v *validator) bindingElement(n *ast.Node) bool {
	be := n.AsBindingElement()
	name := n.Name()
	if k := be.PropertyName; k != nil && !ast.IsIdentifier(k) {
		if k.Kind == ast.KindComputedPropertyName {
			return v.reject(k, "Computed keys in destructuring patterns are not supported yet: write the property's name.")
		}
		return v.reject(k, "Property names other than identifiers are not supported yet.")
	}
	if k := be.PropertyName; k != nil && k.Text() == "__proto__" || be.PropertyName == nil && ast.IsIdentifier(name) && name.Text() == "__proto__" && n.Parent.Kind == ast.KindObjectBindingPattern {
		return v.reject(n, msgProtoProperty)
	}
	if be.DotDotDotToken != nil && !ast.IsIdentifier(name) {
		return v.reject(n, "A rest element that is a pattern is not supported yet: give the rest a name.")
	}
	m, denials := v.mark(), v.denials
	v.walk(be.Initializer)
	if ast.IsBindingPattern(name) {
		v.walk(name)
		return false
	}
	if v.since(m) && v.denials > denials {
		return false
	}
	v.checkType(name, nil, describe("variable", name), v.c.TypeOfSymbol(v.c.SymbolAtLocation(name)), v.since(m), false)
	return false
}

// destructuringAssignment checks the destructuring assignment n, whose left
// operand is an object or array literal: the pattern against the type of
// the right operand (see assignmentPattern), and the right operand, walked
// first. Its value, the right operand's, must have a representation unless
// it is discarded.
func (v *validator) destructuringAssignment(n *ast.Node) bool {
	b := n.AsBinaryExpression()
	m := v.mark()
	v.walk(b.Right)
	if v.since(m) {
		return false
	}
	t := v.typeOf(b.Right)
	if v.anyIn(t) {
		return false
	}
	left := ast.SkipParentheses(b.Left)
	if left.Kind == ast.KindArrayLiteralExpression && isPlainArrayLiteral(b.Right) && !v.isArray(t) {
		// [a, b] = [b, a]: each element of the literal to its target.
		if !discardedOrClause(n) {
			return v.reject(n, "A destructuring assignment of an array literal used as a value is not supported yet: write it as a statement of its own.")
		}
		elems := ast.SkipParentheses(b.Right).Elements()
		for i, e := range left.Elements() {
			var src typemap.Rep
			if i < len(elems) {
				src, _ = v.m.ValueOf(v.typeOf(elems[i]))
			}
			v.assignmentElement(e, src)
		}
		return false
	}
	r, err := v.m.ValueOf(t)
	if err != nil {
		v.checkType(b.Right, nil, "the destructured value", t, false, false)
		return false
	}
	v.assignmentPattern(left, r, true)
	return false
}

// discardedOrClause reports whether the value of n is not used (see
// discarded), also as the initializer or incrementor of a for loop.
func discardedOrClause(n *ast.Node) bool {
	if discarded(n) {
		return true
	}
	p, c := parentSkippingParens(n)
	if p != nil && p.Kind == ast.KindForStatement {
		f := p.AsForStatement()
		return f.Initializer == c || f.Incrementor == c
	}
	return false
}

// assignmentPattern checks the object or array literal n, a destructuring
// assignment pattern whose source has the representation src: a data
// shape, an array or a tuple. top says that n is assigned directly, rather than
// nested in another pattern.
func (v *validator) assignmentPattern(n *ast.Node, src typemap.Rep, top bool) {
	if n.Kind == ast.KindArrayLiteralExpression {
		if src.Kind() == typemap.KindTuple && src.Absent().IsZero() {
			fields := src.Tuple().Fields()
			for i, e := range n.Elements() {
				var fr typemap.Rep
				if i < len(fields) {
					fr = fields[i].Rep
				}
				v.assignmentElement(e, fr)
			}
			return
		}
		if src.Kind() == typemap.KindMap || src.Kind() == typemap.KindSet {
			v.collectionPattern(n, map[bool]string{true: "Map", false: "Set"}[src.Kind() == typemap.KindMap])
			return
		}
		if src.Kind() != typemap.KindArray || !src.Absent().IsZero() {
			v.reject(n, "Destructuring a value that is not an array with an array pattern is not supported yet: only arrays, tuples, and array literals assigned directly, can be destructured.")
			return
		}
		for _, e := range n.Elements() {
			v.assignmentElement(e, src.Elem().WithUndefined())
		}
		return
	}
	if src.Kind() == typemap.KindDict {
		v.reject(n, msgDictPattern, "Record<string, …>")
		return
	}
	if src.Kind() != typemap.KindStruct || !src.Absent().IsZero() {
		v.reject(n, "Destructuring a value that is not an object with an object pattern is not supported yet: only objects (data shapes) can be destructured.")
		return
	}
	shape := src.Shape()
	for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
		switch p.Kind {
		case ast.KindShorthandPropertyAssignment:
			if name := p.Name().Text(); name == "__proto__" {
				v.reject(p.Name(), msgProtoProperty)
				continue
			}
			v.walk(p.Name())
			if d := p.AsShorthandPropertyAssignment().ObjectAssignmentInitializer; d != nil {
				v.walk(d)
			}
		case ast.KindPropertyAssignment:
			name := p.Name()
			if !ast.IsIdentifier(name) {
				if name.Kind == ast.KindComputedPropertyName {
					v.reject(name, "Computed keys in destructuring patterns are not supported yet: write the property's name.")
				} else {
					v.reject(name, "Property names other than identifiers are not supported yet.")
				}
				continue
			}
			if name.Text() == "__proto__" {
				v.reject(name, msgProtoProperty)
				continue
			}
			var fr typemap.Rep
			if f, ok := shape.Field(name.Text()); ok {
				fr = f.Rep
			}
			v.assignmentElement(p.Initializer(), fr)
		case ast.KindSpreadAssignment:
			if !top {
				v.reject(p, "An object rest element in a nested destructuring pattern is not supported yet: destructure the nested object in an assignment of its own.")
				continue
			}
			target := ast.SkipParentheses(p.Expression())
			if target.Kind != ast.KindIdentifier && target.Kind != ast.KindPropertyAccessExpression {
				v.reject(p, "A rest element that is not a variable or a property is not supported yet.")
				continue
			}
			v.walk(target)
			if t := v.typeOf(target); !v.isShape(t) {
				v.reject(p, "A rest element of type '%s' is not supported yet: it must be an object (a data shape).", v.str(t))
			}
		default:
			v.walk(p)
		}
	}
}

// assignmentElement checks an element of a destructuring assignment
// pattern whose value has the representation src: a target (a variable, a
// property or an element), a target with a default value (t = d), a nested
// pattern, a rest element (...t) or, in an array pattern, a hole.
func (v *validator) assignmentElement(e *ast.Node, src typemap.Rep) {
	switch e.Kind {
	case ast.KindOmittedExpression:
		return
	case ast.KindSpreadElement:
		target := ast.SkipParentheses(e.Expression())
		switch target.Kind {
		case ast.KindIdentifier, ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
			v.walk(target)
		default:
			v.reject(e, "A rest element that is a pattern is not supported yet: give the rest a name.")
		}
		return
	}
	target := ast.SkipParentheses(e)
	if target.Kind == ast.KindBinaryExpression && target.AsBinaryExpression().OperatorToken.Kind == ast.KindEqualsToken {
		v.walk(target.AsBinaryExpression().Right)
		target = ast.SkipParentheses(target.AsBinaryExpression().Left)
		src = withoutUndefinedRep(src)
	}
	switch target.Kind {
	case ast.KindObjectLiteralExpression, ast.KindArrayLiteralExpression:
		if src.IsZero() {
			v.reject(target, "Destructuring a nested value of this type is not supported yet.")
			return
		}
		v.assignmentPattern(target, src, false)
	case ast.KindIdentifier, ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		v.walk(target)
	default:
		v.reject(target, "This destructuring target is not supported yet: assign to a variable, a property or an element.")
	}
}

// withoutUndefinedRep returns r without undefined, where a default value
// applies: an rt.Opt's value, or r.
func withoutUndefinedRep(r typemap.Rep) typemap.Rep {
	if r.Kind() == typemap.KindOpt && r.Absent().Kind() == typemap.KindUndefined {
		return r.Elem()
	}
	return r
}

// spreadAssignment checks a spread in an object literal ({ ...a }): it
// spreads a data shape, which may be null or undefined.
func (v *validator) spreadAssignment(n *ast.Node) bool {
	e := n.Expression()
	m := v.mark()
	v.walk(e)
	if v.since(m) {
		return false
	}
	if t := v.typeOf(e); v.isDict(t) {
		v.report(diag.UnsupportedSyntax, n, "Spreading a dictionary of type '%s' into an object whose type is not a dictionary is not supported: give the object literal the type of a dictionary, as in 'const copy: Record<string, number> = { ...d }'.", v.str(t))
	} else if !v.isShape(t) && !v.anyIn(t) {
		v.report(diag.UnsupportedSyntax, n, "Spreading a value of type '%s' into an object is not supported yet: only objects (data shapes), which may be null or undefined, can be spread.", v.str(t))
	}
	return false
}

// receiverType returns the type of the receiver of the property access,
// element access or call n where n is evaluated: without null and undefined
// after a '?.' (a?.b), as the chain stops where the receiver is absent.
func (v *validator) receiverType(n *ast.Node) tsc.Type {
	t := v.typeOf(n.Expression())
	if n.QuestionDotToken() != nil {
		return v.c.NonNullableType(t)
	}
	return t
}

// optionalChainValue checks the value of the optional chain n (its
// outermost link): unless it is discarded, its type, which has undefined,
// must have a representation.
//
// A receiver that is a variable or property whose declared type may be null
// or undefined, but which the checker has narrowed to one that cannot, is
// tested all the same (the narrowing does not survive a call that assigns
// it, which the checker does not see), so the chain may give undefined
// where its type says it cannot: unless the chain is discarded, its type
// must then include undefined.
func (v *validator) optionalChainValue(n *ast.Node) {
	if !ast.IsOptionalChain(n) || !isChainTop(n) || discarded(n) {
		return
	}
	t := v.typeOf(n)
	if v.anyIn(t) {
		return
	}
	m := v.mark()
	v.checkType(n, nil, "the optional chain", t, false, false)
	if v.since(m) || hasUndefined(t) {
		return
	}
	for link := n; isChainLink(link); link = link.Expression() {
		if link.QuestionDotToken() == nil {
			continue
		}
		recv := ast.SkipParentheses(link.Expression())
		if d := v.declaredType(recv); !d.IsZero() && hasNullish(d) && !hasNullish(v.typeOf(recv)) && !v.isConstVariable(recv) {
			v.report(diag.UnsupportedSyntax, link, "'?.' on '%s' of type '%s' is not supported here: the checker has concluded that it is never null or undefined here, so it gives the chain the type '%s', without undefined. weasel-ts does not rely on that conclusion, which assignments in called functions can invalidate, and the declared type '%s' may be null or undefined. Write '.' instead of '?.', or use the chain where its value may be undefined.", scannerText(recv), v.str(v.typeOf(recv)), v.str(t), v.str(d))
			return
		}
	}
}

// declaredType returns the declared type of the variable, property or tuple
// element that the identifier, property access or element access n refers
// to, or the zero Type.
func (v *validator) declaredType(n *ast.Node) tsc.Type {
	if v.isDictAccess(n) {
		return tsc.Type{} // as an element of an array
	}
	switch n.Kind {
	case ast.KindIdentifier:
		s := v.c.SymbolAtLocation(n)
		if p := n.Parent; p != nil && p.Kind == ast.KindShorthandPropertyAssignment && p.Name() == n {
			s = v.c.ShorthandAssignmentValueSymbol(p)
		}
		return v.c.TypeOfSymbol(s)
	case ast.KindPropertyAccessExpression:
		return v.c.TypeOfSymbol(v.c.SymbolAtLocation(n.Name()))
	case ast.KindElementAccessExpression:
		return v.c.TupleElementType(n)
	}
	return tsc.Type{}
}

// isConstVariable reports whether n is an identifier that refers to a const
// variable, whose narrowing no assignment can invalidate.
func (v *validator) isConstVariable(n *ast.Node) bool {
	if !ast.IsIdentifier(n) {
		return false
	}
	d := v.c.SymbolAtLocation(n).ValueDeclaration()
	for d != nil && (d.Kind == ast.KindBindingElement || ast.IsBindingPattern(d)) {
		d = d.Parent
	}
	return d != nil && d.Kind == ast.KindVariableDeclaration && d.Parent.Flags&ast.NodeFlagsConst != 0
}

// scannerText returns the source text of n.
func scannerText(n *ast.Node) string { return scanner.GetTextOfNode(n) }

// isChainLink reports whether n is a property access, element access or
// call in an optional chain.
func isChainLink(n *ast.Node) bool {
	switch n.Kind {
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression, ast.KindCallExpression:
		return ast.IsOptionalChain(n)
	}
	return false
}

// isChainTop reports whether the chain link n is the outermost link of its
// optional chain.
func isChainTop(n *ast.Node) bool {
	p := n.Parent
	return !(p != nil && isChainLink(p) && p.Expression() == n)
}

// patternDeclaration checks a let or const declaration whose name is a
// destructuring pattern: it must have an initializer (tsc requires one) and
// be a statement of its own or a for…of variable, not the variable of a
// for loop or a catch clause (catchClause rejects that). The pattern and the
// initializer are walked.
func (v *validator) patternDeclaration(n *ast.Node) bool {
	d := n.AsVariableDeclaration()
	if d.Type != nil {
		v.walk(d.Type)
	}
	if list := n.Parent; list != nil && list.Parent != nil && list.Parent.Kind == ast.KindForStatement {
		return v.reject(n.Name(), "Destructuring the variables of a 'for' loop is not supported yet: declare them with names, and destructure in the loop body.")
	}
	m := v.mark()
	v.walk(d.Initializer)
	if v.since(m) {
		return false
	}
	v.walk(n.Name())
	return false
}

// patternParameter checks a parameter whose name is a destructuring
// pattern, with or without a default value; its type (inside the function,
// without undefined) must have a representation, as the pattern's source.
func (v *validator) patternParameter(n *ast.Node) bool {
	p := n.AsParameterDeclaration()
	if p.DotDotDotToken != nil {
		return v.reject(n, "A rest parameter that is a pattern is not supported yet: give the rest parameter a name.")
	}
	m := v.mark()
	v.walk(p.Type)
	v.walk(p.Initializer)
	if v.since(m) {
		return false
	}
	v.walk(n.Name())
	return false
}
