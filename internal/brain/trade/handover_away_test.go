package trade

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestMemberAwayHandover: a join member of a bot party that stands farther than the party
// range from its leader withdraws a sale nobody claimed memberSaleWait after it began to
// stand so and posts no further one; with its leader, or in no bot party of its own, it
// holds as any bot (#1720).
func TestMemberAwayHandover(t *testing.T) {
	const leader int32 = 900
	join := func(r *rig, name string) {
		r.cfg.AttachLink()
		r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: name})
	}
	inParty := func(r *rig) {
		r.world.Apply(botclient.PartySmallWindowAll{LeaderID: leader, Members: []botclient.PartyMember{
			{ObjectID: leader, Name: "Leader", HP: 100, MaxHP: 100},
		}}, t0)
	}
	report := func(r *rig, p Point) {
		r.world.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leader, Pos: p}}}, t0)
	}
	seen := func(r *rig, p Point) {
		r.world.Apply(botclient.CharInfo{ObjectID: leader, Name: "Leader", Pos: p, RunSpeed: 100}, t0)
	}
	// member is a join member in its bot party, its scroll sale posted at 0.
	member := func(t *testing.T) (*rig, *botclient.StoreRegistry, *int) {
		t.Helper()
		r := newRig(t, scroll())
		reg := board(r, 60)
		join(r, "Leader")
		inParty(r)
		posts := new(int)
		r.tr.Hooks().PostScrollSale = func(now time.Time) bool {
			*posts++
			h := r.tr.Hand()
			h.ID, h.Sale = reg.PostHandoverFor(selfID, recipeID, 0, []int32{otherID}, salePrice, botclient.SaleRosterTTL, now), scrollID
			return true
		}
		return r, reg, posts
	}
	holds := func(t *testing.T, r *rig, d time.Duration, want bool) {
		t.Helper()
		if _, held := r.tr.HandoverRule(at(d)); held != want {
			t.Fatalf("at %v: held %v, want %v: %s", d, held, want, r.logs.String())
		}
	}
	for _, tt := range []struct {
		name  string
		place func(r *rig)
		away  bool
	}{
		{"reported past the range", func(r *rig) { report(r, Point{X: behindRange + 1}) }, true},
		{"reported a floor past the range", func(r *rig) { report(r, Point{Z: -behindRange - 1}) }, true},
		{"seen past the range", func(r *rig) { seen(r, Point{X: behindRange + 1}) }, true},
		{"reported at the range", func(r *rig) { report(r, Point{X: behindRange}) }, false},
		{"seen near, an old report far", func(r *rig) {
			report(r, Point{X: 9000})
			seen(r, Point{X: 100})
		}, false},
		{"not reported yet", func(r *rig) {
			// Out of the party range of the zero place an unreported row holds.
			r.world.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: behindRange + 100}}, t0)
		}, false},
		{"a player's party", func(r *rig) {
			join(r, "Other")
			report(r, Point{X: 9000})
		}, false},
		{"no party", func(r *rig) {
			report(r, Point{X: 9000})
			r.world.Apply(botclient.PartySmallWindowDeleteAll{}, t0)
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, reg, posts := member(t)
			tt.place(r)
			holds(t, r, 0, true)
			holds(t, r, memberSaleWait-time.Second, true)
			holds(t, r, memberSaleWait, !tt.away)
			if !tt.away {
				return
			}
			if r.tr.Hand().ID != 0 || !strings.Contains(r.logs.String(), `why="leader away"`) {
				t.Fatalf("post %d, logs %s; want the sale withdrawn", r.tr.Hand().ID, r.logs.String())
			}
			holds(t, r, memberSaleWait+time.Second, false)
			if v, _ := reg.Snapshot(0, at(memberSaleWait+time.Second)); *posts != 1 || len(v.Handovers()) != 0 {
				t.Fatalf("posts %d, board %v; want no further sale", *posts, v.Handovers())
			}
		})
	}
	t.Run("claimed", func(t *testing.T) {
		r, reg, _ := member(t)
		report(r, Point{X: 9000})
		holds(t, r, 0, true)
		reg.ClaimHandover(r.tr.Hand().ID, otherID, 0, at(time.Second))
		holds(t, r, memberSaleWait, true)
		if r.tr.Hand().ID == 0 {
			t.Fatal("a claimed sale withdrawn")
		}
	})
	// later posts the visit's next sale by hand at d, the one before it left to the board.
	later := func(r *rig, reg *botclient.StoreRegistry, d time.Duration) {
		reg.ReleaseHandover(r.tr.Hand().ID, selfID)
		h := r.tr.Hand()
		h.ID = reg.PostHandoverFor(selfID, recipeID, 0, []int32{otherID}, salePrice, botclient.SaleRosterTTL, at(d))
	}
	t.Run("one clock a visit", func(t *testing.T) {
		r, reg, _ := member(t)
		report(r, Point{X: 9000})
		holds(t, r, 0, true)
		later(r, reg, time.Minute)
		holds(t, r, memberSaleWait, false)
	})
	t.Run("with its leader again", func(t *testing.T) {
		r, _, _ := member(t)
		report(r, Point{X: 9000})
		holds(t, r, 0, true)
		report(r, Point{X: 100})
		holds(t, r, time.Minute, true)
		report(r, Point{X: 9000})
		holds(t, r, 2*time.Minute, true)
		holds(t, r, 2*time.Minute+memberSaleWait-time.Second, true)
		holds(t, r, 2*time.Minute+memberSaleWait, false)
	})
	t.Run("a new arrival", func(t *testing.T) {
		r, reg, _ := member(t)
		report(r, Point{X: 9000})
		holds(t, r, 0, true)
		r.tr.Arrived()
		later(r, reg, time.Minute)
		holds(t, r, memberSaleWait, true)
	})
	t.Run("a project's hand-over", func(t *testing.T) {
		r, _ := customer(t, 60)
		join(r, "Leader")
		inParty(r)
		report(r, Point{X: 9000})
		r.tr.HandoverRule(at(0))
		holds(t, r, memberSaleWait, true)
		if !r.tr.Hand().AwaySale.IsZero() {
			t.Fatal("the member's wait ran for a hand-over that is no sale")
		}
	})
}
