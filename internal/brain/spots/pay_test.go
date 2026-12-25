package spots

import "testing"

func TestPaidShare(t *testing.T) {
	price := payPrice{death: defaultDeathSeconds}
	for _, c := range []struct {
		name      string
		kill, die float64
		want      float64
	}{
		{"nothing to judge: kill 0", 0, 10, 1},
		{"nothing to judge: die 0", 10, 0, 1},
		{"lasts the kill once: pays nothing", 10, 10, 0},
		{"lasts two kills: pays nothing", 10, 20, 0},
		{"lasts three kills: pays nothing", 10, 30, 0},
		{"lasts five kills", 10, 50, 1 - 14.0*defaultDeathSeconds/3600/5},
		{"lasts 14 kills", 10, 140, 1 - 14.0*defaultDeathSeconds/3600/14},
		{"lasts a hundred: nearly all", 10, 1000, 1 - 14.0*defaultDeathSeconds/3600/100},
	} {
		if got := price.share(c.kill, c.die); got < c.want-1e-9 || got > c.want+1e-9 {
			t.Errorf("%s: share(%v, %v) = %v, want %v", c.name, c.kill, c.die, got, c.want)
		}
	}
	if got := (payPrice{}).share(10, 10); got != 1 {
		t.Errorf("a death priced at nothing: share %v, want 1", got)
	}
	if defaultPrice.death != defaultDeathSeconds || defaultPrice.gap != defaultKillGap {
		t.Errorf("a bot's price is %+v, want the defaults", defaultPrice)
	}
}

func TestKillsAnHour(t *testing.T) {
	for _, c := range []struct{ kill, gap, want float64 }{{10, 0, 360}, {10, 40, 72}, {2, 40, 3600.0 / 42}} {
		if got := killsAnHour(c.kill, c.gap); got < c.want-1e-9 || got > c.want+1e-9 {
			t.Errorf("killsAnHour(%v, %v) = %v, want %v", c.kill, c.gap, got, c.want)
		}
	}
}

// unpriced is s with no price on a death and none on the time between kills (the worth as it was): the
// specs of what a spot is worth in drops, spoils and wants read that worth against fixtures whose bot
// barely lasts a pack, which the price (payPrice) would cut to nothing. The price itself is held by the
// specs of pay_test.go and pay_pick_test.go, and every other spec of the package runs at the shipped one.
func unpriced(s *Spots) *Spots {
	s.price = payPrice{}
	return s
}
