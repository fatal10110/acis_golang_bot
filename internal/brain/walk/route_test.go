package walk

import (
	"testing"
)

// TestRouteClear: the segment about to go out and the rest of the route after it
// each pass the check; a segment that is not on the route has no tail, and no
// walker passes.
func TestRouteClear(t *testing.T) {
	a, b, c, d := Point{X: 0}, Point{X: 100}, Point{X: 200}, Point{X: 300}
	tests := []struct {
		name  string
		next  segment
		route []Point
		bad   [2]Point
		want  bool
	}{
		{"every segment passes", segment{from: a, to: b}, []Point{b, c, d}, [2]Point{}, true},
		{"the segment itself fails", segment{from: a, to: b}, []Point{b, c, d}, [2]Point{a, b}, false},
		{"a later segment of the route fails", segment{from: a, to: b}, []Point{b, c, d}, [2]Point{c, d}, false},
		{"the route's earlier segment is not checked", segment{from: b, to: c}, []Point{b, c, d}, [2]Point{a, b}, true},
		{"a segment off the route", segment{from: a, to: b}, []Point{c, d}, [2]Point{c, d}, true},
		{"the last segment", segment{from: c, to: d}, []Point{d}, [2]Point{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &Walker{next: tt.next, route: tt.route}
			got := w.RouteClear(func(from, to Point) bool { return [2]Point{from, to} != tt.bad })
			if got != tt.want {
				t.Errorf("RouteClear = %v, want %v", got, tt.want)
			}
		})
	}
	var none *Walker
	if !none.RouteClear(func(Point, Point) bool { return false }) {
		t.Error("a nil walker refuses a route")
	}
}
