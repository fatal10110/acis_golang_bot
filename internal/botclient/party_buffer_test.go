package botclient

import (
	"slices"
	"testing"
	"time"
)

// mysticBuffs are the effects of every buff a level-20 Human Mystic buffer
// casts on members (classBuffs), lasting an hour.
func mysticBuffs(t *testing.T) []Effect {
	t.Helper()
	var out []Effect
	for _, bf := range classBuffs(classHumanMystic, 20) {
		out = append(out, Effect{SkillID: bf.Skill, Left: time.Hour})
	}
	if len(out) == 0 {
		t.Fatal("a level-20 Human Mystic puts no buff on members")
	}
	return out
}

// buffer is the window row of member id as a level-20 Human Mystic buffer.
func buffer(id int32) PartyMember {
	m := mate(id, 20)
	m.ClassID = classHumanMystic
	return m
}

// newBufferBrain is a Support buffer at the origin knowing Heal, Might and
// Shield, a join member of Abel's bot party with Beth: Abel in sight at X
// 200, Beth out of sight; every buff lasts an hour. No town is near.
func newBufferBrain(t *testing.T) *Brain {
	t.Helper()
	p := DefaultPersona()
	p.IdleChance = 0
	b, _ := newTestBrain(t, p)
	b.world.Self.move = stopAt(Point{})
	b.towns = []Point{{X: 90000}}
	b.world.Apply(SkillList{Skills: []KnownSkill{{ID: skillHeal, Level: 1}, {ID: skillMight, Level: 1}, {ID: skillShield, Level: 1}}}, t0)
	b.cfg.link = newSlotLink(standing{})
	b.setPartySlot(Command{Kind: CommandJoin, Arg: "Abel Beth"})
	b.world.Apply(CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: 200}}, t0)
	b.world.Apply(PartySmallWindowAll{LeaderID: abelID, Members: []PartyMember{mate(abelID, 20), mate(bethID, 20)}}, t0)
	hour := []Effect{{SkillID: skillMight, Left: time.Hour}, {SkillID: skillShield, Left: time.Hour}}
	b.world.Apply(AbnormalStatusUpdate{Effects: hour}, t0)
	b.world.Apply(PartySpelled{ObjectID: abelID, Effects: hour}, t0)
	b.world.Apply(PartySpelled{ObjectID: bethID, Effects: hour}, t0)
	if !b.buffsMembers() || !b.inBotParty() {
		t.Fatal("the test buffer puts no buff on members, or is in no bot party")
	}
	return b
}

// TestBufferStays: a buffer join member of its bot party holds the errands
// marked stays while it and its leader are out of town; in town, leading,
// with no member buff, on an errand already, or with the leader in town,
// it does not (#949, item 1).
func TestBufferStays(t *testing.T) {
	tests := []struct {
		name string
		edit func(b *Brain)
		want bool
	}{
		{name: "out of town with its leader", want: true},
		{name: "a leader never seen or reported", edit: func(b *Brain) { delete(b.world.Objects, abelID) }, want: true},
		{name: "the bot in town", edit: func(b *Brain) { b.towns = []Point{{X: 1000}} }},
		{name: "the leader in town", edit: func(b *Brain) {
			b.towns = []Point{{X: 9000}}
			b.world.Objects[abelID].move = stopAt(Point{X: 8000})
		}},
		{name: "the leader reported in town", edit: func(b *Brain) {
			b.towns = []Point{{X: 9000}}
			delete(b.world.Objects, abelID)
			b.world.Apply(PartyMemberPosition{Members: []PartyMemberAt{{ObjectID: abelID, Pos: Point{X: 8500}}}}, t0)
		}},
		{name: "no member buff", edit: func(b *Brain) { b.persona.Buffs = []Buff{{Skill: skillMight, Self: true}} }},
		{name: "an errand under way", edit: func(b *Brain) { b.train.npc = 1 }},
		{name: "leading", edit: func(b *Brain) {
			b.setPartySlot(Command{Kind: CommandLead, Arg: "Abel Beth"})
			b.world.Apply(PartySmallWindowAll{LeaderID: selfID, Members: []PartyMember{mate(abelID, 20), mate(bethID, 20)}}, t0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBufferBrain(t)
			if tt.edit != nil {
				tt.edit(b)
			}
			if got := b.bufferStays(at(time.Second)); got != tt.want {
				t.Fatalf("bufferStays = %v, want %v", got, tt.want)
			}
		})
	}
	var stays []string
	for _, r := range playRules {
		if r.stays {
			stays = append(stays, r.name)
		}
	}
	if want := []string{"train", "gear", "market", "shop", "shadow", "exchange", "dyes", "warehouse", "newbie", "signs"}; !slices.Equal(stays, want) {
		t.Fatalf("errands a buffer holds = %v, want %v", stays, want)
	}
}

// TestBufferStaysDecide: a buffer join member due a trainer visit does not
// walk to the trainer while it and its leader are out of town (decide skips
// the stays rows); in town it does, and so does a member with no member
// buff (#949, item 1).
func TestBufferStaysDecide(t *testing.T) {
	tests := []struct {
		name  string
		towns []Point
		buffs []Buff
		train bool
	}{
		{name: "a buffer out of town with its leader", buffs: []Buff{{Skill: skillMight}}},
		{name: "a buffer in town", towns: []Point{{}}, buffs: []Buff{{Skill: skillMight}}, train: true},
		{name: "no member buff out of town", buffs: []Buff{}, train: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newTrainerWalkBrain(t)
			b.persona.Buffs = tt.buffs
			joinMember(t, b, joinSlot, memberParty, Point{X: -300})
			b.towns = tt.towns
			rule, a := b.decide(at(time.Second))
			if train := rule == "train"; train != tt.train {
				t.Fatalf("decide = %q %d, want train %v", rule, a.kind, tt.train)
			}
		})
	}
}

// TestBufferGatherHold: the leader at its spot picks no fresh farm target
// while a buffer member is farther than partyBuffReach (1000) from it, or
// while a buff of a living buffer member is due on the party (a member's
// list stripped by its death, then its town restart's walk back), each for
// at most GatherWait (#949, item 2); a member rebuffed frees it at once. A
// buff that never lands ends only its own hold: a later strip holds again.
func TestBufferGatherHold(t *testing.T) {
	const mob = 0x5001
	type step struct {
		d     time.Duration
		farm  bool
		strip bool // Beth's list stripped at d
		evs   []Event
	}
	tests := []struct {
		name    string
		cole    PartyMember
		x       int32 // Cole's reported X; the bot stands at 2000
		strip   bool  // Beth's list stripped (her death)
		noBuffs bool  // the leader's own list empty
		lack    bool  // the leader's own list lacks one buff for good
		steps   []step
	}{
		{name: "a buffer at 1100 holds it 60 s", cole: buffer(coleID), x: 3100, steps: []step{{d: 2 * time.Second}, {d: 61 * time.Second}, {d: 62 * time.Second, farm: true}}},
		{name: "a buffer at 900 holds nothing", cole: buffer(coleID), x: 2900, steps: []step{{d: 2 * time.Second, farm: true}}},
		{name: "a fighter at 1100 holds nothing", cole: mate(coleID, 20), x: 3100, steps: []step{{d: 2 * time.Second, farm: true}}},
		{name: "a stripped member holds it until rebuffed", cole: buffer(coleID), x: 2900, strip: true, steps: []step{
			{d: 2 * time.Second},
			{d: 3 * time.Second, farm: true, evs: []Event{PartySpelled{ObjectID: bethID}}},
		}},
		{name: "a stripped member never rebuffed holds it 60 s", cole: buffer(coleID), x: 2900, strip: true, steps: []step{
			{d: 2 * time.Second}, {d: 61 * time.Second}, {d: 62 * time.Second, farm: true},
		}},
		{name: "the leader's own list empty holds it", cole: buffer(coleID), x: 2900, noBuffs: true, steps: []step{{d: 2 * time.Second}}},
		{name: "a buff never landing ends only its own hold", cole: buffer(coleID), x: 2900, lack: true, steps: []step{
			{d: 2 * time.Second},
			{d: 61 * time.Second},
			{d: 62 * time.Second, farm: true},
			{d: 63 * time.Second, strip: true},
			{d: 122 * time.Second},
			{d: 123 * time.Second, farm: true},
		}},
		{name: "a stripped member with no buffer holds nothing", cole: mate(coleID, 20), x: 2900, strip: true, steps: []step{{d: 2 * time.Second, farm: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hour := mysticBuffs(t)
			b := newLeadSpotBrain(t, 1, []PartyMember{mate(bethID, 1), tt.cole}, testSpot("a", 2000, 0, 1, 3, 9))
			b.world.Objects = map[int32]*Object{}
			spotAt(b, 0, false, 3)
			b.spot.arrived = true
			b.world.Self.move = stopAt(Point{X: 2000})
			b.world.Apply(NPCInfo{ObjectID: mob, NPCID: 20001, Attackable: true, Pos: Point{X: 2300}}, at(time.Second))
			own := hour
			if tt.noBuffs {
				own = nil
			}
			if tt.lack {
				own = hour[1:]
			}
			beth := hour
			if tt.strip {
				beth = nil
			}
			feed(t, b, time.Second,
				AbnormalStatusUpdate{Effects: own},
				PartySpelled{ObjectID: bethID, Effects: beth},
				PartySpelled{ObjectID: coleID, Effects: hour},
				PartyMemberPosition{Members: []PartyMemberAt{{ObjectID: bethID, Pos: Point{X: 2500}}, {ObjectID: coleID, Pos: Point{X: tt.x}}}})
			for _, s := range tt.steps {
				if s.strip {
					feed(t, b, s.d, PartySpelled{ObjectID: bethID})
				}
				if len(s.evs) > 0 {
					for i, ev := range s.evs {
						if e, ok := ev.(PartySpelled); ok {
							e.Effects = hour
							s.evs[i] = e
						}
					}
					feed(t, b, s.d, s.evs...)
				}
				a, ok := b.ruleFarm(at(s.d))
				if farmed := ok && a.object == mob; farmed != s.farm {
					t.Fatalf("at %v: farmed %v (action %d on %#x), want %v", s.d, farmed, a.kind, a.object, s.farm)
				}
			}
		})
	}
}

// TestBufferPullHold: a Damage member holds its fresh pulls while a buffer
// of its slot is farther than partyBuffReach from the leader, or a buff of
// one is due on the party, for at most GatherWait (#949, item 2, composed
// with #938's member hold).
func TestBufferPullHold(t *testing.T) {
	tests := []struct {
		name    string
		cole    PartyMember
		x       int32 // Cole's reported X; Abel stands at 200
		strip   bool
		lack    bool          // the bot's own list lacks one buff for good
		stripAt time.Duration // Beth's list stripped at this step
		at      []time.Duration
		pulls   []bool
	}{
		{name: "a buffer at 1100 holds 60 s", cole: buffer(coleID), x: 1300, at: []time.Duration{time.Second, 60 * time.Second, 61 * time.Second}, pulls: []bool{false, false, true}},
		{name: "a buffer at 500 holds nothing", cole: buffer(coleID), x: 700, at: []time.Duration{time.Second}, pulls: []bool{true}},
		{
			name: "a buff never landing ends only its own hold", cole: buffer(coleID), x: 700, lack: true, stripAt: 62 * time.Second,
			at: []time.Duration{time.Second, 61 * time.Second, 62 * time.Second, 122 * time.Second}, pulls: []bool{false, true, false, true},
		},
		{name: "a stripped mate holds 60 s", cole: buffer(coleID), x: 700, strip: true, at: []time.Duration{time.Second, 61 * time.Second}, pulls: []bool{false, true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hour := mysticBuffs(t)
			b := newPullBrain(t, RoleDamage)
			b.cfg.link = newSlotLink(standing{})
			b.setPartySlot(Command{Kind: CommandJoin, Arg: "Abel Beth Cole"})
			b.follow = followState{leader: abelID, radius: 200, anchor: Point{X: 200}, anchored: true}
			b.world.Apply(PartySmallWindowAll{LeaderID: abelID, Members: []PartyMember{mate(abelID, 20), mate(bethID, 20), tt.cole}}, t0)
			beth := hour
			if tt.strip {
				beth = nil
			}
			own := hour
			if tt.lack {
				own = hour[1:]
			}
			b.world.Apply(AbnormalStatusUpdate{Effects: own}, t0)
			b.world.Apply(PartySpelled{ObjectID: abelID, Effects: hour}, t0)
			b.world.Apply(PartySpelled{ObjectID: bethID, Effects: beth}, t0)
			b.world.Apply(PartySpelled{ObjectID: coleID, Effects: hour}, t0)
			b.world.Apply(PartyMemberPosition{Members: []PartyMemberAt{{ObjectID: coleID, Pos: Point{X: tt.x}}}}, t0)
			spawn(b, pullNear, 600)
			for i, d := range tt.at {
				if tt.stripAt != 0 && d == tt.stripAt {
					b.world.Apply(PartySpelled{ObjectID: bethID}, at(d))
				}
				if pulled := b.pullTarget(at(d)) == pullNear; pulled != tt.pulls[i] {
					t.Fatalf("at %v: pulled %v, want %v", d, pulled, tt.pulls[i])
				}
			}
		})
	}
}

// TestBufferReach: a buffer walks toward a member whose kit buff is due
// out of sight within GatherRange plus partyBuffReach (2200) of it; a
// member in sight is rule rebuff's, one farther is the gather's, a member
// buffed or dead needs no walk, and a leading buffer stays (#949, item 3).
func TestBufferReach(t *testing.T) {
	tests := []struct {
		name string
		edit func(b *Brain)
		rule string
	}{
		{name: "a stripped member out of sight at 1800", rule: "buff reach"},
		{name: "a stripped member out of sight at 3000", edit: func(b *Brain) {
			b.world.Apply(PartyMemberPosition{Members: []PartyMemberAt{{ObjectID: bethID, Pos: Point{X: 3000}}}}, at(time.Second))
		}},
		{name: "a stripped member in sight is rebuffed", edit: func(b *Brain) {
			b.world.Apply(CharInfo{ObjectID: bethID, Name: "Beth", Pos: Point{X: 800}}, at(time.Second))
		}, rule: "rebuff"},
		{name: "a member buffed", edit: func(b *Brain) {
			b.world.Apply(PartySpelled{ObjectID: bethID, Effects: []Effect{{SkillID: skillMight, Left: time.Hour}, {SkillID: skillShield, Left: time.Hour}}}, at(time.Second))
		}},
		{name: "a dead member", edit: func(b *Brain) {
			b.world.Apply(PartySmallWindowUpdate{Member: PartyMember{ObjectID: bethID, Name: "Beth", HP: 0, MaxHP: 100}}, at(time.Second))
		}},
		{name: "told to stay", edit: func(b *Brain) { b.orders.stay = true }},
		{name: "a leading buffer", edit: func(b *Brain) {
			b.setPartySlot(Command{Kind: CommandLead, Arg: "Abel Beth"})
			b.world.Apply(PartySmallWindowAll{LeaderID: selfID, Members: []PartyMember{mate(abelID, 20), mate(bethID, 20)}}, at(time.Second))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := walkOn(t, newBufferBrain(t))
			b.world.Apply(PartySpelled{ObjectID: bethID}, at(time.Second))
			b.world.Apply(PartyMemberPosition{Members: []PartyMemberAt{{ObjectID: bethID, Pos: Point{X: 1800}}}}, at(time.Second))
			if tt.edit != nil {
				tt.edit(b)
			}
			rule, a := b.decide(at(2 * time.Second))
			if tt.rule == "" {
				if rule == "buff reach" || rule == "rebuff" {
					t.Fatalf("decide = %q %d, want no walk or buff", rule, a.kind)
				}
				return
			}
			if rule != tt.rule || a.kind == actHold {
				t.Fatalf("decide = %q %d, want %q", rule, a.kind, tt.rule)
			}
			if rule == "buff reach" && (b.buffWalk.id != bethID || a.kind != actMove) {
				t.Fatalf("walk to %#x with action %d, want a move to Beth", b.buffWalk.id, a.kind)
			}
		})
	}
}

// TestBufferReachWalk: the buffer's walk re-aims at the due member only
// once it moved past Follow.Repath (250) from where the walk aimed, and a
// walk the walker finds unreachable holds the rule for buffRetry (#949,
// item 3).
func TestBufferReachWalk(t *testing.T) {
	b := walkOn(t, newBufferBrain(t))
	b.world.Apply(PartySpelled{ObjectID: bethID}, at(time.Second))
	report := func(x int32, d time.Duration) {
		b.world.Apply(PartyMemberPosition{Members: []PartyMemberAt{{ObjectID: bethID, Pos: Point{X: x}}}}, at(d))
	}
	for _, s := range []struct {
		x      int32
		d      time.Duration
		anchor int32
	}{{x: 1800, d: 2 * time.Second, anchor: 1800}, {x: 1900, d: 3 * time.Second, anchor: 1800}, {x: 2100, d: 4 * time.Second, anchor: 2100}} {
		report(s.x, s.d)
		if rule, a := b.decide(at(s.d)); rule != "buff reach" || b.buffWalk.anchor.X != s.anchor {
			t.Fatalf("Beth at %d: decide = %q %d aiming at %v, want buff reach at X %d", s.x, rule, a.kind, b.buffWalk.anchor, s.anchor)
		}
	}
	b.walk.unreachable(reasonBlocked)
	if rule, _ := b.decide(at(5 * time.Second)); rule == "buff reach" || !b.buffWalk.heldUntil.Equal(at(5*time.Second).Add(buffRetry)) {
		t.Fatalf("unreachable: decide = %q held until %v, want no walk until %v", rule, b.buffWalk.heldUntil, at(5*time.Second).Add(buffRetry))
	}
	if rule, _ := b.decide(at(6 * time.Second)); rule == "buff reach" {
		t.Fatal("walked again before buffRetry")
	}
}

// TestBufferDeathRebuff: a member's death strips its effects (Die, then an
// empty PartySpelled): each kit buff it held counts as lapsed, the buffer
// skips it while dead, and once it is revived in reach the buffer heals it
// first while under the heal's HP, then casts every kit buff due on it in
// kit order, each buff on it once per buffRetry (#949, death section).
func TestBufferDeathRebuff(t *testing.T) {
	b := newBufferBrain(t)
	b.world.Apply(CharInfo{ObjectID: bethID, Name: "Beth", Pos: Point{X: -300}}, t0)
	handleAt(t, b, at(time.Second),
		Die{ObjectID: bethID},
		PartySmallWindowUpdate{Member: PartyMember{ObjectID: bethID, Name: "Beth", HP: 0, MaxHP: 100}},
		PartySpelled{ObjectID: bethID})
	if n := len(b.lapsesWithin(at(time.Second))); n != 2 {
		t.Fatalf("lapsed %d, want Might and Shield", n)
	}
	if rule, a := b.decide(at(2 * time.Second)); a.object == bethID {
		t.Fatalf("decide = %q on the dead member", rule)
	}
	handleAt(t, b, at(3*time.Second),
		Revive{ObjectID: bethID},
		PartySmallWindowUpdate{Member: PartyMember{ObjectID: bethID, Name: "Beth", HP: 20, MaxHP: 100}})
	if miss := b.buffsMissing(at(3 * time.Second))["Beth"]; !slices.Equal(miss, []int32{skillMight, skillShield}) {
		t.Fatalf("missing on Beth %v, want Might and Shield", miss)
	}
	b.world.Target = bethID
	cast := func(d time.Duration) (string, int32) {
		t.Helper()
		rule, a := b.decide(at(d))
		if a.kind != actCast || a.object != bethID {
			t.Fatalf("at %v: decide = %q %d on %#x, want a cast on Beth", d, rule, a.kind, a.object)
		}
		b.buffSent(a, at(d))
		return rule, a.skill
	}
	if rule, skill := cast(4 * time.Second); rule != "heal" || skill != skillHeal {
		t.Fatalf("first %q %d, want the heal", rule, skill)
	}
	handleAt(t, b, at(5*time.Second), PartySmallWindowUpdate{Member: PartyMember{ObjectID: bethID, Name: "Beth", HP: 100, MaxHP: 100}})
	if rule, skill := cast(6 * time.Second); rule != "rebuff" || skill != skillMight {
		t.Fatalf("then %q %d, want Might", rule, skill)
	}
	// Might's MagicSkillUse is not in yet: buffRetry holds it, Shield goes.
	if rule, skill := cast(7 * time.Second); rule != "rebuff" || skill != skillShield {
		t.Fatalf("then %q %d, want Shield", rule, skill)
	}
	if rule, a := b.decide(at(8 * time.Second)); rule == "rebuff" && a.object == bethID {
		t.Fatalf("decide = %q %d on Beth within buffRetry", rule, a.skill)
	}
	if n := len(b.lapsesWithin(at(time.Second + buffLapseWindow))); n != 0 {
		t.Fatalf("lapsed %d an hour on, want none", n)
	}
}
