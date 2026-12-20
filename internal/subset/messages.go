package subset

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

// unsupportedMessages names the constructs, by node kind, that users are
// likely to meet outside the allow-list, for the "not supported yet"
// diagnostic. This is message text only: what is supported is decided by
// allowList alone. A kind without a message here gets a generic one naming
// the syntax kind.
var unsupportedMessages = map[ast.Kind]string{
	// Declarations and modules.
	ast.KindClassDeclaration:        "Class declarations are",
	ast.KindInterfaceDeclaration:    "Interface declarations are",
	ast.KindTypeAliasDeclaration:    "Type alias declarations are",
	ast.KindEnumDeclaration:         "Enum declarations are",
	ast.KindModuleDeclaration:       "Namespace and module declarations are",
	ast.KindImportDeclaration:       "Imports are",
	ast.KindImportEqualsDeclaration: "Imports are",
	ast.KindExportDeclaration:       "Export declarations are",
	ast.KindExportAssignment:        "Export assignments are",
	ast.KindDecorator:               "Decorators are",

	// Modifiers other than export.
	ast.KindDefaultKeyword:   "Default exports are",
	ast.KindDeclareKeyword:   "'declare' is",
	ast.KindAsyncKeyword:     "Async functions are",
	ast.KindConstKeyword:     "Const enums are",
	ast.KindAbstractKeyword:  "'abstract' is",
	ast.KindReadonlyKeyword:  "'readonly' modifiers are",
	ast.KindPublicKeyword:    "Accessibility modifiers are",
	ast.KindPrivateKeyword:   "Accessibility modifiers are",
	ast.KindProtectedKeyword: "Accessibility modifiers are",
	ast.KindStaticKeyword:    "'static' is",

	// Statements.
	ast.KindEmptyStatement:    "Empty statements are",
	ast.KindDoStatement:       "'do…while' loops are",
	ast.KindForInStatement:    "'for…in' loops are",
	ast.KindSwitchStatement:   "'switch' statements are",
	ast.KindLabeledStatement:  "Labelled statements are",
	ast.KindThrowStatement:    "'throw' statements are",
	ast.KindTryStatement:      "'try' statements are",
	ast.KindWithStatement:     "'with' statements are",
	ast.KindDebuggerStatement: "'debugger' statements are",

	// Expressions.
	ast.KindNullKeyword:                 "'null' is",
	ast.KindThisKeyword:                 "'this' is",
	ast.KindSuperKeyword:                "'super' is",
	ast.KindObjectLiteralExpression:     "Object literals are",
	ast.KindNewExpression:               "'new' expressions are",
	ast.KindConditionalExpression:       "Conditional expressions ('?:') are",
	ast.KindFunctionExpression:          "Function expressions are",
	ast.KindClassExpression:             "Class expressions are",
	ast.KindTaggedTemplateExpression:    "Tagged templates are",
	ast.KindTypeOfExpression:            "'typeof' expressions are",
	ast.KindDeleteExpression:            "'delete' expressions are",
	ast.KindVoidExpression:              "'void' expressions are",
	ast.KindAwaitExpression:             "'await' expressions are",
	ast.KindYieldExpression:             "'yield' expressions are",
	ast.KindSpreadElement:               "Spread elements ('...') are",
	ast.KindOmittedExpression:           "Holes in array literals (sparse arrays) are",
	ast.KindRegularExpressionLiteral:    "Regular expressions are",
	ast.KindBigIntLiteral:               "BigInt literals are",
	ast.KindSatisfiesExpression:         "'satisfies' expressions are",
	ast.KindMetaProperty:                "Meta-properties such as 'import.meta' are",
	ast.KindExpressionWithTypeArguments: "Instantiation expressions are",
	ast.KindObjectBindingPattern:        "Destructuring patterns are",
	ast.KindArrayBindingPattern:         "Destructuring patterns are",
	ast.KindPrivateIdentifier:           "Private names are",

	// Operators that are not on the allow-list.
	ast.KindAmpersandToken:                               "The bitwise operator '&' is",
	ast.KindBarToken:                                     "The bitwise operator '|' is",
	ast.KindCaretToken:                                   "The bitwise operator '^' is",
	ast.KindLessThanLessThanToken:                        "The shift operator '<<' is",
	ast.KindGreaterThanGreaterThanToken:                  "The shift operator '>>' is",
	ast.KindGreaterThanGreaterThanGreaterThanToken:       "The shift operator '>>>' is",
	ast.KindAmpersandEqualsToken:                         "The bitwise assignment '&=' is",
	ast.KindBarEqualsToken:                               "The bitwise assignment '|=' is",
	ast.KindCaretEqualsToken:                             "The bitwise assignment '^=' is",
	ast.KindLessThanLessThanEqualsToken:                  "The shift assignment '<<=' is",
	ast.KindGreaterThanGreaterThanEqualsToken:            "The shift assignment '>>=' is",
	ast.KindGreaterThanGreaterThanGreaterThanEqualsToken: "The shift assignment '>>>=' is",
	ast.KindAmpersandAmpersandEqualsToken:                "The logical assignment '&&=' is",
	ast.KindBarBarEqualsToken:                            "The logical assignment '||=' is",
	ast.KindQuestionQuestionEqualsToken:                  "The logical assignment '??=' is",
	ast.KindQuestionQuestionToken:                        "The nullish coalescing operator '??' is",
	ast.KindCommaToken:                                   "The comma operator is",
	ast.KindInKeyword:                                    "The 'in' operator is",
	ast.KindInstanceOfKeyword:                            "The 'instanceof' operator is",

	// Types.
	ast.KindUnknownKeyword:      "The type 'unknown' is",
	ast.KindNeverKeyword:        "The type 'never' is",
	ast.KindObjectKeyword:       "The type 'object' is",
	ast.KindSymbolKeyword:       "The type 'symbol' is",
	ast.KindBigIntKeyword:       "The type 'bigint' is",
	ast.KindTupleType:           "Tuple types are",
	ast.KindTypeLiteral:         "Object types are",
	ast.KindIntersectionType:    "Intersection types are",
	ast.KindConditionalType:     "Conditional types are",
	ast.KindMappedType:          "Mapped types are",
	ast.KindIndexedAccessType:   "Indexed access types are",
	ast.KindTypeQuery:           "'typeof' types are",
	ast.KindTypePredicate:       "Type predicates are",
	ast.KindTemplateLiteralType: "Template literal types are",
	ast.KindImportType:          "Import types are",
	ast.KindConstructorType:     "Constructor types are",
	ast.KindThisType:            "The type 'this' is",
	ast.KindInferType:           "'infer' types are",
	ast.KindTypeParameter:       "Type parameters are",
}

// unsupportedMessage returns the "not supported yet" message for a node
// kind, without the final period.
func unsupportedMessage(k ast.Kind) string {
	if m, ok := unsupportedMessages[k]; ok {
		return m + " not supported yet"
	}
	return fmt.Sprintf("The syntax '%s' is not supported yet", strings.TrimPrefix(k.String(), "Kind"))
}
