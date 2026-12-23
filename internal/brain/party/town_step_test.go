package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestTownStep: a step of a town errand in flight (a cast, an open trade, a town
// errand's visit awaiting its answer or with its page open) keeps the member from
// dropping its errands; a visit of an errand that is no town errand, an ended
// visit, or nothing does not. The supply trip's own steps (a Scroll of Escape's
// hold, its gatekeeper visit) need a trip under way, which only its triggers start:
// they are asserted by the supply trip's own tests (Escaping).
func TestTownStep(t *testing.T) {
	await := func(until time.Duration) []*errand.Visit {
		v := errand.NewVisit(30006, townGK)
		v.Await(at(until))
		return []*errand.Visit{&v}
	}
	tests := []struct {
		name string
		do   func(f *frig, shop *fakeErrand)
		want bool
	}{
		{"nothing", func(*frig, *fakeErrand) {}, false},
		{"casting", func(f *frig, _ *fakeErrand) {
			f.w.Apply(botclient.MagicSkillUse{CasterID: selfID, SkillID: 1, HitTime: 5 * time.Second}, t0)
		}, true},
		{"cast over", func(f *frig, _ *fakeErrand) {
			f.w.Apply(botclient.MagicSkillUse{CasterID: selfID, SkillID: 1, HitTime: time.Second}, t0.Add(-5*time.Second))
		}, false},
		{"trade open", func(f *frig, _ *fakeErrand) { f.w.Trade.PartnerID = leaderID }, true},
		{"a town visit awaiting its answer", func(_ *frig, shop *fakeErrand) { shop.visits = await(30 * time.Second) }, true},
		{"a town visit's answer overdue", func(_ *frig, shop *fakeErrand) { shop.visits = await(0) }, false},
		{"a visit of an errand that is no town errand", func(_ *frig, shop *fakeErrand) {
			shop.town, shop.visits = false, await(30*time.Second)
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := townLed(t)
			shop := &fakeErrand{name: "shop", active: true, town: true}
			f.errands = []errand.Errand{shop}
			tc.do(f, shop)
			if got := f.p.townStep(at(time.Second)); got != tc.want {
				t.Errorf("townStep = %v, want %v", got, tc.want)
			}
		})
	}
}
