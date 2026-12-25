package brain

import (
	"reflect"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/project"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestProjectEntry holds the entry to its form: the RecipeProject feature at the place project with the
// tag project; on, every hook the project owns is set in the package that reads it (a hook set with the
// feature on and unset with it off, #1446), the book of the Bot is there and the project is in the
// needs; off, none of it. The trade's BuysScroll is the workshop's and is not set here.
func TestProjectEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "project" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureRecipeProject || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"project"}) {
		t.Fatalf("the table holds %+v for project, want the RecipeProject feature with a wire and the tag project", entry)
	}
	places := []string{"orders", "status", "inspect", "spots", "shop", "warehouse", "gear", "market", "trade", "clan", "trip", "valuables", "project"}
	fs := []botclient.Feature{
		botclient.FeaturePanelOrders, botclient.FeatureShop, botclient.FeatureWarehouse, botclient.FeatureGear, botclient.FeatureMarket,
		botclient.FeatureTrade, botclient.FeatureClanMember, botclient.FeatureGatekeeperTrip, botclient.FeatureValuables, botclient.FeatureSpots,
	}
	on := placesRig(t, places, append(fs, botclient.FeatureRecipeProject)...)
	off := placesRig(t, places, fs...)
	if peek[*project.Project](on.b, "project") == nil {
		t.Fatal("the persona names the project and the brain holds none")
	}
	if peek[*project.Project](off.b, "project") != nil {
		t.Fatal("a brain whose set lacks the project holds one")
	}
	if on.b.cfg.Projects() == nil {
		t.Error("the brain has no book of the Bot's project")
	}
	if off.b.cfg.Projects() != nil {
		t.Error("the brain made a book with the project off")
	}
	hooks := []struct {
		name string
		set  func(b *Brain) []bool
	}{
		{"market", func(b *Brain) []bool {
			h := peek[*market.Market](b, "market").Hooks()
			return []bool{h.ProjectOpen != nil, h.ProjectWorkshopOrder != nil, h.ProjectKeepSet != nil, h.ProjectLacks != nil, h.ProjectShare != nil, h.Unsaved != nil, h.ProjectMore != nil, h.EndProject != nil, h.ProjectUnits != nil, h.ProjectOn != nil}
		}},
		{"shop", func(b *Brain) []bool {
			h := peek[*shop.Shop](b, "shop").Hooks()
			return []bool{h.Unsaved != nil}
		}},
		{"trade", func(b *Brain) []bool {
			h := peek[*trade.Trade](b, "trade").Hooks()
			return []bool{h.ProjectsOn != nil, h.ProjectRecipe != nil, h.ProjectScroll != nil, h.ProjectComplete != nil, h.ProjectOrderable != nil, h.HandoverOrder != nil, h.PostScrollSale != nil}
		}},
		{"clan", func(b *Brain) []bool {
			h := peek[*clan.Clan](b, "clan").Hooks()
			return []bool{h.ProjectRows != nil, h.ProjectTo != nil, h.ProjectOpen != nil}
		}},
		{"trip", func(b *Brain) []bool {
			// The market sets SaleTown too (the item half, #1163), so the hook is the project's when it is its method.
			h, pj := peek[*trip.Trip](b, "trip").Hooks(), peek[*project.Project](b, "project")
			return []bool{pj != nil && h.SaleTown != nil && reflect.ValueOf(h.SaleTown).Pointer() == reflect.ValueOf(pj.SaleTown).Pointer()}
		}},
		{"warehouse", func(b *Brain) []bool {
			return []bool{peek[*warehouse.Warehouse](b, "warehouse").Hooks().QueueProject != nil}
		}},
		{"orders", func(b *Brain) []bool { return []bool{peek[*orders.Orders](b, "orders").Hooks().AbandonProject != nil} }},
		{"status", func(b *Brain) []bool { return []bool{peek[*status.Status](b, "status").Hooks().Project != nil} }},
		{"spots", func(b *Brain) []bool { return []bool{peek[*spots.Spots](b, "spots").Hooks().ProjectHunt != nil} }},
		{"valuables", func(b *Brain) []bool {
			h := peek[*valuables.Valuables](b, "valuables").Hooks()
			return []bool{h.ProjectKeeps != nil, h.SaleWanted != nil}
		}},
		{"inspect", func(b *Brain) []bool { return []bool{peek[*inspect.Inspect](b, "inspect").Hooks().Project != nil} }},
	}
	for _, h := range hooks {
		t.Run(h.name, func(t *testing.T) {
			for i, set := range h.set(on.b) {
				if !set {
					t.Errorf("hook %d of the %s is unset with the project on", i, h.name)
				}
			}
			for i, set := range h.set(off.b) {
				if set {
					t.Errorf("hook %d of the %s is set with the project off", i, h.name)
				}
			}
		})
	}
	if h := peek[*trade.Trade](on.b, "trade").Hooks(); h.BuysScroll != nil {
		t.Error("the project set the trade's BuysScroll, the workshop's")
	}
}

// TestProjectEntryKeepsTheBook is that a book the Bot made outlives the brain's wire: the wire reuses the
// Bot's book and makes one only for a config given none.
func TestProjectEntryKeepsTheBook(t *testing.T) {
	book := botclient.NewProjectBook(&botclient.Project{Recipe: 12, Product: 7020})
	var cfg botclient.BrainConfig
	cfg.Persona.Features |= 1 << botclient.FeatureRecipeProject
	cfg.SetProjects(book)
	var table []featureEntry
	for _, e := range features() {
		if e.place == "project" {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	if r.b.cfg.Projects() != book || book.Open().Recipe != 12 {
		t.Fatal("the wire replaced the Bot's book")
	}
}
