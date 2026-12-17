package botclient_test

// The spec set of the duels feature (docs/new-brain.md section 2, docs/pvp/
// finding.md, docs/pvp/party.md "Party duels", docs/pvp/server-duels.md): the
// answer to a challenge, the countdown, the fight, its end and the party duel.
// The bot's own challenge (RequestDuelStart) is the playerhunting feature's
// rule and not asserted here. The frames of a duel answer have no decoder in
// the suite: they are compared as bytes, and a spec that goes on past one
// sets skipsUndecoded.

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// duelSpecReact bounds the bot's answer to a challenge: the PvP reaction is
// 200-600 ms (D35).
const duelSpecReact = time.Second

// The second player of the party duels, a member of the bot's party, and the
// two foes of the other side.
const (
	duelSpecMateID  int32 = 0x10000004
	duelSpecMate          = "Mate"
	duelSpecFoeAID  int32 = 0x10000011
	duelSpecFoeBID  int32 = 0x10000012
	duelSpecFoeAFar int32 = 60
	duelSpecFoeBFar int32 = 300
)

// duelSpecConfig is specConfig for a persona that takes duels, its challenger
// names marked as bots by the default marker.
func duelSpecConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona.PvP.Duels = true
	cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
	return cfg
}

// duelSpecFoe is a player of the other side of a duel, x ahead of the bot.
func duelSpecFoe(id int32, name string, x int32) botclient.CharInfo {
	return botclient.CharInfo{ObjectID: id, Name: name, Pos: botclient.Point{X: x}, RunSpeed: 100, Running: true}
}

// duelSpecWindow is the duel window of player id: its vitals at hp of 100.
func duelSpecWindow(id int32, name string, hp int32) botclient.ExDuelUpdateUserInfo {
	return botclient.ExDuelUpdateUserInfo{Name: name, ObjectID: id, HP: hp, MaxHP: 100, MP: 100, MaxMP: 100}
}

// duelSpecReply is one answer to a challenge the rule duel wrote.
type duelSpecReply struct {
	// party and yes are the fields of the RequestDuelAnswerStart.
	party, yes bool
	// after is when it was written, from the start of the wait.
	after time.Duration
}

// duelSpecReplies plays s on for d and returns the answers to a challenge the
// rule duel wrote, in order. A frame the rule wrote that is no answer fails the
// spec.
func (s *spec) duelSpecReplies(d time.Duration) []duelSpecReply {
	s.t.Helper()
	from := s.now
	var out []duelSpecReply
	for _, f := range s.played(d) {
		if f.Rule != "duel" {
			continue
		}
		var r duelSpecReply
		switch {
		case bytes.Equal(f.Frame, botwire.EncodeRequestDuelAnswerStart(false, true)):
			r = duelSpecReply{yes: true}
		case bytes.Equal(f.Frame, botwire.EncodeRequestDuelAnswerStart(false, false)):
		case bytes.Equal(f.Frame, botwire.EncodeRequestDuelAnswerStart(true, true)):
			r = duelSpecReply{party: true, yes: true}
		case bytes.Equal(f.Frame, botwire.EncodeRequestDuelAnswerStart(true, false)):
			r = duelSpecReply{party: true}
		default:
			if _, err := botwire.DecodeClientPacket(f.Frame); err != nil {
				s.t.Fatalf("rule duel wrote %x, want an answer to the challenge", f.Frame)
			}
			continue
		}
		r.after = f.At.Sub(from)
		out = append(out, r)
	}
	return out
}

// duelSpecAnswers fails the spec unless the bot answers the challenge asked now once,
// with the answer want, within duelSpecReact.
func (s *spec) duelSpecAnswers(want duelSpecReply) {
	s.t.Helper()
	got := s.duelSpecReplies(10 * time.Second)
	if len(got) != 1 {
		s.t.Fatalf("answers %+v, want exactly one", got)
	}
	if got[0].after > duelSpecReact {
		s.t.Errorf("answered after %s, want within %s", got[0].after, duelSpecReact)
	}
	got[0].after = 0
	if got[0] != want {
		s.t.Fatalf("answer %+v, want %+v", got[0], want)
	}
}

// duelSpecAsked is a bot with Duels on, its foe in sight, that took the
// challenge of the stranger.
func duelSpecAsked(t *testing.T, cfg botclient.BrainConfig) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	s.enter(me(0, 20, 0), duelSpecFoe(strangerID, strangerName, duelSpecFoeAFar))
	s.feed(botclient.ExDuelAskStart{Requester: strangerName})
	s.duelSpecAnswers(duelSpecReply{yes: true})
	return s
}

// duelSpecCountdown plays the server's countdown of a duel with the stranger
// on: the acceptance, the ready and the start.
func (s *spec) duelSpecCountdown() {
	s.t.Helper()
	s.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{strangerName}},
		botclient.ExDuelReady{}, botclient.ExDuelStart{})
}

// duelSpecFighting is duelSpecAsked with the countdown played and the fight
// begun by the stranger's duel window.
func duelSpecFighting(t *testing.T, cfg botclient.BrainConfig) *spec {
	t.Helper()
	s := duelSpecAsked(t, cfg)
	s.duelSpecCountdown()
	s.feed(duelSpecWindow(strangerID, strangerName, 100))
	return s
}

// duelSpecAttacksOn is whether any of frames is a click on the object id.
func duelSpecAttacksOn(frames []botwire.ClientPacket, id int32) bool {
	for _, p := range frames {
		if a, ok := p.(botwire.ClientAction); ok && a.ObjectID == id {
			return true
		}
	}
	return false
}

// Features: duels.
//
// A persona that takes no duels declines every challenge, a party duel's
// too, once and within the PvP reaction.
func TestSpecDuelDeclinedWithoutTheMode(t *testing.T) {
	for _, party := range []bool{false, true} {
		name := "one on one"
		if party {
			name = "party"
		}
		t.Run(name, func(t *testing.T) {
			s := newSpec(t, specConfig())
			s.enter(me(0, 20, 0), duelSpecFoe(strangerID, strangerName, duelSpecFoeAFar))
			s.feed(botclient.ExDuelAskStart{Requester: strangerName, Party: party})
			s.duelSpecAnswers(duelSpecReply{party: party})
		})
	}
}

// Features: duels.
//
// A persona that takes duels accepts the challenge of a player when it may
// duel, once and within the PvP reaction, and declines it when the server
// would refuse the bot or the bot's own checks say so (a bot in its store has
// no duel rule: the server refuses it first, 2017): HP or MP under half, a
// combat stance, a flag, karma, a monster attacking it or aggressive
// near it, forbidden ground, a challenger that is a bot (D38) and an
// unexplained 1940.
func TestSpecDuelAnswersByWhatTheBotMayDo(t *testing.T) {
	const (
		wolfNpc    int32 = 20001
		rival            = "RivalBot"
		aggroRange int   = 200
	)
	withSelf := func(edit func(*botclient.UserInfo)) func(*testing.T) (*spec, string) {
		return func(t *testing.T) (*spec, string) {
			s := newSpec(t, duelSpecConfig())
			self := me(0, 20, 0)
			edit(&self)
			s.enter(self)
			return s, strangerName
		}
	}
	afterEnter := func(evs ...botclient.Event) func(*testing.T) (*spec, string) {
		return func(t *testing.T) (*spec, string) {
			s := newSpec(t, duelSpecConfig())
			s.enter(me(0, 20, 0), wolf(wolfID, 30))
			s.feed(evs...)
			return s, strangerName
		}
	}
	travelled := func(prepare func(m *botclient.TravelMap), sight ...botclient.Event) func(*testing.T) (*spec, string) {
		return func(t *testing.T) (*spec, string) {
			cfg := duelSpecConfig()
			cfg.Travel = botclient.FixtureTravelMap()
			prepare(cfg.Travel)
			s := newSpec(t, cfg)
			s.enter(append([]botclient.Event{me(0, 20, 0)}, sight...)...)
			return s, strangerName
		}
	}
	for _, tt := range []struct {
		name  string
		build func(t *testing.T) (*spec, string)
		yes   bool
	}{
		{"ready", afterEnter(), true},
		{"HP under half", afterEnter(vitals(40, 100)), false},
		{"MP under half", afterEnter(vitals(100, 40)), false},
		{"HP and MP at half", afterEnter(vitals(50, 50)), true},
		{"in a combat stance", afterEnter(botclient.AutoAttackStart{ObjectID: selfID}), false},
		{"flagged", withSelf(func(u *botclient.UserInfo) { u.PvPFlag = 1 }), false},
		{"with karma", withSelf(func(u *botclient.UserInfo) { u.Karma = 100 }), false},
		{"a monster attacking it", afterEnter(botclient.Attack{AttackerID: wolfID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 3}}}), false},
		{"an aggressive monster near", travelled(func(m *botclient.TravelMap) { botclient.DuelSpecAggro(m, wolfNpc, aggroRange) }, wolf(wolfID, 400)), false},
		{"a passive monster near", travelled(func(*botclient.TravelMap) {}, wolf(wolfID, 400)), true},
		{"in a town", travelled(func(m *botclient.TravelMap) { botclient.DuelSpecTown(m, -100, -100, 100, 100) }), false},
		{"a town far off", travelled(func(m *botclient.TravelMap) { botclient.DuelSpecTown(m, 5000, 5000, 6000, 6000) }), true},
		{"a challenger that is a bot", func(t *testing.T) (*spec, string) {
			s, _ := afterEnter()(t)
			return s, rival
		}, false},
		{"after a 1940 the checks explain nothing", func(t *testing.T) (*spec, string) {
			s, name := afterEnter(botclient.SystemMessage{ID: botclient.MsgUnableToRequestDuel})(t)
			return s, name
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, challenger := tt.build(t)
			s.skipsUndecoded = true
			s.feed(botclient.ExDuelAskStart{Requester: challenger})
			s.duelSpecAnswers(duelSpecReply{yes: tt.yes})
			if !tt.yes {
				return
			}
			// The one answer was the only one: no second to the same challenge.
			if again := s.duelSpecReplies(30 * time.Second); len(again) != 0 {
				t.Fatalf("answers %+v after the first, want none", again)
			}
		})
	}
}

// Features: duels.
//
// An unexplained 1940 (the server says the bot cannot duel and the bot's own
// checks pass) holds its answers for ten minutes, and the bot answers again
// once they have passed.
func TestSpecDuelHeldBy1940ThenFree(t *testing.T) {
	s := newSpec(t, duelSpecConfig())
	s.skipsUndecoded = true
	s.enter(me(0, 20, 0))
	s.feed(botclient.SystemMessage{ID: botclient.MsgUnableToRequestDuel})
	s.feed(botclient.ExDuelAskStart{Requester: strangerName})
	s.duelSpecAnswers(duelSpecReply{})
	s.played(11 * time.Minute)
	s.feed(botclient.ExDuelAskStart{Requester: strangerName})
	s.duelSpecAnswers(duelSpecReply{yes: true})
}

// Features: duels.
//
// A 1940 that the bot's own checks explain (a combat stance) holds nothing:
// the bot takes the next challenge once the stance is over.
func TestSpecDuelOneExplained1940HoldsNothing(t *testing.T) {
	s := newSpec(t, duelSpecConfig())
	s.skipsUndecoded = true
	s.enter(me(0, 20, 0))
	s.feed(botclient.AutoAttackStart{ObjectID: selfID})
	s.feed(botclient.SystemMessage{ID: botclient.MsgUnableToRequestDuel})
	s.feed(botclient.AutoAttackStop{ObjectID: selfID})
	s.feed(botclient.ExDuelAskStart{Requester: strangerName})
	s.duelSpecAnswers(duelSpecReply{yes: true})
}

// Features: duels.
//
// The countdown is not a fight: the bot clicks nobody until the opponent's
// first duel window starts the duel, and then attacks it with the rule duel,
// selecting it first and attacking once the server shows the selection.
func TestSpecDuelFightsFromTheFirstWindow(t *testing.T) {
	s := duelSpecAsked(t, duelSpecConfig())
	s.duelSpecCountdown()
	if duelSpecAttacksOn(s.framesFor(10*time.Second), strangerID) {
		t.Fatal("clicked the opponent in the countdown")
	}
	s.feed(duelSpecWindow(strangerID, strangerName, 100))
	s.want(3*time.Second, "duel", attack(strangerID))
	s.feed(botclient.MyTargetSelected{ObjectID: strangerID})
	s.want(3*time.Second, "duel", attack(strangerID))
}

// Features: duels.
//
// With no opponent in sight the bot holds: it writes no frame, and a monster
// that hits it is not fought, as a hit on another creature would cancel the
// duel (docs/pvp/server-duels.md).
func TestSpecDuelHoldsWithoutAnOpponent(t *testing.T) {
	s := newSpec(t, duelSpecConfig())
	s.skipsUndecoded = true
	s.enter(me(0, 20, 0), wolf(wolfID, 30))
	s.feed(botclient.ExDuelAskStart{Requester: strangerName})
	s.duelSpecAnswers(duelSpecReply{yes: true})
	s.duelSpecCountdown()
	s.feed(duelSpecWindow(strangerID, strangerName, 100))
	s.feed(hitBy(wolfID)...)
	for _, f := range s.played(10 * time.Second) {
		t.Fatalf("frame %x of rule %q in a duel with nobody in sight, want none", f.Frame, f.Rule)
	}
}

// Features: duels.
//
// The end of a duel releases the bot at ExDuelEnd: after the result (a win of
// either side, a tie, a withdrawal, the frozen opponent) it attacks the
// opponent no more and does not fight a monster that hits it, and after
// ExDuelEnd it does. The server sends the result and ExDuelEnd in one step.
func TestSpecDuelEndedByTheResult(t *testing.T) {
	for _, tt := range []struct {
		name   string
		result botclient.SystemMessage
	}{
		{"the opponent won", botclient.SystemMessage{ID: botclient.MsgS1WonTheDuel, Text: [2]string{strangerName}}},
		{"the bot won", botclient.SystemMessage{ID: botclient.MsgS1WonTheDuel, Text: [2]string{"bot1"}}},
		{"a tie", botclient.SystemMessage{ID: botclient.MsgDuelEndedInTie}},
		{"a withdrawal", botclient.SystemMessage{ID: botclient.MsgS1WithdrewS2Won, Text: [2]string{strangerName, "bot1"}}},
		{"the opponent frozen", botclient.SystemMessage{ID: botclient.MsgOtherPartyIsFrozen}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := duelSpecFighting(t, duelSpecConfig())
			s.want(3*time.Second, "duel", attack(strangerID))
			s.feed(wolf(wolfID, 30))
			s.feed(tt.result)
			s.feed(hitBy(wolfID)...)
			for _, f := range s.played(3 * time.Second) {
				if f.Rule == "duel" || f.Rule == "attacked" {
					t.Fatalf("frame %x of rule %q after the result, before ExDuelEnd, want none", f.Frame, f.Rule)
				}
			}
			s.feed(botclient.ExDuelEnd{})
			s.feed(hitBy(wolfID)...)
			s.want(5*time.Second, "attacked", attack(wolfID))
		})
	}
}

// Features: duels.
//
// A duel whose ExDuelEnd was lost is dropped after its two and a half
// minutes: the bot then fights the monster that hits it again.
func TestSpecDuelLostEndDropsTheDuel(t *testing.T) {
	s := duelSpecFighting(t, duelSpecConfig())
	s.feed(wolf(wolfID, 30))
	s.played(2 * time.Minute)
	s.feed(hitBy(wolfID)...)
	for _, f := range s.played(10 * time.Second) {
		if f.Rule == "attacked" {
			t.Fatalf("fought the monster at 2 minutes, want it still held: %x", f.Frame)
		}
	}
	s.played(30 * time.Second)
	s.feed(hitBy(wolfID)...)
	s.want(5*time.Second, "attacked", attack(wolfID))
}

// duelSpecLeader is a bot that leads a party of its mate, both in sight, the
// other side's leader asking for a party duel. The mate's window row is mate's.
func duelSpecLeader(t *testing.T, cfg botclient.BrainConfig, mate botclient.PartyMember, sight ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	s.enter(append([]botclient.Event{me(0, 20, 0), duelSpecFoe(strangerID, strangerName, duelSpecFoeBFar)}, sight...)...)
	s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{mate}})
	return s
}

// duelSpecMateRow is the party window's row of the mate at hp and mp of 100.
func duelSpecMateRow(hp, mp int32) botclient.PartyMember {
	return botclient.PartyMember{ObjectID: duelSpecMateID, Name: duelSpecMate, HP: hp, MaxHP: 100, MP: mp, MaxMP: 100, Level: 20}
}

// Features: duels, party.
//
// The bot that leads a party answers a party duel yes only when every member
// is in sight and could duel by what the bot sees (alive, HP and MP at half,
// no combat stance, no flag, on allowed ground) and the challenger is no bot;
// otherwise it says no, as the server would refuse the whole duel.
func TestSpecDuelPartyLeaderAnswers(t *testing.T) {
	mateInSight := duelSpecFoe(duelSpecMateID, duelSpecMate, 40)
	flagged := mateInSight
	flagged.PvPFlag = 1
	for _, tt := range []struct {
		name       string
		row        botclient.PartyMember
		sight      []botclient.Event
		challenger string
		yes        bool
		// ground prepares the travel map the bot reads the duel ground from.
		ground func(*botclient.TravelMap)
	}{
		{"every member ready", duelSpecMateRow(100, 100), []botclient.Event{mateInSight}, strangerName, true, nil},
		{"a member out of sight", duelSpecMateRow(100, 100), nil, strangerName, false, nil},
		{"a member under half HP", duelSpecMateRow(40, 100), []botclient.Event{mateInSight}, strangerName, false, nil},
		{"a member under half MP", duelSpecMateRow(100, 40), []botclient.Event{mateInSight}, strangerName, false, nil},
		{"a member flagged", duelSpecMateRow(100, 100), []botclient.Event{flagged}, strangerName, false, nil},
		{"a challenger that is a bot", duelSpecMateRow(100, 100), []botclient.Event{mateInSight}, "RivalBot", false, nil},
		{
			"a member in a combat stance", duelSpecMateRow(100, 100),
			[]botclient.Event{mateInSight, botclient.AutoAttackStart{ObjectID: duelSpecMateID}},
			strangerName, false, nil,
		},
		{
			"a member on forbidden ground", duelSpecMateRow(100, 100),
			[]botclient.Event{mateInSight},
			strangerName, false,
			func(m *botclient.TravelMap) { botclient.DuelSpecTown(m, 20, -100, 100, 100) },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := duelSpecConfig()
			if tt.ground != nil {
				cfg.Travel = botclient.FixtureTravelMap()
				tt.ground(cfg.Travel)
			}
			s := duelSpecLeader(t, cfg, tt.row, tt.sight...)
			s.feed(botclient.ExDuelAskStart{Requester: tt.challenger, Party: true})
			s.duelSpecAnswers(duelSpecReply{party: true, yes: tt.yes})
		})
	}
}

// Features: duels, party.
//
// A bot that is no leader only sees the server's word that its party was
// taken to the duel site: it fights then, and only the other side.
func TestSpecDuelPartyMemberFightsTheOtherSide(t *testing.T) {
	for _, tt := range []struct {
		name string
		// markedNear is whether the nearest foe is named as a bot.
		markedNear bool
		// first is the foe the bot attacks first, second the one it turns
		// to when the first falls, 0 for none.
		first, second int32
	}{
		{"the nearest foe first", false, duelSpecFoeAID, duelSpecFoeBID},
		{"a bot of the other side is no foe", true, duelSpecFoeBID, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := duelSpecConfig()
			cfg.Nav = botclient.FixtureNav(t) // a member walks after its leader
			s := newSpec(t, cfg)
			s.skipsUndecoded = true
			nearName := "Near"
			if tt.markedNear {
				nearName = "NearBot"
			}
			s.enter(me(0, 20, 0), leader,
				duelSpecFoe(duelSpecFoeAID, nearName, duelSpecFoeAFar), duelSpecFoe(duelSpecFoeBID, "Far", duelSpecFoeBFar))
			s.feed(botclient.AskJoinParty{Requester: leaderName})
			s.until(10*time.Second, botwire.ClientRequestAnswerJoinParty{})
			s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
			s.feed(botclient.SystemMessage{ID: botclient.MsgTransportedToDuelSite})
			if got := s.framesFor(40 * time.Second); duelSpecAttacksOn(got, duelSpecFoeAID) || duelSpecAttacksOn(got, duelSpecFoeBID) {
				t.Fatal("clicked a foe in the countdown")
			}
			s.feed(botclient.ExDuelReady{Party: true}, botclient.ExDuelStart{Party: true},
				duelSpecWindow(duelSpecFoeAID, nearName, 100), duelSpecWindow(duelSpecFoeBID, "Far", 100))
			s.want(3*time.Second, "duel", attack(tt.first))
			s.feed(botclient.MyTargetSelected{ObjectID: tt.first})
			s.want(3*time.Second, "duel", attack(tt.first))
			if tt.second == 0 {
				// A bot of the other side is no foe: it is never clicked.
				if duelSpecAttacksOn(s.framesFor(10*time.Second), duelSpecFoeAID) {
					t.Fatal("clicked the foe named as a bot")
				}
				return
			}
			// The first foe falls (1 HP in its window): the guard drops the
			// attack on it with a move, and the bot turns to the next.
			s.feed(duelSpecWindow(tt.first, "Near", 1))
			if rule, p := s.next(5 * time.Second); rule != "guard" {
				t.Fatalf("frame = rule %q %#v, want the guard's stop of the attack", rule, p)
			}
			s.want(5*time.Second, "duel", attack(tt.second))
		})
	}
}

// Features: duels, party.
//
// A member of a party duel that is defeated (its HP down to 1: a duel never
// kills, it freezes the loser) fights no more: it attacks no foe while its
// side's duel lasts.
func TestSpecDuelPartyMemberDefeated(t *testing.T) {
	cfg := duelSpecConfig()
	cfg.Nav = botclient.FixtureNav(t) // a member walks after its leader
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	s.enter(me(0, 20, 0), leader,
		duelSpecFoe(duelSpecFoeAID, "Near", duelSpecFoeAFar), duelSpecFoe(duelSpecFoeBID, "Far", duelSpecFoeBFar))
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.until(10*time.Second, botwire.ClientRequestAnswerJoinParty{})
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	s.feed(botclient.SystemMessage{ID: botclient.MsgTransportedToDuelSite})
	s.feed(botclient.ExDuelReady{Party: true}, botclient.ExDuelStart{Party: true},
		duelSpecWindow(duelSpecFoeAID, "Near", 100), duelSpecWindow(duelSpecFoeBID, "Far", 100))
	s.want(3*time.Second, "duel", attack(duelSpecFoeAID))
	s.feed(vitals(1, 100))
	s.played(2 * time.Second)
	got := s.framesFor(20 * time.Second)
	if duelSpecAttacksOn(got, duelSpecFoeAID) || duelSpecAttacksOn(got, duelSpecFoeBID) {
		t.Fatal("clicked a foe after the bot was defeated")
	}
}
