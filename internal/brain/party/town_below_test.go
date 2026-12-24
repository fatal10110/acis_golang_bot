package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestFollowLeavesTheTurnToAVisitBelow: a member of a player's party in its leader's
// town with only a Newbie Guide or Seven Signs visit under way (errand.Below) holds
// no slot and leaves the turn to the visit's rule, which runs below "follow"
// (holding it would freeze the member, #1519); with another town errand under way
// too, it holds the turn as for any town errand; with the visit over, it follows.
func TestFollowLeavesTheTurnToAVisitBelow(t *testing.T) {
	f := townLed(t)
	guide := &fakeVisit{fakeErrand{name: "newbie", active: true, town: true}}
	f.errands = []errand.Errand{guide}
	if a, ok := f.follows(0); ok || a.Kind() != 0 {
		t.Fatalf("with a visit below under way: %v %v, want no match so the visit's rule runs", a.Kind(), ok)
	}
	if _, armed := f.p.FollowDue(); armed {
		t.Error("a slot is planned while the visit holds the member")
	}
	shop := &fakeErrand{name: "shop", active: true, town: true}
	f.errands = []errand.Errand{guide, shop}
	if _, ok := f.follows(time.Second); !ok {
		t.Error("a shop above the visit: want the turn held for the shop's rule")
	}
	f.errands = []errand.Errand{&fakeVisit{fakeErrand{name: "signs", active: false, town: false}}}
	f.follows(2 * time.Second)
	if _, armed := f.p.FollowDue(); !armed {
		t.Error("no slot once the visit ended: the member does not follow")
	}
}

// TestTownTickEndsAVisitItCannotHold: a visit below stays while the member stands
// in its leader's town with no karma (it holds the member there), and is ended
// without a shun when the bot has karma (the rows are skipped, the visit would hold
// the member for nothing) or no leash (rule "follow" has the turn, the visit's rule
// does not run).
func TestTownTickEndsAVisitItCannotHold(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(f *frig)
		drops int
	}{
		{"in the leader's town", func(*frig) {}, 0},
		{"with karma", func(f *frig) { f.w.Self.Karma = 100 }, 1},
		{"with no leash", func(f *frig) {
			f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: townGK.X + 90000}, Fast: true}, t0)
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := townLed(t)
			v := &fakeVisit{fakeErrand{name: "signs", active: true, town: true}}
			f.errands = []errand.Errand{v}
			tc.setup(f)
			f.p.TownTick(t0)
			if v.dropped != tc.drops {
				t.Errorf("the visit was dropped %d times, want %d", v.dropped, tc.drops)
			}
		})
	}
}

// TestTownTickEndsAVisitBelowOfALeaderThatLeft: a visit below with its page open (or
// its click awaiting an answer) when the leader leaves its town is ended at once:
// rule "follow" has the turn, the visit's rule never runs again, and a visit left up
// would block the drop of the town errands and the trip to the leader's town for good
// (#1519).
func TestTownTickEndsAVisitBelowOfALeaderThatLeft(t *testing.T) {
	for _, tc := range []struct {
		name  string
		visit func() *errand.Visit
	}{
		{"page open", func() *errand.Visit { v := errand.NewVisit(30006, townGK); v.Reopen(true); return &v }},
		{"click awaited", func() *errand.Visit {
			v := errand.NewVisit(30006, townGK)
			v.Await(at(time.Minute))
			return &v
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := townLed(t)
			v := &fakeVisit{fakeErrand{name: "newbie", active: true, town: true, visits: []*errand.Visit{tc.visit()}}}
			f.errands = []errand.Errand{v}
			f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: Point{X: townGK.X + 50000, Y: townGK.Y}}, at(time.Second))
			if !f.p.TownTick(at(time.Second)) || v.dropped == 0 {
				t.Errorf("the visit was dropped %d times, want it ended with the leader gone", v.dropped)
			}
		})
	}
}

// TestBelowHold names the visits below that hold a member in its leader's town, and
// only then: with another town errand up, with the visit over or the leader gone,
// the rows below follow are not kept from the turn.
func TestBelowHold(t *testing.T) {
	f := townLed(t)
	guide := &fakeVisit{fakeErrand{name: "newbie", active: true, town: true}}
	f.errands = []errand.Errand{guide}
	if got := f.p.BelowHold(t0); len(got) != 1 || got[0] != "newbie" {
		t.Errorf("with the guide's visit under way: %v, want [newbie]", got)
	}
	f.errands = []errand.Errand{guide, &fakeErrand{name: "shop", active: true, town: true}}
	if got := f.p.BelowHold(t0); got != nil {
		t.Errorf("with a shop above the visit: %v, want none", got)
	}
	f.errands = []errand.Errand{&fakeVisit{fakeErrand{name: "signs"}}}
	if got := f.p.BelowHold(t0); got != nil {
		t.Errorf("with the visit over: %v, want none", got)
	}
	f.errands = []errand.Errand{guide}
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: Point{X: townGK.X + 50000, Y: townGK.Y}}, at(time.Second))
	if got := f.p.BelowHold(at(time.Second)); got != nil {
		t.Errorf("with the leader gone: %v, want none", got)
	}
}
