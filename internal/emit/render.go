package emit

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// rendered is a unit's formatted source and what is needed to verify its
// line directives.
type rendered struct {
	src []byte
	// expect holds, for each node that a directive governs, the position Go
	// must report for it once the source is parsed. Nodes are keyed by their
	// index in the unit's node sequence (see nodeSeq).
	expect map[int]Pos
	// shifted lists the nodes (by index, as in expect) with a block
	// directive for TypeScript column 1, which Go reports at column 2; on
	// the rest of their Go line, Go's columns are one too high.
	shifted []int
}

// edit inserts text at a byte offset.
type edit struct {
	off  int
	text string
}

// render prints u.File as Go source for a module in absGenDir, inserts line
// directives for the mapped nodes and formats the result. See the package
// documentation for the directives.
//
// It works on text rather than on positions in the tree, because go/printer
// places comments by their token positions, which a tree built without
// positions does not have. The tree is printed once; the printed source is
// parsed back, and the two trees, which have the same shape, are walked in
// step to find where each mapped node was printed; the directives are
// inserted there; and go/format formats the result.
func render(u *Unit, absGenDir string) (*rendered, error) {
	if u == nil || u.File == nil {
		return nil, errors.New("no Go syntax tree to emit")
	}
	if u.File.Name == nil || u.File.Name.Name != "main" {
		return nil, errors.New("the generated file must be package main")
	}
	fset := u.Fset
	if fset == nil {
		if len(u.File.Comments) > 0 {
			return nil, errors.New("the generated file has comments but no positions to place them by")
		}
		fset = token.NewFileSet()
	}

	// Print, with gofmt's settings.
	var buf bytes.Buffer
	buf.WriteString(generatedHeader + "\n\n")
	cfg := printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}
	if err := cfg.Fprint(&buf, fset, u.File); err != nil {
		return nil, fmt.Errorf("printing the generated Go code: %v", err)
	}
	printed := buf.Bytes()

	// Find where each node was printed.
	pfset := token.NewFileSet()
	pfile, err := parser.ParseFile(pfset, "main.go", printed, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("the printed Go code does not parse (is the syntax tree malformed?): %v", err)
	}
	orig, reparsed := nodeSeq(u.File), nodeSeq(pfile)
	if err := sameShape(orig, reparsed); err != nil {
		return nil, fmt.Errorf("the printed Go code does not match its syntax tree: %v", err)
	}
	tf := pfset.File(pfile.Pos())

	var edits []edit
	var shifted []int
	expect := map[int]Pos{}
	placed := map[int]Pos{} // directive position by byte offset
	for i, n := range orig {
		p, ok := u.Positions[n]
		if !ok || !p.IsValid() {
			continue
		}
		off := tf.Offset(reparsed[i].Pos())
		if q, done := placed[off]; done {
			// An enclosing node starts at the same place and has its
			// directive already: an ExprStmt and its call, say.
			expect[i] = q
			continue
		}
		abs, err := filepath.Abs(p.File)
		if err != nil {
			return nil, fmt.Errorf("resolving %s: %v", p.File, err)
		}
		name := directiveFile(absGenDir, abs)
		if strings.ContainsAny(name, "\n\r") || strings.Contains(name, "*/") {
			return nil, fmt.Errorf("the TypeScript file name %q cannot be written in a line directive", abs)
		}
		col := max(p.Col, 1)
		want := Pos{File: abs, Line: p.Line, Col: col}
		if pfset.Position(reparsed[i].Pos()).Column == 1 {
			edits = append(edits, edit{off, fmt.Sprintf("//line %s:%d:%d\n", name, p.Line, col)})
		} else {
			// The column names the blank that gofmt puts after the comment.
			edits = append(edits, edit{off, fmt.Sprintf("/*line %s:%d:%d*/ ", name, p.Line, max(col-1, 1))})
			if col == 1 {
				want.Col = 2
				shifted = append(shifted, i)
			}
		}
		placed[off] = want
		expect[i] = want
	}

	// The printer puts a short function body on the same line as its
	// braces, for a tree without positions as for one written that way.
	// Generated code reads better with one statement per line, so break
	// such bodies open; gofmt then puts each statement on a line of its
	// own.
	ast.Inspect(pfile, func(n ast.Node) bool {
		var body *ast.BlockStmt
		switch n := n.(type) {
		case *ast.FuncDecl:
			body = n.Body
		case *ast.FuncLit:
			body = n.Body
		}
		if body != nil && len(body.List) > 0 && tf.Line(body.Lbrace) == tf.Line(body.Rbrace) {
			edits = append(edits, edit{tf.Offset(body.Lbrace) + 1, "\n"})
		}
		return true
	})

	// Without positions, the printer puts no blank line between top-level
	// declarations; separate functions from what is around them, as gofmt'd
	// code usually does. (gofmt keeps one blank line where there are more.)
	for i := 1; i < len(pfile.Decls); i++ {
		prev, d := pfile.Decls[i-1], pfile.Decls[i]
		_, prevFunc := prev.(*ast.FuncDecl)
		_, isFunc := d.(*ast.FuncDecl)
		if prevFunc || isFunc {
			edits = append(edits, edit{tf.Offset(prev.End()), "\n"})
		}
	}

	// Apply the edits from the end, so that earlier offsets stay valid.
	slices.SortStableFunc(edits, func(a, b edit) int { return cmp.Compare(b.off, a.off) })
	src := slices.Clone(printed)
	for _, e := range edits {
		src = slices.Insert(src, e.off, []byte(e.text)...)
	}

	formatted, err := format.Source(src)
	if err != nil {
		return nil, fmt.Errorf("formatting the generated Go code: %v", err)
	}
	again, err := format.Source(formatted)
	if err != nil || !bytes.Equal(again, formatted) {
		return nil, errors.New("the generated Go code is not stable under gofmt")
	}
	return &rendered{src: formatted, expect: expect, shifted: shifted}, nil
}

// directiveFile returns the name to write in a line directive for the
// TypeScript file at abs: its path relative to the generation directory, with
// '/' separators, or abs itself if it has no relative path (a different
// volume on Windows).
func directiveFile(absGenDir, abs string) string {
	rel, err := filepath.Rel(absGenDir, abs)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}

// nodeSeq returns the nodes of the tree rooted at root in the order
// ast.Inspect visits them, leaving out the nodes whose presence printing and
// parsing back may change: comments; parentheses, which the printer adds
// where precedence needs them and drops where they are doubled; and field
// lists, which a tree may leave nil where the parser makes an empty one
// (func() has an empty parameter list).
func nodeSeq(root ast.Node) []ast.Node {
	var seq []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		switch n.(type) {
		case nil, *ast.CommentGroup, *ast.Comment, *ast.ParenExpr, *ast.FieldList:
		default:
			seq = append(seq, n)
		}
		return true
	})
	return seq
}

// sameShape reports an error if two node sequences from nodeSeq do not
// correspond node by node.
func sameShape(a, b []ast.Node) error {
	if len(a) != len(b) {
		return fmt.Errorf("%d nodes printed, %d parsed back", len(a), len(b))
	}
	for i := range a {
		if ta, tb := shapeType(a[i]), shapeType(b[i]); ta != tb {
			return fmt.Errorf("node %d: %v printed, %v parsed back", i, ta, tb)
		}
	}
	return nil
}

// shapeType returns the type of n, counting an index expression with a list
// of indices as an IndexExpr: the printer prints a one-element list as x[i],
// which parses back as an IndexExpr.
func shapeType(n ast.Node) reflect.Type {
	if _, ok := n.(*ast.IndexListExpr); ok {
		return reflect.TypeFor[*ast.IndexExpr]()
	}
	return reflect.TypeOf(n)
}
