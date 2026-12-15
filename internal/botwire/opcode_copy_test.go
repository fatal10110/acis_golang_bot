package botwire

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// opcodeConstName matches the names the bot's opcode copy used.
var opcodeConstName = regexp.MustCompile(`^[Oo]p(Game|Login)`)

// decoderTables are the reader's maps from opcode to decoder.
var decoderTables = map[string]bool{"sharedDecoders": true, "eventDecoders": true, "extEventDecoders": true}

// noNumber reports expr when it is a number written out.
func noNumber(t *testing.T, fset *token.FileSet, expr ast.Expr) {
	t.Helper()
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.INT {
		t.Errorf("%s writes opcode %s: use the shared module's opcode package", fset.Position(lit.Pos()), lit.Value)
	}
}

// TestNoOpcodeCopy: the opcodes are the shared module's, so no source file of
// the wire package or of the client declares one of its own, starts a packet
// with a number or keys a decoder table by one (#1140). Frame bytes written
// out in tests stay: they are the check that is not the shared code.
func TestNoOpcodeCopy(t *testing.T) {
	fset := token.NewFileSet()
	files := 0
	for _, pattern := range []string{"*.go", filepath.Join("..", "botclient", "*.go")} {
		paths, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			files++
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.ValueSpec:
					for _, name := range n.Names {
						if opcodeConstName.MatchString(name.Name) {
							t.Errorf("%s declares %s: use the shared module's opcode package", fset.Position(name.Pos()), name.Name)
						}
					}
					for i, name := range n.Names {
						if decoderTables[name.Name] && i < len(n.Values) {
							if table, ok := n.Values[i].(*ast.CompositeLit); ok {
								for _, elt := range table.Elts {
									if kv, ok := elt.(*ast.KeyValueExpr); ok {
										noNumber(t, fset, kv.Key)
									}
								}
							}
						}
					}
				case *ast.CallExpr:
					if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "NewPacketWriter" && len(n.Args) > 0 {
						noNumber(t, fset, n.Args[0])
					}
				}
				return true
			})
		}
	}
	if files == 0 {
		t.Fatal("no source file read")
	}
}
