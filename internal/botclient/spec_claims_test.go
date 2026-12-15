package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the ground loot and its claims: what of the ground the bot
// takes, and how the bots of one process keep off each other's items.

// Two ground items; of two seen at once the bot takes lootA first.
const (
	lootA int32 = 0x30000010
	lootB int32 = 0x30000011
)

// The templates of the ground items: adena, a potion and an item no persona
// keeps.
const (
	adenaTemplate int32 = 57
	potionItem    int32 = 1060
	stemTemplate  int32 = 1864
)

// otherBot and thirdBot are other bots of the process, otherPlayer a player
// who is none.
const (
	otherBot    int32 = 0x10000004
	otherPlayer int32 = 0x10000005
	thirdBot    int32 = 0x10000006
)

// lies is item id of template tpl lying at x.
func lies(id, tpl, x int32) botclient.GroundItem {
	return botclient.GroundItem{ObjectID: id, TemplateID: tpl, Pos: botclient.Point{X: x}, Stackable: true, Count: 1}
}

// seen is the item coming into sight, its dropper unknown.
func seen(it botclient.GroundItem) botclient.Event { return botclient.SpawnItem{Item: it} }

// dropped is dropper dropping the item.
func dropped(dropper int32, it botclient.GroundItem) botclient.Event {
	return botclient.DropItem{DropperID: dropper, Item: it}
}

// click is the frame that picks item id up from where the specs' bot stands.
func click(id int32) botwire.ClientAction { return botwire.ClientAction{ObjectID: id} }

// pickups plays s on for d and returns the items rule loot clicked, each
// once, in the order of the first clicks.
func (s *spec) pickups(d time.Duration) []int32 {
	s.t.Helper()
	var ids []int32
	for _, f := range s.played(d) {
		if f.Rule != "loot" {
			continue
		}
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			s.t.Fatal(err)
		}
		if a, ok := p.(botwire.ClientAction); ok && !slices.Contains(ids, a.ObjectID) {
			ids = append(ids, a.ObjectID)
		}
	}
	return ids
}

// claimConfig is a bot that shares claims with the other bots of its process.
func claimConfig(claims *botclient.GroundClaims) botclient.BrainConfig {
	cfg := specConfig()
	cfg.Ground = claims
	return cfg
}

// second is another bot of the process, of object id id, in the world.
func second(t *testing.T, claims *botclient.GroundClaims, id int32) *spec {
	t.Helper()
	s := newSpec(t, claimConfig(claims))
	ui := me(0, 20, 0)
	ui.ObjectID, ui.Name = id, "bot2"
	s.d.Enter(s.now, botclient.Self{ObjectID: id, Name: "bot2"}, ui)
	s.sent = append(s.sent, s.d.Sent()...)
	return s
}

// clickedA is a bot after lootA, which it has just clicked for the first
// time, and the claim table it shares.
func clickedA(t *testing.T) (*spec, *botclient.GroundClaims) {
	t.Helper()
	claims := botclient.NewGroundClaims()
	s := newSpec(t, claimConfig(claims))
	s.enter(me(0, 20, 0))
	s.feed(seen(lies(lootA, adenaTemplate, 20)))
	s.want(20*time.Second, "loot", click(lootA))
	return s, claims
}

// Features: loot.
//
// An item another bot of the process claims is passed over for the next one;
// a claim that bot has not renewed for 15 s is no claim. The bot first looks
// at an item it did not fight for 15 s after it sees it.
func TestSpecLootPassesOverClaimedItem(t *testing.T) {
	for _, tt := range []struct {
		name string
		// claimed is when the other bot last claimed lootA, after both
		// items came into sight; negative for never.
		claimed time.Duration
		want    int32
	}{
		{name: "no claim", claimed: -1, want: lootA},
		{name: "claim still held", claimed: 5 * time.Second, want: lootB},
		{name: "claim lapsed", claimed: 0, want: lootA},
	} {
		t.Run(tt.name, func(t *testing.T) {
			claims := botclient.NewGroundClaims()
			if tt.claimed >= 0 && !claims.Claim(lootA, otherBot, specStart.Add(tt.claimed)) {
				t.Fatal("claim refused")
			}
			s := newSpec(t, claimConfig(claims))
			s.enter(me(0, 20, 0))
			s.feed(seen(lies(lootA, adenaTemplate, 20)), seen(lies(lootB, adenaTemplate, 25)))
			s.want(20*time.Second, "loot", click(tt.want))
		})
	}
}

// Features: loot, combat.
//
// A claim holds for the drops of the bot's own fight too, which it looks at
// at once.
func TestSpecLootPassesOverClaimedDrop(t *testing.T) {
	claims := botclient.NewGroundClaims()
	if !claims.Claim(lootA, otherBot, specStart) {
		t.Fatal("claim refused")
	}
	s := newSpec(t, claimConfig(claims))
	s.enter(me(0, 20, 0), monster(wolfID, 20001, botclient.Point{X: 40}))
	s.feed(hitBy(wolfID)...)
	s.feed(botclient.Die{ObjectID: wolfID},
		dropped(wolfID, lies(lootA, adenaTemplate, 20)), dropped(wolfID, lies(lootB, adenaTemplate, 25)))
	s.want(10*time.Second, "loot", click(lootB))
}

// Features: loot, combat.
//
// The drop of the bot's own kill comes before an item it saw earlier and did
// not fight for.
func TestSpecGroundLootTakesItsKillFirst(t *testing.T) {
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0), monster(wolfID, 20001, botclient.Point{X: 40}))
	s.feed(seen(lies(lootA, adenaTemplate, 20)))
	s.feed(hitBy(wolfID)...)
	s.feed(botclient.Die{ObjectID: wolfID}, dropped(wolfID, lies(lootB, adenaTemplate, 25)))
	s.want(10*time.Second, "loot", click(lootB))
}

// Features: loot, party.
//
// Two bots of a process that see the same two items click different ones:
// items that came into sight, and the drops of a party mate's kill.
func TestSpecLootTwoBotsTakeDifferentItems(t *testing.T) {
	items := []botclient.GroundItem{lies(lootA, adenaTemplate, 20), lies(lootB, adenaTemplate, 25)}
	for _, tt := range []struct {
		name string
		evs  []botclient.Event
	}{
		{name: "items come into sight", evs: []botclient.Event{seen(items[0]), seen(items[1])}},
		{name: "a mate's kill", evs: []botclient.Event{
			leader,
			botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}},
			monster(wolfID, 20001, botclient.Point{X: 40}),
			botclient.Attack{AttackerID: leaderID, Hits: []botclient.AttackHit{{TargetID: wolfID, Damage: 50}}},
			botclient.Die{ObjectID: wolfID},
			dropped(wolfID, items[0]), dropped(wolfID, items[1]),
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			claims := botclient.NewGroundClaims()
			first := newSpec(t, claimConfig(claims))
			first.enter(me(0, 20, 0))
			other := second(t, claims, otherBot)
			first.feed(tt.evs...)
			other.feed(tt.evs...)
			first.want(20*time.Second, "loot", click(lootA))
			other.want(20*time.Second, "loot", click(lootB))
			// The first picks its item up: the other keeps its own.
			first.feed(botclient.GetItem{PickerID: selfID, ObjectID: lootA})
			if !claims.Claim(lootA, thirdBot, first.now) || claims.Claim(lootB, thirdBot, first.now) {
				t.Fatal("claims after the pick-up: want lootA free and lootB held")
			}
		})
	}
}

// Features: loot, session.
//
// A bot keeps its claim for as long as it keeps after the item: the claim
// runs from its last decision, not from its first.
func TestSpecLootKeepsClaimWhileAfterItem(t *testing.T) {
	s, claims := clickedA(t)
	if got := s.pickups(12 * time.Second); !slices.Equal(got, []int32{lootA}) {
		t.Fatalf("clicked %v, want %d still", got, lootA)
	}
	s.d.Logout(s.now)
	s.d.End(s.now)
	// 21 s after the first click: a claim not renewed since has lapsed.
	if claims.Claim(lootA, otherBot, s.now.Add(9*time.Second)) {
		t.Fatal("lootA is free 9 s after the bot was last after it")
	}
}

// Features: loot.
//
// A bot that gives an item up frees it for the other bots, without waiting
// for its claim to lapse.
func TestSpecLootFreesGivenUpItem(t *testing.T) {
	for _, tt := range []struct {
		name string
		// gives makes the bot give the item up.
		gives func(s *spec)
	}{
		{name: "its timeout ran out", gives: func(s *spec) { s.played(18 * time.Second) }},
		{name: "too heavy to carry", gives: func(s *spec) {
			s.feed(botclient.StatusUpdate{ObjectID: selfID, Set: botclient.StatusLoad | botclient.StatusMaxLoad, Load: 65000, MaxLoad: 100000})
			s.played(5 * time.Second)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, claims := clickedA(t)
			tt.gives(s)
			if !claims.Claim(lootA, otherBot, s.now) {
				t.Fatal("lootA is still claimed")
			}
		})
	}
}

// Features: loot.
//
// A bot whose claim lapsed and whose item another bot took over leaves it to
// that bot: it does not click the item while the other's claim runs, and that
// claim stands.
func TestSpecLootLeavesItemTakenOver(t *testing.T) {
	s, claims := clickedA(t)
	// The other bot's claim, made once this bot's has lapsed.
	if !claims.Claim(lootA, otherBot, s.now.Add(16*time.Second)) {
		t.Fatal("claim refused")
	}
	if got := s.pickups(10 * time.Second); got != nil {
		t.Fatalf("clicked %v, another bot's item", got)
	}
	if claims.Claim(lootA, thirdBot, s.now) {
		t.Fatal("the other bot's claim is gone")
	}
}

// Features: loot, session.
//
// A bot that stops looting, logged out or dead, holds its item for 15 s from
// its last click and no longer.
func TestSpecLootStoppedBotsClaimLapses(t *testing.T) {
	for _, tt := range []struct {
		name string
		stop func(s *spec)
	}{
		{name: "logged out", stop: func(s *spec) { s.d.Logout(s.now); s.d.End(s.now) }},
		{name: "died", stop: func(s *spec) {
			s.feed(botclient.Die{ObjectID: selfID})
			s.played(16 * time.Second)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, claims := clickedA(t)
			clicked := s.now
			tt.stop(s)
			if claims.Claim(lootA, otherBot, clicked.Add(14*time.Second)) {
				t.Fatal("lootA is free 14 s after the last click")
			}
			if !claims.Claim(lootA, otherBot, clicked.Add(16*time.Second)) {
				t.Fatal("lootA is still claimed 16 s after the last click")
			}
		})
	}
}

// Features: loot.
//
// An item that leaves the ground takes every claim with it, another bot's
// included: whoever sees it dropped again may claim it.
func TestSpecLootPickedUpItemLosesItsClaim(t *testing.T) {
	claims := botclient.NewGroundClaims()
	if !claims.Claim(lootA, otherBot, specStart) {
		t.Fatal("claim refused")
	}
	s := newSpec(t, claimConfig(claims))
	s.enter(me(0, 20, 0))
	s.feed(seen(lies(lootA, adenaTemplate, 20)))
	s.feed(botclient.GetItem{PickerID: otherPlayer, ObjectID: lootA})
	if !claims.Claim(lootA, thirdBot, s.now) {
		t.Fatal("lootA is still claimed")
	}
}

// Features: loot.
//
// Of the ground items it did not fight for, the bot takes what its persona
// says: none, those that fit it, or any; never its own drops or its junk,
// only within the loot radius and only while they lie in sight.
func TestSpecGroundLootByPolicy(t *testing.T) {
	adena, stem, potion := lies(lootA, adenaTemplate, 20), lies(lootA, stemTemplate, 20), lies(lootA, potionItem, 20)
	anyLoot := func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundAny }
	inParty := botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}}
	for _, tt := range []struct {
		name    string
		persona func(*botclient.Persona)
		evs     []botclient.Event
		takes   bool
	}{
		{name: "none leaves adena", persona: func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundNone }, evs: []botclient.Event{seen(adena)}},
		{name: "a fitting persona takes adena", evs: []botclient.Event{seen(adena)}, takes: true},
		{name: "a fitting persona leaves what it does not keep", evs: []botclient.Event{seen(stem)}},
		{name: "any takes it", persona: anyLoot, evs: []botclient.Event{seen(stem)}, takes: true},
		{name: "a fitting persona takes its potions", evs: []botclient.Event{seen(potion)}, takes: true},
		{
			name:    "a fitting persona leaves potions it does not drink",
			persona: func(p *botclient.Persona) { p.Potions = nil },
			evs:     []botclient.Event{seen(potion)},
		},
		{
			name: "a fitting persona takes what its keep hook holds",
			persona: func(p *botclient.Persona) {
				p.Holds = func(_ *botclient.World, it botclient.Item) botclient.Hold {
					return botclient.Hold{Keep: it.TemplateID == stemTemplate}
				}
			},
			evs: []botclient.Event{seen(stem)}, takes: true,
		},
		{name: "a player's drop", evs: []botclient.Event{dropped(otherPlayer, adena)}, takes: true},
		{name: "its own drop", evs: []botclient.Event{dropped(selfID, adena)}},
		{
			name:    "its junk",
			persona: func(p *botclient.Persona) { anyLoot(p); p.Loot.Junk = []int32{stemTemplate} },
			evs:     []botclient.Event{seen(stem)},
		},
		{name: "at the loot radius", evs: []botclient.Event{seen(lies(lootA, adenaTemplate, 1000))}, takes: true},
		{name: "out of the loot radius", evs: []botclient.Event{seen(lies(lootA, adenaTemplate, 1001))}},
		{name: "picked up by another", evs: []botclient.Event{seen(adena), botclient.GetItem{PickerID: otherPlayer, ObjectID: lootA}}},
		{name: "gone from sight", evs: []botclient.Event{seen(adena), botclient.DeleteObject{ObjectID: lootA}}},
		{name: "loot off", persona: func(p *botclient.Persona) { p.Loot.Pickup = false }, evs: []botclient.Event{seen(adena)}},
		{
			name:  "a finders keepers member takes it by default",
			evs:   []botclient.Event{leader, inParty, seen(adena)},
			takes: true,
		},
		{
			name:    "a finders keepers member told to leave it does",
			persona: func(p *botclient.Persona) { p.Loot.LeaveFindersKeepers = true },
			evs:     []botclient.Event{leader, inParty, seen(adena)},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			if tt.persona != nil {
				tt.persona(&cfg.Persona)
			}
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0))
			s.feed(tt.evs...)
			var want []int32
			if tt.takes {
				want = []int32{lootA}
			}
			if got := s.pickups(25 * time.Second); !slices.Equal(got, want) {
				t.Fatalf("clicked %v, want %v", got, want)
			}
		})
	}
}

// Features: loot.
//
// A ground item is left when its weight, count times the item's, would take
// the load to Loot.StopAbove percent of the limit.
func TestSpecGroundLootStopsAtTheLoadCap(t *testing.T) {
	for _, tt := range []struct {
		name string
		load int32
		want []int32
	}{
		{name: "under the cap", load: 64949, want: []int32{lootA}},
		{name: "would reach the cap", load: 64950},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Loot.Ground = botclient.GroundAny
			cfg.Travel = botclient.GearTravel()
			botclient.SetWeights(cfg.Travel, map[int32]int32{stemTemplate: 10})
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0))
			s.feed(botclient.StatusUpdate{ObjectID: selfID, Set: botclient.StatusLoad | botclient.StatusMaxLoad, Load: tt.load, MaxLoad: 100000})
			stems := lies(lootA, stemTemplate, 20)
			stems.Count = 5
			s.feed(seen(stems))
			if got := s.pickups(25 * time.Second); !slices.Equal(got, tt.want) {
				t.Fatalf("clicked %v, want %v", got, tt.want)
			}
		})
	}
}

// Features: loot, gear.
//
// A fitting persona takes the weapon that beats the one it wears; a persona
// that takes any item takes a worse one too.
func TestSpecGroundLootTakesBetterGear(t *testing.T) {
	for _, tt := range []struct {
		name         string
		worn, ground int32
		policy       botclient.GroundLoot
		want         []int32
	}{
		{name: "a better sword", worn: botclient.GearShortSword, ground: botclient.GearLongSword, policy: botclient.GroundFit, want: []int32{lootA}},
		{name: "a worse sword", worn: botclient.GearLongSword, ground: botclient.GearShortSword, policy: botclient.GroundFit},
		{name: "a worse sword, any item", worn: botclient.GearLongSword, ground: botclient.GearShortSword, policy: botclient.GroundAny, want: []int32{lootA}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Travel = botclient.GearTravel()
			cfg.Persona.Loot.Ground = tt.policy
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0), botclient.ItemList{Items: []botclient.Item{
				{ObjectID: 201, TemplateID: tt.worn, Count: 1, Equipped: true, BodySlot: botclient.RightHandSlot},
			}})
			s.feed(seen(lies(lootA, tt.ground, 20)))
			if got := s.pickups(25 * time.Second); !slices.Equal(got, tt.want) {
				t.Fatalf("clicked %v, want %v", got, tt.want)
			}
		})
	}
}

// Features: loot, combat.
//
// The server locks a kill's drops to the killer for 15 s, a raid boss's for
// 300 s: the bot leaves a drop it did not fight for that long, and takes one
// it fought for at once.
func TestSpecGroundLootWaitsOutTheLock(t *testing.T) {
	const monsterTemplate, raidTemplate = 20001, 25001
	for _, tt := range []struct {
		name     string
		template int32
		fought   bool
		// gone takes the dropper out of sight before the drop; spawned shows
		// the item with no dropper.
		gone, spawned bool
		// The bot clicks the drop after after and by by.
		after, by time.Duration
	}{
		{name: "a monster's drop", template: monsterTemplate, after: 14 * time.Second, by: 18 * time.Second},
		{name: "a raid boss's drop", template: raidTemplate, after: 299 * time.Second, by: 303 * time.Second},
		{name: "a raid boss gone from sight", template: raidTemplate, gone: true, after: 14 * time.Second, by: 18 * time.Second},
		{name: "an item come into sight by a raid boss", template: raidTemplate, spawned: true, after: 14 * time.Second, by: 18 * time.Second},
		{name: "a raid boss it fought", template: raidTemplate, fought: true, by: 5 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Travel = botclient.RaidTravel(raidTemplate)
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0), monster(wolfID, tt.template, botclient.Point{X: 40}))
			if tt.fought {
				s.feed(hitBy(wolfID)...)
			}
			s.feed(botclient.Die{ObjectID: wolfID})
			if tt.gone {
				s.feed(botclient.DeleteObject{ObjectID: wolfID})
			}
			drop := dropped(wolfID, lies(lootA, adenaTemplate, 20))
			if tt.spawned {
				drop = seen(lies(lootA, adenaTemplate, 20))
			}
			s.feed(drop)
			if tt.after > 0 {
				if got := s.pickups(tt.after); got != nil {
					t.Fatalf("clicked %v within %s", got, tt.after)
				}
			}
			if got := s.pickups(tt.by - tt.after); !slices.Equal(got, []int32{lootA}) {
				t.Fatalf("clicked %v by %s, want %d", got, tt.by, lootA)
			}
		})
	}
}
