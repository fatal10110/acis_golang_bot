package botclient_test

// The MP levels of a rest (rule "rest", FE2b): with the persona's switch on, a
// rest a damage dealer starts for itself at the spot it holds stands at the MP
// its next kills take (MP reserve plus the cost of RestCover kills), at least
// RestBand points over the sit level and never above the row's stand level.
//
// The rogue of these specs sits under 20 % MP, keeps a 10 % reserve and by its
// row stands at 80 %. Its Mortal Blow costs 16 MP, and one kill at its spot
// takes 1.75 casts: 28 of 100 MP, so two kills over the reserve are 66 %.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The levels of the rogue of these specs.
const (
	rogueRowStand int32 = 80
	rogueStand    int32 = 66
)

// restNeed is specConfig for a damage dealer with the switch on, holding the
// toad spot by it, its blow costing mpCost.
func restNeed(t *testing.T, mpCost int32) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Role = botclient.RoleDamage
	cfg.Persona.RestOnNeed = true
	cfg.Spots = botclient.NewSpotRegistry(botclient.RestSpot(), 1)
	cfg.Travel, cfg.Nav = botclient.RestSpotTravel(mpCost), botclient.FixtureNav(t)
	return cfg
}

// rogueSelf is a level 20 rogue with the stats the kill model prices it by.
func rogueSelf() botclient.UserInfo {
	u := me(botclient.ClassRogue, 20, 0)
	u.PAtk, u.PDef, u.Evasion, u.Accuracy, u.PAtkSpd = 6, 100, 50, 50, 416
	return u
}

// atSpot enters the rogue and lets it take its spot.
func atSpot(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(self, knows(botclient.SkillMortalBlow))
	s.framesFor(10 * time.Second)
	return s
}

// standsAtMP has the seated bot keep its seat one point short of mp and stand
// at mp.
func (s *spec) standsAtMP(mp int32) {
	s.t.Helper()
	s.feed(vitals(100, mp-1))
	s.keepsPosture(8 * time.Second)
	s.feed(vitals(100, mp))
	s.stands()
}

// restsFor takes one rest from the sit under sit percent MP to the stand at
// stand percent.
func (s *spec) restsFor(sit, stand int32) {
	s.t.Helper()
	// A decision standing ends the rest before.
	s.keepsPosture(2 * time.Second)
	s.feed(vitals(100, sit))
	s.keepsPosture(8 * time.Second)
	s.feed(vitals(100, sit-1))
	s.sits()
	s.standsAtMP(stand)
}

// Features: rest, farming.
//
// #1068's dagger: it stands at the MP of its next kills, not at 80 %; the
// reserve plus the cost, raised to the sit level plus the band and never above
// the row's level. The next rest is priced again.
func TestSpecRestLevelsNeed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mpCost int32
		set    func(p *botclient.Persona)
		stand  int32
	}{
		{"the reserve and two kills", 16, nil, rogueStand},
		{"a cheap blow: the sit level plus the band", 1, nil, 30},
		{"a dear blow: the row's level", 60, nil, rogueRowStand},
		{"the persona's cover of one kill", 16, func(p *botclient.Persona) { p.RestCover = 1 }, 38},
		{"the persona's band of 50 points", 16, func(p *botclient.Persona) { p.RestBand = 50 }, 70},
		{"the persona's own reserve", 16, func(p *botclient.Persona) { p.MPReserve = 15 }, 71},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := restNeed(t, tc.mpCost)
			if tc.set != nil {
				tc.set(&cfg.Persona)
			}
			s := atSpot(t, cfg, rogueSelf())
			s.restsFor(20, tc.stand)
			s.restsFor(20, tc.stand)
		})
	}
}

// Features: rest, farming.
//
// What keeps the row's levels: the switch off, a support, a persona that
// fights players, a bot with no spot to price and one whose stats are not in.
func TestSpecRestLevelsKeepsRows(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(cfg *botclient.BrainConfig)
		self func() botclient.UserInfo
	}{
		{"switch off", func(c *botclient.BrainConfig) { c.Persona.RestOnNeed = false }, nil},
		{"support", func(c *botclient.BrainConfig) { c.Persona.Role = botclient.RoleSupport }, nil},
		{"hunts players", func(c *botclient.BrainConfig) { c.Persona.PvP.Hunt = true }, nil},
		{"force attacks", func(c *botclient.BrainConfig) { c.Persona.PvP.ForceAttack = true }, nil},
		{"fights in arenas", func(c *botclient.BrainConfig) { c.Persona.PvP.Arenas = true }, nil},
		{"fights in sieges", func(c *botclient.BrainConfig) { c.Persona.PvP.Siege = true }, nil},
		{"no spot", func(c *botclient.BrainConfig) { c.Spots = nil }, nil},
		{"stats not in", nil, func() botclient.UserInfo { return me(botclient.ClassRogue, 20, 0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := restNeed(t, 16)
			if tc.set != nil {
				tc.set(&cfg)
			}
			self := rogueSelf
			if tc.self != nil {
				self = tc.self
			}
			atSpot(t, cfg, self()).restsFor(20, rogueRowStand)
		})
	}
}

// Features: rest, farming.
//
// A persona's own SitMP or StandMP wins: the row's stand level or its own,
// not the priced one.
func TestSpecRestLevelsPersonaWins(t *testing.T) {
	for _, tc := range []struct {
		name       string
		set        func(p *botclient.Persona)
		sit, stand int32
	}{
		{"own stand level", func(p *botclient.Persona) { p.StandMP = 70 }, 20, 70},
		{"own sit level", func(p *botclient.Persona) { p.SitMP = 25 }, 25, rogueRowStand},
		{"both", func(p *botclient.Persona) { p.SitMP, p.StandMP = 25, 70 }, 25, 70},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := restNeed(t, 16)
			tc.set(&cfg.Persona)
			atSpot(t, cfg, rogueSelf()).restsFor(tc.sit, tc.stand)
		})
	}
}

// Features: rest, farming.
//
// The level is priced when the rest starts and holds to its end, also for MP
// that fell under its sit level while the bot sat for HP.
func TestSpecRestLevelsAtTheStart(t *testing.T) {
	t.Run("stats that change on the seat move nothing", func(t *testing.T) {
		s := atSpot(t, restNeed(t, 16), rogueSelf())
		s.feed(vitals(100, 19))
		s.sits()
		// A far stronger blow: its kill takes less MP.
		u := rogueSelf()
		u.PAtk, u.MP = 30, 50
		s.feed(u)
		s.keepsPosture(8 * time.Second)
		s.standsAtMP(rogueStand)
	})
	t.Run("MP joins a rest for HP", func(t *testing.T) {
		s := atSpot(t, restNeed(t, 16), rogueSelf())
		s.feed(vitals(30, 60))
		s.sits()
		s.feed(vitals(35, 15))
		s.keepsPosture(8 * time.Second)
		s.standsAtMP(rogueStand)
	})
}

// Features: rest, farming, bot party.
//
// A member of a bot party has no spot to price, also one that held a spot when
// it joined: it keeps the row's level.
func TestSpecRestLevelsMemberKeepsRow(t *testing.T) {
	s := atSpot(t, restNeed(t, 16), rogueSelf())
	s.slot(botclient.CommandJoin, "Abel Beth")
	abel, beth := member(abelID, "Abel"), member(bethID, "Beth")
	s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{abel, beth}})
	s.framesFor(5 * time.Second)
	s.restsFor(20, rogueRowStand)
}
