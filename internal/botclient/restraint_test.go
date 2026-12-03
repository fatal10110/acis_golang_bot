package botclient

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

const restraintLeaderID = int32(0x10000077)

// restraintBrain is a bot of class at level 37 in combat with npcID, a
// monster of level mob, knowing skills, a member of its bot party under
// slot (a join of "Leader"): handed the party window as a session is.
func restraintBrain(t *testing.T, class int32, mob int, slot Command, skills ...int32) *Brain {
	t.Helper()
	b := soloHealer(t, class, 37, false, skills...)
	b.cfg.Travel.npcLevels = map[int32]int{20001: mob}
	linkBrain(b, standing{})
	b.setPartySlot(slot)
	b.world.Apply(PartySmallWindowAll{LeaderID: restraintLeaderID, Loot: 1, Members: []PartyMember{
		{ObjectID: restraintLeaderID, Name: "Leader", Level: 37, HP: 100, MaxHP: 100},
	}}, t0)
	return b
}

// offensive reports whether a selects, casts at or swings at a monster.
func offensive(a Action) bool {
	return a.kind == actSelect || a.kind == actAttack || a.kind == actCast && a.object != selfID
}

// TestRestraintOutnumbered checks a Cleric healer member at level 37 of
// its bot party hit by two monsters (D59, #1057): at level 24 (24 + 5 is
// below 37) it roots or sleeps neither, nukes and swings at neither, and
// flees, under its OutmatchedHP or above it; at level 33 (33 + 5 is not
// below 37) it selects the second attacker for Dryad Root under
// OutmatchedHP and fights above it. Restraint off, it fights the level 24
// pair too.
func TestRestraintOutnumbered(t *testing.T) {
	now := at(time.Second)
	join := Command{Kind: CommandJoin, Arg: "Leader"}
	for _, tt := range []struct {
		mob      int
		hp       int32
		restrain bool
		flees    bool
	}{
		{24, 40, true, true},
		{24, 100, true, true},
		{33, 40, true, false},
		{33, 100, true, false},
		{24, 40, false, false},
		{24, 100, false, false},
	} {
		t.Run(fmt.Sprintf("mob %d hp %d restrain %v", tt.mob, tt.hp, tt.restrain), func(t *testing.T) {
			b := restraintBrain(t, classCleric, tt.mob, join, skillHeal, skillWindStrike, skillDryadRoot)
			b.persona.Party.Restrain = tt.restrain
			hitByTwo(b)
			b.world.Self.HP = tt.hp
			a, ok := b.ruleOutnumbered(now)
			if !ok {
				t.Fatal("ruleOutnumbered passed the turn")
			}
			if tt.flees {
				if offensive(a) || b.fleeing.from == 0 {
					t.Fatalf("ruleOutnumbered = kind %d skill %d object %#x, fleeing from %#x, want the flee and nothing offensive", a.kind, a.skill, a.object, b.fleeing.from)
				}
				return
			}
			if !offensive(a) || b.fleeing.from != 0 {
				t.Fatalf("ruleOutnumbered = kind %d skill %d object %#x, fleeing from %#x, want a select, cast or swing", a.kind, a.skill, a.object, b.fleeing.from)
			}
			if tt.hp == 40 && a.object != rowNPC2 {
				t.Fatalf("ruleOutnumbered selects %#x, want the second attacker for Dryad Root", a.object)
			}
		})
	}
}

// TestRestraintFightRules checks the fight rules of a restrained healer
// member (D59): rule 5 neither nukes nor swings at the one level 24 monster
// hitting it, and the assist rule leaves the leader's level 24 target
// alone; a level 33 one is fought by both.
func TestRestraintFightRules(t *testing.T) {
	now := at(time.Second)
	for _, tt := range []struct {
		mob  int
		hits bool
	}{{24, false}, {33, true}} {
		b := restraintBrain(t, classCleric, tt.mob, Command{Kind: CommandJoin, Arg: "Leader"}, skillHeal, skillWindStrike)
		// The leader hits it too: the healer's Wind Strike goes on the
		// leader's target (TargetLeaderTarget).
		b.assist = assistPlan{target: npcID, seen: now}
		b.world.Apply(Attack{AttackerID: npcID, Pos: b.world.Objects[npcID].Position(t0), Hits: []AttackHit{{TargetID: selfID, Damage: 10}}}, t0)
		a, _ := b.ruleAttacked(now)
		if offensive(a) != tt.hits {
			t.Errorf("mob %d: ruleAttacked = kind %d skill %d object %#x, want offensive %v", tt.mob, a.kind, a.skill, a.object, tt.hits)
		}
		if a := b.fight(npcID, now); offensive(a) != tt.hits {
			t.Errorf("mob %d: fight = kind %d skill %d object %#x, want offensive %v", tt.mob, a.kind, a.skill, a.object, tt.hits)
		}

		b = restraintBrain(t, classCleric, tt.mob, Command{Kind: CommandJoin, Arg: "Leader"}, skillHeal, skillWindStrike)
		b.world.Self.InCombat = false
		b.assist = assistPlan{alarm: alarm{at: t0}, target: npcID, seen: now}
		a, ok := b.ruleAssist(now)
		if ok != tt.hits || offensive(a) != tt.hits {
			t.Errorf("mob %d: ruleAssist = kind %d object %#x (%v), want offensive %v", tt.mob, a.kind, a.object, ok, tt.hits)
		}
	}
}

// TestRestraintNonHitter checks Command.NonHitter (D59): valid on a lead or
// a join only, and a workshop (an Artisan) whose join marks it a non-hitter
// neither selects nor swings at the level 24 monster hitting it; one with a
// plain join, or a non-hitter out of its bot party, fights it.
func TestRestraintNonHitter(t *testing.T) {
	for _, tt := range []struct {
		c    Command
		want bool
	}{
		{Command{Kind: CommandLead, Arg: "Abel", NonHitter: true}, true},
		{Command{Kind: CommandJoin, Arg: "Abel", NonHitter: true}, true},
		{Command{Kind: CommandUnparty, NonHitter: true}, false},
		{Command{Kind: CommandStay, NonHitter: true}, false},
		{Command{Kind: CommandJoin, Arg: "Abel", Keepers: true, NonHitter: true}, false},
	} {
		if got := tt.c.valid(); got != tt.want {
			t.Errorf("%+v valid = %v, want %v", tt.c, got, tt.want)
		}
	}
	if s := (Command{Kind: CommandJoin, Arg: "Abel", NonHitter: true}).String(); s != "join Abel" {
		t.Errorf("String = %q, want join Abel", s)
	}

	now := at(time.Second)
	for _, tt := range []struct {
		name      string
		nonHitter bool
		party     bool
		hits      bool
	}{
		{"non-hitter", true, true, false},
		{"hitter", false, true, true},
		{"non-hitter out of its party", true, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := restraintBrain(t, classArtisan, 24, Command{Kind: CommandJoin, Arg: "Leader", NonHitter: tt.nonHitter})
			b.persona.Role = RoleDamage
			b.persona.Workshop = WorkshopPersona().Workshop
			b.builtOK = false
			if !tt.party {
				b.world.Party = Party{}
			}
			b.world.Apply(Attack{AttackerID: npcID, Pos: b.world.Objects[npcID].Position(t0), Hits: []AttackHit{{TargetID: selfID, Damage: 10}}}, t0)
			a, _ := b.ruleAttacked(now)
			if offensive(a) != tt.hits {
				t.Fatalf("ruleAttacked = kind %d object %#x, want offensive %v", a.kind, a.object, tt.hits)
			}
		})
	}
}

// TestRestraintCritical checks ruleCritical of a restrained healer member
// whose kit drains (D59): at critical HP it does not drain the level 24
// monster hitting it but heals itself; the level 33 one it drains.
func TestRestraintCritical(t *testing.T) {
	now := at(time.Second)
	for _, tt := range []struct {
		mob   int
		skill int32
	}{{24, skillHeal}, {33, skillDrainHealth}} {
		b := restraintBrain(t, classCleric, tt.mob, Command{Kind: CommandJoin, Arg: "Leader"}, skillHeal, skillDrainHealth)
		bd := b.build()
		bd.Kit.Rotation = append([]Step{{Skill: skillDrainHealth, SelfHPBelow: 60}}, slices.Clone(bd.Kit.Rotation)...)
		b.built = bd
		b.world.Apply(Attack{AttackerID: npcID, Pos: b.world.Objects[npcID].Position(t0), Hits: []AttackHit{{TargetID: selfID, Damage: 10}}}, t0)
		b.world.Self.HP = 10
		a, ok := b.ruleCritical(now)
		if tt.skill == skillHeal && ok && a.kind == actSelect && a.object == selfID {
			// The heal selects the bot first.
			b.world.Target = selfID
			a, ok = b.ruleCritical(now)
		}
		want := map[int32]int32{skillHeal: selfID, skillDrainHealth: npcID}[tt.skill]
		if !ok || a.kind != actCast || a.skill != tt.skill || a.object != want {
			t.Fatalf("mob %d: ruleCritical = kind %d skill %d object %#x (%v), want a cast of %d on %#x", tt.mob, a.kind, a.skill, a.object, ok, tt.skill, want)
		}
	}
}
