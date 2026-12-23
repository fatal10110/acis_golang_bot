package botclient_test

// The town preparation gate (docs/items.md section 7): a farmer arms it at
// its login, its respawn and its arrival in town on a supply trip, and
// claims no spot until it opens.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// preparedRules are the rules a prepared bot's frames are written by, in
// order, those of the shop and the spot rules only.
func preparedRules(frames []tripFrame) []string {
	var out []string
	for _, f := range frames {
		if f.rule == "shop" || f.rule == "spot" {
			if len(out) == 0 || out[len(out)-1] != f.rule {
				out = append(out, f.rule)
			}
		}
	}
	return out
}

// shopsFirst reports whether rules begin with the shop's frames: the gate
// held the spot back. shopThenSpot is the shop's frames and then the spot's:
// the gate opened when the visit was over. shopless is the spot's frames
// only: it was open.
func shopsFirst(rules []string) bool { return len(rules) > 0 && rules[0] == "shop" }

func shopThenSpot(rules []string) bool {
	return len(rules) == 2 && rules[0] == "shop" && rules[1] == "spot"
}

func shopless(rules []string) bool { return len(rules) == 1 && rules[0] == "spot" }

// potionsTo is the bag's stack of potions with n in it.
func potionsTo(n int32) botclient.InventoryUpdate {
	return botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: botclient.Item{ObjectID: potionID, TemplateID: botclient.LesserPotion, Count: n}}}}
}

// Features: supplytrip, shop, spots.
//
// TestSpecTownPrepLogin: a farmer that logs in short of a supply a
// merchant in reach sells, and with the adena to pay it, shops first and
// claims its spot only when the visit is over (the shop frames, then the
// spot: the gate opens on the end of the shop round). One stocked up to its trip
// targets, one that cannot pay and one whose supply no merchant sells claim
// their spot at once.
func TestSpecTownPrepLogin(t *testing.T) {
	tests := []struct {
		name    string
		potions int32
		adena   int32
		noShops bool
		opens   func([]string) bool
	}{
		{name: "short, sold in reach, paid", potions: 10, adena: 100000, opens: shopThenSpot},
		{name: "targets met", potions: 100, adena: 100000, opens: shopless},
		{name: "broke", potions: 10, opens: shopless},
		{name: "short of what no merchant sells", potions: 10, adena: 100000, noShops: true, opens: shopless},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := prepared(t)
			if tc.noShops {
				botclient.AddShops(cfg.Travel, nil)
			}
			s := newSpec(t, cfg)
			evs := []botclient.Event{me(botclient.ClassHumanMystic, 15, 0), itemGained(potionID, botclient.LesserPotion, tc.potions)}
			if tc.adena > 0 {
				evs = append(evs, itemGained(adenaStackID, adenaItem, tc.adena))
			}
			s.enter(evs...)
			if got := preparedRules(s.timed(30 * time.Second)); !tc.opens(got) {
				t.Fatalf("shop and spot frames in order: %v", got)
			}
		})
	}
}

// Features: supplytrip, shop, spots, orders.
//
// TestSpecTownPrepOrder: an order to go to a spot ends the preparation: the
// bot that was to shop first claims the spot at once, and buys nothing on
// the way.
func TestSpecTownPrepOrder(t *testing.T) {
	s := newSpec(t, prepared(t))
	s.enter(me(botclient.ClassHumanMystic, 15, 0), itemGained(potionID, botclient.LesserPotion, 10), itemGained(adenaStackID, adenaItem, 100000))
	if err := s.order(botclient.Command{Kind: botclient.CommandGo, Arg: "near"}); err != nil {
		t.Fatal(err)
	}
	if got := preparedRules(s.timed(30 * time.Second)); !shopless(got) {
		t.Fatalf("shop and spot frames in order: %v, want the spot's only", got)
	}
}

// Features: supplytrip, shop, spots, death.
//
// TestSpecTownPrepRespawn: a farmer that respawns short of a supply is
// prepared again: it shops before it claims a spot. The same loss with no
// death is no cause to shop: the supply is over the share that sends a
// bot shopping.
func TestSpecTownPrepRespawn(t *testing.T) {
	tests := []struct {
		name  string
		dies  bool
		opens func([]string) bool
	}{
		{name: "dies", dies: true, opens: shopsFirst},
		{name: "does not die", opens: func(rules []string) bool { return len(rules) == 0 || shopless(rules) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, prepared(t))
			s.enter(me(botclient.ClassHumanMystic, 15, 0), itemGained(potionID, botclient.LesserPotion, 100), itemGained(adenaStackID, adenaItem, 100000))
			s.timedWalking(2 * time.Minute)
			if tc.dies {
				s.feed(botclient.Die{ObjectID: selfID}, potionsTo(10))
				s.timed(10 * time.Second)
				s.feed(botclient.Revive{ObjectID: selfID})
			} else {
				s.feed(potionsTo(10))
			}
			if got := preparedRules(s.timed(30 * time.Second)); !tc.opens(got) {
				t.Fatalf("shop and spot frames in order: %v", got)
			}
		})
	}
}

// arriving is a farmer of the Turek spot whose scroll lands it in Gludio,
// where the merchant by the gatekeeper sells the potions it carries.
func arriving(t *testing.T) botclient.BrainConfig {
	t.Helper()
	const merchant int32 = 30081
	cfg := penalized(t)
	cfg.Persona.Potions, cfg.Persona.Supply.Refill = []int32{botclient.LesserPotion}, 1
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{merchant: {gludioGK}},
		datapack.BuyList{ID: 1, NPCID: merchant, Products: []datapack.Product{{ItemID: botclient.LesserPotion, Price: 103}}})
	return cfg
}

// Features: supplytrip, shop, spots, trip.
//
// TestSpecTownPrepArrival: a farmer that lands in town on a supply trip,
// short of potions, shops before it claims its spot again.
func TestSpecTownPrepArrival(t *testing.T) {
	s := newSpec(t, arriving(t))
	self := me(0, 10, 0)
	self.Pos, self.MaxLoad = turek, 100000
	s.enter(self, itemGained(potionID, botclient.LesserPotion, 100), itemGained(adenaStackID, adenaItem, 100000), supplyScroll())
	s.timed(time.Minute)
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: potionID, TemplateID: botclient.LesserPotion}}}})
	if rule, _ := s.frame(30*time.Second, botwire.ClientUseItem{}); rule != "supply" {
		t.Fatalf("the scroll was read by rule %q, want supply", rule)
	}
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludioSpawn})
	if got := preparedRules(s.timed(30 * time.Second)); !shopsFirst(got) {
		t.Fatalf("shop and spot frames in order: %v", got)
	}
}
