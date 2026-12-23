package gear

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestRuleArmedBow holds the shop's visit for a bow just worn (present TestBrainArmedBowShops): a
// bot that wears a bow with few of its arrows carried has the next shop visit due at once, and
// not after the gap a visit that found no merchant waits (the server refuses every attack of a
// bow without arrows). The merchant stands far out of reach, so each search for him ends at once
// as a round; one round more after the wear is a visit due.
func TestRuleArmedBow(t *testing.T) {
	const (
		bow   = int32(92291)
		arrow = int32(92292)
	)
	dp := datapackOf()
	dp.Items[bow] = itemOf(bow, "Weapon", "lrhand", "BOW", 0, 100, datapack.Stats{PAtk: 100})
	dp.Items[arrow] = datapack.Item{ID: arrow, Type: "EtcItem", BodyPart: "lhand", Kind: "ARROW", Price: 2}
	dp.Stackable = map[int32]bool{arrow: true}
	dp.BuyLists[0].Products = []datapack.Product{{ItemID: arrow, Price: 2}}
	dp.Spawnlist.Makers[0].Spawns[0].Positions = []datapack.Position{{X: 900000}}
	archer := botclient.GearClass{Armor: "LIGHT", Weapons: []string{"BOW"}}
	items := []botclient.Item{
		{ObjectID: 1, TemplateID: bow, Count: 1, BodySlot: part(bigSword)},
		{ObjectID: 2, TemplateID: arrow, Count: 5},
		adena(30000),
	}
	r := newRigDP(t, dp, fighter, archer, items...)
	r.shop = shop.New(shop.Deps{
		World: r.w, Persona: r.p, Travel: r.cfg.Travel,
		Visitor: r.visitor(), Recorder: errand.NewRecorder(r.w, nil, nil),
	})
	r.rebuild()
	r.g.Wire(r.shop, nil, nil)

	r.shop.Rule(t0)
	if r.shop.Rounds() != 1 {
		t.Fatalf("rounds after the first search = %d, want 1 (arrows wanted, no merchant in reach)", r.shop.Rounds())
	}
	r.shop.Rule(t0.Add(time.Second))
	if r.shop.Rounds() != 1 {
		t.Fatalf("rounds = %d, want 1: the next search waits out its gap", r.shop.Rounds())
	}
	a, ok := r.g.Rule(t0.Add(2 * time.Second))
	if used(a, ok) != 1 {
		t.Fatalf("the gear errand uses %d, want the bow 1", used(a, ok))
	}
	r.g.Sent(a, t0.Add(2*time.Second))
	bowItem := r.w.Inventory.Items[1]
	bowItem.Equipped = true
	r.w.Inventory.Items[1] = bowItem
	if a, ok := r.g.Rule(t0.Add(3 * time.Second)); ok {
		t.Fatalf("bow worn: the gear errand uses %v", a.Kind())
	}
	r.shop.Rule(t0.Add(4 * time.Second))
	if r.shop.Rounds() != 2 {
		t.Errorf("rounds = %d, want 2: the visit for the bow's arrows is due at once", r.shop.Rounds())
	}
}
