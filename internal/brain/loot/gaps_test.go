package loot

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const (
	summonID = int32(0x20000010)
	mateName = "Mate"
)

// TestMateSummonKills holds the drops of a monster a party mate's servitor or
// pet hit or cast at: the bot takes them as the party's, the owner known by the
// name in the summon's NPCInfo title (#955). A stranger's summon, an untitled
// one, one never seen and one that left sight or was seen again as an NPC do
// not count.
func TestMateSummonKills(t *testing.T) {
	seen := func(owner string) func(*rig) {
		return func(r *rig) {
			r.feed(botclient.NPCInfo{ObjectID: summonID, Summon: true, Title: owner}, t0)
		}
	}
	for _, tt := range []struct {
		name  string
		setup func(*rig)
		hit   bool // the summon hits, else it casts
		want  bool
	}{
		{name: "a mate's summon hit", setup: seen(mateName), hit: true, want: true},
		{name: "a mate's summon cast", setup: seen(mateName), want: true},
		{name: "a stranger's summon", setup: seen("Stranger"), hit: true},
		{name: "an untitled summon", setup: seen(""), hit: true},
		{name: "a summon never seen", setup: func(*rig) {}, hit: true},
		{name: "a summon gone from sight", setup: func(r *rig) {
			seen(mateName)(r)
			r.feed(botclient.DeleteObject{ObjectID: summonID}, t0)
		}, hit: true},
		{name: "a summon seen again as an npc", setup: func(r *rig) {
			seen(mateName)(r)
			r.feed(botclient.NPCInfo{ObjectID: summonID}, t0)
		}, hit: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundNone })
			r.withPvp()
			r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{mateID: {PartyMember: botclient.PartyMember{Name: mateName}}}}
			r.w.Apply(botclient.NPCInfo{ObjectID: mobID, NPCID: wolfNPC, Attackable: true}, t0)
			tt.setup(r)
			if tt.hit {
				r.feed(botclient.Attack{AttackerID: summonID, Hits: []botclient.AttackHit{{TargetID: mobID, Damage: 30}}}, at(0))
			} else {
				r.feed(botclient.MagicSkillUse{CasterID: summonID, TargetID: mobID, SkillID: 1177}, at(0))
			}
			r.kill(mobID, lies(itemA, adena, 20), at(0))
			if got := r.pick(at(time.Second)) == itemA; got != tt.want {
				t.Fatalf("queued = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestRuleWaitsOnUnfought holds that the rule takes no turn while a creature
// the bot may not fight attacks it (combat's Unfought, the bot's to flee from),
// and picks up once it does not.
func TestRuleWaitsOnUnfought(t *testing.T) {
	r := newRig(t, nil)
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, adena, 20), at(0))
	r.combat.Hooks().Fight = func(int32, *botclient.Object, time.Time) bool { return false }
	r.w.Self.Karma = 1
	r.feed(botclient.NPCInfo{ObjectID: bossID, NPCID: wolfNPC, Attackable: true}, t0)
	r.feed(botclient.Attack{AttackerID: bossID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, at(time.Second))
	if r.combat.Unfought(at(time.Second)) == 0 {
		t.Fatal("the creature that hits the bot is not unfought: the test sets nothing up")
	}
	if a, ok := r.loot().Rule(at(time.Second)); ok {
		t.Fatalf("rule took the turn with %v while an unfought creature attacks", a.Kind())
	}
	r.w.Self.Karma = 0
	if got := r.pick(at(time.Second)); got != itemA {
		t.Fatalf("clicked %d with nothing unfought, want %d", got, itemA)
	}
}

// TestStandPointWalk holds the pick-up that is closed from where the bot stands
// (an item in the lake): it walks to a dry stand point within pickupStand of the
// item first, picks up from there, and gives up an item with no stand point.
func TestStandPointWalk(t *testing.T) {
	n := testNavLake(t)
	shore := botclient.Point{X: 3500, Y: 500}
	edge := botclient.Point{X: 5010, Y: 500}
	r := newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
	r.onNav(n, shore)
	r.w.Self.SwimSpeed = 50
	r.fight(mobID, at(0))
	pile := lies(itemA, adena, edge.X)
	pile.Pos = edge
	r.kill(mobID, pile, at(0))
	a, ok := r.loot().Rule(at(time.Second))
	if !ok || a.Kind() != botclient.ActMove || !a.Walk() {
		t.Fatalf("rule = %v kind %v, want a walk to the stand point", ok, a.Kind())
	}
	if r.loot().q.standFor != itemA || dist2(r.loot().q.stand, edge) > pickupStand*pickupStand {
		t.Fatalf("stand point %+v for %d, want one within %d of %+v", r.loot().q.stand, r.loot().q.standFor, pickupStand, edge)
	}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: r.loot().q.stand, Fast: true}, at(2*time.Second))
	if got := r.pick(at(3 * time.Second)); got != itemA {
		t.Fatalf("clicked %d from the stand point, want %d", got, itemA)
	}

	r = newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
	r.onNav(n, shore)
	r.w.Self.SwimSpeed = 50
	r.fight(mobID, at(0))
	pile = lies(itemA, adena, 5500)
	pile.Pos.Y = 500
	r.kill(mobID, pile, at(0))
	if a, ok := r.loot().Rule(at(time.Second)); ok {
		t.Fatalf("rule took the turn with %v for an item no stand point reaches", a.Kind())
	}
	if len(r.loot().q.items) != 0 {
		t.Error("the item with no stand point is still queued")
	}
}

// TestFailedHeldByCastOrSwing holds the click the server defers during the
// bot's own cast or swing: its ActionFailed retires nothing.
func TestFailedHeldByCastOrSwing(t *testing.T) {
	for _, tt := range []struct {
		name    string
		setup   func(*rig, time.Time)
		retired bool
	}{
		{name: "no cast, no swing", setup: func(*rig, time.Time) {}, retired: true},
		{name: "during the cast", setup: func(r *rig, now time.Time) {
			r.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: mobID, SkillID: 1177, HitTime: 2 * time.Second}, now)
		}},
		{name: "after the cast", setup: func(r *rig, now time.Time) {
			r.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: mobID, SkillID: 1177, HitTime: 500 * time.Millisecond}, now.Add(-time.Second))
		}, retired: true},
		{name: "during the swing", setup: func(r *rig, now time.Time) {
			r.feed(botclient.Attack{AttackerID: selfID, Hits: []botclient.AttackHit{{TargetID: mobID}}}, now)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.fight(mobID, at(0))
			r.kill(mobID, lies(itemA, adena, 20), at(0))
			now := at(time.Second)
			tt.setup(r, now)
			if got := r.pick(now); got != itemA {
				t.Fatalf("clicked %d, want %d", got, itemA)
			}
			r.loot().Failed(now.Add(50 * time.Millisecond))
			if got := len(r.loot().q.items) == 0; got != tt.retired {
				t.Fatalf("retired = %v, want %v", got, tt.retired)
			}
		})
	}
}

// TestOverweightDropsWhileStalled holds that a move stalled at speed 0, the
// overload's own, still drops: the bot stands where the server holds it, so
// the drop names it; a walk at speed above 0 holds the turn without a drop.
func TestOverweightDropsWhileStalled(t *testing.T) {
	origin := botclient.Point{X: -84141, Y: 244623, Z: -3728}
	dest := botclient.Point{X: -84424, Y: 244072, Z: -3705}
	info := func(run, walk int32) botclient.UserInfo {
		return botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: run, WalkSpeed: walk, Running: true, Pos: origin, Load: 1000, MaxLoad: 1000}
	}
	for _, tt := range []struct {
		name    string
		run     int32
		stalled bool
	}{
		{name: "stalled at speed 0", stalled: true},
		{name: "walking", run: 126},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := loaded(t, 1000, Hooks{})
			start := at(time.Second)
			r.w.Apply(info(126, 88), start)
			r.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Origin: origin, Dest: dest}, start.Add(5*time.Millisecond))
			r.w.Apply(info(tt.run, tt.run), start.Add(43*time.Millisecond))
			now := start.Add(time.Second)
			if tt.stalled {
				now = start.Add(10 * time.Second)
			}
			if s := &r.w.Self; !s.Moving(now) || s.Stalled() != tt.stalled {
				t.Fatalf("moving %v stalled %v, want a stalled=%v walk", s.Moving(now), s.Stalled(), tt.stalled)
			}
			a, drops := r.loot().Overweight(now)
			if drops != tt.stalled || drops && a.Kind() != botclient.ActDrop {
				t.Fatalf("overweight = %v %v, want a drop %v", drops, a.Kind(), tt.stalled)
			}
			if _, held := r.loot().OverweightHold(now); !held {
				t.Error("overweight hold lets the turn go while the bot sheds")
			}
		})
	}
}
