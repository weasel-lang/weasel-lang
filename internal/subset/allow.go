package subset

import "github.com/microsoft/TypeScript/tsc/internal/ast"

// entry is the allow-list entry of one node kind.
type entry struct {
	// conformance names the conformance cases (testdata/conformance/*.ts,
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
		ast.KindEndOfFile:           {conformance: "toplevel.ts"},
		ast.KindExpressionStatement: {conformance: "toplevel.ts"},
		ast.KindIdentifier:          {conformance: "toplevel.ts functions.ts number_conversions.ts", check: (*validator).identifier},

		// Literals.
		ast.KindNumericLiteral:                {conformance: "literals.ts arith.ts"},
		ast.KindStringLiteral:                 {conformance: "literals.ts strings.ts", check: (*validator).stringValue},
		ast.KindNoSubstitutionTemplateLiteral: {conformance: "template.ts", check: (*validator).stringValue},
		ast.KindTrueKeyword:                   {conformance: "literals.ts logic.ts"},
		ast.KindFalseKeyword:                  {conformance: "literals.ts logic.ts"},
		ast.KindNullKeyword:                   {conformance: "null.ts"},
		ast.KindAsExpression:                  {conformance: "literals.ts", check: (*validator).asConst}, // 'as const' only; see the deny rules

		// Template literals.
		ast.KindTemplateExpression: {conformance: "template.ts"},
		ast.KindTemplateHead:       {conformance: "template.ts", check: (*validator).stringValue},
		ast.KindTemplateSpan:       {conformance: "template.ts", check: (*validator).templateSpan},
		ast.KindTemplateMiddle:     {conformance: "template.ts", check: (*validator).stringValue},
		ast.KindTemplateTail:       {conformance: "template.ts", check: (*validator).stringValue},

		// Expressions.
		ast.KindParenthesizedExpression:  {conformance: "arith.ts"},
		ast.KindBinaryExpression:         {conformance: "arith.ts compare.ts equality.ts logic.ts logical_operands.ts assign.ts strings.ts string_compare.ts", check: (*validator).binary},
		ast.KindPrefixUnaryExpression:    {conformance: "arith.ts logic.ts truthiness.ts assign.ts", check: (*validator).prefixUnary},
		ast.KindPostfixUnaryExpression:   {conformance: "assign.ts", check: (*validator).postfixUnary},
		ast.KindCallExpression:           {conformance: "functions.ts closures.ts console.ts console_arrays.ts arrays.ts null.ts parameters.ts spread.ts array_callbacks.ts array_methods.ts array_sort.ts string_methods.ts number_conversions.ts to_fixed.ts math.ts", check: (*validator).call},
		ast.KindPropertyAccessExpression: {conformance: "arrays.ts console.ts array_callbacks.ts array_methods.ts array_sort.ts string_methods.ts number_conversions.ts to_fixed.ts math.ts errors.ts", check: (*validator).propertyAccess}, // length, the methods of arrayMethods and stringMethods, the members for numbers (numbers.go), and message and name of errors
		ast.KindElementAccessExpression:  {conformance: "arrays.ts", check: (*validator).elementAccess},
		ast.KindArrayLiteralExpression:   {conformance: "arrays.ts spread.ts", check: (*validator).arrayLiteral},
		ast.KindSpreadElement:            {conformance: "spread.ts math.ts", check: (*validator).spread}, // of arrays, into array literals and rest parameters
		ast.KindArrowFunction:            {conformance: "closures.ts", check: (*validator).function},
		ast.KindEqualsGreaterThanToken:   {conformance: "closures.ts"},

		// Arithmetic operators, binary and unary.
		ast.KindPlusToken:             {conformance: "arith.ts strings.ts"},
		ast.KindMinusToken:            {conformance: "arith.ts"},
		ast.KindAsteriskToken:         {conformance: "arith.ts"},
		ast.KindSlashToken:            {conformance: "arith.ts"},
		ast.KindPercentToken:          {conformance: "arith.ts"},
		ast.KindAsteriskAsteriskToken: {conformance: "arith.ts"},
		ast.KindTildeToken:            {conformance: "arith.ts bitwise.ts"},
		ast.KindPlusPlusToken:         {conformance: "assign.ts"},
		ast.KindMinusMinusToken:       {conformance: "assign.ts"},

		// Bitwise and shift operators, on numbers.
		ast.KindAmpersandToken:                         {conformance: "bitwise.ts"},
		ast.KindBarToken:                               {conformance: "bitwise.ts"},
		ast.KindCaretToken:                             {conformance: "bitwise.ts"},
		ast.KindLessThanLessThanToken:                  {conformance: "bitwise.ts"},
		ast.KindGreaterThanGreaterThanToken:            {conformance: "bitwise.ts"},
		ast.KindGreaterThanGreaterThanGreaterThanToken: {conformance: "bitwise.ts"},

		// Comparison and equality.
		ast.KindLessThanToken:                {conformance: "compare.ts string_compare.ts"},
		ast.KindLessThanEqualsToken:          {conformance: "compare.ts string_compare.ts"},
		ast.KindGreaterThanToken:             {conformance: "compare.ts string_compare.ts"},
		ast.KindGreaterThanEqualsToken:       {conformance: "compare.ts string_compare.ts"},
		ast.KindEqualsEqualsEqualsToken:      {conformance: "equality.ts null.ts"},
		ast.KindExclamationEqualsEqualsToken: {conformance: "equality.ts null.ts"},
		ast.KindEqualsEqualsToken:            {conformance: "equality.ts null.ts"}, // same primitive type, or with null (deny rule)
		ast.KindExclamationEqualsToken:       {conformance: "equality.ts null.ts"}, // same primitive type, or with null (deny rule)

		// Logical operators, with JavaScript's truthiness: && and || return
		// an operand.
		ast.KindAmpersandAmpersandToken: {conformance: "logic.ts logical_operands.ts truthiness.ts"},
		ast.KindBarBarToken:             {conformance: "logic.ts logical_operands.ts truthiness.ts"},
		ast.KindExclamationToken:        {conformance: "logic.ts truthiness.ts"},

		// The conditional operator, with a condition tested for truthiness,
		// and '??' on a value that may be undefined.
		ast.KindNewExpression:         {conformance: "errors.ts uncaught_toplevel.ts uncaught_nested.ts uncaught_closure.ts uncaught_empty.ts", check: (*validator).newExpression}, // of Error, TypeError and RangeError
		ast.KindConditionalExpression: {conformance: "conditional.ts truthiness.ts", check: (*validator).conditional},
		ast.KindQuestionToken:         {conformance: "conditional.ts"},
		ast.KindColonToken:            {conformance: "conditional.ts"},
		ast.KindQuestionQuestionToken: {conformance: "nullish.ts null.ts"},

		// instanceof, of a catch binding or an error, with Error, TypeError
		// or RangeError (see instanceOf).
		ast.KindInstanceOfKeyword: {conformance: "instanceof.ts try_catch.ts"},

		// Assignment and compound assignment.
		ast.KindEqualsToken:                                  {conformance: "assign.ts arrays.ts"},
		ast.KindPlusEqualsToken:                              {conformance: "assign.ts strings.ts sum.ts"},
		ast.KindMinusEqualsToken:                             {conformance: "assign.ts"},
		ast.KindAsteriskEqualsToken:                          {conformance: "assign.ts"},
		ast.KindSlashEqualsToken:                             {conformance: "assign.ts"},
		ast.KindPercentEqualsToken:                           {conformance: "assign.ts"},
		ast.KindAsteriskAsteriskEqualsToken:                  {conformance: "assign.ts"},
		ast.KindAmpersandEqualsToken:                         {conformance: "bitwise.ts"},
		ast.KindBarEqualsToken:                               {conformance: "bitwise.ts"},
		ast.KindCaretEqualsToken:                             {conformance: "bitwise.ts"},
		ast.KindLessThanLessThanEqualsToken:                  {conformance: "bitwise.ts"},
		ast.KindGreaterThanGreaterThanEqualsToken:            {conformance: "bitwise.ts"},
		ast.KindGreaterThanGreaterThanGreaterThanEqualsToken: {conformance: "bitwise.ts"},
		ast.KindQuestionQuestionEqualsToken:                  {conformance: "nullish.ts"}, // on a variable only (see binary)

		// Statements.
		ast.KindBlock:                   {conformance: "control_flow.ts"},
		ast.KindVariableStatement:       {conformance: "assign.ts"},
		ast.KindVariableDeclarationList: {conformance: "assign.ts", check: (*validator).variableDeclarationList},
		ast.KindVariableDeclaration:     {conformance: "assign.ts", check: (*validator).variableDeclaration},
		ast.KindIfStatement:             {conformance: "control_flow.ts truthiness.ts", check: (*validator).ifStatement},
		ast.KindWhileStatement:          {conformance: "control_flow.ts truthiness.ts", check: (*validator).whileStatement},
		ast.KindForStatement:            {conformance: "control_flow.ts truthiness.ts", check: (*validator).forStatement},
		ast.KindForOfStatement:          {conformance: "for_of.ts sum.ts string_for_of.ts", check: (*validator).forOfStatement},
		ast.KindDoStatement:             {conformance: "do_while.ts labels.ts truthiness.ts", check: (*validator).doStatement},
		ast.KindLabeledStatement:        {conformance: "labels.ts switch.ts", check: (*validator).labeledStatement},
		ast.KindBreakStatement:          {conformance: "control_flow.ts labels.ts switch.ts try_finally.ts try_exits.ts try_exits_nested.ts", check: (*validator).jump},
		ast.KindContinueStatement:       {conformance: "control_flow.ts labels.ts switch.ts try_finally.ts try_exits.ts try_exits_nested.ts", check: (*validator).jump},
		ast.KindSwitchStatement:         {conformance: "switch.ts", check: (*validator).switchStatement},
		ast.KindCaseBlock:               {conformance: "switch.ts"},
		ast.KindCaseClause:              {conformance: "switch.ts", check: (*validator).caseClause},
		ast.KindDefaultClause:           {conformance: "switch.ts", check: (*validator).caseClause},
		ast.KindReturnStatement:         {conformance: "functions.ts try_catch.ts try_exits.ts try_exits_nested.ts", check: (*validator).returnStatement},                                         // not out of a finally block
		ast.KindThrowStatement:          {conformance: "uncaught_toplevel.ts uncaught_nested.ts uncaught_closure.ts uncaught_empty.ts never.ts try_catch.ts", check: (*validator).throwStatement}, // of Error, TypeError and RangeError, and rethrowing a catch binding
		ast.KindTryStatement:            {conformance: "try_catch.ts try_finally.ts try_nested.ts try_exits.ts try_exits_nested.ts"},                                                              // with no return, break or continue out of its finally block (see leavesFinally)
		ast.KindCatchClause:             {conformance: "try_catch.ts try_nested.ts instanceof.ts", check: (*validator).catchClause},                                                               // with or without a binding

		// Functions.
		ast.KindFunctionDeclaration: {conformance: "functions.ts closures.ts sum.ts", check: (*validator).function},
		ast.KindParameter:           {conformance: "functions.ts closures.ts parameters.ts spread.ts", check: (*validator).parameter}, // optional, default and rest included
		ast.KindExportKeyword:       {conformance: "functions.ts sum.ts", check: (*validator).export},

		// Types written in annotations. A type that the type mapping cannot
		// represent is reported with WSL2001 where it is used, whatever its
		// syntax.
		ast.KindNumberKeyword:     {conformance: "types.ts"},
		ast.KindStringKeyword:     {conformance: "types.ts"},
		ast.KindBooleanKeyword:    {conformance: "types.ts"},
		ast.KindVoidKeyword:       {conformance: "types.ts functions.ts"},
		ast.KindNeverKeyword:      {conformance: "never.ts", check: (*validator).neverType},        // as a function's result type
		ast.KindUnknownKeyword:    {conformance: "instanceof.ts", check: (*validator).unknownType}, // as a catch binding's type
		ast.KindUndefinedKeyword:  {conformance: "types.ts undefined.ts"},
		ast.KindLiteralType:       {conformance: "types.ts null.ts", check: (*validator).literalType}, // null included
		ast.KindUnionType:         {conformance: "types.ts undefined.ts null.ts"},
		ast.KindParenthesizedType: {conformance: "types.ts"},
		ast.KindArrayType:         {conformance: "arrays.ts types.ts"},
		ast.KindTypeOperator:      {conformance: "arrays.ts", check: (*validator).typeOperator},            // readonly T[]
		ast.KindTypeReference:     {conformance: "arrays.ts errors.ts", check: (*validator).typeReference}, // Array<T>, Error, TypeError, RangeError
		ast.KindFunctionType:      {conformance: "closures.ts types.ts parameters.ts", check: (*validator).functionType},

		// Data shapes: interfaces and type aliases with only properties,
		// object type literals, and object literals (see objects.go).
		ast.KindInterfaceDeclaration:        {conformance: "objects.ts object_optional.ts object_circular.ts", check: (*validator).interfaceDeclaration},
		ast.KindTypeAliasDeclaration:        {conformance: "objects.ts object_nested.ts", check: (*validator).typeAliasDeclaration},
		ast.KindTypeLiteral:                 {conformance: "objects.ts object_nested.ts object_functions.ts", check: (*validator).typeLiteral},
		ast.KindPropertySignature:           {conformance: "objects.ts object_optional.ts object_nested.ts", check: (*validator).propertySignature},
		ast.KindReadonlyKeyword:             {conformance: "objects.ts", check: (*validator).readonlyModifier}, // on property signatures
		ast.KindObjectLiteralExpression:     {conformance: "objects.ts object_order.ts object_optional.ts object_nested.ts object_functions.ts object_print.ts object_print_order.ts", check: (*validator).objectLiteral},
		ast.KindPropertyAssignment:          {conformance: "objects.ts object_order.ts", check: (*validator).propertyAssignment},
		ast.KindShorthandPropertyAssignment: {conformance: "objects.ts object_order.ts", check: (*validator).shorthandPropertyAssignment},
	}
}
