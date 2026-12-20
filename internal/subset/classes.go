package subset

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Classes (WSL-T-0034): class declarations at the top level of the file,
// extending another or not (see hierarchy.go), with fields (parameter
// properties included),
// a constructor, methods, getters and setters, static fields and methods,
// and private names (#x). Whether a class has a representation is the
// type mapping's decision (typemap.Class); the checks here reject the
// syntax that has no lowering yet and the uses of a class and of 'this'
// that would not behave as in JavaScript:
//
//   - A class is a value only in 'new C(…)', 'x instanceof C' and 'C.m'
//     (a static member). A method is only called, never read as a value
//     (WSL-I-0005 decision D).
//   - A member named toString, valueOf or toJSON is not supported: it
//     changes how JavaScript converts the object to a string, a number or
//     JSON (printing with %s, %d and %j calls them), which the runtime does
//     not do.
//   - Until a new object has all its fields, 'this' may only read and
//     assign them (see thisKeyword): JavaScript would show a field that is
//     not assigned yet as undefined, where its Go field holds a zero value.

// msgMethodValue is the message for a method read without being called
// (decision D), given the receiver and the method name.
const msgMethodValue = "Reading the method '%[2]s' without calling it is not supported: JavaScript would call it with 'this' undefined. Call it inside an arrow function instead, as in '(x) => %[1]s.%[2]s(x)'."

// reservedMemberNames are the member names that change how JavaScript
// converts an object (see the top of this file), and __proto__.
var reservedMemberNames = map[string]string{
	"toString":  "it changes how JavaScript converts the object to a string (String(o), `${o}`, console.log's %s)",
	"valueOf":   "it changes how JavaScript converts the object to a number or string (console.log's %d)",
	"toJSON":    "it changes how JSON.stringify and console.log's %j write the object",
	"__proto__": "in an object, '__proto__' is the prototype",
}

// classDeclaration checks a class declaration: at the top level of the
// file, named, not generic, extending at most a class the program declares
// or the library's Error, TypeError or RangeError (WSL-T-0036, whose
// subclasses may not declare the members an error has, errorClassMembers),
// named by an identifier (implements clauses are only checked by tsc, and
// not walked), not merged with an interface or a namespace, in a program
// whose class fields have JavaScript's semantics (useDefineForClassFields).
// Its members are walked; then its instance type must map, unless a member
// was reported (an override that does not fit is reported there).
func (v *validator) classDeclaration(n *ast.Node) bool {
	d := n.AsClassDeclaration()
	name := n.Name()
	switch {
	case n.Parent == nil || n.Parent.Kind != ast.KindSourceFile:
		return v.reject(n, "Classes declared inside a function or block are not supported yet: declare the class at the top level of the file.")
	case name == nil:
		return v.reject(n, "Classes without a name are not supported yet.")
	case len(n.TypeParameters()) > 0:
		return v.reject(name, "Generic classes are not supported yet.")
	case !v.defineFields:
		return v.reject(name, "Classes need class fields with JavaScript's semantics, which tsc gives them for 'target' ES2022 or later: set 'target' to 'es2022' or later, or 'useDefineForClassFields' to true.")
	}
	s := v.c.SymbolAtLocation(name)
	if s.ClassDeclaration() == nil {
		return v.reject(name, "A class merged with an interface or namespace of the same name is not supported: give them different names.")
	}
	if base, e := v.c.BaseClass(s); e != nil {
		elem := ast.GetExtendsHeritageClauseElements(n)[0]
		switch {
		case len(elem.TypeArguments()) > 0:
			return v.reject(elem, "Extending a generic class is not supported yet.")
		case !ast.IsIdentifier(e):
			return v.reject(e, "A class can extend only a class named by an identifier, which the program declares at the top level.")
		case isErrorConstructor(base):
			// A subclass of Error, TypeError or RangeError (WSL-T-0036).
		case !base.IsZero() && isLibrary(base):
			return v.reject(e, "Extending '%s', which the library declares, is not supported yet: a class can extend only a class that the program declares, or Error, TypeError or RangeError.", e.Text())
		case !base.IsClass() || base.ClassDeclaration() == nil:
			return v.reject(e, "Extending '%s' is not supported: a class can extend only a class that the program declares.", e.Text())
		}
	}
	if mods := n.Modifiers(); mods != nil {
		v.walkAll(mods.Nodes)
	}
	reported := len(v.diags)
	if v.errorBaseOf(s) != "" {
		v.errorClassMembers(n)
	}
	for _, member := range d.Members.Nodes {
		v.walk(member)
	}
	// A member that was reported has made the class unsupported too; uses
	// of the class inside it may have been deferred to this check.
	if len(v.diags) == reported {
		v.checkType(name, nil, describe("class", name), v.c.DeclaredTypeOfSymbol(s), false, false)
	}
	return false
}

// memberName checks the name of a class member: an identifier, or a
// private name (#x) where allowPrivate, and not one of reservedMemberNames.
func (v *validator) memberName(n *ast.Node, allowPrivate bool) bool {
	name := n.Name()
	switch {
	case ast.IsPrivateIdentifier(name) && allowPrivate:
		return true
	case ast.IsPrivateIdentifier(name):
		return v.reject(name, "Private names are supported only on fields and methods yet.")
	case !ast.IsIdentifier(name):
		return v.propertyName(name)
	}
	if why, ok := reservedMemberNames[name.Text()]; ok && !ast.HasStaticModifier(n) {
		return v.reject(name, "A class member named '%s' is not supported: %s, which weasel-ts does not reproduce.", name.Text(), why)
	}
	return true
}

// propertyDeclaration checks a field: its name, no definite assignment
// assertion (x!: T), its modifiers, its type annotation and initializer, and
// that its type has a representation.
func (v *validator) propertyDeclaration(n *ast.Node) bool {
	if !v.memberName(n, true) {
		return false
	}
	p := n.AsPropertyDeclaration()
	if p.PostfixToken != nil && p.PostfixToken.Kind == ast.KindExclamationToken {
		return v.reject(n, "Definite assignment assertions ('%s!: …') are not supported: the field would be undefined until it is assigned, which its Go field cannot be. Assign it in the constructor, or give it an initializer.", n.Name().Text())
	}
	if mods := n.Modifiers(); mods != nil {
		v.walkAll(mods.Nodes)
	}
	m := v.mark()
	v.walk(p.Type)
	annotationFailed := v.since(m)
	m, denials := v.mark(), v.denials
	v.walk(p.Initializer)
	if annotationFailed || p.Type == nil && (v.since(m) || v.denials > denials) {
		return false
	}
	t := v.c.TypeOfSymbol(v.c.SymbolAtLocation(n.Name()))
	m = v.mark()
	v.checkType(n.Name(), p.Type, describe("field", n.Name()), t, false, false)
	if v.since(m) || p.Initializer != nil || !ast.HasStaticModifier(n) {
		return false
	}
	if r, err := v.m.Of(t); err == nil && !zeroIsUndefined(r) {
		// tsc requires an instance field to be assigned in the constructor,
		// but not a static one, which holds undefined until it is.
		return v.reject(n, "A static field without an initializer is not supported here: it is undefined until it is assigned, which a Go variable of type '%s' cannot be. Give it an initializer, or a type that includes undefined.", v.str(t))
	}
	return false
}

// constructorDeclaration checks a constructor: one with a body (no
// overloads), whose parameters (parameter properties included) and body are
// checked as a function's. It computes where in the body the new object
// has all its fields (see constructorSafety).
func (v *validator) constructorDeclaration(n *ast.Node) bool {
	if n.Body() == nil {
		return v.reject(n, "Constructor overloads are not supported yet.")
	}
	v.constructorSafety(n)
	if mods := n.Modifiers(); mods != nil {
		v.walkAll(mods.Nodes)
	}
	v.walkAll(n.Parameters())
	v.walk(n.Body())
	return false
}

// methodDeclaration checks a method: its name (a private name included),
// not optional, and then as a function (no overloads, async, generators or
// type parameters).
func (v *validator) methodDeclaration(n *ast.Node) bool {
	if n.Parent != nil && n.Parent.Kind == ast.KindObjectLiteralExpression {
		return v.literalMethod(n)
	}
	if n.Parent == nil || n.Parent.Kind != ast.KindClassDeclaration {
		return v.reject(n, "Methods are supported only in classes and object literals.")
	}
	if !v.memberName(n, true) {
		return false
	}
	if q := n.PostfixToken(); q != nil && q.Kind == ast.KindQuestionToken {
		return v.reject(n, "Optional methods are not supported yet.")
	}
	if n.Body() == nil && !ast.HasAbstractModifier(n) {
		return v.reject(n, "Method overloads are not supported yet.")
	}
	return v.function(n)
}

// accessorDeclaration checks a getter or setter: an instance member with a
// plain name, checked as a function.
func (v *validator) accessorDeclaration(n *ast.Node) bool {
	if p := n.Parent; p != nil && (p.Kind == ast.KindInterfaceDeclaration || p.Kind == ast.KindTypeLiteral) {
		return v.reject(n, "Getters and setters in interfaces and object types are not supported yet: declare a property instead, as in 'readonly %s: …'.", scanner.GetTextOfNode(n.Name()))
	}
	if n.Parent == nil || n.Parent.Kind != ast.KindClassDeclaration {
		return v.reject(n, "Getters and setters in object literals are not supported yet.")
	}
	if ast.HasStaticModifier(n) {
		return v.reject(n, "Static getters and setters are not supported yet.")
	}
	if !v.memberName(n, false) {
		return false
	}
	return v.function(n)
}

// memberModifier allows public, private, protected and override on class
// members and parameter properties, static on fields and methods
// (accessors report it themselves), and abstract on classes and methods.
func (v *validator) memberModifier(n *ast.Node) bool {
	p := n.Parent
	switch {
	case p == nil:
	case n.Kind == ast.KindAbstractKeyword && (p.Kind == ast.KindClassDeclaration || p.Kind == ast.KindMethodDeclaration):
		return false
	case n.Kind == ast.KindAbstractKeyword:
		return v.reject(n, "Abstract fields and accessors are not supported yet: declare an abstract method instead, as in 'abstract size(): number'.")
	case n.Kind == ast.KindStaticKeyword && (p.Kind == ast.KindPropertyDeclaration || p.Kind == ast.KindMethodDeclaration):
		return false
	case n.Kind != ast.KindStaticKeyword && isClassMember(p):
		return false
	case n.Kind != ast.KindStaticKeyword && p.Kind == ast.KindParameter && p.Parent != nil && p.Parent.Kind == ast.KindConstructor:
		return false
	}
	return v.reject(n, "%s.", unsupportedMessage(n.Kind))
}

// isClassMember reports whether n is a field, method, accessor or
// constructor of a class.
func isClassMember(n *ast.Node) bool {
	switch n.Kind {
	case ast.KindMethodDeclaration:
		return n.Parent == nil || n.Parent.Kind != ast.KindObjectLiteralExpression
	case ast.KindPropertyDeclaration, ast.KindGetAccessor, ast.KindSetAccessor, ast.KindConstructor:
		return true
	}
	return false
}

// --- Uses of classes ---

// programClass returns the class that the identifier n refers to, if it
// refers to a class that the program declares.
func (v *validator) programClass(n *ast.Node) (tsc.Symbol, bool) {
	if n == nil || !ast.IsIdentifier(n) {
		return tsc.Symbol{}, false
	}
	s := v.c.SymbolAtLocation(n)
	return s, s.IsClass() && !isLibrary(s)
}

// classReference checks a reference n to a class the program declares: a
// class is a value only as the callee of new, the right operand of
// instanceof, and the receiver of a static member (which propertyAccess
// checks).
func (v *validator) classReference(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	switch {
	case p == nil:
	case p.Kind == ast.KindNewExpression && p.Expression() == c,
		p.Kind == ast.KindBinaryExpression && p.AsBinaryExpression().OperatorToken.Kind == ast.KindInstanceOfKeyword && p.AsBinaryExpression().Right == c,
		p.Kind == ast.KindPropertyAccessExpression && p.Expression() == c:
		return v.staticInitializerUse(n, p)
	}
	return v.reject(n, "Using the class '%s' as a value is not supported yet: a class can be used in 'new %s(…)', in 'x instanceof %s' and to reach its static members.", n.Text(), n.Text(), n.Text())
}

// staticInitializerUse checks the use n of a class (whose parent, without
// parentheses, is p) in the initializer of one of its own static fields:
// JavaScript defines the static fields one by one, so code that the
// initializer runs (a static method, a constructor, a method) would see
// the static fields after it as undefined, where their Go variables hold
// zero values. Such a use is supported only where no static field follows;
// reading a static field (C.x) is, as tsc checks the order of those reads,
// and so is a use inside an arrow function that the field holds.
func (v *validator) staticInitializerUse(n, p *ast.Node) bool {
	var field *ast.Node
	for q := n.Parent; q != nil; q = q.Parent {
		if q.Kind == ast.KindArrowFunction {
			if pp, c := parentSkippingParens(q); pp != nil && pp.Kind == ast.KindPropertyDeclaration && pp.Initializer() == c {
				return true // stored, not run
			}
			continue // it may run during the initialization
		}
		if ast.IsFunctionLike(q) {
			return true
		}
		if q.Kind == ast.KindPropertyDeclaration {
			field = q
			break
		}
	}
	if field == nil || !ast.HasStaticModifier(field) || field.Parent == nil || v.c.SymbolAtLocation(field.Parent.Name()) != v.c.SymbolAtLocation(n) {
		return true
	}
	if p.Kind == ast.KindPropertyAccessExpression && !isCalleeSkippingParens(p) {
		if s := v.c.SymbolAtLocation(p.Name()); s.IsProperty() {
			return true
		}
	}
	later := false
	for _, m := range field.Parent.Members() {
		if m.Pos() > field.Pos() && m.Kind == ast.KindPropertyDeclaration && ast.HasStaticModifier(m) {
			later = true
		}
	}
	if !later {
		return true
	}
	return v.reject(n, "Here the class '%s' is supported only to read a static field: the code this would run could see the static fields declared after this one, which JavaScript has not defined yet (undefined), where weasel-ts has zero values. Initialize this field after the others.", n.Text())
}

// newClass checks new C(…) of a class the program declares: no type
// arguments, and the arguments as a call's, or as those of new Error(…)
// for a subclass of Error that passes them on to Error's constructor (see
// errorConstructorOf).
func (v *validator) newClass(n *ast.Node) bool {
	if len(n.TypeArguments()) > 0 {
		return v.reject(n, "Explicit type arguments are not supported yet.")
	}
	v.walk(n.Expression())
	if cls, ok := v.programClass(ast.SkipParentheses(n.Expression())); ok {
		if _, ok := v.errorConstructorOf(cls); ok {
			v.errorArguments(n.Arguments(), "new "+cls.Name())
			return false
		}
	}
	v.walkAll(n.Arguments())
	return false
}

// isClassInstance reports whether t is the instance type of a class with a
// representation, possibly null or undefined.
func (v *validator) isClassInstance(t tsc.Type) bool {
	_, ok := v.classOf(t)
	return ok
}

// classOf returns the class of t, the instance type of a class, possibly
// null or undefined.
func (v *validator) classOf(t tsc.Type) (*typemap.Class, bool) {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return nil, false
	}
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Class(), r.Kind() == typemap.KindClass
}

// classMember checks the property access n on an object of the class cls,
// or with static on the class itself (C.x): a field (read or written), a
// method (only called), or an accessor (read if it has a getter, written
// if it has a setter, which tsc checks for writes). The receiver is
// walked.
func (v *validator) classMember(n *ast.Node, cls *typemap.Class, static bool) bool {
	name := n.Name().Text()
	mem, ok := cls.Member(name, static)
	if !ok && !static && cls.IsError() && ast.IsIdentifier(n.Name()) {
		// A member that an error has from the library.
		return v.errorClassMember(n, name)
	}
	what := "class '" + cls.Name() + "'"
	if static {
		what = "the class '" + cls.Name() + "' itself"
	}
	if !ok {
		return v.reject(n, "The property '%s' of %s is not supported: only the members the class declares are.", name, what)
	}
	switch {
	case static && mem.Owner != cls && isWriteTarget(n):
		return v.reject(n, "Assigning the static field '%[1]s' through the class '%[2]s', which inherits it from '%[3]s', is not supported: JavaScript would give '%[2]s' a static field '%[1]s' of its own, apart from the one of '%[3]s'. Assign '%[3]s.%[1]s', or declare the static field in '%[2]s' too.", name, cls.Name(), mem.Owner.Name())
	case mem.Kind == tsc.MemberMethod && isWriteTarget(n):
		return v.reject(n, "Assigning the method '%s' is not supported: weasel-ts compiles a method once for all the objects of its class. Declare a field that holds a function instead, as in '%s = (x: number): number => …'.", name, name)
	case mem.Kind == tsc.MemberMethod && !isCalleeSkippingParens(n):
		recv := scannerText(n.Expression())
		return v.reject(n, msgMethodValue, recv, name)
	case mem.IsAccessor() && !mem.HasGet && !isWriteTarget(n):
		return v.reject(n, "Reading the property '%s', which has a setter but no getter, is not supported: JavaScript reads it as undefined.", name)
	case mem.IsAccessor() && ast.IsAssignmentTarget(n) && !isWriteTarget(n):
		return v.reject(n, "Assigning the accessor '%s' in a destructuring pattern is not supported yet: assign it on its own.", name)
	}
	v.walk(n.Expression())
	return false
}

// isCalleeSkippingParens reports whether n is the function expression of a
// call, in parentheses or not: (o.m)() calls o.m with this as o.m() does.
func isCalleeSkippingParens(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	return p != nil && p.Kind == ast.KindCallExpression && p.Expression() == c
}

// instanceOfClass checks x instanceof C for a class C the program declares:
// x must be an object of C, of a base class of C or of a subclass of C,
// which may be null or undefined (anything else is never an instance of C,
// as a class instance does not flow into another type), or a caught
// exception.
func (v *validator) instanceOfClass(n *ast.Node, cls tsc.Symbol) bool {
	b := n.AsBinaryExpression()
	m := v.mark()
	v.walk(b.Left)
	if v.since(m) {
		return false
	}
	v.walk(b.Right)
	t := v.typeOf(b.Left)
	if t.Kind() == tsc.KindUnknown || v.anyIn(t) {
		return false
	}
	want, err := v.m.Of(v.c.DeclaredTypeOfSymbol(cls))
	if err != nil {
		v.deferred++ // the class is reported at its declaration
		return false
	}
	if r, err := v.m.ValueOf(t); err == nil && want.Class().IsError() && (r.Kind() == typemap.KindError ||
		r.Kind() == typemap.KindNullish && r.Elem().Kind() == typemap.KindError) {
		return false // an error, which may be an object of the subclass
	}
	if u, ok := v.unionOf(t); ok {
		// A value of a union of object types: the class must be a member,
		// a subclass of a member class or a base class of one, or
		// TypeScript narrows the value to an intersection.
		c := want.Class()
		for _, m := range u.Members() {
			if mc := m.Class(); mc != nil && (mc.Inherits(c) || c.Inherits(mc)) {
				return false
			}
		}
		v.report(diag.UnsupportedSyntax, b.Left, "'instanceof %s' on a value of type '%s' is not supported: no member of the union is an object of '%s', of one of its base classes or of one of its subclasses.", cls.Name(), v.str(t), cls.Name())
		return false
	}
	if _, ok := v.ifaceOf(t); ok {
		// A value of a behavioural interface, which may hold an object of
		// the class if the class's objects are values of the interface;
		// otherwise TypeScript narrows it to an intersection.
		if !v.c.IsTypeAssignableTo(v.c.DeclaredTypeOfSymbol(cls), v.c.NonNullableType(t)) {
			v.report(diag.UnsupportedSyntax, b.Left, "'instanceof %s' on a value of type '%s' is not supported yet: an object of '%s' is not a value of '%s', so TypeScript narrows the value to an intersection of the two, which weasel-ts does not support.", cls.Name(), v.str(t), cls.Name(), v.str(v.c.NonNullableType(t)))
		}
		return false
	}
	if c, ok := v.classOf(t); !ok || !c.Inherits(want.Class()) && !want.Class().Inherits(c) {
		v.report(diag.UnsupportedSyntax, b.Left, "'instanceof %s' on a value of type '%s' is not supported: it is never an instance of '%s'. 'instanceof' with a class is supported on a value of that class, of one of its base classes or of one of its subclasses, which may be null or undefined, and on a caught exception.", cls.Name(), v.str(t), cls.Name())
	}
	return false
}

// --- 'this' ---

// thisType allows the type 'this' in a class's instance members (a method
// that returns this): without inheritance, it is the class. In a hierarchy
// it may only be the result type of a method or getter, where it is sound:
// only 'this' and calls of such methods have the type then, and the
// lowering converts their results to the subclass the checker sees.
func (v *validator) thisType(n *ast.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if isClassMember(p) && !ast.HasStaticModifier(p) {
			cls := v.enclosingClass(n)
			base, _ := v.c.BaseClass(cls)
			inHierarchy := v.hasSubclasses(cls) || !base.IsZero()
			if inHierarchy && !((p.Kind == ast.KindMethodDeclaration || p.Kind == ast.KindGetAccessor) && p.Type() == n) {
				v.report(diag.UnsupportedType, n, "In a class that extends another or is extended, the type 'this' is supported only as the result type of a method or getter: elsewhere TypeScript lets a value of the base class be assigned where the type is that of a subclass (through a value typed as the base), which weasel-ts could not convert. Name the class instead.")
			}
			return false
		}
		if p.Kind == ast.KindClassDeclaration || p.Kind == ast.KindSourceFile {
			break
		}
	}
	v.report(diag.UnsupportedType, n, "The type 'this' is supported only in a class's instance members.")
	return false
}

// thisKeyword checks a use of 'this': it is supported in a class's
// constructor, instance methods, accessors and instance field
// initializers, and in arrow functions inside them. Where the new object
// may not have all its fields yet (see unsafeThis), only reads and
// assignments of its fields are.
func (v *validator) thisKeyword(n *ast.Node) bool {
	var arrows []*ast.Node
	for p := n.Parent; p != nil; p = p.Parent {
		switch p.Kind {
		case ast.KindArrowFunction:
			arrows = append(arrows, p)
			continue
		case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindSourceFile:
			return v.reject(n, "'this' is supported only in a class's constructor, methods, accessors and field initializers, and in arrow functions inside them.")
		case ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
			if p.Parent != nil && p.Parent.Kind == ast.KindObjectLiteralExpression {
				return v.reject(n, "'this' in a method of an object literal is not supported: weasel-ts compiles the method to a Go closure, which does not see the object (and JavaScript would call it with another 'this' where the method is read without being called). Use a variable that holds the object, or a class.")
			}
			if !isClassMember(p) {
				break
			}
			fallthrough
		case ast.KindPropertyDeclaration, ast.KindConstructor:
			if ast.HasStaticModifier(p) {
				return v.reject(n, "'this' in a static member is not supported yet: name the class instead.")
			}
			if _, err := v.m.Of(v.c.DeclaredTypeOfSymbol(v.enclosingClass(n))); err != nil {
				return true // the class is reported at its declaration
			}
			if why := v.unsafeThis(n, p, arrows); why != "" {
				return v.reject(n, "%s", why)
			}
			if cls := v.enclosingClass(n); p.Kind == ast.KindConstructor && v.hasSubclasses(cls) &&
				(len(arrows) == 0 || !isStoredFunction(arrows[len(arrows)-1], p)) {
				if why := v.constructionProblem(n, cls, map[*ast.Node]bool{}); why != "" {
					return v.reject(n, "%s", why)
				}
			}
			return true
		case ast.KindClassStaticBlockDeclaration, ast.KindComputedPropertyName, ast.KindDecorator, ast.KindParameter:
			if p.Kind == ast.KindParameter && p.Parent != nil && p.Parent.Kind != ast.KindArrowFunction {
				return v.reject(n, "'this' in a parameter's default value is not supported yet.")
			}
		}
	}
	return v.reject(n, "'this' is not supported here.")
}

// unsafeThis returns why the use n of 'this' in the class member member
// (inside the arrow functions arrows, innermost first) is not supported, or
// "" if it is.
//
// JavaScript defines every field of a new object when the object is
// created, holding undefined until its initializer runs or the constructor
// assigns it, and runs the field initializers before the constructor's
// body. In Go the fields hold zero values. The difference shows wherever
// code sees a field before it is assigned: tsc reports a direct read
// (TS2729, TS2565), but not a method call, a getter, a printed or passed
// 'this', or an arrow function that is called. So, in a field
// initializer, and in the constructor until every field without an
// initializer has been assigned (see constructorSafety), 'this' may only
// be the object of a field read or write (this.x, not of a field holding
// a function, which could be called), except inside an arrow function that
// is stored, not run: the initializer of a field, or the value assigned to
// a field (this.f = () => …).
func (v *validator) unsafeThis(n, member *ast.Node, arrows []*ast.Node) string {
	switch member.Kind {
	case ast.KindPropertyDeclaration:
	case ast.KindConstructor:
		if v.safeInConstructor(n, member) {
			return ""
		}
	default:
		return ""
	}
	switch {
	case len(arrows) > 0 && isStoredFunction(arrows[len(arrows)-1], member):
		return ""
	case len(arrows) == 0 && v.isFieldAccess(n):
		// Not in an arrow function, which may run where tsc does not
		// check that the field is assigned.
		return ""
	}
	if member.Kind == ast.KindPropertyDeclaration {
		return "In a field initializer, 'this' is supported only to read or assign a field ('this.x'), or inside an arrow function that the field holds: the object is still being built, and JavaScript would show the fields that are not initialized yet as undefined (or missing), where weasel-ts has zero values. Compute the value in the constructor instead."
	}
	return fmt.Sprintf("Here 'this' is supported only to read or assign a field ('this.x'): until the constructor has assigned %s, JavaScript would show it as undefined, where weasel-ts has a zero value. Assign every field without an initializer first, in statements of the constructor's own body, or give it an initializer.", quoteNames(v.unassigned[member]))
}

// isFieldAccess reports whether the 'this' n is the object of a property
// access of a field (this.x, this.#x) that does not hold a function, or of
// any field that is being assigned.
func (v *validator) isFieldAccess(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	if p == nil || p.Kind != ast.KindPropertyAccessExpression || p.Expression() != c {
		return false
	}
	cls, ok := v.classOf(v.typeOf(n))
	if !ok {
		return false
	}
	mem, ok := cls.Member(p.Name().Text(), false)
	if !ok && cls.IsError() && (p.Name().Text() == "name" || p.Name().Text() == "message") {
		// The error's name or message, which runs no code.
		return true
	}
	if !ok || mem.Kind != tsc.MemberField {
		return false
	}
	return mem.Rep.Kind() != typemap.KindFunc || isWriteTarget(p) && !isCompound(p)
}

// isCompound reports whether n, a write target, is assigned with a
// compound assignment, ++ or --, which read it too.
func isCompound(n *ast.Node) bool {
	p, _ := parentSkippingParens(n)
	return p != nil && !(p.Kind == ast.KindBinaryExpression && p.AsBinaryExpression().OperatorToken.Kind == ast.KindEqualsToken)
}

// isStoredFunction reports whether the arrow function f, inside the class
// member member, is stored rather than run where it is written: it is the
// initializer of the field member, or the value of a statement
// this.f = (…) => … of the constructor member's body.
func isStoredFunction(f, member *ast.Node) bool {
	p, c := parentSkippingParens(f)
	switch {
	case p == member:
		return member.Kind == ast.KindPropertyDeclaration && member.Initializer() == c
	case p.Kind == ast.KindBinaryExpression:
		b := p.AsBinaryExpression()
		left := ast.SkipParentheses(b.Left)
		return b.OperatorToken.Kind == ast.KindEqualsToken && b.Right == c && left.Kind == ast.KindPropertyAccessExpression &&
			ast.SkipParentheses(left.Expression()).Kind == ast.KindThisKeyword && p.Parent != nil && p.Parent.Kind == ast.KindExpressionStatement
	}
	return false
}

// constructorSafety computes, for the constructor ctor, the fields that the
// body must assign before the object is complete (unassigned): the
// instance fields without an initializer whose Go zero value is not
// undefined, which JavaScript would show as undefined until they are
// assigned. It records the index of the first statement of the body from
// which on all of them are assigned by earlier statements of the body
// itself of the form this.x = e (safeFrom), or the number of statements if
// that never happens. A field the body assigns only in a nested block does
// not count.
func (v *validator) constructorSafety(ctor *ast.Node) {
	cls := ctor.Parent
	var missing []string
	need := map[string]bool{}
	for _, m := range cls.Members() {
		if m.Kind != ast.KindPropertyDeclaration || ast.HasStaticModifier(m) || m.Initializer() != nil {
			continue
		}
		r, err := v.m.Of(v.c.TypeOfSymbol(v.c.SymbolAtLocation(m.Name())))
		if err != nil || zeroIsUndefined(r) {
			continue
		}
		missing = append(missing, m.Name().Text())
		need[m.Name().Text()] = true
	}
	v.unassigned[ctor] = missing
	stmts := ctor.Body().Statements()
	if len(need) == 0 {
		v.safeFrom[ctor] = 0
		return
	}
	for i, s := range stmts {
		if s.Kind != ast.KindExpressionStatement {
			continue
		}
		e := ast.SkipParentheses(s.Expression())
		if e.Kind != ast.KindBinaryExpression || e.AsBinaryExpression().OperatorToken.Kind != ast.KindEqualsToken {
			continue
		}
		left := ast.SkipParentheses(e.AsBinaryExpression().Left)
		if left.Kind != ast.KindPropertyAccessExpression || ast.SkipParentheses(left.Expression()).Kind != ast.KindThisKeyword {
			continue
		}
		delete(need, left.Name().Text())
		if len(need) == 0 {
			v.safeFrom[ctor] = i + 1
			return
		}
	}
	v.safeFrom[ctor] = len(stmts)
}

// safeInConstructor reports whether the 'this' n in the constructor ctor
// is in a statement of the body from which on the object has all its
// fields (see constructorSafety).
func (v *validator) safeInConstructor(n, ctor *ast.Node) bool {
	stmts := ctor.Body().Statements()
	for p := n; p != nil && p != ctor; p = p.Parent {
		if p.Parent == ctor.Body() {
			for i, s := range stmts {
				if s == p {
					return i >= v.safeFrom[ctor]
				}
			}
		}
	}
	return false
}

// zeroIsUndefined reports whether the Go zero value of representation r
// is undefined: an rt.Opt for undefined, an rt.Nullish, or a reference that
// may be undefined.
func zeroIsUndefined(r typemap.Rep) bool {
	switch {
	case r.Kind() == typemap.KindNullish:
		return true
	case r.Kind() == typemap.KindOpt, r.IsReference():
		return r.Absent().Kind() == typemap.KindUndefined
	}
	return false
}

// quoteNames writes names as 'a', 'b' and 'c'.
func quoteNames(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = "'" + n + "'"
	}
	if len(q) == 1 {
		return q[0]
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}
