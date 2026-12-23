// Package lower translates the TypeScript syntax tree, with information from
// the checker, into a Go syntax tree (go/ast) for package main: statements,
// expressions and functions (WSL-A-0002). Lower is the pipeline's lowering
// stage; it runs only on programs the subset validator (internal/subset)
// accepted, and treats anything else as an internal error (WSL9001) at the
// TypeScript position rather than guessing.
//
// Types come from internal/typemap (WSL-A-0003): a variable or parameter has
// the representation of its declared type, and each reference converts it to
// the type the checker has narrowed it to (Rule 0), such as x.Value() for a
// number | undefined known to be a number, unless a call or an aliased write
// may have undone the narrowing (see "Stale narrowings"). Names come from
// internal/names, declared scope by scope in source order. Every generated
// statement and declaration records its TypeScript position
// (emit.Unit.Positions), from which the emitter writes line directives, so
// that stack traces and runtime traps name the TypeScript file and line.
//
// # The program
//
// Top-level function declarations become Go functions, exported ones with an
// upper-case name (sum becomes Sum). Top-level statements become the body of
// main, run by rt.Main. A top-level variable that a function uses (or that is
// exported, or used before its declaration) becomes a package-level Go
// variable, declared at package level and assigned where the TypeScript
// declaration is, so that the initializations run in source order; the
// others are local to main's body.
//
// # Hoisting
//
// A nested function declaration that is used before its end (called before
// the declaration, recursive, or used by another hoisted function) is hoisted
// as JavaScript hoists it: var f func(...) at the top of its block, then
// f = func(...) {...}, so that functions can call each other in any order.
// Others are defined in place (f := func(...) {...}). A variable used before
// its declaration ends (by a hoisted function, or by a closure defined
// earlier, or in its own initializer, as a recursive arrow function) is
// declared at the top of its block and assigned at its declaration.
//
// # Early accesses
//
// JavaScript throws a ReferenceError for an access to a let, const or class
// before its declaration has run. An access in a function that may run so
// early checks an initialization flag, xInit or C_init, which the declaration
// sets once the variable has its value (rt.TDZ). tdz.go decides which
// functions may: those that are named, directly or through one another, by
// the code before the end of the declaration. The others are lowered without
// a check. In the same way it finds the reads that may come before the first
// assignment of a let without an initializer, whose Go variable then holds
// undefined too (rt.Opt, rt.Nullish or nil).
//
// # Numbers
//
// JavaScript evaluates every operation on doubles; Go evaluates constant
// expressions exactly at compile time, rejects 1/0 and has no negative zero
// constant. Operations on constants stay Go constants only where the results
// agree; otherwise the left operand is wrapped in rt.Num, which makes the
// operation a run-time one (see num.go). Go may also fuse a product and a sum
// into a fused multiply-add, which JavaScript never does, so every product is
// rounded explicitly: float64(x * y). % is math.Mod and ** is rt.Pow.
//
// # Strings
//
// A string is a plain Go string holding UTF-8 (WSL-A-0004). String
// concatenation and template literals are one chain of Go '+', and s += y is
// Go's s += y; numbers convert with rt.NumberToString and booleans with
// rt.BoolToString. String literals are Go string literals of their UTF-8
// value: the subset rejects lone surrogates, which UTF-8 cannot hold.
//
// The string methods (strings.go) lower to Go's strings.Contains,
// strings.HasPrefix and strings.HasSuffix (includes, startsWith, endsWith)
// and to rt.StrRepeat, rt.StrReplace, rt.StrReplaceAll, rt.StrSplit and
// rt.StrTrim, rt.StrTrimStart and rt.StrTrimEnd. for (const ch of s) is
// for ch := range rt.StrValues(s), over the code points. <, <=, > and >= on
// strings compare in UTF-16 code-unit order, as rt.CompareUTF16(a, b) < 0,
// or as Go's a < b where an operand is a literal with characters below
// U+D800 only, which makes the two orders agree.
//
// # Library functions for numbers
//
// String(x), toString, toFixed, Number(x), parseInt, parseFloat, the
// predicates and constants of Number, and the Math functions (numbers.go)
// lower to Go's math.Floor, math.Ceil, math.Trunc, math.Abs and math.Sqrt,
// which give JavaScript's results, and to the runtime's conversions
// (rt.StringToNumber, rt.ParseInt, rt.ParseFloat, rt.ToFixed, …) and Math
// functions (rt.MathRound, rt.MathMin, rt.MathMax, rt.MathHypot, …); Math.pow
// is rt.Pow, as ** is. The constants of Number are Go constants (they are
// exact doubles); those of Math are rt.Num(math.Pi) and so on, Go's
// constants rounded to the doubles V8 uses, kept out of Go's exact constant
// arithmetic. NaN is math.NaN() and Infinity math.Inf(1).
//
// # Errors, throw and try
//
// An Error, TypeError or RangeError is an *rt.Error (errors.go):
// new Error(m) is rt.NewError(m) (rt.NewTypeError, rt.NewRangeError), with
// no argument for no message or the literal undefined and m.ValueOr("") for
// a message that may be undefined; e.message and e.name are the fields
// e.Message and e.Name; an error in a template literal or a concatenation is
// e.String(), Error.prototype.toString. throw e is the statement rt.Throw(e),
// which panics with an *rt.Thrown that rt.Main reports as uncaught. Go does
// not know that rt.Throw never returns, so completes treats it as not
// completing (a case clause that ends in a throw gets no fallthrough), and a
// function with a result whose end is reached only by throwing ends with
// panic("unreachable") (implicitReturn).
//
// A try statement (tryStmt, try.go) is rt.Try(body, catch, finally), each
// block a function literal and nil for an absent clause, when no return,
// break or continue leaves its try or catch block:
//
//	try { a } catch (e) { b } finally { c }   rt.Try(func() { a }, func(e any) { b }, func() { c })
//	try { a } catch { b }                     rt.Try(func() { a }, func(any) { b }, nil)
//
// A Go jump cannot leave a function literal, so when one does (an exit), the
// try and catch literals return an rt.Completion instead: rt.Normal at their
// end, and a code per exit (kind and target), numbered from 1 per try
// statement; rt.TryC runs finally and returns the code, and an if chain
// after the call performs the real jump where the try statement is:
//
//	if exit := rt.TryC(func() rt.Completion { …; result = x; return 1 … return 2 … return rt.Normal },
//		nil, func() { c }); exit == 1 { return result } else if exit == 2 { continue }
//
// Not a Go switch: a break in it would leave the switch. Nothing lowering
// adds between the try statement and the jump's target is a Go loop or
// switch, so an unlabelled break or continue there targets the statement it
// does in JavaScript; labelled jumps keep their Go labels (goto for a
// labelled block). A returned value is assigned, before finally runs, to a
// variable declared before the outermost try statement that returns, which
// nested try statements share; in a nested try statement, an exit that
// leaves the enclosing one too returns the enclosing statement's code
// (exitStmt). A try statement that cannot complete normally leaves the
// condition off its last exit, or calls rt.TryC as a statement before its
// only one, so that Go and go vet see the end as unreachable. The subset
// rejects jumps out of a finally block, which stays a func().
//
// The catch binding has type unknown, which is Go any (typemap.Unknown,
// declaredRep); a binding that is never read is left out. e instanceof
// TypeError is rt.InstanceOfTypeError(e) (likewise for Error and
// RangeError). Where the checker has narrowed the binding to an error, Rule
// 0 converts it with rt.AsError(e) (typemap.AssertError), which also accepts
// a later user subclass that embeds rt.Error; unnarrowed, it is only tested
// or rethrown, rt.Throw(e). Variables declared outside and assigned in a
// block are captured by the function literal, which runs before rt.Try
// returns, so reads after the statement see the assignments as in
// JavaScript; the analyses of analyze.go (closureWritten) are about
// TypeScript functions, which the blocks are not. A try statement completes
// when its try or catch block does and its finally block, if any, does too
// (tryCompletes; in the rt.TryC form, the dispatch says so).
//
// A function whose result type is never (written, or inferred for an arrow
// function that only throws) has no Go result, as a void one. A call of one
// (value.never) is a statement that does not complete either (neverStmt);
// where a value is expected it delivers nothing: in place of a return, and
// in a function literal that returns a value, it is followed by
// panic("unreachable") (neverStmts), and elsewhere it becomes
// func() T { f(); panic("unreachable") }() (convert):
//
//	return fail("m")            fail("m"); panic("unreachable")
//	x ?? fail("m")              func() T { if v, ok := x.Get(); ok { return v }; fail("m"); panic("unreachable") }()
//	const y = c ? 1 : fail("m") var y float64; if c { y = 1 } else { fail("m") }
//
// # Conditionals and nullish coalescing
//
// Go has no conditional expression. c ? a : b lowers to if statements that
// deliver the chosen branch's value: in place of the statement where the
// conditional is a whole statement, initializer, assigned value or returned
// value, and inside an immediately invoked function literal elsewhere. a ??
// b is a.ValueOr(b) for an rt.Opt and a literal b, and a function literal
// that tests a and evaluates b only if it is null or undefined otherwise;
// x ??= y is an if statement (see conditional.go).
//
// # null
//
// The literal null has no Go expression of its own: like undefined, it is
// converted to the slot it flows into (rt.None[T]() for a T | null,
// nil for a reference, rt.NullishNull[T]() for a T | null | undefined).
// x === null and x === undefined test the absent value the representation
// says x can hold (!o.IsSome(), xs == nil, n.IsNull(), n.IsUndefined()),
// and are false for a value that cannot be that absent value; x == null
// tests for either (!n.IsPresent()). Values whose absent values differ (a
// T | null and a T | undefined) compare as rt.Nullish values, since
// null !== undefined. Reading an element of an array of T | null gives an
// rt.Nullish (rt.NullOptElem, rt.NullRefElem), as JavaScript's read can
// also be undefined. console.log marks the depths at which an empty rt.Opt
// or a nil array is null (rt.WithNulls), since the runtime cannot tell an
// rt.Opt for null from one for undefined.
//
// # Truthiness, '&&' and '||'
//
// A condition, or the operand of '!', is tested with JavaScript's
// truthiness, inline where the value is a variable: n != 0 && n == n for a
// number (rt.Truthy(x) for any other number expression, evaluated once),
// s != "" for a string, o.ValueOr(zero) tested for an rt.Opt or rt.Nullish,
// xs != nil for an array, function, error or object that may be null or
// undefined (and
// n.IsPresent() for one that may be both); a boolean is its own test. In
// a condition, '&&' and '||' are Go's operators over the operands' tests. As
// values, '&&' and '||' between booleans are Go's operators; otherwise they
// return an operand, lowered like a conditional into if statements (in place,
// or in a function literal) that evaluate the left operand once and the
// right one only if it is returned (see logical.go).
//
// # Bitwise operators
//
// &, |, ^, <<, >> and >>> convert their operands with rt.ToInt32 (rt.ToUint32
// for the left operand of >>>), mask shift counts with & 31 and convert the
// int32 or uint32 result back to float64. Constant operands are converted at
// compile time, and operations on two constants are folded.
//
// # Loops and labels
//
// do { … } while (c) is for first := true; first || c; first = false { … },
// so that continue evaluates the condition. A labelled loop keeps its label
// in Go; a labelled block is followed by its label, and break label jumps
// there with goto. Labels that no jump names are left out, since Go rejects
// unused labels, and each Go function has its own namespace of labels
// (see labeledStmt).
//
// # Switch
//
// A switch on a number, string or boolean is a Go expression switch, which
// evaluates the value once and the cases in order until one matches, takes
// default only if none does, and compares with ==, which is JavaScript's ===
// on these types (NaN matches nothing, -0 matches 0). A clause that can
// complete normally ends with fallthrough; empty case clauses share the next
// case; switch (true) is a tagless switch. JavaScript gives the whole switch
// one scope: a variable declared in one clause and used in another is
// declared before the Go switch, with a flag that its declaration sets and
// that each access from another clause checks (rt.TDZ), since JavaScript
// throws a ReferenceError when the switch starts after the declaration (see
// switch.go).
//
// # Assignments as values
//
// Assignments, compound assignments, ++ and -- are statements in Go. Used as
// statements they lower to the Go statement; used as values they lower to an
// immediately invoked function literal that assigns and returns the value
// (see assign.go).
//
// # Parameters and spread
//
// An optional parameter, or one with a default value, is an rt.Opt[T] (or a
// reference that may be nil) in the Go signature; a call that leaves the
// argument out passes undefined (rt.None[T](), nil). A default is applied at
// the top of the callee, in parameter order, only where the argument is
// undefined (b := b_.ValueOr(2), or b, ok := b_.Get(); if !ok { b = … }),
// so the parameter has the checker's type T inside. A rest parameter is a
// trailing *rt.Array[T] that the caller builds from the remaining
// arguments. A spread element copies its array's elements (or the values of
// another iterable, see Iterables) when it is
// evaluated (xs.Spread()), and rt.Concat joins the parts of an array literal
// or argument list in order. A function value whose Go type differs from the
// function type it flows into (fewer or optional parameters, a result where
// none is expected, a rest parameter) is wrapped in an adapter, a function
// literal of the expected type (see params.go).
//
// # Array methods
//
// The array methods are the methods of rt.Array, or generic functions where
// Go methods cannot express them (rt.ArrayMap, rt.ArrayReduce,
// rt.ArrayFilterAs, and rt.ArrayIndexOf, rt.ArrayLastIndexOf and
// rt.ArrayIncludes, which need comparable elements). A callback gets the
// representation func(T, float64, *rt.Array[T]) R of JavaScript's (value,
// index, array): an arrow function written in place is lowered with it,
// ignoring the parameters it does not declare; any other function is
// adapted. A predicate that does not return a boolean is tested for
// truthiness through rt.Predicate; a type predicate that narrows the
// element type filters with rt.ArrayFilterAs and a conversion. at, pop,
// shift, find and findLast return an rt.Opt[T] converted as an index read
// is. An omitted or undefined index argument is passed as 0, an omitted or
// undefined end (and the omitted fromIndex of lastIndexOf and deleteCount
// of splice) as math.Inf(1), which the specification treats the same.
// sort without a comparator is Sort, with one SortFunc, and SortNulls and
// SortFuncNulls for elements T | null; the runtime sorts with a port of
// V8's TimSort (see arrays.go).
//
// # Data shapes
//
// A data shape (an interface or type alias with only properties, an object
// type literal, the type of an object literal) is a Go struct used as *S,
// one per structure (WSL-I-0005 decision A, typemap.Shape): Point,
// type P = { x: number; y: number } and the type of { y: 2, x: 1 } are one
// struct. Before any statement is lowered, registerShapes declares every
// interface and type alias to the Mapper in source order, so that a struct
// is named after the first declaration of its structure (else synthesized,
// as Obj_x_y), maps the type of every node so that every struct is known,
// and names the structs in the package scope before any other name, so
// that no Go name can hide one; the structs that the code uses are declared
// after the imports. Fields are unexported, named after the properties
// (escaped as names.Base escapes, type → type_), in the order of the
// first declaration. An optional property p?: T is the representation of
// T | undefined, where an empty rt.Opt, an absent rt.Nullish or nil is the
// missing property (exactOptionalPropertyTypes is required, WSL1001).
//
//	{ y: f(), x: g() }        &Point{y: f(), x: g()}
//	o.p (p?: number)          o.p, an rt.Opt[float64]; o.p.Value() where narrowed
//	o.x += 1, o.x++           o.x += 1, o.x++
//	o.n = f()                 o.n = f(), with o pinned (rt.Val(o)) if f may assign o
//	a === b                   a == b: identity
//
// An object literal is built for its contextual type, if that is a data
// shape (an optional property it leaves out is a zero, missing field), else
// for its own type, with keyed fields in the order written, which Go
// evaluates in that order whatever the struct's field order; reads that a
// later value may change are pinned (see Order of evaluation). A property
// read converts the field per Rule 0 (fieldRead). A write or compound
// assignment stores to the field (assignProperty in assign.go), reusing
// the object's expression when it is a variable or a chain of property
// reads that the right-hand side cannot change, else through a temporary.
// A property of a function type is called as the Go func field. A value of
// one shape flowing into a slot of another (WSL-A-0003 rule 5), or a
// non-object into a shape, has no conversion: convert reports it (rule5,
// WSL2002) with a suggestion to build the object explicitly.
//
// # Arrays seen through a wider type
//
// A ("a" | "b")[] and a string[] are one Go type, but an element pushed
// through the second would break what the first promises, so convert rejects
// the one where the other is expected (alias.go, WSL2002, WSL-A-0003 rule 5)
// and suggests a readonly type or a copy. A new array (value.fresh: a
// literal, or the result of slice, map, filter, concat and the like, also
// through ?:, ?? and ?.) takes the type expected instead, as nothing else
// refers to it.
//
// # Printing objects and property order
//
// console.log prints an object's properties in the order JavaScript gives
// them (WSL-I-0005 decision B, print.go). The shapes that the program may
// print (those of the console arguments and of their properties) get a
// table and methods that describe their objects to the runtime, without
// reflection (rt.Object):
//
//	var Point_js = rt.ObjectType{Props: []rt.Prop{{Name: "x"}, {Name: "y"}}}
//	func (o *Point) JSObject() *rt.ObjectType   &Point_js, nil for a nil o
//	func (o *Point) JSProp(i int) any           the field i
//
// Before anything is lowered, analyzeObjects looks at every object literal
// of each printed shape and every assignment of one of its optional
// properties. If the literals write orders that one order of all the
// properties follows, and no optional property is assigned later, the
// table holds that order (Order, when it is not the fields') and the struct
// is unchanged. Otherwise the shape is Ordered: the struct gets a field
// jsOrder rt.Order, which each literal sets to the indices of its
// properties in the order written, and each assignment of an optional
// property extends after the store (o.jsOrder.Add(i), which keeps a
// property that is already there in its place):
//
//	{ n: 3, m: 4 }            &Mixed{n: 3, m: 4, jsOrder: "\x01\x00"}
//	o.opt = v                 o.opt = v; o.jsOrder.Add(1)
//
// A shape that is never printed, nor passed to Object.keys, gets neither.
//
// A spread literal or object rest element (spread.go) builds its object
// from other objects, so its order follows theirs: the analysis also
// decides the shapes spread into a decided shape, and counts each such site
// as an order (the written properties and the sources' fixed orders, a
// later property keeping its place), unless a source is Ordered or the
// position of a property depends on whether a source has it; then the
// shape is Ordered, and the site extends the order step by step
// (Order.Add, Order.AddMapped).
//
// # Destructuring, object spread and optional chaining
//
// A destructuring pattern (destructure.go), in a declaration, a parameter, a
// for…of loop or an assignment, lowers to one statement per element, in the
// pattern's order; the source is evaluated once, into a temporary unless it
// is a variable the pattern cannot assign; a default is evaluated only where
// the value is undefined; an assignment target's object and index are
// evaluated before its value is read:
//
//	const { a, b = f(), ...r } = o   a := o.a; b, ok := …; r := (a new object)
//	const [x, , y = 1, ...t] = xs    x := xs.Get(0); y := xs.Get(2).ValueOr(1); t := xs.Rest(3)
//	[a, b] = [b, a]                  v := b; v_2 := a; a = v; b = v_2
//
// An array pattern reads through rt.ArrayIter where a default or target may
// change the array (JavaScript's iterator protocol). Object spread
// (spread.go) builds the new object step by step in a function literal, each
// source copied when it is evaluated, an optional property only if present,
// a null or undefined source not at all. An optional chain (chain.go) lowers
// as '??' does, to if statements that deliver its value or an immediately
// invoked function literal: each '?.' tests its receiver, and the rest of the
// chain is lowered on the receiver's present value, so nothing after an
// absent receiver is evaluated.
//
// # Tuples
//
// A tuple (tuples.go, WSL-T-0045) is a pointer to a struct with a field per
// element, declared as a data shape's is:
//
//	const t: [string, number] = [f(), 1]   t := &Tuple_string_number{V0: f(), V1: 1}
//	t[1] += 2                              t.V1 += 2
//	t.length                               rt.TupleLen(t, 2)
//	const [a, , b = 1] = t                 a := t.V0; b := t.V2.ValueOr(1)
//
// An array literal is a tuple or an array by the type its context expects:
// where that type is a tuple's, the literal is built as it (arrayLiteralRep).
// The default of a destructuring pattern has no such context in tsc, so the
// lowering records what it expects of the literals in it (expectLiteral).
// Element reads and writes are field accesses and go through the code for
// data-shape properties (field, propertyTarget); for the order of evaluation
// they are reads and writes of the heap, as those are. Destructuring reads
// the fields in order (destructureTuple; destructureFields takes the values
// themselves, for a source that need not be allocated); there is no
// iterator, since the length is fixed, but a field is read only when its
// element's turn comes, after the defaults and targets before it. A rest
// element is a new tuple. A tuple describes itself to the runtime as an
// object does, with a table marked Tuple, and prints as an array. A tuple
// where an array, or a tuple of another struct, is expected is rejected
// (tupleRule5).
//
// # Maps and sets
//
// Maps and sets (collections.go, WSL-T-0046) are rt.Map and rt.Set, whose
// methods are those of JavaScript:
//
//	new Map([["a", 1]])          rt.MapOf[string, float64](rt.Entry[string, float64]{Key: "a", Value: 1})
//	new Set(xs)                  rt.NewSet[float64](xs.Spread()...)
//	new Map(m)                   rt.MapFrom(m.Entries())
//	m.get(k) ?? 0                m.Get(k).ValueOr(0)
//	for (const [k, v] of m)      for k, v := range m.Entries()
//
// new Map(…) and new Set(…) build the map or set that their context expects,
// if there is one, and else that of their own type; no one else has seen the
// new object, so it need not have the narrower type that tsc infers from the
// argument. After that nothing converts it: a map or set where one with
// other types of keys or values is expected is rejected (collectionRule5).
// The result of get is converted as an element read is (narrowElement). A
// loop over a map builds the entry, a tuple, only if its variable is not a
// pattern; the iterators are live, so a loop needs no other care when its
// body changes the map. The receiver and the arguments of a method are
// evaluated in order (operands); size is a call, which that ordering
// already covers.
//
// # Dictionaries
//
// Record<string, V> and { [key: string]: V } (dicts.go, WSL-T-0048) are
// rt.Dict, an object whose keys are known only at run time; the file lists
// what each construct becomes. A read is an rt.Opt or a nil reference,
// converted to the narrowed type as an element read is (narrowElement);
// where a consumer can take undefined (console.log, typeof, ===, a
// condition) it is read in full instead, because the checker keeps a
// narrowing over a 'delete' (exprOrMissing). An object literal is a
// dictionary where its context is one, and its entries are evaluated in
// order. A data shape and a dictionary are never converted to each other,
// nor are dictionaries with different values (dictRule5).
//
// # Iterables
//
// The operands of for…of, spread, Array.from, new Map, new Set and
// Object.fromEntries (iterate.go, WSL-T-0047) are consumed at once, so that keys(), values()
// and entries() need no iterator object: iterate lowers an array, a string, a
// map, a set or such a call to a Go iterator, an iter.Seq of values or an
// iter.Seq2 of the two elements of each entry:
//
//	for (const [i, x] of xs.entries())      for i, x := range xs.Entries()
//	[...m.keys()]                           rt.NewArray[string](rt.Collect(m.Keys())...)
//	Array.from(s, (x) => …)                 rt.ArrayFrom(s.Values(), func(x, _ float64) … { … })
//	Array.from(m, ([k, v]) => …)            rt.ArrayFromPairs(m.Entries(), func(k string, v, _ float64) … { … })
//	Array.from({ length: n }, (_, i) => …)  rt.ArrayFromLength(n, func(i float64) … { … })
//
// An entry becomes a tuple only where a value needs it (joined): a loop or a
// callback with a pattern binds the two elements themselves (pairPattern),
// and new Map takes them as they are (paired). The iterators are live, and
// Array.from reads each value after the callback has returned for the one
// before. A spread reads all its values where it stands, in a call, which
// keeps the order among the operands around it (rt.Collect). Values go to a
// slot of another representation converted one by one, since the source is
// only read. The array that Array.from makes is of the type its context
// expects, as a new map or set is (arrayFromRep).
//
// # The functions of Object
//
// Object.keys, values and entries of a dictionary (objectfuncs.go,
// WSL-T-0049) are new arrays of what it holds at the call, of the element
// type their context expects. As an operand (above), Object.entries is a Go
// iterator over the same snapshot (Dict.Pairs), without array or tuples:
//
//	Object.keys(d)                            rt.NewArray[string](d.Keys()...)
//	for (const [k, v] of Object.entries(d))   for k, v := range d.Pairs()
//	Object.fromEntries(m)                     rt.DictFrom(m.Entries())
//	Object.keys(o)                            rt.ObjectKeys(o)
//
// Object.fromEntries takes any operand whose values are pairs, converts the
// keys to strings as JavaScript does (propertyKey) and builds the dictionary
// that its context expects (fromEntriesRep). Object.keys of a data shape, or
// of a union of them, reads the table and the property order that printing
// uses, which the analysis therefore also decides for these shapes (keyed,
// see print.go), and asks the object which optional properties it has
// through a generated method (JSHas), as the properties' values need not be
// printable.
//
// # Classes
//
// A class (classes.go, WSL-T-0034), declared at the top level, is the Go
// struct of its instance fields (typemap.Class), used as *C, with a
// constructor function, Go methods on *C for its methods, getters and
// setters (receiver this), and package-level variables and functions for
// its static fields and methods:
//
//	new Account("ada")       NewAccount("ada", rt.None[float64]())
//	a.deposit(5)             a.deposit(5)
//	a.last, a.last = v       a.get_last(), a.set_last(v)
//	Account.opened++         Account_opened++
//	a instanceof Account     a != nil
//
// The constructor (func NewC(…) (this *C)) allocates the object, runs the
// field initializers in declaration order, applies the parameters' default
// values, assigns the parameter properties and runs the body, as
// JavaScript does with useDefineForClassFields. Static initializers run in
// main where the class declaration is. A compound assignment or ++ of an
// accessor evaluates the object once and calls the getter, then the
// right-hand side, then the setter. Printing reads a table per class with
// its name, its fields (private ones hidden) and its accessors (for %o).
// A use of a class in a function that may run before the declaration
// checks the class's initialization flag (rt.TDZ, see tdz.go). Methods,
// constructors, accessors and instance field initializers are functions of
// their own for the analysis, which may run at any time.
//
// Inheritance (hierarchy.go, WSL-T-0035): a subclass's struct embeds its
// base's, and a value typed as a class is a *C pointing at the C part of
// the object (&d.B where a D flows into a B slot). The root of a hierarchy
// holds self, the most-derived object, typed as the hierarchy's interface;
// a call of a method or accessor that a subclass of the receiver's class
// overrides (or that is abstract) dispatches through it:
//
//	b.area()                 b.self.area()                 overridden
//	b.describe()             b.describe()                  not overridden
//	m.hook()                 m.self.(IMid).hook()          introduced in Mid
//	super.describe()         this.Shape.describe()
//	super(a)                 initShape(&this.Shape, a)     then the fields
//	b instanceof Circle      asCircle(b.self) != nil
//
// A class with subclasses has an init function (initC(this *C, …)) that
// does what its constructor does after allocating; NewC allocates, sets
// self and calls it, and a subclass's super(…) calls it on its base part,
// then runs the subclass's field initializers and parameter properties.
// Narrowing to a subclass (Rule 0) and the result of a base method
// returning this, called on a subclass, convert with asD (a type switch
// over the hierarchy's classes); equality compares the base parts. A
// class of a printed hierarchy gets JSSelf, so that the runtime prints and
// identifies a base part as the whole object.
//
// Subclasses of Error (errorclasses.go, WSL-T-0036) are classes of a
// hierarchy, even alone, whose root embeds rt.Error. NewC binds it to the
// object and its class's name (rt.BindError), and super(m) at the root, or
// the implicit constructor of a class whose constructor and bases' are all
// implicit (NewC(message ...string)), is rt.InitError(&this.Error, m) (or
// InitTypeError, InitRangeError). An object flows into an Error slot as
// &x.Error, and back with asC(e.Self()); a caught value, which rt.Throw
// makes the object itself, narrows with asC(e). message and name read
// x.Error.Message and x.Error.Name, this.name = v in a constructor assigns
// x.Error.Name, and `${e}` is x.Error.String(). The hierarchies whose
// fields can all be printed get print tables, so that rt.Main reports an
// uncaught object with its properties as Node.js does
// (reportErrorClasses).
//
// # Behavioural interfaces
//
// An interface with methods (ifaces.go, WSL-T-0037) is a Go interface: a
// method per method signature, a getter and (unless readonly) a setter per
// data property (typemap.Iface). Its values hold the most-derived object:
// a class's object converts as x.self.(I) in a hierarchy and I(x)
// otherwise, nil-safe, once the class is known to satisfy the interface
// (satisfies: the same Go names and representations for its methods and
// accessors; a field gets a synthesized getter and setter on the class
// that declares it, fieldAccessor; a missing optional property a getter
// giving undefined, absentMember). An object literal whose type is a
// behavioural interface is a struct per literal (litInfo), its methods
// closures in fields that its Go methods call. Property reads call the
// getter, writes and compound assignments go through accessorAssign as for
// a class's accessors, calls call the Go method, instanceof and Rule 0
// test and convert the held object (asC, rt.As), and === compares the
// interface values (or, between unrelated interfaces, Go any). Printing
// prints the held object; the objects a printed interface may hold are
// every class and literal whose type is assignable to it
// (collectImplementers), and a literal's method prints as rt.Function.
//
// # Unions of object types
//
// A union of data shapes and classes (unions.go, WSL-T-0038) is a sealed Go
// interface (typemap.Union): a marker method per union, declared on each
// member's struct, and a getter per property (the discriminant among them)
// and a forwarding method per method that the program reaches through the
// union, declared on the members on demand (unionDecls). Its values hold
// the object: U(x) for a data shape, x.self.(U), the most-derived object,
// for a class of a hierarchy, nil-safe where the value may be absent. A
// union's interface embeds the interfaces of the unions that include its
// members, so that a narrower union converts to a wider one in Go.
// Narrowing is Rule 0: a reference the checker has narrowed by the
// discriminant (if, switch, '?:', '&&', '||'), by 'in' or by instanceof
// converts with rt.Narrow[T](x) (a type assertion) or asC(x); a switch on the
// discriminant is a switch on its getter. An object literal written for a
// union builds the struct of the member its type is assignable to
// (literalMember). 'p' in x is a constant, the presence of an optional
// field, or a type switch over the members (inExpr). === compares the
// interface values, an object converted to the union (equalUnions).
// Printing prints the held object; every member, and for a class its
// subclasses, is collected as printed. A value of type never (a reference
// narrowed to never, a variable or parameter declared never, as in
// exhaustiveness checks) is code that never runs: rt.Unreachable(), lowered
// as a call that does not return, and such a variable has no Go variable.
//
// # Mixed unions of primitives and typeof
//
// A mixed union (mixed.go, WSL-T-0039) is a Go any holding a float64, a
// string or a bool, nil for undefined and rt.Null for null
// (typemap.KindMixed). A value converts into it as any(x), an integer
// constant first typed float64 (convert), and out of it by Rule 0 where the
// checker has narrowed it, typeof x === "string" in an if, a switch
// (typeof x), an early return, '&&', '||' or '?:', === against a member or
// an absent value, or truthiness: rt.Unbox[string](x). The encoding describes the
// value, so === is Go's == on two any values (the other operand converted
// to one: different types are unequal, NaN is unequal to itself, -0 equals
// 0); === undefined and === null are x == nil and x == rt.Null, and
// x == null rt.IsNullish(x); a test of truthiness is rt.TruthyAny(x); a
// template literal, + with a string and String(x) use rt.AnyToString, and
// Number(x) rt.AnyToNumber; '??' tests rt.IsNullish; a switch on a mixed
// value converts each case to any; printing passes the any itself; and a
// destructuring default applies where the value is nil. typeof x is
// rt.TypeOf(x) for a mixed union, a caught value and any value that cannot
// be absent (a literal's is a constant); for a value that may be absent it
// is decided by its presence from the representation's own typeof
// (rt.TypeOfPresent, rt.TypeOfNullish), null giving "object" (typeofExpr).
//
// # Order of evaluation
//
// JavaScript evaluates operands left to right. Go orders the calls of an
// expression, but may read a variable after a later call (gc does in
// x + f()). An operand that reads a variable outside a call, followed by an
// operand that may assign that variable (directly, or by running code of
// the program, which may assign the variables that some function assigns), is
// wrapped in rt.Num or rt.Val, an identity call that Go evaluates in order
// (see lowerer.operands). A call runs code of the program unless it calls a
// library function that is given none to call: xs.map(f), m.forEach(f) and
// Array.from(ys, f) do; xs.push(v), m.get(k) and console.log do not
// (analysis.runsProgramCode). A property read (the field o.p, also of an object of a
// class, and a class's static field) is a memory read like a variable read:
// the analysis counts it as a read of heap, which any call that runs code of
// the program (methods, getters, setters and constructors included), and
// any property assignment, may write, so o.p + f() is rt.Num(o.p) + f(), and
// o.p + xs.push(v) stays o.p + xs.Push(v).
//
// # Stale narrowings
//
// The checker keeps a narrowing of a variable or a path (o.p, t[0], d.k)
// across a call or an assignment through an alias that undoes it. A data-flow
// analysis of each function (stale.go, WSL-T-0026) follows which members of
// the declared type a reference may have beyond the narrowed type; a read
// that may give one is stale, and is not converted by Rule 0 (staleread.go):
//
//	k + 1                     rt.AnyToNumber(rt.OptAny(k)) + 1
//	k === undefined           !k.IsSome(), not the constant false
//	cur.n                     rt.Need(cur, "Cannot read properties of undefined (reading 'n')").n
//	const p: P = o.next       p := rt.Held(o.next), which traps (exit 70)
//	const p: P = cur          rejected (WSL2010)
//
// Every other read is converted as if there were no analysis. Where a program
// has stale reads, a function that the checker proves never to reach its end
// traps there (implicitReturn), as a value may match no case of a switch.
//
// # Unused variables
//
// Go rejects a local variable that is never read; TypeScript allows it. A
// variable that the program never reads is used with _ = x after its
// declaration.
package lower
