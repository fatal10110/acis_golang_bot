package datapacktest

import (
	"errors"
	"testing"
)

type leaf struct {
	name string
	n    float64
}

type data struct {
	Rows   map[int32]leaf
	Lists  map[int32][]int32
	Spawns []leaf
	Ptr    *leaf
	Any    any
	self   *data
}

func fixture() *data {
	d := &data{
		Rows:   map[int32]leaf{1: {"a", 1}, 2: {"b", 2}, 3: {"c", 3}},
		Lists:  map[int32][]int32{1: {3, 1, 2}},
		Spawns: []leaf{{"x", 1}},
		Ptr:    &leaf{"p", 1},
		Any:    leaf{"i", 1},
	}
	d.self = d
	return d
}

// TestOnceUnchanged: what the check reports, one write at a time, and that
// reading the value is not one.
func TestOnceUnchanged(t *testing.T) {
	tests := []struct {
		name  string
		write func(*data)
		wrote bool
	}{
		{"read only", func(d *data) { _ = d.Rows[1] }, false},
		{"map entry rewritten", func(d *data) { d.Rows[2] = leaf{"b", 2} }, false},
		{"map value", func(d *data) { d.Rows[2] = leaf{"b", 2.5} }, true},
		{"map key added", func(d *data) { d.Rows[4] = leaf{} }, true},
		{"map values swapped", func(d *data) { d.Rows[1], d.Rows[2] = d.Rows[2], d.Rows[1] }, true},
		{"map cleared", func(d *data) { clear(d.Lists) }, true},
		{"slice sorted in place", func(d *data) { d.Lists[1][0], d.Lists[1][1] = d.Lists[1][1], d.Lists[1][0] }, true},
		{"slice cut", func(d *data) { d.Spawns = d.Spawns[:0] }, true},
		{"unexported field", func(d *data) { d.Spawns[0].name = "y" }, true},
		{"through a pointer", func(d *data) { d.Ptr.n = 2 }, true},
		{"pointer dropped", func(d *data) { d.Ptr = nil }, true},
		{"behind an interface", func(d *data) { d.Any = leaf{"i", 2} }, true},
		{"cycle cut", func(d *data) { d.self = nil }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loads := 0
			get, unchanged := once("fixture", func() (*data, error) {
				loads++
				return fixture(), nil
			})
			if err := unchanged(); err != nil || loads != 0 {
				t.Fatalf("before a read: err %v, %d loads; want none", err, loads)
			}
			d, err := get()
			if err != nil {
				t.Fatal(err)
			}
			tt.write(d)
			if again, _ := get(); again != d || loads != 1 {
				t.Fatalf("second read: %d loads, want the first one's value", loads)
			}
			if err := unchanged(); (err != nil) != tt.wrote {
				t.Errorf("unchanged = %v, want a report: %v", err, tt.wrote)
			}
		})
	}
}

// TestOnceFailedLoad: a failed load is every reader's error, and not a write.
func TestOnceFailedLoad(t *testing.T) {
	want := errors.New("no datapack")
	get, unchanged := once("fixture", func() (*data, error) { return nil, want })
	for range 2 {
		if _, err := get(); !errors.Is(err, want) {
			t.Fatalf("get = %v, want %v", err, want)
		}
	}
	if err := unchanged(); err != nil {
		t.Errorf("unchanged = %v, want nil", err)
	}
}
