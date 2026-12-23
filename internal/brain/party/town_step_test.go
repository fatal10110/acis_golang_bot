package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// TestTownStep: a step of a town errand in flight (a cast, an open trade, a town
// errand's visit awaiting its answer or with its page open) keeps the member from
// dropping its errands; a visit of an errand that is no town errand, an ended
// visit, or nothing does not. The gear errand's and the supply trip's steps are
// TestTownStepGearAndSupplyTrip's.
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

// supplyRig is a member of a player's party at the Turek spot whose leader
// teleported to Gludin, carrying a Scroll of Escape, with the supply trip on: its
// first Rule, 10 s after the jump, starts the trip (CauseLeader) and reads the scroll.
func supplyRig(t *testing.T) (*frig, *supplytrip.SupplyTrip) {
	t.Helper()
	f := recallRig(t, true, gludinGK)
	f.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"})
	st := supplytrip.New(supplytrip.Deps{
		World: f.w, Persona: &f.cfg.Persona, Cfg: f.cfg, Walker: f.wk, Spots: f.p.spots,
		Trip: f.trip, Death: f.death, Stand: f.stand.Action,
	})
	f.p.follow.d.SupplyTrip = st
	return f, st
}

// TestTownStepGearAndSupplyTrip: the gear errand's UseItem awaiting its answer, the
// supply trip's Scroll of Escape hold and its gatekeeper visit awaiting its answer
// are steps in flight: they keep the member from dropping its errands, each until its
// wait ends.
func TestTownStepGearAndSupplyTrip(t *testing.T) {
	t.Run("gear", func(t *testing.T) {
		f := townLed(t)
		g := gear.New(gear.Deps{World: f.w, Persona: &f.cfg.Persona, Cfg: f.cfg})
		f.p.follow.d.Gear = g
		var use botclient.Action
		use.SetKind(botclient.ActUseItem)
		use.SetObject(scrollObj)
		g.Sent(use, t0)
		if !f.p.townStep(at(time.Second)) {
			t.Error("townStep = false with a gear UseItem awaiting its answer")
		}
		if f.p.townStep(at(time.Minute)) {
			t.Error("townStep = true a minute after the gear UseItem")
		}
	})
	t.Run("escape hold", func(t *testing.T) {
		f, st := supplyRig(t)
		a, ok := st.Rule(at(10 * time.Second))
		if !ok || a.Kind() != botclient.ActUseItem || a.Item() != scrollOfEscape {
			t.Fatalf("supply rule = %v %v, want the Scroll of Escape", a, ok)
		}
		st.Sent(a, at(10*time.Second))
		if !f.p.townStep(at(11 * time.Second)) {
			t.Error("townStep = false in the Scroll of Escape's hold")
		}
		if f.p.townStep(at(10*time.Second + 2*time.Minute)) {
			t.Error("townStep = true two minutes after the scroll")
		}
	})
	t.Run("gatekeeper visit", func(t *testing.T) {
		f, st := supplyRig(t)
		if _, ok := st.Rule(at(10 * time.Second)); !ok || !st.Active() {
			t.Fatal("the supply trip did not start")
		}
		f.trip.Begin(0, trip.Destination{})
		v := f.trip.Errand(nil).Visits()[0]
		v.Await(at(40 * time.Second))
		if !f.p.townStep(at(11 * time.Second)) {
			t.Error("townStep = false with the gatekeeper visit awaiting its answer")
		}
		if f.p.townStep(at(time.Minute)) {
			t.Error("townStep = true after the visit's wait")
		}
	})
}
