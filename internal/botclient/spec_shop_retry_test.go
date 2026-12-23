package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Features: shop.
//
// A search that found no merchant in reach waits the retry gap, and a
// loading-screen teleport ends that wait: the landing is a new place, a new
// search (#1451). The gap of a visit that ended or gave up stays, and so does
// the one a fast teleport (a correction in place) finds.
func TestSpecShopRetryAfterTeleport(t *testing.T) {
	// The grocer's spawn (5000, 0) is beyond the reach of the origin, and
	// within it of the landing.
	landing := botclient.Point{X: 4500}
	searched := func(t *testing.T) *spec {
		t.Helper()
		cfg := shopConfig(t)
		cfg.Persona.Shop.Reach = 4999
		s := newSpec(t, cfg)
		s.enter(me(botclient.ClassHumanMystic, 15, 0), carrying(adena(5000), potions(2), skins))
		if n := s.visits(10 * time.Second); n != 0 {
			t.Fatalf("%d frames of the shop with no merchant in reach, want none", n)
		}
		return s
	}
	t.Run("a search with no merchant, then a teleport", func(t *testing.T) {
		s := searched(t)
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: landing})
		if w := s.walks(30 * time.Second); w.To.X <= landing.X {
			t.Fatalf("walk to %v, want it toward the grocer at %v", w.To, grocerSpawn)
		}
	})
	t.Run("a search with no merchant, then a fast teleport", func(t *testing.T) {
		s := searched(t)
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: landing, Fast: true})
		if n := s.visits(botclient.ShopRetry - time.Minute); n != 0 {
			t.Fatalf("%d frames of the shop before shopRetry, want none", n)
		}
		s.walks(2 * time.Minute)
	})
	t.Run("a visit given up, then a teleport", func(t *testing.T) {
		// The grocer is west of the wall of the split ground, the landing and
		// trader Poesia (30315, list 68) east of it.
		const poesiaNPC int32 = 30315
		poesia, east := botclient.Point{X: 9400, Y: 1000}, botclient.Point{X: 9000, Y: 1000}
		nav, _, _ := botclient.FixtureGateTrip(t)
		cfg := shopConfig(t)
		cfg.Nav = nav
		botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {grocerSpawn}, poesiaNPC: {poesia}},
			grocerBuyList, datapack.BuyList{ID: 68, NPCID: poesiaNPC, Products: []datapack.Product{{ItemID: botclient.LesserPotion, Price: 103}}})
		s := newSpec(t, cfg)
		s.enter(me(botclient.ClassHumanMystic, 15, 0), carrying(adena(5000), potions(2), skins))
		s.walks(5 * time.Second)
		// The grocer is not at its spawn: the visit gives up, leaves it alone
		// and waits shopRetry.
		s.feed(placed(botclient.Point{X: 4800}))
		if n := s.visits(10 * time.Second); n != 0 {
			t.Fatalf("%d frames of the shop at an empty spawn, want the visit over", n)
		}
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: east})
		if n := s.visits(botclient.ShopRetry - time.Minute); n != 0 {
			t.Fatalf("%d frames of the shop before shopRetry, want none", n)
		}
		if w := s.walks(2 * time.Minute); w.To.X < east.X {
			t.Fatalf("walk to %v, want it toward Poesia at %v", w.To, poesia)
		}
	})
}
