// Package subset validates a TypeScript program against the language subset
// weasel-ts supports, following the vision's principle "reject rather than
// guess" (WSL-V-0001).
//
// Validate walks every node of the user's source files, in source order, and
// reports every violation, sorted by position, not just the first. The
// pipeline (internal/driver) runs it only on a program that tsc reported no
// errors for, and stops before lowering if it reports any.
//
// # Deny rules
//
// Some constructs never belong in the subset, whatever the lowering
// supports. Each deny rule has its own code and suggests a rewrite:
//
//	WSL2004  the type any, written or inferred (as from JSON.parse)
//	WSL2005  eval
//	WSL2006  new Function(...), Function(...)
//	WSL2007  'as T' and '<T>x' type assertions, other than 'as const'
//	WSL2008  non-null assertions x!
//	WSL2009  '==' and '!=', except between operands of the same primitive type
//	         and with the literal null (x == null tests for null and undefined)
//
// The deny rules are applied to a node before the allow-list, so that a
// denied construct gets its specific diagnostic rather than "not supported
// yet".
//
// # The allow-list
//
// Every other node must be on the allow-list (allowList, one table keyed by
// node kind): the language slice of WSL-I-0001, and the constructs that the
// tasks of WSL-I-0004 have added (so far ?:, ??, ??=, do…while, labels and
// the bitwise operators, WSL-T-0018; truthiness, and '&&' and '||' that
// return an operand, WSL-T-0019; switch, WSL-T-0020; null, the types
// T | null and T | null | undefined, and printing arrays, WSL-T-0021;
// optional, default and rest parameters and spread, WSL-T-0022; the common
// array methods, WSL-T-0023; the string methods of class 1, WSL-T-0024;
// conversions between numbers and strings and the exact Math functions,
// WSL-T-0025; and of WSL-I-0003, throw and new of Error, TypeError and
// RangeError, WSL-T-0015, and try, catch, finally and instanceof,
// WSL-T-0016, with return, break and continue out of try and catch
// blocks, WSL-T-0017; and of WSL-I-0005, data shapes, object literals and
// property access, WSL-T-0031, printing objects, WSL-T-0032,
// destructuring, object spread and optional chaining, WSL-T-0033,
// classes, WSL-T-0034, single inheritance, WSL-T-0035, subclasses of
// Error, WSL-T-0036, and behavioural interfaces, WSL-T-0037).
// Adding an
// entry requires lowering support and a conformance test; each entry names
// the conformance cases that cover it. A node whose kind is not listed is
// reported as not supported yet (WSL2002, or WSL2001 for a type written in an
// annotation). An entry may have a check, which looks beyond the kind:
//
//   - errors (errors.go, WSL-T-0015): the standard library's Error,
//     TypeError and RangeError, recognised by their symbol's declarations
//     in the lib files (typemap.ErrorName), not by name, may be used as
//     types and in 'new' with no argument or a message (a string, or
//     undefined or a string that may be undefined: no message); any other
//     'new' is not supported yet (WSL2002), nor are calling Error without
//     'new', the options argument and spread arguments (WSL2003). Only an
//     error, or an object of a subclass of Error, can be thrown (WSL2002 for
//     a string, a number or an error that may be undefined). message and name may be read, not written; stack
//     and every other member are rejected (WSL2003). console.log and
//     console.error of a value that holds an error are rejected (WSL2003),
//     since Node.js prints its stack trace; an error may be a template
//     literal placeholder or an operand of string concatenation
//     (Error.prototype.toString). The type never is allowed as the result
//     type of a function declaration, an arrow function or a function type
//     (neverType), a function that never returns; anywhere else it is
//     WSL2001;
//   - try statements (try.go, WSL-T-0016): try with catch, finally or both.
//     The catch binding, if any, is a plain name, left without a type or
//     annotated unknown (any is denied); unknown anywhere else is WSL2001.
//     Unnarrowed, the binding may only be the left operand of instanceof,
//     the operand of typeof (WSL-T-0039) or the operand of throw
//     (rethrowing it), and it may not be assigned
//     (catchBindingReference, WSL2002); narrowed by instanceof to an error,
//     it is used as any error. instanceof takes Error, TypeError or
//     RangeError on the right, and a catch binding or an error (which may
//     be null or undefined) on the left. A return, break or continue may
//     leave a try or catch block (WSL-T-0017); one that leaves a finally
//     block is not supported (it would discard the pending exception or
//     return value: ESLint's no-unsafe-finally), WSL2002 (leavesFinally);
//     one whose target is inside the finally block stays allowed;
//   - data shapes (objects.go, WSL-T-0031): interfaces and type aliases
//     without type parameters, an interface without an extends clause and
//     with property signatures only (method, index, call and construct
//     signatures are not supported yet), object type literals, and object
//     literals with plain (x: e) and shorthand ({ x }) properties, all with
//     identifier names (string, numeric and computed names, methods,
//     getters and setters are not supported yet, WSL2002); readonly
//     on property signatures. Whether a type is a data shape is the type
//     mapping's decision: it must have at least one property ('{}' admits
//     primitives), may refer to itself (WSL-T-0032), and an optional property must not
//     include undefined in its type (p?: T | undefined), WSL2001, which is
//     reported at the property signature, or at the interface, alias or
//     type literal. A property named __proto__ is not supported (WSL2002):
//     in a literal it sets the prototype. A shorthand property must read a variable, parameter or
//     function of the program. A property of a data shape may be read and
//     written (tsc rejects writes to readonly ones), and a property of a
//     function type called. An object literal's type is checked unless a
//     declaration or a contextual data shape decides it. Comparing objects
//     of two different shapes is rejected (WSL2002): one object is only
//     ever one shape. Assigning one shape to a shape with different
//     properties (WSL-A-0003 rule 5) is reported by the lowering (WSL2002),
//     which sees every place a value flows into a slot;
//   - destructuring, object spread and optional chaining (patterns.go,
//     WSL-T-0033): object and array patterns in let and const
//     declarations, parameters (with defaults), for…of variables and
//     assignments, with renaming, defaults, nesting, holes and rest
//     elements; an object pattern destructures a data shape and an array
//     pattern an array, a tuple, or an array literal destructured directly
//     (a string or anything else is WSL2002); keys must be
//     identifiers (computed and quoted keys are WSL2002); a rest element
//     must be a name; an object rest element in an assignment only in a
//     pattern assigned directly; patterns are not supported for the
//     variables of a for loop, catch bindings or rest parameters; an array
//     literal destructured directly may not be used as a value (its value is
//     a tuple). Object spread spreads a data shape that may be null or
//     undefined. An optional chain ('?.' on properties, elements and calls)
//     is checked as its accesses and calls, on the receiver's type without
//     null and undefined; unless it is discarded, its value's type must
//     have a representation, and include undefined where a '?.' receiver is
//     a variable or property that the checker has narrowed (it is tested
//     all the same, as the narrowing may not hold);
//   - tuples (tuples.go, WSL-T-0045): tuple types of a fixed number of
//     elements, labelled or readonly or not, at least one; optional and
//     rest elements, a rest parameter of a tuple type, and a union of
//     tuple types of different structures or of a tuple type with another
//     type are WSL2001. An element is read and written with a number
//     literal as the index (anything else is WSL2001) or by destructuring;
//     of the array properties only length is supported, read (WSL2003);
//     for…of over a tuple and spreading one are WSL2002. Assigning a tuple
//     to an array type, or to a tuple type of another structure (WSL-A-0003
//     rule 5), is reported by the lowering (WSL2002);
//   - an array where one with elements of a wider type is expected
//     (WSL-T-0044, rule 5), as a ("a" | "b")[] where a string[] is, unless
//     that is readonly or the array is new, is reported by the lowering
//     (WSL2002);
//   - maps and sets (collections.go, WSL-T-0046): Map, Set, ReadonlyMap and
//     ReadonlySet of the standard library; keys that are functions or may be
//     undefined or null are WSL2001. new Map and new Set take nothing, null,
//     undefined or an iterable (of tuples of two elements for a map); a new
//     Map() needs type arguments or a context that gives its type. The
//     methods get, set, add, has, delete, clear and forEach (without
//     thisArg), size, and the ES2025 methods of sets, whose argument must be
//     a set with values of the same representation; methods only called,
//     not as values. Extending Map or Set and instanceof with them are not
//     supported yet. A condition on a map or set that
//     cannot be absent is WSL2002. Assigning one to a map or set type with
//     different keys or values is reported by the lowering (WSL2002);
//   - dictionaries (dicts.go, WSL-T-0048): Record<string, V>, and
//     interfaces and object types with a string index signature alone; other
//     key types, properties beside it and a Record with literal keys are
//     WSL2001. Reads and writes by name or by a string or number key, in,
//     delete and for…in with a new let or const variable, all on
//     dictionaries only (WSL-I-0006 decision E); object literals with
//     quoted, numeric and computed keys, methods, and spread of
//     dictionaries. Constant keys that name a member of Object.prototype are
//     WSL2002, except in 'in'. Spreading a data shape into a dictionary or
//     the reverse, destructuring one, 'delete' of an optional chain and a
//     condition on a dictionary that cannot be absent are WSL2002. Assigning
//     a dictionary to another kind of object, or to a dictionary with other
//     values, is reported by the lowering (WSL2002);
//   - iterables (iterate.go, WSL-T-0047): arrays, strings, maps, sets and
//     the calls keys(), values() and entries() of arrays, maps and sets are
//     operands of for…of, spread, Array.from, new Map, new Set and
//     Object.fromEntries. An iterator is not a value (WSL-I-0006 decision C): such a call anywhere
//     else, also inside a conditional or an optional chain that is an
//     operand, the type of an iterator or iterable written out,
//     x[Symbol.iterator] and an array pattern over a map or a set are
//     WSL2001, suggesting Array.from. Array.from takes an iterable and
//     optionally a callback (value, index), or an object literal whose only
//     property is length and a callback that does not use its first
//     parameter, which is undefined whatever its type says; thisArg, tuples,
//     other array-likes and a length without a callback are WSL2003;
//   - the functions of Object (objectfuncs.go, WSL-T-0049, WSL-I-0006
//     decision F), only called: keys, values and entries of dictionaries,
//     keys of data shapes and of unions of them, and fromEntries of an
//     operand whose values are pairs with string or number keys. Values and
//     entries of data shapes, any of the three on another value (a class
//     instance, a behavioural interface, an array, a map, a primitive, …)
//     and the other functions of Object are WSL2003, with a suggestion; a
//     fromEntries that tsc gives the type any is WSL2004, and an assertion
//     on the result of Object.keys WSL2007;
//   - classes (classes.go, WSL-T-0034): class declarations at the top
//     level of the file (not in a function or block, WSL2002), named, not
//     generic, extending at most a class the program declares or Error,
//     TypeError or RangeError, named by an identifier (not another class
//     of the library; implements clauses are tsc's alone), not
//     merged with an interface or namespace, and only where the program's
//     class fields have JavaScript's semantics (useDefineForClassFields,
//     target ES2022 or later). Members: fields (with or without an
//     initializer and a type, optional, not x!: T), parameter properties,
//     one constructor (no overloads, no returned value), methods (no
//     overloads, optional methods, async or generators), getters and
//     setters (not static, not with a private name), static fields (one
//     without an initializer only of a type whose Go zero is undefined, as
//     tsc does not require it to be assigned) and static methods; the
//     modifiers public, private, protected, readonly, static and override,
//     and abstract on classes and methods (not on fields or accessors);
//     private names (#x) on fields and methods. Static blocks, decorators,
//     accessor fields, class expressions and '#x in o' are rejected, and so are members named toString, valueOf, toJSON or
//     __proto__, which change how JavaScript converts or prints the object.
//     A class is a value only in 'new C(…)', 'x instanceof C' and 'C.m'
//     (classReference); a method is only called, never read or assigned
//     (WSL-I-0005 decision D, with the suggestion '(x) => o.m(x)'); a member
//     the class does not declare (C.name, o.toString) and a setter without a
//     getter read are rejected. 'this' (thisKeyword) is allowed in the
//     constructor, instance methods, accessors and instance field
//     initializers and the arrow functions inside them, and the type 'this'
//     in instance members (in a hierarchy only as the result type of a
//     method or getter); elsewhere, and in static members, it is
//     rejected. Where the new object may not have all its fields yet (a
//     field initializer, and the constructor until every field without an
//     initializer whose Go zero is not undefined has been assigned by a
//     statement this.x = e of the body itself, constructorSafety), 'this'
//     may only be the object of a field read or write, outside arrow
//     functions other than one a field holds (unsafeThis): JavaScript would
//     see undefined where Go has a zero value. In a static field's
//     initializer, a use of the class other than reading a static field
//     (a static method, new) is rejected while a static field follows
//     (staticInitializerUse). 'instanceof C' takes an object of C, of a
//     base class or of a subclass of C, that may be null or undefined, or a
//     catch binding; anything else is never an instance (WSL2002).
//     Comparing objects of two classes neither of which extends the other,
//     or of a class and a data shape, is rejected; assigning one to the
//     other is reported by the lowering. Printing an object of a class
//     follows the rules for data shapes, private fields aside, and covers
//     the fields of every subclass;
//   - inheritance (hierarchy.go, WSL-T-0035): super(…) only as a statement
//     of its own in a constructor's body, with no return before it
//     (superCall); super.m(…) and super.x (read, assigned, compound) only
//     for a base's method or accessor, in instance members and the arrow
//     functions inside them, not in field initializers (superKeyword).
//     Writing a static field through a subclass that inherits it is
//     rejected (JavaScript would give the subclass a field of its own).
//     WSL-I-0005 decision E (constructionProblem): in the constructor of a
//     class that has subclasses, 'this' may only read or assign a field
//     that does not hold a function, or call a method or use an accessor
//     that no subclass overrides and whose body, recursively, does the
//     same; passing, printing or storing 'this' is rejected, as JavaScript
//     would run that code before the subclass's fields exist. That a member
//     may override another (same kind, same Go representation, a
//     redeclared field with an initializer) is the type mapping's decision,
//     reported at the class (WSL2001);
//   - subclasses of Error (errorclasses.go, WSL-T-0036): a class that
//     extends Error, TypeError or RangeError, directly or through classes
//     of the program, is a class like any other whose objects are errors:
//     they may be thrown, narrowed with instanceof of the subclasses and of
//     Error, TypeError and RangeError (also an error, or an error that may
//     be null or undefined, with a subclass on the right), and used where
//     an error is expected. message and name are read as an error's; the
//     name may be assigned only by a statement this.name = … of a
//     constructor of the class, outside arrow functions (isNameAssignment,
//     WSL2003 elsewhere), and the early-this rule counts this.name and
//     this.message as field accesses. Declaring an instance member named
//     name, message, stack or cause is rejected (errorClassMembers,
//     WSL2002). Where new C(…) or super(…) reaches Error's own constructor
//     through implicit constructors (errorConstructorOf), the arguments are
//     those of new Error(…) (errorArguments). Printing an object of such a
//     class, alone or inside an array or object, is rejected as for errors
//     (WSL2003);
//   - behavioural interfaces (ifaces.go, WSL-T-0037): interfaces and object
//     types may declare method signatures (methodSignature: a plain name,
//     not optional, not generic, not toString, valueOf or toJSON), and an
//     interface may extend the program's interfaces and type aliases
//     (heritage; not a class, a library type or a generic one). Object
//     literals may have methods (literalMethod), checked as functions,
//     without 'this' (thisKeyword) or 'super'; a literal whose type is a
//     behavioural interface may not spread. On a value of such an
//     interface, a method is only called (decision D: neither read nor
//     assigned), a data property is read and assigned, but not as the
//     target of a destructuring assignment (ifaceMember), and 'x
//     instanceof C' is allowed where C's objects are values of the
//     interface (else TypeScript narrows to an intersection). Printing such
//     a value is allowed where every object it may hold can be printed
//     (ifacePrintable): every class, and every object literal, whose type
//     TypeScript lets be assigned to the interface; a literal's method
//     prints as [Function: m] where its name is known
//     (tsc.Checker.StaticFunctionName), and so does a property holding a
//     function that the program never assigns through an interface the
//     literal could flow into (assignedThrough). Whether a class's object
//     can be a value of the interface, and assignments between interfaces
//     and data shapes, are the lowering's to report;
//   - names must refer to the program's own declarations, or to undefined,
//     console, NaN and Infinity, the functions String, Number, parseInt,
//     parseFloat, isNaN and isFinite as callees, or Math and Number as the
//     receivers of members (globalIdentifier, WSL-T-0025; WSL2003 for other
//     library globals, such as encodeURIComponent, and for these as values);
//   - members are checked with the checker: only .length of arrays, the
//     array methods of arrayMethods (at, concat, every, fill, filter, find,
//     findIndex, findLast, findLastIndex, forEach, includes, indexOf, join,
//     lastIndexOf, map, pop, push, reduce, reverse, shift, slice, some,
//     sort, splice, unshift), the string methods of stringMethods
//     (endsWith, includes, repeat, replace, replaceAll, split, startsWith,
//     trim, trimEnd, trimStart, toString), toString and toFixed on numbers
//     and toString on booleans (primitiveMember), the functions of Math
//     whose results are exactly V8's (mathFunctions: abs, ceil, floor,
//     hypot, max, min, pow, random, round, sign, sqrt, trunc) and its
//     constants, the functions of Number (isFinite, isInteger, isNaN,
//     isSafeInteger, parseFloat, parseInt) and its constants, and
//     console.log and console.error, all functions as callees (WSL2003,
//     naming the member, for anything else; the Math functions that V8
//     computes with its port of fdlibm, cbrt included, with a message
//     saying that they need an exact port of it);
//   - calls of the library functions for numbers (numberLibraryCall,
//     WSL2003, WSL-T-0025): String(x) and Number(x) of a number, a string or
//     a boolean; Number.isInteger, isFinite, isNaN and isSafeInteger of a
//     number; toString without a radix; spread arguments only for Math.min,
//     max and hypot;
//   - array method calls (arrayCall, WSL2003): no thisArg (reduce without
//     an initial value throws JavaScript's TypeError on an empty array); spread arguments only for the items of
//     push, unshift and splice; no indexOf, lastIndexOf or includes on
//     functions, which cannot be compared, and no join or comparator-less
//     sort on elements that hold functions (their string form is their
//     source text); a predicate must return a testable type (see
//     truthiness below); concat takes arrays of the receiver's
//     representation or single elements, and on an array of arrays only
//     arrays (JavaScript spreads every array argument); and the call's
//     result must have a Go representation (map to void has none);
//   - string method calls (stringCall, WSL2003, WSL-T-0024): the methods
//     whose results are the same in UTF-8 and UTF-16 (WSL-A-0004, class 1),
//     without what counts UTF-16 code units: no position argument to
//     includes, startsWith and endsWith, no split with the empty string
//     literal as separator, nor replaceAll with it as pattern (an empty
//     string only known at run time is handled there, trapping where the
//     result would split a surrogate pair); not supported yet: split with
//     a limit, replacement functions, spread arguments;
//   - arrays can be indexed, by numbers. A string's .length, indexing and
//     the methods that count positions (encodingMembers: at, charAt,
//     charCodeAt, codePointAt, indexOf, lastIndexOf, padEnd, padStart,
//     search, slice, substr, substring) are not available (WSL2003): they
//     depend on the encoding, and weasel-ts strings are UTF-8 (WSL-A-0004);
//   - the value of a string literal or of a template literal's text must not
//     hold a lone surrogate, which UTF-8 cannot represent (WSL2002,
//     WSL-A-0004); a surrogate pair written as two escapes is one code point;
//   - truthiness (WSL-T-0019): conditions (of if, the loops and '?:'), the
//     operand of '!' and the left operand of '&&' and '||' are tested with
//     JavaScript's truthiness, which is supported for numbers, strings,
//     booleans, their literal types, null and undefined, and these or an
//     array, function, error or object that may be null or undefined. An
//     array, function, error or object that cannot be either is always
//     truthy, and testing it is rejected as a mistake.
//     A '&&' or '||' whose value is only tested (a condition, the operand of
//     '!') may join any testable operands; one used as a value must have a
//     type with a Go representation (n && s, of type 'string | 0', has
//     none), and its left operand must be part of that type: where the
//     checker has narrowed it to a type that never decides the result (b ||
//     n with b narrowed to false), weasel-ts rejects the expression rather
//     than rely on the narrowing;
//   - operand types: arithmetic and the bitwise and shift operators take
//     numbers; comparison ('<', '<=', '>', '>=') two numbers or two strings;
//     '+' adds numbers or concatenates a string with a primitive or a mixed
//     union of primitives (null and undefined included), as a template
//     literal placeholder does; console.log prints primitives, mixed
//     unions of them, null, undefined, and
//     arrays and objects (data shapes and objects of classes) of these, nested in any way and
//     possibly null or undefined, but not an object that holds a function
//     or an error (WSL2003, isPrintable); '===' and '!==' compare values whose
//     types agree apart from null and undefined (tsc also allows a
//     'number | null' with a 'string | null', equal only as null, which is
//     rejected), a mixed union of primitives with any value whose type
//     overlaps it, and functions only with null or undefined;
//   - the type of a conditional expression, and of '??', must have a Go
//     representation (or be void, for a conditional statement), unless the
//     conditional's contextual type has one, in which it is lowered;
//   - the left operand of '??' must have a type that includes null or
//     undefined (for '??=', the variable's declared type), else its right
//     operand could never run: tsc reports that only for some operands, so
//     weasel-ts checks it. '??=' assigns variables only;
//   - labels go on loops, blocks and switch statements (or on another
//     label) only;
//   - parameters have plain names; they may be optional (x?: T), have a
//     default value (an expression, validated as any other) or be a rest
//     parameter (...xs: T[]);
//   - a spread element ...xs spreads an iterable (see iterables above), in an
//     array literal, in the arguments of console.log and console.error, or
//     in arguments that the checker matches to a rest parameter: tsc accepts f(...xs) where f's parameters are all
//     optional, which weasel-ts rejects (WSL2002). An array literal spread
//     into a call (f(...[1, 2])) has a tuple type, which cannot be spread;
//   - a switch's value must be a number, a string or a boolean (or a
//     literal type or union of literals of one), or a mixed union of these,
//     and each case must have the same representation (for a mixed union,
//     one that converts to it), so that Go's == is JavaScript's ===: tsc
//     allows, say, a case of type 'number | undefined' in a switch on a
//     number. A function declaration directly in a case clause is rejected:
//     JavaScript creates it when the switch starts;
//   - the type of every variable, parameter and function result must have a
//     Go representation (internal/typemap); if not, WSL2001 at the
//     declaration, or WSL2004 if the type is or contains any. The type never
//     is allowed as a function's result type, as a parameter's type
//     (assertNever) and as the type of a variable with an initializer
//     (const _exhaustive: never = s), and a value of type never as a string
//     operand (unions.go);
//   - unions of object types (unions.go, WSL-T-0038): typemap decides which
//     have a representation (a discriminated union whose discriminants have
//     different types in two members, or the same value, is WSL2001). On a
//     value of a union, a property that every member has is read, not
//     assigned, and must have a representation as a value of the union; a
//     method that every member class has is only called. '"p" in x' takes
//     a string literal and an object of a data shape or a union of them, of
//     which some member declares p (else TypeScript narrows to an
//     intersection); instanceof on a union takes a class related to a member
//     class;
//   - mixed unions of primitives (typemap, WSL-T-0039) are testable for
//     truthiness, convert with String(x) and Number(x), and are compared,
//     printed and switched on as above; a union of a primitive with an
//     object, an array or a function has no representation (WSL2001);
//   - typeof x (typeof.go) takes a value of any type that has a
//     representation, or a catch binding of type unknown (which
//     catchBindingReference allows there); typeof in a type position stays
//     rejected (WSL2001).
//
// # Cascades
//
// One problem is reported once, where it is, and not again at each place it
// affects:
//
//   - A node rejected as a whole (an unsupported kind, or a check that rejects
//     the construct, such as a 'var' declaration, a destructuring parameter
//     or Math.sin) is reported once, and its subtree is skipped: a class
//     expression is one diagnostic, whatever its body holds. Fix it and validate again.
//   - A denied node is reported, and the operands it wraps (the x of x!, the
//     arguments of eval) are still validated, since they can hold violations
//     of their own; the asserted type of 'x as T' is not.
//   - An operand-type restriction (an array condition, '-' on a string) is
//     reported at the operator or condition, and its operands are still
//     validated.
//   - A type that comes from something already reported is not reported
//     again: a variable's inferred type when its initializer was rejected, a
//     function's inferred result type when a parameter or its body was
//     rejected, a reference to a type the program declares that has no
//     representation (the declaration is reported), a member of a value whose type has no representation,
//     and operands of type any, or of type unknown (a catch binding, reported
//     where it is used). The exception is any itself: the type of a
//     variable or result that is inferred as any is reported (WSL2004) even
//     when its initializer was reported as not supported yet, because the
//     deny rule has precedence; but not when the initializer was denied
//     itself (as 'x as any' or 'eval(s)'), whose diagnostic names the cause.
//
// This package walks the syntax tree with tsc/internal/ast and reaches types
// and symbols only through internal/tsc (see the dependency boundary there).
package subset
