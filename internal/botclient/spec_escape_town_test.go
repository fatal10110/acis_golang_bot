package botclient_test

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Features: supply trip, gear, travel. #1077: a supply trip that starts with
// a Scroll of Escape plans from the town the scroll lands in, which is the
// restart point's and not always the nearest.

// The places of #1077 (aCis_datapack spawnlist and restartPointAreas.xml):
// the Turek spot of maker gludio15_1721_03m1 is nearest Gludin, and its
// region, gludio_castle_town, lands in Gludio. All on flat ground at height 0.
var (
	turek       = botclient.Point{X: -63281, Y: 101365}
	gludinGK    = botclient.Point{X: -80752, Y: 149776}
	gludioGK    = botclient.Point{X: -12736, Y: 122816}
	gludioSpawn = botclient.Point{X: -14288, Y: 122752}
)

const (
	scrollEscape    int32 = 736
	scrollEscapeObj int32 = 0x30000010
	turekSword      int32 = 5
)

// turekMap is the Turek spot's two towns, the gatekeeper of each taking the
// bot to the other, the merchant of the one sword at seller, and the restart
// point of the spot's map tile.
func turekMap(seller botclient.Point) *botclient.TravelMap {
	const merchant int32 = 30081
	at := func(p botclient.Point) []datapack.Position { return []datapack.Position{{X: p.X, Y: p.Y}} }
	to := func(p botclient.Point) []travel.Teleport {
		return []travel.Teleport{{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: int(p.X), Y: int(p.Y)}}}
	}
	// The other gatekeeper is a second template: one NPC has one page.
	const gludinKeeper = botclient.GatekeeperNPC + 1
	return botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			botclient.GatekeeperNPC: {ID: botclient.GatekeeperNPC, Type: "Gatekeeper"},
			gludinKeeper:            {ID: gludinKeeper, Type: "Gatekeeper"},
			merchant:                {ID: merchant, Type: "Merchant"},
		},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			{NPCID: botclient.GatekeeperNPC, Positions: at(gludioGK)},
			{NPCID: gludinKeeper, Positions: at(gludinGK)},
			{NPCID: merchant, Positions: at(seller)},
		}}}},
		Teleports: travel.TeleportTable{int(botclient.GatekeeperNPC): to(gludinGK), int(gludinKeeper): to(gludioGK)},
		Items:     map[int32]datapack.Item{turekSword: {ID: turekSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 1000, Stats: datapack.Stats{PAtk: 20, PAtkSpd: 379}}},
		BuyLists:  []datapack.BuyList{{ID: 1, NPCID: merchant, Products: []datapack.Product{{ItemID: turekSword, Price: 1000}}}},
		Restarts: &restart.Table{Points: []restart.Point{{
			Name: "gludio_castle_town", MapRegions: []location.Point{{X: 18, Y: 21}},
			Points: []location.Location{{X: int(gludioSpawn.X), Y: int(gludioSpawn.Y)}},
		}}},
	}, botclient.SupplyConfig{})
}

// TestSpecEscapeTownGearTrip: a bot farming the Turek spot goes to town for a
// sword it can pay for. With a Scroll of Escape it lands in Gludio: it takes
// the Gludio gatekeeper on to Gludin, the nearest town of the spot, when only
// Gludin sells the sword, and stays in Gludio when Gludio sells it. Without
// a scroll it walks, to the nearest town.
func TestSpecEscapeTownGearTrip(t *testing.T) {
	// The walk to Gludin is built over too, step by step along it.
	places := []botclient.Point{gludioSpawn, gludioGK}
	for i := range int32(6) {
		places = append(places, botclient.Point{X: turek.X + (gludinGK.X-turek.X)*i/5, Y: turek.Y + (gludinGK.Y-turek.Y)*i/5})
	}
	nv := botclient.FixtureFlatNav(t, places...)
	tests := []struct {
		name           string
		seller         botclient.Point
		scroll, onward bool
	}{
		{name: "sold in the nearest town: on from where the scroll lands", seller: gludinGK, scroll: true, onward: true},
		{name: "sold where the scroll lands: stays", seller: gludioGK, scroll: true},
		{name: "no scroll: walks to the nearest town", seller: gludinGK},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Newbie.MaxLevel = 0
			cfg.Persona.Shop.Restock, cfg.Persona.Shop.Soulshots, cfg.Persona.Shop.Spiritshots = nil, botclient.ShotStock{}, botclient.ShotStock{}
			cfg.Persona.Potions = nil
			cfg.Nav, cfg.Travel = nv, turekMap(tc.seller)
			// Each town has a spot of the bot's level near it, off the
			// navigation, so a gatekeeper's landing there strands nobody.
			spot := func(name string, x, y int32) datapack.Spot {
				return datapack.Spot{Maker: name, Center: datapack.Point{X: x, Y: y}, MinLevel: 8, MaxLevel: 12, MaximumNPCs: 9}
			}
			cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
				spot("gludio15_1721_03m1", turek.X, turek.Y),
				spot("gludin", gludinGK.X-30000, gludinGK.Y),
				spot("gludio", gludioGK.X+30000, gludioGK.Y),
			}, 1)
			s := newSpec(t, cfg)
			self := me(0, 10, 0)
			self.Pos, self.MaxLoad = turek, 100000
			items := []botclient.Event{self, itemGained(0x30000002, 57, 100000)}
			if tc.scroll {
				items = append(items, itemGained(scrollEscapeObj, scrollEscape, 1))
			}
			s.enter(items...)

			if !tc.scroll {
				var walk bool
				for _, p := range s.framesFor(time.Minute) {
					if p, ok := p.(botwire.ClientMoveBackwardToLocation); ok {
						walk = walk || closerTo(botclient.Point(p.To), gludinGK, turek)
					}
				}
				if !walk {
					t.Errorf("no walk for Gludin")
				}
				return
			}
			use := s.until(time.Minute, botwire.ClientUseItem{}).(botwire.ClientUseItem)
			if use.ObjectID != scrollEscapeObj {
				t.Fatalf("read item %#x, want the Scroll of Escape", use.ObjectID)
			}
			// The scroll lands the bot in Gludio, beside its gatekeeper.
			const gkObj int32 = 0x20000009
			s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludioSpawn},
				botclient.NPCInfo{ObjectID: gkObj, NPCID: botclient.GatekeeperNPC, Pos: gludioGK})
			var onward bool
			for range 60 {
				for _, p := range s.framesFor(time.Second) {
					switch p := p.(type) {
					case botwire.ClientMoveBackwardToLocation:
						s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(p.Origin), Dest: botclient.Point(p.To)})
					case botwire.ClientAction:
						onward = onward || p.ObjectID == gkObj
					}
				}
			}
			if onward != tc.onward {
				t.Errorf("went on to the Gludio gatekeeper = %v, want %v", onward, tc.onward)
			}
		})
	}
}

// closerTo reports p nearer to town than from is by more than 1000.
func closerTo(p, town, from botclient.Point) bool {
	d := func(a, b botclient.Point) float64 { return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)) }
	return d(p, town) < d(from, town)-1000
}
