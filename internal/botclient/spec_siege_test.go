package botclient_test

// The specs of the siege (docs/pvp/siege.md, D41): a bot walks out of a
// running battlefield it takes no part in, and a bot of a registered clan with
// Siege mode finds its castle from the siege lists, walks into its battlefield
// and fights the other side there. The list requests through the bypass gate
// are the kernel's spec (TestSpecSiegeListsKeepTheBypassGate).

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The ground of the siege specs, on the open navigation east of the origin:
// castle 5's battlefield from x 3000 to 7000 across y -1000 to 1000, a clan
// hall's from x 9000 to 11000. The bot's clan is siegeSpecClan.
const (
	siegeSpecCastle int32 = 5
	siegeSpecClan   int32 = 7
	siegeSpecFoe    int32 = 0x10000020
	siegeSpecOther  int32 = 0x10000021
)

// siegeSpecField is the battlefield of residence from x0 to x1.
func siegeSpecField(x0, x1 int, residence int) datapack.Zone {
	z := arenaSpecBox(x0, x1, -1000, 1000)
	z.ResidenceID = residence
	return z
}

// siegeSpecConfig is a bot over the specs' ground, with Siege mode as siege
// says.
func siegeSpecConfig(t *testing.T, siege bool) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.PvP = botclient.PvPPolicy{Siege: siege}
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Travel = botclient.FixtureTravelMap()
	botclient.SiegeSpecZones(cfg.Travel, siegeSpecField(7400, 9000, 34), siegeSpecField(3000, 7000, int(siegeSpecCastle)))
	return cfg
}

// siegeSpecSelf is the bot of the clan siegeSpecClan standing at x, with the
// siege state relation of its own.
func siegeSpecSelf(x, relation int32) botclient.UserInfo {
	self := me(0, 40, 0)
	self.Pos = botclient.Point{X: x}
	self.ClanID = siegeSpecClan
	self.Relation = relation
	return self
}

// siegeSpecEnters enters s as the bot standing at x and gives it the siege
// state relation as the server does after the entry, with its own info: the
// state comes with a UserInfo that changes it.
func siegeSpecEnters(s *spec, x, relation int32) {
	s.t.Helper()
	s.enter(siegeSpecSelf(x, 0))
	if relation != 0 {
		s.feed(siegeSpecSelf(x, relation))
	}
}

var (
	siegeSpecEntered = botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}
	siegeSpecLeft    = botclient.SystemMessage{ID: botclient.MsgLeftCombatZone}
)

// siegeSpecMoves are the moves of rule among the frames sent.
func siegeSpecMoves(sent []botclient.Sent, rule string) []botwire.ClientMoveBackwardToLocation {
	var moves []botwire.ClientMoveBackwardToLocation
	for _, f := range sent {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil && f.Rule == rule {
			if m, ok := p.(botwire.ClientMoveBackwardToLocation); ok {
				moves = append(moves, m)
			}
		}
	}
	return moves
}

// Features: siege.
//
// A bot that takes no part in a siege walks out of a battlefield it heard run:
// the notice 283 inside it starts the rule "siege leave"'s walk to the nearest
// edge's outside. A notice it hears outside every battlefield, and a bot that
// heard none, stay where they are.
func TestSpecSiegeLeaveWalksOutOfARunningBattlefield(t *testing.T) {
	for _, tt := range []struct {
		name   string
		x      int32
		notice bool
		to     func(int32) bool
	}{
		{name: "283 inside a castle's battlefield", x: 3300, notice: true, to: func(x int32) bool { return x < 3000 }},
		{name: "283 inside a clan hall's battlefield", x: 7700, notice: true, to: func(x int32) bool { return x < 7400 }},
		{name: "no notice", x: 3300},
		{name: "283 outside every battlefield", x: 1500, notice: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, siegeSpecConfig(t, false))
			siegeSpecEnters(s, tt.x, 0)
			if tt.notice {
				s.feed(siegeSpecEntered)
			}
			moves := siegeSpecMoves(s.played(30*time.Second), "siege leave")
			if tt.to == nil {
				if len(moves) != 0 {
					t.Fatalf("%d moves of rule siege leave, want none", len(moves))
				}
				return
			}
			if len(moves) == 0 || !tt.to(moves[0].To.X) {
				t.Fatalf("moves %#v, want a walk out of the battlefield", moves)
			}
		})
	}
}

// siegeSpecAsk plays s on to its next list request, which rule "siege" writes,
// and returns the castle it asks and whether it asks the defenders'.
func siegeSpecAsk(s *spec, within time.Duration) (castle int32, defender bool) {
	s.t.Helper()
	rule, p := arenaSpecNext(s, within)
	switch r := p.(type) {
	case botwire.ClientRequestSiegeAttackerList:
		castle = r.CastleID
	case botwire.ClientRequestSiegeDefenderList:
		castle, defender = r.CastleID, true
	default:
		s.t.Fatalf("frame of rule %q %#v, want a siege list request", rule, p)
	}
	if rule != "siege" {
		s.t.Fatalf("list request of rule %q, want siege", rule)
	}
	return castle, defender
}

// siegeSpecAnswer is the answer to the list request of castle of a side that
// lists clans.
func siegeSpecAnswer(castle int32, defender bool, clans ...botwire.SiegeClan) botclient.Event {
	if defender {
		return botclient.SiegeDefenderList{CastleID: castle, Clans: clans}
	}
	return botclient.SiegeAttackerList{CastleID: castle, Clans: clans}
}

// siegeSpecOwnClan is the row of the bot's clan in a list, on side.
func siegeSpecOwnClan(side int32) botwire.SiegeClan {
	return botwire.SiegeClan{ClanID: siegeSpecClan, Side: side}
}

// siegeSpecInTheLists is a bot of Siege mode and the siege state relation that
// asks the lists, which the lists answer as list says for each castle.
func siegeSpecAnswering(s *spec, defender bool, list func(castle int32) []botwire.SiegeClan, upTo int32) {
	s.t.Helper()
	for {
		castle, d := siegeSpecAsk(s, 30*time.Second)
		if d != defender {
			s.t.Fatalf("asked the defenders' list %v, want %v", d, defender)
		}
		s.feed(siegeSpecAnswer(castle, defender, list(castle)...))
		if castle >= upTo {
			return
		}
	}
}

// siegeSpecWalksIn answers the rule "siege"'s walk into the battlefield as the
// server does, until a move ends inside castle 5's by more than its edge
// guard, and stops the bot there.
func siegeSpecWalksIn(s *spec) {
	s.t.Helper()
	for range 20 {
		rule, p := arenaSpecNext(s, 2*time.Minute)
		move, ok := p.(botwire.ClientMoveBackwardToLocation)
		if !ok || rule != "siege" {
			s.t.Fatalf("frame of rule %q %#v, want the walk in", rule, p)
		}
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(move.Origin), Dest: botclient.Point(move.To)})
		if move.To.X >= 3300 && move.To.X <= 6700 {
			s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point(move.To)})
			return
		}
	}
	s.t.Fatal("the walk into the battlefield did not arrive")
}

// siegeSpecTakingPart is an attacker of clan siegeSpecClan, in the lists of
// castle 5, standing deep inside its battlefield after the notice 283.
func siegeSpecTakingPart(t *testing.T, extra ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, siegeSpecConfig(t, true))
	siegeSpecEnters(s, 700, botwire.UserRelationSiegeAttacker)
	siegeSpecAnswering(s, false, func(c int32) []botwire.SiegeClan {
		if c == siegeSpecCastle {
			return []botwire.SiegeClan{siegeSpecOwnClan(0)}
		}
		return nil
	}, siegeSpecCastle)
	siegeSpecWalksIn(s)
	s.feed(siegeSpecEntered)
	s.feed(extra...)
	return s
}

// Features: siege.
//
// A bot of Siege mode asks, as it takes a siege state, the list of its own
// side: the attackers' for an attacker, the defenders' for a defender, from
// the first castle on. With the mode off, or no siege state, it asks none.
func TestSpecSiegeAsksTheListOfItsSide(t *testing.T) {
	for _, tt := range []struct {
		name     string
		siege    bool
		relation int32
		want     string
	}{
		{name: "an attacker", siege: true, relation: botwire.UserRelationSiegeAttacker, want: "attackers"},
		{name: "a defender", siege: true, relation: botwire.UserRelationSiegeDefender, want: "defenders"},
		{name: "mode off", relation: botwire.UserRelationSiegeAttacker},
		{name: "no siege state", siege: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, siegeSpecConfig(t, tt.siege))
			siegeSpecEnters(s, 700, tt.relation)
			if tt.want == "" {
				for _, f := range s.played(time.Minute) {
					if f.Rule == "siege" {
						t.Fatalf("a frame of rule siege: %x", f.Frame)
					}
				}
				return
			}
			if castle, defender := siegeSpecAsk(s, 30*time.Second); castle != 1 || defender != (tt.want == "defenders") {
				t.Fatalf("asked castle %d, defenders %v, want castle 1 of the %s", castle, defender, tt.want)
			}
		})
	}
}

// Features: siege.
//
// The bot keeps asking until a list holds its clan: an attacker in the
// attackers' list, a defender in the defenders' as the owner or approved, not
// as waiting for approval. It stops asking there and walks into that castle's
// battlefield.
func TestSpecSiegeFindsItsCastleInTheLists(t *testing.T) {
	for _, tt := range []struct {
		name      string
		relation  int32
		row       int32
		found     bool
		defenders bool
	}{
		{name: "an attacker listed", relation: botwire.UserRelationSiegeAttacker, found: true},
		{name: "the owner of its castle", relation: botwire.UserRelationSiegeDefender, row: botwire.SiegeDefenderOwner, found: true, defenders: true},
		{name: "an approved defender", relation: botwire.UserRelationSiegeDefender, row: botwire.SiegeDefenderApproved, found: true, defenders: true},
		{name: "a defender waiting for approval", relation: botwire.UserRelationSiegeDefender, row: botwire.SiegeDefenderPending, defenders: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, siegeSpecConfig(t, true))
			siegeSpecEnters(s, 700, tt.relation)
			siegeSpecAnswering(s, tt.defenders, func(c int32) []botwire.SiegeClan {
				if c == siegeSpecCastle {
					return []botwire.SiegeClan{{ClanID: 99}, siegeSpecOwnClan(tt.row)}
				}
				return []botwire.SiegeClan{{ClanID: 99}}
			}, siegeSpecCastle)
			if !tt.found {
				if castle, _ := siegeSpecAsk(s, 30*time.Second); castle != siegeSpecCastle+1 {
					t.Fatalf("asked castle %d after the answer that lists the clan as waiting, want %d", castle, siegeSpecCastle+1)
				}
				return
			}
			siegeSpecWalksIn(s)
			for _, f := range s.played(time.Minute) {
				if f.Rule == "siege" {
					t.Fatalf("a frame of rule siege inside the battlefield: %x", f.Frame)
				}
			}
		})
	}
}

// siegeSpecInField is an attacker of clan siegeSpecClan standing at x 3300
// inside castle 5's battlefield, which it heard run, whose lists are out.
func siegeSpecInField(t *testing.T) *spec {
	t.Helper()
	s := newSpec(t, siegeSpecConfig(t, true))
	siegeSpecEnters(s, 3300, botwire.UserRelationSiegeAttacker)
	s.feed(siegeSpecEntered)
	return s
}

// Features: siege.
//
// While its lists are out an attacker of Siege mode inside a running
// battlefield stays: its clan may be that castle's. Once every castle's list
// is answered with no row of its clan it takes no part, asks no more and walks
// out.
func TestSpecSiegeLeavesWhenNoListHoldsItsClan(t *testing.T) {
	s := siegeSpecInField(t)
	for castle := int32(1); castle <= 9; castle++ {
		if got, _ := siegeSpecAsk(s, 30*time.Second); got != castle {
			t.Fatalf("asked castle %d, want %d", got, castle)
		}
		s.feed(siegeSpecAnswer(castle, false, botwire.SiegeClan{ClanID: 99}))
	}
	sent := s.played(time.Minute)
	for _, f := range sent {
		if f.Rule == "siege" {
			t.Fatalf("a frame of rule siege after the ninth answer: %x", f.Frame)
		}
	}
	if moves := siegeSpecMoves(sent, "siege leave"); len(moves) == 0 || moves[0].To.X >= 3000 {
		t.Fatalf("moves %#v, want the walk out", moves)
	}
}

// Features: siege.
//
// A list that is never answered is waited for five seconds after the last
// request, no longer: the bot stays inside the battlefield for that long and
// then, its clan in no list, walks out.
func TestSpecSiegeWaitsFiveSecondsForTheLastList(t *testing.T) {
	s := siegeSpecInField(t)
	for castle := int32(1); castle <= 9; castle++ {
		if got, _ := siegeSpecAsk(s, 30*time.Second); got != castle {
			t.Fatalf("asked castle %d, want %d", got, castle)
		}
	}
	last := s.now
	rule, p := arenaSpecNext(s, time.Minute)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "siege leave" || !ok {
		t.Fatalf("frame of rule %q %#v, want the walk out", rule, p)
	}
	if d := s.now.Sub(last); d < 5*time.Second || d > 15*time.Second {
		t.Fatalf("the walk out %v after the last request, want it five seconds on", d)
	}
}

// siegeSpecPlayer is a player at x on the battlefield's middle line with the
// relation the server shows for it (the siege bits of RelationChanged).
func siegeSpecPlayer(id int32, x, relation int32) []botclient.Event {
	return []botclient.Event{
		botclient.CharInfo{ObjectID: id, Name: "Foe", Pos: botclient.Point{X: x}, RunSpeed: 100, Running: true, CollisionRadius: 9},
		botclient.RelationChanged{ObjectID: id, Relation: relation},
	}
}

// Features: siege, pvp.
//
// Inside its castle's running battlefield an attacker fights the other side:
// a player showing the siege state without the attackers' bit, deep enough
// inside. It leaves alone its own side, an ally, a player with no siege state
// and one at the battlefield's edge or outside it.
func TestSpecSiegeFightsTheOtherSide(t *testing.T) {
	const siege = botwire.RelationInSiege
	for _, tt := range []struct {
		name     string
		x        int32
		relation int32
		fight    bool
	}{
		{name: "a defender, deep inside", x: 3600, relation: siege | botwire.RelationEnemy, fight: true},
		{name: "a defender whose relation shows no enemy bit", x: 3600, relation: siege, fight: true},
		{name: "a fellow attacker", x: 3600, relation: siege | botwire.RelationAttacker},
		{name: "a fellow attacker shown as ally", x: 3600, relation: siege | botwire.RelationAttacker | botwire.RelationAlly},
		{name: "a defender shown as ally", x: 3600, relation: siege | botwire.RelationAlly},
		{name: "no siege state", x: 3600},
		{name: "a defender 100 from the edge", x: 3100, relation: siege | botwire.RelationEnemy},
		{name: "a defender outside the battlefield", x: 2500, relation: siege | botwire.RelationEnemy},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := siegeSpecTakingPart(t)
			s.feed(siegeSpecPlayer(siegeSpecFoe, tt.x, tt.relation)...)
			sent := s.played(20 * time.Second)
			if got := arenaSpecActsOn(sent, "siege fight", siegeSpecFoe); got != tt.fight {
				t.Fatalf("fought = %v, want %v", got, tt.fight)
			}
			for _, f := range sent {
				if f.Rule == "siege leave" {
					t.Fatalf("a bot that takes part writes a frame of rule siege leave: %x", f.Frame)
				}
			}
		})
	}
}

// Features: siege, pvp.
//
// The defenders' side fights the attackers: the other side's bit is read
// against the bot's own, whatever the observer-relative Ally and Enemy bits
// show.
func TestSpecSiegeDefenderFightsAttackers(t *testing.T) {
	s := newSpec(t, siegeSpecConfig(t, true))
	siegeSpecEnters(s, 700, botwire.UserRelationSiegeDefender)
	siegeSpecAnswering(s, true, func(c int32) []botwire.SiegeClan {
		if c == siegeSpecCastle {
			return []botwire.SiegeClan{siegeSpecOwnClan(botwire.SiegeDefenderOwner)}
		}
		return nil
	}, siegeSpecCastle)
	siegeSpecWalksIn(s)
	s.feed(siegeSpecEntered)
	s.feed(siegeSpecPlayer(siegeSpecFoe, 3600, botwire.RelationInSiege|botwire.RelationAttacker)...)
	s.feed(siegeSpecPlayer(siegeSpecOther, 3700, botwire.RelationInSiege)...)
	sent := s.played(20 * time.Second)
	if !arenaSpecActsOn(sent, "siege fight", siegeSpecFoe) || arenaSpecActsOn(sent, "siege fight", siegeSpecOther) {
		t.Fatalf("fought the attacker %v, a fellow defender %v, want the attacker only",
			arenaSpecActsOn(sent, "siege fight", siegeSpecFoe), arenaSpecActsOn(sent, "siege fight", siegeSpecOther))
	}
}

// Features: siege, pvp.
//
// A bot that does not take part still fights back a player who hits it in the
// battlefield, by the attacked rule, on its way out.
func TestSpecSiegeLeavingBotFightsBack(t *testing.T) {
	s := newSpec(t, siegeSpecConfig(t, false))
	siegeSpecEnters(s, 3300, 0)
	s.feed(siegeSpecPlayer(siegeSpecFoe, 3400, botwire.RelationInSiege|botwire.RelationEnemy)...)
	s.feed(siegeSpecEntered)
	s.feed(hitsFrom(siegeSpecFoe, 3400, 5, 90)...)
	sent := s.played(20 * time.Second)
	if !arenaSpecActsOn(sent, "attacked", siegeSpecFoe) {
		t.Fatal("the bot did not fight back")
	}
}

// Features: siege, death.
//
// The first four deaths in a siege send the bot back in: it restarts and walks
// into its battlefield again (rule "siege"). The fifth ends its part: it takes
// no part in the siege any longer and writes no frame of its rules.
func TestSpecSiegeDeathsKeepTheBotInUntilTheFifth(t *testing.T) {
	s := siegeSpecTakingPart(t)
	for i := 1; i <= 4; i++ {
		arenaSpecDies(s)
		siegeSpecWalksIn(s)
		s.played(time.Minute)
	}
	arenaSpecDies(s)
	for _, f := range s.played(30 * time.Minute) {
		switch f.Rule {
		case "siege", "siege fight", "siege leave":
			t.Fatalf("frame of rule %q after the fifth death: %x", f.Rule, f.Frame)
		}
	}
}

// Features: siege.
//
// The end of the siege opens the battlefield: the siege state leaves the
// bot's UserInfo, and it stays where it stands inside, no walk out, no fight.
func TestSpecSiegeEndOpensTheBattlefield(t *testing.T) {
	s := siegeSpecTakingPart(t)
	s.feed(siegeSpecSelf(3300, 0))
	for _, f := range s.played(time.Hour) {
		switch f.Rule {
		case "siege", "siege fight", "siege leave":
			t.Fatalf("frame of rule %q after the siege's end: %x", f.Rule, f.Frame)
		}
	}
}

// Features: siege.
//
// A battlefield's block lapses after two hours: a bot that came out of a
// running battlefield and is put back inside it 115 minutes on walks out
// again, one put back 125 minutes on stays.
func TestSpecSiegeBlockLapsesAfterTwoHours(t *testing.T) {
	for _, tt := range []struct {
		name  string
		after time.Duration
		leave bool
	}{
		{name: "after 115 minutes", after: 115 * time.Minute, leave: true},
		{name: "after 125 minutes", after: 125 * time.Minute},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, siegeSpecConfig(t, false))
			siegeSpecEnters(s, 3300, 0)
			s.feed(siegeSpecEntered)
			moves := siegeSpecMoves(s.played(30*time.Second), "siege leave")
			if len(moves) == 0 {
				t.Fatal("no walk out of the running battlefield")
			}
			s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 2700}})
			s.played(tt.after)
			s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 3300}})
			got := len(siegeSpecMoves(s.played(30*time.Second), "siege leave")) > 0
			if got != tt.leave {
				t.Fatalf("walked out = %v, want %v", got, tt.leave)
			}
		})
	}
}

// Features: siege.
//
// The notice 284 inside a battlefield the bot does not walk out of means the
// siege ended: the block ends with it, and a bot put inside later stays.
func TestSpecSiegeLeftNoticeOpensTheBattlefield(t *testing.T) {
	s := newSpec(t, siegeSpecConfig(t, false))
	siegeSpecEnters(s, 3300, 0)
	s.feed(siegeSpecEntered)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 2700}})
	s.played(time.Minute)
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 3300}})
	s.feed(siegeSpecLeft)
	for _, f := range s.played(10 * time.Minute) {
		if f.Rule == "siege leave" {
			t.Fatalf("a frame of rule siege leave after the notice 284: %x", f.Frame)
		}
	}
}

// Features: siege, spots.
//
// A spot inside a running battlefield the bot takes no part in is no spot while
// it runs: the bot that walked out of it does not walk back to farm there, and
// does once the block has lapsed.
func TestSpecSiegeKeepsSpotsOutOfARunningBattlefield(t *testing.T) {
	cfg := siegeSpecConfig(t, false)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("inside", 3500, 18, 22)}, 1)
	s := newSpec(t, cfg)
	self := siegeSpecSelf(3500, 0)
	self.Level = 20
	s.enter(self)
	s.feed(siegeSpecEntered)
	moves := siegeSpecMoves(s.played(30*time.Second), "siege leave")
	if len(moves) == 0 {
		t.Fatal("no walk out of the running battlefield")
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 2700}})
	if walks := siegeSpecMoves(s.played(100*time.Minute), "spot"); len(walks) != 0 {
		t.Fatalf("%d spot walks while the battlefield runs", len(walks))
	}
	if walks := siegeSpecMoves(s.played(30*time.Minute), "spot"); len(walks) == 0 {
		t.Fatal("no walk back to the spot after the block lapsed")
	}
}

// Features: siege, pvp.
//
// A player of the bot's own side that hits it in the battlefield is not fought
// back, even when it hits; one of the other side is, by the attacked rule.
func TestSpecSiegeNeverFightsItsOwnSideBack(t *testing.T) {
	const siege = botwire.RelationInSiege
	for _, tt := range []struct {
		name     string
		relation int32
		back     bool
	}{
		{name: "a defender hits", relation: siege | botwire.RelationEnemy, back: true},
		{name: "a fellow attacker hits", relation: siege | botwire.RelationAttacker},
		{name: "a fellow attacker shown as ally hits", relation: siege | botwire.RelationAttacker | botwire.RelationAlly},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := siegeSpecTakingPart(t)
			s.feed(siegeSpecPlayer(siegeSpecFoe, 3600, tt.relation)...)
			s.feed(hitsFrom(siegeSpecFoe, 3600, 5, 90)...)
			sent := s.played(20 * time.Second)
			if got := arenaSpecActsOn(sent, "attacked", siegeSpecFoe); got != tt.back {
				t.Fatalf("fought back = %v, want %v", got, tt.back)
			}
		})
	}
}

// siegeSpecFarmer is the bot of siegeSpecSelf at level 20, farming the spot at
// x 700 of cfg once it has walked there with relation as its siege state: the
// spots' registry (the one of cfg, else one of that spot) holds it for the
// bot, which Claim shows.
func siegeSpecFarmer(t *testing.T, cfg botclient.BrainConfig, relation int32) *spec {
	t.Helper()
	if cfg.Spots == nil {
		cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("near", 700, 18, 22)}, 1)
	}
	s := newSpec(t, cfg)
	self := siegeSpecSelf(0, 0)
	self.Level = 20
	s.enter(self)
	s.walksToSpot(700)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 700}})
	s.played(time.Minute)
	if relation != 0 {
		self.Pos, self.Relation = botclient.Point{X: 700}, relation
		s.feed(self)
	}
	return s
}

// Features: siege, spots.
//
// A walk that keeps off a battlefield the bot takes no part in goes round it:
// a bot put out of a running battlefield that has its spot beyond it walks to
// the spot by moves none of which crosses the battlefield.
func TestSpecSiegeWalkGoesRoundARunningBattlefield(t *testing.T) {
	cfg := siegeSpecConfig(t, false)
	botclient.SiegeSpecZones(cfg.Travel, siegeSpecField(3000, 7000, int(siegeSpecCastle)))
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("beyond", 8000, 18, 22)}, 1)
	s := newSpec(t, cfg)
	self := siegeSpecSelf(3300, 0)
	self.Level = 20
	s.enter(self)
	s.feed(siegeSpecEntered)
	moves := siegeSpecMoves(s.played(30*time.Second), "siege leave")
	if len(moves) == 0 {
		t.Fatal("no walk out of the running battlefield")
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 2700}})
	crosses := func(m botwire.ClientMoveBackwardToLocation) bool {
		for i := 0; i <= 100; i++ {
			x := m.Origin.X + (m.To.X-m.Origin.X)*int32(i)/100
			y := m.Origin.Y + (m.To.Y-m.Origin.Y)*int32(i)/100
			if x > 3000 && x < 7000 && y > -1000 && y < 1000 {
				return true
			}
		}
		return false
	}
	for range 40 {
		rule, p := arenaSpecNext(s, 5*time.Minute)
		m, ok := p.(botwire.ClientMoveBackwardToLocation)
		if !ok || rule != "spot" {
			t.Fatalf("frame of rule %q %#v, want the walk to the spot", rule, p)
		}
		if crosses(m) {
			t.Fatalf("move %#v crosses the running battlefield", m)
		}
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(m.Origin), Dest: botclient.Point(m.To)})
		if d := m.To.X - 8000; d >= -150 && d <= 150 {
			return
		}
	}
	t.Fatal("the walk to the spot beyond the battlefield did not arrive")
}

// Features: siege, rest.
//
// A bot in a running battlefield it takes no part in, with no way out its
// walker reaches, gives the walk up: it writes no move of the rule "siege
// leave" and the rules after it run, the bot sits to rest.
func TestSpecSiegeNoWayOutLetsTheLaterRulesRun(t *testing.T) {
	cfg := siegeSpecConfig(t, false)
	botclient.SiegeSpecZones(cfg.Travel, siegeSpecField(-21000, -19000, 34))
	s := newSpec(t, cfg)
	siegeSpecEnters(s, -20000, 0)
	s.feed(siegeSpecEntered, vitals(10, 100))
	var sat bool
	for _, f := range s.played(2 * time.Minute) {
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			continue
		}
		switch p.(type) {
		case botwire.ClientMoveBackwardToLocation:
			if f.Rule == "siege leave" {
				t.Fatalf("a move of rule siege leave with no way out: %x", f.Frame)
			}
		case botwire.ClientRequestActionUse:
			sat = sat || f.Rule == "rest"
		}
	}
	if !sat {
		t.Fatal("the bot did not sit to rest once the walk out was given up")
	}
}

// Features: siege, spots.
//
// A bot of Siege mode whose clan's castle has no battlefield on the map, or
// whose battlefield no walk reaches, takes no part: it writes no frame of the
// rule "siege" once it knows, and keeps its spot.
func TestSpecSiegeTakesNoPartWithoutAWayToItsBattlefield(t *testing.T) {
	for _, tt := range []struct {
		name  string
		field datapack.Zone
	}{
		{name: "no battlefield for the castle", field: siegeSpecField(7400, 9000, 34)},
		{name: "no way into the battlefield", field: siegeSpecField(-21000, -19000, int(siegeSpecCastle))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := siegeSpecConfig(t, true)
			botclient.SiegeSpecZones(cfg.Travel, tt.field)
			cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("near", 700, 18, 22)}, 1)
			s := siegeSpecFarmer(t, cfg, botwire.UserRelationSiegeAttacker)
			siegeSpecAnswering(s, false, func(c int32) []botwire.SiegeClan {
				if c == siegeSpecCastle {
					return []botwire.SiegeClan{siegeSpecOwnClan(0)}
				}
				return nil
			}, siegeSpecCastle)
			check := func(sent []botclient.Sent) {
				t.Helper()
				for _, f := range sent {
					if f.Rule == "siege" {
						t.Fatalf("a frame of rule siege after the bot found it has no way to the battlefield: %x", f.Frame)
					}
				}
			}
			check(s.played(3 * time.Minute))
			// The spot stays the bot's own (a bot with no siege state gives it up
			// after about five minutes, as nothing spawns there).
			if _, ok := cfg.Spots.Claim([]int{0}); ok {
				t.Fatal("the spot was given back by a bot that found no way to the battlefield")
			}
			check(s.played(7 * time.Minute))
		})
	}
}

// Features: siege.
//
// A battlefield of a clan hall is left even by a bot that takes part in its
// castle's siege: the bot, an attacker of castle 5 deep in its battlefield,
// that is put into the clan hall's running battlefield walks out of it.
func TestSpecSiegeTakingPartLeavesAClanHall(t *testing.T) {
	s := siegeSpecTakingPart(t)
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 7700}})
	s.feed(siegeSpecEntered)
	moves := siegeSpecMoves(s.played(30*time.Second), "siege leave")
	if len(moves) == 0 || moves[0].To.X >= 7400 {
		t.Fatalf("moves %#v, want a walk out of the clan hall's battlefield", moves)
	}
}

// Features: siege, party.
//
// A bot its party carries (it joined stranded, with no spot of its level in
// reach) takes no part in a siege: it asks no list and walks into no
// battlefield while the party leads it, and asks the lists once the party is
// gone.
func TestSpecSiegeCarriedBotAsksNoList(t *testing.T) {
	cfg := siegeSpecConfig(t, true)
	botclient.NewPartyClaims().Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("high", 700, 70, 75)}, 1)
	s := newSpec(t, cfg)
	// A stranded bot lists the party rooms at once: a frame the suite has no
	// decoder for.
	s.skipsUndecoded = true
	siegeSpecEnters(s, 700, 0)
	s.played(time.Minute)
	s.feed(botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{member(abelID, "Abel")}})
	s.feed(siegeSpecSelf(700, botwire.UserRelationSiegeAttacker))
	for _, f := range s.played(2 * time.Minute) {
		if f.Rule == "siege" {
			t.Fatalf("a frame of rule siege while the party carries the bot: %x", f.Frame)
		}
	}
	s.feed(botclient.PartySmallWindowDeleteAll{})
	if castle, _ := siegeSpecAsk(s, 10*time.Minute); castle != 1 {
		t.Fatalf("asked castle %d once the party was gone, want 1", castle)
	}
}
