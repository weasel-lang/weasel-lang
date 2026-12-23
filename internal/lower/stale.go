package lower

import (
	"maps"
	"slices"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Stale narrowings (WSL-T-0026).
//
// The checker narrows a reference (a variable, or a path such as o.p, this.p,
// t[0], xs[i] or d.k) after a test or an assignment, and keeps the narrowing
// until it sees the reference, or a prefix of it, assigned. It does not see
// an assignment in a function that is called in between, one through another
// name of the same object, a library call that changes an array, 'delete', or
// a getter that returns something else each time. A read whose type rests on
// such a narrowing is stale: Rule 0 of WSL-A-0003 cannot trust it. This file
// finds those reads; staleread.go lowers them.
//
// The analysis is a forward data-flow analysis over each function body. Its
// state maps each reference to a set of members of the reference's declared
// type (null, undefined and the members of a union are members): those that
// the value may be although the checker excludes them. The set is empty after
// an assignment, and wherever a read shows that the checker's own type covers
// it; it is every member after something that may change the reference:
//
//   - a call changes what the functions that it may reach assign: the
//     variables, the properties of the assigned names, and the elements of
//     arrays and dictionaries. Where it may reach unknown code (a function
//     value that is not a name for one function), that is every variable
//     that some function assigns (analysis.closureWritten) and every
//     property that the program assigns anywhere. new, getters and setters
//     are calls. A library function that is given no function changes at
//     most the elements of arrays;
//   - an assignment to o.p changes every other path through a property p,
//     whatever the object: any two may be the same one, and one to an element
//     every element but those that another literal index or key names;
//   - an accessor, or a property of a behavioural interface that a class may
//     implement by one, is never trusted at all.
//
// A test removes the members that it rules out. A read is stale if one of
// the members left has a representation that the checker's type there does not
// (see accepts); a member that differs only as a literal type ("a" where the
// checker says "b") is the same Go value, which is carried on exactly.
//
// The imprecision is on the safe side: a tested index or property counts as
// changed by an assignment that never reaches it, and a test that this file
// does not know removes nothing.

// staleKey is a reference that the checker can narrow.
type staleKey struct {
	// root is the variable (or class, for a static field) that the path
	// starts at, or the zero Symbol for 'this'.
	root  tsc.Symbol
	comps []staleComp
	// types holds the members of the reference's declared type other than
	// undefined and null, and reps their representations.
	types []tsc.Type
	reps  []typemap.Rep
	// volatile reports that reading the reference may run a getter.
	volatile bool
}

// staleComp is a step of a path: a property, or an element of a tuple ("#0")
// (elem false), or an element of an array or a dictionary (elem true).
type staleComp struct {
	name string
	elem bool
	// index is the variable that names the element, if one does.
	index tsc.Symbol
}

// members is a set of members of a key's declared type: undefined, null, and
// from memberFirst on the key's types in order (the last bit stands for all
// from there on).
type members uint64

const (
	memberUndefined members = 1 << iota
	memberNull
	memberFirst
	memberNullish = memberUndefined | memberNull
)

func memberAt(i int) members { return memberFirst << min(i, 61) }

// staleNode is what the analysis knows about a node that reads a key.
type staleNode struct {
	key int
	// all is the set of members of the reference's declared type here;
	// open are those that the checker's type excludes, and lossy those of
	// them whose representation the checker's type does not have.
	all, open, lossy members
}

// staleness is the result of the analysis.
type staleness struct {
	l     *lowerer
	keys  []*staleKey
	ids   map[string]int
	syms  map[tsc.Symbol]int
	nodes map[*tsast.Node]*staleNode
	// stale holds the stale reads, with the members that the value may be
	// although the checker excludes them. carried is the same including
	// the members that differ only as literal types.
	stale, carried map[*tsast.Node]members
	// rejected holds the stale reads reported by rejectStale.
	rejected map[*tsast.Node]bool

	// assigned holds the names of the properties that the program assigns,
	// and accessors the accessors of its classes, by name; methods holds
	// the methods of its classes, by name.
	assigned  map[string]bool
	accessors map[string][]*tsast.Node
	methods   map[string][]*tsast.Node
	effects   map[*tsast.Node]*effect // of a function's own code

	jumps   []*jumpFrame
	catches []*flowState // the state at any point of each enclosing try block
}

// effect is what running some code may change.
type effect struct {
	unknown bool // it may run any function of the program
	vars    map[tsc.Symbol]written
	props   map[string]bool
	elems   bool
	// elem is the name of the one element that is assigned, if elems is false
	// and the program writes its index or key as a literal.
	elem  string
	calls []*tsast.Node // functions that it calls
}

func newEffect() *effect {
	return &effect{vars: map[tsc.Symbol]written{}, props: map[string]bool{}}
}

// written says what values some code assigns to a variable: any of its type
// (all), or those of types.
type written struct {
	all   bool
	types []tsc.Type
}

func (e *effect) write(v tsc.Symbol, w written) {
	old := e.vars[v]
	e.vars[v] = written{all: old.all || w.all, types: append(slices.Clone(old.types), w.types...)}
}

func (e *effect) add(o *effect) {
	e.unknown = e.unknown || o.unknown
	e.elems = e.elems || o.elems || o.elem != ""
	for v, w := range o.vars {
		e.write(v, w)
	}
	maps.Copy(e.props, o.props)
}

// flowState is the state at a program point; dead means that the point is not
// reached.
type flowState struct {
	dead bool
	sets []members
}

func (s *flowState) clone() *flowState {
	return &flowState{dead: s.dead, sets: slices.Clone(s.sets)}
}

// join merges o into s and reports whether s changed.
func (s *flowState) join(o *flowState) bool {
	if o == nil || o.dead {
		return false
	}
	if s.dead {
		s.dead = false
		copy(s.sets, o.sets)
		return true
	}
	changed := false
	for i, m := range o.sets {
		if s.sets[i]|m != s.sets[i] {
			s.sets[i] |= m
			changed = true
		}
	}
	return changed
}

// jumpFrame is a statement that break or continue may leave (node, a loop, a
// switch or a labelled statement), or a try statement with a finally block
// (exits), which jumps out of it run first.
type jumpFrame struct {
	node         *tsast.Node
	brk, cont    *flowState
	loop, isBody bool
	exits        []*flowState // the states that the jumps through finally reach
}

// analyzeStale runs the analysis. It needs the representations of the
// program's types, so it runs after they are registered.
func (l *lowerer) analyzeStale() {
	s := &staleness{
		l: l, ids: map[string]int{}, syms: map[tsc.Symbol]int{}, nodes: map[*tsast.Node]*staleNode{},
		stale: map[*tsast.Node]members{}, carried: map[*tsast.Node]members{},
		rejected: map[*tsast.Node]bool{},
		assigned: map[string]bool{}, accessors: map[string][]*tsast.Node{}, methods: map[string][]*tsast.Node{},
		effects: map[*tsast.Node]*effect{},
	}
	l.st = s
	root := l.file.AsNode()
	walk(root, func(n *tsast.Node) {
		switch n.Kind {
		case tsast.KindGetAccessor, tsast.KindSetAccessor:
			s.accessors[n.Name().Text()] = append(s.accessors[n.Name().Text()], n)
		case tsast.KindMethodDeclaration:
			if !isLiteralMethod(n) {
				s.methods[n.Name().Text()] = append(s.methods[n.Name().Text()], n)
			}
		case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression:
			if write, _ := writeKind(n); write {
				if name, elem := s.component(n); !elem {
					s.assigned[name] = true
				}
			}
		}
	})
	// The members of a key are gathered from all its reads first: a
	// property's declared type depends on the narrowed type of its object.
	found := false
	walk(root, func(n *tsast.Node) {
		if s.candidate(n) {
			s.register(n)
		}
	})
	for n, sn := range s.nodes {
		if s.classify(n, sn) {
			found = true
		}
	}
	if !found {
		return // the checker narrows nothing
	}
	s.function(root, nil)
}

// candidate reports whether n is an expression, or a destructured property or
// element, that may read a key.
func (s *staleness) candidate(n *tsast.Node) bool {
	switch n.Kind {
	case tsast.KindIdentifier:
		return !tsast.IsDeclarationName(n) || isShorthandName(n)
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression, tsast.KindBindingElement:
		return true
	case tsast.KindPropertyAssignment, tsast.KindShorthandPropertyAssignment:
		return tsast.IsAssignmentTarget(n.Parent)
	}
	return false
}

// component returns the last step of the property or element access n: its
// name, and whether it is an element of an array or a dictionary.
func (s *staleness) component(n *tsast.Node) (string, bool) {
	if isDictAccess(s.l.c, n) {
		return "", true
	}
	if n.Kind == tsast.KindPropertyAccessExpression {
		return n.Name().Text(), false
	}
	if isTupleType(s.l.c, s.l.c.TypeAtLocation(n.Expression())) {
		if i, ok := tsc.TupleIndex(n); ok {
			return "#" + strconv.Itoa(i), false
		}
	}
	return "", true
}

// symbolID returns a name for the symbol, unique in the program.
func (s *staleness) symbolID(sym tsc.Symbol) string {
	id, ok := s.syms[sym]
	if !ok {
		id = len(s.syms)
		s.syms[sym] = id
	}
	return "v" + strconv.Itoa(id)
}

// path returns the reference that n reads: its identity, its root and its
// steps. It reports false where the checker cannot narrow n.
func (s *staleness) path(n *tsast.Node) (string, tsc.Symbol, []staleComp, bool) {
	l := s.l
	n = skipParens(n)
	switch n.Kind {
	case tsast.KindIdentifier:
		sym := refSymbol(l.c, n)
		if l.a.decls[sym] == nil && !sym.IsClass() {
			return "", tsc.Symbol{}, nil, false
		}
		return s.symbolID(sym), sym, nil, true
	case tsast.KindThisKeyword:
		for p := n.Parent; p != nil; p = p.Parent {
			if p.Kind == tsast.KindClassDeclaration {
				return "this" + strconv.Itoa(p.Pos()), tsc.Symbol{}, nil, true
			}
		}
		return "", tsc.Symbol{}, nil, false
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression:
		id, root, comps, ok := s.path(n.Expression())
		if !ok {
			return "", tsc.Symbol{}, nil, false
		}
		name, elem := s.component(n)
		c := staleComp{name: name, elem: elem}
		if elem {
			if c.name, c.index, ok = s.elementName(n); !ok {
				return "", tsc.Symbol{}, nil, false
			}
		}
		return id + "." + c.name, root, append(slices.Clone(comps), c), true
	case tsast.KindBindingElement, tsast.KindPropertyAssignment, tsast.KindShorthandPropertyAssignment:
		return s.patternPath(n)
	}
	return "", tsc.Symbol{}, nil, false
}

// elementName names the element that n, an access of an array or a
// dictionary, reaches, and the variable that names it, if one does.
func (s *staleness) elementName(n *tsast.Node) (string, tsc.Symbol, bool) {
	if n.Kind == tsast.KindPropertyAccessExpression {
		return "[" + n.Name().Text() + "]", tsc.Symbol{}, true
	}
	switch i := skipParens(n.AsElementAccessExpression().ArgumentExpression); i.Kind {
	case tsast.KindNumericLiteral, tsast.KindStringLiteral, tsast.KindNoSubstitutionTemplateLiteral:
		return "[" + i.Text() + "]", tsc.Symbol{}, true
	case tsast.KindIdentifier:
		if sym := refSymbol(s.l.c, i); s.l.a.decls[sym] != nil {
			return "[" + s.symbolID(sym) + "]", sym, true
		}
	}
	return "", tsc.Symbol{}, false
}

// patternPath is path for a property or element that a destructuring pattern
// reads, which the checker narrows as it does an access.
func (s *staleness) patternPath(n *tsast.Node) (string, tsc.Symbol, []staleComp, bool) {
	none := func() (string, tsc.Symbol, []staleComp, bool) { return "", tsc.Symbol{}, nil, false }
	pat := n.Parent
	var src *tsast.Node
	key, elem := "", false
	if n.Kind == tsast.KindBindingElement {
		be := n.AsBindingElement()
		if be.DotDotDotToken != nil || n.Name() == nil {
			return none()
		}
		switch pat.Parent.Kind {
		case tsast.KindVariableDeclaration:
			src = pat.Parent.Initializer()
		case tsast.KindBindingElement:
			src = pat.Parent
		}
		if pat.Kind == tsast.KindArrayBindingPattern {
			key = strconv.Itoa(slices.Index(pat.AsBindingPattern().Elements.Nodes, n))
			if elem = !isTupleType(s.l.c, s.l.c.TypeAtLocation(pat)); !elem {
				key = "#" + key
			}
		} else if key = patternKey(n); key == "" {
			return none()
		}
	} else {
		if key = patternKey(n); key == "" {
			return none()
		}
		p := pat.Parent
		for p != nil && p.Kind == tsast.KindParenthesizedExpression {
			p = p.Parent
		}
		if p != nil && p.Kind == tsast.KindBinaryExpression {
			src = p.AsBinaryExpression().Right
		}
	}
	if src == nil {
		return none()
	}
	id, root, comps, ok := s.path(src)
	if !ok {
		return none()
	}
	if elem {
		key = "[" + key + "]"
	}
	return id + "." + key, root, append(slices.Clone(comps), staleComp{name: key, elem: elem}), true
}

// patternKey returns the name of the property that n, an element of an object
// pattern, reads, or "" if it is computed.
func patternKey(n *tsast.Node) string {
	name := n.Name()
	if n.Kind == tsast.KindBindingElement && n.AsBindingElement().PropertyName != nil {
		name = n.AsBindingElement().PropertyName
	}
	switch name.Kind {
	case tsast.KindIdentifier, tsast.KindStringLiteral, tsast.KindNumericLiteral, tsast.KindNoSubstitutionTemplateLiteral:
		return name.Text()
	}
	return ""
}

// register adds the key that n reads, and the members of its declared type
// at n, to the analysis.
func (s *staleness) register(n *tsast.Node) {
	id, root, comps, ok := s.path(n)
	if !ok || len(comps) == 0 && n.Kind != tsast.KindIdentifier || len(comps) == 0 && root.IsClass() {
		return
	}
	ts, ok := s.declared(n)
	if !ok {
		return
	}
	k, ok := s.ids[id]
	if !ok {
		k = len(s.keys)
		s.ids[id] = k
		s.keys = append(s.keys, &staleKey{root: root, comps: comps})
	}
	sn := &staleNode{key: k}
	for _, t := range ts {
		m, ok := s.member(k, t)
		if !ok {
			return // a type without a representation, which is reported elsewhere
		}
		sn.all |= m
	}
	s.nodes[n] = sn
	for e := n; e.Kind == tsast.KindPropertyAccessExpression || e.Kind == tsast.KindElementAccessExpression; e = skipParens(e.Expression()) {
		if s.runsAccessor(e) {
			s.keys[k].volatile = true
		}
	}
}

// member returns the member of the key k that the type t is, which it adds.
func (s *staleness) member(k int, t tsc.Type) (members, bool) {
	switch t.Kind() {
	case tsc.KindUndefined, tsc.KindVoid:
		return memberUndefined, true
	case tsc.KindNull:
		return memberNull, true
	}
	key := s.keys[k]
	if i := slices.Index(key.types, t); i >= 0 {
		return memberAt(i), true
	}
	r, err := s.l.m.ValueOf(t)
	if err != nil {
		return 0, false
	}
	key.types, key.reps = append(key.types, t), append(key.reps, r)
	return memberAt(len(key.types) - 1), true
}

// declared returns the members of the type that the reference n has without
// any narrowing.
func (s *staleness) declared(n *tsast.Node) ([]tsc.Type, bool) {
	c := s.l.c
	split := func(t tsc.Type) []tsc.Type {
		if ms := t.UnionMembers(); ms != nil {
			return ms
		}
		return []tsc.Type{t}
	}
	undefined := func(ts []tsc.Type) []tsc.Type {
		if u := c.UndefinedType(); !slices.Contains(ts, u) {
			ts = append(slices.Clone(ts), u)
		}
		return ts
	}
	var t tsc.Type
	chain := false
	switch n.Kind {
	case tsast.KindIdentifier:
		t = c.TypeOfSymbol(refSymbol(c, n))
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression:
		chain = isChainTop(n) // the value where the chain stops
		recv := c.NonNullableType(c.TypeAtLocation(n.Expression()))
		switch {
		case isDictAccess(c, n):
			if sigs := c.IndexSignatures(recv); len(sigs) > 0 {
				return undefined(split(sigs[0].Value)), true
			}
		case n.Kind == tsast.KindPropertyAccessExpression:
			sym := c.SymbolAtLocation(n.Name())
			if sym.IsZero() || sym.IsMethod() || sym.IsStandardLibrary() {
				return nil, false
			}
			t = c.TypeOfSymbol(sym)
		case isTupleType(c, recv):
			t = c.TupleElementType(n)
		case c.IsArrayType(recv):
			return undefined(split(c.ElementTypeOfArrayType(recv))), true
		}
	case tsast.KindBindingElement:
		pat := n.Parent
		pt := c.TypeAtLocation(pat)
		if pat.Kind == tsast.KindArrayBindingPattern {
			i := slices.Index(pat.AsBindingPattern().Elements.Nodes, n)
			if es := c.TupleElements(pt); i < len(es) {
				t = es[i].Type
			} else if c.IsArrayType(pt) {
				return undefined(split(c.ElementTypeOfArrayType(pt))), true
			}
			break
		}
		t = s.propertyType(pt, patternKey(n))
	case tsast.KindPropertyAssignment, tsast.KindShorthandPropertyAssignment:
		p := n.Parent.Parent
		for p != nil && p.Kind == tsast.KindParenthesizedExpression {
			p = p.Parent
		}
		if p != nil && p.Kind == tsast.KindBinaryExpression {
			t = s.propertyType(c.TypeAtLocation(p.AsBinaryExpression().Right), patternKey(n))
		}
	}
	if t.IsZero() || t.Kind() == tsc.KindNever || t.Kind() == tsc.KindAny {
		return nil, false
	}
	ts := split(t)
	if chain || n.Kind == tsast.KindIdentifier && s.l.mayBeUnset(refSymbol(c, n)) {
		ts = undefined(ts)
	}
	return ts, true
}

// start returns the state at the start of a function: nothing is stale, but
// a variable without an initializer may not have been assigned yet (see
// tdz.go). A read that is known to come after an assignment ignores that.
func (s *staleness) start() *flowState {
	st := &flowState{sets: make([]members, len(s.keys))}
	for i, k := range s.keys {
		if len(k.comps) == 0 && s.l.mayBeUnset(k.root) {
			st.sets[i] = memberUndefined
		}
	}
	return st
}

// propertyType returns the declared type of the property name of the type t,
// or the zero Type.
func (s *staleness) propertyType(t tsc.Type, name string) tsc.Type {
	for _, p := range s.l.c.Properties(s.l.c.NonNullableType(t)) {
		if p.Name() == name && !p.IsMethod() {
			return s.l.c.TypeOfSymbol(p)
		}
	}
	return tsc.Type{}
}

// typeOf returns the checker's type of the reference n.
func (s *staleness) typeOf(n *tsast.Node) tsc.Type {
	if isShorthandName(n) {
		return s.l.typeAt(n)
	}
	return s.l.c.TypeAtLocation(n)
}

// classify decides which members of the reference n's declared type the
// checker's type excludes, and reports whether there is one.
func (s *staleness) classify(n *tsast.Node, sn *staleNode) bool {
	k := s.keys[sn.key]
	switch n.Kind {
	case tsast.KindBindingElement, tsast.KindPropertyAssignment, tsast.KindShorthandPropertyAssignment:
		// The value flows into a variable or target; its representation
		// decides there.
		sn.open, sn.lossy = sn.all, sn.all
		return true
	}
	t := s.typeOf(n)
	rep, err := s.l.m.ValueOf(t)
	never := t.Kind() == tsc.KindNever
	if err != nil && !never {
		return false
	}
	has := func(kind tsc.TypeKind) bool {
		if t.Kind() == kind || kind == tsc.KindUndefined && t.Kind() == tsc.KindVoid {
			return true
		}
		return slices.ContainsFunc(t.UnionMembers(), func(m tsc.Type) bool { return m.Kind() == kind })
	}
	for _, a := range []struct {
		m members
		k tsc.TypeKind
	}{{memberUndefined, tsc.KindUndefined}, {memberNull, tsc.KindNull}} {
		if sn.all&a.m != 0 && !has(a.k) {
			sn.open |= a.m
			sn.lossy |= a.m
		}
	}
	for i, mt := range k.types {
		m := memberAt(i)
		if sn.all&m == 0 {
			continue
		}
		if never || !s.l.c.IsTypeAssignableTo(mt, t) {
			sn.open |= m
		}
		if never || !accepts(rep, k.reps[i]) {
			sn.open |= m
			sn.lossy |= m
		}
	}
	return sn.open != 0
}

// accepts reports whether a value of representation r, the representation of
// a member of a union other than null and undefined, can be a value of
// representation to as it is.
func accepts(to, r typemap.Rep) bool {
	p := to
	if p.Kind() == typemap.KindOpt || p.Kind() == typemap.KindNullish {
		p = p.Elem()
	}
	switch {
	case p.Kind() == typemap.KindUnknown:
		return true
	case p.Kind() == typemap.KindMixed:
		want := map[typemap.Kind]typemap.MixedMembers{
			typemap.KindFloat64: typemap.MixedNumber, typemap.KindString: typemap.MixedString, typemap.KindBool: typemap.MixedBoolean,
		}[r.Kind()]
		return want != 0 && (p.Members() == 0 || p.Members()&want != 0)
	case p.Equal(r):
		return true
	case p.Kind() == typemap.KindClass:
		return r.Kind() == typemap.KindClass && r.Class().Inherits(p.Class())
	case p.Kind() == typemap.KindError:
		return isErrorClass(r)
	case p.Kind() == typemap.KindUnion && r.Kind() == typemap.KindUnion:
		return p.Union().Includes(r.Union())
	case p.Kind() == typemap.KindUnion:
		return p.Union().Covers(r.Present())
	case p.Kind() == typemap.KindIface:
		return r.Kind() == typemap.KindClass || r.Kind() == typemap.KindIface && r.Iface().Implements(p.Iface())
	case p.Kind() == typemap.KindFunc:
		return r.Kind() == typemap.KindFunc
	}
	return false
}

// acceptsAbsent reports whether undefined (or null) can be a value of
// representation to.
func acceptsAbsent(to typemap.Rep, null bool) bool {
	kind, member := typemap.KindUndefined, typemap.MixedUndefined
	if null {
		kind, member = typemap.KindNull, typemap.MixedNull
	}
	switch to.Kind() {
	case typemap.KindNullish, typemap.KindUnknown, typemap.KindNullOrUndefined, typemap.KindVoid, kind:
		return true
	case typemap.KindMixed:
		return to.Members() == 0 || to.Members()&member != 0
	}
	return to.Absent().Kind() == kind
}

// --- Effects ---

// runsAccessor reports whether the property access n may run a getter or a
// setter: of a class, or of an object of a behavioural interface, if some
// class has an accessor of that name.
func (s *staleness) runsAccessor(n *tsast.Node) bool {
	if n.Kind != tsast.KindPropertyAccessExpression {
		return false
	}
	switch classAccess(s.l.c, n) {
	case accessAccessor:
		return true
	case accessNone:
		t := s.l.c.TypeAtLocation(n.Expression())
		if isIfaceType(s.l.c, t) {
			return len(s.accessors[n.Name().Text()]) > 0
		}
		// A union of classes.
		for _, m := range t.UnionMembers() {
			if isClassType(s.l.c, m) {
				return len(s.accessors[n.Name().Text()]) > 0
			}
		}
	}
	return false
}

// arrayMutators are the array methods that change the array's elements.
var arrayMutators = map[string]bool{
	"push": true, "pop": true, "shift": true, "unshift": true, "splice": true, "sort": true, "reverse": true, "fill": true, "copyWithin": true,
}

// functionOf returns the function that the expression e always is: an arrow
// function, or a name for a function declaration or for a const initialized
// with an arrow function.
func (s *staleness) functionOf(e *tsast.Node) *tsast.Node {
	e = skipParens(e)
	switch e.Kind {
	case tsast.KindArrowFunction:
		return e
	case tsast.KindIdentifier:
		sym := refSymbol(s.l.c, e)
		d := s.l.a.decls[sym]
		switch {
		case d == nil || !s.l.a.isConst(sym):
		case d.Kind == tsast.KindFunctionDeclaration:
			return d
		case d.Kind == tsast.KindVariableDeclaration && d.Initializer() != nil:
			if init := skipParens(d.Initializer()); init.Kind == tsast.KindArrowFunction {
				return init
			}
		}
	}
	return nil
}

// callEffect returns what the call or 'new' expression n itself may change,
// its operands apart, without the effects of the functions that it calls.
func (s *staleness) callEffect(n *tsast.Node) *effect {
	e := newEffect()
	l := s.l
	call := func(f *tsast.Node) {
		if f == nil {
			e.unknown = true
			return
		}
		e.calls = append(e.calls, f)
	}
	if n.Kind == tsast.KindNewExpression {
		info, ok := l.classOfIdent(n.Expression())
		for ok && info != nil {
			for _, m := range info.decl.Members() {
				if m.Kind == tsast.KindConstructor && m.Body() != nil || m.Kind == tsast.KindPropertyDeclaration && !tsast.HasStaticModifier(m) {
					call(m)
				}
			}
			// info.base is not set yet: see analyzeStale.
			info = l.classInfos[info.cls.Base()]
		}
		return e
	}
	callee := skipParens(n.Expression())
	if !l.a.runsProgramCode(n) {
		if callee.Kind == tsast.KindPropertyAccessExpression {
			e.elems = arrayMutators[callee.Name().Text()]
		}
		return e
	}
	switch {
	case callee.Kind == tsast.KindSuperKeyword:
		e.unknown = true
		return e
	case callee.Kind == tsast.KindIdentifier && !l.c.SymbolAtLocation(callee).IsStandardLibrary():
		call(s.functionOf(callee))
		return e
	case callee.Kind != tsast.KindPropertyAccessExpression:
		call(s.functionOf(callee))
		return e
	}
	name := callee.Name().Text()
	// Object, Number and the like are functions, but their members call only
	// what they are given.
	recv := skipParens(callee.Expression())
	global := tsast.IsIdentifier(recv) && l.a.decls[refSymbol(l.c, recv)] == nil && l.c.SymbolAtLocation(recv).IsStandardLibrary()
	if !global && l.a.mayBeFunction(l.c.TypeAtLocation(recv)) {
		e.unknown = true // f.call(…)
		return e
	}
	if l.c.SymbolAtLocation(callee.Name()).IsStandardLibrary() {
		// A library function that calls the functions it is given.
		e.elems = arrayMutators[name]
		for _, a := range n.Arguments() {
			if a.Kind == tsast.KindSpreadElement {
				e.unknown = true
			} else if l.a.mayBeFunction(l.c.TypeAtLocation(a)) {
				call(s.functionOf(a))
			}
		}
		return e
	}
	switch classAccess(l.c, callee) {
	case accessMethod, accessStatic:
		if fs := s.methods[name]; len(fs) > 0 && l.c.SymbolAtLocation(callee.Name()).IsMethod() {
			for _, f := range fs {
				call(f)
			}
			return e
		}
	}
	e.unknown = true
	return e
}

// own returns what the code of the function f itself may change, and the
// functions it calls. The functions that it only defines do not count.
func (s *staleness) own(f *tsast.Node) *effect {
	if e := s.effects[f]; e != nil {
		return e
	}
	e := newEffect()
	s.effects[f] = e
	f.ForEachChild(func(c *tsast.Node) bool {
		walkExpr(c, func(n *tsast.Node) bool {
			switch n.Kind {
			case tsast.KindArrowFunction, tsast.KindFunctionDeclaration, tsast.KindMethodDeclaration:
				return false
			case tsast.KindIdentifier:
				if write, _ := writeKind(n); write {
					e.write(refSymbol(s.l.c, n), s.assignedTypes(n))
				}
			case tsast.KindDeleteExpression:
				e.elems = true
			case tsast.KindCallExpression, tsast.KindNewExpression:
				o := s.callEffect(n)
				e.add(o)
				e.calls = append(e.calls, o.calls...)
			case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression:
				if write, _ := writeKind(n); write {
					if name, elem := s.component(n); elem {
						e.elems = true
					} else {
						e.props[name] = true
					}
				}
				if s.runsAccessor(n) {
					e.calls = append(e.calls, s.accessors[n.Name().Text()]...)
				}
			}
			return true
		})
		return false
	})
	return e
}

// total returns e with the effects of every function that it reaches.
func (s *staleness) total(e *effect) *effect {
	if len(e.calls) == 0 {
		return e
	}
	out := newEffect()
	out.add(e)
	seen := map[*tsast.Node]bool{}
	todo := slices.Clone(e.calls)
	for len(todo) > 0 && !out.unknown {
		f := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[f] {
			continue
		}
		seen[f] = true
		o := s.own(f)
		out.add(o)
		todo = append(todo, o.calls...)
	}
	return out
}

// apply changes st by what e may change.
func (s *staleness) apply(e *effect, st *flowState) {
	if st.dead {
		return
	}
	e = s.total(e)
	assigned := func(v tsc.Symbol) bool { _, ok := e.vars[v]; return ok || e.unknown && s.l.a.closureWritten[v] }
	for i, k := range s.keys {
		if w, ok := e.vars[k.root]; ok && len(k.comps) == 0 && !w.all && !e.unknown {
			st.sets[i] |= s.membersOf(k, w.types)
			continue
		}
		hit := assigned(k.root)
		for _, c := range k.comps {
			switch {
			case c.elem:
				hit = hit || e.elems || e.unknown || assigned(c.index) ||
					e.elem != "" && (e.elem == c.name || !c.index.IsZero())
			default:
				hit = hit || e.props[c.name] || e.unknown && s.assigned[c.name]
			}
		}
		if hit {
			st.sets[i] = s.everything(k)
		}
	}
	s.changed(st)
}

// assignedTypes returns what the assignment whose target is the variable n
// assigns: the members of the type of its right side, without narrowing.
func (s *staleness) assignedTypes(n *tsast.Node) written {
	p := n.Parent
	for p.Kind == tsast.KindParenthesizedExpression {
		p = p.Parent
	}
	switch p.Kind {
	case tsast.KindPrefixUnaryExpression, tsast.KindPostfixUnaryExpression:
		return written{types: []tsc.Type{s.l.c.TypeAtLocation(p)}}
	case tsast.KindBinaryExpression:
		b := p.AsBinaryExpression()
		if skipParens(b.Left) != n || b.OperatorToken.Kind != tsast.KindEqualsToken {
			break
		}
		rhs := skipParens(b.Right)
		switch rhs.Kind {
		case tsast.KindIdentifier:
			if s.constant(rhs) {
				return written{types: []tsc.Type{s.l.c.UndefinedType()}}
			}
			if ts, ok := s.declared(rhs); ok {
				return written{types: ts}
			}
		case tsast.KindNumericLiteral, tsast.KindStringLiteral, tsast.KindTemplateExpression, tsast.KindNoSubstitutionTemplateLiteral,
			tsast.KindTrueKeyword, tsast.KindFalseKeyword, tsast.KindNullKeyword, tsast.KindArrowFunction,
			tsast.KindObjectLiteralExpression, tsast.KindArrayLiteralExpression, tsast.KindNewExpression, tsast.KindCallExpression:
			t := s.l.c.TypeAtLocation(rhs)
			if t.Kind() == tsc.KindNever || t.Kind() == tsc.KindAny {
				break
			}
			if ts := t.UnionMembers(); ts != nil {
				return written{types: ts}
			}
			return written{types: []tsc.Type{t}}
		}
	}
	return written{all: true}
}

// membersOf returns the members of k that a value of one of the types ts may
// be.
func (s *staleness) membersOf(k *staleKey, ts []tsc.Type) members {
	var out members
	for _, t := range ts {
		switch t.Kind() {
		case tsc.KindUndefined, tsc.KindVoid:
			out |= memberUndefined
			continue
		case tsc.KindNull:
			out |= memberNull
			continue
		}
		found := false
		for i, m := range k.types {
			if s.l.c.IsTypeAssignableTo(t, m) || s.l.c.IsTypeAssignableTo(m, t) {
				out |= memberAt(i)
				found = true
			}
		}
		if !found {
			return s.everything(k)
		}
	}
	return out
}

// everything returns the set of all members of k.
func (s *staleness) everything(k *staleKey) members {
	m := memberNullish
	for i := range k.types {
		m |= memberAt(i)
	}
	return m
}

// changed records st as a state at which an enclosing try block may end.
func (s *staleness) changed(st *flowState) {
	for _, c := range s.catches {
		c.join(st)
	}
}

// --- Expressions ---

// read records the read of a key by n, if n is one.
func (s *staleness) read(n *tsast.Node, st *flowState) {
	sn := s.nodes[n]
	if sn == nil || st.dead {
		return
	}
	k := s.keys[sn.key]
	if k.volatile {
		st.sets[sn.key] = s.everything(k)
	}
	set := st.sets[sn.key] & sn.all
	if len(k.comps) == 0 && s.l.mayBeUnset(k.root) && !s.l.a.tdz.unset[n] {
		set &^= memberUndefined // it is assigned, and never to undefined
	}
	if m := set & sn.open; m != 0 {
		s.carried[n] |= m
	} else if !k.volatile {
		// The checker's type covers every value possible: what it
		// concludes from here on holds.
		st.sets[sn.key] = 0
	}
	if m := set & sn.lossy; m != 0 {
		s.stale[n] |= m
	}
}

// carries reports whether the value of e may be one that e's type excludes:
// a stale read, delivered as it is.
func (s *staleness) carries(e *tsast.Node) bool {
	if e == nil {
		return false
	}
	e = skipParens(e)
	switch e.Kind {
	case tsast.KindConditionalExpression:
		c := e.AsConditionalExpression()
		return s.carries(c.WhenTrue) || s.carries(c.WhenFalse)
	case tsast.KindBinaryExpression:
		b := e.AsBinaryExpression()
		switch op := b.OperatorToken.Kind; {
		case isLogical(e), op == tsast.KindQuestionQuestionToken, op == tsast.KindQuestionQuestionEqualsToken:
			return s.carries(b.Left) || s.carries(b.Right)
		case op == tsast.KindEqualsToken:
			return s.carries(b.Right)
		}
	}
	return s.carried[e] != 0
}

// assign records the assignment of the reference n (a variable, property
// or element), whose new value may be one that the checker excludes if
// carries.
func (s *staleness) assign(n *tsast.Node, carries bool, st *flowState) {
	if st.dead {
		return
	}
	n = skipParens(n)
	self := -1
	if id, _, _, ok := s.path(n); ok {
		if k, ok := s.ids[id]; ok {
			self = k
		}
	}
	e := newEffect()
	if n.Kind == tsast.KindIdentifier {
		e.write(refSymbol(s.l.c, n), written{all: true})
	} else {
		if s.runsAccessor(n) {
			e.calls = s.accessors[n.Name().Text()]
		}
		if name, elem := s.component(n); elem {
			if name, index, ok := s.elementName(n); ok && index.IsZero() {
				e.elem = name // a[1] = x leaves a[0] and b[0] as they are
			} else {
				e.elems = true
			}
		} else {
			e.props[name] = true
		}
	}
	s.apply(e, st)
	if self >= 0 && !carries && !s.keys[self].volatile {
		st.sets[self] = 0
		s.changed(st)
	}
}

// exprs evaluates the expressions in order.
func (s *staleness) exprs(ns []*tsast.Node, st *flowState) {
	for _, n := range ns {
		s.expr(n, st)
	}
}

// expr evaluates the expression n, changing st.
func (s *staleness) expr(n *tsast.Node, st *flowState) {
	if n == nil {
		return
	}
	switch n.Kind {
	case tsast.KindParenthesizedExpression, tsast.KindAsExpression, tsast.KindSpreadElement, tsast.KindTypeOfExpression:
		s.expr(n.Expression(), st)
	case tsast.KindIdentifier:
		s.read(n, st)
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression:
		s.access(n, st)
		s.finishAccess(n, st)
	case tsast.KindCallExpression:
		recv := n.Expression()
		s.expr(recv, st)
		short := s.chainStop(n, recv, st)
		s.exprs(n.Arguments(), st)
		s.apply(s.callEffect(n), st)
		st.join(short)
	case tsast.KindNewExpression:
		s.exprs(n.Arguments(), st)
		s.apply(s.callEffect(n), st)
	case tsast.KindArrowFunction:
		s.function(n, st)
	case tsast.KindObjectLiteralExpression:
		for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
			switch p.Kind {
			case tsast.KindMethodDeclaration:
				s.function(p, nil)
			case tsast.KindShorthandPropertyAssignment:
				s.read(p.Name(), st)
			case tsast.KindSpreadAssignment:
				s.expr(p.Expression(), st)
			default:
				if name := p.Name(); name != nil && name.Kind == tsast.KindComputedPropertyName {
					s.expr(name.Expression(), st)
				}
				s.expr(p.Initializer(), st)
			}
		}
	case tsast.KindArrayLiteralExpression:
		s.exprs(n.Elements(), st)
	case tsast.KindTemplateExpression:
		for _, span := range n.AsTemplateExpression().TemplateSpans.Nodes {
			s.expr(span.AsTemplateSpan().Expression, st)
		}
	case tsast.KindDeleteExpression:
		if t := skipParens(n.Expression()); t.Kind == tsast.KindPropertyAccessExpression || t.Kind == tsast.KindElementAccessExpression {
			s.access(t, st)
		}
		s.apply(&effect{elems: true}, st)
	case tsast.KindPrefixUnaryExpression, tsast.KindPostfixUnaryExpression:
		if op := unaryOperator(n); op == tsast.KindPlusPlusToken || op == tsast.KindMinusMinusToken {
			t := skipParens(operandOf(n))
			s.expr(t, st)
			s.assign(t, false, st)
			return
		}
		s.expr(operandOf(n), st)
	case tsast.KindConditionalExpression:
		c := n.AsConditionalExpression()
		t, f := s.cond(c.Condition, st)
		s.expr(c.WhenTrue, t)
		s.expr(c.WhenFalse, f)
		*st = flowState{dead: true, sets: st.sets}
		st.join(t)
		st.join(f)
	case tsast.KindBinaryExpression:
		s.binary(n, st)
	}
}

// access evaluates the object, and the index, of the property or element
// access n.
func (s *staleness) access(n *tsast.Node, st *flowState) {
	s.expr(n.Expression(), st)
	if n.Kind == tsast.KindElementAccessExpression {
		short := s.chainStop(n, n.Expression(), st)
		s.expr(n.AsElementAccessExpression().ArgumentExpression, st)
		st.join(short)
	}
}

// finishAccess reads the property or element that n reaches.
func (s *staleness) finishAccess(n *tsast.Node, st *flowState) {
	if s.runsAccessor(n) {
		s.apply(&effect{calls: s.accessors[n.Name().Text()]}, st)
	}
	if n.QuestionDotToken() == nil && !tsast.IsOptionalChain(n) {
		// The object was present: reading a property of null throws.
		s.keep(n.Expression(), ^memberNullish, st)
	}
	s.read(n, st)
}

// chainStop returns the state where an optional chain stops at the link n,
// whose receiver is recv, or nil.
func (s *staleness) chainStop(n, recv *tsast.Node, st *flowState) *flowState {
	if n.QuestionDotToken() == nil {
		return nil
	}
	return st.clone()
}

// keep removes the members other than m from the set of the key that e reads.
func (s *staleness) keep(e *tsast.Node, m members, st *flowState) {
	if sn := s.nodes[skipParens(e)]; sn != nil && !st.dead {
		st.sets[sn.key] &= m
	}
}

// binary evaluates the binary expression n.
func (s *staleness) binary(n *tsast.Node, st *flowState) {
	b := n.AsBinaryExpression()
	op := b.OperatorToken.Kind
	switch {
	case isLogical(n):
		t, f := s.cond(n, st)
		*st = flowState{dead: true, sets: st.sets}
		st.join(t)
		st.join(f)
	case op == tsast.KindQuestionQuestionToken:
		s.expr(b.Left, st)
		right := st.clone()
		s.expr(b.Right, right)
		st.join(right)
	case tsast.IsAssignmentOperator(op):
		s.assignment(b, st)
	default:
		s.expr(b.Left, st)
		s.expr(b.Right, st)
	}
}

// assignment evaluates an assignment, compound or not.
func (s *staleness) assignment(b *tsast.BinaryExpression, st *flowState) {
	op, lhs := b.OperatorToken.Kind, skipParens(b.Left)
	switch lhs.Kind {
	case tsast.KindObjectLiteralExpression, tsast.KindArrayLiteralExpression:
		s.expr(b.Right, st)
		s.assignPattern(lhs, st)
		return
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression:
		s.access(lhs, st)
	}
	if op != tsast.KindEqualsToken {
		if lhs.Kind == tsast.KindIdentifier {
			s.read(lhs, st)
		} else {
			s.finishAccess(lhs, st)
		}
	}
	if op == tsast.KindQuestionQuestionEqualsToken {
		right := st.clone()
		s.keep(lhs, ^memberNullish, st)
		s.expr(b.Right, right)
		s.assign(lhs, s.carries(b.Right), right)
		st.join(right)
		return
	}
	s.expr(b.Right, st)
	s.assign(lhs, op == tsast.KindEqualsToken && s.carries(b.Right), st)
	if lhs.Kind != tsast.KindIdentifier {
		s.keep(lhs.Expression(), ^memberNullish, st)
	}
}

// assignPattern assigns the targets of the destructuring pattern n.
func (s *staleness) assignPattern(n *tsast.Node, st *flowState) {
	for _, e := range assignmentPattern(n).elems {
		if e.hole {
			continue
		}
		if t := e.target; t != nil && t.Kind != tsast.KindIdentifier {
			s.access(t, st)
		}
		carries := s.carries(e.def)
		if k := e.node.Kind; k == tsast.KindPropertyAssignment || k == tsast.KindShorthandPropertyAssignment {
			s.read(e.node, st)
			carries = carries || s.carried[e.node] != 0
		}
		if e.def != nil {
			def := st.clone()
			s.expr(e.def, def)
			st.join(def)
		}
		if e.sub != nil {
			s.assignPattern(e.sub.node, st)
		} else {
			s.assign(e.target, carries, st)
		}
	}
}

// declare initializes the variables that the name or pattern of the
// declaration d declares.
func (s *staleness) declare(d *tsast.Node, carries bool, st *flowState) {
	name := d.Name()
	if name == nil || st.dead {
		return
	}
	if !tsast.IsBindingPattern(name) {
		if k, ok := s.ids[s.symbolID(s.l.a.symbolOf(d))]; ok {
			st.sets[k] = 0
			if carries {
				st.sets[k] = s.everything(s.keys[k])
			}
		}
		return
	}
	for _, e := range name.AsBindingPattern().Elements.Nodes {
		if e.Name() == nil {
			continue
		}
		s.read(e, st)
		def := e.AsBindingElement().Initializer
		if def != nil {
			alt := st.clone()
			s.expr(def, alt)
			st.join(alt)
		}
		s.declare(e, s.carried[e] != 0 || s.carries(def), st)
	}
}

// --- Conditions ---

// cond evaluates the condition n and returns the states where it is truthy
// and where it is falsy. It may change st.
func (s *staleness) cond(n *tsast.Node, st *flowState) (t, f *flowState) {
	e := skipParens(n)
	switch {
	case e.Kind == tsast.KindTrueKeyword || e.Kind == tsast.KindFalseKeyword:
		t, f = st.clone(), st.clone()
		t.dead = t.dead || e.Kind == tsast.KindFalseKeyword
		f.dead = f.dead || e.Kind == tsast.KindTrueKeyword
		return t, f
	case e.Kind == tsast.KindPrefixUnaryExpression && unaryOperator(e) == tsast.KindExclamationToken:
		f, t = s.cond(operandOf(e), st)
		return t, f
	case isLogical(e):
		b := e.AsBinaryExpression()
		lt, lf := s.cond(b.Left, st)
		if b.OperatorToken.Kind == tsast.KindAmpersandAmpersandToken {
			t, f = s.cond(b.Right, lt)
			f.join(lf)
			return t, f
		}
		t, f = s.cond(b.Right, lf)
		t.join(lt)
		return t, f
	}
	s.expr(e, st)
	t, f = st.clone(), st.clone()
	if e.Kind == tsast.KindBinaryExpression {
		b := e.AsBinaryExpression()
		switch op := b.OperatorToken.Kind; op {
		case tsast.KindEqualsEqualsEqualsToken, tsast.KindEqualsEqualsToken:
			s.equal(b.Left, b.Right, op == tsast.KindEqualsEqualsToken, t, f)
		case tsast.KindExclamationEqualsEqualsToken, tsast.KindExclamationEqualsToken:
			s.equal(b.Left, b.Right, op == tsast.KindExclamationEqualsToken, f, t)
		case tsast.KindInstanceOfKeyword:
			s.instance(b, t, f)
		case tsast.KindInKeyword:
			if name := skipParens(b.Left); name.Kind == tsast.KindStringLiteral {
				s.filter(b.Right, t, func(mt tsc.Type, r typemap.Rep) bool {
					return r.Kind() != typemap.KindStruct || !s.propertyType(mt, name.Text()).IsZero()
				})
				s.keep(b.Right, ^memberNullish, t)
				s.keep(b.Right, ^memberNullish, f)
			}
		case tsast.KindEqualsToken:
			s.truthy(b.Left, t, f)
		}
		return t, f
	}
	s.truthy(e, t, f)
	return t, f
}

// filter removes from the set of the key that e reads the members, other than
// null and undefined, for which keep is false.
func (s *staleness) filter(e *tsast.Node, st *flowState, keep func(t tsc.Type, r typemap.Rep) bool) {
	sn := s.nodes[skipParens(e)]
	if sn == nil || st.dead || st.sets[sn.key] == 0 {
		return
	}
	k := s.keys[sn.key]
	left := st.sets[sn.key] & memberNullish
	for i, t := range k.types {
		if m := memberAt(i); st.sets[sn.key]&m != 0 && keep(t, k.reps[i]) {
			left |= m
		}
	}
	st.sets[sn.key] = left
}

// truthy narrows the states by the truthiness of e: true in t, false in f.
func (s *staleness) truthy(e *tsast.Node, t, f *flowState) {
	s.keep(e, ^memberNullish, t)
	s.filter(e, f, func(_ tsc.Type, r typemap.Rep) bool {
		switch r.Kind() {
		case typemap.KindFloat64, typemap.KindString, typemap.KindBool, typemap.KindUnknown, typemap.KindMixed:
			return true
		}
		return false
	})
	s.present(e, t)
	if e = skipParens(e); e.Kind == tsast.KindPropertyAccessExpression {
		// A discriminant: s.ok.
		s.filter(e.Expression(), t, func(mt tsc.Type, _ typemap.Rep) bool {
			k := s.propertyType(mt, e.Name().Text())
			return k.IsZero() || !k.IsFalsy()
		})
		s.filter(e.Expression(), f, func(mt tsc.Type, _ typemap.Rep) bool {
			k := s.propertyType(mt, e.Name().Text())
			return k.IsZero() || !k.IsTruthy()
		})
	}
}

// present records in st that the optional chain e, if it is one, did not
// stop: its receivers are not null or undefined.
func (s *staleness) present(e *tsast.Node, st *flowState) {
	for e = skipParens(e); isChainLink(e); e = skipParens(e.Expression()) {
		s.keep(e.Expression(), ^memberNullish, st)
	}
}

// equal narrows the states by x === y (or, if loose, x == y): equal in t,
// different in f.
func (s *staleness) equal(x, y *tsast.Node, loose bool, t, f *flowState) {
	x, y = skipParens(x), skipParens(y)
	if s.constant(x) {
		x, y = y, x
	}
	if !s.constant(y) {
		return
	}
	if y.Kind == tsast.KindNullKeyword || y.Kind == tsast.KindIdentifier {
		absent := memberUndefined
		if y.Kind == tsast.KindNullKeyword {
			absent = memberNull
		}
		if loose {
			absent = memberNullish
		}
		s.keep(x, absent, t)
		s.keep(x, ^absent, f)
		if loose || y.Kind == tsast.KindIdentifier {
			s.present(x, f)
		}
		s.discriminate(x, t, f, func(p tsc.Type) bool {
			return hasNullishType(p)
		}, func(p tsc.Type) bool {
			return p.Kind() == tsc.KindUndefined && absent&memberUndefined != 0 || p.Kind() == tsc.KindNull && absent&memberNull != 0
		})
		return
	}
	lit := s.l.c.TypeAtLocation(y)
	if x.Kind == tsast.KindTypeOfExpression {
		s.typeofIs(x.Expression(), y.Text(), t, f)
		return
	}
	s.keep(x, ^memberNullish, t)
	s.present(x, t)
	if sn := s.nodes[x]; sn != nil && !s.keys[sn.key].volatile && s.l.c.IsTypeAssignableTo(lit, s.typeOf(x)) && !t.dead {
		// The value is the constant, which the checker's type allows.
		t.sets[sn.key] = 0
	}
	s.filter(x, t, func(mt tsc.Type, _ typemap.Rep) bool { return s.l.c.IsTypeAssignableTo(lit, mt) })
	s.filter(x, f, func(mt tsc.Type, _ typemap.Rep) bool { return !s.l.c.IsTypeAssignableTo(mt, lit) })
	s.discriminate(x, t, f,
		func(p tsc.Type) bool { return s.l.c.IsTypeAssignableTo(lit, p) },
		func(p tsc.Type) bool { return s.l.c.IsTypeAssignableTo(p, lit) })
}

// discriminate narrows the object o where x is o.p, by the type of the
// property p in each member: may says whether it allows the constant that
// o.p equals in t, and must whether it allows nothing else.
func (s *staleness) discriminate(x *tsast.Node, t, f *flowState, may, must func(p tsc.Type) bool) {
	if x.Kind != tsast.KindPropertyAccessExpression {
		return
	}
	s.filter(x.Expression(), t, func(mt tsc.Type, _ typemap.Rep) bool {
		p := s.propertyType(mt, x.Name().Text())
		return p.IsZero() || may(p)
	})
	s.filter(x.Expression(), f, func(mt tsc.Type, _ typemap.Rep) bool {
		p := s.propertyType(mt, x.Name().Text())
		return p.IsZero() || !must(p)
	})
}

// constant reports whether e is a literal, null or undefined.
func (s *staleness) constant(e *tsast.Node) bool {
	return isLiteral(e) || e.Kind == tsast.KindNullKeyword ||
		tsast.IsIdentifier(e) && e.Text() == "undefined" && s.l.a.decls[s.l.c.SymbolAtLocation(e)] == nil
}

// typeofIs narrows the states by typeof e === name.
func (s *staleness) typeofIs(e *tsast.Node, name string, t, f *flowState) {
	is := func(_ tsc.Type, r typemap.Rep) bool { n := typeofName(r); return n == "" || n == name }
	s.filter(e, t, is)
	s.filter(e, f, func(_ tsc.Type, r typemap.Rep) bool { return typeofName(r) != name })
	absent := map[string]members{"undefined": memberUndefined, "object": memberNull}[name]
	s.keep(e, ^memberNullish|absent, t)
	s.keep(e, ^absent, f)
	if name != "undefined" {
		s.present(e, t)
	} else {
		s.present(e, f)
	}
}

// instance narrows the states by an instanceof expression.
func (s *staleness) instance(b *tsast.BinaryExpression, t, f *flowState) {
	s.keep(b.Left, ^memberNullish, t)
	info, ok := s.l.classOfIdent(b.Right)
	if !ok {
		return
	}
	related := func(r typemap.Rep) bool {
		return r.Kind() == typemap.KindClass && (r.Class().Inherits(info.cls) || info.cls.Inherits(r.Class()))
	}
	// Where the checker's type before the test is a class that C extends,
	// or C itself, what it makes of the test holds.
	narrowed, err := s.l.m.ValueOf(s.l.c.TypeAtLocation(b.Left))
	exact := err == nil && present(narrowed).Kind() == typemap.KindClass && info.cls.Inherits(present(narrowed).Class())
	s.filter(b.Left, t, func(_ tsc.Type, r typemap.Rep) bool {
		switch r.Kind() {
		case typemap.KindClass:
			return related(r) && !(exact && info.cls.Inherits(r.Class()))
		case typemap.KindStruct:
			return false
		}
		return true
	})
	s.filter(b.Left, f, func(_ tsc.Type, r typemap.Rep) bool {
		return r.Kind() != typemap.KindClass || !r.Class().Inherits(info.cls)
	})
}

// --- Statements ---

// function analyzes the body of the function (or the source file) f. outer is
// the state where an arrow function is created: the checker keeps the
// narrowing of a variable that nothing assigns after that.
func (s *staleness) function(f *tsast.Node, outer *flowState) {
	jumps, catches := s.jumps, s.catches
	s.jumps, s.catches = nil, nil
	defer func() { s.jumps, s.catches = jumps, catches }()
	st := s.start()
	for i, k := range s.keys {
		if outer != nil && len(k.comps) == 0 && !outer.dead {
			st.sets[i] |= outer.sets[i]
		} else if outer != nil && len(k.comps) > 0 {
			st.sets[i] = s.everything(k)
		}
	}
	if f.Kind == tsast.KindSourceFile {
		s.stmts(f.AsSourceFile().Statements.Nodes, st)
		return
	}
	for _, p := range f.Parameters() {
		if init := p.Initializer(); init != nil {
			def := st.clone()
			s.expr(init, def)
			st.join(def)
		}
		s.declare(p, false, st)
	}
	switch body := f.Body(); {
	case body == nil:
	case body.Kind == tsast.KindBlock:
		s.stmts(body.AsBlock().Statements.Nodes, st)
	default:
		s.expr(body, st)
	}
}

func (s *staleness) stmts(ns []*tsast.Node, st *flowState) {
	for _, n := range ns {
		s.stmt(n, st)
	}
}

// loop runs body, one iteration of the loop n from the state at its head
// (which it changes to the state at its end), until nothing changes, and
// leaves the state after the loop in st: exit, joined with the breaks.
func (s *staleness) loop(n *tsast.Node, st *flowState, body func(head *flowState, j *jumpFrame) (exit *flowState)) {
	head := st.clone()
	for {
		before := s.recorded()
		j := &jumpFrame{node: n, loop: true, brk: s.dead(), cont: s.dead()}
		s.jumps = append(s.jumps, j)
		end := head.clone()
		exit := body(end, j)
		s.jumps = s.jumps[:len(s.jumps)-1]
		changed := head.join(end)
		if !changed && before == s.recorded() {
			*st = *s.dead()
			st.join(exit)
			st.join(j.brk)
			return
		}
	}
}

// recorded measures what the analysis has recorded, which only grows.
func (s *staleness) recorded() int {
	n := 0
	for _, m := range s.carried {
		for ; m != 0; m &= m - 1 {
			n++
		}
	}
	return n
}

func (s *staleness) dead() *flowState {
	return &flowState{dead: true, sets: make([]members, len(s.keys))}
}

// jump leaves to the statement that the break or continue n names (or, for a
// return or throw, n nil, the function): it joins st into that statement's
// state and ends the path.
func (s *staleness) jump(n *tsast.Node, st *flowState) {
	var through []*jumpFrame
	for i := len(s.jumps) - 1; i >= 0 && n != nil; i-- {
		j := s.jumps[i]
		if j.isBody {
			through = append(through, j)
			continue
		}
		cont := n.Kind == tsast.KindContinueStatement
		if lab := n.Label(); lab != nil {
			if !s.labelled(j.node, lab.Text()) {
				continue
			}
		} else if j.node.Kind == tsast.KindLabeledStatement || cont && !j.loop {
			continue
		}
		to := j.brk
		if cont {
			to = j.cont
		}
		to.join(st)
		for _, t := range through {
			t.exits = append(t.exits, to)
		}
		break
	}
	st.dead = true
}

// labelled reports whether the statement n has the label name.
func (s *staleness) labelled(n *tsast.Node, name string) bool {
	if n.Kind == tsast.KindLabeledStatement {
		return n.AsLabeledStatement().Label.Text() == name && !isLoop(n.AsLabeledStatement().Statement)
	}
	for p := n.Parent; p != nil && p.Kind == tsast.KindLabeledStatement; p = p.Parent {
		if p.AsLabeledStatement().Label.Text() == name {
			return true
		}
	}
	return false
}

// stmt runs the statement n, changing st to the state after it.
func (s *staleness) stmt(n *tsast.Node, st *flowState) {
	if n == nil {
		return
	}
	switch n.Kind {
	case tsast.KindExpressionStatement:
		s.expr(n.Expression(), st)
	case tsast.KindVariableStatement:
		s.variables(n.AsVariableStatement().DeclarationList, st)
	case tsast.KindFunctionDeclaration:
		s.function(n, nil)
	case tsast.KindClassDeclaration:
		s.class(n, st)
	case tsast.KindBlock:
		s.stmts(n.AsBlock().Statements.Nodes, st)
	case tsast.KindIfStatement:
		i := n.AsIfStatement()
		t, f := s.cond(i.Expression, st)
		s.stmt(i.ThenStatement, t)
		s.stmt(i.ElseStatement, f)
		*st = *t
		st.join(f)
	case tsast.KindWhileStatement:
		w := n.AsWhileStatement()
		s.loop(n, st, func(st *flowState, j *jumpFrame) *flowState {
			t, f := s.cond(w.Expression, st)
			s.stmt(w.Statement, t)
			t.join(j.cont)
			*st = *t
			return f
		})
	case tsast.KindDoStatement:
		d := n.AsDoStatement()
		s.loop(n, st, func(st *flowState, j *jumpFrame) *flowState {
			s.stmt(d.Statement, st)
			st.join(j.cont)
			t, f := s.cond(d.Expression, st)
			*st = *t
			return f
		})
	case tsast.KindForStatement:
		f := n.AsForStatement()
		if init := f.Initializer; init != nil {
			if init.Kind == tsast.KindVariableDeclarationList {
				s.variables(init, st)
			} else {
				s.expr(init, st)
			}
		}
		s.loop(n, st, func(st *flowState, j *jumpFrame) *flowState {
			t, exit := st.clone(), s.dead()
			if f.Condition != nil {
				t, exit = s.cond(f.Condition, st)
			}
			s.stmt(f.Statement, t)
			t.join(j.cont)
			s.expr(f.Incrementor, t)
			*st = *t
			return exit
		})
	case tsast.KindForOfStatement, tsast.KindForInStatement:
		f := n.AsForInOrOfStatement()
		s.expr(f.Expression, st)
		s.loop(n, st, func(st *flowState, j *jumpFrame) *flowState {
			exit := st.clone()
			if f.Initializer.Kind == tsast.KindVariableDeclarationList {
				for _, d := range declarations(f.Initializer) {
					s.declare(d, false, st)
				}
			}
			s.stmt(f.Statement, st)
			st.join(j.cont)
			return exit
		})
	case tsast.KindLabeledStatement:
		j := &jumpFrame{node: n, brk: s.dead(), cont: s.dead()}
		s.jumps = append(s.jumps, j)
		s.stmt(n.AsLabeledStatement().Statement, st)
		s.jumps = s.jumps[:len(s.jumps)-1]
		st.join(j.brk)
	case tsast.KindSwitchStatement:
		s.switchStmt(n, st)
	case tsast.KindBreakStatement, tsast.KindContinueStatement:
		s.jump(n, st)
	case tsast.KindReturnStatement, tsast.KindThrowStatement:
		s.expr(n.Expression(), st)
		s.jump(nil, st)
	case tsast.KindTryStatement:
		s.try(n, st)
	}
}

// variables runs the declarations of a variable declaration list.
func (s *staleness) variables(list *tsast.Node, st *flowState) {
	for _, d := range declarations(list) {
		s.expr(d.Initializer(), st)
		s.declare(d, s.carries(d.Initializer()), st)
	}
}

// class analyzes the members of the class declaration n; the initializers of
// its static fields run where it is.
func (s *staleness) class(n *tsast.Node, st *flowState) {
	for _, m := range n.Members() {
		switch m.Kind {
		case tsast.KindPropertyDeclaration:
			if init := m.Initializer(); init != nil {
				if tsast.HasStaticModifier(m) {
					st.join(s.start())
					s.expr(init, st)
				} else {
					s.expr(init, s.start())
				}
			}
		case tsast.KindMethodDeclaration, tsast.KindConstructor, tsast.KindGetAccessor, tsast.KindSetAccessor:
			s.function(m, nil)
		}
	}
}

// switchStmt runs a switch statement: each clause starts from the states in
// which its case matches, and from the end of the clause before it.
func (s *staleness) switchStmt(n *tsast.Node, st *flowState) {
	sw := n.AsSwitchStatement()
	tag := skipParens(sw.Expression)
	s.expr(tag, st)
	j := &jumpFrame{node: n, brk: s.dead(), cont: s.dead()}
	s.jumps = append(s.jumps, j)
	clauses := sw.CaseBlock.AsCaseBlock().Clauses.Nodes
	starts := make([]*flowState, len(clauses))
	rest := st.clone() // no case so far matches
	for i, c := range clauses {
		if c.Kind == tsast.KindDefaultClause {
			continue
		}
		e := c.AsCaseClause().Expression
		if tag.Kind == tsast.KindTrueKeyword {
			starts[i], rest = s.cond(e, rest)
			continue
		}
		s.expr(e, rest)
		starts[i] = rest.clone()
		s.equal(tag, e, false, starts[i], rest)
	}
	hasDefault := false
	end := s.dead()
	for i, c := range clauses {
		if starts[i] == nil {
			starts[i], hasDefault = rest, true
		}
		at := starts[i].clone()
		at.join(end)
		s.stmts(c.Statements(), at)
		end = at
	}
	s.jumps = s.jumps[:len(s.jumps)-1]
	*st = *end
	if !hasDefault {
		st.join(rest)
	}
	st.join(j.brk)
}

// try runs a try statement. The catch clause starts from any state inside
// the block, and the finally block also from any inside the catch clause;
// the jumps out of either run it first.
func (s *staleness) try(n *tsast.Node, st *flowState) {
	t := n.AsTryStatement()
	frame := &jumpFrame{node: n, isBody: true}
	if t.FinallyBlock != nil {
		s.jumps = append(s.jumps, frame)
	}
	guarded := func(run func()) *flowState {
		in := st.clone()
		s.catches = append(s.catches, in)
		run()
		s.catches = s.catches[:len(s.catches)-1]
		return in
	}
	thrown := guarded(func() { s.stmt(t.TryBlock, st) })
	after := st.clone()
	if c := t.CatchClause; c != nil {
		*st = *thrown
		if d := c.AsCatchClause().VariableDeclaration; d != nil {
			s.declare(d, false, st)
		}
		inner := guarded(func() { s.stmt(c.AsCatchClause().Block, st) })
		thrown = inner
		after.join(st)
	}
	if t.FinallyBlock != nil {
		s.jumps = s.jumps[:len(s.jumps)-1]
		// The finally block runs once for each way in; one state for all
		// of them is enough, as it only adds members. Where it is
		// entered only by a jump or an exception, what follows is dead.
		dead := after.dead
		*st = *after
		st.join(thrown)
		s.stmt(t.FinallyBlock, st)
		for _, to := range frame.exits {
			to.join(st)
		}
		st.dead = st.dead || dead
		return
	}
	*st = *after
}
