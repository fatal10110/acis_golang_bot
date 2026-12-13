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

// TestNoOpcodeCopy: the opcodes are the shared module's, so no file of the
// wire package or of the client declares one of its own (#1140). Frame bytes
// written out in tests stay: they are the check that is not the shared code.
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
				spec, ok := n.(*ast.ValueSpec)
				if !ok {
					return true
				}
				for _, name := range spec.Names {
					if opcodeConstName.MatchString(name.Name) {
						t.Errorf("%s declares %s: use the shared module's opcode package", fset.Position(name.Pos()), name.Name)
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
