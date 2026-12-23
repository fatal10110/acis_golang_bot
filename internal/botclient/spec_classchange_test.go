package botclient_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the class change errand (rule "classchange", D15): the bot
// walks to a class master when the build's next profession is due at its
// level, talks to it, follows the tier's menu link and the menu's
// change_class link, and takes noblesse where it plays Olympiad.

// Classes the specs play, by id (data/xml/classes).
const (
	classBishop   int32 = 16
	classCardinal int32 = 97
)

// The class master and Roy the Cat, as the live server shows them in
// NPCInfo (#343): the master borrows Roy's template 31228 and is told apart
// by its server-side name.
const (
	classMasterID int32 = 0x20000050
	royID         int32 = 0x20000051
	royTemplate   int32 = 31228
)

// masterAt is the class master standing at (x, 0).
func masterAt(x int32) botclient.NPCInfo {
	return botclient.NPCInfo{ObjectID: classMasterID, NPCID: royTemplate, Name: "Hasha", Title: "Class Manager", Pos: botclient.Point{X: x}}
}

// classMasterPage is the master's first page (data/html/mods/classmaster/
// 50000.htm).
var classMasterPage = botclient.NpcHtmlMessage{ObjectID: classMasterID, HTML: `<html><body>Class Manager:<br>How may I assist you?<br><center>` +
	`<a action="bypass -h npc_` + strconv.Itoa(int(classMasterID)) + `_1stClass">Complete the first class transfer</a><br>` +
	`<a action="bypass -h npc_` + strconv.Itoa(int(classMasterID)) + `_2ndClass">Complete the second class transfer</a><br>` +
	`<a action="bypass -h npc_` + strconv.Itoa(int(classMasterID)) + `_3rdClass">Complete the third class transfer</a><br>` +
	`<a action="bypass -h npc_` + strconv.Itoa(int(classMasterID)) + `_become_noble">Become noble</a><br>` +
	`<a action="bypass -h npc_` + strconv.Itoa(int(classMasterID)) + `_learn_skills">Learn all skills</a></center></body></html>`}

// classMenuPage is the master's menu (classmaster/dialog.go MenuPage) with a
// change_class link per class.
func classMenuPage(classes ...int32) botclient.NpcHtmlMessage {
	html := `<html><body>Class Manager:<br>`
	for _, c := range classes {
		html += `<a action="bypass -h npc_` + strconv.Itoa(int(classMasterID)) + `_change_class ` + strconv.Itoa(int(c)) + `">Class</a><br>`
	}
	return botclient.NpcHtmlMessage{ObjectID: classMasterID, HTML: html + `</body></html>`}
}

// masterBypass is the bypass of the master's link cmd.
func masterBypass(cmd string) botwire.ClientRequestBypassToServer {
	return botwire.ClientRequestBypassToServer{Command: "npc_" + strconv.Itoa(int(classMasterID)) + "_" + cmd}
}

// classConfig is the trainer's configuration with the Newbie Guide out of
// the way, on the ground the walks of these specs take.
func classConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := trainerConfig()
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Nav = botclient.FixtureNav(t)
	return cfg
}

// spawnMap is a travel map whose only knowledge is where the NPCs of
// templates stand at their spawns (one position each).
func spawnMap(spawns map[int32]botclient.Point) *botclient.TravelMap {
	var list []datapack.Spawn
	for id, at := range spawns {
		list = append(list, datapack.Spawn{NPCID: id, Positions: []datapack.Position{{X: at.X, Y: at.Y}}})
	}
	return botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "town", Spawns: list}}},
		Restarts:  &restart.Table{},
	}, botclient.SupplyConfig{})
}

// atMasterPage is a bot of self that clicked the class master in sight, 200
// from it, and talked to it: the master's page is awaited.
func atMasterPage(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, more ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{self, masterAt(200)}, more...)...)
	s.want(10*time.Second, "classchange", botwire.ClientAction{ObjectID: classMasterID})
	s.feed(botclient.MyTargetSelected{ObjectID: classMasterID})
	s.want(10*time.Second, "classchange", botwire.ClientAction{ObjectID: classMasterID})
	return s
}

// asksMenu is the first transfer's menu asked of the master's first page.
func (s *spec) asksMenu() {
	s.t.Helper()
	s.feed(classMasterPage)
	s.want(10*time.Second, "classchange", masterBypass("1stClass"))
}

// giveUps is the give-ups of key reg counted by s's clock.
func giveUps(reg *botmetrics.Registry, s *spec, key string) uint64 {
	return reg.Collect(s.now).ErrandGiveUps[key]
}

// classFrames counts the frames of rule "classchange" among sent.
func classFrames(sent []botclient.Sent) int {
	n := 0
	for _, f := range sent {
		if f.Rule == "classchange" {
			n++
		}
	}
	return n
}

// Features: classchange, training.
//
// A level 20 human mystic clicks the master, talks to it, asks for the first
// transfer's menu on its first page and for the build's Cleric on the menu.
// The new class in UserInfo ends the visit, and the trainer is visited at
// once: the new class learns its own skills there.
func TestSpecClassChangeTransfer(t *testing.T) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg := classConfig(t)
	cfg.Metrics = reg.NewBot()
	s := atMasterPage(t, cfg, me(botclient.ClassHumanMystic, 20, 200), trainerInSight)
	s.asksMenu()
	s.feed(classMenuPage(11, botclient.ClassCleric))
	s.want(10*time.Second, "classchange", masterBypass("change_class "+strconv.Itoa(int(botclient.ClassCleric))))
	// The server answers within the time it is waited for: no give-up.
	if sent := s.played(3 * time.Second); len(sent) != 0 {
		t.Fatalf("%d frames while the transfer was awaited, the first of rule %q", len(sent), sent[0].Rule)
	}
	s.feed(me(botclient.ClassCleric, 20, 200))
	s.want(2*time.Second, "train", botwire.ClientAction{ObjectID: trainerID})
	if n := classFrames(s.played(10 * time.Minute)); n != 0 {
		t.Fatalf("%d frames of the visit after the class changed, want none", n)
	}
	for key, n := range reg.Collect(s.now).ErrandGiveUps {
		if n != 0 && strings.HasPrefix(key, "class/") {
			t.Fatalf("give-up %s = %d, want none", key, n)
		}
	}
}

// Features: classchange.
//
// A bot talks to the master only when its build's next profession is due:
// the first at level 20 from a base class, the second at 40 from a first
// profession, and none for a class the build has no profession after. A
// build table of the persona replaces the build's professions.
func TestSpecClassChangeDue(t *testing.T) {
	tests := []struct {
		name         string
		class, level int32
		builds       map[int32]int32
		want         bool
	}{
		{name: "base class below 20", class: botclient.ClassHumanMystic, level: 19},
		{name: "base class at 20", class: botclient.ClassHumanMystic, level: 20, want: true},
		{name: "a fighter past 20", class: 0, level: 27, want: true},
		{name: "first profession below 40", class: botclient.ClassCleric, level: 39},
		{name: "first profession at 40", class: botclient.ClassCleric, level: 40, want: true},
		{name: "second profession, none after", class: classBishop, level: 76},
		{name: "the persona's table has no entry", class: botclient.ClassHumanMystic, level: 20, builds: map[int32]int32{botclient.ClassCleric: classBishop}},
		{name: "the persona's table, its entry", class: botclient.ClassCleric, level: 40, builds: map[int32]int32{botclient.ClassCleric: classBishop}, want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := classConfig(t)
			cfg.Persona.ClassChange.Builds = tc.builds
			s := newSpec(t, cfg)
			s.enter(me(tc.class, tc.level, 0), masterAt(200))
			if got := classFrames(s.played(30*time.Second)) > 0; got != tc.want {
				t.Fatalf("visits the master = %v, want %v", got, tc.want)
			}
		})
	}
}

// Features: classchange.
//
// A table's entry of the persona names the class taken: the master's menu
// offers two, and the bot asks for the one its table maps its class to.
func TestSpecClassChangePersonaTable(t *testing.T) {
	cfg := classConfig(t)
	cfg.Persona.ClassChange.Builds = map[int32]int32{botclient.ClassCleric: classBishop}
	s := atMasterPage(t, cfg, me(botclient.ClassCleric, 40, 0))
	s.feed(classMasterPage)
	s.want(10*time.Second, "classchange", masterBypass("2ndClass"))
	s.feed(classMenuPage(botclient.ClassCleric, classBishop, 17))
	s.want(10*time.Second, "classchange", masterBypass("change_class "+strconv.Itoa(int(classBishop))))
}

// Features: classchange.
//
// The master stands where the travel map spawns it: out of sight, the bot
// walks toward the spawn, and a master in sight on its way is clicked. A
// spawn beyond the persona's reach, or no travel map, is no visit; a master
// in sight is visited from any distance.
func TestSpecClassChangeSpawnWalk(t *testing.T) {
	spawn := botclient.Point{X: 5000}
	tests := []struct {
		name  string
		reach int32
		sight bool
		noMap bool
		want  bool
	}{
		{name: "spawn in reach", reach: 8000, want: true},
		{name: "spawn beyond reach", reach: 4999},
		{name: "no travel map", reach: 8000, noMap: true},
		{name: "master in sight beyond reach", reach: 1, sight: true, noMap: true, want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := classConfig(t)
			cfg.Travel = spawnMap(map[int32]botclient.Point{botclient.ClassMaster: spawn})
			if tc.noMap {
				cfg.Travel = nil
			}
			cfg.Persona.ClassChange.Reach = tc.reach
			s := newSpec(t, cfg)
			burst := []botclient.Event{me(botclient.ClassHumanMystic, 20, 0)}
			if tc.sight {
				burst = append(burst, masterAt(5000))
			}
			s.enter(burst...)
			var walked bool
			for _, f := range s.played(30 * time.Second) {
				p, _ := botwire.DecodeClientPacket(f.Frame)
				if _, ok := p.(botwire.ClientMoveBackwardToLocation); ok && f.Rule == "classchange" {
					walked = true
				}
			}
			if walked != tc.want {
				t.Fatalf("walks toward the master = %v, want %v", walked, tc.want)
			}
		})
	}
}

// Features: classchange.
//
// Roy the Cat shares the master's template 31228 and has no server-side
// name: the bot never talks to him, and with the master's spawn on the map it
// walks there instead.
func TestSpecClassChangeNotRoy(t *testing.T) {
	cfg := classConfig(t)
	cfg.Travel = spawnMap(map[int32]botclient.Point{botclient.ClassMaster: {X: 5000}})
	s := newSpec(t, cfg)
	s.enter(me(botclient.ClassHumanMystic, 20, 0), botclient.NPCInfo{ObjectID: royID, NPCID: royTemplate, Pos: botclient.Point{X: 200}})
	rule, p := s.next(10 * time.Second)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "classchange" || !ok {
		t.Fatalf("frame = rule %q %#v, want a leg toward the master's spawn", rule, p)
	}
	for _, f := range s.played(time.Minute) {
		if p, _ := botwire.DecodeClientPacket(f.Frame); p == botwire.ClientPacket(botwire.ClientAction{ObjectID: royID}) {
			t.Fatal("the bot clicked Roy the Cat")
		}
	}
}

// Features: classchange.
//
// A master that is not at its spawn is given up on: the bot walks to the
// spawn, finds nobody there once it has looked a while, and leaves the
// masters alone for VisitShunFor; then it walks again.
func TestSpecClassChangeNotAtSpawn(t *testing.T) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg := classConfig(t)
	cfg.Travel = spawnMap(map[int32]botclient.Point{botclient.ClassMaster: {X: 5000}})
	cfg.Metrics = reg.NewBot()
	s := newSpec(t, cfg)
	s.enter(me(botclient.ClassHumanMystic, 20, 0))
	rule, p := s.next(10 * time.Second)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "classchange" || !ok {
		t.Fatalf("frame = rule %q %#v, want a leg toward the spawn", rule, p)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 4800}})
	if n := classFrames(s.played(time.Minute)); n != 0 {
		t.Fatalf("%d frames after the bot found nobody at the spawn, want none", n)
	}
	if got := giveUps(reg, s, "class/talk/not_at_spawn"); got != 1 {
		t.Fatalf("not-at-spawn give-ups = %d, want 1", got)
	}
	if n := classFrames(s.played(botclient.VisitShunFor - 3*time.Minute)); n != 0 {
		t.Fatalf("%d frames while the masters are left alone, want none", n)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{}})
	if n := classFrames(s.played(5 * time.Minute)); n == 0 {
		t.Fatal("no walk to the master once the wait was over")
	}
}

// Features: classchange.
//
// A visit that changes nothing leaves the masters alone for VisitShunFor and
// counts the give-up under the step that failed: a transfer the server
// refuses in silence, a menu without the build's profession, a page with
// neither link, and the first page again where the menu was expected.
func TestSpecClassChangeBackOff(t *testing.T) {
	tests := []struct {
		name string
		key  string
		play func(s *spec)
	}{
		{name: "refused in silence", key: "class/link/unanswered", play: func(s *spec) {
			s.asksMenu()
			s.feed(classMenuPage(11, botclient.ClassCleric))
			s.want(10*time.Second, "classchange", masterBypass("change_class 15"))
		}},
		{name: "a menu without the build's profession", key: "class/page/no_link", play: func(s *spec) {
			s.asksMenu()
			s.feed(classMenuPage(11))
		}},
		{name: "a page with neither link", key: "class/page/no_link", play: func(s *spec) {
			s.feed(botclient.NpcHtmlMessage{ObjectID: classMasterID, HTML: "<html><body>Come back at level 40.</body></html>"})
		}},
		{name: "the first page where the menu was expected", key: "class/page/no_link", play: func(s *spec) {
			s.asksMenu()
			s.feed(classMasterPage)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
			cfg := classConfig(t)
			cfg.Metrics = reg.NewBot()
			s := atMasterPage(t, cfg, me(botclient.ClassHumanMystic, 20, 0))
			tc.play(s)
			// Past the wait for an answer, short of the time the masters are
			// left alone.
			if n := classFrames(s.played(botclient.VisitShunFor - time.Minute)); n != 0 {
				t.Fatalf("%d frames within the time the masters are left alone, want none", n)
			}
			if got := giveUps(reg, s, tc.key); got != 1 {
				t.Fatalf("give-ups of %s = %d, want 1", tc.key, got)
			}
			if n := classFrames(s.played(2 * time.Minute)); n == 0 {
				t.Fatal("no new visit once the time was over")
			}
		})
	}
}

// Features: classchange.
//
// The wait after a visit that changed nothing holds for the class it was
// taken at: a new class (a GM's //set class) has its own links, and is visited
// at once.
func TestSpecClassChangeBackOffEndsWithNewClass(t *testing.T) {
	s := atMasterPage(t, classConfig(t), me(botclient.ClassHumanMystic, 20, 0))
	s.feed(botclient.NpcHtmlMessage{ObjectID: classMasterID, HTML: "<html><body>Nothing for you.</body></html>"})
	if n := classFrames(s.played(time.Minute)); n != 0 {
		t.Fatalf("%d frames after the give-up, want none", n)
	}
	s.feed(me(0, 20, 0))
	rule, p := s.next(10 * time.Second)
	if rule != "classchange" {
		t.Fatalf("frame = rule %q %#v, want the master visited again", rule, p)
	}
}

// Features: classchange.
//
// The master's page is waited for after each click and each link: nothing is
// sent over the bypass gate's spacing while it is awaited, and a click that
// got no page is made again.
func TestSpecClassChangeWaitsForPages(t *testing.T) {
	s := atMasterPage(t, classConfig(t), me(botclient.ClassHumanMystic, 20, 0))
	if sent := s.played(10 * time.Second); len(sent) != 0 {
		t.Fatalf("%d frames while the page was awaited, the first of rule %q", len(sent), sent[0].Rule)
	}
	s.want(30*time.Second, "classchange", botwire.ClientAction{ObjectID: classMasterID})
}

// Features: classchange, olympiad.
//
// A bot that plays Olympiad and is not noble asks the master for noblesse
// before anything else, once: the page that answers has no link, so a visit
// with no profession due is over.
func TestSpecClassChangeNoble(t *testing.T) {
	cfg := classConfig(t)
	cfg.Persona.PvP.Olympiad = true
	cfg.Persona.ClassChange.Builds = map[int32]int32{}
	s := atMasterPage(t, cfg, me(botclient.ClassHumanMystic, 76, 0))
	s.feed(classMasterPage)
	s.want(10*time.Second, "classchange", masterBypass("become_noble"))
	s.feed(botclient.NpcHtmlMessage{ObjectID: classMasterID, HTML: "<html><body>You are noble now.</body></html>"})
	if n := classFrames(s.played(30 * time.Minute)); n != 0 {
		t.Fatalf("%d frames after noblesse, want none", n)
	}
}

// Features: classchange, olympiad.
//
// Noblesse comes before the profession: after the become_noble page, a bot
// with a profession due talks to the master again and goes on to the
// transfer.
func TestSpecClassChangeNobleBeforeProfession(t *testing.T) {
	cfg := classConfig(t)
	cfg.Persona.PvP.Olympiad = true
	s := atMasterPage(t, cfg, me(botclient.ClassHumanMystic, 20, 0))
	s.feed(classMasterPage)
	s.want(10*time.Second, "classchange", masterBypass("become_noble"))
	s.feed(botclient.NpcHtmlMessage{ObjectID: classMasterID, HTML: "<html><body>You are noble now.</body></html>"})
	s.want(30*time.Second, "classchange", botwire.ClientAction{ObjectID: classMasterID})
	s.feed(classMasterPage)
	s.want(10*time.Second, "classchange", masterBypass("1stClass"))
}

// Features: classchange, olympiad.
//
// Noblesse is asked only by a bot that plays Olympiad, is not noble yet and
// is not past its second profession unless the persona lets a third one
// play: no visit otherwise.
func TestSpecClassChangeNobleDue(t *testing.T) {
	tests := []struct {
		name   string
		class  int32
		olymp  bool
		noble  bool
		sealed bool // OlympiadPolicy.ThirdClass off
		want   bool
	}{
		{name: "Olympiad on, not noble", class: botclient.ClassHumanMystic, olymp: true, want: true},
		{name: "Olympiad off", class: botclient.ClassHumanMystic},
		{name: "already noble", class: botclient.ClassHumanMystic, olymp: true, noble: true},
		{name: "third profession plays Olympiad by default", class: classCardinal, olymp: true, want: true},
		{name: "third profession kept out of it", class: classCardinal, olymp: true, sealed: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := classConfig(t)
			cfg.Persona.PvP.Olympiad = tc.olymp
			cfg.Persona.Olympiad.ThirdClass = !tc.sealed
			cfg.Persona.ClassChange.Builds = map[int32]int32{}
			self := me(tc.class, 76, 0)
			self.Noble = tc.noble
			s := newSpec(t, cfg)
			s.enter(self, masterAt(200))
			if got := classFrames(s.played(30*time.Second)) > 0; got != tc.want {
				t.Fatalf("visits the master = %v, want %v", got, tc.want)
			}
		})
	}
}

// Features: classchange, olympiad.
//
// A GM's //set class lands mid-visit (#883): the server hides the world for a
// while, so the visit finds no master and sends nothing; the new class in
// UserInfo, with the master back in sight, ends that wait and the visit
// starts again, to noblesse for a bot that plays Olympiad.
func TestSpecClassChangeGMSetClass(t *testing.T) {
	cfg := classConfig(t)
	cfg.Persona.PvP.Olympiad = true
	cfg.Persona.ClassChange.Builds = map[int32]int32{}
	s := atMasterPage(t, cfg, me(botclient.ClassHumanMystic, 76, 0))
	s.feed(botclient.DeleteObject{ObjectID: selfID}, botclient.TargetUnselected{ObjectID: selfID}, botclient.DeleteObject{ObjectID: classMasterID})
	if n := classFrames(s.played(5 * time.Second)); n != 0 {
		t.Fatalf("%d frames while the world was hidden, want none", n)
	}
	s.feed(masterAt(200), me(classCardinal, 76, 0))
	s.want(10*time.Second, "classchange", botwire.ClientAction{ObjectID: classMasterID})
	s.feed(botclient.MyTargetSelected{ObjectID: classMasterID})
	s.want(10*time.Second, "classchange", botwire.ClientAction{ObjectID: classMasterID})
	s.feed(classMasterPage)
	s.want(10*time.Second, "classchange", masterBypass("become_noble"))
}

// Features: classchange.
//
// The visit is held in combat, for a bot with karma, and without the
// feature in the persona's set: the master in sight is left alone.
func TestSpecClassChangeHolds(t *testing.T) {
	tests := []struct {
		name string
		cfg  func(cfg botclient.BrainConfig) botclient.BrainConfig
		self func(u *botclient.UserInfo)
		more []botclient.Event
	}{
		{name: "in combat", more: attacked(90)},
		{name: "with karma", self: func(u *botclient.UserInfo) { u.Karma = 100 }},
		{name: "feature out of the set", cfg: func(cfg botclient.BrainConfig) botclient.BrainConfig {
			return without(cfg, botclient.FeatureClassChange)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := classConfig(t)
			if tc.cfg != nil {
				cfg = tc.cfg(cfg)
			}
			self := me(botclient.ClassHumanMystic, 20, 0)
			if tc.self != nil {
				tc.self(&self)
			}
			s := newSpec(t, cfg)
			s.skipsUndecoded = true
			s.enter(append([]botclient.Event{self, masterAt(200)}, tc.more...)...)
			if n := classFrames(s.played(30 * time.Second)); n != 0 {
				t.Fatalf("%d frames of the visit, want none", n)
			}
		})
	}
}
