package crafting

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestCrafterCarriedOrderFlow replays #577 (TestLiveClanMember, logs of heads 84f7eaf and
// aac2d5a): the member's deposit of the order's materials lands, the crafter's cycle plans a
// chain for the clan on them before the member posts the order (Claimed 0, Chains 1) and
// deposits the shots it made as the clan's (#688); the next cycle claims the order with
// nothing left to craft it from. That cycle delivers the order from the shots in the
// warehouse instead of ending "nothing to craft".
func TestCrafterCarriedOrderFlow(t *testing.T) {
	r := newRigWith(t, rigOpts{shot: true}, adena(1000), Item{ObjectID: 200, TemplateID: ironOre, Count: 2})
	board := r.board
	r.c.plan(at(time.Second), false)
	if y := &r.c.c; len(y.plan.Chains) != 1 || y.plan.Chains[0].Order != -1 {
		t.Fatalf("plan %+v, want one chain for the clan", y.plan.Chains)
	}
	r.sendCraft(at(2 * time.Second))
	r.feed(at(2*time.Second+100*time.Millisecond), madeInfo(botclient.RecipeMadeSuccess), steelUpdate(1))
	r.decide(at(3 * time.Second))
	if y := &r.c.c; y.phase != craftDeposit || !slices.Equal(y.req.Deposit, []Row{{TemplateID: steel, Count: 1}}) {
		t.Fatalf("phase %v deposit %+v, want the clan's shots deposited", y.phase, y.req.Deposit)
	}
	r.c.Want(at(4 * time.Second))
	r.feed(at(5*time.Second), botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: Item{ObjectID: 300, TemplateID: steel}},
	}})
	r.status.Deposit = WhReply{Outcome: botclient.WarehouseDone, At: at(5 * time.Second)}
	r.decide(at(6 * time.Second))
	if y := &r.c.c; y.phase != craftIdle || len(y.clanMade) != 0 {
		t.Fatalf("phase %v clanMade %v, want the cycle over with nothing owed", y.phase, y.clanMade)
	}
	id, _ := board.Post(clanID, "Member", steel, 1)
	board.MaterialsIn(clanID, id)
	r.status.Known = true
	r.status.Contents = []WhItem{{ObjectID: 0x10000500, TemplateID: steel, Count: 1}}
	r.c.plan(at(2*time.Minute), true)
	if os := board.Orders(clanID, at(2*time.Minute)); len(os) != 0 || board.Owned(clanID, "Member")[steel] != 1 {
		t.Fatalf("orders %+v owned %v, want the order delivered from the warehouse", os, board.Owned(clanID, "Member"))
	}
	if r.c.c.phase != craftIdle {
		t.Fatalf("phase %v, want the cycle over", r.c.c.phase)
	}
}

// TestCrafterCarriedOrder: a claimed order the plan holds no chain for is crafted from the
// bag only for its whole count and beyond what the bot's crafted orders take; an own supply
// (a shot) only out of what the chains for the clan made, never the bot's own (#688); an
// order the plan crafts is not filled from the bag; a plan without the warehouse list never
// fills (the order's materials may still lie in the pool).
func TestCrafterCarriedOrder(t *testing.T) {
	tests := []struct {
		name  string
		items []Item
		count int64
		// crafted posts an earlier order of one steel, crafted by the bot.
		crafted bool
		// noList plans without the warehouse list.
		noList bool
		// notShot leaves steel an ordinary product, not an own supply.
		notShot bool
		// clanMade is the steel the chains for the clan made.
		clanMade int64
		// stored is the steel the warehouse list holds.
		stored        int32
		wantState     botclient.OrderState
		wantPhase     phase
		wantClanMade  int64
		wantDelivered bool
	}{
		{
			name:  "own shots carried: not filled",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 3}}, count: 3,
			wantState: botclient.OrderClaimed, wantPhase: craftIdle,
		},
		{
			name:  "own shots carried, the warehouse holds the count",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 3}}, count: 3, stored: 3,
			wantState: botclient.OrderDelivered, wantPhase: craftIdle, wantDelivered: true,
		},
		{
			name:  "the clan's shots cover the count",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 5}}, count: 3, clanMade: 4,
			wantState: botclient.OrderCrafted, wantPhase: craftDeposit, wantClanMade: 1,
		},
		{
			name:  "the clan's shots cover part of the count",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 5}}, count: 3, clanMade: 2,
			wantState: botclient.OrderClaimed, wantPhase: craftDeposit, wantClanMade: 2,
		},
		{
			name:  "the clan's shots cover part, the warehouse the count",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 5}}, count: 3, clanMade: 2, stored: 3,
			wantState: botclient.OrderDelivered, wantPhase: craftDeposit, wantClanMade: 2, wantDelivered: true,
		},
		{
			name:  "not an own supply: whole count carried",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 3}}, count: 3, notShot: true,
			wantState: botclient.OrderCrafted, wantPhase: craftDeposit,
		},
		{
			name:  "part of the count carried",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 2}}, count: 3, notShot: true,
			wantState: botclient.OrderClaimed, wantPhase: craftDeposit,
		},
		{
			name:  "equipped copies do not count",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 1, Equipped: true}}, count: 1, notShot: true,
			wantState: botclient.OrderClaimed, wantPhase: craftIdle,
		},
		{
			name:  "carried for a crafted order",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 1}}, count: 1, crafted: true, clanMade: 1,
			wantState: botclient.OrderClaimed, wantPhase: craftDeposit, wantClanMade: 1,
		},
		{
			name: "materials carried: crafted, not filled",
			items: []Item{
				{ObjectID: 200, TemplateID: ironOre, Count: 2}, {ObjectID: 300, TemplateID: steel, Count: 1},
			},
			count: 1, wantState: botclient.OrderClaimed, wantPhase: craftMake,
		},
		{
			name:  "planned without the list: not filled",
			items: []Item{{ObjectID: 300, TemplateID: steel, Count: 3}}, count: 3, noList: true, notShot: true,
			wantState: botclient.OrderClaimed, wantPhase: craftDeposit,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigWith(t, rigOpts{shot: !tt.notShot}, append([]Item{adena(1000)}, tt.items...)...)
			if tt.clanMade > 0 {
				r.c.c.clanMade = map[int32]int64{steel: tt.clanMade}
			}
			board := r.board
			var first botclient.OrderID
			if tt.crafted {
				first, _ = board.Post(clanID, "Member", steel, 1)
				board.MaterialsIn(clanID, first)
				board.Claim(clanID, first, selfID, t0)
				board.Crafted(clanID, first, selfID, t0)
			}
			id, _ := board.Post(clanID, "Member", steel, tt.count)
			board.MaterialsIn(clanID, id)
			now := at(time.Minute)
			r.status.Known, r.status.Contents = true, nil
			if tt.stored > 0 {
				r.status.Contents = []WhItem{{ObjectID: 0x10000500, TemplateID: steel, Count: tt.stored}}
			}
			r.c.plan(now, !tt.noList)
			if delivered := board.Owned(clanID, "Member")[steel] == tt.count; delivered != tt.wantDelivered {
				t.Fatalf("owned %v, want delivered %v", board.Owned(clanID, "Member"), tt.wantDelivered)
			}
			if !tt.wantDelivered {
				var got botclient.CraftOrder
				for _, o := range board.Orders(clanID, now) {
					if o.ID == id {
						got = o
					}
				}
				if got.State != tt.wantState || got.Crafter != selfID {
					t.Fatalf("order %+v, want %v by the crafter", got, tt.wantState)
				}
			}
			y := &r.c.c
			if got := y.clanMade[steel]; got != tt.wantClanMade {
				t.Fatalf("clanMade %d, want %d", got, tt.wantClanMade)
			}
			if y.phase != tt.wantPhase {
				t.Fatalf("phase %v, want %v", y.phase, tt.wantPhase)
			}
			if _, ok := y.delivering[id]; ok != (tt.wantState == botclient.OrderCrafted) {
				t.Fatalf("delivering %v, order %d noted %v", y.delivering, id, ok)
			}
			if tt.crafted && y.delivering[first] != 1 {
				t.Fatalf("delivering %v, want the crafted order's steel", y.delivering)
			}
		})
	}
}
