package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// TestMarketGauges: the market gauges count a board report's demanded
// items, its customers with demand, its wants by workshop and item and the
// claims on them, and the C-grade scrolls' hunt tallies (#901).
func TestMarketGauges(t *testing.T) {
	rep := botclient.MarketReport{
		Demand:     []botclient.DemandReport{{Item: 1}, {Item: 2}, {Item: 3}},
		Customers:  2,
		Wants:      []botclient.WantReport{{Item: 9}},
		WantPieces: 4, Claims: 5,
		ScrollHunts: []botclient.ScrollHuntCount{{Item: 2301, Name: "Recipe: Battle Axe", Hunts: 7, Parties: 1, Found: 2}},
	}
	want := botmetrics.MarketBoard{
		DemandItems: 3, DemandCustomers: 2, WorkshopWants: 4, WantClaims: 5,
		ScrollHunts: []botmetrics.ScrollHunt{{Item: 2301, Name: "Recipe: Battle Axe", Hunts: 7, Parties: 1, Found: 2}},
	}
	if got := marketGauges(rep); !reflect.DeepEqual(got, want) {
		t.Errorf("gauges %+v, want %+v", got, want)
	}
	if got := marketGauges(botclient.NewStoreRegistry(nil, nil, 5, 150).MarketReport(time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC))); !reflect.DeepEqual(got, botmetrics.MarketBoard{}) {
		t.Errorf("gauges of an empty board %+v, want zero", got)
	}
}
