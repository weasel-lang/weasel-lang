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
// property access, WSL-T-0031, printing objects, WSL-T-0032, and
// destructuring, object spread and optional chaining, WSL-T-0033).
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
//     error can be thrown (WSL2002 for a string, a number or an error that
//     may be undefined). message and name may be read, not written; stack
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
//     Unnarrowed, the binding may only be the left operand of instanceof or
//     the operand of throw (rethrowing it), and it may not be assigned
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
//     pattern an array, or an array literal destructured directly (a tuple
//     otherwise, a string or anything else is WSL2002); keys must be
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
//     '+' adds numbers or concatenates a string with a primitive; console.log prints primitives, null, undefined, and
//     arrays and objects (data shapes) of these, nested in any way and
//     possibly null or undefined, but not an object that holds a function
//     or an error (WSL2003, isPrintable); '===' and '!==' compare values whose
//     types agree apart from null and undefined (tsc also allows a
//     'number | null' with a 'string | null', equal only as null, which is
//     rejected), and functions only with null or undefined;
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
//   - a spread element ...xs spreads an array (not a string or another
//     iterable), in an array literal, in the arguments of console.log and
//     console.error, or in arguments that the checker matches to a rest
//     parameter: tsc accepts f(...xs) where f's parameters are all
//     optional, which weasel-ts rejects (WSL2002). An array literal spread
//     into a call (f(...[1, 2])) has a tuple type, which is not supported
//     yet (WSL2001);
//   - a switch's value must be a number, a string or a boolean (or a
//     literal type or union of literals of one), and each case must have
//     the same representation, so that Go's == is JavaScript's ===: tsc
//     allows, say, a case of type 'number | undefined' in a switch on a
//     number. A function declaration directly in a case clause is rejected:
//     JavaScript creates it when the switch starts;
//   - the type of every variable, parameter and function result must have a
//     Go representation (internal/typemap); if not, WSL2001 at the
//     declaration, or WSL2004 if the type is or contains any.
//
// # Cascades
//
// One problem is reported once, where it is, and not again at each place it
// affects:
//
//   - A node rejected as a whole (an unsupported kind, or a check that rejects
//     the construct, such as a 'var' declaration, a destructuring parameter
//     or Math.sin) is reported once, and its subtree is skipped: a class is one
//     diagnostic, whatever its body holds. Fix it and validate again.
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
