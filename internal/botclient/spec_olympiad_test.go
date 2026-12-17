package botclient_test

// The spec set of the olympiad feature (docs/new-brain.md section 2,
// docs/pvp/olympiad.md): the registration errand at the Grand Olympiad
// Manager, the answers to it, the wait on the waiting list and the match. The
// Olympiad's system messages are unexported constants of the brain, so a spec
// names them by number, with the message beside it.

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The manager of the specs, the Grand Olympiad Manager (npcs 31688), and the
// Cardinal (a third profession) that registers with it.
const (
	olySpecManagerID  int32 = 0x20000060
	olySpecManagerNPC int32 = 31688
	olySpecCardinal   int32 = 97
	olySpecFoeID      int32 = 0x10000030
)

// The Olympiad's system messages the specs feed.
const (
	olySpecStadiumIn30   = 1492 // the call to a stadium, S1 seconds
	olySpecGameStarted   = 1496
	olySpecWonTheGame    = 1497
	olySpecRegistered    = 1503 // classed games
	olySpecUnregistered  = 1505
	olySpecNotRunning    = 1651
	olySpecRequestDenied = 1803
)

// olySpecConfig is specConfig for a bot that plays Olympiad inside the
// competition window (11:00 for six hours, the spec clock at 12:00), with no
// buff or shot of its own to write a frame first.
func olySpecConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona.PvP.Olympiad = true
	cfg.Persona.Olympiad.Zone, cfg.Persona.Olympiad.Start, cfg.Persona.Olympiad.Period = time.UTC, 11*time.Hour, 6*time.Hour
	cfg.Persona.Buffs = []botclient.Buff{}
	cfg.Persona.AutoShots = false
	cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
	return cfg
}

// olySpecSelf is a noble Cardinal at level 78.
func olySpecSelf() botclient.UserInfo {
	ui := me(olySpecCardinal, 78, 0)
	ui.Noble = true
	return ui
}

// olySpecManager is the manager in sight beside the bot.
var olySpecManager = botclient.NPCInfo{ObjectID: olySpecManagerID, NPCID: olySpecManagerNPC, Pos: botclient.Point{X: 100}}

// olySpecBypass is the bypass of the manager's link cmd.
func olySpecBypass(cmd string) botwire.ClientRequestBypassToServer {
	return botwire.ClientRequestBypassToServer{Command: "npc_" + strconv.Itoa(int(olySpecManagerID)) + "_" + cmd}
}

// olySpecPage is a manager page (data/html/olympiad) with a link per command.
func olySpecPage(cmds ...string) botclient.NpcHtmlMessage {
	var b strings.Builder
	b.WriteString(`<html><body>Grand Olympiad Manager:<br>`)
	for _, c := range cmds {
		b.WriteString(`<a action="bypass -h ` + olySpecBypass(c).Command + `">link</a><br>`)
	}
	b.WriteString(`</body></html>`)
	return botclient.NpcHtmlMessage{ObjectID: olySpecManagerID, HTML: b.String()}
}

// The manager's pages on the way to the registration (noble_main, noble_10,
// noble_12) and its page for the unregistration (noble_main).
var (
	olySpecMain = olySpecPage("Chat 10", "OlympiadNoble 1", "Chat 1")
	olySpec10   = olySpecPage("Chat 11", "Chat 12", "OlympiadNoble 2", "OlympiadNoble 3", "Chat 0")
	olySpec12   = olySpecPage("OlympiadNoble 5")
)

// olySpecEnter is a bot of cfg, logging, that entered as self with the
// manager and sight beside it.
func olySpecEnter(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, sight ...botclient.Event) *logged {
	t.Helper()
	l := newLogged(t, cfg)
	l.enter(append([]botclient.Event{self, olySpecManager}, sight...)...)
	return l
}

// olySpecFirst plays s on to the first frame written by a rule, which must be
// the olympiad entry's want, within the bound: the keepalive's position
// validation, which no rule writes, comes in between on a long wait.
func (s *spec) olySpecFirst(within time.Duration, want botwire.ClientPacket) {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		rule, p := s.next(deadline.Sub(s.now))
		if rule == "" {
			continue
		}
		if rule != "olympiad entry" || p != want {
			s.t.Fatalf("next frame = rule %q %#v, want rule olympiad entry %#v", rule, p, want)
		}
		return
	}
}

// olySpecTalks plays the visit's two clicks on the manager, the selection and
// the talk, each written by the rule olympiad entry; the first comes within
// first.
func (s *spec) olySpecTalks(first time.Duration) {
	s.t.Helper()
	s.olySpecFirst(first, attack(olySpecManagerID))
	s.feed(botclient.MyTargetSelected{ObjectID: olySpecManagerID})
	s.want(10*time.Second, "olympiad entry", attack(olySpecManagerID))
}

// olySpecRegisters plays the visit up to the registration command written:
// the clicks, the first page with its link to the games and noble_10 with its
// link to the classed ones.
func (s *spec) olySpecRegisters() {
	s.t.Helper()
	s.olySpecTalks(10 * time.Second)
	s.feed(olySpecMain)
	s.want(10*time.Second, "olympiad entry", olySpecBypass("Chat 10"))
	s.feed(olySpec10)
	s.want(10*time.Second, "olympiad entry", olySpecBypass("Chat 12"))
	s.feed(olySpec12)
	s.want(10*time.Second, "olympiad entry", olySpecBypass("OlympiadNoble 5"))
}

// olySpecRuleFrames plays s on for d and counts the frames the rule wrote.
func (s *spec) olySpecRuleFrames(d time.Duration, rule string) int {
	s.t.Helper()
	return s.rulesFor(d)[rule]
}

// Features: olympiad.
//
// A noble third-profession bot inside the competition window walks the
// manager's pages to the registration for classed games: it clicks the
// manager, follows Chat 10 and Chat 12 as each page offers them and sends
// OlympiadNoble 5, every frame written by the rule olympiad entry.
func TestSpecOlympiadRegistersAtTheManager(t *testing.T) {
	s := olySpecEnter(t, olySpecConfig(), olySpecSelf())
	s.olySpecRegisters()
	if n := s.olySpecRuleFrames(30*time.Second, "olympiad entry"); n != 0 {
		t.Fatalf("%d frames of olympiad entry while waiting for the answer, want none", n)
	}
}

// Features: olympiad.
//
// An answer that puts the bot on the waiting list (1503, 1504 for the classes
// of its own, 1689 and 1690 for already being on one) holds the rules after it
// for the wait of half an hour: no goal runs, and the errand does not
// register again. The wait over, the bot goes back to the manager and
// unregisters with OlympiadNoble 1, and once the server answers 1505 it farms
// again: the goal of its persona runs.
func TestSpecOlympiadWaitsThenUnregisters(t *testing.T) {
	for _, tt := range []struct {
		name string
		id   int32
	}{
		{"classed games", olySpecRegistered},
		{"games of no class", 1504},
		{"already on the classed list", 1689},
		{"already on the other list", 1690},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := olySpecConfig()
			cfg.Persona.Goal = botclient.GoalEmote(waveEmote)
			s := olySpecEnter(t, cfg, olySpecSelf())
			s.olySpecRegisters()
			s.feed(botclient.SystemMessage{ID: tt.id})
			// A rule that holds writes no frame: the goal's emote is the frame
			// the hold keeps off.
			if rules := s.rulesFor(25 * time.Minute); rules["goal"] != 0 || rules["olympiad entry"] != 0 {
				t.Fatalf("frames %v while on the waiting list, want none of the goal or the errand", rules)
			}
		})
	}
	t.Run("the unregistration", func(t *testing.T) {
		cfg := olySpecConfig()
		cfg.Persona.Goal = botclient.GoalEmote(waveEmote)
		s := olySpecEnter(t, cfg, olySpecSelf())
		s.olySpecRegisters()
		s.feed(botclient.SystemMessage{ID: olySpecRegistered})
		if rules := s.rulesFor(25 * time.Minute); rules["goal"] != 0 {
			t.Fatalf("frames %v while on the waiting list, want none of the goal", rules)
		}
		// The manager is still selected: one click talks to it.
		s.olySpecFirst(10*time.Minute, attack(olySpecManagerID))
		s.feed(olySpecMain)
		s.want(10*time.Second, "olympiad entry", olySpecBypass("OlympiadNoble 1"))
		s.feed(botclient.SystemMessage{ID: olySpecUnregistered})
		if n := s.rulesFor(2 * time.Minute)["goal"]; n == 0 {
			t.Fatal("no goal frame after the unregistration, want the bot farming again")
		}
	})
}

// olySpecNoMoreToday fails the spec if the bot writes a frame of the rule
// olympiad entry within d.
func (l *logged) olySpecNoMoreToday(d time.Duration) {
	l.t.Helper()
	if n := l.olySpecRuleFrames(d, "olympiad entry"); n != 0 {
		l.t.Fatalf("%d frames of olympiad entry after the refusal, want none for the day", n)
	}
}

// Features: olympiad.
//
// A refusal of the registration (the competition not running, a request that
// cannot be made, not a noble, a subclass, a cursed weapon, a full inventory,
// already in an event list) is one give-up record of the errand at its link
// step, and stops the registrations for the server day: the next day the bot
// goes to the manager again.
func TestSpecOlympiadRefusalStopsTheDay(t *testing.T) {
	for _, tt := range []struct {
		name string
		id   int32
	}{
		{"1651 the competition is not running", olySpecNotRunning},
		{"1803 the request cannot be made", olySpecRequestDenied},
		{"1501 only nobles", 1501},
		{"1500 a subclass", 1500},
		{"1750 a cursed weapon", 1750},
		{"1691 the inventory is too full", 1691},
		{"1502 already in an event list", 1502},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := olySpecEnter(t, olySpecConfig(), olySpecSelf())
			l.olySpecRegisters()
			l.feed(botclient.SystemMessage{ID: tt.id})
			l.gaveUp("olympiad", "link", "refused")
			l.olySpecNoMoreToday(2 * time.Hour)
			// The next server day, inside its window, the bot tries again.
			l.played(22 * time.Hour)
			l.olySpecFirst(10*time.Minute, attack(olySpecManagerID))
		})
	}
}

// Features: olympiad.
//
// A manager's page that answers the registration command is a refusal too
// (noble_cant_*.htm, noble_nopoints1.htm): one give-up record at the link
// step and no registration again that day.
func TestSpecOlympiadRefusalPage(t *testing.T) {
	l := olySpecEnter(t, olySpecConfig(), olySpecSelf())
	l.olySpecRegisters()
	l.feed(olySpecPage())
	l.gaveUp("olympiad", "link", "refused")
	l.olySpecNoMoreToday(2 * time.Hour)
}

// Features: olympiad.
//
// A command the server never answers is given up after the reply timeout,
// the registrations stopped for the day.
func TestSpecOlympiadNoAnswer(t *testing.T) {
	l := olySpecEnter(t, olySpecConfig(), olySpecSelf())
	l.olySpecRegisters()
	l.olySpecNoMoreToday(2 * time.Hour)
	l.gaveUp("olympiad", "link", "unanswered")
}

// Features: olympiad.
//
// A manager page with no link to the games the bot wants is given up at the
// page step, and the registrations are stopped for the day.
func TestSpecOlympiadPageWithoutTheLink(t *testing.T) {
	l := olySpecEnter(t, olySpecConfig(), olySpecSelf())
	l.olySpecTalks(10 * time.Second)
	l.feed(olySpecPage("Chat 1"))
	l.olySpecNoMoreToday(2 * time.Hour)
	l.gaveUp("olympiad", "page", "no_link")
}

// Features: olympiad.
//
// The bot registers only where the server would take it: a noble of a third
// profession on its base class, in no party, not overweight, with room in its
// inventory, inside the competition window and more than ten minutes before
// its end; and only with Olympiad on and, for a third profession, the policy
// letting it. Each other case writes no frame of the errand.
func TestSpecOlympiadRegistersOnlyWhereTheServerTakesIt(t *testing.T) {
	const bishop int32 = 16
	for _, tt := range []struct {
		name  string
		edit  func(*botclient.BrainConfig, *botclient.UserInfo)
		sight []botclient.Event
		after []botclient.Event
		yes   bool
	}{
		{name: "everything passes", yes: true},
		{name: "twenty minutes before the window's end", edit: func(c *botclient.BrainConfig, _ *botclient.UserInfo) {
			c.Persona.Olympiad.Start, c.Persona.Olympiad.Period = 6*time.Hour, 6*time.Hour+20*time.Minute
		}, yes: true},
		{name: "eight minutes before the window's end", edit: func(c *botclient.BrainConfig, _ *botclient.UserInfo) {
			c.Persona.Olympiad.Start, c.Persona.Olympiad.Period = 6*time.Hour, 6*time.Hour+8*time.Minute
		}},
		{name: "outside the window", edit: func(c *botclient.BrainConfig, _ *botclient.UserInfo) {
			c.Persona.Olympiad.Start = 18 * time.Hour
		}},
		{name: "the mode off", edit: func(c *botclient.BrainConfig, _ *botclient.UserInfo) { c.Persona.PvP.Olympiad = false }},
		{name: "a third profession refused by the policy", edit: func(c *botclient.BrainConfig, _ *botclient.UserInfo) {
			c.Persona.Olympiad.ThirdClass = false
		}},
		{name: "not a noble", edit: func(_ *botclient.BrainConfig, u *botclient.UserInfo) { u.Noble = false }},
		{name: "a second profession", edit: func(_ *botclient.BrainConfig, u *botclient.UserInfo) { u.ClassID, u.BaseClass = bishop, bishop }},
		{name: "on a subclass", edit: func(_ *botclient.BrainConfig, u *botclient.UserInfo) { u.BaseClass = 90 }},
		{name: "overweight", edit: func(_ *botclient.BrainConfig, u *botclient.UserInfo) { u.Load, u.MaxLoad = 95, 100 }},
		{name: "an inventory 80 percent full", edit: func(_ *botclient.BrainConfig, u *botclient.UserInfo) { u.InvLimit = 1 }, after: []botclient.Event{itemGained(0x30000001, 57, 5)}},
		{name: "in a party", after: []botclient.Event{
			botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}},
		}, sight: []botclient.Event{leader}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, self := olySpecConfig(), olySpecSelf()
			if tt.edit != nil {
				tt.edit(&cfg, &self)
			}
			l := olySpecEnter(t, cfg, self, tt.sight...)
			l.feed(tt.after...)
			n := l.olySpecRuleFrames(time.Minute, "olympiad entry")
			if (n > 0) != tt.yes {
				t.Fatalf("%d frames of olympiad entry, want registration = %v", n, tt.yes)
			}
		})
	}
}

// The drawn opponent of the match specs, named as a bot (D38 lets the bot
// fight it all the same: the server drew it).
const olySpecFoeName = "FoeBot"

var olySpecFoe = botclient.CharInfo{ObjectID: olySpecFoeID, Name: olySpecFoeName, Pos: botclient.Point{X: 300}, RunSpeed: 100, Running: true}

// olySpecCalled is a bot of cfg that was called to a stadium and entered it:
// 1492, the stadium's mode and the zone's message, the foe in sight.
func olySpecCalled(t *testing.T, cfg botclient.BrainConfig) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), olySpecFoe)
	s.feed(botclient.SystemMessage{ID: olySpecStadiumIn30, Number: 30},
		botclient.ExOlympiadMode{Mode: botwire.OlympiadModeSide1},
		botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone})
	return s
}

// olySpecStarts plays the start of the fight: both competitors' match windows,
// then 1496.
func (s *spec) olySpecStarts() {
	s.t.Helper()
	s.feed(botclient.ExOlympiadUserInfo{Side: 1, ObjectID: selfID, Name: "bot1", ClassID: olySpecCardinal},
		botclient.ExOlympiadUserInfo{Side: 2, ObjectID: olySpecFoeID, Name: olySpecFoeName, ClassID: 92},
		botclient.SystemMessage{ID: olySpecGameStarted})
}

// olySpecGoalConfig is olySpecConfig with a goal that writes an emote, the
// frame a hold of the rules keeps off.
func olySpecGoalConfig() botclient.BrainConfig {
	cfg := olySpecConfig()
	cfg.Persona.Goal = botclient.GoalEmote(waveEmote)
	return cfg
}

// Features: olympiad, pvp.
//
// In a match the bot attacks nobody before 1496 and, from it, its drawn
// opponent with the rule olympiad: it selects it, then attacks. It does not
// flee at low HP, and fights no other player, a flagged one hitting it
// included, while the same player is fought back outside a match.
func TestSpecOlympiadFightsTheDrawnOpponent(t *testing.T) {
	cfg := olySpecConfig()
	cfg.Persona.PvP.FightFlagged = true
	s := olySpecCalled(t, cfg)
	other := botclient.CharInfo{ObjectID: strangerID, Name: strangerName, Pos: botclient.Point{X: 100}, PvPFlag: 1, RunSpeed: 100, Running: true}
	s.feed(other)
	s.feed(hitsFrom(strangerID, 100, 5, 90)...)
	if got := s.framesFor(20 * time.Second); duelSpecAttacksOn(got, olySpecFoeID) || duelSpecAttacksOn(got, strangerID) {
		t.Fatal("clicked a player before the fight began")
	}
	s.olySpecStarts()
	s.want(5*time.Second, "olympiad", attack(olySpecFoeID))
	s.feed(botclient.MyTargetSelected{ObjectID: olySpecFoeID})
	s.want(5*time.Second, "olympiad", attack(olySpecFoeID))
	s.feed(vitals(5, 100))
	// The rule olympiad plays the fight, its own steps included, and no other
	// rule writes (the critical rule's drink and flight, the guard's stop).
	frames := s.played(20 * time.Second)
	if len(frames) == 0 {
		t.Fatal("no frame in the match")
	}
	for _, f := range frames {
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			t.Fatal(err)
		}
		if a, ok := p.(botwire.ClientAction); ok && a.ObjectID == strangerID {
			t.Fatal("fought the flagged player that hit it, in a match")
		}
		if f.Rule != "olympiad" && f.Rule != "" {
			t.Fatalf("frame %#v of rule %q at 5 HP in a match, want only the fight", p, f.Rule)
		}
	}
}

// Features: olympiad, pvp.
//
// Outside a match the same flagged player that hits the bot is fought back.
func TestSpecOlympiadControlFlaggedAttackerOutsideAMatch(t *testing.T) {
	cfg := olySpecConfig()
	cfg.Persona.PvP.FightFlagged = true
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0))
	other := botclient.CharInfo{ObjectID: strangerID, Name: strangerName, Pos: botclient.Point{X: 100}, PvPFlag: 1, RunSpeed: 100, Running: true}
	s.feed(other)
	s.feed(hitsFrom(strangerID, 100, 5, 90)...)
	s.want(5*time.Second, "attacked", attack(strangerID))
}

// Features: olympiad.
//
// The match holds the rules below it (a goal writes nothing) from the call to
// ExOlympiadMatchEnd, and the result alone (1497, the mode back to none)
// stops the fighting but not the hold: the persona resumes at the match's end.
func TestSpecOlympiadHoldsUntilTheMatchEnds(t *testing.T) {
	s := olySpecCalled(t, olySpecGoalConfig())
	s.olySpecStarts()
	s.want(5*time.Second, "olympiad", attack(olySpecFoeID))
	s.feed(botclient.MyTargetSelected{ObjectID: olySpecFoeID})
	if got := s.rulesFor(2 * time.Minute); got["goal"] != 0 {
		t.Fatalf("frames %v in the match, want no goal", got)
	}
	s.feed(botclient.SystemMessage{ID: olySpecWonTheGame, Text: [2]string{"bot1"}}, botclient.ExOlympiadMode{})
	got := s.rulesFor(2 * time.Minute)
	if got["goal"] != 0 || got["olympiad"] != 0 {
		t.Fatalf("frames %v after the result, want the hold with no fight", got)
	}
	s.feed(botclient.ExOlympiadMatchEnd{})
	if got := s.rulesFor(2 * time.Minute); got["goal"] == 0 {
		t.Fatalf("frames %v after the match's end, want the goal back", got)
	}
}

// Features: olympiad.
//
// A call to a stadium that no stadium follows (the opponent's game ended or
// the opponent unfit), and a match whose end the server never sent, do not
// hold the bot for ever: the call lapses after two minutes, the unfit
// opponent's release is at once, the match after a quarter of an hour.
func TestSpecOlympiadStaleCallLapses(t *testing.T) {
	for _, tt := range []struct {
		name string
		evs  []botclient.Event
		// heldFor is how long the hold lasts at least, freeAfter the bound
		// by which it is over, 0 for released at once.
		heldFor, freeAfter time.Duration
	}{
		{"a call with no stadium", []botclient.Event{botclient.SystemMessage{ID: olySpecStadiumIn30, Number: 30}}, time.Minute, 3 * time.Minute},
		{"the opponent unfit before the stadium", []botclient.Event{botclient.SystemMessage{ID: olySpecStadiumIn30, Number: 30}, botclient.SystemMessage{ID: 1494}}, 0, time.Minute},
		{"a match whose end was lost", []botclient.Event{
			botclient.SystemMessage{ID: olySpecStadiumIn30, Number: 30}, botclient.ExOlympiadMode{Mode: botwire.OlympiadModeSide1},
		}, 14 * time.Minute, 17 * time.Minute},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, olySpecGoalConfig())
			s.enter(me(0, 20, 0))
			s.feed(tt.evs...)
			if tt.heldFor > 0 {
				if got := s.rulesFor(tt.heldFor); got["goal"] != 0 {
					t.Fatalf("frames %v within %s of the call, want the hold", got, tt.heldFor)
				}
			}
			if got := s.rulesFor(tt.freeAfter - tt.heldFor); got["goal"] == 0 {
				t.Fatalf("frames %v by %s, want the persona back", got, tt.freeAfter)
			}
		})
	}
}

// Features: olympiad.
//
// The stadium's strip turns the bot's automatic shots off; the rule shots
// turns them on again (once its retry gap since the last request is over),
// which it does for no other server's turning them off.
func TestSpecOlympiadShotsBackOn(t *testing.T) {
	for _, tt := range []struct {
		name  string
		stage bool
	}{
		{"turned off by the stadium's strip", true},
		{"turned off outside a match", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := olySpecConfig()
			cfg.Persona.AutoShots = true
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0))
			s.feed(armedWith(true, 500))
			on := botwire.ClientRequestAutoSoulShot{TemplateID: soulshot, Enable: true}
			s.want(5*time.Second, "shots", on)
			s.feed(botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: true})
			if tt.stage {
				s.feed(botclient.SystemMessage{ID: olySpecStadiumIn30, Number: 30}, botclient.ExOlympiadMode{Mode: botwire.OlympiadModeSide1})
			}
			s.feed(botclient.ExAutoSoulShot{TemplateID: soulshot})
			if !tt.stage {
				if got := countFrames[botwire.ClientRequestAutoSoulShot](s.framesFor(2 * time.Minute)); got != 0 {
					t.Fatalf("%d auto use requests, want none", got)
				}
				return
			}
			s.want(time.Minute, "shots", on)
		})
	}
}
