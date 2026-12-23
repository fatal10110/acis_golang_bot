package botclient_test

// The supply trip (docs/items.md section 7): what starts it, the Scroll of
// Escape and the walk and the gatekeeper that take the bot home, and what
// ends it.

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// supplyMob is a monster at the supply trip's spot, supplyMobNPC its template.
const (
	supplyMob    int32 = 0x20000031
	supplyMobNPC int32 = 20102
)

// supplyScroll is the Scroll of Escape in the bag.
func supplyScroll() botclient.Event { return itemGained(scrollEscapeObj, scrollEscape, 1) }

// recall is the cast of the Scroll of Escape's skill (2013), 20 seconds long.
var recall = botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2013, HitTime: 20 * time.Second}

// tripFrame is a frame a bot wrote, decoded, with the rule that wrote it and
// how long after the start of the play.
type tripFrame struct {
	at   time.Duration
	rule string
	p    botwire.ClientPacket
}

// timed plays s on for d and returns the frames written, decoded, those the
// rules wrote only: the pacer's own (a position report) carry no rule.
func (s *spec) timed(d time.Duration) []tripFrame {
	s.t.Helper()
	from := s.now
	var out []tripFrame
	for _, f := range s.played(d) {
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			s.t.Fatal(err)
		}
		if f.Rule != "" {
			out = append(out, tripFrame{f.At.Sub(from), f.Rule, p})
		}
	}
	return out
}

// byRule returns the frames of rule.
func byRule(frames []tripFrame, rule string) []tripFrame {
	var out []tripFrame
	for _, f := range frames {
		if f.rule == rule {
			out = append(out, f)
		}
	}
	return out
}

// reads returns the frames that use item obj.
func reads(frames []tripFrame, obj int32) []tripFrame {
	var out []tripFrame
	for _, f := range frames {
		if u, ok := f.p.(botwire.ClientUseItem); ok && u.ObjectID == obj {
			out = append(out, f)
		}
	}
	return out
}

// walks returns the frames that move the bot.
func walks(frames []tripFrame) []tripFrame {
	var out []tripFrame
	for _, f := range frames {
		if _, ok := f.p.(botwire.ClientMoveBackwardToLocation); ok {
			out = append(out, f)
		}
	}
	return out
}

// untilRule plays s on to the next frame of rule and returns it, and fails
// the spec when none comes within the bound.
func (s *spec) untilRule(within time.Duration, rule string) botwire.ClientPacket {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		if r, p := s.next(deadline.Sub(s.now)); r == rule {
			return p
		}
	}
}

// Features: supplytrip, shop, loot.
//
// TestSpecSupplyCause: the causes a supply trip owns start it, each with the
// numbers that bound it: a consumable that runs out within ReturnMinutes of
// fighting (two potions last, one does not), the potions the bot carried
// gone (and no trip for a bot that never carried any), and a load past
// ReturnLoad with ShedMin of the limit to sell. Each trip buys or sells at a
// merchant, and so needs the shop.
func TestSpecSupplyCause(t *testing.T) {
	const potion, junk int32 = 0x30000001, 0x30000003
	const ore int32 = 1864
	tests := []struct {
		name string
		// potions and junk are the stacks carried, load the weight carried.
		potions, junk, load int32
		// gone: the potions are used up after the bot carried them.
		gone   bool
		noShop bool
		edit   func(*botclient.BrainConfig)
		trips  bool
	}{
		{name: "stocked", potions: 20},
		{name: "ReturnMinutes 0 never", potions: 1, edit: func(c *botclient.BrainConfig) { c.Persona.Supply.ReturnMinutes = 0 }},
		{name: "potions run out within ReturnMinutes", potions: 1, trips: true},
		{name: "potions last past ReturnMinutes", potions: 2},
		{name: "potions run out, with no shop", potions: 1, noShop: true},
		{name: "potions gone", potions: 20, gone: true, trips: true},
		{name: "potions gone, with no shop", potions: 20, gone: true, noShop: true},
		{name: "potions never carried"},
		{name: "past ReturnLoad with ShedMin to sell", potions: 20, junk: 1000, load: 60001, trips: true},
		{name: "past ReturnLoad with ShedMin to sell, with no shop", potions: 20, junk: 1000, load: 60001, noShop: true},
		{name: "past ReturnLoad, under ShedMin to sell", potions: 20, junk: 999, load: 66500},
		{name: "under ReturnLoad", potions: 20, junk: 1000, load: 60000},
		{
			name: "past ReturnLoad, the trip in town hook takes ShedMin off", potions: 20, load: 60001, trips: true,
			edit: func(c *botclient.BrainConfig) {
				c.Persona.Supply.HandOff = func(*botclient.World) int64 { return 10000 }
			},
		},
		{
			name: "past ReturnLoad, selling off: nothing to shed", potions: 20, junk: 1000, load: 60001,
			edit: func(c *botclient.BrainConfig) { c.Persona.Shop.SellAt = 0 },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := supplyConfig(t)
			botclient.SetWeights(cfg.Travel, map[int32]int32{botclient.LesserPotion: 5, ore: 10})
			if tc.noShop {
				cfg = without(cfg, botclient.FeatureShop)
			}
			if tc.edit != nil {
				tc.edit(&cfg)
			}
			s := newSpec(t, cfg)
			self := me(0, 5, 0)
			self.Pos, self.MaxLoad, self.Load = botclient.GateFrom, 100000, tc.load
			evs := []botclient.Event{self, itemGained(0x30000002, 57, 5000)}
			if tc.potions > 0 {
				evs = append(evs, itemGained(potion, botclient.LesserPotion, tc.potions))
			}
			if tc.junk > 0 {
				evs = append(evs, itemGained(junk, ore, tc.junk))
			}
			s.enter(evs...)
			if tc.gone {
				s.framesFor(time.Minute)
				s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: potion, TemplateID: botclient.LesserPotion}}}})
			}
			if got := len(byRule(s.timed(3*time.Minute), "supply")) > 0; got != tc.trips {
				t.Fatalf("supply trip = %v, want %v", got, tc.trips)
			}
		})
	}
}

// supplyBag is the bag of a supply trip's bot: its adena, 20 potions and
// items.
func supplyBag(items ...botclient.Item) botclient.ItemList {
	bag := []botclient.Item{
		{ObjectID: 0x30000002, TemplateID: 57, Count: 5000},
		{ObjectID: 0x30000001, TemplateID: botclient.LesserPotion, Count: 20},
	}
	return botclient.ItemList{Items: append(bag, items...)}
}

// Features: supplytrip, shots, shop.
//
// TestSpecSupplyCauseShots: the soulshots of the weapon in the bot's hand
// start a trip once they run out within ReturnMinutes of fighting, at the
// rate of one a swing of the sword (40 a minute, 400 in ten): 399 do, 400 do
// not; none carried is no cause (a bot that could not buy them farms
// without).
func TestSpecSupplyCauseShots(t *testing.T) {
	tests := []struct {
		name    string
		wielded bool
		shots   int32
		noShop  bool
		trips   bool
	}{
		{name: "none carried", wielded: true},
		{name: "one", wielded: true, shots: 1, trips: true},
		{name: "under ten minutes", wielded: true, shots: 399, trips: true},
		{name: "ten minutes", wielded: true, shots: 400},
		{name: "well over", wielded: true, shots: 700},
		{name: "the sword in the bag", shots: 100},
		{name: "under ten minutes, with no shop", wielded: true, shots: 399, noShop: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := supplyConfig(t)
			if tc.noShop {
				cfg = without(cfg, botclient.FeatureShop)
			}
			s := newSpec(t, cfg)
			self := me(0, 5, 0)
			self.Pos, self.MaxLoad = botclient.GateFrom, 100000
			l := armedWith(tc.wielded, tc.shots)
			l.Items = append(l.Items, supplyBag().Items...)
			s.enter(self, l)
			if got := len(byRule(s.timed(3*time.Minute), "supply")) > 0; got != tc.trips {
				t.Fatalf("supply trip = %v, want %v", got, tc.trips)
			}
		})
	}
}

// Features: supplytrip, shop.
//
// TestSpecSupplyCauseReagents: the reagent of a skill the bot knows starts a
// trip once it carries some but fewer than ReagentCastsMin casts of it (19
// Spirit Ore of the 20 of Major Heal do, 20 do not), and only when a spawned
// merchant sells it; none carried is no cause.
func TestSpecSupplyCauseReagents(t *testing.T) {
	const merchant int32 = 30081
	tests := []struct {
		name    string
		ore     int32
		unsold  bool
		noSkill bool
		trips   bool
	}{
		{name: "none carried"},
		{name: "one", ore: 1, trips: true},
		{name: "under 20 casts", ore: 19, trips: true},
		{name: "20 casts", ore: 20},
		{name: "sold by no spawned merchant", ore: 19, unsold: true},
		{name: "the skill unknown", ore: 19, noSkill: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := supplyConfig(t)
			cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "s", Center: datapack.Point{X: botclient.GateFrom.X}, MinLevel: 58, MaxLevel: 62, MaximumNPCs: 9}}, 1)
			sells := []datapack.Product{{ItemID: botclient.LesserPotion, Price: 103}, {ItemID: wantsOre, Price: 400}}
			spawns := map[int32][]botclient.Point{merchant: {botclient.GateFrom}}
			if tc.unsold {
				spawns = nil
			}
			botclient.AddShops(cfg.Travel, spawns, datapack.BuyList{ID: 1, NPCID: merchant, Products: sells})
			withReagents(&cfg)
			s := newSpec(t, cfg)
			self := me(classBishop, 60, 0)
			self.Pos, self.MaxLoad = botclient.GateFrom, 100000
			evs := []botclient.Event{self, supplyBag(stack(112, wantsOre, tc.ore))}
			if !tc.noSkill {
				evs = append(evs, knows(wantsMajorHeal))
			}
			s.enter(evs...)
			if got := len(byRule(s.timed(3*time.Minute), "supply")) > 0; got != tc.trips {
				t.Fatalf("supply trip = %v, want %v", got, tc.trips)
			}
		})
	}
}

// Features: supplytrip, townhops, spots.
//
// TestSpecSupplyCauseTownSpell: the end of a rotating town bot's farming spell
// sends it home on a supply trip with nothing else due, at the check that
// follows it and not before. The town bot's spell is a minute in town and then
// the farming spell (five minutes, or an hour).
func TestSpecSupplyCauseTownSpell(t *testing.T) {
	const farm = 5 * time.Minute
	rotating := func(cfg *botclient.BrainConfig, spell time.Duration) {
		cfg.Persona.Town, cfg.Persona.Newbie.MaxLevel = botclient.TownPersona().Town, 0
		cfg.Persona.Town.StayMin, cfg.Persona.Town.StayMax = time.Minute, time.Minute
		cfg.Persona.Town.FarmMin, cfg.Persona.Town.FarmMax = spell, spell
	}
	tests := []struct {
		name  string
		spell time.Duration
		trips bool
	}{
		{name: "a farming spell over", spell: farm, trips: true},
		{name: "a farming spell not over", spell: time.Hour},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			supplyCauseSpell(t, rotating, time.Minute, tc.spell, farm+3*time.Minute, tc.trips)
		})
	}
}

// Features: supplytrip, workshop, spots.
//
// TestSpecSupplyCauseSpell: the end of a workshop's hunting spell sends a bot
// home on a supply trip with nothing else due, at the check that follows it and
// not before. The workshop's spell is five minutes of hunting.
func TestSpecSupplyCauseSpell(t *testing.T) {
	const farm = 5 * time.Minute
	workshop := func(cfg *botclient.BrainConfig, spell time.Duration) {
		cfg.Persona.Workshop = botclient.WorkshopPersona().Workshop
		cfg.Persona.Workshop.HuntMin, cfg.Persona.Workshop.HuntMax = spell, spell
		cfg.Persona.Workshop.TownMin, cfg.Persona.Workshop.TownMax = time.Hour, time.Hour
	}
	tests := []struct {
		name  string
		spell time.Duration
		trips bool
	}{
		{name: "a hunting spell over", spell: farm, trips: true},
		{name: "a hunting spell not over", spell: time.Hour},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			supplyCauseSpell(t, workshop, 0, tc.spell, farm+3*time.Minute, tc.trips)
		})
	}
}

// supplyCauseSpell plays a supplyConfig bot at its spot, its spell set by edit to
// spell and started at from, for within, and fails the spec unless it takes a
// supply trip exactly when trips, and then at the first check after the spell's end.
func supplyCauseSpell(t *testing.T, edit func(*botclient.BrainConfig, time.Duration), from, spell, within time.Duration, trips bool) {
	t.Helper()
	cfg := supplyConfig(t)
	// The spot has no monster to kill: the bot holds it all the same.
	cfg.Persona.Spots.Idle = 4 * time.Hour
	edit(&cfg, spell)
	s := newSpec(t, cfg)
	self := me(0, 5, 0)
	self.Pos, self.MaxLoad = botclient.GateFrom, 100000
	s.enter(self, supplyBag())
	frames := byRule(s.timed(within), "supply")
	if got := len(frames) > 0; got != trips {
		t.Fatalf("supply trip = %v, want %v: %v", got, trips, frames)
	}
	if trips {
		over := from + spell
		if at := frames[0].at; at < over || at > over+botclient.SupplyCheck+10*time.Second {
			t.Errorf("the trip began %s in, want at the first check after the spell's end at %s", at, over)
		}
	}
}

// Features: supplytrip, trip, deathpenalty, gear, warehouse, shop.
//
// TestSpecSupplyCauseOfFeature: the causes that belong to another feature
// start the trip the same way, and each stops with its number: a death
// penalty with no Scroll: Recovery in the bag, the adena that pays the gear
// goal, a load in the half-speed band under a kept stack with a keeper in
// town.
func TestSpecSupplyCauseOfFeature(t *testing.T) {
	const recovery int32 = 8594
	tests := []struct {
		name   string
		config func(*testing.T) botclient.BrainConfig
		adena  int32
		load   int32
		more   []botclient.Event
		trips  bool
	}{
		{name: "a death penalty", config: penalized, adena: 100000, more: []botclient.Event{botclient.EtcStatusUpdate{DeathPenalty: 1}}, trips: true},
		{name: "a death penalty, a Scroll: Recovery carried", config: penalized, adena: 100000, more: []botclient.Event{botclient.EtcStatusUpdate{DeathPenalty: 1}, itemGained(0x30000050, recovery, 1)}},
		{name: "a death penalty, the scroll's price unpaid", config: penalized, adena: 100, more: []botclient.Event{botclient.EtcStatusUpdate{DeathPenalty: 1}}},
		{name: "no death penalty", config: penalized, adena: 100000},
		{name: "the gear goal paid", config: buyer, adena: 100000, trips: true},
		{name: "the gear goal unpaid", config: buyer, adena: 500},
		{name: "half speed under a kept stack", config: keeping, adena: 100000, load: 67000, more: []botclient.Event{itemGained(0x30000040, turekMaterial, 1000)}, trips: true},
		{name: "under the half-speed band", config: keeping, adena: 100000, load: 30000, more: []botclient.Event{itemGained(0x30000040, turekMaterial, 1000)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, tc.config(t))
			self := me(0, 10, 0)
			self.Pos, self.Load, self.MaxLoad = turek, tc.load, 100000
			s.enter(append([]botclient.Event{self, itemGained(0x30000002, 57, tc.adena), supplyScroll()}, tc.more...)...)
			frames := s.timed(time.Minute)
			if got := len(reads(byRule(frames, "supply"), scrollEscapeObj)) > 0; got != tc.trips {
				t.Fatalf("Scroll of Escape read = %v, want %v", got, tc.trips)
			}
		})
	}
}

// Features: supplytrip, trip.
//
// TestSpecSupplyScroll: a bot with a Scroll of Escape reads it once, by the
// supply rule, within the check that finds its cause; every rule after the
// read is held until the teleport, though a monster hits the bot in combat
// while the recall runs and after its cast; the teleport ends the trip as an
// arrival in town, once, and the bot sends no scroll after it.
func TestSpecSupplyScroll(t *testing.T) {
	arrivals := 0
	cfg := supplyConfig(t)
	cfg.Persona.Supply.InTown = func(*botclient.World) { arrivals++ }
	s := newSpec(t, cfg)
	s.runsOutOfPotions(supplyScroll())
	gone := s.now
	if use, ok := s.untilRule(30*time.Second, "supply").(botwire.ClientUseItem); !ok || use.ObjectID != scrollEscapeObj {
		t.Fatalf("the supply rule wrote %#v, want the Scroll of Escape read", use)
	}
	if late := s.now.Sub(gone); late > botclient.SupplyCheck+10*time.Second {
		t.Fatalf("the scroll was read %s after the cause, want within a check", late)
	}
	// The recall runs, and a monster hits the bot while it does: the bot is in
	// combat, where rule "attacked" would answer each hit were it not held.
	s.feed(recall, monster(supplyMob, supplyMobNPC, botclient.Point{X: botclient.GateFrom.X + 100}), botclient.AutoAttackStart{ObjectID: selfID})
	hit := botclient.Attack{AttackerID: supplyMob, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 1}}}
	var held []tripFrame
	for range 4 {
		s.feed(hit)
		held = append(held, s.timed(4*time.Second)...)
	}
	if len(held) > 0 {
		t.Fatalf("frames while the recall runs: %v, want every rule held", held)
	}
	// The cast ends at 20 s; the hold goes on past it, for the landing.
	land := botclient.Point{X: botclient.TravelDest}
	s.feed(hit)
	held = append(held, s.timed(5*time.Second)...)
	if len(held) > 0 {
		t.Fatalf("frames in the wait after the recall's cast: %v, want every rule held", held)
	}
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: land})
	after := s.timed(20 * time.Minute)
	if arrivals != 1 {
		t.Errorf("%d arrivals in town, want 1", arrivals)
	}
	if len(reads(after, scrollEscapeObj)) > 0 || len(byRule(after, "supply"))+len(byRule(after, "escape")) > 0 {
		t.Errorf("the trip went on after the teleport: %v", after)
	}
}

// Features: supplytrip, trip.
//
// TestSpecSupplyNoTeleport: a recall that takes the bot nowhere (it is held
// for the cast and escapeRetry past it, or past the read when no cast
// started) sends the trip walking, with no second scroll, though the bot
// carries one.
func TestSpecSupplyNoTeleport(t *testing.T) {
	tests := []struct {
		name string
		// cast is the recall's cast, none when the server refused it.
		cast time.Duration
	}{
		{name: "the cast ended", cast: 20 * time.Second},
		{name: "refused"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, supplyConfig(t))
			s.runsOutOfPotions(itemGained(scrollEscapeObj+1, scrollEscape, 1), supplyScroll())
			s.untilRule(30*time.Second, "supply")
			if tc.cast > 0 {
				s.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2013, HitTime: tc.cast})
			}
			// Held through the cast and the wait after it.
			wait := tc.cast + botclient.EscapeRetry
			if early := s.timed(wait - 3*time.Second); len(early) > 0 {
				t.Fatalf("frames within %s of the read: %v, want the hold", wait-3*time.Second, early)
			}
			frames := s.timed(20 * time.Second)
			if len(reads(frames, scrollEscapeObj)) > 0 || len(reads(frames, scrollEscapeObj+1)) > 0 {
				t.Errorf("a second scroll was read: %v", frames)
			}
			w := walks(byRule(frames, "supply"))
			if len(w) == 0 {
				t.Fatalf("no walk of the supply trip after the wait: %v", frames)
			}
			if w[0].at > 6*time.Second {
				t.Errorf("the walk began %s into the 20 s after the hold, want within a tick of it", w[0].at)
			}
			if to := w[0].p.(botwire.ClientMoveBackwardToLocation).To; to.X >= botclient.GateFrom.X {
				t.Errorf("the walk goes to %v, want toward the gatekeeper", to)
			}
		})
	}
}

// Features: supplytrip, combat.
//
// TestSpecSupplySafeWait: a monster that keeps hitting the bot holds the
// scroll back: none is read, the bot being out of combat, until
// Supply.SafeWait has passed since the trip began, and then the trip walks
// instead. Once the monster has stopped hitting for a while the scroll is
// read.
func TestSpecSupplySafeWait(t *testing.T) {
	hit := botclient.Attack{AttackerID: supplyMob, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 1}}}
	for _, stops := range []bool{false, true} {
		name := "the monster keeps hitting"
		if stops {
			name = "the monster stops hitting"
		}
		t.Run(name, func(t *testing.T) {
			s := newSpec(t, supplyConfig(t))
			s.runsOutOfPotions(supplyScroll(), monster(supplyMob, supplyMobNPC, botclient.Point{X: botclient.GateFrom.X + 100}))
			gone := s.now
			var supply []tripFrame
			for s.now.Sub(gone) < 4*time.Minute && len(supply) == 0 {
				if !stops || s.now.Sub(gone) < 20*time.Second {
					s.feed(hit)
				}
				supply = byRule(s.timed(3*time.Second), "supply")
				for i := range supply {
					supply[i].at += s.now.Sub(gone) - 3*time.Second
				}
			}
			if len(supply) == 0 {
				t.Fatal("the trip sent nothing")
			}
			first := supply[0]
			if stops {
				if _, ok := first.p.(botwire.ClientUseItem); !ok || first.at > 45*time.Second {
					t.Fatalf("first supply frame at %s: %#v, want the scroll read once the hits stopped", first.at, first.p)
				}
				return
			}
			if _, ok := first.p.(botwire.ClientMoveBackwardToLocation); !ok {
				t.Fatalf("first supply frame %#v, want a walk", first.p)
			}
			if first.at < 2*time.Minute || first.at > 2*time.Minute+30*time.Second {
				t.Fatalf("the trip walked %s after the cause, want after SafeWait (2m)", first.at)
			}
		})
	}
}

// Features: supplytrip, combat.
//
// TestSpecSupplyInCombat: a bot in combat with the monster that hits it
// answers the fight by rule "attacked" and reads no scroll, though the trip
// is due and SafeWait has passed. (The walk SafeWait gives out the bot
// out of combat is not seen in combat: recorded on #1160.)
func TestSpecSupplyInCombat(t *testing.T) {
	hit := botclient.Attack{AttackerID: supplyMob, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 1}}}
	s := newSpec(t, supplyConfig(t))
	s.runsOutOfPotions(supplyScroll(), monster(supplyMob, supplyMobNPC, botclient.Point{X: botclient.GateFrom.X + 100}))
	s.feed(botclient.AutoAttackStart{ObjectID: selfID})
	var frames []tripFrame
	for range 45 {
		s.feed(hit)
		frames = append(frames, s.timed(3*time.Second)...)
	}
	if len(byRule(frames, "attacked")) == 0 {
		t.Errorf("no frame of rule attacked in the fight: %v", frames)
	}
	if use := reads(frames, scrollEscapeObj); len(use) > 0 {
		t.Errorf("the scroll was read in combat: %v", use)
	}
}

// Features: supplytrip.
//
// TestSpecSupplyStandsUp: a seated bot stands before it reads the scroll,
// and reads it only once the stand-up has settled: the server queues an item
// cast behind a stand-up.
func TestSpecSupplyStandsUp(t *testing.T) {
	s := newSpec(t, supplyConfig(t))
	s.runsOutOfPotions(supplyScroll())
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	if p := s.untilRule(30*time.Second, "supply"); p != botwire.ClientPacket(botwire.ClientRequestActionUse{ID: 0}) {
		t.Fatalf("the supply rule wrote %#v, want the stand-up", p)
	}
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
	frames := s.timed(botclient.StoreStandSettle + 10*time.Second)
	use := reads(byRule(frames, "supply"), scrollEscapeObj)
	if len(use) != 1 {
		t.Fatalf("the scroll was read %d times after the stand-up: %v", len(use), frames)
	}
	if use[0].at < botclient.StoreStandSettle {
		t.Errorf("the scroll was read %s after the bot stood up, want after %s", use[0].at, botclient.StoreStandSettle)
	}
}

// frame plays s on to the next frame of want's type and returns it with the
// rule that wrote it, and fails the spec when none comes within the bound.
func (s *spec) frame(within time.Duration, want botwire.ClientPacket) (string, botwire.ClientPacket) {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		if r, p := s.next(deadline.Sub(s.now)); reflect.TypeOf(p) == reflect.TypeOf(want) {
			return r, p
		}
	}
}

// gatekeeperTrip plays the supply trip of a bot whose town only a gatekeeper
// reaches, begun, up to the destination it asks the gatekeeper for, and
// checks each frame is the supply rule's: the walk to the gatekeeper, its
// selection and talk, the page's link to the list, the list's link to the
// town. It returns the last frame.
func (s *spec) gatekeeperTrip() botwire.ClientRequestBypassToServer {
	s.t.Helper()
	for range 50 {
		rule, p := s.frame(time.Minute, botwire.ClientMoveBackwardToLocation{})
		if rule != "supply" {
			s.t.Fatalf("a walk of rule %q, want the supply trip's", rule)
		}
		m := p.(botwire.ClientMoveBackwardToLocation)
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(m.Origin), Dest: botclient.Point(m.To)})
		if m.To.X < 2200 {
			break
		}
	}
	s.feed(botclient.NPCInfo{ObjectID: supplyGK, NPCID: botclient.GateNPC, Pos: botclient.Point{X: 2000}})
	step := func(want botwire.ClientPacket) botwire.ClientPacket {
		s.t.Helper()
		rule, p := s.frame(time.Minute, want)
		if rule != "supply" {
			s.t.Fatalf("%#v written by rule %q, want the supply trip's", p, rule)
		}
		return p
	}
	if sel := step(botwire.ClientAction{}); sel.(botwire.ClientAction).ObjectID != supplyGK {
		s.t.Fatalf("selected %#v, want the gatekeeper", sel)
	}
	s.feed(botclient.MyTargetSelected{ObjectID: supplyGK})
	if talk := step(botwire.ClientAction{}); talk.(botwire.ClientAction).ObjectID != supplyGK {
		s.t.Fatalf("talked to %#v, want the gatekeeper", talk)
	}
	s.feed(botclient.NpcHtmlMessage{ObjectID: supplyGK, HTML: botclient.GatekeeperPage(supplyGK)})
	if list := step(botwire.ClientRequestBypassToServer{}); list.(botwire.ClientRequestBypassToServer).Command != "npc_536870921_teleport_request" {
		s.t.Fatalf("asked %#v, want the gatekeeper's list", list)
	}
	s.feed(botclient.NpcHtmlMessage{ObjectID: supplyGK, HTML: botclient.GatekeeperList(supplyGK, 2)})
	return step(botwire.ClientRequestBypassToServer{}).(botwire.ClientRequestBypassToServer)
}

// Features: supplytrip, trip.
//
// TestSpecSupplyGatekeeper: a bot with no scroll whose town lies across a
// wall walks to the gatekeeper, talks to it, opens its list and asks for
// the town's destination, all by the supply rule; the teleport ends the
// trip, the bot appears in town, and the trip sends nothing after it.
func TestSpecSupplyGatekeeper(t *testing.T) {
	s := newSpec(t, supplyConfig(t))
	s.runsOutOfPotions()
	if ask := s.gatekeeperTrip(); ask.Command != "npc_536870921_teleport 2" {
		t.Fatalf("asked %#v, want the town's destination", ask)
	}
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: botclient.TravelDest}})
	s.until(10*time.Second, botwire.ClientAppearing{})
	after := s.timed(20 * time.Minute)
	if got := byRule(after, "supply"); len(got) > 0 {
		t.Fatalf("the trip went on after the teleport: %v", got)
	}
}

// timedWalking is timed with the server's answer to each walk, the bot at the
// walk's destination at once: it plays on in steps of a second.
func (s *spec) timedWalking(d time.Duration) []tripFrame {
	s.t.Helper()
	var out []tripFrame
	from := s.now
	for s.now.Sub(from) < d {
		step := min(time.Second, d-s.now.Sub(from))
		at := s.now.Sub(from)
		for _, f := range s.timed(step) {
			f.at += at
			out = append(out, f)
			if m, ok := f.p.(botwire.ClientMoveBackwardToLocation); ok {
				s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(m.Origin), Dest: botclient.Point(m.To)})
			}
		}
	}
	return out
}

// Features: supplytrip, spots.
//
// TestSpecSupplyGap: a trip that ended where it began, by a teleport that
// took the bot elsewhere or a gatekeeper that never answered, starts no
// other for supplyTripGap, though its cause still holds and the bot is back
// at its spot; then the next check starts one. Only the teleport row holds
// supplyTripGap: after the gatekeeper that never answered the travel errand
// shuns its gatekeepers for a while, so that row holds the retry after a
// failed gatekeeper trip, and passes with the gap removed.
func TestSpecSupplyGap(t *testing.T) {
	tests := []struct {
		name string
		// ends plays the first trip on to its end, or to the last frame it
		// sent before: the gap runs from there at the earliest.
		ends func(s *spec)
	}{
		{name: "a teleport of another cause", ends: func(s *spec) {
			s.untilRule(30*time.Second, "supply")
			s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.GateFrom})
		}},
		{name: "a gatekeeper that never answers", ends: func(s *spec) { s.gatekeeperTrip() }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			arrivals := 0
			cfg := supplyConfig(t)
			cfg.Persona.Supply.InTown = func(*botclient.World) { arrivals++ }
			// The spot has no monster to kill: the bot holds it all the same.
			cfg.Persona.Spots.Idle = 4 * time.Hour
			s := newSpec(t, cfg)
			const potion int32 = 0x30000001
			self := me(0, 5, 0)
			self.Pos, self.MaxLoad = botclient.GateFrom, 100000
			// One potion runs out within ReturnMinutes, and stays so.
			s.enter(self, itemGained(0x30000002, 57, 5000), itemGained(potion, botclient.LesserPotion, 1))
			tc.ends(s)
			ended := s.now
			gap := botclient.SupplyTripGap
			if early := byRule(s.timedWalking(gap-time.Second), "supply"); len(early) > 0 {
				t.Fatalf("the supply rule wrote %v within the gap", early)
			}
			if late := byRule(s.timedWalking(3*time.Minute), "supply"); len(late) == 0 {
				t.Fatalf("no second trip within %s of the first", s.now.Sub(ended))
			}
			if arrivals != 0 {
				t.Errorf("%d arrivals in town, want none", arrivals)
			}
		})
	}
}

// walkingHome is penalized's bot, its town's merchant in Gludin, the nearest
// town of the Turek spot, over ground that connects the two.
func walkingHome(t *testing.T) botclient.BrainConfig {
	t.Helper()
	const merchant, recovery int32 = 30081, 8594
	// The walk to Gludin is built over, step by step along it.
	places := []botclient.Point{gludioSpawn, gludioGK}
	for i := range int32(6) {
		places = append(places, botclient.Point{X: turek.X + (gludinGK.X-turek.X)*i/5, Y: turek.Y + (gludinGK.Y-turek.Y)*i/5})
	}
	cfg := penalized(t)
	cfg.Nav = flatNav(t, places...)
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{merchant: {gludinGK}},
		datapack.BuyList{ID: 1, NPCID: merchant, Products: []datapack.Product{{ItemID: recovery, Price: 500}}})
	return cfg
}

// Features: supplytrip, deathpenalty.
//
// TestSpecSupplyWalk: a bot with a death penalty and no scroll walks to the
// nearest town, whose merchant sells the Scroll: Recovery, by the supply
// rule, and the trip ends where the walk does, within reach of its
// gatekeeper, as an arrival in town, once; the trip sends nothing after it.
func TestSpecSupplyWalk(t *testing.T) {
	arrivals := 0
	cfg := walkingHome(t)
	cfg.Persona.Supply.InTown = func(*botclient.World) { arrivals++ }
	s := newSpec(t, cfg)
	self := me(0, 10, 0)
	self.Pos, self.MaxLoad = turek, 100000
	s.enter(self, itemGained(0x30000002, 57, 100000), botclient.EtcStatusUpdate{DeathPenalty: 1})
	frames := s.timedWalking(15 * time.Minute)
	w := walks(byRule(frames, "supply"))
	if len(w) == 0 {
		t.Fatal("the supply trip never walked")
	}
	if first := w[0]; first.at > botclient.SupplyCheck+10*time.Second {
		t.Errorf("the walk began %s after the bot entered, want within a check", first.at)
	}
	last := w[len(w)-1].p.(botwire.ClientMoveBackwardToLocation).To
	if d := math.Hypot(float64(last.X-gludinGK.X), float64(last.Y-gludinGK.Y)); d > 700 {
		t.Errorf("the walk ended %.0f from the gatekeeper at %v, at %v", d, gludinGK, last)
	}
	if arrivals != 1 {
		t.Errorf("%d arrivals in town, want 1", arrivals)
	}
	for _, f := range frames {
		if f.rule == "supply" && f.at > w[len(w)-1].at+10*time.Second {
			t.Errorf("the trip went on after its walk: %v", f)
		}
	}
}

// Features: supplytrip.
//
// TestSpecSupplyTeleportWithNoTrip: a teleport of a bot on no trip, a
// restart or a game master's, is no arrival in town: the trip in town hook
// is not called, and the supply rule writes nothing for it.
func TestSpecSupplyTeleportWithNoTrip(t *testing.T) {
	arrivals := 0
	cfg := supplyConfig(t)
	cfg.Persona.Supply.InTown = func(*botclient.World) { arrivals++ }
	s := newSpec(t, cfg)
	self := me(0, 5, 0)
	self.Pos, self.MaxLoad = botclient.GateFrom, 100000
	s.enter(self, itemGained(0x30000002, 57, 5000), itemGained(0x30000001, botclient.LesserPotion, 20), supplyScroll())
	s.timed(30 * time.Second)
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: botclient.TravelDest}})
	if got := byRule(s.timed(5*time.Minute), "supply"); len(got) > 0 || arrivals != 0 {
		t.Fatalf("supply frames %v and %d arrivals after the teleport, want none", got, arrivals)
	}
}
