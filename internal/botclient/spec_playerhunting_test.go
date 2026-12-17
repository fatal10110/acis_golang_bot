package botclient_test

// The specs of hunting players and of challenging them to duels
// (docs/pvp/targets.md "Hunting", docs/pvp/finding.md "Sources"): the rule
// "hunt" attacks the flagged and karma players of the bot's class tier it
// stands a chance against, the rule "challenge" asks a clean one for a duel at
// the bot's spot. The duel answers and the duel itself are the duels' specs.

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The players of the hunting specs.
const (
	huntSpecFoe   int32 = 0x10000030
	huntSpecOther int32 = 0x10000031
	huntSpecName        = "Foe"
)

// huntSpecConfig is the configuration of a bot that hunts: the game data the
// engage estimate reads (botclient.FixtureHunt), with the PvP modes pvp.
func huntSpecConfig(t *testing.T, pvp botclient.PvPPolicy) botclient.BrainConfig {
	t.Helper()
	_, travel := botclient.FixtureHunt(t)
	cfg := specConfig()
	cfg.Persona.PvP, cfg.Travel = pvp, travel
	return cfg
}

// huntSpecHunter is a hunter of the policy of Hunt and FightFlagged.
func huntSpecHunter(t *testing.T) botclient.BrainConfig {
	t.Helper()
	return huntSpecConfig(t, botclient.PvPPolicy{Hunt: true, FightFlagged: true})
}

// huntSpecSelf is the bot as a level 20 fighter that reports its stats, which
// the engage estimate needs.
func huntSpecSelf() botclient.UserInfo {
	self := me(0, 20, 0)
	self.PAtk, self.PDef, self.MAtk, self.MDef, self.PAtkSpd, self.CastSpd = 300, 300, 100, 300, 300, 333
	self.Accuracy, self.Evasion, self.Critical, self.MaxCP, self.CP = 40, 40, 40, 100, 100
	return self
}

// huntSpecPlayer is a player 300 north of the bot.
func huntSpecPlayer(id int32, name string, class, flag, karma int32) botclient.CharInfo {
	return botclient.CharInfo{
		ObjectID: id, Name: name, ClassID: class, Pos: botclient.Point{Y: 300}, RunSpeed: 124, Running: true,
		CollisionRadius: 9, PvPFlag: flag, Karma: karma,
	}
}

// huntSpecHunts reports whether the bot of cfg hunts the player id within 20
// seconds of its entry: a frame of rule hunt acts on it.
func huntSpecHunts(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, evs ...botclient.Event) bool {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(self)
	s.feed(evs...)
	return arenaSpecActsOn(s.played(20*time.Second), "hunt", huntSpecFoe)
}

// Features: playerhunting, pvp.
//
// With hunting on the bot attacks the flagged and karma players of its class
// tier, by the rule "hunt", and leaves alone the clean ones, those of another
// tier and its clan's.
func TestSpecHuntAttacksFlaggedAndKarmaPlayersOfItsTier(t *testing.T) {
	for _, tt := range []struct {
		name string
		foe  botclient.CharInfo
		hunt bool
	}{
		{name: "flagged", foe: huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 1, 0), hunt: true},
		{name: "karma", foe: huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 0, 100), hunt: true},
		{name: "clean", foe: huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 0, 0)},
		{name: "flagged of another tier", foe: huntSpecPlayer(huntSpecFoe, huntSpecName, 1, 1, 0)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := huntSpecHunts(t, huntSpecHunter(t), huntSpecSelf(), tt.foe); got != tt.hunt {
				t.Fatalf("hunted = %v, want %v", got, tt.hunt)
			}
		})
	}
}

// Features: playerhunting, pvp.
//
// A bot hunts only with the mode on and a policy that fights flagged players:
// no Hunt, or Hunt without FightFlagged and FightWar, and it does not.
func TestSpecHuntNeedsItsModes(t *testing.T) {
	foe := huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 1, 0)
	for _, tt := range []struct {
		name string
		pvp  botclient.PvPPolicy
		hunt bool
	}{
		{name: "Hunt and FightFlagged", pvp: botclient.PvPPolicy{Hunt: true, FightFlagged: true}, hunt: true},
		{name: "FightFlagged only", pvp: botclient.PvPPolicy{FightFlagged: true}},
		{name: "Hunt only", pvp: botclient.PvPPolicy{Hunt: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := huntSpecHunts(t, huntSpecConfig(t, tt.pvp), huntSpecSelf(), foe); got != tt.hunt {
				t.Fatalf("hunted = %v, want %v", got, tt.hunt)
			}
		})
	}
}

// Features: playerhunting, pvp.
//
// The hunter holds back where it cannot or should not hunt: with karma of its
// own, in a town, with the player in one, with the player its ally, and
// without the stats the engage estimate needs.
func TestSpecHuntHoldsBack(t *testing.T) {
	town := func(x0, x1, y0, y1 int) func(*botclient.BrainConfig) {
		return func(c *botclient.BrainConfig) {
			botclient.SetTownZones(c.Travel, []datapack.Zone{arenaSpecBox(x0, x1, y0, y1)})
		}
	}
	for _, tt := range []struct {
		name string
		edit func(*botclient.BrainConfig)
		self func(*botclient.UserInfo)
		foe  func(*botclient.CharInfo)
	}{
		{name: "the bot has karma", self: func(u *botclient.UserInfo) { u.Karma = 100 }},
		{name: "the bot stands in a town", edit: town(-500, 500, -500, 500)},
		{name: "the player stands in a town", edit: town(-500, 500, 200, 500)},
		{name: "the player is an ally", self: func(u *botclient.UserInfo) { u.AllyID = 3 }, foe: func(c *botclient.CharInfo) { c.AllyID = 3 }},
		{name: "the bot reports no stats", self: func(u *botclient.UserInfo) { u.PAtkSpd, u.MaxHP = 0, 0 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, self, foe := huntSpecHunter(t), huntSpecSelf(), huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 1, 0)
			if tt.edit != nil {
				tt.edit(&cfg)
			}
			if tt.self != nil {
				tt.self(&self)
			}
			if tt.foe != nil {
				tt.foe(&foe)
			}
			if huntSpecHunts(t, cfg, self, foe) {
				t.Fatal("hunted")
			}
		})
	}
	// The control: with none of those, the same bot hunts.
	if !huntSpecHunts(t, huntSpecHunter(t), huntSpecSelf(), huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 1, 0)) {
		t.Fatal("the control did not hunt")
	}
}

// Features: playerhunting, pvp.
//
// A bot in the combat stance, or under its stand levels, hunts nobody.
func TestSpecHuntWaitsForTheFightAndTheStandLevels(t *testing.T) {
	for _, tt := range []struct {
		name string
		then botclient.Event
	}{
		{name: "in combat stance", then: botclient.AutoAttackStart{ObjectID: selfID}},
		{name: "MP under its stand level", then: vitals(100, 10)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, huntSpecHunter(t))
			s.enter(huntSpecSelf(), huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 1, 0))
			s.feed(tt.then)
			if arenaSpecActsOn(s.played(20*time.Second), "hunt", huntSpecFoe) {
				t.Fatal("hunted")
			}
		})
	}
}

// Features: playerhunting, pvp.
//
// Of two players to hunt the bot picks the nearer, whatever their object ids.
func TestSpecHuntPicksTheNearestPlayer(t *testing.T) {
	s := newSpec(t, huntSpecHunter(t))
	near, far := huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 1, 0), huntSpecPlayer(huntSpecOther, "Other", 0, 1, 0)
	near.Pos, far.Pos = botclient.Point{Y: 200}, botclient.Point{Y: 500}
	near.ObjectID, far.ObjectID = huntSpecOther, huntSpecFoe
	s.enter(huntSpecSelf(), far, near)
	rule, p := arenaSpecNext(s, 20*time.Second)
	if a, ok := p.(botwire.ClientAction); rule != "hunt" || !ok || a.ObjectID != huntSpecOther {
		t.Fatalf("frame of rule %q %#v, want the nearer player's selection", rule, p)
	}
}

// Features: playerhunting, pvp.
//
// The player who killed the bot is left alone for half an hour: not hunted
// after the bot's return, hunted again past the half hour.
func TestSpecHuntAvoidsItsKillerForHalfAnHour(t *testing.T) {
	s := newSpec(t, huntSpecHunter(t))
	s.enter(huntSpecSelf())
	s.settle()
	s.feed(huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 1, 0))
	s.feed(hitsFrom(huntSpecFoe, 0, 50, 10)...)
	arenaSpecDies(s)
	died := s.now
	s.feed(vitals(100, 100), botclient.AutoAttackStop{ObjectID: selfID})
	// The village at x 2500: the killer stands there too.
	killer := huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 1, 0)
	killer.Pos = botclient.Point{X: 2500, Y: 300}
	s.feed(killer)
	for _, f := range s.played(25 * time.Minute) {
		if f.Rule == "hunt" && f.At.After(died) {
			t.Fatalf("hunted its killer %v after the death", f.At.Sub(specStart))
		}
	}
	s.feed(killer)
	if !arenaSpecActsOn(s.played(10*time.Minute), "hunt", huntSpecFoe) {
		t.Fatal("not hunted again after half an hour")
	}
}

// Features: playerhunting, pvp.
//
// With War mode on, hunting takes a mutual-war enemy as it takes a flagged
// player, a clean one: a player of a clan at war with the bot's. Without War
// mode it leaves him alone.
func TestSpecHuntTakesAWarEnemy(t *testing.T) {
	war := botclient.RelationChanged{ObjectID: huntSpecFoe, Relation: botwire.RelationMutualWar | botwire.RelationOneSidedWar}
	for _, tt := range []struct {
		name string
		pvp  botclient.PvPPolicy
		hunt bool
	}{
		{name: "War mode on", pvp: botclient.PvPPolicy{Hunt: true, FightWar: true}, hunt: true},
		{name: "War mode off", pvp: botclient.PvPPolicy{Hunt: true, FightFlagged: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			self := huntSpecSelf()
			self.ClanID = 7
			foe := huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 0, 0)
			foe.ClanID = 9
			if got := huntSpecHunts(t, huntSpecConfig(t, tt.pvp), self, foe, war); got != tt.hunt {
				t.Fatalf("hunted = %v, want %v", got, tt.hunt)
			}
		})
	}
}

// Features: playerhunting, pvp.
//
// In PK mode the bot attacks a clean player of its tier, one new victim an
// hour: a second clean player is left alone for the hour from the first's
// start.
func TestSpecHuntPKModeTakesOneVictimAnHour(t *testing.T) {
	s := newSpec(t, huntSpecConfig(t, botclient.PvPPolicy{ForceAttack: true}))
	s.enter(huntSpecSelf())
	s.feed(huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 0, 0))
	if !arenaSpecActsOn(s.played(20*time.Second), "hunt", huntSpecFoe) {
		t.Fatal("the first clean player was not attacked")
	}
	first := s.now
	s.feed(botclient.DeleteObject{ObjectID: huntSpecFoe}, huntSpecPlayer(huntSpecOther, "Other", 0, 0, 0))
	if arenaSpecActsOn(s.played(first.Add(55*time.Minute).Sub(s.now)), "hunt", huntSpecOther) {
		t.Fatal("a second victim inside the hour")
	}
	s.feed(huntSpecPlayer(huntSpecOther, "Other", 0, 0, 0))
	if !arenaSpecActsOn(s.played(10*time.Minute), "hunt", huntSpecOther) {
		t.Fatal("no second victim after the hour")
	}
}

// huntSpecChallengeConfig is a bot that challenges: Duels mode on, a spot at x 700
// and the game data of the engage estimate.
func huntSpecChallengeConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := huntSpecConfig(t, botclient.PvPPolicy{Duels: true})
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("near", 700, 18, 22)}, 1)
	return cfg
}

// huntSpecChallengeAtSpot is the bot self of cfg farming its spot at x 700 with the
// players evs in sight there.
func huntSpecChallengeAtSpot(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, evs ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(self)
	s.walksToSpot(700)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 700}})
	s.played(time.Minute)
	s.feed(evs...)
	return s
}

// huntSpecChallengeAt is a player at the spot's side.
func huntSpecChallengeAt(id int32, name string, class int32) botclient.CharInfo {
	return botclient.CharInfo{
		ObjectID: id, Name: name, ClassID: class, Pos: botclient.Point{X: 700, Y: 300}, RunSpeed: 124, Running: true, CollisionRadius: 9,
	}
}

// huntSpecChallenges are the names the frames sent challenge to a duel: the rule
// "challenge"'s RequestDuelStart, which the suite has no decoder for, read as
// bytes.
func huntSpecChallenges(sent []botclient.Sent, names ...string) []string {
	var got []string
	for _, f := range sent {
		for _, name := range names {
			if f.Rule == "challenge" && bytes.Equal(f.Frame, botwire.EncodeRequestDuelStart(name, false)) {
				got = append(got, name)
			}
		}
	}
	return got
}

// huntSpecChallengeWaits plays s on a second at a time until the bot challenges name,
// and fails the spec when it does not within the bound. The challenge's answer
// is due before the next frame, as the server's is.
func huntSpecChallengeWaits(s *spec, name string, within time.Duration) {
	s.t.Helper()
	for range int(within / time.Second) {
		if len(huntSpecChallenges(s.played(time.Second), name)) > 0 {
			return
		}
	}
	s.t.Fatalf("no challenge of %q within %v", name, within)
}

// Features: playerhunting, duels.
//
// A bot farming its spot challenges a clean player of its class tier in sight
// to a duel, by the rule "challenge": one RequestDuelStart naming it, and no
// second while that challenge waits.
func TestSpecChallengeAsksAPlayerAtItsSpot(t *testing.T) {
	s := huntSpecChallengeAtSpot(t, huntSpecChallengeConfig(t), huntSpecSelf(), huntSpecChallengeAt(huntSpecFoe, huntSpecName, 0))
	if got := huntSpecChallenges(s.played(30*time.Second), huntSpecName); len(got) != 1 {
		t.Fatalf("challenges %v within 30 seconds, want one of %q", got, huntSpecName)
	}
	if got := huntSpecChallenges(s.played(5*time.Minute), huntSpecName); len(got) != 0 {
		t.Fatalf("challenges %v while the first waits", got)
	}
}

// Features: playerhunting, duels.
//
// The bot challenges no player that the duel cannot be had with, and none when
// it cannot duel itself: a flagged player, one with karma, one of another
// tier, one out of the duel range or in a town, a bot, and the bot's own
// states of too little HP, karma and no stats to estimate by.
func TestSpecChallengeHoldsBack(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*botclient.BrainConfig)
		self func(*botclient.UserInfo)
		foe  func(*botclient.CharInfo)
		then botclient.Event
	}{
		{name: "the player is flagged", foe: func(c *botclient.CharInfo) { c.PvPFlag = 1 }},
		{name: "the player has karma", foe: func(c *botclient.CharInfo) { c.Karma = 100 }},
		{name: "the player is of another tier", foe: func(c *botclient.CharInfo) { c.ClassID = 1 }},
		{name: "the player is beyond the duel range", foe: func(c *botclient.CharInfo) { c.Pos = botclient.Point{X: 700, Y: 2600} }},
		{name: "the player is in a town", edit: func(c *botclient.BrainConfig) {
			botclient.SetTownZones(c.Travel, []datapack.Zone{arenaSpecBox(500, 900, 200, 400)})
		}},
		{name: "the player is a bot", foe: func(c *botclient.CharInfo) { c.Name = huntSpecName + botnames.DefaultMarker.Text }},
		{name: "the bot has karma", self: func(u *botclient.UserInfo) { u.Karma = 100 }},
		{name: "the bot has no stats", self: func(u *botclient.UserInfo) { u.PAtkSpd, u.MaxHP = 0, 0 }},
		{name: "the bot's HP is under half", then: vitals(40, 100)},
		{name: "the bot's mode is off", edit: func(c *botclient.BrainConfig) { c.Persona.PvP.Duels = false }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, self, foe := huntSpecChallengeConfig(t), huntSpecSelf(), huntSpecChallengeAt(huntSpecFoe, huntSpecName, 0)
			if tt.edit != nil {
				tt.edit(&cfg)
			}
			if tt.self != nil {
				tt.self(&self)
			}
			if tt.foe != nil {
				tt.foe(&foe)
			}
			s := huntSpecChallengeAtSpot(t, cfg, self, foe)
			if tt.then != nil {
				s.feed(tt.then)
			}
			if got := huntSpecChallenges(s.played(2*time.Minute), huntSpecName, foe.Name); len(got) != 0 {
				t.Fatalf("challenges %v", got)
			}
		})
	}
}

// Features: playerhunting, duels.
//
// A bot that is not at its spot, or on the road to it, challenges nobody on its
// own.
func TestSpecChallengeNeedsASpot(t *testing.T) {
	cfg := huntSpecChallengeConfig(t)
	cfg.Spots = nil
	s := newSpec(t, cfg)
	s.enter(huntSpecSelf())
	s.feed(huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 0, 0))
	if got := huntSpecChallenges(s.played(5*time.Minute), huntSpecName); len(got) != 0 {
		t.Fatalf("challenges %v with no spot", got)
	}
}

// Features: playerhunting, duels.
//
// The bot's challenges are paced: after a decline the next player is asked no
// sooner than three minutes after the first, and the player who declined not
// for two hours.
func TestSpecChallengePacing(t *testing.T) {
	s := huntSpecChallengeAtSpot(t, huntSpecChallengeConfig(t), huntSpecSelf(), huntSpecChallengeAt(huntSpecFoe, huntSpecName, 0))
	huntSpecChallengeWaits(s, huntSpecName, 30*time.Second)
	first := s.now
	s.feed(botclient.SystemMessage{ID: botclient.MsgS1DeclinedYourDuel, Text: [2]string{huntSpecName}}, huntSpecChallengeAt(huntSpecOther, "Other", 0))
	if got := huntSpecChallenges(s.played(first.Add(3*time.Minute-time.Second).Sub(s.now)), huntSpecName, "Other"); len(got) != 0 {
		t.Fatalf("challenges %v inside three minutes of the last", got)
	}
	huntSpecChallengeWaits(s, "Other", 30*time.Second)
	s.feed(botclient.SystemMessage{ID: botclient.MsgS1DeclinedYourDuel, Text: [2]string{"Other"}})
	if got := huntSpecChallenges(s.played(first.Add(119*time.Minute).Sub(s.now)), huntSpecName); len(got) != 0 {
		t.Fatalf("challenges %v of the player who declined, inside two hours", got)
	}
	huntSpecChallengeWaits(s, huntSpecName, 10*time.Minute)
}

// Features: playerhunting, duels.
//
// A player's whispered "duel" is answered with a challenge at the bot's
// reaction, wherever the bot is: no spot is needed. One heard in the combat
// stance is dropped, though the stance ends.
func TestSpecChallengeAnswersAWhisperedDuel(t *testing.T) {
	cfg := huntSpecChallengeConfig(t)
	cfg.Spots = nil
	for _, tt := range []struct {
		name   string
		before []botclient.Event
		after  []botclient.Event
		want   bool
	}{
		{name: "heard out of combat", want: true},
		{
			name: "heard in the combat stance", before: []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}},
			after: []botclient.Event{botclient.AutoAttackStop{ObjectID: selfID}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, cfg)
			s.enter(huntSpecSelf())
			s.feed(huntSpecPlayer(huntSpecFoe, huntSpecName, 0, 0, 0))
			s.feed(tt.before...)
			s.feed(botclient.CreatureSay{ObjectID: huntSpecFoe, Type: botwire.ChatTell, Name: huntSpecName, Text: "duel"})
			s.feed(tt.after...)
			got := huntSpecChallenges(s.played(time.Minute), huntSpecName)
			if (len(got) == 1) != tt.want || len(got) > 1 {
				t.Fatalf("challenges %v, want one: %v", got, tt.want)
			}
		})
	}
}
