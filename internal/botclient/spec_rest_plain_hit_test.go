package botclient_test

// No MP rest for a bot that wins with the plain hit (rule "rest", FE2c): with
// the persona's switch on, a damage dealer whose fight at the spot it holds
// passes its spot margin with no kill step, and whose kit hits with MP under
// the reserve, does not sit for MP. It still sits for HP.
//
// The rogue and the spot are those of spec_rest_levels_test.go. By its P.Atk
// of 6 it wins only with its blow; by 200 also with the plain hit.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// plainHit is restNeed with the FE2c switch alone on.
func plainHit(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := restNeed(t, 16)
	cfg.Persona.RestOnNeed, cfg.Persona.RestPlainHit = false, true
	return cfg
}

// strongRogue is rogueSelf hitting hard enough to win with no skill.
func strongRogue() botclient.UserInfo {
	u := rogueSelf()
	u.PAtk = 200
	return u
}

// Features: rest, farming.
//
// #1068's dagger whose plain hit wins: with no MP it stays up, takes its next
// toad and hits it, casting nothing.
func TestSpecRestPlainHitFightsOn(t *testing.T) {
	const toad int32 = 0x20000005
	for _, tc := range []struct {
		name string
		mp   int32
	}{
		{"under the sit level", 19},
		{"under the reserve", 5},
		{"none", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := atSpot(t, plainHit(t), strongRogue())
			s.feed(vitals(100, tc.mp))
			s.keepsPosture(8 * time.Second)
			s.feed(monster(toad, botclient.RestToadNPC, botclient.Point{X: 30}))
			s.framesFor(time.Second)
			s.feed(botclient.MyTargetSelected{ObjectID: toad})
			var hits int
			for _, p := range s.framesFor(3 * time.Second) {
				switch p := p.(type) {
				case botwire.ClientAction:
					if p.ObjectID == toad {
						hits++
					}
				case botwire.ClientRequestMagicSkillUse:
					t.Fatalf("a cast with %d MP: %#v", tc.mp, p)
				}
			}
			if hits == 0 {
				t.Fatal("no hit on the toad")
			}
		})
	}
}

// Features: rest, farming.
//
// What sits for MP as today: the switch off, a fight the plain hit does not
// win, a persona out of FE2's scope or with sit levels of its own, and a bot
// with no spot to judge.
func TestSpecRestPlainHitSitsAsToday(t *testing.T) {
	for _, tc := range []struct {
		name       string
		set        func(cfg *botclient.BrainConfig)
		self       func() botclient.UserInfo
		sit, stand int32
	}{
		{"switch off", func(c *botclient.BrainConfig) { c.Persona.RestPlainHit = false }, strongRogue, 20, rogueRowStand},
		{"the plain hit does not win", nil, rogueSelf, 20, rogueRowStand},
		// The priced level shows the spot is held and the blow is judged.
		{"rest on need, the plain hit does not win", func(c *botclient.BrainConfig) { c.Persona.RestOnNeed = true }, rogueSelf, 20, rogueStand},
		{"rest on need alone", func(c *botclient.BrainConfig) {
			c.Persona.RestPlainHit, c.Persona.RestOnNeed = false, true
		}, strongRogue, 20, 30},
		{"support", func(c *botclient.BrainConfig) { c.Persona.Role = botclient.RoleSupport }, strongRogue, 20, rogueRowStand},
		{"hunts players", func(c *botclient.BrainConfig) { c.Persona.PvP.Hunt = true }, strongRogue, 20, rogueRowStand},
		{"force attacks", func(c *botclient.BrainConfig) { c.Persona.PvP.ForceAttack = true }, strongRogue, 20, rogueRowStand},
		{"fights in arenas", func(c *botclient.BrainConfig) { c.Persona.PvP.Arenas = true }, strongRogue, 20, rogueRowStand},
		{"fights in sieges", func(c *botclient.BrainConfig) { c.Persona.PvP.Siege = true }, strongRogue, 20, rogueRowStand},
		{"own sit level", func(c *botclient.BrainConfig) { c.Persona.SitMP = 25 }, strongRogue, 25, rogueRowStand},
		{"own stand level", func(c *botclient.BrainConfig) { c.Persona.StandMP = 70 }, strongRogue, 20, 70},
		{"no spot", func(c *botclient.BrainConfig) { c.Spots = nil }, strongRogue, 20, rogueRowStand},
		{"stats not in", nil, func() botclient.UserInfo { return me(botclient.ClassRogue, 20, 0) }, 20, rogueRowStand},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := plainHit(t)
			if tc.set != nil {
				tc.set(&cfg)
			}
			atSpot(t, cfg, tc.self()).restsFor(tc.sit, tc.stand)
		})
	}
}

// Features: rest, farming.
//
// HP rests are as before. A bot that wins with the plain hit sits for HP alone:
// low MP does not hold it on the seat, at the start or when it runs out there.
func TestSpecRestPlainHitHP(t *testing.T) {
	for _, tc := range []struct {
		name   string
		atSit  int32
		seated int32
	}{
		{"MP full", 100, 100},
		{"MP low at the start", 5, 5},
		{"MP runs out on the seat", 100, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := atSpot(t, plainHit(t), strongRogue())
			s.feed(vitals(39, tc.atSit))
			s.sits()
			s.feed(vitals(89, tc.seated))
			s.keepsPosture(8 * time.Second)
			s.feed(vitals(90, tc.seated))
			s.stands()
		})
	}
}

// Features: rest, farming, player's party.
//
// The kit decides: a Cleric melees only out of a party. Leading one it keeps
// its spot and sits for MP, where the rogue beside it in the same place does
// not.
func TestSpecRestPlainHitMeleePolicy(t *testing.T) {
	for _, tc := range []struct {
		name    string
		class   int32
		skill   int32
		inParty bool
		sits    bool
	}{
		{"a cleric alone", botclient.ClassCleric, botclient.SkillWindStrike, false, false},
		{"a cleric in a party", botclient.ClassCleric, botclient.SkillWindStrike, true, true},
		{"a rogue in a party", botclient.ClassRogue, botclient.SkillMortalBlow, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			self := strongRogue()
			self.BaseClass, self.ClassID = tc.class, tc.class
			s := newSpec(t, plainHit(t))
			s.enter(self, knows(tc.skill))
			s.framesFor(10 * time.Second)
			if tc.inParty {
				s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{member(abelID, "Abel")}})
				s.framesFor(5 * time.Second)
			}
			s.feed(vitals(100, 5))
			if !tc.sits {
				s.keepsPosture(8 * time.Second)
				return
			}
			s.sits()
		})
	}
}
