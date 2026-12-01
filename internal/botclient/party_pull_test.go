package botclient

import (
	"testing"
	"time"
)

// The pull and defence tests' monsters: near (400 from the leader), next
// (550) and far (900, past PullRange 600).
const (
	pullNear = int32(0x50000301)
	pullNext = int32(0x50000302)
	pullFar  = int32(0x50000303)
)

// newPullBrain is a member of role in Abel's party with Beth, all three in
// sight: Abel at X 200, the bot at 0 (its slot, taken once: anchored), Beth
// at -200; every buff lasts an hour. The assist delay is 1 s.
func newPullBrain(t *testing.T, role Role) *Brain {
	t.Helper()
	p := DefaultPersona()
	p.Role = role
	p.IdleChance = 0
	p.AssistMin, p.AssistMax = time.Second, time.Second
	b, _ := newTestBrain(t, p)
	b.world.Self.move = stopAt(Point{})
	b.world.Apply(CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: 200}}, t0)
	b.world.Apply(CharInfo{ObjectID: bethID, Name: "Beth", Pos: Point{X: -200}}, t0)
	b.world.Apply(PartySmallWindowAll{LeaderID: abelID, Members: []PartyMember{mate(abelID, 20), mate(bethID, 20)}}, t0)
	hour := []Effect{{SkillID: skillMight, Left: time.Hour}, {SkillID: skillShield, Left: time.Hour}, {SkillID: skillChantBattle, Left: time.Hour}, {SkillID: skillSoulShield, Left: time.Hour}}
	b.world.Apply(AbnormalStatusUpdate{Effects: hour}, t0)
	b.world.Apply(PartySpelled{ObjectID: abelID, Effects: hour}, t0)
	b.world.Apply(PartySpelled{ObjectID: bethID, Effects: hour}, t0)
	b.follow = followState{leader: abelID, radius: 200, anchor: Point{X: 200}, anchored: true}
	return b
}

// spawn puts monster id at x in sight.
func spawn(b *Brain, id, x int32) {
	b.world.Apply(NPCInfo{ObjectID: id, NPCID: 20001, Attackable: true, Pos: Point{X: x}}, t0)
}

// TestPartyPull: a Damage member out of combat at its follow slot, its
// leader in sight, with no assist or defence pending, attacks the monster
// nearest it within PullRange (600) of the leader (#938). Every gate line
// closed means no pull, the member then follows; a Support member never
// pulls; Pull off is today's assist-only play. A member sitting rested
// stands up first, a cast in flight holds the turn, and a member resting
// (rule "rest") pulls nothing.
func TestPartyPull(t *testing.T) {
	tests := []struct {
		name  string
		role  Role
		setup func(b *Brain)
		// want is the monster pulled, 0 for no pull.
		want int32
		// stand: rule "pull" stands up first (RequestActionUse); hold: rule
		// "pull" holds the turn and sends nothing; rule: the rule that takes
		// the turn instead of a pull.
		stand, hold bool
		rule        string
	}{
		{name: "the nearest monster near the leader", role: RoleDamage, want: pullNear},
		{name: "its target goes first", role: RoleDamage, setup: func(b *Brain) { b.world.Target = pullNext }, want: pullNext},
		{name: "a monster past PullRange is left", role: RoleDamage, setup: func(b *Brain) {
			delete(b.world.Objects, pullNear)
			delete(b.world.Objects, pullNext)
		}},
		{name: "a support member never pulls", role: RoleSupport},
		{name: "pull off", role: RoleDamage, setup: func(b *Brain) { b.persona.Party.Pull = false }},
		{name: "in combat", role: RoleDamage, setup: func(b *Brain) { b.world.Self.InCombat = true }},
		{name: "a pending assist", role: RoleDamage, setup: func(b *Brain) {
			b.handleOne(t, Attack{AttackerID: abelID, Pos: Point{X: 200}, Hits: []AttackHit{{TargetID: pullFar}}}, at(500*time.Millisecond))
		}},
		{name: "a duel", role: RoleDamage, setup: func(b *Brain) { b.pvp.duel = Duel{Phase: DuelAsked, Name: "Zed", Since: at(time.Second)} }},
		{name: "a party trip", role: RoleDamage, setup: func(b *Brain) { b.trip.follow, b.trip.v.npcID = true, 30006 }},
		{name: "walking to the slot", role: RoleDamage, setup: func(b *Brain) { b.follow.traveling = true }},
		{name: "a re-path pending", role: RoleDamage, setup: func(b *Brain) { b.follow.at = at(2 * time.Second) }},
		{name: "no slot taken yet", role: RoleDamage, setup: func(b *Brain) { b.follow = followState{} }},
		{name: "the leader moved on", role: RoleDamage, setup: func(b *Brain) { b.world.Objects[abelID].move = stopAt(Point{X: 500}) }},
		{name: "the bot drifted off", role: RoleDamage, setup: func(b *Brain) { b.world.Self.move = stopAt(Point{X: -450}) }},
		{name: "the leader dead", role: RoleDamage, setup: func(b *Brain) { b.world.Objects[abelID].Dead = true }},
		{name: "the leader out of sight", role: RoleDamage, setup: func(b *Brain) { delete(b.world.Objects, abelID) }},
		{name: "told to follow a commander", role: RoleDamage, setup: func(b *Brain) { b.orders.follow = talbotID }},
		{name: "told to assist a commander", role: RoleDamage, setup: func(b *Brain) { b.orders.assist = talbotID }},
		{name: "the party leader", role: RoleDamage, setup: func(b *Brain) {
			b.world.Apply(PartySmallWindowAll{LeaderID: selfID, Members: []PartyMember{mate(abelID, 20), mate(bethID, 20)}}, t0)
		}},
		{name: "sitting rested stands up first", role: RoleDamage, setup: func(b *Brain) {
			s := &b.world.Self
			s.HP, s.MaxHP, s.MP, s.MaxMP, s.Sitting = 100, 100, 100, 100, true
		}, stand: true},
		{name: "a cast in flight holds", role: RoleDamage, setup: func(b *Brain) { b.world.Self.castEnd = at(3 * time.Second) }, hold: true},
		{name: "a cast asked for holds", role: RoleDamage, setup: func(b *Brain) { b.castAt = at(900 * time.Millisecond) }, hold: true},
		{name: "resting pulls nothing", role: RoleDamage, setup: func(b *Brain) {
			s := &b.world.Self
			s.HP, s.MaxHP, s.MP, s.MaxMP = 20, 100, 100, 100
		}, rule: "rest"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPullBrain(t, tt.role)
			spawn(b, pullNear, 600)
			spawn(b, pullNext, 750)
			spawn(b, pullFar, 1100)
			if tt.setup != nil {
				tt.setup(b)
			}
			rule, a := b.decide(at(time.Second))
			switch {
			case tt.stand:
				if rule != "pull" || a.kind != actSitStand {
					t.Fatalf("rule %q action %d, want rule pull standing up", rule, a.kind)
				}
				return
			case tt.hold:
				if rule != "pull" || a.payload != nil {
					t.Fatalf("rule %q action %d, want rule pull holding the turn", rule, a.kind)
				}
				return
			case tt.rule != "" && rule != tt.rule:
				t.Fatalf("rule %q, want %q", rule, tt.rule)
			}
			if pulled := rule == "pull"; pulled != (tt.want != 0) || pulled && a.object != tt.want {
				t.Fatalf("rule %q action %d on %#x, want a pull of %#x", rule, a.kind, a.object, tt.want)
			}
			if tt.want != 0 && a.kind != actSelect && a.kind != actAttack {
				t.Fatalf("pull action %d, want a selection or an attack", a.kind)
			}
		})
	}
}

// TestPartyPullGather: a member of a bot party holds its fresh pulls while
// a bot member of its slot is farther than GatherRange (1200) from the
// leader, the way the leader holds its farm target, for at most GatherWait
// (60 s); a player that far holds nothing.
func TestPartyPullGather(t *testing.T) {
	tests := []struct {
		name   string
		member PartyMember
		at     []time.Duration
		pulls  []bool
	}{
		{name: "a bot behind holds 60 s", member: mate(coleID, 20), at: []time.Duration{time.Second, 60 * time.Second, 61 * time.Second}, pulls: []bool{false, false, true}},
		{name: "a player behind holds nothing", member: mate(talbotID, 20), at: []time.Duration{time.Second}, pulls: []bool{true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPullBrain(t, RoleDamage)
			b.cfg.link = newSlotLink(standing{})
			b.setPartySlot(Command{Kind: CommandJoin, Arg: "Abel Beth Cole"})
			b.follow = followState{leader: abelID, radius: 200, anchor: Point{X: 200}, anchored: true}
			b.world.Apply(PartySmallWindowAll{LeaderID: abelID, Members: []PartyMember{mate(abelID, 20), mate(bethID, 20), tt.member}}, t0)
			b.world.Apply(PartyMemberPosition{Members: []PartyMemberAt{{ObjectID: tt.member.ObjectID, Pos: Point{X: 2000}}}}, t0)
			spawn(b, pullNear, 600)
			for i, d := range tt.at {
				id := b.pullTarget(at(d))
				if pulled := id == pullNear; pulled != tt.pulls[i] {
					t.Fatalf("at %v: pull %#x, want a pull %v", d, id, tt.pulls[i])
				}
			}
		})
	}
}

// TestPartyDefend: a member defends a party mate (the leader or another)
// from a monster hitting it, after the assist delay (1 s), whatever its role
// (#939): ahead of the leader's assist and a fresh pull, behind its own
// attacker and a support's heal. A player hitting a mate, a stale hit, a
// hit on no mate or on a dead mate, and a hit before the bot left the party
// start nothing.
func TestPartyDefend(t *testing.T) {
	hit := func(by, on int32) Event { return Attack{AttackerID: by, Hits: []AttackHit{{TargetID: on, Damage: 20}}} }
	tests := []struct {
		name  string
		role  Role
		setup func(b *Brain)
		evs   []Event
		// d is when the bot decides, the hits arriving at 1 s.
		d        time.Duration
		wantRule string
		wantObj  int32
		// noPlan: the hits leave no defence planned.
		noPlan bool
	}{
		{name: "a monster hitting a mate", role: RoleSupport, evs: []Event{hit(pullFar, bethID)}, d: 2 * time.Second, wantRule: "assist", wantObj: pullFar},
		{name: "a monster hitting the leader", role: RoleSupport, evs: []Event{hit(pullFar, abelID)}, d: 2 * time.Second, wantRule: "assist", wantObj: pullFar},
		{name: "a monster casting at a mate", role: RoleSupport, evs: []Event{MagicSkillUse{CasterID: pullFar, TargetID: bethID, SkillID: 4001, Level: 1}}, d: 2 * time.Second, wantRule: "assist", wantObj: pullFar},
		{name: "a damage member defends too", role: RoleDamage, evs: []Event{hit(pullFar, bethID)}, d: 2 * time.Second, wantRule: "assist", wantObj: pullFar},
		{name: "not before the delay", role: RoleSupport, evs: []Event{hit(pullFar, bethID)}, d: 1500 * time.Millisecond},
		{name: "not past the attacker window", role: RoleSupport, evs: []Event{hit(pullFar, bethID)}, d: 12 * time.Second},
		{name: "a damage member pulls no fresh monster meanwhile", role: RoleDamage, evs: []Event{hit(pullFar, bethID)}, d: 1500 * time.Millisecond},
		{name: "a player hitting a mate", role: RoleSupport, evs: []Event{hit(talbotID, bethID)}, d: 2 * time.Second},
		{name: "a player casting at a mate", role: RoleSupport, evs: []Event{MagicSkillUse{CasterID: talbotID, TargetID: bethID, SkillID: 4001, Level: 1}}, d: 2 * time.Second},
		{name: "a monster hitting no mate", role: RoleSupport, evs: []Event{hit(pullFar, zedID)}, d: 2 * time.Second},
		{name: "a monster hitting a dead mate", role: RoleSupport, setup: func(b *Brain) { b.world.Objects[bethID].Dead = true }, evs: []Event{hit(pullFar, bethID)}, d: 2 * time.Second, noPlan: true},
		{name: "left the party before the delay", role: RoleSupport, evs: []Event{hit(pullFar, bethID), PartySmallWindowDeleteAll{}}, d: 2 * time.Second},
		{name: "assist delay 0 defends no one", role: RoleSupport, setup: func(b *Brain) { b.persona.AssistMax = 0 }, evs: []Event{hit(pullFar, bethID)}, d: 2 * time.Second},
		{name: "ahead of the leader's assist", role: RoleSupport, evs: []Event{hit(abelID, pullNext), hit(pullFar, bethID)}, d: 2 * time.Second, wantRule: "assist", wantObj: pullFar},
		{name: "the first monster is kept", role: RoleSupport, evs: []Event{hit(pullFar, bethID), hit(pullNext, abelID)}, d: 2 * time.Second, wantRule: "assist", wantObj: pullFar},
		{name: "in combat with no attacker", role: RoleSupport, setup: func(b *Brain) { b.world.Self.InCombat = true }, evs: []Event{hit(pullFar, bethID)}, d: 2 * time.Second, wantRule: "attacked", wantObj: pullFar},
		{name: "its own attacker first", role: RoleSupport, setup: func(b *Brain) { b.world.Self.InCombat = true }, evs: []Event{hit(pullFar, bethID), hit(pullNext, selfID)}, d: 2 * time.Second, wantRule: "attacked", wantObj: pullNext},
		{name: "a support heals first", role: RoleSupport, setup: func(b *Brain) {
			b.world.Apply(SkillList{Skills: []KnownSkill{{ID: skillHeal, Level: 1}}}, t0)
			b.world.Apply(PartySmallWindowUpdate{Member: PartyMember{ObjectID: bethID, Name: "Beth", Level: 20, HP: 40, MaxHP: 100}}, t0)
		}, evs: []Event{hit(pullFar, bethID)}, d: 2 * time.Second, wantRule: "heal", wantObj: bethID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPullBrain(t, tt.role)
			b.world.Apply(CharInfo{ObjectID: talbotID, Name: "Talbot", Pos: Point{X: -400}}, t0)
			b.world.Apply(CharInfo{ObjectID: zedID, Name: "Zed", Pos: Point{X: -400}}, t0)
			spawn(b, pullNext, 750)
			spawn(b, pullFar, 1100)
			if tt.setup != nil {
				tt.setup(b)
			}
			for _, ev := range tt.evs {
				b.handleOne(t, ev, at(time.Second))
			}
			planned := b.defend.target
			rule, a := b.decide(at(tt.d))
			if tt.wantRule == "" {
				if rule == "assist" || rule == "pull" || rule == "attacked" || a.object == pullFar {
					t.Fatalf("rule %q action %d on %#x, want no fight", rule, a.kind, a.object)
				}
				if tt.noPlan && planned != 0 {
					t.Fatalf("defend plan on %#x, want none for a dead mate", planned)
				}
				return
			}
			if rule != tt.wantRule || a.object != tt.wantObj {
				t.Fatalf("rule %q action %d on %#x, want %q on %#x", rule, a.kind, a.object, tt.wantRule, tt.wantObj)
			}
		})
	}
}
