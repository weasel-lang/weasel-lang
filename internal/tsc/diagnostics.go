package tsc

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/diagnosticwriter"
	"github.com/microsoft/TypeScript/tsc/internal/locale"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
)

// convertDiagnostics converts tsc diagnostics, keeping their order.
func convertDiagnostics(ds []*ast.Diagnostic) []diag.Diagnostic {
	out := make([]diag.Diagnostic, len(ds))
	for i, d := range ds {
		out[i] = convertDiagnostic(d)
	}
	return out
}

// convertDiagnostic converts one tsc diagnostic into a diag.Diagnostic with
// the same location, code and text that tsc prints for it with
// --pretty false. The message includes the message chain, flattened by tsc's
// own diagnostic writer (continuation lines indented by two spaces per
// level). Related information, which tsc prints only in pretty mode, is
// dropped.
func convertDiagnostic(d *ast.Diagnostic) diag.Diagnostic {
	w := diagnosticwriter.WrapASTDiagnostic(d)
	prefix := w.Source()
	if prefix == "" {
		prefix = "TS"
	}
	out := diag.Diagnostic{
		Code:     prefix + strconv.Itoa(int(w.Code())),
		Category: convertCategory(w.Category()),
		Message:  diagnosticwriter.FlattenDiagnosticMessage(w, "\n", locale.Default),
	}
	if file := w.File(); file != nil {
		line, col := scanner.GetECMALineAndUTF16CharacterOfPosition(file, w.Pos())
		out.File = file.FileName().AsString()
		out.Line = line + 1
		out.Col = int(col) + 1
	}
	return out
}

func convertCategory(c diagnostics.Category) diag.Category {
	switch c {
	case diagnostics.CategoryWarning:
		return diag.Warning
	case diagnostics.CategorySuggestion:
		return diag.Suggestion
	case diagnostics.CategoryMessage:
		return diag.Message
	}
	return diag.Error
}

// nodePosition returns the 1-based line and UTF-16 column at which tsc would
// report an error on node: the start of its error span, after leading trivia.
func nodePosition(file *ast.SourceFile, node *ast.Node) (line, col int) {
	pos := scanner.GetErrorRangeForNode(file, node).Pos()
	l, c := scanner.GetECMALineAndUTF16CharacterOfPosition(file, pos)
	return l + 1, int(c) + 1
}
