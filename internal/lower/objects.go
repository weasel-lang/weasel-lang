package lower

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Data shapes (WSL-A-0003 rule 2, WSL-I-0005 decision A): interfaces and
// type aliases with only properties, object type literals, and the types of
// object literals are Go structs, one per structure, used as *S.
//
// Naming. Before lowering any statement, registerShapes declares every
// interface and type alias of the file to the Mapper in source order
// (Mapper.DeclareShape), so that a struct is named after the first named
// declaration of its structure, then maps the type of every node of the
// file, so that every structure the lowering meets is known, and finally
// gives each struct its Go name in the package scope (Mapper.NameShapes
// with Scope.Fresh), before any other name is declared: no Go name declared
// later, at any depth, can then hide a struct's name. The struct
// declarations of the shapes that the generated code uses (Shape.Used) are
// emitted after the imports, in the order the shapes were mapped
// (shapeDecls).
//
// Object literals lower to &S{…} (objectLiteral). Property reads lower to
// the field, converted per Rule 0 (fieldRead); writes, compound assignments,
// ++ and -- store to it (propertyTarget, in assign.go). === compares the
// pointers, which is JavaScript's identity.

// registerShapes declares and names the data shapes of the file (see above).
func (l *lowerer) registerShapes() {
	root := l.file.AsNode()
	walk(root, func(n *tsast.Node) {
		switch n.Kind {
		case tsast.KindInterfaceDeclaration, tsast.KindTypeAliasDeclaration:
			s := l.c.SymbolAtLocation(n.Name())
			_ = l.m.DeclareShape(l.c.DeclaredTypeOfSymbol(s), n.Name().Text(), n)
		}
	})
	walk(root, func(n *tsast.Node) {
		switch n.Kind {
		case tsast.KindIdentifier, tsast.KindObjectLiteralExpression, tsast.KindTypeLiteral,
			tsast.KindArrayLiteralExpression, tsast.KindCallExpression, tsast.KindPropertyAccessExpression,
			tsast.KindElementAccessExpression, tsast.KindConditionalExpression, tsast.KindBinaryExpression:
			_, _ = l.m.ValueOf(l.typeAt(n))
			if ctx := l.c.ContextualType(n); !ctx.IsZero() && (n.Kind == tsast.KindObjectLiteralExpression || n.Kind == tsast.KindArrayLiteralExpression) {
				_, _ = l.m.Of(ctx)
			}
		case tsast.KindFunctionDeclaration, tsast.KindArrowFunction, tsast.KindMethodDeclaration,
			tsast.KindGetAccessor, tsast.KindSetAccessor, tsast.KindConstructor:
			_, _ = l.m.SignatureOf(l.c.SignatureFromDeclaration(n))
		case tsast.KindThisKeyword, tsast.KindNewExpression:
			_, _ = l.m.ValueOf(l.typeAt(n))
		}
	})
	l.m.NameShapes(l.pkg.Fresh)
	l.analyzeStale()
	l.analyzeObjects()
}

// shapeDecls returns the declarations of the Go interfaces of the
// behavioural interfaces and the structs of the shapes that the generated
// code uses, in the order they were mapped, followed by the declarations
// that let the runtime print the objects of the shapes that the program may
// print (printDecls). Declaring one struct or interface can use another (a
// field's or method's type), hence the fixed point.
func (l *lowerer) shapeDecls() []ast.Decl {
	shapes, ifaces := l.m.Shapes(), l.m.Ifaces()
	done := make([]*ast.GenDecl, len(shapes))
	idone := make([]*ast.GenDecl, len(ifaces))
	for changed := true; changed; {
		changed = false
		for i, s := range shapes {
			if done[i] == nil && s.Used() {
				d := s.GoDecl()
				if n, ok := s.Decl.(*tsast.Node); ok {
					d = at(l, d, n)
				}
				done[i] = d
				changed = true
			}
		}
		for i, f := range ifaces {
			if idone[i] == nil && f.Used() {
				d := f.GoDecl()
				if n, ok := f.Decl.(*tsast.Node); ok {
					d = at(l, d, n)
				}
				idone[i] = d
				changed = true
			}
		}
	}
	var out []ast.Decl
	for _, d := range idone {
		if d != nil {
			out = append(out, d)
		}
	}
	var declared []*typemap.Shape
	for i, d := range done {
		if d != nil {
			out = append(out, d)
			declared = append(declared, shapes[i])
		}
	}
	return append(out, l.printDecls(declared)...)
}

// objectLiteral lowers an object literal to &S{…}. S is the struct of its
// contextual type (the declared type of the variable it initializes, the
// parameter it is passed to, the property it is the value of), if that is a
// data shape: an optional property the literal leaves out is then a zero,
// missing field; else the struct of the literal's own type. The fields are
// written in the order of the literal's properties, which Go evaluates in
// that order (keyed elements may come in any order), with the reads that a
// later property's value may change pinned as operands does: each value is
// evaluated in the order written, as in JavaScript, whatever the order of
// the struct's fields. A literal with a property that S does not have is
// rejected (rule5).
//
// If the shape is Ordered (see print.go), the literal also sets the
// object's property order: the order its properties are written in.
func (l *lowerer) objectLiteral(n *tsast.Node) value {
	rep := l.literalRep(n)
	if rep.Kind() != typemap.KindStruct {
		l.internal(n, "an object literal of representation %s", rep.Describe())
		return bad(rep)
	}
	shape := rep.Shape()
	props := n.AsObjectLiteralExpression().Properties.Nodes
	fields := make([]typemap.Field, len(props))
	written := map[string]bool{}
	for i, p := range props {
		name := p.Name().Text()
		f, ok := shape.Field(name)
		if !ok {
			l.unsupported(p, "%s", rule5Message(l.c.TypeToString(l.typeAt(n)), l.c.TypeToString(l.c.ContextualType(n)), "", rep))
			return bad(rep)
		}
		fields[i] = f
		written[name] = true
	}
	for _, f := range shape.Fields() {
		if !f.Optional && !written[f.Name] {
			l.internal(n, "the object literal has no property '%s' of %s", f.Name, rep)
			return bad(rep)
		}
	}
	nodes := make([]*tsast.Node, len(props))
	for i, p := range props {
		nodes[i] = propertyValueNode(p)
	}
	vals := l.operands(nodes, func(i int, e *tsast.Node) value {
		return l.propertyValue(props[i], e, fields[i].Rep)
	})
	lit := &ast.CompositeLit{Type: shape.TypeName()}
	for i, f := range fields {
		lit.Elts = append(lit.Elts, &ast.KeyValueExpr{Key: ident(f.GoName), Value: l.typed(vals[i], f.Rep, nodes[i])})
	}
	if shape.Ordered() {
		lit.Elts = append(lit.Elts, &ast.KeyValueExpr{Key: ident(typemap.OrderField), Value: literalOrder(fields)})
	}
	return value{x: &ast.UnaryExpr{Op: token.AND, X: lit}, rep: rep}
}

// literalRep returns the representation of the object literal n: the struct
// of its contextual type (the declared type of the variable it initializes,
// the parameter it is passed to, the property it is the value of), if that
// is a data shape, else that of the literal's own type.
func (l *lowerer) literalRep(n *tsast.Node) typemap.Rep {
	if ctx := l.c.ContextualType(n); !ctx.IsZero() {
		if r, err := l.m.Of(ctx); err == nil && (present(r).Kind() == typemap.KindStruct || present(r).Kind() == typemap.KindIface) {
			return present(r)
		} else if err == nil && presentUnion(r) != nil {
			if m, ok := l.literalMember(n, ctx); ok {
				return m
			}
		}
	}
	return l.repOf(l.typeAt(n), n)
}

// literalShape returns the shape that objectLiteral builds for the object
// literal n (see literalRep), or nil, without reporting anything.
func (l *lowerer) literalShape(n *tsast.Node) *typemap.Shape {
	if ctx := l.c.ContextualType(n); !ctx.IsZero() {
		if r, err := l.m.Of(ctx); err == nil && present(r).Kind() == typemap.KindDict {
			return nil
		} else if err == nil && present(r).Kind() == typemap.KindStruct {
			return present(r).Shape()
		} else if err == nil && presentUnion(r) != nil {
			if m, ok := l.literalMember(n, ctx); ok {
				return m.Shape()
			}
		}
	}
	if r, err := l.m.Of(l.typeAt(n)); err == nil && r.Kind() == typemap.KindStruct {
		return r.Shape()
	}
	return nil
}

// fieldRead lowers the read of the property n (o.p) of the object recv, a
// data shape, or of the element n (t[0]) of the tuple recv: the field, converted from its representation to that of the
// type the checker gives the read at this point (Rule 0): an optional
// property reads as T | undefined, and as T once narrowed.
func (l *lowerer) fieldRead(n *tsast.Node, recv value) value {
	f, ok := l.field(n, recv.rep)
	if !ok {
		return bad(typemap.Float64)
	}
	x := &ast.SelectorExpr{X: operand(recv.x, precPrimary), Sel: ident(f.GoName)}
	narrowed := l.valueRepOf(l.typeAt(n), n)
	if isAbsentRep(narrowed) {
		return value{x: x, rep: f.Rep, pure: recv.pure}
	}
	conv, ok := typemap.Convert(f.Rep, narrowed)
	if !ok {
		if v, ok := l.convertNarrowed(value{x: x, rep: f.Rep, pure: recv.pure}, narrowed, n); ok {
			return v
		}
		l.internal(n, "no conversion from the property's %s to the narrowed %s", f.Rep.Describe(), narrowed.Describe())
		return bad(narrowed)
	}
	return value{x: conv.Apply(x, narrowed), rep: narrowed, pure: recv.pure}
}

// field returns the field of the property access n on a value of
// representation recv, a data shape or an object of a class, or of the
// element access n (t[0]) on a tuple.
func (l *lowerer) field(n *tsast.Node, recv typemap.Rep) (typemap.Field, bool) {
	if n.Kind == tsast.KindElementAccessExpression {
		return l.tupleField(n, recv)
	}
	if recv.Kind() == typemap.KindClass {
		cls := recv.Class()
		if m, ok := cls.Member(n.Name().Text(), false); ok && m.Kind == tsc.MemberField {
			return cls.Fields()[m.Field], true
		}
		l.internal(n, "%s has no field '%s'", recv, n.Name().Text())
		return typemap.Field{}, false
	}
	if recv.Kind() != typemap.KindStruct {
		l.internal(n, "the property '%s' of a value of representation %s", n.Name().Text(), recv.Describe())
		return typemap.Field{}, false
	}
	f, ok := recv.Shape().Field(n.Name().Text())
	if !ok {
		l.internal(n, "%s has no field for the property '%s'", recv, n.Name().Text())
	}
	return f, ok
}

// isShapeAccess reports whether n is a property access on a data shape.
func (l *lowerer) isShapeAccess(n *tsast.Node) bool {
	return n.Kind == tsast.KindPropertyAccessExpression && isShapeType(l.c, l.typeAt(n.Expression()))
}

// isShapeType reports whether t is (the type of a value that is) a data
// shape the program declares, possibly with null or undefined: an
// interface, type literal or object literal type, not a dictionary, an array
// or a type of the library.
func isShapeType(c *tsc.Checker, t tsc.Type) bool {
	if members := t.UnionMembers(); members != nil {
		for _, m := range members {
			if k := m.Kind(); k != tsc.KindUndefined && k != tsc.KindNull && !isShapeType(c, m) {
				return false
			}
		}
		return true
	}
	s := t.Symbol()
	return t.Kind() == tsc.KindObject && s.IsObjectShape() && !typemap.IsDictType(c, t) && !s.IsInDeclarationFile() && !c.IsArrayType(t) && len(c.CallSignatures(t)) == 0
}

// involvesShape reports whether r is or contains a Struct, a Class, an
// Iface, a Union or a Tuple.
func involvesShape(r typemap.Rep) bool {
	switch r.Kind() {
	case typemap.KindStruct, typemap.KindClass, typemap.KindIface, typemap.KindUnion, typemap.KindTuple:
		return true
	case typemap.KindArray, typemap.KindOpt, typemap.KindNullish:
		return involvesShape(r.Elem())
	case typemap.KindFunc:
		for _, p := range r.Params() {
			if involvesShape(p) {
				return true
			}
		}
		return involvesShape(r.Result())
	}
	return false
}

// typeTexts returns the type of the expression node and the type that its
// context expects, for a message.
func (l *lowerer) typeTexts(node *tsast.Node) (src, dst string) {
	src, dst = l.c.TypeToString(l.typeAt(node)), "the expected type"
	if elem, ok := l.arrayFromElem(node); ok {
		return src, l.c.TypeToString(elem)
	}
	if ctx := l.c.ContextualType(node); !ctx.IsZero() {
		dst = l.c.TypeToString(ctx)
	}
	return src, dst
}

// rule5 reports the value node, of representation from, flowing into a
// slot of representation to, which is or contains a data shape, where the
// two differ: assignment between data shapes with different property sets,
// which WSL-A-0003 rule 5 rejects, or a value that is not an object where a
// data shape is expected (TypeScript allows a string where
// { length: number } is expected).
func (l *lowerer) rule5(node *tsast.Node, from, to typemap.Rep) {
	src, dst := l.typeTexts(node)
	name := ""
	if e := skipParens(node); tsast.IsIdentifier(e) || e.Kind == tsast.KindPropertyAccessExpression {
		name = scanner.GetTextOfNode(e)
	}
	if involvesCollection(from) || involvesCollection(to) {
		l.collectionRule5(node, src, dst, from, to)
		return
	}
	if involvesTuple(from) || involvesTuple(to) {
		l.tupleRule5(node, src, dst, name, from, to)
		return
	}
	if innerUnion(from) != nil && l.unionRule5(node, src, dst, from, to) {
		return
	}
	if involvesIface(from) || involvesIface(to) {
		l.ifaceRule5(node, src, dst, from, to)
		return
	}
	if l.unionRule5(node, src, dst, from, to) {
		return
	}
	fn, tn := relatedClasses(from, to)
	if fn != "" {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: an object of the class '%s' can be used as one of '%s' (weasel-ts converts it to the part of its Go struct that is the other class's), but not inside an array or another value, which JavaScript shares as it is: its Go value holds the objects as '%s', which cannot also be the same value holding them as '%s'. Give the array (or value) the type it is used with from the start, such as '%s'.", src, dst, fn, tn, fn, tn, dst)
		return
	}
	if involvesClass(from) || involvesClass(to) {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents the objects of each class by a Go struct of the class's own, which no other object can be, so that 'instanceof' and printing tell them apart, and it does not convert an object of a class to a data shape or to another class (WSL-A-0003 rule 5). Create the value with 'new' of the expected class, or build an object of the expected type explicitly.", src, dst)
		return
	}
	if !involvesShape(from) {
		l.unsupported(node, "A value of type '%s' where the data shape '%s' is expected is not supported: weasel-ts represents a data shape by a Go struct, which only an object of that shape can be (WSL-A-0003 rule 5). Build an object of the expected type instead.", src, dst)
		return
	}
	if name, a, b, ok := literalDifference(innerShape(from), innerShape(to)); ok {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: the two have the same properties, but '%s' has the type '%s' in one and '%s' in the other. weasel-ts gives each literal type of a property its own Go struct, so that an object's struct says which member of a union it is and no value of a wider type can change it (WSL-A-0003 rule 5). Give the value the expected type from the start, or build a new object of the expected type.", src, dst, name, a, b)
		return
	}
	if name, a, b, ok := mixedDifference(innerShape(from), innerShape(to)); ok {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: the two have the same properties, but '%s' has the type '%s' in one and '%s' in the other. weasel-ts makes the members of a mixed union part of a data shape's Go struct, so that an object is never seen through a type that leaves out a member it may hold (WSL-A-0003 rule 5). Give the value the expected type from the start, or build a new object of the expected type.", src, dst, name, a, b)
		return
	}
	if name, ok := aliasDifference(innerShape(from), innerShape(to)); ok {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: the two have the same properties, but '%s' holds an array or a function whose type differs in the two, in the elements or in 'readonly'. An array put in the object through one type could be one that the other rules out (WSL-A-0003 rule 5). Give '%s' the same type in both, or build a new object of the expected type.", src, dst, name, name)
		return
	}
	if innerShape(from).Recursive() || innerShape(to).Recursive() {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported yet: weasel-ts represents each recursive data shape (one that refers to itself) by a Go struct of its own, even where two of them have the same properties (WSL-A-0003 rule 5). Use one type for both.", src, dst)
		return
	}
	l.unsupported(node, "%s", rule5Message(src, dst, name, to))
}

// involvesIface reports whether r is or contains an Iface.
func involvesIface(r typemap.Rep) bool {
	switch r.Kind() {
	case typemap.KindIface:
		return true
	case typemap.KindArray, typemap.KindOpt, typemap.KindNullish:
		return involvesIface(r.Elem())
	case typemap.KindFunc:
		for _, p := range r.Params() {
			if involvesIface(p) {
				return true
			}
		}
		return involvesIface(r.Result())
	}
	return false
}

// ifaceRule5 reports the value node, of type src and representation from,
// flowing into a slot of type dst and representation to, one of which is
// or contains a behavioural interface, where weasel-ts has no conversion
// (see rule5).
func (l *lowerer) ifaceRule5(node *tsast.Node, src, dst string, from, to typemap.Rep) {
	fi, ti := presentIface(from), presentIface(to)
	switch {
	case ti != nil && from.Kind() != typemap.KindArray && innerShape(from) != nil:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents an object of a data shape by a Go struct without methods, which cannot be a value of a behavioural interface (WSL-A-0003 rule 5). Write the object literal where the interface is its type, as in 'const o: %s = { … }'.", src, dst, dst)
	case fi != nil && ti != nil:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported yet: weasel-ts represents each behavioural interface by a Go interface, and a value of the first is one of the second only where it has each member of the second with the same Go type (a readonly property where the second lets it be assigned, a property or method of another type, or a method returning 'this' are not). Give the interfaces the same members, or let one extend the other without redeclaring them.", src, dst)
	case from.Kind() == typemap.KindArray || to.Kind() == typemap.KindArray || from.Kind() == typemap.KindFunc || to.Kind() == typemap.KindFunc:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: an object can be used as a value of a behavioural interface (weasel-ts converts it to a Go interface value), but not inside an array, a function or another value, which JavaScript shares as it is: its Go value holds the objects in their own representation. Give the array (or value) the type it is used with from the start, such as '%s'.", src, dst, dst)
	default:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents a value of a behavioural interface by a Go interface, which does not convert to a data shape or a class other than by 'instanceof' (WSL-A-0003 rule 5).", src, dst)
	}
}

// involvesClass reports whether r is or contains a Class.
func involvesClass(r typemap.Rep) bool {
	switch r.Kind() {
	case typemap.KindClass:
		return true
	case typemap.KindArray, typemap.KindOpt, typemap.KindNullish:
		return involvesClass(r.Elem())
	case typemap.KindFunc:
		for _, p := range r.Params() {
			if involvesClass(p) {
				return true
			}
		}
		return involvesClass(r.Result())
	}
	return false
}

// relatedClasses returns the names of the classes inside from and to (see
// innerClass), if they are different classes of one hierarchy, or a
// subclass of Error and Error itself (which a subclass of TypeError or
// RangeError is too), or "" and "".
func relatedClasses(from, to typemap.Rep) (string, string) {
	fc, tc := innerClass(from), innerClass(to)
	switch {
	case fc != nil && tc != nil && fc != tc && (fc.Inherits(tc) || tc.Inherits(fc)):
		return fc.Name(), tc.Name()
	case fc != nil && fc.IsError() && innerKind(to) == typemap.KindError:
		return fc.Name(), "Error"
	case tc != nil && tc.IsError() && innerKind(from) == typemap.KindError:
		return "Error", tc.Name()
	}
	return "", ""
}

// innerKind returns the kind of r, or of its elements or present value.
func innerKind(r typemap.Rep) typemap.Kind {
	for r.Kind() == typemap.KindArray || r.Kind() == typemap.KindOpt || r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Kind()
}

// innerClass returns the class of r, or of its elements or present value,
// or nil.
func innerClass(r typemap.Rep) *typemap.Class {
	for r.Kind() == typemap.KindArray || r.Kind() == typemap.KindOpt || r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Class()
}

// innerShape returns the shape of r, or of its elements or present value,
// or nil.
func innerShape(r typemap.Rep) *typemap.Shape {
	for r.Kind() == typemap.KindArray || r.Kind() == typemap.KindOpt || r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Shape()
}

// rule5Message is the message of rule5: a value of type src where type dst
// is expected, which has the representation to; name is the source text of
// the value, if it is short, for the suggestion.
func rule5Message(src, dst, name string, to typemap.Rep) string {
	msg := fmt.Sprintf("A value of type '%s' where type '%s' is expected is not supported yet: weasel-ts represents each data shape, a set of properties, by a Go struct of its own, and does not convert between shapes with different properties (WSL-A-0003 rule 5).", src, dst)
	if name == "" {
		name = "v"
	}
	array := false
	for to.Kind() == typemap.KindArray || to.Kind() == typemap.KindOpt || to.Kind() == typemap.KindNullish {
		array = array || to.Kind() == typemap.KindArray
		to = to.Elem()
	}
	if to.Kind() != typemap.KindStruct {
		return msg + " Build the value of the expected type explicitly."
	}
	elem := name
	if array {
		elem = "e"
	}
	var parts []string
	for i, f := range to.Shape().Fields() {
		if i == 3 {
			parts = append(parts, "…")
			break
		}
		parts = append(parts, fmt.Sprintf("%s: %s.%s", f.Name, elem, f.Name))
	}
	obj := "{ " + strings.Join(parts, ", ") + " }"
	if array {
		return msg + fmt.Sprintf(" Build new objects with the properties of the expected type instead, as in '%s.map((e) => (%s))'.", name, obj)
	}
	return msg + fmt.Sprintf(" Build a new object with the properties of the expected type instead, as in '%s'.", obj)
}
