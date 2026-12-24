package botclient

import "testing"

// TestPartyFareSurface holds the exported constructors and accessors to the unexported
// fields they stand for.
func TestPartyFareSurface(t *testing.T) {
	at := Point{X: 7, Y: 9}
	d := NewFareDebt("bot1", 42, 700, 1000, at)
	want := fareDebt{leader: "bot1", receiver: 42, amount: 700, price: 1000, at: at}
	if d != want {
		t.Fatalf("NewFareDebt = %+v, want %+v", d, want)
	}
	if d.Leader() != "bot1" || d.Receiver() != 42 || d.Amount() != 700 || d.Price() != 1000 || d.At() != at ||
		d.Giver() != 0 || d.Paid() || d.Failed() {
		t.Errorf("an accessor of %+v differs from its field", d)
	}
	d.giver, d.paid, d.failed = 5, true, true
	if d.Giver() != 5 || !d.Paid() || !d.Failed() {
		t.Errorf("Giver, Paid and Failed of %+v differ from the fields", d)
	}

	n := NewNamedDebt("Abel", d)
	if n != (namedDebt{name: "Abel", fareDebt: d}) || n.Name() != "Abel" || n.Debt() != d || n.Amount() != 700 {
		t.Errorf("NewNamedDebt = %+v", n)
	}

	// The table takes and gives back what the constructors build.
	c := NewPartyClaims()
	c.CallFare("Abel", NewFareDebt("bot1", 42, 700, 1000, at))
	open := c.OpenFares("bot1")
	if len(open) != 1 || open[0].Name() != "Abel" || open[0].Receiver() != 42 || open[0].Amount() != 700 {
		t.Errorf("OpenFares = %+v", open)
	}
	if !c.TakeFare("Abel", "bot1", 9) {
		t.Fatal("the giver did not take the debt")
	}
	if got, ok := c.Fare("Abel"); !ok || got.Giver() != 9 {
		t.Errorf("Fare = %+v, %v", got, ok)
	}

	s := NewStepShare(map[int32]int64{57: 3}, true)
	if got := s.Take(); got[57] != 3 || len(got) != 1 || !s.Short() {
		t.Errorf("NewStepShare = %+v", s)
	}
}
