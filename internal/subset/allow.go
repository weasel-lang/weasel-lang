package subset

import "github.com/microsoft/TypeScript/tsc/internal/ast"

// entry is the allow-list entry of one node kind.
type entry struct {
	// conformance names the conformance cases (testdata/conformance/*.wsl.ts,
	// separated by spaces) that cover the construct end to end, natively and
	// on Node.js. Each must exist (TestAllowListNamesConformanceCases).
	conformance string
	// check, if not nil, validates a node of this kind beyond its kind: its
	// shape (no 'var', no label, no '?.'), its operand types, or which
	// library member it uses. It reports any violation itself. It returns
	// true if the validator should go on into the node's children, and
	// false if it rejected the node (its subtree is skipped, see the cascade
	// policy in the package documentation) or walked the children it
	// wanted itself.
	check func(v *validator, n *ast.Node) bool
}

// allowList is THE allow-list: the node kinds that the subset supports: the
// language slice of WSL-I-0001's goals, and what the tasks of WSL-I-0004
// have added since. A node whose
// kind is not here is reported as not supported yet (WSL2002, or WSL2001 for
// a type node). Operator tokens are listed too: a binary operator is a child
// node of its expression, and prefix and postfix operators are looked up
// here by their token kind.
//
// The convention: an entry is added only together with the lowering that
// supports the construct and a conformance case that covers it, natively and
// on Node.js. The entry names that case. Everything else is rejected rather
// than compiled by guesswork (WSL-V-0001).
//
// It is filled in by init, because the checks refer back to the walker,
// which reads the table.
var allowList map[ast.Kind]entry

func init() {
	allowList = map[ast.Kind]entry{
		// The program body: top-level statements, the end of the file, and
		// names (an identifier is checked for what it refers to).
		ast.KindEndOfFile:           {conformance: "toplevel.wsl.ts"},
		ast.KindExpressionStatement: {conformance: "toplevel.wsl.ts"},
		ast.KindIdentifier:          {conformance: "toplevel.wsl.ts functions.wsl.ts number_conversions.wsl.ts", check: (*validator).identifier},

		// Literals.
		ast.KindNumericLiteral:                {conformance: "literals.wsl.ts arith.wsl.ts"},
		ast.KindStringLiteral:                 {conformance: "literals.wsl.ts strings.wsl.ts", check: (*validator).stringValue},
		ast.KindNoSubstitutionTemplateLiteral: {conformance: "template.wsl.ts", check: (*validator).stringValue},
		ast.KindTrueKeyword:                   {conformance: "literals.wsl.ts logic.wsl.ts"},
		ast.KindFalseKeyword:                  {conformance: "literals.wsl.ts logic.wsl.ts"},
		ast.KindNullKeyword:                   {conformance: "null.wsl.ts"},
		ast.KindAsExpression:                  {conformance: "literals.wsl.ts", check: (*validator).asConst}, // 'as const' only; see the deny rules

		// Template literals.
		ast.KindTemplateExpression: {conformance: "template.wsl.ts"},
		ast.KindTemplateHead:       {conformance: "template.wsl.ts", check: (*validator).stringValue},
		ast.KindTemplateSpan:       {conformance: "template.wsl.ts", check: (*validator).templateSpan},
		ast.KindTemplateMiddle:     {conformance: "template.wsl.ts", check: (*validator).stringValue},
		ast.KindTemplateTail:       {conformance: "template.wsl.ts", check: (*validator).stringValue},

		// Expressions.
		ast.KindParenthesizedExpression:  {conformance: "arith.wsl.ts"},
		ast.KindBinaryExpression:         {conformance: "arith.wsl.ts compare.wsl.ts equality.wsl.ts logic.wsl.ts logical_operands.wsl.ts assign.wsl.ts strings.wsl.ts string_compare.wsl.ts", check: (*validator).binary},
		ast.KindPrefixUnaryExpression:    {conformance: "arith.wsl.ts logic.wsl.ts truthiness.wsl.ts assign.wsl.ts", check: (*validator).prefixUnary},
		ast.KindPostfixUnaryExpression:   {conformance: "assign.wsl.ts", check: (*validator).postfixUnary},
		ast.KindCallExpression:           {conformance: "functions.wsl.ts closures.wsl.ts console.wsl.ts console_arrays.wsl.ts arrays.wsl.ts null.wsl.ts parameters.wsl.ts spread.wsl.ts array_callbacks.wsl.ts array_methods.wsl.ts array_sort.wsl.ts string_methods.wsl.ts number_conversions.wsl.ts to_fixed.wsl.ts math.wsl.ts maps.wsl.ts map_order.wsl.ts sets.wsl.ts set_methods.wsl.ts iterate_entries.wsl.ts array_from.wsl.ts array_from_context.wsl.ts object_keys.wsl.ts object_entries.wsl.ts object_from_entries.wsl.ts collections_report.wsl.ts", check: (*validator).call},
		ast.KindPropertyAccessExpression: {conformance: "arrays.wsl.ts console.wsl.ts array_callbacks.wsl.ts array_methods.wsl.ts array_sort.wsl.ts string_methods.wsl.ts number_conversions.wsl.ts to_fixed.wsl.ts math.wsl.ts errors.wsl.ts objects.wsl.ts classes.wsl.ts class_statics.wsl.ts class_private.wsl.ts maps.wsl.ts sets.wsl.ts set_methods.wsl.ts iterate_entries.wsl.ts array_from.wsl.ts object_keys.wsl.ts object_entries.wsl.ts object_from_entries.wsl.ts", check: (*validator).propertyAccess}, // length, the methods of arrayMethods and stringMethods, the members for numbers (numbers.go), message and name of errors, the properties of data shapes, the members of classes, and size and the methods of maps and sets (see collections.go)
		ast.KindElementAccessExpression:  {conformance: "arrays.wsl.ts tuples.wsl.ts dicts.wsl.ts", check: (*validator).elementAccess},
		ast.KindArrayLiteralExpression:   {conformance: "arrays.wsl.ts spread.wsl.ts tuples.wsl.ts tuple_order.wsl.ts", check: (*validator).arrayLiteral},
		ast.KindSpreadElement:            {conformance: "spread.wsl.ts math.wsl.ts iterate_spread.wsl.ts", check: (*validator).spread}, // of arrays, strings, maps, sets and their iterators, into array literals and rest parameters
		ast.KindArrowFunction:            {conformance: "closures.wsl.ts", check: (*validator).function},
		ast.KindEqualsGreaterThanToken:   {conformance: "closures.wsl.ts"},

		// Arithmetic operators, binary and unary.
		ast.KindPlusToken:             {conformance: "arith.wsl.ts strings.wsl.ts"},
		ast.KindMinusToken:            {conformance: "arith.wsl.ts"},
		ast.KindAsteriskToken:         {conformance: "arith.wsl.ts"},
		ast.KindSlashToken:            {conformance: "arith.wsl.ts"},
		ast.KindPercentToken:          {conformance: "arith.wsl.ts"},
		ast.KindAsteriskAsteriskToken: {conformance: "arith.wsl.ts"},
		ast.KindTildeToken:            {conformance: "arith.wsl.ts bitwise.wsl.ts"},
		ast.KindPlusPlusToken:         {conformance: "assign.wsl.ts"},
		ast.KindMinusMinusToken:       {conformance: "assign.wsl.ts"},

		// Bitwise and shift operators, on numbers.
		ast.KindAmpersandToken:                         {conformance: "bitwise.wsl.ts"},
		ast.KindBarToken:                               {conformance: "bitwise.wsl.ts"},
		ast.KindCaretToken:                             {conformance: "bitwise.wsl.ts"},
		ast.KindLessThanLessThanToken:                  {conformance: "bitwise.wsl.ts"},
		ast.KindGreaterThanGreaterThanToken:            {conformance: "bitwise.wsl.ts"},
		ast.KindGreaterThanGreaterThanGreaterThanToken: {conformance: "bitwise.wsl.ts"},

		// Comparison and equality.
		ast.KindLessThanToken:                {conformance: "compare.wsl.ts string_compare.wsl.ts"},
		ast.KindLessThanEqualsToken:          {conformance: "compare.wsl.ts string_compare.wsl.ts"},
		ast.KindGreaterThanToken:             {conformance: "compare.wsl.ts string_compare.wsl.ts"},
		ast.KindGreaterThanEqualsToken:       {conformance: "compare.wsl.ts string_compare.wsl.ts"},
		ast.KindEqualsEqualsEqualsToken:      {conformance: "equality.wsl.ts null.wsl.ts"},
		ast.KindExclamationEqualsEqualsToken: {conformance: "equality.wsl.ts null.wsl.ts"},
		ast.KindEqualsEqualsToken:            {conformance: "equality.wsl.ts null.wsl.ts"}, // same primitive type, or with null (deny rule)
		ast.KindExclamationEqualsToken:       {conformance: "equality.wsl.ts null.wsl.ts"}, // same primitive type, or with null (deny rule)

		// Logical operators, with JavaScript's truthiness: && and || return
		// an operand.
		ast.KindAmpersandAmpersandToken: {conformance: "logic.wsl.ts logical_operands.wsl.ts truthiness.wsl.ts"},
		ast.KindBarBarToken:             {conformance: "logic.wsl.ts logical_operands.wsl.ts truthiness.wsl.ts"},
		ast.KindExclamationToken:        {conformance: "logic.wsl.ts truthiness.wsl.ts"},

		// The conditional operator, with a condition tested for truthiness,
		// and '??' on a value that may be undefined.
		ast.KindNewExpression:         {conformance: "errors.wsl.ts uncaught_toplevel.wsl.ts uncaught_nested.wsl.ts uncaught_closure.wsl.ts uncaught_empty.wsl.ts classes.wsl.ts error_subclass.wsl.ts maps.wsl.ts map_order.wsl.ts sets.wsl.ts collection_copy.wsl.ts", check: (*validator).newExpression}, // of Error, TypeError and RangeError, of the program's classes, and of Map and Set (see newCollection)
		ast.KindConditionalExpression: {conformance: "conditional.wsl.ts truthiness.wsl.ts", check: (*validator).conditional},
		ast.KindQuestionToken:         {conformance: "conditional.wsl.ts"},
		ast.KindColonToken:            {conformance: "conditional.wsl.ts"},
		ast.KindQuestionQuestionToken: {conformance: "nullish.wsl.ts null.wsl.ts"},

		// instanceof, of a catch binding or an error, with Error, TypeError
		// or RangeError, and of a catch binding or a class instance with
		// its class (see instanceOf).
		ast.KindInstanceOfKeyword: {conformance: "instanceof.wsl.ts try_catch.wsl.ts class_types.wsl.ts error_subclass_catch.wsl.ts union_classes.wsl.ts"},

		// "p" in x, on data shapes and unions of them, where some member
		// declares p (see inOperator), and k in d on dictionaries.
		ast.KindInKeyword: {conformance: "union_in.wsl.ts dicts.wsl.ts"},

		// typeof as an expression, of a value of any representation (see
		// typeofExpression). typeof in a type position stays rejected.
		ast.KindTypeOfExpression: {conformance: "typeof.wsl.ts union_mixed.wsl.ts maps.wsl.ts", check: (*validator).typeofExpression},

		// delete d[k] and delete d.k, on a dictionary.
		ast.KindDeleteExpression: {conformance: "dicts.wsl.ts", check: (*validator).deleteExpression},

		// Assignment and compound assignment.
		ast.KindEqualsToken:                                  {conformance: "assign.wsl.ts arrays.wsl.ts destructure_assign.wsl.ts"},
		ast.KindPlusEqualsToken:                              {conformance: "assign.wsl.ts strings.wsl.ts sum.wsl.ts"},
		ast.KindMinusEqualsToken:                             {conformance: "assign.wsl.ts"},
		ast.KindAsteriskEqualsToken:                          {conformance: "assign.wsl.ts"},
		ast.KindSlashEqualsToken:                             {conformance: "assign.wsl.ts"},
		ast.KindPercentEqualsToken:                           {conformance: "assign.wsl.ts"},
		ast.KindAsteriskAsteriskEqualsToken:                  {conformance: "assign.wsl.ts"},
		ast.KindAmpersandEqualsToken:                         {conformance: "bitwise.wsl.ts"},
		ast.KindBarEqualsToken:                               {conformance: "bitwise.wsl.ts"},
		ast.KindCaretEqualsToken:                             {conformance: "bitwise.wsl.ts"},
		ast.KindLessThanLessThanEqualsToken:                  {conformance: "bitwise.wsl.ts"},
		ast.KindGreaterThanGreaterThanEqualsToken:            {conformance: "bitwise.wsl.ts"},
		ast.KindGreaterThanGreaterThanGreaterThanEqualsToken: {conformance: "bitwise.wsl.ts"},
		ast.KindQuestionQuestionEqualsToken:                  {conformance: "nullish.wsl.ts dict_assign.wsl.ts"}, // on a variable or a property of a dictionary (see binary)

		// Statements.
		ast.KindBlock:                   {conformance: "control_flow.wsl.ts"},
		ast.KindVariableStatement:       {conformance: "assign.wsl.ts"},
		ast.KindVariableDeclarationList: {conformance: "assign.wsl.ts", check: (*validator).variableDeclarationList},
		ast.KindVariableDeclaration:     {conformance: "assign.wsl.ts", check: (*validator).variableDeclaration},
		ast.KindIfStatement:             {conformance: "control_flow.wsl.ts truthiness.wsl.ts", check: (*validator).ifStatement},
		ast.KindWhileStatement:          {conformance: "control_flow.wsl.ts truthiness.wsl.ts", check: (*validator).whileStatement},
		ast.KindForStatement:            {conformance: "control_flow.wsl.ts truthiness.wsl.ts", check: (*validator).forStatement},
		ast.KindForOfStatement:          {conformance: "for_of.wsl.ts sum.wsl.ts string_for_of.wsl.ts map_iterate.wsl.ts sets.wsl.ts iterate_entries.wsl.ts", check: (*validator).forOfStatement},
		ast.KindForInStatement:          {conformance: "dict_for_in.wsl.ts", check: (*validator).forInStatement}, // over a dictionary
		ast.KindDoStatement:             {conformance: "do_while.wsl.ts labels.wsl.ts truthiness.wsl.ts", check: (*validator).doStatement},
		ast.KindLabeledStatement:        {conformance: "labels.wsl.ts switch.wsl.ts", check: (*validator).labeledStatement},
		ast.KindBreakStatement:          {conformance: "control_flow.wsl.ts labels.wsl.ts switch.wsl.ts try_finally.wsl.ts try_exits.wsl.ts try_exits_nested.wsl.ts", check: (*validator).jump},
		ast.KindContinueStatement:       {conformance: "control_flow.wsl.ts labels.wsl.ts switch.wsl.ts try_finally.wsl.ts try_exits.wsl.ts try_exits_nested.wsl.ts", check: (*validator).jump},
		ast.KindSwitchStatement:         {conformance: "switch.wsl.ts union_discriminated.wsl.ts", check: (*validator).switchStatement},
		ast.KindCaseBlock:               {conformance: "switch.wsl.ts"},
		ast.KindCaseClause:              {conformance: "switch.wsl.ts", check: (*validator).caseClause},
		ast.KindDefaultClause:           {conformance: "switch.wsl.ts", check: (*validator).caseClause},
		ast.KindReturnStatement:         {conformance: "functions.wsl.ts try_catch.wsl.ts try_exits.wsl.ts try_exits_nested.wsl.ts", check: (*validator).returnStatement},                                                                                                            // not out of a finally block
		ast.KindThrowStatement:          {conformance: "uncaught_toplevel.wsl.ts uncaught_nested.wsl.ts uncaught_closure.wsl.ts uncaught_empty.wsl.ts never.wsl.ts try_catch.wsl.ts error_subclass_catch.wsl.ts uncaught_subclass_named.wsl.ts", check: (*validator).throwStatement}, // of Error, TypeError and RangeError and their subclasses, and rethrowing a catch binding
		ast.KindTryStatement:            {conformance: "try_catch.wsl.ts try_finally.wsl.ts try_nested.wsl.ts try_exits.wsl.ts try_exits_nested.wsl.ts"},                                                                                                                             // with no return, break or continue out of its finally block (see leavesFinally)
		ast.KindCatchClause:             {conformance: "try_catch.wsl.ts try_nested.wsl.ts instanceof.wsl.ts", check: (*validator).catchClause},                                                                                                                                      // with or without a binding

		// Functions.
		ast.KindFunctionDeclaration: {conformance: "functions.wsl.ts closures.wsl.ts sum.wsl.ts", check: (*validator).function},
		ast.KindParameter:           {conformance: "functions.wsl.ts closures.wsl.ts parameters.wsl.ts spread.wsl.ts", check: (*validator).parameter}, // optional, default and rest included
		ast.KindExportKeyword:       {conformance: "functions.wsl.ts sum.wsl.ts", check: (*validator).export},

		// Types written in annotations. A type that the type mapping cannot
		// represent is reported with WSL2001 where it is used, whatever its
		// syntax.
		ast.KindNumberKeyword:     {conformance: "types.wsl.ts"},
		ast.KindStringKeyword:     {conformance: "types.wsl.ts"},
		ast.KindBooleanKeyword:    {conformance: "types.wsl.ts"},
		ast.KindVoidKeyword:       {conformance: "types.wsl.ts functions.wsl.ts"},
		ast.KindNeverKeyword:      {conformance: "never.wsl.ts union_discriminated.wsl.ts", check: (*validator).neverType}, // as a function's result type, a parameter's type and a variable's type (exhaustiveness checks)
		ast.KindUnknownKeyword:    {conformance: "instanceof.wsl.ts", check: (*validator).unknownType},                     // as a catch binding's type
		ast.KindUndefinedKeyword:  {conformance: "types.wsl.ts undefined.wsl.ts"},
		ast.KindLiteralType:       {conformance: "types.wsl.ts null.wsl.ts union_result.wsl.ts", check: (*validator).literalType},                                                                             // null included
		ast.KindUnionType:         {conformance: "types.wsl.ts undefined.wsl.ts null.wsl.ts union_discriminated.wsl.ts union_result.wsl.ts union_classes.wsl.ts union_mixed.wsl.ts union_mixed_print.wsl.ts"}, // unions of object types and mixed unions of primitives too (see unions.go)
		ast.KindParenthesizedType: {conformance: "types.wsl.ts"},
		ast.KindArrayType:         {conformance: "arrays.wsl.ts types.wsl.ts"},
		ast.KindTupleType:         {conformance: "tuples.wsl.ts tuple_print.wsl.ts", check: (*validator).tupleType}, // of a fixed number of elements (see tuples.go)
		ast.KindNamedTupleMember:  {conformance: "tuples.wsl.ts", check: (*validator).namedTupleMember},
		ast.KindTypeOperator:      {conformance: "arrays.wsl.ts", check: (*validator).typeOperator},                                                     // readonly T[], readonly [A, B]
		ast.KindTypeReference:     {conformance: "arrays.wsl.ts errors.wsl.ts maps.wsl.ts sets.wsl.ts dicts.wsl.ts", check: (*validator).typeReference}, // Array<T>, Error, TypeError, RangeError, Map, Set, ReadonlyMap, ReadonlySet, Record<string, V>
		ast.KindFunctionType:      {conformance: "closures.wsl.ts types.wsl.ts parameters.wsl.ts", check: (*validator).functionType},

		// Data shapes: interfaces and type aliases with only properties,
		// object type literals, and object literals (see objects.go).
		ast.KindInterfaceDeclaration:        {conformance: "objects.wsl.ts object_optional.wsl.ts object_circular.wsl.ts iface_extends.wsl.ts", check: (*validator).interfaceDeclaration}, // extending the program's interfaces, see heritage
		ast.KindTypeAliasDeclaration:        {conformance: "objects.wsl.ts object_nested.wsl.ts", check: (*validator).typeAliasDeclaration},
		ast.KindTypeLiteral:                 {conformance: "objects.wsl.ts object_nested.wsl.ts object_functions.wsl.ts", check: (*validator).typeLiteral},
		ast.KindPropertySignature:           {conformance: "objects.wsl.ts object_optional.wsl.ts object_nested.wsl.ts", check: (*validator).propertySignature},
		ast.KindMethodSignature:             {conformance: "iface_repo.wsl.ts iface_extends.wsl.ts iface_props.wsl.ts", check: (*validator).methodSignature}, // of behavioural interfaces (see ifaces.go)
		ast.KindReadonlyKeyword:             {conformance: "objects.wsl.ts classes.wsl.ts", check: (*validator).readonlyModifier},                            // on property signatures, fields and parameter properties
		ast.KindObjectLiteralExpression:     {conformance: "objects.wsl.ts object_order.wsl.ts object_optional.wsl.ts object_nested.wsl.ts object_functions.wsl.ts object_print.wsl.ts object_print_order.wsl.ts iface_literals.wsl.ts array_from.wsl.ts dict_literals.wsl.ts", check: (*validator).objectLiteral},
		ast.KindPropertyAssignment:          {conformance: "objects.wsl.ts object_order.wsl.ts dict_literals.wsl.ts", check: (*validator).propertyAssignment},
		ast.KindShorthandPropertyAssignment: {conformance: "objects.wsl.ts object_order.wsl.ts dict_literals.wsl.ts", check: (*validator).shorthandPropertyAssignment},

		// Dictionaries: [key: string]: V as the only member of a type, and
		// computed keys in their literals (see dicts.go).
		ast.KindIndexSignature:       {conformance: "dicts.wsl.ts dict_types.wsl.ts", check: (*validator).indexSignature},
		ast.KindComputedPropertyName: {conformance: "dict_literals.wsl.ts", check: (*validator).computedPropertyName},

		// Destructuring, object spread and optional chaining (see
		// patterns.go). Destructuring assignments are checked by binary.
		ast.KindObjectBindingPattern: {conformance: "destructure_objects.wsl.ts destructure_order.wsl.ts", check: (*validator).objectBindingPattern},
		ast.KindArrayBindingPattern:  {conformance: "destructure_arrays.wsl.ts destructure_order.wsl.ts tuple_destructure.wsl.ts map_iterate.wsl.ts", check: (*validator).arrayBindingPattern},
		ast.KindBindingElement:       {conformance: "destructure_objects.wsl.ts destructure_arrays.wsl.ts destructure_order.wsl.ts", check: (*validator).bindingElement},
		ast.KindSpreadAssignment:     {conformance: "object_spread.wsl.ts dict_literals.wsl.ts", check: (*validator).spreadAssignment},
		ast.KindQuestionDotToken:     {conformance: "optional_chaining.wsl.ts class_types.wsl.ts"},

		// Classes without inheritance (see classes.go): fields, parameter
		// properties, a constructor, methods, accessors, static fields and
		// methods, private names, and 'this'.
		ast.KindClassDeclaration:      {conformance: "classes.wsl.ts class_order.wsl.ts class_types.wsl.ts class_print.wsl.ts class_inherit.wsl.ts class_inherit_types.wsl.ts error_subclass.wsl.ts", check: (*validator).classDeclaration},
		ast.KindPropertyDeclaration:   {conformance: "classes.wsl.ts class_order.wsl.ts class_private.wsl.ts", check: (*validator).propertyDeclaration},
		ast.KindConstructor:           {conformance: "classes.wsl.ts class_order.wsl.ts", check: (*validator).constructorDeclaration},
		ast.KindMethodDeclaration:     {conformance: "classes.wsl.ts class_private.wsl.ts class_statics.wsl.ts iface_literals.wsl.ts", check: (*validator).methodDeclaration}, // in classes and object literals
		ast.KindGetAccessor:           {conformance: "class_accessors.wsl.ts class_print.wsl.ts", check: (*validator).accessorDeclaration},
		ast.KindSetAccessor:           {conformance: "class_accessors.wsl.ts class_print.wsl.ts", check: (*validator).accessorDeclaration},
		ast.KindSemicolonClassElement: {conformance: "classes.wsl.ts"},
		ast.KindThisKeyword:           {conformance: "classes.wsl.ts class_order.wsl.ts class_accessors.wsl.ts", check: (*validator).thisKeyword},
		ast.KindPublicKeyword:         {conformance: "classes.wsl.ts", check: (*validator).memberModifier},
		ast.KindPrivateKeyword:        {conformance: "classes.wsl.ts", check: (*validator).memberModifier},
		ast.KindProtectedKeyword:      {conformance: "classes.wsl.ts", check: (*validator).memberModifier},
		ast.KindStaticKeyword:         {conformance: "class_statics.wsl.ts", check: (*validator).memberModifier},
		ast.KindThisType:              {conformance: "classes.wsl.ts", check: (*validator).thisType},

		// Inheritance (see classes.go and hierarchy.go): extends, super(…)
		// in the constructor, super.m(…) and super.x, overriding, and
		// abstract classes and methods.
		// The extends clause itself is checked by classDeclaration.
		ast.KindSuperKeyword:    {conformance: "class_inherit.wsl.ts class_inherit_order.wsl.ts class_abstract.wsl.ts error_subclass.wsl.ts", check: (*validator).superKeyword},
		ast.KindAbstractKeyword: {conformance: "class_abstract.wsl.ts", check: (*validator).memberModifier},
		ast.KindOverrideKeyword: {conformance: "class_inherit.wsl.ts class_inherit_print.wsl.ts class_inherit_types.wsl.ts", check: (*validator).memberModifier},
	}
}
