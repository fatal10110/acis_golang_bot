package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the hunter's spoil and corpse casts.

// Features: spoil.
//
// A dwarf spoils its target, and sweeps the corpse of a monster the spoil
// took; a corpse that was not spoiled is not swept.
func TestSpecHunterSpoilSweeps(t *testing.T) {
	for _, tt := range []struct {
		name    string
		spoiled bool
	}{
		{name: "spoiled", spoiled: true},
		{name: "spoil resisted"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := fighting(t, hunterConfig(t), me(botclient.DwarvenFighterID, hunterLevel, 0),
				knows(botclient.SkillSpoil, botclient.SkillSweeper))
			s.castWithin(5*time.Second, botclient.SkillSpoil)
			s.feed(answered(botclient.SkillSpoil, firstWolf))
			if tt.spoiled {
				s.feed(botclient.SystemMessage{ID: msgSpoilSuccess})
			}
			s.feed(botclient.Die{ObjectID: firstWolf, Sweepable: tt.spoiled})
			if !tt.spoiled {
				if got := casts(s.framesFor(20*time.Second), botclient.SkillSweeper); got != 0 {
					t.Fatalf("%d sweeps of a corpse not spoiled", got)
				}
				return
			}
			rule, p := s.next(10 * time.Second)
			if rule != "sweep" || p != botwire.ClientPacket(castOf(botclient.SkillSweeper)) {
				t.Fatalf("frame = rule %q %#v, want the sweep", rule, p)
			}
		})
	}
}

// drainHunter is a dark avenger at half its HP beside a corpse the server
// keeps for two minutes, knowing Life Scavenge.
func drainHunter(t *testing.T, hp int32) *spec {
	t.Helper()
	const darkAvenger, lifeScavenge int32 = 6, 46
	cfg := hunterConfig(t)
	botclient.SetCorpseTime(cfg.Travel, wolfNPC, 2*time.Minute)
	botclient.SetSkill(cfg.Travel, lifeScavenge, datapack.Skill{Type: "DRAIN", Target: "CORPSE_MOB", CastRange: 600, MPConsume: 10})
	s := fighting(t, cfg, me(darkAvenger, 40, 0), knows(lifeScavenge))
	s.feed(vitals(hp, 100), botclient.Die{ObjectID: firstWolf})
	return s
}

// Features: corpse casts.
//
// A hurt hunter whose kit drains corpses drains the one of its kill; a
// healthy one leaves it.
func TestSpecHunterCorpseDrains(t *testing.T) {
	const lifeScavenge int32 = 46
	for _, tt := range []struct {
		name   string
		hp     int32
		drains bool
	}{
		{name: "hurt", hp: 50, drains: true},
		{name: "healthy", hp: 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := drainHunter(t, tt.hp)
			if !tt.drains {
				if got := casts(s.framesFor(20*time.Second), lifeScavenge); got != 0 {
					t.Fatalf("%d drains at full HP", got)
				}
				return
			}
			deadline := s.now.Add(10 * time.Second)
			rule, p := s.next(10 * time.Second)
			for rule != "corpse" {
				rule, p = s.next(deadline.Sub(s.now))
			}
			if p != botwire.ClientPacket(castOf(lifeScavenge)) {
				t.Fatalf("frame = rule %q %#v, want the drain", rule, p)
			}
		})
	}
}
