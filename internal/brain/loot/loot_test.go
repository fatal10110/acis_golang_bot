package loot

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const adena = adenaID

// TestKillIsClickedAndRetried holds the loot of a kill: the drop of a creature
// the bot fought is queued at once and arms the reaction delay, clicked from
// where the bot stands, clicked again only lootRetry after, and given up
// Loot.Timeout after the first click.
func TestKillIsClickedAndRetried(t *testing.T) {
	r := newRig(t, nil)
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, adena, 20), at(0))
	if r.reacts != 1 {
		t.Errorf("a queued drop armed the reaction %d times, want 1", r.reacts)
	}
	if got := r.pick(at(time.Second)); got != itemA {
		t.Fatalf("clicked %d, want the kill's drop %d", got, itemA)
	}
	if a, ok := r.loot().Rule(at(2 * time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("a second after the click the rule answers %v %v, want a hold with no frame", a.Kind(), ok)
	}
	if got := r.pick(at(time.Second + lootRetry)); got != itemA {
		t.Errorf("lootRetry after the click clicked %d, want %d again", got, itemA)
	}
	if _, ok := r.loot().Rule(at(time.Second + r.p.Loot.Timeout)); ok {
		t.Error("the item is held past Loot.Timeout after its first click")
	}
	if !r.loot().q.groundPaused(itemB, at(0)) && r.loot().q.misses != 0 {
		t.Error("a kill's drop counted as a miss")
	}
}

// TestFoughtForRules holds which drops are a kill's: not a creature the bot
// never fought, nor one it fought over lootFoughtFor ago, nor one the bot
// itself dropped, nor one beyond the radius; the drop of a monster a party mate
// hit is, while the bot is in a party.
func TestFoughtForRules(t *testing.T) {
	for _, tt := range []struct {
		name  string
		setup func(r *rig)
		at    time.Duration
		item  botclient.GroundItem
		want  bool
	}{
		{name: "fought", setup: func(r *rig) { r.fight(mobID, at(0)) }, at: time.Second, item: lies(itemA, adena, 20), want: true},
		{name: "never fought", setup: func(r *rig) {}, at: time.Second, item: lies(itemA, adena, 20)},
		{name: "fought too long ago", setup: func(r *rig) { r.fight(mobID, at(0)) }, at: lootFoughtFor + time.Second, item: lies(itemA, adena, 20)},
		{name: "beyond the radius", setup: func(r *rig) { r.fight(mobID, at(0)) }, at: time.Second, item: lies(itemA, adena, 1500)},
		{name: "a mate's hit, no party", setup: func(r *rig) {
			r.w.Apply(botclient.NPCInfo{ObjectID: mobID, NPCID: wolfNPC, Attackable: true}, t0)
			r.feed(botclient.Attack{AttackerID: mateID, Hits: []botclient.AttackHit{{TargetID: mobID}}}, at(0))
		}, at: time.Second, item: lies(itemA, adena, 20)},
		{name: "a mate's hit", setup: func(r *rig) {
			r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{mateID: {}}}
			r.w.Apply(botclient.NPCInfo{ObjectID: mobID, NPCID: wolfNPC, Attackable: true}, t0)
			r.feed(botclient.Attack{AttackerID: mateID, Hits: []botclient.AttackHit{{TargetID: mobID}}}, at(0))
		}, at: time.Second, item: lies(itemA, adena, 20), want: true},
		{name: "a mate is no foe", setup: func(r *rig) {
			r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{mateID: {}}}
			r.w.Apply(botclient.CharInfo{ObjectID: mateID, Name: "mate"}, t0)
			r.feed(botclient.Attack{AttackerID: mateID, Hits: []botclient.AttackHit{{TargetID: selfID}}}, at(0))
		}, at: time.Second, item: lies(itemA, adena, 20)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundNone })
			tt.setup(r)
			r.kill(mobID, tt.item, at(tt.at))
			if got := r.pick(at(tt.at+time.Second)) == itemA; got != tt.want {
				t.Fatalf("queued = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestGroundGrace holds the grace of an item the bot did not fight for: it
// looks at it lootGrace after it first sees it, a raid boss's drop lootRaidGrace
// after, and a later sighting keeps the first.
func TestGroundGrace(t *testing.T) {
	r := newRig(t, nil)
	r.w.Apply(botclient.NPCInfo{ObjectID: bossID, NPCID: bossNPC, Attackable: true}, t0)
	r.see(lies(itemA, adena, 20), at(0))
	r.see(lies(itemA, adena, 20), at(10*time.Second))
	r.kill(bossID, lies(itemB, adena, 20), at(0))
	if got := r.pick(at(lootGrace - time.Second)); got != 0 {
		t.Fatalf("clicked %d inside the grace", got)
	}
	if got := r.pick(at(lootGrace)); got != itemA {
		t.Fatalf("clicked %d at the end of the grace, want %d", got, itemA)
	}
	r.feed(botclient.GetItem{PickerID: selfID, ObjectID: itemA}, at(lootGrace+time.Second))
	if got := r.pick(at(lootRaidGrace - time.Second)); got != 0 {
		t.Fatalf("clicked %d inside a raid boss's grace", got)
	}
	if got := r.pick(at(lootRaidGrace)); got != itemB {
		t.Fatalf("clicked %d at the end of a raid boss's grace, want %d", got, itemB)
	}
}

// TestGroundPolicy holds what the policy takes of an item the bot did not
// fight for: never its Junk, always a party mate's drop, and by Ground: nothing,
// what the bot keeps and the gear that beats its own, or anything.
func TestGroundPolicy(t *testing.T) {
	for _, tt := range []struct {
		name   string
		ground botclient.GroundLoot
		hooks  Hooks
		mate   bool
		item   int32
		want   bool
	}{
		{name: "none: adena", ground: botclient.GroundNone, item: adena},
		{name: "none: a mate's drop", ground: botclient.GroundNone, mate: true, item: stem, want: true},
		{name: "fit: adena", ground: botclient.GroundFit, item: adena, want: true},
		{name: "fit: its potion", ground: botclient.GroundFit, item: potion, want: true},
		{name: "fit: a resource", ground: botclient.GroundFit, item: stem},
		{name: "fit: its junk", ground: botclient.GroundFit, item: lightTpl},
		{name: "fit: gear that beats the worn", ground: botclient.GroundFit, item: ringTpl, hooks: Hooks{BeatsWorn: func(id int32) bool { return id == ringTpl }}, want: true},
		{name: "fit: gear without the hook", ground: botclient.GroundFit, item: ringTpl},
		{name: "fit: kept by the shop", ground: botclient.GroundFit, item: stem, hooks: Hooks{Keeps: func(it Item) bool { return it.TemplateID == stem }}, want: true},
		{name: "fit: not kept by the shop", ground: botclient.GroundFit, item: potion, hooks: Hooks{Keeps: func(Item) bool { return false }}},
		{name: "fit: a keeper's crafting item", ground: botclient.GroundFit, item: stem, hooks: Hooks{KeeperTakes: func(botclient.GroundItem) bool { return true }}, want: true},
		{name: "any: a resource", ground: botclient.GroundAny, item: stem, want: true},
		{name: "any: its junk", ground: botclient.GroundAny, item: lightTpl},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Loot.Ground, p.Loot.Junk = tt.ground, []int32{lightTpl} })
			r.hooks = tt.hooks
			if tt.mate {
				r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{mateID: {}}}
				r.kill(mateID, lies(itemA, tt.item, 20), at(0))
			} else {
				r.see(lies(itemA, tt.item, 20), at(0))
			}
			if got := r.pick(at(lootRaidGrace)) == itemA; got != tt.want {
				t.Fatalf("picked up = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestKeepsWithoutAShop holds the keep the loot answers by itself while the
// shop is off: adena, the persona's potions, shots and keep list, the Restock
// items, what the persona's hook holds; not an item nothing keeps.
func TestKeepsWithoutAShop(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) {
		p.Shots = []int32{2}
		p.Shop.Keep = []int32{3}
		p.Shop.Restock = []botclient.Restock{{Item: 4}}
		p.Holds = func(_ *botclient.World, it botclient.Item) botclient.Hold {
			return botclient.Hold{Keep: it.TemplateID == 5}
		}
	})
	l := r.loot()
	for id, want := range map[int32]bool{adena: true, potion: true, 2: true, 3: true, 4: true, 5: true, scrollOfEscape: true, stem: false, 6: false} {
		if got := l.keeps(Item{TemplateID: id}); got != want {
			t.Errorf("keeps(%d) = %v, want %v", id, got, want)
		}
	}
}

// TestFits holds the cap of a pickup: the slot limit and the load.
func TestFits(t *testing.T) {
	sword := botclient.GroundItem{ObjectID: itemA, TemplateID: ringTpl, Count: 1}
	newStack := botclient.GroundItem{ObjectID: itemA, TemplateID: 2001, Stackable: true, Count: 5}
	heldStack := botclient.GroundItem{ObjectID: itemA, TemplateID: 3000, Stackable: true, Count: 5}
	coins := botclient.GroundItem{ObjectID: itemA, TemplateID: adena, Stackable: true, Count: 120}
	herb := botclient.GroundItem{ObjectID: itemA, TemplateID: herbTpl, Count: 1}
	heavy := botclient.GroundItem{ObjectID: itemA, TemplateID: heavyTpl, Stackable: true, Count: 2}
	heavy1 := botclient.GroundItem{ObjectID: itemA, TemplateID: heavyTpl, Stackable: true, Count: 1}
	light := botclient.GroundItem{ObjectID: itemA, TemplateID: lightTpl, Stackable: true, Count: 1}
	unknown := botclient.GroundItem{ObjectID: itemA, TemplateID: 4999, Stackable: true, Count: 1}
	party := func(loot int32) func(*rig) {
		return func(r *rig) {
			r.w.Party = botclient.Party{LeaderID: selfID, Loot: loot, Members: map[int32]*botclient.PartyMate{mateID: {}}}
		}
	}
	load := func(l, max int32) func(*rig) { return func(r *rig) { r.w.Self.Load, r.w.Self.MaxLoad = l, max } }
	for _, tt := range []struct {
		name  string
		lim   int32
		setup func(*rig)
		item  botclient.GroundItem
		want  bool
	}{
		{name: "at the limit: a non-stacking item", lim: 80, item: sword},
		{name: "at the limit: a stack of a new template", lim: 80, item: newStack},
		{name: "at the limit: adena", lim: 80, item: coins, want: true},
		{name: "at the limit: a herb", lim: 80, item: herb, want: true},
		{name: "at the limit: a stack of a held template", lim: 80, item: heldStack, want: true},
		{name: "one more slot: a piece of gear", lim: 81, item: sword, want: true},
		{name: "ten places free: junk", lim: 90, item: newStack, want: true},
		{name: "one more slot: junk is left, the last places are kept for what the bot wants (#1560)", lim: 81, item: newStack},
		{name: "limit unknown", item: sword, want: true},
		{name: "finders keepers party: checked", lim: 80, setup: party(partyLootFindersKeepers), item: sword},
		{name: "random party loot: not checked", lim: 80, setup: party(1), item: sword, want: true},
		{name: "under the cap", setup: load(500, 1000), item: heavy1, want: true},
		{name: "over the cap", setup: load(500, 1000), item: heavy},
		{name: "adena weighs nothing", setup: load(650, 1000), item: coins, want: true},
		{name: "a template the table lacks", setup: load(100, 1000), item: unknown},
		{name: "adena at the limit of the load", setup: load(1000, 1000), item: coins, want: true},
		{name: "a unit under the limit of the load", setup: load(999, 1000), item: light},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.w.Self.InvLimit = tt.lim
			items := []botclient.Item{{ObjectID: 0x50000000, TemplateID: adena, Count: 100}}
			for i := range int32(79) {
				items = append(items, botclient.Item{ObjectID: 0x50000001 + i, TemplateID: 3000 + i, Count: 1})
			}
			r.w.Apply(botclient.ItemList{Items: items}, t0)
			if tt.setup != nil {
				tt.setup(r)
			}
			if got := r.loot().Fits(tt.item); got != tt.want {
				t.Fatalf("Fits = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestRefusedForWantOfASlot holds SystemMessage 129: the item clicked is given
// up at once, and an item needing a slot waits until the bot holds fewer items,
// while adena is still taken.
func TestRefusedForWantOfASlot(t *testing.T) {
	r := newRig(t, nil)
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x50000000, TemplateID: adena, Count: 1}, {ObjectID: 0x50000001, TemplateID: 3000, Count: 1}}}, t0)
	sword := func(id int32) botclient.GroundItem {
		return botclient.GroundItem{ObjectID: id, TemplateID: 2000, Pos: botclient.Point{X: 100}, Count: 1}
	}
	r.p.Loot.Ground = botclient.GroundAny
	r.fight(mobID, at(0))
	r.kill(mobID, sword(itemA), at(0))
	if got := r.pick(at(time.Second)); got != itemA {
		t.Fatalf("clicked %d, want %d", got, itemA)
	}
	r.loot().Refused(129, at(time.Second))
	if len(r.loot().q.items) != 0 {
		t.Fatalf("queue %v after the refusal, want the item given up", r.loot().q.items)
	}
	r.kill(mobID, sword(itemB), at(2*time.Second))
	if _, ok := r.loot().Rule(at(3 * time.Second)); ok {
		t.Fatal("the rule holds for an item that needs a slot the bot lacks")
	}
	r.kill(mobID, lies(itemC, adena, 20), at(4*time.Second))
	if got := r.pick(at(5 * time.Second)); got != itemC {
		t.Fatalf("clicked %d, want the adena %d", got, itemC)
	}
	r.loot().Refused(130, at(6*time.Second))
	if r.loot().q.full == 0 {
		t.Error("another message ended the slot refusal")
	}
	r.feed(botclient.GetItem{PickerID: selfID, ObjectID: itemC}, at(6*time.Second))
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x50000000, TemplateID: adena, Count: 1}}}, at(7*time.Second))
	r.kill(mobID, sword(itemB), at(8*time.Second))
	if got := r.pick(at(9 * time.Second)); got != itemB {
		t.Fatalf("clicked %d once a slot freed, want %d", got, itemB)
	}
}

// TestFailedAnswersTheClick holds the answer of the server to a pickup click: an
// ActionFailed with the click's answer pending, the bot in range and the click
// not held, retires the item at once; held by the pickup lock, a stand-up or a
// swing, or answering a walk, it leaves the item queued.
func TestFailedAnswersTheClick(t *testing.T) {
	for _, tt := range []struct {
		name    string
		x       int32
		setup   func(r *rig)
		retired bool
	}{
		{name: "in range", x: 20, retired: true},
		{name: "answering a walk", x: 500},
		{name: "after a pickup of its own", x: 20, setup: func(r *rig) {
			r.feed(botclient.GetItem{PickerID: selfID, ObjectID: itemC}, at(time.Second-100*time.Millisecond))
		}},
		{name: "after a stand-up", x: 20, setup: func(r *rig) { r.stoodAt = at(time.Second - 2*time.Second) }},
		{name: "a stand-up long ago", x: 20, setup: func(r *rig) { r.stoodAt = at(-10 * time.Second) }, retired: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.fight(mobID, at(0))
			if tt.setup != nil {
				tt.setup(r)
			}
			r.kill(mobID, lies(itemA, adena, tt.x), at(0))
			if got := r.pick(at(time.Second)); got != itemA {
				t.Fatalf("clicked %d, want %d", got, itemA)
			}
			r.loot().Failed(at(time.Second + 50*time.Millisecond))
			if got := len(r.loot().q.items) == 0; got != tt.retired {
				t.Fatalf("retired = %v, want %v", got, tt.retired)
			}
		})
	}
	t.Run("another action in between", func(t *testing.T) {
		r := newRig(t, nil)
		r.fight(mobID, at(0))
		r.kill(mobID, lies(itemA, adena, 20), at(0))
		r.pick(at(time.Second))
		var cast botclient.Action
		cast.SetKind(botclient.ActUseItem)
		r.loot().Sent(cast, at(time.Second+10*time.Millisecond))
		r.loot().Failed(at(time.Second + 50*time.Millisecond))
		if len(r.loot().q.items) != 1 {
			t.Error("an ActionFailed after another action retired the item")
		}
	})
}

// TestStallPausesTheGround holds the loot stall: lootMisses ground items in a
// row clicked for Loot.Timeout without a pickup pause the ground items for
// lootPause, while a kill's drop is still taken.
func TestStallPausesTheGround(t *testing.T) {
	r := newRig(t, nil)
	for i := range int32(lootMisses + 1) {
		r.see(lies(itemA+i, adena, 20), at(0))
	}
	now := at(lootGrace)
	for i := range int32(lootMisses) {
		if got := r.pick(now); got != itemA+i {
			t.Fatalf("miss %d: clicked %d, want %d", i, got, itemA+i)
		}
		now = now.Add(r.p.Loot.Timeout)
	}
	if got := r.pick(now); got != 0 {
		t.Fatalf("clicked %d during the pause", got)
	}
	r.fight(mobID, now)
	r.kill(mobID, lies(itemC+10, adena, 20), now)
	if got := r.pick(now.Add(time.Second)); got != itemC+10 {
		t.Fatalf("clicked %d, want the kill's drop %d", got, itemC+10)
	}
	r.feed(botclient.GetItem{PickerID: selfID, ObjectID: itemC + 10}, now.Add(2*time.Second))
	if got := r.pick(now.Add(3 * time.Second)); got != itemA+lootMisses {
		t.Fatalf("clicked %d after a pickup of its own, want %d", got, itemA+lootMisses)
	}
}

// TestRuleStandsUpAndYields holds what comes before the click: a sitting bot
// stands first, an attacker the bot may fight holds the rule off, and the rule
// does nothing with an empty queue.
func TestRuleStandsUpAndYields(t *testing.T) {
	r := newRig(t, nil)
	if _, ok := r.loot().Rule(at(0)); ok {
		t.Error("the rule matches with nothing queued")
	}
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, adena, 20), at(0))
	r.w.Self.Sitting = true
	a, ok := r.loot().Rule(at(time.Second))
	if !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("a sitting bot answers %v %v, want the toggle", a.Kind(), ok)
	}
	r.w.Self.Sitting = false
	r.fight(mobID+10, at(time.Second))
	if _, ok := r.loot().Rule(at(time.Second)); ok {
		t.Error("the rule matches under attack")
	}
	if !r.loot().Queued(at(time.Second)) {
		t.Error("Queued is false with an item waiting")
	}
}

// TestDropJunk holds the junk drop of the loot rule: from DropAbove percent of
// the weight limit the stack with the lowest object id goes, once per dropRetry,
// and only while the bot stands still.
func TestDropJunk(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Loot.Junk = []int32{lightTpl, heavyTpl} })
	r.give(0x50000002, heavyTpl, 5)
	r.give(0x50000001, lightTpl, 3)
	r.w.Self.Load, r.w.Self.MaxLoad = 600, 1000
	if _, ok := r.loot().Rule(at(0)); ok {
		t.Fatal("dropped under DropAbove")
	}
	r.w.Self.Load = 700
	a, ok := r.loot().Rule(at(0))
	if !ok || a.Kind() != botclient.ActDrop || a.Object() != 0x50000001 {
		t.Fatalf("rule = %v %d %v, want the drop of the lowest object id", a.Kind(), a.Object(), ok)
	}
	r.loot().Sent(a, at(0))
	if a, _ = r.loot().Rule(at(time.Second)); a.Object() != 0x50000002 {
		t.Errorf("the next drop is %d, want the other stack 0x50000002", a.Object())
	}
	r.loot().Sent(a, at(time.Second))
	if a, ok = r.loot().Rule(at(dropRetry - time.Second)); ok && a.Kind() == botclient.ActDrop {
		t.Errorf("asked to drop %d again inside dropRetry", a.Object())
	}
	if a, _ = r.loot().Rule(at(dropRetry + time.Second)); a.Kind() != botclient.ActDrop {
		t.Error("no second request after dropRetry")
	}
}
