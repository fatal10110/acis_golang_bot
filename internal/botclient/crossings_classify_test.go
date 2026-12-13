package botclient_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"testing"
)

// A package the classifier is checked on: a kept world, the brain and the
// files of two features.
var crossingSample = map[string]string{
	"world.go": `package botclient
type World struct{ seen map[int]bool; Name string }
func (w *World) look(id int) bool { return w.seen[id] }
type kind int
const attack kind = 1
type Action struct{ kind kind; object int }
func helper() {}
`,
	"brain.go": `package botclient
type Brain struct {
	world *World
	a     aState
	shared, mine, owned int
	held  map[int]bool
}
func (b *Brain) tick() { b.aStep(); b.bStep(); b.shared++ }
`,
	"a.go": `package botclient
type aState struct{ n int; list []int; by map[kind]int; in aInner; ptr *aInner }
type aInner struct{ v int }
func (b *Brain) aStep() Action {
	b.mine = 1
	b.bStep()
	return Action{kind: attack}
}
`,
	"b_x.go": `package botclient
func (b *Brain) bStep() {
	_ = b.a.n + b.shared + b.owned
	b.a.list[0] = 1
	b.a.in.v = 2
	b.a.ptr.v = 3
	delete(b.a.by, attack)
	delete(b.held, 1)
	_ = &b.a.n
	_ = map[kind]int{attack: 1}
	_ = Action{attack, 2}
	_ = b.world.look(len(b.world.seen))
	step := b.aStep
	step()
	bHelper(b)
	helper()
}
func bHelper(b *Brain) {}
`,
}

func TestCrossingClassifier(t *testing.T) {
	rules, err := parseCrossingRules("core world.go\nfeature kernel brain.go\nkept Action\n")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range slices.Sorted(maps.Keys(crossingSample)) {
		f, err := parser.ParseFile(fset, name, crossingSample[name], parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	got, err := analyzeCrossings(fset, nil, files, rules)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("crossings", func(t *testing.T) {
		tests := []struct {
			from, to, name string
			want           touches
		}{
			{"b", "a", "aState.n", touches{reads: 1, writes: 1}},
			{"b", "a", "aState.list", touches{writes: 1}},
			{"b", "a", "aState.in", touches{writes: 1}},
			{"b", "a", "aInner.v", touches{writes: 2}},
			{"b", "a", "aState.ptr", touches{reads: 1}},
			{"b", "a", "aState.by", touches{writes: 1}},
			{"b", "a", "Brain.aStep", touches{calls: 1}},
			{"a", "b", "Brain.bStep", touches{calls: 1}},
		}
		for _, tt := range tests {
			var have touches
			if p := got.pairs[featurePair{tt.from, tt.to}][tt.name]; p != nil {
				have = *p
			}
			if have != tt.want {
				t.Errorf("%s to %s, %s = %+v, want %+v", tt.from, tt.to, tt.name, have, tt.want)
			}
		}
		if _, ok := got.pairs[featurePair{"b", "b"}]; ok {
			t.Error("a feature crosses into itself")
		}
	})

	t.Run("brain fields", func(t *testing.T) {
		tests := []struct {
			field, feature string
			want           touches
		}{
			{"shared", "kernel", touches{writes: 1}},
			{"shared", "b", touches{reads: 1}},
			{"mine", "a", touches{writes: 1}},
			// a.n, the address of it, a.list, a.in and a.ptr, of which the
			// pointer's target and the read alone leave a unwritten.
			{"a", "b", touches{reads: 2, writes: 4}},
			{"held", "b", touches{writes: 1}},
		}
		for _, tt := range tests {
			var have touches
			if f := got.fields[tt.field]; f != nil && f.features[tt.feature] != nil {
				have = *f.features[tt.feature]
			}
			if have != tt.want {
				t.Errorf("Brain.%s from %s = %+v, want %+v", tt.field, tt.feature, have, tt.want)
			}
		}
	})

	t.Run("surface", func(t *testing.T) {
		tests := []struct {
			name surfaceName
			want touches
		}{
			{surfaceName{"World", "look", "method"}, touches{calls: 1}},
			{surfaceName{"World", "seen", "field"}, touches{reads: 1}},
			{surfaceName{"Action", "kind", "field"}, touches{writes: 2}},
			{surfaceName{"Action", "object", "field"}, touches{writes: 1}},
			{surfaceName{"kind", "attack", "const"}, touches{reads: 4}},
			{surfaceName{"", "helper", "func"}, touches{reads: 1}},
		}
		for _, tt := range tests {
			var have touches
			if u := got.surface[tt.name]; u != nil {
				have = u.touches
			}
			if have != tt.want {
				t.Errorf("surface %+v = %+v, want %+v", tt.name, have, tt.want)
			}
		}
		for n := range got.surface {
			if n.name == "bHelper" || n.name == "aState" || n.owner == "Brain" {
				t.Errorf("surface has the brain's own %+v", n)
			}
		}
	})

	if first, second := got.render(), got.render(); first != second {
		t.Error("two renders of one report differ")
	}
}

func TestCrossingCycles(t *testing.T) {
	tests := []struct {
		name           string
		calls          map[string][]string
		groups, cycles [][]string
	}{
		{name: "none", calls: map[string][]string{"a": {"b", "c"}, "b": {"c"}}},
		{
			name:   "a pair and a ring through it",
			calls:  map[string][]string{"a": {"b"}, "b": {"a", "c"}, "c": {"a"}, "d": {"a"}},
			groups: [][]string{{"a", "b", "c"}},
			cycles: [][]string{{"a", "b"}},
		},
		{
			name:   "a pair cuts the ring short",
			calls:  map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"a", "b"}},
			groups: [][]string{{"a", "b", "c"}},
			cycles: [][]string{{"b", "c"}},
		},
		{
			name:   "a chord cuts the ring short",
			calls:  map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"d", "a"}, "d": {"a"}},
			groups: [][]string{{"a", "b", "c", "d"}},
			cycles: [][]string{{"a", "b", "c"}},
		},
		{
			name:   "two groups",
			calls:  map[string][]string{"a": {"b"}, "b": {"a", "c"}, "c": {"d"}, "d": {"c"}},
			groups: [][]string{{"a", "b"}, {"c", "d"}},
			cycles: [][]string{{"a", "b"}, {"c", "d"}},
		},
	}
	equal := func(a, b [][]string) bool { return slices.EqualFunc(a, b, slices.Equal) }
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cycleGroups(tt.calls); !equal(got, tt.groups) {
				t.Errorf("groups = %v, want %v", got, tt.groups)
			}
			if got := chordlessCycles(tt.calls); !equal(got, tt.cycles) {
				t.Errorf("cycles = %v, want %v", got, tt.cycles)
			}
		})
	}
}
