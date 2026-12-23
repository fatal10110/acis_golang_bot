package multisell

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestBlockerNames holds the blocker names equal to botclient's, which the metrics
// registry of the present brain counts: a name the registry lacks counts as "other".
func TestBlockerNames(t *testing.T) {
	if got, want := BlockerNames(), botclient.ExchangeBlockerNames(); !slices.Equal(got, want) {
		t.Errorf("blocker names %v, want %v", got, want)
	}
}

// TestCrystalIndex holds the order of the crystals an offer lists: D then C.
func TestCrystalIndex(t *testing.T) {
	for _, c := range []struct {
		id   int32
		want int
	}{{botclient.CrystalD, 0}, {botclient.CrystalC, 1}, {57, -1}} {
		if got := CrystalIndex(c.id); got != c.want {
			t.Errorf("CrystalIndex(%d) = %d, want %d", c.id, got, c.want)
		}
	}
}

// TestOffer holds what an offer says of its ingredients: the gear one entry a unit, then
// the crystals it takes in the order D, C; and whether the market errand still buys some.
func TestOffer(t *testing.T) {
	for _, c := range []struct {
		name   string
		o      Offer
		ingr   []int32
		stores bool
	}{
		{"none", Offer{}, nil, false},
		{"a pair and crystal D", Offer{Gear: []int32{7, 7}, Crystals: [2]int64{2, 0}}, []int32{7, 7, botclient.CrystalD}, false},
		{"crystal C only", Offer{Crystals: [2]int64{0, 1}}, []int32{botclient.CrystalC}, false},
		{"a store piece", Offer{Gear: []int32{7}, Store: []int32{7}}, []int32{7}, true},
		{"crystals short", Offer{Crystals: [2]int64{1, 1}, Short: [2]int64{0, 1}}, []int32{botclient.CrystalD, botclient.CrystalC}, true},
	} {
		if got := c.o.Ingredients(); !slices.Equal(got, c.ingr) {
			t.Errorf("%s: ingredients %v, want %v", c.name, got, c.ingr)
		}
		if got := c.o.FromStores(); got != c.stores {
			t.Errorf("%s: from stores %v, want %v", c.name, got, c.stores)
		}
	}
}

// TestErrands holds the two errands of the kernel's list: named as the kernel's order
// names them, a town errand, listing the visit only while it is under way, and dropped
// as a teleport drops a visit: no shun and no rest, unlike an ended visit.
func TestErrands(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	m := New(Deps{})
	for _, c := range []struct {
		name string
		e    errand.Errand
		v    *errand.Visit
		rest func() time.Time
		shun func() int
	}{
		{"shadow", m.ShadowErrand(), &m.rent.v, func() time.Time { return m.rent.restUntil }, func() int { return len(m.rent.shunned) }},
		{"exchange", m.ExchangeErrand(), &m.ex.v, func() time.Time { return m.ex.restUntil }, func() int { return len(m.ex.shunned) }},
	} {
		if c.e.Name() != c.name || !c.e.Town() {
			t.Errorf("%s: errand is %q, town %v, want it a town errand of that name", c.name, c.e.Name(), c.e.Town())
		}
		if c.e.Active() || c.e.Visits() != nil {
			t.Errorf("%s: active or holding a visit with none", c.name)
		}
		*c.v = errand.NewVisit(30, botclient.Point{X: 5})
		if !c.e.Active() || len(c.e.Visits()) != 1 || c.e.Visits()[0] != c.v {
			t.Errorf("%s: a visit under way is not the errand's", c.name)
		}
		c.e.Drop()
		if c.e.Active() || c.e.Visits() != nil || !c.rest().IsZero() || c.shun() != 0 {
			t.Errorf("%s: a dropped visit left the errand active, resting or shunning", c.name)
		}
	}
	// An ended visit rests and shuns its NPC; a dropped one does not.
	m.rent.v = errand.NewVisit(30, botclient.Point{})
	m.rent.shun(now)
	if !m.rent.restUntil.Equal(now.Add(shadowRest)) || !m.rent.shunned.Held(30, now) {
		t.Error("a shunned rental visit does not rest and shun its merchant")
	}
	m.ex.v = errand.NewVisit(31, botclient.Point{})
	m.ex.refuse(now)
	if !m.ex.restUntil.Equal(now.Add(exchangeRest)) || !m.ex.shunned.Held(31, now) {
		t.Error("a refused exchange visit does not rest and shun its NPC")
	}
}
