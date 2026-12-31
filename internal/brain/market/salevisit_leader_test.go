package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSaleVisitLeader: a leader's wait runs from the visit's first standing sale, over every
// post of the visit (#1722). The second post is withdrawn with the first's five minutes, its
// units held no more; past them a sold-out claim brings no further post; the next arrival
// starts afresh.
func TestSaleVisitLeader(t *testing.T) {
	for _, tt := range []struct {
		name string
		// gone is when the visit's first post is let go by its claimer.
		gone time.Duration
		next bool
	}{
		{"the next post within the wait", 4 * time.Minute, true},
		{"none past it", 6 * time.Minute, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, reg := saleVisit(t)
			h.cfg.AttachLink()
			h.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel"})
			hooks := h.tr.Hooks()
			hooks.PostItemSale, hooks.ItemSaleOver = h.m.PostItemSale, h.m.ItemSaleOver
			start := at(time.Second)
			if h.sale(start) == 0 {
				t.Fatal("no first post")
			}
			h.tr.HandoverRule(start)
			// A claim, then the claimer lets it go: the visit's next post goes in that decision.
			first := h.tr.Hand().ID
			v, _ := reg.Snapshot(0, start)
			claimer := v.Handovers()[0].Crafters()[0]
			if !reg.ClaimHandover(first, claimer, 0, start) {
				t.Fatal("not claimed")
			}
			h.tr.HandoverRule(start.Add(time.Second))
			reg.ReleaseHandover(first, claimer)
			h.tr.HandoverRule(start.Add(tt.gone))
			if got := h.tr.Hand().ID != 0; got != tt.next {
				t.Fatalf("next post %v, want %v", got, tt.next)
			}
			if tt.next {
				h.tr.HandoverRule(start.Add(leaderSaleEnd - time.Millisecond))
				if h.tr.Hand().ID == 0 {
					t.Fatal("the second post went before the visit's wait was over")
				}
				if _, held := h.tr.HandoverRule(start.Add(leaderSaleEnd)); held || h.tr.Hand().ID != 0 {
					t.Fatalf("held %v, post %d; want the turn released and the post withdrawn", held, h.tr.Hand().ID)
				}
			}
			end := start.Add(max(tt.gone, leaderSaleEnd))
			if v, _ := reg.Snapshot(0, end); len(v.Handovers()) != 0 {
				t.Fatalf("board %v, want no sale", v.Handovers())
			}
			if held := h.m.visitHolds(end); len(held) != 0 {
				t.Fatalf("held %v, want the units back to the bag", held)
			}
			if h.sale(end.Add(time.Second)) != 0 {
				t.Fatal("a post past the leader's wait")
			}
			h.arrive()
			if h.sale(end.Add(2*time.Second)) == 0 {
				t.Fatal("the next arrival posted no sale")
			}
			h.tr.HandoverRule(end.Add(2 * time.Second))
			if h.tr.Hand().ID == 0 {
				t.Fatal("the next arrival's sale withdrawn at once")
			}
		})
	}
}

// leaderSaleEnd is the leader's wait.
const leaderSaleEnd = botclient.HandoverPostTTL
