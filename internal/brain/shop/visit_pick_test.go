package shop

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// nearby is a second merchant, spawned at X=500, nearer the bot than the grocer
// (X=1000), that sells the potion and the dye only.
const nearby = int32(30002)

// withNearby adds the nearby merchant to the rig's travel map.
func (r *rig) withNearby() {
	r.t.Helper()
	dp := datapackOf()
	dp.Spawnlist.Makers[0].Spawns = append(dp.Spawnlist.Makers[0].Spawns,
		datapack.Spawn{NPCID: nearby, Positions: []datapack.Position{{X: 500}}})
	dp.NPCs[nearby] = datapack.NPC{Type: "Merchant"}
	dp.BuyLists = append(dp.BuyLists, datapack.BuyList{ID: 2, NPCID: nearby, Products: []datapack.Product{
		{ItemID: lesser, Price: 20}, {ItemID: dye, Price: 1000},
	}})
	r.tm = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// party is the party feature's answers as a test sets them: no leash, and the
// spawns the walk test lets through.
type party struct{ walk bool }

func (party) TownLeash(time.Time) errand.Leash { return errand.LeashNone }

func (p party) SpawnWalk(time.Time) func(botclient.Point) bool {
	return func(botclient.Point) bool { return p.walk }
}

// quiet is a bag with nothing due from the persona's own supplies, so that the
// wants of a test are the ones it gives the needs list.
func (r *rig) quiet(extra ...botclient.Item) {
	r.t.Helper()
	r.bag(append([]botclient.Item{adena(100000), stack(soe, 5), stack(lesser, 500), stack(soulshot, 1000), stack(spiritshot, 1000)}, extra...)...)
}

// TestVisitPicksByTier checks the pick's order across two merchants: the first
// tier's merchant even where a later tier's is nearer, and the gear goal's merchant
// (Hooks.ShopGoal, narrowed by Hooks.MerchantGoal) before a nearer merchant of the
// same tier.
func TestVisitPicksByTier(t *testing.T) {
	tests := []struct {
		name  string
		wants []needs.Want
		goal  []int32
		// narrow is what Hooks.MerchantGoal answers; nil leaves the hook off.
		narrow []int32
		want   int32
	}{
		{
			name:  "the first tier's merchant before a nearer one of a later tier",
			wants: []needs.Want{want(needs.TierSupplies, soe, 3), want(needs.TierGear, dye, 1)},
			want:  merchant,
		},
		{
			name:  "the nearer merchant of the first tier",
			wants: []needs.Want{want(needs.TierSupplies, soe, 7), want(needs.TierSupplies, lesser, 600)},
			want:  nearby,
		},
		{
			name:  "the goal's merchant before a nearer one of its tier",
			wants: []needs.Want{want(needs.TierSupplies, soe, 7), want(needs.TierSupplies, lesser, 600)},
			goal:  []int32{soe},
			want:  merchant,
		},
		{
			name:   "the goal narrowed by the hook",
			wants:  []needs.Want{want(needs.TierSupplies, soe, 7), want(needs.TierSupplies, lesser, 600)},
			goal:   []int32{soe, lesser},
			narrow: []int32{soe},
			want:   merchant,
		},
		{
			name:  "the goal both merchants sell",
			wants: []needs.Want{want(needs.TierSupplies, soe, 7), want(needs.TierSupplies, lesser, 600)},
			goal:  []int32{soe, lesser},
			want:  nearby,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Supply = botclient.SupplyPolicy{} })
			r.withNearby()
			r.quiet()
			r.provider("test", 0, tt.wants...)
			r.visiting()
			h := r.s.Hooks()
			if tt.goal != nil {
				h.ShopGoal = func() []int32 { return tt.goal }
			}
			if tt.narrow != nil {
				h.MerchantGoal = func([]int32) []int32 { return tt.narrow }
			}
			if !r.s.start(t0) {
				t.Fatal("no visit")
			}
			if got := r.s.vis.v.NPCID(); got != tt.want {
				t.Errorf("visit to %d, want %d", got, tt.want)
			}
		})
	}
}

// TestVisitLoadSendsHome checks the hook of the load trip: with one junk stack
// under SellAt and nothing wanted, a load that sends the bot home starts a visit
// that sells, and a hook that answers no, or none, starts none.
func TestVisitLoadSendsHome(t *testing.T) {
	yes, no := func() bool { return true }, func() bool { return false }
	tests := []struct {
		name string
		hook func() bool
		sell bool
	}{
		{name: "the load sends the bot home", hook: yes, sell: true},
		{name: "no load", hook: no},
		{name: "the hook off"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Shop.SellAt = 5 })
			r.quiet(stack(shortSword, 3))
			r.visiting()
			r.s.Hooks().LoadSendsHome = tt.hook
			started := r.s.start(t0)
			if started != tt.sell || started && !r.s.vis.sell {
				t.Errorf("start = %v, sell %v, want a visit that sells: %v", started, r.s.vis.sell, tt.sell)
			}
		})
	}
}

// TestVisitNoSell checks a merchant whose page buys nothing is no visit to sell
// at: the want brings the bot there, and the junk stays.
func TestVisitNoSell(t *testing.T) {
	for _, noSell := range []bool{false, true} {
		r := newRig(t, nil)
		r.bag(adena(100000), stack(shortSword, 3))
		r.tm.NoSell()[merchant] = noSell
		r.visiting()
		if !r.s.start(t0) || r.s.vis.v.NPCID() != merchant {
			t.Fatalf("noSell %v: no visit to the grocer", noSell)
		}
		if r.s.vis.sell == noSell {
			t.Errorf("noSell %v: the visit sells %v", noSell, r.s.vis.sell)
		}
	}
}

// TestVisitReach checks the spawns a visit goes to out of sight: a spawn beyond
// Reach of the bot but within it of its town's gatekeeper, and what the party
// lets through.
func TestVisitReach(t *testing.T) {
	tests := []struct {
		name  string
		reach int32
		keeps bool
		party errand.Party
		start bool
	}{
		{name: "within reach", reach: 2000, start: true},
		{name: "beyond reach", reach: 500},
		{name: "beyond reach, within it of the town's gatekeeper", reach: 500, keeps: true, start: true},
		{name: "the party lets the spawn through", reach: 2000, party: party{walk: true}, start: true},
		{name: "the party refuses the spawn", reach: 2000, party: party{}},
		{name: "the party refuses the town's reach too", reach: 500, keeps: true, party: party{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Shop.Reach = tt.reach })
			r.bag(adena(100000))
			if tt.keeps {
				dp := datapackOf()
				dp.Spawnlist.Makers[0].Spawns = append(dp.Spawnlist.Makers[0].Spawns,
					datapack.Spawn{NPCID: gatekeeper, Positions: []datapack.Position{{X: 800}}})
				dp.NPCs[gatekeeper] = datapack.NPC{Type: "Gatekeeper"}
				dp.Teleports = gatekeeperTeleports(gatekeeper)
				r.tm = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
			}
			r.visitingWith(tt.party)
			if got := r.s.start(t0); got != tt.start {
				t.Errorf("start = %v, want %v", got, tt.start)
			}
		})
	}
}

// TestVisitFailed checks a merchant is given up on, and shunned, only when its
// page lacked every link the visit came for: a page that lacks the link left after
// a window the visit asked for and had answered is an end.
func TestVisitFailed(t *testing.T) {
	tests := []struct {
		name string
		// sold is a visit that sells the junk sword first, whose sell link and window
		// the merchant answers.
		sold bool
		gave bool
	}{
		{name: "a page with no link", gave: true},
		{name: "a page that lacks the link left after a window", sold: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.bag(adena(100000), stack(lesser, 0), stack(shortSword, 3))
			if !tt.sold {
				r.bag(adena(100000), stack(lesser, 0))
			}
			log := r.visiting()
			r.inSight()
			now := t0
			next := func(want botclient.ActionKind) {
				t.Helper()
				a, ok := r.s.Rule(now)
				if !ok || a.Kind() != want {
					t.Fatalf("Rule = %v %v, want a frame of kind %v", a.Kind(), ok, want)
				}
				r.sent(a, now)
			}
			next(botclient.ActSelect)
			r.w.Target = grocer
			next(botclient.ActTalk)
			if tt.sold {
				r.page(errand.NPCBypass(grocer, "sell"))
				r.s.Event(botclient.NpcHtmlMessage{ObjectID: grocer})
				next(botclient.ActBypass)
				r.s.Event(botclient.SellList{Items: []botwire.ShopItem{{ObjectID: stack(shortSword, 3).ObjectID, TemplateID: shortSword, Count: 3}}})
				next(botclient.ActSellItem)
				r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: stack(shortSword, 3)}}}, now)
				r.s.Event(botclient.InventoryUpdate{})
				r.s.vis.v.Reopen(true)
			}
			r.page()
			if !tt.sold {
				r.s.Event(botclient.NpcHtmlMessage{ObjectID: grocer})
			}
			if _, ok := r.s.Rule(now); ok || r.s.Active() {
				t.Fatal("the visit goes on with no link left")
			}
			if gave := bytes.Contains(log.Bytes(), []byte("reason=no_link")); gave != tt.gave {
				t.Errorf("gave up %v (%q), want %v", gave, log.String(), tt.gave)
			}
			if shunned := r.s.shunned.Held(merchant, now); shunned != tt.gave {
				t.Errorf("shunned %v, want %v", shunned, tt.gave)
			}
		})
	}
}
