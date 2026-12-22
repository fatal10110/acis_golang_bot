package farming

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestUpkeepGate: the rule starts no fight on a fresh monster while the
// servitor's upkeep blocks (its next checkpoint is due and unpaid), does with
// the upkeep carried, and goes on with a fight the bot or its servitor is in.
func TestUpkeepGate(t *testing.T) {
	now := at(time.Minute)
	for _, tt := range []struct {
		name  string
		setup func(r *rig)
		want  bool
	}{
		{name: "fresh monster"},
		{name: "fresh monster, upkeep carried", setup: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 700, TemplateID: crystalC, Count: 1}}}, t0)
		}, want: true},
		{name: "attacker", setup: func(r *rig) { r.hit(mobA, now) }, want: true},
		{name: "target hits only the servitor: the fight goes on", setup: func(r *rig) {
			r.w.Apply(botclient.Attack{AttackerID: mobA, Hits: []botclient.AttackHit{{TargetID: kaiServitor, Damage: 5}}}, now)
		}, want: true},
		{name: "target the bot opened on: the fight goes on", setup: func(r *rig) {
			var a botclient.Action
			a.SetKind(botclient.ActAttack)
			a.SetObject(mobA)
			r.c.AttackSent(a, now)
		}, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.kit = botclient.ClassKit{Summons: []int32{skillSummonKai}}
			r.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: skillSummonKai, Level: 1}}}, t0)
			r.withServitor()
			r.w.Apply(botclient.PetInfo{
				SummonType: botclient.SummonServitor, ObjectID: kaiServitor, TemplateID: kaiNPC, Level: 42,
				Pos: Point{X: 50, Y: 50}, CurHP: 1000, MaxHP: 1000, CurMP: 300, MaxMP: 300,
			}, t0)
			// The lifetime bar: the checkpoint at 1120 s is 1 s away.
			r.w.Apply(botclient.SetSummonRemainTime{Total: 1200 * time.Second, Remaining: 1121 * time.Second}, t0)
			if tt.setup != nil {
				tt.setup(r)
			}
			if _, ok := r.f.Rule(now); ok != tt.want {
				t.Fatalf("Rule = %v, want %v", ok, tt.want)
			}
		})
	}
}

// TestMayFightGate: a monster combat may not fight (its Fight hook refuses it)
// is no farm target, neither the selected one nor the nearest; the next is.
func TestMayFightGate(t *testing.T) {
	now := at(time.Minute)
	for _, tt := range []struct {
		name   string
		target int32
	}{
		{"nearest", 0},
		{"selected", mobA},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.c.Hooks().Fight = func(id int32, _ *botclient.Object, _ time.Time) bool { return id != mobA }
			r.w.Target = tt.target
			if got := r.f.Target(now); got != mobB {
				t.Fatalf("Target = %#x, want %#x", got, mobB)
			}
		})
	}
}

// TestShunsGate: while the repeated-death breaker holds, the monster that
// killed the bot is no farm target (the selected one or the nearest), but one
// that hits the bot is still fought back; with the breaker not broken it is.
func TestShunsGate(t *testing.T) {
	now := at(time.Minute)
	for _, tt := range []struct {
		name   string
		run    int
		target int32
		hit    bool
		want   int32
	}{
		{name: "nearest", run: 1, want: mobB},
		{name: "selected", run: 1, target: mobA, want: mobB},
		{name: "it hits the bot: fought back", run: 1, hit: true, want: mobA},
		{name: "the breaker not broken", run: 2, want: mobA},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.persona.Spots.DeathRun, r.persona.Spots.DeathWindow = tt.run, time.Hour
			r.withDeath()
			r.diesTo(mobA, at(0))
			r.w.Target = tt.target
			if tt.hit {
				r.hit(mobA, now)
			}
			if got := r.f.Target(now); got != tt.want {
				t.Fatalf("Target = %#x, want %#x", got, tt.want)
			}
		})
	}
}

// TestRestraintGate: a level 20 leader whose lead slot marks it a non-hitter
// (D59) neither picks the nearer level 2 monster (2 + 5 is below 20) nor takes
// it as its hardest hitter, but the farther level 18 one; with both restrained
// it has no target; with restraint off it picks the nearest.
func TestRestraintGate(t *testing.T) {
	now := at(time.Minute)
	for _, tt := range []struct {
		name     string
		restrain bool
		hitBy    int32
		other    int32 // npcB's level
		want     int32
	}{
		{name: "the level 18 monster", restrain: true, other: 18, want: mobB},
		{name: "an attacker restrained: not its hardest hitter", restrain: true, hitBy: mobA, other: 18, want: mobB},
		{name: "both restrained: none", restrain: true, other: 2, want: 0},
		{name: "restraint off: the nearest", other: 18, want: mobA},
		{name: "restraint off: the attacker", hitBy: mobB, other: 18, want: mobB},
		{name: "an unrestrained attacker comes first", restrain: true, hitBy: mobB, other: 18, want: mobB},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.persona.Party.Restrain = tt.restrain
			r.c.Hooks().Slot = func() botclient.Command { return botclient.Command{Kind: botclient.CommandLead, NonHitter: true} }
			r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Loot: 1, Members: []botclient.PartyMember{
				{ObjectID: pcID, Name: "Mate", Level: 20, HP: 100, MaxHP: 100},
			}}, t0)
			if tt.other == 2 {
				r.w.Objects[mobB].NPCID = npcA // a second level 2 template
			}
			if tt.hitBy != 0 {
				r.hit(tt.hitBy, now)
			}
			if got := r.f.Target(now); got != tt.want {
				t.Fatalf("Target = %#x, want %#x", got, tt.want)
			}
		})
	}
}
