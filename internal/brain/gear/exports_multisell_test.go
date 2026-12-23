package gear

import "testing"

// TestMultisellExports holds what the multisell feature reads down into gear: PieceSpend
// says whether anything prices a piece (the shadow rental's test for a weapon within
// reach must not take an unpriced piece for a free one), LoadFits is the load test, and
// TripTown names no town with no trip to start from. Off, each answers as its comment says.
func TestMultisellExports(t *testing.T) {
	var g *Gear
	if p, ok := g.PieceSpend(1); p != 0 || ok || !g.LoadFits(nil) {
		t.Errorf("a nil Gear spends %d (%v) or fits no load", p, ok)
	}
	if town, fare, sold := g.TripTown([][]Point{{{X: 1}}}); town != (Point{}) || fare >= 0 || sold {
		t.Errorf("a nil Gear names the town %v at fare %d (sold %v)", town, fare, sold)
	}
	r := newRig(t, 1, fighterClass)
	var id int32
	var price int32
	for tmpl, p := range r.cfg.Travel.Cheapest() {
		if _, ok := r.cfg.Travel.Gear()[tmpl]; ok && p > 0 {
			id, price = tmpl, p
			break
		}
	}
	if id == 0 {
		t.Fatal("the fixture has no gear a merchant sells")
	}
	if p, ok := r.g.PieceSpend(id); !ok || p != int64(price) {
		t.Errorf("PieceSpend of a merchant's piece = %d, %v, want %d, true", p, ok, price)
	}
	if p, ok := r.g.PieceSpend(-5); ok || p != 0 {
		t.Errorf("PieceSpend of a template nothing prices = %d, %v, want 0, false", p, ok)
	}
	if !r.g.LoadFits([]BuyRow{{Item: id, Count: 1}}) {
		t.Error("a piece does not fit the unknown weight limit")
	}
	if _, _, sold := r.g.TripTown([][]Point{{{X: 1}}}); sold {
		t.Error("a town sells with no trip to start from")
	}
}
