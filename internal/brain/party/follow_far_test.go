package party

import (
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// farFollowNav is flat ground 32000 units wide with a wall across the way
// east, so no straight segment reaches the far side.
var farFollowNav = sync.OnceValues(func() (*botclient.Nav, error) {
	t := (&geotest.Terrain{}).Raise(700, 0, 701, 400, geotest.Wall)
	return buildTestNav(t, navWindow(0, 0, 7, 1))
})

// TestFollowAsksAFarSlotAgain: a follower whose far leader's next slot the
// walker refused without searching asks for it again a minute after the
// search that failed, though the leader stands since (#1613).
func TestFollowAsksAFarSlotAgain(t *testing.T) {
	n, err := farFollowNav()
	if err != nil {
		t.Fatal(err)
	}
	f := newFrig(t, frigOpts{nav: true})
	f.useNav(n)
	start := Point{X: 3200, Y: 3200}
	f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: start, Fast: true}, t0)
	f.wk.Plan().Budget = 0
	leader := Point{X: 28000, Y: 3200}
	f.join(leader)
	// The leader is out of sight: the server reports where it is.
	report := func(now time.Time) {
		f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: leader}}}, now)
	}
	f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
	report(t0)
	// follow runs the rule every 100 ms from from until it sends a move, up to
	// until, and reports when it did.
	follow := func(from, until time.Duration) (time.Duration, bool) {
		for d := from; d <= until; d += simStep {
			if a, ok := f.p.Follow(t0.Add(d)); ok && a.Kind() == botclient.ActMove {
				return d, true
			}
		}
		return 0, false
	}
	if at, ok := follow(0, 5*time.Second); ok {
		t.Fatalf("moved at %v without budget", at)
	}
	// The leader moves on once: the slot is refused without a search, and the
	// budget would be there by now.
	f.wk.Plan().Budget = 400000
	leader.Y += 400
	report(t0.Add(5 * time.Second))
	searches := f.wk.Searches()
	if at, ok := follow(5*time.Second, 50*time.Second); ok || f.wk.Searches() != searches {
		t.Fatalf("within the minute: moved %v at %v, %d more searches", ok, at, f.wk.Searches()-searches)
	}
	// A slot drawn anew owes no walk.
	kept := f.p.follow.slot
	f.p.follow.slot = followSlot{leader: leaderID}
	searches = f.wk.Searches()
	f.p.Follow(t0.Add(70 * time.Second))
	if f.wk.Searches() != searches {
		t.Fatalf("%d more searches for a slot not taken yet", f.wk.Searches()-searches)
	}
	f.p.follow.slot = kept
	d, ok := follow(50*time.Second, 2*time.Minute)
	if !ok || d > time.Minute+2*time.Second {
		t.Fatalf("moved %v at %v, want a move about a minute after the failed search", ok, d)
	}
}
