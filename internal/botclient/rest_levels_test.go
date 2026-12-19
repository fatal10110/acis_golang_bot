package botclient

import (
	"testing"
	"time"
)

// TestRestLevelsCraftKeepsRow is FE2's unit case for a rest another rule
// starts (docs/composition.md FE2 "Every reader of the thresholds"): a craft
// step sets resting itself, and that rest stands at the row's StandMP, also
// after a rest of the rule's own at the same spot stood on need. A spec cannot
// reach it: the crafter holds no spot while its craft runs.
func TestRestLevelsCraftKeepsRow(t *testing.T) {
	p := DefaultPersona()
	p.IdleChance, p.Role, p.RestOnNeed = 0, RoleDamage, true
	b, _ := newTestBrain(t, p)
	self := &b.world.Self
	self.ClassID, self.Level = ClassRogue, 20
	self.HP, self.MaxHP, self.MaxMP = 100, 100, 100
	self.PAtk, self.PDef, self.Evasion, self.Accuracy, self.PAtkSpd = 6, 100, 50, 50, 416
	b.cfg.Travel = RestSpotTravel(16)
	b.cfg.Spots = NewSpotRegistry(RestSpot(), 1)
	b.spot.held = true
	b.world.Apply(SkillList{Skills: []KnownSkill{{ID: skillMortalBlow, Level: 1}}}, t0)

	now := at(time.Second)
	rest := func(mp int32, sitting, want bool) {
		t.Helper()
		now = now.Add(5 * time.Second)
		self.MP, self.Sitting = mp, sitting
		rule, a := b.decide(now)
		if toggled := rule == "rest" && a.kind == ActSitStand; toggled != want {
			t.Fatalf("MP %d sitting %v: rule %q action %d, want a toggle %v", mp, sitting, rule, a.kind, want)
		}
	}
	// The rule's own rest: the reserve and two kills, 66 MP.
	rest(19, false, true)
	rest(66, true, true)
	rest(66, false, false)
	// A craft step's (crafter_make.go), the spot still held (the spot rule,
	// with no navigation here, gave it up meanwhile).
	b.spot.held, b.resting = true, true
	rest(35, false, true)
	rest(79, true, false)
	rest(80, true, true)
	if !b.spot.held {
		t.Fatal("no spot held in the craft's rest: the case proves nothing")
	}
}

// TestRestLevelsCraftKeepsRowInTownSpell is the case of the town spell's
// levels (sit at SitMP, stand restBand over it): a rest another rule set, the
// crafter's, keeps the row's StandMP there too, where the recipe's MP is. A spec
// cannot reach it: the rest is set by a craft step.
func TestRestLevelsCraftKeepsRowInTownSpell(t *testing.T) {
	p := DefaultPersona()
	p.IdleChance = 0
	p.Town = TownPolicy{HopMin: time.Hour, HopMax: 2 * time.Hour}
	b, _ := newTestBrain(t, p)
	if !b.townLife() {
		t.Fatal("not in the town spell: the case proves nothing")
	}
	self := &b.world.Self
	self.ClassID, self.Level = ClassRogue, 20
	self.HP, self.MaxHP, self.MaxMP = 100, 100, 100
	now := at(time.Second)
	rest := func(mp int32, sitting, want bool) {
		t.Helper()
		now = now.Add(5 * time.Second)
		self.MP, self.Sitting = mp, sitting
		rule, a := b.decide(now)
		if toggled := rule == "rest" && a.kind == ActSitStand; toggled != want {
			t.Fatalf("MP %d sitting %v: rule %q action %d, want a toggle %v", mp, sitting, rule, a.kind, want)
		}
	}
	b.resting = true
	rest(35, false, true)
	rest(79, true, false)
	rest(80, true, true)
}

// TestRestLevelsTownSpellEndsSeated is the case of a rest that starts in the
// town spell and outlasts it: the spell's stand level is not kept (restStand),
// so a bot seated when the spell ends stands at the build's StandMP, not at its
// reserve. A spec cannot reach it: the spell ends by the rotation's clock.
func TestRestLevelsTownSpellEndsSeated(t *testing.T) {
	p := DefaultPersona()
	p.IdleChance, p.Role, p.RestOnNeed = 0, RoleDamage, true
	p.SitHP, p.SitMP, p.MPReserve, p.StandHP, p.StandMP = 40, 30, 50, 90, 90
	p.Town = TownPolicy{HopMin: time.Hour, HopMax: 2 * time.Hour}
	b, _ := newTestBrain(t, p)
	if !b.townLife() {
		t.Fatal("not in the town spell: the case proves nothing")
	}
	self := &b.world.Self
	self.ClassID, self.Level = ClassRogue, 20
	self.HP, self.MaxHP, self.MaxMP = 100, 100, 100
	b.world.Apply(SkillList{Skills: []KnownSkill{{ID: skillMortalBlow, Level: 1}}}, t0)

	now := at(time.Second)
	rest := func(mp int32, sitting, want bool) {
		t.Helper()
		now = now.Add(5 * time.Second)
		self.MP, self.Sitting = mp, sitting
		rule, a := b.decide(now)
		if toggled := rule == "rest" && a.kind == ActSitStand; toggled != want {
			t.Fatalf("MP %d sitting %v: rule %q action %d, want a toggle %v", mp, sitting, rule, a.kind, want)
		}
	}
	rest(25, false, true) // sits under the sit level
	if b.restStand != 0 {
		t.Fatalf("restStand %d after a rest started in the town spell, want none", b.restStand)
	}
	b.persona.Town = TownPolicy{} // the spell ends while the bot is seated
	if b.townLife() {
		t.Fatal("still in the town spell: the case proves nothing")
	}
	rest(50, true, false) // the reserve is not where it stands
	rest(89, true, false)
	rest(90, true, true)
}
