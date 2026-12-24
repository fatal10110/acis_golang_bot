package botclient_test

// The specs per brain (docs/composition.md, "What holds for every profile";
// docs/new-brain.md section 2). The present brain plays every TestSpec. The
// new brain plays the specs registered here: the specs whose "Features:" tags
// are kernel and the features the brain has (brain.Tags). A spec of a feature
// the brain lacks is not registered, which is not the same as skipped: it does
// not run for that brain, and the count of skipped tests stays a signal.
//
// The list is open by file: this file lists the kernel's specs, and a feature
// lists its own in spec_brains_<name>_test.go, whose init calls registerSpecs
// (the feature's entry is internal/brain/feature_<name>.go), so no feature
// edits a list another feature edits.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// newBrainSpecs are the specs registered for the new brain, by the function
// itself: the kernel's here, and each feature's by its own file through
// registerSpecs. TestBrainRegistration holds the whole list to the tags.
// Adding a feature to the brain makes it fail until the specs of that feature
// are listed, and a spec listed twice fails it too.
var newBrainSpecs = []func(*testing.T){
	TestSpecKeepalive,
	TestSpecLimitsCatch,
	TestSpecMetricNames,
	TestSpecQueuedEventsComeBeforeAWake,
	TestSpecRuleNames,
	TestSpecSessionLogoutHoldsDecisions,
	TestSpecSessionLogoutRefusedToTheLimit,
	TestSpecSessionLostCarriesCause,
}

// newBrainWaiting are the specs whose tags are all the new brain's but that do not
// run on it yet, each with the reason. TestBrainRegistration subtracts them from
// what is due, and fails on an entry that is registered or not due by its tags, so
// an entry cannot go stale: the lane that fills the missing seam registers the
// spec and takes its entry off.
var newBrainWaiting = map[string]string{
	// The store of the new brain has no valuables hooks yet (docs/new-brain/store.md,
	// "For store-sessions-port", Released valuables): its Valuable, Released,
	// ValuablesLeft, ValuableRows, ValuablesSold and Held are unset, so no
	// released sword reaches a store (#1164).
	"TestSpecStoreValuables":            "the store's valuables hooks are unset",
	"TestSpecStoreValuablesBudget":      "the store's valuables hooks are unset",
	"TestSpecStoreValuablesNotYetOpen":  "the store's valuables hooks are unset",
	"TestSpecStoreValuablesBudgetSpent": "the store's valuables hooks are unset",
	"TestSpecStoreValuablesLootBudget":  "the store's valuables hooks are unset",
	"TestSpecStoreValuablesSold":        "the store's valuables hooks are unset",
}

// registerSpecs adds specs to the list of the new brain: the init of a
// spec_brains_<name>_test.go calls it with the specs of its feature.
func registerSpecs(specs ...func(*testing.T)) {
	newBrainSpecs = append(newBrainSpecs, specs...)
}

// TestRegisterSpecs holds registerSpecs to appending to the list.
func TestRegisterSpecs(t *testing.T) {
	defer func(saved []func(*testing.T)) { newBrainSpecs = saved }(newBrainSpecs)
	n := len(newBrainSpecs)
	registerSpecs(TestSpecKeepalive, TestSpecRuleNames)
	if got := newBrainSpecs[n:]; len(got) != 2 || specName(got[0]) != "TestSpecKeepalive" || specName(got[1]) != "TestSpecRuleNames" {
		t.Errorf("registered %d specs after the kernel's, want the two given in order", len(got))
	}
}

// The registered specs run on the new brain in newBrainParts tests, dealt out
// one by one: CI deals the top-level tests out over as many processes in the
// same way (GOTEST_SHARD in .github/workflows/go.yml), so the parts, declared
// one after another, run in one process each. -run TestNewBrainSpecs/<spec> finds
// a spec in whichever part has it.
const newBrainParts = 6

func TestNewBrainSpecs1(t *testing.T) { runNewBrainSpecs(t) }
func TestNewBrainSpecs2(t *testing.T) { runNewBrainSpecs(t) }
func TestNewBrainSpecs3(t *testing.T) { runNewBrainSpecs(t) }
func TestNewBrainSpecs4(t *testing.T) { runNewBrainSpecs(t) }
func TestNewBrainSpecs5(t *testing.T) { runNewBrainSpecs(t) }
func TestNewBrainSpecs6(t *testing.T) { runNewBrainSpecs(t) }

// TestNewBrainPartsRun holds the tests above to newBrainParts: a part without
// one would leave its specs out of the run.
func TestNewBrainPartsRun(t *testing.T) {
	parts := [newBrainParts]func(*testing.T){
		TestNewBrainSpecs1, TestNewBrainSpecs2, TestNewBrainSpecs3,
		TestNewBrainSpecs4, TestNewBrainSpecs5, TestNewBrainSpecs6,
	}
	for i, part := range parts {
		if want := newBrainRun + strconv.Itoa(i+1); part == nil || specName(part) != want {
			t.Errorf("part %d of %d has no test %s", i+1, newBrainParts, want)
		}
	}
}

// runNewBrainSpecs runs the specs of the part whose number ends the name of
// t, in the order of their names whichever file listed them. A spec finds its
// brain by that name too (newBrainRun).
func runNewBrainSpecs(t *testing.T) {
	part, err := strconv.Atoi(strings.TrimPrefix(t.Name(), newBrainRun))
	if err != nil || part < 1 || part > newBrainParts {
		t.Fatalf("%s names no part from 1 to %d", t.Name(), newBrainParts)
	}
	specs := slices.Clone(newBrainSpecs)
	slices.SortFunc(specs, func(a, b func(*testing.T)) int { return strings.Compare(specName(a), specName(b)) })
	for i := part - 1; i < len(specs); i += newBrainParts {
		t.Run(specName(specs[i]), specs[i])
	}
}

// specName is the name of the spec function f.
func specName(f func(*testing.T)) string {
	name := runtime.FuncForPC(reflect.ValueOf(f).Pointer()).Name()
	return name[strings.LastIndex(name, ".")+1:]
}

// specTags reads the "Features:" line of every TestSpec function of the
// package's test files: the tags of its doc comment, which may run on to a
// second line and end at the period.
func specTags(t *testing.T) map[string][]string {
	t.Helper()
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	tags := map[string][]string{}
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "TestSpec") {
				continue
			}
			tags[fn.Name.Name] = featuresOf(fn.Doc.Text())
		}
	}
	return tags
}

// featuresOf reads the tags of the "Features:" line of a doc comment, nil for
// a comment with none.
func featuresOf(doc string) []string {
	var line string
	lines := strings.Split(doc, "\n")
	for i, l := range lines {
		rest, ok := strings.CutPrefix(l, "Features:")
		if !ok {
			continue
		}
		line = rest
		for !strings.HasSuffix(strings.TrimSpace(line), ".") && i+1 < len(lines) && lines[i+1] != "" {
			i++
			line += " " + lines[i]
		}
		break
	}
	var tags []string
	for _, tag := range strings.Split(strings.TrimSuffix(strings.TrimSpace(line), "."), ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

func TestBrainRegistration(t *testing.T) {
	has := append([]string{"kernel"}, brain.Tags()...)
	var want []string
	due := map[string]bool{}
	for name, tags := range specTags(t) {
		if len(tags) == 0 {
			t.Errorf("%s has no Features line", name)
		}
		if len(tags) != 0 && !slices.ContainsFunc(tags, func(tag string) bool { return !slices.Contains(has, tag) }) {
			due[name] = true
		}
	}
	var got []string
	for _, spec := range newBrainSpecs {
		got = append(got, specName(spec))
	}
	for name, reason := range newBrainWaiting {
		switch {
		case !due[name]:
			t.Errorf("%s waits (%s) but is not due by its tags", name, reason)
		case slices.Contains(got, name):
			t.Errorf("%s waits (%s) but is registered: take it off the waiting list", name, reason)
		default:
			delete(due, name)
		}
	}
	for name := range due {
		want = append(want, name)
	}
	slices.Sort(want)
	slices.Sort(got)
	if dup := slices.Compact(slices.Clone(got)); len(dup) != len(got) {
		t.Errorf("a spec is registered twice for the new brain: %q", got)
	}
	if !slices.Equal(got, want) {
		t.Errorf("registered for the new brain %q, the tags of its features (%q) give %q", got, has, want)
	}
}

// TestFeaturesLine holds the reader of the tags to the forms the specs use.
func TestFeaturesLine(t *testing.T) {
	for _, tt := range []struct {
		doc  string
		want []string
	}{
		{"Features: kernel.\n\nText.", []string{"kernel"}},
		{"Features: kernel, pvp.\n", []string{"kernel", "pvp"}},
		{"Text.\n\nFeatures: a, b,\nc.\n\nMore.", []string{"a", "b", "c"}},
		{"No tags.", nil},
	} {
		if got := featuresOf(tt.doc); !slices.Equal(got, tt.want) {
			t.Errorf("featuresOf(%q) = %q, want %q", tt.doc, got, tt.want)
		}
	}
}
