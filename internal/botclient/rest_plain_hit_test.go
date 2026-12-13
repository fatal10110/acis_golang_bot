package botclient

import (
	"testing"
	"time"
)

// TestRestPlainHitCraftKeepsMP: a rest a craft step starts is not the rest
// rule's own, so a bot that wins with the plain hit still sits it through to
// the row's StandMP (docs/composition.md FE2 "Every reader of the
// thresholds"). A spec cannot reach it: the crafter holds no spot while its
// craft runs.
func TestRestPlainHitCraftKeepsMP(t *testing.T) {
	p := DefaultPersona()
	p.IdleChance, p.Role, p.RestPlainHit = 0, RoleDamage, true
	b, _ := newTestBrain(t, p)
	self := &b.world.Self
	self.ClassID, self.Level = ClassRogue, 20
	self.HP, self.MaxHP, self.MaxMP = 100, 100, 100
	self.PAtk, self.PDef, self.Evasion, self.Accuracy, self.PAtkSpd = 200, 100, 50, 50, 416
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
		if toggled := rule == "rest" && a.kind == actSitStand; toggled != want {
			t.Fatalf("MP %d sitting %v: rule %q action %d, want a toggle %v", mp, sitting, rule, a.kind, want)
		}
	}
	// The rule's own: no MP rest.
	rest(19, false, false)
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
