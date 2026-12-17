package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the Newbie Guide errand (rule "newbie"): once per level of the
// persona's window the bot talks to a guide and sends the link that asks for
// the newbie buffs; the server casts them, and the bot never sees the answer.

// The guides the specs meet: templates 30598 and 30599 are Newbie Guides of
// the persona's list (data/html/script/feature/NewbieHelper), 30009 a
// villager whose page has no buff link.
const (
	guideTemplate  int32 = 30598
	guide2Template int32 = 30599
	otherTemplate  int32 = 30009
	guideID        int32 = 0x20000030
	guide2ID       int32 = 0x20000031
)

// supportMagicLink is the guide's buff link: the one link that is no
// "npc_<object id>_" bypass.
var supportMagicLink = botwire.ClientRequestBypassToServer{Command: "Quest NewbieHelper SupportMagic"}

// guideAt is a guide of template npc, object obj, standing at (x, 0).
func guideAt(obj, npc, x int32) botclient.NPCInfo {
	return botclient.NPCInfo{ObjectID: obj, NPCID: npc, Pos: botclient.Point{X: x}}
}

// guidePageOf is the guide's first page for the object obj (reduced to two of
// its links).
func guidePageOf(obj int32) botclient.NpcHtmlMessage {
	return botclient.NpcHtmlMessage{ObjectID: obj, HTML: `<html><body>Newbie Guide:<br>` +
		`<a action="bypass -h Quest NewbieHelper NewbieToken">Teleport with a token</a><br>` +
		`<a action="bypass -h Quest NewbieHelper SupportMagic">Receive help</a></body></html>`}
}

// newbieConfig is a bot with the persona's Newbie window of 8-24 and the
// ground its walks take, with no trainer to compete for its time.
func newbieConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	return cfg
}

// newbieFrames counts the frames of rule "newbie" among sent.
func newbieFrames(sent []botclient.Sent) int {
	n := 0
	for _, f := range sent {
		if f.Rule == "newbie" {
			n++
		}
	}
	return n
}

// atGuidePage is a bot of self that clicked the guide 200 from it and
// talked to it: the guide's page is awaited.
func atGuidePage(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, more ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{self, guideAt(guideID, guideTemplate, 200)}, more...)...)
	s.want(10*time.Second, "newbie", botwire.ClientAction{ObjectID: guideID})
	s.feed(botclient.MyTargetSelected{ObjectID: guideID})
	s.want(10*time.Second, "newbie", botwire.ClientAction{ObjectID: guideID})
	return s
}

// Features: newbie.
//
// A level 8 bot clicks the guide, talks to it and sends the buff link of its
// page; the visit is over with the link, the answer not being waited for, and
// the level is not asked again. At the next level it asks once more.
func TestSpecNewbieBuffs(t *testing.T) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg := newbieConfig(t)
	cfg.Metrics = reg.NewBot()
	s := atGuidePage(t, cfg, me(0, 8, 0))
	s.feed(guidePageOf(guideID))
	s.want(10*time.Second, "newbie", supportMagicLink)
	if n := newbieFrames(s.played(30 * time.Minute)); n != 0 {
		t.Fatalf("%d frames after the buff link at the same level, want none", n)
	}
	s.feed(me(0, 9, 0))
	// The guide is still the bot's target: the next visit talks at once.
	s.want(10*time.Second, "newbie", botwire.ClientAction{ObjectID: guideID})
	s.feed(guidePageOf(guideID))
	s.want(10*time.Second, "newbie", supportMagicLink)
	for key, n := range reg.Collect(s.now).ErrandGiveUps {
		if n != 0 {
			t.Fatalf("give-up %s = %d, want none", key, n)
		}
	}
}

// Features: newbie.
//
// A page of another NPC is not the guide's: the buff link goes out for the
// page of the guide the bot talked to only.
func TestSpecNewbieIgnoresOtherPages(t *testing.T) {
	s := atGuidePage(t, newbieConfig(t), me(0, 8, 0))
	s.feed(guidePageOf(guide2ID))
	if n := newbieFrames(s.played(3 * time.Second)); n != 0 {
		t.Fatalf("%d frames on another NPC's page, want none", n)
	}
	s.feed(guidePageOf(guideID))
	s.want(10*time.Second, "newbie", supportMagicLink)
}

// Features: newbie.
//
// The bot asks only at the levels of the persona's window, MinLevel to
// MaxLevel, and MaxLevel 0 never asks.
func TestSpecNewbieWindow(t *testing.T) {
	tests := []struct {
		name     string
		level    int32
		min, max int32
		want     bool
	}{
		{name: "below the window", level: 7, min: 8, max: 24},
		{name: "first level of the window", level: 8, min: 8, max: 24, want: true},
		{name: "last level of the window", level: 24, min: 8, max: 24, want: true},
		{name: "above the window", level: 25, min: 8, max: 24},
		{name: "persona's own window", level: 30, min: 28, max: 32, want: true},
		{name: "never asks", level: 10, min: 8, max: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := newbieConfig(t)
			cfg.Persona.Newbie.MinLevel, cfg.Persona.Newbie.MaxLevel = tc.min, tc.max
			s := newSpec(t, cfg)
			s.enter(me(0, tc.level, 0), guideAt(guideID, guideTemplate, 200))
			if got := newbieFrames(s.played(30*time.Second)) > 0; got != tc.want {
				t.Fatalf("visits the guide = %v, want %v", got, tc.want)
			}
		})
	}
}

// Features: newbie.
//
// A guide out of sight is walked to at its spawn on the travel map when it
// lies within the persona's reach; one in sight is asked from anywhere. A
// bot with no map walks nowhere, and a villager of another template is no
// guide.
func TestSpecNewbieSpawnWalk(t *testing.T) {
	tests := []struct {
		name  string
		reach int32
		spawn int32 // template spawned at (5000, 0)
		sight *botclient.NPCInfo
		noMap bool
		want  bool
	}{
		{name: "spawn in reach", reach: 8000, spawn: guideTemplate, want: true},
		{name: "spawn beyond reach", reach: 4999, spawn: guideTemplate},
		{name: "no travel map", reach: 8000, spawn: guideTemplate, noMap: true},
		{name: "a villager's spawn", reach: 8000, spawn: otherTemplate},
		{name: "a guide in sight beyond reach", reach: 1, noMap: true, sight: &botclient.NPCInfo{ObjectID: guideID, NPCID: guideTemplate, Pos: botclient.Point{X: 5000}}, want: true},
		{name: "a villager in sight", reach: 8000, noMap: true, sight: &botclient.NPCInfo{ObjectID: guideID, NPCID: otherTemplate, Pos: botclient.Point{X: 200}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := newbieConfig(t)
			cfg.Persona.Newbie.Reach = tc.reach
			if !tc.noMap {
				cfg.Travel = spawnMap(map[int32]botclient.Point{tc.spawn: {X: 5000}})
			}
			s := newSpec(t, cfg)
			burst := []botclient.Event{me(0, 10, 0)}
			if tc.sight != nil {
				burst = append(burst, *tc.sight)
			}
			s.enter(burst...)
			if got := newbieFrames(s.played(30*time.Second)) > 0; got != tc.want {
				t.Fatalf("goes to the guide = %v, want %v", got, tc.want)
			}
		})
	}
}

// Features: newbie.
//
// The bot walks to the guide's spawn, sees the guide come into sight on its
// way, and clicks, talks and asks it there.
func TestSpecNewbieWalksToGuide(t *testing.T) {
	cfg := newbieConfig(t)
	cfg.Travel = spawnMap(map[int32]botclient.Point{guideTemplate: {X: 5000}})
	s := newSpec(t, cfg)
	s.enter(me(0, 10, 0))
	rule, p := s.next(10 * time.Second)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "newbie" || !ok {
		t.Fatalf("frame = rule %q %#v, want a leg toward the guide's spawn", rule, p)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 4800}}, guideAt(guideID, guideTemplate, 5000))
	click := botwire.ClientAction{ObjectID: guideID, Origin: botwire.Point{X: 4800}}
	s.want(10*time.Second, "newbie", click)
	s.feed(botclient.MyTargetSelected{ObjectID: guideID})
	s.want(10*time.Second, "newbie", click)
	s.feed(guidePageOf(guideID))
	s.want(10*time.Second, "newbie", supportMagicLink)
}

// Features: newbie.
//
// A guide whose page has no buff link is left alone for VisitShunFor and
// counted as given up; another guide of the list in sight is asked at once.
func TestSpecNewbieShunsGuide(t *testing.T) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg := newbieConfig(t)
	cfg.Metrics = reg.NewBot()
	s := atGuidePage(t, cfg, me(0, 10, 0), guideAt(guide2ID, guide2Template, 250))
	s.feed(botclient.NpcHtmlMessage{ObjectID: guideID, HTML: "<html><body>Not for you.</body></html>"})
	s.want(10*time.Second, "newbie", botwire.ClientAction{ObjectID: guide2ID})
	s.feed(botclient.MyTargetSelected{ObjectID: guide2ID})
	s.want(10*time.Second, "newbie", botwire.ClientAction{ObjectID: guide2ID})
	s.feed(botclient.NpcHtmlMessage{ObjectID: guide2ID, HTML: "<html><body>Not for you either.</body></html>"})
	if n := newbieFrames(s.played(botclient.VisitShunFor - time.Minute)); n != 0 {
		t.Fatalf("%d frames while both guides are left alone, want none", n)
	}
	if got := giveUps(reg, s, "newbie/page/no_link"); got != 2 {
		t.Fatalf("pages given up = %d, want 2", got)
	}
	if n := newbieFrames(s.played(2 * time.Minute)); n == 0 {
		t.Fatal("no new visit once the time was over")
	}
}

// Features: newbie.
//
// A guide that is not at its spawn is given up on as well: nobody there once
// the bot has looked a while, and the guide is left alone.
func TestSpecNewbieNotAtSpawn(t *testing.T) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg := newbieConfig(t)
	cfg.Travel = spawnMap(map[int32]botclient.Point{guideTemplate: {X: 5000}})
	cfg.Metrics = reg.NewBot()
	s := newSpec(t, cfg)
	s.enter(me(0, 10, 0))
	s.next(10 * time.Second)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 4800}})
	if n := newbieFrames(s.played(time.Minute)); n != 0 {
		t.Fatalf("%d frames after nobody was found, want none", n)
	}
	if got := giveUps(reg, s, "newbie/talk/not_at_spawn"); got != 1 {
		t.Fatalf("not-at-spawn give-ups = %d, want 1", got)
	}
	if n := newbieFrames(s.played(botclient.VisitShunFor - 3*time.Minute)); n != 0 {
		t.Fatalf("%d frames while the guide is left alone, want none", n)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{}})
	if n := newbieFrames(s.played(5 * time.Minute)); n == 0 {
		t.Fatal("no walk to the guide once the wait was over")
	}
}

// Features: newbie.
//
// The errand is held in combat, for a bot with karma, and without the feature
// in the persona's set.
func TestSpecNewbieHolds(t *testing.T) {
	tests := []struct {
		name string
		cfg  func(cfg botclient.BrainConfig) botclient.BrainConfig
		self func(u *botclient.UserInfo)
		more []botclient.Event
	}{
		{name: "in combat", more: attacked(90)},
		{name: "with karma", self: func(u *botclient.UserInfo) { u.Karma = 100 }},
		{name: "feature out of the set", cfg: func(cfg botclient.BrainConfig) botclient.BrainConfig {
			return without(cfg, botclient.FeatureNewbieGuide)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := newbieConfig(t)
			if tc.cfg != nil {
				cfg = tc.cfg(cfg)
			}
			self := me(0, 10, 0)
			if tc.self != nil {
				tc.self(&self)
			}
			s := newSpec(t, cfg)
			s.skipsUndecoded = true
			s.enter(append([]botclient.Event{self, guideAt(guideID, guideTemplate, 200)}, tc.more...)...)
			if n := newbieFrames(s.played(30 * time.Second)); n != 0 {
				t.Fatalf("%d frames of the visit, want none", n)
			}
		})
	}
}
