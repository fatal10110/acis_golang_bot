package botclient_test

// The specs of the arena trip (docs/pvp/finding.md "Sources", docs/pvp/targets.md
// "Arena targets", docs/pvp/karma.md "By fight"): the brain's own visit to an
// arena on a timer, the fight there and the leave. The trip's timer is drawn:
// the specs bound it.

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang/shared/model/zone"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The ground of the arena specs, on the open navigation east of the origin:
// the arena from x 3000 to 5000 across y -1000 to 1000, its middle at 4000.
// The bot farms at x 700, and its first trip is due arenaSpecFirst after its
// first look.
const (
	arenaSpecFirst       = 10 * time.Minute
	arenaSpecOther int32 = 0x10000010
	arenaSpecThird int32 = 0x10000011
)

var arenaSpecMiddle = botclient.Point{X: 4000}

// arenaSpecBox is the arena box from x0 to x1 across y0 to y1.
func arenaSpecBox(x0, x1, y0, y1 int) datapack.Zone {
	f, err := zone.NewCuboid(x0, x1, y0, y1, -1000, 1000)
	if err != nil {
		panic(err)
	}
	z, err := datapack.NewZone(f)
	if err != nil {
		panic(err)
	}
	return z
}

// arenaSpecConfig is a bot with Arenas mode alone on, farming a spot at x 700
// over the arenas (the one arena of the specs' ground by default).
func arenaSpecConfig(t *testing.T, arenas ...datapack.Zone) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.PvP = botclient.PvPPolicy{Arenas: true}
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("near", 700, 18, 22)}, 1)
	cfg.Travel = botclient.FixtureTravelMap()
	if len(arenas) == 0 {
		arenas = []datapack.Zone{arenaSpecBox(3000, 5000, -1000, 1000)}
	}
	botclient.ArenaSpecZones(cfg.Travel, arenas...)
	cfg.ArenaFirst = arenaSpecFirst
	return cfg
}

// arenaSpecAtSpot is the bot self of cfg, with extra in sight, that has walked
// to its spot at x 700 and farms there.
func arenaSpecAtSpot(t *testing.T, cfg botclient.BrainConfig, self botclient.UserInfo, extra ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{self}, extra...)...)
	s.walksToSpot(700)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 700}})
	return s
}

// arenaSpecActs are the frames of sent that a rule wrote: the keepalive is
// the kernel's, without one.
func arenaSpecActs(sent []botclient.Sent) []botclient.Sent {
	var acts []botclient.Sent
	for _, f := range sent {
		if f.Rule != "" {
			acts = append(acts, f)
		}
	}
	return acts
}

// arenaSpecNext plays s on to the next frame a rule writes, the keepalive of
// the kernel passed over, and fails the spec when none comes within the bound.
func arenaSpecNext(s *spec, within time.Duration) (string, botwire.ClientPacket) {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		if rule, p := s.next(deadline.Sub(s.now)); rule != "" {
			return rule, p
		}
	}
}

// arenaSpecTrip plays s on to the arena trip's walk, the first move of rule
// "arena", and returns it with the time it was written at. It fails the spec
// when none comes within the bound.
func arenaSpecTrip(s *spec, within time.Duration) (botwire.ClientMoveBackwardToLocation, time.Time) {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		rule, p := s.next(deadline.Sub(s.now))
		if move, ok := p.(botwire.ClientMoveBackwardToLocation); ok && rule == "arena" {
			return move, s.now
		}
	}
}

// arenaSpecWalksIn answers the arena trip's walk, whose first move is first, as
// the server does, until a move ends within the walk's arrival of to, and stops
// the bot there.
func arenaSpecWalksIn(s *spec, first botwire.ClientMoveBackwardToLocation, to botclient.Point) {
	s.t.Helper()
	move := first
	for range 20 {
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(move.Origin), Dest: botclient.Point(move.To)})
		if d := move.To.X - to.X; d >= -100 && d <= 100 {
			s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point(move.To)})
			return
		}
		for {
			rule, p := s.next(2 * time.Minute)
			if m, ok := p.(botwire.ClientMoveBackwardToLocation); ok && rule == "arena" {
				move = m
				break
			}
		}
	}
	s.t.Fatal("the walk to the arena did not arrive")
}

// arenaSpecInside is a bot of cfg on its arena trip, with extra in sight,
// standing at the arena's middle, and the time it got there.
func arenaSpecInside(t *testing.T, cfg botclient.BrainConfig, extra ...botclient.Event) (*spec, time.Time) {
	t.Helper()
	s := arenaSpecAtSpot(t, cfg, me(0, 20, 0), extra...)
	first, _ := arenaSpecTrip(s, arenaSpecFirst+10*time.Minute)
	arenaSpecWalksIn(s, first, arenaSpecMiddle)
	return s, s.now
}

// arenaSpecPlayer is a player of class class standing at x on the arena's
// middle line.
func arenaSpecPlayer(id int32, name string, class, x int32) botclient.CharInfo {
	return botclient.CharInfo{ObjectID: id, Name: name, ClassID: class, Pos: botclient.Point{X: x}, RunSpeed: 100, Running: true, CollisionRadius: 9}
}

// arenaSpecActsOn reports whether a frame of rule among sent acts on the object
// id.
func arenaSpecActsOn(sent []botclient.Sent, rule string, id int32) bool {
	for _, f := range sent {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil && f.Rule == rule {
			if a, ok := p.(botwire.ClientAction); ok && a.ObjectID == id {
				return true
			}
		}
	}
	return false
}

// Features: arena.
//
// The first arena trip is due the configured delay after the bot's first look
// at its rules, bounded here from its entry: a bot farming at its spot walks
// from the spot toward the arena by the rule "arena", and not before.
func TestSpecArenaFirstTripWaitsForItsDelay(t *testing.T) {
	s := arenaSpecAtSpot(t, arenaSpecConfig(t), me(0, 20, 0))
	move, at := arenaSpecTrip(s, arenaSpecFirst+10*time.Minute)
	if at.Sub(specStart) < arenaSpecFirst {
		t.Fatalf("trip at %v after entry, want %v at least", at.Sub(specStart), arenaSpecFirst)
	}
	if move.Origin.X != 700 || move.To.X <= 700 || move.To.X > 4100 {
		t.Fatalf("first walk %#v, want one from the spot toward the arena", move)
	}
}

// Features: arena.
//
// A bot in a state that is none of an arena's keeps off it: Arenas mode off,
// karma, the combat stance and a map with no arena hold the trip back.
func TestSpecArenaNeedsTheBotFreeAndTheMode(t *testing.T) {
	for _, tt := range []struct {
		name  string
		edit  func(*botclient.BrainConfig)
		self  func(*botclient.UserInfo)
		stand []botclient.Event
	}{
		{name: "Arenas mode off", edit: func(c *botclient.BrainConfig) { c.Persona.PvP.Arenas = false }},
		{name: "karma", self: func(u *botclient.UserInfo) { u.Karma = 100 }},
		{name: "in combat stance", stand: []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}}},
		{name: "no arena in the map", edit: func(c *botclient.BrainConfig) { botclient.ArenaSpecZones(c.Travel) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := arenaSpecConfig(t)
			if tt.edit != nil {
				tt.edit(&cfg)
			}
			self := me(0, 20, 0)
			if tt.self != nil {
				tt.self(&self)
			}
			s := arenaSpecAtSpot(t, cfg, self)
			s.feed(tt.stand...)
			for _, f := range s.played(arenaSpecFirst + 20*time.Minute) {
				if f.Rule == "arena" {
					t.Fatalf("frame of rule arena: %x", f.Frame)
				}
			}
		})
	}
}

// Features: arena.
//
// Of two arenas the trip goes to the one whose middle lies nearer, listed
// first or last.
func TestSpecArenaGoesToTheNearestArena(t *testing.T) {
	near, far := arenaSpecBox(3000, 5000, -1000, 1000), arenaSpecBox(9000, 11000, -1000, 1000)
	for _, tt := range []struct {
		name   string
		arenas []datapack.Zone
	}{
		{name: "the near one first", arenas: []datapack.Zone{near, far}},
		{name: "the near one last", arenas: []datapack.Zone{far, near}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := arenaSpecAtSpot(t, arenaSpecConfig(t, tt.arenas...), me(0, 20, 0))
			first, _ := arenaSpecTrip(s, arenaSpecFirst+10*time.Minute)
			arenaSpecWalksIn(s, first, arenaSpecMiddle)
		})
	}
}

// Features: arena, spots.
//
// On the trip the bot gives its spot back: the spot is held while it farms
// and free for another bot once the trip has begun, and nothing walks it to
// the spot again while the trip walks to the arena.
func TestSpecArenaTripReleasesTheSpot(t *testing.T) {
	cfg := arenaSpecConfig(t)
	s := arenaSpecAtSpot(t, cfg, me(0, 20, 0))
	if _, ok := cfg.Spots.Claim([]int{0}); ok {
		t.Fatal("another bot claimed the spot while the bot farms it")
	}
	first, _ := arenaSpecTrip(s, arenaSpecFirst+10*time.Minute)
	if _, ok := cfg.Spots.Claim([]int{0}); !ok {
		t.Fatal("the spot is still held after the trip's first walk")
	}
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(first.Origin), Dest: botclient.Point(first.To)})
	for _, f := range s.played(10 * time.Second) {
		if f.Rule == "spot" {
			t.Fatalf("a frame of rule spot on the way to the arena: %x", f.Frame)
		}
	}
}

// Features: arena.
//
// Inside the arena with another player there, the bot stays: it writes no
// frame of any rule but the keepalive for longer than its alone time, and
// does not go back to its spot.
func TestSpecArenaStaysWithCompany(t *testing.T) {
	// A player of another class tier is no target.
	s, _ := arenaSpecInside(t, arenaSpecConfig(t), arenaSpecPlayer(arenaSpecOther, "Other", 1, 4300))
	if acts := arenaSpecActs(s.played(15 * time.Minute)); len(acts) != 0 {
		t.Fatalf("%d frames while staying, the first of rule %q: %x", len(acts), acts[0].Rule, acts[0].Frame)
	}
}

// arenaSpecLeaveBound is how long after it is due the leave's first frame is
// written at the latest: the brain's own wake.
const arenaSpecLeaveBound = time.Minute

// Features: arena.
//
// Alone in the arena the bot leaves after five minutes: none before five from
// the other player's going, the stop move of the rule "arena leave" soon after.
func TestSpecArenaLeavesAfterBeingAlone(t *testing.T) {
	s, _ := arenaSpecInside(t, arenaSpecConfig(t), arenaSpecPlayer(arenaSpecOther, "Other", 1, 4300))
	s.played(time.Minute)
	gone := s.now
	s.feed(botclient.DeleteObject{ObjectID: arenaSpecOther})
	if acts := arenaSpecActs(s.played(5*time.Minute - 10*time.Second)); len(acts) != 0 {
		t.Fatalf("a frame of rule %q within 5 minutes alone: %x", acts[0].Rule, acts[0].Frame)
	}
	rule, p := arenaSpecNext(s, 10*time.Second+arenaSpecLeaveBound)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "arena leave" || !ok {
		t.Fatalf("frame of rule %q %#v, want the leave's stop move", rule, p)
	}
	if d := s.now.Sub(gone); d < 5*time.Minute {
		t.Fatalf("left %v after the other player's going, want 5m at least", d)
	}
}

// Features: arena.
//
// Company does not keep the bot past its stay: with another player in the
// arena all the time, it leaves 20 minutes after it got in.
func TestSpecArenaLeavesAfterTheStay(t *testing.T) {
	s, in := arenaSpecInside(t, arenaSpecConfig(t), arenaSpecPlayer(arenaSpecOther, "Other", 1, 4300))
	if acts := arenaSpecActs(s.played(20*time.Minute - 10*time.Second - s.now.Sub(in))); len(acts) != 0 {
		t.Fatalf("a frame of rule %q before the stay's end: %x", acts[0].Rule, acts[0].Frame)
	}
	rule, p := arenaSpecNext(s, 10*time.Second+arenaSpecLeaveBound)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "arena leave" || !ok {
		t.Fatalf("frame of rule %q %#v, want the leave's stop move", rule, p)
	}
}

// Features: arena.
//
// The leave walks the bot back toward the spot it set out from, and the trip
// is over once it stands outside the arena: no trip again for an hour and a
// quarter, and one within two hours.
func TestSpecArenaLeaveWalksBackAndRearms(t *testing.T) {
	s, _ := arenaSpecInside(t, arenaSpecConfig(t))
	rule, p := arenaSpecNext(s, 5*time.Minute+arenaSpecLeaveBound)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "arena leave" || !ok {
		t.Fatalf("frame of rule %q %#v, want the leave's stop move", rule, p)
	}
	var back botwire.ClientMoveBackwardToLocation
	for {
		rule, p = arenaSpecNext(s, time.Minute)
		if m, ok := p.(botwire.ClientMoveBackwardToLocation); ok && rule == "arena leave" {
			back = m
			break
		}
	}
	if back.To.X >= 3000 {
		t.Fatalf("leave walks to %#v, want it out of the arena toward the spot", back.To)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 700}})
	ended := s.now
	s.played(time.Minute)
	for _, f := range s.played(75*time.Minute - 2*time.Minute) {
		if f.Rule == "arena" {
			t.Fatalf("a frame of rule arena %v after the trip's end", f.At.Sub(ended))
		}
	}
	_, at := arenaSpecTrip(s, 45*time.Minute)
	if d := at.Sub(ended); d > 2*time.Hour {
		t.Fatalf("next trip %v after the end", d)
	}
}

// Features: arena, pvp.
//
// Inside the arena the bot fights the players of its own class tier that stand
// well inside it (rule "arena fight"), whatever their flag: it selects one, and
// leaves alone a player of another tier, one at the arena's edge and one
// outside it.
func TestSpecArenaFightsPlayersOfItsTierInside(t *testing.T) {
	for _, tt := range []struct {
		name  string
		class int32
		x     int32
		fight bool
	}{
		{name: "same tier, inside", class: 0, x: 4300, fight: true},
		{name: "same tier, a row of its own", class: 10, x: 4300, fight: true},
		{name: "another tier", class: 1, x: 4300},
		{name: "same tier, 100 from the edge", class: 0, x: 3100},
		{name: "same tier, outside the arena", class: 0, x: 2500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := arenaSpecInside(t, arenaSpecConfig(t))
			s.feed(arenaSpecPlayer(arenaSpecOther, "Other", tt.class, tt.x))
			got := arenaSpecActsOn(s.played(20*time.Second), "arena fight", arenaSpecOther)
			if got != tt.fight {
				t.Fatalf("fought = %v, want %v", got, tt.fight)
			}
		})
	}
}

// Features: arena, pvp.
//
// Of two players to fight the bot picks the nearer, whatever their object ids.
func TestSpecArenaFightsTheNearestPlayer(t *testing.T) {
	s, _ := arenaSpecInside(t, arenaSpecConfig(t))
	s.feed(arenaSpecPlayer(arenaSpecOther, "Other", 0, 3500), arenaSpecPlayer(arenaSpecThird, "Third", 0, 4200))
	rule, p := arenaSpecNext(s, 20*time.Second)
	if a, ok := p.(botwire.ClientAction); rule != "arena fight" || !ok || a.ObjectID != arenaSpecThird {
		t.Fatalf("frame of rule %q %#v, want the nearer player's selection", rule, p)
	}
}

// Features: arena, pvp.
//
// A player who hits the bot in the arena is the attacked rule's: the bot
// fights back through it, and the arena fight does not write the attack.
func TestSpecArenaAttackedFightsBackByItsOwnRule(t *testing.T) {
	s, _ := arenaSpecInside(t, arenaSpecConfig(t), arenaSpecPlayer(arenaSpecOther, "Other", 0, 4100))
	s.feed(hitsFrom(arenaSpecOther, 4100, 5, 90)...)
	sent := s.played(20 * time.Second)
	if !arenaSpecActsOn(sent, "attacked", arenaSpecOther) {
		t.Fatal("the attacked rule did not fight back")
	}
	if arenaSpecActsOn(sent, "arena fight", arenaSpecOther) {
		t.Fatal("the arena fight wrote an attack on an attacker")
	}
}

// Features: arena, rest.
//
// Under its stand levels the bot does not fight in the arena: it sits (the
// rest rule) and selects nobody; once it is up to them again it fights the
// player it saw.
func TestSpecArenaDoesNotFightBelowItsStandLevels(t *testing.T) {
	s, _ := arenaSpecInside(t, arenaSpecConfig(t))
	s.feed(vitals(10, 100), arenaSpecPlayer(arenaSpecOther, "Other", 0, 4300))
	for _, f := range s.played(20 * time.Second) {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil && f.Rule != "" {
			if _, ok := p.(botwire.ClientAction); ok {
				t.Fatalf("an action of rule %q below the stand levels", f.Rule)
			}
		}
	}
	s.feed(vitals(100, 100))
	if !arenaSpecActsOn(s.played(30*time.Second), "arena fight", arenaSpecOther) {
		t.Fatal("the bot did not fight once it stood again")
	}
}

// arenaSpecDies kills the bot where it stands, answers its restart request as
// the server does with the village at x 2500, outside the arena, and revives
// it there.
func arenaSpecDies(s *spec) {
	s.t.Helper()
	s.feed(botclient.Die{ObjectID: selfID, Restart: botclient.RestartPoints{Village: true}})
	for {
		rule, p := arenaSpecNext(s, 30*time.Second)
		if _, ok := p.(botwire.ClientRequestRestartPoint); ok && rule == "dead" {
			break
		}
	}
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 2500}}, botclient.Revive{ObjectID: selfID})
}

// Features: arena, death.
//
// The first four deaths in the arena within an hour keep the trip: the bot
// restarts and walks back to the arena by the rule "arena". The fifth ends it:
// the bot goes to its spot (the rule "spot") and writes no frame of the arena's
// rules for an hour and a quarter.
func TestSpecArenaDeathsKeepTheTripUntilTheFifth(t *testing.T) {
	// No breaker of repeated deaths: it would hold the bot off its spot too.
	cfg := arenaSpecConfig(t)
	cfg.Persona.Spots.DeathRun, cfg.Persona.Spots.DeathPenalty, cfg.Persona.Spots.DeathAvoid = 0, 0, 0
	s, _ := arenaSpecInside(t, cfg)
	for i := 1; i <= 4; i++ {
		arenaSpecDies(s)
		back, _ := arenaSpecTrip(s, time.Minute)
		if back.Origin.X != 2500 || back.To.X <= 2500 {
			t.Fatalf("death %d: walk %#v, want one back from the village toward the arena", i, back)
		}
		arenaSpecWalksIn(s, back, arenaSpecMiddle)
		s.played(time.Minute)
	}
	arenaSpecDies(s)
	var spot bool
	for _, f := range s.played(70 * time.Minute) {
		switch f.Rule {
		case "arena", "arena leave", "arena fight":
			t.Fatalf("frame of rule %q after the fifth death: %x", f.Rule, f.Frame)
		case "spot":
			spot = true
		}
	}
	if !spot {
		t.Fatal("the bot did not go to its spot after the fifth death")
	}
}

// Features: arena.
//
// A teleport the trip did not ask for ends it: the bot goes back to its spot,
// and no trip comes for an hour and a quarter.
func TestSpecArenaTeleportEndsTheTrip(t *testing.T) {
	s := arenaSpecAtSpot(t, arenaSpecConfig(t), me(0, 20, 0))
	arenaSpecTrip(s, arenaSpecFirst+10*time.Minute)
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 2500}})
	var spot bool
	for _, f := range s.played(70 * time.Minute) {
		switch f.Rule {
		case "arena", "arena leave", "arena fight":
			t.Fatalf("frame of rule %q %v after the teleport: %x", f.Rule, f.At.Sub(s.now), f.Frame)
		case "spot":
			spot = true
		}
	}
	if !spot {
		t.Fatal("the bot did not go back to its spot")
	}
}

// Features: arena, walk.
//
// An arena the bot reaches neither on foot nor by a gatekeeper is no trip: the
// bot stays at its spot and writes no frame of the arena's rules, however long
// it waits.
func TestSpecArenaOutOfReachIsNoTrip(t *testing.T) {
	s := arenaSpecAtSpot(t, arenaSpecConfig(t, arenaSpecBox(-21000, -19000, -1000, 1000)), me(0, 20, 0))
	for _, f := range s.played(3 * time.Hour) {
		switch f.Rule {
		case "arena", "arena leave", "arena fight", "spot", "travel":
			t.Fatalf("frame of rule %q with the arena out of reach: %x", f.Rule, f.Frame)
		}
	}
}

// Features: arena.
//
// A mystic that casts at length (no spiritshot charged) walks to the deepest
// arena, where its casts do not bring it to the arena's edge, though another
// lies nearer; a fighter walks to the nearest.
func TestSpecArenaPicksByRow(t *testing.T) {
	near, deep := arenaSpecBox(2000, 3000, -500, 500), arenaSpecBox(4500, 6500, -1000, 1000)
	for _, tt := range []struct {
		name  string
		class int32
		to    botclient.Point
	}{
		{name: "a fighter", class: 0, to: botclient.Point{X: 2500}},
		{name: "a mystic", class: 10, to: botclient.Point{X: 5500}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := arenaSpecAtSpot(t, arenaSpecConfig(t, near, deep), me(tt.class, 20, 0))
			first, _ := arenaSpecTrip(s, arenaSpecFirst+10*time.Minute)
			arenaSpecWalksIn(s, first, tt.to)
		})
	}
}

// The ground of the arena trips by gatekeeper: the keeper at x 2000 takes the
// bot to the town of a second keeper for arenaSpecFare, that one takes it
// back for arenaSpecBack. The bot farms at x 700 with a reach of 4000.
const (
	arenaSpecFare   int32 = 1000
	arenaSpecBack   int32 = 700
	arenaSpecKeeper int32 = 0x20000019
)

// arenaSpecGateMap is the travel map of the gatekeeper trips: the keeper of
// the specs' ground at (2000, 0) whose one destination is the landing next to
// the second keeper at there, and that one's way back, with the arenas zones.
func arenaSpecGateMap(there botclient.Point, arenas ...datapack.Zone) *botclient.TravelMap {
	at := func(p botclient.Point) []datapack.Position { return []datapack.Position{{X: p.X, Y: p.Y}} }
	tp := func(p botclient.Point, price int32) travel.Teleport {
		return travel.Teleport{Kind: travel.KindStandard, PriceID: 57, PriceCount: int(price), Location: location.Location{X: int(p.X), Y: int(p.Y)}}
	}
	const second = botclient.GatekeeperNPC + 1
	here := botclient.Point{X: 2000}
	m := botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			botclient.GatekeeperNPC: {ID: botclient.GatekeeperNPC, Type: "Gatekeeper"},
			second:                  {ID: second, Type: "Gatekeeper"},
		},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			{NPCID: botclient.GatekeeperNPC, Positions: at(here)},
			{NPCID: second, Positions: at(there)},
		}}}},
		Teleports: travel.TeleportTable{
			int(botclient.GatekeeperNPC): {tp(botclient.Point{X: there.X + 100, Y: there.Y}, arenaSpecFare)},
			int(second):                  {tp(botclient.Point{X: here.X + 50}, arenaSpecBack)},
		},
		Restarts: &restart.Table{},
	}, botclient.SupplyConfig{})
	botclient.ArenaSpecZones(m, arenas...)
	return m
}

// arenaSpecGateConfig is arenaSpecConfig over arenaSpecGateMap with the second
// keeper at there: the bot reaches 4000 on foot and wanders no farther for a
// spot.
func arenaSpecGateConfig(t *testing.T, there botclient.Point, arenas ...datapack.Zone) botclient.BrainConfig {
	t.Helper()
	cfg := arenaSpecConfig(t, arenas...)
	cfg.Travel = arenaSpecGateMap(there, arenas...)
	cfg.Persona.Spots.MaxTravel, cfg.Persona.Spots.Wander = 4000, 4000
	return cfg
}

// arenaSpecGates plays the arena trip's gatekeeper leg of s as the server
// answers it, all of the rule "arena": the leg to the keeper at (2000, 0), the clicks and the talk, the
// request for the teleport list and the destination 0, and lands the bot at
// landing.
func arenaSpecGates(s *spec, landing botclient.Point) {
	s.t.Helper()
	var stand botclient.Point
	deadline := s.now.Add(arenaSpecFirst + 10*time.Minute)
	for {
		rule, p := s.next(deadline.Sub(s.now))
		if m, ok := p.(botwire.ClientMoveBackwardToLocation); ok && rule == "arena" {
			stand = botclient.Point(m.To)
			break
		}
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: stand})
	click := botwire.ClientAction{ObjectID: arenaSpecKeeper, Origin: botwire.Point{X: stand.X, Y: stand.Y}}
	link := func(cmd string) botwire.ClientRequestBypassToServer {
		return botwire.ClientRequestBypassToServer{Command: "npc_" + strconv.Itoa(int(arenaSpecKeeper)) + "_" + cmd}
	}
	s.want(10*time.Second, "arena", click)
	s.feed(botclient.MyTargetSelected{ObjectID: arenaSpecKeeper})
	s.want(10*time.Second, "arena", click)
	s.feed(botclient.NpcHtmlMessage{ObjectID: arenaSpecKeeper, HTML: botclient.GatekeeperPage(arenaSpecKeeper)})
	s.want(10*time.Second, "arena", link("teleport_request"))
	s.feed(botclient.NpcHtmlMessage{ObjectID: arenaSpecKeeper, HTML: botclient.GatekeeperList(arenaSpecKeeper, 0)})
	s.want(10*time.Second, "arena", link("teleport 0"))
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: landing})
	if _, p := s.next(10 * time.Second); p != botwire.ClientPacket(botwire.ClientAppearing{}) {
		s.t.Fatalf("frame after the teleport = %#v, want the appearing", p)
	}
	self := me(0, 20, 0)
	self.Pos = landing
	s.feed(self)
}

// arenaSpecGateSpec is a bot of cfg at its spot with the adena it carries and
// the keeper in sight.
func arenaSpecGateSpec(t *testing.T, cfg botclient.BrainConfig, adena int32) *spec {
	t.Helper()
	return arenaSpecAtSpot(t, cfg, me(0, 20, 0), itemGained(adenaStackID, adenaItem, adena),
		botclient.NPCInfo{ObjectID: arenaSpecKeeper, NPCID: botclient.GatekeeperNPC, Pos: botclient.Point{X: 2000}})
}

// Features: arena, trip.
//
// An arena out of the bot's walking reach is gone to by the gatekeeper when its
// adena pays the fare and the way back (#947): the bot takes the keeper's
// teleport (the rule "arena", which runs the travel errand), lands next to the
// arena and walks to its middle (the rule "arena" too). One adena short of the way back, the trip is
// skipped: no frame of the trip comes, whatever time passes, and the bot keeps
// its spot.
func TestSpecArenaByGatekeeperNeedsTheWayBack(t *testing.T) {
	arena := arenaSpecBox(5700, 6700, -1000, 1000)
	there := botclient.Point{X: 5300}
	for _, tt := range []struct {
		name  string
		adena int32
		trip  bool
	}{
		{name: "the fare and the way back", adena: arenaSpecFare + arenaSpecBack, trip: true},
		{name: "one short of the way back", adena: arenaSpecFare + arenaSpecBack - 1},
		{name: "the fare only", adena: arenaSpecFare},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := arenaSpecGateConfig(t, there, arena)
			s := arenaSpecGateSpec(t, cfg, tt.adena)
			if !tt.trip {
				// The trip is due ten minutes in: skipped, it leaves the bot at
				// its spot, which stays its own.
				sent := s.played(arenaSpecFirst + 10*time.Minute)
				if _, ok := cfg.Spots.Claim([]int{0}); ok {
					t.Fatal("the spot was given back by a trip that was skipped")
				}
				for _, f := range append(sent, s.played(4*time.Hour)...) {
					switch f.Rule {
					case "arena", "arena leave", "arena fight", "travel":
						t.Fatalf("frame of rule %q with no way back paid: %x", f.Rule, f.Frame)
					}
				}
				return
			}
			arenaSpecGates(s, botclient.Point{X: there.X + 100})
			first, _ := arenaSpecTrip(s, 5*time.Minute)
			arenaSpecWalksIn(s, first, botclient.Point{X: 6200})
		})
	}
}

// Features: arena, trip.
//
// An arena past the end of the walkable map, which the walker answers
// unreachable, is gone to by the keeper's teleport all the same: the bot
// takes the keeper's trip (the rule "arena"), lands within reach of the arena
// and, the walk from the landing unreachable too, the trip ends there: no
// second trip to the gatekeeper follows and no frame of the arena's rules.
func TestSpecArenaOutOfTheMapTakesTheGateOnce(t *testing.T) {
	there := botclient.Point{X: 7000}
	cfg := arenaSpecGateConfig(t, there, arenaSpecBox(9100, 9900, -400, 400))
	s := arenaSpecGateSpec(t, cfg, arenaSpecFare+arenaSpecBack)
	arenaSpecGates(s, botclient.Point{X: there.X + 100})
	for _, f := range s.played(30 * time.Minute) {
		switch f.Rule {
		case "arena", "arena leave", "arena fight", "travel":
			t.Fatalf("frame of rule %q after the landing, the arena still out of reach: %x", f.Rule, f.Frame)
		}
	}
}

// Features: arena, pvp.
//
// A cast in flight when the stay is over is stopped with an Esc, once, while the
// server still honours it, before the leave's stop move: the rule "arena leave"
// writes the RequestTargetCancel, nothing more for the same cast, and the stop
// move once the cast is over.
func TestSpecArenaLeaveEscapesACastInFlight(t *testing.T) {
	const windStrike int32 = 1177
	cfg := arenaSpecConfig(t)
	s := arenaSpecAtSpot(t, cfg, me(botclient.ClassHumanMystic, 20, 0), knows(windStrike), arenaSpecPlayer(arenaSpecOther, "Other", 1, 4300))
	first, _ := arenaSpecTrip(s, arenaSpecFirst+10*time.Minute)
	arenaSpecWalksIn(s, first, arenaSpecMiddle)
	in := s.now
	if acts := arenaSpecActs(s.played(20*time.Minute - 30*time.Second - s.now.Sub(in))); len(acts) != 0 {
		t.Fatalf("a frame of rule %q before the stay's end: %x", acts[0].Rule, acts[0].Frame)
	}
	s.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: arenaSpecOther, SkillID: windStrike, Level: 1, HitTime: 90 * time.Second, Reuse: 8 * time.Second})
	rule, p := arenaSpecNext(s, time.Minute)
	if _, ok := p.(botwire.ClientRequestTargetCancel); rule != "arena leave" || !ok {
		t.Fatalf("frame of rule %q %#v, want the Esc of the rule arena leave", rule, p)
	}
	// The cast goes on, the 90 s of its hit time: the Esc is not written again
	// for it, well past the pace of a repeat.
	if acts := arenaSpecActs(s.played(20 * time.Second)); len(acts) != 0 {
		t.Fatalf("a frame of rule %q after the Esc, the cast still in flight: %x", acts[0].Rule, acts[0].Frame)
	}
	// The cast is cut short at the server.
	s.feed(botclient.MagicSkillCanceled{CasterID: selfID})
	rule, p = arenaSpecNext(s, time.Minute)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "arena leave" || !ok {
		t.Fatalf("frame of rule %q %#v, want the leave's stop move after the Esc", rule, p)
	}
}

// Features: arena, rest.
//
// Weak and near the arena's edge, the bot steps to the arena's middle before it
// sits: the rule "arena fight" walks it there, and sits it once it stands in
// the middle.
func TestSpecArenaStepsInBeforeItSits(t *testing.T) {
	s, _ := arenaSpecInside(t, arenaSpecConfig(t))
	s.played(5 * time.Second)
	// Moved to 50 from the arena's edge, below the stand levels.
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 3050}}, vitals(60, 100))
	rule, p := arenaSpecNext(s, 30*time.Second)
	m, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "arena fight" || !ok || m.To.X < arenaSpecMiddle.X-100 || m.To.X > arenaSpecMiddle.X+100 {
		t.Fatalf("frame of rule %q %#v, want a move to the arena's middle of the rule arena fight", rule, p)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point(m.To)})
	s.want(30*time.Second, "arena fight", sitToggle)
}

// Features: arena, rest.
//
// Between its sit and its stand levels the bot sits in the arena by the rule
// "arena fight" (the rest rule has no cause yet) and holds there, fighting
// nobody; once it is up to its stand levels it stands by the same rule and
// then fights the player it saw.
func TestSpecArenaSitsBelowItsStandLevelsAndStandsToFight(t *testing.T) {
	s, _ := arenaSpecInside(t, arenaSpecConfig(t))
	// The trip has seen the bot inside before it is weak.
	s.played(5 * time.Second)
	s.feed(vitals(60, 100), arenaSpecPlayer(arenaSpecOther, "Other", 0, 4300))
	s.want(30*time.Second, "arena fight", sitToggle)
	// The server's answer carries where the bot sits: the arena's middle.
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting, Pos: arenaSpecMiddle})
	if acts := arenaSpecActs(s.played(30 * time.Second)); len(acts) != 0 {
		t.Fatalf("a frame of rule %q while sitting below the stand levels: %x", acts[0].Rule, acts[0].Frame)
	}
	s.feed(vitals(100, 100))
	s.want(30*time.Second, "arena fight", sitToggle)
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding, Pos: arenaSpecMiddle})
	rule, p := arenaSpecNext(s, 30*time.Second)
	if a, ok := p.(botwire.ClientAction); rule != "arena fight" || !ok || a.ObjectID != arenaSpecOther {
		t.Fatalf("frame of rule %q %#v, want the selection of the player", rule, p)
	}
}

// Features: arena, trip.
//
// A mystic that casts at length goes for the deepest arena by gatekeeper when
// that one is out of walking reach and its adena pays the fare and the way
// back; short of them it walks to the nearest arena, in reach.
func TestSpecArenaMysticTakesTheGateToTheDeepestArena(t *testing.T) {
	near, deep := arenaSpecBox(2000, 3000, -500, 500), arenaSpecBox(5400, 7000, -1000, 1000)
	there := botclient.Point{X: 5300}
	for _, tt := range []struct {
		name  string
		adena int32
		gate  bool
	}{
		{name: "the fare and the way back", adena: arenaSpecFare + arenaSpecBack, gate: true},
		{name: "one short of the way back", adena: arenaSpecFare + arenaSpecBack - 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := arenaSpecAtSpot(t, arenaSpecGateConfig(t, there, near, deep), me(botclient.ClassHumanMystic, 20, 0),
				itemGained(adenaStackID, adenaItem, tt.adena), botclient.NPCInfo{ObjectID: arenaSpecKeeper, NPCID: botclient.GatekeeperNPC, Pos: botclient.Point{X: 2000}})
			if !tt.gate {
				first, _ := arenaSpecTrip(s, arenaSpecFirst+10*time.Minute)
				arenaSpecWalksIn(s, first, botclient.Point{X: 2500})
				return
			}
			arenaSpecGates(s, botclient.Point{X: there.X + 100})
			first, _ := arenaSpecTrip(s, 5*time.Minute)
			arenaSpecWalksIn(s, first, botclient.Point{X: 6200})
		})
	}
}
