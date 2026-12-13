package botwire

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// serverModule is the server's module path. The bot's own module path starts
// with the same text, so only a whole path element counts.
const serverModule = "github.com/fatal10110/acis_golang"

// isForbiddenServerPath reports whether path is server code outside the shared
// module, the only server code the bot may import (docs/plan.md D62).
func isForbiddenServerPath(path string) bool {
	rest, ok := strings.CutPrefix(path, serverModule)
	if !ok || (rest != "" && rest[0] != '/') {
		return false
	}
	return rest != "/shared" && !strings.HasPrefix(rest, "/shared/")
}

func TestIsForbiddenServerPath(t *testing.T) {
	for path, want := range map[string]bool{
		serverModule:                           true,
		serverModule + "/internal/link":        true,
		serverModule + "/sharedstate":          true,
		serverModule + "/shared":               false,
		serverModule + "/shared/wire":          false,
		serverModule + "_bot/internal/botwire": false,
		"golang.org/x/crypto/blowfish":         false,
	} {
		if got := isForbiddenServerPath(path); got != want {
			t.Errorf("isForbiddenServerPath(%q) = %t, want %t", path, got, want)
		}
	}
}

// TestServerImports reads the imports of every Go file of this module, test
// files and files of other platforms included, and the requirements of go.mod.
func TestServerImports(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	files := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// web holds the panel's frontend and its npm packages.
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || path == filepath.Join(root, "web")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		files++
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if isForbiddenServerPath(imported) {
				t.Errorf("%s imports %s; only the server's shared module may be imported", path, imported)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("found no Go files")
	}

	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for n, line := range strings.Split(string(mod), "\n") {
		for _, field := range strings.Fields(line) {
			if isForbiddenServerPath(field) {
				t.Errorf("go.mod:%d names %s; only the server's shared module may be required", n+1, field)
			}
		}
	}
}
