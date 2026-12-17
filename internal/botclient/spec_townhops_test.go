package botclient_test

import (
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the town hop: an idle town bot takes a gatekeeper to another
// town now and then. The frames of the hop are written by rule "travel"; the
// spell before it, the fare, the gatekeeper and the destination are
// decided by the town policy (TownPolicy). The map is turekMap's: Gludio's
// gatekeeper takes the bot to Gludin's for 1000 adena and Gludin's back.

// The gatekeepers of the hop, in sight of the bot in their town.
const (
	hopKeeper  int32 = 0x20000009
	hopKeeper2 int32 = 0x2000000a
	hopFare    int32 = 1000
)

// otherTown is where Gludio's gatekeeper takes the bot, by Gludin's.
var otherTown = botclient.Point{X: gludinGK.X + 500, Y: gludinGK.Y}

// hopConfig is a town bot that hops a spell after its first decision, with the
// fare of its hop, the ground of both towns and no Newbie Guide to visit.
func hopConfig(t *testing.T, spell time.Duration) botclient.BrainConfig {
	t.Helper()
	cfg := hopping(t)
	cfg.Persona.Town.HopMin, cfg.Persona.Town.HopMax = spell, spell
	cfg.Persona.Gear = botclient.GearPolicy{}
	cfg.Nav, cfg.Travel = flatNav(t, gludioSpawn, gludioGK, gludinGK), hopMap(hopDest{at: otherTown, price: hopFare})
	return cfg
}

// hopper is a spec of cfg that entered as a level 20 bot at the edge of Gludio
// carrying adena, with the town's gatekeeper in sight.
func hopper(t *testing.T, cfg botclient.BrainConfig, adena int32, more ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	self := me(0, 20, 0)
	self.Pos = gludioSpawn
	s.enter(append([]botclient.Event{
		self, itemGained(adenaStackID, adenaItem, adena),
		botclient.NPCInfo{ObjectID: hopKeeper, NPCID: botclient.GatekeeperNPC, Pos: gludioGK},
	}, more...)...)
	return s
}

// travelFrames counts the frames of rule "travel" among sent.
func travelFrames(sent []botclient.Sent) int {
	n := 0
	for _, f := range sent {
		if f.Rule == "travel" {
			n++
		}
	}
	return n
}

// keeperLink is the bypass of keeper's link cmd.
func keeperLink(keeper int32, cmd string) botwire.ClientRequestBypassToServer {
	return botwire.ClientRequestBypassToServer{Command: "npc_" + strconv.Itoa(int(keeper)) + "_" + cmd}
}

// hopsTo takes the hop from the bot's first leg to the link of destination
// index: the leg to the gatekeeper, the clicks, the teleport list and the
// destination.
func (s *spec) hopsTo(keeper int32, stand botclient.Point, index int) {
	s.t.Helper()
	for {
		rule, p := s.next(time.Minute)
		if rule != "travel" {
			continue
		}
		if _, ok := p.(botwire.ClientMoveBackwardToLocation); !ok {
			s.t.Fatalf("frame = rule %q %#v, want the leg to the gatekeeper", rule, p)
		}
		break
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: stand})
	click := botwire.ClientAction{ObjectID: keeper, Origin: botwire.Point{X: stand.X, Y: stand.Y}}
	s.want(10*time.Second, "travel", click)
	s.feed(botclient.MyTargetSelected{ObjectID: keeper})
	s.want(10*time.Second, "travel", click)
	s.feed(botclient.NpcHtmlMessage{ObjectID: keeper, HTML: botclient.GatekeeperPage(keeper)})
	s.want(10*time.Second, "travel", keeperLink(keeper, "teleport_request"))
	s.feed(botclient.NpcHtmlMessage{ObjectID: keeper, HTML: botclient.GatekeeperList(keeper, index)})
	s.want(10*time.Second, "travel", keeperLink(keeper, "teleport "+strconv.Itoa(index)))
}

// Features: townhops, trip.
//
// A town bot with a gatekeeper and the fare takes no hop in its first idle
// spell: it hops a spell after its first decision, walks to the gatekeeper,
// clicks and talks to it, asks for the teleport list and the one other
// town's destination, and lands there. From the landing it idles a whole
// spell again before the next hop, back through the town's gatekeeper.
func TestSpecTownHop(t *testing.T) {
	const spell = 5 * time.Minute
	s := hopper(t, hopConfig(t, spell), 100000)
	if n := travelFrames(s.played(spell - 30*time.Second)); n != 0 {
		t.Fatalf("%d frames of a hop before its spell was over, want none", n)
	}
	s.hopsTo(hopKeeper, botclient.Point{X: gludioGK.X - 100, Y: gludioGK.Y}, 0)
	landing := otherTown
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: landing})
	if _, p := s.next(10 * time.Second); p != botwire.ClientPacket(botwire.ClientAppearing{}) {
		t.Fatalf("frame after the teleport = %#v, want the appearing", p)
	}
	self := me(0, 20, 0)
	self.Pos = landing
	s.feed(self, itemGained(adenaStackID, adenaItem, 99000),
		botclient.NPCInfo{ObjectID: hopKeeper2, NPCID: botclient.GatekeeperNPC + 1, Pos: gludinGK})
	if n := travelFrames(s.played(spell - 30*time.Second)); n != 0 {
		t.Fatalf("%d frames of a hop before a spell from the landing was over, want none", n)
	}
	// Bounded: a persona that keeps writing other frames fails here instead of
	// spinning to the test timeout.
	for range 100 {
		if rule, p := s.next(time.Minute); rule == "travel" {
			if _, ok := p.(botwire.ClientMoveBackwardToLocation); !ok {
				t.Fatalf("frame = %#v, want the next hop's leg to the gatekeeper", p)
			}
			return
		}
	}
	t.Fatal("no leg to the gatekeeper after the second spell")
}

// Features: townhops.
//
// A hop is paid in adena the bot carries, at most the persona's price cap: the
// bot hops when it carries the fare and its cap allows it, and sits idle
// otherwise.
func TestSpecTownHopFare(t *testing.T) {
	tests := []struct {
		name  string
		adena int32
		max   int32
		want  bool
	}{
		{name: "the fare carried, the cap allows it", adena: hopFare, max: hopFare, want: true},
		{name: "more than the fare carried", adena: 100000, max: 100000, want: true},
		{name: "a copper short of the fare", adena: hopFare - 1, max: 100000},
		{name: "the cap short of the fare", adena: 100000, max: hopFare - 1},
		{name: "no adena", adena: 0, max: 100000},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := hopConfig(t, 30*time.Second)
			cfg.Persona.Town.MaxPrice = tc.max
			s := hopper(t, cfg, tc.adena)
			if got := travelFrames(s.played(3*time.Minute)) > 0; got != tc.want {
				t.Fatalf("hops = %v, want %v", got, tc.want)
			}
		})
	}
}

// Features: townhops.
//
// The gatekeeper is walked to within the persona's reach of the bot, as the
// map has it (the gatekeeper is in sight in both cases).
func TestSpecTownHopReach(t *testing.T) {
	tests := []struct {
		name  string
		reach int32
		want  bool
	}{
		{name: "the gatekeeper in reach", reach: 2000, want: true},
		{name: "the gatekeeper beyond reach", reach: 1000},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := hopConfig(t, 30*time.Second)
			cfg.Persona.Town.Reach = tc.reach
			s := hopper(t, cfg, 100000)
			if got := travelFrames(s.played(3*time.Minute)) > 0; got != tc.want {
				t.Fatalf("hops = %v, want %v", got, tc.want)
			}
		})
	}
}

// Features: townhops.
//
// What the persona and the bot switch off is no hop: a policy with no spell, a
// persona without the feature or without the gatekeeper trip, no travel map,
// a bot with karma, and a workshop, whose open store a teleport closes.
func TestSpecTownHopNever(t *testing.T) {
	tests := []struct {
		name string
		cfg  func(t *testing.T) botclient.BrainConfig
		self func(u *botclient.UserInfo)
	}{
		{name: "a policy with no spell", cfg: func(t *testing.T) botclient.BrainConfig {
			cfg := hopConfig(t, 30*time.Second)
			cfg.Persona.Town.HopMin, cfg.Persona.Town.HopMax = 0, 0
			return cfg
		}},
		{name: "without the town hop", cfg: func(t *testing.T) botclient.BrainConfig {
			return without(hopConfig(t, 30*time.Second), botclient.FeatureTownHops)
		}},
		{name: "without the gatekeeper trip", cfg: func(t *testing.T) botclient.BrainConfig {
			return without(hopConfig(t, 30*time.Second), botclient.FeatureGatekeeperTrip)
		}},
		{name: "no travel map", cfg: func(t *testing.T) botclient.BrainConfig {
			cfg := hopConfig(t, 30*time.Second)
			cfg.Travel = nil
			return cfg
		}},
		{
			name: "karma", cfg: func(t *testing.T) botclient.BrainConfig { return hopConfig(t, 30*time.Second) },
			self: func(u *botclient.UserInfo) { u.Karma = 100 },
		},
		{name: "a workshop", cfg: func(t *testing.T) botclient.BrainConfig {
			cfg := hopConfig(t, 30*time.Second)
			cfg.Persona.Workshop = botclient.WorkshopPersona().Workshop
			return cfg
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newSpec(t, tc.cfg(t))
			s.skipsUndecoded = true
			self := me(0, 20, 0)
			self.Pos = gludioSpawn
			if tc.self != nil {
				tc.self(&self)
			}
			s.enter(self, itemGained(adenaStackID, adenaItem, 100000),
				botclient.NPCInfo{ObjectID: hopKeeper, NPCID: botclient.GatekeeperNPC, Pos: gludioGK})
			if n := travelFrames(s.played(3 * time.Minute)); n != 0 {
				t.Fatalf("%d frames of a hop, want none", n)
			}
		})
	}
}

// hopDest is a destination of the Gludio gatekeeper's list.
type hopDest struct {
	at    botclient.Point
	price int32
}

// hopMap is a two-gatekeeper map like turekMap's, with no merchant, whose
// gatekeeper in Gludio takes the bot to each of dests, and Gludin's back.
func hopMap(dests ...hopDest) *botclient.TravelMap {
	at := func(p botclient.Point) []datapack.Position { return []datapack.Position{{X: p.X, Y: p.Y}} }
	const gludinKeeper = botclient.GatekeeperNPC + 1
	tp := func(p botclient.Point, price int32) travel.Teleport {
		return travel.Teleport{Kind: travel.KindStandard, PriceID: 57, PriceCount: int(price), Location: location.Location{X: int(p.X), Y: int(p.Y)}}
	}
	var tele []travel.Teleport
	for _, d := range dests {
		tele = append(tele, tp(d.at, d.price))
	}
	return botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			botclient.GatekeeperNPC: {ID: botclient.GatekeeperNPC, Type: "Gatekeeper"},
			gludinKeeper:            {ID: gludinKeeper, Type: "Gatekeeper"},
		},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			{NPCID: botclient.GatekeeperNPC, Positions: at(gludioGK)},
			{NPCID: gludinKeeper, Positions: at(gludinGK)},
		}}}},
		Teleports: travel.TeleportTable{int(botclient.GatekeeperNPC): tele, int(gludinKeeper): {tp(gludioGK, hopFare)}},
		Restarts:  &restart.Table{},
	}, botclient.SupplyConfig{})
}

// Features: townhops.
//
// A hop goes to another town: a destination in the gatekeeper's own town, and
// one out in the field near no gatekeeper, are no hop.
func TestSpecTownHopDestinations(t *testing.T) {
	tests := []struct {
		name string
		dest botclient.Point
		want bool
	}{
		{name: "another town's gatekeeper", dest: botclient.Point{X: gludinGK.X + 500, Y: gludinGK.Y}, want: true},
		{name: "the gatekeeper's own town", dest: botclient.Point{X: gludioGK.X + botclient.StoreTownRadius - 100, Y: gludioGK.Y}},
		{name: "a hunting ground near no gatekeeper", dest: botclient.Point{X: gludioGK.X + 20000, Y: gludioGK.Y}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := hopConfig(t, 30*time.Second)
			cfg.Travel = hopMap(hopDest{at: tc.dest, price: hopFare})
			s := hopper(t, cfg, 100000)
			if got := travelFrames(s.played(3*time.Minute)) > 0; got != tc.want {
				t.Fatalf("hops = %v, want %v", got, tc.want)
			}
		})
	}
}

// Features: townhops.
//
// Of a gatekeeper's destinations the bot asks one it can pay for: with the
// fare of the second of two towns only, it asks for the second, by its index
// in the list.
func TestSpecTownHopAffordableDestination(t *testing.T) {
	cfg := hopConfig(t, 30*time.Second)
	cfg.Travel = hopMap(hopDest{at: botclient.Point{X: gludinGK.X + 700, Y: gludinGK.Y}, price: 60000}, hopDest{at: otherTown, price: hopFare})
	s := hopper(t, cfg, 5000)
	s.hopsTo(hopKeeper, botclient.Point{X: gludioGK.X - 100, Y: gludioGK.Y}, 1)
}

// Features: townhops, trip.
//
// A gatekeeper whose teleport never comes (the server refuses it in silence)
// is given up on and left alone for VisitShunFor: the bot hops again, at
// another gatekeeper or the same one, only after that.
func TestSpecTownHopRefused(t *testing.T) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames()})
	cfg := hopConfig(t, 30*time.Second)
	cfg.Metrics = reg.NewBot()
	s := hopper(t, cfg, 100000)
	s.hopsTo(hopKeeper, botclient.Point{X: gludioGK.X - 100, Y: gludioGK.Y}, 0)
	if n := travelFrames(s.played(botclient.VisitShunFor - time.Minute)); n != 0 {
		t.Fatalf("%d frames of a hop while the gatekeeper is left alone, want none", n)
	}
	if got := giveUps(reg, s, "trip/request/unanswered"); got != 1 {
		t.Fatalf("refused trips = %d, want 1", got)
	}
	if n := travelFrames(s.played(3 * time.Minute)); n == 0 {
		t.Fatal("no hop once the wait was over")
	}
}

// Features: townhops, idle.
//
// A town bot with no farming spots drifts around the town nearest it, not
// around where it logged in: from the field it walks toward the town. A bot
// that does not hop drifts around where it logged in.
func TestSpecTownHopIdleDrift(t *testing.T) {
	field := botclient.Point{X: gludioGK.X + 3500, Y: gludioGK.Y}
	tests := []struct {
		name string
		hops bool
		// near is the point the first drift moves toward.
		near botclient.Point
	}{
		{name: "a town bot", hops: true, near: gludioGK},
		{name: "a bot that does not hop", near: field},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := hopConfig(t, 24*time.Hour)
			cfg.Nav = flatNav(t, gludioSpawn, gludioGK, gludinGK, field)
			cfg.Persona.IdleChance, cfg.Persona.IdleRadius = 1, 400
			cfg.Persona.Emotes = nil
			if !tc.hops {
				cfg.Persona.Town.HopMin, cfg.Persona.Town.HopMax = 0, 0
			}
			s := newSpec(t, cfg)
			s.skipsUndecoded = true
			self := me(0, 20, 0)
			self.Pos = field
			s.enter(self)
			var drifts []botwire.ClientMoveBackwardToLocation
			for _, f := range s.played(10 * time.Minute) {
				if p, _ := botwire.DecodeClientPacket(f.Frame); f.Rule == "idle" {
					if m, ok := p.(botwire.ClientMoveBackwardToLocation); ok {
						drifts = append(drifts, m)
					}
				}
			}
			if len(drifts) == 0 {
				t.Fatal("no drift in ten minutes")
			}
			dist := func(p botwire.Point, to botclient.Point) float64 {
				return math.Hypot(float64(p.X-to.X), float64(p.Y-to.Y))
			}
			// The first segment of the first drift heads for the town, or stays
			// round the bot's anchor.
			if got, start := dist(drifts[0].To, tc.near), dist(botwire.Point{X: field.X, Y: field.Y}, tc.near); tc.hops && got >= start || !tc.hops && got > 400 {
				t.Fatalf("first drift ends %.0f from %v (the bot started %.0f away), want it toward it", got, tc.near, start)
			}
		})
	}
}

// spotAtPoint is a spot of levels 8-12 centred at p.
func spotAtPoint(name string, p botclient.Point) datapack.Spot {
	return datapack.Spot{Maker: name, Center: datapack.Point{X: p.X, Y: p.Y}, MinLevel: 8, MaxLevel: 12, MaximumNPCs: 9}
}

// rotator is a level 10 town bot with a spot registry of spots that rotates
// between town spells of stay and farming spells of an hour, with the idle
// spell to its hop set to hop.
func rotator(t *testing.T, stay, hop time.Duration, spots ...datapack.Spot) *spec {
	t.Helper()
	cfg := hopConfig(t, hop)
	cfg.Persona.Town.StayMin, cfg.Persona.Town.StayMax = stay, stay
	cfg.Persona.Town.FarmMin, cfg.Persona.Town.FarmMax = time.Hour, time.Hour
	places := []botclient.Point{gludioSpawn, gludioGK, gludinGK, otherTown}
	for _, sp := range spots {
		places = append(places, botclient.Point{X: sp.Center.X, Y: sp.Center.Y})
	}
	cfg.Nav = flatNav(t, places...)
	cfg.Spots = botclient.NewSpotRegistry(spots, 1)
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	self := me(0, 10, 0)
	self.Pos = gludioSpawn
	s.enter(self, itemGained(adenaStackID, adenaItem, 100000),
		botclient.NPCInfo{ObjectID: hopKeeper, NPCID: botclient.GatekeeperNPC, Pos: gludioGK})
	return s
}

// Features: townhops, spots.
//
// A town bot with a spot registry rotates: it walks to no spot in its town
// spell, and does once the spell is over. A persona with no town spell
// farms from the start.
func TestSpecTownRotation(t *testing.T) {
	near := spotAtPoint("by gludio", botclient.Point{X: gludioSpawn.X + 800, Y: gludioSpawn.Y})
	tests := []struct {
		name string
		stay time.Duration
	}{
		{name: "a town spell", stay: 10 * time.Minute},
		{name: "no town spell", stay: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := rotator(t, tc.stay, 24*time.Hour, near)
			if got := s.rulesFor(9 * time.Minute)["spot"] > 0; got != (tc.stay == 0) {
				t.Fatalf("walks to a spot in the first nine minutes = %v, want %v", got, tc.stay == 0)
			}
			if s.rulesFor(3 * time.Minute)["spot"] == 0 {
				t.Fatal("no walk to a spot after the town spell")
			}
		})
	}
}

// Features: townhops, spots.
//
// A rotating bot takes its hop only to a town it can farm from: the hop due in
// its town spell goes to the town with a spot of its level within the wander
// of the landing, and is no hop at all when no town has one.
func TestSpecTownRotationHop(t *testing.T) {
	tests := []struct {
		name string
		spot botclient.Point
		want bool
	}{
		{name: "a spot by the other town", spot: botclient.Point{X: otherTown.X + 500, Y: otherTown.Y}, want: true},
		{name: "a spot far from any town", spot: botclient.Point{X: gludioGK.X, Y: gludioGK.Y + 90000}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := rotator(t, 10*time.Minute, 30*time.Second, spotAtPoint("spot", tc.spot))
			if got := travelFrames(s.played(5*time.Minute)) > 0; got != tc.want {
				t.Fatalf("hops in the town spell = %v, want %v", got, tc.want)
			}
		})
	}
}

// Features: townhops, orders.
//
// An order to a spot (go) ends a rotating bot's town spell at once: the bot
// walks to the spot long before its spell would have been over.
func TestSpecTownRotationOrder(t *testing.T) {
	const name = "by gludio"
	s := rotator(t, 10*time.Minute, 24*time.Hour, spotAtPoint(name, botclient.Point{X: gludioSpawn.X + 800, Y: gludioSpawn.Y}))
	if n := s.rulesFor(time.Minute)["spot"]; n != 0 {
		t.Fatalf("%d walks to a spot in the town spell, want none", n)
	}
	if err := s.order(botclient.Command{Kind: botclient.CommandGo, Arg: name}); err != nil {
		t.Fatalf("order refused: %v", err)
	}
	if n := s.rulesFor(30 * time.Second)["spot"]; n == 0 {
		t.Fatal("no walk to the spot after the order")
	}
}

// Features: townhops.
//
// The town persona hops between 10 and 30 minutes after its first decision:
// not in the first nine, and by the thirty-first.
func TestSpecTownPersonaHops(t *testing.T) {
	cfg := hopConfig(t, time.Minute)
	cfg.Persona = botclient.TownPersona()
	cfg.Persona.IdleChance = 0
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Persona.Gear = botclient.GearPolicy{}
	cfg.Persona.Town.Reach = 8000
	s := hopper(t, cfg, 100000)
	if n := travelFrames(s.played(9 * time.Minute)); n != 0 {
		t.Fatalf("%d frames of a hop within nine minutes, want none", n)
	}
	if n := travelFrames(s.played(22 * time.Minute)); n == 0 {
		t.Fatal("no hop within thirty-one minutes")
	}
}
