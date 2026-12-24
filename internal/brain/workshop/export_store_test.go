package workshop

import (
	"slices"
	"testing"
	"time"
)

// TestScroll: the recipes a recipe scroll teaches, and that a template is one; a nil Workshop and a
// workshop with no travel map's recipes know none.
func TestScroll(t *testing.T) {
	r := newRig(t)
	if got, ok := r.ws.Scroll(wsSwordScroll); !ok || !slices.Equal(got, []int32{wsSwordRcp}) {
		t.Errorf("Scroll(sword scroll) = %v %v, want its recipe", got, ok)
	}
	if got, ok := r.ws.Scroll(12345); ok || got != nil {
		t.Errorf("Scroll(an item that is no scroll) = %v %v, want none", got, ok)
	}
	var off *Workshop
	if got, ok := off.Scroll(wsSwordScroll); ok || got != nil {
		t.Errorf("Scroll of a nil Workshop = %v %v, want none", got, ok)
	}
}

// TestTownDeadline: a session's deadline is cut to the end of the town spell it opens in, never
// later; outside a town spell, or with no end, it is the caller's.
func TestTownDeadline(t *testing.T) {
	r := newRig(t)
	end := t0.Add(10 * time.Minute)
	for _, c := range []struct {
		name  string
		town  bool
		until time.Time
		d     time.Time
		want  time.Time
	}{
		{"outside a town spell", false, end, t0.Add(time.Hour), t0.Add(time.Hour)},
		{"a spell with no end", true, time.Time{}, t0.Add(time.Hour), t0.Add(time.Hour)},
		{"the spell ends first", true, end, t0.Add(time.Hour), end},
		{"the session ends first", true, end, t0.Add(time.Minute), t0.Add(time.Minute)},
		{"no deadline takes the spell's end", true, end, time.Time{}, end},
	} {
		r.ws.town, r.ws.until = c.town, c.until
		if got := r.ws.TownDeadline(c.d); !got.Equal(c.want) {
			t.Errorf("%s: TownDeadline = %v, want %v", c.name, got, c.want)
		}
	}
	var off *Workshop
	if d := t0.Add(time.Hour); !off.TownDeadline(d).Equal(d) {
		t.Error("TownDeadline of a nil Workshop moves the deadline")
	}
}
