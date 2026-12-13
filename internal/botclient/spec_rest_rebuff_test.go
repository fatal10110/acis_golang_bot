package botclient_test

// The rest of a buffer (rule "rest", FE2e): with the persona's switch on, a
// rest a support bot that buffs others starts for itself stands at its MP
// reserve plus one round of its rebuffs, at least RestBand points over the sit
// level and never above the row's stand level.
//
// The orc shaman of these specs keeps a 50 % reserve, sits for MP under 25 %,
// under 50 % when it knows an attack, and by its row stands at 90 %. It has
// 100 MP, so a cast's MP is its percent.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// shamanRowStand is the stand level of the orc shaman's row.
const shamanRowStand int32 = 90

// rebuffRest is specConfig for a support with the switch on, its skills priced
// by skills.
func rebuffRest(t *testing.T, skills map[int32]datapack.Skill) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Role = botclient.RoleSupport
	cfg.Persona.RestForRebuff = true
	cfg.Travel, cfg.Nav = botclient.RebuffTravel(skills), botclient.FixtureNav(t)
	return cfg
}

// chants prices the two chants of the orc shaman of these specs.
func chants(battle, shielding int) map[int32]datapack.Skill {
	return map[int32]datapack.Skill{
		botclient.SkillChantBattle:    {Target: "PARTY", MPConsume: battle},
		botclient.SkillChantShielding: {Target: "PARTY", MPConsume: shielding},
	}
}

// fresh is the effects of ids with 20 minutes left: none is due.
func fresh(ids ...int32) []botclient.Effect {
	var out []botclient.Effect
	for _, id := range ids {
		out = append(out, botclient.Effect{SkillID: id, Level: 1, Left: 20 * time.Minute})
	}
	return out
}

// buffed enters a level 20 bot of class that knows ids, with buffs up on it.
func buffed(t *testing.T, cfg botclient.BrainConfig, class int32, buffs []int32, ids ...int32) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(class, 20, 0), knows(ids...), botclient.AbnormalStatusUpdate{Effects: fresh(buffs...)})
	s.framesFor(10 * time.Second)
	return s
}

// shaman is buffed for an orc shaman that knows the two chants and, with
// attacks, an attack.
func shaman(t *testing.T, cfg botclient.BrainConfig, attacks ...int32) *spec {
	t.Helper()
	both := []int32{botclient.SkillChantBattle, botclient.SkillChantShielding}
	return buffed(t, cfg, botclient.ClassOrcShaman, both, append(attacks, both...)...)
}

// Features: rest, party buffer.
//
// #1068's buffer: fresh buffs and all, it stands at the MP of its next rebuff
// over its reserve, not at the row's 90 %; a rebuff dearer than that holds the
// seat, never past the row's level. The next rest is priced again.
func TestSpecRestRebuffLevel(t *testing.T) {
	for _, tc := range []struct {
		name              string
		battle, shielding int
		set               func(p *botclient.Persona)
		attacks           []int32
		sit, stand        int32
	}{
		{"the reserve and the round", 12, 13, nil, nil, 25, 75},
		{"a dearer round keeps resting", 17, 20, nil, nil, 25, 87},
		{"never above the row's level", 30, 30, nil, nil, 25, shamanRowStand},
		{"the persona's own reserve", 12, 13, func(p *botclient.Persona) { p.MPReserve = 40 }, nil, 25, 65},
		{"a cheap round: the sit level plus the band", 1, 1, nil, []int32{botclient.SkillLifeDrain}, 50, 60},
		{"the persona's band of 30 points", 1, 1, func(p *botclient.Persona) { p.RestBand = 30 }, []int32{botclient.SkillLifeDrain}, 50, 80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := rebuffRest(t, chants(tc.battle, tc.shielding))
			if tc.set != nil {
				tc.set(&cfg.Persona)
			}
			s := shaman(t, cfg, tc.attacks...)
			s.restsFor(tc.sit, tc.stand)
			s.restsFor(tc.sit, tc.stand)
		})
	}
}

// Features: rest, party buffer.
//
// The round is what the bot would cast: a buff that is not the party's goes
// once on each member it can reach.
func TestSpecRestRebuffMembers(t *testing.T) {
	might := map[int32]datapack.Skill{botclient.SkillMight: {Target: "ONE", MPConsume: 15}}
	for _, tc := range []struct {
		name  string
		party bool
		stand int32
	}{
		{"alone", false, 65},
		{"with a member", true, 80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, rebuffRest(t, might))
			burst := []botclient.Event{
				me(botclient.ClassCleric, 20, 0), knows(botclient.SkillMight),
				botclient.AbnormalStatusUpdate{Effects: fresh(botclient.SkillMight)},
			}
			if tc.party {
				burst = append(burst, restParty(100)...)
				burst = append(burst, botclient.PartySpelled{ObjectID: abelID, Effects: fresh(botclient.SkillMight)})
			}
			s.enter(burst...)
			s.framesFor(10 * time.Second)
			s.restsFor(30, tc.stand)
		})
	}
}

// Features: rest, party buffer.
//
// A Party buff is one cast for the whole party: with a member whose chants are
// fresh too, the round is priced once, as alone.
func TestSpecRestRebuffPartyBuff(t *testing.T) {
	s := newSpec(t, rebuffRest(t, chants(12, 13)))
	both := []int32{botclient.SkillChantBattle, botclient.SkillChantShielding}
	burst := []botclient.Event{
		me(botclient.ClassOrcShaman, 20, 0), knows(both...), botclient.AbnormalStatusUpdate{Effects: fresh(both...)},
	}
	burst = append(burst, restParty(100)...)
	s.enter(append(burst, botclient.PartySpelled{ObjectID: abelID, Effects: fresh(both...)})...)
	s.framesFor(10 * time.Second)
	s.restsFor(25, 75)
}

// Features: rest, party buffer.
//
// A song costs more for each song up: the server adds its nextDanceCost for
// each. Two songs of 10 MP with 5 more for each of the two are 40 MP, over the
// singer's 30 % reserve.
func TestSpecRestRebuffSongs(t *testing.T) {
	song := datapack.Skill{Target: "PARTY", MPConsume: 10, Dance: true, NextDanceCost: 5}
	cfg := rebuffRest(t, map[int32]datapack.Skill{botclient.SkillSongOfWarding: song, botclient.SkillSongOfWind: song})
	both := []int32{botclient.SkillSongOfWarding, botclient.SkillSongOfWind}
	s := newSpec(t, cfg)
	s.enter(me(botclient.ClassSwordSinger, 50, 0), knows(both...), botclient.AbnormalStatusUpdate{Effects: fresh(both...)})
	s.framesFor(10 * time.Second)
	s.restsFor(25, 70)
}

// Features: rest, party buffer.
//
// What keeps the row's level: the switch off, a damage dealer, a persona that
// fights players or names a sit or stand MP of its own, a round that cannot be
// priced and a bot that buffs nobody else.
func TestSpecRestRebuffKeepsRows(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(cfg *botclient.BrainConfig)
	}{
		{"switch off", func(c *botclient.BrainConfig) { c.Persona.RestForRebuff = false }},
		{"damage dealer", func(c *botclient.BrainConfig) { c.Persona.Role = botclient.RoleDamage }},
		{"hunts players", func(c *botclient.BrainConfig) { c.Persona.PvP.Hunt = true }},
		{"force attacks", func(c *botclient.BrainConfig) { c.Persona.PvP.ForceAttack = true }},
		{"fights in arenas", func(c *botclient.BrainConfig) { c.Persona.PvP.Arenas = true }},
		{"fights in sieges", func(c *botclient.BrainConfig) { c.Persona.PvP.Siege = true }},
		{"its own sit level", func(c *botclient.BrainConfig) { c.Persona.SitMP = 25 }},
		{"its own stand level", func(c *botclient.BrainConfig) { c.Persona.StandMP = int(shamanRowStand) }},
		{"a buff with no data", func(c *botclient.BrainConfig) {
			c.Travel = botclient.RebuffTravel(map[int32]datapack.Skill{botclient.SkillChantBattle: {Target: "PARTY", MPConsume: 12}})
		}},
		{"buffs itself alone", func(c *botclient.BrainConfig) {
			c.Persona.Buffs = []botclient.Buff{
				{Skill: botclient.SkillChantBattle, Self: true}, {Skill: botclient.SkillChantShielding, Self: true},
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := rebuffRest(t, chants(12, 13))
			tc.set(&cfg)
			shaman(t, cfg).restsFor(25, shamanRowStand)
		})
	}
}

// Features: rest, party buffer.
//
// The switch moves the stand level alone: a buffer in a fight still renews its
// buffs with MP at its sit MP (25 %), far under the 75 % a rest would stand at.
func TestSpecRestRebuffKeepsCombatRebuff(t *testing.T) {
	s := newSpec(t, rebuffRest(t, chants(12, 13)))
	s.enter(me(botclient.ClassOrcShaman, 20, 0), knows(botclient.SkillChantBattle))
	s.feed(append(restParty(100), botclient.AutoAttackStart{ObjectID: selfID}, vitals(100, 24))...)
	if s.says(5*time.Second, castOf(botclient.SkillChantBattle)) {
		t.Fatal("a combat rebuff under the sit MP")
	}
	s.feed(vitals(100, 25))
	s.want(10*time.Second, "combat rebuff", castOf(botclient.SkillChantBattle))
}

// Features: rest, party buffer.
//
// The heal gate is the sit MP too: a buffer with the switch on heals its
// leader from 30 % MP, under which it sits instead.
func TestSpecRestRebuffKeepsHeal(t *testing.T) {
	start := func(t *testing.T, mp int32) *spec {
		t.Helper()
		s := newSpec(t, rebuffRest(t, map[int32]datapack.Skill{botclient.SkillMight: {Target: "ONE", MPConsume: 15}}))
		s.enter(me(botclient.ClassCleric, 20, 0), knows(botclient.SkillHeal, botclient.SkillBattleHeal))
		s.feed(append(restParty(50), vitals(100, mp))...)
		return s
	}
	t.Run("at the sit MP", func(t *testing.T) {
		start(t, 30).want(10*time.Second, "heal", botwire.ClientAction{ObjectID: abelID})
	})
	t.Run("under it", func(t *testing.T) {
		start(t, 29).sits()
	})
}
