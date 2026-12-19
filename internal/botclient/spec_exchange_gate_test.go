package botclient_test

// The exchange errand's gate and its lines (#776, #901): what keeps a dual
// class from exchanging, said at INFO and counted on the dashboard, and the
// line a confirmed exchange or rental leaves.

import (
	"bytes"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// msLogged is cfg counting the exchange blockers in a registry, and logging
// at INFO into the buffer returned: a spec that reads what the bot said.
func msLogged(cfg botclient.BrainConfig) (botclient.BrainConfig, *botmetrics.Registry, *bytes.Buffer, botclient.BrainFunc) {
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: botclient.GiveUpNames(), ExchangeBlockers: botclient.ExchangeBlockerNames()})
	cfg.Metrics = reg.NewBot()
	var log bytes.Buffer
	return cfg, reg, &log, botclient.LoggingBrain(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelInfo})))
}

// msLines are the lines of log holding msg.
func msLines(log *bytes.Buffer, msg string) int { return strings.Count(log.String(), msg) }

// Features: multisell, gear.
//
// The fleet of the home run 091417a: a Gladiator with adena, no Crystal D
// carried and none listed in a store, so no row of list 1001 is priced. It
// never walks to the blacksmith, and says why once at INFO (the blocker
// "crystals_unpriced"), counted on the dashboard once; the same blocker is
// said again, and counted again, only after ten minutes. A class that wields
// no dual says nothing.
func TestSpecExchangeBlocked(t *testing.T) {
	tests := []struct {
		name  string
		class int32
		items []botclient.Item
		cfg   func(*botclient.BrainConfig)
		smith bool // the blacksmith in sight
		want  string
	}{
		{name: "no crystal anywhere", class: 2, items: []botclient.Item{msAdena(2000000)}, smith: true, want: "crystals_unpriced"},
		{name: "a human fighter", class: 0, items: []botclient.Item{msAdena(2000000)}, smith: true},
		{
			name: "the persona buys no gear", class: 2, items: []botclient.Item{msAdena(2000000)}, smith: true, want: "persona_gear_off",
			cfg: func(c *botclient.BrainConfig) { c.Persona.Gear.Buy = false },
		},
		{
			name: "crystals carried, swords to buy", class: 2, smith: true, want: "swords_to_buy",
			items: []botclient.Item{msAdena(2000000), botclient.DualCrystalStack(botclient.DualCrystals)},
		},
		{
			name: "ready, no blacksmith in reach", class: 2, items: msDualReady(), want: "no_npc_in_reach",
			cfg: func(c *botclient.BrainConfig) { c.Persona.Shop.Reach = 100 },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, reg, log, build := msLogged(msConfig(t, botclient.DualTravel()))
			if tt.cfg != nil {
				tt.cfg(&cfg)
			}
			s := newSpecOf(t, cfg, build)
			evs := []botclient.Event{me(tt.class, botclient.DualLevel, 0), msExpertise(1), botclient.ItemList{Items: tt.items}}
			if tt.smith {
				evs = append(evs, botclient.NPCInfo{ObjectID: botclient.DualSmithObj, NPCID: botclient.DualSmithNPC, Pos: botclient.Point{X: 200}})
			}
			s.enter(evs...)
			if !s.msSilent("exchange", 5*time.Minute) {
				t.Fatal("the exchange visited the blacksmith")
			}
			want, lines := map[string]uint64{}, 0
			if tt.want != "" {
				want, lines = map[string]uint64{tt.want: 1}, 1
			}
			if got := msLines(log, "exchange: not ready"); got != lines || lines > 0 && !strings.Contains(log.String(), "blocker="+tt.want) {
				t.Fatalf("after five minutes: %d lines in %q, want %d naming %q", got, log.String(), lines, tt.want)
			}
			if got := reg.Collect(s.now).ExchangeBlocked; !maps.Equal(got, want) {
				t.Fatalf("exchange blockers counted = %v, want %v", got, want)
			}
			// The same blocker is said again only after ten minutes.
			s.msSilent("exchange", 4*time.Minute)
			if got := msLines(log, "exchange: not ready"); got != lines {
				t.Fatalf("a repeat within the window: %d lines, want %d", got, lines)
			}
			s.msSilent("exchange", 2*time.Minute)
			if got, want := msLines(log, "exchange: not ready"), 2*lines; got != want || reg.Collect(s.now).ExchangeBlocked[tt.want] != uint64(want) {
				t.Fatalf("after the window: %d lines in %q, want %d", got, log.String(), want)
			}
		})
	}
}

// Features: multisell, gear.
//
// A visit that traded nothing leaves its rest: the next line names it
// ("resting"), the blacksmith shunned and every ingredient still carried.
func TestSpecExchangeBlockedResting(t *testing.T) {
	cfg, reg, log, build := msLogged(msConfig(t, botclient.DualTravel()))
	s := newSpecOf(t, cfg, build)
	s.enter(me(2, botclient.DualLevel, 0), msExpertise(1), botclient.ItemList{Items: append(msDualReady(), botclient.DualCrystalStack(botclient.DualCrystals+1))},
		botclient.NPCInfo{ObjectID: botclient.DualSmithObj, NPCID: botclient.DualSmithNPC, Pos: botclient.Point{X: 200}})
	s.msWant("exchange", time.Minute, botwire.ClientAction{ObjectID: botclient.DualSmithObj})
	s.feed(botclient.MyTargetSelected{ObjectID: botclient.DualSmithObj})
	s.msWant("exchange", time.Minute, botwire.ClientAction{ObjectID: botclient.DualSmithObj})
	s.msExchangesTo(botclient.DualShown(botclient.DualCrystals + 1))
	if !s.msSilent("exchange", msRestNothing-time.Minute) {
		t.Fatal("the blacksmith visited again within the rest")
	}
	// The rest is 30 minutes, the window ten: a line a window, each counted.
	got := reg.Collect(s.now).ExchangeBlocked
	if lines := msLines(log, "exchange: not ready"); lines != 3 || !maps.Equal(got, map[string]uint64{"resting": 3}) || !strings.Contains(log.String(), "blocker=resting") {
		t.Fatalf("%d lines, blockers counted = %v, log %q, want three \"resting\"", lines, got, log.String())
	}
}

// Features: multisell, gear.
//
// A confirmed exchange leaves one INFO line, at the server's confirmation
// (the inventory change) and not at the choice's send; the blacksmith's next
// visit is not due, so no second line follows.
func TestSpecExchangeLogsTrade(t *testing.T) {
	cfg, _, log, build := msLogged(msConfig(t, botclient.DualTravel()))
	s := newSpecOf(t, cfg, build)
	s.enter(me(2, botclient.DualLevel, 0), msExpertise(1), botclient.ItemList{Items: msDualReady()},
		botclient.NPCInfo{ObjectID: botclient.DualSmithObj, NPCID: botclient.DualSmithNPC, Pos: botclient.Point{X: 200}})
	s.msWant("exchange", time.Minute, botwire.ClientAction{ObjectID: botclient.DualSmithObj})
	s.feed(botclient.MyTargetSelected{ObjectID: botclient.DualSmithObj})
	s.msWant("exchange", time.Minute, botwire.ClientAction{ObjectID: botclient.DualSmithObj})
	s.msExchangesTo(botclient.DualShown(botclient.DualCrystals))
	s.msWant("exchange", 10*time.Second, msDualChoose)
	if n := msLines(log, "exchange: traded"); n != 0 {
		t.Fatalf("%d trade lines before the server confirmed: %q", n, log.String())
	}
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: botclient.DualSwords[0]},
		{State: botclient.ItemRemoved, Item: botclient.DualSwords[1]},
		{State: botclient.ItemRemoved, Item: botclient.DualCrystalStack(botclient.DualCrystals)},
		{State: botclient.ItemAdded, Item: botclient.DualMade},
	}}, botclient.SystemMessage{ID: msTraded})
	if !s.msSilent("exchange", 4*time.Hour) {
		t.Fatal("a second exchange with the dual carried")
	}
	if n := msLines(log, "exchange: traded"); n != 1 || !strings.Contains(log.String(), "list=1001") {
		t.Fatalf("trade lines = %d in %q, want one naming list 1001", n, log.String())
	}
}

// Features: multisell, gear.
//
// A confirmed rental leaves one INFO line, at the server's confirmation.
func TestSpecShadowLogsRental(t *testing.T) {
	cfg, _, log, build := msLogged(msConfig(t, botclient.ShadowTravel()))
	s := newSpecOf(t, cfg, build)
	s.enter(me(0, botclient.ShadowBand, 0), msExpertise(2), botclient.ItemList{Items: []botclient.Item{msAdena(200000), msWeapon(220, botclient.MultisellArtisansSword, true)}},
		botclient.NPCInfo{ObjectID: botclient.ShadowMerchantObj, NPCID: botclient.ShadowMerchantNPC, Pos: botclient.Point{X: 200}})
	s.msWant("shadow", time.Minute, botwire.ClientAction{ObjectID: botclient.ShadowMerchantObj})
	s.feed(botclient.MyTargetSelected{ObjectID: botclient.ShadowMerchantObj})
	s.msWant("shadow", time.Minute, botwire.ClientAction{ObjectID: botclient.ShadowMerchantObj})
	s.msRentsTo(botclient.ShadowTax)
	s.msWant("shadow", 10*time.Second, msShadowChoose)
	if n := msLines(log, "shadow: rented"); n != 0 {
		t.Fatalf("%d rental lines before the server confirmed: %q", n, log.String())
	}
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemAdded, Item: botclient.ShadowSpare()},
		{State: botclient.ItemModified, Item: msAdena(200000 - botclient.ShadowPrice - botclient.ShadowTax)},
	}}, botclient.SystemMessage{ID: msTraded})
	if !s.msSilent("shadow", 4*time.Hour) {
		t.Fatal("a second rental with a shadow sword carried")
	}
	if n := msLines(log, "shadow: rented"); n != 1 {
		t.Fatalf("rental lines = %d in %q, want one", n, log.String())
	}
}
