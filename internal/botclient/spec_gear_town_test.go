package botclient_test

// The gear goal's town (gear_town.go, #880): the supply trip that fetches a
// piece of gear goes to the town that sells it, and the gatekeeper's fare is
// paid from the adena over the gear floor, on top of the price.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The gear town specs' purse: the sword of turekMap costs 1000 and the
// gatekeeper's teleport 1000, and the gear floor is the persona's KeepAdena.
const (
	gearTownPrice = 1000
	gearTownFare  = 1000
	gearTownFloor = 50000
)

// gearTownTrip enters a level 10 bot at the Turek spot with a Scroll of
// Escape and adena adena, the sword for sale at seller, its persona set by
// set, and reports whether it starts the supply trip for the sword within the
// time it takes: the scroll read under rule supply. It is the only way a
// bot at the spot leaves it for town.
func gearTownTrip(t *testing.T, nv *botclient.Nav, seller botclient.Point, adena int32, set func(*botclient.BrainConfig, *botclient.UserInfo)) bool {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Persona.Shop.Restock, cfg.Persona.Shop.Soulshots, cfg.Persona.Shop.Spiritshots = nil, botclient.ShotStock{}, botclient.ShotStock{}
	cfg.Persona.Potions = nil
	cfg.Persona.Gear.KeepAdena = gearTownFloor
	cfg.Nav, cfg.Travel = nv, turekMap(seller)
	// Each town has a spot of the bot's level near it, off the navigation, so
	// a gatekeeper's landing there strands nobody (wayBack).
	spot := func(name string, x, y int32) datapack.Spot {
		return datapack.Spot{Maker: name, Center: datapack.Point{X: x, Y: y}, MinLevel: 8, MaxLevel: 12, MaximumNPCs: 9}
	}
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		spot("gludio15_1721_03m1", turek.X, turek.Y),
		spot("gludin", gludinGK.X-30000, gludinGK.Y),
		spot("gludio", gludioGK.X+30000, gludioGK.Y),
	}, 1)
	self := me(0, 10, 0)
	self.Pos, self.MaxLoad = turek, 100000
	if set != nil {
		set(&cfg, &self)
	}
	s := newSpec(t, cfg)
	s.enter(self, itemGained(0x30000002, 57, adena), itemGained(scrollEscapeObj, scrollEscape, 1))
	for _, f := range s.played(2 * time.Minute) {
		if f.Rule != "supply" {
			continue
		}
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			t.Fatal(err)
		}
		if use, ok := p.(botwire.ClientUseItem); !ok || use.ObjectID != scrollEscapeObj {
			t.Fatalf("the first supply frame is %#v, want the Scroll of Escape read", p)
		}
		return true
	}
	return false
}

// Features: trip, supplytrip, gear.
//
// TestSpecGearTownFare: a bot at the Turek spot goes to town for the sword
// only Gludin sells, by a Scroll of Escape that lands it in Gludio and the
// Gludio gatekeeper's teleport on to Gludin, when its adena over the gear
// floor pay the sword and the fare, and does not go when they fall one adena
// short of the two or when the fare is over what the persona pays a trip
// (Travel.MaxPrice). A sword sold where the scroll lands asks no fare. A bot
// with karma starts no supply trip at all (the rule table skips rule supply,
// rules.go), the fare's gatekeeper check is not reached: that row stays
// white-box in TestGearTown.
func TestSpecGearTownFare(t *testing.T) {
	places := []botclient.Point{gludioSpawn, gludioGK}
	for i := range int32(6) {
		places = append(places, botclient.Point{X: turek.X + (gludinGK.X-turek.X)*i/5, Y: turek.Y + (gludinGK.Y-turek.Y)*i/5})
	}
	nv := botclient.FixtureFlatNav(t, places...)
	tests := []struct {
		name   string
		seller botclient.Point
		adena  int32
		set    func(*botclient.BrainConfig, *botclient.UserInfo)
		want   bool
	}{
		{name: "the price and the fare", seller: gludinGK, adena: gearTownFloor + gearTownPrice + gearTownFare, want: true},
		{name: "one adena short of the fare", seller: gludinGK, adena: gearTownFloor + gearTownPrice + gearTownFare - 1},
		{name: "the fare at the persona's price", seller: gludinGK, adena: gearTownFloor + gearTownPrice + gearTownFare, want: true, set: func(c *botclient.BrainConfig, _ *botclient.UserInfo) { c.Persona.Travel.MaxPrice = gearTownFare }},
		{name: "the fare over the persona's price", seller: gludinGK, adena: 1000000, set: func(c *botclient.BrainConfig, _ *botclient.UserInfo) { c.Persona.Travel.MaxPrice = gearTownFare - 1 }},
		{name: "karma: no supply trip at all", seller: gludioGK, adena: 1000000, set: func(_ *botclient.BrainConfig, u *botclient.UserInfo) { u.Karma = 1 }},
		{name: "sold where the scroll lands: no fare", seller: gludioGK, adena: gearTownFloor + gearTownPrice, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gearTownTrip(t, nv, tt.seller, tt.adena, tt.set); got != tt.want {
				t.Fatalf("a supply trip within two minutes = %v, want %v", got, tt.want)
			}
		})
	}
}
