package botclient_test

// The analyzer of who reaches into whom (docs/composition.md section 8, ME1):
// it type-checks package botclient and writes docs/brain-crossings.md, the
// crossings between the present brain's features and the surface a brain in a
// package of its own would need exported. Both are measurements: nothing here
// enforces them, and the file is compared with nothing.

import (
	"bufio"
	"cmp"
	"flag"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var updateCrossings = flag.Bool("update-brain-crossings", false,
	"regenerate docs/brain-crossings.md from the package's sources")

const (
	crossingMapFile = "testdata/crossing_features.txt"
	crossingDoc     = "../../docs/brain-crossings.md"

	coreFeature   = "core"
	kernelFeature = "kernel"
	brainType     = "Brain"
)

// TestBrainCrossings regenerates the tables. Without the flag there is
// nothing to do: the tables enforce nothing.
func TestBrainCrossings(t *testing.T) {
	if !*updateCrossings {
		t.Skip("a measurement: regenerate it with -update-brain-crossings")
	}
	rules := readCrossingRules(t, crossingMapFile)
	ctx := build.Default
	ctx.GOOS = "linux" // one set of the files behind build constraints
	dir, err := ctx.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range dir.GoFiles {
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	got, err := analyzeCrossings(fset, importer.ForCompiler(fset, "source", nil), files, rules)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.FromSlash(crossingDoc), []byte(got.render()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// crossingRules are the map file: which feature a file belongs to and which
// types declared outside the core files are kept.
type crossingRules struct {
	files []struct{ feature, pattern string }
	kept  map[string]bool
}

func parseCrossingRules(src string) (crossingRules, error) {
	r := crossingRules{kept: map[string]bool{}}
	for s := bufio.NewScanner(strings.NewReader(src)); s.Scan(); {
		f := strings.Fields(s.Text())
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		var feature string
		switch {
		case f[0] == "kept":
			for _, name := range f[1:] {
				r.kept[name] = true
			}
			continue
		case f[0] == coreFeature:
			feature, f = coreFeature, f[1:]
		case f[0] == "feature" && len(f) > 2:
			feature, f = f[1], f[2:]
		default:
			return r, fmt.Errorf("crossing map: bad line %q", s.Text())
		}
		for _, pattern := range f {
			if _, err := path.Match(pattern, ""); err != nil {
				return r, fmt.Errorf("crossing map: %q: %w", pattern, err)
			}
			r.files = append(r.files, struct{ feature, pattern string }{feature, pattern})
		}
	}
	return r, nil
}

func readCrossingRules(t *testing.T, name string) crossingRules {
	t.Helper()
	src, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	r, err := parseCrossingRules(string(src))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// feature is the feature of the file name.
func (r crossingRules) feature(name string) string {
	for _, f := range r.files {
		if ok, _ := path.Match(f.pattern, name); ok {
			return f.feature
		}
	}
	stem, _, _ := strings.Cut(strings.TrimSuffix(name, ".go"), "_")
	return stem
}

// touches counts the selection sites of one thing.
type touches struct{ reads, writes, calls int }

func (t *touches) add(m accessMode) {
	switch m {
	case accessWrite:
		t.writes++
	case accessCall:
		t.calls++
	default:
		t.reads++
	}
}

type accessMode int

const (
	accessRead accessMode = iota
	accessWrite
	accessCall
)

type featurePair struct{ from, to string }

// surfaceName is an unexported name of kept code: a member of the type owner,
// or a package-level name when owner is empty.
type surfaceName struct{ owner, name, kind string }

type surfaceUse struct {
	touches
	features map[string]bool
}

type brainField struct {
	holds    string // the field's type
	features map[string]*touches
}

type crossingReport struct {
	// pairs: what the files of one feature select of another's, by name.
	pairs map[featurePair]map[string]*touches
	// fields: Brain's own fields by name, with who touches each.
	fields  map[string]*brainField
	surface map[surfaceName]*surfaceUse
	files   map[string][]string // feature -> its files
}

// crossingAnalysis is one walk over the type-checked package.
type crossingAnalysis struct {
	crossingReport
	fset  *token.FileSet
	rules crossingRules
	pkg   *types.Package
	info  *types.Info
	// kept are the kept named types, fieldOf the named type declaring a field.
	kept    map[*types.TypeName]bool
	fieldOf map[*types.Var]*types.TypeName
}

// analyzeCrossings type-checks files as one package and measures it.
func analyzeCrossings(fset *token.FileSet, imp types.Importer, files []*ast.File, rules crossingRules) (crossingReport, error) {
	a := &crossingAnalysis{
		crossingReport: crossingReport{
			pairs:   map[featurePair]map[string]*touches{},
			fields:  map[string]*brainField{},
			surface: map[surfaceName]*surfaceUse{},
			files:   map[string][]string{},
		},
		fset:    fset,
		rules:   rules,
		kept:    map[*types.TypeName]bool{},
		fieldOf: map[*types.Var]*types.TypeName{},
		info: &types.Info{
			Types: map[ast.Expr]types.TypeAndValue{},
			Defs:  map[*ast.Ident]types.Object{},
			Uses:  map[*ast.Ident]types.Object{},
		},
	}
	pkg, err := (&types.Config{Importer: imp}).Check("botclient", fset, files, a.info)
	if err != nil {
		return a.crossingReport, fmt.Errorf("type-check: %w", err)
	}
	a.pkg = pkg
	a.declareTypes()
	for _, f := range files {
		name := a.fileOf(f.Pos())
		feature := rules.feature(name)
		a.files[feature] = append(a.files[feature], name)
		for _, decl := range f.Decls {
			if a.brainCode(decl, feature) {
				a.walk(decl, feature)
			}
		}
	}
	return a.crossingReport, nil
}

func (a *crossingAnalysis) fileOf(pos token.Pos) string {
	return filepath.Base(a.fset.Position(pos).Filename)
}

func (a *crossingAnalysis) featureOf(obj types.Object) string {
	return a.rules.feature(a.fileOf(obj.Pos()))
}

// declareTypes records the owner of every field and which types are kept: the
// types of the core files, the ones the map lists, and every type a kept type
// shows in an exported field (a persona's policies, a status's parts).
func (a *crossingAnalysis) declareTypes() {
	var queue []*types.TypeName
	keep := func(t *types.TypeName) {
		if t.Pkg() == a.pkg && t.Name() != brainType && !a.kept[t] {
			a.kept[t] = true
			queue = append(queue, t)
		}
	}
	scope := a.pkg.Scope()
	for _, name := range scope.Names() {
		t, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || t.IsAlias() {
			continue
		}
		a.declareFields(t, t.Type().Underlying())
		if a.rules.kept[name] || a.featureOf(t) == coreFeature {
			keep(t)
		}
	}
	for len(queue) > 0 {
		t := queue[0]
		queue = queue[1:]
		if s, ok := t.Type().Underlying().(*types.Struct); ok {
			for f := range s.Fields() {
				if f.Exported() {
					namedIn(f.Type(), func(n *types.Named) { keep(n.Obj()) })
				}
			}
		}
	}
}

// declareFields records t as the owner of the fields of typ, the fields of the
// unnamed structs inside it included.
func (a *crossingAnalysis) declareFields(t *types.TypeName, typ types.Type) {
	switch u := typ.(type) {
	case *types.Struct:
		for f := range u.Fields() {
			a.fieldOf[f] = t
			a.declareFields(t, f.Type())
		}
	case *types.Pointer:
		a.declareFields(t, u.Elem())
	case *types.Slice:
		a.declareFields(t, u.Elem())
	case *types.Array:
		a.declareFields(t, u.Elem())
	case *types.Map:
		a.declareFields(t, u.Key())
		a.declareFields(t, u.Elem())
	}
}

// namedIn calls found for every named type typ is made of.
func namedIn(typ types.Type, found func(*types.Named)) {
	switch u := typ.(type) {
	case *types.Named:
		found(u.Origin())
		for t := range u.TypeArgs().Types() {
			namedIn(t, found)
		}
	case *types.Pointer:
		namedIn(u.Elem(), found)
	case *types.Slice:
		namedIn(u.Elem(), found)
	case *types.Array:
		namedIn(u.Elem(), found)
	case *types.Chan:
		namedIn(u.Elem(), found)
	case *types.Map:
		namedIn(u.Key(), found)
		namedIn(u.Elem(), found)
	}
}

// receiverName is the named type of the method f, nil for a method of an
// unnamed interface.
func receiverName(f *types.Func) *types.TypeName {
	recv := f.Signature().Recv().Type()
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	if n, ok := recv.(*types.Named); ok {
		return n.Origin().Obj()
	}
	return nil
}

// brainCode reports whether decl, in a file of feature, is code a new brain
// replaces: a method of Brain, or anything outside the core files that is not
// a kept type or a method of one.
func (a *crossingAnalysis) brainCode(decl ast.Decl, feature string) bool {
	if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv != nil {
		t := receiverName(a.info.Defs[fd.Name].(*types.Func))
		if t != nil && t.Name() == brainType {
			return true
		}
		return feature != coreFeature && !a.kept[t]
	}
	return feature != coreFeature
}

// walk counts what decl, brain code in a file of feature from, selects.
func (a *crossingAnalysis) walk(decl ast.Decl, from string) {
	written := map[*ast.Ident]bool{}
	ast.Inspect(decl, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.TypeSpec: // a kept type's own declaration is not brain code
			t, ok := a.info.Defs[s.Name].(*types.TypeName)
			return !ok || !a.kept[t]
		case *ast.AssignStmt:
			for _, lhs := range s.Lhs {
				a.markWritten(lhs, written)
			}
		case *ast.IncDecStmt:
			a.markWritten(s.X, written)
		case *ast.RangeStmt:
			if s.Tok == token.ASSIGN {
				a.markWritten(s.Key, written)
				a.markWritten(s.Value, written)
			}
		case *ast.UnaryExpr:
			if s.Op == token.AND { // whoever holds the address may write
				a.markWritten(s.X, written)
			}
		case *ast.CallExpr:
			if id, ok := s.Fun.(*ast.Ident); ok && len(s.Args) > 0 {
				if b, ok := a.info.Uses[id].(*types.Builtin); ok && (b.Name() == "delete" || b.Name() == "clear") {
					a.markWritten(s.Args[0], written)
				}
			}
		case *ast.CompositeLit:
			a.literal(s, from, written)
		case *ast.Ident:
			if obj := a.info.Uses[s]; obj != nil && obj.Pkg() == a.pkg {
				mode := accessRead
				if written[s] {
					mode = accessWrite
				}
				a.use(obj, from, mode)
			}
		}
		return true
	})
}

// markWritten marks the field names an assignment to e writes: the field
// itself, and every field that holds it by value or as a container.
func (a *crossingAnalysis) markWritten(e ast.Expr, written map[*ast.Ident]bool) {
	switch x := e.(type) {
	case *ast.Ident:
		written[x] = true
	case *ast.ParenExpr:
		a.markWritten(x.X, written)
	case *ast.IndexExpr:
		a.markWritten(x.X, written)
	case *ast.SelectorExpr:
		written[x.Sel] = true
		if t := a.info.TypeOf(x.X); t != nil {
			if _, ok := t.Underlying().(*types.Struct); ok {
				a.markWritten(x.X, written)
			}
		}
	}
}

// literal marks the fields a struct literal writes: its keys, or every field
// of one without keys. The keys of a map or array literal are reads.
func (a *crossingAnalysis) literal(lit *ast.CompositeLit, from string, written map[*ast.Ident]bool) {
	t := a.info.TypeOf(lit)
	if p, ok := t.Underlying().(*types.Pointer); ok { // an elided &T
		t = p.Elem()
	}
	s, ok := t.Underlying().(*types.Struct)
	if !ok || len(lit.Elts) == 0 {
		return
	}
	if _, keyed := lit.Elts[0].(*ast.KeyValueExpr); keyed {
		for _, elt := range lit.Elts {
			if id, ok := elt.(*ast.KeyValueExpr).Key.(*ast.Ident); ok {
				written[id] = true
			}
		}
		return
	}
	for f := range s.Fields() {
		if f.Pkg() == a.pkg {
			a.use(f, from, accessWrite)
		}
	}
}

// use counts one selection of obj, a name of the package, from brain code of
// the feature from.
func (a *crossingAnalysis) use(obj types.Object, from string, mode accessMode) {
	switch o := obj.(type) {
	case *types.Var:
		switch {
		case o.IsField():
			a.useField(o.Origin(), from, mode)
		case o.Parent() == a.pkg.Scope():
			a.packageName(o, "var", from, mode)
		}
	case *types.Func:
		o = o.Origin()
		if o.Signature().Recv() == nil {
			a.packageName(o, "func", from, mode)
			if takesBrain(o) {
				a.cross(from, a.featureOf(o), o.Name(), accessCall)
			}
			return
		}
		t := receiverName(o)
		switch {
		case t == nil:
		case a.kept[t]:
			a.need(surfaceName{t.Name(), o.Name(), "method"}, from, accessCall)
		default:
			a.cross(from, a.featureOf(o), t.Name()+"."+o.Name(), accessCall)
		}
	case *types.TypeName:
		if o.Parent() == a.pkg.Scope() && a.kept[o] {
			a.need(surfaceName{o.Name(), o.Name(), "type"}, from, mode)
		}
	case *types.Const:
		if o.Parent() == a.pkg.Scope() {
			a.packageName(o, "const", from, mode)
		}
	}
}

func (a *crossingAnalysis) useField(f *types.Var, from string, mode accessMode) {
	t := a.fieldOf[f]
	switch {
	case t == nil: // a field of a type local to a function
	case t.Name() == brainType:
		field := a.fields[f.Name()]
		if field == nil {
			field = &brainField{
				holds:    types.TypeString(f.Type(), types.RelativeTo(a.pkg)),
				features: map[string]*touches{},
			}
			a.fields[f.Name()] = field
		}
		if field.features[from] == nil {
			field.features[from] = &touches{}
		}
		field.features[from].add(mode)
	case a.kept[t]:
		a.need(surfaceName{t.Name(), f.Name(), "field"}, from, mode)
	default:
		a.cross(from, a.featureOf(t), t.Name()+"."+f.Name(), mode)
	}
}

// packageName records a package-level name: one of a kept type (a constant of
// it), or one a core file declares.
func (a *crossingAnalysis) packageName(o types.Object, kind, from string, mode accessMode) {
	owner := ""
	if n, ok := o.Type().(*types.Named); ok && kind == "const" && a.kept[n.Obj()] {
		owner = n.Obj().Name()
	} else if a.featureOf(o) != coreFeature {
		return
	}
	a.need(surfaceName{owner, o.Name(), kind}, from, mode)
}

func (a *crossingAnalysis) need(n surfaceName, from string, mode accessMode) {
	if ast.IsExported(n.name) || n.name == "_" {
		return
	}
	u := a.surface[n]
	if u == nil {
		u = &surfaceUse{features: map[string]bool{}}
		a.surface[n] = u
	}
	u.add(mode)
	u.features[from] = true
}

func (a *crossingAnalysis) cross(from, to, name string, mode accessMode) {
	if from == to || from == coreFeature || to == coreFeature {
		return
	}
	p := featurePair{from, to}
	if a.pairs[p] == nil {
		a.pairs[p] = map[string]*touches{}
	}
	if a.pairs[p][name] == nil {
		a.pairs[p][name] = &touches{}
	}
	a.pairs[p][name].add(mode)
}

// takesBrain reports whether the function f takes a *Brain: a method of the
// brain written as a function.
func takesBrain(f *types.Func) bool {
	for p := range f.Signature().Params().Variables() {
		if ptr, ok := p.Type().(*types.Pointer); ok {
			if n, ok := ptr.Elem().(*types.Named); ok && n.Obj().Name() == brainType {
				return true
			}
		}
	}
	return false
}

// callGraph is, for each feature, the features it calls, the kernel left out.
func (r crossingReport) callGraph() map[string][]string {
	g := map[string][]string{}
	for p, names := range r.pairs {
		if p.from == kernelFeature || p.to == kernelFeature {
			continue
		}
		for _, t := range names {
			if t.calls > 0 {
				g[p.from] = append(g[p.from], p.to)
				break
			}
		}
	}
	for _, to := range g {
		slices.Sort(to)
	}
	return g
}

// cycleGroups are the strongly connected components of g with more than one
// feature: within one, every call lies on a cycle.
func cycleGroups(g map[string][]string) [][]string {
	reach := map[string]map[string]bool{}
	for from := range g {
		seen := map[string]bool{}
		for stack := slices.Clone(g[from]); len(stack) > 0; {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if !seen[n] {
				seen[n] = true
				stack = append(stack, g[n]...)
			}
		}
		reach[from] = seen
	}
	var groups [][]string
	grouped := map[string]bool{}
	for _, a := range slices.Sorted(maps.Keys(g)) {
		if grouped[a] {
			continue
		}
		group := []string{a}
		for _, b := range slices.Sorted(maps.Keys(reach[a])) {
			if b != a && reach[b][a] {
				group = append(group, b)
				grouped[b] = true
			}
		}
		if len(group) > 1 {
			slices.Sort(group)
			groups = append(groups, group)
		}
	}
	return groups
}

// chordlessCycles are the cycles of g with no call between two of their
// features but the cycle's own, each from its first feature by name. The
// features of any cycle of g include those of one of these.
func chordlessCycles(g map[string][]string) [][]string {
	var cycles [][]string
	calls := func(a, b string) bool { return slices.Contains(g[a], b) }
	var walk func(path []string)
	walk = func(path []string) {
		last := path[len(path)-1]
	next:
		for _, n := range g[last] {
			if n <= path[0] || slices.Contains(path, n) {
				continue
			}
			// n may neither be called by an earlier feature of the path nor
			// call one, but the first: that call would close the cycle here.
			for i, p := range path[:len(path)-1] {
				if calls(p, n) || (i > 0 && calls(n, p)) {
					continue next
				}
			}
			if calls(n, last) && len(path) > 1 {
				continue
			}
			extended := append(slices.Clone(path), n)
			if calls(n, path[0]) {
				cycles = append(cycles, extended)
				continue
			}
			walk(extended)
		}
	}
	for _, start := range slices.Sorted(maps.Keys(g)) {
		walk([]string{start})
	}
	slices.SortFunc(cycles, func(a, b []string) int {
		return cmp.Or(cmp.Compare(len(a), len(b)), slices.Compare(a, b))
	})
	return cycles
}

const crossingIntro = `# Brain crossings

Generated: do not edit. Regenerate with

    go test ./internal/botclient -run TestBrainCrossings -update-brain-crossings

The two tables of ME1 (docs/composition.md section 8, #1131), measured on the
non-test files of ` + "`internal/botclient`" + ` by ` + "`crossings_test.go`" + `. A feature
below is a package of the new brain (docs/new-brain.md section 1). Which file is
which one, which part of a file it is not measured apart from, and which types
are kept, is ` + "`internal/botclient/testdata/crossing_features.txt`" + `. They are
measurements and enforce nothing.

Brain code is every method of ` + "`Brain`" + ` and, outside the core files, everything
that is not a kept type or a method of one. A count is of places in the source.
A write is an assignment to the field or into what it holds, a key of a
composite literal, or the taking of its address. A call is a method named,
called or not, or a function that takes a ` + "`*Brain`" + `. An owner is the feature of
the file that declares the field's struct, the method or the function.
`

// render is the report as docs/brain-crossings.md.
func (r crossingReport) render() string {
	var b strings.Builder
	b.WriteString(crossingIntro)

	b.WriteString("\n## Crossings\n\nWhat the files of one feature (from) select of another's (to), " +
		"`Brain`'s own fields apart.\nEach name has its count: r read, w write, c call.\n\n" +
		"| from | to | reads | writes | calls | names |\n| --- | --- | ---: | ---: | ---: | --- |\n")
	pairs := slices.SortedFunc(maps.Keys(r.pairs), func(x, y featurePair) int {
		return cmp.Or(cmp.Compare(x.from, y.from), cmp.Compare(x.to, y.to))
	})
	for _, p := range pairs {
		var sum touches
		var names []string
		for _, name := range slices.Sorted(maps.Keys(r.pairs[p])) {
			t := r.pairs[p][name]
			sum.reads, sum.writes, sum.calls = sum.reads+t.reads, sum.writes+t.writes, sum.calls+t.calls
			names = append(names, "`"+name+"` "+t.String())
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %d | %d | %s |\n",
			p.from, p.to, sum.reads, sum.writes, sum.calls, strings.Join(names, ", "))
	}

	r.renderCycles(&b)

	b.WriteString("\n## Brain fields more than one feature touches\n\nThe kernel is shown and not counted " +
		"among the features. A field that holds a struct of\none feature also shows in the crossings, " +
		"field by field.\n\n| field | holds | features | by feature |\n| --- | --- | ---: | --- |\n")
	for _, name := range slices.Sorted(maps.Keys(r.fields)) {
		f := r.fields[name]
		var by []string
		n := 0
		for _, feature := range slices.Sorted(maps.Keys(f.features)) {
			if feature != kernelFeature {
				n++
			}
			by = append(by, feature+" "+f.features[feature].String())
		}
		if n > 1 {
			fmt.Fprintf(&b, "| `%s` | `%s` | %d | %s |\n", name, f.holds, n, strings.Join(by, ", "))
		}
	}

	r.renderSurface(&b)

	b.WriteString("\n## Files by feature\n\n| feature | files |\n| --- | --- |\n")
	for _, feature := range slices.Sorted(maps.Keys(r.files)) {
		files := slices.Sorted(slices.Values(r.files[feature]))
		fmt.Fprintf(&b, "| %s | %s |\n", feature, strings.Join(files, " "))
	}
	return b.String()
}

func (t touches) String() string {
	var s []string
	for _, c := range []struct {
		n    int
		mark string
	}{{t.reads, "r"}, {t.writes, "w"}, {t.calls, "c"}} {
		if c.n > 0 {
			s = append(s, fmt.Sprintf("%s%d", c.mark, c.n))
		}
	}
	return strings.Join(s, " ")
}

func (r crossingReport) renderCycles(b *strings.Builder) {
	g := r.callGraph()
	b.WriteString("\n## Cycles of calls between features\n\nThe graph of the calls above, the kernel left out: " +
		"every feature calls it and it calls\nevery feature.\n\n### Groups\n\nWithin a group each feature " +
		"reaches every other through calls.\n\n")
	for _, group := range cycleGroups(g) {
		fmt.Fprintf(b, "- %d features: %s\n", len(group), strings.Join(group, ", "))
	}
	cycles := chordlessCycles(g)
	fmt.Fprintf(b, "\n### Cycles\n\nThe %d cycles with no call between two of their features but the cycle's own. "+
		"Every\nother cycle runs through all the features of one of these, and more. The names behind each\n"+
		"call are in the crossings. Breaking a call of one can leave a\n"+
		"longer cycle that it cut short.\n\n", len(cycles))
	for _, c := range cycles {
		fmt.Fprintf(b, "- %s > %s\n", strings.Join(c, " > "), c[0])
	}
}

func (r crossingReport) renderSurface(b *strings.Builder) {
	names := slices.SortedFunc(maps.Keys(r.surface), func(x, y surfaceName) int {
		return cmp.Or(cmp.Compare(x.owner, y.owner), cmp.Compare(x.name, y.name), cmp.Compare(x.kind, y.kind))
	})
	perOwner := map[string]int{}
	for _, n := range names {
		perOwner[n.owner]++
	}
	title := func(owner string) string {
		if owner == "" {
			return "(package level, core files)"
		}
		return "`" + owner + "`"
	}
	fmt.Fprintf(b, "\n## Surface\n\nThe %d unexported names of kept code that brain code uses: what a brain "+
		"in a package of its\nown needs exported (#1151).\n\n| kept type | names |\n| --- | ---: |\n", len(names))
	for _, owner := range slices.Sorted(maps.Keys(perOwner)) {
		fmt.Fprintf(b, "| %s | %d |\n", title(owner), perOwner[owner])
	}
	b.WriteString("\n| kept type | name | kind | uses | features |\n| --- | --- | --- | --- | --- |\n")
	for _, n := range names {
		u := r.surface[n]
		fmt.Fprintf(b, "| %s | `%s` | %s | %s | %s |\n", title(n.owner), n.name, n.kind, u.touches,
			strings.Join(slices.Sorted(maps.Keys(u.features)), " "))
	}
}
