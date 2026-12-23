package botclient

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Tests of a member of a player's party (#941, docs/parties/players.md, "A
// player's party"): Leader (slotLeaderID) leads memberParty and the bot
// holds no slot, so the party is a player's.

// playerMember is a member of Leader's party, a player's, holding no slot
// and no spot, standing at self with Leader in sight at lead, carrying
// items; the travel map's towns are those of gks.
func playerMember(t *testing.T, self, lead Point, gks []Gatekeeper, items ...Item) *Brain {
	t.Helper()
	b := newTripBrain(t, items...)
	b.leaveSpot()
	b.cfg.Travel.gatekeepers, b.towns = gks, nil
	b.world.Self.move = StopAt(self)
	joinMember(t, b, Command{}, memberParty, lead)
	if !b.playerLed() {
		t.Fatal("want a member of a player's party")
	}
	return b
}

// twoTowns are a town by townGK at town (4000, 0) and one far east.
var twoTowns = []Gatekeeper{{npcID: townGK, at: town}, {npcID: 30059, at: Point{X: 40000}}}

// TestPlayerPartyLeaderRecall checks a member of a player's party whose
// leader teleported to a town (#941): out of town, leaderRecallDelay later, it
// reads its Scroll of Escape with nothing attacking it, else asks /unstuck,
// under rule "leader", with no LeaderWait and no whisper; in town it waits
// the loss out; with no recall left (refused), told where the leader went
// since, it follows there, else it waits. A leader teleported into the
// field is no recall: the member waits for its report.
func TestPlayerPartyLeaderRecall(t *testing.T) {
	lost := at(time.Minute)
	field, east := Point{X: -2000}, Point{X: 40000}
	tests := []struct {
		name string
		self Point
		// land is where the leader teleported, the town the bot's recall lands in
		// (the nearest) if zero.
		land  Point
		items []Item
		edit  func(t *testing.T, b *Brain)
		// want is the action kind of the decision at lost+3s (anyKind: any),
		// rule the rule deciding it.
		rule    string
		want    ActionKind
		item    int32
		anyKind bool
	}{
		{name: "a scroll: reads it", self: field, items: []Item{soeStack(2)}, rule: "leader", want: ActUseItem, item: scrollOfEscape},
		{name: "no scroll: /unstuck", self: field, rule: "leader", want: ActUserCommand},
		// #1225: the scroll lands the member in its own escape town, so it takes /unstuck.
		{name: "a scroll, the leader in another town: /unstuck", self: field, land: east, items: []Item{soeStack(2)}, rule: "leader", want: ActUserCommand},
		{name: "no scroll, the leader in another town: /unstuck", self: field, land: east, rule: "leader", want: ActUserCommand},
		{name: "teleport to no town: waits", self: field, land: Point{X: 90000}, items: []Item{soeStack(2)}, rule: "leader", want: ActHold},
		{name: "teleport to no town, no scroll: waits", self: field, land: Point{X: 90000}, rule: "leader", want: ActHold},
		{
			name: "attacked with a scroll: /unstuck", self: field, items: []Item{soeStack(2)}, rule: "leader", want: ActUserCommand,
			edit: func(t *testing.T, b *Brain) {
				b.world.Apply(NPCInfo{ObjectID: mobObj, NPCID: mob, Attackable: true, Pos: Point{X: -1900}}, lost)
				b.world.Apply(Attack{AttackerID: mobObj, Hits: []AttackHit{{TargetID: selfID, Damage: 5}}}, lost.Add(2*time.Second))
			},
		},
		{
			name: "sitting: stands up first", self: field, items: []Item{soeStack(2)}, rule: "leader", want: ActSitStand,
			edit: func(t *testing.T, b *Brain) { b.world.Self.Sitting = true },
		},
		{name: "in town: waits the loss out", self: Point{X: 4100}, items: []Item{soeStack(2)}, rule: "leader", want: ActHold},
		{
			name: "no recall left, reported since: follows", self: field, rule: "follow", anyKind: true,
			edit: func(t *testing.T, b *Brain) {
				b.lead.refused = true
				reportLeader(t, b, lost.Add(time.Second), Point{X: 1000})
			},
		},
		{
			name: "no recall left, no report: waits", self: field, rule: "leader", want: ActHold,
			edit: func(t *testing.T, b *Brain) { b.lead.refused = true },
		},
		{
			name: "landed already: no second recall", self: field, items: []Item{soeStack(2)}, rule: "leader", want: ActHold,
			edit: func(t *testing.T, b *Brain) { b.lead.home = true },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := playerMember(t, tt.self, Point{X: tt.self.X + 300}, twoTowns, tt.items...)
			land := tt.land
			if land == (Point{}) {
				land = town
			}
			handleAt(t, b, lost, TeleportToLocation{ObjectID: slotLeaderID, Pos: land}, DeleteObject{ObjectID: slotLeaderID})
			if !b.lead.teleported {
				t.Fatalf("watch = %+v, want the leader lost by teleport", b.lead)
			}
			if tt.edit != nil {
				tt.edit(t, b)
			}
			if rule, a := decideSend(t, b, lost.Add(time.Second)); a.kind == ActUseItem || a.kind == ActUserCommand || a.kind == ActTell {
				t.Fatalf("within leaderRecallDelay: rule %q kind %d, want no recall yet", rule, a.kind)
			}
			rule, a := decideSend(t, b, lost.Add(3*time.Second))
			if rule != tt.rule || !tt.anyKind && a.kind != tt.want || tt.item != 0 && a.item != tt.item {
				t.Fatalf("decide = rule %q kind %d item %d, want rule %q kind %d item %d", rule, a.kind, a.item, tt.rule, tt.want, tt.item)
			}
			if !b.world.Party.In() {
				t.Fatal("left the party")
			}
		})
	}
}

// TestPlayerPartyLeaderRecallTwice checks the member's recall pacing: one
// Scroll of Escape, held while the recall casts and escapeRetry after it,
// then read again when no teleport came; a landing ends it.
func TestPlayerPartyLeaderRecallTwice(t *testing.T) {
	lost := at(time.Minute)
	b := playerMember(t, Point{X: -2000}, Point{X: -1700}, twoTowns, soeStack(2))
	handleAt(t, b, lost, TeleportToLocation{ObjectID: slotLeaderID, Pos: town}, DeleteObject{ObjectID: slotLeaderID})
	read := lost.Add(3 * time.Second)
	if rule, a := decideSend(t, b, read); rule != "leader" || a.kind != ActUseItem {
		t.Fatalf("decide = rule %q kind %d, want the scroll", rule, a.kind)
	}
	handleAt(t, b, read.Add(100*time.Millisecond), MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2013, HitTime: 20 * time.Second})
	for d := time.Second; d < 20*time.Second+escapeRetry; d += 5 * time.Second {
		if rule, a := decideSend(t, b, read.Add(d)); a.kind == ActUseItem || a.kind == ActUserCommand {
			t.Fatalf("at read+%v: rule %q kind %d, want the recall held", d, rule, a.kind)
		}
	}
	again := read.Add(20*time.Second + escapeRetry + time.Second)
	if rule, a := decideSend(t, b, again); rule != "leader" || a.kind != ActUseItem {
		t.Fatalf("no teleport came: rule %q kind %d, want the scroll again", rule, a.kind)
	}
	handleAt(t, b, again.Add(time.Second), TeleportToLocation{ObjectID: selfID, Pos: town})
	if !b.lead.home {
		t.Fatalf("watch = %+v, want the landing noted", b.lead)
	}
	if rule, a := decideSend(t, b, again.Add(2*time.Second)); a.kind == ActUseItem || a.kind == ActUserCommand {
		t.Fatalf("landed: rule %q kind %d, want no recall", rule, a.kind)
	}
}

// TestPlayerPartyLeaderBody checks the member by its dead leader: it sits
// by the body and recalls not; the leader's restart in town is the
// teleport it recalls after.
func TestPlayerPartyLeaderBody(t *testing.T) {
	b := playerMember(t, Point{X: -2000}, Point{X: -1900}, twoTowns, soeStack(2))
	died := at(time.Minute)
	handleAt(t, b, died, Die{ObjectID: slotLeaderID})
	for d := time.Second; d < 3*time.Minute; d += 10 * time.Second {
		rule, a := decideSend(t, b, died.Add(d))
		if a.kind == ActUseItem || a.kind == ActUserCommand {
			t.Fatalf("leader dead at died+%v: rule %q kind %d, want no recall", d, rule, a.kind)
		}
		if a.kind == ActSitStand {
			handleAt(t, b, died.Add(d+time.Second), ChangeWaitType{ObjectID: selfID, Type: WaitSitting})
		}
	}
	if !b.world.Self.Sitting {
		t.Fatal("never sat by the body")
	}
	restart := died.Add(3 * time.Minute)
	handleAt(t, b, restart, TeleportToLocation{ObjectID: slotLeaderID, Pos: town}, DeleteObject{ObjectID: slotLeaderID})
	now := restart.Add(3 * time.Second)
	rule, a := decideSend(t, b, now)
	if rule != "leader" || a.kind != ActSitStand {
		t.Fatalf("after the restart: rule %q kind %d, want leader standing up", rule, a.kind)
	}
	handleAt(t, b, now.Add(time.Second), ChangeWaitType{ObjectID: selfID, Type: WaitStanding})
	now = now.Add(time.Second + storeStandSettle)
	if rule, a := decideSend(t, b, now); rule != "leader" || a.kind != ActUseItem {
		t.Fatalf("stood: rule %q kind %d, want the scroll", rule, a.kind)
	}
}

// TestPlayerPartyGatekeeperTrip checks a member of a player's party at its
// leader's gatekeeper teleport (#941): carrying the fee it takes the same
// destination under rule "travel" and stays in the party; short of it or
// with karma it stays, whispers FeeWhisper once, waits LeaderWait with no
// second whisper and then asks /unstuck (owner decision on #941).
func TestPlayerPartyGatekeeperTrip(t *testing.T) {
	tests := []struct {
		name  string
		adena int32
		karma int32
		trip  bool
	}{
		{name: "the fee carried: same destination", adena: 5000, trip: true},
		{name: "short of the fee: stays and whispers once", adena: 500},
		{name: "karma: stays and whispers once", adena: 5000, karma: 100},
	}
	gks := testTravelMap().gatekeepers
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := playerMember(t, Point{}, Point{X: 2100}, gks, Item{ObjectID: 1, TemplateID: adenaID, Count: tt.adena})
			b.world.Self.Karma = tt.karma
			leaderJumps(t, b, leaderLanding)
			if tt.trip {
				if tr := &b.trip; !b.partyTrip() || tr.gk != 0 || tr.dest.index != 2 {
					t.Fatalf("trip %+v: want the leader's, destination 2", b.trip)
				}
				if rule, a := decideSend(t, b, jump.Add(time.Second)); rule != "travel" {
					t.Fatalf("decide = rule %q kind %d, want travel", rule, a.kind)
				}
				return
			}
			if b.trip.v.active() || !b.lead.broke {
				t.Fatalf("trip %+v watch %+v: want no trip, the member broke", b.trip, b.lead)
			}
			whispers, unstuck := 0, false
			wait := b.persona.Recover.LeaderWait
			for d := time.Second; d <= wait+time.Minute; d += 5 * time.Second {
				now := jump.Add(d)
				rule, a := decideSend(t, b, now)
				if a.kind == ActLeaveParty || !b.world.Party.In() {
					t.Fatalf("at jump+%v: rule %q left the party, want it kept", d, rule)
				}
				switch a.kind {
				case ActTell:
					whispers++
					if !bytes.Equal(a.payload, botwire.EncodeSay2Tell("Leader", b.persona.Recover.FeeWhisper)) {
						t.Fatalf("at jump+%v: whisper % x, want FeeWhisper to Leader", d, a.payload)
					}
				case ActUserCommand:
					if d < wait {
						t.Fatalf("at jump+%v: /unstuck within LeaderWait", d)
					}
					unstuck = true
				case ActUseItem:
					t.Fatalf("at jump+%v: rule %q read a scroll, want none", d, rule)
				}
			}
			if whispers != 1 || !unstuck {
				t.Fatalf("whispers %d, /unstuck %v: want one whisper, then /unstuck past LeaderWait", whispers, unstuck)
			}
		})
	}
}

// TestPlayerPartyLeaderTown checks the member's trip to its leader's town
// out of sight (#941, rule 3): its leader reported in another town out of
// walking reach, it takes the gatekeeper there as its leader's trip, its
// town errands dropped.
func TestPlayerPartyLeaderTown(t *testing.T) {
	gks := append(testTravelMap().gatekeepers, Gatekeeper{npcID: 30059, at: Point{X: travelDest}})
	b := playerMember(t, Point{}, Point{X: 2100}, gks, Item{ObjectID: 1, TemplateID: adenaID, Count: 5000})
	b.shop.v = npcVisit{npcID: 31000, at: Point{X: 2500}}
	now := at(time.Minute)
	handleAt(t, b, now, DeleteObject{ObjectID: slotLeaderID})
	reportLeader(t, b, now, Point{X: travelDest + 30})
	rule, _ := decideSend(t, b, now.Add(time.Second))
	if tr := &b.trip; rule != "travel" || !b.partyTrip() || tr.dest.index != 2 {
		t.Fatalf("decide = rule %q trip %+v, want travel to destination 2", rule, b.trip)
	}
	if b.shop.v.active() {
		t.Fatalf("shop visit %+v, want it dropped", b.shop.v)
	}
}

// TestPlayerPartyTownVisit checks where a member of a player's party walks
// to an NPC out of sight (pickVisit, #941 rule 1): in its leader's town, to
// a spawn of that town; past the town's edge, its leader out of town, or
// itself in the field, none; a solo bot as before.
func TestPlayerPartyTownVisit(t *testing.T) {
	const merchant = int32(31000)
	inTown, edge := Point{X: 5500}, Point{X: 7100}
	tests := []struct {
		name       string
		solo       bool
		self, lead Point
		spawn      Point
		// sight puts the merchant in sight at the spawn.
		sight bool
		want  bool
	}{
		{name: "same town: the town's spawn", self: Point{X: 4200}, lead: Point{X: 4300}, spawn: inTown, want: true},
		{name: "same town: past the town's edge", self: Point{X: 4200}, lead: Point{X: 4300}, spawn: edge},
		{name: "leader out of town: none", self: Point{X: 4200}, lead: Point{X: 12000}, spawn: inTown},
		{name: "leader out of town: none in sight either", self: Point{X: 4200}, lead: Point{X: 12000}, spawn: inTown, sight: true},
		{name: "in the field: none out of sight", self: Point{X: 8500}, lead: Point{X: 8600}, spawn: edge},
		{name: "in the field: one in sight", self: Point{X: 8500}, lead: Point{X: 8600}, spawn: edge, sight: true, want: true},
		{name: "solo: past the town's edge", solo: true, self: Point{X: 4200}, spawn: edge, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b *Brain
			if tt.solo {
				b = newTripBrain(t)
				b.leaveSpot()
				b.cfg.Travel.gatekeepers, b.towns = twoTowns, nil
				b.world.Self.move = StopAt(tt.self)
			} else {
				b = playerMember(t, tt.self, tt.lead, twoTowns)
			}
			b.cfg.Travel.spawns = map[int32][]Point{merchant: {tt.spawn}}
			if tt.sight {
				handleAt(t, b, t0, NPCInfo{ObjectID: npcID, NPCID: merchant, Pos: tt.spawn})
			}
			v, ok := b.pickVisit([]int32{merchant}, 3000, at(time.Second))
			if ok != tt.want || ok && v.at != tt.spawn {
				t.Fatalf("pickVisit = %+v %v, want %v at %v", v, ok, tt.want, tt.spawn)
			}
		})
	}
}

// TestPlayerPartyTownErrand checks the member's errands as its leader
// moves (#941, rules 1 and 2): in its leader's town, on an errand, rule
// "follow" holds no slot; once the leader's place leaves the town, a step
// in flight (an open page, a click awaiting its answer, a cast, the gear
// UseItem) finishes first, then the errands drop, the stays errands wait
// and the member follows.
func TestPlayerPartyTownErrand(t *testing.T) {
	now := at(time.Minute)
	tests := []struct {
		name string
		edit func(b *Brain)
		// flight: a step in flight keeps the errand this turn.
		flight bool
	}{
		{name: "walking to the merchant: dropped"},
		{name: "page open: finishes", edit: func(b *Brain) { b.shop.v.opened = true }, flight: true},
		{name: "click awaiting: finishes", edit: func(b *Brain) { b.shop.v.waitUntil = now.Add(time.Second) }, flight: true},
		{name: "gear UseItem awaiting: finishes", edit: func(b *Brain) { b.gear.until = now.Add(time.Second) }, flight: true},
		{
			name: "casting: finishes", flight: true,
			edit: func(b *Brain) { b.world.Self.castEnd = now.Add(time.Second) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := playerMember(t, Point{X: 4200}, Point{X: 4300}, twoTowns)
			b.shop.v = npcVisit{npcID: 31000, at: Point{X: 5500}}
			if a, ok := b.ruleFollow(now); !ok || a.kind != ActHold {
				t.Fatalf("on an errand in the leader's town: follow = kind %d %v, want holding no slot", a.kind, ok)
			}
			if b.playerTownTick(now) {
				t.Fatal("leader in town: errands skipped")
			}
			if tt.edit != nil {
				tt.edit(b)
			}
			handleAt(t, b, now, CharInfo{ObjectID: slotLeaderID, Name: "Leader", Pos: Point{X: 7500}, RunSpeed: 100, WalkSpeed: 50, Running: true})
			if got := b.townLeash(now); got != leashLeft {
				t.Fatalf("leash = %d, want leashLeft", got)
			}
			skip := b.playerTownTick(now)
			if skip == tt.flight || b.shop.v.active() != tt.flight {
				t.Fatalf("tick skips %v, visit %+v: want the step in flight %v kept", skip, b.shop.v, tt.flight)
			}
			if tt.flight {
				return
			}
			if rule, a := decideSend(t, b, now.Add(time.Second)); rule != "follow" {
				t.Fatalf("decide = rule %q kind %d, want follow", rule, a.kind)
			}
		})
	}
}
