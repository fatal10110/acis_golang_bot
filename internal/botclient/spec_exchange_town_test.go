package botclient_test

// The supply trip of a shadow rental or an exchange (multisell_town.go, #913,
// #925): the town the bot's Scroll of Escape lands it in is not the one that
// rents or exchanges, so it takes the gatekeeper on, its fare paid on top of
// the price from the adena over the gear floor. The places and the
// gatekeepers are the Turek spot's (spec_escape_town_test.go): Gludio, where
// the scroll lands, and Gludin.

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The purse of the town specs: the gear floor is the persona's KeepAdena, the
// gatekeeper's teleport (turekMap) costs 1000, and a rental's row 87600 before
// the castle tax.
const (
	msTownFloor = 50000
	msTownFare  = 1000
)

// msTownBot is a bot of the town specs: its class, level and Expertise grade,
// and what it carries besides the adena and the Scroll of Escape.
type msTownBot struct {
	class, level, grade int32
	items               []botclient.Item
	// set changes the persona, after changes the history after the entry.
	set   func(*botclient.BrainConfig)
	after func(*spec)
	// visit, when set, receives the first frame of the shadow rule, the
	// rental's visit from where the bot stands.
	visit *botwire.ClientPacket
}

// msTownTrip enters bot at the Turek spot with adena and a Scroll of Escape on
// the game data travel, and reports whether it starts the supply trip within
// two minutes: the scroll read under rule supply, the only way a bot at the
// spot leaves it for town. The spec goes on from there.
func msTownTrip(t *testing.T, nv *botclient.Nav, travel *botclient.TravelMap, bot msTownBot, adena int32) (*spec, bool) {
	t.Helper()
	cfg := msConfig(t, travel)
	cfg.Persona.Newbie.MaxLevel, cfg.Persona.Potions = 0, nil
	cfg.Persona.Gear.KeepAdena = msTownFloor
	cfg.Nav = nv
	// Each town has a spot of the bot's level near it, off the navigation, so a
	// gatekeeper's landing there strands nobody.
	spot := func(name string, x, y int32) datapack.Spot {
		return datapack.Spot{Maker: name, Center: datapack.Point{X: x, Y: y}, MinLevel: int(bot.level) - 2, MaxLevel: int(bot.level) + 2, MaximumNPCs: 9}
	}
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		spot("gludio15_1721_03m1", turek.X, turek.Y),
		spot("gludin", gludinGK.X-30000, gludinGK.Y),
		spot("gludio", gludioGK.X+30000, gludioGK.Y),
	}, 1)
	if bot.set != nil {
		bot.set(&cfg)
	}
	self := me(bot.class, bot.level, 0)
	self.Pos, self.MaxLoad = turek, 100000
	scroll := botclient.Item{ObjectID: scrollEscapeObj, TemplateID: scrollEscape, Count: 1}
	items := append([]botclient.Item{msAdena(adena), scroll}, bot.items...)
	s := newSpec(t, cfg)
	s.enter(self, msExpertise(bot.grade), botclient.ItemList{Items: items})
	if bot.after != nil {
		bot.after(s)
	}
	// A second at a time: the trip waits for the scroll to land the bot.
	for range 120 {
		for _, f := range s.played(time.Second) {
			if f.Rule != "supply" && f.Rule != "shadow" {
				continue
			}
			p, err := botwire.DecodeClientPacket(f.Frame)
			if err != nil {
				t.Fatal(err)
			}
			if f.Rule == "shadow" {
				if bot.visit != nil && *bot.visit == nil {
					*bot.visit = p
				}
				continue
			}
			if use, ok := p.(botwire.ClientUseItem); !ok || use.ObjectID != scrollEscapeObj {
				t.Fatalf("the first supply frame is %#v, want the Scroll of Escape read", p)
			}
			return s, true
		}
	}
	return s, false
}

// msRidesToGludin plays a trip that has read its scroll on to Gludin: the
// scroll lands the bot in Gludio, it walks to the gatekeeper, talks, asks its
// list and takes the one destination, and the teleport lands it in Gludin.
func (s *spec) msRidesToGludin() {
	s.t.Helper()
	const gk int32 = 0x20000009
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludioSpawn},
		botclient.NPCInfo{ObjectID: gk, NPCID: botclient.GatekeeperNPC, Pos: gludioGK})
	s.walksTo(botwire.ClientMoveBackwardToLocation{}, func(at botclient.Point) bool {
		return math.Hypot(float64(at.X-gludioGK.X), float64(at.Y-gludioGK.Y)) < 400
	})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.MyTargetSelected{ObjectID: gk})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.NpcHtmlMessage{ObjectID: gk, HTML: botclient.GatekeeperPage(gk)})
	s.until(time.Minute, botwire.ClientRequestBypassToServer{})
	s.feed(botclient.NpcHtmlMessage{ObjectID: gk, HTML: botclient.GatekeeperList(gk, 0)})
	s.until(time.Minute, botwire.ClientRequestBypassToServer{})
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludinGK})
}

// msTownFlatNav is flat ground under Gludio, its gatekeeper and the walk to
// Gludin, as the escape specs stand on.
func msTownFlatNav(t *testing.T) *botclient.Nav {
	t.Helper()
	places := []botclient.Point{gludioSpawn, gludioGK}
	for i := range int32(6) {
		places = append(places, botclient.Point{X: turek.X + (gludinGK.X-turek.X)*i/5, Y: turek.Y + (gludinGK.Y-turek.Y)*i/5})
	}
	return botclient.FixtureFlatNav(t, places...)
}

// Features: multisell, gear, supplytrip.
//
// A level 42 bot wearing the D sword, with the adena for a shadow sword and
// no live shadow weapon, takes a supply trip to the town of the merchant that
// rents at its level when the adena over the gear floor pay the row and the
// gatekeeper's fare: the scroll lands it in Gludio, it takes the gatekeeper
// to Gludin, and there the rental rule walks to the merchant. It does not
// start the trip one adena short of the price and the fare, or when the fare
// is over what the persona pays a trip (Travel.MaxPrice). A merchant in the
// town the scroll lands in asks no fare; one in reach of the spot is visited
// from where the bot stands: the shadow rule walks to its spawn, with no trip.
// A bot that itself leads a party of a player farms its spot and takes no trip
// either (the party guard of multisellTown, which a bot of a party of its own
// kind would pass).
func TestSpecShadowTownTrip(t *testing.T) {
	nv := msTownFlatNav(t)
	price := int32(msTownFloor + botclient.ShadowPrice)
	worn := []botclient.Item{msWeapon(220, botclient.MultisellArtisansSword, true)}
	kept := msWeapon(220, botclient.MultisellArtisansSword, false)
	reach := botclient.Point{X: turek.X + 500, Y: turek.Y}
	tests := []struct {
		name   string
		adena  int32
		seller botclient.Point
		bot    msTownBot
		want   bool
		visit  bool
	}{
		{name: "the price and the fare", adena: price + msTownFare, seller: gludinGK, want: true},
		{name: "one adena short of the fare", adena: price + msTownFare - 1, seller: gludinGK},
		{
			name: "the fare at the persona's price", adena: price + msTownFare, seller: gludinGK, want: true,
			bot: msTownBot{set: func(c *botclient.BrainConfig) { c.Persona.Travel.MaxPrice = msTownFare }},
		},
		{
			name: "the fare over the persona's price", adena: 1000000, seller: gludinGK,
			bot: msTownBot{set: func(c *botclient.BrainConfig) { c.Persona.Travel.MaxPrice = msTownFare - 1 }},
		},
		{name: "rented where the scroll lands: no fare", adena: price, seller: gludioGK, want: true},
		{name: "a merchant in reach of the spot: visited, no trip", adena: 1000000, seller: reach, visit: true},
		{
			name: "leading a party of a player", adena: 1000000, seller: gludinGK,
			bot: msTownBot{after: func(s *spec) {
				s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{leaderRow}})
			}},
		},
		{name: "multisell out of the feature set", adena: 1000000, seller: gludinGK, bot: msTownBot{set: botclient.WithoutMultisell}},
		{name: "a live shadow weapon worn", adena: 1000000, seller: gludinGK, bot: msTownBot{items: []botclient.Item{kept, botclient.ShadowWorn(200)}}},
		{name: "a shadow weapon due for renewal: decided at a visit", adena: 1000000, seller: gludinGK, bot: msTownBot{items: []botclient.Item{kept, botclient.ShadowWorn(100)}}},
		{name: "a shadow weapon carried", adena: 1000000, seller: gludinGK, bot: msTownBot{items: []botclient.Item{msWeapon(220, botclient.MultisellArtisansSword, true), botclient.ShadowSpare()}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bot := tt.bot
			bot.class, bot.level, bot.grade = 0, botclient.ShadowBand, 2
			if bot.items == nil {
				bot.items = worn
			}
			var first botwire.ClientPacket
			bot.visit = &first
			_, got := msTownTrip(t, nv, botclient.ShadowTown(turekMap(gludioGK), tt.seller), bot, tt.adena)
			if got != tt.want {
				t.Fatalf("a supply trip within two minutes = %v, want %v", got, tt.want)
			}
			if tt.visit {
				walk, ok := first.(botwire.ClientMoveBackwardToLocation)
				if !ok || botclient.Dist2D(botclient.Point(walk.To), tt.seller) >= botclient.Dist2D(turek, tt.seller) {
					t.Fatalf("first frame of the shadow rule = %#v, want a step toward the merchant's spawn %v", first, tt.seller)
				}
			}
		})
	}
}

// Features: multisell, gear, supplytrip.
//
// The trip of a rental ends at the merchant: through Gludio's gatekeeper to
// Gludin, where the rental rule, not another errand, walks to the merchant in
// sight.
func TestSpecShadowTownTripVisit(t *testing.T) {
	nv := msTownFlatNav(t)
	bot := msTownBot{class: 0, level: botclient.ShadowBand, grade: 2, items: []botclient.Item{msWeapon(220, botclient.MultisellArtisansSword, true)}}
	s, ok := msTownTrip(t, nv, botclient.ShadowTown(turekMap(gludioGK), gludinGK), bot, msTownFloor+botclient.ShadowPrice+msTownFare)
	if !ok {
		t.Fatal("no supply trip")
	}
	s.msRidesToGludin()
	s.feed(botclient.NPCInfo{ObjectID: botclient.ShadowMerchantObj, NPCID: botclient.ShadowMerchantNPC, Pos: botclient.Point{X: gludinGK.X + 100, Y: gludinGK.Y}})
	s.msWant("shadow", time.Minute, botwire.ClientAction{ObjectID: botclient.ShadowMerchantObj, Origin: botwire.Point(gludinGK)})
}

// Features: multisell, gear, supplytrip.
//
// A bot carrying every ingredient of the D dual takes a supply trip to the
// town of the blacksmith, the row taking no adena: the adena over the gear
// floor pay the gatekeeper's fare alone, and one adena short of it the bot
// stays. With a crystal missing there is no exchange to travel for. In Gludin
// the exchange rule walks to the blacksmith.
func TestSpecExchangeTownTrip(t *testing.T) {
	nv := msTownFlatNav(t)
	ready := append([]botclient.Item{botclient.DualCrystalStack(botclient.DualCrystals)}, botclient.DualSwords...)
	short := append([]botclient.Item{botclient.DualCrystalStack(botclient.DualCrystals - 1)}, botclient.DualSwords...)
	tests := []struct {
		name  string
		adena int32
		items []botclient.Item
		want  bool
	}{
		{name: "the fare alone", adena: msTownFloor + msTownFare, items: ready, want: true},
		{name: "one adena short of the fare", adena: msTownFloor + msTownFare - 1, items: ready},
		{name: "a crystal short: no exchange to travel for", adena: 1000000, items: short},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bot := msTownBot{class: 2, level: botclient.DualLevel, grade: 1, items: tt.items}
			s, got := msTownTrip(t, nv, botclient.DualTown(turekMap(gludioGK), gludinGK), bot, tt.adena)
			if got != tt.want {
				t.Fatalf("a supply trip within two minutes = %v, want %v", got, tt.want)
			}
			if !got {
				return
			}
			s.msRidesToGludin()
			s.feed(botclient.NPCInfo{ObjectID: botclient.DualSmithObj, NPCID: botclient.DualSmithNPC, Pos: botclient.Point{X: gludinGK.X + 100, Y: gludinGK.Y}})
			s.msWant("exchange", time.Minute, botwire.ClientAction{ObjectID: botclient.DualSmithObj, Origin: botwire.Point(gludinGK)})
		})
	}
}
