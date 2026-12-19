package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// defaultStoreBudget is a merchant's -store-budget when none is given.
const defaultStoreBudget = 50000

// defaultWorkshopBudget is a workshop's -workshop-budget when none is
// given (D57 Q4): the workshop persona's, so the default has one source.
var defaultWorkshopBudget = botclient.WorkshopPersona().Workshop.Budget

// defaultValuablesBudget is a merchant's -valuables-budget when none is
// given (D34, docs/valuables/release.md "Valuables budget (D34)"): the
// default valuable policy's budget, so the default has one source.
var defaultValuablesBudget = botclient.DefaultValuablePolicy().Budget

// storeOptions are the merchant flags of `bots swarm`: a bot of the
// merchant preset opens a private sell store of its loot when it stands in
// a town of the datapack's travel map with room for it.
type storeOptions struct {
	// budget is the adena each merchant's store sales may bring in per
	// session.
	budget int64
	// perTown and spacing are the process-wide limits: bot stores per town,
	// and the least distance between two.
	perTown, spacing int
	// valuablesBudget is what each merchant's valuables sales, by trade and
	// store, may bring in per session (D34).
	valuablesBudget int64
	// adRegionGap and adsPerHour are the process-wide limits on the
	// merchants' Trade ad lines (docs/valuables/ads.md "Ad board"): one a
	// restart region each adRegionGap, adsPerHour an hour.
	adRegionGap time.Duration
	adsPerHour  int
	// workshopBudget is the adena each workshop's sell stores of its
	// products may bring in per session (D57 Q4), apart from budget.
	workshopBudget int64
}

func addStoreFlags(fs *flag.FlagSet, o *storeOptions) {
	fs.Int64Var(&o.budget, "store-budget", defaultStoreBudget, "adena each merchant's private store may sell for per session (-persona merchant)")
	fs.IntVar(&o.perTown, "stores-per-town", 5, "most bot stores open in one town at a time")
	fs.IntVar(&o.spacing, "store-spacing", 150, "least distance between two bot stores, in game units")
	fs.Int64Var(&o.valuablesBudget, "valuables-budget", defaultValuablesBudget, "adena each merchant's valuables may sell for per session, by trade and store, apart from -store-budget (-persona merchant)")
	fs.DurationVar(&o.adRegionGap, "ad-region-gap", botclient.DefaultAdRegionGap, "least time between two Trade ad lines of the process's merchants in one region (-persona merchant)")
	fs.IntVar(&o.adsPerHour, "ads-per-hour", botclient.DefaultAdProcessPerHour, "most Trade ad lines the process's merchants say in an hour (-persona merchant)")
	fs.Int64Var(&o.workshopBudget, "workshop-budget", defaultWorkshopBudget, "adena each workshop's sell stores of its products may sell for per session, apart from -store-budget (-persona workshop, -workshops)")
}

func (o storeOptions) validate() error {
	switch {
	case o.budget < 1:
		return fmt.Errorf("-store-budget %d: want 1 or more", o.budget)
	case o.perTown < 1:
		return fmt.Errorf("-stores-per-town %d: want 1 or more", o.perTown)
	case o.spacing < 0 || o.spacing > math.MaxInt32:
		return fmt.Errorf("-store-spacing %d: want 0 to %d", o.spacing, math.MaxInt32)
	case o.valuablesBudget < 1:
		return fmt.Errorf("-valuables-budget %d: want 1 or more", o.valuablesBudget)
	case o.adRegionGap < botclient.MinAdRegionGap:
		return fmt.Errorf("-ad-region-gap %v: want 1s or more", o.adRegionGap)
	case o.adsPerHour < 1:
		return fmt.Errorf("-ads-per-hour %d: want 1 or more", o.adsPerHour)
	case o.workshopBudget < 1:
		return fmt.Errorf("-workshop-budget %d: want 1 or more", o.workshopBudget)
	}
	return nil
}

// valuablesFlags are the flags that apply to a preset whose persona
// enables the valuables policy only.
var valuablesFlags = []string{"valuables-budget", "ad-region-gap", "ads-per-hour"}

// adBoard returns the ad board every merchant of the process shares.
func (o storeOptions) adBoard() *botclient.AdBoard {
	return botclient.NewAdBoard(o.adRegionGap, o.adsPerHour)
}

// registry returns the store registry every merchant of the process
// shares, over the towns of travel, its demand ledger following items to
// their sources on travel.
func (o storeOptions) registry(travel *botclient.TravelMap, log *slog.Logger) *botclient.StoreRegistry {
	towns := travel.Towns()
	log.Info("store towns", "towns", len(towns), "per_town", o.perTown)
	return botclient.NewStoreRegistry(towns, travel, o.perTown, int32(o.spacing))
}

// startLedger starts the demand ledger goroutine of stores
// (StoreRegistry.RunLedger, DH3) on clock. The returned stop, called once
// every bot returned, ends it and joins it. Without a registry it starts
// nothing and stop does nothing.
func startLedger(stores *botclient.StoreRegistry, clock botclient.Clock) (stop func()) {
	if stores == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() { stores.RunLedger(ctx, clock) })
	return func() {
		cancel()
		wg.Wait()
	}
}

// reportMarket makes metrics serve the market board's gauges of stores
// (DH2), read from one board snapshot at clock's time on each request of
// the metrics endpoint; nothing without a registry, whose gauges stay zero.
func reportMarket(metrics *botmetrics.Registry, stores *botclient.StoreRegistry, clock botclient.Clock) {
	if stores == nil {
		return
	}
	metrics.SetMarketBoard(func() botmetrics.MarketBoard { return marketGauges(stores.MarketReport(clock.Now())) })
}

// marketGauges are the market board gauges of rep.
func marketGauges(rep botclient.MarketReport) botmetrics.MarketBoard {
	g := botmetrics.MarketBoard{DemandItems: len(rep.Demand), DemandCustomers: rep.Customers, WorkshopWants: rep.WantPieces, WantClaims: rep.Claims}
	for _, h := range rep.ScrollHunts {
		g.ScrollHunts = append(g.ScrollHunts, botmetrics.ScrollHunt{Item: h.Item, Name: h.Name, Hunts: h.Hunts, Parties: h.Parties, Found: h.Found})
	}
	return g
}
