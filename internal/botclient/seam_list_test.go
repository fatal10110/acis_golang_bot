package botclient_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// The seam list (docs/composition.md section 1, BT2): what the test files of
// package botclient export is what a spec may reach past the package's own
// surface, so it is declared in export_<feature>_test.go and the driver and
// nowhere else.

// driverFile is the driver, whose exported names are how a spec drives a bot.
const driverFile = "driver_test.go"

func isSeamFile(name string) bool {
	return strings.HasPrefix(name, "export_") && strings.HasSuffix(name, "_test.go")
}

// seamNames are the names the file src, a test file of package botclient,
// lets the external test package reach: its exported functions, types,
// constants, variables and the exported methods of exported types. A file of
// another package has none, and neither has a test function. A method of an
// unexported type is not one: a spec reaches it only through a seam that
// names the type (FakeClock), which the list holds.
func seamNames(name, src string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	if f.Name.Name != "botclient" {
		return nil, nil
	}
	var names []string
	add := func(id *ast.Ident) {
		if id.IsExported() {
			names = append(names, id.Name)
		}
	}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			switch {
			case d.Recv != nil:
				if t := receiverType(d.Recv.List[0].Type); t.IsExported() && d.Name.IsExported() {
					names = append(names, t.Name+"."+d.Name.Name)
				}
			case !isTestFunc(d.Name.Name):
				add(d.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					add(s.Name)
				case *ast.ValueSpec:
					for _, id := range s.Names {
						add(id)
					}
				}
			}
		}
	}
	return names, nil
}

// receiverType is the name of a method's receiver type.
func receiverType(e ast.Expr) *ast.Ident {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t
		default:
			return ast.NewIdent("_")
		}
	}
}

// isTestFunc reports whether go test takes a function named name for its own.
func isTestFunc(name string) bool {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			r, _ := utf8.DecodeRuneInString(rest)
			return rest == "" || !unicode.IsLower(r)
		}
	}
	return false
}

// TestSeamList fails when a test file of package botclient that is neither a
// seam file nor the driver exports a name, and prints the size of the seam
// list, which every spec PR reports (BT5).
func TestSeamList(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	size, files := 0, 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, "_test.go") || name == driverFile {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		names, err := seamNames(name, string(src))
		switch {
		case err != nil:
			t.Fatal(err)
		case isSeamFile(name):
			t.Logf("%s: %d: %s", name, len(names), strings.Join(names, " "))
			size += len(names)
			files++
		case len(names) > 0:
			t.Errorf("%s exports %s: a name a spec reaches goes in a seam file, export_<feature>_test.go", name, strings.Join(names, ", "))
		}
	}
	if files == 0 {
		t.Fatal("no seam file found")
	}
	t.Logf("seam list: %d names in %d files", size, files)
}

func TestSeamNames(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{"function", "package botclient\nfunc Fixture() {}", []string{"Fixture"}},
		{"type", "package botclient\ntype Fixture = fixture", []string{"Fixture"}},
		{"constants", "package botclient\nconst (\n\tA = 1\n\tb = 2\n\tC = 3\n)", []string{"A", "C"}},
		{"variables", "package botclient\nvar A, b, C = 1, 2, 3", []string{"A", "C"}},
		{"method of an exported type", "package botclient\nfunc (b *Brain) Poke() {}", []string{"Brain.Poke"}},
		{"method of a generic type", "package botclient\nfunc (s Set[K]) Keys() {}", []string{"Set.Keys"}},
		{"named like a test", "package botclient\nfunc Testbed() {}\nfunc Examples() {}", []string{"Testbed", "Examples"}},
		{"unexported names", "package botclient\nfunc helper() {}\ntype fake struct{ Field int }\nfunc (b *Brain) poke() {}", nil},
		{"method of an unexported type", "package botclient\nfunc (f *fake) Send() {}", nil},
		{"test functions", "package botclient\nfunc TestA() {}\nfunc BenchmarkA() {}\nfunc FuzzA() {}\nfunc Example_a() {}", nil},
		{"the external package", "package botclient_test\nfunc Fixture() {}", nil},
	}
	for _, tt := range tests {
		got, err := seamNames(tt.name+"_test.go", tt.src)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%s: seamNames = %q, %v, want %q", tt.name, got, err, tt.want)
		}
	}
}
