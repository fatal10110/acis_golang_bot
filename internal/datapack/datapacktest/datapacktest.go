// Package datapacktest lets the tests of one binary read the shipped datapack
// once and share what they read. Only tests import it.
//
// A shared value is read only: a test that has to write one loads its own.
// The tests of a package run one after another, so the race detector does not
// see a write, and the tests after it would read what it left. Main looks for
// one instead: it fails the binary when a shared value is not what its load
// returned.
package datapacktest

import (
	"fmt"
	"hash/maphash"
	"math"
	"os"
	"reflect"
	"sync"
	"testing"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
)

// shared are the values Once made, for Main. Once runs in the declarations of
// package variables, one at a time.
var shared []func() error

// Once returns load's result, loading on the first call: sync.OnceValues for a
// value Main checks. name names it in Main's report. It is for a package
// variable.
func Once[T any](name string, load func() (T, error)) func() (T, error) {
	get, unchanged := once(name, load)
	shared = append(shared, unchanged)
	return get
}

// Main runs the tests of m for a TestMain, then exits, with a failure when a
// test or the code it drove wrote a value of Once.
func Main(m *testing.M) {
	code := m.Run()
	for _, unchanged := range shared {
		if err := unchanged(); err != nil {
			fmt.Println("FAIL:", err)
			code = 1
		}
	}
	os.Exit(code)
}

// once is Once with the check apart: unchanged reports a value that no longer
// is what load returned. It is nil for a value nothing read or a failed load.
// unchanged is called after the calls of get.
func once[T any](name string, load func() (T, error)) (get func() (T, error), unchanged func() error) {
	var (
		do     sync.Once
		v      T
		err    error
		loaded bool
		sum    uint64
	)
	seed := maphash.MakeSeed()
	get = func() (T, error) {
		do.Do(func() {
			if v, err = load(); err == nil {
				loaded, sum = true, fingerprint(seed, v)
			}
		})
		return v, err
	}
	unchanged = func() error {
		if loaded && fingerprint(seed, v) != sum {
			return fmt.Errorf("a test wrote the %s, which the binary's tests share: it must load its own copy (-run finds which)", name)
		}
		return nil
	}
	return get, unchanged
}

// pageCache is the datapack's html page cache, which fills as pages are read:
// the one part of a Datapack that changes after it is loaded.
var pageCache = reflect.TypeFor[sharedxml.HTML]()

// fingerprint hashes everything v reaches, unexported fields too: what
// pointers, slices, maps and interfaces hold, but not the page cache. Equal
// values hash alike for one seed, whatever the order their maps range in.
func fingerprint(seed maphash.Seed, v any) uint64 {
	w := walker{seed: seed, open: make(map[uintptr]bool)}
	return w.sum(reflect.ValueOf(v))
}

// walker hashes one value. open holds the pointers on the way to the value in
// hand, so a cycle ends.
type walker struct {
	seed maphash.Seed
	open map[uintptr]bool
}

func (w *walker) sum(values ...reflect.Value) uint64 {
	var h maphash.Hash
	h.SetSeed(w.seed)
	for _, v := range values {
		w.write(&h, v)
	}
	return h.Sum64()
}

func (w *walker) write(h *maphash.Hash, v reflect.Value) {
	switch v.Kind() {
	case reflect.Bool:
		maphash.WriteComparable(h, v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		maphash.WriteComparable(h, v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		maphash.WriteComparable(h, v.Uint())
	case reflect.Float32, reflect.Float64:
		maphash.WriteComparable(h, math.Float64bits(v.Float()))
	case reflect.Complex64, reflect.Complex128:
		c := v.Complex()
		maphash.WriteComparable(h, [2]uint64{math.Float64bits(real(c)), math.Float64bits(imag(c))})
	case reflect.String:
		maphash.WriteComparable(h, v.Len())
		h.WriteString(v.String())
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
		maphash.WriteComparable(h, v.Pointer())
	case reflect.Array:
		for i := range v.Len() {
			w.write(h, v.Index(i))
		}
	case reflect.Struct:
		if v.Type() == pageCache {
			return
		}
		for i := range v.NumField() {
			w.write(h, v.Field(i))
		}
	case reflect.Slice:
		maphash.WriteComparable(h, v.IsNil())
		maphash.WriteComparable(h, v.Len())
		for i := range v.Len() {
			w.write(h, v.Index(i))
		}
	case reflect.Map:
		maphash.WriteComparable(h, v.IsNil())
		maphash.WriteComparable(h, v.Len())
		// The entries' sums add up: a map has no order of its own.
		var entries uint64
		for it := v.MapRange(); it.Next(); {
			entries += w.sum(it.Key(), it.Value())
		}
		maphash.WriteComparable(h, entries)
	case reflect.Interface:
		maphash.WriteComparable(h, v.IsNil())
		if !v.IsNil() {
			h.WriteString(v.Elem().Type().String())
			w.write(h, v.Elem())
		}
	case reflect.Pointer:
		p := v.Pointer()
		maphash.WriteComparable(h, p == 0)
		if p == 0 || w.open[p] {
			return
		}
		w.open[p] = true
		w.write(h, v.Elem())
		delete(w.open, p)
	}
}
