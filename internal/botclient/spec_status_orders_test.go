package botclient_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: status, demand.
//
// The bots of one registry share the demand orders of its ledger: a bot that
// publishes after another, and a bot that publishes again a demandGap on, add
// no computation to a ledger that has not changed, and publish the orders the
// first bot did; a rebuilt ledger asks again, and the orders follow its
// content.
func TestSpecStatusOrders(t *testing.T) {
	cfg := specConfig()
	cfg.Persona.Potions = []int32{botclient.LesserPotion}
	cfg.Travel, cfg.Nav = botclient.HuntTravel(), botclient.FixtureNav(t)
	cfg.Spots = botclient.NewSpotRegistry(botclient.HuntSpots()[1:], 1)
	cfg.Market = botclient.NewStoreRegistry([]botclient.Point{{}}, cfg.Travel, 5, 150)
	play := func() *spec {
		s := newSpec(t, cfg)
		self := me(0, 6, 0)
		botclient.SquireSelf(&self)
		s.enter(self)
		s.framesFor(10 * time.Second)
		return s
	}
	orders := func(s *spec) []botclient.OrderKill { return s.d.Bot().Status().OrderKills }

	botclient.DemandUnits(cfg.Market, statusBuyer, botclient.HuntScroll, 5, 1_000_000)
	botclient.BuildLedger(cfg.Market, specStart)

	first := play()
	want := orders(first)
	if len(want) != 1 || want[0].NPC != botclient.HuntToadNPC || want[0].Seconds <= 0 {
		t.Fatalf("the first bot publishes %+v, want the toad's order", want)
	}
	if n := botclient.OrdersComputed(cfg.Market); n != 1 {
		t.Fatalf("%d computations for one bot, want 1", n)
	}

	if got := orders(play()); !reflect.DeepEqual(got, want) {
		t.Fatalf("a second bot publishes %+v, want %+v", got, want)
	}
	first.framesFor(2 * time.Minute)
	if got := orders(first); !reflect.DeepEqual(got, want) {
		t.Fatalf("the first bot, a publish on, holds %+v, want %+v", got, want)
	}
	if n := botclient.OrdersComputed(cfg.Market); n != 1 {
		t.Fatalf("%d computations for two bots and two more publishes of an unchanged ledger, want 1", n)
	}

	// The buyer's units are filled: the rebuilt ledger holds no order, and
	// the bots ask it once between them.
	botclient.DemandUnits(cfg.Market, statusBuyer, botclient.HuntScroll, 0, 1_000_000)
	botclient.BuildLedger(cfg.Market, specStart.Add(3*time.Minute))
	first.framesFor(2 * time.Minute)
	if got := orders(first); len(got) != 0 {
		t.Fatalf("with nothing wanted the bot publishes %+v, want none", got)
	}
	if n := botclient.OrdersComputed(cfg.Market); n > 1 {
		t.Fatalf("%d computations for the rebuilt ledger, want at most 1", n)
	}
}
