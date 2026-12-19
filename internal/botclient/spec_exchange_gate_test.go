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
		want  map[string]uint64
		lines int
	}{
		{name: "a gladiator", class: 2, want: map[string]uint64{"crystals_unpriced": 2}, lines: 2},
		{name: "a human fighter", class: 0, want: map[string]uint64{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, reg, log, build := msLogged(msConfig(t, botclient.DualTravel()))
			s := newSpecOf(t, cfg, build)
			s.enter(me(tt.class, botclient.DualLevel, 0), msExpertise(1), botclient.ItemList{Items: []botclient.Item{msAdena(2000000)}},
				botclient.NPCInfo{ObjectID: botclient.DualSmithObj, NPCID: botclient.DualSmithNPC, Pos: botclient.Point{X: 200}})
			if !s.msSilent("exchange", 5*time.Minute) {
				t.Fatal("the exchange visited the blacksmith with no crystal anywhere")
			}
			if tt.lines > 0 && msLines(log, "exchange: not ready") != 1 {
				t.Fatalf("lines after five minutes = %q, want one", log.String())
			}
			if !s.msSilent("exchange", 10*time.Minute) {
				t.Fatal("the exchange visited the blacksmith with no crystal anywhere")
			}
			if got := msLines(log, "exchange: not ready"); got != tt.lines {
				t.Fatalf("lines = %d in %q, want %d", got, log.String(), tt.lines)
			}
			if tt.lines > 0 && !strings.Contains(log.String(), "blocker=crystals_unpriced") {
				t.Fatalf("log = %q, want the blocker named", log.String())
			}
			if got := reg.Collect(s.now).ExchangeBlocked; !maps.Equal(got, tt.want) {
				t.Fatalf("exchange blockers counted = %v, want %v", got, tt.want)
			}
		})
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
