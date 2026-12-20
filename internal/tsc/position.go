package tsc

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

// Position is a location in a source file, as weasel-ts diagnostics report
// it: the file's path with '/' separators, a 1-based line and a 1-based
// column counted in UTF-16 code units, as tsc counts them. The zero Position
// means "no location".
type Position struct {
	File string
	Line int
	Col  int
}

// IsZero reports whether p is the zero Position ("no location").
func (p Position) IsZero() bool { return p == Position{} }

// PositionOf returns the position at which tsc would report an error on
// node: the start of its error span, after leading trivia. It returns the zero
// Position for a nil node or a node that is not in a source file.
func PositionOf(node *ast.Node) Position {
	if node == nil {
		return Position{}
	}
	file := ast.GetSourceFileOfNode(node)
	if file == nil {
		return Position{}
	}
	line, col := nodePosition(file, node)
	return Position{File: file.FileName().AsString(), Line: line, Col: col}
}

// Identifiers returns every identifier in the program's own source files (see
// UserFiles) whose text is name, in source order: declarations and
// references alike. It lets packages that may not walk the syntax tree (see
// the package documentation) and tests find the nodes to query.
func (p *Program) Identifiers(name string) []*ast.Node {
	var out []*ast.Node
	var visit func(n *ast.Node) bool
	visit = func(n *ast.Node) bool {
		if ast.IsIdentifier(n) && n.Text() == name {
			out = append(out, n)
		}
		n.ForEachChild(visit)
		return false
	}
	for _, f := range p.UserFiles() {
		f.AsNode().ForEachChild(visit)
	}
	return out
}
