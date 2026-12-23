package lower

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Printing objects and property order (WSL-I-0005 decision B, WSL-A-0003
// rule 6).
//
// console.log prints an object's properties in its property order: the
// order written in the object literal that created it, with an optional
// property that is first assigned later appended. The runtime learns an
// object's properties through methods generated on its struct (rt.Object):
// JSObject returns a table of the struct (rt.ObjectType: the properties'
// names, which are optional, and at which depths their absent values are
// null), and JSProp the value of a property by index.
//
// Only the shapes that a program may print get them: those of the console
// arguments, and the shapes of their properties, found by printedShapes
// before any code is lowered. So do the shapes whose keys Object.keys lists,
// which need the order too (see objectfuncs.go). For each such shape, the order analysis
// (decideOrders) looks at every place that gives its objects properties,
// which are every object literal of the shape (one struct is shared by every
// structurally equal type, so this is every literal of the structure) and
// every assignment of an optional property:
//
//   - if no optional property is ever assigned, and the orders written in
//     the literals are all consistent with one order of all the
//     properties, every object has its properties in that order (skipping
//     the missing ones), which the table holds: the struct is unchanged;
//   - otherwise the shape is Ordered: the struct gets a field jsOrder (an
//     rt.Order, the property indices in order), which each literal sets to a
//     constant and each assignment of an optional property extends with
//     Order.Add (which keeps the position of a property that is already
//     there: JavaScript keeps it, and delete is not supported).
//
// Spread literals ({ ...a, x: 1 }) and object rest elements
// ({ a, ...rest } = o) build objects from other objects (see spread.go):
// the new object's property order follows its source's. So the analysis
// also decides the order of the shapes that are spread into a shape it
// decides (it decides the shapes that matter), and a spread site counts as
// one more order of the new object's shape: its written properties and the
// source's fixed order, a later property keeping an earlier one's position.
// The site has no fixed order (and makes the shape Ordered) if a source is
// Ordered, if a source is the shape itself (directly or through others),
// or if a property that a source may lack (optional, or the source may be
// null or undefined) is written again by a later part: its position then
// depends on whether the source has it.
//
// The objects of a class (classes.go) need none of this: every property
// they can have is a field of the class, defined when the object is
// constructed, in the class's definition order, which their table holds.
// Only whether a class may be printed is collected (printedClasses), and
// its table lists its accessors too, for %o.

// objectFacts are the facts about the program's objects that printing them
// needs (see above).
type objectFacts struct {
	// printed holds the shapes whose objects the program may print.
	printed map[*typemap.Shape]bool
	// printedClasses holds the classes whose objects the program may
	// print: with a class in a hierarchy, every class of the hierarchy,
	// since a value of one class may be an object of any of its
	// subclasses, which prints as its own (see family).
	printedClasses map[*typemap.Class]bool
	// family returns the classes of the hierarchy of a class, or the class
	// alone.
	family func(*typemap.Class) []*typemap.Class
	// printedIfaces holds the behavioural interfaces whose values the
	// program may print, and printedLits the object literals whose
	// objects it may print: those of a printed interface (see
	// collectImplementers).
	printedIfaces map[*typemap.Iface]bool
	printedLits   map[*litInfo]bool
	// keyed holds the shapes whose objects the program may pass to
	// Object.keys (see objectfuncs.go).
	keyed map[*typemap.Shape]bool
	// orders holds, per shape, the property order of each of its object
	// literals (field indices).
	orders map[*typemap.Shape][][]int
	// sites holds, per shape, the spread literals and object rest elements
	// that build its objects.
	sites map[*typemap.Shape][]spreadSite
	// adds holds the shapes whose optional properties are assigned.
	adds map[*typemap.Shape]bool
	// order holds the property order of each shape whose order matters
	// (a printed or keyed shape, or one spread into such a shape) and that is not
	// Ordered: the field indices as runes, "" for the fields' order.
	order map[*typemap.Shape]string
}

// spreadSite is a spread literal or object rest element: its parts in
// order.
type spreadSite struct {
	parts []sitePart
}

// sitePart is a written property (field, a field index of the new object's
// shape) or a spread source (src, with field -1).
type sitePart struct {
	field int
	src   *typemap.Shape
	// absent reports that the source may be null or undefined.
	absent bool
	// exclude holds the properties that an object rest element leaves out.
	exclude []string
}

// analyzeObjects gathers the objectFacts of the file and decides which
// shapes are Ordered. It runs after the shapes are named and before
// anything is lowered.
func (l *lowerer) analyzeObjects() {
	f := &objectFacts{
		printed:        map[*typemap.Shape]bool{},
		printedClasses: map[*typemap.Class]bool{},
		printedIfaces:  map[*typemap.Iface]bool{},
		printedLits:    map[*litInfo]bool{},
		keyed:          map[*typemap.Shape]bool{},
		orders:         map[*typemap.Shape][][]int{},
		sites:          map[*typemap.Shape][]spreadSite{},
		adds:           map[*typemap.Shape]bool{},
		order:          map[*typemap.Shape]string{},
		family: func(c *typemap.Class) []*typemap.Class {
			info := l.classInfos[c]
			if info == nil || !info.hier {
				return []*typemap.Class{c}
			}
			var out []*typemap.Class
			for _, k := range info.family() {
				out = append(out, k.cls)
			}
			return out
		},
	}
	l.objs = f
	walk(l.file.AsNode(), func(n *tsast.Node) {
		switch n.Kind {
		case tsast.KindCallExpression:
			callee := skipParens(n.Expression())
			if elem, ok := l.stringifiedElem(n, callee); ok {
				f.collectPrinted(elem)
				return
			}
			if name, ok := l.a.objectFunction(n); ok {
				if r, err := l.m.ValueOf(l.typeAt(n.Arguments()[0])); err == nil && name == "keys" {
					f.collectKeyed(r)
				}
				return
			}
			if callee.Kind != tsast.KindPropertyAccessExpression || !l.isConsole(callee.Expression()) {
				return
			}
			for _, a := range n.Arguments() {
				e := a
				if a.Kind == tsast.KindSpreadElement {
					e = a.Expression()
				}
				if a.Kind == tsast.KindSpreadElement {
					f.collectPrinted(l.yielded(e))
					continue
				}
				if ref := l.staleRef(e); ref != nil {
					for _, r := range l.st.keys[l.st.nodes[ref].key].reps {
						f.collectPrinted(r)
					}
				}
				r, err := l.m.ValueOf(l.typeAt(e))
				if err != nil {
					continue
				}
				f.collectPrinted(r)
			}
		case tsast.KindObjectLiteralExpression:
			if tsast.IsAssignmentTarget(n) {
				// A destructuring pattern; its rest element is a site.
				if s, site, ok := l.assignmentRestSite(n); ok {
					f.sites[s] = append(f.sites[s], site)
				}
				return
			}
			l.registerLit(n)
			s := l.literalShape(n)
			if s == nil {
				return // reported by objectLiteral
			}
			if hasSpreadAssignment(n) {
				if site, ok := l.spreadSiteOf(n, s); ok {
					f.sites[s] = append(f.sites[s], site)
				}
				return
			}
			var order []int
			for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
				fld, ok := s.Field(p.Name().Text())
				if !ok {
					return // reported by objectLiteral (rule 5)
				}
				order = append(order, fld.Index)
			}
			f.orders[s] = append(f.orders[s], order)
		case tsast.KindBindingElement:
			if s, site, ok := l.bindingRestSite(n); ok {
				f.sites[s] = append(f.sites[s], site)
			}
		case tsast.KindPropertyAccessExpression:
			// o.p = v, and o.p as a target of a destructuring assignment.
			if !l.isShapeAccess(n) {
				return
			}
			if t := tsast.GetAssignmentTarget(n); t == nil || t.Kind != tsast.KindBinaryExpression || t.AsBinaryExpression().OperatorToken.Kind != tsast.KindEqualsToken {
				return
			}
			if s, fld, ok := l.shapeField(n); ok && fld.Optional {
				f.adds[s] = true
			}
		}
	})
	l.reportErrorClasses()
	l.collectImplementers()
	l.decideOrders()
}

// collectImplementers adds the objects that a value of each printed
// behavioural interface may hold to the printed ones: every class whose
// objects TypeScript lets be assigned to the interface (and its
// subclasses), and every object literal whose type does. That is more
// than flows into it, but never less: every value that does has such a
// type. Their properties are printed too, which may print more
// interfaces, hence the fixed point.
func (l *lowerer) collectImplementers() {
	f := l.objs
	done := map[*typemap.Iface]bool{}
	for {
		var todo []*typemap.Iface
		for _, i := range l.m.Ifaces() {
			if f.printedIfaces[i] && !done[i] {
				todo = append(todo, i)
			}
		}
		if len(todo) == 0 {
			return
		}
		for _, i := range todo {
			done[i] = true
			classes, lits := l.implementers(i)
			for _, info := range classes {
				f.collectPrinted(typemap.ClassRep(info.cls))
			}
			for _, lit := range lits {
				if f.printedLits[lit] {
					continue
				}
				f.printedLits[lit] = true
				for _, fld := range lit.fields {
					if !fld.holdsFunction() {
						f.collectPrinted(fld.member.Rep)
					}
				}
			}
		}
	}
}

// spreadSiteOf returns the site of the spread literal n, which builds
// objects of the shape s.
func (l *lowerer) spreadSiteOf(n *tsast.Node, s *typemap.Shape) (spreadSite, bool) {
	var site spreadSite
	for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
		if p.Kind != tsast.KindSpreadAssignment {
			fld, ok := s.Field(p.Name().Text())
			if !ok {
				return site, false // reported by newObject (rule 5)
			}
			site.parts = append(site.parts, sitePart{field: fld.Index})
			continue
		}
		r, err := l.m.ValueOf(l.typeAt(p.Expression()))
		if err != nil {
			return site, false // reported by the validator
		}
		part, ok := sourcePart(r)
		if !ok {
			continue // the literal undefined or null: nothing to spread
		}
		if ref := l.staleRef(p.Expression()); ref != nil && l.staleValues(ref).absent() {
			part.absent = true
		}
		site.parts = append(site.parts, part)
	}
	return site, true
}

// sourcePart returns the site part of a spread source of representation r.
func sourcePart(r typemap.Rep) (sitePart, bool) {
	absent := false
	if r.Kind() == typemap.KindNullish {
		r, absent = r.Elem(), true
	}
	if r.Kind() != typemap.KindStruct {
		return sitePart{}, false
	}
	return sitePart{field: -1, src: r.Shape(), absent: absent || !r.Absent().IsZero()}, true
}

// bindingRestSite returns the site of the binding element n, if it is the
// rest element of an object binding pattern, and the shape it builds.
func (l *lowerer) bindingRestSite(n *tsast.Node) (*typemap.Shape, spreadSite, bool) {
	be := n.AsBindingElement()
	pat := n.Parent
	if be.DotDotDotToken == nil || pat.Kind != tsast.KindObjectBindingPattern || n.Name() == nil || !tsast.IsIdentifier(n.Name()) {
		return nil, spreadSite{}, false
	}
	r, err := l.m.Of(l.c.TypeOfSymbol(l.c.SymbolAtLocation(n.Name())))
	src, err2 := l.m.ValueOf(l.c.TypeAtLocation(pat))
	if err != nil || err2 != nil || r.Kind() != typemap.KindStruct {
		return nil, spreadSite{}, false
	}
	part, ok := sourcePart(src)
	if !ok {
		return nil, spreadSite{}, false
	}
	for _, e := range pat.AsBindingPattern().Elements.Nodes {
		if e != n {
			key := e.Name()
			if p := e.AsBindingElement().PropertyName; p != nil {
				key = p
			}
			part.exclude = append(part.exclude, key.Text())
		}
	}
	return r.Shape(), spreadSite{parts: []sitePart{part}}, true
}

// assignmentRestSite returns the site of the rest element of the object
// literal n, a destructuring assignment pattern, if it has one, and the
// shape it builds. The validator allows a rest element only in a pattern
// that is assigned directly (({ a, ...rest } = o)), whose source is the
// assignment's right operand.
func (l *lowerer) assignmentRestSite(n *tsast.Node) (*typemap.Shape, spreadSite, bool) {
	props := n.AsObjectLiteralExpression().Properties.Nodes
	if len(props) == 0 || props[len(props)-1].Kind != tsast.KindSpreadAssignment {
		return nil, spreadSite{}, false
	}
	parent, child := n.Parent, n
	for parent.Kind == tsast.KindParenthesizedExpression {
		parent, child = parent.Parent, parent
	}
	if parent.Kind != tsast.KindBinaryExpression || parent.AsBinaryExpression().Left != child {
		return nil, spreadSite{}, false
	}
	rest := props[len(props)-1]
	r, err := l.m.Of(l.c.TypeAtLocation(rest.Expression()))
	src, err2 := l.m.ValueOf(l.c.TypeAtLocation(parent.AsBinaryExpression().Right))
	if err != nil || err2 != nil || r.Kind() != typemap.KindStruct {
		return nil, spreadSite{}, false
	}
	part, ok := sourcePart(src)
	if !ok {
		return nil, spreadSite{}, false
	}
	for _, p := range props[:len(props)-1] {
		part.exclude = append(part.exclude, p.Name().Text())
	}
	return r.Shape(), spreadSite{parts: []sitePart{part}}, true
}

// decideOrders decides, for every shape whose order matters (a printed or
// keyed shape, or one spread into such a shape), whether its objects carry their
// own order (Ordered), and otherwise their fixed order (see the top of this
// file). A shape is decided after the shapes spread into it.
func (l *lowerer) decideOrders() {
	f := l.objs
	matters := map[*typemap.Shape]bool{}
	var mark func(s *typemap.Shape)
	mark = func(s *typemap.Shape) {
		if matters[s] {
			return
		}
		matters[s] = true
		for _, site := range f.sites[s] {
			for _, p := range site.parts {
				if p.src != nil {
					mark(p.src)
				}
			}
		}
	}
	shapes := l.m.Shapes()
	for _, s := range shapes {
		if f.printed[s] || f.keyed[s] {
			mark(s)
		}
	}
	decided := map[*typemap.Shape]bool{}
	for {
		progress, pending := false, false
		for _, s := range shapes {
			if !matters[s] || decided[s] {
				continue
			}
			ready := true
			for _, site := range f.sites[s] {
				for _, p := range site.parts {
					if p.src != nil && p.src != s && !decided[p.src] {
						ready = false
					}
				}
			}
			if !ready {
				pending = true
				continue
			}
			l.decideOrder(s)
			decided[s], progress = true, true
		}
		if !pending {
			return
		}
		if !progress {
			// The rest spread into each other: their orders depend on
			// each other's.
			for _, s := range shapes {
				if matters[s] && !decided[s] {
					s.SetOrdered()
					decided[s] = true
				}
			}
			return
		}
	}
}

// decideOrder decides the order of the shape s, once the shapes spread into
// it are decided.
func (l *lowerer) decideOrder(s *typemap.Shape) {
	f := l.objs
	if f.adds[s] {
		s.SetOrdered()
		return
	}
	orders := f.orders[s]
	var self []spreadSite // the sites that spread s itself into s
	for _, site := range f.sites[s] {
		if site.spreads(s) {
			self = append(self, site)
			continue
		}
		seq, ok := l.siteOrder(site, s, nil)
		if !ok {
			s.SetOrdered()
			return
		}
		orders = append(orders, seq)
	}
	order, ok := fixedOrder(len(s.Fields()), orders)
	if !ok {
		s.SetOrdered()
		return
	}
	// A site that spreads s into s ({ ...state, n: 1 }, state of the same
	// shape) keeps the fixed order if it builds its objects in that order
	// from a source in that order.
	fixed := make([]int, len(s.Fields()))
	for i := range fixed {
		fixed[i] = i
	}
	if order != "" {
		fixed = fixed[:0]
		for _, r := range order {
			fixed = append(fixed, int(r))
		}
	}
	for _, site := range self {
		if seq, ok := l.siteOrder(site, s, fixed); !ok || !slices.Equal(seq, fixed) {
			s.SetOrdered()
			return
		}
	}
	f.order[s] = order
}

// spreads reports whether the site spreads an object of shape s.
func (site spreadSite) spreads(s *typemap.Shape) bool {
	for _, p := range site.parts {
		if p.src == s {
			return true
		}
	}
	return false
}

// siteOrder returns the order of the properties of the objects of shape s
// that site builds, if it is fixed (see the top of this file). self, if not
// nil, is the fixed order of s, for a site that spreads s itself.
func (l *lowerer) siteOrder(site spreadSite, s *typemap.Shape, self []int) ([]int, bool) {
	var seq []int
	seen := map[int]bool{}
	// optional holds the properties whose first part may not have them.
	optional := map[int]bool{}
	add := func(i int, opt bool) bool {
		if seen[i] {
			return !optional[i]
		}
		seen[i], optional[i] = true, opt
		seq = append(seq, i)
		return true
	}
	for _, p := range site.parts {
		if p.src == nil {
			if !add(p.field, false) {
				return nil, false
			}
			continue
		}
		fields := s.Fields()
		switch {
		case p.src == s && self == nil, p.src.Ordered():
			return nil, false
		case p.src == s:
			ordered := make([]typemap.Field, len(self))
			for i, j := range self {
				ordered[i] = fields[j]
			}
			fields = ordered
		default:
			fields = l.fixedFields(p.src)
		}
		for _, fa := range fields {
			if excluded(p.exclude, fa.Name) {
				continue
			}
			fld, ok := s.Field(fa.Name)
			if !ok {
				return nil, false // reported by newObject (rule 5)
			}
			if !add(fld.Index, fa.Optional || p.absent) {
				return nil, false
			}
		}
	}
	return seq, true
}

// collectPrinted adds the shapes in r, a printed value's representation, to
// printed: a printed object's properties are printed too.
func (f *objectFacts) collectPrinted(r typemap.Rep) {
	switch r.Kind() {
	case typemap.KindOpt, typemap.KindNullish, typemap.KindArray, typemap.KindMap, typemap.KindSet, typemap.KindDict:
		for _, e := range r.Elems() {
			f.collectPrinted(e)
		}
	case typemap.KindStruct, typemap.KindTuple:
		s := structOf(r)
		if f.printed[s] {
			return
		}
		f.printed[s] = true
		for _, fld := range s.Fields() {
			f.collectPrinted(fld.Rep)
		}
	case typemap.KindIface:
		f.printedIfaces[r.Iface()] = true // see collectImplementers
	case typemap.KindUnion:
		for _, m := range r.Union().Members() {
			f.collectPrinted(m)
		}
	case typemap.KindClass:
		if f.printedClasses[r.Class()] {
			return
		}
		family := f.family(r.Class())
		for _, c := range family {
			f.printedClasses[c] = true
		}
		for _, c := range family {
			for _, fld := range c.Fields() {
				if !fld.Hidden {
					f.collectPrinted(fld.Rep)
				}
			}
		}
	}
}

// fixedOrder returns the one order of n properties that every order in
// orders follows, if there is one: the precedences that the orders write
// must not form a cycle. Among the orders that follow them, it takes the
// one that keeps the fields' order where they leave it open. The result is
// the field indices as runes, or "" for the fields' order.
func fixedOrder(n int, orders [][]int) (string, bool) {
	after := make([][]int, n) // after[i]: the properties that follow i directly
	before := make([]int, n)  // the number of properties that precede i directly
	for _, o := range orders {
		for k := 1; k < len(o); k++ {
			a, b := o[k-1], o[k]
			if !slices.Contains(after[a], b) {
				after[a] = append(after[a], b)
				before[b]++
			}
		}
	}
	var out []rune
	done := make([]bool, n)
	for len(out) < n {
		next := -1
		for i := range n {
			if !done[i] && before[i] == 0 {
				next = i
				break
			}
		}
		if next < 0 {
			return "", false // a cycle: two literals write two properties in different orders
		}
		done[next] = true
		out = append(out, rune(next))
		for _, b := range after[next] {
			before[b]--
		}
	}
	for i, r := range out {
		if int(r) != i {
			return string(out), true
		}
	}
	return "", true
}

// shapeField returns the shape and field of the property access n (o.p) on
// a data shape, as the checker types o.
func (l *lowerer) shapeField(n *tsast.Node) (*typemap.Shape, typemap.Field, bool) {
	if n.Kind != tsast.KindPropertyAccessExpression {
		return nil, typemap.Field{}, false // t[0] = v, on a tuple
	}
	r, err := l.m.ValueOf(l.typeAt(n.Expression()))
	if err != nil || present(r).Kind() != typemap.KindStruct {
		return nil, typemap.Field{}, false
	}
	s := present(r).Shape()
	fld, ok := s.Field(n.Name().Text())
	return s, fld, ok
}

// addsProperty reports whether assigning the property n (o.p = v) may add
// it to its object's own property order, and returns its field: an optional
// property of an Ordered shape.
func (l *lowerer) addsProperty(n *tsast.Node) (typemap.Field, bool) {
	s, fld, ok := l.shapeField(n)
	return fld, ok && s.Ordered() && fld.Optional
}

// orderAdd returns the statement that adds the property fld to the order
// of the object obj, an expression that may be evaluated again:
// obj.jsOrder.Add(i).
func orderAdd(obj ast.Expr, fld typemap.Field) ast.Stmt {
	order := &ast.SelectorExpr{X: operand(obj, precPrimary), Sel: ident(typemap.OrderField)}
	return &ast.ExprStmt{X: methodCall(order, "Add", intLit(int64(fld.Index)))}
}

// literalOrder returns the value of the order field of an object literal
// of an Ordered shape: its fields' indices, as runes, in the order written.
func literalOrder(fields []typemap.Field) ast.Expr {
	rs := make([]rune, len(fields))
	for i, f := range fields {
		rs[i] = rune(f.Index)
	}
	return &ast.BasicLit{Kind: token.STRING, Value: strconv.QuoteToASCII(string(rs))}
}

// checkPrinted reports an internal error if a console argument of
// representation r holds a shape that printedShapes did not find: its
// objects would have no table or order.
func (l *lowerer) checkPrinted(r typemap.Rep, n *tsast.Node) {
	switch r.Kind() {
	case typemap.KindOpt, typemap.KindNullish, typemap.KindArray, typemap.KindMap, typemap.KindSet, typemap.KindDict:
		for _, e := range r.Elems() {
			l.checkPrinted(e, n)
		}
	case typemap.KindStruct, typemap.KindTuple:
		if !l.objs.printed[structOf(r)] {
			l.internal(n, "printing %s, which the analysis of printed objects did not find", r)
		}
	case typemap.KindClass:
		if !l.objs.printedClasses[r.Class()] {
			l.internal(n, "printing %s, which the analysis of printed objects did not find", r)
		}
	case typemap.KindIface:
		if !l.objs.printedIfaces[r.Iface()] {
			l.internal(n, "printing %s, which the analysis of printed objects did not find", r)
		}
	case typemap.KindUnion:
		for _, m := range r.Union().Members() {
			l.checkPrinted(m, n)
		}
	}
}

// printDecls returns, for each shape that the generated code declares
// (decls) and the program may print, the declarations that describe its
// objects to the runtime (see rt.Object):
//
//	var Point_js = rt.ObjectType{Props: []rt.Prop{{Name: "x"}, {Name: "y"}}}
//
//	func (o *Point) JSObject() *rt.ObjectType {
//		if o == nil {
//			return nil
//		}
//		return &Point_js
//	}
//
//	func (o *Point) JSProp(i int) any {
//		switch i {
//		case 0:
//			return o.x
//		…
//		}
//		return nil
//	}
//
// and, for an Ordered shape, func (o *Point) JSOrder() rt.Order. The table
// of a tuple says so (Tuple: true) and gives its elements no names. A shape
// passed to Object.keys gets the same declarations, printed or not, and
// JSHas (hasDecl).
func (l *lowerer) printDecls(shapes []*typemap.Shape) []ast.Decl {
	var out []ast.Decl
	for _, s := range shapes {
		if !l.objs.printed[s] && !l.objs.keyed[s] {
			continue
		}
		var extra []ast.Expr
		if order := l.objs.order[s]; order != "" {
			extra = append(extra, &ast.KeyValueExpr{Key: ident("Order"), Value: &ast.BasicLit{Kind: token.STRING, Value: strconv.QuoteToASCII(order)}})
		}
		if s.Ordered() {
			extra = append(extra, &ast.KeyValueExpr{Key: ident("Ordered"), Value: ident("true")})
		}
		fields := s.Fields()
		if s.IsTuple() {
			extra = append(extra, &ast.KeyValueExpr{Key: ident("Tuple"), Value: ident("true")})
			for i := range fields {
				fields[i].Name = ""
			}
		}
		out = append(out, l.objectDecls(s.GoName(), "", fields, extra, s.Ordered())...)
		if l.objs.keyed[s] {
			out = append(out, hasDecl(s))
		}
	}
	return out
}

// classPrintDecls returns the declarations that describe the objects of
// each class that the program may print to the runtime, as printDecls does
// for data shapes: the class's name, its fields in definition order (its
// base classes' first, its private fields hidden) and the accessors that
// %o lists (see printedAccessors). An abstract class has no objects of its
// own, so no table. Every class of a hierarchy gets JSSelf, which gives the
// runtime the most-derived object (see hierarchy.go), or nil.
func (l *lowerer) classPrintDecls() []ast.Decl {
	var out []ast.Decl
	for _, info := range l.classOrder {
		if !l.objs.printedClasses[info.cls] {
			continue
		}
		if !info.cls.Abstract() {
			var accessors []ast.Expr
			for _, m := range printedAccessors(info) {
				a := &ast.CompositeLit{Elts: []ast.Expr{&ast.KeyValueExpr{Key: ident("Name"), Value: quote(m.Name)}}}
				if m.HasGet {
					a.Elts = append(a.Elts, &ast.KeyValueExpr{Key: ident("Get"), Value: ident("true")})
				}
				if m.HasSet {
					a.Elts = append(a.Elts, &ast.KeyValueExpr{Key: ident("Set"), Value: ident("true")})
				}
				accessors = append(accessors, a)
			}
			var extra []ast.Expr
			if len(accessors) > 0 {
				extra = append(extra, &ast.KeyValueExpr{Key: ident("Accessors"), Value: &ast.CompositeLit{Type: &ast.ArrayType{Elt: rtSel("Accessor")}, Elts: accessors}})
			}
			out = append(out, l.objectDecls(info.cls.GoName(), info.cls.Name(), info.cls.Fields(), extra, false)...)
		}
		if info.hier {
			// func (o *C) JSSelf() rt.Object { if o == nil { return nil }; return o.self }
			// on every class of the hierarchy: one promoted from a base
			// would dereference a nil *C.
			recv := &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("o")}, Type: &ast.StarExpr{X: ident(info.cls.GoName())}}}}
			body := []ast.Stmt{
				&ast.IfStmt{Cond: binary(ident("o"), token.EQL, ident("nil")), Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{ident("nil")}}}}},
				&ast.ReturnStmt{Results: []ast.Expr{&ast.SelectorExpr{X: ident("o"), Sel: ident(typemap.SelfField)}}},
			}
			out = append(out, &ast.FuncDecl{
				Recv: recv,
				Name: ident(typemap.SelfMethod),
				Type: &ast.FuncType{Params: &ast.FieldList{}, Results: &ast.FieldList{List: []*ast.Field{{Type: rtSel("Object")}}}},
				Body: &ast.BlockStmt{List: body},
			})
		}
	}
	return out
}

// printedAccessors returns the accessors that util.inspect with showHidden
// (%o) lists for an object of the class of info: those of the prototype of
// the object's class, then those of the next two prototypes up the chain
// that a nearer prototype does not have (Node.js's addPrototypeProperties
// looks at three prototypes, and skips the names it has met, methods
// included). An accessor of a class further up is not listed.
func printedAccessors(info *classInfo) []typemap.Member {
	var out []typemap.Member
	seen := map[string]bool{}
	k := info
	for depth := 0; depth < 3 && k != nil; depth++ {
		for _, m := range k.cls.Members() {
			if m.Static || m.Private || m.Kind == tsc.MemberField || seen[m.Name] {
				continue
			}
			if m.IsAccessor() {
				out = append(out, m)
			}
		}
		for _, m := range k.cls.Members() {
			if !m.Static && !m.Private && !m.Abstract && m.Kind != tsc.MemberField {
				seen[m.Name] = true
			}
		}
		k = k.base
	}
	return out
}

// objectDecls returns the table of a struct named goName with the fields
// fields (rt.ObjectType, with the class name name, or "", and the elements
// extra) and its methods JSObject, JSProp and, if ordered, JSOrder (see
// printDecls).
func (l *lowerer) objectDecls(goName, name string, fields []typemap.Field, extra []ast.Expr, ordered bool) []ast.Decl {
	return l.objectDeclsWith(goName, name, fields, extra, ordered, nil)
}

// objectDeclsWith is objectDecls, with the values that JSProp returns for
// the properties in values instead of their fields.
func (l *lowerer) objectDeclsWith(goName, name string, fields []typemap.Field, extra []ast.Expr, ordered bool, values map[int]ast.Expr) []ast.Decl {
	var out []ast.Decl
	table := l.pkg.Fresh(goName + "_js")
	var props []ast.Expr
	for _, f := range fields {
		p := &ast.CompositeLit{}
		if f.Name != "" { // an element of a tuple has none
			p.Elts = append(p.Elts, &ast.KeyValueExpr{Key: ident("Name"), Value: quote(f.Name)})
		}
		if f.Optional {
			p.Elts = append(p.Elts, &ast.KeyValueExpr{Key: ident("Optional"), Value: ident("true")})
		}
		if f.Hidden {
			p.Elts = append(p.Elts, &ast.KeyValueExpr{Key: ident("Hidden"), Value: ident("true")})
		}
		if mask := nullMask(f.Rep); mask != 0 {
			p.Elts = append(p.Elts, &ast.KeyValueExpr{Key: ident("Nulls"), Value: intLit(int64(mask))})
		}
		props = append(props, p)
	}
	typ := &ast.CompositeLit{Type: rtSel("ObjectType")}
	if name != "" {
		typ.Elts = append(typ.Elts, &ast.KeyValueExpr{Key: ident("Name"), Value: quote(name)})
	}
	typ.Elts = append(typ.Elts, &ast.KeyValueExpr{Key: ident("Props"), Value: &ast.CompositeLit{Type: &ast.ArrayType{Elt: rtSel("Prop")}, Elts: props}})
	typ.Elts = append(typ.Elts, extra...)
	out = append(out, &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{&ast.ValueSpec{Names: []*ast.Ident{ident(table)}, Values: []ast.Expr{typ}}}})

	recv := func() *ast.FieldList {
		return &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("o")}, Type: &ast.StarExpr{X: ident(goName)}}}}
	}
	method := func(name string, params []*ast.Field, result ast.Expr, body ...ast.Stmt) *ast.FuncDecl {
		return &ast.FuncDecl{
			Recv: recv(),
			Name: ident(name),
			Type: &ast.FuncType{Params: &ast.FieldList{List: params}, Results: &ast.FieldList{List: []*ast.Field{{Type: result}}}},
			Body: &ast.BlockStmt{List: body},
		}
	}
	ret := func(x ast.Expr) ast.Stmt { return &ast.ReturnStmt{Results: []ast.Expr{x}} }
	out = append(out, method(typemap.ObjectMethod, nil, &ast.StarExpr{X: rtSel("ObjectType")},
		&ast.IfStmt{Cond: &ast.BinaryExpr{X: ident("o"), Op: token.EQL, Y: ident("nil")}, Body: &ast.BlockStmt{List: []ast.Stmt{ret(ident("nil"))}}},
		ret(&ast.UnaryExpr{Op: token.AND, X: ident(table)}),
	))
	var cases []ast.Stmt
	for i, f := range fields {
		if f.Hidden {
			continue // never read: the runtime skips a hidden property
		}
		var v ast.Expr = &ast.SelectorExpr{X: ident("o"), Sel: ident(f.GoName)}
		if x, ok := values[i]; ok {
			v = x
		}
		cases = append(cases, &ast.CaseClause{
			List: []ast.Expr{intLit(int64(i))},
			Body: []ast.Stmt{ret(v)},
		})
	}
	out = append(out, method(typemap.PropMethod, []*ast.Field{{Names: []*ast.Ident{ident("i")}, Type: ident("int")}}, ident("any"),
		&ast.SwitchStmt{Tag: ident("i"), Body: &ast.BlockStmt{List: cases}},
		ret(ident("nil")),
	))
	if ordered {
		out = append(out, method(typemap.OrderMethod, nil, rtSel("Order"),
			ret(&ast.SelectorExpr{X: ident("o"), Sel: ident(typemap.OrderField)})))
	}
	return out
}

// nullMask returns the depths at which the absent values of a value of
// representation r are null, as a bit mask (see typemap.Rep.NullMask, and
// rt.Prop.Nulls). The validator rejects printing a value that the mask
// cannot describe.
func nullMask(r typemap.Rep) uint64 {
	mask, _ := r.NullMask()
	return mask
}
