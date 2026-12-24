package store

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
)

// TestMarkupExport holds the valuables' floor: the session's markup (140 %) on the NPC buy-back price
// (half the reference price) of a reference price, none where it would not go under the reference price, and
// the lowered markup of a template listed unsold is LootPrice's, not Markup's.
func TestMarkupExport(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	for _, tt := range []struct{ ref, want int32 }{{10, 7}, {1000, 700}, {1, 0}, {0, 0}} {
		if got := r.s.Markup(tt.ref); got != tt.want {
			t.Errorf("Markup(%d) = %d, want %d", tt.ref, got, tt.want)
		}
	}
	r.s.unsold = map[int32]unsoldLoot{skinID: {markup: 100}}
	if got, loot := r.s.Markup(10), r.s.LootPrice(skinID, 10); got != 7 || loot != 5 {
		t.Errorf("with the skin unsold Markup(10) = %d, LootPrice = %d, want 7 and the lowered 5", got, loot)
	}
}

// TestHandoverClaimHoldsTheOpening holds the idle step to trade's hand-over claim: a live claim on the board
// that stands ready keeps an otherwise ready store closed for the hand-over's wait, and the store opens past it.
func TestHandoverClaimHoldsTheOpening(t *testing.T) {
	for _, tt := range []struct {
		name      string
		claim     bool
		afterWait bool
		opens     bool
	}{
		{"no claim", false, false, true},
		{"a claim, within the wait", true, false, false},
		{"a claim, past the wait", true, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 1000, adena(1000), skinLoot)
			r.stoodAt = at(-time.Hour)
			reg := botclient.NewStoreRegistry([]Point{{}}, nil, 5, 150)
			r.cfg.Market = reg
			tr := trade.New(trade.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
			r.s.d.Trade = tr
			if tt.claim {
				id := reg.PostHandover(leaderID, 1, 0, []int32{selfID}, 0, t0)
				if !reg.ClaimHandover(id, selfID, 0, t0) {
					t.Fatal("the board refused the claim")
				}
				tr.Hand().Claim, tr.Hand().Customer, tr.Hand().ReadyAt = id, leaderID, t0
			}
			now := t0
			if tt.afterWait {
				now = t0.Add(botclient.HandoverWait)
			}
			a, ok := r.decide(now)
			if opened := ok && a.Kind() == botclient.ActStoreManage; opened != tt.opens {
				t.Errorf("wrote %v %v, want the opening %v", a.Kind(), ok, tt.opens)
			}
		})
	}
}
