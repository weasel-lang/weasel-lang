package lower

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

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
// before any code is lowered. For each such shape, the order analysis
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
// Later constructions of objects (spread, classes) must add their orders
// to the analysis.

// objectFacts are the facts about the program's objects that printing them
// needs (see above).
type objectFacts struct {
	// printed holds the shapes whose objects the program may print.
	printed map[*typemap.Shape]bool
	// orders holds, per shape, the property order of each of its object
	// literals (field indices).
	orders map[*typemap.Shape][][]int
	// adds holds the shapes whose optional properties are assigned.
	adds map[*typemap.Shape]bool
	// order holds the print order of each printed shape that is not
	// Ordered: the field indices as runes, "" for the fields' order.
	order map[*typemap.Shape]string
}

// analyzeObjects gathers the objectFacts of the file and decides which
// shapes are Ordered. It runs after the shapes are named and before
// anything is lowered.
func (l *lowerer) analyzeObjects() {
	f := &objectFacts{
		printed: map[*typemap.Shape]bool{},
		orders:  map[*typemap.Shape][][]int{},
		adds:    map[*typemap.Shape]bool{},
		order:   map[*typemap.Shape]string{},
	}
	l.objs = f
	walk(l.file.AsNode(), func(n *tsast.Node) {
		switch n.Kind {
		case tsast.KindCallExpression:
			callee := skipParens(n.Expression())
			if callee.Kind != tsast.KindPropertyAccessExpression || !l.isConsole(callee.Expression()) {
				return
			}
			for _, a := range n.Arguments() {
				e := a
				if a.Kind == tsast.KindSpreadElement {
					e = a.Expression()
				}
				r, err := l.m.ValueOf(l.c.TypeAtLocation(e))
				if err != nil {
					continue
				}
				if a.Kind == tsast.KindSpreadElement {
					r = r.Elem()
				}
				f.collectPrinted(r)
			}
		case tsast.KindObjectLiteralExpression:
			s := l.literalShape(n)
			if s == nil {
				return // reported by objectLiteral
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
		case tsast.KindBinaryExpression:
			b := n.AsBinaryExpression()
			if b.OperatorToken.Kind != tsast.KindEqualsToken {
				return
			}
			if lhs := skipParens(b.Left); l.isShapeAccess(lhs) {
				if s, fld, ok := l.shapeField(lhs); ok && fld.Optional {
					f.adds[s] = true
				}
			}
		}
	})
	for _, s := range l.m.Shapes() {
		if !f.printed[s] {
			continue
		}
		order, ok := fixedOrder(len(s.Fields()), f.orders[s])
		if f.adds[s] || !ok {
			s.SetOrdered()
			continue
		}
		f.order[s] = order
	}
}

// collectPrinted adds the shapes in r, a printed value's representation, to
// printed: a printed object's properties are printed too.
func (f *objectFacts) collectPrinted(r typemap.Rep) {
	switch r.Kind() {
	case typemap.KindOpt, typemap.KindNullish, typemap.KindArray:
		f.collectPrinted(r.Elem())
	case typemap.KindStruct:
		s := r.Shape()
		if f.printed[s] {
			return
		}
		f.printed[s] = true
		for _, fld := range s.Fields() {
			f.collectPrinted(fld.Rep)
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
	r, err := l.m.ValueOf(l.c.TypeAtLocation(n.Expression()))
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
	case typemap.KindOpt, typemap.KindNullish, typemap.KindArray:
		l.checkPrinted(r.Elem(), n)
	case typemap.KindStruct:
		if !l.objs.printed[r.Shape()] {
			l.internal(n, "printing %s, which the analysis of printed objects did not find", r)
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
// and, for an Ordered shape, func (o *Point) JSOrder() rt.Order.
func (l *lowerer) printDecls(shapes []*typemap.Shape) []ast.Decl {
	var out []ast.Decl
	for _, s := range shapes {
		if !l.objs.printed[s] {
			continue
		}
		table := l.pkg.Fresh(s.GoName() + "_js")
		var props []ast.Expr
		for _, f := range s.Fields() {
			p := &ast.CompositeLit{Elts: []ast.Expr{&ast.KeyValueExpr{Key: ident("Name"), Value: quote(f.Name)}}}
			if f.Optional {
				p.Elts = append(p.Elts, &ast.KeyValueExpr{Key: ident("Optional"), Value: ident("true")})
			}
			if mask := nullMask(f.Rep, 0); mask != 0 {
				p.Elts = append(p.Elts, &ast.KeyValueExpr{Key: ident("Nulls"), Value: intLit(int64(mask))})
			}
			props = append(props, p)
		}
		typ := &ast.CompositeLit{Type: rtSel("ObjectType"), Elts: []ast.Expr{
			&ast.KeyValueExpr{Key: ident("Props"), Value: &ast.CompositeLit{Type: &ast.ArrayType{Elt: rtSel("Prop")}, Elts: props}},
		}}
		if order := l.objs.order[s]; order != "" {
			typ.Elts = append(typ.Elts, &ast.KeyValueExpr{Key: ident("Order"), Value: &ast.BasicLit{Kind: token.STRING, Value: strconv.QuoteToASCII(order)}})
		}
		if s.Ordered() {
			typ.Elts = append(typ.Elts, &ast.KeyValueExpr{Key: ident("Ordered"), Value: ident("true")})
		}
		out = append(out, &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{&ast.ValueSpec{Names: []*ast.Ident{ident(table)}, Values: []ast.Expr{typ}}}})

		recv := func() *ast.FieldList {
			return &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("o")}, Type: &ast.StarExpr{X: ident(s.GoName())}}}}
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
		for i, f := range s.Fields() {
			cases = append(cases, &ast.CaseClause{
				List: []ast.Expr{intLit(int64(i))},
				Body: []ast.Stmt{ret(&ast.SelectorExpr{X: ident("o"), Sel: ident(f.GoName)})},
			})
		}
		out = append(out, method(typemap.PropMethod, []*ast.Field{{Names: []*ast.Ident{ident("i")}, Type: ident("int")}}, ident("any"),
			&ast.SwitchStmt{Tag: ident("i"), Body: &ast.BlockStmt{List: cases}},
			ret(ident("nil")),
		))
		if s.Ordered() {
			out = append(out, method(typemap.OrderMethod, nil, rtSel("Order"),
				ret(&ast.SelectorExpr{X: ident("o"), Sel: ident(typemap.OrderField)})))
		}
	}
	return out
}

// nullMask returns the depths at which the absent values of a value of
// representation r, itself at depth d, are null, as a bit mask (see
// nullDepths and rt.Prop.Nulls).
func nullMask(r typemap.Rep, d int) uint64 {
	var mask uint64
	if r.Absent().Kind() == typemap.KindNull {
		mask |= 1 << d
	}
	switch r.Kind() {
	case typemap.KindNullish:
		mask |= nullMask(r.Elem(), d)
	case typemap.KindArray:
		mask |= nullMask(r.Elem(), d+1)
	}
	return mask
}
