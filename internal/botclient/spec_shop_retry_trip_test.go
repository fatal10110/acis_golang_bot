package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Features: shop, supplytrip, gear.
//
// TestSpecShopRetryKeptOnATripLanding: the landing of a supply trip that goes
// on does not end the retry gap of a search that found no merchant (#1451). A
// bot farming the Turek spot searches for a merchant in reach and finds none;
// the Scroll of Escape lands it in Gludio, whose merchant sells a weaker sword
// than the goal's, which only Gludin sells. The trip goes on to the Gludio
// gatekeeper for Gludin; a visit to the Gludio merchant on the way would come
// before the hop.
func TestSpecShopRetryKeptOnATripLanding(t *testing.T) {
	const (
		weakNPC int32 = 30082
		weakObj int32 = 0x2000000a
		gkObj   int32 = 0x20000009
		weak    int32 = 6
	)
	places := []botclient.Point{gludioSpawn, gludioGK}
	for i := range int32(6) {
		places = append(places, botclient.Point{X: turek.X + (gludinGK.X-turek.X)*i/5, Y: turek.Y + (gludinGK.Y-turek.Y)*i/5})
	}
	at := func(p botclient.Point) []datapack.Position { return []datapack.Position{{X: p.X, Y: p.Y}} }
	to := func(p botclient.Point) []travel.Teleport {
		return []travel.Teleport{{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: int(p.X), Y: int(p.Y)}}}
	}
	const gludinKeeper = botclient.GatekeeperNPC + 1
	const goalNPC int32 = 30081
	sword := func(id, price int32, patk float64) datapack.Item {
		return datapack.Item{ID: id, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: price, Stats: datapack.Stats{PAtk: patk, PAtkSpd: 379}}
	}
	cfg := specConfig()
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Persona.Shop.Restock, cfg.Persona.Shop.Soulshots, cfg.Persona.Shop.Spiritshots = nil, botclient.ShotStock{}, botclient.ShotStock{}
	cfg.Persona.Potions = nil
	cfg.Persona.Gear.KeepAdena = 50000
	cfg.Nav = botclient.FixtureFlatNav(t, places...)
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			botclient.GatekeeperNPC: {ID: botclient.GatekeeperNPC, Type: "Gatekeeper"},
			gludinKeeper:            {ID: gludinKeeper, Type: "Gatekeeper"},
			goalNPC:                 {ID: goalNPC, Type: "Merchant"},
			weakNPC:                 {ID: weakNPC, Type: "Merchant"},
		},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			{NPCID: botclient.GatekeeperNPC, Positions: at(gludioGK)},
			{NPCID: gludinKeeper, Positions: at(gludinGK)},
			{NPCID: goalNPC, Positions: at(gludinGK)},
			{NPCID: weakNPC, Positions: at(gludioGK)},
		}}}},
		Teleports: travel.TeleportTable{int(botclient.GatekeeperNPC): to(gludinGK), int(gludinKeeper): to(gludioGK)},
		Items:     map[int32]datapack.Item{turekSword: sword(turekSword, 1000, 40), weak: sword(weak, 600, 20)},
		BuyLists: []datapack.BuyList{
			{ID: 1, NPCID: goalNPC, Products: []datapack.Product{{ItemID: turekSword, Price: 1000}}},
			{ID: 2, NPCID: weakNPC, Products: []datapack.Product{{ItemID: weak, Price: 600}}},
		},
		Restarts: &restart.Table{Points: []restart.Point{{
			Name: "gludio_castle_town", MapRegions: []location.Point{{X: 18, Y: 21}},
			Points: []location.Location{{X: int(gludioSpawn.X), Y: int(gludioSpawn.Y)}},
		}}},
	}, botclient.SupplyConfig{})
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
	s.enter(self, itemGained(0x30000002, 57, 52000), itemGained(scrollEscapeObj, scrollEscape, 1))
	use := s.until(time.Minute, botwire.ClientUseItem{}).(botwire.ClientUseItem)
	if use.ObjectID != scrollEscapeObj {
		t.Fatalf("read item %#x, want the Scroll of Escape", use.ObjectID)
	}
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludioSpawn},
		botclient.NPCInfo{ObjectID: gkObj, NPCID: botclient.GatekeeperNPC, Pos: gludioGK},
		botclient.NPCInfo{ObjectID: weakObj, NPCID: weakNPC, Pos: gludioGK})
	var onward, shopped bool
	for range 60 {
		for _, p := range s.framesFor(time.Second) {
			switch p := p.(type) {
			case botwire.ClientMoveBackwardToLocation:
				s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(p.Origin), Dest: botclient.Point(p.To)})
			case botwire.ClientAction:
				onward = onward || p.ObjectID == gkObj
				shopped = shopped || p.ObjectID == weakObj
			}
		}
	}
	if shopped {
		t.Errorf("clicked the Gludio merchant on the way, want the retry gap kept")
	}
	if !onward {
		t.Errorf("went on to the Gludio gatekeeper = false, want true")
	}
}
