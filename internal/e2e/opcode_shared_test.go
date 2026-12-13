package e2e

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"testing"
)

// localOpcodeName matches the names the scenarios give their opcodes.
var localOpcodeName = regexp.MustCompile(`^op[A-Z]`)

// TestNoNumericOpcodeConst: the scenarios take their opcodes from the shared
// module, so no constant of the package named like one is a number written
// out (#1211). A value the shared package does not hold would be the
// exception, listed here with its reason; there is none. Frame bytes written
// out in tests stay: they are the check that is not the shared code.
func TestNoNumericOpcodeConst(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no source file read")
	}
	fset := token.NewFileSet()
	for _, path := range paths {
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			spec, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			for i, name := range spec.Names {
				if !localOpcodeName.MatchString(name.Name) || i >= len(spec.Values) {
					continue
				}
				expr := spec.Values[i]
				// A conversion such as byte(0x01) is still the number.
				if call, ok := expr.(*ast.CallExpr); ok && len(call.Args) == 1 {
					expr = call.Args[0]
				}
				if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.INT {
					t.Errorf("%s writes opcode %s = %s: use the shared module's opcode package", fset.Position(name.Pos()), name.Name, lit.Value)
				}
			}
			return true
		})
	}
}
