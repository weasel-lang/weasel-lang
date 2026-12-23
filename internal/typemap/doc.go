// Package typemap maps TypeScript types to their Go representations, as
// decided in .vloom/WSL-A-0003.md, for the language slice of WSL-I-0001,
// null (WSL-T-0021), optional, default and rest parameters (WSL-T-0022),
// the error types (WSL-T-0015), data shapes (WSL-T-0031), classes
// (WSL-T-0034), behavioural interfaces (WSL-T-0037), unions of object
// types (WSL-T-0038), mixed unions of primitives (WSL-T-0039), tuples
// (WSL-T-0045), maps and sets (WSL-T-0046), and dictionaries (WSL-T-0048).
//
// A Rep describes a Go representation. Its GoType is a go/ast expression
// that qualifies runtime types with the package identifier rt
// (RuntimePackage). A Mapper, built over a tsc.Checker, maps checker types:
//
//	number, numeric literal types            float64
//	boolean, true, false                     bool
//	string, string literal, template literal string (holding UTF-8)
//	T[], Array<T>, readonly T[]              *rt.Array[T']
//	Map<K, V>, ReadonlyMap<K, V>             *rt.Map[K', V'] (see Maps and sets)
//	Set<T>, ReadonlySet<T>                   *rt.Set[T'] (see Maps and sets)
//	Record<string, V>, { [k: string]: V }    *rt.Dict[V'] (see Dictionaries)
//	T | undefined, T' a value representation rt.Opt[T']
//	T | undefined, T' a reference            T', with nil for undefined
//	T | null, T' a value representation      rt.Opt[T'], empty for null
//	T | null, T' a reference                 T', with nil for null
//	T | null | undefined                     rt.Nullish[T'] (value or reference T')
//	literal unions of one primitive          that primitive (1 | 2 → float64)
//	string | number, "a" | 1 | true | null, … any (see Mixed unions of primitives)
//	Error, TypeError, RangeError             *rt.Error (and unions of them)
//	(a: A, b: B) => R                        func(A', B') R'
//	interface / type / { x: A; y?: B }       *S, a struct per structure (see Data shapes)
//	[A, B], readonly [x: A, y: B]            *S, a struct per structure (see Tuples)
//	class C (its instance type, and this)     *C, a struct per class (see Classes)
//	interface / type / { m(): R; x: A }       I, a Go interface (see Behavioural interfaces)
//	A | B, data shapes and classes           U, a sealed Go interface (see Unions of object types)
//	(a?: A, ...bs: B[]) => R                 func((A | undefined)', *rt.Array[B']) R'
//	void, as a function's return type        no result
//	never, as a function's return type       no result (the function never returns)
//	never, as a parameter's type             rt.Never (Never; no call passes a value)
//
// Value representations are float64, bool, string, rt.Opt and rt.Nullish;
// reference representations, whose absent value is nil, are *rt.Array,
// *rt.Map, *rt.Set, func, *rt.Error, the *S of a data shape or a tuple, the *C of a class and the Go
// interface of a behavioural interface. A mixed union of primitives (Go
// any) is neither: it holds both absent values itself. The error types are those of the standard library
// (lib.es5.d.ts and the later lib files that extend them), recognised by
// the declarations of their symbol (ErrorName, IsErrorType), not by name; the
// other error types of the library (SyntaxError, …) are not supported yet. tsc flattens unions, so boolean | undefined arrives as
// true | false | undefined and is still rt.Opt[bool].
//
// Which absent value an empty rt.Opt or a nil reference stands for, null or
// undefined, is not part of the Go type but of the Rep (Rep.Absent): the
// lowering needs it to compare with null and undefined, to convert into an
// rt.Nullish, and to print. Rep.Equal compares it for an rt.Opt, so that an
// rt.Opt for null and one for undefined never convert silently, but not for
// a reference, whose Go value is the same whether it can be absent or not
// (number[] and number[] | null are assignable to each other in Go).
// Rep.Describe shows it.
//
// A Rep also holds what a narrowing can rely on beside the Go type: literal
// types, the members of unions, and whether an array is readonly. An array
// is of one representation with another only if the elements are the same in
// all of this, and a readonly one takes arrays of narrower elements (alias.go:
// Rep.Like, Rep.Equal and Rep.Fits; WSL-A-0003 rule 5).
//
// A function type must have exactly one call signature and nothing else (no
// construct signatures, properties or index signatures). Its signature must
// not be generic and must not have a this parameter. Parameter types are
// mapped as a caller sees them (Checker.TypeOfParameter): an optional
// parameter or one with a default value has its type with undefined added
// (Rep.WithUndefined), so (a: number, b?: number) => void and
// (a: number, b = 1) => void are both func(float64, rt.Opt[float64]); a call
// that leaves the argument out passes undefined. A rest parameter
// (...xs: T[]) is a trailing *rt.Array[T'] of a Func that HasRest: callers
// build the array. The rest parameter is part of Rep.Equal but not of the Go
// type, since (xs: number[]) => void and (...xs: number[]) => void are called
// differently. The result is mapped from Checker.ReturnTypeOfSignature, so an
// inferred return type is used where the source states none.
// Mapper.SignatureOf maps the signature of a function declaration the same
// way.
//
// Every other type (unknown outside ValueOf, any, never, bigint, symbol, other object types,
// tuples with optional or rest elements, enums, intersections, type parameters, other unions (a primitive
// with an object type, an array or a function among them), recursive
// types other than data shapes and tuples, and void, undefined or null outside the places above) is not supported
// yet: the Mapper returns an *Unsupported error naming the TypeScript type as
// tsc writes it, and Mapper.At or Unsupported.Diagnostic turn it into a
// WSL2001 diagnostic at the use site. The Mapper never panics on a type it
// does not know.
//
// The entry points differ in what they accept besides the types above:
//
//	Of        storage: variables, parameters, elements, results
//	Result    a return type: also void, as Void (no result)
//	ValueOf   an expression's type: also undefined, null and null | undefined,
//	          as Undefined, Null and NullOrUndefined, and unknown as Unknown
//
// Void, Undefined, Null and NullOrUndefined have no Go type. Unknown is Go
// any: unknown is supported only as the type of a catch binding (WSL-T-0016),
// which the lowering declares itself, so Of does not map it; ValueOf does,
// for a reference to the binding where it is not narrowed. Narrowed with
// instanceof to an error type, the binding converts with AssertError.
//
// # Data shapes
//
// A data shape is an object type whose symbol is an interface, a type
// literal or an object literal that the program declares (not the library),
// with at least one property ('{}' also admits primitives), only properties
// (no methods, accessors, call, construct or index signatures). It maps to a Shape, the Go struct S used as *S (KindStruct),
// one per structure (WSL-I-0005 decision A): two shapes with the same
// property names, the same optionality and the same representations are
// the same Shape, whatever their names, and Reps of it are Equal. The key
// of a structure (shapeKey) lists the properties sorted by name, so the
// order of the properties does not matter; the struct's fields are in the
// order of the first type mapped to it. An optional property p?: T (whose
// type the checker gives without the "missing" undefined that
// exactOptionalPropertyTypes adds) is a field of T's representation with
// undefined added (Rep.WithUndefined): rt.Opt[T'], rt.Nullish[T'] or a
// reference that may be nil, where the absent value is the missing property.
// p?: T | undefined, which could be missing or present holding undefined,
// is not supported yet. The type of an object rest element
// ({ a, ...rest } = o), which tsc gives the rest variable as its symbol,
// is a data shape too.
//
// A data shape may refer to itself, directly or through arrays, optional
// properties and other shapes (interface L { next: L | null }): while a
// shape is mapped, a reference to its own type gives the shape being built
// (Mapper.recursive). Such a shape is Recursive: it is a struct of its own,
// keyed by its type rather than by its structure, so two recursive
// declarations of the same structure are two structs (an exception to
// decision A, which would need a comparison of the cyclic structures), and
// rule 5 rejects assigning one to the other. A shape that merely holds a
// recursive one is shared by structure as usual.
//
// A struct's Go field names never collide with the methods and the order
// field that printing and Object.keys add (ObjectMethod, PropMethod,
// OrderMethod, HasMethod, OrderField), which the field names avoid. A shape whose objects carry
// their own property order (Shape.SetOrdered, decided by the lowering) has
// the field jsOrder rt.Order.
//
// A shape is named after its first named declaration: the lowering calls
// Mapper.DeclareShape for every interface and type alias in source order
// before it maps anything else; a shape no declaration names gets a name
// from its properties (Obj_x_y). Mapper.NameShapes gives every shape its Go
// name through a namer (the lowering's package scope), and Mapper.Shapes
// lists them for their declarations (Shape.GoDecl); Shape.Used says which the
// generated code refers to.
//
// # Tuples
//
// A tuple type of a fixed number of elements, at least one, maps to a Shape
// too (tuple.go), the Go struct S used as *S, with the fields V0, V1, … for
// its elements. Its kind is KindTuple, not KindStruct, and Rep.Tuple, not
// Rep.Shape, gives the struct, so that no code for data shapes takes a tuple
// for one. There is one struct per structure: labels and readonly are not
// part of it, the element types' literal types and the members of their
// mixed unions are, as for a data shape and for the same reason (["a",
// number] seen as [string, number] could be given another string). The
// struct is named after the first alias of the structure
// (Mapper.DeclareShape) or after its elements (Tuple_string_number). A tuple
// type may refer to itself (type L = [number, L | null]), with a struct of
// its own, as a recursive data shape has. Mapper.TupleOf makes the
// representation of a tuple from its elements'. An empty tuple is not
// supported: Go may give two variables of size zero the same address, so
// it would have no identity.
//
// # Maps and sets
//
// Map<K, V> and Set<T> of the standard library, and their readonly types,
// are recognised by the declarations of their symbol (collection.go,
// CollectionName) and map to *rt.Map[K', V'] and *rt.Set[T']. The runtime
// compares keys with Go's ==, so K and T may not be a function type, nor, so
// far, include undefined or null. Rep.Equal is strict for them: two maps
// have one representation only if their keys and values do, and the literal
// types, the members of mixed unions and the absent values in these are
// part of it, although the Go type may be the same. A map is mutable
// through every type it is seen through, readonly types included (the
// object behind them is shared), so a Map<"a", number> seen as a
// Map<string, number> could be given a key "b" that code using the first
// type rules out. The elements of arrays inside K or V are
// part of it too. Mapper.EntryOf is the tuple of a map's entries,
// and Rep.NullMask what printing needs to know of the absent values inside
// any representation.
//
// # Dictionaries
//
// An object type whose only member is an index signature with string keys
// maps to *rt.Dict[V'] (dict.go), whether it is written as an interface, a
// type literal or Record<string, V>, readonly or not. Index signatures with
// other keys, or beside properties or methods, and a Record with literal
// keys have no representation. As for maps, Rep.Equal is strict: V', its
// literal types and its absent values are part of the representation, so
// that a dictionary is never seen through a type that admits other values.
//
// A type may refer to itself through a data shape, a class or an interface,
// also from inside an array, a map or a dictionary, whichever of them is
// mapped first (Mapper.named); interface S { [k: string]: S } alone has no
// Go type.
//
// # Classes
//
// The instance type of a class that the program declares (not generic, not
// the class itself as a value, typeof C) maps to a Class, the Go struct C
// used as *C (KindClass): one per class, nominal, since instanceof tells
// two classes with the same members apart. The polymorphic this type of
// its instance members maps to the class. A Class is built from
// tsc.Checker.ClassMembers: its instance fields, in the order JavaScript
// defines them (parameter properties first, then the property
// declarations, which is the order Node.js prints them in), with a
// private name (#x) Hidden; its methods (a Func), its accessors (a getter
// and a setter of one name merged, both of one type) and its static fields
// and methods. Go names: the fields and methods take their own names in a
// scope per class that avoids the methods printing adds, SelfField and
// SelfMethod (for the virtual dispatch of WSL-T-0035); private names and accessors
// (get_x, set_x) get fresh ones; the class, its constructor (NewC) and its
// static members (C_x) are named by NameShapes, classes before shapes. A
// class's field may refer to the class (class Node { next: Node | null }):
// the class is registered before its members are mapped (Mapper.classTypes).
//
// A class that extends another (WSL-T-0035) maps its base first and records
// it (Class.Base): its struct embeds the base's, its fields are the base's
// followed by those it adds, and its members' Go names come from a scope
// nested in the base's, so that an override gets the Go names of the
// member it overrides and every other member a name no base member has
// (the embedded base's type name included). An override must be of the
// same kind (field, method, accessor with the same getter and setter) and
// have the same representation, and a redeclared field needs an
// initializer; otherwise the class has no representation. Class.Member
// finds a member through the chain of bases (a private name only in the
// class itself). A class whose base is still being mapped (the base refers
// to it) is laid out when the base is. The type of super in a subclass's
// members, the base instantiated with the this type, maps to the base. A
// value of a class's type is *C whatever the object's own class: for an
// object of a subclass, it points at the C embedded in the subclass's
// struct (see the Upcast and Downcast conversions).
//
// A class that extends the library's Error, TypeError or RangeError
// (WSL-T-0036) has no base Class but an ErrorBase; the root of its
// hierarchy embeds rt.Error (the member name Error is reserved for it), and
// its objects are errors: they flow into a slot of type Error as the
// rt.Error inside them (ErrorUpcast, &x.Error), and back where the checker
// has narrowed an error to the class (ErrorDowncast, asC(x.Self())) or a
// catch binding (AssertClass, asC(x)). A union of library error types and
// such classes, at least one of the former, is *rt.Error.
//
// # Behavioural interfaces
//
// An object type of the program with a method signature (IsBehavioural:
// an interface, a type alias of an object type, an object type literal, or
// the type of an object literal with a method) maps to an Iface, a Go
// interface I (KindIface), one per declaring symbol, registered before its
// members are mapped so that they may refer to it. Each method signature
// is a Go method with its Func; each data property (one holding a function
// included) a getter get_x() T and, unless readonly, a setter set_x(v T),
// with T the representation of the property's type, undefined added for
// an optional property. The Go names come from a scope that reserves the
// names generated code uses (JSObject, self, Error, …) as a class's does,
// the methods first, so that a class's member of the same name normally
// has the same Go name. Generic interfaces, optional methods, overloads,
// accessors, and call, construct or index signatures are not supported
// yet. Iface.Implements says whether a value of one interface is one of
// another in Go (an implicit conversion, Convert's None); a value narrowed
// to a class converts with IfaceToClass. Whether a class's objects can be
// values of an interface is the lowering's decision, which adds the
// methods it needs (see package lower).
//
// # Unions of object types
//
// A union whose members (null and undefined aside) are all data shapes and
// classes maps to a Union, a Go interface (KindUnion, a reference), one per
// set of distinct member representations (objectUnion); a union whose
// members all map to one struct is that struct. Its values hold the object,
// for a class the most-derived one. A property's literal type
// (Field.Literal: "circle", 1, true, "a" | "b") is part of a data shape's
// structure, so the members of a discriminated union are different structs
// and a value of a wider type ({ kind: string }) cannot alias an object of
// a narrower one. A discriminated union whose members disagree on the
// representation of a discriminant, or that has two members no
// discriminant tells apart, has no representation (discriminants).
// Union.Covers and Includes say which objects and unions are values of a
// union (a class counts as covered by a member base class); UnionMember
// says how a property or method that every member has is reached through
// it. A union of error types and subclasses of Error, without other
// classes, is *rt.Error.
//
// # Mixed unions of primitives
//
// A union of at least two of number, string and boolean (their literal
// types included), with or without null and undefined, maps to Mixed (Go
// any, KindMixed; mixedMembers): the any holds a float64, a string or a
// bool, nil for undefined and rt.Null for null, so it holds its absent
// values itself (never in an rt.Opt or rt.Nullish) and WithUndefined adds
// undefined to its members. Every mixed union has this one Go type and
// encoding, which describes the value by itself: Rep.Equal ignores the
// members (MixedMembers, shown by Describe), and values move between mixed
// unions unchanged. The members are part of a data shape's structure, as
// literal types are, so { v: string | number } and { v: string | boolean }
// are different structs. Values convert in with ToMixed (any(x), an integer
// constant typed float64 first), Nil, NullToMixed, OptToMixed,
// NullOptToMixed and NullishToMixed, and out by Rule 0 with Unbox
// (rt.Unbox[T](x)), UnboxOpt and UnboxNullish. A union of a primitive with
// an object type, an array or a function has no representation.
//
// # Rule 0
//
// A variable is represented by its declared type, and each reference by its
// narrowed type (WSL-A-0003, Rule 0). Convert(from, to) says which
// Conversion turns a Go value of representation from into representation to:
// None, UnwrapOpt (rt.Opt[T] or rt.Nullish[T] to T, after narrowing away the
// absent values), WrapSome (T into an rt.Opt[T] slot), NoneOf and Nil (the
// value undefined or null into an rt.Opt or reference slot), and the
// conversions into and out of rt.Nullish: WrapNullish, NullishNull,
// NullishUndefined, OptOrNull, OptOrUndefined, RefOrNull, RefOrUndefined,
// NullishOpt and NullishRef, AssertError (a catch binding, Go any, to
// *rt.Error where instanceof has narrowed it), and between the classes of
// one hierarchy Upcast (an object of a subclass to its base, &x.B),
// Downcast (where the checker has narrowed a base's object to a subclass,
// asD(x.self), see Class.SetCastName) and their variants for values that
// may be nil, and for unions ToUnion (U(x), x.self.(U) for a class of a
// hierarchy, nil-safe variants) and FromUnion (rt.Narrow[T](x), asC(x)),
// and for mixed unions of primitives the conversions in and out above.
// A read whose narrowing a call may have undone is not converted so (see
// "Stale narrowings" in internal/lower). Mapper.Conversion does the same for
// two checker types, and Conversion.Apply builds the Go expression.
//
// This package depends on the TypeScript compiler only through the
// internal/tsc wrappers (see the dependency boundary in package tsc).
package typemap
