package trade

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestLeaderHandover: a party leader's scroll sale is withdrawn at the leader's wait as its
// customer sale is, no further one posted; a project's hand-over, which is no sale, stands
// (#1722).
func TestLeaderHandover(t *testing.T) {
	lead := func(r *rig) {
		r.cfg.AttachLink()
		r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel"})
	}
	t.Run("a scroll sale", func(t *testing.T) {
		r := newRig(t, scroll())
		reg := board(r, 60)
		lead(r)
		posts := 0
		r.tr.Hooks().PostScrollSale = func(now time.Time) bool {
			posts++
			h := r.tr.Hand()
			h.ID, h.Sale = reg.PostHandoverFor(selfID, recipeID, 0, []int32{otherID}, salePrice, botclient.SaleRosterTTL, now), scrollID
			return true
		}
		if _, held := r.tr.HandoverRule(at(0)); !held || posts != 1 {
			t.Fatalf("held %v, posts %d; want the sale posted and held", held, posts)
		}
		if _, held := r.tr.HandoverRule(at(botclient.HandoverPostTTL)); held || r.tr.Hand().ID != 0 {
			t.Fatalf("held %v, post %d; want the sale withdrawn", held, r.tr.Hand().ID)
		}
		r.tr.HandoverRule(at(botclient.HandoverPostTTL + time.Second))
		if v, _ := reg.Snapshot(0, at(botclient.HandoverPostTTL+time.Second)); posts != 1 || len(v.Handovers()) != 0 {
			t.Fatalf("posts %d, board %v; want no further sale", posts, v.Handovers())
		}
	})
	t.Run("a project's hand-over", func(t *testing.T) {
		r, _ := customer(t, 60)
		lead(r)
		// An earlier sale of the visit ran the leader's wait out.
		r.tr.Hand().LedSale = at(-time.Hour)
		r.tr.HandoverRule(at(0))
		if _, held := r.tr.HandoverRule(at(botclient.HandoverPostTTL - time.Second)); !held {
			t.Fatal("the project's hand-over not held")
		}
		r.tr.Hand().LedSale = time.Time{}
		if r.tr.LeaderSaleDone(at(2*botclient.HandoverPostTTL)) || r.tr.LeaderSaleDone(at(4*botclient.HandoverPostTTL)) {
			t.Fatal("the leader's wait ran for a hand-over that is no sale")
		}
	})
}
