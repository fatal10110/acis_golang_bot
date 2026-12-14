package serverpin

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const sharedModule = "github.com/fatal10110/acis_golang/shared"

// pseudoVersion is a pseudo-version of a module that has no tag of its own:
// the commit's time and the first 12 digits of its hash.
var pseudoVersion = regexp.MustCompile(`^v0\.0\.0-[0-9]{14}-([0-9a-f]{12})$`)

// pinError says how the go.mod text mod disagrees with a pin of the shared
// module at commit, "" when it agrees: one requirement of the module, at a
// pseudo-version of commit, and no replacement that would build other code.
func pinError(mod, commit string) string {
	var versions []string
	for _, line := range strings.Split(mod, "\n") {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		for i, field := range fields {
			if strings.Trim(field, `"`) != sharedModule {
				continue
			}
			if strings.Contains(line, "=>") {
				return "go.mod replaces the shared module"
			}
			if i+1 == len(fields) {
				return "go.mod names the shared module without a version"
			}
			versions = append(versions, fields[i+1])
		}
	}
	if len(versions) != 1 {
		return "go.mod does not require the shared module exactly once"
	}
	m := pseudoVersion.FindStringSubmatch(versions[0])
	if m == nil {
		return "go.mod requires " + versions[0] + ", not a pseudo-version of the release's commit"
	}
	if len(commit) != 40 || !strings.HasPrefix(commit, m[1]) {
		return "go.mod requires " + versions[0] + ", the release is at commit " + commit
	}
	return ""
}

func TestPinError(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	const pinned = sharedModule + " v0.0.0-20260102030405-0123456789ab"
	for _, tt := range []struct {
		name, mod string
		agrees    bool
	}{
		{"block", "require (\n\t" + pinned + "\n)\n", true},
		{"single line with a comment", "require " + pinned + " // indirect\n", true},
		{"another commit", "require " + sharedModule + " v0.0.0-20260102030405-ba9876543210\n", false},
		{"nested-module tag", "require " + sharedModule + " v0.2.15\n", false},
		{"not required", "require golang.org/x/sys v0.45.0\n", false},
		{"replaced", "require " + pinned + "\nreplace " + sharedModule + " => ../acis_golang/shared\n", false},
	} {
		if got := pinError(tt.mod, commit); (got == "") != tt.agrees {
			t.Errorf("%s: pinError = %q, want agreement %t", tt.name, got, tt.agrees)
		}
	}
}

// TestGoModPinsRelease checks go.mod requires the shared module at the commit
// of the pinned release.
func TestGoModPinsRelease(t *testing.T) {
	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if got := pinError(string(mod), Commit); got != "" {
		t.Errorf("%s (release %s)", got, Release)
	}
}

// TestHomeDocNamesRelease checks the home run's guide tells the operator the
// release a build expects.
func TestHomeDocNamesRelease(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "home.md"))
	if err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile(`v[0-9]+\.[0-9]+\.[0-9]+`).FindAllString(serverSection(string(doc)), -1)
	if len(named) == 0 {
		t.Fatalf("docs/home.md has no %q paragraph naming a release", serverLead)
	}
	for _, release := range named {
		if release != Release {
			t.Errorf("docs/home.md says a build expects %s, the pinned release is %s", release, Release)
		}
	}
}

// serverLead opens the paragraph of docs/home.md that names the release.
const serverLead = "A bot build expects one server version"

// serverSection is that paragraph, "" when doc has none.
func serverSection(doc string) string {
	_, after, ok := strings.Cut(doc, serverLead)
	if !ok {
		return ""
	}
	paragraph, _, _ := strings.Cut(after, "\n\n")
	return paragraph
}
