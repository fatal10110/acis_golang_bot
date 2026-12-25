package spots

import "testing"

// The specs written before the death share (#1572) judge the order of the spots by their worth
// and their walk alone, on fixtures whose bots barely last a spot's pack: they price a death at
// nothing, as the picks were. A spec of the share itself prices it (priceDeaths).
func init() { deathSeconds = 0 }

// priceDeaths prices a death at its default for the spec.
func priceDeaths(t *testing.T) {
	t.Helper()
	deathSeconds = defaultDeathSeconds
	t.Cleanup(func() { deathSeconds = 0 })
}

func TestPaidShare(t *testing.T) {
	priceDeaths(t)
	for _, c := range []struct {
		name      string
		kill, die float64
		want      float64
	}{
		{"nothing to judge: kill 0", 0, 10, 1},
		{"nothing to judge: die 0", 10, 0, 1},
		{"lasts the kill once: pays nothing", 10, 10, 0},
		{"lasts two kills: pays nothing", 10, 20, 0},
		{"lasts three kills", 10, 30, 1 - 14.0*600/3600/3},
		{"lasts 14 kills", 10, 140, 1 - 14.0*600/3600/14},
		{"lasts a hundred: nearly all", 10, 1000, 1 - 14.0*600/3600/100},
	} {
		if got := paidShare(c.kill, c.die); got < c.want-1e-9 || got > c.want+1e-9 {
			t.Errorf("%s: paidShare(%v, %v) = %v, want %v", c.name, c.kill, c.die, got, c.want)
		}
	}
}
